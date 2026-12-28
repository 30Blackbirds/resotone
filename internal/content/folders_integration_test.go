//go:build integration

package content

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"
)

// The folder contract as the app role: folders and old addresses are isolated
// by their RLS policies alone.
func TestPostgresFolderContract(t *testing.T) {
	runFolderContract(t, func(t *testing.T) editorialStore {
		app, _ := stores(t)
		return app
	})
}

// Two people at once: one renames a folder while the other moves a page into
// it, or publishes one that is in it. Whatever comes first, the page's address
// is its folder's afterwards.
func TestPostgresRenameAndMoveAtOnce(t *testing.T) {
	app, _ := stores(t)
	a := mkFolder(t, app, folderA, nil)
	const rounds = 20
	for i := range rounds {
		moved := pageIn(t, app, nil, fmt.Sprintf("%s-%d", songOne, i), true)
		inside := pageIn(t, app, &a.ID, fmt.Sprintf("%s-%d", songTwo, i), true)
		name := []string{folderA, folderB}[(i+1)%2]
		errs := make(chan error, 3)
		go func() { _, err := app.RenameFolder(ctxEd, tenantE, a.ID, name); errs <- err }()
		go func() {
			_, err := app.SaveDraft(ctxEd, tenantE, moved.ID, DraftInput{Folder: &Placement{ID: &a.ID}})
			errs <- err
		}()
		go func() {
			_, err := app.PublishDraft(ctxEd, tenantE, inside.ID, nil, ActionPublished)
			errs <- err
		}()
		for range 3 {
			if err := <-errs; err != nil && !errors.Is(err, ErrAlreadyPublished) {
				t.Fatalf("round %d: %v", i, err)
			}
		}
		path := Slugify(name)
		for _, d := range []Document{moved, inside} {
			_, last := SplitSlug(edDraft(t, app, d.ID).Slug)
			if got := edDraft(t, app, d.ID).Slug; got != path+"/"+last {
				t.Fatalf("round %d: page at %q, folder at %q", i, got, path)
			}
		}
	}
}

// A folder is not deleted under a page that is on its way in.
func TestPostgresDeleteFolderAndMoveAtOnce(t *testing.T) {
	app, _ := stores(t)
	for i := range 20 {
		f := mkFolder(t, app, folderA, nil)
		d := pageIn(t, app, nil, fmt.Sprintf("%s-%d", songOne, i), false)
		moved, deleted := make(chan error, 1), make(chan error, 1)
		go func() {
			_, err := app.SaveDraft(ctxEd, tenantE, d.ID, DraftInput{Folder: &Placement{ID: &f.ID}})
			moved <- err
		}()
		go func() { deleted <- app.DeleteFolder(ctxEd, tenantE, f.ID) }()
		m, x := <-moved, <-deleted
		switch {
		case m == nil && errors.As(x, new(*FolderNotEmptyError)):
			edSave(t, app, d.ID, DraftInput{Folder: &Placement{}})
			if err := app.DeleteFolder(ctxEd, tenantE, f.ID); err != nil {
				t.Fatal(err)
			}
		case x == nil && errors.Is(m, ErrFolderNotFound):
			wantAddress(t, app, d.ID, d.Slug, "", nil)
		default:
			t.Fatalf("round %d: move %v, delete %v", i, m, x)
		}
	}
}

// A folder of 1,000 published pages is renamed in one transaction. The time is
// logged; the limit is only there to notice a rename that got slow.
func TestPostgresRenameFolderWithManyPages(t *testing.T) {
	app, migrator := stores(t)
	ctx := context.Background()
	f := mkFolder(t, app, folderA, nil)
	const pages = 1000
	if _, err := migrator.pool.Exec(ctx, `insert into resonans_app.documents
			(tenant_id, dataset, type, slug, title, body, status, published_at, folder_id)
		select $1, $2, 'page', $3 || '/page-' || i, 'Page ' || i, '{"h":"a"}', 'published', now(), $4
		from generate_series(1, $5) i`, tenantE, DefaultDataset, f.Path, f.ID, pages); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct{ what, name string }{
		{"no page had a draft", folderB}, {"every page had a draft", folderC},
	} {
		start := time.Now()
		got, err := app.RenameFolder(ctxEd, tenantE, f.ID, step.name)
		took := time.Since(start)
		if err != nil || got.Pages != pages || got.Published != pages {
			t.Fatalf("%s: %+v, %v", step.what, got, err)
		}
		t.Logf("renamed a folder of %d pages in %s (%s)", pages, took.Round(time.Millisecond), step.what)
		if took > 30*time.Second {
			t.Errorf("%s: %s", step.what, took)
		}
		tree, err := app.Tree(ctxEd, tenantE, TreeFilter{})
		if err != nil || len(tree) != pages {
			t.Fatalf("tree: %d, %v", len(tree), err)
		}
		for _, it := range tree {
			if dir, _ := SplitSlug(it.Slug); dir != Slugify(step.name) || it.Status != StatusChanged {
				t.Fatalf("%s is at %q, %s", it.Title, it.Slug, it.Status)
			}
		}
	}
}

// The old address and the new one are one write: no moment without either.
func TestPostgresOldAddressIsKeptInThePublish(t *testing.T) {
	app, migrator := stores(t)
	d := pageIn(t, app, nil, songOne, true)
	edSave(t, app, d.ID, DraftInput{Slug: strp(songTwo)})
	if _, err := migrator.pool.Exec(context.Background(), `alter table resonans_app.document_addresses add constraint refuse check (slug = '') not valid`); err != nil {
		t.Fatal(err)
	}
	if _, err := app.PublishDraft(ctxEd, tenantE, d.ID, nil, ActionPublished); err == nil {
		t.Fatal("published without keeping the old address")
	}
	wantAddress(t, app, d.ID, songTwo, songOne, nil)
	var n int
	if err := migrator.pool.QueryRow(context.Background(), `select count(*) from resonans_app.document_addresses where document_id = $1`, d.ID).Scan(&n); err != nil || n != 0 {
		t.Errorf("addresses = %d, %v", n, err)
	}
}
