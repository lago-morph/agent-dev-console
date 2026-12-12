package telemetry

import (
	"net/http"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/metric/noop"
)

// Handler wraps an HTTP server handler: it continues the trace of the
// incoming request (W3C traceparent) or starts a new one, and runs next in a
// server span. The span is in the request context, so log
// lines written with that context carry its ids and requests sent through
// Transport with that context continue the trace.
func Handler(next http.Handler) http.Handler {
	return otelhttp.NewHandler(next, "", otelhttp.WithMeterProvider(noop.NewMeterProvider()))
}

// Transport wraps an HTTP client transport: every request runs in a client
// span and carries the trace context of its request context to the server.
func Transport(base http.RoundTripper) http.RoundTripper {
	return otelhttp.NewTransport(base, otelhttp.WithMeterProvider(noop.NewMeterProvider()))
}
