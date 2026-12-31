package orgs

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/auth"
)

// claimOrgSlug reserves an organisation address for org. It is the address
// table's primary key that refuses an address any organisation ever had, so the
// answer does not depend on which rows the scope can see. An address the
// organisation itself had before is given back to it.
func (t *txn) claimOrgSlug(org uuid.UUID, slug string) (bool, error) {
	tag, err := t.Exec(t.ctx, `insert into resonans_app.organisation_slugs (slug, org_id) values ($1, $2)
		on conflict (slug) do nothing`, slug, org)
	if err != nil {
		return false, fmt.Errorf("orgs: reserve slug: %w", err)
	}
	if tag.RowsAffected() == 1 {
		return true, nil
	}
	var mine bool
	err = t.QueryRow(t.ctx, `select exists (select 1 from resonans_app.organisation_slugs where slug = $1 and org_id = $2)`,
		slug, org).Scan(&mine)
	return mine, err
}

// changeOrgSlug moves org to a new address it asked for; the old one stays
// reserved to it.
func (t *txn) changeOrgSlug(org uuid.UUID, slug string) error {
	if err := CheckOrgSlug(slug); err != nil {
		return err
	}
	ok, err := t.claimOrgSlug(org, slug)
	if err != nil {
		return err
	}
	if !ok {
		return errSlugTaken(slug, "")
	}
	if _, err := t.Exec(t.ctx, `update resonans_app.organisations set slug = $2 where id = $1`, org, slug); err != nil {
		return fmt.Errorf("orgs: change slug: %w", err)
	}
	return nil
}

// CreateOrganisation creates an organisation with the caller as its owner. The
// id is minted here; a client never chooses it. Without a slug one is derived
// from the name.
func (s *Store) CreateOrganisation(ctx context.Context, caller uuid.UUID, name, slug string) (Organisation, error) {
	name, err := NormalizeName(name)
	if err != nil {
		return Organisation{}, err
	}
	derived := slug == ""
	if derived {
		slug = SlugFromName(name)
		if slug == "" || reservedSlugs[slug] {
			slug = "org-" + uuid.NewString()[:8]
		}
	} else if err := CheckOrgSlug(slug); err != nil {
		return Organisation{}, err
	}
	// The caller becomes its owner, a role they could not use.
	if err := secondStep(ctx, OrgOwner); err != nil {
		return Organisation{}, err
	}
	var out Organisation
	err = s.inTx(ctx, func(t *txn) error {
		if err := t.scope("app.person_id", caller.String()); err != nil {
			return err
		}
		if err := t.orgCap(caller); err != nil {
			return err
		}
		id := uuid.New()
		if err := t.scope("app.org_id", id.String(), "app.person_id", caller.String()); err != nil {
			return err
		}
		if _, err := t.Exec(t.ctx, `insert into resonans_app.organisations (id, name, slug, created_by, updated_by)
			values ($1, $2, '', $3, $3)`, id, name, caller); err != nil {
			return fmt.Errorf("orgs: insert organisation: %w", err)
		}
		chosen, err := pickSlug(slug, derived, "", func(c string) (bool, error) { return t.claimOrgSlug(id, c) })
		if err != nil {
			return err
		}
		if _, err := t.Exec(t.ctx, `update resonans_app.organisations set slug = $2 where id = $1`, id, chosen); err != nil {
			return fmt.Errorf("orgs: set slug: %w", err)
		}
		if _, err := t.Exec(t.ctx, `insert into resonans_app.org_members (org_id, person_id, role, source, created_by, updated_by)
			values ($1, $2, 'owner', 'creator', $2, $2)`, id, caller); err != nil {
			return fmt.Errorf("orgs: insert owner: %w", err)
		}
		t.noteOrganisation(activity.OrganisationCreated, id, name)
		out, err = t.organisation(id, "owner")
		return err
	})
	return out, err
}

// organisation reads one organisation under its own scope, with the counts.
func (t *txn) organisation(id uuid.UUID, role string) (Organisation, error) {
	o := Organisation{Role: role}
	err := t.QueryRow(t.ctx, `
		select o.id, o.name, o.slug, o.version, o.created_at, o.deleted_at,
		       (select count(*) from resonans_app.projects p where p.org_id = o.id and p.deleted_at is null),
		       (select count(*) from resonans_app.org_members m where m.org_id = o.id)
		from resonans_app.organisations o where o.id = $1`, id).Scan(
		&o.ID, &o.Name, &o.Slug, &o.Version, &o.CreatedAt, &o.DeletedAt, &o.ProjectCount, &o.MemberCount)
	if errors.Is(err, pgx.ErrNoRows) {
		return o, ErrNotFound
	}
	if err != nil {
		return o, fmt.Errorf("orgs: read organisation: %w", err)
	}
	return o, nil
}

