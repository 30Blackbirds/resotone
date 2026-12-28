package content

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// The states of a review (US-R164, US-R165). A page that nobody sent for
// review has none.
const (
	ReviewWaiting  = "in_review"
	ReviewSentBack = "sent_back"
	ReviewApproved = "approved"
)

var (
	// ErrNothingToReview is a page sent for review that is published as it is.
	ErrNothingToReview = errors.New("content: nothing differs from what is published")
	// ErrNotInReview is an answer to a page nobody waits for an answer on: it was
	// answered, published or never sent.
	ErrNotInReview = errors.New("content: the page is not in review")
	// ErrChangedSinceRead is an answer about content that is not the page's any
	// more. Nothing was written.
	ErrChangedSinceRead = errors.New("content: the page changed while it was reviewed")
	// ErrOwnChange is an approval by the person who made the last change, in a
	// project where pages must be approved.
	ErrOwnChange = errors.New("content: someone else must approve a change you made")
	// ErrApprovalRequired is a publish of content that nobody else has approved,
	// in a project where pages must be approved (US-R166). Its text is shown to
	// people as the reason a planned publish failed.
	ErrApprovalRequired = errors.New("the page must be approved by someone other than the last person who changed it")
)

// Review is where a page is between being written and being published. The ids
// are never names.
type Review struct {
	State  string    `json:"state"`
	SentBy string    `json:"sentBy"`
	SentAt time.Time `json:"sentAt"`
	// Asked is the one person asked, nil when everyone who may approve is.
	Asked *uuid.UUID `json:"asked,omitempty"`
	// Message is what the sender wrote.
	Message    string     `json:"message,omitempty"`
	AnsweredBy *uuid.UUID `json:"answeredBy,omitempty"`
	AnsweredAt *time.Time `json:"answeredAt,omitempty"`
	// CommentID is the comment that says why the page was sent back.
	CommentID *uuid.UUID `json:"commentId,omitempty"`
	// Changed says that an approved page was changed since: the approval is for
	// something else than what would be published now.
	Changed bool `json:"changed,omitempty"`
	// revision is the content the answer is for.
	revision int
}

// ReviewRequest sends a page for review.
type ReviewRequest struct {
	By      string
	Asked   *uuid.UUID
	Message string
	// BaseVersion is the version the sender has open (US-R141).
	BaseVersion *int
}

// ReviewAnswer approves a page or sends it back.
type ReviewAnswer struct {
	By      uuid.UUID
	Approve bool
	// Revision is the one the reviewer looked at.
	Revision int
	// Comment stores why the page is sent back and gives the comment's id. It
	// runs in the answer's transaction, nil in memory.
	Comment func(ctx context.Context, tx pgx.Tx) (uuid.UUID, error)
}

// ReviewItem is a page in review or sent back.
type ReviewItem struct {
	DocumentID uuid.UUID
	State      string
	SentBy     string
	SentAt     time.Time
	Asked      *uuid.UUID
}

// Reviews is the review of pages.
type Reviews interface {
	// SendForReview puts the page in review, also when it was sent, sent back or
	// approved before: the newest request is the one that counts.
	SendForReview(ctx context.Context, tenantID, id uuid.UUID, in ReviewRequest) (EditorDocument, error)
	// AnswerReview answers a page in review. The first answer is the one that
	// counts; the next is ErrNotInReview.
	AnswerReview(ctx context.Context, tenantID, id uuid.UUID, in ReviewAnswer) (EditorDocument, error)
	// OpenReviews is every page that is in review or sent back, longest waiting
	// first.
	OpenReviews(ctx context.Context, tenantID uuid.UUID) ([]ReviewItem, error)
}

// pageState is what decides whether a page may be published, read under the
// page's lock.
type pageState struct {
	// revision counts the changes of what the editor edits; changedBy and
	// changedAt are the last one's.
	revision  int
	changedBy string
	changedAt time.Time
	// required is the project's setting, false for what is not a page.
	required bool
	review   *Review
}

// approved reports whether the page is approved as it is now.
func (p pageState) approved() bool {
	return p.review != nil && p.review.State == ReviewApproved && p.review.revision == p.revision
}

// refuses is the rule of US-R166, for every way to publish: where pages must be
// approved, what is published is approved, by someone other than the last person
// who changed it.
func (p pageState) refuses() bool {
	return p.required && (!p.approved() || p.review.AnsweredBy.String() == p.changedBy)
}

// pending reports whether publishing would change what visitors see.
func (st editState) pending() bool {
	return st.doc.Status != StatusPublished || st.draft != nil
}

// answer checks an answer and gives the review it makes.
func (p pageState) answer(in ReviewAnswer, at time.Time) (Review, error) {
	switch {
	case p.review == nil || p.review.State != ReviewWaiting:
		return Review{}, ErrNotInReview
	case in.Revision != p.revision:
		return Review{}, ErrChangedSinceRead
	case in.Approve && p.required && in.By.String() == p.changedBy:
		return Review{}, ErrOwnChange
	}
	out := *p.review
	out.State = ReviewSentBack
	if in.Approve {
		out.State = ReviewApproved
	}
	out.AnsweredBy, out.AnsweredAt, out.revision = &in.By, &at, p.revision
	return out, nil
}

// view adds the page's review to the editor's document.
func (p pageState) view(d EditorDocument, pending bool) EditorDocument {
	d.Revision, d.ChangedBy, d.ChangedAt = p.revision, p.changedBy, p.changedAt
	d.ApprovalMissing = pending && p.refuses()
	if p.review != nil {
		r := *p.review
		r.Changed = r.State == ReviewApproved && !p.approved()
		d.Review = &r
	}
	return d
}

// reviewed sets the state of the item's review; with none, or with an approval
// that is for what the page was before, it has no SentAt either.
func (it *TreeItem) reviewed(state *string) {
	if state == nil || *state == "" {
		it.Review, it.SentAt = "", nil
		return
	}
	it.Review = *state
}

// changesPage reports whether in changes what an approval is for. Tags are live
// at once and never part of it.
func (in UpdateInput) changesPage() bool { return in.Type != nil || in.Title != nil || in.Body != nil }

// types are the types the document has before and after in.
func (in UpdateInput) types(before string) []string {
	if in.Type == nil {
		return []string{before}
	}
	return []string{before, *in.Type}
}

// actor is who a change counts as made by: for an API key, the person who made
// it, so nobody approves what their own key wrote.
func (c Change) actor() string {
	if c.Person != "" {
		return c.Person
	}
	return c.Editor
}

// Actor is who the changes made with ctx count as made by, for a package that
// writes documents in a transaction of its own (the setting app.actor).
func Actor(ctx context.Context) string { return changeFrom(ctx).actor() }
