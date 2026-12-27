//go:build integration

package orgs_test

import (
	"errors"
	"io/fs"
	"net/http"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/orgs"
	"github.com/30blackbirds/resotone/internal/testfake"
	"github.com/30blackbirds/resotone/internal/users"
	"github.com/30blackbirds/resotone/migrations"
)

func (e *env) exec(q string, args ...any) {
	e.t.Helper()
	if _, err := e.admin.Exec(e.ctx, q, args...); err != nil {
		e.t.Fatalf("%s: %v", q, err)
	}
}

// upgradedSites are n projects from before organisations, taken through the
// data step of the upgrade. In each, ada is an admin, bo an editor who made
// the returned API key, cy a disabled viewer, and dee has no role.
func (e *env) upgradedSites(n int) (sites []uuid.UUID, keys []string) {
	e.t.Helper()
	for i := range n {
		site := uuid.New()
		var bo uuid.UUID
		for _, u := range []struct{ sub, role, status string }{
			{"ada", "admin", "active"}, {"bo", "editor", "active"}, {"cy", "viewer", "disabled"}, {"dee", "", "active"},
		} {
			id := uuid.New()
			e.exec(`insert into resonans_app.users (id, tenant_id, issuer, sub, display_name, email, status) values ($1, $2, $3, $4, $5, $6, $7)`,
				id, site, issuer, u.sub, handles[u.sub].Name, handles[u.sub].Email, u.status)
			if u.role != "" {
				e.exec(`insert into resonans_app.user_roles (tenant_id, user_id, role) values ($1, $2, $3)`, site, id, u.role)
			}
			if u.sub == "bo" {
				bo = id
			}
		}
		_, key, err := users.NewPostgresStore(e.app).CreateKey(e.ctx, site, users.NewAPIKey{Name: "build", Role: auth.RoleViewer, CreatedBy: bo})
		if err != nil {
			e.t.Fatal(err)
		}
		e.exec(`insert into resonans_app.documents (tenant_id, type, slug, title) values ($1, 'post', 'home', $2)`, site, testfake.Album(i).Title)
		sites, keys = append(sites, site), append(keys, key)
	}
	step, err := fs.ReadFile(migrations.FS, "0017-organisations-projects-backfill.sql")
	if err != nil {
		e.t.Fatal(err)
	}
	e.exec(string(step))
	return sites, keys
}

func (e *env) compare() orgs.AccessComparison {
	e.t.Helper()
	c, err := e.store.OperatorCompareAccess(e.ctx)
	if err != nil {
		e.t.Fatal(err)
	}
	return c
}

// US-R060 AC-6: after the upgrade the same people reach the same projects with
// the same roles, and a key made before it still works.
func TestAccessAfterTheUpgrade(t *testing.T) {
	e := newEnv(t)
	sites, keys := e.upgradedSites(2)
	for i, site := range sites {
		pid := site.String()
		e.must(http.StatusOK, keys[i], "GET", "/api/v1/documents", "", nil)
		for sub, want := range map[string][2]int{ // reads documents, reads the users
			"ada": {200, 200}, "bo": {200, 403}, "cy": {403, 403}, "dee": {404, 404},
		} {
			docs := e.call(sub, "GET", "/api/v1/documents", pid, nil)
			list := e.call(sub, "GET", "/api/v1/users", pid, nil)
			if got := [2]int{docs.code, list.code}; got != want {
				t.Errorf("%s: %v, want %v (%s)", sub, got, want, docs.body)
			}
		}
	}
	other := e.must(http.StatusOK, keys[0], "GET", "/api/v1/documents", sites[1].String(), nil)
	mine := e.must(http.StatusOK, keys[0], "GET", "/api/v1/documents", "", nil)
	if string(other.body) != string(mine.body) {
		t.Errorf("a key reads another project when asked to: %s", other.body)
	}
}

