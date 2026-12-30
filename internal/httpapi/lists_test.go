package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/components"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/lists"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/settings"
	"github.com/30blackbirds/resotone/internal/tags"
)

// taxonomyRouter is a router with lists and tags in memory, documents kept in
// step with tags, and the caller's role fixed.
func taxonomyRouter(t *testing.T, role auth.Role) http.Handler {
	t.Helper()
	h, _ := taxonomyDeps(t, role)
	return h
}

// taxonomyDeps is taxonomyRouter with the stores behind it, wired as the app
// does: the lists ask the components what uses them.
func taxonomyDeps(t *testing.T, role auth.Role) (http.Handler, Deps) {
	t.Helper()
	docs := content.NewMemoryStore()
	tagStore := tags.NewMemoryStore(docs)
	docs.SetTagCheck(tagStore.Has)
	listStore := lists.NewMemoryStore()
	comps := components.NewMemoryStore(docs)
	comps.SetLists(listStore)
	svc := &components.Service{Store: comps}
	d := Deps{
		Store:         docs,
		Schemas:       schema.Static{R: mustRegistry(t)},
		Settings:      settings.NewMemoryStore(),
		Lists:         &lists.Service{Store: listStore, Usage: components.ListUsage{Service: svc}},
		Components:    svc,
		Tags:          &tags.Service{Store: tagStore},
		DefaultLocale: "da",
		Verifier:      fixedVerifier{auth.Actor{Sub: "u", Tenant: tenantA, Role: role}},
	}
	return NewRouter(d), d
}

