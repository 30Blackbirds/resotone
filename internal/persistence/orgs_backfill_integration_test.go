//go:build integration

package persistence

// The upgrade into organisations (0016 + 0017) on an installation that already
// has tenants, users and invitations: I-11 and UC-P1-01.

import (
	"context"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/30blackbirds/resotone/internal/testpg"
	"github.com/30blackbirds/resotone/migrations"
)

// before returns the embedded migrations older than name.
func before(t *testing.T, name string) fs.FS {
	t.Helper()
	out := fstest.MapFS{}
	entries, err := fs.ReadDir(migrations.FS, ".")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".sql") || e.Name() >= name {
			continue
		}
		b, err := fs.ReadFile(migrations.FS, e.Name())
		if err != nil {
			t.Fatal(err)
		}
		out[e.Name()] = &fstest.MapFile{Data: b}
	}
	return out
}

// upgrade migrates a fresh database up to 0015, runs seed as the migrator, then
// runs the rest.
func upgrade(t *testing.T, seed string, check func(pool *pgxpool.Pool)) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()
	pool := testpg.Pool(t)
	if _, err := migrateFS(ctx, pool, before(t, "0016")); err != nil {
		t.Fatalf("migrate to 0015: %v", err)
	}
	if seed != "" {
		if _, err := pool.Exec(ctx, seed); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	if check != nil {
		check(pool)
	}
	if _, err := Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	// Idempotent: a second run applies nothing.
	if applied, err := Migrate(ctx, pool); err != nil || len(applied) != 0 {
		t.Fatalf("second migrate = %v, %v", applied, err)
	}
	return pool
}

