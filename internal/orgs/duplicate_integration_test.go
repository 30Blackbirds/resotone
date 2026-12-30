//go:build integration

package orgs_test

import (
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/components"
	"github.com/30blackbirds/resotone/internal/duplicate"
	"github.com/30blackbirds/resotone/internal/httpapi"
	"github.com/30blackbirds/resotone/internal/jobs"
	"github.com/30blackbirds/resotone/internal/lists"
	"github.com/30blackbirds/resotone/internal/media"
	"github.com/30blackbirds/resotone/internal/orgs"
	"github.com/30blackbirds/resotone/internal/testfake"
)

// What a copy holds is tested in internal/duplicate. Here: who starts one, and
// what is refused until it is ready.

func (e *env) copyRunner() *jobs.Runner {
	c := &duplicate.Copier{
		Pool: e.app, Jobs: e.store.Jobs, Files: media.NewMemoryBackend(), Log: slog.New(slog.DiscardHandler),
		Model: duplicate.Model{Components: components.NewPostgresStore(e.app), Lists: lists.NewPostgresStore(e.app)},
	}
	return &jobs.Runner{Store: e.store.Jobs, Log: c.Log, Handlers: map[jobs.Kind]jobs.Handler{
		jobs.KindCopy: {Run: c.Run, Finish: e.store.FinishCopy, Undo: e.store.UndoCopy},
	}}
}

func duplicates(p orgs.Project) string { return "/api/v1/projects/" + p.ID.String() + "/duplicates" }

func (e *env) duplicate(want int, sub string, p orgs.Project, body map[string]any) (orgs.Project, resp) {
	e.t.Helper()
	r := e.must(want, sub, "POST", duplicates(p), "", body)
	var out orgs.Project
	r.json(e.t, &out)
	return out, r
}

// US-R319: Admin in the project and allowed to create projects; one without
// the other is not enough, and a key never is.
func TestWhoMayDuplicateAProject(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", acme.Name)
	site := e.project("ada", org, festival.Name)
	body := map[string]any{"name": studio.Name}
	bo := e.join("ada", org, "bo", "member")
	for _, role := range []string{"viewer", "reviewer", "editor", "publisher", "developer", "admin"} {
		e.grant("ada", site.ID, bo, role)
		e.duplicate(http.StatusForbidden, "bo", site, body)
		e.must(http.StatusForbidden, "bo", "GET", duplicates(site), "", nil)
	}
	e.org("zed", agency.Name)
	e.duplicate(http.StatusNotFound, "zed", site, body)
	e.must(http.StatusNotFound, "zed", "GET", duplicates(site), "", nil)
	var key struct {
		Key string `json:"key"`
	}
	e.must(http.StatusCreated, "ada", "POST", "/api/v1/api-keys", site.ID.String(), map[string]string{"name": "ci", "role": "publisher"}).json(t, &key)
	e.duplicate(http.StatusForbidden, key.Key, site, body)
	e.must(http.StatusForbidden, key.Key, "GET", duplicates(site), "", nil)
	if n := e.count(`projects where org_id = $1`, org); n != 1 {
		t.Fatalf("%d projects", n)
	}

	// An admin of the organisation is Admin of its projects.
	cy := e.join("ada", org, "cy", "admin")
	made, _ := e.duplicate(http.StatusAccepted, "cy", site, body)
	if made.OrgID != org || made.Role != "admin" || made.Via != orgs.ViaDirect || made.Copying == nil || made.Copying.From != site.ID {
		t.Errorf("the new project = %+v", made)
	}
	if n := e.count(`project_members where project_id = $1`, made.ID); n != 1 || e.count(`project_members where project_id = $1 and person_id = $2 and role = 'admin'`, made.ID, cy) != 1 {
		t.Errorf("%d members, want the one who asked", n)
	}
	// Another Admin sees that one runs, and not whose.
	var got orgs.Duplicates
	e.must(http.StatusOK, "ada", "GET", duplicates(site), "", nil).json(t, &got)
	if !got.Running || got.Duplicate != nil || !got.ContentAvailable {
		t.Errorf("another Admin sees %+v", got)
	}
	if _, r := e.duplicate(http.StatusConflict, "ada", site, map[string]any{"name": agency.Name}); r.refusal() != "project_duplicating" {
		t.Errorf("a second one: %s", r.body)
	}
	if n := e.count(`projects where org_id = $1`, org); n != 2 {
		t.Errorf("a refused copy left a project: %d", n)
	}
}

