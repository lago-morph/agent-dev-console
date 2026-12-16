# Ingress

The console needs two kinds of HTTP traffic carried into the cluster: the **console host** to the
console, and each **Endpoint side's base URL** to the Inbound Auth Proxy. That is the whole
ingress interface point: two upstreams, a few Helm values and, if you use Gateway API, the routes
the console generates. Anything that forwards HTTP the way §1.2 says can carry it: a Gateway API
implementation, a tunnel, a load balancer, an API gateway or a function URL. Wiring another
ingress needs **no console code**.

Sources (they win where this summary differs): `docs/04` §3.16, §4.4.2 row "Ingress", §9.1,
§9.3; `docs/06` §6, §6.1, §6.2; the code in `pkg/ingress/gatewayapi/gatewayapi.go` (the
generated side route) and `pkg/inbound` (the proxy: `table.go`, `headers.go`, `problem.go`,
`webhook/verifier.go`); the chart templates `charts/adc/templates/gateways.yaml`,
`_validate.tpl`, `_helpers.tpl` (`adc.edgeListener`) and `charts/adc-inbound-proxy/values.yaml`.
The DNS names these routes carry are the [DNS chapter](dns.md).

**Tested:** only the owner's setup (§6): a Cloudflare tunnel in front of the chart's agentgateway
Gateway `adc-edge`, and the chart's agentgateway Gateway `adc-internal` for the internal side.
Path, query and streaming behaviour were measured for that combination only (spike SP-30).
Everything said here about other ingresses is the contract they must meet, not a tested claim;
[recipes.md](recipes.md) has untested starting points.

Placeholders: `<console-ns>` is the release namespace; `<side>` is `internal` or `external`;
`<e>` an Endpoint name; `<instance>` and `<port>` the proxy instance serving the side and its
port for it (§1.1).

## 1. What the console expects from the platform

### 1.1 Two upstreams

| Caller reaches | Must arrive at | Notes |
|---|---|---|
| the console host, all paths (`endpoints.external.url`: the UI, `/api/v1/...`, `/auth/login`, `/auth/callback`, `/auth/logout`) | Service **`adc-console`, port 8080**, in `<console-ns>` | plain HTTP at the Service; HTTPS towards the browser (§1.2) |
| per side with a `baseUrl`: `<baseUrl>` and every path below it | Service **`<instance>`, port `ports.<side>`**, in `<console-ns>` | chart default: one instance `adc-inbound` serving both sides, `internal` 8080, `external` 8081 (`adc-inbound-proxy.instances`); the port tells the proxy which side a call came in on |

An Endpoint URL is `<baseUrl>/<e>/<worker>-<model>[<rest>][?<query>]` (`docs/06` §6). All
Endpoints of a side share the side's base URL, so the ingress needs one rule per side, not one
per Endpoint; the proxy answers `404` itself for unknown or disabled Endpoints.

### 1.2 How the forwarder must forward (upstream contract)

| Requirement | Why |
|---|---|
| **Path and query unchanged**, including the base path (no prefix stripping, no rewriting, no normalisation of `%2F`, `//`, dot segments) | the proxy strips the side's base path itself (`pkg/inbound/table.go` `SplitTarget`) and forwards `<rest>` and `<query>` verbatim to agentgateway (`docs/06` §6) |
| **Request body unchanged**, byte for byte (no re-encoding, no JSON re-serialising) | webhook Endpoints check an HMAC-SHA256 over the raw body (`pkg/inbound/webhook/verifier.go`); a changed body is `401` |
| **Headers unchanged**: `Authorization`, `webhook-id`, `webhook-timestamp`, `webhook-signature` (Standard Webhooks), `X-Hub-Signature-256` (GitHub), `X-Hub-Signature` (Bitbucket Cloud), `X-GitHub-Event`, `X-Event-Key` (the event type the pull-request filter reads), `Content-Type`, `Accept`, `A2A-Version`, `traceparent` | they carry the Endpoint authentication (bearer token or webhook signature) and the A2A request; the proxy removes the credential headers itself after checking them (`pkg/inbound/headers.go`) |
| **Responses not buffered**: `text/event-stream` passed through as it arrives | sync-streaming calls answer with SSE; a buffering forwarder delivers all events at the end or times out |
| **Response / idle timeout at least the longest expected call** | a sync call sends nothing until the agent answers. For SSE the proxy sends a `: keep-alive` comment on a stream silent for `adc-inbound-proxy.streaming.keepAliveInterval` (30 s) and closes it after `idleTimeout` (300 s) without upstream bytes; a non-streaming sync call has no keep-alive, so the forwarder's timeout caps it |
| **Request size**: webhook bodies up to 16 MiB | the webhook policy on `adc-ingress` buffers up to 16 MiB (`docs/06` §6.3); a smaller forwarder limit rejects larger deliveries first |
| **TLS terminated anywhere before the Service** | the console and the proxy listen in plain HTTP. The console host must be HTTPS for the browser: the login cookies are `Secure` when `endpoints.external.url` is `https` (`pkg/authz/oidc/oidc.go`), and the OIDC redirect URI is `<endpoints.external.url>/auth/callback` |
| **Any `Host`** | neither the console nor the proxy routes by `Host`; only a Gateway API Gateway does (its route's `hostnames`), so a forwarder in front of a Gateway must keep the public host or set it to the route hostname |
| **Cookies and redirects of the console host passed through** (`Set-Cookie`, `Cookie`, `302` with `Location`) | the browser login (authorization code flow) |

If the platform restricts who may reach the proxy's side port with NetworkPolicies (the owner
admits the external port 8081 only from the pods of `adc-edge`, §6), admit your forwarder there.

