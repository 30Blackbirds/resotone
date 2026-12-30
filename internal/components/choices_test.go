package components

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/lists"
	"github.com/30blackbirds/resotone/internal/schema"
)

func format(options ...string) schema.Field {
	return schema.Field{Name: "format", Type: schema.TypeEnum, Options: options}
}

func removed(t *testing.T, err error) []RemovedChoices {
	t.Helper()
	var re *RemovedError
	if !errors.As(err, &re) {
		t.Fatalf("err = %v, want *RemovedError", err)
	}
	return re.Fields
}

// US-R231: a save that takes away a choice documents use is refused with how
// many they are and how many are live, changes nothing, and goes through when
// it names exactly that. The value stays in the documents.
func TestRemovingAUsedChoiceAsksFirst(t *testing.T) {
	f := newFixture(t)
	album := f.put("album", schema.KindContentType, format("lp", "cd", "tape"))
	live := f.published("album", "live", `{"format":"tape"}`)
	f.edit(live.ID, `{"format":"cd"}`)
	f.doc("album", "draft", `{"format":"tape"}`)
	edited := f.published("album", "edited", `{"format":"cd"}`)
	f.edit(edited.ID, `{"format":"tape"}`)
	binned := f.published("album", "binned", `{"format":"tape"}`)
	if _, err := f.docs.SoftDelete(f.ctx, f.project, binned.ID); err != nil {
		t.Fatal(err)
	}
	f.doc("post", "post", `{"format":"tape"}`) // not an album
	in := FieldInput{Field: format("lp", "cd")}

	err := f.saveFields(album.ID, in)
	got := removed(t, err)
	want := []ChoiceUse{{Value: "tape", Documents: 4, Live: 1}}
	if len(got) != 1 || got[0].Field != "format" || got[0].Confirm == "" || !reflect.DeepEqual(got[0].Choices, want) {
		t.Fatalf("report = %+v, want %+v", got, want)
	}
	if !strings.Contains(err.Error(), `format: "tape" is used by 4 document(s), 1 live`) {
		t.Errorf("error = %v", err)
	}
	if f.get(album.ID).Version != 1 {
		t.Error("the component changed without a confirmation")
	}

	// Someone picks it in one more document: that is not what was confirmed.
	more := f.doc("album", "more", `{"format":"lp"}`)
	f.edit(more.ID, `{"format":"tape"}`)
	in.ConfirmRemoved = got[0].Confirm
	again := removed(t, f.saveFields(album.ID, in))
	if again[0].Confirm == got[0].Confirm || again[0].Choices[0].Documents != 5 {
		t.Fatalf("report after another use = %+v", again)
	}
	// The same number in other documents is not what was confirmed either.
	f.edit(more.ID, `{"format":"lp"}`)
	f.doc("album", "other", `{"format":"tape"}`)
	in.ConfirmRemoved = again[0].Confirm
	last := removed(t, f.saveFields(album.ID, in))
	if last[0].Choices[0].Documents != 5 {
		t.Fatalf("report = %+v", last)
	}

	in.ConfirmRemoved = last[0].Confirm
	if err := f.saveFields(album.ID, in); err != nil {
		t.Fatalf("confirmed: %v", err)
	}
	assertJSON(t, "live page", f.document(live.ID).Body, `{"format":"tape"}`)
	// It is no choice any more, so a later save has nothing to ask.
	if err := f.saveFields(album.ID, FieldInput{Field: format("lp", "cd", "digital")}); err != nil {
		t.Errorf("a later save: %v", err)
	}
}

// Names, order, new choices and unused ones need no confirmation, and a plain
// list of values is saved as before.
func TestWhatNeedsNoConfirmation(t *testing.T) {
	f := newFixture(t)
	album := f.put("album", schema.KindContentType, format("lp", "cd", "tape"))
	f.published("album", "live", `{"format":"lp"}`)
	named := format("cd", "digital", "lp")
	named.OptionNames = map[string]map[string]string{"lp": {"en": " Vinyl LP ", "da": ""}}
	if err := f.saveFields(album.ID, FieldInput{Field: named}); err != nil {
		t.Fatal(err)
	}
	if got := f.get(album.ID).Fields[0]; !reflect.DeepEqual(got.OptionNames, map[string]map[string]string{"lp": {"en": "Vinyl LP"}}) || !reflect.DeepEqual(got.Options, []string{"cd", "digital", "lp"}) {
		t.Errorf("stored = %+v", got)
	}
	if err := f.saveFields(album.ID, FieldInput{Field: format("lp")}); err != nil {
		t.Errorf("a plain list: %v", err)
	}
}

