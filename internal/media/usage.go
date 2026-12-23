package media

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/google/uuid"
)

// Use is one document that uses a file, with the fields that hold it.
//
// A document in the bin still counts: until it is emptied from the bin, a
// restore would bring the reference back. History versions do not count; only
// the document as it is now, with its unpublished changes.
type Use struct {
	DocumentID uuid.UUID `json:"documentId"`
	Type       string    `json:"type"`
	Title      string    `json:"title"`
	Slug       string    `json:"slug"`
	Status     string    `json:"status"`
	Deleted    bool      `json:"deleted,omitempty"`
	// Fields are the dotted paths of the values that hold the file, array
	// positions left out: "hero.image", "gallery".
	Fields []string `json:"fields"`
}

// InUseError refuses deleting a file that documents use.
type InUseError struct{ Uses []Use }

func (e *InUseError) Error() string {
	return fmt.Sprintf("media: the file is used by %d documents", len(e.Uses))
}

// UsageFinder answers where files are used.
type UsageFinder interface {
	// Uses lists the documents that use the asset, by title.
	Uses(ctx context.Context, tenantID, assetID uuid.UUID) ([]Use, error)
	// UsedIDs reports which of the given assets any document uses.
	UsedIDs(ctx context.Context, tenantID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]bool, error)
}

// DocumentRef is a document as usage needs it: who it is and what it holds.
type DocumentRef struct {
	ID      uuid.UUID
	Type    string
	Title   string
	Slug    string
	Status  string
	Deleted bool
	// Bodies is the document as it is now: its stored body and, for a published
	// document with unpublished changes, the body of its pending draft.
	Bodies []json.RawMessage
}

// fields are the paths that hold the file in any of the document's bodies.
func (d DocumentRef) fields(id string) []string {
	var out []string
	for _, b := range d.Bodies {
		out = append(out, FieldPaths(b, id)...)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// DocumentSource returns the documents that may use one of the given assets.
// It may return more than that (the finder checks every body), never fewer.
type DocumentSource interface {
	Candidates(ctx context.Context, tenantID uuid.UUID, assetIDs []uuid.UUID) ([]DocumentRef, error)
}

// DocumentUsage finds uses by reading document bodies. A value uses a file
// when it is exactly the file's id as a JSON string, anywhere in the body:
// an asset field ("<id>"), an image block ({"asset": "<id>"}), a gallery.
// Exact equality, so a text that merely mentions the id is not a use.
type DocumentUsage struct{ Docs DocumentSource }

var _ UsageFinder = DocumentUsage{}

// Uses implements UsageFinder.
func (u DocumentUsage) Uses(ctx context.Context, tenantID, assetID uuid.UUID) ([]Use, error) {
	docs, err := u.Docs.Candidates(ctx, tenantID, []uuid.UUID{assetID})
	if err != nil {
		return nil, err
	}
	out := make([]Use, 0)
	for _, d := range docs {
		fields := d.fields(assetID.String())
		if len(fields) == 0 {
			continue
		}
		out = append(out, Use{
			DocumentID: d.ID, Type: d.Type, Title: d.Title, Slug: d.Slug,
			Status: d.Status, Deleted: d.Deleted, Fields: fields,
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Title != out[j].Title {
			return out[i].Title < out[j].Title
		}
		return out[i].DocumentID.String() < out[j].DocumentID.String()
	})
	return out, nil
}

// UsedIDs implements UsageFinder.
func (u DocumentUsage) UsedIDs(ctx context.Context, tenantID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	used := make(map[uuid.UUID]bool, len(ids))
	if len(ids) == 0 {
		return used, nil
	}
	docs, err := u.Docs.Candidates(ctx, tenantID, ids)
	if err != nil {
		return nil, err
	}
	want := make(map[string]uuid.UUID, len(ids))
	for _, id := range ids {
		want[id.String()] = id
	}
	for _, d := range docs {
		for _, b := range d.Bodies {
			var body any
			if json.Unmarshal(b, &body) != nil {
				continue
			}
			walkStrings(body, "", func(_ string, s string) {
				if id, ok := want[s]; ok {
					used[id] = true
				}
			})
		}
	}
	return used, nil
}

// FieldPaths returns the sorted, distinct dotted paths in body whose value is
// exactly id. Array positions are left out, and an "asset" key inside an
// object is folded into its parent, so {"hero":{"image":{"asset":id}}} is
// "hero.image".
func FieldPaths(body json.RawMessage, id string) []string {
	var v any
	if json.Unmarshal(body, &v) != nil {
		return nil
	}
	var out []string
	walkStrings(v, "", func(path, s string) {
		if s == id && !slices.Contains(out, path) {
			out = append(out, path)
		}
	})
	sort.Strings(out)
	return out
}

func walkStrings(v any, path string, visit func(path, s string)) {
	switch t := v.(type) {
	case string:
		visit(path, t)
	case []any:
		for _, e := range t {
			walkStrings(e, path, visit)
		}
	case map[string]any:
		for k, e := range t {
			p := path
			switch {
			case k == "asset" && p != "":
			case p == "":
				p = k
			default:
				p = p + "." + k
			}
			walkStrings(e, p, visit)
		}
	}
}

// DocumentLister lists every document of a project, the bin included. It is
// the in-memory DocumentSource: it has no index, so every document is a
// candidate.
type DocumentLister func(ctx context.Context, tenantID uuid.UUID) ([]DocumentRef, error)

// Candidates implements DocumentSource.
func (f DocumentLister) Candidates(ctx context.Context, tenantID uuid.UUID, ids []uuid.UUID) ([]DocumentRef, error) {
	docs, err := f(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	out := docs[:0:0]
	for _, d := range docs {
		for _, id := range ids {
			if slices.ContainsFunc(d.Bodies, func(b json.RawMessage) bool { return strings.Contains(string(b), id.String()) }) {
				out = append(out, d)
				break
			}
		}
	}
	return out, nil
}
