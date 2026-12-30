package delivery

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/preview"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/testfake"
)

// A page in a folder and the addresses it had before (US-R123 AC-10). Names are
// rockfaker's, seed 42.
type movedSite struct {
	h    http.Handler
	s    *content.MemoryStore
	page content.Document
	a, b content.Folder
	last string
}

func newMovedSite(t *testing.T) *movedSite {
	t.Helper()
	m := &movedSite{s: content.NewMemoryStore(), last: content.Slugify(testfake.Album(3).Title)}
	ctx := context.Background()
	var err error
	must := func() {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	m.a, err = m.s.CreateFolder(ctx, tenantA, testfake.Album(0).Title, nil)
	must()
	m.b, err = m.s.CreateFolder(ctx, tenantA, testfake.Album(1).Title, &m.a.ID)
	must()
	m.page, err = m.s.Create(ctx, tenantA, content.CreateInput{Type: "post", Slug: m.last, FolderID: &m.a.ID, Title: testfake.Album(3).Title})
	must()
	_, err = m.s.Publish(ctx, tenantA, m.page.ID)
	must()
	m.h = NewRouter(Deps{Store: m.s, Schemas: schema.Static{R: reg(t)}, TrustHeaderWithoutToken: true, PreviewSecret: keyedPreviewSecret})
	return m
}

// move puts the page in a folder; publish makes it live there.
func (m *movedSite) move(t *testing.T, to *uuid.UUID, publish bool) string {
	t.Helper()
	d, err := m.s.SaveDraft(context.Background(), tenantA, m.page.ID, content.DraftInput{Folder: &content.Placement{ID: to}})
	if err == nil && publish {
		_, err = m.s.PublishDraft(context.Background(), tenantA, m.page.ID, nil, content.ActionPublished)
	}
	if err != nil {
		t.Fatal(err)
	}
	return d.Slug
}

func (m *movedSite) get(path string) *httptest.ResponseRecorder {
	return get(m.h, "/delivery/v1"+path, "", tenantA.String())
}

func encoded(slug string) string { return url.PathEscape(slug) }

func TestDeliveryTakesASlugWithFolders(t *testing.T) {
	m := newMovedSite(t)
	for _, slug := range []string{m.page.Slug, encoded(m.page.Slug)} {
		if rec := m.get("/post/" + slug); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"slug":"`+m.page.Slug+`"`) {
			t.Errorf("%s = %d %s", slug, rec.Code, rec.Body)
		}
		token := preview.Sign([]byte(keyedPreviewSecret), preview.Claims{
			Tenant: tenantA.String(), Type: "post", Slug: m.page.Slug, Exp: time.Now().Add(time.Hour).Unix(),
		})
		if rec := m.get("/preview/post/" + slug + "?token=" + token); rec.Code != http.StatusOK {
			t.Errorf("preview %s = %d %s", slug, rec.Code, rec.Body)
		}
	}
	for _, path := range []string{"/post/", "/post/" + m.a.Path, "/post/" + m.a.Path + "/", "/post/" + m.last} {
		if rec := m.get(path); rec.Code != http.StatusNotFound {
			t.Errorf("%s = %d %s", path, rec.Code, rec.Body)
		}
	}
}

// US-R310: a slug may hold letters such as å, and an address that writes it as
// a and a ring finds the page too.
func TestASlugWithSpecialLettersIsFoundHoweverItIsWritten(t *testing.T) {
	m := newMovedSite(t)
	const slug = "bl\u00e5b\u00e6r"
	doc, err := m.s.Create(t.Context(), tenantA, content.CreateInput{Type: "post", Slug: slug, Title: "x"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.s.Publish(t.Context(), tenantA, doc.ID); err != nil {
		t.Fatal(err)
	}
	for _, asked := range []string{slug, "bla\u030ab\u00e6r"} {
		if rec := m.get("/post/" + encoded(asked)); rec.Code != http.StatusOK {
			t.Errorf("%q = %d %s", asked, rec.Code, rec.Body)
		}
	}
}

func TestAnOldAddressRedirects(t *testing.T) {
	m := newMovedSite(t)
	first := m.page.Slug
	second := m.move(t, &m.b.ID, true)
	server := httptest.NewServer(http.StripPrefix("/cms", m.h)) // a proxy with a path of its own
	defer server.Close()
	for _, old := range []string{first, encoded(first)} {
		rec := m.get("/post/" + old + "?locale=en&fields=title")
		if rec.Code != http.StatusTemporaryRedirect {
			t.Fatalf("%s = %d %s", old, rec.Code, rec.Body)
		}
		if got, live := rec.Header().Get("Cache-Control"), m.get("/post/"+second).Header().Get("Cache-Control"); got != live || strings.Contains(got, "immutable") {
			t.Errorf("Cache-Control = %q, the page's is %q", got, live)
		}
		if body := rec.Body.String(); !strings.Contains(body, `"slug":"`+second+`"`) || strings.Contains(body, m.page.Title) {
			t.Errorf("body = %s", body)
		}
		if l := rec.Header().Get("Location"); strings.HasPrefix(l, "/") || strings.Contains(l, ":") {
			t.Errorf("Location = %q leaves the request's own site", l)
		}
		req, _ := http.NewRequest(http.MethodGet, server.URL+"/cms/delivery/v1/post/"+old+"?locale=en", nil)
		req.Header.Set("X-Scope-OrgID", tenantA.String())
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if res.StatusCode != http.StatusOK || res.Request.URL.Path != "/cms/delivery/v1/post/"+second || res.Request.URL.RawQuery != "locale=en" {
			t.Errorf("%s was followed to %s: %d", old, res.Request.URL, res.StatusCode)
		}
	}

	// A third address: both old ones lead straight to it.
	third := m.move(t, nil, true)
	for _, old := range []string{first, second} {
		if rec := m.get("/post/" + old); !strings.HasSuffix(rec.Header().Get("Location"), "../"+third) {
			t.Errorf("%s leads to %q", old, rec.Header().Get("Location"))
		}
	}
	// A draft at yet another address leads nobody there.
	next := m.move(t, &m.a.ID, false)
	if rec := m.get("/post/" + second); strings.Contains(rec.Body.String()+rec.Header().Get("Location"), next) {
		t.Errorf("an unpublished address is shown: %s", rec.Body)
	}
	// Another project, and another type, know nothing of it.
	for path, tenant := range map[string]string{"/post/" + second: tenantB.String(), "/course/" + second: tenantA.String()} {
		if rec := get(m.h, "/delivery/v1"+path, "", tenant); rec.Code != http.StatusNotFound || rec.Header().Get("Location") != "" {
			t.Errorf("%s for %s = %d", path, tenant, rec.Code)
		}
	}
	// Gone is gone, with the same answer as an address nobody had.
	if _, err := m.s.UnpublishDraft(context.Background(), tenantA, m.page.ID, nil); err != nil {
		t.Fatal(err)
	}
	if rec := m.get("/post/" + first); rec.Code != http.StatusNotFound || rec.Body.String() != m.get("/post/nobody").Body.String() {
		t.Errorf("an unpublished page = %d %s", rec.Code, rec.Body)
	}
}

func TestThePageAtAnAddressWinsOverAnOldOne(t *testing.T) {
	m := newMovedSite(t)
	m.move(t, nil, true)
	next, err := m.s.Create(context.Background(), tenantA, content.CreateInput{Type: "post", Slug: m.page.Slug, Title: testfake.Album(4).Title})
	if err == nil {
		_, err = m.s.Publish(context.Background(), tenantA, next.ID)
	}
	if err != nil {
		t.Fatal(err)
	}
	if rec := m.get("/post/" + m.page.Slug); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), next.ID.String()) {
		t.Errorf("the address = %d %s", rec.Code, rec.Body)
	}
}

// A preview key that follows an old address keeps asking for the draft, and
// nothing it gets is cached.
func TestAnOldAddressWithAPreviewKey(t *testing.T) {
	k := newKeyed(t)
	key := k.preview[tenantA]
	rec := get(k.h, "/delivery/v1/post/tour?draft=true", key, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("the live address of a page with a draft elsewhere = %d", rec.Code)
	}
	store := content.NewMemoryStore()
	d, err := store.Create(t.Context(), tenantA, content.CreateInput{Type: "post", Slug: "one", Title: draftTitle(0)})
	if err == nil {
		_, err = store.Publish(t.Context(), tenantA, d.ID)
	}
	slug := "two"
	if err == nil {
		_, err = store.SaveDraft(t.Context(), tenantA, d.ID, content.DraftInput{Slug: &slug})
	}
	if err == nil {
		_, err = store.Publish(t.Context(), tenantA, d.ID)
	}
	if err != nil {
		t.Fatal(err)
	}
	h := NewRouter(Deps{Store: store, Schemas: schema.Static{R: reg(t)}, Keys: k.keys})
	rec = get(h, "/delivery/v1/post/one?draft=true", key, "")
	if rec.Code != http.StatusTemporaryRedirect || rec.Header().Get("Location") != "two?draft=true" || rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("= %d %q %q", rec.Code, rec.Header().Get("Location"), rec.Header().Get("Cache-Control"))
	}
}

// A slug takes the rest of the path, and no other route's.
func TestASlugAnswersForNoOtherRoute(t *testing.T) {
	m := newMovedSite(t)
	id := m.page.ID.String()
	for path, want := range map[string]int{
		"/by-id/post/" + id:          http.StatusOK,
		"/by-id/post":                http.StatusNotFound,
		"/singleton/post":            http.StatusNotFound,
		"/singleton/post/x":          http.StatusNotFound,
		"/preview/post/" + m.last:    http.StatusUnauthorized,
		"/preview/post/a/b":          http.StatusUnauthorized,
		"/schema":                    http.StatusOK,
		"/schema/x":                  http.StatusNotFound,
		"/post":                      http.StatusOK,
		"/post/../" + m.page.Slug:    http.StatusTemporaryRedirect, // Go's own: the path without ".."
		"/post/by-id/" + id:          http.StatusNotFound,
		"/post/" + m.page.Slug + "/": http.StatusNotFound,
	} {
		rec := m.get(path)
		if rec.Code != want {
			t.Errorf("%s = %d %s, want %d", path, rec.Code, rec.Body, want)
		}
	}
	if list := m.get("/post").Body.String(); !strings.Contains(list, `"slug":"`+m.page.Slug+`"`) {
		t.Errorf("the list = %s", list)
	}
}
