//go:build integration

package orgs_test

// The signed-in person: what "who am I" answers, the language they chose, and
// what is refused past a limit.

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/orgs"
	"github.com/30blackbirds/resotone/internal/testfake"
)

// fill gives org n projects straight in the database.
func (e *env) fill(org uuid.UUID, n int) {
	e.t.Helper()
	if _, err := e.admin.Exec(e.ctx, `insert into resonans_app.projects (id, org_id, name, slug)
		select gen_random_uuid(), $1, 'P' || lpad(g::text, 4, '0'), 'p' || g from generate_series(1, $2) g`, org, n); err != nil {
		e.t.Fatal(err)
	}
}

// US-R012 AC-1: two first requests at once create one person.
func TestTwoFirstRequestsMakeOnePerson(t *testing.T) {
	e := newEnv(t)
	for round := range 5 {
		sub := fmt.Sprintf("new-%d", round)
		e.ver.set(sub, identity{email: fmt.Sprintf("new-%d@example.test", round), verified: true})
		me := func() resp { return e.call(sub, "GET", "/api/v1/me", "", nil) }
		got := atOnce(me, me)
		if want := []int{http.StatusOK, http.StatusOK}; !slices.Equal(codes(got), want) {
			t.Fatalf("round %d: %v (%s | %s)", round, codes(got), got[0].body, got[1].body)
		}
		var a, b orgs.Me
		got[0].json(t, &a)
		got[1].json(t, &b)
		if a.Person.ID != b.Person.ID || e.count(`people where issuer = $1 and sub = $2`, issuer, sub) != 1 {
			t.Fatalf("round %d: %s and %s", round, a.Person.ID, b.Person.ID)
		}
	}
}

// US-R013 AC-4, AC-6 and AC-7: every organisation with its own role, a changed
// role at the next request, and nothing that was deleted.
func TestMeFollowsRolesAndDeletes(t *testing.T) {
	e := newEnv(t)
	x, y := e.org("ada", acme.Name), e.org("ada", agency.Name)
	first, second := e.project("ada", x, testfake.Band(0).Name), e.project("ada", y, testfake.Band(1).Name)
	bo := e.join("ada", x, "bo", "member")
	e.join("ada", y, "bo", "admin")
	e.grant("ada", first.ID, bo, "editor")

	standing := func() map[string]string {
		out := map[string]string{}
		for _, o := range e.me("bo").Orgs {
			out[o.Name] = o.Role
			for _, p := range o.Projects {
				out[p.Name] = p.Role + " " + p.Via
			}
		}
		return out
	}
	expect := func(when string, want map[string]string) {
		t.Helper()
		if got := standing(); fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("%s: %v, want %v", when, got, want)
		}
	}
	expect("two organisations", map[string]string{
		acme.Name: "member", first.Name: "editor direct", agency.Name: "admin", second.Name: "admin organisation",
	})

	e.grant("ada", first.ID, bo, "viewer")
	e.must(http.StatusOK, "ada", "PUT", memberPath(y, bo), "", map[string]string{"role": "member"})
	expect("changed roles", map[string]string{acme.Name: "member", first.Name: "viewer direct", agency.Name: "member"})

	for _, p := range []orgs.Project{first, second} {
		e.must(http.StatusNoContent, "ada", "DELETE", projectPath(p)+"?confirm="+p.Slug, "", nil)
	}
	expect("deleted projects", map[string]string{acme.Name: "member", agency.Name: "member"})
	if _, err := e.admin.Exec(e.ctx, `update resonans_app.organisations set deleted_at = now() where id = $1`, y); err != nil {
		t.Fatal(err)
	}
	expect("a deleted organisation", map[string]string{acme.Name: "member"})
}

