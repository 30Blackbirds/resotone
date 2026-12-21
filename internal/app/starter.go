package app

import (
	"context"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/components"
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

// withStarter returns s with new projects given their starter components.
func withStarter(s *orgs.Store, st components.Store) *orgs.Store {
	s.Starter = starterComponents(st)
	return s
}
