package tags

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/activity"
)

// Documents is what the memory store needs from the document store to keep
// documents' tags in step; content.MemoryStore implements it.
type Documents interface {
	RetagAll(tenant uuid.UUID, from, to string) int
	TagCounts(tenant uuid.UUID) map[string]int
}

// MemoryStore is the dev and test Store. It is not persistent.
type MemoryStore struct {
	mu   sync.RWMutex
	tags map[uuid.UUID][]Tag
	docs Documents
	// files are the memory files' tags, kept in step like docs (SetFiles).
	files Documents
	log   *activity.MemoryStore
	now   func() time.Time
}

// SetActivity makes the store write an entry for every change, as the Postgres
// store does.
func (m *MemoryStore) SetActivity(log *activity.MemoryStore) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.log = log
}

// SetFiles keeps the files' tags in step too: renamed and removed with the
// tag, and counted in Tag.Files.
func (m *MemoryStore) SetFiles(files Documents) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.files = files
}

// holders are the stores that carry tags, read without holding m.mu.
func (m *MemoryStore) holders() (docs, files Documents) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.docs, m.files
}

// countsOf is the tenant's per-tag counts in h, or none when h is nil.
func countsOf(h Documents, tenant uuid.UUID) map[string]int {
	if h == nil {
		return nil
	}
	return h.TagCounts(tenant)
}

// NewMemoryStore returns an empty store that keeps docs' tags in step; docs
// may be nil when there are no documents to keep in step.
func NewMemoryStore(docs Documents) *MemoryStore {
	return &MemoryStore{tags: map[uuid.UUID][]Tag{}, docs: docs, now: time.Now}
}

var _ Store = (*MemoryStore)(nil)

// Has reports whether the tenant has the tag: the check content.MemoryStore
// runs on every tag a document is given.
func (m *MemoryStore) Has(tenant uuid.UUID, name string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.index(tenant, name) >= 0
}

func (m *MemoryStore) index(tenant uuid.UUID, name string) int {
	return slices.IndexFunc(m.tags[tenant], func(t Tag) bool { return t.Name == name })
}

func (m *MemoryStore) List(_ context.Context, tenant uuid.UUID) ([]Tag, error) {
	docs, files := m.holders()
	counts, fileCounts := countsOf(docs, tenant), countsOf(files, tenant)
	m.mu.RLock()
	out := slices.Clone(m.tags[tenant])
	m.mu.RUnlock()
	for i := range out {
		out[i].Documents = counts[out[i].Name]
		out[i].Files = fileCounts[out[i].Name]
	}
	if out == nil {
		out = []Tag{}
	}
	slices.SortFunc(out, func(a, b Tag) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

func (m *MemoryStore) Create(ctx context.Context, tenant uuid.UUID, in NewTag) (Tag, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.index(tenant, in.Name) >= 0 {
		return Tag{}, ErrConflict
	}
	now := m.now().UTC()
	t := Tag{ID: uuid.New(), Name: in.Name, Label: in.Label, CreatedAt: now, UpdatedAt: now}
	m.tags[tenant] = append(m.tags[tenant], t)
	m.log.Record(ctx, activity.TagCreated.In(tenant, t.ID, t.Label, activity.None{}))
	return t, nil
}

// Update and Delete change the tag under the store's lock and the documents
// after it is released: content.MemoryStore asks Has under its own lock, so
// holding both here would deadlock against a concurrent document save.
func (m *MemoryStore) Update(ctx context.Context, tenant uuid.UUID, name string, p Patch) (Tag, error) {
	t, err := m.update(ctx, tenant, name, p)
	if err != nil {
		return t, err
	}
	docs, files := m.holders()
	for _, h := range []Documents{docs, files} {
		if h != nil && t.Name != name {
			h.RetagAll(tenant, name, t.Name)
		}
	}
	t.Documents = countsOf(docs, tenant)[t.Name]
	t.Files = countsOf(files, tenant)[t.Name]
	return t, nil
}

func (m *MemoryStore) update(ctx context.Context, tenant uuid.UUID, name string, p Patch) (Tag, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	i := m.index(tenant, name)
	if i < 0 {
		return Tag{}, ErrNotFound
	}
	t := m.tags[tenant][i]
	if p.Name != nil && *p.Name != name {
		if m.index(tenant, *p.Name) >= 0 {
			return Tag{}, ErrConflict
		}
		t.Name = *p.Name
	}
	if p.Label != nil {
		t.Label = *p.Label
	}
	changed := t.Name != name || t.Label != m.tags[tenant][i].Label
	t.UpdatedAt = m.now().UTC()
	m.tags[tenant][i] = t
	if changed {
		m.log.Record(ctx, activity.TagRenamed.In(tenant, t.ID, t.Label, activity.None{}))
	}
	return t, nil
}

func (m *MemoryStore) Delete(ctx context.Context, tenant uuid.UUID, name string) (int, error) {
	m.mu.Lock()
	i := m.index(tenant, name)
	if i < 0 {
		m.mu.Unlock()
		return 0, ErrNotFound
	}
	gone := m.tags[tenant][i]
	m.tags[tenant] = slices.Delete(m.tags[tenant], i, i+1)
	docs, files, log := m.docs, m.files, m.log
	m.mu.Unlock()
	n := 0
	for _, h := range []Documents{docs, files} {
		if h != nil {
			n += h.RetagAll(tenant, name, "")
		}
	}
	log.Record(ctx, activity.TagDeleted.In(tenant, gone.ID, gone.Label, activity.Count{Count: n}))
	return n, nil
}

func (m *MemoryStore) Missing(_ context.Context, tenant uuid.UUID, names []string) ([]string, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []string
	for _, n := range names {
		if m.index(tenant, n) < 0 {
			out = append(out, n)
		}
	}
	return out, nil
}
