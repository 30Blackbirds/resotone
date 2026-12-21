package comments

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"
)

// MemoryStore is the in-memory Store for tests and dev.
type MemoryStore struct {
	mu   sync.Mutex
	rows map[uuid.UUID]memRow
	now  func() time.Time
}

type memRow struct {
	tenant uuid.UUID
	seq    int
	Comment
}

// NewMemoryStore returns an empty store.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{rows: map[uuid.UUID]memRow{}, now: time.Now}
}

var _ Store = (*MemoryStore)(nil)

func clone(c Comment) Comment {
	c.Mentions = slices.Clone(c.Mentions)
	if c.Mentions == nil {
		c.Mentions = []uuid.UUID{}
	}
	return c
}

func (m *MemoryStore) get(tenant, id uuid.UUID) (memRow, bool) {
	r, ok := m.rows[id]
	return r, ok && r.tenant == tenant
}

// List implements Store.
func (m *MemoryStore) List(_ context.Context, tenant, documentID uuid.UUID) ([]Comment, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	rows := []memRow{}
	for _, r := range m.rows {
		if r.tenant == tenant && r.DocumentID == documentID {
			rows = append(rows, r)
		}
	}
	slices.SortFunc(rows, func(a, b memRow) int { return a.seq - b.seq })
	out := make([]Comment, len(rows))
	for i, r := range rows {
		out[i] = clone(r.Comment)
	}
	return out, nil
}

// Get implements Store.
func (m *MemoryStore) Get(_ context.Context, tenant, id uuid.UUID) (Comment, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.get(tenant, id)
	if !ok {
		return Comment{}, ErrNotFound
	}
	return clone(r.Comment), nil
}

// Add implements Store.
func (m *MemoryStore) Add(_ context.Context, tenant uuid.UUID, in New) (Comment, error) {
	in, err := in.normalize()
	if err != nil {
		return Comment{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if in.ParentID != nil {
		p, ok := m.get(tenant, *in.ParentID)
		if !ok || p.DocumentID != in.DocumentID {
			return Comment{}, ErrNotFound
		}
		if p.ParentID != nil {
			p, _ = m.get(tenant, *p.ParentID)
		}
		root := p.ID
		in.ParentID = &root
		in.ComponentKey = p.ComponentKey
	}
	c := Comment{
		ID: uuid.New(), DocumentID: in.DocumentID, ParentID: in.ParentID, ComponentKey: in.ComponentKey,
		Text: in.Text, Author: in.Author, Mentions: in.Mentions, CreatedAt: m.now().UTC(),
	}
	m.rows[c.ID] = memRow{tenant: tenant, seq: len(m.rows), Comment: c}
	return clone(c), nil
}

// SetResolved implements Store.
func (m *MemoryStore) SetResolved(_ context.Context, tenant, id uuid.UUID, resolved bool, by string) (Comment, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.get(tenant, id)
	if !ok {
		return Comment{}, ErrNotFound
	}
	r.ResolvedAt, r.ResolvedBy = nil, ""
	if resolved {
		t := m.now().UTC()
		r.ResolvedAt, r.ResolvedBy = &t, by
	}
	m.rows[id] = r
	return clone(r.Comment), nil
}

// Mentioning implements Store.
func (m *MemoryStore) Mentioning(_ context.Context, tenant, user uuid.UUID, limit int) ([]Comment, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	rows := []memRow{}
	for _, r := range m.rows {
		if r.tenant == tenant && slices.Contains(r.Mentions, user) {
			rows = append(rows, r)
		}
	}
	slices.SortFunc(rows, func(a, b memRow) int { return b.seq - a.seq })
	out := []Comment{}
	for _, r := range rows[:min(len(rows), clampLimit(limit))] {
		out = append(out, clone(r.Comment))
	}
	return out, nil
}
