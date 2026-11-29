package content

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/query"
	"github.com/30blackbirds/resotone/internal/schema"
)

// The cases below run against every Store: the in-memory one here, Postgres in
// the integration cell. Two implementations of one filter language agree only if
// the same cases pass on both.

func queryRegistry(t *testing.T) *schema.Registry {
	t.Helper()
	r, err := schema.Load(os.DirFS("../query/testdata/schema"))
	if err != nil {
		t.Fatalf("load fixture schema: %v", err)
	}
	return r
}

type queryFixture struct {
	reg           *schema.Registry
	tenant, other uuid.UUID
	ids           map[string]uuid.UUID // slug -> id, tenant only
}

func seedQueryCorpus(t *testing.T, s Store) queryFixture {
	t.Helper()
	ctx := context.Background()
	fx := queryFixture{
		reg: queryRegistry(t), tenant: uuid.New(), other: uuid.New(), ids: map[string]uuid.UUID{},
	}
	mk := func(tenant uuid.UUID, typ, slug, body string, publish bool) Document {
		t.Helper()
		d, err := s.Create(ctx, tenant, CreateInput{Type: typ, Slug: slug, Title: "T " + slug, Body: []byte(body)})
		if err != nil {
			t.Fatalf("create %s: %v", slug, err)
		}
		if publish {
			if d, err = s.Publish(ctx, tenant, d.ID); err != nil {
				t.Fatalf("publish %s: %v", slug, err)
			}
		}
		if tenant == fx.tenant {
			fx.ids[slug] = d.ID
		}
		return d
	}
	news := mk(fx.tenant, "category", "news", `{"label":"News"}`, true)
	guides := mk(fx.tenant, "category", "guides", `{"label":"Guides","parent":"`+news.ID.String()+`"}`, true)
	draftCat := mk(fx.tenant, "category", "draft-cat", `{"label":"Draft"}`, false)
	goneCat := mk(fx.tenant, "category", "gone-cat", `{"label":"Gone"}`, true)
	if _, err := s.SoftDelete(ctx, fx.tenant, goneCat.ID); err != nil {
		t.Fatal(err)
	}
	nid, gid, did := news.ID.String(), guides.ID.String(), draftCat.ID.String()

	mk(fx.tenant, "article", "a1", `{"headline":{"da":"Første","en":"First"},"lang":"da","kind":"news","order":1,
		"featured":true,"day":"2026-03-10","at":"2026-03-10T08:00:00Z","tags":["go","cms"],"category":"`+nid+`",
		"links":[{"label":"Home","target":"`+nid+`"},{"label":"Docs","target":"`+gid+`"}],"notes":{"da":"x"}}`, true)
	mk(fx.tenant, "article", "a2", `{"headline":{"da":"Anden"},"lang":"da","kind":"guide","order":2,
		"featured":false,"day":"2026-01-05","at":"2026-01-05T23:30:00+02:00","tags":["go"],"category":"`+gid+`","links":[]}`, true)
	mk(fx.tenant, "article", "a3", `{"headline":{"en":"Third"},"lang":"en","kind":"news","featured":true,
		"day":"2026-12-01","category":"`+did+`","links":[{"label":"Home"}]}`, true)
	mk(fx.tenant, "article", "a4", `{"headline":{"da":"Fjerde"},"lang":"da","kind":"guide","order":10,
		"day":"2025-06-30","at":"2025-06-30T10:00:00Z","tags":["cms","ops"],"cover":"asset-1","category":"`+goneCat.ID.String()+`"}`, true)
	mk(fx.tenant, "article", "a5-draft", `{"kind":"news","lang":"da"}`, false)
	gone := mk(fx.tenant, "article", "a6-deleted", `{"kind":"news","lang":"da"}`, true)
	if _, err := s.SoftDelete(ctx, fx.tenant, gone.ID); err != nil {
		t.Fatal(err)
	}
	// Another tenant: an article whose category is THIS tenant's "news".
	mk(fx.other, "article", "b1", `{"kind":"news","lang":"da","category":"`+nid+`","order":1}`, true)
	return fx
}

type filterCase struct {
	name, filter, locale string
	want                 []string
}

