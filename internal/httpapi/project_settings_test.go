package httpapi

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/testfake"
)

const homePath = "/api/v1/settings/home"

// home checks GET /settings/home for a project.
func (e globalsEnv) home(t *testing.T, when, tenant, source, chosen, page string) {
	t.Helper()
	rec := do(t, e.h, http.MethodGet, homePath, tenant, nil)
	wantStatus(t, rec, http.StatusOK, when)
	got := decodeInto[HomePage](t, rec)
	id, setting := "", ""
	if got.Document != nil {
		id = got.Document.ID.String()
		if got.Document.Type == "" || got.Document.Slug == "" || got.Document.Title == "" {
			t.Errorf("%s: a client cannot open %+v", when, got.Document)
		}
	}
	if got.DocumentID != nil {
		setting = got.DocumentID.String()
	}
	if got.Source != source || id != page || setting != chosen {
		t.Errorf("%s: home = %s, setting %q, page %q; want %s, %q, %q", when, got.Source, setting, id, source, chosen, page)
	}
}

// US-R041, US-R042: a project opens on the chosen page; without one on the
// page with the slug "home"; without either on nothing.
func TestTheHomePage(t *testing.T) {
	e := newGlobalsEnv(t)
	put := func(id any, want int, what string) {
		t.Helper()
		wantStatus(t, do(t, e.h, http.MethodPut, homePath, tenantA, map[string]any{"documentId": id}), want, what)
	}
	e.home(t, "an empty project", tenantA, "none", "", "")

	first := e.page(t, pageTitle, "home")
	e.home(t, "a page called home", tenantA, "slug", "", first)
	front := e.page(t, testfake.Album(1).Title, "front")
	put(front, http.StatusOK, "choose")
	e.home(t, "chosen", tenantA, "setting", front, front)

	// The choice is the document, not its address.
	wantStatus(t, do(t, e.h, http.MethodPut, "/api/v1/documents/"+front+"/draft", tenantA, map[string]any{"slug": "forside"}), http.StatusOK, "new slug")
	e.home(t, "after a new slug", tenantA, "setting", front, front)

	// In the bin it counts as not chosen; restored, it is the home page again.
	wantStatus(t, do(t, e.h, http.MethodDelete, "/api/v1/documents/"+front, tenantA, nil), http.StatusOK, "bin")
	e.home(t, "in the bin", tenantA, "slug", front, first)
	put(front, http.StatusUnprocessableEntity, "choose a page in the bin")
	wantStatus(t, do(t, e.h, http.MethodPost, "/api/v1/documents/"+front+"/restore", tenantA, nil), http.StatusOK, "restore")
	e.home(t, "restored", tenantA, "setting", front, front)

	put(nil, http.StatusOK, "clear")
	e.home(t, "cleared", tenantA, "slug", "", first)
	wantStatus(t, do(t, e.h, http.MethodDelete, "/api/v1/documents/"+first, tenantA, nil), http.StatusOK, "bin home")
	e.home(t, "no page left", tenantA, "none", "", "")
}

// A global component is no page of the site, whatever its slug; and nothing of
// another project can be chosen or is found.
func TestTheHomePageIsAPageOfThisProject(t *testing.T) {
	e := newGlobalsEnv(t)
	e.component(t, "Home", schema.KindGlobal, schema.Field{Name: "note", Type: schema.TypeString})
	g := e.save(t, "Home", map[string]any{"note": description}, 0)
	if g.Slug != "home" {
		t.Fatalf("control: the global's slug is %q", g.Slug)
	}
	e.home(t, "a global called home", tenantA, "none", "", "")
	page := e.page(t, pageTitle, "home")
	e.home(t, "another project", tenantB, "none", "", "")
	for what, c := range map[string]struct {
		tenant string
		id     any
		want   int
	}{
		"a global":                {tenantA, g.ID.String(), http.StatusUnprocessableEntity},
		"no document":             {tenantA, uuid.NewString(), http.StatusUnprocessableEntity},
		"another project's page":  {tenantB, page, http.StatusUnprocessableEntity},
		"something that is no id": {tenantA, "home", http.StatusBadRequest},
	} {
		rec := do(t, e.h, http.MethodPut, homePath, c.tenant, map[string]any{"documentId": c.id})
		wantStatus(t, rec, c.want, what)
	}
}

