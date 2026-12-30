// Package lists is a project's lists: shared values, such as genres or venues,
// that option fields take their choices from (US-R250 to US-R258). Lists
// replace the datasources that were planned and never built.
//
// A list has a technical name, which fields refer to, and a label. Each entry
// has a value, which documents store, a name per language, and a place in the
// list's manual order.
//
// Nothing here changes a document. A list or a value that is in use is refused
// rather than removed (ErrInUse), and the refusal says what uses it; what uses
// it is answered by a Usage, which the components side supplies.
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

// ImportResult is what an import did.
type ImportResult struct {
	Added   int `json:"added"`
	Updated int `json:"updated"`
}

// FieldRef names a component's field.
type FieldRef struct {
	Component string `json:"component"`
	Field     string `json:"field"`
}

// String is the reference as Studio shows it: component.field.
func (f FieldRef) String() string { return f.Component + "." + f.Field }

// InUseError is ErrInUse with what uses the list or the value.
type InUseError struct {
	Fields    []FieldRef `json:"fields"`
	Documents int        `json:"documents"`
}

func (e *InUseError) Error() string {
	refs := make([]string, len(e.Fields))
	for i, f := range e.Fields {
		refs[i] = f.String()
	}
	if e.Documents > 0 {
		return fmt.Sprintf("used by %d documents (%s)", e.Documents, strings.Join(refs, ", "))
	}
	return "used by " + strings.Join(refs, ", ")
}

// Is makes errors.Is(err, ErrInUse) hold.
func (e *InUseError) Is(target error) bool { return target == ErrInUse }

// Usage answers what uses a list. The components side implements it: it knows
// which fields take their choices from which list, and where documents hold
// their values.
type Usage interface {
	// FieldsUsing returns the fields that take their choices from the list.
	FieldsUsing(ctx context.Context, tenant uuid.UUID, list string) ([]FieldRef, error)
	// DocumentsHolding returns how many documents hold value in a field that
	// uses the list, and which of those fields hold it.
	DocumentsHolding(ctx context.Context, tenant uuid.UUID, list, value string) (int, []FieldRef, error)
}

// NoUsage is the Usage until components are wired: nothing uses any list.
type NoUsage struct{}

func (NoUsage) FieldsUsing(context.Context, uuid.UUID, string) ([]FieldRef, error) {
	return []FieldRef{}, nil
}

func (NoUsage) DocumentsHolding(context.Context, uuid.UUID, string, string) (int, []FieldRef, error) {
	return 0, nil, nil
}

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
	if v == "" || len([]rune(v)) > maxValue || strings.IndexFunc(v, unicode.IsControl) >= 0 {
		return "", fmt.Errorf("%w: a value is 1-%d characters without control characters", ErrInvalid, maxValue)
	}
	return v, nil
}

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

func errorsIsInUse(err error) bool { return errors.Is(err, ErrInUse) }