// The name need not be unique, the address must be, and the limits hold.
func TestWhatADuplicateMayBeCalled(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", acme.Name)
	site := e.project("ada", org, festival.Name)
	for code, body := range map[string]map[string]any{
		"":              {"name": " "},
		"address_taken": {"name": studio.Name, "slug": site.Slug},
	} {
		want := http.StatusConflict
		if code == "" {
			want = http.StatusBadRequest
		}
		if _, r := e.duplicate(want, "ada", site, body); r.refusal() != code {
			t.Errorf("%v: %s", body, r.body)
		}
	}
	e.duplicate(http.StatusBadRequest, "ada", site, map[string]any{"name": studio.Name, "slug": "?"})
	e.duplicate(http.StatusBadRequest, "ada", site, map[string]any{"name": studio.Name, "members": true})
	same, _ := e.duplicate(http.StatusAccepted, "ada", site, map[string]any{"name": festival.Name})
	if same.Name != festival.Name || same.Slug == site.Slug {
		t.Errorf("the same name = %+v", same)
	}
	e.store.Caps.ProjectsPerOrg = 2
	if _, r := e.duplicate(http.StatusConflict, "ada", site, map[string]any{"name": studio.Name}); r.refusal() != "too_many_projects" {
		t.Errorf("past the limit: %s", r.body)
	}
	e.store.CopyContent = false
	e.store.Caps = orgs.DefaultCaps
	if r := e.must(http.StatusNotImplemented, "ada", "POST", duplicates(site), "", map[string]any{"name": studio.Name, "content": true}); r.refusal() != "content_unavailable" {
		t.Errorf("content the storage cannot read back: %s", r.body)
	}
	e.store.Single = site.ID
	e.duplicate(http.StatusConflict, "ada", site, map[string]any{"name": studio.Name})
	e.store.Single, e.store.Jobs = uuid.Nil, nil
	e.must(http.StatusNotImplemented, "ada", "POST", duplicates(site), "", map[string]any{"name": studio.Name})
	e.must(http.StatusNotImplemented, "ada", "GET", duplicates(site), "", nil)
}

// Until it is ready the new project shows how far it is, and nothing else of
// it can be opened, changed or fetched.
func TestAProjectIsClosedWhileItIsCopied(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", acme.Name)
	site := e.project("ada", org, festival.Name)
	made, _ := e.duplicate(http.StatusAccepted, "ada", site, map[string]any{"name": studio.Name})
	if _, err := e.admin.Exec(e.ctx, `update resonans_app.project_jobs set total = 4, done = 1 where target_id = $1`, made.ID); err != nil {
		t.Fatal(err)
	}
	at := "/api/v1/projects/" + made.ID.String()

	halfway := func(where string, p orgs.Project) {
		t.Helper()
		if p.Copying == nil || p.Copying.From != site.ID || p.Copying.Percent != 25 {
			t.Errorf("%s: %+v", where, p.Copying)
		}
	}
	var one orgs.Project
	e.must(http.StatusOK, "ada", "GET", at, "", nil).json(t, &one)
	halfway("itself", one)
	var listed struct {
		Projects []orgs.Project `json:"projects"`
	}
	e.must(http.StatusOK, "ada", "GET", "/api/v1/organisations/"+org.String()+"/projects?summary=1", "", nil).json(t, &listed)
	found := 0
	mine := e.me("ada").Orgs[0].Projects
	for _, p := range append(listed.Projects, mine...) {
		if p.ID == made.ID {
			found++
			halfway("a list", p)
			if p.Summary != nil {
				t.Errorf("a summary of a project that is not ready: %+v", p.Summary)
			}
		} else if p.Copying != nil {
			t.Errorf("%s is said to be copied into", p.Name)
		}
	}
	if found != 2 {
		t.Errorf("it is in %d lists, want 2", found)
	}

	bo := e.join("ada", org, "bo", "member")
	fill := strings.NewReplacer("{projectId}", made.ID.String(), "{personId}", bo.String(), "{id}", uuid.NewString())
	bodies := map[string]any{
		"PATCH /api/v1/projects/{projectId}":                  map[string]any{"name": acme.Name},
		"POST /api/v1/projects/{projectId}/move":              map[string]any{"orgId": e.org("ada", agency.Name)},
		"POST /api/v1/projects/{projectId}/duplicates":        map[string]any{"name": acme.Name},
		"PUT /api/v1/projects/{projectId}/members/{personId}": map[string]any{"role": "viewer"},
	}
	refused := 0
	for _, rt := range (&httpapi.Handlers{}).PersonRoutes() {
		method, path, _ := strings.Cut(rt.Pattern, " ")
		if !strings.Contains(path, "{projectId}") || rt.Pattern == "GET /api/v1/projects/{projectId}" {
			continue
		}
		path = fill.Replace(path)
		if rt.Pattern == "DELETE /api/v1/projects/{projectId}" {
			path += "?confirm=" + made.Slug
		}
		r := e.call("ada", method, path, "", bodies[rt.Pattern])
		if r.code != http.StatusConflict || r.refusal() != "project_copying" {
			t.Errorf("%s = %d %s", rt.Pattern, r.code, r.body)
		}
		refused++
	}
	for _, rt := range (&httpapi.Handlers{}).Routes() {
		method, path, _ := strings.Cut(rt.Pattern, " ")
		r := e.call("ada", method, fill.Replace(path), made.ID.String(), nil)
		if rt.MinRole != auth.RoleNone && (r.code != http.StatusConflict || r.refusal() != "project_copying") {
			t.Errorf("%s = %d %s", rt.Pattern, r.code, r.body)
		}
		refused++
	}
	if refused < 100 {
		t.Errorf("only %d routes were tried", refused)
	}
	if closed, err := e.store.Closed(e.ctx, made.ID); err != nil || !closed {
		t.Errorf("delivery sees it as open: %v, %v", closed, err)
	}
	e.must(http.StatusConflict, "ada", "POST", "/api/v1/organisations/"+org.String()+"/projects", "", map[string]any{"name": acme.Name, "componentsFrom": made.ID})
	if _, err := e.store.OperatorPurgeProject(e.ctx, made.ID); orgs.Code(err) != "project_copying" {
		t.Errorf("the operator's purge: %v", err)
	}
	if _, err := e.store.OperatorRestoreProject(e.ctx, made.ID); orgs.Code(err) != "project_copying" {
		t.Errorf("the operator's restore: %v", err)
	}

	if !e.copyRunner().RunNext(e.ctx) {
		t.Fatal("nothing was copied")
	}
	var ready orgs.Project
	e.must(http.StatusOK, "ada", "GET", at, "", nil).json(t, &ready)
	if ready.Copying != nil {
		t.Errorf("ready = %+v", ready)
	}
	e.must(http.StatusOK, "ada", "GET", "/api/v1/documents", made.ID.String(), nil)
	if closed, _ := e.store.Closed(e.ctx, made.ID); closed {
		t.Error("it is still closed to delivery")
	}
	var got orgs.Duplicates
	e.must(http.StatusOK, "ada", "GET", duplicates(site), "", nil).json(t, &got)
	if got.Running || got.Duplicate == nil || got.Duplicate.State != "done" || got.Duplicate.ProjectID != made.ID {
		t.Errorf("after = %+v, %+v", got, got.Duplicate)
	}
}

