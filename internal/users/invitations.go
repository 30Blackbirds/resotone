package users

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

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
	// maxOpenInvitations bounds a tenant's open invitations.
	maxOpenInvitations = 200
	maxEmailLen        = 320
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
	// ErrTooManyInvitations: the tenant is at maxOpenInvitations.
	ErrTooManyInvitations = errors.New("users: too many open invitations")
)

// Invitation statuses, as the admin API reports them.
const (
	InvitationPending  = "pending"
	InvitationAccepted = "accepted"
	InvitationRevoked  = "revoked"
	InvitationExpired  = "expired"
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

func (in *Invitation) setStatus(now time.Time) {
	switch {
	case in.AcceptedAt != nil:
		in.Status = InvitationAccepted
	case in.RevokedAt != nil:
		in.Status = InvitationRevoked
	case !in.ExpiresAt.After(now):
		in.Status = InvitationExpired
	default:
		in.Status = InvitationPending
	}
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

// normalize checks in and returns the address to store and the expiry.
func (in NewInvitation) normalize(now time.Time) (string, time.Time, error) {
	email, ok := NormalizeEmail(in.Email)
	if !ok {
		return "", time.Time{}, fmt.Errorf("%w: email must be one email address", ErrInvitationInvalid)
	}
	if in.Role < auth.RoleViewer || in.Role > auth.RoleAdmin {
		return "", time.Time{}, fmt.Errorf("%w: role must be viewer, editor, publisher, developer or admin", ErrInvitationInvalid)
	}
	days := in.Days
	if days == 0 {
		days = DefaultInvitationDays
	}
	if days < 1 || days > MaxInvitationDays {
		return "", time.Time{}, fmt.Errorf("%w: expiresInDays must be 1-%d", ErrInvitationInvalid, MaxInvitationDays)
	}
	return email, now.Add(time.Duration(days) * 24 * time.Hour), nil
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

var _ InvitationAdmin = (*PostgresStore)(nil)

const invitationColumns = `id, email, role, created_at, created_by, expires_at, accepted_at, accepted_by, revoked_at`

func scanInvitation(row pgx.Row, now time.Time) (Invitation, error) {
	var in Invitation
	err := row.Scan(&in.ID, &in.Email, &in.Role, &in.CreatedAt, &in.CreatedBy, &in.ExpiresAt, &in.AcceptedAt, &in.AcceptedBy, &in.RevokedAt)
	in.setStatus(now)
	return in, err
}

func dbNow(ctx context.Context, tx pgx.Tx) (time.Time, error) {
	var now time.Time
	if err := tx.QueryRow(ctx, `select now()`).Scan(&now); err != nil {
		return time.Time{}, fmt.Errorf("users: now: %w", err)
	}
	return now, nil
}

// CreateInvitation implements InvitationAdmin.
func (s *PostgresStore) CreateInvitation(ctx context.Context, tenant uuid.UUID, in NewInvitation) (Invitation, error) {
	var out Invitation
	err := s.inTenantTx(ctx, tenant, func(tx pgx.Tx) error {
		now, err := dbNow(ctx, tx)
		if err != nil {
			return err
		}
		email, expires, err := in.normalize(now)
		if err != nil {
			return err
		}
		var member bool
		if err := tx.QueryRow(ctx, `
			select exists (select 1 from resonans_app.users
			where tenant_id = $1 and lower(email) = $2 and deleted_at is null)`, tenant, email).Scan(&member); err != nil {
			return fmt.Errorf("users: find member: %w", err)
		}
		if member {
			return ErrAlreadyMember
		}
		// An expired invitation for the address is closed, so the new one can be
		// the open one.
		if _, err := tx.Exec(ctx, `
			update resonans_app.invitations set revoked_at = now()
			where tenant_id = $1 and email = $2 and accepted_at is null and revoked_at is null and expires_at <= now()`,
			tenant, email); err != nil {
			return fmt.Errorf("users: close expired invitation: %w", err)
		}
		var open int
		if err := tx.QueryRow(ctx, `
			select count(*) from resonans_app.invitations
			where tenant_id = $1 and accepted_at is null and revoked_at is null`, tenant).Scan(&open); err != nil {
			return fmt.Errorf("users: count invitations: %w", err)
		}
		if open >= maxOpenInvitations {
			return ErrTooManyInvitations
		}
		var createdBy *uuid.UUID
		if in.CreatedBy != uuid.Nil {
			createdBy = &in.CreatedBy
		}
		out, err = scanInvitation(tx.QueryRow(ctx, `
			insert into resonans_app.invitations (tenant_id, email, role, created_by, expires_at)
			values ($1, $2, $3, $4, $5) returning `+invitationColumns,
			tenant, email, in.Role.String(), createdBy, expires), now)
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return ErrInvitationExists
		}
		if err != nil {
			return fmt.Errorf("users: create invitation: %w", err)
		}
		return nil
	})
	return out, err
}

// ListInvitations implements InvitationAdmin.
func (s *PostgresStore) ListInvitations(ctx context.Context, tenant uuid.UUID) ([]Invitation, error) {
	out := []Invitation{}
	err := s.inTenantTx(ctx, tenant, func(tx pgx.Tx) error {
		now, err := dbNow(ctx, tx)
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `select `+invitationColumns+` from resonans_app.invitations
			where tenant_id = $1 order by created_at desc, id`, tenant)
		if err != nil {
			return fmt.Errorf("users: list invitations: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			in, err := scanInvitation(rows, now)
			if err != nil {
				return fmt.Errorf("users: scan invitation: %w", err)
			}
			out = append(out, in)
		}
		return rows.Err()
	})
	return out, err
}

// RevokeInvitation implements InvitationAdmin.
func (s *PostgresStore) RevokeInvitation(ctx context.Context, tenant, id uuid.UUID) (Invitation, error) {
	var out Invitation
	err := s.inTenantTx(ctx, tenant, func(tx pgx.Tx) error {
		now, err := dbNow(ctx, tx)
		if err != nil {
			return err
		}
		out, err = scanInvitation(tx.QueryRow(ctx, `
			update resonans_app.invitations set revoked_at = coalesce(revoked_at, now())
			where id = $1 and tenant_id = $2 and accepted_at is null
			returning `+invitationColumns, id, tenant), now)
		if errors.Is(err, pgx.ErrNoRows) {
			var exists bool
			if err := tx.QueryRow(ctx, `select exists (select 1 from resonans_app.invitations where id = $1 and tenant_id = $2)`,
				id, tenant).Scan(&exists); err != nil {
				return fmt.Errorf("users: find invitation: %w", err)
			}
			if exists {
				return ErrInvitationClosed
			}
			return ErrInvitationNotFound
		}
		if err != nil {
			return fmt.Errorf("users: revoke invitation: %w", err)
		}
		return nil
	})
	return out, err
}

// HasOpen implements auth.Invitations.
func (s *PostgresStore) HasOpen(ctx context.Context, tenant uuid.UUID) (bool, error) {
	var open bool
	err := s.inTenantTx(ctx, tenant, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `select exists (select 1 from resonans_app.invitations
			where tenant_id = $1 and accepted_at is null and revoked_at is null and expires_at > now())`,
			tenant).Scan(&open)
	})
	if err != nil {
		return false, fmt.Errorf("users: open invitations: %w", err)
	}
	return open, nil
}

