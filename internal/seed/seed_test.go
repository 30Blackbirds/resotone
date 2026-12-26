package seed

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	"github.com/30blackbirds/resotone/internal/schema/fixture"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/media"
	"github.com/30blackbirds/resotone/internal/testfake"
)

func TestSeedRun(t *testing.T) {
	ctx := context.Background()
	cs := content.NewMemoryStore()
	ms := media.NewMemoryStore()
	reg, err := fixture.Registry()
	if err != nil {
		t.Fatalf("registry: %v", err)
	}
	tenant := uuid.New()

	// Run validates every document against the schema before insert; a schema
	// mismatch in the demo content fails here.
	if err := Run(ctx, cs, ms, reg, tenant); err != nil {
		t.Fatalf("seed run: %v", err)
	}

	// Each type is present + published.
	published := map[string]string{
		"course": "introduktion-til-organisk-kemi",
		"module": "kulstofforbindelser",
		"lesson": "alkaner-og-alkener",
		"quiz":   "kulstof-bindinger",
		"page":   "velkommen",
	}
	for typ, slug := range published {
		if _, err := cs.GetPublished(ctx, tenant, typ, slug); err != nil {
			t.Errorf("expected published %s/%s: %v", typ, slug, err)
		}
	}

	// Content is tenant-scoped: another tenant sees nothing.
	if _, err := cs.GetPublished(ctx, uuid.New(), "course", "introduktion-til-organisk-kemi"); err == nil {
		t.Error("seed leaked across tenants")
	}
}

// The demo content shows nothing about who made Resotone, and its authors are invented
// (US-R384 AC-8, US-R385 AC-5).
func TestSeedIsNeutral(t *testing.T) {
	s := newSeeded(t, 1)
	page, err := s.ms.List(s.ctx, s.tenant, media.ListFilter{})
	if err != nil {
		t.Fatalf("list assets: %v", err)
	}
	for _, a := range page.Assets {
		if found := testfake.NotNeutral(a.StorageKey + " " + a.Filename + " " + a.Alt); found != nil {
			t.Errorf("asset %s names %q", a.Filename, found)
		}
	}

	posts := 0
	for _, d := range s.docs(t) {
		if found := testfake.NotNeutral(d.Slug + " " + d.Title + " " + string(d.Body)); found != nil {
			t.Errorf("%s/%s names %q", d.Type, d.Slug, found)
		}
		if d.Type != "post" {
			continue
		}
		posts++
		var body struct{ Author string }
		if err := json.Unmarshal(d.Body, &body); err != nil {
			t.Fatalf("post/%s: %v", d.Slug, err)
		}
		if !slices.ContainsFunc(testfake.People(), func(p testfake.PersonData) bool { return p.Name == body.Author }) {
			t.Errorf("post/%s: author %q is not a rockfaker person", d.Slug, body.Author)
		}
	}
	if posts == 0 || len(page.Assets) == 0 {
		t.Fatalf("the seed made %d posts and %d assets, so this test checked nothing", posts, len(page.Assets))
	}
}
