package query

import (
	"fmt"
	"strings"
	"time"
)

// Builder collects the bound parameters of one statement. Every value and every
// field name a request supplies enters the statement through param.
type Builder struct{ args []any }

// NewBuilder continues the numbering of args already bound by the caller.
func NewBuilder(args []any) *Builder { return &Builder{args: args} }

// Args returns every parameter bound so far, in $n order.
func (b *Builder) Args() []any { return b.args }

func (b *Builder) param(v any) string {
	b.args = append(b.args, v)
	return fmt.Sprintf("$%d", len(b.args))
}

// Locale is the language the request reads i18n fields in: the requested one,
// then the default.
type Locale struct{ Want, Default string }

// DocAlias is the table alias of the document being listed. Its tenant column
// is repeated in every reference subquery next to row-level security.
const DocAlias = "d"

type sqlGen struct {
	b      *Builder
	loc    Locale
	nalias int
}

// src is where a path step reads from: a jsonb expression, and for a whole
// document the table alias that holds its columns.
type src struct {
	body  string
	alias string // "" inside an array item
}

// SQL compiles f to a boolean SQL expression over the documents table aliased
// DocAlias. Parameters are added to b.
func (f *Filter) SQL(b *Builder, loc Locale) string {
	g := &sqlGen{b: b, loc: loc}
	return g.node(f.root, src{body: DocAlias + ".body", alias: DocAlias})
}

func (g *sqlGen) node(n bnode, s src) string {
	switch x := n.(type) {
	case bAnd:
		return g.join(x.items, " and ", s)
	case bOr:
		return g.join(x.items, " or ", s)
	case bNot:
		return "not (" + g.node(x.x, s) + ")"
	case bPred:
		out := g.walk(x, 0, s)
		if x.neg {
			return "not (" + out + ")"
		}
		return out
	}
	return "false"
}

func (g *sqlGen) join(items []bnode, sep string, s src) string {
	parts := make([]string, len(items))
	for i, it := range items {
		parts[i] = g.node(it, s)
	}
	return "(" + strings.Join(parts, sep) + ")"
}

// walk compiles the steps of p from i on. Every result is a non-null boolean,
// so that a negation of it is true where the field is missing.
func (g *sqlGen) walk(p bPred, i int, s src) string {
	st := p.steps[i]
	switch st.kind {
	case stArray:
		g.nalias++
		e := fmt.Sprintf("e%d", g.nalias)
		arr := fmt.Sprintf("(%s -> %s::text)", s.body, g.b.param(st.name))
		return fmt.Sprintf("exists (select 1 from jsonb_array_elements(case when jsonb_typeof(%s) = 'array' then %s else '[]'::jsonb end) as %s(v) where %s)",
			arr, arr, e, g.walk(p, i+1, src{body: e + ".v"}))
	case stRef:
		g.nalias++
		r := fmt.Sprintf("r%d", g.nalias)
		id := fmt.Sprintf("(%s ->> %s::text)", s.body, g.b.param(st.name))
		// The id is read from stored JSON that predates validation, so it is
		// cast only when it has the shape of a uuid. Only a published,
		// not-deleted document of the declared type in the same tenant matches.
		return fmt.Sprintf("exists (select 1 from resonans_app.documents %[1]s where %[1]s.id = (case when %[2]s ~ '^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$' then %[2]s::uuid end)"+
			" and %[1]s.tenant_id = %[3]s.tenant_id and %[1]s.dataset = 'production' and %[1]s.type = %[4]s::text"+
			" and %[1]s.status = 'published' and %[1]s.deleted_at is null and %[5]s)",
			r, id, DocAlias, g.b.param(st.refType), g.walk(p, i+1, src{body: r + ".body", alias: r}))
	}
	return g.leaf(p, st, s)
}

func isI18n(st step) bool { return st.field.I18n && !st.meta }

