package orgs

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/jobs"
	"github.com/30blackbirds/resotone/internal/rls"
	"github.com/30blackbirds/resotone/internal/settings"
)

const projectCols = `p.id, p.org_id, p.name, p.slug, p.version, p.created_at, p.deleted_at, p.copying_from`

func scanProject(r pgx.Row) (Project, error) {
	return scanProjectAnd(r)
}

// scanProjectAnd reads projectCols, and what comes after them into more.
func scanProjectAnd(r pgx.Row, more ...any) (Project, error) {
	var p Project
	var from *uuid.UUID
	err := r.Scan(append([]any{&p.ID, &p.OrgID, &p.Name, &p.Slug, &p.Version, &p.CreatedAt, &p.DeletedAt, &from}, more...)...)
	if from != nil {
		p.Copying = &ProjectCopying{From: *from}
	}
	return p, err
}

// ListProjects lists the live projects the caller can open, in every
// organisation: one page of them, and how many there are in all.
func (s *Store) ListProjects(ctx context.Context, caller uuid.UUID, page Page) ([]Project, int, error) {
	var all []Project
	err := s.inTx(ctx, func(t *txn) error {
		var err error
		all, err = t.myProjects(caller)
		return err
	})
	return pageOf(all, page), len(all), err
}

// ProjectList chooses what ListOrgProjects lists.
type ProjectList struct {
	Deleted bool // the deleted projects instead, for an owner
	Summary bool // each live project with its Summary
}

// ListOrgProjects lists an organisation's projects the caller can open: all of
// them for an admin, the ones they hold a role in for a member.
func (s *Store) ListOrgProjects(ctx context.Context, caller, org uuid.UUID, l ProjectList) ([]Project, error) {
	out := []Project{}
	err := s.inTx(ctx, func(t *txn) error {
		m, err := t.requireOrg(org, caller, OrgMember, false)
		if err != nil {
			return err
		}
		if l.Deleted {
			if m.role < OrgOwner {
				return forbidden("listing deleted projects requires organisation role owner")
			}
			rows, err := t.Query(t.ctx, `select `+projectCols+` from resonans_app.projects p
				where p.org_id = $1 and p.deleted_at is not null order by p.deleted_at desc`, org)
			if err != nil {
				return fmt.Errorf("orgs: deleted projects: %w", err)
			}
			out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (Project, error) { return scanProject(r) })
			return err
		}
		mine, err := t.myProjects(caller)
		if err != nil {
			return err
		}
		for _, p := range mine {
			if p.OrgID == org {
				out = append(out, p)
			}
		}
		if l.Summary {
			return t.summarize(out)
		}
		return nil
	})
	return out, err
}

// summarize fills in the summaries of ps, each read under its own project's
// scope, all in one round trip. One whose role lacks its second sign-in step
// gets none, and neither does one that is still being copied. It leaves the last one's scope set.
func (t *txn) summarize(ps []Project) error {
	b := &pgx.Batch{}
	for i := range ps {
		// What a project holds is read with the role in it.
		if role, _ := auth.ParseRole(ps[i].Role); secondStep(t.ctx, role) != nil || ps[i].Copying != nil {
			continue
		}
		values, err := rls.Values([]string{"app.tenant_id", ps[i].ID.String()})
		if err != nil {
			return err
		}
		b.Queue(rls.SetSQL, rls.Settings, values)
		b.Queue(`select coalesce(s.preview_url, ''), coalesce(s.locales, '[]'::jsonb), d.n, greatest(p.updated_at, d.at, dr.at)
			from resonans_app.projects p
			left join resonans_app.tenant_settings s on s.tenant_id = p.id
			cross join (select count(*) as n, max(updated_at) as at from resonans_app.documents
			             where tenant_id = $1 and deleted_at is null) d
			cross join (select max(updated_at) as at from resonans_app.document_drafts where tenant_id = $1) dr
			where p.id = $1`, ps[i].ID).QueryRow(func(row pgx.Row) error {
			var preview string
			var sum ProjectSummary
			if err := row.Scan(&preview, &sum.Locales, &sum.Documents, &sum.UpdatedAt); err != nil {
				return err
			}
			sum.Domain = settings.Domain(preview)
			ps[i].Summary = &sum
			return nil
		})
	}
	if err := t.SendBatch(t.ctx, b).Close(); err != nil {
		return fmt.Errorf("orgs: summaries: %w", err)
	}
	return nil
}

// GetProject reads one project the caller can open, with the counts when asked.
// It also tells of one that is still being copied, how far it is.
func (s *Store) GetProject(ctx context.Context, caller, project uuid.UUID, counts bool) (Project, error) {
	var out Project
	err := s.inTx(ctx, func(t *txn) error {
		a, err := t.seeProject(project, caller, false)
		if err != nil {
			return err
		}
		out, err = scanProject(t.QueryRow(t.ctx, `select `+projectCols+` from resonans_app.projects p where p.id = $1`, project))
		if err != nil {
			return fmt.Errorf("orgs: read project: %w", err)
		}
		out.Role, out.Via = a.role.String(), a.via
		if counts {
			c, err := t.counts(project)
			if err != nil {
				return err
			}
			out.Counts = &c
		}
		return t.copyingProgress(&out)
	})
	return out, err
}

