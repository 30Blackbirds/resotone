//go:build integration

package orgs_test

// What happens when a request is not a person's, and when the database fails in
// the middle of a change: nobody gets in, and nothing is left half done.

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/httpapi"
	"github.com/30blackbirds/resotone/internal/orgs"
	"github.com/30blackbirds/resotone/internal/secret"
	"github.com/30blackbirds/resotone/internal/testfake"
)

// Every route about people, organisations and projects refuses an API key,
// whatever its project, answers the owner of another organisation as if the id
// were nowhere, and refuses an id or a body it cannot read.
func TestThePersonRoutesAreForPeople(t *testing.T) {
	e := newEnv(t)
	org, ada := e.org("ada", acme.Name), e.person("ada")
	site := e.project("ada", org, testfake.Band(0).Name)
	e.person("eve")
	e.org("eve", label.Name) // an owner, of another organisation
	var k struct{ Key string }
	e.must(http.StatusCreated, "ada", "POST", "/api/v1/api-keys", site.ID.String(), map[string]string{"name": "ci", "role": "publisher"}).json(t, &k)
	token, _ := secret.New()
	for _, rt := range (&httpapi.Handlers{}).PersonRoutes() {
		method, pattern, _ := strings.Cut(rt.Pattern, " ")
		if strings.Contains(pattern, "/me/account") || strings.HasPrefix(pattern, "/api/v1/auth/") {
			continue // internal/accounts has their cell
		}
		path := func(id func(name string) string) string {
			p := strings.ReplaceAll(pattern, "{token}", token)
			for strings.Contains(p, "{") {
				i, j := strings.Index(p, "{"), strings.Index(p, "}")
				p = p[:i] + id(p[i+1:j]) + p[j+1:]
			}
			return p
		}
		existing := path(func(name string) string {
			switch name {
			case "orgId":
				return org.String()
			case "projectId":
				return site.ID.String()
			}
			return ada.String()
		})
		var body any
		if method != "GET" && method != "DELETE" {
			body = map[string]any{}
		}
		if r := e.call(k.Key, method, existing, "", body); r.code != http.StatusForbidden {
			t.Errorf("%s with an API key = %d %s, want 403", rt.Pattern, r.code, r.body)
		}
		if strings.Contains(pattern, "{orgId}") || strings.Contains(pattern, "{projectId}") {
			theirs := e.call("eve", method, existing, "", body)
			nowhere := e.call("eve", method, path(func(string) string { return uuid.NewString() }), "", body)
			if theirs.code < 400 || theirs.code >= 500 || theirs.code != nowhere.code || string(theirs.body) != string(nowhere.body) {
				t.Errorf("%s on another organisation = %d %s, want what an unknown id answers: %d %s", rt.Pattern, theirs.code, theirs.body, nowhere.code, nowhere.body)
			}
		}
		if strings.Contains(pattern, "Id}") {
			if r := e.call("ada", method, path(func(string) string { return "not-an-id" }), "", body); r.code != http.StatusNotFound {
				t.Errorf("%s with an id that is none = %d %s, want 404", rt.Pattern, r.code, r.body)
			}
		}
		if method == "POST" || method == "PUT" || method == "PATCH" {
			// Routes without a body ignore one; none may do anything with this one.
			if r := e.call("ada", method, path(func(string) string { return uuid.NewString() }), "", []string{"no object"}); r.code < 400 || r.code >= 500 {
				t.Errorf("%s with a body that is no object = %d %s, want a refusal", rt.Pattern, r.code, r.body)
			}
		}
	}
}

// failer fails the n-th statement after arm, and every one after it, as a
// database that goes away does.
type failer struct{ left atomic.Int64 }

const never = int64(1) << 40

func (f *failer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	if f.left.Add(-1) >= 0 {
		return ctx
	}
	ctx, cancel := context.WithCancel(ctx)
	cancel()
	return ctx
}

func (f *failer) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

