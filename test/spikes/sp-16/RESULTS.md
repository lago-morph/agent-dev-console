# SP-16 results: Service names/ports of the Gateways and kagent A2A; ReferenceGrant needs

Bead adc-6qj.13 · 06 V-2, V-10 · 09 B-20 · 07 §6 row SP-16 · date 2026-12-12 (cluster time)
Cluster `agent-dev-console-dev` (kind), namespaces `spike-sp16` (plays `<console-ns>`) and
`spike-sp16-b` (another namespace). Re-run: `test/spikes/sp-16/run.sh` (26 PASS, 0 FAIL,
6 OBSERVED; idempotent; deletes both namespaces at the end unless `KEEP=1`). No LLM call.

## Versions

```
$ kubectl -n agentgateway-system get deploy -o jsonpath=...image
agentgateway=cr.agentgateway.dev/controller:v1.8.1
kagent-controller=ghcr.io/kagent-dev/kagent/controller:1.1.0-beta1
adc-ingress proxy=cr.agentgateway.dev/agentgateway:v1.8.1
Gateway API CRDs v1.7.0 standard (ReferenceGrant v1 served, v1beta1 storage)
```

## Questions → facts

### Q1 (V-2) Service that agentgateway creates for a Gateway

Fact: for each Gateway agentgateway v1.8.1 creates a **Deployment and a Service with the
Gateway's name in the Gateway's namespace**. Each listener becomes one Service port
**`listener-<port>`, port = targetPort = the listener port**. The Service type is
**LoadBalancer by default**. To get ClusterIP, set `AgentgatewayParameters.spec.service.spec.type: ClusterIP`
and reference it with `Gateway.spec.infrastructure.parametersRef`. The parameters object is
namespace-local, so it must be in the Gateway's namespace. `Gateway.status.addresses` holds only
`type: IPAddress` (the ClusterIP or the LB IP). No hostname is published, so the base URL comes from
the name convention, not from status.

```
$ kubectl -n adc-system get svc adc-egress adc-ingress
adc-egress   ClusterIP 10.107.156.155  8080/TCP   ports [{"name":"listener-8080","port":8080,"targetPort":8080}]
adc-ingress  ClusterIP 10.111.48.105   8080/TCP   ports [{"name":"listener-8080","port":8080,"targetPort":8080}]
adc-edge     LoadBalancer 172.18.250.2 80,443     (no infrastructure.parametersRef -> default type)
$ kubectl -n adc-system get gateway adc-egress -o jsonpath='{.status.addresses}'
[{"type":"IPAddress","value":"10.107.156.155"}]
# own Gateway sp16-gw, listeners http:8080 + alt:9091, parametersRef sp16-clusterip:
service/sp16-gw ClusterIP 8080/TCP,9091/TCP  names listener-8080 listener-9091; deployment.apps/sp16-gw
# reachability from a pod in another namespace:
curl http://adc-egress.adc-system.svc.cluster.local:8080/sp16-probe   -> 404 (route not found)
curl http://adc-ingress.adc-system.svc.cluster.local:8080/sp16-probe  -> 404 (route not found)
```

Conclusion: the 06 §2.2 default `http://adc-egress.<console-ns>.svc.cluster.local:8080` is
correct when the Gateway is named `adc-egress` with listener port 8080. The same holds for the
proxy upstream `http://adc-ingress.<console-ns>.svc.cluster.local:8080`. Both are correct
only if the chart also renders an `AgentgatewayParameters` with `service.spec.type: ClusterIP`
and references it from both Gateways. Without it, both Gateways get LoadBalancer Services,
which exposes them outside the cluster.

### Q2 (V-10) kagent A2A Service

Fact: Service **`kagent-controller` in namespace `kagent`, ClusterIP, single port `controller`
8083 → container port `http` 8083, no `appProtocol`**. A2A path `/agents/<ns>/<name>`.
Without `Authorization` kagent answers 401 (trusted-proxy). An unsigned `alg: none` JWT with
`sub` is accepted.

