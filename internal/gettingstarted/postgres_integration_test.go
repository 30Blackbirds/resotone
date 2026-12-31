//go:build integration

// The store against a real Postgres, as a role WITHOUT bypassrls
// (testpg.AppPool), so the tenant policy is what keeps projects apart.
package gettingstarted

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/30blackbirds/resotone/internal/persistence"
	"github.com/30blackbirds/resotone/internal/testpg"
)

func TestPostgresContract(t *testing.T) {
	ctx := context.Background()
	pool, scopedDSN := testpg.PoolDSN(t)
	if _, err := persistence.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	app := NewPostgresStore(testpg.AppPool(t, pool, scopedDSN, "gettingstarted_it_app"))
	runContract(t, app)

	// The policy, and not the queries, keeps projects apart: in a transaction
	// for one project no row of another is seen, changed or made.
	mine, theirs, person := uuid.New(), uuid.New(), uuid.New()
	for _, tenant := range []uuid.UUID{mine, theirs} {
		if err := app.Update(ctx, tenant, Change{Done: map[string]bool{"page": true}}); err != nil {
			t.Fatal(err)
		}
		if err := app.SetDismissed(ctx, tenant, person, true); err != nil {
			t.Fatal(err)
		}
	}
	for table, insert := range map[string]string{
		"getting_started":           `insert into resonans_app.getting_started (tenant_id) values (gen_random_uuid())`,
		"getting_started_dismissed": `insert into resonans_app.getting_started_dismissed (tenant_id, person_id) values (gen_random_uuid(), gen_random_uuid())`,
	} {
		var tenants []uuid.UUID
		if err := app.inTx(ctx, mine, func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, `select tenant_id from resonans_app.`+table)
			if err != nil {
				return err
			}
			tenants, err = pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if len(tenants) != 1 || tenants[0] != mine {
			t.Errorf("%s shows the rows of %v", table, tenants)
		}
		if err := app.exec(ctx, mine, insert); err == nil {
			t.Errorf("%s took a row for another project", table)
		}
	}
}

func TestPostgresDown(t *testing.T) {
	pool, _ := testpg.PoolDSN(t)
	s := NewPostgresStore(pool)
	pool.Close()
	ctx, tenant := context.Background(), uuid.New()
	if _, err := s.Get(ctx, tenant, tenant); err == nil {
		t.Error("read without a database")
	}
	if err := s.Update(ctx, tenant, Change{Source: ptr("new")}); err == nil {
		t.Error("marked without a database")
	}
}
