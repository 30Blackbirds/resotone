package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/30blackbirds/resotone/internal/schema"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/testfake"
	"github.com/30blackbirds/resotone/internal/users"
)

// keyFixture is the real router with the real key store: an administrator
// (a verified token) manages keys, and requests then authenticate with them.
type keyFixture struct {
	h    http.Handler
	logs *bytes.Buffer
}

// adminToken stands for a person's verified access token; anything else that is
// not an API key fails verification, as a bad JWT would.
const adminToken = "person-admin-token"

var adminID = uuid.New()

var errBadToken = errors.New("bad token")

type tokenVerifier struct{ actors map[string]auth.Actor }

func (v tokenVerifier) Verify(_ context.Context, token string) (auth.Actor, error) {
	a, ok := v.actors[token]
	if !ok {
		return auth.Actor{}, errBadToken
	}
	return a, nil
}

func newKeyFixture(t *testing.T) keyFixture {
	t.Helper()
	var logs bytes.Buffer
	v := tokenVerifier{actors: map[string]auth.Actor{
		adminToken:      {Sub: "ada", Tenant: tenantA, Role: auth.RoleAdmin, UserID: adminID},
		"person-editor": {Sub: "eve", Tenant: tenantA, Role: auth.RoleEditor},
		"person-dev":    {Sub: "dee", Tenant: tenantA, Role: auth.RoleDeveloper, UserID: uuid.New()},
		"person-pub":    {Sub: "pia", Tenant: tenantA, Role: auth.RolePublisher},
		"other-admin":   {Sub: "bob", Tenant: tenantB, Role: auth.RoleAdmin},
	}}
	h := NewRouter(Deps{
		Store: content.NewMemoryStore(), Schemas: schema.Static{R: mustRegistry(t)}, Keys: users.NewMemoryStore(),
		Verifier: v, Logger: slog.New(slog.NewTextHandler(&logs, nil)),
	})
	return keyFixture{h: h, logs: &logs}
}

func (fx keyFixture) call(method, path, bearer, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if bearer != "" {
		r.Header.Set("Authorization", "Bearer "+bearer)
	}
	w := httptest.NewRecorder()
	fx.h.ServeHTTP(w, r)
	return w
}

type createdKey struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"`
	Key  string `json:"key"`
}

func (fx keyFixture) create(t *testing.T, bearer, role string) createdKey {
	t.Helper()
	w := fx.call("POST", "/api/v1/api-keys", bearer, `{"name":"build","role":"`+role+`"}`)
	if w.Code != http.StatusCreated {
		t.Fatalf("create %s key = %d %s", role, w.Code, w.Body.String())
	}
	var k createdKey
	_ = json.Unmarshal(w.Body.Bytes(), &k)
	if !strings.HasPrefix(k.Key, auth.APIKeyPrefix) || k.Role != role {
		t.Fatalf("created = %+v", k)
	}
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Error("the response carrying the key is not no-store")
	}
	return k
}

func TestAPIKeyLifecycle(t *testing.T) {
	fx := newKeyFixture(t)
	k := fx.create(t, adminToken, "editor")

	// The key is shown once: the list has the key's record and not the key.
	list := fx.call("GET", "/api/v1/api-keys", adminToken, "")
	// By position, not by the last "_": the secret is base64url and may hold one.
	secret := k.Key[len(k.Key)-43:]
	if list.Code != 200 || !strings.Contains(list.Body.String(), k.ID) || strings.Contains(list.Body.String(), secret) ||
		strings.Contains(list.Body.String(), `"key"`) {
		t.Fatalf("list = %d %s", list.Code, list.Body.String())
	}
	// Neither the key nor its name reaches the log.
	if log := fx.logs.String(); strings.Contains(log, secret) || !strings.Contains(log, "api_key_created") || !strings.Contains(log, k.ID) {
		t.Fatalf("log = %q", log)
	}

	// The key works as an editor of its tenant: it creates and patches…
	doc := fx.call("POST", "/api/v1/documents", k.Key, `{"type":"post","slug":"by-key","title":"By key","body":{}}`)
	if doc.Code != http.StatusCreated {
		t.Fatalf("create with the key = %d %s", doc.Code, doc.Body.String())
	}
	var d content.Document
	_ = json.Unmarshal(doc.Body.Bytes(), &d)
	if d.TenantID.String() != tenantA {
		t.Fatalf("the document landed in tenant %s", d.TenantID)
	}
	if w := fx.call("PATCH", "/api/v1/documents/"+d.ID.String(), k.Key, `{"title":"Renamed"}`); w.Code != 200 {
		t.Fatalf("patch with the key = %d %s", w.Code, w.Body.String())
	}
	// …and is held to the role table like anyone else.
	for name, w := range map[string]*httptest.ResponseRecorder{
		"publish":     fx.call("POST", "/api/v1/documents/"+d.ID.String()+"/publish", k.Key, ""),
		"list keys":   fx.call("GET", "/api/v1/api-keys", k.Key, ""),
		"create key":  fx.call("POST", "/api/v1/api-keys", k.Key, `{"name":"x","role":"viewer"}`),
		"revoke self": fx.call("DELETE", "/api/v1/api-keys/"+k.ID, k.Key, ""),
		"list users":  fx.call("GET", "/api/v1/users", k.Key, ""),
	} {
		if w.Code != http.StatusForbidden {
			t.Errorf("an editor key may %s: %d %s", name, w.Code, w.Body.String())
		}
	}

	// Revoked, it stops at once, and stays in the list as revoked.
	if w := fx.call("DELETE", "/api/v1/api-keys/"+k.ID, adminToken, ""); w.Code != 200 || !strings.Contains(w.Body.String(), "revokedAt") {
		t.Fatalf("revoke = %d %s", w.Code, w.Body.String())
	}
	if want := "msg=api_key_revoked tenant=" + tenantA + " by=" + adminID.String() + " key=" + k.ID; !strings.Contains(fx.logs.String(), want) {
		t.Errorf("log = %q, want %q", fx.logs, want)
	}
	if w := fx.call("GET", "/api/v1/documents", k.Key, ""); w.Code != http.StatusUnauthorized {
		t.Fatalf("a revoked key = %d, want 401", w.Code)
	}
	if again := fx.call("DELETE", "/api/v1/api-keys/"+k.ID, adminToken, ""); again.Code != 200 {
		t.Errorf("revoking twice = %d", again.Code)
	}
}

