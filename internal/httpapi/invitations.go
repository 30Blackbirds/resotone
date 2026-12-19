package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/users"
)

// Invitations: an administrator invites an email address with a role, and the
// person gets the role at their first login (ADR 0002). Resotone sends no mail;
// the administrator passes the editor's address on themselves.

func (h *Handlers) invitationStore(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	tenant, ok := h.tenant(w, r)
	if !ok {
		return uuid.Nil, false
	}
	if h.invitations == nil {
		writeJSON(w, http.StatusNotImplemented, errBody("invitations are not configured"))
		return uuid.Nil, false
	}
	return tenant, true
}

func (h *Handlers) invitationError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, users.ErrInvitationNotFound):
		writeJSON(w, http.StatusNotFound, errBody("no such invitation"))
	case errors.Is(err, users.ErrInvitationExists):
		writeJSON(w, http.StatusConflict, errBody("this address already has an open invitation"))
	case errors.Is(err, users.ErrAlreadyMember):
		writeJSON(w, http.StatusConflict, errBody("a member already has this address; change their role instead"))
	case errors.Is(err, users.ErrInvitationClosed):
		writeJSON(w, http.StatusConflict, errBody("this invitation was already accepted"))
	case errors.Is(err, users.ErrTooManyInvitations):
		writeJSON(w, http.StatusConflict, errBody("this tenant has the most open invitations it can hold; revoke one first"))
	case errors.Is(err, users.ErrInvitationInvalid):
		// The store's own text after its sentinel: it names the field.
		writeJSON(w, http.StatusBadRequest, errBody(strings.TrimPrefix(err.Error(), users.ErrInvitationInvalid.Error()+": ")))
	default:
		if h.log != nil {
			h.log.Error("invitations_failed", "path", r.URL.Path, "err", err)
		}
		writeJSON(w, http.StatusInternalServerError, errBody("internal error"))
	}
}

// auditInvitation records who invited or revoked: ids and the role, never the
// address.
func (h *Handlers) auditInvitation(r *http.Request, event string, in users.Invitation) {
	if h.log == nil {
		return
	}
	actor, _ := auth.ActorFromContext(r.Context())
	h.log.Info(event, "tenant", actor.Tenant, "by", actor.UserID.String(), "invitation", in.ID.String(), "role", in.Role)
}

func (h *Handlers) listInvitations(w http.ResponseWriter, r *http.Request) {
	tenant, ok := h.invitationStore(w, r)
	if !ok {
		return
	}
	list, err := h.invitations.ListInvitations(r.Context(), tenant)
	if err != nil {
		h.invitationError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"invitations": list})
}

func (h *Handlers) createInvitation(w http.ResponseWriter, r *http.Request) {
	tenant, ok := h.invitationStore(w, r)
	if !ok {
		return
	}
	var in struct {
		Email         string `json:"email"`
		Role          string `json:"role"`
		ExpiresInDays int    `json:"expiresInDays"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	role, known := auth.ParseRole(in.Role)
	if !known {
		writeJSON(w, http.StatusBadRequest, errBody("role must be one of viewer, editor, publisher, developer, admin"))
		return
	}
	actor, _ := auth.ActorFromContext(r.Context())
	inv, err := h.invitations.CreateInvitation(r.Context(), tenant, users.NewInvitation{
		Email: in.Email, Role: role, Days: in.ExpiresInDays, CreatedBy: actor.UserID,
	})
	if err != nil {
		h.invitationError(w, r, err)
		return
	}
	h.auditInvitation(r, "invitation_created", inv)
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, inv)
}

func (h *Handlers) revokeInvitation(w http.ResponseWriter, r *http.Request) {
	tenant, ok := h.invitationStore(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errBody("invalid invitation id"))
		return
	}
	inv, err := h.invitations.RevokeInvitation(r.Context(), tenant, id)
	if err != nil {
		h.invitationError(w, r, err)
		return
	}
	h.auditInvitation(r, "invitation_revoked", inv)
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, inv)
}
