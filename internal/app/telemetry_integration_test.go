//go:build integration

package app

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/delivery"
	"github.com/30blackbirds/resotone/internal/httpapi"
	"github.com/30blackbirds/resotone/internal/observability"
	"github.com/30blackbirds/resotone/internal/persistence"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/schema/fixture"
	"github.com/30blackbirds/resotone/internal/testfake"
	"github.com/30blackbirds/resotone/internal/testpg"
	"github.com/30blackbirds/resotone/internal/users"
)

// One delivery request, then one editor request, through the server's
// instrumentation, the real routers and a real Postgres, exported to memory: it gives a server span named
// after its route, a database span as its child, a log line with the same
// trace_id, and no email address, token or client address anywhere.
func TestDeliveryRequestIsTracedWithoutPersonalData(t *testing.T) {
	ctx := context.Background()
	spans := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(
		observability.ScrubSpans(sdktrace.NewSimpleSpanProcessor(spans))))
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	otel.SetTracerProvider(tp)
	otel.SetMeterProvider(mp)
	t.Cleanup(func() {
		_ = tp.Shutdown(ctx)
		_ = mp.Shutdown(ctx)
	})

	_, dsn := testpg.PoolDSN(t)
	pool, err := persistence.NewPool(ctx, dsn) // the instrumented pool the server runs on
	if err != nil {
		t.Fatalf("NewPool: %v", err)
	}
	t.Cleanup(pool.Close)
	if _, err := persistence.Migrate(ctx, pool); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	store := content.NewPostgresStore(pool)
	tenant := uuid.New()
	album := testfake.Album(0)
	slug := strings.ToLower(strings.Join(strings.Fields(album.Title), "-"))
	doc, err := store.Create(ctx, tenant, content.CreateInput{Type: "course", Slug: slug, Title: album.Title})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := store.Publish(ctx, tenant, doc.ID); err != nil {
		t.Fatalf("Publish: %v", err)
	}
	reg, err := fixture.Registry()
	if err != nil {
		t.Fatalf("Registry: %v", err)
	}

	keys := users.NewMemoryStore()
	_, key, err := keys.CreateKey(ctx, tenant, users.NewAPIKey{Name: testfake.Venue(0).Name, Access: auth.DeliveryPublished})
	if err != nil {
		t.Fatalf("CreateKey: %v", err)
	}
	var logs bytes.Buffer
	logger := newTestLogger(&logs)
	mux := http.NewServeMux()
	mux.Handle("/delivery/", delivery.NewRouter(delivery.Deps{
		Store: store, Schemas: schema.Static{R: reg}, Keys: keys, Logger: logger,
	}))
	mux.Handle("/api/", httpapi.NewRouter(httpapi.Deps{
		Store: store, Schemas: schema.Static{R: reg}, DevHeader: true, Logger: logger,
	}))
	server := observability.Server(observability.Routes(mux), logger)
	spans.Reset() // the spans of the seeding above are not the request's

	email := testfake.Person(0).Email
	req := httptest.NewRequest(http.MethodGet,
		"/delivery/v1/course/"+slug+"?token=preview-not-a-secret&email="+url.QueryEscape(email), nil)
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Cookie", "session=cookie-not-a-secret")
	req.RemoteAddr = "203.0.113.7:4711"
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET published document = %d: %s", rec.Code, rec.Body)
	}

	got := spans.GetSpans()
	assertRequestTrace(t, got, "/delivery/v1/{type}/{slug}", logs.String())

	var rm metricdata.ResourceMetrics
	if err := reader.Collect(ctx, &rm); err != nil {
		t.Fatalf("Collect: %v", err)
	}
	exported, err := json.Marshal(struct {
		Spans   tracetest.SpanStubs
		Metrics metricdata.ResourceMetrics
	}{got, rm})
	if err != nil {
		t.Fatalf("marshal telemetry: %v", err)
	}
	for _, secret := range []string{email, url.QueryEscape(email), key, "preview-not-a-secret", "cookie-not-a-secret", "203.0.113.7"} {
		if bytes.Contains(exported, []byte(secret)) {
			t.Errorf("exported spans or metrics contain %q", secret)
		}
		if strings.Contains(logs.String(), secret) {
			t.Errorf("logs contain %q", secret)
		}
	}
	if !strings.Contains(string(exported), "resotone.delivery.request") {
		t.Error("the delivery request was not counted")
	}

	// The editor API is a second router with two muxes of its own, behind the
	// sign-in middleware: its spans are named after the innermost route too.
	spans.Reset()
	editor := httptest.NewRequest(http.MethodGet, "/api/v1/documents/"+doc.ID.String(), nil)
	editor.Header.Set("X-Dev-Tenant", tenant.String())
	rec = httptest.NewRecorder()
	server.ServeHTTP(rec, editor)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET editor document = %d: %s", rec.Code, rec.Body)
	}
	assertRequestTrace(t, spans.GetSpans(), "/api/v1/documents/{id}", logs.String())
}

// assertRequestTrace checks one request's spans: a server span named after
// route, a database span as its child, and a log line with its trace_id.
func assertRequestTrace(t *testing.T, got tracetest.SpanStubs, route, logs string) {
	t.Helper()
	var srv tracetest.SpanStub
	for _, s := range got {
		if s.SpanKind == trace.SpanKindServer {
			srv = s
		}
	}
	if srv.Name != "GET "+route {
		t.Fatalf("server span = %q; want %q (spans: %v)", srv.Name, "GET "+route, names(got))
	}
	if !hasAttr(srv.Attributes, "http.route", route) {
		t.Errorf("server span has no http.route %q: %v", route, srv.Attributes)
	}
	var dbChild bool
	for _, s := range got {
		if s.SpanKind == trace.SpanKindClient && s.Parent.SpanID() == srv.SpanContext.SpanID() &&
			hasAttr(s.Attributes, "db.system.name", "postgresql") {
			dbChild = true
		}
	}
	if !dbChild {
		t.Errorf("no database span is a child of the %s server span: %v", route, names(got))
	}
	traceID := srv.SpanContext.TraceID().String()
	if !strings.Contains(logs, `"trace_id":"`+traceID+`"`) {
		t.Errorf("no log line carries the %s request's trace_id %s:\n%s", route, traceID, logs)
	}
}

func newTestLogger(buf *bytes.Buffer) *slog.Logger {
	return slog.New(observability.NewStdoutHandler(buf, slog.LevelDebug))
}

func names(spans tracetest.SpanStubs) []string {
	out := make([]string, len(spans))
	for i, s := range spans {
		out[i] = s.Name
	}
	return out
}

func hasAttr(attrs []attribute.KeyValue, key, value string) bool {
	for _, a := range attrs {
		if string(a.Key) == key && a.Value.String() == value {
			return true
		}
	}
	return false
}
