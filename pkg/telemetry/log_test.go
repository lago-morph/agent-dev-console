package telemetry

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"testing/slogtest"

	"go.opentelemetry.io/otel/trace"
)

// logLines decodes the JSON lines in buf.
func logLines(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()
	var lines []map[string]any
	for line := range strings.SplitSeq(strings.TrimSpace(buf.String()), "\n") {
		if line == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("log line is not JSON: %v: %s", err, line)
		}
		lines = append(lines, m)
	}
	return lines
}

func TestLogHandlerConformsToSlog(t *testing.T) {
	var buf bytes.Buffer
	slogtest.Run(t, func(*testing.T) slog.Handler {
		buf.Reset()
		return NewLogHandler(&buf)
	}, func(t *testing.T) map[string]any {
		lines := logLines(t, &buf)
		if len(lines) != 1 {
			t.Fatalf("got %d log lines, want 1", len(lines))
		}
		return lines[0]
	})
}

func TestLogHandlerAddsTraceAndSpanIDAtTopLevel(t *testing.T) {
	traceID, _ := trace.TraceIDFromHex("0af7651916cd43dd8448eb211c80319c")
	spanID, _ := trace.SpanIDFromHex("b7ad6b7169203331")
	ctx := trace.ContextWithSpanContext(context.Background(), trace.NewSpanContext(trace.SpanContextConfig{
		TraceID: traceID,
		SpanID:  spanID,
	}))

	var buf bytes.Buffer
	logger := slog.New(NewLogHandler(&buf)).With("component", "x").WithGroup("req")
	logger.InfoContext(ctx, "hello", "path", "/v1")

	line := logLines(t, &buf)[0]
	if line["trace_id"] != traceID.String() || line["span_id"] != spanID.String() {
		t.Errorf("trace_id=%v span_id=%v, want %s %s", line["trace_id"], line["span_id"], traceID, spanID)
	}
	if line["component"] != "x" {
		t.Errorf("component=%v, want x", line["component"])
	}
	req, _ := line["req"].(map[string]any)
	if req["path"] != "/v1" {
		t.Errorf("req.path=%v, want /v1", req["path"])
	}
}

func TestLogHandlerWithoutSpanHasNoTraceIDs(t *testing.T) {
	var buf bytes.Buffer
	slog.New(NewLogHandler(&buf)).InfoContext(context.Background(), "hello")

	line := logLines(t, &buf)[0]
	for _, key := range []string{"trace_id", "span_id"} {
		if _, ok := line[key]; ok {
			t.Errorf("log line has %s without a span in the context", key)
		}
	}
}

// valuer resolves to a group that holds a secret-like key.
type valuer struct{}

func (valuer) LogValue() slog.Value {
	return slog.GroupValue(slog.String("password", "s3cr3t-valuer"), slog.String("user", "alice"))
}

func TestLogHandlerDropsSecretLikeKeys(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(NewLogHandler(&buf)).With("api_key", "s3cr3t-with", "kept_with", "a")
	logger.Info("msg",
		"client_secret", "s3cr3t-1",
		"Token", "s3cr3t-2",
		"PASSWORD", "s3cr3t-3",
		"Authorization", "Bearer s3cr3t-4",
		"apiKey", "s3cr3t-5",
		"api-key", "s3cr3t-6",
		"set-cookie", "s3cr3t-7",
		"x-hub-signature", "s3cr3t-8",
		slog.Group("http", slog.String("authorization", "s3cr3t-9"), slog.String("method", "GET")),
		slog.Group("secrets", slog.String("value", "s3cr3t-10")),
		"valuer", valuer{},
		"kept", "b",
	)
	logger.WithGroup("token").Info("msg2", "value", "s3cr3t-11")
	logger.WithGroup("outer").With("cookie", "s3cr3t-12", "kept_outer", "c").Info("msg3")

	if out := buf.String(); strings.Contains(out, "s3cr3t") {
		t.Fatalf("log output contains a secret value:\n%s", out)
	}

	lines := logLines(t, &buf)
	if len(lines) != 3 {
		t.Fatalf("got %d log lines, want 3", len(lines))
	}
	first := lines[0]
	if first["kept_with"] != "a" || first["kept"] != "b" {
		t.Errorf("kept_with=%v kept=%v, want a b", first["kept_with"], first["kept"])
	}
	if http, _ := first["http"].(map[string]any); http["method"] != "GET" {
		t.Errorf("http.method=%v, want GET", http["method"])
	}
	if v, _ := first["valuer"].(map[string]any); v["user"] != "alice" {
		t.Errorf("valuer.user=%v, want alice", v["user"])
	}
	if outer, _ := lines[2]["outer"].(map[string]any); outer["kept_outer"] != "c" {
		t.Errorf("outer.kept_outer=%v, want c", outer["kept_outer"])
	}
}

func TestLogHandlerWritesTraceKeysOnce(t *testing.T) {
	traceID, _ := trace.TraceIDFromHex("0af7651916cd43dd8448eb211c80319c")
	spanID, _ := trace.SpanIDFromHex("b7ad6b7169203331")
	ctx := trace.ContextWithSpanContext(context.Background(), trace.NewSpanContext(trace.SpanContextConfig{
		TraceID: traceID,
		SpanID:  spanID,
	}))

	var buf bytes.Buffer
	logger := slog.New(NewLogHandler(&buf)).With("trace_id", "caller-with")
	logger.InfoContext(ctx, "hello",
		"span_id", "caller-attr",
		slog.Group("", slog.String("trace_id", "caller-inline")),
		slog.Group("nested", slog.String("trace_id", "kept-nested")),
	)

	out := buf.String()
	for _, key := range []string{`"trace_id"`, `"span_id"`} {
		// One at the top level; "nested" holds one more trace_id.
		want := 1
		if key == `"trace_id"` {
			want = 2
		}
		if got := strings.Count(out, key); got != want {
			t.Errorf("%s appears %d times, want %d:\n%s", key, got, want, out)
		}
	}
	if strings.Contains(out, "caller-") {
		t.Errorf("log line holds a caller's trace_id or span_id:\n%s", out)
	}
	line := logLines(t, &buf)[0]
	if line["trace_id"] != traceID.String() || line["span_id"] != spanID.String() {
		t.Errorf("trace_id=%v span_id=%v, want the span's", line["trace_id"], line["span_id"])
	}
	if nested, _ := line["nested"].(map[string]any); nested["trace_id"] != "kept-nested" {
		t.Errorf("nested.trace_id=%v, want kept-nested", nested["trace_id"])
	}
}
