package httpapi

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/comments"
)

// commentRoutes are the comment routes (US-R124, US-R128). A Viewer may
// comment and reply; resolving needs an Editor or the comment's author.
func (h *Handlers) commentRoutes() []Route {
	const viewer = auth.RoleViewer
	return []Route{
		{"GET /api/v1/documents/{id}/comments", viewer, h.listComments},
		{"POST /api/v1/documents/{id}/comments", viewer, h.addComment},
		{"POST /api/v1/comments/{commentId}/replies", viewer, h.replyComment},
		{"POST /api/v1/comments/{commentId}/resolve", viewer, h.resolveComment(true)},
		{"POST /api/v1/comments/{commentId}/reopen", viewer, h.resolveComment(false)},
		{"GET /api/v1/comments/mentions", viewer, h.myMentions},
		{"GET /api/v1/members", viewer, h.listMembers},
	}
}

// person is a project member as a comment shows them: an id and a name.
type person struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

// commentView is a comment with its author's current name, looked up when it
// is read so an erased user's name leaves every comment with them.
type commentView struct {
	comments.Comment
	AuthorName string `json:"authorName"`
}

// commentInput is the body of a new comment or reply.
type commentInput struct {
	ComponentKey string      `json:"componentKey"`
	Text         string      `json:"text"`
	Mentions     []uuid.UUID `json:"mentions"`
}

// commentsTenant is the tenant of a comment route, and whether comments are
// wired at all.
func (h *Handlers) commentsTenant(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	tid, ok := h.tenant(w, r)
	if ok && h.comments == nil {
		writeJSON(w, http.StatusNotImplemented, errBody("comments are not available"))
		return uuid.Nil, false
	}
	return tid, ok
}

// members is the project's active members with a role, by id. Without a user
// store there are none, so no mention can be accepted.
func (h *Handlers) members(r *http.Request, tenant uuid.UUID) (map[uuid.UUID]string, error) {
	out := map[uuid.UUID]string{}
	if h.userAdmin == nil {
		return out, nil
	}
	list, err := h.userAdmin.List(r.Context(), tenant)
	if err != nil {
		return nil, err
	}
	for _, u := range list {
		if u.Status == "active" && u.Role != "none" && u.ErasedAt == nil {
			out[u.ID] = u.DisplayName
		}
	}
	return out, nil
}

// views adds each author's name.
func views(cs []comments.Comment, names map[uuid.UUID]string) []commentView {
	out := make([]commentView, len(cs))
	for i, c := range cs {
		out[i] = commentView{Comment: c}
		if id, err := uuid.Parse(c.Author); err == nil {
			out[i].AuthorName = names[id]
		}
	}
	return out
}

func (h *Handlers) writeCommentErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, comments.ErrNotFound):
		writeJSON(w, http.StatusNotFound, errBody("comment not found"))
	case errors.Is(err, comments.ErrEmpty):
		writeJSON(w, http.StatusBadRequest, map[string]any{"code": "empty", "error": "Write a comment first"})
	case errors.Is(err, comments.ErrTooLong):
		writeJSON(w, http.StatusBadRequest, map[string]any{"code": "too_long", "error": "A comment can be at most " + strconv.Itoa(comments.MaxLength) + " characters"})
	default:
		if h.log != nil {
			h.log.Error("comments_failed", "err", err)
		}
		writeJSON(w, http.StatusInternalServerError, errBody("internal error"))
	}
}

// event logs what happened to a comment, never its text (US-R124 telemetry).
func (h *Handlers) commentEvent(r *http.Request, name string, tenant uuid.UUID, c comments.Comment) {
	if h.log != nil {
		h.log.Info(name, "tenant", tenant.String(), "document", c.DocumentID.String(), "comment", c.ID.String(),
			"by", editorOf(r), "mentions", len(c.Mentions))
	}
}

func (h *Handlers) listComments(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.commentsTenant(w, r)
	if !ok {
		return
	}
	id, ok := docID(w, r)
	if !ok {
		return
	}
	if _, err := h.store.Get(r.Context(), tid, id); err != nil {
		h.writeErr(w, err)
		return
	}
	cs, err := h.comments.List(r.Context(), tid, id)
	if err != nil {
		h.writeCommentErr(w, err)
		return
	}
	names, err := h.members(r, tid)
	if err != nil {
		h.writeCommentErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"comments": views(cs, names)})
}

