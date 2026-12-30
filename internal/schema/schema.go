// Package schema is the Resotone content schema-registry. A project's content
// model is its components, stored in the database (resonans_app.components)
// and turned into a Registry per project by Build (M3: no compiled built-in
// types). Load still reads the older YAML form, for tests and the dev seed. The registry
// drives (a) storage validation of a document's JSONB body (validate.go) and
// (b) editor-UI generation — the editor renders forms + the block palette FROM
// this registry, which is why the registry is the M5 content-enabler and the
// hard prerequisite for the Fase 4 editor.
//
// Resotone is broad and content-type-agnostic: the course types (course,
// module, lesson) are one set of schemas; blog (post) + marketing (page) are
// others. The block library is shared across all doc-types; each doc-type's
// blocks field declares an `allow` list, so one library yields the right blocks
// per domain.
package schema

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/30blackbirds/resotone/internal/lists"
)

// FieldType enumerates the supported field kinds.
type FieldType string

const (
	TypeString    FieldType = "string"
	TypeText      FieldType = "text"
	TypeRichText  FieldType = "richtext"
	TypeNumber    FieldType = "number"
	TypeBoolean   FieldType = "boolean"
	TypeAsset     FieldType = "asset"     // reference to a media asset
	TypeReference FieldType = "reference" // reference to another document (Ref = target type)
	TypeBlocks    FieldType = "blocks"    // ordered block array (Allow = permitted block types)
	TypeArray     FieldType = "array"     // repeated object (Of = element sub-fields)
	TypeDate      FieldType = "date"      // calendar date string, YYYY-MM-DD
	TypeDateTime  FieldType = "datetime"  // RFC 3339 timestamp string
	TypeURL       FieldType = "url"       // absolute http/https URL string
	TypeEnum      FieldType = "enum"      // string restricted to Options
	// TypeMediaEmbed is a media link from an allow-listed provider. Written as
	// a pasted URL or iframe snippet, stored and delivered as
	// {provider,id,url,options} (internal/mediaembed).
	TypeMediaEmbed FieldType = "mediaEmbed"
	// TypeLink is a link to a page of the project, a web address, an email
	// address or a file: {kind, target, newTab}.
	TypeLink FieldType = "link"
	// TypeComponent holds exactly one component of the type named in
	// Field.Component (redesign: "Component: <name>").
	TypeComponent FieldType = "component"
	// TypeNavigation is a menu's items (US-R152): an ordered list of
	// {_key, label, link}, where link is a TypeLink value to a page or a web
	// address. A navigation component has one such field (NavigationField).
	TypeNavigation FieldType = "navigation"
)

