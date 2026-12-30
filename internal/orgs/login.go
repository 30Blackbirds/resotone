package orgs

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/30blackbirds/resotone/internal/auth"
)

// loginRefresh is how stale last_login_at, the name or the address may be before
// a request writes them again. Without it every request would write a row.
const loginRefresh = 15 * time.Minute

func parseRoleOrNone(s *string) auth.Role {
	if s == nil {
		return auth.RoleNone
	}
	r, _ := auth.ParseRole(*s)
	return r
}

// person finds or creates the person of an identity and returns its id. Name
// and address follow the token; last_login_at is refreshed at most every
// loginRefresh.
func (t *txn) person(id auth.Identity) (uuid.UUID, error) { return t.personAt(id, true) }

// personAt is person; login false records no sign-in (the operator naming
// someone who has not signed in yet).
func (t *txn) personAt(id auth.Identity, login bool) (uuid.UUID, error) {
	if err := t.scope("app.identity_issuer", id.Issuer, "app.identity_sub", id.Sub); err != nil {
		return uuid.Nil, err
	}
	var pid uuid.UUID
	err := t.QueryRow(t.ctx, `
		insert into resonans_app.people (issuer, sub, display_name, email, last_login_at)
		values ($1, $2, $3, nullif($4, ''), case when $6 then now() end)
		on conflict (issuer, sub) do update set
		  display_name  = case when excluded.display_name <> '' then excluded.display_name else people.display_name end,
		  email         = coalesce(excluded.email, people.email),
		  last_login_at = case when $6 then now() else people.last_login_at end
		where ($6 and (people.last_login_at is null
		   or people.last_login_at < now() - make_interval(secs => $5)))
		   or (excluded.display_name <> '' and excluded.display_name <> people.display_name)
		   or (excluded.email is not null and excluded.email is distinct from people.email)
		returning id`,
		id.Issuer, id.Sub, id.DisplayName, id.Email, loginRefresh.Seconds(), login).Scan(&pid)
	if errors.Is(err, pgx.ErrNoRows) {
		err = t.QueryRow(t.ctx, `select id from resonans_app.people where issuer = $1 and sub = $2`,
			id.Issuer, id.Sub).Scan(&pid)
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("orgs: person: %w", err)
	}
	return pid, nil
}

// Login finds or creates the person of a verified identity and returns their
// role in the identity's project (id.Tenant): the higher of their project
// membership and what their organisation role implies. A disabled membership
// in the project or its organisation is Disabled. A project that does not
// exist, or was deleted, is NoProject with no role, and one that is still being
// copied is Copying with none.
func (s *Store) Login(ctx context.Context, id auth.Identity) (auth.UserRecord, error) {
	var rec auth.UserRecord
	err := s.inTx(ctx, func(t *txn) error {
		pid, err := t.person(id)
		if err != nil {
			return err
		}
		rec.ID = pid
		if id.Tenant == uuid.Nil {
			rec.NoProject = true
			return nil
		}
		a, err := t.standingIn(id.Tenant, pid, false)
		switch {
		case errors.Is(err, ErrNotFound):
			rec.NoProject = !t.projectLive(id.Tenant)
			return nil
		case errors.Is(err, ErrForbidden):
			rec.Disabled = true
			return nil
		case err != nil:
			return err
		case a.copying:
			rec.Copying = true
			return nil
		}
		rec.Role = a.role
		return nil
	})
	return rec, err
}

// projectLive reports whether a project exists and is not deleted, it or its
// organisation. Any error reads as not live.
func (t *txn) projectLive(project uuid.UUID) bool {
	state, err := t.projectState(project)
	return err == nil && state == ProjectLive
}

// projectState reads a project's state under its own scope.
func (t *txn) projectState(project uuid.UUID) (ProjectState, error) {
	if err := t.scope("app.tenant_id", project.String()); err != nil {
		return ProjectMissing, err
	}
	var org uuid.UUID
	var deleted, copying bool
	err := t.QueryRow(t.ctx, `select org_id, deleted_at is not null, copying_from is not null from resonans_app.projects where id = $1`,
		project).Scan(&org, &deleted, &copying)
	if errors.Is(err, pgx.ErrNoRows) {
		return ProjectMissing, nil
	}
	if err != nil {
		return ProjectMissing, fmt.Errorf("orgs: project state: %w", err)
	}
	if deleted {
		return ProjectDeleted, nil
	}
	if err := t.scope("app.org_id", org.String()); err != nil {
		return ProjectMissing, err
	}
	if deleted, err = t.orgDeleted(org); err != nil {
		return ProjectMissing, err
	}
	switch {
	case deleted:
		return ProjectDeleted, nil
	case copying:
		return ProjectIsCopying, nil
	}
	return ProjectLive, nil
}

