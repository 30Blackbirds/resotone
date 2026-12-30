package schema

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"time"

	"github.com/google/uuid"
)

// Conversion.Convert says what one value becomes. The functions here find the
// values: in an object of a component whose fields change, and in a whole old
// version that is restored.

// Change is one field as stored values have it now, under From.Name, and as
// they are to be.
type Change struct{ From, To Field }

// Reshapes reports whether changing the field was into now changes what its
// values are, or those of a field in its items.
func Reshapes(was, now Field) bool {
	if was.Type != now.Type || translated(was) != translated(now) {
		return true
	}
	switch was.Type {
	case TypeAsset, TypeEnum, TypeReference:
		return was.Multiple != now.Multiple
	case TypeDate:
		return was.IncludeTime != now.IncludeTime
	case TypeArray:
		return was.Items != now.Items || len(itemChanges(was, now)) > 0
	}
	return false
}

// itemChanges are the changes of the fields in the items of a list.
func itemChanges(was, now Field) []Change {
	var out []Change
	for _, a := range was.Of {
		for _, b := range now.Of {
			if a.Name == b.Name && Reshapes(a, b) {
				out = append(out, Change{From: a, To: b})
			}
		}
	}
	return out
}

// Fit converts the values of the changed fields in obj, and reports whether obj
// is another than before. each, which may be nil, is told of every value there
// was, where it is and what became of it. path is where obj is in the body.
func (c Conversion) Fit(changes []Change, obj map[string]any, path string, each func(path string, before json.RawMessage, fit Fit)) bool {
	changed := false
	for _, ch := range changes {
		v := obj[ch.From.Name]
		if v == nil {
			continue
		}
		at := joinPath(path, ch.From.Name)
		if ch.From.Type == TypeArray && ch.To.Type == TypeArray && ch.From.Items == ch.To.Items {
			items, _ := v.([]any)
			for i, el := range items {
				if item, ok := el.(map[string]any); ok && c.Fit(itemChanges(ch.From, ch.To), item, fmt.Sprintf("%s[%d]", at, i), each) {
					changed = true
				}
			}
			continue
		}
		var before json.RawMessage
		if each != nil {
			before, _ = json.Marshal(v) //nolint:errchkjson // v was decoded from JSON
		}
		fit := c.Convert(ch.From, ch.To, v)
		if fit.Value == nil {
			delete(obj, ch.From.Name)
			changed = true
		} else {
			changed = changed || !reflect.DeepEqual(v, fit.Value)
			obj[ch.From.Name] = fit.Value
		}
		if each != nil && (fit.Value != nil || len(fit.Lost) > 0) {
			each(at, before, fit)
		}
	}
	return changed
}

func joinPath(path, name string) string {
	if path == "" {
		return name
	}
	return path + "." + name
}

// FitVersion gives an old version of a document the form the project's
// components ask for now, also in a removed field, which can be restored. What a
// field was when the version was made is not kept, so it is read from the value;
// a value the field could hold as it is stays. Component fields without a value
// get theirs. A body that fits already is returned as it is.
func (r *Registry) FitVersion(docType string, body json.RawMessage, c Conversion) (json.RawMessage, error) {
	var v any
	if err := json.Unmarshal(body, &v); err != nil {
		return nil, fmt.Errorf("schema: decode body: %w", err)
	}
	changed := false
	VisitComponents(v, func(obj map[string]any, _ string, isRoot bool) {
		if c.fitOld(r.fieldsOf(docType, obj, isRoot), obj) {
			changed = true
		}
	})
	if r.FillComponents(docType, v, nil, nil) {
		changed = true
	}
	if !changed {
		return body, nil
	}
	return json.Marshal(v)
}

// fieldsOf are the fields an object of a body may hold values of: the
// document's, or those of the component it says it is.
func (r *Registry) fieldsOf(docType string, obj map[string]any, isRoot bool) []Field {
	if isRoot {
		fields, _ := r.storedFields(docType, Kind.IsDocument)
		return fields
	}
	name, _ := obj["_type"].(string)
	fields, _ := r.storedFields(name, Kind.IsNestable)
	return fields
}

func (c Conversion) fitOld(fields []Field, obj map[string]any) bool {
	changed := false
	for _, f := range fields {
		v := obj[f.Name]
		if v == nil {
			continue
		}
		if f.Type == TypeArray && f.Items == "" {
			items, _ := v.([]any)
			for _, el := range items {
				if item, ok := el.(map[string]any); ok && c.fitOld(f.Of, item) {
					changed = true
				}
			}
		}
		if was := fieldOf(f, v); Reshapes(was, f) {
			was.Name = f.Name
			changed = c.Fit([]Change{{From: was, To: f}}, obj, "", nil) || changed
		}
	}
	return changed
}

