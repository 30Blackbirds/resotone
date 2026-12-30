//go:build integration

package jobs

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/30blackbirds/resotone/internal/persistence"
	"github.com/30blackbirds/resotone/internal/testfake"
	"github.com/30blackbirds/resotone/internal/testpg"
)

// rig is the store on a role without bypassrls, and the migrator to arrange
// rows and to look at them.
type rig struct {
	t     *testing.T
	ctx   context.Context
	admin *pgxpool.Pool
	store *Store
	org   uuid.UUID
	log   *syncBuffer
}

// syncBuffer is a log that a runner writes to while the test reads it.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func newRig(t *testing.T) *rig {
	t.Helper()
	admin, dsn := testpg.PoolDSN(t)
	ctx := context.Background()
	if _, err := persistence.Migrate(ctx, admin); err != nil {
		t.Fatal(err)
	}
	r := &rig{t: t, ctx: ctx, admin: admin, store: NewStore(testpg.AppPool(t, admin, dsn, "jobs_it_app")), log: &syncBuffer{}}
	o := testfake.Organisation(0)
	r.scan(&r.org, `insert into resonans_app.organisations (name, slug) values ($1, $2) returning id`, o.Name, o.Slug)
	return r
}

func (r *rig) scan(dst any, q string, args ...any) {
	r.t.Helper()
	if err := r.admin.QueryRow(r.ctx, q, args...).Scan(dst); err != nil {
		r.t.Fatalf("%s: %v", q, err)
	}
}

func (r *rig) exec(q string, args ...any) {
	r.t.Helper()
	if _, err := r.admin.Exec(r.ctx, q, args...); err != nil {
		r.t.Fatalf("%s: %v", q, err)
	}
}

func (r *rig) project(i int) uuid.UUID {
	r.t.Helper()
	var id uuid.UUID
	r.scan(&id, `insert into resonans_app.projects (id, org_id, name, slug) values (gen_random_uuid(), $1, $2, $3) returning id`,
		r.org, testfake.Band(i).Name, "project-"+string(rune('a'+i)))
	return id
}

func (r *rig) enqueue(p, by uuid.UUID) Job {
	r.t.Helper()
	j, err := r.store.Enqueue(r.ctx, p, KindExport, by)
	if err != nil {
		r.t.Fatal(err)
	}
	return j
}

func (r *rig) get(j Job) Job {
	r.t.Helper()
	got, err := r.store.Get(r.ctx, j.TenantID, j.ID)
	if err != nil {
		r.t.Fatal(err)
	}
	return got
}

// queued are the files waiting to be deleted.
func (r *rig) queued() []string {
	r.t.Helper()
	var keys []string
	r.scan(&keys, `select coalesce(array_agg(storage_key order by storage_key), '{}') from resonans_app.storage_deletions`)
	return keys
}

// die makes a claim run out, as when its process is gone.
func (r *rig) die(j Job) {
	r.t.Helper()
	r.exec(`update resonans_app.project_jobs set lease_until = now() - interval '1 second' where id = $1`, j.ID)
}

type run = func(context.Context, Job, func(done, total int64)) (int64, error)

func (r *rig) handlers(do run) map[Kind]Handler {
	return map[Kind]Handler{KindExport: {Key: func(Job) string { return "exports/" + uuid.NewString() }, Run: do, Keep: time.Hour}}
}

// runner is one process.
func (r *rig) runner(do run) *Runner {
	return &Runner{
		Store: NewStore(r.store.pool), Handlers: r.handlers(do), Log: slog.New(slog.NewTextHandler(r.log, nil)),
		renewEvery: 10 * time.Millisecond,
	}
}

func fine(context.Context, Job, func(done, total int64)) (int64, error) { return 5 << 20, nil }

