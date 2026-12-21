package delivery

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/schema"
)

// US-R263: delivered documents carry their tags, and a list filters by them.
func TestDeliveryTags(t *testing.T) {
	s := content.NewMemoryStore()
	ctx := context.Background()
	pub := func(slug string, tags ...string) {
		d, err := s.Create(ctx, tenantA, content.CreateInput{Type: "post", Slug: slug, Title: slug})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.Update(ctx, tenantA, d.ID, content.UpdateInput{Tags: &tags}); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Publish(ctx, tenantA, d.ID); err != nil {
			t.Fatal(err)
		}
	}
	pub("a", pressTag)
	pub("b", pressTag, liveTag)
	pub("c")
	// A draft with the tag is not delivered.
	if d, err := s.Create(ctx, tenantA, content.CreateInput{Type: "post", Slug: "draft", Title: "draft"}); err == nil {
		tags := []string{pressTag}
		_, _ = s.Update(ctx, tenantA, d.ID, content.UpdateInput{Tags: &tags})
	}
	h := NewRouter(Deps{Store: s, Schemas: schema.Static{R: reg(t)}, TrustHeaderWithoutToken: true})
	scope := tenantA.String()

	slugs := func(path string) string {
		t.Helper()
		w := get(h, path, "", scope)
		if w.Code != http.StatusOK {
			t.Fatalf("%s = %d %s", path, w.Code, w.Body.String())
		}
		var out struct {
			Items []map[string]any `json:"items"`
		}
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		var s []string
		for _, it := range out.Items {
			s = append(s, it["slug"].(string))
		}
		return strings.Join(s, ",")
	}
	for path, want := range map[string]string{
		"/delivery/v1/post":                                     "c,b,a",
		"/delivery/v1/post?tag=" + pressTag:                     "b,a",
		"/delivery/v1/post?tag=" + pressTag + "&tag=" + liveTag: "b",
		"/delivery/v1/post?tag=" + pressTag + "," + liveTag:     "b",
		"/delivery/v1/post?tag=unknown":                         "",
		"/delivery/v1/post?tag=" + pressTag + "&fields=title":   "b,a",
		"/delivery/v1/post?tag=" + pressTag + "&total=true":     "b,a",
	} {
		if got := slugs(path); got != want {
			t.Errorf("%s = %q; want %q", path, got, want)
		}
	}
	if w := get(h, "/delivery/v1/post?tag=Bad", "", scope); w.Code != http.StatusBadRequest {
		t.Errorf("bad tag = %d", w.Code)
	}
	// The summary and the envelope carry the tags; an untagged document has none.
	w := get(h, "/delivery/v1/post?tag="+liveTag, "", scope)
	if !strings.Contains(w.Body.String(), `"tags":["`+liveTag+`","`+pressTag+`"]`) {
		t.Errorf("summary = %s", w.Body.String())
	}
	if w := get(h, "/delivery/v1/post/b", "", scope); !strings.Contains(w.Body.String(), `"tags":["`+liveTag+`","`+pressTag+`"]`) {
		t.Errorf("envelope = %s", w.Body.String())
	}
	if w := get(h, "/delivery/v1/post/c", "", scope); strings.Contains(w.Body.String(), `"tags"`) {
		t.Errorf("untagged envelope = %s", w.Body.String())
	}
	// The filter is part of the ETag: two filters never share a 304.
	a, b := get(h, "/delivery/v1/post?tag="+pressTag, "", scope), get(h, "/delivery/v1/post?tag="+liveTag, "", scope)
	if a.Header().Get("ETag") == b.Header().Get("ETag") {
		t.Error("different tag filters share an ETag")
	}
}
