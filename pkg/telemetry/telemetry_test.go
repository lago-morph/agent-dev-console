package telemetry

import (
	"bytes"
	"context"
	"encoding/hex"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	"go.opentelemetry.io/otel"
	colmetricpb "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	coltracepb "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	commonpb "go.opentelemetry.io/proto/otlp/common/v1"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/grpc"
)

// collector is an in-process OTLP gRPC receiver that records what it gets.
type collector struct {
	coltracepb.UnimplementedTraceServiceServer
	colmetricpb.UnimplementedMetricsServiceServer

	mu      sync.Mutex
	traces  []*coltracepb.ExportTraceServiceRequest
	metrics []*colmetricpb.ExportMetricsServiceRequest
}

func (c *collector) Export(_ context.Context, req *coltracepb.ExportTraceServiceRequest) (*coltracepb.ExportTraceServiceResponse, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.traces = append(c.traces, req)
	return &coltracepb.ExportTraceServiceResponse{}, nil
}

// metricsServer gives the metrics service its own Export method.
type metricsServer struct {
	colmetricpb.UnimplementedMetricsServiceServer
	c *collector
}

func (m metricsServer) Export(_ context.Context, req *colmetricpb.ExportMetricsServiceRequest) (*colmetricpb.ExportMetricsServiceResponse, error) {
	m.c.mu.Lock()
	defer m.c.mu.Unlock()
	m.c.metrics = append(m.c.metrics, req)
	return &colmetricpb.ExportMetricsServiceResponse{}, nil
}

// startCollector serves a collector on a loopback port and returns it with
// its endpoint URL.
func startCollector(t *testing.T) (*collector, string) {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	c := &collector{}
	srv := grpc.NewServer()
	coltracepb.RegisterTraceServiceServer(srv, c)
	colmetricpb.RegisterMetricsServiceServer(srv, metricsServer{c: c})
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)
	return c, "http://" + lis.Addr().String()
}

// captureStdout points os.Stdout at a file until the test ends and returns a
// function that reads what was written.
func captureStdout(t *testing.T) func() *bytes.Buffer {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "stdout")
	if err != nil {
		t.Fatal(err)
	}
	orig := os.Stdout
	os.Stdout = f
	t.Cleanup(func() {
		os.Stdout = orig
		_ = f.Close()
	})
	return func() *bytes.Buffer {
		b, err := os.ReadFile(f.Name())
		if err != nil {
			t.Fatal(err)
		}
		return bytes.NewBuffer(b)
	}
}

func stringAttr(attrs []*commonpb.KeyValue, key string) string {
	for _, kv := range attrs {
		if kv.GetKey() == key {
			return kv.GetValue().GetStringValue()
		}
	}
	return ""
}

func TestSetupRejectsIncompleteConfig(t *testing.T) {
	cases := map[string]Config{
		"no service name": {OTLPEndpoint: "http://127.0.0.1:4317"},
		"no endpoint":     {ServiceName: "adc-console"},
	}
	for _, endpoint := range []string{
		"127.0.0.1:4317",
		"otel-collector:4317",
		"::bad",
		"http://",
		"http://:4317",
		"http://otel-collector",
		"grpc://otel-collector:4317",
		"http://otel-collector:4317/v1/traces",
		"http://otel-collector:4317/",
		"http://otel-collector:4317?x=1",
		"http://user@otel-collector:4317",
		"http://otel-collector:4317#f",
	} {
		cases["endpoint "+endpoint] = Config{ServiceName: "adc-console", OTLPEndpoint: endpoint}
	}
	for name, cfg := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Setup(context.Background(), cfg); err == nil {
				t.Error("Setup returned no error")
			}
		})
	}
}