// Field describes one field of a doc-type or block.
// json tags are camelCase: the schema is served at GET /api/v1/schema and
// consumed by the Studio editor (+ any external schema client), which expects
// the same casing as the rest of the API + the YAML source. Without them Go
// marshals PascalCase field names and the schema-driven editor can't match types.
type Field struct {
	Name     string    `yaml:"name" json:"name"`
	Type     FieldType `yaml:"type" json:"type"`
	I18n     bool      `yaml:"i18n" json:"i18n,omitempty"`         // field-level translation: value keyed by locale
	Required bool      `yaml:"required" json:"required,omitempty"` // must be present on a document
	Allow    []string  `yaml:"allow" json:"allow,omitempty"`       // blocks: permitted block type names
	Ref      string    `yaml:"ref" json:"ref,omitempty"`           // reference: target doc-type
	Of       []Field   `yaml:"of" json:"of,omitempty"`             // array: element sub-fields
	Items    FieldType `yaml:"items" json:"items,omitempty"`       // array: scalar element kind ("string") instead of Of
	Options  []string  `yaml:"options" json:"options,omitempty"`   // enum: allowed values; array of strings: allowed items
	// OptionNames is what editors see instead of an option's value: by option,
	// then by language. A missing name is the main language's, then the value.
	OptionNames map[string]map[string]string `yaml:"optionNames" json:"optionNames,omitempty"`
	List        string                       `yaml:"list" json:"list,omitempty"`       // enum: takes its values from this project list instead of Options
	Schemes     []string                     `yaml:"schemes" json:"schemes,omitempty"` // url: allowed schemes (default http, https)
	Hosts       []string                     `yaml:"hosts" json:"hosts,omitempty"`     // url: exact host or "*.example.com"
	Pattern     string                       `yaml:"pattern" json:"pattern,omitempty"` // string: anchored RE2 the value must match
	Format      string                       `yaml:"format" json:"format,omitempty"`   // string: named format ("email")

	// Settings added with components in the database (M3). All optional; the
	// rules they set are checked when a document is published (US-R244).
	Label   string          `yaml:"label" json:"label,omitempty"` // what editors see; default from the name
	Help    string          `yaml:"help" json:"help,omitempty"`   // shown under the field
	Default json.RawMessage `yaml:"-" json:"default,omitempty"`   // filled in on new documents

	MinLength *int     `yaml:"minLength" json:"minLength,omitempty"` // text, textarea: in characters
	MaxLength *int     `yaml:"maxLength" json:"maxLength,omitempty"` // text, textarea: in characters
	Min       *float64 `yaml:"min" json:"min,omitempty"`             // number: smallest
	Max       *float64 `yaml:"max" json:"max,omitempty"`             // number: largest
	Integer   bool     `yaml:"integer" json:"integer,omitempty"`     // number: whole numbers only

	IncludeTime bool   `yaml:"includeTime" json:"includeTime,omitempty"` // date: date and time (RFC 3339)
	Earliest    string `yaml:"earliest" json:"earliest,omitempty"`       // date: YYYY-MM-DD
	Latest      string `yaml:"latest" json:"latest,omitempty"`           // date: YYYY-MM-DD

	Formatting []string `yaml:"formatting" json:"formatting,omitempty"` // richtext: allowed formatting

	AssetKinds []string `yaml:"assetKinds" json:"assetKinds,omitempty"` // asset: images, videos, audio, documents
	RequireAlt bool     `yaml:"requireAlt" json:"requireAlt,omitempty"` // asset: alt text required
	Multiple   bool     `yaml:"multiple" json:"multiple,omitempty"`     // asset: a gallery; enum: several choices
	Display    string   `yaml:"display" json:"display,omitempty"`       // enum: dropdown, radio, checkboxes

	MinItems *int `yaml:"minItems" json:"minItems,omitempty"` // blocks, asset with several files: fewest
	MaxItems *int `yaml:"maxItems" json:"maxItems,omitempty"` // blocks, asset with several files: most

	Component string   `yaml:"component" json:"component,omitempty"` // component: the one component
	Refs      []string `yaml:"refs" json:"refs,omitempty"`           // reference: allowed content types
	LinkKinds []string `yaml:"linkKinds" json:"linkKinds,omitempty"` // link: page, url, email, asset
	NewTab    bool     `yaml:"newTab" json:"newTab,omitempty"`       // link: may open in a new tab
	Sites     []string `yaml:"sites" json:"sites,omitempty"`         // mediaEmbed: allowed hosts

	// How the field sits in the editor (M8). None of them changes what is
	// stored or delivered.
	Group      string `yaml:"group" json:"group,omitempty"`           // the tab it is under; "" is Content (US-R238)
	Width      string `yaml:"width" json:"width,omitempty"`           // full (the default) or half (US-R239)
	UseAsTitle bool   `yaml:"useAsTitle" json:"useAsTitle,omitempty"` // names the component in lists (US-R240)
	ShowWhen   string `yaml:"showWhen" json:"showWhen,omitempty"`     // shown only when this field is filled in (US-R241)

	// Removed marks a deleted field whose stored values are kept (US-R243).
	Removed bool `yaml:"-" json:"removed,omitempty"`
}

// ListConfig declares which columns the editor's document list shows for a type.
type ListConfig struct {
	Columns []string `yaml:"columns" json:"columns,omitempty"`
}

// DocType is a content type (course, lesson, page, post, ...).
type DocType struct {
	Type   string     `yaml:"type" json:"type"`
	Fields []Field    `yaml:"fields" json:"fields"`
	List   ListConfig `yaml:"list" json:"list"`
	// Singleton: the type has exactly one document per tenant, at a fixed slug
	// (SingletonSlug). Site settings, an about page.
	Singleton bool `yaml:"singleton" json:"singleton,omitempty"`
	// Slug is the singleton's fixed slug, served so an editor need not derive it.
	Slug string `yaml:"-" json:"slug,omitempty"`
	// Kind is the component kind it was built from ("" when loaded from YAML).
	Kind Kind `yaml:"-" json:"kind,omitempty"`
}

