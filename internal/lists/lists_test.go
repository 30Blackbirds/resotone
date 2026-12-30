package lists

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// fakeUsage says a list is used by fields, and who holds each value.
type fakeUsage struct {
	store    Store
	fields   map[string][]FieldRef
	use      map[string]Use
	followed []string
	err      error
}

func (f *fakeUsage) Read(_ context.Context, _ uuid.UUID, fn func(Model) error) error { return fn(f) }

func (f *fakeUsage) Change(_ context.Context, _ uuid.UUID, fn func(Model) error) error { return fn(f) }

func (f *fakeUsage) Lists() Store { return f.store }

func (f *fakeUsage) FieldsUsing(list string) ([]FieldRef, error) { return f.fields[list], f.err }

func (f *fakeUsage) Use(list, value string) (Use, error) { return f.use[list+"/"+value], f.err }

func (f *fakeUsage) Follow(from, to string) error {
	f.followed = append(f.followed, from+">"+to)
	return f.err
}

var releaseGenre = FieldRef{Component: "release", Field: "genre"}

func newService(t *testing.T, u *fakeUsage) (*Service, *bytes.Buffer, uuid.UUID) {
	t.Helper()
	var log bytes.Buffer
	s := &Service{Store: NewMemoryStore(), Logger: slog.New(slog.NewTextHandler(&log, nil))}
	if u != nil {
		u.store = s.Store
		s.Usage = u
	}
	return s, &log, uuid.New()
}

func mustCreate(t *testing.T, s *Service, tenant uuid.UUID, name string, values ...string) {
	t.Helper()
	ctx := context.Background()
	if _, err := s.Create(ctx, tenant, NewList{Name: name}); err != nil {
		t.Fatalf("create %s: %v", name, err)
	}
	if len(values) == 0 {
		return
	}
	in := make([]Entry, len(values))
	for i, v := range values {
		in[i] = Entry{Value: v, Names: map[string]string{"da": strings.ToUpper(v)}}
	}
	if _, err := s.AddEntries(ctx, tenant, name, in); err != nil {
		t.Fatalf("add to %s: %v", name, err)
	}
}

func values(t *testing.T, s *Service, tenant uuid.UUID, list string) string {
	t.Helper()
	page, err := s.Entries(context.Background(), tenant, list, Query{})
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, len(page.Entries))
	for i, e := range page.Entries {
		if e.Position != i {
			t.Errorf("%s at index %d has position %d", e.Value, i, e.Position)
		}
		out[i] = e.Value
	}
	return strings.Join(out, ",")
}

func TestCreateAndBrowse(t *testing.T) {
	ctx := context.Background()
	s, log, tenant := newService(t, nil)
	if got, _ := s.Lists(ctx, tenant); len(got) != 0 {
		t.Fatalf("a new project has lists: %v", got)
	}
	l, err := s.Create(ctx, tenant, NewList{Name: " venues ", Label: ""})
	if err != nil {
		t.Fatal(err)
	}
	if l.Name != "venues" || l.Label != "venues" || l.Entries != 0 {
		t.Fatalf("created %+v; want name and label venues, 0 entries", l)
	}
	mustCreate(t, s, tenant, "genres", rockValue, jazzValue)
	got, _ := s.Lists(ctx, tenant)
	if len(got) != 2 || got[0].Name != "genres" || got[0].Entries != 2 || got[1].Name != "venues" {
		t.Fatalf("lists = %+v; want genres (2), venues (0), by label", got)
	}
	one, err := s.Get(ctx, tenant, "genres")
	if err != nil || strings.Join(one.Languages, ",") != "da" {
		t.Fatalf("get genres = %+v, %v; want languages [da]", one, err)
	}
	if !strings.Contains(log.String(), "list.created") || !strings.Contains(log.String(), "lists.viewed") {
		t.Errorf("telemetry missing: %s", log.String())
	}
	// Another project sees none of it.
	if other, _ := s.Lists(ctx, uuid.New()); len(other) != 0 {
		t.Fatalf("another tenant sees %v", other)
	}
}