// US-R013 AC-3: "who am I" carries 200 projects and says when there are more;
// the project list gives them all, a page at a time. Projects the person has
// no role in do not count.
func TestProjectsPastTheCapComeInPages(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", acme.Name)
	e.fill(org, orgs.MaxMeProjects+1)
	bo := e.join("ada", org, "bo", "member")
	if _, err := e.admin.Exec(e.ctx, `insert into resonans_app.project_members (project_id, org_id, person_id, role, source)
		select id, org_id, $2, 'viewer', 'manual' from resonans_app.projects where org_id = $1 and name in ('P0001', 'P0201')`, org, bo); err != nil {
		t.Fatal(err)
	}

	if me := e.me("bo"); me.Truncated || len(me.Orgs[0].Projects) != 2 {
		t.Errorf("two of the %d projects: truncated %t, %d listed", orgs.MaxMeProjects+1, me.Truncated, len(me.Orgs[0].Projects))
	}
	if me := e.me("ada"); !me.Truncated || len(me.Orgs[0].Projects) != orgs.MaxMeProjects {
		t.Errorf("all of them: truncated %t, %d listed", me.Truncated, len(me.Orgs[0].Projects))
	}

	type page struct {
		Projects []orgs.Project `json:"projects"`
		Total    int            `json:"total"`
	}
	list := func(query string) page {
		t.Helper()
		var p page
		e.must(http.StatusOK, "ada", "GET", "/api/v1/projects"+query, "", nil).json(t, &p)
		return p
	}
	whole, rest := list(""), list("?offset=200")
	if whole.Total != 201 || len(whole.Projects) != orgs.MaxPage || len(rest.Projects) != 1 || rest.Projects[0].Name != "P0201" {
		t.Errorf("total %d, pages of %d and %d", whole.Total, len(whole.Projects), len(rest.Projects))
	}
	if p := list("?limit=2&offset=1"); len(p.Projects) != 2 || p.Projects[0].Name != "P0002" || p.Total != 201 {
		t.Errorf("limit 2 after 1 = %+v", p)
	}
	if p := list("?limit=9999"); len(p.Projects) != orgs.MaxPage {
		t.Errorf("a page of %d", len(p.Projects))
	}
	if p := list("?offset=500"); p.Projects == nil || len(p.Projects) != 0 {
		t.Errorf("past the end = %v", p.Projects)
	}
	for _, q := range []string{"?limit=0", "?limit=x", "?offset=-1"} {
		e.must(http.StatusBadRequest, "ada", "GET", "/api/v1/projects"+q, "", nil)
	}
}

// US-R024 AC-1: my organisations with my role, in pages; none is an answer.
func TestOrganisationsComeInPages(t *testing.T) {
	e := newEnv(t)
	type page struct {
		Organisations []orgs.Organisation `json:"organisations"`
		Total         int                 `json:"total"`
	}
	list := func(sub, query string) page {
		t.Helper()
		var p page
		e.must(http.StatusOK, sub, "GET", "/api/v1/organisations"+query, "", nil).json(t, &p)
		return p
	}
	e.person("bo")
	if p := list("bo", ""); p.Organisations == nil || len(p.Organisations) != 0 || p.Total != 0 {
		t.Errorf("nobody's = %+v", p)
	}
	for _, name := range []string{"A", "B", "C"} {
		e.org("ada", name)
	}
	if p := list("ada", ""); len(p.Organisations) != 3 || p.Total != 3 || p.Organisations[0].Role != "owner" {
		t.Errorf("all = %+v", p)
	}
	if p := list("ada", "?limit=2&offset=2"); len(p.Organisations) != 1 || p.Organisations[0].Name != "C" || p.Total != 3 {
		t.Errorf("the second page = %+v", p)
	}
	e.must(http.StatusBadRequest, "ada", "GET", "/api/v1/organisations?limit=many", "", nil)
}

// US-R029 AC-3: somebody disabled here is not added again, whichever role is
// asked for; enabling is its own action.
func TestAddingADisabledMemberIsRefused(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", acme.Name)
	bo := e.join("ada", org, "bo", "member")
	e.must(http.StatusOK, "ada", "POST", memberPath(org, bo)+"/disable", "", nil)
	for _, role := range []string{"member", "admin"} {
		r := e.must(http.StatusConflict, "ada", "POST", orgPath(org)+"/members", "", map[string]any{"personId": bo, "role": role})
		var body struct{ Code string }
		r.json(t, &body)
		if body.Code != "member_disabled" {
			t.Errorf("as %s = %s", role, r.body)
		}
	}
	if n := e.count(`org_members where org_id = $1 and person_id = $2 and status = 'disabled' and role = 'member'`, org, bo); n != 1 {
		t.Error("the refusal changed the member")
	}
}

