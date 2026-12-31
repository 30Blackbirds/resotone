//go:build integration

package orgs_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/orgs"
)

// An organisation's list (US-R348): what happened to its people and projects,
// for its owners and admins. What is in a project is not in it.
func TestReadingAnOrganisationsActivity(t *testing.T) {
	e := newEnv(t)
	org, other := e.org("ada", label.Name), e.org("zed", festival.Name)
	bo, cy, eve := e.join("ada", org, "bo", "admin"), e.join("ada", org, "cy", "member"), e.join("ada", org, "eve", "member")
	kept, binned, purged, moved := e.project("ada", org, "Kept"), e.project("bo", org, "Binned"), e.project("ada", org, "Purged"), e.project("ada", org, "Moved")
	second := e.org("ada", agency.Name)
	e.must(http.StatusOK, "ada", "POST", "/api/v1/projects/"+moved.ID.String()+"/move", "", body("orgId", second.String()))
	for _, p := range []orgs.Project{binned, purged} {
		e.must(http.StatusNoContent, "ada", "DELETE", "/api/v1/projects/"+p.ID.String()+"?confirm="+p.Slug, "", nil)
	}
	if _, err := e.store.OperatorPurgeProject(e.ctx, purged.ID); err != nil {
		t.Fatal(err)
	}
	e.record(org, kept.ID, activity.TagCreated.In(kept.ID, uuid.New(), "tag", activity.None{}))
	e.must(http.StatusOK, "ada", "DELETE", "/api/v1/organisations/"+org.String()+"/members/"+cy.String(), "", nil)

	for _, role := range []string{"admin", "member"} {
		e.must(http.StatusOK, "ada", "PUT", "/api/v1/organisations/"+org.String()+"/members/"+eve.String(), "", body("role", role))
	}

	path := "/api/v1/organisations/" + org.String() + "/activity"
	read := func(as, query string) (out activity.Answer) {
		t.Helper()
		e.must(http.StatusOK, as, "GET", path+"?"+query, "", nil).json(t, &out)
		return out
	}
	lines := func(a activity.Answer) string {
		var out []string
		for i := range a.Entries {
			v := &a.Entries[i]
			line := v.Action + " " + v.Target.Title
			if !v.Target.Exists {
				line += " (gone)"
			}
			out = append(out, line)
		}
		return strings.Join(out, ", ")
	}
	const projects = "project.purged Purged (gone), project.deleted Purged (gone), project.deleted Binned (gone), project.moved Moved (gone), " +
		"project.created Moved (gone), project.created Purged (gone), project.created Binned (gone), project.created Kept"
	for _, as := range []string{"ada", "bo"} {
		if got := lines(read(as, "kind=projects")); got != projects {
			t.Errorf("%s: projects = %s", as, got)
		}
		if got := lines(read(as, "kind=organisation")); got != "organisation.created "+label.Name {
			t.Errorf("%s: organisation = %s", as, got)
		}
	}
	if got := lines(read("ada", "kind=projects&member="+bo.String())); got != "project.created Binned (gone)" {
		t.Errorf("by bo = %s", got)
	}
	people := read("ada", "kind=people")
	for i := range people.Entries {
		v := &people.Entries[i]
		wantName := map[uuid.UUID]bool{bo: true, eve: true}[v.Target.ID]
		if (v.Target.Title != "") != wantName || v.Target.Exists != wantName || v.Actor.Person == nil {
			t.Errorf("%s: %+v by %+v", v.Action, v.Target, v.Actor)
		}
	}
	if len(people.Entries) != 3 {
		t.Errorf("people = %s", lines(people))
	}
	all := string(e.must(http.StatusOK, "ada", "GET", path, "", nil).body)
	if strings.Contains(all, "@") || strings.Contains(all, "tag.created") || strings.Contains(all, other.String()) || strings.Contains(all, second.String()) {
		t.Errorf("the list has an address, a project's entry or another organisation: %s", all)
	}

	// Nobody else gets it: a member, who left, a stranger, a key.
	for as, want := range map[string]int{"eve": 403, "cy": 404, "zed": 404, "": 401, e.key(kept.ID): 403} {
		if r := e.call(as, "GET", path, "", nil); r.code != want {
			t.Errorf("%q = %d %s, want %d", as, r.code, r.body, want)
		}
	}
	// The scope of one organisation reads no other, whatever is asked.
	if err := pgx.BeginFunc(e.ctx, e.app, func(tx pgx.Tx) error {
		if _, err := tx.Exec(e.ctx, `select set_config('app.org_id', $1, true)`, other.String()); err != nil {
			return err
		}
		p, err := activity.Read(e.ctx, tx, activity.Query{Place: activity.OfOrganisation(org)})
		if len(p.Rows) != 0 {
			t.Errorf("read in another scope: %+v", p.Rows)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	// In the bin it answers as its other routes do.
	e.exec(`update resonans_app.organisations set deleted_at = now() where id = $1`, org)
	if r := e.call("ada", "GET", path, "", nil); r.code != http.StatusNotFound {
		t.Errorf("a deleted organisation = %d", r.code)
	}
}

// Who was invited is not told, and who invited them is, while they are a member
// (US-R348).
func TestAnInvitationInAnOrganisationsActivity(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", label.Name)
	bo := e.join("ada", org, "bo", "admin")
	e.org("di", agency.Name)
	path := "/api/v1/organisations/" + org.String()
	var in orgs.Invitation
	e.must(http.StatusCreated, "bo", "POST", path+"/invitations", "", body("email", diPerson.Email, "orgRole", "member")).json(t, &in)
	e.must(http.StatusNoContent, "di", "POST", "/api/v1/me/invitations/"+in.ID.String()+"/decline", "", nil)
	read := func(want string) {
		t.Helper()
		r := e.must(http.StatusOK, "ada", "GET", path+"/activity?kind=people", "", nil)
		var a activity.Answer
		r.json(t, &a)
		if len(a.Entries) < 2 || strings.Contains(string(r.body), "@") || strings.Contains(string(r.body), diPerson.Name) {
			t.Fatalf("activity = %s", r.body)
		}
		for _, v := range a.Entries[len(a.Entries)-2:] {
			if v.Target.Inviter != want || v.Target.Title != "" {
				t.Errorf("%s = %+v by %+v, want the inviter %q", v.Action, v.Target, v.Actor.Person, want)
			}
		}
		if declined := a.Entries[len(a.Entries)-2]; declined.Action != activity.InvitationDeclined.Name() || declined.Actor.Person != nil {
			t.Errorf("declined = %+v", declined)
		}
	}
	read(boPerson.Name)
	e.must(http.StatusOK, "ada", "DELETE", path+"/members/"+bo.String(), "", nil)
	read("")
}
