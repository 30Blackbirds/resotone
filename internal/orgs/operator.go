package orgs

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/30blackbirds/resotone/internal/activity"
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
			err = errSlugTaken(slug, "")
		}
		return uuid.Nil, false, err
	}
	t.noteOrganisation(activity.OrganisationCreated, id, name)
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

// orgDeleted reports whether org was deleted, under a scope that sees it; an
// organisation that does not exist is ErrNotFound.
func (t *txn) orgDeleted(org uuid.UUID) (bool, error) {
	var deleted bool
	err := t.QueryRow(t.ctx, `select deleted_at is not null from resonans_app.organisations where id = $1`, org).Scan(&deleted)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, ErrNotFound
	}
	if err != nil {
		return false, fmt.Errorf("orgs: read organisation: %w", err)
	}
	return deleted, nil
}

// lockLiveOrg locks an organisation and leaves its scope set; one that does not
// exist or was deleted is ErrNotFound.
func (t *txn) lockLiveOrg(org uuid.UUID) error {
	if err := t.lockOrgs(org); err != nil {
		return err
	}
	deleted, err := t.orgDeleted(org)
	if err == nil && deleted {
		return ErrNotFound
	}
	return err
}

// makeOwner makes a person an active owner, whatever they were, and withdraws
// the organisation's open invitations to them.
func (t *txn) makeOwner(org uuid.UUID, id auth.Identity) error {
	if err := t.lockOrgs(org); err != nil {
		return err
	}
	pid, err := t.personAt(id, false)
	if err != nil {
		return err
	}
	if err := t.scope("app.org_id", org.String()); err != nil {
		return err
	}
	had, status, err := t.target(org, pid)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return err
	}
	_, err = t.Exec(t.ctx, `insert into resonans_app.org_members (org_id, person_id, role, source) values ($1, $2, 'owner', 'operator')
		on conflict (org_id, person_id) do update set role = 'owner', status = 'active', updated_at = now()`, org, pid)
	if err != nil {
		return fmt.Errorf("orgs: make owner: %w", err)
	}
	t.noteOrgRole(org, pid, had, OrgOwner)
	if status == memberStatus(true) {
		t.noteStatus(activity.OrgMemberDisabled, activity.OrgMemberEnabled, org, pid, memberStatus(false))
	}
	_, err = t.withdrawInvitations(org, pid)
	return err
}

// OperatorSetOwner makes a person an active owner of an organisation: the way
// out of an organisation without one (after an upgrade of several tenants, or
// when the last owner left).
func (s *Store) OperatorSetOwner(ctx context.Context, org uuid.UUID, id auth.Identity) error {
	return s.inTx(ctx, func(t *txn) error { return t.makeOwner(org, id) })
}

// OperatorInvite invites an address to a live organisation, under the rules of
// CreateInvitation but with nobody as the inviter, so the operator can give an
// organisation its first owner before anybody has an account. With replace it
// takes the place of the open invitation to the address, if there is one, and
// keeps its project roles.
func (s *Store) OperatorInvite(ctx context.Context, org uuid.UUID, email, orgRole string, replace bool) (Invitation, error) {
	email, role, err := invitee(email, orgRole)
	if err != nil {
		return Invitation{}, err
	}
	var out Invitation
	err = s.inTx(ctx, func(t *txn) error {
		if err := t.lockLiveOrg(org); err != nil {
			return err
		}
		var grants []Grant
		var replaced *Invitation
		if replace {
			old, err := t.lockInvitation(`i.org_id = $1 and i.email = $2 and `+openInvitation, org, email)
			if err == nil {
				old, err = t.revoke(old)
				grants = slices.DeleteFunc(slices.Clone(old.Grants), func(g Grant) bool { return g.Gone })
				replaced = &old
			}
			if err != nil && !errors.Is(err, ErrNotFound) {
				return err
			}
		}
		out, err = t.newInvitation(org, email, role, nil, DefaultInvitationDays, grants, replaced)
		if errors.Is(err, errAlreadyInvited) {
			return fmt.Errorf("%w; --replace makes a new link and ends the earlier one", err)
		}
		return err
	})
	return out, err
}

