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