```
$ kubectl -n kagent get svc kagent-controller -o jsonpath=...
kagent-controller.kagent ClusterIP controller:8083 appProtocol=
POST http://kagent-controller.kagent.svc.cluster.local:8083/agents/adc-runtime/gw-smoke (no auth) -> 401 Unauthorized
```

Conclusion: the default `runtime.kagent.a2aHost: kagent-controller.kagent.svc.cluster.local`
and `a2aPort: 8083` are correct for a kagent installed in namespace `kagent` with release name
`kagent`.

### Q3 (B-20) ReferenceGrant needs for inbound routes

Setup: Gateway `sp16-gw` and the HTTPRoutes in `spike-sp16`. Backends are in `spike-sp16-b` or `kagent`.

| Case | backendRef from HTTPRoute in `spike-sp16` | ReferenceGrant | Route `ResolvedRefs` | Traffic |
|---|---|---|---|---|
| X1 | core `Service sp16-echo` in `spike-sp16-b` | none | `False / RefNotPermitted` ("backendRef spike-sp16-b/sp16-echo not accessible to a HTTPRoute in namespace "spike-sp16" (missing a ReferenceGrant?)") | 500 `no backends available` |
| X2 | same | in `spike-sp16-b`: from HTTPRoute/`spike-sp16` to `Service sp16-echo` | `True` | 200 |
| X3 | `AgentgatewayBackend sp16-echo-static` in `spike-sp16-b` | none, or only the Service grant of X2 | `False / RefNotPermitted` | 500 |
| X4 | same | in `spike-sp16-b`: to `group: agentgateway.dev, kind: AgentgatewayBackend` | `True` | 200 |
| **K1** (06 §6.1/§6.3 design) | `AgentgatewayBackend sp16-kagent-a2a` **in the route's namespace**, `spec.a2a: {host: kagent-controller.kagent.svc.cluster.local, port: 8083}` | **none** | `True` | works (below) |
| K2 | core `Service kagent-controller` port 8083 in `kagent` directly | none (we may not create one in `kagent`) | `False / RefNotPermitted` | 500 |

K1 traffic through `sp16-gw` (route `PathPrefix /a2a/gw-smoke`, `URLRewrite ReplacePrefixMatch /agents/adc-runtime/gw-smoke`):

```
GET  /a2a/gw-smoke/.well-known/agent-card.json  (Bearer JWT)  -> 200, card with
     supportedInterfaces[0].url = http://sp16-gw.spike-sp16.svc.cluster.local:8080/a2a/gw-smoke
     (kagent's own card says http://kagent-controller.kagent.svc.cluster.local:8083/agents/adc-runtime/gw-smoke)
     with Host: public.example.test + X-Forwarded-Proto: https -> https://public.example.test/a2a/gw-smoke
POST /a2a/gw-smoke  GetTask{id: bogus}  (Bearer JWT)  -> 200 {"error":{"code":-32001,"message":"task not found",...TASK_NOT_FOUND}}  (identical to direct)
POST /a2a/gw-smoke  (no Authorization)                -> 401 (kagent's, passed through)
GET  agent card (no Authorization) / .well-known/agent.json (kagent 404) -> 503 "internal error";
     proxy log: protocol=a2a error="processing failed: agent card invalid JSON" reason=Internal
proxy log of the POSTs: protocol=a2a a2a.method=GetTask a2a.response.outcome=error a2a.response.error_code=-32001
```

Conclusions:
- **No ReferenceGrant is needed for the designed inbound path.** `<a>-inbound` routes and
  `AgentgatewayBackend adc-kagent-a2a` are both in `<console-ns>`. The a2a backend reaches
  kagent by DNS host/port, which is not a Gateway API object reference, so it crosses into
  `kagent` with no grant.
