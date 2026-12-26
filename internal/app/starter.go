package app

import (
	"context"
	"errors"
	"slices"
	"sync"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/30blackbirds/resotone/internal/components"
	"github.com/30blackbirds/resotone/internal/config"
	"github.com/30blackbirds/resotone/internal/lists"
	"github.com/30blackbirds/resotone/internal/orgs"
	"github.com/30blackbirds/resotone/internal/schema"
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

// copyModel gives a new project the components of another, and the lists their
// fields take values from, since such a field is no use without its list
// (US-R043). Documents, files and tags stay where they are.
func copyModel(st components.Store, ls lists.Store) func(ctx context.Context, from, to uuid.UUID) error {
	return func(ctx context.Context, from, to uuid.UUID) error {
		cs, err := st.List(ctx, from)
		if err != nil {
			return err
		}
		var used []string
		for i := range cs {
			cs[i].LiveName = "" // about the other project's document
			used = append(used, listsIn(cs[i].Fields)...)
		}
		slices.Sort(used)
		for _, name := range slices.Compact(used) {
			if err := copyList(ctx, ls, from, to, name); err != nil {
				return err
			}
		}
		_, err = components.Ensure(ctx, st, to, cs)
		return err
	}
}

// listsIn are the names of the lists that fields, and the fields in them, use.
func listsIn(fields []schema.Field) []string {
	var out []string
	for _, f := range fields {
		if f.List != "" {
			out = append(out, f.List)
		}
		out = append(out, listsIn(f.Of)...)
	}
	return out
}

func copyList(ctx context.Context, ls lists.Store, from, to uuid.UUID, name string) error {
	l, err := ls.Get(ctx, from, name)
	if errors.Is(err, lists.ErrNotFound) {
		return nil // the field has no values in the other project either
	}
	if err != nil {
		return err
	}
	entries, err := ls.AllEntries(ctx, from, name)
	if err != nil {
		return err
	}
	if _, err := ls.Create(ctx, to, lists.NewList{Name: l.Name, Label: l.Label}); err != nil || len(entries) == 0 {
		return err
	}
	_, err = ls.AddEntries(ctx, to, name, entries)
	return err
}

// newOrgStore is the organisations' store as this installation is set up: its
// limits, and new projects given their first components.
func newOrgStore(pool *pgxpool.Pool, st components.Store, cfg *config.Config) *orgs.Store {
	s := orgs.NewStore(pool)
	s.Caps = cfg.Caps
	s.Starter = starterComponents(st)
	s.CopyModel = copyModel(st, lists.NewPostgresStore(pool))
	return s
}

// devProjects makes a tenant that a dev request names a project of the default
// organisation, once per process (US-R056). It is nil, and nothing is made,
// unless on: the dev header is accepted and this is not production.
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
