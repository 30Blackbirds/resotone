package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/30blackbirds/resotone/internal/schema"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/media"
	"github.com/30blackbirds/resotone/internal/settings"
	"github.com/30blackbirds/resotone/internal/webhooks"
)

// eventRig is the editor API on in-memory stores, wired the way app.Run wires
// them: the content store reports to the webhook queue.
type eventRig struct {
	router http.Handler
	svc    *webhooks.Service
	queue  *webhooks.MemoryQueue
	events []content.Event
}

func newEventRig(t *testing.T, actor auth.Actor) *eventRig {
	t.Helper()
	targets := webhooks.NewMemoryStore()
	queue := webhooks.NewMemoryQueue(targets)
	sealer, err := webhooks.NewSealer(webhookTestKey)
	if err != nil {
		t.Fatal(err)
	}
	svc := webhooks.NewService(targets, sealer)
	svc.SetQueue(queue)
	rig := &eventRig{svc: svc, queue: queue}
	docs := content.NewMemoryStore()
	docs.SetOutbox(func(ctx context.Context, ev content.Event) {
		rig.events = append(rig.events, ev)
		queue.Record(ctx, ev)
	})
	rig.router = NewRouter(Deps{
		Store:    docs,
		Schemas:  schema.Static{R: mustRegistry(t)},
		Media:    media.NewService(media.NewMemoryStore(), media.NewMemoryBackend(), media.NewURLBuilder("https://cdn.test")),
		Settings: settings.NewMemoryStore(),
		Webhooks: svc,
		Verifier: fixedVerifier{actor},
	})
	return rig
}

func (r *eventRig) call(t *testing.T, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer x")
	w := httptest.NewRecorder()
	r.router.ServeHTTP(w, req)
	return w
}

const postBody = `{"type":"post","slug":"hello","title":"Hello","body":{
	"excerpt":{"da":"Hej","en":"Hi","fr":""},
	"body":[{"_type":"rich_text","value":{"da":[{"_type":"block","children":[{"_type":"span","text":"Tekst"}]}],"sv":[{"_type":"block","children":[{"_type":"span","text":"Text"}]}]}}]}}`

