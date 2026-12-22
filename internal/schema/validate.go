package schema

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// ErrInvalid is the base error for a body that does not satisfy its schema.
// ErrUnknownType is returned when the doc-type is not in the registry. httpapi
// maps both to 400.
var (
	ErrInvalid     = errors.New("schema: document invalid")
	ErrUnknownType = errors.New("schema: unknown doc-type")
)

// ValidateDocument checks the SHAPE of a document's JSONB body: no unknown
// fields, and every value of the type its field declares (per-field type and
// i18n shape, recursing into blocks and arrays). It runs on every write.
//
// It does not check the field RULES (required, lengths, patterns, ranges,
// allowed components, choices, link kinds, sites): those block publishing
// only, so a draft can always be saved (US-R244). CheckRules reports them.
// A block whose component is unknown or not allowed is therefore not refused
// here either: after a schema change it is flagged, not made unsavable
// (US-R209).
//
// Keys beginning with "_" (e.g. `_type`, `_key`) are editor/meta keys and are
// ignored by the unknown-field check, and so are the values of a removed
// field, which are kept until the field is restored (US-R243).
func ValidateDocument(r *Registry, docType string, body json.RawMessage) error {
	dt, ok := r.DocType(docType)
	if !ok {
		return fmt.Errorf("%w: %q", ErrUnknownType, docType)
	}
	var obj map[string]any
	if err := json.Unmarshal(body, &obj); err != nil {
		return fmt.Errorf("%w: body is not a JSON object: %w", ErrInvalid, err)
	}
	return validateFields(r, docType, dt.Fields, obj, docType)
}

func validateFields(r *Registry, owner string, fields []Field, obj map[string]any, path string) error {
	allowed := make(map[string]bool, len(fields))
	for _, f := range fields {
		allowed[f.Name] = true
	}
	for k := range obj {
		if strings.HasPrefix(k, "_") || r.isRemoved(owner, k) {
			continue // editor/meta key (_type, _key, ...), or a removed field's kept value
		}
		if !allowed[k] {
			return fmt.Errorf("%w: unknown field %q at %s", ErrInvalid, k, path)
		}
	}
	for _, f := range fields {
		v, present := obj[f.Name]
		if !present || v == nil {
			continue // a missing value is a rule (required), checked at publish
		}
		if err := validateValue(r, f, v, path+"."+f.Name); err != nil {
			return err
		}
	}
	return nil
}

func validateValue(r *Registry, f Field, v any, path string) error {
	// Field-level i18n: translated scalars carry a locale-keyed object.
	if f.I18n && isI18nScalar(f.Type) {
		if _, ok := v.(map[string]any); !ok {
			return fmt.Errorf("%w: field %s must be an i18n object (locale-keyed)", ErrInvalid, path)
		}
		return nil
	}

	switch f.Type {
	case TypeString, TypeText:
		if _, ok := v.(string); !ok {
			return fmt.Errorf("%w: field %s must be a string", ErrInvalid, path)
		}
	case TypeDate:
		if f.IncludeTime {
			return validateDateTime(v, path)
		}
		str, ok := v.(string)
		if !ok {
			return fmt.Errorf("%w: field %s must be a YYYY-MM-DD date string", ErrInvalid, path)
		}
		if _, err := time.Parse(time.DateOnly, str); err != nil {
			return fmt.Errorf("%w: field %s must be a valid calendar date (YYYY-MM-DD)", ErrInvalid, path)
		}
	case TypeDateTime:
		return validateDateTime(v, path)
	case TypeURL:
		str, ok := v.(string)
		if !ok || !validURL(f, str) {
			return fmt.Errorf("%w: field %s must be an absolute URL (%s)", ErrInvalid, path, describeURLRule(f))
		}
	case TypeEnum:
		// Whether the value is one of the choices is a rule: a choice removed
		// later must not make the document unsavable.
		return validateChoiceShape(f, v, path)
	case TypeMediaEmbed:
		if _, err := normalizeEmbed(v); err != nil {
			return fmt.Errorf("%w: field %s: %w", ErrInvalid, path, err)
		}
	case TypeRichText:
		// Lenient: rich text may be a string or structured (portable-text-like).
	case TypeNumber:
		if _, ok := v.(float64); !ok {
			return fmt.Errorf("%w: field %s must be a number", ErrInvalid, path)
		}
	case TypeBoolean:
		if _, ok := v.(bool); !ok {
			return fmt.Errorf("%w: field %s must be a boolean", ErrInvalid, path)
		}
	case TypeAsset:
		if f.Multiple {
			return validateEach(v, path, validateAsset)
		}
		return validateAsset(v, path)
	case TypeLink:
		return validateLinkShape(v, path)
	case TypeNavigation:
		return validateNavigationShape(v, path)
	case TypeComponent:
		return validateComponentShape(r, v, path)
	case TypeReference:
		if f.Multiple {
			return validateEach(v, path, validateRefID)
		}
		return validateRefID(v, path)
	case TypeArray:
		return validateArray(r, f, v, path)
	case TypeBlocks:
		return validateBlocks(r, f, v, path)
	default:
		return fmt.Errorf("%w: field %s has unsupported type %q", ErrInvalid, path, f.Type)
	}
	return nil
}