// Redeem implements auth.Invitations. In one transaction: the user is locked and
// must be active with no role; the open invitation for the address is locked
// and used up; the role is assigned; and the address is kept on the user when
// the user had none. Two requests of the same new user redeem once: the second
// finds the role assigned and the invitation used.
func (s *PostgresStore) Redeem(ctx context.Context, tenant, user uuid.UUID, email string) (auth.Role, error) {
	addr, ok := NormalizeEmail(email)
	if !ok {
		return auth.RoleNone, nil
	}
	role := auth.RoleNone
	err := s.inTenantTx(ctx, tenant, func(tx pgx.Tx) error {
		var status, held string
		err := tx.QueryRow(ctx, `
			select u.status, coalesce(r.role, '')
			from resonans_app.users u
			left join resonans_app.user_roles r on r.tenant_id = u.tenant_id and r.user_id = u.id
			where u.tenant_id = $1 and u.id = $2
			for update of u`, tenant, user).Scan(&status, &held)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("users: lock user: %w", err)
		}
		if held != "" {
			role = parseRole(held)
			return nil
		}
		if status != "active" {
			return nil
		}
		var (
			id      uuid.UUID
			granted string
		)
		err = tx.QueryRow(ctx, `
			select id, role from resonans_app.invitations
			where tenant_id = $1 and email = $2 and accepted_at is null and revoked_at is null and expires_at > now()
			for update`, tenant, addr).Scan(&id, &granted)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("users: find invitation: %w", err)
		}
		if _, err := tx.Exec(ctx, `
			insert into resonans_app.user_roles (tenant_id, user_id, role) values ($1, $2, $3)`,
			tenant, user, granted); err != nil {
			return fmt.Errorf("users: assign invited role: %w", err)
		}
		if _, err := tx.Exec(ctx, `
			update resonans_app.invitations set accepted_at = now(), accepted_by = $3
			where id = $1 and tenant_id = $2`, id, tenant, user); err != nil {
			return fmt.Errorf("users: accept invitation: %w", err)
		}
		if _, err := tx.Exec(ctx, `
			update resonans_app.users set email = $3
			where id = $1 and tenant_id = $2 and email is null`, user, tenant, addr); err != nil {
			return fmt.Errorf("users: keep invited address: %w", err)
		}
		role = parseRole(granted)
		return nil
	})
	if err != nil {
		return auth.RoleNone, err
	}
	return role, nil
}
