package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/30blackbirds/resotone/internal/schema"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/gettingstarted"
	"github.com/30blackbirds/resotone/internal/media"
	"github.com/30blackbirds/resotone/internal/settings"
	"github.com/30blackbirds/resotone/internal/webhooks"
)

// The role table is the only way onto the mux, so this is the whole surface.
// A new route without a deliberate role fails here.
func TestEveryRouteHasARole(t *testing.T) {
	routes := (&Handlers{}).Routes()
	if len(routes) != 163 {
		t.Fatalf("route table has %d routes; update this count when you add one, after choosing its role", len(routes))
	}
	seen := map[string]bool{}
	for _, rt := range routes {
		if rt.MinRole == auth.RoleNone {
			t.Errorf("%s has no role", rt.Pattern)
		}
		if seen[rt.Pattern] {
			t.Errorf("%s registered twice", rt.Pattern)
		}
		seen[rt.Pattern] = true
		// Reads are viewer. Anything that is not a GET needs more. The
		// deliberate exceptions, even to read: the user and invitation routes
		// carry personal data (names, emails, subjects) and need admin; a
		// webhook target's URL can carry a deploy hook's token, and API keys
		// must not be listed or made by a key (at most publisher), so those
		// need developer, who shapes the site but manages no people.
		isRead := strings.HasPrefix(rt.Pattern, "GET ")
		isAdminOnly := strings.Contains(rt.Pattern, " /api/v1/users") || strings.Contains(rt.Pattern, " /api/v1/invitations") ||
			strings.Contains(rt.Pattern, " /api/v1/exports") || // an archive holds the whole project
			rt.Pattern == "GET /api/v1/activity.csv" || // who did what, to take away
			strings.HasPrefix(rt.Pattern, "GET /api/v1/usage") // what the project uses, and may cost
		// A Publisher may start a build, from a list that has no address.
		isBuildStart := rt.Pattern == "POST /api/v1/webhooks/{id}/run" || rt.Pattern == "GET /api/v1/webhook-status"
		if isBuildStart && rt.MinRole != auth.RolePublisher {
			t.Errorf("%s must be publisher, got %v", rt.Pattern, rt.MinRole)
		}
		isDeveloper := (strings.Contains(rt.Pattern, " /api/v1/webhooks") && !isBuildStart) || strings.Contains(rt.Pattern, " /api/v1/api-keys") ||
			(strings.HasPrefix(rt.Pattern, "PUT /api/v1/settings") && rt.Pattern != "PUT /api/v1/settings/approval")
		// Turning the approval rule on or off decides who can publish.
		isAdminOnly = isAdminOnly || rt.Pattern == "PUT /api/v1/settings/approval"
		if isAdminOnly && rt.MinRole != auth.RoleAdmin {
			t.Errorf("%s must be admin only, got %v", rt.Pattern, rt.MinRole)
		}
		if isDeveloper && rt.MinRole != auth.RoleDeveloper {
			t.Errorf("%s must be developer, got %v", rt.Pattern, rt.MinRole)
		}
		isAdminOnly = isAdminOnly || isDeveloper
		if isRead && !isAdminOnly && !isBuildStart && rt.MinRole != auth.RoleViewer {
			t.Errorf("%s is a read but needs %v", rt.Pattern, rt.MinRole)
		}
		// A Viewer may comment and reply (US-R124, C23); resolving checks for an
		// Editor or the comment's author in the handler.
		// The preview token (US-R375) and the preview envelope are POSTs that
		// write nothing.
		isComment := strings.Contains(rt.Pattern, "/comments")
		isPreview := rt.Pattern == "POST /api/v1/preview-token" || rt.Pattern == "POST /api/v1/preview/envelope"
		// What is in a person's own menu bar is theirs.
		isOwn := rt.Pattern == "PUT /api/v1/getting-started/dismissed"
		if !isRead && !isComment && !isPreview && !isOwn && rt.MinRole == auth.RoleViewer {
			t.Errorf("%s writes but is open to viewer", rt.Pattern)
		}
	}
}

