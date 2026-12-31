package components

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/settings"
)

// Service is the content model's rules: what a change may do, and what it
// does to stored documents. Every change runs in one Store transaction.
type Service struct {
	Store Store
	// Changed is told after a change commits, so a cached registry of the
	// project is dropped at once (US-R208). nil is allowed.
	Changed func(project uuid.UUID)
	// Zone reads the project's time zone, nil when it has none: a default value
	// with a time is held against the earliest and latest day there, and a day
	// that gets a time gets 00:00 there. A nil func: no project has one.
	Zone func(ctx context.Context, project uuid.UUID) (*time.Location, error)
	// Languages reads the project's languages, the main one first: the one that
	// stays when a field is no longer translated. nil: there is none.
	Languages func(ctx context.Context, project uuid.UUID) ([]string, error)
}

// Usage says where a component is used (US-R206).
type Usage struct {
	// Fields are "component.field" names whose settings name it: Components
	// fields that allow it, Component fields that hold it, references to it.
	Fields []string `json:"fields"`
	// Documents is how many documents, in the bin too, are of its type or
	// hold it nested.
	Documents int `json:"documents"`
	// Unused: no field names it and no document holds it (US-R207).
	Unused bool `json:"unused"`
}

// InUseError refuses a delete while a component is used (US-R204).
type InUseError struct{ Usage Usage }

func (e *InUseError) Error() string {
	return fmt.Sprintf("components: the component is used by %d document(s) and %d field(s)", e.Usage.Documents, len(e.Usage.Fields))
}

// ConditionError refuses deleting a field while other fields are shown only
// when it is filled in (US-R243). It is an ErrCondition.
type ConditionError struct{ Fields []string }

func (e *ConditionError) Error() string {
	return fmt.Sprintf("components: %s shown only when this field is filled in; change that first", strings.Join(e.Fields, ", "))
}

// Is makes errors.Is(err, ErrCondition) hold.
func (e *ConditionError) Is(target error) bool { return target == ErrCondition }

// FieldInput is a field in a save. RenamedFrom names the field it was, when
// its technical name changes; stored values move with it (US-R218).
type FieldInput struct {
	schema.Field
	RenamedFrom string `json:"renamedFrom,omitempty"`
	// ConfirmDropped is the Confirm of the report of what a change of type,
	// Translated or shape takes out of the field (US-R219, US-R220, US-R228).
	ConfirmDropped string `json:"confirmDropped,omitempty"`
	// ConfirmRemoved is the Confirm of the report of the choices that go from
	// the field while documents use them (US-R231).
	ConfirmRemoved string `json:"confirmRemoved,omitempty"`
	// ConfirmFilled is the Confirm of the report of the documents that get the
	// component of a Component field (US-R233).
	ConfirmFilled string `json:"confirmFilled,omitempty"`
}

// SaveInput replaces a component's fields in the order given (US-R208,
// US-R215). Version is the version the client read.
type SaveInput struct {
	Version     int          `json:"version"`
	Fields      []FieldInput `json:"fields"`
	ListColumns []string     `json:"listColumns,omitempty"`
	// TimeZone is that of the person who saves. It says when a day begins where
	// the project has no time zone of its own.
	TimeZone string `json:"timeZone,omitempty"`
}

// List returns the project's components, sorted by name.
func (s *Service) List(ctx context.Context, project uuid.UUID) ([]schema.Component, error) {
	all, err := s.Store.List(ctx, project)
	if err != nil {
		return nil, err
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].Name < all[j].Name })
	return all, nil
}

// Get returns one component.
func (s *Service) Get(ctx context.Context, project, id uuid.UUID) (schema.Component, error) {
	all, err := s.Store.List(ctx, project)
	if err != nil {
		return schema.Component{}, err
	}
	return find(all, id)
}

func find(all []schema.Component, id uuid.UUID) (schema.Component, error) {
	for _, c := range all {
		if c.ID == id {
			return c, nil
		}
	}
	return schema.Component{}, ErrNotFound
}

