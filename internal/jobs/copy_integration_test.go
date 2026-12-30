//go:build integration

package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// copyRig is a job that makes a project, with hooks that write down what they
// are asked and leave the scope changed, as the real ones do.
func copyRig(t *testing.T) (r *rig, source uuid.UUID, start func() Job, handlers func(run) map[Kind]Handler, asked *[]string) {
	r = newRig(t)
	source, asked = r.project(0), &[]string{}
	target := r.project(1)
	start = func() Job {
		var j Job
		err := r.store.inTx(r.ctx, source, func(tx pgx.Tx) (err error) {
			j, err = Add(r.ctx, tx, Job{TenantID: source, Kind: KindCopy, RequestedBy: uuid.New(), TargetID: &target, Input: json.RawMessage(`{"name":"x"}`)})
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return j
	}
	note := func(ctx context.Context, tx pgx.Tx, j Job, what string) error {
		*asked = append(*asked, what)
		return scope(ctx, tx, *j.TargetID)
	}
	handlers = func(do run) map[Kind]Handler {
		return map[Kind]Handler{KindCopy: {
			Run:    do,
			Finish: func(ctx context.Context, tx pgx.Tx, j Job) error { return note(ctx, tx, j, "finish") },
			Undo: func(ctx context.Context, tx pgx.Tx, j Job, last bool) error {
				return note(ctx, tx, j, fmt.Sprint("undo ", last))
			},
		}}
	}
	return r, source, start, handlers, asked
}

// A copy has a target and what was asked for, and its last step is in the
// transaction that says it is done.
func TestACopyIsFinishedWithItsJob(t *testing.T) {
	r, source, start, handlers, asked := copyRig(t)
	j := start()
	w := r.runner(nil)
	w.Handlers = handlers(func(ctx context.Context, j Job, _ func(done, total int64)) (int64, error) {
		return 7, errors.Join(r.store.AddMissing(ctx, j), r.store.AddMissing(ctx, j))
	})
	if !w.RunNext(r.ctx) {
		t.Fatal("no job was done")
	}
	got := r.get(j)
	if got.State != Done || got.Percent() != 100 || got.Missing != 2 || got.StorageKey != "" || !slices.Equal(*asked, []string{"undo false", "finish"}) {
		t.Errorf("after = %+v, asked %v", got, *asked)
	}
	err := r.store.inTx(r.ctx, source, func(tx pgx.Tx) error {
		to, err := CopyTo(r.ctx, tx, *j.TargetID)
		if to.ID != j.ID {
			t.Errorf("copy to the target = %+v", to)
		}
		if _, none := CopyTo(r.ctx, tx, uuid.New()); !errors.Is(none, ErrNotFound) {
			t.Errorf("copy to nothing: %v", none)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	// The last step fails: the job is not done, and is taken up again when the
	// claim has run out.
	*asked = nil
	j = start()
	hs := handlers(fine)
	h := hs[KindCopy]
	h.Finish = func(context.Context, pgx.Tx, Job) error { return errors.New("no") }
	w.Handlers = map[Kind]Handler{KindCopy: h}
	w.RunNext(r.ctx)
	if got := r.get(j); got.State != Running || !slices.Equal(*asked, []string{"undo false"}) {
		t.Errorf("after a last step that failed = %+v", got)
	}
}

// What an attempt made is undone when it ends, and for good after the last.
func TestAnAttemptIsUndone(t *testing.T) {
	r, source, start, handlers, asked := copyRig(t)
	w := r.runner(nil)
	expect := func(what string, want ...string) {
		t.Helper()
		if !slices.Equal(*asked, want) {
			t.Errorf("%s: asked %v, want %v", what, *asked, want)
		}
		*asked = nil
	}
	start()
	w.Handlers = handlers(func(context.Context, Job, func(done, total int64)) (int64, error) { return 0, errors.New("boom") })
	w.RunNext(r.ctx)
	expect("a failure", "undo false", "undo true")

	j := start()
	ctx, stop := context.WithCancel(r.ctx)
	w.Handlers = handlers(func(ctx context.Context, _ Job, _ func(done, total int64)) (int64, error) {
		stop()
		return 0, ctx.Err()
	})
	w.RunNext(ctx)
	expect("a stop", "undo false", "undo false")

	for range MaxAttempts {
		if _, err := r.store.claim(r.ctx, source, handlers(fine)); err != nil {
			t.Fatal(err)
		}
		r.die(j)
	}
	w.RunNext(r.ctx)
	expect("processes that died", "undo false", "undo false", "undo false", "undo true")
	if got := r.get(j); got.State != Failed || got.ErrorCode != CodeInterrupted {
		t.Errorf("after = %+v", got)
	}
}

// Deleting the project waits for the copy, and is told of one it ended.
func TestEndTellsOfTheCopy(t *testing.T) {
	r, source, start, handlers, _ := copyRig(t)
	j := start()
	end := func() (left []Job, err error) {
		_ = r.store.inTx(r.ctx, source, func(tx pgx.Tx) error { left, err = End(r.ctx, tx, source); return err })
		return left, err
	}
	if left, err := end(); !errors.Is(err, ErrActive) || len(left) != 1 || left[0].Kind != KindCopy {
		t.Errorf("while it waits: %+v, %v", left, err)
	}
	if _, err := r.store.claim(r.ctx, source, handlers(fine)); err != nil {
		t.Fatal(err)
	}
	r.die(j)
	if left, err := end(); err != nil || len(left) != 1 || *left[0].TargetID != *j.TargetID {
		t.Errorf("a dead one: %+v, %v", left, err)
	}
	if left, err := end(); err != nil || len(left) != 0 || r.get(j).State != Failed {
		t.Errorf("after that: %+v, %v", left, err)
	}
}
