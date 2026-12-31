package webhooks

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/activity"
)

// MemoryStore is the in-process Store for runs without a database. It forgets
// everything on restart.
type MemoryStore struct {
	mu      sync.Mutex
	targets map[uuid.UUID]Target // by target id
	now     func() time.Time
	log     *activity.MemoryStore // nil = changes write no entry
}

// NewMemoryStore returns an empty MemoryStore.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{targets: map[uuid.UUID]Target{}, now: time.Now}
}

var _ Store = (*MemoryStore)(nil)

// clone copies the slices, so a caller cannot change a stored target.
func clone(t Target) Target {
	t.Events = slices.Clone(t.Events)
	t.ContentTypes = slices.Clone(t.ContentTypes)
	t.SecretSealed = slices.Clone(t.SecretSealed)
	t.HeaderSealed = slices.Clone(t.HeaderSealed)
	return t
}

// List implements Store.
func (m *MemoryStore) List(_ context.Context, tenant uuid.UUID) ([]Target, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []Target{}
	for _, t := range m.targets {
		if t.TenantID == tenant {
			out = append(out, clone(t))
		}
	}
	slices.SortFunc(out, func(a, b Target) int {
		if c := a.CreatedAt.Compare(b.CreatedAt); c != 0 {
			return c
		}
		return slices.Compare(a.ID[:], b.ID[:])
	})
	return out, nil
}

// Get implements Store.
func (m *MemoryStore) Get(_ context.Context, tenant, id uuid.UUID) (Target, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.targets[id]
	if !ok || t.TenantID != tenant {
		return Target{}, ErrNotFound
	}
	return clone(t), nil
}

// Insert implements Store.
func (m *MemoryStore) Insert(ctx context.Context, t Target) (Target, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, other := range m.targets {
		if other.TenantID == t.TenantID {
			n++
		}
	}
	if n >= MaxTargets {
		return Target{}, ErrTooMany
	}
	t = clone(t)
	t.CreatedAt = m.now().UTC()
	t.UpdatedAt = t.CreatedAt
	m.targets[t.ID] = t
	m.log.Record(ctx, t.entry(activity.WebhookCreated))
	return clone(t), nil
}

// Replace implements Store.
func (m *MemoryStore) Replace(ctx context.Context, t Target) (Target, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	old, ok := m.targets[t.ID]
	if !ok || old.TenantID != t.TenantID {
		return Target{}, ErrNotFound
	}
	t = clone(t)
	t.CreatedAt = old.CreatedAt
	t.UpdatedAt = m.now().UTC()
	t.LastCall, t.FailedCall = nil, nil
	if t.URL == old.URL {
		t.LastCall = old.LastCall
		if t.Enabled {
			t.FailedCall = old.FailedCall
		}
	}
	m.targets[t.ID] = t
	m.log.Record(ctx, t.changedFrom(&old)...)
	return clone(t), nil
}

// called records what a call changes in the target.
func (m *MemoryStore) called(id uuid.UUID, change func(*Target)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if t, ok := m.targets[id]; ok {
		change(&t)
		m.targets[id] = t
	}
}

// Delete implements Store.
func (m *MemoryStore) Delete(ctx context.Context, tenant, id uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.targets[id]
	if !ok || t.TenantID != tenant {
		return ErrNotFound
	}
	delete(m.targets, id)
	m.log.Record(ctx, t.entry(activity.WebhookDeleted))
	return nil
}
