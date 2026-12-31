//go:build integration

package accounts_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

// erasedLegacySub is the erased person's identity at a sign-in provider, as the
// per-project user rows of earlier releases held it.
const erasedLegacySub = "legacy-subject-of-the-erased-person"

// TestEraseLeavesNoPersonalDataInAnyTable erases a person who has an account,
// sign-in links, a session, mails in the outbox, an accepted and an open
// invitation, and rows in the per-project tables of earlier releases. Then
// every text column of every table is searched for the person's address, name
// and legacy identity. Before the erase the same search must find each of
// them, so a search that looks in the wrong place cannot pass.
func TestEraseLeavesNoPersonalDataInAnyTable(t *testing.T) {
	e := newEnv(t, true)
	owner := e.account(ownerPerson)
	var org struct{ ID string }
	b, _ := json.Marshal(e.must(http.StatusCreated, owner, "POST", "/api/v1/organisations", map[string]string{"name": acme.Name}).body)
	_ = json.Unmarshal(b, &org)
	project := e.must(http.StatusCreated, owner, "POST", "/api/v1/organisations/"+org.ID+"/projects", map[string]string{"name": "Site"}).body["id"].(string)

	// The person joins through an invitation, then asks for a sign-in link
	// and a password reset, so the outbox and the links hold their address.
	e.must(http.StatusCreated, owner, "POST", "/api/v1/organisations/"+org.ID+"/invitations",
		map[string]any{"email": erasedPerson.Email, "grants": []map[string]string{{"projectId": project, "role": "editor"}}})
	_, link := e.lastMail(erasedPerson.Email)
	created := e.must(http.StatusCreated, "", "POST", "/api/v1/auth/accounts",
		map[string]string{"name": erasedPerson.Name, "password": password, "invitation": link})
	session := created.body["signedIn"].(map[string]any)["token"].(string)
	personID := e.must(http.StatusOK, session, "GET", "/api/v1/me", nil).body["person"].(map[string]any)["id"].(string)
	e.must(http.StatusAccepted, "", "POST", "/api/v1/auth/email-link", map[string]string{"email": erasedPerson.Email})
	e.must(http.StatusAccepted, "", "POST", "/api/v1/auth/password/forgot", map[string]string{"email": erasedPerson.Email})

	// An app with recovery codes, another one being set up, and a sign-in that
	// waits for a code.
	app := e.setUpApp(session)
	e.must(http.StatusOK, session, "POST", "/api/v1/me/account/app", map[string]string{"currentPassword": password, "code": app.recovery[0]})
	e.pending(erasedPerson)

	// A second, open invitation to the same address in another organisation.
	var other struct{ ID string }
	b, _ = json.Marshal(e.must(http.StatusCreated, owner, "POST", "/api/v1/organisations", map[string]string{"name": acme.Name + " Two"}).body)
	_ = json.Unmarshal(b, &other)
	e.must(http.StatusCreated, owner, "POST", "/api/v1/organisations/"+other.ID+"/invitations", map[string]any{"email": erasedPerson.Email})

	// The per-project tables of earlier releases: a user row that became this
	// person, its role, and an invitation to the address.
	legacyUser := "6f1d2a3e-0000-4000-8000-000000000001"
	arrange := []struct {
		q    string
		args []any
	}{
		{
			`insert into resonans_app.users (id, tenant_id, issuer, sub, display_name, email)
			values ($1, $2, 'https://idp.example.test', $3, $4, $5)`,
			[]any{legacyUser, project, erasedLegacySub, erasedPerson.Name, erasedPerson.Email},
		},
		{`insert into resonans_app.user_roles (tenant_id, user_id, role) values ($1, $2, 'editor')`, []any{project, legacyUser}},
		{
			`insert into resonans_app.person_legacy_users (legacy_user_id, tenant_id, person_id) values ($1, $2, $3)`,
			[]any{legacyUser, project, personID},
		},
		{
			`insert into resonans_app.invitations (tenant_id, email, role, expires_at) values ($1, lower($2), 'viewer', now() + interval '1 day')`,
			[]any{project, erasedPerson.Email},
		},
		{`insert into resonans_app.getting_started_dismissed (tenant_id, person_id) values ($1, $2)`, []any{project, personID}},
	}
	for _, a := range arrange {
		if _, err := e.admin.Exec(e.ctx, a.q, a.args...); err != nil {
			t.Fatalf("arrange legacy rows: %v", err)
		}
	}

	needles := []string{erasedPerson.Email, erasedPerson.Name, erasedLegacySub}
	before := e.find(needles)
	for _, n := range needles {
		if len(before[n]) == 0 {
			t.Fatalf("the search finds no %q before the erase: it is looking in the wrong place", n)
		}
	}
	for _, table := range []string{"people", "accounts", "auth_links", "mail_outbox", "org_invitations", "users", "invitations"} {
		if !hit(before, table) {
			t.Fatalf("arrangement: no personal data in %s before the erase (%v)", table, before)
		}
	}

	own := []string{"accounts", "auth_links", "auth_sessions", "auth_challenges", "account_apps", "account_app_setups", "account_recovery_codes", "getting_started_dismissed"}
	for _, table := range own {
		if n := e.count(`select count(*) from resonans_app.`+table+` where person_id = $1`, personID); n == 0 {
			t.Fatalf("arrangement: no row in %s before the erase", table)
		}
	}
	rm := e.must(http.StatusOK, owner, "DELETE", "/api/v1/organisations/"+org.ID+"/members/"+personID+"?erase=true", nil)
	if rm.body["personalDataErased"] != true {
		t.Fatalf("removal = %s", rm.raw)
	}
	if after := e.find(needles); len(after) > 0 {
		t.Errorf("personal data left after the erase: %v", after)
	}

	for _, table := range own {
		if n := e.count(`select count(*) from resonans_app.`+table+` where person_id = $1`, personID); n != 0 {
			t.Errorf("%s rows of the erased person = %d", table, n)
		}
	}
	if n := e.count(`select count(*) from resonans_app.user_roles where user_id = $1`, legacyUser); n != 0 {
		t.Errorf("legacy roles of the erased person = %d", n)
	}
	if n := e.count(`select count(*) from resonans_app.org_invitations where revoked_at is null and accepted_at is null
		and declined_at is null and closed_at is null and org_id = $1`, other.ID); n != 0 {
		t.Errorf("open invitations to the erased address = %d", n)
	}
	// The person row stays for authorship, under an identity nobody can sign in as.
	if n := e.count(`select count(*) from resonans_app.people where id = $1 and status = 'erased'`, personID); n != 1 {
		t.Errorf("erased people rows = %d", n)
	}
	e.must(http.StatusUnauthorized, session, "GET", "/api/v1/me", nil)
	e.must(http.StatusUnauthorized, "", "POST", "/api/v1/auth/sign-in", map[string]string{"email": erasedPerson.Email, "password": password})
	// The owner is untouched.
	if r := e.must(http.StatusOK, owner, "GET", "/api/v1/me", nil); !strings.Contains(r.raw, ownerPerson.Email) {
		t.Errorf("owner after the erase = %s", r.raw)
	}
}

