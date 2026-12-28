package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/comments"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/schema"
)

// reviewRoutes are the review of a page (US-R164, US-R165) and the setting
// that asks for it (US-R166). The role on the two answers is only the lowest
// one that has them: reviewers() asks the rest.
func (h *Handlers) reviewRoutes() []Route {
	return []Route{
		{"POST /api/v1/documents/{id}/review", auth.RoleEditor, h.sendForReview},
		{"POST /api/v1/documents/{id}/review/approve", auth.RoleReviewer, h.reviewers(h.approve)},
		{"POST /api/v1/documents/{id}/review/send-back", auth.RoleReviewer, h.reviewers(h.sendBack)},
		{"GET /api/v1/settings/approval", auth.RoleViewer, h.getApproval},
		{"PUT /api/v1/settings/approval", auth.RoleAdmin, h.putApproval},
	}
}

// reviewers lets through only who may review: a person, with one of the roles
// that have it. An Editor ranks above a Reviewer and may not.
func (h *Handlers) reviewers(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, ok := h.tenant(w, r); !ok {
			return
		}
		actor, _ := auth.ActorFromContext(r.Context())
		switch {
		case !actor.Role.MayReview():
			writeJSON(w, http.StatusForbidden, errBody("requires role reviewer, publisher, developer or admin"))
		case actor.UserID == uuid.Nil:
			writeJSON(w, http.StatusForbidden, errBody("only a person can approve a page or send it back"))
		default:
			next(w, r)
		}
	}
}

// reviewView is a review with the names the Studio shows, looked up when it is
// read. Someone who is no longer a member has no name in it.
type reviewView struct {
	content.Review
	SentByName     string `json:"sentByName"`
	AskedName      string `json:"askedName,omitempty"`
	AnsweredByName string `json:"answeredByName,omitempty"`
	// Reason is why the page was sent back: the text of the comment, so it is
	// gone when that is deleted.
	Reason string `json:"reason,omitempty"`
}

// editorView is the document as the editor's routes answer it.
type editorView struct {
	content.EditorDocument
	ChangedByName string      `json:"changedByName,omitempty"`
	Review        *reviewView `json:"review,omitempty"`
}

// editorView adds the names of a page's review to d.
func (h *Handlers) editorView(r *http.Request, tid uuid.UUID, d content.EditorDocument) (editorView, error) {
	out := editorView{EditorDocument: d}
	if d.Review == nil && !d.ApprovalMissing {
		return out, nil
	}
	people, err := h.people(r, tid)
	if err != nil {
		return out, err
	}
	out.ChangedByName = people.name(d.ChangedBy)
	if d.Review == nil {
		return out, nil
	}
	v := reviewView{Review: *d.Review, SentByName: people.name(d.Review.SentBy)}
	if v.Asked != nil && !people[*v.Asked].role.MayReview() {
		v.Asked = nil // whoever was asked cannot answer any more, so everyone is asked
	}
	if v.Asked != nil {
		v.AskedName = people[*v.Asked].name
	}
	if v.AnsweredBy != nil {
		v.AnsweredByName = people[*v.AnsweredBy].name
	}
	if v.CommentID != nil && h.comments != nil {
		c, err := h.comments.Get(r.Context(), tid, *v.CommentID)
		if err != nil && !errors.Is(err, comments.ErrNotFound) {
			return out, err
		}
		v.Reason = c.Text
	}
	out.Review = &v
	return out, nil
}

// writeEditorDocument answers with d as the editor sees it.
func (h *Handlers) writeEditorDocument(w http.ResponseWriter, r *http.Request, tid uuid.UUID, d content.EditorDocument) {
	v, err := h.editorView(r, tid, d)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

// reviewTarget is the tenant and the page of a review route. A global
// component is not a page: its settings are published without a review.
func (h *Handlers) reviewTarget(w http.ResponseWriter, r *http.Request) (tid, id uuid.UUID, ok bool) {
	if tid, id, ok = h.editorTarget(w, r); !ok {
		return tid, id, false
	}
	d, err := h.editorial.Draft(r.Context(), tid, id)
	if err != nil {
		h.writeEditorErr(w, err)
		return tid, id, false
	}
	if dt, _ := schema.FromContext(r.Context()).DocType(d.Type); dt.Singleton {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"code": "not_a_page", "error": "Global settings are not reviewed"})
		return tid, id, false
	}
	return tid, id, true
}

