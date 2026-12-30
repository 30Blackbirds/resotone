package schema

import (
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

// Problem is one broken field rule in a document. A document with problems
// can be saved as a draft but not published (US-R244), and it is flagged when
// a schema change made it stop fitting (US-R209).
type Problem struct {
	// Path locates the value: "title", "sections[2].heading".
	Path string `json:"path"`
	// Field is the field's technical name, the last part of Path.
	Field string `json:"field"`
	// Rule names the rule: required, minLength, maxLength, pattern, format,
	// min, max, integer, earliest, latest, choice, minItems, maxItems,
	// notAllowed, unknownComponent, component, linkKind, linkTarget,
	// reference, site, assetKind, alt, formatting.
	Rule    string `json:"rule"`
	Message string `json:"message"`
	// Asset is the file an alt problem is about.
	Asset string `json:"asset,omitempty"`
	// Advice marks a problem that is shown but does not stop a publish: an
	// image without alt text under the project's rule alone (US-R229).
	Advice bool `json:"advice,omitempty"`
}

// Blocks reports whether any of the problems stops a publish.
func Blocks(problems []Problem) bool { return len(Blocking(problems)) > 0 }

// Blocking returns the problems that stop a publish.
func Blocking(problems []Problem) []Problem {
	var out []Problem
	for _, p := range problems {
		if !p.Advice {
			out = append(out, p)
		}
	}
	return out
}

// Lookups answers what the rules need to know about other records. Either
// method may be nil-safe stubbed; a nil Lookups skips the checks that need it.
type Lookups interface {
	// Document returns the type of a live document of the project.
	Document(id string) (docType string, ok bool)
	// Asset returns the kind (images, videos, audio, documents) of a live
	// file of the project and whether it has alt text.
	Asset(id string) (kind string, hasAlt bool, ok bool)
	// ListHas reports whether the project's list has an entry with the value:
	// the choices of an option field that names a list (US-R257).
	ListHas(list, value string) bool
}

// RuleOptions are the inputs of CheckRules beyond the body.
type RuleOptions struct {
	// DefaultLocale is the language in which a translated required field
	// must be filled in. "" accepts any language.
	DefaultLocale string
	// ProjectRequiresAlt is the project rule "Require alt text on images":
	// a floor that a field can only add to (US-R229). Alone it gives advice:
	// images chosen before the rule was switched on stay publishable.
	ProjectRequiresAlt bool
	Lookups            Lookups
	// Zone is the project's time zone: which day a date with a time falls on.
	// nil is UTC.
	Zone *time.Location
	// SkipRequired checks a draft: every rule but "fill this in" (required,
	// and the fewest components of an empty list), so a half-written draft
	// can be saved while a value that is there must still be right.
	SkipRequired bool
	// IncludeHidden checks fields a condition hides as well. It answers what a
	// document already holds, shown or not.
	IncludeHidden bool
}

// CheckRules reports every broken field rule of a document at once (US-R244),
// recursing into components. The body must already have passed
// ValidateDocument; a value of the wrong shape is skipped, not reported twice.
func CheckRules(r *Registry, docType string, body json.RawMessage, opt RuleOptions) ([]Problem, error) {
	dt, ok := r.DocType(docType)
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrUnknownType, docType)
	}
	var obj map[string]any
	if err := json.Unmarshal(body, &obj); err != nil {
		return nil, fmt.Errorf("%w: body is not a JSON object: %w", ErrInvalid, err)
	}
	c := ruleCheck{r: r, opt: opt}
	c.fields(dt.Fields, obj, "")
	return c.problems, nil
}

// CheckValue reports the rules a single value breaks: a field's default value
// is checked this way when its component is saved (US-R222).
func CheckValue(r *Registry, f Field, v any, opt RuleOptions) []Problem {
	c := ruleCheck{r: r, opt: opt}
	c.value(f, v, f.Name)
	return c.problems
}

