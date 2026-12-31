package activity

import (
	"encoding/json"
	"errors"
	"maps"
	"net/url"
	"slices"
	"time"

	"github.com/google/uuid"
)

// ErrUnknownMember is a filter on somebody who is not a member.
var ErrUnknownMember = errors.New("no such member")

// Kinds are the kinds the entries of a scope can have.
func Kinds(s Scope) []Kind {
	if s == InOrganisation {
		return []Kind{Projects, People, Organisation}
	}
	return []Kind{Pages, Comments, Media, Components, Webhooks, People, Settings}
}

// ParseQuery reads the filters and the cursor of a request for the entries of
// place. Its error is written for the caller.
func ParseQuery(v url.Values, place Place) (Query, error) {
	q := Query{Place: place, Kind: Kind(v.Get("kind"))}
	if q.Kind != "" && !slices.Contains(Kinds(place.scope), q.Kind) {
		return q, errors.New("kind is not one of the kinds of activity")
	}
	if s := v.Get("member"); s != "" {
		id, err := uuid.Parse(s)
		if err != nil || id == uuid.Nil {
			return q, errors.New("member must be the id of a member")
		}
		q.Person = id
	}
	if s := v.Get("cursor"); s != "" {
		c, err := ParseCursor(s)
		if err != nil {
			return q, err
		}
		q.Before = &c
	}
	return q, nil
}

// Answer is a page as the API answers it, for a project and an organisation.
type Answer struct {
	Entries    []View  `json:"entries"`
	NextCursor *string `json:"nextCursor"`
	// TimeZone is where the days of the page begin and end.
	TimeZone string `json:"timeZone"`
	// DaysKept is how long the installation keeps an entry, 0 for ever.
	DaysKept int `json:"daysKept"`
}

// View is a row of the feed.
type View struct {
	ID     uuid.UUID `json:"id"`
	At     time.Time `json:"at"`
	Action string    `json:"action"`
	Kind   Kind      `json:"kind"`
	// Count is how many entries the row stands for.
	Count   int                        `json:"count"`
	Actor   ActorView                  `json:"actor"`
	Target  TargetView                 `json:"target"`
	Details map[string]json.RawMessage `json:"details"`
	// Pages are the pages a failed call told of that still exist.
	Pages []PageName `json:"pages,omitempty"`
}

// ActorView is who made a change. Person is nil for the server, and for
// somebody who is no longer a member.
type ActorView struct {
	Type   ActorKind   `json:"type"`
	Person *PersonName `json:"person"`
}

// PersonName is a member, by name.
type PersonName struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

// PageName is a page, by the title it has today.
type PageName struct {
	ID    uuid.UUID `json:"id"`
	Title string    `json:"title"`
}

// TargetView is what a change was made to.
type TargetView struct {
	Type string    `json:"type"`
	ID   uuid.UUID `json:"id"`
	// Title is a page's or a person's today. Another thing, and a page that is
	// gone, has the one it had then.
	Title string `json:"title"`
	// Exists is false for what is gone or in the bin.
	Exists bool `json:"exists"`
	Thing
}

// Thing is what is known today about the target of an entry.
type Thing struct {
	// Name is the technical name that addresses a component, a list or a tag.
	Name string `json:"name,omitempty"`
	// Subtype is a page's content type, and what a webhook sends.
	Subtype string `json:"subtype,omitempty"`
	// Status, ScheduledAt and ScheduleFailed are a page's, as in the page tree.
	Status         string     `json:"status,omitempty"`
	ScheduledAt    *time.Time `json:"scheduledAt,omitempty"`
	ScheduleFailed bool       `json:"scheduleFailed,omitempty"`
	// Inviter is who made an invitation, by name, while they are a member.
	Inviter string `json:"inviter,omitempty"`
	// Now is the title it has today, "" to show the entry's.
	Now string `json:"-"`
}

// Things are the targets of a page of entries that exist, by type and id.
type Things map[string]map[uuid.UUID]Thing

// Targets are the ids a page of entries needs looked up, by type.
func (p Page) Targets() map[string][]uuid.UUID {
	seen := map[string]map[uuid.UUID]bool{}
	add := func(typ string, ids ...uuid.UUID) {
		if len(ids) > 0 && seen[typ] == nil {
			seen[typ] = map[uuid.UUID]bool{}
		}
		for _, id := range ids {
			seen[typ][id] = true
		}
	}
	for _, g := range p.Rows {
		add(g.TargetType, g.Target)
		add(DocumentPublished.def.TargetType, g.calledAbout()...)
	}
	out := map[string][]uuid.UUID{}
	for typ, ids := range seen {
		out[typ] = slices.Collect(maps.Keys(ids))
	}
	return out
}

// calledAbout is the pages in the entry of a failed call.
func (r *Row) calledAbout() []uuid.UUID {
	var d CallFailed
	if r.Action != WebhookFailed.Name() || json.Unmarshal(r.Details, &d) != nil {
		return nil
	}
	return d.Pages
}

// Answer is p as the API answers it, but for the days kept. people are the
// members by name.
func (p Page) Answer(people map[uuid.UUID]string, things Things, zone *time.Location) Answer {
	out := Answer{Entries: make([]View, len(p.Rows)), TimeZone: zone.String()}
	for i := range p.Rows {
		out.Entries[i] = p.Rows[i].view(people, things)
	}
	if p.Next != nil {
		next := p.Next.String()
		out.NextCursor = &next
	}
	return out
}

func (g *Group) view(people map[uuid.UUID]string, things Things) View {
	v := View{
		ID: g.ID, At: g.At.UTC(), Action: g.Action, Kind: g.Kind, Count: g.Count, Actor: ActorView{Type: g.Actor},
		Target: TargetView{Type: g.TargetType, ID: g.Target, Title: g.Title}, Details: map[string]json.RawMessage{},
	}
	if name, ok := people[g.Person]; ok {
		v.Actor.Person = &PersonName{ID: g.Person, Name: name}
	}
	if g.TargetType == MemberAdded.def.TargetType {
		v.Target.Title, v.Target.Exists = people[g.Target], has(people, g.Target)
	} else if thing, ok := things[g.TargetType][g.Target]; ok {
		v.Target.Exists, v.Target.Thing = true, thing
		if thing.Now != "" {
			v.Target.Title = thing.Now
		}
	}
	// The details were written by newEntry; none is better than no feed.
	_ = json.Unmarshal(g.Details, &v.Details)
	delete(v.Details, "pages")
	for _, id := range g.calledAbout() {
		if page, ok := things[DocumentPublished.def.TargetType][id]; ok {
			v.Pages = append(v.Pages, PageName{ID: id, Title: page.Now})
		}
	}
	return v
}

func has[K comparable, V any](m map[K]V, k K) bool {
	_, ok := m[k]
	return ok
}
