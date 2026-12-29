package schema

import (
	"encoding/json"
	"reflect"
	"testing"
)

func fillModel() *Registry {
	return Build([]Component{
		{Name: "page", Kind: KindContentType, Fields: []Field{
			{Name: "seo", Type: TypeComponent, Component: "seo"},
			{Name: "old", Type: TypeComponent, Component: "seo", Removed: true},
			{Name: "lost", Type: TypeComponent, Component: "gone"},
		}},
		{Name: "seo", Kind: KindNestable, Fields: []Field{
			{Name: "index", Type: TypeBoolean, Default: json.RawMessage(`true`)},
			{Name: "description", Type: TypeString, Required: true},
			{Name: "card", Type: TypeComponent, Component: "card"},
		}},
		{Name: "card", Kind: KindNestable, Fields: []Field{{Name: "size", Type: TypeString, Default: json.RawMessage(`"large"`)}}},
		{Name: "tree", Kind: KindUniversal, Fields: []Field{{Name: "left", Type: TypeComponent, Component: "leaf"}, {Name: "self", Type: TypeComponent, Component: "tree"}}},
		{Name: "leaf", Kind: KindNestable, Fields: []Field{{Name: "back", Type: TypeComponent, Component: "tree"}, {Name: "n", Type: TypeNumber, Default: json.RawMessage(`1`)}}},
	})
}

// A Component field without a value gets one with its defaults, wherever the
// component that has the field is (US-R233, D3).
func TestFillComponents(t *testing.T) {
	seo := `{"_type":"seo","index":true,"card":{"_type":"card","size":"large"}}`
	for _, tc := range []struct{ name, docType, body, want string }{
		{"absent", "page", `{}`, `{"seo":` + seo + `}`},
		{"null", "page", `{"seo":null}`, `{"seo":` + seo + `}`},
		{"what is there stays, and is completed", "page", `{"seo":{"_type":"seo","index":false}}`, `{"seo":{"_type":"seo","index":false,"card":{"_type":"card","size":"large"}}}`},
		{
			"inside a list of components", "other", `{"sections":[{"_type":"seo","inner":[{"_type":"seo","card":{"_type":"card"}}]}]}`,
			`{"sections":[{"_type":"seo","card":{"_type":"card","size":"large"},"inner":[{"_type":"seo","card":{"_type":"card"}}]}]}`,
		},
		{
			"one that holds itself, and through another", "tree", `{}`,
			`{"left":{"_type":"leaf","n":1,"back":{"_type":"tree"}},"self":{"_type":"tree","left":{"_type":"leaf","n":1}}}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var v, want any
			decodeJSON(t, tc.body, &v)
			decodeJSON(t, tc.want, &want)
			if !fillModel().FillComponents(tc.docType, v, nil, nil) {
				t.Fatal("nothing was made")
			}
			if !reflect.DeepEqual(v, want) {
				got, _ := json.Marshal(v)
				t.Errorf("got  %s\nwant %s", got, tc.want)
			}
			if fillModel().FillComponents(tc.docType, v, nil, nil) {
				t.Error("a second time made more")
			}
		})
	}
}

func TestFillComponentsTellsWhere(t *testing.T) {
	var v any
	decodeJSON(t, `{"a":[{"_type":"seo"}],"b":{"_type":"leaf"}}`, &v)
	var said []string
	only := func(o map[string]any, isRoot bool) bool { return !isRoot && o["_type"] == "seo" }
	fillModel().FillComponents("page", v, only, func(path, field string) { said = append(said, path+" "+field) })
	if !reflect.DeepEqual(said, []string{"a[0].card card"}) {
		t.Errorf("told %v", said)
	}
	if _, made := v.(map[string]any)["seo"]; made {
		t.Error("the document's own field was not asked for")
	}
}

// Components that all hold each other end, and before anything grows large.
func TestFillComponentsEnds(t *testing.T) {
	names := []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j"}
	var cs []Component
	for _, n := range names {
		c := Component{Name: n, Kind: KindNestable}
		for _, m := range names {
			c.Fields = append(c.Fields, Field{Name: m, Type: TypeComponent, Component: m})
		}
		cs = append(cs, c)
	}
	cs = append(cs, Component{Name: "page", Kind: KindContentType, Fields: []Field{{Name: "a", Type: TypeComponent, Component: "a"}}})
	body := map[string]any{}
	Build(cs).FillComponents("page", body, nil, nil)
	n := 0
	VisitComponents(body, func(map[string]any, string, bool) { n++ })
	if n != maxFilled+1 {
		t.Errorf("made %d", n-1)
	}
}

func TestMissingIn(t *testing.T) {
	r := fillModel()
	missing := r.MissingIn(Field{Name: "seo", Type: TypeComponent, Component: "seo"}, "da")
	if len(missing) != 1 || missing[0].Field != "description" {
		t.Errorf("missing = %+v", missing)
	}
	for _, name := range []string{"card", "gone"} {
		if m := r.MissingIn(Field{Name: "x", Type: TypeComponent, Component: name}, "da"); len(m) != 0 {
			t.Errorf("%s: %+v", name, m)
		}
	}
}
