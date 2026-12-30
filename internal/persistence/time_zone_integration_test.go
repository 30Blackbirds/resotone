//go:build integration

package persistence

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/testpg"
)

// 0055 on an installation that has settings: every project keeps its settings
// and has no time zone, and the version before this one goes on writing rows.
func TestUpgradeGivesNoProjectATimeZone(t *testing.T) {
	ctx := context.Background()
	pool := testpg.Pool(t)
	if _, err := migrateFS(ctx, pool, before(t, "0055")); err != nil {
		t.Fatalf("migrate to 0054: %v", err)
	}
	// What the version before this one runs.
	const write = `insert into resonans_app.tenant_settings (tenant_id, locales) values ($1, '["da","en"]')
		on conflict (tenant_id) do update set locales = excluded.locales`
	old, later := uuid.New(), uuid.New()
	if _, err := pool.Exec(ctx, write, old); err != nil {
		t.Fatal(err)
	}
	if applied, err := Migrate(ctx, pool); err != nil || len(applied) == 0 || applied[0] != "0055_project_time_zone.sql" {
		t.Fatalf("migrate = %v, %v; want 0055 and what came after it", applied, err)
	}
	for _, project := range []uuid.UUID{old, later} {
		if _, err := pool.Exec(ctx, write, project); err != nil {
			t.Fatalf("the version before this one can no longer write: %v", err)
		}
		var zone string
		var locales []string
		if err := pool.QueryRow(ctx, `select time_zone, array(select jsonb_array_elements_text(locales)) from resonans_app.tenant_settings where tenant_id = $1`, project).Scan(&zone, &locales); err != nil || zone != "" || len(locales) != 2 {
			t.Errorf("settings = %q, %v, %v; want no time zone and both languages", zone, locales, err)
		}
	}
}
