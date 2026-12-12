// Package telemetry holds the shared telemetry wiring (C15; docs/04 §3.15):
// OpenTelemetry setup, trace propagation and JSON logs with trace ids.
//
// A binary calls Setup once, wraps its HTTP server handlers with Handler and
// its HTTP client transports with Transport, logs with the slog *Context
// functions, and registers its metrics on Meter.
package telemetry