func rows(t *testing.T, pool *pgxpool.Pool, q string) []string {
	t.Helper()
	r, err := pool.Query(context.Background(), q)
	if err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	defer r.Close()
	var out []string
	for r.Next() {
		var s string
		if err := r.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	if err := r.Err(); err != nil {
		t.Fatal(err)
	}
	slices.Sort(out)
	return out
}

func one(t *testing.T, pool *pgxpool.Pool, q string) string {
	t.Helper()
	var s string
	if err := pool.QueryRow(context.Background(), q).Scan(&s); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	return s
}

const (
	tenantA = "11111111-1111-1111-1111-111111111111"
	tenantB = "22222222-2222-2222-2222-222222222222"
	tenantC = "33333333-3333-3333-3333-333333333333"
)

// Several tenants: every role is kept exactly, nobody gains one, people merge,
// invitations fold, and no owner is guessed.
func TestUpgradeSeveralTenantsKeepsEveryRoleAndNamesNoOwner(t *testing.T) {
	seed := `
insert into resonans_app.tenant_settings (tenant_id, preview_url) values
 ('` + tenantA + `','https://site-one.example.com/preview'), ('` + tenantB + `','');
insert into resonans_app.users (id, tenant_id, issuer, sub, display_name, email, status, created_at, last_login_at) values
 ('a0000000-0000-0000-0000-000000000001','` + tenantA + `','iss','alice','` + firstLoginPerson.Name + `','` + firstLoginPerson.Email + `','active','2025-01-01','2025-02-01'),
 ('a0000000-0000-0000-0000-000000000002','` + tenantB + `','iss','alice','` + lastLoginPerson.Name + `','` + lastLoginPerson.Email + `','disabled','2025-03-01','2025-04-01'),
 ('b0000000-0000-0000-0000-000000000001','` + tenantA + `','iss','bob','` + otherPerson.Name + `','` + otherPerson.Email + `','active','2025-01-01',null);
insert into resonans_app.users (id, tenant_id, issuer, sub, display_name, email, status, created_at, deleted_at) values
 ('c0000000-0000-0000-0000-000000000001','` + tenantB + `','iss','carol','','','disabled','2025-01-01','2025-05-01');
insert into resonans_app.user_roles (tenant_id, user_id, role) values
 ('` + tenantA + `','a0000000-0000-0000-0000-000000000001','admin'),
 ('` + tenantB + `','a0000000-0000-0000-0000-000000000002','editor'),
 ('` + tenantA + `','b0000000-0000-0000-0000-000000000001','viewer');
insert into resonans_app.invitations (tenant_id, email, role, created_by, expires_at) values
 ('` + tenantA + `','` + invitedTwicePerson.Email + `','editor','a0000000-0000-0000-0000-000000000001', now()+interval '3 days'),
 ('` + tenantB + `','` + invitedTwicePerson.Email + `','viewer','a0000000-0000-0000-0000-000000000002', now()+interval '9 days'),
 ('` + tenantB + `','` + expiredPerson.Email + `','viewer','a0000000-0000-0000-0000-000000000002', now()-interval '1 day');
insert into resonans_app.documents (tenant_id, type, slug, title) values ('` + tenantC + `','page','home','Home');
insert into resonans_app.webhook_events (id, tenant_id, event_type, content_type, slug, editor) values
 (gen_random_uuid(),'` + tenantA + `','published','page','kept','a0000000-0000-0000-0000-000000000001'),
 (gen_random_uuid(),'` + tenantB + `','published','page','merged','a0000000-0000-0000-0000-000000000002'),
 (gen_random_uuid(),'` + tenantB + `','published','page','key','a client without a person');`
	var roles []string
	pool := upgrade(t, seed, func(pool *pgxpool.Pool) {
		roles = rows(t, pool, `select u.issuer||'|'||u.sub||'|'||r.tenant_id||'|'||r.role||'|'||u.status
			from resonans_app.user_roles r join resonans_app.users u on u.id = r.user_id`)
	})

	// I-11: the multiset (person, project, role, status) is unchanged.
	after := rows(t, pool, `select p.issuer||'|'||p.sub||'|'||m.project_id||'|'||m.role||'|'||m.status
		from resonans_app.project_members m join resonans_app.people p on p.id = m.person_id`)
	if !slices.Equal(roles, after) {
		t.Errorf("roles before %v\nafter %v", roles, after)
	}
	// One organisation, three projects, no owner.
	if got := one(t, pool, `select count(*)::text from resonans_app.organisations`); got != "1" {
		t.Errorf("%s organisations", got)
	}
	if got := rows(t, pool, `select name from resonans_app.projects`); !slices.Equal(got, []string{"Project 22222222", "Project 33333333", "site-one.example.com"}) {
		t.Errorf("project names %v", got)
	}
	if got := rows(t, pool, `select role from resonans_app.org_members`); !slices.Equal(got, []string{"member", "member"}) {
		t.Errorf("organisation roles %v (no owner may be guessed with several tenants)", got)
	}
	// Alice is one person, with the newest login's name and address.
	if got := one(t, pool, `select display_name||'|'||email||'|'||id from resonans_app.people where sub = 'alice'`); got != lastLoginPerson.Name+"|"+lastLoginPerson.Email+"|a0000000-0000-0000-0000-000000000001" {
		t.Errorf("alice = %s", got)
	}
	if got := one(t, pool, `select status||'|'||issuer from resonans_app.people where id = 'c0000000-0000-0000-0000-000000000001'`); got != "erased|erased" {
		t.Errorf("carol = %s", got)
	}
	if got := one(t, pool, `select count(*)::text from resonans_app.person_legacy_users`); got != "4" {
		t.Errorf("%s legacy rows, want 4", got)
	}
	// US-R054: an event names the person its editor became, so the name can still
	// be looked up; an editor who is no person is left as it was.
	if got := rows(t, pool, `select slug||'|'||editor from resonans_app.webhook_events`); !slices.Equal(got, []string{
		"kept|a0000000-0000-0000-0000-000000000001", "key|a client without a person", "merged|a0000000-0000-0000-0000-000000000001",
	}) {
		t.Errorf("editors of webhook events %v", got)
	}
	// The open invitations to one address fold into one, with a grant per tenant.
	if got := rows(t, pool, `select i.email||'|'||(i.closed_at is null)::text||'|'||count(g.project_id)
		from resonans_app.org_invitations i left join resonans_app.org_invitation_grants g on g.invitation_id = i.id group by i.id`); !slices.Equal(got, slices.Sorted(slices.Values([]string{invitedTwicePerson.Email + "|true|2", expiredPerson.Email + "|false|1"}))) {
		t.Errorf("invitations %v", got)
	}
	// Every new table is still forced.
	if got := one(t, pool, `select count(*)::text from pg_class c join pg_namespace n on n.oid = c.relnamespace
		where n.nspname = 'resonans_app' and c.relkind = 'r' and c.relname in
		('organisations','organisation_slugs','projects','project_slugs','people','org_members','project_members','org_invitations','org_invitation_grants','person_legacy_users')
		and c.relrowsecurity and c.relforcerowsecurity`); got != "10" {
		t.Errorf("%s of 10 new tables have forced RLS", got)
	}
}

// One tenant: its active admins become the organisation's owners.
func TestUpgradeOneTenantMakesItsAdminsOwners(t *testing.T) {
	seed := `
insert into resonans_app.users (id, tenant_id, issuer, sub, status) values
 ('a0000000-0000-0000-0000-000000000001','` + tenantA + `','iss','ada','active'),
 ('a0000000-0000-0000-0000-000000000002','` + tenantA + `','iss','dis','disabled'),
 ('a0000000-0000-0000-0000-000000000003','` + tenantA + `','iss','ed','active');
insert into resonans_app.user_roles (tenant_id, user_id, role) values
 ('` + tenantA + `','a0000000-0000-0000-0000-000000000001','admin'),
 ('` + tenantA + `','a0000000-0000-0000-0000-000000000002','admin'),
 ('` + tenantA + `','a0000000-0000-0000-0000-000000000003','editor');`
	pool := upgrade(t, seed, nil)
	if got := rows(t, pool, `select p.sub||'|'||m.role from resonans_app.org_members m join resonans_app.people p on p.id = m.person_id`); !slices.Equal(got, []string{"ada|owner", "dis|member", "ed|member"}) {
		t.Errorf("organisation roles %v", got)
	}
	if got := one(t, pool, `select slug from resonans_app.projects where id = '`+tenantA+`'`); got != "project-11111111" {
		t.Errorf("slug = %s", got)
	}
}

// No tenants: nothing is created.
func TestUpgradeEmptyInstallationCreatesNothing(t *testing.T) {
	pool := upgrade(t, "", nil)
	if got := one(t, pool, `select ((select count(*) from resonans_app.organisations) + (select count(*) from resonans_app.projects))::text`); got != "0" {
		t.Errorf("%s rows on an empty installation", got)
	}
}

// busyInstallation is an installation from before organisations with something
// of everything a release of that time stored: two sites with one address,
// people in several of them, somebody without a role, an API key, a webhook and
// invitations that ended in every way.
const (
	aliceA = "a0000000-0000-0000-0000-000000000001"
	aliceB = "a0000000-0000-0000-0000-000000000002"
	bobA   = "b0000000-0000-0000-0000-000000000001"
	daveB  = "d0000000-0000-0000-0000-000000000001"
)

func busyInstallation() string {
	return `
insert into resonans_app.tenant_settings (tenant_id, preview_url) values
 ('` + tenantA + `','https://www.example.com/preview'), ('` + tenantB + `','https://WWW.example.com/other');
insert into resonans_app.webhook_targets (id, tenant_id, name, url, events) values
 (gen_random_uuid(),'` + tenantC + `','build','https://example.com/hook','{published}');
insert into resonans_app.users (id, tenant_id, issuer, sub, display_name, email, status, created_at, last_login_at) values
 ('` + aliceA + `','` + tenantA + `','iss','alice','` + firstLoginPerson.Name + `','` + firstLoginPerson.Email + `','active','2025-01-01','2025-02-01'),
 ('` + aliceB + `','` + tenantB + `','iss','alice','` + lastLoginPerson.Name + `','` + lastLoginPerson.Email + `','active','2025-03-01','2025-04-01'),
 ('` + bobA + `','` + tenantA + `','other-iss','bob','` + otherPerson.Name + `','` + lastLoginPerson.Email + `','active','2025-01-01',null),
 ('` + daveB + `','` + tenantB + `','iss','dave','` + otherPerson.Name + `','` + otherPerson.Email + `','active','2025-01-01',null);
insert into resonans_app.user_roles (tenant_id, user_id, role) values
 ('` + tenantA + `','` + aliceA + `','admin'), ('` + tenantB + `','` + aliceB + `','editor'), ('` + tenantA + `','` + bobA + `','viewer');
insert into resonans_app.documents (id, tenant_id, type, slug, title, body, status, published_at) values
 ('e0000000-0000-0000-0000-000000000001','` + tenantA + `','page','home','Home','{"text":"one"}','published','2025-02-02'),
 ('e0000000-0000-0000-0000-000000000002','` + tenantB + `','page','home','Home','{"text":"two"}','draft',null);
insert into resonans_app.document_versions (tenant_id, document_id, version, title, body, status) values
 ('` + tenantA + `','e0000000-0000-0000-0000-000000000001',1,'Home','{"text":"one"}','published');
insert into resonans_app.api_keys (id, tenant_id, name, role, secret_hash, created_by) values
 ('f0000000-0000-0000-0000-000000000001','` + tenantB + `','build','viewer',decode(repeat('ab',32),'hex'),'` + aliceB + `'),
 ('f0000000-0000-0000-0000-000000000002','` + tenantA + `','import','editor',decode(repeat('cd',32),'hex'),null);
insert into resonans_app.webhook_events (id, tenant_id, event_type, content_type, slug, editor) values
 (gen_random_uuid(),'` + tenantB + `','published','page','home','` + aliceB + `');
insert into resonans_app.invitations (tenant_id, email, role, created_by, created_at, expires_at, accepted_at, accepted_by, revoked_at) values
 ('` + tenantB + `','accepted@example.com','editor','` + aliceB + `','2025-01-02','2025-01-09','2025-01-03','` + aliceB + `',null),
 ('` + tenantB + `','revoked@example.com','viewer','` + aliceB + `','2025-01-02','2025-01-09',null,null,'2025-01-04'),
 ('` + tenantA + `','open@example.com','publisher','` + aliceA + `','2025-01-02','2999-01-01',null,null,null),
 ('` + tenantB + `','open@example.com','viewer','` + aliceB + `','2025-01-05','2999-02-01',null,null,null);`
}

// untouched is what the upgrade may not change: content, and API keys but for
// who created them.
const untouched = `select 'document '||d::text from resonans_app.documents d
	union all select 'version '||v::text from resonans_app.document_versions v
	union all select 'key '||(to_jsonb(k) - 'created_by')::text from resonans_app.api_keys k
	union all select 'target '||w::text from resonans_app.webhook_targets w`

// upgraded is everything the data step writes.
const upgraded = `select 'org '||o::text from resonans_app.organisations o
	union all select 'org address '||s::text from resonans_app.organisation_slugs s
	union all select 'project '||p::text from resonans_app.projects p
	union all select 'address '||s::text from resonans_app.project_slugs s
	union all select 'person '||p::text from resonans_app.people p
	union all select 'user '||l::text from resonans_app.person_legacy_users l
	union all select 'member '||m::text from resonans_app.org_members m
	union all select 'role '||m::text from resonans_app.project_members m
	union all select 'invitation '||i::text from resonans_app.org_invitations i
	union all select 'grant '||g::text from resonans_app.org_invitation_grants g
	union all select 'key '||k::text from resonans_app.api_keys k
	union all select 'event '||e::text from resonans_app.webhook_events e`

func same(t *testing.T, what string, got, want []string) {
	t.Helper()
	if len(want) == 0 || !slices.Equal(got, want) {
		t.Errorf("%s = %q\nwant %q", what, got, want)
	}
}

// US-R060 AC-6 and AC-7, US-R061 AC-2 and AC-6, US-R062 AC-3, US-R063 AC-1 and
// AC-2, US-R065 AC-1 and AC-2, on one installation.
func TestUpgradeABusyInstallation(t *testing.T) {
	ctx := context.Background()
	pool := testpg.Pool(t)
	if _, err := migrateFS(ctx, pool, before(t, "0016")); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, busyInstallation()); err != nil {
		t.Fatal(err)
	}
	kept := rows(t, pool, untouched)
	if _, err := migrateFS(ctx, pool, before(t, "0018")); err != nil {
		t.Fatal(err)
	}

	t.Run("content and keys are what they were", func(t *testing.T) {
		same(t, "rows", rows(t, pool, untouched), kept)
	})
	t.Run("two projects with one address", func(t *testing.T) {
		same(t, "projects", rows(t, pool, `select left(id::text, 1)||'|'||name||'|'||slug from resonans_app.projects`), []string{
			"1|www.example.com|www-example-com", "2|www.example.com|www-example-com-2", "3|Project 33333333|project-33333333",
		})
	})
	t.Run("two people with one email stay two", func(t *testing.T) {
		same(t, "people", rows(t, pool, `select sub from resonans_app.people where email = '`+lastLoginPerson.Email+`'`), []string{"alice", "bob"})
	})
	t.Run("the last sign-in of a merged person", func(t *testing.T) {
		if got := one(t, pool, `select last_login_at::date::text||'|'||created_at::date::text from resonans_app.people where sub = 'alice'`); got != "2025-04-01|2025-01-01" {
			t.Errorf("last sign-in and creation = %s", got)
		}
	})
	t.Run("references to a merged person", func(t *testing.T) {
		for what, q := range map[string]string{
			"key":     `select created_by::text from resonans_app.api_keys where name = 'build'`,
			"event":   `select editor from resonans_app.webhook_events`,
			"inviter": `select distinct created_by::text from resonans_app.org_invitations`,
			"invited": `select accepted_by::text from resonans_app.org_invitations where accepted_by is not null`,
		} {
			same(t, what, rows(t, pool, q), []string{aliceA})
		}
		if got := one(t, pool, `select count(*)::text from resonans_app.api_keys where created_by is null`); got != "1" {
			t.Error("a key without a creator was given one")
		}
	})
	t.Run("somebody active without a role gets none", func(t *testing.T) {
		if got := one(t, pool, `select status from resonans_app.people where id = '`+daveB+`'`); got != "active" {
			t.Errorf("status = %s", got)
		}
		if got := one(t, pool, `select ((select count(*) from resonans_app.org_members where person_id = '`+daveB+`')
			+ (select count(*) from resonans_app.project_members where person_id = '`+daveB+`'))::text`); got != "0" {
			t.Errorf("%s memberships", got)
		}
	})
	t.Run("invitations keep their dates and their end", func(t *testing.T) {
		same(t, "invitations", rows(t, pool, `select i.email||'|'||i.org_role||'|'||i.created_at::date||'|'||i.expires_at::date||'|'||
				coalesce(i.accepted_at::date::text, '-')||'|'||coalesce(i.revoked_at::date::text, '-')||'|'||
				(select string_agg(left(g.project_id::text, 1)||g.role, ',' order by g.project_id) from resonans_app.org_invitation_grants g where g.invitation_id = i.id)
			from resonans_app.org_invitations i`), []string{
			"accepted@example.com|member|2025-01-02|2025-01-09|2025-01-03|-|2editor",
			"open@example.com|member|2025-01-02|2999-02-01|-|-|1publisher,2viewer",
			"revoked@example.com|member|2025-01-02|2025-01-09|-|2025-01-04|2viewer",
		})
	})
	t.Run("the data step a second time changes nothing", func(t *testing.T) {
		first := rows(t, pool, upgraded)
		step, err := fs.ReadFile(migrations.FS, "0017-organisations-projects-backfill.sql")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, string(step)); err != nil {
			t.Fatal(err)
		}
		same(t, "rows", rows(t, pool, upgraded), first)
	})
	t.Run("the rest of the files", func(t *testing.T) {
		if _, err := Migrate(ctx, pool); err != nil {
			t.Fatal(err)
		}
	})
}

