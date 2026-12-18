package orgs

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/users"
)

// The operator's side: what `resotone admin ...` does. These run without a
// signed-in person and check no role: whoever holds the database credentials is
// the operator already. They still go through row security, with the operator
// scope for reading names and the organisation or project scope for each write,
// so they work for the app role as for the migrator.

// DefaultOrgSlug is the address of the organisation an upgrade or single-tenant
// mode puts projects in.
const DefaultOrgSlug = "default"

// orgBySlug resolves an organisation address, deleted ones included.
func (t *txn) orgBySlug(slug string) (uuid.UUID, error) {
	if err := t.scope("app.operator", "on"); err != nil {
		return uuid.Nil, err
	}
	var id uuid.UUID
	err := t.QueryRow(t.ctx, `select org_id from resonans_app.organisation_slugs where slug = $1`, slug).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, ErrNotFound
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("orgs: find organisation: %w", err)
	}
	return id, nil
}

// OrgRef resolves an organisation given by id or by address.
func (s *Store) OrgRef(ctx context.Context, ref string) (uuid.UUID, error) {
	if id, err := uuid.Parse(ref); err == nil {
		var found bool
		err := s.inTx(ctx, func(t *txn) error {
			if err := t.scope("app.operator", "on"); err != nil {
				return err
			}
			return t.QueryRow(t.ctx, `select exists (select 1 from resonans_app.organisations where id = $1)`, id).Scan(&found)
		})
		if err != nil {
			return uuid.Nil, err
		}
		if !found {
			return uuid.Nil, ErrNotFound
		}
		return id, nil
	}
	var id uuid.UUID
	err := s.inTx(ctx, func(t *txn) error {
		var err error
		id, err = t.orgBySlug(ref)
		return err
	})
	return id, err
}

// ensureOrg returns the organisation with this address, creating it with name
// when there is none. created reports which.
func (t *txn) ensureOrg(slug, name string) (uuid.UUID, bool, error) {
	id, err := t.orgBySlug(slug)
	if err == nil {
		return id, false, nil
	}
	if !errors.Is(err, ErrNotFound) {
		return uuid.Nil, false, err
	}
	id = uuid.New()
	if err := t.scope("app.org_id", id.String()); err != nil {
		return uuid.Nil, false, err
	}
	if _, err := t.Exec(t.ctx, `insert into resonans_app.organisations (id, name, slug) values ($1, $2, $3)`, id, name, slug); err != nil {
		return uuid.Nil, false, fmt.Errorf("orgs: insert organisation: %w", err)
	}
	if ok, err := t.claimOrgSlug(id, slug); err != nil || !ok {
		if err == nil {
			err = conflict("slug %q is taken", slug)
		}
		return uuid.Nil, false, err
	}
	return id, true, nil
}

// OperatorCreateOrg creates an organisation with this address, or returns the
// one that has it (idempotent by address). With an owner identity, that person
// becomes an owner. An id is never accepted: an organisation id is minted, never
// adopted, so a provider's organisation id can never become one.
func (s *Store) OperatorCreateOrg(ctx context.Context, name, slug string, owner *auth.Identity) (uuid.UUID, bool, error) {
	name, err := NormalizeName(name)
	if err != nil {
		return uuid.Nil, false, err
	}
	if slug == "" {
		slug = SlugFromName(name)
	}
	if err := CheckOrgSlug(slug); err != nil {
		return uuid.Nil, false, err
	}
	var id uuid.UUID
	var created bool
	err = s.inTx(ctx, func(t *txn) error {
		var err error
		if id, created, err = t.ensureOrg(slug, name); err != nil {
			return err
		}
		if owner != nil {
			return t.makeOwner(id, *owner)
		}
		return nil
	})
	return id, created, err
}

// orgExists locks the organisation's row (deleted or not), or is ErrNotFound.
// The caller has set the organisation's scope.
func (t *txn) orgExists(org uuid.UUID) error {
	var id uuid.UUID
	err := t.QueryRow(t.ctx, `select id from resonans_app.organisations where id = $1 for update`, org).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("orgs: organisation: %w", err)
	}
	return nil
}

