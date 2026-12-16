package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/lago-morph/agent-dev-console/pkg/telemetry"
)

// setupTelemetry wires the console's telemetry (FR-150; docs/04 §3.15) like
// the Inbound Auth Proxy's: traces and metrics over OTLP gRPC to
// telemetry.otlp.endpoint with telemetry.resourceAttributes, the W3C trace
// context propagators, and JSON log lines on stdout carrying trace_id and
// span_id, which the collector picks up from the pod log (docs/04 §8.6). It
// returns the logger to use from now on and the function that flushes the
// exporters.
//
// pkg/telemetry exports over gRPC only: with telemetry.otlp.protocol http
// (or no endpoint) the console exports nothing and says so in its log; its
// logs still go to stdout.
func setupTelemetry(ctx context.Context, cfg *Config) (*slog.Logger, func(context.Context) error, error) {
	t := cfg.Telemetry
	if t.OTLP.Endpoint == "" || t.OTLP.Protocol == "http" {
		log := slog.New(telemetry.NewLogHandler(os.Stdout))
		slog.SetDefault(log)
		log.Warn("telemetry: no traces or metrics exported (the console exports over OTLP gRPC only)",
			slog.String("protocol", t.OTLP.Protocol))
		return log, func(context.Context) error { return nil }, nil
	}
	shutdown, err := telemetry.Setup(ctx, telemetry.Config{
		ServiceName:        "adc-console",
		OTLPEndpoint:       t.OTLP.Endpoint,
		ResourceAttributes: t.ResourceAttributes,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("telemetry.otlp.endpoint: %w", err)
	}
	return slog.Default(), shutdown, nil
}

// tracedClient is an HTTP client whose requests run in client spans and carry
// the W3C trace context of their request context (FR-151): the console's
// calls to the IdP and to the kagent controller.
func tracedClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout:   timeout,
		Transport: telemetry.Transport(http.DefaultTransport.(*http.Transport).Clone()),
	}
}
