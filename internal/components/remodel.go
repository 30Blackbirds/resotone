package components

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/schema"
)

// A field that gets another type, is translated or no longer is, or takes
// several values or one, changes the values documents hold (US-R219, US-R220,
// US-R228), and a new Component field gives every document one (US-R233). What
// that does is reported first, and the save names the report. The report and the
// save run the same code over the same bodies, so they cannot disagree.

// remodel is what a save does to stored bodies.
type remodel struct {
	c       schema.Component // as stored; its new name is the same
	changes []schema.Change  // To under the name the values are stored under now
	renames [][2]string
	conv    schema.Conversion
	before  *schema.Registry
	after   *schema.Registry
	fills   bool // the component has Component fields, which hold exactly one
}

// observer is told what a remodel does to a body; either may be nil.
type observer struct {
	converted func(change int, path string, before json.RawMessage, fit schema.Fit)
	filled    func(path, field string)
}

// scopeIn says where the component's values are in a body.
func scopeIn(c schema.Component, b content.Body) scope {
	return scope{name: c.Name, root: c.Kind.IsDocument() && b.Type == c.Name, nested: c.Kind.IsNestable()}
}

// apply does the change to one body. History follows a rename only: a version
// keeps the values it had, and is converted when it is restored.
func (m *remodel) apply(b content.Body, see observer) (json.RawMessage, bool, error) {
	raw := b.Raw
	if len(m.changes) > 0 && !b.History {
		// A rich text from an older version is read as what it is delivered as.
		if read, err := m.before.ReadRichText(b.Type, raw); err == nil {
			raw = read.Body
		}
	}
	return rewrite(raw, func(v any) bool {
		s := scopeIn(m.c, b)
		if b.History {
			return renameKeys(v, s, m.renames)
		}
		changed := false
		for i, ch := range m.changes {
			var each func(string, json.RawMessage, schema.Fit)
			if see.converted != nil {
				each = func(path string, before json.RawMessage, fit schema.Fit) { see.converted(i, path, before, fit) }
			}
			s.eachOwned(v, func(obj map[string]any, path string) {
				changed = m.conv.Fit([]schema.Change{ch}, obj, path, each) || changed
			})
		}
		changed = renameKeys(v, s, m.renames) || changed
		return m.fills && m.after.FillComponents(b.Type, v, s.owns, see.filled) || changed
	})
}

// changed are the input's fields whose values are stored in another way than
// before, and the place of each in the input.
func changedFields(c schema.Component, in []FieldInput) (changes []schema.Change, at []int) {
	for i, fi := range in {
		to := fi.Field
		if fi.RenamedFrom != "" {
			to.Name = fi.RenamedFrom
		}
		if was, ok := activeField(c, to.Name); ok && schema.Reshapes(was, to) {
			changes, at = append(changes, schema.Change{From: was, To: to}), append(at, i)
		}
	}
	return changes, at
}

// confirm runs the change over what documents hold now, without writing, and
// refuses the save when it takes values away, or gives documents a component,
// that the input does not confirm. touches: there is a body to write.
func (m *remodel) confirm(tx Tx, in []FieldInput, at []int) (touches bool, err error) {
	if len(m.changes) == 0 && !m.fills {
		return false, nil
	}
	losses := make([]*lossReport, len(m.changes))
	for i := range losses {
		losses[i] = newLossReport()
	}
	fills := map[string]*fillReport{}
	err = tx.Current(typeOf(m.c), func(b content.Body) error {
		_, changed, err := m.apply(b, observer{
			converted: func(i int, path string, before json.RawMessage, fit schema.Fit) { losses[i].add(b, path, before, fit) },
			filled: func(path, field string) {
				if fills[field] == nil {
					fills[field] = &fillReport{docs: map[uuid.UUID]bool{}}
				}
				fills[field].add(b, path)
			},
		})
		touches = touches || changed
		return err
	})
	if err != nil {
		return false, err
	}
	for i, r := range losses {
		p := r.preview(0)
		if p.Dropped != nil && p.Dropped.Confirm != in[at[i]].ConfirmDropped {
			p.TimeZone = m.zoneFor(m.changes[i])
			return false, &ConfirmError{Field: m.changes[i].From.Name, Preview: p}
		}
	}
	return touches, m.confirmFilled(in, fills)
}

func (m *remodel) confirmFilled(in []FieldInput, fills map[string]*fillReport) error {
	var out []Filled
	confirmed := true
	for _, fi := range in {
		r := fills[fi.Name]
		if r == nil {
			continue
		}
		f := r.done(fi.Field)
		f.Missing = m.after.MissingIn(fi.Field, m.conv.Main())
		out = append(out, f)
		confirmed = confirmed && f.Confirm == fi.ConfirmFilled
	}
	if confirmed {
		return nil
	}
	return &FilledError{Fields: out}
}

// zoneFor names the clock the values are read on, when the change needs one.
func (m *remodel) zoneFor(ch schema.Change) string {
	if ch.From.Type != schema.TypeDate && ch.From.Type != schema.TypeDateTime && ch.To.Type != schema.TypeDate {
		return ""
	}
	if m.conv.Zone == nil {
		return "UTC"
	}
	return m.conv.Zone.String()
}

