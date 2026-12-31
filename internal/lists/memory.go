package lists

import (
	"context"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/activity"
)

// MemoryStore is the dev and test Store. It is not persistent.
type MemoryStore struct {
	mu    sync.RWMutex
	lists map[uuid.UUID][]*memList
	now   func() time.Time
	log   *activity.MemoryStore // nil = changes write no entry
}

type memList struct {
	List
	entries []Entry // in order; Position is the index
}

// NewMemoryStore returns an empty store.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{lists: map[uuid.UUID][]*memList{}, now: time.Now}
}

var _ Store = (*MemoryStore)(nil)

func (m *MemoryStore) find(tenant uuid.UUID, name string) (*memList, error) {
	for _, l := range m.lists[tenant] {
		if l.Name == name {
			return l, nil
		}
	}
	return nil, ErrNotFound
}

func (l *memList) view() List {
	out := l.List
	out.Entries = len(l.entries)
	return out
}

func cloneEntry(e Entry, pos int) Entry {
	e.Names = maps.Clone(e.Names)
	if e.Names == nil {
		e.Names = map[string]string{}
	}
	e.Position = pos
	return e
}

func (l *memList) index(value string) int {
	return slices.IndexFunc(l.entries, func(e Entry) bool { return e.Value == value })
}

func (m *MemoryStore) Lists(_ context.Context, tenant uuid.UUID) ([]List, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]List, 0, len(m.lists[tenant]))
	for _, l := range m.lists[tenant] {
		out = append(out, l.view())
	}
	slices.SortFunc(out, func(a, b List) int {
		return strings.Compare(strings.ToLower(a.Label)+"\x00"+a.Name, strings.ToLower(b.Label)+"\x00"+b.Name)
	})
	return out, nil
}

func (m *MemoryStore) Get(_ context.Context, tenant uuid.UUID, name string) (List, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	l, err := m.find(tenant, name)
	if err != nil {
		return List{}, err
	}
	out := l.view()
	out.Languages = languages(l.entries)
	return out, nil
}

func (m *MemoryStore) Create(ctx context.Context, tenant uuid.UUID, in NewList) (List, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, err := m.find(tenant, in.Name); err == nil {
		return List{}, ErrConflict
	}
	now := m.now().UTC()
	l := &memList{List: List{ID: uuid.New(), Name: in.Name, Label: in.Label, CreatedAt: now, UpdatedAt: now}}
	m.lists[tenant] = append(m.lists[tenant], l)
	m.log.Record(ctx, entry(activity.ListCreated, tenant, l.List))
	return l.view(), nil
}

func (m *MemoryStore) Update(ctx context.Context, tenant uuid.UUID, name string, p Patch) (List, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	l, err := m.find(tenant, name)
	if err != nil {
		return List{}, err
	}
	was := l.List
	if p.Name != nil && *p.Name != name {
		if _, err := m.find(tenant, *p.Name); err == nil {
			return List{}, ErrConflict
		}
		l.Name = *p.Name
	}
	if p.Label != nil {
		l.Label = *p.Label
	}
	l.UpdatedAt = m.now().UTC()
	if l.Name != was.Name || l.Label != was.Label {
		m.log.Record(ctx, entry(activity.ListRenamed, tenant, l.List))
	}
	return l.view(), nil
}

func (m *MemoryStore) Delete(ctx context.Context, tenant uuid.UUID, name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	i := slices.IndexFunc(m.lists[tenant], func(l *memList) bool { return l.Name == name })
	if i < 0 {
		return ErrNotFound
	}
	m.log.Record(ctx, entry(activity.ListDeleted, tenant, m.lists[tenant][i].List))
	m.lists[tenant] = slices.Delete(m.lists[tenant], i, i+1)
	return nil
}

// matches reports whether e contains search in its value or a name.
func matches(e Entry, search string) bool {
	if search == "" {
		return true
	}
	s := strings.ToLower(search)
	if strings.Contains(strings.ToLower(e.Value), s) {
		return true
	}
	for _, n := range e.Names {
		if strings.Contains(strings.ToLower(n), s) {
			return true
		}
	}
	return false
}

func (m *MemoryStore) Entries(_ context.Context, tenant uuid.UUID, list string, q Query) (Page, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	l, err := m.find(tenant, list)
	if err != nil {
		return Page{}, err
	}
	page := Page{Entries: []Entry{}}
	for i, e := range l.entries {
		if !matches(e, q.Search) {
			continue
		}
		if page.Total >= q.Offset && len(page.Entries) < q.Limit {
			page.Entries = append(page.Entries, cloneEntry(e, i))
		}
		page.Total++
	}
	return page, nil
}

