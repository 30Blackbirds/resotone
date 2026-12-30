package webhooks

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

// buildHook makes a target that gets an empty POST.
func buildHook(in *Input) { in.BodyMode = BodyEmpty }

// runCallCases is what a build hook, a call by hand and the last call need of a
// queue, on any of them.
func runCallCases(t *testing.T, q queueUnderTest) {
	ctx := context.Background()
	claim := func(t *testing.T, tenant uuid.UUID) []Job {
		t.Helper()
		jobs, err := q.Claim(ctx, tenant, 20, time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		return jobs
	}
	finish := func(t *testing.T, tenant uuid.UUID, j Job, state string, status int) {
		t.Helper()
		r := Result{State: state, Status: &status, NextAttempt: time.Now().Add(15 * time.Second)}
		if state != StateSucceeded {
			r.Error = "http 502"
		}
		if err := q.Finish(ctx, tenant, j.DeliveryID, r); err != nil {
			t.Fatal(err)
		}
	}
	log := func(t *testing.T, tenant, target uuid.UUID) []Delivery {
		t.Helper()
		rows, err := q.svc.Log(ctx, tenant, target, 0)
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}

	t.Run("a build hook gets one call for all that happened within a minute (US-R372)", func(t *testing.T) {
		tenant := uuid.New()
		hook, other := mustTarget(t, q.svc, tenant, buildHook), mustTarget(t, q.svc, tenant, buildHook)
		signed := mustTarget(t, q.svc, tenant, nil)
		last := changeEvent(tenant, EventUnpublished, "post")
		q.record(t, changeEvent(tenant, EventPublished, "post"))
		q.record(t, changeEvent(tenant, EventPublished, "post"))
		q.later(t, tenant, 30*time.Second)
		q.record(t, last)

		// Signed JSON is one call for each, at once; the build hooks wait.
		jobs := claim(t, tenant)
		if len(jobs) != 3 || slices.ContainsFunc(jobs, func(j Job) bool { return j.Target.ID != signed.ID }) {
			t.Fatalf("claimed %d at once; want the three of the signed target", len(jobs))
		}
		q.later(t, tenant, 31*time.Second)
		jobs = claim(t, tenant)
		if len(jobs) != 2 || jobs[0].Target.ID == jobs[1].Target.ID {
			t.Fatalf("claimed %d when the minute ended; want one for each build hook", len(jobs))
		}
		for _, hook := range []Target{hook, other} {
			rows := log(t, tenant, hook.ID)
			if len(rows) != 1 || rows[0].Changes != 3 || rows[0].Event.ID != last.ID {
				t.Fatalf("log = %+v; want one call that tells of 3 changes, the last being %s", rows, last.ID)
			}
		}
	})

	t.Run("a build hook gets no two calls within a minute, saved drafts included (US-R372)", func(t *testing.T) {
		tenant := uuid.New()
		hook := mustTarget(t, q.svc, tenant, func(in *Input) { in.BodyMode, in.Events = BodyEmpty, []string{EventDraftSaved} })
		calls := 0
		for range 12 { // two minutes of saving every ten seconds
			q.record(t, changeEvent(tenant, EventDraftSaved, "post"))
			// Also a change that was long in being stored: due as it is seen.
			q.due(t, tenant)
			for _, j := range claim(t, tenant) {
				calls++
				finish(t, tenant, j, StateSucceeded, 200)
			}
			q.later(t, tenant, 10*time.Second)
		}
		if calls != 2 {
			t.Fatalf("%d calls in two minutes, want 2", calls)
		}
		told := 0
		for _, row := range log(t, tenant, hook.ID) {
			told += row.Changes
		}
		if told != 12 {
			t.Fatalf("the log tells of %d changes, want 12", told)
		}
	})

	t.Run("a newer call takes the place of one that is tried again", func(t *testing.T) {
		tenant := uuid.New()
		hook := mustTarget(t, q.svc, tenant, buildHook)
		q.record(t, changeEvent(tenant, EventPublished, "post"))
		q.later(t, tenant, time.Minute)
		first := claim(t, tenant)
		finish(t, tenant, first[0], StatePending, 502)
		q.record(t, changeEvent(tenant, EventPublished, "post"))
		q.later(t, tenant, time.Minute)
		second := claim(t, tenant)
		if len(second) != 1 || second[0].DeliveryID == first[0].DeliveryID {
			t.Fatalf("claimed %+v; want the newer call alone", second)
		}
		i := slices.IndexFunc(log(t, tenant, hook.ID), func(d Delivery) bool { return d.ID == first[0].DeliveryID })
		if row := log(t, tenant, hook.ID)[i]; row.State != StateFailed || row.LastError != replacedByNewer {
			t.Fatalf("the older call = %+v", row)
		}
	})

	t.Run("a bundled call that fails is tried again as one call (US-R335)", func(t *testing.T) {
		tenant := uuid.New()
		mustTarget(t, q.svc, tenant, buildHook)
		q.record(t, changeEvent(tenant, EventPublished, "post"))
		q.record(t, changeEvent(tenant, EventPublished, "post"))
		q.later(t, tenant, time.Minute)
		first := claim(t, tenant)
		finish(t, tenant, first[0], StatePending, 503)
		q.later(t, tenant, 16*time.Second)
		if again := claim(t, tenant); len(again) != 1 || again[0].DeliveryID != first[0].DeliveryID || again[0].Attempt != 2 {
			t.Fatalf("second attempt = %+v", again)
		}
	})

	t.Run("changes that waited when a build hook became signed JSON are told one by one", func(t *testing.T) {
		tenant := uuid.New()
		hook := mustTarget(t, q.svc, tenant, buildHook)
		q.record(t, changeEvent(tenant, EventPublished, "post"))
		q.record(t, changeEvent(tenant, EventDeleted, "post"))
		if _, err := q.svc.Update(ctx, tenant, hook.ID, validInput()); err != nil {
			t.Fatal(err)
		}
		q.later(t, tenant, time.Minute)
		if jobs := claim(t, tenant); len(jobs) != 2 {
			t.Fatalf("claimed %d, want 2", len(jobs))
		}
	})

	t.Run("run starts one build at once, whatever waits (US-R333)", func(t *testing.T) {
		tenant := uuid.New()
		hook := mustTarget(t, q.svc, tenant, buildHook)
		q.record(t, changeEvent(tenant, EventPublished, "post"))
		row, err := q.svc.Run(ctx, tenant, hook.ID, "user-1")
		if err != nil || row.Event.Type != EventRun || row.State != StatePending {
			t.Fatalf("run = %+v, %v", row, err)
		}
		again, err := q.svc.Run(ctx, tenant, hook.ID, "user-1")
		if err != nil || again.ID != row.ID {
			t.Fatalf("pressed twice = %+v, %v; want the same call", again, err)
		}
		jobs := claim(t, tenant)
		if len(jobs) != 1 || jobs[0].DeliveryID != row.ID || jobs[0].Event.Editor != "user-1" {
			t.Fatalf("claimed %+v; want the run alone", jobs)
		}
		q.later(t, tenant, ManualEvery)
		if next, err := q.svc.Run(ctx, tenant, hook.ID, "user-1"); err != nil || next.ID == row.ID {
			t.Fatalf("a later run = %+v, %v; want a new call", next, err)
		}
	})

	t.Run("run is refused for what starts no build", func(t *testing.T) {
		tenant := uuid.New()
		signed := mustTarget(t, q.svc, tenant, nil)
		off := mustTarget(t, q.svc, tenant, func(in *Input) { in.BodyMode, in.Enabled = BodyEmpty, ptr(false) })
		for target, want := range map[uuid.UUID]error{signed.ID: ErrNotBuildHook, off.ID: ErrDisabled, uuid.New(): ErrNotFound} {
			if _, err := q.svc.Run(ctx, tenant, target, "user-1"); !errors.Is(err, want) {
				t.Errorf("run = %v, want %v", err, want)
			}
		}
		if _, err := q.svc.Run(ctx, uuid.New(), signed.ID, "user-1"); !errors.Is(err, ErrNotFound) {
			t.Errorf("another project's run = %v", err)
		}
	})

	t.Run("the last call is kept with the target until its address changes (US-R332, US-R333)", func(t *testing.T) {
		tenant := uuid.New()
		target := mustTarget(t, q.svc, tenant, nil)
		if target.LastCall != nil {
			t.Fatalf("last call of a new target = %+v", target.LastCall)
		}
		q.record(t, changeEvent(tenant, EventPublished, "post"))
		finish(t, tenant, claim(t, tenant)[0], StateFailed, 502)
		got, _ := q.svc.Get(ctx, tenant, target.ID)
		if c := got.LastCall; c == nil || c.State != StateFailed || c.Status == nil || *c.Status != 502 || c.Error != "http 502" || c.Attempts != 1 || c.At.IsZero() {
			t.Fatalf("last call = %+v", c)
		}
		in := validInput()
		in.Name = "Renamed"
		if got, _ = q.svc.Update(ctx, tenant, target.ID, in); got.LastCall == nil {
			t.Fatal("a new name removed the last call")
		}
		in.URL = "https://hooks.example.org/other"
		if got, _ = q.svc.Update(ctx, tenant, target.ID, in); got.LastCall != nil {
			t.Fatalf("a new address kept the last call %+v", got.LastCall)
		}
	})

	t.Run("retry sends the call that failed again, with the same id (US-R334)", func(t *testing.T) {
		tenant := uuid.New()
		target := mustTarget(t, q.svc, tenant, nil)
		if _, err := q.svc.Retry(ctx, tenant, target.ID); !errors.Is(err, ErrNothingFailed) {
			t.Fatalf("retry before any call = %v", err)
		}
		ev := changeEvent(tenant, EventPublished, "post")
		q.record(t, ev)
		first := claim(t, tenant)[0]
		finish(t, tenant, first, StateFailed, 502)
		row, err := q.svc.Retry(ctx, tenant, target.ID)
		if err != nil || row.ID != first.DeliveryID || row.State != StatePending || row.CompletedAt != nil {
			t.Fatalf("retry = %+v, %v", row, err)
		}
		if _, err := q.svc.Retry(ctx, tenant, target.ID); !errors.Is(err, ErrTooSoon) {
			t.Fatalf("pressed twice = %v, want ErrTooSoon", err)
		}
		jobs := claim(t, tenant)
		if len(jobs) != 1 || jobs[0].DeliveryID != first.DeliveryID || jobs[0].Event.ID != ev.ID {
			t.Fatalf("claimed %+v", jobs)
		}
		finish(t, tenant, jobs[0], StateSucceeded, 200)
		got, _ := q.svc.Get(ctx, tenant, target.ID)
		if got.LastCall.State != StateSucceeded || got.LastCall.Error != "" || got.LastCall.Attempts != 2 {
			t.Fatalf("last call after the retry = %+v", got.LastCall)
		}
		q.later(t, tenant, ManualEvery)
		if _, err := q.svc.Retry(ctx, tenant, target.ID); !errors.Is(err, ErrNothingFailed) {
			t.Fatalf("retry after a success = %v", err)
		}
		// The refusal took no turn from a person who asks for something else.
		if _, err := q.svc.Retry(ctx, tenant, target.ID); !errors.Is(err, ErrNothingFailed) {
			t.Fatalf("and again = %v", err)
		}
	})

	t.Run("two people who run it at once start one build", func(t *testing.T) {
		tenant := uuid.New()
		hook := mustTarget(t, q.svc, tenant, buildHook)
		started := make(chan uuid.UUID, 8)
		for i := range cap(started) {
			go func() {
				d, err := q.svc.Run(ctx, tenant, hook.ID, fmt.Sprint("user-", i))
				if err != nil {
					t.Error(err)
				}
				started <- d.ID
			}()
		}
		calls := map[uuid.UUID]bool{}
		for range cap(started) {
			calls[<-started] = true
		}
		if rows, _ := q.svc.Log(ctx, tenant, hook.ID, 0); len(calls) != 1 || len(rows) != 1 {
			t.Errorf("%d calls were answered with, %d are in the log; want 1", len(calls), len(rows))
		}
	})

	t.Run("a run right after a retry is refused", func(t *testing.T) {
		tenant := uuid.New()
		hook := mustTarget(t, q.svc, tenant, buildHook)
		q.record(t, changeEvent(tenant, EventPublished, "post"))
		q.later(t, tenant, time.Minute)
		finish(t, tenant, claim(t, tenant)[0], StateFailed, 502)
		if _, err := q.svc.Retry(ctx, tenant, hook.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := q.svc.Run(ctx, tenant, hook.ID, "user-1"); !errors.Is(err, ErrTooSoon) {
			t.Fatalf("run = %v, want ErrTooSoon", err)
		}
	})

	t.Run("a target that is off is not tried again by hand", func(t *testing.T) {
		tenant := uuid.New()
		off := mustTarget(t, q.svc, tenant, func(in *Input) { in.Enabled = ptr(false) })
		if _, err := q.svc.Retry(ctx, tenant, off.ID); !errors.Is(err, ErrDisabled) {
			t.Fatalf("retry = %v", err)
		}
	})
}

// US-R335: a build somebody started by hand is not tried again by itself.
func TestARunIsTriedOnce(t *testing.T) {
	r := newRig(t, Policy{}, func(int, *http.Request) (int, error) { return 502, nil })
	tenant := uuid.New()
	hook := mustTarget(t, r.q.svc, tenant, buildHook)
	if _, err := r.q.svc.Run(context.Background(), tenant, hook.ID, "user-1"); err != nil {
		t.Fatal(err)
	}
	r.pass(t)
	r.clock.add(time.Hour)
	r.pass(t)
	if row := r.row(t, tenant, hook); len(r.sender.requests) != 1 || row.State != StateFailed || row.LastError != "http 502" {
		t.Fatalf("%d requests, row = %+v", len(r.sender.requests), row)
	}
	if req := r.sender.requests[0]; r.sender.bodies[0] != "" || req.Header.Get(HeaderEvent) != EventRun || req.Header.Get(HeaderSignature) != "" {
		t.Errorf("a build hook got body %q, headers %v", r.sender.bodies[0], req.Header)
	}
}

// A delivery that was never sent is not the target's last call.
func TestADroppedCallIsNoLastCall(t *testing.T) {
	r := newRig(t, Policy{}, func(int, *http.Request) (int, error) { return 200, nil })
	ctx, tenant := context.Background(), uuid.New()
	target := mustTarget(t, r.q.svc, tenant, nil)
	r.q.record(t, changeEvent(tenant, EventPublished, "post"))
	off := validInput()
	off.Enabled = ptr(false)
	if _, err := r.q.svc.Update(ctx, tenant, target.ID, off); err != nil {
		t.Fatal(err)
	}
	r.pass(t)
	if got, _ := r.q.svc.Get(ctx, tenant, target.ID); len(r.sender.requests) != 0 || got.LastCall != nil {
		t.Fatalf("%d requests, last call %+v", len(r.sender.requests), got.LastCall)
	}
}

// US-R331: signed JSON always has a secret; it is given out once and can be
// replaced.
func TestTheSecretOfSignedJSON(t *testing.T) {
	ctx, s, tenant := context.Background(), newService(t), uuid.New()
	made, err := s.Create(ctx, tenant, validInput())
	if err != nil {
		t.Fatal(err)
	}
	if stored, err := s.Secret(made.Target); err != nil || stored != made.Secret || !strings.HasPrefix(stored, secretPrefix) || len(stored) < 40 {
		t.Fatalf("stored %q, answered %q, %v", stored, made.Secret, err)
	}
	other, _ := s.Create(ctx, tenant, validInput())
	if other.Secret == made.Secret {
		t.Error("two targets have one secret")
	}
	own := validInput()
	own.Secret = ptr("signing-value-for-tests-wxyz")
	if got, _ := s.Create(ctx, tenant, own); got.Secret != "" || !got.HasSecret {
		t.Errorf("a secret of one's own came back: %+v", got)
	}
	renewed, err := s.RenewSecret(ctx, tenant, made.ID)
	if err != nil || renewed.Secret == made.Secret {
		t.Fatalf("renewed = %+v, %v", renewed, err)
	}
	now, _ := s.Get(ctx, tenant, made.ID)
	if stored, _ := s.Secret(now); stored != renewed.Secret {
		t.Error("the old secret still signs")
	}
	in := validInput()
	in.BodyMode = BodyEmpty
	hook, err := s.Create(ctx, tenant, in)
	if err != nil || hook.Secret != "" || hook.HasSecret {
		t.Fatalf("a build hook = %+v, %v; want no secret", hook, err)
	}
	if _, err := s.RenewSecret(ctx, tenant, hook.ID); !errors.Is(err, ErrNotSigned) {
		t.Errorf("renewing a build hook's secret = %v", err)
	}
	if _, err := s.RenewSecret(ctx, uuid.New(), made.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("another project renews = %v", err)
	}
}

// The header's value is given for one server: another path may keep it, another
// server has it typed again.
func TestTheHeaderValueIsAskedForAgainOnAnotherServer(t *testing.T) {
	ctx, s, tenant := context.Background(), newService(t), uuid.New()
	in := validInput()
	in.HeaderName, in.HeaderValue = "Authorization", ptr("header-value-for-tests-9876")
	target, err := s.Create(ctx, tenant, in)
	if err != nil {
		t.Fatal(err)
	}
	in.HeaderValue = nil
	for url, same := range map[string]bool{
		"https://hooks.example.org/other":     true,
		"https://HOOKS.example.org:443/build": true,
		"https://hooks.example.org:8443/":     false,
		"https://other.example.org/build":     false,
	} {
		in.URL = url
		_, err := s.Update(ctx, tenant, target.ID, in)
		if same != (err == nil) || (!same && !errors.Is(err, ErrInvalid)) {
			t.Errorf("%s without the value = %v", url, err)
		}
	}
	in.URL, in.HeaderValue = "https://other.example.org/build", ptr("header-value-for-tests-1234")
	if got, err := s.Update(ctx, tenant, target.ID, in); err != nil || got.HeaderHint != "…1234" {
		t.Errorf("with the value = %+v, %v", got, err)
	}
}

func TestBuildsListsWhatStartsABuild(t *testing.T) {
	ctx, s, tenant := context.Background(), newService(t), uuid.New()
	mustTarget(t, s, tenant, nil)
	mustTarget(t, s, tenant, func(in *Input) { in.BodyMode, in.Enabled = BodyEmpty, ptr(false) })
	if got, err := s.Builds(ctx, tenant); err != nil || got == nil || len(got) != 0 {
		t.Fatalf("builds = %#v, %v; want none", got, err)
	}
	mustTarget(t, s, tenant, func(in *Input) { in.BodyMode, in.ContentTypes = BodyEmpty, []string{"post"} })
	got, err := s.Builds(ctx, tenant)
	if err != nil || len(got) != 1 || !slices.Contains(got[0].Events, EventPublished) || !slices.Equal(got[0].ContentTypes, []string{"post"}) {
		t.Fatalf("builds = %+v, %v", got, err)
	}
}
