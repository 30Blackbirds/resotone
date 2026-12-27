package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/delivery"
	"github.com/30blackbirds/resotone/internal/media"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/settings"
	"github.com/30blackbirds/resotone/internal/testfake"
)

// What the editor asks about a body nobody has saved: the rules it breaks
// (US-R113 AC-4) and the page it makes, which a Viewer sees too (US-R121 AC-4).

func (e compEnv) unsavedProblems(t *testing.T, tenant, typ string, body map[string]any) []schema.Problem {
	t.Helper()
	rec := do(t, e.h, http.MethodPost, "/api/v1/problems", tenant, map[string]any{"type": typ, "body": body})
	wantStatus(t, rec, http.StatusOK, "problems of an unsaved body")
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Error("the answer about an unsaved body may be cached")
	}
	return decodeInto[struct{ Problems []schema.Problem }](t, rec).Problems
}

// rulesOf is "path rule" for each problem.
func rulesOf(problems []schema.Problem) string {
	out := make([]string, 0, len(problems))
	for _, p := range problems {
		out = append(out, p.Path+" "+p.Rule)
	}
	return strings.Join(out, ", ")
}

func TestTheRulesAnUnsavedBodyBreaks(t *testing.T) {
	e := newCompEnv(t)
	e.createComp(t, "Gig", schema.KindContentType,
		map[string]any{"name": "heading", "type": "string", "i18n": true, "required": true, "maxLength": 5},
		map[string]any{"name": "code", "type": "string", "pattern": "[A-Z]{3}-[0-9]{2}"},
		map[string]any{"name": "seats", "type": "number", "min": 10, "max": 500},
	)
	for _, c := range []struct {
		name string
		body map[string]any
		want string
	}{
		{"an empty page is not scolded for what is still to be filled in", map[string]any{}, ""},
		{"too long in one language only", map[string]any{"heading": map[string]any{"da": "Rødgrød", "en": "Gig"}}, "heading.da maxLength"},
		// Five characters, ten bytes and five UTF-16 pairs' worth of emoji.
		{"characters are counted, not bytes", map[string]any{"heading": map[string]any{"da": "ærøå🎸"}}, ""},
		{"wrong pattern", map[string]any{"code": "abc-12"}, "code pattern"},
		{"the pattern is about the whole value", map[string]any{"code": "xABC-12"}, "code pattern"},
		{"right pattern", map[string]any{"code": "ABC-12"}, ""},
		{"below", map[string]any{"seats": 9}, "seats min"},
		{"above", map[string]any{"seats": 501}, "seats max"},
		{"several at once", map[string]any{"code": "no", "seats": 1}, "code pattern, seats min"},
	} {
		if got := rulesOf(e.unsavedProblems(t, tenantA, "Gig", c.body)); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}

	// The same rules as Publish keeps, on the same body, plus what is empty.
	body := map[string]any{"code": "no", "seats": 1}
	d := e.createDoc(t, "Gig", "gig", body)
	if got := rulesOf(e.problems(t, d.ID)); got != "heading required, code pattern, seats min" {
		t.Errorf("the saved body: %q", got)
	}
	// C9: the broken rules did not stop the save, and stop the publish.
	rec := do(t, e.h, http.MethodPost, "/api/v1/documents/"+d.ID.String()+"/publish", tenantA, map[string]any{})
	wantStatus(t, rec, http.StatusUnprocessableEntity, "publish with broken rules")
	if got := e.unsavedProblems(t, tenantA, "Gig", body); len(got) != 2 {
		t.Errorf("asking changed something: %v", got)
	}
}

func TestTheRulesOfAnUnsavedBodyRefusals(t *testing.T) {
	e := newCompEnv(t)
	e.createComp(t, "Gig", schema.KindContentType, map[string]any{"name": "code", "type": "string"})
	for name, c := range map[string]struct {
		tenant string
		body   any
		want   int
	}{
		"no project":                    {"", map[string]any{"type": "Gig", "body": map[string]any{}}, http.StatusForbidden},
		"another project's component":   {tenantB, map[string]any{"type": "Gig", "body": map[string]any{}}, http.StatusBadRequest},
		"a component that is not there": {tenantA, map[string]any{"type": "Nope", "body": map[string]any{}}, http.StatusBadRequest},
		"not an object":                 {tenantA, map[string]any{"type": "Gig", "body": []any{}}, http.StatusBadRequest},
		"an unknown key":                {tenantA, map[string]any{"type": "Gig", "slug": "x"}, http.StatusBadRequest},
	} {
		if rec := do(t, e.h, http.MethodPost, "/api/v1/problems", c.tenant, c.body); rec.Code != c.want {
			t.Errorf("%s = %d %s, want %d", name, rec.Code, rec.Body, c.want)
		}
	}
}

