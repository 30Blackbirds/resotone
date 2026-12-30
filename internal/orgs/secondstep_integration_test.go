//go:build integration

package orgs_test

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/httpapi"
	"github.com/30blackbirds/resotone/internal/orgs"
	"github.com/30blackbirds/resotone/internal/secret"
	"github.com/30blackbirds/resotone/internal/testfake"
)

func withSecondStep(e *env) { e.secondStep = true }

// step says whether sub's sign-in used the second step from now on.
func (e *env) step(sub string, s auth.SecondStep) {
	e.person(sub)
	id := e.ver.ids[sub]
	id.step = s
	e.ver.set(sub, id)
}

func (r resp) lacksStep() bool {
	return r.code == http.StatusForbidden && bytes.Contains(r.body, []byte(`"code":"second_step_required"`))
}

// openWithoutStep tells a person who they are and what they belong to, or is theirs to
// answer or end: no role is used, so no step is asked for.
var openWithoutStep = map[string]bool{
	"GET /api/v1/me": true, "PATCH /api/v1/me": true,
	"GET /api/v1/me/account": true, "PATCH /api/v1/me/account": true, "POST /api/v1/auth/sign-out": true,
	"POST /api/v1/me/account/app": true, "POST /api/v1/me/account/app/confirm": true, "POST /api/v1/me/account/app/remove": true,
	"POST /api/v1/me/account/recovery-codes": true, "POST /api/v1/me/account/second-step": true,
	"POST /api/v1/invitation-links/{token}/accept": true,
	"POST /api/v1/me/invitations/{id}/accept":      true, "POST /api/v1/me/invitations/{id}/decline": true,
	"GET /api/v1/organisations": true, "GET /api/v1/projects": true,
}