func call(t *testing.T, h http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	r := httptest.NewRequest(method, path, &buf)
	r.Header.Set("Authorization", "Bearer x")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func expect(t *testing.T, w *httptest.ResponseRecorder, status int, contains string) {
	t.Helper()
	if w.Code != status || !strings.Contains(w.Body.String(), contains) {
		t.Fatalf("got %d %s; want %d containing %q", w.Code, strings.TrimSpace(w.Body.String()), status, contains)
	}
}

func TestListsAPI(t *testing.T) {
	h := taxonomyRouter(t, auth.RoleAdmin)
	expect(t, call(t, h, "GET", "/api/v1/lists", nil), 200, `{"lists":[]}`)
	expect(t, call(t, h, "POST", "/api/v1/lists", map[string]string{"name": "venues", "label": "Venues"}), 201, `"entries":0`)
	expect(t, call(t, h, "POST", "/api/v1/lists", map[string]string{"name": "venues"}), 409, "already taken")
	expect(t, call(t, h, "POST", "/api/v1/lists", map[string]string{"name": "Bad"}), 422, "list name")
	expect(t, call(t, h, "POST", "/api/v1/lists", map[string]any{"nope": 1}), 400, "invalid JSON")

	add := map[string]any{"entries": []map[string]any{
		{"value": vegaValue, "names": map[string]string{"da": vegaName, "en": vegaName}},
		{"value": loppenValue, "names": map[string]string{"da": loppenName}},
	}}
	expect(t, call(t, h, "POST", "/api/v1/lists/venues/entries", add), 201, `"position":1`)
	expect(t, call(t, h, "POST", "/api/v1/lists/venues/entries", add), 409, "already taken")
	expect(t, call(t, h, "GET", "/api/v1/lists/venues", nil), 200, `"languages":["da","en"]`)
	expect(t, call(t, h, "GET", "/api/v1/lists/venues/entries?search="+loppenValue[:3], nil), 200, `"total":1`)
	expect(t, call(t, h, "GET", "/api/v1/lists/venues/entries?limit=x", nil), 400, "whole numbers")
	expect(t, call(t, h, "GET", "/api/v1/lists/nope/entries", nil), 404, "not found")

	expect(t, call(t, h, "PATCH", "/api/v1/lists/venues/entries/"+loppenValue, map[string]any{"names": map[string]string{"en": "The Flea"}}), 200, "The Flea")
	expect(t, call(t, h, "POST", "/api/v1/lists/venues/entries/"+loppenValue+"/move", map[string]int{"position": 0}), 204, "")
	expect(t, call(t, h, "POST", "/api/v1/lists/venues/entries/"+loppenValue+"/move", map[string]any{}), 422, "position is required")
	expect(t, call(t, h, "GET", "/api/v1/lists/venues/entries", nil), 200, `{"entries":[{"value":"`+loppenValue+`"`)

	// A value with a slash travels escaped in the path.
	expect(t, call(t, h, "POST", "/api/v1/lists/venues/entries", map[string]any{"entries": []map[string]string{{"value": "a/b"}}}), 201, "a/b")
	expect(t, call(t, h, "DELETE", "/api/v1/lists/venues/entries/a%2Fb", nil), 204, "")

	expect(t, call(t, h, "GET", "/api/v1/lists/venues/usage", nil), 200, `{"fields":[]}`)
	expect(t, call(t, h, "PATCH", "/api/v1/lists/venues", map[string]string{"label": "Places"}), 200, "Places")
	expect(t, call(t, h, "DELETE", "/api/v1/lists/venues/entries/"+vegaValue, nil), 204, "")
	expect(t, call(t, h, "DELETE", "/api/v1/lists/venues", nil), 204, "")
	expect(t, call(t, h, "GET", "/api/v1/lists/venues", nil), 404, "not found")
}

// A list and a value in use: who uses them is told, a value goes once that is
// confirmed, and the fields follow a new name (US-R252, US-R255, US-R258).
func TestListsInUse(t *testing.T) {
	h, d := taxonomyDeps(t, auth.RoleAdmin)
	project := uuid.MustParse(tenantA)
	release := schema.Component{ID: uuid.New(), Name: "release", Kind: schema.KindContentType, Version: 1, Fields: []schema.Field{
		{Name: "genre", Label: "Genre", Type: schema.TypeEnum, List: "genres", Default: json.RawMessage(`"` + rockValue + `"`)},
	}}
	d.Components.Store.(*components.MemoryStore).Put(project, release)
	expect(t, call(t, h, "POST", "/api/v1/lists", map[string]string{"name": "genres"}), 201, "genres")
	expect(t, call(t, h, "POST", "/api/v1/lists/genres/entries", map[string]any{"entries": []map[string]string{{"value": rockValue}, {"value": popValue}}}), 201, rockValue)
	doc, err := d.Store.Create(context.Background(), project, content.CreateInput{Type: "release", Slug: "a", Title: "a", Body: json.RawMessage(`{"genre":"` + rockValue + `"}`)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Store.Publish(context.Background(), project, doc.ID); err != nil {
		t.Fatal(err)
	}

	field := `{"component":"release","field":"genre","label":"Genre"}`
	expect(t, call(t, h, "GET", "/api/v1/lists/genres/usage", nil), 200, `{"fields":[`+field+`]}`)
	w := call(t, h, "DELETE", "/api/v1/lists/genres", nil)
	expect(t, w, 409, "used by release.genre")
	expect(t, w, 409, `"code":"list_in_use"`)

	entry := "/api/v1/lists/genres/entries/" + rockValue
	use := decodeInto[lists.Use](t, call(t, h, "GET", entry+"/usage", nil))
	if use.Documents != 1 || use.Live != 1 || len(use.Fields) != 1 || len(use.Defaults) != 1 || use.Confirm == "" {
		t.Fatalf("use = %+v", use)
	}
	expect(t, call(t, h, "GET", "/api/v1/lists/genres/entries/"+popValue+"/usage", nil), 200, `{"documents":0,"live":0,"fields":[],"defaults":[],"confirm":"`)
	expect(t, call(t, h, "GET", "/api/v1/lists/genres/entries/nope/usage", nil), 404, "not found")
	expect(t, call(t, h, "PATCH", entry, map[string]string{"value": "other"}), 409, `"code":"value_in_use"`)
	for _, confirm := range []string{"", "?confirm=old"} {
		w = call(t, h, "DELETE", entry+confirm, nil)
		expect(t, w, 409, `"code":"value_in_use"`)
		expect(t, w, 409, `"documents":1,"live":1`)
	}

	expect(t, call(t, h, "PATCH", "/api/v1/lists/genres", map[string]string{"name": "styles"}), 200, `"name":"styles"`)
	expect(t, call(t, h, "GET", "/api/v1/lists/styles/usage", nil), 200, field)
	entry = "/api/v1/lists/styles/entries/" + rockValue
	expect(t, call(t, h, "DELETE", entry+"?confirm="+use.Confirm, nil), 204, "")
	expect(t, call(t, h, "GET", "/api/v1/lists/styles/entries", nil), 200, `"total":1`)
	// US-R255 AC-2: the document keeps the value and stays published.
	now, err := d.Store.Get(context.Background(), project, doc.ID)
	if err != nil || now.Status != content.StatusPublished || !strings.Contains(string(now.Body), rockValue) || now.Version != doc.Version+1 {
		t.Fatalf("the document = %+v, %v", now, err)
	}
}

func importCSV(t *testing.T, h http.Handler, list, csv string, multi bool, query ...string) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	ct := "text/csv"
	if multi {
		mw := multipart.NewWriter(&body)
		fw, _ := mw.CreateFormFile("file", list+".csv")
		_, _ = fw.Write([]byte(csv))
		_ = mw.Close()
		ct = mw.FormDataContentType()
	} else {
		body.WriteString(csv)
	}
	r := httptest.NewRequest("POST", "/api/v1/lists/"+list+"/import"+strings.Join(query, ""), &body)
	r.Header.Set("Authorization", "Bearer x")
	r.Header.Set("Content-Type", ct)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestListImportExport(t *testing.T) {
	h, d := taxonomyDeps(t, auth.RoleAdmin)
	if err := d.Settings.SetLanguageChoice(context.Background(), uuid.MustParse(tenantA), settings.LanguageChoice{Locales: []string{"da", "en", "pt-BR"}, Fallback: true}); err != nil {
		t.Fatal(err)
	}
	expect(t, call(t, h, "POST", "/api/v1/lists", map[string]string{"name": "venues"}), 201, "venues")
	expect(t, importCSV(t, h, "venues", "value;da;en\n"+vegaValue+";"+vegaName+";"+vegaName+"\n=evil;+x;\n", true), 200, `{"added":2,"updated":0,"unchanged":0}`)
	expect(t, importCSV(t, h, "venues", "value,da\n"+vegaValue+","+vegaName+" DK\n"+rustValue+","+rustName+"\n", false), 200, `{"added":1,"updated":1,"unchanged":0}`)
	// US-R256: wrong columns change nothing and say what is wrong.
	expect(t, importCSV(t, h, "venues", "id,title\n1,x\n", false), 422, `the column \"value\" is missing`)
	expect(t, importCSV(t, h, "venues", "value\nx\nx\n", false), 422, `"line":3`)
	expect(t, importCSV(t, h, "venues", "value\n"+strings.Repeat("x", lists.MaxCSVBytes), false), 413, "at most")
	expect(t, importCSV(t, h, "nope", "value\nx\n", false), 404, "not found")
	r := httptest.NewRequest("POST", "/api/v1/lists/venues/import", strings.NewReader("{}"))
	r.Header.Set("Authorization", "Bearer x")
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	expect(t, w, 415, "CSV")
	r = httptest.NewRequest("POST", "/api/v1/lists/venues/import", strings.NewReader("--x--"))
	r.Header.Set("Authorization", "Bearer x")
	r.Header.Set("Content-Type", "multipart/form-data; boundary=x")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	expect(t, w, 400, "multipart field")

	w = call(t, h, "GET", "/api/v1/lists/venues/export?languages=da,sv", nil)
	expect(t, w, 200, "\uFEFFvalue,da,en,pt-BR,sv\n")
	if cd := w.Header().Get("Content-Disposition"); cd != `attachment; filename=venues.csv` {
		t.Errorf("Content-Disposition = %q", cd)
	}
	if !strings.HasPrefix(w.Header().Get("Content-Type"), "text/csv") {
		t.Errorf("Content-Type = %q", w.Header().Get("Content-Type"))
	}
	body := w.Body.String()
	// The second file had no English column: the English name stayed.
	if !strings.Contains(body, vegaValue+","+vegaName+" DK,"+vegaName+",,\n") || !strings.Contains(body, "'=evil,'+x,,,\n") {
		t.Fatalf("export = %q", body)
	}
	// US-R257: export then import gives the same list back.
	expect(t, call(t, h, "POST", "/api/v1/lists", map[string]string{"name": "copy"}), 201, "copy")
	expect(t, importCSV(t, h, "copy", body, false), 200, `{"added":3,"updated":0,"unchanged":0}`)
	again := call(t, h, "GET", "/api/v1/lists/copy/export?languages=sv", nil).Body.String()
	if again != body {
		t.Fatalf("round trip:\n%s\nvs\n%s", again, body)
	}
	expect(t, call(t, h, "GET", "/api/v1/lists/venues/export?languages=Danish", nil), 400, "not a language code")
	expect(t, call(t, h, "GET", "/api/v1/lists/nope/export", nil), 404, "not found")
}

// US-R256: the check stores nothing, names every refused row, and the import
// that names it is refused when the list changed so that it would do another
// thing.
func TestListImportCheck(t *testing.T) {
	h, d := taxonomyDeps(t, auth.RoleAdmin)
	if err := d.Settings.SetLanguageChoice(context.Background(), uuid.MustParse(tenantA), settings.LanguageChoice{Locales: []string{"da", "pt-BR"}, Fallback: true}); err != nil {
		t.Fatal(err)
	}
	expect(t, call(t, h, "POST", "/api/v1/lists", map[string]string{"name": "venues"}), 201, "venues")
	csv := "value,da,PT-br\n" + vegaValue + "," + vegaName + "," + vegaName + "\n"
	w := importCSV(t, h, "venues", csv, true, "?check=1")
	expect(t, w, 200, `"languages":["da","pt-BR"],"rows":[{"line":2,"status":"new","value":"`+vegaValue+`"`)
	check := decodeInto[lists.ImportCheck](t, w)
	expect(t, call(t, h, "GET", "/api/v1/lists/venues/entries", nil), 200, `"total":0`)

	expect(t, call(t, h, "POST", "/api/v1/lists/venues/entries", map[string]any{"entries": []map[string]string{{"value": vegaValue}}}), 201, vegaValue)
	w = importCSV(t, h, "venues", csv, true, "?confirm="+check.Confirm)
	expect(t, w, 409, `"code":"list_changed"`)
	again := decodeInto[struct{ Check lists.ImportCheck }](t, w).Check
	if again.Added != 0 || again.Updated != 1 || again.Confirm == check.Confirm {
		t.Fatalf("the new check = %+v", again)
	}
	expect(t, importCSV(t, h, "venues", csv, false, "?confirm="+again.Confirm), 200, `{"added":0,"updated":1,"unchanged":0}`)
	expect(t, call(t, h, "GET", "/api/v1/lists/venues/entries", nil), 200, `"pt-BR":"`+vegaName+`"`)

	bad := "value\n" + rustValue + "\n.\n\"\"\n" + rustValue + "\n"
	expect(t, importCSV(t, h, "venues", bad, false, "?check=1"), 200, `"refused":3`)
	w = importCSV(t, h, "venues", bad, false)
	expect(t, w, 422, `"line":3`)
	expect(t, w, 422, `{"line":5,"status":"refused","value":"`+rustValue+`","names":{},"problem":{"code":"duplicate","line":2,`)
	expect(t, call(t, h, "GET", "/api/v1/lists/venues/entries", nil), 200, `"total":1`)
	expect(t, importCSV(t, h, "venues", csv, false, "?check=yes"), 400, "check must be 1")
	expect(t, importCSV(t, h, "nope", csv, false, "?check=1"), 404, "not found")

	// Names in a language the project no longer has are kept, and left out of
	// the export.
	if err := d.Settings.SetLanguageChoice(context.Background(), uuid.MustParse(tenantA), settings.LanguageChoice{Locales: []string{"da"}, Fallback: true}); err != nil {
		t.Fatal(err)
	}
	expect(t, call(t, h, "GET", "/api/v1/lists/venues/export", nil), 200, "\uFEFFvalue,da\n"+vegaValue+","+vegaName+"\n")
	expect(t, call(t, h, "GET", "/api/v1/lists/venues/entries", nil), 200, `"pt-BR":"`+vegaName+`"`)
}

// US-R264: everyone reads lists and tags; only an admin changes them.
func TestListAndTagWritesNeedAdmin(t *testing.T) {
	for _, role := range []auth.Role{auth.RoleViewer, auth.RoleEditor, auth.RolePublisher, auth.RoleDeveloper} {
		h := taxonomyRouter(t, role)
		expect(t, call(t, h, "GET", "/api/v1/lists", nil), 200, "lists")
		expect(t, call(t, h, "GET", "/api/v1/tags", nil), 200, "tags")
		for _, rt := range []struct{ method, path string }{
			{"POST", "/api/v1/lists"},
			{"PATCH", "/api/v1/lists/genres"},
			{"DELETE", "/api/v1/lists/genres"},
			{"POST", "/api/v1/lists/genres/entries"},
			{"PATCH", "/api/v1/lists/genres/entries/" + rockValue},
			{"POST", "/api/v1/lists/genres/entries/" + rockValue + "/move"},
			{"DELETE", "/api/v1/lists/genres/entries/" + rockValue},
			{"POST", "/api/v1/lists/genres/import"},
			{"POST", "/api/v1/tags"},
			{"PATCH", "/api/v1/tags/" + pressTag},
			{"DELETE", "/api/v1/tags/" + pressTag},
		} {
			if w := call(t, h, rt.method, rt.path, map[string]string{}); w.Code != http.StatusForbidden {
				t.Errorf("%s %s %s = %d; want 403", role, rt.method, rt.path, w.Code)
			}
		}
	}
}

func TestListsAndTagsNotConfigured(t *testing.T) {
	h := NewRouter(Deps{
		Store: content.NewMemoryStore(), Schemas: schema.Static{R: mustRegistry(t)}, Settings: settings.NewMemoryStore(),
		Verifier: fixedVerifier{auth.Actor{Sub: "u", Tenant: tenantA, Role: auth.RoleAdmin}},
	})
	expect(t, call(t, h, "GET", "/api/v1/lists", nil), 501, "lists are not configured")
	expect(t, call(t, h, "GET", "/api/v1/tags", nil), 501, "tags are not configured")
}

func TestTagsAPIAndDocumentTags(t *testing.T) {
	h := taxonomyRouter(t, auth.RoleAdmin)
	expect(t, call(t, h, "POST", "/api/v1/tags", map[string]string{"name": pressTag, "label": pressLabel}), 201, `"documents":0`)
	expect(t, call(t, h, "POST", "/api/v1/tags", map[string]string{"name": liveTag}), 201, `"label":"`+liveTag+`"`)
	expect(t, call(t, h, "POST", "/api/v1/tags", map[string]string{"name": pressTag}), 409, "already exists")
	expect(t, call(t, h, "POST", "/api/v1/tags", map[string]string{"name": "Bad"}), 422, "lowercase")

	var d content.Document
	w := call(t, h, "POST", "/api/v1/documents", map[string]any{"type": "post", "slug": "night", "title": "Night", "body": map[string]any{}})
	expect(t, w, 201, `"tags":[]`)
	_ = json.Unmarshal(w.Body.Bytes(), &d)
	doc := "/api/v1/documents/" + d.ID.String()
	other := call(t, h, "POST", "/api/v1/documents", map[string]any{"type": "post", "slug": "day", "title": "Day", "body": map[string]any{}})
	expect(t, other, 201, "day")

	// PUT and PATCH both set tags; an unknown one is named in a 422.
	expect(t, call(t, h, "PUT", doc, map[string]any{"tags": []string{pressTag, liveTag, pressTag}}), 200, `"tags":["`+liveTag+`","`+pressTag+`"]`)
	expect(t, call(t, h, "PUT", doc, map[string]any{"tags": []string{pressTag, "gone"}}), 422, `"tags":["gone"]`)
	expect(t, call(t, h, "PATCH", doc, map[string]any{"tags": []string{pressTag}}), 200, `"tags":["`+pressTag+`"]`)
	expect(t, call(t, h, "PATCH", doc, map[string]any{"tags": []string{"Nope"}}), 422, "invalid tag")
	expect(t, call(t, h, "PATCH", doc, map[string]any{"tags": []string{"gone"}}), 422, "unknown tag: gone")
	expect(t, call(t, h, "PUT", doc, map[string]any{"tags": []string{"Nope"}}), 422, "invalid tag")

	// The editor's list filters by tag (US-R262 data).
	expect(t, call(t, h, "GET", "/api/v1/documents?tag="+pressTag, nil), 200, `"slug":"night"`)
	if w := call(t, h, "GET", "/api/v1/documents?tag="+pressTag, nil); strings.Contains(w.Body.String(), `"slug":"day"`) {
		t.Fatal("the tag filter let an untagged document through")
	}
	expect(t, call(t, h, "GET", "/api/v1/tags", nil), 200, `"name":"`+pressTag+`","label":"`+pressLabel+`","documents":1`)

	// Rename moves the tag on the document; delete takes it off.
	expect(t, call(t, h, "PATCH", "/api/v1/tags/"+pressTag, map[string]string{"name": mediaTag}), 200, `"documents":1`)
	expect(t, call(t, h, "GET", doc, nil), 200, `"tags":["`+mediaTag+`"]`)
	expect(t, call(t, h, "PATCH", "/api/v1/tags/"+pressTag, map[string]string{"label": "x"}), 404, "not found")
	expect(t, call(t, h, "PATCH", "/api/v1/tags/"+mediaTag, map[string]string{"name": liveTag}), 409, "already exists")
	expect(t, call(t, h, "PATCH", "/api/v1/tags/"+mediaTag, map[string]string{"label": ""}), 422, "label")
	expect(t, call(t, h, "DELETE", "/api/v1/tags/"+mediaTag, nil), 200, `{"removedFrom":1}`)
	expect(t, call(t, h, "GET", doc, nil), 200, `"tags":[]`)
	expect(t, call(t, h, "DELETE", "/api/v1/tags/"+mediaTag, nil), 404, "not found")
}

// An editor tags documents; the store alone holds the rule when the tag
// check has no tags service to ask.
func TestEditorTagsDocuments(t *testing.T) {
	h := taxonomyRouter(t, auth.RoleEditor)
	w := call(t, h, "POST", "/api/v1/documents", map[string]any{"type": "post", "slug": "x", "title": "X", "body": map[string]any{}})
	var d content.Document
	_ = json.Unmarshal(w.Body.Bytes(), &d)
	expect(t, call(t, h, "PATCH", "/api/v1/documents/"+d.ID.String(), map[string]any{"tags": []string{pressTag}}), 422, "unknown tag")

	plain := testRouter(t) // no tags service: the memory store has no check, so any well-formed tag is kept
	w = do(t, plain, "POST", "/api/v1/documents", tenantA, map[string]any{"type": "post", "slug": "x", "title": "X", "body": map[string]any{}})
	_ = json.Unmarshal(w.Body.Bytes(), &d)
	if w := do(t, plain, "PUT", "/api/v1/documents/"+d.ID.String(), tenantA, map[string]any{"tags": []string{pressTag}}); w.Code != 200 {
		t.Fatalf("PUT tags without a tags service = %d %s", w.Code, w.Body.String())
	}
}
