//go:build integration

package orgs_test

import (
	"bytes"
	"log/slog"
	"maps"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/orgs"
	"github.com/30blackbirds/resotone/internal/testfake"
)

// UC: create an organisation, become its owner, see it in /me.
func TestCreateOrganisationMakesTheCallerOwner(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", acme.Name)
	var o orgs.Organisation
	r := e.must(http.StatusOK, "ada", "GET", "/api/v1/organisations/"+org.String(), "", nil)
	r.json(t, &o)
	if o.Role != "owner" || o.Slug != acmeSlug || o.Name != acme.Name || o.MemberCount != 1 {
		t.Errorf("organisation = %+v", o)
	}
	if r.hdr.Get("ETag") != `"1"` {
		t.Errorf("ETag = %q", r.hdr.Get("ETag"))
	}
	var me orgs.Me
	r = e.must(http.StatusOK, "ada", "GET", "/api/v1/me", "", nil)
	r.json(t, &me)
	if len(me.Orgs) != 1 || me.Orgs[0].ID != org || me.Orgs[0].Role != "owner" {
		t.Errorf("me = %+v", me)
	}
	if r.hdr.Get("Cache-Control") != "no-store" {
		t.Errorf("/me Cache-Control = %q", r.hdr.Get("Cache-Control"))
	}
	// The same name again gets the next free address; an explicit taken one is 409.
	var o2 orgs.Organisation
	e.must(http.StatusCreated, "ada", "POST", "/api/v1/organisations", "", map[string]string{"name": acme.Name}).json(t, &o2)
	if o2.Slug != orgs.SlugCandidate(acmeSlug, 2) {
		t.Errorf("second slug = %q", o2.Slug)
	}
	e.must(http.StatusConflict, "ada", "POST", "/api/v1/organisations", "", map[string]string{"name": "X", "slug": acmeSlug})
	e.must(http.StatusBadRequest, "ada", "POST", "/api/v1/organisations", "", map[string]string{"name": "X", "slug": "api"})
	e.must(http.StatusBadRequest, "ada", "POST", "/api/v1/organisations", "", map[string]string{"name": "  "})
	e.must(http.StatusBadRequest, "ada", "POST", "/api/v1/organisations", "", map[string]string{"name": "X", "id": uuid.NewString()})
}

func TestOrganisationCreationCanBeOperatorOnly(t *testing.T) {
	e := newEnv(t, func(e *env) { e.creation = orgs.CreationOperator })
	e.person("ada")
	r := e.must(http.StatusForbidden, "ada", "POST", "/api/v1/organisations", "", map[string]string{"name": "X"})
	if r.errMsg() != "only the administrator of this installation can create organisations" {
		t.Errorf("message = %q", r.errMsg())
	}
}

// I-3: one organisation's people can do nothing in another.
func TestOrganisationsAreIsolatedFromEachOther(t *testing.T) {
	e := newEnv(t)
	x := e.org("ada", "X")
	y := e.org("bo", "Y")
	py := e.project("bo", y, "Y site")
	for _, c := range []struct{ method, path string }{
		{"GET", "/api/v1/organisations/" + y.String()},
		{"PATCH", "/api/v1/organisations/" + y.String()},
		{"DELETE", "/api/v1/organisations/" + y.String() + "?confirm=y"},
		{"GET", "/api/v1/organisations/" + y.String() + "/members"},
		{"GET", "/api/v1/organisations/" + y.String() + "/projects"},
		{"GET", "/api/v1/organisations/" + y.String() + "/invitations"},
		{"GET", "/api/v1/organisations/" + y.String() + "/contacts"},
		{"POST", "/api/v1/organisations/" + y.String() + "/projects"},
		{"GET", "/api/v1/projects/" + py.ID.String()},
		{"GET", "/api/v1/projects/" + py.ID.String() + "/members"},
	} {
		var body any
		if c.method != "GET" && c.method != "DELETE" {
			body = map[string]string{"name": "Z"}
		}
		if r := e.call("ada", c.method, c.path, "", body); r.code != http.StatusNotFound {
			t.Errorf("%s %s by another organisation's owner = %d %s, want 404", c.method, c.path, r.code, r.body)
		}
	}
	var list struct{ Organisations []orgs.Organisation }
	e.must(http.StatusOK, "ada", "GET", "/api/v1/organisations", "", nil).json(t, &list)
	if len(list.Organisations) != 1 || list.Organisations[0].ID != x {
		t.Errorf("ada's organisations = %+v", list.Organisations)
	}
}

// I-2 and the header: no role, unknown, deleted, malformed.
func TestProjectHeaderResolution(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", "X")
	p := e.project("ada", org, "Site")
	e.person("bo")
	// Ada reaches her project by header.
	e.must(http.StatusOK, "ada", "GET", "/api/v1/documents", p.ID.String(), nil)
	// Bo, with no role, gets the same 404 as for a project that does not exist.
	r1 := e.must(http.StatusNotFound, "bo", "GET", "/api/v1/documents", p.ID.String(), nil)
	r2 := e.must(http.StatusNotFound, "bo", "GET", "/api/v1/documents", uuid.NewString(), nil)
	if string(r1.body) != string(r2.body) || r1.errMsg() != "unknown project" {
		t.Errorf("no role %s vs unknown %s", r1.body, r2.body)
	}
	// Not a uuid: 400.
	e.must(http.StatusBadRequest, "ada", "GET", "/api/v1/documents", "not-a-uuid", nil)
	// The person routes are not affected by a header naming an unknown project.
	e.must(http.StatusOK, "bo", "GET", "/api/v1/me", uuid.NewString(), nil)
}

