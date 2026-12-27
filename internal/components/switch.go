package components

import (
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

// Switching an asset field between one file and several (US-R228 AC-7) converts
// the stored values. To several nothing is lost. To one, the first file of each
// value stays; which ones go is reported first, and the save names that report.

// How much of a report is written out; its numbers are always of all of it.
const (
	maxDroppedFrom  = 20
	maxDroppedFiles = 5
)

// Dropped says which files a switch to one file takes out of the field. The
// files themselves stay in Media.
type Dropped struct {
	// Files counts each file once for every place it goes from.
	Files     int `json:"files"`
	Documents int `json:"documents"`
	// Places is how many values lose files, First the first of them by title.
	Places int           `json:"places"`
	First  []DroppedFrom `json:"first"`
	// Confirm stands for exactly these files. A save that sends it back in
	// confirmDropped takes them out; when something changed in between, it no
	// longer fits, and the save is refused with a new report.
	Confirm string `json:"confirm"`
}

// DroppedFrom is one value that loses files.
type DroppedFrom struct {
	DocumentID uuid.UUID `json:"documentId"`
	Type       string    `json:"type"`
	Title      string    `json:"title"`
	// Path is where the value is in the document, as "sections[2].pictures".
	Path string `json:"path"`
	// Published is the content that is live, Draft what is not published, and a
	// value that is the same in both is one entry. Bin: the document is there.
	Published bool    `json:"published"`
	Draft     bool    `json:"draft"`
	Bin       bool    `json:"bin"`
	Kept      FileRef `json:"kept"`
	// Files are the first that go; More is how many others do.
	Files []FileRef `json:"files"`
	More  int       `json:"more,omitempty"`

	kept, dropped string // the values as stored, to compare and to sign
}

// FileRef is a file of the media library. The HTTP layer fills in the name.
type FileRef struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
}

// ConfirmError refuses a switch that takes files out of a field until the save
// confirms exactly those (US-R228 AC-7).
type ConfirmError struct {
	Field   string
	Dropped Dropped
}

func (e *ConfirmError) Error() string {
	return fmt.Sprintf("components: %s would hold one file: %d file(s) in %d document(s) are taken out; confirm it", e.Field, e.Dropped.Files, e.Dropped.Documents)
}

// switchedFields are the input's fields that switch between one file and
// several, by the name their values are stored under now.
func switchedFields(c schema.Component, in []FieldInput) []FieldInput {
	var out []FieldInput
	for _, fi := range in {
		if fi.RenamedFrom != "" {
			fi.Name = fi.RenamedFrom
		}
		if was, ok := activeField(c, fi.Name); ok && schema.SwitchesAssets(was, fi.Field) {
			out = append(out, fi)
		}
	}
	return out
}

// confirmDropped refuses a save that would take files out of a field without
// naming them.
func confirmDropped(tx Tx, c schema.Component, switched []FieldInput) error {
	for _, fi := range switched {
		p, err := previewSwitch(tx, c, fi.Field)
		if err != nil {
			return err
		}
		if p.Dropped != nil && p.Dropped.Confirm != fi.ConfirmDropped {
			return &ConfirmError{Field: fi.Name, Dropped: *p.Dropped}
		}
	}
	return nil
}

// fitBody converts the values of the switched fields in one decoded body.
func fitBody(v any, s scope, switched []FieldInput) bool {
	fields := make([]schema.Field, 0, len(switched))
	for _, fi := range switched {
		fields = append(fields, fi.Field)
	}
	changed := false
	s.eachOwned(v, func(obj map[string]any, path string) {
		if schema.FitAssets(fields, obj, path, nil) {
			changed = true
		}
	})
	return changed
}

// previewSwitch says what switching a field of c to the given one does to every
// stored value, without changing anything.
func previewSwitch(tx Tx, c schema.Component, to schema.Field) (TypePreview, error) {
	var p TypePreview
	r := dropReport{places: map[string]*DroppedFrom{}, files: map[string]bool{}, docs: map[uuid.UUID]bool{}}
	err := eachStored(tx, c, func(b content.Body, v any, s scope) {
		s.eachOwned(v, func(obj map[string]any, path string) {
			schema.FitAssets([]schema.Field{to}, obj, path, func(fit schema.AssetFit) {
				p.Values++
				if len(fit.Dropped) == 0 {
					p.Convert++
					return
				}
				p.Lost++
				r.add(b, fit)
			})
		})
	})
	if err != nil {
		return TypePreview{}, err
	}
	p.Dropped = r.done()
	return p, nil
}

// dropReport gathers a Dropped over all stored bodies.
type dropReport struct {
	places map[string]*DroppedFrom
	files  map[string]bool
	docs   map[uuid.UUID]bool
}

func (r *dropReport) add(b content.Body, fit schema.AssetFit) {
	d := DroppedFrom{
		DocumentID: b.DocumentID, Type: b.Type, Title: b.Title, Path: fit.Path,
		Published: b.Published, Draft: !b.Published, Bin: b.Deleted, Kept: fileRef(fit.Kept),
		kept: encoded(fit.Kept), dropped: encoded(fit.Dropped),
	}
	r.docs[b.DocumentID] = true
	at := b.DocumentID.String() + " " + fit.Path
	for i, v := range fit.Dropped {
		f := fileRef(v)
		r.files[at+" "+f.ID] = true
		if i < maxDroppedFiles {
			d.Files = append(d.Files, f)
		}
	}
	d.More = len(fit.Dropped) - len(d.Files)
	key := at + " " + d.kept + d.dropped
	if same, ok := r.places[key]; ok {
		same.Published = same.Published || d.Published
		same.Draft = same.Draft || d.Draft
		return
	}
	r.places[key] = &d
}

// done is the report, or nil when no file goes.
func (r *dropReport) done() *Dropped {
	if len(r.places) == 0 {
		return nil
	}
	all := make([]*DroppedFrom, 0, len(r.places))
	for _, d := range r.places {
		all = append(all, d)
	}
	slices.SortFunc(all, func(a, b *DroppedFrom) int {
		return strings.Compare(a.sortKey(), b.sortKey())
	})
	var signed strings.Builder
	out := &Dropped{Files: len(r.files), Documents: len(r.docs), Places: len(all), First: make([]DroppedFrom, 0, maxDroppedFrom)}
	for i, d := range all {
		fmt.Fprintf(&signed, "%s %q %t %t %s %s\n", d.DocumentID, d.Path, d.Published, d.Draft, d.kept, d.dropped)
		if i < maxDroppedFrom {
			out.First = append(out.First, *d)
		}
	}
	sum := sha256.Sum256([]byte(signed.String()))
	out.Confirm = hex.EncodeToString(sum[:])
	return out
}

func (d *DroppedFrom) sortKey() string {
	return strings.Join([]string{strings.ToLower(d.Title), d.DocumentID.String(), d.Path, d.kept, d.dropped}, "\x00")
}

// fileRef is the file of an asset value: an id, or {asset, alt}.
func fileRef(v any) FileRef {
	if obj, ok := v.(map[string]any); ok {
		v = obj["asset"]
	}
	id, _ := v.(string)
	return FileRef{ID: id}
}

func encoded(v any) string {
	b, _ := json.Marshal(v) //nolint:errchkjson // v was decoded from JSON
	return string(b)
}
