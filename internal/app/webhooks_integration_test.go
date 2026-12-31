//go:build integration

package app

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/components"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/persistence"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/testpg"
	"github.com/30blackbirds/resotone/internal/webhooks"
)

// US-R153: on Postgres a removed navigation reaches the webhooks as one
// "deleted", through the queue the server wires to the component store.
func TestARemovedNavigationReachesTheWebhooks(t *testing.T) {
	ctx := context.Background()
	pool, dsn := testpg.PoolDSN(t)
	if _, err := persistence.Migrate(ctx, pool); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	app := testpg.AppPool(t, pool, dsn, "webhooks_it_app")
	docs, comps := content.NewPostgresStore(app), components.NewPostgresStore(app)
	hooks, _, err := newWebhookService("", app, docs, comps, &components.Registries{Store: comps}, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	project := uuid.New()
	target, err := hooks.Create(ctx, project, webhooks.Input{Name: "n", URL: "https://hooks.example.org/x", Events: []string{webhooks.EventDeleted}, BodyMode: webhooks.BodyEmpty})
	if err != nil {
		t.Fatal(err)
	}
	svc, nav := &components.Service{Store: comps}, schema.NewNavigation("Header")
	c, err := svc.Create(ctx, project, nav.Name, nav.Kind, nav.Fields...)
	if err != nil {
		t.Fatal(err)
	}
	d, err := docs.Create(ctx, project, content.CreateInput{Type: "Header", Slug: "header", Title: "Header"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := docs.Publish(ctx, project, d.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.RemoveNavigation(ctx, project, c.ID); err != nil {
		t.Fatal(err)
	}
	rows, err := hooks.Log(ctx, project, target.ID, 0)
	if err != nil || len(rows) != 1 || rows[0].Event.Type != webhooks.EventDeleted || rows[0].Event.DocumentID == nil || *rows[0].Event.DocumentID != d.ID {
		t.Fatalf("the log is %+v, %v; want one deleted for the menu", rows, err)
	}
}
