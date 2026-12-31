//go:build integration

package media

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/activity/activitytest"
)

func TestPostgresActivity(t *testing.T) {
	ctx := context.Background()
	s, migrator := assetStores(t)
	w := &activitytest.Watch{Rows: func(place uuid.UUID) []activity.Row { return activitytest.Rows(t, migrator.pool, place) }}
	runActivityContract(t, s, w)

	project := uuid.New()
	file := func(binned bool) uuid.UUID {
		t.Helper()
		a, err := s.Create(ctx, project, Asset{Kind: KindImage, Mime: "image/png", StorageKey: uuid.NewString()})
		if err == nil && binned {
			_, err = s.SoftDelete(ctx, project, a.ID)
		}
		if err != nil {
			t.Fatal(err)
		}
		return a.ID
	}
	live, gone := file(false), file(true)
	file(true)
	f, err := s.CreateFolder(ctx, project, "Folder")
	if err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Hour)
	activitytest.OneTransaction(t, migrator.pool, []string{"assets", "asset_folders", "storage_deletions"}, map[string]func() error{
		"upload": func() error { _, err := s.Create(ctx, project, Asset{Kind: KindImage, StorageKey: "k"}); return err },
		"update": func() error { _, err := s.Update(ctx, project, live, Patch{Alt: ptr("a")}); return err },
		"replace": func() error {
			_, err := s.SetContent(ctx, project, live, Content{Kind: KindImage, StorageKey: "k"})
			return err
		},
		"delete":          func() error { _, err := s.SoftDelete(ctx, project, live); return err },
		"restore":         func() error { _, err := s.Restore(ctx, project, gone); return err },
		"purge":           func() error { _, err := s.Purge(ctx, project, gone); return err },
		"purge the bin":   func() error { _, err := s.PurgeBin(ctx, project, later); return err },
		"create a folder": func() error { _, err := s.CreateFolder(ctx, project, "New"); return err },
		"rename a folder": func() error { _, err := s.RenameFolder(ctx, project, f.ID, "New"); return err },
		"delete a folder": func() error { return s.DeleteFolder(ctx, project, f.ID) },
	})

	// Retention empties the bin as the server itself: one entry for each file.
	w.New(project)
	w.By = activity.Actor{Kind: activity.BySystem}
	if n, err := s.PurgeBin(ctx, project, later); err != nil || n != 2 {
		t.Fatalf("purge the bin = %d, %v", n, err)
	}
	w.Expect(t, "the bin", project, "media.purged", "media.purged")
}
