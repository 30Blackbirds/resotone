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
	"github.com/30blackbirds/resotone/internal/content"
)

// commentRoutes are the comment routes (US-R124, US-R128). A Viewer may
// comment and reply; resolving needs an Editor or the comment's author, editing
// the author, and deleting the author or an Admin.
func (h *Handlers) commentRoutes() []Route {
	const viewer = auth.RoleViewer
	return []Route{
		{"GET /api/v1/documents/{id}/comments", viewer, h.listComments},
		{"POST /api/v1/documents/{id}/comments", viewer, h.addComment},
		{"PATCH /api/v1/comments/{commentId}", viewer, h.editComment},
		{"DELETE /api/v1/comments/{commentId}", viewer, h.deleteComment},
		{"POST /api/v1/comments/{commentId}/replies", viewer, h.replyComment},
		{"POST /api/v1/comments/{commentId}/resolve", viewer, h.resolveComment(true)},
		{"POST /api/v1/comments/{commentId}/reopen", viewer, h.resolveComment(false)},
		{"GET /api/v1/comments/mentions", viewer, h.myMentions},
		{"GET /api/v1/activity/waiting", viewer, h.waiting},
		{"GET /api/v1/members", viewer, h.listMembers},
	}
}

// person is a project member as a comment shows them: an id and a name.
type person struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

// commentView is a comment with the current names of its author and of the
// members it mentions, looked up when it is read so an erased user's name leaves
// every comment with them. Someone who is no longer a member has no name in it.
type commentView struct {
	comments.Comment
	AuthorName   string               `json:"authorName"`
	MentionNames map[uuid.UUID]string `json:"mentionNames"`
}

// pageRef is the document a comment is on, as Activity names it.
type pageRef struct {
	ID    uuid.UUID `json:"id"`
	Type  string    `json:"type"`
	Title string    `json:"title"`
}

// mentionView is a comment away from its page: in Activity.
type mentionView struct {
	commentView
	Document pageRef `json:"document"`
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

// member is a project member with the role that decides what they may do.
type member struct {
	name string
	role auth.Role
}

// people is the project's active members with a role, by id.
type people map[uuid.UUID]member

// name is the name of the person with this id, "" for anyone else: an API key,
// someone who left, or nobody.
func (p people) name(id string) string {
	u, err := uuid.Parse(id)
	if err != nil {
		return ""
	}
	return p[u].name
}

// people lists them. Without a user store there are none, so no mention can be
// accepted and nobody can be asked to review.
func (h *Handlers) people(r *http.Request, tenant uuid.UUID) (people, error) {
	out := people{}
	if h.userAdmin == nil {
		return out, nil
	}
	list, err := h.userAdmin.List(r.Context(), tenant)
	if err != nil {
		return nil, err
	}
	for _, u := range list {
		if u.Status == "active" && u.Role != "none" && u.ErasedAt == nil {
			role, _ := auth.ParseRole(u.Role)
			out[u.ID] = member{name: u.DisplayName, role: role}
		}
	}
	return out, nil
}

// members is their names, by id.
func (h *Handlers) members(r *http.Request, tenant uuid.UUID) (map[uuid.UUID]string, error) {
	ps, err := h.people(r, tenant)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]string, len(ps))
	for id, p := range ps {
		out[id] = p.name
	}
	return out, nil
}

// views adds each author's name.
func views(cs []comments.Comment, names map[uuid.UUID]string) []commentView {
	out := make([]commentView, len(cs))
	for i, c := range cs {
		out[i] = commentView{Comment: c, MentionNames: map[uuid.UUID]string{}}
		for _, m := range c.Mentions {
			if n, ok := names[m]; ok {
				out[i].MentionNames[m] = n
			}
		}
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

// mentionable is the project's members, after checking that everyone a comment
// mentions is one: in the list and in the text.
func (h *Handlers) mentionable(w http.ResponseWriter, r *http.Request, tid uuid.UUID, text string, mentions []uuid.UUID) (map[uuid.UUID]string, bool) {
	names, err := h.members(r, tid)
	if err != nil {
		h.writeCommentErr(w, err)
		return nil, false
	}
	for _, m := range slices.Concat(mentions, comments.MentionedIn(text)) {
		if _, ok := names[m]; !ok {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
				"code": "unknown_member", "error": "Only members of this project can be mentioned", "id": m,
			})
			return nil, false
		}
	}
	return names, true
}

