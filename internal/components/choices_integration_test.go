//go:build integration

package components_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"testing"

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

// Somebody picks the choice in document after document while it is removed. A
// removal goes through only when it counted every document that holds it.
func TestPostgresRemovingAChoiceThatIsBeingPicked(t *testing.T) {
	p := pgStores(t)
	project := uuid.New()
	c := withFormats(t, p, project)
	mustDoc(t, p.docs, project, "album", "first", `{"format":"tape"}`)
	const more = 20
	// The model of the writer is read once: a write checked against choices
	// that changed since is refused.
	writer := withModel(t, p, project)
	stored := make(chan int, 1)
	failed := make(chan error, 1)
	go func() {
		n := 1
		for i := range more {
			_, err := p.docs.Create(writer, project, content.CreateInput{Type: "album", Slug: fmt.Sprintf("d%d", i), Title: "d", Body: json.RawMessage(`{"format":"tape"}`)})
			if errors.Is(err, content.ErrModelChanged) {
				break
			}
			if err != nil {
				failed <- err
				break
			}
			n++
		}
		stored <- n
	}()
	confirm, counted := "", 0
	for {
		err := saveChoices(p, project, c, confirm, "lp")
		if err == nil {
			break
		}
		var re *components.RemovedError
		if !errors.As(err, &re) {
			t.Fatalf("remove: %v", err)
		}
		confirm, counted = re.Fields[0].Confirm, re.Fields[0].Choices[0].Documents
	}
	held := <-stored
	select {
	case err := <-failed:
		t.Fatal(err)
	default:
	}
	if counted != held {
		t.Errorf("confirmed for %d documents, %d hold the choice", counted, held)
	}
}
