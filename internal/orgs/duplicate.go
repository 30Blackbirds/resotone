package orgs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/jobs"
)

// Duplicating a project (US-R319). The new project is there from the start, so
// its address is kept and it counts against the limit, but it is closed: until
// projects.copying_from is null nobody opens, changes, deletes or fetches it.
// The job belongs to the project that is copied (jobs.KindCopy).

// ProjectCopying is how far a project is that is still being copied.
type ProjectCopying struct {
	// From is the project it is copied from.
	From    uuid.UUID `json:"from"`
	Percent int       `json:"percent"`
}

// Duplicate is a copy somebody asked for.
type Duplicate struct {
	ID uuid.UUID `json:"id"`
	// State is queued, running, done or failed.
	State   string `json:"state"`
	Percent int    `json:"percent"`
	// ProjectID is the new project. After a failure it is no more.
	ProjectID uuid.UUID `json:"projectId"`
	jobs.CopyInput
	CreatedAt  time.Time  `json:"createdAt"`
	FinishedAt *time.Time `json:"finishedAt,omitempty"`
	// MissingFiles is how many files the storage did not have.
	MissingFiles int64  `json:"missingFiles,omitempty"`
	ErrorCode    string `json:"errorCode,omitempty"`
}

// Duplicates is where the copies of a project are.
type Duplicates struct {
	// ContentAvailable is false where the storage cannot read its files back,
	// so a project is copied without its content only.
	ContentAvailable bool `json:"contentAvailable"`
	// Running is whether one is being made, the caller's or another Admin's.
	Running bool `json:"running"`
	// Duplicate is the caller's newest.
	Duplicate *Duplicate `json:"duplicate"`
}

var (
	errCopying          = coded("project_copying", conflict("the project is being copied; wait until it is ready"))
	errDuplicating      = coded("project_duplicating", conflict("the project is being duplicated; wait until the copy is done"))
	errNoDuplicates     = fmt.Errorf("%w: projects cannot be duplicated here", ErrNotConfigured)
	errContentUnhandled = coded("content_unavailable",
		fmt.Errorf("%w: the storage of this installation cannot read its files back, so a project can only be duplicated without its content", ErrNotConfigured))
)

// canDuplicate checks that the caller is Admin of the project and may create
// projects in its organisation.
func (a projectAccess) canDuplicate(ctx context.Context) error {
	if !a.role.AtLeast(auth.RoleAdmin) {
		return forbidden("requires role admin")
	}
	if !a.orgRole.AtLeast(OrgAdmin) {
		return forbidden("creating a project requires organisation role admin")
	}
	return secondStep(ctx, a.orgRole)
}

// DuplicateProject starts a copy of a project to a new one in its organisation,
// which it returns. The caller becomes its Admin.
func (s *Store) DuplicateProject(ctx context.Context, caller, source uuid.UUID, in jobs.CopyInput) (Project, error) {
	if s.Single != uuid.Nil {
		return Project{}, errSingle
	}
	if s.Jobs == nil {
		return Project{}, errNoDuplicates
	}
	name, err := NormalizeName(in.Name)
	if err != nil {
		return Project{}, err
	}
	slug, derived, err := projectSlugInput(name, in.Slug)
	if err != nil {
		return Project{}, err
	}
	var out Project
	err = s.inTx(ctx, func(t *txn) error {
		a, err := t.changeProject(source, caller, false)
		if err != nil {
			return err
		}
		if err := a.canDuplicate(ctx); err != nil {
			return err
		}
		if in.Content && !s.CopyContent {
			return errContentUnhandled
		}
		if err := t.projectCap(a.org); err != nil {
			return err
		}
		if out, err = t.createProject(a.org, name, slug, derived, caller, &source); err != nil {
			return err
		}
		if err := t.scope("app.tenant_id", source.String()); err != nil {
			return err
		}
		input, err := json.Marshal(jobs.CopyInput{Name: name, Slug: out.Slug, Content: in.Content})
		if err != nil {
			return err
		}
		_, err = jobs.Add(t.ctx, t, jobs.Job{TenantID: source, Kind: jobs.KindCopy, RequestedBy: caller, TargetID: &out.ID, Input: input})
		if errors.Is(err, jobs.ErrActive) {
			return errDuplicating
		}
		return err
	})
	if err != nil {
		return Project{}, err
	}
	s.Jobs.Wake()
	return out, nil
}