// I-16: a claim role counts only for the token's own project, never for one
// the header picks.
func TestClaimRoleNeverAppliesToAHeaderProject(t *testing.T) {
	e := newEnv(t, func(e *env) { e.claims = true })
	org := e.org("ada", "X")
	a := e.project("ada", org, "A")
	b := e.project("ada", org, "B")
	e.ver.set("cy", identity{tenant: a.ID.String(), role: "admin"})
	e.person("cy")
	// Cy is no member, but claims admin in A: the claim counts for A only.
	e.must(http.StatusNotFound, "cy", "GET", "/api/v1/documents", b.ID.String(), nil)
	e.must(http.StatusNotFound, "cy", "GET", "/api/v1/documents", a.ID.String(), nil)
	e.must(http.StatusOK, "cy", "GET", "/api/v1/documents", "", nil)
	// A claim for a project that does not exist grants nothing.
	e.ver.set("di", identity{tenant: uuid.NewString(), role: "admin"})
	e.must(http.StatusForbidden, "di", "GET", "/api/v1/documents", "", nil)
}

// I-5: an organisation member sees no project they hold no role in.
func TestMemberSeesOnlyTheirProjects(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", "X")
	a := e.project("ada", org, "A")
	b := e.project("ada", org, "B")
	bo := e.join("ada", org, "bo", "member")
	e.grant("ada", a.ID, bo, "editor")
	var list struct{ Projects []orgs.Project }
	e.must(http.StatusOK, "bo", "GET", "/api/v1/projects", "", nil).json(t, &list)
	if len(list.Projects) != 1 || list.Projects[0].ID != a.ID || list.Projects[0].Role != "editor" || list.Projects[0].Via != "direct" {
		t.Errorf("bo's projects = %+v", list.Projects)
	}
	e.must(http.StatusNotFound, "bo", "GET", "/api/v1/projects/"+b.ID.String(), "", nil)
	e.must(http.StatusNotFound, "bo", "GET", "/api/v1/documents", b.ID.String(), nil)
	// Members get a count, not the list.
	var ml orgs.MemberList
	e.must(http.StatusOK, "bo", "GET", "/api/v1/organisations/"+org.String()+"/members", "", nil).json(t, &ml)
	if ml.MemberCount != 2 || ml.Members != nil {
		t.Errorf("member list for a member = %+v", ml)
	}
	var contacts struct{ Contacts []orgs.Contact }
	e.must(http.StatusOK, "bo", "GET", "/api/v1/organisations/"+org.String()+"/contacts", "", nil).json(t, &contacts)
	if len(contacts.Contacts) != 1 || contacts.Contacts[0].Role != "owner" {
		t.Errorf("contacts = %+v", contacts.Contacts)
	}
	// An organisation admin is admin of every project, through the organisation.
	cy := e.join("ada", org, "cy", "admin")
	_ = cy
	e.must(http.StatusOK, "cy", "GET", "/api/v1/organisations/"+org.String()+"/members", "", nil).json(t, &ml)
	if len(ml.Members) != 3 {
		t.Errorf("admin sees %d members, want 3", len(ml.Members))
	}
	var p orgs.Project
	e.must(http.StatusOK, "cy", "GET", "/api/v1/projects/"+b.ID.String()+"?counts=1", "", nil).json(t, &p)
	if p.Role != "admin" || p.Via != "organisation" || p.Counts == nil {
		t.Errorf("implicit project = %+v", p)
	}
}

// I-6: removing someone from the organisation removes their project roles in
// the same transaction; the next request is refused.
func TestRemovingAMemberRemovesTheirProjectRoles(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", "X")
	a := e.project("ada", org, "A")
	bo := e.join("ada", org, "bo", "member")
	e.grant("ada", a.ID, bo, "publisher")
	e.must(http.StatusOK, "bo", "GET", "/api/v1/documents", a.ID.String(), nil)
	var rm orgs.Removal
	e.must(http.StatusOK, "ada", "DELETE", "/api/v1/organisations/"+org.String()+"/members/"+bo.String(), "", nil).json(t, &rm)
	if !rm.MembershipRemoved || rm.ProjectsRemoved != 1 || rm.PersonalDataErased || len(rm.Remains) == 0 {
		t.Errorf("removal = %+v", rm)
	}
	e.must(http.StatusNotFound, "bo", "GET", "/api/v1/documents", a.ID.String(), nil)
	var n int
	if err := e.admin.QueryRow(e.ctx, `select count(*) from resonans_app.project_members where person_id = $1`, bo).Scan(&n); err != nil || n != 0 {
		t.Errorf("project roles left: %d (%v)", n, err)
	}
}

