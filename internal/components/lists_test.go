package components

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/lists"
	"github.com/30blackbirds/resotone/internal/schema"
)

// Lists ask the components what uses them (US-R255, US-R256): the option
// fields that name the list, and the documents, the bin included, holding a
// value in one of them, as a document's own field or nested.
func TestListUsage(t *testing.T) {
	f := newFixture(t)
	genre := schema.Field{Name: "genre", Type: schema.TypeEnum, List: "genres"}
	styles := schema.Field{Name: "styles", Type: schema.TypeEnum, List: "genres", Multiple: true}
	f.put("band", schema.KindContentType, genre, schema.Field{Name: "mood", Type: schema.TypeEnum, Options: []string{"x"}})
	f.put("setlist", schema.KindNestable, styles)
	u := ListUsage{Service: f.svc}

	refs, err := u.FieldsUsing(f.ctx, f.project, "genres")
	want := []lists.FieldRef{{Component: "band", Field: "genre"}, {Component: "setlist", Field: "styles"}}
	if err != nil || len(refs) != 2 || refs[0] != want[0] || refs[1] != want[1] {
		t.Fatalf("FieldsUsing = %+v, %v", refs, err)
	}
	if refs, _ := u.FieldsUsing(f.ctx, f.project, "venues"); refs == nil || len(refs) != 0 {
		t.Fatalf("an unused list: %#v; want an empty list", refs)
	}

	f.doc("band", "a", `{"genre":"`+rockValue+`"}`)
	binned := f.doc("band", "b", `{"genre":"`+rockValue+`"}`)
	if _, err := f.docs.SoftDelete(f.ctx, f.project, binned.ID); err != nil {
		t.Fatal(err)
	}
	f.doc("page", "c", `{"blocks":[{"_type":"setlist","styles":["`+popValue+`","`+rockValue+`"]}]}`)
	f.doc("band", "d", `{"genre":"`+popValue+`"}`)
	f.doc("other", "e", `{"genre":"`+rockValue+`"}`) // not a band: its genre is not the list field

	n, held, err := u.DocumentsHolding(f.ctx, f.project, "genres", rockValue)
	if err != nil || n != 3 || len(held) != 2 {
		t.Fatalf("DocumentsHolding(rock) = %d, %+v, %v; want 3 documents in 2 fields", n, held, err)
	}
	// A published document is counted once, not again for its history.
	f.published("band", "p", `{"genre":"`+popValue+`"}`)
	if n, _, _ := u.DocumentsHolding(f.ctx, f.project, "genres", popValue); n != 3 {
		t.Fatalf("DocumentsHolding(pop) = %d; want 3", n)
	}
	if n, held, _ := u.DocumentsHolding(f.ctx, f.project, "genres", jazzValue); n != 0 || held != nil {
		t.Fatalf("a value nobody holds: %d, %+v", n, held)
	}
	if n, _, _ := u.DocumentsHolding(f.ctx, f.project, "venues", rockValue); n != 0 {
		t.Fatalf("a list no field uses: %d", n)
	}
}

func TestListUsageFaults(t *testing.T) {
	f := newFixture(t)
	f.put("band", schema.KindContentType, schema.Field{Name: "genre", Type: schema.TypeEnum, List: "genres"})
	for _, step := range []string{"list", "components", "bodies"} {
		u := ListUsage{Service: &Service{Store: &faultStore{MemoryStore: f.store, fail: step}}}
		_, err1 := u.FieldsUsing(f.ctx, f.project, "genres")
		_, _, err2 := u.DocumentsHolding(f.ctx, f.project, "genres", rockValue)
		if !errors.Is(err1, errFault) && !errors.Is(err2, errFault) {
			t.Errorf("%s: %v, %v", step, err1, err2)
		}
	}
	// A body that is not JSON holds no value.
	u := ListUsage{Service: &Service{Store: &faultStore{MemoryStore: f.store, extra: []content.Body{{Type: "band", Raw: []byte("{")}}}}}
	if n, _, err := u.DocumentsHolding(f.ctx, f.project, "genres", rockValue); err != nil || n != 0 {
		t.Fatalf("not JSON: %d, %v", n, err)
	}
}

// failingLists answers every read with an error that is not "no such list".
type failingLists struct{}

func (failingLists) AllEntries(context.Context, uuid.UUID, string) ([]lists.Entry, error) {
	return nil, errors.New("the lists cannot be read")
}

// A default taken from a list must be one of its values, in a new component, a
// new field and a changed one (US-R222).
func TestADefaultMustBeInItsList(t *testing.T) {
	f := newFixture(t)
	store := lists.NewMemoryStore()
	f.svc.Lists = store
	if _, err := store.Create(f.ctx, f.project, lists.NewList{Name: "genres", Label: "Genres"}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.AddEntries(f.ctx, f.project, "genres", []lists.Entry{{Value: jazzValue}, {Value: popValue}}); err != nil {
		t.Fatal(err)
	}
	genre := func(name, list, value string) schema.Field {
		return schema.Field{Name: name, Type: schema.TypeEnum, List: list, Default: json.RawMessage(`"` + value + `"`)}
	}
	refused := func(what string, err error, field string) {
		t.Helper()
		if ps := settingsProblems(t, err); len(ps) != 1 || ps[0].Field != field || ps[0].Setting != "default" {
			t.Errorf("%s: problems = %+v, want the default of %s", what, ps, field)
		}
	}

	_, err := f.svc.Create(f.ctx, f.project, "album", schema.KindContentType, genre("genre", "genres", rockValue))
	refused("a new component", err, "genre")
	c, err := f.svc.Create(f.ctx, f.project, "album", schema.KindContentType, genre("genre", "genres", jazzValue), genre("mood", "genres", popValue))
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.svc.AddField(f.ctx, f.project, c.ID, FieldInput{Field: genre("style", "genres", rockValue)})
	refused("a new field", err, "style")
	_, err = f.svc.AddField(f.ctx, f.project, c.ID, FieldInput{Field: genre("style", "nowhere", rockValue)})
	refused("a list that is not there", err, "style")

	// The value goes out of the list. The field keeps it, also under a new name.
	if err := store.DeleteEntry(f.ctx, f.project, "genres", jazzValue); err != nil {
		t.Fatal(err)
	}
	c, err = f.svc.Save(f.ctx, f.project, c.ID, SaveInput{Version: c.Version, Fields: []FieldInput{
		{Field: genre("style", "genres", jazzValue), RenamedFrom: "genre"},
		{Field: genre("mood", "genres", popValue)},
	}})
	if err != nil {
		t.Fatalf("a rename was stopped by the old default: %v", err)
	}

	f.svc.Lists = failingLists{}
	if _, err := f.svc.AddField(f.ctx, f.project, c.ID, FieldInput{Field: str("note")}); err == nil || !strings.Contains(err.Error(), "cannot be read") {
		t.Errorf("Save with lists that fail = %v", err)
	}
	if _, err := f.svc.Create(f.ctx, f.project, "single", schema.KindContentType, genre("genre", "genres", popValue)); err == nil || !strings.Contains(err.Error(), "cannot be read") {
		t.Errorf("Create with lists that fail = %v", err)
	}
}
