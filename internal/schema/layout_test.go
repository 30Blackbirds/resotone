package schema

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/30blackbirds/resotone/internal/testfake"
)

func TestCheckComponentLayoutSettings(t *testing.T) {
	text := func(name string, set func(*Field)) Field {
		f := Field{Name: name, Type: TypeString}
		if set != nil {
			set(&f)
		}
		return f
	}
	when := func(name, on string) Field { return text(name, func(f *Field) { f.ShowWhen = on }) }
	title := func(name string, typ FieldType) Field { return Field{Name: name, Type: typ, UseAsTitle: true} }

	tests := []struct {
		name   string
		fields []Field
		want   []string
	}{
		{"half width in a group", []Field{text("a", func(f *Field) { f.Width, f.Group = WidthHalf, "SEO" })}, nil},
		{"full width", []Field{text("a", func(f *Field) { f.Width = WidthFull })}, nil},
		{"unknown width", []Field{text("a", func(f *Field) { f.Width = "third" })}, []string{"a width"}},
		{"group with spaces around", []Field{text("a", func(f *Field) { f.Group = " SEO" })}, []string{"a group"}},
		{"group too long", []Field{text("a", func(f *Field) { f.Group = strings.Repeat("ø", maxGroupName+1) })}, []string{"a group"}},
		{"group as long as allowed", []Field{text("a", func(f *Field) { f.Group = strings.Repeat("ø", maxGroupName) })}, nil},

		{"text title", []Field{title("a", TypeString)}, nil},
		{"textarea title", []Field{title("a", TypeText)}, nil},
		{"number title", []Field{title("a", TypeNumber)}, nil},
		{"date title", []Field{title("a", TypeDate)}, nil},
		{"option title", []Field{{Name: "a", Type: TypeEnum, Options: []string{popValue}, UseAsTitle: true}}, nil},
		{"rich text title", []Field{title("a", TypeRichText)}, []string{"a useAsTitle"}},
		{"asset title", []Field{title("a", TypeAsset)}, []string{"a useAsTitle"}},
		{"two titles", []Field{title("a", TypeString), title("b", TypeString)}, []string{"b useAsTitle"}},
		{"a removed title does not count", []Field{{Name: "a", Type: TypeString, UseAsTitle: true, Removed: true}, title("b", TypeString)}, nil},

		{"condition on another field", []Field{text("a", nil), when("b", "a")}, nil},
		{"condition chain", []Field{text("a", nil), when("b", "a"), when("c", "b")}, nil},
		{"condition on itself", []Field{when("a", "a")}, []string{"a showWhen"}},
		{"condition on an unknown field", []Field{when("a", "nope")}, []string{"a showWhen"}},
		{"condition on a deleted field", []Field{{Name: "a", Type: TypeString, Removed: true}, when("b", "a")}, []string{"b showWhen"}},
		{"condition cycle of two", []Field{when("a", "b"), when("b", "a")}, []string{"a showWhen", "b showWhen"}},
		{"condition cycle of three", []Field{when("a", "b"), when("b", "c"), when("c", "a")}, []string{"a showWhen", "b showWhen", "c showWhen"}},
		{"a field leading into a cycle", []Field{when("a", "b"), when("b", "c"), when("c", "b")}, []string{"b showWhen", "c showWhen"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := Component{Name: "release", Kind: KindContentType, Fields: tt.fields}
			if got := settingsOf(t, CheckComponent(settingsProject, c)); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("problems = %v, want %v", got, tt.want)
			}
		})
	}
}

