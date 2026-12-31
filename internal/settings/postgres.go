package settings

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

// read scans columns of the tenant's row into dest, which stay as they are when
// there is no row.
func (s *PostgresStore) read(ctx context.Context, tenantID uuid.UUID, columns string, dest ...any) error {
	return s.inTx(ctx, tenantID, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `select `+columns+` from resonans_app.tenant_settings where tenant_id = $1`, tenantID).Scan(dest...)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("settings: read %s: %w", columns, err)
		}
		return nil
	})
}

// column is a column of the tenant's row and its new value.
type column struct {
	name  string
	value any
}

// write stores columns of the tenant's row, making the row if needed. When that
// changed any, it writes the entry about it, which is given the project's name
// and the columns that changed.
func (s *PostgresStore) write(ctx context.Context, tenantID uuid.UUID, about func(name string, changed []string) activity.Entry, columns ...column) error {
	args := []any{tenantID}
	var names, sets, changes []string
	for _, c := range columns {
		args = append(args, c.value)
		names = append(names, c.name)
		sets = append(sets, fmt.Sprintf("%s = $%d", c.name, len(args)))
		changes = append(changes, fmt.Sprintf("case when t.%s is distinct from was.%s then '%s' end", c.name, c.name, c.name))
	}
	list := strings.Join(names, ", ")
	return s.inTx(ctx, tenantID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `insert into resonans_app.tenant_settings (tenant_id) values ($1) on conflict do nothing`, tenantID); err != nil {
			return fmt.Errorf("settings: make the row: %w", err)
		}
		var name string
		var changed []string
		if err := tx.QueryRow(ctx, `update resonans_app.tenant_settings t set `+strings.Join(sets, ", ")+`, updated_at = now()
			from (select `+list+` from resonans_app.tenant_settings where tenant_id = $1 for update) was
			where t.tenant_id = $1
			returning coalesce((select name from resonans_app.projects where id = $1), ''),
			          array_remove(array[`+strings.Join(changes, ", ")+`], null)`, args...).Scan(&name, &changed); err != nil {
			return fmt.Errorf("settings: write %s: %w", list, err)
		}
		if len(changed) == 0 {
			return nil
		}
		return activity.Record(ctx, tx, about(name, changed))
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
	return s.write(ctx, tenantID, func(name string, _ []string) activity.Entry { return updated(tenantID, name, "enabledTypes") },
		column{"enabled_types", list(types)})
}

// PreviewAddresses implements Store. The first is in a column of its own, which
// the version before there were several reads and writes; it is empty when that
// version took the first address away and left the others.
func (s *PostgresStore) PreviewAddresses(ctx context.Context, tenantID uuid.UUID) ([]PreviewAddress, error) {
	var first PreviewAddress
	var more []PreviewAddress
	err := s.read(ctx, tenantID, "preview_name, preview_url, more_previews", &first.Name, &first.URL, &more)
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
	return s.write(ctx, tenantID, func(name string, _ []string) activity.Entry { return previewAddressesSet(tenantID, name, len(all)) },
		column{"preview_name", first.Name}, column{"preview_url", first.URL}, column{"more_previews", more})
}

// LanguageChoice implements Store.
func (s *PostgresStore) LanguageChoice(ctx context.Context, tenantID uuid.UUID) (LanguageChoice, error) {
	out := LanguageChoice{Fallback: true}
	err := s.read(ctx, tenantID, "locales, default_locale, language_fallback", &out.Locales, &out.Default, &out.Fallback)
	return out, err
}

// SetLanguageChoice implements Store.
func (s *PostgresStore) SetLanguageChoice(ctx context.Context, tenantID uuid.UUID, c LanguageChoice) error {
	return s.write(ctx, tenantID, func(name string, _ []string) activity.Entry { return languagesChanged(tenantID, name, len(c.Locales)) },
		column{"locales", list(c.Locales)}, column{"default_locale", c.Default}, column{"language_fallback", c.Fallback})
}

// Documents implements Store.
func (s *PostgresStore) Documents(ctx context.Context, tenantID uuid.UUID) (Documents, error) {
	var out Documents
	err := s.read(ctx, tenantID, "default_type, special_slugs", &out.DefaultType, &out.SpecialSlugs)
	return out, err
}

// SetDocuments implements Store.
func (s *PostgresStore) SetDocuments(ctx context.Context, tenantID uuid.UUID, d Documents) error {
	return s.write(ctx, tenantID, func(name string, changed []string) activity.Entry {
		fields := map[string]string{"default_type": "defaultType", "special_slugs": "specialSlugs"}
		for i, c := range changed {
			changed[i] = fields[c]
		}
		return updated(tenantID, name, changed...)
	}, column{"default_type", d.DefaultType}, column{"special_slugs", d.SpecialSlugs})
}

// MediaRules implements Store.
func (s *PostgresStore) MediaRules(ctx context.Context, tenantID uuid.UUID) (MediaRules, error) {
	var out MediaRules
	err := s.read(ctx, tenantID, "max_upload_bytes, upload_types, require_alt", &out.MaxBytes, &out.AllowedTypes, &out.RequireAlt)
	return out, err
}

// SetMediaRules implements Store.
func (s *PostgresStore) SetMediaRules(ctx context.Context, tenantID uuid.UUID, r MediaRules) error {
	return s.write(ctx, tenantID, func(name string, _ []string) activity.Entry { return mediaRulesChanged(tenantID, name) },
		column{"max_upload_bytes", r.MaxBytes}, column{"upload_types", list(r.AllowedTypes)}, column{"require_alt", r.RequireAlt})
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
	return s.write(ctx, tenantID, func(name string, _ []string) activity.Entry { return updated(tenantID, name, "homePage") },
		column{"home_document_id", id})
}

// ApprovalRequired implements Store.
func (s *PostgresStore) ApprovalRequired(ctx context.Context, tenantID uuid.UUID) (bool, error) {
	var on bool
	err := s.read(ctx, tenantID, "approval_required", &on)
	return on, err
}

// SetApprovalRequired implements Store.
func (s *PostgresStore) SetApprovalRequired(ctx context.Context, tenantID uuid.UUID, on bool) error {
	return s.write(ctx, tenantID, func(name string, _ []string) activity.Entry { return approvalRequiredSet(tenantID, name, on) },
		column{"approval_required", on})
}

// TimeZone implements Store.
func (s *PostgresStore) TimeZone(ctx context.Context, tenantID uuid.UUID) (string, error) {
	var out string
	err := s.read(ctx, tenantID, "time_zone", &out)
	return out, err
}

// SetTimeZone implements Store.
func (s *PostgresStore) SetTimeZone(ctx context.Context, tenantID uuid.UUID, name string) error {
	return s.write(ctx, tenantID, func(name string, _ []string) activity.Entry { return updated(tenantID, name, "timeZone") },
		column{"time_zone", name})
}
