//go:build integration

package components_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/activity/activitytest"
	"github.com/30blackbirds/resotone/internal/components"
	"github.com/30blackbirds/resotone/internal/lists"
	"github.com/30blackbirds/resotone/internal/schema"
)

func TestPostgresActivity(t *testing.T) {
	p := pgStores(t)
	components.RunActivityContract(t, p.svc,
		&lists.Service{Store: lists.NewPostgresStore(p.app), Usage: components.ListUsage{Service: p.svc}},
		func(place uuid.UUID) []activity.Row { return activitytest.Rows(t, p.pool, place) })
}

// A change of the content model or a list, and its entry, are one transaction.
func TestPostgresAChangeAndItsEntryAreOne(t *testing.T) {
	ctx := context.Background()
	p := newListsPG(t, "lp", "tape")
	album := mustCreate(t, p.svc, p.project, "album", schema.KindContentType)
	album = mustAdd(t, p.svc, p.project, album.ID, field("title", schema.TypeString))
	album = mustAdd(t, p.svc, p.project, album.ID, field("old", schema.TypeString))
	album, _, err := p.svc.RemoveField(ctx, p.project, album.ID, "old", album.Version)
	if err != nil {
		t.Fatal(err)
	}
	menu, err := p.svc.Create(ctx, p.project, "menu", schema.KindGlobal, field("items", schema.TypeNavigation))
	if err != nil {
		t.Fatal(err)
	}
	name, label := "media", "Media"
	names := map[string]string{"en": "Tape"}
	activitytest.OneTransaction(t, p.pool, []string{"components", "lists", "list_entries"}, map[string]func() error{
		"create": func() error { _, err := p.svc.Create(ctx, p.project, "song", schema.KindContentType); return err },
		"rename": func() error { _, err := p.svc.Rename(ctx, p.project, album.ID, "lp", album.Version); return err },
		"delete": func() error { return p.svc.Delete(ctx, p.project, album.ID) },
		"save":   func() error { return p.save(album, field("title", schema.TypeText)) },
		"remove a field": func() error {
			_, _, err := p.svc.RemoveField(ctx, p.project, album.ID, "title", album.Version)
			return err
		},
		"restore a field": func() error {
			_, err := p.svc.RestoreField(ctx, p.project, album.ID, "old", album.Version)
			return err
		},
		"remove a navigation": func() error { return p.svc.RemoveNavigation(ctx, p.project, menu.ID) },
		"create a list":       func() error { _, err := p.lists.Create(ctx, p.project, lists.NewList{Name: "new"}); return err },
		"label a list": func() error {
			_, err := p.lists.Update(ctx, p.project, "formats", lists.Patch{Label: &label})
			return err
		},
		"rename a list": func() error {
			_, err := p.lists.Update(ctx, p.project, "formats", lists.Patch{Name: &name})
			return err
		},
		"delete a list": func() error { return p.lists.Delete(ctx, p.project, "formats") },
		"add entries": func() error {
			_, err := p.lists.AddEntries(ctx, p.project, "formats", []lists.Entry{{Value: "cd"}})
			return err
		},
		"name an entry": func() error {
			_, err := p.lists.UpdateEntry(ctx, p.project, "formats", "tape", lists.EntryPatch{Names: &names})
			return err
		},
		"move an entry":   func() error { return p.lists.MoveEntry(ctx, p.project, "formats", "tape", 0) },
		"delete an entry": func() error { return p.lists.DeleteEntry(ctx, p.project, "formats", "tape", "") },
		"import": func() error {
			_, err := p.lists.Import(ctx, p.project, "formats", lists.File{Rows: []lists.Row{{Line: 2, Value: "cd"}}}, "")
			return err
		},
	})
}