// nameUsed reports whether another component already has the name, case
// ignored: one name means one component (US-R210). A name the site still asks
// a renamed global component for is not free either.
func nameUsed(all []schema.Component, name string, except uuid.UUID) bool {
	for _, c := range all {
		if c.ID != except && (strings.EqualFold(c.Name, name) || strings.EqualFold(c.LiveName, name)) {
			return true
		}
	}
	return false
}

// Create adds a component (US-R202), with no fields unless some are given:
// "Add navigation" creates one with its navigation field (US-R153).
func (s *Service) Create(ctx context.Context, project uuid.UUID, name string, kind schema.Kind, fields ...schema.Field) (schema.Component, error) {
	c := schema.Component{Name: name, Kind: kind, Fields: append([]schema.Field{}, fields...)}
	for i, f := range c.Fields {
		c.Fields[i] = schema.TidyChoices(f)
	}
	var out schema.Component
	inputs, err := s.settingsInputs(ctx, project)
	if err != nil {
		return out, err
	}
	err = s.change(ctx, project, func(tx Tx) error {
		all, err := tx.Components()
		if err != nil {
			return err
		}
		if err := listsAreThere(ctx, tx, project, c.Fields); err != nil {
			return err
		}
		if inputs.ListHas, err = listHas(ctx, tx, project, defaultLists(c.Fields)); err != nil {
			return err
		}
		if err := schema.CheckSettings(all, c, inputs); err != nil {
			return err
		}
		if nameUsed(all, name, uuid.Nil) {
			return ErrNameTaken
		}
		if out, err = tx.Insert(c); err != nil {
			return err
		}
		return tx.Record(created(project, out))
	})
	return out, err
}

// Rename gives a component a new name; every reference follows, in one
// transaction (US-R203): documents of its type, nested copies in documents
// and history, other components' fields that name it, enabled types.
func (s *Service) Rename(ctx context.Context, project, id uuid.UUID, name string, ifVersion int) (schema.Component, error) {
	var out schema.Component
	err := s.change(ctx, project, func(tx Tx) error {
		all, err := tx.Components()
		if err != nil {
			return err
		}
		c, err := find(all, id)
		if err != nil {
			return err
		}
		if ifVersion != 0 && ifVersion != c.Version {
			return ErrStale
		}
		old := c.Name
		if old == name {
			out = c
			return nil
		}
		if err := schema.CheckComponentName(name, c.Kind); err != nil {
			return &schema.SettingsError{Problems: []schema.SettingProblem{{Setting: "name", Message: err.Error()}}}
		}
		if nameUsed(all, name, c.ID) {
			return ErrNameTaken
		}
		for _, o := range all {
			if o.ID == c.ID {
				continue
			}
			if fields, changed := renameRefs(o.Fields, c.Kind, old, name); changed {
				o.Fields = fields
				if _, err := tx.Update(o, o.Version); err != nil {
					return err
				}
			}
		}
		if c.Kind.IsNestable() {
			if err := tx.Bodies(true, func(b content.Body) (json.RawMessage, bool, error) {
				return rewrite(b.Raw, func(v any) bool { return renameType(v, old, name) })
			}); err != nil {
				return err
			}
		}
		if c.Kind.IsDocument() {
			if err := tx.RenameType(old, name); err != nil {
				return err
			}
		}
		// A global component's one document lives at a slug made from the
		// name, so it moves with the name. The site keeps finding it by the
		// old one until the next publish (US-R154).
		if c.Kind == schema.KindGlobal {
			if err := tx.MoveSingleton(old, name); err != nil {
				return err
			}
		}
		// A component may name itself (a section that holds sections).
		c.Fields, _ = renameRefs(c.Fields, c.Kind, old, name)
		c.Name = name
		if out, err = tx.Update(c, c.Version); err != nil {
			return err
		}
		return tx.Record(renamedTo(project, out))
	})
	return out, err
}

