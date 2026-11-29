// Package query is the filter and sort language of the delivery list.
//
// A request carries `filter=` (a boolean expression over document fields) and
// `sort=` (a list of fields). Each is parsed (parse.go), then bound to a content
// type (bind.go): every field name is looked up in the schema registry, so a name
// the schema does not declare is an error and never reaches a query. A bound
// filter compiles to parameterised SQL (sql.go) for Postgres and evaluates in Go
// (match.go) for the in-memory store; both follow the same rules, which
// docs/api/README.md states.
//
// Nothing here concatenates a caller's value into SQL: field names and literals
// are bound parameters, and the only text in a query is fixed by this package.
package query

import (
	"fmt"
	"strconv"
	"strings"
)

// Limits on what a request may ask for. They bound the SQL a caller can make
// the database run: a filter is a tree of subqueries, so its size is its cost.
const (
	MaxFilterBytes = 2048
	MaxPredicates  = 25
	MaxDepth       = 6
	MaxInValues    = 50
	MaxPathHops    = 3 // array or reference steps in one path
	MaxSortKeys    = 4
	MaxSortBytes   = 256
)

// Error is a problem with the caller's query text. The delivery API answers it
// with 400 and Msg, which never contains more than the caller sent.
type Error struct{ Msg string }

func (e *Error) Error() string { return e.Msg }

func errf(format string, a ...any) error { return &Error{Msg: fmt.Sprintf(format, a...)} }

// litKind is the kind of a literal in a filter.
type litKind int

const (
	litString litKind = iota
	litNumber
	litBool
	litNull
)

type literal struct {
	kind litKind
	str  string
	num  float64
	b    bool
}

func (l literal) String() string {
	switch l.kind {
	case litString:
		return strconv.Quote(l.str)
	case litNumber:
		return strconv.FormatFloat(l.num, 'g', -1, 64)
	case litBool:
		return strconv.FormatBool(l.b)
	}
	return "null"
}

// Expr is a parsed, unbound filter expression.
type Expr interface{ expr() }

type (
	andExpr struct{ items []Expr }
	orExpr  struct{ items []Expr }
	notExpr struct{ x Expr }
	// cmpExpr is one condition. op is one of == < <= > >= in prefix contains
	// defined; neg negates it (`!=`, `not in`, `not defined`, ...).
	cmpExpr struct {
		path []string
		op   string
		neg  bool
		vals []literal
	}
)

func (andExpr) expr() {}
func (orExpr) expr()  {}
func (notExpr) expr() {}
func (cmpExpr) expr() {}

type tokKind int

const (
	tEOF tokKind = iota
	tWord
	tString
	tNumber
	tOp // == != < <= > >=
	tLParen
	tRParen
	tLBracket
	tRBracket
	tComma
)

type token struct {
	kind tokKind
	text string
	num  float64
	pos  int
}

func (t token) describe() string {
	switch t.kind {
	case tEOF:
		return "end of filter"
	case tString:
		return "a string"
	case tNumber:
		return "a number"
	}
	return fmt.Sprintf("%q", t.text)
}

func isWordStart(c byte) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func isWordByte(c byte) bool { return isWordStart(c) || (c >= '0' && c <= '9') }

func lex(s string) ([]token, error) {
	var toks []token
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			i++
		case c == '(':
			toks = append(toks, token{kind: tLParen, text: "(", pos: i})
			i++
		case c == ')':
			toks = append(toks, token{kind: tRParen, text: ")", pos: i})
			i++
		case c == '[':
			toks = append(toks, token{kind: tLBracket, text: "[", pos: i})
			i++
		case c == ']':
			toks = append(toks, token{kind: tRBracket, text: "]", pos: i})
			i++
		case c == ',':
			toks = append(toks, token{kind: tComma, text: ",", pos: i})
			i++
		case c == '=' || c == '!' || c == '<' || c == '>':
			op := string(c)
			if i+1 < len(s) && s[i+1] == '=' {
				op += "="
			}
			if op == "=" || op == "!" {
				return nil, errf("filter: unexpected %q at %d (use == for equals, != for not equals)", op, i)
			}
			toks = append(toks, token{kind: tOp, text: op, pos: i})
			i += len(op)
		case c == '"' || c == '\'':
			str, next, err := lexString(s, i)
			if err != nil {
				return nil, err
			}
			toks = append(toks, token{kind: tString, text: str, pos: i})
			i = next
		case c == '-' || (c >= '0' && c <= '9'):
			j := i + 1
			for j < len(s) && ((s[j] >= '0' && s[j] <= '9') || s[j] == '.') {
				j++
			}
			n, err := strconv.ParseFloat(s[i:j], 64)
			if err != nil {
				return nil, errf("filter: %q at %d is not a number", s[i:j], i)
			}
			toks = append(toks, token{kind: tNumber, text: s[i:j], num: n, pos: i})
			i = j
		case isWordStart(c):
			j := i + 1
			for j < len(s) && (isWordByte(s[j]) || (s[j] == '.' && j+1 < len(s) && isWordStart(s[j+1]))) {
				j++
			}
			toks = append(toks, token{kind: tWord, text: s[i:j], pos: i})
			i = j
		default:
			return nil, errf("filter: unexpected character %q at %d", string(c), i)
		}
	}
	toks = append(toks, token{kind: tEOF, pos: len(s)})
	return toks, nil
}

