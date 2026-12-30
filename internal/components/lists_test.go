package components

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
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

	refs := u.fieldsUsing(t, f, "genres")
	want := []lists.FieldRef{{Component: "band", Field: "genre"}, {Component: "setlist", Field: "styles"}}
	if !reflect.DeepEqual(refs, want) {
		t.Fatalf("FieldsUsing = %+v", refs)
	}
	if refs := u.fieldsUsing(t, f, "venues"); len(refs) != 0 {
		t.Fatalf("an unused list: %#v", refs)
	}

	f.doc("band", "a", `{"genre":"`+rockValue+`"}`)
	binned := f.doc("band", "b", `{"genre":"`+rockValue+`"}`)
	if _, err := f.docs.SoftDelete(f.ctx, f.project, binned.ID); err != nil {
		t.Fatal(err)
	}
	f.doc("page", "c", `{"blocks":[{"_type":"setlist","styles":["`+popValue+`","`+rockValue+`"]}]}`)
	f.doc("band", "d", `{"genre":"`+popValue+`"}`)
	f.doc("other", "e", `{"genre":"`+rockValue+`"}`) // not a band: its genre is not the list field

	use := u.use(t, f, "genres", rockValue)
	if use.Documents != 3 || use.Live != 0 || !reflect.DeepEqual(use.Fields, want) {
		t.Fatalf("use of rock = %+v; want 3 documents in 2 fields", use)
	}
	// A published document is counted once, not again for its history. One that
	// is live but was given another value since is both held and live.
	f.published("band", "p", `{"genre":"`+popValue+`"}`)
	if use := u.use(t, f, "genres", popValue); use.Documents != 3 || use.Live != 1 {
		t.Fatalf("use of pop = %+v; want 3 documents, 1 live", use)
	}
	if use := u.use(t, f, "genres", jazzValue); use.Documents != 0 || use.Fields != nil {
		t.Fatalf("a value nobody holds: %+v", use)
	}
	if use := u.use(t, f, "venues", rockValue); use.Documents != 0 {
		t.Fatalf("a list no field uses: %+v", use)
	}
}

func (u ListUsage) model(t *testing.T, f *fixture, fn func(lists.Model) error) {
	t.Helper()
	if err := u.Read(f.ctx, f.project, fn); err != nil {
		t.Fatal(err)
	}
}

func (u ListUsage) fieldsUsing(t *testing.T, f *fixture, list string) (refs []lists.FieldRef) {
	t.Helper()
	u.model(t, f, func(m lists.Model) (err error) { refs, err = m.FieldsUsing(list); return err })
	return refs
}

func (u ListUsage) use(t *testing.T, f *fixture, list, value string) (use lists.Use) {
	t.Helper()
	u.model(t, f, func(m lists.Model) (err error) { use, err = m.Use(list, value); return err })
	return use
}

// The confirmation stands for exactly who holds the value: another document,
// one that is published, another field or another default makes it another.
func TestTheConfirmationOfAListValue(t *testing.T) {
	f := newFixture(t)
	genre := schema.Field{Name: "genre", Type: schema.TypeEnum, List: "genres"}
	band := f.put("band", schema.KindContentType, genre)
	doc := f.doc("band", "a", `{"genre":"`+rockValue+`"}`)
	u := ListUsage{Service: f.svc}
	seen := map[string]string{}
	differs := func(what string) {
		t.Helper()
		c := u.use(t, f, "genres", rockValue).Confirm
		if before, ok := seen[c]; ok || c == "" {
			t.Errorf("%s: the confirmation %q is that of %s", what, c, before)
		}
		seen[c] = what
	}
	differs("one document")
	if u.use(t, f, "genres", jazzValue).Confirm == u.use(t, f, "genres", popValue).Confirm {
		t.Error("two free values have one confirmation")
	}
	f.doc("band", "b", `{"genre":"`+rockValue+`"}`)
	differs("two documents")
	if _, err := f.docs.Publish(f.ctx, f.project, doc.ID); err != nil {
		t.Fatal(err)
	}
	differs("one of them live")
	genre.Default = json.RawMessage(`"` + rockValue + `"`)
	band.Fields = []schema.Field{genre}
	f.store.Put(f.project, band)
	differs("a default")
	if use := u.use(t, f, "genres", rockValue); len(use.Defaults) != 1 || use.Defaults[0].String() != "band.genre" {
		t.Errorf("defaults = %+v", use.Defaults)
	}
	f.doc("band", "c", `{"genre":"`+jazzValue+`"}`)
	if c := u.use(t, f, "genres", rockValue).Confirm; seen[c] != "a default" {
		t.Error("a document with another value changed the confirmation")
	}
}

