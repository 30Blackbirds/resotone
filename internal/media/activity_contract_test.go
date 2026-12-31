package media

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/activity/activitytest"
	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/testfake"
)

// activityStore is what an editor changes files and folders with.
type activityStore interface {
	Store
	FolderStore
}

// runActivityContract is what both stores write in Activity (US-R341). The name
// of a file is in none of it.
func runActivityContract(t *testing.T, s activityStore, w *activitytest.Watch) {
	project, person := uuid.New(), uuid.New()
	ctx := auth.WithActor(context.Background(), auth.Actor{Sub: "s", UserID: person})
	w.By = activity.Actor{Kind: activity.ByPerson, Person: person}
	must := func(_ any, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	want := func(what string, lines ...string) {
		t.Helper()
		w.Expect(t, what, project, lines...)
	}

	name, other := testfake.Band(0).Name, testfake.Band(1).Name
	f, err := s.CreateFolder(ctx, project, name)
	must(f, err)
	want("a folder", "media.folder_created "+name)
	_, err = s.CreateFolder(ctx, project, name)
	if !errors.Is(err, ErrFolderNameTaken) {
		t.Fatalf("the same folder = %v", err)
	}
	must(s.RenameFolder(ctx, project, f.ID, other))
	must(s.RenameFolder(ctx, project, f.ID, other))
	want("rename twice", "media.folder_renamed "+other)

	a, err := s.Create(ctx, project, Asset{Kind: KindImage, Mime: "image/png", StorageKey: uuid.NewString(), Filename: testfake.Album(0).Title + ".png"})
	must(a, err)
	want("upload", `media.uploaded {"type":"image"}`)
	patch := Patch{
		Filename: ptr("b.png"), Alt: ptr(testfake.Text(0)), AltTexts: map[string]string{"en": testfake.Text(1)}, Decorative: ptr(true),
		Copyright: ptr(testfake.Person(0).Name), FocusSet: true, Focus: &Focus{X: 0.5, Y: 0.5}, FolderSet: true, Folder: &f.ID,
	}
	must(s.Update(ctx, project, a.ID, patch))
	want("all details", `media.updated {"fields":["filename","alt","altTexts","decorative","copyright","focus"]}`, "media.moved")
	must(s.Update(ctx, project, a.ID, patch))
	want("the same details")
	must(s.Update(ctx, project, a.ID, Patch{FolderSet: true}))
	want("to the top", "media.moved")
	if _, err := s.Update(ctx, project, a.ID, Patch{FolderSet: true, Folder: ptr(uuid.New())}); !errors.Is(err, ErrFolderNotFound) {
		t.Fatalf("an unknown folder = %v", err)
	}
	want("an unknown folder")

	c := Content{Kind: KindFile, Mime: "application/pdf", StorageKey: uuid.NewString(), Hash: "h"}
	must(s.SetContent(ctx, project, a.ID, c))
	must(s.SetContent(ctx, project, a.ID, c))
	want("new bytes, twice the same", `media.replaced {"type":"document"}`)
	must(nil, s.SetFacts(ctx, Asset{ID: a.ID, TenantID: project, StorageKey: c.StorageKey}, Facts{VariantsFailed: ptr(true)}))
	want("what the server learns")

	must(s.SoftDelete(ctx, project, a.ID))
	if _, err := s.SoftDelete(ctx, project, a.ID); !errors.Is(err, ErrDeleted) {
		t.Fatalf("delete twice = %v", err)
	}
	want("delete twice", "media.deleted")
	must(s.Restore(ctx, project, a.ID))
	if _, err := s.Restore(ctx, project, a.ID); !errors.Is(err, ErrNotDeleted) {
		t.Fatalf("restore twice = %v", err)
	}
	want("restore twice", "media.restored")
	if _, err := s.Purge(ctx, project, a.ID); !errors.Is(err, ErrNotDeleted) {
		t.Fatalf("purge outside the bin = %v", err)
	}
	must(s.SoftDelete(ctx, project, a.ID))
	must(s.Purge(ctx, project, a.ID))
	want("purge", "media.deleted", "media.purged")

	b, err := s.Create(ctx, project, Asset{Kind: KindImage, Mime: "image/png", StorageKey: uuid.NewString(), FolderID: &f.ID})
	must(b, err)
	w.New(project)
	var full *FolderNotEmptyError
	if err := s.DeleteFolder(ctx, project, f.ID); !errors.As(err, &full) {
		t.Fatalf("delete a full folder = %v", err)
	}
	want("a full folder")
	must(s.SoftDelete(ctx, project, b.ID))
	must(nil, s.DeleteFolder(ctx, project, f.ID))
	want("delete a folder", "media.deleted", "media.folder_deleted "+other)
}

func TestMemoryActivity(t *testing.T) {
	s, log := NewMemoryStore(), activity.NewMemoryStore()
	s.SetActivity(log)
	runActivityContract(t, s, &activitytest.Watch{Rows: log.Rows})
}