// typeOf limits a walk over documents to those that can hold the component; ""
// is all of them.
func typeOf(c schema.Component) string {
	if c.Kind.IsNestable() {
		return "" // it can be inside any document
	}
	return c.Name
}

// maxShown is how many values that lose something one report writes out; its
// numbers are always of all of them. maxLostShown is the same for one value.
const (
	maxShown     = 50
	maxLostShown = 5
)

// TypePreview says what a change of a field does to the values documents hold.
// A value that is the same live and in a draft of the same document is one.
type TypePreview struct {
	Values  int `json:"values"`
	Convert int `json:"convert"` // values that follow whole
	Lost    int `json:"lost"`    // values that are removed, or lose a part
	Live    int `json:"live"`    // how many of the lost ones the site shows
	// Languages says, when a translated field gets one value for all languages,
	// which language's value stays, and how often.
	Languages []Language `json:"languages,omitempty"`
	// TimeZone is the clock dates are read on, when the change needs one.
	TimeZone string `json:"timeZone,omitempty"`
	// Dropped names what is lost; nil when nothing is.
	Dropped *Dropped `json:"dropped,omitempty"`
}

// Language is one language of a field that is no longer translated.
type Language struct {
	Locale string  `json:"locale"`
	Kept   int     `json:"kept"`            // values that stay in it
	Lost   int     `json:"lost"`            // values in it that are removed
	Live   int     `json:"live"`            // how many of the lost ones the site shows
	First  *DocRef `json:"first,omitempty"` // the first document, by title, that keeps it
}

// DocRef points to a document.
type DocRef struct {
	DocumentID uuid.UUID `json:"documentId"`
	Type       string    `json:"type"`
	Title      string    `json:"title"`
	Slug       string    `json:"slug"` // its whole address
}

// Dropped says what a change takes out of a field.
type Dropped struct {
	// Files counts the files that go, once for every place they go from. They
	// stay in Media.
	Files     int `json:"files,omitempty"`
	Documents int `json:"documents"`
	// Places is how many values lose something. First are some of them, live ones
	// first and then by title, from the one asked for.
	Places int           `json:"places"`
	First  []DroppedFrom `json:"first"`
	// Confirm stands for exactly what is lost. A save that sends it back in
	// confirmDropped removes it; when something changed in between, it no longer
	// fits, and the save is refused with a new report.
	Confirm string `json:"confirm"`
}

// DroppedFrom is one value that loses something.
type DroppedFrom struct {
	DocRef
	// Path is where the value is in the document, as "sections[2].pictures".
	Path string `json:"path"`
	// Published is the content that is live, Draft what is not published, and a
	// value that is the same in both is one entry. Bin: the document is there.
	Published bool `json:"published"`
	Draft     bool `json:"draft"`
	Bin       bool `json:"bin"`
	// Kept is what stays of the value, Lost the first parts that go, and More how
	// many others do.
	Kept []schema.Part `json:"kept"`
	Lost []schema.Part `json:"lost"`
	More int           `json:"more,omitempty"`

	before, after string // the values as stored, to sign
	fit           schema.Fit
}

func (d *DroppedFrom) live() bool { return d.Published && !d.Bin }

// ConfirmError refuses a save that takes values out of a field until it
// confirms exactly those.
type ConfirmError struct {
	Field   string // the name the field is stored under now
	Preview TypePreview
}

func (e *ConfirmError) Error() string {
	d := e.Preview.Dropped
	return fmt.Sprintf("components: %s: %d of %d value(s), in %d document(s), would lose something; confirm it", e.Field, e.Preview.Lost, e.Preview.Values, d.Documents)
}

// lossReport gathers what one change does to every stored value.
type lossReport struct{ values map[string]*DroppedFrom }

func newLossReport() *lossReport { return &lossReport{values: map[string]*DroppedFrom{}} }

func (r *lossReport) add(b content.Body, path string, before json.RawMessage, fit schema.Fit) {
	key := b.DocumentID.String() + " " + path + " " + string(before)
	d, ok := r.values[key]
	if !ok {
		after, _ := json.Marshal(fit.Value) //nolint:errchkjson // it was made of decoded JSON
		d = &DroppedFrom{
			DocRef: DocRef{DocumentID: b.DocumentID, Type: b.Type, Title: b.Title, Slug: b.Slug},
			Path:   path, Bin: b.Deleted, before: string(before), after: string(after), fit: fit,
		}
		r.values[key] = d
	}
	d.Published = d.Published || b.Published
	d.Draft = d.Draft || !b.Published
}

