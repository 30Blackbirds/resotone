//go:build integration

package activity_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/testfake"
)

// projectsIn makes projects of one organisation.
func projectsIn(t *testing.T, admin *pgxpool.Pool) func() uuid.UUID {
	t.Helper()
	org, orgID := testfake.Organisation(0), uuid.New()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := admin.Exec(context.Background(), sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`insert into resonans_app.organisations (id, name, slug) values ($1, $2, $3)`, orgID, org.Name, org.Slug)
	return func() uuid.UUID {
		id := uuid.New()
		exec(`insert into resonans_app.projects (id, org_id, name, slug) values ($1, $2, $3, $4)`, id, orgID, testfake.Band(0).Name, "p"+id.String()[:8])
		return id
	}
}

func TestPostgresUsage(t *testing.T) {
	admin, app := pools(t)
	usageContract(t, activity.NewPostgresUsage(app), projectsIn(t, admin))
}

// Two server processes write the same day at the same time, and both count. A
// process that starts again adds to what is there.
func TestUsageOfSeveralProcessesAddsUp(t *testing.T) {
	const processes, rounds = 2, 25
	ctx := context.Background()
	admin, app := pools(t)
	project, store := projectsIn(t, admin)(), activity.NewPostgresUsage(app)
	process := func() *activity.UsageCounter {
		return &activity.UsageCounter{Store: store, Zone: inUTC, Log: quiet, Now: func() time.Time { return date(2026, 12, 18) }}
	}
	var wg sync.WaitGroup
	for range processes {
		c := process()
		wg.Go(func() {
			for range rounds {
				c.Count(project, activity.Tally{Requests: 1, Sent: 3})
				if _, err := c.Flush(ctx); err != nil {
					t.Error(err)
				}
			}
		})
	}
	wg.Wait()
	again := process()
	again.Count(project, activity.Tally{Requests: 1, Sent: 3})
	if _, err := again.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	const n = processes*rounds + 1
	wantUsed(t, store, project, map[string]activity.Tally{"2026-12-18": {Requests: n, Sent: 3 * n}})
}

// A project sees and changes its own rows only, no scope is an error, and the
// rows go with the project. What is counted for a project that is gone is
// dropped without an error, so that it is not tried for ever.
func TestUsageIsKeptApart(t *testing.T) {
	ctx := context.Background()
	admin, app := pools(t)
	newProject, store := projectsIn(t, admin), activity.NewPostgresUsage(app)
	a, b, day := newProject(), newProject(), date(2026, 12, 18)
	for _, p := range []uuid.UUID{a, b} {
		if err := store.Add(ctx, p, day, activity.Tally{Requests: 1}); err != nil {
			t.Fatal(err)
		}
	}
	for name, c := range map[string]struct {
		scope []string
		want  int64
	}{
		"its project":     {[]string{"app.tenant_id", a.String()}, 1},
		"another project": {[]string{"app.tenant_id", uuid.NewString()}, 0},
		"an organisation": {[]string{"app.org_id", a.String()}, 0},
		"an operator":     {[]string{"app.operator", "on"}, 0},
	} {
		if err := in(ctx, app, func(tx pgx.Tx) error {
			tag, err := tx.Exec(ctx, `update resonans_app.usage_daily set requests = 1`)
			if err == nil && tag.RowsAffected() != c.want {
				t.Errorf("%s changes %d rows, want %d", name, tag.RowsAffected(), c.want)
			}
			return err
		}, c.scope...); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := in(ctx, app, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `insert into resonans_app.usage_daily (tenant_id, day) values ($1, '2026-12-19')`, b)
		return err
	}, "app.tenant_id", a.String()); err == nil || !strings.Contains(err.Error(), "row-level security") {
		t.Errorf("a row for another project = %v", err)
	}
	var n int
	if err := app.QueryRow(ctx, `select count(*) from resonans_app.usage_daily`).Scan(&n); err == nil {
		t.Errorf("without a scope there are %d rows, want an error", n)
	}

	if _, err := admin.Exec(ctx, `delete from resonans_app.projects where id = $1`, a); err != nil {
		t.Fatal(err)
	}
	if err := store.Add(ctx, a, day, activity.Tally{Requests: 1}); err != nil {
		t.Errorf("a project that is gone: add = %v", err)
	}
	if err := store.Measure(ctx, a, day, 1); err != nil {
		t.Errorf("a project that is gone: measure = %v", err)
	}
	if err := admin.QueryRow(ctx, `select count(*) from resonans_app.usage_daily where tenant_id = $1`, a).Scan(&n); err != nil || n != 0 {
		t.Errorf("a project that is gone has %d rows, %v", n, err)
	}
	wantUsed(t, store, b, map[string]activity.Tally{"2026-12-18": {Requests: 1}})
}

func TestPostgresUsageThatIsAway(t *testing.T) {
	_, app := pools(t)
	store, ctx := activity.NewPostgresUsage(app), context.Background()
	app.Close()
	if _, _, err := store.Days(ctx, uuid.New(), date(2026, 12, 1), date(2026, 12, 2)); err == nil {
		t.Error("days without a database")
	}
	if err := store.Add(ctx, uuid.New(), date(2026, 12, 1), activity.Tally{}); err == nil {
		t.Error("add without a database")
	}
}
