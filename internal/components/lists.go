package components

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/lists"
	"github.com/30blackbirds/resotone/internal/schema"
)

// ListUsage tells the lists what uses them (US-R252, US-R255, US-R258): which
// fields take their choices from a list, and which documents hold one of its
// values. It is the lists.Usage the app wires.
type ListUsage struct{ Service *Service }

var _ lists.Usage = ListUsage{}

// Read implements lists.Usage.
func (u ListUsage) Read(ctx context.Context, tenant uuid.UUID, fn func(lists.Model) error) error {
	return u.Service.Store.Change(ctx, tenant, func(tx Tx) error { return fn(listModel{tx}) })
}

// Change implements lists.Usage.
func (u ListUsage) Change(ctx context.Context, tenant uuid.UUID, fn func(lists.Model) error) error {
	return u.Service.change(ctx, tenant, func(tx Tx) error { return fn(listModel{tx}) })
}

// listModel is a transaction as the lists see it.
type listModel struct{ tx Tx }

func (m listModel) Lists() lists.Store { return m.tx.Lists() }

// listField is an option field that takes its choices from a list.
type listField struct {
	ref lists.FieldRef
	of  schema.Component
	// path is where the field is: its name, after the names of the lists of
	// objects it is inside.
	path []string
	def  json.RawMessage
}

// listFields are the project's option fields that take their choices from list,
// also those inside an older list of objects.
func listFields(all []schema.Component, list string) []listField {
	var out []listField
	for _, c := range all {
		out = append(out, listFieldsIn(c, c.ActiveFields(), list, nil)...)
	}
	slices.SortFunc(out, func(a, b listField) int { return strings.Compare(a.ref.String(), b.ref.String()) })
	return out
}

func listFieldsIn(c schema.Component, fields []schema.Field, list string, inside []string) []listField {
	var out []listField
	for _, f := range fields {
		path := append(slices.Clone(inside), f.Name)
		if f.Type == schema.TypeEnum && f.List == list {
			ref := lists.FieldRef{Component: c.Name, Field: strings.Join(path, "."), Label: f.Label}
			out = append(out, listField{ref: ref, of: c, path: path, def: f.Default})
		}
		out = append(out, listFieldsIn(c, f.Of, list, path)...)
	}
	return out
}

// has reports whether the field's default value is, or holds, value.
func (f listField) has(value string) bool {
	var def any
	return len(f.def) > 0 && json.Unmarshal(f.def, &def) == nil && slices.Contains(choicesOf(def), value)
}

// valuesAt calls fn with every value at path below val: through the items of a
// list, and through the languages of a translated one.
func valuesAt(val any, path []string, fn func(any)) {
	if len(path) == 0 {
		fn(val)
		return
	}
	switch v := val.(type) {
	case []any:
		for _, item := range v {
			if obj, ok := item.(map[string]any); ok && obj[path[0]] != nil {
				valuesAt(obj[path[0]], path[1:], fn)
			}
		}
	case map[string]any:
		for _, translated := range v {
			if items, ok := translated.([]any); ok {
				valuesAt(items, path, fn)
			}
		}
	}
}

// FieldsUsing returns the fields that take their choices from the list.
func (m listModel) FieldsUsing(list string) ([]lists.FieldRef, error) {
	all, err := m.tx.Components()
	if err != nil {
		return nil, err
	}
	var refs []lists.FieldRef
	for _, f := range listFields(all, list) {
		refs = append(refs, f.ref)
	}
	return refs, nil
}

// Use counts the documents, the bin included, whose current body or draft holds
// value in a field that uses the list, and names those fields.
func (m listModel) Use(list, value string) (lists.Use, error) {
	var u lists.Use
	all, err := m.tx.Components()
	if err != nil {
		return u, err
	}
	fields := listFields(all, list)
	docs, held := map[uuid.UUID]bool{}, make([]bool, len(fields))
	if len(fields) > 0 {
		err = m.tx.Current("", func(b content.Body) error {
			var v any
			if json.Unmarshal(b.Raw, &v) != nil {
				return nil // a body that is not JSON holds no value
			}
			for i, f := range fields {
				eachValue(v, scopeIn(f.of, b), f.path[0], func(val any) {
					valuesAt(val, f.path[1:], func(val any) {
						if slices.Contains(choicesOf(val), value) {
							held[i] = true
							docs[b.DocumentID] = docs[b.DocumentID] || b.Published && !b.Deleted
						}
					})
				})
			}
			return nil
		})
	}
	var signed []string
	for id, live := range docs {
		u.Documents++
		if live {
			u.Live++
		}
		signed = append(signed, fmt.Sprintf("%s %t", id, live))
	}
	for i, f := range fields {
		if held[i] {
			u.Fields = append(u.Fields, f.ref)
			signed = append(signed, "in "+f.ref.String())
		}
		if f.has(value) {
			u.Defaults = append(u.Defaults, f.ref)
			signed = append(signed, "default of "+f.ref.String())
		}
	}
	u.Confirm = signature(append(signed, fmt.Sprintf("value %q", value)))
	return u, err
}