// OperatorRenameOrg renames an organisation and, optionally, changes its
// address. It reports whether anything changed: a second run changes nothing.
func (s *Store) OperatorRenameOrg(ctx context.Context, org uuid.UUID, name, slug string) (bool, error) {
	if name != "" {
		var err error
		if name, err = NormalizeName(name); err != nil {
			return false, err
		}
	}
	changed := false
	err := s.inTx(ctx, func(t *txn) error {
		if err := t.lockOrgs(org); err != nil {
			return err
		}
		var oldName, oldSlug string
		if err := t.QueryRow(t.ctx, `select name, slug from resonans_app.organisations where id = $1`, org).Scan(&oldName, &oldSlug); err != nil {
			return fmt.Errorf("orgs: read organisation: %w", err)
		}
		if name == "" {
			name = oldName
		}
		if slug != "" && slug != oldSlug {
			if err := t.changeOrgSlug(org, slug); err != nil {
				return err
			}
			changed = true
		}
		changed = changed || name != oldName
		if !changed {
			return nil
		}
		if _, err := t.Exec(t.ctx, `update resonans_app.organisations set name = $2, version = version + 1, updated_at = now() where id = $1`, org, name); err != nil {
			return fmt.Errorf("orgs: rename: %w", err)
		}
		if slug == "" {
			slug = oldSlug
		}
		t.noteOrganisationChange(org, oldName, oldSlug, name, slug)
		return nil
	})
	return changed && err == nil, err
}

// OperatorRestoreOrg clears an organisation's deletion. It reports whether the
// organisation was deleted: a live one is left as it is.
func (s *Store) OperatorRestoreOrg(ctx context.Context, org uuid.UUID) (bool, error) {
	deleted := false
	err := s.inTx(ctx, func(t *txn) error {
		if err := t.lockOrgs(org); err != nil {
			return err
		}
		var err error
		if deleted, err = t.orgDeleted(org); err != nil || !deleted {
			return err
		}
		var name string
		if err := t.QueryRow(t.ctx, `update resonans_app.organisations set deleted_at = null, version = version + 1, updated_at = now()
			where id = $1 returning name`, org).Scan(&name); err != nil {
			return fmt.Errorf("orgs: restore: %w", err)
		}
		t.noteOrganisation(activity.OrganisationRestored, org, name)
		return nil
	})
	return deleted && err == nil, err
}

// projectRow is a project as it is stored, whoever asks.
type projectRow struct {
	org     uuid.UUID
	name    string
	slug    string
	deleted bool
	copying bool
}

// readProject reads a project and locks it, with its organisation and the
// ones in also, unless it is only looked at. One that is still being copied is
// not there to be locked: only the job that makes it changes it. It leaves the project's and its
// organisation's scope set.
func (t *txn) readProject(project uuid.UUID, lock bool, also ...uuid.UUID) (projectRow, error) {
	var p projectRow
	read := func() error {
		if err := t.scope("app.tenant_id", project.String()); err != nil {
			return err
		}
		err := t.QueryRow(t.ctx, `select org_id, name, slug, deleted_at is not null, copying_from is not null from resonans_app.projects where id = $1`, project).
			Scan(&p.org, &p.name, &p.slug, &p.deleted, &p.copying)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("orgs: read project: %w", err)
		}
		return nil
	}
	if err := read(); err != nil {
		return p, err
	}
	if lock {
		if p.copying {
			return p, errCopying
		}
		if err := t.lockProject(project, p.org, also...); err != nil {
			return p, err
		}
		if err := read(); err != nil {
			return p, err
		}
	}
	return p, t.scope("app.tenant_id", project.String(), "app.org_id", p.org.String())
}

// OperatorDeletedOrganisations lists the deleted organisations, the latest
// first, with what org-restore and org-purge need.
func (s *Store) OperatorDeletedOrganisations(ctx context.Context) ([]Organisation, error) {
	var out []Organisation
	err := s.inTx(ctx, func(t *txn) error {
		if err := t.scope("app.operator", "on"); err != nil {
			return err
		}
		rows, err := t.Query(t.ctx, `select id, name, slug, deleted_at from resonans_app.organisations
			where deleted_at is not null order by deleted_at desc, id`)
		if err != nil {
			return fmt.Errorf("orgs: deleted organisations: %w", err)
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (Organisation, error) {
			var o Organisation
			return o, r.Scan(&o.ID, &o.Name, &o.Slug, &o.DeletedAt)
		})
		return err
	})
	return out, err
}

