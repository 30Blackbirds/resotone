package media

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/imagevariant"

	"github.com/30blackbirds/resotone/internal/observability"
)

// Service orchestrates the media library: it writes bytes to the storage
// backend, records metadata in the store, checks the project's rules, keeps
// folders, answers where a file is used, and resolves assets to URLs.
type Service struct {
	store   Store
	folders FolderStore
	usage   UsageFinder
	backend StorageBackend
	url     *URLBuilder
	rules   RulesSource
	// maxBytes is the installation's largest file.
	maxBytes int64
	// stored is told about every file whose bytes changed (upload, replace),
	// so image versions can be made at once. Nil does nothing.
	stored func(Asset)
	// deleted is told about every stored file whose bytes were deleted, so
	// its cached variants go too. An error keeps the file queued, and the
	// whole delete is tried again. Nil does nothing.
	deleted func(key string) error
	// preview answers the small picture of an image; nil when the backend
	// cannot read bytes back.
	preview func(http.ResponseWriter, *http.Request, Asset)
	// deletions is the store's queue of files to delete; nil when the store
	// keeps none.
	deletions DeletionQueue
	log       *slog.Logger
	now       func() time.Time
}

// ServiceOption adjusts a Service.
type ServiceOption func(*Service)

// WithUsage sets how the service learns where files are used. Without one,
// every file counts as unused and a delete is never refused for use.
func WithUsage(u UsageFinder) ServiceOption { return func(s *Service) { s.usage = u } }

// WithRules sets where the project rules come from. Without one no project has
// chosen any.
func WithRules(r RulesSource) ServiceOption { return func(s *Service) { s.rules = r } }

// WithMaxBytes sets the installation's largest file. Without it,
// DefaultMaxBytes.
func WithMaxBytes(n int64) ServiceOption { return func(s *Service) { s.maxBytes = n } }

// WithStoredHook is told about each asset whose bytes were stored.
func WithStoredHook(f func(Asset)) ServiceOption { return func(s *Service) { s.stored = f } }

// WithDeletedHook is told about each stored file whose bytes were deleted.
func WithDeletedHook(f func(key string) error) ServiceOption {
	return func(s *Service) { s.deleted = f }
}

// WithPreview answers an image's small picture (AssetServer.ServePreview).
func WithPreview(f func(http.ResponseWriter, *http.Request, Asset)) ServiceOption {
	return func(s *Service) { s.preview = f }
}

// DefaultMaxBytes is the installation's largest file, unless the operator says
// otherwise: the most a project can choose, and the upload route reads.
const DefaultMaxBytes = 50 << 20

// NewService wires the asset service. The store keeps folders too when it
// implements FolderStore (both shipped stores do).
func NewService(store Store, backend StorageBackend, url *URLBuilder, opts ...ServiceOption) *Service {
	s := &Service{
		store: store, backend: backend, url: url, rules: StaticRules{}, maxBytes: DefaultMaxBytes,
		log: slog.New(slog.DiscardHandler), now: time.Now,
	}
	if fs, ok := store.(FolderStore); ok {
		s.folders = fs
	}
	if q, ok := store.(DeletionQueue); ok {
		s.deletions = q
	}
	for _, o := range opts {
		o(s)
	}
	return s
}

// UploadInput is one file to store.
type UploadInput struct {
	Filename string
	Data     []byte
	// Folder puts the file in a folder; nil is the top level.
	Folder *uuid.UUID
	// RefuseDuplicate refuses, with *DuplicateError, a file whose content the
	// project's library has already.
	RefuseDuplicate bool
}

// Upload stores the bytes and records the asset for the tenant at the top
// level. See Add.
func (s *Service) Upload(ctx context.Context, tenantID uuid.UUID, filename, _ string, data []byte) (Asset, error) {
	return s.Add(ctx, tenantID, UploadInput{Filename: filename, Data: data})
}

// Add stores a file. The stored MIME type and the storage key's extension come
// from the CONTENT (DetectType), never from the client, so a PNG-looking name
// on an HTML file, or an HTML name on PNG bytes, cannot make a CDN serve
// markup. The project's rules are checked on the sniffed type. For images it
// records the displayed width/height, read from the header
// (imagevariant.DisplaySize). The bytes are written before the record, so a
// failed write leaves no record pointing at nothing; when the record cannot be
// written, the bytes are deleted again.
func (s *Service) Add(ctx context.Context, tenantID uuid.UUID, in UploadInput) (Asset, error) {
	name, err := CleanName(in.Filename, MaxFilenameLen, "the file name")
	if err != nil {
		name = "file"
	}
	if in.Folder != nil {
		if err := s.checkFolder(ctx, tenantID, *in.Folder); err != nil {
			return Asset{}, err
		}
	}
	c, err := s.inspect(ctx, tenantID, name, in.Data)
	if err != nil {
		return Asset{}, err
	}
	if in.RefuseDuplicate {
		if same, ok, err := s.duplicateOf(ctx, tenantID, c); err != nil {
			return Asset{}, err
		} else if ok {
			return Asset{}, &DuplicateError{Asset: same}
		}
	}
	out, err := s.storeBytes(ctx, tenantID, c, in.Data, func() (Asset, error) {
		return s.store.Create(ctx, tenantID, Asset{
			Kind: c.Kind, StorageKey: c.StorageKey, Mime: c.Mime, SizeBytes: c.SizeBytes,
			Width: c.Width, Height: c.Height, Pages: c.Pages, ContentHash: c.Hash,
			Filename: name, FolderID: in.Folder, Tags: []string{},
		})
	})
	if err != nil {
		return Asset{}, err
	}
	s.notifyStored(out)
	observability.AssetUploaded(ctx, out.Kind)
	return out, nil
}

