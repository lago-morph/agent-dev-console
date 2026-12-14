# Inbound Auth Proxy in the dev cluster (spike deployment, bead adc-aek)

A real Inbound Auth Proxy on the real inbound path of `kind-agent-dev-console-dev`, for the
wave-2 spikes SP-11, SP-23, SP-31 and the proxy part of SP-07. Not the product install: the
routing table, the side routes and the agentgateway route/policy are hand-written stand-ins
for what the console generates (`06` §6.2–§6.5).

```sh
charts/adc-inbound-proxy/dev/deploy.sh               # build, kind load, install, smoke (idempotent)
SKIP_BUILD=1 charts/adc-inbound-proxy/dev/deploy.sh  # without rebuilding the image
charts/adc-inbound-proxy/dev/smoke.sh                # smoke only
```

## What runs (namespace `adc-system` = `<console-ns>`)

```
caller ──> adc-internal (:80/:443, side internal) ─┐                                   ┌─> kagent adc-runtime/gw-smoke
           adc-edge     (:80/:443, side external) ─┴─> adc-inbound :8080 / :8081 ──> adc-ingress :8080 ─┤
                                                       (Inbound Auth Proxy)                            └─> agent-recorder (adc-stubs)
```

| Object | Source |
| --- | --- |
| Deployment / Service `adc-inbound` (ports internal 8080, external 8081, ops 9090), SA + Role `adc-inbound-proxy` | Helm release `adc-inbound-proxy` of `charts/adc-inbound-proxy` with `values-dev.yaml` (image `adc-inbound-proxy:dev`, 1 replica, OTLP to `otel-collector.otel.svc:4317`) |
| ConfigMap `adc-inbound-routes` | `routes.in.yaml`, hashes filled in by `rehash/` |
| Secret `adc-cred-ep-bearer-token` (key `value`), Secret `adc-inbound-identity-key` (key `key`) | random values made once by `deploy.sh`, never printed |
| HTTPRoutes `adc-ep-ep-{open,bearer}-{internal,external}` on `adc-internal` / `adc-edge` (listeners `http`, `https`; no hostname) | `ingress.yaml` (side ingress, `06` §6.2) |
| `AgentgatewayBackend adc-kagent-a2a`, HTTPRoute `gw-smoke-inbound` + policy `gw-smoke-inbound-rewrite` | `ingress.yaml` (`06` §6.3: POST only, rewrite to `/agents/adc-runtime/gw-smoke`, rest and query dropped) |
| `AgentgatewayBackend adc-dev-recorder-a2a`, HTTPRoute `recorder-stub-inbound` | `ingress.yaml`: **no rewrite, any method** — `agent-recorder` records the target and headers exactly as agentgateway received them from the proxy |
| Pod `adc-dev-curl` | `smoke.sh` (curl client inside the cluster) |

Endpoints: `ep-open` (open) and `ep-bearer` (bearer-token), both on both sides, base path
empty. Runtime Agents: `gw-smoke` (real kagent Agent, Anthropic `claude-haiku-5-5`,
`maxTokens: 32`) and `recorder-stub` (agent-recorder). URLs from inside the cluster:

```
http://adc-internal.adc-system.svc/ep-open/gw-smoke          # internal side
http://adc-edge.adc-system.svc/ep-bearer/recorder-stub/x?y=1  # external side, rest + query
http://adc-inbound.adc-system.svc:8080/...                    # proxy directly (internal port)
```

The bearer token: `kubectl --context kind-agent-dev-console-dev -n adc-system get secret
adc-cred-ep-bearer-token -o jsonpath='{.data.value}' | base64 -d` — pipe it into the client,
never print it (see `smoke.sh`).

## How the spikes use it

* **SP-31** (path remainder and query byte for byte): call `…/ep-open/recorder-stub<rest>?<query>`
  on either side; `agent-recorder` (`GET agent-recorder.adc-stubs.svc:9090/_requests`) shows the
  target agentgateway forwarded (no rewrite on that route); the proxy forwards
  `/<e>/<a><rest>?<query>` unchanged (unit test `TestVerbatimTarget`). The kagent hop
  (`gw-smoke`) drops rest and query by design.
* **SP-23** (SSE unbuffered, identity header passed): `SendStreamingMessage` on
  `…/ep-bearer/gw-smoke` (real kagent) or `…/recorder-stub` (`#script:stream <n> <ms>`); the
  recorder shows exactly one `Authorization: Bearer <JWT>` with `sub: endpoint:ep-bearer`,
  `iss: adc-inbound-proxy`.
* **SP-11** (one trace id): send a `traceparent`; the proxy continues it (server span on the
  side listener, client span to `adc-ingress`) and exports to the dev OTel collector (`service.name
  adc-inbound-proxy`, `deployment.environment dev`).
* **SP-07, proxy part** (changed Secret value without restart): change
  `adc-cred-ep-bearer-token` (e.g. `kubectl create secret generic … --dry-run=client -o yaml |
  kubectl apply -f -` from a file); the proxy picks up the new value through its Secret watch
  within about a second; the old token then gets `401`.
* To add Endpoints or Runtime Agents: edit `routes.in.yaml` (and `ingress.yaml` for the routes),
  run `SKIP_BUILD=1 deploy.sh`. The proxy reloads the ConfigMap without restart.

## Removal

```sh
K="kubectl --context kind-agent-dev-console-dev -n adc-system"
helm uninstall adc-inbound-proxy --kube-context kind-agent-dev-console-dev -n adc-system
$K delete -f charts/adc-inbound-proxy/dev/ingress.yaml
$K delete configmap adc-inbound-routes; $K delete secret adc-cred-ep-bearer-token adc-inbound-identity-key
$K delete pod adc-dev-curl
```