func (t *txn) makeOwner(org uuid.UUID, id auth.Identity) error {
	pid, err := t.personAt(id, false)
	if err != nil {
		return err
	}
	if err := t.scope("app.org_id", org.String()); err != nil {
		return err
	}
	if err := t.orgExists(org); err != nil {
		return err
	}
	_, err = t.Exec(t.ctx, `insert into resonans_app.org_members (org_id, person_id, role, source) values ($1, $2, 'owner', 'operator')
		on conflict (org_id, person_id) do update set role = 'owner', status = 'active', updated_at = now()`, org, pid)
	if err != nil {
		return fmt.Errorf("orgs: make owner: %w", err)
	}
	return nil
}

// OperatorSetOwner makes a person an active owner of an organisation: the way
// out of an organisation without one (after an upgrade of several tenants, or
// when the last owner left).
func (s *Store) OperatorSetOwner(ctx context.Context, org uuid.UUID, id auth.Identity) error {
	return s.inTx(ctx, func(t *txn) error { return t.makeOwner(org, id) })
}

// OperatorRenameOrg renames an organisation and, optionally, changes its address.
func (s *Store) OperatorRenameOrg(ctx context.Context, org uuid.UUID, name, slug string) error {
	return s.inTx(ctx, func(t *txn) error {
		if err := t.scope("app.org_id", org.String()); err != nil {
			return err
		}
		if err := t.orgExists(org); err != nil {
			return err
		}
		if name != "" {
			n, err := NormalizeName(name)
			if err != nil {
				return err
			}
			if _, err := t.Exec(t.ctx, `update resonans_app.organisations set name = $2, version = version + 1, updated_at = now() where id = $1`, org, n); err != nil {
				return fmt.Errorf("orgs: rename: %w", err)
			}
		}
		if slug != "" {
			if err := CheckOrgSlug(slug); err != nil {
				return err
			}
			ok, err := t.claimOrgSlug(org, slug)
			if err != nil {
				return err
			}
			if !ok {
				return conflict("slug %q is taken", slug)
			}
			if _, err := t.Exec(t.ctx, `update resonans_app.organisations set slug = $2, version = version + 1, updated_at = now() where id = $1`, org, slug); err != nil {
				return fmt.Errorf("orgs: change slug: %w", err)
			}
		}
		return nil
	})
}

// OperatorRestoreOrg clears an organisation's deletion.
func (s *Store) OperatorRestoreOrg(ctx context.Context, org uuid.UUID) error {
	return s.inTx(ctx, func(t *txn) error {
		if err := t.scope("app.org_id", org.String()); err != nil {
			return err
		}
		var deleted bool
		if err := t.QueryRow(t.ctx, `select deleted_at is not null from resonans_app.organisations where id = $1 for update`, org).Scan(&deleted); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if !deleted {
			return conflict("the organisation is not deleted")
		}
		_, err := t.Exec(t.ctx, `update resonans_app.organisations set deleted_at = null, version = version + 1, updated_at = now() where id = $1`, org)
		return err
	})
}

// OperatorRestoreProject clears a project's deletion.
func (s *Store) OperatorRestoreProject(ctx context.Context, project uuid.UUID) error {
	return s.inTx(ctx, func(t *txn) error {
		if err := t.scope("app.tenant_id", project.String()); err != nil {
			return err
		}
		var deleted bool
		if err := t.QueryRow(t.ctx, `select deleted_at is not null from resonans_app.projects where id = $1 for update`, project).Scan(&deleted); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if !deleted {
			return conflict("the project is not deleted")
		}
		_, err := t.Exec(t.ctx, `update resonans_app.projects set deleted_at = null, version = version + 1, updated_at = now() where id = $1`, project)
		return err
	})
}

