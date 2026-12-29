package components

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/testfake"
)

func file(name string, several bool) schema.Field {
	return schema.Field{Name: name, Type: schema.TypeAsset, Multiple: several}
}

// saveFields saves c with the given fields, as an API caller does.
func (f *fixture) saveFields(id uuid.UUID, in ...FieldInput) error {
	f.t.Helper()
	_, err := f.svc.Save(f.ctx, f.project, id, SaveInput{Version: f.get(id).Version, Fields: in})
	return err
}

// draftOf is the body the editor sees.
func (f *fixture) draftOf(id uuid.UUID) json.RawMessage {
	f.t.Helper()
	d, err := f.docs.Draft(f.ctx, f.project, id)
	if err != nil {
		f.t.Fatal(err)
	}
	return d.Body
}

func (f *fixture) edit(id uuid.UUID, body string) {
	f.t.Helper()
	raw := json.RawMessage(body)
	if _, err := f.docs.SaveDraft(f.ctx, f.project, id, content.DraftInput{Body: &raw}); err != nil {
		f.t.Fatal(err)
	}
}

func dropped(t *testing.T, err error) Dropped {
	t.Helper()
	var ce *ConfirmError
	if !errors.As(err, &ce) {
		t.Fatalf("err = %v, want *ConfirmError", err)
	}
	return *ce.Preview.Dropped
}