// counts sizes a project, under its own scope.
func (t *txn) counts(project uuid.UUID) (ProjectCounts, error) {
	var c ProjectCounts
	err := t.QueryRow(t.ctx, `select
		(select count(*) from resonans_app.documents where tenant_id = $1 and deleted_at is null),
		(select count(*) from resonans_app.assets where tenant_id = $1 and deleted_at is null),
		(select count(*) from resonans_app.project_members where project_id = $1),
		(select count(*) from resonans_app.api_keys where tenant_id = $1 and revoked_at is null),
		(select count(*) from resonans_app.webhook_targets where tenant_id = $1)`, project).Scan(
		&c.Documents, &c.Assets, &c.Members, &c.APIKeys, &c.Webhooks)
	if err != nil {
		return c, fmt.Errorf("orgs: counts: %w", err)
	}
	return c, nil
}

// claimProjectSlug reserves a project address inside an organisation; an
// address the project itself had there before is given back to it.
func (t *txn) claimProjectSlug(org, project uuid.UUID, slug string) (bool, error) {
	tag, err := t.Exec(t.ctx, `insert into resonans_app.project_slugs (org_id, slug, project_id) values ($1, $2, $3)
		on conflict (org_id, slug) do nothing`, org, slug, project)
	if err != nil {
		return false, fmt.Errorf("orgs: reserve slug: %w", err)
	}
	if tag.RowsAffected() == 1 {
		return true, nil
	}
	var mine bool
	err = t.QueryRow(t.ctx, `select exists (select 1 from resonans_app.project_slugs where org_id = $1 and slug = $2 and project_id = $3)`,
		org, slug, project).Scan(&mine)
	return mine, err
}

// errSlugTaken refuses an address that belongs, or belonged, to another;
// where ends the sentence.
func errSlugTaken(slug, where string) error {
	return coded("address_taken", conflict("slug %q is taken%s", slug, where))
}

// pickSlug claims slug, or, when derived, the first free candidate after it.
// taken ends the refusal of a slug that was asked for.
func pickSlug(slug string, derived bool, taken string, claim func(string) (bool, error)) (string, error) {
	for n := 1; n <= 50; n++ {
		candidate := SlugCandidate(slug, n)
		ok, err := claim(candidate)
		if err != nil {
			return "", err
		}
		if ok {
			return candidate, nil
		}
		if !derived {
			return "", errSlugTaken(slug, taken)
		}
	}
	return "", conflict("no free slug for %q", slug)
}

// pickProjectSlug claims slug in org, or, when derived, the first free
// candidate after it.
func (t *txn) pickProjectSlug(org, project uuid.UUID, slug string, derived bool) (string, error) {
	return pickSlug(slug, derived, " in this organisation", func(c string) (bool, error) {
		return t.claimProjectSlug(org, project, c)
	})
}

// projectSlugInput is the slug a new project asks for: the one given, checked,
// or one derived from its name (derived).
func projectSlugInput(name, slug string) (string, bool, error) {
	if slug != "" {
		return slug, false, CheckProjectSlug(slug)
	}
	if slug = SlugFromName(name); slug == "" {
		slug = "project"
	}
	return slug, true, nil
}

// createProject makes caller's new project in org, with an explicit admin role
// for them. It is copied from another one when from is set. It leaves the
// scope of the organisation set.
func (t *txn) createProject(org uuid.UUID, name, slug string, derived bool, caller uuid.UUID, from *uuid.UUID) (Project, error) {
	id := uuid.New()
	if err := t.insertProject(id, org, name, slug, derived, &caller); err != nil {
		return Project{}, err
	}
	if _, err := t.Exec(t.ctx, `insert into resonans_app.project_members (project_id, org_id, person_id, role, source, created_by, updated_by)
		values ($1, $2, $3, 'admin', 'creator', $3, $3)`, id, org, caller); err != nil {
		return Project{}, fmt.Errorf("orgs: insert creator: %w", err)
	}
	out, err := scanProject(t.QueryRow(t.ctx, `update resonans_app.projects p set copying_from = $2 where p.id = $1 returning `+projectCols, id, from))
	if err != nil {
		return Project{}, fmt.Errorf("orgs: read project: %w", err)
	}
	out.Role, out.Via = auth.RoleAdmin.String(), ViaDirect
	return out, nil
}

