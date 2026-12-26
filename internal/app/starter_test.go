package app

import (
	"context"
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