// ListOrganisations lists the organisations the caller belongs to, one page of
// them, and how many there are in all. With deleted, the deleted ones the
// caller owns instead.
func (s *Store) ListOrganisations(ctx context.Context, caller uuid.UUID, deleted bool, page Page) ([]Organisation, int, error) {
	out, total := []Organisation{}, 0
	err := s.inTx(ctx, func(t *txn) error {
		if err := t.scope("app.person_id", caller.String()); err != nil {
			return err
		}
		rows, err := t.Query(t.ctx, `select m.org_id, m.role from resonans_app.org_members m
			join resonans_app.organisations o on o.id = m.org_id
			where m.person_id = $1 and m.status = 'active' and (o.deleted_at is not null) = $2
			  and (not $2 or m.role = 'owner')
			order by o.name, o.id`, caller, deleted)
		if err != nil {
			return fmt.Errorf("orgs: list organisations: %w", err)
		}
		type mem struct {
			id   uuid.UUID
			role string
		}
		ms, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (mem, error) {
			var m mem
			return m, r.Scan(&m.id, &m.role)
		})
		if err != nil {
			return fmt.Errorf("orgs: scan organisations: %w", err)
		}
		total = len(ms)
		if deleted && total > 0 { // an owner's list
			if err := secondStep(ctx, OrgOwner); err != nil {
				return err
			}
		}
		for _, m := range pageOf(ms, page) {
			if err := t.scope("app.org_id", m.id.String()); err != nil {
				return err
			}
			o, err := t.organisation(m.id, m.role)
			if err != nil {
				return err
			}
			out = append(out, o)
		}
		return nil
	})
	return out, total, err
}

// GetOrganisation reads one organisation the caller belongs to.
func (s *Store) GetOrganisation(ctx context.Context, caller, org uuid.UUID) (Organisation, error) {
	var out Organisation
	err := s.inTx(ctx, func(t *txn) error {
		m, err := t.requireOrg(org, caller, OrgMember, false)
		if err != nil {
			return err
		}
		out, err = t.organisation(org, m.role.String())
		return err
	})
	return out, err
}

// OrgPatch is a change to an organisation; a nil field is left alone. Version,
// when set, must be the organisation's current version (If-Match).
type OrgPatch struct {
	Name    *string `json:"name"`
	Slug    *string `json:"slug"`
	Version *int    `json:"-"`
}

// UpdateOrganisation renames an organisation (admin) or changes its address
// (owner). The old address stays reserved to it.
func (s *Store) UpdateOrganisation(ctx context.Context, caller, org uuid.UUID, p OrgPatch) (Organisation, error) {
	var out Organisation
	err := s.inTx(ctx, func(t *txn) error {
		m, err := t.changeOrg(org, caller, OrgAdmin, false)
		if err != nil {
			return err
		}
		if p.Version != nil && *p.Version != m.version {
			return ErrPrecondition
		}
		if p.Name != nil {
			name, err := NormalizeName(*p.Name)
			if err != nil {
				return err
			}
			if _, err := t.Exec(t.ctx, `update resonans_app.organisations set name = $2 where id = $1 and name <> $2`, org, name); err != nil {
				return fmt.Errorf("orgs: rename: %w", err)
			}
		}
		if p.Slug != nil && *p.Slug != m.orgSlug {
			if m.role < OrgOwner {
				return forbidden("changing the slug requires organisation role owner")
			}
			if err := t.changeOrgSlug(org, *p.Slug); err != nil {
				return err
			}
		}
		if _, err := t.Exec(t.ctx, `update resonans_app.organisations set version = version + 1, updated_at = now(), updated_by = $2
			where id = $1`, org, caller); err != nil {
			return fmt.Errorf("orgs: bump version: %w", err)
		}
		if out, err = t.organisation(org, m.role.String()); err != nil {
			return err
		}
		t.noteOrganisationChange(org, m.orgName, m.orgSlug, out.Name, out.Slug)
		return nil
	})
	return out, err
}