// insertProject stores a new project in org and gives it a free slug. by is
// nil for the operator.
func (t *txn) insertProject(id, org uuid.UUID, name, slug string, derived bool, by *uuid.UUID) error {
	if _, err := t.Exec(t.ctx, `insert into resonans_app.projects (id, org_id, name, slug, created_by, updated_by)
		values ($1, $2, $3, '', $4, $4)`, id, org, name, by); err != nil {
		return fmt.Errorf("orgs: insert project: %w", err)
	}
	chosen, err := t.pickProjectSlug(org, id, slug, derived)
	if err != nil {
		return err
	}
	if _, err := t.Exec(t.ctx, `update resonans_app.projects set slug = $2 where id = $1`, id, chosen); err != nil {
		return fmt.Errorf("orgs: set slug: %w", err)
	}
	return nil
}

// NewProject is what a project is created with. Only Name is needed.
type NewProject struct {
	Name string `json:"name"`
	Slug string `json:"slug"`
	// SiteURL is the address of the site. It becomes the project's preview
	// URL (settings.PreviewURLForSite).
	SiteURL string   `json:"siteUrl"`
	Locales []string `json:"locales"`
	// ComponentsFrom is a project the caller can open; its components, and the
	// lists they use, are copied. Its content is not. nil gives the project
	// the starter components.
	ComponentsFrom *uuid.UUID `json:"componentsFrom"`
}

// siteSettings are the settings a new project starts with.
type siteSettings struct {
	previewURL string
	locales    []string
}

func (in NewProject) siteSettings() (siteSettings, error) {
	preview, err := settings.PreviewURLForSite(in.SiteURL)
	if err != nil {
		return siteSettings{}, coded("invalid_site_url", invalid("siteUrl must be the https address of a site (http only for localhost)"))
	}
	locales, err := settings.CheckLocales(in.Locales)
	if err != nil {
		return siteSettings{}, coded("invalid_locales", invalid("%s", err.Error()))
	}
	return siteSettings{previewURL: preview, locales: locales}, nil
}

// insertSettings stores what a new project starts with, under its own scope. A
// row that is there already is an earlier project's, and stays.
func (t *txn) insertSettings(project uuid.UUID, s siteSettings) error {
	if err := t.scope("app.tenant_id", project.String()); err != nil {
		return err
	}
	locales, media := s.locales, settings.NewProjectMediaRules()
	if locales == nil {
		locales = []string{}
	}
	if _, err := t.Exec(t.ctx, `insert into resonans_app.tenant_settings (tenant_id, preview_url, locales, max_upload_bytes, require_alt)
		values ($1, $2, $3, $4, $5) on conflict (tenant_id) do nothing`,
		project, s.previewURL, locales, media.MaxBytes, media.RequireAlt); err != nil {
		return fmt.Errorf("orgs: insert settings: %w", err)
	}
	return nil
}

var errSingle = coded("single_project", conflict("this installation runs one project (single-tenant mode)"))

// errNoSource answers a componentsFrom that does not exist, is deleted or is
// out of the caller's reach alike.
var errNoSource = coded("source_not_found", conflict("the project to copy components from does not exist"))

// CreateProject creates a project in an organisation. Organisation admins. The
// id is minted here and becomes the project's tenant id; the creator also gets
// an explicit admin role, so the project stays theirs if their organisation role
// changes.
func (s *Store) CreateProject(ctx context.Context, caller, org uuid.UUID, in NewProject) (Project, error) {
	if s.Single != uuid.Nil {
		return Project{}, errSingle
	}
	name, err := NormalizeName(in.Name)
	if err != nil {
		return Project{}, err
	}
	slug, derived, err := projectSlugInput(name, in.Slug)
	if err != nil {
		return Project{}, err
	}
	site, err := in.siteSettings()
	if err != nil {
		return Project{}, err
	}
	var out Project
	err = s.inTx(ctx, func(t *txn) error {
		if in.ComponentsFrom != nil {
			if _, err := t.requireProject(*in.ComponentsFrom, caller, false); errors.Is(err, ErrNotFound) {
				return errNoSource
			} else if err != nil {
				return err
			}
		}
		// An admin is told that the organisation is deleted (US-R043).
		if m, err := t.changeOrg(org, caller, OrgAdmin, true); err != nil {
			return err
		} else if m.deleted {
			return errOrgDeleted
		}
		if err := t.projectCap(org); err != nil {
			return err
		}
		if out, err = t.createProject(org, name, slug, derived, caller, nil); err != nil {
			return err
		}
		t.noteProject(activity.ProjectCreated, org, out.ID, name)
		return t.insertSettings(out.ID, site)
	})
	if err != nil {
		return Project{}, err
	}
	if in.ComponentsFrom != nil && s.CopyModel != nil {
		if err := s.CopyModel(ctx, *in.ComponentsFrom, out.ID); err != nil {
			return out, fmt.Errorf("orgs: copy components to %s: %w", out.ID, err)
		}
		return out, nil
	}
	return out, s.started(ctx, out.ID)
}

// ProjectPatch is a change to a project; a nil field is left alone.
type ProjectPatch struct {
	Name    *string `json:"name"`
	Slug    *string `json:"slug"`
	Version *int    `json:"-"`
}

