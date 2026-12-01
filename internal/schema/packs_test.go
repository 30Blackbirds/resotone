package schema

import (
	"slices"
	"strings"
	"testing"
)

var demoTypes = []string{"band", "album", "tour"}

func TestDefaultRegistryHasNoPackTypes(t *testing.T) {
	r, err := DefaultRegistry()
	if err != nil {
		t.Fatalf("DefaultRegistry: %v", err)
	}
	for _, typ := range demoTypes {
		if _, ok := r.DocType(typ); ok {
			t.Errorf("doc-type %q is registered without its pack being asked for", typ)
		}
	}
}

func TestDemoPackAddsItsTypesAndKeepsTheRest(t *testing.T) {
	base, err := DefaultRegistry()
	if err != nil {
		t.Fatalf("DefaultRegistry: %v", err)
	}
	r, err := RegistryWithPacks([]string{"demo"})
	if err != nil {
		t.Fatalf("RegistryWithPacks(demo): %v", err)
	}
	for _, typ := range demoTypes {
		if _, ok := r.DocType(typ); !ok {
			t.Errorf("missing demo doc-type %q", typ)
		}
	}
	if got, want := len(r.DocTypes()), len(base.DocTypes())+len(demoTypes); got != want {
		t.Errorf("doc-types = %d, want %d (built-in plus the pack)", got, want)
	}
	for _, typ := range []string{"course", "page", "post"} {
		if _, ok := r.DocType(typ); !ok {
			t.Errorf("built-in doc-type %q lost when a pack is on", typ)
		}
	}
}

func TestDemoPackValidatesADocument(t *testing.T) {
	r, err := RegistryWithPacks([]string{"demo"})
	if err != nil {
		t.Fatal(err)
	}
	ok := `{"bio":{"da":"Et band","en":"A band"},"genre":"rock","formedYear":1999,
	  "members":[{"name":"A B","instrument":"bass"}]}`
	if err := ValidateDocument(r, "band", []byte(ok)); err != nil {
		t.Errorf("valid band body refused: %v", err)
	}
	if err := ValidateDocument(r, "band", []byte(`{"bio":"plain string, not per locale"}`)); err == nil {
		t.Error("band bio without locales accepted")
	}
	if err := ValidateDocument(r, "album", []byte(`{"year":2001}`)); err == nil {
		t.Error("album without its required artist accepted")
	}
}

func TestUnknownPackIsRefused(t *testing.T) {
	for _, name := range []string{"nope", "", "../schemas", "a/b"} {
		_, err := RegistryWithPacks([]string{name})
		if err == nil || !strings.Contains(err.Error(), "unknown pack") {
			t.Errorf("pack %q: err = %v, want unknown pack", name, err)
		}
	}
	if !slices.Contains(PackNames(), "demo") {
		t.Errorf("PackNames = %v, want demo", PackNames())
	}
}
