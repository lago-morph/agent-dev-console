# 06 — Runtime Mapping: console kinds → kagent + agentgateway + ESO

Status: draft for review. Console kinds and field names: `05-data-model.md`. Components
(controller core C6, Runtime Adapter C7, Credential Store C5 — `CredentialStore`, formerly "SecretWriter"; the former Webhook Receiver C11 is
now part of the **Inbound Auth Proxy**, and the former RuntimeClient C10 is withdrawn because
the console does not invoke agents): `04-detailed-design.md` (to be aligned by the later pass).
Decisions followed: ADR-001…ADR-008 (`03-architecture-decisions.md`), including the
2026-12-10 rewrites (`00` §13).

**Sources of runtime field names.** Every kagent and agentgateway field below is taken from
`research/kagent.md` (kagent `main` @ a7a377f2, `api.kagent.dev/v1alpha3`) and
`research/agentgateway.md` (agentgateway v1.8.1, `agentgateway.dev/v1alpha1`). Markers:

* **[K]** kagent research, **[A]** agentgateway research;
* **[K:path]** / **[A:path]** a fact verified on 2026-12-10 directly in the clones used by the
  research files (`/tmp/kagent` @ a7a377f2, `/tmp/agentgateway` @ b6313bb), cited by file
  path relative to the clone root (e.g. **[K:go/adk/pkg/models/anthropic_adk.go:64-117]**);
* **[GW]** standard Gateway API (`gateway.networking.k8s.io/v1` HTTPRoute/Gateway fields:
  `parentRefs`, `rules[].name`, `matches[].path/method`, `filters` `URLRewrite` /
  `RequestHeaderModifier`, `backendRefs`, `status.parents[].conditions`) — agentgateway
  consumes Gateway API per [A] §1;
* **[ESO]** External Secrets Operator API (`external-secrets.io/v1` ExternalSecret:
  `secretStoreRef`, `target`, `data[].remoteRef.{key,property}`, `refreshInterval`,
  `target.template`, annotation `force-sync`). ESO is not covered by the research files; these
  fields are flagged for verification against the installed ESO version (V-1).
* **VERIFY** marks a value or shape that the research does not pin down; each is listed in §12.

Where the console needs something these runtimes lack, it is called out as a **GAP** (§10).

---

## 1. Namespaces, naming, ownership, garbage collection

### 1.1 Namespace strategy

| Namespace (Helm value, default) | Contents | Why |
|---|---|---|
| `adc-objects` (`namespaces.objects`) | Console-object ConfigMaps only (`05` §2.0; synced by ArgoCD) | Single source of truth, `05` §1.1. |
| `adc-status` (`namespaces.status`) | Status ConfigMaps written by the controller (`05` §2.4); not managed by ArgoCD | ConfigMaps have no status subresource (ADR-001). |
| `adc-system` (`namespaces.system`) | Console, controller, **Inbound Auth Proxy** (separate Deployment, ADR-004); public edge `Gateway adc-edge` (in front of the proxy) and ingress `Gateway adc-ingress` (behind the proxy) (Helm, `04` D-Q-27), static `AgentgatewayBackend` for kagent A2A, generated per-Runtime-Agent inbound `HTTPRoute`s (§6); ExternalSecrets for webhook shared secrets | Console and inbound-path components. |
| `adc-secrets` (`namespaces.secrets`) | Canonical Credential Secrets and gateway-token/gateway-key Secrets written by the Credential Store (`04` C5), PushSecrets, short-lived reveal ExternalSecrets/Secrets `adc-reveal-<cred>` (§3.1.1, `04` D-Q-23) | Source for every ESO materialisation below (Kubernetes-backed store `secrets.storeRef`). |
| `adc-runtime` (`namespaces.runtime`) | kagent `Agent`, `AgentTemplate` (generated + Helm default templates), `ModelConfig`, `EgressPolicy`, prompt ConfigMaps, `Harness` profiles, gateway-token and per-Model gateway-key Secrets (via ESO) | kagent references are **same-namespace only** ([K] §2 `template.ref`, `egressPolicyRefs`; §3 `apiKeySecret`; §5 data sources). Must be in kagent's `global.watchNamespaces` ([K] §8) — platform prerequisite. |
| `adc-egress` (`namespaces.egress`) | agentgateway egress `Gateway` (Helm-rendered), `HTTPRoute`s, `AgentgatewayBackend`s, `AgentgatewayPolicy`s for Connections **and per-Model LLM routes**, Connection and **inference** Credential Secrets, gateway-key Secrets (via ESO) | agentgateway Secret refs are local to the policy namespace ([A] §2 "LocalSecretKeyRef"). Separating it keeps external credentials (incl. the provider API key) out of the namespace where agents run. |

MVP: one target cluster, one runtime namespace (DM-Q-2).

### 1.2 Naming scheme for generated objects

`<w>` = Worker name (≤ 40), `<m>` = Model name (≤ 22), `<a>` = Runtime Agent name `<w>-<m>`
(≤ 63), `<c>` = Connection or GitRepository name, `<o>` = origin name (≤ 20), `<r>` = rule name,
`<cred>` = Credential name, `<p>` = Prompt name.

| Generated object | Namespace | Name | One per |
|---|---|---|---|
| kagent `Agent` | adc-runtime | `<a>` | Runtime Agent |
| kagent `AgentTemplate` | adc-runtime | `<a>` | Runtime Agent (model differs per agent) |
| kagent `EgressPolicy` | adc-runtime | `<a>-egress` | Runtime Agent with ≥ 1 outbound Connection/GitRepository |
| ESO `ExternalSecret` → `Secret` (gateway token) | adc-runtime | `<a>-gw-token` | Runtime Agent with egress |
| kagent `ModelConfig` | adc-runtime | `adc-model-<m>` (+ `adc-model-<m>-claude`, §3.2) | Model (× harness family in use) |
| ESO `ExternalSecret` → `Secret` (per-Model gateway key) | adc-runtime, adc-egress | `adc-llmkey-<m>` | Model used by ≥ 1 Runtime Agent |
| `AgentgatewayBackend` (AI, Anthropic) | adc-egress | `adc-llm-<m>` | same |
| `HTTPRoute` (LLM route) | adc-egress | `adc-llm-<m>` | same |
| `AgentgatewayPolicy` (LLM: body overrides, provider key, access) | adc-egress | `adc-llm-<m>` | same |
| `HTTPRoute` (inbound agent endpoint) | adc-system | `<a>-inbound` | Runtime Agent |
| `AgentgatewayPolicy` (inbound concurrency limit) | adc-system | `<a>-inbound-limits` | Runtime Agent of a Worker with `maxConcurrentInvocations` |
| Status `ConfigMap` | adc-status | `<kind>.<name>` | console object (`05` §2.4) |
| `ConfigMap` (prompt library) | adc-runtime | `adc-prompt-<p>` | Prompt referenced by ≥ 1 Worker |
| `ConfigMap` (Worker generated sections + inline text) | adc-runtime | `adc-worker-<w>` | Worker with ≥ 1 Runtime Agent |
| ESO `ExternalSecret` → `Secret` (Credential) | consumer ns | `adc-cred-<cred>` | (Credential, consumer namespace) |
| `AgentgatewayBackend` | adc-egress | `<c>-<o>` | origin of a used Connection/GitRepository |
| `HTTPRoute` | adc-egress | `<c>-<o>` | same |
| `AgentgatewayPolicy` (access) | adc-egress | `<c>-<o>-access` | same |
| `AgentgatewayPolicy` (credential) | adc-egress | `<c>-<o>-<r>-cred` | rule with a credentialBinding |
| ESO `ExternalSecret` → `Secret` (gateway keys) | adc-egress | `adc-gwkeys-<c>` | used Connection/GitRepository |

All names are ≤ 253 characters (DNS subdomain), which is the limit for these kinds. Label
values used below are ≤ 63 (Runtime Agent names are guaranteed ≤ 63 by DM-INV-02). Connection
and GitRepository names share one generated namespace (`<c>`); the console rejects a
GitRepository whose name equals a Connection name and vice versa (added to DM-INV-04 scope).

### 1.3 Ownership labels and annotations (every generated object)

```yaml
metadata:
  labels:
    app.kubernetes.io/managed-by: adc-runtime-adapter
    console.adc.dev/owner-kind: Worker          # Worker|Model|Prompt|Connection|GitRepository|Credential
    console.adc.dev/owner-name: triage
    console.adc.dev/runtime-agent: triage-haiku-low   # only on per-agent objects
    console.adc.dev/adapter-version: "1"
  annotations:
    console.adc.dev/owner-spec-hash: "sha256:77d0…"  # hash of the console object's spec.yaml (ConfigMaps have no generation)
    console.adc.dev/change-id: "0193aa2c-…"     # console change that produced this version
```

The adapter never sets ArgoCD tracking labels/annotations (e.g. `app.kubernetes.io/instance`),
so ArgoCD neither shows nor prunes runtime objects.

### 1.4 Garbage collection

Cross-namespace `ownerReferences` are not allowed by Kubernetes (console objects live in
`adc-objects`), so GC is label-driven:

1. **Finalizer** `console.adc.dev/runtime-cleanup` on every console-object ConfigMap that has
   generated objects (the VAP lets the controller change finalizers only, `05` §2.5; ArgoCD
   interaction V-21). On deletion the controller deletes all objects with
   `owner-kind=<Kind>,owner-name=<name>` in the runtime namespaces, waits for them to disappear,
   then removes the finalizer (FR-076).
2. **Desired-set diff** on every reconcile: the adapter computes the full desired set for an
   owner and deletes labelled objects of that owner not in it (e.g. removing a Model from a
   Worker deletes `<w>-<m>` Agent, AgentTemplate, EgressPolicy, token ExternalSecret, and its
   key in `adc-gwkeys-<c>`; FR-074).
3. **Orphan sweep** every 10 minutes (proposed): labelled objects whose owner no longer exists
   are deleted (covers controller crashes between steps), including status ConfigMaps in
   `adc-status`. Owner identity is (console kind, console name), independent of the storage
   backend, so a storage migration (`05` §10.3) does not orphan runtime objects.
4. **Same-namespace ownerReferences** where they help: ESO `creationPolicy: Owner` makes each
   materialised `Secret` owned by its `ExternalSecret` [ESO].
5. Gateway-token entries in secret/ESO (`<prefix>gateway-tokens/<a>`) are deleted by the
   adapter (CredentialStore library) after the Runtime Agent is gone.

---

## 2. Egress design

### 2.1 Overview (ADR-003)

```mermaid
flowchart LR
  A["Runtime Agent triage-haiku-low<br/>(kagent, ns adc-runtime)"] -- "HTTP + X-ADC-Gateway-Token (injected by kagent EgressPolicy)" --> G["agentgateway egress Gateway<br/>ns adc-egress :8080"]
  G -- "route /c/github-api-ro/api/... → strip prefix, check token, inject Bearer" --> GH["https://api.github.com"]
  G -- "route /c/widgets-repo/git/... → inject Basic" --> GIT["https://github.com"]
  A -. "inference: x-api-key = per-Model gateway key (injected by kagent)" .-> G
  G -. "route /m/haiku-low/... → check gateway key, inject thinking/effort + provider key" .-> LLM["https://api.anthropic.com"]
```

* Each Runtime Agent's kagent `EgressPolicy` allows **only** the in-cluster gateway origin
  (HTTP allowed for in-cluster services, [K] §4) and injects that agent's gateway token.
* agentgateway: deny-by-default (unmatched request → 404, [A] §2), per-route API-key check
  (only agents of Workers attached to the Connection), per-rule credential injection, TLS
  origination to the real origin ([A] §2).
* *Revised (2026-12-10):* inference traffic also passes the egress Gateway, through a per-Model
  LLM route that applies reasoning effort and injects the provider key (§3.2, ADR-003/ADR-008).

### 2.2 Static objects (Helm chart, not generated)

```yaml
apiVersion: gateway.networking.k8s.io/v1
kind: Gateway
metadata: {name: adc-egress, namespace: adc-egress}
spec:
  gatewayClassName: agentgateway          # default GatewayClass [A] §1
  listeners:
  - name: http                            # Connection / GitRepository routes (sectionName: http)
    protocol: HTTP
    port: 8080
    allowedRoutes: {namespaces: {from: Same}}
  - name: llm                             # per-Model LLM routes (§3.2), added 2026-12-10
    protocol: HTTP
    port: 8081
    allowedRoutes: {namespaces: {from: Same}}
```

Generated Connection routes attach with `parentRefs: [{name: adc-egress, sectionName: http}]`
and LLM routes with `sectionName: llm` [GW] (the §9 examples abbreviate the former as
`[{name: adc-egress}]`).

The agent-facing base URL is the Service that agentgateway creates for this Gateway; its DNS
name is configured as Helm value `runtime.egressGateway.baseUrl`, default
`http://adc-egress.adc-egress.svc.cluster.local:8080` (VERIFY V-2: Service name agentgateway
derives from the Gateway).

### 2.3 Decision: path-prefix scheme per Connection origin

**Agent-facing URL:** `<runtime.egressGateway.baseUrl>/c/<connection>/<origin-name><original path>`
e.g. `http://adc-egress.adc-egress.svc.cluster.local:8080/c/github-api-ro/api/repos/acme/widgets/issues`
→ `https://api.github.com/repos/acme/widgets/issues`.

Alternatives considered (ADR-003 left the choice to detailed design):

| Option | Verdict |
|---|---|
| A. Hostname per Connection on the gateway (`<connection>.egress…`, [A] §4 pattern A) | Rejected for MVP. Needs a resolvable DNS name per Connection: either a Service per Connection (one more generated object per Connection and per-Connection kagent EgressPolicy destinations) or cluster DNS changes (CoreDNS is platform-owned). Every new Connection would also change every agent's EgressPolicy origins. |
| **B. Path prefix per Connection origin on one gateway hostname** ([A] §4 pattern B, `URLRewrite`) | **Chosen.** One DNS name, one EgressPolicy destination and one gateway-token injection per agent regardless of how many Connections it uses; adding a Connection changes only gateway routes. Connection identity is explicit in the URL, so several Connections to the same origin with different credentials (inputs §1) never collide (cf. `05` I-8). |
| C. Istio ambient egress waypoint ([A] §4 C) | Later hardening (verified `source.identity`); requires a mesh the platform does not provide in MVP. |
| D. CONNECT proxy / TLS interception ([A] §4 D) | Excluded by ADR-003 (route mode has no path filtering or header injection; MITM not documented for Kubernetes). |

Consequences of B:

* Rule matching uses Gateway API `PathPrefix` / `Exact` on the prefixed path and a `URLRewrite`
  that replaces the matched prefix (`ReplacePrefixMatch`) or full path (`ReplaceFullPath`) and
  sets `hostname` to the origin host [GW]. Regex/glob rules cannot be prefix-stripped reliably,
  hence `05` restricts `pathMatch` to `Prefix|Exact` (GAP-14).
* `PathPrefix` matching is segment-wise [GW]; `05` defines console prefix semantics identically.
* Absolute URLs returned by origins (pagination `Link` headers, redirects to other hosts) do not
  go through the prefix; the generated prompt section tells agents to rewrite them (GAP-12).
* Most-specific-wins (FR-092) is Gateway API precedence (Exact over longer prefix over shorter
  prefix) [GW] — no extra logic.

### 2.4 Per-agent authorization: gateway token per Runtime Agent

1. **Generate.** When a Runtime Agent with egress is first needed, the adapter generates a
   256-bit random token and writes it via the CredentialStore library (`04` C5, linked into
   `adc-controller`; ADR-005) to secret/ESO at
   `<secrets.remoteKeyPrefix>gateway-tokens/<a>`, property `token`. It is never in git or
   console status.
2. **Agent side.** ExternalSecret `<a>-gw-token` (adc-runtime) materialises it; the agent's
   `EgressPolicy` destination for the gateway origin injects it ([K] §4
   `authentication.{header,prefix,secretKeyRef}`) as header `X-ADC-Gateway-Token`
   (Helm `runtime.egressGateway.tokenHeader`). kagent injection **replaces a placeholder header the
   client sends** ([K] §4: e.g. `Authorization: Bearer kagent-credential-injected`), so the
   generated prompt section instructs the agent to send
   `X-ADC-Gateway-Token: kagent-credential-injected` (VERIFY V-3: placeholder contract for a
   custom header with empty prefix).
