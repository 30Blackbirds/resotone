package delivery

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/schema"
)

// queryRouter serves a small blog-like schema (internal/query/testdata) with
// four published articles for tenant A, one draft, and one article for tenant B.
func queryRouter(t *testing.T) (http.Handler, *content.MemoryStore) {
	t.Helper()
	r, err := schema.Load(os.DirFS("../query/testdata/schema"))
	if err != nil {
		t.Fatal(err)
	}
	s := content.NewMemoryStore()
	ctx := context.Background()
	mk := func(tenant uuid.UUID, typ, slug, body string, publish bool) content.Document {
		t.Helper()
		d, err := s.Create(ctx, tenant, content.CreateInput{Type: typ, Slug: slug, Title: "T " + slug, Body: []byte(body)})
		if err != nil {
			t.Fatal(err)
		}
		if publish {
			if d, err = s.Publish(ctx, tenant, d.ID); err != nil {
				t.Fatal(err)
			}
		}
		return d
	}
	news := mk(tenantA, "category", "news", `{"label":"News"}`, true)
	mk(tenantA, "article", "a1", `{"headline":{"da":"Første","en":"First"},"kind":"news","order":1,"category":"`+news.ID.String()+`"}`, true)
	mk(tenantA, "article", "a2", `{"headline":{"da":"Anden"},"kind":"guide","order":2}`, true)
	mk(tenantA, "article", "a3", `{"headline":{"en":"Third"},"kind":"news"}`, true)
	mk(tenantA, "article", "a4", `{"headline":{"da":"Fjerde"},"kind":"guide","order":10}`, true)
	mk(tenantA, "article", "draft", `{"kind":"news","order":0}`, false)
	mk(tenantB, "article", "b1", `{"kind":"news","order":1,"category":"`+news.ID.String()+`"}`, true)
	return NewRouter(Deps{Store: s, Schemas: schema.Static{R: r}, TrustHeaderWithoutToken: true}), s
}

type catalogResp struct {
	Items      []map[string]any `json:"items"`
	Truncated  bool             `json:"truncated"`
	NextCursor string           `json:"nextCursor"`
	NextOffset *int             `json:"nextOffset"`
	Total      *int             `json:"total"`
}

func list(t *testing.T, h http.Handler, tenant uuid.UUID, rawQuery string) (catalogResp, *httptest.ResponseRecorder) {
	t.Helper()
	rec := get(h, "/delivery/v1/article?"+rawQuery, "", tenant.String())
	var out catalogResp
	if rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode: %v", err)
		}
	}
	return out, rec
}

func slugList(r catalogResp) []string {
	var out []string
	for _, it := range r.Items {
		out = append(out, it["slug"].(string))
	}
	return out
}

func q(kv ...string) string {
	v := url.Values{}
	for i := 0; i < len(kv); i += 2 {
		v.Add(kv[i], kv[i+1])
	}
	return v.Encode()
}