// OperatorCreateProject creates a project in an organisation. With an id, the
// project adopts it: that is how content written under a tenant id before this
// release, or a tenant id an identity provider already issues, becomes a
// project. An id that is an organisation's is refused: an organisation is never
// a project. Adopting an id that already is a project of this organisation
// changes nothing.
func (s *Store) OperatorCreateProject(ctx context.Context, org uuid.UUID, id uuid.UUID, name, slug string) (uuid.UUID, bool, error) {
	if id == uuid.Nil {
		id = uuid.New()
	}
	name, err := NormalizeName(name)
	if err != nil {
		return uuid.Nil, false, err
	}
	derived := slug == ""
	if derived {
		if slug = SlugFromName(name); slug == "" {
			slug = "project"
		}
	} else if err := CheckProjectSlug(slug); err != nil {
		return uuid.Nil, false, err
	}
	created := false
	err = s.inTx(ctx, func(t *txn) error {
		if err := t.scope("app.operator", "on"); err != nil {
			return err
		}
		var isOrg bool
		var existingOrg *uuid.UUID
		if err := t.QueryRow(t.ctx, `select exists (select 1 from resonans_app.organisations where id = $1),
			(select org_id from resonans_app.projects where id = $1)`, id).Scan(&isOrg, &existingOrg); err != nil {
			return fmt.Errorf("orgs: check id: %w", err)
		}
		if isOrg {
			return conflict("%s is an organisation's id; a project cannot adopt it", id)
		}
		if existingOrg != nil {
			if *existingOrg != org {
				return conflict("project %s already exists in another organisation; use project-move", id)
			}
			return nil
		}
		if err := t.scope("app.org_id", org.String()); err != nil {
			return err
		}
		var orgOK bool
		if err := t.QueryRow(t.ctx, `select exists (select 1 from resonans_app.organisations where id = $1 and deleted_at is null)`, org).Scan(&orgOK); err != nil {
			return fmt.Errorf("orgs: read organisation: %w", err)
		}
		if !orgOK {
			return ErrNotFound
		}
		if _, err := t.Exec(t.ctx, `insert into resonans_app.projects (id, org_id, name, slug) values ($1, $2, $3, '')`, id, org, name); err != nil {
			return fmt.Errorf("orgs: insert project: %w", err)
		}
		chosen, err := t.pickProjectSlug(org, id, slug, derived)
		if err != nil {
			return err
		}
		if _, err := t.Exec(t.ctx, `update resonans_app.projects set slug = $2 where id = $1`, id, chosen); err != nil {
			return fmt.Errorf("orgs: set slug: %w", err)
		}
		created = true
		return nil
	})
	return id, created, err
}

// EnsureProject makes sure a project with this id exists, creating it in the
// default organisation when it does not. Single-tenant mode calls it at boot.
func (s *Store) EnsureProject(ctx context.Context, id uuid.UUID) (bool, error) {
	var org uuid.UUID
	exists := false
	err := s.inTx(ctx, func(t *txn) error {
		if err := t.scope("app.operator", "on"); err != nil {
			return err
		}
		// A project in any organisation is all this asks for.
		if err := t.QueryRow(t.ctx, `select exists (select 1 from resonans_app.projects where id = $1)`, id).Scan(&exists); err != nil || exists {
			return err
		}
		var err error
		org, _, err = t.ensureOrg(DefaultOrgSlug, "Default organisation")
		return err
	})
	if err != nil || exists {
		return false, err
	}
	// An organisation's id is refused here, as everywhere.
	_, created, err := s.OperatorCreateProject(ctx, org, id, "Project "+id.String()[:8], "")
	return created, err
}

