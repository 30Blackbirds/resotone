package media

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestNormalizeSearchIgnoresCaseAndAccents(t *testing.T) {
	for in, want := range map[string]string{
		"Café":            "cafe",
		"ØRESUND  Bridge": "oresund bridge",
		"Æblegrød":        "aeblegrod",
		"  Straße ":       "strasse",
		"Ångström":        "angstrom",
	} {
		if got := NormalizeSearch(in); got != want {
			t.Errorf("NormalizeSearch(%q) = %q, want %q", in, got, want)
		}
	}
	text := SearchText(Asset{Filename: "stage.jpg", Alt: musician.Name + " on Stage", Tags: []string{nordicTag}})
	name := strings.ToLower(musician.Name)
	for q, want := range map[string]bool{
		"stage": true, name + " stage": true, nordicTag: true, strings.ToUpper(nordicTag): true,
		"zzzz": false, name + " zzzz": false,
	} {
		if got := MatchesQuery(text, NormalizeSearch(q)); got != want {
			t.Errorf("MatchesQuery(%q) = %v, want %v", q, got, want)
		}
	}
}

func TestKindFilter(t *testing.T) {
	for mime, want := range map[string]KindFilter{
		"image/png": FilterImage, "video/mp4": FilterVideo, "audio/mpeg": FilterAudio,
		"application/pdf": FilterDocument, "application/zip": FilterDocument,
	} {
		if got := KindOf(mime); got != want {
			t.Errorf("KindOf(%s) = %s, want %s", mime, got, want)
		}
	}
	for _, ok := range []string{"", "image", "document", "video", "audio", "image,video"} {
		if _, err := ParseKindFilter(ok); err != nil {
			t.Errorf("ParseKindFilter(%q): %v", ok, err)
		}
	}
	for _, bad := range []string{"photos", "image,", "image,photos"} {
		if _, err := ParseKindFilter(bad); !errors.Is(err, ErrInvalid) {
			t.Errorf("ParseKindFilter(%s) = %v, want ErrInvalid", bad, err)
		}
	}
}

func TestCleanNameAndTags(t *testing.T) {
	if got, err := CleanName("  Press ", 80, "x"); err != nil || got != "Press" {
		t.Errorf("CleanName trims: %q %v", got, err)
	}
	for _, bad := range []string{"", "   ", strings.Repeat("a", 81), "a\x00b"} {
		if _, err := CleanName(bad, 80, "x"); !errors.Is(err, ErrInvalid) {
			t.Errorf("CleanName(%q) = %v, want ErrInvalid", bad, err)
		}
	}
	tags, err := CleanTags([]string{" press ", "Press", "", "live", "Summer 2027", "Sø & Fjord!", "Ål Café", "--x", "!!"})
	if err != nil || strings.Join(tags, ",") != "press,live,summer-2027,soe-fjord,aal-cafe,x" {
		t.Errorf("CleanTags = %v %v, want the shared tag shape, order kept, duplicates dropped", tags, err)
	}
	many := make([]string, MaxTags+1)
	for i := range many {
		many[i] = "t" + strings.Repeat("x", i)
	}
	if _, err := CleanTags(many); !errors.Is(err, ErrInvalid) {
		t.Errorf("too many tags: %v", err)
	}
	if _, err := CleanTags([]string{strings.Repeat("x", MaxTagLen+1)}); !errors.Is(err, ErrInvalid) {
		t.Errorf("too long tag: %v", err)
	}
}

func ptr[T any](v T) *T { return &v }