// renameRefs points field settings that name a component at its new name.
// Which settings follow depends on what the renamed component can be.
func renameRefs(fields []schema.Field, kind schema.Kind, from, to string) ([]schema.Field, bool) {
	out := slices.Clone(fields)
	changed := false
	swap := func(list []string) []string {
		list = slices.Clone(list)
		for i, n := range list {
			if n == from {
				list[i] = to
				changed = true
			}
		}
		return list
	}
	for i := range out {
		f := &out[i]
		if kind.IsNestable() {
			f.Allow = swap(f.Allow)
			if f.Component == from {
				f.Component, changed = to, true
			}
		}
		if kind.IsDocument() {
			f.Refs = swap(f.Refs)
			if f.Ref == from {
				f.Ref, changed = to, true
			}
		}
		if len(f.Of) > 0 {
			var sub bool
			if f.Of, sub = renameRefs(f.Of, kind, from, to); sub {
				changed = true
			}
		}
	}
	return out, changed
}

// SetKind refuses: the kind is fixed after create (US-R205).
func (s *Service) SetKind(context.Context, uuid.UUID, uuid.UUID, schema.Kind) error {
	return ErrKindChange
}

// Usage says where a component is used (US-R206, US-R207).
func (s *Service) Usage(ctx context.Context, project, id uuid.UUID) (Usage, error) {
	var u Usage
	err := s.Store.Change(ctx, project, func(tx Tx) error {
		all, err := tx.Components()
		if err != nil {
			return err
		}
		c, err := find(all, id)
		if err != nil {
			return err
		}
		u, err = usage(tx, all, c)
		return err
	})
	return u, err
}

// WithUsage is a component and where it is used, as the Components list shows
// it.
type WithUsage struct {
	schema.Component
	Usage Usage `json:"usage"`
}

// ListWithUsage is List with every component's usage, so the list can mark
// the unused ones (US-R207). It counts the project's documents once.
func (s *Service) ListWithUsage(ctx context.Context, project uuid.UUID) ([]WithUsage, error) {
	out := []WithUsage{}
	err := s.Store.Change(ctx, project, func(tx Tx) error {
		all, err := tx.Components()
		if err != nil {
			return err
		}
		used, err := usages(tx, all, all)
		if err != nil {
			return err
		}
		for i, c := range all {
			out = append(out, WithUsage{Component: c, Usage: used[i]})
		}
		return nil
	})
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, err
}

func usage(tx Tx, all []schema.Component, c schema.Component) (Usage, error) {
	u, err := usages(tx, all, []schema.Component{c})
	if err != nil {
		return Usage{}, err
	}
	return u[0], nil
}

// usages says where each of the components cs is used, in the order of cs.
func usages(tx Tx, all, cs []schema.Component) ([]Usage, error) {
	held, err := tx.Held()
	if err != nil {
		return nil, err
	}
	out := make([]Usage, len(cs))
	for i, c := range cs {
		u := Usage{Fields: fieldsNaming(all, c)}
		switch h := held[c.Name]; {
		case c.Kind.IsDocument() && c.Kind.IsNestable():
			u.Documents = h.Either
		case c.Kind.IsDocument():
			u.Documents = h.AsDocument
		default:
			u.Documents = h.Inside
		}
		u.Unused = len(u.Fields) == 0 && u.Documents == 0
		out[i] = u
	}
	return out, nil
}

// fieldsNaming lists the fields whose settings name c, as "Component.field".
func fieldsNaming(all []schema.Component, c schema.Component) []string {
	out := []string{}
	for _, o := range all {
		for _, f := range o.ActiveFields() {
			if namesComponent(f, c) {
				out = append(out, o.Name+"."+f.Name)
			}
		}
	}
	sort.Strings(out)
	return out
}

// namesComponent reports whether a field's settings name the component.
func namesComponent(f schema.Field, c schema.Component) bool {
	if c.Kind.IsNestable() && (slices.Contains(f.Allow, c.Name) || f.Component == c.Name) {
		return true
	}
	if c.Kind.IsDocument() && slices.Contains(schema.RefsOf(f), c.Name) {
		return true
	}
	for _, sub := range f.Of {
		if namesComponent(sub, c) {
			return true
		}
	}
	return false
}

// Delete removes a component nobody uses. While a field names it or a
// document holds it, it is refused with the usage (US-R204): deleting it then
// would leave content that nothing describes.
func (s *Service) Delete(ctx context.Context, project, id uuid.UUID) error {
	return s.change(ctx, project, func(tx Tx) error {
		all, err := tx.Components()
		if err != nil {
			return err
		}
		c, err := find(all, id)
		if err != nil {
			return err
		}
		u, err := usage(tx, all, c)
		if err != nil {
			return err
		}
		if !u.Unused {
			return &InUseError{Usage: u}
		}
		if err := tx.Delete(id); err != nil {
			return err
		}
		return tx.Record(deleted(project, c))
	})
}

