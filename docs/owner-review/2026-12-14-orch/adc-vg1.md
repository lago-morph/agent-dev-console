# C7 Inbound Auth Proxy (adc-vg1): provisional decisions, 2026-12-14

The owner was away and asked for decisions without waiting. Each item gives the question,
the options, the choice, why, and what changes (with the rework cost) if the owner picks
another option. The A-49 / A-50 / Q-61 / Q-62 defaults of
`docs/owner-review/2026-12-14-orch/adc-w0t.md` C-7 are applied as written there and not
repeated here.

**BLOCKING-CANDIDATES: none.** Every item below is one constant, one list or one small
function in `pkg/inbound`.

## adc-vg1.3 request handler

1. **Value of the constant `iss` claim (A-49 default "a fixed constant").**
   Options: (a) `adc-inbound-proxy`; (b) a URL such as `https://adc.dev/inbound-proxy`;
   (c) the release / namespace name.
   Choice: (a) `inbound.IdentityIssuer = "adc-inbound-proxy"`. Why: kagent only needs it
   constant and not `https://idp.ate-system.svc` (SP-05); a plain name says what it is.
   If the owner wants another value: one constant, **before** the first real sessions exist
   (changing `iss` later orphans every existing kagent session and task, `06` §6.4).
   Cost: minutes now; data loss of old sessions later.

2. **JWT shape (A-49 default "keep signing").**
   Choice: HS256 over `{"alg":"HS256","typ":"JWT"}` with claims `iss`, `sub`
   (`<identity.subjectPrefix><endpoint>`), `iat`, `exp` = now + `identityJwt.ttl` (default
   5 m); key from `inbound.proxy.identityJwt.signingKey`; a missing key gives 503 (`04`
   §4.2.14). Why: the smallest JWT that satisfies SP-05 and "keep signing".
   If the owner picks unsigned (A-49 b): drop the signature code and the key; kagent accepts
   `alg: none` with a valid base64url signature segment (SP-05). Cost: an hour (handler and
   chart value).

3. **Headers that are neither stripped nor on the keep list** (`04` §3.17 step 5 names a
   strip list and a keep list; it does not say what happens to all other headers).
   Options: (a) strip list removed, everything else passed (deny list); (b) only the keep
   list and `forwardHeaders` passed (allow list).
   Choice: (a). Why: Q-62's default "forwarding headers passed as they arrive" only makes
   sense with (a); with (b) the `X-GitHub-*` headers would have to be listed per Endpoint and
   every A2A extension header would be lost. If the owner wants (b): `StripFilter` becomes an
   allow list (one function, tests). Cost: an hour.

4. **`X-ADC-Endpoint-Type` and the `adc.*` baggage keys** (`07` IT-PROXY-56, IT-IDF-05 still
   expect them). Choice: not added — `04` §3.17 withdrew `X-ADC-Endpoint-Type` and the
   prescribed telemetry catalogue (r7), and `04` wins over `07`. The Endpoint and Runtime
   Agent are span attributes (`adc.endpoint`, `adc.runtime_agent`) and log fields of the
   proxy's request line instead. Cost if wanted: an hour.

5. **Request targets with invalid percent-encoding** (e.g. `/e/a/%zz`). Go's HTTP server
   answers `400 Bad Request` before the proxy sees the request, so such a target is not
   forwarded byte for byte (`04` §3.17 step 1 says "as received"). Every valid target is
   forwarded unchanged (TestVerbatimTarget). Choice: accept Go's behaviour. Why: the MVP
   uses no remainder at all (`00` §18.3), and a raw TCP listener only for malformed targets
   is speculative. If the owner wants them forwarded: a custom listener; a day.

6. **Order of the 503 for a missing credential Secret.** `04` §3.17 puts the 503 inside
   step 4a. Choice: the Secret lookup happens first in step 4a, so an Endpoint whose Secret
   is not cached answers 503 to every caller, authenticated or not (after the 404 of steps
   1-2). Why: there is nothing to authenticate against. Cost if changed: none (one branch).

## adc-vg1.4 binary and live configuration

7. **`k8s.io/client-go` added to `go.mod`** (an F0 path). The proxy must watch a ConfigMap
   and Secrets through the API (`04` §3.17, A-06); client-go informers are the standard way.
   Version v0.37.0, matching `k8s.io/apimachinery`. Alternative: a hand-written REST
   list/watch (more code to maintain). Cost if the owner objects: replace `source.go`, a day.

8. **RBAC on Secrets is namespace-wide** (`06` §6.1 says "the credential Secrets of
   Endpoints only"). The Secrets are named by the routing table at run time (`adc-cred-*` or
   any `secretRef` name), and Kubernetes RBAC cannot grant list/watch by name prefix, so the
   Role grants get/list/watch on all Secrets of the console namespace; the informer caches
   them in memory and the proxy reads only the ones the table names. The ConfigMap rule is
   restricted to `adc-inbound-routes` by `resourceNames` (the watch uses a
   `metadata.name` field selector). Alternative: one watch per named Secret (same RBAC, less
   memory) or a label every credential Secret must carry (needs C12/C15 and the `secretRef`
   rules to change). Cost if changed: source code only, half a day.