var filterCases = []filterCase{
	{"eq", `kind == "news"`, "", []string{"a1", "a3"}},
	{"ne counts a missing field", `kind != "news"`, "", []string{"a2", "a4"}},
	{"in", `kind in ["news", "guide"]`, "", []string{"a1", "a2", "a3", "a4"}},
	{"not in", `kind not in ["news"]`, "", []string{"a2", "a4"}},
	{"and", `lang == "da" and featured == true`, "", []string{"a1"}},
	{"or", `lang == "en" or order >= 10`, "", []string{"a3", "a4"}},
	{"not", `not (kind == "news")`, "", []string{"a2", "a4"}},
	{"precedence: and binds tighter", `kind == "guide" or kind == "news" and order == 1`, "", []string{"a1", "a2", "a4"}},
	{"defined", `order defined`, "", []string{"a1", "a2", "a4"}},
	{"not defined", `order not defined`, "", []string{"a3"}},
	{"eq null", `order == null`, "", []string{"a3"}},
	{"ne null", `order != null`, "", []string{"a1", "a2", "a4"}},
	{"lt skips missing", `order < 2`, "", []string{"a1"}},
	{"range", `order > 1 and order < 10`, "", []string{"a2"}},
	{"number in", `order in [1, 10]`, "", []string{"a1", "a4"}},
	{"boolean", `featured == false`, "", []string{"a2"}},
	{"boolean ne", `featured != true`, "", []string{"a2", "a4"}},
	{"i18n default locale", `headline == "Første"`, "da", []string{"a1"}},
	{"i18n other locale", `headline == "First"`, "en", []string{"a1"}},
	{"i18n only in en", `headline == "Third"`, "en", []string{"a3"}},
	{"i18n falls back to default", `headline == "Anden"`, "en", []string{"a2"}},
	{"i18n no fallback to other locale", `headline == "Third"`, "da", nil},
	{"i18n prefix", `headline prefix "F"`, "da", []string{"a1", "a4"}},
	{"i18n contains", `headline contains "nd"`, "da", []string{"a2"}},
	{"i18n defined", `headline defined`, "da", []string{"a1", "a2", "a4"}},
	{"richtext defined by locale", `notes defined`, "da", []string{"a1"}},
	{"richtext not defined in other locale", `notes defined`, "en", []string{"a1"}},
	{"date range", `day >= "2026-01-01" and day < "2026-06-01"`, "", []string{"a1", "a2"}},
	{"date prefix", `day prefix "2026"`, "", []string{"a1", "a2", "a3"}},
	{"date eq", `day == "2026-12-01"`, "", []string{"a3"}},
	{"datetime is an instant not text", `at > "2026-01-05T22:00:00Z"`, "", []string{"a1"}},
	{"datetime offset", `at < "2026-01-05T21:31:00Z" and at > "2026-01-05T21:29:00Z"`, "", []string{"a2"}},
	{"datetime vs date", `at >= "2026-01-01"`, "", []string{"a1", "a2"}},
	{"datetime defined", `at not defined`, "", []string{"a3"}},
	{"string list eq", `tags == "go"`, "", []string{"a1", "a2"}},
	{"string list ne is none-of", `tags != "go"`, "", []string{"a3", "a4"}},
	{"string list in", `tags in ["ops", "x"]`, "", []string{"a4"}},
	{"string list contains", `tags contains "m"`, "", []string{"a1", "a4"}},
	{"string list defined", `tags defined`, "", []string{"a1", "a2", "a4"}},
	{"string list not defined", `tags not defined`, "", []string{"a3"}},
	{"reference by id", `category == "{news}"`, "", []string{"a1"}},
	{"reference field", `category.label == "News"`, "", []string{"a1"}},
	{"reference slug", `category.slug == "guides"`, "", []string{"a2"}},
	{"reference to draft never matches", `category.label == "Draft"`, "", nil},
	{"reference ne includes unresolved", `category.label != "News"`, "", []string{"a2", "a3", "a4"}},
	{"reference to deleted never matches", `category.label == "Gone"`, "", nil},
	{"reference defined is the field", `category defined`, "", []string{"a1", "a2", "a3", "a4"}},
	{"reference chain", `category.parent.label == "News"`, "", []string{"a2"}},
	{"reference meta", `category.title == "T news"`, "", []string{"a1"}},
	{"unknown target", `category.slug == "nope"`, "", nil},
	{"array items", `links.label == "Home"`, "", []string{"a1", "a3"}},
	{"array items none", `links.label != "Home"`, "", []string{"a2", "a4"}},
	{"array item reference", `links.target.label == "Guides"`, "", []string{"a1"}},
	{"array item reference defined", `links.target defined`, "", []string{"a1"}},
	{"array defined is non-empty", `links defined`, "", []string{"a1", "a3"}},
	{"meta slug", `slug in ["a1", "a2"]`, "", []string{"a1", "a2"}},
	{"meta slug prefix", `slug prefix "a"`, "", []string{"a1", "a2", "a3", "a4"}},
	{"meta id", `id == "{a3}"`, "", []string{"a3"}},
	{"meta id upper case", `id == "{A3}"`, "", []string{"a3"}},
	{"meta title", `title == "T a2"`, "", []string{"a2"}},
	{"meta publishedAt", `publishedAt defined`, "", []string{"a1", "a2", "a3", "a4"}},
	{"asset defined", `cover defined`, "", []string{"a4"}},
	{"value that looks like sql", `lang == "da'; drop table resonans_app.documents; --"`, "", nil},
	{"escaped quote", `lang == "d\"a"`, "", nil},
	{"contains is not a pattern", `slug contains "%"`, "", nil},
	{"prefix is not a pattern", `slug prefix "_"`, "", nil},
}

