//go:build integration

// The comment store against a real Postgres, as a role WITHOUT bypassrls
// (testpg.AppPool), so the tenant policy is what keeps tenants apart.
package comments

import (
	"context"
	"testing"

	"github.com/30blackbirds/resotone/internal/persistence"
	"github.com/30blackbirds/resotone/internal/testpg"
)

func TestPostgresContract(t *testing.T) {
	pool, scopedDSN := testpg.PoolDSN(t)
	if _, err := persistence.Migrate(context.Background(), pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	app := NewPostgresStore(testpg.AppPool(t, pool, scopedDSN, "comments_it_app"))
	runContract(t, func(*testing.T) Store { return app })
}
