package media

import (
	"maps"
	"reflect"
	"slices"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/activity"
)

// What the stores write in Activity (US-R341). A file's name is never in it.

// typeOf is what kind of file it is, as an entry says it.
func typeOf(a Asset) activity.File { return activity.File{Type: string(KindOf(a.Mime))} }

func fileEntry(a activity.Nameless[activity.None], project, id uuid.UUID) activity.Entry {
	return a.In(project, id, activity.None{})
}

func folderEntry(a activity.Named[activity.None], f Folder) activity.Entry {
	return a.In(f.TenantID, f.ID, f.Name, activity.None{})
}

// updated is the entries of a patch that made was into now: one for the details
// that changed, by their names in the API, and one when the file was moved.
func updated(was, now Asset) []activity.Entry {
	var fields []string
	for _, f := range []struct {
		name    string
		changed bool
	}{
		{"filename", was.Filename != now.Filename},
		{"alt", was.Alt != now.Alt},
		{"altTexts", !maps.Equal(was.AltTexts, now.AltTexts)},
		{"decorative", was.Decorative != now.Decorative},
		{"copyright", was.Copyright != now.Copyright},
		{"focus", !reflect.DeepEqual(was.Focus, now.Focus)},
		{"tags", !slices.Equal(was.Tags, now.Tags)},
	} {
		if f.changed {
			fields = append(fields, f.name)
		}
	}
	var out []activity.Entry
	if len(fields) > 0 {
		out = append(out, activity.MediaUpdated.In(now.TenantID, now.ID, activity.Changed{Fields: fields}))
	}
	if !reflect.DeepEqual(was.FolderID, now.FolderID) {
		out = append(out, fileEntry(activity.MediaMoved, now.TenantID, now.ID))
	}
	return out
}

// SetActivity makes the in-memory store write its entries to log. Call it
// before the store is used; nil writes none.
func (s *MemoryStore) SetActivity(log *activity.MemoryStore) { s.log = log }