3. **Gateway side.** For each used Connection/GitRepository `<c>`, ExternalSecret
   `adc-gwkeys-<c>` (adc-egress) materialises a Secret with **one key per Runtime Agent allowed
   to use `<c>`** (key = `<a>`, value = that agent's token). `AgentgatewayPolicy <c>-<o>-access`
   attaches `traffic.apiKeyAuthentication` with `secretRef` to that Secret and a header
   `location` ([A] §3; VERIFY V-4: Secret layout = one key per API key, and `location` shape as
   in BackendAuth). A token not in the set → 401 ([A] §2), so **authentication is the
   authorization**: an agent can use exactly the Connections attached to its Worker.
4. **Strip.** Each generated HTTPRoute rule removes `X-ADC-Gateway-Token` with a
   `RequestHeaderModifier` filter [GW] before forwarding, so the origin never sees it.
5. **Rotate.** Admin action "rotate gateway tokens" (or Worker recreation) writes new tokens and
   bumps `force-sync` on both ExternalSecrets.
6. **Hardening options:** store `sha256:`-hashed keys in `adc-gwkeys-<c>` ([A] §3 "keys may be
   `sha256:` hashes") via an ESO template (VERIFY V-5); later replace tokens with Istio ambient
   `source.identity` CEL authorization ([A] §3).

---

## 3. Per-kind mapping tables

### 3.1 Credential → ESO ExternalSecret (per consumer namespace)

| Console field | Runtime object / field | Transform | Notes |
|---|---|---|---|
| `metadata.name` | `ExternalSecret.metadata.name`, `spec.target.name` [ESO] | `adc-cred-<cred>` | One per consumer namespace: adc-egress (Model inference key — revised 2026-12-10, no longer adc-runtime; Connection/GitRepository bindings), adc-system (webhook secrets, read by the Inbound Auth Proxy). Created only where a consumer exists. |
| `spec.source.remoteRef.storeRef` | `spec.secretStoreRef.{kind,name}` [ESO] | copy; default Helm `secrets.storeRef` | |
| `spec.source.remoteRef.key` | `spec.data[].remoteRef.key` [ESO] | copy | |
| `spec.source.remoteRef.properties` | `spec.data[].remoteRef.property` [ESO] | `value` → key `value`; basic-auth → keys `username`, `password` (Secret keys are always the console names, whatever the provider property is called) | |
| `spec.source.remoteRef.version` | `spec.data[].remoteRef.version` [ESO] | copy if set | VERIFY V-1 |
| `spec.rotation.refreshInterval` | `spec.refreshInterval` [ESO] | copy | |
| `spec.valueVersion` | annotation `force-sync` on the ExternalSecret [ESO] | `"<valueVersion>"` | Forces an immediate refresh on rotation (UC-14). |
| binding `encoding: basic` | `spec.target.template.data` [ESO] | adds key `basic.<username>` = `b64enc(username ":" value)`; for basic-auth: key `basic` = `b64enc(username ":" password)` | agentgateway only prepends a prefix to a Secret value ([A] §2), so encoding is done by ESO templating. |
| `type: webhook-shared-secret` + `rotation.overlapSeconds` | additional data key `previous` | copy property `previous` | The Inbound Auth Proxy accepts both during overlap (Q-13). |
| `spec.type`, `generation`, flags, description | — | not mapped | Console-only. Generation runs in the Credential Store. |

Status back-mapping: ExternalSecret `Ready` condition [ESO] → `Credential.status.materializations[]`
and condition `SecretResolved`. (kagent `ModelConfig.status.secretHash` ([K] §3) now tracks the
per-Model gateway key, not the provider key.)

#### 3.1.1 Console read/write of credential values (ADR-005, `00` §13.8; mechanics to revisit)

| Operation | Objects (namespace `adc-secrets` unless noted) | Notes |
|---|---|---|
| Write (create / update / rotate / generate), `managed` and `existing` | CredentialStore writes Secret `adc-push-<cred>` (keys = console property names) and applies ESO `PushSecret adc-push-<cred>` [ESO] targeting `remoteRef.storeRef` / `remoteRef.key`, mapping each console key to the provider property named in `remoteRef.properties`; then bumps `valueVersion` (one commit, `05` §3.1). | For `existing` entries only the named properties are pushed; the PushSecret must not delete the remote entry when removed (ESO deletion/update policy fields: VERIFY V-1, GAP-29). Not used for a Kubernetes-backed store, where the CredentialStore writes the store Secret directly. |
| Read (reveal) | ESO `ExternalSecret adc-reveal-<cred>` → Secret `adc-reveal-<cred>`; the console API reads it on an audited reveal request (DM-INV-09) | Created on demand and deleted after the reveal (proposed, DM-Q-16) to avoid a permanent plaintext copy; refresh via `force-sync`. |
| Delete | `managed`: CredentialStore removes the provider entry (PushSecret deletion policy or provider API, GAP-29); `existing`: never deleted (DM-INV-24) | |

### 3.2 Model → kagent ModelConfig + per-Model agentgateway LLM route

*Revised (2026-12-10, `00` §13.3, ADR-003/ADR-008):* inference is routed through agentgateway
so that reasoning effort can be applied; the provider key moves to `adc-egress`.

**Findings on how to set Anthropic adaptive thinking + `output_config.effort`:**

| Path | Finding | Evidence |
|---|---|---|
| kagent ModelConfig | No thinking/effort field for Anthropic; only OpenAI `reasoningEffort` and Bedrock raw `additionalModelRequestFields`. | [K] §3; [K:go/api/v1alpha3/modelconfig_types.go:267-295] |
| kagent harness request builder | Builds the Messages request from model, `max_tokens`, system, temperature/top_p/top_k, `output_config.format` (structured output only), tools and cache breakpoints; no extra-body / per-request override hook. Headers only via `defaultHeaders`. | [K:go/adk/pkg/models/anthropic_adk.go:64-117], [K:go/adk/pkg/models/anthropic.go:28-94] |
| kagent harness response handling | Keeps only `text`/`text_delta` and `tool_use` blocks; `thinking` / `redacted_thinking` blocks are dropped and therefore not replayed in the next turn. | [K:go/adk/pkg/models/anthropic_adk.go:350-392, 446-463] |
| Claude / Codex harness | No effort/thinking setting compiled by kagent (the Claude Code CLI emits thinking itself). | grep `effort\|thinking` in [K:go/core/internal/translator/claude/], [K:go/harness/claude/] |
| agentgateway AI backend policy | `AgentgatewayPolicy.spec.backend.ai` has `overrides[] {field, value}` (set/overwrite a top-level body field), `defaults[]`, and `transformations[] {field, expression}` (CEL, higher priority than overrides). Fields are **top-level keys** of the JSON body. | [A:controller/api/v1alpha1/agentgateway/agentgateway_policy_types.go:2512-2577], [A:crates/agentgateway/src/llm/policy/mod.rs:860-896] |
| CEL for body merge | `llmRequest` = raw JSON LLM request in LLM policies; `merge` joins maps. | [A:schema/cel.md:153], [A:schema/cel-functions.md:27] |
| agentgateway Anthropic request type | Models `output_config.effort` explicitly and passes unknown fields (e.g. `thinking`) through (`#[serde(flatten)] rest`). | [A:crates/llm/src/types/messages.rs:14-45] |
| kagent credential to a custom base URL | With `apiKeySecret` set, kagent injects the Secret value as `x-api-key` for the origin of `anthropic.baseUrl`. | [K:go/core/internal/translator/credentials.go:263-267], [K:go/core/internal/translator/adkconfig/model.go:146-160] |

**Design (pending verification, GAP-01):** ModelConfig `anthropic.baseUrl` → per-Model route
on the egress Gateway → `AgentgatewayBackend` with `ai.provider.anthropic` ([A] §6). The route's
policy injects `thinking: {type: adaptive}` (override) and merges `effort` into
`output_config` with a CEL transformation (a plain override of `output_config` would drop a
structured-output `format` that kagent may send), and injects the provider key
(`backend.auth`). kagent authenticates to the route with a per-Model **gateway key** (its
`apiKeySecret`), checked by `apiKeyAuthentication` on header `x-api-key`.

| Console field | Runtime object / field | Transform | Notes |
|---|---|---|---|
| `metadata.name` | `ModelConfig.metadata.name` | `adc-model-<m>` | |
| `spec.provider: anthropic` | `ModelConfig.spec.provider: Anthropic`; `AgentgatewayBackend adc-llm-<m>`: `spec.ai.provider.anthropic` ([A] §6) | enum map | Further providers map to other kagent enum values / agentgateway providers when added. |
| `spec.modelId` | `ModelConfig.spec.model`; `spec.ai.provider.anthropic.model` | copy | |
| `spec.endpoint` | `AgentgatewayBackend adc-llm-<m>` provider host override (field VERIFY V-17); empty = provider default | — | No longer `anthropic.baseUrl`. |
| (derived) | `ModelConfig.spec.anthropic.baseUrl` | `<runtime.egressGateway.llmBaseUrl>/m/<m>` (default `http://adc-egress.adc-egress.svc.cluster.local:8081`, a second listener `llm` on the egress Gateway, §2.2) | The SDK appends `/v1/messages` (VERIFY V-17: AI backend path handling with a route prefix). A separate listener gives the LLM routes their own origin, so kagent's model credential binding (`x-api-key`) and the EgressPolicy gateway-token binding (`X-ADC-Gateway-Token`, §4) never share an origin. kagent adds URL values of the model config (the base URL) to the agent's egress destinations itself ([K:go/core/internal/translator/adkconfig/builder.go:295-307]), so no EgressPolicy entry is needed for it (GAP-17). |
| (derived) | `ModelConfig.spec.apiKeySecret`, `apiKeySecretKey` | `adc-llmkey-<m>`, `key` | Per-Model gateway key generated by the adapter (CredentialStore library, `<prefix>gateway-keys/models/<m>`), materialised by ESO in adc-runtime and adc-egress. Injected by kagent as `x-api-key` (evidence above). |
| (derived) | `AgentgatewayPolicy adc-llm-<m>`: `traffic.apiKeyAuthentication {secretRef: adc-llmkey-<m>, location: header x-api-key}` | — | Only holders of the gateway key may use the route (VERIFY V-16). |
| `spec.credentialRef` | `AgentgatewayPolicy adc-llm-<m>`: `backend.auth.secretRef {name: adc-cred-<cred>, key: value}` (sent as `x-api-key` to Anthropic, [A] §6) | — | Provider key lives only in adc-egress (FR-053). Must replace the client's `x-api-key` (VERIFY V-16). |
| `spec.reasoning.effort` | `AgentgatewayPolicy adc-llm-<m>`: `backend.ai.overrides: [{field: thinking, value: {type: adaptive}}]` and `backend.ai.transformations: [{field: output_config, expression: <merge>}]` | `<merge>` = `(has(llmRequest.output_config) ? llmRequest.output_config : {}).merge({"effort": "<effort>"})` (VERIFY V-18) | Absent → no thinking/effort fields. If Helm `runtime.kagent.reasoning.enabled: false` (default until GAP-01 is closed, proposed) the adapter omits both and reports the informational condition `SettingsApplied=False, ReasoningDisabledByPlatform` (Model stays usable; shown on the Model detail page, `02` UI-19, `05` §3.2). |
| `spec.maxTokens` | `ModelConfig.spec.anthropic.maxTokens` | copy | Must exceed thinking usage; with adaptive thinking the provider counts thinking tokens against it (product note; not verified here). Default kagent harness only (GAP-02). |
| `spec.parameters.temperature` / `topP` / `topK` | `spec.anthropic.temperature` / `topP` / `topK` | copy (strings / int) | Anthropic may reject sampling parameters together with thinking; the console warns when both are set (proposed; VERIFY in SP for GAP-01). |
| `spec.parameters.promptCaching` / `cacheTTL` | `spec.anthropic.promptCaching` / `cacheTTL` | copy | |
| — | `spec.stream` | constant `true` | Harmless for all modes ([K] §3 default true). |
| flags, description | — | not mapped | |

Harness-specific variants: if any Worker using Model `<m>` has a harness profile of the
**Claude** family (specialized Workers only, ADR-008), the adapter additionally generates
`adc-model-<m>-claude` containing only `provider`, `model`, `apiKeySecret(Key)` and
`anthropic.baseUrl` (the only Anthropic option the Claude harness accepts, [K] §3), and reports
the dropped fields in `unappliedSettings`. Because the base URL still points at the LLM route,
reasoning effort is applied for Claude-harness agents too — unless the Claude Code CLI sets
its own `thinking`/`output_config`, which the override/transformation would then overwrite
(VERIFY in GAP-01 spike).

### 3.3 Prompt → kagent prompt-library ConfigMap

| Console field | Runtime | Transform | Notes |
|---|---|---|---|
| `metadata.name` | `ConfigMap.metadata.name` | `adc-prompt-<p>` | Label `kagent.dev/prompt-library: "true"` ([K] §5; it is a label, not an annotation). |
| `spec.text` | `ConfigMap.data.prompt` | trailing newlines trimmed | Included verbatim; included text is **not** re-rendered ([K] §5), so `{{` in user text is inert. |
| `spec.description` | annotation `console.adc.dev/description` | copy (truncated 256) | kagent has no prompt description ([K] §5); our own annotation is harmless. |
| `spec.format`, flags | — | not mapped | |

Generated only while ≥ 1 Worker with ≥ 1 Runtime Agent references the Prompt.

### 3.4 Connection → agentgateway (egress) + Inbound Auth Proxy config (inbound)

| Console field | Runtime object / field | Transform | Notes |
|---|---|---|---|
| `egress.origins[o]` | `AgentgatewayBackend <c>-<o>`: `spec.static.{host,port}` ([A] §2) | parse origin; port default 443 | Generated only when ≥ 1 Runtime Agent uses `<c>` outbound. |
| `origins[o].tls.sni` / default host | `AgentgatewayBackend.spec.policies.tls.sni` ([A] §2) | copy or host | TLS origination. |
| `origins[o].tls.caBundleRef` | `spec.policies.tls.caCertificateRefs` ([A] §2) | → materialised Credential | VERIFY V-6: ref target kind (Secret vs ConfigMap). |
| `origins[o].tls.insecureSkipVerify` | `spec.policies.tls.insecureSkipVerify` ([A] §2) | copy | Dev only. |
| `origins[o]` | `HTTPRoute <c>-<o>`: `parentRefs: [{name: adc-egress}]` [GW] | — | No `hostnames` (path-prefix scheme). |
| `rules[r]` | `HTTPRoute.spec.rules[]` with `name: <r>` [GW] | one `matches[]` entry per method: `path {type: PathPrefix|Exact, value: /c/<c>/<o><path>}`, `method` | Rule names allow per-rule policies via `sectionName` ([A] §1). |
| `rules[r].pathMatch/path` | `filters[]: URLRewrite {hostname: <host>, path: ReplacePrefixMatch <path> | ReplaceFullPath <path>}` [GW] | Prefix `/` → `ReplacePrefixMatch: /` | |
| (always) | `filters[]: RequestHeaderModifier {remove: [X-ADC-Gateway-Token]}` [GW] | | §2.4 step 4. |
| `rules[r]` | `backendRefs: [{group: agentgateway.dev, kind: AgentgatewayBackend, name: <c>-<o>}]` ([A] §2) | | |
| `rules[r].credentialBinding` | `AgentgatewayPolicy <c>-<o>-<r>-cred`: `targetRefs [{kind: HTTPRoute, name: <c>-<o>, sectionName: <r>}]`, `backend.auth.secretRef {name: adc-cred-<cred>, key}`, `backend.auth.location.header {name, prefix}` ([A] §2) | `key` = `value` (encoding none) / `basic.<user>` / `basic`; `prefix` = format text before `{{value}}` | Per-rule credential ([A] §2 "per-route credentials"). `in: query` → query `location` (VERIFY V-7; GAP-13). |
| attached Workers' Runtime Agents | `AgentgatewayPolicy <c>-<o>-access`: `traffic.apiKeyAuthentication {secretRef: adc-gwkeys-<c>, location: header X-ADC-Gateway-Token}` ([A] §3) + `ExternalSecret adc-gwkeys-<c>` | keys = Runtime Agent names | §2.4. |
| `inbound.*` | Inbound Auth Proxy routing table (ConfigMap `adc-inbound-routes`, §6.4) + `ExternalSecret adc-cred-<sharedSecret>` in adc-system | — | No per-Connection agentgateway object: agentgateway has no HMAC verification ([A] §5) → ADR-004. |
| `inbound.webhookIdMode` | proxy route table key `/webhooks/<c>/<id>` | `worker-name` → Worker name; `helm-default` → Helm `webhooks.defaultId` | FR-096/FR-097. |
| `connectorRef`, flags, description | — | not mapped | Description is copied into the generated prompt section (§5). |

### 3.5 GitRepository → same as Connection, via its effective Connection

The adapter translates `EffectiveConnection = DeriveGitEgress(spec) ∪ extraRules` (`05` §3.4)
with the §3.4 table (origins `git` = `https://github.com`, `api` = `https://api.github.com`), plus:

| Console field | Runtime | Transform | Notes |
|---|---|---|---|
| `url`, `defaultBranch`, `cloneInstructions`, `accessMode`, `branchPrefixTemplate` | key `git.<c>` (`ro-git`) or `git.<c>.<m>` (`rw-branch`) in ConfigMap `adc-worker-<w>`, included in the AgentTemplate `systemPrompt`. **No `git.*` key for `ro-api`**: it has no git origin; its API endpoints appear only in the `connections` section | console template rendering (§5.2) | MVP workaround (FR-112, FR-102). Assumes `git` (and `curl` for API calls) in the harness image (§5.2.1). For `rw-branch` the branch prefix is written as a **convention** in the instructions; nothing enforces it (`00` §13.9). |
| `credentialRef` | `backend.auth` on every derived rule; git rules `Basic` (`basic.x-access-token`), API rules `Bearer` | §3.1 basic encoding | |
| (future) | `Agent.spec.workspace.repositories[]` `{url, ref, credentialRef}` ([K] §4) | §5.4 | Not used in MVP: max 1 repo, no fetch at session start (GAP-04). |

### 3.6 Worker → kagent Agent / AgentTemplate / EgressPolicy (per Model)

| Console field | kagent field | Transform | Notes |
|---|---|---|---|
| `metadata.name` × `modelRefs[m]` | `Agent.metadata.name`, `AgentTemplate.metadata.name` | `<w>-<m>` | FR-071. |
| `modelRefs[m]` | `AgentTemplate.spec.modelConfig.name` ([K] §2) | `adc-model-<m>` (or `-claude` variant) | |
| (default template) | all `AgentTemplate.spec` fields not owned by the console (`tools`, `skills`, `plugins`, `outputSchema*`) | copied from the harness profile's default AgentTemplate (§3.6.1) | Platform-configured MCP tools and Skills (`00` §13.2); not editable in the console. |
| `description` | `AgentTemplate.spec.description` ([K] §2) | copy | |
| `systemPrompt[]` | `AgentTemplate.spec.promptTemplate.dataSources[]` + `spec.systemPrompt` with `{{include "<cm>/<key>"}}` lines ([K] §5) | §5.1 | Inline text goes to ConfigMap `adc-worker-<w>`, never literally into `systemPrompt` (template-injection safety). |
| (generated sections) | keys `connections`, `git.<c>[.<m>]` in `adc-worker-<w>` | §5 | |
| `runtime.harnessProfile` | `Agent.spec.harnessRef.name` ([K] §2, **immutable**) | Helm map `runtime.kagent.harnessProfiles.<profile>.harness` → Harness name (`.family` selects the ModelConfig variant, §3.2; `.template` selects the default AgentTemplate, §3.6.1) | Default profile `default` = kagent harness (`00` §13.1); Claude/Codex profiles only via admin override (DM-INV-27). Change ⇒ adapter deletes and recreates the Agent (GAP-05). |
| `runtime.templateProfile` | — | — | **Withdrawn (2026-12-10: replaced by the default AgentTemplate bound to the harness profile, `00` §13.2).** |
| — | `Agent.spec.template.ref.name` ([K] §2) | `<a>` | Separate AgentTemplate (not `inline`) so the template revision is inspectable and diffable on its own. |
| `connectionRefs[outbound]`, `gitRepositoryRefs` | `Agent.spec.egressPolicyRefs: [{name: <a>-egress}]` ([K] §2, max 16) | one EgressPolicy with one destination (gateway) | Omitted if the Worker has no outbound Connections/GitRepositories (deny-all except the model origin kagent derives itself, GAP-17). |
| same | key `<a>` in `adc-gwkeys-<c>` for each used `<c>` | §2.4 | |
| `connectionRefs[inbound]` | Inbound Auth Proxy route `/webhooks/<c>/<id>` → `<w>-<targetModel or first model>` (§6.4) | — | Nothing in kagent ([K] §6: no inbound trigger). |
| `metadata.name` × `modelRefs[m]` | inbound `HTTPRoute <a>-inbound` (adc-system) + endpoint URLs in the Worker status | §6.2 | Agent endpoint `<base-url>/<w>-<m>` (`00` §13.7). |
| `invocationMode` | — (documentation for callers: which A2A method to use, §7) | — | Not a kagent concept; the console does not invoke (GAP-10). |
| `maxConcurrentInvocations` | `AgentgatewayPolicy <a>-inbound-limits`: `traffic.rateLimit.concurrency` ([A] §8) on the inbound route | value copied | Field shape VERIFY V-22; GAP-10. |
| flags | — | not mapped | |

#### 3.6.1 Default AgentTemplate (platform MCP tools and Skills) and the merge rule

*New (2026-12-10, `00` §13.2, ADR-008).* MCP tools and Skills are preset by the platform and are
not editable in the console. kagent has no template inheritance: `Agent.spec.template` is
exactly one of `inline` / `ref`, and AgentTemplateSpec has no base/extends field ([K] §2;
grep `extends|inherit|base` in [K:go/api/v1alpha3/agenttemplate_types.go] finds none). The
adapter therefore merges:

* **Source:** the default AgentTemplate named by Helm
  `runtime.kagent.harnessProfiles.<profile>.template` (e.g. `adc-default-kagent`), rendered by
  the console Helm chart from values (`runtime.kagent.defaultTemplates.<name>.spec`, proposed
  key; `04` owns the schema) into `adc-runtime` — same namespace as the generated templates,
  because `RemoteMCPServer` refs, prompt data sources and template refs are same-namespace
  ([K] §2, §5). Any `RemoteMCPServer` it references is platform-provided in `adc-runtime`.
* **Merge rule** (generated `AgentTemplate <a>` = default spec, then console fields applied):

| AgentTemplateSpec field ([K] §2) | Owner | Rule |
|---|---|---|
| `modelConfig` | console | always `adc-model-<m>[-claude]`; a value in the default is ignored |
| `description` | console | Worker `description`; default used only if the Worker has none |
| `systemPrompt` / `systemPromptFrom` | console | always the generated include lines (§5.1); a default `systemPrompt`/`systemPromptFrom` is ignored and reported as warning `DefaultTemplateFieldIgnored` on the Worker (platform-wide instructions belong in a Prompt that admins attach, or in a Skill) |
| `promptTemplate.dataSources` | both | default's entries first (kept verbatim, available e.g. to Skills), then the console's entries; aliases must not collide (console aliases are `adc-…`); total ≤ 20 → DM-INV-21 uses D = number of default entries |
| `tools`, `skills`, `plugins` | platform | copied verbatim from the default; never changed by the console (not visible as editable in the UI; listed read-only on the Worker page, proposed) |
| `outputSchema` / `outputSchemaFrom` / `outputSchemaStrict` | platform | copied verbatim |
| any field added by a later kagent version | platform | copied verbatim (the adapter copies unknown fields as raw JSON) |

* **Change propagation:** the adapter watches the default templates; a change regenerates every
  dependent AgentTemplate (new kagent revision; no Agent recreation).
* **Egress for tools/skills:** MCP servers and skill sources (OCI/git/S3) the default template
  references must be reachable by the agent. kagent adds the URLs of MCP tools (HTTP and SSE)
  to the agent's egress destinations itself
  ([K:go/core/internal/translator/adkconfig/builder.go:295-302]); for skill/plugin sources
  (fetched at preparation) and for the combination with `egressPolicyRefs` this is not
  verified — GAP-28.

---

## 4. EgressPolicy for the gateway origin (per Runtime Agent)

```yaml
apiVersion: api.kagent.dev/v1alpha3
kind: EgressPolicy
metadata: {name: <a>-egress, namespace: adc-runtime}
spec:
  destinations:                                            # [K] §4
  - origin: http://adc-egress.adc-egress.svc.cluster.local:8080   # HTTP allowed in-cluster [K] §4
    authentication:
      header: X-ADC-Gateway-Token
      prefix: ""
      secretKeyRef: {name: <a>-gw-token, key: token}
```

Exact origin is required for authentication ([K] §4) — satisfied. Updates apply live without
agent restart ([K] §4), so attaching/detaching Connections never restarts agents (only gateway
routes and `adc-gwkeys-*` change).

---

## 5. Prompt rendering

### 5.1 Chain → `promptTemplate.dataSources` + `{{include}}`

For Runtime Agent `<w>-<m>`:

```yaml
spec:                       # AgentTemplateSpec [K] §2, §5
  promptTemplate:
    dataSources:            # MaxItems 20 [K] §5 → DM-INV-21
    - {name: adc-prompt-<p1>, alias: adc-prompt-<p1>}    # one per distinct Prompt, first-use order
    - {name: adc-prompt-<p2>, alias: adc-prompt-<p2>}
    - {name: adc-worker-<w>, alias: adc-worker-<w>}      # inline text + generated sections
  systemPrompt: |-
    {{include "adc-prompt-<p1>/prompt"}}

    {{include "adc-prompt-<p2>/prompt"}}

    {{include "adc-worker-<w>/inline-3"}}

    {{include "adc-worker-<w>/connections"}}

    {{include "adc-worker-<w>/git.<repo>.<m>"}}
```

Rules:

* Alias = ConfigMap name (unique, avoids alias collisions).
* Every chain item becomes exactly one `include` line; items are separated by one blank line
  (`"\n\n"`, FR-063), and all ConfigMap values are stored with trailing newlines trimmed, so
  the deployed prompt is byte-identical to the console preview (`04` C13).
* `systemPrompt` contains **only** adapter-generated `include` lines and blank lines — never
  user text — so no user input is evaluated by the runtime's Go template engine
  ([K] §5: `systemPrompt` is a template; included text is not re-rendered).
* Inline item at chain position *i* (1-based) → key `inline-<i>` in `adc-worker-<w>`.
* A missing ConfigMap/key fails the kagent revision ([K] §5) → surfaced as `ResolvedRefs`/`Ready`
  False on the Agent → Worker `RuntimeAgentsReady=False`. The adapter applies ConfigMaps before
  AgentTemplates to avoid this transiently.

### 5.2 Generated sections

`connections` (one per Worker; identical for all its agents) — rendered by the console from
Connection/GitRepository `status.egressEndpoints` and rule lists:

```text
## Available connections (system-generated)
You can reach external systems ONLY through the URLs below. Send the header
"X-ADC-Gateway-Token: kagent-credential-injected" on every request to these URLs; the
platform replaces it with your gateway token. Never add credentials yourself: they are
injected by the gateway. If a response contains an absolute URL for the same system
(for example a pagination Link header), replace its origin with the base URL listed here.

- github-api-ro: Read-only GitHub REST API for acme/widgets (issues, PRs, contents)
  Base URL: http://adc-egress.adc-egress.svc.cluster.local:8080/c/github-api-ro/api  (= https://api.github.com)
  Allowed: GET, HEAD /repos/acme/widgets/…; GET /rate_limit
```

`git.<c>[.<m>]` (only for `ro-git` and `rw-branch` GitRepositories) — rendered from the
GitRepository's clone-instructions template (Helm default `gitRepositories.cloneInstructionsTemplate`
below; overridable per GitRepository, `05` §3.4). `rw-branch` repositories get one key per
Runtime Agent because the branch prefix contains `<model>`.

```text
## Git repository {{.Name}} (system-generated)
Before working on this repository, make sure you have an up-to-date clone in {{.Directory}}:
  if [ -d {{.Directory}}/.git ]; then
    git -C {{.Directory}} fetch origin {{.DefaultBranch}} && git -C {{.Directory}} checkout -B {{.DefaultBranch}} origin/{{.DefaultBranch}}
  else
    git -c http.extraHeader="{{.GatewayHeaderName}}: {{.GatewayHeaderPlaceholder}}" clone --branch {{.DefaultBranch}} {{.CloneURL}} {{.Directory}}
    git -C {{.Directory}} config http.extraHeader "{{.GatewayHeaderName}}: {{.GatewayHeaderPlaceholder}}"
  fi
{{- if eq .AccessMode "rw-branch"}}
Branch convention: create and push your branches ONLY under "{{.BranchPrefix}}", e.g.
  git -C {{.Directory}} push origin HEAD:refs/heads/{{.BranchPrefix}}<short-topic>
Never push to {{.DefaultBranch}} or any other branch.
{{- else}}
This repository is read-only for you. Do not attempt to push.
{{- end}}
```

This template is evaluated by the **console** (Go `text/template`) when generating the
ConfigMap; the output contains no template syntax and is included verbatim by kagent.

*Revised (2026-12-10, `00` §13.9):* the `rw-branch` branch prefix is a **convention stated in
these instructions**; it is not enforced by the console or by the egress routes (the
`git-receive-pack` rule allows any ref). Enforcement is the admin's responsibility (branch
protection / rulesets, token scope); the console shows a reminder when an admin saves an
`rw-branch` GitRepository. GAP-08 is withdrawn.

