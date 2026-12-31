package orgs_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/httpapi"
	"github.com/30blackbirds/resotone/internal/orgs"
)

// The management routes' contract (US-R056): one story, told to the handlers
// over the store in memory here and over Postgres in
// contract_integration_test.go, with the same answers.

// contractStep is one request and what must come back. In path and body,
// {name} is an id kept by an earlier step; keep names this answer's id.
type contractStep struct {
	as, method, path, body string
	want                   int
	code                   string // the refusal's code
	has                    map[string]any
	list                   string // "field: a, b": the names in a list, in any order
	keep                   string
}

var contractSteps = []contractStep{
	// People exist from their first request.
	{as: "ada", method: "GET", path: "/me", want: 200, keep: "ada"},
	{as: "bo", method: "GET", path: "/me", want: 200, keep: "bo"},
	{as: "cy", method: "GET", path: "/me", want: 200, keep: "cy"},
	{as: "zed", method: "GET", path: "/me", want: 200, keep: "zed"},
	{as: "eve", method: "GET", path: "/me", want: 200, keep: "eve"},

	// Organisations: the creator owns it; addresses are unique and kept.
	{as: "ada", method: "POST", path: "/organisations", body: `{"name":" "}`, want: 400},
	{as: "ada", method: "POST", path: "/organisations", body: `{"name":"North","slug":"admin"}`, want: 400},
	{as: "ada", method: "POST", path: "/organisations", body: `{"name":"North"}`, want: 201, keep: "north", has: map[string]any{"slug": "north", "role": "owner", "memberCount": 1.0, "projectCount": 0.0, "version": 1.0}},
	{as: "bo", method: "POST", path: "/organisations", body: `{"name":"North"}`, want: 201, keep: "bos", has: map[string]any{"slug": "north-2"}},
	{as: "bo", method: "POST", path: "/organisations", body: `{"name":"X","slug":"north"}`, want: 409, code: "address_taken"},
	{as: "bo", method: "GET", path: "/organisations/{north}", want: 404},
	{as: "ada", method: "PATCH", path: "/organisations/{north}", body: `{"name":"South","slug":"south"}`, want: 200, has: map[string]any{"name": "South", "slug": "south", "version": 2.0}},
	{as: "bo", method: "POST", path: "/organisations", body: `{"name":"X","slug":"north"}`, want: 409, code: "address_taken"},
	{as: "ada", method: "GET", path: "/organisations", want: 200, list: "organisations: South"},

	// Members: only people one works with can be added; an admin makes no
	// owner; the last owner stays.
	{as: "ada", method: "POST", path: "/organisations/{north}/members", body: `{"personId":"{zed}","role":"member"}`, want: 404},
	{as: "setup", path: "bo joins {north} as admin"},
	{as: "setup", path: "cy joins {north} as member"},
	{as: "bo", method: "PUT", path: "/organisations/{north}/members/{cy}", body: `{"role":"owner"}`, want: 403},
	{as: "bo", method: "PUT", path: "/organisations/{north}/members/{ada}", body: `{"role":"member"}`, want: 403},
	{as: "bo", method: "PUT", path: "/organisations/{north}/members/{cy}", body: `{"role":"king"}`, want: 400},
	{as: "cy", method: "PUT", path: "/organisations/{north}/members/{bo}", body: `{"role":"member"}`, want: 403},
	{as: "bo", method: "POST", path: "/organisations/{bos}/members", body: `{"personId":"{cy}","role":"member"}`, want: 201, has: map[string]any{"role": "member", "status": "active"}},
	{as: "ada", method: "DELETE", path: "/organisations/{north}/members/{ada}", want: 409, code: "last_owner"},
	{as: "ada", method: "POST", path: "/organisations/{north}/members/{ada}/disable", want: 409, code: "last_owner"},
	{as: "cy", method: "GET", path: "/organisations/{north}/members", want: 200, has: map[string]any{"memberCount": 3.0, "members": nil}},

	// What happened, for owners and admins (US-R348).
	{as: "bo", method: "GET", path: "/organisations/{north}/activity", want: 200, has: map[string]any{"timeZone": "UTC", "daysKept": 0.0}},
	{as: "bo", method: "GET", path: "/organisations/{north}/activity?kind=projects&member={cy}&timeZone=Europe/Copenhagen", want: 200, has: map[string]any{"timeZone": "Europe/Copenhagen", "nextCursor": nil}},
	{as: "bo", method: "GET", path: "/organisations/{north}/activity?kind=pages", want: 400},
	{as: "bo", method: "GET", path: "/organisations/{north}/activity?timeZone=Local", want: 400},
	{as: "bo", method: "GET", path: "/organisations/{north}/activity?member={zed}", want: 422, code: "unknown_member"},
	{as: "cy", method: "GET", path: "/organisations/{north}/activity", want: 403},
	{as: "zed", method: "GET", path: "/organisations/{north}/activity", want: 404},

	// Projects: admins create; a name gives an address, unique in the
	// organisation; a client chooses no id (US-R043).
	{as: "ada", method: "POST", path: "/organisations/{north}/projects", body: `{"name":""}`, want: 400},
	{as: "ada", method: "POST", path: "/organisations/{north}/projects", body: `{"name":"Site","id":"{ada}"}`, want: 400},
	{as: "ada", method: "POST", path: "/organisations/{north}/projects", body: `{"name":"Site","siteUrl":"ftp://x"}`, want: 400, code: "invalid_site_url"},
	{as: "ada", method: "POST", path: "/organisations/{north}/projects", body: `{"name":"Site","locales":["?"]}`, want: 400, code: "invalid_locales"},
	{as: "ada", method: "POST", path: "/organisations/{north}/projects", body: `{"name":"Site","componentsFrom":"{ada}"}`, want: 409, code: "source_not_found"},
	{as: "cy", method: "POST", path: "/organisations/{north}/projects", body: `{"name":"Site"}`, want: 403},
	{as: "zed", method: "POST", path: "/organisations/{north}/projects", body: `{"name":"Site"}`, want: 404},
	{as: "ada", method: "POST", path: "/organisations/{north}/projects", body: `{"name":"Site"}`, want: 201, keep: "site", has: map[string]any{"slug": "site", "role": "admin", "via": "direct"}},
	{as: "bo", method: "POST", path: "/organisations/{north}/projects", body: `{"name":"Site"}`, want: 201, keep: "second", has: map[string]any{"slug": "site-2"}},
	{as: "ada", method: "POST", path: "/organisations/{north}/projects", body: `{"name":"X","slug":"site"}`, want: 409, code: "address_taken"},
	{as: "bo", method: "GET", path: "/projects/{site}", want: 200, has: map[string]any{"role": "admin", "via": "organisation"}},
	{as: "cy", method: "GET", path: "/projects/{site}", want: 404},
	{as: "cy", method: "GET", path: "/organisations/{north}/projects", want: 200, list: "projects:"},

	// Project members.
	{as: "ada", method: "PUT", path: "/projects/{site}/members/{zed}", body: `{"role":"viewer"}`, want: 409},
	{as: "ada", method: "PUT", path: "/projects/{site}/members/{cy}", body: `{"role":"reviewer"}`, want: 200, has: map[string]any{"role": "reviewer", "via": "direct"}},
	{as: "ada", method: "PUT", path: "/projects/{site}/members/{cy}", body: `{"role":"developer"}`, want: 200, has: map[string]any{"role": "developer", "via": "direct"}},
	{as: "cy", method: "PUT", path: "/projects/{site}/members/{cy}", body: `{"role":"admin"}`, want: 403},
	{as: "cy", method: "GET", path: "/projects/{site}/members", want: 403},
	{as: "cy", method: "PATCH", path: "/projects/{site}", body: `{"name":"Mine"}`, want: 403},
	{as: "cy", method: "GET", path: "/organisations/{north}/projects", want: 200, list: "projects: Site"},
	{as: "ada", method: "DELETE", path: "/projects/{site}/members/{bo}", want: 409},
	// Nobody changes what the owner may do, nor takes them off (US-R315,
	// US-R316): their access comes from the organisation.
	{as: "bo", method: "PUT", path: "/projects/{site}/members/{ada}", body: `{"role":"viewer"}`, want: 200, has: map[string]any{"role": "admin", "via": "organisation"}},
	{as: "bo", method: "DELETE", path: "/projects/{site}/members/{ada}", want: 204},
	{as: "bo", method: "DELETE", path: "/projects/{site}/members/{ada}", want: 409},
	{as: "ada", method: "GET", path: "/projects/{site}", want: 200, has: map[string]any{"role": "admin", "via": "organisation"}},
	// An admin may lower their own role, also as the last one with it.
	{as: "ada", method: "PUT", path: "/projects/{site}/members/{cy}", body: `{"role":"admin"}`, want: 200},
	{as: "cy", method: "PUT", path: "/projects/{site}/members/{cy}", body: `{"role":"editor"}`, want: 200, has: map[string]any{"role": "editor", "via": "direct"}},
	{as: "cy", method: "PUT", path: "/projects/{site}/members/{cy}", body: `{"role":"admin"}`, want: 403},
	// Who is taken off one project keeps the others and the organisation.
	{as: "ada", method: "PUT", path: "/projects/{second}/members/{cy}", body: `{"role":"viewer"}`, want: 200},
	{as: "ada", method: "DELETE", path: "/projects/{site}/members/{cy}", want: 204},
	{as: "cy", method: "GET", path: "/projects/{site}", want: 404},
	{as: "cy", method: "GET", path: "/projects/{second}", want: 200, has: map[string]any{"role": "viewer"}},
	{as: "cy", method: "GET", path: "/organisations/{north}", want: 200, has: map[string]any{"role": "member"}},
	{as: "ada", method: "DELETE", path: "/projects/{second}/members/{cy}", want: 204},
	{as: "ada", method: "PUT", path: "/projects/{site}/members/{cy}", body: `{"role":"developer"}`, want: 200},
	{as: "ada", method: "PATCH", path: "/projects/{site}", body: `{"name":"Front","slug":"front"}`, want: 200, has: map[string]any{"name": "Front", "slug": "front"}},
	{as: "ada", method: "PATCH", path: "/projects/{second}", body: `{"slug":"site"}`, want: 409, code: "address_taken"},

	// Delete and restore: the owner, with the address typed back.
	{as: "bo", method: "DELETE", path: "/projects/{site}?confirm=front", want: 403},
	{as: "ada", method: "DELETE", path: "/projects/{site}?confirm=site", want: 400},
	{as: "ada", method: "DELETE", path: "/projects/{site}?confirm=front", want: 204},
	{as: "ada", method: "GET", path: "/projects/{site}", want: 404},
	{as: "bo", method: "GET", path: "/organisations/{north}/projects?deleted=only", want: 403},
	{as: "ada", method: "GET", path: "/organisations/{north}/projects?deleted=only", want: 200, list: "projects: Front"},
	{as: "ada", method: "GET", path: "/organisations/{north}/projects", want: 200, list: "projects: Site"},
	{as: "ada", method: "DELETE", path: "/organisations/{north}?confirm=south", want: 409},

	// Leaving takes the project roles along, and a restore gives none back.
	{as: "cy", method: "DELETE", path: "/organisations/{north}/members/{cy}", want: 200, has: map[string]any{"membershipRemoved": true, "projectsRemoved": 1.0}},
	{as: "ada", method: "POST", path: "/projects/{site}/restore", want: 200},
	{as: "ada", method: "POST", path: "/projects/{site}/restore", want: 409},
	{as: "setup", path: "cy joins {north} as member"},
	{as: "cy", method: "GET", path: "/projects/{site}", want: 404},

	// A blocked member is told so, and only by that organisation.
	{as: "ada", method: "POST", path: "/organisations/{north}/members/{bo}/disable", want: 200, has: map[string]any{"status": "disabled"}},
	{as: "bo", method: "GET", path: "/organisations/{north}", want: 403},
	{as: "bo", method: "GET", path: "/organisations/{bos}", want: 200},

	// A deleted organisation takes no project (US-R043) until it is restored.
	{as: "bo", method: "DELETE", path: "/organisations/{bos}?confirm=north-2", want: 204},
	{as: "bo", method: "GET", path: "/organisations/{bos}", want: 404},
	{as: "bo", method: "POST", path: "/organisations/{bos}/projects", body: `{"name":"Late"}`, want: 409, code: "organisation_deleted"},
	{as: "cy", method: "POST", path: "/organisations/{bos}/projects", body: `{"name":"Late"}`, want: 403},
	{as: "zed", method: "POST", path: "/organisations/{bos}/projects", body: `{"name":"Late"}`, want: 404},
	{as: "bo", method: "GET", path: "/organisations?deleted=only", want: 200, list: "organisations: North"},
	{as: "bo", method: "POST", path: "/organisations/{bos}/restore", want: 200},
	{as: "bo", method: "POST", path: "/organisations/{bos}/restore", want: 409},

	// Whom one may add (US-R029, US-R069): the caller is an active owner or admin
	// of an organisation that is not deleted, and the person is in it. Zed shares
	// North alone with Bo, and West alone with Eve.
	{as: "zed", method: "POST", path: "/organisations", body: `{"name":"East"}`, want: 201, keep: "east"},
	{as: "setup", path: "zed joins {north} as member"},
	{as: "zed", method: "POST", path: "/organisations/{east}/members", body: `{"personId":"{bo}","role":"member"}`, want: 404},
	{as: "ada", method: "PUT", path: "/organisations/{north}/members/{zed}", body: `{"role":"admin"}`, want: 200},
	{as: "ada", method: "POST", path: "/organisations/{north}/members/{zed}/disable", want: 200},
	{as: "zed", method: "POST", path: "/organisations/{east}/members", body: `{"personId":"{bo}","role":"member"}`, want: 404},
	{as: "ada", method: "POST", path: "/organisations/{north}/members/{zed}/enable", want: 200},
	{as: "zed", method: "POST", path: "/organisations/{east}/members", body: `{"personId":"{bo}","role":"member"}`, want: 201},
	{as: "ada", method: "POST", path: "/organisations", body: `{"name":"West"}`, want: 201, keep: "west"},
	{as: "zed", method: "POST", path: "/organisations", body: `{"name":"Late"}`, want: 201, keep: "late"},
	{as: "setup", path: "zed joins {west} as admin"},
	{as: "setup", path: "eve joins {west} as member"},
	{as: "ada", method: "DELETE", path: "/organisations/{west}?confirm=west", want: 204},
	{as: "zed", method: "POST", path: "/organisations/{late}/members", body: `{"personId":"{eve}","role":"member"}`, want: 404},
	{as: "ada", method: "POST", path: "/organisations/{west}/restore", want: 200},
	{as: "zed", method: "POST", path: "/organisations/{late}/members", body: `{"personId":"{eve}","role":"member"}`, want: 201},
}

