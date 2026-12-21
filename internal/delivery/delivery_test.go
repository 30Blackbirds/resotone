package delivery

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/30blackbirds/resotone/internal/schema/fixture"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/preview"
	"github.com/30blackbirds/resotone/internal/schema"
)

func reg(t *testing.T) *schema.Registry {
	t.Helper()
	r, err := fixture.Registry()
	if err != nil {
		t.Fatalf("DefaultRegistry: %v", err)
	}
	return r
}

var (
	tenantA = uuid.MustParse("11111111-1111-1111-1111-111111111111")
	tenantB = uuid.MustParse("22222222-2222-2222-2222-222222222222")
)

// seeded builds a store with: tenant A published "course/intro" + draft
// "course/wip"; tenant B published "course/intro". Returns a router (given
// service token) over that store.
func seeded(t *testing.T, serviceToken string) http.Handler {
	t.Helper()
	s := content.NewMemoryStore()
	ctx := context.Background()

	pub := func(tenant uuid.UUID, typ, slug string) {
		d, err := s.Create(ctx, tenant, content.CreateInput{Type: typ, Slug: slug, Title: slug})
		if err != nil {
			t.Fatalf("seed create: %v", err)
		}
		if _, err := s.Publish(ctx, tenant, d.ID); err != nil {
			t.Fatalf("seed publish: %v", err)
		}
	}
	pub(tenantA, "course", "intro")
	if _, err := s.Create(ctx, tenantA, content.CreateInput{Type: "course", Slug: "wip", Title: "wip"}); err != nil {
		t.Fatalf("seed draft: %v", err)
	}
	pub(tenantB, "course", "intro")

	return NewRouter(Deps{Store: s, Schemas: schema.Static{R: reg(t)}, ServiceToken: serviceToken, TrustHeaderWithoutToken: serviceToken == ""})
}