func TestAJobIsDoneOnceAndSaysSo(t *testing.T) {
	r := newRig(t)
	p, by := r.project(0), uuid.New()
	j := r.enqueue(p, by)
	if j.State != Queued {
		t.Fatalf("new job = %+v", j)
	}
	ok := r.runner(func(_ context.Context, j Job, progress func(done, total int64)) (int64, error) {
		progress(3, 10)
		for r.get(j).Total == 0 { // written with the renewal of the claim
			time.Sleep(time.Millisecond)
		}
		if got := r.get(j); got.State != Running || got.Done != 3 || got.Total != 10 {
			t.Errorf("while it runs = %+v", got)
		}
		return 5 << 20, nil
	}).RunNext(r.ctx)
	got := r.get(j)
	if !ok || got.State != Done || got.SizeBytes != 5<<20 || got.StorageKey == "" || got.FinishedAt == nil || got.ExpiresAt.Sub(*got.FinishedAt) != time.Hour {
		t.Fatalf("after = %+v", got)
	}
	if r.runner(fine).RunNext(r.ctx) {
		t.Error("a finished job was done again")
	}
	log := r.log.String()
	for _, want := range []string{"project.export.started", "project.export.finished", "size=1-10MB"} {
		if !strings.Contains(log, want) {
			t.Errorf("log has no %q:\n%s", want, log)
		}
	}
	if mine, running, err := r.store.Standing(r.ctx, p, KindExport, by); err != nil || mine == nil || mine.ID != j.ID || running {
		t.Errorf("mine = %+v, running %t, %v", mine, running, err)
	}
	if mine, running, err := r.store.Standing(r.ctx, p, KindExport, uuid.New()); err != nil || mine != nil || running {
		t.Errorf("another person's = %+v, running %t, %v", mine, running, err)
	}
	if _, err := r.store.Get(r.ctx, r.project(1), j.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("read from another project: %v", err)
	}
}

// A job that ends while it is asked about is never told as one that runs while
// none does: Studio stops asking when none does.
func TestAJobThatEndsWhileItIsReadIsAskedAboutAgain(t *testing.T) {
	r := newRig(t)
	p, by := r.project(0), uuid.New()
	w := r.runner(fine)
	for range 25 {
		r.enqueue(p, by)
		done := make(chan struct{})
		go func() { defer close(done); w.RunNext(r.ctx) }()
		for running := true; running; {
			var mine *Job
			var err error
			if mine, running, err = r.store.Standing(r.ctx, p, KindExport, by); err != nil {
				t.Fatal(err)
			}
			if !running && mine.State != Done {
				t.Fatalf("none runs, and mine is %s", mine.State)
			}
		}
		<-done
	}
}

// Postgres lets one wait or run, however many ask at the same moment.
func TestOneAtATimeInAProject(t *testing.T) {
	r := newRig(t)
	p := r.project(0)
	var wg sync.WaitGroup
	errs := make([]error, 8)
	for i := range errs {
		wg.Go(func() { _, errs[i] = r.store.Enqueue(r.ctx, p, KindExport, uuid.New()) })
	}
	wg.Wait()
	made := 0
	for _, err := range errs {
		if err == nil {
			made++
		} else if !errors.Is(err, ErrActive) {
			t.Errorf("refused with %v", err)
		}
	}
	if made != 1 {
		t.Errorf("%d jobs were made", made)
	}
	if mine, running, err := r.store.Standing(r.ctx, p, KindExport, uuid.New()); err != nil || mine != nil || !running {
		t.Errorf("for somebody else: %+v, running %t, %v", mine, running, err)
	}
	r.enqueue(r.project(1), uuid.New()) // another project is not held up
	r.exec(`update resonans_app.projects set deleted_at = now() where id = $1`, p)
	if _, err := r.store.Enqueue(r.ctx, p, KindExport, uuid.New()); !errors.Is(err, ErrNotFound) {
		t.Errorf("in a deleted project: %v", err)
	}
}

func TestSeveralProcessesDoEachJobOnce(t *testing.T) {
	r := newRig(t)
	const projects = 6
	for i := range projects {
		r.enqueue(r.project(i), uuid.New())
	}
	var mu sync.Mutex
	seen := map[uuid.UUID]int{}
	var wg sync.WaitGroup
	for range 4 {
		p := r.runner(func(_ context.Context, j Job, _ func(done, total int64)) (int64, error) {
			mu.Lock()
			defer mu.Unlock()
			seen[j.ID]++
			return 1, nil
		})
		wg.Go(func() {
			for p.RunNext(r.ctx) {
			}
		})
	}
	wg.Wait()
	for r.runner(func(_ context.Context, j Job, _ func(done, total int64)) (int64, error) { seen[j.ID]++; return 1, nil }).RunNext(r.ctx) {
	}
	if len(seen) != projects {
		t.Errorf("%d of %d jobs were done", len(seen), projects)
	}
	for id, n := range seen {
		if n != 1 {
			t.Errorf("job %s was done %d times", id, n)
		}
	}
}

