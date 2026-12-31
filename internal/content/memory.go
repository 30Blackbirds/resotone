package content

import (
	"context"
	"encoding/json"
	"slices"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/query"
)

// MemoryStore is an in-memory Store for dev/test only. It is NOT persistent, so
// app.Run refuses to use it in production. It simulates RLS by filtering every
// operation on tenantID.
type MemoryStore struct {
	mu        sync.RWMutex
	byID      map[uuid.UUID]Document
	versions  []Version
	drafts    map[uuid.UUID]draftRow
	schedules map[uuid.UUID]memSchedule
	folders   map[uuid.UUID]memFolder
	addresses []oldAddress
	reviews   map[uuid.UUID]Review
	changes   map[uuid.UUID]memChange
	// liveNames are the names that documents of renamed global components are
	// delivered under until they are published again (documents.live_name).
	liveNames map[uuid.UUID]string
	now       func() time.Time
	newUUID   func() uuid.UUID
	outbox    func(context.Context, Event) // nil = changes are not reported
	log       *activity.MemoryStore        // nil = changes write no entry
	// knownTag answers whether a tenant has a tag: the memory twin of the
	// Postgres trigger. nil accepts every well-formed tag.
	knownTag func(tenantID uuid.UUID, name string) bool
	// approvalRequired is the project's setting; nil is off everywhere.
	approvalRequired func(ctx context.Context, tenantID uuid.UUID) bool
}

// NewMemoryStore constructs an empty in-memory store.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		byID:      make(map[uuid.UUID]Document),
		drafts:    make(map[uuid.UUID]draftRow),
		liveNames: make(map[uuid.UUID]string),
		schedules: make(map[uuid.UUID]memSchedule),
		folders:   make(map[uuid.UUID]memFolder),
		reviews:   make(map[uuid.UUID]Review),
		changes:   make(map[uuid.UUID]memChange),
		now:       time.Now,
		newUUID:   uuid.New,
	}
}

var _ Store = (*MemoryStore)(nil)

func (s *MemoryStore) List(ctx context.Context, tenantID uuid.UUID, f ListFilter) ([]Document, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := s.selectDocs(ctx, tenantID, f)
	if f.Sort != nil {
		env := s.queryEnv(tenantID, f)
		sort.Slice(out, func(i, j int) bool { return f.Sort.Less(queryDoc(out[i]), queryDoc(out[j]), env) })
	} else {
		sort.Slice(out, func(i, j int) bool { return before(out[i], out[j], f.Order) })
	}
	return f.page(out), nil
}

// Count is the number of documents f selects, ignoring its cursor, offset and limit.
func (s *MemoryStore) Count(ctx context.Context, tenantID uuid.UUID, f ListFilter) (int, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.selectDocs(ctx, tenantID, f)), nil
}

