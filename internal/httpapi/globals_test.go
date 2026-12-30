package httpapi

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/components"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/settings"
	"github.com/30blackbirds/resotone/internal/testfake"
)

// Global settings (US-R150-R156). The values come from rockfaker, seed 42:
// the site is band 0, the pages are albums, the menu labels venues.
var (
	siteName    = testfake.Band(0).Name
	otherName   = testfake.Band(1).Name
	pageTitle   = testfake.Album(0).Title
	menuLabel   = testfake.Venue(0).Name
	description = testfake.Text(0)
	siteAddress = "https://" + testfake.Organisation(0).Hostname + "/"
)

type globalsEnv struct {
	compEnv
	tid uuid.UUID
}

// newGlobalsEnv is a project with a content type "page" and a global
// component "General" with a required "siteName" and a "footerText".
func newGlobalsEnv(t *testing.T) globalsEnv {
	t.Helper()
	e := globalsEnv{compEnv: newCompEnv(t), tid: uuid.MustParse(tenantA)}
	e.component(t, "page", schema.KindContentType, schema.Field{Name: "title", Type: schema.TypeString})
	e.component(t, "General", schema.KindGlobal,
		schema.Field{Name: "siteName", Type: schema.TypeString, Label: "Site name", Required: true},
		schema.Field{Name: "footerText", Type: schema.TypeString, Label: "Footer text"})
	return e
}

func (e globalsEnv) component(t *testing.T, name string, kind schema.Kind, fields ...schema.Field) schema.Component {
	t.Helper()
	c, err := e.svc.Create(context.Background(), e.tid, name, kind, fields...)
	if err != nil {
		t.Fatalf("create component %s: %v", name, err)
	}
	return c
}

// page makes a published page and returns its id.
func (e globalsEnv) page(t *testing.T, title, slug string) string {
	t.Helper()
	d, err := e.docs.Create(context.Background(), e.tid, content.CreateInput{Type: "page", Slug: slug, Title: title, Body: []byte(`{"title":"` + title + `"}`)})
	if err != nil {
		t.Fatal(err)
	}
	wantStatus(t, do(t, e.h, http.MethodPost, "/api/v1/documents/"+d.ID.String()+"/publish", tenantA, nil), http.StatusOK, "publish page")
	return d.ID.String()
}

func (e globalsEnv) list(t *testing.T) []Global {
	t.Helper()
	rec := do(t, e.h, http.MethodGet, "/api/v1/globals", tenantA, nil)
	wantStatus(t, rec, http.StatusOK, "list globals")
	return decodeInto[struct{ Globals []Global }](t, rec).Globals
}

func (e globalsEnv) save(t *testing.T, name string, body map[string]any, base int) content.EditorDocument {
	t.Helper()
	rec := do(t, e.h, http.MethodPut, "/api/v1/globals/"+name+"/draft", tenantA, map[string]any{"body": body, "baseVersion": base})
	wantStatus(t, rec, http.StatusOK, "save "+name)
	return decodeInto[content.EditorDocument](t, rec)
}

func names(gs []Global) []string {
	out := make([]string, len(gs))
	for i, g := range gs {
		out[i] = g.Component.Name
	}
	return out
}

func TestGlobalsAreTheProjectsGlobalComponents(t *testing.T) {
	e := globalsEnv{compEnv: newCompEnv(t), tid: uuid.MustParse(tenantA)}
	// US-R150: a project with no global components has no tabs.
	if gs := e.list(t); len(gs) != 0 {
		t.Fatalf("globals = %v, want none", names(gs))
	}
	e.component(t, "page", schema.KindContentType)
	e.component(t, "General", schema.KindGlobal, schema.Field{Name: "siteName", Type: schema.TypeString})
	e.component(t, "quote", schema.KindNestable)
	if got := names(e.list(t)); strings.Join(got, ",") != "General" {
		t.Fatalf("globals = %v, want [General]: content types and nestables are not tabs", got)
	}
	// A new global component is a tab at once (US-R150), and so is an SEO
	// defaults component (US-R151).
	e.component(t, "SeoDefaults", schema.KindGlobal, schema.Field{Name: "titlePattern", Type: schema.TypeString})
	gs := e.list(t)
	if got := names(gs); strings.Join(got, ",") != "General,SeoDefaults" {
		t.Fatalf("globals = %v", got)
	}
	// Not saved yet: an empty draft at the component's fixed slug.
	if d := gs[1].Document; d.ID != uuid.Nil || d.Version != 0 || d.Slug != "seodefaults" || d.Status != content.StatusDraft {
		t.Fatalf("unsaved global = %+v", d)
	}
	if gs[0].Navigation {
		t.Fatal("General is not a navigation")
	}
}