// The process that had a job died: another takes it up, with a file of its
// own, and what the first one left is deleted. The first one, should it wake,
// can change nothing.
func TestAJobOfADeadProcessIsTakenUp(t *testing.T) {
	r := newRig(t)
	p := r.project(0)
	j := r.enqueue(p, uuid.New())
	first, err := r.store.claim(r.ctx, p, r.handlers(fine))
	if err != nil {
		t.Fatal(err)
	}
	if r.runner(fine).RunNext(r.ctx) {
		t.Fatal("a job was taken from a process that lives")
	}
	r.die(j)
	if !r.runner(fine).RunNext(r.ctx) {
		t.Fatal("nobody took the job up")
	}
	got := r.get(j)
	if got.State != Done || got.Attempts != 2 || got.StorageKey == first.StorageKey {
		t.Fatalf("after = %+v", got)
	}
	if q := r.queued(); !slices.Equal(q, []string{first.StorageKey}) {
		t.Errorf("queued = %v", q)
	}
	for what, err := range map[string]error{
		"renew": r.store.renew(r.ctx, first, 1, 2), "finish": r.store.finish(r.ctx, first, 1, Handler{}),
		"fail": r.store.fail(r.ctx, first, CodeInternal, Handler{}), "release": r.store.release(r.ctx, first, Handler{}),
	} {
		if !errors.Is(err, ErrLost) {
			t.Errorf("%s by the dead process: %v", what, err)
		}
	}
}

func TestAJobThatKeepsDyingFails(t *testing.T) {
	r := newRig(t)
	p := r.project(0)
	j := r.enqueue(p, uuid.New())
	for range MaxAttempts {
		if _, err := r.store.claim(r.ctx, p, r.handlers(fine)); err != nil {
			t.Fatal(err)
		}
		r.die(j)
	}
	r.runner(func(context.Context, Job, func(done, total int64)) (int64, error) {
		t.Error("it was started once more")
		return 0, nil
	}).RunNext(r.ctx)
	if got := r.get(j); got.State != Failed || got.ErrorCode != CodeInterrupted || got.StorageKey != "" {
		t.Errorf("after = %+v", got)
	}
	if q := r.queued(); len(q) != MaxAttempts {
		t.Errorf("queued = %v", q)
	}
	r.enqueue(p, uuid.New()) // and the project is free
}

// A runner whose claim was taken stops its work and lets its file go.
func TestAProcessThatLosesItsClaimStops(t *testing.T) {
	r := newRig(t)
	p := r.project(0)
	r.enqueue(p, uuid.New())
	var file string
	r.runner(func(ctx context.Context, j Job, _ func(done, total int64)) (int64, error) {
		file = j.StorageKey
		r.exec(`update resonans_app.project_jobs set claim = gen_random_uuid() where id = $1`, j.ID)
		<-ctx.Done()
		return 0, ctx.Err()
	}).RunNext(r.ctx)
	if !strings.Contains(r.log.String(), "project.export.lost") || !slices.Equal(r.queued(), []string{file}) {
		t.Errorf("queued = %v, log:\n%s", r.queued(), r.log.String())
	}
}

func TestAFailureHasACodeAndDeletesItsFile(t *testing.T) {
	r := newRig(t)
	p := r.project(0)
	for want, err := range map[string]error{CodeInternal: errors.New("boom"), "storage_full": &Failure{Code: "storage_full", Err: errors.New("no room")}} {
		j := r.enqueue(p, uuid.New())
		var reported error
		w := r.runner(func(context.Context, Job, func(done, total int64)) (int64, error) { return 0, err })
		w.Report = func(e error) { reported = e }
		w.RunNext(r.ctx)
		if got := r.get(j); got.State != Failed || got.ErrorCode != want || got.StorageKey != "" {
			t.Errorf("after %v = %+v", err, got)
		}
		if !errors.Is(reported, err) {
			t.Errorf("reported %v", reported)
		}
	}
	if q := r.queued(); len(q) != 2 {
		t.Errorf("queued = %v", q)
	}
	if !strings.Contains(r.log.String(), "project.export.failed") {
		t.Errorf("log:\n%s", r.log.String())
	}
}