// RemoveNavigation removes a navigation for good with its one document, in the
// bin or not (US-R153). Its items are its own, so a document is no reason to
// refuse, as it is for Delete; a field that names it is.
func (s *Service) RemoveNavigation(ctx context.Context, project, id uuid.UUID) error {
	return s.change(ctx, project, func(tx Tx) error {
		all, err := tx.Components()
		if err != nil {
			return err
		}
		c, err := find(all, id)
		if err != nil {
			return err
		}
		if !c.IsNavigation() {
			return ErrNotNavigation
		}
		if fields := fieldsNaming(all, c); len(fields) > 0 {
			return &InUseError{Usage: Usage{Fields: fields}}
		}
		if err := tx.Delete(id); err != nil {
			return err
		}
		if err := tx.PurgeType(c.Name); err != nil {
			return err
		}
		return tx.Record(deleted(project, c))
	})
}

// Save replaces a component's fields (US-R208). Every existing field must be
// in the input, under its name or renamed (RenamedFrom); a field is deleted
// only with RemoveField. A change of type, Translated or shape converts the
// stored values, once the save confirms what is lost of them. A choice that
// documents use goes, and a Component field gives documents their component,
// once the save confirms that.
func (s *Service) Save(ctx context.Context, project, id uuid.UUID, in SaveInput) (schema.Component, error) {
	var out schema.Component
	in.Fields = slices.Clone(in.Fields)
	fields := make([]schema.Field, len(in.Fields))
	for i, f := range in.Fields {
		in.Fields[i].Field = schema.TidyChoices(f.Field)
		fields[i] = in.Fields[i].Field
	}
	inputs, err := s.settingsInputs(ctx, project)
	if err != nil {
		return out, err
	}
	conv, err := s.conversion(ctx, project, inputs, in.TimeZone)
	if err != nil {
		return out, err
	}
	err = s.change(ctx, project, func(tx Tx) error {
		all, err := tx.Components()
		if err != nil {
			return err
		}
		c, err := find(all, id)
		if err != nil {
			return err
		}
		if in.Version != c.Version {
			return ErrStale
		}
		// Under the lock: a value taken out of a list, or a list out of the
		// project, while this save waited is not there for it either.
		if err := listsAreThere(ctx, tx, project, newlyListed(c, in.Fields)); err != nil {
			return err
		}
		if inputs.ListHas, err = listHas(ctx, tx, project, append(defaultLists(fields), resourced(c, in.Fields)...)); err != nil {
			return err
		}
		conv.ListHas = inputs.ListHas
		next, renames, err := mergeFields(c, in.Fields)
		if err != nil {
			return err
		}
		old := c
		c.Fields = next
		if in.ListColumns != nil {
			c.ListColumns = in.ListColumns
		} else {
			c.ListColumns = renamed(c.ListColumns, renames)
		}
		was := make(map[string]string, len(renames))
		for _, r := range renames {
			was[r[1]] = r[0]
		}
		inputs.Renamed = was
		if err := schema.CheckSettings(all, c, inputs); err != nil {
			return err
		}
		filledFrom := replaced(all, c)
		if tx.Lists() != nil {
			if filledFrom, err = usable(ctx, tx.Lists(), project, filledFrom); err != nil {
				return err
			}
		}
		changes, at := changedFields(old, in.Fields)
		m := &remodel{
			c: old, changes: changes, renames: renames, conv: conv,
			before: schema.Build(all), after: schema.Build(filledFrom),
			fills: slices.ContainsFunc(c.ActiveFields(), func(f schema.Field) bool { return f.Type == schema.TypeComponent }),
		}
		touches, err := m.confirm(tx, in.Fields, at)
		if err != nil {
			return err
		}
		if err := confirmRemoved(tx, old, in.Fields, inputs.ListHas); err != nil {
			return err
		}
		if touches || len(renames) > 0 {
			if err := tx.Bodies(len(renames) > 0, func(b content.Body) (json.RawMessage, bool, error) {
				return m.apply(b, observer{})
			}); err != nil {
				return err
			}
		}
		if out, err = tx.Update(c, in.Version); err != nil {
			return err
		}
		return tx.Record(saved(project, old, out, renames)...)
	})
	return out, err
}