// US-R030 AC-5: a lower organisation role takes the access it gave, at once,
// and leaves a project role of the person's own.
func TestALowerRoleLeavesProjectRoles(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", acme.Name)
	own, implied := e.project("ada", org, testfake.Band(0).Name), e.project("ada", org, testfake.Band(1).Name)
	bo := e.join("ada", org, "bo", "member")
	e.grant("ada", own.ID, bo, "editor")
	e.must(http.StatusOK, "ada", "PUT", memberPath(org, bo), "", map[string]string{"role": "admin"})
	e.must(http.StatusOK, "bo", "GET", "/api/v1/documents", implied.ID.String(), nil)
	e.must(http.StatusOK, "ada", "PUT", memberPath(org, bo), "", map[string]string{"role": "member"})
	e.must(http.StatusNotFound, "bo", "GET", "/api/v1/documents", implied.ID.String(), nil)
	e.must(http.StatusOK, "bo", "GET", "/api/v1/documents", own.ID.String(), nil)
	if n := e.count(`project_members where project_id = $1 and person_id = $2 and role = 'editor' and status = 'active'`, own.ID, bo); n != 1 {
		t.Error("the project role changed")
	}
}

// US-R034 AC-5: a person's export has the profile and the role in the caller's
// project, and nothing about anywhere else.
func TestAnExportSaysNothingAboutElsewhere(t *testing.T) {
	e := newEnv(t)
	x, y := e.org("ada", acme.Name), e.org("cy", agency.Name)
	site, other := e.project("ada", x, testfake.Band(0).Name), e.project("cy", y, testfake.Band(1).Name)
	bo := e.join("ada", x, "bo", "member")
	e.join("cy", y, "bo", "admin")
	e.grant("ada", site.ID, bo, "editor")
	e.grant("cy", other.ID, bo, "publisher")
	// Their app for sign-in codes is nobody else's business either (US-R016).
	const sealed, hashed = "sealed-app-key", "recovery-code-hash"
	if _, err := e.admin.Exec(e.ctx, `with app as (
			insert into resonans_app.account_apps (person_id, secret, last_step) values ($1, convert_to($2, 'UTF8'), 987654321))
		insert into resonans_app.account_recovery_codes (person_id, code_hash) values ($1, convert_to($3, 'UTF8'))`, bo, sealed, hashed); err != nil {
		t.Fatal(err)
	}

	r := e.must(http.StatusOK, "ada", "GET", "/api/v1/users/"+bo.String()+"/export", site.ID.String(), nil)
	for _, want := range []string{boPerson.Name, boPerson.Email, "editor"} {
		if !strings.Contains(string(r.body), want) {
			t.Errorf("no %q in %s", want, r.body)
		}
	}
	for _, not := range []string{
		agency.Name, other.Name, y.String(), other.ID.String(), "publisher", `"admin"`,
		"987654321", sealed, hashed, base64.StdEncoding.EncodeToString([]byte(sealed)), base64.StdEncoding.EncodeToString([]byte(hashed)),
	} {
		if strings.Contains(string(r.body), not) {
			t.Errorf("%q is in %s", not, r.body)
		}
	}
	e.must(http.StatusNotFound, "ada", "GET", "/api/v1/users/"+e.person("cy").String()+"/export", site.ID.String(), nil)
}

// US-R038 AC-1 and AC-2: the installation's limits hold, and a refusal names
// the one that was met.
func TestTheInstallationSetsTheLimits(t *testing.T) {
	e := newEnv(t)
	e.store.Caps = orgs.Caps{OrgsPerPerson: 1, ProjectsPerOrg: 1, OpenInvitationsPerOrg: 1}
	org := e.org("ada", acme.Name)
	e.project("ada", org, testfake.Band(0).Name)
	invite := func(email string) map[string]any { return map[string]any{"email": email} }
	e.must(http.StatusCreated, "ada", "POST", orgPath(org)+"/invitations", "", invite(boPerson.Email))
	for _, c := range []struct {
		path, code, says string
		body             any
	}{
		{"/api/v1/organisations", "too_many_organisations", "at most 1 organisations", map[string]string{"name": agency.Name}},
		{orgPath(org) + "/projects", "too_many_projects", "at most 1 projects", map[string]string{"name": testfake.Band(1).Name}},
		{orgPath(org) + "/invitations", "too_many_invitations", "at most 1 open invitations", invite(oneMorePerson.Email)},
	} {
		r := e.must(http.StatusConflict, "ada", "POST", c.path, "", c.body)
		if !strings.Contains(string(r.body), c.code) || !strings.Contains(r.errMsg(), c.says) {
			t.Errorf("%s = %s", c.path, r.body)
		}
	}
}

