package comments

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/30blackbirds/resotone/internal/activity"
)

// MemoryStore is the in-memory Store for tests and dev.
type MemoryStore struct {
	mu     sync.Mutex
	rows   map[uuid.UUID]memRow
	seq    int
	now    func() time.Time
	binned func(ctx context.Context, tenant, documentID uuid.UUID) bool
	log    *activity.MemoryStore // nil = changes write no entry
	title  func(ctx context.Context, tenant, documentID uuid.UUID) string
}

type memRow struct {
	tenant uuid.UUID
	seq    int
	Comment
}

// NewMemoryStore returns an empty store. binned says whether a document is in
// the bin, which Postgres reads from the documents table.
func NewMemoryStore(binned func(ctx context.Context, tenant, documentID uuid.UUID) bool) *MemoryStore {
	return &MemoryStore{rows: map[uuid.UUID]memRow{}, now: time.Now, binned: binned}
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
func (m *MemoryStore) Add(ctx context.Context, tenant uuid.UUID, in New) (Comment, error) {
	c, err := m.AddTx(ctx, nil, tenant, in)
	if err == nil {
		m.record(ctx, tenant, added(c), c.DocumentID, c.ID)
	}
	return c, err
}

// AddTx implements Store: there is no transaction to share.
func (m *MemoryStore) AddTx(_ context.Context, _ pgx.Tx, tenant uuid.UUID, in New) (Comment, error) {
	var err error
	if in.Text, in.Mentions, err = normalize(in.Text, in.Mentions); err != nil {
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
	m.seq++
	m.rows[c.ID] = memRow{tenant: tenant, seq: m.seq, Comment: c}
	return clone(c), nil
}

// SetResolved implements Store.
func (m *MemoryStore) SetResolved(ctx context.Context, tenant, id uuid.UUID, resolved bool, by string) (Comment, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.get(tenant, id)
	if !ok {
		return Comment{}, ErrNotFound
	}
	was := r.ResolvedAt != nil
	r.ResolvedAt, r.ResolvedBy = nil, ""
	if resolved {
		t := m.now().UTC()
		r.ResolvedAt, r.ResolvedBy = &t, by
	}
	m.rows[id] = r
	if was != resolved {
		m.record(ctx, tenant, resolves(resolved), r.DocumentID, id)
	}
	return clone(r.Comment), nil
}

// Edit implements Store.
func (m *MemoryStore) Edit(ctx context.Context, tenant, id uuid.UUID, in Edit) (Comment, error) {
	text, mentions, err := normalize(in.Text, in.Mentions)
	if err != nil {
		return Comment{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.get(tenant, id)
	if !ok || r.DeletedAt != nil {
		return Comment{}, ErrNotFound
	}
	if r.Text != text {
		t := m.now().UTC()
		r.EditedAt = &t
	}
	same := r.Text == text && slices.Equal(r.Mentions, mentions)
	r.Text, r.Mentions = text, mentions
	m.rows[id] = r
	if !same {
		m.record(ctx, tenant, activity.CommentEdited, r.DocumentID, id)
	}
	return clone(r.Comment), nil
}

// Delete implements Store.
func (m *MemoryStore) Delete(ctx context.Context, tenant, id uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.get(tenant, id)
	if !ok || r.DeletedAt != nil {
		return ErrNotFound
	}
	defer m.record(ctx, tenant, activity.CommentDeleted, r.DocumentID, id)
	if m.hasReplies(id) {
		t := m.now().UTC()
		r.Text, r.Author, r.Mentions, r.ResolvedBy, r.DeletedAt = "", "", nil, "", &t
		m.rows[id] = r
		return nil
	}
	delete(m.rows, id)
	if r.ParentID != nil && m.rows[*r.ParentID].DeletedAt != nil && !m.hasReplies(*r.ParentID) {
		delete(m.rows, *r.ParentID)
	}
	return nil
}

func (m *MemoryStore) hasReplies(id uuid.UUID) bool {
	for _, r := range m.rows {
		if r.ParentID != nil && *r.ParentID == id {
			return true
		}
	}
	return false
}

// mentioning is the rows that mention a user, newest first.
func (m *MemoryStore) mentioning(ctx context.Context, tenant, user uuid.UUID) []memRow {
	rows := []memRow{}
	for _, r := range m.rows {
		if r.tenant == tenant && slices.Contains(r.Mentions, user) && !m.binned(ctx, tenant, r.DocumentID) {
			rows = append(rows, r)
		}
	}
	slices.SortFunc(rows, func(a, b memRow) int { return b.seq - a.seq })
	return rows
}

// Mentioning implements Store.
func (m *MemoryStore) Mentioning(ctx context.Context, tenant, user uuid.UUID, limit int) ([]Comment, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	rows := m.mentioning(ctx, tenant, user)
	out := []Comment{}
	for _, r := range rows[:min(len(rows), clampLimit(limit))] {
		out = append(out, clone(r.Comment))
	}
	return out, nil
}

// Waiting implements Store.
func (m *MemoryStore) Waiting(ctx context.Context, tenant, user uuid.UUID) (Waiting, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var w Waiting
	for _, r := range m.mentioning(ctx, tenant, user) {
		if r.Author == user.String() || m.dealtWith(r, user) {
			continue
		}
		c := clone(r.Comment)
		w.Count, w.First = w.Count+1, &c
	}
	return w, nil
}

func threadOf(c Comment) uuid.UUID {
	if c.ParentID != nil {
		return *c.ParentID
	}
	return c.ID
}

// dealtWith says whether a comment's thread is resolved, or the user has
// written in it since.
func (m *MemoryStore) dealtWith(c memRow, user uuid.UUID) bool {
	thread := threadOf(c.Comment)
	if m.rows[thread].ResolvedAt != nil {
		return true
	}
	for _, r := range m.rows {
		if threadOf(r.Comment) == thread && r.Author == user.String() && r.seq > c.seq {
			return true
		}
	}
	return false
}
