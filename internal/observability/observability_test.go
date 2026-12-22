package observability

import (
	"bytes"
	"context"
	"log/slog"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
)

var otlpVars = []string{
	"OTEL_SDK_DISABLED", "OTEL_EXPORTER_OTLP_ENDPOINT", "OTEL_EXPORTER_OTLP_TRACES_ENDPOINT",
	"OTEL_EXPORTER_OTLP_METRICS_ENDPOINT", "OTEL_EXPORTER_OTLP_LOGS_ENDPOINT",
	"OTEL_SERVICE_NAME", "OTEL_RESOURCE_ATTRIBUTES",
}

func clearOTLP(t *testing.T) {
	t.Helper()
	for _, v := range otlpVars {
		t.Setenv(v, "")
	}
}

func TestEnabledFollowsTheStandardVariables(t *testing.T) {
	for _, tc := range []struct {
		name string
		env  map[string]string
		want bool
	}{
		{"nothing set", nil, false},
		{"endpoint", map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": "http://collector:4318"}, true},
		{"traces endpoint", map[string]string{"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT": "http://c:4318/v1/traces"}, true},
		{"sdk disabled wins", map[string]string{
			"OTEL_EXPORTER_OTLP_ENDPOINT": "http://collector:4318", "OTEL_SDK_DISABLED": "true",
		}, false},
		{"the removed switch does nothing", map[string]string{"OTEL_ENABLED": "true"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clearOTLP(t)
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			if got := Enabled(); got != tc.want {
				t.Errorf("Enabled() = %v; want %v", got, tc.want)
			}
		})
	}
}

func TestSetupWithoutAnEndpointKeepsStdout(t *testing.T) {
	clearOTLP(t)
	stdout := slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil))
	p, err := Setup(context.Background(), Options{}, stdout)
	if err != nil {
		t.Fatalf("Setup: %v", err)
	}
	if p.Logger != stdout {
		t.Error("the logger changed without export")
	}
	if err := p.Shutdown(context.Background()); err != nil {
		t.Errorf("Shutdown: %v", err)
	}
}

func TestResourceDefaultsGiveWayToTheEnvironment(t *testing.T) {
	clearOTLP(t)
	res, err := buildResource(context.Background(), Options{Version: "1.2.3", Environment: "development"})
	if err != nil {
		t.Fatal(err)
	}
	want := map[attribute.Key]string{
		"service.name": "resotone", "service.namespace": "resotone",
		"service.version": "1.2.3", "deployment.environment.name": "development",
	}
	for k, v := range want {
		if got, _ := res.Set().Value(k); got.String() != v {
			t.Errorf("default %s = %q; want %q", k, got.String(), v)
		}
	}

	t.Setenv("OTEL_SERVICE_NAME", "cms")
	t.Setenv("OTEL_RESOURCE_ATTRIBUTES", "service.namespace=acme,deployment.environment.name=local")
	res, err = buildResource(context.Background(), Options{Version: "1.2.3", Environment: "development"})
	if err != nil {
		t.Fatal(err)
	}
	want = map[attribute.Key]string{"service.name": "cms", "service.namespace": "acme", "deployment.environment.name": "local"}
	for k, v := range want {
		if got, _ := res.Set().Value(k); got.String() != v {
			t.Errorf("with the environment, %s = %q; want %q", k, got.String(), v)
		}
	}
}

func TestSetupWithAnEndpointExportsAndShutsDown(t *testing.T) {
	clearOTLP(t)
	// Nothing listens here: Setup builds the exporters without connecting.
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:1")
	prevTP, prevMP, prevLP := otel.GetTracerProvider(), otel.GetMeterProvider(), otel.GetLoggerProvider()
	t.Cleanup(func() {
		otel.SetTracerProvider(prevTP)
		otel.SetMeterProvider(prevMP)
		otel.SetLoggerProvider(prevLP)
	})

	var buf bytes.Buffer
	stdout := slog.New(NewStdoutHandler(&buf, slog.LevelInfo))
	p, err := Setup(context.Background(), Options{Version: "1.2.3"}, stdout)
	if err != nil {
		t.Fatalf("Setup: %v", err)
	}
	if p.Logger == stdout {
		t.Error("export is on but logs are not tee'd")
	}
	p.Logger.Info("tee'd", "email", "x")
	if !bytes.Contains(buf.Bytes(), []byte(`"msg":"tee'd","email":"[redacted]"`)) {
		t.Errorf("stdout did not get the scrubbed line: %s", buf.String())
	}
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	_ = p.Shutdown(ctx) // the collector is absent; shutting down must still return
}
