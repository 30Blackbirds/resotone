//go:build integration

package content

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/schema"
)

// modelOf stores a content type with one asset field and returns a request's
// context with the model as it was read then.
func modelOf(t *testing.T, app *PostgresStore, tenant, id uuid.UUID, several bool) context.Context {
	t.Helper()
	ctx := context.Background()
	c := schema.Component{ID: id, Name: "page", Kind: schema.KindContentType, Fields: []schema.Field{{Name: "pictures", Type: schema.TypeAsset, Multiple: several}}}
	fields, _ := json.Marshal(c.Fields)
	tx, err := app.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, "select set_config('app.tenant_id', $1, true)", tenant.String()); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `insert into resonans_app.components (id, tenant_id, name, kind, fields) values ($1, $2, $3, $4, $5)
		on conflict (id) do update set fields = excluded.fields`, id, tenant, c.Name, c.Kind, fields); err != nil {
		t.Fatalf("store the model: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	return schema.WithRegistry(ctx, schema.Build([]schema.Component{c}))
}

// A body is stored only when the asset fields it was checked against are still
// the project's, and an old version is given their shape (US-R228 AC-7).
func TestPostgresWritesFollowTheModel(t *testing.T) {
	app, _ := stores(t)
	tenant, id := uuid.New(), uuid.New()
	several := modelOf(t, app, tenant, id, true)
	body := json.RawMessage(`{"pictures":["a","b"]}`)
	d, err := app.Create(several, tenant, CreateInput{Type: "page", Slug: genreName(0), Title: genreName(0), Body: body})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.Publish(several, tenant, d.ID); err != nil {
		t.Fatal(err)
	}

	one := modelOf(t, app, tenant, id, false)
	for name, write := range map[string]func() error{
		"Create": func() error {
			_, err := app.Create(several, tenant, CreateInput{Type: "page", Slug: genreName(1), Title: genreName(1), Body: body})
			return err
		},
		"Update":         func() error { _, err := app.Update(several, tenant, d.ID, UpdateInput{Body: &body}); return err },
		"SaveDraft":      func() error { _, err := app.SaveDraft(several, tenant, d.ID, DraftInput{Body: &body}); return err },
		"RestoreVersion": func() error { _, err := app.RestoreVersion(several, tenant, d.ID, 1, nil); return err },
	} {
		if err := write(); !errors.Is(err, ErrModelChanged) {
			t.Errorf("%s with the model from before = %v, want ErrModelChanged", name, err)
		}
	}
	restored, err := app.RestoreVersion(one, tenant, d.ID, 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(restored.Body, &got); err != nil || got["pictures"] != "a" {
		t.Errorf("restored = %s, %v; want the first file", restored.Body, err)
	}
	// The model of another project never passes for this one's.
	if _, err := app.Create(modelOf(t, app, uuid.New(), uuid.New(), true), tenant, CreateInput{Type: "page", Slug: "x", Title: "x"}); !errors.Is(err, ErrModelChanged) {
		t.Errorf("a write checked against another project's model = %v", err)
	}
}

func TestPostgresModelLockFailures(t *testing.T) {
	app, _ := stores(t)
	ctx, cancel := context.WithCancel(context.Background())
	tx, err := app.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	cancel()
	if err := LockModel(ctx, tx, uuid.New(), true); err == nil {
		t.Error("no error from a lock that was not taken")
	}
	if _, err := checkModel(schema.WithRegistry(ctx, schema.Build([]schema.Component{{Name: "page"}})), tx, "page", nil); err == nil {
		t.Error("no error from a model that was not read")
	}
}
