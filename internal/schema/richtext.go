package schema

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Rich text has one stored format: Portable Text, an array of blocks. Every
// write is checked against it here (validateRichText), and what an older
// version stored as HTML or plain text is converted here when it is read
// (Registry.ReadRichText), so nothing after this package sees another form.

// ErrRichText is a rich text value that is not Portable Text. It is an
// ErrInvalid the API answers with 422.
var ErrRichText = fmt.Errorf("%w: rich text", ErrInvalid)

// IsRichText reports whether a validation error is about a rich text value.
func IsRichText(err error) bool { return errors.Is(err, ErrRichText) }

// The parts of Portable Text that have a meaning here. Any other _type, style,
// mark or list is kept as it is.
const (
	PTBlock = "block" // a paragraph, heading, quote or list item
	PTSpan  = "span"  // words in a block
	PTImage = "image" // {asset, alt}, as an asset field with its own alt text
	PTLink  = "link"  // a mark definition with the value of a link field
)

const (
	styleNormal = "normal"
	styleQuote  = "blockquote"
	styleCode   = "code"
	listBullet  = "bullet"
	listNumber  = "number"
)

// maxRichDepth bounds how deep a rich text value may nest, lists and objects
// alike. Its size is bounded by the request's.
const maxRichDepth = 32

const portableTextHint = `must be Portable Text, an array of blocks such as [{"_type":"block","children":[{"_type":"span","text":"…"}]}]`

func richErr(path, format string, args ...any) error {
	return fmt.Errorf("%w: field %s %s", ErrRichText, path, fmt.Sprintf(format, args...))
}

// validateRichField checks a rich text field's value: one text, or one per
// language when the field is translated.
func validateRichField(f Field, v any, path string) error {
	if !f.I18n {
		return validateRichText(v, path)
	}
	m, ok := v.(map[string]any)
	if !ok {
		return richErr(path, "is translated and must be an object with a text per language; each text %s", portableTextHint)
	}
	for _, loc := range sortedKeys(m) {
		if m[loc] == nil {
			continue
		}
		if err := validateRichText(m[loc], path+"."+loc); err != nil {
			return err
		}
	}
	return nil
}

func validateRichText(v any, path string) error {
	blocks, ok := v.([]any)
	if !ok {
		return richErr(path, "%s; got %s", portableTextHint, jsonType(v))
	}
	if deeper(v, maxRichDepth) {
		return richErr(path, "nests deeper than %d levels", maxRichDepth)
	}
	if err := richItems(blocks, path); err != nil {
		return err
	}
	for i, el := range blocks {
		obj := el.(map[string]any) // richItems checked it
		at := fmt.Sprintf("%s[%d]", path, i)
		if obj["_type"] == PTBlock {
			if err := validateTextBlock(obj, at); err != nil {
				return err
			}
			continue
		}
		if err := safeAddresses(obj, at); err != nil {
			return err
		}
	}
	return nil
}

// richItems checks what every array of Portable Text has in common: objects
// with a _type, and keys that are well formed and not repeated.
func richItems(items []any, path string) error {
	for i, el := range items {
		obj, ok := el.(map[string]any)
		if !ok {
			return richErr(fmt.Sprintf("%s[%d]", path, i), "must be an object with a _type; got %s", jsonType(el))
		}
		if typ, _ := obj["_type"].(string); typ == "" {
			return richErr(fmt.Sprintf("%s[%d]", path, i), "has no _type")
		}
	}
	if err := validateItemKeys(items, path); err != nil {
		return fmt.Errorf("%w: %s", ErrRichText, strings.TrimPrefix(err.Error(), ErrInvalid.Error()+": "))
	}
	return nil
}

