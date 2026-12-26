//go:build integration

package media

import (
	"context"
	"errors"
	"maps"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/testfake"
)

func TestPostgresAltTextsDecorativeAndFacts(t *testing.T) {
	ctx := context.Background()
	app, _ := assetStores(t)
	tenant, pages := uuid.New(), 3
	a := pgFile(t, app, tenant, Asset{Kind: KindImage, Filename: "stage.png", Mime: "image/png", ContentHash: "aa", Pages: &pages})
	if a.AltTexts == nil || a.Decorative || a.VariantsFailed || a.ContentHash != "aa" || a.Pages == nil || *a.Pages != 3 {
		t.Fatalf("created = %+v", a)
	}
	main, english, yes := testfake.Text(0), testfake.Text(1), true
	got, err := app.Update(ctx, tenant, a.ID, Patch{Alt: &main, AltTexts: map[string]string{"en": english, "de": main}, Decorative: &yes})
	if err != nil || got.Alt != main || got.AltTexts["en"] != english || !got.Decorative {
		t.Fatalf("Update = %+v, %v", got, err)
	}
	got, err = app.Update(ctx, tenant, a.ID, Patch{AltTexts: map[string]string{"de": ""}})
	if err != nil || !maps.Equal(got.AltTexts, map[string]string{"en": english}) || !got.Decorative {
		t.Errorf("one language taken away = %+v, %v", got, err)
	}
	if page, err := app.List(ctx, tenant, ListFilter{Query: NormalizeSearch(english)}); err != nil || page.Total != 1 {
		t.Errorf("search by the English text = %d, %v", page.Total, err)
	}

	hash := "bb"
	if err := app.SetFacts(ctx, got, Facts{Hash: &hash, VariantsFailed: &yes}); err != nil {
		t.Fatal(err)
	}
	flagged, _ := app.Get(ctx, tenant, a.ID)
	if !flagged.VariantsFailed || flagged.ContentHash != "bb" || !flagged.UpdatedAt.Equal(got.UpdatedAt) {
		t.Errorf("flagged = %+v", flagged)
	}
	stranger := flagged
	stranger.TenantID = uuid.New()
	if err := app.SetFacts(ctx, stranger, Facts{Hash: &hash}); !errors.Is(err, ErrNotFound) {
		t.Errorf("facts from another project: %v", err)
	}
	c, err := app.SetContent(ctx, tenant, a.ID, Content{Kind: KindImage, StorageKey: "k2", Mime: "image/png", Hash: "cc"})
	if err != nil || c.VariantsFailed || c.ContentHash != "cc" || c.Pages != nil || c.Alt != main {
		t.Errorf("SetContent = %+v, %v", c, err)
	}
	if err := app.SetFacts(ctx, flagged, Facts{VariantsFailed: &yes}); !errors.Is(err, ErrNotFound) {
		t.Errorf("facts about the old bytes: %v", err)
	}
}

func TestPostgresSameContentIsTheProjectsOwn(t *testing.T) {
	ctx := context.Background()
	app, _ := assetStores(t)
	tenant, other := uuid.New(), uuid.New()
	file := func(owner uuid.UUID, name, hash string, size int64) Asset {
		return pgFile(t, app, owner, Asset{Kind: KindFile, Filename: name, Mime: "application/pdf", ContentHash: hash, SizeBytes: size})
	}
	same := file(tenant, "same.pdf", "aa", 10)
	unknown := file(tenant, "unknown.pdf", "", 10)
	file(tenant, "other-hash.pdf", "bb", 10)
	file(tenant, "other-size.pdf", "", 11)
	file(other, "foreign.pdf", "aa", 10)
	binned := file(tenant, "binned.pdf", "aa", 10)
	if _, err := app.SoftDelete(ctx, tenant, binned.ID); err != nil {
		t.Fatal(err)
	}
	got, err := app.SameContent(ctx, tenant, "aa", 10, 10)
	if err != nil || len(got) != 2 || got[0].ID != same.ID || got[1].ID != unknown.ID {
		t.Errorf("same content = %+v, %v; want same.pdf, then unknown.pdf", got, err)
	}
	if got, _ := app.SameContent(ctx, tenant, "aa", 10, 1); len(got) != 1 || got[0].ID != same.ID {
		t.Errorf("limited = %+v", got)
	}
}

// The retention sweep removes what has been in the bin too long, and queues
// its bytes (US-R289).
func TestPostgresPurgeBinRemovesWhatExpired(t *testing.T) {
	ctx := context.Background()
	app, migrator := assetStores(t)
	tenant, other := uuid.New(), uuid.New()
	expired, recent, live := pgAsset(t, app, tenant, "expired.png"), pgAsset(t, app, tenant, "recent.png"), pgAsset(t, app, tenant, "live.png")
	foreign := pgAsset(t, app, other, "foreign.png")
	bin := func(owner uuid.UUID, a Asset, days int) {
		t.Helper()
		if _, err := app.SoftDelete(ctx, owner, a.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := migrator.pool.Exec(ctx, `update resonans_app.assets set deleted_at = now() - make_interval(days => $2) where id = $1`, a.ID, days); err != nil {
			t.Fatal(err)
		}
	}
	bin(tenant, expired, 31)
	bin(tenant, recent, 29)
	bin(other, foreign, 31)
	if n, err := app.PurgeBin(ctx, tenant, time.Now().AddDate(0, 0, -30)); err != nil || n != 1 {
		t.Fatalf("PurgeBin = %d, %v; want 1", n, err)
	}
	if _, err := app.GetAny(ctx, tenant, expired.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("the expired file: %v", err)
	}
	if _, ok := queued(t, migrator)[expired.StorageKey]; !ok {
		t.Error("the bytes of the expired file are not queued for deletion")
	}
	for owner, a := range map[uuid.UUID]Asset{tenant: recent, other: foreign} {
		if _, err := app.GetAny(ctx, owner, a.ID); err != nil {
			t.Errorf("%s: %v", a.Filename, err)
		}
	}
	if _, err := app.Get(ctx, tenant, live.ID); err != nil {
		t.Errorf("live: %v", err)
	}
}
