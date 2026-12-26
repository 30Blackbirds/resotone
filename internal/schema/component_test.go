package schema

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/google/uuid"
)

func TestKind(t *testing.T) {
	tests := []struct {
		k                        Kind
		valid, document, nesting bool
	}{
		{KindContentType, true, true, false},
		{KindGlobal, true, true, false},
		{KindNestable, true, false, true},
		{KindUniversal, true, true, true},
		{"", false, false, false},
		{"page", false, false, false},
	}
	for _, tc := range tests {
		if tc.k.Valid() != tc.valid || tc.k.IsDocument() != tc.document || tc.k.IsNestable() != tc.nesting {
			t.Errorf("%q: Valid=%v IsDocument=%v IsNestable=%v", tc.k, tc.k.Valid(), tc.k.IsDocument(), tc.k.IsNestable())
		}
	}
	for _, k := range Kinds {
		if !k.Valid() {
			t.Errorf("Kinds lists invalid %q", k)
		}
	}
}

func TestCheckName(t *testing.T) {
	tests := []struct {
		s    string
		want error
	}{
		{"", ErrNameRequired},
		{"a", nil},
		{"camelCase", nil},
		{"snake_case_2", nil},
		{"A" + strings.Repeat("b", 63), nil},
		{"A" + strings.Repeat("b", 64), ErrNameInvalid},
		{"1abc", ErrNameInvalid},
		{"_abc", ErrNameInvalid},
		{"kebab-case", ErrNameInvalid},
		{"with space", ErrNameInvalid},
		{"æble", ErrNameInvalid},
	}
	for _, tc := range tests {
		if err := CheckName(tc.s); !errors.Is(err, tc.want) {
			t.Errorf("CheckName(%q) = %v, want %v", tc.s, err, tc.want)
		}
	}
}

func TestCheckComponentName(t *testing.T) {
	for _, s := range []string{"schema", "preview", "singleton", "documents"} {
		err := CheckComponentName(s, KindGlobal)
		if !errors.Is(err, ErrNameReserved) || !strings.Contains(err.Error(), s) {
			t.Errorf("CheckComponentName(%q) = %v, want ErrNameReserved", s, err)
		}
	}
	// Reserved words are exact: other casing is a different name.
	if err := CheckComponentName("Schema", KindContentType); err != nil {
		t.Errorf("Schema: %v", err)
	}
	// Only a global component's name may have dashes (US-R153).
	for _, k := range []Kind{KindContentType, KindNestable, KindUniversal} {
		if err := CheckComponentName("bad-name", k); !errors.Is(err, ErrNameInvalid) {
			t.Errorf("bad-name as a %s: %v", k, err)
		}
	}
	if err := CheckComponentName("top-menu", KindGlobal); err != nil {
		t.Errorf("top-menu: %v", err)
	}
	for _, s := range []string{"-menu", "top menu", "2-menu", "a" + strings.Repeat("-", 64)} {
		if err := CheckComponentName(s, KindGlobal); !errors.Is(err, ErrGlobalNameInvalid) {
			t.Errorf("%q as a global: %v", s, err)
		}
	}
	if err := CheckComponentName("", KindGlobal); !errors.Is(err, ErrNameRequired) {
		t.Errorf("no name: %v", err)
	}
	// A field may be called what a component may not.
	if err := CheckName("schema"); err != nil {
		t.Errorf("field named schema: %v", err)
	}
}

func buildModel() []Component {
	return []Component{
		{Name: "post", Kind: KindContentType, ListColumns: []string{"title"}, Version: 3, Fields: []Field{
			{Name: "title", Type: TypeString},
			{Name: "subtitle", Type: TypeString, Removed: true},
			{Name: "body", Type: TypeBlocks, Allow: []string{"hero", "card"}},
		}},
		{Name: "siteSettings", Kind: KindGlobal, Fields: []Field{{Name: "name", Type: TypeString}}},
		{Name: "hero", Kind: KindNestable, Fields: []Field{
			{Name: "heading", Type: TypeString},
			{Name: "kicker", Type: TypeString, Removed: true},
		}},
		{Name: "card", Kind: KindUniversal, Fields: []Field{{Name: "label", Type: TypeString}}},
	}
}

func TestBuild(t *testing.T) {
	comps := buildModel()
	r := Build(comps)

	post, ok := r.DocType("post")
	if !ok || post.Kind != KindContentType || post.Singleton || post.Slug != "" {
		t.Fatalf("post = %+v, %v", post, ok)
	}
	if names := fieldNames(post.Fields); !reflect.DeepEqual(names, []string{"title", "body"}) {
		t.Errorf("post fields = %v (removed field must be left out)", names)
	}
	if !reflect.DeepEqual(post.List.Columns, []string{"title"}) {
		t.Errorf("post list = %v", post.List.Columns)
	}
	if _, isBlock := r.Block("post"); isBlock {
		t.Error("a content type is not a block")
	}

	settings, ok := r.DocType("siteSettings")
	if !ok || !settings.Singleton || settings.Slug != "sitesettings" || settings.Kind != KindGlobal {
		t.Errorf("siteSettings = %+v, %v", settings, ok)
	}

	hero, ok := r.Block("hero")
	if !ok || hero.Kind != KindNestable || !reflect.DeepEqual(fieldNames(hero.Fields), []string{"heading"}) {
		t.Errorf("hero = %+v, %v", hero, ok)
	}
	if _, isDoc := r.DocType("hero"); isDoc {
		t.Error("a nestable component is not a document type")
	}

	if _, ok := r.DocType("card"); !ok {
		t.Error("universal card is a document type")
	}
	if _, ok := r.Block("card"); !ok {
		t.Error("universal card is a block")
	}

	if !r.isRemoved("post", "subtitle") || !r.isRemoved("hero", "kicker") || r.isRemoved("post", "title") {
		t.Error("removed fields not recorded")
	}
	if got := r.Components(); !reflect.DeepEqual(got, comps) {
		t.Errorf("Components() = %+v", got)
	}
	if len(Build(nil).DocTypes()) != 0 || Build(nil).Components() != nil {
		t.Error("an empty project has an empty registry")
	}
}

