// Package lists is a project's lists: shared values, such as genres or venues,
// that option fields take their choices from (US-R250 to US-R258). Lists
// replace the datasources that were planned and never built.
//
// A list has a technical name, which fields refer to, and a label. Each entry
// has a value, which documents store, a name per language, and a place in the
// list's manual order.
//
// Nothing here changes a document. A list that a field uses is not removed, and
// a value that documents hold is not changed; it is removed once the caller
// confirms exactly who holds it (InUseError). What uses a list is answered by a
// Usage, which the components side supplies.
package lists

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
)

// Sentinel errors; httpapi maps them to status codes.
var (
	ErrNotFound = errors.New("lists: not found")
	ErrConflict = errors.New("lists: already exists")
	ErrInvalid  = errors.New("lists: invalid input")
	ErrInUse    = errors.New("lists: in use")
)

// Limits. The table checks the same lengths.
const (
	maxLabel = 100
	maxValue = 200
	// MaxName is the most characters in the name of a choice.
	MaxName = 200
	// MaxEntries is the most entries one list may hold, and so the most rows
	// one import may carry.
	MaxEntries = 5000
	// DefaultPage and MaxPage bound a page of entries.
	DefaultPage = 100
	MaxPage     = 500
)

var (
	namePattern   = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)
	localePattern = regexp.MustCompile(`^[a-z]{2,3}(-[A-Za-z0-9]{2,8})*$`)
)

// ValidName reports whether s can be a list's technical name (US-R210).
func ValidName(s string) bool { return namePattern.MatchString(s) }

// ValidLocale reports whether s can be a language key of an entry's names.
func ValidLocale(s string) bool { return localePattern.MatchString(s) }

