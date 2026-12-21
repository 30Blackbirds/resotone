// Package comments stores the team's comments on a document's components
// (US-R124) with replies, mentions and resolving (US-R128). It knows nothing
// of HTTP or of who may do what: the REST adapter checks roles and members.
package comments

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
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
// text, so HTML in it is never markup.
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

// normalize trims the text and drops repeated mentions.
func (n New) normalize() (New, error) {
	n.Text = strings.TrimSpace(n.Text)
	switch {
	case n.Text == "":
		return n, ErrEmpty
	case utf8.RuneCountInString(n.Text) > MaxLength:
		return n, ErrTooLong
	}
	seen := map[uuid.UUID]bool{}
	ms := make([]uuid.UUID, 0, len(n.Mentions))
	for _, m := range n.Mentions {
		if !seen[m] {
			seen[m] = true
			ms = append(ms, m)
		}
	}
	n.Mentions = ms
	return n, nil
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
	// SetResolved resolves (by is who did it) or reopens a comment.
	SetResolved(ctx context.Context, tenant, id uuid.UUID, resolved bool, by string) (Comment, error)
	// Mentioning is the comments that mention a user, newest first.
	Mentioning(ctx context.Context, tenant, user uuid.UUID, limit int) ([]Comment, error)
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
