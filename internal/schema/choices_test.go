package schema

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func formats(names map[string]map[string]string) Field {
	return Field{Name: "format", Type: TypeEnum, Options: []string{"lp", "cd"}, OptionNames: names}
}

// US-R231: choices may have a name in each language; none has to.
func TestNamesOfChoices(t *testing.T) {
	long := strings.Repeat("ø", 200)
	for _, tc := range []struct {
		name  string
		names map[string]map[string]string
		want  string
	}{
		{"none", nil, ""},
		{"one choice, one language", map[string]map[string]string{"lp": {"da": "Vinyl-LP"}}, ""},
		{"as long as a list's", map[string]map[string]string{"lp": {"en-GB": long}}, ""},
		{"too long", map[string]map[string]string{"lp": {"en": long + "ø"}}, "the name of a choice is one line of at most 200 characters"},
		{"two lines", map[string]map[string]string{"lp": {"en": "Vinyl\nLP"}}, "the name of a choice is one line of at most 200 characters"},
		{"no language", map[string]map[string]string{"lp": {"Danish": "Vinyl-LP"}}, `"Danish" is not a language code such as da or en`},
		{"not a choice", map[string]map[string]string{"tape": {"en": "Cassette tape"}}, `"tape" has a name and is not one of the choices`},
	} {
		err := CheckComponent(nil, Component{Name: "album", Kind: KindContentType, Fields: []Field{formats(tc.names)}})
		if tc.want == "" {
			if err != nil {
				t.Errorf("%s: %v", tc.name, err)
			}
			continue
		}
		se, ok := err.(*SettingsError) //nolint:errorlint // CheckComponent returns it as it is
		if !ok || len(se.Problems) != 1 || se.Problems[0] != (SettingProblem{Field: "format", Setting: "options", Message: tc.want}) {
			t.Errorf("%s: %v, want %q", tc.name, err, tc.want)
		}
	}
}

func TestTidyChoices(t *testing.T) {
	got := TidyChoices(formats(map[string]map[string]string{"lp": {"da": " Vinyl-LP ", "en": "  "}, "cd": {"da": ""}}))
	if want := map[string]map[string]string{"lp": {"da": "Vinyl-LP"}}; !reflect.DeepEqual(got.OptionNames, want) {
		t.Errorf("names = %v, want %v", got.OptionNames, want)
	}
	if got := TidyChoices(formats(map[string]map[string]string{"cd": {"da": ""}})); got.OptionNames != nil {
		t.Errorf("names = %v, want none", got.OptionNames)
	}
}

// A field stored before choices had names reads and writes as it did.
func TestAFieldWithoutNamesIsWrittenAsBefore(t *testing.T) {
	const stored = `{"name":"format","type":"enum","options":["lp","cd"]}`
	var f Field
	if err := json.Unmarshal([]byte(stored), &f); err != nil {
		t.Fatal(err)
	}
	if out, err := json.Marshal(TidyChoices(f)); err != nil || string(out) != stored {
		t.Errorf("written = %s, %v; want %s", out, err, stored)
	}
}

// The default of a date with a time is held against the range on the project's
// clock. One that is stored is not refused because the time zone changed.
func TestDefaultDateInTheProjectsZone(t *testing.T) {
	doors := func(help string) Field {
		return Field{Name: "doors", Type: TypeDate, IncludeTime: true, Help: help, Earliest: "2027-01-01", Default: json.RawMessage(`"2026-12-31T23:30:00Z"`)}
	}
	id := uuid.New()
	check := func(stored []Field, f Field, in SettingsInputs) error {
		all := []Component{{ID: id, Name: "gig", Kind: KindContentType, Fields: stored}}
		return CheckSettings(all, Component{ID: id, Name: "gig", Kind: KindContentType, Fields: []Field{f}}, in)
	}
	if err := check(nil, doors(""), SettingsInputs{Zone: copenhagen}); err != nil {
		t.Errorf("new year's day in Copenhagen: %v", err)
	}
	if err := check(nil, doors(""), SettingsInputs{}); err == nil {
		t.Error("the day before in UTC was accepted")
	}
	if err := check([]Field{doors("")}, doors("changed"), SettingsInputs{Zone: newYork}); err != nil {
		t.Errorf("another setting could not be saved after the time zone changed: %v", err)
	}
	later := doors("")
	later.Earliest = "2027-01-02"
	if err := check([]Field{doors("")}, later, SettingsInputs{Zone: copenhagen}); err == nil {
		t.Error("a new range that leaves the default out was accepted")
	}
}
