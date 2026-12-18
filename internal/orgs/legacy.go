package orgs

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/users"
)

// The routes from before organisations (/api/v1/users, /api/v1/invitations)
// keep their shape and act on the members of the request's project. The route
// table already required the caller to administer the project.

var (
	_ users.Admin           = (*Legacy)(nil)
	_ users.InvitationAdmin = (*Legacy)(nil)
	_ auth.UserStore        = (*Store)(nil)
	_ auth.Invitations      = (*Store)(nil)
)

// Legacy is the store seen through the project-scoped routes from before
// organisations.
type Legacy struct{ s *Store }

// Legacy returns the project-scoped view of the store.
func (s *Store) Legacy() *Legacy { return &Legacy{s: s} }

// Redeem is Store.Redeem.
func (l *Legacy) Redeem(ctx context.Context, project, person uuid.UUID, email string) (auth.Role, error) {
	return l.s.Redeem(ctx, project, person, email)
}

// HasOpen is Store.HasOpen.
func (l *Legacy) HasOpen(ctx context.Context, project uuid.UUID) (bool, error) {
	return l.s.HasOpen(ctx, project)
}

// projectOrg sets the project's scope and returns its organisation.
func (t *txn) projectOrg(project uuid.UUID) (uuid.UUID, error) {
	if err := t.scope("app.tenant_id", project.String()); err != nil {
		return uuid.Nil, err
	}
	var org uuid.UUID
	err := t.QueryRow(t.ctx, `select org_id from resonans_app.projects where id = $1 and deleted_at is null`, project).Scan(&org)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, users.ErrNotFound
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("orgs: project: %w", err)
	}
	return org, t.scope("app.tenant_id", project.String(), "app.org_id", org.String())
}

func (t *txn) legacyUsers(project uuid.UUID, person uuid.UUID) ([]users.User, error) {
	rows, err := t.Query(t.ctx, `
		select p.id, p.issuer, p.sub, p.display_name, coalesce(p.email, ''),
		       case when p.status = 'erased' then 'disabled' when om.status = 'disabled' then 'disabled' else pm.status end,
		       pm.role, p.created_at, p.last_login_at, p.erased_at
		from resonans_app.project_members pm
		join resonans_app.people p on p.id = pm.person_id
		join resonans_app.org_members om on om.org_id = pm.org_id and om.person_id = pm.person_id
		where pm.project_id = $1 and ($2 = '00000000-0000-0000-0000-000000000000'::uuid or pm.person_id = $2)
		order by p.created_at, p.id`, project, person)
	if err != nil {
		return nil, fmt.Errorf("orgs: users: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (users.User, error) {
		var u users.User
		return u, r.Scan(&u.ID, &u.Issuer, &u.Sub, &u.DisplayName, &u.Email, &u.Status, &u.Role, &u.CreatedAt, &u.LastLoginAt, &u.ErasedAt)
	})
	if err != nil {
		return nil, fmt.Errorf("orgs: scan users: %w", err)
	}
	return out, nil
}

// List is the project's explicit members, as users.
func (l *Legacy) List(ctx context.Context, project uuid.UUID) ([]users.User, error) {
	out := []users.User{}
	err := l.s.inTx(ctx, func(t *txn) error {
		if _, err := t.projectOrg(project); err != nil {
			if errors.Is(err, users.ErrNotFound) {
				return nil
			}
			return err
		}
		var err error
		out, err = t.legacyUsers(project, uuid.Nil)
		return err
	})
	return out, err
}

// Get is one explicit member of the project.
func (l *Legacy) Get(ctx context.Context, project, id uuid.UUID) (users.User, error) {
	var out users.User
	err := l.s.inTx(ctx, func(t *txn) error {
		if _, err := t.projectOrg(project); err != nil {
			return err
		}
		us, err := t.legacyUsers(project, id)
		if err != nil {
			return err
		}
		if len(us) == 0 {
			return users.ErrNotFound
		}
		out = us[0]
		return nil
	})
	return out, err
}

