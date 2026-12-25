package delivery

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/content"
)

// mayPreview reports whether the caller holds a preview key: the only
// credential that reads drafts by asking for them.
func mayPreview(r *http.Request) bool {
	actor, _ := auth.ActorFromContext(r.Context())
	return actor.Delivery == auth.DeliveryPreview
}

// wantsDraft reads ?draft. Only a preview key is given a draft; anyone else who
// asks gets the published version. ok is false when the refusal of a value that
// is neither true nor false has been written.
func wantsDraft(w http.ResponseWriter, r *http.Request) (draft, ok bool) {
	v := r.URL.Query().Get("draft")
	if v == "" || !mayPreview(r) {
		return false, true
	}
	draft, err := strconv.ParseBool(v)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errBody("draft must be true or false"))
		return false, false
	}
	return draft, true
}

// draftBySlug finds a draft at the address it will have, or at the address the
// document has now.
func (h *Handlers) draftBySlug(ctx context.Context, tid uuid.UUID, typ, slug string) (content.Document, error) {
	d, err := h.store.GetBySlug(ctx, tid, typ, slug)
	if !errors.Is(err, content.ErrNotFound) {
		return d, err
	}
	if d, err = h.store.GetPublished(ctx, tid, typ, slug); err != nil {
		return content.Document{}, err
	}
	return h.store.GetDraft(ctx, tid, d.ID)
}

func (h *Handlers) draftByID(ctx context.Context, tid uuid.UUID, idStr string) (content.Document, error) {
	id, err := uuid.Parse(idStr)
	if err != nil {
		return content.Document{}, content.ErrNotFound
	}
	return h.store.GetDraft(ctx, tid, id)
}
