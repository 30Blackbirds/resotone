package content

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
)

// TestVisitBodies_SeesLiveBinAndHistory checks that a visitor sees every body
// of the tenant, with the right flags, and none of another tenant's.
func TestVisitBodies_SeesLiveBinAndHistory(t *testing.T) {
	ctx := context.Background()
	s := NewMemoryStore()
	live := newDraft(t, s, tenantA, "page", "live")
	if _, err := s.Publish(ctx, tenantA, live.ID); err != nil {
		t.Fatal(err)
	}
	binned := newDraft(t, s, tenantA, "post", "binned")
	if _, err := s.SoftDelete(ctx, tenantA, binned.ID); err != nil {
		t.Fatal(err)
	}
	other := newDraft(t, s, tenantB, "page", "other")
	if _, err := s.Publish(ctx, tenantB, other.ID); err != nil {
		t.Fatal(err)
	}
	// Unpublished changes of the live page are a body of their own.
	edited := json.RawMessage(`{"blocks":[{"_type":"hero"}]}`)
	if _, err := s.SaveDraft(ctx, tenantA, live.ID, DraftInput{Body: &edited}); err != nil {
		t.Fatal(err)
	}

	var seen []Body
	err := s.VisitBodies(context.Background(), tenantA, func(b Body) (json.RawMessage, bool, error) {
		seen = append(seen, b)
		return nil, false, nil
	})
	if err != nil {
		t.Fatalf("VisitBodies: %v", err)
	}
	// History: the live page's "created", "published" and the saved draft,
	// and the binned post's "created".
	if len(seen) != 7 {
		t.Fatalf("saw %d bodies, want 7 (live, bin, draft, four history): %+v", len(seen), seen)
	}
	var liveN, histN, binN, draftN int
	for _, b := range seen {
		switch {
		case b.DocumentID == other.ID:
			t.Fatalf("saw a body of another tenant")
		case b.History:
			histN++
			if (b.DocumentID != live.ID || b.Deleted) && (b.DocumentID != binned.ID || !b.Deleted) {
				t.Errorf("history body = %+v", b)
			}
		case b.Draft:
			draftN++
			if b.DocumentID != live.ID || string(b.Raw) != string(edited) {
				t.Errorf("draft body = %+v", b)
			}
		case b.Deleted:
			binN++
			if b.DocumentID != binned.ID || b.Type != "post" {
				t.Errorf("bin body = %+v", b)
			}
		default:
			liveN++
			if b.DocumentID != live.ID || string(b.Raw) != `{"blocks":[]}` {
				t.Errorf("live body = %+v", b)
			}
		}
	}
	if liveN != 1 || histN != 4 || binN != 1 || draftN != 1 {
		t.Errorf("live=%d history=%d bin=%d draft=%d, want 1, 4, 1, 1", liveN, histN, binN, draftN)
	}
}

