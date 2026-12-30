package components

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/schema"
)

// Removing a choice that documents use (US-R231) leaves the value in them, and
// they cannot be published again before an editor picks another. How many they
// are is reported first, and the save names that report. A choice whose value
// is changed is one that is removed and another that is added.

// ChoiceUse says how many documents hold a choice.
type ChoiceUse struct {
	Value string `json:"value"`
	// Documents counts the bin too, since a document can come back from it.
	Documents int `json:"documents"`
	// Live is how many of them visitors see the value on.
	Live int `json:"live"`
}

// RemovedChoices are the used choices that a save takes out of one field.
type RemovedChoices struct {
	// Field is the name the field is stored under now.
	Field   string      `json:"field"`
	Choices []ChoiceUse `json:"choices"`
	// Confirm stands for exactly these choices in exactly these documents. A
	// save that sends it back in confirmRemoved takes them out; when something
	// changed in between, it no longer fits, and the save is refused with a new
	// report.
	Confirm string `json:"confirm"`
}

// RemovedError refuses a save that takes used choices away until it confirms
// exactly those. It names every field that loses one.
type RemovedError struct{ Fields []RemovedChoices }

func (e *RemovedError) Error() string {
	var said []string
	for _, f := range e.Fields {
		for _, c := range f.Choices {
			said = append(said, fmt.Sprintf("%s: %q is used by %d document(s), %d live", f.Field, c.Value, c.Documents, c.Live))
		}
	}
	return "components: choices that documents use would be removed; confirm it: " + strings.Join(said, "; ")
}

// chooses answers which values a field takes; nil when it takes any, or when
// its list cannot be read.
func chooses(f schema.Field, listHas func(list, value string) bool) func(string) bool {
	switch {
	case f.List != "" && listHas != nil:
		return func(v string) bool { return listHas(f.List, v) }
	case f.List != "" || len(f.Options) == 0:
		return nil
	}
	return func(v string) bool { return slices.Contains(f.Options, v) }
}

// eachStoredField calls fn with every field of the input that was there before.
func eachStoredField(c schema.Component, in []FieldInput, fn func(was schema.Field, now FieldInput) error) error {
	for _, fi := range in {
		src := fi.Name
		if fi.RenamedFrom != "" {
			src = fi.RenamedFrom
		}
		if was, ok := activeField(c, src); ok {
			if err := fn(was, fi); err != nil {
				return err
			}
		}
	}
	return nil
}

// resourced names the lists on both sides of the fields that take their choices
// from another place than before.
func resourced(c schema.Component, in []FieldInput) []string {
	var names []string
	_ = eachStoredField(c, in, func(was schema.Field, now FieldInput) error {
		if was.List != now.List {
			names = append(names, was.List, now.List)
		}
		return nil
	})
	return names
}

// newlyListed are the fields of the input that take their choices from another
// list than the stored field does: a new field, and one that is changed.
func newlyListed(c schema.Component, in []FieldInput) []schema.Field {
	had := map[string][]string{}
	_ = eachStoredField(c, in, func(was schema.Field, now FieldInput) error {
		had[now.Name] = listsOf([]schema.Field{was})
		return nil
	})
	var out []schema.Field
	for _, fi := range in {
		if slices.ContainsFunc(listsOf([]schema.Field{fi.Field}), func(l string) bool { return !slices.Contains(had[fi.Name], l) }) {
			out = append(out, fi.Field)
		}
	}
	return out
}

// confirmRemoved refuses a save that would take used choices away without
// naming them.
func confirmRemoved(tx Tx, c schema.Component, in []FieldInput, listHas func(list, value string) bool) error {
	var removed []RemovedChoices
	confirmed := true
	err := eachStoredField(c, in, func(was schema.Field, now FieldInput) error {
		if was.Type != now.Type {
			return nil // the conversion says what does not fit
		}
		if was.List != "" && was.List == now.List {
			return nil // the list says itself which entries can go
		}
		before, after := chooses(was, listHas), chooses(now.Field, listHas)
		if after == nil {
			return nil
		}
		gone := func(v string) bool { return !after(v) }
		if was.List == "" && len(was.Options) > 0 && !slices.ContainsFunc(was.Options, gone) {
			return nil
		}
		r, err := choicesInUse(tx, c, was.Name, func(v string) bool { return (before == nil || before(v)) && gone(v) })
		if err != nil || len(r.Choices) == 0 {
			return err
		}
		removed = append(removed, r)
		confirmed = confirmed && r.Confirm == now.ConfirmRemoved
		return nil
	})
	if err != nil || confirmed {
		return err
	}
	return &RemovedError{Fields: removed}
}

// ChoicesInUse says which values of an option field documents hold, and how
// many do.
func (s *Service) ChoicesInUse(ctx context.Context, project, id uuid.UUID, field string) ([]ChoiceUse, error) {
	var r RemovedChoices
	err := s.Store.Change(ctx, project, func(tx Tx) error {
		all, err := tx.Components()
		if err != nil {
			return err
		}
		c, err := find(all, id)
		if err != nil {
			return err
		}
		if _, ok := activeField(c, field); !ok {
			return ErrFieldNotFound
		}
		r, err = choicesInUse(tx, c, field, func(string) bool { return true })
		return err
	})
	return r.Choices, err
}

// choicesInUse reports the values of a field that count and that documents
// hold, by value.
func choicesInUse(tx Tx, c schema.Component, field string, counts func(string) bool) (RemovedChoices, error) {
	// For each value, the documents that hold it, and whether visitors see it there.
	held := map[string]map[uuid.UUID]bool{}
	err := eachStored(tx, c, func(b content.Body, v any, s scope) {
		eachValue(v, s, field, func(val any) {
			for _, value := range choicesOf(val) {
				if !counts(value) {
					continue
				}
				if held[value] == nil {
					held[value] = map[uuid.UUID]bool{}
				}
				held[value][b.DocumentID] = held[value][b.DocumentID] || b.Published && !b.Deleted
			}
		})
	})
	out := RemovedChoices{Field: field, Choices: []ChoiceUse{}}
	var signed []string
	for value, docs := range held {
		use := ChoiceUse{Value: value, Documents: len(docs)}
		for id, live := range docs {
			if live {
				use.Live++
			}
			signed = append(signed, fmt.Sprintf("%q %s %t", value, id, live))
		}
		out.Choices = append(out.Choices, use)
	}
	slices.SortFunc(out.Choices, func(a, b ChoiceUse) int { return strings.Compare(a.Value, b.Value) })
	out.Confirm = signature(signed)
	return out, err
}

// signature stands for exactly these lines, in any order.
func signature(lines []string) string {
	slices.Sort(lines)
	sum := sha256.Sum256([]byte(strings.Join(lines, "\n")))
	return hex.EncodeToString(sum[:])
}

// choicesOf is a stored choice, one or several, as a list.
func choicesOf(val any) []string {
	switch t := val.(type) {
	case string:
		return []string{t}
	case []any:
		var out []string
		for _, el := range t {
			if s, ok := el.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}