// SingletonSlug is the fixed slug of a singleton type's one document: the type
// name lower-cased, with every run of other characters turned into one hyphen
// (siteSettings -> sitesettings, about_page -> about-page).
func SingletonSlug(docType string) string {
	var b strings.Builder
	hyphen := false
	for _, r := range strings.ToLower(docType) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			if hyphen && b.Len() > 0 {
				b.WriteByte('-')
			}
			hyphen = false
			b.WriteRune(r)
			continue
		}
		hyphen = true
	}
	return b.String()
}

// BlockType is a reusable content block (rich-text, video-embed, hero, ...).
type BlockType struct {
	Name   string  `yaml:"name" json:"name"`
	Fields []Field `yaml:"fields" json:"fields"`
	Kind   Kind    `yaml:"-" json:"kind,omitempty"`
}

// Registry holds the loaded, validated schema.
type Registry struct {
	docTypes   map[string]DocType
	blocks     map[string]BlockType
	removed    map[string]map[string]bool // owner -> removed field names
	components []Component
}

// DocType looks up a doc-type by name.
func (r *Registry) DocType(name string) (DocType, bool) {
	dt, ok := r.docTypes[name]
	return dt, ok
}

// Block looks up a block type by name.
func (r *Registry) Block(name string) (BlockType, bool) {
	bt, ok := r.blocks[name]
	return bt, ok
}

// DocTypes returns all doc-types sorted by name (editor nav + schema API).
func (r *Registry) DocTypes() []DocType {
	out := make([]DocType, 0, len(r.docTypes))
	for _, dt := range r.docTypes {
		out = append(out, dt)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Type < out[j].Type })
	return out
}