func expand(fx queryFixture, s string) string {
	for slug, id := range fx.ids {
		s = strings.ReplaceAll(s, "{"+slug+"}", id.String())
		s = strings.ReplaceAll(s, "{"+strings.ToUpper(slug)+"}", strings.ToUpper(id.String()))
	}
	return s
}

func slugsOf(docs []Document) []string {
	out := make([]string, 0, len(docs))
	for _, d := range docs {
		out = append(out, d.Slug)
	}
	return out
}

func boundFilter(t *testing.T, reg *schema.Registry, src string) *query.Filter {
	t.Helper()
	e, err := query.Parse(src)
	if err != nil {
		t.Fatalf("parse %q: %v", src, err)
	}
	f, err := query.Bind(reg, "article", e)
	if err != nil {
		t.Fatalf("bind %q: %v", src, err)
	}
	return f
}

func runFilterCases(t *testing.T, s Store, fx queryFixture) {
	t.Helper()
	ctx := context.Background()
	for _, c := range filterCases {
		t.Run(c.name, func(t *testing.T) {
			loc := c.locale
			if loc == "" {
				loc = "da"
			}
			lf := ListFilter{
				Type: "article", Status: StatusPublished, Order: OrderPublished,
				Where:  boundFilter(t, fx.reg, expand(fx, c.filter)),
				Locale: query.Locale{Want: loc, Default: "da"},
			}
			docs, err := s.List(ctx, fx.tenant, lf)
			if err != nil {
				t.Fatalf("list: %v", err)
			}
			got := slugsOf(docs)
			slices.Sort(got)
			if !slices.Equal(got, c.want) && (len(got) != 0 || len(c.want) != 0) {
				t.Errorf("%s\n got %v\nwant %v", c.filter, got, c.want)
			}
			n, err := s.Count(ctx, fx.tenant, lf)
			if err != nil || n != len(c.want) {
				t.Errorf("count = %d, %v; want %d", n, err, len(c.want))
			}
		})
	}
}

var sortCases = []struct {
	name, sort string
	want       []string
}{
	{"asc, missing last", "order", []string{"a1", "a2", "a4", "a3"}},
	{"desc, missing still last", "-order", []string{"a4", "a2", "a1", "a3"}},
	{"desc, missing first", "-order:nullsfirst", []string{"a3", "a4", "a2", "a1"}},
	{"asc, missing first", "order:nullsfirst", []string{"a3", "a1", "a2", "a4"}},
	{"two keys", "kind,-order", []string{"a4", "a2", "a1", "a3"}},
	{"date", "day", []string{"a4", "a2", "a1", "a3"}},
	{"datetime is an instant", "-at", []string{"a1", "a2", "a4", "a3"}},
	{"slug", "-slug", []string{"a4", "a3", "a2", "a1"}},
	{"meta title", "title", []string{"a1", "a2", "a3", "a4"}},
	{"boolean then slug", "featured,slug", []string{"a2", "a1", "a3", "a4"}},
	{"i18n by locale", "-headline", []string{"a1", "a4", "a2", "a3"}},
}

