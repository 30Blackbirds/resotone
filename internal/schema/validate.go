package schema

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// maxURLLength bounds a url field; browsers and proxies cap far lower anyway.
const maxURLLength = 2048

// ErrInvalid is the base error for a body that does not satisfy its schema.
// ErrUnknownType is returned when the doc-type is not in the registry. httpapi
// maps both to 400.
var (
	ErrInvalid     = errors.New("schema: document invalid")
	ErrUnknownType = errors.New("schema: unknown doc-type")
)

// ValidateDocument checks that a document's JSONB body satisfies its doc-type
// schema: required fields present, no unknown fields, per-field type + i18n
// shape, and — for blocks fields — every block's `_type` is permitted by the
// allowlist and its fields validate (recursing into nested blocks/arrays).
//
// Keys beginning with "_" (e.g. `_type`, `_key`) are editor/meta keys and are
// ignored by the unknown-field check.
func ValidateDocument(r *Registry, docType string, body json.RawMessage) error {
	dt, ok := r.DocType(docType)
	if !ok {
		return fmt.Errorf("%w: %q", ErrUnknownType, docType)
	}
	var obj map[string]any
	if err := json.Unmarshal(body, &obj); err != nil {
		return fmt.Errorf("%w: body is not a JSON object: %w", ErrInvalid, err)
	}
	return validateFields(r, dt.Fields, obj, docType)
}

func validateFields(r *Registry, fields []Field, obj map[string]any, path string) error {
	allowed := make(map[string]bool, len(fields))
	for _, f := range fields {
		allowed[f.Name] = true
	}
	for k := range obj {
		if strings.HasPrefix(k, "_") {
			continue // editor/meta key (_type, _key, ...)
		}
		if !allowed[k] {
			return fmt.Errorf("%w: unknown field %q at %s", ErrInvalid, k, path)
		}
	}
	for _, f := range fields {
		v, present := obj[f.Name]
		if !present || v == nil {
			if f.Required {
				return fmt.Errorf("%w: missing required field %q at %s", ErrInvalid, f.Name, path)
			}
			continue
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
	case TypeDateTime:
		str, ok := v.(string)
		if !ok {
			return fmt.Errorf("%w: field %s must be an RFC 3339 datetime string", ErrInvalid, path)
		}
		if _, err := time.Parse(time.RFC3339, str); err != nil {
			return fmt.Errorf("%w: field %s must be an RFC 3339 datetime (e.g. 2026-01-31T09:30:00Z)", ErrInvalid, path)
		}
	case TypeURL:
		str, ok := v.(string)
		if !ok || !validHTTPURL(str) {
			return fmt.Errorf("%w: field %s must be an absolute http or https URL", ErrInvalid, path)
		}
	case TypeEnum:
		str, ok := v.(string)
		if !ok || !containsString(f.Options, str) {
			return fmt.Errorf("%w: field %s must be one of %s", ErrInvalid, path, strings.Join(f.Options, ", "))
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
	case TypeAsset, TypeReference:
		if _, ok := v.(string); !ok {
			return fmt.Errorf("%w: field %s must be a %s reference (string id)", ErrInvalid, path, f.Type)
		}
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
	for i, el := range arr {
		obj, ok := el.(map[string]any)
		if !ok {
			return fmt.Errorf("%w: %s[%d] must be an object", ErrInvalid, path, i)
		}
		if err := validateFields(r, f.Of, obj, fmt.Sprintf("%s[%d]", path, i)); err != nil {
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
	allow := make(map[string]bool, len(f.Allow))
	for _, name := range f.Allow {
		allow[name] = true
	}
	for i, el := range arr {
		blk, ok := el.(map[string]any)
		if !ok {
			return fmt.Errorf("%w: %s[%d] must be a block object", ErrInvalid, path, i)
		}
		bt, _ := blk["_type"].(string)
		if bt == "" {
			return fmt.Errorf("%w: %s[%d] missing _type", ErrInvalid, path, i)
		}
		if !allow[bt] {
			return fmt.Errorf("%w: %s[%d] block %q not allowed here", ErrInvalid, path, i, bt)
		}
		def, ok := r.Block(bt)
		if !ok {
			return fmt.Errorf("%w: %s[%d] unknown block %q", ErrInvalid, path, i, bt)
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
		if err := validateFields(r, def.Fields, blk, fmt.Sprintf("%s[%d]:%s", path, i, bt)); err != nil {
			return err
		}
	}
	return nil
}

// isI18nScalar reports whether i18n translation applies to a field type.
func isI18nScalar(t FieldType) bool {
	return t == TypeString || t == TypeText || t == TypeRichText
}

// validHTTPURL accepts only absolute http/https URLs with a host and no
// embedded credentials. Control characters and whitespace are rejected so a
// value cannot smuggle a second URL or header through a later consumer. The
// URL is parsed, never fetched.
func validHTTPURL(s string) bool {
	if s == "" || len(s) > maxURLLength {
		return false
	}
	for _, r := range s {
		if r <= ' ' || r == 0x7f {
			return false
		}
	}
	u, err := url.Parse(s)
	if err != nil {
		return false
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return false
	}
	return u.Hostname() != "" && u.User == nil
}

func containsString(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