// US-R015: every route about an organisation or a project is refused to a role
// that needs the step, whether held in the organisation, implied by it or given
// in the project. It walks the table the router is built from: a new route is
// refused here, or added above on purpose.
func TestSecondStepGuardsEveryPersonRoute(t *testing.T) {
	e := newEnv(t, withSecondStep)
	e.step("ada", auth.SecondStepUsed)
	org := e.org("ada", acme.Name)
	other := e.org("ada", agency.Name)
	project := e.project("ada", org, festival.Name)
	target := e.join("ada", org, "zed", "member")
	invitation := e.must(http.StatusCreated, "ada", "POST", "/api/v1/organisations/"+org.String()+"/invitations", "",
		map[string]any{"email": newcomerPerson.Email, "orgRole": "member"})
	var inv orgs.Invitation
	invitation.json(t, &inv)
	e.join("ada", org, "bo", "admin")
	for sub, role := range map[string]string{"cy": "admin", "dee": "developer", "di": "publisher", "eve": "editor", "mal": "viewer"} {
		e.grant("ada", project.ID, e.join("ada", org, sub, "member"), role)
	}
	token, _ := secret.New()
	fill := strings.NewReplacer("{orgId}", org.String(), "{projectId}", project.ID.String(), "{personId}", target.String(),
		"{invId}", inv.ID.String(), "{id}", uuid.NewString(), "{token}", token)
	bodies := map[string]any{
		"POST /api/v1/organisations":                           map[string]any{"name": label.Name},
		"PATCH /api/v1/organisations/{orgId}":                  map[string]any{"name": label.Name},
		"POST /api/v1/organisations/{orgId}/members":           map[string]any{"personId": target, "role": "member"},
		"PUT /api/v1/organisations/{orgId}/members/{personId}": map[string]any{"role": "admin"},
		"POST /api/v1/organisations/{orgId}/invitations":       map[string]any{"email": lastPerson.Email, "orgRole": "member", "grants": []any{map[string]any{"projectId": project.ID, "role": "viewer"}}},
		"POST /api/v1/organisations/{orgId}/projects":          map[string]any{"name": studio.Name},
		"PATCH /api/v1/projects/{projectId}":                   map[string]any{"name": studio.Name},
		"POST /api/v1/projects/{projectId}/move":               map[string]any{"orgId": other},
		"POST /api/v1/projects/{projectId}/duplicates":         map[string]any{"name": studio.Name},
		"PUT /api/v1/projects/{projectId}/members/{personId}":  map[string]any{"role": "viewer"},
		"PATCH /api/v1/me":                                     map[string]any{"language": "da"},
	}
	// A project admin's rights over the invitations of the organisation come
	// from the project.
	projectAdmins := map[string]bool{
		"GET /api/v1/organisations/{orgId}/invitations": true, "POST /api/v1/organisations/{orgId}/invitations": true,
		"DELETE /api/v1/organisations/{orgId}/invitations/{invId}": true,
	}
	// The invitation of the table grants a role in the project, so a developer
	// or publisher uses theirs by sending it.
	usesProject := func(p string) bool {
		return strings.Contains(p, "{projectId}") || p == "POST /api/v1/organisations/{orgId}/invitations"
	}
	routes := (&httpapi.Handlers{}).PersonRoutes()
	for sub, needs := range map[string]func(pattern string) bool{
		"ada": func(string) bool { return true },
		"bo":  func(string) bool { return true },
		"cy":  func(p string) bool { return strings.Contains(p, "{projectId}") || projectAdmins[p] },
		"dee": usesProject,
		"di":  usesProject,
		"eve": func(string) bool { return false },
		"mal": func(string) bool { return false },
	} {
		e.step(sub, auth.SecondStepMissing)
		for _, rt := range routes {
			method, path, _ := strings.Cut(rt.Pattern, " ")
			if sub != "ada" && sub != "bo" && (method == "DELETE" && strings.HasSuffix(path, "/members/me")) && !needs(rt.Pattern) {
				continue // it would leave; the ones who may are not what this is about
			}
			want := !openWithoutStep[rt.Pattern] && (needs(rt.Pattern) || rt.Pattern == "POST /api/v1/organisations")
			path = fill.Replace(path)
			if method == "DELETE" {
				path += "?confirm=x"
			}
			if r := e.call(sub, method, path, "", bodies[rt.Pattern]); r.lacksStep() != want {
				t.Errorf("%s as %s without the step = %d %s, refused for it should be %v", rt.Pattern, sub, r.code, r.body, want)
			}
		}
	}
	// With the step nothing is refused for it, and nothing was changed above.
	for _, sub := range []string{"cy", "dee", "di", "bo", "ada"} {
		e.step(sub, auth.SecondStepUsed)
		for _, rt := range routes {
			method, path, _ := strings.Cut(rt.Pattern, " ")
			if method != "GET" {
				continue
			}
			if r := e.call(sub, method, fill.Replace(path), "", nil); r.lacksStep() {
				t.Errorf("%s as %s with the step = %d %s", rt.Pattern, sub, r.code, r.body)
			}
		}
	}
	var o orgs.Organisation
	e.must(http.StatusOK, "ada", "GET", "/api/v1/organisations/"+org.String(), "", nil).json(t, &o)
	if o.Name != acme.Name || o.Version != 1 {
		t.Errorf("a refused request changed the organisation: %+v", o)
	}
}

// US-R015: the role that is refused is the one needed there, now: a lower role
// elsewhere works, and a role raised during a session needs the step at once.
func TestSecondStepFollowsTheRole(t *testing.T) {
	e := newEnv(t, withSecondStep)
	e.step("ada", auth.SecondStepUsed)
	org := e.org("ada", acme.Name)
	high, low := e.project("ada", org, festival.Name), e.project("ada", org, studio.Name)
	bo := e.join("ada", org, "bo", "member")
	e.grant("ada", high.ID, bo, "publisher")
	e.grant("ada", low.ID, bo, "editor")
	docs := func(p orgs.Project) resp { return e.call("bo", "GET", "/api/v1/documents", p.ID.String(), nil) }
	if r := docs(high); !r.lacksStep() {
		t.Errorf("a publisher reads documents = %d %s", r.code, r.body)
	}
	if r := docs(low); r.code != http.StatusOK {
		t.Errorf("an editor elsewhere = %d %s", r.code, r.body)
	}
	// What the person belongs to is still told, without what the project holds.
	var list struct{ Projects []orgs.Project }
	e.must(http.StatusOK, "bo", "GET", "/api/v1/organisations/"+org.String()+"/projects?summary=1", "", nil).json(t, &list)
	for _, p := range list.Projects {
		if (p.Summary != nil) != (p.ID == low.ID) {
			t.Errorf("summary of %s (%s) = %+v", p.Name, p.Role, p.Summary)
		}
	}
	if len(list.Projects) != 2 {
		t.Errorf("projects = %+v", list.Projects)
	}
	e.grant("ada", low.ID, bo, "admin")
	if r := docs(low); !r.lacksStep() {
		t.Errorf("raised to admin = %d %s", r.code, r.body)
	}
	e.step("bo", auth.SecondStepUsed)
	if r := docs(low); r.code != http.StatusOK {
		t.Errorf("after the step = %d %s", r.code, r.body)
	}
}

