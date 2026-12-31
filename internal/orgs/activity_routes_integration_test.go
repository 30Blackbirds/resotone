//go:build integration

package orgs_test

import (
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/activity/activitytest"
	"github.com/30blackbirds/resotone/internal/export"
	"github.com/30blackbirds/resotone/internal/httpapi"
	"github.com/30blackbirds/resotone/internal/jobs"
	"github.com/30blackbirds/resotone/internal/media"
	"github.com/30blackbirds/resotone/internal/orgs"
)

type (
	change  = activitytest.Change
	entries = activitytest.Entries
)

// feed makes changes over e and reads the entries of the whole installation.
func (e *env) feed(others ...string) *activitytest.Feed {
	return &activitytest.Feed{
		T: e.t, Others: others,
		Call: func(as, method, path string, project uuid.UUID, body any) activitytest.Answer {
			p := ""
			if project != uuid.Nil {
				p = project.String()
			}
			r := e.call(as, method, path, p, body)
			return activitytest.Answer{Code: r.code, Body: r.body}
		},
		Rows: func() []activity.Row { return activitytest.AllRows(e.t, e.admin) },
		Who:  func(as string) activity.Actor { return activity.Actor{Kind: activity.ByPerson, Person: e.idOf(as)} },
	}
}

// idOf is the id of somebody who has signed in.
func (e *env) idOf(sub string) uuid.UUID {
	e.t.Helper()
	var id uuid.UUID
	if err := e.admin.QueryRow(e.ctx, `select id from resonans_app.people where sub = $1`, sub).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	return id
}

// key makes an API key, which has no right on these routes.
func (e *env) key(project uuid.UUID) string {
	e.t.Helper()
	var key struct {
		Key string `json:"key"`
	}
	e.must(http.StatusCreated, "ada", "POST", "/api/v1/api-keys", project.String(), map[string]string{"name": "ci", "role": "publisher"}).json(e.t, &key)
	return key.Key
}

const added, changed = `member.added {"role":"%"}`, `member.role_changed {"role":"%"}`

func as(line, role string) string { return strings.ReplaceAll(line, "%", role) }

func body(kv ...string) map[string]string {
	out := map[string]string{}
	for i := 0; i < len(kv); i += 2 {
		out[kv[i]] = kv[i+1]
	}
	return out
}

