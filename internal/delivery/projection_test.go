package delivery

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/30blackbirds/resotone/internal/schema"

	"github.com/30blackbirds/resotone/internal/content"
)

func keysOf(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func decodeMap(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode %s: %v", rec.Body.String(), err)
	}
	return out
}

func TestListFields(t *testing.T) {
	h, _ := queryRouter(t)

	t.Run("an item becomes the envelope cut to the named fields", func(t *testing.T) {
		rec := get(h, "/delivery/v1/article?"+q("fields", "title,kind,headline", "filter", `slug == "a1"`), "", tenantA.String())
		if rec.Code != 200 {
			t.Fatalf("%d %s", rec.Code, rec.Body.String())
		}
		items := decodeMap(t, rec)["items"].([]any)
		if len(items) != 1 {
			t.Fatalf("%d items", len(items))
		}
		it := items[0].(map[string]any)
		for _, k := range []string{"id", "type", "slug", "locale", "version", "publishedAt", "data"} {
			if _, ok := it[k]; !ok {
				t.Errorf("item lacks %q: %v", k, keysOf(it))
			}
		}
		data := it["data"].(map[string]any)
		if got := keysOf(data); !slices.Equal(got, []string{"headline", "kind", "title"}) {
			t.Errorf("data holds %v, want only headline, kind, title", got)
		}
		if data["headline"] != "Første" || data["title"] != "T a1" {
			t.Errorf("data = %v", data)
		}
	})
	t.Run("the title is left out unless it is asked for", func(t *testing.T) {
		rec := get(h, "/delivery/v1/article?"+q("fields", "kind", "limit", "1"), "", tenantA.String())
		data := decodeMap(t, rec)["items"].([]any)[0].(map[string]any)["data"].(map[string]any)
		if _, has := data["title"]; has || len(data) != 1 {
			t.Errorf("data = %v", data)
		}
	})
	t.Run("* is every field, the body a single document has", func(t *testing.T) {
		list := get(h, "/delivery/v1/article?"+q("fields", "*", "filter", `slug == "a1"`), "", tenantA.String())
		one := get(h, "/delivery/v1/article/a1", "", tenantA.String())
		item, _ := json.Marshal(decodeMap(t, list)["items"].([]any)[0])
		doc, _ := json.Marshal(decodeMap(t, one))
		if string(item) != string(doc) {
			t.Errorf("list item\n %s\nsingle document\n %s", item, doc)
		}
	})
	t.Run("without fields the item is the summary it was", func(t *testing.T) {
		rec := get(h, "/delivery/v1/article?limit=1", "", tenantA.String())
		it := decodeMap(t, rec)["items"].([]any)[0].(map[string]any)
		if _, has := it["data"]; has {
			t.Errorf("a request without fields got an envelope: %v", keysOf(it))
		}
		if _, has := it["updatedAt"]; !has {
			t.Errorf("summary lacks updatedAt: %v", keysOf(it))
		}
	})
	t.Run("fields change the ETag", func(t *testing.T) {
		a := get(h, "/delivery/v1/article?"+q("fields", "kind"), "", tenantA.String()).Header().Get("ETag")
		b := get(h, "/delivery/v1/article?"+q("fields", "order"), "", tenantA.String()).Header().Get("ETag")
		if a == "" || a == b {
			t.Errorf("ETags %q and %q", a, b)
		}
	})
	t.Run("another tenant's documents never appear", func(t *testing.T) {
		rec := get(h, "/delivery/v1/article?"+q("fields", "*"), "", tenantB.String())
		items := decodeMap(t, rec)["items"].([]any)
		if len(items) != 1 || items[0].(map[string]any)["slug"] != "b1" {
			t.Errorf("tenant B sees %v", items)
		}
	})
}

