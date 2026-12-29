package schema

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/testfake"
)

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

// said is what a person is shown of some parts, in short.
func said(parts []Part) string {
	var out []string
	for _, p := range parts {
		s := p.Kind
		for _, more := range []string{p.Locale, p.Text, p.ID} {
			if more != "" {
				s += ":" + more
			}
		}
		out = append(out, s)
	}
	return strings.Join(out, "|")
}

const (
	pageID = "7d9f3a52-6f0e-4a52-9a53-0b6a5f9a1c01"
	fileID = "7d9f3a52-6f0e-4a52-9a53-0b6a5f9a1c02"
	video  = "https://www.youtube.com/watch?v=dQw4w9WgXcQ"
)

// pairModel has the components the fields of the table name.
func pairModel() *Registry {
	return Build([]Component{
		{Name: "stage", Kind: KindNestable, Fields: []Field{{Name: "n", Type: TypeNumber}}},
		{Name: "quote", Kind: KindNestable},
		{Name: "page", Kind: KindContentType},
	})
}

// pairFields is one field of each type, as the table converts from and to.
func pairFields() map[FieldType]Field {
	return map[FieldType]Field{
		TypeString: {}, TypeText: {}, TypeRichText: {}, TypeNumber: {}, TypeBoolean: {}, TypeDate: {}, TypeDateTime: {}, TypeURL: {},
		TypeEnum: {Options: []string{"rock", "1991"}}, TypeLink: {}, TypeMediaEmbed: {}, TypeAsset: {}, TypeReference: {Ref: "page"},
		TypeBlocks: {Allow: []string{"stage"}}, TypeComponent: {Component: "stage"}, TypeNavigation: {}, TypeArray: {Of: []Field{{Name: "x", Type: TypeString}}},
	}
}