// US-R252, US-R258: an older "List of objects" keeps its fields inside the
// field. They use the list as any other does, in every language.
func TestAListUsedInsideAListOfObjects(t *testing.T) {
	f := newFixture(t)
	mood := schema.Field{Name: "mood", Label: "Mood", Type: schema.TypeEnum, List: "genres", Multiple: true}
	f.put("album", schema.KindContentType,
		schema.Field{Name: "tracks", Type: schema.TypeArray, Of: []schema.Field{str("title"), mood}},
		schema.Field{Name: "notes", Type: schema.TypeArray, I18n: true, Of: []schema.Field{mood}})
	u := ListUsage{Service: f.svc}
	want := []lists.FieldRef{{Component: "album", Field: "notes.mood", Label: "Mood"}, {Component: "album", Field: "tracks.mood", Label: "Mood"}}
	if got := u.fieldsUsing(t, f, "genres"); !reflect.DeepEqual(got, want) {
		t.Fatalf("fields = %+v", got)
	}
	f.doc("album", "a", `{"tracks":[{"mood":["`+popValue+`"]},{"mood":["`+rockValue+`","`+popValue+`"]},"odd",{}]}`)
	f.doc("album", "b", `{"notes":{"da":[{"mood":["`+rockValue+`"]}],"en":[]}}`)
	f.doc("album", "c", `{"tracks":[{"title":"`+rockValue+`"}],"notes":"odd"}`)
	if got := u.use(t, f, "genres", rockValue); got.Documents != 2 || !reflect.DeepEqual(got.Fields, want) {
		t.Errorf("rock = %+v", got)
	}
	if got := u.use(t, f, "genres", popValue); got.Documents != 1 || !reflect.DeepEqual(got.Fields, want[1:]) {
		t.Errorf("pop = %+v", got)
	}
}

// listService is the lists as the app wires them, on the fixture's store.
func (f *fixture) listService(values ...string) *lists.Service {
	f.t.Helper()
	store := lists.NewMemoryStore()
	f.store.SetLists(store)
	s := &lists.Service{Store: store, Usage: ListUsage{Service: f.svc}}
	if _, err := s.Create(f.ctx, f.project, lists.NewList{Name: "genres", Label: "Genres"}); err != nil {
		f.t.Fatal(err)
	}
	for _, v := range values {
		if _, err := s.AddEntries(f.ctx, f.project, "genres", []lists.Entry{{Value: v}}); err != nil {
			f.t.Fatal(err)
		}
	}
	return s
}

// US-R252: every field that uses a list follows its new technical name, also
// inside nested components, lists of objects and deleted fields. Documents are
// not touched, and a deleted field is restored onto the list.
func TestFieldsFollowAListsNewName(t *testing.T) {
	f := newFixture(t)
	s := f.listService(rockValue)
	genre := schema.Field{Name: "genre", Type: schema.TypeEnum, List: "genres"}
	gone := genre
	gone.Name, gone.Removed = "style", true
	deep := schema.Field{Name: "sets", Type: schema.TypeArray, Of: []schema.Field{{Name: "tracks", Type: schema.TypeArray, Of: []schema.Field{genre}}}}
	band := f.put("band", schema.KindContentType, genre, gone, deep)
	card := f.put("card", schema.KindNestable, genre)
	other := f.put("venue", schema.KindContentType, schema.Field{Name: "city", Type: schema.TypeEnum, List: "cities"})
	doc := f.doc("band", "a", `{"genre":"`+rockValue+`"}`)

	name := "styles"
	if _, err := s.Update(f.ctx, f.project, "genres", lists.Patch{Name: &name}); err != nil {
		t.Fatal(err)
	}
	got := f.get(band.ID)
	if got.Fields[0].List != name || got.Fields[1].List != name || !got.Fields[1].Removed || got.Fields[2].Of[0].Of[0].List != name || got.Version != band.Version+1 {
		t.Errorf("band = %+v", got)
	}
	if got := f.get(card.ID); got.Fields[0].List != name {
		t.Errorf("card = %+v", got)
	}
	if got := f.get(other.ID); got.Fields[0].List != "cities" || got.Version != other.Version {
		t.Errorf("a field of another list = %+v", got)
	}
	if now, err := f.docs.Get(f.ctx, f.project, doc.ID); err != nil || now.Version != doc.Version || string(now.Body) != string(doc.Body) {
		t.Errorf("the document = %+v, %v", now, err)
	}
	if len(f.changed) == 0 {
		t.Error("nobody was told that the model changed")
	}
	if _, err := f.svc.RestoreField(f.ctx, f.project, band.ID, "style", band.Version+1); err != nil {
		t.Errorf("restore after the rename = %v", err)
	}
	// Onto a name that is taken: nothing follows.
	if _, err := s.Create(f.ctx, f.project, lists.NewList{Name: "moods"}); err != nil {
		t.Fatal(err)
	}
	name = "moods"
	if _, err := s.Update(f.ctx, f.project, "styles", lists.Patch{Name: &name}); !errors.Is(err, lists.ErrConflict) {
		t.Errorf("onto a taken name = %v", err)
	}
	if got := f.get(card.ID); got.Fields[0].List != "styles" {
		t.Errorf("after a refused rename = %+v", got)
	}
}