// UpdateProject renames a project or changes its address. Project admins. The
// old address stays reserved to the project in its organisation.
func (s *Store) UpdateProject(ctx context.Context, caller, project uuid.UUID, p ProjectPatch) (Project, error) {
	var out Project
	err := s.inTx(ctx, func(t *txn) error {
		a, err := t.changeProject(project, caller, false)
		if err != nil {
			return err
		}
		if !a.role.AtLeast(auth.RoleAdmin) {
			return forbidden("requires role admin")
		}
		if p.Version != nil && *p.Version != a.version {
			return ErrPrecondition
		}
		if p.Name != nil {
			name, err := NormalizeName(*p.Name)
			if err != nil {
				return err
			}
			if _, err := t.Exec(t.ctx, `update resonans_app.projects set name = $2 where id = $1`, project, name); err != nil {
				return fmt.Errorf("orgs: rename project: %w", err)
			}
		}
		if p.Slug != nil && *p.Slug != a.slug {
			if err := CheckProjectSlug(*p.Slug); err != nil {
				return err
			}
			if _, err := t.pickProjectSlug(a.org, project, *p.Slug, false); err != nil {
				return err
			}
			if _, err := t.Exec(t.ctx, `update resonans_app.projects set slug = $2 where id = $1`, project, *p.Slug); err != nil {
				return fmt.Errorf("orgs: change slug: %w", err)
			}
		}
		out, err = scanProject(t.QueryRow(t.ctx, `update resonans_app.projects p set version = version + 1, updated_at = now(), updated_by = $2
			where p.id = $1 returning `+projectCols, project, caller))
		if err != nil {
			return fmt.Errorf("orgs: update project: %w", err)
		}
		out.Role = a.role.String()
		t.noteProjectChange(a, out)
		return nil
	})
	return out, err
}

// errProjectExporting refuses to delete a project while it is being exported.
var errProjectExporting = coded("project_exporting", conflict("the project is being exported; delete it when the export is done"))

// DeleteProject soft-deletes a project: it disappears from every list, its API
// keys stop verifying, delivery answers 404 for it and its pending webhook
// deliveries are failed. Organisation owners, with the slug typed back. version,
// when set, must be the project's current version (If-Match).
func (s *Store) DeleteProject(ctx context.Context, caller, project uuid.UUID, confirm string, version *int) error {
	return s.inTx(ctx, func(t *txn) error {
		a, err := t.changeProject(project, caller, false)
		if err != nil {
			return err
		}
		if a.orgRole < OrgOwner {
			return forbidden("deleting a project requires organisation role owner")
		}
		if version != nil && *version != a.version {
			return ErrPrecondition
		}
		if confirm != a.slug {
			return invalid("confirm must be the project's slug")
		}
		if err := t.endJobs(project, a.org); err != nil {
			return err
		}
		if _, err := t.Exec(t.ctx, `update resonans_app.projects set deleted_at = now(), updated_at = now(), updated_by = $2,
			version = version + 1 where id = $1`, project, caller); err != nil {
			return fmt.Errorf("orgs: delete project: %w", err)
		}
		t.noteProject(activity.ProjectDeleted, a.org, project, a.name)
		return t.failDeliveries(project)
	})
}

// endJobs ends the work on a project that is to be deleted, or refuses while
// some is being done. It needs the project's scope and leaves it set.
func (t *txn) endJobs(project, org uuid.UUID) error {
	left, err := jobs.End(t.ctx, t, project)
	if errors.Is(err, jobs.ErrActive) {
		if left[0].Kind == jobs.KindCopy {
			return errDuplicating
		}
		return errProjectExporting
	}
	if err != nil {
		return fmt.Errorf("orgs: delete project: %w", err)
	}
	for _, j := range left {
		if j.Kind == jobs.KindCopy {
			if err := t.undoCopy(j, true); err != nil {
				return err
			}
		}
	}
	return t.scope("app.tenant_id", project.String(), "app.org_id", org.String())
}

// failDeliveries fails the webhook deliveries of a deleted project that wait,
// so a restore sends nothing old. A restore does it again, for one that was on
// its way when the project was deleted and is to be retried.
func (t *txn) failDeliveries(project uuid.UUID) error {
	if _, err := t.Exec(t.ctx, `update resonans_app.webhook_deliveries set state = 'failed', last_error = 'project deleted',
		completed_at = now(), updated_at = now() where tenant_id = $1 and state = 'pending'`, project); err != nil {
		return fmt.Errorf("orgs: fail deliveries: %w", err)
	}
	return nil
}

var errNotDeleted = conflict("the project is not deleted")