type ruleCheck struct {
	r        *Registry
	opt      RuleOptions
	problems []Problem
	depth    int
	// within holds the components being checked on the current path. A
	// missing single component is implied only when it is not one of them, so
	// a component that contains itself is not implied ever deeper, which no
	// document could satisfy.
	within map[string]int
	// item is the navigation item being checked: a problem is then said of it
	// and not of the field.
	item string
}

// maxRuleDepth stops a component that contains itself from recursing forever
// on a body built to do so.
const maxRuleDepth = 32

func (c *ruleCheck) add(path, field, rule, format string, args ...any) {
	who := field
	if c.item != "" {
		who = c.item
	}
	c.problems = append(c.problems, Problem{Path: path, Field: field, Rule: rule, Message: who + " " + fmt.Sprintf(format, args...)})
}

func join(prefix, name string) string {
	if prefix == "" {
		return name
	}
	return prefix + "." + name
}

func (c *ruleCheck) fields(fields []Field, obj map[string]any, prefix string) {
	if c.depth > maxRuleDepth {
		return
	}
	c.depth++
	defer func() { c.depth-- }()
	shown := c.visible(fields, obj)
	for _, f := range fields {
		// A hidden field keeps its value, and nobody can fill it in or fix it
		// while it is hidden, so none of its rules apply (US-R241).
		if !shown[f.Name] && !c.opt.IncludeHidden {
			continue
		}
		path := join(prefix, f.Name)
		v := obj[f.Name]
		if f.Type == TypeComponent && v == nil && c.within[f.Component] == 0 {
			// Always exactly one: a document that predates the field holds an
			// empty one, so the rules of an empty component apply (US-R233).
			c.value(f, map[string]any{"_type": f.Component}, path)
			continue
		}
		if c.empty(f, v) {
			switch {
			case c.opt.SkipRequired:
			case f.Required:
				c.add(path, f.Name, "required", "is required")
			// An empty list is not filled in, yet it is short of the fewest
			// the field takes.
			case f.Type == TypeBlocks && f.MinItems != nil && *f.MinItems > 0:
				c.blocks(f, []any{}, path)
			case f.Type == TypeAsset:
				c.fileCount(f, v, path)
			}
			continue
		}
		c.value(f, v, path)
	}
}

// empty decides "not filled in". For a translated field the default
// language's value counts; a Yes or no field is filled in when answered.
func (c *ruleCheck) empty(f Field, v any) bool {
	switch t := v.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(t) == ""
	case []any:
		return len(t) == 0 || f.Type == TypeRichText && !hasText(t)
	case map[string]any:
		if f.Type == TypeLink {
			target, _ := t["target"].(string)
			return strings.TrimSpace(target) == ""
		}
		if f.Type == TypeAsset {
			id, _ := assetValue(t)
			return id == ""
		}
		if f.I18n && isI18nScalar(f.Type) {
			if c.opt.DefaultLocale != "" {
				return c.empty(Field{Type: f.Type}, t[c.opt.DefaultLocale])
			}
			for _, lv := range t {
				if !c.empty(Field{Type: f.Type}, lv) {
					return false
				}
			}
			return true
		}
	}
	return false
}

func (c *ruleCheck) value(f Field, v any, path string) {
	if f.I18n && isI18nScalar(f.Type) {
		if m, ok := v.(map[string]any); ok {
			for _, loc := range sortedKeys(m) {
				if lv := m[loc]; !c.empty(Field{Type: f.Type}, lv) {
					c.scalar(f, lv, path+"."+loc)
				}
			}
		}
		return
	}
	c.scalar(f, v, path)
}

func (c *ruleCheck) scalar(f Field, v any, path string) {
	switch f.Type {
	case TypeString, TypeText:
		if s, ok := v.(string); ok {
			c.text(f, s, path)
		}
	case TypeRichText:
		c.richText(f, v, path)
	case TypeNumber:
		if n, ok := v.(float64); ok {
			c.number(f, n, path)
		}
	case TypeDate, TypeDateTime:
		if s, ok := v.(string); ok {
			c.date(f, s, path)
		}
	case TypeEnum:
		c.choice(f, v, path)
	case TypeAsset:
		c.eachAsset(f, v, path)
	case TypeLink:
		c.link(f, v, path)
	case TypeNavigation:
		c.navigation(f, v, path)
	case TypeReference:
		c.reference(f, v, path)
	case TypeMediaEmbed:
		c.site(f, v, path)
	case TypeBlocks:
		c.blocks(f, v, path)
	case TypeComponent:
		c.component(f, v, path)
	case TypeArray:
		if arr, ok := v.([]any); ok && len(f.Of) > 0 {
			for i, el := range arr {
				if obj, ok := el.(map[string]any); ok {
					c.fields(f.Of, obj, fmt.Sprintf("%s[%d]", path, i))
				}
			}
		}
	}
}