// A deleted field whose list is gone cannot be restored, and the refusal names
// the list (US-R252). A field cannot be pointed at a list that is not there.
func TestAFieldNeedsItsList(t *testing.T) {
	f := newFixture(t)
	s := f.listService(rockValue)
	genre := schema.Field{Name: "genre", Type: schema.TypeEnum, List: "genres"}
	tracks := schema.Field{Name: "tracks", Type: schema.TypeArray, Of: []schema.Field{genre}}
	c := f.put("band", schema.KindContentType, genre, tracks)
	refused := func(what string, err error, field string) {
		t.Helper()
		if ps := settingsProblems(t, err); len(ps) != 1 || ps[0].Field != field || ps[0].Setting != "list" || ps[0].Message != "the project has no list genres" {
			t.Errorf("%s = %+v", what, ps)
		}
	}
	if err := s.Delete(f.ctx, f.project, "genres"); !errors.Is(err, lists.ErrInUse) {
		t.Fatalf("delete a list in use = %v", err)
	}
	for _, name := range []string{"genre", "tracks"} {
		if _, _, err := f.svc.RemoveField(f.ctx, f.project, c.ID, name, f.get(c.ID).Version); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Delete(f.ctx, f.project, "genres"); err != nil {
		t.Fatalf("delete a list only deleted fields use = %v", err)
	}
	for _, name := range []string{"genre", "tracks"} {
		_, err := f.svc.RestoreField(f.ctx, f.project, c.ID, name, f.get(c.ID).Version)
		refused("restore "+name, err, name)
	}
	_, err := f.svc.AddField(f.ctx, f.project, c.ID, FieldInput{Field: schema.Field{Name: "style", Type: schema.TypeEnum, List: "genres"}})
	refused("a new field", err, "style")
	_, err = f.svc.Create(f.ctx, f.project, "album", schema.KindContentType, genre)
	refused("a new component", err, "genre")

	// A field that already names a list that is gone does not stop another change.
	old := f.put("venue", schema.KindContentType, genre)
	if _, err := f.svc.AddField(f.ctx, f.project, old.ID, FieldInput{Field: str("note")}); err != nil {
		t.Errorf("a save that leaves it alone = %v", err)
	}
}

// US-R255: a value that is gone from the list is no default for a new document,
// a component made in one, or the ones a new Component field gives documents.
func TestADefaultThatIsGoneFillsNothing(t *testing.T) {
	f := newFixture(t)
	s := f.listService(rockValue, jazzValue)
	field := func(name, def string, multiple bool) schema.Field {
		return schema.Field{Name: name, Type: schema.TypeEnum, List: "genres", Multiple: multiple, Default: json.RawMessage(def)}
	}
	f.put("card", schema.KindNestable, field("genre", `"`+rockValue+`"`, false))
	band := f.put("band", schema.KindContentType,
		field("genre", `"`+rockValue+`"`, false), field("other", `"`+jazzValue+`"`, false), field("styles", `["`+rockValue+`"]`, true),
		schema.Field{Name: "card", Type: schema.TypeComponent, Component: "card"})
	regs := &Registries{Store: f.store, Lists: s.Store, TTL: -1}
	body := func() string {
		t.Helper()
		reg, err := regs.Registry(f.ctx, f.project)
		if err != nil {
			t.Fatal(err)
		}
		var v map[string]any
		if err := json.Unmarshal(schema.ApplyDefaults(reg, "band", json.RawMessage(`{}`)), &v); err != nil {
			t.Fatal(err)
		}
		if card, ok := v["card"].(map[string]any); ok {
			delete(card, "_key")
		}
		raw, _ := json.Marshal(v)
		return string(raw)
	}
	if got, want := body(), `{"card":{"_type":"card","genre":"`+rockValue+`"},"genre":"`+rockValue+`","other":"`+jazzValue+`","styles":["`+rockValue+`"]}`; got != want {
		t.Fatalf("before = %s\nwant     %s", got, want)
	}
	use, err := s.EntryUse(f.ctx, f.project, "genres", rockValue)
	if err != nil || use.Documents != 0 || len(use.Defaults) != 3 {
		t.Fatalf("use = %+v, %v", use, err)
	}
	if err := s.DeleteEntry(f.ctx, f.project, "genres", rockValue, use.Confirm); err != nil {
		t.Fatal(err)
	}
	if got, want := body(), `{"card":{"_type":"card"},"other":"`+jazzValue+`"}`; got != want {
		t.Errorf("after = %s\nwant    %s", got, want)
	}
	// The setting itself stays, for the field's settings to say so.
	if got := f.get(band.ID); string(got.Fields[0].Default) != `"`+rockValue+`"` {
		t.Errorf("the default was changed: %s", got.Fields[0].Default)
	}

	page := f.put("page", schema.KindContentType, str("title"))
	doc := f.doc("page", "p", `{}`)
	in := []FieldInput{{Field: str("title")}, {Field: schema.Field{Name: "card", Type: schema.TypeComponent, Component: "card"}}}
	var filled *FilledError
	if err := f.saveFields(page.ID, in...); !errors.As(err, &filled) {
		t.Fatalf("a new Component field = %v", err)
	}
	in[1].ConfirmFilled = filled.Fields[0].Confirm
	if err := f.saveFields(page.ID, in...); err != nil {
		t.Fatal(err)
	}
	if now, err := f.docs.Get(f.ctx, f.project, doc.ID); err != nil || strings.Contains(string(now.Body), rockValue) || !strings.Contains(string(now.Body), "card") {
		t.Errorf("the document = %s, %v", now.Body, err)
	}

	regs.Lists = failingLists{}
	if _, err := regs.Registry(f.ctx, f.project); err == nil {
		t.Error("a registry was made without the lists it needs")
	}
}

func TestListUsageFaults(t *testing.T) {
	f := newFixture(t)
	f.put("band", schema.KindContentType, schema.Field{Name: "genre", Type: schema.TypeEnum, List: "genres"})
	for step, reads := range map[string]struct{ fields, use, follow bool }{
		"components": {true, true, true}, "bodies": {use: true}, "update": {follow: true},
	} {
		u := ListUsage{Service: &Service{Store: &faultStore{MemoryStore: f.store, fail: step}}}
		for what, call := range map[string]struct {
			fails bool
			fn    func(lists.Model) error
		}{
			"fields": {reads.fields, func(m lists.Model) error { _, err := m.FieldsUsing("genres"); return err }},
			"use":    {reads.use, func(m lists.Model) error { _, err := m.Use("genres", rockValue); return err }},
			"follow": {reads.follow, func(m lists.Model) error { return m.Follow("genres", "genres") }},
		} {
			if err := u.Read(f.ctx, f.project, call.fn); call.fails && !errors.Is(err, errFault) || !call.fails && err != nil {
				t.Errorf("%s with %s failing: %v", what, step, err)
			}
		}
	}
	// A body that is not JSON holds no value.
	u := ListUsage{Service: &Service{Store: &faultStore{MemoryStore: f.store, extra: []content.Body{{Type: "band", Raw: []byte("{")}}}}}
	if use := u.use(t, f, "genres", rockValue); use.Documents != 0 {
		t.Fatalf("not JSON: %+v", use)
	}
}

// failingLists answers every read with an error that is not "no such list".
type failingLists struct{ lists.Store }

func (failingLists) Get(context.Context, uuid.UUID, string) (lists.List, error) {
	return lists.List{}, errors.New("the lists cannot be read")
}

func (failingLists) AllEntries(context.Context, uuid.UUID, string) ([]lists.Entry, error) {
	return nil, errors.New("the lists cannot be read")
}

// A default taken from a list must be one of its values, in a new component, a
// new field and a changed one (US-R222).
func TestADefaultMustBeInItsList(t *testing.T) {
	f := newFixture(t)
	store := lists.NewMemoryStore()
	f.store.SetLists(store)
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

	f.store.SetLists(failingLists{})
	if _, err := f.svc.AddField(f.ctx, f.project, c.ID, FieldInput{Field: str("note")}); err == nil || !strings.Contains(err.Error(), "cannot be read") {
		t.Errorf("Save with lists that fail = %v", err)
	}
	if _, err := f.svc.Create(f.ctx, f.project, "single", schema.KindContentType, genre("genre", "genres", popValue)); err == nil || !strings.Contains(err.Error(), "cannot be read") {
		t.Errorf("Create with lists that fail = %v", err)
	}
}
