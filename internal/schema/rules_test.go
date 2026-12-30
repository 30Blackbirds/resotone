package schema

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

// fakeAsset is one file the fake lookups know.
type fakeAsset struct {
	kind   string
	hasAlt bool
}

// fakeLookups answers Lookups from two maps: document id -> type, asset id ->
// kind and alt.
type fakeLookups struct {
	docs   map[string]string
	assets map[string]fakeAsset
	lists  map[string][]string
}

func (l fakeLookups) ListHas(list, value string) bool {
	return containsString(l.lists[list], value)
}

func (l fakeLookups) Document(id string) (string, bool) {
	t, ok := l.docs[id]
	return t, ok
}

func (l fakeLookups) Asset(id string) (string, bool, bool) {
	a, ok := l.assets[id]
	return a.kind, a.hasAlt, ok
}

var testLookups = fakeLookups{
	docs: map[string]string{"p1": "page", "post1": "post"},
	assets: map[string]fakeAsset{
		"img":     {kind: AssetImages},
		"img-alt": {kind: AssetImages, hasAlt: true},
		"vid":     {kind: AssetVideos},
		"pdf":     {kind: AssetDocuments},
		"song":    {kind: AssetAudio},
	},
}

func intp(n int) *int           { return &n }
func floatp(n float64) *float64 { return &n }

// rulesOf returns "path rule" for every problem, in order.
func rulesOf(ps []Problem) []string {
	out := make([]string, 0, len(ps))
	for _, p := range ps {
		out = append(out, p.Path+" "+p.Rule)
	}
	return out
}

func mustJSON(t *testing.T, s string) any {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		t.Fatalf("bad test JSON %s: %v", s, err)
	}
	return v
}

var copenhagen, newYork = zone("Europe/Copenhagen"), zone("America/New_York")

func zone(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}

