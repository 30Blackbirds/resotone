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
	"github.com/30blackbirds/resotone/internal/ratelimit"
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
	case errors.Is(err, webhooks.ErrNotBuildHook):
		writeJSON(w, http.StatusConflict, codedErr("not_build_hook", "only a build hook can be run"))
	case errors.Is(err, webhooks.ErrNotSigned):
		writeJSON(w, http.StatusConflict, codedErr("not_signed", "a build hook has no secret"))
	case errors.Is(err, webhooks.ErrDisabled):
		writeJSON(w, http.StatusConflict, codedErr("disabled", "This webhook is off"))
	case errors.Is(err, webhooks.ErrNothingFailed):
		writeJSON(w, http.StatusConflict, codedErr("nothing_failed", "The last call did not fail, or is being tried again"))
	case errors.Is(err, webhooks.ErrTooSoon):
		w.Header().Set("Retry-After", ratelimit.RetryAfter(webhooks.ManualEvery))
		writeJSON(w, http.StatusTooManyRequests, codedErr("too_soon", "A call was sent a moment ago. Wait a little"))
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

// testWebhook queues a test event for one target.
func (h *Handlers) testWebhook(w http.ResponseWriter, r *http.Request) {
	h.callWebhook(w, r, "webhook_test_sent", func(tenant, id uuid.UUID) (webhooks.Delivery, error) {
		return h.webhooks.SendTest(r.Context(), tenant, id, editorOf(r))
	})
}

// webhookStatus is the list for somebody who may start a build: no address,
// nothing of a secret and no error text.
func (h *Handlers) webhookStatus(w http.ResponseWriter, r *http.Request) {
	tenant, ok := h.webhookTenant(w, r)
	if !ok || !h.buildStarter(w, r) {
		return
	}
	list, err := h.webhooks.List(r.Context(), tenant)
	if err != nil {
		h.webhookError(w, r, err)
		return
	}
	out := make([]webhooks.Status, 0, len(list))
	for i := range list {
		out = append(out, list[i].Status())
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"webhooks": out})
}

// managesWebhooks reports whether the caller sees all there is of a webhook.
func managesWebhooks(r *http.Request) bool {
	actor, _ := auth.ActorFromContext(r.Context())
	return actor.Role >= auth.RoleDeveloper
}

// buildStarter refuses an API key: it can have the role of a Publisher, and
// starting a build is for people. It writes the refusal itself.
func (h *Handlers) buildStarter(w http.ResponseWriter, r *http.Request) bool {
	actor, _ := auth.ActorFromContext(r.Context())
	if actor.UserID == uuid.Nil && !managesWebhooks(r) {
		writeJSON(w, http.StatusForbidden, errBody("requires a signed-in person"))
		return false
	}
	return true
}

// runWebhook starts a build by hand. The log row it answers with holds what a
// receiver said, so a Publisher gets only that it was taken.
func (h *Handlers) runWebhook(w http.ResponseWriter, r *http.Request) {
	if !h.buildStarter(w, r) {
		return
	}
	h.callWebhook(w, r, "webhook_run", func(tenant, id uuid.UUID) (webhooks.Delivery, error) {
		return h.webhooks.Run(r.Context(), tenant, id, editorOf(r))
	})
}

// retryWebhook sends the last call again when it failed.
func (h *Handlers) retryWebhook(w http.ResponseWriter, r *http.Request) {
	h.callWebhook(w, r, "webhook_retried", func(tenant, id uuid.UUID) (webhooks.Delivery, error) {
		return h.webhooks.Retry(r.Context(), tenant, id)
	})
}

// callWebhook answers a call somebody asked for by hand. 202: it is sent by the
// dispatcher like any other, and the answer is its row of the delivery log,
// where the outcome appears.
func (h *Handlers) callWebhook(w http.ResponseWriter, r *http.Request, event string, call func(tenant, id uuid.UUID) (webhooks.Delivery, error)) {
	tenant, id, ok := h.webhookTarget(w, r)
	if !ok {
		return
	}
	d, err := call(tenant, id)
	if err != nil {
		h.webhookError(w, r, err)
		return
	}
	h.auditWebhook(r, event, id)
	w.Header().Set("Cache-Control", "no-store")
	if !managesWebhooks(r) {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	writeJSON(w, http.StatusAccepted, d)
}

// renewWebhookSecret makes a new signing secret; this answer is the only one
// that holds it.
func (h *Handlers) renewWebhookSecret(w http.ResponseWriter, r *http.Request) {
	tenant, id, ok := h.webhookTarget(w, r)
	if !ok {
		return
	}
	t, err := h.webhooks.RenewSecret(r.Context(), tenant, id)
	if err != nil {
		h.webhookError(w, r, err)
		return
	}
	h.auditWebhook(r, "webhook_secret_renewed", id)
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, t)
}

// siteBuilds lists which changes start a build of the site. Everybody in the
// project may know that; the hooks themselves are for those who manage them.
func (h *Handlers) siteBuilds(w http.ResponseWriter, r *http.Request) {
	tenant, ok := h.webhookTenant(w, r)
	if !ok {
		return
	}
	builds, err := h.webhooks.Builds(r.Context(), tenant)
	if err != nil {
		h.webhookError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"builds": builds})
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
		c := changeUnder(func(uuid.UUID) *schema.Registry { return reg }, h.defaultLocale)
		c.Editor, c.Person = editorOf(r), keyOwner(r)
		ctx := content.WithChange(r.Context(), c)
		next(w, r.WithContext(ctx))
	}
}

// changeUnder is a change of documents whose content model is model's answer
// for their project; nil is no model.
func changeUnder(model func(project uuid.UUID) *schema.Registry, defaultLocale string) content.Change {
	return content.Change{
		Locales: func(d content.Document) []string { return documentLocales(model(d.TenantID), d) },
		Subject: func(d content.Document) content.Subject { return subjectOf(model(d.TenantID), d, defaultLocale) },
	}
}

// subjectOf is what Activity calls d: a global component's document by the
// component's name, a page by its title field, and while that is empty by its
// own title. A translated title is read in the installation's language, else in
// the first it has: the project's own is in its settings, and reading those here
// would take a second connection inside the change's transaction. The feed shows
// a page that exists by the title it has now.
func subjectOf(reg *schema.Registry, d content.Document, defaultLocale string) content.Subject {
	s := content.Subject{Title: d.Title}
	if reg == nil {
		return s
	}
	for _, c := range reg.Components() {
		if c.Name == d.Type && c.Kind == schema.KindGlobal {
			return content.Subject{Title: c.Name, Global: c.ID}
		}
	}
	dt, _ := reg.DocType(d.Type)
	f, ok := schema.MarkedTitle(dt.Fields)
	if !ok {
		return s
	}
	for _, locale := range append([]string{defaultLocale}, documentLocales(reg, d)...) {
		if shown := titleOf(f, d.Body, locale); shown != "" {
			s.Title = shown
			break
		}
	}
	return s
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
