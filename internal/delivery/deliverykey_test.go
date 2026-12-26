package delivery

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/preview"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/testfake"
	"github.com/30blackbirds/resotone/internal/users"
)

const keyedPreviewSecret = "preview-secret-for-tests"

// keyedAPI is the delivery API over two projects with the same kinds of content,
// each with a key of both accesses, and no service token configured. The
// project's "tour" is published and has a newer draft at another address;
// "wip" was never published.
type keyedAPI struct {
	h         http.Handler
	keys      *users.MemoryStore
	published map[uuid.UUID]string
	preview   map[uuid.UUID]string
	ids       map[uuid.UUID]map[string]uuid.UUID
	keyIDs    map[uuid.UUID]uuid.UUID
	logs      *bytes.Buffer
}

func liveTitle(i int) string  { return testfake.Tour(i).Name }
func draftTitle(i int) string { return testfake.Album(i).Title }

func newKeyed(t *testing.T) keyedAPI {
	t.Helper()
	ctx := context.Background()
	s := content.NewMemoryStore()
	k := keyedAPI{
		keys: users.NewMemoryStore(), published: map[uuid.UUID]string{}, preview: map[uuid.UUID]string{},
		ids: map[uuid.UUID]map[string]uuid.UUID{}, keyIDs: map[uuid.UUID]uuid.UUID{}, logs: &bytes.Buffer{},
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	for i, project := range []uuid.UUID{tenantA, tenantB} {
		tour, err := s.Create(ctx, project, content.CreateInput{Type: "post", Slug: "tour", Title: liveTitle(i), Body: json.RawMessage(`{}`)})
		must(err)
		_, err = s.Publish(ctx, project, tour.ID)
		must(err)
		title, slug := draftTitle(i), "tour-next"
		_, err = s.SaveDraft(ctx, project, tour.ID, content.DraftInput{Title: &title, Slug: &slug})
		must(err)
		wip, err := s.Create(ctx, project, content.CreateInput{Type: "post", Slug: "wip", Title: draftTitle(i + 2), Body: json.RawMessage(`{}`)})
		must(err)
		k.ids[project] = map[string]uuid.UUID{"tour": tour.ID, "wip": wip.ID}
		rec, key, err := k.keys.CreateKey(ctx, project, users.NewAPIKey{Name: testfake.Venue(0).Name, Access: auth.DeliveryPublished})
		must(err)
		k.published[project], k.keyIDs[project] = key, rec.ID
		_, k.preview[project], err = k.keys.CreateKey(ctx, project, users.NewAPIKey{Name: testfake.Venue(1).Name, Access: auth.DeliveryPreview})
		must(err)
	}
	k.h = NewRouter(Deps{
		Store: s, Schemas: schema.Static{R: reg(t)}, Keys: k.keys, PreviewSecret: keyedPreviewSecret,
		Logger: slog.New(slog.NewTextHandler(k.logs, nil)),
	})
	return k
}

func previewToken(project uuid.UUID, slug string) string {
	return preview.Sign([]byte(keyedPreviewSecret), preview.Claims{Tenant: project.String(), Type: "post", Slug: slug, Exp: time.Now().Add(time.Hour).Unix()})
}

func titleOf(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var env Envelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("%d %s: %v", rec.Code, rec.Body, err)
	}
	title, _ := env.Data["title"].(string)
	return title
}

// US-R336 AC-8, US-R366 AC-1: the key alone says which project is read.
func TestDeliveryKeyReadsItsOwnProject(t *testing.T) {
	k := newKeyed(t)
	for i, project := range []uuid.UUID{tenantA, tenantB} {
		for _, key := range []string{k.published[project], k.preview[project]} {
			for _, path := range []string{"/delivery/v1/post/tour", "/delivery/v1/by-id/post/" + k.ids[project]["tour"].String()} {
				rec := get(k.h, path, key, "")
				if rec.Code != http.StatusOK || titleOf(t, rec) != liveTitle(i) {
					t.Errorf("%s = %d", path, rec.Code)
				}
			}
		}
	}
	if rec := get(k.h, "/delivery/v1/schema", k.published[tenantA], ""); rec.Code != http.StatusOK {
		t.Errorf("schema = %d", rec.Code)
	}
}