// Replace gives a file new bytes. The id, name, alt text, focus point,
// copyright, tags and folder stay, so every document that uses it shows the
// new file without being published again. The new file must be of the same
// kind (an image replaces an image) and follow the project's rules. The old
// bytes are deleted once the record points at the new ones.
func (s *Service) Replace(ctx context.Context, tenantID, id uuid.UUID, filename string, data []byte) (Asset, error) {
	cur, err := s.store.Get(ctx, tenantID, id)
	if err != nil {
		return Asset{}, err
	}
	mime, _, err := DetectType(data)
	if err != nil {
		return Asset{}, err
	}
	if KindOf(mime) != KindOf(cur.Mime) {
		return Asset{}, ErrKindMismatch
	}
	name, err := CleanName(filename, MaxFilenameLen, "the file name")
	if err != nil {
		name = cur.Filename
	}
	c, err := s.inspect(ctx, tenantID, name, data)
	if err != nil {
		return Asset{}, err
	}
	out, err := s.storeBytes(ctx, tenantID, c, data, func() (Asset, error) {
		return s.store.SetContent(ctx, tenantID, id, c)
	})
	if err != nil {
		return Asset{}, err
	}
	if cur.StorageKey != out.StorageKey {
		_ = s.deleteBytes(ctx, Deletion{Key: cur.StorageKey, TenantID: tenantID})
	}
	s.notifyStored(out)
	observability.AssetUploaded(ctx, out.Kind)
	return out, nil
}

// inspect sniffs the type, checks the rules, and reads from the bytes what the
// record says about them. The key is a new one; nothing is stored yet.
func (s *Service) inspect(ctx context.Context, tenantID uuid.UUID, filename string, data []byte) (Content, error) {
	mime, ext, err := DetectType(data)
	if err != nil {
		return Content{}, err
	}
	rules, err := s.Rules(ctx, tenantID)
	if err != nil {
		return Content{}, err
	}
	if err := rules.Check(int64(len(data)), mime); err != nil {
		return Content{}, err
	}
	c := Content{Kind: KindFile, Mime: mime, SizeBytes: int64(len(data)), Hash: contentHash(data)}
	if mime == "application/pdf" {
		c.Pages = pageCount(data)
	}
	if strings.HasPrefix(mime, "image/") {
		c.Kind = KindImage
		if w, h, ok := imagevariant.DisplaySize(data, mime); ok {
			c.Width, c.Height = &w, &h
		}
	}
	c.StorageKey = storageKey(tenantID, filename, ext)
	return c, nil
}

// storeBytes writes the bytes, then the record. A failure of either, or a
// person who left, leaves no bytes without a record.
func (s *Service) storeBytes(ctx context.Context, tenantID uuid.UUID, c Content, data []byte, record func() (Asset, error)) (Asset, error) {
	err := s.backend.Put(ctx, c.StorageKey, c.Mime, data)
	var out Asset
	if err == nil {
		out, err = record()
	}
	if err != nil {
		s.dropUnrecorded(context.WithoutCancel(ctx), tenantID, c.StorageKey)
		return Asset{}, err
	}
	return out, nil
}

// dropTimeout bounds the cleaning up after a failed upload.
const dropTimeout = 30 * time.Second

// dropUnrecorded deletes bytes whose record was not written. An answer lost on
// the way can hide that it was, so the store is asked first, and bytes it
// cannot answer for are kept.
func (s *Service) dropUnrecorded(ctx context.Context, tenantID uuid.UUID, key string) {
	ctx, cancel := context.WithTimeout(ctx, dropTimeout)
	defer cancel()
	live, err := s.store.LiveKey(ctx, key)
	if live {
		return
	}
	if err == nil {
		err = s.backend.Delete(ctx, key)
	}
	if err != nil {
		s.log.WarnContext(ctx, "media_file_left_behind", "tenant", tenantID.String(), "key", key, "err", err)
	}
}

