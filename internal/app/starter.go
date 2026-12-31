package app

import (
	"context"
	"sync"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/components"
	"github.com/30blackbirds/resotone/internal/config"
	"github.com/30blackbirds/resotone/internal/duplicate"
	"github.com/30blackbirds/resotone/internal/lists"
	"github.com/30blackbirds/resotone/internal/orgs"
	"github.com/30blackbirds/resotone/internal/schema/fixture"
)

// starterComponents gives a project created from now on the same model that
// every project had before components moved into the database (migration
// 0020), so a new project's editor has something to write in. The demo types
// are not part of it. A project's admins change or remove them like any other
// component.
func starterComponents(st components.Store) func(context.Context, uuid.UUID) error {
	return func(ctx context.Context, project uuid.UUID) error {
		reg, err := fixture.Registry()
		if err != nil {
			return err
		}
		_, err = components.Ensure(activity.Quiet(ctx), st, project, fixture.Components(reg))
		return err
	}
}

// newOrgStore is the organisations' store as this installation is set up: its
// limits, and new projects given their first components.
func newOrgStore(pool *pgxpool.Pool, st components.Store, cfg *config.Config) *orgs.Store {
	s := orgs.NewStore(pool)
	s.Caps = cfg.Caps
	s.Starter = starterComponents(st)
	s.CopyModel = duplicate.Model{Components: st, Lists: lists.NewPostgresStore(pool)}.Copy
	return s
}

// devProjects makes a tenant that a dev request or a token names a project of
// the default organisation, once per process (US-R056, US-R067). It is nil, and
// nothing is made, unless on (config.DevProjects).
func devProjects(s projectMaker, on bool) func(context.Context, uuid.UUID) error {
	if !on {
		return nil
	}
	// Studio's first requests come at the same moment: one makes the project.
	var mu sync.Mutex
	known := map[uuid.UUID]bool{}
	return func(ctx context.Context, id uuid.UUID) error {
		mu.Lock()
		defer mu.Unlock()
		if known[id] {
			return nil
		}
		_, err := s.EnsureProject(ctx, id)
		known[id] = err == nil
		return err
	}
}

// projectMaker is the part of orgs.Store devProjects uses.
type projectMaker interface {
	EnsureProject(ctx context.Context, id uuid.UUID) (bool, error)
}
