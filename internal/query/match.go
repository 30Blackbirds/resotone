package query

import (
	"strings"
	"time"
)

// Doc is a document as the in-memory evaluator sees it: the columns the filter
// can name, and the decoded body.
type Doc struct {
	ID, Slug, Title                   string
	PublishedAt, UpdatedAt, CreatedAt *time.Time
	Body                              map[string]any
}

// Env is what evaluation needs besides the document: the locale, and a way to
// read the published document a reference names. Lookup returns only a document
// that is published, not deleted, of the given type and in the same tenant.
type Env struct {
	Loc    Locale
	Lookup func(typ, id string) (Doc, bool)
}

type gsrc struct {
	doc  *Doc // nil inside an array item
	body map[string]any
}

// Match reports whether d passes the filter. It follows the same rules as the
// SQL the filter compiles to; the two are compared by the same test cases.
func (f *Filter) Match(d Doc, e Env) bool {
	return e.node(f.root, gsrc{doc: &d, body: d.Body})
}

func (e Env) node(n bnode, s gsrc) bool {
	switch x := n.(type) {
	case bAnd:
		for _, it := range x.items {
			if !e.node(it, s) {
				return false
			}
		}
		return true
	case bOr:
		for _, it := range x.items {
			if e.node(it, s) {
				return true
			}
		}
		return false
	case bNot:
		return !e.node(x.x, s)
	case bPred:
		return e.walk(x, 0, s) != x.neg
	}
	return false
}

func (e Env) walk(p bPred, i int, s gsrc) bool {
	st := p.steps[i]
	switch st.kind {
	case stArray:
		arr, _ := s.body[st.name].([]any)
		for _, el := range arr {
			if m, ok := el.(map[string]any); ok && e.walk(p, i+1, gsrc{body: m}) {
				return true
			}
		}
		return false
	case stRef:
		id, ok := s.body[st.name].(string)
		if !ok || e.Lookup == nil {
			return false
		}
		d, found := e.Lookup(st.refType, id)
		return found && e.walk(p, i+1, gsrc{doc: &d, body: d.Body})
	}
	return e.leaf(p, st, s)
}

func (e Env) leaf(p bPred, st step, s gsrc) bool {
	if p.op == "defined" {
		return e.defined(st, s)
	}
	if st.scalars {
		arr, _ := s.body[st.name].([]any)
		for _, el := range arr {
			if str, ok := el.(string); ok && compareVals(p, str) {
				return true
			}
		}
		return false
	}
	v, ok := e.value(st, s)
	return ok && compareVals(p, v)
}

func (e Env) defined(st step, s gsrc) bool {
	switch {
	case st.meta:
		_, ok := e.value(st, s)
		return ok
	case st.scalars || st.field.Type == "array" || st.field.Type == "blocks":
		arr, _ := s.body[st.name].([]any)
		return len(arr) > 0
	case st.leaf == kOther:
		raw := s.body[st.name]
		if isI18n(st) {
			m, _ := raw.(map[string]any)
			raw = m[e.Loc.Want]
			if raw == nil {
				raw = m[e.Loc.Default]
			}
		}
		return raw != nil
	}
	_, ok := e.value(st, s)
	return ok
}

// value reads the leaf as a Go value of its kind; ok is false when the field is
// missing or holds another JSON type, which is where SQL reads null.
func (e Env) value(st step, s gsrc) (any, bool) {
	if st.meta {
		d := s.doc
		switch st.name {
		case "id":
			return d.ID, true
		case "slug":
			return d.Slug, true
		case "title":
			return d.Title, true
		case "publishedAt":
			return timeVal(d.PublishedAt)
		case "updatedAt":
			return timeVal(d.UpdatedAt)
		case "createdAt":
			return timeVal(d.CreatedAt)
		}
		return nil, false
	}
	raw := s.body[st.name]
	if isI18n(st) {
		m, _ := raw.(map[string]any)
		raw = m[e.Loc.Want]
		if raw == nil {
			raw = m[e.Loc.Default]
		}
	}
	switch st.leaf {
	case kNumber:
		n, ok := raw.(float64)
		return n, ok
	case kBool:
		b, ok := raw.(bool)
		return b, ok
	case kDateTime:
		str, ok := raw.(string)
		if !ok {
			return nil, false
		}
		t, err := time.Parse(time.RFC3339, str)
		return t, err == nil
	}
	str, ok := raw.(string)
	return str, ok
}

func timeVal(t *time.Time) (any, bool) {
	if t == nil {
		return nil, false
	}
	return *t, true
}

func compareVals(p bPred, got any) bool {
	switch p.op {
	case "==":
		return cmpVals(got, p.vals[0]) == 0
	case "in":
		for _, v := range p.vals {
			if cmpVals(got, v) == 0 {
				return true
			}
		}
		return false
	case "prefix":
		return strings.HasPrefix(got.(string), p.vals[0].(string))
	case "contains":
		return strings.Contains(got.(string), p.vals[0].(string))
	}
	c := cmpVals(got, p.vals[0])
	switch p.op {
	case "<":
		return c < 0
	case "<=":
		return c <= 0
	case ">":
		return c > 0
	case ">=":
		return c >= 0
	}
	return false
}

// cmpVals orders two values of the same kind. Booleans have no order beyond
// equal, and compare false < true for sorting.
func cmpVals(a, b any) int {
	switch x := a.(type) {
	case string:
		return strings.Compare(x, b.(string))
	case float64:
		y := b.(float64)
		switch {
		case x < y:
			return -1
		case x > y:
			return 1
		}
	case bool:
		y := b.(bool)
		switch {
		case x == y:
			return 0
		case !x:
			return -1
		}
		return 1
	case time.Time:
		y := b.(time.Time)
		switch {
		case x.Before(y):
			return -1
		case x.After(y):
			return 1
		}
	}
	return 0
}
