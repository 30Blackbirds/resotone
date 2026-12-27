package schema

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
	"unicode"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/30blackbirds/resotone/internal/testfake"
)

// brief writes Portable Text as one line per block, "style/list level: words",
// with [marks|words] around marked words and (address) after a link's.
func brief(t *testing.T, blocks []any) []string {
	t.Helper()
	out := []string{}
	for _, el := range blocks {
		b := el.(map[string]any)
		links := map[string]string{}
		for _, d := range b["markDefs"].([]any) {
			def := d.(map[string]any)
			links[def["_key"].(string)] = def["target"].(string)
		}
		line := b["style"].(string)
		if li, ok := b["listItem"]; ok {
			line += "/" + li.(string) + strings.Repeat(">", int(b["level"].(float64)))
		}
		line += ": "
		for _, c := range b["children"].([]any) {
			s := c.(map[string]any)
			var marks []string
			href := ""
			for _, m := range s["marks"].([]any) {
				if to, ok := links[m.(string)]; ok {
					href = "(" + to + ")"
				} else {
					marks = append(marks, m.(string))
				}
			}
			if len(marks) > 0 || href != "" {
				line += "[" + strings.Join(marks, "+") + "|" + s["text"].(string) + "]" + href
			} else {
				line += s["text"].(string)
			}
		}
		out = append(out, line)
	}
	return out
}

func TestConvertHTMLKeepsTheForm(t *testing.T) {
	band, venue, text := testfake.Band(0).Name, testfake.Venue(0).Name, testfake.Text(0)
	for _, c := range []struct {
		name, in string
		want     []string
	}{
		{"paragraphs", "<p>" + band + "</p><p>" + venue + "</p>", []string{"normal: " + band, "normal: " + venue}},
		{"line break", "<p>" + band + "<br>" + venue + "<br/></p>", []string{"normal: " + band + "\n" + venue}},
		{"an empty line made with a br", "<p>a</p><p><br></p><p>b</p>", []string{"normal: a", "normal: ", "normal: b"}},
		{"an empty paragraph shows nothing", "<p>a</p><p></p>\n<p>b</p>", []string{"normal: a", "normal: b"}},
		{"divs", "<div>a</div><div>b<div>c</div>d</div>", []string{"normal: a", "normal: b", "normal: c", "normal: d"}},
		{"words outside a paragraph", "a<p>b</p>c", []string{"normal: a", "normal: b", "normal: c"}},
		{"headings", "<h1>a</h1><h2>b</h2><h3>c</h3><h4>d</h4>", []string{"h1: a", "h2: b", "h3: c", "h4: d"}},
		{
			"marks",
			"<p>a <strong>b</strong> <b>c</b> <em>d</em> <i>e</i> <u>f</u> <s>g</s> <code>h</code></p>",
			[]string{"normal: a [strong|b] [strong|c] [em|d] [em|e] [underline|f] [strike-through|g] [code|h]"},
		},
		{"nested marks", "<p><b>a<i>b</i></b><i><b>c</b></i></p>", []string{"normal: [strong|a][em+strong|bc]"}},
		{"code block", "<pre><code>if x {\n\treturn\n}</code></pre>", []string{"code: if x {\n\treturn\n}"}},
		{"quote", "<blockquote><p>" + text + "</p><p>b</p></blockquote>", []string{"blockquote: " + text, "blockquote: b"}},
		{"lists", "<ul><li>a</li><li>b</li></ul><ol><li>c</li></ol>", []string{"normal/bullet>: a", "normal/bullet>: b", "normal/number>: c"}},
		{
			"nested lists",
			"<ol><li>a<ul><li>b<ul><li>c</li></ul></li></ul></li><li>d</li></ol>",
			[]string{"normal/number>: a", "normal/bullet>>: b", "normal/bullet>>>: c", "normal/number>: d"},
		},
		{"a list in a list, as contenteditable nests it", "<ul><li>a</li><ul><li>b</li></ul></ul>", []string{"normal/bullet>: a", "normal/bullet>>: b"}},
		{"paragraphs in one item", "<ul><li><p>a</p><p>b</p></li></ul>", []string{"normal/bullet>: a\nb"}},
		{"an item without a list", "<li>a</li>", []string{"normal/bullet>: a"}},
		{
			"links",
			`<p>See <a href="https://example.com/a">` + band + `</a> or <a href="mailto:mail@example.com"><b>write</b></a></p>`,
			[]string{"normal: See [|" + band + "](https://example.com/a) or [strong|write](mailto:mail@example.com)"},
		},
		{"two links in a row", `<a href="https://example.com">a</a><a href="https://example.com">b</a>`, []string{"normal: [|a](https://example.com)[|b](https://example.com)"}},
		{"entities and emoji", "<p>Tom &amp; Jerry &lt;3 &nbsp;&#127928; 🎸&hellip;</p>", []string{"normal: Tom & Jerry <3 \u00a0🎸 🎸…"}},
		{"white space as a browser shows it", "<p>\n  a\n  <b> b</b>\n</p>", []string{"normal: a [strong|b]"}},
		{"not closed", "<p>a <b>b <i>c</p><p>d", []string{"normal: a [strong|b ][em+strong|c]", "normal: [em+strong|d]"}},
		{"cut off in a tag", "<p>a</p>b <stro", []string{"normal: a", "normal: b <stro"}},
		{"a table is lines", "<table><tr><td>a</td><td>b</td></tr><tr><td>c</td></tr></table>", []string{"normal: a b", "normal: c"}},
		{"only words", band + " &amp; " + venue, []string{"normal: " + band + " & " + venue}},
		{"nothing", "", []string{}},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := convertText(c.in, true)
			if b := brief(t, got); !reflect.DeepEqual(b, c.want) {
				t.Errorf("%q\n got %q\nwant %q", c.in, b, c.want)
			}
			if err := validateRichText(got, "t"); err != nil {
				t.Errorf("a save would refuse it: %v", err)
			}
		})
	}
}