9. **No `/metrics` endpoint on the ops port** (`04` §3.17 lists `/healthz`, `/readyz`,
   `/metrics`). The project's telemetry library (`pkg/telemetry`, F0) exports metrics over
   OTLP only; a Prometheus endpoint would need a new exporter dependency and a decision in
   F0. The one metric the proxy records, `adc_inbound_routes_load_errors_total`
   (IT-RT-02), goes over OTLP. Cost if wanted: an F0 bead for the exporter plus one line here.

10. **Deleting the routing-table ConfigMap keeps the last good table** (the docs say only
    what happens on a parse error). Why: same rule as a broken table — the proxy keeps
    serving; disabling Endpoints is done by a new table. Cost if changed: one event handler.

## adc-vg1.5 image and sub-chart

11. **Sub-chart values and labels.** The sub-chart's values are the parent's
    `inbound.proxy.*` keys of `04` §9.1 (`image`, `instances`, `routesConfigMap`,
    `identityJwt`, `configSecretWait`) plus `telemetry.otlpEndpoint` /
    `resourceAttributes` (the chart value `telemetry.otlp.endpoint` of the console; C9 maps
    it when it adds the dependency). Every proxy pod carries
    `app.kubernetes.io/name=adc-inbound-proxy` (the label the platform NetworkPolicies of
    adc-njl.12 already select) and `adc.dev/proxy-instance=<instance>` (Service selector).
    The identity key Secret `adc-inbound-identity-key` has data key `key`; its ExternalSecret
    reads `remoteKey` `adc/inbound-identity-key`, property `value` (same property as the
    credential ExternalSecrets of `06` §9.3). Cost if changed: template edits, an hour.

12. **Runtime image** `gcr.io/distroless/static-debian12:nonroot`, pinned by digest; build
    stage = the Makefile's Go image pin. No platform pin exists for a base image of our own
    binaries. Cost if changed: one line.

13. **Chart render test not in the PR gate yet.** `charts/adc-inbound-proxy/chart_test.go`
    (TestChartRender) runs `helm` from PATH and is skipped in the Go image the gate uses;
    `make chart-lint` lints only `charts/adc`. Bead **adc-qcn** (F0 paths) asks the gate to
    lint the sub-chart and run the test. Until then it is run locally for each C7 PR.

## adc-vg1.8 request body kept open while streaming (flaky TestSSEUnbuffered)

14. ACCEPTED: **The proxy forwards in full-duplex mode.** The flaky gate failure was a real
    race: Go's HTTP/1.x server closes a request body that is not yet at EOF when the
    response header is written; the Transport, still reading that body for the upstream,
    then closes the upstream connection and the SSE stream is cut. The handler now calls
    `http.ResponseController.EnableFullDuplex()` before forwarding (works through the
    telemetry wrapper; HTTP/2 is full duplex anyway). Test `TestSSERequestBodyStillOpen`
    is deterministic (blocks without the fix). Cost if changed: one line.
## adc-vg1.7 span URL attributes

15. ACCEPTED: **Client span `url.full` set by the proxy; server span unchanged.** The proxy
    sends the forwarded path in `URL.Opaque` (verbatim bytes), which otelhttp renders as
    `http:/<path>` (no host). A small RoundTripper inside the client span now sets
    `url.full` to `<upstream><path>?<query>`; the handler wraps its Transport in
    `telemetry.Transport` itself (the binary passes the plain one). The server span already
    had `url.query`: SP-31 saw it missing because `pkg/telemetry` drops `url.query` and the
    query of `url.full` from every exported span (FR-155, by design). Exported spans
    therefore show `url.full` = `<upstream><path>` and no query. Cost if changed: small.

## adc-vg1.6 / adc-vg1.9 SSE idle timeout and keep-alive

16. OWNER-DECIDED (2026-12-14, Review C item 3, `09` Q-61 option b): **SSE keep-alive
    comment.** On an SSE response that has sent the caller nothing for
    `streaming.keepAliveInterval` (Helm value, default `30s`; parent key
    `inbound.proxy.streaming.keepAliveInterval`, sub-chart `streaming.keepAliveInterval`) the
    proxy sends the comment line `: keep-alive`. Implementation choice (ACCEPTED): the line
    ends with a single `\n` (no blank line) and is inserted only at the start of a line, so it
    never splits a line and never dispatches or splits an event; an upstream stalled inside a
    line gets none until the line ends. `docs/04` §9.1 and `09` Q-61 still need the answer
    written in (docs paths, not C7).

17. ACCEPTED: **Idle timeout scope.** `streaming.idleTimeout` (default `300s`) applies to SSE
    responses (`Content-Type: text/event-stream`) only, counts bytes from the upstream only
    (keep-alives do not hold it off), and starts when the response header arrives (a slow
    non-streaming answer is not cut). On expiry the proxy closes the upstream connection and
    ends the caller's stream cleanly (chunked end, not a reset); the request's log line has
    `reason=stream_idle_timeout`. `0s` turns either setting off. Cost if changed: small.