// I-7: what an organisation admin may not do.
func TestOrganisationAdminLimits(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", "X")
	bo := e.join("ada", org, "bo", "admin")
	cy := e.join("ada", org, "cy", "member")
	adaID := e.person("ada")
	path := "/api/v1/organisations/" + org.String()
	e.must(http.StatusForbidden, "bo", "PUT", path+"/members/"+cy.String(), "", map[string]string{"role": "owner"})
	e.must(http.StatusForbidden, "bo", "PUT", path+"/members/"+adaID.String(), "", map[string]string{"role": "member"})
	e.must(http.StatusForbidden, "bo", "DELETE", path+"/members/"+adaID.String(), "", nil)
	e.must(http.StatusForbidden, "bo", "POST", path+"/members/"+adaID.String()+"/disable", "", nil)
	e.must(http.StatusForbidden, "bo", "DELETE", path+"?confirm=x", "", nil)
	e.must(http.StatusForbidden, "bo", "PATCH", path, "", map[string]string{"slug": "new-x"})
	e.must(http.StatusForbidden, "bo", "POST", path+"/invitations", "", map[string]any{"email": zPerson.Email, "orgRole": "owner"})
	// What an admin may do: rename, move people between member and admin.
	e.must(http.StatusOK, "bo", "PATCH", path, "", map[string]string{"name": "X renamed"})
	var m orgs.Member
	e.must(http.StatusOK, "bo", "PUT", path+"/members/"+cy.String(), "", map[string]string{"role": "admin"}).json(t, &m)
	if m.Role != "admin" {
		t.Errorf("role = %q", m.Role)
	}
	// A member manages nothing.
	e.join("ada", org, "di", "member")
	e.must(http.StatusForbidden, "di", "PATCH", path, "", map[string]string{"name": "no"})
	e.must(http.StatusForbidden, "di", "POST", path+"/projects", "", map[string]string{"name": "no"})
	_ = bo
}

// The last owner cannot be demoted, blocked or removed, nor leave.
func TestLastOwnerIsProtected(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", "X")
	ada := e.person("ada")
	path := "/api/v1/organisations/" + org.String() + "/members/" + ada.String()
	for _, c := range []struct{ method, suffix string }{{"PUT", ""}, {"DELETE", ""}, {"POST", "/disable"}} {
		var body any
		if c.method == "PUT" {
			body = map[string]string{"role": "admin"}
		}
		r := e.must(http.StatusConflict, "ada", c.method, path+c.suffix, "", body)
		if r.errMsg() != "last owner: promote another owner first, or delete the organisation" || r.refusal() != "last_owner" {
			t.Errorf("%s = %q", c.method, r.errMsg())
		}
	}
	// With a second owner, the first may step down, and same-role is a no-op.
	bo := e.join("ada", org, "bo", "owner")
	e.must(http.StatusOK, "ada", "PUT", path, "", map[string]string{"role": "owner"})
	e.must(http.StatusOK, "ada", "PUT", path, "", map[string]string{"role": "admin"})
	e.must(http.StatusConflict, "bo", "DELETE", "/api/v1/organisations/"+org.String()+"/members/"+bo.String(), "", nil)
}

// I-8: a project admin is no organisation manager.
func TestProjectAdminLimits(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", "X")
	a := e.project("ada", org, "A")
	b := e.project("ada", org, "B")
	bo := e.join("ada", org, "bo", "member")
	e.grant("ada", a.ID, bo, "admin")
	cy := e.join("ada", org, "cy", "member")
	path := "/api/v1/organisations/" + org.String()
	e.must(http.StatusForbidden, "bo", "PUT", path+"/members/"+cy.String(), "", map[string]string{"role": "admin"})
	e.must(http.StatusForbidden, "bo", "POST", path+"/projects", "", map[string]string{"name": "C"})
	e.must(http.StatusForbidden, "bo", "PATCH", path, "", map[string]string{"name": "Y"})
	e.must(http.StatusNotFound, "bo", "GET", "/api/v1/projects/"+b.ID.String(), "", nil)
	e.must(http.StatusForbidden, "bo", "DELETE", "/api/v1/projects/"+a.ID.String()+"?confirm="+a.Slug, "", nil)
	e.must(http.StatusForbidden, "bo", "POST", "/api/v1/projects/"+a.ID.String()+"/move", "", map[string]any{"orgId": uuid.New()})
	// What a project admin may do: give roles in their project, up to admin,
	// rename it, and invite with a grant on it as an organisation member.
	e.must(http.StatusOK, "bo", "PUT", "/api/v1/projects/"+a.ID.String()+"/members/"+cy.String(), "", map[string]string{"role": "developer"})
	e.must(http.StatusOK, "bo", "PATCH", "/api/v1/projects/"+a.ID.String(), "", map[string]string{"name": "A renamed"})
	e.must(http.StatusCreated, "bo", "POST", path+"/invitations", "", map[string]any{
		"email": newcomerPerson.Email, "grants": []map[string]any{{"projectId": a.ID, "role": "editor"}},
	})
	e.must(http.StatusBadRequest, "bo", "POST", path+"/invitations", "", map[string]any{
		"email": newcomer2Person.Email, "grants": []map[string]any{{"projectId": b.ID, "role": "editor"}},
	})
	e.must(http.StatusForbidden, "bo", "POST", path+"/invitations", "", map[string]any{"email": newcomer3Person.Email})
	// A developer manages no people.
	e.must(http.StatusForbidden, "cy", "PUT", "/api/v1/projects/"+a.ID.String()+"/members/"+bo.String(), "", map[string]string{"role": "viewer"})
	// But developer reaches the site's settings, webhooks and keys.
	e.must(http.StatusOK, "cy", "GET", "/api/v1/api-keys", a.ID.String(), nil)
	e.must(http.StatusForbidden, "cy", "GET", "/api/v1/users", a.ID.String(), nil)
}