// DeletedProject is a deleted project as the operator lists it.
type DeletedProject struct {
	Project
	Org string // its organisation's address
}

// OperatorDeletedProjects lists the deleted projects, the latest first: of one
// organisation, or of all with uuid.Nil. A project of a deleted organisation
// that was not deleted itself is not among them.
func (s *Store) OperatorDeletedProjects(ctx context.Context, org uuid.UUID) ([]DeletedProject, error) {
	var out []DeletedProject
	err := s.inTx(ctx, func(t *txn) error {
		if err := t.scope("app.operator", "on"); err != nil {
			return err
		}
		rows, err := t.Query(t.ctx, `select `+projectCols+`, o.slug
			from resonans_app.projects p join resonans_app.organisations o on o.id = p.org_id
			where p.deleted_at is not null and ($1 = '00000000-0000-0000-0000-000000000000'::uuid or p.org_id = $1)
			order by p.deleted_at desc, p.id`, org)
		if err != nil {
			return fmt.Errorf("orgs: deleted projects: %w", err)
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (DeletedProject, error) {
			var p DeletedProject
			p.Project, err = scanProjectAnd(r, &p.Org)
			return p, err
		})
		return err
	})
	return out, err
}

// OperatorRestoreProject clears a project's deletion; not while its
// organisation is deleted. It reports whether the project was deleted: a live
// one is left as it is.
func (s *Store) OperatorRestoreProject(ctx context.Context, project uuid.UUID) (bool, error) {
	var p projectRow
	err := s.inTx(ctx, func(t *txn) error {
		var err error
		if p, err = t.readProject(project, true); err != nil {
			return err
		}
		if _, err = t.restoreProject(p.org, project, p.deleted, nil); errors.Is(err, errNotDeleted) {
			return nil
		}
		return err
	})
	return p.deleted && err == nil, err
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
	slug, derived, err := projectSlugInput(name, slug)
	if err != nil {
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
		if err := t.lockLiveOrg(org); err != nil {
			return err
		}
		if err := t.insertProject(id, org, name, slug, derived, nil); err != nil {
			return err
		}
		created = true
		t.noteProject(activity.ProjectCreated, org, id, name)
		return t.insertSettings(id, siteSettings{})
	})
	if err == nil && created {
		err = s.started(ctx, id)
	}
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
// the same rules as MoveProject, minus the ownership check. A project that is
// in the organisation already is left as it is, so a second run changes
// nothing; the Move then has the same From and To. A deleted target is a
// conflict, since the operator, unlike a caller of the API, may know that it
// is there.
func (s *Store) OperatorMoveProject(ctx context.Context, project, to uuid.UUID, o MoveOptions) (Move, error) {
	mv, err := newMove(project, to, o)
	if err != nil {
		return mv, err
	}
	err = s.inTx(ctx, func(t *txn) error {
		p, err := t.readProject(project, !o.DryRun, to)
		if err != nil {
			return err
		}
		if err := t.scope("app.org_id", to.String()); err != nil {
			return err
		}
		if deleted, err := t.orgDeleted(to); err != nil {
			return err
		} else if deleted {
			return errOrgDeleted
		}
		if p.org == to {
			if o.Slug != "" && o.Slug != p.slug {
				return conflict("the project is already in that organisation, at the address %q; a move there does not change the address", p.slug)
			}
			mv.From, mv.Slug = to, p.slug
			return nil
		}
		if err := t.describe(&mv, p.org, p.slug); err != nil || o.DryRun {
			return err
		}
		return t.relocate(&mv, relocation{
			addMissing: o.AddMissing, hint: "pass --add-missing-members", source: "operator",
		})
	})
	return mv, err
}

// Erasure is what OperatorErasePerson did.
type Erasure struct {
	// Found is false when no such identity exists.
	Found bool
	// Ownerless are the organisations left without an active owner.
	Ownerless []uuid.UUID
}

