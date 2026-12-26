package httpapi

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/observability"
	"github.com/30blackbirds/resotone/internal/users"
)

// API keys: credentials for non-interactive clients, with a role in this API or
// read-only access to the delivery API. The three routes are for
// administrators, and a key can never be one (auth.serveAPIKey), so a key can
// neither list keys nor make another.

func (h *Handlers) keyStore(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	tenant, ok := h.tenant(w, r)
	if !ok {
		return uuid.Nil, false
	}
	if h.keys == nil {
		writeJSON(w, http.StatusNotImplemented, errBody("API keys are not configured"))
		return uuid.Nil, false
	}
	return tenant, true
}

func (h *Handlers) keyError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, users.ErrKeyNotFound):
		writeJSON(w, http.StatusNotFound, errBody("no such API key"))
	case errors.Is(err, users.ErrKeyNameTaken):
		writeJSON(w, http.StatusConflict, map[string]string{"error": "a key with this name already exists", "code": "name_taken"})
	case errors.Is(err, users.ErrTooManyKeys):
		writeJSON(w, http.StatusConflict, map[string]string{
			"error": strings.TrimPrefix(err.Error(), users.ErrTooManyKeys.Error()+": "), "code": "too_many_keys",
		})
	case errors.Is(err, users.ErrKeyInvalid):
		// The store's own text after its sentinel: it names the field.
		writeJSON(w, http.StatusBadRequest, errBody(strings.TrimPrefix(err.Error(), users.ErrKeyInvalid.Error()+": ")))
	default:
		if h.log != nil {
			h.log.Error("api_keys_failed", "path", r.URL.Path, "err", err)
		}
		writeJSON(w, http.StatusInternalServerError, errBody("internal error"))
	}
}

// auditKey records who created or revoked which key: ids and the role or
// access, never the key and never its name (a name is free text an
// administrator typed).
func (h *Handlers) auditKey(r *http.Request, event string, key users.APIKey) {
	if h.log == nil {
		return
	}
	actor, _ := auth.ActorFromContext(r.Context())
	h.log.Info(event, "tenant", actor.Tenant, "by", actor.UserID.String(), "key", key.ID.String(), "role", key.Role, "access", string(key.Access))
}

// keyAccess is the one label a key is counted under.
func keyAccess(key users.APIKey) string {
	if key.Access != "" {
		return string(key.Access)
	}
	return key.Role
}

func (h *Handlers) listAPIKeys(w http.ResponseWriter, r *http.Request) {
	tenant, ok := h.keyStore(w, r)
	if !ok {
		return
	}
	list, err := h.keys.ListKeys(r.Context(), tenant)
	if err != nil {
		h.keyError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"apiKeys": list})
}

// createAPIKey answers with the key itself, once. It is not stored, so this
// response is the only place it ever appears; it is marked no-store, and the
// audit line carries the key's id and role, never the key.
func (h *Handlers) createAPIKey(w http.ResponseWriter, r *http.Request) {
	tenant, ok := h.keyStore(w, r)
	if !ok {
		return
	}
	var in struct {
		Name      string              `json:"name"`
		Role      string              `json:"role"`
		Access    auth.DeliveryAccess `json:"access"`
		ExpiresAt *time.Time          `json:"expiresAt"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	role, known := auth.ParseRole(in.Role)
	if !known && (in.Role != "" || in.Access == "") {
		writeJSON(w, http.StatusBadRequest, errBody("role must be viewer, editor or publisher; a delivery key has access published or preview instead"))
		return
	}
	actor, _ := auth.ActorFromContext(r.Context())
	key, secret, err := h.keys.CreateKey(r.Context(), tenant, users.NewAPIKey{
		Name: in.Name, Role: role, Access: in.Access, ExpiresAt: in.ExpiresAt, CreatedBy: actor.UserID,
	})
	if err != nil {
		h.keyError(w, r, err)
		return
	}
	h.auditKey(r, "api_key_created", key)
	observability.APIKeyCreated(r.Context(), keyAccess(key))
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, struct {
		users.APIKey
		Key string `json:"key"`
	}{key, secret})
}

func (h *Handlers) revokeAPIKey(w http.ResponseWriter, r *http.Request) {
	tenant, ok := h.keyStore(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errBody("invalid API key id"))
		return
	}
	key, err := h.keys.RevokeKey(r.Context(), tenant, id)
	if err != nil {
		h.keyError(w, r, err)
		return
	}
	h.auditKey(r, "api_key_revoked", key)
	observability.APIKeyRevoked(r.Context(), keyAccess(key))
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, key)
}
