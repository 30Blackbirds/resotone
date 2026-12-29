package schema

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func defaultsModel() *Registry {
	return Build([]Component{
		{Name: "post", Kind: KindContentType, Fields: []Field{
			{Name: "title", Type: TypeString, Default: json.RawMessage(`"Untitled"`)},
			{Name: "rating", Type: TypeNumber, Default: json.RawMessage(`3`)},
			{Name: "summary", Type: TypeText},
			{Name: "old", Type: TypeString, Removed: true},
			{Name: "body", Type: TypeBlocks, Allow: []string{"hero", "quote"}},
		}},
		{Name: "hero", Kind: KindNestable, Fields: []Field{
			{Name: "heading", Type: TypeString},
			{Name: "kicker", Type: TypeString, Removed: true},
		}},
		{Name: "quote", Kind: KindNestable, Fields: []Field{{Name: "text", Type: TypeString}}},
	})
}

func asMap(t *testing.T, raw json.RawMessage) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("not an object: %s", raw)
	}
	return m
}

func TestApplyDefaults(t *testing.T) {
	r := defaultsModel()

	got := asMap(t, ApplyDefaults(r, "post", json.RawMessage(`{"summary":"s"}`)))
	want := map[string]any{"title": "Untitled", "rating": 3.0, "summary": "s"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("filled = %v, want %v", got, want)
	}

	// A value the body gives is kept, even an empty one or null.
	got = asMap(t, ApplyDefaults(r, "post", json.RawMessage(`{"title":"","rating":null}`)))
	want = map[string]any{"title": "", "rating": nil}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("given = %v, want %v", got, want)
	}

	// Unchanged bodies come back as they were, byte for byte.
	unchanged := []struct {
		typ, body string
	}{
		{"post", `{"title":"a",  "rating":1}`}, // nothing to fill
		{"hero", `{}`},                         // not a document type
		{"nope", `{}`},                         // unknown type
		{"post", `[1,2]`},                      // not an object: the shape check refuses it
		{"post", `null`},
		{"post", `{`},
	}
	for _, tc := range unchanged {
		if out := ApplyDefaults(r, tc.typ, json.RawMessage(tc.body)); string(out) != tc.body {
			t.Errorf("%s %s: got %s", tc.typ, tc.body, out)
		}
	}
}

// A component gets its defaults wherever the body holds one (US-R222): in a list
// of components, in a single component, and inside another component of the same
// kind.
func TestApplyDefaultsInComponents(t *testing.T) {
	r := Build([]Component{
		{Name: "concert", Kind: KindContentType, Fields: []Field{
			{Name: "status", Type: TypeString, Default: json.RawMessage(`"on sale"`)},
			{Name: "body", Type: TypeBlocks, Allow: []string{"section", "ticket"}},
			{Name: "ticket", Type: TypeComponent, Component: "ticket"},
		}},
		// A section can hold sections, and its single component is a section too.
		{Name: "section", Kind: KindNestable, Fields: []Field{
			{Name: "intro", Type: TypeRichText, Default: json.RawMessage(`"Doors open"`)},
			{Name: "items", Type: TypeBlocks, Allow: []string{"section", "ticket"}},
			{Name: "aside", Type: TypeComponent, Component: "section"},
		}},
		{Name: "ticket", Kind: KindUniversal, Fields: []Field{
			{Name: "price", Type: TypeNumber, Default: json.RawMessage(`250`)},
			{Name: "seated", Type: TypeBoolean, Default: json.RawMessage(`false`)},
			{Name: "note", Type: TypeString},
			{Name: "old", Type: TypeString, Removed: true, Default: json.RawMessage(`"x"`)},
		}},
	})
	tests := []struct{ name, body, want string }{
		{"in a list", `{"status":"","body":[{"_type":"ticket","_key":"a"}]}`, `{"status":"","body":[{"_type":"ticket","_key":"a","price":250,"seated":false}],"ticket":{"_type":"ticket","price":250,"seated":false}}`},
		{"in a single component", `{"status":"","ticket":{"_type":"ticket"}}`, `{"status":"","ticket":{"_type":"ticket","price":250,"seated":false}}`},
		{"beside the document's own", `{"ticket":{"_type":"ticket","price":1}}`, `{"status":"on sale","ticket":{"_type":"ticket","price":1,"seated":false}}`},
		{
			"what was sent is kept, empty or not",
			`{"status":null,"ticket":{"_type":"ticket","price":null,"seated":true},"body":[{"_type":"ticket","price":0,"seated":null}]}`,
			`{"status":null,"ticket":{"_type":"ticket","price":null,"seated":true},"body":[{"_type":"ticket","price":0,"seated":null}]}`,
		},
		{
			"at every depth",
			`{"status":"","body":[{"_type":"section","intro":[],"items":[{"_type":"section","intro":[],"aside":{"_type":"section","intro":[],"items":[{"_type":"ticket"}]}}]}]}`,
			`{"status":"","ticket":{"_type":"ticket","price":250,"seated":false},"body":[{"_type":"section","intro":[],"items":[{"_type":"section","intro":[],"aside":{"_type":"section","intro":[],"items":[{"_type":"ticket","price":250,"seated":false}]}}]}]}`,
		},
		// The document's ticket is made. The section's aside would be a section in a
		// section, without end, and is not (US-R233).
		{"a component that is not there is made", `{"status":"","body":[{"_type":"section","intro":[]}]}`, `{"status":"","body":[{"_type":"section","intro":[]}],"ticket":{"_type":"ticket","price":250,"seated":false}}`},
		{"what is not a component is left for the shape check", `{"status":"","ticket":"x","body":[1,null,{"_type":"ghost"},{}]}`, `{"status":"","ticket":"x","body":[1,null,{"_type":"ghost"},{}]}`},
		{"a list that is not one", `{"status":"","body":{"_type":"ticket"}}`, `{"status":"","body":{"_type":"ticket"},"ticket":{"_type":"ticket","price":250,"seated":false}}`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ApplyDefaults(r, "concert", json.RawMessage(tc.body))
			if !reflect.DeepEqual(asMap(t, got), asMap(t, json.RawMessage(tc.want))) {
				t.Errorf("got  %s\nwant %s", got, tc.want)
			}
		})
	}

	// A rich text gets its default in the form it is stored in.
	got := asMap(t, ApplyDefaults(r, "concert", json.RawMessage(`{"body":[{"_type":"section"}]}`)))
	section, _ := got["body"].([]any)[0].(map[string]any)
	if PlainText(section["intro"]) != "Doors open" {
		t.Errorf("intro = %v", section["intro"])
	}

	// A number that was sent is written back with the digits it had.
	if got := string(ApplyDefaults(r, "concert", json.RawMessage(`{"ticket":{"_type":"ticket","price":9007199254740993}}`))); !strings.Contains(got, `"price":9007199254740993`) {
		t.Errorf("the number changed: %s", got)
	}
}

