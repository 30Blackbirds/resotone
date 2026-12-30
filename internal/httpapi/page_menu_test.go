package httpapi

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/settings"
	"github.com/30blackbirds/resotone/internal/tags"
	"github.com/30blackbirds/resotone/internal/testfake"
)

// What the menu of a page does (US-R125, US-R126) and its tags (US-R127).

// menuEnv is a project with tags, reached as any role.
type menuEnv struct {
	compEnv
	tags *tags.MemoryStore
}

func newMenuEnv(t *testing.T) menuEnv {
	t.Helper()
	e := menuEnv{compEnv: newCompEnv(t)}
	e.tags = tags.NewMemoryStore(e.docs)
	e.docs.SetTagCheck(e.tags.Has)
	for _, name := range []string{pressTag, liveTag} {
		if _, err := e.tags.Create(context.Background(), uuid.MustParse(tenantA), tags.NewTag{Name: name}); err != nil {
			t.Fatal(err)
		}
	}
	return e
}

// as sends a request as a role in a project.
func (e menuEnv) as(role auth.Role, tenant, method, url, body string) *httptest.ResponseRecorder {
	h := NewRouter(Deps{
		Store: e.docs, Schemas: e.regs, Components: e.svc, Media: e.media, Settings: e.conf, Tags: &tags.Service{Store: e.tags},
		Logger: slog.New(slog.NewTextHandler(e.logs, nil)), Verifier: fixedVerifier{auth.Actor{Sub: "u", Tenant: tenant, Role: role}},
	})
	r := httptest.NewRequest(method, url, strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer x")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func (e menuEnv) page(t *testing.T, title string, publish bool) content.Document {
	t.Helper()
	d := decodeAs[content.Document](t, e.as(auth.RoleEditor, tenantA, http.MethodPost, "/api/v1/documents", `{"type":"page","title":`+quoted(title)+`}`))
	if publish {
		wantStatus(t, e.as(auth.RolePublisher, tenantA, http.MethodPost, path(d.ID, "/publish"), ""), http.StatusOK, "publish")
	}
	return d
}

func (e menuEnv) stored(t *testing.T, id uuid.UUID) content.Document {
	t.Helper()
	d, err := e.docs.Get(context.Background(), uuid.MustParse(tenantA), id)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// textField is a string field with more settings.
func textField(name string, more ...any) map[string]any {
	f := map[string]any{"name": name, "type": "string"}
	for i := 0; i < len(more); i += 2 {
		f[more[i].(string)] = more[i+1]
	}
	return f
}

// titled is an environment whose page type is named by a field.
func titled(t *testing.T, field map[string]any) menuEnv {
	t.Helper()
	e := newMenuEnv(t)
	c := e.createComp(t, "page", schema.KindContentType)
	field["useAsTitle"] = true
	e.saveComp(t, c, field, textField("intro"))
	return e
}

func TestAnEditorRestoresAPublishedPageAsADraft(t *testing.T) {
	e := newMenuEnv(t)
	e.createComp(t, "page", schema.KindContentType)
	d := e.page(t, testfake.Band(0).Name, true)
	wantStatus(t, e.as(auth.RolePublisher, tenantA, http.MethodDelete, path(d.ID, ""), ""), http.StatusOK, "delete")

	wantStatus(t, e.as(auth.RoleEditor, tenantB, http.MethodPost, path(d.ID, "/restore"), ""), http.StatusNotFound, "restore from another project")
	rec := e.as(auth.RoleEditor, tenantA, http.MethodPost, path(d.ID, "/restore"), "")
	wantStatus(t, rec, http.StatusOK, "restore")
	if got := decodeAs[content.Document](t, rec); got.Status != content.StatusDraft {
		t.Errorf("restored as %s", got.Status)
	}
	wantStatus(t, e.site(t, tenantA, "/page/"+d.Slug), http.StatusNotFound, "the page on the site")
}

func TestRestoreOntoATakenSlug(t *testing.T) {
	e := newMenuEnv(t)
	e.createComp(t, "page", schema.KindContentType)
	title := testfake.Band(0).Name
	old := e.page(t, title, false)
	wantStatus(t, e.as(auth.RoleEditor, tenantA, http.MethodDelete, path(old.ID, ""), ""), http.StatusOK, "delete")
	fresh := e.page(t, title, false)

	rec := e.as(auth.RoleEditor, tenantA, http.MethodPost, path(old.ID, "/restore"), "")
	wantStatus(t, rec, http.StatusConflict, "restore")
	said := decodeAs[map[string]string](t, rec)
	if said["code"] != "slug_taken" || said["title"] != title || said["free"] != old.Slug+"-2" {
		t.Fatalf("answer = %v", said)
	}
	wantStatus(t, e.as(auth.RoleEditor, tenantA, http.MethodPost, path(old.ID, "/restore"), `{"slug":"Not ok"}`), http.StatusBadRequest, "a bad slug")
	wantStatus(t, e.as(auth.RoleEditor, tenantA, http.MethodPost, path(old.ID, "/restore"), `{"slug":`+quoted(said["free"])+`}`), http.StatusOK, "restore with the free slug")
	if a, b := e.stored(t, old.ID), e.stored(t, fresh.ID); a.Slug != said["free"] || a.IsDeleted() || b.Slug != old.Slug {
		t.Errorf("slugs = %q and %q", a.Slug, b.Slug)
	}
}

func TestASingletonComesBackAtItsOwnSlug(t *testing.T) {
	e := newMenuEnv(t)
	e.createComp(t, "banner", schema.KindGlobal)
	slug := schema.SingletonSlug("banner")
	d, err := e.docs.Create(context.Background(), uuid.MustParse(tenantA), content.CreateInput{Type: "banner", Slug: slug, Title: "banner"})
	if err != nil {
		t.Fatal(err)
	}
	wantStatus(t, e.as(auth.RoleEditor, tenantA, http.MethodDelete, path(d.ID, ""), ""), http.StatusOK, "delete")
	wantStatus(t, e.as(auth.RoleEditor, tenantA, http.MethodPost, path(d.ID, "/restore"), `{"slug":"another"}`), http.StatusBadRequest, "restore at another slug")
	wantStatus(t, e.as(auth.RoleEditor, tenantA, http.MethodPost, path(d.ID, "/restore"), `{"slug":`+quoted(slug)+`}`), http.StatusOK, "restore")
}

// Deleting for good takes a Publisher and a page in the bin, tells no webhook,
// and is logged by id, never by title.
func TestDeleteForGood(t *testing.T) {
	e := newMenuEnv(t)
	e.createComp(t, "page", schema.KindContentType)
	title := testfake.Band(1).Name
	d := e.page(t, title, true)
	var events []string
	e.docs.SetOutbox(func(_ context.Context, ev content.Event) { events = append(events, ev.Type) })
	gone := path(d.ID, "/permanent")

	wantStatus(t, e.as(auth.RolePublisher, tenantA, http.MethodDelete, gone, ""), http.StatusConflict, "a page that is not in the bin")
	wantStatus(t, e.site(t, tenantA, "/page/"+d.Slug), http.StatusOK, "the page after the refusal")
	wantStatus(t, e.as(auth.RolePublisher, tenantA, http.MethodDelete, path(d.ID, ""), ""), http.StatusOK, "move to the bin")
	wantStatus(t, e.as(auth.RoleEditor, tenantA, http.MethodDelete, gone, ""), http.StatusForbidden, "an editor")
	other := e.as(auth.RoleAdmin, tenantB, http.MethodDelete, gone, "")
	unknown := e.as(auth.RoleAdmin, tenantB, http.MethodDelete, path(uuid.New(), "/permanent"), "")
	if other.Code != http.StatusNotFound || other.Body.String() != unknown.Body.String() {
		t.Errorf("another project's page = %d %s, one that never was = %s", other.Code, other.Body, unknown.Body)
	}
	if !e.stored(t, d.ID).IsDeleted() {
		t.Fatal("a refusal changed the page")
	}
	wantStatus(t, e.as(auth.RolePublisher, tenantA, http.MethodDelete, "/api/v1/documents/x/permanent", ""), http.StatusBadRequest, "a bad id")

	wantStatus(t, e.as(auth.RolePublisher, tenantA, http.MethodDelete, gone, ""), http.StatusNoContent, "delete for good")
	for _, url := range []string{"", "/draft", "/versions", "/json"} {
		wantStatus(t, e.as(auth.RoleAdmin, tenantA, http.MethodGet, path(d.ID, url), ""), http.StatusNotFound, "GET "+url)
	}
	for _, url := range []string{"/api/v1/documents?deleted=only", "/api/v1/documents/tree?q=" + d.Slug} {
		if rec := e.as(auth.RoleAdmin, tenantA, http.MethodGet, url, ""); strings.Contains(rec.Body.String(), d.ID.String()) {
			t.Errorf("%s still has it: %s", url, rec.Body)
		}
	}
	if !slices.Equal(events, []string{content.EventDeleted}) {
		t.Errorf("webhook events = %v, want one deleted, from the move to the bin", events)
	}
	logged := e.logs.String()
	for _, event := range []string{"document.deleted", "document.purged"} {
		if !strings.Contains(logged, "msg="+event+" tenant="+tenantA) || !strings.Contains(logged, "target="+d.ID.String()) {
			t.Errorf("the log has no %s: %s", event, logged)
		}
	}
	if strings.Contains(logged, title) {
		t.Errorf("the log names the page: %s", logged)
	}
}

func TestRenameChangesTheTitleAndNotTheAddress(t *testing.T) {
	e := newMenuEnv(t)
	e.createComp(t, "page", schema.KindContentType)
	before, after := testfake.Band(0).Name, testfake.Band(1).Name
	d := e.page(t, before, true)
	rename := func(role auth.Role, tenant, body string) *httptest.ResponseRecorder {
		return e.as(role, tenant, http.MethodPost, path(d.ID, "/rename"), body)
	}
	wantStatus(t, rename(auth.RoleEditor, tenantB, `{"title":"x"}`), http.StatusNotFound, "another project")
	wantStatus(t, rename(auth.RoleEditor, tenantA, `{"title":"  "}`), http.StatusBadRequest, "no title")
	wantStatus(t, rename(auth.RoleEditor, tenantA, `{`), http.StatusBadRequest, "no JSON")

	rec := rename(auth.RoleEditor, tenantA, `{"title":`+quoted("  "+after+"\n")+`}`)
	wantStatus(t, rec, http.StatusOK, "rename")
	got := decodeAs[content.EditorDocument](t, rec)
	if got.Title != after || got.Slug != d.Slug || got.Status != content.StatusChanged {
		t.Errorf("renamed = %q at %q, %s", got.Title, got.Slug, got.Status)
	}
	if site := e.site(t, tenantA, "/page/"+d.Slug).Body.String(); !strings.Contains(site, before) || strings.Contains(site, after) {
		t.Errorf("the site says %s", site)
	}

	// The open page says which version it has, so an older one is refused.
	stale := rename(auth.RoleEditor, tenantA, `{"title":"x","baseVersion":1}`)
	wantStatus(t, stale, http.StatusConflict, "an older version")
	if decodeAs[map[string]any](t, stale)["code"] != "version_conflict" {
		t.Errorf("answer = %s", stale.Body)
	}
}

func TestRenameWritesTheTitleField(t *testing.T) {
	first, second := testfake.Album(0).Title, testfake.Album(1).Title
	t.Run("plain", func(t *testing.T) {
		e := titled(t, textField("heading"))
		d := e.createDoc(t, "page", "home", map[string]any{"heading": first, "intro": testfake.Text(0)})
		wantStatus(t, e.as(auth.RoleEditor, tenantA, http.MethodPost, path(d.ID, "/rename"), `{"title":`+quoted(second)+`}`), http.StatusOK, "rename")
		var body map[string]string
		_ = json.Unmarshal(e.stored(t, d.ID).Body, &body)
		if body["heading"] != second || body["intro"] != testfake.Text(0) || e.stored(t, d.ID).Title != "home" {
			t.Errorf("stored = %v", body)
		}
	})
	t.Run("translated", func(t *testing.T) {
		e := titled(t, textField("heading", "i18n", true))
		// A project without the installation's default language names its
		// pages in its own first one.
		if err := e.conf.SetLanguageChoice(context.Background(), uuid.MustParse(tenantA), settings.LanguageChoice{Locales: []string{"de", "sv"}, Fallback: true}); err != nil {
			t.Fatal(err)
		}
		d := e.createDoc(t, "page", "home", map[string]any{"heading": map[string]any{"sv": first}})
		wantStatus(t, e.as(auth.RoleEditor, tenantA, http.MethodPost, path(d.ID, "/rename"), `{"title":`+quoted(second)+`}`), http.StatusOK, "rename")
		var body struct{ Heading map[string]string }
		_ = json.Unmarshal(e.stored(t, d.ID).Body, &body)
		if body.Heading["sv"] != first || body.Heading["de"] != second {
			t.Errorf("stored = %v", body.Heading)
		}
		if tree := e.as(auth.RoleViewer, tenantA, http.MethodGet, "/api/v1/documents/tree", ""); !strings.Contains(tree.Body.String(), quoted(second)) {
			t.Errorf("the tree does not show it: %s", tree.Body)
		}
	})
	t.Run("a number", func(t *testing.T) {
		e := titled(t, map[string]any{"name": "year", "type": "number"})
		d := e.createDoc(t, "page", "home", map[string]any{"year": 2027})
		rec := e.as(auth.RoleEditor, tenantA, http.MethodPost, path(d.ID, "/rename"), `{"title":`+quoted(second)+`}`)
		wantStatus(t, rec, http.StatusUnprocessableEntity, "rename")
		if said := decodeAs[map[string]any](t, rec); said["code"] != "title_field" || said["field"] != "year" {
			t.Errorf("answer = %v", said)
		}
	})
}

func TestDuplicateIsADraftWithTheTags(t *testing.T) {
	e := titled(t, textField("heading"))
	title := testfake.Album(2).Title
	d := e.createDoc(t, "page", "home", map[string]any{"heading": title})
	wantStatus(t, e.as(auth.RoleEditor, tenantA, http.MethodPatch, path(d.ID, ""), `{"tags":["`+pressTag+`"]}`), http.StatusOK, "tag")
	wantStatus(t, e.as(auth.RolePublisher, tenantA, http.MethodPost, path(d.ID, "/publish"), ""), http.StatusOK, "publish")

	wantStatus(t, e.as(auth.RoleEditor, tenantB, http.MethodPost, path(d.ID, "/duplicate"), ""), http.StatusNotFound, "another project")
	for asked, want := range map[string]string{"": title + " copy", `{"title":` + quoted(title+" kopi") + `}`: title + " kopi"} {
		rec := e.as(auth.RoleEditor, tenantA, http.MethodPost, path(d.ID, "/duplicate"), asked)
		wantStatus(t, rec, http.StatusCreated, "duplicate")
		cp := decodeAs[content.Document](t, rec)
		var body map[string]string
		_ = json.Unmarshal(cp.Body, &body)
		if cp.Status != content.StatusDraft || cp.Title != want || body["heading"] != want || !slices.Equal(cp.Tags, []string{pressTag}) {
			t.Errorf("copy = %s %q %v %v, want a draft %q", cp.Status, cp.Title, body, cp.Tags, want)
		}
		wantStatus(t, e.site(t, tenantA, "/page/"+cp.Slug), http.StatusNotFound, "the copy on the site")
	}
	wantStatus(t, e.as(auth.RoleEditor, tenantA, http.MethodPost, path(d.ID, "/duplicate"), `[`), http.StatusBadRequest, "no JSON")
}

func TestTreeFiltersByTag(t *testing.T) {
	e := newMenuEnv(t)
	e.createComp(t, "page", schema.KindContentType)
	a, b := e.page(t, testfake.Band(0).Name, false), e.page(t, testfake.Band(1).Name, false)
	wantStatus(t, e.as(auth.RoleEditor, tenantA, http.MethodPatch, path(a.ID, ""), `{"tags":["`+pressTag+`"]}`), http.StatusOK, "tag")
	tree := func(tenant, tag string) string {
		return e.as(auth.RoleViewer, tenant, http.MethodGet, "/api/v1/documents/tree?tag="+tag, "").Body.String()
	}
	if got := tree(tenantA, pressTag); !strings.Contains(got, a.ID.String()) || strings.Contains(got, b.ID.String()) {
		t.Errorf("tree = %s", got)
	}
	for _, got := range []string{tree(tenantA, liveTag), tree(tenantB, pressTag)} {
		if !strings.Contains(got, `"documents":[]`) {
			t.Errorf("tree = %s, want none", got)
		}
	}
}

// Tags are live at once: on a published page they take a Publisher, and a rule
// that was tightened since does not stand in the way (US-R127).
func TestTagsOnAPublishedPage(t *testing.T) {
	e := newMenuEnv(t)
	c := e.createComp(t, "page", schema.KindContentType)
	d := e.page(t, testfake.Band(0).Name, true)
	e.saveComp(t, c, textField("heading", "required", true))
	tag := `{"tags":["` + pressTag + `"]}`
	wantStatus(t, e.as(auth.RoleEditor, tenantA, http.MethodPatch, path(d.ID, ""), tag), http.StatusForbidden, "an editor")
	wantStatus(t, e.as(auth.RolePublisher, tenantA, http.MethodPatch, path(d.ID, ""), tag), http.StatusOK, "a publisher")
	ed := decodeAs[content.EditorDocument](t, e.as(auth.RoleViewer, tenantA, http.MethodGet, path(d.ID, "/draft"), ""))
	if !slices.Equal(ed.Tags, []string{pressTag}) || ed.Status != content.StatusPublished {
		t.Errorf("the editor has %v, %s", ed.Tags, ed.Status)
	}
	rec := e.as(auth.RolePublisher, tenantA, http.MethodPatch, path(d.ID, ""), `{"ops":[{"op":"set","path":"heading","value":""}]}`)
	wantStatus(t, rec, http.StatusUnprocessableEntity, "control: a body that breaks the rule")
}