// US-R015: GET /api/v1/me says what is missing and where, so that Studio need
// not be refused first, and says nothing where the installation asks nothing.
func TestMeTellsTheSecondStep(t *testing.T) {
	e := newEnv(t, withSecondStep)
	e.step("ada", auth.SecondStepUsed)
	org := e.org("ada", acme.Name)
	p := e.project("ada", org, festival.Name)
	bo := e.join("ada", org, "bo", "member")
	e.grant("ada", p.ID, bo, "publisher")
	for _, tc := range []struct {
		sub                 string
		step                auth.SecondStep
		state               string
		orgNeeds, projNeeds bool
	}{
		{"ada", auth.SecondStepUsed, "used", false, false},
		{"ada", auth.SecondStepMissing, "missing", true, true},
		{"bo", auth.SecondStepMissing, "missing", false, true},
	} {
		e.step(tc.sub, tc.step)
		var me orgs.Me
		e.must(http.StatusOK, tc.sub, "GET", "/api/v1/me", "", nil).json(t, &me)
		if me.SecondStep != tc.state || me.Orgs[0].NeedsSecondStep != tc.orgNeeds || me.Orgs[0].Projects[0].NeedsSecondStep != tc.projNeeds {
			t.Errorf("%s, step %s: %q, organisation %v, project %v", tc.sub, tc.step, me.SecondStep, me.Orgs[0].NeedsSecondStep, me.Orgs[0].Projects[0].NeedsSecondStep)
		}
	}
	e.secondStep = false
	e.rebuild()
	if r := e.must(http.StatusOK, "ada", "GET", "/api/v1/me", "", nil); bytes.Contains(r.body, []byte("econdStep")) {
		t.Errorf("not required, but me says %s", r.body)
	}
}

// US-R015: accepting an invitation is not using its role, and the operator's
// commands need no sign-in: the way in, and the way back in.
func TestSecondStepWaysIn(t *testing.T) {
	e := newEnv(t, withSecondStep)
	var logs bytes.Buffer
	e.api.Logger = slog.New(slog.NewTextHandler(&logs, nil))
	owner := auth.Identity{Issuer: issuer, Sub: "bo"}
	id, _, err := e.store.OperatorCreateOrg(context.Background(), acme.Name, "", &owner)
	if err != nil {
		t.Fatalf("the operator makes an organisation: %v", err)
	}
	if r := e.call("bo", "GET", "/api/v1/organisations/"+id.String(), "", nil); !r.lacksStep() {
		t.Errorf("its owner without the step = %d %s", r.code, r.body)
	}
	if !strings.Contains(logs.String(), "second_step_refused") || strings.Contains(logs.String(), testfake.Person(1).Email) {
		t.Errorf("log = %s", logs.String())
	}
	e.step("bo", auth.SecondStepUsed)
	e.must(http.StatusOK, "bo", "GET", "/api/v1/organisations/"+id.String(), "", nil)
	e.must(http.StatusCreated, "bo", "POST", "/api/v1/organisations/"+id.String()+"/invitations", "",
		map[string]any{"email": cyPerson.Email, "orgRole": "admin"})
	var me orgs.Me
	e.person("cy") // the first sign-in accepts what waited
	e.must(http.StatusOK, "cy", "GET", "/api/v1/me", "", nil).json(t, &me)
	if len(me.Orgs) != 1 || me.Orgs[0].Role != "admin" || !me.Orgs[0].NeedsSecondStep {
		t.Errorf("after accepting: %+v", me.Orgs)
	}
	// An owner's list of the deleted ones is an owner's.
	e.must(http.StatusNoContent, "bo", "DELETE", "/api/v1/organisations/"+id.String()+"?confirm="+acmeSlug, "", nil)
	e.step("bo", auth.SecondStepMissing)
	if r := e.call("bo", "GET", "/api/v1/organisations?deleted=only", "", nil); !r.lacksStep() {
		t.Errorf("the deleted organisations = %d %s", r.code, r.body)
	}
}
