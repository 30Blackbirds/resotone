//go:build integration

package app

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/activity/activitytest"
	"github.com/30blackbirds/resotone/internal/persistence"
	"github.com/30blackbirds/resotone/internal/testfake"
	"github.com/30blackbirds/resotone/internal/testpg"
)

// TestProjectRoutesAndActivity on Postgres: the same requests leave the same
// entries, and what may be in none is nowhere in the table.
func TestProjectRoutesAndActivityOnPostgres(t *testing.T) {
	ctx := context.Background()
	admin, dsn := testpg.PoolDSN(t)
	if _, err := persistence.Migrate(ctx, admin); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool := testpg.AppPool(t, admin, dsn, "activity_it_app")
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := admin.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	org, name := testfake.Organisation(0), testfake.Band(0).Name
	orgID := uuid.New()
	exec(`insert into resonans_app.organisations (id, name, slug) values ($1, $2, $3)`, orgID, org.Name, org.Slug)
	for _, as := range []string{activitytest.AnAdmin, activitytest.AKey} {
		t.Run(as, func(t *testing.T) {
			project := uuid.New()
			exec(`insert into resonans_app.projects (id, org_id, name, slug) values ($1, $2, $3, $4)`, project, orgID, name, as)
			who := sendersOf(project)
			for sender, a := range who {
				for _, id := range []uuid.UUID{a.UserID, a.KeyOwner} {
					if id != uuid.Nil {
						exec(`insert into resonans_app.people (id, issuer, sub, display_name) values ($1, 'activity', $2, $3)`, id, as+sender, testfake.Person(0).Name)
					}
				}
			}
			f, failCalls := projectAPI(t, pool, nil, who)
			f.Rows = func() []activity.Row { return activitytest.AllRows(t, admin) }
			activitytest.ProjectRoutes(f, activitytest.Site{ID: project, Name: name, ByKey: as == activitytest.AKey, FailCalls: failCalls})
			f.HoldsNone(testfake.Person(0).Name)
		})
	}
}