### 1.3 With Gateway API (optional)

For the console to generate the side routes (§2.2) and the chart to render the console route
(§2.1), the platform needs:

* Gateway API CRDs (`gateway.networking.k8s.io/v1`) and **any implementation** of them; the
  routes are plain `HTTPRoute`s with nothing implementation-specific. The chart can render the
  Gateways itself with any `gatewayClassName` (default `agentgateway`), or attach to Gateways the
  platform owns.
* On every Gateway the routes attach to: a **listener that admits routes from `<console-ns>`**
  (`allowedRoutes.namespaces`; a Gateway in another namespace needs `from: All` or a
  `Selector`). The chart's own Gateways admit `from: Same` only. A route that no listener admits
  is not `Accepted`, carries no traffic and gets no DNS record from a controller ([dns.md](dns.md)).
* No ReferenceGrant: every route and its backend Service are in `<console-ns>`.

Without Gateway API, set `ingress.profile: none`, leave `inbound.<side>.ingress` out and point
your forwarder at the Services of §1.1 (§3.4).

## 2. What the console produces

### 2.1 Chart objects (`charts/adc/templates/gateways.yaml`)

| Object | When | Shape |
|---|---|---|
| `Gateway <ingress.gateway.name>` (default `adc-edge`), `<console-ns>` | `ingress.profile: gateway` and `ingress.gateway.create: true` | class `gatewayClassName`; one listener: `https` on `listenerPort` with `tls.secretName` (mode `Terminate`), or `http` on `listenerPort` when the Secret name is empty; `allowedRoutes: Same`; metadata `annotations` from `ingress.gateway.annotations` |
| `HTTPRoute adc-console`, `<console-ns>` | `ingress.profile: gateway` (chart Gateway or yours) | `parentRefs: [{name: <ingress.gateway.name>, namespace: <ingress.gateway.namespace>, sectionName: <listener>}]` (namespace and sectionName only with `create: false`; with `create: true` the listener is `http` or `https` as above); `hostnames: [<host of endpoints.external.url>]`; one rule without a path match to `adc-console:8080` |
| `Gateway <inbound.<side>.ingress.gateway.name>` (e.g. `adc-internal`), `<console-ns>` | `inbound.<side>.ingress.create: true` and a name other than the edge Gateway's | as the edge Gateway, with the side block's `gatewayClassName`, `listenerPort`, `tls`, `annotations`; the listener is named `sectionName` (default `https` with TLS, `http` without) |

`adc-ingress` and `adc-egress` (also in `gateways.yaml`) are the runtime's agentgateway Gateways,
not part of this point: they stay agentgateway and are reached only inside the cluster.

### 2.2 Generated side routes (GitOps commit, applied by ArgoCD)

For each Endpoint `<e>` and each side whose flag is set on the Endpoint **and** whose
`inbound.<side>.ingress` is present, one route in `<console-ns>` (`docs/06` §6.2; golden
`pkg/ingress/gatewayapi/testdata/worked-example.golden.yaml`):