// The person routes need a person, not a project role: each checks the
// caller's role in what it names. They must never carry a project role, which
// would let a project role stand in for an organisation one.
func TestPersonRoutesNeedNoProjectRole(t *testing.T) {
	routes := (&Handlers{}).PersonRoutes()
	if len(routes) != 44 {
		t.Fatalf("person route table has %d routes; update this count when you add one", len(routes))
	}
	project := map[string]bool{}
	for _, rt := range (&Handlers{}).Routes() {
		project[rt.Pattern] = true
	}
	for _, rt := range routes {
		if rt.MinRole != auth.RoleNone {
			t.Errorf("%s carries project role %v", rt.Pattern, rt.MinRole)
		}
		if project[rt.Pattern] {
			t.Errorf("%s is in both tables", rt.Pattern)
		}
	}
}

// fixedVerifier returns one actor for any bearer token.
type fixedVerifier struct{ actor auth.Actor }

func (f fixedVerifier) Verify(context.Context, string) (auth.Actor, error) {
	if f.actor.Sub == "" {
		return auth.Actor{}, errors.New("no")
	}
	return f.actor, nil
}

// Through the real router: the role gate sits in front of the handler, so a
// viewer is refused a settings write with 403 BEFORE the handler runs, and an
// admin reaches the handler (which then answers for itself — anything but our
// 403 body proves the gate let it through).
func TestRouterEnforcesRoles(t *testing.T) {
	const tenant = "11111111-1111-1111-1111-111111111111"
	cases := []struct {
		role       auth.Role
		method     string
		path       string
		wantGated  bool
		wantStatus int
	}{
		{auth.RoleViewer, http.MethodPut, "/api/v1/settings", true, http.StatusForbidden},
		{auth.RoleEditor, http.MethodPut, "/api/v1/settings/preview", true, http.StatusForbidden},
		{auth.RolePublisher, http.MethodPut, "/api/v1/settings/preview-addresses", true, http.StatusForbidden},
		{auth.RoleEditor, http.MethodPost, "/api/v1/documents/x/publish", true, http.StatusForbidden},
		{auth.RoleEditor, http.MethodPost, "/api/v1/documents/x/unpublish", true, http.StatusForbidden},
		{auth.RoleViewer, http.MethodPost, "/api/v1/documents", true, http.StatusForbidden},
		// US-R125 and US-R126: a Viewer does none of it, and only a Publisher
		// deletes for good.
		{auth.RoleViewer, http.MethodDelete, "/api/v1/documents/x", true, http.StatusForbidden},
		{auth.RoleViewer, http.MethodPost, "/api/v1/documents/x/restore", true, http.StatusForbidden},
		{auth.RoleViewer, http.MethodPost, "/api/v1/documents/x/duplicate", true, http.StatusForbidden},
		{auth.RoleViewer, http.MethodPost, "/api/v1/documents/x/rename", true, http.StatusForbidden},
		{auth.RoleViewer, http.MethodPatch, "/api/v1/documents/x", true, http.StatusForbidden},
		{auth.RoleViewer, http.MethodDelete, "/api/v1/documents/x/permanent", true, http.StatusForbidden},
		{auth.RoleEditor, http.MethodDelete, "/api/v1/documents/x/permanent", true, http.StatusForbidden},
		{auth.RolePublisher, http.MethodDelete, "/api/v1/documents/x/permanent", false, 0},
		{auth.RoleEditor, http.MethodPost, "/api/v1/documents/x/restore", false, 0},
		{auth.RoleNone, http.MethodGet, "/api/v1/schema", true, http.StatusForbidden},
		{auth.RoleAdmin, http.MethodPut, "/api/v1/settings", false, 0},
		{auth.RoleViewer, http.MethodGet, "/api/v1/schema", false, 0},
		// US-R292: a Viewer reads Media and changes nothing; an Editor
		// changes anything, deleting included.
		{auth.RoleViewer, http.MethodPost, "/api/v1/assets", true, http.StatusForbidden},
		{auth.RoleViewer, http.MethodPatch, "/api/v1/assets/x", true, http.StatusForbidden},
		{auth.RoleViewer, http.MethodPut, "/api/v1/assets/x/content", true, http.StatusForbidden},
		{auth.RoleViewer, http.MethodDelete, "/api/v1/assets/x", true, http.StatusForbidden},
		{auth.RoleViewer, http.MethodPost, "/api/v1/asset-folders", true, http.StatusForbidden},
		{auth.RoleViewer, http.MethodPatch, "/api/v1/asset-folders/x", true, http.StatusForbidden},
		{auth.RoleViewer, http.MethodDelete, "/api/v1/asset-folders/x", true, http.StatusForbidden},
		{auth.RoleViewer, http.MethodGet, "/api/v1/assets/x/usage", false, 0},
		{auth.RoleViewer, http.MethodGet, "/api/v1/assets/x/original", false, 0},
		{auth.RoleViewer, http.MethodGet, "/api/v1/asset-folders", false, 0},
		{auth.RoleEditor, http.MethodDelete, "/api/v1/assets/x", false, 0},
		{auth.RoleEditor, http.MethodPost, "/api/v1/assets/x/restore", false, 0},
		// US-R123, US-R126: an Editor makes, renames and deletes folders of
		// pages; a Viewer reads them.
		{auth.RoleViewer, http.MethodPost, "/api/v1/document-folders", true, http.StatusForbidden},
		{auth.RoleViewer, http.MethodPatch, "/api/v1/document-folders/x", true, http.StatusForbidden},
		{auth.RoleViewer, http.MethodDelete, "/api/v1/document-folders/x", true, http.StatusForbidden},
		{auth.RoleViewer, http.MethodPut, "/api/v1/documents/x/draft", true, http.StatusForbidden},
		{auth.RoleViewer, http.MethodGet, "/api/v1/document-folders", false, 0},
		{auth.RoleEditor, http.MethodPost, "/api/v1/document-folders", false, 0},
		{auth.RoleEditor, http.MethodPatch, "/api/v1/document-folders/x", false, 0},
		{auth.RoleEditor, http.MethodDelete, "/api/v1/document-folders/x", false, 0},
		// Global settings (US-R150-R155): a Viewer reads, an Editor saves, a
		// Publisher publishes, and adding or renaming a navigation is an Admin's.
		{auth.RoleViewer, http.MethodPut, "/api/v1/globals/General/draft", true, http.StatusForbidden},
		{auth.RoleEditor, http.MethodPost, "/api/v1/globals/General/publish", true, http.StatusForbidden},
		{auth.RolePublisher, http.MethodPost, "/api/v1/globals", true, http.StatusForbidden},
		{auth.RoleDeveloper, http.MethodPost, "/api/v1/globals", false, 0},
		{auth.RoleDeveloper, http.MethodPatch, "/api/v1/globals/Header", true, http.StatusForbidden},
		{auth.RoleDeveloper, http.MethodDelete, "/api/v1/globals/Header", true, http.StatusForbidden},
		{auth.RoleViewer, http.MethodGet, "/api/v1/globals", false, 0},
		{auth.RoleEditor, http.MethodPut, "/api/v1/globals/General/draft", false, 0},
		{auth.RoleViewer, http.MethodPost, "/api/v1/globals/General/discard", true, http.StatusForbidden},
		// A Viewer sees the page in the editor; only who types asks for the
		// rules a body breaks.
		{auth.RoleViewer, http.MethodPost, "/api/v1/preview/envelope", false, 0},
		{auth.RoleNone, http.MethodPost, "/api/v1/preview/envelope", true, http.StatusForbidden},
		{auth.RoleViewer, http.MethodPost, "/api/v1/problems", true, http.StatusForbidden},
		{auth.RoleEditor, http.MethodPost, "/api/v1/problems", false, 0},
	}
	for _, tc := range cases {
		t.Run(tc.role.String()+" "+tc.method+" "+tc.path, func(t *testing.T) {
			h := NewRouter(Deps{Verifier: fixedVerifier{auth.Actor{Sub: "u", Tenant: tenant, Role: tc.role}}})
			r := httptest.NewRequest(tc.method, tc.path, strings.NewReader("{}"))
			r.Header.Set("Authorization", "Bearer x")
			w := httptest.NewRecorder()
			func() {
				// A handler reached with nil deps may panic; that still proves
				// the gate let the request through.
				defer func() { _ = recover() }()
				h.ServeHTTP(w, r)
			}()
			gated := w.Code == http.StatusForbidden && strings.Contains(w.Body.String(), "requires role")
			if gated != tc.wantGated {
				t.Fatalf("gated = %v (status %d, body %q), want %v", gated, w.Code, w.Body.String(), tc.wantGated)
			}
			if tc.wantGated && w.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d", w.Code, tc.wantStatus)
			}
		})
	}
}

