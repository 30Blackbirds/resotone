package app

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/components"
	"github.com/30blackbirds/resotone/internal/config"
	"github.com/30blackbirds/resotone/internal/lists"
	"github.com/30blackbirds/resotone/internal/orgs"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/testfake"
)

// A new project gets the starter model, without the demo types, and running
// it twice adds nothing.
func TestStarterComponents(t *testing.T) {
	st := components.NewMemoryStore(nil)
	caps := orgs.Caps{OrgsPerPerson: 1, ProjectsPerOrg: 2, OpenInvitationsPerOrg: 3}
	s := newOrgStore(nil, st, &config.Config{Caps: caps})
	if s.Caps != caps {
		t.Errorf("caps = %+v, want the installation's", s.Caps)
	}
	p := uuid.New()
	for range 2 {
		if err := s.Starter(context.Background(), p); err != nil {
			t.Fatal(err)
		}
	}
	reg, err := (&components.Registries{Store: st}).Registry(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := reg.DocType("post"); !ok {
		t.Error("a new project has no post type")
	}
	if _, ok := reg.DocType("band"); ok {
		t.Error("a new project has the demo type band")
	}
}

// A project made from another gets its components and the lists their fields
// use, and nothing else of it (US-R043).
func TestCopyModel(t *testing.T) {
	ctx := context.Background()
	st, ls := components.NewMemoryStore(nil), lists.NewMemoryStore()
	from, to := uuid.New(), uuid.New()
	genre := lists.Entry{Value: "genre", Names: map[string]string{"en": testfake.Tag(0)}}
	for _, name := range []string{"genres", "moods", "unused"} {
		if _, err := ls.Create(ctx, from, lists.NewList{Name: name, Label: name}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := ls.AddEntries(ctx, from, "genres", []lists.Entry{genre}); err != nil {
		t.Fatal(err)
	}
	svc := &components.Service{Store: st}
	if _, err := svc.Create(ctx, from, "album", schema.KindContentType,
		schema.Field{Name: "genre", Type: schema.TypeEnum, List: "genres"},
		schema.Field{Name: "tracks", Type: schema.TypeArray, Of: []schema.Field{
			{Name: "mood", Type: schema.TypeEnum, List: "moods"}, {Name: "gone", Type: schema.TypeEnum, List: "nowhere"},
		}}); err != nil {
		t.Fatal(err)
	}
	if err := copyModel(st, ls)(ctx, from, to); err != nil {
		t.Fatal(err)
	}
	cs, err := st.List(ctx, to)
	if err != nil || len(cs) != 1 || cs[0].Name != "album" || len(cs[0].Fields) != 2 {
		t.Fatalf("copied components = %+v, %v", cs, err)
	}
	got, err := ls.Lists(ctx, to)
	if err != nil || len(got) != 2 {
		t.Fatalf("copied lists = %+v, %v; want genres and moods", got, err)
	}
	if es, err := ls.AllEntries(ctx, to, "genres"); err != nil || len(es) != 1 || es[0].Names["en"] != testfake.Tag(0) {
		t.Errorf("copied entries = %+v, %v", es, err)
	}
	if was, _ := st.List(ctx, from); len(was) != 1 || was[0].ID == cs[0].ID {
		t.Errorf("the copy is not its own component: %+v, %+v", was, cs)
	}
}

type countingMaker struct {
	made []uuid.UUID
	err  error
}

func (c *countingMaker) EnsureProject(_ context.Context, id uuid.UUID) (bool, error) {
	c.made = append(c.made, id)
	return true, c.err
}

// A tenant named by a dev request becomes a project once; a failure is tried
// again; and where the dev header is not accepted, or in production, nothing
// is ever made (US-R056).
func TestDevProjects(t *testing.T) {
	ctx := context.Background()
	m := &countingMaker{err: errors.New("down")}
	if devProjects(m, false) != nil {
		t.Fatal("projects are made with the dev header off")
	}
	ensure := devProjects(m, true)
	a, b := uuid.New(), uuid.New()
	if ensure(ctx, a) == nil {
		t.Error("the failure was not reported")
	}
	m.err = nil
	for _, id := range []uuid.UUID{a, a, b, a} {
		if err := ensure(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	if want := []uuid.UUID{a, a, b}; !slices.Equal(m.made, want) {
		t.Errorf("made %v, want %v", m.made, want)
	}
}
