package app

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/media"
	"github.com/30blackbirds/resotone/internal/testfake"
)

// Without a database, a file is in use when a document holds it as it is now:
// stored, in unpublished changes, or in the bin (US-R286).
func TestDocumentListerSeesUnpublishedChanges(t *testing.T) {
	ctx := context.Background()
	docs := content.NewMemoryStore()
	tenant, stored, drafted := uuid.New(), uuid.New(), uuid.New()
	album := testfake.Album(0)
	d, err := docs.Create(ctx, tenant, content.CreateInput{
		Type: "page", Slug: "album", Title: album.Title, Body: json.RawMessage(`{"cover":"` + stored.String() + `"}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := docs.Publish(ctx, tenant, d.ID); err != nil {
		t.Fatal(err)
	}
	pending := json.RawMessage(`{"poster":"` + drafted.String() + `"}`)
	if _, err := docs.SaveDraft(ctx, tenant, d.ID, content.DraftInput{Body: &pending}); err != nil {
		t.Fatal(err)
	}
	usage := media.DocumentUsage{Docs: documentLister(docs)}
	check := func(when string, deleted bool) {
		t.Helper()
		for file, field := range map[uuid.UUID]string{stored: "cover", drafted: "poster"} {
			uses, err := usage.Uses(ctx, tenant, file)
			if err != nil || len(uses) != 1 || uses[0].DocumentID != d.ID || uses[0].Deleted != deleted || strings.Join(uses[0].Fields, ",") != field {
				t.Errorf("%s, uses in %s = %+v, %v; want the document once", when, field, uses, err)
			}
		}
		if uses, _ := usage.Uses(ctx, uuid.New(), drafted); len(uses) != 0 {
			t.Errorf("%s, another project sees %+v", when, uses)
		}
	}
	check("live", false)
	if _, err := docs.SoftDelete(ctx, tenant, d.ID); err != nil {
		t.Fatal(err)
	}
	check("in the bin", true)
}
