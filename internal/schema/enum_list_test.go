package schema

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"testing/fstest"
)

// An enum may take its values from a project list (internal/lists) instead
// of options: a field refers to the list by name.
func listFieldReg(t *testing.T, field string) (*Registry, error) {
	t.Helper()
	return Load(fstest.MapFS{
		"blocks.yaml":  {Data: []byte("blocks: []\n")},
		"types/t.yaml": {Data: []byte("type: t\nfields:\n  - " + field + "\n")},
	})
}

func TestEnumListIsCheckedAtLoad(t *testing.T) {
	if _, err := listFieldReg(t, "{ name: genre, type: enum, list: genres }"); err != nil {
		t.Fatalf("an enum with a list was refused: %v", err)
	}
	bad := map[string]string{
		"options and a list": "{ name: genre, type: enum, list: genres, options: [" + rockValue + "] }",
		"not a list name":    "{ name: genre, type: enum, list: Genres }",
		"starts with digit":  "{ name: genre, type: enum, list: 2genres }",
	}
	for name, field := range bad {
		if _, err := listFieldReg(t, field); err == nil {
			t.Errorf("%s: Load accepted it", name)
		}
	}
}

func TestEnumListValuesAndSchemaJSON(t *testing.T) {
	r, err := listFieldReg(t, "{ name: genre, type: enum, list: genres }")
	if err != nil {
		t.Fatal(err)
	}
	// The shape is a string; whether it is in the list is a rule, so a value
	// taken off the list later never makes the document unsavable.
	if err := ValidateDocument(r, "t", json.RawMessage(`{"genre":"`+rockValue+`"}`)); err != nil {
		t.Errorf("a list value was refused: %v", err)
	}
	for _, body := range []string{`{"genre":3}`, `{"genre":["` + rockValue + `"]}`} {
		if err := ValidateDocument(r, "t", json.RawMessage(body)); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: want ErrInvalid, got %v", body, err)
		}
	}
	look := fakeLookups{lists: map[string][]string{"genres": {rockValue}}}
	for body, want := range map[string]string{
		`{"genre":"` + rockValue + `"}`: "",
		`{"genre":"` + popValue + `"}`:  "choice",
	} {
		problems, err := CheckRules(r, "t", json.RawMessage(body), RuleOptions{Lookups: look})
		if err != nil || (want == "") != (len(problems) == 0) || (want != "" && problems[0].Rule != want) {
			t.Errorf("%s: problems %+v, %v; want %q", body, problems, err, want)
		}
	}
	// Without lookups a list cannot be read, so no value of it is flagged.
	if problems, _ := CheckRules(r, "t", json.RawMessage(`{"genre":"`+popValue+`"}`), RuleOptions{}); len(problems) != 0 {
		t.Errorf("without lookups: %+v", problems)
	}
	dt, _ := r.DocType("t")
	b, _ := json.Marshal(dt)
	if !strings.Contains(string(b), `"list":"genres"`) || strings.Contains(string(b), `"options"`) {
		t.Errorf("schema JSON should carry the list and no options: %s", b)
	}
}