// List is one of a project's lists.
type List struct {
	ID    uuid.UUID `json:"id"`
	Name  string    `json:"name"`
	Label string    `json:"label"`
	// Entries is the number of entries in the list.
	Entries int `json:"entries"`
	// Languages are the languages the entries have names in, sorted. Set by
	// Get only.
	Languages []string  `json:"languages,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Entry is one value of a list.
type Entry struct {
	Value string            `json:"value"`
	Names map[string]string `json:"names"`
	// Position is the entry's place in the list, from 0.
	Position int `json:"position"`
}

// Name is the entry's name in locale, falling back to the name in def, and
// then to the value (US-R253).
func (e Entry) Name(locale, def string) string {
	if n := e.Names[locale]; n != "" {
		return n
	}
	if n := e.Names[def]; n != "" {
		return n
	}
	return e.Value
}

// NewList is the input of Create. An empty label is the name.
type NewList struct {
	Name  string `json:"name"`
	Label string `json:"label"`
}

// Patch is the input of Update; nil fields are left as they are.
type Patch struct {
	Name  *string `json:"name"`
	Label *string `json:"label"`
}

// EntryPatch is the input of UpdateEntry; nil fields are left as they are.
// Names, when set, replaces every name.
type EntryPatch struct {
	Value *string            `json:"value"`
	Names *map[string]string `json:"names"`
}

// Query selects a page of a list's entries.
type Query struct {
	// Search keeps entries whose value or a name contains it, case ignored.
	Search string
	Limit  int
	Offset int
}

// Page is a page of entries and the number of entries the query selects.
type Page struct {
	Entries []Entry `json:"entries"`
	Total   int     `json:"total"`
}

// FieldRef names a component's field.
type FieldRef struct {
	Component string `json:"component"`
	// Field is the field's name; one inside a list of objects is after the
	// name of that list: "tracks.mood".
	Field string `json:"field"`
	// Label is what editors see, when the field has one.
	Label string `json:"label,omitempty"`
}

// String is the reference as Studio shows it: component.field.
func (f FieldRef) String() string { return f.Component + "." + f.Field }

// Use says who holds a value of a list.
type Use struct {
	// Documents counts the bin too, since a document can come back from it.
	Documents int `json:"documents"`
	// Live is how many of them visitors see the value on.
	Live int `json:"live"`
	// Fields are the fields documents hold it in.
	Fields []FieldRef `json:"fields"`
	// Defaults are the fields that have it as their default value.
	Defaults []FieldRef `json:"defaults"`
	// Confirm stands for exactly this use. Deleting the value takes it; when
	// something changed in between, it no longer fits, and the delete is
	// refused with the use as it is then.
	Confirm string `json:"confirm"`
}

// used reports whether anything holds the value.
func (u Use) used() bool { return u.Documents > 0 || len(u.Defaults) > 0 }

// InUseError is ErrInUse with what uses the list, or one value of it.
type InUseError struct {
	// Fields use the list; set when the list itself is refused.
	Fields []FieldRef
	// Use is who holds the value; set when a value is refused.
	Use *Use
}

func (e *InUseError) Error() string {
	if e.Use == nil {
		return "used by " + joined(e.Fields)
	}
	if e.Use.Documents == 0 {
		return "it is the default value of " + joined(e.Use.Defaults)
	}
	return fmt.Sprintf("used by %d documents (%s)", e.Use.Documents, joined(e.Use.Fields))
}

func joined(fields []FieldRef) string {
	refs := make([]string, len(fields))
	for i, f := range fields {
		refs[i] = f.String()
	}
	return strings.Join(refs, ", ")
}

// Is makes errors.Is(err, ErrInUse) hold.
func (e *InUseError) Is(target error) bool { return target == ErrInUse }

// Usage answers what uses the lists. The components side implements it: it
// knows which fields take their choices from which list, and where documents
// hold their values.
type Usage interface {
	// Read runs fn over the lists and what uses them.
	Read(ctx context.Context, tenant uuid.UUID, fn func(Model) error) error
	// Change is Read in one transaction that no change to the components and no
	// write of a document overlaps, so what fn is told still holds when what it
	// does is stored. Nothing is stored when fn fails.
	Change(ctx context.Context, tenant uuid.UUID, fn func(Model) error) error
}

// Model is a project's lists and what uses them, in one transaction.
type Model interface {
	Lists() Store
	// FieldsUsing returns the fields that take their choices from the list.
	FieldsUsing(list string) ([]FieldRef, error)
	// Use returns who holds the value in a field that uses the list.
	Use(list, value string) (Use, error)
	// Follow points every field that uses the list from, also a deleted one that
	// can be restored, at the list to.
	Follow(from, to string) error
}

// unused is the Usage without components: nothing uses any list.
type unused struct{ store Store }

func (u unused) Read(_ context.Context, _ uuid.UUID, fn func(Model) error) error   { return fn(u) }
func (u unused) Change(_ context.Context, _ uuid.UUID, fn func(Model) error) error { return fn(u) }
func (u unused) Lists() Store                                                      { return u.store }

func (unused) FieldsUsing(string) ([]FieldRef, error) { return nil, nil }

func (unused) Use(string, string) (Use, error) { return Use{}, nil }
func (unused) Follow(string, string) error     { return nil }

// cleanLabel trims a label; an empty one is def.
func cleanLabel(label, def string) (string, error) {
	label = strings.TrimSpace(label)
	if label == "" {
		label = def
	}
	if label == "" || len([]rune(label)) > maxLabel {
		return "", fmt.Errorf("%w: a label is 1-%d characters", ErrInvalid, maxLabel)
	}
	return label, nil
}

func invalidName() error {
	return fmt.Errorf("%w: a list name is lowercase a-z, 0-9 and '_', starting with a letter (1-63 characters)", ErrInvalid)
}

// cleanValue checks an entry's value.
func cleanValue(v string) (string, error) {
	v = strings.TrimSpace(v)
	switch {
	case v == "" || len([]rune(v)) > maxValue || strings.IndexFunc(v, unicode.IsControl) >= 0:
		return "", fmt.Errorf("%w: a value is 1-%d characters without control characters", ErrInvalid, maxValue)
	case isDots(v):
		return "", fmt.Errorf("%w: a value cannot be \".\" or \"..\"", ErrInvalid)
	}
	return v, nil
}

// isDots reports whether v is a path of its own in an address, where a value is
// one part: the entry could be added and never reached again.
func isDots(v string) bool { return v == "." || v == ".." }

// ValidEntryName reports whether n can be the name of a choice.
func ValidEntryName(n string) bool {
	return n != "" && len([]rune(n)) <= MaxName && strings.IndexFunc(n, unicode.IsControl) < 0
}

// cleanNames checks an entry's names and drops the empty ones. It never
// returns nil.
func cleanNames(names map[string]string) (map[string]string, error) {
	out := make(map[string]string, len(names))
	for loc, n := range names {
		if !ValidLocale(loc) {
			return nil, fmt.Errorf("%w: %q is not a language code", ErrInvalid, loc)
		}
		n = strings.TrimSpace(n)
		if n == "" {
			continue
		}
		if !ValidEntryName(n) {
			return nil, fmt.Errorf("%w: a name is 1-%d characters without control characters", ErrInvalid, MaxName)
		}
		out[loc] = n
	}
	return out, nil
}

// cleanEntries checks new entries and refuses a value given twice.
func cleanEntries(in []Entry) ([]Entry, error) {
	out := make([]Entry, 0, len(in))
	seen := make(map[string]bool, len(in))
	for _, e := range in {
		v, err := cleanValue(e.Value)
		if err != nil {
			return nil, err
		}
		if seen[v] {
			return nil, fmt.Errorf("%w: the value %q is given twice", ErrInvalid, v)
		}
		seen[v] = true
		names, err := cleanNames(e.Names)
		if err != nil {
			return nil, err
		}
		out = append(out, Entry{Value: v, Names: names})
	}
	return out, nil
}

// languages is the sorted set of languages entries have names in.
func languages(entries []Entry) []string {
	var out []string
	for _, e := range entries {
		for loc := range e.Names {
			out = append(out, loc)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// clampQuery bounds a query's page.
func clampQuery(q Query) Query {
	q.Search = strings.TrimSpace(q.Search)
	if q.Limit <= 0 {
		q.Limit = DefaultPage
	}
	q.Limit = min(q.Limit, MaxPage)
	q.Offset = max(q.Offset, 0)
	return q
}