func TestAPIKeyRolesAndTenants(t *testing.T) {
	fx := newKeyFixture(t)
	viewer := fx.create(t, adminToken, "viewer")
	publisher := fx.create(t, adminToken, "publisher")

	if w := fx.call("GET", "/api/v1/documents", viewer.Key, ""); w.Code != 200 {
		t.Fatalf("viewer key reads = %d", w.Code)
	}
	if w := fx.call("POST", "/api/v1/documents", viewer.Key, `{"type":"post","slug":"x","title":"x","body":{}}`); w.Code != http.StatusForbidden {
		t.Fatalf("viewer key writes = %d", w.Code)
	}
	doc := fx.call("POST", "/api/v1/documents", publisher.Key, `{"type":"post","slug":"live","title":"Live","body":{}}`)
	var d content.Document
	_ = json.Unmarshal(doc.Body.Bytes(), &d)
	if w := fx.call("POST", "/api/v1/documents/"+d.ID.String()+"/publish", publisher.Key, ""); w.Code != 200 {
		t.Fatalf("publisher key publishes = %d %s", w.Code, w.Body.String())
	}
	// What is live is changed by the publisher key alone; the editor key saves a draft.
	editor := fx.create(t, adminToken, "editor")
	title := `{"title":` + quoted(testfake.Album(0).Title) + `}`
	for _, method := range []string{"PUT", "PATCH"} {
		wantLiveRefusal(t, fx.call(method, "/api/v1/documents/"+d.ID.String(), editor.Key, title), method+" with an editor key")
		wantStatus(t, fx.call(method, "/api/v1/documents/"+d.ID.String(), publisher.Key, title), http.StatusOK, method+" with a publisher key")
	}
	wantStatus(t, fx.call("PUT", "/api/v1/documents/"+d.ID.String()+"/draft", editor.Key, `{"title":`+quoted(testfake.Album(1).Title)+`}`), http.StatusOK, "draft with an editor key")
	if w := fx.call("GET", "/api/v1/api-keys", publisher.Key, ""); w.Code != http.StatusForbidden {
		t.Fatalf("publisher key lists keys = %d", w.Code)
	}

	// Another tenant's administrator sees none of these keys and cannot revoke one.
	if w := fx.call("GET", "/api/v1/api-keys", "other-admin", ""); w.Code != 200 || strings.Contains(w.Body.String(), viewer.ID) {
		t.Fatalf("the other tenant's list = %d %s", w.Code, w.Body.String())
	}
	if w := fx.call("DELETE", "/api/v1/api-keys/"+viewer.ID, "other-admin", ""); w.Code != http.StatusNotFound {
		t.Fatalf("the other tenant revoking = %d", w.Code)
	}
	if w := fx.call("GET", "/api/v1/documents", viewer.Key, ""); w.Code != 200 {
		t.Fatalf("control: the key was revoked by the other tenant: %d", w.Code)
	}
	// A key is its tenant: the document the publisher key made is not the other tenant's.
	if w := fx.call("GET", "/api/v1/documents/"+d.ID.String(), "other-admin", ""); w.Code != http.StatusNotFound {
		t.Fatalf("the other tenant reads the key's document = %d", w.Code)
	}
}