```yaml
apiVersion: gateway.networking.k8s.io/v1
kind: HTTPRoute
metadata:
  name: adc-ep-<e>-<side>
  namespace: <console-ns>
  labels: {app.kubernetes.io/managed-by: adc-runtime-adapter, console.adc.dev/adapter-version: "1",
           console.adc.dev/owner-kind: Endpoint, console.adc.dev/owner-name: <e>}
spec:
  parentRefs: [{name: <ingress.gateway.name>, namespace: <ingress.gateway.namespace>, sectionName: <ingress.gateway.sectionName>}]
  hostnames: [<inbound.<side>.ingress.hostname>]
  rules:
  - name: endpoint                       # PathPrefix is segment-wise: /github does not match /github2
    matches: [{path: {type: PathPrefix, value: <basePath>/<e>}}]
    backendRefs: [{name: <instance>, port: <port>}]
  - name: other                          # the rest of the base path: the proxy answers 404, not the Gateway
    matches: [{path: {type: PathPrefix, value: <basePath or />}}]
    backendRefs: [{name: <instance>, port: <port>}]
```

`namespace` and `sectionName` are left out when empty. No filter and no rewrite: path and query
reach the proxy as received. The route appears with the first enabled Endpoint that has the side
and goes in the same commit that clears the side flag, disables or deletes the Endpoint. The
console reads no route status (A-28): check it with kubectl (§4).

### 2.3 Not produced

No Ingress objects, Services of type `LoadBalancer` or `NodePort`, tunnels, certificates, DNS
records, NetworkPolicies or ReferenceGrants. The address of a chart-rendered Gateway is whatever
its implementation gives it (agentgateway: a Service named after the Gateway; on the owner's
kind, `adc-internal` gets its address from MetalLB).

## 3. Helm values

### 3.1 Keys

| Value | Default | Meaning |
|---|---|---|
| `endpoints.external.url` | `""` (required) | the console's URL; its host is the console route's hostname and the OIDC redirect base. Use a host-only URL (the route matches the host, not a path) |
| `ingress.profile` | `gateway` | `gateway`: render the console route (and the edge Gateway if `create: true`); `none`: neither, the platform routes the console host to `adc-console:8080`. `cloudflare-tunnel` is a deprecated alias of `gateway` (the install notes warn) |
| `ingress.gateway.create` | `true` | `true`: the chart renders the edge Gateway in `<console-ns>`; `false`: the console route attaches to your Gateway |
| `ingress.gateway.name` | `adc-edge` | name of the edge Gateway (rendered or yours) |
| `ingress.gateway.namespace`, `.sectionName` | unset | `create: false` only: your Gateway's namespace (`""` = `<console-ns>`) and listener (unset = every listener); rejected with `create: true` |
| `ingress.gateway.gatewayClassName`, `.listenerPort`, `.tls.secretName`, `.annotations` | `agentgateway`, `80`, `adc-edge-tls`, `{}` | `create: true` only; `tls.secretName: ""` = plain `http` listener (e.g. behind a tunnel); annotations e.g. a DNS target ([dns.md](dns.md)) |
| `inbound.<side>.baseUrl` | `""` | the side's base URL (absolute, no query or fragment; a path is the side's base path); `""` = the side has no URLs |
| `inbound.<side>.ingress` | absent | absent = no generated route for the side (A-13); present = generate `adc-ep-<e>-<side>` (§2.2) |
| `inbound.<side>.ingress.hostname` | — | must equal the host of `baseUrl` (chart check) |
| `inbound.<side>.ingress.create` | — | `true`: the chart renders the side Gateway (§2.1). A side may name the edge Gateway instead: then no second Gateway is rendered, and `sectionName` must be the edge listener, `http` or `https` (chart check) |
| `inbound.<side>.ingress.gateway.{name, namespace, sectionName}` | — | the route's parent; `namespace` only with `create: false` |
| `inbound.<side>.ingress.gateway.{gatewayClassName, listenerPort, tls, annotations}` | — | `create: true` only, as for the edge Gateway |
| `adc-inbound-proxy.instances` | one instance `adc-inbound`, `sides: [internal, external]`, ports `internal: 8080`, `external: 8081`, `ops: 9090` | the upstream Services of the sides (§1.1). Every side with a `baseUrl` must be served by exactly one instance, and every side an instance serves must have a `baseUrl` (chart check): **with only one side, set `sides` to that side** |
| `adc-inbound-proxy.streaming.{idleTimeout, keepAliveInterval}` | `300s`, `30s` | SSE idle cut-off and keep-alive comment interval (§1.2) |