// lexString reads a quoted string starting at s[i]. Inside it a backslash makes
// the next character literal, which is how a quote or a backslash is written.
func lexString(s string, i int) (string, int, error) {
	quote := s[i]
	var b strings.Builder
	for j := i + 1; j < len(s); j++ {
		switch s[j] {
		case '\\':
			j++
			if j >= len(s) {
				return "", 0, errf("filter: unterminated string at %d", i)
			}
			b.WriteByte(s[j])
		case quote:
			return b.String(), j + 1, nil
		default:
			b.WriteByte(s[j])
		}
	}
	return "", 0, errf("filter: unterminated string at %d", i)
}

type parser struct {
	toks  []token
	i     int
	preds int
}

func (p *parser) peek() token { return p.toks[p.i] }
func (p *parser) next() token {
	t := p.toks[p.i]
	if t.kind != tEOF {
		p.i++
	}
	return t
}

func (p *parser) word(w string) bool {
	t := p.peek()
	return t.kind == tWord && strings.EqualFold(t.text, w)
}

// Parse reads a filter expression. The grammar:
//
//	expr  = and { "or" and }
//	and   = unary { "and" unary }
//	unary = "not" unary | "(" expr ")" | cond
//	cond  = path ( op literal | ["not"] "in" list | ["not"] "prefix" string
//	             | ["not"] "contains" literal | ["not"] "defined" )
//	op    = "==" | "!=" | "<" | "<=" | ">" | ">="
func Parse(src string) (Expr, error) {
	if len(src) > MaxFilterBytes {
		return nil, errf("filter: longer than %d bytes", MaxFilterBytes)
	}
	toks, err := lex(src)
	if err != nil {
		return nil, err
	}
	p := &parser{toks: toks}
	e, err := p.parseOr(1)
	if err != nil {
		return nil, err
	}
	if t := p.peek(); t.kind != tEOF {
		return nil, errf("filter: unexpected %s at %d", t.describe(), t.pos)
	}
	return e, nil
}

func (p *parser) parseOr(depth int) (Expr, error) {
	if depth > MaxDepth {
		return nil, errf("filter: nested more than %d levels", MaxDepth)
	}
	first, err := p.parseAnd(depth)
	if err != nil {
		return nil, err
	}
	items := []Expr{first}
	for p.word("or") {
		p.next()
		x, err := p.parseAnd(depth)
		if err != nil {
			return nil, err
		}
		items = append(items, x)
	}
	if len(items) == 1 {
		return first, nil
	}
	return orExpr{items}, nil
}

func (p *parser) parseAnd(depth int) (Expr, error) {
	first, err := p.parseUnary(depth)
	if err != nil {
		return nil, err
	}
	items := []Expr{first}
	for p.word("and") {
		p.next()
		x, err := p.parseUnary(depth)
		if err != nil {
			return nil, err
		}
		items = append(items, x)
	}
	if len(items) == 1 {
		return first, nil
	}
	return andExpr{items}, nil
}

func (p *parser) parseUnary(depth int) (Expr, error) {
	if depth > MaxDepth {
		return nil, errf("filter: nested more than %d levels", MaxDepth)
	}
	t := p.peek()
	switch {
	case p.word("not"):
		p.next()
		x, err := p.parseUnary(depth + 1)
		if err != nil {
			return nil, err
		}
		return notExpr{x}, nil
	case t.kind == tLParen:
		p.next()
		x, err := p.parseOr(depth + 1)
		if err != nil {
			return nil, err
		}
		if c := p.next(); c.kind != tRParen {
			return nil, errf("filter: expected ) at %d, found %s", c.pos, c.describe())
		}
		return x, nil
	case t.kind == tWord:
		return p.parseCond()
	}
	return nil, errf("filter: expected a field name at %d, found %s", t.pos, t.describe())
}