func validateArray(r *Registry, f Field, v any, path string) error {
	arr, ok := v.([]any)
	if !ok {
		return fmt.Errorf("%w: field %s must be an array", ErrInvalid, path)
	}
	if f.Items == TypeString {
		return validateStringItems(f, arr, path)
	}
	if err := validateItemKeys(arr, path); err != nil {
		return err
	}
	for i, el := range arr {
		obj, ok := el.(map[string]any)
		if !ok {
			return fmt.Errorf("%w: %s[%d] must be an object", ErrInvalid, path, i)
		}
		if err := validateFields(r, "", f.Of, obj, fmt.Sprintf("%s[%d]", path, i)); err != nil {
			return err
		}
	}
	return nil
}

func validateBlocks(r *Registry, f Field, v any, path string) error {
	arr, ok := v.([]any)
	if !ok {
		return fmt.Errorf("%w: field %s must be an array of blocks", ErrInvalid, path)
	}
	allow := toSet(f.Allow)
	for i, el := range arr {
		blk, ok := el.(map[string]any)
		if !ok {
			return fmt.Errorf("%w: %s[%d] must be a block object", ErrInvalid, path, i)
		}
		bt, _ := blk["_type"].(string)
		if bt == "" {
			return fmt.Errorf("%w: %s[%d] missing _type", ErrInvalid, path, i)
		}
		def, known := r.Block(bt)
		if !allow[bt] || !known {
			continue // flagged by CheckRules (not allowed / unknown component), not refused
		}
		// rich_text.format decides which sanitizer runs, so an unrecognized
		// value is rejected here rather than silently routed. This gate is
		// effective because both write paths validate BEFORE they sanitize
		// (measured: internal/httpapi/httpapi.go:705 and :741).
		//
		// What this gate adds over the field typing that already ran: measured
		// by disarming it, 5 of 7 bad values got through — the unknown strings
		// ("HTML", "Html", "html ", "prosemirror") and explicit null. 42 and {}
		// were still rejected by the string field type, so this gate is not
		// what keeps those out. Null matters because the sanitizer's type
		// assertion reads it as absent and picks the structured path.
		if bt == "rich_text" {
			if raw, present := blk["format"]; present {
				format, isString := raw.(string)
				if !isString || !richTextFormats[format] {
					return fmt.Errorf("%w: %s[%d]:%s format %v unknown (want %q or %q)",
						ErrInvalid, path, i, bt, raw, formatPortableText, formatHTML)
				}
			}
		}
		if err := validateFields(r, bt, def.Fields, blk, fmt.Sprintf("%s[%d]:%s", path, i, bt)); err != nil {
			return err
		}
	}
	return nil
}

// isI18nScalar reports whether i18n translation applies to a field type.
func isI18nScalar(t FieldType) bool {
	return t == TypeString || t == TypeText || t == TypeRichText
}