func TestCreateRefusals(t *testing.T) {
	ctx := context.Background()
	s, _, tenant := newService(t, nil)
	mustCreate(t, s, tenant, "genres")
	for _, tc := range []struct {
		in   NewList
		want error
	}{
		{NewList{Name: "genres"}, ErrConflict},
		{NewList{Name: "Genres"}, ErrInvalid},
		{NewList{Name: "1st"}, ErrInvalid},
		{NewList{Name: ""}, ErrInvalid},
		{NewList{Name: "ok", Label: strings.Repeat("x", 101)}, ErrInvalid},
	} {
		if _, err := s.Create(ctx, tenant, tc.in); !errors.Is(err, tc.want) {
			t.Errorf("Create(%+v) = %v; want %v", tc.in, err, tc.want)
		}
	}
}

func TestRenameAndDelete(t *testing.T) {
	ctx := context.Background()
	u := &fakeUsage{fields: map[string][]FieldRef{"genres": {releaseGenre}}}
	s, _, tenant := newService(t, u)
	mustCreate(t, s, tenant, "genres", rockValue)
	mustCreate(t, s, tenant, "venues", vegaValue)

	label := "Music genres"
	if l, err := s.Update(ctx, tenant, "genres", Patch{Label: &label}); err != nil || l.Label != label {
		t.Fatalf("relabel = %+v, %v", l, err)
	}
	err := s.Delete(ctx, tenant, "genres")
	var inUse *InUseError
	if !errors.As(err, &inUse) || !errors.Is(err, ErrInUse) || len(inUse.Fields) != 1 || inUse.Fields[0] != releaseGenre {
		t.Fatalf("delete of a used list = %v; want InUseError naming release.genre", err)
	}
	if err.Error() != "used by release.genre" {
		t.Errorf("message = %q", err.Error())
	}
	// A label, and the name the list already has, ask no field to follow.
	same := "genres"
	if _, err := s.Update(ctx, tenant, "genres", Patch{Name: &same, Label: &label}); err != nil || len(u.followed) != 0 {
		t.Fatalf("the same name = %v, followed %v", err, u.followed)
	}
	// US-R252: another name, and the fields that use the list follow it.
	name := "styles"
	if l, err := s.Update(ctx, tenant, "venues", Patch{Name: &name}); err != nil || l.Name != "styles" || l.Entries != 1 {
		t.Fatalf("rename = %+v, %v", l, err)
	}
	if strings.Join(u.followed, ",") != "venues>styles" {
		t.Fatalf("followed = %v", u.followed)
	}
	taken := "genres"
	if _, err := s.Update(ctx, tenant, "styles", Patch{Name: &taken}); !errors.Is(err, ErrConflict) || len(u.followed) != 1 {
		t.Fatalf("rename onto a taken name = %v, followed %v; want ErrConflict", err, u.followed)
	}
	bad := "Bad"
	if _, err := s.Update(ctx, tenant, "styles", Patch{Name: &bad}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("rename to a bad name = %v", err)
	}
	empty := " "
	if _, err := s.Update(ctx, tenant, "styles", Patch{Label: &empty}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("empty label = %v", err)
	}
	if err := s.Delete(ctx, tenant, "styles"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(ctx, tenant, "styles"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted list still there: %v", err)
	}
	if err := s.Delete(ctx, tenant, "styles"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second delete = %v", err)
	}
	if _, err := s.Update(ctx, tenant, "nope", Patch{Label: &label}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("update unknown = %v", err)
	}
}

func TestUsageErrorsAreReturned(t *testing.T) {
	ctx := context.Background()
	down := errors.New("components store down")
	s, _, tenant := newService(t, &fakeUsage{err: down})
	mustCreate(t, s, tenant, "genres", rockValue)
	if err := s.Delete(ctx, tenant, "genres"); !errors.Is(err, down) {
		t.Errorf("Delete = %v", err)
	}
	if err := s.DeleteEntry(ctx, tenant, "genres", rockValue, ""); !errors.Is(err, down) {
		t.Errorf("DeleteEntry = %v", err)
	}
	if _, err := s.Used(ctx, tenant, "genres"); !errors.Is(err, down) {
		t.Errorf("Used = %v", err)
	}
	if _, err := s.EntryUse(ctx, tenant, "genres", rockValue); !errors.Is(err, down) {
		t.Errorf("EntryUse = %v", err)
	}
	name := "styles"
	if _, err := s.Update(ctx, tenant, "genres", Patch{Name: &name}); !errors.Is(err, down) {
		t.Errorf("Update = %v", err)
	}
}

func TestUsed(t *testing.T) {
	ctx := context.Background()
	u := &fakeUsage{fields: map[string][]FieldRef{"genres": {releaseGenre}}}
	s, _, tenant := newService(t, u)
	mustCreate(t, s, tenant, "genres")
	mustCreate(t, s, tenant, "venues")
	if got, err := s.Used(ctx, tenant, "genres"); err != nil || len(got) != 1 {
		t.Fatalf("Used(genres) = %v, %v", got, err)
	}
	if got, err := s.Used(ctx, tenant, "venues"); err != nil || got == nil || len(got) != 0 {
		t.Fatalf("Used(venues) = %#v, %v; want an empty, non-nil list", got, err)
	}
	if _, err := s.Used(ctx, tenant, "nope"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Used(nope) = %v", err)
	}
	// Without a Usage nothing is used.
	plain := &Service{Store: s.Store}
	if got, _ := plain.Used(ctx, tenant, "genres"); len(got) != 0 {
		t.Fatalf("without a Usage, used by %v", got)
	}
}

func TestEntries(t *testing.T) {
	ctx := context.Background()
	s, _, tenant := newService(t, nil)
	mustCreate(t, s, tenant, "venues", vegaValue, loppenValue)
	got, err := s.AddEntries(ctx, tenant, "venues", []Entry{{Value: " " + rustValue + " ", Names: map[string]string{"da": " " + rustName + " ", "en": ""}}})
	if err != nil || got[0].Value != rustValue || got[0].Names["da"] != rustName || got[0].Position != 2 {
		t.Fatalf("add = %+v, %v", got, err)
	}
	if _, ok := got[0].Names["en"]; ok {
		t.Error("an empty name was stored")
	}
	if v := values(t, s, tenant, "venues"); v != vegaValue+","+loppenValue+","+rustValue {
		t.Fatalf("order = %s", v)
	}
	for _, tc := range []struct {
		in   []Entry
		want error
	}{
		{[]Entry{{Value: vegaValue}}, ErrConflict},
		{[]Entry{{Value: "a"}, {Value: "a"}}, ErrInvalid},
		{[]Entry{{Value: ""}}, ErrInvalid},
		{[]Entry{{Value: "a\tb"}}, ErrInvalid},
		{[]Entry{{Value: "."}}, ErrInvalid},
		{[]Entry{{Value: " .. "}}, ErrInvalid},
		{[]Entry{{Value: strings.Repeat("v", 201)}}, ErrInvalid},
		{[]Entry{{Value: "a", Names: map[string]string{"Danish": "x"}}}, ErrInvalid},
		{[]Entry{{Value: "a", Names: map[string]string{"da": strings.Repeat("n", 201)}}}, ErrInvalid},
		{nil, ErrInvalid},
	} {
		if _, err := s.AddEntries(ctx, tenant, "venues", tc.in); !errors.Is(err, tc.want) {
			t.Errorf("AddEntries(%v) = %v; want %v", tc.in, err, tc.want)
		}
	}
	if _, err := s.AddEntries(ctx, tenant, "nope", []Entry{{Value: "a"}}); !errors.Is(err, ErrNotFound) {
		t.Errorf("add to unknown list = %v", err)
	}
	// All or nothing: the refused adds left the list as it was.
	if v := values(t, s, tenant, "venues"); v != vegaValue+","+loppenValue+","+rustValue {
		t.Fatalf("after refusals: %s", v)
	}

	// Search matches values and names, keeps true positions, and pages.
	page, err := s.Entries(ctx, tenant, "venues", Query{Search: strings.ToUpper(rustName)})
	if err != nil || page.Total != 1 || page.Entries[0].Position != 2 {
		t.Fatalf("search = %+v, %v", page, err)
	}
	page, _ = s.Entries(ctx, tenant, "venues", Query{Limit: 1, Offset: 1})
	if page.Total != 3 || len(page.Entries) != 1 || page.Entries[0].Value != loppenValue {
		t.Fatalf("page = %+v", page)
	}
	if page, _ = s.Entries(ctx, tenant, "venues", Query{Limit: 10000, Offset: -5}); len(page.Entries) != 3 {
		t.Fatalf("clamped page = %+v", page)
	}
	if _, err := s.Entries(ctx, tenant, "nope", Query{}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("entries of unknown = %v", err)
	}
}

func TestUpdateMoveDeleteEntries(t *testing.T) {
	ctx := context.Background()
	u := &fakeUsage{use: map[string]Use{
		"genres/" + rockValue: {Documents: 12, Live: 3, Fields: []FieldRef{releaseGenre}, Confirm: "twelve"},
		"genres/" + jazzValue: {Confirm: "free"},
	}, fields: map[string][]FieldRef{"genres": {releaseGenre}}}
	s, log, tenant := newService(t, u)
	mustCreate(t, s, tenant, "genres", rockValue, jazzValue, popValue)

	names := map[string]string{"da": rockName, "en": rockName}
	e, err := s.UpdateEntry(ctx, tenant, "genres", rockValue, EntryPatch{Names: &names})
	if err != nil || e.Names["en"] != rockName || e.Position != 0 {
		t.Fatalf("rename names = %+v, %v", e, err)
	}
	// The value of a held entry cannot change; of a free one it can.
	v := rocknrollValue
	if _, err := s.UpdateEntry(ctx, tenant, "genres", rockValue, EntryPatch{Value: &v}); !errors.Is(err, ErrInUse) {
		t.Fatalf("revalue held = %v", err)
	}
	v = bebopValue
	if e, err := s.UpdateEntry(ctx, tenant, "genres", jazzValue, EntryPatch{Value: &v}); err != nil || e.Value != bebopValue {
		t.Fatalf("revalue free = %+v, %v", e, err)
	}
	v = popValue
	if _, err := s.UpdateEntry(ctx, tenant, "genres", bebopValue, EntryPatch{Value: &v}); !errors.Is(err, ErrConflict) {
		t.Fatalf("revalue onto taken = %v", err)
	}
	v = ""
	if _, err := s.UpdateEntry(ctx, tenant, "genres", bebopValue, EntryPatch{Value: &v}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("revalue empty = %v", err)
	}
	bad := map[string]string{"x y": "z"}
	if _, err := s.UpdateEntry(ctx, tenant, "genres", bebopValue, EntryPatch{Names: &bad}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("bad names = %v", err)
	}
	if _, err := s.UpdateEntry(ctx, tenant, "genres", "nope", EntryPatch{Names: &names}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("update unknown = %v", err)
	}

	// Move: to the end, past the end, to the start.
	if err := s.MoveEntry(ctx, tenant, "genres", rockValue, 2); err != nil {
		t.Fatal(err)
	}
	if got := values(t, s, tenant, "genres"); got != bebopValue+","+popValue+","+rockValue {
		t.Fatalf("after move = %s", got)
	}
	if err := s.MoveEntry(ctx, tenant, "genres", bebopValue, 99); err != nil {
		t.Fatal(err)
	}
	if err := s.MoveEntry(ctx, tenant, "genres", rockValue, 0); err != nil {
		t.Fatal(err)
	}
	if got := values(t, s, tenant, "genres"); got != rockValue+","+popValue+","+bebopValue {
		t.Fatalf("after moves = %s", got)
	}
	if err := s.MoveEntry(ctx, tenant, "genres", rockValue, -1); !errors.Is(err, ErrInvalid) {
		t.Fatalf("negative move = %v", err)
	}
	if err := s.MoveEntry(ctx, tenant, "genres", "nope", 0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("move unknown = %v", err)
	}

	// US-R255: while it is held it goes only with the confirmation of exactly
	// who holds it.
	for _, confirm := range []string{"", "eleven"} {
		err = s.DeleteEntry(ctx, tenant, "genres", rockValue, confirm)
		var inUse *InUseError
		if !errors.As(err, &inUse) || inUse.Use == nil || inUse.Use.Documents != 12 || inUse.Use.Live != 3 || inUse.Use.Confirm != "twelve" {
			t.Fatalf("delete held with %q = %v; want 12 documents", confirm, err)
		}
	}
	if err.Error() != "used by 12 documents (release.genre)" || !strings.Contains(log.String(), "list.entry_delete_refused") {
		t.Errorf("message %q / log %q", err.Error(), log.String())
	}
	if got := values(t, s, tenant, "genres"); got != rockValue+","+popValue+","+bebopValue {
		t.Fatalf("after the refusals = %s", got)
	}
	if err := s.DeleteEntry(ctx, tenant, "genres", popValue, ""); err != nil {
		t.Fatal(err)
	}
	if got := values(t, s, tenant, "genres"); got != rockValue+","+bebopValue {
		t.Fatalf("after delete = %s", got)
	}
	if err := s.DeleteEntry(ctx, tenant, "genres", popValue, ""); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete twice = %v", err)
	}
	if err := s.DeleteEntry(ctx, tenant, "nope", popValue, ""); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete in unknown list = %v", err)
	}
	if err := s.DeleteEntry(ctx, tenant, "genres", rockValue, "twelve"); err != nil {
		t.Fatalf("delete held and confirmed = %v", err)
	}
	if got := values(t, s, tenant, "genres"); got != bebopValue {
		t.Fatalf("after the confirmed delete = %s", got)
	}
}