// selectDocs is the tenant's documents that pass f's type, status, bin and
// filter conditions, in no order. The caller holds the lock.
func (s *MemoryStore) selectDocs(ctx context.Context, tenantID uuid.UUID, f ListFilter) []Document {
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
		if f.NoBody {
			d.Body = json.RawMessage(`{}`)
		}
		out = append(out, readDoc(ctx, d))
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

// matches reports whether d passes f's type, slug, status and bin filters.
func (f ListFilter) matches(d Document) bool {
	if f.Type != "" && d.Type != f.Type {
		return false
	}
	if slices.Contains(f.NotTypes, d.Type) || (f.Slug != "" && d.Slug != f.Slug) {
		return false
	}
	if f.Status != "" && d.Status != f.Status {
		return false
	}
	if len(f.IDs) > 0 && !slices.Contains(f.IDs, d.ID) {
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

func (s *MemoryStore) Get(ctx context.Context, tenantID, id uuid.UUID) (Document, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	d, ok := s.byID[id]
	if !ok || d.TenantID != tenantID {
		return Document{}, ErrNotFound
	}
	return readDoc(ctx, d), nil
}

func (s *MemoryStore) GetPublished(ctx context.Context, tenantID uuid.UUID, typ, slug string) (Document, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, d := range s.byID {
		if d.TenantID == tenantID && d.Type == typ && d.Slug == slug && d.Status == StatusPublished && d.DeletedAt == nil {
			return readDoc(ctx, d), nil
		}
	}
	return Document{}, ErrNotFound
}

// GetBySlug is the preview read: the draft, found by its draft slug.
func (s *MemoryStore) GetBySlug(ctx context.Context, tenantID uuid.UUID, typ, slug string) (Document, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, d := range s.byID {
		if d.TenantID != tenantID || d.Type != typ || d.DeletedAt != nil {
			continue
		}
		if c := s.saved(ctx, d); c.Slug == slug {
			return c, nil
		}
	}
	return Document{}, ErrNotFound
}

func (s *MemoryStore) GetDraft(ctx context.Context, tenantID, id uuid.UUID) (Document, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	d, ok := s.byID[id]
	if !ok || d.TenantID != tenantID || d.DeletedAt != nil {
		return Document{}, ErrNotFound
	}
	return s.saved(ctx, d), nil
}

// saved is a copy of d with its draft on top. The caller holds the lock.
func (s *MemoryStore) saved(ctx context.Context, d Document) Document {
	c := readDoc(ctx, d)
	if dr, ok := s.drafts[d.ID]; ok {
		c.HasDraft = true
		c.Title, c.Slug, c.Body, c.UpdatedAt = dr.Title, dr.Slug, readBody(ctx, d.Type, append(json.RawMessage(nil), dr.Body...)), dr.UpdatedAt
	}
	return c
}

func (s *MemoryStore) Create(ctx context.Context, tenantID uuid.UUID, in CreateInput) (Document, error) {
	if err := in.Validate(); err != nil {
		return Document{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.mwatch(ctx)()

	folder, slug, err := s.mfolders(tenantID).place(in.placement(), in.Slug)
	if err != nil {
		return Document{}, err
	}
	// Only LIVE documents reserve a slug — the same rule the partial unique
	// index enforces in Postgres (migrations/0008). A page in the bin must not
	// block recreating it, or the bin becomes a trap instead of an undo. An
	// address a page takes at its next publish is taken too.
	if err := s.mslugFree(Document{TenantID: tenantID, Dataset: DefaultDataset, Type: in.Type}, slug); err != nil {
		return Document{}, err
	}
	if err := s.checkTags(tenantID, in.Tags); err != nil {
		return Document{}, err
	}

	now := s.now().UTC()
	d := Document{
		ID:        s.newUUID(),
		TenantID:  tenantID,
		Dataset:   DefaultDataset,
		Type:      in.Type,
		Slug:      slug,
		FolderID:  folder,
		Title:     in.Title,
		Body:      append(json.RawMessage(nil), in.Body...),
		Status:    StatusDraft,
		Tags:      append([]string{}, in.Tags...),
		Version:   1,
		CreatedAt: now,
		UpdatedAt: now,
	}
	s.byID[d.ID] = d
	s.mhistory(ctx, d, ActionCreated, d.Title, d.Slug, d.Body, d.Status)
	s.mrecord(ctx, d, in.created())
	if in.SavedDraft {
		s.emit(ctx, EventDraftSaved, d, d)
	}
	return readDoc(ctx, d), nil
}

func (s *MemoryStore) Update(ctx context.Context, tenantID, id uuid.UUID, in UpdateInput) (Document, error) {
	if err := in.Validate(); err != nil {
		return Document{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.mwatch(ctx)()

	d, ok := s.byID[id]
	if !ok || d.TenantID != tenantID {
		return Document{}, ErrNotFound
	}
	if d.DeletedAt != nil {
		return Document{}, ErrDeleted
	}
	if err := in.allowed(d); err != nil {
		return Document{}, err
	}
	if d.Status == StatusPublished && in.changesPage() && s.mpageState(ctx, d, in.types(d.Type)...).required {
		return Document{}, ErrApprovalRequired
	}
	was := d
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
		if err := s.checkTags(tenantID, *in.Tags); err != nil {
			return Document{}, err
		}
		d.Tags = *in.Tags
	}
	d.Version++
	d.UpdatedAt = s.now().UTC()
	s.byID[id] = d
	s.mrecord(ctx, d, in.updated(was, d)...)
	if d.Status == StatusPublished {
		s.mhistory(ctx, d, ActionPublished, d.Title, d.Slug, d.Body, d.Status)
		s.emit(ctx, EventPublished, was, d)
	} else if in.changesPage() {
		s.emit(ctx, EventDraftSaved, d, d)
	}
	return readDoc(ctx, d), nil
}

// Publish makes the draft live, even when it is live already (see the
// Postgres store).
func (s *MemoryStore) Publish(ctx context.Context, tenantID, id uuid.UUID) (Document, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.mwatch(ctx)()
	st, err := s.mstate(ctx, tenantID, id)
	if err != nil {
		return Document{}, err
	}
	return s.mpublish(ctx, st, ActionPublished, true)
}

// Unpublish takes a document back to a draft; a pending draft becomes its content.
func (s *MemoryStore) Unpublish(ctx context.Context, tenantID, id uuid.UUID) (Document, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.mwatch(ctx)()
	st, err := s.mstate(ctx, tenantID, id)
	if err != nil {
		return Document{}, err
	}
	return s.munpublish(ctx, st)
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

// readDoc is a copy of a stored document as callers see it (see readBody).
func readDoc(ctx context.Context, d Document) Document {
	c := cloneDoc(d)
	c.Body = readBody(ctx, d.Type, c.Body)
	return c
}

// SoftDelete puts a document in the bin. The row, its versions and its history
// stay; only `DeletedAt` changes. Version is NOT bumped: deleting is not an
// edit of the content, and bumping it would make the ETag change for a
// document nobody can read any more.
func (s *MemoryStore) SoftDelete(ctx context.Context, tenantID, id uuid.UUID) (Document, error) {
	return s.softDelete(ctx, tenantID, id, false)
}

// SoftDeleteDraft implements Store.
func (s *MemoryStore) SoftDeleteDraft(ctx context.Context, tenantID, id uuid.UUID) (Document, error) {
	return s.softDelete(ctx, tenantID, id, true)
}

func (s *MemoryStore) softDelete(ctx context.Context, tenantID, id uuid.UUID, draftOnly bool) (Document, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.mwatch(ctx)()

	d, ok := s.byID[id]
	if !ok || d.TenantID != tenantID {
		return Document{}, ErrNotFound
	}
	if d.DeletedAt != nil {
		return Document{}, ErrDeleted
	}
	if draftOnly && d.Status == StatusPublished {
		return Document{}, ErrPublished
	}
	now := s.now().UTC()
	d.DeletedAt = &now
	d.UpdatedAt = now
	s.byID[id] = d
	s.mrecord(ctx, s.saved(ctx, d), activity.DocumentDeleted)
	if d.Status == StatusPublished {
		s.emit(ctx, EventDeleted, d, d)
	}
	return readDoc(ctx, d), nil
}

// Restore implements Store. Renaming either of two documents with one slug by
// itself would be worse than refusing: one of them would stop answering on the
// URL its readers use.
func (s *MemoryStore) Restore(ctx context.Context, tenantID, id uuid.UUID, slug string) (Document, error) {
	if slug != "" && !ValidSlug(slug) {
		return Document{}, ErrInvalidSlug
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.mwatch(ctx)()

	st, err := s.mread(ctx, tenantID, id)
	if err != nil {
		return Document{}, err
	}
	if st.doc.DeletedAt == nil {
		return Document{}, ErrNotDeleted
	}
	_, own, _ := st.current()
	to := &Placement{ID: st.doc.FolderID}
	if slug != "" {
		to = nil
	} else {
		slug = own
	}
	folder, slug, err := s.mfolders(tenantID).place(to, slug)
	if err != nil {
		return Document{}, err
	}
	if err := s.mslugFree(st.doc, slug); err != nil {
		return Document{}, s.mwithFreeSlug(st.doc, slug, err)
	}
	st.doc.FolderID = folder
	s.mmoveTo(id, folder)
	if st.doc.Status == StatusPublished || slug != own {
		if st.doc, err = s.mtoDraft(ctx, st, slug, ActionRestored); err != nil {
			return Document{}, err
		}
	} else {
		st.doc.DeletedAt, st.doc.UpdatedAt = nil, s.now().UTC()
		s.byID[id] = st.doc
	}
	delete(s.schedules, id)
	s.mrecord(ctx, st.doc, activity.DocumentRestored)
	return readDoc(ctx, st.doc), nil
}

// Purge implements Store. Comments live in a store of their own here, reached
// only through a document that exists.
func (s *MemoryStore) Purge(ctx context.Context, tenantID, id uuid.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.byID[id]
	if !ok || d.TenantID != tenantID {
		return ErrNotFound
	}
	if d.DeletedAt == nil {
		return ErrNotDeleted
	}
	s.mrecord(ctx, s.saved(ctx, d), activity.DocumentPurged)
	s.mpurge(id)
	return nil
}

// PurgeType is the in-memory store's PurgeType: every document of a type goes
// for good, and one that visitors could see is reported as deleted.
func (s *MemoryStore) PurgeType(ctx context.Context, tenantID uuid.UUID, docType string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, d := range s.byID {
		if d.TenantID != tenantID || d.Type != docType {
			continue
		}
		if d.Status == StatusPublished && d.DeletedAt == nil {
			s.emit(ctx, EventDeleted, d, d)
		}
		s.mpurge(id)
	}
}

// mpurge removes a document and everything that belongs to it. The caller
// holds the lock.
func (s *MemoryStore) mpurge(id uuid.UUID) {
	delete(s.byID, id)
	delete(s.drafts, id)
	delete(s.schedules, id)
	delete(s.liveNames, id)
	delete(s.reviews, id)
	delete(s.changes, id)
	s.addresses = slices.DeleteFunc(s.addresses, func(a oldAddress) bool { return a.document == id })
	s.versions = slices.DeleteFunc(s.versions, func(v Version) bool { return v.DocumentID == id })
}
