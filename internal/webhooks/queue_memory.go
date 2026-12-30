package webhooks

import (
	"context"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/content"
)

// MemoryQueue is the in-process Queue for runs without a database. It forgets
// everything on restart.
type MemoryQueue struct {
	mu         sync.Mutex
	targets    Store
	events     map[uuid.UUID]Event
	deliveries map[uuid.UUID]*memDelivery
	now        func() time.Time
}

type memDelivery struct {
	Delivery
	tenant uuid.UUID
	event  uuid.UUID
	next   time.Time
}

// NewMemoryQueue returns an empty queue that fans events out to the targets in
// store.
func NewMemoryQueue(store Store) *MemoryQueue {
	return &MemoryQueue{
		targets: store, events: map[uuid.UUID]Event{}, deliveries: map[uuid.UUID]*memDelivery{}, now: time.Now,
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
	var wanted []uuid.UUID
	for _, t := range targets {
		if t.Wants(ev.Type, ev.DocType) {
			wanted = append(wanted, t.ID)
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

// EnqueueTest stores a test event for one target.
func (q *MemoryQueue) EnqueueTest(ctx context.Context, ev Event, target uuid.UUID) error {
	if _, err := q.targets.Get(ctx, ev.TenantID, target); err != nil {
		return err
	}
	q.add(ev, []uuid.UUID{target})
	return nil
}

func (q *MemoryQueue) add(ev Event, targets []uuid.UUID) {
	if len(targets) == 0 {
		return
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	now := q.now().UTC()
	ev.OccurredAt = now
	ev.Locales = slices.Clone(ev.Locales)
	q.events[ev.ID] = ev
	for _, target := range targets {
		d := &memDelivery{tenant: ev.TenantID, event: ev.ID, next: now.Add(hold(ev.Type))}
		d.ID, d.TargetID, d.State, d.CreatedAt, d.UpdatedAt = uuid.New(), target, StatePending, now, now
		q.deliveries[d.ID] = d
	}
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

// Claim implements Queue.
func (q *MemoryQueue) Claim(ctx context.Context, tenant uuid.UUID, limit int, lease time.Duration) ([]Job, error) {
	q.mu.Lock()
	now := q.now()
	var due []*memDelivery
	for _, d := range q.deliveries {
		if d.tenant == tenant && d.State == StatePending && !d.next.After(now) {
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
func (q *MemoryQueue) Finish(_ context.Context, tenant, delivery uuid.UUID, r Result) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	d, ok := q.deliveries[delivery]
	if !ok || d.tenant != tenant {
		return ErrNotFound
	}
	now := q.now().UTC()
	ms := int(r.Duration.Milliseconds())
	d.State, d.LastStatus, d.LastError, d.LastDuration, d.UpdatedAt = r.State, r.Status, r.Error, &ms, now
	if r.State == StatePending {
		d.next, d.CompletedAt = r.NextAttempt, nil
	} else {
		d.CompletedAt = &now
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
