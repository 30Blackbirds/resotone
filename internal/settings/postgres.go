package settings

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PostgresStore is the persistent, RLS-backed Store. Same transaction+GUC
// pattern as content.PostgresStore: every operation sets app.tenant_id
// (is_local=true) so the tenant_settings_isolation policy scopes rows.
type PostgresStore struct {
	pool *pgxpool.Pool
}

// NewPostgresStore wraps a pgx pool as a settings Store.
func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{pool: pool}
}

var _ Store = (*PostgresStore)(nil)

func (s *PostgresStore) inTx(ctx context.Context, tenantID uuid.UUID, fn func(pgx.Tx) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("settings: begin tx: %w", err)
	}
	if _, err := tx.Exec(ctx, "select set_config('app.tenant_id', $1, true)", tenantID.String()); err != nil {
		_ = tx.Rollback(ctx)
		return fmt.Errorf("settings: set tenant guc: %w", err)
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback(ctx)
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("settings: commit tx: %w", err)
	}
	return nil
}

// read scans one column of the tenant's row into dest, which stays as it is
// when there is no row.
func (s *PostgresStore) read(ctx context.Context, tenantID uuid.UUID, column string, dest any) error {
	return s.inTx(ctx, tenantID, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `select `+column+` from resonans_app.tenant_settings where tenant_id = $1`, tenantID).Scan(dest)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("settings: read %s: %w", column, err)
		}
		return nil
	})
}

// write stores one column of the tenant's row, making the row if needed.
func (s *PostgresStore) write(ctx context.Context, tenantID uuid.UUID, column string, value any) error {
	return s.inTx(ctx, tenantID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx,
			`insert into resonans_app.tenant_settings (tenant_id, `+column+`, updated_at)
			 values ($1, $2, now())
			 on conflict (tenant_id) do update set `+column+` = excluded.`+column+`, updated_at = now()`,
			tenantID, value); err != nil {
			return fmt.Errorf("settings: write %s: %w", column, err)
		}
		return nil
	})
}

// list is a jsonb column's value: an empty list, never null.
func list(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

// EnabledTypes implements Store. No row = all types enabled (empty).
func (s *PostgresStore) EnabledTypes(ctx context.Context, tenantID uuid.UUID) ([]string, error) {
	var out []string
	err := s.read(ctx, tenantID, "enabled_types", &out)
	return out, err
}

// SetEnabledTypes implements Store.
func (s *PostgresStore) SetEnabledTypes(ctx context.Context, tenantID uuid.UUID, types []string) error {
	return s.write(ctx, tenantID, "enabled_types", list(types))
}

// PreviewAddresses implements Store. The first is in a column of its own, which
// the version before there were several reads and writes; it is empty when that
// version took the first address away and left the others.
func (s *PostgresStore) PreviewAddresses(ctx context.Context, tenantID uuid.UUID) ([]PreviewAddress, error) {
	var first PreviewAddress
	var more []PreviewAddress
	err := s.inTx(ctx, tenantID, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `select preview_name, preview_url, more_previews from resonans_app.tenant_settings where tenant_id = $1`, tenantID).
			Scan(&first.Name, &first.URL, &more)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("settings: read preview addresses: %w", err)
		}
		return nil
	})
	if err != nil || first.URL == "" {
		return more, err
	}
	return append([]PreviewAddress{first}, more...), nil
}

// SetPreviewAddresses implements Store.
func (s *PostgresStore) SetPreviewAddresses(ctx context.Context, tenantID uuid.UUID, all []PreviewAddress) error {
	first, more := PreviewAddress{Name: DefaultPreviewAddress}, []PreviewAddress{}
	if len(all) > 0 {
		first, more = all[0], append(more, all[1:]...)
	}
	return s.inTx(ctx, tenantID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx,
			`insert into resonans_app.tenant_settings (tenant_id, preview_name, preview_url, more_previews, updated_at)
			 values ($1, $2, $3, $4, now())
			 on conflict (tenant_id) do update set preview_name = excluded.preview_name, preview_url = excluded.preview_url,
			   more_previews = excluded.more_previews, updated_at = now()`,
			tenantID, first.Name, first.URL, more); err != nil {
			return fmt.Errorf("settings: write preview addresses: %w", err)
		}
		return nil
	})
}

// Locales implements Store.
func (s *PostgresStore) Locales(ctx context.Context, tenantID uuid.UUID) ([]string, error) {
	var out []string
	err := s.read(ctx, tenantID, "locales", &out)
	return out, err
}

// SetLocales implements Store.
func (s *PostgresStore) SetLocales(ctx context.Context, tenantID uuid.UUID, locales []string) error {
	return s.write(ctx, tenantID, "locales", list(locales))
}

// HomePage implements Store.
func (s *PostgresStore) HomePage(ctx context.Context, tenantID uuid.UUID) (uuid.UUID, error) {
	var out *uuid.UUID
	if err := s.read(ctx, tenantID, "home_document_id", &out); err != nil || out == nil {
		return uuid.Nil, err
	}
	return *out, nil
}

// SetHomePage implements Store.
func (s *PostgresStore) SetHomePage(ctx context.Context, tenantID, document uuid.UUID) error {
	var id *uuid.UUID
	if document != uuid.Nil {
		id = &document
	}
	return s.write(ctx, tenantID, "home_document_id", id)
}

// ApprovalRequired implements Store.
func (s *PostgresStore) ApprovalRequired(ctx context.Context, tenantID uuid.UUID) (bool, error) {
	var on bool
	err := s.read(ctx, tenantID, "approval_required", &on)
	return on, err
}

// SetApprovalRequired implements Store.
func (s *PostgresStore) SetApprovalRequired(ctx context.Context, tenantID uuid.UUID, on bool) error {
	return s.write(ctx, tenantID, "approval_required", on)
}

// TimeZone implements Store.
func (s *PostgresStore) TimeZone(ctx context.Context, tenantID uuid.UUID) (string, error) {
	var out string
	err := s.read(ctx, tenantID, "time_zone", &out)
	return out, err
}

// SetTimeZone implements Store.
func (s *PostgresStore) SetTimeZone(ctx context.Context, tenantID uuid.UUID, name string) error {
	return s.write(ctx, tenantID, "time_zone", name)
}
