package components

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/activity/activitytest"
	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/lists"
	"github.com/30blackbirds/resotone/internal/schema"
)

func TestMemoryActivity(t *testing.T) {
	f := newFixture(t)
	log := activity.NewMemoryStore()
	f.store.SetActivity(log)
	entries := lists.NewMemoryStore()
	entries.SetActivity(log)
	f.store.SetLists(entries)
	RunActivityContract(t, f.svc, &lists.Service{Store: entries, Usage: ListUsage{Service: f.svc}}, log.Rows)
}

// RunActivityContract is what the content model and the lists write in Activity
// (US-R341), in either store: one entry for each thing that was done, and none
// for what changed nothing or was refused.
func RunActivityContract(t *testing.T, s *Service, ls *lists.Service, rows func(place uuid.UUID) []activity.Row) {
	t.Helper()
	project, person := uuid.New(), uuid.New()
	ctx := auth.WithActor(context.Background(), auth.Actor{Sub: "s", UserID: person})
	watch := activitytest.Watch{Rows: rows, By: activity.Actor{Kind: activity.ByPerson, Person: person}}
	expect := func(what string, want ...string) {
		t.Helper()
		watch.Expect(t, what, project, want...)
	}
	c := func(c schema.Component, err error) schema.Component {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	ok := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	save := func(of schema.Component, fields ...FieldInput) schema.Component {
		t.Helper()
		return c(s.Save(ctx, project, of.ID, SaveInput{Version: of.Version, Fields: fields}))
	}

	album := c(s.Create(ctx, project, "album", schema.KindContentType))
	expect("create", `component.created album`)
	if _, err := s.Create(ctx, project, "album", schema.KindContentType); !errors.Is(err, ErrNameTaken) {
		t.Fatalf("a taken name = %v", err)
	}
	expect("a taken name")

	album = save(album, inputs(str("artist"), str("label"), str("side"))...)
	expect("three new fields", `field.added album {"field":"artist"}`, `field.added album {"field":"label"}`, `field.added album {"field":"side"}`)
	album = save(album, inputs(str("artist"), str("label"), str("side"))...)
	expect("the same fields again")

	artist, label := str("artist"), text("label")
	artist.Label = "Artist"
	album = save(
		album,
		FieldInput{Field: artist}, FieldInput{Field: label},
		FieldInput{Field: str("part"), RenamedFrom: "side"}, FieldInput{Field: text("notes")},
	)
	expect("a setting, a type, a name and a new field",
		`field.type_changed album {"field":"label"}`, `field.renamed album {"from":"side","to":"part"}`,
		`field.added album {"field":"notes"}`, `component.updated album {"fields":["artist"]}`)
	album = save(album, inputs(label, artist, str("part"), text("notes"))...)
	expect("another order", `component.updated album`)
	if _, err := s.Save(ctx, project, album.ID, SaveInput{Version: 1, Fields: inputs(label)}); !errors.Is(err, ErrStale) {
		t.Fatalf("an old version = %v", err)
	}
	expect("an old version")

	album = c(s.AddField(ctx, project, album.ID, FieldInput{Field: str("format")}))
	expect("add a field", `field.added album {"field":"format"}`)
	album, _, err := s.RemoveField(ctx, project, album.ID, "format", album.Version)
	ok(err)
	expect("remove a field", `field.deleted album {"field":"format"}`)
	album = c(s.RestoreField(ctx, project, album.ID, "format", album.Version))
	expect("restore a field", `field.restored album {"field":"format"}`)

	album = c(s.Rename(ctx, project, album.ID, "release", album.Version))
	expect("rename", `component.renamed release`)
	album = c(s.Rename(ctx, project, album.ID, "release", album.Version))
	expect("the same name")
	ok(s.Delete(ctx, project, album.ID))
	expect("delete", `component.deleted release`)

	footer := c(s.Create(ctx, project, "footer", schema.KindGlobal))
	c(s.Rename(ctx, project, footer.ID, "bottom", footer.Version))
	expect("a global component", `component.created footer`, `global.renamed bottom`)
	menu := c(s.Create(ctx, project, "menu", schema.KindGlobal, schema.Field{Name: "items", Type: schema.TypeNavigation}))
	c(s.Rename(ctx, project, menu.ID, "main", menu.Version))
	ok(s.RemoveNavigation(ctx, project, menu.ID))
	expect("a navigation", `global.navigation_created menu`, `global.navigation_renamed main`, `global.navigation_removed main`)

	listsContract(t, s, ls, project, ctx, expect)
}

func listsContract(t *testing.T, s *Service, ls *lists.Service, project uuid.UUID, ctx context.Context, expect func(string, ...string)) {
	t.Helper()
	ok := func(_ any, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ok(ls.Create(ctx, project, lists.NewList{Name: "genres", Label: "Genres"}))
	expect("create a list", `list.created Genres`)
	if _, err := ls.Create(ctx, project, lists.NewList{Name: "genres"}); !errors.Is(err, lists.ErrConflict) {
		t.Fatalf("a taken list = %v", err)
	}
	expect("a taken list")
	ok(ls.AddEntries(ctx, project, "genres", []lists.Entry{{Value: rockValue}, {Value: popValue}}))
	expect("two entries", `list.entries_added Genres {"count":2}`)

	names := map[string]string{"en": "A name"}
	for _, want := range [][]string{{`list.entry_updated Genres`}, nil} {
		ok(ls.UpdateEntry(ctx, project, "genres", rockValue, lists.EntryPatch{Names: &names}))
		expect("the names of an entry", want...)
	}
	for _, want := range [][]string{{`list.entry_moved Genres`}, nil} {
		ok(nil, ls.MoveEntry(ctx, project, "genres", rockValue, 1))
		expect("move an entry", want...)
	}
	file := lists.File{Languages: []string{"en"}, Rows: []lists.Row{
		{Line: 2, Value: rockValue, Names: map[string]string{"en": "A name"}},
		{Line: 3, Value: "more", Names: map[string]string{"en": "More"}},
	}}
	for _, want := range [][]string{{`list.imported Genres {"count":1}`}, nil} {
		ok(ls.Import(ctx, project, "genres", file, ""))
		expect("import", want...)
	}
	ok(nil, ls.DeleteEntry(ctx, project, "genres", popValue, ""))
	expect("delete an entry", `list.entry_deleted Genres`)

	ok(s.Create(ctx, project, "song", schema.KindContentType, schema.Field{Name: "genre", Type: schema.TypeEnum, List: "genres"}))
	expect("a component", `component.created song`)
	name, label := "styles", "Styles"
	for _, want := range [][]string{{`list.renamed Styles`}, nil} {
		ok(ls.Update(ctx, project, map[bool]string{true: "genres", false: name}[want != nil], lists.Patch{Name: &name, Label: &label}))
		expect("rename a list that a field uses", want...)
	}
	if err := ls.Delete(ctx, project, name); !errors.Is(err, lists.ErrInUse) {
		t.Fatalf("delete a list in use = %v", err)
	}
	expect("a list in use")
	ok(ls.Create(ctx, project, lists.NewList{Name: "old", Label: "Old"}))
	ok(nil, ls.Delete(ctx, project, "old"))
	expect("a list nothing uses", `list.created Old`, `list.deleted Old`)
}
