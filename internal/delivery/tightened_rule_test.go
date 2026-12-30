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

// US-R228: a published gallery is served as it was after its field got a fewest
// it does not reach.
func TestAPublishedGalleryIsServedWithTooFewFiles(t *testing.T) {
	s := content.NewMemoryStore()
	d, err := s.Create(t.Context(), tenantA, content.CreateInput{Type: "release", Slug: "one", Title: testfake.Album(0).Title, Body: json.RawMessage(`{"photos":["a"]}`)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Publish(t.Context(), tenantA, d.ID); err != nil {
		t.Fatal(err)
	}
	fewest := 3
	served := func(f schema.Field) string {
		r := schema.Build([]schema.Component{{Name: "release", Kind: schema.KindContentType, Fields: []schema.Field{f}}})
		rec := get(NewRouter(Deps{Store: s, Schemas: schema.Static{R: r}, TrustHeaderWithoutToken: true}), "/delivery/v1/release/one", "", tenantA.String())
		if rec.Code != http.StatusOK {
			t.Fatalf("delivery = %d %s", rec.Code, rec.Body)
		}
		return rec.Body.String()
	}
	f := schema.Field{Name: "photos", Type: schema.TypeAsset, Multiple: true}
	before := served(f)
	f.MinItems = &fewest
	if after := served(f); before != after {
		t.Errorf("before %s\nafter  %s", before, after)
	}
}

// US-R226 AC-4: Yes is true, No is false, and a question nobody answered has no
// key at all.
func TestYesOrNoIsDeliveredAsAnswered(t *testing.T) {
	s := content.NewMemoryStore()
	r := schema.Build([]schema.Component{{Name: "gig", Kind: schema.KindContentType, Fields: []schema.Field{
		{Name: "soldOut", Type: schema.TypeBoolean, Required: true}, {Name: "seated", Type: schema.TypeBoolean},
	}}})
	h := NewRouter(Deps{Store: s, Schemas: schema.Static{R: r}, TrustHeaderWithoutToken: true})
	for slug, body := range map[string]string{"yes": `{"soldOut":true}`, "no": `{"soldOut":false}`, "none": `{}`} {
		d, err := s.Create(t.Context(), tenantA, content.CreateInput{Type: "gig", Slug: slug, Title: testfake.Tour(0).Name, Body: json.RawMessage(body)})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.Publish(t.Context(), tenantA, d.ID); err != nil {
			t.Fatal(err)
		}
		var env Envelope
		if err := json.Unmarshal(get(h, "/delivery/v1/gig/"+slug, "", tenantA.String()).Body.Bytes(), &env); err != nil {
			t.Fatal(err)
		}
		got, answered := env.Data["soldOut"]
		if _, other := env.Data["seated"]; other || answered != (slug != "none") || answered && got != (slug == "yes") {
			t.Errorf("%s = %v", slug, env.Data)
		}
	}
}