// US-R336 AC-8: a key of one project never reads another, with the other's
// header, preview token or document ids.
func TestDeliveryKeyNeverReadsAnotherProject(t *testing.T) {
	k := newKeyed(t)
	bTour := k.ids[tenantB]["tour"].String()
	for access, key := range map[string]string{"published": k.published[tenantA], "preview": k.preview[tenantA]} {
		for _, path := range []string{"/delivery/v1/post", "/delivery/v1/post/tour", "/delivery/v1/by-id/post/" + bTour, "/delivery/v1/schema", "/delivery/v1/singleton/settings"} {
			if rec := get(k.h, path, key, tenantB.String()); rec.Code != http.StatusForbidden {
				t.Errorf("%s key, B's header, %s = %d", access, path, rec.Code)
			}
		}
		for _, query := range []string{"", "?draft=true"} {
			for _, name := range []string{"tour", "wip"} {
				if rec := get(k.h, "/delivery/v1/by-id/post/"+k.ids[tenantB][name].String()+query, key, ""); rec.Code != http.StatusNotFound {
					t.Errorf("%s key, B's %s by id%s = %d", access, name, query, rec.Code)
				}
			}
		}
		if rec := get(k.h, "/delivery/v1/preview/post/wip?token="+previewToken(tenantB, "wip"), key, ""); rec.Code != http.StatusForbidden {
			t.Errorf("%s key, B's preview token = %d", access, rec.Code)
		}
	}
}

// A published key is given published content on every route; asking for a draft
// answers with the published version (US-R366 AC-3).
func TestPublishedKeyNeverReturnsADraft(t *testing.T) {
	k := newKeyed(t)
	key := k.published[tenantA]
	tour := k.ids[tenantA]["tour"].String()
	for _, path := range []string{"/delivery/v1/post/tour?draft=true", "/delivery/v1/by-id/post/" + tour + "?draft=true"} {
		rec := get(k.h, path, key, "")
		if rec.Code != http.StatusOK || titleOf(t, rec) != liveTitle(0) {
			t.Errorf("%s = %d, want the published version", path, rec.Code)
		}
	}
	for path, want := range map[string]int{
		"/delivery/v1/post/tour-next?draft=true":                                          http.StatusNotFound,
		"/delivery/v1/post/wip?draft=true":                                                http.StatusNotFound,
		"/delivery/v1/by-id/post/" + k.ids[tenantA]["wip"].String() + "?draft=true":       http.StatusNotFound,
		"/delivery/v1/preview/post/wip?token=" + previewToken(tenantA, "wip"):             http.StatusForbidden,
		"/delivery/v1/preview/post/tour-next?token=" + previewToken(tenantA, "tour-next"): http.StatusForbidden,
	} {
		if rec := get(k.h, path, key, ""); rec.Code != want {
			t.Errorf("%s = %d, want %d", path, rec.Code, want)
		}
	}
	for _, query := range []string{"", "?draft=true", "?fields=title", "?total=true", "?filter=slug%20%3D%3D%20%22wip%22"} {
		rec := get(k.h, "/delivery/v1/post"+query, key, "")
		if body := rec.Body.String(); rec.Code != http.StatusOK || strings.Contains(body, draftTitle(0)) || strings.Contains(body, draftTitle(2)) || strings.Contains(body, "tour-next") {
			t.Errorf("the list%s = %d and holds a draft", query, rec.Code)
		}
	}
}

// A preview key is given the draft when it asks for one, at the draft's
// address, the live address or by id, and published content otherwise.
func TestPreviewKeyReadsDrafts(t *testing.T) {
	k := newKeyed(t)
	key := k.preview[tenantA]
	ids := k.ids[tenantA]
	for path, want := range map[string]string{
		"/delivery/v1/post/tour-next?draft=true":                                          draftTitle(0),
		"/delivery/v1/post/tour?draft=true":                                               draftTitle(0),
		"/delivery/v1/post/wip?draft=true":                                                draftTitle(2),
		"/delivery/v1/by-id/post/" + ids["tour"].String() + "?draft=true":                 draftTitle(0),
		"/delivery/v1/by-id/post/" + ids["wip"].String() + "?draft=true":                  draftTitle(2),
		"/delivery/v1/post/tour":                                                          liveTitle(0),
		"/delivery/v1/post/tour?draft=false":                                              liveTitle(0),
		"/delivery/v1/preview/post/tour-next?token=" + previewToken(tenantA, "tour-next"): draftTitle(0),
	} {
		if rec := get(k.h, path, key, ""); rec.Code != http.StatusOK || titleOf(t, rec) != want {
			t.Errorf("%s = %d", path, rec.Code)
		}
	}
	for path, want := range map[string]int{
		"/delivery/v1/post/wip":                                            http.StatusNotFound,
		"/delivery/v1/post/none?draft=true":                                http.StatusNotFound,
		"/delivery/v1/by-id/post/nonsense?draft=true":                      http.StatusNotFound,
		"/delivery/v1/by-id/course/" + ids["wip"].String() + "?draft=true": http.StatusNotFound,
		"/delivery/v1/post?draft=true":                                     http.StatusBadRequest,
		"/delivery/v1/post/tour?draft=perhaps":                             http.StatusBadRequest,
	} {
		if rec := get(k.h, path, key, ""); rec.Code != want {
			t.Errorf("%s = %d, want %d", path, rec.Code, want)
		}
	}
}

