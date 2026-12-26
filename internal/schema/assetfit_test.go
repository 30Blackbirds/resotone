package schema

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/testfake"
)

// Every shape an asset value is stored in, and what the switch makes of it
// (US-R228 AC-7).
func TestFitAssets(t *testing.T) {
	for _, tc := range []struct {
		name       string
		multiple   bool
		stored     string
		want       string
		dropped    int
		wantReport bool
	}{
		{"a file becomes the first of several", true, `{"f":"a"}`, `{"f":["a"]}`, 0, true},
		{"its texts come along", true, `{"f":{"asset":"a","alt":{"en":"x","da":"y"}}}`, `{"f":[{"asset":"a","alt":{"en":"x","da":"y"}}]}`, 0, true},
		{"no file stays none", true, `{"g":1}`, `{"g":1}`, 0, false},
		{"null stays none", true, `{"f":null}`, `{"f":null}`, 0, false},
		{"an emptied field holds no file", true, `{"f":""}`, `{}`, 0, false},
		{"a list is left alone", true, `{"f":["a","b"]}`, `{"f":["a","b"]}`, 0, false},
		{"the first of several stays", false, `{"f":["a","b","c"]}`, `{"f":"a"}`, 2, true},
		{"with its texts", false, `{"f":[{"asset":"a","alt":"x"},"b"]}`, `{"f":{"asset":"a","alt":"x"}}`, 1, true},
		{"one of one", false, `{"f":["a"]}`, `{"f":"a"}`, 0, true},
		{"an empty list holds no file", false, `{"f":[]}`, `{}`, 0, false},
		{"empty places are no files", false, `{"f":["",null,"a"]}`, `{"f":"a"}`, 0, true},
		{"a file is left alone", false, `{"f":"a"}`, `{"f":"a"}`, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var obj, want map[string]any
			decodeJSON(t, tc.stored, &obj)
			decodeJSON(t, tc.want, &want)
			fields := []Field{{Name: "f", Type: TypeAsset, Multiple: tc.multiple}}
			var fits []AssetFit
			changed := FitAssets(fields, obj, "sections[1]", func(f AssetFit) { fits = append(fits, f) })
			if !reflect.DeepEqual(obj, want) {
				t.Errorf("got %v, want %v", obj, want)
			}
			if same := tc.stored == tc.want; changed == same {
				t.Errorf("changed = %t", changed)
			}
			if (len(fits) == 1) != tc.wantReport {
				t.Fatalf("reported %+v, want a report: %t", fits, tc.wantReport)
			}
			if tc.wantReport && (len(fits[0].Dropped) != tc.dropped || fits[0].Path != "sections[1].f") {
				t.Errorf("reported %+v, want %d dropped at sections[1].f", fits[0], tc.dropped)
			}
			if FitAssets(fields, obj, "", nil) {
				t.Error("a second pass changed it again")
			}
		})
	}
}

// Restoring an old version converts it to what the components ask for now: at
// the root, in blocks inside blocks, in items of a list, in a removed field.
func TestRegistryFitAssets(t *testing.T) {
	several := Field{Name: "covers", Type: TypeAsset, Multiple: true}
	one := Field{Name: "poster", Type: TypeAsset}
	gone := Field{Name: "old", Type: TypeAsset, Multiple: true, Removed: true}
	r := Build([]Component{
		{Name: "album", Kind: KindContentType, Fields: []Field{several, gone, {Name: "tracks", Type: TypeArray, Of: []Field{one}}}},
		{Name: "stage", Kind: KindNestable, Fields: []Field{one}},
	})
	a, b := uuid.NewString(), uuid.NewString()
	title := testfake.Album(0).Title
	body := `{"title":` + quoted(title) + `,"covers":"` + a + `","old":"` + b + `","poster":["x","y"],
		"tracks":[{"poster":["` + a + `","` + b + `"]}],
		"sections":[{"_type":"stage","poster":["` + b + `"],"inner":[{"_type":"stage","poster":["` + a + `","` + b + `"]}]},{"_type":"other","poster":["x"]}]}`
	want := `{"title":` + quoted(title) + `,"covers":["` + a + `"],"old":["` + b + `"],"poster":["x","y"],
		"tracks":[{"poster":"` + a + `"}],
		"sections":[{"_type":"stage","poster":"` + b + `","inner":[{"_type":"stage","poster":"` + a + `"}]},{"_type":"other","poster":["x"]}]}`
	got, err := r.FitAssets("album", json.RawMessage(body))
	if err != nil {
		t.Fatal(err)
	}
	var g, w any
	decodeJSON(t, string(got), &g)
	decodeJSON(t, want, &w)
	if !reflect.DeepEqual(g, w) {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	again, err := r.FitAssets("album", got)
	if err != nil || string(again) != string(got) {
		t.Errorf("a fitting body came back as %s, %v", again, err)
	}
	if _, err := r.FitAssets("album", json.RawMessage(`{`)); err == nil {
		t.Error("no error for a body that is not JSON")
	}
}

func TestGalleriesComparesOnlyTheShape(t *testing.T) {
	id := uuid.New()
	model := func(multiple bool, extra ...Field) []Component {
		return []Component{{ID: id, Name: "album", Fields: append(extra, Field{Name: "tracks", Type: TypeArray, Of: []Field{{Name: "art", Type: TypeAsset, Multiple: multiple}}})}}
	}
	if Galleries(model(true)) == Galleries(model(false)) {
		t.Error("a switched field, inside a list, went unseen")
	}
	if Galleries(model(true)) != Galleries(model(true, Field{Name: "note", Type: TypeString}, Field{Name: "mood", Type: TypeEnum, Multiple: true})) {
		t.Error("a field that is no gallery counted")
	}
}

func TestSwitchesAssets(t *testing.T) {
	asset := func(m bool) Field { return Field{Name: "f", Type: TypeAsset, Multiple: m} }
	list := func(m bool) Field { return Field{Name: "l", Type: TypeArray, Of: []Field{asset(m)}} }
	for name, tc := range map[string]struct {
		was, now Field
		want     bool
	}{
		"asset":          {asset(false), asset(true), true},
		"same":           {asset(true), asset(true), false},
		"in a list":      {list(true), list(false), true},
		"same in a list": {list(true), list(true), false},
		"another type":   {asset(false), Field{Name: "f", Type: TypeEnum, Multiple: true}, false},
		"choices":        {Field{Type: TypeEnum}, Field{Type: TypeEnum, Multiple: true}, false},
	} {
		if got := SwitchesAssets(tc.was, tc.now); got != tc.want {
			t.Errorf("%s = %t, want %t", name, got, tc.want)
		}
	}
}

func decodeJSON(t *testing.T, s string, v any) {
	t.Helper()
	if err := json.Unmarshal([]byte(s), v); err != nil {
		t.Fatalf("%s: %v", s, err)
	}
}

func quoted(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
