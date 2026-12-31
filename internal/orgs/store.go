package orgs

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/jobs"
	"github.com/30blackbirds/resotone/internal/rls"
)

// Organisation is one organisation as a member sees it.
type Organisation struct {
	ID           uuid.UUID  `json:"id"`
	Name         string     `json:"name"`
	Slug         string     `json:"slug"`
	Role         string     `json:"role"`
	ProjectCount int        `json:"projectCount"`
	MemberCount  int        `json:"memberCount"`
	Version      int        `json:"version"`
	CreatedAt    time.Time  `json:"createdAt"`
	DeletedAt    *time.Time `json:"deletedAt,omitempty"`
}

// Project is one project as a person with a role in it sees it.
type Project struct {
	ID        uuid.UUID      `json:"id"`
	OrgID     uuid.UUID      `json:"orgId"`
	Name      string         `json:"name"`
	Slug      string         `json:"slug"`
	Role      string         `json:"role,omitempty"`
	Via       string         `json:"via,omitempty"` // "direct" or "organisation"
	Version   int            `json:"version"`
	CreatedAt time.Time      `json:"createdAt"`
	DeletedAt *time.Time     `json:"deletedAt,omitempty"`
	Counts    *ProjectCounts `json:"counts,omitempty"`
	// Summary is what a list of projects shows, when asked for.
	Summary *ProjectSummary `json:"summary,omitempty"`
	// Copying is set while the project is being copied from another one. Until
	// then nothing but this is told of it.
	Copying *ProjectCopying `json:"copying,omitempty"`
	// NeedsSecondStep is MeOrg's for a project. Set in GET /api/v1/me only.
	NeedsSecondStep bool `json:"needsSecondStep,omitempty"`
}

// ProjectSummary is a project at a glance (US-R040).
type ProjectSummary struct {
	// Domain is the host of the project's site, from its preview URL; ""
	// when it has none.
	Domain    string   `json:"domain"`
	Locales   []string `json:"locales"`
	Documents int      `json:"documents"`
	// UpdatedAt is the last change to the project or to its content.
	UpdatedAt time.Time `json:"updatedAt"`
}

// ProjectCounts are the sizes shown before a delete or a move.
type ProjectCounts struct {
	Documents int `json:"documents"`
	Assets    int `json:"assets"`
	Members   int `json:"members"`
	APIKeys   int `json:"apiKeys"`
	Webhooks  int `json:"webhooks"`
}

// Store is the Postgres store of organisations, projects, people and
// memberships. Every method runs in one transaction and sets the row security
// scope it needs; the caller's role is checked inside the same transaction as
// the change, so a role removed a moment ago cannot be used.
type Store struct {
	pool *pgxpool.Pool
	now  func() time.Time
	// Caps bound what can be created; NewStore sets DefaultCaps.
	Caps Caps
	// Single is the fixed project of single-tenant mode, or uuid.Nil.
	Single uuid.UUID
	// Starter, when set, gives a project it has just created its first
	// components. It runs after the project is committed.
	Starter func(ctx context.Context, project uuid.UUID) error
	// CopyModel, when set, gives a project it has just created the components
	// of another one instead. The caller's right to read that one is checked
	// before.
	CopyModel func(ctx context.Context, from, to uuid.UUID) error
	// Jobs takes the copies of projects; nil when none can be made.
	Jobs *jobs.Store
	// CopyContent says that the storage can read its files back, so a project
	// can be copied with its content.
	CopyContent bool
}

// started runs Starter for a project created a moment ago.
func (s *Store) started(ctx context.Context, project uuid.UUID) error {
	if s.Starter == nil {
		return nil
	}
	if err := s.Starter(ctx, project); err != nil {
		return fmt.Errorf("orgs: starter components for %s: %w", project, err)
	}
	return nil
}

// NewStore returns a store over pool.
func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool, now: time.Now, Caps: DefaultCaps}
}

type txn struct {
	pgx.Tx
	ctx  context.Context
	caps Caps
	// entries are what the change writes in Activity (activity.go), and by is
	// who made it when that is not the sender of the request.
	entries []activity.Entry
	by      *activity.Actor
}

// scope sets the given settings (name, value pairs) and clears the rest; see
// rls.Set.
func (t *txn) scope(kv ...string) error { return rls.Set(t.ctx, t.Tx, kv...) }

func (s *Store) inTx(ctx context.Context, fn func(t *txn) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("orgs: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	t := &txn{Tx: tx, ctx: ctx, caps: s.Caps}
	if err := fn(t); err != nil {
		return err
	}
	if err := t.record(); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("orgs: commit: %w", err)
	}
	return nil
}

func isUnique(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "23505"
}

func isFK(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "23503"
}

// orgMembership is the caller's membership row in one organisation.
type orgMembership struct {
	role     OrgRole
	disabled bool
	orgName  string
	orgSlug  string
	deleted  bool
	version  int
}

