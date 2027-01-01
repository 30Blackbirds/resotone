package delivery

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/preview"
	"github.com/30blackbirds/resotone/internal/ratelimit"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/testfake"
	"github.com/30blackbirds/resotone/internal/users"
)

const keyedPreviewSecret = "preview-secret-for-tests"

// keyedAPI is the delivery API over two projects with the same kinds of content,
// each with a key of both accesses. The project's "tour" is published and has a newer draft at another address;
// "wip" was never published.
type keyedAPI struct {
	h         http.Handler
	docs      *content.MemoryStore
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
		docs: s, keys: users.NewMemoryStore(), published: map[uuid.UUID]string{}, preview: map[uuid.UUID]string{},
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
		// Without a code: here the key is what does not read the draft.
		if rec := get(k.h, "/delivery/v1/preview/post/wip?token="+previewToken(tenantB, "wip"), key, ""); rec.Code != http.StatusForbidden || strings.Contains(rec.Body.String(), `"code"`) {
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
	for name, key := range map[string]string{"missing": "", "malformed": "rk_pub_unknown"} {
		if h := send("/delivery/v1/post/tour", key); h.Get("Cache-Control") != "no-store" {
			t.Errorf("%s key: Cache-Control %q", name, h.Get("Cache-Control"))
		}
	}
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

// limitedKeys is newKeyed's API with a limit on wrong keys and a clock the test
// moves. 10.0.0.0/8 is the trusted proxy.
type limitedKeys struct {
	keyedAPI
	now time.Time
}

func newLimited(t *testing.T, limit int) *limitedKeys {
	t.Helper()
	l := &limitedKeys{keyedAPI: newKeyed(t), now: time.Unix(1_000_000, 0)}
	l.h = NewRouter(Deps{
		Store: content.NewMemoryStore(), Schemas: schema.Static{R: reg(t)}, Keys: l.keys,
		WrongKeys: ratelimit.PerSource(
			ratelimit.Rule{Limit: limit, Window: time.Minute},
			[]netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")},
			func() time.Time { return l.now },
		),
	})
	return l
}

// from asks for the post list with key, from a peer address that may forward
// for another one.
func (l *limitedKeys) from(remote, forwardedFor, key string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, "/delivery/v1/post", nil)
	r.RemoteAddr = remote + ":4711"
	r.Header.Set("Authorization", "Bearer "+key)
	if forwardedFor != "" {
		r.Header.Set("X-Forwarded-For", forwardedFor)
	}
	rec := httptest.NewRecorder()
	l.h.ServeHTTP(rec, r)
	return rec
}

// US-R366 AC-2 and AC-7, with the real keys: each kind of wrong key is named
// and counted, the one over the limit is told to wait, a right key gets in all
// the same, another address is not affected, and the window ends.
func TestWrongDeliveryKeysAreLimitedPerAddress(t *testing.T) {
	l := newLimited(t, 4)
	ctx := t.Context()
	soon := time.Now().Add(20 * time.Millisecond)
	_, expired, err := l.keys.CreateKey(ctx, tenantA, users.NewAPIKey{Name: testfake.Venue(2).Name, Access: auth.DeliveryPublished, ExpiresAt: &soon})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Until(soon))
	revoked := l.published[tenantA]
	if _, err := l.keys.RevokeKey(ctx, tenantA, l.keyIDs[tenantA]); err != nil {
		t.Fatal(err)
	}
	unknown := strings.Repeat("A", 43)
	unknown = l.preview[tenantA][:len(l.preview[tenantA])-43] + unknown

	const site, other = "203.0.113.7", "203.0.113.8"
	for _, c := range []struct{ key, want string }{
		{"rsk_not-a-delivery-key", "malformed"},
		{unknown, "unknown"},
		{revoked, "revoked"},
		{expired, "expired"},
	} {
		if rec := l.from(site, "", c.key); rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), c.want) {
			t.Errorf("%s key = %d %s", c.want, rec.Code, rec.Body)
		}
	}
	l.now = l.now.Add(20 * time.Second)
	rec := l.from(site, "", revoked)
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") != "40" || rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("over the limit = %d, Retry-After %q, Cache-Control %q", rec.Code, rec.Header().Get("Retry-After"), rec.Header().Get("Cache-Control"))
	}
	if rec := l.from(site, "", l.published[tenantB]); rec.Code != http.StatusOK {
		t.Errorf("a right key from the same address = %d, want 200", rec.Code)
	}
	if rec := l.from(other, "", revoked); rec.Code != http.StatusUnauthorized {
		t.Errorf("another address = %d, want 401", rec.Code)
	}
	l.now = l.now.Add(40 * time.Second)
	if rec := l.from(site, "", revoked); rec.Code != http.StatusUnauthorized {
		t.Errorf("after the window = %d, want 401", rec.Code)
	}
}

