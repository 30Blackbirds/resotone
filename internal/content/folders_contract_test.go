package content

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/testfake"
)

// Folder and page names are rockfaker's, seed 42. A name's part of an address
// is Slugify(name).
var (
	folderA, folderB, folderC = testfake.Album(0).Title, testfake.Album(1).Title, testfake.Album(2).Title
	partA, partB, partC       = Slugify(folderA), Slugify(folderB), Slugify(folderC)
	songOne, songTwo          = Slugify(testfake.Album(3).Title), Slugify(testfake.Album(4).Title)
)

// runFolderContract runs the same cells against both stores.
func runFolderContract(t *testing.T, newStore func(t *testing.T) editorialStore) {
	t.Helper()
	cells := map[string]func(t *testing.T, s editorialStore){
		"a folder's address is made from its name":                           contractFolderAddress,
		"US-R126 AC-1 folders go three levels deep":                          contractFolderDepth,
		"a folder's name is checked":                                         contractFolderNames,
		"US-R123 AC-5 the address follows the folder":                        contractCreateInFolder,
		"a slug with a folder puts the page in it":                           contractSlugNamesFolder,
		"US-R126 AC-3, US-R123 AC-10 moving shows at once and is live later": contractMovePage,
		"a move to a taken address changes nothing":                          contractMoveTaken,
		"US-R126 AC-2 rename a folder":                                       contractRenameFolder,
		"a rename lets a person who is editing save":                         contractRenameWhileEditing,
		"a rename back leaves nothing to publish":                            contractRenameBack,
		"a rename to a taken address names the page":                         contractRenameTaken,
		"a rename refuses an address that is too long":                       contractRenameTooLong,
		"US-R126 AC-7 only an empty folder is deleted":                       contractDeleteFolder,
		"a page leaves the bin in the folder it was in":                      contractRestoreIntoFolder,
		"discard puts the page back in its folder":                           contractDiscardMove,
		"discard in a renamed folder keeps the address":                      contractDiscardRenamed,
		"US-R123 AC-10 an old address leads to the new":                      contractOldAddress,
		"US-R123 AC-10 a page that is gone has no old address":               contractOldAddressGone,
		"US-R123 AC-10 the page that has an address answers":                 contractAddressTakenOver,
		"a planned publish takes the folder's address":                       contractSchedulePublishesMove,
		"another project's folders are not there":                            contractFolderIsolation,
	}
	for name, cell := range cells {
		t.Run(name, func(t *testing.T) { cell(t, newStore(t)) })
	}
}

func TestMemoryFolderContract(t *testing.T) {
	runFolderContract(t, func(*testing.T) editorialStore { return NewMemoryStore() })
}

func mkFolder(t *testing.T, s editorialStore, name string, parent *uuid.UUID) Folder {
	t.Helper()
	f, err := s.CreateFolder(ctxEd, tenantE, name, parent)
	if err != nil {
		t.Fatalf("create folder %q: %v", name, err)
	}
	return f
}

// pageIn makes a page in a folder; live publishes it.
func pageIn(t *testing.T, s editorialStore, f *uuid.UUID, slug string, live bool) Document {
	t.Helper()
	d, err := s.Create(ctxEd, tenantE, CreateInput{Type: "page", Slug: slug, FolderID: f, Title: "T " + slug, Body: json.RawMessage(`{"h":"a"}`)})
	if err == nil && live {
		d, err = s.Publish(ctxEd, tenantE, d.ID)
	}
	if err != nil {
		t.Fatalf("page %s: %v", slug, err)
	}
	return d
}

func edDraft(t *testing.T, s editorialStore, id uuid.UUID) EditorDocument {
	t.Helper()
	d, err := s.Draft(ctxEd, tenantE, id)
	if err != nil {
		t.Fatalf("draft: %v", err)
	}
	return d
}

