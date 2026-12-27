//go:build integration

package users

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/persistence"
	"github.com/30blackbirds/resotone/internal/testpg"
)

// stores returns the store on the app role (RLS applies) and the migrator pool
// for setting up and inspecting rows the app role may not see.
func stores(t *testing.T) (*PostgresStore, *pgxpool.Pool) {
	t.Helper()
	pool, dsn := testpg.PoolDSN(t)
	if _, err := persistence.Migrate(context.Background(), pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return NewPostgresStore(testpg.AppPool(t, pool, dsn, "users_store_app")), pool
}

// API keys on a real Postgres, as the app role (row level security applies),
// with the cases the in-memory store passes.
func TestPostgresAPIKeys(t *testing.T) {
	app, _ := stores(t)
	runKeyCases(t, app)
}

func TestPostgresDeliveryKeys(t *testing.T) {
	app, _ := stores(t)
	runDeliveryKeyCases(t, app)
}

// The table refuses a row that is neither kind of key, or both, and takes one
// that says only what a key for scripts needs.
func TestAPIKeyRowsHoldAnAccessOrARole(t *testing.T) {
	ctx := context.Background()
	s, admin := stores(t)
	tenant, id := uuid.New(), uuid.New()
	secret, hash, err := newSecret()
	if err != nil {
		t.Fatal(err)
	}
	insert := func(id uuid.UUID, role string, access any) error {
		_, err := admin.Exec(ctx, `insert into resonans_app.api_keys (id, tenant_id, name, role, access, secret_hash) values ($1, $2, 'x', $3, $4, $5)`, id, tenant, role, access, hash)
		return err
	}
	for name, c := range map[string]struct {
		role   string
		access any
	}{"both": {"viewer", "published"}, "neither": {"none", nil}, "an unknown access": {"none", "all"}, "an admin": {"admin", nil}} {
		if insert(uuid.New(), c.role, c.access) == nil {
			t.Errorf("%s: stored", name)
		}
	}
	if _, err := admin.Exec(ctx, `insert into resonans_app.api_keys (id, tenant_id, name, role, secret_hash) values ($1, $2, 'x', 'editor', $3)`, id, tenant, hash); err != nil {
		t.Fatal(err)
	}
	if a, err := s.VerifyKey(ctx, formatKey("", tenant, id, secret)); err != nil || a.Role != auth.RoleEditor {
		t.Errorf("a key stored without the optional columns = %+v, %v", a, err)
	}
	if list, err := s.ListKeys(ctx, tenant); err != nil || len(list) != 1 || list[0].Masked != "" || list[0].Role != "editor" {
		t.Errorf("list = %+v, %v", list, err)
	}
}
