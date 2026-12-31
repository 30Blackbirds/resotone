package content

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/schema"
)

// memChange is what documents.revision, changed_by and changed_at hold.
type memChange struct {
	revision int
	by       string
	at       time.Time
}

// SetApprovalRequired tells the store how to read the project's setting
// (US-R166), which Postgres reads from its table. Call it before the store is
// used; fn must not call the store.
func (s *MemoryStore) SetApprovalRequired(fn func(ctx context.Context, tenantID uuid.UUID) bool) {
	s.approvalRequired = fn
}

// mwatch is the memory twin of the triggers in migrations/0054: call it before
// a write, and what it returns after. It counts the change of every document
// whose edited content is another one, and drops the reviews that are over.
func (s *MemoryStore) mwatch(ctx context.Context) func() {
	type edited struct {
		typ string
		editState
	}
	read := func() map[uuid.UUID]edited {
		out := make(map[uuid.UUID]edited, len(s.byID))
		for id, d := range s.byID {
			e := edited{typ: d.Type, editState: editState{doc: d}}
			if dr, ok := s.drafts[id]; ok {
				e.draft = &dr
			}
			out[id] = e
		}
		return out
	}
	before := read()
	return func() {
		for id, now := range read() {
			title, slug, body := now.current()
			was, existed := before[id]
			c := s.changes[id]
			if existed {
				wasTitle, wasSlug, wasBody := was.current()
				if was.typ == now.typ && sameContent(Document{Title: wasTitle, Slug: wasSlug, Body: wasBody}, title, slug, body) {
					c.at = time.Time{} // nothing to store
				} else {
					c = memChange{revision: c.revision + 1, at: s.now().UTC()}
				}
			} else {
				c = memChange{at: s.now().UTC()}
			}
			if !c.at.IsZero() {
				c.by = changeFrom(ctx).actor()
				s.changes[id] = c
			}
			if now.doc.DeletedAt != nil || !now.pending() {
				delete(s.reviews, id)
			}
		}
	}
}

// mpageState is pageStateTx.
func (s *MemoryStore) mpageState(ctx context.Context, d Document, types ...string) pageState {
	if len(types) == 0 {
		types = []string{d.Type}
	}
	c := s.changes[d.ID]
	p := pageState{revision: c.revision, changedBy: c.by, changedAt: c.at}
	page := slices.ContainsFunc(types, func(t string) bool {
		dt, _ := schema.FromContext(ctx).DocType(t)
		return !dt.Singleton
	})
	p.required = page && s.approvalRequired != nil && s.approvalRequired(ctx, d.TenantID)
	if r, ok := s.reviews[d.ID]; ok {
		p.review = &r
	}
	return p
}

func (s *MemoryStore) mcheckApproved(ctx context.Context, d Document) error {
	if s.mpageState(ctx, d).refuses() {
		return ErrApprovalRequired
	}
	return nil
}

// SendForReview implements Reviews.
func (s *MemoryStore) SendForReview(ctx context.Context, tenantID, id uuid.UUID, in ReviewRequest) (EditorDocument, error) {
	return s.editorOp(ctx, tenantID, id, in.BaseVersion, func(st editState) error {
		if !st.pending() {
			return ErrNothingToReview
		}
		s.reviews[id] = Review{State: ReviewWaiting, SentBy: in.By, SentAt: s.now().UTC(), Asked: in.Asked, Message: in.Message}
		s.mrecord(ctx, st.edited(), activity.ReviewSent)
		return nil
	})
}

// AnswerReview implements Reviews. The comment has a store of its own with a
// lock of its own, so it is stored before this one is taken.
func (s *MemoryStore) AnswerReview(ctx context.Context, tenantID, id uuid.UUID, in ReviewAnswer) (EditorDocument, error) {
	check := func(st editState) (Review, error) { return s.mpageState(ctx, st.doc).answer(in, s.now().UTC()) }
	var comment *uuid.UUID
	if in.Comment != nil {
		if _, err := s.editorOp(ctx, tenantID, id, nil, func(st editState) error { _, err := check(st); return err }); err != nil {
			return EditorDocument{}, err
		}
		c, err := in.Comment(ctx, nil)
		if err != nil {
			return EditorDocument{}, err
		}
		comment = &c
	}
	return s.editorOp(ctx, tenantID, id, nil, func(st editState) error {
		r, err := check(st)
		if err != nil {
			return err
		}
		r.CommentID = comment
		s.reviews[id] = r
		s.mrecord(ctx, st.edited(), in.answers())
		return nil
	})
}

// OpenReviews implements Reviews.
func (s *MemoryStore) OpenReviews(_ context.Context, tenantID uuid.UUID) ([]ReviewItem, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := []ReviewItem{}
	for id, r := range s.reviews {
		if s.byID[id].TenantID == tenantID && r.State != ReviewApproved {
			out = append(out, ReviewItem{DocumentID: id, State: r.State, SentBy: r.SentBy, SentAt: r.SentAt, Asked: r.Asked})
		}
	}
	slices.SortFunc(out, func(a, b ReviewItem) int {
		if c := a.SentAt.Compare(b.SentAt); c != 0 {
			return c
		}
		return strings.Compare(a.DocumentID.String(), b.DocumentID.String())
	})
	return out, nil
}
