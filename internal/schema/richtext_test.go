package schema

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/testfake"
)

const page = "11111111-1111-4111-8111-111111111111"

// textModel has rich text in every place a value can be.
func textModel() *Registry {
	return Build([]Component{
		{Name: "album", Kind: KindContentType, Fields: []Field{
			{Name: "intro", Type: TypeRichText},
			{Name: "words", Type: TypeRichText, I18n: true},
			{Name: "tracks", Type: TypeArray, Of: []Field{{Name: "note", Type: TypeRichText}}},
			{Name: "lead", Type: TypeComponent, Component: "quote"},
			{Name: "body", Type: TypeBlocks, Allow: []string{"quote", "rich_text", "box"}},
			{Name: "old", Type: TypeRichText, Removed: true},
			{Name: "title", Type: TypeString},
		}},
		{Name: "quote", Kind: KindNestable, Fields: []Field{{Name: "text", Type: TypeRichText}}},
		{Name: "secret", Kind: KindNestable, Fields: []Field{{Name: "text", Type: TypeRichText}}},
		{Name: "box", Kind: KindNestable, Fields: []Field{{Name: "inside", Type: TypeBlocks, Allow: []string{"quote"}}}},
		{Name: "rich_text", Kind: KindNestable, Fields: []Field{{Name: "value", Type: TypeRichText, I18n: true}, {Name: "format", Type: TypeString}}},
	})
}

func pt(children string, more ...string) string {
	return fmt.Sprintf(`[{"_type":"block","children":[%s]%s}]`, children, strings.Join(more, ""))
}

