//go:build integration

package app

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/activity/activitytest"
	"github.com/30blackbirds/resotone/internal/persistence"
	"github.com/30blackbirds/resotone/internal/testfake"
	"github.com/30blackbirds/resotone/internal/testpg"
)

// TestProjectRoutesAndActivity on Postgres: the same requests leave the same
// entries, and what may be in none is nowhere in the table.
func TestProjectRoutesAndActivityOnPostgres(t *testing.T) {
	admin, pool, project := projectsOnPostgres(t)
	for _, as := range []string{activitytest.AnAdmin, activitytest.AKey} {
		t.Run(as, func(t *testing.T) {
			project, who := project(as)
			f, failCalls := projectAPI(t, pool, nil, who)
			f.Rows = func() []activity.Row { return activitytest.AllRows(t, admin) }
			activitytest.ProjectRoutes(f, activitytest.Site{ID: project, Name: testfake.Band(0).Name, ByKey: as == activitytest.AKey, FailCalls: failCalls})
			f.HoldsNone(testfake.Person(0).Name)
		})
	}
}

// What the API answers from Postgres is what it answers from memory.
func TestReadingActivityOnPostgres(t *testing.T) {
	_, pool, project := projectsOnPostgres(t)
	mine, who := project("read")
	other, others := project("other")
	readActivity(t, func(who senders) (*activitytest.Feed, func()) { return projectAPI(t, pool, nil, who) }, mine, who, other, others)
}

// projectsOnPostgres is an empty database with an organisation, and what makes
// a project in it with its people.
func projectsOnPostgres(t *testing.T) (admin, app *pgxpool.Pool, project func(slug string) (uuid.UUID, senders)) {
	t.Helper()
	ctx := context.Background()
	admin, dsn := testpg.PoolDSN(t)
	if _, err := persistence.Migrate(ctx, admin); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := admin.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	org, orgID := testfake.Organisation(0), uuid.New()
	exec(`insert into resonans_app.organisations (id, name, slug) values ($1, $2, $3)`, orgID, org.Name, org.Slug)
	return admin, testpg.AppPool(t, admin, dsn, "activity_it_app"), func(slug string) (uuid.UUID, senders) {
		id := uuid.New()
		exec(`insert into resonans_app.projects (id, org_id, name, slug) values ($1, $2, $3, $4)`, id, orgID, testfake.Band(0).Name, slug)
		who := sendersOf(id)
		for sender, a := range who {
			for _, person := range []uuid.UUID{a.UserID, a.KeyOwner} {
				if person != uuid.Nil {
					exec(`insert into resonans_app.people (id, issuer, sub, display_name) values ($1, 'activity', $2, $3)`, person, slug+sender, testfake.Person(0).Name)
				}
			}
		}
		return id, who
	}
}
