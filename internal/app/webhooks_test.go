package app

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/webhooks"
)

func TestNewWebhookService(t *testing.T) {
	registry, err := schema.DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	ctx := context.Background()
	secret := "a-signing-value-for-tests"
	withSecret := webhooks.Input{Name: "n", URL: "https://hooks.example.org/x", Events: []string{webhooks.EventPublished}, Secret: &secret}

	t.Run("without a key a secret is refused, not stored readable", func(t *testing.T) {
		svc, err := newWebhookService("", nil, registry, logger)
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
		svc, err := newWebhookService(strings.Repeat("k", webhooks.MinKeyLen), nil, registry, logger)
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
		_, err := newWebhookService("too-short-key", nil, registry, logger)
		if err == nil || !strings.Contains(err.Error(), "RESONANS_WEBHOOK_KEY") || strings.Contains(err.Error(), "too-short-key") {
			t.Fatalf("err = %v", err)
		}
	})
}
