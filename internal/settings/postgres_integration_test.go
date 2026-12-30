//go:build integration

// The Postgres settings store against a real Postgres. Until these cells
// existed, no test called settings.NewPostgresStore — and its queries once
// lacked the resonans_app schema prefix, a 500 that only a database finds.
// Run as a role WITHOUT bypassrls (testpg.AppPool), like the other stores.
package settings

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/30blackbirds/resotone/internal/persistence"
	"github.com/30blackbirds/resotone/internal/testpg"
)

func settingsStores(t *testing.T) (app, migrator *PostgresStore) {
	t.Helper()
	pool, scopedDSN := testpg.PoolDSN(t)
	if _, err := persistence.Migrate(context.Background(), pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return NewPostgresStore(testpg.AppPool(t, pool, scopedDSN, "settings_it_app")), NewPostgresStore(pool)
}

func firstPreview(ctx context.Context, s Store, tenant uuid.UUID) (string, error) {
	all, err := s.PreviewAddresses(ctx, tenant)
	return FirstPreviewURL(all), err
}

func setFirstPreview(ctx context.Context, s Store, tenant uuid.UUID, template string) error {
	return s.SetPreviewAddresses(ctx, tenant, WithFirstPreviewURL(nil, template))
}

func TestPostgresSettingsRoundTrip(t *testing.T) {
	ctx := context.Background()
	app, _ := settingsStores(t)
	tenant := uuid.New()

	// No row yet: every type, no preview.
	if got, err := app.EnabledTypes(ctx, tenant); err != nil || len(got) != 0 {
		t.Fatalf("EnabledTypes(no row) = %v, %v; want empty", got, err)
	}
	if got, err := firstPreview(ctx, app, tenant); err != nil || got != "" {
		t.Fatalf("PreviewURL(no row) = %q, %v; want empty", got, err)
	}

	// Each upsert writes only its own column. The row is created by the first
	// one either way, so each order must leave the other column intact.
	if err := app.SetEnabledTypes(ctx, tenant, []string{"post", "page"}); err != nil {
		t.Fatalf("SetEnabledTypes: %v", err)
	}
	if got, err := firstPreview(ctx, app, tenant); err != nil || got != "" {
		t.Fatalf("PreviewURL after only the profile was set = %q, %v; want empty, no error", got, err)
	}
	const tpl = "https://site.example/preview/{type}/{slug}?token={token}"
	if err := setFirstPreview(ctx, app, tenant, tpl); err != nil {
		t.Fatalf("SetPreviewURL: %v", err)
	}
	if got, _ := app.EnabledTypes(ctx, tenant); len(got) != 2 || got[0] != "post" || got[1] != "page" {
		t.Fatalf("EnabledTypes after setting the preview = %v; the profile was overwritten", got)
	}
	if got, _ := firstPreview(ctx, app, tenant); got != tpl {
		t.Fatalf("PreviewURL = %q, want %q", got, tpl)
	}

	// Reset paths: nil re-enables everything; "" turns visual editing off.
	if err := app.SetEnabledTypes(ctx, tenant, nil); err != nil {
		t.Fatalf("SetEnabledTypes(nil): %v", err)
	}
	if got, _ := app.EnabledTypes(ctx, tenant); len(got) != 0 {
		t.Fatalf("EnabledTypes after reset = %v, want empty", got)
	}
	if err := setFirstPreview(ctx, app, tenant, ""); err != nil {
		t.Fatalf("SetPreviewURL(\"\"): %v", err)
	}
	if got, _ := firstPreview(ctx, app, tenant); got != "" {
		t.Fatalf("PreviewURL after reset = %q", got)
	}

	// A tenant whose row was created by the PREVIEW first keeps an empty profile.
	other := uuid.New()
	if err := setFirstPreview(ctx, app, other, tpl); err != nil {
		t.Fatalf("SetPreviewURL(other): %v", err)
	}
	if got, err := app.EnabledTypes(ctx, other); err != nil || len(got) != 0 {
		t.Fatalf("EnabledTypes for a row created by the preview = %v, %v; want empty (all types)", got, err)
	}
}

func TestPostgresSettingsAreTenantScoped(t *testing.T) {
	ctx := context.Background()
	app, migrator := settingsStores(t)
	a, b := uuid.New(), uuid.New()
	if err := app.SetEnabledTypes(ctx, a, []string{"post"}); err != nil {
		t.Fatal(err)
	}
	if err := setFirstPreview(ctx, app, a, "https://a.example/p?token={token}"); err != nil {
		t.Fatal(err)
	}
	if got, err := app.EnabledTypes(ctx, b); err != nil || len(got) != 0 {
		t.Errorf("tenant b's profile = %v, %v; want empty", got, err)
	}
	if got, err := firstPreview(ctx, app, b); err != nil || got != "" {
		t.Errorf("tenant b's preview = %q, %v; want empty", got, err)
	}
	// B writing its own row must not touch A's.
	if err := app.SetEnabledTypes(ctx, b, []string{"page"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := app.EnabledTypes(ctx, a); len(got) != 1 || got[0] != "post" {
		t.Errorf("tenant a's profile after b wrote = %v", got)
	}
	// Control: the migrator reads the same rows, so the store is reading real data.
	if got, err := migrator.EnabledTypes(ctx, a); err != nil || len(got) != 1 {
		t.Errorf("control: the migrator reads a's profile as %v, %v", got, err)
	}
}

// The home page and the languages of US-R041 and US-R043, project by project,
// as a role that row-level security applies to.
func TestPostgresProjectSettings(t *testing.T) {
	app, _ := settingsStores(t)
	checkProjectSettings(t, app)
}

// The preview addresses of US-R311, project by project, as a role that row-level
// security applies to.
func TestPostgresPreviewAddresses(t *testing.T) {
	app, _ := settingsStores(t)
	checkPreviewAddresses(t, app)
}

// 🔴 US-R311: row-level security alone keeps the addresses of a project from
// another. The rows are read and written past the store, with no "where" to
// hide behind.
func TestPostgresPreviewAddressesAreTenantIsolated(t *testing.T) {
	ctx := context.Background()
	app, _ := settingsStores(t)
	mine, theirs := uuid.New(), uuid.New()
	for _, p := range []uuid.UUID{mine, theirs} {
		if err := app.SetPreviewAddresses(ctx, p, []PreviewAddress{previewAt("Production"), previewAt("Staging")}); err != nil {
			t.Fatal(err)
		}
	}
	err := app.inTx(ctx, mine, func(tx pgx.Tx) error {
		var seen int
		if err := tx.QueryRow(ctx, `select count(*) from resonans_app.tenant_settings where more_previews <> '[]'`).Scan(&seen); err != nil {
			return err
		}
		if seen != 1 {
			t.Errorf("a project reads the addresses of %d projects, want its own only", seen)
		}
		tag, err := tx.Exec(ctx, `update resonans_app.tenant_settings set preview_name = 'Mine', more_previews = '[]'`)
		if tag.RowsAffected() != 1 {
			t.Errorf("a project changes the addresses of %d projects, want its own only", tag.RowsAffected())
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := app.PreviewAddresses(ctx, theirs); err != nil || len(got) != 2 || got[0].Name != "Production" {
		t.Errorf("the other project's addresses = %v, %v", got, err)
	}
}

// 🔴 An unreadable table is an ERROR, never the "no row" default. For the
// profile, empty means every type is enabled, so a read failure reported as
// empty would open the whole registry: fail-open by a swallowed error. Each
// method is run against a role that has lost its grant on the table.
//
// Two mechanisms hold this, and the cell guards the PROPERTY, not one line:
// the read branch returns its error, and a failed statement aborts the
// transaction, so inTx's Commit fails too. Measured: swallowing the read error
// alone still reaches the caller as "commit unexpectedly resulted in
// rollback"; only with the commit error ignored as well does EnabledTypes
// return ([], nil) — and then this cell fails.
func TestPostgresSettingsFailClosedWhenTheTableIsUnreadable(t *testing.T) {
	ctx := context.Background()
	pool, scopedDSN := testpg.PoolDSN(t)
	if _, err := persistence.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	app := NewPostgresStore(testpg.AppPool(t, pool, scopedDSN, "settings_it_noread"))
	tenant := uuid.New()
	if err := app.SetEnabledTypes(ctx, tenant, []string{"post"}); err != nil {
		t.Fatalf("control: SetEnabledTypes with the grant: %v", err)
	}
	if _, err := pool.Exec(ctx, "revoke all on resonans_app.tenant_settings from settings_it_noread_"+testpg.Scope(t)); err != nil {
		t.Fatalf("revoke: %v", err)
	}

	if got, err := app.EnabledTypes(ctx, tenant); err == nil {
		t.Errorf("EnabledTypes on an unreadable table = %v, nil; want an error, not the all-types default", got)
	}
	if got, err := firstPreview(ctx, app, tenant); err == nil {
		t.Errorf("PreviewURL on an unreadable table = %q, nil; want an error", got)
	}
	if got, err := app.HomePage(ctx, tenant); err == nil {
		t.Errorf("HomePage on an unreadable table = %s, nil; want an error", got)
	}
	if err := app.SetEnabledTypes(ctx, tenant, []string{"page"}); err == nil {
		t.Error("SetEnabledTypes without the grant succeeded")
	}
	if err := setFirstPreview(ctx, app, tenant, "https://x.example/p?token={token}"); err == nil {
		t.Error("SetPreviewURL without the grant succeeded")
	}

	// A canceled context fails before any query, and says so.
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := NewPostgresStore(pool).EnabledTypes(canceled, tenant); err == nil {
		t.Error("EnabledTypes with a canceled context succeeded")
	}
}