func TestCheckValueRules(t *testing.T) {
	text := Field{Name: "t", Type: TypeString, MinLength: intp(2), MaxLength: intp(3)}
	num := Field{Name: "n", Type: TypeNumber, Min: floatp(1), Max: floatp(10), Integer: true}
	date := Field{Name: "d", Type: TypeDate, Earliest: "2026-01-01", Latest: "2026-12-31"}
	enum := Field{Name: "e", Type: TypeEnum, Options: []string{"red", "green"}}
	multi := Field{Name: "e", Type: TypeEnum, Options: []string{"red", "green"}, Multiple: true}
	imgs := Field{Name: "a", Type: TypeAsset, AssetKinds: []string{AssetImages}}
	altField := Field{Name: "a", Type: TypeAsset, RequireAlt: true}
	gallery := Field{Name: "a", Type: TypeAsset, Multiple: true, RequireAlt: true}
	link := Field{Name: "l", Type: TypeLink}
	allLinks := Field{Name: "l", Type: TypeLink, LinkKinds: []string{LinkPage, LinkURL, LinkEmail, LinkAsset}, NewTab: true}
	ref := Field{Name: "r", Type: TypeReference, Refs: []string{"page"}}
	legacyRef := Field{Name: "r", Type: TypeReference, Ref: "post"}
	anyRef := Field{Name: "r", Type: TypeReference}
	yt := "https://www.youtube.com/watch?v=dQw4w9WgXcQ"
	embedYT := Field{Name: "m", Type: TypeMediaEmbed, Sites: []string{" YouTube.com "}}
	embedVimeo := Field{Name: "m", Type: TypeMediaEmbed, Sites: []string{"vimeo.com"}}
	embedAny := Field{Name: "m", Type: TypeMediaEmbed}

	tests := []struct {
		name string
		f    Field
		v    string // JSON
		opt  RuleOptions
		want []string
	}{
		// text: lengths in characters, pattern, email format
		{"text ok", text, `"ab"`, RuleOptions{}, nil},
		{"text too short", text, `"a"`, RuleOptions{}, []string{"t minLength"}},
		{"text too long", text, `"abcd"`, RuleOptions{}, []string{"t maxLength"}},
		{"text counts runes not bytes", text, `"æøå"`, RuleOptions{}, nil},
		{"pattern mismatch", Field{Name: "t", Type: TypeString, Pattern: `[a-z]+`}, `"ABC"`, RuleOptions{}, []string{"t pattern"}},
		{"pattern is anchored", Field{Name: "t", Type: TypeString, Pattern: `[a-z]+`}, `"abc1"`, RuleOptions{}, []string{"t pattern"}},
		{"pattern match", Field{Name: "t", Type: TypeText, Pattern: `[a-z]+`}, `"abc"`, RuleOptions{}, nil},
		{"broken pattern is not a document problem", Field{Name: "t", Type: TypeString, Pattern: `(`}, `"x"`, RuleOptions{}, nil},
		{"email ok", Field{Name: "t", Type: TypeString, Format: "email"}, `"a@b.dk"`, RuleOptions{}, nil},
		{"email bad", Field{Name: "t", Type: TypeString, Format: "email"}, `"nope"`, RuleOptions{}, []string{"t format"}},
		{"text of wrong shape skipped", text, `5`, RuleOptions{}, nil},

		// number
		{"number ok", num, `5`, RuleOptions{}, nil},
		{"number below", num, `0`, RuleOptions{}, []string{"n min"}},
		{"number above", num, `11`, RuleOptions{}, []string{"n max"}},
		{"number not whole", num, `2.5`, RuleOptions{}, []string{"n integer"}},
		{"number of wrong shape skipped", num, `"5"`, RuleOptions{}, nil},

		// date
		{"date ok", date, `"2026-06-01"`, RuleOptions{}, nil},
		{"date before earliest", date, `"2025-12-31"`, RuleOptions{}, []string{"d earliest"}},
		{"date after latest", date, `"2027-01-01"`, RuleOptions{}, []string{"d latest"}},
		// Without a time zone of the project a day is a day in UTC.
		{"no time zone: the UTC day", date, `"2026-01-01T01:00:00+02:00"`, RuleOptions{}, []string{"d earliest"}},
		{"the project's day is the first one", date, `"2025-12-31T23:00:00Z"`, RuleOptions{Zone: copenhagen}, nil},
		{"the project's day is the one before", date, `"2025-12-31T22:59:00Z"`, RuleOptions{Zone: copenhagen}, []string{"d earliest"}},
		{"the project's day is the last one", date, `"2026-12-31T22:59:00Z"`, RuleOptions{Zone: copenhagen}, nil},
		{"the project's day is the one after", date, `"2026-12-31T23:00:00Z"`, RuleOptions{Zone: copenhagen}, []string{"d latest"}},
		{"another project's day", date, `"2027-01-01T04:59:00Z"`, RuleOptions{Zone: newYork}, nil},
		{"in summer the day starts an hour earlier", Field{Name: "d", Type: TypeDate, Earliest: "2026-06-01"}, `"2026-05-31T22:00:00Z"`, RuleOptions{Zone: copenhagen}, nil},
		{"a date without a time is that day everywhere", date, `"2026-01-01"`, RuleOptions{Zone: newYork}, nil},
		{"timestamp inside range", Field{Name: "d", Type: TypeDateTime, Earliest: "2026-01-01"}, `"2026-01-01T09:30:00Z"`, RuleOptions{}, nil},
		{"unreadable date skipped", date, `"someday"`, RuleOptions{}, nil},
		{"unreadable range setting ignored", Field{Name: "d", Type: TypeDate, Earliest: "soon"}, `"1999-01-01"`, RuleOptions{}, nil},

		// enum
		{"choice ok", enum, `"red"`, RuleOptions{}, nil},
		{"choice not an option", enum, `"blue"`, RuleOptions{}, []string{"e choice"}},
		{"choices ok", multi, `["red","green"]`, RuleOptions{}, nil},
		{"choices repeat and unknown", multi, `["red","red","blue",3]`, RuleOptions{}, []string{"e choice", "e choice"}},

		// asset
		{"asset without lookups skipped", imgs, `"vid"`, RuleOptions{}, nil},
		{"asset gone", imgs, `"missing"`, RuleOptions{Lookups: testLookups}, []string{"a reference"}},
		{"asset wrong kind", imgs, `"vid"`, RuleOptions{Lookups: testLookups}, []string{"a assetKind"}},
		{"asset right kind", imgs, `"img"`, RuleOptions{Lookups: testLookups}, nil},
		{"asset empty id skipped", imgs, `{"asset":""}`, RuleOptions{Lookups: testLookups}, nil},
		{"image needs alt (field)", altField, `"img"`, RuleOptions{Lookups: testLookups}, []string{"a alt"}},
		{"image needs alt (project)", Field{Name: "a", Type: TypeAsset}, `"img"`, RuleOptions{Lookups: testLookups, ProjectRequiresAlt: true}, []string{"a alt"}},
		{"no alt rule", Field{Name: "a", Type: TypeAsset}, `"img"`, RuleOptions{Lookups: testLookups}, nil},
		{"alt from the file", altField, `"img-alt"`, RuleOptions{Lookups: testLookups}, nil},
		{"alt on the field", altField, `{"asset":"img","alt":"A cat"}`, RuleOptions{Lookups: testLookups}, nil},
		{"blank alt on the field", altField, `{"asset":"img","alt":"  "}`, RuleOptions{Lookups: testLookups}, []string{"a alt"}},
		{"translated alt on the field", altField, `{"asset":"img","alt":{"da":"En kat"}}`, RuleOptions{Lookups: testLookups}, nil},
		{"empty translated alt", altField, `{"asset":"img","alt":{}}`, RuleOptions{Lookups: testLookups}, []string{"a alt"}},
		{"alt applies to images only", altField, `"pdf"`, RuleOptions{Lookups: testLookups}, nil},
		{"gallery checks each item", gallery, `["img-alt","img","missing"]`, RuleOptions{Lookups: testLookups}, []string{"a[1] alt", "a[2] reference"}},

		// link
		{"link default kinds allow page", link, `{"kind":"page","target":"p1"}`, RuleOptions{Lookups: testLookups}, nil},
		{"link default kinds refuse email", link, `{"kind":"email","target":"a@b.dk"}`, RuleOptions{}, []string{"l linkKind"}},
		{"link empty target", link, `{"kind":"url","target":" "}`, RuleOptions{}, nil},
		{"link required empty target", Field{Name: "l", Type: TypeLink, Required: true}, `{"kind":"url","target":""}`, RuleOptions{}, []string{"l required"}},
		{"link new tab not allowed", link, `{"kind":"url","target":"https://x.dk","newTab":true}`, RuleOptions{}, []string{"l linkTarget"}},
		{"link new tab allowed", allLinks, `{"kind":"url","target":"https://x.dk","newTab":true}`, RuleOptions{}, nil},
		{"link bad url", link, `{"kind":"url","target":"ftp://x.dk"}`, RuleOptions{}, []string{"l linkTarget"}},
		{"link bad email", allLinks, `{"kind":"email","target":"nope"}`, RuleOptions{}, []string{"l linkTarget"}},
		{"link good email", allLinks, `{"kind":"email","target":"a@b.dk"}`, RuleOptions{}, nil},
		{"link dead page", link, `{"kind":"page","target":"gone"}`, RuleOptions{Lookups: testLookups}, []string{"l linkTarget"}},
		{"link page without lookups", link, `{"kind":"page","target":"gone"}`, RuleOptions{}, nil},
		{"link dead file", allLinks, `{"kind":"asset","target":"gone"}`, RuleOptions{Lookups: testLookups}, []string{"l linkTarget"}},
		{"link live file", allLinks, `{"kind":"asset","target":"pdf"}`, RuleOptions{Lookups: testLookups}, nil},
		{"link file without lookups", allLinks, `{"kind":"asset","target":"gone"}`, RuleOptions{}, nil},
		{"link of wrong shape skipped", link, `"https://x.dk"`, RuleOptions{}, nil},

		// reference
		{"reference ok", ref, `"p1"`, RuleOptions{Lookups: testLookups}, nil},
		{"reference gone", ref, `"nope"`, RuleOptions{Lookups: testLookups}, []string{"r reference"}},
		{"reference wrong type (refs)", ref, `"post1"`, RuleOptions{Lookups: testLookups}, []string{"r reference"}},
		{"reference wrong type (ref)", legacyRef, `"p1"`, RuleOptions{Lookups: testLookups}, []string{"r reference"}},
		{"reference any type", anyRef, `"post1"`, RuleOptions{Lookups: testLookups}, nil},
		{"reference without lookups", ref, `"nope"`, RuleOptions{}, nil},
		{"reference of wrong shape", ref, `5`, RuleOptions{Lookups: testLookups}, nil},

		// mediaEmbed sites
		{"embed site allowed incl. subdomain, any case", embedYT, `"` + yt + `"`, RuleOptions{}, nil},
		{"embed site not allowed", embedVimeo, `"` + yt + `"`, RuleOptions{}, []string{"m site"}},
		{"embed stored object", embedVimeo, `{"url":"` + yt + `"}`, RuleOptions{}, []string{"m site"}},
		{"embed no site list", embedAny, `"` + yt + `"`, RuleOptions{}, nil},
		{"embed unreadable skipped", embedVimeo, `"not a url"`, RuleOptions{}, nil},

		// types without rules
		{"boolean has no rules", Field{Name: "b", Type: TypeBoolean}, `false`, RuleOptions{}, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := rulesOf(CheckValue(Empty(), tc.f, mustJSON(t, tc.v), tc.opt))
			if len(got) == 0 {
				got = nil
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestProblemMessageNamesField(t *testing.T) {
	ps := CheckValue(Empty(), Field{Name: "title", Type: TypeString, MaxLength: intp(2)}, "abc", RuleOptions{})
	if len(ps) != 1 {
		t.Fatalf("got %v", ps)
	}
	p := ps[0]
	if p.Field != "title" || p.Path != "title" || p.Message != "title is longer than 2 characters" {
		t.Fatalf("problem = %+v", p)
	}
}

func TestSiteAllowed(t *testing.T) {
	tests := []struct {
		host string
		want bool
	}{
		{"youtube.com", true},
		{"www.youtube.com", true},
		{"WWW.YouTube.com.", true},
		{"notyoutube.com", false},
		{"youtube.com.evil.example", false},
		{"", false},
	}
	for _, tc := range tests {
		if got := siteAllowed([]string{" YouTube.com "}, tc.host); got != tc.want {
			t.Errorf("siteAllowed(%q) = %v, want %v", tc.host, got, tc.want)
		}
	}
}

func TestLinkKindsAndRefsOf(t *testing.T) {
	if got := LinkKindsOf(Field{}); !reflect.DeepEqual(got, []string{LinkPage, LinkURL}) {
		t.Errorf("default link kinds = %v", got)
	}
	if got := LinkKindsOf(Field{LinkKinds: []string{LinkEmail}}); !reflect.DeepEqual(got, []string{LinkEmail}) {
		t.Errorf("set link kinds = %v", got)
	}
	if got := RefsOf(Field{}); got != nil {
		t.Errorf("no refs = %v", got)
	}
	if got := RefsOf(Field{Ref: "post"}); !reflect.DeepEqual(got, []string{"post"}) {
		t.Errorf("ref = %v", got)
	}
	if got := RefsOf(Field{Ref: "post", Refs: []string{"page", "post"}}); !reflect.DeepEqual(got, []string{"page", "post"}) {
		t.Errorf("refs win over ref = %v", got)
	}
}

// rulesModel is a small project: a page with every kind of nesting.
func rulesModel() *Registry {
	return Build([]Component{
		{Name: "page", Kind: KindContentType, Fields: []Field{
			{Name: "title", Type: TypeString, I18n: true, Required: true, MaxLength: intp(5)},
			{Name: "published", Type: TypeBoolean, Required: true},
			{Name: "count", Type: TypeNumber, Required: true},
			{Name: "tags", Type: TypeEnum, Multiple: true, Options: []string{"a"}, Required: true},
			{Name: "hero", Type: TypeComponent, Component: "hero"},
			{Name: "body", Type: TypeBlocks, Allow: []string{"hero", "quote"}, MaxItems: intp(2)},
			{Name: "rows", Type: TypeArray, Of: []Field{{Name: "label", Type: TypeString, Required: true}}},
		}},
		{Name: "hero", Kind: KindNestable, Fields: []Field{
			{Name: "heading", Type: TypeString, Required: true},
		}},
		{Name: "quote", Kind: KindNestable, Fields: []Field{
			{Name: "text", Type: TypeString, MaxLength: intp(3)},
		}},
		{Name: "banner", Kind: KindNestable},
	})
}

func TestCheckRulesDocument(t *testing.T) {
	r := rulesModel()
	tests := []struct {
		name string
		body string
		opt  RuleOptions
		want []string
	}{
		{
			name: "everything missing: required fields and the empty component",
			body: `{}`,
			want: []string{"title required", "published required", "count required", "tags required", "hero.heading required"},
		},
		{
			name: "filled in: false and 0 count as answers",
			body: `{"title":{"da":"Hej"},"published":false,"count":0,"tags":["a"],"hero":{"_type":"hero","heading":"H"}}`,
		},
		{
			name: "translated required field: the default language must be filled in",
			body: `{"title":{"en":"Hi","da":" "},"published":true,"count":1,"tags":["a"],"hero":{"_type":"hero","heading":"H"}}`,
			opt:  RuleOptions{DefaultLocale: "da"},
			want: []string{"title required"},
		},
		{
			name: "translated required field: any language without a default",
			body: `{"title":{"en":"Hi","da":""},"published":true,"count":1,"tags":["a"],"hero":{"_type":"hero","heading":"H"}}`,
		},
		{
			name: "translated required field: no language filled in",
			body: `{"title":{"en":"","da":" "},"published":true,"count":1,"tags":["a"],"hero":{"_type":"hero","heading":"H"}}`,
			want: []string{"title required"},
		},
		{
			name: "translated value checked per language, in language order",
			body: `{"title":{"en":"Hello there","da":"Goddag med dig","de":""},"published":true,"count":1,"tags":["a"],"hero":{"_type":"hero","heading":"H"}}`,
			want: []string{"title.da maxLength", "title.en maxLength"},
		},
		{
			name: "component of the wrong type",
			body: `{"title":{"da":"x"},"published":true,"count":1,"tags":["a"],"hero":{"_type":"quote"}}`,
			want: []string{"hero notAllowed"},
		},
		{
			name: "component unknown",
			body: `{"title":{"da":"x"},"published":true,"count":1,"tags":["a"],"hero":{"_type":"ghost"}}`,
			want: []string{"hero unknownComponent"},
		},
		{
			name: "blocks: counts, allowed, unknown, nested rules",
			body: `{"title":{"da":"x"},"published":true,"count":1,"tags":["a"],"hero":{"_type":"hero","heading":"H"},
				"body":[{"_type":"quote","text":"long"},"junk",{"_type":"banner"},{"_type":"ghost"},{"_type":"hero"}]}`,
			want: []string{
				"body maxItems",
				"body[0].text maxLength",
				"body[2] notAllowed",
				"body[3] unknownComponent",
				"body[4].heading required",
			},
		},
		{
			name: "blocks: an empty list is not filled in",
			body: `{"title":{"da":"x"},"published":true,"count":1,"tags":["a"],"hero":{"_type":"hero","heading":"H"},"body":[]}`,
			want: nil, // an empty list is "not filled in", and body is not required
		},
		{
			name: "array of objects: rules of each element",
			body: `{"title":{"da":"x"},"published":true,"count":1,"tags":["a"],"hero":{"_type":"hero","heading":"H"},
				"rows":[{"label":"ok"},{"label":""},"junk"]}`,
			want: []string{"rows[1].label required"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ps, err := CheckRules(r, "page", json.RawMessage(tc.body), tc.opt)
			if err != nil {
				t.Fatal(err)
			}
			got := rulesOf(ps)
			if len(got) == 0 {
				got = nil
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestCheckRulesMinItems(t *testing.T) {
	f := Field{Name: "body", Type: TypeBlocks, Allow: []string{"hero"}, MinItems: intp(2)}
	ps := CheckValue(rulesModel(), f, mustJSON(t, `[{"_type":"hero","heading":"H"}]`), RuleOptions{})
	if got := rulesOf(ps); !reflect.DeepEqual(got, []string{"body minItems"}) {
		t.Fatalf("got %v", got)
	}
	// Not a list: the shape check refuses it, the rules skip it.
	if ps := CheckValue(rulesModel(), f, "x", RuleOptions{}); len(ps) != 0 {
		t.Fatalf("got %v", ps)
	}
	cf := Field{Name: "hero", Type: TypeComponent, Component: "hero"}
	if ps := CheckValue(rulesModel(), cf, "x", RuleOptions{}); len(ps) != 0 {
		t.Fatalf("component of wrong shape: got %v", ps)
	}
}

func TestCheckRulesErrors(t *testing.T) {
	r := rulesModel()
	if _, err := CheckRules(r, "nope", json.RawMessage(`{}`), RuleOptions{}); !errors.Is(err, ErrUnknownType) {
		t.Errorf("unknown type: err = %v", err)
	}
	if _, err := CheckRules(r, "page", json.RawMessage(`[1]`), RuleOptions{}); !errors.Is(err, ErrInvalid) {
		t.Errorf("not an object: err = %v", err)
	}
}

// A component field that names its own component makes an endless chain of
// empty components; the depth limit stops the check.
func TestCheckRulesSelfNestingStops(t *testing.T) {
	r := Build([]Component{
		{Name: "doc", Kind: KindContentType, Fields: []Field{{Name: "node", Type: TypeComponent, Component: "node"}}},
		{Name: "node", Kind: KindNestable, Fields: []Field{
			{Name: "label", Type: TypeString, Required: true},
			{Name: "child", Type: TypeComponent, Component: "node"},
		}},
	})
	ps, err := CheckRules(r, "doc", json.RawMessage(`{}`), RuleOptions{})
	if err != nil {
		t.Fatal(err)
	}
	// The implied empty node is checked once: its own child is not implied
	// again, so the one problem can be met by filling in the label.
	if got := rulesOf(ps); !reflect.DeepEqual(got, []string{"node.label required"}) {
		t.Fatalf("problems = %v; want [node.label required]", got)
	}
	ps, err = CheckRules(r, "doc", json.RawMessage(`{"node":{"_type":"node","label":"x"}}`), RuleOptions{})
	if err != nil || len(ps) != 0 {
		t.Fatalf("filled in = %v, %v; want none", rulesOf(ps), err)
	}
}

// A blocks field with a fewest count is short when it is empty or missing,
// required or not.
func TestCheckRulesMinItemsOnEmptyList(t *testing.T) {
	r := Build([]Component{
		{Name: "doc", Kind: KindContentType, Fields: []Field{
			{Name: "body", Type: TypeBlocks, Allow: []string{"x"}, MinItems: intp(1)},
			{Name: "free", Type: TypeBlocks, Allow: []string{"x"}, MinItems: intp(0)},
		}},
		{Name: "x", Kind: KindNestable},
	})
	for _, body := range []string{`{}`, `{"body":[]}`} {
		ps, err := CheckRules(r, "doc", json.RawMessage(body), RuleOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if got := rulesOf(ps); !reflect.DeepEqual(got, []string{"body minItems"}) {
			t.Errorf("%s: problems = %v; want [body minItems]", body, got)
		}
	}
	ps, _ := CheckRules(r, "doc", json.RawMessage(`{"body":[{"_type":"x"}]}`), RuleOptions{})
	if len(ps) != 0 {
		t.Errorf("one block = %v; want none", rulesOf(ps))
	}
}

func TestRichTextFormatting(t *testing.T) {
	plain := Field{Name: "body", Type: TypeRichText, Formatting: []string{}}
	tests := []struct {
		name string
		v    string
		want []string // formats reported, in richFormats order
	}{
		{"structured", `[
			{"_type":"block","style":"h3","children":[{"text":"x","marks":["strong"]}]},
			{"style":"blockquote","listItem":"bullet","markDefs":[{"_type":"link","href":"x"},"junk"],"children":["junk",{"marks":["code"]}]},
			{"_type":"image"},
			{"_type":"callout"},
			"junk"
		]`, []string{"headings", "bold and italic", "links", "lists", "quotes", "images", "components inside text"}},
		{"inside a paragraph", `[{"_type":"block","children":[{"_type":"image"},{"_type":"vinyl"},{"_type":"span","text":"x"}]}]`, []string{"images", "components inside text"}},
		{"structured plain", `[{"_type":"block","style":"normal","children":[{"text":"x"}]}]`, nil},
		{"other shape", `5`, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var got []string
			for _, p := range CheckValue(Empty(), plain, mustJSON(t, tc.v), RuleOptions{}) {
				if p.Rule != "formatting" {
					t.Fatalf("unexpected rule %v", p)
				}
				got = append(got, strings.TrimSuffix(strings.TrimPrefix(p.Message, "body uses "), ", which is not allowed here"))
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
	// Allowed formatting is not reported; no setting allows everything.
	allowed := Field{Name: "body", Type: TypeRichText, Formatting: []string{FormatHeadings}}
	if ps := CheckValue(Empty(), allowed, convertText("<h2>x</h2>", true), RuleOptions{}); len(ps) != 0 {
		t.Errorf("allowed heading reported: %v", ps)
	}
	unset := Field{Name: "body", Type: TypeRichText}
	if ps := CheckValue(Empty(), unset, convertText("<h2>x</h2><blockquote>y</blockquote>", true), RuleOptions{}); len(ps) != 0 {
		t.Errorf("unset formatting reported: %v", ps)
	}
}

// US-R228: a field for several files says how many are missing or too many.
func TestCheckRulesFileCount(t *testing.T) {
	photos := func(fewest, most *int) Field {
		return Field{Name: "photos", Type: TypeAsset, Multiple: true, MinItems: fewest, MaxItems: most}
	}
	one := photos(intp(2), intp(0))
	one.Multiple = false
	required := photos(intp(2), nil)
	required.Required = true
	draft := RuleOptions{SkipRequired: true}
	tests := map[string]struct {
		f    Field
		body string
		opt  RuleOptions
		want string
	}{
		"too few":                  {photos(intp(3), nil), `{"photos":["a"]}`, RuleOptions{}, "minItems photos needs more files: 2 missing (at least 3)"},
		"none, not required":       {photos(intp(1), nil), `{}`, RuleOptions{}, "minItems photos needs more files: 1 missing (at least 1)"},
		"an empty list":            {photos(intp(1), nil), `{"photos":[]}`, RuleOptions{}, "minItems photos needs more files: 1 missing (at least 1)"},
		"none, required":           {required, `{}`, RuleOptions{}, "required photos is required"},
		"too many":                 {photos(nil, intp(1)), `{"photos":["a","b",{"asset":"c"}]}`, RuleOptions{}, "maxItems photos has too many files: 2 over (at most 1)"},
		"a place without a file":   {photos(intp(2), intp(2)), `{"photos":["a","",{"asset":"b"},{"alt":"x"}]}`, RuleOptions{}, ""},
		"one file from before":     {photos(intp(2), nil), `{"photos":"a"}`, RuleOptions{}, "minItems photos needs more files: 1 missing (at least 2)"},
		"no numbers":               {photos(nil, nil), `{"photos":["a","b"]}`, RuleOptions{}, ""},
		"while typing, none yet":   {photos(intp(1), nil), `{}`, draft, ""},
		"while typing, too many":   {photos(nil, intp(1)), `{"photos":["a","b"]}`, draft, "maxItems photos has too many files: 1 over (at most 1)"},
		"one file: no rule":        {one, `{"photos":"a"}`, RuleOptions{}, ""},
		"numbers nothing can meet": {photos(intp(3), intp(1)), `{"photos":["a","b"]}`, RuleOptions{}, ""},
		"a most below zero":        {photos(nil, intp(-1)), `{"photos":["a"]}`, RuleOptions{}, ""},
		"a fewest below zero":      {photos(intp(-1), nil), `{}`, RuleOptions{}, ""},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			r := Build([]Component{{Name: "album", Kind: KindContentType, Fields: []Field{tc.f}}})
			ps, err := CheckRules(r, "album", json.RawMessage(tc.body), tc.opt)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, p := range ps {
				got = append(got, p.Rule+" "+p.Message)
			}
			if s := strings.Join(got, "; "); s != tc.want {
				t.Errorf("problems = %q, want %q", s, tc.want)
			}
		})
	}
}
