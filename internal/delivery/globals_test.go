package delivery

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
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

// US-R369: the site reads global settings and navigations with the singleton
// call. Names from rockfaker, seed 42.
func globalsRegistry() *schema.Registry {
	return schema.Build([]schema.Component{
		{Name: "page", Kind: schema.KindContentType, Fields: []schema.Field{{Name: "title", Type: schema.TypeString}}},
		{Name: "General", Kind: schema.KindGlobal, Fields: []schema.Field{{Name: "siteName", Type: schema.TypeString}}},
		schema.NewNavigation("Header"),
	})
}

type globalsSite struct {
	t *testing.T
	s *content.MemoryStore
	h http.Handler
}

const previewKey = "preview-secret"

func newGlobalsSite(t *testing.T) globalsSite {
	s := content.NewMemoryStore()
	return globalsSite{t: t, s: s, h: NewRouter(Deps{Store: s, Schemas: schema.Static{R: globalsRegistry()}, TrustHeaderWithoutToken: true, PreviewSecret: previewKey})}
}

func (g globalsSite) create(typ, slug, title, body string) content.Document {
	g.t.Helper()
	d, err := g.s.Create(context.Background(), tenantA, content.CreateInput{Type: typ, Slug: slug, Title: title, Body: json.RawMessage(body)})
	if err != nil {
		g.t.Fatal(err)
	}
	return d
}

func (g globalsSite) publish(id uuid.UUID) {
	g.t.Helper()
	if _, err := g.s.Publish(context.Background(), tenantA, id); err != nil {
		g.t.Fatal(err)
	}
}

func (g globalsSite) read(path string) (int, Envelope) {
	g.t.Helper()
	rec := get(g.h, path, "", tenantA.String())
	var env Envelope
	if rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
			g.t.Fatal(err)
		}
	}
	return rec.Code, env
}

func item(key, label, kind, target string) map[string]any {
	return map[string]any{"_key": key, "label": label, "link": map[string]any{"kind": kind, "target": target}}
}

func TestTheSiteReadsANavigationByName(t *testing.T) {
	g := newGlobalsSite(t)
	about := g.create("page", "about", testfake.Album(0).Title, `{}`)
	g.publish(about.ID)
	hidden := g.create("page", "hidden", testfake.Album(1).Title, `{}`)
	gone := g.create("page", "gone", testfake.Album(2).Title, `{}`)
	g.publish(gone.ID)
	if _, err := g.s.SoftDelete(context.Background(), tenantA, gone.ID); err != nil {
		t.Fatal(err)
	}
	address := "https://" + testfake.Organisation(0).Hostname + "/"
	items := []any{
		item("a", testfake.Album(0).Title, "page", about.ID.String()),
		item("b", testfake.Venue(0).Name, "url", address),
		item("c", testfake.Album(1).Title, "page", hidden.ID.String()),
		item("d", testfake.Album(2).Title, "page", gone.ID.String()),
	}
	items[1].(map[string]any)["link"].(map[string]any)["newTab"] = true
	body, _ := json.Marshal(map[string]any{"items": items})
	nav := g.create("Header", "header", "Header", string(body))

	// Only published global settings are returned.
	if code, _ := g.read("/delivery/v1/singleton/Header"); code != http.StatusNotFound {
		t.Fatalf("unpublished navigation = %d, want 404", code)
	}
	g.publish(nav.ID)

	// The page is renamed after the menu was saved: the item carries the slug
	// it has now.
	newSlug := "about-us"
	if _, err := g.s.SaveDraft(context.Background(), tenantA, about.ID, content.DraftInput{Slug: &newSlug}); err != nil {
		t.Fatal(err)
	}
	if _, err := g.s.PublishDraft(context.Background(), tenantA, about.ID, nil, content.ActionPublished); err != nil {
		t.Fatal(err)
	}
	code, env := g.read("/delivery/v1/singleton/Header")
	if code != http.StatusOK {
		t.Fatalf("navigation = %d", code)
	}
	got, _ := env.Data["items"].([]any)
	if len(got) != 2 {
		t.Fatalf("items = %v, want the published page and the address; unpublished and deleted pages left out", got)
	}
	page := got[0].(map[string]any)
	if page["label"] != testfake.Album(0).Title || page["kind"] != "page" ||
		page["page"].(map[string]any)["slug"] != newSlug || page["page"].(map[string]any)["id"] != about.ID.String() {
		t.Fatalf("page item = %v", page)
	}
	// A link that holds the page's id finds it at the same place as before
	// (US-R123 AC-6).
	if code, env := g.read("/delivery/v1/by-id/page/" + about.ID.String()); code != http.StatusOK || env.Slug != newSlug {
		t.Fatalf("the page by its id = %d at %q", code, env.Slug)
	}
	link := got[1].(map[string]any)
	if link["url"] != address || link["kind"] != "url" || link["newTab"] != true {
		t.Fatalf("address item = %v, want the address unchanged", link)
	}

	// C40: a page that goes to the bin takes its item off the site, and the
	// item is back with the page.
	labels := func() int {
		_, env := g.read("/delivery/v1/singleton/Header")
		items, _ := env.Data["items"].([]any)
		return len(items)
	}
	if _, err := g.s.SoftDelete(context.Background(), tenantA, about.ID); err != nil {
		t.Fatal(err)
	}
	if n := labels(); n != 1 {
		t.Fatalf("with the page in the bin the menu has %d items, want 1", n)
	}
	if _, err := g.s.Restore(context.Background(), tenantA, about.ID, ""); err != nil {
		t.Fatal(err)
	}
	g.publish(about.ID)
	if n := labels(); n != 2 {
		t.Fatalf("with the page back the menu has %d items, want 2", n)
	}

	// An unknown navigation is 404.
	if code, _ := g.read("/delivery/v1/singleton/Sidebar"); code != http.StatusNotFound {
		t.Fatalf("unknown navigation = %d, want 404", code)
	}
}

