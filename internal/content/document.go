// Package content is the Resotone CMS domain: tenant-scoped content documents,
// their storage contract, and the two Store implementations (Postgres+RLS for
// real deploys, in-memory for dev/test). It has no HTTP knowledge.
//
// Every operation is scoped to a tenant (tenant_id ≡ org_id, Beslutning K): the
// tenantID is passed explicitly by the caller (derived from the verified JWT
// actor, never from request body/header) so cross-tenant access is impossible.
// The Postgres store additionally enforces this in the database via RLS.
package content

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"golang.org/x/text/unicode/norm"

	"github.com/30blackbirds/resotone/internal/query"
)

// DefaultDataset is the content space used until dataset-switching lands (Fase 1+).
const DefaultDataset = "production"

// Status values for a document's publication lifecycle.
const (
	StatusDraft     = "draft"
	StatusPublished = "published"
)

// Sentinel errors; httpapi maps these to status codes (404/409/400).
var (
	ErrNotFound     = errors.New("content: document not found")
	ErrSlugConflict = errors.New("content: slug already exists for (tenant, dataset, type)")
	ErrInvalid      = errors.New("content: invalid input")
	// ErrInvalidSlug wraps ErrInvalid (still a 400) with the reason.
	ErrInvalidSlug = fmt.Errorf("%w: slug must be lowercase letters, digits, underscores and single hyphens, in parts joined by single slashes (1-200 chars)", ErrInvalid)
	// ErrDeleted is returned when an operation is attempted on a document that
	// is in the bin. It is NOT ErrNotFound: the editor must be able to tell
	// "this is gone" from "this is deleted, restore it first", or they will
	// recreate content that is one click from coming back.
	ErrDeleted = errors.New("content: document is deleted; restore it first")
	// ErrNotDeleted is the restore of a document that was never deleted — a
	// no-op dressed as an action, which hides a mistaken id.
	ErrNotDeleted = errors.New("content: document is not deleted")
	// ErrVersionConflict is an update that named the version it was based on
	// (UpdateInput.IfVersion) when the document has moved past it. The caller
	// reads the document again and decides; nothing was written.
	ErrVersionConflict = errors.New("content: document changed since the given version")
	// ErrPublished is a write limited to drafts (UpdateInput.DraftOnly,
	// SoftDeleteDraft) of a document that is live: nothing was written.
	ErrPublished = errors.New("content: document is published")
	// ErrUnknownTag is a document given a tag its project does not have. The
	// Postgres store gets it from a trigger, so no code path can store one.
	ErrUnknownTag = errors.New("content: unknown tag")
	// ErrInvalidTag wraps ErrInvalid: a tag name of the wrong shape.
	ErrInvalidTag = fmt.Errorf("%w: a tag is lowercase a-z, 0-9, '-' and '_' (1-63 chars, not starting with '-' or '_')", ErrInvalid)
)

// tagPattern is the shape of a tag's technical name; migrations/0040 checks
// the same pattern on the tags table.
var tagPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)

// ValidTagName reports whether s is a storable tag name.
func ValidTagName(s string) bool { return tagPattern.MatchString(s) }