// The project that is copied stays until the copy is done, and is not kept for
// ever by a copy whose server died: that one goes with it.
func TestDeletingAProjectThatIsDuplicated(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", acme.Name)
	site := e.project("ada", org, festival.Name)
	made, _ := e.duplicate(http.StatusAccepted, "ada", site, map[string]any{"name": studio.Name})
	remove := func(want int) resp {
		return e.must(want, "ada", "DELETE", "/api/v1/projects/"+site.ID.String()+"?confirm="+site.Slug, "", nil)
	}
	if r := remove(http.StatusConflict); r.refusal() != "project_duplicating" {
		t.Errorf("while it is copied: %s", r.body)
	}
	if _, err := e.admin.Exec(e.ctx, `update resonans_app.project_jobs set state = 'running', claim = gen_random_uuid(), lease_until = $2 where target_id = $1`,
		made.ID, time.Now().Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	remove(http.StatusNoContent)
	e.must(http.StatusNotFound, "ada", "GET", "/api/v1/projects/"+made.ID.String(), "", nil)
	for id, n := range map[uuid.UUID]int{site.ID: 1, made.ID: 0} {
		if got := e.count(`projects where id = $1`, id); got != n {
			t.Errorf("project %s: %d rows, want %d", id, got, n)
		}
	}
	if n := e.count(`projects where id = $1 and deleted_at is not null`, site.ID); n != 1 {
		t.Error("the project was not deleted")
	}
	if e.copyRunner().RunNext(e.ctx) {
		t.Error("the copy was taken up again")
	}
	// Its address is free again.
	e.create(http.StatusCreated, "ada", org, map[string]any{"name": testfake.Band(3).Name, "slug": made.Slug})
}

// An invitation sent earlier gives no role in it either.
func TestAnInvitationSkipsAProjectThatIsCopied(t *testing.T) {
	e := newEnv(t)
	org := e.org("ada", acme.Name)
	site := e.project("ada", org, festival.Name)
	inv := e.inviteTo("ada", org, boPerson.Email, "member", grantOf(site, "editor"))
	if _, err := e.admin.Exec(e.ctx, `update resonans_app.projects set copying_from = gen_random_uuid() where id = $1`, site.ID); err != nil {
		t.Fatal(err)
	}
	e.ver.set("bo", identity{email: boPerson.Email, verified: true})
	e.me("bo")
	if n := e.count(`project_members where project_id = $1`, site.ID); n != 1 {
		t.Errorf("%d members after invitation %s", n, inv.ID)
	}
	e.must(http.StatusBadRequest, "ada", "POST", invitationsPath(org), "",
		map[string]any{"email": lastPerson.Email, "orgRole": "member", "grants": []any{grantOf(site, "viewer")}})
}