// A text that does not say it is HTML is a paragraph per line, unless it is
// HTML after all: the editor did not always say so.
func TestConvertPlainText(t *testing.T) {
	for _, c := range []struct {
		name, in string
		want     []string
	}{
		{"a paragraph per line", "a\n\r\nb & c\r\nd", []string{"normal: a", "normal: b & c", "normal: d"}},
		{"entities are words", "a &amp; b", []string{"normal: a &amp; b"}},
		{"less than and more than", "a<b and c>d", []string{"normal: a<b and c>d"}},
		{"words about a tag", "Use <b> for bold", []string{"normal: Use <b> for bold"}},
		{"no HTML element", "<Agnes> wrote </Agnes>", []string{"normal: <Agnes> wrote </Agnes>"}},
		{"a tag that would run code", "<img src=x onerror=alert(1)>", []string{"normal: <img src=x onerror=alert(1)>"}},
		{"HTML", "<p>a &amp; <b>b</b></p>", []string{"normal: a & [strong|b]"}},
		{"HTML with words that look like a tag", "<p>x</p>a<b and c>d", []string{"normal: x", "normal: a<b and c>d"}},
		{"a line break", "a<br>b", []string{"normal: a\nb"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if b := brief(t, convertText(c.in, false)); !reflect.DeepEqual(b, c.want) {
				t.Errorf("%q\n got %q\nwant %q", c.in, b, c.want)
			}
		})
	}
}