// add stores a comment or reply after checking every mention is a member.
func (h *Handlers) add(w http.ResponseWriter, r *http.Request, tid uuid.UUID, in comments.New, event string) {
	names, err := h.members(r, tid)
	if err != nil {
		h.writeCommentErr(w, err)
		return
	}
	for _, m := range in.Mentions {
		if _, ok := names[m]; !ok {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
				"code": "unknown_member", "error": "Only members of this project can be mentioned", "id": m,
			})
			return
		}
	}
	in.Author = editorOf(r)
	c, err := h.comments.Add(r.Context(), tid, in)
	if err != nil {
		h.writeCommentErr(w, err)
		return
	}
	h.commentEvent(r, event, tid, c)
	writeJSON(w, http.StatusCreated, views([]comments.Comment{c}, names)[0])
}

func (h *Handlers) addComment(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.commentsTenant(w, r)
	if !ok {
		return
	}
	id, ok := docID(w, r)
	if !ok {
		return
	}
	var in commentInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if _, err := h.store.Get(r.Context(), tid, id); err != nil {
		h.writeErr(w, err)
		return
	}
	h.add(w, r, tid, comments.New{DocumentID: id, ComponentKey: in.ComponentKey, Text: in.Text, Mentions: in.Mentions}, "comment.created")
}

// commentID reads {commentId} and loads the comment.
func (h *Handlers) commentID(w http.ResponseWriter, r *http.Request) (uuid.UUID, comments.Comment, bool) {
	tid, ok := h.commentsTenant(w, r)
	if !ok {
		return uuid.Nil, comments.Comment{}, false
	}
	id, err := uuid.Parse(r.PathValue("commentId"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errBody("invalid id"))
		return uuid.Nil, comments.Comment{}, false
	}
	c, err := h.comments.Get(r.Context(), tid, id)
	if err != nil {
		h.writeCommentErr(w, err)
		return uuid.Nil, comments.Comment{}, false
	}
	return tid, c, true
}

func (h *Handlers) replyComment(w http.ResponseWriter, r *http.Request) {
	tid, parent, ok := h.commentID(w, r)
	if !ok {
		return
	}
	var in commentInput
	if !decodeJSON(w, r, &in) {
		return
	}
	h.add(w, r, tid, comments.New{DocumentID: parent.DocumentID, ParentID: &parent.ID, Text: in.Text, Mentions: in.Mentions}, "comment.replied")
}

// resolveComment resolves or reopens: an Editor and up, or the author.
func (h *Handlers) resolveComment(resolved bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tid, c, ok := h.commentID(w, r)
		if !ok {
			return
		}
		actor, _ := auth.ActorFromContext(r.Context())
		if !actor.Role.AtLeast(auth.RoleEditor) && c.Author != editorOf(r) {
			writeJSON(w, http.StatusForbidden, errBody("only an editor or the comment's author can do this"))
			return
		}
		c, err := h.comments.SetResolved(r.Context(), tid, c.ID, resolved, editorOf(r))
		if err != nil {
			h.writeCommentErr(w, err)
			return
		}
		event := "comment.reopened"
		if resolved {
			event = "comment.resolved"
		}
		h.commentEvent(r, event, tid, c)
		names, _ := h.members(r, tid)
		writeJSON(w, http.StatusOK, views([]comments.Comment{c}, names)[0])
	}
}

// myMentions is the comments that mention the signed-in person (Activity ›
// Mentions). A request without a user record has none.
func (h *Handlers) myMentions(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.commentsTenant(w, r)
	if !ok {
		return
	}
	actor, _ := auth.ActorFromContext(r.Context())
	if actor.UserID == uuid.Nil {
		writeJSON(w, http.StatusOK, map[string]any{"comments": []commentView{}})
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	cs, err := h.comments.Mentioning(r.Context(), tid, actor.UserID, limit)
	if err != nil {
		h.writeCommentErr(w, err)
		return
	}
	names, err := h.members(r, tid)
	if err != nil {
		h.writeCommentErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"comments": views(cs, names)})
}

// listMembers is who can be mentioned: the project's active members, by id
// and name only (no address, no role).
func (h *Handlers) listMembers(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.tenant(w, r)
	if !ok {
		return
	}
	names, err := h.members(r, tid)
	if err != nil {
		h.writeCommentErr(w, err)
		return
	}
	out := make([]person, 0, len(names))
	for id, n := range names {
		out = append(out, person{ID: id, Name: n})
	}
	sortPeople(out)
	writeJSON(w, http.StatusOK, map[string]any{"members": out})
}

func sortPeople(ps []person) {
	slices.SortFunc(ps, func(a, b person) int {
		if c := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); c != 0 {
			return c
		}
		return strings.Compare(a.ID.String(), b.ID.String())
	})
}
