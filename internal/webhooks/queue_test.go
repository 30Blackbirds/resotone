package webhooks

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/content"
)

// queueUnderTest is a Queue with the two ways events get into it, so the same
// cases run on the in-memory queue and on Postgres.
type queueUnderTest struct {
	Queue
	svc *Service
	// record stores ev for the targets that want it, as a change would.
	record func(t *testing.T, ev content.Event)
	test   func(ctx context.Context, ev Event, target uuid.UUID) error
	// age moves every event of the tenant d into the past.
	age func(t *testing.T, tenant uuid.UUID, d time.Duration)
	// later lets d pass for the tenant's deliveries and for what its targets
	// remember of their last calls.
	later func(t *testing.T, tenant uuid.UUID, d time.Duration)
	// due ends the wait of every pending delivery of the tenant.
	due func(t *testing.T, tenant uuid.UUID)
}

func memoryQueue(t *testing.T) queueUnderTest {
	t.Helper()
	store := NewMemoryStore()
	sealer, err := NewSealer(testKey)
	if err != nil {
		t.Fatal(err)
	}
	q := NewMemoryQueue(store)
	svc := NewService(store, sealer)
	svc.SetQueue(q)
	return queueUnderTest{
		Queue: q, svc: svc,
		record: func(_ *testing.T, ev content.Event) { q.Record(context.Background(), ev) },
		test:   q.EnqueueTest,
		age: func(_ *testing.T, tenant uuid.UUID, d time.Duration) {
			q.mu.Lock()
			defer q.mu.Unlock()
			for id, ev := range q.events {
				if ev.TenantID == tenant {
					ev.OccurredAt = ev.OccurredAt.Add(-d)
					q.events[id] = ev
				}
			}
		},
		later: func(_ *testing.T, tenant uuid.UUID, d time.Duration) {
			q.mu.Lock()
			defer q.mu.Unlock()
			for _, row := range q.deliveries {
				if row.tenant == tenant {
					row.next, row.CreatedAt = row.next.Add(-d), row.CreatedAt.Add(-d)
				}
			}
			for _, clock := range []map[uuid.UUID]time.Time{q.bundled, q.manual} {
				for id, at := range clock {
					clock[id] = at.Add(-d)
				}
			}
		},
		due: func(_ *testing.T, tenant uuid.UUID) {
			q.mu.Lock()
			defer q.mu.Unlock()
			for _, d := range q.deliveries {
				if d.tenant == tenant {
					d.next = q.now()
				}
			}
		},
	}
}

func changeEvent(tenant uuid.UUID, typ, docType string) content.Event {
	return content.Event{
		ID: uuid.New(), TenantID: tenant, Type: typ, DocType: docType, DocumentID: uuid.New(),
		Slug: "hello", PreviousSlug: "hello-before", Version: 3, Locales: []string{"da"}, Editor: "user-1",
	}
}

func mustTarget(t *testing.T, svc *Service, tenant uuid.UUID, change func(*Input)) Target {
	t.Helper()
	in := validInput()
	in.Events = []string{EventPublished, EventUnpublished, EventDeleted}
	if change != nil {
		change(&in)
	}
	got, err := svc.Create(context.Background(), tenant, in)
	if err != nil {
		t.Fatal(err)
	}
	return got.Target
}

