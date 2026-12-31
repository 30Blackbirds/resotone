// Package media is the Resotone asset pipeline (Fase 3): tenant-scoped media
// assets stored in object storage (Bunny) + referenced from content by id, plus
// a pluggable video-provider (Vimeo) for video-embed blocks.
//
// Like content, every asset is tenant-scoped (Beslutning K): the tenantID is
// passed explicitly by the caller (from the verified actor) and the Postgres
// store enforces isolation via RLS.
package media

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

// Kinds of stored asset.
const (
	KindImage = "image"
	KindFile  = "file"
)

// ErrNotFound is returned when no asset matches the lookup.
var ErrNotFound = errors.New("media: asset not found")

// ErrDeleted and ErrNotDeleted separate "in the bin" from "never existed" and
// from "already live". They are distinct from ErrNotFound on purpose: an editor
// who cannot find their file needs to know which of those three happened, and a
// 404 for a deleted asset would send them looking for an upload that is one
// click from coming back.
var (
	ErrDeleted    = errors.New("media: asset is deleted")
	ErrNotDeleted = errors.New("media: asset is not deleted")
)

// ErrInvalid is wrapped by every refusal of a malformed request: an empty or
// too long name, a focus point outside 0..1, too many tags.
var ErrInvalid = errors.New("media: invalid")

// ErrKindMismatch refuses a replacement of another kind than the file: an
// image is replaced by an image, so every page keeps showing a picture.
var ErrKindMismatch = errors.New("media: replacement is another kind of file")

