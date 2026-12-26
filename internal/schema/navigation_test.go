package schema

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/30blackbirds/resotone/internal/testfake"
)

// A navigation's items (US-R152). Labels and pages from rockfaker, seed 42.
var (
	navLabel = testfake.Venue(0).Name
	navPage  = "00000000-0000-0000-0000-0000000000aa"
	navURL   = "https://" + testfake.Organisation(0).Hostname + "/"
)

func navRegistry() *Registry { return Build([]Component{NewNavigation("Header")}) }

func navItem(key, label, kind, target string) map[string]any {
	return map[string]any{"_key": key, "label": label, "link": map[string]any{"kind": kind, "target": target}}
}

func navBody(t *testing.T, items ...any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(map[string]any{"items": items})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestNewNavigationIsAGlobalComponentWithItems(t *testing.T) {
	c := NewNavigation("Sidebar")
	if c.Kind != KindGlobal || !c.IsNavigation() || len(c.Fields) != 1 || c.Fields[0].Name != NavigationField || c.Fields[0].Type != TypeNavigation {
		t.Fatalf("navigation = %+v", c)
	}
	if err := CheckComponent(nil, c); err != nil {
		t.Fatalf("a new navigation breaks the component rules: %v", err)
	}
	// Not a navigation: another kind, or the field removed.
	other := c
	other.Kind = KindContentType
	if other.IsNavigation() {
		t.Error("a content type is not a navigation")
	}
	removed := NewNavigation("Sidebar")
	removed.Fields[0].Removed = true
	if removed.IsNavigation() {
		t.Error("a global without its navigation field is not a navigation")
	}
	if (Component{Name: "General", Kind: KindGlobal, Fields: []Field{{Name: "siteName", Type: TypeString}}}).IsNavigation() {
		t.Error("General is not a navigation")
	}
	// It is not offered in Add field; "Add navigation" makes it.
	if info, ok := FieldTypeOf(TypeNavigation); !ok || info.Offered {
		t.Errorf("navigation field type = %+v, %v", info, ok)
	}
}

// A navigation's name is a component name: letters, digits, dashes and
// underscores, starting with a letter (US-R153).
func TestANavigationNameIsAComponentName(t *testing.T) {
	for _, ok := range []string{"Header", "Footer", "Sidebar", "main_menu", "Menu2", "menu-x"} {
		if err := CheckComponent(nil, NewNavigation(ok)); err != nil {
			t.Errorf("%q refused: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "Side bar", "2nd", "-menu", "schema"} {
		if err := CheckComponent(nil, NewNavigation(bad)); err == nil {
			t.Errorf("%q allowed", bad)
		}
	}
}

func TestNavigationShape(t *testing.T) {
	r := navRegistry()
	good := navBody(t, navItem("a", navLabel, LinkPage, navPage), navItem("b", "", LinkURL, navURL))
	if err := ValidateDocument(r, "Header", good); err != nil {
		t.Fatalf("good items refused: %v", err)
	}
	for what, body := range map[string]string{
		"not a list":    `{"items":{}}`,
		"not an object": `{"items":["x"]}`,
		"no _key":       `{"items":[{"label":"x","link":{"kind":"url","target":"x"}}]}`,
		"twice _key":    `{"items":[{"_key":"a","label":"x","link":{"kind":"url","target":"x"}},{"_key":"a","label":"y","link":{"kind":"url","target":"x"}}]}`,
		"label number":  `{"items":[{"_key":"a","label":1,"link":{"kind":"url","target":"x"}}]}`,
		"no link":       `{"items":[{"_key":"a","label":"x"}]}`,
		"bad link kind": `{"items":[{"_key":"a","label":"x","link":{"kind":"phone","target":"x"}}]}`,
		"children":      `{"items":[{"_key":"a","label":"x","link":{"kind":"url","target":"x"},"children":[]}]}`,
	} {
		if err := ValidateDocument(r, "Header", json.RawMessage(body)); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: err = %v, want ErrInvalid", what, err)
		}
	}
	// No default value on a navigation field.
	c := NewNavigation("Header")
	c.Fields[0].Default = json.RawMessage(`[]`)
	if err := CheckComponent(nil, c); err == nil || !strings.Contains(err.Error(), "default") {
		t.Errorf("default allowed: %v", err)
	}
}

// stubLookups knows one page.
type stubLookups struct{ page string }

func (s stubLookups) Document(id string) (string, bool) { return "page", id == s.page }
func (stubLookups) Asset(string) (string, bool, bool)   { return "", false, false }
func (stubLookups) ListHas(string, string) bool         { return false }

func TestNavigationRules(t *testing.T) {
	r := navRegistry()
	opts := RuleOptions{Lookups: stubLookups{page: navPage}}
	check := func(items ...any) []Problem {
		t.Helper()
		problems, err := CheckRules(r, "Header", navBody(t, items...), opts)
		if err != nil {
			t.Fatal(err)
		}
		return problems
	}
	if p := check(navItem("a", navLabel, LinkPage, navPage), navItem("b", navLabel, LinkURL, navURL)); len(p) != 0 {
		t.Fatalf("good items: %+v", p)
	}
	rules := func(p []Problem) string {
		var out []string
		for _, x := range p {
			out = append(out, x.Path+":"+x.Rule)
		}
		return strings.Join(out, ",")
	}
	cases := map[string]struct {
		item any
		want string
	}{
		"empty label":   {navItem("a", " ", LinkURL, navURL), "items[0].label:required"},
		"bad address":   {navItem("a", navLabel, LinkURL, "not an address"), "items[0].link:linkTarget"},
		"missing page":  {navItem("a", navLabel, LinkPage, "00000000-0000-0000-0000-0000000000bb"), "items[0].link:linkTarget"},
		"email link":    {navItem("a", navLabel, LinkEmail, "x@example.test"), "items[0].link:linkKind"},
		"empty address": {navItem("a", navLabel, LinkURL, ""), "items[0].link:required"},
	}
	for what, tc := range cases {
		if got := rules(check(tc.item)); got != tc.want {
			t.Errorf("%s: problems %q, want %q", what, got, tc.want)
		}
	}

	// At save, only a bad address or a missing page is refused (US-R152); an
	// empty label blocks publishing only.
	c := NewNavigation("Header")
	all := check(cases["empty label"].item, cases["bad address"].item, cases["missing page"].item, cases["email link"].item)
	if got := rules(NavigationProblems(c, all)); got != "items[1].link:linkTarget,items[2].link:linkTarget,items[3].link:linkKind" {
		t.Errorf("save problems = %q", got)
	}
	if got := NavigationProblems(Component{Kind: KindGlobal}, all); len(got) != 0 {
		t.Errorf("a component with no navigation field has save problems: %+v", got)
	}
}