// sendForReview asks for an approval of the draft (US-R164).
func (h *Handlers) sendForReview(w http.ResponseWriter, r *http.Request) {
	tid, id, ok := h.reviewTarget(w, r)
	if !ok {
		return
	}
	var in struct {
		BaseVersion *int       `json:"baseVersion"`
		Asked       *uuid.UUID `json:"asked"`
		Message     string     `json:"message"`
	}
	if !decodeOptional(w, r, &in) {
		return
	}
	in.Message = strings.TrimSpace(in.Message)
	if utf8.RuneCountInString(in.Message) > comments.MaxLength {
		h.writeCommentErr(w, comments.ErrTooLong)
		return
	}
	if in.Asked != nil {
		people, err := h.people(r, tid)
		if err != nil {
			h.writeErr(w, err)
			return
		}
		if !people[*in.Asked].role.MayReview() || in.Asked.String() == editorOf(r) {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
				"code": "not_a_reviewer", "error": "Ask someone else in this project who can approve pages",
			})
			return
		}
	}
	d, err := h.editorial.SendForReview(r.Context(), tid, id, content.ReviewRequest{
		By: editorOf(r), Asked: in.Asked, Message: in.Message, BaseVersion: in.BaseVersion,
	})
	if err != nil {
		h.writeEditorErr(w, err)
		return
	}
	h.auditEvent(r, "review.sent", id)
	h.writeEditorDocument(w, r, tid, d)
}