var reserved = map[string]bool{
	"and": true, "or": true, "not": true, "in": true, "prefix": true,
	"contains": true, "defined": true, "true": true, "false": true, "null": true,
}

func (p *parser) parseCond() (Expr, error) {
	nameTok := p.next()
	if reserved[strings.ToLower(nameTok.text)] {
		return nil, errf("filter: %q at %d is a keyword, not a field name", nameTok.text, nameTok.pos)
	}
	p.preds++
	if p.preds > MaxPredicates {
		return nil, errf("filter: more than %d conditions", MaxPredicates)
	}
	c := cmpExpr{path: strings.Split(nameTok.text, ".")}
	t := p.next()
	if t.kind == tOp {
		return p.finishOp(c, t)
	}
	if t.kind != tWord {
		return nil, errf("filter: expected an operator after %s at %d, found %s", nameTok.text, t.pos, t.describe())
	}
	kw := strings.ToLower(t.text)
	if kw == "not" {
		c.neg = true
		t = p.next()
		kw = strings.ToLower(t.text)
		if t.kind != tWord {
			return nil, errf("filter: expected in, prefix, contains or defined after not at %d", t.pos)
		}
	}
	switch kw {
	case "in":
		c.op = "in"
		list, err := p.parseList()
		if err != nil {
			return nil, err
		}
		c.vals = list
	case "prefix", "contains":
		c.op = kw
		v, err := p.parseLiteral()
		if err != nil {
			return nil, err
		}
		if v.kind != litString {
			return nil, errf("filter: %s takes a string, found %s", kw, v)
		}
		c.vals = []literal{v}
	case "defined":
		c.op = "defined"
	default:
		return nil, errf("filter: unknown operator %q at %d", t.text, t.pos)
	}
	return c, nil
}

// finishOp completes a comparison whose operator token has been read.
func (p *parser) finishOp(c cmpExpr, op token) (Expr, error) {
	v, err := p.parseLiteral()
	if err != nil {
		return nil, err
	}
	switch op.text {
	case "==", "!=":
		c.neg = op.text == "!="
		if v.kind == litNull {
			// == null means "not defined", != null means "defined".
			c.op, c.neg = "defined", !c.neg
			return c, nil
		}
		c.op = "=="
	default:
		if v.kind == litNull {
			return nil, errf("filter: %s cannot compare with null at %d (use == null or defined)", op.text, op.pos)
		}
		c.op = op.text
	}
	c.vals = []literal{v}
	return c, nil
}

func (p *parser) parseLiteral() (literal, error) {
	t := p.next()
	switch {
	case t.kind == tString:
		return literal{kind: litString, str: t.text}, nil
	case t.kind == tNumber:
		return literal{kind: litNumber, num: t.num}, nil
	case t.kind == tWord && strings.EqualFold(t.text, "true"):
		return literal{kind: litBool, b: true}, nil
	case t.kind == tWord && strings.EqualFold(t.text, "false"):
		return literal{kind: litBool}, nil
	case t.kind == tWord && strings.EqualFold(t.text, "null"):
		return literal{kind: litNull}, nil
	}
	return literal{}, errf("filter: expected a value at %d, found %s (strings are quoted)", t.pos, t.describe())
}

func (p *parser) parseList() ([]literal, error) {
	if t := p.next(); t.kind != tLBracket {
		return nil, errf("filter: expected [ at %d, found %s", t.pos, t.describe())
	}
	var out []literal
	for {
		v, err := p.parseLiteral()
		if err != nil {
			return nil, err
		}
		if v.kind == litNull {
			return nil, errf("filter: null cannot be in a list (use defined)")
		}
		out = append(out, v)
		if len(out) > MaxInValues {
			return nil, errf("filter: a list holds at most %d values", MaxInValues)
		}
		t := p.next()
		if t.kind == tRBracket {
			return out, nil
		}
		if t.kind != tComma {
			return nil, errf("filter: expected , or ] at %d, found %s", t.pos, t.describe())
		}
	}
}
