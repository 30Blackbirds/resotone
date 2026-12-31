package activity

import (
	"reflect"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
)

// Scope is whose entries an action makes.
type Scope int

// The scopes.
const (
	InProject Scope = iota
	InOrganisation
)

// Kind is the group an action is filtered by (US-R342).
type Kind string

// The kinds. The last two are for an organisation's entries only.
const (
	Pages        Kind = "pages"
	Comments     Kind = "comments"
	Media        Kind = "media"
	Components   Kind = "components" // with lists and tags
	Webhooks     Kind = "webhooks"
	People       Kind = "people"
	Settings     Kind = "settings" // with global settings and API keys
	Organisation Kind = "organisation"
	Projects     Kind = "projects"
)

// Audience is who may see an entry: whoever may open the page it is about.
type Audience int

// The audiences. The first four are roles in the project, each with the roles
// above it; OrgAdmins are the owners and admins of the organisation.
const (
	Everyone Audience = iota
	Publishers
	Developers
	Admins
	OrgAdmins
)

// Includes reports whether a person with role in the project is in a. Nobody is
// in OrgAdmins by a role in a project.
func (a Audience) Includes(role auth.Role) bool {
	least, ok := map[Audience]auth.Role{
		Everyone: auth.RoleViewer, Publishers: auth.RolePublisher, Developers: auth.RoleDeveloper, Admins: auth.RoleAdmin,
	}[a]
	return ok && role.AtLeast(least)
}

// Detail is one detail an action may have.
type Detail struct {
	Name string
	// See is who may see it; at least the action's own audience.
	See Audience
}

// Definition is one action in the list.
type Definition struct {
	Name       string
	Scope      Scope
	Kind       Kind
	See        Audience
	TargetType string
	Details    []Detail
}

// registry is the list; actions.go fills it.
var registry []*Definition

// Actions is every action, in the order of actions.go.
func Actions() []Definition {
	out := make([]Definition, len(registry))
	for i, d := range registry {
		out[i] = *d
		out[i].Details = slices.Clone(d.Details)
	}
	return out
}

// Named is an action on something with a title.
type Named[D any] struct{ def *Definition }

// In is the entry of the action in a project or an organisation, on target,
// which is called title now.
func (a Named[D]) In(place, target uuid.UUID, title string, details D) Entry {
	return newEntry(a.def, place, target, title, details)
}

// Name is the action's name.
func (a Named[D]) Name() string { return a.def.Name }

// Nameless is an action on something whose name an entry may not hold: a file,
// a person, an invitation.
type Nameless[D any] struct{ def *Definition }

// In is the entry of the action in a project or an organisation, on target.
func (a Nameless[D]) In(place, target uuid.UUID, details D) Entry {
	return newEntry(a.def, place, target, "", details)
}

// Name is the action's name.
func (a Nameless[D]) Name() string { return a.def.Name }

func named[D any](d Definition) Named[D] { return Named[D]{register[D](d)} }

func nameless[D any](d Definition) Nameless[D] { return Nameless[D]{register[D](d)} }

// register adds d to the list, with the fields of D as its details. The tag
// see:"developer" keeps a detail from those below that role.
func register[D any](d Definition) *Definition {
	t := reflect.TypeFor[D]()
	for i := range t.NumField() {
		name, _, _ := strings.Cut(t.Field(i).Tag.Get("json"), ",")
		see := d.See
		if t.Field(i).Tag.Get("see") == "developer" {
			see = Developers
		}
		d.Details = append(d.Details, Detail{Name: name, See: see})
	}
	registry = append(registry, &d)
	return &d
}
