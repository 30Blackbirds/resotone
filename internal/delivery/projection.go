package delivery

import (
	"fmt"
	"slices"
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
		at := []level{{dt.Fields, fmt.Sprintf("type %q", typ), true}}
		if msg := root.add(reg, at, strings.Split(path, "."), exp); msg != "" {
			return nil, msg
		}
	}
	return root, ""
}

// level is where a path has come to: the fields of a content type, or of the
// items of an array. A reference that takes several types leads to one of each,
// and a name is right when one of them has it.
type level struct {
	fields []schema.Field
	owner  string
	doc    bool // a document, which also has a title
}

// targets are the content types a reference field may name.
func targets(reg *schema.Registry, f schema.Field) []level {
	var out []level
	for _, typ := range schema.RefsOf(f) {
		if dt, ok := reg.DocType(typ); ok {
			out = append(out, level{dt.Fields, fmt.Sprintf("type %q (the target of %s)", typ, f.Name), true})
		}
	}
	return out
}

// merge adds the levels of more that at does not have yet. Types that refer to
// each other would otherwise double the work with every step of a path.
func merge(at, more []level) []level {
	for _, m := range more {
		if !slices.ContainsFunc(at, func(l level) bool { return l.owner == m.owner && l.doc && m.doc }) {
			at = append(at, m)
		}
	}
	return at
}

// add selects path below p, checking each segment against the fields of at.
func (p *projection) add(reg *schema.Registry, at []level, path []string, exp *expandTree) string {
	name := path[0]
	if name == "" {
		return "fields: an empty name (check for a stray comma or dot)"
	}
	var (
		below []level // the items of an array, or the documents of a reference that is expanded
		known bool
		msg   string
	)
	refuse := func(format string, args ...any) {
		msg = fmt.Sprintf("fields: "+format, args...)
	}
	for _, l := range at {
		f, ok := findField(l.fields, name)
		if !ok && l.doc && name == "title" {
			// The title is a document column that every envelope surfaces in data.
			f, ok = schema.Field{Name: "title", Type: schema.TypeString}, true
		}
		if !ok {
			if msg == "" { // another type can say more
				refuse("unknown field %q on %s", name, l.owner)
			}
			continue
		}
		known = true
		if len(path) == 1 {
			break
		}
		switch {
		case f.Type == schema.TypeArray && len(f.Of) > 0:
			below = append(below, level{f.Of, "the items of " + name, false})
		case f.Type == schema.TypeReference:
			to := targets(reg, f)
			if sub := exp.child(name); sub == nil || !sub.here || len(to) == 0 {
				refuse("%s is a reference; add it to expand to select inside it", name)
				continue
			}
			below = merge(below, to)
		default:
			refuse("%s is a %s field and has no fields below it", name, f.Type)
		}
	}
	if len(path) == 1 && known {
		p.fields[name] = nil // the whole field; wins over a narrower selection
		return ""
	}
	if len(below) == 0 {
		return msg
	}
	existing, seen := p.fields[name]
	if seen && existing == nil {
		return "" // the whole field is already selected
	}
	if existing == nil {
		existing = &projection{fields: map[string]*projection{}}
		p.fields[name] = existing
	}
	return existing.add(reg, below, path[1:], exp.child(name))
}

func findField(fields []schema.Field, name string) (schema.Field, bool) {
	for _, f := range fields {
		if f.Name == name {
			return f, true
		}
	}
	return schema.Field{}, false
}

// prune cuts the resolved value of an array of objects down to the selected
// item fields. Editor meta keys (_key, _type) stay, as they do everywhere else.
// A reference stays whole: what is selected below it is cut where it is expanded.
func (p *projection) prune(f schema.Field, v any) any {
	arr, ok := v.([]any)
	if p == nil || p.fields == nil || f.Type != schema.TypeArray || !ok {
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
				item, _ := findField(f.Of, k)
				kept[k] = sub.prune(item, val)
			}
		}
		out = append(out, kept)
	}
	return out
}
