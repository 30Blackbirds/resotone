package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/webhooks"
)

const webhookTestKey = "0123456789abcdef0123456789abcdef-not-a-real-key"

func webhookService(t *testing.T, withKey bool) *webhooks.Service {
	t.Helper()
	var sealer *webhooks.Sealer
	if withKey {
		var err error
		if sealer, err = webhooks.NewSealer(webhookTestKey); err != nil {
			t.Fatal(err)
		}
	}
	svc := webhooks.NewService(webhooks.NewMemoryStore(), sealer)
	svc.KnownType = func(_ context.Context, _ uuid.UUID, n string) bool { return n == "post" || n == "page" }
	return svc
}

func webhookRequest(t *testing.T, svc *webhooks.Service, tenant string, role auth.Role, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	h := NewRouter(Deps{Webhooks: svc, Verifier: fixedVerifier{auth.Actor{Sub: "u", Tenant: tenant, Role: role}}})
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer x")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

const webhookBody = `{"name":"Rebuild","url":"https://hooks.example.org/build","events":["published","deleted"]}`

func createWebhook(t *testing.T, svc *webhooks.Service, tenant, body string) webhooks.Target {
	t.Helper()
	w := webhookRequest(t, svc, tenant, auth.RoleAdmin, "POST", "/api/v1/webhooks", body)
	if w.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", w.Code, w.Body.String())
	}
	var out webhooks.Target
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// Only an admin gets in, reads included, and nothing is stored for anyone else.
func TestWebhookRoutesAreAdminOnly(t *testing.T) {
	svc := webhookService(t, true)
	existing := createWebhook(t, svc, tenantA, webhookBody)
	routes := []struct{ method, path, body string }{
		{"GET", "/api/v1/webhooks", ""},
		{"POST", "/api/v1/webhooks", webhookBody},
		{"GET", "/api/v1/webhooks/" + existing.ID.String(), ""},
		{"PUT", "/api/v1/webhooks/" + existing.ID.String(), webhookBody},
		{"DELETE", "/api/v1/webhooks/" + existing.ID.String(), ""},
	}
	for _, role := range []auth.Role{auth.RoleNone, auth.RoleViewer, auth.RoleEditor, auth.RolePublisher} {
		for _, rt := range routes {
			w := webhookRequest(t, svc, tenantA, role, rt.method, rt.path, rt.body)
			if w.Code != http.StatusForbidden || strings.Contains(w.Body.String(), "hooks.example.org") {
				t.Errorf("%v %s %s = %d %s; want 403 and no target", role, rt.method, rt.path, w.Code, w.Body.String())
			}
		}
	}
	if list, _ := svc.List(t.Context(), mustTenant(t, tenantA)); len(list) != 1 {
		t.Fatalf("after the refused requests the tenant has %d targets, want the 1 it had", len(list))
	}
	for _, rt := range routes { // positive control: the same routes work for an admin
		if w := webhookRequest(t, svc, tenantA, auth.RoleAdmin, rt.method, rt.path, rt.body); w.Code >= 300 {
			t.Errorf("admin %s %s = %d %s", rt.method, rt.path, w.Code, w.Body.String())
		}
	}
}

func TestWebhookCRUD(t *testing.T) {
	svc := webhookService(t, true)
	created := createWebhook(t, svc, tenantA, `{"name":"Rebuild","url":"https://hooks.example.org/build",
		"events":["published"],"contentTypes":["post"],"bodyMode":"empty","enabled":false,
		"secret":"signing-value-for-tests-wxyz","headerName":"Authorization","headerValue":"header-value-for-tests-9876"}`)
	if created.Enabled || created.BodyMode != "empty" || !created.HasSecret || created.SecretHint != "…wxyz" ||
		created.HeaderName != "Authorization" || created.HeaderHint != "…9876" {
		t.Fatalf("created = %+v", created)
	}

	w := webhookRequest(t, svc, tenantA, auth.RoleAdmin, "GET", "/api/v1/webhooks", "")
	if w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("list = %d, Cache-Control %q", w.Code, w.Header().Get("Cache-Control"))
	}
	var list struct {
		Webhooks        []webhooks.Target `json:"webhooks"`
		Events          []string          `json:"events"`
		CanStoreSecrets bool              `json:"canStoreSecrets"`
		MaxWebhooks     int               `json:"maxWebhooks"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if len(list.Webhooks) != 1 || !slices.Equal(list.Events, webhooks.Events) || !list.CanStoreSecrets || list.MaxWebhooks != webhooks.MaxTargets {
		t.Fatalf("list = %+v", list)
	}

	path := "/api/v1/webhooks/" + created.ID.String()
	w = webhookRequest(t, svc, tenantA, auth.RoleAdmin, "PUT", path,
		`{"name":"Renamed","url":"https://hooks.example.org/other","events":["deleted"],"headerName":"Authorization"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("update = %d %s", w.Code, w.Body.String())
	}
	var updated webhooks.Target
	_ = json.Unmarshal(w.Body.Bytes(), &updated)
	if updated.Name != "Renamed" || updated.URL != "https://hooks.example.org/other" || updated.BodyMode != "json" ||
		!updated.HasSecret || updated.HeaderHint != "…9876" || updated.Enabled {
		t.Fatalf("updated = %+v", updated)
	}

	w = webhookRequest(t, svc, tenantA, auth.RoleAdmin, "GET", path, "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"name":"Renamed"`) {
		t.Fatalf("get = %d %s", w.Code, w.Body.String())
	}
	if w = webhookRequest(t, svc, tenantA, auth.RoleAdmin, "DELETE", path, ""); w.Code != http.StatusNoContent {
		t.Fatalf("delete = %d", w.Code)
	}
	if w = webhookRequest(t, svc, tenantA, auth.RoleAdmin, "GET", path, ""); w.Code != http.StatusNotFound {
		t.Fatalf("get after delete = %d", w.Code)
	}
}

// No response on any route holds the secret or the header value.
func TestWebhookResponsesNeverHoldTheSecrets(t *testing.T) {
	svc := webhookService(t, true)
	const secret, token = "signing-SECRETSECRET-for-tests", "header-TOKENTOKEN-for-tests"
	body := `{"name":"R","url":"https://hooks.example.org/b","events":["published"],"secret":"` + secret +
		`","headerName":"Authorization","headerValue":"` + token + `"}`
	w := webhookRequest(t, svc, tenantA, auth.RoleAdmin, "POST", "/api/v1/webhooks", body)
	var created webhooks.Target
	_ = json.Unmarshal(w.Body.Bytes(), &created)
	path := "/api/v1/webhooks/" + created.ID.String()
	answers := []*httptest.ResponseRecorder{
		w,
		webhookRequest(t, svc, tenantA, auth.RoleAdmin, "GET", "/api/v1/webhooks", ""),
		webhookRequest(t, svc, tenantA, auth.RoleAdmin, "GET", path, ""),
		webhookRequest(t, svc, tenantA, auth.RoleAdmin, "PUT", path, body),
		// A refused update: the error must not echo what was sent.
		webhookRequest(t, svc, tenantA, auth.RoleAdmin, "PUT", path, strings.Replace(body, `"published"`, `"nope"`, 1)),
	}
	for i, a := range answers {
		for _, leak := range []string{"SECRETSECRET", "TOKENTOKEN", "ealed"} {
			if strings.Contains(a.Body.String(), leak) {
				t.Errorf("answer %d holds %q: %s", i, leak, a.Body.String())
			}
		}
	}
	// Control: the value is stored, so the absence above is not an empty store.
	stored, err := svc.Get(t.Context(), mustTenant(t, tenantA), created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := svc.Secret(stored); got != secret {
		t.Fatalf("stored secret = %q", got)
	}
}

func TestWebhookErrors(t *testing.T) {
	withKey, noKey := webhookService(t, true), webhookService(t, false)
	existing := createWebhook(t, withKey, tenantA, webhookBody)
	const missing = "/api/v1/webhooks/00000000-0000-0000-0000-0000000000ee"
	cases := []struct {
		name, method, path, body string
		svc                      *webhooks.Service
		want                     int
		message                  string
	}{
		{"bad id", "GET", "/api/v1/webhooks/nope", "", withKey, 400, "invalid webhook id"},
		{"unknown id get", "GET", missing, "", withKey, 404, "no such webhook"},
		{"unknown id put", "PUT", missing, webhookBody, withKey, 404, "no such webhook"},
		{"unknown id delete", "DELETE", missing, "", withKey, 404, "no such webhook"},
		{"bad json", "POST", "/api/v1/webhooks", `{`, withKey, 400, "invalid JSON body"},
		{"unknown field", "POST", "/api/v1/webhooks", `{"name":"x","tenantId":"y"}`, withKey, 400, "invalid JSON body"},
		{"tries of its own (US-R335 AC-5)", "POST", "/api/v1/webhooks", strings.Replace(webhookBody, "{", `{"maxAttempts":2,`, 1), withKey, 400, "invalid JSON body"},
		{"http url", "POST", "/api/v1/webhooks", `{"name":"x","url":"http://a.example/","events":["published"]}`, withKey, 400, "url must be https"},
		{"unknown type", "POST", "/api/v1/webhooks", `{"name":"x","url":"https://a.example/","events":["published"],"contentTypes":["nope"]}`, withKey, 400, "unknown content type"},
		{"bad update", "PUT", "/api/v1/webhooks/" + existing.ID.String(), `{"name":"x","url":"https://a.example/","events":[]}`, withKey, 400, "events must name"},
		{"secret without a key", "POST", "/api/v1/webhooks", `{"name":"x","url":"https://a.example/","events":["published"],"secret":"signing-value-for-tests"}`, noKey, 409, "RESONANS_WEBHOOK_KEY"},
		{"not wired", "GET", "/api/v1/webhooks", "", nil, 501, "webhooks not configured"},
		{"not wired by id", "GET", missing, "", nil, 501, "webhooks not configured"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := webhookRequest(t, c.svc, tenantA, auth.RoleAdmin, c.method, c.path, c.body)
			if w.Code != c.want || !strings.Contains(w.Body.String(), c.message) {
				t.Fatalf("= %d %s; want %d %q", w.Code, w.Body.String(), c.want, c.message)
			}
			if strings.Contains(w.Body.String(), "webhooks: ") {
				t.Errorf("the answer shows an internal error prefix: %s", w.Body.String())
			}
		})
	}
	w := webhookRequest(t, noKey, tenantA, auth.RoleAdmin, "GET", "/api/v1/webhooks", "")
	if !strings.Contains(w.Body.String(), `"canStoreSecrets":false`) {
		t.Errorf("list without a key = %s", w.Body.String())
	}
}

func TestWebhookLimitIs409(t *testing.T) {
	svc := webhookService(t, true)
	for range webhooks.MaxTargets {
		createWebhook(t, svc, tenantA, webhookBody)
	}
	w := webhookRequest(t, svc, tenantA, auth.RoleAdmin, "POST", "/api/v1/webhooks", webhookBody)
	if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "maximum number") {
		t.Fatalf("= %d %s", w.Code, w.Body.String())
	}
}