// OperatorMoveProject moves a project between organisations without a person:
// the same rules as MoveProject, minus the ownership check.
func (s *Store) OperatorMoveProject(ctx context.Context, project, to uuid.UUID, addMissing, dryRun bool) (Move, error) {
	mv := Move{
		ProjectID: project, To: to, DryRun: dryRun, Gains: []uuid.UUID{}, Loses: []uuid.UUID{},
		Missing: []uuid.UUID{}, AddedMembers: []uuid.UUID{},
	}
	err := s.inTx(ctx, func(t *txn) error {
		if err := t.scope("app.tenant_id", project.String()); err != nil {
			return err
		}
		if err := t.QueryRow(t.ctx, `select org_id, slug from resonans_app.projects where id = $1`, project).Scan(&mv.From, &mv.Slug); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return fmt.Errorf("orgs: read project: %w", err)
		}
		if mv.From == to {
			return conflict("the project is already in that organisation")
		}
		explicit, err := t.idsWhere(`select person_id from resonans_app.project_members where project_id = $1 order by person_id`, project)
		if err != nil {
			return err
		}
		if err := t.scope("app.org_id", to.String()); err != nil {
			return err
		}
		var toOK bool
		if err := t.QueryRow(t.ctx, `select exists (select 1 from resonans_app.organisations where id = $1 and deleted_at is null)`, to).Scan(&toOK); err != nil {
			return fmt.Errorf("orgs: read organisation: %w", err)
		}
		if !toOK {
			return ErrNotFound
		}
		toMembers, err := t.idsWhere(`select person_id from resonans_app.org_members where org_id = $1`, to)
		if err != nil {
			return err
		}
		have := map[uuid.UUID]bool{}
		for _, p := range toMembers {
			have[p] = true
		}
		for _, p := range explicit {
			if !have[p] {
				mv.Missing = append(mv.Missing, p)
			}
		}
		if dryRun {
			return nil
		}
		if len(mv.Missing) > 0 && !addMissing {
			return conflict("%d project member(s) are not members of the target organisation; pass --add-missing-members", len(mv.Missing))
		}
		for _, p := range mv.Missing {
			if _, err := t.Exec(t.ctx, `insert into resonans_app.org_members (org_id, person_id, role, source) values ($1, $2, 'member', 'operator')`, to, p); err != nil {
				return fmt.Errorf("orgs: add missing member: %w", err)
			}
			mv.AddedMembers = append(mv.AddedMembers, p)
		}
		if mv.Slug, err = t.pickProjectSlug(to, project, mv.Slug, true); err != nil {
			return err
		}
		if err := t.scope("app.tenant_id", project.String(), "app.org_id", to.String()); err != nil {
			return err
		}
		_, err = t.Exec(t.ctx, `update resonans_app.projects set org_id = $2, slug = $3, version = version + 1, updated_at = now() where id = $1`,
			project, to, mv.Slug)
		return err
	})
	return mv, err
}

// OperatorErasePerson removes a person from every organisation and project and
// erases their personal data. found is false when no such identity exists.
func (s *Store) OperatorErasePerson(ctx context.Context, issuer, sub string) (bool, error) {
	found := false
	err := s.inTx(ctx, func(t *txn) error {
		if err := t.scope("app.identity_issuer", issuer, "app.identity_sub", sub); err != nil {
			return err
		}
		var pid uuid.UUID
		err := t.QueryRow(t.ctx, `select id from resonans_app.people where issuer = $1 and sub = $2`, issuer, sub).Scan(&pid)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("orgs: find person: %w", err)
		}
		found = true
		if err := t.scope("app.person_id", pid.String()); err != nil {
			return err
		}
		orgs, err := t.idsWhere(`select org_id from resonans_app.org_members where person_id = $1`, pid)
		if err != nil {
			return err
		}
		for _, o := range orgs {
			if err := t.scope("app.org_id", o.String()); err != nil {
				return err
			}
			if _, err := t.Exec(t.ctx, `delete from resonans_app.org_members where org_id = $1 and person_id = $2`, o, pid); err != nil {
				return fmt.Errorf("orgs: remove membership: %w", err)
			}
		}
		_, err = t.eraseIfAlone(pid)
		return err
	})
	return found, err
}

// OperatorRemoveMember removes a member, an owner too and even the last one: the
// recovery path for an organisation whose only owner is gone. The organisation
// is left without an owner until OperatorSetOwner names one.
func (s *Store) OperatorRemoveMember(ctx context.Context, org uuid.UUID, issuer, sub string) error {
	return s.inTx(ctx, func(t *txn) error {
		if err := t.scope("app.identity_issuer", issuer, "app.identity_sub", sub); err != nil {
			return err
		}
		var pid uuid.UUID
		if err := t.QueryRow(t.ctx, `select id from resonans_app.people where issuer = $1 and sub = $2`, issuer, sub).Scan(&pid); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return fmt.Errorf("orgs: find person: %w", err)
		}
		if err := t.scope("app.org_id", org.String()); err != nil {
			return err
		}
		tag, err := t.Exec(t.ctx, `delete from resonans_app.org_members where org_id = $1 and person_id = $2`, org, pid)
		if err == nil && tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return err
	})
}

