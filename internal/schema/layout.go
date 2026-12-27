package schema

import (
	"encoding/json"
	"strconv"
	"strings"
	"unicode/utf8"
)

// How a component's fields sit in the editor: groups, widths, the field that
// names the component, and fields shown only when another is filled in
// (US-R238 to US-R241).

// Widths of a field in the editor (US-R239). An unset width is full.
const (
	WidthFull = "full"
	WidthHalf = "half"
)

// maxGroupName is the longest name of a group, in characters: it is a tab.
const maxGroupName = 40

// CanBeTitle reports whether a field of this type can name its component in
// lists: types whose value reads as one line of text (US-R240).
func CanBeTitle(t FieldType) bool {
	switch t {
	case TypeString, TypeText, TypeNumber, TypeDate, TypeEnum:
		return true
	}
	return false
}

// MarkedTitle returns the field a developer chose as the title, if any.
func MarkedTitle(fields []Field) (Field, bool) {
	for _, f := range fields {
		if f.UseAsTitle && !f.Removed {
			return f, true
		}
	}
	return Field{}, false
}

// TitleText reads a stored value of a title field as one line of text, "" when
// it is not filled in. A translated value is read in the default language.
func TitleText(f Field, raw json.RawMessage, defaultLocale string) string {
	var v any
	if len(raw) == 0 || json.Unmarshal(raw, &v) != nil {
		return ""
	}
	if m, ok := v.(map[string]any); ok && f.I18n {
		v = m[defaultLocale]
	}
	return plainText(v)
}

// SetTitle writes title into the title field f of body, a translated one in
// locale; the other languages stay. ok is false for a field that does not hold
// free text (a number, a date, an option).
func SetTitle(f Field, body json.RawMessage, title, locale string) (out json.RawMessage, ok bool, err error) {
	if f.Type != TypeString && f.Type != TypeText {
		return body, false, nil
	}
	fields := map[string]json.RawMessage{}
	if len(body) > 0 {
		if err := json.Unmarshal(body, &fields); err != nil {
			return nil, false, err
		}
	}
	var value any = title
	if f.I18n {
		texts := map[string]any{}
		// A value from before the field was translated is replaced.
		_ = json.Unmarshal(fields[f.Name], &texts)
		if texts == nil {
			texts = map[string]any{}
		}
		texts[locale] = title
		value = texts
	}
	if fields[f.Name], err = json.Marshal(value); err != nil {
		return nil, false, err
	}
	out, err = json.Marshal(fields)
	return out, err == nil, err
}

func plainText(v any) string {
	switch t := v.(type) {
	case string:
		return strings.Join(strings.Fields(t), " ")
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case []any:
		var parts []string
		for _, el := range t {
			if s := plainText(el); s != "" {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, ", ")
	}
	return ""
}

func (k *settingsCheck) layout(f Field) {
	switch f.Width {
	case "", WidthFull, WidthHalf:
	default:
		k.add(f.Name, "width", "width is full or half")
	}
	if f.Group != strings.TrimSpace(f.Group) || strings.ContainsAny(f.Group, "\r\n\t") {
		k.add(f.Name, "group", "a group's name has no spaces around it and is one line")
	}
	if utf8.RuneCountInString(f.Group) > maxGroupName {
		k.add(f.Name, "group", "a group's name is at most %d characters", maxGroupName)
	}
}

// titles checks that at most one field is the title, and that it can be one.
func (k *settingsCheck) titles(fields []Field) {
	first := ""
	for _, f := range fields {
		if !f.UseAsTitle {
			continue
		}
		if !CanBeTitle(f.Type) {
			k.add(f.Name, "useAsTitle", "only a text, textarea, number, date or option field can be the title")
		}
		if first != "" {
			k.add(f.Name, "useAsTitle", "%s is already the title; a component has one", first)
			continue
		}
		first = f.Name
	}
}

// conditions checks every "Show only when": it names another field of the same
// component, and no chain of them comes back to where it began (US-R241).
func (k *settingsCheck) conditions(fields []Field) {
	when := make(map[string]string, len(fields))
	for _, f := range fields {
		when[f.Name] = f.ShowWhen
	}
	for _, f := range fields {
		if f.ShowWhen == "" {
			continue
		}
		if f.ShowWhen == f.Name {
			k.add(f.Name, "showWhen", "a field cannot depend on itself")
			continue
		}
		if _, ok := when[f.ShowWhen]; !ok {
			k.add(f.Name, "showWhen", "%q is not a field of this component", f.ShowWhen)
			continue
		}
		next := when[f.ShowWhen]
		for range fields {
			if next == "" || next == f.Name {
				break
			}
			next = when[next]
		}
		if next == f.Name {
			k.add(f.Name, "showWhen", "%s depends on this field, so neither would ever be shown", f.ShowWhen)
		}
	}
}

// visible says which fields of an object are shown: those without a
// condition, and those whose condition is itself shown and filled in.
func (c *ruleCheck) visible(fields []Field, obj map[string]any) map[string]bool {
	byName := make(map[string]Field, len(fields))
	for _, f := range fields {
		byName[f.Name] = f
	}
	out := make(map[string]bool, len(fields))
	for _, f := range fields {
		shown, at := true, f
		// One step per field is enough; a cycle, which a save refuses, ends.
		for range fields {
			if at.ShowWhen == "" {
				break
			}
			on, ok := byName[at.ShowWhen]
			if !ok {
				break // the condition is gone: show the field
			}
			if c.empty(on, obj[on.Name]) {
				shown = false
				break
			}
			at = on
		}
		out[f.Name] = shown
	}
	return out
}