func TestAPIKeyManagementIsForAdmins(t *testing.T) {
	fx := newKeyFixture(t)
	for name, w := range map[string]*httptest.ResponseRecorder{
		"editor lists":   fx.call("GET", "/api/v1/api-keys", "person-editor", ""),
		"editor creates": fx.call("POST", "/api/v1/api-keys", "person-editor", `{"name":"x","role":"viewer"}`),
		"editor revokes": fx.call("DELETE", "/api/v1/api-keys/"+uuid.NewString(), "person-editor", ""),
	} {
		if w.Code != http.StatusForbidden {
			t.Errorf("%s = %d", name, w.Code)
		}
	}
	if w := fx.call("GET", "/api/v1/api-keys", "", ""); w.Code != http.StatusUnauthorized {
		t.Errorf("no credentials = %d", w.Code)
	}
	past := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)
	for name, c := range map[string]struct{ body, want string }{
		"admin role":   {`{"name":"x","role":"admin"}`, "a key cannot be admin"},
		"unknown role": {`{"name":"x","role":"root"}`, "role must be"},
		"no name":      {`{"name":" ","role":"viewer"}`, "name must be"},
		"past expiry":  {`{"name":"x","role":"viewer","expiresAt":"` + past + `"}`, "in the future"},
		"unknown key":  {`{"name":"x","role":"viewer","tenant":"` + tenantB + `"}`, "invalid JSON body"},
		"not json":     {`nope`, "invalid JSON body"},
	} {
		w := fx.call("POST", "/api/v1/api-keys", adminToken, c.body)
		if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), c.want) || strings.Contains(w.Body.String(), auth.APIKeyPrefix) {
			t.Errorf("%s = %d %s, want 400 containing %q and no key", name, w.Code, w.Body.String(), c.want)
		}
	}
	if w := fx.call("DELETE", "/api/v1/api-keys/not-a-uuid", adminToken, ""); w.Code != http.StatusBadRequest {
		t.Errorf("bad id = %d", w.Code)
	}
	if w := fx.call("DELETE", "/api/v1/api-keys/"+uuid.NewString(), adminToken, ""); w.Code != http.StatusNotFound {
		t.Errorf("unknown id = %d", w.Code)
	}
	future := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	if w := fx.call("POST", "/api/v1/api-keys", adminToken, `{"name":"x","role":"viewer","expiresAt":"`+future+`"}`); w.Code != http.StatusCreated || !strings.Contains(w.Body.String(), "expiresAt") {
		t.Errorf("with an expiry = %d %s", w.Code, w.Body.String())
	}
}

func TestAPIKeysNotConfigured(t *testing.T) {
	h := NewRouter(Deps{Store: content.NewMemoryStore(), Schemas: schema.Static{R: mustRegistry(t)}, Verifier: fixedVerifier{auth.Actor{Sub: "u", Tenant: tenantA, Role: auth.RoleAdmin}}})
	for _, c := range []struct{ method, path string }{
		{"GET", "/api/v1/api-keys"}, {"POST", "/api/v1/api-keys"}, {"DELETE", "/api/v1/api-keys/" + uuid.NewString()},
	} {
		r := httptest.NewRequest(c.method, c.path, strings.NewReader(`{"name":"x","role":"viewer"}`))
		r.Header.Set("Authorization", "Bearer x")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusNotImplemented {
			t.Errorf("%s %s = %d, want 501", c.method, c.path, w.Code)
		}
	}
}

func deliveryKeyBody(name, access string) string {
	return `{"name":` + quoted(name) + `,"access":"` + access + `"}`
}

// US-R336 AC-1, AC-4, AC-5 and AC-10, US-R337 AC-5: a Developer or Admin makes
// a delivery key and sees it once. The list has it masked, the log its access,
// and only a revocation ends it.
func TestDeliveryKeyLifecycle(t *testing.T) {
	name := testfake.Tour(0).Name
	for _, who := range []string{adminToken, "person-dev"} {
		for access, prefix := range map[string]string{"published": "rk_pub_", "preview": "rk_prv_"} {
			fx := newKeyFixture(t)
			w := fx.call("POST", "/api/v1/api-keys", who, deliveryKeyBody(name, access))
			wantStatus(t, w, http.StatusCreated, who+" creates a "+access+" key")
			var made struct{ ID, Key, Access, Masked, ExpiresAt string }
			if err := json.Unmarshal(w.Body.Bytes(), &made); err != nil {
				t.Fatal(err)
			}
			secret := made.Key[len(made.Key)-43:]
			if !strings.HasPrefix(made.Key, prefix) || made.Access != access || made.ExpiresAt != "" || strings.Contains(w.Body.String(), `"role"`) {
				t.Errorf("a %s key: access %q, expires %q", access, made.Access, made.ExpiresAt)
			}
			if w.Header().Get("Cache-Control") != "no-store" {
				t.Error("the answer with the key may be stored")
			}
			list := fx.call("GET", "/api/v1/api-keys", who, "").Body.String()
			if strings.Contains(list, secret) || !strings.Contains(list, prefix+"••••"+secret[39:]) || !strings.Contains(list, name) {
				t.Error("the list does not show the key masked")
			}
			revoked := fx.call("DELETE", "/api/v1/api-keys/"+made.ID, who, "")
			wantStatus(t, revoked, http.StatusOK, "revoke")
			if again := fx.call("DELETE", "/api/v1/api-keys/"+made.ID, who, ""); !strings.Contains(again.Body.String(), "revokedAt") {
				t.Error("a revoked key came back")
			}
			log := fx.logs.String()
			if strings.Contains(log, secret) || strings.Contains(log, name) || strings.Count(log, "access="+access) < 2 {
				t.Errorf("log = %s", log)
			}
		}
	}
}