// DeleteOrganisation soft-deletes an organisation. Owner only, the address
// typed back as confirm, and only once it holds no project: a project is
// deleted (and later purged) on its own first. version, when set, must be the
// organisation's current version (If-Match).
func (s *Store) DeleteOrganisation(ctx context.Context, caller, org uuid.UUID, confirm string, version *int) error {
	return s.inTx(ctx, func(t *txn) error {
		m, err := t.changeOrg(org, caller, OrgOwner, false)
		if err != nil {
			return err
		}
		if version != nil && *version != m.version {
			return ErrPrecondition
		}
		if confirm != m.orgSlug {
			return invalid("confirm must be the organisation's slug")
		}
		var n int
		if err := t.QueryRow(t.ctx, `select count(*) from resonans_app.projects where org_id = $1`, org).Scan(&n); err != nil {
			return fmt.Errorf("orgs: count projects: %w", err)
		}
		if n > 0 {
			return conflict("the organisation still has %d project(s); delete or move them first", n)
		}
		if _, err := t.Exec(t.ctx, `update resonans_app.organisations set deleted_at = now(), updated_at = now(), updated_by = $2,
			version = version + 1 where id = $1`, org, caller); err != nil {
			return fmt.Errorf("orgs: delete organisation: %w", err)
		}
		t.noteOrganisation(activity.OrganisationDeleted, org, m.orgName)
		return nil
	})
}

// RestoreOrganisation brings a deleted organisation back. Owner only.
func (s *Store) RestoreOrganisation(ctx context.Context, caller, org uuid.UUID) (Organisation, error) {
	var out Organisation
	err := s.inTx(ctx, func(t *txn) error {
		m, err := t.changeOrg(org, caller, OrgOwner, true)
		if err != nil {
			return err
		}
		if !m.deleted {
			return conflict("the organisation is not deleted")
		}
		if _, err := t.Exec(t.ctx, `update resonans_app.organisations set deleted_at = null, updated_at = now(), updated_by = $2,
			version = version + 1 where id = $1`, org, caller); err != nil {
			return fmt.Errorf("orgs: restore: %w", err)
		}
		t.noteOrganisation(activity.OrganisationRestored, org, m.orgName)
		out, err = t.organisation(org, m.role.String())
		return err
	})
	return out, err
}

// Me is the signed-in person and everything they belong to.
type Me struct {
	Person      MePerson     `json:"person"`
	Orgs        []MeOrg      `json:"orgs"`
	Invitations []Invitation `json:"invitations"`
	// Accepted is what this very request accepted for a person who belonged to
	// nothing: their open invitations (US-R037).
	Accepted []Acceptance `json:"accepted,omitempty"`
	// Truncated is set when the person holds more projects than one answer
	// carries (MaxMeProjects); the rest come from GET /api/v1/projects.
	Truncated bool `json:"truncated"`
	// SecondStep is whether this sign-in used a second step: used or missing.
	// Absent when the installation does not require one.
	SecondStep string `json:"secondStep,omitempty"`
}

// markSecondStep says, for a person whose installation requires a second
// sign-in step, whether they used it and what they cannot use without it, so
// that Studio need not be refused first (US-R015).
func (me *Me) markSecondStep(a auth.Actor) {
	if !a.SecondStepRequired {
		return
	}
	me.SecondStep = a.SecondStep.String()
	for i := range me.Orgs {
		o := &me.Orgs[i]
		role, _ := ParseOrgRole(o.Role)
		o.NeedsSecondStep = a.LacksSecondStep() && role.NeedsSecondStep()
		for j := range o.Projects {
			role, _ := auth.ParseRole(o.Projects[j].Role)
			o.Projects[j].NeedsSecondStep = a.LacksSecondStep() && role.NeedsSecondStep()
		}
	}
}

// MePerson is the person part of Me.
type MePerson struct {
	ID          uuid.UUID `json:"id"`
	DisplayName string    `json:"displayName"`
	Email       string    `json:"email,omitempty"`
	// Language is the interface language the person chose, a tag like "da";
	// absent while they follow the installation's (US-R011).
	Language string `json:"language,omitempty"`
}

