package webhooks

import (
	"context"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/content"
)

// MemoryQueue is the in-process Queue for runs without a database. It forgets
// everything on restart.
type MemoryQueue struct {
	mu         sync.Mutex
	targets    *MemoryStore
	events     map[uuid.UUID]Event
	deliveries map[uuid.UUID]*memDelivery
	bundled    map[uuid.UUID]time.Time // by target: when its changes were last gathered
	manual     map[uuid.UUID]time.Time // by target: the last call by hand
	now        func() time.Time
}

type memDelivery struct {
	Delivery
	bundled bool // waits for the build hook's minute to end
	tenant  uuid.UUID
	event   uuid.UUID
	next    time.Time
	pages   []uuid.UUID // whose publish it tells of, the newest first
}

// NewMemoryQueue returns an empty queue that fans events out to the targets in
// store.
func NewMemoryQueue(store *MemoryStore) *MemoryQueue {
	return &MemoryQueue{
		targets: store, events: map[uuid.UUID]Event{}, deliveries: map[uuid.UUID]*memDelivery{},
		bundled: map[uuid.UUID]time.Time{}, manual: map[uuid.UUID]time.Time{}, now: time.Now,
	}
}

var _ Queue = (*MemoryQueue)(nil)

// Record is the in-memory content store's outbox. It runs with that store's
// lock held, and the change it reports has already happened: there is no
// transaction here to share, which is one of the reasons the in-memory stores
// are for development only.
func (q *MemoryQueue) Record(ctx context.Context, ev content.Event) {
	if ev.Type == EventPublished {
		q.dropSavedDrafts(ev)
	}
	targets, err := q.targets.List(ctx, ev.TenantID)
	if err != nil {
		return
	}
	var wanted []Target
	for _, t := range targets {
		if t.Wants(ev.Type, ev.DocType) {
			wanted = append(wanted, t)
		}
	}
	q.add(eventFrom(ev), wanted)
}

// dropSavedDrafts drops what was not sent yet of the drafts of a document that
// is published now.
func (q *MemoryQueue) dropSavedDrafts(published content.Event) {
	q.mu.Lock()
	defer q.mu.Unlock()
	drop := map[uuid.UUID]bool{}
	for id, ev := range q.events {
		drop[id] = ev.Type == EventDraftSaved && ev.TenantID == published.TenantID && ev.DocumentID == published.DocumentID
	}
	for _, d := range q.deliveries {
		if d.Attempts > 0 {
			drop[d.event] = false
		}
	}
	maps.DeleteFunc(q.events, func(id uuid.UUID, _ Event) bool { return drop[id] })
	maps.DeleteFunc(q.deliveries, func(_ uuid.UUID, d *memDelivery) bool { return drop[d.event] })
}

// EnqueueTest implements Queue.
func (q *MemoryQueue) EnqueueTest(ctx context.Context, ev Event, target uuid.UUID) error {
	t, err := q.targets.Get(ctx, ev.TenantID, target)
	if err != nil {
		return err
	}
	q.add(ev, []Target{t})
	return nil
}

// takeTurn is PostgresQueue's. The caller holds the lock.
func (q *MemoryQueue) takeTurn(target uuid.UUID) bool {
	if last, ok := q.manual[target]; ok && q.now().Sub(last) < ManualEvery {
		return false
	}
	q.manual[target] = q.now()
	q.targets.called(target, func(t *Target) { t.FailedCall = nil })
	return true
}

// EnqueueRun implements Queue.
func (q *MemoryQueue) EnqueueRun(ctx context.Context, ev Event, target uuid.UUID) (uuid.UUID, error) {
	t, err := q.targets.Get(ctx, ev.TenantID, target)
	if err != nil {
		return uuid.Nil, err
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.takeTurn(target) {
		q.targets.log.Record(ctx, t.entry(activity.WebhookRun))
		return q.addLocked(ev, []Target{t}), nil
	}
	for _, d := range q.deliveries {
		if d.TargetID == target && q.events[d.event].Type == EventRun && q.now().Sub(d.CreatedAt) < ManualEvery {
			return d.ID, nil
		}
	}
	return uuid.Nil, ErrTooSoon
}

// Requeue implements Queue.
func (q *MemoryQueue) Requeue(ctx context.Context, tenant, target uuid.UUID) (uuid.UUID, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	var last *memDelivery
	for _, d := range q.deliveries {
		if d.tenant == tenant && d.TargetID == target && d.CompletedAt != nil &&
			(last == nil || d.CompletedAt.After(*last.CompletedAt)) {
			last = d
		}
	}
	failed := last != nil && last.State == StateFailed
	if turn, ok := q.manual[target]; !failed && (!ok || q.now().Sub(turn) >= ManualEvery) {
		return uuid.Nil, ErrNothingFailed
	}
	if !q.takeTurn(target) {
		return uuid.Nil, ErrTooSoon
	}
	last.State, last.next, last.CompletedAt = StatePending, q.now(), nil
	if t, err := q.targets.Get(ctx, tenant, target); err == nil {
		q.targets.log.Record(ctx, t.entry(activity.WebhookRetried))
	}
	return last.ID, nil
}

func (q *MemoryQueue) add(ev Event, targets []Target) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.addLocked(ev, targets)
}