// Every answer says what it depends on, and no answer to a preview key may be
// stored: a shared cache would hand a draft to the next caller.
func TestDeliveryKeyCacheHeaders(t *testing.T) {
	k := newKeyed(t)
	send := func(path, key string) http.Header {
		rec := get(k.h, path, key, "")
		if vary := rec.Header().Get("Vary"); !strings.Contains(vary, "Authorization") || !strings.Contains(vary, "X-Scope-OrgID") {
			t.Errorf("%s: Vary = %q", path, vary)
		}
		return rec.Header()
	}
	for _, path := range []string{
		"/delivery/v1/post", "/delivery/v1/post/tour", "/delivery/v1/post/tour?draft=true", "/delivery/v1/schema",
		"/delivery/v1/by-id/post/" + k.ids[tenantA]["wip"].String() + "?draft=true", "/delivery/v1/post/none",
		"/delivery/v1/preview/post/wip?token=" + previewToken(tenantA, "wip"),
	} {
		if h := send(path, k.preview[tenantA]); h.Get("Cache-Control") != "no-store" || h.Get("ETag") != "" {
			t.Errorf("preview key, %s: Cache-Control %q, ETag %q", path, h.Get("Cache-Control"), h.Get("ETag"))
		}
	}
	if h := send("/delivery/v1/post/tour", k.published[tenantA]); h.Get("Cache-Control") != "public, max-age=0, must-revalidate" || h.Get("ETag") == "" {
		t.Errorf("published key: Cache-Control %q, ETag %q", h.Get("Cache-Control"), h.Get("ETag"))
	}
	if h := send("/delivery/v1/post/none", k.published[tenantA]); h.Get("Cache-Control") != "no-store" {
		t.Errorf("published key, a missing document: Cache-Control %q", h.Get("Cache-Control"))
	}
	send("/delivery/v1/post/tour", "rk_pub_unknown")
}

// US-R337 AC-2: the next call with a revoked key is refused, also when it asks
// about an ETag it already holds. The project's other key goes on.
func TestRevokedDeliveryKeyIsRefusedAtOnce(t *testing.T) {
	k := newKeyed(t)
	first := get(k.h, "/delivery/v1/post/tour", k.published[tenantA], "")
	if first.Code != http.StatusOK {
		t.Fatalf("before: %d", first.Code)
	}
	if _, err := k.keys.RevokeKey(context.Background(), tenantA, k.keyIDs[tenantA]); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodGet, "/delivery/v1/post/tour", nil)
	r.Header.Set("Authorization", "Bearer "+k.published[tenantA])
	r.Header.Set("If-None-Match", first.Header().Get("ETag"))
	rec := httptest.NewRecorder()
	k.h.ServeHTTP(rec, r)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("after: %d, want 401", rec.Code)
	}
	if rec := get(k.h, "/delivery/v1/post/tour", k.preview[tenantA], ""); rec.Code != http.StatusOK {
		t.Errorf("the other key: %d", rec.Code)
	}
}

// US-R336 AC-10: nothing the delivery API logs or answers holds the key.
func TestDeliveryNeverWritesTheKey(t *testing.T) {
	k := newKeyed(t)
	for _, key := range []string{k.published[tenantA], k.preview[tenantA], k.published[tenantA][:60]} {
		for _, scope := range []string{"", tenantB.String()} {
			for _, path := range []string{"/delivery/v1/post/tour", "/delivery/v1/post/none", "/delivery/v1/post?limit=0"} {
				rec := get(k.h, path, key, scope)
				if secret := key[len(key)-20:]; strings.Contains(rec.Body.String()+k.logs.String(), secret) {
					t.Fatalf("%s wrote the key", path)
				}
			}
		}
	}
}
