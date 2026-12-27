package schema

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// An asset field holds one file, or a list of files when it takes several
// (US-R228). The functions here give stored values the shape their field asks
// for now. It is the one place that converts values: a switch of the setting
// uses it on what documents hold, and restoring an old version on what it held.

// AssetFit is what happened to one asset value: where it is in the body, the
// file that stays when the field takes one, and the ones after it that go.
type AssetFit struct {
	Path    string
	Kept    any
	Dropped []any
}

// FitAssets gives the asset values of obj, whose component has fields, the
// shape of their field, and reports whether it changed any. A file becomes a
// list with that file; of a list the first file stays. No file stays no file.
// each, which may be nil, is told of every value it changed. path is where obj
// is in the body. A value that has the shape already is left alone.
func FitAssets(fields []Field, obj map[string]any, path string, each func(AssetFit)) bool {
	changed := false
	for _, f := range fields {
		v := obj[f.Name]
		if v == nil {
			continue
		}
		at := joinPath(path, f.Name)
		switch f.Type {
		case TypeAsset:
			fit, changes := fitAsset(v, f.Multiple)
			if !changes {
				continue
			}
			changed = true
			if fit.Kept == nil {
				delete(obj, f.Name)
				continue
			}
			obj[f.Name] = fit.Kept
			if f.Multiple {
				obj[f.Name] = []any{fit.Kept}
			}
			if each != nil {
				fit.Path = at
				each(fit)
			}
		case TypeArray:
			items, _ := v.([]any)
			for i, el := range items {
				if item, ok := el.(map[string]any); ok && FitAssets(f.Of, item, fmt.Sprintf("%s[%d]", at, i), each) {
					changed = true
				}
			}
		}
	}
	return changed
}

// fitAsset splits a value of the other shape into the first file and the rest.
func fitAsset(v any, multiple bool) (AssetFit, bool) {
	list, isList := v.([]any)
	switch {
	case isList == multiple:
		return AssetFit{}, false
	case multiple:
		list = []any{v}
	}
	var files []any
	for _, file := range list {
		if file != nil && file != "" {
			files = append(files, file)
		}
	}
	if len(files) == 0 {
		return AssetFit{}, true
	}
	return AssetFit{Kept: files[0], Dropped: files[1:]}, true
}

func joinPath(path, name string) string {
	if path == "" {
		return name
	}
	return path + "." + name
}

// VisitObjects calls fn for the root object of a decoded body (isRoot, path "")
// and for every object below it, with its path, such as "sections[2].card".
func VisitObjects(v any, fn func(obj map[string]any, path string, isRoot bool)) {
	var walk func(v any, path string, isRoot bool)
	walk = func(v any, path string, isRoot bool) {
		switch t := v.(type) {
		case map[string]any:
			fn(t, path, isRoot)
			for k, child := range t {
				walk(child, joinPath(path, k), false)
			}
		case []any:
			for i, child := range t {
				walk(child, fmt.Sprintf("%s[%d]", path, i), false)
			}
		}
	}
	walk(v, "", true)
}

// FitAssets gives every asset value in a document's body the shape the project's
// components ask for now, also in a removed field, which can be restored. A body
// that has them already is returned as it is.
func (r *Registry) FitAssets(docType string, body json.RawMessage) (json.RawMessage, error) {
	var root []Field
	nested := map[string][]Field{}
	for _, c := range r.components {
		if c.Kind.IsDocument() && c.Name == docType {
			root = c.Fields
		}
		if c.Kind.IsNestable() {
			nested[c.Name] = c.Fields
		}
	}
	var v any
	if err := json.Unmarshal(body, &v); err != nil {
		return nil, fmt.Errorf("schema: decode body: %w", err)
	}
	changed := false
	VisitObjects(v, func(obj map[string]any, path string, isRoot bool) {
		fields := root
		if !isRoot {
			name, _ := obj["_type"].(string)
			fields = nested[name]
		}
		if FitAssets(fields, obj, path, nil) {
			changed = true
		}
	})
	if !changed {
		return body, nil
	}
	return json.Marshal(v)
}

// Galleries names the asset fields that take several files, removed ones too, as
// one text to compare: two readings of a project's components with the same text
// agree on the shape of every asset value.
func Galleries(cs []Component) string {
	var out []string
	var add func(owner string, fields []Field)
	add = func(owner string, fields []Field) {
		for _, f := range fields {
			if f.Type == TypeAsset && f.Multiple {
				out = append(out, owner+"."+f.Name)
			}
			add(owner+"."+f.Name, f.Of)
		}
	}
	for _, c := range cs {
		add(c.ID.String(), c.Fields)
	}
	sort.Strings(out)
	return strings.Join(out, "\n")
}

// SwitchesAssets reports whether changing the field was into now switches it, or
// an asset field in its items, between one file and several.
func SwitchesAssets(was, now Field) bool {
	if was.Type != now.Type {
		return false
	}
	if was.Type == TypeAsset {
		return was.Multiple != now.Multiple
	}
	for _, a := range was.Of {
		for _, b := range now.Of {
			if a.Name == b.Name && SwitchesAssets(a, b) {
				return true
			}
		}
	}
	return false
}
