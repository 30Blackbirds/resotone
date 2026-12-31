package media

import (
	"context"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/activity"
)

// MemoryStore is an in-memory asset and folder store for dev/test. It filters
// every operation on tenantID (simulating RLS).
type MemoryStore struct {
	mu      sync.RWMutex
	byID    map[uuid.UUID]Asset
	folders map[uuid.UUID]Folder
	usage   UsageFinder
	// knownTag is the project's tag check (SetTagCheck); nil checks nothing.
	knownTag func(tenant uuid.UUID, name string) bool
	now      func() time.Time
	newUUID  func() uuid.UUID
	// deletions are the files waiting to be deleted, by key.
	deletions map[string]queuedDeletion
	log       *activity.MemoryStore // nil = changes write no entry
}

// queuedDeletion is one row of the memory store's deletion queue.
type queuedDeletion struct {
	Deletion
	next time.Time
}

// NewMemoryStore constructs an empty in-memory asset store.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		byID: map[uuid.UUID]Asset{}, folders: map[uuid.UUID]Folder{}, now: time.Now, newUUID: uuid.New,
		deletions: map[string]queuedDeletion{},
	}
}

// SetUsage tells the store where files are used, for ListFilter.Unused.
// Without it every file is unused.
func (s *MemoryStore) SetUsage(u UsageFinder) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.usage = u
}

var (
	_ Store         = (*MemoryStore)(nil)
	_ FolderStore   = (*MemoryStore)(nil)
	_ DeletionQueue = (*MemoryStore)(nil)
)

func (s *MemoryStore) Create(ctx context.Context, tenantID uuid.UUID, a Asset) (Asset, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if a.FolderID != nil && !s.hasFolder(tenantID, *a.FolderID) {
		return Asset{}, ErrFolderNotFound
	}
	a.ID = s.newUUID()
	a.TenantID = tenantID
	a.CreatedAt = s.now().UTC()
	a.UpdatedAt = a.CreatedAt
	if a.Tags == nil {
		a.Tags = []string{}
	}
	s.byID[a.ID] = a
	s.log.Record(ctx, activity.MediaUploaded.In(tenantID, a.ID, typeOf(a)))
	return clone(a), nil
}

// GetAny implements Store.
func (s *MemoryStore) GetAny(_ context.Context, tenantID, id uuid.UUID) (Asset, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	a, ok := s.byID[id]
	if !ok || a.TenantID != tenantID {
		return Asset{}, ErrNotFound
	}
	return clone(a), nil
}

// LiveKey implements LiveKeys.
func (s *MemoryStore) LiveKey(_ context.Context, key string) (bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, a := range s.byID {
		if a.StorageKey == key && a.DeletedAt == nil {
			return true, nil
		}
	}
	return false, nil
}

// live returns the tenant's live asset, or why there is none.
func (s *MemoryStore) live(tenantID, id uuid.UUID) (Asset, error) {
	a, ok := s.byID[id]
	if !ok || a.TenantID != tenantID {
		return Asset{}, ErrNotFound
	}
	// A deleted asset is gone from the read path, but the caller is told WHICH
	// kind of gone, so an editor is not sent hunting for something restorable.
	if a.IsDeleted() {
		return Asset{}, ErrDeleted
	}
	return a, nil
}

func (s *MemoryStore) Get(_ context.Context, tenantID, id uuid.UUID) (Asset, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	a, err := s.live(tenantID, id)
	if err != nil {
		return Asset{}, err
	}
	return clone(a), nil
}

// Stored implements Store.
func (s *MemoryStore) Stored(_ context.Context, tenantID uuid.UUID) (files int, bytes int64, err error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, a := range s.byID {
		if a.TenantID == tenantID && !a.IsDeleted() {
			files++
			bytes += a.SizeBytes
		}
	}
	return files, bytes, nil
}

func (s *MemoryStore) List(ctx context.Context, tenantID uuid.UUID, f ListFilter) (Page, error) {
	s.mu.RLock()
	all := make([]Asset, 0)
	for _, a := range s.byID {
		if a.TenantID == tenantID && matches(a, f) {
			all = append(all, clone(a))
		}
	}
	usage := s.usage
	s.mu.RUnlock()

	if f.Unused && usage != nil {
		ids := make([]uuid.UUID, len(all))
		for i, a := range all {
			ids[i] = a.ID
		}
		used, err := usage.UsedIDs(ctx, tenantID, ids)
		if err != nil {
			return Page{}, err
		}
		all = slices.DeleteFunc(all, func(a Asset) bool { return used[a.ID] })
	}
	sort.Slice(all, func(i, j int) bool { return before(all[i], all[j]) })
	page := Page{Total: len(all), Assets: all}
	if f.After != nil {
		at := sort.Search(len(all), func(i int) bool {
			return before(Asset{CreatedAt: f.After.CreatedAt, ID: f.After.ID}, all[i])
		})
		page.Assets = all[at:]
	}
	if f.Limit > 0 && len(page.Assets) > f.Limit {
		last := page.Assets[f.Limit-1]
		page.Next = &Cursor{CreatedAt: last.CreatedAt, ID: last.ID}
		page.Assets = page.Assets[:f.Limit]
	}
	return page, nil
}