// Project membership rules: target must be an organisation member; implicit
// access cannot be removed; leaving.
func TestProjectMembershipRules(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", "X")
	a := e.project("ada", org, "A")
	stranger := e.person("zed")
	base := "/api/v1/projects/" + a.ID.String() + "/members/"
	r := e.must(http.StatusConflict, "ada", "PUT", base+stranger.String(), "", map[string]string{"role": "viewer"})
	if r.errMsg() != "not an organisation member" {
		t.Errorf("message = %q", r.errMsg())
	}
	bo := e.join("ada", org, "bo", "admin")
	// Somebody else is told what to change; who leaves is not (US-R048, US-R049).
	r = e.must(http.StatusConflict, "ada", "DELETE", base+bo.String(), "", nil)
	if r.errMsg() != "access comes from the organisation role; change that instead" {
		t.Errorf("message = %q", r.errMsg())
	}
	r = e.must(http.StatusConflict, "bo", "DELETE", base+"me", "", nil)
	if r.errMsg() != "access comes from the organisation role" {
		t.Errorf("message = %q", r.errMsg())
	}
	cy := e.join("ada", org, "cy", "member")
	e.grant("ada", a.ID, cy, "viewer")
	var ms struct{ Members []orgs.ProjectMember }
	e.must(http.StatusOK, "ada", "GET", "/api/v1/projects/"+a.ID.String()+"/members", "", nil).json(t, &ms)
	if len(ms.Members) != 3 {
		t.Errorf("project members = %+v", ms.Members)
	}
	e.must(http.StatusNoContent, "cy", "DELETE", base+"me", "", nil)
	e.must(http.StatusNotFound, "cy", "GET", "/api/v1/projects/"+a.ID.String(), "", nil)
	// Who is only in the organisation is there on request, by name alone.
	roles := func(query string) map[string]string {
		ms.Members = nil
		e.must(http.StatusOK, "ada", "GET", strings.TrimSuffix(base, "/")+query, "", nil).json(t, &ms)
		out := map[string]string{}
		for _, m := range ms.Members {
			out[m.DisplayName] = m.Role + " " + m.OrgRole
			if (m.Email == "") != (m.Role == "none") {
				t.Errorf("%s with the role %s has the address %q", m.DisplayName, m.Role, m.Email)
			}
		}
		return out
	}
	want := map[string]string{adaPerson.Name: "admin owner", boPerson.Name: "admin admin"}
	if got := roles(""); !maps.Equal(got, want) {
		t.Errorf("members = %v, want %v", got, want)
	}
	want[cyPerson.Name] = "none member"
	if got := roles("?everyone=1"); !maps.Equal(got, want) {
		t.Errorf("everyone = %v, want %v", got, want)
	}
	e.must(http.StatusNotFound, "ada", "DELETE", base+cy.String(), "", nil)
	e.must(http.StatusBadRequest, "ada", "PUT", base+cy.String(), "", map[string]string{"role": "owner"})
}

// US-R069 AC-3: a project admin who is an ordinary member of the organisation
// sees its owners and admins by name, and the address of those with a role of
// their own in the project. The organisation's owners and admins see them all.
func TestWhoseAddressAProjectAdminSees(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", acme.Name)
	site := e.project("ada", org, testfake.Band(0).Name)
	e.join("ada", org, "bo", "admin")
	cy, dee := e.join("ada", org, "cy", "member"), e.join("ada", org, "dee", "admin")
	e.grant("ada", site.ID, cy, "admin")
	e.grant("ada", site.ID, dee, "viewer")
	e.must(http.StatusNoContent, "ada", "DELETE", projectPath(site)+"/members/me", "", nil)
	all := map[string]string{
		adaPerson.Name: adaPerson.Email, boPerson.Name: boPerson.Email,
		cyPerson.Name: cyPerson.Email, handles["dee"].Name: handles["dee"].Email,
	}
	own := maps.Clone(all)
	own[adaPerson.Name], own[boPerson.Name] = "", ""
	for sub, want := range map[string]map[string]string{"ada": all, "bo": all, "cy": own} {
		for _, query := range []string{"", "?everyone=1"} {
			var ms struct{ Members []orgs.ProjectMember }
			e.must(http.StatusOK, sub, "GET", projectPath(site)+"/members"+query, "", nil).json(t, &ms)
			got := map[string]string{}
			for _, m := range ms.Members {
				got[m.DisplayName] = m.Email
			}
			if !maps.Equal(got, want) {
				t.Errorf("%s%s sees %v, want %v", sub, query, got, want)
			}
		}
	}
}

// US-R058 AC-5: a role that comes from the token's claim opens the claim's
// project and is no membership, so GET /me names no project for it. That is how
// Studio knows whom to offer the provider's choice of project.
func TestMeNamesNoProjectForAClaim(t *testing.T) {
	e := newEnv(t, func(e *env) { e.claims = true })
	site := e.project("ada", e.org("ada", acme.Name), testfake.Band(0).Name)
	e.ver.set("cy", identity{tenant: site.ID.String(), role: "editor"})
	e.must(http.StatusOK, "cy", "GET", "/api/v1/documents", "", nil)
	if me := e.me("cy"); len(me.Orgs) != 0 {
		t.Errorf("with the claim alone = %+v", me.Orgs)
	}
	// Control: the same person with a role of their own.
	cy := e.join("ada", site.OrgID, "cy", "member")
	e.grant("ada", site.ID, cy, "viewer")
	if me := e.me("cy"); len(me.Orgs) != 1 || len(me.Orgs[0].Projects) != 1 {
		t.Errorf("with a role = %+v", me.Orgs)
	}
}

