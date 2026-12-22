package retention

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/orgs"
)

var (
	now     = time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	quiet   = slog.New(slog.NewTextHandler(io.Discard, nil))
	errDown = errors.New("database down")
)

type fakeCatalog struct {
	mu       sync.Mutex
	exp      orgs.Expired
	before   []time.Time
	purged   []uuid.UUID
	fail     map[uuid.UUID]bool
	listFail bool
}

func (c *fakeCatalog) OperatorExpired(_ context.Context, before time.Time) (orgs.Expired, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.before = append(c.before, before)
	if c.listFail {
		return orgs.Expired{}, errDown
	}
	return c.exp, nil
}

func (c *fakeCatalog) purge(id uuid.UUID) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.fail[id] {
		return errDown
	}
	c.purged = append(c.purged, id)
	return nil
}

func (c *fakeCatalog) OperatorPurgeProject(_ context.Context, id uuid.UUID) (orgs.Purged, error) {
	return orgs.Purged{ProjectID: id, Rows: 3, Files: 1}, c.purge(id)
}

func (c *fakeCatalog) OperatorPurgeOrganisation(_ context.Context, id uuid.UUID) (orgs.OrgPurged, error) {
	return orgs.OrgPurged{OrgID: id, Projects: []orgs.Purged{{Files: 2}}}, c.purge(id)
}

type fakeBin struct {
	mu     sync.Mutex
	n      int
	fail   bool
	called []uuid.UUID
	before time.Time
}

func (b *fakeBin) PurgeBin(_ context.Context, project uuid.UUID, before time.Time) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.called = append(b.called, project)
	b.before = before
	if b.fail {
		return 0, errDown
	}
	return b.n, nil
}

func sweeper(c *fakeCatalog, docs, files *fakeBin, days int) *Sweeper {
	return &Sweeper{Catalog: c, Documents: docs, Files: files, Period: Days(days), Log: quiet, Now: func() time.Time { return now }}
}

// Everything expired goes: organisations, projects, and the expired documents
// and files of every live project, all against one cutoff, Period before now.
func TestSweepRemovesWhatExpired(t *testing.T) {
	org, gone, live1, live2 := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	c := &fakeCatalog{exp: orgs.Expired{Orgs: []uuid.UUID{org}, Projects: []uuid.UUID{gone}, Live: []uuid.UUID{live1, live2}}}
	docs, files := &fakeBin{n: 2}, &fakeBin{n: 3}
	r, err := sweeper(c, docs, files, 30).Sweep(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if want := (Report{Orgs: 1, Projects: 1, Documents: 4, Files: 6}); r != want {
		t.Errorf("report = %+v, want %+v", r, want)
	}
	cutoff := now.Add(-30 * 24 * time.Hour)
	if len(c.before) != 1 || !c.before[0].Equal(cutoff) || !docs.before.Equal(cutoff) || !files.before.Equal(cutoff) {
		t.Errorf("cutoffs = %v, %v, %v; want %v", c.before, docs.before, files.before, cutoff)
	}
	if !slices.Equal(c.purged, []uuid.UUID{org, gone}) {
		t.Errorf("purged %v", c.purged)
	}
	for _, b := range []*fakeBin{docs, files} {
		if !slices.Equal(b.called, []uuid.UUID{live1, live2}) {
			t.Errorf("bins swept for %v", b.called)
		}
	}
}

// A retention of 0 days keeps everything: nothing is even listed.
func TestSweepOffKeepsEverything(t *testing.T) {
	c := &fakeCatalog{exp: orgs.Expired{Orgs: []uuid.UUID{uuid.New()}}}
	r, err := sweeper(c, &fakeBin{}, &fakeBin{}, 0).Sweep(context.Background())
	if err != nil || r != (Report{}) || len(c.before) != 0 {
		t.Fatalf("report %+v, err %v, listed %d times", r, err, len(c.before))
	}
}

// One item that fails does not stop the others, and every failure is reported.
func TestSweepContinuesPastFailures(t *testing.T) {
	badOrg, org, badProject, project, live := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	c := &fakeCatalog{
		exp:  orgs.Expired{Orgs: []uuid.UUID{badOrg, org}, Projects: []uuid.UUID{badProject, project}, Live: []uuid.UUID{live}},
		fail: map[uuid.UUID]bool{badOrg: true, badProject: true},
	}
	docs, files := &fakeBin{fail: true}, &fakeBin{n: 1}
	r, err := sweeper(c, docs, files, 7).Sweep(context.Background())
	if !errors.Is(err, errDown) {
		t.Fatalf("err = %v", err)
	}
	if want := (Report{Orgs: 1, Projects: 1, Files: 1}); r != want {
		t.Errorf("report = %+v, want %+v", r, want)
	}
	if !slices.Equal(c.purged, []uuid.UUID{org, project}) {
		t.Errorf("purged %v", c.purged)
	}
}

// A listing that fails is the sweep's error.
func TestSweepListFailure(t *testing.T) {
	c := &fakeCatalog{listFail: true}
	if _, err := sweeper(c, &fakeBin{}, &fakeBin{}, 30).Sweep(context.Background()); !errors.Is(err, errDown) {
		t.Fatalf("err = %v", err)
	}
}

// Run sweeps on every tick, survives a failing sweep, and stops with its
// context. A sweeper without Now and Log uses the clock and the default log.
func TestRunSweepsUntilCancelled(t *testing.T) {
	live := uuid.New()
	c := &fakeCatalog{exp: orgs.Expired{Live: []uuid.UUID{live}}}
	docs := &fakeBin{n: 1}
	s := &Sweeper{Catalog: c, Documents: docs, Files: &fakeBin{fail: true}, Period: Days(1)}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.Run(ctx, time.Millisecond)
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		docs.mu.Lock()
		n := len(docs.called)
		docs.mu.Unlock()
		if n >= 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("swept %d times", n)
		}
		time.Sleep(time.Millisecond)
	}
	cancel()
	<-done
	c.mu.Lock()
	defer c.mu.Unlock()
	if since := time.Since(c.before[0].Add(Days(1))); since < 0 || since > time.Minute {
		t.Errorf("cutoff %v is not a day before now", c.before[0])
	}
}

// Run logs a sweep that removed something.
func TestRunLogsWhatWent(t *testing.T) {
	c := &fakeCatalog{exp: orgs.Expired{Projects: []uuid.UUID{uuid.New()}}}
	s := sweeper(c, &fakeBin{}, &fakeBin{}, 1)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.Run(ctx, time.Millisecond)
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		c.mu.Lock()
		n := len(c.purged)
		c.mu.Unlock()
		if n > 0 || time.Now().After(deadline) {
			break
		}
		time.Sleep(time.Millisecond)
	}
	cancel()
	<-done
	if len(c.purged) == 0 {
		t.Fatal("never swept")
	}
}

func TestDays(t *testing.T) {
	if Days(30) != 720*time.Hour || Days(0) != 0 {
		t.Fatalf("Days(30) = %v", Days(30))
	}
}