func (c *ruleCheck) text(f Field, s, path string) {
	n := utf8.RuneCountInString(s) // characters, not bytes (US-R223)
	if f.MinLength != nil && n < *f.MinLength {
		c.add(path, f.Name, "minLength", "is shorter than %d characters", *f.MinLength)
	}
	if f.MaxLength != nil && n > *f.MaxLength {
		c.add(path, f.Name, "maxLength", "is longer than %d characters", *f.MaxLength)
	}
	if f.Pattern != "" {
		if re, err := compilePattern(f.Pattern); err == nil && !re.MatchString(s) {
			c.add(path, f.Name, "pattern", "does not match the pattern %s", f.Pattern)
		}
	}
	if f.Format == "email" && !validEmail(s) {
		c.add(path, f.Name, "format", "must be an email address")
	}
}

func (c *ruleCheck) number(f Field, n float64, path string) {
	if f.Min != nil && n < *f.Min {
		c.add(path, f.Name, "min", "is below %v", *f.Min)
	}
	if f.Max != nil && n > *f.Max {
		c.add(path, f.Name, "max", "is above %v", *f.Max)
	}
	if f.Integer && n != float64(int64(n)) {
		c.add(path, f.Name, "integer", "must be a whole number")
	}
}

// dayOf reads the calendar day of a date, or the day an RFC 3339 timestamp
// falls on in a time zone; nil is UTC.
func dayOf(s string, zone *time.Location) (time.Time, bool) {
	if d, err := time.Parse(time.DateOnly, s); err == nil {
		return d, true
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		if zone == nil {
			zone = time.UTC
		}
		y, m, d := t.In(zone).Date()
		return time.Date(y, m, d, 0, 0, 0, 0, time.UTC), true
	}
	return time.Time{}, false
}

func (c *ruleCheck) date(f Field, s, path string) {
	d, ok := dayOf(s, c.opt.Zone)
	if !ok {
		return
	}
	if e, ok := dayOf(f.Earliest, nil); ok && d.Before(e) {
		c.add(path, f.Name, "earliest", "is before %s", f.Earliest)
	}
	if l, ok := dayOf(f.Latest, nil); ok && d.After(l) {
		c.add(path, f.Name, "latest", "is after %s", f.Latest)
	}
}

func (c *ruleCheck) choice(f Field, v any, path string) {
	var picked []string
	switch t := v.(type) {
	case string:
		picked = []string{t}
	case []any:
		for _, el := range t {
			if s, ok := el.(string); ok {
				picked = append(picked, s)
			}
		}
	}
	seen := map[string]bool{}
	for _, s := range picked {
		if !c.isChoice(f, s) {
			c.add(path, f.Name, "choice", "has %q, which is not one of the choices", s)
		}
		if seen[s] {
			c.add(path, f.Name, "choice", "repeats %q", s)
		}
		seen[s] = true
	}
}

// isChoice reports whether s is one of the field's choices: its options, or
// the entries of the list it names. Without lookups a list cannot be read,
// so every value of a list field passes.
func (c *ruleCheck) isChoice(f Field, s string) bool {
	if f.List == "" {
		return containsString(f.Options, s)
	}
	return c.opt.Lookups == nil || c.opt.Lookups.ListHas(f.List, s)
}