// Every pair of types, with every value that makes a difference. The empty
// result is a value that does not follow; lost is what is said to go. A pair
// that is not listed loses every value of its type (D1).
func TestConvertEveryPair(t *testing.T) {
	words := testfake.Album(0).Title
	para := func(s string) string {
		return `{"_type":"block","_key":"b0","style":"normal","markDefs":[],"children":[{"_type":"span","_key":"b0s0","text":` + quoted(s) + `,"marks":[]}]}`
	}
	type result struct{ value, want, lost string }
	samples := map[FieldType][]string{
		TypeString: {quoted(words), `"1991"`}, TypeText: {quoted(words), `"1991"`}, TypeRichText: {`[` + para(words) + `]`}, TypeNumber: {`1991`, `2.5`},
		TypeBoolean: {`true`, `false`}, TypeDate: {`"1991-08-12"`}, TypeDateTime: {`"1991-08-12T20:00:00Z"`}, TypeURL: {`"https://example.com"`},
		TypeEnum: {`"rock"`}, TypeLink: {`{"kind":"url","target":"https://example.com"}`}, TypeMediaEmbed: {`{"provider":"youtube","id":"dQw4w9WgXcQ","url":"` + video + `"}`},
		TypeAsset: {`"` + fileID + `"`}, TypeReference: {`"` + pageID + `"`}, TypeBlocks: {`[{"_type":"stage","_key":"k","n":1}]`},
		TypeComponent: {`{"_type":"stage","n":1}`}, TypeNavigation: {`[{"label":"x"}]`}, TypeArray: {`[{"x":"a"}]`},
	}
	text := map[FieldType][]result{
		TypeString:   {{quoted(words), quoted(words), ""}},
		TypeRichText: {{quoted(words), `[` + para(words) + `]`, ""}, {`"<b>x</b>"`, `[` + para("<b>x</b>") + `]`, ""}},
		TypeNumber: {
			{`"1991"`, `1991`, ""},
			{`" -2.50 "`, `-2.5`, ""},
			{`"0"`, `0`, ""},
			{`"0045"`, ``, "text:0045"},
			{`"1e3"`, ``, "text:1e3"},
			{`"0x10"`, ``, "text:0x10"},
			{`"NaN"`, ``, "text:NaN"},
			{`"12345678901234567890"`, ``, "text:12345678901234567890"},
			{`"ca. 1991"`, ``, "text:ca. 1991"},
			{`"1,5"`, ``, "text:1,5"},
		},
		TypeDate: {{`"1991-08-12"`, `"1991-08-12"`, ""}, {`"12.8.1991"`, ``, "text:12.8.1991"}, {`"1991-02-30"`, ``, "text:1991-02-30"}},
		TypeEnum: {{`"rock"`, `"rock"`, ""}, {`"Rock"`, ``, "text:Rock"}},
		TypeLink: {{`"https://example.com/a"`, `{"kind":"url","target":"https://example.com/a"}`, ""}, {`"javascript:alert(1)"`, ``, "text:javascript:alert(1)"}, {`"home"`, ``, "text:home"}},
		TypeMediaEmbed: {
			{quoted(video), `{"provider":"youtube","id":"dQw4w9WgXcQ","url":"` + video + `","options":{}}`, ""},
			{`"https://example.com"`, ``, "text:https://example.com"},
			{`"<iframe src='` + video + `'></iframe>"`, ``, "text:<iframe src='" + video + "'></iframe>"},
		},
	}
	address := []result{{`"https://example.com"`, `"https://example.com"`, ""}}
	fromRich := []result{
		{`[` + para(words) + `,` + para("b") + `]`, quoted(words + "\nb"), ""},
		{`[{"_type":"block","style":"h2","children":[{"_type":"span","text":"a","marks":["strong"]}]}]`, `"a"`, "formatting"},
		{`[{"_type":"block","listItem":"bullet","children":[{"_type":"span","text":"a"}]}]`, `"a"`, "formatting"},
		{`[{"_type":"block","markDefs":[{"_type":"link","_key":"l","kind":"url","target":"https://example.com"}],"children":[{"_type":"span","text":"a","marks":["l"]}]}]`, `"a"`, "text:https://example.com"},
		{`[{"_type":"image","asset":"` + fileID + `"},` + para("a") + `]`, `"a"`, "file:" + fileID},
		{`[{"_type":"image","asset":"` + fileID + `"}]`, ``, "file:" + fileID},
	}
	link := []result{
		{`{"kind":"url","target":"https://example.com","newTab":true}`, `"https://example.com"`, ""},
		{`{"kind":"email","target":"a@example.com"}`, `"a@example.com"`, ""},
		{`{"kind":"page","target":"` + pageID + `"}`, ``, "document:" + pageID},
		{`{"kind":"asset","target":"` + fileID + `"}`, ``, "file:" + fileID},
	}
	want := map[FieldType]map[FieldType][]result{
		TypeText:     text,
		TypeString:   {TypeText: text[TypeString]},
		TypeRichText: {TypeString: fromRich, TypeText: fromRich},
		TypeNumber: {
			TypeString: {{`1991`, `"1991"`, ""}, {`2.5`, `"2.5"`, ""}, {`0`, `"0"`, ""}, {`100000000000000000000000`, `"100000000000000000000000"`, ""}},
			TypeText:   {{`-3`, `"-3"`, ""}},
			TypeEnum:   {{`1991`, `"1991"`, ""}, {`3`, ``, "text:3"}},
		},
		TypeDate: {TypeString: {{`"1991-08-12"`, `"1991-08-12"`, ""}}, TypeText: {{`"1991-08-12T20:00:00Z"`, `"1991-08-12T20:00:00Z"`, ""}}},
		TypeEnum: {
			TypeString: {{`"rock"`, `"rock"`, ""}, {`["rock","1991"]`, `"rock, 1991"`, ""}}, TypeText: {{`"rock"`, `"rock"`, ""}},
			TypeNumber: {{`"1991"`, `1991`, ""}, {`"rock"`, ``, "text:rock"}, {`["1991","rock"]`, ``, "text:1991|text:rock"}},
		},
		TypeLink: {TypeString: link, TypeText: link},
		TypeBlocks: {TypeComponent: {
			{`[{"_type":"quote","_key":"a"},{"_type":"stage","_key":"b","n":1},{"_type":"stage","_key":"c","n":2}]`, `{"_type":"stage","n":1}`, "component:quote|component:stage"},
			{`[{"_type":"quote","_key":"a"}]`, ``, "component:quote"},
			{`[{"_type":"stage","_key":"b"}]`, `{"_type":"stage"}`, ""},
		}},
		TypeComponent: {TypeBlocks: {{`{"_type":"stage","n":1}`, `[{"_type":"stage","n":1}]`, ""}, {`{"_type":"quote"}`, ``, "component:quote"}}},
		TypeMediaEmbed: {
			TypeString: {{samples[TypeMediaEmbed][0], quoted(video), ""}}, TypeText: {{quoted(video), quoted(video), ""}},
			TypeLink: {{samples[TypeMediaEmbed][0], `{"kind":"url","target":"` + video + `"}`, ""}},
		},
		TypeURL: {
			TypeString: address, TypeText: address,
			TypeLink:       {{`"https://example.com"`, `{"kind":"url","target":"https://example.com"}`, ""}, {`"mailto:a@example.com"`, `{"kind":"email","target":"a@example.com"}`, ""}},
			TypeMediaEmbed: {{`"https://example.com"`, ``, "text:https://example.com"}, {quoted(video), `{"provider":"youtube","id":"dQw4w9WgXcQ","url":"` + video + `","options":{}}`, ""}},
		},
		TypeDateTime: {
			TypeString: {{`"1991-08-12T20:00:00Z"`, `"1991-08-12T20:00:00Z"`, ""}}, TypeText: {{`"1991-08-12T20:00:00Z"`, `"1991-08-12T20:00:00Z"`, ""}},
			TypeDate: {{`"1991-08-12T20:00:00Z"`, `"1991-08-12"`, "text:20:00"}},
		},
	}
	for to, rs := range text {
		if to != TypeString {
			want[TypeString][to] = rs
		}
	}

	r, fields := pairModel(), pairFields()
	if len(fields) != len(FieldTypes) {
		t.Fatalf("the table has %d types, the catalog %d", len(fields), len(FieldTypes))
	}
	for from, f := range fields {
		f.Type = from
		for to, g := range fields {
			g.Type = to
			if from == to {
				continue
			}
			t.Run(string(from)+" to "+string(to), func(t *testing.T) {
				rs, follows := want[from][to]
				if follows != slices.Contains(ConvertsTo(from), to) {
					t.Fatalf("ConvertsTo says the opposite of the table: %v", ConvertsTo(from))
				}
				if !follows {
					for _, s := range samples[from] {
						rs = append(rs, result{value: s})
					}
				}
				for _, c := range rs {
					var v any
					decodeJSON(t, c.value, &v)
					fit := Conversion{}.Convert(f, g, v)
					if !follows {
						if fit.Value != nil || len(fit.Lost) == 0 {
							t.Errorf("%s became %v, lost %q; want it lost and said", c.value, fit.Value, said(fit.Lost))
						}
						continue
					}
					checkFit(t, r, g, c.value, fit, c.want, c.lost)
				}
			})
		}
	}
}