func runSortCases(t *testing.T, s Store, fx queryFixture) {
	t.Helper()
	ctx := context.Background()
	for _, c := range sortCases {
		t.Run(c.name, func(t *testing.T) {
			terms, err := query.ParseSort(c.sort)
			if err != nil {
				t.Fatal(err)
			}
			srt, err := query.BindSort(fx.reg, "article", terms)
			if err != nil {
				t.Fatal(err)
			}
			lf := ListFilter{
				Type: "article", Status: StatusPublished, Sort: srt,
				Locale: query.Locale{Want: "da", Default: "da"},
			}
			docs, err := s.List(ctx, fx.tenant, lf)
			if err != nil {
				t.Fatal(err)
			}
			if got := slugsOf(docs); !slices.Equal(got, c.want) {
				t.Errorf("sort=%s\n got %v\nwant %v", c.sort, got, c.want)
			}
		})
	}
	// offset and limit slice the sorted, filtered list; Count ignores them.
	terms, _ := query.ParseSort("slug")
	srt, _ := query.BindSort(fx.reg, "article", terms)
	base := ListFilter{
		Type: "article", Status: StatusPublished, Sort: srt, Where: boundFilter(t, fx.reg, `lang == "da"`),
		Locale: query.Locale{Want: "da", Default: "da"},
	}
	for _, c := range []struct {
		offset, limit int
		want          []string
	}{
		{0, 0, []string{"a1", "a2", "a4"}},
		{1, 0, []string{"a2", "a4"}},
		{1, 1, []string{"a2"}},
		{2, 5, []string{"a4"}},
		{3, 5, []string{}},
		{99, 5, []string{}},
	} {
		lf := base
		lf.Offset, lf.Limit = c.offset, c.limit
		docs, err := s.List(ctx, fx.tenant, lf)
		if err != nil || !slices.Equal(slugsOf(docs), c.want) {
			t.Errorf("offset %d limit %d: got %v, %v; want %v", c.offset, c.limit, slugsOf(docs), err, c.want)
		}
		if n, err := s.Count(ctx, fx.tenant, lf); err != nil || n != 3 {
			t.Errorf("offset %d limit %d: count = %d, %v; want 3", c.offset, c.limit, n, err)
		}
	}
}

func runTenantCases(t *testing.T, s Store, fx queryFixture) {
	t.Helper()
	ctx := context.Background()
	loc := query.Locale{Want: "da", Default: "da"}
	// The other tenant's b1 points at this tenant's published "news" category.
	// It must not resolve there, and this tenant must not see b1.
	for _, tenant := range []uuid.UUID{fx.tenant, fx.other} {
		lf := ListFilter{
			Type: "article", Status: StatusPublished, Locale: loc,
			Where: boundFilter(t, fx.reg, `category.label == "News"`),
		}
		docs, err := s.List(ctx, tenant, lf)
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"a1"}
		if tenant == fx.other {
			want = nil // b1 holds the id, but the category is not its tenant's
		}
		if got := slugsOf(docs); !slices.Equal(got, want) && (len(got) != 0 || len(want) != 0) {
			t.Errorf("tenant %s: category.label == News gave %v, want %v", tenant, got, want)
		}
	}
	lf := ListFilter{Type: "article", Status: StatusPublished, Locale: loc, Where: boundFilter(t, fx.reg, `kind == "news"`)}
	docs, err := s.List(ctx, fx.other, lf)
	if err != nil || !slices.Equal(slugsOf(docs), []string{"b1"}) {
		t.Errorf("other tenant sees %v, %v; want only b1", slugsOf(docs), err)
	}
	if n, _ := s.Count(ctx, fx.other, lf); n != 1 {
		t.Errorf("other tenant count = %d, want 1", n)
	}
}

func TestMemoryStoreQuery(t *testing.T) {
	s := NewMemoryStore()
	fx := seedQueryCorpus(t, s)
	t.Run("filter", func(t *testing.T) { runFilterCases(t, s, fx) })
	t.Run("sort", func(t *testing.T) { runSortCases(t, s, fx) })
	t.Run("tenant", func(t *testing.T) { runTenantCases(t, s, fx) })
}
