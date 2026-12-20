package comments

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// runContract is what every Store must do; the memory and Postgres stores run it.
func runContract(t *testing.T, newStore func(t *testing.T) Store) {
	ctx := context.Background()
	tenant, other := uuid.New(), uuid.New()

	t.Run("add and list", func(t *testing.T) {
		s := newStore(t)
		doc := uuid.New() // the Postgres store is shared between cells
		maja := uuid.New()
		c, err := s.Add(ctx, tenant, New{DocumentID: doc, ComponentKey: "hero", Text: "  Is this the right photo? ", Author: "u1", Mentions: []uuid.UUID{maja, maja}})
		if err != nil {
			t.Fatal(err)
		}
		if c.Text != "Is this the right photo?" || c.ComponentKey != "hero" || len(c.Mentions) != 1 || c.CreatedAt.IsZero() {
			t.Fatalf("comment = %+v", c)
		}
		got, err := s.List(ctx, tenant, doc)
		if err != nil || len(got) != 1 || got[0].ID != c.ID {
			t.Fatalf("list = %+v, %v", got, err)
		}
		if got, _ := s.List(ctx, other, doc); len(got) != 0 {
			t.Fatalf("another tenant sees %d comments", len(got))
		}
		if _, err := s.Get(ctx, other, c.ID); !errors.Is(err, ErrNotFound) {
			t.Fatalf("Get from another tenant = %v", err)
		}
		if got, _ := s.Mentioning(ctx, tenant, maja, 0); len(got) != 1 {
			t.Fatalf("mentioning = %d", len(got))
		}
		if got, _ := s.Mentioning(ctx, tenant, uuid.New(), 0); len(got) != 0 {
			t.Fatalf("mentioning a stranger = %d", len(got))
		}
	})

	t.Run("refuses empty and long text", func(t *testing.T) {
		s := newStore(t)
		doc := uuid.New() // the Postgres store is shared between cells
		if _, err := s.Add(ctx, tenant, New{DocumentID: doc, Text: " \n ", Author: "u1"}); !errors.Is(err, ErrEmpty) {
			t.Fatalf("empty = %v", err)
		}
		if _, err := s.Add(ctx, tenant, New{DocumentID: doc, Text: strings.Repeat("ø", MaxLength+1), Author: "u1"}); !errors.Is(err, ErrTooLong) {
			t.Fatalf("long = %v", err)
		}
		if _, err := s.Add(ctx, tenant, New{DocumentID: doc, Text: strings.Repeat("ø", MaxLength), Author: "u1"}); err != nil {
			t.Fatalf("exactly MaxLength = %v", err)
		}
	})

	t.Run("replies attach to the top-level comment", func(t *testing.T) {
		s := newStore(t)
		doc := uuid.New() // the Postgres store is shared between cells
		root, _ := s.Add(ctx, tenant, New{DocumentID: doc, ComponentKey: "hero", Text: "a", Author: "u1"})
		r1, err := s.Add(ctx, tenant, New{DocumentID: doc, ParentID: &root.ID, ComponentKey: "other", Text: "b", Author: "u2"})
		if err != nil || r1.ParentID == nil || *r1.ParentID != root.ID || r1.ComponentKey != "hero" {
			t.Fatalf("reply = %+v, %v", r1, err)
		}
		r2, err := s.Add(ctx, tenant, New{DocumentID: doc, ParentID: &r1.ID, Text: "c", Author: "u1"})
		if err != nil || *r2.ParentID != root.ID || r2.ComponentKey != "hero" {
			t.Fatalf("reply to a reply = %+v, %v", r2, err)
		}
		if _, err := s.Add(ctx, tenant, New{DocumentID: uuid.New(), ParentID: &root.ID, Text: "x", Author: "u1"}); !errors.Is(err, ErrNotFound) {
			t.Fatalf("reply on another document = %v", err)
		}
		if _, err := s.Add(ctx, other, New{DocumentID: doc, ParentID: &root.ID, Text: "x", Author: "u1"}); !errors.Is(err, ErrNotFound) {
			t.Fatalf("reply from another tenant = %v", err)
		}
		got, _ := s.List(ctx, tenant, doc)
		if len(got) != 3 || got[0].ID != root.ID || got[2].ID != r2.ID {
			t.Fatalf("order = %+v", got)
		}
	})

	t.Run("resolve and reopen", func(t *testing.T) {
		s := newStore(t)
		doc := uuid.New() // the Postgres store is shared between cells
		c, _ := s.Add(ctx, tenant, New{DocumentID: doc, Text: "a", Author: "u1"})
		r, err := s.SetResolved(ctx, tenant, c.ID, true, "u2")
		if err != nil || r.ResolvedAt == nil || r.ResolvedBy != "u2" {
			t.Fatalf("resolved = %+v, %v", r, err)
		}
		r, err = s.SetResolved(ctx, tenant, c.ID, false, "u3")
		if err != nil || r.ResolvedAt != nil || r.ResolvedBy != "" {
			t.Fatalf("reopened = %+v, %v", r, err)
		}
		if _, err := s.SetResolved(ctx, other, c.ID, true, "u2"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("resolve from another tenant = %v", err)
		}
	})
}

func TestMemoryContract(t *testing.T) {
	runContract(t, func(*testing.T) Store { return NewMemoryStore() })
}

func TestClampLimit(t *testing.T) {
	for in, want := range map[int]int{-1: 30, 0: 30, 5: 5, 100: 100, 101: 100} {
		if got := clampLimit(in); got != want {
			t.Errorf("clampLimit(%d) = %d, want %d", in, got, want)
		}
	}
}