// checkFit compares a conversion with the JSON wanted, and holds the value
// against the shape check a save makes.
func checkFit(t *testing.T, r *Registry, to Field, from string, fit Fit, want, lost string) {
	t.Helper()
	var w any
	if want != "" {
		decodeJSON(t, want, &w)
	}
	got := fit.Value
	if items, ok := got.([]any); ok && to.Type == TypeBlocks {
		if o, ok := items[0].(map[string]any); !ok || o["_key"] == nil {
			t.Errorf("%s: the item has no key: %v", from, got)
		} else {
			delete(o, "_key")
		}
	}
	b, _ := json.Marshal(got)
	var plain any
	decodeJSON(t, string(b), &plain)
	if !reflect.DeepEqual(plain, w) {
		t.Errorf("%s became %s, want %s", from, b, want)
	}
	if s := said(fit.Lost); s != lost {
		t.Errorf("%s: lost %q, want %q", from, s, lost)
	}
	if got != nil {
		if err := validateValue(r, to, plain, "v"); err != nil && to.Type != TypeBlocks {
			t.Errorf("%s became a value a save refuses: %v", from, err)
		}
	}
}

// The settings that change the shape of a value of the same type.
func TestConvertShapes(t *testing.T) {
	cph, err := time.LoadLocation("Europe/Copenhagen")
	if err != nil {
		t.Fatal(err)
	}
	beirut, err := time.LoadLocation("Asia/Beirut")
	if err != nil {
		t.Fatal(err)
	}
	saoPaulo, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		t.Fatal(err)
	}
	day, moment := Field{Type: TypeDate}, Field{Type: TypeDate, IncludeTime: true}
	one := func(typ FieldType) Field { return Field{Type: typ, Options: []string{"a", "b"}} }
	many := func(typ FieldType) Field { f := one(typ); f.Multiple = true; return f }
	for _, tc := range []struct {
		name       string
		from, to   Field
		zone       *time.Location
		value      string
		want, lost string
	}{
		{"a day gets 00:00 in the zone", day, moment, cph, `"2026-07-01"`, `"2026-06-30T22:00:00Z"`, ""},
		{"in winter", day, moment, cph, `"2026-01-01"`, `"2025-12-31T23:00:00Z"`, ""},
		{"without a zone in UTC", day, moment, nil, `"2026-07-01"`, `"2026-07-01T00:00:00Z"`, ""},
		{"on a day that has no 00:00", day, moment, beirut, `"2024-03-31"`, `"2024-03-30T22:00:00Z"`, ""},
		{"nor there, where the clock is behind UTC", day, moment, saoPaulo, `"2018-11-04"`, `"2018-11-04T03:00:00Z"`, ""},
		{"a time that is there stays", day, moment, cph, `"2026-07-01T10:00:00Z"`, `"2026-07-01T10:00:00Z"`, ""},
		{"the day stays, in the zone", moment, day, cph, `"2026-06-30T22:30:00Z"`, `"2026-07-01"`, "text:00:30"},
		{"a day that is there stays", moment, day, cph, `"2026-07-01"`, `"2026-07-01"`, ""},
		{"no date", moment, day, cph, `"soon"`, ``, "text:soon"},
		{"text to a date with time", Field{Type: TypeString}, moment, cph, `"2026-07-01"`, `"2026-06-30T22:00:00Z"`, ""},
		{"a choice becomes a list", one(TypeEnum), many(TypeEnum), nil, `"a"`, `["a"]`, ""},
		{"the first choice stays", many(TypeEnum), one(TypeEnum), nil, `["b","a"]`, `"b"`, "text:a"},
		{"one of one", many(TypeEnum), one(TypeEnum), nil, `["b"]`, `"b"`, ""},
		{"text to several choices", Field{Type: TypeString}, many(TypeEnum), nil, `"a"`, `["a"]`, ""},
		{"a file becomes the first of several", one(TypeAsset), many(TypeAsset), nil, `{"asset":"a","alt":{"en":"x","da":"y"}}`, `[{"asset":"a","alt":{"en":"x","da":"y"}}]`, ""},
		{"the first file stays with its texts", many(TypeAsset), one(TypeAsset), nil, `[{"asset":"a","alt":"x"},"b"]`, `{"asset":"a","alt":"x"}`, "file:b"},
		{"empty places are no files", many(TypeAsset), one(TypeAsset), nil, `["",null,"a"]`, `"a"`, ""},
		{"an empty list is nothing", many(TypeAsset), one(TypeAsset), nil, `[]`, ``, ""},
		{"items of another kind", Field{Type: TypeArray, Items: TypeString}, Field{Type: TypeArray}, nil, `["a","b"]`, ``, "items"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var v any
			decodeJSON(t, tc.value, &v)
			fit := Conversion{Zone: tc.zone}.Convert(tc.from, tc.to, v)
			b, _ := json.Marshal(fit.Value)
			want := tc.want
			if want == "" {
				want = "null"
			}
			var g, w any
			decodeJSON(t, string(b), &g)
			decodeJSON(t, want, &w)
			if !reflect.DeepEqual(g, w) || said(fit.Lost) != tc.lost {
				t.Errorf("got %s, lost %q; want %s, %q", b, said(fit.Lost), want, tc.lost)
			}
		})
	}
}

