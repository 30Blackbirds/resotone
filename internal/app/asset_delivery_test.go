package app

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/delivery"
	"github.com/30blackbirds/resotone/internal/media"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/schema/fixture"
	"github.com/30blackbirds/resotone/internal/testfake"
)

func pngOf(t *testing.T, w, h int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// What a site receives about a file is the file's own, read at each request:
// a page published once shows every later change (US-R281 to US-R284, US-R288).
func TestPublishedPageDeliversTheFilesOwnDetails(t *testing.T) {
	ctx := context.Background()
	reg := fixture.WithImageAlt()
	docs, tenant := content.NewMemoryStore(), uuid.New()
	svc := media.NewService(media.NewMemoryStore(), media.NewMemoryBackend(), media.NewURLBuilder("https://cdn.example"))
	h := delivery.NewRouter(delivery.Deps{
		Store: docs, Schemas: schema.Static{R: reg}, Assets: &mediaAssetResolver{media: svc},
		TrustHeaderWithoutToken: true, DefaultLocale: "da",
	})
	file, err := svc.Add(ctx, tenant, media.UploadInput{Filename: "stage.png", Data: pngOf(t, 8, 4)})
	if err != nil {
		t.Fatal(err)
	}
	own := testfake.Text(3)
	publish := func(slug, block string) {
		t.Helper()
		d, err := docs.Create(ctx, tenant, content.CreateInput{
			Type: "page", Slug: slug, Title: testfake.Album(0).Title, Body: json.RawMessage(`{"body":[` + block + `]}`),
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := docs.Publish(ctx, tenant, d.ID); err != nil {
			t.Fatal(err)
		}
	}
	id := file.ID.String()
	publish("plain", `{"_type":"image","_key":"a","asset":"`+id+`"}`)
	publish("own", `{"_type":"image","_key":"a","asset":"`+id+`","alt":{"da":"`+own+`"}}`)
	deliver := func(slug, locale string) map[string]any {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet, "/delivery/v1/page/"+slug+"?locale="+locale, nil)
		r.Header.Set("X-Scope-OrgID", tenant.String())
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		var env struct {
			Components []map[string]any `json:"components"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil || len(env.Components) != 1 {
			t.Fatalf("GET %s = %d %s (%v)", slug, rec.Code, rec.Body, err)
		}
		asset, _ := env.Components[0]["asset"].(map[string]any)
		return asset
	}
	update := func(p media.Patch) {
		t.Helper()
		if _, err := svc.Update(ctx, tenant, file.ID, p); err != nil {
			t.Fatal(err)
		}
	}
	expect := func(what string, got map[string]any, want map[string]any) {
		t.Helper()
		for k, v := range want {
			if g, ok := got[k]; !ok || g != v {
				t.Errorf("%s: %s = %v, want %v", what, k, g, v)
			}
		}
	}

	expect("a file that says nothing", deliver("plain", "da"), map[string]any{"alt": "", "copyright": "", "decorative": false})

	main, english, credit := testfake.Text(0), testfake.Text(1), "© "+testfake.Person(0).Name
	update(media.Patch{
		Alt: &main, AltTexts: map[string]string{"en": english}, Copyright: &credit,
		FocusSet: true, Focus: &media.Focus{X: 0.25, Y: 0.75},
	})
	got := deliver("plain", "da")
	expect("the main language", got, map[string]any{"alt": main, "copyright": credit, "decorative": false})
	if f, _ := got["focus"].(map[string]any); f["x"] != 0.25 || f["y"] != 0.75 {
		t.Errorf("focus = %v", got["focus"])
	}
	expect("a language with its own text", deliver("plain", "en"), map[string]any{"alt": english})
	expect("a language without one", deliver("plain", "de"), map[string]any{"alt": main})

	// Alt text stored beside the image before files had their own still wins.
	expect("text beside the image", deliver("own", "da"), map[string]any{"alt": own})
	yes := true
	update(media.Patch{Decorative: &yes})
	expect("decorative", deliver("plain", "en"), map[string]any{"alt": "", "decorative": true})
	expect("decorative, with text beside the image", deliver("own", "da"), map[string]any{"alt": own, "decorative": false})

	if _, err := svc.Replace(ctx, tenant, file.ID, "stage-2.png", pngOf(t, 20, 10)); err != nil {
		t.Fatal(err)
	}
	after := deliver("plain", "da")
	expect("replaced", after, map[string]any{"width": 20.0, "height": 10.0, "copyright": credit})
	if after["url"] == got["url"] {
		t.Error("the replaced file is delivered at the old address")
	}
}

// An image whose versions could not be made is marked; a file replaced
// meanwhile is not, and that is no error (US-R277).
func TestFailedVersionsAreFlaggedOnTheFile(t *testing.T) {
	ctx := context.Background()
	store := media.NewMemoryStore()
	a, err := store.Create(ctx, uuid.New(), media.Asset{Kind: media.KindImage, StorageKey: "t/i.png"})
	if err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	flag := flagFailedVariants(store, slog.New(slog.NewTextHandler(&logs, nil)))
	flag(ctx, a)
	if got, _ := store.Get(ctx, a.TenantID, a.ID); !got.VariantsFailed {
		t.Error("the file is not flagged")
	}
	a.StorageKey = "t/old.png"
	flag(ctx, a)
	if logs.Len() != 0 {
		t.Errorf("logged %s", logs.String())
	}
}
