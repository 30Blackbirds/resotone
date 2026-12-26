package delivery

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/testfake"
)

// US-R209 AC-2: a published document is served as it was after its component
// got a rule it breaks.
func TestAPublishedDocumentIsServedAfterARuleWasTightened(t *testing.T) {
	s := content.NewMemoryStore()
	title := testfake.Album(0).Title
	d, err := s.Create(t.Context(), tenantA, content.CreateInput{Type: "release", Slug: "one", Title: title, Body: json.RawMessage(`{"intro":"far too long"}`)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Publish(t.Context(), tenantA, d.ID); err != nil {
		t.Fatal(err)
	}
	limit := 5
	loose := []schema.Field{{Name: "intro", Type: "string"}, {Name: "genre", Type: "string"}}
	tight := []schema.Field{{Name: "intro", Type: "string", MaxLength: &limit}, {Name: "genre", Type: "string", Required: true}}
	served := func(fields []schema.Field) string {
		t.Helper()
		r := schema.Build([]schema.Component{{Name: "release", Kind: schema.KindContentType, Fields: fields}})
		h := NewRouter(Deps{Store: s, Schemas: schema.Static{R: r}, TrustHeaderWithoutToken: true})
		rec := get(h, "/delivery/v1/release/one", "", tenantA.String())
		if rec.Code != http.StatusOK {
			t.Fatalf("delivery = %d %s", rec.Code, rec.Body)
		}
		return rec.Body.String()
	}
	if before, after := served(loose), served(tight); before != after {
		t.Errorf("before %s\nafter  %s", before, after)
	}
}