// Through the real routes: what an editor does, and what a target is told.
func TestEditorActionsBecomeEvents(t *testing.T) {
	userID := uuid.MustParse("00000000-0000-0000-0000-0000000000aa")
	rig := newEventRig(t, auth.Actor{
		Sub: "oidc-subject", Tenant: tenantA, Role: auth.RoleAdmin, UserID: userID,
		DisplayName: adaPerson.Name, Email: adaPerson.Email,
	})
	target := createWebhookVia(t, rig, webhookBody)

	w := rig.call(t, "POST", "/api/v1/documents", postBody)
	if w.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", w.Code, w.Body.String())
	}
	var doc content.Document
	_ = json.Unmarshal(w.Body.Bytes(), &doc)
	path := "/api/v1/documents/" + doc.ID.String()
	if len(rig.events) != 0 {
		t.Fatalf("creating a draft reported %d events", len(rig.events))
	}

	steps := []struct {
		name, method, path, body string
		want                     string // "" = no event
		status                   string // the document's, after the change
	}{
		{"edit of a draft", "PUT", path, `{"title":"Hello 2"}`, "draft_saved", "draft"},
		{"publish", "POST", path + "/publish", "", "published", "published"},
		{"save a draft while published", "PUT", path + "/draft", `{"title":"Hello 2b"}`, "draft_saved", "changed"},
		{"discard it", "POST", path + "/discard", "", "", ""}, // US-R135 AC-6
		{"edit while published", "PUT", path, `{"title":"Hello 3"}`, "published", "published"},
		{"patch while published", "PATCH", path, `{"title":"Hello 4"}`, "published", "published"},
		{"a read", "GET", path, "", "", ""},
		{"delete", "DELETE", path, "", "deleted", "deleted"},
		{"restore", "POST", path + "/restore", "", "", ""},
		{"publish after restore", "POST", path + "/publish", "", "published", "published"},
		{"restore a version", "POST", path + "/versions/3/restore", "", "draft_saved", "changed"},
		{"unpublish", "POST", path + "/unpublish", "", "unpublished", "draft"},
	}
	for _, s := range steps {
		before := len(rig.events)
		if w := rig.call(t, s.method, s.path, s.body); w.Code >= 300 {
			t.Fatalf("%s = %d %s", s.name, w.Code, w.Body.String())
		}
		got, status := "", ""
		if len(rig.events) > before {
			got, status = rig.events[len(rig.events)-1].Type, rig.events[len(rig.events)-1].Status
		}
		if status != s.status {
			t.Errorf("%s says the document is %q, want %q", s.name, status, s.status)
		}
		if got != s.want || len(rig.events)-before > 1 {
			t.Fatalf("%s reported %q (%d events), want %q", s.name, got, len(rig.events)-before, s.want)
		}
	}

	// Who and which languages: the user id, never the subject, name or email;
	// the languages with text, wherever in the document they are.
	for _, ev := range rig.events {
		if ev.Editor != userID.String() {
			t.Fatalf("editor = %q, want the user id", ev.Editor)
		}
		if !slices.Equal(ev.Locales, []string{"da", "en", "sv"}) {
			t.Fatalf("locales = %v, want [da en sv] (fr is empty)", ev.Locales)
		}
		if ev.TenantID.String() != tenantA || ev.DocumentID != doc.ID || ev.Slug != "hello" || ev.DocType != "post" {
			t.Fatalf("event = %+v", ev)
		}
	}

	// The log, through the API: one row per event the target asked for
	// (published and deleted; it did not ask for the others), all pending.
	w = rig.call(t, "GET", "/api/v1/webhooks/"+target.ID.String()+"/deliveries", "")
	if w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("log = %d %s", w.Code, w.Body.String())
	}
	var log struct {
		Deliveries []webhooks.Delivery `json:"deliveries"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &log); err != nil {
		t.Fatal(err)
	}
	var kinds []string
	for _, d := range log.Deliveries {
		kinds = append(kinds, d.Event.Type)
		if d.State != webhooks.StatePending || d.Attempts != 0 || d.TargetID != target.ID || d.Event.Slug != "hello" {
			t.Fatalf("row = %+v", d)
		}
	}
	slices.Sort(kinds)
	if !slices.Equal(kinds, []string{"deleted", "published", "published", "published", "published"}) {
		t.Fatalf("logged events = %v", kinds)
	}
	for _, leak := range []string{adaPerson.Name, adaPerson.Email, "oidc-subject", "Tekst", "hooks.example.org"} {
		if strings.Contains(w.Body.String(), leak) {
			t.Errorf("the log holds %q: %s", leak, w.Body.String())
		}
	}
}

func createWebhookVia(t *testing.T, rig *eventRig, body string) webhooks.Target {
	t.Helper()
	w := rig.call(t, "POST", "/api/v1/webhooks", body)
	if w.Code != http.StatusCreated {
		t.Fatalf("create webhook = %d %s", w.Code, w.Body.String())
	}
	var out webhooks.Target
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return out
}

// Without a user record (dev, or a service token) the editor is the subject.
func TestEventEditorFallsBackToTheSubject(t *testing.T) {
	rig := newEventRig(t, auth.Actor{Sub: "service-subject", Tenant: tenantA, Role: auth.RoleAdmin})
	createWebhookVia(t, rig, webhookBody)
	w := rig.call(t, "POST", "/api/v1/documents", `{"type":"post","slug":"a","title":"A","body":{}}`)
	var doc content.Document
	_ = json.Unmarshal(w.Body.Bytes(), &doc)
	if w := rig.call(t, "POST", "/api/v1/documents/"+doc.ID.String()+"/publish", ""); w.Code != http.StatusOK {
		t.Fatalf("publish = %d", w.Code)
	}
	if len(rig.events) != 1 || rig.events[0].Editor != "service-subject" || len(rig.events[0].Locales) != 0 {
		t.Fatalf("events = %+v", rig.events)
	}
}

func TestWebhookDeliveryLogRoute(t *testing.T) {
	rig := newEventRig(t, auth.Actor{Sub: "u", Tenant: tenantA, Role: auth.RoleAdmin})
	target := createWebhookVia(t, rig, webhookBody)
	base := "/api/v1/webhooks/" + target.ID.String() + "/deliveries"
	for i := range 3 {
		rig.queue.Record(context.Background(), content.Event{
			ID: uuid.New(), TenantID: uuid.MustParse(tenantA), Type: "published", DocType: "post",
			DocumentID: uuid.New(), Slug: "s", Version: i,
		})
	}
	cases := []struct {
		path string
		code int
		rows int
		msg  string
	}{
		{base, 200, 3, ""},
		{base + "?limit=2", 200, 2, ""},
		{base + "?limit=0", 400, 0, "limit must be 1 to 200"},
		{base + "?limit=201", 400, 0, "limit must be"},
		{base + "?limit=x", 400, 0, "limit must be"},
		{"/api/v1/webhooks/nope/deliveries", 400, 0, "invalid webhook id"},
		{"/api/v1/webhooks/00000000-0000-0000-0000-0000000000ee/deliveries", 404, 0, "no such webhook"},
	}
	for _, c := range cases {
		w := rig.call(t, "GET", c.path, "")
		if w.Code != c.code || !strings.Contains(w.Body.String(), c.msg) {
			t.Errorf("%s = %d %s; want %d %q", c.path, w.Code, w.Body.String(), c.code, c.msg)
			continue
		}
		if c.code == 200 {
			var out struct {
				Deliveries []json.RawMessage `json:"deliveries"`
			}
			_ = json.Unmarshal(w.Body.Bytes(), &out)
			if len(out.Deliveries) != c.rows {
				t.Errorf("%s returned %d rows, want %d", c.path, len(out.Deliveries), c.rows)
			}
		}
	}

	// Admin only, and only the owner's tenant.
	for _, role := range []auth.Role{auth.RoleViewer, auth.RoleEditor, auth.RolePublisher} {
		other := NewRouter(Deps{Webhooks: rig.svc, Verifier: fixedVerifier{auth.Actor{Sub: "u", Tenant: tenantA, Role: role}}})
		req := httptest.NewRequest("GET", base, nil)
		req.Header.Set("Authorization", "Bearer x")
		w := httptest.NewRecorder()
		other.ServeHTTP(w, req)
		if w.Code != http.StatusForbidden {
			t.Errorf("%v reads the log: %d", role, w.Code)
		}
	}
	foreign := NewRouter(Deps{Webhooks: rig.svc, Verifier: fixedVerifier{auth.Actor{Sub: "u", Tenant: tenantB, Role: auth.RoleAdmin}}})
	req := httptest.NewRequest("GET", base, nil)
	req.Header.Set("Authorization", "Bearer x")
	w := httptest.NewRecorder()
	foreign.ServeHTTP(w, req)
	if w.Code != http.StatusNotFound || strings.Contains(w.Body.String(), "deliveries") {
		t.Errorf("another tenant's admin reads the log: %d %s", w.Code, w.Body.String())
	}
}

func TestWebhookTestRoute(t *testing.T) {
	userID := uuid.MustParse("00000000-0000-0000-0000-0000000000aa")
	rig := newEventRig(t, auth.Actor{Sub: "subject", Tenant: tenantA, Role: auth.RoleAdmin, UserID: userID})
	target := createWebhookVia(t, rig, `{"name":"Rebuild","url":"https://hooks.example.org/build","events":["deleted"],"enabled":false}`)
	path := "/api/v1/webhooks/" + target.ID.String() + "/test"

	w := rig.call(t, "POST", path, "")
	if w.Code != http.StatusAccepted || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("test = %d %s", w.Code, w.Body.String())
	}
	var row webhooks.Delivery
	if err := json.Unmarshal(w.Body.Bytes(), &row); err != nil {
		t.Fatal(err)
	}
	if row.State != webhooks.StatePending || row.Event.Type != webhooks.EventTest || row.TargetID != target.ID {
		t.Fatalf("answer = %+v", row)
	}
	if strings.Contains(w.Body.String(), "hooks.example.org") {
		t.Errorf("the answer holds the target's url: %s", w.Body.String())
	}
	// It is in the queue, for this target, asked for by the user id.
	jobs, err := rig.queue.Claim(context.Background(), uuid.MustParse(tenantA), 10, time.Minute)
	if err != nil || len(jobs) != 1 || jobs[0].DeliveryID != row.ID || jobs[0].Event.Editor != userID.String() {
		t.Fatalf("queued = %+v, %v", jobs, err)
	}
	// Pressed again while it waits: 409, nothing more queued.
	if w := rig.call(t, "POST", path, ""); w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "still waiting") {
		t.Fatalf("second test = %d %s", w.Code, w.Body.String())
	}
	for path, code := range map[string]int{
		"/api/v1/webhooks/nope/test":                                 400,
		"/api/v1/webhooks/00000000-0000-0000-0000-0000000000ee/test": 404,
	} {
		if w := rig.call(t, "POST", path, ""); w.Code != code {
			t.Errorf("%s = %d, want %d", path, w.Code, code)
		}
	}
	// Admin only, and only the owner's tenant; neither queues anything.
	for _, actor := range []auth.Actor{
		{Sub: "u", Tenant: tenantA, Role: auth.RolePublisher},
		{Sub: "u", Tenant: tenantA, Role: auth.RoleEditor},
		{Sub: "u", Tenant: tenantB, Role: auth.RoleAdmin},
	} {
		h := NewRouter(Deps{Webhooks: rig.svc, Verifier: fixedVerifier{actor}})
		req := httptest.NewRequest("POST", path, nil)
		req.Header.Set("Authorization", "Bearer x")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != http.StatusForbidden && w.Code != http.StatusNotFound {
			t.Errorf("%v in %s sent a test: %d", actor.Role, actor.Tenant, w.Code)
		}
	}
	rows, _ := rig.svc.Log(context.Background(), uuid.MustParse(tenantA), target.ID, 0)
	if len(rows) != 1 {
		t.Fatalf("after the refused requests the log has %d rows, want the 1", len(rows))
	}
}

// Running a build, trying again and a new secret (US-R331, US-R333, US-R334):
// the answer of each, its refusals, and that only a Developer gets in.
func TestWebhookCallRoutes(t *testing.T) {
	rig := newEventRig(t, auth.Actor{Sub: "u", Tenant: tenantA, Role: auth.RoleDeveloper})
	hook := createWebhookVia(t, rig, `{"name":"Site","url":"https://hooks.example.org/build","events":["published"],"bodyMode":"empty"}`)
	signed := createWebhookVia(t, rig, webhookBody)
	on := func(id uuid.UUID, action string) string { return "/api/v1/webhooks/" + id.String() + "/" + action }
	for _, c := range []struct {
		name, path string
		code       int
		body       string
	}{
		{"nothing failed", on(hook.ID, "retry"), 409, "nothing_failed"},
		{"run", on(hook.ID, "run"), 202, `"type":"run"`},
		{"run again", on(hook.ID, "run"), 202, `"type":"run"`},
		{"retry right after", on(hook.ID, "retry"), 429, "too_soon"},
		{"run signed JSON", on(signed.ID, "run"), 409, "not_build_hook"},
		{"new secret", on(signed.ID, "secret"), 200, `"secret":"rws_`},
		{"secret of a build hook", on(hook.ID, "secret"), 409, "not_signed"},
		{"unknown", on(uuid.New(), "run"), 404, "no such webhook"},
		{"unknown secret", on(uuid.New(), "secret"), 404, "no such webhook"},
		{"bad id", "/api/v1/webhooks/nope/retry", 400, "invalid webhook id"},
		{"bad id of a secret", "/api/v1/webhooks/nope/secret", 400, "invalid webhook id"},
	} {
		w := rig.call(t, "POST", c.path, "")
		if w.Code != c.code || !strings.Contains(w.Body.String(), c.body) || strings.Contains(w.Body.String(), "webhooks: ") {
			t.Errorf("%s = %d %s; want %d %q", c.name, w.Code, w.Body.String(), c.code, c.body)
		}
		if c.code == 429 && w.Header().Get("Retry-After") != "10" {
			t.Errorf("%s: Retry-After %q", c.name, w.Header().Get("Retry-After"))
		}
		if c.code < 300 && w.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%s may be cached", c.name)
		}
	}
	if rows, _ := rig.svc.Log(context.Background(), uuid.MustParse(tenantA), hook.ID, 0); len(rows) != 1 {
		t.Fatalf("two presses made %d calls, want 1", len(rows))
	}
	off := createWebhookVia(t, rig, `{"name":"Off","url":"https://hooks.example.org/off","events":["published"],"bodyMode":"empty","enabled":false}`)
	if w := rig.call(t, "POST", on(off.ID, "run"), ""); w.Code != 409 || !strings.Contains(w.Body.String(), `"disabled"`) {
		t.Errorf("run of one that is off = %d %s", w.Code, w.Body.String())
	}
	for _, action := range []string{"retry", "secret", "test"} {
		w := webhookRequest(t, rig.svc, tenantA, auth.RolePublisher, "POST", on(hook.ID, action), "")
		if w.Code != http.StatusForbidden {
			t.Errorf("a publisher's %s = %d", action, w.Code)
		}
	}
	// What starts a build is for everybody, and says nothing else of the hook.
	w := webhookRequest(t, rig.svc, tenantA, auth.RoleViewer, "GET", "/api/v1/site-builds", "")
	if got := strings.TrimSpace(w.Body.String()); w.Code != 200 || got != `{"builds":[{"events":["published"],"contentTypes":[]}]}` {
		t.Errorf("site builds = %d %s", w.Code, got)
	}
}

