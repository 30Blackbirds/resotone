package observability

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/getsentry/sentry-go"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"

	"github.com/30blackbirds/resotone/internal/testfake"
)

func TestSensitiveKey(t *testing.T) {
	for key, want := range map[string]bool{
		"email":                             true,
		"user.email":                        true,
		"app.person_email":                  true,
		"http.request.header.authorization": true,
		"http.request.header.cookie":        true,
		"token":                             true,
		"preview_token":                     true,
		"client.address":                    true,
		"network.peer.address":              true,
		"url.query":                         true,
		"db.query.parameter.0":              true,
		"user.name":                         true,
		"user.id":                           false,
		"tenant.id":                         false,
		"enduser.id":                        false,
		"email_verified":                    false,
		"http.route":                        false,
	} {
		if got := SensitiveKey(key); got != want {
			t.Errorf("SensitiveKey(%q) = %v; want %v", key, got, want)
		}
	}
}

func TestMaskString(t *testing.T) {
	email := testfake.Person(0).Email
	for in, want := range map[string]string{
		"":                                   "",
		"plain text":                         "plain text",
		"invited " + email + " to the band":  "invited [email] to the band",
		"/preview?token=abc.def&type=course": "/preview?token=[redacted]&type=course",
		"access_token=xyz":                   "access_token=[redacted]",
		"Authorization: Bearer eyJ.abc.def":  "Authorization: Bearer [redacted]",
	} {
		if got := MaskString(in); got != want {
			t.Errorf("MaskString(%q) = %q; want %q", in, got, want)
		}
	}
}

func TestScrubSpansDropsAndMasks(t *testing.T) {
	email := testfake.Person(1).Email
	exp := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(ScrubSpans(sdktrace.NewSimpleSpanProcessor(exp))))
	t.Cleanup(func() { _ = tp.Shutdown(context.Background()) })
	tr := tp.Tracer("test")

	_, clean := tr.Start(context.Background(), "GET /delivery/v1/{type}")
	clean.SetAttributes(attribute.String("http.route", "/delivery/v1/{type}"))
	clean.End()

	_, s := tr.Start(context.Background(), "invite "+email,
		trace.WithLinks(trace.Link{Attributes: []attribute.KeyValue{attribute.String("by", email)}}))
	s.SetAttributes(
		attribute.String("user.email", email),
		attribute.String("client.address", "203.0.113.7"),
		attribute.String("url.query", "token=secret"),
		attribute.String("url.full", "https://hooks.example.test/in?token=secret#frag"),
		attribute.StringSlice("recipients", []string{email, "nobody"}),
		attribute.String("tenant.id", "6f1c"),
	)
	s.AddEvent("exception", trace.WithAttributes(attribute.String("exception.message", "no account for "+email)))
	s.SetStatus(codes.Error, "lookup failed for "+email)
	s.End()

	spans := exp.GetSpans()
	if len(spans) != 2 {
		t.Fatalf("got %d spans", len(spans))
	}
	if spans[0].Name != "GET /delivery/v1/{type}" || len(spans[0].Attributes) != 1 {
		t.Errorf("a clean span changed: %+v", spans[0])
	}
	dirty := spans[1]
	all := dirty.Name + dirty.Status.Description
	for _, a := range dirty.Attributes {
		all += string(a.Key) + "=" + a.Value.String() + ";"
	}
	for _, e := range dirty.Events {
		for _, a := range e.Attributes {
			all += a.Value.String()
		}
	}
	for _, l := range dirty.Links {
		for _, a := range l.Attributes {
			all += a.Value.String()
		}
	}
	for _, leak := range []string{email, "203.0.113.7", "secret", "frag", "user.email", "client.address"} {
		if strings.Contains(all, leak) {
			t.Errorf("scrubbed span still holds %q: %s", leak, all)
		}
	}
	for _, kept := range []string{"tenant.id=6f1c", "url.full=https://hooks.example.test/in;", "[email]", "nobody"} {
		if !strings.Contains(all, kept) {
			t.Errorf("scrubbed span lost %q: %s", kept, all)
		}
	}
}

func TestStripURLRefusesWhatItCannotParse(t *testing.T) {
	if got := stripURL("http://[::1"); got != redacted {
		t.Errorf("stripURL(bad) = %q", got)
	}
}

func TestScrubLogs(t *testing.T) {
	email := testfake.Person(2).Email
	var buf bytes.Buffer
	l := slog.New(ScrubLogs(slog.NewJSONHandler(&buf, nil))).
		With("email", email, "band", testfake.Band(0).Name).WithGroup("req")
	l.Info("sent to "+email,
		"token", "abc",
		"err", errors.New("no account for "+email),
		"note", "reply to "+email,
		slog.Group("user", "email", email, "id", "u-1"),
		"count", 3,
		"nilerr", error(nil),
	)
	out := buf.String()
	if strings.Contains(out, email) || strings.Contains(out, `"abc"`) {
		t.Errorf("log line leaks: %s", out)
	}
	for _, kept := range []string{testfake.Band(0).Name, `"id":"u-1"`, `"count":3`, "[email]", `"token":"[redacted]"`} {
		if !strings.Contains(out, kept) {
			t.Errorf("log line lost %s: %s", kept, out)
		}
	}
	if !l.Enabled(context.Background(), slog.LevelInfo) {
		t.Error("Enabled did not pass through")
	}
}

// US-R336 AC-10: an API key is masked wherever text leaves the process: a log
// line, a span and an error report.
func TestKeysAndWebhookSecretsAreMaskedEverywhere(t *testing.T) {
	for _, prefix := range []string{"rsk_", "rk_pub_", "rk_prv_", "rws_"} {
		body := strings.Repeat("ab12", 8)
		for _, key := range []string{prefix + body, prefix + body + "_" + body + "_" + strings.Repeat("Zz-_", 10)} {
			text := "call with " + key + " failed"
			if got := MaskString(text); got != "call with [redacted] failed" {
				t.Errorf("%s: masked = %q", prefix, got)
			}

			var logs bytes.Buffer
			slog.New(ScrubLogs(slog.NewTextHandler(&logs, nil))).Error(text, "path", "/x/"+key, "err", errors.New(text))
			if strings.Contains(logs.String(), body) {
				t.Errorf("%s: logged: %s", prefix, logs.String())
			}

			attrs, _ := scrubAttributes([]attribute.KeyValue{attribute.String("app.note", text), attribute.StringSlice("app.notes", []string{text})})
			if out := fmt.Sprint(attrs); strings.Contains(out, body) {
				t.Errorf("%s: on a span: %s", prefix, out)
			}

			event := scrubEvent(&sentry.Event{Message: text, Exception: []sentry.Exception{{Value: text}}}, nil)
			if strings.Contains(event.Message+event.Exception[0].Value, body) {
				t.Errorf("%s: reported: %s", prefix, event.Message)
			}
		}
		if masked := prefix + "••••81c2"; MaskString(masked) != masked {
			t.Errorf("the masked form of %s is masked again", prefix)
		}
	}
}