// fileCount checks how many files a field for several holds (US-R228). Numbers
// that no list can meet are not a rule: they were stored when nothing read them.
func (c *ruleCheck) fileCount(f Field, v any, path string) {
	fewest, most := 0, math.MaxInt
	if f.MinItems != nil {
		fewest = *f.MinItems
	}
	if f.MaxItems != nil {
		most = *f.MaxItems
	}
	if !f.Multiple || most < 0 || fewest > most {
		return
	}
	n := 0
	list, ok := v.([]any)
	if !ok {
		list = []any{v}
	}
	for _, el := range list {
		if id, _ := assetValue(el); id != "" {
			n++
		}
	}
	if n < fewest {
		c.add(path, f.Name, "minItems", "needs more files: %d missing (at least %d)", fewest-n, fewest)
	}
	if n > most {
		c.add(path, f.Name, "maxItems", "has too many files: %d over (at most %d)", n-most, most)
	}
}

func (c *ruleCheck) eachAsset(f Field, v any, path string) {
	c.fileCount(f, v, path)
	if arr, ok := v.([]any); ok {
		for i, el := range arr {
			c.asset(f, el, fmt.Sprintf("%s[%d]", path, i))
		}
		return
	}
	c.asset(f, v, path)
}

// assetValue reads an asset value: an id, or {asset, alt}.
func assetValue(v any) (id string, fieldAlt bool) {
	switch t := v.(type) {
	case string:
		return t, false
	case map[string]any:
		id, _ = t["asset"].(string)
		switch alt := t["alt"].(type) {
		case string:
			fieldAlt = strings.TrimSpace(alt) != ""
		case map[string]any:
			fieldAlt = len(alt) > 0
		}
	}
	return id, fieldAlt
}

func (c *ruleCheck) asset(f Field, v any, path string) {
	id, fieldAlt := assetValue(v)
	if id == "" || c.opt.Lookups == nil {
		return
	}
	kind, hasAlt, ok := c.opt.Lookups.Asset(id)
	if !ok {
		c.add(path, f.Name, "reference", "points to a file that no longer exists")
		return
	}
	kinds := f.AssetKinds
	// An unknown kind ("") is a file the server cannot classify: no rule fires.
	if kind != "" && len(kinds) > 0 && !containsString(kinds, kind) {
		c.add(path, f.Name, "assetKind", "takes only %s", strings.Join(kinds, ", "))
	}
	// The project rule is a floor; a field can only add to it (US-R229).
	if kind == AssetImages && (f.RequireAlt || c.opt.ProjectRequiresAlt) && !fieldAlt && !hasAlt {
		c.add(path, f.Name, "alt", "needs alt text")
		p := &c.problems[len(c.problems)-1]
		p.Asset, p.Advice = id, !f.RequireAlt
	}
}

func (c *ruleCheck) link(f Field, v any, path string) {
	obj, ok := v.(map[string]any)
	if !ok {
		return
	}
	kind, _ := obj["kind"].(string)
	target, _ := obj["target"].(string)
	if !containsString(LinkKindsOf(f), kind) {
		c.add(path, f.Name, "linkKind", "may not link to a %s", kind)
		return
	}
	if strings.TrimSpace(target) == "" {
		if f.Required && !c.opt.SkipRequired {
			c.add(path, f.Name, "required", "is required")
		}
		return
	}
	if nt, _ := obj["newTab"].(bool); nt && !f.NewTab {
		c.add(path, f.Name, "linkTarget", "may not open in a new tab")
	}
	switch kind {
	case LinkURL:
		if !validURL(Field{}, target) {
			c.add(path, f.Name, "linkTarget", "must be a web address starting with http:// or https://")
		}
	case LinkEmail:
		if !validEmail(target) {
			c.add(path, f.Name, "linkTarget", "must be an email address")
		}
	case LinkPage:
		// The site leaves an item of a navigation out while its page is gone
		// (US-R152), so that is no problem of the navigation.
		if c.opt.Lookups != nil && c.item == "" {
			if _, ok := c.opt.Lookups.Document(target); !ok {
				c.add(path, f.Name, "linkTarget", "links to a page that no longer exists")
			}
		}
	case LinkAsset:
		if c.opt.Lookups != nil {
			if _, _, ok := c.opt.Lookups.Asset(target); !ok {
				c.add(path, f.Name, "linkTarget", "links to a file that no longer exists")
			}
		}
	}
}

