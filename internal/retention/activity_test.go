package retention

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"
)

// fakeEntries has old entries to remove, and fails after failAfter batches.
type fakeEntries struct {
	old       int
	failAfter int
	before    []time.Time
	called    chan struct{}
}

func (f *fakeEntries) DeleteBefore(_ context.Context, before time.Time, limit int) (int, error) {
	f.before = append(f.before, before)
	if f.called != nil {
		f.called <- struct{}{}
	}
	if f.failAfter > 0 && len(f.before) > f.failAfter {
		return 0, errDown
	}
	n := min(f.old, limit)
	f.old -= n
	return n, nil
}

func cleaner(f *fakeEntries, days int, log *slog.Logger) *Activity {
	return &Activity{Entries: f, Period: Days(days), Log: log, Now: func() time.Time { return now }}
}

// Everything older than the period goes, in batches against one cutoff.
func TestActivitySweepRemovesWhatExpired(t *testing.T) {
	f := &fakeEntries{old: 2*ActivityBatch + 7}
	n, err := cleaner(f, 90, quiet).Sweep(context.Background())
	if err != nil || n != 2*ActivityBatch+7 || len(f.before) != 3 {
		t.Fatalf("removed %d in %d batches, %v", n, len(f.before), err)
	}
	for _, b := range f.before {
		if want := now.Add(-90 * 24 * time.Hour); !b.Equal(want) {
			t.Errorf("cutoff = %v, want %v", b, want)
		}
	}
}

func TestActivitySweepOffKeepsEverything(t *testing.T) {
	f := &fakeEntries{old: 5}
	if n, err := cleaner(f, 0, quiet).Sweep(context.Background()); n != 0 || err != nil || len(f.before) != 0 {
		t.Fatalf("removed %d, asked %d times, %v", n, len(f.before), err)
	}
}

// A failure stops the sweep and is reported with what went before it.
func TestActivitySweepReportsAFailure(t *testing.T) {
	f := &fakeEntries{old: 3 * ActivityBatch, failAfter: 1}
	if n, err := cleaner(f, 90, quiet).Sweep(context.Background()); n != ActivityBatch || !errors.Is(err, errDown) {
		t.Fatalf("removed %d, %v", n, err)
	}
}

// Run sweeps at every tick until its context ends, and logs the count, or the
// failure, and nothing else.
func TestActivityRunSweepsUntilStopped(t *testing.T) {
	for name, c := range map[string]struct {
		entries *fakeEntries
		want    string
	}{
		"removed": {&fakeEntries{old: 3}, "msg=activity_expired count=3"},
		"failed":  {&fakeEntries{old: 2 * ActivityBatch, failAfter: 1}, "msg=activity_expire_failed count=1000"},
	} {
		t.Run(name, func(t *testing.T) {
			var log bytes.Buffer
			c.entries.called = make(chan struct{})
			ctx, stop := context.WithCancel(context.Background())
			done := make(chan struct{})
			go func() {
				defer close(done)
				cleaner(c.entries, 90, slog.New(slog.NewTextHandler(&log, nil))).Run(ctx, time.Millisecond)
			}()
			for range 3 { // more than one tick
				<-c.entries.called
			}
			go func() {
				for range c.entries.called { //nolint:revive // drain until the run ends
				}
			}()
			stop()
			<-done
			close(c.entries.called)
			if !strings.Contains(log.String(), c.want) {
				t.Errorf("log = %s, want %s", log.String(), c.want)
			}
		})
	}
}