// replaced is all with c in the place of the component it is a new form of.
func replaced(all []schema.Component, c schema.Component) []schema.Component {
	out := slices.Clone(all)
	for i := range out {
		if out[i].ID == c.ID {
			out[i] = c
		}
	}
	return out
}

// conversion is how the project's values are converted. person is the time zone
// of whoever asks, for a project without one.
func (s *Service) conversion(ctx context.Context, project uuid.UUID, in schema.SettingsInputs, person string) (schema.Conversion, error) {
	c := schema.Conversion{Zone: in.Zone}
	if name, err := settings.CheckTimeZone(person); err != nil {
		return c, &schema.SettingsError{Problems: []schema.SettingProblem{{Setting: "timeZone", Message: err.Error()}}}
	} else if name != "" && c.Zone == nil {
		if c.Zone, err = time.LoadLocation(name); err != nil {
			return c, fmt.Errorf("components: time zone: %w", err)
		}
	}
	if s.Languages == nil {
		return c, nil
	}
	var err error
	c.Languages, err = s.Languages(ctx, project)
	return c, err
}

// settingsInputs reads what the project decides about the settings of fields: its
// time zone. It runs before the change's transaction: a second connection asked
// for inside one can wait for itself.
func (s *Service) settingsInputs(ctx context.Context, project uuid.UUID) (schema.SettingsInputs, error) {
	var in schema.SettingsInputs
	if s.Zone == nil {
		return in, nil
	}
	var err error
	in.Zone, err = s.Zone(ctx, project)
	return in, err
}

// listHas answers which values the named lists have in the transaction; nil when
// lists cannot be read.
func listHas(ctx context.Context, tx Tx, project uuid.UUID, names []string) (func(list, value string) bool, error) {
	if tx.Lists() == nil {
		return nil, nil
	}
	return listValues(ctx, tx.Lists(), project, names)
}

// mergeFields lays the input over the stored fields: the result is the input
// in its order, then the removed fields as they were. It returns the renames
// as (from, to) pairs.
func mergeFields(c schema.Component, in []FieldInput) ([]schema.Field, [][2]string, error) {
	stored := map[string]schema.Field{}
	var removed []schema.Field
	for _, f := range c.Fields {
		if f.Removed {
			removed = append(removed, f)
			continue
		}
		stored[f.Name] = f
	}
	used := map[string]bool{}
	var renames [][2]string
	next := make([]schema.Field, 0, len(in)+len(removed))
	for _, fi := range in {
		f := fi.Field
		f.Removed = false
		src := f.Name
		if fi.RenamedFrom != "" && fi.RenamedFrom != f.Name {
			src = fi.RenamedFrom
			if _, ok := stored[src]; !ok {
				return nil, nil, fmt.Errorf("%w: %q (renamed to %q)", ErrFieldNotFound, src, f.Name)
			}
			renames = append(renames, [2]string{src, f.Name})
		}
		if _, ok := stored[src]; ok {
			if used[src] && src == f.Name {
				return nil, nil, fmt.Errorf("%w: %q", ErrFieldTaken, src)
			}
			if used[src] {
				return nil, nil, &schema.SettingsError{Problems: []schema.SettingProblem{{Field: f.Name, Setting: "name", Message: "the field " + src + " is given twice"}}}
			}
			used[src] = true
		}
		next = append(next, f)
	}
	for name := range stored {
		if !used[name] {
			return nil, nil, fmt.Errorf("%w: %q", ErrFieldDropped, name)
		}
	}
	next = append(next, removed...)
	names := make(map[string]bool, len(next))
	for _, f := range next {
		if names[f.Name] {
			return nil, nil, fmt.Errorf("%w: %q", ErrFieldTaken, f.Name)
		}
		names[f.Name] = true
	}
	// "Show only when" follows a renamed field, unless the input already
	// names a field it has.
	for i := range next {
		if w := next[i].ShowWhen; w != "" && !names[w] {
			next[i].ShowWhen = renamed([]string{w}, renames)[0]
		}
	}
	return next, renames, nil
}

