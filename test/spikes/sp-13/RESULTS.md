# SP-13 results: agentgateway tracing / access-log attribute names (06 GAP-25)

Date: 2026-12-12 (UTC). Bead adc-6qj.11 (aliases GAP-25, B-26). Cluster `agent-dev-console-dev`.

## Versions

```
$ kubectl -n agentgateway-system get deploy agentgateway -o jsonpath='{..image}'
cr.agentgateway.dev/controller:v1.8.1
$ kubectl -n spike-sp13 get deploy sp13-egress -o jsonpath='{..containers[0].image}'
cr.agentgateway.dev/agentgateway:v1.8.1          # data plane; span resource service.version=1.8.1
$ kubectl -n otel get deploy otel-collector -o jsonpath='{..image}'
otel/opentelemetry-collector-contrib:0.166.0 busybox:1.37
```

## Setup

Own Gateway `spike-sp13/sp13-egress` (GatewayClass `agentgateway`, ClusterIP via
`AgentgatewayParameters sp13-clusterip`, listener `http` :8080), shaped like `06` §2.2/§2.4/§3.4:

* Connection `sp13-conn`, origin `echo`: `AgentgatewayBackend sp13-conn-echo` (TLS to
  echo-origin:443, private CA), `HTTPRoute sp13-conn-echo` with rules `r-aaa111`
  (PathPrefix `/c/sp13-conn/echo/alpha`, GET) and `r-bbb222` (`/beta`, POST), URLRewrite +
  RequestHeaderModifier, `-access` policy (`apiKeyAuthentication`, header `X-ADC-Gateway-Token`,
  Secret `sp13-gwkeys-sp13-conn` with one key per agent), `-cred` policy (`backend.auth`).
* Connection `sp13-dead`, origin `down` (rule `all`, backend port 9: nothing listens) for an
  upstream failure; `sp13-unnamed` route with an unnamed rule (control).
* Gateway keys: `sp13-agent-a` = raw token (the layout `06` §2.4 plans); `sp13-agent-b` = JSON
  `{"key":"<token>","metadata":{"agent":"sp13-agent-b","connection":"sp13-conn"}}`.
* `AgentgatewayPolicy sp13-telemetry` on the Gateway, three phases (`manifests/telemetry-*.yaml`):
  **plain** = tracing exactly like `adc-system/adc-gateways-tracing` (GRPC, `url`
  `http://otel-collector.otel.svc.cluster.local:4317`, randomSampling, `service.name` resource) +
  `accessLog: {}`; **otel** = `accessLog.preset: Otel`; **attrs** = CEL `attributes.add` on both
  tracing and access log.
* Nine requests per phase from `adc-stubs/a2a-caller`, each with its own W3C `traceparent`;
  spans read from `/data/otel/traces.jsonl` filtered by that traceId, log lines from
  `kubectl logs deploy/sp13-egress` matched by the same traceId.

