package components

import "encoding/json"

// The functions here read and rewrite decoded document bodies. A component
// appears in a body in two ways: as the document itself (the root object,
// when the document's type is the component), and nested, as any object whose
// "_type" names it. A doc-type and a nestable component may share a name (see
// migration 0020), so every function says which of the two it means.

// scope says where a component's values live in a body.
type scope struct {
	name   string
	root   bool // the body is a document of this component
	nested bool // objects with "_type" == name are this component
}

// visitObjects calls fn for the root object (isRoot) and every object below it.
func visitObjects(v any, fn func(obj map[string]any, isRoot bool)) {
	var walk func(v any, isRoot bool)
	walk = func(v any, isRoot bool) {
		switch t := v.(type) {
		case map[string]any:
			fn(t, isRoot)
			for _, child := range t {
				walk(child, false)
			}
		case []any:
			for _, child := range t {
				walk(child, false)
			}
		}
	}
	walk(v, true)
}

// owns reports whether obj holds this component's fields.
func (s scope) owns(obj map[string]any, isRoot bool) bool {
	if isRoot {
		return s.root
	}
	return s.nested && obj["_type"] == s.name
}

// renameType changes every nested "_type": from into to.
func renameType(v any, from, to string) bool {
	changed := false
	visitObjects(v, func(obj map[string]any, isRoot bool) {
		if !isRoot && obj["_type"] == from {
			obj["_type"] = to
			changed = true
		}
	})
	return changed
}

// renameKeys moves the values of the renamed fields (from, to pairs) to their
// new names in every object of the component. All moves of an object happen
// at once, so fields that swap names keep both values.
func renameKeys(v any, s scope, renames [][2]string) bool {
	changed := false
	visitObjects(v, func(obj map[string]any, isRoot bool) {
		if !s.owns(obj, isRoot) {
			return
		}
		moved := map[string]any{}
		for _, r := range renames {
			if val, ok := obj[r[0]]; ok {
				moved[r[1]] = val
				delete(obj, r[0])
			}
		}
		for k, val := range moved {
			obj[k] = val
			changed = true
		}
	})
	return changed
}

// eachValue calls fn with every stored, non-null value of the field.
func eachValue(v any, s scope, field string, fn func(any)) {
	visitObjects(v, func(obj map[string]any, isRoot bool) {
		if !s.owns(obj, isRoot) {
			return
		}
		if val, ok := obj[field]; ok && val != nil {
			fn(val)
		}
	})
}

// nestedTypes names every component a body holds nested, at any depth. A body
// that is not JSON holds none.
func nestedTypes(raw json.RawMessage) map[string]bool {
	out := map[string]bool{}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return out
	}
	visitObjects(v, func(obj map[string]any, isRoot bool) {
		if t, ok := obj["_type"].(string); ok && !isRoot {
			out[t] = true
		}
	})
	return out
}
