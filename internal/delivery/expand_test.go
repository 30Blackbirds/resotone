package delivery

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/schema"
)

// expandFixture is a store with, for tenant A:
//
//	root  -> category "news" -> parent "top" -> parent "loop-a" <-> "loop-b"
//	root.links[0].target -> "news", links[1].target -> "draft-cat" (unpublished),
//	links[2].target -> "gone-cat" (deleted), links[3].target -> tenant B's category
//
// and for tenant B a category and an article pointing at tenant A's "news".
type expandFixture struct {
	h   http.Handler
	s   *content.MemoryStore
	ids map[string]string
}

func newExpandFixture(t *testing.T) expandFixture {
	t.Helper()
	r, err := schema.Load(os.DirFS("../query/testdata/schema"))
	if err != nil {
		t.Fatal(err)
	}
	s := content.NewMemoryStore()
	fx := expandFixture{s: s, ids: map[string]string{}}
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
		fx.ids[slug] = d.ID.String()
		return d
	}
	setBody := func(tenant uuid.UUID, d content.Document, body string) {
		t.Helper()
		raw := json.RawMessage(body)
		if _, err := s.Update(ctx, tenant, d.ID, content.UpdateInput{Body: &raw}); err != nil {
			t.Fatal(err)
		}
	}
	loopA := mk(tenantA, "category", "loop-a", `{"label":"Loop A"}`, true)
	loopB := mk(tenantA, "category", "loop-b", `{"label":"Loop B","parent":"`+loopA.ID.String()+`"}`, true)
	setBody(tenantA, loopA, `{"label":"Loop A","parent":"`+loopB.ID.String()+`"}`)
	top := mk(tenantA, "category", "top", `{"label":"Top","parent":"`+loopA.ID.String()+`"}`, true)
	news := mk(tenantA, "category", "news", `{"label":"News","parent":"`+top.ID.String()+`"}`, true)
	draft := mk(tenantA, "category", "draft-cat", `{"label":"Draft"}`, false)
	gone := mk(tenantA, "category", "gone-cat", `{"label":"Gone"}`, true)
	if _, err := s.SoftDelete(ctx, tenantA, gone.ID); err != nil {
		t.Fatal(err)
	}
	foreign := mk(tenantB, "category", "b-cat", `{"label":"Tenant B"}`, true)
	plain := mk(tenantA, "article", "plain", `{"kind":"guide"}`, true)
	mk(tenantA, "article", "root", fmt.Sprintf(`{"kind":"news","headline":{"da":"Rod"},"category":%q,"links":[
		{"_key":"k0","label":"L0","target":%q},{"label":"L1","target":%q},{"label":"L2","target":%q},
		{"label":"L3","target":%q},{"label":"L4"},{"label":"L5","target":"not-a-uuid"},{"label":"L6","target":%q}]}`,
		news.ID, news.ID, draft.ID, gone.ID, foreign.ID, plain.ID), true)
	mk(tenantB, "article", "b-root", fmt.Sprintf(`{"kind":"news","category":%q}`, news.ID), true)
	fx.h = NewRouter(Deps{Store: s, Schemas: schema.Static{R: r}, TrustHeaderWithoutToken: true})
	return fx
}

// dig walks nested maps and slices by key or index.
func dig(t *testing.T, v any, path ...any) any {
	t.Helper()
	for _, p := range path {
		switch k := p.(type) {
		case string:
			m, ok := v.(map[string]any)
			if !ok {
				t.Fatalf("dig %v: %v is not an object at %q", path, v, k)
			}
			v = m[k]
		case int:
			a, ok := v.([]any)
			if !ok || k >= len(a) {
				t.Fatalf("dig %v: no index %d in %v", path, k, v)
			}
			v = a[k]
		}
	}
	return v
}

func (fx expandFixture) doc(t *testing.T, tenant uuid.UUID, path string) (map[string]any, *httptest.ResponseRecorder) {
	t.Helper()
	rec := get(fx.h, path, "", tenant.String())
	if rec.Code != http.StatusOK {
		return nil, rec
	}
	return decodeMap(t, rec), rec
}

