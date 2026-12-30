package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/webhooks"
)

// US-R333: a Publisher starts a build and is told of a webhook by its name,
// when it was last called and whether that worked. Its address, its header and
// what a receiver answered stay with the Developers.
func TestWhatAPublisherMayDoWithWebhooks(t *testing.T) {
	rig := newEventRig(t, auth.Actor{Sub: "dev", Tenant: tenantA, Role: auth.RoleDeveloper})
	hook := createWebhookVia(t, rig, `{"name":"Site","url":"https://hooks.example.org/canary-token","events":["published"],"bodyMode":"empty"}`)
	createWebhookVia(t, rig, `{"name":"Feed","url":"https://canary-host.example.org/feed","events":["draft_saved"],"contentTypes":["canary-type"],"secret":"canary-secret-0123","headerName":"X-Canary","headerValue":"canary-value-0123"}`)
	off := createWebhookVia(t, rig, `{"name":"Off","url":"https://hooks.example.org/canary-off","events":["published"],"bodyMode":"empty","enabled":false}`)
	var person uuid.UUID
	call := func(role auth.Role, request string) *httptest.ResponseRecorder {
		h := NewRouter(Deps{Webhooks: rig.svc, Verifier: fixedVerifier{auth.Actor{Sub: "p", Tenant: tenantA, Role: role, UserID: person}}})
		method, path, _ := strings.Cut(request, " ")
		r := httptest.NewRequest(method, path, strings.NewReader(`{}`))
		r.Header.Set("Authorization", "Bearer x")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	one := "/api/v1/webhooks/" + hook.ID.String()
	run := "POST " + one + "/run"
	const list = "GET /api/v1/webhook-status"

	// An API key has no person, and a Publisher's role at most.
	for _, request := range []string{list, run} {
		if w := call(auth.RolePublisher, request); w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "requires a signed-in person") {
			t.Errorf("an API key's %s = %d %s", request, w.Code, w.Body)
		}
	}
	person = uuid.New()
	for _, request := range []string{
		"GET /api/v1/webhooks", "POST /api/v1/webhooks", "GET " + one, "PUT " + one, "DELETE " + one,
		"GET " + one + "/deliveries", "POST " + one + "/retry", "POST " + one + "/test", "POST " + one + "/secret",
	} {
		if w := call(auth.RolePublisher, request); w.Code != http.StatusForbidden {
			t.Errorf("a Publisher's %s = %d", request, w.Code)
		}
	}
	for _, role := range []auth.Role{auth.RoleViewer, auth.RoleReviewer, auth.RoleEditor} {
		for _, request := range []string{list, run} {
			if w := call(role, request); w.Code != http.StatusForbidden {
				t.Errorf("%v: %s = %d", role, request, w.Code)
			}
		}
	}

	if w := call(auth.RolePublisher, run); w.Code != http.StatusAccepted || w.Body.Len() != 0 {
		t.Errorf("run = %d %s, want 202 and nothing more", w.Code, w.Body)
	}
	rows, err := rig.svc.Log(context.Background(), uuid.MustParse(tenantA), hook.ID, 0)
	if err != nil || len(rows) != 1 || rows[0].Event.Type != webhooks.EventRun {
		t.Fatalf("calls = %+v, %v", rows, err)
	}
	said := ""
	for request, status := range map[string]int{
		list: 200, run: 202,
		"POST /api/v1/webhooks/" + off.ID.String() + "/run":  409,
		"POST /api/v1/webhooks/" + uuid.NewString() + "/run": 404,
	} {
		w := call(auth.RolePublisher, request)
		if w.Code != status {
			t.Errorf("%s = %d %s, want %d", request, w.Code, w.Body, status)
		}
		said += w.Body.String()
	}
	if strings.Contains(strings.ToLower(said), "canary") || strings.Contains(said, "example.org") {
		t.Errorf("a Publisher was told: %s", said)
	}
	for _, want := range []string{`"name":"Site","canRun":true`, `"name":"Feed","canRun":false`, `"name":"Off","canRun":false`} {
		if !strings.Contains(said, want) {
			t.Errorf("the list has no %s: %s", want, said)
		}
	}
}