// valueExpr reads the leaf's value as one SQL value of its kind: null when the
// field is missing or holds another JSON type.
func (g *sqlGen) valueExpr(st step, s src) string {
	if st.meta {
		return s.alias + "." + metaColumns[st.name]
	}
	key := g.b.param(st.name) + "::text"
	switch st.leaf {
	case kNumber:
		return fmt.Sprintf("(case when jsonb_typeof(%[1]s -> %[2]s) = 'number' then (%[1]s ->> %[2]s)::numeric end)", s.body, key)
	case kBool:
		return fmt.Sprintf("(case when jsonb_typeof(%[1]s -> %[2]s) = 'boolean' then (%[1]s ->> %[2]s)::boolean end)", s.body, key)
	case kDateTime:
		return fmt.Sprintf("(case when (%[1]s ->> %[2]s) ~ '^[0-9]{4}-[0-9]{2}-[0-9]{2}T' then (%[1]s ->> %[2]s)::timestamptz end)", s.body, key)
	}
	if isI18n(st) {
		return fmt.Sprintf("coalesce(%[1]s -> %[2]s ->> %[3]s::text, %[1]s -> %[2]s ->> %[4]s::text)",
			s.body, key, g.b.param(g.loc.Want), g.b.param(g.loc.Default))
	}
	return fmt.Sprintf("(%s ->> %s)", s.body, key)
}

func (g *sqlGen) leaf(p bPred, st step, s src) string {
	if p.op == "defined" {
		return g.defined(st, s)
	}
	if st.scalars {
		g.nalias++
		t := fmt.Sprintf("t%d", g.nalias)
		arr := fmt.Sprintf("(%s -> %s::text)", s.body, g.b.param(st.name))
		return fmt.Sprintf("exists (select 1 from jsonb_array_elements_text(case when jsonb_typeof(%s) = 'array' then %s else '[]'::jsonb end) as %s(x) where %s)",
			arr, arr, t, "coalesce("+g.compare(p, st, t+".x")+", false)")
	}
	return "coalesce(" + g.compare(p, st, g.valueExpr(st, s)) + ", false)"
}

// defined is true when the field holds a value: for a list or blocks at least
// one element, for anything else a JSON value that is not null.
func (g *sqlGen) defined(st step, s src) string {
	switch {
	case st.meta:
		return s.alias + "." + metaColumns[st.name] + " is not null"
	case st.scalars || st.field.Type == "array" || st.field.Type == "blocks":
		x := fmt.Sprintf("(%s -> %s::text)", s.body, g.b.param(st.name))
		return fmt.Sprintf("(case when jsonb_typeof(%[1]s) = 'array' then jsonb_array_length(%[1]s) > 0 else false end)", x)
	case st.leaf == kOther && isI18n(st):
		x := fmt.Sprintf("coalesce(%[1]s -> %[2]s -> %[3]s::text, %[1]s -> %[2]s -> %[4]s::text)",
			s.body, g.b.param(st.name)+"::text", g.b.param(g.loc.Want), g.b.param(g.loc.Default))
		return fmt.Sprintf("(coalesce(jsonb_typeof(%s) <> 'null', false))", x)
	case st.leaf == kOther:
		x := fmt.Sprintf("(%s -> %s::text)", s.body, g.b.param(st.name))
		return fmt.Sprintf("(coalesce(jsonb_typeof(%s) <> 'null', false))", x)
	}
	return "(" + g.valueExpr(st, s) + " is not null)"
}

// compare is the SQL for `x op vals`, where x is a value of the leaf's kind. It
// may be null, and the caller coalesces it.
func (g *sqlGen) compare(p bPred, st step, x string) string {
	cast := sqlCast(st)
	switch p.op {
	case "==":
		return x + " = " + g.val(p.vals[0], cast)
	case "in":
		parts := make([]string, len(p.vals))
		for i, v := range p.vals {
			parts[i] = x + " = " + g.val(v, cast)
		}
		return "(" + strings.Join(parts, " or ") + ")"
	case "prefix":
		return "starts_with(" + x + ", " + g.val(p.vals[0], "text") + ")"
	case "contains":
		return "strpos(" + x + ", " + g.val(p.vals[0], "text") + ") > 0"
	}
	return x + " " + p.op + " " + g.val(p.vals[0], cast)
}

func (g *sqlGen) val(v any, cast string) string {
	if t, ok := v.(time.Time); ok {
		v = t.UTC()
	}
	return g.b.param(v) + "::" + cast
}

func sqlCast(st step) string {
	switch st.leaf {
	case kNumber:
		return "numeric"
	case kBool:
		return "boolean"
	case kDateTime:
		return "timestamptz"
	}
	return "text"
}