func TestSaveAGlobalDraftMakesItsDocumentOnce(t *testing.T) {
	e := newGlobalsEnv(t)
	d := e.save(t, "General", map[string]any{"siteName": siteName}, 0)
	if d.ID == uuid.Nil || d.Version != 1 || d.Status != content.StatusDraft || d.Type != "General" {
		t.Fatalf("first save = %+v", d)
	}
	// The next save updates the same document.
	d2 := e.save(t, "General", map[string]any{"siteName": otherName}, d.Version)
	if d2.ID != d.ID || d2.Version != 2 {
		t.Fatalf("second save = %+v, want the same document at version 2", d2)
	}
	rec := do(t, e.h, http.MethodGet, "/api/v1/globals/General", tenantA, nil)
	wantStatus(t, rec, http.StatusOK, "get")
	if g := decodeInto[Global](t, rec); !strings.Contains(string(g.Document.Body), otherName) {
		t.Fatalf("read back %s", g.Document.Body)
	}
	// A save over an older version is refused and writes nothing (US-R141).
	rec = do(t, e.h, http.MethodPut, "/api/v1/globals/General/draft", tenantA, map[string]any{"body": map[string]any{"siteName": siteName}, "baseVersion": 1})
	wantStatus(t, rec, http.StatusConflict, "stale save")
	// A first save that did not see the document someone else made is one too.
	rec = do(t, e.h, http.MethodPut, "/api/v1/globals/General/draft", tenantA, map[string]any{"body": map[string]any{}, "baseVersion": 0})
	wantStatus(t, rec, http.StatusConflict, "save over a document made meanwhile")
	// Global settings never show in the page tree (US-R110).
	rec = do(t, e.h, http.MethodGet, "/api/v1/documents/tree", tenantA, nil)
	if strings.Contains(rec.Body.String(), "General") {
		t.Fatalf("tree lists the global: %s", rec.Body)
	}
}

func TestSaveAGlobalDraftRefusesTheWrongShape(t *testing.T) {
	e := newGlobalsEnv(t)
	rec := do(t, e.h, http.MethodPut, "/api/v1/globals/General/draft", tenantA, map[string]any{"body": map[string]any{"siteName": 7}})
	wantStatus(t, rec, http.StatusUnprocessableEntity, "number in a text field")
	rec = do(t, e.h, http.MethodPut, "/api/v1/globals/General/draft", tenantA, map[string]any{})
	wantStatus(t, rec, http.StatusBadRequest, "no body")
	rec = do(t, e.h, http.MethodPut, "/api/v1/globals/Nowhere/draft", tenantA, map[string]any{"body": map[string]any{}})
	wantStatus(t, rec, http.StatusNotFound, "unknown global")
	rec = do(t, e.h, http.MethodPut, "/api/v1/globals/page/draft", tenantA, map[string]any{"body": map[string]any{}})
	wantStatus(t, rec, http.StatusNotFound, "a content type is not a global")
}

