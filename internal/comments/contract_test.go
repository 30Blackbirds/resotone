package comments

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// runContract is what every Store must do; the memory and Postgres stores run it.
// setBin puts a document in the bin, or takes it out.
func runContract(t *testing.T, newStore func(t *testing.T) Store, setBin func(t *testing.T, tenant, doc uuid.UUID, in bool)) {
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

	add := func(t *testing.T, s Store, doc uuid.UUID, parent *Comment, author, text string, mentions ...uuid.UUID) Comment {
		t.Helper()
		in := New{DocumentID: doc, Text: text, Author: author, Mentions: mentions}
		if parent != nil {
			in.ParentID = &parent.ID
		}
		c, err := s.Add(ctx, tenant, in)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}

	t.Run("the text mentions by id", func(t *testing.T) {
		s := newStore(t)
		who, also := uuid.New(), uuid.New()
		c := add(t, s, uuid.New(), nil, "u1", "@["+who.String()+"] look", also, who)
		if !slices.Equal(c.Mentions, []uuid.UUID{also, who}) {
			t.Fatalf("mentions = %v", c.Mentions)
		}
	})

	t.Run("edit", func(t *testing.T) {
		s := newStore(t)
		doc, before, now := uuid.New(), uuid.New(), uuid.New()
		c := add(t, s, doc, nil, "u1", "a", before)
		same, err := s.Edit(ctx, tenant, c.ID, Edit{Text: " a ", Mentions: []uuid.UUID{before}})
		if err != nil || same.EditedAt != nil {
			t.Fatalf("the same text = %+v, %v", same, err)
		}
		got, err := s.Edit(ctx, tenant, c.ID, Edit{Text: "b @[" + now.String() + "]"})
		if err != nil || got.EditedAt == nil || !strings.HasPrefix(got.Text, "b ") || !slices.Equal(got.Mentions, []uuid.UUID{now}) || got.Author != "u1" {
			t.Fatalf("edited = %+v, %v", got, err)
		}
		if ms, _ := s.Mentioning(ctx, tenant, before, 0); len(ms) != 0 {
			t.Fatalf("no longer mentioned = %d", len(ms))
		}
		if _, err := s.Edit(ctx, tenant, c.ID, Edit{Text: " "}); !errors.Is(err, ErrEmpty) {
			t.Fatalf("empty = %v", err)
		}
		if _, err := s.Edit(ctx, other, c.ID, Edit{Text: "x"}); !errors.Is(err, ErrNotFound) {
			t.Fatalf("edit from another tenant = %v", err)
		}
	})

	t.Run("delete", func(t *testing.T) {
		s := newStore(t)
		doc, who := uuid.New(), uuid.New()
		alone := add(t, s, doc, nil, "u1", "alone")
		root := add(t, s, doc, nil, "u1", "root", who)
		r1, r2 := add(t, s, doc, &root, "u2", "one"), add(t, s, doc, &root, "u1", "two")
		if err := s.Delete(ctx, other, alone.ID); !errors.Is(err, ErrNotFound) {
			t.Fatalf("delete from another tenant = %v", err)
		}
		for _, id := range []uuid.UUID{alone.ID, r1.ID, root.ID} {
			if err := s.Delete(ctx, tenant, id); err != nil {
				t.Fatal(err)
			}
			if err := s.Delete(ctx, tenant, id); !errors.Is(err, ErrNotFound) {
				t.Fatalf("deleting it again = %v", err)
			}
		}
		got, _ := s.List(ctx, tenant, doc)
		if len(got) != 2 || got[0].ID != root.ID || got[1].ID != r2.ID {
			t.Fatalf("left = %+v", got)
		}
		if g := got[0]; g.DeletedAt == nil || g.Text != "" || g.Author != "" || len(g.Mentions) != 0 {
			t.Fatalf("a deleted comment with a reply = %+v", g)
		}
		if ms, _ := s.Mentioning(ctx, tenant, who, 0); len(ms) != 0 {
			t.Fatalf("a deleted comment still mentions = %d", len(ms))
		}
		if _, err := s.Edit(ctx, tenant, root.ID, Edit{Text: "back"}); !errors.Is(err, ErrNotFound) {
			t.Fatalf("editing a deleted comment = %v", err)
		}
		if r3 := add(t, s, doc, &root, "u2", "three"); *r3.ParentID != root.ID {
			t.Fatalf("reply under a deleted comment = %+v", r3)
		} else if err := s.Delete(ctx, tenant, r3.ID); err != nil {
			t.Fatal(err)
		}
		if err := s.Delete(ctx, tenant, r2.ID); err != nil {
			t.Fatal(err)
		}
		if got, _ := s.List(ctx, tenant, doc); len(got) != 0 {
			t.Fatalf("after the last reply = %+v", got)
		}
	})

	t.Run("waiting", func(t *testing.T) {
		s := newStore(t)
		doc, me := uuid.New(), uuid.New()
		waits := func(want int, first *Comment) {
			t.Helper()
			w, err := s.Waiting(ctx, tenant, me)
			if err != nil || w.Count != want || (first == nil) != (w.First == nil) || (first != nil && w.First.ID != first.ID) {
				t.Fatalf("waiting = %d %+v, %v; want %d %+v", w.Count, w.First, err, want, first)
			}
		}
		waits(0, nil)
		add(t, s, doc, nil, me.String(), "to myself", me)
		add(t, s, doc, nil, "u1", "to nobody")
		waits(0, nil)
		one := add(t, s, doc, nil, "u1", "one", me)
		two := add(t, s, doc, nil, "u1", "two")
		reply := add(t, s, doc, &two, "u2", "in a reply", me)
		waits(2, &one)
		if w, _ := s.Waiting(ctx, other, me); w.Count != 0 {
			t.Fatalf("waiting in another tenant = %d", w.Count)
		}
		mine := add(t, s, doc, &one, me.String(), "answered")
		waits(1, &reply)
		again := add(t, s, doc, &one, "u1", "and now?", me)
		waits(2, &reply)
		if err := s.Delete(ctx, tenant, mine.ID); err != nil {
			t.Fatal(err)
		}
		waits(3, &one)
		if _, err := s.SetResolved(ctx, tenant, one.ID, true, "u1"); err != nil {
			t.Fatal(err)
		}
		waits(1, &reply)
		if _, err := s.SetResolved(ctx, tenant, one.ID, false, "u1"); err != nil {
			t.Fatal(err)
		}
		if err := s.Delete(ctx, tenant, again.ID); err != nil {
			t.Fatal(err)
		}
		waits(2, &one)
	})

	t.Run("a document in the bin", func(t *testing.T) {
		s := newStore(t)
		doc, me := uuid.New(), uuid.New()
		add(t, s, doc, nil, "u1", "look", me)
		for _, in := range []bool{true, false} {
			setBin(t, tenant, doc, in)
			want := 1
			if in {
				want = 0
			}
			ms, _ := s.Mentioning(ctx, tenant, me, 0)
			w, _ := s.Waiting(ctx, tenant, me)
			if len(ms) != want || w.Count != want {
				t.Fatalf("in the bin %v: mentions %d, waiting %d", in, len(ms), w.Count)
			}
			if got, _ := s.List(ctx, tenant, doc); len(got) != 1 {
				t.Fatalf("in the bin %v: list = %d", in, len(got))
			}
		}
	})
}

func TestMemoryContract(t *testing.T) {
	bin := map[[2]uuid.UUID]bool{}
	runContract(t,
		func(*testing.T) Store {
			return NewMemoryStore(func(_ context.Context, tenant, doc uuid.UUID) bool { return bin[[2]uuid.UUID{tenant, doc}] })
		},
		func(_ *testing.T, tenant, doc uuid.UUID, in bool) { bin[[2]uuid.UUID{tenant, doc}] = in })
}

func TestMentionedIn(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	text := "@[" + a.String() + "], @[" + strings.ToUpper(b.String()) + "] @[nobody] @" + a.String() + " [" + a.String() + "]"
	if got := MentionedIn(text); !slices.Equal(got, []uuid.UUID{a, b}) {
		t.Errorf("mentioned = %v", got)
	}
	if got := MentionedIn("mail@example.test"); got != nil {
		t.Errorf("no mention = %v", got)
	}
}

func TestClampLimit(t *testing.T) {
	for in, want := range map[int]int{-1: 30, 0: 30, 5: 5, 100: 100, 101: 100} {
		if got := clampLimit(in); got != want {
			t.Errorf("clampLimit(%d) = %d, want %d", in, got, want)
		}
	}
}