// LinkKindsOf returns what a link field may point to: its setting, or pages
// and web addresses when unset (US-R234).
func LinkKindsOf(f Field) []string {
	if len(f.LinkKinds) > 0 {
		return f.LinkKinds
	}
	return []string{LinkPage, LinkURL}
}

// RefsOf returns the content types a reference may point to.
func RefsOf(f Field) []string {
	if len(f.Refs) > 0 {
		return f.Refs
	}
	if f.Ref != "" {
		return []string{f.Ref}
	}
	return nil
}

func (c *ruleCheck) reference(f Field, v any, path string) {
	if arr, ok := v.([]any); ok && f.Multiple {
		one := f
		one.Multiple = false
		for i, el := range arr {
			c.reference(one, el, fmt.Sprintf("%s[%d]", path, i))
		}
		return
	}
	id, ok := v.(string)
	if !ok || c.opt.Lookups == nil {
		return
	}
	typ, ok := c.opt.Lookups.Document(id)
	if !ok {
		c.add(path, f.Name, "reference", "points to a document that no longer exists")
		return
	}
	if refs := RefsOf(f); len(refs) > 0 && !containsString(refs, typ) {
		c.add(path, f.Name, "reference", "may only point to %s", strings.Join(refs, ", "))
	}
}

func (c *ruleCheck) site(f Field, v any, path string) {
	if len(f.Sites) == 0 {
		return // no list: any provider Resotone can embed
	}
	embed, err := normalizeEmbed(v)
	if err != nil {
		return
	}
	raw, _ := embed["url"].(string)
	u, err := url.Parse(raw)
	if err != nil || !siteAllowed(f.Sites, u.Hostname()) {
		c.add(path, f.Name, "site", "is from a site that is not allowed (%s)", strings.Join(f.Sites, ", "))
	}
}

// siteAllowed matches a host against allowed sites: the site itself and any
// subdomain of it (www.youtube.com matches youtube.com), case-insensitively.
func siteAllowed(sites []string, host string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	for _, s := range sites {
		s = strings.ToLower(strings.TrimSpace(s))
		if host == s || strings.HasSuffix(host, "."+s) {
			return true
		}
	}
	return false
}

func (c *ruleCheck) blocks(f Field, v any, path string) {
	arr, ok := v.([]any)
	if !ok {
		return
	}
	if f.MinItems != nil && len(arr) < *f.MinItems {
		c.add(path, f.Name, "minItems", "needs at least %d components", *f.MinItems)
	}
	if f.MaxItems != nil && len(arr) > *f.MaxItems {
		c.add(path, f.Name, "maxItems", "takes at most %d components", *f.MaxItems)
	}
	allow := toSet(f.Allow)
	for i, el := range arr {
		blk, ok := el.(map[string]any)
		if !ok {
			continue
		}
		c.nested(f, blk, fmt.Sprintf("%s[%d]", path, i), func(bt string) bool { return allow[bt] }, "is not allowed here")
	}
}

func (c *ruleCheck) component(f Field, v any, path string) {
	blk, ok := v.(map[string]any)
	if !ok {
		return
	}
	c.nested(f, blk, path, func(bt string) bool { return bt == f.Component }, "must be a "+f.Component)
}

// nested checks one component inside a field: that it is allowed and known,
// then the rules of its own fields.
func (c *ruleCheck) nested(f Field, blk map[string]any, path string, allowed func(string) bool, refusal string) {
	bt, _ := blk["_type"].(string)
	def, known := c.r.Block(bt)
	switch {
	case !known:
		c.add(path, f.Name, "unknownComponent", "holds %q, which is not a component of this project", bt)
	case !allowed(bt):
		c.add(path, f.Name, "notAllowed", "holds %q, which %s", bt, refusal)
	default:
		if c.within == nil {
			c.within = map[string]int{}
		}
		c.within[bt]++
		c.fields(def.Fields, blk, path)
		c.within[bt]--
	}
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sortStrings(keys)
	return keys
}