// preview is the report, with the values that lose something from the given
// one on.
func (r *lossReport) preview(from int) TypePreview {
	all := make([]*DroppedFrom, 0, len(r.values))
	for _, d := range r.values {
		all = append(all, d)
	}
	slices.SortFunc(all, func(a, b *DroppedFrom) int {
		if a.live() != b.live() {
			if a.live() {
				return -1
			}
			return 1
		}
		return cmp.Or(
			strings.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title)),
			strings.Compare(a.DocumentID.String(), b.DocumentID.String()),
			strings.Compare(a.Path, b.Path),
			strings.Compare(a.before, b.before),
		)
	})
	p := TypePreview{Values: len(all), Languages: languagesOf(all)}
	var signed strings.Builder
	docs, files := map[uuid.UUID]bool{}, map[string]bool{}
	first := []DroppedFrom{}
	for _, d := range all {
		if len(d.fit.Lost) == 0 {
			p.Convert++
			continue
		}
		p.Lost++
		if d.live() {
			p.Live++
		}
		docs[d.DocumentID] = true
		for _, part := range d.fit.Lost {
			if part.Kind == schema.PartFile {
				files[d.DocumentID.String()+" "+d.Path+" "+part.ID] = true
			}
		}
		fmt.Fprintf(&signed, "%s %q %t %t %t %q %q\n", d.DocumentID, d.Path, d.Published, d.Draft, d.Bin, d.before, d.after)
		if p.Lost > from && len(first) < maxShown {
			first = append(first, d.shown())
		}
	}
	if p.Lost > 0 {
		sum := sha256.Sum256([]byte(signed.String()))
		p.Dropped = &Dropped{Files: len(files), Documents: len(docs), Places: p.Lost, First: first, Confirm: hex.EncodeToString(sum[:])}
	}
	return p
}

func (d *DroppedFrom) shown() DroppedFrom {
	out := *d
	out.Kept = append([]schema.Part{}, d.fit.Kept...)
	n := min(maxLostShown, len(d.fit.Lost))
	out.Lost, out.More = slices.Clone(d.fit.Lost[:n]), len(d.fit.Lost)-n
	return out
}

// languagesOf counts, by language, the values that stay and those that go when
// one language of each value stays; nil when that is not the change.
func languagesOf(all []*DroppedFrom) []Language {
	by := map[string]*Language{}
	get := func(locale string) *Language {
		if by[locale] == nil {
			by[locale] = &Language{Locale: locale}
		}
		return by[locale]
	}
	first := map[string]*DroppedFrom{}
	for _, d := range all {
		if d.fit.Locale == "" {
			continue
		}
		if d.fit.Value != nil {
			l := get(d.fit.Locale)
			l.Kept++
			if f := first[l.Locale]; f == nil || strings.ToLower(d.Title) < strings.ToLower(f.Title) {
				first[l.Locale] = d
				l.First = &d.DocRef
			}
		}
		seen := map[string]bool{}
		for _, part := range d.fit.Lost {
			if seen[part.Locale] {
				continue
			}
			seen[part.Locale] = true
			l := get(part.Locale)
			l.Lost++
			if d.live() {
				l.Live++
			}
		}
	}
	var out []Language
	for _, l := range by {
		out = append(out, *l)
	}
	slices.SortFunc(out, func(a, b Language) int {
		return cmp.Or(b.Kept-a.Kept, strings.Compare(a.Locale, b.Locale))
	})
	return out
}

// Filled says what a Component field gives the documents that lack one.
type Filled struct {
	// Field is the name the field gets, Component the one it holds.
	Field     string `json:"field"`
	Component string `json:"component"`
	Documents int    `json:"documents"`
	Live      int    `json:"live"` // how many of them get it on the site at once
	// Places is how many are made: a component inside documents can be there
	// more than once.
	Places int `json:"places"`
	// Missing are the rules the new component breaks as it is made. None of the
	// documents can be published before an editor has met them.
	Missing []schema.Problem `json:"missing,omitempty"`
	// Confirm stands for exactly these documents, as in Dropped.
	Confirm string `json:"confirm"`
}

// FilledError refuses a save that writes components into documents until it
// confirms exactly those documents. It names every field that does.
type FilledError struct{ Fields []Filled }

func (e *FilledError) Error() string {
	var said []string
	for _, f := range e.Fields {
		said = append(said, fmt.Sprintf("%s: %d document(s), %d live", f.Field, f.Documents, f.Live))
	}
	return "components: documents would get a component; confirm it: " + strings.Join(said, "; ")
}

type fillReport struct {
	docs   map[uuid.UUID]bool // whether visitors see it
	places map[string]bool
}

func (r *fillReport) add(b content.Body, path string) {
	if r.places == nil {
		r.places = map[string]bool{}
	}
	r.docs[b.DocumentID] = r.docs[b.DocumentID] || b.Published && !b.Deleted
	r.places[b.DocumentID.String()+" "+path] = true
}

func (r *fillReport) done(f schema.Field) Filled {
	out := Filled{Field: f.Name, Component: f.Component, Documents: len(r.docs), Places: len(r.places)}
	signed := make([]string, 0, len(r.docs)+len(r.places))
	for id, live := range r.docs {
		if live {
			out.Live++
		}
		signed = append(signed, fmt.Sprintf("%s %t", id, live))
	}
	for at := range r.places {
		signed = append(signed, at)
	}
	slices.Sort(signed)
	sum := sha256.Sum256([]byte(f.Component + "\n" + strings.Join(signed, "\n")))
	out.Confirm = hex.EncodeToString(sum[:])
	return out
}