// MeOrg is one organisation in Me, with the projects the person can open.
type MeOrg struct {
	ID       uuid.UUID `json:"id"`
	Name     string    `json:"name"`
	Slug     string    `json:"slug"`
	Role     string    `json:"role"`
	Status   string    `json:"status"`
	Projects []Project `json:"projects"`
	// NeedsSecondStep is set when the role here cannot be used until the
	// person has used a second sign-in step.
	NeedsSecondStep bool `json:"needsSecondStep,omitempty"`
}

// Me returns the caller, their organisations and projects, and, when email is a
// verified address, the open invitations to it.
func (s *Store) Me(ctx context.Context, caller uuid.UUID, email string) (Me, error) {
	me := Me{Orgs: []MeOrg{}, Invitations: []Invitation{}}
	err := s.inTx(ctx, func(t *txn) error {
		if err := t.scope("app.person_id", caller.String()); err != nil {
			return err
		}
		if err := t.QueryRow(t.ctx, `select id, display_name, coalesce(email, ''), coalesce(language, '')
			from resonans_app.people where id = $1`, caller).Scan(
			&me.Person.ID, &me.Person.DisplayName, &me.Person.Email, &me.Person.Language); err != nil {
			return fmt.Errorf("orgs: read person: %w", err)
		}
		rows, err := t.Query(t.ctx, `select o.id, o.name, o.slug, m.role, m.status
			from resonans_app.org_members m join resonans_app.organisations o on o.id = m.org_id
			where m.person_id = $1 and o.deleted_at is null order by o.name, o.id`, caller)
		if err != nil {
			return fmt.Errorf("orgs: my organisations: %w", err)
		}
		me.Orgs, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (MeOrg, error) {
			o := MeOrg{Projects: []Project{}}
			return o, r.Scan(&o.ID, &o.Name, &o.Slug, &o.Role, &o.Status)
		})
		if err != nil {
			return fmt.Errorf("orgs: scan organisations: %w", err)
		}
		projects, err := t.myProjects(caller)
		if err != nil {
			return err
		}
		me.Truncated = len(projects) > MaxMeProjects
		projects = pageOf(projects, Page{Limit: MaxMeProjects})
		for i := range me.Orgs {
			if me.Orgs[i].Status != "active" {
				continue // a disabled membership opens nothing
			}
			for _, p := range projects {
				if p.OrgID == me.Orgs[i].ID {
					me.Orgs[i].Projects = append(me.Orgs[i].Projects, p)
				}
			}
		}
		if email, ok := normalizeEmail(email); ok {
			invs, err := t.myInvitations(email)
			if err != nil {
				return err
			}
			me.Invitations = invs
		}
		return nil
	})
	return me, err
}

// myProjects lists the live projects the caller holds a role in, by explicit
// membership or through an organisation role, by name.
func (t *txn) myProjects(caller uuid.UUID) ([]Project, error) {
	if err := t.scope("app.person_id", caller.String()); err != nil {
		return nil, err
	}
	rows, err := t.Query(t.ctx, `select `+projectCols+`,
		       pm.role, pm.status, om.role, om.status
		from resonans_app.projects p
		join resonans_app.org_members om on om.org_id = p.org_id and om.person_id = $1
		join resonans_app.organisations o on o.id = p.org_id
		left join resonans_app.project_members pm on pm.project_id = p.id and pm.person_id = $1
		where p.deleted_at is null and o.deleted_at is null
		order by p.name, p.id`, caller)
	if err != nil {
		return nil, fmt.Errorf("orgs: my projects: %w", err)
	}
	out := []Project{}
	for rows.Next() {
		var pmRole, pmStatus *string
		var omRole, omStatus string
		p, err := scanProjectAnd(rows, &pmRole, &pmStatus, &omRole, &omStatus)
		if err != nil {
			rows.Close()
			return nil, fmt.Errorf("orgs: scan project: %w", err)
		}
		if omStatus != "active" || (pmStatus != nil && *pmStatus != "active") {
			continue
		}
		org, _ := ParseOrgRole(omRole)
		eff, via := Standing(parseRoleOrNone(pmRole), org)
		if eff == auth.RoleNone {
			continue
		}
		p.Role, p.Via = eff.String(), via
		out = append(out, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("orgs: my projects: %w", err)
	}
	for i := range out {
		if err := t.copyingProgress(&out[i]); err != nil {
			return nil, err
		}
	}
	return out, nil
}