// US-R060 AC-7: a file that fails half-way leaves nothing of itself, names
// itself, and keeps the files before it; started again, the upgrade finishes
// as if nothing had happened.
func TestAnUpgradeThatFailsIsRunAgain(t *testing.T) {
	const file = "0017-organisations-projects-backfill.sql"
	ctx := context.Background()
	pool := testpg.Pool(t)
	if _, err := migrateFS(ctx, pool, before(t, "0016")); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, busyInstallation()); err != nil {
		t.Fatal(err)
	}
	broken := before(t, "0018").(fstest.MapFS)
	broken[file] = &fstest.MapFile{Data: append(slices.Clone(broken[file].Data), "\nselect 1/0;"...)}
	applied := func() []string { return rows(t, pool, `select name from resonans_app.schema_migrations`) }

	if _, err := migrateFS(ctx, pool, broken); err == nil || !strings.Contains(err.Error(), file) {
		t.Fatalf("error = %v, want one that names %s", err, file)
	}
	if got := applied(); slices.Contains(got, file) || !strings.HasPrefix(got[len(got)-1], "0016") {
		t.Errorf("recorded = %v, want everything up to 0016", got)
	}
	if got := one(t, pool, `select ((select count(*) from resonans_app.organisations) + (select count(*) from resonans_app.people))::text`); got != "0" {
		t.Errorf("%s rows left by the file that failed", got)
	}
	if got := one(t, pool, `select created_by::text from resonans_app.api_keys where name = 'build'`); got != aliceB {
		t.Errorf("the key's creator = %s, changed by the file that failed", got)
	}
	if _, err := Migrate(ctx, pool); err != nil {
		t.Fatalf("the second start: %v", err)
	}
	if got := one(t, pool, `select count(*)::text from resonans_app.projects`); got != "3" {
		t.Errorf("%s projects after the second start, want 3", got)
	}
}
