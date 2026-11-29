package query_test

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/30blackbirds/resotone/internal/query"
	"github.com/30blackbirds/resotone/internal/schema"
)

func registry(t *testing.T) *schema.Registry {
	t.Helper()
	r, err := schema.Load(os.DirFS("testdata/schema"))
	if err != nil {
		t.Fatalf("load fixture schema: %v", err)
	}
	return r
}

func bind(t *testing.T, src string) (*query.Filter, error) {
	t.Helper()
	e, err := query.Parse(src)
	if err != nil {
		return nil, err
	}
	return query.Bind(registry(t), "article", e)
}

// Every message the caller sees names the problem; none of them is a 500.
func TestFilterRejects(t *testing.T) {
	long := `kind == "` + strings.Repeat("x", query.MaxFilterBytes) + `"`
	many := strings.TrimSuffix(strings.Repeat(`order == 1 and `, query.MaxPredicates+1), " and ")
	deep := strings.Repeat("(", query.MaxDepth+1) + "order == 1" + strings.Repeat(")", query.MaxDepth+1)
	var vals []string
	for i := 0; i <= query.MaxInValues; i++ {
		vals = append(vals, `"x"`)
	}
	cases := []struct{ name, filter, want string }{
		{"unknown field", `nope == 1`, `unknown field "nope"`},
		{"unknown field is not sql", `slug; drop table x == 1`, `unexpected`},
		{"unknown nested field", `category.nope == 1`, `unknown field "nope"`},
		{"unknown item field", `links.nope == "x"`, `unknown field "nope"`},
		{"meta has no children", `slug.x == "a"`, `no fields below`},
		{"scalar has no children", `order.x == 1`, `no fields below`},
		{"string vs number", `kind == 1`, `quoted string`},
		{"number vs string", `order == "1"`, `number`},
		{"bool vs string", `featured == "true"`, `true or false`},
		{"enum value", `kind == "nope"`, `one of news, guide`},
		{"bad date", `day == "2026-13-45"`, `YYYY-MM-DD`},
		{"bad datetime", `at > "yesterday"`, `RFC 3339`},
		{"prefix on number", `order prefix "1"`, `does not take prefix`},
		{"contains on date", `day contains "2026"`, `does not take contains`},
		{"order on bool", `featured < true`, `does not take <`},
		{"order on reference", `category > "x"`, `does not take >`},
		{"equals on richtext", `notes == "x"`, `does not take ==`},
		{"equals on object array", `links == "x"`, `does not take ==`},
		{"single equals", `order = 1`, `use ==`},
		{"keyword as field", `and == 1`, `keyword`},
		{"unterminated", `kind == "news`, `unterminated`},
		{"missing value", `kind ==`, `expected a value`},
		{"unquoted string", `kind == news`, `expected a value`},
		{"trailing", `order == 1 order == 2`, `unexpected`},
		{"unclosed paren", `(order == 1`, `expected )`},
		{"bad list", `kind in "news"`, `expected [`},
		{"null in list", `order in [1, null]`, `null cannot be in a list`},
		{"empty list", `order in []`, `expected a value`},
		{"order with null", `order < null`, `cannot compare with null`},
		{"prefix needs string", `kind prefix 1`, `takes a string`},
		{"stray char", `order == 1 ;`, `unexpected character`},
		{"too long", long, `longer than`},
		{"too many", many, `more than`},
		{"too deep", deep, `nested more than`},
		{"long list", `kind in [` + strings.Join(vals, ",") + `]`, `at most`},
		{"too many hops", `category.parent.parent.parent.label == "x"`, `more than 3`},
		{"empty", `   `, `expected a field name`},
	}
	for _, c := range cases {
		_, err := bind(t, c.filter)
		if err == nil {
			t.Errorf("%s: %q was accepted", c.name, c.filter)
			continue
		}
		var qe *query.Error
		if !asQueryError(err, &qe) {
			t.Errorf("%s: error %v is not a *query.Error, so it would be a 500", c.name, err)
		} else if !strings.Contains(qe.Msg, c.want) {
			t.Errorf("%s: message %q lacks %q", c.name, qe.Msg, c.want)
		}
	}
}

func asQueryError(err error, target **query.Error) bool {
	qe, ok := err.(*query.Error) //nolint:errorlint // Parse and Bind return the type itself, never wrapped
	*target = qe
	return ok
}