// US-R071 AC-2 and AC-3.
func TestCompareAccess(t *testing.T) {
	t.Run("right after the upgrade nothing differs", func(t *testing.T) {
		e := newEnv(t)
		e.upgradedSites(2)
		if c := e.compare(); c.Projects != 2 || len(c.Changes) != 0 || len(c.Implicit) != 0 {
			t.Errorf("comparison = %+v", c)
		}
	})
	t.Run("one project: its admin has access as owner too, which is no difference", func(t *testing.T) {
		e := newEnv(t)
		sites, _ := e.upgradedSites(1)
		c := e.compare()
		want := []orgs.ImplicitAccess{{Project: sites[0], Person: e.person("ada"), Name: adaPerson.Name, OrgRole: "owner", Before: "admin"}}
		if len(c.Changes) != 0 || !slices.Equal(c.Implicit, want) {
			t.Errorf("comparison = %+v, want only %+v", c, want)
		}
	})
	t.Run("every kind of difference is found, and nothing is written", func(t *testing.T) {
		e := newEnv(t)
		sites, _ := e.upgradedSites(2)
		a, b := sites[0], sites[1]
		// No sign-in here: ids come from the rows, since the comparison may not
		// depend on anybody having opened Studio.
		id := map[string]uuid.UUID{}
		for _, sub := range []string{"ada", "bo", "cy", "dee"} {
			var p uuid.UUID
			if err := e.admin.QueryRow(e.ctx, `select id from resonans_app.people where sub = $1`, sub).Scan(&p); err != nil {
				t.Fatal(err)
			}
			id[sub] = p
		}
		org := `(select org_id from resonans_app.projects limit 1)`
		e.exec(`update resonans_app.project_members set role = 'publisher' where project_id = $1 and person_id = $2`, a, id["bo"])
		e.exec(`update resonans_app.project_members set status = 'active' where project_id = $1 and person_id = $2`, a, id["cy"])
		e.exec(`delete from resonans_app.project_members where project_id = $1 and person_id = $2`, b, id["bo"])
		e.exec(`insert into resonans_app.org_members (org_id, person_id, role, source) values (`+org+`, $1, 'admin', 'manual')`, id["dee"])
		e.exec(`insert into resonans_app.project_members (project_id, org_id, person_id, role, source) values ($1, `+org+`, $2, 'viewer', 'manual')`, b, id["dee"])
		before := []map[string]string{e.snapshot(a), e.snapshot(b)}

		c := e.compare()
		got := map[orgs.AccessChange]bool{}
		for _, d := range c.Changes {
			got[d] = true
		}
		want := []orgs.AccessChange{
			{Project: a, Person: id["bo"], Name: boPerson.Name, Before: "editor", After: "publisher"},
			{Project: a, Person: id["cy"], Name: cyPerson.Name, Before: "viewer (disabled)", After: "viewer"},
			{Project: b, Person: id["bo"], Name: boPerson.Name, Before: "editor", After: "none"},
			{Project: b, Person: id["dee"], Name: deePerson.Name, Before: "none", After: "viewer"},
		}
		for _, w := range want {
			if !got[w] {
				t.Errorf("missing %+v", w)
			}
		}
		if len(got) != len(want) {
			t.Errorf("changes = %+v", c.Changes)
		}
		// dee gained both projects through the organisation, and is listed there.
		if len(c.Implicit) != 2 || c.Implicit[0].Person != id["dee"] || c.Implicit[0].Before != "none" || c.Implicit[0].OrgRole != "admin" {
			t.Errorf("implicit = %+v", c.Implicit)
		}
		for i, site := range sites {
			sameRows(t, before[i], e.snapshot(site))
		}
	})
	t.Run("an installation that was never upgraded has nothing to compare", func(t *testing.T) {
		e := newEnv(t)
		if c := e.compare(); c.Projects != 0 || len(c.Changes) != 0 {
			t.Errorf("an empty installation = %+v", c)
		}
		org := e.org("ada", acme.Name)
		site := e.project("ada", org, testfake.Band(0).Name)
		e.grant("ada", site.ID, e.join("ada", org, "bo", "member"), "editor")
		if _, err := e.store.OperatorCompareAccess(e.ctx); !errors.Is(err, orgs.ErrConflict) {
			t.Errorf("comparison = %v, want a refusal", err)
		}
	})
}

// US-R060 AC-8: nothing but an erasure writes to the user tables of earlier
// releases. Every cell in this package runs under that guard (newEnv); this
// one shows that the guard works, and that a person is still erased there.
func TestTheTablesOfEarlierReleasesAreReadOnly(t *testing.T) {
	e := newEnv(t)
	sites, _ := e.upgradedSites(1)
	bo := e.person("bo") // a sign-in, which the earlier release wrote down here
	if n := e.count(`users where sub = 'bo' and last_login_at is null`); n != 1 {
		t.Error("a sign-in changed the user row of the earlier release")
	}
	for _, q := range []string{
		`insert into resonans_app.user_roles (tenant_id, user_id, role) select tenant_id, id, 'admin' from resonans_app.users where sub = 'dee'`,
		`update resonans_app.users set display_name = 'x' where sub = 'bo'`,
	} {
		tx, err := e.app.Begin(e.ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(e.ctx, `select set_config('app.tenant_id', $1, true)`, sites[0].String()); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(e.ctx, q); err == nil {
			t.Errorf("the guard let through: %s", q)
		}
		_ = tx.Rollback(e.ctx)
	}
	if res, err := e.store.OperatorErasePerson(e.ctx, issuer, "bo", false); err != nil || !res.Found {
		t.Fatalf("erase = %+v %v", res, err)
	}
	if n := e.count(`users where sub = 'bo' or email = $1 or display_name = $2`, boPerson.Email, boPerson.Name); n != 0 {
		t.Errorf("%d user row(s) of the erased person", n)
	}
	if n := e.count(`people where id = $1 and status = 'erased'`, bo); n != 1 {
		t.Error("the person is not erased")
	}
}
