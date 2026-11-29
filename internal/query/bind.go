package query

import (
	"fmt"
	"strings"
	"time"

	"github.com/30blackbirds/resotone/internal/schema"
)

// kind is how a leaf value is read and compared.
type kind int

const (
	kString   kind = iota // string, text, url, enum
	kNumber               // number
	kBool                 // boolean
	kDate                 // YYYY-MM-DD, compared as text
	kDateTime             // RFC 3339, compared as an instant
	kRef                  // a reference or asset: the id, compared as text
	kOther                // richtext, blocks, arrays of objects: only `defined`
)

type stepKind int

const (
	stLeaf  stepKind = iota
	stArray          // descend into the objects of an array field
	stRef            // descend into the published document a reference names
)

// Meta fields every document has, readable at the top of a path or through a
// reference. A schema field of the same name would win; none declares one.
var metaKinds = map[string]kind{
	"id": kString, "slug": kString, "title": kString,
	"publishedAt": kDateTime, "updatedAt": kDateTime, "createdAt": kDateTime,
}

var metaColumns = map[string]string{
	"id": "id::text", "slug": "slug", "title": "title",
	"publishedAt": "published_at", "updatedAt": "updated_at", "createdAt": "created_at",
}

type step struct {
	kind    stepKind
	name    string
	meta    bool         // a document column, not a body field
	field   schema.Field // the schema field (zero for meta)
	refType string       // stRef: the type the reference names
	leaf    kind         // stLeaf: how the value compares
	scalars bool         // stLeaf: an array of strings; any element may match
}

type bnode interface{ bnode() }

type (
	bAnd  struct{ items []bnode }
	bOr   struct{ items []bnode }
	bNot  struct{ x bnode }
	bPred struct {
		steps []step
		op    string
		neg   bool
		vals  []any // string, float64, bool or time.Time, by the leaf kind
	}
)

func (bAnd) bnode()  {}
func (bOr) bnode()   {}
func (bNot) bnode()  {}
func (bPred) bnode() {}

// Filter is a filter bound to a content type: every field resolved against the
// schema, every value checked against the field's kind.
type Filter struct{ root bnode }

// Bind resolves e against the fields of content type typ. A field the schema
// does not declare, an operator the field's kind does not take, or a value of
// the wrong kind is an *Error.
func Bind(reg *schema.Registry, typ string, e Expr) (*Filter, error) {
	if reg == nil {
		return nil, errf("filter: no schema is loaded, so field names cannot be checked")
	}
	if _, ok := reg.DocType(typ); !ok {
		return nil, errf("filter: %q is not a content type", typ)
	}
	n, err := bindNode(reg, typ, e)
	if err != nil {
		return nil, err
	}
	return &Filter{root: n}, nil
}

func bindNode(reg *schema.Registry, typ string, e Expr) (bnode, error) {
	switch x := e.(type) {
	case andExpr:
		items, err := bindAll(reg, typ, x.items)
		return bAnd{items}, err
	case orExpr:
		items, err := bindAll(reg, typ, x.items)
		return bOr{items}, err
	case notExpr:
		n, err := bindNode(reg, typ, x.x)
		return bNot{n}, err
	case cmpExpr:
		return bindCmp(reg, typ, x)
	}
	return nil, errf("filter: unsupported expression")
}

