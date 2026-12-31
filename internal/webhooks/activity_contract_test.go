package webhooks

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/activity/activitytest"
	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/content"
)

func TestMemoryActivity(t *testing.T) {
	q := memoryQueue(t)
	log := activity.NewMemoryStore()
	q.svc.store.(*MemoryStore).SetActivity(log)
	runActivityContract(t, q, log.Rows)
	runFailedCallContract(t, q, log.Rows)
	runTriesContract(t, q, log.Rows)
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

// runFailedCallContract is what a call that is given up leaves behind, in
// either store: an entry with the pages it told of, and a build that waits
// until somebody deals with it (US-R344).
func runFailedCallContract(t *testing.T, q queueUnderTest, rows func(uuid.UUID) []activity.Row) {
	t.Helper()
	ctx, project := context.Background(), uuid.New()
	ok := func(_ any, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	in := validInput()
	in.Name, in.BodyMode, in.Events = "Build", BodyEmpty, []string{EventPublished, EventUnpublished}
	build, err := q.svc.Create(ctx, project, in)
	ok(build, err)

	change := func(typ string, page uuid.UUID) {
		t.Helper()
		q.record(t, content.Event{ID: uuid.New(), TenantID: project, Type: typ, DocType: "page", DocumentID: page, Slug: "a"})
	}
	call := func(state string, status int) {
		t.Helper()
		q.later(t, project, 2*time.Minute)
		jobs, err := q.Claim(ctx, project, 5, time.Minute)
		if err != nil || len(jobs) != 1 {
			t.Fatalf("claim = %d, %v", len(jobs), err)
		}
		ok(nil, q.Finish(ctx, project, jobs[0].DeliveryID, Result{State: state, Status: &status, Error: "x"}))
	}
	watch := activitytest.Watch{Rows: rows, By: activity.Actor{Kind: activity.BySystem}}
	watch.Expect(t, "so far", project, "webhook.created Build")
	waits := func(what string, status int) {
		t.Helper()
		failed, err := q.svc.FailedBuilds(ctx, project)
		ok(failed, err)
		switch {
		case status == 0 && len(failed) != 0:
			t.Errorf("%s: %+v waits, want nothing", what, failed[0].FailedCall)
		case status != 0 && (len(failed) != 1 || failed[0].FailedCall.Status != status || time.Since(failed[0].FailedCall.At).Abs() > time.Hour):
			t.Errorf("%s: failed = %+v, want one with %d", what, failed, status)
		}
	}

	pages := make([]uuid.UUID, 25)
	for i := range pages {
		pages[i] = uuid.New()
		change(EventPublished, pages[i])
	}
	change(EventPublished, pages[3])
	change(EventUnpublished, uuid.New())
	call(StateFailed, 502)
	newest := []string{pages[3].String()}
	for i := 24; len(newest) < 20; i-- {
		newest = append(newest, pages[i].String())
	}
	watch.Expect(t, "26 publishes of 25 pages, the newest page first", project,
		`webhook.failed Build {"count":25,"pages":["`+strings.Join(newest, `","`)+`"],"status":502}`)
	waits("a call that failed", 502)

	change(EventPublished, pages[0])
	waits("a call that is not sent yet", 502)
	call(StateFailed, 503)
	watch.Expect(t, "one publish", project, `webhook.failed Build {"count":1,"pages":["`+pages[0].String()+`"],"status":503}`)
	waits("the next one failed too", 503)
	change(EventUnpublished, pages[0])
	call(StateSucceeded, 200)
	waits("a later call worked", 0)
	if _, err := q.svc.Retry(ctx, project, build.ID); !errors.Is(err, ErrNothingFailed) {
		t.Fatalf("retry = %v", err)
	}

	fail := func() {
		t.Helper()
		change(EventUnpublished, pages[0])
		call(StateFailed, 500)
		watch.Expect(t, "no page was published", project, `webhook.failed Build {"status":500}`)
		waits("failed again", 500)
	}
	for what, deal := range map[string]func() (any, error){
		"retried": func() (any, error) { return q.svc.Retry(ctx, project, build.ID) },
		"run":     func() (any, error) { return q.svc.Run(ctx, project, build.ID, "e") },
	} {
		fail()
		ok(deal())
		waits(what, 0)
		call(StateSucceeded, 200)
		watch.Expect(t, what, project, "webhook."+what+" Build")
	}

	fail()
	in.Name = "Rebuild"
	ok(q.svc.Update(ctx, project, build.ID, in))
	waits("another name", 500)
	in.Name = "Build"
	ok(q.svc.Update(ctx, project, build.ID, in))
	enabled := false
	in.Enabled = &enabled
	ok(q.svc.Update(ctx, project, build.ID, in))
	waits("turned off", 0)
	enabled = true
	ok(q.svc.Update(ctx, project, build.ID, in))
	waits("turned on again", 0)
	watch.Expect(t, "four changes", project, "webhook.updated Rebuild", "webhook.updated Build", "webhook.updated Build", "webhook.updated Build")
	fail()
	in.URL = "https://other.example/hook"
	ok(q.svc.Update(ctx, project, build.ID, in))
	waits("another address", 0)
	watch.Expect(t, "another address", project, "webhook.updated Build")
	fail()
	ok(nil, q.svc.Delete(ctx, project, build.ID))
	waits("deleted", 0)
}

// runTriesContract sends real calls to a service that is down, in either store
// (US-R335): eight tries with the same growing waits whatever it answers and
// for every webhook, and nothing in Activity or among what waits before the
// last. A retry is one try more, and its failure is told like the first (US-R334).
func runTriesContract(t *testing.T, q queueUnderTest, rows func(uuid.UUID) []activity.Row) {
	t.Helper()
	answers := []int{503, 429, 404, 400, 500, 302, 410, 502}
	calls := 0
	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "7200") // not read
		w.WriteHeader(answers[calls%len(answers)])
		calls++
	}))
	defer down.Close()
	d := NewDispatcher(q, q.svc, NewHTTPSender(nil, time.Second), Policy{}, nil)
	d.jitter = func() float64 { return 0.5 } // exactly the nominal wait

	ctx := context.Background()
	for name, mode := range map[string]string{"Build": BodyEmpty, "Signed": BodyJSON} {
		project := uuid.New()
		target := mustTarget(t, q.svc, project, func(in *Input) { in.Name, in.BodyMode = name, mode })
		watch := activitytest.Watch{Rows: rows, By: activity.Actor{Kind: activity.BySystem}}
		watch.Expect(t, "so far", project, "webhook.created "+name)
		try := func() (Delivery, time.Duration) {
			t.Helper()
			q.due(t, project)
			jobs, err := q.Claim(ctx, project, 1, time.Minute)
			if err != nil || len(jobs) != 1 {
				t.Fatalf("%s: claim = %d, %v", name, len(jobs), err)
			}
			jobs[0].Target.URL = down.URL
			d.deliver(ctx, project, jobs[0])
			log, err := q.Log(ctx, project, target.ID, 1)
			if err != nil || len(log) != 1 {
				t.Fatalf("%s: log = %d, %v", name, len(log), err)
			}
			if log[0].NextAttemptAt == nil {
				return log[0], 0
			}
			return log[0], time.Until(*log[0].NextAttemptAt)
		}
		// Only a build is something to deal with in Activity.
		waits := func(what string, want bool) {
			t.Helper()
			failed, err := q.svc.FailedBuilds(ctx, project)
			if want = want && mode == BodyEmpty; err != nil || (len(failed) == 1) != want {
				t.Errorf("%s, %s: failed builds = %+v, %v; want one: %v", name, what, failed, err, want)
			}
		}

		calls = 0
		page := uuid.New()
		failure := func(status int) string {
			return fmt.Sprintf(`webhook.failed %s {"count":1,"pages":["%s"],"status":%d}`, name, page, status)
		}
		q.record(t, content.Event{ID: uuid.New(), TenantID: project, Type: EventPublished, DocType: "page", DocumentID: page, Slug: "a"})
		for i, want := range []time.Duration{15 * time.Second, 30 * time.Second, time.Minute, 2 * time.Minute, 4 * time.Minute, 8 * time.Minute, 15 * time.Minute} {
			row, wait := try()
			if row.State != StatePending || *row.LastStatus != answers[i] || (wait-want).Abs() > 5*time.Second {
				t.Fatalf("%s, try %d: %s after %d, again in %v; want again in %v", name, i+1, row.State, *row.LastStatus, wait, want)
			}
			waits("between the tries", false)
		}
		watch.Expect(t, "seven tries that failed", project)
		if row, _ := try(); row.State != StateFailed || row.Attempts != 8 {
			t.Fatalf("%s: after the last try = %+v", name, row)
		}
		watch.Expect(t, "the last try", project, failure(502))
		waits("the last try failed", true)

		q.later(t, project, time.Minute)
		if _, err := q.svc.Retry(ctx, project, target.ID); err != nil {
			t.Fatal(err)
		}
		waits("while the retry runs", false)
		if row, _ := try(); row.State != StateFailed {
			t.Fatalf("%s: a retry that failed is %s, want no more tries", name, row.State)
		}
		watch.Expect(t, "a retry that failed", project, "webhook.retried "+name, failure(503))
		waits("the retry failed", true)
	}

	// A failed test is no failure to deal with.
	project := uuid.New()
	target := mustTarget(t, q.svc, project, func(in *Input) { in.BodyMode = BodyEmpty })
	if _, err := q.svc.SendTest(ctx, project, target.ID, "e"); err != nil {
		t.Fatal(err)
	}
	for range 8 {
		q.due(t, project)
		jobs, err := q.Claim(ctx, project, 1, time.Minute)
		if err != nil || len(jobs) != 1 {
			t.Fatalf("claim = %d, %v", len(jobs), err)
		}
		jobs[0].Target.URL = down.URL
		d.deliver(ctx, project, jobs[0])
	}
	if failed, err := q.svc.FailedBuilds(ctx, project); err != nil || len(failed) != 0 || len(rows(project)) != 1 {
		t.Errorf("after a failed test: %+v waits, %v, %d entries", failed, err, len(rows(project)))
	}
}
