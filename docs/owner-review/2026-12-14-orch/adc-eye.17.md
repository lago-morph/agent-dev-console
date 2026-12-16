# adc-eye.17: console telemetry (FR-150, FR-151) - provisional decisions

1. ACCEPTED: How do the console's logs reach the collector? Options: (a) JSON lines with
   trace ids on stdout, read by the collector's `filelog` receiver, as the Inbound Auth Proxy
   does; (b) an OTLP log exporter in `pkg/telemetry`. Chose (a): `pkg/telemetry` `Setup` (F0,
   docs/04 §3.15) has no log exporter and the platform collector already reads the console
   container's log (`platform/telemetry/collector/values.yaml`). Otherwise: an OTLP log bridge
   in `pkg/telemetry` (F0 bead) for both binaries; small.
2. ACCEPTED: `telemetry.otlp.protocol: http`. `pkg/telemetry` exports over gRPC only, so with
   `http` (or no endpoint) the console exports no traces or metrics and logs a warning at start;
   it does not fail. Otherwise: add an OTLP/HTTP exporter to `pkg/telemetry` (F0); small.
3. ACCEPTED: trace context is propagated on the console's HTTP calls to the IdP (discovery,
   token exchange) and the kagent controller (session viewer). Git (the `git` CLI) and the
   Kubernetes API client are not traced: no W3C header reaches them usefully. Cheap to add later.
