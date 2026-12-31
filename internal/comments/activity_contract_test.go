package comments

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/activity/activitytest"
	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/testfake"
)

// runActivityContract is what both stores write in Activity (US-R341): which
// comment on which page, and never what it says.
func runActivityContract(t *testing.T, s Store, docs content.Store, w *activitytest.Watch) {
	tenant, person := uuid.New(), uuid.New()
	ctx := auth.WithActor(context.Background(), auth.Actor{Sub: "s", UserID: person})
	w.By = activity.Actor{Kind: activity.ByPerson, Person: person}
	title, words := testfake.Album(0).Title, testfake.Text(0)
	d, err := docs.Create(ctx, tenant, content.CreateInput{Type: "page", Slug: "a", Title: title, Body: json.RawMessage(`{}`)})
	if err != nil {
		t.Fatal(err)
	}
	w.New(tenant)
	must := func(c Comment, err error) Comment {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	want := func(what string, about uuid.UUID, actions ...string) {
		t.Helper()
		lines := make([]string, len(actions))
		for i, a := range actions {
			lines[i] = a + " " + title + ` {"comment":"` + about.String() + `"}`
		}
		w.Expect(t, what, tenant, lines...)
	}

	c := must(s.Add(ctx, tenant, New{DocumentID: d.ID, Text: words, Author: person.String()}))
	want("comment", c.ID, "comment.created")
	if rows := w.Rows(tenant); rows[len(rows)-1].Target != d.ID {
		t.Errorf("the entry is about %s, want the page %s", rows[len(rows)-1].Target, d.ID)
	}
	if _, err := s.Add(ctx, tenant, New{DocumentID: d.ID, Text: " "}); !errors.Is(err, ErrEmpty) {
		t.Fatalf("empty = %v", err)
	}
	want("an empty comment", c.ID)
	r := must(s.Add(ctx, tenant, New{DocumentID: d.ID, ParentID: &c.ID, Text: words, Author: person.String()}))
	want("reply", r.ID, "comment.replied")

	must(s.Edit(ctx, tenant, c.ID, Edit{Text: testfake.Text(1)}))
	want("edit", c.ID, "comment.edited")
	must(s.Edit(ctx, tenant, c.ID, Edit{Text: testfake.Text(1)}))
	want("the same words", c.ID)

	must(s.SetResolved(ctx, tenant, c.ID, true, person.String()))
	must(s.SetResolved(ctx, tenant, c.ID, true, person.String()))
	want("resolve twice", c.ID, "comment.resolved")
	must(s.SetResolved(ctx, tenant, c.ID, false, ""))
	must(s.SetResolved(ctx, tenant, c.ID, false, ""))
	want("reopen twice", c.ID, "comment.reopened")

	for _, id := range []uuid.UUID{c.ID, r.ID} {
		if err := s.Delete(ctx, tenant, id); err != nil {
			t.Fatal(err)
		}
		want("delete", id, "comment.deleted")
	}
	if err := s.Delete(ctx, tenant, c.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete again = %v", err)
	}
	want("delete again", c.ID)
}

func TestMemoryActivity(t *testing.T) {
	docs, log := content.NewMemoryStore(), activity.NewMemoryStore()
	docs.SetActivity(log)
	s := NewMemoryStore(docs.Binned)
	s.SetActivity(log, docs.Title)
	runActivityContract(t, s, docs, &activitytest.Watch{Rows: log.Rows})
}