func TestCleanPatch(t *testing.T) {
	img := Asset{Kind: KindImage}
	p, err := CleanPatch(img, Patch{
		Filename: ptr(" a.jpg "), Alt: ptr(" " + subjectPerson.Name + " "), Copyright: ptr(" Photo: M "),
		Tags: ptr([]string{"a", "A"}), FocusSet: true, Focus: &Focus{X: 0.5, Y: 1},
	})
	if err != nil || *p.Filename != "a.jpg" || *p.Alt != subjectPerson.Name || *p.Copyright != "Photo: M" || len(*p.Tags) != 1 {
		t.Fatalf("CleanPatch = %+v, %v", p, err)
	}
	for name, bad := range map[string]Patch{
		"empty name":     {Filename: ptr(" ")},
		"long alt":       {Alt: ptr(strings.Repeat("a", MaxAltLen+1))},
		"control alt":    {Alt: ptr("a\x01")},
		"long copyright": {Copyright: ptr(strings.Repeat("a", MaxCopyrightLen+1))},
		"bad tags":       {Tags: ptr([]string{strings.Repeat("x", MaxTagLen+1)})},
		"focus x > 1":    {FocusSet: true, Focus: &Focus{X: 1.1}},
		"focus y < 0":    {FocusSet: true, Focus: &Focus{Y: -0.1}},
	} {
		if _, err := CleanPatch(img, bad); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v, want ErrInvalid", name, err)
		}
	}
	if _, err := CleanPatch(Asset{Kind: KindFile}, Patch{FocusSet: true, Focus: &Focus{}}); !errors.Is(err, ErrInvalid) {
		t.Errorf("focus on a PDF: %v, want ErrInvalid", err)
	}
	if _, err := CleanPatch(Asset{Kind: KindFile}, Patch{FocusSet: true}); err != nil {
		t.Errorf("clearing focus on a PDF is harmless: %v", err)
	}
	if _, err := CleanPatch(img, Patch{Alt: ptr("line one\nline two")}); err != nil {
		t.Errorf("a newline in alt text is allowed: %v", err)
	}
}

func newLibrary(t *testing.T) (*Service, *MemoryStore, *MemoryBackend) {
	t.Helper()
	store, backend := NewMemoryStore(), NewMemoryBackend()
	return NewService(store, backend, NewURLBuilder("https://cdn.test")), store, backend
}

func mustAdd(t *testing.T, svc *Service, tenant uuid.UUID, name string, data []byte, folder *uuid.UUID) Asset {
	t.Helper()
	a, err := svc.Add(context.Background(), tenant, UploadInput{Filename: name, Data: data, Folder: folder})
	if err != nil {
		t.Fatalf("Add(%s): %v", name, err)
	}
	return a
}

var pdfBytes = []byte("%PDF-1.4\n%fake but sniffable\n")

func TestLibraryFiltersCombine(t *testing.T) {
	ctx := context.Background()
	svc, store, _ := newLibrary(t)
	tick := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	store.now = func() time.Time { tick = tick.Add(time.Second); return tick }
	press, err := svc.CreateFolder(ctx, tenantA, "Press")
	if err != nil {
		t.Fatal(err)
	}
	stage := mustAdd(t, svc, tenantA, "stage.png", pngBytes(t, 4, 4), &press.ID)
	if _, err := svc.Update(ctx, tenantA, stage.ID, Patch{Alt: ptr(subjectPerson.Name + " on stage")}); err != nil {
		t.Fatal(err)
	}
	mustAdd(t, svc, tenantA, "cover.png", pngBytes(t, 4, 4), nil)
	mustAdd(t, svc, tenantA, "rider.pdf", pdfBytes, &press.ID)
	mustAdd(t, svc, tenantB, "other.png", pngBytes(t, 4, 4), nil)

	count := func(f ListFilter) int {
		t.Helper()
		p, err := svc.List(ctx, tenantA, f)
		if err != nil {
			t.Fatal(err)
		}
		if p.Total != len(p.Assets) {
			t.Fatalf("total %d but %d assets without a limit", p.Total, len(p.Assets))
		}
		return p.Total
	}
	for name, c := range map[string]struct {
		f    ListFilter
		want int
	}{
		"all":                  {ListFilter{}, 3},
		"images":               {ListFilter{Kinds: []KindFilter{FilterImage}}, 2},
		"documents":            {ListFilter{Kinds: []KindFilter{FilterDocument}}, 1},
		"audio":                {ListFilter{Kinds: []KindFilter{FilterAudio}}, 0},
		"folder":               {ListFilter{Folder: &press.ID}, 2},
		"folder images":        {ListFilter{Folder: &press.ID, Kinds: []KindFilter{FilterImage}}, 1},
		"search alt":           {ListFilter{Query: "STAGE"}, 1},
		"search name + folder": {ListFilter{Query: "cover", Folder: &press.ID}, 0},
		"unused (no finder)":   {ListFilter{Unused: true}, 3},
	} {
		if got := count(c.f); got != c.want {
			t.Errorf("%s: %d, want %d", name, got, c.want)
		}
	}
}