// Several fields, several choices, one of them nested and one renamed: every
// one is in one report, by the name it is stored under.
func TestEveryRemovedChoiceIsInOneReport(t *testing.T) {
	f := newFixture(t)
	several := func(name string, options ...string) schema.Field {
		return schema.Field{Name: name, Type: schema.TypeEnum, Multiple: true, Options: options}
	}
	label := f.put("label", schema.KindNestable, format("lp", "tape"), several("moods", "calm", "loud", "sad"))
	f.doc("album", "a", `{"parts":[{"_type":"label","format":"tape","moods":["loud","sad"]},{"_type":"label","moods":["sad"]}]}`)
	f.doc("album", "b", `{"parts":[{"_type":"label","format":"lp","moods":["loud","calm"]}]}`)
	medium := format("lp")
	medium.Name = "medium"
	in := []FieldInput{{Field: medium, RenamedFrom: "format"}, {Field: several("moods", "calm")}}

	got := removed(t, f.saveFields(label.ID, in...))
	if len(got) != 2 || got[0].Field != "format" || got[1].Field != "moods" ||
		!reflect.DeepEqual(got[0].Choices, []ChoiceUse{{Value: "tape", Documents: 1}}) ||
		!reflect.DeepEqual(got[1].Choices, []ChoiceUse{{Value: "loud", Documents: 2}, {Value: "sad", Documents: 1}}) {
		t.Fatalf("report = %+v", got)
	}
	in[0].ConfirmRemoved = got[0].Confirm
	if left := removed(t, f.saveFields(label.ID, in...)); len(left) != 2 {
		t.Fatalf("one of two confirmed = %+v, want both again", left)
	}
	in[1].ConfirmRemoved = got[1].Confirm
	if err := f.saveFields(label.ID, in...); err != nil {
		t.Fatal(err)
	}
}

// Taking the choices from another place takes those away that are not there.
func TestAnotherSourceOfChoices(t *testing.T) {
	f := newFixture(t)
	store := lists.NewMemoryStore()
	for _, list := range []string{"formats", "carriers"} {
		if _, err := store.Create(f.ctx, f.project, lists.NewList{Name: list, Label: list}); err != nil {
			t.Fatal(err)
		}
		if _, err := store.AddEntries(f.ctx, f.project, list, []lists.Entry{{Value: "lp"}, {Value: map[string]string{"formats": "cd", "carriers": "tape"}[list]}}); err != nil {
			t.Fatal(err)
		}
	}
	album := f.put("album", schema.KindContentType, format("lp", "tape"))
	f.doc("album", "a", `{"format":"tape"}`)
	f.doc("album", "b", `{"format":"lp"}`)
	from := func(list string) schema.Field {
		return schema.Field{Name: "format", Type: schema.TypeEnum, List: list}
	}
	// Without the lists nothing can be compared.
	if err := f.saveFields(album.ID, FieldInput{Field: from("formats")}); err != nil {
		t.Fatal(err)
	}
	if err := f.saveFields(album.ID, FieldInput{Field: format("lp", "tape")}); err != nil {
		t.Fatal(err)
	}
	f.store.SetLists(store)

	got := removed(t, f.saveFields(album.ID, FieldInput{Field: from("formats")}))
	if !reflect.DeepEqual(got[0].Choices, []ChoiceUse{{Value: "tape", Documents: 1}}) {
		t.Fatalf("typed to a list = %+v", got)
	}
	if err := f.saveFields(album.ID, FieldInput{Field: from("carriers")}); err != nil {
		t.Fatalf("a list with every used value: %v", err)
	}
	if got := removed(t, f.saveFields(album.ID, FieldInput{Field: format("lp")})); got[0].Choices[0].Value != "tape" {
		t.Fatalf("a list to typed = %+v", got)
	}
	if err := f.saveFields(album.ID, FieldInput{Field: from("carriers")}); err != nil {
		t.Fatalf("the same list: %v", err)
	}
	f.store.SetLists(failingLists{})
	if err := f.saveFields(album.ID, FieldInput{Field: from("formats")}); err == nil || !strings.Contains(err.Error(), "cannot be read") {
		t.Errorf("lists that fail = %v", err)
	}
}

