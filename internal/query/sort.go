package query

import (
	"fmt"
	"strings"

	"github.com/30blackbirds/resotone/internal/schema"
)

// sortTerm is one parsed `sort=` entry.
type sortTerm struct {
	name       string
	desc       bool
	nullsFirst bool
}

// SortTerms is a parsed, unbound `sort=` value.
type SortTerms []sortTerm

// ParseSort reads `sort=`: comma-separated fields, each optionally prefixed with
// - for descending and suffixed with :nullsfirst or :nullslast. Without a
// suffix a missing value sorts last, whichever way the field is ordered.
func ParseSort(s string) (SortTerms, error) {
	if len(s) > MaxSortBytes {
		return nil, errf("sort: longer than %d bytes", MaxSortBytes)
	}
	var out SortTerms
	seen := map[string]bool{}
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		t := sortTerm{}
		if strings.HasPrefix(part, "-") {
			t.desc, part = true, part[1:]
		}
		name, mod, hasMod := strings.Cut(part, ":")
		switch {
		case !hasMod:
		case strings.EqualFold(mod, "nullsfirst"):
			t.nullsFirst = true
		case strings.EqualFold(mod, "nullslast"):
		default:
			return nil, errf("sort: %q is not :nullsfirst or :nullslast", mod)
		}
		if name == "" || strings.ContainsAny(name, ". ") || !isWordStart(name[0]) {
			return nil, errf("sort: %q is not a field name (sort is by one top-level field)", name)
		}
		if seen[name] {
			return nil, errf("sort: %s appears twice", name)
		}
		seen[name] = true
		t.name = name
		out = append(out, t)
	}
	if len(out) > MaxSortKeys {
		return nil, errf("sort: at most %d fields", MaxSortKeys)
	}
	return out, nil
}

// Sort is a sort bound to a content type. Documents with the same keys are
// ordered by id, so a page boundary never moves between requests.
type Sort struct{ keys []sortKey }

type sortKey struct {
	step       step
	desc       bool
	nullsFirst bool
}

// BindSort resolves terms against the top-level fields of typ. Only a field
// with one comparable value can be sorted: not a list, a reference or rich text.
func BindSort(reg *schema.Registry, typ string, terms SortTerms) (*Sort, error) {
	if reg == nil {
		return nil, errf("sort: no schema is loaded, so field names cannot be checked")
	}
	if _, ok := reg.DocType(typ); !ok {
		return nil, errf("sort: %q is not a content type", typ)
	}
	s := &Sort{}
	for _, t := range terms {
		steps, err := resolvePath(reg, typ, []string{t.name})
		if err != nil {
			return nil, errf("%s", strings.Replace(err.Error(), "filter:", "sort:", 1))
		}
		st := steps[0]
		switch st.leaf {
		case kString, kNumber, kBool, kDate, kDateTime:
		default:
			return nil, errf("sort: %s is a %s field, which cannot be sorted", t.name, kindName(st.leaf))
		}
		if st.scalars {
			return nil, errf("sort: %s is a list, which cannot be sorted", t.name)
		}
		s.keys = append(s.keys, sortKey{step: st, desc: t.desc, nullsFirst: t.nullsFirst})
	}
	return s, nil
}

// SQL is the body of an ORDER BY clause over the documents table aliased
// DocAlias, ending with the id.
func (s *Sort) SQL(b *Builder, loc Locale) string {
	g := &sqlGen{b: b, loc: loc}
	var parts []string
	for _, k := range s.keys {
		dir, nulls := "asc", "last"
		if k.desc {
			dir = "desc"
		}
		if k.nullsFirst {
			nulls = "first"
		}
		x := g.valueExpr(k.step, src{body: DocAlias + ".body", alias: DocAlias})
		parts = append(parts, fmt.Sprintf("%s %s nulls %s", x, dir, nulls))
	}
	parts = append(parts, DocAlias+".id asc")
	return strings.Join(parts, ", ")
}

// Less orders two documents the way SQL does.
func (s *Sort) Less(a, b Doc, e Env) bool {
	for _, k := range s.keys {
		av, aok := e.value(k.step, gsrc{doc: &a, body: a.Body})
		bv, bok := e.value(k.step, gsrc{doc: &b, body: b.Body})
		switch {
		case !aok && !bok:
			continue
		case !aok:
			return k.nullsFirst
		case !bok:
			return !k.nullsFirst
		}
		c := cmpVals(av, bv)
		if c == 0 {
			continue
		}
		if k.desc {
			return c > 0
		}
		return c < 0
	}
	return a.ID < b.ID
}