// OperatorErasePerson removes a person from every organisation and project and
// erases their personal data. While they are the last active owner of any
// organisation, a deleted one included, it is a conflict that names each, and
// nothing changes, unless lastOwner is set.
func (s *Store) OperatorErasePerson(ctx context.Context, issuer, sub string, lastOwner bool) (Erasure, error) {
	var out Erasure
	err := s.inTx(ctx, func(t *txn) error {
		pid, err := t.personByIdentity(issuer, sub)
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		out.Found = true
		if err := t.scope("app.person_id", pid.String()); err != nil {
			return err
		}
		orgs, err := t.idsWhere(`select org_id from resonans_app.org_members where person_id = $1`, pid)
		if err != nil {
			return err
		}
		if err := t.lockOrgs(orgs...); err != nil && Status(err) == 0 {
			return err // a deleted organisation loses the member too
		}
		var names []string
		for _, o := range orgs {
			if err := t.scope("app.org_id", o.String()); err != nil {
				return err
			}
			if err := t.guardActiveOwner(o, pid); errors.Is(err, errLastOwner) {
				name, err := t.texts(`select name || ' (' || slug || ')' from resonans_app.organisations where id = $1`, o)
				if err != nil {
					return fmt.Errorf("orgs: read organisation: %w", err)
				}
				out.Ownerless, names = append(out.Ownerless, o), append(names, name...)
			} else if err != nil && !errors.Is(err, ErrNotFound) {
				return err // not found: they left while this waited for the lock
			}
			if err := t.dropMember(o, pid, false, &Removal{}); err != nil {
				return err
			}
		}
		if len(names) > 0 && !lastOwner {
			return coded("last_owner", conflict("last owner of %s: name another owner with org-owner first, or pass --last-owner",
				strings.Join(names, ", ")))
		}
		_, err = t.eraseIfAlone(pid)
		return err
	})
	if err != nil {
		return Erasure{}, err
	}
	return out, nil
}

// personByIdentity finds the person of an identity under its own scope, or is
// ErrNotFound.
func (t *txn) personByIdentity(issuer, sub string) (uuid.UUID, error) {
	if err := t.scope("app.identity_issuer", issuer, "app.identity_sub", sub); err != nil {
		return uuid.Nil, err
	}
	var pid uuid.UUID
	err := t.QueryRow(t.ctx, `select id from resonans_app.people where issuer = $1 and sub = $2`, issuer, sub).Scan(&pid)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, ErrNotFound
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("orgs: find person: %w", err)
	}
	return pid, nil
}

