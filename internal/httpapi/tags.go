package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/tags"
)

// tagRoutes are the routes of the project's tags (US-R259, US-R260,
// US-R264): everyone in the project reads them, only an admin changes them.
// Putting tags on a document is the document's own update (editor).
func (h *Handlers) tagRoutes(viewer, admin authRole) []Route {
	return []Route{
		{"GET /api/v1/tags", viewer, h.listTags},
		{"POST /api/v1/tags", admin, h.createTag},
		{"PATCH /api/v1/tags/{tag}", admin, h.updateTag},
		{"DELETE /api/v1/tags/{tag}", admin, h.deleteTag},
	}
}

func (h *Handlers) withTags(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	tid, ok := h.tenant(w, r)
	if ok && h.tags == nil {
		writeJSON(w, http.StatusNotImplemented, errBody("tags are not configured"))
		return uuid.Nil, false
	}
	return tid, ok
}

func (h *Handlers) tagErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, tags.ErrNotFound):
		writeJSON(w, http.StatusNotFound, errBody("not found"))
	case errors.Is(err, tags.ErrConflict):
		writeJSON(w, http.StatusConflict, errBody("a tag with this name already exists"))
	case errors.Is(err, tags.ErrInvalid):
		writeJSON(w, http.StatusUnprocessableEntity, errBody(err.Error()))
	default:
		h.internalErr(w, "tags_error", err)
	}
}

func (h *Handlers) listTags(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.withTags(w, r)
	if !ok {
		return
	}
	out, err := h.tags.List(r.Context(), tid)
	if err != nil {
		h.tagErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tags": out})
}

func (h *Handlers) createTag(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.withTags(w, r)
	if !ok {
		return
	}
	var in tags.NewTag
	if !decodeJSON(w, r, &in) {
		return
	}
	t, err := h.tags.Create(r.Context(), tid, in)
	if err != nil {
		h.tagErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, t)
}

func (h *Handlers) updateTag(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.withTags(w, r)
	if !ok {
		return
	}
	var p tags.Patch
	if !decodeJSON(w, r, &p) {
		return
	}
	t, err := h.tags.Update(r.Context(), tid, r.PathValue("tag"), p)
	if err != nil {
		h.tagErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (h *Handlers) deleteTag(w http.ResponseWriter, r *http.Request) {
	tid, ok := h.withTags(w, r)
	if !ok {
		return
	}
	n, err := h.tags.Delete(r.Context(), tid, r.PathValue("tag"))
	if err != nil {
		h.tagErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"removedFrom": n})
}

// checkDocumentTags answers 422 naming the tags the project does not have, so
// a document save says which tag was deleted meanwhile (US-R261). The store
// holds the same rule against a race between this check and the write.
func (h *Handlers) checkDocumentTags(w http.ResponseWriter, r *http.Request, tid uuid.UUID, names *[]string) bool {
	if names == nil || h.tags == nil {
		return true
	}
	missing, err := h.tags.Missing(r.Context(), tid, *names)
	if err != nil {
		h.tagErr(w, err)
		return false
	}
	if len(missing) > 0 {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"error": "unknown tag: " + strings.Join(missing, ", "), "tags": missing,
		})
		return false
	}
	return true
}