func TestLibraryPagesWithCursor(t *testing.T) {
	ctx := context.Background()
	svc, store, _ := newLibrary(t)
	tick := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	store.now = func() time.Time { tick = tick.Add(time.Second); return tick }
	for i := range 5 {
		mustAdd(t, svc, tenantA, "f"+string(rune('a'+i))+".png", pngBytes(t, 2, 2), nil)
	}
	var seen []uuid.UUID
	f := ListFilter{Limit: 2}
	for pages := 0; ; pages++ {
		p, err := svc.List(ctx, tenantA, f)
		if err != nil || p.Total != 5 {
			t.Fatalf("page %d: total %d, %v", pages, p.Total, err)
		}
		for _, a := range p.Assets {
			seen = append(seen, a.ID)
		}
		if p.Next == nil {
			break
		}
		f.After = p.Next
		if pages > 5 {
			t.Fatal("the cursor does not advance")
		}
	}
	if len(seen) != 5 {
		t.Fatalf("paged through %d files, want 5", len(seen))
	}
	dup := map[uuid.UUID]bool{}
	for _, id := range seen {
		if dup[id] {
			t.Fatalf("file %s on two pages", id)
		}
		dup[id] = true
	}
}

func TestFolders(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := newLibrary(t)
	press, err := svc.CreateFolder(ctx, tenantA, " Press ")
	if err != nil || press.Name != "Press" {
		t.Fatalf("CreateFolder = %+v, %v", press, err)
	}
	if _, err := svc.CreateFolder(ctx, tenantA, "press"); !errors.Is(err, ErrFolderNameTaken) {
		t.Errorf("same name, other case: %v, want ErrFolderNameTaken", err)
	}
	if _, err := svc.CreateFolder(ctx, tenantB, "Press"); err != nil {
		t.Errorf("another project may use the name: %v", err)
	}
	if _, err := svc.CreateFolder(ctx, tenantA, ""); !errors.Is(err, ErrInvalid) {
		t.Errorf("empty name: %v", err)
	}
	covers, _ := svc.CreateFolder(ctx, tenantA, "Covers")
	if _, err := svc.RenameFolder(ctx, tenantA, covers.ID, "PRESS"); !errors.Is(err, ErrFolderNameTaken) {
		t.Errorf("rename onto a taken name: %v", err)
	}
	if _, err := svc.RenameFolder(ctx, tenantB, covers.ID, "Mine"); !errors.Is(err, ErrFolderNotFound) {
		t.Errorf("rename across projects: %v", err)
	}
	if _, err := svc.RenameFolder(ctx, tenantA, covers.ID, " "); !errors.Is(err, ErrInvalid) {
		t.Errorf("rename to blank: %v", err)
	}

	a := mustAdd(t, svc, tenantA, "a.png", pngBytes(t, 2, 2), &press.ID)
	gone := mustAdd(t, svc, tenantA, "gone.png", pngBytes(t, 2, 2), &press.ID)
	if _, err := svc.Delete(ctx, tenantA, gone.ID); err != nil {
		t.Fatal(err)
	}
	fs, _ := svc.Folders(ctx, tenantA)
	if len(fs) != 2 || fs[0].Name != "Covers" || fs[1].Count != 1 {
		t.Fatalf("Folders = %+v, want Covers then Press with 1 live file", fs)
	}
	renamed, err := svc.RenameFolder(ctx, tenantA, press.ID, "Presse")
	if err != nil || renamed.Count != 1 {
		t.Fatalf("rename = %+v, %v", renamed, err)
	}
	if got, _ := svc.Get(ctx, tenantA, a.ID); got.StorageKey != a.StorageKey {
		t.Error("renaming a folder changed a file's key")
	}

	var notEmpty *FolderNotEmptyError
	if err := svc.DeleteFolder(ctx, tenantA, press.ID); !errors.As(err, &notEmpty) || notEmpty.Count != 1 {
		t.Fatalf("delete a non-empty folder = %v, want FolderNotEmptyError{1}", err)
	}
	if _, err := svc.Update(ctx, tenantA, a.ID, Patch{FolderSet: true}); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteFolder(ctx, tenantA, press.ID); err != nil {
		t.Fatalf("delete an empty folder: %v", err)
	}
	if back, err := svc.Restore(ctx, tenantA, gone.ID); err != nil || back.FolderID != nil {
		t.Errorf("a binned file of a deleted folder comes back at the top level: %+v %v", back.FolderID, err)
	}
	if err := svc.DeleteFolder(ctx, tenantA, press.ID); !errors.Is(err, ErrFolderNotFound) {
		t.Errorf("delete twice: %v", err)
	}
}