// US-R011 AC-5: the language is the person's own, follows them, and goes when
// they are erased.
func TestThePersonsLanguage(t *testing.T) {
	e := newEnv(t)
	e.org("ada", acme.Name)
	bo := e.person("bo")
	language := func(sub string) string { return e.me(sub).Person.Language }
	set := func(want int, body any) resp { return e.must(want, "bo", "PATCH", "/api/v1/me", "", body) }

	if got := language("bo"); got != "" {
		t.Errorf("before choosing = %q", got)
	}
	set(http.StatusNoContent, map[string]any{"language": "da"})
	if bos, adas := language("bo"), language("ada"); bos != "da" || adas != "" {
		t.Errorf("bo = %q, ada = %q", bos, adas)
	}
	for _, bad := range []any{
		map[string]any{"language": "Dansk"},
		map[string]any{"language": "<b>"},
		map[string]any{"language": strings.Repeat("d", 50)},
		map[string]any{"language": 1},
		map[string]any{"displayName": "x"},
	} {
		set(http.StatusBadRequest, bad)
	}
	set(http.StatusNoContent, map[string]any{"language": nil})
	if got := language("bo"); got != "" {
		t.Errorf("after clearing = %q", got)
	}

	set(http.StatusNoContent, map[string]any{"language": "da"})
	if _, err := e.store.OperatorErasePerson(e.ctx, issuer, "bo", false); err != nil {
		t.Fatal(err)
	}
	if n := e.count(`people where id = $1 and language is not null`, bo); n != 0 {
		t.Error("the language outlived the person")
	}
	e.must(http.StatusUnauthorized, "", "PATCH", "/api/v1/me", "", map[string]any{"language": "da"})
}

// US-R003 AC-5 and US-R032 AC-1: disabled everywhere means a member somewhere
// and disabled in every organisation that is left.
func TestDisabledEverywhere(t *testing.T) {
	e := newEnv(t)
	x, y := e.org("ada", acme.Name), e.org("ada", agency.Name)
	bo := e.person("bo")
	expect := func(when string, want bool) {
		t.Helper()
		if got, err := e.store.DisabledEverywhere(e.ctx, bo, boPerson.Email); err != nil || got != want {
			t.Errorf("%s: %t %v, want %t", when, got, err, want)
		}
	}
	expect("a member of nothing", false)
	e.join("ada", x, "bo", "member")
	e.join("ada", y, "bo", "member")
	e.must(http.StatusOK, "ada", "POST", memberPath(x, bo)+"/disable", "", nil)
	expect("disabled in one of two", false)
	e.must(http.StatusOK, "ada", "POST", memberPath(y, bo)+"/disable", "", nil)
	expect("disabled in both", true)
	e.must(http.StatusOK, "ada", "POST", memberPath(y, bo)+"/enable", "", nil)
	expect("enabled in one", false)
	if _, err := e.admin.Exec(e.ctx, `update resonans_app.organisations set deleted_at = now() where id = $1`, y); err != nil {
		t.Fatal(err)
	}
	expect("the other one deleted", true)

	z := e.org("ada", testfake.Venue(2).Name)
	invited := e.must(http.StatusCreated, "ada", "POST", orgPath(z)+"/invitations", "", map[string]any{"email": boPerson.Email})
	expect("invited to a third", false)
	var in struct{ ID uuid.UUID }
	invited.json(t, &in)
	e.must(http.StatusOK, "ada", "DELETE", orgPath(z)+"/invitations/"+in.ID.String(), "", nil)
	expect("the invitation withdrawn", true)
}
