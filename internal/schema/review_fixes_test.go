package schema

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// A removed field of the component in a single component field keeps its
// value when the body is replaced without it.
func TestKeepRemovedInASingleComponent(t *testing.T) {
	r := Build([]Component{
		{Name: "page", Kind: KindContentType, Fields: []Field{{Name: "hero", Type: TypeComponent, Component: "hero"}}},
		{Name: "hero", Kind: KindNestable, Fields: []Field{
			{Name: "heading", Type: TypeString},
			{Name: "kicker", Type: TypeString, Removed: true},
		}},
	})
	stored := json.RawMessage(`{"hero":{"heading":"Old","kicker":"Kept"}}`)
	got := KeepRemoved(r, "page", stored, json.RawMessage(`{"hero":{"heading":"New"}}`))
	var body map[string]map[string]any
	if err := json.Unmarshal(got, &body); err != nil {
		t.Fatal(err)
	}
	if body["hero"]["kicker"] != "Kept" || body["hero"]["heading"] != "New" {
		t.Fatalf("body = %s; want the kicker kept and the heading new", got)
	}
	// Another component in the field now: nothing is carried over.
	r2 := Build([]Component{
		{Name: "page", Kind: KindContentType, Fields: []Field{{Name: "hero", Type: TypeComponent, Component: "hero"}}},
		{Name: "hero", Kind: KindNestable, Fields: []Field{{Name: "kicker", Type: TypeString, Removed: true}}},
		{Name: "other", Kind: KindNestable},
	})
	next := json.RawMessage(`{"hero":{"_type":"other"}}`)
	if got := KeepRemoved(r2, "page", stored, next); string(got) != string(next) {
		t.Fatalf("other component = %s; want unchanged", got)
	}
	// Not objects: unchanged.
	if got := KeepRemoved(r, "page", json.RawMessage(`{"hero":"x"}`), json.RawMessage(`{"hero":{}}`)); string(got) != `{"hero":{}}` {
		t.Fatalf("stored not an object = %s", got)
	}
}

func TestReferenceWithMultiple(t *testing.T) {
	r := Build([]Component{
		{Name: "post", Kind: KindContentType, Fields: []Field{
			{Name: "related", Type: TypeReference, Multiple: true, Refs: []string{"post"}},
		}},
	})
	if err := ValidateDocument(r, "post", json.RawMessage(`{"related":["post1","p1"]}`)); err != nil {
		t.Fatalf("a list of ids = %v; want valid", err)
	}
	if err := ValidateDocument(r, "post", json.RawMessage(`{"related":"post1"}`)); err == nil {
		t.Fatal("a single id in a multiple field was accepted")
	}
	if err := ValidateDocument(r, "post", json.RawMessage(`{"related":[7]}`)); err == nil || !strings.Contains(err.Error(), "related[0]") {
		t.Fatalf("a number in the list = %v; want refused at related[0]", err)
	}
	ps, err := CheckRules(r, "post", json.RawMessage(`{"related":["post1","p1","gone"]}`), RuleOptions{Lookups: testLookups})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"related[1] reference", "related[2] reference"}
	if got := rulesOf(ps); !reflect.DeepEqual(got, want) {
		t.Fatalf("problems = %v; want %v", got, want)
	}
}

// A file the server cannot classify fires no kind rule.
func TestAssetOfUnknownKind(t *testing.T) {
	f := Field{Name: "file", Type: TypeAsset, AssetKinds: []string{AssetImages}}
	l := fakeLookups{assets: map[string]fakeAsset{"x": {kind: ""}}}
	c := &ruleCheck{r: Empty(), opt: RuleOptions{Lookups: l}}
	c.asset(f, "x", "file")
	if len(c.problems) != 0 {
		t.Fatalf("problems = %v; want none", rulesOf(c.problems))
	}
}

// A draft check skips only "fill this in": a value that is there is still
// checked.
func TestCheckRulesSkipRequired(t *testing.T) {
	r := Build([]Component{
		{Name: "doc", Kind: KindContentType, Fields: []Field{
			{Name: "title", Type: TypeString, Required: true, MaxLength: intp(3)},
			{Name: "body", Type: TypeBlocks, Allow: []string{"x"}, MinItems: intp(1)},
			{Name: "link", Type: TypeLink, Required: true},
			{Name: "hero", Type: TypeComponent, Component: "x"},
		}},
		{Name: "x", Kind: KindNestable, Fields: []Field{{Name: "heading", Type: TypeString, Required: true}}},
	})
	opt := RuleOptions{SkipRequired: true}
	ps, err := CheckRules(r, "doc", json.RawMessage(`{"link":{"kind":"url","target":""}}`), opt)
	if err != nil || len(ps) != 0 {
		t.Fatalf("empty draft = %v, %v; want no problems", rulesOf(ps), err)
	}
	ps, _ = CheckRules(r, "doc", json.RawMessage(`{"title":"too long"}`), opt)
	if got := rulesOf(ps); !reflect.DeepEqual(got, []string{"title maxLength"}) {
		t.Fatalf("problems = %v; want [title maxLength]", got)
	}
}
