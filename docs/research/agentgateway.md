# Research: agentgateway as egress gateway for kagent agents

Sources, all read on 2026-12-09:
- Clone of `https://github.com/agentgateway/agentgateway` at commit `b6313bba4be0` (2026-12-09). Paths below are relative to the clone root (`/tmp/agentgateway`). `AGP` = `controller/api/v1alpha1/agentgateway/agentgateway_policy_types.go`, `AGB` = `controller/api/v1alpha1/agentgateway/agentgateway_backend_types.go`, `E2E` = `controller/test/e2e/testdata`.
- Docs at `https://agentgateway.dev/docs/kubernetes/latest/...` (the "Version 1.8.x" docs), fetched as Markdown by adding `.md` to the URL.
- kagent `ModelConfig` types from a clone of `https://github.com/kagent-dev/kagent` at commit `a7a377f2`.

"NOT FOUND" means I searched the places listed and found nothing. It does not prove the feature is absent.

---

## 1. Version, deployment modes, CRDs, where the controller lives

**Latest release: v1.8.1.**
- The newest git tag is `v1.8.1` (`git ls-remote --tags`; earlier tags include v1.8.0 and v1.7.0).
- The blog post "Agentgateway v1.8.1" is dated 2026-12-01 (https://agentgateway.dev/llms.txt).
- 1.8.x was released on 30 Nov 2026. It supports Kubernetes 1.32–1.37, Gateway API 1.5–1.7, MCP spec 2026-07-28, and Istio 1.23–1.32 (https://agentgateway.dev/docs/kubernetes/latest/release-notes/versions.md).
- The GitHub releases API was not reachable from this session. The version comes from git tags and the docs.

**Deployment modes**
- **Standalone**: the `agentgateway -f config.yaml` binary. The schema is in `schema/config.json` and `schema/config.md`, and examples are in `examples/*/config.yaml`. A Helm chart for running standalone mode on Kubernetes also exists: `controller/install/helm/agentgateway-standalone/`.
- **Kubernetes controller**: Gateway API plus agentgateway CRDs. The controller pushes config to the proxies over xDS.
  - Install with `helm upgrade -i ... agentgateway-crds oci://cr.agentgateway.dev/charts/agentgateway-crds --version v1.8.1`, then `... agentgateway oci://cr.agentgateway.dev/charts/agentgateway --version v1.8.1`. Gateway API CRDs v1.7.0 are installed first (https://agentgateway.dev/docs/kubernetes/latest/documentation/install/helm.md).
  - The default GatewayClass is `agentgateway`, with controllerName `agentgateway.dev/agentgateway` (`controller/install/helm/agentgateway/values.yaml` lines 253–260).

**The controller lives in the agentgateway repo**, under `controller/`: `controller/cmd/agentgateway`, `controller/pkg/agentgateway/...`, and `controller/install/helm/{agentgateway,agentgateway-crds}`.
- Some code comments still link to kgateway issues (for example `controller/pkg/agentgateway/translator/agw.go:443`).
- The A2A plugin accepts the legacy `kgateway.dev/a2a` appProtocol (`controller/pkg/agentgateway/plugins/a2a_plugin.go:19-20`).
- I did not check whether the kgateway repo still ships its own agentgateway integration.

**CRDs.** API group `agentgateway.dev`, version `v1alpha1` (`controller/api/v1alpha1/agentgateway/doc.go`). The CRD files are in `controller/install/helm/agentgateway-crds/files/crds/`:

| Kind | Short name | Purpose |
|---|---|---|
| `AgentgatewayBackend` | `agbe` | Backend types: `static`, `ai`, `mcp`, `a2a`, `dynamicForwardProxy`, `aws` (exactly one), plus inline `policies` (AGB lines 52–91). |
| `AgentgatewayPolicy` | — | Has `frontend`, `traffic` and `backend` sections, attached with `targetRefs` or `targetSelectors` (AGP lines 74–126). |
| `AgentgatewayParameters` | — | Data-plane deployment settings (Service type, Istio integration, and so on). |
| `AgentgatewayModel` | `agmodel` | Model catalog and matching (`agentgateway_model_types.go`). |

Gateway API resources it consumes: `Gateway`, `HTTPRoute`, `GRPCRoute`, `TCPRoute`, `TLSRoute`, `ListenerSet`, `BackendTLSPolicy`, `ReferenceGrant`, and `InferencePool` (inference.networking.k8s.io). Evidence: the targetRef validation rule at AGP line 82, `E2E/backendtls/base.yaml`, and the versions page.

What a policy can target (AGP line 82): `Gateway`, `HTTPRoute`, `GRPCRoute`, `ListenerSet`, `Service`, `AgentgatewayBackend`, `InferencePool`.
- `sectionName` selects a named HTTPRoute rule (`controller/pkg/agentgateway/plugins/reference_indexes.go:649 validateHTTPRouteRule`).
- `frontend` may only target a Gateway. `traffic` may target Gateway, ListenerSet, HTTPRoute, GRPCRoute or InferencePool (AGP lines 63–68).

**`TrafficPolicy` / `Backend` (the kgateway CRD names): NOT FOUND** in this repo's CRDs (searched `controller/install/helm/agentgateway-crds/files/crds/` and `controller/api`). The agentgateway names are `AgentgatewayPolicy` and `AgentgatewayBackend`.

## 2. Expressing a Connection

### Route match by host + path prefix + method

This is standard Gateway API HTTPRoute matching. Method match is translated at `controller/pkg/agentgateway/translator/agw.go:18 CreateAgwMethodMatch` and supported in the data plane at `crates/agentgateway/src/types/agent.rs:1214`. Rules can be named, and a policy can target a single rule with `sectionName`.

```yaml
apiVersion: gateway.networking.k8s.io/v1
kind: HTTPRoute
metadata: {name: conn-github-ro, namespace: egress}
spec:
  parentRefs: [{name: egress-gw}]
  hostnames: ["api.github.com"]          # host the agent sends (Host header)
  rules:
  - name: read
    matches:
    - path: {type: PathPrefix, value: /repos/acme/}
      method: GET
    backendRefs: [{group: agentgateway.dev, kind: AgentgatewayBackend, name: github-api}]
```

### Backend for an external HTTPS origin

Use a `static` backend plus TLS.
- One way: Gateway API `BackendTLSPolicy` with `wellKnownCACertificates: System` (`E2E/backendtls/base.yaml` lines 52–90).
- The other way: the inline `policies.tls` (`BackendTLS`: `sni`, `caCertificateRefs`, `verifySubjectAltNames`, `insecureSkipVerify`, mTLS cert refs; AGP lines 570–623).

```yaml
apiVersion: agentgateway.dev/v1alpha1
kind: AgentgatewayBackend
metadata: {name: github-api, namespace: egress}
spec:
  static: {host: api.github.com, port: 443}
  policies:
    tls: {sni: api.github.com}
```

### Credential injection from a Kubernetes Secret

Use `backend.auth` in an `AgentgatewayPolicy`, or the inline `policies.auth` on the backend (AGP lines 1739–1830, `BackendAuth`).
- **Primary credential**: `secretRef` (`{name, key}`; the key defaults to `Authorization`) plus an optional `location` (header name and prefix, query parameter, or cookie). If no location is given, the value goes into `Authorization: Bearer ...`.
- **Additional credentials**: `credentials[]`, up to 8, each with its own `location` and `secretRef`.
- **Other kinds**: `key` (inline), `passthrough`, `aws`, `azure`, `gcp`, `oauthTokenExchange`, `crossAppAccess`, `jwtSign`.
- **Namespace**: the Secret ref is local, so the Secret must be in the same namespace as the policy (`shared_types.go:149-189`, `LocalSecretKeyRef`). An ESO-managed Secret in the egress namespace works.
- **Per-route credentials**: the e2e test attaches `backend.auth` to an **HTTPRoute** (`E2E/backendauth/credentials.yaml`). So two HTTPRoutes, or two named rules targeted with `sectionName`, can point at the same backend and use different Secrets. This is the "same origin, different credentials per path" requirement.

```yaml
apiVersion: agentgateway.dev/v1alpha1
kind: AgentgatewayPolicy
metadata: {name: conn-github-ro-cred, namespace: egress}
spec:
  targetRefs: [{group: gateway.networking.k8s.io, kind: HTTPRoute, name: conn-github-ro}]
  backend:
    auth:
      secretRef: {name: github-ro-token, key: token}
      location: {header: {name: Authorization, prefix: "Bearer "}}
```

**Other header changes**: `traffic.headerModifiers` (Gateway API `HTTPHeaderFilter`, static values; `shared_types.go:139`) or `traffic.transformation` (set/add/remove headers via CEL, plus `body` via CEL; AGP lines 2888–3010). Neither reads from Secrets. Only `backend.auth` and `apiKeyAuthentication` read Secrets.

### Deny by default

- A request that matches no route gets **404 "route not found"** (`crates/agentgateway/src/proxy/mod.rs:477,526`). Only paths and methods that have a route are allowed through.
- For stricter control, an `authorization` rule with `action: Allow` denies any request that matches none of its expressions. `Deny` overrides `Allow`, and every `Require` must hold (`controller/api/v1alpha1/agentgateway/rbac.go`; https://agentgateway.dev/docs/kubernetes/latest/documentation/security/authorization.md "Evaluation order").
- Denials return 403. Authentication failures return 401.

## 3. Authorizing by caller identity (agent A may use Connection X, agent B may not)

Authorization is CEL in `traffic.authorization`, `backend.authorization`, or `frontend.networkAuthorization` (L4, per connection, Gateway only) (`rbac.go`; authorization.md; network-authorization.md). Identity variables are listed in `schema/cel.md` lines 154–183:

| Mechanism | CEL variable | Notes / evidence |
|---|---|---|
| Istio ambient (HBONE mTLS) or a client cert with a SPIFFE ID | `source.identity.{trustDomain,namespace,serviceAccount}` (Istio SPIFFE format), `source.spiffeId`, `source.subjectAltNames`, `source.subjectCn` | Cryptographically verified. The HBONE outer identity is kept through nested TLS (`crates/agentgateway/src/transport/stream.rs:238-255`). The ambient egress waypoint setup (Gateway with an `HBONE` listener on 15008, `AgentgatewayParameters.spec.istio.enabled`, and a ServiceEntry labelled `istio.io/use-waypoint`) is in https://agentgateway.dev/docs/kubernetes/latest/integrations/istio/ambient-egress.md. |
| Frontend mTLS (Gateway `spec.tls.frontend.default.validation`, `AllowValidOnly`) | `source.subject*`, `source.spiffeId`, `source.certificate` | https://agentgateway.dev/docs/kubernetes/latest/documentation/setup/listeners/mtls.md. Each agent pod would need its own client certificate. |
| SPIFFE Workload API (SPIRE) | `source.spiffeId` | Example is standalone only (`examples/traffic-spiffe/`). A Kubernetes CRD field for the Workload API: NOT FOUND. |
| Source pod lookup by IP | `source.unverifiedWorkload.{name,namespace,serviceAccount}` | Comes from the controller's workload discovery and is **not cryptographically verified** (`schema/cel.md:175`; `crates/agentgateway/src/cel/types.rs:409-428`; `controller/pkg/syncer/workloads.go`). |
| Source IP | `cidr('10.0.0.0/8').containsIP(source.address)` | authorization.md "Restrict access by source address". |
| JWT | `traffic.jwtAuthentication` (`providers[].issuer`, `audiences`, `jwks.inline` or `jwks.remote.url`, `requiredClaims`) → `jwt.sub`, `jwt.*` | AGP lines 1280–1314; `E2E/remotejwtauth/secured-route-with-url.yaml`. A documented pattern for validating Kubernetes ServiceAccount tokens (issuer and JWKS of the kube-apiserver): NOT FOUND (searched the docs pages fetched above and the e2e testdata). |
| API key per agent | `traffic.apiKeyAuthentication` (`secretRef` / `secretSelector`, keys may be `sha256:` hashes, custom `location`) → `apiKey.*` metadata | AGP lines 1606–1634. The agent would hold a gateway key, but not the origin credential. |
| Ext authz | `traffic.extAuth` (gRPC/HTTP, `forwardBody`) → `extauthz.*` | AGP line 3258. |

Example: only the kagent SA `worker-a` may use this Connection when the client is in an ambient mesh.

```yaml
spec:
  targetRefs: [{group: gateway.networking.k8s.io, kind: HTTPRoute, name: conn-github-ro}]
  traffic:
    authorization:
      action: Allow
      policy:
        matchExpressions:
        - "source.identity.namespace == 'kagent' && source.identity.serviceAccount in ['worker-a']"
```

Side note: the repo also has a "Substrate actor egress" integration with per-actor policy, credential injection, a dynamic CA and minted actor JWTs (`crates/agentgateway/src/http/substrate/README.md`). Its policies exist only in the standalone config (`schema/config.md:594`). A Kubernetes CRD for it: NOT FOUND (searched `controller/api`, `controller/pkg`). kagent's `ModelConfig.actorJwt` refers to Substrate (`kagent/go/api/v1alpha3/modelconfig_types.go:576-580`).

## 4. How an agent pod sends traffic through agentgateway

| Pattern | Path/method filtering + credential injection? | Evidence |
|---|---|---|
| **A. Per-origin hostname on the gateway.** The agent calls `http://<gw-svc>` with `Host: api.github.com`, or a DNS alias. The gateway originates TLS to the origin. | Yes | Normal HTTPRoute `hostnames` plus a `static` backend with TLS (§2). |
| **B. Path prefix per Connection on one hostname**, with Gateway API `URLRewrite` | Yes | The URLRewrite pattern is shown in a2a.md (below). |
| **C. Istio ambient egress waypoint.** The agent calls the real host and ztunnel steers it to the waypoint. | Yes, for HTTP. The doc example uses `http://httpbin.org` on port 80. | ambient-egress.md. This pattern also gives verified `source.identity`. |
| **D. HTTPS CONNECT proxy (`HTTPS_PROXY`)** | **Route mode**: host-level allowlist only, by CONNECT authority. The tunnel is opaque, so there is **no path filtering and no header injection**. **Tunnel mode + TLS termination with a dynamic CA (MITM)**: full HTTP policies (path, method, headers, credentials). The client must trust the CA. | Standalone docs: https://agentgateway.dev/docs/standalone/latest/documentation/configuration/egress-proxy.md (mode comparison table); `examples/traffic-egress-proxy/config-dynamic-tls.yaml` (`tls.mode: dynamicCa` plus HTTP transformations). |

CONNECT handling in Kubernetes mode:
- **CRD support exists.** `AgentgatewayPolicy.spec.frontend.connect.mode: Deny | Route | Tunnel` targets a Gateway, optionally by `port` (AGP lines 754–771; `controller/pkg/agentgateway/plugins/frontend_policies.go:413`; `controller/pkg/agentgateway/plugins/testdata/frontendpolicy/connect-port.yaml`).
- **Dynamic CA exists.** A Gateway HTTPS listener with `tls.options: {agentgateway.dev/tls-certificate-source: DYNAMIC_CA}` mints a certificate per hostname (`controller/pkg/agentgateway/translator/conversion.go:1458,1630`; `E2E/dynamic-ca-cert/dynamic-ca-cert.yaml`).
- **Not documented end to end.** An end-to-end Kubernetes doc or e2e test combining `connect: Tunnel` with a DYNAMIC_CA listener: NOT FOUND. The Kubernetes Devin doc says "The egress proxy is documented for the standalone agentgateway binary" (https://agentgateway.dev/docs/kubernetes/latest/integrations/llm/clients/devin.md).
- **Dynamic forward proxy.** `AgentgatewayBackend.spec.dynamicForwardProxy: {}` routes to the Host or SNI of the request (AGB lines 71–76). It carries a warning to add access controls.
- **Plain-HTTP `HTTP_PROXY` (absolute-form URI).** Not verified (no doc found).

## 5. Inbound (webhooks) and A2A/MCP

**Client authentication options on a route**:
- `jwtAuthentication`, `apiKeyAuthentication`, `basicAuthentication` and `oidc` (AGP lines 1067–1086)
- `extAuth`
- CEL `authorization` on headers or body (`request.body` can be buffered)

**Shared-secret webhooks** that send a static token in a header (for example a token header) can be validated by `apiKeyAuthentication` with `location: {header: {name: X-...}}` and keys from a Secret (AGP lines 1606–1634).

**HMAC signature verification** (for example GitHub `X-Hub-Signature-256`): **NOT FOUND** as a native policy or CEL function. `schema/cel-functions.md` has `sha256.encode`, `sha1.encode`, `md5.encode` and `base64`, but no HMAC. In `crates/`, "hmac" appears only in JWT key checks (`crates/agentgateway/src/crypto/jwt.rs`). Options:
- `extAuth` to a small verifier service, with `forwardBody` (AGP line 3281).
- Verify in the console's own webhook processor.

**A2A**:
- Use `AgentgatewayBackend.spec.a2a: {host, port}` (AGB line 136), or a Service port with `appProtocol: agentgateway.dev/a2a` (legacy `kgateway.dev/a2a`) (`a2a_plugin.go:19-60`).
- The gateway rewrites the agent card `url` to the gateway address (https://agentgateway.dev/docs/kubernetes/latest/documentation/agent/a2a.md).
- Example: `E2E/a2a/common.yaml`.
- Routing to kagent's A2A endpoint is therefore an HTTPRoute to the kagent Service. kagent's exact A2A URL path was not checked here.
- A webhook payload is not A2A JSON-RPC. `traffic.transformation.request.body` (CEL) could reshape it (AGP line ~2930). This has not been verified end to end.

**MCP**: `AgentgatewayBackend.spec.mcp`, `backend.mcp.authorization` (tool-level), `mcp.*` CEL variables (`schema/cel.md` lines 184–210), and the MCP spec 2026-07-28 (versions.md).

## 6. LLM routing (Anthropic) and kagent ModelConfig

Anthropic backend (https://agentgateway.dev/docs/kubernetes/latest/integrations/llm/providers/anthropic.md):

```yaml
apiVersion: agentgateway.dev/v1alpha1
kind: AgentgatewayBackend
metadata: {name: anthropic, namespace: agentgateway-system}
spec:
  ai:
    provider:
      anthropic: {model: "claude-opus-4-6"}   # model optional/overridable
  policies:
    auth:
      secretRef: {name: anthropic-secret}     # Secret key "Authorization"; sent as x-api-key
```

- The HTTPRoute matches `/v1/messages`, or `/v1/chat/completions` for OpenAI-compatible input that the gateway translates.
- Providers listed in `LLMProvider` (AGB lines ~200–260): openai, copilot, azureopenai, azure, anthropic, gemini, vertexai, bedrock, custom. Provider groups are available for failover.

**kagent ModelConfig pointing at agentgateway** (kagent repo, `go/api/v1alpha3/modelconfig_types.go`, group `api.kagent.dev`):
- `spec.anthropic.baseUrl` exists (line 132).
- `apiKeySecret` is optional (`AtMostOneOf=actorJwt;apiKeySecret;tokenPassthrough`, line 575), so the agent pod need not hold the Anthropic key. The gateway injects it.
- `defaultHeaders` exists (line 617).
- The agentgateway kagent doc shows a ModelConfig pointed at the gateway Service, using the Ollama provider (https://agentgateway.dev/docs/kubernetes/latest/integrations/agent-runtimes/kagent.md). That doc uses `kagent.dev/v1alpha2`, while kagent main is now `v1alpha3`.
- An Anthropic-specific kagent + agentgateway doc: NOT FOUND.

## 7. Observability

All of the following are configured as `AgentgatewayPolicy.spec.frontend` on a Gateway (AGP lines 699–709).

**Tracing** (OTLP):
```yaml
frontend:
  tracing:
    backendRef: {name: opentelemetry-collector, namespace: tracing, port: 4317}
    protocol: GRPC
    randomSampling: "true"
```
- Source: https://agentgateway.dev/docs/kubernetes/latest/documentation/observability/traces/configs/otel.md.
- W3C `traceparent` is honoured (`clientSampling`, `parentNotSampled`; `schema/config.md:1760-1761`).
- Span attributes are listed in `schema/tracing.md`.

**Metrics**: the Prometheus/OpenMetrics endpoint is `:15020/metrics`, and all metrics use the `agentgateway_` prefix. The Helm chart has PodMonitor support (https://agentgateway.dev/docs/kubernetes/latest/documentation/observability/metrics/dataplane.md; `crates/agentgateway/src/config.rs:409`; `controller/install/helm/agentgateway/values.yaml:330`). The metric list is in `schema/metrics.md`.

**Access logs**: stdout by default. OTLP export with a CEL filter:
```yaml
frontend:
  accessLog:
    otlp: {backendRef: {name: opentelemetry-collector-logs, namespace: telemetry, port: 4317}, protocol: GRPC, filter: 'response.code >= 400'}
```
Source: https://agentgateway.dev/docs/kubernetes/latest/documentation/observability/access-logs/export.md. A full Loki/Tempo/Prometheus OTel stack guide is at `.../observability/otel-stack.md`.

## 8. Rate limiting, timeouts, retries

All of these sit under `traffic` in `AgentgatewayPolicy`:
- **Rate limiting**: `traffic.rateLimit` with `local[]` (`requests` or `tokens` per `unit`, `burst`), `global` (external rate-limit service), and `concurrency[]`. Can be conditional (AGP lines 3405–3607).
- **Timeouts**: `traffic.timeouts` (`request`, `responseIdle`) (AGP line 3657).
- **Retries**: `traffic.retry` (Gateway API `HTTPRouteRetry` plus CEL `precondition`/`condition`) (AGP line 3682).
- Native HTTPRoute `timeouts` and `retry` are also translated (`controller/pkg/agentgateway/translator/builtin_helpers.go:17,62`).
- Docs: `.../documentation/security/rate-limit/local.md`, `.../resiliency/timeouts/request.md`, `.../resiliency/retry/retry.md`.

## NOT FOUND summary

1. Kubernetes CRDs named `TrafficPolicy` or `Backend` in the agentgateway repo (they are `AgentgatewayPolicy` and `AgentgatewayBackend`).
2. HMAC webhook signature verification, either as a native policy or as a CEL function (`schema/cel-functions.md`, `crates/`).
3. A Kubernetes doc or e2e test for an HTTPS CONNECT forward proxy with TLS interception (`connect: Tunnel` + `DYNAMIC_CA`). The pieces exist in the CRDs; the documented egress proxy is standalone only.
4. A documented pattern for validating Kubernetes ServiceAccount JWTs as caller identity.
5. A Kubernetes CRD field for the SPIFFE Workload API, and Kubernetes CRDs for the Substrate actor egress policies (standalone config only).
6. An Anthropic-specific kagent + agentgateway guide (only the Ollama example).
7. Not checked: the GitHub releases API (blocked), the current kgateway repo, the plain-HTTP absolute-form `HTTP_PROXY` behaviour, and kagent's A2A URL path.