// US-R228 AC-7: every place a value can be gets a list with the file it had
// first, and nothing has to be confirmed.
func TestSwitchToSeveralKeepsTheFileFirst(t *testing.T) {
	f := newFixture(t)
	album := f.put("album", schema.KindContentType, file("cover", false), schema.Field{Name: "sections", Type: schema.TypeBlocks, Allow: []string{"stage"}})
	stage := f.put("stage", schema.KindNestable, file("picture", false), schema.Field{Name: "inner", Type: schema.TypeBlocks, Allow: []string{"stage"}})
	site := f.put("site", schema.KindGlobal, file("logo", false))
	name := testfake.Album(0).Title

	live := f.published("album", "live", `{"cover":{"asset":"a","alt":{"en":"`+name+`"}}}`)
	f.edit(live.ID, `{"cover":"b"}`)
	empty := f.doc("album", "empty", `{"sections":[]}`)
	nested := f.doc("album", "nested", `{"sections":[{"_type":"stage","picture":"a","inner":[{"_type":"stage","picture":"b"}]}]}`)
	global := f.doc("site", "site", `{"logo":"a"}`)
	binned := f.doc("album", "binned", `{"cover":"a"}`)
	if _, err := f.docs.SoftDelete(f.ctx, f.project, binned.ID); err != nil {
		t.Fatal(err)
	}

	sections := FieldInput{Field: schema.Field{Name: "sections", Type: schema.TypeBlocks, Allow: []string{"stage"}}}
	inner := FieldInput{Field: schema.Field{Name: "inner", Type: schema.TypeBlocks, Allow: []string{"stage"}}}
	for id, in := range map[uuid.UUID][]FieldInput{
		album.ID: {{Field: file("cover", true)}, sections},
		stage.ID: {{Field: file("picture", true)}, inner},
		site.ID:  {{Field: file("logo", true)}},
	} {
		if err := f.saveFields(id, in...); err != nil {
			t.Fatalf("Save: %v", err)
		}
	}

	assertJSON(t, "published", f.document(live.ID).Body, `{"cover":[{"asset":"a","alt":{"en":"`+name+`"}}]}`)
	assertJSON(t, "draft", f.draftOf(live.ID), `{"cover":["b"]}`)
	assertJSON(t, "empty", f.document(empty.ID).Body, `{"sections":[]}`)
	assertJSON(t, "nested", f.document(nested.ID).Body, `{"sections":[{"_type":"stage","picture":["a"],"inner":[{"_type":"stage","picture":["b"]}]}]}`)
	assertJSON(t, "global", f.document(global.ID).Body, `{"logo":["a"]}`)
	if d := f.document(empty.ID); d.Status != content.StatusDraft {
		t.Errorf("a draft became %s", d.Status)
	}
	restored, err := f.docs.Restore(f.ctx, f.project, binned.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	assertJSON(t, "from the bin", restored.Body, `{"cover":["a"]}`)
}

// US-R228 AC-7: a switch to one file is refused with what would go, changes
// nothing, and goes through when the save names exactly that.
func TestSwitchToOneAsksFirst(t *testing.T) {
	f := newFixture(t)
	album := f.put("album", schema.KindContentType, file("covers", true))
	d := f.published("album", "b-side", `{"covers":["a","b","c"]}`)
	f.edit(d.ID, `{"covers":["b","a"]}`)
	f.doc("album", "single", `{"covers":["a"]}`)
	binned := f.doc("album", "a-side", `{"covers":["c","a"]}`)
	if _, err := f.docs.SoftDelete(f.ctx, f.project, binned.ID); err != nil {
		t.Fatal(err)
	}
	one := FieldInput{Field: file("covers", false)}

	got := dropped(t, f.saveFields(album.ID, one))
	if got.Files != 4 || got.Documents != 2 || len(got.First) != 3 || got.Confirm == "" {
		t.Fatalf("report = %+v, want 4 files of 2 documents in 3 places", got)
	}
	if first := got.First[0]; first.DocumentID != d.ID || !first.Published || first.Path != "covers" || first.Kept[0].ID != "a" || first.Lost[0].ID != "b" {
		t.Errorf("first place = %+v, want the one that is live", first)
	}
	if second := got.First[1]; second.DocumentID != binned.ID || !second.Bin || second.Kept[0].ID != "c" || second.Lost[0].ID != "a" {
		t.Errorf("second place = %+v, want the one in the bin, by title", second)
	}
	assertJSON(t, "refused", f.document(d.ID).Body, `{"covers":["a","b","c"]}`)
	if f.get(album.ID).Version != 1 {
		t.Error("the component changed without a confirmation")
	}

	// Another file since the report: the confirmation is for less than would go.
	f.edit(d.ID, `{"covers":["b","a","d"]}`)
	one.ConfirmDropped = got.Confirm
	again := dropped(t, f.saveFields(album.ID, one))
	if again.Confirm == got.Confirm || again.Files != 5 {
		t.Fatalf("report after an edit = %+v", again)
	}

	one.ConfirmDropped = again.Confirm
	if err := f.saveFields(album.ID, one); err != nil {
		t.Fatalf("confirmed: %v", err)
	}
	assertJSON(t, "published", f.document(d.ID).Body, `{"covers":"a"}`)
	assertJSON(t, "draft", f.draftOf(d.ID), `{"covers":"b"}`)
	restored, err := f.docs.Restore(f.ctx, f.project, binned.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	assertJSON(t, "from the bin", restored.Body, `{"covers":"c"}`)
}

// Lists that lose nothing need no confirmation, and a value that is the same
// live and in the draft is told once.
func TestSwitchToOneReport(t *testing.T) {
	f := newFixture(t)
	album := f.put("album", schema.KindContentType, file("covers", true), str("note"))
	keep := []FieldInput{{Field: file("covers", false)}, {Field: str("note")}}
	d := f.published("album", "live", `{"covers":["a","b"]}`)
	f.edit(d.ID, `{"covers":["a","b"],"note":"x"}`)
	got := dropped(t, f.saveFields(album.ID, keep...))
	if got.Files != 1 || len(got.First) != 1 || !got.First[0].Published || !got.First[0].Draft {
		t.Errorf("report = %+v, want one place, live and draft", got)
	}
	p, err := f.svc.PreviewType(f.ctx, f.project, album.ID, "covers", PreviewInput{To: file("covers", false)})
	if err != nil || p.Dropped == nil || p.Dropped.Confirm != got.Confirm {
		t.Errorf("preview = %+v, %v; want the report of the save", p, err)
	}

	g := newFixture(t)
	album = g.put("album", schema.KindContentType, file("covers", true))
	g.doc("album", "one", `{"covers":["a"]}`)
	g.doc("album", "none", `{"covers":[]}`)
	if err := g.saveFields(album.ID, keep[0]); err != nil {
		t.Errorf("nothing is lost, but Save = %v", err)
	}
}

// The report is bounded; its numbers are not.
func TestSwitchReportIsBounded(t *testing.T) {
	f := newFixture(t)
	album := f.put("album", schema.KindContentType, file("covers", true))
	files := `"f0"`
	for i := 1; i <= 8; i++ {
		files += fmt.Sprintf(`,"f%d"`, i)
	}
	for i := range 60 {
		f.doc("album", fmt.Sprintf("d%02d", i), `{"covers":[`+files+`]}`)
	}
	got := dropped(t, f.saveFields(album.ID, FieldInput{Field: file("covers", false)}))
	if got.Files != 480 || got.Documents != 60 || got.Places != 60 || len(got.First) != maxShown {
		t.Errorf("files %d, documents %d, places %d", got.Files, got.Documents, len(got.First))
	}
	if d := got.First[0]; len(d.Lost) != maxLostShown || d.More != 3 {
		t.Errorf("first place has %d files and %d more", len(d.Lost), d.More)
	}
	// The rest can be asked for, and nothing is told twice.
	p, err := f.svc.PreviewType(f.ctx, f.project, album.ID, "covers", PreviewInput{To: file("covers", false), From: maxShown})
	if err != nil || len(p.Dropped.First) != 60-maxShown || p.Dropped.Confirm != got.Confirm || p.Dropped.First[0].Title != "d50" {
		t.Errorf("the rest = %+v, %v", p, err)
	}
}

// A switch may come with a new name for the field, and may be of an asset
// inside the older array-of-objects form.
func TestSwitchWithARenameAndInAList(t *testing.T) {
	f := newFixture(t)
	list := func(several bool) schema.Field {
		return schema.Field{Name: "tracks", Type: schema.TypeArray, Of: []schema.Field{file("art", several)}}
	}
	album := f.put("album", schema.KindContentType, file("covers", true), list(true))
	d := f.published("album", "live", `{"covers":["a","b"],"tracks":[{"art":["c","d"]}]}`)
	covers := FieldInput{Field: file("cover", false), RenamedFrom: "covers"}
	tracks := FieldInput{Field: list(false)}

	err := f.saveFields(album.ID, covers, tracks)
	var ce *ConfirmError
	if !errors.As(err, &ce) || ce.Field != "covers" {
		t.Fatalf("err = %v, want a report for covers", err)
	}
	covers.ConfirmDropped = ce.Preview.Dropped.Confirm
	inList := dropped(t, f.saveFields(album.ID, covers, tracks))
	if inList.First[0].Path != "tracks[0].art" {
		t.Errorf("path = %s", inList.First[0].Path)
	}
	tracks.ConfirmDropped = inList.Confirm
	if err := f.saveFields(album.ID, covers, tracks); err != nil {
		t.Fatal(err)
	}
	assertJSON(t, "live", f.document(d.ID).Body, `{"cover":"a","tracks":[{"art":"c"}]}`)
	// The history follows the name, and keeps the files.
	assertJSON(t, "history", versionsOf(f.ctx, t, f.docs, f.project, d.ID)[0].Body, `{"cover":["a","b"],"tracks":[{"art":["c","d"]}]}`)
}

// History keeps the files a version had; restoring one gives a valid draft.
func TestSwitchLeavesHistoryAndConvertsWhatIsRestored(t *testing.T) {
	f := newFixture(t)
	album := f.put("album", schema.KindContentType, file("covers", true))
	d := f.published("album", "live", `{"covers":["a","b"]}`)
	one := FieldInput{Field: file("covers", false)}
	one.ConfirmDropped = dropped(t, f.saveFields(album.ID, one)).Confirm
	if err := f.saveFields(album.ID, one); err != nil {
		t.Fatal(err)
	}
	versions := versionsOf(f.ctx, t, f.docs, f.project, d.ID)
	assertJSON(t, "history", versions[0].Body, `{"covers":["a","b"]}`)

	reg := schema.WithRegistry(f.ctx, schema.Build([]schema.Component{f.get(album.ID)}))
	if _, err := f.docs.RestoreVersion(reg, f.project, d.ID, versions[0].Version, nil); err != nil {
		t.Fatal(err)
	}
	assertJSON(t, "restored", f.draftOf(d.ID), `{"covers":"a"}`)

	// Back to several, the same version still has both files.
	if err := f.saveFields(album.ID, FieldInput{Field: file("covers", true)}); err != nil {
		t.Fatal(err)
	}
	reg = schema.WithRegistry(f.ctx, schema.Build([]schema.Component{f.get(album.ID)}))
	if _, err := f.docs.RestoreVersion(reg, f.project, d.ID, versions[0].Version, nil); err != nil {
		t.Fatal(err)
	}
	assertJSON(t, "restored as several", f.draftOf(d.ID), `{"covers":["a","b"]}`)
}

func TestSwitchHandsStoreFailuresBack(t *testing.T) {
	f := newFixture(t)
	album := f.put("album", schema.KindContentType, file("covers", true))
	f.svc.Store = &faultStore{MemoryStore: f.store, fail: "bodies"}
	if err := f.saveFields(album.ID, FieldInput{Field: file("covers", false)}); !errors.Is(err, errFault) {
		t.Errorf("Save = %v", err)
	}
	if _, err := f.svc.PreviewType(f.ctx, f.project, album.ID, "covers", PreviewInput{To: file("covers", false)}); !errors.Is(err, errFault) {
		t.Errorf("PreviewType = %v", err)
	}
	f.svc.Store = &faultStore{MemoryStore: f.store, fail: "lock"}
	if err := f.saveFields(album.ID, FieldInput{Field: file("covers", true)}); !errors.Is(err, errFault) {
		t.Errorf("Save without the lock = %v", err)
	}
}
