package delivery

import (
	"fmt"
	"strings"

	"github.com/30blackbirds/resotone/internal/schema"
)

// Limits on ?fields. A selection is a list of names, so its cost is small; the
// caps keep a request line from carrying an unbounded one.
const (
	maxFieldsBytes = 1024
	maxFieldPaths  = 50
)

// projection is the set of fields a request asked for with ?fields. A nil
// projection keeps everything: the response a request without ?fields gets.
type projection struct {
	fields map[string]*projection // nil: keep the whole value
}

// keeps reports whether the top-level field name is selected.
func (p *projection) keeps(name string) bool {
	if p == nil || p.fields == nil {
		return true
	}
	_, ok := p.fields[name]
	return ok
}

// child is the selection inside field name, nil when all of it is kept.
func (p *projection) child(name string) *projection {
	if p == nil || p.fields == nil {
		return nil
	}
	return p.fields[name]
}

// parseFields reads ?fields for content type typ: comma-separated field names,
// a dotted path to select inside the items of an array of objects, or * for
// every field. Each name is looked up in the schema; a name it does not declare
// is a message for a 400, since a misspelled field would otherwise answer as a
// document that has no such value.
//
// A path may also continue into a reference that the request expands (exp, from
// ?expand): it then selects among the fields of the expanded document.
func parseFields(reg *schema.Registry, typ, raw string, exp *expandTree) (*projection, string) {
	if len(raw) > maxFieldsBytes {
		return nil, fmt.Sprintf("fields: longer than %d bytes", maxFieldsBytes)
	}
	if reg == nil {
		return nil, "fields: no schema is loaded, so field names cannot be checked"
	}
	dt, ok := reg.DocType(typ)
	if !ok {
		return nil, fmt.Sprintf("fields: %q is not a content type", typ)
	}
	paths := strings.Split(raw, ",")
	if len(paths) > maxFieldPaths {
		return nil, fmt.Sprintf("fields: at most %d names", maxFieldPaths)
	}
	root := &projection{fields: map[string]*projection{}}
	for _, path := range paths {
		path = strings.TrimSpace(path)
		if path == "*" {
			return &projection{}, ""
		}
		if msg := root.add(reg, dt.Fields, strings.Split(path, "."), fmt.Sprintf("type %q", typ), true, exp); msg != "" {
			return nil, msg
		}
	}
	return root, ""
}

// add selects path below p, checking each segment against fields.
func (p *projection) add(reg *schema.Registry, fields []schema.Field, path []string, owner string, top bool, exp *expandTree) string {
	name := path[0]
	f, ok := findField(fields, name)
	switch {
	case ok:
	case top && name == "title":
		// The title is a document column that every envelope surfaces in data.
		f = schema.Field{Name: "title", Type: schema.TypeString}
	case name == "":
		return "fields: an empty name (check for a stray comma or dot)"
	default:
		return fmt.Sprintf("fields: unknown field %q on %s", name, owner)
	}
	existing, seen := p.fields[name]
	if len(path) == 1 {
		p.fields[name] = nil // the whole field; wins over a narrower selection
		return ""
	}
	// What lies below the field: the items of an array of objects, or the
	// document a reference names when the request expands it.
	var below []schema.Field
	belowOwner, belowTop := "the items of "+name, false
	switch {
	case f.Type == schema.TypeArray && len(f.Of) > 0:
		below = f.Of
	case f.Type == schema.TypeReference:
		target, known := reg.DocType(f.Ref)
		if sub := exp.child(name); sub == nil || !sub.here || !known {
			return fmt.Sprintf("fields: %s is a reference; add it to expand to select inside it", name)
		}
		below, belowOwner, belowTop = target.Fields, fmt.Sprintf("type %q (the target of %s)", f.Ref, name), true
	default:
		return fmt.Sprintf("fields: %s is a %s field and has no fields below it", name, f.Type)
	}
	if seen && existing == nil {
		return "" // the whole field is already selected
	}
	if existing == nil {
		existing = &projection{fields: map[string]*projection{}}
		p.fields[name] = existing
	}
	return existing.add(reg, below, path[1:], belowOwner, belowTop, exp.child(name))
}

func findField(fields []schema.Field, name string) (schema.Field, bool) {
	for _, f := range fields {
		if f.Name == name {
			return f, true
		}
	}
	return schema.Field{}, false
}

// prune cuts a resolved array of objects down to the selected item fields.
// Editor meta keys (_key, _type) stay, as they do everywhere else.
func (p *projection) prune(v any) any {
	if p == nil || p.fields == nil {
		return v
	}
	arr, ok := v.([]any)
	if !ok {
		return v
	}
	out := make([]any, 0, len(arr))
	for _, el := range arr {
		obj, ok := el.(map[string]any)
		if !ok {
			out = append(out, el)
			continue
		}
		kept := make(map[string]any, len(p.fields))
		for k, val := range obj {
			if strings.HasPrefix(k, "_") {
				kept[k] = val
			} else if sub, ok := p.fields[k]; ok {
				kept[k] = sub.prune(val)
			}
		}
		out = append(out, kept)
	}
	return out
}