// requireOrg sets the organisation scope (with the caller as person) and reads
// the caller's membership together with the organisation. A person who is not a member gets ErrNotFound: they are not told the organisation
// exists. A disabled member is refused, and so is a role that needs a second
// sign-in step without it. A deleted organisation is ErrNotFound
// unless allowDeleted (its owners restore it).
func (t *txn) requireOrg(org, person uuid.UUID, min OrgRole, allowDeleted bool) (orgMembership, error) {
	if err := t.scope("app.org_id", org.String(), "app.person_id", person.String()); err != nil {
		return orgMembership{}, err
	}
	var m orgMembership
	var role, status string
	var deletedAt *time.Time
	err := t.QueryRow(t.ctx, `
		select m.role, m.status, o.name, o.slug, o.deleted_at, o.version
		from resonans_app.org_members m
		join resonans_app.organisations o on o.id = m.org_id
		where m.org_id = $1 and m.person_id = $2`, org, person).Scan(&role, &status, &m.orgName, &m.orgSlug, &deletedAt, &m.version)
	if errors.Is(err, pgx.ErrNoRows) {
		return m, ErrNotFound
	}
	if err != nil {
		return m, fmt.Errorf("orgs: read membership: %w", err)
	}
	m.role, _ = ParseOrgRole(role)
	m.disabled = status == "disabled"
	m.deleted = deletedAt != nil
	if m.deleted && !allowDeleted {
		return m, ErrNotFound
	}
	if m.disabled {
		return m, forbidden("account disabled")
	}
	if err := secondStep(t.ctx, m.role); err != nil {
		return m, err
	}
	if !m.role.AtLeast(min) {
		return m, forbidden("requires organisation role %s", min)
	}
	return m, nil
}

// projectAccess is the caller's standing in one project.
type projectAccess struct {
	org      uuid.UUID
	slug     string
	name     string
	deleted  bool
	copying  bool
	version  int
	orgRole  OrgRole
	role     auth.Role // effective role
	via      string    // ViaDirect or ViaOrganisation
	disabled bool
}

// requireProject is seeProject for a request about what is in the project: one
// that is still being copied is refused.
func (t *txn) requireProject(project, person uuid.UUID, allowDeleted bool) (projectAccess, error) {
	a, err := t.seeProject(project, person, allowDeleted)
	if err == nil && a.copying {
		err = errCopying
	}
	return a, err
}

// seeProject is standingIn for a request made with the caller's role there: a
// role that needs a second sign-in step is refused without it.
func (t *txn) seeProject(project, person uuid.UUID, allowDeleted bool) (projectAccess, error) {
	a, err := t.standingIn(project, person, allowDeleted)
	if err != nil {
		return a, err
	}
	return a, secondStep(t.ctx, a.role)
}

// standingIn sets the project and organisation scope and reads the
// caller's standing there. A project the caller holds no role in, a deleted
// one (unless allowDeleted), or one that does not exist, is ErrNotFound.
func (t *txn) standingIn(project, person uuid.UUID, allowDeleted bool) (projectAccess, error) {
	var a projectAccess
	if err := t.scope("app.tenant_id", project.String(), "app.person_id", person.String()); err != nil {
		return a, err
	}
	var deletedAt *time.Time
	err := t.QueryRow(t.ctx, `select org_id, slug, name, deleted_at, copying_from is not null, version from resonans_app.projects where id = $1`,
		project).Scan(&a.org, &a.slug, &a.name, &deletedAt, &a.copying, &a.version)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, ErrNotFound
	}
	if err != nil {
		return a, fmt.Errorf("orgs: read project: %w", err)
	}
	a.deleted = deletedAt != nil
	if err := t.scope("app.tenant_id", project.String(), "app.org_id", a.org.String(), "app.person_id", person.String()); err != nil {
		return a, err
	}
	var orgRole, orgStatus, projRole, projStatus *string
	var orgDeleted *time.Time
	err = t.QueryRow(t.ctx, `
		select (select role from resonans_app.org_members where org_id = $1 and person_id = $3),
		       (select status from resonans_app.org_members where org_id = $1 and person_id = $3),
		       (select role from resonans_app.project_members where project_id = $2 and person_id = $3),
		       (select status from resonans_app.project_members where project_id = $2 and person_id = $3),
		       (select deleted_at from resonans_app.organisations where id = $1)`,
		a.org, project, person).Scan(&orgRole, &orgStatus, &projRole, &projStatus, &orgDeleted)
	if err != nil {
		return a, fmt.Errorf("orgs: read access: %w", err)
	}
	if orgRole == nil {
		return a, ErrNotFound
	}
	a.orgRole, _ = ParseOrgRole(*orgRole)
	a.role, a.via = Standing(parseRoleOrNone(projRole), a.orgRole)
	if a.role == auth.RoleNone {
		return a, ErrNotFound
	}
	if (a.deleted || orgDeleted != nil) && !allowDeleted {
		return a, ErrNotFound
	}
	a.disabled = *orgStatus == "disabled" || (projStatus != nil && *projStatus == "disabled")
	if a.disabled {
		return a, forbidden("account disabled")
	}
	return a, nil
}
