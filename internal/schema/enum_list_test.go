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
	if err := ValidateDocument(r, "t", json.RawMessage(`{"genre":"`+rockValue+`"}`)); err != nil {
		t.Errorf("a list value was refused: %v", err)
	}
	for _, body := range []string{`{"genre":""}`, `{"genre":3}`, `{"genre":["` + rockValue + `"]}`} {
		err := ValidateDocument(r, "t", json.RawMessage(body))
		if !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "list genres") {
			t.Errorf("%s: want ErrInvalid naming the list, got %v", body, err)
		}
	}
	dt, _ := r.DocType("t")
	b, _ := json.Marshal(dt)
	if !strings.Contains(string(b), `"list":"genres"`) || strings.Contains(string(b), `"options"`) {
		t.Errorf("schema JSON should carry the list and no options: %s", b)
	}
}
