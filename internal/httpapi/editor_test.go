package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/schema"
)

func decodeAs[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %s: %v", rec.Body, err)
	}
	return v
}

// newPage creates a page through the API with no slug: the editor's dialog.
func newPage(t *testing.T, h http.Handler, title string) content.Document {
	t.Helper()
	rec := do(t, h, http.MethodPost, "/api/v1/documents", tenantA, map[string]any{"type": "page", "title": title})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", rec.Code, rec.Body)
	}
	return decodeAs[content.Document](t, rec)
}

func path(id uuid.UUID, rest string) string { return "/api/v1/documents/" + id.String() + rest }

func TestCreateMakesTheSlugFromTheTitle(t *testing.T) {
	h := testRouter(t)
	a := newPage(t, h, nordicTitle+"!")
	b := newPage(t, h, nordicTitle+"!")
	if a.Slug != "ekko-fyrtaarne" || b.Slug != "ekko-fyrtaarne-2" {
		t.Errorf("slugs = %q, %q", a.Slug, b.Slug)
	}
	if c := newPage(t, h, "!!!"); c.Slug != "untitled" {
		t.Errorf("empty slug = %q", c.Slug)
	}
}

func TestDraftSaveDoesNotGoLiveUntilPublished(t *testing.T) {
	h := testRouter(t)
	d := newPage(t, h, "Home")
	if rec := do(t, h, http.MethodPost, path(d.ID, "/publish"), tenantA, nil); rec.Code != http.StatusOK {
		t.Fatalf("publish = %d %s", rec.Code, rec.Body)
	}
	ed := decodeAs[content.EditorDocument](t, do(t, h, http.MethodGet, path(d.ID, "/draft"), tenantA, nil))
	rec := do(t, h, http.MethodPut, path(d.ID, "/draft"), tenantA, map[string]any{
		"title": "Welcome", "baseVersion": ed.Version,
		"body": map[string]any{"seoTitle": map[string]any{"en": "Hi"}},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("save = %d %s", rec.Code, rec.Body)
	}
	saved := decodeAs[content.EditorDocument](t, rec)
	if saved.Status != content.StatusChanged {
		t.Errorf("status = %q", saved.Status)
	}
	live := decodeAs[content.Document](t, do(t, h, http.MethodGet, "/api/v1/content/page/home", tenantA, nil))
	if live.Title != "Home" {
		t.Errorf("live title = %q, the draft went live", live.Title)
	}

	// The same version again is a conflict, with who saved.
	rec = do(t, h, http.MethodPut, path(d.ID, "/draft"), tenantA, map[string]any{"title": "Mine", "baseVersion": ed.Version})
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"code":"version_conflict"`) {
		t.Fatalf("stale save = %d %s", rec.Code, rec.Body)
	}

	rec = do(t, h, http.MethodPost, path(d.ID, "/publish"), tenantA, map[string]any{"baseVersion": saved.Version})
	pub := decodeAs[struct {
		Document         content.EditorDocument `json:"document"`
		AlreadyPublished bool                   `json:"alreadyPublished"`
	}](t, rec)
	if rec.Code != http.StatusOK || pub.AlreadyPublished || pub.Document.Status != content.StatusPublished {
		t.Fatalf("publish draft = %d %s", rec.Code, rec.Body)
	}
	if live := decodeAs[content.Document](t, do(t, h, http.MethodGet, "/api/v1/content/page/home", tenantA, nil)); live.Title != "Welcome" {
		t.Errorf("live title after publish = %q", live.Title)
	}
	rec = do(t, h, http.MethodPost, path(d.ID, "/publish"), tenantA, nil)
	if !strings.Contains(rec.Body.String(), `"alreadyPublished":true`) {
		t.Errorf("second publish = %s", rec.Body)
	}
}

func TestSaveDraftRefusals(t *testing.T) {
	h := testRouter(t)
	a := newPage(t, h, "About")
	b := newPage(t, h, "Other")
	cases := []struct {
		name string
		body map[string]any
		code int
		want string
	}{
		{"slug taken", map[string]any{"slug": "about"}, http.StatusConflict, "That slug is used by About"},
		{"bad slug", map[string]any{"slug": "café"}, http.StatusBadRequest, "invalid_slug"},
		{"wrong shape", map[string]any{"body": map[string]any{"nope": 1}}, http.StatusUnprocessableEntity, "invalid_value"},
		{"empty title", map[string]any{"title": ""}, http.StatusBadRequest, "invalid input"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := do(t, h, http.MethodPut, path(b.ID, "/draft"), tenantA, tc.body)
			if rec.Code != tc.code || !strings.Contains(rec.Body.String(), tc.want) {
				t.Errorf("= %d %s", rec.Code, rec.Body)
			}
		})
	}
	if rec := do(t, h, http.MethodPut, path(uuid.New(), "/draft"), tenantA, map[string]any{"title": "x"}); rec.Code != http.StatusNotFound {
		t.Errorf("unknown = %d", rec.Code)
	}
	if rec := do(t, h, http.MethodGet, path(a.ID, "/draft"), tenantB, nil); rec.Code != http.StatusNotFound {
		t.Errorf("other tenant = %d", rec.Code)
	}
	if rec := do(t, h, http.MethodGet, "/api/v1/documents/nope/draft", tenantA, nil); rec.Code != http.StatusBadRequest {
		t.Errorf("bad id = %d", rec.Code)
	}
}

func TestPublishBlockedByBrokenRules(t *testing.T) {
	h := testRouter(t)
	d := newPage(t, h, "Home")
	// A rich text block whose required value is empty, and a video without its id.
	rec := do(t, h, http.MethodPut, path(d.ID, "/draft"), tenantA, map[string]any{
		"body": map[string]any{"body": []any{
			map[string]any{"_type": "rich_text", "_key": "k1"},
			map[string]any{"_type": "video_embed", "_key": "k2"},
		}},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("a draft with empty required fields must save: %d %s", rec.Code, rec.Body)
	}
	rec = do(t, h, http.MethodPost, path(d.ID, "/publish"), tenantA, nil)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("publish = %d %s", rec.Code, rec.Body)
	}
	got := decodeAs[struct {
		Code     string `json:"code"`
		Error    string `json:"error"`
		Problems []struct {
			Path, Rule string
		} `json:"problems"`
	}](t, rec)
	if got.Code != "rule_broken" || got.Error != "2 problem(s) need fixing before publishing" || len(got.Problems) != 2 {
		t.Errorf("422 = %+v", got)
	}
	// The same list, before anyone presses Publish: the draft, not the live row.
	rec = do(t, h, http.MethodGet, path(d.ID, "/problems"), tenantA, nil)
	if n := len(decodeAs[struct {
		Problems []json.RawMessage `json:"problems"`
	}](t, rec).Problems); rec.Code != http.StatusOK || n != 2 {
		t.Errorf("problems = %d, %d problems", rec.Code, n)
	}
	rec = do(t, h, http.MethodPost, path(d.ID, "/schedule"), tenantA, map[string]any{"publishAt": time.Now().Add(time.Hour)})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("schedule with empty required = %d", rec.Code)
	}
}

func TestDiscardUnpublishRestoreAndHistory(t *testing.T) {
	h := testRouter(t)
	d := newPage(t, h, "Home")
	if rec := do(t, h, http.MethodPost, path(d.ID, "/discard"), tenantA, nil); rec.Code != http.StatusConflict {
		t.Errorf("discard never published = %d", rec.Code)
	}
	if rec := do(t, h, http.MethodPost, path(d.ID, "/unpublish"), tenantA, nil); rec.Code != http.StatusConflict {
		t.Errorf("unpublish a draft = %d", rec.Code)
	}
	do(t, h, http.MethodPost, path(d.ID, "/publish"), tenantA, nil)
	do(t, h, http.MethodPut, path(d.ID, "/draft"), tenantA, map[string]any{"title": "Changed"})
	rec := do(t, h, http.MethodPost, path(d.ID, "/discard"), tenantA, map[string]any{})
	if ed := decodeAs[content.EditorDocument](t, rec); rec.Code != http.StatusOK || ed.Title != "Home" || ed.Status != content.StatusPublished {
		t.Fatalf("discard = %d %s", rec.Code, rec.Body)
	}

	rec = do(t, h, http.MethodGet, path(d.ID, "/versions?limit=2"), tenantA, nil)
	hist := decodeAs[struct {
		Versions []content.HistoryEntry `json:"versions"`
	}](t, rec)
	if len(hist.Versions) != 2 || hist.Versions[0].Action != content.ActionDiscarded {
		t.Fatalf("history = %s", rec.Body)
	}
	if rec := do(t, h, http.MethodGet, path(d.ID, "/versions?before=x"), tenantA, nil); rec.Code != http.StatusBadRequest {
		t.Errorf("bad before = %d", rec.Code)
	}
	// The discarded draft comes back as a new draft; nothing goes live.
	rec = do(t, h, http.MethodPost, path(d.ID, "/versions/"+itoa(hist.Versions[0].Version)+"/restore"), tenantA, nil)
	if ed := decodeAs[content.EditorDocument](t, rec); rec.Code != http.StatusOK || ed.Title != "Changed" || ed.Status != content.StatusChanged {
		t.Fatalf("restore = %d %s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodPost, path(d.ID, "/versions/x/restore"), tenantA, nil); rec.Code != http.StatusBadRequest {
		t.Errorf("bad version = %d", rec.Code)
	}
	rec = do(t, h, http.MethodPost, path(d.ID, "/unpublish"), tenantA, nil)
	if ed := decodeAs[content.EditorDocument](t, rec); rec.Code != http.StatusOK || ed.Status != content.StatusDraft || ed.Title != "Changed" {
		t.Fatalf("unpublish = %d %s", rec.Code, rec.Body)
	}
}

func itoa(n int) string { return strings.TrimSpace(strings.Repeat(" ", 0) + jsonNum(n)) }

func jsonNum(n int) string { b, _ := json.Marshal(n); return string(b) }

func TestDocumentJSONView(t *testing.T) {
	h := testRouter(t)
	d := newPage(t, h, "Home")
	if rec := do(t, h, http.MethodGet, path(d.ID, "/json?state=published"), tenantA, nil); rec.Code != http.StatusNotFound ||
		!strings.Contains(rec.Body.String(), "Not published yet") {
		t.Errorf("never published = %d %s", rec.Code, rec.Body)
	}
	do(t, h, http.MethodPost, path(d.ID, "/publish"), tenantA, nil)
	do(t, h, http.MethodPut, path(d.ID, "/draft"), tenantA, map[string]any{"title": "Draft title"})
	if rec := do(t, h, http.MethodPatch, "/api/v1/documents/"+d.ID.String(), tenantA, map[string]any{"tags": []string{pressTag}}); rec.Code != http.StatusOK {
		t.Fatalf("tag it = %d %s", rec.Code, rec.Body)
	}
	for state, want := range map[string]string{"draft": "Draft title", "": "Draft title", "published": `"Home"`} {
		rec := do(t, h, http.MethodGet, path(d.ID, "/json?locale=da&state="+state), tenantA, nil)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), want) || rec.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("state %q = %d %s", state, rec.Code, rec.Body)
		}
		// US-R138 AC-1: what it is, whether it is live, and since when.
		env := decodeAs[map[string]any](t, rec)
		status := map[bool]string{true: "published", false: "changed"}[state == "published"]
		if env["id"] != d.ID.String() || env["type"] != "page" || env["slug"] != "home" || env["locale"] != "da" || env["status"] != status || env["updatedAt"] == nil {
			t.Errorf("state %q says %v", state, env)
		}
		// Tags are live at once, so the draft has them as the live page does.
		if !strings.Contains(rec.Body.String(), `"tags":["`+pressTag+`"]`) {
			t.Errorf("state %q has no tags: %s", state, rec.Body)
		}
	}
	if rec := do(t, h, http.MethodGet, path(d.ID, "/json?state=x"), tenantA, nil); rec.Code != http.StatusBadRequest {
		t.Errorf("bad state = %d", rec.Code)
	}
}

func TestScheduleRoutes(t *testing.T) {
	h := testRouter(t)
	d := newPage(t, h, "Home")
	if rec := do(t, h, http.MethodGet, path(d.ID, "/schedule"), tenantA, nil); rec.Code != http.StatusNotFound {
		t.Errorf("no schedule = %d", rec.Code)
	}
	rec := do(t, h, http.MethodPost, path(d.ID, "/schedule"), tenantA, map[string]any{"publishAt": time.Now().Add(-time.Hour)})
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Pick a time in the future") {
		t.Errorf("past = %d %s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodPost, path(d.ID, "/schedule"), tenantA, map[string]any{"publishAt": time.Now().Add(time.Hour)}); rec.Code != http.StatusCreated {
		t.Fatalf("schedule = %d %s", rec.Code, rec.Body)
	}
	tree := decodeAs[struct {
		Documents []content.TreeItem `json:"documents"`
	}](t, do(t, h, http.MethodGet, "/api/v1/documents/tree", tenantA, nil))
	if len(tree.Documents) != 1 || tree.Documents[0].ScheduledAt == nil {
		t.Errorf("tree = %+v", tree)
	}
	if rec := do(t, h, http.MethodDelete, path(d.ID, "/schedule"), tenantA, nil); rec.Code != http.StatusNoContent {
		t.Errorf("cancel = %d", rec.Code)
	}
	if rec := do(t, h, http.MethodDelete, path(d.ID, "/schedule"), tenantA, nil); rec.Code != http.StatusNotFound {
		t.Errorf("cancel twice = %d", rec.Code)
	}
}

func TestTreeFiltersAndHidesSingletons(t *testing.T) {
	h := testRouter(t)
	newPage(t, h, "Home")
	newPage(t, h, plainTitle)
	rec := do(t, h, http.MethodGet, "/api/v1/documents/tree?q=havn&type=page", tenantA, nil)
	tree := decodeAs[struct {
		Documents []content.TreeItem `json:"documents"`
	}](t, rec)
	if len(tree.Documents) != 1 || tree.Documents[0].Title != plainTitle {
		t.Errorf("tree = %s", rec.Body)
	}
	if rec := do(t, h, http.MethodGet, "/api/v1/documents/tree", tenantB, nil); !strings.Contains(rec.Body.String(), `"documents":[]`) {
		t.Errorf("other tenant = %s", rec.Body)
	}
}

func TestDuplicateDocument(t *testing.T) {
	h := testRouter(t)
	d := newPage(t, h, plainTitle)
	rec := do(t, h, http.MethodPost, path(d.ID, "/duplicate"), tenantA, nil)
	cp := decodeAs[content.Document](t, rec)
	if rec.Code != http.StatusCreated || cp.Title != plainTitle+" copy" || cp.Slug != "midnat-havn-copy" || cp.Status != content.StatusDraft {
		t.Fatalf("duplicate = %d %s", rec.Code, rec.Body)
	}
	rec = do(t, h, http.MethodPost, path(d.ID, "/duplicate"), tenantA, nil)
	if cp := decodeAs[content.Document](t, rec); cp.Slug != "midnat-havn-copy-2" {
		t.Errorf("second copy slug = %q", cp.Slug)
	}
}

// An Editor may put a draft in the bin but not a published page (US-R125);
// the editor routes answer by role through the real router.
func TestEditorRolesThroughTheRouter(t *testing.T) {
	store := content.NewMemoryStore()
	tid := uuid.MustParse(tenantA)
	draft, _ := store.Create(context.Background(), tid, content.CreateInput{Type: "page", Slug: "d", Title: "D"})
	live, _ := store.Create(context.Background(), tid, content.CreateInput{Type: "page", Slug: "l", Title: "L"})
	_, _ = store.Publish(context.Background(), tid, live.ID)
	as := func(role auth.Role) http.Handler {
		return NewRouter(Deps{Store: store, Schemas: schema.Static{R: mustRegistry(t)}, Verifier: fixedVerifier{auth.Actor{Sub: "u", Tenant: tenantA, Role: role}}})
	}
	call := func(h http.Handler, method, p string) int {
		r := httptest.NewRequest(method, p, strings.NewReader(""))
		r.Header.Set("Authorization", "Bearer x")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	cases := []struct {
		role   auth.Role
		method string
		path   string
		want   int
	}{
		{auth.RoleViewer, http.MethodGet, path(draft.ID, "/draft"), http.StatusOK},
		{auth.RoleViewer, http.MethodGet, path(draft.ID, "/versions"), http.StatusOK},
		{auth.RoleViewer, http.MethodGet, path(draft.ID, "/versions/1"), http.StatusOK},
		{auth.RoleViewer, http.MethodPut, path(draft.ID, "/draft"), http.StatusForbidden},
		{auth.RoleViewer, http.MethodPost, path(draft.ID, "/versions/1/restore"), http.StatusForbidden},
		{auth.RoleViewer, http.MethodPost, path(live.ID, "/discard"), http.StatusForbidden},
		{auth.RoleReviewer, http.MethodPost, path(live.ID, "/discard"), http.StatusForbidden},
		{auth.RoleReviewer, http.MethodPost, path(live.ID, "/versions/1/restore"), http.StatusForbidden},
		{auth.RoleEditor, http.MethodPost, path(live.ID, "/discard"), http.StatusConflict}, // may, but nothing differs
		{auth.RoleViewer, http.MethodPost, path(live.ID, "/unpublish"), http.StatusForbidden},
		{auth.RoleReviewer, http.MethodPost, path(live.ID, "/unpublish"), http.StatusForbidden},
		{auth.RoleEditor, http.MethodPost, path(live.ID, "/unpublish"), http.StatusForbidden},
		{auth.RoleEditor, http.MethodPost, path(draft.ID, "/publish"), http.StatusForbidden},
		{auth.RoleEditor, http.MethodPost, path(draft.ID, "/schedule"), http.StatusForbidden},
		{auth.RoleEditor, http.MethodDelete, path(live.ID, ""), http.StatusForbidden},
		{auth.RoleEditor, http.MethodDelete, path(draft.ID, ""), http.StatusOK},
		{auth.RolePublisher, http.MethodDelete, path(live.ID, ""), http.StatusOK},
	}
	for _, tc := range cases {
		if got := call(as(tc.role), tc.method, tc.path); got != tc.want {
			t.Errorf("%s %s %s = %d, want %d", tc.role, tc.method, tc.path, got, tc.want)
		}
	}
}

func TestEditorRoutesWithoutAnEditorialStore(t *testing.T) {
	h := NewRouter(Deps{Store: plainStore{content.NewMemoryStore()}, Schemas: schema.Static{R: mustRegistry(t)}})
	for _, p := range []string{"/api/v1/documents/tree", path(uuid.New(), "/draft")} {
		if rec := do(t, h, http.MethodGet, p, tenantA, nil); rec.Code != http.StatusNotImplemented {
			t.Errorf("%s = %d", p, rec.Code)
		}
	}
}

// plainStore hides the memory store's editor side.
type plainStore struct{ content.Store }

func TestScheduleCheck(t *testing.T) {
	check := ScheduleCheck(Deps{Store: content.NewMemoryStore(), Schemas: schema.Static{R: mustRegistry(t)}, DefaultLocale: "da"})
	empty := content.EditorDocument{Type: "page", Body: json.RawMessage(`{"body":[{"_type":"video_embed"}]}`)}
	if err := check(context.Background(), uuid.Nil, empty); err == nil || err.Error() != "1 problem(s) need fixing before publishing" {
		t.Errorf("empty = %v", err)
	}
	unknown := content.EditorDocument{Type: "no-such-type", Body: json.RawMessage(`{}`)}
	if err := check(context.Background(), uuid.Nil, unknown); err == nil {
		t.Error("a type the project does not have passed")
	}
	if err := check(context.Background(), uuid.Nil, content.EditorDocument{Type: "page", Body: json.RawMessage(`{}`)}); err != nil {
		t.Errorf("full = %v", err)
	}
	if err := check(context.Background(), uuid.Nil, content.EditorDocument{Type: "page", Body: json.RawMessage(`[]`)}); err == nil {
		t.Error("broken body passed")
	}
}

// failingSource cannot load any project's content model.
type failingSource struct{ calls *int }

func (f failingSource) Registry(context.Context, uuid.UUID) (*schema.Registry, error) {
	*f.calls++
	return nil, errors.New("no model")
}

// A scheduled publish reports the document's languages from its project's
// own model, and none when the model cannot be read.
func TestServerContextReadsTheProjectsModel(t *testing.T) {
	ctx := context.Background()
	store := content.NewMemoryStore()
	var events []content.Event
	store.SetOutbox(func(_ context.Context, ev content.Event) { events = append(events, ev) })
	tid := uuid.MustParse(tenantA)
	d, err := store.Create(ctx, tid, content.CreateInput{Type: "page", Slug: "home", Title: plainTitle})
	if err != nil {
		t.Fatal(err)
	}
	reg := mustRegistry(t)
	if _, err := store.PublishDraft(ServerContext(ctx, schema.Static{R: reg}, ""), tid, d.ID, nil, "scheduled"); err != nil {
		t.Fatal(err)
	}
	if len(events) == 0 || !slices.Equal(events[len(events)-1].Locales, documentLocales(reg, d)) {
		t.Fatalf("events = %+v", events)
	}

	calls := 0
	if _, err := store.UnpublishDraft(ServerContext(ctx, failingSource{&calls}, ""), tid, d.ID, nil); err != nil {
		t.Fatal(err)
	}
	if last := events[len(events)-1]; calls == 0 || len(last.Locales) != 0 {
		t.Errorf("calls = %d, locales = %v", calls, last.Locales)
	}
}

func TestScheduleCheckWithoutAModel(t *testing.T) {
	calls := 0
	check := ScheduleCheck(Deps{Store: content.NewMemoryStore(), Schemas: failingSource{&calls}})
	if err := check(context.Background(), uuid.Nil, content.EditorDocument{Type: "page", Body: json.RawMessage(`{}`)}); err == nil || calls != 1 {
		t.Errorf("err = %v, calls = %d", err, calls)
	}
}

// Without an editor store, the problems are the stored document's.
func TestProblemsWithoutAnEditorialStore(t *testing.T) {
	store := content.NewMemoryStore()
	d, err := store.Create(context.Background(), uuid.MustParse(tenantA), content.CreateInput{Type: "page", Slug: "home", Title: plainTitle})
	if err != nil {
		t.Fatal(err)
	}
	h := NewRouter(Deps{Store: plainStore{store}, Schemas: schema.Static{R: mustRegistry(t)}})
	if rec := do(t, h, http.MethodGet, path(d.ID, "/problems"), tenantA, nil); rec.Code != http.StatusOK {
		t.Errorf("problems = %d %s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodGet, path(uuid.New(), "/problems"), tenantA, nil); rec.Code != http.StatusNotFound {
		t.Errorf("problems of nothing = %d", rec.Code)
	}
}
