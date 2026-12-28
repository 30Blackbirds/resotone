package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/schema"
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
	case errors.Is(err, webhooks.ErrTestPending):
		writeJSON(w, http.StatusConflict, errBody("a test event for this webhook is still waiting to be sent; see its delivery log"))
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

// listWebhookDeliveries is the delivery log of one target, newest first.
func (h *Handlers) listWebhookDeliveries(w http.ResponseWriter, r *http.Request) {
	tenant, id, ok := h.webhookTarget(w, r)
	if !ok {
		return
	}
	limit := 50
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > webhooks.MaxLog {
			writeJSON(w, http.StatusBadRequest, errBody("limit must be 1 to "+strconv.Itoa(webhooks.MaxLog)))
			return
		}
		limit = n
	}
	list, err := h.webhooks.Log(r.Context(), tenant, id, limit)
	if err != nil {
		h.webhookError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"deliveries": list})
}

// testWebhook queues a test event for one target. 202: it is sent by the
// dispatcher like any other event, and the answer is its row of the delivery
// log, where the outcome appears.
func (h *Handlers) testWebhook(w http.ResponseWriter, r *http.Request) {
	tenant, id, ok := h.webhookTarget(w, r)
	if !ok {
		return
	}
	d, err := h.webhooks.SendTest(r.Context(), tenant, id, editorOf(r))
	if err != nil {
		h.webhookError(w, r, err)
		return
	}
	h.auditWebhook(r, "webhook_test_sent", id)
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusAccepted, d)
}

// editorOf is who makes the request, as an event names them: Resotone's user
// id, or the token's subject where there is no user record. Never a name or an
// email.
func editorOf(r *http.Request) string {
	actor, _ := auth.ActorFromContext(r.Context())
	if actor.UserID != uuid.Nil {
		return actor.UserID.String()
	}
	return actor.Sub
}

// keyOwner is the person who made the API key of this request, "" without one.
func keyOwner(r *http.Request) string {
	if actor, _ := auth.ActorFromContext(r.Context()); actor.KeyOwner != uuid.Nil {
		return actor.KeyOwner.String()
	}
	return ""
}

// withChange tells the store who makes the writes of this request and how to
// read a document's languages, for the events it records. The editor is
// Resotone's user id, or the token's subject where there is no user record:
// never a name or an email.
func (h *Handlers) withChange(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			next(w, r)
			return
		}
		reg := schema.FromContext(r.Context())
		ctx := content.WithChange(r.Context(), content.Change{
			Editor:  editorOf(r),
			Person:  keyOwner(r),
			Locales: func(d content.Document) []string { return documentLocales(reg, d) },
		})
		next(w, r.WithContext(ctx))
	}
}

// documentLocales lists the languages d has text in: the keys of its
// translated fields, in its blocks and list items too, sorted.
func documentLocales(reg *schema.Registry, d content.Document) []string {
	out := []string{}
	if reg == nil {
		return out
	}
	dt, ok := reg.DocType(d.Type)
	if !ok {
		return out
	}
	var body map[string]any
	if err := json.Unmarshal(d.Body, &body); err != nil {
		return out
	}
	seen := map[string]bool{}
	collectLocales(reg, dt.Fields, body, seen, 0)
	for l := range seen {
		out = append(out, l)
	}
	slices.Sort(out)
	return out
}

func collectLocales(reg *schema.Registry, fields []schema.Field, obj map[string]any, seen map[string]bool, depth int) {
	if depth > 8 {
		return
	}
	for _, f := range fields {
		v, ok := obj[f.Name]
		if !ok || v == nil {
			continue
		}
		if f.I18n {
			if m, ok := v.(map[string]any); ok {
				for locale, text := range m {
					if text != nil && text != "" {
						seen[locale] = true
					}
				}
			}
			continue
		}
		items, ok := v.([]any)
		if !ok {
			continue
		}
		for _, item := range items {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			switch {
			case f.Type == schema.TypeBlocks:
				name, _ := m["_type"].(string)
				if blk, ok := reg.Block(name); ok {
					collectLocales(reg, blk.Fields, m, seen, depth+1)
				}
			case len(f.Of) > 0:
				collectLocales(reg, f.Of, m, seen, depth+1)
			}
		}
	}
}
