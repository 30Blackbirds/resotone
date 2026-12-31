package webhooks

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/activity/activitytest"
	"github.com/30blackbirds/resotone/internal/auth"
)

func TestMemoryActivity(t *testing.T) {
	q := memoryQueue(t)
	log := activity.NewMemoryStore()
	q.svc.store.(*MemoryStore).SetActivity(log)
	runActivityContract(t, q, log.Rows)
}

// runActivityContract is what webhooks write in Activity (US-R341), in either
// store: the changes by the person, and a call that is given up by the system.
func runActivityContract(t *testing.T, q queueUnderTest, rows func(uuid.UUID) []activity.Row) {
	t.Helper()
	project, person := uuid.New(), uuid.New()
	ctx := auth.WithActor(context.Background(), auth.Actor{Sub: "s", UserID: person})
	watch := activitytest.Watch{Rows: rows}
	by := func(kind activity.ActorKind, id uuid.UUID, what string, want ...string) {
		t.Helper()
		watch.By = activity.Actor{Kind: kind, Person: id}
		watch.Expect(t, what, project, want...)
	}
	expect := func(what string, want ...string) {
		t.Helper()
		by(activity.ByPerson, person, what, want...)
	}
	ok := func(_ any, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}

	in := validInput()
	made, err := q.svc.Create(ctx, project, in)
	ok(made, err)
	expect("create", `webhook.created Site rebuild`)
	ok(q.svc.Update(ctx, project, made.ID, in))
	expect("the same again")
	in.Name = "Rebuild"
	ok(q.svc.Update(ctx, project, made.ID, in))
	expect("another name", `webhook.updated Rebuild`)
	ok(q.svc.RenewSecret(ctx, project, made.ID))
	expect("a new secret", `webhook.secret_renewed Rebuild`)
	in.Secret, in.URL = ptr("another-value-for-tests-1234"), "https://other.example/hook"
	ok(q.svc.Update(ctx, project, made.ID, in))
	expect("another address and secret", `webhook.updated Rebuild`, `webhook.secret_renewed Rebuild`)
	in.Secret = ptr("")
	ok(q.svc.Update(ctx, project, made.ID, in))
	expect("no secret", `webhook.updated Rebuild`)

	in = validInput()
	in.Name, in.BodyMode = "Build", BodyEmpty
	build, err := q.svc.Create(ctx, project, in)
	ok(build, err)
	expect("a build hook", `webhook.created Build`)
	finish := func(state string, status *int, notSent bool) {
		t.Helper()
		q.due(t, project)
		jobs, err := q.Claim(context.Background(), project, 1, time.Minute)
		if err != nil || len(jobs) != 1 {
			t.Fatalf("claim = %d, %v", len(jobs), err)
		}
		// Told twice, as when a slow server's lease runs out.
		for range 2 {
			ok(nil, q.Finish(context.Background(), project, jobs[0].DeliveryID,
				Result{State: state, Status: status, Error: "http 500 from https://other.example/hook", NotSent: notSent, NextAttempt: time.Now()}))
		}
	}
	ok(q.svc.Run(ctx, project, build.ID, "e"))
	expect("run", `webhook.run Build`)
	ok(q.svc.Run(ctx, project, build.ID, "e"))
	expect("run, pressed twice")
	finish(StatePending, ptr(500), false)
	expect("a try that failed")
	finish(StateFailed, ptr(500), false)
	by(activity.BySystem, uuid.Nil, "the last try", `webhook.failed Build {"status":500}`)
	q.later(t, project, time.Minute)
	ok(q.svc.Retry(ctx, project, build.ID))
	expect("retry", `webhook.retried Build`)
	finish(StateFailed, nil, false)
	by(activity.BySystem, uuid.Nil, "no answer", `webhook.failed Build {"status":0}`)
	q.later(t, project, time.Minute)
	ok(q.svc.Retry(ctx, project, build.ID))
	expect("retry again", `webhook.retried Build`)
	finish(StateSucceeded, ptr(200), false)
	expect("a call that worked")
	q.later(t, project, time.Minute)
	if _, err := q.svc.Retry(ctx, project, build.ID); !errors.Is(err, ErrNothingFailed) {
		t.Fatalf("retry of nothing = %v", err)
	}
	expect("nothing to retry")

	ok(q.svc.SendTest(ctx, project, build.ID, "e"))
	finish(StateFailed, ptr(500), false)
	expect("a test that failed")
	ok(q.svc.Run(ctx, project, build.ID, "e"))
	expect("run once more", `webhook.run Build`)
	finish(StateFailed, nil, true)
	expect("a call that was dropped")

	ok(nil, q.svc.Delete(ctx, project, build.ID))
	expect("delete", `webhook.deleted Build`)
	if err := q.svc.Delete(ctx, project, build.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete again = %v", err)
	}
	expect("delete again")
}