// hit reports whether any needle was found in table.
func hit(found map[string][]string, table string) bool {
	for _, places := range found {
		for _, p := range places {
			if strings.HasPrefix(p, table+".") {
				return true
			}
		}
	}
	return false
}

// count runs a count as the migrator, past row level security.
func (e *env) count(q string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.admin.QueryRow(e.ctx, q, args...).Scan(&n); err != nil {
		e.t.Fatalf("count: %v", err)
	}
	return n
}

// find searches every column of every Resotone table that can hold text
// (text, varchar, json, jsonb, arrays of them) for each needle, case
// ignored, as the migrator, past row level security. It answers the
// table.column places of each needle it found.
func (e *env) find(needles []string) map[string][]string {
	e.t.Helper()
	rows, err := e.admin.Query(e.ctx, `
		select c.table_name, c.column_name
		from information_schema.columns c
		join information_schema.tables t on t.table_schema = c.table_schema and t.table_name = c.table_name
		where c.table_schema = 'resonans_app' and t.table_type = 'BASE TABLE'
		  and (c.data_type in ('text', 'character varying', 'json', 'jsonb')
		       or (c.data_type = 'ARRAY' and c.udt_name in ('_text', '_varchar')))
		order by 1, 2`)
	if err != nil {
		e.t.Fatalf("columns: %v", err)
	}
	type col struct{ table, column string }
	cols, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (col, error) {
		var c col
		return c, r.Scan(&c.table, &c.column)
	})
	if err != nil {
		e.t.Fatalf("columns: %v", err)
	}
	if len(cols) < 50 {
		e.t.Fatalf("found %d text columns: the search is looking at the wrong schema", len(cols))
	}
	out := map[string][]string{}
	for _, c := range cols {
		for _, n := range needles {
			var found bool
			q := fmt.Sprintf(`select exists (select 1 from resonans_app.%s where position(lower($1) in lower(%s::text)) > 0)`,
				pgx.Identifier{c.table}.Sanitize(), pgx.Identifier{c.column}.Sanitize())
			if err := e.admin.QueryRow(e.ctx, q, n).Scan(&found); err != nil {
				e.t.Fatalf("search %s.%s: %v", c.table, c.column, err)
			}
			if found {
				out[n] = append(out[n], c.table+"."+c.column)
			}
		}
	}
	return out
}
