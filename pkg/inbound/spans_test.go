package inbound

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"

	"github.com/lago-morph/agent-dev-console/pkg/contracttest/fakea2a"
	"github.com/lago-morph/agent-dev-console/pkg/telemetry"
)

// adc-vg1.7: the proxy's spans carry the full target. The client span's
// url.full is the absolute URL the request is sent to (upstream, verbatim
// path, query); the server span has url.query. (Exported spans lose the
// query: pkg/telemetry, FR-155.)
func TestSpanURLAttributes(t *testing.T) {
	rec := tracetest.NewSpanRecorder()
	prev := otel.GetTracerProvider()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(rec)))
	t.Cleanup(func() { otel.SetTracerProvider(prev) })

	up := fakea2a.New(t)
	rt := testTable()
	rt.Upstream = up.URL()
	tab := mustParse(t, rt, bothSides)
	srv := httptest.NewServer(telemetry.Handler(NewHandler(HandlerConfig{
		Side:           SideInternal,
		Table:          func() *Table { return tab },
		Authenticators: Authenticators(),
		Filter:         StripFilter{},
		Identity: JWTForwarder{
			Key: func() ([]byte, error) { return signingKey, nil },
			Now: func() time.Time { return time.Unix(1_800_000_000, 0) },
		},
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})))
	t.Cleanup(srv.Close)

	for _, target := range []string{
		"/ep-open/at-beta-stub-a/tasks/42?x=1&y=2",
		"/ep-open/at-beta-stub-a/a%2Fb/x;y?q=a%20b&q=c",
		"/ep-open/at-beta-stub-a",
	} {
		rec.Reset()
		before := len(up.Requests())
		resp, err := http.Post(srv.URL+target, "application/json", nil)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		reqs := up.Requests()[before:]
		if len(reqs) != 1 {
			t.Fatalf("%s: %d upstream requests", target, len(reqs))
		}
		// The server span ends after the caller has the response: wait.
		var client, server []attribute.KeyValue
		for deadline := time.Now().Add(5 * time.Second); server == nil && time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
			for _, s := range rec.Ended() {
				switch s.SpanKind() {
				case trace.SpanKindClient:
					client = s.Attributes()
				case trace.SpanKindServer:
					server = s.Attributes()
				}
			}
		}
		if got, want := attr(client, "url.full"), up.URL()+reqs[0].Target; got != want {
			t.Errorf("%s: client url.full = %q, want %q", target, got, want)
		}
		_, query, _ := strings.Cut(target, "?")
		if got := attr(server, "url.query"); got != query {
			t.Errorf("%s: server url.query = %q, want %q", target, got, query)
		}
	}
}

func attr(kvs []attribute.KeyValue, key attribute.Key) string {
	v := ""
	for _, kv := range kvs {
		if kv.Key == key {
			v = kv.Value.AsString() // the last value set wins
		}
	}
	return v
}