// A process that is stopped gives its job back, and Run wakes for a new one.
func TestAStoppedProcessGivesItsJobBack(t *testing.T) {
	r := newRig(t)
	p := r.project(0)
	started := make(chan struct{})
	w := r.runner(func(ctx context.Context, _ Job, _ func(done, total int64)) (int64, error) {
		close(started)
		<-ctx.Done()
		return 0, ctx.Err()
	})
	w.Store = r.store // the process that is asked for the job
	ctx, stop := context.WithCancel(r.ctx)
	stopped := make(chan struct{})
	go func() { defer close(stopped); w.Run(ctx, time.Hour) }()
	j := r.enqueue(p, uuid.New())
	<-started
	stop()
	<-stopped
	if got := r.get(j); got.State != Queued || got.Attempts != 0 || got.StorageKey != "" {
		t.Fatalf("after the stop = %+v", got)
	}
	r.runner(fine).RunNext(r.ctx)
	if got := r.get(j); got.State != Done {
		t.Errorf("the next process = %+v", got)
	}
}

func TestFilesGoWhenTheirTimeIsUp(t *testing.T) {
	r := newRig(t)
	p, by := r.project(0), uuid.New()
	w := r.runner(fine)
	first := r.enqueue(p, by)
	w.RunNext(r.ctx)
	firstFile := r.get(first).StorageKey
	second := r.enqueue(p, by)
	w.RunNext(r.ctx)
	secondFile := r.get(second).StorageKey
	if got := r.get(first); !got.Expired(time.Now()) || !slices.Equal(r.queued(), []string{firstFile}) {
		t.Errorf("the person's earlier file is kept: %+v, queued %v", got, r.queued())
	}
	w.sweep(r.ctx)
	if got := r.get(second); got.StorageKey != secondFile {
		t.Fatal("a file went before its time")
	}
	r.exec(`update resonans_app.project_jobs set expires_at = now() where id = $1`, second.ID)
	w.sweep(r.ctx)
	if got := r.get(second); got.State != Done || got.StorageKey != "" || !slices.Contains(r.queued(), secondFile) {
		t.Errorf("after its time = %+v, queued %v", got, r.queued())
	}
	r.exec(`update resonans_app.project_jobs set finished_at = now() - interval '31 days' where id = $1`, first.ID)
	w.sweep(r.ctx)
	if _, err := r.store.Get(r.ctx, p, first.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("an old job is remembered: %v", err)
	}
	r.get(second)
}

// The runner reads project ids across projects and can change nothing there.
func TestTheRunnersPolicyOnlyReads(t *testing.T) {
	r := newRig(t)
	j := r.enqueue(r.project(0), uuid.New())
	tx, err := r.store.pool.Begin(r.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(r.ctx) }()
	if _, err := tx.Exec(r.ctx, `select set_config('app.tenant_id', $1, true), set_config('app.job_runner', 'on', true)`, uuid.Nil.String()); err != nil {
		t.Fatal(err)
	}
	tag, err := tx.Exec(r.ctx, `update resonans_app.project_jobs set state = 'failed', finished_at = now() where id = $1`, j.ID)
	if err != nil || tag.RowsAffected() != 0 {
		t.Errorf("the runner's scope changed %d rows, %v", tag.RowsAffected(), err)
	}
}

func TestADatabaseThatFailsIsLoggedAndTriedAgain(t *testing.T) {
	r := newRig(t)
	r.enqueue(r.project(0), uuid.New())
	r.exec(`alter table resonans_app.project_jobs rename to project_jobs_away`)
	w := r.runner(fine)
	w.sweep(r.ctx)
	if w.RunNext(r.ctx) {
		t.Error("did a job it could not read")
	}
	if _, err := r.store.Enqueue(r.ctx, r.project(1), KindExport, uuid.New()); err == nil {
		t.Error("enqueued without a table")
	}
	if _, _, err := r.store.Standing(r.ctx, r.project(2), KindExport, uuid.New()); err == nil {
		t.Error("read without a table")
	}
	r.exec(`alter table resonans_app.project_jobs_away rename to project_jobs`)
	if !w.RunNext(r.ctx) {
		t.Error("did not try again")
	}
	for _, want := range []string{"project.jobs_failed", "project.jobs_sweep_failed"} {
		if !strings.Contains(r.log.String(), want) {
			t.Errorf("log has no %s", want)
		}
	}
}