func TestTheSiteReadsPublishedGlobalSettingsAndPreviewsTheDraft(t *testing.T) {
	g := newGlobalsSite(t)
	published := testfake.Band(0).Name
	d := g.create("General", "general", "General", `{"siteName":"`+published+`"}`)
	g.publish(d.ID)

	// A saved change that is not published is not served...
	changed := testfake.Band(1).Name
	body := json.RawMessage(`{"siteName":"` + changed + `"}`)
	if _, err := g.s.SaveDraft(context.Background(), tenantA, d.ID, content.DraftInput{Body: &body}); err != nil {
		t.Fatal(err)
	}
	if _, env := g.read("/delivery/v1/singleton/General"); env.Data["siteName"] != published {
		t.Fatalf("siteName = %v, want the published %q", env.Data["siteName"], published)
	}
	// ...but draft mode with a preview key returns it.
	tok := preview.Sign([]byte(previewKey), preview.Claims{Tenant: tenantA.String(), Type: "General", Slug: "general", Exp: time.Now().Add(time.Minute).Unix()})
	rec := get(g.h, "/delivery/v1/preview/General/general?token="+tok, "", "")
	var env Envelope
	_ = json.Unmarshal(rec.Body.Bytes(), &env)
	if rec.Code != http.StatusOK || env.Data["siteName"] != changed {
		t.Fatalf("preview = %d %s", rec.Code, rec.Body)
	}
}

// US-R151 AC-4: the site fills in the title pattern, so what it is served is what
// was typed, also a placeholder it may not know. US-R155 AC-5: publishing one
// global leaves the draft of another alone.
func TestATitlePatternIsServedAsItWasTyped(t *testing.T) {
	g := newGlobalsSite(t)
	pattern := "{page} · {unknown} · " + testfake.Band(0).Name
	body, _ := json.Marshal(map[string]any{"siteName": pattern})
	general := g.create("General", "general", "General", string(body))
	g.create("Header", "header", "Header", `{"items":[]}`)
	g.publish(general.ID)
	if code, env := g.read("/delivery/v1/singleton/General"); code != http.StatusOK || env.Data["siteName"] != pattern {
		t.Fatalf("served = %d %v, want %q", code, env.Data["siteName"], pattern)
	}
	if code, _ := g.read("/delivery/v1/singleton/Header"); code != http.StatusNotFound {
		t.Fatalf("the other global = %d, want it still unpublished", code)
	}
}

