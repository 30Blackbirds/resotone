package schema

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/google/uuid"
)

// settingsProject is the rest of a project a component is checked against.
var settingsProject = []Component{
	{Name: "page", Kind: KindContentType},
	{Name: "settings", Kind: KindGlobal},
	{Name: "card", Kind: KindUniversal},
	{Name: "hero", Kind: KindNestable},
}

// settingsOf returns "field setting" for every problem of err, or nil.
func settingsOf(t *testing.T, err error) []string {
	t.Helper()
	if err == nil {
		return nil
	}
	var se *SettingsError
	if !errors.As(err, &se) {
		t.Fatalf("err = %T %v, want *SettingsError", err, err)
	}
	out := make([]string, 0, len(se.Problems))
	for _, p := range se.Problems {
		out = append(out, p.Field+" "+p.Setting)
	}
	return out
}

func TestCheckComponentFieldSettings(t *testing.T) {
	tests := []struct {
		name string
		f    Field
		want []string
	}{
		{"plain text", Field{Name: "t", Type: TypeString}, nil},
		{"unknown type", Field{Name: "t", Type: "table"}, []string{"t type"}},
		{"translated text", Field{Name: "t", Type: TypeText, I18n: true}, nil},
		{"translated number", Field{Name: "t", Type: TypeNumber, I18n: true}, []string{"t i18n"}},
		{"negative length", Field{Name: "t", Type: TypeString, MinLength: intp(-1)}, []string{"t minLength"}},
		{"negative max length", Field{Name: "t", Type: TypeText, MaxLength: intp(-1)}, []string{"t minLength"}},
		{"shortest above longest", Field{Name: "t", Type: TypeString, MinLength: intp(5), MaxLength: intp(2)}, []string{"t minLength"}},
		{"lengths ok", Field{Name: "t", Type: TypeString, MinLength: intp(2), MaxLength: intp(2)}, nil},
		{"bad pattern", Field{Name: "t", Type: TypeString, Pattern: "("}, []string{"t pattern"}},
		{"unknown format", Field{Name: "t", Type: TypeString, Format: "phone"}, []string{"t pattern"}},
		{"rich text known formats", Field{Name: "t", Type: TypeRichText, Formatting: []string{FormatHeadings, FormatImages}}, nil},
		{"rich text unknown format", Field{Name: "t", Type: TypeRichText, Formatting: []string{"tables"}}, []string{"t formatting"}},
		{"number range ok", Field{Name: "t", Type: TypeNumber, Min: floatp(1), Max: floatp(1)}, nil},
		{"number range upside down", Field{Name: "t", Type: TypeNumber, Min: floatp(2), Max: floatp(1)}, []string{"t min"}},
		{"date range ok", Field{Name: "t", Type: TypeDate, Earliest: "2026-01-01", Latest: "2026-01-01"}, nil},
		{"date earliest unreadable", Field{Name: "t", Type: TypeDate, Earliest: "01/01/2026"}, []string{"t earliest"}},
		{"date latest unreadable", Field{Name: "t", Type: TypeDate, Latest: "2026-13-01"}, []string{"t latest"}},
		{"date range upside down", Field{Name: "t", Type: TypeDate, Earliest: "2026-02-01", Latest: "2026-01-01"}, []string{"t earliest"}},
		{"asset kinds ok", Field{Name: "t", Type: TypeAsset, AssetKinds: []string{AssetImages, AssetAudio}}, nil},
		{"asset kind unknown", Field{Name: "t", Type: TypeAsset, AssetKinds: []string{"fonts"}}, []string{"t assetKinds"}},
		{"asset kinds empty", Field{Name: "t", Type: TypeAsset, AssetKinds: []string{}}, []string{"t assetKinds"}},
		{"asset fewest and most", Field{Name: "t", Type: TypeAsset, Multiple: true, MinItems: intp(0), MaxItems: intp(3)}, nil},
		{"asset negative count", Field{Name: "t", Type: TypeAsset, Multiple: true, MinItems: intp(-1)}, []string{"t minItems"}},
		{"asset fewest above most", Field{Name: "t", Type: TypeAsset, Multiple: true, MinItems: intp(3), MaxItems: intp(1)}, []string{"t minItems"}},
		{"asset for one file, fewest", Field{Name: "t", Type: TypeAsset, MinItems: intp(1)}, []string{"t minItems"}},
		{"asset for one file, most", Field{Name: "t", Type: TypeAsset, MaxItems: intp(1)}, []string{"t minItems"}},
		{"enum ok", Field{Name: "t", Type: TypeEnum, Options: []string{"a", "b"}}, nil},
		{"enum no options", Field{Name: "t", Type: TypeEnum}, []string{"t options"}},
		{"enum repeated option", Field{Name: "t", Type: TypeEnum, Options: []string{"a", "a"}}, []string{"t options"}},
		{"enum dropdown", Field{Name: "t", Type: TypeEnum, Options: []string{"a"}, Display: DisplayDropdown, Multiple: true}, nil},
		{"enum radio, one", Field{Name: "t", Type: TypeEnum, Options: []string{"a"}, Display: DisplayRadio}, nil},
		{"enum radio, several", Field{Name: "t", Type: TypeEnum, Options: []string{"a"}, Display: DisplayRadio, Multiple: true}, []string{"t display"}},
		{"enum checkboxes, several", Field{Name: "t", Type: TypeEnum, Options: []string{"a"}, Display: DisplayCheckboxes, Multiple: true}, nil},
		{"enum checkboxes, one", Field{Name: "t", Type: TypeEnum, Options: []string{"a"}, Display: DisplayCheckboxes}, []string{"t display"}},
		{"enum unknown display", Field{Name: "t", Type: TypeEnum, Options: []string{"a"}, Display: "slider"}, []string{"t display"}},
		{"link kinds ok", Field{Name: "t", Type: TypeLink, LinkKinds: []string{LinkEmail, LinkAsset}}, nil},
		{"link kind unknown", Field{Name: "t", Type: TypeLink, LinkKinds: []string{"phone"}}, []string{"t linkKinds"}},
		{"link kinds empty", Field{Name: "t", Type: TypeLink, LinkKinds: []string{}}, []string{"t linkKinds"}},
		{"reference to content type and global", Field{Name: "t", Type: TypeReference, Refs: []string{"page", "settings", "card"}}, nil},
		{"reference legacy ref", Field{Name: "t", Type: TypeReference, Ref: "page"}, nil},
		{"reference without types", Field{Name: "t", Type: TypeReference}, []string{"t refs"}},
		{"reference to nestable", Field{Name: "t", Type: TypeReference, Refs: []string{"hero", "ghost"}}, []string{"t refs", "t refs"}},
		{"blocks ok", Field{Name: "t", Type: TypeBlocks, Allow: []string{"hero", "card"}, MinItems: intp(0), MaxItems: intp(3)}, nil},
		{"blocks allow nothing", Field{Name: "t", Type: TypeBlocks}, []string{"t allow"}},
		{"blocks allow a content type", Field{Name: "t", Type: TypeBlocks, Allow: []string{"page"}}, []string{"t allow"}},
		{"blocks negative count", Field{Name: "t", Type: TypeBlocks, Allow: []string{"hero"}, MaxItems: intp(-1)}, []string{"t minItems"}},
		{"blocks fewest above most", Field{Name: "t", Type: TypeBlocks, Allow: []string{"hero"}, MinItems: intp(3), MaxItems: intp(1)}, []string{"t minItems"}},
		{"component nestable", Field{Name: "t", Type: TypeComponent, Component: "hero"}, nil},
		{"component universal", Field{Name: "t", Type: TypeComponent, Component: "card"}, nil},
		{"component content type", Field{Name: "t", Type: TypeComponent, Component: "page"}, []string{"t component"}},
		{"component unknown", Field{Name: "t", Type: TypeComponent, Component: "ghost"}, []string{"t component"}},
		{"sites ok", Field{Name: "t", Type: TypeMediaEmbed, Sites: []string{"youtube.com", "Vimeo.com"}}, nil},
		{
			"sites bad",
			Field{Name: "t", Type: TypeMediaEmbed, Sites: []string{"", "localhost", "https://x.com", "*.x.com", "a b.com"}},
			[]string{"t sites", "t sites", "t sites", "t sites", "t sites"},
		},
		{"sites with a subdomain", Field{Name: "t", Type: TypeMediaEmbed, Sites: []string{"www.youtube.com", " qobuz.com ", "open.qobuz.com"}}, nil},
		// youtu.be is stored as www.youtube.com, so nothing would match it.
		{"sites nothing is embedded from", Field{Name: "t", Type: TypeMediaEmbed, Sites: []string{"vimeo.com", "spotify.com", "youtu.be"}}, []string{"t sites", "t sites"}},
		{"url ok", Field{Name: "t", Type: TypeURL, Schemes: []string{"https"}, Hosts: []string{"*.example.com"}}, nil},
		{"url bad scheme", Field{Name: "t", Type: TypeURL, Schemes: []string{"ftp"}}, []string{"t hosts"}},
		{"array ok", Field{Name: "t", Type: TypeArray, Items: TypeString}, nil},
		{"array bad items", Field{Name: "t", Type: TypeArray, Items: TypeNumber}, []string{"t of"}},
		{"boolean has no settings", Field{Name: "t", Type: TypeBoolean}, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := Component{Name: "article", Kind: KindContentType, Fields: []Field{tc.f}}
			got := settingsOf(t, CheckComponent(settingsProject, c))
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestCheckComponentDefaults(t *testing.T) {
	tests := []struct {
		name    string
		f       Field
		want    []string
		message string
	}{
		{"text default", Field{Name: "t", Type: TypeString, Default: json.RawMessage(`"hi"`)}, nil, ""},
		{"null default", Field{Name: "t", Type: TypeNumber, Default: json.RawMessage(`null`)}, nil, ""},
		{"translated default", Field{Name: "t", Type: TypeString, I18n: true, Default: json.RawMessage(`{"da":"hej"}`)}, nil, ""},
		{
			"blocks have no default",
			Field{Name: "t", Type: TypeBlocks, Allow: []string{"hero"}, Default: json.RawMessage(`[]`)},
			[]string{"t default"},
			"a blocks field has no default value",
		},
		{
			"links have no default",
			Field{Name: "t", Type: TypeLink, Default: json.RawMessage(`{"kind":"url","target":"https://x.dk"}`)},
			[]string{"t default"},
			"a link field has no default value",
		},
		{
			"not JSON",
			Field{Name: "t", Type: TypeString, Default: json.RawMessage(`{`)},
			[]string{"t default"},
			"the default value is not valid JSON",
		},
		{
			"wrong shape",
			Field{Name: "t", Type: TypeNumber, Default: json.RawMessage(`"five"`)},
			[]string{"t default"},
			"the default value does not fit the field: field t must be a number",
		},
		{
			"breaks a rule",
			Field{Name: "t", Type: TypeNumber, Max: floatp(10), Default: json.RawMessage(`20`)},
			[]string{"t default"},
			"the default value breaks a rule: t is above 10",
		},
		{
			"choice not an option",
			Field{Name: "t", Type: TypeEnum, Options: []string{"a"}, Default: json.RawMessage(`"b"`)},
			[]string{"t default"},
			`the default value breaks a rule: t has "b", which is not one of the choices`,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := Component{Name: "article", Kind: KindContentType, Fields: []Field{tc.f}}
			err := CheckComponent(settingsProject, c)
			got := settingsOf(t, err)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
			if tc.message != "" {
				var se *SettingsError
				errors.As(err, &se)
				if se.Problems[0].Message != tc.message {
					t.Fatalf("message = %q, want %q", se.Problems[0].Message, tc.message)
				}
			}
		})
	}
}

// A default taken from a list must be in it, and an allowed site must be one
// Resotone can embed from. Both could once be saved without that, so a stored
// setting that breaks it is only refused when it is changed.
func TestCheckSettingsOfAStoredComponent(t *testing.T) {
	has := func(list, value string) bool {
		return list == "genres" && value == "jazz" || list == "moods" && value == "calm"
	}
	genre := func(change func(*Field)) Field {
		f := Field{Name: "genre", Type: TypeEnum, List: "genres", Default: json.RawMessage(`"polka"`)}
		if change != nil {
			change(&f)
		}
		return f
	}
	several := func(raw string) func(*Field) {
		return func(f *Field) { f.Multiple, f.Default = true, json.RawMessage(raw) }
	}
	video := func(sites ...string) Field { return Field{Name: "video", Type: TypeMediaEmbed, Sites: sites} }
	tests := []struct {
		name    string
		stored  *Field // nil: the field is new
		f       Field
		renamed map[string]string
		message string // "": it is saved
	}{
		{"new, in the list", nil, genre(func(f *Field) { f.Default = json.RawMessage(`"jazz"`) }), nil, ""},
		{"new, no default", nil, genre(func(f *Field) { f.Default = nil }), nil, ""},
		{"new, not in the list", nil, genre(nil), nil, `the default value breaks a rule: genre has "polka", which is not one of the choices`},
		{"new, one of several is not", nil, genre(several(`["jazz","polka"]`)), nil, `the default value breaks a rule: genre has "polka", which is not one of the choices`},
		{"stored, another setting changed", ptr(genre(nil)), genre(func(f *Field) { f.Help = "x" }), nil, ""},
		{"stored, written with other spaces", ptr(genre(several(`["jazz", "polka"]`))), genre(several(`["jazz","polka"]`)), nil, ""},
		{"stored, and renamed", ptr(genre(nil)), genre(func(f *Field) { f.Name = "style" }), map[string]string{"style": "genre"}, ""},
		{"stored, changed to another that is not", ptr(genre(nil)), genre(func(f *Field) { f.Default = json.RawMessage(`"waltz"`) }), nil, `the default value breaks a rule: genre has "waltz", which is not one of the choices`},
		{"stored, another list", ptr(genre(nil)), genre(func(f *Field) { f.List = "moods" }), nil, `the default value breaks a rule: genre has "polka", which is not one of the choices`},

		{"site stored, another setting changed", ptr(video("spotify.com")), Field{Name: "video", Type: TypeMediaEmbed, Required: true, Sites: []string{"spotify.com"}}, nil, ""},
		{"site stored, and renamed", ptr(video("spotify.com")), Field{Name: "clip", Type: TypeMediaEmbed, Sites: []string{"spotify.com"}}, map[string]string{"clip": "video"}, ""},
		{"site stored, the list changed", ptr(video("spotify.com")), video("spotify.com", "vimeo.com"), nil, `nothing can be embedded from "spotify.com". Sites that can be used: bandcamp.com, youtube.com, vimeo.com, soundcloud.com, tidal.com, qobuz.com`},
		{"site stored, taken out", ptr(video("spotify.com")), video(), nil, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			id := uuid.New()
			all := []Component{{ID: id, Name: "release", Kind: KindContentType}}
			if tc.stored != nil {
				all[0].Fields = []Field{*tc.stored}
			}
			err := CheckSettings(all, Component{ID: id, Name: "release", Kind: KindContentType, Fields: []Field{tc.f}}, SettingsInputs{Renamed: tc.renamed, ListHas: has})
			if tc.message == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			var se *SettingsError
			if !errors.As(err, &se) || len(se.Problems) != 1 || se.Problems[0].Field != tc.f.Name || se.Problems[0].Message != tc.message {
				t.Fatalf("err = %v, want one problem of %s: %s", err, tc.f.Name, tc.message)
			}
		})
	}
	// Without the lists there is nothing to compare with.
	if err := CheckComponent(nil, Component{Name: "release", Kind: KindContentType, Fields: []Field{genre(nil)}}); err != nil {
		t.Errorf("no lists: %v", err)
	}
}

func ptr[T any](v T) *T { return &v }

func TestCheckComponentNameKindAndFieldNames(t *testing.T) {
	tests := []struct {
		name string
		c    Component
		want []string
	}{
		{"valid", Component{Name: "article", Kind: KindNestable}, nil},
		{"no name", Component{Name: "", Kind: KindNestable}, []string{" name"}},
		{"bad name", Component{Name: "my-article", Kind: KindNestable}, []string{" name"}},
		{"reserved name", Component{Name: "documents", Kind: KindContentType}, []string{" name"}},
		{"unknown kind", Component{Name: "article", Kind: "page"}, []string{" kind"}},
		{"bad and repeated field names", Component{Name: "article", Kind: KindContentType, Fields: []Field{
			{Name: "9lives", Type: TypeString},
			{Name: "title", Type: TypeString},
			{Name: "title", Type: TypeText},
		}}, []string{"9lives name", "title name"}},
		{"a removed field's settings are not checked, its name is", Component{Name: "article", Kind: KindContentType, Fields: []Field{
			{Name: "old", Type: "table", Removed: true},
			{Name: "old", Type: TypeString},
		}}, []string{"old name"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := settingsOf(t, CheckComponent(settingsProject, tc.c))
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

// The component being saved replaces its stored form: a kind change counts,
// the stored kind does not.
func TestCheckComponentReplacesStoredForm(t *testing.T) {
	id := uuid.New()
	stored := Component{ID: id, Name: "box", Kind: KindNestable}
	all := []Component{stored, {Name: "page", Kind: KindContentType}}

	// box becomes a content type and holds a component field naming itself:
	// it is no longer nestable, so that is refused.
	next := Component{ID: id, Name: "box", Kind: KindContentType, Fields: []Field{
		{Name: "inner", Type: TypeComponent, Component: "box"},
	}}
	if got := settingsOf(t, CheckComponent(all, next)); !reflect.DeepEqual(got, []string{"inner component"}) {
		t.Fatalf("got %v", got)
	}

	// A new component (no id) does not replace anything: the stored nestable
	// box is still there to be named.
	fresh := Component{Name: "wrapper", Kind: KindContentType, Fields: []Field{
		{Name: "inner", Type: TypeComponent, Component: "box"},
	}}
	if err := CheckComponent(all, fresh); err != nil {
		t.Fatalf("fresh: %v", err)
	}

	// A component may name itself once saved as nestable.
	self := Component{ID: id, Name: "box", Kind: KindUniversal, Fields: []Field{
		{Name: "inner", Type: TypeComponent, Component: "box"},
	}}
	if err := CheckComponent(all, self); err != nil {
		t.Fatalf("self: %v", err)
	}
}

func TestSettingsErrorMessage(t *testing.T) {
	err := CheckComponent(nil, Component{Name: "", Kind: KindNestable, Fields: []Field{
		{Name: "n", Type: TypeNumber, Min: floatp(2), Max: floatp(1)},
	}})
	if err == nil {
		t.Fatal("want an error")
	}
	want := "schema: invalid component: a name is required; n the smallest value is larger than the largest"
	if err.Error() != want {
		t.Fatalf("Error() = %q\nwant      %q", err.Error(), want)
	}
}

// US-R228: the fewest and most files could be stored on any asset field before
// they were a rule. What is stored is let through as long as it is unchanged.
func TestStoredFileCountsAreLetThrough(t *testing.T) {
	id := uuid.New()
	files := func(several bool, fewest, most *int, help string) Field {
		return Field{Name: "photos", Type: TypeAsset, Multiple: several, MinItems: fewest, MaxItems: most, Help: help}
	}
	tests := map[string]struct {
		stored, saved Field
		ok            bool
	}{
		"one file, another setting changed":        {files(false, intp(2), intp(1), ""), files(false, intp(2), intp(1), "x"), true},
		"several, another setting changed":         {files(true, intp(-1), nil, ""), files(true, intp(-1), nil, "x"), true},
		"one file, a number changed":               {files(false, nil, intp(1), ""), files(false, nil, intp(2), ""), false},
		"several, a number changed to another bad": {files(true, intp(5), intp(1), ""), files(true, intp(4), intp(1), ""), false},
		"one file becomes several, numbers bad":    {files(false, intp(5), intp(1), ""), files(true, intp(5), intp(1), ""), false},
		"one file becomes several, numbers fit":    {files(false, intp(1), intp(5), ""), files(true, intp(1), intp(5), ""), true},
		"several becomes one, numbers kept":        {files(true, intp(1), intp(5), ""), files(false, intp(1), intp(5), ""), false},
		"several becomes one, numbers gone":        {files(true, intp(1), intp(5), ""), files(false, nil, nil, ""), true},
		"another type before":                      {Field{Name: "photos", Type: TypeBlocks, MinItems: intp(1)}, files(false, intp(1), nil, ""), false},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			c := Component{ID: id, Name: "album", Kind: KindContentType, Fields: []Field{tc.stored}}
			next := c
			next.Fields = []Field{tc.saved}
			if err := CheckComponent([]Component{c}, next); (err == nil) != tc.ok {
				t.Errorf("err = %v, want ok %t", err, tc.ok)
			}
		})
	}
}
