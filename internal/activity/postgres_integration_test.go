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
	contract(t, func(t *testing.T) rig {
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
			age: func(place uuid.UUID, d time.Duration) {
				if _, err := admin.Exec(context.Background(), `update resonans_app.activity set at = at - make_interval(secs => $2)
					where tenant_id = $1 or org_id = $1`, place, d.Seconds()); err != nil {
					t.Fatal(err)
				}
			},
		}
	})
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
}

// The feed's reads use an index: newest first from a cursor, alone, by kind and
// by person, and for an organisation.
func TestFeedReadsUseAnIndex(t *testing.T) {
	ctx := context.Background()
	admin, _ := pools(t)
	if _, err := admin.Exec(ctx, `insert into resonans_app.activity (tenant_id, org_id, person_id, actor, action, kind, target_type, target_id, at)
		select case when i % 5 > 0 then md5((i % 50)::text)::uuid end, case when i % 5 = 0 then md5((i % 50)::text)::uuid end,
		       md5((i % 7)::text)::uuid, 'person', 'tag.created', (array['pages', 'media', 'components'])[i % 3 + 1], 'tag', gen_random_uuid(),
		       now() - make_interval(secs => i)
		from generate_series(1, 20000) i`); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, `analyze resonans_app.activity`); err != nil {
		t.Fatal(err)
	}
	// Without a sort, a plan is an index in the feed's order or a detour.
	tx, err := admin.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `set local enable_sort = off; set local enable_incremental_sort = off; set local enable_bitmapscan = off`); err != nil {
		t.Fatal(err)
	}
	const cursor = ` and (at, id) < (now() - interval '1 minute', gen_random_uuid()) order by at desc, id desc limit 50`
	for index, where := range map[string]string{
		"activity_project_idx": `tenant_id = md5('1')::uuid`,
		"activity_kind_idx":    `tenant_id = md5('1')::uuid and kind = 'media'`,
		"activity_person_idx":  `tenant_id = md5('1')::uuid and person_id = md5('3')::uuid`,
		"activity_org_idx":     `org_id = md5('0')::uuid`,
	} {
		rows, err := tx.Query(ctx, `explain select * from resonans_app.activity where `+where+cursor)
		if err != nil {
			t.Fatal(err)
		}
		plan, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		if text := strings.Join(plan, "\n"); !strings.Contains(text, index) || strings.Contains(text, "Sort") {
			t.Errorf("%s: plan =\n%s", index, text)
		}
	}
}
