package delivery

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"testing/fstest"

	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/schema"
)

func TestDeliverySingletonByType(t *testing.T) {
	r, err := schema.Load(fstest.MapFS{
		"blocks.yaml":             {Data: []byte("blocks: []\n")},
		"types/siteSettings.yaml": {Data: []byte("type: siteSettings\nsingleton: true\nfields:\n  - { name: tagline, type: string }\n")},
		"types/post.yaml":         {Data: []byte("type: post\nfields:\n  - { name: tagline, type: string }\n")},
	})
	if err != nil {
		t.Fatal(err)
	}
	s := content.NewMemoryStore()
	ctx := context.Background()
	h := NewRouter(Deps{Store: s, Schemas: schema.Static{R: r}, TrustHeaderWithoutToken: true})
	const route = "/delivery/v1/singleton/siteSettings"

	// Not created: 404.
	if rec := get(h, route, "", tenantA.String()); rec.Code != http.StatusNotFound {
		t.Fatalf("missing singleton = %d, want 404", rec.Code)
	}
	d, err := s.Create(ctx, tenantA, content.CreateInput{
		Type: "siteSettings", Slug: "sitesettings", Title: "Site", Body: json.RawMessage(`{"tagline":"hello"}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	// A draft is not delivered.
	if rec := get(h, route, "", tenantA.String()); rec.Code != http.StatusNotFound {
		t.Fatalf("draft singleton = %d, want 404", rec.Code)
	}
	if _, err := s.Publish(ctx, tenantA, d.ID); err != nil {
		t.Fatal(err)
	}
	rec := get(h, route, "", tenantA.String())
	if rec.Code != http.StatusOK {
		t.Fatalf("singleton = %d %s", rec.Code, rec.Body)
	}
	var env Envelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if env.Type != "siteSettings" || env.Slug != "sitesettings" || env.Data["tagline"] != "hello" {
		t.Fatalf("envelope = %+v", env)
	}
	// Same body and ETag as the by-slug route; 304 on revalidation.
	bySlug := get(h, "/delivery/v1/siteSettings/sitesettings", "", tenantA.String())
	if bySlug.Body.String() != rec.Body.String() || bySlug.Header().Get("ETag") != rec.Header().Get("ETag") {
		t.Error("singleton route and by-slug route disagree")
	}
	// The list route is unchanged: a catalog with the one item.
	list := get(h, "/delivery/v1/siteSettings", "", tenantA.String())
	var cat struct {
		Items []map[string]any `json:"items"`
	}
	_ = json.Unmarshal(list.Body.Bytes(), &cat)
	if list.Code != http.StatusOK || len(cat.Items) != 1 {
		t.Fatalf("list route = %d %s", list.Code, list.Body)
	}
	// Tenant isolation, and non-singleton / unknown types.
	if rec := get(h, route, "", tenantB.String()); rec.Code != http.StatusNotFound {
		t.Errorf("other tenant = %d, want 404", rec.Code)
	}
	p, _ := s.Create(ctx, tenantA, content.CreateInput{Type: "post", Slug: "post", Title: "P"})
	_, _ = s.Publish(ctx, tenantA, p.ID)
	for _, typ := range []string{"post", "nope"} {
		if rec := get(h, "/delivery/v1/singleton/"+typ, "", tenantA.String()); rec.Code != http.StatusNotFound {
			t.Errorf("singleton route for %s = %d, want 404", typ, rec.Code)
		}
	}
}