### 3.2 Chart-rendered edge Gateway (the owner's shape, §6)

```yaml
endpoints: {external: {url: https://console.example.com}}
ingress:
  profile: gateway
  gateway: {create: true, name: adc-edge, listenerPort: 80, tls: {secretName: ""}}
inbound:
  external:
    baseUrl: https://api.example.com
    ingress:
      create: true
      gateway: {name: adc-edge, sectionName: http}   # same Gateway as the console: no second one
      hostname: api.example.com
```

### 3.3 Your own Gateway API Gateway

```yaml
endpoints: {external: {url: https://console.example.com}}
ingress:
  profile: gateway
  gateway: {create: false, name: public-gw, namespace: gateways, sectionName: https}
inbound:
  external:
    baseUrl: https://api.example.com
    ingress:
      create: false
      gateway: {name: public-gw, namespace: gateways, sectionName: https}
      hostname: api.example.com
```

The listener `https` of `gateways/public-gw` must admit routes from `<console-ns>` (§1.3).

### 3.4 No Gateway API: a forwarder outside the cluster, or none

```yaml
endpoints: {external: {url: https://console.example.com}}
ingress: {profile: none}             # forwarder: console.example.com -> adc-console.<console-ns>:8080
inbound:
  external:
    baseUrl: https://api.example.com # forwarder: api.example.com/* -> adc-inbound.<console-ns>:8081
  internal:
    baseUrl: http://adc-inbound.<console-ns>.svc.cluster.local:8080   # in-cluster callers, no ingress at all
```

No `inbound.<side>.ingress`, so no side routes are generated. How the forwarder reaches the
Services from outside the cluster (a LoadBalancer or NodePort Service you create, a tunnel
connector inside the cluster, a private network link) is platform work; [recipes.md](recipes.md)
has examples. A side whose base URL is the proxy Service is reachable only from inside the
cluster.

## 4. How to verify it

Read-only; replace `<ctx>` and the names.

Before the install:

1. Render and read the Gateways and routes:
   `helm template adc charts/adc -n <console-ns> -f <values> | grep -A12 -E '^kind: (Gateway|HTTPRoute)$'`.
   The chart's own checks (hostname equals the base URL host, edge listener, instance sides)
   fail the render with a message naming the key.
2. With your own Gateway: `kubectl --context <ctx> -n <ns> get gateway <name> -o
   jsonpath='{.spec.listeners[*].allowedRoutes}'` admits `<console-ns>`.

After the install (for the side routes: after an admin created an Endpoint with the side
enabled and ArgoCD synced):

3. Routes accepted: `kubectl --context <ctx> -n <console-ns> get httproute -o
   custom-columns=NAME:.metadata.name,HOSTS:.spec.hostnames,ACCEPTED:'.status.parents[*].conditions[?(@.type=="Accepted")].status',REFS:'.status.parents[*].conditions[?(@.type=="ResolvedRefs")].status'`
   shows `adc-console` and every `adc-ep-<e>-<side>` with `True` `True`.
4. Console host: `curl -sS -o /dev/null -w '%{http_code}\n' https://<console host>/` is `200`
   (the UI); `https://<console host>/api/v1/me` without a session is `401`.
5. Each side reaches the proxy: `curl -sS -i <baseUrl>/no-such-endpoint/x` answers `404` with
   `Content-Type: application/problem+json` and `"type":"https://adc.dev/problems/proxy/notFound"`
   (`pkg/inbound/problem.go`). Any other `404`, or a `502`/`503`, comes from the forwarder or
   the Gateway, not the proxy.
6. Path kept: `curl -sS -i '<baseUrl>/no-such-endpoint/x/%2Fy//z?a=1&a=2'` also gets the proxy's
   `404` (a forwarder that rejects or rewrites the path shows its own error).
7. With a test Endpoint and a Worker subscribed to it (console UI): a call in the request forms
   of `docs/06` §7 answers from the agent; a sync-streaming call with `curl -N` shows events as
   they come, not all at the end; a webhook Endpoint accepts a signed test delivery from the
   sender (a `401` means the body or the signature header changed on the way).