// US-R241: "is filled in" is the same test Required uses, and a hidden field
// breaks no rule, whatever it holds.
func TestHiddenFieldsBreakNoRule(t *testing.T) {
	video := Field{Name: "video", Type: TypeString, ShowWhen: "on", Required: true, MaxLength: intp(3)}
	tests := []struct {
		name string
		on   Field
		body string
		want []string
	}{
		{"condition absent", Field{Type: TypeString}, `{}`, nil},
		{"condition empty, value kept", Field{Type: TypeString}, `{"on":" ","video":"far too long"}`, nil},
		{"condition filled in", Field{Type: TypeString}, `{"on":"x"}`, []string{"video required"}},
		{"condition filled in, value checked", Field{Type: TypeString}, `{"on":"x","video":"far too long"}`, []string{"video maxLength"}},
		{"yes", Field{Type: TypeBoolean}, `{"on":true}`, []string{"video required"}},
		{"no is an answer", Field{Type: TypeBoolean}, `{"on":false}`, []string{"video required"}},
		{"not answered", Field{Type: TypeBoolean}, `{}`, nil},
		{"zero is a number", Field{Type: TypeNumber}, `{"on":0}`, []string{"video required"}},
		{"link without a target", Field{Type: TypeLink}, `{"on":{"kind":"url","target":" "}}`, nil},
		{"link with a target", Field{Type: TypeLink}, `{"on":{"kind":"url","target":"https://example.test"}}`, []string{"video required"}},
		{"asset without a file", Field{Type: TypeAsset}, `{"on":{"asset":"","alt":"x"}}`, nil},
		{"asset with a file", Field{Type: TypeAsset}, `{"on":{"asset":"img-alt"}}`, []string{"video required"}},
		{"translated, only the other language", Field{Type: TypeString, I18n: true}, `{"on":{"en":"x"}}`, nil},
		{"translated, default language", Field{Type: TypeString, I18n: true}, `{"on":{"da":"x"}}`, []string{"video required"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.on.Name = "on"
			c := &ruleCheck{opt: RuleOptions{DefaultLocale: "da", Lookups: testLookups}}
			c.fields([]Field{tt.on, video}, mustJSON(t, tt.body).(map[string]any), "")
			if got := rulesOf(c.problems); strings.Join(got, ",") != strings.Join(tt.want, ",") {
				t.Errorf("problems = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestVisibleFollowsTheWholeChain(t *testing.T) {
	f := func(name, on string) Field { return Field{Name: name, Type: TypeString, ShowWhen: on} }
	fields := []Field{f("a", ""), f("b", "a"), f("c", "b"), f("gone", "nope"), f("x", "y"), f("y", "x")}
	c := &ruleCheck{}
	// c keeps a value in b, but b itself is hidden while a is empty.
	got := c.visible(fields, map[string]any{"b": "kept", "x": "1", "y": "1"})
	want := map[string]bool{"a": true, "b": false, "c": false, "gone": true, "x": true, "y": true}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("visible = %v, want %v", got, want)
	}
	if got := c.visible(fields, map[string]any{"a": "1", "b": "1"}); !got["b"] || !got["c"] {
		t.Errorf("filled in chain = %v", got)
	}
}

// US-R229: the project's rule is a floor. Alone it is advice, which does not
// stop a publish; a field's own rule does.
func TestAltTextFloor(t *testing.T) {
	for _, tt := range []struct {
		name           string
		field, project bool
		value          string
		problem, stops bool
	}{
		{"no rule", false, false, `"img"`, false, false},
		{"field rule", true, false, `"img"`, true, true},
		{"project rule", false, true, `"img"`, true, false},
		{"both rules", true, true, `"img"`, true, true},
		{"file with alt text", true, true, `"img-alt"`, false, false},
		{"alt text on the value", true, true, `{"asset":"img","alt":"x"}`, false, false},
		{"not an image", true, true, `"pdf"`, false, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c := &ruleCheck{opt: RuleOptions{Lookups: testLookups, ProjectRequiresAlt: tt.project}}
			f := Field{Name: "image", Type: TypeAsset, RequireAlt: tt.field}
			c.fields([]Field{f}, map[string]any{"image": mustJSON(t, tt.value)}, "")
			if (len(c.problems) > 0) != tt.problem || Blocks(c.problems) != tt.stops {
				t.Fatalf("problems = %+v, want problem %v, stops %v", c.problems, tt.problem, tt.stops)
			}
			if tt.problem && c.problems[0].Asset != "img" {
				t.Errorf("asset = %q", c.problems[0].Asset)
			}
		})
	}
}

func TestTitleText(t *testing.T) {
	album := testfake.Album(0).Title
	quoted, _ := json.Marshal(album)
	for _, tt := range []struct {
		name string
		f    Field
		raw  string
		want string
	}{
		{"text", Field{Type: TypeString}, string(quoted), album},
		{"lines become one", Field{Type: TypeText}, `"a\n  b"`, "a b"},
		{"number", Field{Type: TypeNumber}, `2000000`, "2000000"},
		{"options", Field{Type: TypeEnum}, `["` + popValue + `","` + rockValue + `"]`, popValue + ", " + rockValue},
		{"translated", Field{Type: TypeString, I18n: true}, `{"da":"Havn","en":"Haven"}`, "Havn"},
		{"empty", Field{Type: TypeString}, `"  "`, ""},
		{"absent", Field{Type: TypeString}, ``, ""},
		{"null", Field{Type: TypeString}, `null`, ""},
		{"not JSON", Field{Type: TypeString}, `{`, ""},
	} {
		if got := TitleText(tt.f, json.RawMessage(tt.raw), "da"); got != tt.want {
			t.Errorf("%s: %q, want %q", tt.name, got, tt.want)
		}
	}
	if _, ok := MarkedTitle([]Field{{Name: "a"}, {Name: "b", UseAsTitle: true, Removed: true}}); ok {
		t.Error("a removed field is the title")
	}
}