// I-15: a membership blocked in one organisation blocks nothing elsewhere.
func TestDisabledInOneOrganisationOnly(t *testing.T) {
	e := newEnv(t)
	x := e.org("ada", "X")
	y := e.org("ada", "Y")
	px := e.project("ada", x, "PX")
	py := e.project("ada", y, "PY")
	bo := e.join("ada", x, "bo", "member")
	e.join("ada", y, "bo", "member")
	e.grant("ada", px.ID, bo, "editor")
	e.grant("ada", py.ID, bo, "editor")
	e.must(http.StatusOK, "ada", "POST", "/api/v1/organisations/"+x.String()+"/members/"+bo.String()+"/disable", "", nil)
	r := e.must(http.StatusForbidden, "bo", "GET", "/api/v1/documents", px.ID.String(), nil)
	if r.errMsg() != "account disabled" {
		t.Errorf("message = %q", r.errMsg())
	}
	e.must(http.StatusForbidden, "bo", "GET", "/api/v1/organisations/"+x.String(), "", nil)
	e.must(http.StatusOK, "bo", "GET", "/api/v1/documents", py.ID.String(), nil)
	var me orgs.Me
	e.must(http.StatusOK, "bo", "GET", "/api/v1/me", "", nil).json(t, &me)
	for _, o := range me.Orgs {
		if o.ID == x && (o.Status != "disabled" || len(o.Projects) != 0) {
			t.Errorf("disabled organisation in /me = %+v", o)
		}
	}
	e.must(http.StatusOK, "ada", "POST", "/api/v1/organisations/"+x.String()+"/members/"+bo.String()+"/enable", "", nil)
	e.must(http.StatusOK, "bo", "GET", "/api/v1/documents", px.ID.String(), nil)
}

// I-17: erasing through one organisation never touches another.
func TestEraseOnlyWhenNothingElseHoldsThePerson(t *testing.T) {
	e := newEnv(t)
	x := e.org("ada", "X")
	y := e.org("cy", "Y")
	bo := e.join("ada", x, "bo", "member")
	e.join("cy", y, "bo", "member")
	var rm orgs.Removal
	e.must(http.StatusOK, "ada", "DELETE", "/api/v1/organisations/"+x.String()+"/members/"+bo.String()+"?erase=true", "", nil).json(t, &rm)
	if rm.PersonalDataErased {
		t.Error("erased a person who still belongs to another organisation")
	}
	var name string
	if err := e.admin.QueryRow(e.ctx, `select display_name from resonans_app.people where id = $1`, bo).Scan(&name); err != nil || name == "" {
		t.Errorf("name after a scoped erase = %q (%v)", name, err)
	}
	e.must(http.StatusOK, "cy", "DELETE", "/api/v1/organisations/"+y.String()+"/members/"+bo.String()+"?erase=true", "", nil).json(t, &rm)
	if !rm.PersonalDataErased {
		t.Error("not erased once nothing else held the person")
	}
	var status, sub string
	if err := e.admin.QueryRow(e.ctx, `select status, sub from resonans_app.people where id = $1`, bo).Scan(&status, &sub); err != nil ||
		status != "erased" || sub == "bo" {
		t.Errorf("after erase: %s %s (%v)", status, sub, err)
	}
}

// Add a member by id: only people one already shares an organisation with.
func TestAddMemberNeedsAnAcquaintance(t *testing.T) {
	e := newEnv(t)
	x := e.org("ada", "X")
	y := e.org("ada", "Y")
	bo := e.join("ada", x, "bo", "member")
	zed := e.person("zed")
	path := "/api/v1/organisations/" + y.String() + "/members"
	e.must(http.StatusNotFound, "ada", "POST", path, "", map[string]any{"personId": zed, "role": "member"})
	e.must(http.StatusCreated, "ada", "POST", path, "", map[string]any{"personId": bo, "role": "member"})
	e.must(http.StatusOK, "ada", "POST", path, "", map[string]any{"personId": bo, "role": "member"})
	r := e.must(http.StatusConflict, "ada", "POST", path, "", map[string]any{"personId": bo, "role": "admin"})
	if !strings.Contains(r.errMsg(), "change the role") {
		t.Errorf("message = %q", r.errMsg())
	}
}

// PATCH with If-Match, slug reservation.
func TestUpdateOrganisationAndProject(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", "Exa")
	path := "/api/v1/organisations/" + org.String()
	e.must(http.StatusPreconditionFailed, "ada", "PATCH", path, "", map[string]string{"name": "Y"}, "If-Match", `"7"`)
	e.must(http.StatusPreconditionFailed, "ada", "PATCH", path, "", map[string]string{"name": "Y"}, "If-Match", `garbage`)
	r := e.must(http.StatusOK, "ada", "PATCH", path, "", map[string]string{"name": "Y", "slug": "why"}, "If-Match", `"1"`)
	if r.hdr.Get("ETag") != `"2"` {
		t.Errorf("ETag after change = %q", r.hdr.Get("ETag"))
	}
	// The old address stays reserved: nobody else gets it, the organisation may take it back.
	e.person("bo")
	e.must(http.StatusConflict, "bo", "POST", "/api/v1/organisations", "", map[string]string{"name": "x", "slug": "exa"})
	e.must(http.StatusOK, "ada", "PATCH", path, "", map[string]string{"slug": "exa"})

	p := e.project("ada", org, "Site")
	q := e.project("ada", org, "Other")
	pp := "/api/v1/projects/" + p.ID.String()
	e.must(http.StatusOK, "ada", "PATCH", pp, "", map[string]string{"slug": "renamed"}, "If-Match", `"1"`)
	e.must(http.StatusConflict, "ada", "PATCH", "/api/v1/projects/"+q.ID.String(), "", map[string]string{"slug": "site"})
	e.must(http.StatusPreconditionFailed, "ada", "PATCH", pp, "", map[string]string{"name": "Z"}, "If-Match", `"1"`)
	e.must(http.StatusBadRequest, "ada", "PATCH", pp, "", map[string]string{"slug": "-bad"})
}