// Follow points the fields that use the list from at the list to: also those of
// a deleted field, so that it can still be restored.
func (m listModel) Follow(from, to string) error {
	all, err := m.tx.Components()
	if err != nil {
		return err
	}
	for _, c := range all {
		fields, changed := renameList(c.Fields, from, to)
		if !changed {
			continue
		}
		c.Fields = fields
		if _, err := m.tx.Update(c, c.Version); err != nil {
			return err
		}
	}
	return nil
}

func renameList(fields []schema.Field, from, to string) ([]schema.Field, bool) {
	out, changed := slices.Clone(fields), false
	for i := range out {
		if out[i].List == from {
			out[i].List, changed = to, true
		}
		if of, inside := renameList(out[i].Of, from, to); inside {
			out[i].Of, changed = of, true
		}
	}
	return out, changed
}

// listsOf names the lists the fields take their choices from.
func listsOf(fields []schema.Field) []string {
	var out []string
	for _, f := range fields {
		if f.List != "" {
			out = append(out, f.List)
		}
		out = append(out, listsOf(f.Of)...)
	}
	return out
}

// listsAreThere refuses fields that take their choices from a list the project
// does not have.
func listsAreThere(ctx context.Context, tx Tx, project uuid.UUID, fields []schema.Field) error {
	if tx.Lists() == nil {
		return nil
	}
	var problems []schema.SettingProblem
	for _, f := range fields {
		for _, list := range listsOf([]schema.Field{f}) {
			_, err := tx.Lists().Get(ctx, project, list)
			if errors.Is(err, lists.ErrNotFound) {
				problems = append(problems, schema.SettingProblem{Field: f.Name, Setting: "list", Message: "the project has no list " + list})
			} else if err != nil {
				return err
			}
		}
	}
	if len(problems) > 0 {
		return &schema.SettingsError{Problems: problems}
	}
	return nil
}

// listReader reads all the values of a list.
type listReader interface {
	AllEntries(ctx context.Context, project uuid.UUID, list string) ([]lists.Entry, error)
}

// listValues answers which values the named lists have. A list the project does
// not have has none.
func listValues(ctx context.Context, from listReader, project uuid.UUID, names []string) (func(list, value string) bool, error) {
	values := map[string]map[string]bool{}
	for _, list := range names {
		if list == "" || values[list] != nil {
			continue
		}
		entries, err := from.AllEntries(ctx, project, list)
		if err != nil && !errors.Is(err, lists.ErrNotFound) {
			return nil, err
		}
		values[list] = make(map[string]bool, len(entries))
		for _, e := range entries {
			values[list][e.Value] = true
		}
	}
	return func(list, value string) bool { return values[list][value] }, nil
}

// defaultLists names the lists that default values are taken from.
func defaultLists(fields []schema.Field) []string {
	var out []string
	for _, f := range fields {
		if f.Type == schema.TypeEnum && f.List != "" && len(f.Default) > 0 {
			out = append(out, f.List)
		}
	}
	return out
}

// usable is the components as new documents are filled in from them: a default
// value that is no longer in its list is none (US-R255).
func usable(ctx context.Context, from listReader, project uuid.UUID, all []schema.Component) ([]schema.Component, error) {
	var names []string
	for _, c := range all {
		names = append(names, defaultLists(c.ActiveFields())...)
	}
	if len(names) == 0 {
		return all, nil
	}
	has, err := listValues(ctx, from, project, names)
	if err != nil {
		return nil, err
	}
	out := slices.Clone(all)
	for i, c := range out {
		out[i].Fields = slices.Clone(c.Fields)
		for j, f := range out[i].Fields {
			if len(defaultLists([]schema.Field{f})) == 0 {
				continue
			}
			var def any
			if json.Unmarshal(f.Default, &def) == nil && slices.ContainsFunc(choicesOf(def), func(v string) bool { return !has(f.List, v) }) {
				out[i].Fields[j].Default = nil
			}
		}
	}
	return out, nil
}