func decode(t *testing.T, raw json.RawMessage) map[string]any {
	t.Helper()
	var v map[string]any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

// Everywhere a text can be, a save takes Portable Text only and says so.
func TestRichTextIsPortableTextEverywhere(t *testing.T) {
	r, good := textModel(), pt(`{"_type":"span","text":"x"}`)
	for name, body := range map[string]string{
		"outside components":         `{"intro":%s}`,
		"per language":               `{"words":{"da":%s}}`,
		"in a list":                  `{"tracks":[{"note":%s}]}`,
		"in a component field":       `{"lead":{"_type":"quote","text":%s}}`,
		"in a component":             `{"body":[{"_type":"quote","text":%s}]}`,
		"in a component in one":      `{"body":[{"_type":"box","inside":[{"_type":"quote","text":%s}]}]}`,
		"in rich_text":               `{"body":[{"_type":"rich_text","value":{"da":%s}}]}`,
		"in a component not allowed": `{"body":[{"_type":"secret","text":%s}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			save := func(v string) (json.RawMessage, error) {
				raw := json.RawMessage(fmt.Sprintf(body, v))
				if err := ValidateDocument(r, "album", raw); err != nil {
					return nil, err
				}
				return NormalizeDocument(r, "album", raw)
			}
			out, err := save(good)
			if err != nil {
				t.Fatalf("Portable Text refused: %v", err)
			}
			if n := strings.Count(string(out), `"_key"`); n < 2 {
				t.Errorf("a block and its span got %d keys: %s", n, out)
			}
			for _, bad := range []string{`"<p>x</p>"`, `"x"`, `5`, `true`, `{"type":"doc"}`, `["x"]`, `[{"children":[]}]`} {
				_, err := save(bad)
				if !IsRichText(err) || !errors.Is(err, ErrInvalid) {
					t.Errorf("%s: err = %v, want ErrRichText", bad, err)
				}
			}
			if _, err := save(`"<p>x</p>"`); err == nil || !strings.Contains(err.Error(), "must be Portable Text, an array of blocks") {
				t.Errorf("the error does not say what is expected: %v", err)
			}
		})
	}
}

func TestRichTextShape(t *testing.T) {
	r := textModel()
	link := func(def string) string {
		return pt(`{"_type":"span","text":"x","marks":["l"]}`, `,"markDefs":[`+def+`]`)
	}
	deep := strings.Repeat(`{"a":`, maxRichDepth) + "1" + strings.Repeat("}", maxRichDepth)
	for _, c := range []struct {
		name, v, bad string // bad: part of the error, "" when it is taken
	}{
		{"empty", `[]`, ""},
		{"styles, lists and marks of other tools", pt(`{"_type":"span","text":"x","marks":["glow"]}`, `,"style":"lead","listItem":"checkbox","level":3`), ""},
		{"an object it does not know", `[{"_type":"vinyl","side":"A","rpm":45}]`, ""},
		{"a link to a page", link(`{"_type":"link","_key":"l","kind":"page","target":"` + page + `","newTab":true}`), ""},
		{"a link to an address", link(`{"_type":"link","_key":"l","kind":"url","target":"https://example.com/a?b=c#d"}`), ""},
		{"a link to a mail address", link(`{"_type":"link","_key":"l","kind":"url","target":"mailto:mail@example.com"}`), ""},
		{"a link with an href", link(`{"_type":"link","_key":"l","href":"https://example.com"}`), ""},
		{"no children", `[{"_type":"block"}]`, "children must be an array"},
		{"children that are not spans", `[{"_type":"block","children":["x"]}]`, "children[0] must be an object"},
		{"a span without text", pt(`{"_type":"span"}`), "text must be a string"},
		{"marks that are not strings", pt(`{"_type":"span","text":"x","marks":[{}]}`), "marks must be an array of strings"},
		{"marks that are no list", pt(`{"_type":"span","text":"x","marks":"strong"}`), "marks must be an array of strings"},
		{"a style that is no string", pt(``, `,"style":2`), "style must be a string"},
		{"a level of zero", pt(``, `,"level":0`), "level must be a whole number"},
		{"a level too deep", pt(``, `,"level":33`), "level must be a whole number"},
		{"markDefs that are no list", pt(``, `,"markDefs":{}`), "markDefs must be an array"},
		{"a definition without a key", link(`{"_type":"link","kind":"url","target":"https://example.com"}`), "no _key"},
		{"the same key twice", `[{"_type":"block","_key":"a","children":[]},{"_type":"block","_key":"a","children":[]}]`, "_key"},
		{"nested very deep", `[{"_type":"x","v":` + deep + `}]`, "nests deeper than 32 levels"},
		{"a link to nothing", link(`{"_type":"link","_key":"l"}`), "needs kind and target"},
		{"a link of an unknown kind", link(`{"_type":"link","_key":"l","kind":"script","target":"x"}`), "kind"},
		{"a page that is no id", link(`{"_type":"link","_key":"l","kind":"page"}`), "target"},
		{"javascript", link(`{"_type":"link","_key":"l","kind":"url","target":"javascript:alert(1)"}`), "must start with"},
		{"javascript in an href", link(`{"_type":"link","_key":"l","href":"JaVaScRiPt:alert(1)"}`), "an address starts with"},
		{"javascript beside a safe target", link(`{"_type":"link","_key":"l","kind":"url","target":"https://example.com","href":"javascript:alert(1)"}`), "not allowed"},
		{"a scheme behind white space", link(`{"_type":"link","_key":"l","kind":"url","target":" javascript:alert(1)"}`), "must start with"},
		{"data", link(`{"_type":"link","_key":"l","kind":"url","target":"data:text/html,x"}`), "must start with"},
		{"another tool's mark", link(`{"_type":"promo","_key":"l","to":{"url":"java\tscript:alert(1)"}}`), "not allowed"},
		{"another tool's object", `[{"_type":"embed","deep":[{"src":"vbscript:x"}]}]`, "not allowed"},
		{"another tool's object in a paragraph", pt(`{"_type":"button","href":"javascript:alert(1)"}`), "not allowed"},
		{"an href that is no string", `[{"_type":"button","href":["javascript:alert(1)"]}]`, "not allowed"},
		{"another tool's relative address", `[{"_type":"embed","url":"/a?b=c:d"}]`, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			err := ValidateDocument(r, "album", json.RawMessage(`{"intro":`+c.v+`}`))
			if c.bad == "" {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				return
			}
			if !IsRichText(err) || !strings.Contains(err.Error(), c.bad) {
				t.Fatalf("err = %v, want ErrRichText with %q", err, c.bad)
			}
		})
	}
}

func TestNormalizeKeepsKeysAndEverythingElse(t *testing.T) {
	const text = `[{"_type":"block","_key":"b","style":"lead","x":1,"markDefs":[],"children":[{"_type":"span","_key":"s","text":"x","marks":["glow"]}]},{"_type":"vinyl","_key":"v","side":"A"}]`
	out, err := NormalizeDocument(textModel(), "album", json.RawMessage(`{"intro":`+text+`}`))
	if err != nil {
		t.Fatal(err)
	}
	var want any
	_ = json.Unmarshal([]byte(text), &want)
	if got := decode(t, out)["intro"]; fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
}

// Whatever a document held before 5.0 reads as Portable Text, the same each
// time, and reading the answer again changes nothing.
func TestReadRichText(t *testing.T) {
	r, band := textModel(), testfake.Band(0).Name
	const already = `[{"_key":"k","_type":"block","children":[{"_key":"s","_type":"span","text":"kept"}]}]`
	raw := json.RawMessage(`{
		"title":"<p>not a text</p>",
		"intro":"<p>` + band + ` &amp; co</p>",
		"words":{"da":"<h2>en</h2>","en":null,"de":` + already + `},
		"tracks":[{"note":"<p>two</p>"}],
		"lead":{"_type":"quote","text":"<p>three</p>"},
		"old":"<p>four</p>",
		"body":[
			{"_type":"quote","_key":"q","text":"five\nsix"},
			{"_type":"box","inside":[{"_type":"quote","text":"<p>seven</p>"}]},
			{"_type":"rich_text","format":"html","value":{"da":"a &amp; b"}},
			{"_type":"rich_text","format":"portable_text","value":{"da":"a &amp; b"}},
			{"_type":"rich_text","format":"html","value":{"da":` + already + `}},
			{"_type":"secret","text":"<p>eight</p>"},
			{"_type":"gone","text":"<p>nine</p>"},
			{"_type":"quote","text":{"type":"doc"}}
		]}`)
	res, err := r.ReadRichText("album", raw)
	if err != nil {
		t.Fatal(err)
	}
	v := decode(t, res.Body)
	block := func(i int) map[string]any { return v["body"].([]any)[i].(map[string]any) }
	for _, c := range []struct {
		where string
		got   any
		want  string
	}{
		{"outside components", v["intro"], band + " & co"},
		{"a language", v["words"].(map[string]any)["da"], "en"},
		{"in a list", v["tracks"].([]any)[0].(map[string]any)["note"], "two"},
		{"in a component field", v["lead"].(map[string]any)["text"], "three"},
		{"in a removed field", v["old"], "four"},
		{"plain text", block(0)["text"], "five\nsix"},
		{"nested", block(1)["inside"].([]any)[0].(map[string]any)["text"], "seven"},
		{"said to be HTML", block(2)["value"].(map[string]any)["da"], "a & b"},
		{"said to be no HTML", block(3)["value"].(map[string]any)["da"], "a &amp; b"},
		{"in a component not allowed", block(5)["text"], "eight"},
	} {
		if s := PlainText(c.got); s != c.want {
			t.Errorf("%s: %q, want %q", c.where, s, c.want)
		}
	}
	if s, _ := json.Marshal(v["words"].(map[string]any)["de"]); string(s) != already {
		t.Errorf("Portable Text was changed: %s", s)
	}
	for _, i := range []int{2, 3, 4} {
		if block(i)["format"] != formatPortableText {
			t.Errorf("body[%d].format = %v", i, block(i)["format"])
		}
	}
	if v["title"] != "<p>not a text</p>" || block(6)["text"] != "<p>nine</p>" || block(0)["_key"] != "q" {
		t.Error("something that is no rich text was changed")
	}
	if len(res.Unreadable) != 1 || res.Unreadable[0] != "body[7].text" || fmt.Sprint(block(7)["text"]) != "map[type:doc]" {
		t.Errorf("unreadable = %v, %v; want body[7].text as it was", res.Unreadable, block(7)["text"])
	}

	again, err := r.ReadRichText("album", raw)
	if err != nil || string(again.Body) != string(res.Body) {
		t.Errorf("not the same twice (%v)", err)
	}
	twice, err := r.ReadRichText("album", res.Body)
	if err != nil || twice.Changed || len(twice.Converted) != 0 {
		t.Errorf("reading the answer changed it: %+v (%v)", twice.Converted, err)
	}
}

func TestReadRichTextLeavesWhatItCannotRead(t *testing.T) {
	r := textModel()
	if _, err := r.ReadRichText("album", json.RawMessage(`[1]`)); !errors.Is(err, ErrInvalid) {
		t.Errorf("no object: err = %v", err)
	}
	for _, c := range []struct{ typ, body string }{{"nope", `{"intro":"x"}`}, {"quote", `{"text":"x"}`}, {"album", ``}, {"album", `{"intro":[]}`}} {
		if res, err := r.ReadRichText(c.typ, json.RawMessage(c.body)); err != nil || res.Changed || string(res.Body) != c.body {
			t.Errorf("%s %s = %s, %v", c.typ, c.body, res.Body, err)
		}
	}
}

// What was stored before addresses were checked reads without them. The words
// of a link stay.
func TestReadRichTextDropsUnsafeAddresses(t *testing.T) {
	res, err := textModel().ReadRichText("album", json.RawMessage(`{"intro":[
		{"_type":"block","_key":"a","markDefs":[{"_type":"link","_key":"bad","href":"javascript:alert(1)"},{"_type":"link","_key":"ok","href":"https://example.com"}],
		 "children":[{"_type":"span","_key":"s","text":"one","marks":["strong","bad"]},{"_type":"span","_key":"t","text":"two","marks":["ok"]}]},
		{"_type":"embed","_key":"e","deep":{"url":"javascript:alert(1)","side":"A"}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	s := string(res.Body)
	if strings.Contains(s, "javascript") || strings.Contains(s, `"bad"`) || !res.Changed || len(res.Unreadable) != 0 {
		t.Errorf("read = %s (%+v)", s, res.Unreadable)
	}
	for _, kept := range []string{`"one"`, `"two"`, `"strong"`, "https://example.com", `"side":"A"`} {
		if !strings.Contains(s, kept) {
			t.Errorf("lost %s: %s", kept, s)
		}
	}
	if err := ValidateDocument(textModel(), "album", res.Body); err != nil {
		t.Errorf("a save would refuse it: %v", err)
	}
}

// A text that was emptied is a paragraph without words: not filled in. An
// image is something.
func TestEmptyRichTextIsNotFilledIn(t *testing.T) {
	r := Build([]Component{{Name: "album", Kind: KindContentType, Fields: []Field{{Name: "intro", Type: TypeRichText, Required: true}}}})
	for v, missing := range map[string]bool{
		`[]`:                              true,
		pt(``):                            true,
		pt(`{"_type":"span","text":" "}`): true,
		pt(`{"_type":"span","text":"x"}`): false,
		`[{"_type":"image","asset":"x"}]`: false,
	} {
		ps, err := CheckRules(r, "album", json.RawMessage(`{"intro":`+v+`}`), RuleOptions{})
		if err != nil {
			t.Fatal(err)
		}
		got := false
		for _, p := range ps {
			got = got || p.Rule == "required"
		}
		if got != missing {
			t.Errorf("%s: missing = %v, want %v", v, got, missing)
		}
	}
}

func TestRichTextRulesOfLinksAndImages(t *testing.T) {
	r := textModel()
	text := func(kind, target string) json.RawMessage {
		return json.RawMessage(`{"intro":` + pt(`{"_type":"span","text":"x","marks":["l"]}`, `,"markDefs":[{"_type":"link","_key":"l","kind":"`+kind+`","target":"`+target+`"}]`) + `}`)
	}
	opt := RuleOptions{Lookups: stubLookups{page: page}}
	for _, c := range []struct {
		name string
		body json.RawMessage
		rule string
	}{
		{"a page of the project", text("page", page), ""},
		{"a page that is gone, or another project's", text("page", uuid.NewString()), "link"},
		{"an address", text("url", "mailto:mail@example.com"), ""},
	} {
		ps, err := CheckRules(r, "album", c.body, opt)
		if err != nil {
			t.Fatal(err)
		}
		if (len(ps) > 0) != (c.rule != "") {
			t.Errorf("%s: %v", c.name, ps)
		}
	}
}

// A rich text's own parts are not components, also when a component has the
// name of one.
func TestVisitComponentsLeavesOutTheTextItself(t *testing.T) {
	var v any
	_ = json.Unmarshal([]byte(`{"body":[{"_type":"image"},{"_type":"block","n":1}],"intro":[
		{"_type":"block","children":[{"_type":"span"},{"_type":"image"},{"_type":"vinyl"}],"markDefs":[{"_type":"link"}]},
		{"_type":"image"},{"_type":"quote","inside":[{"_type":"image"}]}]}`), &v)
	var got []string
	VisitComponents(v, func(obj map[string]any, path string, isRoot bool) {
		if !isRoot {
			got = append(got, fmt.Sprint(path, " ", obj["_type"]))
		}
	})
	want := map[string]bool{"body[0] image": true, "body[1] block": true, "intro[0].children[2] vinyl": true, "intro[2] quote": true, "intro[2].inside[0] image": true}
	if len(got) != len(want) {
		t.Errorf("visited %v", got)
	}
	for _, g := range got {
		if !want[g] {
			t.Errorf("visited %s", g)
		}
	}
}

func TestDefaultOfARichText(t *testing.T) {
	r := Build([]Component{{Name: "album", Kind: KindContentType, Fields: []Field{
		{Name: "intro", Type: TypeRichText, Default: json.RawMessage(`"one\ntwo"`)},
		{Name: "outro", Type: TypeRichText, Default: json.RawMessage(`"<p>a <b>b</b></p>"`)},
	}}})
	v := decode(t, ApplyDefaults(r, "album", json.RawMessage(`{}`)))
	if s := PlainText(v["intro"]); s != "one\ntwo" {
		t.Errorf("intro = %q", s)
	}
	if s := PlainText(v["outro"]); s != "a b" {
		t.Errorf("outro = %q", s)
	}
}