func TestEntryLimit(t *testing.T) {
	ctx := context.Background()
	s, _, tenant := newService(t, nil)
	mustCreate(t, s, tenant, "big")
	many := make([]Entry, MaxEntries)
	for i := range many {
		many[i] = Entry{Value: fmt.Sprintf("v%d", i)}
	}
	if _, err := s.AddEntries(ctx, tenant, "big", many); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddEntries(ctx, tenant, "big", []Entry{{Value: "one-more"}}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("add past the limit = %v", err)
	}
	// An import of values the list has fits; one new value does not, and the
	// check says so before anything is imported.
	if res, err := s.Import(ctx, tenant, "big", file(t, "value,da\nv0,x\nv1,\n"), ""); err != nil || res != (ImportResult{Updated: 1, Unchanged: 1}) {
		t.Fatalf("re-import = %+v, %v", res, err)
	}
	for what, err := range map[string]error{
		"check":  second(s.CheckImport(ctx, tenant, "big", file(t, "value\nnew\n"))),
		"import": second(s.Import(ctx, tenant, "big", file(t, "value\nnew\n"), "")),
	} {
		if !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "at most 5000 values") {
			t.Errorf("%s past the limit = %v", what, err)
		}
	}
}

func second[T any](_ T, err error) error { return err }