// Translated on and off, alone and with another type (D2).
func TestConvertTranslated(t *testing.T) {
	plain := func(typ FieldType) Field { return Field{Type: typ} }
	each := func(typ FieldType) Field { return Field{Type: typ, I18n: true} }
	for _, tc := range []struct {
		name              string
		from, to          Field
		value, want       string
		stays, kept, lost string
	}{
		{"on, the value is the main language's", plain(TypeString), each(TypeString), `"a"`, `{"da":"a"}`, "", "", ""},
		{"off, the main language stays", each(TypeString), plain(TypeString), `{"en":"b","da":"a"}`, `"a"`, "da", "text:da:a", "text:en:b"},
		{"off, the first with text when it is empty", each(TypeString), plain(TypeString), `{"da":"","de":"c","en":"b"}`, `"b"`, "en", "text:en:b", "text:de:c"},
		{"off, a language the project no longer has", each(TypeText), plain(TypeText), `{"fr":"d"}`, `"d"`, "fr", "", ""},
		{"off, the same words are not lost", each(TypeText), plain(TypeText), `{"da":"a","en":"a"}`, `"a"`, "da", "", ""},
		{"off, nothing in any", each(TypeText), plain(TypeText), `{"da":"","en":" "}`, ``, "", "", ""},
		{"a type for each language", each(TypeString), each(TypeText), `{"da":"a","en":"b"}`, `{"da":"a","en":"b"}`, "", "", ""},
		{"off, to a number", each(TypeString), plain(TypeNumber), `{"da":"1991","en":"b"}`, `1991`, "da", "text:da:1991", "text:en:b"},
		{"off, to a number that does not fit", each(TypeString), plain(TypeNumber), `{"da":"a","en":"1991"}`, ``, "da", "", "text:da:a|text:en:1991"},
		{"on, from a number", plain(TypeNumber), each(TypeString), `5`, `{"da":"5"}`, "", "", ""},
		{"a value from before the setting", each(TypeString), each(TypeText), `"a"`, `{"da":"a"}`, "", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var v any
			decodeJSON(t, tc.value, &v)
			fit := Conversion{Languages: []string{"da", "en", "de"}}.Convert(tc.from, tc.to, v)
			checkFit(t, pairModel(), tc.to, tc.value, fit, tc.want, tc.lost)
			if fit.Locale != tc.stays || said(fit.Kept) != tc.kept {
				t.Errorf("stays %q, kept %q; want %q, %q", fit.Locale, said(fit.Kept), tc.stays, tc.kept)
			}
		})
	}
	rich := []any{map[string]any{"_type": PTBlock, "children": []any{map[string]any{"_type": PTSpan, "text": "a"}}}}
	fit := Conversion{Languages: []string{"da"}}.Convert(plain(TypeRichText), each(TypeRichText), rich)
	if !reflect.DeepEqual(fit.Value, map[string]any{"da": rich}) || fit.Lost != nil {
		t.Errorf("rich text on: %+v", fit)
	}
	if fit := (Conversion{}).Convert(plain(TypeString), each(TypeString), "a"); !reflect.DeepEqual(fit.Value, map[string]any{"en": "a"}) {
		t.Errorf("without languages: %+v", fit)
	}
}