## 5. Not supported

* A forwarder that rewrites the path, strips the base path, normalises the URL, re-encodes the
  body or buffers responses (§1.2).
* A path in `endpoints.external.url`: the console route matches the host only.
* Per-Endpoint hostnames or DNS records: one hostname per side (`docs/06` §6.2).
* Generated routes other than Gateway API `HTTPRoute`s (no Ingress objects, no provider-specific
  objects). Other ingresses are configured by the platform against §1.
* Any ingress other than the owner's Cloudflare tunnel and agentgateway Gateways as a tested
  setup; building or testing other ingresses is the 0.3 idea adc-dqr.8.
* Route or reachability status in the console UI (A-28): check with kubectl (§4).
* Changing `adc-ingress` or `adc-egress` (the runtime's agentgateway objects, not this point).

## 6. The owner's platform (worked example)

From [worked-example.md](worked-example.md), `platform/README.md` ("tunnel", "Net", "netpol")
and [`charts/adc/ci/values-mvp.yaml`](../../../charts/adc/ci/values-mvp.yaml); the only tested
setup.

* **Edge:** a remotely-managed Cloudflare tunnel `agent-dev-console-mvp`, cloudflared in
  namespace `cloudflared` (2 replicas, [`platform/tunnel/`](../../../platform/tunnel/)). Its
  ingress rules forward `adc.shareplay.com` (console) and `adc-api.shareplay.com` (external
  side) to `http://adc-edge.adc-system.svc.cluster.local:80`. Cloudflare's edge holds the public
  certificate and sets `Host` to the public hostname, so the Gateway's hostname match works.
* **Values:** `ingress.profile: gateway`; `ingress.gateway` `name: adc-edge`, `listenerPort:
  80`, `tls.secretName: ""` (listener `http`), annotation `external-dns.kubernetes.io/target:
  <tunnel-id>.cfargotunnel.com` ([dns.md](dns.md) §6); `inbound.external` with `ingress.create:
  true` on `adc-edge`, `sectionName: http`; `inbound.internal` with its own Gateway
  `adc-internal` (`create: true`, listener `https` on 443, TLS Secret `adc-internal-tls`,
  hostname `adc-api.mvp.int.shareplay.com`). One proxy instance `adc-inbound` serves both sides
  (8080 internal, 8081 external).
* **Internal side:** `adc-internal` is an agentgateway Gateway whose Service gets an address
  from MetalLB (pool `172.18.250.64/26` on kind's Docker network); in-cluster callers resolve
  the hostname through CoreDNS and BIND ([dns.md](dns.md) §6).
* **NetworkPolicy:** `adc-system/adc-inbound-proxy-external-port` admits the proxy's external
  port 8081 only from the pods of `adc-edge`; the internal port and the ops port are open in the
  cluster ([`platform/netpol/`](../../../platform/netpol/)).
* **Measured (SP-30, `docs/06` §6.2):** tunnel, `adc-edge` and `adc-internal` keep path and
  query byte for byte and pass SSE unbuffered. Cloudflare answers `400` to raw non-ASCII bytes
  in the URL, agentgateway's HTTP/2 listeners `431` above about 16 KiB of path and headers, and
  Cloudflare ends a response after **about 125 s without bytes** (`524` for a sync call, a reset
  for a silent stream), which is why the proxy's `keepAliveInterval` is 30 s.
* **Checks:** [`platform/tunnel/smoke.sh`](../../../platform/tunnel/smoke.sh) (tunnel connected,
  rules), [`platform/netpol/smoke.sh`](../../../platform/netpol/smoke.sh);
  `test/smoke/s3/20-reach.sh` (side routes Accepted on the right Gateway, both sides reach the
  proxy) and `test/smoke/s3/40-calls.sh`, `50-webhook.sh` (calls and webhooks through both
  sides).

To replace the tunnel: keep §1-§4, forward the two hosts to `adc-edge` (or straight to the
Services with `profile: none`, §3.4), drop the target annotation or point it at your forwarder,
and change the names in the rows "`adc.shareplay.com`", "`adc-api.shareplay.com`" and
"`agent-dev-console-mvp` (tunnel)" of [worked-example.md](worked-example.md) §2.