func bindAll(reg *schema.Registry, typ string, in []Expr) ([]bnode, error) {
	out := make([]bnode, 0, len(in))
	for _, e := range in {
		n, err := bindNode(reg, typ, e)
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, nil
}

func bindCmp(reg *schema.Registry, typ string, c cmpExpr) (bnode, error) {
	steps, err := resolvePath(reg, typ, c.path)
	if err != nil {
		return nil, err
	}
	leaf := steps[len(steps)-1]
	name := strings.Join(c.path, ".")
	if !opAllowed(leaf.leaf, c.op) {
		return nil, errf("filter: %s does not take %s (a %s field)", name, c.op, kindName(leaf.leaf))
	}
	p := bPred{steps: steps, op: c.op, neg: c.neg}
	for _, v := range c.vals {
		tv, err := typedValue(leaf, name, v)
		if err != nil {
			return nil, err
		}
		p.vals = append(p.vals, tv)
	}
	return p, nil
}

func kindName(k kind) string {
	return [...]string{"text", "number", "boolean", "date", "datetime", "reference", "structured"}[k]
}

func opAllowed(k kind, op string) bool {
	switch op {
	case "defined":
		return true
	case "==", "in":
		return k != kOther
	case "<", "<=", ">", ">=":
		return k == kString || k == kNumber || k == kDate || k == kDateTime
	case "prefix":
		return k == kString || k == kDate
	case "contains":
		return k == kString
	}
	return false
}

// typedValue checks literal v against the leaf it is compared with and returns
// it in the Go type the SQL parameter and the in-memory comparison use.
func typedValue(leaf step, name string, v literal) (any, error) {
	want := func(what string) error {
		return errf("filter: %s is a %s field, but %s is not %s", name, kindName(leaf.leaf), v, what)
	}
	switch leaf.leaf {
	case kNumber:
		if v.kind != litNumber {
			return nil, want("a number")
		}
		return v.num, nil
	case kBool:
		if v.kind != litBool {
			return nil, want("true or false")
		}
		return v.b, nil
	}
	if v.kind != litString {
		return nil, want("a quoted string")
	}
	switch leaf.leaf {
	case kDate:
		if _, err := time.Parse(time.DateOnly, v.str); err != nil && !isPartialDate(v.str) {
			return nil, errf("filter: %s is a date, but %s is not YYYY-MM-DD", name, v)
		}
	case kDateTime:
		t, err := parseInstant(v.str)
		if err != nil {
			return nil, errf("filter: %s is a datetime, but %s is not RFC 3339 or YYYY-MM-DD", name, v)
		}
		return t, nil
	case kString:
		if leaf.field.Type == schema.TypeEnum && len(leaf.field.Options) > 0 && !contains(leaf.field.Options, v.str) {
			return nil, errf("filter: %s is one of %s, not %s", name, strings.Join(leaf.field.Options, ", "), v)
		}
	}
	if leaf.meta && leaf.name == "id" {
		return strings.ToLower(v.str), nil
	}
	return v.str, nil
}

// isPartialDate allows a date prefix such as 2026 or 2026-03, which a prefix
// condition on a date is for; a full comparison still needs a whole date.
func isPartialDate(s string) bool {
	if len(s) != 4 && len(s) != 7 {
		return false
	}
	for i, c := range s {
		if i == 4 && c == '-' && len(s) == 7 {
			continue
		}
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// parseInstant reads an RFC 3339 timestamp or a bare date (midnight UTC).
func parseInstant(s string) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, nil
	}
	return time.Parse(time.DateOnly, s)
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// resolvePath looks every segment of path up in the schema. A path may pass
// through array fields (any element) and references (the published document
// they name), and ends at a leaf.
func resolvePath(reg *schema.Registry, typ string, path []string) ([]step, error) {
	dt, _ := reg.DocType(typ)
	fields, owner, doc := dt.Fields, fmt.Sprintf("type %q", typ), true
	var steps []step
	hops := 0
	for i, seg := range path {
		last := i == len(path)-1
		f, ok := findField(fields, seg)
		if !ok {
			if k, isMeta := metaKinds[seg]; isMeta && doc {
				if !last {
					return nil, errf("filter: %s is a document property and has no fields below it", seg)
				}
				return append(steps, step{kind: stLeaf, name: seg, meta: true, leaf: k}), nil
			}
			return nil, errf("filter: unknown field %q on %s", seg, owner)
		}
		if last {
			return append(steps, leafStep(f)), nil
		}
		hops++
		if hops > MaxPathHops {
			return nil, errf("filter: %s passes through more than %d arrays or references", strings.Join(path, "."), MaxPathHops)
		}
		switch {
		case f.Type == schema.TypeReference:
			target, ok := reg.DocType(f.Ref)
			if !ok {
				return nil, errf("filter: %s references %q, which is not a content type", seg, f.Ref)
			}
			steps = append(steps, step{kind: stRef, name: seg, field: f, refType: f.Ref})
			fields, owner, doc = target.Fields, fmt.Sprintf("type %q (the target of %s)", f.Ref, seg), true
		case f.Type == schema.TypeArray && f.Items == "":
			steps = append(steps, step{kind: stArray, name: seg, field: f})
			fields, owner, doc = f.Of, fmt.Sprintf("the items of %s", seg), false
		default:
			return nil, errf("filter: %s is a %s field and has no fields below it", seg, f.Type)
		}
	}
	return nil, errf("filter: empty field name")
}

func findField(fields []schema.Field, name string) (schema.Field, bool) {
	for _, f := range fields {
		if f.Name == name {
			return f, true
		}
	}
	return schema.Field{}, false
}

func leafStep(f schema.Field) step {
	s := step{kind: stLeaf, name: f.Name, field: f}
	switch f.Type {
	case schema.TypeString, schema.TypeText, schema.TypeURL, schema.TypeEnum:
		s.leaf = kString
	case schema.TypeNumber:
		s.leaf = kNumber
	case schema.TypeBoolean:
		s.leaf = kBool
	case schema.TypeDate:
		s.leaf = kDate
	case schema.TypeDateTime:
		s.leaf = kDateTime
	case schema.TypeReference, schema.TypeAsset:
		s.leaf = kRef
	case schema.TypeArray:
		if f.Items == schema.TypeString {
			s.leaf, s.scalars = kString, true
		} else {
			s.leaf = kOther
		}
	default: // richtext, blocks
		s.leaf = kOther
	}
	return s
}
