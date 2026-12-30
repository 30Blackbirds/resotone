//go:build integration

package persistence

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/testpg"
)

// 0058 on an installation that has settings: nothing changes for a project that
// is there, and the version before this one goes on writing rows.
func TestUpgradeChangesNoProjectsSettings(t *testing.T) {
	ctx := context.Background()
	pool := testpg.Pool(t)
	if _, err := migrateFS(ctx, pool, before(t, "0058")); err != nil {
		t.Fatalf("migrate to 0057: %v", err)
	}
	// What the version before this one runs.
	const write = `insert into resonans_app.tenant_settings (tenant_id, locales) values ($1, '["da","en"]')
		on conflict (tenant_id) do update set locales = excluded.locales`
	old, later := uuid.New(), uuid.New()
	if _, err := pool.Exec(ctx, write, old); err != nil {
		t.Fatal(err)
	}
	if applied, err := Migrate(ctx, pool); err != nil || len(applied) == 0 || applied[0] != "0058_project_settings.sql" {
		t.Fatalf("migrate = %v, %v; want 0058 and what came after it", applied, err)
	}
	for _, project := range []uuid.UUID{old, later} {
		if _, err := pool.Exec(ctx, write, project); err != nil {
			t.Fatalf("the version before this one can no longer write: %v", err)
		}
		var asBefore bool
		if err := pool.QueryRow(ctx, `select default_type = '' and not special_slugs and default_locale = '' and language_fallback
			and max_upload_bytes = 0 and upload_types = '[]' and not require_alt and jsonb_array_length(locales) = 2
			from resonans_app.tenant_settings where tenant_id = $1`, project).Scan(&asBefore); err != nil || !asBefore {
			t.Errorf("the settings are as before = %v, %v", asBefore, err)
		}
	}
}
