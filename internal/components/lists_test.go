package components

import (
	"errors"
	"testing"

	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/lists"
	"github.com/30blackbirds/resotone/internal/schema"
)

// Lists ask the components what uses them (US-R255, US-R256): the option
// fields that name the list, and the documents, the bin included, holding a
// value in one of them, as a document's own field or nested.
func TestListUsage(t *testing.T) {
	f := newFixture(t)
	genre := schema.Field{Name: "genre", Type: schema.TypeEnum, List: "genres"}
	styles := schema.Field{Name: "styles", Type: schema.TypeEnum, List: "genres", Multiple: true}
	f.put("band", schema.KindContentType, genre, schema.Field{Name: "mood", Type: schema.TypeEnum, Options: []string{"x"}})
	f.put("setlist", schema.KindNestable, styles)
	u := ListUsage{Service: f.svc}

	refs, err := u.FieldsUsing(f.ctx, f.project, "genres")
	want := []lists.FieldRef{{Component: "band", Field: "genre"}, {Component: "setlist", Field: "styles"}}
	if err != nil || len(refs) != 2 || refs[0] != want[0] || refs[1] != want[1] {
		t.Fatalf("FieldsUsing = %+v, %v", refs, err)
	}
	if refs, _ := u.FieldsUsing(f.ctx, f.project, "venues"); refs == nil || len(refs) != 0 {
		t.Fatalf("an unused list: %#v; want an empty list", refs)
	}

	f.doc("band", "a", `{"genre":"`+rockValue+`"}`)
	binned := f.doc("band", "b", `{"genre":"`+rockValue+`"}`)
	if _, err := f.docs.SoftDelete(f.ctx, f.project, binned.ID); err != nil {
		t.Fatal(err)
	}
	f.doc("page", "c", `{"blocks":[{"_type":"setlist","styles":["`+popValue+`","`+rockValue+`"]}]}`)
	f.doc("band", "d", `{"genre":"`+popValue+`"}`)
	f.doc("other", "e", `{"genre":"`+rockValue+`"}`) // not a band: its genre is not the list field

	n, held, err := u.DocumentsHolding(f.ctx, f.project, "genres", rockValue)
	if err != nil || n != 3 || len(held) != 2 {
		t.Fatalf("DocumentsHolding(rock) = %d, %+v, %v; want 3 documents in 2 fields", n, held, err)
	}
	// A published document is counted once, not again for its history.
	f.published("band", "p", `{"genre":"`+popValue+`"}`)
	if n, _, _ := u.DocumentsHolding(f.ctx, f.project, "genres", popValue); n != 3 {
		t.Fatalf("DocumentsHolding(pop) = %d; want 3", n)
	}
	if n, held, _ := u.DocumentsHolding(f.ctx, f.project, "genres", jazzValue); n != 0 || held != nil {
		t.Fatalf("a value nobody holds: %d, %+v", n, held)
	}
	if n, _, _ := u.DocumentsHolding(f.ctx, f.project, "venues", rockValue); n != 0 {
		t.Fatalf("a list no field uses: %d", n)
	}
}

func TestListUsageFaults(t *testing.T) {
	f := newFixture(t)
	f.put("band", schema.KindContentType, schema.Field{Name: "genre", Type: schema.TypeEnum, List: "genres"})
	for _, step := range []string{"list", "components", "bodies"} {
		u := ListUsage{Service: &Service{Store: &faultStore{MemoryStore: f.store, fail: step}}}
		_, err1 := u.FieldsUsing(f.ctx, f.project, "genres")
		_, _, err2 := u.DocumentsHolding(f.ctx, f.project, "genres", rockValue)
		if !errors.Is(err1, errFault) && !errors.Is(err2, errFault) {
			t.Errorf("%s: %v, %v", step, err1, err2)
		}
	}
	// A body that is not JSON holds no value.
	u := ListUsage{Service: &Service{Store: &faultStore{MemoryStore: f.store, extra: []content.Body{{Type: "band", Raw: []byte("{")}}}}}
	if n, _, err := u.DocumentsHolding(f.ctx, f.project, "genres", rockValue); err != nil || n != 0 {
		t.Fatalf("not JSON: %d, %v", n, err)
	}
}