func TestExpandReference(t *testing.T) {
	fx := newExpandFixture(t)

	t.Run("the document is added next to the ref", func(t *testing.T) {
		body, rec := fx.doc(t, tenantA, "/delivery/v1/article/root?expand=category")
		if body == nil {
			t.Fatalf("%d %s", rec.Code, rec.Body.String())
		}
		if dig(t, body, "data", "category", "ref", "id") != fx.ids["news"] {
			t.Errorf("the ref changed: %v", dig(t, body, "data", "category"))
		}
		doc := dig(t, body, "data", "category", "document").(map[string]any)
		if doc["slug"] != "news" || doc["type"] != "category" || dig(t, doc, "data", "label") != "News" {
			t.Errorf("expanded document = %v", doc)
		}
		// One level was asked for: the category's own parent stays a ref.
		if parent := dig(t, doc, "data", "parent").(map[string]any); parent["document"] != nil {
			t.Errorf("parent was expanded without being asked: %v", parent)
		}
	})
	t.Run("by id gives the same body", func(t *testing.T) {
		a := get(fx.h, "/delivery/v1/article/root?expand=category", "", tenantA.String())
		b := get(fx.h, "/delivery/v1/by-id/article/"+fx.ids["root"]+"?expand=category", "", tenantA.String())
		if a.Body.String() != b.Body.String() || a.Header().Get("ETag") != b.Header().Get("ETag") {
			t.Error("the two routes differ")
		}
	})
	t.Run("without expand the body and ETag are what they were", func(t *testing.T) {
		rec := get(fx.h, "/delivery/v1/article/root", "", tenantA.String())
		if strings.Contains(rec.Body.String(), `"document"`) {
			t.Error("a reference was expanded without expand")
		}
		if want := bodyETag(rec.Body.Bytes(), "da", "da"); rec.Header().Get("ETag") != want {
			t.Errorf("ETag %s, want %s", rec.Header().Get("ETag"), want)
		}
		expanded := get(fx.h, "/delivery/v1/article/root?expand=category", "", tenantA.String())
		if expanded.Header().Get("ETag") == rec.Header().Get("ETag") {
			t.Error("expanded and plain share an ETag")
		}
		req := httptest.NewRequest(http.MethodGet, "/delivery/v1/article/root?expand=category", nil)
		req.Header.Set("X-Scope-OrgID", tenantA.String())
		req.Header.Set("If-None-Match", expanded.Header().Get("ETag"))
		again := httptest.NewRecorder()
		fx.h.ServeHTTP(again, req)
		if again.Code != http.StatusNotModified {
			t.Errorf("revalidation = %d, want 304", again.Code)
		}
	})
	t.Run("a document with no value for the field is untouched", func(t *testing.T) {
		body, rec := fx.doc(t, tenantA, "/delivery/v1/article/plain?expand=category,links.target")
		if body == nil || dig(t, body, "data").(map[string]any)["category"] != nil {
			t.Errorf("%d %v", rec.Code, body)
		}
	})
}