func TestPublishAGlobal(t *testing.T) {
	e := newGlobalsEnv(t)
	// Nothing saved: nothing to publish.
	rec := do(t, e.h, http.MethodPost, "/api/v1/globals/General/publish", tenantA, nil)
	wantStatus(t, rec, http.StatusNotFound, "publish before a save")

	// US-R155: an empty required field blocks Publish; Save is allowed.
	d := e.save(t, "General", map[string]any{"footerText": description}, 0)
	rec = do(t, e.h, http.MethodPost, "/api/v1/globals/General/publish", tenantA, map[string]any{"baseVersion": d.Version})
	wantStatus(t, rec, http.StatusUnprocessableEntity, "publish with siteName empty")
	if !strings.Contains(rec.Body.String(), `"rule_broken"`) || !strings.Contains(rec.Body.String(), `"siteName"`) {
		t.Fatalf("problems = %s", rec.Body)
	}

	d = e.save(t, "General", map[string]any{"siteName": siteName, "footerText": description}, d.Version)
	rec = do(t, e.h, http.MethodPost, "/api/v1/globals/General/publish", tenantA, map[string]any{"baseVersion": d.Version})
	wantStatus(t, rec, http.StatusOK, "publish")
	out := decodeInto[struct {
		Document         content.EditorDocument
		AlreadyPublished bool
	}](t, rec)
	if out.Document.Status != content.StatusPublished || out.AlreadyPublished {
		t.Fatalf("publish = %+v", out)
	}
	rec = do(t, e.h, http.MethodPost, "/api/v1/globals/General/publish", tenantA, nil)
	if !strings.Contains(rec.Body.String(), `"alreadyPublished":true`) {
		t.Fatalf("second publish = %s", rec.Body)
	}

	// US-R156: a saved change that is not published is "changed"...
	e.save(t, "General", map[string]any{"siteName": otherName}, out.Document.Version)
	if st := e.list(t)[0].Document.Status; st != content.StatusChanged {
		t.Fatalf("lamp after a save = %q, want changed", st)
	}
	// ...and Discard changes takes it back to what is published.
	rec = do(t, e.h, http.MethodPost, "/api/v1/globals/General/discard", tenantA, nil)
	wantStatus(t, rec, http.StatusOK, "discard")
	if d := decodeInto[content.EditorDocument](t, rec); d.Status != content.StatusPublished || !strings.Contains(string(d.Body), siteName) {
		t.Fatalf("after discard = %+v", d)
	}

	// History lists every step; a version can be restored as the draft.
	rec = do(t, e.h, http.MethodGet, "/api/v1/globals/General/versions", tenantA, nil)
	wantStatus(t, rec, http.StatusOK, "history")
	versions := decodeInto[struct{ Versions []content.HistoryEntry }](t, rec).Versions
	if len(versions) < 3 {
		t.Fatalf("history = %+v", versions)
	}
	first := versions[len(versions)-1].Version
	rec = do(t, e.h, http.MethodPost, "/api/v1/globals/General/versions/"+strconv.Itoa(first)+"/restore", tenantA, nil)
	wantStatus(t, rec, http.StatusOK, "restore")
	if d := decodeInto[content.EditorDocument](t, rec); d.Status != content.StatusChanged || strings.Contains(string(d.Body), siteName) {
		t.Fatalf("after restore = %+v", d)
	}
	rec = do(t, e.h, http.MethodPost, "/api/v1/globals/General/versions/x/restore", tenantA, nil)
	wantStatus(t, rec, http.StatusBadRequest, "restore a version that is not a number")
	rec = do(t, e.h, http.MethodGet, "/api/v1/globals/General/versions?limit=x", tenantA, nil)
	wantStatus(t, rec, http.StatusBadRequest, "history with a bad limit")
}

func TestAGlobalNeverSavedHasNoHistoryAndNothingToDiscard(t *testing.T) {
	e := newGlobalsEnv(t)
	rec := do(t, e.h, http.MethodGet, "/api/v1/globals/General/versions", tenantA, nil)
	wantStatus(t, rec, http.StatusOK, "history")
	if strings.TrimSpace(rec.Body.String()) != `{"versions":[]}` {
		t.Fatalf("history = %s", rec.Body)
	}
	wantStatus(t, do(t, e.h, http.MethodPost, "/api/v1/globals/General/discard", tenantA, nil), http.StatusNotFound, "discard")
	wantStatus(t, do(t, e.h, http.MethodPost, "/api/v1/globals/General/versions/1/restore", tenantA, nil), http.StatusNotFound, "restore")
	wantStatus(t, do(t, e.h, http.MethodGet, "/api/v1/globals/Nowhere", tenantA, nil), http.StatusNotFound, "unknown")
}

