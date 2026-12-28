package observability

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
)

// telemetry installs in-memory trace and metric providers as the globals for
// one test, as Setup installs the exporting ones.
type telemetry struct {
	spans  *tracetest.InMemoryExporter
	reader *sdkmetric.ManualReader
}

func memoryTelemetry(t *testing.T) telemetry {
	t.Helper()
	spans := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(ScrubSpans(sdktrace.NewSimpleSpanProcessor(spans))))
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	prevTP, prevMP, prevProp := otel.GetTracerProvider(), otel.GetMeterProvider(), otel.GetTextMapPropagator()
	otel.SetTracerProvider(tp)
	otel.SetMeterProvider(mp)
	otel.SetTextMapPropagator(propagation.TraceContext{})
	t.Cleanup(func() {
		otel.SetTracerProvider(prevTP)
		otel.SetMeterProvider(prevMP)
		otel.SetTextMapPropagator(prevProp)
		_ = tp.Shutdown(context.Background())
		_ = mp.Shutdown(context.Background())
	})
	return telemetry{spans: spans, reader: reader}
}

func (tm telemetry) metrics(t *testing.T) []byte {
	t.Helper()
	var rm metricdata.ResourceMetrics
	if err := tm.reader.Collect(context.Background(), &rm); err != nil {
		t.Fatalf("Collect: %v", err)
	}
	b, err := json.Marshal(rm)
	if err != nil {
		t.Fatalf("marshal metrics: %v", err)
	}
	return b
}

// nested mirrors the server: an outer mux mounting a router whose own mux,
// behind a middleware that copies the request, matches the route.
func nested(t *testing.T) http.Handler {
	t.Helper()
	inner := http.NewServeMux()
	inner.HandleFunc("GET /api/v1/docs/{id}", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	})
	copying := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(r.Context()))
		})
	}
	outer := http.NewServeMux()
	outer.Handle("/api/", copying(Routes(inner)))
	outer.HandleFunc("/healthz", func(http.ResponseWriter, *http.Request) {})
	return Routes(outer)
}

func TestServerNamesSpansAfterTheInnermostRoute(t *testing.T) {
	tm := memoryTelemetry(t)
	var logs bytes.Buffer
	logger := slog.New(NewStdoutHandler(&logs, slog.LevelDebug))
	h := Server(nested(t), logger)

	for _, path := range []string{"/api/v1/docs/42", "/api/nowhere", "/healthz", "/missing"} {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, path, nil))
	}

	var got []string
	for _, s := range tm.spans.GetSpans() {
		got = append(got, s.Name)
	}
	want := []string{"GET /api/v1/docs/{id}", "GET /api/", "GET /healthz", "GET"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("span names = %q; want %q", got, want)
	}
	first := tm.spans.GetSpans()[0]
	if !strings.Contains(logs.String(), `"trace_id":"`+first.SpanContext.TraceID().String()+`"`) ||
		!strings.Contains(logs.String(), `"route":"/api/v1/docs/{id}","status":418`) {
		t.Errorf("no http_request line for the first request with its trace_id:\n%s", logs.String())
	}
	if !strings.Contains(logs.String(), `"level":"DEBUG","msg":"http_request","method":"GET","route":"/healthz"`) {
		t.Errorf("the probe did not log at debug:\n%s", logs.String())
	}
	m := tm.metrics(t)
	if !bytes.Contains(m, []byte("http.server.request.duration")) || !bytes.Contains(m, []byte("/api/v1/docs/{id}")) {
		t.Errorf("no duration histogram labeled by route: %s", m)
	}
	if bytes.Contains(m, []byte("/api/v1/docs/42")) {
		t.Errorf("a raw path reached a metric label: %s", m)
	}
}

// A path can hold a secret (an invitation's link), so a server span carries
// the route's template in its place, also when no route matched or it panicked.
func TestServerSpansCarryNoRawPath(t *testing.T) {
	tm := memoryTelemetry(t)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /links/{token}", func(http.ResponseWriter, *http.Request) {})
	mux.HandleFunc("GET /panics/{token}", func(http.ResponseWriter, *http.Request) { panic("boom") })
	h := Server(Routes(mux), slog.New(slog.DiscardHandler))
	want := map[string]string{"/links/s3cret": "/links/{token}", "/links/s3cret/typo": "", "/panics/s3cret": "/panics/{token}"}
	for path, template := range want {
		tm.spans.Reset()
		func() {
			defer func() { _ = recover() }()
			h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, path, nil))
		}()
		spans := tm.spans.GetSpans()
		if len(spans) != 1 {
			t.Fatalf("%s: %d spans", path, len(spans))
		}
		seen := false
		for _, a := range spans[0].Attributes {
			if strings.Contains(a.Value.String(), "s3cret") {
				t.Errorf("%s: %s = %q", path, a.Key, a.Value.String())
			}
			if a.Key == "url.path" {
				seen = true
				if a.Value.AsString() != template {
					t.Errorf("%s: url.path = %q, want %q", path, a.Value.AsString(), template)
				}
			}
		}
		if !seen {
			t.Errorf("%s: no url.path", path)
		}
	}
}

func TestTransportStartsAClientSpanAndPropagates(t *testing.T) {
	tm := memoryTelemetry(t)
	var traceparent string
	target := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		traceparent = r.Header.Get("Traceparent")
	}))
	t.Cleanup(target.Close)

	ctx, parent := otel.Tracer("test").Start(context.Background(), "parent")
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, target.URL+"/hook?token=secret", nil)
	resp, err := (&http.Client{Transport: Transport(nil)}).Do(req)
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	_ = resp.Body.Close()
	parent.End()

	if !strings.Contains(traceparent, parent.SpanContext().TraceID().String()) {
		t.Errorf("traceparent %q does not carry trace %s", traceparent, parent.SpanContext().TraceID())
	}
	var client bool
	for _, s := range tm.spans.GetSpans() {
		if s.SpanKind == trace.SpanKindClient {
			client = true
			for _, a := range s.Attributes {
				if strings.Contains(a.Value.String(), "secret") {
					t.Errorf("client span attribute %s leaks the query", a.Key)
				}
			}
		}
	}
	if !client {
		t.Error("no client span")
	}
}

func TestRouteOf(t *testing.T) {
	for in, want := range map[string]string{
		"":                           "",
		"/healthz":                   "/healthz",
		"GET /delivery/v1/{type}":    "/delivery/v1/{type}",
		"GET example.test/v1/{id}":   "/v1/{id}",
		"POST  /api/v1/docs/{id...}": "/api/v1/docs/{id...}",
		"GET /v1/{type}/{slug...}":   "/v1/{type}/{slug}",
	} {
		if got := RouteOf(in); got != want {
			t.Errorf("RouteOf(%q) = %q; want %q", in, got, want)
		}
	}
}