// A project whose languages leave out the installation's default could never
// fill in a required field in it: its own first language counts instead.
func TestARequiredFieldIsAboutTheProjectsMainLanguage(t *testing.T) {
	e := newCompEnv(t)
	e.createComp(t, "Gig", schema.KindContentType, map[string]any{"name": "heading", "type": "string", "i18n": true, "required": true})
	main := delivery.DefaultLocale
	scheduled := ScheduleCheck(Deps{Store: e.docs, Schemas: e.regs, Media: e.media, Settings: e.conf})
	other := e.createDoc(t, "Gig", "other", map[string]any{"heading": map[string]any{"sv": testfake.Tour(0).Name}})
	inMain := e.createDoc(t, "Gig", "main", map[string]any{"heading": map[string]any{main: testfake.Tour(1).Name}})
	for _, c := range []struct {
		locales           []string
		otherOK, inMainOK bool
	}{
		{[]string{}, false, true},
		{[]string{"sv", main}, false, true},
		{[]string{"sv", "nb"}, true, false},
	} {
		rec := do(t, e.h, http.MethodPut, "/api/v1/settings/locales", tenantA, map[string]any{"locales": c.locales})
		wantStatus(t, rec, http.StatusOK, "set languages")
		if got := len(e.problems(t, other.ID)) == 0; got != c.otherOK {
			t.Errorf("languages %v: a heading in sv only is fine = %v", c.locales, got)
		}
		if got := len(e.problems(t, inMain.ID)) == 0; got != c.inMainOK {
			t.Errorf("languages %v: a heading in %s only is fine = %v", c.locales, main, got)
		}
		// A scheduled publish asks the same.
		err := scheduled(t.Context(), uuid.MustParse(tenantA), content.EditorDocument{Type: "Gig", Body: other.Body})
		if got := err == nil; got != c.otherOK {
			t.Errorf("languages %v: a heading in sv only publishes on time = %v (%v)", c.locales, got, err)
		}
	}
}

// viewerOf is the same server for a signed-in Viewer of a project.
func viewerOf(d Deps, tenant string) http.Handler {
	d.Verifier = fixedVerifier{auth.Actor{Sub: "viewer", Tenant: tenant, Role: auth.RoleViewer}}
	return NewRouter(d)
}

func asBearer(t *testing.T, h http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(method, path, bytes.NewReader(raw))
	r.Header.Set("Authorization", "Bearer x")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

// projectFiles resolves a file as the app does: by project.
type projectFiles struct{ media *media.Service }

func (p projectFiles) ResolveAsset(ctx context.Context, tenant uuid.UUID, id, _ string) (map[string]any, bool) {
	aid, err := uuid.Parse(id)
	if err != nil {
		return nil, false
	}
	a, err := p.media.Get(ctx, tenant, aid)
	return map[string]any{"title": a.Filename}, err == nil
}

// A Viewer sees the page in the editor. The call stores nothing, shows the
// same as the draft's JSON, which a Viewer reads already, and resolves only
// files of the Viewer's own project.
func TestAViewerSeesThePreviewOfTheirOwnProjectOnly(t *testing.T) {
	mediaSvc := media.NewService(media.NewMemoryStore(), media.NewMemoryBackend(), media.NewURLBuilder("https://cdn.test"))
	store := content.NewMemoryStore()
	reg := schema.Build([]schema.Component{{
		Name: "gig", Kind: schema.KindContentType, Fields: []schema.Field{{Name: "cover", Type: schema.TypeAsset}},
	}})
	deps := Deps{Store: store, Schemas: schema.Static{R: reg}, Media: mediaSvc, Assets: projectFiles{mediaSvc}, Settings: settings.NewMemoryStore()}
	title := testfake.Album(0).Title
	cover, err := mediaSvc.Upload(context.Background(), uuid.MustParse(tenantA), "cover.png", "", []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\x0dIHDR"))
	if err != nil {
		t.Fatal(err)
	}
	d, err := store.Create(context.Background(), uuid.MustParse(tenantA), content.CreateInput{
		Type: "gig", Slug: "tour", Title: title, Body: json.RawMessage(`{"cover":"` + cover.ID.String() + `"}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	ask := map[string]any{"type": "gig", "slug": "tour", "title": title, "locale": "da", "body": map[string]any{"cover": cover.ID.String()}}

	own := viewerOf(deps, tenantA)
	rec := asBearer(t, own, http.MethodPost, "/api/v1/preview/envelope", ask)
	wantStatus(t, rec, http.StatusOK, "a Viewer's preview")
	saw := decodeInto[delivery.Envelope](t, rec)
	draft := decodeInto[delivery.Envelope](t, asBearer(t, own, http.MethodGet, path(d.ID, "/json?locale=da"), nil))
	if a, b := mustJSON(t, saw.Data), mustJSON(t, draft.Data); a != b || !strings.Contains(a, "cover.png") {
		t.Errorf("the preview has %s, the draft's JSON %s", a, b)
	}

	// Another project's Viewer, with the same body, gets no file out of it.
	rec = asBearer(t, viewerOf(deps, tenantB), http.MethodPost, "/api/v1/preview/envelope", ask)
	wantStatus(t, rec, http.StatusOK, "another project's Viewer")
	if strings.Contains(rec.Body.String(), "cover.png") {
		t.Errorf("another project's file came out: %s", rec.Body)
	}

	// Nothing was stored by either.
	after, err := store.Get(context.Background(), uuid.MustParse(tenantA), d.ID)
	if err != nil || after.Version != d.Version || !after.UpdatedAt.Equal(d.UpdatedAt) {
		t.Errorf("the document changed: %+v (%v)", after, err)
	}
	for _, tenant := range []string{tenantA, tenantB} {
		docs, err := store.List(context.Background(), uuid.MustParse(tenant), content.ListFilter{})
		if want := map[string]int{tenantA: 1, tenantB: 0}[tenant]; err != nil || len(docs) != want {
			t.Errorf("project %s has %d documents, want %d (%v)", tenant, len(docs), want, err)
		}
	}
	// And a Viewer still saves nothing.
	if rec := asBearer(t, own, http.MethodPut, path(d.ID, "/draft"), map[string]any{"title": "x"}); rec.Code != http.StatusForbidden {
		t.Errorf("a Viewer's save = %d", rec.Code)
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