func TestAddANavigation(t *testing.T) {
	e := newGlobalsEnv(t)
	rec := do(t, e.h, http.MethodPost, "/api/v1/globals", tenantA, map[string]any{"name": "Header", "kind": "navigation"})
	wantStatus(t, rec, http.StatusCreated, "add navigation")
	g := decodeInto[Global](t, rec)
	if !g.Navigation || g.Component.Kind != schema.KindGlobal || g.Component.Fields[0].Type != schema.TypeNavigation {
		t.Fatalf("navigation = %+v", g)
	}
	if got := names(e.list(t)); strings.Join(got, ",") != "General,Header" {
		t.Fatalf("tabs = %v", got)
	}
	// US-R153: a name that is taken (case ignored), empty or not allowed is
	// refused, and nothing is added.
	for _, tc := range []struct {
		body map[string]any
		want int
	}{
		{map[string]any{"name": "header", "kind": "navigation"}, http.StatusConflict},
		{map[string]any{"name": "  ", "kind": "navigation"}, http.StatusUnprocessableEntity},
		{map[string]any{"name": "Side bar", "kind": "navigation"}, http.StatusUnprocessableEntity},
		{map[string]any{"name": "Sidebar", "kind": "global"}, http.StatusUnprocessableEntity},
		{map[string]any{"name": "Sidebar", "kind": "navigation", "extra": 1}, http.StatusBadRequest},
	} {
		wantStatus(t, do(t, e.h, http.MethodPost, "/api/v1/globals", tenantA, tc.body), tc.want, "add "+tc.body["name"].(string))
	}
	if got := names(e.list(t)); len(got) != 2 {
		t.Fatalf("a refused add added something: %v", got)
	}
	if !strings.Contains(e.logs.String(), "global.navigation_created") {
		t.Fatal("no audit line for the new navigation")
	}
}

func TestNavigationItems(t *testing.T) {
	e := newGlobalsEnv(t)
	wantStatus(t, do(t, e.h, http.MethodPost, "/api/v1/globals", tenantA, map[string]any{"name": "Header", "kind": "navigation"}), http.StatusCreated, "add")
	page := e.page(t, pageTitle, "midnat-havn")
	item := func(key, label, kind, target string) map[string]any {
		return map[string]any{"_key": key, "label": label, "link": map[string]any{"kind": kind, "target": target}}
	}

	// US-R152: a page by its id, an address as it is, in the order given.
	d := e.save(t, "Header", map[string]any{"items": []any{
		item("a", menuLabel, "url", siteAddress),
		item("b", pageTitle, "page", page),
	}}, 0)
	if !strings.Contains(string(d.Body), page) {
		t.Fatalf("saved %s", d.Body)
	}
	// A bad address or a new link to a page that does not exist is refused at
	// save, and the answer names the item.
	for what, it := range map[string]map[string]any{
		"bad address":  item("c", menuLabel, "url", "not an address"),
		"missing page": item("c", menuLabel, "page", uuid.NewString()),
		"email link":   item("c", menuLabel, "email", "x@y.z"),
	} {
		rec := do(t, e.h, http.MethodPut, "/api/v1/globals/Header/draft", tenantA, map[string]any{"body": map[string]any{"items": []any{it}}, "baseVersion": d.Version})
		wantStatus(t, rec, http.StatusUnprocessableEntity, what)
		if !strings.Contains(rec.Body.String(), `"problems"`) || !strings.Contains(rec.Body.String(), "Item 1 ("+menuLabel+")") {
			t.Fatalf("%s: %s", what, rec.Body)
		}
	}
	// A wrong shape is refused before anything else.
	rec := do(t, e.h, http.MethodPut, "/api/v1/globals/Header/draft", tenantA, map[string]any{"body": map[string]any{"items": []any{map[string]any{"label": "x"}}}})
	wantStatus(t, rec, http.StatusUnprocessableEntity, "item without _key")
	// An empty label saves, and blocks publishing.
	d = e.save(t, "Header", map[string]any{"items": []any{item("a", "", "url", siteAddress)}}, d.Version)
	rec = do(t, e.h, http.MethodPost, "/api/v1/globals/Header/publish", tenantA, nil)
	wantStatus(t, rec, http.StatusUnprocessableEntity, "publish with an empty label")
	// An empty navigation is fine.
	e.save(t, "Header", map[string]any{"items": []any{}}, d.Version)
	wantStatus(t, do(t, e.h, http.MethodPost, "/api/v1/globals/Header/publish", tenantA, nil), http.StatusOK, "publish empty")
}