// TestTraceIDFromIncomingRequestToOutgoingRequestAndLogLine is the "Done
// when" of adc-kc1: after Setup, the trace id of an incoming request is on
// the outgoing request, in the log line and on the exported spans.
func TestTraceIDFromIncomingRequestToOutgoingRequestAndLogLine(t *testing.T) {
	const (
		traceID      = "0af7651916cd43dd8448eb211c80319c"
		callerSpanID = "b7ad6b7169203331"
	)
	ctx := context.Background()
	col, endpoint := startCollector(t)
	stdout := captureStdout(t)

	shutdown, err := Setup(ctx, Config{
		ServiceName:        "adc-console",
		ServiceVersion:     "1.2.3",
		OTLPEndpoint:       endpoint,
		ResourceAttributes: map[string]string{"deployment.environment": "dev"},
	})
	if err != nil {
		t.Fatal(err)
	}

	if got := otel.GetTextMapPropagator().Fields(); !equalSets(got, []string{"traceparent", "tracestate", "baggage"}) {
		t.Errorf("propagator fields = %v, want traceparent, tracestate, baggage", got)
	}

	counter, err := Meter("github.com/lago-morph/agent-dev-console/pkg/telemetry").Int64Counter("test.calls")
	if err != nil {
		t.Fatal(err)
	}

	// The downstream server records the trace context it is called with.
	var downstreamTraceparent, downstreamBaggage string
	downstream := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		downstreamTraceparent = r.Header.Get("traceparent")
		downstreamBaggage = r.Header.Get("baggage")
	}))
	defer downstream.Close()

	client := &http.Client{Transport: Transport(http.DefaultTransport)}
	server := httptest.NewServer(Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		counter.Add(r.Context(), 1)
		slog.InfoContext(r.Context(), "handling", "token", "s3cr3t-value", "path", r.URL.Path)
		req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, downstream.URL, nil)
		if err != nil {
			t.Error(err)
			return
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Error(err)
			return
		}
		_ = resp.Body.Close()
	})))
	defer server.Close()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/things", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("traceparent", "00-"+traceID+"-"+callerSpanID+"-01")
	req.Header.Set("baggage", "k=v")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()

	if err := shutdown(ctx); err != nil {
		t.Fatalf("shutdown: %v", err)
	}

	// Outgoing request: same trace, a new parent span.
	parts := strings.Split(downstreamTraceparent, "-")
	if len(parts) != 4 {
		t.Fatalf("outgoing traceparent = %q", downstreamTraceparent)
	}
	if parts[1] != traceID {
		t.Errorf("outgoing trace id = %s, want %s", parts[1], traceID)
	}
	clientSpanID := parts[2]
	if clientSpanID == callerSpanID {
		t.Errorf("outgoing span id is the caller's span id %s", callerSpanID)
	}
	if downstreamBaggage != "k=v" {
		t.Errorf("outgoing baggage = %q, want k=v", downstreamBaggage)
	}

	// Log line: the trace id and the server span's id; no secret value.
	logged := stdout()
	if strings.Contains(logged.String(), "s3cr3t-value") {
		t.Errorf("log output contains the secret value:\n%s", logged)
	}
	lines := logLines(t, logged)
	if len(lines) != 1 {
		t.Fatalf("got %d log lines, want 1:\n%s", len(lines), logged)
	}
	line := lines[0]
	if line["trace_id"] != traceID {
		t.Errorf("log trace_id = %v, want %s", line["trace_id"], traceID)
	}
	if line["msg"] != "handling" || line["path"] != "/things" {
		t.Errorf("log line = %v", line)
	}
	serverSpanID, _ := line["span_id"].(string)

	// Exported spans: server span (child of the caller's span) and client
	// span (child of the server span), with the resource attributes.
	col.mu.Lock()
	defer col.mu.Unlock()
	spans := map[string]*tracepb.Span{}
	for _, req := range col.traces {
		for _, rs := range req.GetResourceSpans() {
			attrs := rs.GetResource().GetAttributes()
			for key, want := range map[string]string{
				"service.name":           "adc-console",
				"service.version":        "1.2.3",
				"deployment.environment": "dev",
			} {
				if got := stringAttr(attrs, key); got != want {
					t.Errorf("resource attribute %s = %q, want %q", key, got, want)
				}
			}
			for _, ss := range rs.GetScopeSpans() {
				for _, s := range ss.GetSpans() {
					if got := hex.EncodeToString(s.GetTraceId()); got != traceID {
						t.Errorf("span %q has trace id %s, want %s", s.GetName(), got, traceID)
					}
					spans[hex.EncodeToString(s.GetSpanId())] = s
				}
			}
		}
	}
	if len(spans) != 2 {
		t.Fatalf("collector got %d spans, want 2", len(spans))
	}
	serverSpan, clientSpan := spans[serverSpanID], spans[clientSpanID]
	if serverSpan == nil || clientSpan == nil {
		t.Fatalf("collector has no span for the log line's span_id %q or the outgoing span id %q", serverSpanID, clientSpanID)
	}
	if serverSpan.GetKind() != tracepb.Span_SPAN_KIND_SERVER {
		t.Errorf("server span kind = %v", serverSpan.GetKind())
	}
	if got := hex.EncodeToString(serverSpan.GetParentSpanId()); got != callerSpanID {
		t.Errorf("server span parent = %s, want %s", got, callerSpanID)
	}
	if clientSpan.GetKind() != tracepb.Span_SPAN_KIND_CLIENT {
		t.Errorf("client span kind = %v", clientSpan.GetKind())
	}
	if got := hex.EncodeToString(clientSpan.GetParentSpanId()); got != serverSpanID {
		t.Errorf("client span parent = %s, want %s", got, serverSpanID)
	}

	// Exported metrics: only the one registered through Meter.
	var names []string
	for _, req := range col.metrics {
		for _, rm := range req.GetResourceMetrics() {
			if got := stringAttr(rm.GetResource().GetAttributes(), "service.name"); got != "adc-console" {
				t.Errorf("metrics resource service.name = %q, want adc-console", got)
			}
			for _, sm := range rm.GetScopeMetrics() {
				for _, m := range sm.GetMetrics() {
					names = append(names, m.GetName())
				}
			}
		}
	}
	if len(names) != 1 || names[0] != "test.calls" {
		t.Errorf("exported metrics = %v, want [test.calls]", names)
	}
}

