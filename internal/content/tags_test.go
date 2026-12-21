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
	got, err := NormalizeTags([]string{pressTag, "2027", pressTag, liveTag})
	if err != nil || !slices.Equal(got, []string{"2027", liveTag, pressTag}) {
		t.Fatalf("NormalizeTags = %v, %v", got, err)
	}
	if got, err := NormalizeTags(nil); err != nil || got == nil || len(got) != 0 {
		t.Fatalf("NormalizeTags(nil) = %#v, %v; want empty, not nil", got, err)
	}
	for _, bad := range []string{"", pressLabel, "-x", "a b", "æ"} {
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
			t.Fatal("a new document's tags are nil; they must serialize as []")
		}
		if _, err := s.Update(ctx, tenant, d.ID, UpdateInput{Tags: &tags}); err != nil {
			t.Fatal(err)
		}
		return d.ID
	}
	a := mk("a", pressTag, liveTag, pressTag)
	mk("b", pressTag)
	mk("c")
	if d, _ := s.Get(ctx, tenant, a); !slices.Equal(d.Tags, []string{liveTag, pressTag}) {
		t.Fatalf("stored tags = %v; want sorted and unique", d.Tags)
	}
	for _, tc := range []struct {
		tags []string
		want int
	}{{nil, 3}, {[]string{pressTag}, 2}, {[]string{pressTag, liveTag}, 1}, {[]string{"nope"}, 0}} {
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
	if c := s.TagCounts(tenant); c[pressTag] != 1 || c[liveTag] != 0 {
		t.Fatalf("counts = %v", c)
	}
	if n := s.RetagAll(tenant, pressTag, mediaTag); n != 2 {
		t.Fatalf("RetagAll renamed %d; want 2 (the bin too)", n)
	}
	if n := s.RetagAll(tenant, mediaTag, ""); n != 2 {
		t.Fatalf("RetagAll removed %d", n)
	}
	if c := s.TagCounts(tenant); len(c) != 0 {
		t.Fatalf("counts after removal = %v", c)
	}
	// The check, when wired, refuses a tag the project does not have.
	s.SetTagCheck(func(uuid.UUID, string) bool { return false })
	press := []string{pressTag}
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