// US-R152 (C40): an item whose page went to the bin stays where it is. It stops
// neither Save nor Publish, but no other item may be given that page.
func TestAnItemWhosePageIsInTheBin(t *testing.T) {
	e := newGlobalsEnv(t)
	wantStatus(t, do(t, e.h, http.MethodPost, "/api/v1/globals", tenantA, map[string]any{"name": "Header", "kind": "navigation"}), http.StatusCreated, "add")
	page := e.page(t, pageTitle, "midnat-havn")
	item := func(key, label string) map[string]any {
		return map[string]any{"_key": key, "label": label, "link": map[string]any{"kind": "page", "target": page, "newTab": true}}
	}
	d := e.save(t, "Header", map[string]any{"items": []any{item("a", menuLabel)}}, 0)
	if _, err := e.docs.SoftDelete(context.Background(), e.tid, uuid.MustParse(page)); err != nil {
		t.Fatal(err)
	}
	d = e.save(t, "Header", map[string]any{"items": []any{item("a", pageTitle)}}, d.Version)
	wantStatus(t, do(t, e.h, http.MethodPost, "/api/v1/globals/Header/publish", tenantA, nil), http.StatusOK, "publish")
	if !strings.Contains(string(d.Body), page) {
		t.Fatalf("the item lost its page: %s", d.Body)
	}
	rec := do(t, e.h, http.MethodPut, "/api/v1/globals/Header/draft", tenantA, map[string]any{"body": map[string]any{"items": []any{item("a", pageTitle), item("b", menuLabel)}}})
	wantStatus(t, rec, http.StatusUnprocessableEntity, "a new item with the page")
	if !strings.Contains(rec.Body.String(), "Item 2 ("+menuLabel+") links to a page that no longer exists") {
		t.Fatalf("the answer does not name the item: %s", rec.Body)
	}
}

// US-R153: a navigation is removed for good with its document, draft and
// history, and its name is free. The site is told once.
func TestRemoveANavigation(t *testing.T) {
	e := newGlobalsEnv(t)
	var told []string
	e.docs.SetOutbox(func(_ context.Context, ev content.Event) { told = append(told, ev.Type+" "+ev.DocType) })
	nav := func(name string) content.EditorDocument {
		t.Helper()
		wantStatus(t, do(t, e.h, http.MethodPost, "/api/v1/globals", tenantA, map[string]any{"name": name, "kind": "navigation"}), http.StatusCreated, "add "+name)
		return e.save(t, name, map[string]any{"items": []any{map[string]any{"_key": "a", "label": menuLabel, "link": map[string]any{"kind": "url", "target": siteAddress}}}}, 0)
	}
	remove := func(name string, want int) string {
		t.Helper()
		rec := do(t, e.h, http.MethodDelete, "/api/v1/globals/"+name, tenantA, nil)
		wantStatus(t, rec, want, "remove "+name)
		return rec.Body.String()
	}
	publish := func(name string) {
		t.Helper()
		wantStatus(t, do(t, e.h, http.MethodPost, "/api/v1/globals/"+name+"/publish", tenantA, nil), http.StatusOK, "publish "+name)
	}

	live := nav("Header")
	publish("Header")
	e.save(t, "Header", map[string]any{"items": []any{}}, live.Version+1)
	told = nil
	remove("Header", http.StatusNoContent)
	if strings.Join(told, ",") != "deleted Header" {
		t.Errorf("the site was told %v, want one deleted", told)
	}
	if _, err := e.docs.Get(context.Background(), e.tid, live.ID); !errors.Is(err, content.ErrNotFound) {
		t.Errorf("its document is still there: %v", err)
	}
	if got := names(e.list(t)); strings.Join(got, ",") != "General" {
		t.Errorf("tabs = %v", got)
	}
	remove("Header", http.StatusNotFound)

	// The name is free, and the new menu has nothing of the old one.
	wantStatus(t, do(t, e.h, http.MethodPost, "/api/v1/globals", tenantA, map[string]any{"name": "header", "kind": "navigation"}), http.StatusCreated, "add again")
	if d := e.list(t)[1].Document; d.Version != 0 || string(d.Body) != "{}" {
		t.Errorf("the new menu starts with %+v", d)
	}
	told = nil
	remove("header", http.StatusNoContent) // never saved

	// One that lies in the bin goes too, and the site was told already.
	binned := nav("Footer")
	publish("Footer")
	if _, err := e.docs.SoftDelete(context.Background(), e.tid, binned.ID); err != nil {
		t.Fatal(err)
	}
	told = nil
	remove("Footer", http.StatusNoContent)
	if len(told) != 0 {
		t.Errorf("a menu nobody saw was reported: %v", told)
	}
	if _, err := e.docs.Get(context.Background(), e.tid, binned.ID); !errors.Is(err, content.ErrNotFound) {
		t.Errorf("the binned document is still there: %v", err)
	}

	// Anything else is deleted in Components.
	if body := remove("General", http.StatusUnprocessableEntity); !strings.Contains(body, `"not_a_navigation"`) {
		t.Errorf("remove General = %s", body)
	}
	// While a field names it, it stays (US-R204).
	nav("Sidebar")
	e.component(t, "teaser", schema.KindNestable, schema.Field{Name: "menu", Type: schema.TypeReference, Refs: []string{"Sidebar"}})
	if body := remove("Sidebar", http.StatusConflict); !strings.Contains(body, `"teaser.menu"`) {
		t.Errorf("remove Sidebar = %s", body)
	}
	if n := strings.Count(e.logs.String(), "global.navigation_removed"); n != 3 {
		t.Errorf("%d audit lines for three removed menus", n)
	}
}

