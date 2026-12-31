package components

import (
	"encoding/json"
	"slices"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/schema"
)

// What a change of the content model writes in Activity (US-R341): one entry
// for what was done, not for the pages and other components it changed on the
// way. The component decides what it is called, not the route: a navigation, and
// the new name of a global component, are changes to the global settings, where
// people see them.

func entry(a activity.Named[activity.None], project uuid.UUID, c schema.Component) activity.Entry {
	return a.In(project, c.ID, c.Name, activity.None{})
}

func fieldEntry(a activity.Named[activity.Field], project uuid.UUID, c schema.Component, field string) activity.Entry {
	return a.In(project, c.ID, c.Name, activity.Field{Field: field})
}

func created(project uuid.UUID, c schema.Component) activity.Entry {
	if c.IsNavigation() {
		return entry(activity.GlobalNavigationCreated, project, c)
	}
	return entry(activity.ComponentCreated, project, c)
}

func renamedTo(project uuid.UUID, c schema.Component) activity.Entry {
	switch {
	case c.IsNavigation():
		return entry(activity.GlobalNavigationRenamed, project, c)
	case c.Kind == schema.KindGlobal:
		return entry(activity.GlobalRenamed, project, c)
	}
	return entry(activity.ComponentRenamed, project, c)
}

func deleted(project uuid.UUID, c schema.Component) activity.Entry {
	if c.IsNavigation() {
		return entry(activity.GlobalNavigationRemoved, project, c)
	}
	return entry(activity.ComponentDeleted, project, c)
}

// saved is the entries of a save that made was into now: one for each field that
// is new, or has another name or type, and one for the rest, with the names of
// the fields whose other settings changed. That one names none when only the
// order or the columns of the list changed.
func saved(project uuid.UUID, was, now schema.Component, renames [][2]string) []activity.Entry {
	before := map[string]schema.Field{} // by the name the field has now
	var order []string
	for _, f := range was.ActiveFields() {
		// "Show only when" follows a field that is renamed.
		f.ShowWhen = renamed([]string{f.ShowWhen}, renames)[0]
		name := renamed([]string{f.Name}, renames)[0]
		before[name], order = f, append(order, name)
	}
	var out []activity.Entry
	var kept, changed []string
	for _, f := range now.ActiveFields() {
		old, ok := before[f.Name]
		if !ok {
			out = append(out, fieldEntry(activity.FieldAdded, project, now, f.Name))
			continue
		}
		kept = append(kept, f.Name)
		if old.Name != f.Name {
			out = append(out, activity.FieldRenamedTo.In(project, now.ID, now.Name, activity.FieldRenamed{From: old.Name, To: f.Name}))
			old.Name = f.Name
		}
		switch {
		case old.Type != f.Type:
			out = append(out, fieldEntry(activity.FieldTypeChanged, project, now, f.Name))
		case !sameField(old, f):
			changed = append(changed, f.Name)
		}
	}
	columns := slices.Equal(renamed(was.ListColumns, renames), now.ListColumns)
	if len(changed) > 0 || !columns || !slices.Equal(order, kept) {
		out = append(out, activity.ComponentUpdated.In(project, now.ID, now.Name, activity.Changed{Fields: changed}))
	}
	return out
}

// sameField compares fields as they are stored.
func sameField(a, b schema.Field) bool {
	x, errA := json.Marshal(a)
	y, errB := json.Marshal(b)
	return errA == nil && errB == nil && string(x) == string(y)
}