func TestFilterAccepts(t *testing.T) {
	for _, f := range []string{
		`kind == "news"`, `kind != "news"`, `kind in ["news", "guide"]`, `kind not in ["news"]`,
		`order defined`, `order not defined`, `order == null`, `order != null`,
		`order <= 3 and order > -1.5`, `featured == true or featured == FALSE`,
		`headline prefix "F"`, `headline not contains "x"`, `tags == "go"`, `tags contains "g"`,
		`category.label == "News"`, `category.slug == 'news'`, `category.id == "abc"`,
		`links.label == "Home" and links.target.label == "X"`, `links.target.title == "t"`,
		`not (kind == "news" or order == 1)`, `NOT kind == "news" AND order IN [1]`,
		`day >= "2026-01-01"`, `day prefix "2026-03"`, `at < "2026-01-01"`, `at < "2026-01-01T10:00:00+02:00"`,
		`slug == "a\"b"`, `publishedAt defined`, `updatedAt > "2026-01-01"`, `cover defined`, `notes defined`,
		`tags defined`, `links defined`, `category.parent.parent.label == "x"`,
	} {
		if _, err := bind(t, f); err != nil {
			t.Errorf("%q: %v", f, err)
		}
	}
}

func TestBindNeedsSchema(t *testing.T) {
	e, _ := query.Parse(`kind == "news"`)
	if _, err := query.Bind(nil, "article", e); err == nil {
		t.Error("a filter without a schema must be refused, since its field names cannot be checked")
	}
	if _, err := query.Bind(registry(t), "nonesuch", e); err == nil {
		t.Error("a filter on an unknown content type must be refused")
	}
}

// The SQL a filter compiles to holds no caller text: a value that looks like SQL
// is a parameter, and a field name never survives binding unless the schema
// declares it.
func TestSQLCarriesNoCallerText(t *testing.T) {
	evil := `x'; drop table resonans_app.documents; --`
	f, err := bind(t, `kind == "news" or headline == "`+strings.ReplaceAll(evil, `"`, `\"`)+`" and links.label in ["`+evil+`"] and category.label contains "`+evil+`"`)
	if err != nil {
		t.Fatal(err)
	}
	b := query.NewBuilder(nil)
	sql := f.SQL(b, query.Locale{Want: "da", Default: "da"})
	for _, bad := range []string{"drop", "--", "x'", "evil"} {
		if strings.Contains(sql, bad) {
			t.Errorf("compiled SQL contains %q: %s", bad, sql)
		}
	}
	found := 0
	for _, a := range b.Args() {
		if s, ok := a.(string); ok && s == evil {
			found++
		}
	}
	if found != 3 {
		t.Errorf("the hostile value reached %d parameters, want 3 (as data)", found)
	}
}

