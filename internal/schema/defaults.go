package schema

import (
	"bytes"
	"encoding/json"
)

// ApplyDefaults fills each field of a new document that the body leaves out and
// that has a default value, in the document and in every component the body
// holds, at every depth (US-R222), and makes the component of every Component
// field the body leaves out (US-R233). A value the body gives, even an empty
// one, is kept. A body that is not an object is returned unchanged for the
// shape check to refuse.
//
// It is for a new document only: in a later save, a component without a value
// may be one an editor has emptied.
func ApplyDefaults(r *Registry, docType string, body json.RawMessage) json.RawMessage {
	dt, ok := r.DocType(docType)
	if !ok {
		return body
	}
	// Numbers keep the digits they were sent with.
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var obj map[string]any
	if dec.Decode(&obj) != nil || obj == nil {
		return body
	}
	filled := fillDefaults(r, dt.Fields, obj)
	if made := r.FillComponents(docType, obj, nil, nil); !filled && !made {
		return body
	}
	out, err := json.Marshal(obj)
	if err != nil {
		return body
	}
	return out
}

// fillDefaults does ApplyDefaults for one object with these fields, and reports
// whether it filled in anything. It only looks at components that are there, so
// one that can hold itself ends where the body does; FillComponents makes those
// that are not.
func fillDefaults(r *Registry, fields []Field, obj map[string]any) bool {
	changed := false
	component := func(v any) {
		c, _ := v.(map[string]any)
		name, _ := c["_type"].(string)
		if def, ok := r.Block(name); ok && fillDefaults(r, def.Fields, c) {
			changed = true
		}
	}
	for _, f := range fields {
		v, set := obj[f.Name]
		switch {
		case !set && len(f.Default) > 0:
			obj[f.Name] = f.Default
			changed = true
		case f.Type == TypeComponent:
			component(v)
		case f.Type == TypeBlocks:
			items, _ := v.([]any)
			for _, el := range items {
				component(el)
			}
		}
	}
	return changed
}

// defaultOf is a field's default value in the shape its value has. The default
// of a rich text is typed as plain text, and older ones are HTML.
func defaultOf(f Field) json.RawMessage {
	var v any
	if f.Type != TypeRichText || json.Unmarshal(f.Default, &v) != nil || v == nil {
		return f.Default
	}
	raw, err := json.Marshal((&RichTextRead{}).field(f, v, f.Name, richOwner{component: f.Name}))
	if err != nil {
		return f.Default
	}
	return raw
}

// KeepRemoved carries the values of removed fields from a stored body into a
// replacement that leaves them out (US-R213). A removed field is off the form,
// so a client that replaces the whole body does not send it; without this, an
// ordinary save would erase what a restore is meant to bring back. Top-level
// fields are kept, and so are the fields of blocks matched by their _key.
func KeepRemoved(r *Registry, docType string, stored, next json.RawMessage) json.RawMessage {
	if len(r.removed) == 0 {
		return next
	}
	var old, cur map[string]any
	if json.Unmarshal(stored, &old) != nil || json.Unmarshal(next, &cur) != nil || old == nil || cur == nil {
		return next
	}
	changed := keepFields(r, docType, old, cur)
	dt, ok := r.DocType(docType)
	if ok {
		for _, f := range dt.Fields {
			switch f.Type {
			case TypeBlocks:
				if keepInBlocks(r, old[f.Name], cur[f.Name]) {
					changed = true
				}
			case TypeComponent:
				if keepInComponent(r, f.Component, old[f.Name], cur[f.Name]) {
					changed = true
				}
			}
		}
	}
	if !changed {
		return next
	}
	out, err := json.Marshal(cur)
	if err != nil {
		return next
	}
	return out
}

// keepFields copies owner's removed fields from old into cur where cur lacks
// them.
func keepFields(r *Registry, owner string, old, cur map[string]any) bool {
	changed := false
	for name := range r.removed[owner] {
		v, had := old[name]
		if !had {
			continue
		}
		if _, set := cur[name]; set {
			continue
		}
		cur[name] = v
		changed = true
	}
	return changed
}

// keepInBlocks does keepFields for every block of cur that has a block of the
// same _key and type in old.
func keepInBlocks(r *Registry, oldV, curV any) bool {
	oldItems, ok1 := oldV.([]any)
	curItems, ok2 := curV.([]any)
	if !ok1 || !ok2 {
		return false
	}
	byKey := map[string]map[string]any{}
	for _, it := range oldItems {
		if m, ok := it.(map[string]any); ok {
			if k, ok := m["_key"].(string); ok && k != "" {
				byKey[k] = m
			}
		}
	}
	changed := false
	for _, it := range curItems {
		m, ok := it.(map[string]any)
		if !ok {
			continue
		}
		k, _ := m["_key"].(string)
		typ, _ := m["_type"].(string)
		prev, found := byKey[k]
		if k == "" || !found || prev["_type"] != typ {
			continue
		}
		if keepFields(r, typ, prev, m) {
			changed = true
		}
	}
	return changed
}

// keepInComponent does keepFields for a single component field whose value
// is of the same component before and after. A value without _type is of the
// field's component.
func keepInComponent(r *Registry, component string, oldV, curV any) bool {
	prev, ok1 := oldV.(map[string]any)
	m, ok2 := curV.(map[string]any)
	if !ok1 || !ok2 {
		return false
	}
	typeOf := func(o map[string]any) string {
		if t, _ := o["_type"].(string); t != "" {
			return t
		}
		return component
	}
	if typeOf(prev) != typeOf(m) {
		return false
	}
	return keepFields(r, typeOf(m), prev, m)
}
