//go:build integration

package orgs_test

import (
	"context"
	"net/http"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/orgs"
	"github.com/30blackbirds/resotone/internal/testfake"
)

var siteHost = testfake.Organisation(2).Hostname

func (e *env) create(want int, sub string, org uuid.UUID, body map[string]any) (orgs.Project, resp) {
	e.t.Helper()
	r := e.must(want, sub, "POST", "/api/v1/organisations/"+org.String()+"/projects", "", body)
	var p orgs.Project
	if want == http.StatusCreated {
		r.json(e.t, &p)
	}
	return p, r
}

// US-R043: the site URL becomes the preview URL and the locales the project's
// languages, in the same transaction; what is not valid creates nothing.
func TestCreateAProjectWithItsSite(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", acme.Name)
	p, _ := e.create(http.StatusCreated, "ada", org, map[string]any{
		"name": testfake.Band(0).Name, "siteUrl": siteHost, "locales": []string{"da", "en", "da"},
	})
	var preview struct{ PreviewURL string }
	e.must(http.StatusOK, "ada", "GET", "/api/v1/settings/preview", p.ID.String(), nil).json(t, &preview)
	if want := "https://" + siteHost + "/preview/{type}/{slug}?token={token}&locale={locale}"; preview.PreviewURL != want {
		t.Errorf("preview URL = %q, want %q", preview.PreviewURL, want)
	}
	var locales struct{ Locales []string }
	e.must(http.StatusOK, "ada", "GET", "/api/v1/settings/locales", p.ID.String(), nil).json(t, &locales)
	if !reflect.DeepEqual(locales.Locales, []string{"da", "en"}) {
		t.Errorf("locales = %q", locales.Locales)
	}
	// Another project of the organisation has none of it.
	q := e.project("ada", org, "Other")
	e.must(http.StatusOK, "ada", "GET", "/api/v1/settings/preview", q.ID.String(), nil).json(t, &preview)
	if preview.PreviewURL != "" {
		t.Errorf("the other project's preview URL = %q", preview.PreviewURL)
	}
	// US-R314: every new project starts with 50 MB and alt text required, also
	// one the operator makes.
	op := uuid.New()
	if _, _, err := e.store.OperatorCreateProject(e.ctx, org, op, "Operator's", ""); err != nil {
		t.Fatal(err)
	}
	for _, id := range []uuid.UUID{p.ID, q.ID, op} {
		if n := e.count(`tenant_settings where tenant_id = $1 and max_upload_bytes = 52428800 and require_alt`, id); n != 1 {
			t.Errorf("project %s does not have a new project's rules for files", id)
		}
	}

	before := e.count(`projects where org_id = $1`, org)
	for _, c := range []struct {
		body map[string]any
		code string
		want int
	}{
		{map[string]any{"name": "X", "siteUrl": "ftp://" + siteHost}, "invalid_site_url", http.StatusBadRequest},
		{map[string]any{"name": "X", "locales": []string{"Danish"}}, "invalid_locales", http.StatusBadRequest},
		// AC-5: only the operator can say which id a project has.
		{map[string]any{"name": "X", "id": uuid.New()}, "", http.StatusBadRequest},
		{map[string]any{"name": "X", "componentsFrom": uuid.New()}, "source_not_found", http.StatusConflict},
	} {
		if _, r := e.create(c.want, "ada", org, c.body); r.refusal() != c.code {
			t.Errorf("%v = %s, want code %q", c.body, r.body, c.code)
		}
	}
	if n := e.count(`projects where org_id = $1`, org); n != before {
		t.Errorf("a refused create left %d projects, want %d", n, before)
	}
}

