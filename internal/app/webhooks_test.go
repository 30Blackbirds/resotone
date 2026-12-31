package app

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/30blackbirds/resotone/internal/schema/fixture"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/webhooks"
)

func TestNewWebhookService(t *testing.T) {
	registry, err := fixture.Registry()
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	ctx := context.Background()
	secret := "a-signing-value-for-tests"
	withSecret := webhooks.Input{Name: "n", URL: "https://hooks.example.org/x", Events: []string{webhooks.EventPublished}, Secret: &secret}

	t.Run("without a key a secret is refused, not stored readable", func(t *testing.T) {
		svc, _, err := newWebhookService("", nil, content.NewMemoryStore(), nil, schema.Static{R: registry}, nil, logger)
		if err != nil {
			t.Fatal(err)
		}
		if svc.CanStoreSecrets() {
			t.Fatal("no key, yet the service says it can store secrets")
		}
		if _, err := svc.Create(ctx, uuid.New(), withSecret); !errors.Is(err, webhooks.ErrNoKey) {
			t.Fatalf("err = %v; want ErrNoKey", err)
		}
	})

	t.Run("with a key a secret is stored, and content types come from the registry", func(t *testing.T) {
		svc, _, err := newWebhookService(strings.Repeat("k", webhooks.MinKeyLen), nil, content.NewMemoryStore(), nil, schema.Static{R: registry}, nil, logger)
		if err != nil {
			t.Fatal(err)
		}
		got, err := svc.Create(ctx, uuid.New(), withSecret)
		if err != nil || !got.HasSecret {
			t.Fatalf("create = %+v, %v", got, err)
		}
		unknown := withSecret
		unknown.ContentTypes = []string{"no-such-type"}
		if _, err := svc.Create(ctx, uuid.New(), unknown); !errors.Is(err, webhooks.ErrInvalid) {
			t.Fatalf("unknown content type = %v; want ErrInvalid", err)
		}
		known := withSecret
		known.ContentTypes = []string{"post"}
		if _, err := svc.Create(ctx, uuid.New(), known); err != nil {
			t.Fatalf("known content type: %v", err)
		}
	})

	t.Run("a short key is an error naming the variable, not the value", func(t *testing.T) {
		_, _, err := newWebhookService("too-short-key", nil, content.NewMemoryStore(), nil, schema.Static{R: registry}, nil, logger)
		if err == nil || !strings.Contains(err.Error(), "RESONANS_WEBHOOK_KEY") || strings.Contains(err.Error(), "too-short-key") {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("the content store reports its changes to the queue", func(t *testing.T) {
		docs := content.NewMemoryStore()
		svc, _, err := newWebhookService("", nil, docs, nil, schema.Static{R: registry}, nil, logger)
		if err != nil {
			t.Fatal(err)
		}
		tenant := uuid.New()
		target, err := svc.Create(ctx, tenant, webhooks.Input{Name: "n", URL: "https://hooks.example.org/x", Events: []string{webhooks.EventPublished}, BodyMode: webhooks.BodyEmpty})
		if err != nil {
			t.Fatal(err)
		}
		doc, err := docs.Create(ctx, tenant, content.CreateInput{Type: "post", Slug: "a", Title: "A"})
		if err != nil {
			t.Fatal(err)
		}
		if rows, _ := svc.Log(ctx, tenant, target.ID, 0); len(rows) != 0 {
			t.Fatalf("a draft queued %d deliveries", len(rows))
		}
		if _, err := docs.Publish(ctx, tenant, doc.ID); err != nil {
			t.Fatal(err)
		}
		rows, err := svc.Log(ctx, tenant, target.ID, 0)
		if err != nil || len(rows) != 1 || rows[0].State != webhooks.StatePending || rows[0].Event.Type != webhooks.EventPublished {
			t.Fatalf("after a publish the log is %+v, %v; want one pending published row", rows, err)
		}
	})
}
