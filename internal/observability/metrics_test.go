package observability

import (
	"bytes"
	"context"
	"testing"
)

func TestBusinessCounters(t *testing.T) {
	tm := memoryTelemetry(t)
	ctx := context.Background()
	DocumentsPublished(ctx, "editor", 1)
	DocumentsPublished(ctx, "schedule", 0) // nothing ran: no point
	AssetUploaded(ctx, "image")
	DeliveryRequest(ctx)

	m := tm.metrics(t)
	for _, want := range []string{
		"resotone.document.published", `"Value":"editor"`, "resotone.asset.uploaded",
		`"Value":"image"`, "resotone.delivery.request",
	} {
		if !bytes.Contains(m, []byte(want)) {
			t.Errorf("metrics lack %s: %s", want, m)
		}
	}
	if bytes.Contains(m, []byte(`"Value":"schedule"`)) {
		t.Errorf("a run that published nothing was counted: %s", m)
	}
}