func TestMoveAndUploadIntoMissingFolder(t *testing.T) {
	ctx := context.Background()
	svc, _, backend := newLibrary(t)
	ghost := uuid.New()
	if _, err := svc.Add(ctx, tenantA, UploadInput{Filename: "a.png", Data: pngBytes(t, 2, 2), Folder: &ghost}); !errors.Is(err, ErrFolderNotFound) {
		t.Errorf("upload into a missing folder: %v", err)
	}
	if len(backend.objects) != 0 {
		t.Error("bytes were stored for an upload that was refused")
	}
	other, _ := svc.CreateFolder(ctx, tenantB, "B's")
	a := mustAdd(t, svc, tenantA, "a.png", pngBytes(t, 2, 2), nil)
	if _, err := svc.Update(ctx, tenantA, a.ID, Patch{FolderSet: true, Folder: &other.ID}); !errors.Is(err, ErrFolderNotFound) {
		t.Errorf("move into another project's folder: %v", err)
	}
}

func TestUpdateKeepsURLAndSavesDetails(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := newLibrary(t)
	a := mustAdd(t, svc, tenantA, "stage.png", pngBytes(t, 8, 8), nil)
	got, err := svc.Update(ctx, tenantA, a.ID, Patch{
		Filename: ptr("Stage, night"), Alt: ptr(subjectPerson.Name + " on stage"), Copyright: ptr("Photo: " + photographerPerson.Name),
		Tags: ptr([]string{genreTag}), FocusSet: true, Focus: &Focus{X: 0.25, Y: 0.75},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.StorageKey != a.StorageKey || svc.URL(got, Transform{}) != svc.URL(a, Transform{}) {
		t.Error("a rename changed the URL")
	}
	if got.Filename != "Stage, night" || got.Alt != subjectPerson.Name+" on stage" || got.Copyright != "Photo: "+photographerPerson.Name ||
		got.Focus == nil || got.Focus.X != 0.25 || len(got.Tags) != 1 {
		t.Errorf("details = %+v", got)
	}
	cleared, err := svc.Update(ctx, tenantA, a.ID, Patch{FocusSet: true})
	if err != nil || cleared.Focus != nil || cleared.Alt != subjectPerson.Name+" on stage" {
		t.Errorf("clearing focus = %+v, %v (other fields must stay)", cleared, err)
	}
	if _, err := svc.Update(ctx, tenantB, a.ID, Patch{Alt: ptr("x")}); !errors.Is(err, ErrNotFound) {
		t.Errorf("update across projects: %v", err)
	}
	if _, err := svc.Update(ctx, tenantA, a.ID, Patch{Alt: ptr(strings.Repeat("a", MaxAltLen+1))}); !errors.Is(err, ErrInvalid) {
		t.Errorf("too long alt: %v", err)
	}
}

func TestRulesRefuseBeforeStoring(t *testing.T) {
	ctx := context.Background()
	store, backend := NewMemoryStore(), NewMemoryBackend()
	svc := NewService(store, backend, NewURLBuilder("https://cdn.test"),
		WithRules(StaticRules{MaxBytes: 100, AllowedTypes: []string{"image/png"}}))
	var tooLarge *TooLargeError
	if _, err := svc.Add(ctx, tenantA, UploadInput{Filename: "big.png", Data: pngBytes(t, 64, 64)}); !errors.As(err, &tooLarge) || tooLarge.Max != 100 {
		t.Errorf("over the project's largest file: %v", err)
	}
	if _, err := svc.Add(ctx, tenantA, UploadInput{Filename: "rider.png", Data: pdfBytes}); !errors.Is(err, ErrUnsupportedType) {
		t.Errorf("a PDF named .png in a PNG-only project: %v", err)
	}
	if len(backend.objects) != 0 {
		t.Error("a refused file reached storage")
	}
	r, _ := svc.Rules(ctx, tenantA)
	r.AllowedTypes[0] = "mutated"
	if again, _ := svc.Rules(ctx, tenantA); again.AllowedTypes[0] != "image/png" {
		t.Error("a caller could change the shared rules")
	}
	if err := (Rules{AllowedTypes: []string{"image/png"}}).Check(1<<40, "image/png"); err != nil {
		t.Errorf("no MaxBytes means no size limit: %v", err)
	}
}

func TestReplaceKeepsIdentityAndDetails(t *testing.T) {
	ctx := context.Background()
	var stored []Asset
	store, backend := NewMemoryStore(), NewMemoryBackend()
	svc := NewService(store, backend, NewURLBuilder("https://cdn.test"), WithStoredHook(func(a Asset) { stored = append(stored, a) }))
	folder, _ := svc.CreateFolder(ctx, tenantA, "Press")
	a := mustAdd(t, svc, tenantA, "stage.png", pngBytes(t, 4, 4), &folder.ID)
	if _, err := svc.Update(ctx, tenantA, a.ID, Patch{Alt: ptr(subjectPerson.Name), FocusSet: true, Focus: &Focus{X: 0.1, Y: 0.2}}); err != nil {
		t.Fatal(err)
	}
	got, err := svc.Replace(ctx, tenantA, a.ID, "stage-v2.png", pngBytes(t, 10, 6))
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != a.ID || got.Alt != subjectPerson.Name || got.Focus == nil || got.FolderID == nil || *got.FolderID != folder.ID ||
		got.Filename != "stage.png" {
		t.Errorf("replace lost details: %+v", got)
	}
	if got.StorageKey == a.StorageKey || *got.Width != 10 || *got.Height != 6 {
		t.Errorf("replace did not point at the new bytes: %+v", got)
	}
	if _, ok := backend.Get(a.StorageKey); ok {
		t.Error("the old bytes are still stored")
	}
	if _, ok := backend.Get(got.StorageKey); !ok {
		t.Error("the new bytes are not stored")
	}
	if len(stored) != 2 || stored[1].StorageKey != got.StorageKey {
		t.Errorf("stored hook saw %d assets, want upload and replace", len(stored))
	}
	if _, err := svc.Replace(ctx, tenantA, a.ID, "rider.pdf", pdfBytes); !errors.Is(err, ErrKindMismatch) {
		t.Errorf("a PDF replacing an image: %v", err)
	}
	if _, err := svc.Replace(ctx, tenantA, a.ID, "x", []byte("<html>")); !errors.Is(err, ErrUnsupportedType) {
		t.Errorf("markup replacing an image: %v", err)
	}
	if _, err := svc.Replace(ctx, tenantB, a.ID, "x.png", pngBytes(t, 2, 2)); !errors.Is(err, ErrNotFound) {
		t.Errorf("replace across projects: %v", err)
	}
}

// usageDocs is an in-memory DocumentSource.
func usageDocs(docs ...DocumentRef) DocumentLister {
	return func(_ context.Context, tenant uuid.UUID) ([]DocumentRef, error) {
		if tenant != tenantA {
			return nil, nil
		}
		return docs, nil
	}
}

func TestUsageAndDelete(t *testing.T) {
	ctx := context.Background()
	store, backend := NewMemoryStore(), NewMemoryBackend()
	var docs []DocumentRef
	source := DocumentLister(func(ctx context.Context, tenant uuid.UUID) ([]DocumentRef, error) {
		return usageDocs(docs...)(ctx, tenant)
	})
	usage := DocumentUsage{Docs: source}
	store.SetUsage(usage)
	svc := NewService(store, backend, NewURLBuilder("https://cdn.test"), WithUsage(usage))

	used := mustAdd(t, svc, tenantA, "stage.png", pngBytes(t, 2, 2), nil)
	drafted := mustAdd(t, svc, tenantA, "poster.png", pngBytes(t, 2, 2), nil)
	free := mustAdd(t, svc, tenantA, "old.png", pngBytes(t, 2, 2), nil)
	id := used.ID.String()
	docs = []DocumentRef{
		{ID: uuid.New(), Title: "Night Songs", Type: "page", Bodies: []json.RawMessage{json.RawMessage(`{"cover":{"asset":"` + id + `","alt":""}}`)}},
		{ID: uuid.New(), Title: "Home", Type: "page", Bodies: []json.RawMessage{json.RawMessage(`{"hero":{"image":"` + id + `"},"blocks":[{"image":"` + id + `"}]}`)}},
		{ID: uuid.New(), Title: "Tour", Type: "page", Bodies: []json.RawMessage{
			json.RawMessage(`{"cover":"` + id + `"}`), json.RawMessage(`{"cover":"` + id + `","poster":"` + drafted.ID.String() + `"}`),
		}},
		{ID: uuid.New(), Title: "Mentions", Type: "page", Bodies: []json.RawMessage{json.RawMessage(`{"text":"see ` + id + ` for details"}`)}},
	}

	uses, err := svc.Uses(ctx, tenantA, used.ID)
	if err != nil || len(uses) != 3 || uses[0].Title != "Home" || strings.Join(uses[0].Fields, ",") != "blocks.image,hero.image" ||
		strings.Join(uses[1].Fields, ",") != "cover" || strings.Join(uses[2].Fields, ",") != "cover" {
		t.Fatalf("Uses = %+v, %v; want Home (blocks.image, hero.image), Night Songs (cover) and Tour (cover) once; a mention in text is no use", uses, err)
	}
	if u, err := svc.Uses(ctx, tenantA, drafted.ID); err != nil || len(u) != 1 || strings.Join(u[0].Fields, ",") != "poster" {
		t.Errorf("Uses of a file in unpublished changes = %+v, %v; want Tour (poster)", u, err)
	}
	if u, _ := svc.Uses(ctx, tenantA, free.ID); len(u) != 0 {
		t.Errorf("an unused file has %d uses", len(u))
	}
	p, _ := svc.List(ctx, tenantA, ListFilter{Unused: true})
	if p.Total != 1 || p.Assets[0].ID != free.ID {
		t.Errorf("Unused lists %d files, want only old.png", p.Total)
	}

	var inUse *InUseError
	if _, err := svc.Delete(ctx, tenantA, used.ID); !errors.As(err, &inUse) || len(inUse.Uses) != 3 {
		t.Fatalf("delete a used file = %v, want InUseError with 3 uses", err)
	}
	if !strings.Contains(inUse.Error(), "3 documents") {
		t.Errorf("message %q", inUse.Error())
	}
	if _, err := svc.Get(ctx, tenantA, used.ID); err != nil {
		t.Errorf("a refused delete still removed the file: %v", err)
	}
	if _, err := svc.Delete(ctx, tenantA, free.ID); err != nil {
		t.Errorf("delete an unused file: %v", err)
	}
	if _, err := svc.Uses(ctx, tenantA, free.ID); !errors.Is(err, ErrDeleted) {
		t.Errorf("uses of a binned file: %v", err)
	}
	if u, _ := (DocumentUsage{Docs: source}).UsedIDs(ctx, tenantA, nil); len(u) != 0 {
		t.Error("UsedIDs of nothing")
	}
}

type brokenSource struct{}

func (brokenSource) Candidates(context.Context, uuid.UUID, []uuid.UUID) ([]DocumentRef, error) {
	return nil, errors.New("down")
}

func TestUsageFailuresSurface(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	usage := DocumentUsage{Docs: brokenSource{}}
	store.SetUsage(usage)
	svc := NewService(store, NewMemoryBackend(), NewURLBuilder("https://cdn.test"), WithUsage(usage))
	a := mustAdd(t, svc, tenantA, "a.png", pngBytes(t, 2, 2), nil)
	if _, err := svc.Delete(ctx, tenantA, a.ID); err == nil {
		t.Error("a delete went ahead without knowing whether the file is used")
	}
	if _, err := svc.List(ctx, tenantA, ListFilter{Unused: true}); err == nil {
		t.Error("Unused answered without the documents")
	}
	if _, err := usage.UsedIDs(ctx, tenantA, []uuid.UUID{a.ID}); err == nil {
		t.Error("UsedIDs hid the failure")
	}
	failing := DocumentLister(func(context.Context, uuid.UUID) ([]DocumentRef, error) { return nil, errors.New("x") })
	if _, err := failing.Candidates(ctx, tenantA, []uuid.UUID{a.ID}); err == nil {
		t.Error("DocumentLister hid the failure")
	}
}

func TestFieldPaths(t *testing.T) {
	id := "6b3f"
	body := json.RawMessage(`{"asset":"6b3f","gallery":["x","6b3f"],"a":{"b":{"asset":"6b3f"}}}`)
	if got := strings.Join(FieldPaths(body, id), ","); got != "a.b,asset,gallery" {
		t.Errorf("FieldPaths = %s", got)
	}
	if FieldPaths(json.RawMessage(`not json`), id) != nil {
		t.Error("a broken body has paths")
	}
}

func TestOpenOriginal(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := newLibrary(t)
	data := pngBytes(t, 3, 3)
	a := mustAdd(t, svc, tenantA, "stage.png", data, nil)
	got, f, err := svc.Open(ctx, tenantA, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	b, _ := io.ReadAll(f)
	if got.ID != a.ID || string(b) != string(data) {
		t.Error("Open returned other bytes")
	}
	if _, _, err := svc.Open(ctx, tenantB, a.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("open across projects: %v", err)
	}
	bunny := NewService(NewMemoryStore(), failingBackend{}, NewURLBuilder("https://cdn.test"))
	if _, _, err := bunny.Open(ctx, tenantA, uuid.New()); !errors.Is(err, ErrNotFound) {
		t.Errorf("open unknown: %v", err)
	}
}

func TestOpenWithoutByteServer(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	a, _ := store.Create(ctx, tenantA, Asset{Kind: KindFile, StorageKey: "k"})
	svc := NewService(store, failingBackend{}, NewURLBuilder("https://cdn.test"))
	if got, _, err := svc.Open(ctx, tenantA, a.ID); !errors.Is(err, ErrNotServable) || got.ID != a.ID {
		t.Errorf("Open on a put-only backend = %v, want ErrNotServable with the asset", err)
	}
	svc = NewService(store, NewMemoryBackend(), NewURLBuilder("https://cdn.test"))
	if _, _, err := svc.Open(ctx, tenantA, a.ID); err == nil {
		t.Error("Open of a key with no bytes succeeded")
	}
}

func TestPreviewURL(t *testing.T) {
	w, small := 1600, 200
	img := Asset{Kind: KindImage, Mime: "image/png", StorageKey: "t/a.png", Width: &w}
	plain := NewURLBuilder("https://cdn.test")
	hinted := NewURLBuilder("https://cdn.test", WithVariantHints())
	if got := plain.PreviewURL(img); got != "https://cdn.test/t/a.png" {
		t.Errorf("without variants = %s", got)
	}
	if got := hinted.PreviewURL(img); got != "https://cdn.test/t/a.png?w=320&fm=webp" {
		t.Errorf("with variants = %s", got)
	}
	img.Width = &small
	if got := hinted.PreviewURL(img); got != "https://cdn.test/t/a.png" {
		t.Errorf("a small image is its own preview: %s", got)
	}
	if got := hinted.PreviewURL(Asset{Kind: KindFile, Mime: "application/pdf"}); got != "" {
		t.Errorf("a PDF has a preview URL: %s", got)
	}
	// The service hands both hints on from its builder.
	img.Width = &w
	svc := NewService(NewMemoryStore(), NewMemoryBackend(), hinted)
	if svc.PreviewURL(img) != hinted.PreviewURL(img) {
		t.Error("service preview differs from its builder")
	}
	if set, ok := svc.SrcSet(img); !ok || set.WebP == "" {
		t.Errorf("service srcset = %+v, %v", set, ok)
	}
}

func TestFolderNotEmptyMessage(t *testing.T) {
	if !strings.Contains((&FolderNotEmptyError{Count: 4}).Error(), "4 files") {
		t.Error("message does not say the count")
	}
	if !strings.Contains((&TooLargeError{Max: 10}).Error(), "10 bytes") {
		t.Error("message does not say the limit")
	}
}

func TestParseFocus(t *testing.T) {
	for in, want := range map[string]*Focus{
		`{}`:                nil,
		`{"x":0.5,"y":0.5}`: {X: 0.5, Y: 0.5},
		`{"x":2,"y":0.5}`:   nil,
		`{"x":0.5}`:         nil,
		`garbage`:           nil,
	} {
		got := parseFocus([]byte(in))
		if (got == nil) != (want == nil) || (got != nil && *got != *want) {
			t.Errorf("parseFocus(%s) = %v, want %v", in, got, want)
		}
	}
	if string(focusJSON(nil)) != "{}" || string(focusJSON(&Focus{X: 1, Y: 0})) != `{"x":1,"y":0}` {
		t.Error("focusJSON")
	}
}

func TestNoFolderStore(t *testing.T) {
	ctx := context.Background()
	svc := NewService(onlyStore{NewMemoryStore()}, NewMemoryBackend(), NewURLBuilder("https://cdn.test"))
	if fs, err := svc.Folders(ctx, tenantA); err != nil || len(fs) != 0 {
		t.Errorf("Folders = %v %v", fs, err)
	}
	if _, err := svc.CreateFolder(ctx, tenantA, "x"); !errors.Is(err, ErrNoFolders) {
		t.Errorf("CreateFolder = %v", err)
	}
	if _, err := svc.RenameFolder(ctx, tenantA, uuid.New(), "x"); !errors.Is(err, ErrFolderNotFound) {
		t.Errorf("RenameFolder = %v", err)
	}
	if err := svc.DeleteFolder(ctx, tenantA, uuid.New()); !errors.Is(err, ErrFolderNotFound) {
		t.Errorf("DeleteFolder = %v", err)
	}
	if _, err := svc.RenameFolder(ctx, tenantA, uuid.New(), ""); !errors.Is(err, ErrInvalid) {
		t.Errorf("RenameFolder blank = %v", err)
	}
	a := mustAdd(t, svc, tenantA, "a.png", pngBytes(t, 2, 2), nil)
	if u, err := svc.Uses(ctx, tenantA, a.ID); err != nil || len(u) != 0 {
		t.Errorf("Uses without a finder = %v %v", u, err)
	}
}

// onlyStore hides the memory store's folder methods.
type onlyStore struct{ Store }

// storedContract is what both stores answer about the bytes in Media: those of
// the project, without the bin.
func storedContract(t *testing.T, s Store) {
	t.Helper()
	ctx, tenant := context.Background(), uuid.New()
	want := func(wantFiles int, wantBytes int64) {
		t.Helper()
		if files, bytes, err := s.Stored(ctx, tenant); err != nil || files != wantFiles || bytes != wantBytes {
			t.Errorf("stored = %d files, %d bytes, %v; want %d and %d", files, bytes, err, wantFiles, wantBytes)
		}
	}
	add := func(project uuid.UUID, size int64) uuid.UUID {
		t.Helper()
		a, err := s.Create(ctx, project, Asset{Kind: KindFile, StorageKey: project.String() + "/" + uuid.NewString(), Filename: "rider.pdf", Mime: "application/pdf", SizeBytes: size})
		if err != nil {
			t.Fatal(err)
		}
		return a.ID
	}
	want(0, 0)
	first := add(tenant, 3<<30)
	add(tenant, 5)
	add(uuid.New(), 100)
	want(2, 3<<30+5)
	if _, err := s.SoftDelete(ctx, tenant, first); err != nil {
		t.Fatal(err)
	}
	want(1, 5)
}

func TestStoredInMemory(t *testing.T) { storedContract(t, NewMemoryStore()) }

func TestKeyProject(t *testing.T) {
	project := uuid.New()
	for key, want := range map[string]uuid.UUID{project.String() + "/x.png": project, "t/x.png": uuid.Nil, "": uuid.Nil} {
		if got := KeyProject(key); got != want {
			t.Errorf("KeyProject(%q) = %v", key, got)
		}
	}
}