// before is the listing order: newest first, ties by id ascending.
func before(a, b Asset) bool {
	if a.CreatedAt.Equal(b.CreatedAt) {
		return a.ID.String() < b.ID.String()
	}
	return a.CreatedAt.After(b.CreatedAt)
}

// matches applies every filter but Unused, which needs the documents.
func matches(a Asset, f ListFilter) bool {
	switch f.Deleted {
	case DeletedExclude:
		if a.IsDeleted() {
			return false
		}
	case DeletedOnly:
		if !a.IsDeleted() {
			return false
		}
	case DeletedInclude:
	}
	if len(f.IDs) > 0 && !slices.Contains(f.IDs, a.ID) {
		return false
	}
	if f.Folder != nil && (a.FolderID == nil || *a.FolderID != *f.Folder) {
		return false
	}
	return (len(f.Kinds) == 0 || slices.Contains(f.Kinds, KindOf(a.Mime))) && MatchesQuery(SearchText(a), f.Query)
}

func (s *MemoryStore) Update(ctx context.Context, tenantID, id uuid.UUID, p Patch) (Asset, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, err := s.live(tenantID, id)
	if err != nil {
		return Asset{}, err
	}
	if p.FolderSet && p.Folder != nil && !s.hasFolder(tenantID, *p.Folder) {
		return Asset{}, ErrFolderNotFound
	}
	next := p.apply(a)
	if err := s.checkTags(tenantID, a.Tags, next.Tags); err != nil {
		return Asset{}, err
	}
	next.UpdatedAt = s.now().UTC()
	s.byID[id] = next
	s.log.Record(ctx, updated(a, next)...)
	return clone(next), nil
}

func (s *MemoryStore) SetContent(ctx context.Context, tenantID, id uuid.UUID, c Content) (Asset, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, err := s.live(tenantID, id)
	if err != nil {
		return Asset{}, err
	}
	old := a.StorageKey
	a.Kind, a.StorageKey, a.Mime, a.SizeBytes, a.Width, a.Height = c.Kind, c.StorageKey, c.Mime, c.SizeBytes, c.Width, c.Height
	a.Pages, a.ContentHash, a.VariantsFailed = c.Pages, c.Hash, false
	a.UpdatedAt = s.now().UTC()
	s.byID[id] = a
	if old != a.StorageKey {
		s.queueLocked(tenantID, old)
		s.log.Record(ctx, activity.MediaReplaced.In(tenantID, id, typeOf(a)))
	}
	return clone(a), nil
}

// SameContent implements Store.
func (s *MemoryStore) SameContent(_ context.Context, tenantID uuid.UUID, hash string, size int64, limit int) ([]Asset, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := []Asset{}
	for _, a := range s.byID {
		if a.TenantID == tenantID && !a.IsDeleted() && a.SizeBytes == size && (a.ContentHash == hash || a.ContentHash == "") {
			out = append(out, clone(a))
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ContentHash != out[j].ContentHash {
			return out[i].ContentHash == hash
		}
		return before(out[i], out[j])
	})
	return out[:min(len(out), limit)], nil
}

// SetFacts implements Store.
func (s *MemoryStore) SetFacts(_ context.Context, a Asset, f Facts) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, ok := s.byID[a.ID]
	if !ok || cur.TenantID != a.TenantID || cur.StorageKey != a.StorageKey {
		return ErrNotFound
	}
	if f.Hash != nil {
		cur.ContentHash = *f.Hash
	}
	if f.VariantsFailed != nil {
		cur.VariantsFailed = *f.VariantsFailed
	}
	s.byID[a.ID] = cur
	return nil
}

// SoftDelete moves the asset to the bin. Idempotence is NOT offered: deleting an
// already-deleted asset reports ErrDeleted rather than succeeding quietly, so a
// double click cannot overwrite the original deletion timestamp.
func (s *MemoryStore) SoftDelete(ctx context.Context, tenantID, id uuid.UUID) (Asset, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, err := s.live(tenantID, id)
	if err != nil {
		return Asset{}, err
	}
	t := s.now().UTC()
	a.DeletedAt = &t
	s.byID[id] = a
	s.log.Record(ctx, fileEntry(activity.MediaDeleted, tenantID, id))
	return clone(a), nil
}

// Restore brings the asset back out of the bin.
func (s *MemoryStore) Restore(ctx context.Context, tenantID, id uuid.UUID) (Asset, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.byID[id]
	if !ok || a.TenantID != tenantID {
		return Asset{}, ErrNotFound
	}
	if !a.IsDeleted() {
		return Asset{}, ErrNotDeleted
	}
	a.DeletedAt = nil
	s.byID[id] = a
	s.log.Record(ctx, fileEntry(activity.MediaRestored, tenantID, id))
	return clone(a), nil
}