`./run.sh` (idempotent): 47 PASS, 0 FAIL, plus OBSERVED lines. Raw evidence in `out/`
(gitignored). `CLEANUP=1 ./run.sh` / `CLEANUP_ONLY=1 ./run.sh` remove everything.
(No case depends on echo-origin records except the OBSERVED upstream-traceparent line; the run
was repeated after the lead's smoke.sh record clears and is unaffected.)

## Facts

### 1. Server span (one per request, `kind` SERVER, scope `agentgateway`)

Span name `"<METHOD> <matched PathPrefix>/*"`, e.g. `GET /c/sp13-conn/echo/alpha/*`; `unknown`
when no route matched. Attributes (plain phase, ok case):

| Attribute | Example | Meaning |
|---|---|---|
| `gateway` | `spike-sp13/sp13-egress` | `<ns>/<Gateway>` |
| `listener` | `http` | listener name (= Gateway `sectionName`) |
| `route` | `spike-sp13/sp13-conn-echo` | `<ns>/<HTTPRoute>`; **absent** when no route matched (404) |
| `route_rule` | `r-aaa111`, `r-bbb222`, `all` | HTTPRoute **rule `name`** (the rule's `sectionName`); **absent** for an unnamed rule and for 404 |
| `endpoint` | `echo-origin.adc-stubs.svc.cluster.local:443` | upstream host:port actually dialled; absent when no upstream call (401/404) |
| `http.response.status_code` | `200`, `401`, `404`, `503` | status returned to the caller |
| `error.type` | `APIKeyAuth`, `NotFound`, `UpstreamFailure` | only on failures; same value as `reason` |
| `reason` | as above | |
| `http.request.method`, `url.path`, `url.query`, `url.scheme`, `server.address`, `server.port`, `client.address`, `network.protocol.version`, `protocol` (`http`), `duration` (`34ms`), `trace.id`, `span.id` | | |

Span status: unset on success; `{"code":2 (ERROR), "message": ...}` on failure, messages
`api key authentication failure: invalid credentials` / `... no API Key found`,
`route not found`, `upstream call failed: Connect: deadline has elapsed`.

Resource attributes: `service.name` (from the policy's `resources`), `service.namespace` =
Gateway namespace, `service.version=1.8.1`, `service.instance.id`, `host.name`,
`k8s.namespace.name`, `k8s.pod.name`, `k8s.pod.ip`, `k8s.node.name`.

**No built-in attribute names the backend object, the policy that acted, or the caller's API key /
agent.**

### 2. Client span (upstream call, `kind` CLIENT, child of the server span)

Name `GET echo-origin.adc-stubs.svc.cluster.local:443`; attributes
`agentgateway.outbound.kind=Primary`, `agentgateway.outbound.subtype=Http`, and older-style
`http.method`, `http.host`, `http.path` (rewritten upstream path, e.g. `/alpha/x?m=...`),
`http.status`. No route/rule attributes.

### 3. Trace context

The caller's `traceparent` is continued: the server span has the caller's traceId and
`parentSpanId` = the caller's span id (PASS). The client span is the server span's child (PASS),
and echo-origin received `traceparent: 00-<same trace>-<client span id>-01` (OBSERVED).

### 4. Access log (gateway pod stdout, text `key=value`, not JSON)

Format: `<ts>\t<level>\trequest <fields>`; level `info` for 2xx, `error` for 4xx/5xx.

* Default (`accessLog: {}` or no accessLog): `gateway`, `listener`, `route_rule`, `route`,
  `endpoint`, `src.addr` (ip:port), `http.method`, `http.host`, `http.path` (path **with**
  query), `http.version`, `http.status`, `trace.id`, `span.id` (= server span id), `protocol`,
  `error="..."`, `reason=`, `duration`.
* `preset: Otel`: the same names as the server span: `client.address`, `http.request.method`,
  `server.address`, `url.path`, `url.query`, `url.scheme`, `server.port`,
  `network.protocol.version`, `http.response.status_code` (and `gateway`, `listener`,
  `route_rule`, `route`, `endpoint`, `trace.id`, `span.id`, `error`, `reason`, `duration`).
* Missing route/rule/endpoint fields are omitted, as on spans.

### 5. CEL-added attributes (`frontend.tracing.attributes.add` / `frontend.accessLog.attributes.add`)

All evaluated per request and added next to the built-ins (span attributes / extra log fields):

| CEL | Value observed |
|---|---|
| `proxy.gateway.namespace + "/" + proxy.gateway.name` | `spike-sp13/sp13-egress` |
| `proxy.listener.name` | `http` |
| `proxy.route.name` / `proxy.route.namespace` | `sp13-conn-echo` / `spike-sp13` (bare name) |
| `proxy.route.rule` | `r-aaa111`; absent for an unnamed rule |
| `backend.name` | `spike-sp13/sp13-conn-echo` (`<ns>/<AgentgatewayBackend>`) |
| `response.code` | `200` |
| `proxy.error.reason` | `APIKeyAuth`, `NotFound`, `UpstreamFailure` |
| `apiKey.agent` | `sp13-agent-b` for the JSON key; **absent** for the raw key and on 401 |
| `apiKey` (log) | raw key: `{"key": "<redacted>"}`; JSON key: `{"key": "<redacted>", "agent": "sp13-agent-b", "connection": "sp13-conn"}` |
| `source.unverifiedWorkload.namespace + "/" + ...name` | `adc-stubs/a2a-caller-6b55d79b59-cpjd5` (by source IP, unverified) |

An expression whose input is missing (no route on 404, no `apiKey` on 401) silently omits the
attribute; the request is unaffected.

### 6. Agent identity: the Secret data key name is dropped

The `06` §2.4 layout (Secret key = Runtime Agent id, value = token) gives the data plane no agent
name: the controller turns each Secret entry into `{key | keyHash, metadata}` and discards the
entry name (`controller/pkg/agentgateway/plugins/traffic_plugin.go` v1.8.1, `APIKeyEntry` and
`processAPIKeyAuthenticationPolicy`, ~lines 1000-1125: a value not starting with `{` becomes
`APIKeyEntry{Key: v}` with no metadata). Observed: raw key → `apiKey` = `{"key":"<redacted>"}`
only. A JSON value `{"key":"<token>","metadata":{...}}` (or `keyHash: "sha256:<hex>"` +
metadata) exposes the metadata as `apiKey.<field>` to CEL.

## Conclusion

Egress telemetry can be attributed to a Connection, origin and rule from built-in fields alone:
`route` = `<console-ns>/<c>-<o>` and `route_rule` = the rule id (or `all`) on the server span and
the default access log; `gateway`/`listener` name the egress Gateway. Status is
`http.response.status_code` (span, Otel-preset log) / `http.status` (default log), failures add
`error.type`/`reason`. Two caveats: (a) parsing `<c>` and `<o>` back out of `<c>-<o>` is
ambiguous when names contain `-`; the request path `/c/<c>/<o>/...` (`url.path` / `http.path`)
is unambiguous and is also present on unmatched (404) requests, which have no `route`; (b) the
calling Runtime Agent is **not** in any built-in field. It needs the gateway-key Secret values
written as JSON with metadata (e.g. `{"key":"<token>","metadata":{"agent":"<a>"}}`) plus a
CEL attribute `apiKey.agent` in the Gateway's tracing/access-log policy.

## Can now be written

* `06` GAP-25 → resolved with the names above: Connection/origin from `route` (or `url.path`),
  rule from `route_rule`, Gateway from `gateway`, upstream from `endpoint` (or CEL
  `backend.name`), status `http.response.status_code`, failure class `error.type`.
* `04` GAP-13 (→ 06 GAP-25) row closes the same way; `04` §9 tracing policy shape
  (`frontend.tracing` with `url`, `protocol: GRPC`, `resources`, optional `attributes.add`) is
  confirmed.
* `06` §2.4 step 3 (only if agent attribution is wanted): Secret value format becomes JSON with
  `metadata.agent` (ESO template), and the egress Gateway's tracing/access-log policy adds
  `adc.agent: apiKey.agent`. Owner/design decision; nothing in 07/08 is blocked on it.
* `07` §6 SP-13 row: no blocked tests depend on it; the test cases are run.sh's checks.
* Note for SP-11/GAP-23: agentgateway continues an incoming `traceparent` and forwards a new
  one (its client span) upstream.

## Still open

* Whether agent attribution is required at all (needs the JSON key layout above) — owner/design.
* Which name convention to use for the Connection attribute (parse `route` vs path vs an extra
  CEL attribute such as `metadata.connection` from the key) — design.
* Not tested: two `frontend` policies on one Gateway (merge/precedence, e.g. the shared tracing
  policy plus a per-feature access-log policy); OTLP access-log export (`accessLog.otlp`);
  sampling knobs; inbound (`adc-ingress`) side with `a2a` backends (field names are the same
  code path, rule = `ep-<e>` expected).
* Which policy acted is not emitted (only `reason`, e.g. `APIKeyAuth`).