func get(h http.Handler, path, token, scope string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if scope != "" {
		req.Header.Set("X-Scope-OrgID", scope)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestDeliveryPublishedOnly(t *testing.T) {
	h := seeded(t, "") // dev mode: X-Scope-OrgID trusted directly

	// Catalog returns only published docs.
	rec := get(h, "/delivery/v1/course", "", tenantA.String())
	if rec.Code != http.StatusOK {
		t.Fatalf("list = %d", rec.Code)
	}
	var resp struct {
		Items []map[string]any `json:"items"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if len(resp.Items) != 1 || resp.Items[0]["slug"] != "intro" {
		t.Fatalf("catalog = %+v, want only published intro summary", resp.Items)
	}
	if resp.Items[0]["title"] != "intro" || resp.Items[0]["type"] != "course" {
		t.Errorf("summary shape: %v", resp.Items[0])
	}

	// A draft is not deliverable.
	if rec := get(h, "/delivery/v1/course/wip", "", tenantA.String()); rec.Code != http.StatusNotFound {
		t.Fatalf("draft delivery = %d, want 404", rec.Code)
	}
	// A published doc is.
	if rec := get(h, "/delivery/v1/course/intro", "", tenantA.String()); rec.Code != http.StatusOK {
		t.Fatalf("published delivery = %d, want 200", rec.Code)
	}
}

func TestDeliveryTenantIsolation(t *testing.T) {
	h := seeded(t, "")
	// Tenant B must not see tenant A's documents by id/slug — each only sees
	// its own. Both have a "course/intro"; ensure scoping returns the caller's.
	recA := get(h, "/delivery/v1/course/intro", "", tenantA.String())
	recB := get(h, "/delivery/v1/course/intro", "", tenantB.String())
	if recA.Code != http.StatusOK || recB.Code != http.StatusOK {
		t.Fatalf("expected both tenants to see their own intro: A=%d B=%d", recA.Code, recB.Code)
	}
	var a, b Envelope
	_ = json.Unmarshal(recA.Body.Bytes(), &a)
	_ = json.Unmarshal(recB.Body.Bytes(), &b)
	if a.Slug != "intro" || b.Slug != "intro" {
		t.Fatalf("expected both intro: A=%s B=%s", a.Slug, b.Slug)
	}
	if a.ID == b.ID {
		t.Fatal("different tenants returned the same document (tenant scoping leaked)")
	}
}

func TestDeliveryCatalogPublishedAtDesc(t *testing.T) {
	s := content.NewMemoryStore()
	ctx := context.Background()

	// "early-created" is created first but published LAST; "late-created" is
	// created second but published FIRST. Creation order and publish order thus
	// disagree — so the resulting catalog order proves the sort key is
	// publishedAt (not created_at).
	early, err := s.Create(ctx, tenantA, content.CreateInput{Type: "post", Slug: "early-created", Title: "early"})
	if err != nil {
		t.Fatalf("create early: %v", err)
	}
	late, err := s.Create(ctx, tenantA, content.CreateInput{Type: "post", Slug: "late-created", Title: "late"})
	if err != nil {
		t.Fatalf("create late: %v", err)
	}
	if _, err := s.Publish(ctx, tenantA, late.ID); err != nil {
		t.Fatalf("publish late: %v", err)
	}
	time.Sleep(2 * time.Millisecond) // guarantee distinct publishedAt timestamps
	if _, err := s.Publish(ctx, tenantA, early.ID); err != nil {
		t.Fatalf("publish early: %v", err)
	}

	h := NewRouter(Deps{Store: s, Schemas: schema.Static{R: reg(t)}, TrustHeaderWithoutToken: true})
	rec := get(h, "/delivery/v1/post", "", tenantA.String())
	if rec.Code != http.StatusOK {
		t.Fatalf("catalog = %d", rec.Code)
	}
	var resp struct {
		Items []map[string]any `json:"items"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if len(resp.Items) != 2 {
		t.Fatalf("want 2 items, got %d: %+v", len(resp.Items), resp.Items)
	}
	// Most recently published leads: "early-created" was published last, so it
	// comes first even though it was created first (created_at desc would invert).
	if resp.Items[0]["slug"] != "early-created" || resp.Items[1]["slug"] != "late-created" {
		t.Errorf("catalog order = [%v, %v], want [early-created, late-created] (publishedAt desc)",
			resp.Items[0]["slug"], resp.Items[1]["slug"])
	}
}

func TestDeliveryExpandCourseTree(t *testing.T) {
	s := content.NewMemoryStore()
	ctx := context.Background()
	mk := func(typ, slug, title, body string) content.Document {
		d, err := s.Create(ctx, tenantA, content.CreateInput{Type: typ, Slug: slug, Title: title, Body: json.RawMessage(body)})
		if err != nil {
			t.Fatalf("create %s: %v", slug, err)
		}
		if _, err := s.Publish(ctx, tenantA, d.ID); err != nil {
			t.Fatalf("publish %s: %v", slug, err)
		}
		return d
	}
	lesson := mk("lesson", "l1", "Lektion 1", `{"estimatedMinutes":15}`)
	module := mk("module", "m1", "Modul 1", `{"lessons":[{"lesson":"`+lesson.ID.String()+`"}]}`)
	mk("course", "c1", "Kursus 1", `{"modules":[{"module":"`+module.ID.String()+`"}]}`)

	h := NewRouter(Deps{TrustHeaderWithoutToken: true, Store: s, Schemas: schema.Static{R: reg(t)}})
	rec := get(h, "/delivery/v1/course/c1?expand=modules.lessons", "", tenantA.String())
	if rec.Code != http.StatusOK {
		t.Fatalf("expand = %d", rec.Code)
	}
	var env Envelope
	_ = json.Unmarshal(rec.Body.Bytes(), &env)
	mods, _ := env.Data["modules"].([]any)
	if len(mods) != 1 {
		t.Fatalf("modules = %d, want 1 (tree): %v", len(mods), env.Data["modules"])
	}
	m0, _ := mods[0].(map[string]any)
	if m0["title"] != "Modul 1" || m0["slug"] != "m1" {
		t.Errorf("module node = %v", m0)
	}
	lessons, _ := m0["lessons"].([]any)
	if len(lessons) != 1 {
		t.Fatalf("lessons = %d, want 1", len(lessons))
	}
	l0, _ := lessons[0].(map[string]any)
	if l0["title"] != "Lektion 1" || l0["durationEstimate"] != float64(15) {
		t.Errorf("lesson node = %v", l0)
	}
}

func TestDeliveryPreviewDraft(t *testing.T) {
	s := content.NewMemoryStore()
	ctx := context.Background()
	if _, err := s.Create(ctx, tenantA, content.CreateInput{Type: "page", Slug: "draft-page", Title: "Udkast"}); err != nil {
		t.Fatalf("create draft: %v", err)
	}
	secret := "preview-secret"
	h := NewRouter(Deps{TrustHeaderWithoutToken: true, Store: s, Schemas: schema.Static{R: reg(t)}, PreviewSecret: secret})

	// Draft is NOT on the published path.
	if rec := get(h, "/delivery/v1/page/draft-page", "", tenantA.String()); rec.Code != http.StatusNotFound {
		t.Fatalf("published draft = %d, want 404", rec.Code)
	}
	// A valid preview token renders the draft (tenant comes from the token).
	tok := preview.Sign([]byte(secret), preview.Claims{
		Tenant: tenantA.String(), Type: "page", Slug: "draft-page", Exp: time.Now().Add(time.Minute).Unix(),
	})
	rec := get(h, "/delivery/v1/preview/page/draft-page?token="+tok, "", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("preview = %d, body=%s", rec.Code, rec.Body)
	}
	var env Envelope
	_ = json.Unmarshal(rec.Body.Bytes(), &env)
	if env.Slug != "draft-page" || env.Data["title"] != "Udkast" {
		t.Errorf("preview envelope = %+v", env)
	}
	// No token → 401.
	if rec := get(h, "/delivery/v1/preview/page/draft-page", "", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("no token = %d, want 401", rec.Code)
	}
	// Token for a different slug → 403 scope mismatch.
	bad := preview.Sign([]byte(secret), preview.Claims{Tenant: tenantA.String(), Type: "page", Slug: "other", Exp: time.Now().Add(time.Minute).Unix()})
	if rec := get(h, "/delivery/v1/preview/page/draft-page?token="+bad, "", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("scope mismatch = %d, want 403", rec.Code)
	}
}

func TestDeliveryNoScopeForbidden(t *testing.T) {
	h := seeded(t, "")
	if rec := get(h, "/delivery/v1/course", "", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("no scope = %d, want 403", rec.Code)
	}
}

func TestDeliveryServiceToken(t *testing.T) {
	h := seeded(t, "s3cret")

	// Missing token → 401.
	if rec := get(h, "/delivery/v1/course", "", tenantA.String()); rec.Code != http.StatusUnauthorized {
		t.Fatalf("no token = %d, want 401", rec.Code)
	}
	// Wrong token → 401.
	if rec := get(h, "/delivery/v1/course", "nope", tenantA.String()); rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong token = %d, want 401", rec.Code)
	}
	// Correct token + scope → 200.
	if rec := get(h, "/delivery/v1/course", "s3cret", tenantA.String()); rec.Code != http.StatusOK {
		t.Fatalf("valid token = %d, want 200", rec.Code)
	}
	// Correct token but no scope → 403.
	if rec := get(h, "/delivery/v1/course", "s3cret", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("token without scope = %d, want 403", rec.Code)
	}
}

// The configured default decides what a request with no locale gets, and what a
// field with no text in the requested locale falls back to.
func TestDefaultLocaleIsConfigurable(t *testing.T) {
	s := content.NewMemoryStore()
	ctx := context.Background()
	d, err := s.Create(ctx, tenantA, content.CreateInput{
		Type: "post", Slug: "p1", Title: "T",
		Body: json.RawMessage(`{"excerpt":{"da":"Hej","en":"Hello"}}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Publish(ctx, tenantA, d.ID); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name, configured, query, want string
	}{
		{"unset keeps the historic default", "", "", "Hej"},
		{"configured default, no locale asked for", "en", "", "Hello"},
		{"an explicit locale beats the default", "en", "?locale=da", "Hej"},
		{"a missing locale falls back to the default", "en", "?locale=de", "Hello"},
		{"the same fallback under the historic default", "", "?locale=de", "Hej"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := NewRouter(Deps{TrustHeaderWithoutToken: true, Store: s, Schemas: schema.Static{R: reg(t)}, DefaultLocale: c.configured})
			rec := get(h, "/delivery/v1/post/p1"+c.query, "", tenantA.String())
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d: %s", rec.Code, rec.Body)
			}
			var env Envelope
			if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
				t.Fatal(err)
			}
			if env.Data["excerpt"] != c.want {
				t.Errorf("excerpt = %v, want %q", env.Data["excerpt"], c.want)
			}
		})
	}
}

// The fallback for the other two routes that render a document: a request for a
// locale with no text gets the configured default's text, as on the single-document
// route above.
func TestDefaultLocaleReachesListAndPreview(t *testing.T) {
	s := content.NewMemoryStore()
	ctx := context.Background()
	body := json.RawMessage(`{"excerpt":{"da":"Hej","en":"Hello"}}`)
	d, err := s.Create(ctx, tenantA, content.CreateInput{Type: "post", Slug: "p1", Title: "T", Body: body})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Publish(ctx, tenantA, d.ID); err != nil {
		t.Fatal(err)
	}
	const secret = "preview-secret"
	h := NewRouter(Deps{TrustHeaderWithoutToken: true, Store: s, Schemas: schema.Static{R: reg(t)}, DefaultLocale: "en", PreviewSecret: secret})

	t.Run("list", func(t *testing.T) {
		rec := get(h, "/delivery/v1/post?locale=de", "", tenantA.String())
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d: %s", rec.Code, rec.Body)
		}
		if !strings.Contains(rec.Body.String(), `"Hello"`) || strings.Contains(rec.Body.String(), `"Hej"`) {
			t.Errorf("list body = %s", rec.Body)
		}
	})
	t.Run("preview", func(t *testing.T) {
		tok := preview.Sign([]byte(secret), preview.Claims{
			Tenant: tenantA.String(), Type: "post", Slug: "p1", Exp: time.Now().Add(time.Minute).Unix(),
		})
		rec := get(h, "/delivery/v1/preview/post/p1?locale=de&token="+tok, "", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d: %s", rec.Code, rec.Body)
		}
		var env Envelope
		if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
			t.Fatal(err)
		}
		if env.Data["excerpt"] != "Hello" {
			t.Errorf("excerpt = %v, want Hello", env.Data["excerpt"])
		}
	})
}

// US-R367: a published page with a saved draft shows the draft in the preview
// and the published version to visitors, and a renamed slug is previewed at
// the new slug before it goes live.
func TestDeliveryPreviewShowsTheDraftOfAPublishedPage(t *testing.T) {
	s := content.NewMemoryStore()
	ctx := content.WithChange(context.Background(), content.Change{Editor: "u1"})
	d, err := s.Create(ctx, tenantA, content.CreateInput{Type: "page", Slug: "night-songs", Title: "Night Songs"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Publish(ctx, tenantA, d.ID); err != nil {
		t.Fatal(err)
	}
	title, slug := "Night Songs live", "night-songs-2026"
	if _, err := s.SaveDraft(ctx, tenantA, d.ID, content.DraftInput{Title: &title, Slug: &slug}); err != nil {
		t.Fatal(err)
	}
	secret := "preview-secret"
	h := NewRouter(Deps{TrustHeaderWithoutToken: true, Store: s, Schemas: schema.Static{R: reg(t)}, PreviewSecret: secret})

	var env Envelope
	_ = json.Unmarshal(get(h, "/delivery/v1/page/night-songs", "", tenantA.String()).Body.Bytes(), &env)
	if env.Data["title"] != "Night Songs" {
		t.Errorf("visitors see %v, want the published title", env.Data["title"])
	}
	tok := preview.Sign([]byte(secret), preview.Claims{Tenant: tenantA.String(), Type: "page", Slug: slug, Exp: time.Now().Add(time.Minute).Unix()})
	rec := get(h, "/delivery/v1/preview/page/"+slug+"?token="+tok, "", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("preview = %d %s", rec.Code, rec.Body)
	}
	env = Envelope{}
	_ = json.Unmarshal(rec.Body.Bytes(), &env)
	if env.Data["title"] != title || rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("preview = %v, cache %q", env.Data["title"], rec.Header().Get("Cache-Control"))
	}
	// A token for another tenant's project reads nothing of this one.
	other := preview.Sign([]byte(secret), preview.Claims{Tenant: uuid.NewString(), Type: "page", Slug: slug, Exp: time.Now().Add(time.Minute).Unix()})
	if rec := get(h, "/delivery/v1/preview/page/"+slug+"?token="+other, "", ""); rec.Code != http.StatusNotFound {
		t.Errorf("another project's token = %d, want 404", rec.Code)
	}
}
