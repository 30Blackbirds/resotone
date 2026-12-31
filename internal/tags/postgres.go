package tags

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/rls"
)

// PostgresStore is the Store production runs. Every method is one transaction
// scoped to the tenant (app.tenant_id), so row level security holds it to the
// tenant's rows, documents included.
type PostgresStore struct {
	pool *pgxpool.Pool
}

// NewPostgresStore wraps a pool.
func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore { return &PostgresStore{pool: pool} }

var _ Store = (*PostgresStore)(nil)

func (s *PostgresStore) inTx(ctx context.Context, tenant uuid.UUID, fn func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := rls.Set(ctx, tx, "app.tenant_id", tenant.String()); err != nil {
			return err
		}
		return fn(tx)
	})
}

// tagColumns selects a Tag with its live document and file counts.
//
// Every statement names the tenant as well as relying on row level security,
// so a role that bypasses it (a superuser in development) still cannot reach
// another project's tags or documents.
const tagColumns = `t.id, t.name, t.label, t.created_at, t.updated_at,
	(select count(*) from resonans_app.documents d
	  where d.tenant_id = t.tenant_id and d.tags @> array[t.name] and d.deleted_at is null),
	(select count(*) from resonans_app.assets a
	  where a.tenant_id = t.tenant_id and a.tags @> array[t.name] and a.deleted_at is null)`

func scanTag(r pgx.Row) (Tag, error) {
	var t Tag
	err := r.Scan(&t.ID, &t.Name, &t.Label, &t.CreatedAt, &t.UpdatedAt, &t.Documents, &t.Files)
	if errors.Is(err, pgx.ErrNoRows) {
		return Tag{}, ErrNotFound
	}
	return t, err
}

func conflict(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return ErrConflict
	}
	return err
}

func (s *PostgresStore) List(ctx context.Context, tenant uuid.UUID) ([]Tag, error) {
	out := []Tag{}
	err := s.inTx(ctx, tenant, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `select `+tagColumns+` from resonans_app.tags t
			where t.tenant_id = $1 order by t.name`, tenant)
		if err != nil {
			return fmt.Errorf("tags: list: %w", err)
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (Tag, error) { return scanTag(r) })
		return err
	})
	return out, err
}

func (s *PostgresStore) Create(ctx context.Context, tenant uuid.UUID, in NewTag) (Tag, error) {
	var t Tag
	err := s.inTx(ctx, tenant, func(tx pgx.Tx) error {
		var err error
		t, err = scanTag(tx.QueryRow(ctx, `
			insert into resonans_app.tags as t (tenant_id, name, label) values ($1, $2, $3)
			returning `+tagColumns, tenant, in.Name, in.Label))
		if err != nil {
			return err
		}
		return activity.Record(ctx, tx, activity.TagCreated.In(tenant, t.ID, t.Label, activity.None{}))
	})
	return t, conflict(err)
}

// holders are the tables whose rows carry tags: documents and files (0042).
var holders = []string{"documents", "assets"}

// renameOn renames tag $1 to $2 for tenant $3 on each holder. Documents keep
// their tags sorted; files keep the order their tags were given in.
var renameOn = []string{`
	update resonans_app.documents set tags = (
	  select array_agg(distinct x order by x) from unnest(array_replace(tags, $1, $2)) as x)
	where tenant_id = $3 and tags @> array[$1]`, `
	update resonans_app.assets set tags = (
	  select array_agg(x order by o) from (
	    select x, min(o) as o from unnest(array_replace(tags, $1, $2)) with ordinality as u(x, o)
	    group by x) as d)
	where tenant_id = $3 and tags @> array[$1]`}

// lock locks a tag and returns its id and label: a document save that adds the
// tag waits, and then meets the trigger.
func lock(ctx context.Context, tx pgx.Tx, tenant uuid.UUID, name string) (id uuid.UUID, label string, err error) {
	err = tx.QueryRow(ctx, `select id, label from resonans_app.tags where tenant_id = $2 and name = $1 for update`, name, tenant).Scan(&id, &label)
	if errors.Is(err, pgx.ErrNoRows) {
		return id, label, ErrNotFound
	}
	if err != nil {
		return id, label, fmt.Errorf("tags: lock: %w", err)
	}
	return id, label, nil
}

func (s *PostgresStore) Update(ctx context.Context, tenant uuid.UUID, name string, p Patch) (Tag, error) {
	var t Tag
	err := s.inTx(ctx, tenant, func(tx pgx.Tx) error {
		_, label, err := lock(ctx, tx, tenant, name)
		if err != nil {
			return err
		}
		t, err = scanTag(tx.QueryRow(ctx, `
			update resonans_app.tags as t set
			  name = coalesce($2, name), label = coalesce($3, label), updated_at = now()
			where t.tenant_id = $4 and t.name = $1
			returning `+tagColumns, name, p.Name, p.Label, tenant))
		if err != nil {
			return err
		}
		if t.Name != name || t.Label != label {
			if err := activity.Record(ctx, tx, activity.TagRenamed.In(tenant, t.ID, t.Label, activity.None{})); err != nil {
				return err
			}
		}
		if t.Name == name {
			return nil
		}
		for _, stmt := range renameOn {
			if _, err := tx.Exec(ctx, stmt, name, t.Name, tenant); err != nil {
				return fmt.Errorf("tags: rename: %w", err)
			}
		}
		// The counts were read before the documents and files were renamed.
		return tx.QueryRow(ctx, `select
			(select count(*) from resonans_app.documents
			  where tenant_id = $2 and tags @> array[$1] and deleted_at is null),
			(select count(*) from resonans_app.assets
			  where tenant_id = $2 and tags @> array[$1] and deleted_at is null)`,
			t.Name, tenant).Scan(&t.Documents, &t.Files)
	})
	return t, conflict(err)
}

func (s *PostgresStore) Delete(ctx context.Context, tenant uuid.UUID, name string) (int, error) {
	var n int
	err := s.inTx(ctx, tenant, func(tx pgx.Tx) error {
		id, label, err := lock(ctx, tx, tenant, name)
		if err != nil {
			return err
		}
		for _, table := range holders {
			tag, err := tx.Exec(ctx, `update resonans_app.`+table+` set tags = array_remove(tags, $1)
				where tenant_id = $2 and tags @> array[$1]`, name, tenant)
			if err != nil {
				return fmt.Errorf("tags: remove from %s: %w", table, err)
			}
			n += int(tag.RowsAffected())
		}
		if _, err := tx.Exec(ctx, `delete from resonans_app.tags where id = $1`, id); err != nil {
			return fmt.Errorf("tags: delete: %w", err)
		}
		return activity.Record(ctx, tx, activity.TagDeleted.In(tenant, id, label, activity.Count{Count: n}))
	})
	return n, err
}

func (s *PostgresStore) Missing(ctx context.Context, tenant uuid.UUID, names []string) ([]string, error) {
	var out []string
	err := s.inTx(ctx, tenant, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `select x from unnest($1::text[]) as x
			where not exists (select 1 from resonans_app.tags t where t.tenant_id = $2 and t.name = x)
			order by x`, names, tenant)
		if err != nil {
			return fmt.Errorf("tags: missing: %w", err)
		}
		out, err = pgx.CollectRows(rows, pgx.RowTo[string])
		return err
	})
	return out, err
}
