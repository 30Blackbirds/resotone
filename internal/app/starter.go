package app

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/30blackbirds/resotone/internal/components"
	"github.com/30blackbirds/resotone/internal/config"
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
		_, err = components.Ensure(ctx, st, project, fixture.Components(reg))
		return err
	}
}

// newOrgStore is the organisations' store as this installation is set up: its
// limits, and new projects given their starter components.
func newOrgStore(pool *pgxpool.Pool, st components.Store, cfg *config.Config) *orgs.Store {
	s := orgs.NewStore(pool)
	s.Caps = cfg.Caps
	s.Starter = starterComponents(st)
	return s
}
