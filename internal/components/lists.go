package components

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/lists"
	"github.com/30blackbirds/resotone/internal/schema"
)

// ListUsage tells the lists what uses them (US-R255, US-R256): which fields
// take their choices from a list, and which documents hold one of its values.
// It is the lists.Usage the app wires once components live in the database.
type ListUsage struct{ Service *Service }

var _ lists.Usage = ListUsage{}

// listFields are the project's option fields that take their choices from
// list, as component and field. Only a component's own fields are read: a
// list field inside the older array-of-objects form is not counted.
func listFields(all []schema.Component, list string) []lists.FieldRef {
	refs := []lists.FieldRef{}
	for _, c := range all {
		for _, f := range c.ActiveFields() {
			if f.Type == schema.TypeEnum && f.List == list {
				refs = append(refs, lists.FieldRef{Component: c.Name, Field: f.Name})
			}
		}
	}
	slices.SortFunc(refs, func(a, b lists.FieldRef) int {
		return strings.Compare(a.Component+"."+a.Field, b.Component+"."+b.Field)
	})
	return refs
}

// FieldsUsing returns the fields that take their choices from the list.
func (u ListUsage) FieldsUsing(ctx context.Context, tenant uuid.UUID, list string) ([]lists.FieldRef, error) {
	all, err := u.Service.List(ctx, tenant)
	if err != nil {
		return nil, err
	}
	return listFields(all, list), nil
}

// DocumentsHolding counts the documents, the bin included, whose current
// body holds value in a field that uses the list, and names those fields.
// The bin counts so a value is never deleted from under a document that may
// come back.
func (u ListUsage) DocumentsHolding(ctx context.Context, tenant uuid.UUID, list, value string) (int, []lists.FieldRef, error) {
	docs := map[uuid.UUID]bool{}
	var held []lists.FieldRef
	err := u.Service.Store.Change(ctx, tenant, func(tx Tx) error {
		all, err := tx.Components()
		if err != nil {
			return err
		}
		refs := listFields(all, list)
		if len(refs) == 0 {
			return nil
		}
		kinds := map[string]schema.Kind{}
		for _, c := range all {
			kinds[c.Name] = c.Kind
		}
		seen := map[lists.FieldRef]bool{}
		return tx.Bodies(func(b content.Body) (json.RawMessage, bool, error) {
			if b.History {
				return nil, false, nil
			}
			var v any
			if err := json.Unmarshal(b.Raw, &v); err != nil {
				return nil, false, nil //nolint:nilerr // a body that is not JSON holds no value
			}
			for _, ref := range refs {
				k := kinds[ref.Component]
				sc := scope{name: ref.Component, root: k.IsDocument() && b.Type == ref.Component, nested: k.IsNestable()}
				eachValue(v, sc, ref.Field, func(val any) {
					if holds(val, value) {
						docs[b.DocumentID] = true
						if !seen[ref] {
							seen[ref] = true
							held = append(held, ref)
						}
					}
				})
			}
			return nil, false, nil
		})
	})
	return len(docs), held, err
}

// holds reports whether a stored choice, one or several, is value.
func holds(val any, value string) bool {
	switch t := val.(type) {
	case string:
		return t == value
	case []any:
		return slices.Contains(t, any(value))
	}
	return false
}