func TestListFilterSortOffsetTotal(t *testing.T) {
	h, _ := queryRouter(t)

	t.Run("filter keeps published documents of the tenant that match", func(t *testing.T) {
		got, rec := list(t, h, tenantA, q("filter", `kind == "news"`, "sort", "slug"))
		if rec.Code != 200 || !slices.Equal(slugList(got), []string{"a1", "a3"}) {
			t.Fatalf("%d %v", rec.Code, slugList(got))
		}
	})
	t.Run("the drafts and the other tenant never appear", func(t *testing.T) {
		got, _ := list(t, h, tenantA, q("filter", `order >= 0`, "sort", "slug"))
		if !slices.Equal(slugList(got), []string{"a1", "a2", "a4"}) {
			t.Fatalf("%v", slugList(got))
		}
		other, _ := list(t, h, tenantB, q("filter", `category.label == "News"`))
		if len(other.Items) != 0 {
			t.Fatalf("tenant B resolved tenant A's category: %v", slugList(other))
		}
		own, _ := list(t, h, tenantB, q("filter", `kind == "news"`))
		if !slices.Equal(slugList(own), []string{"b1"}) {
			t.Fatalf("tenant B sees %v", slugList(own))
		}
	})
	t.Run("filter through a reference", func(t *testing.T) {
		got, _ := list(t, h, tenantA, q("filter", `category.label == "News"`))
		if !slices.Equal(slugList(got), []string{"a1"}) {
			t.Fatalf("%v", slugList(got))
		}
	})
	t.Run("locale decides what an i18n filter reads", func(t *testing.T) {
		da, _ := list(t, h, tenantA, q("filter", `headline == "Første"`, "locale", "da"))
		en, _ := list(t, h, tenantA, q("filter", `headline == "First"`, "locale", "en"))
		mixed, _ := list(t, h, tenantA, q("filter", `headline == "First"`, "locale", "da"))
		if len(da.Items) != 1 || len(en.Items) != 1 || len(mixed.Items) != 0 {
			t.Fatalf("da=%v en=%v mixed=%v", slugList(da), slugList(en), slugList(mixed))
		}
	})
	t.Run("sorted paging by offset", func(t *testing.T) {
		p1, _ := list(t, h, tenantA, q("sort", "-order", "limit", "2", "total", "true"))
		if !slices.Equal(slugList(p1), []string{"a4", "a2"}) || p1.NextOffset == nil || *p1.NextOffset != 2 ||
			p1.NextCursor != "" || !p1.Truncated || p1.Total == nil || *p1.Total != 4 {
			t.Fatalf("page 1: %v next=%v cursor=%q total=%v", slugList(p1), p1.NextOffset, p1.NextCursor, p1.Total)
		}
		p2, _ := list(t, h, tenantA, q("sort", "-order", "limit", "2", "offset", "2", "total", "true"))
		if !slices.Equal(slugList(p2), []string{"a1", "a3"}) || p2.NextOffset != nil || p2.Truncated || *p2.Total != 4 {
			t.Fatalf("page 2: %v next=%v total=%v", slugList(p2), p2.NextOffset, p2.Total)
		}
		beyond, _ := list(t, h, tenantA, q("sort", "slug", "offset", "50"))
		if len(beyond.Items) != 0 || beyond.NextOffset != nil {
			t.Fatalf("beyond the end: %v", slugList(beyond))
		}
	})
	t.Run("total counts the filtered list, not the page", func(t *testing.T) {
		got, _ := list(t, h, tenantA, q("filter", `kind == "guide"`, "limit", "1", "total", "1"))
		if len(got.Items) != 1 || got.Total == nil || *got.Total != 2 {
			t.Fatalf("items=%d total=%v", len(got.Items), got.Total)
		}
	})
	t.Run("the cursor still pages a filtered list in the default order", func(t *testing.T) {
		p1, _ := list(t, h, tenantA, q("filter", `kind == "guide" or kind == "news"`, "limit", "3"))
		if len(p1.Items) != 3 || p1.NextCursor == "" || p1.NextOffset != nil {
			t.Fatalf("page 1: %v cursor=%q", slugList(p1), p1.NextCursor)
		}
		p2, rec := list(t, h, tenantA, q("filter", `kind == "guide" or kind == "news"`, "limit", "3", "cursor", p1.NextCursor))
		if rec.Code != 200 || len(p2.Items) != 1 || p2.NextCursor != "" {
			t.Fatalf("page 2: %d %v", rec.Code, slugList(p2))
		}
	})
}

func TestListDefaultResponseIsUnchanged(t *testing.T) {
	h, _ := queryRouter(t)
	rec := get(h, "/delivery/v1/article", "", tenantA.String())
	var raw map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"total", "nextOffset", "nextCursor"} {
		if _, has := raw[k]; has {
			t.Errorf("a request with no new parameter got %q", k)
		}
	}
	want := bodyETag(rec.Body.Bytes(), "da", "da", "", "")
	if rec.Header().Get("ETag") != want {
		t.Errorf("ETag changed for a request that uses no new parameter: %s, want %s", rec.Header().Get("ETag"), want)
	}
}

func TestListQueryETag(t *testing.T) {
	h, _ := queryRouter(t)
	path := "/delivery/v1/article?" + q("filter", `kind == "news"`, "sort", "slug")
	first := get(h, path, "", tenantA.String())
	etag := first.Header().Get("ETag")
	if first.Code != 200 || etag == "" {
		t.Fatalf("%d %q", first.Code, etag)
	}
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Header.Set("X-Scope-OrgID", tenantA.String())
	req.Header.Set("If-None-Match", etag)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotModified {
		t.Errorf("same query with its ETag = %d, want 304", rec.Code)
	}
	other := get(h, "/delivery/v1/article?"+q("filter", `kind == "guide"`, "sort", "slug"), "", tenantA.String())
	if other.Header().Get("ETag") == etag {
		t.Error("two different filters share an ETag")
	}
}

