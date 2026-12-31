package gettingstarted

import (
	"context"
	"slices"
	"sync"

	"github.com/google/uuid"
)

type member struct{ tenant, person uuid.UUID }

// MemoryStore is the in-memory Store for development and tests.
type MemoryStore struct {
	mu        sync.Mutex
	projects  map[uuid.UUID]State
	dismissed map[member]bool
}

// NewMemoryStore returns an empty in-memory store.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{projects: map[uuid.UUID]State{}, dismissed: map[member]bool{}}
}

var _ Store = (*MemoryStore)(nil)

// Get implements Store.
func (m *MemoryStore) Get(_ context.Context, tenant, person uuid.UUID) (State, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.projects[tenant]
	s.Done = append([]string{}, s.Done...)
	s.Dismissed = m.dismissed[member{tenant, person}]
	return s, nil
}

// Update implements Store.
func (m *MemoryStore) Update(_ context.Context, tenant uuid.UUID, c Change) error {
	if err := c.Check(); err != nil {
		return err
	}
	on, off := c.split()
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.projects[tenant]
	s.Done = slices.DeleteFunc(append(slices.Clone(s.Done), on...), func(step string) bool { return slices.Contains(off, step) })
	slices.Sort(s.Done)
	s.Done = slices.Compact(s.Done)
	if c.Source != nil {
		s.Source = *c.Source
	}
	if c.Framework != nil {
		s.Framework = *c.Framework
	}
	m.projects[tenant] = s
	return nil
}

// SetDismissed implements Store.
func (m *MemoryStore) SetDismissed(_ context.Context, tenant, person uuid.UUID, dismissed bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.dismissed[member{tenant, person}] = dismissed
	return nil
}
