//go:build integration

// The Postgres asset store against a real Postgres. Until these cells existed,
// no test called media.NewPostgresStore, the store production runs.
//
// 🔴 As a role WITHOUT bypassrls (testpg.AppPool), never as the migrator. The
// store's queries carry no tenant_id — List has no WHERE on the tenant at all —
// so isolation is the RLS policy alone, and a superuser would read across
// tenants. TestPostgresAssetIsolationIsTheRoles shows that on the same row.
package media

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/30blackbirds/resotone/internal/persistence"
	"github.com/30blackbirds/resotone/internal/testpg"
)

func assetStores(t *testing.T) (app, migrator *PostgresStore) {
	t.Helper()
	pool, scopedDSN := testpg.PoolDSN(t)
	if _, err := persistence.Migrate(context.Background(), pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return NewPostgresStore(testpg.AppPool(t, pool, scopedDSN, "media_it_app")), NewPostgresStore(pool)
}

func pgAsset(t *testing.T, s *PostgresStore, tenant uuid.UUID, name string) Asset {
	t.Helper()
	w, h := 640, 480
	a, err := s.Create(context.Background(), tenant, Asset{
		Kind: KindImage, StorageKey: tenant.String() + "/" + name, Filename: name,
		Mime: "image/png", SizeBytes: 1234, Width: &w, Height: &h,
	})
	if err != nil {
		t.Fatalf("Create(%s): %v", name, err)
	}
	return a
}

func TestPostgresAssetIsolationIsTheRoles(t *testing.T) {
	ctx := context.Background()
	app, migrator := assetStores(t)
	tenantA, tenantB := uuid.New(), uuid.New()
	a := pgAsset(t, app, tenantA, "private.png")

	// NEGATIVE CONTROL, on the same row: the migrator bypasses RLS.
	if got, err := migrator.List(ctx, tenantB, ListFilter{}); err != nil || len(got.Assets) != 1 {
		t.Fatalf("control: the migrator listed %d rows as tenant B (%v), want 1 — "+
			"nothing below can show that RLS is what isolates", len(got.Assets), err)
	}

	if got, err := app.List(ctx, tenantB, ListFilter{Deleted: DeletedInclude}); err != nil || len(got.Assets) != 0 || got.Total != 0 {
		t.Errorf("List as tenant B = %d rows, %v; want 0", len(got.Assets), err)
	}
	if _, err := app.Get(ctx, tenantB, a.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("Get across tenants err = %v, want ErrNotFound", err)
	}
	if _, err := app.SoftDelete(ctx, tenantB, a.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("SoftDelete across tenants err = %v, want ErrNotFound", err)
	}
	if got, err := app.Get(ctx, tenantA, a.ID); err != nil || got.IsDeleted() {
		t.Errorf("after B's attempt, A reads deleted=%v (%v); want it untouched", got.IsDeleted(), err)
	}
}

func TestPostgresAssetRoundTrip(t *testing.T) {
	ctx := context.Background()
	app, _ := assetStores(t)
	tenant := uuid.New()
	a := pgAsset(t, app, tenant, "photo.png")

	got, err := app.Get(ctx, tenant, a.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.TenantID != tenant || got.Kind != KindImage || got.Mime != "image/png" || got.SizeBytes != 1234 ||
		got.Width == nil || *got.Width != 640 || got.Height == nil || *got.Height != 480 || got.CreatedAt.IsZero() {
		t.Errorf("round trip = %+v", got)
	}
	// An asset created without a focus point has none, and no tags but an
	// empty list (never null in JSON).
	if got.Focus != nil || got.Tags == nil || len(got.Tags) != 0 {
		t.Errorf("default focus %v, tags %#v; want nil and []", got.Focus, got.Tags)
	}
	file, err := app.Create(ctx, tenant, Asset{
		Kind: KindFile, StorageKey: "k.pdf", Filename: "k.pdf", Mime: "application/pdf",
		Focus: &Focus{X: 0.5, Y: 0.25},
	})
	if err != nil || file.Width != nil || file.Height != nil {
		t.Fatalf("Create(file) = width %v height %v, %v; want no dimensions", file.Width, file.Height, err)
	}
	if file.Focus == nil || *file.Focus != (Focus{X: 0.5, Y: 0.25}) {
		t.Errorf("given focus was not kept: %v", file.Focus)
	}
	if _, err := app.Get(ctx, tenant, uuid.New()); !errors.Is(err, ErrNotFound) {
		t.Errorf("Get(unknown) err = %v, want ErrNotFound", err)
	}

	page, err := app.List(ctx, tenant, ListFilter{})
	list := page.Assets
	if err != nil || len(list) != 2 || page.Total != 2 || list[0].ID != file.ID {
		t.Errorf("List = %d assets (%v); want 2, newest first", len(list), err)
	}
}

func TestPostgresAssetBin(t *testing.T) {
	ctx := context.Background()
	app, _ := assetStores(t)
	tenant := uuid.New()
	a := pgAsset(t, app, tenant, "old.png")

	if _, err := app.Restore(ctx, tenant, a.ID); !errors.Is(err, ErrNotDeleted) {
		t.Fatalf("Restore(live) err = %v, want ErrNotDeleted", err)
	}
	del, err := app.SoftDelete(ctx, tenant, a.ID)
	if err != nil || !del.IsDeleted() {
		t.Fatalf("SoftDelete = deleted:%v, %v", del.IsDeleted(), err)
	}
	if _, err := app.SoftDelete(ctx, tenant, a.ID); !errors.Is(err, ErrDeleted) {
		t.Errorf("second SoftDelete err = %v, want ErrDeleted", err)
	}
	// classifyAssetMiss: the bin is told apart from "never existed".
	if _, err := app.Get(ctx, tenant, a.ID); !errors.Is(err, ErrDeleted) {
		t.Errorf("Get(deleted) err = %v, want ErrDeleted", err)
	}
	live, _ := app.List(ctx, tenant, ListFilter{})
	bin, _ := app.List(ctx, tenant, ListFilter{Deleted: DeletedOnly})
	all, _ := app.List(ctx, tenant, ListFilter{Deleted: DeletedInclude})
	if len(live.Assets) != 0 || len(bin.Assets) != 1 || len(all.Assets) != 1 {
		t.Errorf("List live/bin/all = %d/%d/%d, want 0/1/1", len(live.Assets), len(bin.Assets), len(all.Assets))
	}

	back, err := app.Restore(ctx, tenant, a.ID)
	if err != nil || back.IsDeleted() {
		t.Fatalf("Restore = deleted:%v, %v", back.IsDeleted(), err)
	}
	if _, err := app.Get(ctx, tenant, a.ID); err != nil {
		t.Errorf("Get after restore: %v", err)
	}
	if _, err := app.Restore(ctx, tenant, uuid.New()); !errors.Is(err, ErrNotFound) {
		t.Errorf("Restore(unknown) err = %v, want ErrNotFound", err)
	}
	if _, err := app.SoftDelete(ctx, tenant, uuid.New()); !errors.Is(err, ErrNotFound) {
		t.Errorf("SoftDelete(unknown) err = %v, want ErrNotFound", err)
	}
}

func TestPostgresLiveKey(t *testing.T) {
	app, _ := assetStores(t)
	contractLiveKey(t, app)
}

// Every request for a public file asks LiveKey, so it may not read through the
// project's files: the plan is an index lookup on the key, under row level
// security, and stays one in a large project.
func TestPostgresLiveKeyUsesItsIndex(t *testing.T) {
	ctx := context.Background()
	app, migrator := assetStores(t)
	var plan string
	if err := app.inTx(ctx, tenantA, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `insert into resonans_app.assets (tenant_id, kind, storage_key, filename, mime, size_bytes)
			select $1::uuid, 'image', $1::uuid::text || '/' || gen_random_uuid() || '-x.jpg', 'x.jpg', 'image/jpeg', 1
			from generate_series(1, 5000)`, tenantA); err != nil {
			return err
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := migrator.pool.Exec(ctx, "analyze resonans_app.assets"); err != nil {
		t.Fatal(err)
	}
	if err := app.inTx(ctx, tenantA, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "explain (analyze, format json) "+liveKeyQuery, tenantA, tenantA.String()+"/none").Scan(&plan)
	}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(plan, "assets_tenant_live_key_idx") || !strings.Contains(plan, "storage_key = ") || strings.Contains(plan, "Rows Removed by Filter") {
		t.Errorf("the lookup does not go straight to the key:\n%s", plan)
	}
}

func TestStoredInPostgres(t *testing.T) {
	app, _ := assetStores(t)
	storedContract(t, app)
}