func TestChoicesInUse(t *testing.T) {
	f := newFixture(t)
	album := f.put("album", schema.KindContentType, format("lp", "cd"), str("note"))
	f.published("album", "a", `{"format":"lp","note":"x"}`)
	f.doc("album", "b", `{"format":"tape"}`)
	f.doc("album", "c", `{"format":5}`)
	got, err := f.svc.ChoicesInUse(f.ctx, f.project, album.ID, "format")
	if want := []ChoiceUse{{Value: "lp", Documents: 1, Live: 1}, {Value: "tape", Documents: 1}}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("in use = %+v, %v; want %+v", got, err, want)
	}
	if _, err := f.svc.ChoicesInUse(f.ctx, f.project, album.ID, "nope"); !errors.Is(err, ErrFieldNotFound) {
		t.Errorf("a field that is not there = %v", err)
	}
	if _, err := f.svc.ChoicesInUse(f.ctx, f.project, uuid.New(), "format"); !errors.Is(err, ErrNotFound) {
		t.Errorf("a component that is not there = %v", err)
	}
	for _, step := range []string{"components", "bodies"} {
		svc := &Service{Store: &faultStore{MemoryStore: f.store, fail: step}}
		if _, err := svc.ChoicesInUse(f.ctx, f.project, album.ID, "format"); !errors.Is(err, errFault) {
			t.Errorf("%s fails: %v", step, err)
		}
	}
	svc := &Service{Store: &faultStore{MemoryStore: f.store, fail: "bodies"}}
	if _, err := svc.Save(f.ctx, f.project, album.ID, SaveInput{Version: 1, Fields: inputs(format("lp"), str("note"))}); !errors.Is(err, errFault) {
		t.Errorf("a save that cannot count = %v", err)
	}
}

// A default with a time is held against the range on the project's clock.
func TestDefaultOnTheProjectsClock(t *testing.T) {
	f := newFixture(t)
	copenhagen, err := time.LoadLocation("Europe/Copenhagen")
	if err != nil {
		t.Fatal(err)
	}
	doors := schema.Field{Name: "doors", Type: schema.TypeDate, IncludeTime: true, Earliest: "2027-01-01", Default: json.RawMessage(`"2026-12-31T23:30:00Z"`)}
	_, err = f.svc.Create(f.ctx, f.project, "gig", schema.KindContentType, doors)
	if ps := settingsProblems(t, err); len(ps) != 1 || ps[0].Setting != "default" {
		t.Errorf("in UTC: %+v", ps)
	}
	f.svc.Zone = func(_ context.Context, project uuid.UUID) (*time.Location, error) {
		if project != f.project {
			t.Errorf("asked for project %s", project)
		}
		return copenhagen, nil
	}
	c, err := f.svc.Create(f.ctx, f.project, "gig", schema.KindContentType, doors)
	if err != nil {
		t.Fatalf("in Copenhagen: %v", err)
	}
	f.svc.Zone = func(context.Context, uuid.UUID) (*time.Location, error) { return nil, errFault }
	if _, err := f.svc.AddField(f.ctx, f.project, c.ID, FieldInput{Field: str("note")}); !errors.Is(err, errFault) {
		t.Errorf("a time zone that cannot be read = %v", err)
	}
	if _, err := f.svc.Create(f.ctx, f.project, "tour", schema.KindContentType); !errors.Is(err, errFault) {
		t.Errorf("a time zone that cannot be read = %v", err)
	}
}
