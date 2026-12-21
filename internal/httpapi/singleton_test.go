package httpapi

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/media"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/settings"
)

func singletonRouter(t *testing.T) http.Handler {
	t.Helper()
	reg, err := schema.Load(fstest.MapFS{
		"blocks.yaml":             {Data: []byte("blocks: []\n")},
		"types/siteSettings.yaml": {Data: []byte("type: siteSettings\nsingleton: true\nfields:\n  - { name: tagline, type: string }\n")},
		"types/post.yaml":         {Data: []byte("type: post\nfields:\n  - { name: tagline, type: string }\n")},
	})
	if err != nil {
		t.Fatal(err)
	}
	mediaSvc := media.NewService(media.NewMemoryStore(), media.NewMemoryBackend(), media.NewURLBuilder("https://cdn.test"))
	return NewRouter(Deps{
		Store: content.NewMemoryStore(), Schemas: schema.Static{R: reg}, Media: mediaSvc,
		Video: media.NewVimeoProvider(), Settings: settings.NewMemoryStore(),
	})
}

func decodeDoc(t *testing.T, b []byte) content.Document {
	t.Helper()
	var d content.Document
	if err := json.Unmarshal(b, &d); err != nil {
		t.Fatalf("decode: %v (%s)", err, b)
	}
	return d
}

func TestSingletonHasExactlyOneDocumentAtAFixedSlug(t *testing.T) {
	h := singletonRouter(t)

	// Nothing yet: the by-type read is a 404.
	if rec := do(t, h, http.MethodGet, "/api/v1/singleton/siteSettings", tenantA, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("empty singleton read = %d, want 404", rec.Code)
	}
	// A different slug is refused, not silently replaced.
	rec := do(t, h, http.MethodPost, "/api/v1/documents", tenantA, map[string]any{"type": "siteSettings", "slug": "other", "title": "S"})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("create with another slug = %d, want 400", rec.Code)
	}
	// No slug and no title: both are filled in.
	rec = do(t, h, http.MethodPost, "/api/v1/documents", tenantA, map[string]any{"type": "siteSettings", "body": map[string]any{"tagline": "one"}})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", rec.Code, rec.Body)
	}
	first := decodeDoc(t, rec.Body.Bytes())
	if first.Slug != "sitesettings" || first.Title != "siteSettings" {
		t.Fatalf("slug/title = %q/%q", first.Slug, first.Title)
	}
	// A second one is a 409, with or without the slug spelled out.
	for _, body := range []map[string]any{
		{"type": "siteSettings", "title": "again"},
		{"type": "siteSettings", "slug": "sitesettings", "title": "again"},
	} {
		if rec := do(t, h, http.MethodPost, "/api/v1/documents", tenantA, body); rec.Code != http.StatusConflict {
			t.Fatalf("second create = %d, want 409 (%s)", rec.Code, rec.Body)
		}
	}
	// By type, without id or slug: the draft is returned to the editor.
	rec = do(t, h, http.MethodGet, "/api/v1/singleton/siteSettings", tenantA, nil)
	if rec.Code != http.StatusOK || decodeDoc(t, rec.Body.Bytes()).ID != first.ID {
		t.Fatalf("singleton read = %d %s", rec.Code, rec.Body)
	}
	// Another tenant has its own (none yet) and may create one.
	if rec := do(t, h, http.MethodGet, "/api/v1/singleton/siteSettings", tenantB, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("other tenant read = %d, want 404", rec.Code)
	}
	if rec := do(t, h, http.MethodPost, "/api/v1/documents", tenantB, map[string]any{"type": "siteSettings"}); rec.Code != http.StatusCreated {
		t.Fatalf("other tenant create = %d", rec.Code)
	}
	// Still one document for tenant A.
	rec = do(t, h, http.MethodGet, "/api/v1/documents?type=siteSettings", tenantA, nil)
	var list struct {
		Documents []content.Document `json:"documents"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if len(list.Documents) != 1 {
		t.Fatalf("tenant A has %d siteSettings documents, want 1", len(list.Documents))
	}
}

func TestSingletonRouteRefusesNormalAndUnknownTypes(t *testing.T) {
	h := singletonRouter(t)
	do(t, h, http.MethodPost, "/api/v1/documents", tenantA, map[string]any{"type": "post", "slug": "post", "title": "P"})
	for _, typ := range []string{"post", "nope"} {
		if rec := do(t, h, http.MethodGet, "/api/v1/singleton/"+typ, tenantA, nil); rec.Code != http.StatusNotFound {
			t.Errorf("singleton read of %s = %d, want 404", typ, rec.Code)
		}
	}
}

func TestADocumentCannotBeMovedIntoASingletonType(t *testing.T) {
	h := singletonRouter(t)
	rec := do(t, h, http.MethodPost, "/api/v1/documents", tenantA, map[string]any{"type": "post", "slug": "a-post", "title": "P"})
	post := decodeDoc(t, rec.Body.Bytes())
	rec = do(t, h, http.MethodPut, "/api/v1/documents/"+post.ID.String(), tenantA, map[string]any{"type": "siteSettings"})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("type change into singleton = %d, want 400 (%s)", rec.Code, rec.Body)
	}
	// Normal types keep working: several documents, free slugs.
	if rec := do(t, h, http.MethodPost, "/api/v1/documents", tenantA, map[string]any{"type": "post", "slug": "b-post", "title": "P2"}); rec.Code != http.StatusCreated {
		t.Fatalf("second post = %d", rec.Code)
	}
	// Updating the singleton itself (same type named) is fine.
	rec = do(t, h, http.MethodPost, "/api/v1/documents", tenantA, map[string]any{"type": "siteSettings"})
	s := decodeDoc(t, rec.Body.Bytes())
	rec = do(t, h, http.MethodPut, "/api/v1/documents/"+s.ID.String(), tenantA, map[string]any{"type": "siteSettings", "body": map[string]any{"tagline": "x"}})
	if rec.Code != http.StatusOK {
		t.Fatalf("singleton update = %d %s", rec.Code, rec.Body)
	}
}

// The singleton read with its store failing: 500 without detail, cause logged.
// The shared failing-store walk cannot reach this store call, because no
// shipped type is a singleton.
func TestSingletonStoreFailureIsA500WithoutDetail(t *testing.T) {
	reg, err := schema.Load(fstest.MapFS{
		"blocks.yaml":             {Data: []byte("blocks: []\n")},
		"types/siteSettings.yaml": {Data: []byte("type: siteSettings\nsingleton: true\nfields: []\n")},
	})
	if err != nil {
		t.Fatal(err)
	}
	var logBuf bytes.Buffer
	h := NewRouter(Deps{
		Store: failingContent{}, Schemas: schema.Static{R: reg}, Settings: settings.NewMemoryStore(),
		Logger:   slog.New(slog.NewTextHandler(&logBuf, nil)),
		Verifier: fixedVerifier{auth.Actor{Sub: "u", Tenant: tenantA, Role: auth.RoleViewer}},
	})
	r := httptest.NewRequest(http.MethodGet, "/api/v1/singleton/siteSettings", nil)
	r.Header.Set("Authorization", "Bearer x")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if got := strings.TrimSpace(w.Body.String()); w.Code != 500 || got != `{"error":"internal error"}` {
		t.Fatalf("= %d %s; want 500 internal error", w.Code, got)
	}
	if !strings.Contains(logBuf.String(), "10.0.0.7") {
		t.Error("500 without logging the cause")
	}
}
