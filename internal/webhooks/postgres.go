package webhooks

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/30blackbirds/resotone/internal/activity"
)

// PostgresStore is the persistent Store. Tenant isolation is row level
// security, set per transaction the same way as the other stores; every
// statement also names the tenant, so it holds on a pool that bypasses RLS.
type PostgresStore struct{ pool *pgxpool.Pool }

// NewPostgresStore wraps a pool that connects as the (non-bypass) app role.
func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore { return &PostgresStore{pool: pool} }

var _ Store = (*PostgresStore)(nil)

const columns = `id, tenant_id, name, url, enabled, events, content_types, body_mode,
	secret_sealed, secret_hint, header_name, header_sealed, header_hint, last_call, failed_call, created_at, updated_at`

// fields are where the values of columns go.
func (t *Target) fields() []any {
	return []any{
		&t.ID, &t.TenantID, &t.Name, &t.URL, &t.Enabled, &t.Events, &t.ContentTypes, &t.BodyMode,
		&t.SecretSealed, &t.SecretHint, &t.HeaderName, &t.HeaderSealed, &t.HeaderHint, &t.LastCall, &t.FailedCall, &t.CreatedAt, &t.UpdatedAt,
	}
}

func scan(row pgx.Row) (Target, error) {
	var t Target
	err := row.Scan(t.fields()...)
	if errors.Is(err, pgx.ErrNoRows) {
		return Target{}, ErrNotFound
	}
	if err != nil {
		return Target{}, fmt.Errorf("webhooks: scan: %w", err)
	}
	t.HasSecret = len(t.SecretSealed) > 0
	if t.Events == nil {
		t.Events = []string{}
	}
	if t.ContentTypes == nil {
		t.ContentTypes = []string{}
	}
	return t, nil
}

func (s *PostgresStore) inTx(ctx context.Context, tenant uuid.UUID, fn func(pgx.Tx) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("webhooks: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, "select set_config('app.tenant_id', $1, true)", tenant.String()); err != nil {
		return fmt.Errorf("webhooks: set tenant: %w", err)
	}
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("webhooks: commit: %w", err)
	}
	return nil
}

// List implements Store.
func (s *PostgresStore) List(ctx context.Context, tenant uuid.UUID) ([]Target, error) {
	out := []Target{}
	err := s.inTx(ctx, tenant, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `select `+columns+` from resonans_app.webhook_targets
			where tenant_id = $1 order by created_at, id`, tenant)
		if err != nil {
			return fmt.Errorf("webhooks: list: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			t, err := scan(rows)
			if err != nil {
				return err
			}
			out = append(out, t)
		}
		return rows.Err()
	})
	return out, err
}

// Get implements Store.
func (s *PostgresStore) Get(ctx context.Context, tenant, id uuid.UUID) (Target, error) {
	var out Target
	err := s.inTx(ctx, tenant, func(tx pgx.Tx) (err error) {
		out, err = scan(tx.QueryRow(ctx, `select `+columns+` from resonans_app.webhook_targets
			where tenant_id = $1 and id = $2`, tenant, id))
		return err
	})
	return out, err
}

// Insert implements Store. The count and the insert share a transaction; two
// concurrent creates at the limit can both pass the count, which lets a tenant
// end one or two rows over it and nothing else.
func (s *PostgresStore) Insert(ctx context.Context, t Target) (Target, error) {
	var out Target
	err := s.inTx(ctx, t.TenantID, func(tx pgx.Tx) (err error) {
		var n int
		if err := tx.QueryRow(ctx, `select count(*) from resonans_app.webhook_targets
			where tenant_id = $1`, t.TenantID).Scan(&n); err != nil {
			return fmt.Errorf("webhooks: count: %w", err)
		}
		if n >= MaxTargets {
			return ErrTooMany
		}
		out, err = scan(tx.QueryRow(ctx, `insert into resonans_app.webhook_targets
			(id, tenant_id, name, url, enabled, events, content_types, body_mode,
			 secret_sealed, secret_hint, header_name, header_sealed, header_hint)
			values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
			returning `+columns,
			t.ID, t.TenantID, t.Name, t.URL, t.Enabled, t.Events, t.ContentTypes, t.BodyMode,
			t.SecretSealed, t.SecretHint, t.HeaderName, t.HeaderSealed, t.HeaderHint))
		if err != nil {
			return err
		}
		return activity.Record(ctx, tx, out.entry(activity.WebhookCreated))
	})
	return out, err
}

// Replace implements Store.
func (s *PostgresStore) Replace(ctx context.Context, t Target) (Target, error) {
	var out Target
	err := s.inTx(ctx, t.TenantID, func(tx pgx.Tx) (err error) {
		was, err := scan(tx.QueryRow(ctx, `select `+columns+` from resonans_app.webhook_targets
			where tenant_id = $1 and id = $2 for update`, t.TenantID, t.ID))
		if err != nil {
			return err
		}
		out, err = scan(tx.QueryRow(ctx, `update resonans_app.webhook_targets set
			name = $3, url = $4, enabled = $5, events = $6, content_types = $7, body_mode = $8,
			secret_sealed = $9, secret_hint = $10, header_name = $11, header_sealed = $12,
			header_hint = $13, last_call = case when url = $4 then last_call end,
			failed_call = case when url = $4 and $5 then failed_call end, updated_at = now()
			where tenant_id = $1 and id = $2
			returning `+columns,
			t.TenantID, t.ID, t.Name, t.URL, t.Enabled, t.Events, t.ContentTypes, t.BodyMode,
			t.SecretSealed, t.SecretHint, t.HeaderName, t.HeaderSealed, t.HeaderHint))
		if err != nil {
			return err
		}
		return activity.Record(ctx, tx, out.changedFrom(&was)...)
	})
	return out, err
}

// Delete implements Store.
func (s *PostgresStore) Delete(ctx context.Context, tenant, id uuid.UUID) error {
	return s.inTx(ctx, tenant, func(tx pgx.Tx) error {
		t, err := scan(tx.QueryRow(ctx, `delete from resonans_app.webhook_targets
			where tenant_id = $1 and id = $2 returning `+columns, tenant, id))
		if err != nil {
			return err
		}
		return activity.Record(ctx, tx, t.entry(activity.WebhookDeleted))
	})
}

// prefixed qualifies a column list with a table alias.
func prefixed(alias, cols string) string {
	parts := strings.Split(cols, ",")
	for i, p := range parts {
		parts[i] = alias + "." + strings.TrimSpace(p)
	}
	return strings.Join(parts, ", ")
}