func runQueueCases(t *testing.T, q queueUnderTest) {
	ctx := context.Background()

	t.Run("an event goes to the targets that want it and to no other", func(t *testing.T) {
		tenant, other := uuid.New(), uuid.New()
		all := mustTarget(t, q.svc, tenant, nil)
		posts := mustTarget(t, q.svc, tenant, func(in *Input) { in.ContentTypes = []string{"post"} })
		deletes := mustTarget(t, q.svc, tenant, func(in *Input) { in.Events = []string{EventDeleted} })
		off := mustTarget(t, q.svc, tenant, func(in *Input) { in.Enabled = ptr(false) })
		foreign := mustTarget(t, q.svc, other, nil)

		q.record(t, changeEvent(tenant, EventPublished, "page"))
		logLen := func(tn uuid.UUID, target Target) int {
			t.Helper()
			rows, err := q.svc.Log(ctx, tn, target.ID, 0)
			if err != nil {
				t.Fatal(err)
			}
			return len(rows)
		}
		got := []int{logLen(tenant, all), logLen(tenant, posts), logLen(tenant, deletes), logLen(tenant, off), logLen(other, foreign)}
		if !slices.Equal(got, []int{1, 0, 0, 0, 0}) {
			t.Fatalf("deliveries per target [all, posts-only, deletes-only, disabled, other tenant] = %v; want [1 0 0 0 0]", got)
		}
		q.record(t, changeEvent(tenant, EventDeleted, "post"))
		got = []int{logLen(tenant, all), logLen(tenant, posts), logLen(tenant, deletes), logLen(tenant, off), logLen(other, foreign)}
		if !slices.Equal(got, []int{2, 1, 1, 0, 0}) {
			t.Fatalf("after a deleted post = %v; want [2 1 1 0 0]", got)
		}
	})

	t.Run("claim leases, finish records, the log shows it", func(t *testing.T) {
		tenant := uuid.New()
		target := mustTarget(t, q.svc, tenant, func(in *Input) { in.Secret = ptr("signing-value-for-tests-wxyz") })
		ev := changeEvent(tenant, EventPublished, "post")
		q.record(t, ev)

		due, err := q.DueTenants(ctx, 1000)
		if err != nil || !slices.Contains(due, tenant) {
			t.Fatalf("due tenants = %v, %v; want them to include %s", due, err, tenant)
		}
		jobs, err := q.Claim(ctx, tenant, 10, time.Minute)
		if err != nil || len(jobs) != 1 {
			t.Fatalf("claim = %d jobs, %v", len(jobs), err)
		}
		j := jobs[0]
		if j.Attempt != 1 || j.Event.ID != ev.ID || j.Event.Type != EventPublished || j.Event.DocType != "post" ||
			j.Event.DocumentID != ev.DocumentID || j.Event.Slug != "hello" || j.Event.PreviousSlug != "hello-before" || j.Event.Version != 3 ||
			j.Event.Editor != "user-1" || !slices.Equal(j.Event.Locales, []string{"da"}) ||
			j.Event.TenantID != tenant || j.Event.OccurredAt.IsZero() || j.Target.ID != target.ID || j.Target.URL != target.URL {
			t.Fatalf("job = %+v", j)
		}
		if s, err := q.svc.Secret(j.Target); err != nil || s != "signing-value-for-tests-wxyz" {
			t.Fatalf("the claimed target's secret = %q, %v", s, err)
		}
		// Leased: a second claim gets nothing, and the tenant is not due.
		if again, _ := q.Claim(ctx, tenant, 10, time.Minute); len(again) != 0 {
			t.Fatalf("a leased delivery was claimed again: %+v", again)
		}
		if due, _ := q.DueTenants(ctx, 1000); slices.Contains(due, tenant) {
			t.Fatal("the tenant is due while its only delivery is leased")
		}

		// A retry: pending again, due in the past so it can be claimed at once.
		status := 503
		if err := q.Finish(ctx, tenant, j.DeliveryID, Result{
			State: StatePending, Status: &status, Error: "http 503", Duration: 40 * time.Millisecond,
			NextAttempt: time.Now().Add(-time.Second),
		}); err != nil {
			t.Fatal(err)
		}
		rows, _ := q.svc.Log(ctx, tenant, target.ID, 0)
		if len(rows) != 1 || rows[0].State != StatePending || rows[0].Attempts != 1 || rows[0].LastStatus == nil ||
			*rows[0].LastStatus != 503 || rows[0].LastError != "http 503" || rows[0].NextAttemptAt == nil ||
			rows[0].CompletedAt != nil || rows[0].ID != j.DeliveryID || rows[0].Event.ID != ev.ID ||
			rows[0].Event.Type != EventPublished || rows[0].Event.Slug != "hello" || rows[0].Event.PreviousSlug != "hello-before" || rows[0].LastDuration == nil || *rows[0].LastDuration != 40 {
			t.Fatalf("log after a failed attempt = %+v", rows)
		}
		jobs, _ = q.Claim(ctx, tenant, 10, time.Minute)
		if len(jobs) != 1 || jobs[0].Attempt != 2 || jobs[0].DeliveryID != j.DeliveryID {
			t.Fatalf("second claim = %+v; want the same delivery, attempt 2", jobs)
		}
		ok := 204
		if err := q.Finish(ctx, tenant, j.DeliveryID, Result{State: StateSucceeded, Status: &ok}); err != nil {
			t.Fatal(err)
		}
		rows, _ = q.svc.Log(ctx, tenant, target.ID, 0)
		if rows[0].State != StateSucceeded || rows[0].Attempts != 2 || rows[0].LastError != "" || rows[0].CompletedAt == nil || rows[0].NextAttemptAt != nil {
			t.Fatalf("log after success = %+v", rows[0])
		}
		if jobs, _ := q.Claim(ctx, tenant, 10, time.Minute); len(jobs) != 0 {
			t.Fatal("a finished delivery was claimed")
		}
	})

	t.Run("a saved draft waits, and a publish of that document drops it (US-R130 AC-4)", func(t *testing.T) {
		tenant := uuid.New()
		target := mustTarget(t, q.svc, tenant, func(in *Input) { in.Events = []string{EventDraftSaved, EventPublished} })
		// A target that did not ask gets none.
		others := mustTarget(t, q.svc, tenant, nil)
		saved, other := changeEvent(tenant, EventDraftSaved, "post"), changeEvent(tenant, EventDraftSaved, "post")
		q.record(t, saved)
		q.record(t, other)
		if jobs, _ := q.Claim(ctx, tenant, 10, time.Minute); len(jobs) != 0 {
			t.Fatalf("a saved draft was sent at once: %+v", jobs)
		}
		rows, _ := q.svc.Log(ctx, tenant, target.ID, 0)
		if len(rows) != 2 || rows[0].NextAttemptAt == nil || rows[0].NextAttemptAt.Sub(rows[0].CreatedAt).Round(time.Second) != draftHold {
			t.Fatalf("log of two saved drafts = %+v; want both waiting %s", rows, draftHold)
		}
		if rows, _ := q.svc.Log(ctx, tenant, others.ID, 0); len(rows) != 0 {
			t.Fatalf("a target that did not ask got %+v", rows)
		}

		published := changeEvent(tenant, EventPublished, "post")
		published.DocumentID = saved.DocumentID
		q.record(t, published)
		rows, _ = q.svc.Log(ctx, tenant, target.ID, 0)
		var left []uuid.UUID
		for _, r := range rows {
			left = append(left, r.Event.ID)
		}
		if len(left) != 2 || !slices.Contains(left, published.ID) || !slices.Contains(left, other.ID) {
			t.Fatalf("after the publish the log has %v; want the publish and the other document's draft", left)
		}
	})

	t.Run("a saved draft that was sent stays in the log when the document is published", func(t *testing.T) {
		tenant := uuid.New()
		target := mustTarget(t, q.svc, tenant, func(in *Input) { in.Events = []string{EventDraftSaved} })
		saved := changeEvent(tenant, EventDraftSaved, "post")
		q.record(t, saved)
		q.due(t, tenant)
		if jobs, _ := q.Claim(ctx, tenant, 10, time.Minute); len(jobs) != 1 || jobs[0].Event.Type != EventDraftSaved {
			t.Fatalf("claimed after the wait = %+v", jobs)
		}
		published := changeEvent(tenant, EventPublished, "post")
		published.DocumentID = saved.DocumentID
		q.record(t, published)
		if rows, _ := q.svc.Log(ctx, tenant, target.ID, 0); len(rows) != 1 || rows[0].Event.ID != saved.ID {
			t.Fatalf("log = %+v; want the draft that was sent", rows)
		}
	})

	t.Run("a lease that runs out makes the delivery due again", func(t *testing.T) {
		tenant := uuid.New()
		mustTarget(t, q.svc, tenant, nil)
		q.record(t, changeEvent(tenant, EventPublished, "post"))
		first, _ := q.Claim(ctx, tenant, 10, -time.Second) // already over
		if len(first) != 1 {
			t.Fatalf("claimed %d", len(first))
		}
		second, _ := q.Claim(ctx, tenant, 10, time.Minute)
		if len(second) != 1 || second[0].DeliveryID != first[0].DeliveryID || second[0].Attempt != 2 {
			t.Fatalf("after the lease ran out = %+v; want the same delivery as attempt 2", second)
		}
	})

	t.Run("a claim takes no more than its limit, oldest first, of its own tenant", func(t *testing.T) {
		tenant, other := uuid.New(), uuid.New()
		mustTarget(t, q.svc, tenant, nil)
		mustTarget(t, q.svc, other, nil)
		for range 5 {
			q.record(t, changeEvent(tenant, EventPublished, "post"))
		}
		q.record(t, changeEvent(other, EventPublished, "post"))
		jobs, _ := q.Claim(ctx, tenant, 3, time.Minute)
		if len(jobs) != 3 {
			t.Fatalf("claimed %d, want 3", len(jobs))
		}
		for _, j := range jobs {
			if j.Event.TenantID != tenant || j.Target.TenantID != tenant {
				t.Fatalf("tenant %s claimed a job of tenant %s", tenant, j.Event.TenantID)
			}
		}
		rest, _ := q.Claim(ctx, tenant, 10, time.Minute)
		if len(rest) != 2 {
			t.Fatalf("the rest = %d, want 2", len(rest))
		}
		if theirs, _ := q.Claim(ctx, other, 10, time.Minute); len(theirs) != 1 {
			t.Fatalf("the other tenant claims %d of its own, want 1", len(theirs))
		}
	})

	t.Run("another tenant cannot finish or read a delivery", func(t *testing.T) {
		tenant, other := uuid.New(), uuid.New()
		target := mustTarget(t, q.svc, tenant, nil)
		q.record(t, changeEvent(tenant, EventPublished, "post"))
		jobs, _ := q.Claim(ctx, tenant, 10, time.Minute)
		if err := q.Finish(ctx, other, jobs[0].DeliveryID, Result{State: StateSucceeded}); !errors.Is(err, ErrNotFound) {
			t.Fatalf("another tenant's Finish = %v; want ErrNotFound", err)
		}
		if _, err := q.svc.Log(ctx, other, target.ID, 0); !errors.Is(err, ErrNotFound) {
			t.Fatalf("another tenant's Log = %v; want ErrNotFound", err)
		}
		if rows, _ := q.Log(ctx, other, target.ID, 10); len(rows) != 0 {
			t.Fatalf("the queue gave another tenant %d rows", len(rows))
		}
		rows, _ := q.svc.Log(ctx, tenant, target.ID, 0)
		if len(rows) != 1 || rows[0].State != StatePending {
			t.Fatalf("the owner's row after that = %+v; want it still pending", rows)
		}
	})

	t.Run("a test event goes to one target, enabled or not, subscribed or not", func(t *testing.T) {
		tenant := uuid.New()
		off := mustTarget(t, q.svc, tenant, func(in *Input) { in.Enabled = ptr(false); in.Events = []string{EventDeleted} })
		bystander := mustTarget(t, q.svc, tenant, nil)
		ev := Event{ID: uuid.New(), TenantID: tenant, Type: EventTest, Editor: "user-1"}
		if err := q.test(ctx, ev, off.ID); err != nil {
			t.Fatal(err)
		}
		rows, _ := q.svc.Log(ctx, tenant, off.ID, 0)
		if len(rows) != 1 || rows[0].Event.Type != EventTest || rows[0].Event.DocumentID != nil {
			t.Fatalf("the target's log = %+v", rows)
		}
		if rows, _ := q.svc.Log(ctx, tenant, bystander.ID, 0); len(rows) != 0 {
			t.Fatalf("a test event reached another target: %+v", rows)
		}
		jobs, _ := q.Claim(ctx, tenant, 10, time.Minute)
		if len(jobs) != 1 || jobs[0].Event.Type != EventTest || jobs[0].Event.DocumentID != uuid.Nil {
			t.Fatalf("claimed = %+v", jobs)
		}
	})

	t.Run("SendTest queues one test at a time and answers with its log row", func(t *testing.T) {
		tenant, other := uuid.New(), uuid.New()
		target := mustTarget(t, q.svc, tenant, func(in *Input) { in.Enabled = ptr(false); in.Events = []string{EventDeleted} })
		row, err := q.svc.SendTest(ctx, tenant, target.ID, "user-1")
		if err != nil {
			t.Fatal(err)
		}
		if row.State != StatePending || row.Attempts != 0 || row.Event.Type != EventTest || row.TargetID != target.ID ||
			row.Event.DocumentID != nil || row.ID == uuid.Nil {
			t.Fatalf("answer = %+v", row)
		}
		// A second press while the first waits: refused, and nothing is added.
		if _, err := q.svc.SendTest(ctx, tenant, target.ID, "user-1"); !errors.Is(err, ErrTestPending) {
			t.Fatalf("second test = %v; want ErrTestPending", err)
		}
		if rows, _ := q.svc.Log(ctx, tenant, target.ID, 0); len(rows) != 1 {
			t.Fatalf("the refused test left %d rows, want 1", len(rows))
		}
		// Another tenant, or an unknown target: not found, nothing queued.
		if _, err := q.svc.SendTest(ctx, other, target.ID, "x"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("another tenant's test = %v", err)
		}
		if _, err := q.svc.SendTest(ctx, tenant, uuid.New(), "x"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("test of an unknown target = %v", err)
		}
		// Once the first is done, the next is accepted. The editor travels.
		jobs, _ := q.Claim(ctx, tenant, 10, time.Minute)
		if len(jobs) != 1 || jobs[0].Event.Editor != "user-1" || jobs[0].Event.Type != EventTest {
			t.Fatalf("claimed = %+v", jobs)
		}
		if err := q.Finish(ctx, tenant, jobs[0].DeliveryID, Result{State: StateFailed, Error: "http 500"}); err != nil {
			t.Fatal(err)
		}
		if _, err := q.svc.SendTest(ctx, tenant, target.ID, "user-1"); err != nil {
			t.Fatalf("a test after the first finished: %v", err)
		}
	})

	t.Run("deleting a target removes its deliveries", func(t *testing.T) {
		tenant := uuid.New()
		target := mustTarget(t, q.svc, tenant, nil)
		q.record(t, changeEvent(tenant, EventPublished, "post"))
		if err := q.svc.Delete(ctx, tenant, target.ID); err != nil {
			t.Fatal(err)
		}
		if jobs, _ := q.Claim(ctx, tenant, 10, time.Minute); len(jobs) != 0 {
			t.Fatalf("claimed %d deliveries of a deleted target", len(jobs))
		}
	})

	t.Run("purge removes old finished events and keeps pending and recent ones", func(t *testing.T) {
		tenant := uuid.New()
		target := mustTarget(t, q.svc, tenant, nil)
		q.record(t, changeEvent(tenant, EventPublished, "post")) // old, finished
		jobs, _ := q.Claim(ctx, tenant, 10, time.Minute)
		_ = q.Finish(ctx, tenant, jobs[0].DeliveryID, Result{State: StateSucceeded})
		q.record(t, changeEvent(tenant, EventDeleted, "post")) // old, still pending
		q.age(t, tenant, 48*time.Hour)
		q.record(t, changeEvent(tenant, EventUnpublished, "post")) // recent
		jobs, _ = q.Claim(ctx, tenant, 1, -time.Second)
		_ = jobs

		n, err := q.Purge(ctx, time.Now().Add(-24*time.Hour))
		if err != nil || n != 1 {
			t.Fatalf("purged %d, %v; want exactly the one old finished event", n, err)
		}
		rows, _ := q.svc.Log(ctx, tenant, target.ID, 0)
		var kinds []string
		for _, r := range rows {
			kinds = append(kinds, r.Event.Type)
		}
		slices.Sort(kinds)
		if !slices.Equal(kinds, []string{EventDeleted, EventUnpublished}) {
			t.Fatalf("left in the log: %v; want the pending old one and the recent one", kinds)
		}
	})

	t.Run("the log is newest first and keeps to its limit", func(t *testing.T) {
		tenant := uuid.New()
		target := mustTarget(t, q.svc, tenant, nil)
		for range 4 {
			q.record(t, changeEvent(tenant, EventPublished, "post"))
			time.Sleep(2 * time.Millisecond)
		}
		rows, _ := q.svc.Log(ctx, tenant, target.ID, 3)
		if len(rows) != 3 {
			t.Fatalf("%d rows, want 3", len(rows))
		}
		for i := 1; i < len(rows); i++ {
			if rows[i].CreatedAt.After(rows[i-1].CreatedAt) {
				t.Fatal("the log is not newest first")
			}
		}
	})
}

func TestMemoryQueue(t *testing.T) {
	runQueueCases(t, memoryQueue(t))
	runCallCases(t, memoryQueue(t))
}

func TestLogOfAServiceWithoutAQueueIsEmpty(t *testing.T) {
	svc := newService(t)
	tenant := uuid.New()
	target, _ := svc.Create(context.Background(), tenant, validInput())
	rows, err := svc.Log(context.Background(), tenant, target.ID, 10)
	if err != nil || rows == nil || len(rows) != 0 {
		t.Fatalf("log = %#v, %v", rows, err)
	}
}