// SetRole gives a member of the project's organisation a role in the project.
func (l *Legacy) SetRole(ctx context.Context, project, id uuid.UUID, role auth.Role) error {
	if role == auth.RoleNone || role > auth.RoleAdmin {
		return fmt.Errorf("orgs: invalid role %d", role)
	}
	return l.s.inTx(ctx, func(t *txn) error {
		org, err := t.projectOrg(project)
		if err != nil {
			return err
		}
		var status string
		if err := t.QueryRow(t.ctx, `select status from resonans_app.people where id = $1`, id).Scan(&status); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return users.ErrNotFound
			}
			return fmt.Errorf("orgs: read person: %w", err)
		}
		if status == "erased" {
			return users.ErrErased
		}
		_, err = t.Exec(t.ctx, `insert into resonans_app.project_members (project_id, org_id, person_id, role, source)
			values ($1, $2, $3, $4, 'manual')
			on conflict (project_id, person_id) do update set role = excluded.role, updated_at = now()`,
			project, org, id, role.String())
		if isFK(err) {
			return users.ErrNotFound
		}
		return err
	})
}

// SetDisabled blocks or unblocks a member in this project only.
func (l *Legacy) SetDisabled(ctx context.Context, project, id uuid.UUID, disabled bool) error {
	status := "active"
	if disabled {
		status = "disabled"
	}
	return l.s.inTx(ctx, func(t *txn) error {
		if _, err := t.projectOrg(project); err != nil {
			return err
		}
		tag, err := t.Exec(t.ctx, `update resonans_app.project_members set status = $3, updated_at = now()
			where project_id = $1 and person_id = $2`, project, id, status)
		if err != nil {
			return fmt.Errorf("orgs: set status: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return users.ErrNotFound
		}
		return nil
	})
}

// Erase, on the project's route, removes the person's role in this project.
// Their personal data belongs to the installation, not to a project, and is
// erased through the organisation (DELETE .../members/{id}?erase=true).
func (l *Legacy) Erase(ctx context.Context, project, id uuid.UUID) error {
	return l.s.inTx(ctx, func(t *txn) error {
		if _, err := t.projectOrg(project); err != nil {
			return err
		}
		tag, err := t.Exec(t.ctx, `delete from resonans_app.project_members where project_id = $1 and person_id = $2`, project, id)
		if err != nil {
			return fmt.Errorf("orgs: remove: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return users.ErrNotFound
		}
		return nil
	})
}

func legacyInvitation(in Invitation, project uuid.UUID) users.Invitation {
	out := users.Invitation{
		ID: in.ID, Email: in.Email, Status: in.Status, CreatedAt: in.CreatedAt, CreatedBy: in.CreatedBy,
		ExpiresAt: in.ExpiresAt, AcceptedAt: in.AcceptedAt, AcceptedBy: in.AcceptedBy, RevokedAt: in.RevokedAt,
	}
	if in.Status == "declined" {
		out.Status, out.RevokedAt = users.InvitationRevoked, in.DeclinedAt
	}
	for _, g := range in.Grants {
		if g.ProjectID == project {
			out.Role = g.Role
		}
	}
	return out
}

// CreateInvitation, on the project's route, invites an address to the
// project's organisation as a member with one grant on this project.
func (l *Legacy) CreateInvitation(ctx context.Context, project uuid.UUID, in users.NewInvitation) (users.Invitation, error) {
	email, ok := users.NormalizeEmail(in.Email)
	if !ok {
		return users.Invitation{}, fmt.Errorf("%w: email must be one email address", users.ErrInvitationInvalid)
	}
	if in.Role < auth.RoleViewer || in.Role > auth.RoleAdmin {
		return users.Invitation{}, fmt.Errorf("%w: role must be viewer, editor, publisher, developer or admin", users.ErrInvitationInvalid)
	}
	days := in.Days
	if days == 0 {
		days = DefaultInvitationDays
	}
	if days < 1 || days > MaxInvitationDays {
		return users.Invitation{}, fmt.Errorf("%w: expiresInDays must be 1-%d", users.ErrInvitationInvalid, MaxInvitationDays)
	}
	var out users.Invitation
	err := l.s.inTx(ctx, func(t *txn) error {
		org, err := t.projectOrg(project)
		if err != nil {
			return err
		}
		var member bool
		if err := t.QueryRow(t.ctx, `select exists (select 1 from resonans_app.org_members m
			join resonans_app.people p on p.id = m.person_id where m.org_id = $1 and lower(p.email) = $2)`,
			org, email).Scan(&member); err != nil {
			return fmt.Errorf("orgs: member check: %w", err)
		}
		if member {
			return users.ErrAlreadyMember
		}
		if _, err := t.Exec(t.ctx, `update resonans_app.org_invitations set closed_at = now()
			where org_id = $1 and email = $2 and accepted_at is null and revoked_at is null
			  and declined_at is null and closed_at is null and expires_at <= now()`, org, email); err != nil {
			return fmt.Errorf("orgs: close expired: %w", err)
		}
		var open int
		if err := t.QueryRow(t.ctx, `select count(*) from resonans_app.org_invitations where org_id = $1
			and accepted_at is null and revoked_at is null and declined_at is null and closed_at is null and expires_at > now()`,
			org).Scan(&open); err != nil {
			return fmt.Errorf("orgs: count invitations: %w", err)
		}
		if open >= MaxOpenInvitationsPerOrg {
			return users.ErrTooManyInvitations
		}
		var by *uuid.UUID
		if in.CreatedBy != uuid.Nil {
			by = &in.CreatedBy
		}
		inv, err := scanInvitation(t.QueryRow(t.ctx, `insert into resonans_app.org_invitations as i
			(org_id, email, org_role, created_by, expires_at) values ($1, $2, 'member', $3, now() + make_interval(days => $4))
			returning `+invCols, org, email, by, days), time.Now())
		if isUnique(err) {
			return users.ErrInvitationExists
		}
		if err != nil {
			return fmt.Errorf("orgs: insert invitation: %w", err)
		}
		if _, err := t.Exec(t.ctx, `insert into resonans_app.org_invitation_grants (invitation_id, org_id, project_id, role)
			values ($1, $2, $3, $4)`, inv.ID, org, project, in.Role.String()); err != nil {
			return fmt.Errorf("orgs: insert grant: %w", err)
		}
		if err := t.fill(&inv); err != nil {
			return err
		}
		out = legacyInvitation(inv, project)
		return nil
	})
	return out, err
}

// ListInvitations, on the project's route, lists the invitations with a grant
// on this project, newest first.
func (l *Legacy) ListInvitations(ctx context.Context, project uuid.UUID) ([]users.Invitation, error) {
	out := []users.Invitation{}
	err := l.s.inTx(ctx, func(t *txn) error {
		org, err := t.projectOrg(project)
		if err != nil {
			if errors.Is(err, users.ErrNotFound) {
				return nil
			}
			return err
		}
		invs, err := t.invitationsWhere(`i.org_id = $1 and exists (select 1 from resonans_app.org_invitation_grants g
			where g.invitation_id = i.id and g.project_id = $2)`, org, project)
		if err != nil {
			return err
		}
		for _, in := range invs {
			out = append(out, legacyInvitation(in, project))
		}
		return nil
	})
	return out, err
}

// RevokeInvitation, on the project's route, revokes an invitation with a grant
// on this project.
func (l *Legacy) RevokeInvitation(ctx context.Context, project, id uuid.UUID) (users.Invitation, error) {
	var out users.Invitation
	err := l.s.inTx(ctx, func(t *txn) error {
		org, err := t.projectOrg(project)
		if err != nil {
			return err
		}
		invs, err := t.invitationsWhere(`i.id = $1 and i.org_id = $2 and exists (select 1 from resonans_app.org_invitation_grants g
			where g.invitation_id = i.id and g.project_id = $3)`, id, org, project)
		if err != nil {
			return err
		}
		if len(invs) == 0 {
			return users.ErrInvitationNotFound
		}
		in := invs[0]
		switch in.Status {
		case "accepted":
			return users.ErrInvitationClosed
		case "pending":
			if _, err := t.Exec(t.ctx, `update resonans_app.org_invitations set revoked_at = now() where id = $1`, id); err != nil {
				return fmt.Errorf("orgs: revoke: %w", err)
			}
			now := time.Now()
			in.Status, in.RevokedAt = "revoked", &now
		}
		out = legacyInvitation(in, project)
		return nil
	})
	return out, err
}
