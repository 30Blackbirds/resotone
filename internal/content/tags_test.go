package content

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"
)

func TestNormalizeTags(t *testing.T) {
	got, err := NormalizeTags([]string{"press", "2027", "press", "live"})
	if err != nil || !slices.Equal(got, []string{"2027", "live", "press"}) {
		t.Fatalf("NormalizeTags = %v, %v", got, err)
	}
	if got, err := NormalizeTags(nil); err != nil || got == nil || len(got) != 0 {
		t.Fatalf("NormalizeTags(nil) = %#v, %v; want empty, not nil", got, err)
	}
	for _, bad := range []string{"", "Press", "-x", "a b", "æ"} {
		if _, err := NormalizeTags([]string{bad}); !errors.Is(err, ErrInvalidTag) || !errors.Is(err, ErrInvalid) {
			t.Errorf("NormalizeTags(%q) = %v", bad, err)
		}
	}
}

func TestMemoryStoreTags(t *testing.T) {
	ctx := context.Background()
	s := NewMemoryStore()
	tenant := uuid.New()
	mk := func(slug string, tags ...string) uuid.UUID {
		d, err := s.Create(ctx, tenant, CreateInput{Type: "page", Slug: slug, Title: slug, Body: json.RawMessage(`{}`)})
		if err != nil {
			t.Fatal(err)
		}
		if d.Tags == nil {
			t.Fatal("a new document's tags are nil; they must serialise as []")
		}
		if _, err := s.Update(ctx, tenant, d.ID, UpdateInput{Tags: &tags}); err != nil {
			t.Fatal(err)
		}
		return d.ID
	}
	a := mk("a", "press", "live", "press")
	mk("b", "press")
	mk("c")
	if d, _ := s.Get(ctx, tenant, a); !slices.Equal(d.Tags, []string{"live", "press"}) {
		t.Fatalf("stored tags = %v; want sorted and unique", d.Tags)
	}
	for _, tc := range []struct {
		tags []string
		want int
	}{{nil, 3}, {[]string{"press"}, 2}, {[]string{"press", "live"}, 1}, {[]string{"nope"}, 0}} {
		if got, _ := s.List(ctx, tenant, ListFilter{Tags: tc.tags}); len(got) != tc.want {
			t.Errorf("filter %v = %d documents; want %d", tc.tags, len(got), tc.want)
		}
		if n, _ := s.Count(ctx, tenant, ListFilter{Tags: tc.tags}); n != tc.want {
			t.Errorf("count %v = %d; want %d", tc.tags, n, tc.want)
		}
	}
	bad := []string{"Bad"}
	if _, err := s.Update(ctx, tenant, a, UpdateInput{Tags: &bad}); !errors.Is(err, ErrInvalidTag) {
		t.Fatalf("bad tag = %v", err)
	}
	// Counts skip the bin; a rename and a removal reach every document.
	if _, err := s.SoftDelete(ctx, tenant, a); err != nil {
		t.Fatal(err)
	}
	if c := s.TagCounts(tenant); c["press"] != 1 || c["live"] != 0 {
		t.Fatalf("counts = %v", c)
	}
	if n := s.RetagAll(tenant, "press", "media"); n != 2 {
		t.Fatalf("RetagAll renamed %d; want 2 (the bin too)", n)
	}
	if n := s.RetagAll(tenant, "media", ""); n != 2 {
		t.Fatalf("RetagAll removed %d", n)
	}
	if c := s.TagCounts(tenant); len(c) != 0 {
		t.Fatalf("counts after removal = %v", c)
	}
	// The check, when wired, refuses a tag the project does not have.
	s.SetTagCheck(func(uuid.UUID, string) bool { return false })
	press := []string{"press"}
	if _, err := s.Update(ctx, tenant, mk2(t, s, tenant), UpdateInput{Tags: &press}); !errors.Is(err, ErrUnknownTag) {
		t.Fatalf("unknown tag = %v", err)
	}
}

func mk2(t *testing.T, s *MemoryStore, tenant uuid.UUID) uuid.UUID {
	t.Helper()
	d, err := s.Create(context.Background(), tenant, CreateInput{Type: "page", Slug: "d", Title: "d", Body: json.RawMessage(`{}`)})
	if err != nil {
		t.Fatal(err)
	}
	return d.ID
}
