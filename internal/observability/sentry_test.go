package observability

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/getsentry/sentry-go"
	"go.opentelemetry.io/otel/trace"

	"github.com/30blackbirds/resotone/internal/testfake"
)

// recordingTransport keeps events in memory instead of sending them.
type recordingTransport struct {
	mu     sync.Mutex
	events []*sentry.Event
}

func (r *recordingTransport) Configure(sentry.ClientOptions) {}
func (r *recordingTransport) SendEvent(e *sentry.Event) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, e)
}
func (r *recordingTransport) Flush(time.Duration) bool                { return true }
func (r *recordingTransport) FlushWithContext(_ context.Context) bool { return true }
func (r *recordingTransport) Close()                                  {}

func (r *recordingTransport) all() []*sentry.Event {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]*sentry.Event(nil), r.events...)
}

func TestInitSentryWithoutDSNIsANoOp(t *testing.T) {
	s, err := InitSentry(SentryOptions{})
	if err != nil {
		t.Fatalf("InitSentry: %v", err)
	}
	if s.Enabled() {
		t.Fatal("Enabled() = true without a DSN")
	}
	h := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
	got := s.Middleware(h)
	if _, ok := got.(http.HandlerFunc); !ok {
		t.Errorf("Middleware wrapped the handler while disabled: %T", got)
	}
	s.CaptureError(errors.New("ignored"))
	s.Flush(time.Millisecond)
}

func TestInitSentryRejectsAMalformedDSN(t *testing.T) {
	if _, err := InitSentry(SentryOptions{DSN: "not a dsn"}); err == nil {
		t.Fatal("expected an error for a malformed DSN")
	}
}

func TestPanicIsReportedScrubbedAndRepanicked(t *testing.T) {
	tr := &recordingTransport{}
	if err := sentry.Init(sentry.ClientOptions{
		Dsn:        "https://public@example.invalid/1",
		Transport:  tr,
		BeforeSend: scrubEvent,
	}); err != nil {
		t.Fatalf("sentry.Init: %v", err)
	}
	t.Cleanup(func() { _ = sentry.Init(sentry.ClientOptions{}) })

	s := Sentry{enabled: true}
	h := s.Middleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("boom")
	}))
	req := httptest.NewRequest(http.MethodPost, "/api/v1/docs?token=secret", nil)
	req.Header.Set("Authorization", "Bearer secret")
	req.Header.Set("Cookie", "session=secret")
	req.RemoteAddr = "203.0.113.7:1234"

	func() {
		defer func() {
			if recover() == nil {
				t.Error("panic was swallowed; want it re-raised")
			}
		}()
		h.ServeHTTP(httptest.NewRecorder(), req)
	}()

	events := tr.all()
	if len(events) != 1 {
		t.Fatalf("got %d events, want 1", len(events))
	}
	e := events[0]
	if e.Request == nil || e.Request.Method != http.MethodPost {
		t.Fatalf("request method not kept: %+v", e.Request)
	}
	if len(e.Request.Headers) != 0 || e.Request.Cookies != "" || e.Request.QueryString != "" ||
		e.Request.Data != "" || len(e.Request.Env) != 0 {
		t.Errorf("request data left in event: %+v", e.Request)
	}
	if e.User.IPAddress != "" || e.User.ID != "" || e.User.Email != "" {
		t.Errorf("user data left in event: %+v", e.User)
	}
}

// The report of a panic names the route, never the path: it can hold a token.
func TestPanicReportCarriesTheRouteNotThePath(t *testing.T) {
	tr := &recordingTransport{}
	if err := sentry.Init(sentry.ClientOptions{Dsn: "https://public@example.invalid/1", Transport: tr, BeforeSend: scrubEvent}); err != nil {
		t.Fatalf("sentry.Init: %v", err)
	}
	t.Cleanup(func() { _ = sentry.Init(sentry.ClientOptions{}) })
	mux := http.NewServeMux()
	mux.HandleFunc("GET /links/{token}", func(http.ResponseWriter, *http.Request) { panic("boom") })
	h := Server(Sentry{enabled: true}.Middleware(Routes(mux)), slog.New(slog.DiscardHandler))
	func() {
		defer func() { _ = recover() }()
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/links/s3cret", nil))
	}()
	events := tr.all()
	if len(events) != 1 || events[0].Request == nil {
		t.Fatalf("events = %+v", events)
	}
	if got := events[0].Request.URL; !strings.HasSuffix(got, "/links/{token}") {
		t.Errorf("url = %q", got)
	}
	if b, _ := json.Marshal(events[0]); strings.Contains(string(b), "s3cret") {
		t.Errorf("the token reached the report: %s", b)
	}
}

func TestScrubEventHandlesNil(t *testing.T) {
	if scrubEvent(nil, nil) != nil {
		t.Error("scrubEvent(nil) != nil")
	}
}

func TestPanicCarriesTheTraceAndMasksPersonalData(t *testing.T) {
	memoryTelemetry(t)
	tr := &recordingTransport{}
	if err := sentry.Init(sentry.ClientOptions{
		Dsn:        "https://public@example.invalid/1",
		Transport:  tr,
		BeforeSend: scrubEvent,
	}); err != nil {
		t.Fatalf("sentry.Init: %v", err)
	}
	t.Cleanup(func() { _ = sentry.Init(sentry.ClientOptions{}) })

	email := testfake.Person(3).Email
	var traceID string
	h := Server(Sentry{enabled: true}.Middleware(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		traceID = trace.SpanContextFromContext(r.Context()).TraceID().String()
		panic(errors.New("no account for " + email))
	})), slog.New(slog.DiscardHandler))

	func() {
		defer func() { _ = recover() }()
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/x", nil))
	}()

	events := tr.all()
	if len(events) != 1 {
		t.Fatalf("got %d events", len(events))
	}
	e := events[0]
	if traceID == "" || e.Tags["trace_id"] != traceID || e.Contexts["trace"]["trace_id"] != traceID {
		t.Errorf("event trace = tag %q, context %v; want %q", e.Tags["trace_id"], e.Contexts["trace"], traceID)
	}
	for _, ex := range e.Exception {
		if strings.Contains(ex.Value, email) {
			t.Errorf("exception value leaks the email: %q", ex.Value)
		}
	}
}
