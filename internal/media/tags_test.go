package media

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// The memory form of assets_tags_known: an added unknown tag is refused, a tag
// the file already has is not checked again, and RetagAll and TagCounts keep
// to the tenant and to live files.
func TestMemoryFileTags(t *testing.T) {
	ctx := context.Background()
	s := NewMemoryStore()
	tenant := uuid.New()
	a, _ := s.Create(ctx, tenant, Asset{Kind: KindFile, StorageKey: "a"})
	b, _ := s.Create(ctx, tenant, Asset{Kind: KindFile, StorageKey: "b"})
	set := func(id uuid.UUID, tags ...string) error {
		_, err := s.Update(ctx, tenant, id, Patch{Tags: &tags})
		return err
	}
	// Without a check every tag is taken.
	if err := set(a.ID, "old", "press"); err != nil {
		t.Fatal(err)
	}
	s.SetTagCheck(func(_ uuid.UUID, n string) bool { return n == "press" || n == "live" })
	err := set(b.ID, "press", "nope")
	var ute *UnknownTagError
	if !errors.As(err, &ute) || ute.Tag != "nope" || !errors.Is(err, ErrUnknownTag) || !errors.Is(err, ErrInvalid) {
		t.Fatalf("unknown tag = %v", err)
	}
	if ute.Error() != "media: invalid: unknown tag: nope" {
		t.Errorf("message = %q", ute.Error())
	}
	if err := set(a.ID, "old", "press", "live"); err != nil {
		t.Fatalf("a tag the file has is not checked again: %v", err)
	}
	if err := set(b.ID, "live"); err != nil {
		t.Fatal(err)
	}
	if got := s.TagCounts(tenant); got["live"] != 2 || got["press"] != 1 {
		t.Fatalf("counts = %v", got)
	}
	// A file in the bin is not counted.
	if _, err := s.SoftDelete(ctx, tenant, b.ID); err != nil {
		t.Fatal(err)
	}
	if got := s.TagCounts(tenant); got["live"] != 1 {
		t.Fatalf("counts with one in the bin = %v", got)
	}
	if n := s.RetagAll(tenant, "press", "live"); n != 1 {
		t.Fatalf("retag = %d", n)
	}
	got, _ := s.Get(ctx, tenant, a.ID)
	if strings.Join(got.Tags, ",") != "old,live" {
		t.Fatalf("tags = %v", got.Tags)
	}
	if n := s.RetagAll(tenant, "old", ""); n != 1 {
		t.Fatalf("remove = %d", n)
	}
	if got := s.TagCounts(uuid.New()); len(got) != 0 {
		t.Fatalf("another tenant's counts = %v", got)
	}
}