func edPublish(t *testing.T, s editorialStore, id uuid.UUID) {
	t.Helper()
	if _, err := s.PublishDraft(ctxEd, tenantE, id, nil, ActionPublished); err != nil {
		t.Fatalf("publish: %v", err)
	}
}

// wantAddress checks a page's address in the editor, the one visitors have when
// it is another, and its folder.
func wantAddress(t *testing.T, s editorialStore, id uuid.UUID, slug, live string, folder *uuid.UUID) {
	t.Helper()
	d := edDraft(t, s, id)
	if d.Slug != slug || d.LiveSlug != live || !sameFolder(d.FolderID, folder) {
		t.Errorf("page is at %q, live %q, folder %v; want %q, %q, %v", d.Slug, d.LiveSlug, d.FolderID, slug, live, folder)
	}
}

func contractFolderAddress(t *testing.T, s editorialStore) {
	a := mkFolder(t, s, "  "+folderA+" ", nil)
	b := mkFolder(t, s, folderB, &a.ID)
	if a.Name != folderA || a.Path != partA || a.ParentID != nil {
		t.Errorf("top folder = %+v", a)
	}
	if b.Path != partA+"/"+partB || !sameFolder(b.ParentID, &a.ID) {
		t.Errorf("inner folder = %+v", b)
	}
	pageIn(t, s, &b.ID, songOne, true)
	pageIn(t, s, &b.ID, songTwo, false)
	fs, err := s.Folders(ctxEd, tenantE)
	if err != nil || len(fs) != 2 {
		t.Fatalf("folders = %+v, %v", fs, err)
	}
	if !slices.IsSortedFunc(fs, func(x, y Folder) int { return strings.Compare(strings.ToLower(x.Name), strings.ToLower(y.Name)) }) {
		t.Errorf("not by name: %+v", fs)
	}
	for _, f := range fs {
		if want := map[uuid.UUID]int{b.ID: 2}[f.ID]; f.Pages != want || f.Published != want/2 {
			t.Errorf("%s holds %d pages, %d published", f.Name, f.Pages, f.Published)
		}
	}
	// The same address in the same folder is one folder too many; elsewhere not.
	_, err = s.CreateFolder(ctxEd, tenantE, strings.ToUpper(folderA), nil)
	var taken *FolderTakenError
	if !errors.As(err, &taken) || taken.Name != folderA {
		t.Errorf("same address: %v", err)
	}
	mkFolder(t, s, folderB, nil)
	// A folder and a page can have the same address.
	pageIn(t, s, nil, partA, false)
}

func contractFolderDepth(t *testing.T, s editorialStore) {
	a := mkFolder(t, s, folderA, nil)
	b := mkFolder(t, s, folderB, &a.ID)
	c := mkFolder(t, s, folderC, &b.ID)
	if _, err := s.CreateFolder(ctxEd, tenantE, folderA, &c.ID); !errors.Is(err, ErrFolderDepth) {
		t.Errorf("a fourth level: %v", err)
	}
	unknown := uuid.New()
	if _, err := s.CreateFolder(ctxEd, tenantE, folderA, &unknown); !errors.Is(err, ErrFolderNotFound) {
		t.Errorf("in no folder: %v", err)
	}
}

func contractFolderNames(t *testing.T, s editorialStore) {
	for _, name := range []string{"", "  ", strings.Repeat("ø", 81)} {
		if _, err := s.CreateFolder(ctxEd, tenantE, name, nil); !errors.Is(err, ErrFolderName) {
			t.Errorf("name %q: %v", name, err)
		}
	}
	if f := mkFolder(t, s, "!!!", nil); f.Path != "untitled" {
		t.Errorf("a name without letters is at %q", f.Path)
	}
	long := mkFolder(t, s, strings.Repeat("ø", 80), nil)
	if len(long.Path) > maxFolderPart || !ValidSlug(long.Path) {
		t.Errorf("a long name is at %q", long.Path)
	}
	if _, err := s.RenameFolder(ctxEd, tenantE, long.ID, " "); !errors.Is(err, ErrFolderName) {
		t.Errorf("rename to nothing: %v", err)
	}
	if _, err := s.RenameFolder(ctxEd, tenantE, uuid.New(), folderA); !errors.Is(err, ErrFolderNotFound) {
		t.Errorf("rename no folder: %v", err)
	}
	if err := s.DeleteFolder(ctxEd, tenantE, uuid.New()); !errors.Is(err, ErrFolderNotFound) {
		t.Errorf("delete no folder: %v", err)
	}
}