// approve approves the revision the reviewer looked at (US-R165).
func (h *Handlers) approve(w http.ResponseWriter, r *http.Request) {
	tid, id, ok := h.reviewTarget(w, r)
	if !ok {
		return
	}
	var in struct {
		Revision *int `json:"revision"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	h.answer(w, r, tid, id, in.Revision, content.ReviewAnswer{Approve: true}, "review.approved")
}

// sendBack sends the page back with a comment that says what should change.
func (h *Handlers) sendBack(w http.ResponseWriter, r *http.Request) {
	tid, id, ok := h.reviewTarget(w, r)
	if !ok {
		return
	}
	if h.comments == nil {
		writeJSON(w, http.StatusNotImplemented, errBody("comments are not available"))
		return
	}
	var in struct {
		Revision *int        `json:"revision"`
		Message  string      `json:"message"`
		Mentions []uuid.UUID `json:"mentions"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if _, ok := h.mentionable(w, r, tid, in.Message, in.Mentions); !ok {
		return
	}
	comment := func(ctx context.Context, tx pgx.Tx) (uuid.UUID, error) {
		c, err := h.comments.AddTx(ctx, tx, tid, comments.New{DocumentID: id, Text: in.Message, Mentions: in.Mentions, Author: editorOf(r)})
		return c.ID, err
	}
	h.answer(w, r, tid, id, in.Revision, content.ReviewAnswer{Comment: comment}, "review.sent_back")
}

func (h *Handlers) answer(w http.ResponseWriter, r *http.Request, tid, id uuid.UUID, revision *int, in content.ReviewAnswer, event string) {
	if revision == nil {
		writeJSON(w, http.StatusBadRequest, errBody("revision must be the one you looked at, from the document's draft"))
		return
	}
	actor, _ := auth.ActorFromContext(r.Context())
	in.By, in.Revision = actor.UserID, *revision
	d, err := h.editorial.AnswerReview(r.Context(), tid, id, in)
	switch {
	case errors.Is(err, comments.ErrEmpty):
		writeJSON(w, http.StatusBadRequest, map[string]any{"code": "empty", "error": "Write what should change first"})
	case errors.Is(err, comments.ErrTooLong):
		h.writeCommentErr(w, err)
	case err != nil:
		h.writeEditorErr(w, err)
	default:
		h.auditEvent(r, event, id)
		h.writeEditorDocument(w, r, tid, d)
	}
}

// writeReviewErr answers what a review or its rule refuses, and reports
// whether err was one of those.
func writeReviewErr(w http.ResponseWriter, err error) bool {
	for _, e := range []struct {
		err        error
		code, text string
	}{
		{content.ErrApprovalRequired, "approval_required", "Pages in this project must be approved by someone other than the last person who changed them before they are published. Save a draft and send it for review."},
		{content.ErrNothingToReview, "nothing_to_review", "There is nothing to review: the page is published as it is"},
		{content.ErrNotInReview, "not_in_review", "This page is not in review any more"},
		{content.ErrChangedSinceRead, "changed_since_read", "The page changed while you were reading it. Read it again before you answer."},
		{content.ErrOwnChange, "own_change", "You made the last change to this page, so someone else must approve it"},
	} {
		if errors.Is(err, e.err) {
			writeJSON(w, http.StatusConflict, map[string]any{"code": e.code, "error": e.text})
			return true
		}
	}
	return false
}

// waitingPages is the pages that wait for the signed-in person: how many, and
// the one that has waited longest.
type waitingPages struct {
	Count int          `json:"count"`
	First *waitingPage `json:"first,omitempty"`
}

type waitingPage struct {
	Document pageRef   `json:"document"`
	SentAt   time.Time `json:"sentAt"`
}

// waitingReviews is what waits in review (US-R167): the pages user may answer,
// and the ones user sent that came back.
func (h *Handlers) waitingReviews(r *http.Request, tid, user uuid.UUID) (toReview, sentBack waitingPages, err error) {
	open, err := h.editorial.OpenReviews(r.Context(), tid)
	if err != nil || len(open) == 0 {
		return toReview, sentBack, err
	}
	people, err := h.people(r, tid)
	if err != nil {
		return toReview, sentBack, err
	}
	actor, _ := auth.ActorFromContext(r.Context())
	var ids []uuid.UUID
	add := func(p *waitingPages, it content.ReviewItem) {
		if p.Count++; p.Count == 1 {
			p.First = &waitingPage{Document: pageRef{ID: it.DocumentID}, SentAt: it.SentAt}
			ids = append(ids, it.DocumentID)
		}
	}
	for _, it := range open {
		mine := it.SentBy == user.String()
		someoneElse := it.Asked != nil && *it.Asked != user && people[*it.Asked].role.MayReview()
		switch {
		case it.State == content.ReviewSentBack && mine:
			add(&sentBack, it)
		case it.State == content.ReviewWaiting && !mine && !someoneElse && actor.Role.MayReview():
			add(&toReview, it)
		}
	}
	if len(ids) == 0 {
		return toReview, sentBack, nil
	}
	items, err := h.titledTree(r.Context(), tid, content.TreeFilter{IDs: ids})
	if err != nil {
		return toReview, sentBack, err
	}
	for _, it := range items {
		for _, p := range []*waitingPage{toReview.First, sentBack.First} {
			if p != nil && p.Document.ID == it.ID {
				p.Document = pageRef{ID: it.ID, Type: it.Type, Title: it.Title}
			}
		}
	}
	return toReview, sentBack, nil
}

func (h *Handlers) getApproval(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.settingsTenant(w, r)
	if !ok {
		return
	}
	on, err := h.settings.ApprovalRequired(r.Context(), tid)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"required": on})
}

// putApproval turns the rule on or off, and logs who did.
func (h *Handlers) putApproval(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.settingsTenant(w, r)
	if !ok {
		return
	}
	var in struct {
		Required *bool `json:"required"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.Required == nil {
		writeJSON(w, http.StatusBadRequest, errBody("required must be true or false"))
		return
	}
	if err := h.settings.SetApprovalRequired(r.Context(), tid, *in.Required); err != nil {
		h.writeErr(w, err)
		return
	}
	h.auditEvent(r, "project.approval_required_set", tid, "required", *in.Required)
	h.getApproval(w, r)
}