func validateTextBlock(b map[string]any, path string) error {
	for _, k := range []string{"style", "listItem"} {
		if v, set := b[k]; set && v != nil {
			if _, ok := v.(string); !ok {
				return richErr(path+"."+k, "must be a string")
			}
		}
	}
	if v, set := b["level"]; set && v != nil {
		if n, ok := v.(float64); !ok || n != float64(int(n)) || n < 1 || n > maxRichDepth {
			return richErr(path+".level", "must be a whole number from 1 to %d", maxRichDepth)
		}
	}
	defs, err := richArray(b, "markDefs", path)
	if err != nil {
		return err
	}
	for i, d := range defs {
		def, at := d.(map[string]any), fmt.Sprintf("%s.markDefs[%d]", path, i)
		if _, ok := def["_key"].(string); !ok {
			return richErr(at, "has no _key, which is what a span's marks name it by")
		}
		if def["_type"] == PTLink {
			err = validateRichLink(def, at)
		} else {
			err = safeAddresses(def, at)
		}
		if err != nil {
			return err
		}
	}
	if _, ok := b["children"].([]any); !ok {
		return richErr(path+".children", "must be an array of spans")
	}
	children, err := richArray(b, "children", path)
	if err != nil {
		return err
	}
	for i, c := range children {
		child, at := c.(map[string]any), fmt.Sprintf("%s.children[%d]", path, i)
		if child["_type"] != PTSpan {
			if err := safeAddresses(child, at); err != nil {
				return err
			}
			continue
		}
		if _, ok := child["text"].(string); !ok {
			return richErr(at+".text", "must be a string")
		}
		marks, ok := child["marks"].([]any)
		if !ok && child["marks"] != nil {
			return richErr(at+".marks", "must be an array of strings")
		}
		for _, m := range marks {
			if _, ok := m.(string); !ok {
				return richErr(at+".marks", "must be an array of strings")
			}
		}
	}
	return nil
}

// richArray reads an array of objects of a block; a missing one is empty.
func richArray(b map[string]any, name, path string) ([]any, error) {
	v, set := b[name]
	if !set || v == nil {
		return nil, nil
	}
	arr, ok := v.([]any)
	if !ok {
		return nil, richErr(path+"."+name, "must be an array")
	}
	return arr, richItems(arr, path+"."+name)
}

// validateRichLink checks a link in a text. It has the value of a link field,
// {kind, target, newTab}, beside its _type and _key; the plain {href} other
// Portable Text tools write is taken too.
func validateRichLink(def map[string]any, path string) error {
	if _, set := def["kind"]; !set {
		if href, ok := def["href"].(string); !ok || !SafeAddress(href) {
			return richErr(path, "is a link and needs kind and target, or an href; an address starts with http://, https:// or mailto:")
		}
		return safeAddresses(def, path)
	}
	link := map[string]any{}
	for _, k := range []string{"kind", "target", "newTab"} {
		if v, set := def[k]; set {
			link[k] = v
		}
	}
	if err := validateLinkShape(link, path); err != nil {
		return fmt.Errorf("%w: %s", ErrRichText, strings.TrimPrefix(err.Error(), ErrInvalid.Error()+": "))
	}
	if target := link["target"].(string); link["kind"] == LinkURL && !SafeAddress(target) {
		return richErr(path+".target", "must start with http://, https:// or mailto:")
	}
	return safeAddresses(def, path)
}

var safeHref = regexp.MustCompile(`(?i)^(?:https?://|mailto:)[^\s\x00-\x1f\x7f]+$`)

// SafeAddress reports whether an address may be a link's: absolute, and with a
// scheme that opens a page or a mail and runs nothing.
func SafeAddress(s string) bool { return safeHref.MatchString(s) }

// addressKeys are the names under which an object holds an address a site puts
// in a link, a frame or an image. An href is always a link, so it follows the
// link rule; the others may be relative, but never have another scheme.
var addressKeys = map[string]func(string) bool{
	"href": SafeAddress, "url": safeOrRelative, "src": safeOrRelative,
}

