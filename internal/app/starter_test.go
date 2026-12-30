package app

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/components"
	"github.com/30blackbirds/resotone/internal/config"
	"github.com/30blackbirds/resotone/internal/orgs"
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