// US-R155: the first save of a global is a saved draft; a new page is not.
func TestTheFirstSaveOfAGlobalIsReported(t *testing.T) {
	e := newGlobalsEnv(t)
	var told []string
	e.docs.SetOutbox(func(_ context.Context, ev content.Event) { told = append(told, ev.Type) })
	d := e.save(t, "General", map[string]any{"siteName": siteName}, 0)
	if strings.Join(told, ",") != content.EventDraftSaved {
		t.Errorf("the first save reported %v", told)
	}
	e.save(t, "General", map[string]any{"siteName": otherName}, d.Version)
	if len(told) != 2 {
		t.Errorf("the second save reported %v", told[1:])
	}
	told = nil
	wantStatus(t, do(t, e.h, http.MethodPost, "/api/v1/documents", tenantA, map[string]any{"type": "page", "slug": "new", "title": pageTitle, "body": map[string]any{}}), http.StatusCreated, "new page")
	if len(told) != 0 {
		t.Errorf("a new page reported %v", told)
	}
}

func TestRenameANavigation(t *testing.T) {
	e := newGlobalsEnv(t)
	wantStatus(t, do(t, e.h, http.MethodPost, "/api/v1/globals", tenantA, map[string]any{"name": "Header", "kind": "navigation"}), http.StatusCreated, "add")
	wantStatus(t, do(t, e.h, http.MethodPost, "/api/v1/globals", tenantA, map[string]any{"name": "Footer", "kind": "navigation"}), http.StatusCreated, "add")
	saved := e.save(t, "Header", map[string]any{"items": []any{map[string]any{"_key": "a", "label": menuLabel, "link": map[string]any{"kind": "url", "target": siteAddress}}}}, 0)

	// US-R154: the tab takes the new name, and its document comes along.
	rec := do(t, e.h, http.MethodPatch, "/api/v1/globals/Header", tenantA, map[string]any{"name": "Top"})
	wantStatus(t, rec, http.StatusOK, "rename")
	g := decodeInto[Global](t, rec)
	if g.Component.Name != "Top" || g.Document.ID != saved.ID || g.Document.Slug != "top" || !strings.Contains(string(g.Document.Body), menuLabel) {
		t.Fatalf("renamed = %+v", g)
	}
	if got := names(e.list(t)); strings.Join(got, ",") != "General,Top,Footer" {
		t.Fatalf("tabs = %v", got)
	}
	wantStatus(t, do(t, e.h, http.MethodGet, "/api/v1/globals/Header", tenantA, nil), http.StatusNotFound, "old name")
	// A name taken, empty or not allowed is refused.
	wantStatus(t, do(t, e.h, http.MethodPatch, "/api/v1/globals/Top", tenantA, map[string]any{"name": "footer"}), http.StatusConflict, "taken")
	wantStatus(t, do(t, e.h, http.MethodPatch, "/api/v1/globals/Top", tenantA, map[string]any{"name": ""}), http.StatusUnprocessableEntity, "empty")
	wantStatus(t, do(t, e.h, http.MethodPatch, "/api/v1/globals/Top", tenantA, map[string]any{"name": "1st"}), http.StatusUnprocessableEntity, "not allowed")
	wantStatus(t, do(t, e.h, http.MethodPatch, "/api/v1/globals/Nowhere", tenantA, map[string]any{"name": "Elsewhere"}), http.StatusNotFound, "unknown")
	if !strings.Contains(e.logs.String(), "global.navigation_renamed") {
		t.Fatal("no audit line for the rename")
	}
	// Another global has its own line in the log.
	wantStatus(t, do(t, e.h, http.MethodPatch, "/api/v1/globals/General", tenantA, map[string]any{"name": "Site"}), http.StatusOK, "rename General")
	if log := e.logs.String(); strings.Count(log, "global.navigation_renamed") != 1 || strings.Count(log, "global.renamed") != 1 {
		t.Errorf("audit lines: %s", log)
	}
}

