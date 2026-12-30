package schema

import (
	"bytes"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Rich text was HTML until 5.0. This file turns such a text into Portable
// Text. It builds blocks from what the HTML parser reads and copies nothing
// else, so markup that is not named here leaves its words behind and no more.

var headingStyles = map[string]bool{"h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true}

var htmlMarks = map[string]string{
	"strong": "strong", "b": "strong", "em": "em", "i": "em",
	"u": "underline", "ins": "underline", "s": "strike-through", "strike": "strike-through", "del": "strike-through",
	"code": "code", "kbd": "code", "samp": "code", "tt": "code",
}

// htmlBreaks are the elements that begin and end a line of their own.
var htmlBreaks = setOf("p", "div", "section", "article", "header", "footer", "main", "aside", "nav", "figure", "figcaption",
	"address", "dl", "dt", "dd", "table", "caption", "tr", "hr", "form", "fieldset", "details", "summary")

// htmlDropped are the elements whose content is code or another document,
// never words somebody wrote.
var htmlDropped = setOf("script", "style", "template", "iframe", "object", "embed", "noscript", "noembed", "noframes", "frameset", "frame")

var htmlInline = setOf("a", "span", "font", "br", "img", "sub", "sup", "small", "big", "mark", "abbr", "cite", "q", "label", "button",
	"ul", "ol", "li", "blockquote", "pre", "center", "td", "th", "thead", "tbody", "tfoot", "svg", "math", "video", "audio", "picture", "source")

func setOf(names ...string) map[string]bool { return toSet(names) }

func isHTMLElement(name string) bool {
	return headingStyles[name] || htmlMarks[name] != "" || htmlBreaks[name] || htmlDropped[name] || htmlInline[name]
}

// htmlTag is a whole tag: a name, and attributes that each have a value.
var htmlTag = regexp.MustCompile(`</?([a-zA-Z][a-zA-Z0-9]*)(?:\s+[a-zA-Z_:@][-\w:.@]*\s*=\s*(?:"[^"]*"|'[^']*'|[^\s"'<>]+))*\s*/?>`)

// onlyTags escapes what is not a tag of an HTML element, so that the parser
// does not take "a<b and c>d" for one and lose the words in it. It reports
// whether the text is HTML: it has a line break or an element that is closed,
// so words about a tag ("use <b> for bold") stay words.
func onlyTags(s string) (string, bool) {
	var out strings.Builder
	end, isHTML := 0, false
	open := map[string]bool{}
	for _, m := range htmlTag.FindAllStringSubmatchIndex(s, -1) {
		name := strings.ToLower(s[m[2]:m[3]])
		if !isHTMLElement(name) {
			continue
		}
		if s[m[0]+1] == '/' || name == "br" {
			isHTML = isHTML || name == "br" || open[name]
		} else {
			open[name] = true
		}
		out.WriteString(strings.ReplaceAll(s[end:m[0]], "<", "&lt;"))
		out.WriteString(s[m[0]:m[1]])
		end = m[1]
	}
	out.WriteString(strings.ReplaceAll(s[end:], "<", "&lt;"))
	return out.String(), isHTML
}

// convertText turns a text stored before 5.0 into Portable Text. isHTML says
// that it was stored as HTML. Otherwise it is HTML only when it has tags in
// it, since the editor did not always say that it wrote HTML; words that
// merely look like a tag stay words.
func convertText(s string, isHTML bool) []any {
	if isHTML {
		if strings.Contains(s, "<") {
			return convertHTML(endTag(s))
		}
		s = html.UnescapeString(s)
	} else if markup, tags := onlyTags(s); tags {
		return convertHTML(markup)
	}
	return paragraphs(s)
}

// paragraphs is a plain text as Portable Text: a paragraph for each line that
// has words. Nothing in it is read as HTML.
func paragraphs(s string) []any {
	c := htmlConverter{out: []any{}}
	for line := range strings.Lines(s) {
		if line = strings.TrimRight(line, "\r\n"); strings.TrimSpace(line) != "" {
			c.write(line, nil)
			c.flush()
		}
	}
	return c.out
}

// endTag escapes a tag the text ends in the middle of: the parser would drop
// it with the words in it.
func endTag(s string) string {
	if at := strings.LastIndex(s, "<"); at > strings.LastIndex(s, ">") {
		return s[:at] + "&lt;" + s[at+1:]
	}
	return s
}

func convertHTML(s string) []any {
	c := htmlConverter{out: []any{}}
	body := &html.Node{Type: html.ElementNode, Data: "body", DataAtom: atom.Body}
	nodes, err := html.ParseFragment(strings.NewReader(s), body)
	if err != nil {
		// Nested deeper than the parser goes: the words, without their form.
		return c.wordsOnly(s)
	}
	for _, n := range nodes {
		c.node(n, nil)
	}
	c.flush()
	return c.out
}

// wordsOnly is a text whose structure could not be read.
func (c *htmlConverter) wordsOnly(s string) []any {
	z := html.NewTokenizer(strings.NewReader(s))
	skip := ""
	for {
		switch z.Next() {
		case html.ErrorToken:
			c.flush()
			return c.out
		case html.TextToken:
			if skip == "" {
				c.words(string(z.Text()), nil)
			}
		case html.StartTagToken:
			name, _ := z.TagName()
			if tag := string(name); htmlDropped[tag] && skip == "" {
				skip = tag
			} else if !c.inline(tag) {
				c.flush()
			}
		case html.EndTagToken:
			name, _ := z.TagName()
			if string(name) == skip {
				skip = ""
			} else if !c.inline(string(name)) {
				c.flush()
			}
		}
	}
}

func (*htmlConverter) inline(tag string) bool {
	return htmlMarks[tag] != "" || tag == "a" || tag == "span" || tag == "font"
}

type htmlConverter struct {
	out   []any
	spans []htmlSpan
	// style is that of the block being written: a heading, a quote or code.
	style string
	lists []string // the lists around, outermost first
	// item: the block being written is the start of a list item.
	item bool
	pre  bool
	// kept: an empty line that was made on purpose, with a br.
	kept bool
}

type htmlSpan struct {
	text  []byte   // grown in place: a long text comes in many pieces
	marks []string // sorted as they are written
	href  string
	link  *html.Node // the a element, so two links in a row stay two
}

type inlineState struct {
	marks []string
	href  string
	link  *html.Node
}

func (s *inlineState) with(mark string) *inlineState {
	next := inlineState{}
	if s != nil {
		next = *s
	}
	if !slices.Contains(next.marks, mark) {
		next.marks = append(slices.Clone(next.marks), mark)
		slices.Sort(next.marks)
	}
	return &next
}

func (c *htmlConverter) children(n *html.Node, in *inlineState) {
	for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
		c.node(ch, in)
	}
}

func (c *htmlConverter) node(n *html.Node, in *inlineState) {
	if n.Type == html.TextNode {
		c.words(n.Data, in)
		return
	}
	if n.Type != html.ElementNode || htmlDropped[n.Data] {
		return
	}
	tag := n.Data
	switch {
	case tag == "br":
		c.kept = c.kept || !c.wrote()
		c.write("\n", in)
	case tag == "a":
		c.anchor(n, in)
	case tag == "img":
		for _, a := range n.Attr {
			if a.Key == "alt" {
				c.words(a.Val, in)
			}
		}
	case tag == "ul", tag == "ol":
		c.list(n, in)
	case tag == "li":
		c.listItem(n, in)
	case tag == "pre":
		c.styled(n, in, styleCode)
	case tag == "blockquote":
		c.styled(n, in, styleQuote)
	case headingStyles[tag]:
		c.styled(n, in, tag)
	case htmlMarks[tag] != "":
		if tag == "code" && c.pre {
			c.children(n, in)
			return
		}
		c.children(n, in.with(htmlMarks[tag]))
	case tag == "td", tag == "th":
		c.words(" ", in)
		c.children(n, in)
	case htmlBreaks[tag]:
		c.boundary()
		c.children(n, in)
		c.boundary()
	default:
		c.children(n, in)
	}
}

func (c *htmlConverter) anchor(n *html.Node, in *inlineState) {
	for _, a := range n.Attr {
		if href := strings.TrimSpace(a.Val); a.Key == "href" && SafeAddress(href) {
			next := inlineState{}
			if in != nil {
				next = *in
			}
			next.href, next.link = href, n
			c.children(n, &next)
			return
		}
	}
	c.children(n, in)
}

func (c *htmlConverter) styled(n *html.Node, in *inlineState, style string) {
	was, pre := c.style, c.pre
	c.flush()
	// A heading keeps its style inside a quote.
	c.style, c.pre = style, style == styleCode
	c.children(n, in)
	c.flush()
	c.style, c.pre = was, pre
}

func (c *htmlConverter) list(n *html.Node, in *inlineState) {
	c.flush()
	kind := listBullet
	if n.Data == "ol" {
		kind = listNumber
	}
	style := c.style
	c.style = ""
	c.lists = append(c.lists, kind)
	c.children(n, in)
	c.flush()
	c.lists = c.lists[:len(c.lists)-1]
	c.style = style
}

func (c *htmlConverter) listItem(n *html.Node, in *inlineState) {
	c.flush()
	if len(c.lists) == 0 {
		c.lists = []string{listBullet}
		defer func() { c.lists = nil }()
	}
	was := c.item
	c.item = true
	c.children(n, in)
	c.flush()
	c.item = was
}

// boundary ends a line. Inside a list item it is a line break, so that the
// paragraphs of one item stay one item.
func (c *htmlConverter) boundary() {
	if c.item && c.wrote() {
		if last := c.spans[len(c.spans)-1].text; !endsWith(last, '\n') {
			c.write("\n", nil)
		}
		return
	}
	if !c.item {
		c.flush()
	}
}

func (c *htmlConverter) wrote() bool {
	for _, s := range c.spans {
		if len(bytes.TrimSpace(s.text)) > 0 {
			return true
		}
	}
	return false
}

// words writes text as a browser shows it: outside code, white space in a row
// is one space, and none begins a line.
func (c *htmlConverter) words(s string, in *inlineState) {
	if c.pre {
		c.write(s, in)
		return
	}
	var b strings.Builder
	space := c.atSpace()
	for _, r := range s {
		if r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '\f' {
			if !space {
				b.WriteByte(' ')
			}
			space = true
			continue
		}
		b.WriteRune(r)
		space = false
	}
	c.write(b.String(), in)
}

// atSpace reports whether white space here would not show.
func (c *htmlConverter) atSpace() bool {
	if len(c.spans) == 0 {
		return true
	}
	last := c.spans[len(c.spans)-1].text
	return endsWith(last, ' ') || endsWith(last, '\n')
}

func endsWith(s []byte, c byte) bool { return len(s) > 0 && s[len(s)-1] == c }

func (c *htmlConverter) write(text string, in *inlineState) {
	if text == "" {
		return
	}
	next := htmlSpan{text: []byte(text)}
	if in != nil {
		next.marks, next.href, next.link = in.marks, in.href, in.link
	}
	if n := len(c.spans); n > 0 {
		last := &c.spans[n-1]
		if last.link == next.link && slices.Equal(last.marks, next.marks) {
			last.text = append(last.text, text...)
			return
		}
	}
	c.spans = append(c.spans, next)
}

// trim takes away the white space that does not show at the end of a line, and
// the br an editor puts there to give an empty line its height.
func (c *htmlConverter) trim() {
	if c.pre {
		return
	}
	br := false
	for n := len(c.spans); n > 0; n = len(c.spans) {
		last := &c.spans[n-1]
		last.text = bytes.TrimRight(last.text, " ")
		if !br && endsWith(last.text, '\n') {
			last.text = bytes.TrimRight(last.text[:len(last.text)-1], " ")
			br = true
		}
		if len(last.text) > 0 {
			return
		}
		c.spans = c.spans[:n-1]
	}
}

// flush ends the block being written.
func (c *htmlConverter) flush() {
	c.trim()
	kept := c.kept
	c.kept = false
	if len(c.spans) == 0 && !kept {
		return
	}
	at := fmt.Sprintf("b%d", len(c.out))
	style := c.style
	if style == "" {
		style = styleNormal
	}
	block := map[string]any{"_type": PTBlock, "_key": at, "style": style}
	if len(c.lists) > 0 {
		block["listItem"] = c.lists[len(c.lists)-1]
		block["level"] = float64(min(len(c.lists), maxRichDepth))
	}
	spans := c.spans
	if len(spans) == 0 {
		spans = []htmlSpan{{}}
	}
	defs, children := []any{}, make([]any, 0, len(spans))
	links := map[*html.Node]string{}
	for i, s := range spans {
		marks := make([]any, 0, len(s.marks)+1)
		for _, m := range s.marks {
			marks = append(marks, m)
		}
		if s.link != nil {
			key, seen := links[s.link]
			if !seen {
				key = fmt.Sprintf("%sl%d", at, len(defs))
				links[s.link] = key
				defs = append(defs, map[string]any{"_type": PTLink, "_key": key, "kind": LinkURL, "target": s.href})
			}
			marks = append(marks, key)
		}
		children = append(children, map[string]any{"_type": PTSpan, "_key": fmt.Sprintf("%ss%d", at, i), "text": string(s.text), "marks": marks})
	}
	block["markDefs"], block["children"] = defs, children
	c.out = append(c.out, block)
	c.spans = nil
}