// OperatorRemoveMember removes a member, an owner too. The last active owner is
// a conflict unless lastOwner is set: the recovery path for an organisation
// whose only owner is gone, which is then without one until OperatorSetOwner
// names one.
func (s *Store) OperatorRemoveMember(ctx context.Context, org uuid.UUID, issuer, sub string, lastOwner bool) error {
	return s.inTx(ctx, func(t *txn) error {
		if err := t.lockOrgs(org); err != nil {
			return err
		}
		pid, err := t.personByIdentity(issuer, sub)
		if err != nil {
			return err
		}
		if err := t.scope("app.org_id", org.String()); err != nil {
			return err
		}
		if err := t.guardActiveOwner(org, pid); err != nil && (!lastOwner || !errors.Is(err, errLastOwner)) {
			return err
		}
		return t.dropMember(org, pid, false, &Removal{})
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
		p, err := t.readProject(project, true)
		if errors.Is(err, ErrNotFound) {
			return fmt.Errorf("%w: no project %s; create it with `resotone admin project-create --id`", ErrNotFound, project)
		}
		if err != nil {
			return err
		}
		_, err = t.personByIdentity(id.Issuer, id.Sub)
		existed := err == nil
		if err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
		pid, err := t.personAt(auth.Identity{Issuer: id.Issuer, Sub: id.Sub}, false)
		if err != nil {
			return err
		}
		res.PersonID, res.PersonCreated = pid, !existed
		org := p.org
		if err := t.scope("app.tenant_id", project.String(), "app.org_id", org.String()); err != nil {
			return err
		}
		if err := t.addMember(org, pid, newMember{role: OrgMember, source: "operator"}); err != nil {
			return err
		}
		var was *string
		if err := t.QueryRow(t.ctx, `with old as (select role from resonans_app.project_members where project_id = $1 and person_id = $3)
			insert into resonans_app.project_members (project_id, org_id, person_id, role, source)
			values ($1, $2, $3, 'admin', 'operator')
			on conflict (project_id, person_id) do update set role = 'admin', updated_at = now()
			returning (select role from old)`, project, org, pid).Scan(&was); err != nil {
			return fmt.Errorf("orgs: grant: %w", err)
		}
		t.noteProjectRole(project, pid, was, auth.RoleAdmin.String())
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
	Projects KeyProjects
}

// KeyProjects is what LiveKeys asks about a key's project; *Store answers it.
type KeyProjects interface {
	// Closed reports whether the project was deleted, or is still being copied.
	Closed(ctx context.Context, project uuid.UUID) (bool, error)
	// MemberNames are the names of the people among ids who belong to the
	// project's organisation; ok is false for a project without one.
	MemberNames(ctx context.Context, project uuid.UUID, ids []uuid.UUID) (names map[uuid.UUID]string, ok bool, err error)
}

var _ KeyProjects = (*Store)(nil)

// ListKeys lists the keys with who made each: the name of a member of the
// project's organisation, and only that they are a former member otherwise.
func (k LiveKeys) ListKeys(ctx context.Context, project uuid.UUID) ([]users.APIKey, error) {
	keys, err := k.KeyAdmin.ListKeys(ctx, project)
	if err != nil {
		return nil, err
	}
	var ids []uuid.UUID
	for _, key := range keys {
		if key.CreatedBy != nil {
			ids = append(ids, *key.CreatedBy)
		}
	}
	if len(ids) == 0 {
		return keys, nil
	}
	names, ok, err := k.Projects.MemberNames(ctx, project, ids)
	if err != nil || !ok {
		return keys, err
	}
	for i, key := range keys {
		if key.CreatedBy != nil {
			var member bool
			keys[i].CreatorName, member = names[*key.CreatedBy]
			keys[i].CreatorFormerMember = !member
		}
	}
	return keys, nil
}

// VerifyKey verifies the key, then its project.
func (k LiveKeys) VerifyKey(ctx context.Context, key string) (auth.Actor, error) {
	return k.live(ctx, key, k.KeyAdmin.VerifyKey)
}

// VerifyDeliveryKey verifies the key, then its project.
func (k LiveKeys) VerifyDeliveryKey(ctx context.Context, key string) (auth.Actor, error) {
	return k.live(ctx, key, k.KeyAdmin.VerifyDeliveryKey)
}

func (k LiveKeys) live(ctx context.Context, key string, verify func(context.Context, string) (auth.Actor, error)) (auth.Actor, error) {
	actor, err := verify(ctx, key)
	if err != nil {
		return actor, err
	}
	project, err := uuid.Parse(actor.Tenant)
	if err != nil {
		return auth.Actor{}, auth.ErrInvalidKey
	}
	closed, err := k.Projects.Closed(ctx, project)
	if err != nil {
		return auth.Actor{}, err
	}
	if closed {
		return auth.Actor{}, auth.ErrInvalidKey
	}
	return actor, nil
}

// Closed reports whether a project was deleted (it or its organisation), or is
// still being copied. A project without a row is not closed. For delivery and the dispatcher.
func (s *Store) Closed(ctx context.Context, project uuid.UUID) (bool, error) {
	st, err := s.State(ctx, project)
	return st == ProjectDeleted || st == ProjectIsCopying, err
}

// MemberNames implements KeyProjects.
func (s *Store) MemberNames(ctx context.Context, project uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]string, bool, error) {
	var names map[uuid.UUID]string
	found := false
	err := s.inTx(ctx, func(t *txn) error {
		p, err := t.readProject(project, false)
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		found = true
		members, err := t.idsWhere(`select person_id from resonans_app.org_members where org_id = $1 and person_id = any($2)`, p.org, ids)
		if err != nil {
			return err
		}
		names, err = t.names(members)
		return err
	})
	return names, found, err
}