func (s *Service) notifyStored(a Asset) {
	if s.stored != nil {
		s.stored(a)
	}
}

// Rules returns the project's rules for files.
func (s *Service) Rules(ctx context.Context, tenantID uuid.UUID) (Rules, error) {
	r, err := s.rules.Rules(ctx, tenantID)
	return r.within(s.Limit()), err
}

// Limit is the most the installation lets a project's rules allow.
func (s *Service) Limit() Rules {
	return Rules{MaxBytes: s.maxBytes, AllowedTypes: AllowedTypes()}
}

// Get returns an asset by id, tenant-scoped.
func (s *Service) Get(ctx context.Context, tenantID, id uuid.UUID) (Asset, error) {
	return s.store.Get(ctx, tenantID, id)
}

// List returns one page of the tenant's assets, live only unless the filter
// says otherwise.
func (s *Service) List(ctx context.Context, tenantID uuid.UUID, f ListFilter) (Page, error) {
	f.Query = NormalizeSearch(f.Query)
	return s.store.List(ctx, tenantID, f)
}

// Stored is how many files the project has outside the bin, and their bytes.
func (s *Service) Stored(ctx context.Context, tenantID uuid.UUID) (files int, bytes int64, err error) {
	return s.store.Stored(ctx, tenantID)
}

// Update changes a file's details. Moving it to a folder that does not exist
// is ErrFolderNotFound.
func (s *Service) Update(ctx context.Context, tenantID, id uuid.UUID, p Patch) (Asset, error) {
	cur, err := s.store.Get(ctx, tenantID, id)
	if err != nil {
		return Asset{}, err
	}
	p, err = CleanPatch(cur, p)
	if err != nil {
		return Asset{}, err
	}
	if p.FolderSet && p.Folder != nil {
		if err := s.checkFolder(ctx, tenantID, *p.Folder); err != nil {
			return Asset{}, err
		}
	}
	return s.store.Update(ctx, tenantID, id, p)
}

func (s *Service) checkFolder(ctx context.Context, tenantID, id uuid.UUID) error {
	fs, err := s.Folders(ctx, tenantID)
	if err != nil {
		return err
	}
	for _, f := range fs {
		if f.ID == id {
			return nil
		}
	}
	return ErrFolderNotFound
}

// Uses lists the documents that use a live file.
func (s *Service) Uses(ctx context.Context, tenantID, id uuid.UUID) ([]Use, error) {
	if _, err := s.store.Get(ctx, tenantID, id); err != nil {
		return nil, err
	}
	if s.usage == nil {
		return []Use{}, nil
	}
	return s.usage.Uses(ctx, tenantID, id)
}

// Delete moves an unused file to the bin. A file that a document uses is
// refused with *InUseError naming the documents: a page never loses a picture
// by surprise.
//
// The stored BYTES are deliberately untouched, which is what makes the undo
// real. Purge removes a file in the bin for good, bytes included.
func (s *Service) Delete(ctx context.Context, tenantID, id uuid.UUID) (Asset, error) {
	uses, err := s.Uses(ctx, tenantID, id)
	if err != nil {
		return Asset{}, err
	}
	if len(uses) > 0 {
		return Asset{}, &InUseError{Uses: uses}
	}
	return s.store.SoftDelete(ctx, tenantID, id)
}

// Restore brings an asset back out of the bin.
func (s *Service) Restore(ctx context.Context, tenantID, id uuid.UUID) (Asset, error) {
	return s.store.Restore(ctx, tenantID, id)
}

// Folders lists the project's folders.
func (s *Service) Folders(ctx context.Context, tenantID uuid.UUID) ([]Folder, error) {
	if s.folders == nil {
		return []Folder{}, nil
	}
	return s.folders.ListFolders(ctx, tenantID)
}

// CreateFolder makes a folder; a name already used is ErrFolderNameTaken.
func (s *Service) CreateFolder(ctx context.Context, tenantID uuid.UUID, name string) (Folder, error) {
	name, err := CleanName(name, MaxFolderNameLen, "the folder name")
	if err != nil {
		return Folder{}, err
	}
	if s.folders == nil {
		return Folder{}, ErrNoFolders
	}
	return s.folders.CreateFolder(ctx, tenantID, name)
}

// RenameFolder renames a folder. No file moves and no URL changes.
func (s *Service) RenameFolder(ctx context.Context, tenantID, id uuid.UUID, name string) (Folder, error) {
	name, err := CleanName(name, MaxFolderNameLen, "the folder name")
	if err != nil {
		return Folder{}, err
	}
	if s.folders == nil {
		return Folder{}, ErrFolderNotFound
	}
	return s.folders.RenameFolder(ctx, tenantID, id, name)
}

