package tags

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/content"
)

// activityContract is what both stores write in Activity (US-R341): one entry
// for each change to a tag, and none for what changed nothing or was refused.
func activityContract(t *testing.T, s *Service, docs content.Store, rows func(project uuid.UUID) []activity.Row) {
	t.Helper()
	project, person := uuid.New(), uuid.New()
	ctx := auth.WithActor(context.Background(), auth.Actor{Sub: "s", UserID: person})
	seen := 0
	expect := func(what string, want ...activity.Row) {
		t.Helper()
		got := slices.DeleteFunc(rows(project), func(r activity.Row) bool { return r.TargetType != "tag" })
		if len(got) != seen+len(want) {
			t.Fatalf("%s: %d new entries, want %d (%+v)", what, len(got)-seen, len(want), got[seen:])
		}
		for i, w := range want {
			g := got[seen+i]
			if g.Action != w.Action || g.Title != w.Title || g.Target != w.Target || g.TargetType != "tag" || g.Kind != activity.Components ||
				g.Person != person || g.Actor != activity.ByPerson || g.Project != project {
				t.Errorf("%s: entry = %+v, want %+v by %s", what, g, w, person)
			}
		}
		seen = len(got)
	}

	press, err := s.Create(ctx, project, NewTag{Name: pressTag, Label: pressLabel})
	if err != nil {
		t.Fatal(err)
	}
	expect("create", activity.Row{Action: "tag.created", Title: pressLabel, Target: press.ID})
	if _, err := s.Create(ctx, project, NewTag{Name: pressTag}); !errors.Is(err, ErrConflict) {
		t.Fatalf("a taken name = %v", err)
	}
	expect("a taken name")

	label := newsTag
	if _, err := s.Update(ctx, project, pressTag, Patch{Label: &label}); err != nil {
		t.Fatal(err)
	}
	expect("a new label", activity.Row{Action: "tag.renamed", Title: newsTag, Target: press.ID})
	if _, err := s.Update(ctx, project, pressTag, Patch{Label: &label}); err != nil {
		t.Fatal(err)
	}
	expect("the same label again")

	carry := []string{pressTag}
	d, err := docs.Create(ctx, project, content.CreateInput{Type: "page", Slug: "a", Title: "a", Body: []byte(`{}`)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := docs.Update(ctx, project, d.ID, content.UpdateInput{Tags: &carry}); err != nil {
		t.Fatal(err)
	}
	name := liveTag
	if _, err := s.Update(ctx, project, pressTag, Patch{Name: &name}); err != nil {
		t.Fatal(err)
	}
	expect("a new name", activity.Row{Action: "tag.renamed", Title: newsTag, Target: press.ID})
	if _, err := s.Update(ctx, project, pressTag, Patch{Name: &name}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("an unknown tag = %v", err)
	}
	expect("an unknown tag")

	if n, err := s.Delete(ctx, project, liveTag); n != 1 || err != nil {
		t.Fatalf("delete = %d, %v", n, err)
	}
	expect("delete", activity.Row{Action: "tag.deleted", Title: newsTag, Target: press.ID})
	if _, err := s.Delete(ctx, project, liveTag); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete again = %v", err)
	}
	expect("delete again")
}

func TestMemoryTagsWriteActivity(t *testing.T) {
	s, docs, _, _ := setup(t)
	log := activity.NewMemoryStore()
	s.Store.(*MemoryStore).SetActivity(log)
	activityContract(t, s, docs, log.Rows)
}
