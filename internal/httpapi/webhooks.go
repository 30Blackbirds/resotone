package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/webhooks"
)

// webhookTenant resolves the tenant from the verified actor and refuses when
// the resource is not wired. It writes the refusal itself.
func (h *Handlers) webhookTenant(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	tenant, ok := h.tenant(w, r)
	if !ok {
		return uuid.Nil, false
	}
	if h.webhooks == nil {
		writeJSON(w, http.StatusNotImplemented, errBody("webhooks not configured"))
		return uuid.Nil, false
	}
	return tenant, true
}

func (h *Handlers) webhookTarget(w http.ResponseWriter, r *http.Request) (tenant, id uuid.UUID, ok bool) {
	tenant, ok = h.webhookTenant(w, r)
	if !ok {
		return uuid.Nil, uuid.Nil, false
	}
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errBody("invalid webhook id"))
		return uuid.Nil, uuid.Nil, false
	}
	return tenant, id, true
}

// webhookError maps the service's answers; anything else is a 500 that says
// nothing. An ErrInvalid message is written for the caller and holds no value
// the caller sent as a secret.
func (h *Handlers) webhookError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, webhooks.ErrNotFound):
		writeJSON(w, http.StatusNotFound, errBody("no such webhook"))
	case errors.Is(err, webhooks.ErrInvalid):
		writeJSON(w, http.StatusBadRequest, errBody(strings.TrimPrefix(err.Error(), webhooks.ErrInvalid.Error()+": ")))
	case errors.Is(err, webhooks.ErrTooMany):
		writeJSON(w, http.StatusConflict, errBody("this tenant has the maximum number of webhooks"))
	case errors.Is(err, webhooks.ErrNoKey):
		writeJSON(w, http.StatusConflict, errBody("the server has no RESONANS_WEBHOOK_KEY, so it cannot store a secret or a header value"))
	default:
		if h.log != nil {
			h.log.Error("webhooks_api_failed", "path", r.URL.Path, "err", err)
		}
		writeJSON(w, http.StatusInternalServerError, errBody("internal error"))
	}
}

// auditWebhook records who changed which target. Ids only: a target's URL can
// carry a token, so it is never logged.
func (h *Handlers) auditWebhook(r *http.Request, event string, target uuid.UUID) {
	if h.log == nil {
		return
	}
	actor, _ := auth.ActorFromContext(r.Context())
	h.log.Info(event, "tenant", actor.Tenant, "by", actor.UserID.String(), "webhook", target.String())
}

func (h *Handlers) listWebhooks(w http.ResponseWriter, r *http.Request) {
	tenant, ok := h.webhookTenant(w, r)
	if !ok {
		return
	}
	list, err := h.webhooks.List(r.Context(), tenant)
	if err != nil {
		h.webhookError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"webhooks":        list,
		"events":          webhooks.Events,
		"canStoreSecrets": h.webhooks.CanStoreSecrets(),
		"maxWebhooks":     webhooks.MaxTargets,
	})
}

func (h *Handlers) getWebhook(w http.ResponseWriter, r *http.Request) {
	tenant, id, ok := h.webhookTarget(w, r)
	if !ok {
		return
	}
	t, err := h.webhooks.Get(r.Context(), tenant, id)
	if err != nil {
		h.webhookError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, t)
}

func (h *Handlers) createWebhook(w http.ResponseWriter, r *http.Request) {
	tenant, ok := h.webhookTenant(w, r)
	if !ok {
		return
	}
	var in webhooks.Input
	if !decodeJSON(w, r, &in) {
		return
	}
	t, err := h.webhooks.Create(r.Context(), tenant, in)
	if err != nil {
		h.webhookError(w, r, err)
		return
	}
	h.auditWebhook(r, "webhook_created", t.ID)
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, t)
}

func (h *Handlers) updateWebhook(w http.ResponseWriter, r *http.Request) {
	tenant, id, ok := h.webhookTarget(w, r)
	if !ok {
		return
	}
	var in webhooks.Input
	if !decodeJSON(w, r, &in) {
		return
	}
	t, err := h.webhooks.Update(r.Context(), tenant, id, in)
	if err != nil {
		h.webhookError(w, r, err)
		return
	}
	h.auditWebhook(r, "webhook_updated", id)
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, t)
}

func (h *Handlers) deleteWebhook(w http.ResponseWriter, r *http.Request) {
	tenant, id, ok := h.webhookTarget(w, r)
	if !ok {
		return
	}
	if err := h.webhooks.Delete(r.Context(), tenant, id); err != nil {
		h.webhookError(w, r, err)
		return
	}
	h.auditWebhook(r, "webhook_deleted", id)
	w.WriteHeader(http.StatusNoContent)
}
