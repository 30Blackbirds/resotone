package gettingstarted

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PostgresStore is the RLS-backed Store: every call runs in a transaction that
// sets app.tenant_id, so the policy scopes every row.
type PostgresStore struct{ pool *pgxpool.Pool }

// NewPostgresStore wraps a pgx pool.
func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore { return &PostgresStore{pool: pool} }

var _ Store = (*PostgresStore)(nil)

func (s *PostgresStore) inTx(ctx context.Context, tenant uuid.UUID, fn func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "select set_config('app.tenant_id', $1, true)", tenant.String()); err != nil {
			return fmt.Errorf("gettingstarted: set tenant: %w", err)
		}
		return fn(tx)
	})
}

// exec runs one statement in the project.
func (s *PostgresStore) exec(ctx context.Context, tenant uuid.UUID, q string, args ...any) error {
	return s.inTx(ctx, tenant, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, q, args...); err != nil {
			return fmt.Errorf("gettingstarted: write: %w", err)
		}
		return nil
	})
}

// Get implements Store.
func (s *PostgresStore) Get(ctx context.Context, tenant, person uuid.UUID) (State, error) {
	var st State
	err := s.inTx(ctx, tenant, func(tx pgx.Tx) error {
		// One row, also for a project that has none of its own.
		err := tx.QueryRow(ctx, `select coalesce(g.done, '{}'), coalesce(g.source, ''), coalesce(g.framework, ''),
			exists (select 1 from resonans_app.getting_started_dismissed d where d.tenant_id = $1 and d.person_id = $2)
			from (select 1) one left join resonans_app.getting_started g on g.tenant_id = $1`, tenant, person).
			Scan(&st.Done, &st.Source, &st.Framework, &st.Dismissed)
		if err != nil {
			return fmt.Errorf("gettingstarted: read: %w", err)
		}
		return nil
	})
	return st, err
}

// Update implements Store. One statement reads and writes the marks, so
// changes made at the same time follow each other.
func (s *PostgresStore) Update(ctx context.Context, tenant uuid.UUID, c Change) error {
	if err := c.Check(); err != nil {
		return err
	}
	on, off := c.split()
	return s.exec(ctx, tenant, `insert into resonans_app.getting_started as g (tenant_id, done, source, framework)
		values ($1, array(select unnest($2::text[]) order by 1), coalesce($4, ''), coalesce($5, ''))
		on conflict (tenant_id) do update set
			done = array(select distinct step from unnest(g.done || $2::text[]) step where step <> all($3::text[]) order by 1),
			source = coalesce($4, g.source), framework = coalesce($5, g.framework), updated_at = now()`,
		tenant, on, off, c.Source, c.Framework)
}

// SetDismissed implements Store.
func (s *PostgresStore) SetDismissed(ctx context.Context, tenant, person uuid.UUID, dismissed bool) error {
	q := `delete from resonans_app.getting_started_dismissed where tenant_id = $1 and person_id = $2`
	if dismissed {
		q = `insert into resonans_app.getting_started_dismissed (tenant_id, person_id) values ($1, $2) on conflict do nothing`
	}
	return s.exec(ctx, tenant, q, tenant, person)
}
