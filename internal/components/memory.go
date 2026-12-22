package components

import (
	"context"
	"encoding/json"
	"strings"
	"sync"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/schema"
)

// MemoryStore keeps components in memory, for dev and tests. Documents are
// the in-memory content store's. A Change is applied only when fn succeeds.
type MemoryStore struct {
	mu   sync.Mutex
	rows map[uuid.UUID][]schema.Component // project -> components, oldest first
	docs *content.MemoryStore             // nil: no documents
}

// NewMemoryStore keeps components beside docs (which may be nil).
func NewMemoryStore(docs *content.MemoryStore) *MemoryStore {
	return &MemoryStore{rows: map[uuid.UUID][]schema.Component{}, docs: docs}
}

var _ Store = (*MemoryStore)(nil)

// List returns copies of the project's components.
func (m *MemoryStore) List(_ context.Context, project uuid.UUID) ([]schema.Component, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return clone(m.rows[project]), nil
}

// Change runs fn on a copy and keeps it when fn succeeds. Document rewrites
// are made as fn asks for them (the content store applies each one whole).
func (m *MemoryStore) Change(_ context.Context, project uuid.UUID, fn func(Tx) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	tx := &memTx{project: project, rows: clone(m.rows[project]), docs: m.docs}
	if err := fn(tx); err != nil {
		return err
	}
	m.rows[project] = tx.rows
	return nil
}

// Put stores components as they are, for tests and the dev seed.
func (m *MemoryStore) Put(project uuid.UUID, cs ...schema.Component) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, c := range cs {
		if c.ID == uuid.Nil {
			c.ID = uuid.New()
		}
		if c.Version == 0 {
			c.Version = 1
		}
		m.rows[project] = append(m.rows[project], c)
	}
}

func clone(cs []schema.Component) []schema.Component {
	b, _ := json.Marshal(cs)
	var out []schema.Component
	_ = json.Unmarshal(b, &out)
	return out
}

type memTx struct {
	project uuid.UUID
	rows    []schema.Component
	docs    *content.MemoryStore
}

func (t *memTx) Components() ([]schema.Component, error) { return clone(t.rows), nil }

// groupTaken mirrors the database's two unique indexes.
func (t *memTx) groupTaken(c schema.Component) bool {
	for _, o := range t.rows {
		if o.ID == c.ID || !strings.EqualFold(o.Name, c.Name) {
			continue
		}
		if (o.Kind.IsDocument() && c.Kind.IsDocument()) || (o.Kind.IsNestable() && c.Kind.IsNestable()) {
			return true
		}
	}
	return false
}

func (t *memTx) Insert(c schema.Component) (schema.Component, error) {
	c.ID = uuid.New()
	if t.groupTaken(c) {
		return schema.Component{}, ErrNameTaken
	}
	c.Version = 1
	t.rows = append(t.rows, c)
	return c, nil
}

func (t *memTx) Update(c schema.Component, ifVersion int) (schema.Component, error) {
	for i, o := range t.rows {
		if o.ID != c.ID {
			continue
		}
		if o.Version != ifVersion {
			return schema.Component{}, ErrStale
		}
		if t.groupTaken(c) {
			return schema.Component{}, ErrNameTaken
		}
		c.Version = ifVersion + 1
		t.rows[i] = c
		return c, nil
	}
	return schema.Component{}, ErrNotFound
}

func (t *memTx) Delete(id uuid.UUID) error {
	for i, o := range t.rows {
		if o.ID == id {
			t.rows = append(t.rows[:i], t.rows[i+1:]...)
			return nil
		}
	}
	return ErrNotFound
}

func (t *memTx) Bodies(fn content.BodyVisitor) error {
	if t.docs == nil {
		return nil
	}
	return t.docs.VisitBodies(t.project, fn)
}

func (t *memTx) MoveSingleton(docType, slug string) error {
	if t.docs != nil {
		t.docs.MoveSingleton(t.project, docType, slug)
	}
	return nil
}

func (t *memTx) RenameType(from, to string) error {
	if t.docs != nil {
		t.docs.RenameType(t.project, from, to)
	}
	return nil
}