// fieldOf is a field that v is a value of: f itself where v can be one of its
// values, else the field v must have been stored in.
func fieldOf(f Field, v any) Field {
	switch t := v.(type) {
	case string:
		return fieldOfString(f, t)
	case float64:
		return Field{Type: TypeNumber}
	case bool:
		return Field{Type: TypeBoolean}
	case []any:
		return fieldOfList(f, t)
	case map[string]any:
		typ := formOf(t)
		switch {
		case typ != "":
		case holdsList(t):
			return Field{Type: TypeRichText, I18n: true}
		default:
			return textField(f, true)
		}
		return Field{Type: typ}
	}
	return f
}

// textField is f as one that holds text, for each language or once.
func textField(f Field, i18n bool) Field {
	if !isText(f.Type) {
		return Field{Type: TypeText, I18n: i18n}
	}
	f.I18n = i18n
	return f
}

func fieldOfString(f Field, s string) Field {
	switch f.Type {
	case TypeEnum:
		f.Multiple = false // a removed choice stays until another is picked
		return f
	case TypeAsset, TypeReference:
		if _, err := uuid.Parse(s); err == nil {
			f.Multiple = false
			return f
		}
	case TypeURL:
		return f
	case TypeMediaEmbed:
		if _, err := normalizeEmbed(s); err == nil {
			return f
		}
	case TypeLink:
		return Field{Type: TypeURL}
	case TypeDate, TypeDateTime:
		if _, err := time.Parse(time.RFC3339, s); err == nil {
			if f.Type == TypeDate {
				f.IncludeTime = true
			}
			return f
		}
		if _, err := time.Parse(time.DateOnly, s); err == nil {
			return Field{Type: TypeDate}
		}
	}
	return textField(f, false)
}

func fieldOfList(f Field, items []any) Field {
	object := func(want func(map[string]any) bool) bool {
		return slices.ContainsFunc(items, func(el any) bool {
			o, ok := el.(map[string]any)
			return ok && want(o)
		})
	}
	typed := object(func(o map[string]any) bool { return o["_type"] != nil })
	switch {
	case f.Type == TypeRichText && (typed || len(items) == 0):
		return Field{Type: TypeRichText}
	case IsPortableText(items):
		return Field{Type: TypeRichText}
	case typed:
		return Field{Type: TypeBlocks}
	case object(func(o map[string]any) bool { return formOf(o) == TypeAsset }):
		return Field{Type: TypeAsset, Multiple: true}
	case object(func(map[string]any) bool { return true }):
		if f.Type == TypeNavigation || f.Type == TypeArray && f.Items == "" {
			return f
		}
		return Field{Type: TypeArray}
	}
	// Strings, or nothing.
	switch f.Type {
	case TypeAsset, TypeEnum, TypeReference:
		f.Multiple = true
		return f
	case TypeBlocks, TypeNavigation, TypeArray:
		if len(items) == 0 || f.Items == TypeString {
			return f
		}
	}
	return Field{Type: TypeEnum, Multiple: true}
}

func holdsList(langs map[string]any) bool {
	for _, v := range langs {
		if _, ok := v.([]any); ok {
			return true
		}
	}
	return false
}

type conversionKey struct{}

// WithConversion puts what an old version is converted with on ctx.
func WithConversion(ctx context.Context, c Conversion) context.Context {
	return context.WithValue(ctx, conversionKey{}, c)
}

// ConversionFrom is what WithConversion put on ctx.
func ConversionFrom(ctx context.Context) Conversion {
	c, _ := ctx.Value(conversionKey{}).(Conversion)
	return c
}

// Changed says which components were given another form between two readings of
// a project's, by the name they had first: one that is gone or has another
// name, and one with a field that is gone, has another name or keeps another
// kind of value. A body made for the first reading may be wrong for the second
// when it holds one of them, and only then. Text and Textarea keep the same. A
// component that was never stored (it has no id) has no second reading.
func Changed(before, now []Component) map[string]bool {
	out := map[string]bool{}
	for _, was := range before {
		if was.ID == uuid.Nil {
			continue
		}
		i := slices.IndexFunc(now, func(c Component) bool { return c.ID == was.ID })
		if i < 0 || now[i].Name != was.Name || !holdsSame(was.Fields, now[i].Fields) {
			out[was.Name] = true
		}
	}
	return out
}

func holdsSame(before, now []Field) bool {
	for _, was := range before {
		i := slices.IndexFunc(now, func(f Field) bool { return f.Name == was.Name })
		if i < 0 {
			return false
		}
		is := now[i]
		if isText(was.Type) && isText(is.Type) {
			is.Type = was.Type
		}
		if Reshapes(was, is) {
			return false
		}
	}
	return true
}
