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