// Delete and restore, organisation and project; I-14 for the editor API.
func TestDeleteAndRestore(t *testing.T) {
	e := newEnv(t)
	var log bytes.Buffer
	e.api.Logger = slog.New(slog.NewTextHandler(&log, nil))
	org := e.org("ada", acme.Name)
	p := e.project("ada", org, "Site")
	op := "/api/v1/organisations/" + org.String()
	pp := "/api/v1/projects/" + p.ID.String()
	e.must(http.StatusConflict, "ada", "DELETE", op+"?confirm="+acmeSlug, "", nil)
	e.must(http.StatusBadRequest, "ada", "DELETE", pp+"?confirm=wrong", "", nil)
	e.must(http.StatusNoContent, "ada", "DELETE", pp+"?confirm="+p.Slug, "", nil)
	if want := "msg=project_deleted person=" + e.person("ada").String() + " project=" + p.ID.String(); strings.Count(log.String(), want) != 1 {
		t.Errorf("log = %s, want one %q", &log, want)
	}
	e.must(http.StatusNotFound, "ada", "GET", pp, "", nil)
	e.must(http.StatusNotFound, "ada", "GET", "/api/v1/documents", p.ID.String(), nil)
	var del struct{ Projects []orgs.Project }
	e.must(http.StatusOK, "ada", "GET", op+"/projects?deleted=only", "", nil).json(t, &del)
	if len(del.Projects) != 1 {
		t.Errorf("deleted projects = %+v", del.Projects)
	}
	e.must(http.StatusOK, "ada", "POST", pp+"/restore", "", nil)
	e.must(http.StatusConflict, "ada", "POST", pp+"/restore", "", nil)
	e.must(http.StatusOK, "ada", "GET", "/api/v1/documents", p.ID.String(), nil)
	// The organisation goes once its projects have.
	e.must(http.StatusNoContent, "ada", "DELETE", pp+"?confirm="+p.Slug, "", nil)
	e.must(http.StatusConflict, "ada", "DELETE", op+"?confirm="+acmeSlug, "", nil) // a deleted project is not purged
	org2 := e.org("ada", "Empty")
	op2 := "/api/v1/organisations/" + org2.String()
	e.must(http.StatusNoContent, "ada", "DELETE", op2+"?confirm=empty", "", nil)
	e.must(http.StatusNotFound, "ada", "GET", op2, "", nil)
	var list struct{ Organisations []orgs.Organisation }
	e.must(http.StatusOK, "ada", "GET", "/api/v1/organisations?deleted=only", "", nil).json(t, &list)
	if len(list.Organisations) != 1 || list.Organisations[0].ID != org2 {
		t.Errorf("deleted organisations = %+v", list.Organisations)
	}
	e.must(http.StatusOK, "ada", "POST", op2+"/restore", "", nil)
	e.must(http.StatusConflict, "ada", "POST", op2+"/restore", "", nil)
}

// I-9: API keys stay in their project and stop with it.
func TestAPIKeysAndDeletedProjects(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", "X")
	a := e.project("ada", org, "A")
	b := e.project("ada", org, "B")
	var k struct {
		Key string `json:"key"`
	}
	e.must(http.StatusCreated, "ada", "POST", "/api/v1/api-keys", a.ID.String(), map[string]string{"name": "ci", "role": "publisher"}).json(t, &k)
	e.ver.set(k.Key, identity{}) // never consulted: a key is not a token
	// The key reaches its own project, whatever header comes with it.
	r := e.must(http.StatusOK, k.Key, "GET", "/api/v1/documents", b.ID.String(), nil)
	_ = r
	// No management route for a key.
	for _, p := range []string{"/api/v1/me", "/api/v1/organisations", "/api/v1/projects"} {
		if r := e.call(k.Key, "GET", p, "", nil); r.code != http.StatusForbidden || r.errMsg() != "requires a signed-in person" {
			t.Errorf("GET %s with a key = %d %s", p, r.code, r.body)
		}
	}
	e.must(http.StatusNoContent, "ada", "DELETE", "/api/v1/projects/"+a.ID.String()+"?confirm="+a.Slug, "", nil)
	e.must(http.StatusUnauthorized, k.Key, "GET", "/api/v1/documents", "", nil)
}

