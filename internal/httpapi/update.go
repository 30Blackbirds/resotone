package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/schema"
)

// updateAttempts is how often an edit that named no version is applied again
// when another write lands between its read and its write.
const updateAttempts = 4

// isPublisher reports whether the caller may change what visitors see.
func isPublisher(r *http.Request) bool {
	actor, _ := auth.ActorFromContext(r.Context())
	return actor.Role.AtLeast(auth.RolePublisher)
}

// applyUpdate is the write behind PUT and PATCH on a document. build turns the
// stored document into the change, or answers the request and returns false.
//
// A published document serves the change at once, so it takes a Publisher and
// the rules Publish checks. The write happens only if the document is still the
// one those decisions were made on: a change in between is a 409 when the
// caller named a version, and otherwise the edit starts over from the newer
// document.
func (h *Handlers) applyUpdate(w http.ResponseWriter, r *http.Request, tid, id uuid.UUID, ifVersion *int, build func(existing content.Document) (content.UpdateInput, bool)) {
	publisher := isPublisher(r)
	for attempt := 1; ; attempt++ {
		existing, err := h.store.Get(r.Context(), tid, id)
		switch {
		case err != nil:
		case existing.IsDeleted():
			err = content.ErrDeleted
		case ifVersion != nil && *ifVersion != existing.Version:
			err = content.ErrVersionConflict
		case existing.Status == content.StatusPublished && !publisher:
			err = content.ErrPublished
		}
		if err != nil {
			h.writeErr(w, err)
			return
		}
		in, ok := build(existing)
		if !ok || (existing.Status == content.StatusPublished && h.liveEditRefused(w, r, tid, existing, in)) {
			return
		}
		in.IfVersion, in.DraftOnly = &existing.Version, !publisher
		d, err := h.store.Update(r.Context(), tid, id, in)
		if errors.Is(err, content.ErrVersionConflict) && ifVersion == nil && attempt < updateAttempts {
			continue
		}
		if err != nil {
			h.writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, d)
		return
	}
}

// liveEditRefused answers 422, as Publish does, when in would leave a published
// document breaking a rule.
func (h *Handlers) liveEditRefused(w http.ResponseWriter, r *http.Request, tid uuid.UUID, existing content.Document, in content.UpdateInput) bool {
	if in.Type == nil && in.Body == nil {
		return false // a title or tags: nothing a rule reads
	}
	docType, body := existing.Type, existing.Body
	if in.Type != nil {
		docType = *in.Type
	}
	if in.Body != nil {
		body = *in.Body
	}
	problems, err := h.problems(r.Context(), tid, docType, body)
	if err != nil {
		h.writeErr(w, err)
		return true
	}
	if !schema.Blocks(problems) {
		return false
	}
	writeJSON(w, http.StatusUnprocessableEntity, ruleBroken(problems))
	return true
}

// checkedBody is raw as it may be stored in existing: valid for the document's
// type and normalized. Anything else is answered here.
func (h *Handlers) checkedBody(w http.ResponseWriter, r *http.Request, tid uuid.UUID, existing content.Document, raw json.RawMessage) (*json.RawMessage, bool) {
	if !h.validateBody(w, r, existing.Type, raw) {
		return nil, false
	}
	clean, ok := h.normalizeBody(w, r, existing.Type, raw)
	if !ok || h.altRefused(w, r, tid, existing.Type, existing.Body, clean) {
		return nil, false
	}
	return &clean, true
}