// renamed applies the renames (from, to) to a list of field names.
func renamed(names []string, renames [][2]string) []string {
	out := slices.Clone(names)
	for i, n := range out {
		for _, r := range renames {
			if r[0] == n {
				out[i] = r[1]
			}
		}
	}
	return out
}

// PreviewInput asks what a field would do to stored values if it were To.
type PreviewInput struct {
	To schema.Field
	// From is how many of the values that lose something are left out: the report
	// names some of them at a time.
	From int
	// TimeZone is as in SaveInput.
	TimeZone string
}

// PreviewType says what changing a field to the given one does to stored values
// (US-R219), without changing anything.
func (s *Service) PreviewType(ctx context.Context, project, id uuid.UUID, field string, in PreviewInput) (TypePreview, error) {
	var p TypePreview
	in.To = schema.TidyChoices(in.To)
	in.To.Name = field
	inputs, err := s.settingsInputs(ctx, project)
	if err != nil {
		return p, err
	}
	conv, err := s.conversion(ctx, project, inputs, in.TimeZone)
	if err != nil {
		return p, err
	}
	err = s.Store.Change(ctx, project, func(tx Tx) error {
		all, err := tx.Components()
		if err != nil {
			return err
		}
		c, err := find(all, id)
		if err != nil {
			return err
		}
		was, ok := activeField(c, field)
		if !ok {
			return ErrFieldNotFound
		}
		if conv.ListHas, err = listHas(ctx, tx, project, []string{in.To.List}); err != nil {
			return err
		}
		m := &remodel{c: c, changes: []schema.Change{{From: was, To: in.To}}, conv: conv, before: schema.Build(all)}
		r := newLossReport()
		err = tx.Current(typeOf(c), func(b content.Body) error {
			_, _, err := m.apply(b, observer{converted: func(_ int, path string, before json.RawMessage, fit schema.Fit) { r.add(b, path, before, fit) }})
			return err
		})
		p = r.preview(in.From)
		p.TimeZone = m.zoneFor(m.changes[0])
		return err
	})
	return p, err
}

func activeField(c schema.Component, name string) (schema.Field, bool) {
	for _, f := range c.Fields {
		if f.Name == name && !f.Removed {
			return f, true
		}
	}
	return schema.Field{}, false
}

// documentsWithValues counts the documents, in the bin too, whose current
// body holds a value of the field.
func documentsWithValues(tx Tx, c schema.Component, field string) (int, error) {
	docs := map[uuid.UUID]bool{}
	err := storedValues(tx, c, field, func(doc uuid.UUID, _ any) { docs[doc] = true })
	return len(docs), err
}

// storedValues runs fn over the values documents and their drafts hold in a
// field of c. A body that is not JSON holds none.
func storedValues(tx Tx, c schema.Component, field string, fn func(doc uuid.UUID, val any)) error {
	return eachStored(tx, c, func(b content.Body, v any, s scope) {
		eachValue(v, s, field, func(val any) { fn(b.DocumentID, val) })
	})
}

// eachStored runs fn over the decoded bodies of the documents and drafts that
// can hold c, with where c is in each.
func eachStored(tx Tx, c schema.Component, fn func(b content.Body, v any, s scope)) error {
	return tx.Current(typeOf(c), func(b content.Body) error {
		var v any
		if json.Unmarshal(b.Raw, &v) == nil {
			fn(b, v, scopeIn(c, b))
		}
		return nil
	})
}

// RemoveField deletes a field from forms, schema and delivery and keeps its
// stored values, so it can be restored (US-R243). It returns how many
// documents hold a value of it. version is the component's as the caller read
// it, ErrStale when it changed since; 0 takes whatever it is now.
func (s *Service) RemoveField(ctx context.Context, project, id uuid.UUID, field string, version int) (schema.Component, int, error) {
	return s.toggleField(ctx, project, id, field, version, true)
}