func containsString(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// validateStringItems checks an `items: string` array. Items must be strings
// (empty allowed only when no options). With `options` it behaves as a
// multi-select: every item must be one of the options and none may repeat.
func validateStringItems(f Field, arr []any, path string) error {
	seen := make(map[string]bool, len(arr))
	for i, el := range arr {
		str, ok := el.(string)
		if !ok {
			return fmt.Errorf("%w: %s[%d] must be a string", ErrInvalid, path, i)
		}
		if len(f.Options) == 0 {
			continue
		}
		if !containsString(f.Options, str) {
			return fmt.Errorf("%w: %s[%d] must be one of %s", ErrInvalid, path, i, strings.Join(f.Options, ", "))
		}
		if seen[str] {
			return fmt.Errorf("%w: %s[%d] repeats %q", ErrInvalid, path, i, str)
		}
		seen[str] = true
	}
	return nil
}

// maxAltLength bounds an alt text; screen readers read it in full.
const maxAltLength = 1000

// validateAsset accepts an asset id string, or {asset: id, alt: text} when the
// field carries its own alt text. alt is a string, or a locale-keyed object of
// strings; nothing else may be in the object.
func validateAsset(v any, path string) error {
	if _, ok := v.(string); ok {
		return nil
	}
	obj, ok := v.(map[string]any)
	if !ok {
		return fmt.Errorf("%w: field %s must be a asset reference (string id, or {asset, alt})", ErrInvalid, path)
	}
	for k := range obj {
		if k != "asset" && k != "alt" {
			return fmt.Errorf("%w: field %s must be a asset reference (string id, or {asset, alt}): unknown key %q", ErrInvalid, path, k)
		}
	}
	if id, ok := obj["asset"].(string); !ok || id == "" {
		return fmt.Errorf("%w: field %s must be a asset reference (string id, or {asset, alt}): asset id missing", ErrInvalid, path)
	}
	switch alt := obj["alt"].(type) {
	case nil:
	case string:
		if len(alt) > maxAltLength {
			return fmt.Errorf("%w: field %s.alt is longer than %d bytes", ErrInvalid, path, maxAltLength)
		}
	case map[string]any:
		for loc, t := range alt {
			str, ok := t.(string)
			if !ok || len(str) > maxAltLength {
				return fmt.Errorf("%w: field %s.alt.%s must be a string of at most %d bytes", ErrInvalid, path, loc, maxAltLength)
			}
		}
	default:
		return fmt.Errorf("%w: field %s.alt must be a string or a locale-keyed object", ErrInvalid, path)
	}
	return nil
}

func toSet(list []string) map[string]bool {
	out := make(map[string]bool, len(list))
	for _, s := range list {
		out[s] = true
	}
	return out
}

func validateDateTime(v any, path string) error {
	str, ok := v.(string)
	if !ok {
		return fmt.Errorf("%w: field %s must be an RFC 3339 datetime string", ErrInvalid, path)
	}
	if _, err := time.Parse(time.RFC3339, str); err != nil {
		return fmt.Errorf("%w: field %s must be an RFC 3339 datetime (e.g. 2026-01-31T09:30:00Z)", ErrInvalid, path)
	}
	return nil
}

// validateEach checks a list value item by item (a gallery of assets).
func validateEach(v any, path string, one func(any, string) error) error {
	arr, ok := v.([]any)
	if !ok {
		return fmt.Errorf("%w: field %s must be a list", ErrInvalid, path)
	}
	for i, el := range arr {
		if err := one(el, fmt.Sprintf("%s[%d]", path, i)); err != nil {
			return err
		}
	}
	return nil
}

// validateChoiceShape: one choice is a string, several a list of strings.
func validateChoiceShape(f Field, v any, path string) error {
	if !f.Multiple {
		if _, ok := v.(string); !ok {
			return fmt.Errorf("%w: field %s must be a string choice", ErrInvalid, path)
		}
		return nil
	}
	return validateEach(v, path, func(el any, p string) error {
		if _, ok := el.(string); !ok {
			return fmt.Errorf("%w: %s must be a string choice", ErrInvalid, p)
		}
		return nil
	})
}

// Link kinds (US-R234).
const (
	LinkPage  = "page"
	LinkURL   = "url"
	LinkEmail = "email"
	LinkAsset = "asset"
)

var linkKinds = map[string]bool{LinkPage: true, LinkURL: true, LinkEmail: true, LinkAsset: true}

// validateLinkShape: {kind, target, newTab?}. Whether the kind is allowed by
// the field and the target is well formed are rules.
func validateLinkShape(v any, path string) error {
	obj, ok := v.(map[string]any)
	if !ok {
		return fmt.Errorf("%w: field %s must be a link object {kind, target, newTab}", ErrInvalid, path)
	}
	for k := range obj {
		if k != "kind" && k != "target" && k != "newTab" {
			return fmt.Errorf("%w: field %s: unknown link key %q", ErrInvalid, path, k)
		}
	}
	if kind, _ := obj["kind"].(string); !linkKinds[kind] {
		return fmt.Errorf("%w: field %s: link kind must be page, url, email or asset", ErrInvalid, path)
	}
	if _, ok := obj["target"].(string); !ok {
		return fmt.Errorf("%w: field %s: link target must be a string", ErrInvalid, path)
	}
	if nt, present := obj["newTab"]; present {
		if _, ok := nt.(bool); !ok {
			return fmt.Errorf("%w: field %s: newTab must be true or false", ErrInvalid, path)
		}
	}
	return nil
}

// validateComponentShape: one component object with a _type. Its fields are
// checked when the component is known; which component it must be is a rule.
func validateComponentShape(r *Registry, v any, path string) error {
	obj, ok := v.(map[string]any)
	if !ok {
		return fmt.Errorf("%w: field %s must be one component object", ErrInvalid, path)
	}
	bt, _ := obj["_type"].(string)
	if bt == "" {
		return fmt.Errorf("%w: %s missing _type", ErrInvalid, path)
	}
	def, known := r.Block(bt)
	if !known {
		return nil
	}
	return validateFields(r, bt, def.Fields, obj, path+":"+bt)
}

func validateRefID(v any, path string) error {
	if _, ok := v.(string); !ok {
		return fmt.Errorf("%w: field %s must be a reference (string id)", ErrInvalid, path)
	}
	return nil
}