// NormalizeTags checks every name and returns them sorted, without
// duplicates and never nil, so two equal sets are stored the same way.
func NormalizeTags(names []string) ([]string, error) {
	out := make([]string, 0, len(names))
	for _, n := range names {
		if !ValidTagName(n) {
			return nil, ErrInvalidTag
		}
		out = append(out, n)
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}

// HasTags reports whether d carries every one of names.
func (d Document) HasTags(names []string) bool {
	for _, n := range names {
		if !slices.Contains(d.Tags, n) {
			return false
		}
	}
	return true
}

// maxSlug is the most characters a slug has, its folders included.
const maxSlug = 200

// slugPattern is the only slug shape stored: one or more parts, joined by
// single slashes, of letters, digits and underscores with single hyphens
// between. Frontends build links as "/" + slug, so a slug never starts with "/"
// or "\\": that made "//host", a link to another site. A letter may be any
// script's; what a project itself allows is asked where a slug is chosen
// (PlainSlug, US-R310).
var (
	slugPattern  = regexp.MustCompile(`^` + slugPart(`[\p{L}\p{Nd}_][\p{L}\p{M}\p{Nd}_]*`) + `$`)
	plainPattern = regexp.MustCompile(`^` + slugPart(`[a-z0-9_]+`) + `$`)
)

func slugPart(word string) string {
	part := word + `(-` + word + `)*`
	return part + `(/` + part + `)*`
}

// ValidSlug reports whether s is a storable slug: lower case, and composed
// (NFC), so that what looks like one address is one.
func ValidSlug(s string) bool {
	return utf8.RuneCountInString(s) <= maxSlug && slugPattern.MatchString(s) && strings.ToLower(s) == s && norm.NFC.IsNormalString(s)
}

// PlainSlug reports whether s holds only a-z, 0-9, hyphens and underscores.
func PlainSlug(s string) bool { return plainPattern.MatchString(s) }

// maxSlugTries bounds the numbers tried to make a slug unique.
const maxSlugTries = 50

// SlugCandidates are the slugs to try for a document that would like base:
// base itself, then base-2, base-3 ... (US-R111). A base in a folder stays in
// it: only its last part is cut to make room.
func SlugCandidates(base string) []string {
	folder, last := SplitSlug(base)
	room := maxSlug - utf8.RuneCountInString(joinSlug(folder, ""))
	out := []string{joinSlug(folder, TrimSlug(last, room))}
	for i := 2; i <= maxSlugTries; i++ {
		out = append(out, joinSlug(folder, fmt.Sprintf("%s-%d", TrimSlug(last, room-5), i)))
	}
	return out
}

// TrimSlug is s cut to at most n characters, without a dash at the end.
func TrimSlug(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return strings.TrimRight(string([]rune(s)[:n]), "-")
}

// Document is a single piece of content, scoped to a tenant + dataset. Its
// `Type` (course, lesson, page, post, ...) and JSON `Body` are validated against
// the schema-registry in the application layer (Fase 1); at this layer a
// document is a typed, tenant-owned JSONB record.
type Document struct {
	ID       uuid.UUID `json:"id"`
	TenantID uuid.UUID `json:"tenantId"`
	Dataset  string    `json:"dataset"`
	Type     string    `json:"type"`
	// Slug is the whole address, folders included: "releases/midnat-havn".
	Slug string `json:"slug"`
	// FolderID is the folder the document is in, nil at the top level.
	FolderID    *uuid.UUID      `json:"folderId,omitempty"`
	Title       string          `json:"title"`
	Body        json.RawMessage `json:"body"`
	Status      string          `json:"status"`
	Version     int             `json:"version"`
	PublishedAt *time.Time      `json:"publishedAt,omitempty"`
	CreatedAt   time.Time       `json:"createdAt"`
	UpdatedAt   time.Time       `json:"updatedAt"`
	// Tags are the technical names of the project's tags on this document,
	// sorted and unique. A tag change applies at once, like a slug: tags are
	// how the document is found, not part of what is published.
	Tags []string `json:"tags"`
	// DeletedAt is nil for a live document. It is omitted from JSON when nil,
	// so a client that does not know about the bin cannot mistake a live
	// document for a deleted one — and a client that does know gets the fact
	// rather than having to infer it from an absence.
	DeletedAt *time.Time `json:"deletedAt,omitempty"`
	// HasDraft says that a saved draft is on top of what is live. Only the reads
	// that give the draft set it (GetBySlug, GetDraft).
	HasDraft bool `json:"-"`
}

// EditorStatus is Status, or StatusChanged for a live document read with a
// draft on top.
func (d Document) EditorStatus() string { return editorStatus(d.Status, d.HasDraft) }

// IsDeleted reports whether the document is in the bin.
func (d Document) IsDeleted() bool { return d.DeletedAt != nil }

// ListFilter narrows a List query within a tenant. Empty fields are ignored.
type ListFilter struct {
	Type string
	// NotTypes leaves out the documents of these types.
	NotTypes []string
	Status   string
	// Slug keeps only the documents whose slug is exactly this.
	Slug string
	// IDs, when set, keeps only the documents with one of these ids.
	IDs []uuid.UUID
	// NoBody leaves the bodies out ({}), for a caller that needs only what the
	// documents are and where they are.
	NoBody bool
	// Deleted selects which side of the bin to list. The zero value excludes
	// deleted documents, so every existing caller keeps its meaning and no
	// deleted document can appear in a listing by accident.
	Deleted DeletedFilter
	// Order chooses the sort. Ties break on id, ascending.
	Order ListOrder
	// After, when set, starts the list after this position in Order.
	After *ListCursor
	// Limit caps the documents returned; 0 returns all of them.
	Limit int

	// Tags keeps only the documents that carry every one of these tags.
	Tags []string

	// Where, when set, keeps only the documents that pass this filter. Locale
	// is the language it reads i18n fields in.
	Where  *query.Filter
	Locale query.Locale
	// Sort, when set, replaces Order; ties break on id. After does not apply to
	// it (a cursor is a position in Order); Offset does.
	Sort *query.Sort
	// Offset skips this many documents of the sorted, filtered list.
	Offset int
}

// ListOrder is the order of a List. The zero value is the editor's.
type ListOrder int

const (
	// OrderCreated lists the newest-created document first.
	OrderCreated ListOrder = iota
	// OrderPublished lists the most recently published document first, and a
	// document without a publish date last.
	OrderPublished
)

// ListCursor is the position a page starts after: the sort key and id of the
// last document of the previous page. At is the zero time for a document that
// sorts by a publish date it does not have.
type ListCursor struct {
	At time.Time
	ID uuid.UUID
}

// SortKey is the time d sorts by in order o: the cursor position after d.
func (d Document) SortKey(o ListOrder) time.Time {
	if o == OrderPublished {
		if d.PublishedAt == nil {
			return time.Time{}
		}
		return *d.PublishedAt
	}
	return d.CreatedAt
}

// before reports whether a sorts before b in order o.
func before(a, b Document, o ListOrder) bool {
	ka, kb := a.SortKey(o), b.SortKey(o)
	if !ka.Equal(kb) {
		return ka.After(kb) // the zero time is the earliest, so it sorts last
	}
	return a.ID.String() < b.ID.String()
}

// startsAfter reports whether d comes after cursor c in order o.
func startsAfter(d Document, c ListCursor, o ListOrder) bool {
	return before(Document{ID: c.ID, CreatedAt: c.At, PublishedAt: cursorPublished(c, o)}, d, o)
}

func cursorPublished(c ListCursor, o ListOrder) *time.Time {
	if o != OrderPublished || c.At.IsZero() {
		return nil
	}
	return &c.At
}

// DeletedFilter is a three-state selector; the zero value is the safe one.
type DeletedFilter int

const (
	// DeletedExclude lists only live documents (default).
	DeletedExclude DeletedFilter = iota
	// DeletedOnly lists only the bin.
	DeletedOnly
	// DeletedInclude lists both, and is used by nothing on the delivery path.
	DeletedInclude
)

// CreateInput is the payload to create a new (draft) document.
type CreateInput struct {
	Type string
	// Slug is the whole address, whose folder has to exist, or only its last
	// part when FolderID says which folder.
	Slug     string
	FolderID *uuid.UUID
	Title    string
	Body     json.RawMessage
	// Tags are the tags the document starts with, for a copy of one that has
	// them. They are the caller's, never input.
	Tags []string `json:"-"`
	// SavedDraft makes the document by the first save of its draft, as a
	// global's is (US-R155): that is a saved draft, and is reported as one. It
	// is the caller's, never input.
	SavedDraft bool `json:"-"`
	// Copy says the document is a copy of another. It is the caller's, never
	// input.
	Copy bool `json:"-"`
}

// Validate checks required fields and normalises the body to non-nil JSON.
func (in *CreateInput) Validate() error {
	if in.Type == "" || in.Slug == "" || in.Title == "" {
		return ErrInvalid
	}
	if !ValidSlug(in.Slug) || (in.FolderID != nil && strings.Contains(in.Slug, "/")) {
		return ErrInvalidSlug
	}
	if len(in.Body) == 0 {
		in.Body = json.RawMessage(`{}`)
	}
	if !json.Valid(in.Body) {
		return ErrInvalid
	}
	return nil
}

// placement is where in puts the document: nil when its slug says so.
func (in CreateInput) placement() *Placement {
	if in.FolderID == nil {
		return nil
	}
	return &Placement{ID: in.FolderID}
}

// UpdateInput is a partial update; nil fields are left unchanged.
type UpdateInput struct {
	Type  *string
	Title *string
	Body  *json.RawMessage
	// Tags, when set, replaces the document's tags.
	Tags *[]string
	// IfVersion, when set, makes the update conditional: it is applied only if
	// the document is still at this version, and is ErrVersionConflict
	// otherwise. The check and the write are one transaction.
	IfVersion *int
	// DraftOnly refuses the update with ErrPublished when the document is
	// published. The store decides it in the transaction that writes, so a
	// publish that lands first is seen. It is the caller's role, never input.
	DraftOnly bool `json:"-"`
}

// Validate rejects an update whose provided body is not valid JSON.
func (in *UpdateInput) Validate() error {
	if in.Body != nil && !json.Valid(*in.Body) {
		return ErrInvalid
	}
	if in.Tags != nil {
		tags, err := NormalizeTags(*in.Tags)
		if err != nil {
			return err
		}
		in.Tags = &tags
	}
	return nil
}

// allowed checks the update's conditions against the document it is about to
// change; the store holds that document until the write is done.
func (in *UpdateInput) allowed(d Document) error {
	if in.DraftOnly && d.Status == StatusPublished {
		return ErrPublished
	}
	if in.IfVersion != nil && *in.IfVersion != d.Version {
		return ErrVersionConflict
	}
	return nil
}

// Version is an append-only snapshot of a document (written on publish) for
// history + rollback (Fase 5 workflow).
type Version struct {
	ID         uuid.UUID       `json:"id"`
	DocumentID uuid.UUID       `json:"documentId"`
	Version    int             `json:"version"`
	Title      string          `json:"title"`
	Body       json.RawMessage `json:"body"`
	Status     string          `json:"status"`
	CreatedAt  time.Time       `json:"createdAt"`
	// Action, Editor and Slug say what the entry records (History, US-R137).
	Action string `json:"action,omitempty"`
	Editor string `json:"editor,omitempty"`
	Slug   string `json:"slug,omitempty"`
}

// Store is the persistence contract. Every method is tenant-scoped: tenantID is
// the authoritative tenant (from the verified actor) and callers must never
// pass a tenant sourced from request input.
type Store interface {
	List(ctx context.Context, tenantID uuid.UUID, f ListFilter) ([]Document, error)
	// Count is how many documents List would return without After, Offset and
	// Limit: the size of the whole filtered list.
	Count(ctx context.Context, tenantID uuid.UUID, f ListFilter) (int, error)
	Get(ctx context.Context, tenantID, id uuid.UUID) (Document, error)
	// GetPublished returns the published document for (type, slug) in the
	// tenant's default dataset — the read path consumed by our Nuxt sites.
	GetPublished(ctx context.Context, tenantID uuid.UUID, typ, slug string) (Document, error)
	// GetBySlug returns the document for (type, slug) regardless of status — the
	// preview (draft-read) path.
	GetBySlug(ctx context.Context, tenantID uuid.UUID, typ, slug string) (Document, error)
	// MovedTo is the live address of the published document that was live at slug
	// before, or ErrNotFound. Ask it only when no document is at slug now.
	MovedTo(ctx context.Context, tenantID uuid.UUID, typ, slug string) (string, error)
	// GetDraft is GetBySlug by id: the document as it was last saved, live or
	// not. One in the bin is ErrNotFound.
	GetDraft(ctx context.Context, tenantID, id uuid.UUID) (Document, error)
	Create(ctx context.Context, tenantID uuid.UUID, in CreateInput) (Document, error)
	Update(ctx context.Context, tenantID, id uuid.UUID, in UpdateInput) (Document, error)
	Publish(ctx context.Context, tenantID, id uuid.UUID) (Document, error)

	// Unpublish takes a published document back to a draft with its content
	// unchanged (an unpublished event is sent only if it was published).
	Unpublish(ctx context.Context, tenantID, docID uuid.UUID) (Document, error)

	// SoftDelete puts a document in the bin: the row, its versions and its
	// history stay, and it disappears from listings, delivery and preview.
	// Deleting an already-deleted document is ErrDeleted rather than a silent
	// success, so a double click is visible.
	SoftDelete(ctx context.Context, tenantID, id uuid.UUID) (Document, error)
	// SoftDeleteDraft is SoftDelete for a document that is not live: a
	// published one is ErrPublished and stays. The status is the one the
	// document has when it is written, not one read before.
	SoftDeleteDraft(ctx context.Context, tenantID, id uuid.UUID) (Document, error)
	// Restore takes a document back out of the bin, always as a draft: a
	// published document's pending draft becomes its content, its planned
	// publish is dropped, and nobody is told of a change. slug is the whole
	// address it comes back with; "" keeps its own last part, in the folder it is
	// in. A slug another document has taken is a
	// SlugTakenError naming that document and a free slug: the other one keeps
	// it, and this one stays in the bin.
	Restore(ctx context.Context, tenantID, id uuid.UUID, slug string) (Document, error)
	// Purge removes a document in the bin for good, with everything PurgeBin
	// removes. One that is not in the bin is ErrNotDeleted and stays.
	Purge(ctx context.Context, tenantID, id uuid.UUID) error
}