// US-R043: the components come from a project the caller can open, and from no
// other; such a project gets them in place of the starter components.
func TestCreateAProjectFromAnother(t *testing.T) {
	e := newEnv(t)
	type copied struct{ from, to uuid.UUID }
	var copies []copied
	var started []uuid.UUID
	e.store.CopyModel = func(_ context.Context, from, to uuid.UUID) error {
		copies = append(copies, copied{from, to})
		return nil
	}
	e.store.Starter = func(_ context.Context, p uuid.UUID) error {
		started = append(started, p)
		return nil
	}
	org := e.org("ada", acme.Name)
	source := e.project("ada", org, "Source")
	started = nil
	p, _ := e.create(http.StatusCreated, "ada", org, map[string]any{"name": "Copy", "componentsFrom": source.ID})
	if len(copies) != 1 || copies[0] != (copied{source.ID, p.ID}) || len(started) != 0 {
		t.Errorf("copies = %v, started = %v", copies, started)
	}

	// Bo owns an organisation and has no role in Ada's project: to Bo it does
	// not exist. The same goes for a deleted one.
	bos := e.org("bo", agency.Name)
	_, r := e.create(http.StatusConflict, "bo", bos, map[string]any{"name": "Theft", "componentsFrom": source.ID})
	_, unknown := e.create(http.StatusConflict, "bo", bos, map[string]any{"name": "Theft", "componentsFrom": uuid.New()})
	if string(r.body) != string(unknown.body) {
		t.Errorf("a project out of reach answers %s, one that does not exist %s", r.body, unknown.body)
	}
	e.must(http.StatusNoContent, "ada", "DELETE", projectPath(source)+"?confirm="+source.Slug, "", nil)
	e.create(http.StatusConflict, "ada", org, map[string]any{"name": "Late", "componentsFrom": source.ID})
	if len(copies) != 1 {
		t.Errorf("a refused create copied components: %v", copies)
	}
}

// US-R043: an admin of a deleted organisation is told so; a member still may
// not create, and to anyone else it does not exist.
func TestADeletedOrganisationTakesNoNewProject(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", acme.Name)
	e.join("ada", org, "bo", "member")
	e.person("zed")
	e.must(http.StatusNoContent, "ada", "DELETE", "/api/v1/organisations/"+org.String()+"?confirm="+acmeSlug, "", nil)
	body := map[string]any{"name": "Late"}
	if _, r := e.create(http.StatusConflict, "ada", org, body); r.refusal() != "organisation_deleted" {
		t.Errorf("owner: %s", r.body)
	}
	e.create(http.StatusForbidden, "bo", org, body)
	e.create(http.StatusNotFound, "zed", org, body)
	if n := e.count(`projects where org_id = $1`, org); n != 0 {
		t.Errorf("%d projects in the deleted organisation", n)
	}
}

