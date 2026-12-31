package httpapi

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/gettingstarted"
	"github.com/30blackbirds/resotone/internal/testfake"
)

const (
	guidePath     = "/api/v1/getting-started"
	dismissedPath = "/api/v1/getting-started/dismissed"
	examplePath   = "/api/v1/example-page"
)

// guideEnv is a project two people share; as sends a request from one of them.
type guideEnv struct {
	t     *testing.T
	store gettingstarted.Store
}

func (e guideEnv) as(tenant string, person uuid.UUID, role auth.Role, method, path, body string) *httptest.ResponseRecorder {
	e.t.Helper()
	h := NewRouter(Deps{
		Store: content.NewMemoryStore(), GettingStarted: e.store,
		Verifier: fixedVerifier{auth.Actor{Sub: "u", Tenant: tenant, Role: role, UserID: person}},
	})
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer x")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func (e guideEnv) state(tenant string, person uuid.UUID) gettingstarted.State {
	e.t.Helper()
	w := e.as(tenant, person, auth.RoleViewer, http.MethodGet, guidePath, "")
	wantStatus(e.t, w, http.StatusOK, "read")
	return decodeInto[gettingstarted.State](e.t, w)
}

// US-R300, US-R306: the marks and the choices are the project's, dismissed is
// the person's.
func TestGettingStartedIsSharedAndDismissedIsNot(t *testing.T) {
	e := guideEnv{t, gettingstarted.NewMemoryStore()}
	one, two := uuid.New(), uuid.New()
	if w := e.as(tenantA, one, auth.RoleViewer, http.MethodGet, guidePath, ""); strings.TrimSpace(w.Body.String()) != `{"done":[],"source":"","framework":"","dismissed":false}` {
		t.Fatalf("a new project = %s", w.Body)
	}
	w := e.as(tenantA, one, auth.RoleEditor, http.MethodPatch, guidePath, `{"done":{"components":true,"page":true},"framework":"nuxt","source":"existing"}`)
	wantStatus(t, w, http.StatusOK, "mark")
	if got := decodeInto[gettingstarted.State](t, w); !slices.Equal(got.Done, []string{"components", "page"}) {
		t.Errorf("the answer to a mark = %+v", got)
	}
	wantStatus(t, e.as(tenantA, one, auth.RoleEditor, http.MethodPatch, guidePath, `{"done":{"components":false}}`), http.StatusOK, "take a mark away")
	w = e.as(tenantA, one, auth.RoleViewer, http.MethodPut, dismissedPath, `{"dismissed":true}`)
	wantStatus(t, w, http.StatusOK, "dismiss")
	if !decodeInto[gettingstarted.State](t, w).Dismissed || !e.state(tenantA, one).Dismissed {
		t.Error("not dismissed")
	}
	got := e.state(tenantA, two)
	if !slices.Equal(got.Done, []string{"page"}) || got.Framework != "nuxt" || got.Source != "existing" || got.Dismissed {
		t.Errorf("the other person sees %+v", got)
	}
	if got := e.state(tenantB, one); len(got.Done) != 0 || got.Framework != "" || got.Dismissed {
		t.Errorf("another project has %+v", got)
	}
	wantStatus(t, e.as(tenantA, one, auth.RoleViewer, http.MethodPut, dismissedPath, `{"dismissed":false}`), http.StatusOK, "bring back")
	if e.state(tenantA, one).Dismissed {
		t.Error("not brought back")
	}
}

func TestWhoMayMarkGettingStarted(t *testing.T) {
	e := guideEnv{t, gettingstarted.NewMemoryStore()}
	for role, want := range map[auth.Role]int{
		auth.RoleNone: http.StatusForbidden, auth.RoleViewer: http.StatusForbidden, auth.RoleReviewer: http.StatusForbidden,
		auth.RoleEditor: http.StatusOK, auth.RolePublisher: http.StatusOK, auth.RoleDeveloper: http.StatusOK, auth.RoleAdmin: http.StatusOK,
	} {
		if w := e.as(tenantA, uuid.New(), role, http.MethodPatch, guidePath, `{"done":{"team":true}}`); w.Code != want {
			t.Errorf("%v marks = %d, want %d", role, w.Code, want)
		}
		read := http.StatusOK
		if role == auth.RoleNone {
			read = http.StatusForbidden
		}
		if w := e.as(tenantA, uuid.New(), role, http.MethodGet, guidePath, ""); w.Code != read {
			t.Errorf("%v reads = %d", role, w.Code)
		}
		if w := e.as(tenantA, uuid.New(), role, http.MethodPut, dismissedPath, `{"dismissed":true}`); w.Code != read {
			t.Errorf("%v dismisses = %d", role, w.Code)
		}
	}
}

