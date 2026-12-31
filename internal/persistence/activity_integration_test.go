//go:build integration

package persistence

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/30blackbirds/resotone/internal/testfake"
	"github.com/30blackbirds/resotone/internal/testpg"
)

// database is what the upgrade test needs of a pool and of a connection.
type database interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// 0062 on an installation with pages, as a superuser and as the documented
// migrator, which row level security holds: Activity starts with the publishes
// of the last 90 days, and every table is guarded as before.
func TestUpgradeCopiesTheLastPublishesToActivity(t *testing.T) {
	t.Run("as a superuser", func(t *testing.T) {
		pool := testpg.Pool(t)
		upgradeToActivity(t, pool, pool)
	})
	t.Run("as the least privileged migrator", func(t *testing.T) {
		admin, migrator, _ := leastPrivilege(t)
		upgradeToActivity(t, admin, migrator)
	})
}

func upgradeToActivity(t *testing.T, admin database, migrator *pgxpool.Pool) {
	ctx := context.Background()
	if _, err := migrateFS(ctx, migrator, before(t, "0062")); err != nil {
		t.Fatalf("migrate to 0061: %v", err)
	}
	forced := func() []string {
		t.Helper()
		rows, err := admin.Query(ctx, `select c.relname from pg_class c join pg_namespace n on n.oid = c.relnamespace
			where n.nspname = 'resonans_app' and c.relkind = 'r' and c.relrowsecurity and c.relforcerowsecurity order by 1`)
		if err != nil {
			t.Fatal(err)
		}
		out, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	guarded := forced()

	project, person, legacy, key := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	page, menu, menuComponent := uuid.New(), uuid.New(), uuid.New()
	title := testfake.Album(0).Title
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := admin.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec(`insert into resonans_app.people (id, issuer, sub) values ($1, 'https://idp.example.test', 'a')`, person)
	exec(`insert into resonans_app.person_legacy_users (legacy_user_id, tenant_id, person_id) values ($1, $2, $3)`, legacy, project, person)
	exec(`insert into resonans_app.api_keys (id, tenant_id, name, role, secret_hash, key_hint, created_by) values ($1, $2, 'site', 'publisher', decode(repeat('ab', 32), 'hex'), 'abcd', $3)`, key, project, person)
	exec(`insert into resonans_app.components (id, tenant_id, name, kind) values (gen_random_uuid(), $1, 'page', 'content_type'), ($2, $1, 'main_menu', 'global')`, project, menuComponent)
	exec(`insert into resonans_app.documents (id, tenant_id, type, slug, title) values ($1, $3, 'page', 'home', $4), ($2, $3, 'main_menu', 'main-menu', $4)`, page, menu, project, title)
	for i, v := range []struct {
		doc    uuid.UUID
		title  string
		action string
		editor string
		days   int
	}{
		{page, "created", "created", person.String(), 80},
		{page, "saved", "saved", person.String(), 79},
		{page, "too old", "published", person.String(), 91},
		{page, "by a person", "published", person.String(), 89},
		{page, "by an earlier user", "published", legacy.String(), 60},
		{page, "with a key", "published", "apikey:" + key.String(), 50},
		{page, "with a key that is gone", "published", "apikey:" + uuid.NewString(), 40},
		{page, "by somebody unknown", "published", "some-subject", 30},
		{page, "before editors were kept", "published", "", 20},
		{page, strings.Repeat("ø", 300), "scheduled_publish", person.String(), 10},
		{menu, "the menu", "published", person.String(), 5},
		{page, "taken down", "unpublished", person.String(), 1},
	} {
		exec(`insert into resonans_app.document_versions (tenant_id, document_id, version, title, body, status, action, editor, created_at)
			values ($1, $2, $3, $4, '{}', 'published', $5, $6, now() - make_interval(days => $7))`, project, v.doc, i+1, v.title, v.action, v.editor, v.days)
	}

	applied, err := Migrate(ctx, migrator)
	if err != nil || len(applied) == 0 || applied[0] != "0062_activity.sql" {
		t.Fatalf("migrate = %v, %v; want 0062 and what came after it", applied, err)
	}

	rows, err := admin.Query(ctx, `select concat_ws('|', left(title, 30), action, kind, target_type, actor, person_id,
			target_id, details::text, (now() - at) between interval '4 days' and interval '90 days')
		from resonans_app.activity where tenant_id = $1 and org_id is null order by at`, project)
	if err != nil {
		t.Fatal(err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	line := func(title, what, actor, who string, doc uuid.UUID) string {
		if who != "" {
			who += "|"
		}
		return fmt.Sprintf("%s|%s|%s|%s%s|{}|t", title, what, actor, who, doc)
	}
	const published = "document.published|pages|document"
	want := []string{
		line("by a person", published, "person", person.String(), page),
		line("by an earlier user", published, "person", person.String(), page),
		line("with a key", published, "api_key", person.String(), page),
		line("with a key that is gone", published, "api_key", "", page),
		line("by somebody unknown", published, "person", "", page),
		line("before editors were kept", published, "person", "", page),
		line(strings.Repeat("ø", 30), published, "schedule", person.String(), page),
		line("main_menu", "global.published|settings|global", "person", person.String(), menuComponent),
	}
	if !slices.Equal(got, want) {
		t.Errorf("entries =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	var longest int
	if err := admin.QueryRow(ctx, `select max(char_length(title)) from resonans_app.activity`).Scan(&longest); err != nil || longest != 200 {
		t.Errorf("the longest title = %d, %v; want 200", longest, err)
	}

	after := forced()
	for _, table := range append(guarded, "activity") {
		if !slices.Contains(after, table) {
			t.Errorf("%s is not guarded after the upgrade", table)
		}
	}
	// What the version before this one runs still works.
	exec(`insert into resonans_app.document_versions (tenant_id, document_id, version, title, body, status, action) values ($1, $2, 99, 'later', '{}', 'published', 'published')`, project, page)
	if applied, err := Migrate(ctx, migrator); err != nil || len(applied) != 0 {
		t.Errorf("a second migrate = %v, %v", applied, err)
	}
}
