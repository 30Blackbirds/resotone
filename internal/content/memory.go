package content

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/query"
)

// MemoryStore is an in-memory Store for dev/test only. It is NOT persistent, so
// app.Run refuses to use it in production. It simulates RLS by filtering every
// operation on tenantID.
type MemoryStore struct {
	mu       sync.RWMutex
	byID     map[uuid.UUID]Document
	versions []Version
	now      func() time.Time
	newUUID  func() uuid.UUID
	outbox   func(context.Context, Event) // nil = changes are not reported
	// knownTag answers whether a tenant has a tag: the memory twin of the
	// Postgres trigger. nil accepts every well-formed tag.
	knownTag func(tenantID uuid.UUID, name string) bool
}

// NewMemoryStore constructs an empty in-memory store.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		byID:    make(map[uuid.UUID]Document),
		now:     time.Now,
		newUUID: uuid.New,
	}
}

var _ Store = (*MemoryStore)(nil)

func (s *MemoryStore) List(_ context.Context, tenantID uuid.UUID, f ListFilter) ([]Document, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := s.selectDocs(tenantID, f)
	if f.Sort != nil {
		env := s.queryEnv(tenantID, f)
		sort.Slice(out, func(i, j int) bool { return f.Sort.Less(queryDoc(out[i]), queryDoc(out[j]), env) })
	} else {
		sort.Slice(out, func(i, j int) bool { return before(out[i], out[j], f.Order) })
	}
	return f.page(out), nil
}

// Count is the number of documents f selects, ignoring its cursor, offset and limit.
func (s *MemoryStore) Count(_ context.Context, tenantID uuid.UUID, f ListFilter) (int, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.selectDocs(tenantID, f)), nil
}

// selectDocs is the tenant's documents that pass f's type, status, bin and
// filter conditions, in no order. The caller holds the lock.
func (s *MemoryStore) selectDocs(tenantID uuid.UUID, f ListFilter) []Document {
	var env query.Env
	if f.Where != nil {
		env = s.queryEnv(tenantID, f)
	}
	out := make([]Document, 0)
	for _, d := range s.byID {
		if d.TenantID != tenantID || !f.matches(d) {
			continue
		}
		if f.Where != nil && !f.Where.Match(queryDoc(d), env) {
			continue
		}
		out = append(out, cloneDoc(d))
	}
	return out
}

// queryEnv resolves a reference the way the SQL does: only a published,
// not-deleted document of the declared type in the same tenant. The caller
// holds the lock.
func (s *MemoryStore) queryEnv(tenantID uuid.UUID, f ListFilter) query.Env {
	return query.Env{Loc: f.Locale, Lookup: func(typ, id string) (query.Doc, bool) {
		u, err := uuid.Parse(id)
		if err != nil {
			return query.Doc{}, false
		}
		d, ok := s.byID[u]
		if !ok || d.TenantID != tenantID || d.Type != typ || d.Dataset != DefaultDataset ||
			d.Status != StatusPublished || d.DeletedAt != nil {
			return query.Doc{}, false
		}
		return queryDoc(d), true
	}}
}

// queryDoc is d as the filter evaluator reads it.
func queryDoc(d Document) query.Doc {
	var body map[string]any
	_ = json.Unmarshal(d.Body, &body)
	return query.Doc{
		ID: d.ID.String(), Slug: d.Slug, Title: d.Title,
		PublishedAt: d.PublishedAt, UpdatedAt: &d.UpdatedAt, CreatedAt: &d.CreatedAt,
		Body: body,
	}
}

// matches reports whether d passes f's type, status and bin filters.
func (f ListFilter) matches(d Document) bool {
	if f.Type != "" && d.Type != f.Type {
		return false
	}
	if f.Status != "" && d.Status != f.Status {
		return false
	}
	if !d.HasTags(f.Tags) {
		return false
	}
	// The bin is a separate axis from status: a deleted document keeps the
	// status it had, so filtering on status alone would show it again.
	switch f.Deleted {
	case DeletedExclude:
		return d.DeletedAt == nil
	case DeletedOnly:
		return d.DeletedAt != nil
	default:
		return true
	}
}

// page cuts sorted documents to the ones after f.After, at most f.Limit of them.
func (f ListFilter) page(sorted []Document) []Document {
	if f.After != nil && f.Sort == nil {
		start := sort.Search(len(sorted), func(i int) bool { return startsAfter(sorted[i], *f.After, f.Order) })
		sorted = sorted[start:]
	}
	if f.Offset > 0 {
		if f.Offset >= len(sorted) {
			return sorted[:0]
		}
		sorted = sorted[f.Offset:]
	}
	if f.Limit > 0 && len(sorted) > f.Limit {
		sorted = sorted[:f.Limit]
	}
	return sorted
}

