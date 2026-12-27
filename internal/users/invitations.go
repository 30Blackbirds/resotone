package users

import (
	"context"
	"errors"
	"net/mail"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
)

// An invitation is a role waiting for a person who has not logged in yet. It
// names an email address, not a person: whoever first logs in with that address,
// verified by the identity provider, gets the role (ADR 0002).

const (
	// DefaultInvitationDays is how long an invitation stays open when the
	// administrator does not say.
	DefaultInvitationDays = 14
	// MaxInvitationDays is the longest an invitation can stay open.
	MaxInvitationDays = 90
	maxEmailLen       = 320
)

var (
	// ErrInvitationNotFound: no such invitation in this tenant (another tenant's
	// is the same answer).
	ErrInvitationNotFound = errors.New("users: no such invitation")
	// ErrInvitationInvalid: the request to invite cannot be honored as given.
	ErrInvitationInvalid = errors.New("users: invalid invitation")
	// ErrInvitationExists: the address already has an open invitation.
	ErrInvitationExists = errors.New("users: this address already has an open invitation")
	// ErrAlreadyMember: a user of the tenant already has this address.
	ErrAlreadyMember = errors.New("users: a member already has this address")
	// ErrInvitationClosed: the invitation was accepted or revoked already.
	ErrInvitationClosed = errors.New("users: the invitation was already accepted or revoked")
	// ErrTooManyInvitations: the organisation holds the most open invitations
	// it can.
	ErrTooManyInvitations = errors.New("users: too many open invitations")
)

// The statuses an invitation has when it is made and when it is withdrawn, as
// the admin API reports them.
const (
	InvitationPending = "pending"
	InvitationRevoked = "revoked"
)

// Invitation is one invitation as an administrator of its tenant sees it.
type Invitation struct {
	ID         uuid.UUID  `json:"id"`
	Email      string     `json:"email"`
	Role       string     `json:"role"`
	Status     string     `json:"status"`
	CreatedAt  time.Time  `json:"createdAt"`
	CreatedBy  *uuid.UUID `json:"createdBy,omitempty"`
	ExpiresAt  time.Time  `json:"expiresAt"`
	AcceptedAt *time.Time `json:"acceptedAt,omitempty"`
	AcceptedBy *uuid.UUID `json:"acceptedBy,omitempty"`
	RevokedAt  *time.Time `json:"revokedAt,omitempty"`
}

// NewInvitation is what an administrator chooses for an invitation.
type NewInvitation struct {
	Email string
	Role  auth.Role
	// Days the invitation stays open; 0 means DefaultInvitationDays.
	Days      int
	CreatedBy uuid.UUID // the zero value records no creator
}

// NormalizeEmail returns the address as invitations store and compare it:
// trimmed and lower-cased. ok is false when s is not one plain address.
func NormalizeEmail(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > maxEmailLen {
		return "", false
	}
	a, err := mail.ParseAddress(s)
	if err != nil || a.Address != s || a.Name != "" || !strings.Contains(s, "@") {
		return "", false
	}
	return strings.ToLower(s), true
}

// InvitationAdmin is what the admin API needs to manage a tenant's
// invitations, and what the auth middleware needs to redeem one.
type InvitationAdmin interface {
	auth.Invitations
	CreateInvitation(ctx context.Context, tenant uuid.UUID, in NewInvitation) (Invitation, error)
	// ListInvitations returns every invitation of the tenant, newest first.
	ListInvitations(ctx context.Context, tenant uuid.UUID) ([]Invitation, error)
	// RevokeInvitation closes an open invitation. Revoking a revoked one changes
	// nothing; an accepted one is ErrInvitationClosed.
	RevokeInvitation(ctx context.Context, tenant, id uuid.UUID) (Invitation, error)
}