func equalSets(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	seen := map[string]bool{}
	for _, s := range a {
		seen[s] = true
	}
	for _, s := range b {
		if !seen[s] {
			return false
		}
	}
	return true
}

// TestExportedSpansCarryNoQueryString: a secret in the query string of an
// incoming or an outgoing request reaches no exported span (FR-155).
func TestExportedSpansCarryNoQueryString(t *testing.T) {
	const inSecret, outSecret, userSecret = "s3cr3t-incoming", "s3cr3t-outgoing", "s3cr3t-userinfo"
	ctx := context.Background()
	col, endpoint := startCollector(t)
	captureStdout(t)

	shutdown, err := Setup(ctx, Config{ServiceName: "adc-inbound-proxy", OTLPEndpoint: endpoint})
	if err != nil {
		t.Fatal(err)
	}

	var downstreamQuery, downstreamAuth string
	downstream := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		downstreamQuery = r.URL.RawQuery
		downstreamAuth = r.Header.Get("Authorization")
	}))
	defer downstream.Close()
	downstreamURL := strings.Replace(downstream.URL, "http://", "http://user:"+userSecret+"@", 1) + "/out?api_key=" + outSecret + "&x=1"

	var serverQuery string
	client := &http.Client{Transport: Transport(http.DefaultTransport)}
	server := httptest.NewServer(Handler(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		serverQuery = r.URL.RawQuery
		req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, downstreamURL, nil)
		if err != nil {
			t.Error(err)
			return
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Error(err)
			return
		}
		_ = resp.Body.Close()
	})))
	defer server.Close()

	resp, err := http.Get(server.URL + "/hook/1?token=" + inSecret + "&y=2")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if err := shutdown(ctx); err != nil {
		t.Fatalf("shutdown: %v", err)
	}

	// The requests themselves are untouched.
	if serverQuery != "token="+inSecret+"&y=2" || downstreamQuery != "api_key="+outSecret+"&x=1" || downstreamAuth == "" {
		t.Fatalf("requests were changed: server query %q, downstream query %q, downstream has Authorization: %v",
			serverQuery, downstreamQuery, downstreamAuth != "")
	}

	col.mu.Lock()
	defer col.mu.Unlock()
	spans, urlFull := 0, ""
	for _, req := range col.traces {
		// The whole export request: names, attributes, events, status.
		if text := req.String(); strings.Contains(text, "s3cr3t") {
			t.Errorf("exported spans contain a secret value:\n%s", text)
		}
		for _, rs := range req.GetResourceSpans() {
			if _, ok := attr(rs.GetResource().GetAttributes(), "service.version"); ok {
				t.Error("resource has service.version although Config.ServiceVersion is empty")
			}
			for _, ss := range rs.GetScopeSpans() {
				for _, s := range ss.GetSpans() {
					spans++
					if v, ok := attr(s.GetAttributes(), "url.query"); ok {
						t.Errorf("span %q has url.query %q", s.GetName(), v)
					}
					if v, ok := attr(s.GetAttributes(), "url.full"); ok {
						urlFull = v
					}
				}
			}
		}
	}
	if spans != 2 {
		t.Fatalf("collector got %d spans, want 2", spans)
	}
	if want := downstream.URL + "/out"; urlFull != want {
		t.Errorf("client span url.full = %q, want %q", urlFull, want)
	}
}

func attr(attrs []*commonpb.KeyValue, key string) (string, bool) {
	for _, kv := range attrs {
		if kv.GetKey() == key {
			return kv.GetValue().GetStringValue(), true
		}
	}
	return "", false
}