// add stores a comment or reply.
func (h *Handlers) add(w http.ResponseWriter, r *http.Request, tid uuid.UUID, in comments.New, event string) {
	names, ok := h.mentionable(w, r, tid, in.Text, in.Mentions)
	if !ok {
		return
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

// wrote says whether the caller wrote a comment. A deleted comment has no
// author, and a caller without an id is nobody's author.
func wrote(r *http.Request, c comments.Comment) bool {
	by := editorOf(r)
	return by != "" && c.Author == by
}

// editComment replaces the text and mentions: the author's alone.
func (h *Handlers) editComment(w http.ResponseWriter, r *http.Request) {
	tid, c, ok := h.commentID(w, r)
	if !ok {
		return
	}
	if !wrote(r, c) {
		writeJSON(w, http.StatusForbidden, errBody("only the comment's author can edit it"))
		return
	}
	var in commentInput
	if !decodeJSON(w, r, &in) {
		return
	}
	names, ok := h.mentionable(w, r, tid, in.Text, in.Mentions)
	if !ok {
		return
	}
	c, err := h.comments.Edit(r.Context(), tid, c.ID, comments.Edit{Text: in.Text, Mentions: in.Mentions})
	if err != nil {
		h.writeCommentErr(w, err)
		return
	}
	h.commentEvent(r, "comment.edited", tid, c)
	writeJSON(w, http.StatusOK, views([]comments.Comment{c}, names)[0])
}

// deleteComment deletes a comment: the author's own, or any for an Admin.
func (h *Handlers) deleteComment(w http.ResponseWriter, r *http.Request) {
	tid, c, ok := h.commentID(w, r)
	if !ok {
		return
	}
	actor, _ := auth.ActorFromContext(r.Context())
	if !actor.Role.AtLeast(auth.RoleAdmin) && !wrote(r, c) {
		writeJSON(w, http.StatusForbidden, errBody("only the comment's author or an administrator can delete it"))
		return
	}
	if err := h.comments.Delete(r.Context(), tid, c.ID); err != nil {
		h.writeCommentErr(w, err)
		return
	}
	h.commentEvent(r, "comment.deleted", tid, c)
	w.WriteHeader(http.StatusNoContent)
}

// resolveComment resolves or reopens: an Editor and up, or the author.
func (h *Handlers) resolveComment(resolved bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tid, c, ok := h.commentID(w, r)
		if !ok {
			return
		}
		actor, _ := auth.ActorFromContext(r.Context())
		if !actor.Role.AtLeast(auth.RoleEditor) && !wrote(r, c) {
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

// onPages adds the page to comments that are shown away from it. A comment
// whose page went to the bin since it was read is left out.
func (h *Handlers) onPages(r *http.Request, tid uuid.UUID, cs []comments.Comment) ([]mentionView, error) {
	out := []mentionView{}
	if len(cs) == 0 {
		return out, nil
	}
	names, err := h.members(r, tid)
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, len(cs))
	for i, c := range cs {
		ids[i] = c.DocumentID
	}
	items, err := h.titledTree(r.Context(), tid, content.TreeFilter{IDs: ids})
	if err != nil {
		return nil, err
	}
	pages := map[uuid.UUID]pageRef{}
	for _, it := range items {
		pages[it.ID] = pageRef{ID: it.ID, Type: it.Type, Title: it.Title}
	}
	for _, v := range views(cs, names) {
		if p, ok := pages[v.DocumentID]; ok {
			out = append(out, mentionView{commentView: v, Document: p})
		}
	}
	return out, nil
}

// me is the tenant and the signed-in person of an Activity route. A request
// without a user record, such as an API key's, is nobody: uuid.Nil.
func (h *Handlers) me(w http.ResponseWriter, r *http.Request) (tid, user uuid.UUID, ok bool) {
	tid, ok = h.commentsTenant(w, r)
	if ok && h.editorial == nil {
		writeJSON(w, http.StatusNotImplemented, errBody("the editor is not available with this store"))
		return tid, uuid.Nil, false
	}
	actor, _ := auth.ActorFromContext(r.Context())
	return tid, actor.UserID, ok
}

// myMentions is the comments that mention the signed-in person (Activity ›
// Mentions).
func (h *Handlers) myMentions(w http.ResponseWriter, r *http.Request) {
	tid, user, ok := h.me(w, r)
	if !ok {
		return
	}
	var cs []comments.Comment
	if user != uuid.Nil {
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		var err error
		if cs, err = h.comments.Mentioning(r.Context(), tid, user, limit); err != nil {
			h.writeCommentErr(w, err)
			return
		}
	}
	out, err := h.onPages(r, tid, cs)
	if err != nil {
		h.writeCommentErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"comments": out})
}

// waitingComments is the comments that wait for the signed-in person: how many,
// and the one that has waited longest.
type waitingComments struct {
	Count int          `json:"count"`
	First *mentionView `json:"first,omitempty"`
}

// waiting is what waits for the signed-in person (Activity › Waiting, US-R344).
func (h *Handlers) waiting(w http.ResponseWriter, r *http.Request) {
	tid, user, ok := h.me(w, r)
	if !ok {
		return
	}
	var out waitingComments
	var toReview, sentBack waitingPages
	if user != uuid.Nil {
		found, err := h.comments.Waiting(r.Context(), tid, user)
		if err != nil {
			h.writeCommentErr(w, err)
			return
		}
		if found.First != nil {
			first, err := h.onPages(r, tid, []comments.Comment{*found.First})
			if err != nil {
				h.writeCommentErr(w, err)
				return
			}
			if len(first) > 0 {
				out = waitingComments{Count: found.Count, First: &first[0]}
			}
		}
		if toReview, sentBack, err = h.waitingReviews(r, tid, user); err != nil {
			h.writeErr(w, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"comments": out, "reviews": toReview, "sentBack": sentBack})
}

// listMembers is who can be mentioned: the project's active members, by id
// and name only (no address, no role). ?review=true is who the caller can ask
// to review a page: everyone else who may approve one.
func (h *Handlers) listMembers(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.tenant(w, r)
	if !ok {
		return
	}
	members, err := h.people(r, tid)
	if err != nil {
		h.writeCommentErr(w, err)
		return
	}
	review := r.URL.Query().Get("review") == "true"
	out := make([]person, 0, len(members))
	for id, m := range members {
		if !review || (m.role.MayReview() && id.String() != editorOf(r)) {
			out = append(out, person{ID: id, Name: m.name})
		}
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