// US-R336 AC-6: the name is required and used once among the live keys.
func TestDeliveryKeyRequestsThatAreRefused(t *testing.T) {
	fx := newKeyFixture(t)
	name := testfake.Tour(0).Name
	wantStatus(t, fx.call("POST", "/api/v1/api-keys", adminToken, deliveryKeyBody(name, "published")), http.StatusCreated, "the first")
	for what, c := range map[string]struct {
		body, want string
		code       int
	}{
		"the name again":     {deliveryKeyBody(name, "preview"), `"code":"name_taken"`, http.StatusConflict},
		"no name":            {deliveryKeyBody(" ", "published"), "name must be", http.StatusBadRequest},
		"an unknown access":  {deliveryKeyBody("x", "everything"), "access must be", http.StatusBadRequest},
		"an access and role": {`{"name":"x","access":"published","role":"viewer"}`, "not both", http.StatusBadRequest},
		"neither":            {`{"name":"x"}`, "role must be", http.StatusBadRequest},
	} {
		w := fx.call("POST", "/api/v1/api-keys", adminToken, c.body)
		if w.Code != c.code || !strings.Contains(w.Body.String(), c.want) || strings.Contains(w.Body.String(), `"key"`) {
			t.Errorf("%s = %d %s", what, w.Code, w.Body.String())
		}
	}
	wantStatus(t, fx.call("POST", "/api/v1/api-keys", "other-admin", deliveryKeyBody(name, "published")), http.StatusCreated, "the name in another project")
}

// US-R336 AC-7: no route of the editor API takes a delivery key, to read or to
// write. The routes are the router's own table.
func TestDeliveryKeyOpensNoEditorRoute(t *testing.T) {
	fx := newKeyFixture(t)
	for _, access := range []string{"published", "preview"} {
		var made createdKey
		_ = json.Unmarshal(fx.call("POST", "/api/v1/api-keys", adminToken, deliveryKeyBody(access, access)).Body.Bytes(), &made)
		tried := 0
		for _, route := range (&Handlers{}).Routes() {
			method, path, _ := strings.Cut(route.Pattern, " ")
			tried++
			if w := fx.call(method, strings.NewReplacer("{", "", "}", "").Replace(path), made.Key, `{}`); w.Code != http.StatusUnauthorized {
				t.Errorf("%s key, %s = %d, want 401", access, route.Pattern, w.Code)
			}
		}
		if tried < 20 {
			t.Fatalf("tried %d routes: the table was not read", tried)
		}
	}
}

// US-R337 AC-6: only a Developer or Admin of the project manages its keys; a
// Publisher does not see them, and another project's Admin finds none.
func TestDeliveryKeysAreForDevelopersAndAdmins(t *testing.T) {
	fx := newKeyFixture(t)
	var made createdKey
	_ = json.Unmarshal(fx.call("POST", "/api/v1/api-keys", adminToken, deliveryKeyBody(testfake.Tour(0).Name, "published")).Body.Bytes(), &made)
	for _, who := range []string{"person-pub", "person-editor"} {
		wantStatus(t, fx.call("GET", "/api/v1/api-keys", who, ""), http.StatusForbidden, who+" lists")
		wantStatus(t, fx.call("POST", "/api/v1/api-keys", who, deliveryKeyBody("x", "published")), http.StatusForbidden, who+" creates")
		wantStatus(t, fx.call("DELETE", "/api/v1/api-keys/"+made.ID, who, ""), http.StatusForbidden, who+" revokes")
	}
	wantStatus(t, fx.call("DELETE", "/api/v1/api-keys/"+made.ID, "other-admin", ""), http.StatusNotFound, "another project's admin revokes")
	if w := fx.call("GET", "/api/v1/api-keys", "other-admin", ""); strings.Contains(w.Body.String(), made.ID) {
		t.Error("another project's admin sees the key")
	}
}
