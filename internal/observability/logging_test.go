package observability

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"

	"go.opentelemetry.io/otel"
)

func TestStdoutHandlerAddsTheTraceInsideASpan(t *testing.T) {
	memoryTelemetry(t)
	var buf bytes.Buffer
	l := slog.New(NewStdoutHandler(&buf, slog.LevelInfo)).With("service", "resotone").WithGroup("g")

	l.InfoContext(context.Background(), "outside")
	ctx, span := otel.Tracer("test").Start(context.Background(), "op")
	l.InfoContext(ctx, "inside")
	l.DebugContext(ctx, "below the level")
	span.End()

	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("got %d lines: %s", len(lines), buf.String())
	}
	if strings.Contains(lines[0], "trace_id") {
		t.Errorf("a line outside a span has a trace_id: %s", lines[0])
	}
	sc := span.SpanContext()
	for _, want := range []string{sc.TraceID().String(), sc.SpanID().String()} {
		if !strings.Contains(lines[1], want) {
			t.Errorf("line inside the span lacks %s: %s", want, lines[1])
		}
	}
}