func contractCreateInFolder(t *testing.T, s editorialStore) {
	a := mkFolder(t, s, folderA, nil)
	d := pageIn(t, s, &a.ID, songOne, true)
	if d.Slug != partA+"/"+songOne || !sameFolder(d.FolderID, &a.ID) {
		t.Errorf("page = %q in %v", d.Slug, d.FolderID)
	}
	if live, err := s.GetPublished(ctxEd, tenantE, "page", partA+"/"+songOne); err != nil || live.ID != d.ID {
		t.Errorf("not served at its address: %v", err)
	}
	pageIn(t, s, nil, songOne, false) // the same last part elsewhere
	unknown := uuid.New()
	for _, in := range []struct {
		slug   string
		folder *uuid.UUID
		want   error
	}{
		{songOne, &unknown, ErrFolderNotFound},
		{partA + "/" + songTwo, &a.ID, ErrInvalidSlug},
		{strings.Repeat("a", 200), &a.ID, ErrInvalidSlug},
		{songOne, &a.ID, ErrSlugConflict},
	} {
		if _, err := s.Create(ctxEd, tenantE, CreateInput{Type: "page", Slug: in.slug, FolderID: in.folder, Title: "T"}); !errors.Is(err, in.want) {
			t.Errorf("create %q = %v, want %v", in.slug, err, in.want)
		}
	}
}

func contractSlugNamesFolder(t *testing.T, s editorialStore) {
	a := mkFolder(t, s, folderA, nil)
	d := edCreate(t, s, tenantE, partA+"/"+songOne)
	wantAddress(t, s, d.ID, partA+"/"+songOne, "", &a.ID)

	var none *NoFolderError
	_, err := s.Create(ctxEd, tenantE, CreateInput{Type: "page", Slug: partB + "/" + songOne, Title: "T"})
	if !errors.As(err, &none) || none.Path != partB {
		t.Errorf("create in no folder: %v", err)
	}
	if _, err = s.SaveDraft(ctxEd, tenantE, d.ID, DraftInput{Slug: strp(partB + "/" + songOne)}); !errors.As(err, &none) {
		t.Errorf("save in no folder: %v", err)
	}
	if fs, _ := s.Folders(ctxEd, tenantE); len(fs) != 1 {
		t.Errorf("a folder was made in silence: %+v", fs)
	}
	edSave(t, s, d.ID, DraftInput{Slug: strp(songTwo)})
	wantAddress(t, s, d.ID, songTwo, "", nil)
	edSave(t, s, d.ID, DraftInput{Slug: strp(partA + "/" + songTwo)})
	wantAddress(t, s, d.ID, partA+"/"+songTwo, "", &a.ID)
}