func TestExpandInsideArrayItems(t *testing.T) {
	fx := newExpandFixture(t)
	body, rec := fx.doc(t, tenantA, "/delivery/v1/article/root?expand=links.target")
	if body == nil {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	links := dig(t, body, "data", "links").([]any)
	if dig(t, links, 0, "target", "document", "slug") != "news" || dig(t, links, 0, "_key") != "k0" {
		t.Errorf("links[0] = %v", links[0])
	}
	for i, why := range map[int]string{
		1: "a draft", 2: "a deleted document", 3: "another tenant's document", 5: "an id that is not a uuid",
	} {
		if target, has := links[i].(map[string]any)["target"]; has {
			t.Errorf("links[%d] names %s: %v", i, why, target)
		}
	}
	// A published document of another type than the field declares is named, as
	// what it is, and not expanded.
	other := dig(t, links, 6, "target").(map[string]any)
	if other["document"] != nil || dig(t, other, "ref", "type") != "article" || dig(t, other, "ref", "slug") != "plain" {
		t.Errorf("links[6] = %v, want the article's ref alone", other)
	}
	if _, has := links[4].(map[string]any)["target"]; has {
		t.Errorf("links[4] has no target, got %v", links[4])
	}
	// The category was not asked for.
	if cat := dig(t, body, "data", "category").(map[string]any); cat["document"] != nil {
		t.Errorf("category expanded without being asked: %v", cat)
	}
}

func TestExpandTenantIsolation(t *testing.T) {
	fx := newExpandFixture(t)
	// Tenant B's article points at tenant A's published category.
	body, rec := fx.doc(t, tenantB, "/delivery/v1/article/b-root?expand=category")
	if body == nil {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if cat, has := dig(t, body, "data").(map[string]any)["category"]; has || strings.Contains(rec.Body.String(), "News") || strings.Contains(rec.Body.String(), fx.ids["news"]) {
		t.Errorf("tenant B was handed tenant A's document (%v): %s", cat, rec.Body.String())
	}
	// Positive control: the same expansion resolves for the owner.
	own, _ := fx.doc(t, tenantA, "/delivery/v1/article/root?expand=category")
	if dig(t, own, "data", "category", "document") == nil {
		t.Error("control: tenant A's own reference did not expand, so the absence above proves nothing")
	}
}

func TestExpandDepthAndCycle(t *testing.T) {
	fx := newExpandFixture(t)

	t.Run("four references deep", func(t *testing.T) {
		// root -> news -> top -> loop-a -> loop-b
		body, rec := fx.doc(t, tenantA, "/delivery/v1/article/root?expand=category.parent.parent.parent")
		if body == nil {
			t.Fatalf("%d %s", rec.Code, rec.Body.String())
		}
		var slugs []string
		cur, _ := dig(t, body, "data", "category").(map[string]any)
		for cur != nil {
			doc, _ := cur["document"].(map[string]any)
			if doc == nil {
				break
			}
			slugs = append(slugs, doc["slug"].(string))
			cur, _ = dig(t, doc, "data").(map[string]any)["parent"].(map[string]any)
		}
		if !slices.Equal(slugs, []string{"news", "top", "loop-a", "loop-b"}) {
			t.Errorf("expanded chain = %v", slugs)
		}
	})
	t.Run("five is refused", func(t *testing.T) {
		rec := get(fx.h, "/delivery/v1/article/root?expand=category.parent.parent.parent.parent", "", tenantA.String())
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "more than 4 references") {
			t.Errorf("%d %s", rec.Code, rec.Body.String())
		}
	})
	t.Run("a cycle ends at its first repeat", func(t *testing.T) {
		// loop-a -> loop-b -> loop-a: the second loop-a is on the chain already.
		body, rec := fx.doc(t, tenantA, "/delivery/v1/category/loop-a?expand=parent.parent.parent.parent")
		if body == nil {
			t.Fatalf("%d %s", rec.Code, rec.Body.String())
		}
		b := dig(t, body, "data", "parent", "document").(map[string]any)
		if b["slug"] != "loop-b" {
			t.Fatalf("first hop = %v", b["slug"])
		}
		back := dig(t, b, "data", "parent").(map[string]any)
		if back["document"] != nil {
			t.Errorf("the cycle was followed back to its start: %v", back["document"])
		}
		if dig(t, back, "ref", "id") != fx.ids["loop-a"] {
			t.Errorf("the repeated reference lost its ref: %v", back)
		}
	})
}

func TestExpandWithFields(t *testing.T) {
	fx := newExpandFixture(t)

	t.Run("fields select inside the expanded document", func(t *testing.T) {
		body, rec := fx.doc(t, tenantA, "/delivery/v1/article/root?"+q("expand", "category,links.target", "fields", "kind,category.label,links.target.title"))
		if body == nil {
			t.Fatalf("%d %s", rec.Code, rec.Body.String())
		}
		if got := keysOf(dig(t, body, "data").(map[string]any)); !slices.Equal(got, []string{"category", "kind", "links"}) {
			t.Errorf("data holds %v", got)
		}
		catData := dig(t, body, "data", "category", "document", "data").(map[string]any)
		if got := keysOf(catData); !slices.Equal(got, []string{"label"}) {
			t.Errorf("expanded category holds %v, want only label", got)
		}
		link := dig(t, body, "data", "links", 0).(map[string]any)
		if got := keysOf(link); !slices.Equal(got, []string{"_key", "target"}) {
			t.Errorf("link holds %v", got)
		}
		if got := keysOf(dig(t, link, "target", "document", "data").(map[string]any)); !slices.Equal(got, []string{"title"}) {
			t.Errorf("expanded link target holds %v, want only title", got)
		}
	})
	t.Run("a field left out by fields is not expanded", func(t *testing.T) {
		body, _ := fx.doc(t, tenantA, "/delivery/v1/article/root?"+q("expand", "category", "fields", "kind"))
		if _, has := dig(t, body, "data").(map[string]any)["category"]; has {
			t.Error("category came back although fields left it out")
		}
	})
	t.Run("a list carries expanded documents", func(t *testing.T) {
		rec := get(fx.h, "/delivery/v1/article?"+q("fields", "category", "expand", "category", "sort", "slug"), "", tenantA.String())
		if rec.Code != 200 {
			t.Fatalf("%d %s", rec.Code, rec.Body.String())
		}
		items := decodeMap(t, rec)["items"].([]any)
		if len(items) != 2 || dig(t, items, 1, "data", "category", "document", "slug") != "news" {
			t.Errorf("items = %v", items)
		}
		other := get(fx.h, "/delivery/v1/article?"+q("fields", "category", "expand", "category"), "", tenantB.String())
		if strings.Contains(other.Body.String(), `"document"`) {
			t.Errorf("tenant B's list expanded tenant A's category: %s", other.Body.String())
		}
	})
}

func TestExpandRejected(t *testing.T) {
	fx := newExpandFixture(t)
	var many []string
	for i := 0; i <= maxExpandPaths; i++ {
		many = append(many, "category")
	}
	cases := []struct{ name, expand, want string }{
		{"unknown", "nope", "unknown field"},
		{"unknown on the target", "category.nope", "unknown field"},
		{"not a reference", "kind", "not a reference"},
		{"a list is not a reference", "links", "name the reference inside it"},
		{"a string list", "tags", "not a reference"},
		{"through a scalar", "kind.x", "not a reference"},
		{"empty", "", "empty name"},
		{"stray comma", "category,,links.target", "empty name"},
		{"sql", "category; drop table x", "unknown field"},
		{"too long", strings.Repeat("c", maxExpandBytes+1), "longer than"},
		{"too many", strings.Join(many, ","), "at most"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			for _, path := range []string{"/delivery/v1/article/root?", "/delivery/v1/article?fields=*&"} {
				rec := get(fx.h, path+q("expand", c.expand), "", tenantA.String())
				if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), c.want) {
					t.Errorf("%s: %d %s, want 400 containing %q", path, rec.Code, rec.Body.String(), c.want)
				}
			}
		})
	}
	t.Run("a list needs fields to expand", func(t *testing.T) {
		rec := get(fx.h, "/delivery/v1/article?expand=category", "", tenantA.String())
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "needs fields") {
			t.Errorf("%d %s", rec.Code, rec.Body.String())
		}
	})
	t.Run("no registry", func(t *testing.T) {
		s := content.NewMemoryStore()
		d, _ := s.Create(context.Background(), tenantA, content.CreateInput{Type: "article", Slug: "x", Title: "x"})
		_, _ = s.Publish(context.Background(), tenantA, d.ID)
		bare := NewRouter(Deps{Store: s, TrustHeaderWithoutToken: true})
		if rec := get(bare, "/delivery/v1/article/x?expand=category", "", tenantA.String()); rec.Code != http.StatusBadRequest {
			t.Errorf("%d", rec.Code)
		}
	})
}

