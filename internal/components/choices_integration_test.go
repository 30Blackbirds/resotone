//go:build integration

package components_test

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/components"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/schema"
)

func saveChoices(p pg, project uuid.UUID, c schema.Component, confirm string, options ...string) error {
	cur, err := p.svc.Get(context.Background(), project, c.ID)
	if err != nil {
		return err
	}
	_, err = p.svc.Save(context.Background(), project, c.ID, components.SaveInput{Version: cur.Version, Fields: []components.FieldInput{
		{Field: schema.Field{Name: "format", Type: schema.TypeEnum, Options: options}, ConfirmRemoved: confirm},
	}})
	return err
}

func withFormats(t *testing.T, p pg, project uuid.UUID) schema.Component {
	t.Helper()
	c := mustCreate(t, p.svc, project, "album", schema.KindContentType)
	return mustAdd(t, p.svc, project, c.ID, schema.Field{Name: "format", Type: schema.TypeEnum, Options: []string{"lp", "tape"}})
}

// US-R231 on Postgres: live, changed and binned documents are counted once
// each, another project's not at all, and the values stay.
func TestPostgresRemovingAUsedChoice(t *testing.T) {
	ctx := context.Background()
	p := pgStores(t)
	project, other := uuid.New(), uuid.New()
	c := withFormats(t, p, project)
	withFormats(t, p, other)
	mustDoc(t, p.docs, other, "album", "theirs", `{"format":"tape"}`)
	live := mustDoc(t, p.docs, project, "album", "live", `{"format":"tape"}`)
	if _, err := p.docs.Publish(ctx, project, live.ID); err != nil {
		t.Fatal(err)
	}
	edited := json.RawMessage(`{"format":"lp"}`)
	if _, err := p.docs.SaveDraft(ctx, project, live.ID, content.DraftInput{Body: &edited}); err != nil {
		t.Fatal(err)
	}
	binned := mustDoc(t, p.docs, project, "album", "binned", `{"format":"tape"}`)
	if _, err := p.docs.SoftDelete(ctx, project, binned.ID); err != nil {
		t.Fatal(err)
	}

	use, err := p.svc.ChoicesInUse(ctx, project, c.ID, "format")
	if want := []components.ChoiceUse{{Value: "lp", Documents: 1}, {Value: "tape", Documents: 2, Live: 1}}; err != nil || !reflect.DeepEqual(use, want) {
		t.Errorf("in use = %+v, %v; want %+v", use, err, want)
	}
	var re *components.RemovedError
	if err := saveChoices(p, project, c, "", "lp"); !errors.As(err, &re) || !reflect.DeepEqual(re.Fields[0].Choices, []components.ChoiceUse{{Value: "tape", Documents: 2, Live: 1}}) {
		t.Fatalf("unconfirmed = %v", err)
	}
	if err := saveChoices(p, project, c, re.Fields[0].Confirm, "lp"); err != nil {
		t.Fatal(err)
	}
	got, err := p.docs.Get(ctx, project, live.ID)
	if err != nil || got.Status != content.StatusPublished {
		t.Fatalf("live = %+v, %v", got, err)
	}
	wantBody(t, "live", got.Body, `{"format":"tape"}`)
}

// pickStore calls pick when a change is about to write the component, after it
// has counted the documents.
type pickStore struct {
	components.Store
	pick func()
}

type pickTx struct {
	components.Tx
	pick func()
}

func (s pickStore) Change(ctx context.Context, project uuid.UUID, fn func(components.Tx) error) error {
	return s.Store.Change(ctx, project, func(tx components.Tx) error { return fn(pickTx{tx, s.pick}) })
}

func (t pickTx) Update(c schema.Component, ifVersion int) (schema.Component, error) {
	t.pick()
	return t.Tx.Update(c, ifVersion)
}

// Somebody picks the choice while it is removed. A removal goes through only
// when it counted every document that holds it: one saved before the count asks
// again, and one saved after it waits until the choice is gone.
func TestPostgresRemovingAChoiceThatIsBeingPicked(t *testing.T) {
	p := pgStores(t)
	project := uuid.New()
	c := withFormats(t, p, project)
	mustDoc(t, p.docs, project, "album", "first", `{"format":"tape"}`)
	refused := func(confirm string, documents int) string {
		t.Helper()
		var re *components.RemovedError
		if err := saveChoices(p, project, c, confirm, "lp"); !errors.As(err, &re) || re.Fields[0].Choices[0].Documents != documents {
			t.Fatalf("remove = %v, want it refused for %d documents", err, documents)
		}
		return re.Fields[0].Confirm
	}
	old := refused("", 1)
	mustDoc(t, p.docs, project, "album", "second", `{"format":"tape"}`)
	confirm := refused(old, 2)

	saved := make(chan error, 1)
	p.svc.Store = pickStore{p.svc.Store, func() {
		go func() {
			_, err := p.docs.Create(context.Background(), project, content.CreateInput{Type: "album", Slug: "third", Title: "third", Body: json.RawMessage(`{"format":"tape"}`)})
			saved <- err
		}()
		select {
		case err := <-saved:
			t.Errorf("a document was saved between the count and the removal (%v)", err)
			saved <- err
		case <-time.After(500 * time.Millisecond):
		}
	}}
	if err := saveChoices(p, project, c, confirm, "lp"); err != nil {
		t.Fatalf("confirmed = %v", err)
	}
	if err := <-saved; err != nil {
		t.Errorf("the document that waited = %v", err)
	}
}