// Every route about people, organisations, invitations and whole projects
// writes what it changed, where it belongs, by whoever changed it. The cases
// share one database and follow each other.
func TestOrganisationRoutesAndActivity(t *testing.T) {
	l := &links{tokens: map[string]string{}}
	files := media.NewMemoryBackend()
	e := newEnv(t, func(e *env) {
		e.links = l
		e.exports = &httpapi.Exports{Jobs: jobs.NewStore(e.app), Files: files}
	})
	e.org("zed", studio.Name) // a stranger, who owns another organisation
	f := e.feed("zed")
	e.person("ada")

	// Organisations and projects.
	var org orgs.Organisation
	f.Others = []string{""}
	f.Make("ada", change{Route: "POST /api/v1/organisations", Body: body("name", acme.Name), WantNew: func(a activitytest.Answer) entries {
		a.JSON(t, &org)
		return entries{org.ID: {"organisation.created " + acme.Name}}
	}})
	var second orgs.Organisation
	e.must(http.StatusCreated, "ada", "POST", "/api/v1/organisations", "", body("name", agency.Name)).json(t, &second)
	f.Others = []string{"zed"}
	site := e.project("ada", org.ID, festival.Name)
	other := e.project("ada", org.ID, label.Name)
	f.Others = append(f.Others, e.key(site.ID))
	orgID, siteID, pid := org.ID.String(), site.ID.String(), site.ID

	var made orgs.Project
	f.Make("ada", change{Route: "POST /api/v1/organisations/{orgId}/projects", Path: []string{second.ID.String()}, Body: body("name", "Tour"), Want: entries{second.ID: {"project.created Tour"}}}).JSON(t, &made)
	f.Make("ada", change{
		Route: "PATCH /api/v1/projects/{projectId}", Path: []string{siteID}, Body: body("name", "Site", "slug", "site"),
		Want: entries{org.ID: {"project.renamed Site"}, pid: {`project.updated Site {"fields":["name","slug"]}`}},
	})
	f.Make("ada", change{
		Route: "PATCH /api/v1/projects/{projectId}", Path: []string{siteID}, Body: body("slug", "home"),
		Want: entries{pid: {`project.updated Site {"fields":["slug"]}`}},
	})
	f.Same("ada", change{Route: "PATCH /api/v1/projects/{projectId}", Path: []string{siteID}, Body: body("name", "Site")})
	copies := e.copyRunner()
	f.Make("ada", change{
		Route: "POST /api/v1/projects/{projectId}/duplicates", Path: []string{siteID}, Body: map[string]any{"name": "Copy", "content": true},
		Then: func() { copies.RunNext(e.ctx) },
		Want: entries{org.ID: {"project.created Copy"}, pid: {"project.duplicated Site"}},
	})
	exports := &jobs.Runner{Store: jobs.NewStore(e.app), Log: slog.New(slog.DiscardHandler), Handlers: map[jobs.Kind]jobs.Handler{
		jobs.KindExport: (&export.Exporter{Pool: e.app, Files: files}).Handler(),
	}}
	f.Make("ada", change{
		Route: "POST /api/v1/exports", Project: pid, Then: func() { exports.RunNext(e.ctx) },
		Want: entries{pid: {"project.exported Site"}},
	})
	f.Make("ada", change{
		Route: "DELETE /api/v1/projects/{projectId}", Path: []string{made.ID.String(), "?confirm=" + made.Slug},
		Want: entries{second.ID: {"project.deleted Tour"}},
	})
	f.Make("ada", change{Route: "POST /api/v1/projects/{projectId}/restore", Path: []string{made.ID.String()}, Want: entries{second.ID: {"project.restored Tour"}}})
	f.Make("ada", change{
		Route: "POST /api/v1/projects/{projectId}/move", Path: []string{made.ID.String()}, Body: body("orgId", orgID),
		Want: entries{second.ID: {`project.moved Tour {"direction":"out"}`}, org.ID: {`project.moved Tour {"direction":"in"}`}},
	})
	f.Make("ada", change{
		Route: "PATCH /api/v1/organisations/{orgId}", Path: []string{second.ID.String()}, Body: body("name", "Second", "slug", "second"),
		Want: entries{second.ID: {"organisation.renamed Second", "organisation.slug_changed Second"}},
	})
	f.Same("ada", change{Route: "PATCH /api/v1/organisations/{orgId}", Path: []string{second.ID.String()}, Body: body("name", "Second")})
	f.Make("ada", change{
		Route: "DELETE /api/v1/organisations/{orgId}", Path: []string{second.ID.String(), "?confirm=second"},
		Want: entries{second.ID: {"organisation.deleted Second"}},
	})
	f.Make("ada", change{Route: "POST /api/v1/organisations/{orgId}/restore", Path: []string{second.ID.String()}, Want: entries{second.ID: {"organisation.restored Second"}}})

	// Members of the organisation. Bo is known to Ada from the second one.
	bo := e.join("ada", second.ID, "bo", "member")
	members := []string{orgID, bo.String()}
	f.Make("ada", change{
		Route: "POST /api/v1/organisations/{orgId}/members", Path: []string{orgID}, Body: body("personId", bo.String(), "role", "member"),
		Want: entries{org.ID: {`organisation.member_added {"role":"member"}`}},
	})
	f.Same("ada", change{Route: "POST /api/v1/organisations/{orgId}/members", Path: []string{orgID}, Body: body("personId", bo.String(), "role", "member")})
	f.Make("ada", change{
		Route: "PUT /api/v1/organisations/{orgId}/members/{personId}", Path: members, Body: body("role", "admin"),
		Want: entries{org.ID: {`organisation.member_role_changed {"from":"member","role":"admin"}`}},
	})
	f.Same("ada", change{Route: "PUT /api/v1/organisations/{orgId}/members/{personId}", Path: members, Body: body("role", "admin")})
	f.Make("ada", change{Route: "POST /api/v1/organisations/{orgId}/members/{personId}/disable", Path: members, Want: entries{org.ID: {"organisation.member_disabled"}}})
	f.Same("ada", change{Route: "POST /api/v1/organisations/{orgId}/members/{personId}/disable", Path: members})
	f.Make("ada", change{Route: "POST /api/v1/organisations/{orgId}/members/{personId}/enable", Path: members, Want: entries{org.ID: {"organisation.member_enabled"}}})

	// People in a project, by the two sets of routes.
	inSite := []string{siteID, bo.String()}
	f.Make("ada", change{Route: "PUT /api/v1/projects/{projectId}/members/{personId}", Path: inSite, Body: body("role", "editor"), Want: entries{pid: {as(added, "editor")}}})
	f.Make("ada", change{Route: "PUT /api/v1/projects/{projectId}/members/{personId}", Path: inSite, Body: body("role", "viewer"), Want: entries{pid: {as(changed, "viewer")}}})
	f.Same("ada", change{Route: "PUT /api/v1/projects/{projectId}/members/{personId}", Path: inSite, Body: body("role", "viewer")})
	f.Make("ada", change{Route: "DELETE /api/v1/projects/{projectId}/members/{personId}", Path: inSite, Want: entries{pid: {"member.removed"}}})
	e.grant("ada", pid, bo, "admin")
	f.Make("bo", change{Route: "DELETE /api/v1/projects/{projectId}/members/me", Path: []string{siteID}, Want: entries{pid: {"member.left"}}})
	user := []string{bo.String()}
	f.Make("ada", change{Route: "PUT /api/v1/users/{id}/role", Project: pid, Path: user, Body: body("role", "editor"), Want: entries{pid: {as(added, "editor")}}})
	f.Make("ada", change{Route: "PUT /api/v1/users/{id}/role", Project: pid, Path: user, Body: body("role", "admin"), Want: entries{pid: {as(changed, "admin")}}})
	f.Same("ada", change{Route: "PUT /api/v1/users/{id}/role", Project: pid, Path: user, Body: body("role", "admin")})
	f.Make("ada", change{Route: "POST /api/v1/users/{id}/disable", Project: pid, Path: user, Want: entries{pid: {"member.disabled"}}})
	f.Same("ada", change{Route: "POST /api/v1/users/{id}/disable", Project: pid, Path: user})
	f.Make("ada", change{Route: "POST /api/v1/users/{id}/enable", Project: pid, Path: user, Want: entries{pid: {"member.enabled"}}})
	f.Make("ada", change{Route: "DELETE /api/v1/users/{id}", Project: pid, Path: user, Want: entries{pid: {"member.removed"}}})
	e.grant("ada", pid, bo, "admin")
	f.Make("bo", change{Route: "DELETE /api/v1/users/{id}", Project: pid, Path: user, Want: entries{pid: {"member.left"}}})

	// Leaving, and being removed from, an organisation ends the roles in it.
	e.grant("ada", pid, bo, "editor")
	e.grant("ada", other.ID, bo, "viewer")
	f.Make("bo", change{
		Route: "DELETE /api/v1/organisations/{orgId}/members/{personId}", Path: members,
		Want: entries{org.ID: {"organisation.member_left"}, pid: {"member.left"}, other.ID: {"member.left"}},
	})
	e.join("ada", org.ID, "bo", "member")
	e.grant("ada", pid, bo, "editor")
	f.Make("ada", change{
		Route: "DELETE /api/v1/organisations/{orgId}/members/{personId}", Path: members,
		Want: entries{org.ID: {"organisation.member_removed"}, pid: {"member.removed"}},
	})

	// Invitations.
	grants := func(role string, projects ...uuid.UUID) []map[string]any {
		var out []map[string]any
		for _, p := range projects {
			out = append(out, map[string]any{"projectId": p, "role": role})
		}
		return out
	}
	invite := func(email, role string, more map[string]any, want entries) orgs.Invitation {
		t.Helper()
		in := map[string]any{"email": email, "orgRole": role}
		for k, v := range more {
			in[k] = v
		}
		var out orgs.Invitation
		f.Make("ada", change{Route: "POST /api/v1/organisations/{orgId}/invitations", Path: []string{orgID}, Body: in, Want: want}).JSON(t, &out)
		return out
	}
	const invited, created = `member.invited {"role":"%"}`, `invitation.created {"role":"%"}`
	const accepted, joined = "invitation.accepted", `organisation.member_added {"role":"member"}`
	first := invite(cyPerson.Email, "member", map[string]any{"grants": grants("editor", pid)},
		entries{org.ID: {as(created, "member")}, pid: {as(invited, "editor")}})
	again := invite(cyPerson.Email, "member", map[string]any{"grants": grants("editor", pid, other.ID), "replaces": first.ID},
		entries{org.ID: {"invitation.renewed"}, other.ID: {as(invited, "editor")}})
	f.Make("ada", change{Route: "DELETE /api/v1/organisations/{orgId}/invitations/{invId}", Path: []string{orgID, again.ID.String()}, Want: entries{org.ID: {"invitation.revoked"}}})
	f.Same("ada", change{Route: "DELETE /api/v1/organisations/{orgId}/invitations/{invId}", Path: []string{orgID, again.ID.String()}})
	var old struct {
		ID uuid.UUID `json:"id"`
	}
	f.Make("ada", change{
		Route: "POST /api/v1/invitations", Project: pid, Body: body("email", cyPerson.Email, "role", "viewer"),
		Want: entries{org.ID: {as(created, "member")}, pid: {as(invited, "viewer")}},
	}).JSON(t, &old)
	f.Make("ada", change{Route: "DELETE /api/v1/invitations/{id}", Project: pid, Path: []string{old.ID.String()}, Want: entries{org.ID: {"invitation.revoked"}}})

	// Opening Resotone accepts what waits for somebody who belongs to nothing.
	invite(deePerson.Email, "member", map[string]any{"grants": grants("viewer", pid)}, entries{org.ID: {as(created, "member")}, pid: {as(invited, "viewer")}})
	e.ver.set("dee", identity{email: deePerson.Email, verified: true})
	f.Others = f.Others[1:] // everybody but a key has a page of their own
	f.Make("dee", change{Route: "GET /api/v1/me", Want: entries{org.ID: {accepted, joined}, pid: {as(added, "viewer")}}})
	f.Same("dee", change{Route: "GET /api/v1/me"})

	// Somebody who belongs somewhere answers each one.
	e.org("eve", "Elsewhere")
	nobody := []string{uuid.NewString()}
	accept, link := "POST /api/v1/me/invitations/{id}/accept", "POST /api/v1/invitation-links/{token}/accept"
	in := invite(evePerson.Email, "member", map[string]any{"grants": grants("editor", pid)}, entries{org.ID: {as(created, "member")}, pid: {as(invited, "editor")}})
	f.Make("eve", change{Route: accept, Path: []string{in.ID.String()}, Refused: nobody, Want: entries{org.ID: {accepted, joined}, pid: {as(added, "editor")}}})
	// An invitation can raise a role, and never lowers one.
	raise := func(sub, email string) orgs.Invitation {
		t.Helper()
		e.org(sub, "Of "+sub)
		in := invite(email, "admin", map[string]any{"grants": grants("editor", pid, other.ID)},
			entries{org.ID: {as(created, "admin")}, pid: {as(invited, "editor")}, other.ID: {as(invited, "editor")}})
		who := e.join("ada", org.ID, sub, "member")
		e.grant("ada", pid, who, "viewer")
		e.grant("ada", other.ID, who, "publisher")
		return in
	}
	raised := entries{org.ID: {accepted, `organisation.member_role_changed {"from":"member","role":"admin"}`}, pid: {as(changed, "editor")}}
	in = raise("mal", malPerson.Email)
	f.Make("mal", change{Route: accept, Path: []string{in.ID.String()}, Refused: nobody, Want: raised})
	raise("ops", opsPerson.Email)
	f.Make("ops", change{Route: link, Path: []string{l.token(opsPerson.Email)}, Refused: []string{tamper(l.token(opsPerson.Email))}, Want: raised})
	e.org("newbie", "Of newbie")
	invite(newbiePerson.Email, "member", map[string]any{"grants": grants("editor", pid)}, entries{org.ID: {as(created, "member")}, pid: {as(invited, "editor")}})
	f.Make("newbie", change{
		Route: link, Path: []string{l.token(newbiePerson.Email)}, Refused: []string{tamper(l.token(newbiePerson.Email))},
		Want: entries{org.ID: {accepted, joined}, pid: {as(added, "editor")}},
	})

	// Declining does not say who, also to whoever sent it.
	e.org("di", "Of di")
	in = invite(diPerson.Email, "member", nil, entries{org.ID: {as(created, "member")}})
	f.Make("di", change{Route: "POST /api/v1/me/invitations/{id}/decline", Path: []string{in.ID.String()}, Refused: nobody, Nobody: true, Want: entries{org.ID: {"invitation.declined"}}})
	invite(diPerson.Email, "member", nil, entries{org.ID: {as(created, "member")}})
	token := l.token(diPerson.Email)
	f.Make("di", change{Route: "POST /api/v1/invitation-links/{token}/decline", Path: []string{token}, Refused: []string{tamper(token)}, Nobody: true, Want: entries{org.ID: {"invitation.declined"}}})

	activitytest.Covered(t, true, f.Written)

	secrets := []string{"@", f.Others[0]}
	for _, p := range handles {
		secrets = append(secrets, p.Name, p.Email)
	}
	for _, token := range l.tokens {
		secrets = append(secrets, token)
	}
	f.HoldsNone(secrets...)
}