// TestVisitBodies_StoresChangedBodies checks a rewrite is applied to the live
// body and the history, and that a body the visitor leaves alone is kept.
func TestVisitBodies_StoresChangedBodies(t *testing.T) {
	ctx := context.Background()
	s := NewMemoryStore()
	d := newDraft(t, s, tenantA, "page", "a")
	if _, err := s.Publish(ctx, tenantA, d.ID); err != nil {
		t.Fatal(err)
	}
	keep := newDraft(t, s, tenantA, "post", "b")

	err := s.VisitBodies(context.Background(), tenantA, func(b Body) (json.RawMessage, bool, error) {
		if b.DocumentID != d.ID {
			return nil, false, nil
		}
		return json.RawMessage(`{"x":1}`), true, nil
	})
	if err != nil {
		t.Fatalf("VisitBodies: %v", err)
	}
	got, err := s.Get(ctx, tenantA, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	if string(got.Body) != `{"x":1}` {
		t.Errorf("live body = %s, want rewritten", got.Body)
	}
	for _, v := range versionsOf(ctx, t, s, tenantA, d.ID) {
		if string(v.Body) != `{"x":1}` {
			t.Errorf("history body v%d = %s, want rewritten", v.Version, v.Body)
		}
	}
	k, err := s.Get(ctx, tenantA, keep.ID)
	if err != nil {
		t.Fatal(err)
	}
	if string(k.Body) != `{"blocks":[]}` {
		t.Errorf("untouched body = %s", k.Body)
	}
}

// TestVisitBodies_ErrorStoresNothing checks that a failing visitor leaves
// every body as it was, live and history alike.
func TestVisitBodies_ErrorStoresNothing(t *testing.T) {
	ctx := context.Background()
	boom := errors.New("boom")
	for _, failOn := range []string{"live", "history"} {
		t.Run(failOn, func(t *testing.T) {
			s := NewMemoryStore()
			d := newDraft(t, s, tenantA, "page", "a")
			if _, err := s.Publish(ctx, tenantA, d.ID); err != nil {
				t.Fatal(err)
			}
			err := s.VisitBodies(context.Background(), tenantA, func(b Body) (json.RawMessage, bool, error) {
				if (failOn == "history") == b.History {
					return nil, false, boom
				}
				return json.RawMessage(`{"x":1}`), true, nil
			})
			if !errors.Is(err, boom) {
				t.Fatalf("err = %v, want boom", err)
			}
			got, _ := s.Get(ctx, tenantA, d.ID)
			if string(got.Body) != `{"blocks":[]}` {
				t.Errorf("live body = %s, want unchanged", got.Body)
			}
			for _, v := range versionsOf(ctx, t, s, tenantA, d.ID) {
				if string(v.Body) != `{"blocks":[]}` {
					t.Errorf("history v%d = %s, want unchanged", v.Version, v.Body)
				}
			}
		})
	}
}

// TestRenameType moves only the tenant's documents of the old type.
func TestRenameType(t *testing.T) {
	ctx := context.Background()
	s := NewMemoryStore()
	a := newDraft(t, s, tenantA, "post", "a")
	b := newDraft(t, s, tenantA, "page", "b")
	c := newDraft(t, s, tenantB, "post", "c")

	s.RenameType(context.Background(), tenantA, "post", "article")

	check := func(d Document, want string) {
		t.Helper()
		got, err := s.Get(ctx, d.TenantID, d.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.Type != want {
			t.Errorf("%s type = %q, want %q", d.Slug, got.Type, want)
		}
	}
	check(a, "article")
	check(b, "page")
	check(c, "post")
	if _, err := s.GetBySlug(ctx, tenantA, "article", "a"); err != nil {
		t.Errorf("GetBySlug under the new type: %v", err)
	}
}

// US-R154: a published singleton that is renamed keeps the name it was
// published under until it is published again; a draft has no such name.
func TestARenamedSingletonKeepsItsLiveName(t *testing.T) {
	ctx := context.Background()
	s := NewMemoryStore()
	d := newDraft(t, s, tenantA, "Header", "header")
	rename := func(from, to, slug, live string) {
		t.Helper()
		s.RenameType(context.Background(), tenantA, from, to)
		s.MoveSingleton(context.Background(), tenantA, from, to, slug)
		if got := s.LiveName(tenantA, to); got != live {
			t.Errorf("%s renamed to %s is live as %q, want %q", from, to, got, live)
		}
	}
	publish := func() error {
		_, err := s.PublishDraft(ctx, tenantA, d.ID, nil, ActionPublished)
		return err
	}

	rename("Header", "Top", "top", "")
	if err := publish(); err != nil {
		t.Fatal(err)
	}
	title := "Edited"
	if _, err := s.SaveDraft(ctx, tenantA, d.ID, DraftInput{Title: &title}); err != nil {
		t.Fatal(err)
	}
	rename("Top", "Menu", "menu", "Top")
	rename("Menu", "Main", "main", "Top") // the first name, not the one in between
	if got := s.LiveName(tenantB, "Main"); got != "" {
		t.Errorf("another project sees the live name %q", got)
	}
	if err := publish(); err != nil {
		t.Fatal(err)
	}
	if got, err := s.GetPublished(ctx, tenantA, "Main", "main"); err != nil || got.Title != title {
		t.Errorf("published under the new name: %+v, %v", got, err)
	}
	if got := s.LiveName(tenantA, "Main"); got != "" {
		t.Errorf("still live as %q after the publish", got)
	}

	rename("Main", "Foot", "foot", "Main")
	rename("Foot", "Main", "main", "") // back again: nothing to publish
	if err := publish(); !errors.Is(err, ErrAlreadyPublished) {
		t.Errorf("publish of nothing = %v, want ErrAlreadyPublished", err)
	}
	rename("Main", "Foot", "foot", "Main")
	if err := publish(); err != nil {
		t.Errorf("a new name alone is not something to publish: %v", err)
	}
}