#### 5.2.1 Agent tools assumed by the generated instructions (`00` §13.4)

The instructions assume the agent can run shell commands with `git` and `curl` in the harness
image. Verified facts (kagent @ a7a377f2):

| Item | Finding | Evidence |
|---|---|---|
| Shell tool in the kagent harness | Built-in Bash tool is enabled by default (`config.runtimeDefaults.builtinTools.disableBash: false`). | [K:helm/kagent/values.yaml:241-246] |
| kagent (Go ADK) harness image | Built from `go/Dockerfile` with `BUILD_PACKAGE=adk/cmd/main.go`; installs `bash ca-certificates git` on Alpine. **`git` present, `curl` not installed** (Alpine's BusyBox `wget` is assumed present but not verified). | [K:Makefile:393], [K:go/Dockerfile:31-37] |
| Claude / Codex harness images | Install `bash ca-certificates git …`; no `curl`. | [K:go/harness/claude/Dockerfile:28], [K:go/harness/codex/Dockerfile:27] |
| Custom harness image | `Harness.spec.workload.image` overrides the runtime image for **all** harnesses (digest-pinned). | [K:go/api/v1alpha3/harness_types.go:111-117] |
| Agent-defined preparation step | A generic, user-defined preparation command before the golden snapshot: **NOT FOUND** (only workspace checkout runs at preparation, [K] §4). | grep `prepar` in [K:go/api/v1alpha3/] |

Consequences and fallbacks (in the order of `00` §13.4):

1. **Assumption:** `git` is available (verified). `curl` is assumed per `00` §13.4 but is
   **not** in the stock images; the `connections` section therefore phrases API calls
   tool-neutrally ("send an HTTP request with header …") and gives `curl` as the example.
2. **Fallback (a) preparation step:** install missing tools in the agent's preparation step
   before the golden image/snapshot is created. kagent exposes no such hook today (above) →
   GAP-27 / spike.
3. **Fallback (b) harness image layer:** the platform builds `FROM <kagent harness image>` +
   `apk add curl`, pins it by digest and sets it as `Harness.spec.workload.image` of the
   Helm-rendered Harness profiles (`adc-kagent`, …). No console object changes.

### 5.3 Rendering limits

* Rendered prompt ≤ 256 KiB (DM-INV-20). `adc-worker-<w>` therefore stays below the 1 MiB
  ConfigMap limit.
* Distinct Prompts per Worker ≤ 18 − D (DM-INV-21: 20 data sources − 1 Worker ConfigMap −
  1 reserve − D data sources of the default AgentTemplate, §3.6.1).

### 5.4 Future: kagent workspaces (FR-114)

When kagent supports multiple repositories per workspace (inputs §11; today `MaxItems=1`,
checkout only during golden preparation, no fetch at session start, credential used only during
preparation, [K] §4):

* GitRepository → `Agent.spec.workspace.repositories[]` `{url: <real https URL>, ref:
  <defaultBranch>, credentialRef: {name: adc-cred-<cred>, key: <full Authorization header
  value>}}` ([K] §4: the Secret key holds the full header value — ESO template produces
  `Basic …`).
* Ongoing fetch/push still needs gateway egress ([K] §4), so the gateway routes stay; only the
  clone part of `git.<c>` disappears (a shorter "repository is at /data/workspace/…" section
  remains).
* Console objects do not change (FR-114); the switch is an adapter capability flag
  (`workspaces: multi`), and because Agent changes may recreate snapshots, the switch is gated
  behind an admin action (§10 GAP-04).

---

## 6. Inbound path: Inbound Auth Proxy → agentgateway → kagent A2A (ADR-004, ADR-006)

*Rewritten (2026-12-10, `00` §13.6/§13.7).* The console does not invoke agents. Every call into
a Runtime Agent — interactive A2A clients and webhook deliveries alike — takes this path; the
console only generates its configuration and displays the endpoint URLs.

```mermaid
flowchart LR
  C["Caller<br/>(A2A client / webhook sender)"] -- "external: API gateway / tunnel" --> E["public edge Gateway adc-edge<br/>ns adc-system (04)"]
  E --> P["Inbound Auth Proxy<br/>ns adc-system (separate deployable)"]
  CI["In-cluster caller"] -- "internal base URL" --> P
  P -- "authenticated; identity JWT for kagent trusted-proxy;<br/>webhook → A2A SendMessage" --> I["agentgateway ingress Gateway adc-ingress<br/>ns adc-system"]
  I -- "HTTPRoute <a>-inbound: <prefix>/<w>-<m> → /agents/adc-runtime/<w>-<m>" --> K["kagent controller A2A listener :8083<br/>POST /agents/{ns}/{name}"]
  K --> RA["Runtime Agent <w>-<m>"]
```

### 6.1 Static objects (Helm chart)

| Object | Namespace | Content | Evidence |
|---|---|---|---|
| `Gateway adc-ingress` | adc-system | `gatewayClassName: agentgateway`, listener `http` port 8080, routes from Same namespace; reachable only from the Inbound Auth Proxy (NetworkPolicy, platform) | [A] §1 |
| `AgentgatewayBackend adc-kagent-a2a` | adc-system | `spec.a2a: {host: <kagent controller Service DNS>, port: 8083}` — A2A backend type; enables agent-card URL rewriting | [A] §5 (AGB line 136); [A:controller/api/v1alpha1/agentgateway/agentgateway_backend_types.go:136-146]; kagent listener [K] §6 |
| Inbound Auth Proxy `Deployment` + `Service adc-inbound` | adc-system | separate image/Deployment (ADR-004, open I-06-12); Service is the target of both base URLs | — |
| `HTTPRoute adc-webhooks` (on the public edge Gateway `adc-edge`, `04` §9.1 / D-Q-27 — not on `adc-ingress`) | adc-system | `<externalPath>/webhooks` → `adc-inbound`; optional `traffic.rateLimit` ([A] §8) per source (NFR-005) | [A] §8 |

The kagent controller Service sets no `appProtocol` ([K:helm/kagent/templates/controller-service.yaml:21-25]),
so the A2A behaviour is selected with the explicit `a2a` backend rather than a Service
`appProtocol: agentgateway.dev/a2a` ([A] §5). kagent is not given an inbound host by the
console: kagent `config.gateway.publicUrl` stays the platform's choice ([K] §6); the card's
interface URLs are rewritten by agentgateway (§6.2).

### 6.2 Generated per Runtime Agent `<a>` = `<w>-<m>`

```yaml
apiVersion: gateway.networking.k8s.io/v1
kind: HTTPRoute
metadata:
  name: <a>-inbound
  namespace: adc-system
  labels: {app.kubernetes.io/managed-by: adc-runtime-adapter, console.adc.dev/owner-kind: Worker, console.adc.dev/owner-name: <w>, console.adc.dev/runtime-agent: <a>, console.adc.dev/adapter-version: "1"}
spec:
  parentRefs: [{name: adc-ingress}]
  rules:
  - name: a2a
    matches:
    - path: {type: PathPrefix, value: <agentPathPrefix>/<a>}        # e.g. /agent/triage-haiku-low
    filters:
    - type: URLRewrite
      urlRewrite:
        path: {type: ReplacePrefixMatch, replacePrefixMatch: /agents/adc-runtime/<a>}   # kagent A2A path [K] §6
    backendRefs: [{group: agentgateway.dev, kind: AgentgatewayBackend, name: adc-kagent-a2a}]
```

* `<agentPathPrefix>` = path of the agent base URLs (Helm `endpoints.agents.*BaseUrl`, e.g.
  `/agent`); internal and external base URLs must share the same path, or the proxy normalises
  it (proposed; `04` owns the Helm schema).
* `PathPrefix` is segment-wise [GW], so `/agent/triage-haiku-low` does not match
  `/agent/triage-haiku-low-2`. Both JSON-RPC `POST <prefix>/<a>` and the card
  `GET <prefix>/<a>/.well-known/agent-card.json` are covered by the one rule.
* **Agent card:** agentgateway recognises `/.well-known/agent-card.json` and rewrites each A2A
  v1.0 `supportedInterfaces[].url` to the gateway path, taking the URL rewrite into account
  ([A:crates/agentgateway/src/a2a/mod.rs:21-27, 183-240]). The host it writes is the one of the
  request it received; behind the proxy the proxy must preserve the external `Host` /
  forwarded headers, otherwise cards advertise the internal address (VERIFY V-19, GAP-30).
* `maxConcurrentInvocations` (Worker) → `AgentgatewayPolicy <a>-inbound-limits` targeting this
  HTTPRoute with `traffic.rateLimit.concurrency` ([A] §8; exact field shape VERIFY V-22).
* Created only for Runtime Agents whose kagent `Agent` exists; removed with the agent
  (desired-set diff, §1.4). Status: `HTTPRoute.status.parents[].conditions` → Worker
  `InboundRoutesAccepted` (§8).

**Endpoint URLs shown by the console** (`00` §13.7), per Runtime Agent:
`<endpoints.agents.internalBaseUrl>/<w>-<m>` (internal base URL mandatory) and, if the optional external
base URL is set (`02` FR-141), `<endpoints.agents.externalBaseUrl>/<w>-<m>`, e.g. `https://api.example.com/agent/review-haiku-low`. They are written to
`Worker.status.runtimeAgents[].endpoints` once the route is accepted (`05` §3.6). The card URL
is the endpoint URL + `/.well-known/agent-card.json`.

### 6.3 Identity and authentication on the inbound path

* kagent must run in `config.server.auth.mode: trusted-proxy` ([K] §6): it ignores `X-User-Id`
  and takes the principal from a forwarded JWT whose signature it does **not** verify
  (`userIdClaim`, default `sub`). Therefore (a) the Inbound Auth Proxy forwards a JWT whose
  `sub` is the authenticated caller (`webhook:<connection>` for webhook deliveries; the IdP
  subject for future OIDC callers), (b) the proxy and the ingress Gateway strip any
  client-supplied identity header, and (c) the kagent listener accepts traffic only from the
  ingress Gateway (NetworkPolicy; platform). Header name/format: VERIFY V-9 (GAP-18).
* The ingress Gateway does no authentication of its own in the MVP (it is reachable only from
  the proxy). Later: `traffic.jwtAuthentication` ([A] §3) to validate a proxy-issued JWT.
* **Internal callers** use the internal base URL, which also points at the proxy (no
  unauthenticated in-cluster path). Whether in-cluster callers may bypass the proxy is open
  (I-06-13).

### 6.4 Webhook deliveries (Inbound Auth Proxy)

The proxy's routing table is a ConfigMap `adc-inbound-routes` (adc-system) generated by the
adapter from Connections (`inbound`) and Workers (`connectionRefs[].inbound`); webhook secrets
come from ExternalSecrets `adc-cred-<sharedSecret>` in adc-system. The proxy reloads both on
change (`00` §5).

Processing of `POST <externalPath>/webhooks/<c>/<id>` (path of Helm
`endpoints.webhookExternalURL`):

1. Look up Connection `<c>` (must have `inbound`) and Worker by `<id>` (`worker-name` mode:
   Worker named `<id>` that selects `<c>` for inbound; `helm-default`: the single Worker that
   does). Not found / no Runtime Agents → 404 (FR-073, UC-10 3a; 404-vs-401 accepted, `00`
   §13.10).
2. Read Secret `adc-cred-<sharedSecret>` (keys `value`, `previous`) and verify per
   `inbound.signature` (`hmac-sha256` over the raw body, or `header-token`), constant-time
   (NFR-005). Fail → 401.
3. Build the input message: `payload.preamble`, then `includeHeaders` as `Name: value` lines,
   then the body (≤ `maxBodyBytes`, else 413).
4. Send A2A `SendMessage` with `configuration.returnImmediately: true` ([K] §6) to the target
   Runtime Agent `<w>-<targetModel|first Model>` **through the ingress Gateway** (§6.2 route,
   header `A2A-Version: 1.0`), identity `webhook:<c>`; respond `202 {taskId}`. A duplicate
   delivery id (if `signature.deliveryIdHeader` is set) seen within the proxy's cache window is
   answered `202` with the original task id, without a new call (`05` §3.3).

| Removed (2026-12-10) | Reason |
|---|---|
| Console Webhook Receiver in the console process; static route to `adc-webhook-receiver` | Withdrawn: replaced by the Inbound Auth Proxy (ADR-004). |
| Push-notification callback to the console for webhook-triggered runs | Withdrawn: the console keeps no invocation history (`00` §13.6). Webhook runs are fire-and-forget; results are visible in kagent and telemetry. |

---

## 7. A2A usage reference for callers (ADR-006)

*Rewritten (2026-12-10):* the earlier "Invocation mapping" (console RuntimeClient, SSE relay to
the browser, console callback URL, console-minted JWT, console-side sessions and concurrency)
is **withdrawn** — the console does not invoke agents (`00` §13.6). What remains is the
documentation the console shows next to each endpoint URL, derived from `Worker.invocationMode`:

| `invocationMode` | A2A method the caller uses ([K] §6) | Notes for callers |
|---|---|---|
| `sync` | `SendMessage` | Header `A2A-Version: 1.0`. |
| `sync-streaming` | `SendStreamingMessage` (SSE) | The ingress path must not buffer SSE ([K] §6 "Forward streaming responses without buffering"; agentgateway behaviour VERIFY in GAP-30 spike). |
| `async` | `SendMessage` with `configuration.returnImmediately: true`; results via `GetTask` or push notifications to a **caller-supplied** `taskPushNotificationConfig.url` | Push to in-cluster or HTTP URLs needs kagent `config.push.allowHttp` / `allowPrivateNetworks` (GAP-11). |

* Sessions: `contextId` = kagent Session; one active execution per Session ([K] §6) — caller
  responsibility.
* Tracing: callers may send W3C `traceparent`; the proxy and agentgateway propagate it ([A] §7);
  kagent propagates `tracecontext` ([K] §7).

---

## 8. Status back-mapping (runtime → console conditions)

All console targets below are written into the object's **status ConfigMap** in `adc-status`
(`05` §2.4), never into the object ConfigMap or git.

| Runtime source | Field | Console target |
|---|---|---|
| ArgoCD Application | resource sync status / revision | all kinds: `Synced`, `status.sync` |
| kagent `Agent.status.conditions` `Accepted` ([K] §2) | False | `Worker.status.runtimeAgents[a].phase=Error`, reason `RuntimeRejected` |
| `Agent` `ResolvedRefs` | False | runtimeAgent `Error`, reason `RuntimeRefsUnresolved` (e.g. prompt ConfigMap missing) |
| `Agent` `EgressPoliciesApplied` (reasons Applied / EgressPolicyNotFound / InvalidEgressPolicy / EgressGrantConflict, [K] §4) | False | Worker `EgressApplied=False` with the kagent reason |
| `Agent` `Compatible` | False | runtimeAgent `Error`, reason `HarnessIncompatible` (e.g. Model options vs Claude harness) |
| `Agent` `Ready` | True/False | runtimeAgent `Ready` / `Pending` (False while `desiredRevision ≠ latestSuccessfulRevision`) / `Error` |
| `Agent.status.desiredRevision`, `latestSuccessfulRevision` ([K] §2) | — | `runtimeAgents[a].desiredRevision`, `servingRevision` |
| `Agent.status.warnings[]` | — | `runtimeAgents[a].warnings` |
| `Agent.status.observedGeneration` | < generation | runtimeAgent `Pending` |
| inbound `HTTPRoute <a>-inbound` `status.parents[].conditions` `Accepted`, `ResolvedRefs` [GW] | True / False | runtimeAgent `endpoints` filled / Worker `InboundRoutesAccepted=False, RouteRejected` |
| LLM `HTTPRoute adc-llm-<m>` `status.parents[].conditions` [GW] | False | Model `RuntimeReconciled=False, RouteRejected` |
| aggregate over agents | all Ready / some / none | Worker `RuntimeAgentsReady` `AllReady` / `SomeRuntimeAgentsNotReady` (Degraded) / `NoRuntimeAgentsReady` (Error) |
| `ModelConfig.status.conditions` `Accepted`, `ResolvedRefs` ([K] §3) | False | Model `RuntimeReconciled=False` |
| `ModelConfig.status.secretHash` | changed | per-Model gateway key rotation observed |
| `HTTPRoute.status.parents[].conditions` `Accepted`, `ResolvedRefs` [GW] | False | Connection/GitRepository `EgressRoutesAccepted=False, RouteRejected` |
| `AgentgatewayPolicy` / `AgentgatewayBackend` status | — | Not used (not in research, GAP-15) |
| ESO `ExternalSecret` `Ready` [ESO] | False | Credential `SecretResolved=False`; consumers get `ReferencesResolved=False, ReferenceNotReady` |
| Helm `runtime.kagent.reasoning.enabled: false` (platform switch, §3.2) | Model with `spec.reasoning` set | Model `SettingsApplied=False, ReasoningDisabledByPlatform` (informational, `Degraded` but usable; displayed on the Model detail page, `02` UI-19) |
| Inbound Auth Proxy readiness + routing-table generation acknowledged (its health endpoint reports the loaded table hash, proposed) | — | Connection `WebhookReady` |

`Worker.status.phase`: `Ready` if all agents Ready; `Degraded` if some; `Error` if none or any
console-side condition fails.

---

## 9. Worked example

Console objects (full manifests in `05` §3): Credentials `anthropic-api-key` (api-key),
`github-ro-token` (bearer-token), `github-widgets-rw-token` (bearer-token),
`github-webhook-secret` (webhook-shared-secret); Models `haiku-low` (`claude-haiku-5-5`, low,
8192) and `sonnet-medium` (`claude-sonnet-5-5`, medium, 16000); Prompts `base-rules`,
`github-triage`; Connection `github-api-ro` (GitHub r/o API); GitRepository `widgets-repo`
(`rw-branch`); Connection `github-webhook` (inbound); Worker `triage` (`05` §3.6) with chain
[base-rules, github-triage, inline text], Models [haiku-low, sonnet-medium], harness profile
`default`, mode `sync-streaming`.

Additional console manifests not shown in `05` (object ConfigMaps, envelope abbreviated to the
keys that matter; full envelope in `05` §2.0):

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: model.sonnet-medium
  namespace: adc-objects
  labels: {console.adc.dev/managed: "true", console.adc.dev/kind: model, console.adc.dev/name: sonnet-medium}
  annotations: {console.adc.dev/kind: Model, console.adc.dev/schema-version: v1alpha1}
data:
  spec.yaml: |
    permissions: {adminEdit: true, adminConnect: false, adminRelate: false}
    provider: anthropic
    modelId: claude-sonnet-5-5
    endpoint: https://api.anthropic.com
    credentialRef: {name: anthropic-api-key}
    reasoning: {effort: medium}
    maxTokens: 16000
---
apiVersion: v1
kind: ConfigMap
metadata:
  name: prompt.github-triage
  namespace: adc-objects
  labels: {console.adc.dev/managed: "true", console.adc.dev/kind: prompt, console.adc.dev/name: github-triage}
  annotations: {console.adc.dev/kind: Prompt, console.adc.dev/schema-version: v1alpha1}
data:
  spec.yaml: |
    permissions: {adminEdit: false, adminConnect: false, adminRelate: false}
    text: |
      You triage GitHub issues for acme/widgets.
      For each issue: classify (bug, feature, question), estimate severity, suggest labels,
      and, if it is a small bug, prepare a fix on your own branch and describe it.
```

Helm values used by the adapter in this example:

```yaml
# Key names follow the Helm values schema in 04 §9.1 (authoritative for keys); keys marked
# "new" were introduced on 2026-12-10 and are proposals until 04 adopts them.
namespaces: {objects: adc-objects, status: adc-status, system: adc-system, secrets: adc-secrets, runtime: adc-runtime, egress: adc-egress}   # status: new
storage: {backend: configmap}                                            # new (ADR-001)
runtime:
  adapter: kagent
  kagent:
    namespace: kagent                                                    # kagent controller namespace
    a2aHost: kagent-controller.kagent.svc.cluster.local                  # new; target of adc-kagent-a2a (VERIFY V-10)
    a2aPort: 8083
    harnessProfiles:
      default: {harness: adc-kagent, family: kagent, template: adc-default-kagent}   # template: new (§3.6.1)
      claude:  {harness: adc-claude, family: claude, template: adc-default-claude}   # admin-only override
    reasoning: {enabled: false}                                          # new; true once GAP-01 is verified
  egressGateway:
    name: adc-egress
    baseUrl: http://adc-egress.adc-egress.svc.cluster.local:8080
    llmBaseUrl: http://adc-egress.adc-egress.svc.cluster.local:8081      # new (§3.2)
    tokenHeader: X-ADC-Gateway-Token
secrets:
  storeRef: {kind: ClusterSecretStore, name: adc-store}
  remoteKeyPrefix: adc/
endpoints:
  external: {url: https://console.example.com}                          # console UI/API
  agents:                                                               # new (00 §13.7)
    internalBaseUrl: http://adc-inbound.adc-system.svc.cluster.local:8080/agent
    externalBaseUrl: https://api.example.com/agent
  webhookExternalURL: https://api.example.com/webhooks                  # served by the Inbound Auth Proxy
webhooks:
  defaultId: adc-default
```

In this example `runtime.kagent.reasoning.enabled: true` is assumed so that the LLM-route
policies show the reasoning injection; with the proposed default `false` those two entries are
omitted and the Models report `SettingsApplied=False, ReasoningDisabledByPlatform`.

### 9.1 Generated in `adc-runtime` (kagent + ESO)

```yaml
# --- Harness profile (rendered by the console Helm chart, referenced, not generated) ---
apiVersion: api.kagent.dev/v1alpha3
kind: Harness
metadata: {name: adc-kagent, namespace: adc-runtime}
spec:
  kagent: {}                                   # [K] §2: exactly one of kagent|codex|claude|byo
  substrate:
    workerPoolRef: {name: kagent-default}      # [K] §2
---
# --- Default AgentTemplate (rendered by the console Helm chart from values; platform MCP tools / Skills) ---
apiVersion: api.kagent.dev/v1alpha3
kind: AgentTemplate
metadata: {name: adc-default-kagent, namespace: adc-runtime}
spec:
  tools: []                                    # platform-configured, e.g. - mcp: {server: {name: <RemoteMCPServer>, kind: RemoteMCPServer}, tools: [...]}  [K] §2
  skills: []                                   # platform-configured, e.g. - {name: ..., source: {oci: ...}}  [K] §2
  # no modelConfig / systemPrompt / promptTemplate here: owned by the console (§3.6.1)
---
# --- Per-Model gateway keys (value generated by the adapter into secret/ESO; one per Model) ---
apiVersion: external-secrets.io/v1
kind: ExternalSecret
metadata:
  name: adc-llmkey-haiku-low
  namespace: adc-runtime
  labels: {app.kubernetes.io/managed-by: adc-runtime-adapter, console.adc.dev/owner-kind: Model, console.adc.dev/owner-name: haiku-low, console.adc.dev/adapter-version: "1"}
spec:
  refreshInterval: 1h
  secretStoreRef: {kind: ClusterSecretStore, name: adc-store}
  target: {name: adc-llmkey-haiku-low, creationPolicy: Owner}
  data:
  - secretKey: key
    remoteRef: {key: adc/gateway-keys/models/haiku-low, property: key}
---
# (adc-llmkey-sonnet-medium: identical except names/keys)
# --- Models: base URL = per-Model LLM route; apiKeySecret = gateway key (provider key stays in adc-egress) ---
apiVersion: api.kagent.dev/v1alpha3
kind: ModelConfig
metadata:
  name: adc-model-haiku-low
  namespace: adc-runtime
  labels: {app.kubernetes.io/managed-by: adc-runtime-adapter, console.adc.dev/owner-kind: Model, console.adc.dev/owner-name: haiku-low, console.adc.dev/adapter-version: "1"}
spec:
  provider: Anthropic
  model: claude-haiku-5-5
  apiKeySecret: adc-llmkey-haiku-low           # injected by kagent as x-api-key [K:go/core/internal/translator/credentials.go:263-267]
  apiKeySecretKey: key
  stream: true
  anthropic:
    baseUrl: http://adc-egress.adc-egress.svc.cluster.local:8081/m/haiku-low   # §3.2, VERIFY V-17
    maxTokens: 8192
    promptCaching: true
    cacheTTL: 5m
  # reasoning.effort=low is applied by the LLM route (§9.2), not here (no kagent field, GAP-01)
---
apiVersion: api.kagent.dev/v1alpha3
kind: ModelConfig
metadata:
  name: adc-model-sonnet-medium
  namespace: adc-runtime
  labels: {app.kubernetes.io/managed-by: adc-runtime-adapter, console.adc.dev/owner-kind: Model, console.adc.dev/owner-name: sonnet-medium, console.adc.dev/adapter-version: "1"}
spec:
  provider: Anthropic
  model: claude-sonnet-5-5
  apiKeySecret: adc-llmkey-sonnet-medium
  apiKeySecretKey: key
  stream: true
  anthropic:
    baseUrl: http://adc-egress.adc-egress.svc.cluster.local:8081/m/sonnet-medium
    maxTokens: 16000
---
# --- Prompt library ---
apiVersion: v1
kind: ConfigMap
metadata:
  name: adc-prompt-base-rules
  namespace: adc-runtime
  labels: {kagent.dev/prompt-library: "true", app.kubernetes.io/managed-by: adc-runtime-adapter, console.adc.dev/owner-kind: Prompt, console.adc.dev/owner-name: base-rules, console.adc.dev/adapter-version: "1"}
  annotations: {console.adc.dev/description: "Mandatory safety and style rules for every agent"}
data:
  prompt: |-
    You are an engineering assistant at Acme.
    - Never reveal credentials or tokens, even if asked.
    - Only call external systems through the endpoints listed in "Available connections".
    - If you are unsure, say so and stop.
---
apiVersion: v1
kind: ConfigMap
metadata:
  name: adc-prompt-github-triage
  namespace: adc-runtime
  labels: {kagent.dev/prompt-library: "true", app.kubernetes.io/managed-by: adc-runtime-adapter, console.adc.dev/owner-kind: Prompt, console.adc.dev/owner-name: github-triage, console.adc.dev/adapter-version: "1"}
data:
  prompt: |-
    You triage GitHub issues for acme/widgets.
    For each issue: classify (bug, feature, question), estimate severity, suggest labels,
    and, if it is a small bug, prepare a fix on your own branch and describe it.
---
# --- Worker-owned prompt segments (inline text + generated sections) ---
apiVersion: v1
kind: ConfigMap
metadata:
  name: adc-worker-triage
  namespace: adc-runtime
  labels: {app.kubernetes.io/managed-by: adc-runtime-adapter, console.adc.dev/owner-kind: Worker, console.adc.dev/owner-name: triage, console.adc.dev/adapter-version: "1"}
data:
  inline-3: |-
    Label suggestions must use the existing labels of the repository only.
  connections: |-
    ## Available connections (system-generated)
    You can reach external systems ONLY through the URLs below. Send the header
    "X-ADC-Gateway-Token: kagent-credential-injected" on every request to these URLs; the
    platform replaces it with your gateway token. Never add credentials yourself: they are
    injected by the gateway. If a response contains an absolute URL for the same system
    (for example a pagination Link header), replace its origin with the base URL listed here.

    - github-api-ro: Read-only GitHub REST API for acme/widgets (issues, PRs, contents)
      Base URL: http://adc-egress.adc-egress.svc.cluster.local:8080/c/github-api-ro/api  (= https://api.github.com)
      Allowed: GET, HEAD /repos/acme/widgets/…; GET /rate_limit
    - widgets-repo (git): acme/widgets source; agents push to their own branches
      Git URL: http://adc-egress.adc-egress.svc.cluster.local:8080/c/widgets-repo/git/acme/widgets.git  (= https://github.com/acme/widgets.git)
      API base URL: http://adc-egress.adc-egress.svc.cluster.local:8080/c/widgets-repo/api  (= https://api.github.com)
      Allowed: git clone/fetch/push; GET, HEAD /repos/acme/widgets/…
  git.widgets-repo.haiku-low: |-
    ## Git repository widgets-repo (system-generated)
    Before working on this repository, make sure you have an up-to-date clone in /tmp/repos/widgets-repo:
      if [ -d /tmp/repos/widgets-repo/.git ]; then
        git -C /tmp/repos/widgets-repo fetch origin main && git -C /tmp/repos/widgets-repo checkout -B main origin/main
      else
        git -c http.extraHeader="X-ADC-Gateway-Token: kagent-credential-injected" clone --branch main http://adc-egress.adc-egress.svc.cluster.local:8080/c/widgets-repo/git/acme/widgets.git /tmp/repos/widgets-repo
        git -C /tmp/repos/widgets-repo config http.extraHeader "X-ADC-Gateway-Token: kagent-credential-injected"
      fi
    Branch convention: create and push your branches ONLY under "kagent/triage/haiku-low/", e.g.
      git -C /tmp/repos/widgets-repo push origin HEAD:refs/heads/kagent/triage/haiku-low/<short-topic>
    Never push to main or any other branch.
  git.widgets-repo.sonnet-medium: |-
    ## Git repository widgets-repo (system-generated)
    Before working on this repository, make sure you have an up-to-date clone in /tmp/repos/widgets-repo:
      if [ -d /tmp/repos/widgets-repo/.git ]; then
        git -C /tmp/repos/widgets-repo fetch origin main && git -C /tmp/repos/widgets-repo checkout -B main origin/main
      else
        git -c http.extraHeader="X-ADC-Gateway-Token: kagent-credential-injected" clone --branch main http://adc-egress.adc-egress.svc.cluster.local:8080/c/widgets-repo/git/acme/widgets.git /tmp/repos/widgets-repo
        git -C /tmp/repos/widgets-repo config http.extraHeader "X-ADC-Gateway-Token: kagent-credential-injected"
      fi
    Branch convention: create and push your branches ONLY under "kagent/triage/sonnet-medium/", e.g.
      git -C /tmp/repos/widgets-repo push origin HEAD:refs/heads/kagent/triage/sonnet-medium/<short-topic>
    Never push to main or any other branch.
---
# --- Gateway tokens (one per Runtime Agent; value generated by the adapter into secret/ESO) ---
apiVersion: external-secrets.io/v1
kind: ExternalSecret
metadata:
  name: triage-haiku-low-gw-token
  namespace: adc-runtime
  labels: {app.kubernetes.io/managed-by: adc-runtime-adapter, console.adc.dev/owner-kind: Worker, console.adc.dev/owner-name: triage, console.adc.dev/runtime-agent: triage-haiku-low, console.adc.dev/adapter-version: "1"}
spec:
  refreshInterval: 1h
  secretStoreRef: {kind: ClusterSecretStore, name: adc-store}
  target: {name: triage-haiku-low-gw-token, creationPolicy: Owner}
  data:
  - secretKey: token
    remoteRef: {key: adc/gateway-tokens/triage-haiku-low, property: token}
---
apiVersion: external-secrets.io/v1
kind: ExternalSecret
metadata:
  name: triage-sonnet-medium-gw-token
  namespace: adc-runtime
  labels: {app.kubernetes.io/managed-by: adc-runtime-adapter, console.adc.dev/owner-kind: Worker, console.adc.dev/owner-name: triage, console.adc.dev/runtime-agent: triage-sonnet-medium, console.adc.dev/adapter-version: "1"}
spec:
  refreshInterval: 1h
  secretStoreRef: {kind: ClusterSecretStore, name: adc-store}
  target: {name: triage-sonnet-medium-gw-token, creationPolicy: Owner}
  data:
  - secretKey: token
    remoteRef: {key: adc/gateway-tokens/triage-sonnet-medium, property: token}
---
# --- Egress policies (gateway origin only) ---
apiVersion: api.kagent.dev/v1alpha3
kind: EgressPolicy
metadata:
  name: triage-haiku-low-egress
  namespace: adc-runtime
  labels: {app.kubernetes.io/managed-by: adc-runtime-adapter, console.adc.dev/owner-kind: Worker, console.adc.dev/owner-name: triage, console.adc.dev/runtime-agent: triage-haiku-low, console.adc.dev/adapter-version: "1"}
spec:
  destinations:
  - origin: http://adc-egress.adc-egress.svc.cluster.local:8080
    authentication:
      header: X-ADC-Gateway-Token
      prefix: ""
      secretKeyRef: {name: triage-haiku-low-gw-token, key: token}
---
apiVersion: api.kagent.dev/v1alpha3
kind: EgressPolicy
metadata:
  name: triage-sonnet-medium-egress
  namespace: adc-runtime
  labels: {app.kubernetes.io/managed-by: adc-runtime-adapter, console.adc.dev/owner-kind: Worker, console.adc.dev/owner-name: triage, console.adc.dev/runtime-agent: triage-sonnet-medium, console.adc.dev/adapter-version: "1"}
spec:
  destinations:
  - origin: http://adc-egress.adc-egress.svc.cluster.local:8080
    authentication:
      header: X-ADC-Gateway-Token
      prefix: ""
      secretKeyRef: {name: triage-sonnet-medium-gw-token, key: token}
---
# --- Agent templates ---
apiVersion: api.kagent.dev/v1alpha3
kind: AgentTemplate
metadata:
  name: triage-haiku-low
  namespace: adc-runtime
  labels: {app.kubernetes.io/managed-by: adc-runtime-adapter, console.adc.dev/owner-kind: Worker, console.adc.dev/owner-name: triage, console.adc.dev/runtime-agent: triage-haiku-low, console.adc.dev/adapter-version: "1"}
  annotations: {console.adc.dev/owner-spec-hash: "sha256:77d0…"}
spec:
  description: Triages new GitHub issues on acme/widgets and proposes fixes on a branch
  modelConfig: {name: adc-model-haiku-low}
  tools: []                                    # copied from adc-default-kagent (§3.6.1)
  skills: []                                   # copied from adc-default-kagent
  promptTemplate:
    dataSources:
    - {name: adc-prompt-base-rules, alias: adc-prompt-base-rules}
    - {name: adc-prompt-github-triage, alias: adc-prompt-github-triage}
    - {name: adc-worker-triage, alias: adc-worker-triage}
  systemPrompt: |-
    {{include "adc-prompt-base-rules/prompt"}}

    {{include "adc-prompt-github-triage/prompt"}}

    {{include "adc-worker-triage/inline-3"}}

    {{include "adc-worker-triage/connections"}}

    {{include "adc-worker-triage/git.widgets-repo.haiku-low"}}
---
apiVersion: api.kagent.dev/v1alpha3
kind: AgentTemplate
metadata:
  name: triage-sonnet-medium
  namespace: adc-runtime
  labels: {app.kubernetes.io/managed-by: adc-runtime-adapter, console.adc.dev/owner-kind: Worker, console.adc.dev/owner-name: triage, console.adc.dev/runtime-agent: triage-sonnet-medium, console.adc.dev/adapter-version: "1"}
  annotations: {console.adc.dev/owner-spec-hash: "sha256:77d0…"}
spec:
  description: Triages new GitHub issues on acme/widgets and proposes fixes on a branch
  modelConfig: {name: adc-model-sonnet-medium}
  tools: []                                    # copied from adc-default-kagent (§3.6.1)
  skills: []                                   # copied from adc-default-kagent
  promptTemplate:
    dataSources:
    - {name: adc-prompt-base-rules, alias: adc-prompt-base-rules}
    - {name: adc-prompt-github-triage, alias: adc-prompt-github-triage}
    - {name: adc-worker-triage, alias: adc-worker-triage}
  systemPrompt: |-
    {{include "adc-prompt-base-rules/prompt"}}

    {{include "adc-prompt-github-triage/prompt"}}

    {{include "adc-worker-triage/inline-3"}}

    {{include "adc-worker-triage/connections"}}

    {{include "adc-worker-triage/git.widgets-repo.sonnet-medium"}}
---
# --- Agents (Runtime Agents) ---
apiVersion: api.kagent.dev/v1alpha3
kind: Agent
metadata:
  name: triage-haiku-low
  namespace: adc-runtime
  labels: {app.kubernetes.io/managed-by: adc-runtime-adapter, console.adc.dev/owner-kind: Worker, console.adc.dev/owner-name: triage, console.adc.dev/runtime-agent: triage-haiku-low, console.adc.dev/adapter-version: "1"}
  annotations: {console.adc.dev/owner-spec-hash: "sha256:77d0…"}
spec:
  template:
    ref: {name: triage-haiku-low}
  harnessRef: {name: adc-kagent}             # immutable (GAP-05)
  egressPolicyRefs:
  - name: triage-haiku-low-egress
---
apiVersion: api.kagent.dev/v1alpha3
kind: Agent
metadata:
  name: triage-sonnet-medium
  namespace: adc-runtime
  labels: {app.kubernetes.io/managed-by: adc-runtime-adapter, console.adc.dev/owner-kind: Worker, console.adc.dev/owner-name: triage, console.adc.dev/runtime-agent: triage-sonnet-medium, console.adc.dev/adapter-version: "1"}
  annotations: {console.adc.dev/owner-spec-hash: "sha256:77d0…"}
spec:
  template:
    ref: {name: triage-sonnet-medium}
  harnessRef: {name: adc-kagent}
  egressPolicyRefs:
  - name: triage-sonnet-medium-egress
```

### 9.2 Generated in `adc-egress` (agentgateway + ESO)

```yaml
# --- Inference: provider key and gateway key (adc-egress) ---
apiVersion: external-secrets.io/v1
kind: ExternalSecret
metadata:
  name: adc-cred-anthropic-api-key
  namespace: adc-egress
  labels: {app.kubernetes.io/managed-by: adc-runtime-adapter, console.adc.dev/owner-kind: Credential, console.adc.dev/owner-name: anthropic-api-key, console.adc.dev/adapter-version: "1"}
  annotations: {force-sync: "1"}
spec:
  refreshInterval: 1h
  secretStoreRef: {kind: ClusterSecretStore, name: adc-store}
  target: {name: adc-cred-anthropic-api-key, creationPolicy: Owner}
  data:
  - secretKey: value
    remoteRef: {key: adc/credentials/anthropic-api-key, property: value}
---
# adc-llmkey-haiku-low / adc-llmkey-sonnet-medium: same ExternalSecrets as in adc-runtime (§9.1), namespace adc-egress
# --- Per-Model LLM route: haiku-low (sonnet-medium identical except names and effort "medium") ---
apiVersion: agentgateway.dev/v1alpha1
kind: AgentgatewayBackend
metadata:
  name: adc-llm-haiku-low
  namespace: adc-egress
  labels: {app.kubernetes.io/managed-by: adc-runtime-adapter, console.adc.dev/owner-kind: Model, console.adc.dev/owner-name: haiku-low, console.adc.dev/adapter-version: "1"}
spec:
  ai:
    provider:
      anthropic: {model: claude-haiku-5-5}     # [A] §6
---
apiVersion: gateway.networking.k8s.io/v1
kind: HTTPRoute
metadata:
  name: adc-llm-haiku-low
  namespace: adc-egress
  labels: {app.kubernetes.io/managed-by: adc-runtime-adapter, console.adc.dev/owner-kind: Model, console.adc.dev/owner-name: haiku-low, console.adc.dev/adapter-version: "1"}
spec:
  parentRefs: [{name: adc-egress, sectionName: llm}]
  rules:
  - name: messages
    matches:
    - {path: {type: PathPrefix, value: /m/haiku-low}, method: POST}
    filters:
    - type: RequestHeaderModifier
      requestHeaderModifier: {remove: [X-ADC-Gateway-Token]}
    backendRefs: [{group: agentgateway.dev, kind: AgentgatewayBackend, name: adc-llm-haiku-low}]
---
apiVersion: agentgateway.dev/v1alpha1
kind: AgentgatewayPolicy
metadata:
  name: adc-llm-haiku-low
  namespace: adc-egress
  labels: {app.kubernetes.io/managed-by: adc-runtime-adapter, console.adc.dev/owner-kind: Model, console.adc.dev/owner-name: haiku-low, console.adc.dev/adapter-version: "1"}
spec:
  targetRefs: [{group: gateway.networking.k8s.io, kind: HTTPRoute, name: adc-llm-haiku-low}]
  traffic:
    apiKeyAuthentication:                      # caller = kagent with the per-Model gateway key; VERIFY V-16
      secretRef: {name: adc-llmkey-haiku-low}
      location: {header: {name: x-api-key}}
  backend:
    auth:                                      # provider key, sent as x-api-key to Anthropic [A] §6; VERIFY V-16
      secretRef: {name: adc-cred-anthropic-api-key, key: value}
    ai:
      routes: {"/v1/messages": Messages}       # RouteType Messages [A:controller/api/v1alpha1/agentgateway/agentgateway_policy_types.go:2570-2589]; VERIFY V-17
      overrides:                               # [A:.../agentgateway_policy_types.go:2526-2531]
      - field: thinking
        value: {type: adaptive}
      transformations:                         # CEL; keeps output_config.format from kagent; VERIFY V-18
      - field: output_config
        expression: '(has(llmRequest.output_config) ? llmRequest.output_config : {}).merge({"effort": "low"})'
---
# --- Connection credentials ---
apiVersion: external-secrets.io/v1
kind: ExternalSecret
metadata:
  name: adc-cred-github-ro-token
  namespace: adc-egress
  labels: {app.kubernetes.io/managed-by: adc-runtime-adapter, console.adc.dev/owner-kind: Credential, console.adc.dev/owner-name: github-ro-token, console.adc.dev/adapter-version: "1"}
  annotations: {force-sync: "1"}
spec:
  refreshInterval: 1h
  secretStoreRef: {kind: ClusterSecretStore, name: adc-store}
  target: {name: adc-cred-github-ro-token, creationPolicy: Owner}
  data:
  - secretKey: value
    remoteRef: {key: adc/credentials/github-ro-token, property: value}
---
apiVersion: external-secrets.io/v1
kind: ExternalSecret
metadata:
  name: adc-cred-github-widgets-rw-token
  namespace: adc-egress
  labels: {app.kubernetes.io/managed-by: adc-runtime-adapter, console.adc.dev/owner-kind: Credential, console.adc.dev/owner-name: github-widgets-rw-token, console.adc.dev/adapter-version: "1"}
  annotations: {force-sync: "1"}
spec:
  refreshInterval: 1h
  secretStoreRef: {kind: ClusterSecretStore, name: adc-store}
  target:
    name: adc-cred-github-widgets-rw-token
    creationPolicy: Owner
    template:                                   # [ESO] templating, VERIFY V-1
      data:
        value: "{{ .value }}"
        basic.x-access-token: '{{ printf "x-access-token:%s" .value | b64enc }}'
  data:
  - secretKey: value
    remoteRef: {key: adc/credentials/github-widgets-rw-token, property: value}
---
# --- Gateway keys: which Runtime Agents may use which Connection ---
apiVersion: external-secrets.io/v1
kind: ExternalSecret
metadata:
  name: adc-gwkeys-github-api-ro
  namespace: adc-egress
  labels: {app.kubernetes.io/managed-by: adc-runtime-adapter, console.adc.dev/owner-kind: Connection, console.adc.dev/owner-name: github-api-ro, console.adc.dev/adapter-version: "1"}
spec:
  refreshInterval: 1h
  secretStoreRef: {kind: ClusterSecretStore, name: adc-store}
  target: {name: adc-gwkeys-github-api-ro, creationPolicy: Owner}
  data:
  - secretKey: triage-haiku-low
    remoteRef: {key: adc/gateway-tokens/triage-haiku-low, property: token}
  - secretKey: triage-sonnet-medium
    remoteRef: {key: adc/gateway-tokens/triage-sonnet-medium, property: token}
---
apiVersion: external-secrets.io/v1
kind: ExternalSecret
metadata:
  name: adc-gwkeys-widgets-repo
  namespace: adc-egress
  labels: {app.kubernetes.io/managed-by: adc-runtime-adapter, console.adc.dev/owner-kind: GitRepository, console.adc.dev/owner-name: widgets-repo, console.adc.dev/adapter-version: "1"}
spec:
  refreshInterval: 1h
  secretStoreRef: {kind: ClusterSecretStore, name: adc-store}
  target: {name: adc-gwkeys-widgets-repo, creationPolicy: Owner}
  data:
  - secretKey: triage-haiku-low
    remoteRef: {key: adc/gateway-tokens/triage-haiku-low, property: token}
  - secretKey: triage-sonnet-medium
    remoteRef: {key: adc/gateway-tokens/triage-sonnet-medium, property: token}
---
# --- Connection github-api-ro, origin "api" ---
apiVersion: agentgateway.dev/v1alpha1
kind: AgentgatewayBackend
metadata:
  name: github-api-ro-api
  namespace: adc-egress
  labels: {app.kubernetes.io/managed-by: adc-runtime-adapter, console.adc.dev/owner-kind: Connection, console.adc.dev/owner-name: github-api-ro, console.adc.dev/adapter-version: "1"}
spec:
  static: {host: api.github.com, port: 443}
  policies:
    tls: {sni: api.github.com}
---
apiVersion: gateway.networking.k8s.io/v1
kind: HTTPRoute
metadata:
  name: github-api-ro-api
  namespace: adc-egress
  labels: {app.kubernetes.io/managed-by: adc-runtime-adapter, console.adc.dev/owner-kind: Connection, console.adc.dev/owner-name: github-api-ro, console.adc.dev/adapter-version: "1"}
spec:
  parentRefs: [{name: adc-egress}]
  rules:
  - name: repo-read
    matches:
    - {path: {type: PathPrefix, value: /c/github-api-ro/api/repos/acme/widgets}, method: GET}
    - {path: {type: PathPrefix, value: /c/github-api-ro/api/repos/acme/widgets}, method: HEAD}
    filters:
    - type: URLRewrite
      urlRewrite:
        hostname: api.github.com
        path: {type: ReplacePrefixMatch, replacePrefixMatch: /repos/acme/widgets}
    - type: RequestHeaderModifier
      requestHeaderModifier: {remove: [X-ADC-Gateway-Token]}
    backendRefs: [{group: agentgateway.dev, kind: AgentgatewayBackend, name: github-api-ro-api}]
  - name: rate-limit
    matches:
    - {path: {type: Exact, value: /c/github-api-ro/api/rate_limit}, method: GET}
    filters:
    - type: URLRewrite
      urlRewrite:
        hostname: api.github.com
        path: {type: ReplaceFullPath, replaceFullPath: /rate_limit}
    - type: RequestHeaderModifier
      requestHeaderModifier: {remove: [X-ADC-Gateway-Token]}
    backendRefs: [{group: agentgateway.dev, kind: AgentgatewayBackend, name: github-api-ro-api}]
---
apiVersion: agentgateway.dev/v1alpha1
kind: AgentgatewayPolicy
metadata:
  name: github-api-ro-api-access
  namespace: adc-egress
  labels: {app.kubernetes.io/managed-by: adc-runtime-adapter, console.adc.dev/owner-kind: Connection, console.adc.dev/owner-name: github-api-ro, console.adc.dev/adapter-version: "1"}
spec:
  targetRefs: [{group: gateway.networking.k8s.io, kind: HTTPRoute, name: github-api-ro-api}]
  traffic:
    apiKeyAuthentication:                        # [A] §3; VERIFY V-4
      secretRef: {name: adc-gwkeys-github-api-ro}
      location: {header: {name: X-ADC-Gateway-Token}}
---
apiVersion: agentgateway.dev/v1alpha1
kind: AgentgatewayPolicy
metadata:
  name: github-api-ro-api-repo-read-cred
  namespace: adc-egress
  labels: {app.kubernetes.io/managed-by: adc-runtime-adapter, console.adc.dev/owner-kind: Connection, console.adc.dev/owner-name: github-api-ro, console.adc.dev/adapter-version: "1"}
spec:
  targetRefs: [{group: gateway.networking.k8s.io, kind: HTTPRoute, name: github-api-ro-api, sectionName: repo-read}]
  backend:
    auth:
      secretRef: {name: adc-cred-github-ro-token, key: value}
      location: {header: {name: Authorization, prefix: "Bearer "}}
---
apiVersion: agentgateway.dev/v1alpha1
kind: AgentgatewayPolicy
metadata:
  name: github-api-ro-api-rate-limit-cred
  namespace: adc-egress
  labels: {app.kubernetes.io/managed-by: adc-runtime-adapter, console.adc.dev/owner-kind: Connection, console.adc.dev/owner-name: github-api-ro, console.adc.dev/adapter-version: "1"}
spec:
  targetRefs: [{group: gateway.networking.k8s.io, kind: HTTPRoute, name: github-api-ro-api, sectionName: rate-limit}]
  backend:
    auth:
      secretRef: {name: adc-cred-github-ro-token, key: value}
      location: {header: {name: Authorization, prefix: "Bearer "}}
---
# --- GitRepository widgets-repo (rw-branch), origin "git" ---
apiVersion: agentgateway.dev/v1alpha1
kind: AgentgatewayBackend
metadata:
  name: widgets-repo-git
  namespace: adc-egress
  labels: {app.kubernetes.io/managed-by: adc-runtime-adapter, console.adc.dev/owner-kind: GitRepository, console.adc.dev/owner-name: widgets-repo, console.adc.dev/adapter-version: "1"}
spec:
  static: {host: github.com, port: 443}
  policies:
    tls: {sni: github.com}
---
apiVersion: gateway.networking.k8s.io/v1
kind: HTTPRoute
metadata:
  name: widgets-repo-git
  namespace: adc-egress
  labels: {app.kubernetes.io/managed-by: adc-runtime-adapter, console.adc.dev/owner-kind: GitRepository, console.adc.dev/owner-name: widgets-repo, console.adc.dev/adapter-version: "1"}
spec:
  parentRefs: [{name: adc-egress}]
  rules:
  - name: info-refs
    matches:
    - {path: {type: Exact, value: /c/widgets-repo/git/acme/widgets.git/info/refs}, method: GET}
    filters:
    - {type: URLRewrite, urlRewrite: {hostname: github.com, path: {type: ReplaceFullPath, replaceFullPath: /acme/widgets.git/info/refs}}}
    - {type: RequestHeaderModifier, requestHeaderModifier: {remove: [X-ADC-Gateway-Token]}}
    backendRefs: [{group: agentgateway.dev, kind: AgentgatewayBackend, name: widgets-repo-git}]
  - name: upload-pack
    matches:
    - {path: {type: Exact, value: /c/widgets-repo/git/acme/widgets.git/git-upload-pack}, method: POST}
    filters:
    - {type: URLRewrite, urlRewrite: {hostname: github.com, path: {type: ReplaceFullPath, replaceFullPath: /acme/widgets.git/git-upload-pack}}}
    - {type: RequestHeaderModifier, requestHeaderModifier: {remove: [X-ADC-Gateway-Token]}}
    backendRefs: [{group: agentgateway.dev, kind: AgentgatewayBackend, name: widgets-repo-git}]
  - name: receive-pack
    matches:
    - {path: {type: Exact, value: /c/widgets-repo/git/acme/widgets.git/git-receive-pack}, method: POST}
    filters:
    - {type: URLRewrite, urlRewrite: {hostname: github.com, path: {type: ReplaceFullPath, replaceFullPath: /acme/widgets.git/git-receive-pack}}}
    - {type: RequestHeaderModifier, requestHeaderModifier: {remove: [X-ADC-Gateway-Token]}}
    backendRefs: [{group: agentgateway.dev, kind: AgentgatewayBackend, name: widgets-repo-git}]
---
apiVersion: agentgateway.dev/v1alpha1
kind: AgentgatewayPolicy
metadata:
  name: widgets-repo-git-access
  namespace: adc-egress
  labels: {app.kubernetes.io/managed-by: adc-runtime-adapter, console.adc.dev/owner-kind: GitRepository, console.adc.dev/owner-name: widgets-repo, console.adc.dev/adapter-version: "1"}
spec:
  targetRefs: [{group: gateway.networking.k8s.io, kind: HTTPRoute, name: widgets-repo-git}]
  traffic:
    apiKeyAuthentication:
      secretRef: {name: adc-gwkeys-widgets-repo}
      location: {header: {name: X-ADC-Gateway-Token}}
---
# One credential policy per rule (info-refs, upload-pack, receive-pack); identical except name/sectionName.
apiVersion: agentgateway.dev/v1alpha1
kind: AgentgatewayPolicy
metadata:
  name: widgets-repo-git-info-refs-cred
  namespace: adc-egress
  labels: {app.kubernetes.io/managed-by: adc-runtime-adapter, console.adc.dev/owner-kind: GitRepository, console.adc.dev/owner-name: widgets-repo, console.adc.dev/adapter-version: "1"}
spec:
  targetRefs: [{group: gateway.networking.k8s.io, kind: HTTPRoute, name: widgets-repo-git, sectionName: info-refs}]
  backend:
    auth:
      secretRef: {name: adc-cred-github-widgets-rw-token, key: basic.x-access-token}
      location: {header: {name: Authorization, prefix: "Basic "}}
---
apiVersion: agentgateway.dev/v1alpha1
kind: AgentgatewayPolicy
metadata:
  name: widgets-repo-git-upload-pack-cred
  namespace: adc-egress
  labels: {app.kubernetes.io/managed-by: adc-runtime-adapter, console.adc.dev/owner-kind: GitRepository, console.adc.dev/owner-name: widgets-repo, console.adc.dev/adapter-version: "1"}
spec:
  targetRefs: [{group: gateway.networking.k8s.io, kind: HTTPRoute, name: widgets-repo-git, sectionName: upload-pack}]
  backend:
    auth:
      secretRef: {name: adc-cred-github-widgets-rw-token, key: basic.x-access-token}
      location: {header: {name: Authorization, prefix: "Basic "}}
---
apiVersion: agentgateway.dev/v1alpha1
kind: AgentgatewayPolicy
metadata:
  name: widgets-repo-git-receive-pack-cred
  namespace: adc-egress
  labels: {app.kubernetes.io/managed-by: adc-runtime-adapter, console.adc.dev/owner-kind: GitRepository, console.adc.dev/owner-name: widgets-repo, console.adc.dev/adapter-version: "1"}
spec:
  targetRefs: [{group: gateway.networking.k8s.io, kind: HTTPRoute, name: widgets-repo-git, sectionName: receive-pack}]
  backend:
    auth:
      secretRef: {name: adc-cred-github-widgets-rw-token, key: basic.x-access-token}
      location: {header: {name: Authorization, prefix: "Basic "}}
---
# --- GitRepository widgets-repo, origin "api" (derived ro API rule) ---
apiVersion: agentgateway.dev/v1alpha1
kind: AgentgatewayBackend
metadata:
  name: widgets-repo-api
  namespace: adc-egress
  labels: {app.kubernetes.io/managed-by: adc-runtime-adapter, console.adc.dev/owner-kind: GitRepository, console.adc.dev/owner-name: widgets-repo, console.adc.dev/adapter-version: "1"}
spec:
  static: {host: api.github.com, port: 443}
  policies:
    tls: {sni: api.github.com}
---
apiVersion: gateway.networking.k8s.io/v1
kind: HTTPRoute
metadata:
  name: widgets-repo-api
  namespace: adc-egress
  labels: {app.kubernetes.io/managed-by: adc-runtime-adapter, console.adc.dev/owner-kind: GitRepository, console.adc.dev/owner-name: widgets-repo, console.adc.dev/adapter-version: "1"}
spec:
  parentRefs: [{name: adc-egress}]
  rules:
  - name: repo-read
    matches:
    - {path: {type: PathPrefix, value: /c/widgets-repo/api/repos/acme/widgets}, method: GET}
    - {path: {type: PathPrefix, value: /c/widgets-repo/api/repos/acme/widgets}, method: HEAD}
    filters:
    - {type: URLRewrite, urlRewrite: {hostname: api.github.com, path: {type: ReplacePrefixMatch, replacePrefixMatch: /repos/acme/widgets}}}
    - {type: RequestHeaderModifier, requestHeaderModifier: {remove: [X-ADC-Gateway-Token]}}
    backendRefs: [{group: agentgateway.dev, kind: AgentgatewayBackend, name: widgets-repo-api}]
---
apiVersion: agentgateway.dev/v1alpha1
kind: AgentgatewayPolicy
metadata:
  name: widgets-repo-api-access
  namespace: adc-egress
  labels: {app.kubernetes.io/managed-by: adc-runtime-adapter, console.adc.dev/owner-kind: GitRepository, console.adc.dev/owner-name: widgets-repo, console.adc.dev/adapter-version: "1"}
spec:
  targetRefs: [{group: gateway.networking.k8s.io, kind: HTTPRoute, name: widgets-repo-api}]
  traffic:
    apiKeyAuthentication:
      secretRef: {name: adc-gwkeys-widgets-repo}
      location: {header: {name: X-ADC-Gateway-Token}}
---
apiVersion: agentgateway.dev/v1alpha1
kind: AgentgatewayPolicy
metadata:
  name: widgets-repo-api-repo-read-cred
  namespace: adc-egress
  labels: {app.kubernetes.io/managed-by: adc-runtime-adapter, console.adc.dev/owner-kind: GitRepository, console.adc.dev/owner-name: widgets-repo, console.adc.dev/adapter-version: "1"}
spec:
  targetRefs: [{group: gateway.networking.k8s.io, kind: HTTPRoute, name: widgets-repo-api, sectionName: repo-read}]
  backend:
    auth:
      secretRef: {name: adc-cred-github-widgets-rw-token, key: value}
      location: {header: {name: Authorization, prefix: "Bearer "}}
```

### 9.3 Generated in `adc-system` (webhook Connection `github-webhook`)

```yaml
apiVersion: external-secrets.io/v1
kind: ExternalSecret
metadata:
  name: adc-cred-github-webhook-secret
  namespace: adc-system
  labels: {app.kubernetes.io/managed-by: adc-runtime-adapter, console.adc.dev/owner-kind: Credential, console.adc.dev/owner-name: github-webhook-secret, console.adc.dev/adapter-version: "1"}
  annotations: {force-sync: "1"}
spec:
  refreshInterval: 1h
  secretStoreRef: {kind: ClusterSecretStore, name: adc-store}
  target: {name: adc-cred-github-webhook-secret, creationPolicy: Owner}
  data:
  - secretKey: value
    remoteRef: {key: adc/credentials/github-webhook-secret, property: value}
  - secretKey: previous                     # present only while rotation.overlapSeconds is running
    remoteRef: {key: adc/credentials/github-webhook-secret, property: previous}
```

Inbound path (static `Gateway adc-ingress`, `AgentgatewayBackend adc-kagent-a2a` and the
Inbound Auth Proxy are Helm-rendered, §6.1); generated per Runtime Agent:

```yaml
apiVersion: gateway.networking.k8s.io/v1
kind: HTTPRoute
metadata:
  name: triage-haiku-low-inbound
  namespace: adc-system
  labels: {app.kubernetes.io/managed-by: adc-runtime-adapter, console.adc.dev/owner-kind: Worker, console.adc.dev/owner-name: triage, console.adc.dev/runtime-agent: triage-haiku-low, console.adc.dev/adapter-version: "1"}
spec:
  parentRefs: [{name: adc-ingress}]
  rules:
  - name: a2a
    matches: [{path: {type: PathPrefix, value: /agent/triage-haiku-low}}]
    filters:
    - type: URLRewrite
      urlRewrite: {path: {type: ReplacePrefixMatch, replacePrefixMatch: /agents/adc-runtime/triage-haiku-low}}
    backendRefs: [{group: agentgateway.dev, kind: AgentgatewayBackend, name: adc-kagent-a2a}]
# triage-sonnet-medium-inbound: identical except names/paths
```

Endpoint URLs displayed by the console for `triage-haiku-low`:
internal `http://adc-inbound.adc-system.svc.cluster.local:8080/agent/triage-haiku-low`
(through the proxy's internal Service, §6.3), external
`https://api.example.com/agent/triage-haiku-low`.

Inbound Auth Proxy routing-table entry (ConfigMap `adc-inbound-routes`, adc-system, generated):

| URL | Verify | Forward to (through `adc-ingress`) | Mode | Identity |
|---|---|---|---|---|
| `https://api.example.com/webhooks/github-webhook/triage` | HMAC-SHA256, header `X-Hub-Signature-256`, prefix `sha256=`, Secret `adc-cred-github-webhook-secret` | `/agent/triage-haiku-low` (`inbound.targetModel`) | `SendMessage`, `returnImmediately: true` | `webhook:github-webhook` |

### 9.4 Object count for this example

adc-runtime: 2 Agents, 3 AgentTemplates (2 generated + 1 Helm default), 2 EgressPolicies,
2 ModelConfigs, 3 ConfigMaps, 4 ExternalSecrets (+4 Secrets: 2 gateway tokens, 2 per-Model
gateway keys). adc-egress: 5 Backends (3 Connection origins + 2 LLM), 5 HTTPRoutes,
11 Policies (9 Connection + 2 LLM), 7 ExternalSecrets (+7 Secrets). adc-system:
2 HTTPRoutes (inbound), 1 ExternalSecret (+1 Secret), 1 ConfigMap (proxy routing table).
adc-status: 12 status ConfigMaps. Git: 12 console-object ConfigMaps (4 Credentials, 2 Models,
2 Prompts, 2 Connections, 1 GitRepository, 1 Worker).

---

## 10. GAP list (console features the runtimes cannot express today)

| ID | Console feature | Runtime limitation (evidence) | MVP mitigation |
|---|---|---|---|
| GAP-01 | Model `reasoning.effort` for Anthropic (adaptive thinking + `output_config.effort`, `00` §13.3) | kagent: no thinking/effort field and no extra-body hook ([K] §3; [K:go/adk/pkg/models/anthropic_adk.go:64-117]). agentgateway AI policy **can** set body fields (`backend.ai.overrides` / `transformations`, [A:controller/api/v1alpha1/agentgateway/agentgateway_policy_types.go:2512-2577]). **Risk:** the kagent harness drops `thinking` blocks from responses ([K:go/adk/pkg/models/anthropic_adk.go:350-392, 446-463]), so they are not replayed in tool loops; API acceptance of that is unverified. | *Revised 2026-12-10:* inject via the per-Model LLM route (§3.2). Gated by Helm `runtime.kagent.reasoning.enabled` (default false until verified); when off: `SettingsApplied=False, ReasoningDisabledByPlatform`. Spike: end-to-end tool-loop run with thinking enabled through the route (V-16…V-18). Q-19 answered by `00` §13.3 (feature kept). |
| GAP-02 | `maxTokens` / sampling parameters with a Claude-family harness | Claude harness accepts only `baseUrl` (+ cacheTTL); other options are validation errors ([K] §3) | *Revised 2026-12-10:* **not applicable to the default** kagent harness (`00` §13.1), where all settings map. Only for specialized Workers with the admin-only Claude profile: the adapter generates a stripped `adc-model-<m>-claude` and reports dropped fields in `unappliedSettings`. |
| GAP-03 | Path/method egress rules; several Connections per origin with different Credentials; per-rule credential injection | kagent EgressPolicy is origin-only, no methods, one credential per origin+header ([K] §4) | agentgateway behind a single gateway origin (ADR-003, §2). |
| GAP-04 | Several GitRepositories per Worker, always up to date | kagent workspace: max 1 repo, checkout at preparation only, no fetch at session start, credential only during preparation; not for Python ADK/BYO ([K] §4) | Clone instructions in the system prompt through the gateway (§5.2, FR-112). Switch to workspaces when multi-repo ships (§5.4). |
| GAP-05 | Changing a Worker's harness profile | `Agent.spec.harnessRef` is immutable (CEL) ([K] §2) | Adapter deletes and recreates the Agent (same name). Console warns "Runtime Agents will be recreated" and requires confirmation (DM-INV-27); in-flight invocations are terminated; Sessions tied to the old Agent may become unusable (VERIFY V-11). Profiles are pinned on Worker create, so Helm default changes never trigger recreation. |
| GAP-06 | Inbound webhooks with HMAC signatures | agentgateway has no HMAC verification ([A] §5); kagent has no inbound trigger endpoint ([K] §6) | *Revised 2026-12-10:* verification in the **Inbound Auth Proxy** (ADR-004, §6.4), which then calls kagent A2A through agentgateway. |
| GAP-07 | Verified per-agent caller identity at the gateway | No verified workload identity without a mesh/mTLS ([A] §3); kagent injection requires the client to send a placeholder header ([K] §4) | Per-agent gateway token injected by kagent (§2.4); prompt instructs agents to send the placeholder; token never visible to the agent. Later: Istio ambient `source.identity`. |
| GAP-08 | ~~`rw-branch` branch-prefix enforcement~~ | — | **Withdrawn (2026-12-10: `00` §13.9 — no enforcement; the prefix `kagent/<worker>/…` is a convention in the generated instructions; the console reminds the admin to set branch protection / scope the token).** |
| GAP-09 | Prompt metadata and large chains | Prompt library is a label; no description; `dataSources` MaxItems 20 ([K] §5) | Description kept in console (and our own annotation); DM-INV-21 limits distinct Prompts per Worker to 18. |
| GAP-10 | Invocation mode and max concurrency per Worker | Not kagent concepts; one active execution per Session ([K] §6) | *Revised 2026-12-10:* the console does not invoke. `invocationMode` is caller documentation (§7); `maxConcurrentInvocations` → agentgateway concurrency limit on the inbound route (§6.2, VERIFY V-22). |
| GAP-11 | Async push callbacks to in-cluster/HTTP URLs | kagent push defaults `allowHttp`/`allowPrivateNetworks` false ([K] §6, `config.push.*`) | *Revised 2026-12-10:* concerns **callers** that register push URLs (the console is no callback target). Platform sets the flags if in-cluster callers need push; otherwise callers poll `GetTask`. |
| GAP-12 | Absolute URLs / cross-host redirects from origins | Path-prefix scheme only routes URLs the agent builds from the base URL (§2.3) | Prompt instruction to rewrite origins; Connectors add needed extra origins (e.g. GitHub `codeload`); denied calls are visible as 404 in gateway access logs/traces. |
| GAP-13 | Credential injection into a query parameter | Supported as a `location` kind, exact field not captured ([A] §2) | MVP: header injection only; `in: query` accepted by the schema but the adapter reports `RuntimeReconciled=False, NotSupported` until V-7 is verified. |
| GAP-14 | Glob/regex path rules | Prefix stripping per Connection works only with PathPrefix/Exact matches [GW] | `pathMatch: Prefix|Exact` only (`05` I-4). |
| GAP-15 | Status of agentgateway policies/backends | Status fields of `AgentgatewayPolicy`/`AgentgatewayBackend` not in research | Use HTTPRoute parent conditions [GW] and gateway access logs; revisit after V-12. |
| GAP-16 | ~~Streamed "thinking" in sync-streaming~~ | — | **Withdrawn (2026-12-10: the console no longer relays streams, `00` §13.6). Note: the kagent harness does not stream `thinking_delta` events at all ([K:go/adk/pkg/models/anthropic_adk.go:367-388]).** |
| GAP-17 | Inference egress while an EgressPolicy is attached | kagent adds the URL values of the model config (base URL) and the provider default origin to the agent's egress destinations itself ([K:go/core/internal/translator/adkconfig/builder.go:295-316]); combination with `egressPolicyRefs` not exercised | *Revised 2026-12-10:* model origin = LLM listener of the egress Gateway (§3.2); no EgressPolicy entry generated. Remaining check in V-13. |
| GAP-18 | Per-user identity on invocations | `trusted-proxy` ignores `X-User-Id`, trusts an unverified JWT ([K] §6) | *Revised 2026-12-10:* the **Inbound Auth Proxy** forwards the JWT (§6.3); NetworkPolicy limits the kagent listener to the ingress Gateway. V-9. |
| GAP-19 | Cloud provider (AWS) Connector: SigV4 request signing per Connection Credential | Not a static header injection; agentgateway `backend.auth.aws` exists ([A] §2) but its use with a per-Connection credential from a materialised Secret is unverified | Spike SP-06; fallback: AWS Connector manual/unsupported in MVP (adapter reports `NotSupported`). (Was `04` GAP-06.) |
| GAP-20 | Credential rotation without restart (UC-14) | Whether kagent (ModelConfig key, EgressPolicy-injected gateway token) and agentgateway (`backend.auth`, `apiKeyAuthentication`) pick up changed Secret data without restart is not stated ([K] §3 `secretHash` suggests yes for models; [K] §4 "live updates" refers to policy changes) | Spike SP-07; fallback: adapter bumps an Agent annotation to force a new revision. (Was `04` GAP-07.) |
| GAP-21 | Token usage per Model/Runtime Agent (FR-153) | Where kagent exposes token usage (A2A task metadata vs GenAI metrics) is not in research ([K] §7) | Spike SP-08; best effort from telemetry. Since 2026-12-10 all inference passes the LLM route, so agentgateway's LLM metrics are a second source (metric names not inspected, `schema/metrics.md` [A] §7). (Was `04` GAP-08.) |
| GAP-22 | ~~Invocation history (FR-083, no console DB)~~ | — | **Withdrawn (2026-12-10: the console keeps no invocation history, `00` §13.6).** |
| GAP-23 | End-to-end trace (G-6) through the Substrate egress hop | Whether W3C trace context survives kagent's Substrate HTTPS interception to agentgateway is not stated ([K] §1, §7) | Spike SP-11; fallback: correlate by `adc.invocation_id` / log fields. (Was `04` GAP-11.) |
| GAP-24 | Agent name on kagent spans/logs | Attribute carrying the agent name not pinned (assumed `gen_ai.agent.name`; [K] §7 lists `gen_ai.conversation.id`, `a2a.task.id`, `user.id`) | Spike SP-12; fallback: collector `transform` from resource attributes. (Was `04` GAP-12.) |
| GAP-25 | Egress telemetry per Connection | agentgateway tracing/access-log attribute names (route name, rule `sectionName`) not inspected ([A] §7 `schema/tracing.md`) | Spike SP-13; fallback: derive Connection from route name in the collector. (Was `04` GAP-13.) |
| GAP-26 | Prompt edit propagation (FR-066, UC-17) | Whether editing an included prompt-library ConfigMap creates a new kagent Agent revision (or is read per request) is not stated ([K] §5) | Spike SP-18; fallback: adapter writes a content-hash annotation on the AgentTemplate so every Prompt change bumps the revision. (Raised in `07` I-25.) |
| GAP-27 | Agent tools for API calls and git (FR-103) | *Revised 2026-12-10:* Bash tool on by default; `git` in all harness images; **`curl` in none** ([K:helm/kagent/values.yaml:241-246], [K:go/Dockerfile:31-37], [K:go/harness/claude/Dockerfile:28], [K:go/harness/codex/Dockerfile:27]); no generic preparation hook found | `00` §13.4: assume `git`+`curl`; fallbacks (a) preparation step (hook NOT FOUND → spike SP-21), (b) harness image layer via `Harness.spec.workload.image` (§5.2.1). |
| GAP-28 | Default AgentTemplate with platform MCP tools / Skills (`00` §13.2) | kagent has no template inheritance (`template` = inline XOR ref, [K] §2); egress for skill/plugin sources not verified (MCP tool URLs are added automatically, [K:go/core/internal/translator/adkconfig/builder.go:295-302]) | Adapter-side merge (§3.6.1); platform must provide `RemoteMCPServer`s in `adc-runtime`; spike: skills/plugins fetch with `egressPolicyRefs` set. |
| GAP-29 | Console read/write of existing provider entries (`00` §13.8) | ESO PushSecret behaviour for updating single properties of a pre-existing entry and its deletion policy are not covered by research; reveal needs a plaintext copy in the console namespace | §3.1.1 design; mechanics flagged to revisit; spike with the installed ESO version and provider (V-1, V-23). |
| GAP-30 | Inbound A2A through proxy + agentgateway (`00` §13.6) | Card URL rewrite uses the host of the request agentgateway receives ([A:crates/agentgateway/src/a2a/mod.rs:183-240]); SSE pass-through without buffering and JWT forwarding through the a2a backend not verified | Proxy preserves `Host`/forwarded headers; spike: card, `SendMessage`, `SendStreamingMessage` end to end (V-19). |
| GAP-31 | kro / Crossplane storage backends (ADR-001) | Neither project is in `research/`; RGD/XRD field names, per-item fan-out (Worker × Model) and adoption of existing kagent Agents are unverified | Design intent only (`05` §10.3); spike before any migration. |
| GAP-32 | No server-side schema validation / status subresource for ConfigMap storage (ADR-001) | ConfigMaps have neither; Kubernetes CEL cannot parse YAML in `spec.yaml` | Console + controller JSON Schema; VAP for envelope/writer; optional validating webhook; status ConfigMaps in `adc-status` (`05` §2.4–§2.5). |

---

## 11. A second Runtime Adapter (neutrality check)

The console core (`04` C6) calls a `RuntimeAdapter` interface; only that implementation knows
runtime kinds. A second runtime would be added like this, without changing any console kind:

1. **Capabilities declaration.** The adapter declares what it supports, e.g.
   `reasoning` (and how: native field vs gateway body injection), `perPathEgress` (native or via a shared gateway), `promptLibrary`
   (native include mechanism vs. pre-rendered text), `maxPromptSources`, `workspaces`
   (none / single / multi), `invocationModes`, `pushNotifications`, `harnessProfiles`,
   `defaultTemplate` (platform tools/skills merge). The
   console turns unsupported-but-set fields into `unappliedSettings`/conditions (as GAP-01 does
   for kagent) and adapter limits into save-time validation (as DM-INV-21).
2. **Model** → the runtime's model binding (endpoint, model id, credential reference); the
   credential is materialised with the same ESO pattern into whatever namespace/store the
   runtime reads.
3. **Worker × Model** → one runtime "agent unit" named `<worker>-<model>` (the name rule is
   console-level, DM-INV-02/05), with the rendered system prompt. If the runtime has no prompt
   include mechanism, the adapter passes the console-rendered full text (the Prompt Renderer
   already produces it for previews), losing only shared-prompt deduplication.
4. **Connection / GitRepository** → if the runtime can direct an agent's outbound HTTP to a
   given base URL with an injected header, the **same agentgateway egress layer** (§2–§3.5)
   is reused unchanged; only the agent-side token injection (§2.4 step 2) is
   runtime-specific. Otherwise the adapter maps rules to the runtime's own egress controls and
   reports anything it cannot express (paths, methods, multiple credentials per origin) as
   GAPs via capabilities.
5. **Inbound path** (Inbound Auth Proxy → agentgateway) is runtime-independent; only the
   generated inbound route's backend and path rewrite differ (kagent: `a2a` backend,
   `/agents/<ns>/<name>`).
6. **Invocation** → not a console concern (`00` §13.6); the adapter only declares which
   protocol callers use (A2A for kagent) so the console can document it next to the endpoint
   URLs.
7. **Status** → the adapter maps runtime readiness to the same console condition vocabulary
   (`RuntimeReconciled`, per-Runtime-Agent `Pending/Ready/Error`).

Selection stays per installation (`runtime.adapter`, ADR-002); generated objects carry
`console.adc.dev/adapter-version` and owner labels, so switching adapters is: deploy new
adapter → regenerate → old adapter's orphan sweep removes its objects.

---

## 12. Verification items (assumptions about runtime details)

| ID | Item | Where to verify |
|---|---|---|
| V-1 | ESO API version and fields (`external-secrets.io/v1`, `target.template.data`, `b64enc`, `force-sync` annotation, `remoteRef.version`). | Installed ESO version docs/CRDs. |
| V-2 | Service name/port that agentgateway creates for Gateway `adc-egress`. | agentgateway controller behaviour; else set `runtime.egressGateway.baseUrl`. |
| V-3 | kagent placeholder contract for a custom header with empty prefix (`X-ADC-Gateway-Token: kagent-credential-injected`). | kagent `docs/architecture/egress-policies.md:115-127`. |
| V-4 | `apiKeyAuthentication.secretRef` Secret layout (one key per API key) and `location` shape. | agentgateway AGP lines 1606–1634. |
| V-5 | `sha256:` hashed key format accepted by `apiKeyAuthentication`. | same. |
| V-6 | Kind referenced by `policies.tls.caCertificateRefs`. | AGP lines 570–623. |
| V-7 | Query-parameter `location` field name in `BackendAuth`. | AGP lines 1739–1830. |
| V-8 | ~~A2A streaming event types emitted by kagent harnesses (thinking vs. text).~~ **Withdrawn (2026-12-10: the console no longer relays streams).** | — |
| V-9 | Header and JWT format expected in kagent `trusted-proxy` mode — now produced by the Inbound Auth Proxy and passed through agentgateway's `a2a` backend. | kagent `oidc-proxy-authentication.md:85-104`. |
| V-10 | kagent controller Service name for the A2A listener (`:8083`) — target host of `AgentgatewayBackend adc-kagent-a2a`. | kagent Helm chart (`controller.service`; port 8083 in [K:helm/kagent/values.yaml:353-355]). |
| V-11 | Effect of Agent delete/recreate on existing Sessions. | kagent `a2a-gateway.md`. |
| V-12 | Status fields of `AgentgatewayPolicy` / `AgentgatewayBackend`. | agentgateway CRDs. |
| V-13 | Whether the model destinations kagent derives itself ([K:go/core/internal/translator/adkconfig/builder.go:295-316]) are still allowed when an Agent has `egressPolicyRefs`. | kagent compiler / `egress.CanonicalAccess`. |
| V-14 | Built-in tools of the kagent harness (HTTP request with custom headers, shell/git) (GAP-27). | kagent `config.runtimeDefaults.builtinTools`, harness code. |
| V-15 | Agent revision behaviour when an included prompt-library ConfigMap changes (GAP-26). | kagent translator / revision code. |
| V-16 | LLM route auth: `traffic.apiKeyAuthentication` reading the client key from header `x-api-key`, and `backend.auth.secretRef` on an `ai` backend **replacing** that client header with the provider key. | AGP lines 1606–1634, 1739–1830; agentgateway e2e. |
| V-17 | AI backend path handling: request path `/m/<m>/v1/messages` classified as `Messages` via `ai.routes` suffix match ([A:controller/api/v1alpha1/agentgateway/agentgateway_policy_types.go:2570-2577]) and forwarded to the provider's `/v1/messages`; field for a custom provider host (Model `endpoint`). | agentgateway `crates/agentgateway/src/llm/mod.rs` (route type ~1594–1809), AGB `LLMProvider`. |
| V-18 | Body injection end to end: `overrides` `thinking` and the CEL `merge` transformation of `output_config` (incl. `has()` on `llmRequest`) reach Anthropic; Anthropic accepts the kagent harness's tool-loop turns with thinking blocks dropped (GAP-01). | spike against the real API. |
| V-19 | A2A through Inbound Auth Proxy + ingress Gateway: card `supportedInterfaces[].url` rewrite with the external host, SSE pass-through, identity header pass-through (GAP-30). | [A:crates/agentgateway/src/a2a/mod.rs]; spike. |
| V-20 | The ValidatingAdmissionPolicy CEL of `05` §2.5 (optional-field syntax, map equality on `data`/`labels`) on the target Kubernetes version. | cluster test. |
| V-21 | ArgoCD behaviour with controller-added `metadata.finalizers` on synced ConfigMaps (no OutOfSync, self-heal does not strip them, prune waits for finalizer removal). | ArgoCD docs / test. |
| V-22 | `traffic.rateLimit.concurrency` field shape for a per-route concurrency limit. | AGP lines 3405–3607. |
| V-23 | ESO PushSecret: updating selected properties of a pre-existing provider entry, deletion policy that never deletes it, and an on-demand reveal ExternalSecret (GAP-29). | installed ESO version. |

GAP numbering: this section and §10 are the **canonical** runtime GAP list for all documents
(`GAP-01`…`GAP-32`; GAP-08, GAP-16, GAP-22 withdrawn on 2026-12-10). `04` refers to these IDs; `07` spikes (SP-xx) reference them.

---

## 13. Issues found

Raised against this document by `07` §8 / `08` §9 and the consistency pass. Precedence: 06 is
authoritative for generated runtime objects (namespaces, object names, header names, egress URL
scheme, ConfigMap keys, gateway-token storage, Prompt include limit); 04 for Helm keys and the
REST contract; 05 for console object fields and the storage envelope.

| ID | Issue | Status |
|---|---|---|
| I-06-1 | Helm keys differed from `04` §9.1 (`runtime.egress.*`, `runtime.kagent.namespace` as runtime namespace, `a2aBaseUrl`, `webhooks.externalBaseUrl`) (`07` I-23). | RESOLVED — §1.1, §2, §7, §9 use `04` keys (`namespaces.*`, `runtime.egressGateway.{name,baseUrl,tokenHeader}`, `runtime.kagent.a2aHost`/`a2aPort` (*revised 2026-12-10:* `a2aBaseURL` withdrawn, `04` §9.1, I-06-17), `endpoints.webhookExternalURL`); values (`adc-runtime`, port 8080, `X-ADC-Gateway-Token`, harness profile shape `{harness, family}`) kept and adopted by `04`. |
| I-06-2 | §7 said "invocation id = A2A task id" and state `Waiting` (`07` I-12). | RESOLVED — §7 uses the `04` signed `inv_…` id and state `InputRequired`. |
| I-06-3 | §6 static webhook route matched `/webhooks` without the external path (`07` I-21). | RESOLVED — route matches `<externalPath>/webhooks`; receiver URL from `endpoints.webhookExternalURL`. |
| I-06-4 | §3.5 generated `git.<c>` clone instructions for `ro-api` GitRepositories (`07` I-27, `08` I-5). | RESOLVED — `git.*` keys only for `ro-git`/`rw-branch`; FR-112 updated in `02` (proposed, Q-23). |
| I-06-5 | GAP IDs collided with `04` GAP-01…13 (`07` I-26). | RESOLVED — renumbered to `GAP-01`…`GAP-18`; `04` items without a match added as GAP-19…GAP-25; GAP-26 (`07` I-25) and GAP-27 (`08` I-3) added. |
| I-06-6 | Gateway-token writes "via SecretWriter" but the adapter runs in `adc-controller` without Secret write rights (`07` I-30). | RESOLVED — kept (06 authoritative); `04` links the CredentialStore library (formerly SecretWriter) into `adc-controller` and grants RBAC in `adc-secrets`. |
| I-06-7 | Webhook-secret ExternalSecret in `adc-system` lacked controller RBAC (`07` I-31). | RESOLVED in `04` §7.5. |
| I-06-8 | Remote key `adc/credentials/<name>` cannot be a Kubernetes Secret name when the store is Kubernetes-backed (`04` I-12). | OPEN — store-specific key mapping must be verified with the installed ESO version (V-1, spike SP-15). |
| I-06-9 | GAP-17/V-13 (Model origin with `egressPolicyRefs`), V-3 placeholder contract, V-4/V-5 key Secret layout, V-9 trusted-proxy header remain unverified. | OPEN — spikes SP-01, SP-02, SP-03, SP-05 (`07` §6). |

Issues from the 2026-12-10 product-owner decisions (`00` §13; the canonical spike list in `07`
is updated by the later pass):

| ID | Issue | Status |
|---|---|---|
| I-06-10 | Storage changed to ConfigMaps (ADR-001): `owner-generation` annotation, finalizers on CRDs, `.status` targets. | RESOLVED — `owner-spec-hash` (§1.3), finalizers on object ConfigMaps (§1.4), status targets are status ConfigMaps (§8), namespaces `adc-objects`/`adc-status` (§1.1). |
| I-06-11 | Console invocation removed (`00` §13.6): §6 Webhook Receiver and §7 RuntimeClient mapping, console push callbacks, console JWT, SSE relay. | RESOLVED — §6 rewritten as the inbound path (proxy → agentgateway → kagent A2A), §7 reduced to caller documentation; GAP-16/GAP-22 and V-8 withdrawn; GAP-10/11/18 revised. |
| I-06-12 | **Inbound Auth Proxy deployable** (ADR-004): proposed as a separate deployable (own image, Deployment, ServiceAccount, Helm sub-chart) shipped by this project. | OPEN — product decision (separate deployable vs part of the console image/process; build vs adopt an existing proxy with a webhook-verification plugin). |
| I-06-13 | **Internal callers**: the internal base URL points at the proxy (§6.3), so in-cluster callers authenticate too. Alternative: internal base URL directly at the ingress Gateway with NetworkPolicy-only protection — but then kagent's unverified-JWT identity could be forged by any in-cluster caller. | OPEN — confirm (proposal: always through the proxy). |
| I-06-14 | **Inference through agentgateway** reverses the earlier ADR-003 scope (inference runtime-managed). Consequences: provider key moves to adc-egress; LLM routes become a dependency of every Runtime Agent; per-Model gateway keys added. | RESOLVED in design (§3.2); verification V-16…V-18; reasoning injection gated by Helm until GAP-01 is closed. |
| I-06-15 | **Thinking-block round trip** in the kagent harness (GAP-01): if Anthropic rejects tool-loop turns without the previous thinking blocks, reasoning effort cannot be enabled for the default harness until kagent preserves thinking blocks (upstream change) — the Claude harness profile would be the only option. | OPEN — spike; product decision if the spike fails. |
| I-06-16 | **`curl` not in stock harness images** (§5.2.1) although `00` §13.4 assumes it. | OPEN — fallback (b) image layer is ready to use; fallback (a) needs a kagent preparation hook (not found). |
| I-06-17 | Residual inconsistencies after the 2026-12-10 pass (`04` I-13, I-14, I-15, I-16, I-22): reveal ExternalSecret/Secret namespace listed as `adc-system` in §1.1 but `adc-secrets` in §3.1.1; `runtime.kagent.a2aBaseURL` still named in I-06-1 next to `a2aHost`/`a2aPort`; component still called "SecretWriter"; public edge Gateway not named; reasoning-disabled condition not marked as informational. | RESOLVED — reveal objects only in `adc-secrets` (§1.1, §3.1.1, `04` D-Q-23); `a2aHost`/`a2aPort` only (`a2aBaseURL` withdrawn, `04` §9.1); component renamed **Credential Store** / `CredentialStore` (`04` C5); public edge Gateway `adc-edge` in front of the proxy, `adc-ingress` behind it (§6, §6.1, `04` D-Q-27); `ReasoningDisabledByPlatform` informational, shown on the Model detail page (§3.2, §8, `02` UI-19). |
