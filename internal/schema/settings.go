package schema

import (
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/lists"
	"github.com/30blackbirds/resotone/internal/mediaembed"
)

// SettingProblem is one invalid field setting, found when a component is
// saved. The save is refused with every problem listed (422).
type SettingProblem struct {
	Field   string `json:"field,omitempty"` // "" for the component itself
	Setting string `json:"setting"`
	Message string `json:"message"`
}

// SettingsError carries the problems of a refused component.
type SettingsError struct{ Problems []SettingProblem }

func (e *SettingsError) Error() string {
	parts := make([]string, 0, len(e.Problems))
	for _, p := range e.Problems {
		parts = append(parts, strings.TrimSpace(p.Field+" "+p.Message))
	}
	return "schema: invalid component: " + strings.Join(parts, "; ")
}

// SettingsInputs is what CheckSettings can use beyond the components.
type SettingsInputs struct {
	// Renamed gives the stored name of each field that gets another name in
	// this save.
	Renamed map[string]string
	// ListHas reports whether the project's list has an entry with the value.
	// nil: lists cannot be read, so a default taken from one is not checked.
	ListHas func(list, value string) bool
	// Zone is the project's time zone; nil is UTC.
	Zone *time.Location
}

// CheckComponent is CheckSettings without further inputs.
func CheckComponent(all []Component, c Component) error {
	return CheckSettings(all, c, SettingsInputs{})
}

// CheckSettings checks a component's name, kind and every field's settings
// against the project's other components (all, which may include c itself in
// its stored form). nil means it may be saved.
//
// Two settings were once saved without a check: a default that is not in the
// field's list, and a site nothing can be embedded from. They are refused when
// they are new or changed, so a component that already has one can be saved. So
// is a default date outside its range, which another time zone can cause, and a
// number of files that no field or list can meet, from before it was a rule.
func CheckSettings(all []Component, c Component, in SettingsInputs) error {
	k := settingsCheck{byName: map[string][]Component{}, stored: map[string]Field{}, in: in}
	for _, o := range all {
		if c.ID != uuid.Nil && o.ID == c.ID {
			for _, f := range o.Fields {
				k.stored[f.Name] = f
			}
			continue // c's stored form; c itself is added below
		}
		k.byName[o.Name] = append(k.byName[o.Name], o)
	}
	k.byName[c.Name] = append(k.byName[c.Name], c)
	if err := CheckComponentName(c.Name, c.Kind); err != nil {
		k.add("", "name", "%s", err.Error())
	}
	if !c.Kind.Valid() {
		k.add("", "kind", "kind must be content_type, global, nestable or universal")
	}
	seen := map[string]bool{}
	for _, f := range c.Fields {
		if err := CheckName(f.Name); err != nil {
			k.add(f.Name, "name", "%s", err.Error())
		}
		if seen[f.Name] {
			k.add(f.Name, "name", "the name is already used in this component")
		}
		seen[f.Name] = true
		if !f.Removed {
			k.field(f)
		}
	}
	k.titles(c.ActiveFields())
	k.conditions(c.ActiveFields())
	if len(k.problems) > 0 {
		return &SettingsError{Problems: k.problems}
	}
	return nil
}

type settingsCheck struct {
	byName   map[string][]Component
	stored   map[string]Field // the component's fields as they are stored
	in       SettingsInputs
	problems []SettingProblem
}

// was is the stored form of a field; the zero Field when it is new.
func (k *settingsCheck) was(f Field) Field {
	if from, ok := k.in.Renamed[f.Name]; ok {
		return k.stored[from]
	}
	return k.stored[f.Name]
}

func (k *settingsCheck) add(field, setting, format string, args ...any) {
	k.problems = append(k.problems, SettingProblem{Field: field, Setting: setting, Message: fmt.Sprintf(format, args...)})
}

// kindOf reports whether name is a component that satisfies want.
func (k *settingsCheck) has(name string, want func(Kind) bool) bool {
	for _, c := range k.byName[name] {
		if want(c.Kind) {
			return true
		}
	}
	return false
}

func nonNegative(p *int) bool { return p == nil || *p >= 0 }

func (k *settingsCheck) field(f Field) {
	info, known := FieldTypeOf(f.Type)
	if !known {
		k.add(f.Name, "type", "unknown field type %q", f.Type)
		return
	}
	if f.I18n && !info.Translatable {
		k.add(f.Name, "i18n", "a %s field cannot be translated", info.Label)
	}
	k.layout(f)
	k.typeSettings(f)
	k.defaultValue(f)
}

