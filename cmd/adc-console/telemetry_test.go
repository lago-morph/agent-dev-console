package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	tracenoop "go.opentelemetry.io/otel/trace/noop"
	colmetricpb "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	coltracepb "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/grpc"

	"github.com/lago-morph/agent-dev-console/pkg/telemetry"
)

// traceCollector is an in-process OTLP gRPC trace receiver.
type traceCollector struct {
	coltracepb.UnimplementedTraceServiceServer
	mu    sync.Mutex
	spans []*tracepb.ResourceSpans
}

func (c *traceCollector) Export(_ context.Context, req *coltracepb.ExportTraceServiceRequest) (*coltracepb.ExportTraceServiceResponse, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.spans = append(c.spans, req.ResourceSpans...)
	return &coltracepb.ExportTraceServiceResponse{}, nil
}

// metricsSink accepts the metrics Setup exports too.
type metricsSink struct {
	colmetricpb.UnimplementedMetricsServiceServer
}

func (metricsSink) Export(context.Context, *colmetricpb.ExportMetricsServiceRequest) (*colmetricpb.ExportMetricsServiceResponse, error) {
	return &colmetricpb.ExportMetricsServiceResponse{}, nil
}

func startTraceCollector(t *testing.T) (*traceCollector, string) {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	c := &traceCollector{}
	srv := grpc.NewServer()
	coltracepb.RegisterTraceServiceServer(srv, c)
	colmetricpb.RegisterMetricsServiceServer(srv, metricsSink{})
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)
	return c, "http://" + lis.Addr().String()
}

// isolateTelemetry points os.Stdout at a file and restores the process-wide
// logger, tracer provider and propagator when the test ends. It returns a
// function that reads what was written to stdout.
func isolateTelemetry(t *testing.T) func() string {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "stdout")
	if err != nil {
		t.Fatal(err)
	}
	stdout, logger := os.Stdout, slog.Default()
	tp, prop := otel.GetTracerProvider(), otel.GetTextMapPropagator()
	os.Stdout = f
	t.Cleanup(func() {
		os.Stdout = stdout
		slog.SetDefault(logger)
		if otel.GetTracerProvider() != tp {
			otel.SetTracerProvider(tp)
		}
		if otel.GetTextMapPropagator() != prop {
			otel.SetTextMapPropagator(prop)
		}
		_ = f.Close()
	})
	return func() string {
		b, err := os.ReadFile(f.Name())
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
}

func telemetryConfig(endpoint, protocol string) *Config {
	var cfg Config
	cfg.Telemetry.OTLP.Endpoint = endpoint
	cfg.Telemetry.OTLP.Protocol = protocol
	cfg.Telemetry.ResourceAttributes = map[string]string{"deployment.environment": "test"}
	return &cfg
}

// TestTelemetryWiring: with telemetry.otlp.* set, an API request runs in a
// server span exported to the collector as service adc-console with the
// resource attributes; a call through tracedClient carries that trace in its
// traceparent header (FR-151); a log line written with the request context
// goes to stdout with the trace id.
func TestTelemetryWiring(t *testing.T) {
	stdout := isolateTelemetry(t)
	col, endpoint := startTraceCollector(t)
	log, shutdown, err := setupTelemetry(context.Background(), telemetryConfig(endpoint, "grpc"))
	if err != nil {
		t.Fatal(err)
	}

	var traceparent string
	downstream := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		traceparent = r.Header.Get("traceparent")
	}))
	defer downstream.Close()
	client := tracedClient(0)
	api := telemetry.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.InfoContext(r.Context(), "handled")
		req, _ := http.NewRequestWithContext(r.Context(), http.MethodGet, downstream.URL, nil)
		resp, err := client.Do(req)
		if err != nil {
			t.Error(err)
			return
		}
		_ = resp.Body.Close()
	}))
	front := httptest.NewServer(api)
	defer front.Close()
	resp, err := http.Get(front.URL + "/api/v1alpha1/agents")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if err := shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}

	col.mu.Lock()
	defer col.mu.Unlock()
	var serverTrace string
	for _, rs := range col.spans {
		attrs := map[string]string{}
		for _, kv := range rs.GetResource().GetAttributes() {
			attrs[kv.GetKey()] = kv.GetValue().GetStringValue()
		}
		if attrs["service.name"] != "adc-console" || attrs["deployment.environment"] != "test" {
			t.Errorf("resource attributes = %v", attrs)
		}
		for _, ss := range rs.GetScopeSpans() {
			for _, s := range ss.GetSpans() {
				if s.GetKind() == tracepb.Span_SPAN_KIND_SERVER {
					serverTrace = hex.EncodeToString(s.GetTraceId())
				}
			}
		}
	}
	if serverTrace == "" {
		t.Fatalf("no server span exported: %v", col.spans)
	}
	if parts := strings.Split(traceparent, "-"); len(parts) != 4 || parts[1] != serverTrace {
		t.Errorf("downstream traceparent = %q, want trace %s", traceparent, serverTrace)
	}
	var line struct {
		Msg     string `json:"msg"`
		TraceID string `json:"trace_id"`
	}
	for _, l := range strings.Split(strings.TrimSpace(stdout()), "\n") {
		if err := json.Unmarshal([]byte(l), &line); err == nil && line.Msg == "handled" {
			break
		}
	}
	if line.Msg != "handled" || line.TraceID != serverTrace {
		t.Errorf("log line = %+v, want msg handled with trace_id %s; stdout:\n%s", line, serverTrace, stdout())
	}
}