func (s *MemoryStore) Get(_ context.Context, tenantID, id uuid.UUID) (Document, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	d, ok := s.byID[id]
	if !ok || d.TenantID != tenantID {
		return Document{}, ErrNotFound
	}
	return cloneDoc(d), nil
}

func (s *MemoryStore) GetPublished(_ context.Context, tenantID uuid.UUID, typ, slug string) (Document, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, d := range s.byID {
		if d.TenantID == tenantID && d.Type == typ && d.Slug == slug && d.Status == StatusPublished && d.DeletedAt == nil {
			return cloneDoc(d), nil
		}
	}
	return Document{}, ErrNotFound
}

func (s *MemoryStore) GetBySlug(_ context.Context, tenantID uuid.UUID, typ, slug string) (Document, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, d := range s.byID {
		if d.TenantID == tenantID && d.Type == typ && d.Slug == slug && d.DeletedAt == nil {
			return cloneDoc(d), nil
		}
	}
	return Document{}, ErrNotFound
}

func (s *MemoryStore) Create(_ context.Context, tenantID uuid.UUID, in CreateInput) (Document, error) {
	if err := in.Validate(); err != nil {
		return Document{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	// Only LIVE documents reserve a slug — the same rule the partial unique
	// index enforces in Postgres (migrations/0008). A page in the bin must not
	// block recreating it, or the bin becomes a trap instead of an undo.
	for _, d := range s.byID {
		if d.TenantID == tenantID && d.Dataset == DefaultDataset && d.Type == in.Type && d.Slug == in.Slug && d.DeletedAt == nil {
			return Document{}, ErrSlugConflict
		}
	}

	now := s.now().UTC()
	d := Document{
		ID:        s.newUUID(),
		TenantID:  tenantID,
		Dataset:   DefaultDataset,
		Type:      in.Type,
		Slug:      in.Slug,
		Title:     in.Title,
		Body:      append(json.RawMessage(nil), in.Body...),
		Status:    StatusDraft,
		Tags:      []string{},
		Version:   1,
		CreatedAt: now,
		UpdatedAt: now,
	}
	s.byID[d.ID] = d
	return cloneDoc(d), nil
}

func (s *MemoryStore) Update(ctx context.Context, tenantID, id uuid.UUID, in UpdateInput) (Document, error) {
	if err := in.Validate(); err != nil {
		return Document{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	d, ok := s.byID[id]
	if !ok || d.TenantID != tenantID {
		return Document{}, ErrNotFound
	}
	if d.DeletedAt != nil {
		return Document{}, ErrDeleted
	}
	if in.IfVersion != nil && d.Version != *in.IfVersion {
		return Document{}, ErrVersionConflict
	}
	if in.Type != nil {
		d.Type = *in.Type
	}
	if in.Title != nil {
		d.Title = *in.Title
	}
	if in.Body != nil {
		d.Body = append(json.RawMessage(nil), (*in.Body)...)
	}
	if in.Tags != nil {
		if s.knownTag != nil {
			for _, t := range *in.Tags {
				if !s.knownTag(tenantID, t) {
					return Document{}, fmt.Errorf("%w: %s", ErrUnknownTag, t)
				}
			}
		}
		d.Tags = *in.Tags
	}
	d.Version++
	d.UpdatedAt = s.now().UTC()
	s.byID[id] = d
	if d.Status == StatusPublished {
		s.emit(ctx, EventPublished, d)
	}
	return cloneDoc(d), nil
}

func (s *MemoryStore) Publish(ctx context.Context, tenantID, id uuid.UUID) (Document, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	d, ok := s.byID[id]
	if !ok || d.TenantID != tenantID {
		return Document{}, ErrNotFound
	}
	if d.DeletedAt != nil {
		return Document{}, ErrDeleted
	}
	now := s.now().UTC()
	d.Status = StatusPublished
	d.PublishedAt = &now
	d.Version++
	d.UpdatedAt = now
	s.byID[id] = d
	s.versions = append(s.versions, Version{
		ID: s.newUUID(), DocumentID: d.ID, Version: d.Version, Title: d.Title,
		Body: append(json.RawMessage(nil), d.Body...), Status: d.Status, CreatedAt: now,
	})
	s.emit(ctx, EventPublished, d)
	return cloneDoc(d), nil
}

func (s *MemoryStore) ListVersions(_ context.Context, tenantID, docID uuid.UUID) ([]Version, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if d, ok := s.byID[docID]; !ok || d.TenantID != tenantID {
		return []Version{}, nil
	}
	out := make([]Version, 0)
	for i := len(s.versions) - 1; i >= 0; i-- {
		if s.versions[i].DocumentID == docID {
			v := s.versions[i]
			v.Body = append(json.RawMessage(nil), v.Body...)
			out = append(out, v)
		}
	}
	return out, nil
}

func (s *MemoryStore) Unpublish(ctx context.Context, tenantID, id uuid.UUID) (Document, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.byID[id]
	if !ok || d.TenantID != tenantID {
		return Document{}, ErrNotFound
	}
	if d.DeletedAt != nil {
		return Document{}, ErrDeleted
	}
	wasPublished := d.Status == StatusPublished
	d.Status = StatusDraft
	d.Version++
	d.UpdatedAt = s.now().UTC()
	s.byID[id] = d
	if wasPublished {
		s.emit(ctx, EventUnpublished, d)
	}
	return cloneDoc(d), nil
}

func (s *MemoryStore) Rollback(ctx context.Context, tenantID, docID uuid.UUID, version int) (Document, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.byID[docID]
	if !ok || d.TenantID != tenantID {
		return Document{}, ErrNotFound
	}
	if d.DeletedAt != nil {
		return Document{}, ErrDeleted
	}
	var snap *Version
	for i := range s.versions {
		if s.versions[i].DocumentID == docID && s.versions[i].Version == version {
			snap = &s.versions[i]
			break
		}
	}
	if snap == nil {
		return Document{}, ErrNotFound
	}
	wasPublished := d.Status == StatusPublished
	d.Title = snap.Title
	d.Body = append(json.RawMessage(nil), snap.Body...)
	d.Status = StatusDraft
	d.Version++
	d.UpdatedAt = s.now().UTC()
	s.byID[docID] = d
	if wasPublished {
		s.emit(ctx, EventUnpublished, d)
	}
	return cloneDoc(d), nil
}

// cloneDoc deep-copies the mutable Body slice and PublishedAt pointer so callers
// cannot mutate stored state through a returned Document.
func cloneDoc(d Document) Document {
	c := d
	c.Body = append(json.RawMessage(nil), d.Body...)
	c.Tags = append(make([]string, 0, len(d.Tags)), d.Tags...)
	if d.PublishedAt != nil {
		t := *d.PublishedAt
		c.PublishedAt = &t
	}
	return c
}

// SoftDelete puts a document in the bin. The row, its versions and its history
// stay; only `DeletedAt` changes. Version is NOT bumped: deleting is not an
// edit of the content, and bumping it would make the ETag change for a
// document nobody can read any more.
func (s *MemoryStore) SoftDelete(ctx context.Context, tenantID, id uuid.UUID) (Document, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	d, ok := s.byID[id]
	if !ok || d.TenantID != tenantID {
		return Document{}, ErrNotFound
	}
	if d.DeletedAt != nil {
		return Document{}, ErrDeleted
	}
	now := s.now().UTC()
	d.DeletedAt = &now
	d.UpdatedAt = now
	s.byID[id] = d
	if d.Status == StatusPublished {
		s.emit(ctx, EventDeleted, d)
	}
	return cloneDoc(d), nil
}

// Restore takes a document back out of the bin — unless a live document has
// taken its slug in the meantime, in which case the LIVE one keeps it and the
// restore fails. Silently renaming either document would be worse: one of them
// would stop answering on the URL its readers use.
func (s *MemoryStore) Restore(ctx context.Context, tenantID, id uuid.UUID) (Document, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	d, ok := s.byID[id]
	if !ok || d.TenantID != tenantID {
		return Document{}, ErrNotFound
	}
	if d.DeletedAt == nil {
		return Document{}, ErrNotDeleted
	}
	for _, other := range s.byID {
		if other.ID != d.ID && other.TenantID == tenantID && other.Dataset == d.Dataset &&
			other.Type == d.Type && other.Slug == d.Slug && other.DeletedAt == nil {
			return Document{}, ErrSlugConflict
		}
	}
	now := s.now().UTC()
	d.DeletedAt = nil
	d.UpdatedAt = now
	s.byID[id] = d
	if d.Status == StatusPublished {
		s.emit(ctx, EventPublished, d)
	}
	return cloneDoc(d), nil
}