// A stored value can be of another kind than its field says, from before there
// were checks. Whatever it is and whatever it becomes, it never goes unsaid.
func TestConvertNeverLosesInSilence(t *testing.T) {
	values := []string{
		`"rock"`, `1991`, `true`, `["rock","1991"]`, `["",null]`, `[1,true]`, `[{"_type":"block","children":[]}]`, `[{"_type":"image","asset":"` + fileID + `"}]`,
		`[{"_type":"stage","_key":"k"}]`, `{"_type":"stage"}`, `{"kind":"page","target":"` + pageID + `"}`, `{"kind":"asset","target":"` + fileID + `"}`, `{"kind":"url"}`,
		`{"asset":"` + fileID + `"}`, `{"url":"` + video + `","provider":"youtube"}`, `{"x":{"y":1}}`,
	}
	fields := pairFields()
	for _, a := range FieldTypes {
		for _, b := range FieldTypes {
			from, to := fields[a.Type], fields[b.Type]
			from.Type, to.Type = a.Type, b.Type
			for _, value := range values {
				var v any
				decodeJSON(t, value, &v)
				if (&ruleCheck{}).empty(Field{Type: from.Type, I18n: true}, v) {
					continue
				}
				fit := Conversion{}.Convert(from, to, v)
				if fit.Value == nil && len(fit.Lost) == 0 && value != `["",null]` {
					t.Errorf("%s to %s: %s went without a word", a.Type, b.Type, value)
				}
			}
		}
	}
}

func TestConvertsToAll(t *testing.T) {
	all := ConvertsToAll()
	if len(all) != len(FieldTypes) {
		t.Errorf("%d of %d types", len(all), len(FieldTypes))
	}
	if got := all[TypeNumber]; !slices.Equal(got, ConvertsTo(TypeNumber)) || !slices.Contains(got, TypeText) || slices.Contains(got, TypeNumber) {
		t.Errorf("number: %v", got)
	}
	if got := all[TypeBoolean]; got == nil || len(got) != 0 {
		t.Errorf("boolean: %#v, want an empty list", got)
	}
}

// What a rich text holds besides its words is named when only the words stay.
func TestConvertRichTextNamesWhatGoes(t *testing.T) {
	span := `{"_type":"span","text":"a","marks":[]}`
	for name, tc := range map[string]struct{ blocks, lost string }{
		"plain":        {`{"_type":"block","style":"normal","children":[` + span + `]}`, ""},
		"a heading":    {`{"_type":"block","style":"h2","children":[` + span + `]}`, "formatting"},
		"a list":       {`{"_type":"block","listItem":"bullet","children":[` + span + `]}`, "formatting"},
		"bold":         {`{"_type":"block","children":[{"_type":"span","text":"a","marks":["strong"]}]}`, "formatting"},
		"a link":       {`{"_type":"block","markDefs":[{"_key":"l","_type":"link","kind":"url","target":"https://example.com"}],"children":[{"_type":"span","text":"a","marks":["l"]}]}`, "text:https://example.com"},
		"an old link":  {`{"_type":"block","markDefs":[{"_key":"l","_type":"link","href":"https://example.com"}],"children":[{"_type":"span","text":"a","marks":["l"]}]}`, "text:https://example.com"},
		"another mark": {`{"_type":"block","markDefs":[{"_key":"l","_type":"color"}],"children":[{"_type":"span","text":"a","marks":["l"]}]}`, "formatting"},
		"an image":     {`{"_type":"block","children":[` + span + `]},{"_type":"image","asset":"` + fileID + `"}`, "file:" + fileID},
		"a component":  {`{"_type":"block","children":[` + span + `,{"_type":"stage"}]},{"_type":"quote"}`, "component:stage|component:quote"},
	} {
		var v any
		decodeJSON(t, "["+tc.blocks+"]", &v)
		fit := Conversion{}.Convert(Field{Type: TypeRichText}, Field{Type: TypeText}, v)
		if fit.Value != "a" || said(fit.Lost) != tc.lost {
			t.Errorf("%s: %v, lost %q; want %q", name, fit.Value, said(fit.Lost), tc.lost)
		}
	}
}