// I-10: invitations.
func TestInvitationsFlow(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", "X")
	a := e.project("ada", org, "A")
	other := e.org("zed", "Other")
	po := e.project("zed", other, "PO")
	path := "/api/v1/organisations/" + org.String() + "/invitations"
	// A grant naming another organisation's project is refused at creation.
	e.must(http.StatusBadRequest, "ada", "POST", path, "", map[string]any{"email": boPerson.Email, "grants": []map[string]any{{"projectId": po.ID, "role": "viewer"}}})
	var inv orgs.Invitation
	e.must(http.StatusCreated, "ada", "POST", path, "", map[string]any{"email": strings.ToUpper(boPerson.Email), "grants": []map[string]any{{"projectId": a.ID, "role": "editor"}}}).json(t, &inv)
	if inv.Email != boPerson.Email || inv.Status != "pending" || len(inv.Grants) != 1 {
		t.Errorf("invitation = %+v", inv)
	}
	r := e.must(http.StatusConflict, "ada", "POST", path, "", map[string]any{"email": boPerson.Email})
	if r.errMsg() != "already invited" {
		t.Errorf("message = %q", r.errMsg())
	}
	// Somebody else, or an unverified address, cannot accept it.
	e.ver.set("mal", identity{email: boPerson.Email, verified: false})
	e.person("mal")
	e.must(http.StatusNotFound, "mal", "POST", "/api/v1/me/invitations/"+inv.ID.String()+"/accept", "", nil)
	var me orgs.Me
	e.must(http.StatusOK, "mal", "GET", "/api/v1/me", "", nil).json(t, &me)
	if len(me.Invitations) != 0 || len(me.Orgs) != 0 {
		t.Errorf("an unverified address sees %+v", me)
	}
	// Bo belongs to nothing yet: signing in with the verified address accepts it.
	e.ver.set("bo", identity{email: boPerson.Email, verified: true, tenant: a.ID.String()})
	e.must(http.StatusOK, "bo", "GET", "/api/v1/documents", "", nil)
	e.must(http.StatusOK, "bo", "GET", "/api/v1/documents", a.ID.String(), nil)
	var list struct{ Invitations []orgs.Invitation }
	e.must(http.StatusOK, "ada", "GET", path, "", nil).json(t, &list)
	if len(list.Invitations) != 1 || list.Invitations[0].Status != "accepted" {
		t.Errorf("invitations after acceptance = %+v", list.Invitations)
	}
	e.must(http.StatusConflict, "ada", "DELETE", path+"/"+inv.ID.String(), "", nil)
	// A member of something accepts explicitly, from /me.
	var inv2 orgs.Invitation
	e.must(http.StatusCreated, "zed", "POST", "/api/v1/organisations/"+other.String()+"/invitations", "", map[string]any{
		"email": boPerson.Email, "orgRole": "admin",
	}).json(t, &inv2)
	e.must(http.StatusOK, "bo", "GET", "/api/v1/me", "", nil).json(t, &me)
	if len(me.Invitations) != 1 || me.Invitations[0].OrgName != "Other" {
		t.Errorf("bo's invitations = %+v", me.Invitations)
	}
	var acc orgs.Acceptance
	e.must(http.StatusOK, "bo", "POST", "/api/v1/me/invitations/"+inv2.ID.String()+"/accept", "", nil).json(t, &acc)
	if acc.OrgRole != "admin" || acc.OrgID != other {
		t.Errorf("acceptance = %+v", acc)
	}
	e.must(http.StatusConflict, "bo", "POST", "/api/v1/me/invitations/"+inv2.ID.String()+"/accept", "", nil)
	// Decline and revoke.
	e.org("cy", "Cy's own") // cy belongs to something: no auto-accept
	var inv3 orgs.Invitation
	e.must(http.StatusCreated, "ada", "POST", path, "", map[string]any{"email": cyPerson.Email, "expiresInDays": 3}).json(t, &inv3)
	e.must(http.StatusNoContent, "cy", "POST", "/api/v1/me/invitations/"+inv3.ID.String()+"/decline", "", nil)
	e.must(http.StatusConflict, "cy", "POST", "/api/v1/me/invitations/"+inv3.ID.String()+"/decline", "", nil)
	var inv4 orgs.Invitation
	e.must(http.StatusCreated, "ada", "POST", path, "", map[string]any{"email": diPerson.Email}).json(t, &inv4)
	e.must(http.StatusOK, "ada", "DELETE", path+"/"+inv4.ID.String(), "", nil)
	e.must(http.StatusOK, "ada", "DELETE", path+"/"+inv4.ID.String(), "", nil)
	e.must(http.StatusBadRequest, "ada", "POST", path, "", map[string]any{"email": "not an address"})
	e.must(http.StatusBadRequest, "ada", "POST", path, "", map[string]any{"email": ePerson.Email, "expiresInDays": 91})
	// A member's address cannot be invited.
	r = e.must(http.StatusConflict, "ada", "POST", path, "", map[string]any{"email": boPerson.Email})
	if !strings.Contains(r.errMsg(), "member") {
		t.Errorf("message = %q", r.errMsg())
	}
}

// A grant whose project was moved away after the invitation is skipped.
func TestInvitationGrantOnAMovedProjectIsSkipped(t *testing.T) {
	e := newEnv(t)
	x := e.org("ada", "X")
	y := e.org("ada", "Y")
	a := e.project("ada", x, "A")
	e.org("bo", boPerson.Name+"'s") // explicit acceptance
	var inv orgs.Invitation
	e.must(http.StatusCreated, "ada", "POST", "/api/v1/organisations/"+x.String()+"/invitations", "", map[string]any{
		"email": boPerson.Email, "grants": []map[string]any{{"projectId": a.ID, "role": "editor"}},
	}).json(t, &inv)
	e.must(http.StatusOK, "ada", "POST", "/api/v1/projects/"+a.ID.String()+"/move", "", map[string]any{"orgId": y})
	var acc orgs.Acceptance
	e.must(http.StatusOK, "bo", "POST", "/api/v1/me/invitations/"+inv.ID.String()+"/accept", "", nil).json(t, &acc)
	if len(acc.Granted) != 0 || len(acc.Skipped) != 1 {
		t.Errorf("acceptance = %+v", acc)
	}
	e.must(http.StatusNotFound, "bo", "GET", "/api/v1/documents", a.ID.String(), nil)
}