// The tenant is the verified actor's, whatever the request says: another
// tenant's admin cannot read, change or delete the target.
func TestWebhookRoutesUseOnlyTheActorsTenant(t *testing.T) {
	svc := webhookService(t, true)
	mine := createWebhook(t, svc, tenantA, webhookBody)
	path := "/api/v1/webhooks/" + mine.ID.String()
	for _, rt := range []struct{ method, body string }{{"GET", ""}, {"PUT", webhookBody}, {"DELETE", ""}} {
		h := NewRouter(Deps{Webhooks: svc, Verifier: fixedVerifier{auth.Actor{Sub: "u", Tenant: tenantB, Role: auth.RoleAdmin}}})
		r := httptest.NewRequest(rt.method, path+"?tenant="+tenantA+"&tenantId="+tenantA, strings.NewReader(rt.body))
		r.Header.Set("Authorization", "Bearer x")
		r.Header.Set("X-Dev-Tenant", tenantA)
		r.Header.Set("X-Scope-OrgID", tenantA)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusNotFound {
			t.Errorf("tenant B %s = %d %s; want 404", rt.method, w.Code, w.Body.String())
		}
	}
	w := webhookRequest(t, svc, tenantB, auth.RoleAdmin, "GET", "/api/v1/webhooks", "")
	if strings.Contains(w.Body.String(), mine.ID.String()) {
		t.Errorf("tenant B lists tenant A's target: %s", w.Body.String())
	}
	// Control: tenant A still has it, unchanged.
	w = webhookRequest(t, svc, tenantA, auth.RoleAdmin, "GET", path, "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"name":"Rebuild"`) {
		t.Fatalf("owner get = %d %s", w.Code, w.Body.String())
	}
}

func mustTenant(t *testing.T, s string) uuid.UUID {
	t.Helper()
	id, err := uuid.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return id
}