// addLocked returns the last delivery it stored.
func (q *MemoryQueue) addLocked(ev Event, targets []Target) (id uuid.UUID) {
	if len(targets) == 0 {
		return uuid.Nil
	}
	now := q.now().UTC()
	ev.OccurredAt = now
	ev.Locales = slices.Clone(ev.Locales)
	q.events[ev.ID] = ev
	for _, target := range targets {
		d := &memDelivery{tenant: ev.TenantID, event: ev.ID, next: now.Add(hold(ev.Type)), pages: ev.published()}
		if target.BodyMode == BodyEmpty && !byHand(ev.Type) {
			d.bundled, d.next = true, now.Add(bundleWindow)
		}
		id = uuid.New()
		d.ID, d.TargetID, d.State, d.CreatedAt, d.UpdatedAt, d.Changes = id, target.ID, StatePending, now, now, 1
		q.deliveries[id] = d
	}
	return id
}

// DueTenants implements Queue.
func (q *MemoryQueue) DueTenants(_ context.Context, limit int) ([]uuid.UUID, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	now := q.now()
	var out []uuid.UUID
	for _, d := range q.deliveries {
		if d.State == StatePending && !d.next.After(now) && !slices.Contains(out, d.tenant) {
			out = append(out, d.tenant)
		}
	}
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// waiting reports whether d waits for its build hook's minute to end.
func (d *memDelivery) waiting() bool { return d.bundled && d.State == StatePending && d.Attempts == 0 }

// bundle is PostgresQueue's. The caller holds the lock. hooks are the tenant's
// build hooks.
func (q *MemoryQueue) bundle(hooks map[uuid.UUID]bool, now time.Time) map[uuid.UUID]bool {
	calls := map[uuid.UUID]bool{}
	for hook := range hooks {
		var all []*memDelivery
		due := false
		for _, d := range q.deliveries {
			if d.TargetID == hook && d.waiting() {
				all = append(all, d)
				due = due || !d.next.After(now)
			}
		}
		if last, ok := q.bundled[hook]; !due || (ok && now.Sub(last) < bundleWindow) {
			continue
		}
		q.bundled[hook] = now
		slices.SortFunc(all, func(a, b *memDelivery) int { return b.CreatedAt.Compare(a.CreatedAt) })
		call := all[0]
		for _, d := range all[1:] {
			for _, page := range d.pages {
				if !slices.Contains(call.pages, page) {
					call.pages = append(call.pages, page)
				}
			}
		}
		for _, d := range q.deliveries {
			switch {
			case d == call || d.TargetID != hook || !d.bundled || d.State != StatePending:
			case d.waiting():
				call.Changes += d.Changes
				delete(q.deliveries, d.ID)
			case !d.next.After(now):
				at := now.UTC()
				d.State, d.LastError, d.CompletedAt, d.UpdatedAt = StateFailed, replacedByNewer, &at, at
			}
		}
		call.next = now
		calls[call.ID] = true
	}
	return calls
}

// Claim implements Queue.
func (q *MemoryQueue) Claim(ctx context.Context, tenant uuid.UUID, limit int, lease time.Duration) ([]Job, error) {
	targets, err := q.targets.List(ctx, tenant)
	if err != nil {
		return nil, err
	}
	hooks := map[uuid.UUID]bool{}
	for _, t := range targets {
		if t.BodyMode == BodyEmpty {
			hooks[t.ID] = true
		}
	}
	q.mu.Lock()
	now := q.now()
	calls := q.bundle(hooks, now)
	var due []*memDelivery
	for _, d := range q.deliveries {
		if d.tenant == tenant && d.State == StatePending && !d.next.After(now) &&
			(!d.waiting() || calls[d.ID] || !hooks[d.TargetID]) {
			due = append(due, d)
		}
	}
	slices.SortFunc(due, func(a, b *memDelivery) int { return a.next.Compare(b.next) })
	if len(due) > limit {
		due = due[:limit]
	}
	type claimed struct {
		id, target uuid.UUID
		attempt    int
		event      Event
	}
	var picked []claimed
	for _, d := range due {
		d.Attempts++
		d.next = now.Add(lease)
		d.UpdatedAt = now.UTC()
		picked = append(picked, claimed{d.ID, d.TargetID, d.Attempts, q.events[d.event]})
	}
	q.mu.Unlock()

	var jobs []Job
	for _, c := range picked {
		t, err := q.targets.Get(ctx, tenant, c.target)
		if err != nil {
			// The target is gone; so is its log.
			q.mu.Lock()
			delete(q.deliveries, c.id)
			q.mu.Unlock()
			continue
		}
		jobs = append(jobs, Job{DeliveryID: c.id, Attempt: c.attempt, Event: c.event, Target: t})
	}
	return jobs, nil
}

// Finish implements Queue.
func (q *MemoryQueue) Finish(ctx context.Context, tenant, delivery uuid.UUID, r Result) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	d, ok := q.deliveries[delivery]
	if !ok || d.tenant != tenant {
		return ErrNotFound
	}
	now := q.now().UTC()
	if t, err := q.targets.Get(ctx, tenant, d.TargetID); err == nil && d.State == StatePending && r.tellsOfFailure(q.events[d.event].Type) {
		q.targets.log.Record(ctx, t.failed(r.Status, d.pages))
		q.targets.called(t.ID, func(t *Target) { t.FailedCall = &FailedCall{At: now, Status: orZero(r.Status)} })
	}
	ms := int(r.Duration.Milliseconds())
	d.State, d.LastStatus, d.LastError, d.LastDuration, d.UpdatedAt = r.State, r.Status, r.Error, &ms, now
	if r.State == StatePending {
		d.next, d.CompletedAt = r.NextAttempt, nil
	} else {
		d.CompletedAt = &now
	}
	if !r.NotSent {
		q.targets.called(d.TargetID, func(t *Target) {
			t.LastCall = &LastCall{At: now, State: r.State, Status: r.Status, Error: r.Error, Attempts: d.Attempts}
			if r.State == StateSucceeded {
				t.FailedCall = nil
			}
		})
	}
	return nil
}