// GrantResult is what OperatorGrant did.
type GrantResult struct {
	PersonID      uuid.UUID
	PersonCreated bool
	Disabled      bool
}

// OperatorGrant makes an identity an admin of a project and a member of its
// organisation: `resotone admin grant`, the operator's way to a first admin.
// Idempotent; a role is only raised.
func (s *Store) OperatorGrant(ctx context.Context, project uuid.UUID, id auth.Identity) (GrantResult, error) {
	var res GrantResult
	err := s.inTx(ctx, func(t *txn) error {
		if err := t.scope("app.identity_issuer", id.Issuer, "app.identity_sub", id.Sub); err != nil {
			return err
		}
		var existed bool
		if err := t.QueryRow(t.ctx, `select exists (select 1 from resonans_app.people where issuer = $1 and sub = $2)`,
			id.Issuer, id.Sub).Scan(&existed); err != nil {
			return fmt.Errorf("orgs: find person: %w", err)
		}
		pid, err := t.personAt(auth.Identity{Issuer: id.Issuer, Sub: id.Sub}, false)
		if err != nil {
			return err
		}
		res.PersonID, res.PersonCreated = pid, !existed
		if err := t.scope("app.tenant_id", project.String()); err != nil {
			return err
		}
		var org uuid.UUID
		if err := t.QueryRow(t.ctx, `select org_id from resonans_app.projects where id = $1`, project).Scan(&org); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("%w: no project %s; create it with `resotone admin project-create --id`", ErrNotFound, project)
			}
			return fmt.Errorf("orgs: read project: %w", err)
		}
		if err := t.scope("app.tenant_id", project.String(), "app.org_id", org.String()); err != nil {
			return err
		}
		if _, err := t.Exec(t.ctx, `insert into resonans_app.org_members (org_id, person_id, role, source) values ($1, $2, 'member', 'operator')
			on conflict (org_id, person_id) do nothing`, org, pid); err != nil {
			return fmt.Errorf("orgs: add member: %w", err)
		}
		if _, err := t.Exec(t.ctx, `insert into resonans_app.project_members (project_id, org_id, person_id, role, source)
			values ($1, $2, $3, 'admin', 'operator')
			on conflict (project_id, person_id) do update set role = 'admin', updated_at = now()`, project, org, pid); err != nil {
			return fmt.Errorf("orgs: grant: %w", err)
		}
		var omStatus, pmStatus string
		if err := t.QueryRow(t.ctx, `select (select status from resonans_app.org_members where org_id = $1 and person_id = $3),
			(select status from resonans_app.project_members where project_id = $2 and person_id = $3)`,
			org, project, pid).Scan(&omStatus, &pmStatus); err != nil {
			return fmt.Errorf("orgs: read status: %w", err)
		}
		res.Disabled = omStatus == "disabled" || pmStatus == "disabled"
		return nil
	})
	return res, err
}

// LiveKeys is a key store whose keys verify only while their project is live:
// a key of a deleted project stops authenticating at once. A key whose project
// has no row (written before this release) keeps working.
type LiveKeys struct {
	users.KeyAdmin
	Projects *Store
}

// VerifyKey verifies the key, then its project.
func (k LiveKeys) VerifyKey(ctx context.Context, key string) (auth.Actor, error) {
	actor, err := k.KeyAdmin.VerifyKey(ctx, key)
	if err != nil {
		return actor, err
	}
	project, err := uuid.Parse(actor.Tenant)
	if err != nil {
		return auth.Actor{}, auth.ErrInvalidKey
	}
	state, err := k.Projects.State(ctx, project)
	if err != nil {
		return auth.Actor{}, err
	}
	if state == ProjectDeleted {
		return auth.Actor{}, auth.ErrInvalidKey
	}
	return actor, nil
}

// Deleted reports whether a project was deleted (it or its organisation). A
// project without a row is not deleted. For delivery and the dispatcher.
func (s *Store) Deleted(ctx context.Context, project uuid.UUID) (bool, error) {
	st, err := s.State(ctx, project)
	return st == ProjectDeleted, err
}
