//go:build integration

// The entries against a real Postgres, as the app role WITHOUT bypassrls.
package activity_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/activity/activitytest"
	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/persistence"
	"github.com/30blackbirds/resotone/internal/rls"
	"github.com/30blackbirds/resotone/internal/testfake"
	"github.com/30blackbirds/resotone/internal/testpg"
)

func pools(t *testing.T) (admin, app *pgxpool.Pool) {
	t.Helper()
	admin, dsn := testpg.PoolDSN(t)
	if _, err := persistence.Migrate(context.Background(), admin); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return admin, testpg.AppPool(t, admin, dsn, "activity_it_app")
}

// in runs fn in a transaction with the given scope.
func in(ctx context.Context, app *pgxpool.Pool, fn func(pgx.Tx) error, scope ...string) error {
	return pgx.BeginFunc(ctx, app, func(tx pgx.Tx) error {
		if err := rls.Set(ctx, tx, scope...); err != nil {
			return err
		}
		return fn(tx)
	})
}

func TestPostgresStore(t *testing.T) {
	admin, app := pools(t)
	open := func(t *testing.T) rig {
		return rig{
			store: activity.NewPostgresStore(app),
			record: func(ctx context.Context, place uuid.UUID, entries ...activity.Entry) error {
				return in(ctx, app, func(tx pgx.Tx) error {
					for _, e := range entries {
						if err := activity.Record(ctx, tx, e); err != nil {
							return err
						}
					}
					return nil
				}, "app.tenant_id", place.String(), "app.org_id", place.String())
			},
			rows: func(place uuid.UUID) []activity.Row { return activitytest.Rows(t, admin, place) },
			put: func(rows ...activity.Row) {
				for _, r := range rows {
					if _, err := admin.Exec(context.Background(), `insert into resonans_app.activity
						(id, tenant_id, at, actor, action, kind, target_type, target_id, details) values ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
						r.ID, r.Project, r.At, r.Actor, r.Action, r.Kind, r.TargetType, r.Target, r.Details); err != nil {
						t.Fatal(err)
					}
				}
			},
			age: func(place uuid.UUID, d time.Duration) {
				if _, err := admin.Exec(context.Background(), `update resonans_app.activity set at = at - make_interval(secs => $2)
					where tenant_id = $1 or org_id = $1`, place, d.Seconds()); err != nil {
					t.Fatal(err)
				}
			},
		}
	}
	contract(t, open)
	feedContract(t, open)
}

// Row level security keeps projects apart, organisations apart, and an
// organisation's entries out of its projects; nobody changes an entry; and no
// scope at all is an error.
func TestEntriesAreKeptApart(t *testing.T) {
	ctx := context.Background()
	_, app := pools(t)
	title := testfake.Album(1).Title
	projectA, projectB, orgA, orgB := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	for _, p := range []uuid.UUID{projectA, projectB} {
		if err := in(ctx, app, func(tx pgx.Tx) error {
			return activity.Record(ctx, tx, activity.TagCreated.In(p, uuid.New(), title, activity.None{}))
		}, "app.tenant_id", p.String()); err != nil {
			t.Fatal(err)
		}
	}
	for _, o := range []uuid.UUID{orgA, orgB} {
		if err := in(ctx, app, func(tx pgx.Tx) error {
			return activity.Record(ctx, tx, activity.ProjectCreated.In(o, projectA, title, activity.None{}))
		}, "app.org_id", o.String()); err != nil {
			t.Fatal(err)
		}
	}

	for name, c := range map[string]struct {
		scope    []string
		projects int
		orgs     int
	}{
		"project A":                   {[]string{"app.tenant_id", projectA.String()}, 1, 0},
		"organisation A":              {[]string{"app.org_id", orgA.String()}, 0, 1},
		"another project":             {[]string{"app.tenant_id", uuid.NewString()}, 0, 0},
		"a person":                    {[]string{"app.person_id", uuid.NewString()}, 0, 0},
		"an operator":                 {[]string{"app.operator", "on"}, 0, 0},
		"a project with an org's id":  {[]string{"app.tenant_id", orgA.String()}, 0, 0},
		"an organisation, project id": {[]string{"app.org_id", projectA.String()}, 0, 0},
	} {
		if err := in(ctx, app, func(tx pgx.Tx) error {
			var projects, orgs int
			if err := tx.QueryRow(ctx, `select count(tenant_id), count(org_id) from resonans_app.activity`).Scan(&projects, &orgs); err != nil {
				return err
			}
			if projects != c.projects || orgs != c.orgs {
				t.Errorf("%s sees %d and %d entries, want %d and %d", name, projects, orgs, c.projects, c.orgs)
			}
			for _, change := range []string{`update resonans_app.activity set title = 'x'`, `update resonans_app.activity set at = now()`} {
				tag, err := tx.Exec(ctx, change)
				if err != nil {
					return err
				}
				if tag.RowsAffected() != 0 {
					t.Errorf("%s changed %d entries", name, tag.RowsAffected())
				}
			}
			return nil
		}, c.scope...); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}

	for name, c := range map[string]struct {
		entry activity.Entry
		scope []string
	}{
		"another project's":        {activity.TagCreated.In(projectB, uuid.New(), title, activity.None{}), []string{"app.tenant_id", projectA.String()}},
		"another organisation's":   {activity.ProjectCreated.In(orgB, projectB, title, activity.None{}), []string{"app.org_id", orgA.String()}},
		"an organisation's, there": {activity.ProjectCreated.In(orgA, projectA, title, activity.None{}), []string{"app.tenant_id", projectA.String()}},
		"with the sweep's scope":   {activity.TagCreated.In(projectA, uuid.New(), title, activity.None{}), []string{"app.activity_sweep", "on"}},
	} {
		err := in(ctx, app, func(tx pgx.Tx) error { return activity.Record(ctx, tx, c.entry) }, c.scope...)
		if !denied(err) {
			t.Errorf("writing %s entry = %v, want a refusal", name, err)
		}
	}
	if err := in(ctx, app, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `select 1 from resonans_app.activity`)
		return err
	}); !denied(err) {
		t.Errorf("reading without a scope = %v, want a refusal", err)
	}
}

func denied(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "42501"
}

// Two processes clean up at once: the one that comes second leaves the work to
// the first, and does it when the first is done.
func TestOneProcessCleansUpAtATime(t *testing.T) {
	ctx := context.Background()
	admin, app := pools(t)
	store, project := activity.NewPostgresStore(app), uuid.New()
	if err := in(ctx, app, func(tx pgx.Tx) error {
		return activity.Record(ctx, tx, activity.TagCreated.In(project, uuid.New(), testfake.Tag(1), activity.None{}))
	}, "app.tenant_id", project.String()); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Hour)
	first, err := admin.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = first.Rollback(ctx) }()
	if _, err := first.Exec(ctx, `select pg_advisory_xact_lock(hashtext('resonans_app.activity'))`); err != nil {
		t.Fatal(err)
	}
	if n, err := store.DeleteBefore(ctx, later, 10); n != 0 || err != nil {
		t.Errorf("while another process cleans up = %d, %v; want 0", n, err)
	}
	if err := first.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if n, err := store.DeleteBefore(ctx, later, 10); n != 1 || err != nil {
		t.Errorf("after it = %d, %v; want 1", n, err)
	}
}

// A database that is away is an error, for the clean-up and for the change.
func TestErrorsAreReported(t *testing.T) {
	_, app := pools(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := activity.NewPostgresStore(app).DeleteBefore(ctx, time.Now(), 1); !errors.Is(err, context.Canceled) {
		t.Errorf("DeleteBefore = %v", err)
	}
	if _, err := activity.NewPostgresStore(app).ReadProject(ctx, activity.Query{Place: activity.OfProject(uuid.New(), auth.RoleAdmin)}); !errors.Is(err, context.Canceled) {
		t.Errorf("ReadProject = %v", err)
	}
	if _, err := activity.NewPostgresStore(app).Publishes(ctx, uuid.New(), []time.Time{time.Now(), time.Now()}); !errors.Is(err, context.Canceled) {
		t.Errorf("Publishes = %v", err)
	}
}

// explained is a transaction that answers each query with its plan.
type explained struct {
	pgx.Tx
	plan string
}

var errExplained = errors.New("explained")

func (e *explained) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	rows, err := e.Tx.Query(ctx, "explain (analyze, costs off) "+sql, args...)
	if err != nil {
		return nil, err
	}
	lines, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	e.plan = strings.Join(lines, "\n")
	return nil, errExplained
}

// Every read finds its rows through an index, in a project with half of
// 200 000 entries, as the app role.
func TestReadsUseAnIndex(t *testing.T) {
	ctx := context.Background()
	admin, app := pools(t)
	big, org, busy, rare := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	if _, err := admin.Exec(ctx, `insert into resonans_app.activity (tenant_id, org_id, person_id, actor, action, kind, target_type, target_id, at)
		select case when i % 2 = 0 then $1 when i % 10 > 1 then md5((i % 50)::text)::uuid end, case when i % 10 = 1 then $2::uuid end,
		       case when i % 5000 = 0 then $4::uuid when i % 3 = 0 then $3::uuid else md5((i % 7)::text)::uuid end, 'person',
		       case when i % 10 = 1 then 'project.created' when i % 40 = 0 then 'document.published' when i % 1000 = 2 then 'webhook.failed' else 'document.draft_saved' end,
		       case when i % 10 = 1 then 'projects' when i % 1000 = 2 then 'webhooks' else 'pages' end, 'x', gen_random_uuid(),
		       now() - i * interval '39 seconds'
		from generate_series(1, 200000) i`, big, org, busy, rare); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, `vacuum analyze resonans_app.activity`); err != nil {
		t.Fatal(err)
	}
	project := activity.OfProject(big, auth.RoleAdmin)
	month := &activity.Cursor{At: time.Now().AddDate(0, -1, 0), ID: uuid.New()}
	for name, c := range map[string]struct {
		q     activity.Query
		index string
	}{
		"feed":                     {activity.Query{Place: project}, "activity_project_idx"},
		"a month back":             {activity.Query{Place: project, Before: month}, "activity_project_idx"},
		"a viewer":                 {activity.Query{Place: activity.OfProject(big, auth.RoleViewer), Before: month}, "activity_project_idx"},
		"a kind with few":          {activity.Query{Place: project, Kind: activity.Webhooks, Before: month}, "activity_kind_idx"},
		"a person with few":        {activity.Query{Place: project, Person: rare}, "activity_person_idx"},
		"a person and a kind":      {activity.Query{Place: project, Person: busy, Kind: activity.Webhooks}, "activity_"},
		"an organisation":          {activity.Query{Place: activity.OfOrganisation(org), Before: month}, "activity_org_idx"},
		"an organisation's member": {activity.Query{Place: activity.OfOrganisation(org), Person: rare}, "activity_org_idx"},
	} {
		scope := []string{"app.tenant_id", big.String()}
		if strings.Contains(name, "organisation") {
			scope = []string{"app.org_id", org.String()}
		}
		if err := in(ctx, app, func(tx pgx.Tx) error {
			e := &explained{Tx: tx}
			if _, err := activity.Read(ctx, e, c.q); !errors.Is(err, errExplained) {
				return err
			}
			if !strings.Contains(e.plan, c.index) || strings.Contains(e.plan, "Seq Scan") {
				t.Errorf("%s: want %s, plan =\n%s", name, c.index, e.plan)
			}
			return nil
		}, scope...); err != nil {
			t.Fatal(err)
		}
	}
	if err := in(ctx, app, func(tx pgx.Tx) error {
		var days []time.Time
		for i := -55; i <= 1; i++ {
			days = append(days, activity.Midnight(time.Now(), nil, i))
		}
		e := &explained{Tx: tx}
		if _, err := e.Query(ctx, activity.PublishesSQL, big, days, days[0], days[56]); !errors.Is(err, errExplained) {
			return err
		}
		if !strings.Contains(e.plan, "activity_publish_idx") {
			t.Errorf("publishes: plan =\n%s", e.plan)
		}
		return nil
	}, "app.tenant_id", big.String()); err != nil {
		t.Fatal(err)
	}
}
