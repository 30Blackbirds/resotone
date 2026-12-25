package observability

import (
	"context"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

// Business counters: whether Resotone does its job. Their labels are a fixed,
// small set of values; never a tenant, user, document or request id.
//
// Each count asks the current global meter provider for its instrument (the
// SDK returns the same one every time), so it counts through whatever Setup
// installed, and nothing without export.

const meterName = "github.com/30blackbirds/resotone"

func count(ctx context.Context, name, unit, desc string, n int64, attrs ...attribute.KeyValue) {
	c, err := otel.Meter(meterName).Int64Counter(name, metric.WithUnit(unit), metric.WithDescription(desc))
	if err != nil {
		otel.Handle(err)
		return
	}
	c.Add(ctx, n, metric.WithAttributes(attrs...))
}

// DocumentsPublished counts n documents published by trigger ("editor" or
// "schedule").
func DocumentsPublished(ctx context.Context, trigger string, n int) {
	if n > 0 {
		count(ctx, "resotone.document.published", "{document}",
			"Documents published, by trigger (editor or schedule).", int64(n),
			attribute.String("trigger", trigger))
	}
}

// AssetUploaded counts one stored asset of kind (image or file).
func AssetUploaded(ctx context.Context, kind string) {
	count(ctx, "resotone.asset.uploaded", "{asset}", "Assets stored, by kind.", 1,
		attribute.String("kind", kind))
}

// APIKeyCreated and APIKeyRevoked count keys by access: what a delivery key
// reads (published or preview), or the role of a key for scripts and agents.
func APIKeyCreated(ctx context.Context, access string) {
	count(ctx, "resotone.apikey.created", "{key}", "API keys created, by access.", 1, attribute.String("access", access))
}

// APIKeyRevoked counts one revoked key; see APIKeyCreated.
func APIKeyRevoked(ctx context.Context, access string) {
	count(ctx, "resotone.apikey.revoked", "{key}", "API keys revoked, by access.", 1, attribute.String("access", access))
}

// DeliveryRequest counts one request to the delivery API.
func DeliveryRequest(ctx context.Context) {
	count(ctx, "resotone.delivery.request", "{request}", "Requests to the delivery API.", 1)
}