// US-R154: the site asks for a published navigation by its old name until the
// next publish. Until then the answer says so, and Publish has something to do
// also when nothing else changed.
func TestARenamedNavigationIsPublishedAgain(t *testing.T) {
	e := newGlobalsEnv(t)
	wantStatus(t, do(t, e.h, http.MethodPost, "/api/v1/globals", tenantA, map[string]any{"name": "Header", "kind": "navigation"}), http.StatusCreated, "add")
	e.save(t, "Header", map[string]any{"items": []any{}}, 0)
	wantStatus(t, do(t, e.h, http.MethodPost, "/api/v1/globals/Header/publish", tenantA, nil), http.StatusOK, "publish")
	liveName := func(when, want string) {
		t.Helper()
		for _, g := range e.list(t) {
			if g.Navigation && g.Component.LiveName != want {
				t.Errorf("%s: liveName of %s = %q, want %q", when, g.Component.Name, g.Component.LiveName, want)
			}
		}
	}
	liveName("published", "")

	rename := func(from, to string) {
		t.Helper()
		wantStatus(t, do(t, e.h, http.MethodPatch, "/api/v1/globals/"+from, tenantA, map[string]any{"name": to}), http.StatusOK, "rename to "+to)
	}
	rename("Header", "Main-menu") // dashes are allowed (US-R153)
	liveName("renamed", "Header")
	rename("Main-menu", "Top")
	liveName("renamed twice", "Header")
	// The site still uses the old name, so no other navigation can have it.
	wantStatus(t, do(t, e.h, http.MethodPost, "/api/v1/globals", tenantA, map[string]any{"name": "header", "kind": "navigation"}), http.StatusConflict, "the name in use")
	rename("Top", "Header")
	liveName("renamed back", "")
	rename("Header", "Top")

	rec := do(t, e.h, http.MethodPost, "/api/v1/globals/Top/publish", tenantA, nil)
	wantStatus(t, rec, http.StatusOK, "publish the name")
	if !strings.Contains(rec.Body.String(), `"alreadyPublished":false`) {
		t.Errorf("publish of a new name alone = %s", rec.Body)
	}
	liveName("published again", "")
	wantStatus(t, do(t, e.h, http.MethodPost, "/api/v1/globals", tenantA, map[string]any{"name": "Header", "kind": "navigation"}), http.StatusCreated, "the name is free")
}

