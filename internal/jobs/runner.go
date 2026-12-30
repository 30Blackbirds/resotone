package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"sync/atomic"
	"time"
)

// Runner does the jobs, one at a time in each process.
type Runner struct {
	Store    *Store
	Handlers map[Kind]Handler
	Log      *slog.Logger
	// Report is told about a job that failed.
	Report func(error)

	// renewEvery is how often a claim is renewed; 0 is renewInterval.
	renewEvery time.Duration
}

const (
	// renewInterval is also how fresh the progress is that a person sees.
	renewInterval = 5 * time.Second
	sweepInterval = 10 * time.Minute
	// settleTime is how long the last word about a job may take while the
	// process stops.
	settleTime = 5 * time.Second
)

// Run looks for jobs every interval, and at once when this process added one,
// until ctx is done. A job it is on then is given back.
func (r *Runner) Run(ctx context.Context, interval time.Duration) {
	tick := time.NewTicker(interval)
	defer tick.Stop()
	var swept time.Time
	for {
		if time.Since(swept) >= sweepInterval {
			swept = time.Now()
			r.sweep(ctx)
		}
		for ctx.Err() == nil && r.RunNext(ctx) {
		}
		select {
		case <-ctx.Done():
			return
		case <-r.Store.wake:
		case <-tick.C:
		}
	}
}

func (r *Runner) sweep(ctx context.Context) {
	n, err := r.Store.sweep(ctx)
	switch {
	case err != nil && ctx.Err() == nil:
		r.Log.Error("project.jobs_sweep_failed", "err", err)
	case n > 0:
		r.Log.Info("project.job_files_expired", "files", n)
	}
}

// RunNext does one job, if any waits, and reports whether it did.
func (r *Runner) RunNext(ctx context.Context) bool {
	projects, err := r.Store.projectsWith(ctx, claimable)
	if err != nil {
		if ctx.Err() == nil {
			r.Log.Error("project.jobs_failed", "err", err)
		}
		return false
	}
	for _, p := range projects {
		j, err := r.Store.claim(ctx, p, r.Handlers)
		switch {
		case errors.Is(err, ErrNotFound): // another process was first
			continue
		case err != nil:
			if ctx.Err() == nil {
				r.Log.Error("project.jobs_failed", "tenant", p.String(), "err", err)
			}
			continue
		case j.State == Failed:
			r.failed(j, 0, errors.New("the process working on it stopped, each time"))
		default:
			r.do(ctx, j)
		}
		return true
	}
	return false
}

// do runs a claimed job to its end.
func (r *Runner) do(ctx context.Context, j Job) {
	started := time.Now()
	h := r.Handlers[j.Kind]
	r.Log.Info(event(j, "started"), attrs(j)...)
	run, cancel := context.WithTimeout(ctx, MaxRun)
	defer cancel()
	var done, total atomic.Int64
	held := make(chan error, 1)
	go func() { held <- r.hold(run, cancel, j, &done, &total) }()
	size, err := safely(func() (int64, error) {
		return h.Run(run, j, func(d, t int64) { done.Store(d); total.Store(t) })
	})
	timedOut := errors.Is(run.Err(), context.DeadlineExceeded)
	cancel()
	lost := <-held
	// The last word is said also while the process stops. Otherwise there is
	// time to undo a large attempt.
	limit := Lease
	if ctx.Err() != nil {
		limit = settleTime
	}
	settle, stop := context.WithTimeout(context.WithoutCancel(ctx), limit)
	defer stop()
	switch {
	case lost != nil:
		err = lost
	case errors.Is(err, ErrLost):
	case err == nil:
		if err = r.Store.finish(settle, j, size, h); err == nil {
			r.Log.Info(event(j, "finished"), append(attrs(j), "size", SizeBucket(size), "duration_ms", time.Since(started).Milliseconds())...)
		}
	case ctx.Err() != nil:
		if err = r.Store.release(settle, j, h); err == nil {
			r.Log.Info(event(j, "released"), attrs(j)...)
		}
	default:
		j.ErrorCode = CodeInternal
		var f *Failure
		if errors.As(err, &f) {
			j.ErrorCode = f.Code
		} else if timedOut {
			j.ErrorCode = CodeTimeout
		}
		r.failed(j, time.Since(started), err)
		err = r.Store.fail(settle, j, j.ErrorCode, h)
	}
	if errors.Is(err, ErrLost) {
		// Another process has it, or its project is gone.
		r.Log.Warn(event(j, "lost"), attrs(j)...)
		err = r.Store.forget(settle, j)
	}
	if err != nil {
		// The claim runs out, and the job is taken up again then.
		r.Log.Error(event(j, "unrecorded"), append(attrs(j), "err", err)...)
	}
}

// safely makes a panic an error: a job must not take the server down with it,
// and then the next server that picks it up.
func safely(run func() (int64, error)) (size int64, err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("jobs: panic: %v\n%s", p, debug.Stack())
		}
	}()
	return run()
}

// hold renews the claim until ctx is done. When it is lost, or could not be
// renewed for as long as it holds, it stops the work and says so.
func (r *Runner) hold(ctx context.Context, stop context.CancelFunc, j Job, done, total *atomic.Int64) error {
	every := r.renewEvery
	if every == 0 {
		every = renewInterval
	}
	tick := time.NewTicker(every)
	defer tick.Stop()
	last := time.Now()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
		}
		at := time.Now()
		err := r.Store.renew(ctx, j, done.Load(), total.Load())
		switch {
		case err == nil:
			last = at
		case ctx.Err() != nil:
			return nil
		case errors.Is(err, ErrLost) || time.Since(last) > Lease:
			stop()
			return ErrLost
		}
	}
}

func (r *Runner) failed(j Job, took time.Duration, err error) {
	r.Log.Error(event(j, "failed"), append(attrs(j), "code", j.ErrorCode, "duration_ms", took.Milliseconds(), "err", err)...)
	if r.Report != nil {
		r.Report(err)
	}
}

// event is a job's log line: project.export.started.
func event(j Job, what string) string { return "project." + string(j.Kind) + "." + what }

func attrs(j Job) []any {
	return []any{"tenant", j.TenantID.String(), "job", j.ID.String(), "attempt", j.Attempts}
}

// SizeBucket is about how large a file is, for a log that tells sizes apart
// and no project by its exact one.
func SizeBucket(n int64) string {
	const mb = 1 << 20
	switch {
	case n < mb:
		return "<1MB"
	case n < 10*mb:
		return "1-10MB"
	case n < 100*mb:
		return "10-100MB"
	case n < 1024*mb:
		return "100MB-1GB"
	case n < 10*1024*mb:
		return "1-10GB"
	}
	return ">10GB"
}
