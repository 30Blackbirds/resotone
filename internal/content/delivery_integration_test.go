//go:build integration

package content_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/delivery"
	"github.com/30blackbirds/resotone/internal/persistence"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/testfake"
	"github.com/30blackbirds/resotone/internal/testpg"
)

// What visitors get while a published page goes to the bin, comes back and is
// deleted for good (US-R125): the page, then nothing, until it is published
// again.
func TestDeliveryOfADocumentThroughTheBin(t *testing.T) {
	ctx := context.Background()
	pool, dsn := testpg.PoolDSN(t)
	if _, err := persistence.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	store := content.NewPostgresStore(testpg.AppPool(t, pool, dsn, "content_delivery_it"))
	reg, err := schema.Load(os.DirFS("../query/testdata/schema"))
	if err != nil {
		t.Fatal(err)
	}
	site := delivery.NewRouter(delivery.Deps{Store: store, Schemas: schema.Static{R: reg}, TrustHeaderWithoutToken: true})

	tenant, band, album := uuid.New(), testfake.Band(0).Name, testfake.Album(0).Title
	d, err := store.Create(ctx, tenant, content.CreateInput{Type: "article", Slug: "one", Title: band, Body: json.RawMessage(`{"kind":"news"}`)})
	if err != nil {
		t.Fatal(err)
	}
	visitorsSee := func(when, title string) {
		t.Helper()
		for _, path := range []string{"/article/one", "/article/one-2", "/by-id/article/" + d.ID.String(), "/article"} {
			r := httptest.NewRequest(http.MethodGet, "/delivery/v1"+path, nil)
			r.Header.Set("X-Scope-OrgID", tenant.String())
			w := httptest.NewRecorder()
			site.ServeHTTP(w, r)
			want := title != "" && path != "/article/one-2"
			if got := strings.Contains(w.Body.String(), d.ID.String()); got != want {
				t.Errorf("%s: %s = %d %s; there = %v, want %v", when, path, w.Code, w.Body, got, want)
			}
			if want && !strings.Contains(w.Body.String(), title) {
				t.Errorf("%s: %s does not say %q: %s", when, path, title, w.Body)
			}
		}
	}
	must := func(_ any, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}

	visitorsSee("draft", "")
	must(store.Publish(ctx, tenant, d.ID))
	must(store.SaveDraft(ctx, tenant, d.ID, content.DraftInput{Title: &album}))
	visitorsSee("published", band)
	must(store.SoftDelete(ctx, tenant, d.ID))
	visitorsSee("in the bin", "")
	must(store.Restore(ctx, tenant, d.ID, ""))
	visitorsSee("restored", "")
	must(store.Publish(ctx, tenant, d.ID))
	visitorsSee("published again", album)
	must(store.SoftDelete(ctx, tenant, d.ID))
	must(store.Restore(ctx, tenant, d.ID, "one-2"))
	visitorsSee("restored at another slug", "")
	must(store.SoftDelete(ctx, tenant, d.ID))
	must(nil, store.Purge(ctx, tenant, d.ID))
	visitorsSee("deleted for good", "")
}

// A link and a reference name a document only while it is published and in the
// same project (US-R234, US-R236), with the address it has now.
func TestDeliveryNamesOnlyWhatIsPublished(t *testing.T) {
	ctx := context.Background()
	pool, dsn := testpg.PoolDSN(t)
	if _, err := persistence.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	store := content.NewPostgresStore(testpg.AppPool(t, pool, dsn, "content_links_it"))
	reg := schema.Build([]schema.Component{
		{Name: "band", Kind: schema.KindContentType},
		{Name: "album", Kind: schema.KindContentType, Fields: []schema.Field{
			{Name: "more", Type: schema.TypeLink},
			{Name: "bands", Type: schema.TypeReference, Refs: []string{"band", "album"}, Multiple: true},
		}},
	})
	site := delivery.NewRouter(delivery.Deps{Store: store, Schemas: schema.Static{R: reg}, TrustHeaderWithoutToken: true})
	must := func(d content.Document, err error) content.Document {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	ours, theirs := uuid.New(), uuid.New()
	band := func(project uuid.UUID, slug string) content.Document {
		t.Helper()
		return must(store.Create(ctx, project, content.CreateInput{Type: "band", Slug: slug, Title: testfake.Band(0).Name}))
	}
	live, foreign, draft := band(ours, "live"), band(theirs, "foreign"), band(ours, "draft")
	must(store.Publish(ctx, ours, live.ID))
	must(store.Publish(ctx, theirs, foreign.ID))
	for slug, target := range map[string]content.Document{"to-live": live, "to-foreign": foreign, "to-draft": draft} {
		body, err := json.Marshal(map[string]any{
			"more":  map[string]any{"kind": "page", "target": target.ID},
			"bands": []any{foreign.ID, target.ID, draft.ID},
		})
		if err != nil {
			t.Fatal(err)
		}
		must(store.Publish(ctx, ours, must(store.Create(ctx, ours, content.CreateInput{Type: "album", Slug: slug, Title: testfake.Album(0).Title, Body: body})).ID))
	}
	named := func(when, path, slug string) {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet, "/delivery/v1/"+path, nil)
		r.Header.Set("X-Scope-OrgID", ours.String())
		w := httptest.NewRecorder()
		site.ServeHTTP(w, r)
		got := w.Body.String()
		if w.Code != http.StatusOK || strings.Contains(got, foreign.ID.String()) || strings.Contains(got, draft.ID.String()) {
			t.Errorf("%s: %s = %d %s; want nothing about the others", when, path, w.Code, got)
		}
		want := 0
		if slug != "" {
			want = 2 // the link and the reference
		}
		if n := strings.Count(got, `"id":"`+live.ID.String()+`","slug":"`+slug+`","type":"band"`); n != want {
			t.Errorf("%s: %s names the band %d times at %q, want %d: %s", when, path, n, slug, want, got)
		}
	}
	named("a draft", "album/to-draft", "")
	named("another project", "album/to-foreign", "")
	named("published", "album/to-live", "live")
	named("published, in a list", "album?fields=*", "live")
	moved := "moved"
	if _, err := store.SaveDraft(ctx, ours, live.ID, content.DraftInput{Slug: &moved}); err != nil {
		t.Fatal(err)
	}
	named("moved in a draft", "album/to-live", "live")
	must(store.Publish(ctx, ours, live.ID))
	named("moved", "album/to-live", "moved")
	must(store.SoftDelete(ctx, ours, live.ID))
	named("in the bin", "album/to-live", "")
	named("in the bin, in a list", "album?fields=*", "")
}