// Blocks returns all block types sorted by name (editor block palette).
func (r *Registry) Blocks() []BlockType {
	out := make([]BlockType, 0, len(r.blocks))
	for _, b := range r.blocks {
		out = append(out, b)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// blockFile is the top-level shape of schema/blocks.yaml.
type blockFile struct {
	Blocks []BlockType `yaml:"blocks"`
}

// Load parses the block library (blocks.yaml) and every doc-type (types/*.yaml)
// from fsys, then checks referential consistency (block allowlists + reference
// targets resolve). It fails fast on any inconsistency.
func Load(fsys fs.FS, packs ...fs.FS) (*Registry, error) {
	r := Empty()

	raw, err := fs.ReadFile(fsys, "blocks.yaml")
	if err != nil {
		return nil, fmt.Errorf("schema: read blocks.yaml: %w", err)
	}
	var bf blockFile
	if err := yaml.Unmarshal(raw, &bf); err != nil {
		return nil, fmt.Errorf("schema: parse blocks.yaml: %w", err)
	}
	for _, b := range bf.Blocks {
		if b.Name == "" {
			return nil, fmt.Errorf("schema: block with empty name")
		}
		if _, dup := r.blocks[b.Name]; dup {
			return nil, fmt.Errorf("schema: duplicate block %q", b.Name)
		}
		r.blocks[b.Name] = b
	}

	// The base schema first, then each pack. A pack only adds doc-types: a name
	// that is already taken is a duplicate, not an override.
	for _, src := range append([]fs.FS{fsys}, packs...) {
		if err := r.loadTypes(src); err != nil {
			return nil, err
		}
	}

	if err := r.checkConsistency(); err != nil {
		return nil, err
	}
	return r, nil
}

// loadTypes reads every types/*.yaml of src into the registry.
func (r *Registry) loadTypes(src fs.FS) error {
	entries, err := fs.ReadDir(src, "types")
	if err != nil {
		return fmt.Errorf("schema: read types dir: %w", err)
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".yaml") {
			continue
		}
		raw, err := fs.ReadFile(src, "types/"+e.Name())
		if err != nil {
			return fmt.Errorf("schema: read %s: %w", e.Name(), err)
		}
		var dt DocType
		if err := yaml.Unmarshal(raw, &dt); err != nil {
			return fmt.Errorf("schema: parse %s: %w", e.Name(), err)
		}
		if dt.Type == "" {
			return fmt.Errorf("schema: %s has empty type", e.Name())
		}
		if _, dup := r.docTypes[dt.Type]; dup {
			return fmt.Errorf("schema: duplicate doc-type %q", dt.Type)
		}
		if dt.Type == "singleton" {
			// /delivery/v1/singleton/{type} would shadow this type's documents.
			return fmt.Errorf("schema: %q is a reserved doc-type name", dt.Type)
		}
		if dt.Singleton {
			dt.Slug = SingletonSlug(dt.Type)
			if dt.Slug == "" {
				return fmt.Errorf("schema: singleton %q has no usable slug (name needs a letter or digit)", dt.Type)
			}
		}
		r.docTypes[dt.Type] = dt
	}
	return nil
}

// checkConsistency verifies that every blocks-field allowlist names known blocks
// and every reference-field targets a known doc-type, recursing into array `of`
// sub-fields.
func (r *Registry) checkConsistency() error {
	for _, dt := range r.docTypes {
		if err := r.checkFields("type:"+dt.Type, dt.Fields); err != nil {
			return err
		}
	}
	for _, b := range r.blocks {
		if err := r.checkFields("block:"+b.Name, b.Fields); err != nil {
			return err
		}
	}
	return nil
}

func (r *Registry) checkFields(owner string, fields []Field) error {
	for _, f := range fields {
		switch f.Type {
		case TypeBlocks:
			if len(f.Allow) == 0 {
				return fmt.Errorf("schema: %s.%s (blocks) has empty allow list", owner, f.Name)
			}
			for _, name := range f.Allow {
				if _, ok := r.blocks[name]; !ok {
					return fmt.Errorf("schema: %s.%s allows unknown block %q", owner, f.Name, name)
				}
			}
		case TypeReference:
			if f.Ref == "" {
				return fmt.Errorf("schema: %s.%s (reference) has no ref target", owner, f.Name)
			}
			if _, ok := r.docTypes[f.Ref]; !ok {
				return fmt.Errorf("schema: %s.%s references unknown doc-type %q", owner, f.Name, f.Ref)
			}
		case TypeString:
			if err := checkStringConstraints(owner, f); err != nil {
				return err
			}
		case TypeURL:
			if err := checkURLConstraints(owner, f); err != nil {
				return err
			}
		case TypeMediaEmbed:
			if f.I18n {
				return fmt.Errorf("schema: %s.%s (mediaEmbed) cannot be i18n", owner, f.Name)
			}
		case TypeEnum:
			if err := checkEnumOptions(owner, f); err != nil {
				return err
			}
		case TypeArray:
			if err := checkArrayShape(owner, f); err != nil {
				return err
			}
			if err := r.checkFields(owner+"."+f.Name+"[]", f.Of); err != nil {
				return err
			}
		}
	}
	return nil
}

// checkEnumOptions requires a non-empty list of distinct, non-empty values.
func checkEnumOptions(owner string, f Field) error {
	if f.List != "" {
		// A list's values live in the project (internal/lists), not here, so
		// only the reference is checked; membership is the lookups' job.
		if len(f.Options) > 0 {
			return fmt.Errorf("schema: %s.%s (enum) has both options and a list", owner, f.Name)
		}
		if !lists.ValidName(f.List) {
			return fmt.Errorf("schema: %s.%s (enum) names list %q, which is not a list name", owner, f.Name, f.List)
		}
		return nil
	}
	if len(f.Options) == 0 {
		return fmt.Errorf("schema: %s.%s (enum) has no options", owner, f.Name)
	}
	seen := make(map[string]bool, len(f.Options))
	for _, o := range f.Options {
		if o == "" {
			return fmt.Errorf("schema: %s.%s (enum) has an empty option", owner, f.Name)
		}
		if seen[o] {
			return fmt.Errorf("schema: %s.%s (enum) repeats option %q", owner, f.Name, o)
		}
		seen[o] = true
	}
	return nil
}

// checkArrayShape validates the element declaration of an array field: either
// `of` (objects) or `items: string` (scalars, optionally limited to `options`).
func checkArrayShape(owner string, f Field) error {
	if f.Items == "" {
		if len(f.Options) > 0 {
			return fmt.Errorf("schema: %s.%s (array) has options but no items: string", owner, f.Name)
		}
		return nil
	}
	if f.Items != TypeString {
		return fmt.Errorf("schema: %s.%s (array) items must be string, got %q", owner, f.Name, f.Items)
	}
	if len(f.Of) > 0 {
		return fmt.Errorf("schema: %s.%s (array) cannot have both items and of", owner, f.Name)
	}
	if f.I18n {
		return fmt.Errorf("schema: %s.%s (array) items are not supported on i18n fields", owner, f.Name)
	}
	if len(f.Options) > 0 {
		return checkEnumOptions(owner, f)
	}
	return nil
}