func TestDocumentLocales(t *testing.T) {
	reg := mustRegistry(t)
	doc := func(typ, body string) content.Document {
		return content.Document{Type: typ, Body: json.RawMessage(body)}
	}
	cases := map[string]struct {
		doc  content.Document
		want []string
	}{
		"top-level field":               {doc("post", `{"excerpt":{"en":"x","da":"y"}}`), []string{"da", "en"}},
		"empty and null text":           {doc("post", `{"excerpt":{"en":"","da":null,"de":"z"}}`), []string{"de"}},
		"inside a block":                {doc("post", `{"body":[{"_type":"rich_text","value":{"nb":"<p>x</p>"}}]}`), []string{"nb"}},
		"unknown block":                 {doc("post", `{"body":[{"_type":"nope","value":{"nb":"x"}}]}`), []string{}},
		"untranslated only":             {doc("post", `{"author":"`+adaPerson.Name+`"}`), []string{}},
		"plain string in an i18n field": {doc("post", `{"excerpt":"x"}`), []string{}},
		"unknown type":                  {doc("nope", `{"excerpt":{"en":"x"}}`), []string{}},
		"body is not an object":         {doc("post", `[1,2]`), []string{}},
	}
	for name, c := range cases {
		got := documentLocales(reg, c.doc)
		if got == nil || !slices.Equal(got, c.want) {
			t.Errorf("%s: %#v, want %v", name, got, c.want)
		}
	}
	if got := documentLocales(nil, doc("post", `{}`)); got == nil || len(got) != 0 {
		t.Errorf("no registry: %#v", got)
	}
}