func TestKeepRemoved(t *testing.T) {
	r := defaultsModel()
	stored := json.RawMessage(`{"title":"t","old":"kept","body":[
		{"_type":"hero","_key":"a","heading":"h","kicker":"k-a"},
		{"_type":"hero","_key":"b","kicker":"k-b"},
		{"_type":"hero","_key":"c","kicker":"k-c"},
		{"_type":"hero","kicker":"no key"},
		"junk"
	]}`)
	next := json.RawMessage(`{"title":"new","body":[
		{"_type":"hero","_key":"a","heading":"h2"},
		{"_type":"quote","_key":"b","text":"was a hero"},
		{"_type":"hero","_key":"c","kicker":"edited"},
		{"_type":"hero","heading":"no key"},
		{"_type":"hero","_key":"z"},
		"junk"
	]}`)
	got := asMap(t, KeepRemoved(r, "post", stored, next))
	want := asMap(t, json.RawMessage(`{"title":"new","old":"kept","body":[
		{"_type":"hero","_key":"a","heading":"h2","kicker":"k-a"},
		{"_type":"quote","_key":"b","text":"was a hero"},
		{"_type":"hero","_key":"c","kicker":"edited"},
		{"_type":"hero","heading":"no key"},
		{"_type":"hero","_key":"z"},
		"junk"
	]}`))
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %v\nwant %v", got, want)
	}

	// A kept body still passes the shape check.
	kept := KeepRemoved(r, "post",
		json.RawMessage(`{"old":"o","body":[{"_type":"hero","_key":"a","kicker":"k"}]}`),
		json.RawMessage(`{"title":"t","body":[{"_type":"hero","_key":"a","heading":"h"}]}`))
	if err := ValidateDocument(r, "post", kept); err != nil {
		t.Fatalf("%s: %v", kept, err)
	}
}

func TestKeepRemovedLeavesNextAlone(t *testing.T) {
	r := defaultsModel()
	tests := []struct {
		name              string
		r                 *Registry
		typ, stored, next string
	}{
		{"no removed fields in the project", Empty(), "post", `{"old":"x"}`, `{"title":"a"}`},
		{"nothing to carry", r, "post", `{"title":"t"}`, `{"title":"a"}`},
		{"next already has it", r, "post", `{"old":"x"}`, `{"old":"y"}`},
		{"stored not JSON", r, "post", `{`, `{"title":"a"}`},
		{"next not JSON", r, "post", `{"old":"x"}`, `{`},
		{"stored null", r, "post", `null`, `{"title":"a"}`},
		{"blocks not lists", r, "post", `{"body":{}}`, `{"body":"x"}`},
		{"unknown type: no blocks to look into", r, "nope", `{"body":[{"_type":"hero","_key":"a","kicker":"k"}]}`, `{"body":[{"_type":"hero","_key":"a"}]}`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if out := KeepRemoved(tc.r, tc.typ, json.RawMessage(tc.stored), json.RawMessage(tc.next)); string(out) != tc.next {
				t.Fatalf("got %s, want %s", out, tc.next)
			}
		})
	}
}