// restoreProject clears the deletion of a locked project in org, under a scope
// that covers both. by is nil for the operator.
func (t *txn) restoreProject(org, project uuid.UUID, deleted bool, by *uuid.UUID) (Project, error) {
	orgDeleted, err := t.orgDeleted(org)
	if err != nil {
		return Project{}, err
	}
	if orgDeleted {
		return Project{}, conflict("the organisation is deleted; restore it first")
	}
	if !deleted {
		return Project{}, errNotDeleted
	}
	if err := t.failDeliveries(project); err != nil {
		return Project{}, err
	}
	p, err := scanProject(t.QueryRow(t.ctx, `update resonans_app.projects p set deleted_at = null, updated_at = now(),
		updated_by = $2, version = version + 1 where p.id = $1 returning `+projectCols, project, by))
	if err != nil {
		return p, fmt.Errorf("orgs: restore project: %w", err)
	}
	t.noteProject(activity.ProjectRestored, org, project, p.Name)
	return p, nil
}

// RestoreProject brings a deleted project back. Organisation owners; not while
// the organisation itself is deleted.
func (s *Store) RestoreProject(ctx context.Context, caller, project uuid.UUID) (Project, error) {
	var out Project
	err := s.inTx(ctx, func(t *txn) error {
		a, err := t.changeProject(project, caller, true)
		if err != nil {
			return err
		}
		if a.orgRole < OrgOwner {
			return forbidden("restoring a project requires organisation role owner")
		}
		out, err = t.restoreProject(a.org, project, a.deleted, &caller)
		out.Role = a.role.String()
		return err
	})
	return out, err
}

// Move is a project move, done or (DryRun) only described.
type Move struct {
	ProjectID uuid.UUID `json:"projectId"`
	From      uuid.UUID `json:"fromOrgId"`
	To        uuid.UUID `json:"toOrgId"`
	Slug      string    `json:"slug"`
	DryRun    bool      `json:"dryRun"`
	// Gains are people who become project admins through their role in the
	// target organisation; Loses are those whose admin access came from the
	// source organisation and ends.
	Gains []uuid.UUID `json:"gains"`
	Loses []uuid.UUID `json:"loses"`
	// Missing are project members who are not members of the target
	// organisation; AddedMembers those the move made members there.
	Missing      []uuid.UUID `json:"missing"`
	AddedMembers []uuid.UUID `json:"addedMembers"`
	// SlugTaken says that Slug belongs, or belonged, to another project of the
	// target organisation, which stops the move.
	SlugTaken bool `json:"slugTaken"`
	// People are everybody in Gains, Loses and Missing.
	People []MovePerson `json:"people"`
}

// MovePerson is somebody whose access a move is about.
type MovePerson struct {
	PersonID    uuid.UUID `json:"personId"`
	DisplayName string    `json:"displayName"`
	// Disabled says that their membership is disabled: a Missing member's
	// stays so in the target.
	Disabled bool `json:"disabled,omitempty"`
}

// MoveOptions is how a project is moved.
type MoveOptions struct {
	// AddMissing makes the project members who are not in the target
	// organisation plain members there, disabled if they were in the source;
	// without it they stop the move.
	AddMissing bool
	// DryRun describes the move and changes nothing.
	DryRun bool
	// Slug is the project's address in the target; "" keeps the one it has.
	Slug string
	// Version, when set, must be the project's current version (If-Match).
	Version *int
}

// newMove is a move of project to to, before anything is known about it.
func newMove(project, to uuid.UUID, o MoveOptions) (Move, error) {
	mv := Move{
		ProjectID: project, To: to, Slug: o.Slug, DryRun: o.DryRun, Gains: []uuid.UUID{}, Loses: []uuid.UUID{},
		Missing: []uuid.UUID{}, AddedMembers: []uuid.UUID{}, People: []MovePerson{},
	}
	if o.Slug != "" {
		return mv, CheckProjectSlug(o.Slug)
	}
	return mv, nil
}

// canMove checks that caller may move project to to: an owner of both live
// organisations.
func (t *txn) canMove(caller, project, to uuid.UUID) (projectAccess, error) {
	notBoth := forbidden("moving a project requires organisation role owner in both organisations")
	a, err := t.requireProject(project, caller, false)
	if err != nil {
		return a, err
	}
	if a.orgRole < OrgOwner {
		return a, notBoth
	}
	if a.org == to {
		return a, errSameOrg
	}
	if _, err := t.requireOrg(to, caller, OrgOwner, false); errors.Is(err, ErrForbidden) {
		return a, notBoth
	} else if err != nil {
		return a, err
	}
	return a, nil
}

var errSameOrg = conflict("the project is already in that organisation")