func TestMarkRemovedOnZeroRegistry(t *testing.T) {
	var r Registry
	r.markRemoved("post", "old")
	if !r.isRemoved("post", "old") {
		t.Fatal("markRemoved on a zero registry lost the mark")
	}
}

func fieldNames(fs []Field) []string {
	out := []string{}
	for _, f := range fs {
		out = append(out, f.Name)
	}
	return out
}

func TestModelFromComponents(t *testing.T) {
	comps := buildModel()
	comps = append(comps, Component{Name: "card", Kind: KindContentType}) // same name, other kind
	model := Build(comps).Model()

	var got []string
	for _, c := range model {
		got = append(got, c.Name+"/"+string(c.Kind))
	}
	want := []string{"card/content_type", "card/universal", "hero/nestable", "post/content_type", "siteSettings/global"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("order = %v, want %v", got, want)
	}
	for _, c := range model {
		for _, f := range c.Fields {
			if f.Removed {
				t.Errorf("%s.%s is removed but in the model", c.Name, f.Name)
			}
		}
	}
	if model[3].Version != 3 {
		t.Errorf("post version = %d", model[3].Version)
	}
	// The registry's own components keep their removed fields.
	if len(comps[0].Fields) != 3 {
		t.Error("Model changed the stored components")
	}
}

func TestModelFromYAML(t *testing.T) {
	r, err := Load(fstest.MapFS{
		"blocks.yaml":      {Data: []byte("blocks:\n  - name: quote\n    fields:\n      - { name: text, type: string }\n")},
		"types/post.yaml":  {Data: []byte("type: post\nlist:\n  columns: [title]\nfields:\n  - { name: title, type: string }\n")},
		"types/about.yaml": {Data: []byte("type: about\nsingleton: true\nfields:\n  - { name: text, type: text }\n")},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Components()) != 0 {
		t.Fatal("a YAML registry has no stored components")
	}
	model := r.Model()
	want := []Component{
		{Name: "about", Kind: KindGlobal, Fields: []Field{{Name: "text", Type: TypeText}}, Version: 1},
		{Name: "post", Kind: KindContentType, Fields: []Field{{Name: "title", Type: TypeString}}, ListColumns: []string{"title"}, Version: 1},
		{Name: "quote", Kind: KindNestable, Fields: []Field{{Name: "text", Type: TypeString}}, Version: 1},
	}
	if !reflect.DeepEqual(model, want) {
		t.Fatalf("Model() = %+v\nwant %+v", model, want)
	}
	if Empty().Model() != nil {
		t.Error("an empty registry has no model")
	}
}

func TestRegistryContext(t *testing.T) {
	r := Build(buildModel())
	if got := FromContext(WithRegistry(context.Background(), r)); got != r {
		t.Error("FromContext did not return the stored registry")
	}
	for name, ctx := range map[string]context.Context{
		"nothing stored": context.Background(),
		"nil stored":     WithRegistry(context.Background(), nil),
	} {
		got := FromContext(ctx)
		if got == nil || len(got.DocTypes()) != 0 || len(got.Blocks()) != 0 {
			t.Errorf("%s: want an empty registry, got %+v", name, got)
		}
	}
	got, err := Static{R: r}.Registry(context.Background(), uuid.New())
	if err != nil || got != r {
		t.Errorf("Static.Registry = %v, %v", got, err)
	}
}

// A removed field's value stays in stored bodies until the field is restored,
// so it is not an unknown field; any other unknown key still is.
func TestValidateDocumentKeepsRemovedValues(t *testing.T) {
	r := Build(buildModel())
	ok := []string{
		`{"title":"x","subtitle":"kept"}`,
		`{"title":"x","body":[{"_type":"hero","_key":"k1","heading":"h","kicker":"kept"}]}`,
	}
	for _, body := range ok {
		if err := ValidateDocument(r, "post", json.RawMessage(body)); err != nil {
			t.Errorf("%s: %v", body, err)
		}
	}
	bad := []string{
		`{"title":"x","teaser":"?"}`,
		// A field removed from hero is not removed from card.
		`{"title":"x","body":[{"_type":"card","_key":"k1","label":"l","kicker":"?"}]}`,
		// Nor from the document.
		`{"title":"x","kicker":"?"}`,
	}
	for _, body := range bad {
		if err := ValidateDocument(r, "post", json.RawMessage(body)); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: err = %v, want ErrInvalid", body, err)
		}
	}
	// And the rules ignore it: a removed field breaks no rule.
	ps, err := CheckRules(r, "post", json.RawMessage(ok[0]), RuleOptions{})
	if err != nil || len(ps) != 0 {
		t.Errorf("CheckRules = %v, %v", ps, err)
	}
}
