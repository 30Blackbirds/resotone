package schema

import "encoding/json"

// A field of type Component always holds exactly one (US-R233). A document from
// before the field was added, or a client that does not know it, has none; the
// functions here make it, with its default values.

// maxFilled bounds how many components are made for one object. Components that hold
// each other in every order would otherwise make more than anyone can store.
const maxFilled = 200

// FillComponents gives every Component field in a decoded body that has no
// value its one component, at any depth, and reports whether it made any. A
// component is not put inside one of its own kind, where it would have no end.
// only, which may be nil, limits it to the fields of some objects; each, which
// may be nil, is told where a component was made and for which field.
func (r *Registry) FillComponents(docType string, body any, only func(obj map[string]any, isRoot bool) bool, each func(path, field string)) bool {
	type place struct {
		obj    map[string]any
		fields []Field
		path   string
		within []string
	}
	// The places are found before anything is made: what is made is complete.
	var places []place
	visitComponents(body, func(obj map[string]any, path string, isRoot bool, within []string) {
		if only != nil && !only(obj, isRoot) {
			return
		}
		if fields := activeFields(r.fieldsOf(docType, obj, isRoot)); len(fields) > 0 {
			places = append(places, place{obj, fields, path, within})
		}
	})
	made := false
	for _, p := range places {
		f := filler{r: r, left: maxFilled}
		for _, name := range f.fields(p.fields, p.obj, p.within) {
			made = true
			if each != nil {
				each(joinPath(p.path, name), name)
			}
		}
	}
	return made
}

type filler struct {
	r    *Registry
	left int
}

// fields makes the components that obj lacks, and names their fields.
func (f *filler) fields(fields []Field, obj map[string]any, within []string) []string {
	var made []string
	for _, field := range fields {
		if field.Type != TypeComponent || obj[field.Name] != nil || containsString(within, field.Component) {
			continue
		}
		if c := f.component(field.Component, within); c != nil {
			obj[field.Name] = c
			made = append(made, field.Name)
		}
	}
	return made
}

// component is a new one with its defaults, and the components it holds in turn.
func (f *filler) component(name string, within []string) map[string]any {
	def, ok := f.r.Block(name)
	if !ok || f.left == 0 {
		return nil
	}
	f.left--
	obj := map[string]any{"_type": name}
	for _, field := range def.Fields {
		var v any
		if len(field.Default) > 0 && json.Unmarshal(field.Default, &v) == nil && v != nil {
			obj[field.Name] = v
		}
	}
	f.fields(def.Fields, obj, append(within[:len(within):len(within)], name))
	return obj
}

// MissingIn lists the rules that a new component of the field breaks as it is
// made: what an editor has to fill in before its document can be published.
func (r *Registry) MissingIn(f Field, mainLanguage string) []Problem {
	made := (&filler{r: r, left: maxFilled}).component(f.Component, nil)
	if made == nil {
		return nil
	}
	return Blocking(CheckValue(r, f, made, RuleOptions{DefaultLocale: mainLanguage}))
}