// Log implements Queue.
func (q *MemoryQueue) Log(_ context.Context, tenant, target uuid.UUID, limit int) ([]Delivery, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	out := []Delivery{}
	for _, d := range q.deliveries {
		if d.tenant != tenant || d.TargetID != target {
			continue
		}
		row := d.Delivery
		if row.State == StatePending {
			next := d.next
			row.NextAttemptAt = &next
		}
		ev := q.events[d.event]
		row.Event = LogEvent{
			ID: ev.ID, Type: ev.Type, ContentType: ev.DocType, Slug: ev.Slug, PreviousSlug: ev.PreviousSlug, Version: ev.Version, OccurredAt: ev.OccurredAt,
		}
		if ev.DocumentID != uuid.Nil {
			id := ev.DocumentID
			row.Event.DocumentID = &id
		}
		out = append(out, row)
	}
	slices.SortFunc(out, func(a, b Delivery) int {
		if c := b.CreatedAt.Compare(a.CreatedAt); c != 0 {
			return c
		}
		return slices.Compare(a.ID[:], b.ID[:])
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// Purge implements Queue.
func (q *MemoryQueue) Purge(_ context.Context, before time.Time) (int, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	pending := map[uuid.UUID]bool{}
	for _, d := range q.deliveries {
		if d.State == StatePending {
			pending[d.event] = true
		}
	}
	n := 0
	for id, ev := range q.events {
		if !ev.OccurredAt.Before(before) || pending[id] {
			continue
		}
		delete(q.events, id)
		n++
		for did, d := range q.deliveries {
			if d.event == id {
				delete(q.deliveries, did)
			}
		}
	}
	return n, nil
}