var hasScheme = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*:`)

func safeOrRelative(s string) bool {
	// A browser drops these before it reads the scheme.
	plain := strings.Map(func(r rune) rune {
		if r <= ' ' || r == 0x7f {
			return -1
		}
		return r
	}, s)
	return !hasScheme.MatchString(plain) || SafeAddress(plain)
}

// safeAddresses refuses an object that holds an unsafe address, at any depth.
// Other tools' objects are kept as they are, so nothing else is asked of them.
func safeAddresses(v any, path string) error {
	var bad error
	visitAddresses(v, path, func(_ map[string]any, _, at string) {
		if bad == nil {
			bad = richErr(at, "is an address that is not allowed; it must start with http://, https:// or mailto:")
		}
	})
	return bad
}

// visitAddresses calls fn for every unsafe address below v.
func visitAddresses(v any, path string, fn func(obj map[string]any, key, path string)) {
	switch t := v.(type) {
	case []any:
		for i, el := range t {
			visitAddresses(el, fmt.Sprintf("%s[%d]", path, i), fn)
		}
	case map[string]any:
		for _, k := range sortedKeys(t) {
			if safe, isAddress := addressKeys[k]; isAddress && t[k] != nil {
				s, isString := t[k].(string)
				if isString && !safe(s) || !isString && k == "href" {
					fn(t, k, joinPath(path, k))
					continue
				}
			}
			visitAddresses(t[k], joinPath(path, k), fn)
		}
	}
}

// deeper reports whether v nests more than n levels.
func deeper(v any, n int) bool {
	switch t := v.(type) {
	case []any:
		for _, el := range t {
			if n == 0 || deeper(el, n-1) {
				return true
			}
		}
	case map[string]any:
		for _, el := range t {
			if n == 0 || deeper(el, n-1) {
				return true
			}
		}
	}
	return false
}

func jsonType(v any) string {
	switch v.(type) {
	case nil:
		return "null"
	case string:
		return "a string"
	case []any:
		return "an array"
	case map[string]any:
		return "an object"
	case float64:
		return "a number"
	default:
		return "a boolean"
	}
}

// keyRichText gives every block, span and mark definition without a _key one,
// from next. What has a key keeps it.
func keyRichText(v any, next func(at string) string) bool {
	changed := false
	fill := func(items []any, at string) {
		used := map[string]bool{}
		for _, el := range items {
			if o, ok := el.(map[string]any); ok {
				if k, ok := o["_key"].(string); ok {
					used[k] = true
				}
			}
		}
		for i, el := range items {
			o, ok := el.(map[string]any)
			if !ok {
				continue
			}
			if k, _ := o["_key"].(string); k != "" {
				continue
			}
			base := next(fmt.Sprintf("%s%d", at, i))
			k := base
			for n := 2; used[k]; n++ {
				k = fmt.Sprintf("%s-%d", base, n)
			}
			used[k] = true
			o["_key"] = k
			changed = true
		}
	}
	blocks, _ := v.([]any)
	fill(blocks, "b")
	for i, el := range blocks {
		if o, ok := el.(map[string]any); ok && o["_type"] == PTBlock {
			children, _ := o["children"].([]any)
			fill(children, fmt.Sprintf("b%ds", i))
		}
	}
	return changed
}

// hasText reports whether a rich text value says or shows anything. A text
// that was emptied is a block without words, which is not filled in.
func hasText(blocks []any) bool {
	for _, el := range blocks {
		b, ok := el.(map[string]any)
		if !ok {
			continue
		}
		if b["_type"] != PTBlock {
			return true
		}
		children, _ := b["children"].([]any)
		for _, c := range children {
			child, _ := c.(map[string]any)
			text, _ := child["text"].(string)
			if child["_type"] != PTSpan || strings.TrimSpace(text) != "" {
				return true
			}
		}
	}
	return false
}

// PlainText is the words of a rich text value, a line per block. A value that
// is not Portable Text has none.
func PlainText(v any) string {
	blocks, _ := v.([]any)
	lines := make([]string, 0, len(blocks))
	for _, el := range blocks {
		b, _ := el.(map[string]any)
		children, _ := b["children"].([]any)
		var line strings.Builder
		for _, c := range children {
			child, _ := c.(map[string]any)
			text, _ := child["text"].(string)
			line.WriteString(text)
		}
		lines = append(lines, line.String())
	}
	return strings.Join(lines, "\n")
}

// IsPortableText reports whether an array is a rich text value and not a list
// of components: it holds at least one block of text.
func IsPortableText(items []any) bool {
	for _, el := range items {
		if b, ok := el.(map[string]any); ok && b["_type"] == PTBlock {
			if _, ok := b["children"].([]any); ok {
				return true
			}
		}
	}
	return false
}

// VisitComponents calls fn for the root object of a decoded body (isRoot, path
// "") and for every object below it, with its path, such as "sections[2].card".
// It leaves out what belongs to a rich text itself: its blocks, spans, links and
// images have a _type that says what they are in the text, also in a project
// with a component of that name.
func VisitComponents(v any, fn func(obj map[string]any, path string, isRoot bool)) {
	visitComponents(v, func(obj map[string]any, path string, isRoot bool, _ []string) { fn(obj, path, isRoot) })
}

// visitComponents is VisitComponents that also tells which components an object
// is inside, itself included; the document is none.
func visitComponents(v any, fn func(obj map[string]any, path string, isRoot bool, within []string)) {
	var walk func(v any, path string, isRoot bool, within []string)
	list := func(items []any, path string, within []string, skip func(typ any) bool) {
		for i, el := range items {
			if o, ok := el.(map[string]any); ok && skip != nil && skip(o["_type"]) {
				continue
			}
			walk(el, fmt.Sprintf("%s[%d]", path, i), false, within)
		}
	}
	is := func(names ...string) func(any) bool {
		return func(typ any) bool { s, _ := typ.(string); return containsString(names, s) }
	}
	walk = func(v any, path string, isRoot bool, within []string) {
		switch t := v.(type) {
		case map[string]any:
			if name, ok := t["_type"].(string); ok && !isRoot {
				within = append(within[:len(within):len(within)], name)
			}
			fn(t, path, isRoot, within)
			for k, child := range t {
				walk(child, joinPath(path, k), false, within)
			}
		case []any:
			if !IsPortableText(t) {
				list(t, path, within, nil)
				return
			}
			list(t, path, within, is(PTBlock, PTImage))
			for i, el := range t {
				if b, ok := el.(map[string]any); ok && b["_type"] == PTBlock {
					children, _ := b["children"].([]any)
					list(children, fmt.Sprintf("%s[%d].children", path, i), within, is(PTSpan, PTImage))
				}
			}
		}
	}
	walk(v, "", true, nil)
}

// eachRichText calls fn with every rich text field's value in obj, at any
// depth, and stores what it answers. fieldsOf gives a component's fields.
func eachRichText(fields []Field, obj map[string]any, path string, own richOwner, fieldsOf func(string) ([]Field, bool), fn func(f Field, v any, path string, own richOwner) (any, error)) error {
	component := func(blk map[string]any, name, at string) error {
		inner, ok := fieldsOf(name)
		if !ok {
			return nil
		}
		return eachRichText(inner, blk, at, richOwner{component: name, obj: blk}, fieldsOf, fn)
	}
	for _, f := range fields {
		v := obj[f.Name]
		if v == nil {
			continue
		}
		at := joinPath(path, f.Name)
		switch f.Type {
		case TypeRichText:
			next, err := fn(f, v, at, own)
			if err != nil {
				return err
			}
			obj[f.Name] = next
		case TypeArray:
			items, _ := v.([]any)
			for i, el := range items {
				if o, ok := el.(map[string]any); ok {
					if err := eachRichText(f.Of, o, fmt.Sprintf("%s[%d]", at, i), own, fieldsOf, fn); err != nil {
						return err
					}
				}
			}
		case TypeBlocks:
			items, _ := v.([]any)
			for i, el := range items {
				if o, ok := el.(map[string]any); ok {
					name, _ := o["_type"].(string)
					if err := component(o, name, fmt.Sprintf("%s[%d]", at, i)); err != nil {
						return err
					}
				}
			}
		case TypeComponent:
			if o, ok := v.(map[string]any); ok {
				name, _ := o["_type"].(string)
				if name == "" {
					name = f.Component
				}
				if err := component(o, name, at); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// richOwner is what a rich text value sits in: a component, or the document
// itself when component is "".
type richOwner struct {
	component string
	obj       map[string]any
}

// RichTextRead is what reading a stored body did to its rich text.
type RichTextRead struct {
	Body json.RawMessage
	// Converted are the paths of the values that were HTML or plain text.
	Converted []string
	// Unreadable are the paths of the values that are neither those nor
	// Portable Text. They are as they were.
	Unreadable []string
	// Changed: Body is not what was stored.
	Changed bool
}

// ReadRichText gives a stored body the one format of rich text. A body that
// has it already is returned as it is. The same body always gives the same
// answer, keys included. Removed fields are read too: they can be restored.
func (r *Registry) ReadRichText(docType string, body json.RawMessage) (RichTextRead, error) {
	out := RichTextRead{Body: body}
	root, ok := r.storedFields(docType, Kind.IsDocument)
	if !ok || len(body) == 0 {
		return out, nil
	}
	var obj map[string]any
	if err := json.Unmarshal(body, &obj); err != nil {
		return out, fmt.Errorf("%w: body is not a JSON object: %w", ErrInvalid, err)
	}
	fieldsOf := func(name string) ([]Field, bool) { return r.storedFields(name, Kind.IsNestable) }
	_ = eachRichText(root, obj, "", richOwner{}, fieldsOf, func(f Field, v any, path string, own richOwner) (any, error) {
		return out.field(f, v, path, own), nil
	})
	VisitComponents(obj, func(o map[string]any, path string, _ bool) {
		format, set := o["format"].(string)
		if o["_type"] == richTextComponent && set && format != formatPortableText && !containsPrefix(out.Unreadable, path) {
			o["format"], out.Changed = formatPortableText, true
		}
	})
	if !out.Changed {
		return out, nil
	}
	next, err := json.Marshal(obj)
	if err != nil {
		return out, fmt.Errorf("schema: encode body: %w", err)
	}
	out.Body = next
	return out, nil
}

// field reads one field's value: one text, or one per language. A value left
// from before the field's Translated setting was changed has the other shape.
func (out *RichTextRead) field(f Field, v any, path string, own richOwner) any {
	format, labeled := own.obj["format"].(string)
	isHTML := own.component == "" || own.component == richTextComponent && labeled && format != "" && format != formatPortableText
	langs, perLanguage := v.(map[string]any)
	if !perLanguage || !f.I18n {
		v = out.value(v, isHTML, path)
	} else {
		for _, loc := range sortedKeys(langs) {
			if langs[loc] != nil {
				langs[loc] = out.value(langs[loc], isHTML, path+"."+loc)
			}
		}
	}
	return v
}

func containsPrefix(paths []string, prefix string) bool {
	return slices.ContainsFunc(paths, func(p string) bool { return strings.HasPrefix(p, prefix+".") })
}

func (out *RichTextRead) value(v any, isHTML bool, path string) any {
	switch t := v.(type) {
	case string:
		out.Converted, out.Changed = append(out.Converted, path), true
		return convertText(t, isHTML)
	case []any:
		if !readable(t) {
			break
		}
		dropped, keyed := dropUnsafe(t), keyRichText(t, samePlace)
		out.Changed = out.Changed || dropped || keyed
		if validateRichText(t, path) != nil {
			out.Unreadable = append(out.Unreadable, path)
		}
		return t
	}
	out.Unreadable = append(out.Unreadable, path)
	return v
}

// samePlace keys an item by where it is, so reading a text twice gives the
// same keys.
func samePlace(at string) string { return at }

// readable reports whether an array is Portable Text enough to be read as it
// is: objects that each say their type.
func readable(items []any) bool {
	for _, el := range items {
		if o, ok := el.(map[string]any); !ok || o["_type"] == nil {
			return false
		}
	}
	return true
}

// dropUnsafe takes unsafe addresses out of a stored text, which was written
// before they were refused. A link without its address is taken off its words.
func dropUnsafe(blocks []any) bool {
	changed := false
	visitAddresses(blocks, "", func(obj map[string]any, key, _ string) {
		delete(obj, key)
		changed = true
	})
	for _, el := range blocks {
		b, _ := el.(map[string]any)
		if b["_type"] != PTBlock {
			continue
		}
		defs, _ := b["markDefs"].([]any)
		for _, d := range defs {
			def, _ := d.(map[string]any)
			if key, _ := def["_key"].(string); def["_type"] == PTLink && validateRichLink(def, "") != nil {
				DropMark(b, key)
				changed = true
			}
		}
	}
	return changed
}

// DropMark takes a mark definition off a block and off the words it marks.
func DropMark(block map[string]any, key string) {
	without := func(items []any, drop func(any) bool) []any {
		out := make([]any, 0, len(items))
		for _, el := range items {
			if !drop(el) {
				out = append(out, el)
			}
		}
		return out
	}
	defs, _ := block["markDefs"].([]any)
	block["markDefs"] = without(defs, func(d any) bool {
		def, _ := d.(map[string]any)
		k, _ := def["_key"].(string)
		return k == key
	})
	children, _ := block["children"].([]any)
	for _, c := range children {
		if child, ok := c.(map[string]any); ok {
			if marks, ok := child["marks"].([]any); ok {
				child["marks"] = without(marks, func(m any) bool { return m == key })
			}
		}
	}
}

// storedFields are the fields a stored object may hold values of, removed ones
// too, of the component with that name that ofKind takes.
func (r *Registry) storedFields(name string, ofKind func(Kind) bool) ([]Field, bool) {
	for _, c := range r.components {
		if c.Name == name && ofKind(c.Kind) {
			return c.Fields, true
		}
	}
	// A registry read from files has no components.
	if len(r.components) == 0 && ofKind(KindContentType) {
		dt, ok := r.DocType(name)
		return dt.Fields, ok
	}
	if len(r.components) == 0 {
		b, ok := r.Block(name)
		return b.Fields, ok
	}
	return nil, false
}

// richTextComponent is the component whose format field says what its text is.
const richTextComponent = "rich_text"

const (
	formatHTML         = "html"
	formatPortableText = "portable_text"
)
