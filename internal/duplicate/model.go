package duplicate

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/components"
	"github.com/30blackbirds/resotone/internal/lists"
	"github.com/30blackbirds/resotone/internal/schema"
)

// Model copies what a project's content is made of: its components and the
// lists their fields take values from.
type Model struct {
	Components components.Store
	Lists      lists.Store
}

// Copy gives a new project the components of another, and the lists their
// fields use, since such a field is no use without its list (US-R043).
// Documents, files and tags stay where they are.
func (m Model) Copy(ctx context.Context, from, to uuid.UUID) error {
	return m.copy(ctx, from, to, func(cs []schema.Component) ([]string, error) {
		var used []string
		for _, c := range cs {
			used = append(used, listsIn(c.Fields)...)
		}
		return used, nil
	})
}

// copyWhole is Copy for a copy of the whole project (US-R319): it has every
// list, and value gives the default values as they are there.
func (m Model) copyWhole(ctx context.Context, from, to uuid.UUID, value func(json.RawMessage) (json.RawMessage, error)) error {
	return m.copy(ctx, from, to, func(cs []schema.Component) ([]string, error) {
		for _, c := range cs {
			if err := changeDefaults(c.Fields, value); err != nil {
				return nil, err
			}
		}
		all, err := m.Lists.Lists(ctx, from)
		names := make([]string, len(all))
		for i, l := range all {
			names[i] = l.Name
		}
		return names, err
	})
}

// copy copies the components as prepare leaves them, after the lists it names.
// They are a part of making the project, which has its own entry in Activity.
func (m Model) copy(ctx context.Context, from, to uuid.UUID, prepare func([]schema.Component) ([]string, error)) error {
	ctx = activity.Quiet(ctx)
	cs, err := m.Components.List(ctx, from)
	if err != nil {
		return err
	}
	for i := range cs {
		cs[i].LiveName = "" // about the other project's document
	}
	used, err := prepare(cs)
	if err != nil {
		return err
	}
	slices.Sort(used)
	for _, name := range slices.Compact(used) {
		if err := m.copyList(ctx, from, to, name); err != nil {
			return err
		}
	}
	_, err = components.Ensure(ctx, m.Components, to, cs)
	return err
}

// changeDefaults puts what value makes of it in the place of every default
// value in fields, and in the fields in them.
func changeDefaults(fields []schema.Field, value func(json.RawMessage) (json.RawMessage, error)) error {
	for i := range fields {
		var err error
		if fields[i].Default, err = value(fields[i].Default); err != nil {
			return err
		}
		if err := changeDefaults(fields[i].Of, value); err != nil {
			return err
		}
	}
	return nil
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

func (m Model) copyList(ctx context.Context, from, to uuid.UUID, name string) error {
	l, err := m.Lists.Get(ctx, from, name)
	if errors.Is(err, lists.ErrNotFound) {
		return nil // the field has no values in the other project either
	}
	if err != nil {
		return err
	}
	entries, err := m.Lists.AllEntries(ctx, from, name)
	if err != nil {
		return err
	}
	if _, err := m.Lists.Create(ctx, to, lists.NewList{Name: l.Name, Label: l.Label}); err != nil || len(entries) == 0 {
		return err
	}
	_, err = m.Lists.AddEntries(ctx, to, name, entries)
	return err
}
