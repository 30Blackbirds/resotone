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

// fakeUsage says a list is used by fields, and how many documents hold each
// value.
type fakeUsage struct {
	fields map[string][]FieldRef
	held   map[string]int
	err    error
}

func (f fakeUsage) FieldsUsing(_ context.Context, _ uuid.UUID, list string) ([]FieldRef, error) {
	return f.fields[list], f.err
}

func (f fakeUsage) DocumentsHolding(_ context.Context, _ uuid.UUID, list, value string) (int, []FieldRef, error) {
	return f.held[list+"/"+value], f.fields[list], f.err
}

func newService(t *testing.T, u Usage) (*Service, *bytes.Buffer, uuid.UUID) {
	t.Helper()
	var log bytes.Buffer
	return &Service{Store: NewMemoryStore(), Usage: u, Logger: slog.New(slog.NewTextHandler(&log, nil))}, &log, uuid.New()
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
	u := fakeUsage{fields: map[string][]FieldRef{"genres": {{"release", "genre"}}}}
	s, _, tenant := newService(t, u)
	mustCreate(t, s, tenant, "genres", rockValue)
	mustCreate(t, s, tenant, "venues", vegaValue)

	label := "Music genres"
	if l, err := s.Update(ctx, tenant, "genres", Patch{Label: &label}); err != nil || l.Label != label {
		t.Fatalf("relabel = %+v, %v", l, err)
	}
	// The label of a list in use may change, its name may not.
	name := "styles"
	_, err := s.Update(ctx, tenant, "genres", Patch{Name: &name})
	var inUse *InUseError
	if !errors.As(err, &inUse) || len(inUse.Fields) != 1 || inUse.Fields[0].String() != "release.genre" {
		t.Fatalf("rename of a used list = %v; want InUseError naming release.genre", err)
	}
	if err := s.Delete(ctx, tenant, "genres"); !errors.Is(err, ErrInUse) {
		t.Fatalf("delete of a used list = %v; want ErrInUse", err)
	}
	if err.Error() != "used by release.genre" {
		t.Errorf("message = %q", err.Error())
	}
	// Unused: rename and delete go through; entries go with the list.
	if l, err := s.Update(ctx, tenant, "venues", Patch{Name: &name}); err != nil || l.Name != "styles" || l.Entries != 1 {
		t.Fatalf("rename unused = %+v, %v", l, err)
	}
	taken := "genres"
	if _, err := s.Update(ctx, tenant, "styles", Patch{Name: &taken}); !errors.Is(err, ErrInUse) {
		// genres is in use, but the check is on the list being renamed: styles is unused.
		if !errors.Is(err, ErrConflict) {
			t.Fatalf("rename onto a taken name = %v; want ErrConflict", err)
		}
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
	s, _, tenant := newService(t, fakeUsage{err: down})
	mustCreate(t, s, tenant, "genres", rockValue)
	if err := s.Delete(ctx, tenant, "genres"); !errors.Is(err, down) {
		t.Errorf("Delete = %v", err)
	}
	if err := s.DeleteEntry(ctx, tenant, "genres", rockValue); !errors.Is(err, down) {
		t.Errorf("DeleteEntry = %v", err)
	}
	if _, err := s.Used(ctx, tenant, "genres"); !errors.Is(err, down) {
		t.Errorf("Used = %v", err)
	}
}

func TestUsed(t *testing.T) {
	ctx := context.Background()
	u := fakeUsage{fields: map[string][]FieldRef{"genres": {{"release", "genre"}}}}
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
		t.Fatalf("NoUsage says %v", got)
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
	u := fakeUsage{held: map[string]int{"genres/" + rockValue: 12}, fields: map[string][]FieldRef{"genres": {{"release", "genre"}}}}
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

	// Delete: refused with the count while held (US-R255), done when free.
	err = s.DeleteEntry(ctx, tenant, "genres", rockValue)
	var inUse *InUseError
	if !errors.As(err, &inUse) || inUse.Documents != 12 {
		t.Fatalf("delete held = %v; want 12 documents", err)
	}
	if !strings.Contains(err.Error(), "12 documents") || !strings.Contains(log.String(), "list.entry_delete_refused") {
		t.Errorf("message %q / log %q", err.Error(), log.String())
	}
	if err := s.DeleteEntry(ctx, tenant, "genres", popValue); err != nil {
		t.Fatal(err)
	}
	if got := values(t, s, tenant, "genres"); got != rockValue+","+bebopValue {
		t.Fatalf("after delete = %s", got)
	}
	if err := s.DeleteEntry(ctx, tenant, "genres", popValue); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete twice = %v", err)
	}
	if err := s.DeleteEntry(ctx, tenant, "nope", popValue); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete in unknown list = %v", err)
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
	// An import of values the list has fits; one new value does not.
	if res, err := s.Import(ctx, tenant, "big", many[:3], nil); err != nil || res.Updated != 3 {
		t.Fatalf("re-import = %+v, %v", res, err)
	}
	if _, err := s.Import(ctx, tenant, "big", []Entry{{Value: "new"}}, nil); !errors.Is(err, ErrInvalid) {
		t.Fatalf("import past the limit = %v", err)
	}
}

