package schema

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"

	"github.com/google/uuid"
)

// Kind is what a component is for (redesign §4.10).
type Kind string

const (
	// KindContentType can be a document of its own.
	KindContentType Kind = "content_type"
	// KindGlobal has one document per project, edited in Global settings.
	KindGlobal Kind = "global"
	// KindNestable goes inside other components (a block).
	KindNestable Kind = "nestable"
	// KindUniversal is both a content type and nestable.
	KindUniversal Kind = "universal"
)

// Kinds lists every kind in the order Studio groups them.
var Kinds = []Kind{KindContentType, KindGlobal, KindNestable, KindUniversal}

// Valid reports whether k is one of the four kinds.
func (k Kind) Valid() bool {
	switch k {
	case KindContentType, KindGlobal, KindNestable, KindUniversal:
		return true
	}
	return false
}

// IsDocument reports whether a component of this kind can be a document.
func (k Kind) IsDocument() bool {
	return k == KindContentType || k == KindGlobal || k == KindUniversal
}

// IsNestable reports whether a component of this kind can sit inside another.
func (k Kind) IsNestable() bool { return k == KindNestable || k == KindUniversal }

// Component is one entry of a project's content model, as stored in the
// database (resonans_app.components) and edited in Studio. A project's
// components are its whole schema; none is compiled into the server.
type Component struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	Kind Kind      `json:"kind"`
	// Fields in the order editors see them. A field with Removed set is kept
	// only so its stored values survive (US-R243): it is in no form, no
	// schema and no delivery, and it can be restored.
	Fields []Field `json:"fields"`
	// ListColumns are the columns of the document list for this type.
	ListColumns []string `json:"listColumns,omitempty"`
	// LiveName is the name the site still asks for a renamed global component
	// by, until its document is published again; "" when that is Name.
	LiveName string `json:"liveName,omitempty"`
	// Version is bumped on every change; a save names the version it read.
	Version int `json:"version"`
}

// ActiveFields returns the fields that are not removed.
func (c Component) ActiveFields() []Field { return activeFields(c.Fields) }

func activeFields(fields []Field) []Field {
	out := make([]Field, 0, len(fields))
	for _, f := range fields {
		if !f.Removed {
			out = append(out, f)
		}
	}
	return out
}

// Source yields the registry of one project. The registry is built from the
// project's components; a project without components has an empty registry,
// not an error.
type Source interface {
	Registry(ctx context.Context, project uuid.UUID) (*Registry, error)
}

// Static is a Source that answers every project with the same registry. It is
// for tests and one-shot tools that already hold a registry.
type Static struct{ R *Registry }

// Registry returns the one registry.
func (s Static) Registry(context.Context, uuid.UUID) (*Registry, error) { return s.R, nil }

// Empty returns a registry with no components.
func Empty() *Registry {
	return &Registry{docTypes: map[string]DocType{}, blocks: map[string]BlockType{}, removed: map[string]map[string]bool{}}
}

// Build makes a registry from a project's components. It does not check the
// field settings (CheckComponents does that when a component is saved), so a
// project whose stored model has drifted still loads: a document is flagged,
// never made unreadable (US-R209). Its types have each default in the form it is
// filled in with, so an editor that fills one in need not know how it is typed.
func Build(components []Component) *Registry {
	r := Empty()
	for _, c := range components {
		active := c.ActiveFields()
		for i, f := range active {
			active[i].Default = defaultOf(f)
		}
		if c.Kind.IsDocument() {
			dt := DocType{
				Type:      c.Name,
				Fields:    active,
				List:      ListConfig{Columns: c.ListColumns},
				Singleton: c.Kind == KindGlobal,
				Kind:      c.Kind,
			}
			if dt.Singleton {
				dt.Slug = SingletonSlug(c.Name)
			}
			r.docTypes[c.Name] = dt
		}
		if c.Kind.IsNestable() {
			r.blocks[c.Name] = BlockType{Name: c.Name, Fields: active, Kind: c.Kind}
		}
		for _, f := range c.Fields {
			if f.Removed {
				r.markRemoved(c.Name, f.Name)
			}
		}
		r.components = append(r.components, c)
	}
	return r
}

// DeliveredName is the name the delivery API gives documents of type typ: the
// name a renamed global component had, until it is published again (US-R154).
func (r *Registry) DeliveredName(typ string) string {
	if r == nil {
		return typ
	}
	for _, c := range r.components {
		if c.Name == typ && c.Kind == KindGlobal && c.LiveName != "" {
			return c.LiveName
		}
	}
	return typ
}