func TestConvertCorpus(t *testing.T) {
	raw, err := os.ReadFile("testdata/richtext-html-corpus.json")
	if err != nil {
		t.Fatal(err)
	}
	var corpus struct {
		Cases []struct {
			Name, Input, Text string
			MustNotContain    []string
		}
	}
	if err := json.Unmarshal(raw, &corpus); err != nil || len(corpus.Cases) == 0 {
		t.Fatalf("corpus: %d cases, %v", len(corpus.Cases), err)
	}
	for _, c := range corpus.Cases {
		t.Run(c.Name, func(t *testing.T) {
			got := convertText(c.Input, true)
			if s := PlainText(got); s != c.Text {
				t.Errorf("text = %q, want %q", s, c.Text)
			}
			b, _ := json.Marshal(got)
			for _, bad := range c.MustNotContain {
				if strings.Contains(strings.ToLower(string(b)), strings.ToLower(bad)) {
					t.Errorf("holds %q: %s", bad, b)
				}
			}
		})
	}
}

// shown is what a browser shows of a text, white space left out.
func shown(s string) string {
	nodes, err := html.ParseFragment(strings.NewReader(s), &html.Node{Type: html.ElementNode, Data: "body", DataAtom: atom.Body})
	if err != nil {
		return ""
	}
	var b strings.Builder
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
		}
		if n.Type == html.ElementNode {
			if htmlDropped[n.Data] {
				return
			}
			for _, a := range n.Attr {
				if n.Data == "img" && a.Key == "alt" {
					b.WriteString(a.Val)
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	for _, n := range nodes {
		walk(n)
	}
	return noSpace(b.String())
}

func noSpace(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, s)
}

// Whatever the text is, its words come through, the answer is one a save takes,
// it is the same each time, and reading it again changes nothing.
func FuzzConvertLosesNoText(f *testing.F) {
	for _, s := range []string{
		"<p>a<br>b</p>", "<ul><li>a<ol><li>b</ol>c</ul>d", "<b><p>a</b>b</p>", "<pre>\n a\n</pre>", "a<b and c>d",
		"<table><td>a<p>b</table>c", "<a href='https://e.x'>a<a href=x>b", "<h2><ul><li>a</h2>b", "&lt;b&gt; &amp;amp; 🎸", "<p>a</p",
		"<li>a</li>b<li>c", "<svg><p>a</p></svg><math><mi>x", "<select><option>a</select>", "<textarea><b>a</textarea>", "<blockquote>a<h3>b</h3>c</blockquote>",
	} {
		f.Add(s, true)
		f.Add(s, false)
	}
	f.Fuzz(func(t *testing.T, s string, isHTML bool) {
		if !json.Valid([]byte(`"`+strings.ToValidUTF8(s, "")+`"`)) && strings.ContainsFunc(s, unicode.IsControl) {
			t.Skip("not a text JSON can hold as it is")
		}
		got := convertText(s, isHTML)
		if err := validateRichText(got, "t"); err != nil {
			t.Fatalf("%q: a save would refuse it: %v", s, err)
		}
		if again := convertText(s, isHTML); !reflect.DeepEqual(got, again) {
			t.Fatalf("%q: not the same twice", s)
		}
		want := noSpace(s)
		if markup, is := onlyTags(s); isHTML || is {
			if isHTML {
				markup = endTag(s)
			}
			want = shown(markup)
		}
		if words := noSpace(PlainText(got)); words != want {
			t.Fatalf("%q (html %v)\n got %q\nwant %q", s, isHTML, words, want)
		}
	})
}

// The parser gives up on elements nested very deep. The words are kept, and
// lists come out no deeper than a save takes.
func TestConvertVeryDeepHTML(t *testing.T) {
	for _, c := range []struct {
		name string
		n    int
	}{{"deeper than a save takes", 40}, {"deeper than the parser goes", 5000}} {
		t.Run(c.name, func(t *testing.T) {
			in := "<script>no</script><p>first</p>" + strings.Repeat("<ul><li>", c.n) + "deep" + strings.Repeat("</li></ul>", c.n) + "<p>last</p>"
			got := convertText(in, true)
			if s := PlainText(got); s != "first\ndeep\nlast" {
				t.Fatalf("text = %q", s)
			}
			if err := validateRichText(got, "t"); err != nil {
				t.Fatal(err)
			}
		})
	}
}
