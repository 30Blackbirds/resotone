package content

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
)

// StatusChanged is a published document whose draft differs from what is
// live: the coral lamp (US-R136). It is never stored; a document is "changed"
// when it is published and has a pending draft.
const StatusChanged = "changed"

// StatusScheduled is a document with a planned publish that is still to come.
// It is never stored either, and only TreeFilter asks for it.
const StatusScheduled = "scheduled"

// History actions, in the words the editor's History list uses (US-R137).
const (
	ActionCreated     = "created"
	ActionSaved       = "saved"
	ActionPublished   = "published"
	ActionUnpublished = "unpublished"
	ActionDiscarded   = "discarded"
	ActionRestored    = "restored"
	// ActionScheduledPublish is a publish the schedule runner made.
	ActionScheduledPublish = "scheduled_publish"
)

var (
	// ErrNothingToDiscard is a discard of a document that is not published or
	// has no pending changes (US-R135): nothing would change.
	ErrNothingToDiscard = errors.New("content: no unpublished changes to discard")
	// ErrNotPublished is an unpublish of a document that is not live.
	ErrNotPublished = errors.New("content: document is not published")
	// ErrNoSchedule is a read or cancel of a schedule that does not exist.
	ErrNoSchedule = errors.New("content: document has no schedule")
	// ErrPastTime is a schedule for a time that has already passed.
	ErrPastTime = errors.New("content: pick a time in the future")
)

// EditorDocument is a document as the editor sees it: the draft's title, slug
// and body (the live row's when there is no pending draft), the status lamp,
// and the version every write must name (US-R141).
type EditorDocument struct {
	ID          uuid.UUID       `json:"id"`
	Type        string          `json:"type"`
	Title       string          `json:"title"`
	Slug        string          `json:"slug"`
	FolderID    *uuid.UUID      `json:"folderId"`
	Body        json.RawMessage `json:"body"`
	Status      string          `json:"status"`
	Version     int             `json:"version"`
	PublishedAt *time.Time      `json:"publishedAt,omitempty"`
	CreatedAt   time.Time       `json:"createdAt"`
	UpdatedAt   time.Time       `json:"updatedAt"`
	// LiveSlug is the slug visitors reach the document at, when it is live and
	// the draft changes it.
	LiveSlug string `json:"liveSlug,omitempty"`
	// Tags are live at once, so they are not part of the draft (US-R127).
	Tags     []string  `json:"tags"`
	Schedule *Schedule `json:"schedule,omitempty"`
	// Revision counts the changes of what is edited here; an answer to a review
	// names the one it is about. ChangedBy and ChangedAt are the last one's.
	Revision  int       `json:"revision"`
	ChangedBy string    `json:"changedBy,omitempty"`
	ChangedAt time.Time `json:"changedAt"`
	Review    *Review   `json:"review,omitempty"`
	// ApprovalMissing says that publishing is refused until someone else than
	// ChangedBy has approved the page (US-R166).
	ApprovalMissing bool `json:"approvalMissing,omitempty"`
}

// editorStatus is the lamp of a document with or without a pending draft.
func editorStatus(liveStatus string, hasDraft bool) string {
	if liveStatus == StatusPublished && hasDraft {
		return StatusChanged
	}
	return liveStatus
}

// DraftInput is a save of the editor's draft. Nil fields keep their value.
type DraftInput struct {
	Title *string
	// Slug is the whole address, whose folder has to exist, or only its last
	// part when Folder is set.
	Slug *string
	// Folder moves the document. That is seen in the page tree at once; what is
	// live keeps its address until it is published.
	Folder *Placement
	Body   *json.RawMessage
	// BaseVersion is the version the editor opened; a save over a newer one is
	// ErrVersionConflict and writes nothing (US-R141).
	BaseVersion *int
	// Rename says the save only gives the document another title, also where a
	// field of the body is its title. It is the caller's, never input.
	Rename bool
}

// Validate checks the shape of what is saved.
func (in DraftInput) Validate() error {
	if in.Title != nil && *in.Title == "" {
		return ErrInvalid
	}
	if in.Slug != nil && (!ValidSlug(*in.Slug) || (in.Folder != nil && strings.Contains(*in.Slug, "/"))) {
		return ErrInvalidSlug
	}
	if in.Body != nil && !json.Valid(*in.Body) {
		return ErrInvalid
	}
	return nil
}

