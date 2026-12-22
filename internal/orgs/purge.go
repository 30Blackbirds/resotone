package orgs

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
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
// stored files of its assets are queued for deletion in the same transaction,
// so no row is left pointing at a deleted file and no file is forgotten. A
// live project is a conflict: delete it first.
func (s *Store) OperatorPurgeProject(ctx context.Context, project uuid.UUID) (Purged, error) {
	out := Purged{ProjectID: project}
	err := s.inTx(ctx, func(t *txn) error {
		if err := t.scope("app.operator", "on"); err != nil {
			return err
		}
		var org uuid.UUID
		var deleted bool
		err := t.QueryRow(t.ctx, `select org_id, deleted_at is not null from resonans_app.projects where id = $1`, project).Scan(&org, &deleted)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("orgs: read project: %w", err)
		}
		if !deleted {
			return conflict("only a deleted project can be purged")
		}
		if err := t.scope("app.tenant_id", project.String(), "app.org_id", org.String()); err != nil {
			return err
		}
		tag, err := t.Exec(t.ctx, `insert into resonans_app.storage_deletions (storage_key, tenant_id)
			select storage_key, tenant_id from resonans_app.assets where tenant_id = $1
			on conflict (storage_key) do nothing`, project)
		if err != nil {
			return fmt.Errorf("orgs: queue files: %w", err)
		}
		out.Files = tag.RowsAffected()
		tables, err := t.tenantTables()
		if err != nil {
			return err
		}
		for _, table := range tables {
			n, err := t.deleteWhere(table, "tenant_id", project)
			if err != nil {
				return err
			}
			out.Rows += n
		}
		for _, table := range append(projectTables, "projects") {
			col := "project_id"
			if table == "projects" {
				col = "id"
			}
			n, err := t.deleteWhere(table, col, project)
			if err != nil {
				return err
			}
			out.Rows += n
		}
		return nil
	})
	return out, err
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

// tenantTables lists every table with a tenant_id column but the deletion
// queue (its rows are the files still to delete), read from the catalog so a table added later is purged too, ordered
// so a table comes before any table its foreign keys point at.
func (t *txn) tenantTables() ([]string, error) {
	rows, err := t.Query(t.ctx, `
		select c.relname,
		       coalesce(array_agg(distinct p.relname) filter (where p.relname is not null and p.oid <> c.oid), '{}')
		from pg_class c
		join pg_namespace n on n.oid = c.relnamespace
		join pg_attribute a on a.attrelid = c.oid and a.attname = 'tenant_id' and not a.attisdropped
		left join pg_constraint f on f.conrelid = c.oid and f.contype = 'f'
		left join pg_class p on p.oid = f.confrelid
		where n.nspname = 'resonans_app' and c.relkind = 'r' and c.relname <> $1
		group by c.relname order by c.relname`, "storage_deletions")
	if err != nil {
		return nil, fmt.Errorf("orgs: tenant tables: %w", err)
	}
	parents := map[string][]string{}
	var names []string
	for rows.Next() {
		var name string
		var refs []string
		if err := rows.Scan(&name, &refs); err != nil {
			rows.Close()
			return nil, fmt.Errorf("orgs: tenant tables: %w", err)
		}
		names = append(names, name)
		parents[name] = refs
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("orgs: tenant tables: %w", err)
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
