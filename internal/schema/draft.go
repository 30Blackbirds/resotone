package schema

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
)

// A draft may be saved with empty required fields (US-R130, US-R132): only
// publishing needs them. ValidateDraft checks everything ValidateDocument does
// except presence of required fields; MissingRequired lists the ones that a
// publish still needs.

var draftRegistries sync.Map // *Registry -> *Registry with Required cleared

// draftView is r with every Required flag cleared, built once per registry.
func draftView(r *Registry) *Registry {
	if v, ok := draftRegistries.Load(r); ok {
		return v.(*Registry)
	}
	out := &Registry{docTypes: make(map[string]DocType, len(r.docTypes)), blocks: make(map[string]BlockType, len(r.blocks))}
	for name, dt := range r.docTypes {
		dt.Fields = optionalFields(dt.Fields)
		out.docTypes[name] = dt
	}
	for name, bt := range r.blocks {
		bt.Fields = optionalFields(bt.Fields)
		out.blocks[name] = bt
	}
	v, _ := draftRegistries.LoadOrStore(r, out)
	return v.(*Registry)
}

func optionalFields(fields []Field) []Field {
	out := make([]Field, len(fields))
	for i, f := range fields {
		f.Required = false
		f.Of = optionalFields(f.Of)
		out[i] = f
	}
	return out
}

// ValidateDraft is ValidateDocument without the required-field check.
func ValidateDraft(r *Registry, docType string, body json.RawMessage) error {
	return ValidateDocument(draftView(r), docType, body)
}

// MissingField is a required field with no value: where it is, the key of the
// component it belongs to ("" for the document's own fields), and its name.
type MissingField struct {
	// Path is dotted from the body root, with list positions: "blocks.2.headline".
	Path         string `json:"path"`
	ComponentKey string `json:"componentKey,omitempty"`
	Component    string `json:"component,omitempty"`
	Field        string `json:"field"`
	Label        string `json:"label"`
}

// MissingRequired lists every required field without a value in body, the
// document's own and those of every block it uses, in document order. A
// translated field needs a value in locale (the project's default language,
// C42); other languages may be empty. A body that does not parse lists
// nothing: shape errors are ValidateDraft's to report.
func MissingRequired(r *Registry, docType string, body json.RawMessage, locale string) ([]MissingField, error) {
	dt, ok := r.DocType(docType)
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrUnknownType, docType)
	}
	var obj map[string]any
	if err := json.Unmarshal(body, &obj); err != nil {
		return nil, fmt.Errorf("%w: body is not a JSON object: %w", ErrInvalid, err)
	}
	out := []MissingField{}
	missingIn(r, dt.Fields, obj, "", "", "", locale, &out)
	return out, nil
}

func missingIn(r *Registry, fields []Field, obj map[string]any, prefix, compKey, comp, locale string, out *[]MissingField) {
	for _, f := range fields {
		path := strings.TrimPrefix(prefix+"."+f.Name, ".")
		v := obj[f.Name]
		if f.Required && isEmpty(f, v, locale) {
			*out = append(*out, MissingField{Path: path, ComponentKey: compKey, Component: comp, Field: f.Name, Label: f.Name})
		}
		arr, _ := v.([]any)
		switch f.Type {
		case TypeBlocks:
			for i, el := range arr {
				blk, _ := el.(map[string]any)
				name, _ := blk["_type"].(string)
				def, ok := r.Block(name)
				if !ok {
					continue
				}
				key, _ := blk["_key"].(string)
				missingIn(r, def.Fields, blk, fmt.Sprintf("%s.%d", path, i), key, name, locale, out)
			}
		case TypeArray:
			for i, el := range arr {
				item, ok := el.(map[string]any)
				if !ok || len(f.Of) == 0 {
					continue
				}
				missingIn(r, f.Of, item, fmt.Sprintf("%s.%d", path, i), compKey, comp, locale, out)
			}
		default:
		}
	}
}

// isEmpty reports whether v gives f no value: absent, null, an empty string or
// list, or a translated value with nothing in locale.
func isEmpty(f Field, v any, locale string) bool {
	if f.I18n && isI18nScalar(f.Type) {
		m, ok := v.(map[string]any)
		if !ok {
			return true
		}
		return isEmpty(Field{Type: f.Type}, m[locale], locale)
	}
	switch t := v.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(t) == ""
	case []any:
		return len(t) == 0
	case map[string]any:
		return len(t) == 0
	}
	return false
}
