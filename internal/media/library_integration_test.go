//go:build integration

// The media library's Postgres paths (folders, details, search, paging, usage)
// as the app role, so RLS is what scopes every row.
package media

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// pgDoc writes a document straight into the table as the migrator, so usage
// can be read back as the app role.
func pgDoc(t *testing.T, migrator *PostgresStore, tenant uuid.UUID, slug, body string, deleted bool) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	err := migrator.pool.QueryRow(context.Background(), `
		insert into resonans_app.documents (tenant_id, type, slug, title, body, deleted_at)
		values ($1, 'page', $2, $2, $3::jsonb, case when $4 then now() end) returning id`,
		tenant, slug, body, deleted).Scan(&id)
	if err != nil {
		t.Fatalf("insert document %s: %v", slug, err)
	}
	return id
}

func pgFile(t *testing.T, s *PostgresStore, tenant uuid.UUID, a Asset) Asset {
	t.Helper()
	if a.StorageKey == "" {
		a.StorageKey = tenant.String() + "/" + a.Filename
	}
	out, err := s.Create(context.Background(), tenant, a)
	if err != nil {
		t.Fatalf("Create(%s): %v", a.Filename, err)
	}
	return out
}

func TestPostgresFoldersAreTheProjectsOwn(t *testing.T) {
	ctx := context.Background()
	app, _ := assetStores(t)
	tenantA, tenantB := uuid.New(), uuid.New()

	f, err := app.CreateFolder(ctx, tenantA, "Photos")
	if err != nil || f.Name != "Photos" || f.Count != 0 || f.TenantID != tenantA {
		t.Fatalf("CreateFolder = %+v, %v", f, err)
	}
	if _, err := app.CreateFolder(ctx, tenantA, "photos"); !errors.Is(err, ErrFolderNameTaken) {
		t.Errorf("same name, other case: %v, want ErrFolderNameTaken", err)
	}
	// Another project may use the same name, and never sees A's folder.
	if _, err := app.CreateFolder(ctx, tenantB, "Photos"); err != nil {
		t.Errorf("B's own Photos: %v", err)
	}
	if got, err := app.ListFolders(ctx, tenantB); err != nil || len(got) != 1 || got[0].ID == f.ID {
		t.Errorf("B lists %+v, %v; want only its own folder", got, err)
	}
	if _, err := app.RenameFolder(ctx, tenantB, f.ID, "Mine"); !errors.Is(err, ErrFolderNotFound) {
		t.Errorf("rename across projects: %v, want ErrFolderNotFound", err)
	}
	if err := app.DeleteFolder(ctx, tenantB, f.ID); !errors.Is(err, ErrFolderNotFound) {
		t.Errorf("delete across projects: %v, want ErrFolderNotFound", err)
	}
	// A file of B can never be put in A's folder: the composite key refuses.
	if _, err := app.Create(ctx, tenantB, Asset{
		Kind: KindFile, StorageKey: "x", Filename: "x.pdf", Mime: "application/pdf", FolderID: &f.ID,
	}); !errors.Is(err, ErrFolderNotFound) {
		t.Errorf("create in another project's folder: %v, want ErrFolderNotFound", err)
	}

	g, _ := app.CreateFolder(ctx, tenantA, "Archive")
	if _, err := app.RenameFolder(ctx, tenantA, g.ID, "PHOTOS"); !errors.Is(err, ErrFolderNameTaken) {
		t.Errorf("rename onto a taken name: %v", err)
	}
	r, err := app.RenameFolder(ctx, tenantA, g.ID, "Old work")
	if err != nil || r.Name != "Old work" {
		t.Errorf("rename = %+v, %v", r, err)
	}

	live := pgFile(t, app, tenantA, Asset{Kind: KindFile, Filename: "a.pdf", Mime: "application/pdf", FolderID: &f.ID})
	binned := pgFile(t, app, tenantA, Asset{Kind: KindFile, Filename: "b.pdf", Mime: "application/pdf", FolderID: &f.ID})
	if _, err := app.SoftDelete(ctx, tenantA, binned.ID); err != nil {
		t.Fatal(err)
	}
	folders, _ := app.ListFolders(ctx, tenantA)
	if len(folders) != 2 || folders[0].Name != "Old work" || folders[1].Count != 1 {
		t.Errorf("folders = %+v; want sorted by name, Photos counting its one live file", folders)
	}
	var notEmpty *FolderNotEmptyError
	if err := app.DeleteFolder(ctx, tenantA, f.ID); !errors.As(err, &notEmpty) || notEmpty.Count != 1 {
		t.Fatalf("delete a folder with a live file: %v", err)
	}
	if _, err := app.Update(ctx, tenantA, live.ID, Patch{FolderSet: true}); err != nil {
		t.Fatal(err)
	}
	if err := app.DeleteFolder(ctx, tenantA, f.ID); err != nil {
		t.Fatalf("delete an emptied folder: %v", err)
	}
	if err := app.DeleteFolder(ctx, tenantA, f.ID); !errors.Is(err, ErrFolderNotFound) {
		t.Errorf("delete twice: %v", err)
	}
	// The binned file was moved to the top level, not deleted.
	all, _ := app.List(ctx, tenantA, ListFilter{Deleted: DeletedOnly})
	if len(all.Assets) != 1 || all.Assets[0].ID != binned.ID || all.Assets[0].FolderID != nil {
		t.Errorf("bin after folder delete = %+v", all.Assets)
	}
}