func contractMovePage(t *testing.T, s editorialStore) {
	a := mkFolder(t, s, folderA, nil)
	b := mkFolder(t, s, folderB, nil)
	d := pageIn(t, s, &a.ID, songOne, true)
	was, now := partA+"/"+songOne, partB+"/"+songOne

	moved := edSave(t, s, d.ID, DraftInput{Folder: &Placement{ID: &b.ID}, BaseVersion: &d.Version})
	if moved.Status != StatusChanged {
		t.Errorf("status = %q", moved.Status)
	}
	wantAddress(t, s, d.ID, now, was, &b.ID)
	tree, err := s.Tree(ctxEd, tenantE, TreeFilter{})
	if err != nil || len(tree) != 1 || !sameFolder(tree[0].FolderID, &b.ID) || tree[0].Slug != now {
		t.Errorf("tree = %+v, %v", tree, err)
	}
	if _, err := s.GetPublished(ctxEd, tenantE, "page", was); err != nil {
		t.Errorf("visitors lost the page before a publish: %v", err)
	}
	if _, err := s.GetPublished(ctxEd, tenantE, "page", now); !errors.Is(err, ErrNotFound) {
		t.Errorf("the new address answers before a publish: %v", err)
	}
	if _, err := s.MovedTo(ctxEd, tenantE, "page", now); !errors.Is(err, ErrNotFound) {
		t.Errorf("a move made an old address: %v", err)
	}
	if _, err := s.SaveDraft(ctxEd, tenantE, d.ID, DraftInput{Folder: &Placement{}, BaseVersion: &d.Version}); !errors.Is(err, ErrVersionConflict) {
		t.Errorf("a move over a newer version: %v", err)
	}
	edPublish(t, s, d.ID)
	wantAddress(t, s, d.ID, now, "", &b.ID)

	// A new last part and the top level, in one save.
	edSave(t, s, d.ID, DraftInput{Folder: &Placement{}, Slug: strp(songTwo)})
	wantAddress(t, s, d.ID, songTwo, now, nil)
	unknown := uuid.New()
	if _, err := s.SaveDraft(ctxEd, tenantE, d.ID, DraftInput{Folder: &Placement{ID: &unknown}}); !errors.Is(err, ErrFolderNotFound) {
		t.Errorf("move to no folder: %v", err)
	}
	if _, err := s.SaveDraft(ctxEd, tenantE, d.ID, DraftInput{Folder: &Placement{ID: &a.ID}, Slug: strp(partA + "/x")}); !errors.Is(err, ErrInvalidSlug) {
		t.Errorf("a whole address next to a folder: %v", err)
	}
}

func contractMoveTaken(t *testing.T, s editorialStore) {
	a := mkFolder(t, s, folderA, nil)
	pageIn(t, s, &a.ID, songOne, false)
	d := pageIn(t, s, nil, songOne, true)
	_, err := s.SaveDraft(ctxEd, tenantE, d.ID, DraftInput{Folder: &Placement{ID: &a.ID}})
	var taken *SlugTakenError
	if !errors.As(err, &taken) || taken.HolderTitle() != "T "+songOne {
		t.Errorf("move = %v", err)
	}
	wantAddress(t, s, d.ID, songOne, "", nil)
}

func contractRenameFolder(t *testing.T, s editorialStore) {
	a := mkFolder(t, s, folderA, nil)
	b := mkFolder(t, s, folderB, &a.ID)
	live := pageIn(t, s, &a.ID, songOne, true)
	changed := pageIn(t, s, &b.ID, songOne, true)
	edSave(t, s, changed.ID, DraftInput{Title: strp("New"), Body: body(`{"h":"b"}`)})
	draft := pageIn(t, s, &b.ID, songTwo, false)
	other := pageIn(t, s, nil, songOne, true)

	f, err := s.RenameFolder(ctxEd, tenantE, a.ID, folderC)
	if err != nil || f.Name != folderC || f.Path != partC || f.Pages != 1 {
		t.Fatalf("rename = %+v, %v", f, err)
	}
	fs, _ := s.Folders(ctxEd, tenantE)
	for _, x := range fs {
		if x.ID == b.ID && (x.Path != partC+"/"+partB || x.Name != folderB) {
			t.Errorf("the folder below = %+v", x)
		}
	}
	wantAddress(t, s, live.ID, partC+"/"+songOne, partA+"/"+songOne, &a.ID)
	wantAddress(t, s, changed.ID, partC+"/"+partB+"/"+songOne, partA+"/"+partB+"/"+songOne, &b.ID)
	wantAddress(t, s, draft.ID, partC+"/"+partB+"/"+songTwo, "", &b.ID)
	wantAddress(t, s, other.ID, songOne, "", nil)
	if d := edDraft(t, s, live.ID); d.Status != StatusChanged || d.Title != live.Title || !jsonEqual(d.Body, live.Body) {
		t.Errorf("the page's new draft = %+v", d)
	}
	if d := edDraft(t, s, changed.ID); d.Title != "New" || !jsonEqual(d.Body, json.RawMessage(`{"h":"b"}`)) {
		t.Errorf("the pending draft lost something: %+v", d)
	}
	for _, slug := range []string{partA + "/" + songOne, partA + "/" + partB + "/" + songOne} {
		if _, err := s.GetPublished(ctxEd, tenantE, "page", slug); err != nil {
			t.Errorf("visitors lost %s: %v", slug, err)
		}
	}
	// A new name with the same address is only a name.
	before := edDraft(t, s, live.ID)
	if f, err = s.RenameFolder(ctxEd, tenantE, a.ID, strings.ToUpper(folderC)); err != nil || f.Path != partC || f.Name != strings.ToUpper(folderC) {
		t.Errorf("rename to the same address = %+v, %v", f, err)
	}
	if after := edDraft(t, s, live.ID); !after.UpdatedAt.Equal(before.UpdatedAt) {
		t.Error("a new name touched the pages")
	}
}

