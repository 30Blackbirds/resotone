package orgs

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/30blackbirds/resotone/internal/activity"
)

// Purged is what purging a project removed.
type Purged struct {
	ProjectID uuid.UUID `json:"projectId"`
	// Rows is the number of rows deleted from the project's tables.
	Rows int64 `json:"rows"`
	// Files is the number of stored files queued for deletion. The server
	// deletes their bytes (and retries a delete that fails).
	Files int64 `json:"files"`
}

// projectTables are the tables that hold a project's rows by project_id
// rather than tenant_id, deleted before the project row itself.
var projectTables = []string{"org_invitation_grants", "project_members", "project_slugs"}

// OperatorPurgeProject removes a deleted project for good, in one transaction:
// every row of every table that holds the project's id, and the project. The
// stored files of its assets and exports are queued for deletion in the same transaction,
// so no row is left pointing at a deleted file and no file is forgotten. A
// live project is a conflict: delete it first.
func (s *Store) OperatorPurgeProject(ctx context.Context, project uuid.UUID) (Purged, error) {
	var out Purged
	err := s.inTx(ctx, func(t *txn) error {
		p, err := t.readProject(project, true)
		if err != nil {
			return err
		}
		if !p.deleted {
			return conflict("only a deleted project can be purged")
		}
		if out, err = t.purgeProject(p.org, project); err != nil {
			return err
		}
		t.noteProject(activity.ProjectPurged, p.org, project, p.name)
		return nil
	})
	return out, err
}

// OrgPurged is what purging an organisation removed.
type OrgPurged struct {
	OrgID uuid.UUID `json:"orgId"`
	// Projects are the organisation's projects, each purged as by
	// OperatorPurgeProject.
	Projects []Purged `json:"projects"`
	// Rows is the number of rows deleted from the organisation's own tables
	// (members, invitations, slugs and the organisation), projects excluded.
	Rows int64 `json:"rows"`
}

// Files is the number of stored files queued for deletion over all projects.
func (p OrgPurged) Files() int64 {
	var n int64
	for _, pp := range p.Projects {
		n += pp.Files
	}
	return n
}

// OperatorPurgeOrganisation removes a deleted organisation for good, in one
// transaction: each of its projects as OperatorPurgeProject does (stored files
// queued for deletion), then its memberships, invitations, slugs and the
// organisation row. A live organisation is a conflict, and so is one with a
// live project, which deleting the organisation does not allow.
func (s *Store) OperatorPurgeOrganisation(ctx context.Context, org uuid.UUID) (OrgPurged, error) {
	out := OrgPurged{OrgID: org}
	err := s.inTx(ctx, func(t *txn) error {
		if err := t.lockOrgs(org); err != nil {
			return err
		}
		deleted, err := t.orgDeleted(org)
		if err != nil {
			return err
		}
		if !deleted {
			return conflict("only a deleted organisation can be purged")
		}
		projects, err := t.orgProjects(org)
		if err != nil {
			return err
		}
		for _, p := range projects {
			if !p.deleted {
				return conflict("the organisation has a live project %s; delete it first", p.id)
			}
		}
		for _, p := range projects {
			purged, err := t.purgeProject(org, p.id)
			if err != nil {
				return err
			}
			out.Projects = append(out.Projects, purged)
		}
		if err := t.scope("app.org_id", org.String()); err != nil {
			return err
		}
		tables, err := t.tablesWith("org_id", "projects")
		if err != nil {
			return err
		}
		for _, table := range append(tables, "organisations") {
			col := "org_id"
			if table == "organisations" {
				col = "id"
			}
			n, err := t.deleteWhere(table, col, org)
			if err != nil {
				return err
			}
			out.Rows += n
		}
		return nil
	})
	return out, err
}

type orgProject struct {
	id      uuid.UUID
	deleted bool
}

// orgProjects lists an organisation's projects, under its scope.
func (t *txn) orgProjects(org uuid.UUID) ([]orgProject, error) {
	rows, err := t.Query(t.ctx, `select id, deleted_at is not null from resonans_app.projects where org_id = $1 order by id`, org)
	if err != nil {
		return nil, fmt.Errorf("orgs: list projects: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (orgProject, error) {
		var p orgProject
		return p, r.Scan(&p.id, &p.deleted)
	})
	if err != nil {
		return nil, fmt.Errorf("orgs: list projects: %w", err)
	}
	return out, nil
}

// purgeProject deletes one project and every row that holds its id, queueing
// its stored files, in the caller's transaction. The caller has checked that
// the project is deleted, or was never ready.
func (t *txn) purgeProject(org, project uuid.UUID) (Purged, error) {
	out, err := t.emptyProject(org, project)
	if err != nil {
		return out, err
	}
	for _, table := range append(projectTables, "projects") {
		col := "project_id"
		if table == "projects" {
			col = "id"
		}
		n, err := t.deleteWhere(table, col, project)
		if err != nil {
			return out, err
		}
		out.Rows += n
	}
	return out, nil
}