func TestListQueryRejected(t *testing.T) {
	h, _ := queryRouter(t)
	page, _ := list(t, h, tenantA, "limit=1")
	cur := page.NextCursor
	cases := []struct{ name, query, want string }{
		{"unknown field", q("filter", `nope == 1`), "unknown field"},
		{"sql in a name", q("filter", `kind; drop table x == 1`), "unexpected"},
		{"sql in a name 2", q("filter", `kind == "a" or 1=1 --`), "use =="},
		{"syntax", q("filter", `kind ==`), "expected a value"},
		{"wrong value kind", q("filter", `order == "x"`), "number"},
		{"sort unknown", q("sort", "nope"), "unknown field"},
		{"sort a list", q("sort", "tags"), "list"},
		{"sort by path", q("sort", "category.label"), "one top-level field"},
		{"offset text", q("offset", "x"), "offset"},
		{"offset negative", q("offset", "-1"), "offset"},
		{"offset huge", q("offset", "100001"), "offset"},
		{"total text", q("total", "maybe"), "total"},
		{"filter twice", "filter=" + url.QueryEscape(`order == 1`) + "&filter=" + url.QueryEscape(`order == 2`), "more than once"},
		{"cursor with sort", q("sort", "slug", "cursor", cur), "cursor cannot be combined"},
		{"cursor with offset", q("offset", "1", "cursor", cur), "cursor cannot be combined"},
		{"too long", q("filter", `kind == "`+strings.Repeat("x", 3000)+`"`), "longer than"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := get(h, "/delivery/v1/article?"+c.query, "", tenantA.String())
			if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), c.want) {
				t.Errorf("%d %s, want 400 containing %q", rec.Code, rec.Body.String(), c.want)
			}
		})
	}
	t.Run("a filter on an unknown type is a 400, not an empty list", func(t *testing.T) {
		rec := get(h, "/delivery/v1/nonesuch?"+q("filter", `a == 1`), "", tenantA.String())
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%d", rec.Code)
		}
	})
	t.Run("without a registry a filter cannot be checked, so it is refused", func(t *testing.T) {
		bare := NewRouter(Deps{Store: content.NewMemoryStore(), TrustHeaderWithoutToken: true})
		rec := get(bare, "/delivery/v1/article?"+q("filter", `a == 1`), "", tenantA.String())
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%d", rec.Code)
		}
	})
	t.Run("a hostile value is data: it matches nothing and breaks nothing", func(t *testing.T) {
		evil := `x'); drop table resonans_app.documents; --`
		got, rec := list(t, h, tenantA, q("filter", `kind == "news" and slug == "`+strings.ReplaceAll(evil, `"`, `\"`)+`"`))
		if rec.Code != 200 || len(got.Items) != 0 {
			t.Errorf("%d %v", rec.Code, slugList(got))
		}
		all, _ := list(t, h, tenantA, "")
		if len(all.Items) != 4 {
			t.Errorf("the store holds %d articles afterwards, want 4", len(all.Items))
		}
	})
}

func TestListQueryStoreErrors(t *testing.T) {
	r, err := schema.Load(os.DirFS("../query/testdata/schema"))
	if err != nil {
		t.Fatal(err)
	}
	h := NewRouter(Deps{Store: countFails{content.NewMemoryStore()}, Schemas: schema.Static{R: r}, TrustHeaderWithoutToken: true})
	rec := get(h, "/delivery/v1/article?total=true", "", tenantA.String())
	if rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "boom") {
		t.Errorf("%d %s: a count failure must be a plain 500", rec.Code, rec.Body.String())
	}
}

type countFails struct{ *content.MemoryStore }

func (countFails) Count(context.Context, uuid.UUID, content.ListFilter) (int, error) {
	return 0, errBoom{}
}

type errBoom struct{}

func (errBoom) Error() string { return "boom" }