func contractRenameWhileEditing(t *testing.T, s editorialStore) {
	a := mkFolder(t, s, folderA, nil)
	d := pageIn(t, s, &a.ID, songOne, true)
	open := edDraft(t, s, d.ID)
	if _, err := s.RenameFolder(ctxEd, tenantE, a.ID, folderB); err != nil {
		t.Fatal(err)
	}
	edSave(t, s, d.ID, DraftInput{Body: body(`{"h":"typed"}`), BaseVersion: &open.Version})
	wantAddress(t, s, d.ID, partB+"/"+songOne, partA+"/"+songOne, &a.ID)
	if got := edDraft(t, s, d.ID); !jsonEqual(got.Body, json.RawMessage(`{"h":"typed"}`)) {
		t.Errorf("body = %s", got.Body)
	}
}

func contractRenameBack(t *testing.T, s editorialStore) {
	a := mkFolder(t, s, folderA, nil)
	d := pageIn(t, s, &a.ID, songOne, true)
	for _, name := range []string{folderB, folderA} {
		if _, err := s.RenameFolder(ctxEd, tenantE, a.ID, name); err != nil {
			t.Fatal(err)
		}
	}
	if got := edDraft(t, s, d.ID); got.Status != StatusPublished {
		t.Errorf("status = %q after the old name came back", got.Status)
	}
}

func contractRenameTaken(t *testing.T, s editorialStore) {
	a := mkFolder(t, s, folderA, nil)
	b := mkFolder(t, s, folderB, nil)
	d := pageIn(t, s, &a.ID, songOne, true)
	if _, err := s.RenameFolder(ctxEd, tenantE, a.ID, folderB); !errors.As(err, new(*FolderTakenError)) {
		t.Errorf("another folder's address: %v", err)
	}
	// The page is live at b/one while its draft is elsewhere, and b is free.
	holder := pageIn(t, s, &b.ID, songOne, true)
	edSave(t, s, holder.ID, DraftInput{Folder: &Placement{}, Slug: strp(songTwo)})
	if err := s.DeleteFolder(ctxEd, tenantE, b.ID); err != nil {
		t.Fatal(err)
	}
	refused := func(what string) {
		t.Helper()
		_, err := s.RenameFolder(ctxEd, tenantE, a.ID, folderB)
		var taken *SlugTakenError
		if !errors.As(err, &taken) || taken.By.ID != holder.ID {
			t.Errorf("%s: %v", what, err)
		}
		wantAddress(t, s, d.ID, partA+"/"+songOne, "", &a.ID)
		if fs, _ := s.Folders(ctxEd, tenantE); len(fs) != 1 || fs[0].Path != partA || fs[0].Name != folderA {
			t.Errorf("%s: the folder changed: %+v", what, fs)
		}
	}
	refused("live at the address")
	// The same when that page is in the folder itself.
	edSave(t, s, holder.ID, DraftInput{Folder: &Placement{ID: &a.ID}})
	refused("live at the address, and moving along")
	// Another content type is another address.
	edPublish(t, s, holder.ID)
	if _, err := s.RenameFolder(ctxEd, tenantE, a.ID, folderB); err != nil {
		t.Errorf("the address is free now: %v", err)
	}
}