// DeleteFolder deletes an empty folder; see FolderStore.DeleteFolder.
func (s *Service) DeleteFolder(ctx context.Context, tenantID, id uuid.UUID) error {
	if s.folders == nil {
		return ErrFolderNotFound
	}
	return s.folders.DeleteFolder(ctx, tenantID, id)
}

// ErrNoFolders is returned when the store cannot keep folders.
var ErrNoFolders = errors.New("media: this store has no folders")

// ErrNotServable is returned by Open when the backend cannot read bytes back
// (Bunny Storage): the caller sends the person to the file's URL instead.
var ErrNotServable = errors.New("media: the backend cannot serve bytes")

// Open returns a live asset and its original bytes, for a download.
func (s *Service) Open(ctx context.Context, tenantID, id uuid.UUID) (Asset, io.ReadSeekCloser, error) {
	a, err := s.store.Get(ctx, tenantID, id)
	if err != nil {
		return Asset{}, nil, err
	}
	server, ok := s.backend.(ByteServer)
	if !ok {
		return a, nil, ErrNotServable
	}
	f, _, err := server.Open(a.StorageKey)
	if err != nil {
		return Asset{}, nil, fmt.Errorf("media: open original: %w", err)
	}
	return a, f, nil
}

// ServePreview answers the small picture of an image, in the bin or not. The
// error, before anything is written, is ErrNotFound for a file that has no
// picture and ErrNotServable as for Open.
func (s *Service) ServePreview(w http.ResponseWriter, r *http.Request, tenantID, id uuid.UUID) (Asset, error) {
	a, err := s.store.GetAny(r.Context(), tenantID, id)
	switch {
	case err != nil:
		return Asset{}, err
	case a.Kind != KindImage:
		return Asset{}, ErrNotFound
	case s.preview == nil:
		return a, ErrNotServable
	}
	s.preview(w, r, a)
	return a, nil
}

// URL builds the CDN URL for an asset with an optional transform.
func (s *Service) URL(a Asset, t Transform) string { return s.url.AssetURL(a, t) }

// PreviewURL is a small picture for a library tile; see URLBuilder.PreviewURL.
func (s *Service) PreviewURL(a Asset) string { return s.url.PreviewURL(a) }

// SrcSet returns the responsive-image hint for an asset; see URLBuilder.SrcSet.
func (s *Service) SrcSet(a Asset) (SrcSet, bool) { return s.url.SrcSet(a) }

// storageKey produces a unique, tenant-prefixed object key whose extension is
// the one for the DETECTED type. CDNs commonly pick Content-Type from the key's
// extension, so the client's extension must not survive: "x.html" holding PNG
// bytes is stored as "…-x_html.png".
func storageKey(tenantID uuid.UUID, filename, ext string) string {
	base := sanitizeFilename(filename)
	if i := strings.LastIndexByte(base, '.'); i > 0 {
		base = base[:i] + "_" + base[i+1:]
	}
	base = strings.ReplaceAll(base, ".", "_")
	if len(base)+len(ext) > 120 {
		base = base[:120-len(ext)]
	}
	return tenantID.String() + "/" + uuid.NewString() + "-" + base + ext
}

// CopyKey is the key of a copy of the file at key, in another project. id tells
// it apart where uuid.New does in storageKey.
func CopyKey(key string, to, id uuid.UUID) string {
	_, name, _ := strings.Cut(key, "/")
	if KeyID(key) != uuid.Nil {
		name = name[36:]
	} else {
		name = "-" + strings.ReplaceAll(name, "/", "_")
	}
	return to.String() + "/" + id.String() + name
}

// KeyProject is the project whose file is at key, or uuid.Nil.
func KeyProject(key string) uuid.UUID {
	project, _, _ := strings.Cut(key, "/")
	id, _ := uuid.Parse(project)
	return id
}

// KeyID is the id in a key of storageKey's, or uuid.Nil.
func KeyID(key string) uuid.UUID {
	_, name, _ := strings.Cut(key, "/")
	if len(name) < 36 {
		return uuid.Nil
	}
	id, _ := uuid.Parse(name[:36])
	return id
}

// keyTenant is the project a storage key belongs to. A key that Postgres
// cannot hold as text belongs to none.
func keyTenant(key string) (uuid.UUID, bool) {
	if !utf8.ValidString(key) || strings.ContainsRune(key, 0) {
		return uuid.Nil, false
	}
	prefix, _, _ := strings.Cut(key, "/")
	id, err := uuid.Parse(prefix)
	return id, err == nil
}

// sanitizeFilename keeps a safe subset of characters for an object key segment.
func sanitizeFilename(f string) string {
	f = strings.ToLower(strings.TrimSpace(f))
	var b strings.Builder
	for _, r := range f {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '.', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	out := b.String()
	if out == "" {
		out = "file"
	}
	if len(out) > 120 {
		out = out[:120]
	}
	return out
}