func TestExpandBudget(t *testing.T) {
	fx := newExpandFixture(t)
	ctx := context.Background()
	links := make([]string, 0, maxExpandDocs+1)
	for i := 0; i <= maxExpandDocs; i++ {
		d, err := fx.s.Create(ctx, tenantA, content.CreateInput{Type: "category", Slug: fmt.Sprintf("c%d", i), Title: "c", Body: []byte(`{"label":"c"}`)})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := fx.s.Publish(ctx, tenantA, d.ID); err != nil {
			t.Fatal(err)
		}
		links = append(links, fmt.Sprintf(`{"label":"l","target":%q}`, d.ID))
	}
	mk := func(slug string, n int) {
		d, err := fx.s.Create(ctx, tenantA, content.CreateInput{
			Type: "article", Slug: slug, Title: slug, Body: []byte(`{"links":[` + strings.Join(links[:n], ",") + `]}`),
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := fx.s.Publish(ctx, tenantA, d.ID); err != nil {
			t.Fatal(err)
		}
	}
	mk("at-the-cap", maxExpandDocs)
	mk("over-the-cap", maxExpandDocs+1)

	if rec := get(fx.h, "/delivery/v1/article/at-the-cap?expand=links.target", "", tenantA.String()); rec.Code != http.StatusOK {
		t.Errorf("exactly %d documents: %d %s", maxExpandDocs, rec.Code, rec.Body.String())
	}
	rec := get(fx.h, "/delivery/v1/article/over-the-cap?expand=links.target", "", tenantA.String())
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "more than 500 documents") {
		t.Errorf("one over the cap: %d %s", rec.Code, rec.Body.String())
	}
	// The cap is over the whole request, so a list is refused as one too.
	list := get(fx.h, "/delivery/v1/article?"+q("fields", "links", "expand", "links.target"), "", tenantA.String())
	if list.Code != http.StatusBadRequest {
		t.Errorf("list over the cap: %d", list.Code)
	}
}

// The older course tree keeps its shape: ?expand=modules on a course is not
// read as the generic expansion.
func TestExpandCourseTreeUnchanged(t *testing.T) {
	s := content.NewMemoryStore()
	ctx := context.Background()
	mod, _ := s.Create(ctx, tenantA, content.CreateInput{Type: "module", Slug: "m1", Title: "Module 1"})
	_, _ = s.Publish(ctx, tenantA, mod.ID)
	course, _ := s.Create(ctx, tenantA, content.CreateInput{
		Type: "course", Slug: "c1", Title: "Course", Body: []byte(`{"modules":[{"module":"` + mod.ID.String() + `"}]}`),
	})
	_, _ = s.Publish(ctx, tenantA, course.ID)
	h := NewRouter(Deps{Store: s, Schemas: schema.Static{R: reg(t)}, TrustHeaderWithoutToken: true})

	legacy := decodeMap(t, get(h, "/delivery/v1/course/c1?expand=modules", "", tenantA.String()))
	node := dig(t, legacy, "data", "modules", 0).(map[string]any)
	if node["slug"] != "m1" || node["lessons"] == nil || node["module"] != nil {
		t.Errorf("course tree node = %v", node)
	}
	// On a module, the generic form expands its course reference.
	_, _ = s.Update(ctx, tenantA, mod.ID, content.UpdateInput{Body: rawPtr(`{"course":"` + course.ID.String() + `"}`)})
	generic := decodeMap(t, get(h, "/delivery/v1/module/m1?expand=course", "", tenantA.String()))
	if dig(t, generic, "data", "course", "document", "slug") != "c1" {
		t.Errorf("module.course = %v", dig(t, generic, "data", "course"))
	}
}

func rawPtr(s string) *json.RawMessage {
	r := json.RawMessage(s)
	return &r
}

type getFails struct {
	*content.MemoryStore
	fail *bool
}

func (g getFails) Get(ctx context.Context, tid, id uuid.UUID) (content.Document, error) {
	if *g.fail {
		return content.Document{}, errBoom{}
	}
	return g.MemoryStore.Get(ctx, tid, id)
}

func TestExpandStoreFailureIsA500(t *testing.T) {
	fx := newExpandFixture(t)
	r, _ := schema.Load(os.DirFS("../query/testdata/schema"))
	fail := false
	h := NewRouter(Deps{Store: getFails{fx.s, &fail}, Schemas: schema.Static{R: r}, TrustHeaderWithoutToken: true})
	fail = true
	rec := get(h, "/delivery/v1/article/root?expand=category", "", tenantA.String())
	if rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "boom") {
		t.Errorf("%d %s", rec.Code, rec.Body.String())
	}
}