// HistoryEntry is one line of a document's History (US-R137).
type HistoryEntry struct {
	Version   int       `json:"version"`
	Action    string    `json:"action"`
	Editor    string    `json:"editor"`
	Title     string    `json:"title"`
	Slug      string    `json:"slug,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}

// HistoryPage selects a page of History, newest first: the entries older than
// Before (all when 0), at most Limit of them.
type HistoryPage struct {
	Before int
	Limit  int
}

// DefaultHistoryLimit is the page size when none is given; MaxHistoryLimit
// caps what a caller may ask for.
const (
	DefaultHistoryLimit = 30
	MaxHistoryLimit     = 100
)

func (p HistoryPage) limit() int {
	switch {
	case p.Limit <= 0:
		return DefaultHistoryLimit
	case p.Limit > MaxHistoryLimit:
		return MaxHistoryLimit
	}
	return p.Limit
}

// Schedule is a pending publish (US-R133, US-R139).
type Schedule struct {
	PublishAt time.Time  `json:"publishAt"`
	Editor    string     `json:"editor"`
	CreatedAt time.Time  `json:"createdAt"`
	LastError string     `json:"lastError,omitempty"`
	FailedAt  *time.Time `json:"failedAt,omitempty"`
}

// TreeItem is one document in the page tree (US-R110): the draft's title and
// slug, and the lamp.
type TreeItem struct {
	ID          uuid.UUID  `json:"id"`
	Type        string     `json:"type"`
	Title       string     `json:"title"`
	Slug        string     `json:"slug"`
	FolderID    *uuid.UUID `json:"folderId"`
	Status      string     `json:"status"`
	UpdatedAt   time.Time  `json:"updatedAt"`
	ScheduledAt *time.Time `json:"scheduledAt,omitempty"`
	// ScheduleFailed is a planned publish that could not run: it is not to come.
	ScheduleFailed bool `json:"scheduleFailed,omitempty"`
	// Review is the state of the page's review, "" when it has none or its
	// approval is for what it was before; SentAt is when it was sent.
	Review string     `json:"review,omitempty"`
	SentAt *time.Time `json:"sentAt,omitempty"`
	// TitleValue is the draft's value of the type's title field, as stored;
	// nil when TreeFilter.TitleFields names none.
	TitleValue json.RawMessage `json:"-"`
	// Body is the draft's body, read only when TreeFilter.Body asks for it.
	Body json.RawMessage `json:"-"`
	// Problems is how many of its component's rules the draft breaks, the
	// number that keeps it from being published (US-R209). Set by the caller.
	Problems int `json:"problems,omitempty"`
}

// TreeFilter narrows the page tree. Q matches the title, the title field's
// value or the slug, case ignored.
type TreeFilter struct {
	Q string
	// Types keeps only documents of these types; none keeps all.
	Types []string
	// TitleFields names, per type, the field whose value is the document's
	// title in lists (US-R240).
	TitleFields map[string]string
	// Body reads each document's body too.
	Body bool
	// Tags keeps only the documents that carry every one of these tags.
	Tags []string
	// IDs keeps only these documents; nil keeps all.
	IDs []uuid.UUID
	// Status keeps the published documents with unpublished changes
	// (StatusChanged), or those that will be published at a planned time
	// (StatusScheduled), which a schedule that failed is not; "" keeps all.
	Status string
}

// Editorial is the editor's side of the store: drafts that do not go live,
// publishing them, and their history and schedules. Every method is
// tenant-scoped exactly like Store.
type Editorial interface {
	Folders
	Reviews

	// Draft is the document as the editor edits it.
	Draft(ctx context.Context, tenantID, id uuid.UUID) (EditorDocument, error)
	// SaveDraft stores the draft. A published document keeps serving its live
	// content; a document that is not live is updated in place.
	SaveDraft(ctx context.Context, tenantID, id uuid.UUID, in DraftInput) (EditorDocument, error)
	// PublishDraft makes the draft live. baseVersion, when set, must be the
	// document's version.
	PublishDraft(ctx context.Context, tenantID, id uuid.UUID, baseVersion *int, action string) (EditorDocument, error)
	// UnpublishDraft takes the document off the live site, keeping the draft.
	UnpublishDraft(ctx context.Context, tenantID, id uuid.UUID, baseVersion *int) (EditorDocument, error)
	// Discard drops the pending draft of a published document; the discarded
	// draft stays in History. The document goes back to the folder its live
	// address names. When that folder has another address now, the document stays
	// where it is and only the address stays changed.
	Discard(ctx context.Context, tenantID, id uuid.UUID, baseVersion *int) (EditorDocument, error)
	// RestoreVersion makes a History entry's content the new draft. It never
	// publishes and keeps the current slug (C50).
	RestoreVersion(ctx context.Context, tenantID, id uuid.UUID, version int, baseVersion *int) (EditorDocument, error)
	// History lists what happened to the document, newest first.
	History(ctx context.Context, tenantID, id uuid.UUID, p HistoryPage) ([]HistoryEntry, error)
	// VersionBody is the content a History entry holds, with what the entry
	// records. An entry from before the address was kept has an empty Slug.
	VersionBody(ctx context.Context, tenantID, id uuid.UUID, version int) (Version, error)
	// Tree lists the live (not binned) documents for the page tree.
	Tree(ctx context.Context, tenantID uuid.UUID, f TreeFilter) ([]TreeItem, error)

	// SetSchedule schedules a publish, replacing an earlier schedule.
	SetSchedule(ctx context.Context, tenantID, id uuid.UUID, at time.Time) (Schedule, error)
	// GetSchedule is ErrNoSchedule when none is pending.
	GetSchedule(ctx context.Context, tenantID, id uuid.UUID) (Schedule, error)
	// CancelSchedule is ErrNoSchedule when none is pending.
	CancelSchedule(ctx context.Context, tenantID, id uuid.UUID) error
	// RunDueSchedules publishes every schedule due at now. check vets the
	// draft first (required fields); a schedule it refuses is kept with the
	// reason, and runs no more until it is replaced.
	RunDueSchedules(ctx context.Context, now time.Time, check ScheduleCheck) (ScheduleRun, error)
}

// ScheduleCheck vets a document before a scheduled publish. A non-nil error is
// the reason it is not published, shown to the person; it must hold no
// content.
type ScheduleCheck func(ctx context.Context, tenantID uuid.UUID, d EditorDocument) error

// ScheduleRun counts what one pass of the schedule runner did.
type ScheduleRun struct {
	Published int
	Failed    int
}

// scheduleOutcome is what happened to one due schedule.
type scheduleOutcome int

const (
	// outcomeSkipped: another process has it, or it was canceled meanwhile.
	outcomeSkipped scheduleOutcome = iota
	outcomePublished
	outcomeFailed
)

func (r *ScheduleRun) add(o scheduleOutcome) {
	switch o {
	case outcomePublished:
		r.Published++
	case outcomeFailed:
		r.Failed++
	case outcomeSkipped:
	}
}

// slugHolder is the document that already has a slug, live or in its draft.
type slugHolder struct {
	ID    uuid.UUID
	Title string
}

// SlugTakenError is ErrSlugConflict with the document that has the slug, so
// the editor can say "That slug is used by <title>" (US-R123).
type SlugTakenError struct {
	By slugHolder
	// Free is a slug like it that nothing has, where one was looked for.
	Free string
}

func (e *SlugTakenError) Error() string { return ErrSlugConflict.Error() }

// Unwrap makes errors.Is(err, ErrSlugConflict) hold.
func (e *SlugTakenError) Unwrap() error { return ErrSlugConflict }

// HolderTitle is the title of the document that has the slug.
func (e *SlugTakenError) HolderTitle() string { return e.By.Title }

// VersionConflictError is ErrVersionConflict with who saved the newer version
// and when (US-R141).
type VersionConflictError struct {
	Version   int
	Editor    string
	UpdatedAt time.Time
}

func (e *VersionConflictError) Error() string { return ErrVersionConflict.Error() }

// Unwrap makes errors.Is(err, ErrVersionConflict) hold.
func (e *VersionConflictError) Unwrap() error { return ErrVersionConflict }