// ProjectDuplicates tells somebody who may duplicate a project where its
// copies are.
func (s *Store) ProjectDuplicates(ctx context.Context, caller, source uuid.UUID) (Duplicates, error) {
	if s.Jobs == nil {
		return Duplicates{}, errNoDuplicates
	}
	if err := s.inTx(ctx, func(t *txn) error {
		a, err := t.requireProject(source, caller, false)
		if err != nil {
			return err
		}
		return a.canDuplicate(ctx)
	}); err != nil {
		return Duplicates{}, err
	}
	mine, running, err := s.Jobs.Standing(ctx, source, jobs.KindCopy, caller)
	if err != nil {
		return Duplicates{}, err
	}
	out := Duplicates{ContentAvailable: s.CopyContent, Running: running}
	if mine != nil {
		out.Duplicate, err = duplicateOf(*mine)
	}
	return out, err
}

func duplicateOf(j jobs.Job) (*Duplicate, error) {
	d := &Duplicate{
		ID: j.ID, State: string(j.State), Percent: j.Percent(), ProjectID: *j.TargetID, CreatedAt: j.CreatedAt, FinishedAt: j.FinishedAt,
		MissingFiles: j.Missing, ErrorCode: j.ErrorCode,
	}
	if err := json.Unmarshal(j.Input, &d.CopyInput); err != nil {
		return nil, fmt.Errorf("orgs: copy %s: %w", j.ID, err)
	}
	return d, nil
}

// copyingProgress fills in how far those of ps are that are being copied. Each
// is read in the scope of the project it is copied from, which it leaves set.
func (t *txn) copyingProgress(ps ...*Project) error {
	for _, p := range ps {
		if p.Copying == nil {
			continue
		}
		if err := t.scope("app.tenant_id", p.Copying.From.String()); err != nil {
			return err
		}
		j, err := jobs.CopyTo(t.ctx, t, p.ID)
		if err != nil && !errors.Is(err, jobs.ErrNotFound) {
			return err
		}
		p.Copying.Percent = j.Percent()
	}
	return nil
}

// FinishCopy opens the new project of a copy that is done (jobs.Handler.Finish).
// Only now is it told of in Activity, by whoever asked for it: a copy that
// fails leaves no project.
func (s *Store) FinishCopy(ctx context.Context, tx pgx.Tx, j jobs.Job) error {
	t := &txn{Tx: tx, ctx: ctx}
	if err := t.scope("app.tenant_id", j.TargetID.String()); err != nil {
		return err
	}
	var org uuid.UUID
	var name, source string
	err := t.QueryRow(ctx, `update resonans_app.projects set copying_from = null, updated_at = now()
		where id = $1 and copying_from = $2 returning org_id, name`, j.TargetID, j.TenantID).Scan(&org, &name)
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("orgs: open the copy: %w", ErrNotFound)
	}
	if err != nil {
		return fmt.Errorf("orgs: open the copy: %w", err)
	}
	if err := t.scope("app.tenant_id", j.TenantID.String()); err != nil {
		return err
	}
	if err := t.QueryRow(ctx, `select name from resonans_app.projects where id = $1`, j.TenantID).Scan(&source); err != nil {
		return fmt.Errorf("orgs: read the project that was copied: %w", err)
	}
	t.by = &activity.Actor{Kind: activity.ByPerson, Person: j.RequestedBy}
	t.note(activity.ProjectDuplicated.In(j.TenantID, j.TenantID, source, activity.None{}))
	t.noteProject(activity.ProjectCreated, org, *j.TargetID, name)
	return t.record()
}

// UndoCopy takes away what an attempt at a copy made (jobs.Handler.Undo): the
// new project with everything in it, or only what is in it when another attempt
// follows.
func (s *Store) UndoCopy(ctx context.Context, tx pgx.Tx, j jobs.Job, last bool) error {
	return (&txn{Tx: tx, ctx: ctx}).undoCopy(j, last)
}

// undoCopy takes no organisation's lock: whoever deletes the source holds it
// and waits for the job this holds. Nothing else changes a project that is
// being copied. One that is ready, or gone, is left alone.
func (t *txn) undoCopy(j jobs.Job, last bool) error {
	if err := t.scope("app.tenant_id", j.TargetID.String()); err != nil {
		return err
	}
	var org uuid.UUID
	err := t.QueryRow(t.ctx, `select org_id from resonans_app.projects where id = $1 and copying_from = $2`, j.TargetID, j.TenantID).Scan(&org)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("orgs: read the copy: %w", err)
	}
	if last {
		_, err = t.purgeProject(org, *j.TargetID)
	} else {
		_, err = t.emptyProject(org, *j.TargetID)
	}
	return err
}