// Only a trusted proxy says whom it forwards for.
func TestWrongDeliveryKeysAreCountedForTheRealAddress(t *testing.T) {
	l := newLimited(t, 1)
	for i, want := range []int{http.StatusUnauthorized, http.StatusTooManyRequests} {
		if rec := l.from("203.0.113.7", fmt.Sprintf("198.51.100.%d", i), "wrong"); rec.Code != want {
			t.Errorf("a new forged address, call %d = %d, want %d", i+1, rec.Code, want)
		}
	}
	for i := range 2 {
		if rec := l.from("10.0.0.2", fmt.Sprintf("198.51.100.%d", i), "wrong"); rec.Code != http.StatusUnauthorized {
			t.Errorf("client %d behind the proxy = %d, want 401", i+1, rec.Code)
		}
	}
	if rec := l.from("10.0.0.2", "198.51.100.0", "wrong"); rec.Code != http.StatusTooManyRequests {
		t.Errorf("the same client behind the proxy = %d, want 429", rec.Code)
	}
}

// told is the status and the time an answer gives, of a document or of the
// first in a list.
func told(t *testing.T, h http.Handler, path, key string) (string, time.Time) {
	t.Helper()
	rec := get(h, path, key, "")
	var out struct {
		Envelope
		Items []Envelope `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("%s = %d %s", path, rec.Code, rec.Body)
	}
	env := out.Envelope
	if len(out.Items) > 0 {
		env = out.Items[0]
	}
	if env.UpdatedAt == nil {
		t.Fatalf("%s has no updatedAt: %s", path, rec.Body)
	}
	return env.Status, *env.UpdatedAt
}

// US-R365 AC-1: published content is "published", with the time it was last
// changed, whatever is saved in the draft and whichever route reads it.
func TestPublishedAnswerTellsStatusAndTimeOfWhatIsLive(t *testing.T) {
	k := newKeyed(t)
	id := k.ids[tenantA]["tour"]
	live, err := k.docs.Get(t.Context(), tenantA, id)
	if err != nil {
		t.Fatal(err)
	}
	read := func(when string) {
		t.Helper()
		for _, key := range []string{k.published[tenantA], k.preview[tenantA]} {
			for _, path := range []string{"/delivery/v1/post/tour", "/delivery/v1/by-id/post/" + id.String(), "/delivery/v1/post?fields=title"} {
				if status, at := told(t, k.h, path, key); status != "published" || !at.Equal(live.UpdatedAt) {
					t.Errorf("%s: %s = %s %s, want published %s", when, path, status, at, live.UpdatedAt)
				}
			}
		}
		if status, at := told(t, k.h, "/delivery/v1/post/tour?draft=true", k.published[tenantA]); status != "published" || !at.Equal(live.UpdatedAt) {
			t.Errorf("%s: a published key that asks for the draft is told %s %s", when, status, at)
		}
	}
	read("with a draft")
	title := draftTitle(3)
	if _, err := k.docs.SaveDraft(t.Context(), tenantA, id, content.DraftInput{Title: &title}); err != nil {
		t.Fatal(err)
	}
	read("the draft saved again")
	if _, err := k.docs.Discard(t.Context(), tenantA, id, nil); err != nil {
		t.Fatal(err)
	}
	read("the draft discarded")
	if _, err := k.docs.SaveDraft(t.Context(), tenantA, id, content.DraftInput{Title: &title}); err != nil {
		t.Fatal(err)
	}
	if _, err := k.docs.PublishDraft(t.Context(), tenantA, id, nil, content.ActionPublished); err != nil {
		t.Fatal(err)
	}
	if status, at := told(t, k.h, "/delivery/v1/post/"+"tour", k.published[tenantA]); status != "published" || !at.After(live.UpdatedAt) {
		t.Errorf("after a publish = %s %s, want a later time than %s", status, at, live.UpdatedAt)
	}
}

// A preview tells what is saved: that a live document has changes, and when
// they were saved.
func TestPreviewAnswerTellsStatusAndTimeOfTheDraft(t *testing.T) {
	k := newKeyed(t)
	live, err := k.docs.Get(t.Context(), tenantA, k.ids[tenantA]["tour"])
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{
		"/delivery/v1/post/tour?draft=true":                                               "changed",
		"/delivery/v1/by-id/post/" + live.ID.String() + "?draft=true":                     "changed",
		"/delivery/v1/preview/post/tour-next?token=" + previewToken(tenantA, "tour-next"): "changed",
		"/delivery/v1/post/wip?draft=true":                                                "draft",
	} {
		if status, at := told(t, k.h, path, k.preview[tenantA]); status != want || !at.After(live.UpdatedAt) {
			t.Errorf("%s = %s %s, want %s after %s", path, status, at, want, live.UpdatedAt)
		}
	}
}

// US-R368 AC-5: a key of either kind reads the content model.
func TestBothKeysReadTheSchema(t *testing.T) {
	k := newKeyed(t)
	for _, key := range []string{k.published[tenantA], k.preview[tenantA]} {
		rec := get(k.h, "/delivery/v1/schema", key, "")
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"docTypes":{`) || !strings.Contains(rec.Body.String(), `"post"`) {
			t.Errorf("schema = %d %s", rec.Code, rec.Body)
		}
	}
}