// A field in the items of a list is converted in each of them, and said by
// where it is.
func TestFitInItems(t *testing.T) {
	list := func(year FieldType) Field {
		return Field{Name: "tracks", Type: TypeArray, Of: []Field{{Name: "year", Type: year}, {Name: "name", Type: TypeString}}}
	}
	var body map[string]any
	decodeJSON(t, `{"tracks":[{"year":"1991","name":"a"},{"year":"soon"},3,{"name":"b"}]}`, &body)
	var told []string
	changed := Conversion{}.Fit([]Change{{From: list(TypeString), To: list(TypeNumber)}, {From: Field{Name: "gone"}, To: Field{Name: "gone"}}}, body, "sections[2]",
		func(path string, before json.RawMessage, fit Fit) {
			told = append(told, path+" "+string(before)+" "+said(fit.Lost))
		})
	var want map[string]any
	decodeJSON(t, `{"tracks":[{"year":1991,"name":"a"},{},3,{"name":"b"}]}`, &want)
	if !changed || !reflect.DeepEqual(body, want) {
		t.Errorf("got %v", body)
	}
	if got := strings.Join(told, "; "); got != `sections[2].tracks[0].year "1991" ; sections[2].tracks[1].year "soon" text:soon` {
		t.Errorf("told %s", got)
	}
}

func TestConversionOnAContext(t *testing.T) {
	if got := ConversionFrom(t.Context()); got.Languages != nil || got.Zone != nil {
		t.Errorf("without one: %+v", got)
	}
	ctx := WithConversion(t.Context(), Conversion{Languages: []string{"da"}, Zone: time.UTC})
	if got := ConversionFrom(ctx); got.Main() != "da" || got.Zone != time.UTC {
		t.Errorf("got %+v", got)
	}
}

func TestConvertChoicesFromAList(t *testing.T) {
	to := Field{Type: TypeEnum, List: "genres"}
	has := func(list, v string) bool { return list == "genres" && v == "rock" }
	for value, fits := range map[string]bool{"rock": true, "jazz": false} {
		if got := (Conversion{ListHas: has}).Convert(Field{Type: TypeString}, to, value); (got.Value != nil) != fits {
			t.Errorf("%s: %+v", value, got)
		}
		if got := (Conversion{}).Convert(Field{Type: TypeString}, to, value); got.Value != value {
			t.Errorf("without lists %s: %+v", value, got)
		}
	}
}

func TestLongTextIsShownShort(t *testing.T) {
	fit := Conversion{}.Convert(Field{Type: TypeText}, Field{Type: TypeNumber}, strings.Repeat("ø", 500))
	if got := []rune(fit.Lost[0].Text); len(got) != maxPartText+1 {
		t.Errorf("shown %d characters", len(got))
	}
}

func TestReshapes(t *testing.T) {
	asset := func(m bool) Field { return Field{Name: "f", Type: TypeAsset, Multiple: m} }
	list := func(m bool) Field { return Field{Name: "l", Type: TypeArray, Of: []Field{asset(m)}} }
	for name, tc := range map[string]struct {
		was, now Field
		want     bool
	}{
		"one file to several": {asset(false), asset(true), true}, "same": {asset(true), asset(true), false},
		"in a list": {list(true), list(false), true}, "same in a list": {list(true), list(true), false},
		"a type": {asset(false), Field{Type: TypeEnum}, true}, "choices": {Field{Type: TypeEnum}, Field{Type: TypeEnum, Multiple: true}, true},
		"translated": {Field{Type: TypeText}, Field{Type: TypeText, I18n: true}, true}, "no text cannot be": {Field{Type: TypeNumber}, Field{Type: TypeNumber, I18n: true}, false},
		"include time": {Field{Type: TypeDate}, Field{Type: TypeDate, IncludeTime: true}, true},
		"a label":      {Field{Type: TypeText}, Field{Type: TypeText, Label: "x"}, false}, "choices that are there": {Field{Type: TypeEnum, Options: []string{"a"}}, Field{Type: TypeEnum}, false},
	} {
		if got := Reshapes(tc.was, tc.now); got != tc.want {
			t.Errorf("%s = %t, want %t", name, got, tc.want)
		}
	}
}