func TestImportAndExport(t *testing.T) {
	ctx := context.Background()
	s, log, tenant := newService(t, nil)
	mustCreate(t, s, tenant, "venues", vegaValue)
	res, err := s.Import(ctx, tenant, "venues", []Entry{
		{Value: vegaValue, Names: map[string]string{"da": vegaName, "en": vegaName}},
		{Value: loppenValue, Names: map[string]string{"da": loppenName}},
	}, []string{"da", "en"})
	if err != nil || res != (ImportResult{Added: 1, Updated: 1}) {
		t.Fatalf("import = %+v, %v", res, err)
	}
	all, err := s.Export(ctx, tenant, "venues")
	if err != nil || len(all) != 2 || all[0].Names["en"] != vegaName || all[1].Value != loppenValue {
		t.Fatalf("export = %+v, %v", all, err)
	}
	// A file with only Danish names keeps the English ones.
	if _, err := s.Import(ctx, tenant, "venues", []Entry{{Value: vegaValue, Names: map[string]string{"da": vegaName + " DK"}}}, []string{"da"}); err != nil {
		t.Fatal(err)
	}
	if all, _ := s.Export(ctx, tenant, "venues"); all[0].Names["da"] != vegaName+" DK" || all[0].Names["en"] != vegaName {
		t.Fatalf("partial import = %+v", all[0].Names)
	}
	if _, err := s.Import(ctx, tenant, "venues", nil, []string{"Danish"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("bad locale = %v", err)
	}
	if _, err := s.Import(ctx, tenant, "venues", []Entry{{Value: "a"}, {Value: "a"}}, nil); !errors.Is(err, ErrInvalid) {
		t.Fatalf("duplicate import = %v", err)
	}
	if _, err := s.Import(ctx, tenant, "nope", []Entry{{Value: "a"}}, nil); !errors.Is(err, ErrNotFound) {
		t.Fatalf("import into unknown = %v", err)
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

func TestNoUsageAndErrors(t *testing.T) {
	n, f, err := NoUsage{}.DocumentsHolding(context.Background(), uuid.New(), "l", "v")
	if n != 0 || f != nil || err != nil {
		t.Fatal("NoUsage holds something")
	}
	e := &InUseError{Documents: 2, Fields: []FieldRef{{"a", "b"}, {"c", "d"}}}
	if e.Error() != "used by 2 documents (a.b, c.d)" || !errors.Is(e, ErrInUse) {
		t.Fatalf("InUseError = %q", e.Error())
	}
	if !ValidName("genres_2") || ValidName("_x") || !ValidLocale("en-GB") || ValidLocale("EN") {
		t.Fatal("name rules")
	}
}