func TestPostgresDetailsAndContent(t *testing.T) {
	ctx := context.Background()
	app, migrator := assetStores(t)
	tenant := uuid.New()
	f, _ := app.CreateFolder(ctx, tenant, "Team")
	a := pgAsset(t, app, tenant, "portrait.png")
	// A file carries the project's tags (0042), so the project has them first.
	for _, g := range []string{genreTag, otherGenreTag} {
		if _, err := migrator.pool.Exec(ctx, `insert into resonans_app.tags (tenant_id, name, label)
			values ($1, $2, $3)`, tenant, TagName(g), g); err != nil {
			t.Fatal(err)
		}
	}

	first := strings.Fields(nordicPerson.Name)[0] // has æ, ø or å
	name, alt, cr := first+" on stage", musician.Name+" playing "+musician.Instrument, "© "+photographerPerson.Name
	tags := []string{TagName(genreTag), TagName(otherGenreTag)}
	got, err := app.Update(ctx, tenant, a.ID, Patch{
		Filename: &name, Alt: &alt, Copyright: &cr, Tags: &tags,
		FolderSet: true, Folder: &f.ID, FocusSet: true, Focus: &Focus{X: 0.2, Y: 0.8},
	})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	// A tag the project does not have is the trigger's refusal, named; not
	// the folder-not-found another 23503 would mean.
	unknown := []string{TagName(genreTag), "nope"}
	var ute *UnknownTagError
	if _, err := app.Update(ctx, tenant, a.ID, Patch{Tags: &unknown}); !errors.As(err, &ute) || ute.Tag != "nope" {
		t.Fatalf("unknown tag = %v", err)
	}
	if got.Filename != name || got.Alt != alt || got.Copyright != cr || len(got.Tags) != 2 ||
		got.FolderID == nil || *got.FolderID != f.ID || got.Focus == nil || got.Focus.X != 0.2 ||
		!got.UpdatedAt.After(got.CreatedAt) && !got.UpdatedAt.Equal(got.CreatedAt) {
		t.Errorf("Update = %+v", got)
	}
	// Search is case- and accent-blind over name, alt and tags.
	plainFirst := NormalizeSearch(first) // the name typed without its accent
	for _, q := range []string{plainFirst, strings.ToUpper(musician.Instrument), tags[1], "stage " + plainFirst} {
		page, err := app.List(ctx, tenant, ListFilter{Query: NormalizeSearch(q)})
		if err != nil || len(page.Assets) != 1 {
			t.Errorf("search %q = %d, %v; want 1", q, len(page.Assets), err)
		}
	}
	if page, _ := app.List(ctx, tenant, ListFilter{Query: plainFirst + " zzzz"}); len(page.Assets) != 0 {
		t.Errorf("every word must match: %d", len(page.Assets))
	}
	// A wildcard in the query is a literal character.
	if page, _ := app.List(ctx, tenant, ListFilter{Query: "%"}); len(page.Assets) != 0 {
		t.Errorf("%% matched %d files", len(page.Assets))
	}

	unset, err := app.Update(ctx, tenant, a.ID, Patch{FocusSet: true, FolderSet: true})
	if err != nil || unset.Focus != nil || unset.FolderID != nil {
		t.Errorf("clearing focus and folder = %+v, %v", unset, err)
	}
	missing := uuid.New()
	if _, err := app.Update(ctx, tenant, a.ID, Patch{FolderSet: true, Folder: &missing}); !errors.Is(err, ErrFolderNotFound) {
		t.Errorf("move to a missing folder: %v", err)
	}
	if _, err := app.Update(ctx, tenant, uuid.New(), Patch{}); !errors.Is(err, ErrNotFound) {
		t.Errorf("update unknown: %v", err)
	}

	w, h := 100, 50
	c, err := app.SetContent(ctx, tenant, a.ID, Content{
		Kind: KindImage, StorageKey: "new-key", Mime: "image/webp", SizeBytes: 99, Width: &w, Height: &h,
	})
	if err != nil || c.StorageKey != "new-key" || c.Mime != "image/webp" || *c.Width != 100 || c.Filename != name {
		t.Errorf("SetContent = %+v, %v", c, err)
	}
	if _, err := app.SetContent(ctx, tenant, uuid.New(), Content{}); !errors.Is(err, ErrNotFound) {
		t.Errorf("SetContent unknown: %v", err)
	}
	if _, err := app.SoftDelete(ctx, tenant, a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := app.SetContent(ctx, tenant, a.ID, Content{}); !errors.Is(err, ErrDeleted) {
		t.Errorf("SetContent binned: %v", err)
	}
	if _, err := app.Update(ctx, tenant, a.ID, Patch{}); !errors.Is(err, ErrDeleted) {
		t.Errorf("Update binned: %v", err)
	}
}

func TestPostgresFiltersAndPaging(t *testing.T) {
	ctx := context.Background()
	app, _ := assetStores(t)
	tenant := uuid.New()
	f, _ := app.CreateFolder(ctx, tenant, "Docs")
	pgFile(t, app, tenant, Asset{Kind: KindImage, Filename: "a.png", Mime: "image/png"})
	pgFile(t, app, tenant, Asset{Kind: KindFile, Filename: "b.pdf", Mime: "application/pdf", FolderID: &f.ID})
	pgFile(t, app, tenant, Asset{Kind: KindFile, Filename: "c.mp4", Mime: "video/mp4"})
	pgFile(t, app, tenant, Asset{Kind: KindFile, Filename: "d.mp3", Mime: "audio/mpeg"})
	pgFile(t, app, tenant, Asset{Kind: KindImage, Filename: "e.jpg", Mime: "image/jpeg", FolderID: &f.ID})

	for kind, want := range map[string]int{"image": 2, "document": 1, "video": 1, "audio": 1, "": 5, "image,document": 3} {
		kinds, err := ParseKindFilter(kind)
		if err != nil {
			t.Fatal(err)
		}
		page, err := app.List(ctx, tenant, ListFilter{Kinds: kinds})
		if err != nil || page.Total != want || len(page.Assets) != want {
			t.Errorf("kind %q = %d/%d, %v; want %d", kind, len(page.Assets), page.Total, err, want)
		}
	}
	inFolder, _ := app.List(ctx, tenant, ListFilter{Folder: &f.ID, Kinds: []KindFilter{FilterImage}})
	if inFolder.Total != 1 || inFolder.Assets[0].Filename != "e.jpg" {
		t.Errorf("folder + kind = %+v", inFolder)
	}

	byID, err := app.List(ctx, tenant, ListFilter{IDs: []uuid.UUID{inFolder.Assets[0].ID, uuid.New()}})
	if err != nil || byID.Total != 1 || byID.Assets[0].ID != inFolder.Assets[0].ID {
		t.Errorf("by id = %+v, %v", byID, err)
	}

	// Pages of two walk every file once, newest first, and the last has no next.
	var seen []string
	var after *Cursor
	for i := 0; i < 5; i++ {
		page, err := app.List(ctx, tenant, ListFilter{Limit: 2, After: after})
		if err != nil || page.Total != 5 {
			t.Fatalf("page %d: total %d, %v", i, page.Total, err)
		}
		for _, a := range page.Assets {
			seen = append(seen, a.Filename)
		}
		if page.Next == nil {
			break
		}
		after = page.Next
	}
	if len(seen) != 5 || seen[0] != "e.jpg" || seen[4] != "a.png" {
		t.Errorf("paged = %v", seen)
	}
}

// pgPending gives a document written by pgDoc unpublished changes.
func pgPending(t *testing.T, migrator *PostgresStore, tenant, doc uuid.UUID, body string) {
	t.Helper()
	if _, err := migrator.pool.Exec(context.Background(), `
		insert into resonans_app.document_drafts (tenant_id, document_id, title, slug, body, editor, updated_at)
		select tenant_id, id, title, slug, $3::jsonb, '', now() from resonans_app.documents where tenant_id = $1 and id = $2`,
		tenant, doc, body); err != nil {
		t.Fatalf("insert draft: %v", err)
	}
}

func TestPostgresUsageInUnpublishedChanges(t *testing.T) {
	ctx := context.Background()
	app, migrator := assetStores(t)
	tenant, other := uuid.New(), uuid.New()
	both := pgAsset(t, app, tenant, "both.png")
	drafted := pgAsset(t, app, tenant, "drafted.png")
	binned := pgAsset(t, app, tenant, "binned.png")
	free := pgAsset(t, app, tenant, "free.png")

	page := pgDoc(t, migrator, tenant, "home", `{"hero":"`+both.ID.String()+`"}`, false)
	pgPending(t, migrator, tenant, page, `{"hero":"`+both.ID.String()+`","cover":"`+both.ID.String()+`","poster":"`+drafted.ID.String()+`"}`)
	old := pgDoc(t, migrator, tenant, "old", `{}`, true)
	pgPending(t, migrator, tenant, old, `{"cover":"`+binned.ID.String()+`"}`)
	spy := pgDoc(t, migrator, other, "spy", `{}`, false)
	pgPending(t, migrator, other, spy, `{"x":"`+free.ID.String()+`"}`)

	usage := DocumentUsage{Docs: app}
	svc := NewService(app, NewMemoryBackend(), NewURLBuilder("https://cdn.test"), WithUsage(usage))
	for _, tc := range []struct {
		file   Asset
		doc    uuid.UUID
		fields string
	}{{both, page, "cover,hero"}, {drafted, page, "poster"}, {binned, old, "cover"}} {
		uses, err := svc.Uses(ctx, tenant, tc.file.ID)
		if err != nil || len(uses) != 1 || uses[0].DocumentID != tc.doc || strings.Join(uses[0].Fields, ",") != tc.fields {
			t.Errorf("Uses(%s) = %+v, %v; want one document with %s", tc.file.Filename, uses, err, tc.fields)
		}
		var inUse *InUseError
		if _, err := svc.Delete(ctx, tenant, tc.file.ID); !errors.As(err, &inUse) {
			t.Errorf("delete %s = %v, want InUseError", tc.file.Filename, err)
		}
	}
	unused, err := app.List(ctx, tenant, ListFilter{Unused: true})
	if err != nil || unused.Total != 1 || unused.Assets[0].ID != free.ID {
		t.Errorf("unused = %+v, %v; want only free.png", unused.Assets, err)
	}
	if _, err := svc.Delete(ctx, tenant, free.ID); err != nil {
		t.Errorf("delete the unused file: %v", err)
	}
}

func TestPostgresUsage(t *testing.T) {
	ctx := context.Background()
	app, migrator := assetStores(t)
	tenant, other := uuid.New(), uuid.New()
	used := pgAsset(t, app, tenant, "used.png")
	binUsed := pgAsset(t, app, tenant, "bin-used.png")
	free := pgAsset(t, app, tenant, "free.png")

	page := pgDoc(t, migrator, tenant, "home", `{"hero":{"asset":"`+used.ID.String()+`"},"blocks":[{"image":"`+used.ID.String()+`"}]}`, false)
	pgDoc(t, migrator, tenant, "old", `{"cover":"`+binUsed.ID.String()+`"}`, true)
	// Another project's document naming the id is not a use: RLS hides it.
	pgDoc(t, migrator, other, "spy", `{"x":"`+free.ID.String()+`"}`, false)
	// A substring is not a use either: the match is the whole string.
	pgDoc(t, migrator, tenant, "text", `{"note":"see `+free.ID.String()+` later"}`, false)

	refs, err := app.Candidates(ctx, tenant, []uuid.UUID{used.ID, binUsed.ID, free.ID})
	if err != nil || len(refs) != 2 {
		t.Fatalf("Candidates = %d, %v; want 2", len(refs), err)
	}
	usage := DocumentUsage{Docs: app}
	uses, err := usage.Uses(ctx, tenant, used.ID)
	if err != nil || len(uses) != 1 || uses[0].DocumentID != page || len(uses[0].Fields) != 2 {
		t.Errorf("Uses(used) = %+v, %v", uses, err)
	}
	if uses, _ := usage.Uses(ctx, tenant, binUsed.ID); len(uses) != 1 || !uses[0].Deleted {
		t.Errorf("Uses(bin-used) = %+v; want the binned document", uses)
	}

	unused, err := app.List(ctx, tenant, ListFilter{Unused: true})
	if err != nil || unused.Total != 1 || unused.Assets[0].ID != free.ID {
		t.Errorf("unused = %+v, %v; want only free.png", unused.Assets, err)
	}
}
