package components

import (
	"context"
	"encoding/json"
	"strings"
	"sync"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/lists"
	"github.com/30blackbirds/resotone/internal/schema"
)

// MemoryStore keeps components in memory, for dev and tests. Documents are
// the in-memory content store's. A Change is applied only when fn succeeds.
type MemoryStore struct {
	mu    sync.Mutex
	rows  map[uuid.UUID][]schema.Component // project -> components, oldest first
	docs  *content.MemoryStore             // nil: no documents
	lists lists.Store                      // nil: no lists
	log   *activity.MemoryStore            // nil: changes write no entry
}

// NewMemoryStore keeps components beside docs (which may be nil).
func NewMemoryStore(docs *content.MemoryStore) *MemoryStore {
	return &MemoryStore{rows: map[uuid.UUID][]schema.Component{}, docs: docs}
}

// SetLists gives the store the project's lists. What a change does to them is
// done at once, also when the change fails after it.
func (m *MemoryStore) SetLists(l lists.Store) { m.lists = l }

// SetActivity makes the store write its entries to log. Call it before the
// store is used; nil writes none.
func (m *MemoryStore) SetActivity(log *activity.MemoryStore) { m.log = log }

var _ Store = (*MemoryStore)(nil)

// List returns copies of the project's components.
func (m *MemoryStore) List(_ context.Context, project uuid.UUID) ([]schema.Component, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.withLiveNames(project, m.rows[project]), nil
}

// Change runs fn on a copy and keeps it when fn succeeds. Document rewrites
// are made as fn asks for them (the content store applies each one whole).
func (m *MemoryStore) Change(ctx context.Context, project uuid.UUID, fn func(Tx) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	tx := &memTx{ctx: ctx, project: project, rows: m.withLiveNames(project, m.rows[project]), docs: m.docs, lists: m.lists}
	if err := fn(tx); err != nil {
		return err
	}
	m.rows[project] = tx.rows
	m.log.Record(ctx, tx.entries...)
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

// withLiveNames copies cs with the names their documents are still delivered
// under: the content store knows what is published.
func (m *MemoryStore) withLiveNames(project uuid.UUID, cs []schema.Component) []schema.Component {
	out := clone(cs)
	if m.docs == nil {
		return out
	}
	for i := range out {
		if out[i].Kind == schema.KindGlobal {
			out[i].LiveName = m.docs.LiveName(project, out[i].Name)
		}
	}
	return out
}

func clone(cs []schema.Component) []schema.Component {
	b, _ := json.Marshal(cs)
	var out []schema.Component
	_ = json.Unmarshal(b, &out)
	return out
}

type memTx struct {
	ctx     context.Context
	project uuid.UUID
	rows    []schema.Component
	docs    *content.MemoryStore
	lists   lists.Store
	entries []activity.Entry
}

// Record implements Tx.
func (t *memTx) Record(entries ...activity.Entry) error {
	t.entries = append(t.entries, entries...)
	return nil
}

func (t *memTx) Lists() lists.Store { return t.lists }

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

func (t *memTx) PurgeType(docType string) error {
	if t.docs != nil {
		t.docs.PurgeType(t.ctx, t.project, docType)
	}
	return nil
}

// Lock does nothing: this store is for dev and tests, and applies the bodies of
// one Bodies call at once.
func (t *memTx) Lock() error { return nil }

func (t *memTx) Bodies(history bool, fn content.BodyVisitor) error {
	if t.docs == nil {
		return nil
	}
	return t.docs.VisitBodies(t.ctx, t.project, func(b content.Body) (json.RawMessage, bool, error) {
		if b.History && !history {
			return nil, false, nil
		}
		return fn(b)
	})
}

func (t *memTx) Current(docType string, fn func(content.Body) error) error {
	return t.Bodies(false, func(b content.Body) (json.RawMessage, bool, error) {
		if docType != "" && b.Type != docType {
			return nil, false, nil
		}
		return nil, false, fn(b)
	})
}

func (t *memTx) Held() (map[string]Held, error) {
	type seen struct{ asDocument, inside bool }
	docs := map[string]map[uuid.UUID]seen{}
	at := func(name string, id uuid.UUID, s seen) {
		if docs[name] == nil {
			docs[name] = map[uuid.UUID]seen{}
		}
		was := docs[name][id]
		docs[name][id] = seen{was.asDocument || s.asDocument, was.inside || s.inside}
	}
	err := t.Current("", func(b content.Body) error {
		at(b.Type, b.DocumentID, seen{asDocument: true})
		for name := range nestedTypes(b.Raw) {
			at(name, b.DocumentID, seen{inside: true})
		}
		return nil
	})
	out := map[string]Held{}
	for name, ids := range docs {
		h := Held{Either: len(ids)}
		for _, s := range ids {
			if s.asDocument {
				h.AsDocument++
			}
			if s.inside {
				h.Inside++
			}
		}
		out[name] = h
	}
	return out, err
}

func (t *memTx) MoveSingleton(from, to string) error {
	if t.docs != nil {
		t.docs.MoveSingleton(t.ctx, t.project, from, to, schema.SingletonSlug(to))
	}
	return nil
}

func (t *memTx) RenameType(from, to string) error {
	if t.docs != nil {
		t.docs.RenameType(t.ctx, t.project, from, to)
	}
	return nil
}