// MoveProject moves a project to another organisation. The caller must own both.
// Project members who are not in the target organisation stop the move (409)
// unless they are added, and so does an address another project has or had
// there. Both organisations and the project are locked, so the move is judged
// on what is true when it commits.
func (s *Store) MoveProject(ctx context.Context, caller, project, to uuid.UUID, o MoveOptions) (Move, error) {
	mv, err := newMove(project, to, o)
	if err != nil {
		return mv, err
	}
	if s.Single != uuid.Nil {
		return mv, errSingle
	}
	err = s.inTx(ctx, func(t *txn) error {
		a, err := t.canMove(caller, project, to)
		if err != nil {
			return err
		}
		if !o.DryRun {
			if err := t.lockProject(project, a.org, to); err != nil {
				return err
			}
			if a, err = t.canMove(caller, project, to); err != nil {
				return err
			}
		}
		if o.Version != nil && *o.Version != a.version {
			return ErrPrecondition
		}
		if err := t.describe(&mv, a.org, a.slug); err != nil || o.DryRun {
			return err
		}
		return t.relocate(&mv, relocation{
			addMissing: o.AddMissing, hint: "pass addMissingMembers to add them as members",
			source: "manual", by: &caller, capped: true,
		})
	})
	return mv, err
}

// describe fills in what a move from from does: the address, who gains, loses
// and lacks access, and their names. It leaves the target's scope set.
func (t *txn) describe(mv *Move, from uuid.UUID, slug string) error {
	mv.From = from
	if mv.Slug == "" {
		mv.Slug = slug
	}
	if err := t.scope("app.tenant_id", mv.ProjectID.String(), "app.org_id", from.String()); err != nil {
		return err
	}
	explicit, err := t.idsWhere(`select person_id from resonans_app.project_members where project_id = $1 order by person_id`, mv.ProjectID)
	if err != nil {
		return err
	}
	source, err := t.members(from, uuid.Nil)
	if err != nil {
		return err
	}
	if err := t.scope("app.org_id", mv.To.String()); err != nil {
		return err
	}
	target, err := t.members(mv.To, uuid.Nil)
	if err != nil {
		return err
	}
	mv.plan(explicit, source, target)
	if err := t.QueryRow(t.ctx, `select exists (select 1 from resonans_app.project_slugs where org_id = $1 and slug = $2 and project_id <> $3)`,
		mv.To, mv.Slug, mv.ProjectID).Scan(&mv.SlugTaken); err != nil {
		return fmt.Errorf("orgs: read address: %w", err)
	}
	return nil
}