// Of two pages with the slug home, in two types, the oldest is meant.
func TestTheOldestPageCalledHome(t *testing.T) {
	e := newGlobalsEnv(t)
	e.component(t, "landing", schema.KindContentType)
	first := e.page(t, pageTitle, "home")
	if _, err := e.docs.Create(context.Background(), e.tid, content.CreateInput{Type: "landing", Slug: "home", Title: otherName, Body: []byte(`{}`)}); err != nil {
		t.Fatal(err)
	}
	e.home(t, "two", tenantA, "slug", "", first)
}

func TestTheProjectsLocales(t *testing.T) {
	e := newGlobalsEnv(t)
	const path = "/api/v1/settings/locales"
	read := func(tenant, want string) {
		t.Helper()
		rec := do(t, e.h, http.MethodGet, path, tenant, nil)
		wantStatus(t, rec, http.StatusOK, "read")
		if got := rec.Body.String(); got != want+"\n" {
			t.Errorf("locales = %s, want %s", got, want)
		}
	}
	read(tenantA, `{"locales":[]}`)
	wantStatus(t, do(t, e.h, http.MethodPut, path, tenantA, map[string]any{"locales": []string{"da", "en-GB", "da"}}), http.StatusOK, "set")
	wantStatus(t, do(t, e.h, http.MethodPut, path, tenantA, map[string]any{"locales": []string{"Danish"}}), http.StatusBadRequest, "no language tag")
	read(tenantA, `{"locales":["da","en-GB"]}`)
	read(tenantB, `{"locales":[]}`)
}

// Without a settings store the routes say so.
func TestProjectSettingsWithoutAStore(t *testing.T) {
	h := NewRouter(Deps{Store: content.NewMemoryStore()})
	for _, c := range [][2]string{{http.MethodGet, homePath}, {http.MethodPut, homePath}, {http.MethodGet, "/api/v1/settings/locales"}, {http.MethodPut, "/api/v1/settings/locales"}, {http.MethodGet, zonePath}, {http.MethodPut, zonePath}} {
		wantStatus(t, do(t, h, c[0], c[1], tenantA, map[string]any{}), http.StatusNotImplemented, c[0]+" "+c[1])
	}
}

const zonePath = "/api/v1/settings/time-zone"

// The project's time zone: none from the start, only a known name, one per
// project, and in the audit log.
func TestTheProjectsTimeZone(t *testing.T) {
	e := newCompEnv(t)
	read := func(tenant, want string) {
		t.Helper()
		rec := do(t, e.h, http.MethodGet, zonePath, tenant, nil)
		wantStatus(t, rec, http.StatusOK, "read")
		if got := decodeInto[timeZoneSetting](t, rec).TimeZone; got != want {
			t.Errorf("time zone = %q, want %q", got, want)
		}
	}
	read(tenantA, "")
	rec := do(t, e.h, http.MethodPut, zonePath, tenantA, map[string]any{"timeZone": " Europe/Copenhagen "})
	wantStatus(t, rec, http.StatusOK, "set")
	if got := decodeInto[timeZoneSetting](t, rec).TimeZone; got != "Europe/Copenhagen" {
		t.Errorf("answer = %q", got)
	}
	if log := e.logs.String(); !strings.Contains(log, "project.time_zone_set") || !strings.Contains(log, "Europe/Copenhagen") {
		t.Error("the change is not in the audit log")
	}
	for _, unknown := range []string{"Europe/Atlantis", "Local", "+01:00"} {
		rec := do(t, e.h, http.MethodPut, zonePath, tenantA, map[string]any{"timeZone": unknown})
		wantStatus(t, rec, http.StatusBadRequest, unknown)
		if got := decodeInto[map[string]string](t, rec)["code"]; got != "invalid_time_zone" {
			t.Errorf("%s: code = %q", unknown, got)
		}
	}
	read(tenantA, "Europe/Copenhagen")
	read(tenantB, "")
	wantStatus(t, do(t, e.h, http.MethodPut, zonePath, tenantA, map[string]any{"timeZone": ""}), http.StatusOK, "clear")
	read(tenantA, "")
}