// everything is a digest of each table's rows.
func (e *env) everything() map[string]string {
	e.t.Helper()
	names, err := e.admin.Query(e.ctx, `select table_name from information_schema.tables where table_schema = 'resonans_app' and table_type = 'BASE TABLE'`)
	if err != nil {
		e.t.Fatal(err)
	}
	tables, err := pgx.CollectRows(names, pgx.RowTo[string])
	if err != nil {
		e.t.Fatal(err)
	}
	var parts []string
	for _, name := range tables {
		id := pgx.Identifier{name}.Sanitize()
		parts = append(parts, `select '`+name+`', coalesce(md5(string_agg(t::text, '|' order by t::text)), '') from resonans_app.`+id+` t`)
	}
	rows, err := e.admin.Query(e.ctx, strings.Join(parts, " union all "))
	if err != nil {
		e.t.Fatal(err)
	}
	out := map[string]string{}
	var name, sum string
	if _, err := pgx.ForEachRow(rows, []any{&name, &sum}, func() error { out[name] = sum; return nil }); err != nil {
		e.t.Fatal(err)
	}
	return out
}

// US-R073 AC-6 and the rule that a change is one transaction: whichever
// statement of a change fails, the caller is told, and every table is as it
// was. The same change then succeeds.
func TestAChangeThatFailsLeavesNothing(t *testing.T) {
	e := newEnv(t)
	f := &failer{}
	f.left.Store(never)
	cfg := e.app.Config()
	cfg.ConnConfig.Tracer = f
	pool, err := pgxpool.NewWithConfig(e.ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	e.app = pool
	e.rebuild()

	x, y := e.org("ada", acme.Name), e.org("ada", agency.Name)
	site, _ := e.furnished(x) // bo is its editor
	bo, cy, dee := e.person("bo"), e.join("ada", x, "cy", "member"), e.join("ada", x, "dee", "admin")
	e.grant("ada", site.ID, cy, "viewer")
	e.person("eve")
	e.org("eve", label.Name) // so she accepts nothing by herself
	// A user from before organisations, so there is something to compare.
	e.exec(`insert into resonans_app.users (id, tenant_id, issuer, sub) values ($1, $2, $3, 'former')`, uuid.New(), site.ID, issuer)
	pid := site.ID.String()
	id := func(sub string) auth.Identity { return auth.Identity{Issuer: issuer, Sub: sub} }

	api := func(sub, method, path string, body any) func() (int, error) {
		return func() (int, error) { return e.call(sub, method, path, "", body).code, nil }
	}
	legacy := func(method, path string, body any) func() (int, error) {
		return func() (int, error) { return e.call("ada", method, path, pid, body).code, nil }
	}
	op := func(run func() error) func() (int, error) { return func() (int, error) { return 0, run() } }
	var invitation, declined uuid.UUID
	read := func(dst *uuid.UUID, email string) func() {
		return func() {
			if err := e.admin.QueryRow(e.ctx, `select id from resonans_app.org_invitations where email = $1 and accepted_at is null
				and revoked_at is null and declined_at is null and closed_at is null`, email).Scan(dst); err != nil {
				t.Fatal(err)
			}
		}
	}
	var made uuid.UUID
	for _, c := range []struct {
		name  string
		run   func() (int, error)
		after func()
		// parts names the tables a part of the change may already have reached
		// when a later statement fails: the change is made of more than one
		// transaction, each of them whole, and running it again completes it.
		parts []string
	}{
		{"me", api("ada", "GET", "/api/v1/me", nil), nil, nil},
		{"language", api("ada", "PATCH", "/api/v1/me", map[string]string{"language": "da"}), nil, nil},
		{"list organisations", api("ada", "GET", "/api/v1/organisations", nil), nil, nil},
		{"read organisation", api("ada", "GET", orgPath(x), nil), nil, nil},
		{"list members", api("ada", "GET", orgPath(x)+"/members", nil), nil, nil},
		{"count members", api("bo", "GET", orgPath(x)+"/members", nil), nil, nil},
		{"contacts", api("bo", "GET", orgPath(x)+"/contacts", nil), nil, nil},
		{"list projects", api("ada", "GET", orgPath(x)+"/projects?summary=1", nil), nil, nil},
		{"all projects", api("ada", "GET", "/api/v1/projects", nil), nil, nil},
		{"read project", api("ada", "GET", projectPath(site), nil), nil, nil},
		{"list project members", api("ada", "GET", projectPath(site)+"/members", nil), nil, nil},
		{"list users", legacy("GET", "/api/v1/users", nil), nil, nil},
		{"read user", legacy("GET", "/api/v1/users/"+bo.String(), nil), nil, nil},
		{"list project invitations", legacy("GET", "/api/v1/invitations", nil), nil, nil},

		{"create organisation", api("ada", "POST", "/api/v1/organisations", map[string]string{"name": acme.Name}), nil, nil},
		{"rename organisation", api("ada", "PATCH", orgPath(x), map[string]string{"name": "Renamed", "slug": "renamed"}), nil, nil},
		{"create project", api("ada", "POST", orgPath(x)+"/projects", map[string]any{"name": testfake.Band(3).Name}), nil, nil},
		{"change project", api("ada", "PATCH", projectPath(site), map[string]string{"name": "Changed"}), nil, nil},
		{"change role", api("ada", "PUT", memberPath(x, cy), map[string]string{"role": "admin"}), nil, nil},
		{"disable member", api("ada", "POST", memberPath(x, cy)+"/disable", nil), nil, nil},
		{"enable member", api("ada", "POST", memberPath(x, cy)+"/enable", nil), nil, nil},
		{"project role", api("ada", "PUT", projectPath(site)+"/members/"+cy.String(), map[string]string{"role": "editor"}), nil, nil},
		{"remove from project", api("ada", "DELETE", projectPath(site)+"/members/"+cy.String(), nil), nil, nil},
		{"add member", api("ada", "POST", orgPath(y)+"/members", map[string]any{"personId": dee, "role": "member"}), nil, nil},
		{"user role", legacy("PUT", "/api/v1/users/"+bo.String()+"/role", map[string]string{"role": "publisher"}), nil, []string{"project_members", "activity"}}, // the answer reads the person again
		{"disable user", legacy("POST", "/api/v1/users/"+bo.String()+"/disable", nil), nil, []string{"project_members", "activity"}},                             // the answer reads the person again
		{"enable user", legacy("POST", "/api/v1/users/"+bo.String()+"/enable", nil), nil, []string{"project_members", "activity"}},                               // the answer reads the person again
		{"invite to project", legacy("POST", "/api/v1/invitations", map[string]string{"email": oldPerson.Email, "role": "viewer"}), nil, nil},
		{"invite", api("ada", "POST", orgPath(x)+"/invitations", map[string]any{
			"email": evePerson.Email, "orgRole": "member", "grants": []map[string]any{{"projectId": site.ID, "role": "viewer"}},
		}), read(&invitation, evePerson.Email), nil},
		{"list invitations", api("ada", "GET", orgPath(x)+"/invitations", nil), nil, nil},
		{"accept", func() (int, error) { return api("eve", "POST", acceptPath(invitation), nil)() }, nil, nil},
		{"invite again", api("ada", "POST", orgPath(y)+"/invitations", map[string]any{"email": evePerson.Email, "orgRole": "member"}), read(&declined, evePerson.Email), nil},
		{"decline", func() (int, error) {
			return api("eve", "POST", "/api/v1/me/invitations/"+declined.String()+"/decline", nil)()
		}, nil, nil},
		{"leave project", api("eve", "DELETE", projectPath(site)+"/members/me", nil), nil, nil},
		{"move", api("ada", "POST", projectPath(site)+"/move", map[string]any{"orgId": y, "addMissingMembers": true}), nil, nil},
		{"delete project", api("ada", "DELETE", projectPath(site)+"?confirm="+site.Slug, nil), nil, nil},
		{"restore project", api("ada", "POST", projectPath(site)+"/restore", nil), nil, nil},
		{"remove member", api("ada", "DELETE", memberPath(x, cy), nil), nil, nil},

		{"operator: create organisation", op(func() error {
			_, _, err := e.store.OperatorCreateOrg(e.ctx, agency.Name, "made", new(id("ada")))
			return err
		}), nil, nil},
		{"operator: rename", op(func() error { _, err := e.store.OperatorRenameOrg(e.ctx, x, "Third", "third"); return err }), nil, nil},
		{"operator: name an owner", op(func() error { return e.store.OperatorSetOwner(e.ctx, x, id("bo")) }), nil, nil},
		{"operator: invite", op(func() error {
			_, err := e.store.OperatorInvite(e.ctx, x, newcomerPerson.Email, "owner", false)
			return err
		}), nil, nil},
		{"operator: invite again", op(func() error {
			_, err := e.store.OperatorInvite(e.ctx, x, newcomerPerson.Email, "admin", true)
			return err
		}), nil, nil},
		{"operator: create project", op(func() (err error) {
			made, _, err = e.store.OperatorCreateProject(e.ctx, x, uuid.Nil, testfake.Band(4).Name, "made")
			return err
		}), nil, nil},
		{"operator: grant", op(func() error { _, err := e.store.OperatorGrant(e.ctx, site.ID, id("newcomer")); return err }), nil, nil},
		{"operator: move", op(func() error {
			_, err := e.store.OperatorMoveProject(e.ctx, site.ID, x, orgs.MoveOptions{AddMissing: true})
			return err
		}), nil, nil},
		{"operator: compare access", op(func() error { _, err := e.store.OperatorCompareAccess(e.ctx); return err }), nil, nil},
		{"operator: remove member", op(func() error { return e.store.OperatorRemoveMember(e.ctx, x, issuer, "dee", false) }), nil, nil},
		{"operator: erase", op(func() error { _, err := e.store.OperatorErasePerson(e.ctx, issuer, "eve", true); return err }), nil, nil},
		{"operator: ensure project", op(func() error { _, err := e.store.EnsureProject(e.ctx, uuid.MustParse(tenantOfTheEnsured)); return err }), nil, []string{"organisations", "organisation_slugs", "activity"}},
		{"delete the made project", func() (int, error) {
			return api("ada", "DELETE", "/api/v1/projects/"+made.String()+"?confirm=made", nil)()
		}, func() {
			e.exec(`update resonans_app.projects set deleted_at = now() - interval '90 days' where id = $1`, made)
		}, nil},
		{"operator: list deleted organisations", op(func() error { _, err := e.store.OperatorDeletedOrganisations(e.ctx); return err }), nil, nil},
		{"operator: list deleted", op(func() error { _, err := e.store.OperatorDeletedProjects(e.ctx, uuid.Nil); return err }), nil, nil},
		{"operator: restore project", op(func() error { _, err := e.store.OperatorRestoreProject(e.ctx, made); return err }), func() {
			e.exec(`update resonans_app.projects set deleted_at = now() where org_id = $1`, x)
			e.exec(`update resonans_app.organisations set deleted_at = now() where id = $1`, x)
		}, nil},
		{"operator: purge project", op(func() error { _, err := e.store.OperatorPurgeProject(e.ctx, site.ID); return err }), nil, nil},
		{"operator: purge organisation", op(func() error { _, err := e.store.OperatorPurgeOrganisation(e.ctx, x); return err }), nil, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			before := e.everything()
			for n := int64(0); ; n++ {
				if n > 400 {
					t.Fatal("still failing after 400 statements")
				}
				f.left.Store(n)
				code, err := c.run()
				spent := f.left.Swap(never) < 0
				if !spent {
					if err != nil || code >= 300 {
						t.Fatalf("without a failure = %d %v", code, err)
					}
					if n < 2 {
						t.Fatalf("only %d statement(s): nothing was measured", n)
					}
					break
				}
				if err == nil && code < 500 {
					t.Errorf("statement %d failed and the answer was %d", n+1, code)
				}
				after := e.everything()
				var changed []string
				for table := range before {
					if before[table] != after[table] && !slices.Contains(c.parts, table) {
						changed = append(changed, table)
					}
				}
				if len(changed) > 0 {
					slices.Sort(changed)
					t.Fatalf("statement %d failed and left changes in %v", n+1, changed)
				}
				if c.parts != nil && (before[c.parts[0]] == after[c.parts[0]]) != (before["activity"] == after["activity"]) {
					t.Fatalf("statement %d failed between %s and its entry in Activity", n+1, c.parts[0])
				}
			}
			if c.after != nil {
				c.after()
			}
		})
	}
}

const tenantOfTheEnsured = "44444444-4444-4444-4444-444444444444"
