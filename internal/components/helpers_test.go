package components

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/schema"
)

// fixture is one project with an in-memory component store beside an
// in-memory content store, and a Service that counts its Changed calls.
type fixture struct {
	t       *testing.T
	ctx     context.Context
	project uuid.UUID
	docs    *content.MemoryStore
	store   *MemoryStore
	svc     *Service
	changed []uuid.UUID
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{t: t, ctx: context.Background(), project: uuid.New(), docs: content.NewMemoryStore()}
	f.store = NewMemoryStore(f.docs)
	f.svc = &Service{Store: f.store, Changed: func(p uuid.UUID) { f.changed = append(f.changed, p) }}
	return f
}

// put stores a component as it is and returns it with its ID and version.
func (f *fixture) put(name string, kind schema.Kind, fields ...schema.Field) schema.Component {
	f.t.Helper()
	if fields == nil {
		fields = []schema.Field{}
	}
	c := schema.Component{ID: uuid.New(), Name: name, Kind: kind, Fields: fields, Version: 1}
	f.store.Put(f.project, c)
	return c
}

func (f *fixture) get(id uuid.UUID) schema.Component {
	f.t.Helper()
	c, err := f.svc.Get(f.ctx, f.project, id)
	if err != nil {
		f.t.Fatalf("Get(%s): %v", id, err)
	}
	return c
}

// doc creates a draft document of typ with body.
func (f *fixture) doc(typ, slug, body string) content.Document {
	f.t.Helper()
	d, err := f.docs.Create(f.ctx, f.project, content.CreateInput{Type: typ, Slug: slug, Title: slug, Body: json.RawMessage(body)})
	if err != nil {
		f.t.Fatalf("Create doc %s: %v", slug, err)
	}
	return d
}

// published creates a document and publishes it, so its body is also in
// the history.
func (f *fixture) published(typ, slug, body string) content.Document {
	f.t.Helper()
	d := f.doc(typ, slug, body)
	if _, err := f.docs.Publish(f.ctx, f.project, d.ID); err != nil {
		f.t.Fatalf("Publish %s: %v", slug, err)
	}
	return d
}

func (f *fixture) document(id uuid.UUID) content.Document {
	f.t.Helper()
	d, err := f.docs.Get(f.ctx, f.project, id)
	if err != nil {
		f.t.Fatalf("Get doc: %v", err)
	}
	return d
}

// assertBody compares a document's live body and every history body with
// want, as decoded JSON.
func (f *fixture) assertBody(id uuid.UUID, want string) {
	f.t.Helper()
	assertJSON(f.t, "live body", f.document(id).Body, want)
	vs, err := f.docs.ListVersions(f.ctx, f.project, id)
	if err != nil {
		f.t.Fatal(err)
	}
	for _, v := range vs {
		assertJSON(f.t, "history body", v.Body, want)
	}
}

func assertJSON(t *testing.T, what string, got json.RawMessage, want string) {
	t.Helper()
	var g, w any
	if err := json.Unmarshal(got, &g); err != nil {
		t.Fatalf("%s: %v", what, err)
	}
	if err := json.Unmarshal([]byte(want), &w); err != nil {
		t.Fatalf("want: %v", err)
	}
	if !reflect.DeepEqual(g, w) {
		t.Errorf("%s = %s, want %s", what, got, want)
	}
}

func fieldNames(c schema.Component) []string {
	out := []string{}
	for _, fl := range c.Fields {
		n := fl.Name
		if fl.Removed {
			n += "(removed)"
		}
		out = append(out, n)
	}
	return out
}

func inputs(fields ...schema.Field) []FieldInput {
	out := make([]FieldInput, 0, len(fields))
	for _, fl := range fields {
		out = append(out, FieldInput{Field: fl})
	}
	return out
}

func str(name string) schema.Field  { return schema.Field{Name: name, Type: schema.TypeString} }
func text(name string) schema.Field { return schema.Field{Name: name, Type: schema.TypeText} }