func contractRenameTooLong(t *testing.T, s editorialStore) {
	a := mkFolder(t, s, "a", nil)
	d := pageIn(t, s, &a.ID, strings.Repeat("x", 198), false)
	_, err := s.RenameFolder(ctxEd, tenantE, a.ID, "ab")
	var long *AddressTooLongError
	if !errors.As(err, &long) || long.Title != d.Title {
		t.Errorf("rename = %v", err)
	}
	wantAddress(t, s, d.ID, d.Slug, "", &a.ID)
}

func contractDeleteFolder(t *testing.T, s editorialStore) {
	a := mkFolder(t, s, folderA, nil)
	b := mkFolder(t, s, folderB, &a.ID)
	one, two := pageIn(t, s, &a.ID, songOne, false), pageIn(t, s, &a.ID, songTwo, true)
	var held *FolderNotEmptyError
	if err := s.DeleteFolder(ctxEd, tenantE, a.ID); !errors.As(err, &held) || held.Pages != 2 || held.Folders != 1 {
		t.Errorf("delete a full folder: %v (%+v)", err, held)
	}
	if err := s.DeleteFolder(ctxEd, tenantE, b.ID); err != nil {
		t.Errorf("delete an empty folder: %v", err)
	}
	for _, id := range []uuid.UUID{one.ID, two.ID} {
		if _, err := s.SoftDelete(ctxEd, tenantE, id); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.DeleteFolder(ctxEd, tenantE, a.ID); err != nil {
		t.Fatalf("pages in the bin kept the folder: %v", err)
	}
	if fs, _ := s.Folders(ctxEd, tenantE); len(fs) != 0 {
		t.Errorf("folders left: %+v", fs)
	}
	// They are at the top level now, and so is one that is restored.
	d, err := s.Restore(ctxEd, tenantE, one.ID, "")
	if err != nil || d.Slug != songOne || d.FolderID != nil {
		t.Errorf("restored = %q in %v, %v", d.Slug, d.FolderID, err)
	}
}

func contractRestoreIntoFolder(t *testing.T, s editorialStore) {
	a := mkFolder(t, s, folderA, nil)
	d := pageIn(t, s, &a.ID, songOne, true)
	if _, err := s.SoftDelete(ctxEd, tenantE, d.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RenameFolder(ctxEd, tenantE, a.ID, folderB); err != nil {
		t.Fatal(err)
	}
	pageIn(t, s, &a.ID, songOne, false)
	_, err := s.Restore(ctxEd, tenantE, d.ID, "")
	var taken *SlugTakenError
	if !errors.As(err, &taken) || taken.Free != partB+"/"+songOne+"-2" {
		t.Fatalf("restore to a taken address = %v, %+v", err, taken)
	}
	var none *NoFolderError
	if _, err := s.Restore(ctxEd, tenantE, d.ID, partA+"/"+songOne); !errors.As(err, &none) {
		t.Errorf("restore to an address without a folder: %v", err)
	}
	got, err := s.Restore(ctxEd, tenantE, d.ID, taken.Free)
	if err != nil || got.Slug != taken.Free || !sameFolder(got.FolderID, &a.ID) || got.Status != StatusDraft {
		t.Errorf("restored = %+v, %v", got, err)
	}
}

func contractDiscardMove(t *testing.T, s editorialStore) {
	a := mkFolder(t, s, folderA, nil)
	b := mkFolder(t, s, folderB, nil)
	d := pageIn(t, s, &a.ID, songOne, true)
	edSave(t, s, d.ID, DraftInput{Folder: &Placement{ID: &b.ID}, Title: strp("New")})
	got, err := s.Discard(ctxEd, tenantE, d.ID, nil)
	if err != nil || got.Status != StatusPublished || got.Title != d.Title {
		t.Errorf("discard = %+v, %v", got, err)
	}
	wantAddress(t, s, d.ID, partA+"/"+songOne, "", &a.ID)
}

func contractDiscardRenamed(t *testing.T, s editorialStore) {
	a := mkFolder(t, s, folderA, nil)
	d := pageIn(t, s, &a.ID, songOne, true)
	if _, err := s.RenameFolder(ctxEd, tenantE, a.ID, folderB); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Discard(ctxEd, tenantE, d.ID, nil); !errors.Is(err, ErrNothingToDiscard) {
		t.Errorf("discard of the folder's address alone: %v", err)
	}
	edSave(t, s, d.ID, DraftInput{Title: strp("New"), Body: body(`{"h":"b"}`)})
	got, err := s.Discard(ctxEd, tenantE, d.ID, nil)
	if err != nil || got.Title != d.Title || !jsonEqual(got.Body, d.Body) || got.Status != StatusChanged {
		t.Errorf("discard = %+v, %v", got, err)
	}
	wantAddress(t, s, d.ID, partB+"/"+songOne, partA+"/"+songOne, &a.ID)
}

// wantMoved checks where an old address leads; "" is nowhere.
func wantMoved(t *testing.T, s editorialStore, from, to string) {
	t.Helper()
	got, err := s.MovedTo(ctxEd, tenantE, "page", from)
	if got != to || (to == "") != errors.Is(err, ErrNotFound) {
		t.Errorf("%s leads to %q, %v; want %q", from, got, err, to)
	}
}

func contractOldAddress(t *testing.T, s editorialStore) {
	a := mkFolder(t, s, folderA, nil)
	b := mkFolder(t, s, folderB, nil)
	d := pageIn(t, s, &a.ID, songOne, true)
	first, second, third := partA+"/"+songOne, partB+"/"+songOne, songOne
	edSave(t, s, d.ID, DraftInput{Folder: &Placement{ID: &b.ID}})
	wantMoved(t, s, first, "")
	edPublish(t, s, d.ID)
	wantMoved(t, s, first, second)
	edSave(t, s, d.ID, DraftInput{Folder: &Placement{}})
	wantMoved(t, s, first, second) // a draft leads nobody anywhere
	edPublish(t, s, d.ID)
	wantMoved(t, s, first, third)
	wantMoved(t, s, second, third)
	// Back where it began: no circle.
	edSave(t, s, d.ID, DraftInput{Folder: &Placement{ID: &a.ID}})
	edPublish(t, s, d.ID)
	wantMoved(t, s, first, "")
	wantMoved(t, s, second, first)
	wantMoved(t, s, third, first)
	if _, err := s.MovedTo(ctxEd, tenantE, "post", second); !errors.Is(err, ErrNotFound) {
		t.Errorf("another type's page: %v", err)
	}
	if _, err := s.MovedTo(ctxEd, tenantF, "page", second); !errors.Is(err, ErrNotFound) {
		t.Errorf("another project's page: %v", err)
	}
	// The API's publish keeps it too, and one that changes no address makes none.
	edSave(t, s, d.ID, DraftInput{Slug: strp(songTwo)})
	if _, err := s.Publish(ctxEd, tenantE, d.ID); err != nil {
		t.Fatal(err)
	}
	wantMoved(t, s, first, songTwo)
	if _, err := s.Publish(ctxEd, tenantE, d.ID); err != nil {
		t.Fatal(err)
	}
	wantMoved(t, s, songTwo, "")
}

func contractOldAddressGone(t *testing.T, s editorialStore) {
	d := pageIn(t, s, nil, songOne, true)
	edSave(t, s, d.ID, DraftInput{Slug: strp(songTwo)})
	edPublish(t, s, d.ID)
	if _, err := s.UnpublishDraft(ctxEd, tenantE, d.ID, nil); err != nil {
		t.Fatal(err)
	}
	wantMoved(t, s, songOne, "")
	edPublish(t, s, d.ID)
	wantMoved(t, s, songOne, songTwo)
	if _, err := s.SoftDelete(ctxEd, tenantE, d.ID); err != nil {
		t.Fatal(err)
	}
	wantMoved(t, s, songOne, "")
	if err := s.Purge(ctxEd, tenantE, d.ID); err != nil {
		t.Fatal(err)
	}
	wantMoved(t, s, songOne, "")
}

func contractAddressTakenOver(t *testing.T, s editorialStore) {
	d := pageIn(t, s, nil, songOne, true)
	edSave(t, s, d.ID, DraftInput{Slug: strp(songTwo)})
	edPublish(t, s, d.ID)
	next := pageIn(t, s, nil, songOne, true)
	if live, err := s.GetPublished(ctxEd, tenantE, "page", songOne); err != nil || live.ID != next.ID {
		t.Errorf("the page at the address does not answer: %v", err)
	}
	// It is the last page that had the address, so the address follows it.
	edSave(t, s, next.ID, DraftInput{Slug: strp(partA)})
	edPublish(t, s, next.ID)
	wantMoved(t, s, songOne, partA)
}

func contractSchedulePublishesMove(t *testing.T, s editorialStore) {
	a := mkFolder(t, s, folderA, nil)
	d := pageIn(t, s, &a.ID, songOne, true)
	if _, err := s.SetSchedule(ctxEd, tenantE, d.ID, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RenameFolder(ctxEd, tenantE, a.ID, folderB); err != nil {
		t.Fatal(err)
	}
	if run, err := s.RunDueSchedules(ctxEd, time.Now().Add(2*time.Hour), nil); err != nil || run.Published != 1 {
		t.Fatalf("run = %+v, %v", run, err)
	}
	wantAddress(t, s, d.ID, partB+"/"+songOne, "", &a.ID)
	wantMoved(t, s, partA+"/"+songOne, partB+"/"+songOne)
}

func contractFolderIsolation(t *testing.T, s editorialStore) {
	theirs, err := s.CreateFolder(ctxEd, tenantF, folderA, nil)
	if err != nil {
		t.Fatal(err)
	}
	d := pageIn(t, s, nil, songOne, false)
	for what, err := range map[string]error{
		"create in it": second(s.Create(ctxEd, tenantE, CreateInput{Type: "page", Slug: songTwo, FolderID: &theirs.ID, Title: "T"})),
		"move to it":   second(s.SaveDraft(ctxEd, tenantE, d.ID, DraftInput{Folder: &Placement{ID: &theirs.ID}})),
		"folder in it": second(s.CreateFolder(ctxEd, tenantE, folderB, &theirs.ID)),
		"rename it":    second(s.RenameFolder(ctxEd, tenantE, theirs.ID, folderB)),
		"delete it":    s.DeleteFolder(ctxEd, tenantE, theirs.ID),
	} {
		if !errors.Is(err, ErrFolderNotFound) {
			t.Errorf("%s: %v", what, err)
		}
	}
	if err := second(s.Create(ctxEd, tenantE, CreateInput{Type: "page", Slug: partA + "/" + songTwo, Title: "T"})); !errors.As(err, new(*NoFolderError)) {
		t.Errorf("its address: %v", err)
	}
	if fs, err := s.Folders(ctxEd, tenantE); err != nil || len(fs) != 0 {
		t.Errorf("listed: %+v, %v", fs, err)
	}
	// The same address is free in this project.
	mkFolder(t, s, folderA, nil)
}

func second[T any](_ T, err error) error { return err }