// An item the site cannot use is left out; a value that is not a list of
// items is served as it is stored.
func TestANavigationLeavesOutWhatItCannotServe(t *testing.T) {
	g := newGlobalsSite(t)
	items := []any{
		item("a", testfake.Venue(0).Name, "mail", "someone"),
		item("b", testfake.Venue(1).Name, "page", "not-an-id"),
		item("c", testfake.Venue(2).Name, "page", uuid.NewString()),
	}
	body, _ := json.Marshal(map[string]any{"items": items})
	g.publish(g.create("Header", "header", "Header", string(body)).ID)
	if code, env := g.read("/delivery/v1/singleton/Header"); code != http.StatusOK || len(env.Data["items"].([]any)) != 0 {
		t.Fatalf("navigation = %d %v, want no items", code, env.Data["items"])
	}

	// Not a list: served unchanged.
	other := newGlobalsSite(t)
	other.publish(other.create("Header", "header", "Header", `{"items":"soon"}`).ID)
	if code, env := other.read("/delivery/v1/singleton/Header"); code != http.StatusOK || env.Data["items"] != "soon" {
		t.Fatalf("navigation = %d %v", code, env.Data["items"])
	}
}

// failingGet is a store whose page lookups fail.
type failingGet struct{ *content.MemoryStore }

func (failingGet) Get(context.Context, uuid.UUID, uuid.UUID) (content.Document, error) {
	return content.Document{}, errors.New("database gone")
}

func TestANavigationWhosePagesCannotBeReadIsAnError(t *testing.T) {
	s := content.NewMemoryStore()
	page := uuid.NewString()
	body, _ := json.Marshal(map[string]any{"items": []any{item("a", testfake.Album(0).Title, "page", page)}})
	d, err := s.Create(context.Background(), tenantA, content.CreateInput{Type: "Header", Slug: "header", Title: "Header", Body: body})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Publish(context.Background(), tenantA, d.ID); err != nil {
		t.Fatal(err)
	}
	h := NewRouter(Deps{Store: failingGet{s}, Schemas: schema.Static{R: globalsRegistry()}, TrustHeaderWithoutToken: true})
	if rec := get(h, "/delivery/v1/singleton/Header", "", tenantA.String()); rec.Code != http.StatusInternalServerError {
		t.Fatalf("navigation with a failing store = %d %s, want 500", rec.Code, rec.Body)
	}
}

func TestOnlyANavigationTypeIsResolved(t *testing.T) {
	h := &Handlers{}
	env := Envelope{Type: "Unknown", Data: map[string]any{"items": []any{"x"}}}
	if err := h.withNavigation(context.Background(), tenantA, env, nil); err != nil {
		t.Fatal(err)
	}
	if err := h.withNavigation(context.Background(), tenantA, env, globalsRegistry()); err != nil {
		t.Fatal(err)
	}
	if got := env.Data["items"].([]any); len(got) != 1 {
		t.Fatalf("items of an unknown type were changed: %v", got)
	}
}

// US-R369: a site with a key that may preview reads a global's draft with
// ?draft=true, also one that was never published; a published key does not.
func TestAGlobalsDraftWithAKey(t *testing.T) {
	g := newGlobalsSite(t)
	published, changed := testfake.Band(0).Name, testfake.Band(1).Name
	d := g.create("General", "general", "General", `{"siteName":"`+published+`"}`)
	g.publish(d.ID)
	body := json.RawMessage(`{"siteName":"` + changed + `"}`)
	if _, err := g.s.SaveDraft(context.Background(), tenantA, d.ID, content.DraftInput{Body: &body}); err != nil {
		t.Fatal(err)
	}
	g.create("Header", "header", "Header", `{"items":[]}`)

	keys := users.NewMemoryStore()
	h := NewRouter(Deps{Store: g.s, Schemas: schema.Static{R: globalsRegistry()}, Keys: keys, PreviewSecret: previewKey})
	for i, tc := range []struct {
		access   auth.DeliveryAccess
		siteName string
		header   int
	}{
		{auth.DeliveryPreview, changed, http.StatusOK},
		{auth.DeliveryPublished, published, http.StatusNotFound},
	} {
		_, key, err := keys.CreateKey(context.Background(), tenantA, users.NewAPIKey{Name: testfake.Venue(i).Name, Access: tc.access})
		if err != nil {
			t.Fatal(err)
		}
		rec := get(h, "/delivery/v1/singleton/General?draft=true", key, "")
		var env Envelope
		_ = json.Unmarshal(rec.Body.Bytes(), &env)
		if rec.Code != http.StatusOK || env.Data["siteName"] != tc.siteName {
			t.Errorf("%v key: General = %d %v, want %q", tc.access, rec.Code, env.Data["siteName"], tc.siteName)
		}
		if rec := get(h, "/delivery/v1/singleton/Header?draft=true", key, ""); rec.Code != tc.header {
			t.Errorf("%v key: a menu never published = %d, want %d", tc.access, rec.Code, tc.header)
		}
	}
}