func (m *MemoryStore) AllEntries(_ context.Context, tenant uuid.UUID, list string) ([]Entry, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	l, err := m.find(tenant, list)
	if err != nil {
		return nil, err
	}
	return l.all(), nil
}

func (l *memList) all() []Entry {
	out := make([]Entry, len(l.entries))
	for i, e := range l.entries {
		out[i] = cloneEntry(e, i)
	}
	return out
}

func (m *MemoryStore) Entry(_ context.Context, tenant uuid.UUID, list, value string) (Entry, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	l, err := m.find(tenant, list)
	if err != nil {
		return Entry{}, err
	}
	i := l.index(value)
	if i < 0 {
		return Entry{}, ErrNotFound
	}
	return cloneEntry(l.entries[i], i), nil
}

func (m *MemoryStore) AddEntries(ctx context.Context, tenant uuid.UUID, list string, in []Entry) ([]Entry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	l, err := m.find(tenant, list)
	if err != nil {
		return nil, err
	}
	for _, e := range in {
		if l.index(e.Value) >= 0 {
			return nil, ErrConflict
		}
	}
	out := make([]Entry, len(in))
	for i, e := range in {
		out[i] = cloneEntry(e, len(l.entries))
		l.entries = append(l.entries, cloneEntry(e, 0))
	}
	l.UpdatedAt = m.now().UTC()
	m.log.Record(ctx, counted(activity.ListEntriesAdded, tenant, l.List, len(in)))
	return out, nil
}

func (m *MemoryStore) UpdateEntry(ctx context.Context, tenant uuid.UUID, list, value string, p EntryPatch) (Entry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	l, err := m.find(tenant, list)
	if err != nil {
		return Entry{}, err
	}
	i := l.index(value)
	if i < 0 {
		return Entry{}, ErrNotFound
	}
	e := l.entries[i]
	was := e
	if p.Value != nil && *p.Value != value {
		if l.index(*p.Value) >= 0 {
			return Entry{}, ErrConflict
		}
		e.Value = *p.Value
	}
	if p.Names != nil {
		e.Names = maps.Clone(*p.Names)
	}
	l.entries[i] = e
	l.UpdatedAt = m.now().UTC()
	if e.Value != was.Value || !maps.Equal(e.Names, was.Names) {
		m.log.Record(ctx, entry(activity.ListEntryUpdated, tenant, l.List))
	}
	return cloneEntry(e, i), nil
}

func (m *MemoryStore) MoveEntry(ctx context.Context, tenant uuid.UUID, list, value string, to int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	l, err := m.find(tenant, list)
	if err != nil {
		return err
	}
	i := l.index(value)
	if i < 0 {
		return ErrNotFound
	}
	l.entries = moved(l.entries, i, to)
	if l.entries[i].Value == value {
		return nil
	}
	l.UpdatedAt = m.now().UTC()
	m.log.Record(ctx, entry(activity.ListEntryMoved, tenant, l.List))
	return nil
}

// moved is s with the element at from put at to (clamped to the end).
func moved[T any](s []T, from, to int) []T {
	v := s[from]
	s = slices.Delete(s, from, from+1)
	to = min(to, len(s))
	return slices.Insert(s, to, v)
}

func (m *MemoryStore) DeleteEntry(ctx context.Context, tenant uuid.UUID, list, value string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	l, err := m.find(tenant, list)
	if err != nil {
		return err
	}
	i := l.index(value)
	if i < 0 {
		return ErrNotFound
	}
	l.entries = slices.Delete(l.entries, i, i+1)
	l.UpdatedAt = m.now().UTC()
	m.log.Record(ctx, entry(activity.ListEntryDeleted, tenant, l.List))
	return nil
}

func (m *MemoryStore) Put(ctx context.Context, tenant uuid.UUID, list string, plan func([]Entry) ([]Entry, error)) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	l, err := m.find(tenant, list)
	if err != nil {
		return err
	}
	put, err := plan(l.all())
	if err != nil || len(put) == 0 {
		return err
	}
	for _, e := range put {
		if i := l.index(e.Value); i >= 0 {
			l.entries[i].Names = maps.Clone(e.Names)
			continue
		}
		l.entries = append(l.entries, cloneEntry(e, 0))
	}
	l.UpdatedAt = m.now().UTC()
	m.log.Record(ctx, counted(activity.ListImported, tenant, l.List, len(put)))
	return nil
}
