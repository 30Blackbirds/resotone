//go:build integration

package persistence

import (
	"context"
	"io/fs"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/settings"
	"github.com/30blackbirds/resotone/internal/testpg"
	"github.com/30blackbirds/resotone/migrations"
)

const previewAddresses = "0056_preview_addresses.sql"

// without is every migration but one.
func without(t *testing.T, name string) fs.FS {
	t.Helper()
	out := fstest.MapFS{}
	names, err := fs.Glob(migrations.FS, "*.sql")
	if err != nil || !slices.Contains(names, name) {
		t.Fatalf("migrations = %v, %v; want %s among them", names, err, name)
	}
	for _, n := range names {
		if n == name {
			continue
		}
		data, err := fs.ReadFile(migrations.FS, n)
		if err != nil {
			t.Fatal(err)
		}
		out[n] = &fstest.MapFile{Data: data}
	}
	return out
}

// 0056 on an installation that has rows and already ran 0057, which was made
// first: it is run all the same. The address a project has becomes the first
// one, "Production", and the version before this one goes on beside it.
func TestUpgradeNamesTheAddressAProjectHas(t *testing.T) {
	ctx := context.Background()
	pool := testpg.Pool(t)
	if _, err := migrateFS(ctx, pool, without(t, previewAddresses)); err != nil {
		t.Fatalf("migrate past 0056: %v", err)
	}
	// What the version before this one runs.
	const write = `insert into resonans_app.tenant_settings (tenant_id, preview_url) values ($1, $2)
		on conflict (tenant_id) do update set preview_url = excluded.preview_url`
	const site, other = "https://site.example/preview/{type}/{slug}?token={token}", "https://other.example/p/{slug}?token={token}"
	with, none, later := uuid.New(), uuid.New(), uuid.New()
	put := func(project uuid.UUID, url string) {
		t.Helper()
		if _, err := pool.Exec(ctx, write, project, url); err != nil {
			t.Fatalf("the version before this one cannot write: %v", err)
		}
	}
	put(with, site)
	put(none, "")
	if applied, err := Migrate(ctx, pool); err != nil || !slices.Equal(applied, []string{previewAddresses}) {
		t.Fatalf("migrate = %v, %v; want 0056 alone", applied, err)
	}
	if applied, err := Migrate(ctx, pool); err != nil || len(applied) != 0 {
		t.Fatalf("migrate again = %v, %v; want nothing", applied, err)
	}

	store := settings.NewPostgresStore(pool)
	want := func(when string, project uuid.UUID, all ...settings.PreviewAddress) {
		t.Helper()
		if got, err := store.PreviewAddresses(ctx, project); err != nil || !slices.Equal(got, all) {
			t.Errorf("%s: %v, %v; want %v", when, got, err, all)
		}
	}
	production, staging := settings.PreviewAddress{Name: "Production", URL: site}, settings.PreviewAddress{Name: "Staging", URL: other}
	want("a project with an address", with, production)
	want("a project without", none)

	// Both versions run for a while: what one writes the other reads.
	put(later, site)
	want("made by the version before", later, production)
	if err := store.SetPreviewAddresses(ctx, with, []settings.PreviewAddress{production, staging}); err != nil {
		t.Fatal(err)
	}
	put(with, other)
	want("changed by the version before", with, settings.PreviewAddress{Name: "Production", URL: other}, staging)
	put(with, "")
	want("taken away by the version before", with, staging)
}
