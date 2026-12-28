// Package comments stores the team's comments on a document's components
// (US-R124) with replies, mentions and resolving (US-R128). It knows nothing
// of HTTP or of who may do what: the REST adapter checks roles and members.
package comments

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// MaxLength is the longest comment, in characters.
const MaxLength = 5000

var (
	// ErrNotFound: no such comment in this tenant (or the parent of a reply
	// is on another document).
	ErrNotFound = errors.New("comments: not found")
	// ErrEmpty: a comment needs some text.
	ErrEmpty = errors.New("comments: the text is empty")
	// ErrTooLong: the text is longer than MaxLength.
	ErrTooLong = errors.New("comments: the text is too long")
)

// Comment is one comment or reply. Text is plain text: the Studio shows it as
// text, so HTML in it is never markup. Where it mentions a member it holds
// "@[<user id>]" (see MentionedIn), never their name.
//
// A deleted comment that has replies stays with DeletedAt set and without its
// text, author and mentions.
type Comment struct {
	ID           uuid.UUID   `json:"id"`
	DocumentID   uuid.UUID   `json:"documentId"`
	ParentID     *uuid.UUID  `json:"parentId,omitempty"`
	ComponentKey string      `json:"componentKey"`
	Text         string      `json:"text"`
	Author       string      `json:"author"`
	Mentions     []uuid.UUID `json:"mentions"`
	ResolvedAt   *time.Time  `json:"resolvedAt,omitempty"`
	ResolvedBy   string      `json:"resolvedBy,omitempty"`
	CreatedAt    time.Time   `json:"createdAt"`
	EditedAt     *time.Time  `json:"editedAt,omitempty"`
	DeletedAt    *time.Time  `json:"deletedAt,omitempty"`
}

// New is a comment to add. ParentID makes it a reply.
type New struct {
	DocumentID   uuid.UUID
	ParentID     *uuid.UUID
	ComponentKey string
	Text         string
	Author       string
	Mentions     []uuid.UUID
}

// Edit is what changes when a comment is edited.
type Edit struct {
	Text     string
	Mentions []uuid.UUID
}

// Waiting is the comments that wait for an answer from someone: how many, and
// the one that has waited longest.
type Waiting struct {
	Count int
	First *Comment
}

var mention = regexp.MustCompile(`@\[([0-9a-fA-F]{8}(?:-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12})\]`)

// MentionedIn is the members a text mentions, in the order they appear. The
// text holds the id and not the name, so a member who is renamed or erased is
// renamed or gone in every comment.
func MentionedIn(text string) []uuid.UUID {
	var out []uuid.UUID
	for _, m := range mention.FindAllStringSubmatch(text, -1) {
		out = append(out, uuid.MustParse(m[1]))
	}
	return out
}

// normalize trims the text, and adds the members it mentions to the mentions,
// each once.
func normalize(text string, mentions []uuid.UUID) (string, []uuid.UUID, error) {
	text = strings.TrimSpace(text)
	switch {
	case text == "":
		return "", nil, ErrEmpty
	case utf8.RuneCountInString(text) > MaxLength:
		return "", nil, ErrTooLong
	}
	seen := map[uuid.UUID]bool{}
	out := make([]uuid.UUID, 0, len(mentions))
	for _, m := range slices.Concat(mentions, MentionedIn(text)) {
		if !seen[m] {
			seen[m] = true
			out = append(out, m)
		}
	}
	return text, out, nil
}

// Store is scoped to one tenant per call and reaches no row of another.
type Store interface {
	// List is every comment on a document, oldest first; replies follow the
	// comment they answer in the same order.
	List(ctx context.Context, tenant, documentID uuid.UUID) ([]Comment, error)
	// Get is one comment.
	Get(ctx context.Context, tenant, id uuid.UUID) (Comment, error)
	// Add stores a comment. A reply's parent must be on the same document; a
	// reply to a reply is stored under the top-level comment, and takes its
	// component.
	Add(ctx context.Context, tenant uuid.UUID, in New) (Comment, error)
	// AddTx is Add as a part of a transaction of the caller's, whose tenant is
	// set already.
	AddTx(ctx context.Context, tx pgx.Tx, tenant uuid.UUID, in New) (Comment, error)
	// SetResolved resolves (by is who did it) or reopens a comment.
	SetResolved(ctx context.Context, tenant, id uuid.UUID, resolved bool, by string) (Comment, error)
	// Edit replaces the text and the mentions. EditedAt is set when the text
	// is another one. A deleted comment is ErrNotFound.
	Edit(ctx context.Context, tenant, id uuid.UUID, in Edit) (Comment, error)
	// Delete removes a comment. One with replies stays, empty, until its last
	// reply is deleted. A deleted comment is ErrNotFound.
	Delete(ctx context.Context, tenant, id uuid.UUID) error
	// Mentioning is the comments that mention a user, newest first, without
	// those on a document in the bin.
	Mentioning(ctx context.Context, tenant, user uuid.UUID, limit int) ([]Comment, error)
	// Waiting is the comments of others that mention a user in a thread that is
	// not resolved and that the user has not replied in since, without those on
	// a document in the bin.
	Waiting(ctx context.Context, tenant, user uuid.UUID) (Waiting, error)
}

// clampLimit keeps a page between 1 and 100, 30 by default.
func clampLimit(n int) int {
	switch {
	case n <= 0:
		return 30
	case n > 100:
		return 100
	}
	return n
}