// TestTelemetryNoExport: with telemetry.otlp.protocol http (pkg/telemetry
// exports over gRPC only) or no endpoint, the console starts, exports
// nothing and logs JSON lines on stdout saying so.
func TestTelemetryNoExport(t *testing.T) {
	for _, c := range []struct{ name, endpoint, protocol string }{
		{"http", "http://otel-collector.observability.svc:4318", "http"},
		{"no endpoint", "", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			stdout := isolateTelemetry(t)
			otel.SetTracerProvider(tracenoop.NewTracerProvider())
			otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator())
			log, shutdown, err := setupTelemetry(context.Background(), telemetryConfig(c.endpoint, c.protocol))
			if err != nil {
				t.Fatal(err)
			}
			if err := shutdown(context.Background()); err != nil {
				t.Fatal(err)
			}
			log.Info("hello")
			out := stdout()
			if !strings.Contains(out, `"msg":"telemetry: no traces or metrics exported`) || !strings.Contains(out, `"msg":"hello"`) {
				t.Errorf("stdout = %q", out)
			}
			if _, ok := otel.GetTracerProvider().(tracenoop.TracerProvider); !ok {
				t.Errorf("tracer provider replaced: %T", otel.GetTracerProvider())
			}
		})
	}
}

// TestTelemetryBadEndpoint: a malformed telemetry.otlp.endpoint stops the
// start, naming the Helm key and not echoing the value.
func TestTelemetryBadEndpoint(t *testing.T) {
	isolateTelemetry(t)
	_, _, err := setupTelemetry(context.Background(), telemetryConfig("otel-collector:4317/x?token=s3cr3t", "grpc"))
	if err == nil || !strings.HasPrefix(err.Error(), "telemetry.otlp.endpoint: ") || strings.Contains(err.Error(), "s3cr3t") {
		t.Fatalf("err = %v", err)
	}
}

// TestTelemetryExportsNoSecrets (FR-155; release 0.2 security check,
// adc-eye.5.3): what the console's request handling can carry as a secret -
// the OIDC code and state in the callback query, the session cookie, an
// Authorization header, a request body with a Credential value or a prompt,
// and the bearer token and query of a call through tracedClient (IdP, kagent
// controller) - reaches neither the exported spans nor the log on stdout.
func TestTelemetryExportsNoSecrets(t *testing.T) {
	const canary = "CANARY-s3cr3t"
	stdout := isolateTelemetry(t)
	col, endpoint := startTraceCollector(t)
	log, shutdown, err := setupTelemetry(context.Background(), telemetryConfig(endpoint, "grpc"))
	if err != nil {
		t.Fatal(err)
	}
	downstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Set-Cookie", "id="+canary)
		_, _ = w.Write([]byte(`{"access_token":"` + canary + `"}`))
	}))
	defer downstream.Close()
	client := tracedClient(0)
	api := telemetry.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.InfoContext(r.Context(), "handled", slog.String("path", r.URL.Path))
		req, _ := http.NewRequestWithContext(r.Context(), http.MethodPost, downstream.URL+"/token?client_secret="+canary,
			strings.NewReader("code="+canary))
		req.Header.Set("Authorization", "Bearer "+canary)
		resp, err := client.Do(req)
		if err != nil {
			t.Error(err)
			return
		}
		_ = resp.Body.Close()
		http.SetCookie(w, &http.Cookie{Name: "adc_session", Value: canary})
	}))
	front := httptest.NewServer(api)
	defer front.Close()
	req, _ := http.NewRequest(http.MethodPut, front.URL+"/auth/callback?code="+canary+"&state="+canary,
		strings.NewReader(`{"data":"`+canary+`","text":"`+canary+`"}`))
	req.Header.Set("Cookie", "adc_session="+canary)
	req.Header.Set("Authorization", "Bearer "+canary)
	req.Header.Set("X-ADC-Act-As", canary)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if err := shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}

	col.mu.Lock()
	defer col.mu.Unlock()
	if len(col.spans) == 0 {
		t.Fatal("no spans exported")
	}
	for _, rs := range col.spans {
		if text := rs.String(); strings.Contains(text, "s3cr3t") {
			t.Errorf("exported spans carry a secret:\n%s", text)
		}
	}
	if out := stdout(); strings.Contains(out, "s3cr3t") || !strings.Contains(out, `"msg":"handled"`) {
		t.Errorf("stdout carries a secret or misses the log line:\n%s", out)
	}
}