// Restoring an old version gives it the form the components ask for now: at
// the root, in components inside components, in items of a list, in a removed
// field. What it was is read from the value.
func TestFitVersion(t *testing.T) {
	r := Build([]Component{
		{Name: "album", Kind: KindContentType, Fields: []Field{
			{Name: "covers", Type: TypeAsset, Multiple: true},
			{Name: "old", Type: TypeAsset, Multiple: true, Removed: true},
			{Name: "tracks", Type: TypeArray, Of: []Field{{Name: "poster", Type: TypeAsset}}},
			{Name: "year", Type: TypeNumber},
			{Name: "note", Type: TypeString},
			{Name: "title", Type: TypeString, I18n: true},
			{Name: "out", Type: TypeDate, IncludeTime: true},
			{Name: "genre", Type: TypeEnum, Multiple: true, Options: []string{"rock"}},
			{Name: "seo", Type: TypeComponent, Component: "seo"},
			{Name: "lead", Type: TypeComponent, Component: "stage"},
			{Name: "site", Type: TypeLink},
			{Name: "text", Type: TypeRichText, I18n: true},
			{Name: "price", Type: TypeString},
		}},
		{Name: "stage", Kind: KindNestable, Fields: []Field{{Name: "poster", Type: TypeAsset}, {Name: "size", Type: TypeText}}},
		{Name: "seo", Kind: KindNestable, Fields: []Field{{Name: "index", Type: TypeBoolean, Default: json.RawMessage(`true`)}}},
	})
	title := testfake.Album(0).Title
	conv := Conversion{Languages: []string{"da", "en"}}
	body := `{"covers":"` + fileID + `","old":"` + pageID + `","unknown":["x","y"],"tracks":[{"poster":["` + fileID + `","b"]}],"year":{"da":"1991","en":"x"},"note":{"en":"b","da":"a"},
		"title":` + quoted(title) + `,"out":"2026-07-01","genre":"rock","lead":[{"_type":"stage","_key":"k","size":3}],"site":"mailto:a@example.com","price":["a","b"],
		"text":[{"_type":"block","children":[{"_type":"span","text":"a"}]}],
		"sections":[{"_type":"stage","poster":["` + pageID + `"],"inner":[{"_type":"stage","poster":["` + fileID + `","b"]}]},{"_type":"other","poster":["x"]}]}`
	want := `{"covers":["` + fileID + `"],"old":["` + pageID + `"],"unknown":["x","y"],"tracks":[{"poster":"` + fileID + `"}],"year":1991,"note":"a",
		"title":{"da":` + quoted(title) + `},"out":"2026-07-01T00:00:00Z","genre":["rock"],"lead":{"_type":"stage","size":"3"},"site":{"kind":"email","target":"a@example.com"},"price":"a, b",
		"text":{"da":[{"_type":"block","children":[{"_type":"span","text":"a"}]}]},"seo":{"_type":"seo","index":true},
		"sections":[{"_type":"stage","poster":"` + pageID + `","inner":[{"_type":"stage","poster":"` + fileID + `"}]},{"_type":"other","poster":["x"]}]}`
	got, err := r.FitVersion("album", json.RawMessage(body), conv)
	if err != nil {
		t.Fatal(err)
	}
	var g, w any
	decodeJSON(t, string(got), &g)
	decodeJSON(t, want, &w)
	if !reflect.DeepEqual(g, w) {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	again, err := r.FitVersion("album", got, conv)
	if err != nil || string(again) != string(got) {
		t.Errorf("a fitting body came back as %s, %v", again, err)
	}
	if _, err := r.FitVersion("album", json.RawMessage(`{`), conv); err == nil {
		t.Error("no error for a body that is not JSON")
	}
}

// A version whose values were all valid when it was made comes back as the
// save of the change made the document: one table, whatever the pair.
func TestFitVersionAgreesWithTheTable(t *testing.T) {
	samples := map[FieldType]string{
		TypeString: `"1991"`, TypeRichText: `[{"_type":"block","_key":"a","children":[{"_type":"span","_key":"b","text":"1991"}]}]`, TypeNumber: `1991`, TypeBoolean: `true`,
		TypeDate: `"1991-08-12"`, TypeLink: `{"kind":"url","target":"` + video + `"}`, TypeMediaEmbed: `{"provider":"youtube","id":"dQw4w9WgXcQ","url":"` + video + `"}`,
		TypeBlocks: `[{"_type":"stage","_key":"k","n":1}]`, TypeComponent: `{"_type":"stage","n":1}`, TypeAsset: `{"asset":"` + fileID + `"}`,
	}
	strip := func(v any) any { // keys of list items are made anew
		b, _ := json.Marshal(v)
		var out any
		decodeJSON(t, string(b), &out)
		if items, ok := out.([]any); ok {
			for _, el := range items {
				if o, ok := el.(map[string]any); ok {
					delete(o, "_key")
				}
			}
		}
		return out
	}
	stage := Component{Name: "stage", Kind: KindNestable, Fields: []Field{{Name: "n", Type: TypeNumber}}}
	for from, sample := range samples {
		for to, g := range pairFields() {
			f := pairFields()[from]
			f.Type, f.Name, g.Type, g.Name = from, "v", to, "v"
			var v any
			decodeJSON(t, sample, &v)
			fit := Conversion{}.Convert(f, g, v)
			r := Build([]Component{{Name: "album", Kind: KindContentType, Fields: []Field{g}}, stage})
			got, err := r.FitVersion("album", json.RawMessage(`{"v":`+sample+`}`), Conversion{})
			if err != nil {
				t.Fatal(err)
			}
			var body map[string]any
			decodeJSON(t, string(got), &body)
			want := strip(fit.Value)
			if to == TypeComponent && want == nil {
				want = map[string]any{"_type": "stage"} // there is always one
			}
			// What it was can only be read from the value. Where the field could hold
			// it as it is, it stays: nothing a person wrote goes unasked.
			stays := map[[2]FieldType]bool{
				{TypeString, TypeURL}: true, {TypeDate, TypeURL}: true, {TypeDate, TypeEnum}: true, {TypeDate, TypeRichText}: true, {TypeBlocks, TypeRichText}: true,
			}
			if stays[[2]FieldType{from, to}] && want == nil && body["v"] != nil {
				continue
			}
			if !reflect.DeepEqual(strip(body["v"]), want) {
				t.Errorf("%s to %s: restored %v, the save gives %v", from, to, body["v"], want)
			}
		}
	}
}

// What stops a write that crosses a save of a component, and what does not.
func TestChanged(t *testing.T) {
	album, stage := uuid.New(), uuid.New()
	model := func(name string, fields ...Field) []Component {
		return []Component{{ID: album, Name: name, Fields: fields}, {ID: stage, Name: "stage"}}
	}
	year := Field{Name: "year", Type: TypeString}
	genre := Field{Name: "genre", Type: TypeEnum, Options: []string{"rock", "jazz"}}
	with := func(f Field, change func(*Field)) Field { change(&f); return f }
	before := model("album", year, genre)
	for name, tc := range map[string]struct {
		now  []Component
		want bool
	}{
		"nothing":              {before, false},
		"a new field":          {model("album", year, genre, Field{Name: "x", Type: TypeComponent}), false},
		"a label":              {model("album", with(year, func(f *Field) { f.Label = "Year"; f.Required = true }), genre), false},
		"a removed choice":     {model("album", year, with(genre, func(f *Field) { f.Options = f.Options[:1] })), false},
		"a removed field":      {model("album", with(year, func(f *Field) { f.Removed = true }), genre), false},
		"text to textarea":     {model("album", with(year, func(f *Field) { f.Type = TypeText }), genre), false},
		"another component":    {append([]Component{{ID: uuid.New(), Name: "x"}}, before...), false},
		"a type":               {model("album", with(year, func(f *Field) { f.Type = TypeNumber }), genre), true},
		"translated":           {model("album", with(year, func(f *Field) { f.I18n = true }), genre), true},
		"both":                 {model("album", with(year, func(f *Field) { f.Type, f.I18n = TypeText, true }), genre), true},
		"several choices":      {model("album", year, with(genre, func(f *Field) { f.Multiple = true })), true},
		"a new name":           {model("album", with(year, func(f *Field) { f.Name = "published" }), genre), true},
		"the component's":      {model("record", year, genre), true},
		"it is gone":           {before[1:], true},
		"a field in its place": {model("album", genre, with(year, func(f *Field) { f.Type = TypeBoolean })), true},
	} {
		if got := Changed(before, tc.now); got["album"] != tc.want || got["stage"] {
			t.Errorf("%s: %v, want album %t", name, got, tc.want)
		}
	}
	// One that was never stored has no second reading.
	if got := Changed([]Component{{Name: "album"}}, nil); len(got) != 0 {
		t.Errorf("without an id: %v", got)
	}
}