// US-R040: the cards' numbers, each from its own project, and only for the
// projects the caller can open.
func TestProjectSummaries(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", acme.Name)
	a, _ := e.create(http.StatusCreated, "ada", org, map[string]any{"name": "A", "siteUrl": siteHost, "locales": []string{"da", "en"}})
	b := e.project("ada", org, "B")
	insert := func(project uuid.UUID, slug, updated string, deleted bool) uuid.UUID {
		t.Helper()
		var id uuid.UUID
		if err := e.admin.QueryRow(e.ctx, `insert into resonans_app.documents (tenant_id, type, slug, title, updated_at, deleted_at)
			values ($1, 'page', $2, 'x', $3::timestamptz, case when $4 then now() end) returning id`, project, slug, updated, deleted).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	insert(a.ID, "one", "2098-01-01", false)
	two := insert(a.ID, "two", "2097-01-01", false)
	insert(a.ID, "binned", "2099-06-01", true)

	list := func(sub, query string) map[string]*orgs.ProjectSummary {
		t.Helper()
		var out struct{ Projects []orgs.Project }
		e.must(http.StatusOK, sub, "GET", "/api/v1/organisations/"+org.String()+"/projects"+query, "", nil).json(t, &out)
		m := map[string]*orgs.ProjectSummary{}
		for _, p := range out.Projects {
			m[p.Name] = p.Summary
		}
		return m
	}
	got := list("ada", "?summary=1")
	if s := got["A"]; s == nil || s.Documents != 2 || s.Domain != siteHost || !reflect.DeepEqual(s.Locales, []string{"da", "en"}) || s.UpdatedAt.Year() != 2098 {
		t.Errorf("A = %+v", s)
	}
	if s := got["B"]; s == nil || s.Documents != 0 || s.Domain != "" || s.Locales == nil || len(s.Locales) != 0 || time.Since(s.UpdatedAt) > time.Hour {
		t.Errorf("B = %+v", s)
	}
	// A saved draft is a change too.
	if _, err := e.admin.Exec(e.ctx, `insert into resonans_app.document_drafts (document_id, tenant_id, slug, title, body, updated_at)
		values ($1, $2, 'two', 'x', '{}', '2099-01-01')`, two, a.ID); err != nil {
		t.Fatal(err)
	}
	if s := list("ada", "?summary=1")["A"]; s.UpdatedAt.Year() != 2099 {
		t.Errorf("after a draft, A was updated %s", s.UpdatedAt)
	}
	if s := list("ada", "")["A"]; s != nil {
		t.Errorf("a summary nobody asked for: %+v", s)
	}
	// Bo has a role in B only.
	e.grant("ada", b.ID, e.join("ada", org, "bo", "member"), "viewer")
	if got := list("bo", "?summary=1"); len(got) != 1 || got["B"] == nil {
		t.Errorf("a member's list = %v, want B alone", got)
	}
}

// US-R046: a person who left the organisation while the project was deleted
// has no role in it when it comes back.
func TestARestoreDoesNotBringPeopleBack(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", acme.Name)
	site := e.project("ada", org, "Site")
	bo, cy := e.join("ada", org, "bo", "member"), e.join("ada", org, "cy", "member")
	e.grant("ada", site.ID, bo, "editor")
	e.grant("ada", site.ID, cy, "editor")
	e.must(http.StatusNoContent, "ada", "DELETE", projectPath(site)+"?confirm="+site.Slug, "", nil)
	if r := e.call("ada", "DELETE", "/api/v1/organisations/"+org.String()+"/members/"+bo.String(), "", nil); r.code >= 300 {
		t.Fatalf("remove = %d %s", r.code, r.body)
	}
	e.must(http.StatusOK, "ada", "POST", projectPath(site)+"/restore", "", nil)
	e.must(http.StatusNotFound, "bo", "GET", "/api/v1/documents", site.ID.String(), nil)
	e.must(http.StatusOK, "cy", "GET", "/api/v1/documents", site.ID.String(), nil)
	// Nor when they join the organisation again.
	e.join("ada", org, "bo", "member")
	e.must(http.StatusNotFound, "bo", "GET", "/api/v1/documents", site.ID.String(), nil)
}

// US-R024 AC-3: the operator's list holds the deleted organisations, the
// latest first, and not a live one.
func TestOperatorListsDeletedOrganisations(t *testing.T) {
	e := newEnv(t)
	list := func(want ...uuid.UUID) {
		t.Helper()
		os, err := e.store.OperatorDeletedOrganisations(e.ctx)
		if err != nil {
			t.Fatal(err)
		}
		var got []uuid.UUID
		for _, o := range os {
			got = append(got, o.ID)
			if o.DeletedAt == nil || o.Slug != e.slugOf(o.ID) || o.Name == "" {
				t.Errorf("deleted organisation = %+v", o)
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("deleted = %v, want %v", got, want)
		}
	}
	first, second := e.org("ada", acme.Name), e.org("ada", agency.Name)
	e.org("ada", testfake.Organisation(2).Name)
	list()
	for _, o := range []uuid.UUID{first, second} {
		e.must(http.StatusNoContent, "ada", "DELETE", orgPath(o)+"?confirm="+e.slugOf(o), "", nil)
	}
	list(second, first)
	if _, err := e.store.OperatorRestoreOrg(e.ctx, second); err != nil {
		t.Fatal(err)
	}
	list(first)
}

// US-R046: what the operator's list of deleted projects holds.
func TestOperatorListsDeletedProjects(t *testing.T) {
	e := newEnv(t)
	x, y := e.org("ada", acme.Name), e.org("ada", agency.Name)
	first, second := e.project("ada", x, "First"), e.project("ada", y, "Second")
	e.project("ada", x, "Live")
	for _, p := range []orgs.Project{first, second} {
		e.must(http.StatusNoContent, "ada", "DELETE", projectPath(p)+"?confirm="+p.Slug, "", nil)
	}
	for _, c := range []struct {
		org  uuid.UUID
		want []uuid.UUID
	}{{uuid.Nil, []uuid.UUID{second.ID, first.ID}}, {x, []uuid.UUID{first.ID}}, {uuid.New(), nil}} {
		ps, err := e.store.OperatorDeletedProjects(e.ctx, c.org)
		if err != nil {
			t.Fatal(err)
		}
		var got []uuid.UUID
		for _, p := range ps {
			got = append(got, p.ID)
			if p.DeletedAt == nil || p.Org != e.slugOf(p.OrgID) || p.Name == "" {
				t.Errorf("deleted project = %+v", p)
			}
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("deleted in %s = %v, want %v", c.org, got, c.want)
		}
	}
}

// US-R048: a project's last explicit admin can be demoted and removed, since
// the organisation's owner always reaches the project.
func TestTheLastProjectAdminMayGo(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", acme.Name)
	site := e.project("ada", org, "Site")
	bo := e.join("ada", org, "bo", "member")
	ada := e.person("ada")
	admins := func(want int) {
		t.Helper()
		if n := e.count(`project_members where project_id = $1 and role = 'admin'`, site.ID); n != want {
			t.Fatalf("explicit admins = %d, want %d", n, want)
		}
	}
	member := func(id uuid.UUID) string { return projectPath(site) + "/members/" + id.String() }
	e.grant("ada", site.ID, bo, "admin")
	e.must(http.StatusNoContent, "ada", "DELETE", member(ada), "", nil)
	admins(1)
	e.grant("ada", site.ID, bo, "editor")
	admins(0)
	e.grant("ada", site.ID, bo, "admin")
	e.must(http.StatusNoContent, "bo", "DELETE", projectPath(site)+"/members/me", "", nil)
	admins(0)
	e.must(http.StatusOK, "ada", "GET", "/api/v1/users", site.ID.String(), nil)
}

// US-R051: a membership says who changed it last, also through the older
// user routes.
func TestTheUserRoutesRecordWhoChangedARole(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", acme.Name)
	site := e.project("ada", org, "Site")
	bo, cy := e.join("ada", org, "bo", "admin"), e.join("ada", org, "cy", "member")
	ada := e.person("ada")
	wrote := func(when string, created, updated uuid.UUID) {
		t.Helper()
		var c, u *uuid.UUID
		if err := e.admin.QueryRow(e.ctx, `select created_by, updated_by from resonans_app.project_members where project_id = $1 and person_id = $2`,
			site.ID, cy).Scan(&c, &u); err != nil {
			t.Fatal(err)
		}
		if c == nil || u == nil || *c != created || *u != updated {
			t.Errorf("%s: created by %v, updated by %v; want %s, %s", when, c, u, created, updated)
		}
	}
	user := "/api/v1/users/" + cy.String()
	e.must(http.StatusOK, "ada", "PUT", user+"/role", site.ID.String(), map[string]string{"role": "viewer"})
	wrote("given", ada, ada)
	e.must(http.StatusOK, "bo", "PUT", user+"/role", site.ID.String(), map[string]string{"role": "editor"})
	wrote("changed", ada, bo)
	e.must(http.StatusOK, "ada", "POST", user+"/disable", site.ID.String(), nil)
	wrote("disabled", ada, ada)
	e.must(http.StatusOK, "bo", "POST", user+"/enable", site.ID.String(), nil)
	wrote("enabled", ada, bo)
}