// emptyProject deletes everything in a project, and leaves the project, its
// members and its address.
func (t *txn) emptyProject(org, project uuid.UUID) (Purged, error) {
	out := Purged{ProjectID: project}
	if err := t.scope("app.tenant_id", project.String(), "app.org_id", org.String()); err != nil {
		return out, err
	}
	// Schedules, then documents, before anything that hangs on them: the order
	// the content store locks in, so a purge waits for a write in progress.
	for _, q := range []string{
		`select 1 from resonans_app.document_schedules where tenant_id = $1 order by document_id for update`,
		`select 1 from resonans_app.documents where tenant_id = $1 order by id for update`,
	} {
		if _, err := t.Exec(t.ctx, q, project); err != nil {
			return out, fmt.Errorf("orgs: lock documents: %w", err)
		}
	}
	tag, err := t.Exec(t.ctx, `insert into resonans_app.storage_deletions (storage_key, tenant_id)
		select storage_key, tenant_id from resonans_app.assets where tenant_id = $1
		union all select storage_key, tenant_id from resonans_app.project_jobs where tenant_id = $1 and storage_key is not null
		on conflict (storage_key) do nothing`, project)
	if err != nil {
		return out, fmt.Errorf("orgs: queue files: %w", err)
	}
	out.Files = tag.RowsAffected()
	tables, err := t.tablesWith("tenant_id", "storage_deletions")
	if err != nil {
		return out, err
	}
	for _, table := range tables {
		n, err := t.deleteWhere(table, "tenant_id", project)
		if err != nil {
			return out, err
		}
		out.Rows += n
	}
	return out, nil
}

func (t *txn) deleteWhere(table, col string, id uuid.UUID) (int64, error) {
	q := fmt.Sprintf(`delete from resonans_app.%s where %s = $1`,
		pgx.Identifier{table}.Sanitize(), pgx.Identifier{col}.Sanitize())
	tag, err := t.Exec(t.ctx, q, id)
	if err != nil {
		return 0, fmt.Errorf("orgs: purge %s: %w", table, err)
	}
	return tag.RowsAffected(), nil
}

// tablesWith lists every table with the column col but except, read from the
// catalog so a table added later is purged too, ordered so a table comes
// before any table its foreign keys point at. Purging a project passes
// tenant_id and leaves out the deletion queue (its rows are the files still
// to delete); purging an organisation passes org_id and leaves out projects,
// which are purged one by one before.
func (t *txn) tablesWith(col, except string) ([]string, error) {
	rows, err := t.Query(t.ctx, `
		select c.relname,
		       coalesce(array_agg(distinct p.relname) filter (where p.relname is not null and p.oid <> c.oid), '{}')
		from pg_class c
		join pg_namespace n on n.oid = c.relnamespace
		join pg_attribute a on a.attrelid = c.oid and a.attname = $2 and not a.attisdropped
		left join pg_constraint f on f.conrelid = c.oid and f.contype = 'f'
		left join pg_class p on p.oid = f.confrelid
		where n.nspname = 'resonans_app' and c.relkind = 'r' and c.relname <> $1
		group by c.relname order by c.relname`, except, col)
	if err != nil {
		return nil, fmt.Errorf("orgs: tables with %s: %w", col, err)
	}
	parents := map[string][]string{}
	var names []string
	for rows.Next() {
		var name string
		var refs []string
		if err := rows.Scan(&name, &refs); err != nil {
			rows.Close()
			return nil, fmt.Errorf("orgs: tables with %s: %w", col, err)
		}
		names = append(names, name)
		parents[name] = refs
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("orgs: tables with %s: %w", col, err)
	}
	return childrenFirst(names, parents), nil
}

// childrenFirst orders names so that each comes before every name it refers
// to in parents. Names refer only to names in the list; anything else is
// ignored. A cycle (none exists) keeps the remaining names in input order.
func childrenFirst(names []string, parents map[string][]string) []string {
	referenced := map[string]int{}
	for _, n := range names {
		for _, p := range parents[n] {
			if slices.Contains(names, p) {
				referenced[p]++
			}
		}
	}
	var out []string
	left := slices.Clone(names)
	for len(left) > 0 {
		progress := false
		for i := 0; i < len(left); i++ {
			n := left[i]
			if referenced[n] > 0 {
				continue
			}
			out = append(out, n)
			for _, p := range parents[n] {
				referenced[p]--
			}
			left = slices.Delete(left, i, i+1)
			i--
			progress = true
		}
		if !progress {
			return append(out, left...)
		}
	}
	return out
}

// Expired is what the bin retention acts on, read under the operator scope.
type Expired struct {
	// Orgs are the organisations deleted before the cutoff.
	Orgs []uuid.UUID
	// Projects are the projects deleted before the cutoff, outside Orgs:
	// purging an organisation purges its projects.
	Projects []uuid.UUID
	// Live are the live projects, whose bins hold files and documents that
	// may have expired.
	Live []uuid.UUID
}

// OperatorExpired lists the organisations and projects deleted before before,
// and the live projects, for the bin retention.
func (s *Store) OperatorExpired(ctx context.Context, before time.Time) (Expired, error) {
	var out Expired
	err := s.inTx(ctx, func(t *txn) error {
		if err := t.scope("app.operator", "on"); err != nil {
			return err
		}
		var err error
		if out.Orgs, err = t.ids(`select id from resonans_app.organisations
			where deleted_at < $1 order by deleted_at, id`, before); err != nil {
			return err
		}
		if out.Projects, err = t.ids(`select p.id from resonans_app.projects p
			join resonans_app.organisations o on o.id = p.org_id
			where p.deleted_at < $1 and not coalesce(o.deleted_at < $1, false) order by p.deleted_at, p.id`, before); err != nil {
			return err
		}
		out.Live, err = t.ids(`select id from resonans_app.projects where deleted_at is null order by id`)
		return err
	})
	return out, err
}

func (t *txn) ids(q string, args ...any) ([]uuid.UUID, error) {
	rows, err := t.Query(t.ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("orgs: list expired: %w", err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, fmt.Errorf("orgs: list expired: %w", err)
	}
	return out, nil
}