func (k *settingsCheck) typeSettings(f Field) {
	switch f.Type {
	case TypeString, TypeText:
		k.lengths(f)
		if err := checkStringConstraints("", f); err != nil {
			k.add(f.Name, "pattern", "%s", strings.TrimPrefix(err.Error(), "schema: ."+f.Name+" "))
		}
	case TypeRichText:
		k.subset(f.Name, "formatting", f.Formatting, richFormats)
	case TypeNumber:
		if f.Min != nil && f.Max != nil && *f.Min > *f.Max {
			k.add(f.Name, "min", "the smallest value is larger than the largest")
		}
	case TypeDate:
		k.dateRange(f)
	case TypeAsset:
		k.subset(f.Name, "assetKinds", f.AssetKinds, assetKinds)
		if f.AssetKinds != nil && len(f.AssetKinds) == 0 {
			k.add(f.Name, "assetKinds", "at least one kind of file must be allowed")
		}
		k.files(f)
	case TypeEnum:
		k.choices(f)
	case TypeLink:
		k.subset(f.Name, "linkKinds", f.LinkKinds, []string{LinkPage, LinkURL, LinkEmail, LinkAsset})
		if f.LinkKinds != nil && len(f.LinkKinds) == 0 {
			k.add(f.Name, "linkKinds", "at least one kind of link must be allowed")
		}
	case TypeReference:
		refs := RefsOf(f)
		if len(refs) == 0 {
			k.add(f.Name, "refs", "choose at least one content type")
		}
		for _, ref := range refs {
			if !k.has(ref, Kind.IsDocument) {
				k.add(f.Name, "refs", "%q is not a content type of this project", ref)
			}
		}
	case TypeBlocks:
		k.blocks(f)
	case TypeComponent:
		if !k.has(f.Component, Kind.IsNestable) {
			k.add(f.Name, "component", "choose a nestable or universal component (%q is not one)", f.Component)
		}
	case TypeMediaEmbed:
		k.sites(f)
	case TypeURL:
		if err := checkURLConstraints("", f); err != nil {
			k.add(f.Name, "hosts", "%s", err.Error())
		}
	case TypeArray:
		if err := checkArrayShape("", f); err != nil {
			k.add(f.Name, "of", "%s", err.Error())
		}
	}
}

func (k *settingsCheck) sites(f Field) {
	changed := !slices.Equal(f.Sites, k.was(f).Sites)
	for _, s := range f.Sites {
		if h := strings.ToLower(strings.TrimSpace(s)); h == "" || !strings.Contains(h, ".") || strings.ContainsAny(h, "*/:@ ?#") {
			k.add(f.Name, "sites", "%q is not a site such as youtube.com", s)
		} else if changed && !slices.ContainsFunc(mediaembed.Sites, func(host string) bool { return siteAllowed([]string{s}, host) }) {
			k.add(f.Name, "sites", "nothing can be embedded from %q. Sites that can be used: %s", s, strings.Join(mediaembed.Names, ", "))
		}
	}
}

func (k *settingsCheck) lengths(f Field) {
	if !nonNegative(f.MinLength) || !nonNegative(f.MaxLength) {
		k.add(f.Name, "minLength", "a length cannot be negative")
	}
	if f.MinLength != nil && f.MaxLength != nil && *f.MinLength > *f.MaxLength {
		k.add(f.Name, "minLength", "the shortest length is longer than the longest")
	}
}

func (k *settingsCheck) dateRange(f Field) {
	var e, l time.Time
	var err error
	if f.Earliest != "" {
		if e, err = time.Parse(time.DateOnly, f.Earliest); err != nil {
			k.add(f.Name, "earliest", "earliest must be a date YYYY-MM-DD")
		}
	}
	if f.Latest != "" {
		if l, err = time.Parse(time.DateOnly, f.Latest); err != nil {
			k.add(f.Name, "latest", "latest must be a date YYYY-MM-DD")
		}
	}
	if !e.IsZero() && !l.IsZero() && e.After(l) {
		k.add(f.Name, "earliest", "earliest is after latest")
	}
}

func (k *settingsCheck) subset(field, setting string, got, known []string) {
	for _, g := range got {
		if !containsString(known, g) {
			k.add(field, setting, "%q is not one of %s", g, strings.Join(known, ", "))
		}
	}
}

// Display forms of an Option field (US-R230). Several choices: a dropdown or
// check boxes; one choice: a dropdown or radio buttons.
const (
	DisplayDropdown   = "dropdown"
	DisplayRadio      = "radio"
	DisplayCheckboxes = "checkboxes"
)

func (k *settingsCheck) choices(f Field) {
	if err := checkEnumOptions("", f); err != nil {
		k.add(f.Name, "options", "%s", strings.TrimPrefix(err.Error(), "schema: ."+f.Name+" (enum) "))
	}
	k.choiceNames(f)
	switch f.Display {
	case "", DisplayDropdown:
	case DisplayRadio:
		if f.Multiple {
			k.add(f.Name, "display", "radio buttons take one choice; use a dropdown or check boxes")
		}
	case DisplayCheckboxes:
		if !f.Multiple {
			k.add(f.Name, "display", "check boxes take several choices; use a dropdown or radio buttons")
		}
	default:
		k.add(f.Name, "display", "show as dropdown, radio or checkboxes")
	}
}