// The answers a global gives to a call that cannot go through: a version it
// did not see, a body of the wrong shape, a version that does not exist.
func TestGlobalCallsThatCannotGoThrough(t *testing.T) {
	e := newGlobalsEnv(t)
	// A save naming a version of a document that was never made is a
	// conflict: whatever it saw is gone.
	rec := do(t, e.h, http.MethodPut, "/api/v1/globals/General/draft", tenantA, map[string]any{"body": map[string]any{"siteName": siteName}, "baseVersion": 3})
	wantStatus(t, rec, http.StatusConflict, "save over a version never made")

	d := e.save(t, "General", map[string]any{"siteName": siteName}, 0)
	stale := map[string]any{"baseVersion": d.Version + 5}
	wantStatus(t, do(t, e.h, http.MethodPost, "/api/v1/globals/General/publish", tenantA, stale), http.StatusConflict, "publish over a newer version")
	wantStatus(t, do(t, e.h, http.MethodPost, "/api/v1/globals/General/publish", tenantA, map[string]any{"baseVersion": "x"}), http.StatusBadRequest, "publish with a bad body")
	wantStatus(t, do(t, e.h, http.MethodPost, "/api/v1/globals/General/discard", tenantA, map[string]any{"baseVersion": "x"}), http.StatusBadRequest, "discard with a bad body")
	wantStatus(t, do(t, e.h, http.MethodPost, "/api/v1/globals/General/discard", tenantA, stale), http.StatusConflict, "discard over a newer version")
	wantStatus(t, do(t, e.h, http.MethodPost, "/api/v1/globals/General/versions/1/restore", tenantA, map[string]any{"baseVersion": "x"}), http.StatusBadRequest, "restore with a bad body")
	wantStatus(t, do(t, e.h, http.MethodPost, "/api/v1/globals/General/versions/99/restore", tenantA, nil), http.StatusNotFound, "restore a version that does not exist")
	wantStatus(t, do(t, e.h, http.MethodPatch, "/api/v1/globals/General", tenantA, map[string]any{"name": 1}), http.StatusBadRequest, "rename with a bad body")
	wantStatus(t, do(t, e.h, http.MethodPost, "/api/v1/globals", tenantA, map[string]any{"name": 1}), http.StatusBadRequest, "add with a bad body")

	// The history of a saved global pages like a document's.
	rec = do(t, e.h, http.MethodGet, "/api/v1/globals/General/versions?limit=1", tenantA, nil)
	wantStatus(t, rec, http.StatusOK, "history")
	if v := decodeInto[struct{ Versions []content.HistoryEntry }](t, rec).Versions; len(v) != 1 {
		t.Fatalf("history with limit 1 = %+v", v)
	}
}

// flakyDocs is the memory store with a switch that makes reading a document
// by its slug fail, the way a database that went away does.
type flakyDocs struct {
	*content.MemoryStore
	down bool
}

func (f *flakyDocs) GetBySlug(ctx context.Context, tid uuid.UUID, typ, slug string) (content.Document, error) {
	if f.down {
		return content.Document{}, errStoreDown
	}
	return f.MemoryStore.GetBySlug(ctx, tid, typ, slug)
}

// When the documents cannot be read, every global call is a 500 that names
// nothing of the failure, also after the component itself was found.
func TestGlobalsWhenTheDocumentsCannotBeRead(t *testing.T) {
	docs := &flakyDocs{MemoryStore: content.NewMemoryStore()}
	store := components.NewMemoryStore(docs.MemoryStore)
	regs := &components.Registries{Store: store}
	svc := &components.Service{Store: store, Changed: regs.Invalidate}
	h := NewRouter(Deps{Store: docs, Schemas: regs, Components: svc, Settings: settings.NewMemoryStore(), Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	tid := uuid.MustParse(tenantA)
	if _, err := svc.Create(context.Background(), tid, "General", schema.KindGlobal, schema.Field{Name: "siteName", Type: schema.TypeString}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(context.Background(), tid, "Header", schema.KindGlobal, schema.NewNavigation("Header").Fields...); err != nil {
		t.Fatal(err)
	}
	docs.down = true
	for _, c := range []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, "/api/v1/globals", nil},
		{http.MethodGet, "/api/v1/globals/General", nil},
		{http.MethodPost, "/api/v1/globals", map[string]any{"name": "Footer", "kind": "navigation"}},
		{http.MethodPatch, "/api/v1/globals/Header", map[string]any{"name": "Top"}},
		{http.MethodPut, "/api/v1/globals/General/draft", map[string]any{"body": map[string]any{"siteName": siteName}}},
		{http.MethodPut, "/api/v1/globals/Top/draft", map[string]any{"body": map[string]any{"items": []any{}}}},
		{http.MethodPost, "/api/v1/globals/General/publish", nil},
		{http.MethodPost, "/api/v1/globals/General/discard", nil},
		{http.MethodGet, "/api/v1/globals/General/versions", nil},
	} {
		rec := do(t, h, c.method, c.path, tenantA, c.body)
		if rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "10.0.0.7") {
			t.Errorf("%s %s = %d %s, want 500 without the cause", c.method, c.path, rec.Code, rec.Body)
		}
	}
	// A body that is not JSON of the right shape is refused before any read.
	docs.down = false
	wantStatus(t, doRaw(t, h, http.MethodPut, "/api/v1/globals/General/draft", tenantA, `{"body":{},"baseVersion":"x"}`), http.StatusBadRequest, "bad base version")
}