// RestoreField brings a removed field back with the values documents kept.
// version is as for RemoveField.
func (s *Service) RestoreField(ctx context.Context, project, id uuid.UUID, field string, version int) (schema.Component, error) {
	c, _, err := s.toggleField(ctx, project, id, field, version, false)
	return c, err
}

func (s *Service) toggleField(ctx context.Context, project, id uuid.UUID, field string, version int, remove bool) (schema.Component, int, error) {
	var out schema.Component
	held := 0
	err := s.change(ctx, project, func(tx Tx) error {
		all, err := tx.Components()
		if err != nil {
			return err
		}
		c, err := find(all, id)
		if err != nil {
			return err
		}
		if version != 0 && version != c.Version {
			return ErrStale
		}
		i := slices.IndexFunc(c.Fields, func(f schema.Field) bool { return f.Name == field && f.Removed != remove })
		if i < 0 {
			return ErrFieldNotFound
		}
		c.Fields = slices.Clone(c.Fields)
		c.Fields[i].Removed = remove
		if !remove {
			// A restored field goes back to the end of the active fields. It is
			// the title again only if no other field became it since.
			f := c.Fields[i]
			c.Fields = slices.Delete(c.Fields, i, i+1)
			if _, taken := schema.MarkedTitle(c.Fields); taken {
				f.UseAsTitle = false
			}
			at := 0
			for j, o := range c.Fields {
				if !o.Removed {
					at = j + 1
				}
			}
			c.Fields = slices.Insert(c.Fields, at, f)
			if err := listsAreThere(ctx, tx, project, []schema.Field{f}); err != nil {
				return err
			}
			if err := schema.CheckComponent(all, c); err != nil {
				return err
			}
		}
		if remove {
			if by := shownWhen(c, field); len(by) > 0 {
				return &ConditionError{Fields: by}
			}
			if held, err = documentsWithValues(tx, c, field); err != nil {
				return err
			}
		}
		if out, err = tx.Update(c, c.Version); err != nil {
			return err
		}
		a := activity.FieldRestored
		if remove {
			a = activity.FieldDeleted
		}
		return tx.Record(fieldEntry(a, project, out, field))
	})
	return out, held, err
}

// shownWhen names the active fields that are shown only when field is filled
// in.
func shownWhen(c schema.Component, field string) []string {
	var out []string
	for _, f := range c.ActiveFields() {
		if f.ShowWhen == field && f.Name != field {
			out = append(out, f.Name)
		}
	}
	return out
}

// AddField appends one field (US-R212). It is Save with the field added.
func (s *Service) AddField(ctx context.Context, project, id uuid.UUID, f FieldInput) (schema.Component, error) {
	c, err := s.Get(ctx, project, id)
	if err != nil {
		return schema.Component{}, err
	}
	in := SaveInput{Version: c.Version}
	for _, existing := range c.ActiveFields() {
		in.Fields = append(in.Fields, FieldInput{Field: existing})
	}
	for _, existing := range c.Fields {
		if existing.Name == f.Name {
			return schema.Component{}, ErrFieldTaken
		}
	}
	in.Fields = append(in.Fields, f)
	return s.Save(ctx, project, id, in)
}

// change runs fn in a transaction that no write of a document overlaps, and
// reports the project changed.
func (s *Service) change(ctx context.Context, project uuid.UUID, fn func(Tx) error) error {
	err := s.Store.Change(ctx, project, func(tx Tx) error {
		if err := tx.Lock(); err != nil {
			return err
		}
		return fn(tx)
	})
	if err != nil {
		return err
	}
	s.Touched(project)
	return nil
}

// Touched reports the project changed: a component was, or a document that a
// component's LiveName is read from.
func (s *Service) Touched(project uuid.UUID) {
	if s.Changed != nil {
		s.Changed(project)
	}
}

// rewrite decodes a body, lets fn change it, and encodes it when it did.
func rewrite(raw json.RawMessage, fn func(any) bool) (json.RawMessage, bool, error) {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, false, nil //nolint:nilerr // a body that is not JSON holds nothing to rename
	}
	if !fn(v) {
		return nil, false, nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, false, fmt.Errorf("components: encode body: %w", err)
	}
	return b, true, nil
}