func (k *settingsCheck) choiceNames(f Field) {
	for _, value := range slices.Sorted(maps.Keys(f.OptionNames)) {
		if !containsString(f.Options, value) {
			k.add(f.Name, "options", "%q has a name and is not one of the choices", value)
		}
		names := f.OptionNames[value]
		for _, locale := range slices.Sorted(maps.Keys(names)) {
			if !lists.ValidLocale(locale) {
				k.add(f.Name, "options", "%q is not a language code such as da or en", locale)
			} else if !lists.ValidEntryName(names[locale]) {
				k.add(f.Name, "options", "the name of a choice is one line of at most %d characters", lists.MaxName)
			}
		}
	}
}

// TidyChoices returns the field without the spaces around the names of its
// choices, and without empty names.
func TidyChoices(f Field) Field {
	var tidy map[string]map[string]string
	for value, names := range f.OptionNames {
		for locale, name := range names {
			if name = strings.TrimSpace(name); name == "" {
				continue
			}
			if tidy == nil {
				tidy = map[string]map[string]string{}
			}
			if tidy[value] == nil {
				tidy[value] = map[string]string{}
			}
			tidy[value][locale] = name
		}
	}
	f.OptionNames = tidy
	return f
}

func (k *settingsCheck) blocks(f Field) {
	if len(f.Allow) == 0 {
		k.add(f.Name, "allow", "at least one component must be allowed")
	}
	for _, name := range f.Allow {
		if !k.has(name, Kind.IsNestable) {
			k.add(f.Name, "allow", "%q is not a nestable or universal component", name)
		}
	}
	k.counts(f)
}

// files checks the fewest and most files. What is stored already is let through:
// it could be saved before the numbers meant anything.
func (k *settingsCheck) files(f Field) {
	was := k.was(f)
	if was.Type == TypeAsset && was.Multiple == f.Multiple && equal(was.MinItems, f.MinItems) && equal(was.MaxItems, f.MaxItems) {
		return
	}
	if !f.Multiple && (f.MinItems != nil || f.MaxItems != nil) {
		k.add(f.Name, "minItems", "only a field for several files has a fewest and a most")
		return
	}
	k.counts(f)
}

func equal(a, b *int) bool { return a == b || a != nil && b != nil && *a == *b }

func (k *settingsCheck) counts(f Field) {
	if !nonNegative(f.MinItems) || !nonNegative(f.MaxItems) {
		k.add(f.Name, "minItems", "a count cannot be negative")
	}
	if f.MinItems != nil && f.MaxItems != nil && *f.MinItems > *f.MaxItems {
		k.add(f.Name, "minItems", "fewest is more than most")
	}
}

// defaultValue checks a default against the field's own shape and rules
// (US-R222). Defaults on fields that hold components are not supported.
func (k *settingsCheck) defaultValue(f Field) {
	if len(f.Default) == 0 || string(f.Default) == "null" {
		return
	}
	switch f.Type {
	case TypeBlocks, TypeComponent, TypeArray, TypeReference, TypeAsset, TypeMediaEmbed, TypeLink, TypeNavigation:
		k.add(f.Name, "default", "a %s field has no default value", f.Type)
		return
	}
	var v any
	if err := json.Unmarshal(defaultOf(f), &v); err != nil {
		k.add(f.Name, "default", "the default value is not valid JSON")
		return
	}
	r := Empty()
	if err := validateValue(r, f, v, f.Name); err != nil {
		k.add(f.Name, "default", "the default value does not fit the field: %s", strings.TrimPrefix(err.Error(), ErrInvalid.Error()+": "))
		return
	}
	was := k.was(f)
	if f.IncludeTime && was.IncludeTime && f.Earliest == was.Earliest && f.Latest == was.Latest && sameChoice(f, was) {
		return
	}
	opt := RuleOptions{Zone: k.in.Zone}
	if k.in.ListHas != nil && f.List != "" && !sameChoice(f, was) {
		opt.Lookups = listLookup{has: k.in.ListHas}
	}
	for _, p := range CheckValue(r, f, v, opt) {
		k.add(f.Name, "default", "the default value breaks a rule: %s", p.Message)
	}
}

// sameChoice reports whether two forms of a field have the same default from the
// same list. The stored form may be written with other spaces.
func sameChoice(a, b Field) bool {
	var x, y any
	return a.List == b.List && json.Unmarshal(a.Default, &x) == nil && json.Unmarshal(b.Default, &y) == nil && reflect.DeepEqual(x, y)
}

// listLookup is the Lookups of a default value: of what they can answer, a field
// with a default asks only for the entries of a list.
type listLookup struct {
	Lookups
	has func(list, value string) bool
}

func (l listLookup) ListHas(list, value string) bool { return l.has(list, value) }