// Asset is a stored media file's metadata. The bytes live in object storage
// under StorageKey; content references the asset by ID.
//
// Filename is the display name: renaming it never changes StorageKey, so no
// URL moves. Alt, Copyright, Focus and Tags are details of the FILE, so every
// document that uses it delivers them without being published again.
type Asset struct {
	ID         uuid.UUID `json:"id"`
	TenantID   uuid.UUID `json:"tenantId"`
	Kind       string    `json:"kind"`
	StorageKey string    `json:"storageKey"`
	Filename   string    `json:"filename"`
	Mime       string    `json:"mime"`
	SizeBytes  int64     `json:"sizeBytes"`
	Width      *int      `json:"width,omitempty"`
	Height     *int      `json:"height,omitempty"`
	// Pages is how many pages a PDF has, nil when that is not known.
	Pages *int `json:"pages,omitempty"`
	// FolderID is nil at the top level.
	FolderID *uuid.UUID `json:"folderId"`
	// Alt is the alt text in the installation's main language, AltTexts the
	// other languages by language tag. See AltFor.
	Alt      string            `json:"alt"`
	AltTexts map[string]string `json:"altTexts"`
	// Decorative marks an image that needs no alt text. The texts are kept,
	// and count again when the mark is taken off.
	Decorative bool   `json:"decorative"`
	Copyright  string `json:"copyright"`
	// Focus is where crops keep focus, nil when unset. Images only.
	Focus     *Focus    `json:"focus"`
	Tags      []string  `json:"tags"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
	// DeletedAt is the bin. Omitted when nil so a live asset's JSON is unchanged
	// for every existing consumer.
	DeletedAt *time.Time `json:"deletedAt,omitempty"`
	// VariantsFailed says the image's smaller versions could not be made; the
	// original is served as ever.
	VariantsFailed bool `json:"variantsFailed"`
	// ContentHash is the SHA-256 of the bytes, "" when not known yet.
	ContentHash string `json:"-"`
}

// AltFor is the alt text a site gets in a language: the one in that language,
// or the main language's; none for a decorative image.
func (a Asset) AltFor(locale string) string {
	if a.Decorative {
		return ""
	}
	if t := a.AltTexts[locale]; t != "" {
		return t
	}
	return a.Alt
}

// Described reports whether the image satisfies a rule that asks for alt text:
// it has one that every language falls back on, or it needs none.
func (a Asset) Described() bool { return a.Decorative || a.Alt != "" }

// Focus is a point in an image, each coordinate relative: 0 is the left or top
// edge, 1 the right or bottom one.
type Focus struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// Valid reports whether both coordinates are within 0..1.
func (f Focus) Valid() bool { return f.X >= 0 && f.X <= 1 && f.Y >= 0 && f.Y <= 1 }

// IsDeleted reports whether the asset is in the bin.
func (a Asset) IsDeleted() bool { return a.DeletedAt != nil }

// DeletedFilter selects which side of the bin List returns. Mirrors
// content.DeletedFilter, including that the zero value excludes the bin: a
// caller that forgets to set it gets live assets, never deleted ones.
type DeletedFilter int

const (
	// DeletedExclude lists only live assets (default).
	DeletedExclude DeletedFilter = iota
	// DeletedOnly lists only the bin.
	DeletedOnly
	// DeletedInclude lists both.
	DeletedInclude
)

// ListFilter narrows a listing. Every set field narrows further, so search,
// kind, folder and "unused" combine.
type ListFilter struct {
	Deleted DeletedFilter
	// IDs, when set, keeps only these files.
	IDs []uuid.UUID
	// Folder narrows to one folder; nil lists every folder (All media).
	Folder *uuid.UUID
	// Query matches the file name, alt text and tags, ignoring case and
	// accents (see NormalizeSearch).
	Query string
	// Kinds are the kinds to list; empty lists every kind.
	Kinds []KindFilter
	// Unused lists only files no document uses (see UsageFinder).
	Unused bool
	// Limit caps the page; 0 means no cap. After continues after a cursor.
	Limit int
	After *Cursor
}

// Cursor is a position in the listing order (newest first, ties by id).
type Cursor struct {
	CreatedAt time.Time
	ID        uuid.UUID
}

// Page is one page of a listing: the files, the total that match the filter
// (for the header count) and the cursor of the next page, nil on the last.
type Page struct {
	Assets []Asset
	Total  int
	Next   *Cursor
}

// Patch changes a file's details. A nil field is left as it is. FolderSet
// distinguishes "move to the top level" (FolderSet with a nil Folder) from
// "do not move"; FocusSet does the same for clearing the focus point.
type Patch struct {
	Filename *string
	Alt      *string
	// AltTexts changes the languages it names; "" takes a language's text away.
	AltTexts   map[string]string
	Decorative *bool
	Copyright  *string
	Tags       *[]string
	FolderSet  bool
	Folder     *uuid.UUID
	FocusSet   bool
	Focus      *Focus
}

// Content is a file's stored bytes as the store records them: what Upload
// and Replace learn from the bytes themselves.
type Content struct {
	Kind       string
	StorageKey string
	Mime       string
	SizeBytes  int64
	Width      *int
	Height     *int
	Pages      *int
	Hash       string
}

// Facts are what the server learns about a file after it was stored. A nil
// fact is left as it is.
type Facts struct {
	Hash           *string
	VariantsFailed *bool
}

// Store is the tenant-scoped persistence contract for asset metadata.
type Store interface {
	LiveKeys
	Create(ctx context.Context, tenantID uuid.UUID, a Asset) (Asset, error)
	Get(ctx context.Context, tenantID, id uuid.UUID) (Asset, error)
	// GetAny is Get for a file that may be in the bin.
	GetAny(ctx context.Context, tenantID, id uuid.UUID) (Asset, error)
	// List returns one page. Without a Limit it is every match.
	List(ctx context.Context, tenantID uuid.UUID, f ListFilter) (Page, error)
	// Stored is how many files there are outside the bin, and their bytes.
	Stored(ctx context.Context, tenantID uuid.UUID) (files int, bytes int64, err error)
	// Update applies a patch to a live asset.
	Update(ctx context.Context, tenantID, id uuid.UUID, p Patch) (Asset, error)
	// SetContent points a live asset at new bytes, keeping its id and details.
	// The old bytes are queued for deletion in the same step (DeletionQueue).
	SetContent(ctx context.Context, tenantID, id uuid.UUID, c Content) (Asset, error)
	// SameContent lists live files that have this hash, or this size and no
	// hash yet, those with the hash first.
	SameContent(ctx context.Context, tenantID uuid.UUID, hash string, size int64, limit int) ([]Asset, error)
	// SetFacts records facts about a's bytes. It is no edit: the file's change
	// time stays. ErrNotFound when the file is gone or has other bytes by now.
	SetFacts(ctx context.Context, a Asset, f Facts) error
	// SoftDelete moves an asset to the bin and returns it. The stored bytes are
	// NOT touched — see migrations/0009.
	SoftDelete(ctx context.Context, tenantID, id uuid.UUID) (Asset, error)
	// Restore brings it back. Unlike documents there is nothing to collide with,
	// because assets have no unique field. A file whose folder was deleted
	// meanwhile comes back at the top level.
	Restore(ctx context.Context, tenantID, id uuid.UUID) (Asset, error)
	// Purge removes an asset in the bin for good and queues its bytes for
	// deletion, in one step, and returns it. A live asset is ErrNotDeleted.
	Purge(ctx context.Context, tenantID, id uuid.UUID) (Asset, error)
}