func TestSortParse(t *testing.T) {
	reg := registry(t)
	for _, ok := range []string{"order", "-order", "order:nullsfirst", "-day:nullslast,slug", "kind,-order,headline,-at", "title", "-publishedAt"} {
		terms, err := query.ParseSort(ok)
		if err == nil {
			_, err = query.BindSort(reg, "article", terms)
		}
		if err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
	for _, bad := range []string{
		"", "nope", "order:sideways", "order,order", "a,b,c,d,e", "category.label", "tags", "links", "notes",
		"category", "cover", "slug;drop", "-", strings.Repeat("a", query.MaxSortBytes+1),
	} {
		terms, err := query.ParseSort(bad)
		if err == nil {
			_, err = query.BindSort(reg, "article", terms)
		}
		if err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
	if _, err := query.BindSort(nil, "article", nil); err == nil {
		t.Error("a sort without a schema must be refused")
	}
	if _, err := query.BindSort(reg, "nonesuch", nil); err == nil {
		t.Error("a sort on an unknown type must be refused")
	}
}

// The in-memory evaluator, on documents built by hand. The same language runs
// against both stores in internal/content with a larger corpus; this keeps the
// evaluator's own rules pinned in its own package.
func TestMatchAndLess(t *testing.T) {
	reg := registry(t)
	cat := query.Doc{ID: "c1", Slug: "news", Title: "News", Body: map[string]any{"label": "News"}}
	env := query.Env{
		Loc: query.Locale{Want: "en", Default: "da"},
		Lookup: func(typ, id string) (query.Doc, bool) {
			return cat, typ == "category" && id == "c1"
		},
	}
	at := time.Date(2026, 1, 5, 21, 30, 0, 0, time.UTC)
	doc := query.Doc{
		ID: "d1", Slug: "one", Title: "One", PublishedAt: &at,
		Body: map[string]any{
			"headline": map[string]any{"da": "Første"}, "kind": "news", "order": 2.0, "featured": true,
			"day": "2026-01-05", "at": "2026-01-05T23:30:00+02:00", "tags": []any{"go", "cms"},
			"category": "c1", "links": []any{map[string]any{"label": "Home", "target": "c1"}},
			"notes": map[string]any{"da": "x"},
		},
	}
	for _, c := range []struct {
		filter string
		want   bool
	}{
		{`kind == "news"`, true},
		{`kind != "news"`, false},
		{`kind in ["guide"]`, false},
		{`order > 1 and order <= 2`, true},
		{`order >= 3 or featured == true`, true},
		{`not (order == 2)`, false},
		{`headline == "Første"`, true},
		{`headline prefix "F"`, true},
		{`headline contains "ørs"`, true},
		{`notes defined`, true},
		{`cover defined`, false},
		{`day >= "2026-01-05"`, true},
		{`day prefix "2026-01"`, true},
		{`at == "2026-01-05T21:30:00Z"`, true},
		{`at > "2026-01-05T22:00:00Z"`, false},
		{`tags == "cms"`, true},
		{`tags != "cms"`, false},
		{`tags contains "o"`, true},
		{`tags defined`, true},
		{`category.label == "News"`, true},
		{`category.label != "News"`, false},
		{`category.parent defined`, false},
		{`links.label == "Home"`, true},
		{`links.target.label == "News"`, true},
		{`links defined`, true},
		{`slug == "one" and title == "One" and id == "d1"`, true},
		{`publishedAt >= "2026-01-05"`, true},
		{`updatedAt defined`, false},
		{`createdAt defined`, false},
		{`featured == true`, true},
		{`featured == false`, false},
	} {
		f, err := bind(t, c.filter)
		if err != nil {
			t.Errorf("%q: %v", c.filter, err)
			continue
		}
		if got := f.Match(doc, env); got != c.want {
			t.Errorf("%q = %v, want %v", c.filter, got, c.want)
		}
	}
	// A reference that cannot be looked up, or an environment with no lookup.
	f, _ := bind(t, `category.label == "News"`)
	if f.Match(doc, query.Env{Lookup: func(string, string) (query.Doc, bool) { return query.Doc{}, false }}) || f.Match(doc, query.Env{}) {
		t.Error("an unresolved reference matched")
	}

	a := query.Doc{ID: "a", Body: map[string]any{"order": 1.0, "kind": "x"}}
	b := query.Doc{ID: "b", Body: map[string]any{"order": 2.0, "kind": "x"}}
	none := query.Doc{ID: "c", Body: map[string]any{}}
	for _, c := range []struct {
		sort     string
		x, y     query.Doc
		xBeforeY bool
		descr    string
	}{
		{"order", a, b, true, "ascending"},
		{"-order", a, b, false, "descending"},
		{"order", b, none, true, "missing sorts last ascending"},
		{"-order", b, none, true, "missing sorts last descending"},
		{"-order:nullsfirst", b, none, false, "missing first on request"},
		{"kind,-order", b, a, true, "second key breaks a tie"},
		{"kind", a, b, true, "equal keys tie-break on id"},
		{"featured", none, none, false, "a document is not before itself"},
	} {
		terms, err := query.ParseSort(c.sort)
		if err != nil {
			t.Fatal(err)
		}
		s, err := query.BindSort(reg, "article", terms)
		if err != nil {
			t.Fatal(err)
		}
		if got := s.Less(c.x, c.y, env); got != c.xBeforeY {
			t.Errorf("sort=%s: %s: Less = %v, want %v", c.sort, c.descr, got, c.xBeforeY)
		}
	}
	// A missing value on both sides falls through to the next key.
	terms, _ := query.ParseSort("order,kind")
	s, _ := query.BindSort(reg, "article", terms)
	if !s.Less(query.Doc{ID: "x", Body: map[string]any{"kind": "a"}}, query.Doc{ID: "y", Body: map[string]any{"kind": "b"}}, env) {
		t.Error("two missing values must compare on the next key")
	}
}

func TestSortSQL(t *testing.T) {
	terms, _ := query.ParseSort("-order,title:nullsfirst,kind")
	s, err := query.BindSort(registry(t), "article", terms)
	if err != nil {
		t.Fatal(err)
	}
	b := query.NewBuilder(nil)
	got := s.SQL(b, query.Locale{Want: "da", Default: "da"})
	for _, want := range []string{"desc nulls last", "d.title asc nulls first", "d.id asc"} {
		if !strings.Contains(got, want) {
			t.Errorf("order by %q lacks %q", got, want)
		}
	}
	if strings.Contains(got, "order") && !strings.Contains(got, "$") {
		t.Errorf("a field name must be a bound parameter: %s", got)
	}
}

func TestErrorTextsAndLiterals(t *testing.T) {
	_, err := bind(t, `kind == 1`)
	if err.Error() == "" {
		t.Error("empty error text")
	}
	// A literal shown back to the caller is quoted, so it cannot pose as text.
	_, err = bind(t, "order == \"line\\nbreak\"")
	if err == nil || strings.Contains(err.Error(), "\n") {
		t.Errorf("error text %v", err)
	}
	if _, err := bind(t, `order == true`); err == nil || !strings.Contains(err.Error(), "true") {
		t.Errorf("%v", err)
	}
	if _, err := bind(t, `kind == 1.5`); err == nil || !strings.Contains(err.Error(), "1.5") {
		t.Errorf("%v", err)
	}
}
