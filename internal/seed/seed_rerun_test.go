package seed

import (
	"bytes"
	"context"
	"testing"

	"github.com/30blackbirds/resotone/internal/schema/fixture"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/media"
	"github.com/30blackbirds/resotone/internal/schema"
)

type seeded struct {
	ctx    context.Context
	cs     *content.MemoryStore
	ms     *media.MemoryStore
	reg    *schema.Registry
	tenant uuid.UUID
}

func newSeeded(t *testing.T, runs int) seeded {
	t.Helper()
	reg, err := fixture.Registry()
	if err != nil {
		t.Fatalf("registry: %v", err)
	}
	s := seeded{ctx: context.Background(), cs: content.NewMemoryStore(), ms: media.NewMemoryStore(), reg: reg, tenant: uuid.New()}
	for i := range runs {
		if err := Run(s.ctx, s.cs, s.ms, s.reg, s.tenant); err != nil {
			t.Fatalf("seed run %d: %v", i+1, err)
		}
	}
	return s
}

func (s seeded) docs(t *testing.T) []content.Document {
	t.Helper()
	docs, err := s.cs.List(s.ctx, s.tenant, content.ListFilter{})
	if err != nil {
		t.Fatalf("list documents: %v", err)
	}
	return docs
}

// A re-run reuses the documents of the first run, so it must reuse their
// assets too; a new asset per run is a row no document points at.
func TestSeedRerunCreatesNoOrphanAssets(t *testing.T) {
	once := newSeeded(t, 1)
	firstPage, err := once.ms.List(once.ctx, once.tenant, media.ListFilter{})
	first := firstPage.Assets
	if err != nil {
		t.Fatalf("list assets: %v", err)
	}
	if len(first) != 2 {
		t.Fatalf("fixture: one run made %d assets, want 2", len(first))
	}

	twice := newSeeded(t, 2)
	page, err := twice.ms.List(twice.ctx, twice.tenant, media.ListFilter{Deleted: media.DeletedInclude})
	assets := page.Assets
	if err != nil {
		t.Fatalf("list assets: %v", err)
	}
	var bodies []byte
	for _, d := range twice.docs(t) {
		bodies = append(bodies, d.Body...)
	}
	orphans := 0
	for _, a := range assets {
		if !bytes.Contains(bodies, []byte(a.ID.String())) {
			orphans++
		}
	}
	if len(assets) != 2 || orphans != 0 {
		t.Errorf("after two runs: %d assets, %d referenced by no document; want 2 and 0", len(assets), orphans)
	}
}

// The seed must store what a save through the editor API would store: nothing
// is left to convert, and a save of the same body changes nothing.
func TestSeedStoresBodiesAsASaveWould(t *testing.T) {
	s := newSeeded(t, 1)
	docs, texts := s.docs(t), 0
	for _, d := range docs {
		read, err := s.reg.ReadRichText(d.Type, d.Body)
		if err != nil || read.Changed || len(read.Unreadable) > 0 {
			t.Errorf("%s/%s is left to convert: %v %v (%v)", d.Type, d.Slug, read.Converted, read.Unreadable, err)
		}
		saved, err := schema.NormalizeDocument(s.reg, d.Type, d.Body)
		if err != nil || !bytes.Equal(saved, d.Body) {
			t.Errorf("a save changes %s/%s (%v)", d.Type, d.Slug, err)
		}
		texts += bytes.Count(d.Body, []byte(`"_type":"span"`))
	}
	if texts == 0 {
		t.Fatal("fixture: the seed holds no rich text")
	}
}