// ProjectState is whether a project may be served: it exists and is live, it
// exists and was deleted (or its organisation was), it is still being copied
// from another one, or there is no row for it.
type ProjectState int

// The states of ProjectState.
const (
	ProjectMissing ProjectState = iota
	ProjectLive
	ProjectDeleted
	ProjectIsCopying
)

// State reports a project's state. API key verification and delivery refuse a
// project that is deleted or being copied; a project without a row (content written before this
// release, or under the dev header) is served as before.
func (s *Store) State(ctx context.Context, project uuid.UUID) (ProjectState, error) {
	var state ProjectState
	err := s.inTx(ctx, func(t *txn) error {
		var err error
		state, err = t.projectState(project)
		return err
	})
	return state, err
}

// HasOpen reports whether any open invitation exists at all. It is the cheap
// question asked before the provider is asked for a verified address; the
// project is not part of it, because an invitation is to an organisation.
func (s *Store) HasOpen(ctx context.Context, _ uuid.UUID) (bool, error) {
	var open bool
	err := s.inTx(ctx, func(t *txn) error {
		if err := t.scope("app.invitation_probe", "on"); err != nil {
			return err
		}
		return t.QueryRow(t.ctx, `select exists (select 1 from resonans_app.org_invitations)`).Scan(&open)
	})
	if err != nil {
		return false, fmt.Errorf("orgs: probe invitations: %w", err)
	}
	return open, nil
}

// Redeem is AcceptOpen for a request about a project: it returns the person's
// role in project afterwards.
func (s *Store) Redeem(ctx context.Context, project, person uuid.UUID, email string) (auth.Role, error) {
	role := auth.RoleNone
	err := s.inTx(ctx, func(t *txn) error {
		acc, err := t.acceptOpen(person, email)
		if err != nil || len(acc) == 0 {
			return err
		}
		if a, err := t.standingIn(project, person, false); err == nil && !a.copying {
			role = a.role
		}
		return nil
	})
	return role, err
}

// AcceptOpen accepts, for a person who belongs to nothing yet, every open
// invitation to their verified address, oldest first, and returns what each
// gave (US-R037). Somebody who already belongs to an organisation accepts or
// declines each invitation themselves (GET /api/v1/me), so nothing is accepted
// for them here.
func (s *Store) AcceptOpen(ctx context.Context, person uuid.UUID, email string) ([]Acceptance, error) {
	var out []Acceptance
	err := s.inTx(ctx, func(t *txn) error {
		var err error
		out, err = t.acceptOpen(person, email)
		return err
	})
	if err != nil {
		return nil, err // rolled back: nothing was accepted
	}
	return out, nil
}

func (t *txn) acceptOpen(person uuid.UUID, email string) ([]Acceptance, error) {
	email, ok := normalizeEmail(email)
	if !ok {
		return nil, nil
	}
	if err := t.scope("app.person_id", person.String()); err != nil {
		return nil, err
	}
	var any bool
	if err := t.QueryRow(t.ctx, `select exists (select 1 from resonans_app.org_members where person_id = $1)`,
		person).Scan(&any); err != nil {
		return nil, fmt.Errorf("orgs: memberships: %w", err)
	}
	if any {
		return nil, nil
	}
	_, orgs, err := t.openInvitationsFor(email)
	if err != nil {
		return nil, err
	}
	// All of them now, in the lock order; accept takes them one by one. One that
	// was deleted meanwhile is refused there.
	if err := t.lockOrgs(orgs...); err != nil && Status(err) == 0 {
		return nil, err
	}
	// Read again under the locks: one that was sent again while this waited is
	// another invitation now. One of an organisation not locked here waits.
	ids, now, err := t.openInvitationsFor(email)
	if err != nil {
		return nil, err
	}
	var out []Acceptance
	for i, id := range ids {
		if !slices.Contains(orgs, now[i]) {
			continue
		}
		acc, err := t.accept(id, person, email)
		switch {
		case errors.Is(err, ErrConflict), errors.Is(err, ErrNotFound):
			continue // answered or withdrawn in the meantime, or its organisation is gone
		case err != nil:
			return nil, err
		}
		out = append(out, acc)
	}
	return out, nil
}