// I-18 and the move contract.
func TestMoveProject(t *testing.T) {
	e := newEnv(t)
	x := e.org("ada", "X")
	y := e.org("ada", "Y")
	a := e.project("ada", x, "A")
	bo := e.join("ada", x, "bo", "member")
	e.grant("ada", a.ID, bo, "editor")
	cy := e.join("ada", y, "cy", "admin")
	mvPath := "/api/v1/projects/" + a.ID.String() + "/move"
	var mv orgs.Move
	e.must(http.StatusOK, "ada", "POST", mvPath+"?dryRun=true", "", map[string]any{"orgId": y}).json(t, &mv)
	if !mv.DryRun || len(mv.Missing) != 1 || mv.Missing[0] != bo || len(mv.Gains) != 1 || mv.Gains[0] != cy {
		t.Errorf("dry run = %+v", mv)
	}
	r := e.must(http.StatusConflict, "ada", "POST", mvPath, "", map[string]any{"orgId": y})
	if !strings.Contains(r.errMsg(), "addMissingMembers") {
		t.Errorf("message = %q", r.errMsg())
	}
	// Nothing changed: bo still reaches it, cy does not.
	e.must(http.StatusOK, "bo", "GET", "/api/v1/documents", a.ID.String(), nil)
	e.must(http.StatusNotFound, "cy", "GET", "/api/v1/documents", a.ID.String(), nil)
	e.must(http.StatusOK, "ada", "POST", mvPath, "", map[string]any{"orgId": y, "addMissingMembers": true}).json(t, &mv)
	if len(mv.AddedMembers) != 1 {
		t.Errorf("move = %+v", mv)
	}
	e.must(http.StatusOK, "bo", "GET", "/api/v1/documents", a.ID.String(), nil)
	e.must(http.StatusOK, "cy", "GET", "/api/v1/documents", a.ID.String(), nil)
	var p orgs.Project
	e.must(http.StatusOK, "ada", "GET", "/api/v1/projects/"+a.ID.String(), "", nil).json(t, &p)
	if p.OrgID != y {
		t.Errorf("project org = %s, want %s", p.OrgID, y)
	}
	// Owning one side is not enough.
	z := e.org("cy", "Z")
	e.must(http.StatusForbidden, "cy", "POST", mvPath, "", map[string]any{"orgId": z})
	e.must(http.StatusConflict, "ada", "POST", mvPath, "", map[string]any{"orgId": y})
}

// The legacy project routes act on project members.
func TestLegacyUserAndInvitationRoutes(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", "X")
	a := e.project("ada", org, "A")
	bo := e.join("ada", org, "bo", "member")
	pid := a.ID.String()
	var users struct{ Users []map[string]any }
	e.must(http.StatusOK, "ada", "GET", "/api/v1/users", pid, nil).json(t, &users)
	if len(users.Users) != 1 { // ada, the creator
		t.Errorf("users = %+v", users.Users)
	}
	e.must(http.StatusOK, "ada", "PUT", "/api/v1/users/"+bo.String()+"/role", pid, map[string]string{"role": "developer"})
	e.must(http.StatusOK, "ada", "GET", "/api/v1/users/"+bo.String(), pid, nil)
	e.must(http.StatusOK, "bo", "GET", "/api/v1/api-keys", pid, nil)
	e.must(http.StatusOK, "ada", "POST", "/api/v1/users/"+bo.String()+"/disable", pid, nil)
	e.must(http.StatusForbidden, "bo", "GET", "/api/v1/documents", pid, nil)
	e.must(http.StatusOK, "ada", "POST", "/api/v1/users/"+bo.String()+"/enable", pid, nil)
	e.must(http.StatusNoContent, "ada", "DELETE", "/api/v1/users/"+bo.String(), pid, nil)
	e.must(http.StatusNotFound, "bo", "GET", "/api/v1/documents", pid, nil)
	e.must(http.StatusNotFound, "ada", "GET", "/api/v1/users/"+bo.String(), pid, nil)
	zed := e.person("zed")
	e.must(http.StatusNotFound, "ada", "PUT", "/api/v1/users/"+zed.String()+"/role", pid, map[string]string{"role": "viewer"})

	var inv map[string]any
	e.must(http.StatusCreated, "ada", "POST", "/api/v1/invitations", pid, map[string]any{"email": cyPerson.Email, "role": "publisher"}).json(t, &inv)
	if inv["role"] != "publisher" || inv["status"] != "pending" {
		t.Errorf("legacy invitation = %+v", inv)
	}
	e.must(http.StatusConflict, "ada", "POST", "/api/v1/invitations", pid, map[string]any{"email": cyPerson.Email, "role": "viewer"})
	var invs struct{ Invitations []map[string]any }
	e.must(http.StatusOK, "ada", "GET", "/api/v1/invitations", pid, nil).json(t, &invs)
	if len(invs.Invitations) != 1 {
		t.Errorf("legacy invitations = %+v", invs.Invitations)
	}
	e.must(http.StatusOK, "ada", "DELETE", "/api/v1/invitations/"+inv["id"].(string), pid, nil)
	e.must(http.StatusNotFound, "ada", "DELETE", "/api/v1/invitations/"+uuid.NewString(), pid, nil)
}

// Malformed input to the person routes.
func TestPersonRoutesRefuseBadInput(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", "X")
	e.must(http.StatusNotFound, "ada", "GET", "/api/v1/organisations/not-a-uuid", "", nil)
	e.must(http.StatusBadRequest, "ada", "POST", "/api/v1/organisations/"+org.String()+"/members", "", map[string]any{"personId": uuid.New(), "role": "boss"})
	e.must(http.StatusBadRequest, "ada", "PATCH", "/api/v1/organisations/"+org.String(), "", map[string]any{"unknown": 1})
	e.must(http.StatusBadRequest, "ada", "PATCH", "/api/v1/organisations/"+org.String(), "", map[string]any{"name": strings.Repeat("x", 101)})
	e.must(http.StatusNotFound, "ada", "PUT", "/api/v1/organisations/"+org.String()+"/members/"+uuid.NewString(), "", map[string]any{"role": "member"})
	e.must(http.StatusUnauthorized, "", "GET", "/api/v1/me", "", nil)
}