// names are the display names of people the current scope sees.
func (t *txn) names(ids []uuid.UUID) (map[uuid.UUID]string, error) {
	rows, err := t.Query(t.ctx, `select id, display_name from resonans_app.people where id = any($1)`, ids)
	if err != nil {
		return nil, fmt.Errorf("orgs: names: %w", err)
	}
	out := map[uuid.UUID]string{}
	var id uuid.UUID
	var name string
	_, err = pgx.ForEachRow(rows, []any{&id, &name}, func() error {
		out[id] = name
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("orgs: names: %w", err)
	}
	return out, nil
}

// plan fills in who a move concerns: the explicit project members who are not
// in the target organisation (Missing), and the organisation admins who gain or
// lose implicit admin of the project. Each list is in the order of its source.
func (mv *Move) plan(explicit []uuid.UUID, source, target []Member) {
	isExplicit := map[uuid.UUID]bool{}
	for _, p := range explicit {
		isExplicit[p] = true
	}
	index := func(ms []Member) map[uuid.UUID]Member {
		out := make(map[uuid.UUID]Member, len(ms))
		for _, m := range ms {
			out[m.PersonID] = m
		}
		return out
	}
	inSource, inTarget := index(source), index(target)
	isAdmin := func(m Member) bool { return m.Role == "owner" || m.Role == "admin" }
	add := func(list *[]uuid.UUID, m Member) {
		*list = append(*list, m.PersonID)
		mv.People = append(mv.People, MovePerson{PersonID: m.PersonID, DisplayName: m.DisplayName, Disabled: m.Status == "disabled"})
	}
	for _, m := range target {
		if isAdmin(m) && !isAdmin(inSource[m.PersonID]) && !isExplicit[m.PersonID] {
			add(&mv.Gains, m)
		}
	}
	for _, m := range source {
		if isAdmin(m) && !isAdmin(inTarget[m.PersonID]) && !isExplicit[m.PersonID] {
			add(&mv.Loses, m)
		}
	}
	for _, p := range explicit {
		if _, ok := inTarget[p]; !ok {
			add(&mv.Missing, inSource[p])
		}
	}
}

// relocation is how a planned move is carried out.
type relocation struct {
	addMissing bool       // make the Missing members plain members of the target
	hint       string     // how to ask for that, in the refusal without it
	source     string     // org_members.source for the members added
	by         *uuid.UUID // the person moving it; nil for the operator
	capped     bool       // refuse a target already at the project cap (not for the operator)
}

// relocate moves a planned project into mv.To: it adds the missing members or
// refuses, takes the address in the target, and rescopes to the target before
// the update, which row security checks against the new organisation.
func (t *txn) relocate(mv *Move, r relocation) error {
	if len(mv.Missing) > 0 && !r.addMissing {
		return coded("members_missing", conflict("%d project member(s) are not members of the target organisation; %s", len(mv.Missing), r.hint))
	}
	for _, p := range mv.People {
		if !slices.Contains(mv.Missing, p.PersonID) {
			continue
		}
		if err := t.addMember(mv.To, p.PersonID, newMember{role: OrgMember, disabled: p.Disabled, source: r.source, by: r.by}); err != nil {
			return err
		}
		mv.AddedMembers = append(mv.AddedMembers, p.PersonID)
	}
	if r.capped {
		if err := t.projectCap(mv.To); err != nil {
			return err
		}
	}
	if _, err := t.pickProjectSlug(mv.To, mv.ProjectID, mv.Slug, false); err != nil {
		return err
	}
	if err := t.scope("app.tenant_id", mv.ProjectID.String(), "app.org_id", mv.To.String()); err != nil {
		return err
	}
	var name string
	if err := t.QueryRow(t.ctx, `update resonans_app.projects set org_id = $2, slug = $3, updated_at = now(), updated_by = $4,
		version = version + 1 where id = $1 returning name`, mv.ProjectID, mv.To, mv.Slug, r.by).Scan(&name); err != nil {
		return fmt.Errorf("orgs: move: %w", err)
	}
	t.note(activity.ProjectMoved.In(mv.From, mv.ProjectID, name, activity.Moved{Direction: activity.MovedOut}),
		activity.ProjectMoved.In(mv.To, mv.ProjectID, name, activity.Moved{Direction: activity.MovedIn}))
	return nil
}

// projectCap refuses a new project in an organisation that already holds the
// most it can, deleted ones included.
func (t *txn) projectCap(org uuid.UUID) error {
	var n int
	if err := t.QueryRow(t.ctx, `select count(*) from resonans_app.projects where org_id = $1`, org).Scan(&n); err != nil {
		return fmt.Errorf("orgs: count projects: %w", err)
	}
	if n >= t.caps.ProjectsPerOrg {
		return coded("too_many_projects", conflict("an organisation can hold at most %d projects, a limit set for this installation", t.caps.ProjectsPerOrg))
	}
	return nil
}

func (t *txn) idsWhere(q string, args ...any) ([]uuid.UUID, error) {
	rows, err := t.Query(t.ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("orgs: ids: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, fmt.Errorf("orgs: ids: %w", err)
	}
	return ids, nil
}

// ProjectMember is one person's explicit role in a project.
type ProjectMember struct {
	PersonID    uuid.UUID  `json:"personId"`
	DisplayName string     `json:"displayName"`
	Email       string     `json:"email,omitempty"`
	Role        string     `json:"role"`
	Status      string     `json:"status"`
	Source      string     `json:"source"`
	Via         string     `json:"via"`
	OrgRole     string     `json:"orgRole"`
	LastLoginAt *time.Time `json:"lastLoginAt,omitempty"`
}

// projectMember reads one member of a project after a change, or is
// ErrNotFound.
func (t *txn) projectMember(org, project, person uuid.UUID) (ProjectMember, error) {
	ms, err := t.projectMembers(org, project, person, projectMemberList{addresses: true})
	if err != nil {
		return ProjectMember{}, err
	}
	if len(ms) != 1 {
		return ProjectMember{}, ErrNotFound
	}
	return ms[0], nil
}

// ListProjectMembers lists who holds a role in a project: the explicit
// members, and the organisation's owners and admins through their role there.
// Project admins: the list holds personal data.
// With everyone the organisation's other members are there too, with the role
// "none" and by name only, so that an admin can give one of them a role. The
// address of an owner or admin without a role of their own in the project is
// there for the organisation's owners and admins only.
func (s *Store) ListProjectMembers(ctx context.Context, caller, project uuid.UUID, everyone bool) ([]ProjectMember, error) {
	var out []ProjectMember
	err := s.inTx(ctx, func(t *txn) error {
		a, err := t.requireProject(project, caller, false)
		if err != nil {
			return err
		}
		if !a.role.AtLeast(auth.RoleAdmin) {
			return forbidden("requires role admin")
		}
		out, err = t.projectMembers(a.org, project, uuid.Nil, projectMemberList{everyone: everyone, addresses: a.orgRole.AtLeast(OrgAdmin)})
		return err
	})
	return out, err
}

// projectMemberList is what a list of project members holds beyond the people
// with a role of their own there.
type projectMemberList struct {
	everyone  bool // the organisation's other members, by name
	addresses bool // the address of who has access through the organisation alone
}

func (t *txn) projectMembers(org, project, person uuid.UUID, list projectMemberList) ([]ProjectMember, error) {
	rows, err := t.Query(t.ctx, `
		select om.person_id, p.display_name, coalesce(p.email, ''), pm.role, coalesce(pm.status, om.status),
		       coalesce(pm.source, om.source), om.role, om.status, p.last_login_at
		from resonans_app.org_members om
		join resonans_app.people p on p.id = om.person_id
		left join resonans_app.project_members pm on pm.project_id = $2 and pm.person_id = om.person_id
		where om.org_id = $1 and ($4 or pm.person_id is not null or om.role in ('owner', 'admin'))
		  and ($3 = '00000000-0000-0000-0000-000000000000'::uuid or om.person_id = $3)
		order by p.display_name, om.person_id`, org, project, person, list.everyone)
	if err != nil {
		return nil, fmt.Errorf("orgs: project members: %w", err)
	}
	out := []ProjectMember{}
	for rows.Next() {
		var m ProjectMember
		var pmRole *string
		var omRole, omStatus string
		if err := rows.Scan(&m.PersonID, &m.DisplayName, &m.Email, &pmRole, &m.Status, &m.Source, &omRole, &omStatus, &m.LastLoginAt); err != nil {
			rows.Close()
			return nil, fmt.Errorf("orgs: scan project member: %w", err)
		}
		if omStatus == "disabled" {
			m.Status = "disabled"
		}
		org, _ := ParseOrgRole(omRole)
		eff, via := Standing(parseRoleOrNone(pmRole), org)
		m.Role, m.Via, m.OrgRole = eff.String(), via, omRole
		if eff == auth.RoleNone {
			// No member of the project: a name to choose, as for whom to ask.
			m.Email, m.LastLoginAt = "", nil
		}
		if pmRole == nil && !list.addresses {
			m.Email = ""
		}
		out = append(out, m)
	}
	rows.Close()
	return out, rows.Err()
}

// SetProjectMember gives a member of the project's organisation a role in the
// project, or changes it. Nobody gives a role above their own, or changes the
// role of someone above them; a developer manages no people.
func (s *Store) SetProjectMember(ctx context.Context, caller, project, person uuid.UUID, role string) (ProjectMember, error) {
	r, ok := ParseProjectRole(role)
	if !ok {
		return ProjectMember{}, invalid("role must be viewer, reviewer, editor, publisher, developer or admin")
	}
	var out ProjectMember
	err := s.inTx(ctx, func(t *txn) error {
		a, err := t.changeProject(project, caller, false)
		if err != nil {
			return err
		}
		if !CanGrantProjectRole(a.role, r) {
			return forbidden("cannot give role %s", r)
		}
		var omStatus *string
		var pmRole *string
		if err := t.QueryRow(t.ctx, `select (select status from resonans_app.org_members where org_id = $1 and person_id = $3),
			(select role from resonans_app.project_members where project_id = $2 and person_id = $3)`,
			a.org, project, person).Scan(&omStatus, &pmRole); err != nil {
			return fmt.Errorf("orgs: read target: %w", err)
		}
		if omStatus == nil {
			return conflict("not an organisation member")
		}
		if cur := parseRoleOrNone(pmRole); cur > a.role {
			return forbidden("cannot change the role of someone above you")
		}
		if _, err := t.Exec(t.ctx, `insert into resonans_app.project_members (project_id, org_id, person_id, role, source, created_by, updated_by)
			values ($1, $2, $3, $4, 'manual', $5, $5)
			on conflict (project_id, person_id) do update set role = excluded.role, updated_at = now(), updated_by = $5
			where project_members.role <> excluded.role`, project, a.org, person, r.String(), caller); err != nil {
			return fmt.Errorf("orgs: set project role: %w", err)
		}
		t.noteProjectRole(project, person, pmRole, r.String())
		out, err = t.projectMember(a.org, project, person)
		return err
	})
	return out, err
}

// RemoveProjectMember takes a person's explicit role in a project away. Access
// that comes from their organisation role cannot be removed here (409). With
// person == caller it is leaving, which any role may do.
func (s *Store) RemoveProjectMember(ctx context.Context, caller, project, person uuid.UUID) error {
	return s.inTx(ctx, func(t *txn) error {
		a, err := t.changeProject(project, caller, false)
		if err != nil {
			return err
		}
		eff := a.role
		var omRole, pmRole *string
		if err := t.QueryRow(t.ctx, `select (select role from resonans_app.org_members where org_id = $1 and person_id = $3),
			(select role from resonans_app.project_members where project_id = $2 and person_id = $3)`,
			a.org, project, person).Scan(&omRole, &pmRole); err != nil {
			return fmt.Errorf("orgs: read target: %w", err)
		}
		if person != caller {
			if !eff.AtLeast(auth.RoleAdmin) {
				return forbidden("requires role admin")
			}
			if parseRoleOrNone(pmRole) > eff {
				return forbidden("cannot remove someone above you")
			}
		}
		if pmRole == nil {
			if omRole != nil && (*omRole == "owner" || *omRole == "admin") {
				if person != caller {
					return conflict("access comes from the organisation role; change that instead")
				}
				return conflict("access comes from the organisation role")
			}
			return ErrNotFound
		}
		if _, err := t.Exec(t.ctx, `delete from resonans_app.project_members where project_id = $1 and person_id = $2`, project, person); err != nil {
			return fmt.Errorf("orgs: remove project role: %w", err)
		}
		t.noteProjectLeft(project, person, person == caller)
		return nil
	})
}