func file(t *testing.T, csv string) File {
	t.Helper()
	f, err := ParseCSV(strings.NewReader(csv), nil)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestImportAndExport(t *testing.T) {
	ctx := context.Background()
	s, log, tenant := newService(t, nil)
	mustCreate(t, s, tenant, "venues", vegaValue)
	res, err := s.Import(ctx, tenant, "venues", file(t, "value,da,en\n"+vegaValue+","+vegaName+","+vegaName+"\n"+loppenValue+","+loppenName+",\n"), "")
	if err != nil || res != (ImportResult{Added: 1, Updated: 1}) {
		t.Fatalf("import = %+v, %v", res, err)
	}
	all, err := s.Export(ctx, tenant, "venues")
	if err != nil || len(all) != 2 || all[0].Names["en"] != vegaName || all[1].Value != loppenValue {
		t.Fatalf("export = %+v, %v", all, err)
	}
	// US-R256: a file with only Danish names keeps the English ones, and an
	// empty cell keeps the name.
	if _, err := s.Import(ctx, tenant, "venues", file(t, "value,da\n"+vegaValue+","+vegaName+" DK\n"+loppenValue+",\n"), ""); err != nil {
		t.Fatal(err)
	}
	if all, _ := s.Export(ctx, tenant, "venues"); all[0].Names["da"] != vegaName+" DK" || all[0].Names["en"] != vegaName || all[1].Names["da"] != loppenName {
		t.Fatalf("partial import = %+v", all)
	}
	// One refused row stops the whole file, and every one of them is told.
	_, err = s.Import(ctx, tenant, "venues", file(t, "value\n"+rustValue+"\n.\n"+rustValue+"\n"), "")
	var bad *CSVError
	if !errors.As(err, &bad) || bad.Line != 3 || len(bad.Rows) != 2 || bad.Rows[1].Problem.Line != 2 {
		t.Fatalf("a refused file = %+v", err)
	}
	if all, _ := s.Export(ctx, tenant, "venues"); len(all) != 2 {
		t.Fatalf("a refused file stored %+v", all)
	}
	if _, err := s.Import(ctx, tenant, "nope", file(t, "value\na\n"), ""); !errors.Is(err, ErrNotFound) {
		t.Fatalf("import into unknown = %v", err)
	}
	if _, err := s.CheckImport(ctx, tenant, "nope", file(t, "value\na\n")); !errors.Is(err, ErrNotFound) {
		t.Fatalf("check of unknown = %v", err)
	}
	if _, err := s.Export(ctx, tenant, "nope"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("export unknown = %v", err)
	}
	for _, ev := range []string{"list.imported", "added=1", "list.exported"} {
		if !strings.Contains(log.String(), ev) {
			t.Errorf("log lacks %s", ev)
		}
	}
}

// US-R256: the check says what each row would do and stores nothing, and the
// import does what the check said or nothing.
func TestImportIsHeldAgainstItsCheck(t *testing.T) {
	ctx := context.Background()
	s, _, tenant := newService(t, nil)
	mustCreate(t, s, tenant, "venues", vegaValue, loppenValue)
	f := file(t, "value,da\n"+vegaValue+","+vegaName+"\n"+loppenValue+",\n"+rustValue+","+rustName+"\n")
	c, err := s.CheckImport(ctx, tenant, "venues", f)
	if err != nil || c.ImportResult != (ImportResult{Added: 1, Updated: 1, Unchanged: 1}) || c.Refused != 0 || c.Confirm == "" {
		t.Fatalf("check = %+v, %v", c, err)
	}
	if r := c.Rows; r[0].Status != RowChanged || r[0].Was["da"] != strings.ToUpper(vegaValue) || r[1].Status != RowUnchanged || r[2].Status != RowNew || r[2].Line != 4 {
		t.Errorf("rows = %+v", r)
	}
	if got := values(t, s, tenant, "venues"); got != vegaValue+","+loppenValue {
		t.Fatalf("the check stored %s", got)
	}
	bad, err := s.CheckImport(ctx, tenant, "venues", file(t, "value\n.\n"+rustValue+"\n"))
	if err != nil || bad.Refused != 1 || bad.Added != 1 || bad.Confirm != "" || bad.Rows[0].Status != RowRefused {
		t.Fatalf("check of a bad file = %+v, %v", bad, err)
	}

	// Somebody adds the new value: the file would do something else now.
	mustAdd := func(v string) {
		t.Helper()
		if _, err := s.AddEntries(ctx, tenant, "venues", []Entry{{Value: v}}); err != nil {
			t.Fatal(err)
		}
	}
	mustAdd(rustValue)
	_, err = s.Import(ctx, tenant, "venues", f, c.Confirm)
	var changed *CheckChangedError
	if !errors.As(err, &changed) || changed.Check.Added != 0 || changed.Check.Updated != 2 {
		t.Fatalf("import after a change = %v", err)
	}
	if all, _ := s.Export(ctx, tenant, "venues"); all[2].Names["da"] != "" {
		t.Fatal("the refused import stored a name")
	}
	// A change that the file has nothing to do with asks nothing.
	mustAdd(jazzValue)
	if res, err := s.Import(ctx, tenant, "venues", f, changed.Check.Confirm); err != nil || res.Updated != 2 {
		t.Fatalf("confirmed import = %+v, %v", res, err)
	}
}

func TestEntryUse(t *testing.T) {
	ctx := context.Background()
	s, _, tenant := newService(t, &fakeUsage{use: map[string]Use{"genres/" + rockValue: {Defaults: []FieldRef{releaseGenre}, Confirm: "default"}}})
	mustCreate(t, s, tenant, "genres", rockValue, jazzValue)
	u, err := s.EntryUse(ctx, tenant, "genres", jazzValue)
	if err != nil || u.Documents != 0 || u.Fields == nil || u.Defaults == nil {
		t.Fatalf("free = %#v, %v", u, err)
	}
	for _, path := range [][2]string{{"genres", "nope"}, {"nope", rockValue}} {
		if _, err := s.EntryUse(ctx, tenant, path[0], path[1]); !errors.Is(err, ErrNotFound) {
			t.Errorf("use of %v = %v", path, err)
		}
	}
	// A value that is only a default is asked about too.
	err = s.DeleteEntry(ctx, tenant, "genres", rockValue, "")
	if !errors.Is(err, ErrInUse) || err.Error() != "it is the default value of release.genre" {
		t.Fatalf("delete a default = %v", err)
	}
	if err := s.DeleteEntry(ctx, tenant, "genres", rockValue, "default"); err != nil {
		t.Fatal(err)
	}
}

func TestEntryNameFallback(t *testing.T) {
	e := Entry{Value: vegaValue, Names: map[string]string{"da": vegaName + " DK", "en": ""}}
	for _, tc := range []struct{ locale, def, want string }{
		{"da", "da", vegaName + " DK"},
		{"en", "da", vegaName + " DK"},
		{"sv", "en", vegaValue},
	} {
		if got := e.Name(tc.locale, tc.def); got != tc.want {
			t.Errorf("Name(%s, %s) = %q; want %q", tc.locale, tc.def, got, tc.want)
		}
	}
}

func TestNamesAndErrors(t *testing.T) {
	e := &InUseError{Use: &Use{Documents: 2, Fields: []FieldRef{{Component: "a", Field: "b"}, {Component: "c", Field: "d.e"}}}}
	if e.Error() != "used by 2 documents (a.b, c.d.e)" || !errors.Is(e, ErrInUse) {
		t.Fatalf("InUseError = %q", e.Error())
	}
	if !ValidName("genres_2") || ValidName("_x") || !ValidLocale("en-GB") || ValidLocale("EN") {
		t.Fatal("name rules")
	}
}