// A role is not a tenant. An actor that passes the role gate but carries no
// tenant, or a tenant that is not a UUID, is still refused by the handler —
// the two checks are independent, and passing one must not imply the other.
func TestRoleWithoutValidTenantIsRefused(t *testing.T) {
	cases := []struct{ tenant, want string }{
		{"", "no tenant in context"},
		{"acme", "invalid tenant"},
	}
	for _, tc := range cases {
		t.Run("tenant="+tc.tenant, func(t *testing.T) {
			h := NewRouter(Deps{Verifier: fixedVerifier{auth.Actor{Sub: "u", Tenant: tc.tenant, Role: auth.RoleAdmin}}})
			r := httptest.NewRequest(http.MethodGet, "/api/v1/documents", nil)
			r.Header.Set("Authorization", "Bearer x")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), tc.want) {
				t.Fatalf("status %d body %q, want 403 %q", w.Code, w.Body.String(), tc.want)
			}
		})
	}
}

// Every route, through the real router, with an admin whose token carries no
// usable tenant: none of them may answer, and each must refuse BECAUSE of the
// tenant — exactly 403 with the tenant message, not just any error. A route
// that forgot its tenant check and then failed on something else (a 404 for a
// document under the nil tenant, a 400 on the body) would pass a looser test.
//
// [sikkerhed]'s condition on auth#182 (ClickUp 1amk32fku5x): auth only issues
// org from the server's session and member table, so a client can at worst get
// NO org — which is only safe if every route refuses that. Two forms are
// checked: no org at all, and an org that is not a UUID. The second is the
// real shape [auth] measured for a non-content org (BetterAuth's default ids),
// e.g. an editor whose active org is the root org.
func TestNoRouteServesATenantlessActor(t *testing.T) {
	mediaSvc := media.NewService(media.NewMemoryStore(), media.NewMemoryBackend(), media.NewURLBuilder("https://cdn.test"))
	// Tenant-free by design: these answer about the CMS itself (a doc-type's
	// schema) or a third party (a video URL), never about a tenant's content.
	tenantFree := map[string]bool{
		"GET /api/v1/schema/{type}": true,
		"GET /api/v1/video/embed":   true,
		"GET /api/v1/video/resolve": true,
		"GET /api/v1/field-types":   true,
	}
	for _, tc := range []struct{ name, tenant, want string }{
		{"no org", "", `{"error":"no tenant in context"}`},
		{"non-UUID org", "MICf4sccklrys2eMgfww7XVOoA3uQqQL", `{"error":"invalid tenant"}`},
	} {
		h := NewRouter(Deps{
			Store:          content.NewMemoryStore(),
			Schemas:        schema.Static{R: mustRegistry(t)},
			Media:          mediaSvc,
			Video:          media.NewVimeoProvider(),
			Settings:       settings.NewMemoryStore(),
			UserAdmin:      failingUsers{},
			GettingStarted: gettingstarted.NewMemoryStore(),
			Webhooks:       webhooks.NewService(webhooks.NewMemoryStore(), nil),
			Verifier:       fixedVerifier{auth.Actor{Sub: "u", Tenant: tc.tenant, Role: auth.RoleAdmin}},
		})
		checked := 0
		for _, rt := range (&Handlers{}).Routes() {
			if tenantFree[rt.Pattern] {
				continue
			}
			checked++
			method, path, _ := strings.Cut(rt.Pattern, " ")
			path = strings.NewReplacer("{id}", "00000000-0000-0000-0000-000000000001", "{type}", "post",
				"{slug}", "hello", "{version}", "1", "{commentId}", "00000000-0000-0000-0000-000000000002", "{field}", "x").Replace(path)
			t.Run(tc.name+" "+rt.Pattern, func(t *testing.T) {
				r := httptest.NewRequest(method, path, strings.NewReader("{}"))
				r.Header.Set("Authorization", "Bearer x")
				w := httptest.NewRecorder()
				h.ServeHTTP(w, r)
				if body := strings.TrimSpace(w.Body.String()); w.Code != http.StatusForbidden || body != tc.want {
					t.Fatalf("status %d body %q; want 403 %s", w.Code, body, tc.want)
				}
			})
		}
		// The route table has 163 routes (TestEveryRouteHasARole); 4 are
		// tenant-free. A cell that walked none would pass on nothing.
		if checked != 159 {
			t.Fatalf("%s: checked %d routes, want 159", tc.name, checked)
		}
	}
}
