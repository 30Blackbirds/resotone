package schema

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"testing/fstest"
)

func draftRegistry(t *testing.T) *Registry {
	t.Helper()
	r, err := Load(fstest.MapFS{
		"blocks.yaml": &fstest.MapFile{Data: []byte(`blocks:
  - name: hero
    fields:
      - { name: headline, type: string, required: true }
      - { name: items, type: array, of: [ { name: label, type: string, required: true } ] }
  - name: card
    fields:
      - { name: text, type: text, i18n: true, required: true }
`)},
		"types/page.yaml": &fstest.MapFile{Data: []byte(`type: page
fields:
  - { name: intro, type: string, required: true }
  - { name: tags, type: array, items: string, required: true }
  - { name: blocks, type: blocks, allow: [hero, card] }
`)},
	})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestValidateDraftAllowsEmptyRequired(t *testing.T) {
	r := draftRegistry(t)
	body := json.RawMessage(`{"blocks":[{"_type":"hero","_key":"h1"}]}`)
	if err := ValidateDocument(r, "page", body); err == nil {
		t.Fatal("ValidateDocument accepted a missing required field")
	}
	if err := ValidateDraft(r, "page", body); err != nil {
		t.Fatalf("ValidateDraft: %v", err)
	}
	// Shape is still checked, and the original registry is untouched.
	if err := ValidateDraft(r, "page", json.RawMessage(`{"nope":1}`)); !errors.Is(err, ErrInvalid) {
		t.Errorf("unknown field: %v", err)
	}
	if dt, _ := r.DocType("page"); !dt.Fields[0].Required {
		t.Error("draft view cleared the registry's own Required")
	}
	first := draftView(r)
	if ValidateDraft(r, "page", body) != nil || draftView(r) != first {
		t.Error("draft view is not cached")
	}
}

func TestMissingRequiredListsEveryField(t *testing.T) {
	r := draftRegistry(t)
	body := json.RawMessage(`{"intro":"  ","tags":[],"blocks":[
		{"_type":"hero","_key":"h1","items":[{"label":"ok"},{"label":""}]},
		{"_type":"card","_key":"c1","text":{"en":"only english"}},
		{"_type":"gone","_key":"x"}
	]}`)
	got, err := MissingRequired(r, "page", body, "da")
	if err != nil {
		t.Fatal(err)
	}
	want := []MissingField{
		{Path: "intro", Field: "intro", Label: "intro"},
		{Path: "tags", Field: "tags", Label: "tags"},
		{Path: "blocks.0.headline", ComponentKey: "h1", Component: "hero", Field: "headline", Label: "headline"},
		{Path: "blocks.0.items.1.label", ComponentKey: "h1", Component: "hero", Field: "label", Label: "label"},
		{Path: "blocks.1.text", ComponentKey: "c1", Component: "card", Field: "text", Label: "text"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("missing =\n%+v\nwant\n%+v", got, want)
	}
	got, _ = MissingRequired(r, "page", body, "en")
	if len(got) != 4 {
		t.Errorf("in en the card's text is filled: %+v", got)
	}
}

func TestMissingRequiredErrors(t *testing.T) {
	r := draftRegistry(t)
	if _, err := MissingRequired(r, "nope", json.RawMessage(`{}`), "en"); !errors.Is(err, ErrUnknownType) {
		t.Errorf("unknown type: %v", err)
	}
	if _, err := MissingRequired(r, "page", json.RawMessage(`[]`), "en"); !errors.Is(err, ErrInvalid) {
		t.Errorf("not an object: %v", err)
	}
	full := json.RawMessage(`{"intro":"x","tags":["a"],"blocks":[{"_type":"hero","headline":"h"}]}`)
	if got, _ := MissingRequired(r, "page", full, "en"); len(got) != 0 {
		t.Errorf("full document: %+v", got)
	}
}