func TestDocumentFields(t *testing.T) {
	h, s := queryRouter(t)
	ctx := context.Background()
	news, err := s.GetPublished(ctx, tenantA, "category", "news")
	if err != nil {
		t.Fatal(err)
	}
	d, err := s.Create(ctx, tenantA, content.CreateInput{
		Type: "article", Slug: "linked", Title: "Linked",
		Body: []byte(`{"kind":"news","order":3,"tags":["a"],"links":[{"_key":"k1","label":"Home","target":"` + news.ID.String() + `"},{"label":"Docs"}]}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Publish(ctx, tenantA, d.ID); err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{"/delivery/v1/article/linked", "/delivery/v1/by-id/article/" + d.ID.String()} {
		rec := get(h, path+"?"+q("fields", "kind, links.label"), "", tenantA.String())
		if rec.Code != 200 {
			t.Fatalf("%s: %d %s", path, rec.Code, rec.Body.String())
		}
		data := decodeMap(t, rec)["data"].(map[string]any)
		if got := keysOf(data); !slices.Equal(got, []string{"kind", "links"}) {
			t.Fatalf("%s: data holds %v", path, got)
		}
		links := data["links"].([]any)
		first := links[0].(map[string]any)
		if got := keysOf(first); !slices.Equal(got, []string{"_key", "label"}) {
			t.Errorf("%s: a link item holds %v, want _key and label", path, got)
		}
		if got := keysOf(links[1].(map[string]any)); !slices.Equal(got, []string{"label"}) {
			t.Errorf("%s: second link holds %v", path, got)
		}
	}

	t.Run("a whole field wins over a path into it, in either order", func(t *testing.T) {
		for _, f := range []string{"links,links.label", "links.label,links"} {
			rec := get(h, "/delivery/v1/article/linked?"+q("fields", f), "", tenantA.String())
			first := decodeMap(t, rec)["data"].(map[string]any)["links"].([]any)[0].(map[string]any)
			if _, has := first["target"]; !has {
				t.Errorf("fields=%s dropped target: %v", f, first)
			}
		}
	})
	t.Run("the same document without fields is unchanged, ETag included", func(t *testing.T) {
		rec := get(h, "/delivery/v1/article/linked", "", tenantA.String())
		if want := bodyETag(rec.Body.Bytes(), "da", "da"); rec.Header().Get("ETag") != want {
			t.Errorf("ETag %s, want %s", rec.Header().Get("ETag"), want)
		}
		withFields := get(h, "/delivery/v1/article/linked?fields=*", "", tenantA.String())
		if withFields.Header().Get("ETag") == rec.Header().Get("ETag") {
			t.Error("a request with fields shares the ETag of one without")
		}
		req := httptest.NewRequest(http.MethodGet, "/delivery/v1/article/linked?fields=kind", nil)
		req.Header.Set("X-Scope-OrgID", tenantA.String())
		req.Header.Set("If-None-Match", get(h, "/delivery/v1/article/linked?fields=kind", "", tenantA.String()).Header().Get("ETag"))
		again := httptest.NewRecorder()
		h.ServeHTTP(again, req)
		if again.Code != http.StatusNotModified {
			t.Errorf("revalidation with fields = %d, want 304", again.Code)
		}
	})
	t.Run("the other tenant gets 404, with or without fields", func(t *testing.T) {
		if rec := get(h, "/delivery/v1/article/linked?fields=kind", "", tenantB.String()); rec.Code != http.StatusNotFound {
			t.Errorf("%d", rec.Code)
		}
	})
}

func TestFieldsSelectsComponents(t *testing.T) {
	s := content.NewMemoryStore()
	ctx := context.Background()
	d, err := s.Create(ctx, tenantA, content.CreateInput{
		Type: "post", Slug: "hello", Title: "Hello",
		Body: []byte(`{"excerpt":{"da":"Kort"},"author":"A","body":[{"_type":"code","code":"x"}]}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Publish(ctx, tenantA, d.ID); err != nil {
		t.Fatal(err)
	}
	h := NewRouter(Deps{Store: s, Schemas: schema.Static{R: reg(t)}, TrustHeaderWithoutToken: true})

	with := decodeMap(t, get(h, "/delivery/v1/post?fields=title,body", "", tenantA.String()))["items"].([]any)[0].(map[string]any)
	if comps, _ := with["components"].([]any); len(comps) != 1 {
		t.Errorf("fields=title,body: components = %v", with["components"])
	}
	without := decodeMap(t, get(h, "/delivery/v1/post/hello?fields=excerpt", "", tenantA.String()))
	if _, has := without["components"]; has {
		t.Errorf("fields=excerpt still carries components")
	}
	if data := without["data"].(map[string]any); data["excerpt"] != "Kort" || len(data) != 1 {
		t.Errorf("data = %v", data)
	}
}

func TestFieldsRejected(t *testing.T) {
	h, _ := queryRouter(t)
	var many []string
	for i := 0; i <= maxFieldPaths; i++ {
		many = append(many, "kind")
	}
	cases := []struct{ name, fields, want string }{
		{"unknown", "nope", "unknown field"},
		{"unknown item field", "links.nope", "unknown field"},
		{"path into a scalar", "kind.x", "no fields below"},
		{"path into a reference that is not expanded", "category.label", "add it to expand"},
		{"path into a string list", "tags.x", "no fields below"},
		{"empty", "", "empty name"},
		{"stray comma", "kind,,order", "empty name"},
		{"document property that is not a field", "slug", "unknown field"},
		{"sql", "kind; drop table x", "unknown field"},
		{"too long", strings.Repeat("k", maxFieldsBytes+1), "longer than"},
		{"too many", strings.Join(many, ","), "at most"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			for _, path := range []string{"/delivery/v1/article", "/delivery/v1/article/a1"} {
				rec := get(h, path+"?"+q("fields", c.fields), "", tenantA.String())
				if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), c.want) {
					t.Errorf("%s: %d %s, want 400 containing %q", path, rec.Code, rec.Body.String(), c.want)
				}
			}
		})
	}
	t.Run("unknown type", func(t *testing.T) {
		if rec := get(h, "/delivery/v1/nonesuch?fields=a", "", tenantA.String()); rec.Code != http.StatusBadRequest {
			t.Errorf("%d", rec.Code)
		}
	})
	t.Run("no registry", func(t *testing.T) {
		bare := NewRouter(Deps{Store: content.NewMemoryStore(), TrustHeaderWithoutToken: true})
		if rec := get(bare, "/delivery/v1/article?fields=a", "", tenantA.String()); rec.Code != http.StatusBadRequest {
			t.Errorf("%d", rec.Code)
		}
	})
}