// AskedType is the type whose documents a site asks for by name. Until a
// renamed global component is published again its old name finds it, and its
// new one nothing: the answer is then the old name, a type with no documents.
// A draft is found by both names.
func (r *Registry) AskedType(name string, draft bool) string {
	if r == nil {
		return name
	}
	for _, c := range r.components {
		if c.Kind != KindGlobal || c.LiveName == "" {
			continue
		}
		switch name {
		case c.LiveName:
			return c.Name
		case c.Name:
			if !draft {
				return c.LiveName
			}
		}
	}
	return name
}

func (r *Registry) markRemoved(owner, field string) {
	if r.removed == nil {
		r.removed = map[string]map[string]bool{}
	}
	if r.removed[owner] == nil {
		r.removed[owner] = map[string]bool{}
	}
	r.removed[owner][field] = true
}

// isRemoved reports whether owner had a field of that name that was removed:
// its stored values are kept, so a body that still holds them is valid.
func (r *Registry) isRemoved(owner, field string) bool { return r.removed[owner][field] }

// Components returns the components the registry was built from, in their
// stored order. A registry loaded from YAML (tests, the dev seed) has none.
func (r *Registry) Components() []Component { return r.components }

// Name rules (US-R210). One rule for components and fields: a letter, then
// letters, digits or underscores, at most 64 characters. camelCase and
// snake_case are both accepted, because existing models use both.
var nameRE = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,63}$`)

// globalNameRE is nameRE with dashes: a site asks for global settings and
// navigations by name in an address, where "top-menu" is usual (US-R153).
var globalNameRE = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]{0,63}$`)

// ErrNameRequired and ErrNameInvalid are the two ways a technical name is
// refused before uniqueness is checked; ErrNameReserved names a word the
// delivery API uses for its own routes.
var (
	ErrNameRequired = errors.New("a name is required")
	ErrNameInvalid  = errors.New("a name starts with a letter and has only letters, digits and underscores, at most 64 characters")
	ErrNameReserved = errors.New("the name is reserved")
	// ErrGlobalNameInvalid is ErrNameInvalid for a global component.
	ErrGlobalNameInvalid = errors.New("a name starts with a letter and has only letters, digits, dashes and underscores, at most 64 characters")
)

// reservedComponentNames are path segments of /delivery/v1 that a content type
// of the same name would be shadowed by.
var reservedComponentNames = map[string]bool{"schema": true, "preview": true, "singleton": true, "documents": true}

// CheckName reports whether s is a valid technical name.
func CheckName(s string) error {
	if s == "" {
		return ErrNameRequired
	}
	if !nameRE.MatchString(s) {
		return ErrNameInvalid
	}
	return nil
}

// CheckComponentName is CheckName plus the reserved words; a global
// component's name may have dashes too.
func CheckComponentName(s string, kind Kind) error {
	if kind == KindGlobal && s != "" {
		if !globalNameRE.MatchString(s) {
			return ErrGlobalNameInvalid
		}
	} else if err := CheckName(s); err != nil {
		return err
	}
	if reservedComponentNames[s] {
		return fmt.Errorf("%w: %q is used by the delivery API", ErrNameReserved, s)
	}
	return nil
}

type registryKey struct{}

// WithRegistry stores the request's project registry on the context, so the
// handlers of one request read one model.
func WithRegistry(ctx context.Context, r *Registry) context.Context {
	return context.WithValue(ctx, registryKey{}, r)
}

// FromContext returns the registry WithRegistry stored, or an empty one.
func FromContext(ctx context.Context) *Registry {
	if r, ok := ctx.Value(registryKey{}).(*Registry); ok && r != nil {
		return r
	}
	return Empty()
}

// Model returns the project's components: the ones the registry was built
// from, or, for a registry loaded from YAML, components made from its
// doc-types (content types; singletons Global) and blocks (nestable).
// Removed fields are left out. Sorted by name, then kind.
func (r *Registry) Model() []Component {
	var out []Component
	if len(r.components) > 0 {
		for _, c := range r.components {
			c.Fields = c.ActiveFields()
			out = append(out, c)
		}
	} else {
		for _, dt := range r.DocTypes() {
			kind := KindContentType
			if dt.Singleton {
				kind = KindGlobal
			}
			out = append(out, Component{Name: dt.Type, Kind: kind, Fields: dt.Fields, ListColumns: dt.List.Columns, Version: 1})
		}
		for _, b := range r.Blocks() {
			out = append(out, Component{Name: b.Name, Kind: KindNestable, Fields: b.Fields, Version: 1})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].Kind < out[j].Kind
	})
	return out
}