// contractBackend is the routes over one of the stores.
type contractBackend struct {
	h http.Handler
	// join makes a person a member, past the rule that one adds only people
	// one works with; in use a person joins by accepting an invitation.
	join func(org, person, role string)
}

var placeholder = regexp.MustCompile(`\{[a-z]+\}`)

func checkContract(t *testing.T, b contractBackend) {
	t.Helper()
	ids := map[string]string{}
	fill := func(s string) string {
		return placeholder.ReplaceAllStringFunc(s, func(name string) string {
			id, ok := ids[name[1:len(name)-1]]
			if !ok {
				t.Fatalf("no %s yet", name)
			}
			return id
		})
	}
	for _, s := range contractSteps {
		if s.as == "setup" {
			w := strings.Fields(fill(s.path)) // <person> joins <org> as <role>
			b.join(w[2], ids[w[0]], w[4])
			continue
		}
		req := httptest.NewRequest(s.method, "/api/v1"+fill(s.path), strings.NewReader(fill(s.body)))
		req.Header.Set("Authorization", "Bearer "+s.as)
		rec := httptest.NewRecorder()
		b.h.ServeHTTP(rec, req)
		what := s.as + " " + s.method + " " + s.path + " " + s.body
		var got map[string]any
		if body, _ := io.ReadAll(rec.Body); len(bytes.TrimSpace(body)) > 0 {
			if err := json.Unmarshal(body, &got); err != nil {
				t.Fatalf("%s: %v in %s", what, err, body)
			}
		}
		code, _ := got["code"].(string)
		if rec.Code != s.want || code != s.code {
			t.Fatalf("%s = %d %v, want %d %q", what, rec.Code, got, s.want, s.code)
		}
		for k, want := range s.has {
			if got[k] != want {
				t.Errorf("%s: %s = %v, want %v", what, k, got[k], want)
			}
		}
		if s.list != "" {
			field, names, _ := strings.Cut(s.list, ":")
			checkNames(t, what, got[field], names)
		}
		if s.keep != "" {
			if p, ok := got["person"].(map[string]any); ok {
				got = p
			}
			ids[s.keep], _ = got["id"].(string)
		}
	}
}

func checkNames(t *testing.T, what string, list any, want string) {
	t.Helper()
	items, ok := list.([]any)
	if !ok {
		t.Errorf("%s: no list, but %v", what, list)
	}
	names := []string{}
	for _, it := range items {
		name, _ := it.(map[string]any)["name"].(string)
		names = append(names, name)
	}
	slices.Sort(names)
	if got := strings.Join(names, ", "); got != strings.TrimSpace(want) {
		t.Errorf("%s: lists %q, want %q", what, got, want)
	}
}

// contractVerifier takes the bearer token for the person's sub.
type contractVerifier struct{}

func (contractVerifier) Verify(_ context.Context, token string) (auth.Actor, error) {
	return auth.Actor{Sub: token, Issuer: "https://idp.test", DisplayName: strings.ToUpper(token)}, nil
}

func TestManagementContractInMemory(t *testing.T) {
	f := orgs.NewFake()
	h := httpapi.NewRouter(httpapi.Deps{
		Store: content.NewMemoryStore(), Verifier: contractVerifier{}, Users: f,
		Orgs: &orgs.API{Store: f, Creation: orgs.CreationOpen},
	})
	checkContract(t, contractBackend{h: h, join: f.Join})
}