- agentgateway v1.8.1 enforces ReferenceGrant for cross-namespace `backendRefs` of **both**
  core Services and `AgentgatewayBackend`s. A grant is kind-specific: a Service grant does not
  cover AgentgatewayBackends.
- If a route pointed at the kagent Service directly (K2), the platform would need
  `manifests/kagent-referencegrant.NOT-APPLIED.yaml` (a ReferenceGrant in `kagent`, from
  HTTPRoute/`<console-ns>` to `Service kagent-controller`). That route would also lose the a2a
  backend's handling (A2A-aware logging, agent-card URL rewrite). X2 proves the mechanism in a
  namespace we own.
- Not a ReferenceGrant matter: routes attach to Gateways through `allowedRoutes`. The shared
  `adc-*` Gateways allow `from: Same` only, so routes must be in `adc-system` / `<console-ns>`.
  This spike used its own Gateway.

### Side observations (outside SP-16's questions, relevant to 04/06)

1. With the a2a backend type, agentgateway **rewrites the agent card's interface URLs**. It
   builds them from the request's scheme (`X-Forwarded-Proto`), `Host` and the **path as received
   before URLRewrite**. With the proxy forwarding `/<e>/<a>` to `adc-ingress`, the card will
   advertise `<scheme>://<Host the proxy sends>/<e>/<a>`. That is not the public
   `<base>/<e>/<a>` unless the proxy sets `Host` / `X-Forwarded-Proto` and adds back the base path.
   Agent-card serving is in 04 only if an Endpoint route matches GET. `<a>-inbound` is
   POST-only, so GET returns 404 at the route.
2. On the agent-card path the a2a backend turns a non-JSON upstream reply (kagent 401, 404)
   into **503 "internal error"**. JSON-RPC POSTs pass status and body through unchanged
   (401, 200 with JSON-RPC error).

## Can now be written

- **06 V-2 → resolved.** §2.2: Service = Gateway name, port = listener port (`listener-8080`).
  Default `runtime.egressGateway.baseUrl: http://adc-egress.<console-ns>.svc.cluster.local:8080`
  stands. Drop "VERIFY V-2". Add to §2.2 / §6.1: the chart renders `AgentgatewayParameters`
  (`service.spec.type: ClusterIP`) in `<console-ns>` and sets `infrastructure.parametersRef` on
  `adc-egress` and `adc-ingress`. Otherwise agentgateway's default is LoadBalancer.
- **04 §3.17 step 5 and §4.2.14 `Upstream` (proxy upstream, "VERIFY 06 V-2")** →
  `http://adc-ingress.<console-ns>.svc.cluster.local:8080`.
- **06 V-10 → resolved** (also closes SP-05's V-10 part). `runtime.kagent.a2aHost:
  kagent-controller.kagent.svc.cluster.local`, `a2aPort: 8083`; drop "VERIFY V-10" (06 §9,
  04 §9.1). Optional note: the host follows `<release>-controller.<kagent-ns>.svc`.
- **06 §6.1 / §6.3 (B-20):** no ReferenceGrant is needed for inbound routes. Route and
  `AgentgatewayBackend adc-kagent-a2a` share `<console-ns>`, and the a2a backend addresses kagent
  by hostname. Add one sentence: cross-namespace `backendRefs` (Service or AgentgatewayBackend)
  would need a kind-specific ReferenceGrant in the target namespace. The design avoids them.
- **07 / 09 blocked row "goldens"** can use these values: Service `adc-egress` / `adc-ingress`
  :8080 (port name `listener-8080`), `kagent-controller.kagent.svc.cluster.local:8083`, and no
  ReferenceGrant objects in the rendered inbound manifests. 07 §6 row SP-16 → done.

## Still open

- Card URL rewrite and 503-on-non-JSON-card (side observations 1–2): these need an owner
  decision on whether agent cards are served through Endpoints. They belong to SP-05 / SP-35
  territory, not SP-16.
- Not tested: a non-default kagent release name or namespace (the name is derived from the
  chart). Not tested: Gateway names over 63 characters.