// Purge removes an asset in the bin and queues its bytes for deletion.
func (s *MemoryStore) Purge(ctx context.Context, tenantID, id uuid.UUID) (Asset, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.byID[id]
	if !ok || a.TenantID != tenantID {
		return Asset{}, ErrNotFound
	}
	if !a.IsDeleted() {
		return Asset{}, ErrNotDeleted
	}
	delete(s.byID, id)
	s.queueLocked(tenantID, a.StorageKey)
	s.log.Record(ctx, fileEntry(activity.MediaPurged, tenantID, id))
	return clone(a), nil
}

func (s *MemoryStore) queueLocked(tenantID uuid.UUID, key string) {
	if _, ok := s.deletions[key]; !ok {
		s.deletions[key] = queuedDeletion{Deletion: Deletion{Key: key, TenantID: tenantID}, next: s.now()}
	}
}

// DueDeletions implements DeletionQueue.
func (s *MemoryStore) DueDeletions(_ context.Context, limit int) ([]Deletion, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	now := s.now()
	out := []Deletion{}
	for _, q := range s.deletions {
		if !q.next.After(now) {
			out = append(out, q.Deletion)
		}
	}
	slices.SortFunc(out, func(a, b Deletion) int { return strings.Compare(a.Key, b.Key) })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// DeletionDone implements DeletionQueue.
func (s *MemoryStore) DeletionDone(_ context.Context, d Deletion) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.deletions, d.Key)
	return nil
}

// DeletionFailed implements DeletionQueue.
func (s *MemoryStore) DeletionFailed(_ context.Context, d Deletion, next time.Time, _ string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.deletions[d.Key]; ok {
		s.deletions[d.Key] = queuedDeletion{Deletion: d, next: next}
	}
	return nil
}

func (s *MemoryStore) hasFolder(tenantID, id uuid.UUID) bool {
	f, ok := s.folders[id]
	return ok && f.TenantID == tenantID
}

func (s *MemoryStore) ListFolders(_ context.Context, tenantID uuid.UUID) ([]Folder, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Folder, 0)
	for _, f := range s.folders {
		if f.TenantID == tenantID {
			f.Count = s.countIn(f.ID)
			out = append(out, f)
		}
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out, nil
}

func (s *MemoryStore) countIn(folder uuid.UUID) int {
	n := 0
	for _, a := range s.byID {
		if !a.IsDeleted() && a.FolderID != nil && *a.FolderID == folder {
			n++
		}
	}
	return n
}

func (s *MemoryStore) nameTaken(tenantID, except uuid.UUID, name string) bool {
	for _, f := range s.folders {
		if f.TenantID == tenantID && f.ID != except && strings.EqualFold(f.Name, name) {
			return true
		}
	}
	return false
}

func (s *MemoryStore) CreateFolder(ctx context.Context, tenantID uuid.UUID, name string) (Folder, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.nameTaken(tenantID, uuid.Nil, name) {
		return Folder{}, ErrFolderNameTaken
	}
	now := s.now().UTC()
	f := Folder{ID: s.newUUID(), TenantID: tenantID, Name: name, CreatedAt: now, UpdatedAt: now}
	s.folders[f.ID] = f
	s.log.Record(ctx, folderEntry(activity.MediaFolderCreated, f))
	return f, nil
}

func (s *MemoryStore) RenameFolder(ctx context.Context, tenantID, id uuid.UUID, name string) (Folder, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.hasFolder(tenantID, id) {
		return Folder{}, ErrFolderNotFound
	}
	if s.nameTaken(tenantID, id, name) {
		return Folder{}, ErrFolderNameTaken
	}
	f := s.folders[id]
	was := f.Name
	f.Name, f.UpdatedAt = name, s.now().UTC()
	s.folders[id] = f
	f.Count = s.countIn(id)
	if f.Name != was {
		s.log.Record(ctx, folderEntry(activity.MediaFolderRenamed, f))
	}
	return f, nil
}

func (s *MemoryStore) DeleteFolder(ctx context.Context, tenantID, id uuid.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.hasFolder(tenantID, id) {
		return ErrFolderNotFound
	}
	if n := s.countIn(id); n > 0 {
		return &FolderNotEmptyError{Count: n}
	}
	for aid, a := range s.byID {
		if a.FolderID != nil && *a.FolderID == id {
			a.FolderID = nil
			s.byID[aid] = a
		}
	}
	s.log.Record(ctx, folderEntry(activity.MediaFolderDeleted, s.folders[id]))
	delete(s.folders, id)
	return nil
}

func clone(a Asset) Asset {
	c := a
	c.Tags = slices.Clone(a.Tags)
	if c.Tags == nil {
		c.Tags = []string{}
	}
	c.AltTexts = mergeTexts(a.AltTexts, nil)
	c.DeletedAt = clonePtr(a.DeletedAt)
	c.Pages = clonePtr(a.Pages)
	c.Width = clonePtr(a.Width)
	c.Height = clonePtr(a.Height)
	c.FolderID = clonePtr(a.FolderID)
	c.Focus = clonePtr(a.Focus)
	return c
}

func clonePtr[T any](p *T) *T {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}