func TestGettingStartedRefusesWhatItDoesNotKnow(t *testing.T) {
	e := guideEnv{t, gettingstarted.NewMemoryStore()}
	for _, body := range []string{`{"done":{"project":true}}`, `{"framework":"cobol"}`, `{"source":"storyblok"}`, `{}`, `{"done":[]}`} {
		if w := e.as(tenantA, uuid.New(), auth.RoleAdmin, http.MethodPatch, guidePath, body); w.Code != http.StatusBadRequest {
			t.Errorf("%s = %d %s", body, w.Code, w.Body)
		}
	}
	if w := e.as(tenantA, uuid.New(), auth.RoleAdmin, http.MethodPut, dismissedPath, `[]`); w.Code != http.StatusBadRequest {
		t.Errorf("dismissed [] = %d", w.Code)
	}
	none := guideEnv{t, nil}
	for path, method := range map[string]string{guidePath: http.MethodGet, dismissedPath: http.MethodPut} {
		if w := none.as(tenantA, uuid.New(), auth.RoleAdmin, method, path, `{}`); w.Code != http.StatusNotImplemented {
			t.Errorf("%s without a store = %d", path, w.Code)
		}
	}
	if w := none.as(tenantA, uuid.New(), auth.RoleAdmin, http.MethodPatch, guidePath, `{}`); w.Code != http.StatusNotImplemented {
		t.Errorf("mark without a store = %d", w.Code)
	}
}

// US-R161: the example is the home page in the project's default language;
// without a published home page, the page that was published first.
func TestTheExamplePage(t *testing.T) {
	e := newGlobalsEnv(t)
	example := func(when, wantSlug, wantLocale string) {
		t.Helper()
		rec := do(t, e.h, http.MethodGet, examplePath, tenantA, nil)
		wantStatus(t, rec, http.StatusOK, when)
		got := decodeInto[ExamplePage](t, rec)
		slug := ""
		if got.Page != nil {
			slug = got.Page.Slug
			if got.Page.Type != "page" {
				t.Errorf("%s: type = %q", when, got.Page.Type)
			}
		}
		if slug != wantSlug || got.Locale != wantLocale {
			t.Errorf("%s: the example is %q in %q, want %q in %q", when, slug, got.Locale, wantSlug, wantLocale)
		}
	}
	installation := "da"
	example("an empty project", "", installation)
	e.save(t, "General", map[string]any{"siteName": siteName}, 0)
	wantStatus(t, do(t, e.h, http.MethodPost, "/api/v1/globals/General/publish", tenantA, map[string]any{}), http.StatusOK, "publish the global")
	home, err := e.docs.Create(t.Context(), e.tid, content.CreateInput{Type: "page", Slug: "home", Title: pageTitle, Body: []byte(`{}`)})
	if err != nil {
		t.Fatal(err)
	}
	example("a global and a draft are no example", "", installation)

	wantStatus(t, do(t, e.h, http.MethodPut, "/api/v1/settings/languages", tenantA, map[string]any{"locales": []string{"en", "da"}, "defaultLocale": "en"}), http.StatusOK, "languages")
	wantStatus(t, do(t, e.h, http.MethodPost, "/api/v1/document-folders", tenantA, map[string]any{"name": "Tours"}), http.StatusCreated, "folder")
	first := e.page(t, testfake.Album(1).Title, "tours/first")
	e.page(t, testfake.Album(2).Title, "second")
	example("the home page is a draft", "tours/first", "en")
	wantStatus(t, do(t, e.h, http.MethodPost, "/api/v1/documents/"+home.ID.String()+"/publish", tenantA, nil), http.StatusOK, "publish home")
	example("the home page is published", "home", "en")
	wantStatus(t, do(t, e.h, http.MethodPut, homePath, tenantA, map[string]any{"documentId": first}), http.StatusOK, "choose")
	example("another home page is chosen", "tours/first", "en")
	wantStatus(t, do(t, e.h, http.MethodGet, examplePath, tenantB, nil), http.StatusOK, "another project")

	bare := NewRouter(Deps{Store: content.NewMemoryStore(), DevHeader: true})
	if w := do(t, bare, http.MethodGet, examplePath, tenantA, nil); w.Code != http.StatusNotImplemented {
		t.Errorf("without settings = %d", w.Code)
	}
}
