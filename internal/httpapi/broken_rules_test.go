package httpapi

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/lists"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/testfake"
)

// US-R209 AC-1: a tightened rule flags the documents that no longer fit, in
// the page tree at once; they still open and save.
func TestTheTreeFlagsDocumentsThatNoLongerFit(t *testing.T) {
	e := newCompEnv(t)
	comp := e.createComp(t, "release", schema.KindContentType, map[string]any{"name": "genre", "type": "string"})
	with := e.createDoc(t, "release", "with", map[string]any{"genre": testfake.Album(0).Title})
	without := e.createDoc(t, "release", "without", map[string]any{})

	flags := func(query string) map[uuid.UUID]int {
		t.Helper()
		rec := do(t, e.h, http.MethodGet, "/api/v1/documents/tree"+query, tenantA, nil)
		wantStatus(t, rec, http.StatusOK, "tree")
		out := map[uuid.UUID]int{}
		for _, it := range decodeInto[struct{ Documents []content.TreeItem }](t, rec).Documents {
			out[it.ID] = it.Problems
		}
		return out
	}
	if got := flags("?problems=true"); got[with.ID] != 0 || got[without.ID] != 0 || len(got) != 2 {
		t.Fatalf("before the change = %v", got)
	}

	rec := do(t, e.h, http.MethodPut, "/api/v1/components/"+comp.ID.String(), tenantA, map[string]any{
		"version": comp.Version, "fields": []map[string]any{{"name": "genre", "type": "string", "required": true}},
	})
	wantStatus(t, rec, http.StatusOK, "tighten the rule")
	if got := flags("?problems=true"); got[with.ID] != 0 || got[without.ID] != 1 {
		t.Errorf("after the change = %v, want only %s flagged", got, without.ID)
	}
	if got := flags(""); got[without.ID] != 0 {
		t.Error("counted without being asked for")
	}
	wantStatus(t, do(t, e.h, http.MethodGet, path(without.ID, "/draft"), tenantA, nil), http.StatusOK, "open")
	wantStatus(t, do(t, e.h, http.MethodPut, path(without.ID, "/draft"), tenantA, map[string]any{"title": testfake.Album(1).Title}), http.StatusOK, "save")

	wantStatus(t, do(t, e.h, http.MethodDelete, "/api/v1/components/"+comp.ID.String(), tenantA, nil), http.StatusConflict, "delete a component in use")
}

// US-R208 AC-4: an editor that is open reads the changed fields on its next
// load: the schema is made from the stored components on every read.
func TestTheNextLoadOfTheEditorHasTheChangedFields(t *testing.T) {
	e := newCompEnv(t)
	comp := e.createComp(t, "release", schema.KindContentType, map[string]any{"name": "genre", "type": "string"})
	fields := func() (names []string) {
		t.Helper()
		rec := do(t, e.h, http.MethodGet, "/api/v1/schema", tenantA, nil)
		wantStatus(t, rec, http.StatusOK, "schema")
		if c := rec.Header().Get("Cache-Control"); strings.Contains(c, "max-age") {
			t.Errorf("Cache-Control = %q: a browser would keep the old fields", c)
		}
		for _, d := range decodeInto[struct {
			DocTypes []struct {
				Type   string
				Fields []struct{ Name string }
			}
		}](t, rec).DocTypes {
			if d.Type == "release" {
				for _, f := range d.Fields {
					names = append(names, f.Name)
				}
			}
		}
		return names
	}
	if got := fields(); !slices.Equal(got, []string{"genre"}) {
		t.Fatalf("before = %v", got)
	}
	rec := do(t, e.h, http.MethodPut, "/api/v1/components/"+comp.ID.String(), tenantA, map[string]any{
		"version": comp.Version, "fields": []map[string]any{{"name": "genre", "type": "string"}, {"name": "label", "type": "string"}},
	})
	wantStatus(t, rec, http.StatusOK, "add a field")
	if got := fields(); !slices.Equal(got, []string{"genre", "label"}) {
		t.Errorf("after = %v", got)
	}
}

// US-R209 AC-1: a document whose component is gone is flagged too.
func TestTheTreeFlagsADocumentWithoutAComponent(t *testing.T) {
	e := newCompEnv(t)
	if _, err := e.docs.Create(t.Context(), uuid.MustParse(tenantA), content.CreateInput{Type: "ghost", Slug: "g", Title: "g"}); err != nil {
		t.Fatal(err)
	}
	rec := do(t, e.h, http.MethodGet, "/api/v1/documents/tree?problems=true", tenantA, nil)
	if got := decodeInto[struct{ Documents []content.TreeItem }](t, rec).Documents; len(got) != 1 || got[0].Problems != 1 {
		t.Errorf("tree = %s", rec.Body)
	}
}

// US-R210 AC-1: the shape of each kind of technical name.
func TestTechnicalNames(t *testing.T) {
	field := func(s string) bool { return schema.CheckName(s) == nil }
	for _, c := range []struct {
		name             string
		field, list, tag bool
	}{
		{"navItem", true, false, false},
		{"nav_item", true, true, true},
		{"post-punk", false, false, true},
		{"2026", false, false, true},
		{"_x", false, false, false},
		{"", false, false, false},
		{"to ord", false, false, false},
	} {
		if got := [3]bool{field(c.name), lists.ValidName(c.name), content.ValidTagName(c.name)}; got != [3]bool{c.field, c.list, c.tag} {
			t.Errorf("%q: component, list, tag = %v", c.name, got)
		}
	}
}
