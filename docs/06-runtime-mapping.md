# 06 — Runtime Mapping: console kinds → kagent + agentgateway + ESO

Status: draft for review. Console kinds and field names: `05-data-model.md`. Components
(controller core C6, Runtime Adapter C7, Credential Store C5 — `CredentialStore`, formerly
"SecretWriter"; the **Inbound Auth Proxy** C17, built by this project for the MVP, `00` §14.4;
the former Webhook Receiver C11 and RuntimeClient C10 are withdrawn because the console does
not invoke agents): `04-detailed-design.md` (to be aligned by the later pass). Decisions
followed: ADR-001…ADR-010 (`03-architecture-decisions.md`), including the 2026-12-10 rewrites
(`00` §13) and the **2026-12-10 r2–r5 revisions** (`00` §14–§17): new console kind **Endpoint**
(inbound; Connection outbound only), no Connector catalog, GitRepository as a thin shell over a
Connection, one harness for all Workers (this project's own image on the kagent Go ADK),
Model effort `default` only (superseded r6: per-model choices; the per-Model LLM route is withdrawn), no fan-out, Runtime Agent
id in the request path with verbatim pass-through, invocation mode chosen per request.

*Revised 2026-12-10 r6 (`00` §18, supersedes earlier rounds where they conflict):* effort
choices per model come from Helm `models.available[]` and map to the kagent ModelConfig effort
field where a provider has one (§3.2); the agentgateway LLM route is withdrawn **entirely**,
including the former future option (§3.2.1 withdrawn); inbound path caller → Inbound Auth Proxy
(auth only) → agentgateway → kagent, where the proxy forwards the rest of the path and the
query **verbatim to agentgateway** and agentgateway **rewrites** the request to kagent's
`POST /agents/{ns}/{name}` and drops the rest of the path and the query (§6); one or two
proxy instances (internal / external) configurable in Helm, one in the MVP; webhooks are
input-only (no result retrieval); open Endpoints sharing one identity is accepted (GAP-36
closed); inbound payload ≤ 1 MiB; A2A 1.0 names only; the proposed defaults A-01…A-13 of `09`
are accepted except where `00` §18 changes them, marked "(accepted 2026-12-10 r6)".

**Sources of runtime field names.** Every kagent and agentgateway field below is taken from
`research/kagent.md` (kagent `main` @ a7a377f2, `api.kagent.dev/v1alpha3`),
`research/kagent-harness.md` (kagent `main` @ 573be104, default "kagent" harness) and
`research/agentgateway.md` (agentgateway v1.8.1, `agentgateway.dev/v1alpha1`). Facts added in
r6 were verified in the same clones (`/tmp/kagent` @ 573be104, `/tmp/agentgateway` @ b6313bb)
and are cited as **[K573:path]** / **[A:path]**. Markers:

* **[K]** kagent research, **[KH]** kagent-harness research, **[A]** agentgateway research;
* **[K:path]** / **[A:path]** a fact verified on 2026-12-10 directly in the clones used by the
  research files (`/tmp/kagent` @ a7a377f2, `/tmp/agentgateway` @ b6313bb), cited by file
  path relative to the clone root (e.g. **[K:go/adk/pkg/models/anthropic_adk.go:64-117]**);
  **[K573:path]** a kagent fact verified in the clone at **573be104** (the commit of
  [KH]) during the r2–r5 update;
* **[GW]** standard Gateway API (`gateway.networking.k8s.io/v1` HTTPRoute/Gateway fields:
  `parentRefs`, `hostnames`, `rules[].name`, `matches[].path/method`, `filters` `URLRewrite` /
  `RequestHeaderModifier`, `backendRefs`, `status.parents[].conditions`) — agentgateway
  consumes Gateway API per [A] §1;
* **[ESO]** External Secrets Operator API (`external-secrets.io/v1` ExternalSecret:
  `secretStoreRef`, `target`, `data[].remoteRef.{key,property}`, `refreshInterval`,
  `target.template`, annotation `force-sync`). ESO is not covered by the research files; these
  fields are flagged for verification against the installed ESO version (V-1).
* **[DNS]** DNS automation (e.g. external-dns) and the ingress in front of the cluster
  (Cloudflare tunnel in dev, AWS API Gateway in the MVP; `00` §7) are **not covered by the
  research files**; everything about them is **proposed** and flagged (GAP-33, V-26, V-27).
* **VERIFY** marks a value or shape that the research does not pin down; each is listed in §12.

Where the console needs something these runtimes lack, it is called out as a **GAP** (§10).
Helm key names introduced here are **proposals**; `04` §9.1 owns the Helm values schema and
adopts or renames them in the later pass.

---

## 1. Namespaces, naming, ownership, garbage collection

### 1.1 Namespace strategy

| Namespace (Helm value, default) | Contents | Why |
|---|---|---|
| `adc-objects` (`namespaces.objects`) | Console-object ConfigMaps only (`05` §2.0; synced by ArgoCD) | Single source of truth, `05` §1.1. |
| `adc-status` (`namespaces.status`) | Status ConfigMaps written by the controller (`05` §2.4); not managed by ArgoCD | ConfigMaps have no status subresource (ADR-001). |
| `adc-system` (`namespaces.system`) | Console, controller, **Inbound Auth Proxy** instance(s) (separate Deployment per instance, ADR-004; one in the MVP, §6.1) and the routing-table ConfigMap `adc-inbound-routes`; ingress Gateways per Helm configuration (e.g. external `adc-edge`, internal `adc-internal`) and the generated **per-Endpoint ingress HTTPRoutes** `adc-ep-<e>-<side>` (§6.2); agentgateway inbound `Gateway adc-ingress` (behind the proxy), static `AgentgatewayBackend adc-kagent-a2a`, generated per-Runtime-Agent inbound `HTTPRoute`s and their path/query rewrite policies (§6.3); ExternalSecrets for **Endpoint** Credentials (shared secrets, bearer tokens) read by the proxy | Inbound-path components; the proxy reads Secrets only here. |
| `adc-secrets` (`namespaces.secrets`) | Canonical Credential Secrets and gateway-token Secrets written by the Credential Store (`04` C5), PushSecrets, short-lived reveal ExternalSecrets/Secrets `adc-reveal-<cred>` (§3.1.1, `04` D-Q-23) | Source for every ESO materialisation below (Kubernetes-backed store `secrets.storeRef`). |
| `adc-runtime` (`namespaces.runtime`) | kagent `Agent`, `AgentTemplate` (generated + the Helm default template), `ModelConfig`, `EgressPolicy`, prompt ConfigMaps, the single `Harness` `adc-kagent` (Helm-rendered), **inference Credential Secrets** (via ESO; *revised 2026-12-10 r3*, back from `adc-egress`), gateway-token Secrets (via ESO) | kagent references are **same-namespace only** ([K] §2 `template.ref`, `egressPolicyRefs`; §3 `apiKeySecret`; §5 data sources). Must be in kagent's `global.watchNamespaces` ([K] §8) — platform prerequisite. |
| `adc-egress` (`namespaces.egress`) | agentgateway egress `Gateway` (Helm-rendered), `HTTPRoute`s, `AgentgatewayBackend`s, `AgentgatewayPolicy`s for Connections and GitRepositories, their Credential Secrets and gateway-key Secrets (via ESO). *(Per-Model LLM routes and the provider key: Withdrawn 2026-12-10 r3; withdrawn entirely incl. as future option r6, `00` §18.2.)* | agentgateway Secret refs are local to the policy namespace ([A] §2 "LocalSecretKeyRef"). Separating it keeps external credentials out of the namespace where agents run. |

MVP: one target cluster, one runtime namespace (DM-Q-2).

### 1.2 Naming scheme for generated objects

`<w>` = Worker name (≤ 40), `<m>` = Model name (≤ 22), `<a>` = Runtime Agent id `<w>-<m>`
(≤ 63), `<c>` = Connection or GitRepository name, `<o>` = origin name (≤ 20), `<r>` = rule name,
`<cred>` = Credential name, `<p>` = Prompt name, `<e>` = Endpoint name (≤ 63), `<side>` =
`internal` | `external`.

| Generated object | Namespace | Name | One per |
|---|---|---|---|
| kagent `Agent` | adc-runtime | `<a>` | Runtime Agent |
| kagent `AgentTemplate` | adc-runtime | `<a>` | Runtime Agent (model differs per agent) |
| kagent `EgressPolicy` | adc-runtime | `<a>-egress` | Runtime Agent with ≥ 1 Connection/GitRepository |
| ESO `ExternalSecret` → `Secret` (gateway token) | adc-runtime | `<a>-gw-token` | Runtime Agent with egress |
| kagent `ModelConfig` | adc-runtime | `adc-model-<m>` | Model used by ≥ 1 Runtime Agent (*revised r2:* no `-claude` variant) |
| ESO `ExternalSecret` → `Secret` (per-Model gateway key) | — | **Withdrawn (2026-12-10 r3: LLM route withdrawn, §3.2)** | — |
| `AgentgatewayBackend` / `HTTPRoute` / `AgentgatewayPolicy` `adc-llm-<m>` | — | **Withdrawn (2026-12-10 r3: LLM route withdrawn; r6: no longer a future option either, `00` §18.2)** | — |
| `HTTPRoute` (inbound, agentgateway) | adc-system | `<a>-inbound` | Runtime Agent whose Worker subscribes to ≥ 1 enabled Endpoint; **one rule `ep-<e>` per subscribed enabled Endpoint** (§6.3) |
| `AgentgatewayPolicy` (inbound rewrite: drop extra path and query, *new r6*) | adc-system | `<a>-inbound-rewrite` | same as `<a>-inbound` (§6.3) |
| `AgentgatewayPolicy` (webhook mode enforcement + conversion + `202`, *new r6*) | adc-system | `<a>-ep-<e>-webhook` | (webhook Endpoint, Runtime Agent) subscription (§6.4) |
| `AgentgatewayPolicy` (inbound concurrency limit) | adc-system | `<a>-inbound-limits` | Runtime Agent of a Worker with `maxConcurrentInvocations` |
| `HTTPRoute` (Endpoint ingress, per side) | adc-system (or the namespace of the side's ingress Gateway, Helm) | `adc-ep-<e>-<side>` | (Endpoint, enabled side) whose Helm side configuration manages an ingress (§6.2); backend = the proxy instance serving that side |
| `ConfigMap` (Inbound Auth Proxy routing table) | adc-system | `adc-inbound-routes` | installation; **one entry per enabled Endpoint and one route per (Endpoint, Runtime Agent) subscription** (§6.5) |
| ESO `ExternalSecret` → `Secret` (Endpoint Credential) | adc-system | `adc-cred-<cred>` | Credential referenced by an Endpoint |
| Status `ConfigMap` | adc-status | `<kind>.<name>` | console object (`05` §2.4) |
| `ConfigMap` (prompt library) | adc-runtime | `adc-prompt-<p>` | Prompt referenced by ≥ 1 Worker |
| `ConfigMap` (Worker generated sections + inline text) | adc-runtime | `adc-worker-<w>` | Worker with ≥ 1 Runtime Agent |
| ESO `ExternalSecret` → `Secret` (Credential) | consumer ns | `adc-cred-<cred>` | (Credential, consumer namespace) |
| `AgentgatewayBackend` | adc-egress | `<c>-<o>` | origin of a used Connection/GitRepository |
| `HTTPRoute` | adc-egress | `<c>-<o>` | same |
| `AgentgatewayPolicy` (access) | adc-egress | `<c>-<o>-access` | same |
| `AgentgatewayPolicy` (credential) | adc-egress | `<c>-<o>-<r>-cred` | rule with a credentialBinding |
| ESO `ExternalSecret` → `Secret` (gateway keys) | adc-egress | `adc-gwkeys-<c>` | used Connection/GitRepository |

All names are ≤ 253 characters (DNS subdomain), which is the limit for these kinds
(`adc-ep-<e>-external` ≤ 7 + 63 + 9 = 79). Label values used below are ≤ 63 (Runtime Agent ids
are guaranteed ≤ 63 by DM-INV-02; Endpoint names ≤ 63). HTTPRoute rule names `ep-<e>` are
≤ 66 characters, within the Gateway API `SectionName` limit [GW]. Connection and GitRepository
names share one generated namespace (`<c>`); the console rejects a GitRepository whose name
equals a Connection name and vice versa (DM-INV-04).

### 1.3 Ownership labels and annotations (every generated object)

```yaml
metadata:
  labels:
    app.kubernetes.io/managed-by: adc-runtime-adapter
    console.adc.dev/owner-kind: Worker          # Worker|Model|Prompt|Connection|GitRepository|Credential|Endpoint
    console.adc.dev/owner-name: review
    console.adc.dev/runtime-agent: review-alpha       # only on per-agent objects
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
   key in `adc-gwkeys-<c>` and its routes in `adc-inbound-routes`; removing an Endpoint
   subscription deletes the `ep-<e>` rule of the Worker's `<a>-inbound` routes and the
   routing-table routes; FR-074).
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
  A["Runtime Agent review-alpha<br/>(kagent, ns adc-runtime)"] -- "HTTP + X-ADC-Gateway-Token (injected by kagent EgressPolicy)" --> G["agentgateway egress Gateway<br/>ns adc-egress :8080"]
  G -- "route /c/github-api-ro/api/... → strip prefix, check token, inject Bearer" --> GH["https://api.github.com"]
  G -- "route /c/widgets-repo/git/... → inject Basic" --> GIT["https://github.com"]
  A -. "inference: x-api-key = provider key (kagent ModelConfig apiKeySecret)" .-> LLM["https://api.anthropic.com<br/>(or Model endpoint)"]
```

* Each Runtime Agent's kagent `EgressPolicy` allows **only** the in-cluster gateway origin
  (HTTP allowed for in-cluster services, [K] §4) and injects that agent's gateway token.
* agentgateway: deny-by-default (unmatched request → 404, [A] §2), per-route API-key check
  (only agents of Workers attached to the Connection/GitRepository), per-rule credential
  injection, TLS origination to the real origin ([A] §2).
* *Revised 2026-12-10 r3 (`00` §15.4, ADR-003/ADR-008):* inference is **runtime-managed again**:
  kagent calls the provider directly with the Model's Credential (§3.2). *Revised r6 (`00`
  §18.2):* the per-Model LLM route through the egress Gateway is withdrawn **entirely** (no
  longer a future option); nothing is added on top of the kagent ModelConfig.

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
  # listener "llm" (port 8081) for per-Model LLM routes: Withdrawn (2026-12-10 r3; r6: no
  # future option either, 00 §18.2)
```

Generated routes attach with `parentRefs: [{name: adc-egress, sectionName: http}]` [GW] (the
§9 examples abbreviate this as `[{name: adc-egress}]`).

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
| `metadata.name` | `ExternalSecret.metadata.name`, `spec.target.name` [ESO] | `adc-cred-<cred>` | One per consumer namespace, created only where a consumer exists: **adc-runtime** (Model inference key, *revised 2026-12-10 r3:* back from adc-egress), **adc-egress** (Connection/GitRepository credential bindings), **adc-system** (Endpoint Credentials — webhook shared secrets and bearer tokens — read by the Inbound Auth Proxy, §6.5). |
| `spec.source.remoteRef.storeRef` | `spec.secretStoreRef.{kind,name}` [ESO] | copy; default Helm `secrets.storeRef` | |
| `spec.source.remoteRef.key` | `spec.data[].remoteRef.key` [ESO] | copy | |
| `spec.source.remoteRef.properties` | `spec.data[].remoteRef.property` [ESO] | `value` → key `value`; basic-auth → keys `username`, `password` (Secret keys are always the console names, whatever the provider property is called) | |
| `spec.source.remoteRef.version` | `spec.data[].remoteRef.version` [ESO] | copy if set | VERIFY V-1 |
| `spec.rotation.refreshInterval` | `spec.refreshInterval` [ESO] | copy | |
| `spec.valueVersion` | annotation `force-sync` on the ExternalSecret [ESO] | `"<valueVersion>"` | Forces an immediate refresh on rotation (UC-14). |
| binding `encoding: basic` | `spec.target.template.data` [ESO] | adds key `basic.<username>` = `b64enc(username ":" value)`; for basic-auth: key `basic` = `b64enc(username ":" password)` | agentgateway only prepends a prefix to a Secret value ([A] §2), so encoding is done by ESO templating. |
| `type: webhook-shared-secret` or `bearer-token` + `rotation.overlapSeconds` (Endpoint Credentials) | additional data key `previous` | copy property `previous` | The Inbound Auth Proxy accepts both values during the overlap (Q-13; applies to webhook secrets and bearer tokens). |
| `spec.type`, `generation`, flags, description | — | not mapped | Console-only. Generation runs in the Credential Store. |

Status back-mapping: ExternalSecret `Ready` condition [ESO] → `Credential.status.materializations[]`
and condition `SecretResolved`. kagent `ModelConfig.status.secretHash` ([K] §3) tracks the
inference Credential again (*revised r3*).

#### 3.1.1 Console read/write of credential values (ADR-005, `00` §13.8; mechanics to revisit)

| Operation | Objects (namespace `adc-secrets` unless noted) | Notes |
|---|---|---|
| Write (create / update / rotate / generate), `managed` and `existing` | CredentialStore writes Secret `adc-push-<cred>` (keys = console property names) and applies ESO `PushSecret adc-push-<cred>` [ESO] targeting `remoteRef.storeRef` / `remoteRef.key`, mapping each console key to the provider property named in `remoteRef.properties`; then bumps `valueVersion` (one commit, `05` §3.1). | For `existing` entries only the named properties are pushed; the PushSecret must not delete the remote entry when removed (ESO deletion/update policy fields: VERIFY V-1, GAP-29). Not used for a Kubernetes-backed store, where the CredentialStore writes the store Secret directly. |
| Read (reveal) | ESO `ExternalSecret adc-reveal-<cred>` → Secret `adc-reveal-<cred>`; the console API reads it on an audited reveal request (DM-INV-09) | Created on demand and deleted after the reveal (proposed, DM-Q-16) to avoid a permanent plaintext copy; refresh via `force-sync`. |
| Delete | `managed`: CredentialStore removes the provider entry (PushSecret deletion policy or provider API, GAP-29); `existing`: never deleted (DM-INV-24) | |

### 3.2 Model → kagent ModelConfig (+ inference Credential via ESO)

*Revised 2026-12-10 r3 (`00` §15.4, §16.1; ADR-003, ADR-008):* the per-Model agentgateway LLM
route, the per-Model gateway key, the Helm flag `runtime.kagent.reasoning.enabled` and the
condition `ReasoningDisabledByPlatform` are **withdrawn**; the Model maps to a kagent
`ModelConfig` whose API-key Secret is the Model's inference Credential materialised by ESO in
`adc-runtime`. Model names are free-form and admin-chosen (`00` §16.1); the adapter never
derives anything from them except the generated object names.

*Revised 2026-12-10 r6 (`00` §18.1, §18.2):* the Model's `effort` is chosen from `default` plus
the choices that Helm `models.available[]` lists for its (`provider`, `modelId`) (`05` §3.2.1,
DM-INV-41). `default` maps to **nothing** (the effort field is omitted). Other values map to
the provider's effort field where kagent's ModelConfig has one (table below). Inference is the
kagent ModelConfig + the API-key Secret materialised by ESO — **nothing is added** (no
agentgateway LLM route, also not as a future option).

| Console field | Runtime object / field | Transform | Notes |
|---|---|---|---|
| `metadata.name` | `ModelConfig.metadata.name` | `adc-model-<m>` | One per Model used by ≥ 1 Runtime Agent. *(The `adc-model-<m>-claude` variant: Withdrawn 2026-12-10 r2 — single harness, no Claude profile.)* |
| `spec.provider` | `ModelConfig.spec.provider` ([K] §3: enum `Anthropic, OpenAI, AzureOpenAI, Ollama, Gemini, GeminiVertexAI, AnthropicVertexAI, Bedrock, SAPAICore, Foundry, Mistral`) | `anthropic` → `Anthropic`; `openai` → `OpenAI` (*new r6*) | Further console providers map to other kagent enum values when added (additive, `05` §10.2). |
| `spec.modelId` | `ModelConfig.spec.model` | copy | Must be in `models.available[]` (DM-INV-41). |
| `spec.endpoint` | `anthropic`: `spec.anthropic.baseUrl`; `openai`: `spec.openAI.baseUrl` ([K573:go/api/v1alpha3/modelconfig_types.go:132, 213]) | copy; empty → field omitted (provider default) | kagent adds the base URL's origin (or the provider default origin) to the agent's egress destinations itself ([K:go/core/internal/translator/adkconfig/builder.go:295-316]); combination with `egressPolicyRefs`: GAP-17 / V-13. |
| `spec.credentialRef` | `ModelConfig.spec.apiKeySecret: adc-cred-<cred>`, `apiKeySecretKey: value` ([K] §3) + `ExternalSecret adc-cred-<cred>` in adc-runtime (§3.1) | — | kagent injects the value for the provider origin (Anthropic: `x-api-key`, [K:go/core/internal/translator/credentials.go:263-267], [K:go/core/internal/translator/adkconfig/model.go:146-160]). The key Secret lives in the runtime namespace (kagent refs are same-namespace, [K] §3). |
| `spec.effort` | per provider, see "Effort mapping per provider" below | `default` → field omitted | Validated before mapping (DM-INV-41); a value the adapter cannot map never reaches the adapter (Helm list validated against capability `effortValues`, §11). |
| `spec.maxTokens` | `anthropic`: `spec.anthropic.maxTokens`; `openai`: `spec.openAI.maxCompletionTokens` | copy | OpenAI: `maxCompletionTokens` (upper bound on output + reasoning tokens) because reasoning models reject the deprecated `maxTokens` ([K573:go/api/v1alpha3/modelconfig_types.go:224-238]; the two are mutually exclusive, `:209`). |
| `spec.parameters.temperature` / `topP` | `spec.anthropic.temperature` / `topP`; `spec.openAI.temperature` / `topP` | copy (strings) | |
| `spec.parameters.topK`, `promptCaching`, `cacheTTL` | `anthropic`: `spec.anthropic.topK` / `promptCaching` / `cacheTTL`; `openai`: — | copy / not mapped | OpenAIConfig has no such fields ([K573:go/api/v1alpha3/modelconfig_types.go:207-286]) → `Model.status.unappliedSettings`, `SettingsApplied=False, SettingNotSupportedByRuntime` (Model `Degraded`, still usable). |
| — | `spec.stream` | constant `true` | Harmless for all modes ([K] §3 default true). |
| flags, description | — | not mapped | |

**Effort mapping per provider** (kagent @ 573be104; "default" always omits the field):

| kagent provider | Effort field in ModelConfig | Values the adapter maps (capability `effortValues`) | Evidence | MVP |
|---|---|---|---|---|
| `OpenAI` | `spec.openAI.reasoningEffort` (enum `none, minimal, low, medium, high, xhigh`) → sent as `reasoning_effort` (Chat Completions) or `reasoning.effort` (Responses API, `apiFormat: responses`) | `default` (omit), `none`, `minimal`, `low`, `medium`, `high`, `xhigh` (copied 1:1) | [K573:go/api/v1alpha3/modelconfig_types.go:267-269, 292-296]; translator [K573:go/core/internal/translator/adkconfig/model.go:130-133]; runtime [K573:go/adk/pkg/models/openai_adk.go:236-237], [K573:go/adk/pkg/models/openai_responses.go:87-89]; [KH] Q2 | **offered** (console provider `openai`) |
| `Anthropic` | none — `AnthropicConfig` has `baseUrl, maxTokens, temperature, topP, topK, promptCaching, cacheTTL` only; the Go ADK never sets `thinking` / `output_config.effort` and drops thinking blocks | `default` | [K573:go/api/v1alpha3/modelconfig_types.go:129-193]; [KH] Q2, Q5; GAP-01 | `default` only until the upstream PR (below) |
| `AnthropicVertexAI` | none (`BaseVertexAIConfig` + `maxTokens`) | `default` | [K573:go/api/v1alpha3/modelconfig_types.go:49-99] | not offered (no console provider) |
| `AzureOpenAI` | none — `AzureOpenAIConfig` has `azureEndpoint, apiVersion, azureDeployment, temperature, maxTokens, topP, apiFormat`; the translator copies no effort | `default` | [K573:go/api/v1alpha3/modelconfig_types.go:298-333]; [K573:go/core/internal/translator/adkconfig/model.go:213-224] | not offered |
| `Gemini`, `GeminiVertexAI` | none — no thinking-budget / thinking-config field (`GeminiConfig`: `baseUrl, maxOutputTokens`; `GeminiVertexAIConfig`: sampling, `maxOutputTokens, candidateCount, responseMimeType`) | `default` | [K573:go/api/v1alpha3/modelconfig_types.go:75-91, 345-361] | not offered |
| `Bedrock` | no typed field; **raw** `spec.bedrock.additionalModelRequestFields` is forwarded as-is to Converse (doc example `{"thinking": {"type": "enabled", "budget_tokens": 16000}}`); thinking blocks are preserved and replayed | `default` (an effort → JSON mapping would be provider/model-specific and is unverified) | [K573:go/api/v1alpha3/modelconfig_types.go:368-376]; [KH] Q2 "Bedrock path"; [K573:go/adk/pkg/models/bedrock.go:273-275] | not offered (GAP-37) |
| `Ollama` | none — `spec.ollama.options` (string map) becomes the Ollama request `options`; Ollama's thinking switch is a top-level request field that kagent never sets | `default` | [K573:go/api/v1alpha3/modelconfig_types.go:334-344]; [K573:go/adk/pkg/models/ollama_adk.go:70-76]; [K573:go/adk/pkg/models/ollama.go:185-260] | not offered |
| `Mistral`, `SAPAICore`, `Foundry` | none | `default` | [K573:go/api/v1alpha3/modelconfig_types.go:101-126, 458-527] | not offered |

Consequences: with the kagent adapter, `models.available[].efforts[]` may list effort values
only for `openai` models; `anthropic` models list `[]` (dropdown shows `default` only). The
console start-up check rejects any other combination (DM-INV-41). Whether a given OpenAI model
accepts a given value (e.g. `none` or `xhigh`) is model-specific ([K573:go/api/v1alpha3/modelconfig_types.go:292-295]
"Supported values vary by model"); the installer lists only values the model accepts (V-31).

`status.unappliedSettings` (`05` §3.2) is empty for `anthropic` Models; for `openai` Models it
lists `topK`, `promptCaching`, `cacheTTL` when set.

**Upstream path for Anthropic effort values ([KH] Q2 "Smallest change", Q5; kagent @ 573be104).**
One kagent PR: (1) add `thinking` (`disabled|adaptive`) and `effort`
(`low|medium|high|xhigh|max`) to `v1alpha3.AnthropicConfig` (`modelconfig_types.go:129`);
(2) add them to proto `ADKAnthropic` (`proto/kagent/config/v1/adk.proto:139`) and map them in
`go/core/internal/translator/adkconfig/model.go:169-181` and `go/adk/pkg/agent/agent.go:346-356`;
(3) set `params.Thinking` (adaptive) and `params.OutputConfig.Effort` in
`applyAnthropicConfig` (`go/adk/pkg/models/anthropic_adk.go:107-117`), skipping sampling
parameters while thinking is on; (4) **in the same PR, preserve thinking blocks and replay
them with their signatures** — the Anthropic client drops `thinking`/`redacted_thinking`
blocks today (streaming `anthropic_adk.go:350-394`, non-streaming `:445-464`; request side
`:215-229` has no thought handling), while the Bedrock client shows the pattern
(`go/adk/pkg/models/bedrock.go:377-495, 663-712`). The SDK in use already has the types
(`anthropic-sdk-go v1.84.0`, [KH] Q2). When it lands, the adapter's capability `effortValues`
for `anthropic` gains `low, medium, high, xhigh, max`, the adapter maps them to the new
ModelConfig fields, and installers add them to the `efforts[]` of their Anthropic models. No
console object changes (the enum already contains the values, `05` §3.2).

#### 3.2.1 Future option: per-Model LLM route through agentgateway — Withdrawn

**Withdrawn (2026-12-10 r6: `00` §18.2 — inference calls are not routed through agentgateway;
kagent / agent-substrate already handle outgoing model calls and nothing is added on top of
kagent ModelConfig; this withdraws the route also as a "future option").** The verification
items V-16…V-18 stay withdrawn and are not re-openable through this section.

### 3.3 Prompt → kagent prompt-library ConfigMap

| Console field | Runtime | Transform | Notes |
|---|---|---|---|
| `metadata.name` | `ConfigMap.metadata.name` | `adc-prompt-<p>` | Label `kagent.dev/prompt-library: "true"` ([K] §5; it is a label, not an annotation). |
| `spec.text` | `ConfigMap.data.prompt` | trailing newlines trimmed | Included verbatim; included text is **not** re-rendered ([K] §5), so `{{` in user text is inert. |
| `spec.description` | annotation `console.adc.dev/description` | copy (truncated 256) | kagent has no prompt description ([K] §5); our own annotation is harmless. |
| `spec.format`, flags | — | not mapped | |

Generated only while ≥ 1 Worker with ≥ 1 Runtime Agent references the Prompt.

### 3.4 Connection → agentgateway (egress only)

*Revised 2026-12-10 r2 (`00` §14.1, §14.2):* Connection is **outbound only**; inbound moved to
the Endpoint kind (§3.7, §6). The `inbound.*`, `inbound.webhookIdMode` and `connectorRef` rows
are **withdrawn** (inbound → Endpoint; no Connector catalog).

| Console field | Runtime object / field | Transform | Notes |
|---|---|---|---|
| `egress.origins[o]` | `AgentgatewayBackend <c>-<o>`: `spec.static.{host,port}` ([A] §2) | parse origin; port default 443 | Generated only when ≥ 1 Runtime Agent uses `<c>`. |
| `origins[o].tls.sni` / default host | `AgentgatewayBackend.spec.policies.tls.sni` ([A] §2) | copy or host | TLS origination. |
| `origins[o].tls.caBundleRef` | `spec.policies.tls.caCertificateRefs` ([A] §2) | → materialised Credential | VERIFY V-6: ref target kind (Secret vs ConfigMap). |
| `origins[o].tls.insecureSkipVerify` | `spec.policies.tls.insecureSkipVerify` ([A] §2) | copy | Dev only. |
| `origins[o]` | `HTTPRoute <c>-<o>`: `parentRefs: [{name: adc-egress, sectionName: http}]` [GW] | — | No `hostnames` (path-prefix scheme). |
| `rules[r]` | `HTTPRoute.spec.rules[]` with `name: <r>` [GW] | one `matches[]` entry per method: `path {type: PathPrefix|Exact, value: /c/<c>/<o><path>}`, `method` | Rule names allow per-rule policies via `sectionName` ([A] §1). |
| `rules[r].pathMatch/path` | `filters[]: URLRewrite {hostname: <host>, path: ReplacePrefixMatch <path> | ReplaceFullPath <path>}` [GW] | Prefix `/` → `ReplacePrefixMatch: /` | |
| (always) | `filters[]: RequestHeaderModifier {remove: [X-ADC-Gateway-Token]}` [GW] | | §2.4 step 4. |
| `rules[r]` | `backendRefs: [{group: agentgateway.dev, kind: AgentgatewayBackend, name: <c>-<o>}]` ([A] §2) | | |
| `rules[r].credentialBinding` | `AgentgatewayPolicy <c>-<o>-<r>-cred`: `targetRefs [{kind: HTTPRoute, name: <c>-<o>, sectionName: <r>}]`, `backend.auth.secretRef {name: adc-cred-<cred>, key}`, `backend.auth.location.header {name, prefix}` ([A] §2) | `key` = `value` (encoding none) / `basic.<user>` / `basic`; `prefix` = format text before `{{value}}` | Per-rule credential ([A] §2 "per-route credentials"). `in: query` → query `location` (VERIFY V-7; GAP-13). |
| attached Workers' Runtime Agents | `AgentgatewayPolicy <c>-<o>-access`: `traffic.apiKeyAuthentication {secretRef: adc-gwkeys-<c>, location: header X-ADC-Gateway-Token}` ([A] §3) + `ExternalSecret adc-gwkeys-<c>` | keys = Runtime Agent ids | §2.4. |
| `description` | — (prompt only) | copied into the generated `connections` prompt section (§5.2) | |
| flags | — | not mapped | |

### 3.5 GitRepository → its Connection-shaped egress + clone instructions

*Revised 2026-12-10 r2 (`00` §14.3):* a GitRepository is a **thin shell over a Connection**: its
own `egress` (same `EgressSpec` as a Connection, `05` §3.4) is translated **exactly like a
Connection** with the §3.4 table (`<c>` = GitRepository name), and the GitRepository adds only
the clone instructions. Withdrawn (2026-12-10 r2): access modes (`ro-git`, `ro-api`,
`rw-branch`) and the rules derived from them (`DeriveGitEgress`, `extraRules`),
`defaultBranch`, `branchPrefixTemplate` and every `kagent/<worker>/…` branch convention;
per-Runtime-Agent `git.<c>.<m>` keys.

| Console field | Runtime | Transform | Notes |
|---|---|---|---|
| `egress.*` | same objects as §3.4 (`AgentgatewayBackend <c>-<o>`, `HTTPRoute <c>-<o>`, `AgentgatewayPolicy <c>-<o>-access` / `-<r>-cred`, `ExternalSecret adc-gwkeys-<c>`, `adc-cred-<cred>` in adc-egress) | §3.4 | Git smart-HTTP needs the routes the admin lists (e.g. `info/refs` GET, `git-upload-pack` POST; `git-receive-pack` POST only if pushing is intended). |
| `url` | `status.gatewayCloneUrl` = `<runtime.egressGateway.baseUrl>/c/<c>/<o><path of url>` where `<o>` is the origin that contains `url` (`05` §3.4 CEL rule) | console | Used in the instructions. |
| `cloneInstructions.directory`, `cloneInstructions.template` | key `git.<c>` in ConfigMap `adc-worker-<w>` (one per Worker, identical for all its Runtime Agents), included in each AgentTemplate `systemPrompt` | console template rendering (§5.2) | MVP workaround (FR-112). Assumes `git` in the harness image (present, §5.2.1). |
| (save of a GitRepository whose rules allow `git-receive-pack`) | — | console UI reminder only | `00` §13.9 reminder kept (`00` §14.2): configure branch rules / token scope in the repository; nothing is enforced by the console or the routes. |
| (future) | `Agent.spec.workspace.repositories[]` `{url, ref, credentialRef}` ([K] §4) | §5.4 | Not used in MVP: max 1 repo, no fetch at session start (GAP-04). |

### 3.6 Worker → kagent Agent / AgentTemplate / EgressPolicy (per Model) + inbound routes

| Console field | Runtime field | Transform | Notes |
|---|---|---|---|
| `metadata.name` × `modelRefs[m]` | `Agent.metadata.name`, `AgentTemplate.metadata.name` | `<w>-<m>` (Runtime Agent id) | FR-071; e.g. `review` × [`alpha`, `beta`] → `review-alpha`, `review-beta` (`00` §16.2). |
| `modelRefs[m]` | `AgentTemplate.spec.modelConfig.name` ([K] §2) | `adc-model-<m>` | |
| (default template) | all `AgentTemplate.spec` fields not owned by the console (`tools`, `skills`, `plugins`, `outputSchema*`) | copied from the single default AgentTemplate (§3.6.1) | Platform-configured MCP tools and Skills (`00` §13.2); not editable in the console. |
| `description` | `AgentTemplate.spec.description` ([K] §2) | copy | |
| `systemPrompt[]` | `AgentTemplate.spec.promptTemplate.dataSources[]` + `spec.systemPrompt` with `{{include "<cm>/<key>"}}` lines ([K] §5) | §5.1 | Inline text goes to ConfigMap `adc-worker-<w>`, never literally into `systemPrompt` (template-injection safety). |
| (generated sections) | keys `connections`, `git.<c>` in `adc-worker-<w>` | §5 | |
| (Helm `runtime.kagent.harness.name`, proposed key; default `adc-kagent`) | `Agent.spec.harnessRef.name` ([K] §2, **immutable**) | constant for all Workers | *Revised 2026-12-10 r2 (`00` §14.5, §15.5):* **one harness for all Workers**, set in Helm; the Harness object is rendered by the chart with this project's own image (§5.2.1). The Worker has no harness field. Because the name is stable, an image change updates the Harness spec only and never recreates Agents. `runtime.harnessProfile` and the per-Worker override: **Withdrawn (2026-12-10 r2: harness override not in MVP)**. |
| `runtime.templateProfile` | — | — | **Withdrawn (2026-12-10: replaced by the default AgentTemplate, `00` §13.2).** |
| — | `Agent.spec.template.ref.name` ([K] §2) | `<a>` | Separate AgentTemplate (not `inline`) so the template revision is inspectable and diffable on its own. |
| `connectionRefs`, `gitRepositoryRefs` | `Agent.spec.egressPolicyRefs: [{name: <a>-egress}]` ([K] §2, max 16) | one EgressPolicy with one destination (gateway) | Omitted if the Worker has no Connections/GitRepositories (deny-all except the model origin kagent derives itself, GAP-17). |
| same | key `<a>` in `adc-gwkeys-<c>` for each used `<c>` | §2.4 | |
| `endpointRefs[e]` (*new 2026-12-10 r2*, `05` §3.6) | rule `ep-<e>` in agentgateway `HTTPRoute <a>-inbound` (adc-system) for every enabled `<e>`; route entries `(<e>, <a>)` in the proxy routing table `adc-inbound-routes` | §6.3, §6.5 | One route per (Endpoint, Runtime Agent) subscription; nothing in kagent ([K] §6: no inbound trigger). A disabled Endpoint produces no rule and no route entry (404 at the proxy). |
| `endpointRefs[e]` × enabled sides | `Worker.status.runtimeAgents[].endpointUrls[]` `{endpoint, type, modes, internal, external, disabled, routed}` | `<side base URL>/<e>/<a>` (§6.6) | Shown per Runtime Agent and subscribed Endpoint (UC-18). |
| `connectionRefs[inbound]`, `invocationMode` | — | — | **Withdrawn (2026-12-10 r2/r4: inbound moved to Endpoint; the Worker has no invocation-mode setting — the caller picks the mode per request, §7).** |
| `maxConcurrentInvocations` | `AgentgatewayPolicy <a>-inbound-limits`: `traffic.rateLimit.concurrency` ([A] §8) targeting `HTTPRoute <a>-inbound` | value copied | Applies across all Endpoints of that Runtime Agent. Field shape VERIFY V-22; GAP-10. |
| flags | — | not mapped | |

#### 3.6.1 Default AgentTemplate (platform MCP tools and Skills) and the merge rule

*New (2026-12-10, `00` §13.2, ADR-008); revised r2: a **single** default template (single
harness).* MCP tools and Skills are preset by the platform and are not editable in the console.
kagent has no template inheritance: `Agent.spec.template` is exactly one of `inline` / `ref`,
and AgentTemplateSpec has no base/extends field ([K] §2; grep `extends|inherit|base` in
[K:go/api/v1alpha3/agenttemplate_types.go] finds none). The adapter therefore merges:

* **Source:** the default AgentTemplate named by Helm `runtime.kagent.defaultTemplate.name`
  (proposed key, default `adc-default-kagent`), rendered by the console Helm chart from values
  (`runtime.kagent.defaultTemplate.spec`, proposed; `04` owns the schema) into `adc-runtime` —
  same namespace as the generated templates, because `RemoteMCPServer` refs, prompt data
  sources and template refs are same-namespace ([K] §2, §5). Any `RemoteMCPServer` it
  references is platform-provided in `adc-runtime`. *(The per-harness-profile map
  `runtime.kagent.harnessProfiles.<profile>.template` / `defaultTemplates.<name>`: Withdrawn
  2026-12-10 r2.)*
* **Merge rule** (generated `AgentTemplate <a>` = default spec, then console fields applied):

| AgentTemplateSpec field ([K] §2) | Owner | Rule |
|---|---|---|
| `modelConfig` | console | always `adc-model-<m>`; a value in the default is ignored |
| `description` | console | Worker `description`; default used only if the Worker has none |
| `systemPrompt` / `systemPromptFrom` | console | always the generated include lines (§5.1); a default `systemPrompt`/`systemPromptFrom` is ignored and reported as warning `DefaultTemplateFieldIgnored` on the Worker (platform-wide instructions belong in a Prompt that admins attach, or in a Skill) |
| `promptTemplate.dataSources` | both | default's entries first (kept verbatim, available e.g. to Skills), then the console's entries; aliases must not collide (console aliases are `adc-…`); total ≤ 20 → DM-INV-21 uses D = number of default entries |
| `tools`, `skills`, `plugins` | platform | copied verbatim from the default; never changed by the console (listed read-only on the Worker page, proposed) |
| `outputSchema` / `outputSchemaFrom` / `outputSchemaStrict` | platform | copied verbatim |
| any field added by a later kagent version | platform | copied verbatim (the adapter copies unknown fields as raw JSON) |

* **Change propagation:** the adapter watches the default template; a change regenerates every
  dependent AgentTemplate (new kagent revision; no Agent recreation).
* **Egress for tools/skills:** MCP servers and skill sources (OCI/git/S3) the default template
  references must be reachable by the agent. kagent adds the URLs of MCP tools (HTTP and SSE)
  to the agent's egress destinations itself
  ([K:go/core/internal/translator/adkconfig/builder.go:295-302]); for skill/plugin sources
  (fetched at preparation) and for the combination with `egressPolicyRefs` this is not
  verified — GAP-28.

### 3.7 Endpoint → ingress per side + Inbound Auth Proxy routing table + agentgateway rules

*New 2026-12-10 r2–r5 (`00` §14.1, §15.1–§15.3, §17; `05` §3.8; ADR-004).* Nothing in kagent:
kagent has no inbound trigger ([K] §6); every Endpoint call ends as an A2A request on the
kagent A2A listener (§6).

| Console field | Runtime object / field | Transform | Notes |
|---|---|---|---|
| `metadata.name` | path segment `<e>` in every URL; proxy table `endpoints[].name`; agentgateway rule name `ep-<e>` and match `PathPrefix /<e>/<a>` | copy | Reserved names (`healthz`, `livez`, `readyz`, `metrics`) are rejected by the console (DM-INV-39) because the proxy serves them on its own listeners. |
| `spec.type` | proxy table `endpoints[].type`; for `webhook`: `AgentgatewayPolicy <a>-ep-<e>-webhook` on each subscriber's rule `ep-<e>` (§6.4) | `open`/`bearer-token` → modes `[async, sync, sync-streaming]` (no extra policy); `webhook` → `[async]`, input-only | *Revised r6:* authentication in the proxy; mode enforcement and webhook conversion in agentgateway (§6.4, `00` §18.3). |
| `spec.credentialRef` | `ExternalSecret adc-cred-<cred>` in **adc-system** (§3.1) → proxy table `endpoints[].credentialSecret: adc-cred-<cred>` (keys `value`, `previous`) | — | Absent for `open`. The proxy reads only Secrets in adc-system. Kept while the Endpoint is disabled, for fast re-enable (A-07, accepted 2026-12-10 r6). The Credential is selected, never created here (`00` §18.7). |
| `spec.internal` / `spec.external` | per enabled side: ingress `HTTPRoute adc-ep-<e>-<side>` on the side's ingress Gateway (if the Helm side config manages an ingress) with the **proxy instance serving that side** as backend + DNS record in the side's zone (if it manages DNS) (§6.2); proxy table `endpoints[].sides` | `true` → generated; `false` → removed | Neither set → **disabled**: no ingress route, no proxy entry, no agentgateway rules; every URL answers 404 at the proxy (UC-20). `external` requires `inbound.external.baseUrl` (DM-INV-37). Create-time values come from Helm `defaults.endpoint` (`05` §2.2.1). |
| `spec.webhook.signature` | proxy table `endpoints[].webhook.signature {algorithm, header, prefix}` | copy | HMAC-SHA256 over the raw body (FR-172); the signature header is stripped by the proxy. |
| `spec.webhook.deliveryIdHeader` | — (MVP) | not mapped | *Revised r6:* dedupe is stateful and not expressible in agentgateway; a redelivery creates a new task (GAP-38). Used only with the proxy fallback (I-06-26). |
| `spec.webhook.payload.{includeHeaders, preamble, maxBodyBytes}` | `includeHeaders`, `preamble` → CEL string literals in the body expression of `AgentgatewayPolicy <a>-ep-<e>-webhook` (§6.4) and `includeHeaders` → proxy table `webhook.forwardHeaders`; `maxBodyBytes` → proxy table `webhook.maxBodyBytes` | copy; `maxBodyBytes` ≤ Helm `inbound.proxy.maxBodyBytes` ≤ 1 MiB (DM-INV-40, `00` §18.8) | Builds the A2A 1.0 input message in agentgateway. `includeHeaders` never contains authentication headers (DM-INV-42, A-05 accepted 2026-12-10 r6). |
| `spec.webhook.externalConfigUrl` | — | not mapped | Console reminder link on rotation only. |
| subscribers (`Worker.spec.endpointRefs` containing `<e>`) × their Runtime Agents | proxy table `routes[] {endpoint: <e>, runtimeAgent: <a>, worker: <w>, upstreamPath: /<e>/<a>}`; rule `ep-<e>` in `HTTPRoute <a>-inbound` and its entry in `AgentgatewayPolicy <a>-inbound-rewrite` | one per (Endpoint, Runtime Agent) | Created only for Runtime Agents whose kagent `Agent` exists. |
| (derived) | `Endpoint.status.sides[]`, `subscribers[]`, `proxyConfigHash`, conditions | §8 | |
| description, flags | — | not mapped | |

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

    {{include "adc-worker-<w>/git.<repo>"}}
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
Use curl for HTTP requests (jq is available for JSON).

- github-api-ro: Read-only GitHub REST API for acme/widgets (issues, PRs, contents)
  Base URL: http://adc-egress.adc-egress.svc.cluster.local:8080/c/github-api-ro/api  (= https://api.github.com)
  Allowed: GET, HEAD /repos/acme/widgets/…; GET /rate_limit
```

`git.<c>` (one per GitRepository the Worker uses; identical for all its Runtime Agents) —
rendered from the GitRepository's clone-instructions template (Helm default
`gitRepositories.cloneInstructionsTemplate` below; overridable per GitRepository, `05` §3.4).
Variables: `.Name .CloneURL .Directory .GatewayHeaderName .GatewayHeaderPlaceholder`
(*revised 2026-12-10 r2:* `.DefaultBranch`, `.AccessMode`, `.BranchPrefix` withdrawn). The
clone follows the remote's default branch (`origin/HEAD`).

```text
## Git repository {{.Name}} (system-generated)
Before working on this repository, make sure you have an up-to-date clone in {{.Directory}}:
  if [ -d {{.Directory}}/.git ]; then
    git -C {{.Directory}} fetch origin && git -C {{.Directory}} remote set-head origin --auto && git -C {{.Directory}} checkout --detach origin/HEAD
  else
    git -c http.extraHeader="{{.GatewayHeaderName}}: {{.GatewayHeaderPlaceholder}}" clone {{.CloneURL}} {{.Directory}}
    git -C {{.Directory}} config http.extraHeader "{{.GatewayHeaderName}}: {{.GatewayHeaderPlaceholder}}"
  fi
```

This template is evaluated by the **console** (Go `text/template`) when generating the
ConfigMap; the output contains no template syntax and is included verbatim by kagent. Whether
an agent may push is decided only by the routes the admin configured on the GitRepository
(`git-receive-pack`) and by the token's scope and repository branch rules; the console shows
the `00` §13.9 reminder when such a GitRepository is saved (`00` §14.2). *(The `rw-branch`
branch convention `kagent/<worker>/…` and its instructions: Withdrawn 2026-12-10 r2 — Workers
do not get their own branches.)*

#### 5.2.1 Agent tools: this project's harness image (`00` §15.5)

*Revised 2026-12-10 r3 with [KH] (kagent @ 573be104).* Verified facts:

| Item | Finding | Evidence |
|---|---|---|
| Built-in tools of the kagent (Go ADK) harness | `read_file`, `write_file`, `edit_file`, `list_files`, `grep_file`, `bash`, `ask_user`. **No built-in HTTP/fetch tool**; HTTP only via the shell or MCP tools. Bash is on by default (`config.runtimeDefaults.builtinTools.disableBash`). | [KH] Q3; [K573:go/adk/pkg/tools/builtin.go:145-284], [K573:go/adk/pkg/tools/ask_user.go:41] |
| Where the shell runs | Same container as the harness, `bash -c` in `/data/workspace`; sees exactly the image's binaries. | [KH] Q3; [K573:go/adk/pkg/tools/command.go:97-108] |
| Stock image `golang-adk` | Alpine; `apk add bash ca-certificates git`; runs as `USER 65532:65532`. Present: `git`, `bash`, BusyBox `wget` (HTTPS via `ssl_client`), `awk`, `sed`, `base64`. **Absent: `curl`, `jq`, `python3`, `openssl`.** | [KH] Q1, Q3; [K573:go/Dockerfile:31-37, 45-46] |
| Installing at runtime | `apk add` fails (non-root UID 65532; inferred, not tested). | [KH] Q3 |
| Pre-snapshot install hook | **None.** Golden preparation only checks out `workspace.repositories[0]`; "dependency installation, setup scripts … are not implemented". | [KH] Q4; [K573:docs/architecture/workspace-sources.md:131-132] |
| Custom image | `Harness.spec.workload.image` (digest-pinned) is supported by all harnesses and chosen over the built-in image. | [KH] Q4; [K573:go/api/v1alpha3/harness_types.go:110-117], [K573:go/core/internal/translator/images.go:10-11] |
| Version coupling | A mismatched controller/ADK version is unsupported → rebuild per kagent release. | [KH] Q4; [K573:docs/architecture/process-configuration.md:245-249] |

**Decision (`00` §15.5, ADR-008):** this project builds its own harness image and the Helm chart
sets it on the single Harness `adc-kagent` (Helm `runtime.kagent.harness.image`, proposed key):

```dockerfile
FROM ghcr.io/kagent-dev/kagent/golang-adk@sha256:<digest of the kagent release in use>
USER root
RUN apk add --no-cache curl jq
USER 65532:65532
```

Pinned by digest, rebuilt and re-pinned with every kagent upgrade (V-28). The generated
instructions may therefore name `curl` and `jq`. *(Fallback (a) "preparation step":
Withdrawn 2026-12-10 r3 — no hook exists, [KH] Q4. The image layer, formerly fallback (b), is
now the decided approach.)*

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
  <remote default branch, or a ref chosen by the adapter>, credentialRef: {name: adc-cred-<cred>, key: <full Authorization header
  value>}}` ([K] §4: the Secret key holds the full header value — ESO template produces
  `Basic …`).
* Ongoing fetch/push still needs gateway egress ([K] §4), so the gateway routes stay; only the
  clone part of `git.<c>` disappears (a shorter "repository is at /data/workspace/…" section
  remains).
* Console objects do not change (FR-114); the switch is an adapter capability flag
  (`workspaces: multi`), and because Agent changes may recreate snapshots, the switch is gated
  behind an admin action (§10 GAP-04).

---

## 6. Inbound path: Endpoint → ingress → Inbound Auth Proxy → agentgateway → kagent A2A (ADR-004, ADR-006)

*Rewritten 2026-12-10 r2–r5 (`00` §14.1, §14.4, §15.1–§15.3, §17; `02` FR-170…FR-187).* The
console does not invoke agents and is not on this path. Every call into a Runtime Agent arrives
through an **Endpoint** (`05` §3.8) at

`<base-url>/<endpoint-name>/<runtime-agent-id>[<rest>][?<query>]`, runtime-agent-id = `<w>-<m>`

where `<base-url>` is the internal or external base URL from Helm (one per side enabled on the
Endpoint). The path selects **exactly one** Endpoint and **one** Runtime Agent (no fan-out).

*Revised 2026-12-10 r6 (`00` §18.3):* every call, **internal and external**, goes caller →
**Inbound Auth Proxy** (authentication only; replaced by an API gateway after the MVP) →
**agentgateway** (processes the full URL path and query string and performs any further
actions) → **kagent controller**. The proxy passes `<rest>` and `<query>` **verbatim to
agentgateway** (it must support them although the MVP uses none — they are for later use by
agentgateway); **agentgateway does not pass them to kagent**: it rewrites the request into a
correct kagent A2A 1.0 request `POST /agents/<runtime-namespace>/<a>` (the Endpoint is not a
kagent concept and is removed in the rewrite) and drops the extra path and the query (§6.3).
This replaces the r3 "verbatim to the Runtime Agent" rule (`00` §15.3; A-01 changed, GAP-34
resolved).

```mermaid
flowchart LR
  X["External caller<br/>(webhook sender / A2A client)"] -- "https://api.example.com/&lt;e&gt;/&lt;a&gt;…" --> T["Cloudflare tunnel (dev) /<br/>AWS API Gateway (MVP)<br/>(platform, GAP-33)"]
  T --> EG["external ingress Gateway adc-edge<br/>HTTPRoute adc-ep-&lt;e&gt;-external"]
  CI["Internal caller"] -- "https://agents.internal.example.com/&lt;e&gt;/&lt;a&gt;…" --> IG["internal ingress Gateway (Helm)<br/>HTTPRoute adc-ep-&lt;e&gt;-internal"]
  EG -- ":8081 (external listener)" --> P["Inbound Auth Proxy adc-inbound<br/>(one instance in the MVP; optional<br/>separate internal/external instances)<br/>ns adc-system<br/>auth only: 404 / 401 / 413;<br/>identity endpoint:&lt;e&gt;"]
  IG -- ":8080 (internal listener)" --> P
  P -- "/&lt;e&gt;/&lt;a&gt;&lt;rest&gt;?&lt;query&gt; (verbatim)" --> I["agentgateway Gateway adc-ingress<br/>HTTPRoute &lt;a&gt;-inbound, rule ep-&lt;e&gt; (POST)<br/>+ policy &lt;a&gt;-inbound-rewrite<br/>(+ webhook policy: 400 / convert → SendMessage / 202)"]
  I -- "rewrite → POST /agents/adc-runtime/&lt;a&gt;<br/>(&lt;rest&gt; and &lt;query&gt; dropped)" --> K["kagent A2A listener :8083<br/>POST /agents/{ns}/{name} (A2A 1.0 JSON-RPC)"]
  K --> RA["Runtime Agent &lt;a&gt;"]
```

### 6.1 Static objects (Helm chart) and proposed Helm keys

| Object | Namespace | Content | Evidence |
|---|---|---|---|
| Inbound Auth Proxy instance(s): per entry of `inbound.proxy.instances[]` a `Deployment` + `Service <name>` (shared `ServiceAccount`) | adc-system | built by this project, separate deployable (`00` §14.4, FR-185); **one instance in the MVP** (`adc-inbound`, serving both sides); the values may configure **two instances, internal and external** (`00` §18.3), each serving exactly one side. Service ports: one listener per side it serves (`internal` 8080, `external` 8081, so the proxy knows the side) and `ops` 9090 (`/healthz`, `/readyz`, `/metrics`, `/status` — proposed); RBAC: get/watch ConfigMap `adc-inbound-routes` and Secrets `adc-cred-*` in adc-system only | — |
| Ingress Gateways per side | per Helm | the platform's or chart-rendered Gateway API `Gateway`s named in `inbound.<side>.ingress.gateway` (e.g. external `adc-edge`; internal e.g. `adc-internal`); must allow routes from adc-system | [GW]; mechanics GAP-33 |
| `Gateway adc-ingress` | adc-system | `gatewayClassName: agentgateway`, listener `http` port 8080, routes from Same namespace; reachable only from the proxy instances (NetworkPolicy, platform). **No** `AgentgatewayPolicy` with `frontend.http.normalize` on it (normalisation is opt-in; the full received path and query must stay available to agentgateway policies, `00` §18.3) | [A] §1; [A:controller/api/v1alpha1/agentgateway/agentgateway_policy_types.go:681, 785, 857-878] |
| `AgentgatewayBackend adc-kagent-a2a` | adc-system | `spec.a2a: {host: <runtime.kagent.a2aHost>, port: 8083}` — A2A backend type (A2A-aware handling; agent-card URL rewriting if a card rule is added later, I-06-23) | [A] §5; [A:controller/api/v1alpha1/agentgateway/agentgateway_backend_types.go:136-146]; kagent listener [K] §6 |
| `HTTPRoute adc-webhooks` (static webhook route) | — | **Withdrawn (2026-12-10 r2: replaced by per-Endpoint ingress routes, §6.2)** | — |

The kagent controller Service sets no `appProtocol` ([K:helm/kagent/templates/controller-service.yaml:21-25]),
so the A2A behaviour is selected with the explicit `a2a` backend. kagent `config.gateway.publicUrl`
stays the platform's choice ([K] §6).

Helm keys used by this section (**proposed**; `04` §9.1 owns the schema and adopts them in the
later pass, I-06-20; they replace `endpoints.agents.*`, `endpoints.webhookExternalURL` and
`webhooks.defaultId`):

```yaml
inbound:
  internal:                                   # required (02 FR-144)
    baseUrl: https://agents.internal.example.com
    ingress:                                  # optional; absent = baseUrl points at the proxy Service directly (A-13, accepted r6)
      gateway: {name: adc-internal, namespace: adc-system, sectionName: https}
      hostname: agents.internal.example.com
    dns: {provider: external-dns, zone: internal.example.com}   # internal DNS zone; absent/none = NotManaged
  external:                                   # optional (02 FR-141); required for Endpoints with external: true
    baseUrl: https://api.example.com
    ingress:
      gateway: {name: adc-edge, namespace: adc-system, sectionName: https}
      hostname: api.example.com
    dns: {provider: external-dns, zone: example.com}
  proxy:                                      # settings shared by all proxy instances
    maxBodyBytes: 1048576                     # inbound payload limit, all Endpoint types; ≤ 1 MiB (00 §18.8, DM-INV-40)
    identityHeader: <VERIFY V-9>              # header carrying the trusted-proxy JWT to kagent
    webhook:
      acceptTimeout: 5s                       # A-02 (accepted 2026-12-10 r6), §6.4
      dedupeWindow: 10m                       # delivery-id cache window (proposed)
    instances:                                # new r6 (00 §18.3): one or two; every enabled side served by exactly one
    - name: adc-inbound                       # MVP default: one instance serving both sides
      sides: [internal, external]
      replicas: 2
      ports: {internal: 8080, external: 8081, ops: 9090}
    # Two-instance alternative (post-MVP or where the internal side must be isolated):
    # - {name: adc-inbound-internal, sides: [internal], replicas: 2, ports: {internal: 8080, ops: 9090}}
    # - {name: adc-inbound-external, sides: [external], replicas: 2, ports: {external: 8081, ops: 9090}}
```

Validation of `inbound.proxy.instances` (chart schema / console start-up, proposed): 1–2
entries; names unique DNS labels; `sides` non-empty and each side listed by exactly one
instance; a side listed must have `inbound.<side>.baseUrl`; each instance has a port for each
side it serves. The DNS zone of a side (`inbound.<side>.dns.zone`) is independent of the
instance, so the internal side can use a different zone in both layouts. *(Replaces the
single-instance keys `inbound.proxy.service` / `inbound.proxy.ports` of the final pass,
I-06-24.)*

`<basePath>` below is the path component of a side's `baseUrl` (empty in the examples). Both
sides may have different base paths; the proxy strips the side's base path before parsing.

### 6.2 Generated per (Endpoint, enabled side): ingress route and DNS

For each Endpoint `<e>` and each side whose flag is set and whose Helm side config has an
`ingress`, the adapter generates (owner-kind `Endpoint`):

```yaml
apiVersion: gateway.networking.k8s.io/v1
kind: HTTPRoute
metadata:
  name: adc-ep-<e>-<side>
  namespace: adc-system
  labels: {app.kubernetes.io/managed-by: adc-runtime-adapter, console.adc.dev/owner-kind: Endpoint, console.adc.dev/owner-name: <e>, console.adc.dev/adapter-version: "1"}
spec:
  parentRefs: [{name: <inbound.<side>.ingress.gateway.name>, namespace: <…namespace>, sectionName: <…sectionName>}]
  hostnames: [<inbound.<side>.ingress.hostname>]
  rules:
  - name: endpoint
    matches: [{path: {type: PathPrefix, value: <basePath>/<e>}}]   # segment-wise [GW]: /github does not match /github2
    backendRefs: [{name: <instance serving <side>>, port: <its ports.<side>>}]   # no rewrite: path and query reach the proxy as received
```

* **DNS (A-12, accepted 2026-12-10 r6; mechanics still to verify, GAP-33):** the hostname is per side, not per Endpoint (all Endpoints share
  `<base-url>`), so one DNS record per side hostname serves every Endpoint. With
  `dns.provider: external-dns`, external-dns (Gateway API HTTPRoute source) publishes
  `spec.hostnames` of the generated routes into `dns.zone`; the record exists while ≥ 1
  enabled Endpoint has the side and is removed with the last route (external-dns `sync`
  policy). Not covered by the research files: external-dns source/annotations and how a record
  is created for an AWS API Gateway custom domain or a Cloudflare tunnel hostname are to be
  verified (V-26). Without `dns` the state is `NotManaged`.
* **In front of the external ingress** (`00` §7): Cloudflare tunnel (dev) or AWS API Gateway
  (MVP), configured by the platform to forward `https://api.example.com/*` to the external
  ingress Gateway. They must forward path and query unchanged and must not buffer SSE (V-27).
* Clearing a side flag deletes `adc-ep-<e>-<side>` (desired-set diff); disabling the Endpoint
  deletes both. Status: `HTTPRoute.status.parents[].conditions` [GW] → Endpoint `IngressReady`
  and `status.sides[].ingressAccepted` (§8).
* A side configured without `ingress` (e.g. internal base URL
  `http://adc-inbound.adc-system.svc.cluster.local:8080`) gets no generated route; the proxy
  instance serving that side is reached directly. Default (A-13, accepted 2026-12-10 r6):
  internal Gateway + DNS when the platform has one, otherwise the proxy Service URL; dev
  default: proxy Service. Internal callers also go through the proxy (`00` §18.3).

### 6.3 Generated per Runtime Agent: agentgateway inbound route and rewrite (one rule per subscribed Endpoint)

*Rewritten 2026-12-10 r6 (`00` §18.3):* agentgateway receives the full path and query from the
proxy and rewrites each request into the kagent A2A request; it does not forward `<rest>` or
`<query>`.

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
  - name: ep-<e>                                  # one rule per enabled Endpoint the Worker subscribes to
    matches:
    - path: {type: PathPrefix, value: /<e>/<a>}   # proxy-side upstream path, independent of side/base path; any <rest> matches
      method: POST                                # open/bearer-token rules: POST only (kagent A2A JSON-RPC), other methods → agentgateway 404;
                                                  # webhook rules: no method match (proposed r6, I-06-29) so that <a>-ep-<e>-webhook answers 405
    filters:
    - type: URLRewrite
      urlRewrite:
        path: {type: ReplaceFullPath, replaceFullPath: /agents/adc-runtime/<a>}   # drops <rest>; kagent A2A path [K] §6
    backendRefs: [{group: agentgateway.dev, kind: AgentgatewayBackend, name: adc-kagent-a2a}]
---
apiVersion: agentgateway.dev/v1alpha1
kind: AgentgatewayPolicy
metadata:
  name: <a>-inbound-rewrite
  namespace: adc-system
  labels: {<same owner labels as the route>}
spec:
  targetRefs:                                     # one entry per rule (sectionName) of <a>-inbound
  - {group: gateway.networking.k8s.io, kind: HTTPRoute, name: <a>-inbound, sectionName: ep-<e>}
  traffic:
    transformation:
      request:
        set:
        - {name: ":path", value: "'/agents/adc-runtime/<a>'"}   # CEL string literal: path AND query replaced → query dropped
```

* Created only for Runtime Agents whose kagent `Agent` exists and whose Worker subscribes to
  ≥ 1 enabled Endpoint; a rule (and its `targetRefs` entry) disappears when the subscription
  is removed or the Endpoint is disabled, so agentgateway itself refuses unsubscribed pairs
  (defence in depth behind the proxy's 404).
* **Dropping the extra path (code-verified):** `ReplaceFullPath` replaces the whole path with
  the configured value, so `<rest>` is not forwarded; it **keeps the query string**
  ([A:crates/agentgateway/src/http/filters.rs:482-498] `rewrite_path`, `PathRedirect::Full`
  "Preserve query parameters from the original URI").
* **Dropping the query (code-verified, e2e VERIFY V-30):** a request transformation that sets
  the `:path` pseudo-header replaces the request's whole `path_and_query`
  ([A:crates/agentgateway/src/http/mod.rs:220-226, 365-369]; `:path` is an allowed pseudo-header
  in `traffic.transformation`, [A:controller/api/v1alpha1/agentgateway/agentgateway_policy_types.go:2940-2965, 2989]).
  Setting it to the literal kagent path therefore removes the query as well; on its own it
  would also drop `<rest>`, the `URLRewrite` is kept as the standard Gateway API expression
  (and as the fallback if the policy is not applied). Order of route filter vs. policy and the
  behaviour with the `a2a` backend are verified end to end in V-30.
* Example: `POST /github/review-alpha/tasks/42?x=1&y=2` → kagent `POST /agents/adc-runtime/review-alpha`
  (no `/tasks/42`, no query). In the MVP callers send neither (`00` §18.3); the proxy still
  forwards them so that later agentgateway policies can use them (e.g. as CEL input).
* **What kagent serves:** the kagent A2A router registers `POST /agents/{ns}/{name}`,
  `POST /agents/{ns}/{name}/` and `GET /agents/{ns}/{name}/.well-known/agent-card.json`
  ([K573:go/core/internal/a2agateway/http.go:19, 34-36]), speaking JSON-RPC with the A2A 1.0
  methods `SendMessage`, `SendStreamingMessage`, `GetTask`, `ListTasks`, `CancelTask`,
  `SubscribeToTask`, `GetExtendedAgentCard` and the push-notification-config methods
  (`CreateTaskPushNotificationConfig`, `GetTaskPushNotificationConfig`,
  `ListTaskPushNotificationConfigs`, `DeleteTaskPushNotificationConfig`)
  ([K573:docs/architecture/a2a-transports.md:33-38], [K573:docs/architecture/a2a-push-notifications.md:8-15],
  [K573:go/core/internal/a2agateway/version_test.go:29]). All of them are POSTs on the bare
  agent URL, so every A2A operation reaches kagent through the rewrite. The agent card (a GET
  on a sub-path) is **not** routed in the MVP (proposed, `02` Q-44; I-06-23).
* `maxConcurrentInvocations` (Worker) → `AgentgatewayPolicy <a>-inbound-limits` targeting this
  HTTPRoute with `traffic.rateLimit.concurrency` ([A] §8; field shape VERIFY V-22) — one limit
  per Runtime Agent across all its Endpoints.
* Status: `HTTPRoute.status.parents[].conditions` [GW] → Worker `InboundRoutesAccepted` and the
  `routed` flags (§8).

### 6.4 Inbound Auth Proxy (authentication only) and agentgateway processing: modes, webhook conversion, identity

*Rewritten 2026-12-10 r6 (`00` §18.3, §18.4, §18.9):* the proxy does **authentication only**
(plus the transport limits it must apply before authenticating: routing to an enabled
Endpoint, body size). Everything that interprets the request — mode enforcement, the
**webhook → A2A 1.0 `SendMessage` conversion**, the `202` answer for webhooks and the rewrite
to the kagent path — is done by **agentgateway** policies on the per-Runtime-Agent route
(§6.3). (Spec side: `02` Q-43.) The earlier proxy-side body classification and conversion is
withdrawn here; it remains the documented fallback if the agentgateway design fails
verification (GAP-38, I-06-26).

**Proxy steps** per request on side listener `<side>` (order chosen so that unauthenticated
callers cannot probe subscriptions, FR-179; accepted 2026-12-10 r6 with A-10 (b)):

| Step | Check / action | Result on failure |
|---|---|---|
| 1 | Strip `<basePath>` of the side; split `/<e>/<a><rest>` keeping `<rest>` and the raw query **as received** (no decoding/re-encoding). Fewer than two segments (`<base-url>/<e>` alone is not an agent address) | 404 |
| 2 | `<e>` is a loaded, enabled Endpoint with `<side>` in `sides` | 404 (identical body for steps 1, 2, 4b) |
| 3 | Read the body up to `min(webhook.payload.maxBodyBytes, inbound.proxy.maxBodyBytes)`, both ≤ 1 MiB, for **every** Endpoint type (`00` §18.8, DM-INV-40); the webhook HMAC needs the full raw body anyway | 413 |
| 4a | Authenticate per type, constant-time (NFR-005): `open` — nothing; `bearer-token` — `Authorization: Bearer <t>` equals `value` or (during rotation overlap) `previous` of `adc-cred-<cred>`; `webhook` — HMAC-SHA256 over the raw body with `value`/`previous`, compared with `signature.header` after `signature.prefix` | 401 (counted, logged) |
| 4b | `(<e>, <a>)` is in `routes` (unknown Runtime Agent and unsubscribed Worker look the same) | 404 |
| 5 | Forward to the agentgateway inbound Service (`http://adc-ingress.adc-system.svc.cluster.local:8080`, VERIFY V-2) with path `/<e>/<a><rest>?<query>` **verbatim** (`00` §18.3) and the body unchanged. Remove `Authorization` (bearer), the webhook signature header, `Cookie`, `Proxy-Authorization`, `X-User-Id` and any client-supplied identity header **on every Endpoint type** (A-05, accepted 2026-12-10 r6); add the identity JWT (below) and `X-ADC-Endpoint-Type: <type>` (informational, for agentgateway logs); keep `traceparent`, `A2A-Version`, `Content-Type`, `Accept` and the headers listed in `webhook.payload.includeHeaders`; stream the response without buffering (SSE) | upstream errors passed on; proxy cannot reach agentgateway → 503 |

The proxy parses no JSON and makes no A2A decision. *(Withdrawn 2026-12-10 r6 from the
proxy: mode classification, webhook conversion, the `202 {taskId}` answer, the delivery-id
dedupe cache and the accept timeout — see below and GAP-38.)*

**agentgateway processing** (per rule `ep-<e>` of `<a>-inbound`; policies generated by the
adapter from the Endpoint type, all attached by `sectionName`):

| Endpoint type | Policy on rule `ep-<e>` | Effect |
|---|---|---|
| `open`, `bearer-token` | `<a>-inbound-rewrite` only (§6.3) | Body forwarded unchanged; all three modes allowed; kagent answers per the A2A 1.0 request form. |
| `webhook` | `<a>-inbound-rewrite` **plus** `<a>-ep-<e>-webhook` (below) | Mode enforcement (`400`), conversion of every other body into an async A2A 1.0 `SendMessage`, response shaped to `202 {"taskId": …}`. |

**Mode classification** (caller picks the mode per request through the A2A 1.0 request form;
the Worker has no mode setting, `00` §16.3, §17). For `POST` with a JSON-RPC 2.0 body:

| A2A 1.0 request form ([K573:docs/architecture/a2a-transports.md:33-38], [K573:docs/architecture/a2a-push-notifications.md:8-15]) | Mode | `open` / `bearer-token` | `webhook` |
|---|---|---|---|
| `SendMessage` with `params.configuration.returnImmediately: true` (optionally `configuration.taskPushNotificationConfig.url`) | async | forward | **400** (a webhook sender does not speak A2A; a JSON-RPC A2A body on a webhook Endpoint is refused rather than wrapped, keeping `00` §17's 400 for mode requests) |
| `SendMessage` without `returnImmediately` | sync | forward | **400** `modeNotAllowedForEndpointType` |
| `SendStreamingMessage` | sync-streaming | forward | **400** |
| `GetTask`, `ListTasks`, `CancelTask`, `SubscribeToTask`, `GetExtendedAgentCard`, `Create/Get/List/DeleteTaskPushNotificationConfig(s)` | task operations (results of async calls) | forward | **400** — webhooks are input-only, no result retrieval (`00` §18.4; A-03 accepted 2026-12-10 r6) |
| any other body (e.g. a GitHub event) | — | forward (kagent answers with a JSON-RPC error) | **converted** to async `SendMessage` (below) → `202` |
| non-POST (e.g. `GET …/.well-known/agent-card.json`) | — | no route → agentgateway `404` (card not exposed through Endpoints in the MVP, proposed, `02` Q-44, I-06-23) | **405** (proposed r6: webhook rule matches any method, `directResponse` in `<a>-ep-<e>-webhook`; `02` FR-179; I-06-29, V-32) |

*(Revised r6: the webhook "async" row was "forward" in r5; with the conversion in agentgateway
an A2A-shaped body is refused on webhook Endpoints so that the sender cannot select a mode or
a push URL.)* Whether kagent honours the request form for `open`/`bearer-token` is **V-25**:
kagent returns immediately only when it has an accepted task
(`if task := prepared.AcceptedTask; task != nil { if req.Config != nil && req.Config.ReturnImmediately { return task, nil } … }`,
[K573:go/core/internal/a2agateway/interactions.go:75-79]); on other paths it may run to
completion before answering (GAP-35).

**Webhook policy `<a>-ep-<e>-webhook`** (design intent; building blocks code-verified, end to
end VERIFY V-32):

```yaml
apiVersion: agentgateway.dev/v1alpha1
kind: AgentgatewayPolicy
metadata: {name: <a>-ep-<e>-webhook, namespace: adc-system, labels: <owner labels: Worker <w>, runtime-agent <a>>}
spec:
  targetRefs: [{group: gateway.networking.k8s.io, kind: HTTPRoute, name: <a>-inbound, sectionName: ep-<e>}]
  traffic:
    directResponse:                       # method and mode enforcement (table above); entries evaluated in order
      conditional:
      - condition: "request.method != 'POST'"   # proposed r6 (I-06-29, part of V-32): 02 FR-179 405 for non-POST on webhook Endpoints
        policy:
          status: 405
          headers: [{name: Allow, value: POST}, {name: Content-Type, value: application/json}]
          body: '{"error":"methodNotAllowed"}'
      - condition: "default(json(request.body).jsonrpc, '') == '2.0' && default(json(request.body).method, '') != ''"
        policy:
          status: 400
          headers: [{name: Content-Type, value: application/json}]
          body: '{"error":"modeNotAllowedForEndpointType"}'
    transformation:
      request:                            # every other body → A2A 1.0 SendMessage, async
        set:
        - {name: Content-Type, value: "'application/json'"}
        - {name: A2A-Version, value: "'1.0'"}
        body: >-
          toJson({"jsonrpc": "2.0", "id": uuid(), "method": "SendMessage",
            "params": {"configuration": {"returnImmediately": true},
              "message": {"messageId": uuid(), "role": "ROLE_USER",
                "parts": [{"text": "<preamble>\n\n" + "<Header-1>: " + default(request.headers["<header-1>"], "") + "\n" + … + "\n\n" + string(request.body)}]}}})
      response:                           # kagent's JSON-RPC Task result → 202 {"taskId"}
        set:
        - {name: ":status", value: "202"}
        body: 'toJson({"taskId": json(response.body).result.task.id})'
```

* The `<preamble>` and the `includeHeaders` list are rendered into the CEL expression by the
  adapter as **CEL string literals** (escaped), never as expression text, so Endpoint data
  cannot inject CEL. Message shape (`messageId`, `role: ROLE_USER`, `parts[].text`,
  `configuration.returnImmediately`) as in [K573:docs/architecture/a2a-transports.md:66-80] and
  [K573:docs/architecture/a2a-push-notifications.md:17-33].
* **Evidence for the building blocks:** body replacement by a CEL expression —
  `Transform.body` [A:controller/api/v1alpha1/agentgateway/agentgateway_policy_types.go:2970-2972],
  runtime [A:crates/agentgateway/src/http/transformation_cel.rs:66-69, 89-101, 263-268];
  `request.body` / `request.headers` / `response.body` variables [A:schema/cel.md:13-15],
  body buffering (default limit 2 MiB ≥ our 1 MiB) [A:schema/cel-functions.md:6-14];
  `json`, `toJson`, `default`, `uuid` [A:schema/cel-functions.md:20-21, 41, 46]; `:status` as a
  settable pseudo-header [A:controller/api/v1alpha1/agentgateway/agentgateway_policy_types.go:2989],
  [A:crates/agentgateway/src/http/mod.rs:344-349]; conditional direct responses with status
  and body [A:controller/api/v1alpha1/agentgateway/agentgateway_policy_types.go:1088-1165].
* **Not verified (GAP-38, V-32):** that `directResponse` is evaluated before the request
  transformation on the same rule, that the response transformation runs for the `a2a`
  backend, the exact JSON path of the task id in kagent's A2A 1.0 `SendMessage` response
  (`result.task.id` assumed), behaviour for non-UTF-8 bodies (`string(request.body)`), and
  JSON-RPC error responses (passed on unchanged: the response transformation should be made
  conditional on `has(json(response.body).result)`).
* **Not expressible in agentgateway (GAP-38):** (a) the delivery-id **dedupe** (stateful cache
  keyed by `webhook.deliveryIdHeader`): in the MVP a redelivery creates a new task; (b) the
  **accept timeout** of A-02 (answer `202` with a generated delivery id after
  `acceptTimeout` while the call continues): agentgateway can only time out with an error.
  MVP relies on kagent's immediate return for `returnImmediately` (V-25). Both are kept as
  proxy-side fallback alternatives (I-06-26); `inbound.proxy.webhook.acceptTimeout` /
  `dedupeWindow` are used only if that fallback is chosen.

**Identity** (ADR-004, GAP-18): kagent runs with `config.server.auth.mode: trusted-proxy`
([K] §6): it ignores `X-User-Id` and takes the principal from a forwarded JWT whose signature it
does **not** verify (`userIdClaim`, default `sub`). The proxy forwards a JWT with
`sub: endpoint:<e>` (header and format VERIFY V-9); `adc-ingress` is reachable only from the
proxy instances and the kagent listener only from `adc-ingress` (NetworkPolicy, platform). All
callers of one Endpoint share this principal (one token/secret per Endpoint, FR-173); for
`open` Endpoints everyone shares it. **Accepted** (`00` §18.5; A-04 accepted 2026-12-10 r6): to
differentiate callers, create several Endpoints. GAP-36 is closed.

**Reload** (A-06, accepted 2026-12-10 r6): each proxy instance watches `adc-inbound-routes`
and the `adc-cred-*` Secrets through the API (not volume mounts, which update with kubelet
delay) and swaps its table atomically **after a bounded wait** for newly referenced Secrets;
an Endpoint whose Secret is still missing answers `503` and keeps its previous per-Endpoint
hash, so the controller reports `ProxyConfigLoaded=False, ProxyConfigStale` for it. Each
instance reports the loaded table hash and per-Endpoint hashes on `:9090/status` (proposed),
which the controller reads for `ProxyConfigLoaded` (§8, FR-181).

### 6.5 Inbound Auth Proxy routing table (generated)

One ConfigMap per installation, regenerated as a whole by the adapter from Endpoints, Workers'
`endpointRefs` and existing Runtime Agents (label `app.kubernetes.io/managed-by:
adc-runtime-adapter`; not owner-labelled because it aggregates many owners; never pruned by the
orphan sweep). *Revised 2026-12-10 r6:* shared by all proxy instances — each instance loads
only the entries of the sides it serves (`inbound.proxy.instances[].sides`); it carries only
what authentication needs (webhook payload options moved to the agentgateway webhook policy,
§6.4).

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: adc-inbound-routes
  namespace: adc-system
  labels: {app.kubernetes.io/managed-by: adc-runtime-adapter, console.adc.dev/adapter-version: "1"}
data:
  routes.yaml: |
    version: 1
    hash: "sha256:…"                                   # of everything below; reported back by the proxy
    sides:
      internal: {basePath: "", port: 8080, instance: adc-inbound}
      external: {basePath: "", port: 8081, instance: adc-inbound}
    upstream: http://adc-ingress.adc-system.svc.cluster.local:8080
    maxBodyBytes: 1048576                              # inbound.proxy.maxBodyBytes (≤ 1 MiB)
    identity: {subjectPrefix: "endpoint:"}             # header from inbound.proxy.identityHeader (V-9)
    endpoints:                                         # enabled Endpoints only; disabled ones are omitted (→ 404)
    - name: <e>
      type: open|webhook|bearer-token
      sides: [internal, external]                      # enabled sides
      credentialSecret: adc-cred-<cred>                # absent for open; keys value, previous
      hash: "sha256:…"                                 # per-Endpoint hash → Endpoint.status.proxyConfigHash
      webhook:                                         # webhook only: what the proxy needs to authenticate and forward
        signature: {algorithm: hmac-sha256, header: X-Hub-Signature-256, prefix: "sha256="}
        maxBodyBytes: 1048576
        forwardHeaders: [...]                          # = payload.includeHeaders (not stripped; used by the agentgateway policy)
    routes:                                            # one per (enabled Endpoint, Runtime Agent) subscription
    - {endpoint: <e>, runtimeAgent: <a>, worker: <w>, upstreamPath: /<e>/<a>}
```

Size: one route line per subscription (~100 bytes); the 1 MiB ConfigMap limit allows ~10 000
subscriptions (sharding by Endpoint is a later option).

### 6.6 Endpoint URLs shown by the console (agent cards not routed in the MVP)

Per Runtime Agent `<a>` and subscribed Endpoint `<e>`, for each enabled side:
`<inbound.<side>.baseUrl>/<e>/<a>` — written to `Worker.status.runtimeAgents[].endpointUrls[]`
and `Endpoint.status.subscribers[]` (`05` §3.6, §3.8) together with the Endpoint type and its
modes; `routed: true` once the `<a>-inbound` route is accepted and every proxy instance serving
the side reports the Endpoint hash as loaded. A disabled Endpoint's URLs are listed with
`disabled: true` (and are not callable).

*Revised 2026-12-10 r6 (`00` §18.3):* the agent card (`<Endpoint URL>/.well-known/agent-card.json`)
is an extra path element; agentgateway does not forward extra path elements to kagent, and the
generated `open`/`bearer-token` rules match `POST` only, so the card is **not exposed** through
Endpoints in the MVP (agentgateway `404`; on `webhook` Endpoints `405`, I-06-29) — proposed,
pending product-owner confirmation (`02` FR-189, Q-44). Callers use the Endpoint URL directly as the A2A 1.0 JSON-RPC interface
URL. Serving it later is an agentgateway-side "further action" (a `GET` rule rewriting to
kagent's card path; agentgateway's `a2a` backend rewrites card interface URLs,
[A:crates/agentgateway/src/a2a/mod.rs:21-27, 183-240]) — I-06-23, V-19.

### 6.7 Removed

| Removed | Reason |
|---|---|
| Console Webhook Receiver; static route to `adc-webhook-receiver`; push-notification callback to the console | Withdrawn (2026-12-10: replaced by the Inbound Auth Proxy; the console keeps no invocation history, `00` §13.6). |
| Webhook path `<externalPath>/webhooks/<c>/<id>`, webhook-id modes (`worker-name`, `helm-default`), `inbound.targetModel`, `header-token` signature scheme, identity `webhook:<connection>` | Withdrawn (2026-12-10 r2–r3: inbound is the Endpoint kind; the URL names the Runtime Agent; `00` §14.1, §15.1). |
| Agent path prefix `<agentPathPrefix>/<a>` (`endpoints.agents.*BaseUrl`, e.g. `/agent/<a>`) | Withdrawn (2026-12-10 r2: URL is `<base-url>/<e>/<a>`). |
| Fan-out / duplication of one call to several subscribed Workers | Withdrawn (2026-12-10 r3, `00` §15.1). |
| Verbatim forwarding of `<rest>`/`<query>` to kagent (`ReplacePrefixMatch` on `<a>-inbound`) | Withdrawn (2026-12-10 r6, `00` §18.3: agentgateway rewrites to `POST /agents/<ns>/<a>` and drops them, §6.3). |
| Proxy-side mode classification, webhook → `SendMessage` conversion, `202 {taskId}` answer, `405` for non-POST on webhook Endpoints | Moved to agentgateway (2026-12-10 r6, `00` §18.3: proxy does authentication only, §6.4; the `405` is the proposed `directResponse` of the webhook policy, I-06-29); proxy variant kept only as fallback (I-06-26). |
| Webhook result retrieval of any kind | Withdrawn (2026-12-10 r6, `00` §18.4: webhooks are input-only and asynchronous). |

---

## 7. A2A usage reference for callers (ADR-006)

*Rewritten 2026-12-10 r3–r5 (`00` §15.2, §16.3, §17); revised r6 (`00` §18.3–§18.5, §18.9):*
the caller chooses the mode **per request** with the **A2A 1.0** request form; the Endpoint
type limits the choice. Only A2A 1.0 method and field names are used (pre-1.0 names are
forbidden; the deny-list is `07` IT-IGW-12; [K573:docs/architecture/a2a-transports.md:33-38]).
The console shows this next to each Endpoint URL (UI-17, UI-22):

| Mode | A2A 1.0 request form ([K] §6) | `open` | `bearer-token` | `webhook` |
|---|---|---|---|---|
| async | `SendMessage` with `params.configuration.returnImmediately: true` → Task; then `GetTask` / `SubscribeToTask` (JSON-RPC on the same URL) or push to a **caller-supplied** `params.configuration.taskPushNotificationConfig.url` (or `CreateTaskPushNotificationConfig`) | yes | yes (same token) | any non-A2A signed POST is converted by agentgateway and answered `202 {"taskId"}`; **input-only** — no result retrieval, no task operations (`00` §18.4) |
| sync | `SendMessage` (no `returnImmediately`) | yes | yes | 400 `modeNotAllowedForEndpointType` |
| sync-streaming | `SendStreamingMessage` (SSE) | yes | yes | 400 `modeNotAllowedForEndpointType` |

* Header `A2A-Version: 1.0` (kagent treats a missing version as `0.3` and rejects it,
  [K573:docs/architecture/a2a-transports.md:58-64]); `bearer-token` callers send
  `Authorization: Bearer <token>`. For webhooks agentgateway sets the header itself (§6.4).
* All A2A operations are JSON-RPC `POST`s on the bare Endpoint URL. Extra path segments and
  query strings are accepted by the proxy and passed to agentgateway but never reach kagent
  (§6.3); the MVP defines no use for them. The agent card is not exposed through Endpoints in
  the MVP (§6.6; proposed, `02` Q-44).
* Results of webhook-triggered work are not retrievable through the webhook Endpoint; a Worker
  may report results through its own logic (e.g. an outbound Connection), which is
  Worker-specific. Callers that need results use an `open` or `bearer-token` Endpoint.
* Streaming: the ingress, the proxy and agentgateway must not buffer SSE ([K] §6 "Forward
  streaming responses without buffering"; V-19, V-27).
* Push to in-cluster or HTTP URLs needs kagent `config.push.allowHttp` / `allowPrivateNetworks`
  (GAP-11).
* Sessions: `contextId` = kagent Session; one active execution per Session ([K] §6) — caller
  responsibility. All callers of one Endpoint share the principal `endpoint:<e>` — accepted
  (`00` §18.5); create several Endpoints to separate callers.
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
| `Agent` `Compatible` | False | runtimeAgent `Error`, reason `HarnessIncompatible` |
| `Agent` `Ready` | True/False | runtimeAgent `Ready` / `Pending` (False while `desiredRevision ≠ latestSuccessfulRevision`) / `Error` |
| `Agent.status.desiredRevision`, `latestSuccessfulRevision` ([K] §2) | — | `runtimeAgents[a].desiredRevision`, `servingRevision` |
| `Agent.status.warnings[]` | — | `runtimeAgents[a].warnings` |
| `Agent.status.observedGeneration` | < generation | runtimeAgent `Pending` |
| aggregate over agents | all Ready / some / none | Worker `RuntimeAgentsReady` `AllReady` / `SomeRuntimeAgentsNotReady` (Degraded) / `NoRuntimeAgentsReady` (Error) |
| inbound `HTTPRoute <a>-inbound` `status.parents[].conditions` `Accepted`, `ResolvedRefs` [GW] | True / False | `endpointUrls[].routed` (with the proxy hash below) / Worker `InboundRoutesAccepted=False, RouteRejected` |
| ingress `HTTPRoute adc-ep-<e>-<side>` `status.parents[].conditions` [GW] | True / False | Endpoint `status.sides[].ingressAccepted`, `IngressReady=True, Accepted` / `False, RouteRejected` (Endpoint `Error`) |
| Helm `inbound.external.baseUrl` absent while `external: true` | — | Endpoint `IngressReady=False, ExternalBaseUrlNotConfigured` (also rejected on save, DM-INV-37) |
| Enabled side whose Helm side configuration has no chart-managed ingress (no `inbound.<side>.ingress`, or `ingress.create: false`; §6.2, I-06-22) | — (no `adc-ep-<e>-<side>` route generated) | *(proposed)* `status.sides[<side>].ingressAccepted` absent; the side does not count towards `IngressReady`. If **no** enabled side has a chart-managed ingress: Endpoint `IngressReady=Unknown, ExternallyManaged` (the platform routes the base URL to the proxy; does not affect `Endpoint.status.phase`). If at least one enabled side has a generated route, `IngressReady` reflects those routes only. |
| DNS record for the side hostname (external-dns; mechanics proposed, V-26) | resolved / pending / error | Endpoint `status.sides[].dnsState`, `DNSReady` `Ready` / `DNSPending` / `DNSError`; `NotManaged` when the side has no `dns` |
| Inbound Auth Proxy `:9090/status` loaded per-Endpoint hash (proposed) vs desired hash, **of every instance serving an enabled side of the Endpoint** (*r6*) | equal / different / proxy not ready | Endpoint `status.proxyConfigHash`, `ProxyConfigLoaded` `Loaded` / `ProxyConfigStale` / `ProxyNotReady` (Endpoint `Degraded`) |
| Endpoint with neither flag | — | Endpoint `Enabled=False, Disabled` (informational; Endpoint stays `Ready`, DM-Q-19); `IngressReady=Unknown, NotApplicable` |
| `ModelConfig.status.conditions` `Accepted`, `ResolvedRefs` ([K] §3) | False | Model `RuntimeReconciled=False` |
| Helm `models.available[]` no longer contains the Model's (provider, modelId) or its effort (*new r6*, DM-INV-41) | — | Model `Valid=False, ModelNotAvailable` / `EffortNotAvailable`; ModelConfig kept last-known-good |
| Model fields without a kagent field for its provider (e.g. `openai` + `topK`) (*new r6*) | — | Model `unappliedSettings`, `SettingsApplied=False, SettingNotSupportedByRuntime` (Degraded) |
| `ModelConfig.status.secretHash` | changed | inference Credential rotation observed (UC-14) |
| `HTTPRoute.status.parents[].conditions` `Accepted`, `ResolvedRefs` [GW] (egress) | False | Connection/GitRepository `EgressRoutesAccepted=False, RouteRejected` |
| `AgentgatewayPolicy` / `AgentgatewayBackend` status | — | Not used (not in research, GAP-15) |
| ESO `ExternalSecret` `Ready` [ESO] | False | Credential `SecretResolved=False`; consumers (Model, Connection, GitRepository, Endpoint) get `ReferencesResolved=False, ReferenceNotReady` |
| ~~LLM `HTTPRoute adc-llm-<m>`; Helm `runtime.kagent.reasoning.enabled` → `ReasoningDisabledByPlatform`; proxy readiness → Connection `WebhookReady`~~ | — | **Withdrawn (2026-12-10 r2–r3: LLM route and reasoning flag withdrawn; inbound moved to Endpoint).** |

`Worker.status.phase`: `Ready` if all agents Ready; `Degraded` if some; `Error` if none or any
console-side condition fails. `Endpoint.status.phase`: `Error` if `IngressReady` or `DNSReady`
is False; `Degraded` if `ProxyConfigLoaded` is False; otherwise `Ready` (also when disabled, and
when `IngressReady` is `Unknown` with reason `NotApplicable` or `ExternallyManaged`).

---

## 9. Worked example

*Rewritten 2026-12-10 r2–r5 (`00` §14.1, §15.3, §16.1–§16.2).* Console objects (full manifests
in `05` §3): Credentials `anthropic-api-key` (api-key), `github-ro-token` (bearer-token),
`github-webhook-secret` (webhook-shared-secret), `api-bearer-token` (bearer-token, generated
when the Credential was created — no inline creation, `00` §18.7);
Models `alpha` (`claude-haiku-5-5`, effort `default`, 8192) and `beta` (below); Prompts
`base-rules`, `pr-review` (below); Connection `github-api-ro` (read-only GitHub API);
GitRepository `widgets-repo` (clone/fetch only, rules `info-refs`, `upload-pack`); Endpoints
`github` (`webhook`, external only) and `api` (`bearer-token`, internal + external); Worker
`review` (`05` §3.6) with chain [base-rules, pr-review, inline text], Models [alpha, beta],
Connection github-api-ro, GitRepository widgets-repo, Endpoints [github, api].
→ Runtime Agents **`review-alpha`**, **`review-beta`**.

Additional console manifests not shown in `05` (`spec.yaml` only; envelope as in `05` §2.0):

```yaml
# model.beta
description: Stronger tier for complex reviews
permissions: {adminEdit: true, adminConnect: false, adminRelate: false}
provider: anthropic
modelId: claude-sonnet-5-5
credentialRef: {name: anthropic-api-key}
effort: default
maxTokens: 16000
---
# prompt.pr-review
permissions: {adminEdit: false, adminConnect: false, adminRelate: false}
text: |
  You review pull requests on acme/widgets. Clone the repository as instructed, read the diff,
  and report correctness, security and style findings with file and line references.
```

Helm values used by the adapter (key names: `04` §9.1 is authoritative; `inbound.*`,
`runtime.kagent.harness` / `defaultTemplate` are proposals, I-06-20; `models.available`,
`defaults`, `inbound.proxy.instances` are r6 proposals, I-06-24):

```yaml
namespaces: {objects: adc-objects, status: adc-status, system: adc-system, secrets: adc-secrets, runtime: adc-runtime, egress: adc-egress}
storage: {backend: configmap}
runtime:
  adapter: kagent
  kagent:
    namespace: kagent
    a2aHost: kagent-controller.kagent.svc.cluster.local      # VERIFY V-10
    a2aPort: 8083
    harness:                                                 # single harness (00 §14.5, §15.5)
      name: adc-kagent
      image: registry.example.com/adc/kagent-harness@sha256:<digest>   # own image, §5.2.1
    defaultTemplate: {name: adc-default-kagent, spec: {tools: [], skills: []}}
  egressGateway:
    name: adc-egress
    baseUrl: http://adc-egress.adc-egress.svc.cluster.local:8080
    tokenHeader: X-ADC-Gateway-Token
secrets:
  storeRef: {kind: ClusterSecretStore, name: adc-store}
  remoteKeyPrefix: adc/
endpoints:
  external: {url: https://console.example.com}               # console UI/API (unchanged)
inbound:                                                     # §6.1
  internal:
    baseUrl: https://agents.internal.example.com
    ingress: {gateway: {name: adc-internal, namespace: adc-system, sectionName: https}, hostname: agents.internal.example.com}
    dns: {provider: external-dns, zone: internal.example.com}
  external:
    baseUrl: https://api.example.com
    ingress: {gateway: {name: adc-edge, namespace: adc-system, sectionName: https}, hostname: api.example.com}
    dns: {provider: external-dns, zone: example.com}
  proxy:
    maxBodyBytes: 1048576
    instances: [{name: adc-inbound, sides: [internal, external], replicas: 2, ports: {internal: 8080, external: 8081, ops: 9090}}]
gitRepositories:
  cloneInstructionsTemplate: <default of §5.2>
models:                                                      # new r6, 05 §3.2.1
  available:
  - {provider: anthropic, modelId: claude-haiku-5-5,  displayName: Claude Haiku 5.5,  efforts: []}
  - {provider: anthropic, modelId: claude-sonnet-5-5, displayName: Claude Sonnet 5.5, efforts: []}
defaults:                                                    # new r6, 05 §2.2.1 (shipped chart defaults)
  worker:        {permissions: {adminEdit: false, adminConnect: false, adminRelate: false}}
  prompt:        {permissions: {adminEdit: false, adminConnect: false, adminRelate: false}}
  model:         {permissions: {adminEdit: true,  adminConnect: false, adminRelate: false}, effort: default}
  connection:    {permissions: {adminEdit: true,  adminConnect: false, adminRelate: false}}
  gitrepository: {permissions: {adminEdit: true,  adminConnect: false, adminRelate: false}}
  credential:    {permissions: {adminEdit: true,  adminConnect: false, adminRelate: false}}
  endpoint:      {permissions: {adminEdit: true,  adminConnect: false, adminRelate: false}, internal: true, external: false}
```

Labels are abbreviated below as `<owner labels>` (§1.3: `managed-by`, `owner-kind`,
`owner-name`, `runtime-agent` on per-agent objects, `adapter-version`).

### 9.1 Generated in `adc-runtime` (kagent + ESO)

```yaml
# --- Helm-rendered (referenced, not generated) ---
apiVersion: api.kagent.dev/v1alpha3
kind: Harness
metadata: {name: adc-kagent, namespace: adc-runtime}
spec:
  kagent: {}                                   # [K] §2: exactly one of kagent|codex|claude|byo
  workload:
    image: registry.example.com/adc/kagent-harness@sha256:<digest>   # [K573:go/api/v1alpha3/harness_types.go:110-117]
  substrate:
    workerPoolRef: {name: kagent-default}      # [K] §2
---
apiVersion: api.kagent.dev/v1alpha3
kind: AgentTemplate
metadata: {name: adc-default-kagent, namespace: adc-runtime}
spec: {tools: [], skills: []}                  # platform MCP tools / Skills (§3.6.1)
---
# --- Inference Credential (one per Credential used by a Model) ---
apiVersion: external-secrets.io/v1
kind: ExternalSecret
metadata: {name: adc-cred-anthropic-api-key, namespace: adc-runtime, labels: <owner labels: Credential anthropic-api-key>, annotations: {force-sync: "1"}}
spec:
  refreshInterval: 1h
  secretStoreRef: {kind: ClusterSecretStore, name: adc-store}
  target: {name: adc-cred-anthropic-api-key, creationPolicy: Owner}
  data:
  - secretKey: value
    remoteRef: {key: adc/credentials/anthropic-api-key, property: value}
---
# --- Models (adc-model-beta identical except model: claude-sonnet-5-5, maxTokens: 16000, no caching) ---
apiVersion: api.kagent.dev/v1alpha3
kind: ModelConfig
metadata: {name: adc-model-alpha, namespace: adc-runtime, labels: <owner labels: Model alpha>}
spec:
  provider: Anthropic
  model: claude-haiku-5-5
  apiKeySecret: adc-cred-anthropic-api-key     # injected as x-api-key [K:go/core/internal/translator/credentials.go:263-267]
  apiKeySecretKey: value
  stream: true
  anthropic:
    baseUrl: https://api.anthropic.com         # Model endpoint
    maxTokens: 8192
    promptCaching: true
    cacheTTL: 5m
  # effort "default" → no field (§3.2)
---
# --- Prompt library: adc-prompt-base-rules, adc-prompt-pr-review (label kagent.dev/prompt-library: "true", data.prompt; §3.3) ---
# --- Worker-owned prompt segments ---
apiVersion: v1
kind: ConfigMap
metadata: {name: adc-worker-review, namespace: adc-runtime, labels: <owner labels: Worker review>}
data:
  inline-3: |-
    Only comment on lines changed by the pull request.
  connections: |-
    ## Available connections (system-generated)
    You can reach external systems ONLY through the URLs below. Send the header
    "X-ADC-Gateway-Token: kagent-credential-injected" on every request to these URLs; the
    platform replaces it with your gateway token. Never add credentials yourself: they are
    injected by the gateway. If a response contains an absolute URL for the same system
    (for example a pagination Link header), replace its origin with the base URL listed here.
    Use curl for HTTP requests (jq is available for JSON).

    - github-api-ro: Read-only GitHub REST API for acme/widgets (issues, PRs, contents)
      Base URL: http://adc-egress.adc-egress.svc.cluster.local:8080/c/github-api-ro/api  (= https://api.github.com)
      Allowed: GET, HEAD /repos/acme/widgets/…; GET /rate_limit
    - widgets-repo (git): acme/widgets source (clone and fetch only)
      Git URL: http://adc-egress.adc-egress.svc.cluster.local:8080/c/widgets-repo/git/acme/widgets.git  (= https://github.com/acme/widgets.git)
      Allowed: git clone/fetch
  git.widgets-repo: |-
    ## Git repository widgets-repo (system-generated)
    Before working on this repository, make sure you have an up-to-date clone in /tmp/repos/widgets-repo:
      if [ -d /tmp/repos/widgets-repo/.git ]; then
        git -C /tmp/repos/widgets-repo fetch origin && git -C /tmp/repos/widgets-repo remote set-head origin --auto && git -C /tmp/repos/widgets-repo checkout --detach origin/HEAD
      else
        git -c http.extraHeader="X-ADC-Gateway-Token: kagent-credential-injected" clone http://adc-egress.adc-egress.svc.cluster.local:8080/c/widgets-repo/git/acme/widgets.git /tmp/repos/widgets-repo
        git -C /tmp/repos/widgets-repo config http.extraHeader "X-ADC-Gateway-Token: kagent-credential-injected"
      fi
---
# --- Per Runtime Agent (review-beta identical except names and modelConfig adc-model-beta) ---
# ExternalSecret review-alpha-gw-token (remoteRef adc/gateway-tokens/review-alpha) and
# EgressPolicy review-alpha-egress (gateway origin only) exactly as in §2.4 / §4.
apiVersion: api.kagent.dev/v1alpha3
kind: AgentTemplate
metadata: {name: review-alpha, namespace: adc-runtime, labels: <owner labels: Worker review, runtime-agent review-alpha>, annotations: {console.adc.dev/owner-spec-hash: "sha256:77d0…"}}
spec:
  description: Reviews pull requests on acme/widgets and comments with findings
  modelConfig: {name: adc-model-alpha}
  tools: []                                    # copied from adc-default-kagent (§3.6.1)
  skills: []
  promptTemplate:
    dataSources:
    - {name: adc-prompt-base-rules, alias: adc-prompt-base-rules}
    - {name: adc-prompt-pr-review, alias: adc-prompt-pr-review}
    - {name: adc-worker-review, alias: adc-worker-review}
  systemPrompt: |-
    {{include "adc-prompt-base-rules/prompt"}}

    {{include "adc-prompt-pr-review/prompt"}}

    {{include "adc-worker-review/inline-3"}}

    {{include "adc-worker-review/connections"}}

    {{include "adc-worker-review/git.widgets-repo"}}
---
apiVersion: api.kagent.dev/v1alpha3
kind: Agent
metadata: {name: review-alpha, namespace: adc-runtime, labels: <owner labels: Worker review, runtime-agent review-alpha>}
spec:
  template: {ref: {name: review-alpha}}
  harnessRef: {name: adc-kagent}               # same for every Worker; immutable [K] §2
  egressPolicyRefs: [{name: review-alpha-egress}]
```

### 9.2 Generated in `adc-egress` (agentgateway + ESO)

Connection `github-api-ro` (origin `api`) and GitRepository `widgets-repo` (origin `git`) are
translated with the same §3.4 table:

| Object | `github-api-ro` | `widgets-repo` |
|---|---|---|
| `AgentgatewayBackend` | `github-api-ro-api` → `api.github.com:443`, SNI | `widgets-repo-git` → `github.com:443`, SNI |
| `HTTPRoute` (rules) | `github-api-ro-api`: `repo-read` (PathPrefix `/c/github-api-ro/api/repos/acme/widgets`, GET/HEAD → `ReplacePrefixMatch /repos/acme/widgets`), `rate-limit` (Exact `/c/github-api-ro/api/rate_limit`, GET) | `widgets-repo-git`: `info-refs` (Exact `/c/widgets-repo/git/acme/widgets.git/info/refs`, GET → `ReplaceFullPath /acme/widgets.git/info/refs`), `upload-pack` (Exact `…/git-upload-pack`, POST). No `receive-pack` rule → pushing is impossible through the gateway. |
| access policy | `github-api-ro-api-access` (`apiKeyAuthentication` on `adc-gwkeys-github-api-ro`) | `widgets-repo-git-access` (`adc-gwkeys-widgets-repo`) |
| credential policies | `github-api-ro-api-repo-read-cred`, `…-rate-limit-cred`: `adc-cred-github-ro-token` key `value`, `Authorization: Bearer ` | `widgets-repo-git-info-refs-cred`, `…-upload-pack-cred`: `adc-cred-github-ro-token` key `basic.x-access-token`, `Authorization: Basic ` |
| gateway keys | `adc-gwkeys-github-api-ro` keys `review-alpha`, `review-beta` | `adc-gwkeys-widgets-repo` keys `review-alpha`, `review-beta` |

One `ExternalSecret adc-cred-github-ro-token` serves both (key `value` plus ESO template key
`basic.x-access-token` = `b64enc("x-access-token:" + value)`, §3.1).

### 9.3 Generated in `adc-system` (Endpoints `github`, `api`)

```yaml
# --- Endpoint Credentials (read by the proxy) ---
apiVersion: external-secrets.io/v1
kind: ExternalSecret
metadata: {name: adc-cred-github-webhook-secret, namespace: adc-system, labels: <owner labels: Credential github-webhook-secret>, annotations: {force-sync: "1"}}
spec:
  refreshInterval: 1h
  secretStoreRef: {kind: ClusterSecretStore, name: adc-store}
  target: {name: adc-cred-github-webhook-secret, creationPolicy: Owner}
  data:
  - secretKey: value
    remoteRef: {key: adc/credentials/github-webhook-secret, property: value}
  - secretKey: previous                       # only while rotation.overlapSeconds is running
    remoteRef: {key: adc/credentials/github-webhook-secret, property: previous}
---
# adc-cred-api-bearer-token: identical shape (remoteRef adc/credentials/api-bearer-token)
# --- Ingress routes: one per (Endpoint, enabled side) ---
apiVersion: gateway.networking.k8s.io/v1
kind: HTTPRoute
metadata: {name: adc-ep-github-external, namespace: adc-system, labels: <owner labels: Endpoint github>}
spec:
  parentRefs: [{name: adc-edge, namespace: adc-system, sectionName: https}]
  hostnames: [api.example.com]
  rules:
  - name: endpoint
    matches: [{path: {type: PathPrefix, value: /github}}]
    backendRefs: [{name: adc-inbound, port: 8081}]
---
# adc-ep-api-external: same with /api; adc-ep-api-internal: parentRef adc-internal,
# hostnames [agents.internal.example.com], /api, backend port 8080. No adc-ep-github-internal
# (github has internal: false).
# --- agentgateway inbound routes: one per Runtime Agent, one rule per subscribed Endpoint ---
apiVersion: gateway.networking.k8s.io/v1
kind: HTTPRoute
metadata: {name: review-alpha-inbound, namespace: adc-system, labels: <owner labels: Worker review, runtime-agent review-alpha>}
spec:
  parentRefs: [{name: adc-ingress}]
  rules:
  - name: ep-github
    matches: [{path: {type: PathPrefix, value: /github/review-alpha}, method: POST}]
    filters:
    - {type: URLRewrite, urlRewrite: {path: {type: ReplaceFullPath, replaceFullPath: /agents/adc-runtime/review-alpha}}}
    backendRefs: [{group: agentgateway.dev, kind: AgentgatewayBackend, name: adc-kagent-a2a}]
  - name: ep-api
    matches: [{path: {type: PathPrefix, value: /api/review-alpha}, method: POST}]
    filters:
    - {type: URLRewrite, urlRewrite: {path: {type: ReplaceFullPath, replaceFullPath: /agents/adc-runtime/review-alpha}}}
    backendRefs: [{group: agentgateway.dev, kind: AgentgatewayBackend, name: adc-kagent-a2a}]
---
apiVersion: agentgateway.dev/v1alpha1
kind: AgentgatewayPolicy
metadata: {name: review-alpha-inbound-rewrite, namespace: adc-system, labels: <owner labels: Worker review, runtime-agent review-alpha>}
spec:
  targetRefs:
  - {group: gateway.networking.k8s.io, kind: HTTPRoute, name: review-alpha-inbound, sectionName: ep-github}
  - {group: gateway.networking.k8s.io, kind: HTTPRoute, name: review-alpha-inbound, sectionName: ep-api}
  traffic:
    transformation:
      request:
        set: [{name: ":path", value: "'/agents/adc-runtime/review-alpha'"}]   # drops <rest> and query (§6.3)
---
# AgentgatewayPolicy review-alpha-ep-github-webhook: as in §6.4 with sectionName ep-github,
# preamble "A GitHub webhook event was received. Review it according to your instructions."
# and header lines for X-GitHub-Event, X-GitHub-Delivery.
# review-beta-inbound, review-beta-inbound-rewrite, review-beta-ep-github-webhook: identical except names/paths (review-beta)
# --- Proxy routing table ---
apiVersion: v1
kind: ConfigMap
metadata: {name: adc-inbound-routes, namespace: adc-system, labels: {app.kubernetes.io/managed-by: adc-runtime-adapter, console.adc.dev/adapter-version: "1"}}
data:
  routes.yaml: |
    version: 1
    hash: "sha256:9c41…"
    sides: {internal: {basePath: "", port: 8080, instance: adc-inbound}, external: {basePath: "", port: 8081, instance: adc-inbound}}
    upstream: http://adc-ingress.adc-system.svc.cluster.local:8080
    maxBodyBytes: 1048576
    identity: {subjectPrefix: "endpoint:"}
    endpoints:
    - name: github
      type: webhook
      sides: [external]
      credentialSecret: adc-cred-github-webhook-secret
      hash: "sha256:1e07…"
      webhook:
        signature: {algorithm: hmac-sha256, header: X-Hub-Signature-256, prefix: "sha256="}
        maxBodyBytes: 1048576
        forwardHeaders: [X-GitHub-Event, X-GitHub-Delivery]
    - name: api
      type: bearer-token
      sides: [internal, external]
      credentialSecret: adc-cred-api-bearer-token
      hash: "sha256:5b2d…"
    routes:
    - {endpoint: github, runtimeAgent: review-alpha, worker: review, upstreamPath: /github/review-alpha}
    - {endpoint: github, runtimeAgent: review-beta,  worker: review, upstreamPath: /github/review-beta}
    - {endpoint: api,    runtimeAgent: review-alpha, worker: review, upstreamPath: /api/review-alpha}
    - {endpoint: api,    runtimeAgent: review-beta,  worker: review, upstreamPath: /api/review-beta}
```

Endpoint URLs displayed by the console (`Worker.status.runtimeAgents[].endpointUrls`, `05` §3.6):

| Runtime Agent | `github` (webhook, async) | `api` (bearer-token, async/sync/sync-streaming) |
|---|---|---|
| `review-alpha` | `https://api.example.com/github/review-alpha` | `https://agents.internal.example.com/api/review-alpha`, `https://api.example.com/api/review-alpha` |
| `review-beta` | `https://api.example.com/github/review-beta` | `https://agents.internal.example.com/api/review-beta`, `https://api.example.com/api/review-beta` |

Request walk-through (proxy steps and agentgateway processing §6.4; *revised r6*):

| Request | Result |
|---|---|
| GitHub `POST https://api.example.com/github/review-alpha` with a valid `X-Hub-Signature-256` | tunnel/API Gateway → `adc-edge` → `adc-ep-github-external` → proxy :8081 (signature checked, signature header stripped, identity `endpoint:github`) → `adc-ingress` `/github/review-alpha` → policy `review-alpha-ep-github-webhook` converts the body into `SendMessage` + `returnImmediately` → kagent `POST /agents/adc-runtime/review-alpha` → response shaped to `202 {"taskId"}` |
| same with a bad signature | 401 (proxy) |
| `POST https://api.example.com/github/review-gamma` (no such Runtime Agent) or `…/github` (no agent segment) | 404 (proxy) |
| `POST https://agents.internal.example.com/github/review-alpha` (github has no internal side) | 404 (no ingress route; if reached directly, the proxy answers 404) |
| `POST https://api.example.com/api/review-beta`, `Authorization: Bearer <token>`, `A2A-Version: 1.0`, `SendStreamingMessage` | 200 SSE stream (sync-streaming) |
| same on `…/github/review-beta` with a valid signature and a JSON-RPC `SendStreamingMessage` (or `GetTask`) body | 400 `modeNotAllowedForEndpointType` (agentgateway direct response; webhooks are input-only) |
| `POST https://api.example.com/api/review-alpha`, `SendMessage` with `returnImmediately: true`, then `GetTask` on the same URL | Task id, then task state/result |
| `POST https://api.example.com/api/review-alpha/tasks/42?x=1` (with token) | proxy forwards `/api/review-alpha/tasks/42?x=1` verbatim to agentgateway; agentgateway sends kagent `POST /agents/adc-runtime/review-alpha` (no `/tasks/42`, no query); kagent answers per the JSON-RPC body |
| `GET https://api.example.com/api/review-alpha/.well-known/agent-card.json` (with token) | 404 from agentgateway (card not exposed through Endpoints in the MVP, proposed, `02` Q-44, I-06-23) |
| `GET https://api.example.com/github/review-alpha` (valid signature over the empty body) | 405 from agentgateway (proposed, webhook policy, I-06-29) |
| GitHub body of 2 MiB | 413 (proxy, 1 MiB limit) |
| Endpoint `api` set to `internal: false, external: false` | all `…/api/…` URLs → 404; `adc-ep-api-*`, the `ep-api` rules and the `api` entries/routes are removed; `adc-cred-api-bearer-token` kept (A-07); Endpoint `Ready`, `Enabled=False` |

### 9.4 Object count for this example

adc-runtime: 2 Agents, 2 AgentTemplates (+1 Helm default), 2 EgressPolicies, 2 ModelConfigs,
3 ConfigMaps, 3 ExternalSecrets (+3 Secrets: 1 inference Credential, 2 gateway tokens);
Helm: 1 Harness. adc-egress: 2 Backends, 2 HTTPRoutes (4 rules), 6 Policies (2 access +
4 credential), 3 ExternalSecrets (+3 Secrets). adc-system: 3 ingress HTTPRoutes
(`adc-ep-github-external`, `adc-ep-api-internal`, `adc-ep-api-external`), 2 agentgateway inbound
HTTPRoutes (4 rules) with 2 rewrite policies and 2 webhook policies (*r6*), 1 routing-table ConfigMap (2 Endpoint entries, 4 routes),
2 ExternalSecrets (+2 Secrets); DNS: 2 hostnames (proposed via external-dns). adc-status:
13 status ConfigMaps. Git: 13 console-object ConfigMaps (4 Credentials, 2 Models, 2 Prompts,
1 Connection, 1 GitRepository, 2 Endpoints, 1 Worker). *(Withdrawn vs r1: 2 LLM Backends/
Routes/Policies, 2 per-Model gateway keys, the `-claude` ModelConfig variants, per-agent
`git.<c>.<m>` keys.)*

---

## 10. GAP list (console features the runtimes cannot express today)

| ID | Console feature | Runtime limitation (evidence) | MVP mitigation |
|---|---|---|---|
| GAP-01 | Model effort values other than `default` for **Anthropic** (adaptive thinking + `output_config.effort`) | kagent `AnthropicConfig` has no thinking/effort field; the Go ADK request builder never sets them; the Anthropic client drops `thinking` blocks and never replays them ([KH] Q2, Q5; [K573:go/adk/pkg/models/anthropic_adk.go:64-117, 350-394, 445-464]). A gateway/proxy injection does not fix the dropped blocks ([KH] Q2). | *Revised 2026-12-10 r6 (`00` §18.1, §18.2):* effort choices are per model from Helm `models.available[]`; Anthropic models list none, so their dropdown offers only `default` (nothing sent). OpenAI models map natively (`reasoningEffort`, §3.2). Anthropic values follow the **upstream kagent PR** (§3.2), planned by the product owner. The LLM route is withdrawn entirely (no longer a future option). |
| GAP-02 | ~~`maxTokens` / sampling parameters with a Claude-family harness~~ | — | **Withdrawn (2026-12-10 r2–r5: single kagent harness for all Workers, no Claude profile, `00` §14.5; every Model field maps).** |
| GAP-03 | Path/method egress rules; several Connections per origin with different Credentials; per-rule credential injection | kagent EgressPolicy is origin-only, no methods, one credential per origin+header ([K] §4) | agentgateway behind a single gateway origin (ADR-003, §2). |
| GAP-04 | Several GitRepositories per Worker, always up to date | kagent workspace: max 1 repo, checkout at preparation only, no fetch at session start, credential only during preparation; not for Python ADK/BYO ([K] §4) | Clone instructions in the system prompt through the gateway (§5.2, FR-112). Switch to workspaces when multi-repo ships (§5.4). |
| GAP-05 | ~~Changing a Worker's harness profile~~ | — | **Withdrawn (2026-12-10 r2–r5: no per-Worker harness; the Harness name `adc-kagent` is fixed in Helm, so `harnessRef` never changes; image changes update the Harness spec only, `00` §14.5).** Sessions after Agent recreation (e.g. Worker delete + re-create): V-11. |
| GAP-06 | Inbound calls with HMAC signatures (webhook Endpoints) and bearer tokens | agentgateway has no HMAC verification ([A] §5); kagent has no inbound trigger endpoint ([K] §6) | *Revised 2026-12-10 r6:* per-type **authentication only** in the **Inbound Auth Proxy** built by this project (`00` §14.4, §18.3); the webhook → A2A conversion is done by agentgateway (§6.4, GAP-38). |
| GAP-07 | Verified per-agent caller identity at the gateway | No verified workload identity without a mesh/mTLS ([A] §3); kagent injection requires the client to send a placeholder header ([K] §4) | Per-agent gateway token injected by kagent (§2.4); prompt instructs agents to send the placeholder; token never visible to the agent. Later: Istio ambient `source.identity`. |
| GAP-08 | ~~`rw-branch` branch-prefix enforcement~~ | — | **Withdrawn (2026-12-10: `00` §13.9 — no enforcement; r2: the branch convention itself is withdrawn, `00` §14.2; the admin reminder about branch rules / token scope remains).** |
| GAP-09 | Prompt metadata and large chains | Prompt library is a label; no description; `dataSources` MaxItems 20 ([K] §5) | Description kept in console (and our own annotation); DM-INV-21 limits distinct Prompts per Worker to 18. |
| GAP-10 | Max concurrency per Worker; invocation mode | Not kagent concepts; one active execution per Session ([K] §6) | *Revised 2026-12-10 r4:* no Worker invocation mode (caller picks the mode per request, §7). `maxConcurrentInvocations` → agentgateway concurrency limit on `<a>-inbound` (§6.3, VERIFY V-22). |
| GAP-11 | Async push callbacks to in-cluster/HTTP URLs | kagent push defaults `allowHttp`/`allowPrivateNetworks` false ([K] §6, `config.push.*`) | *Revised 2026-12-10:* concerns **callers** that register push URLs (the console is no callback target). Platform sets the flags if in-cluster callers need push; otherwise callers poll `GetTask`. |
| GAP-12 | Absolute URLs / cross-host redirects from origins | Path-prefix scheme only routes URLs the agent builds from the base URL (§2.3) | Prompt instruction to rewrite origins; the admin adds extra origins to the Connection where needed (e.g. GitHub `codeload`) — *revised r2:* no Connector catalog supplies them; denied calls are visible as 404 in gateway access logs/traces. |
| GAP-13 | Credential injection into a query parameter | Supported as a `location` kind, exact field not captured ([A] §2) | MVP: header injection only; `in: query` accepted by the schema but the adapter reports `RuntimeReconciled=False, NotSupported` until V-7 is verified. |
| GAP-14 | Glob/regex path rules | Prefix stripping per Connection works only with PathPrefix/Exact matches [GW] | `pathMatch: Prefix|Exact` only (`05` I-4). |
| GAP-15 | Status of agentgateway policies/backends | Status fields of `AgentgatewayPolicy`/`AgentgatewayBackend` not in research | Use HTTPRoute parent conditions [GW] and gateway access logs; revisit after V-12. |
| GAP-16 | ~~Streamed "thinking" in sync-streaming~~ | — | **Withdrawn (2026-12-10: the console no longer relays streams, `00` §13.6). Note: the kagent harness does not stream `thinking_delta` events at all ([K:go/adk/pkg/models/anthropic_adk.go:367-388]).** |
| GAP-17 | Inference egress while an EgressPolicy is attached | kagent adds the model base-URL origin (or the provider default origin) to the agent's egress destinations itself ([K:go/core/internal/translator/adkconfig/builder.go:295-316]); combination with `egressPolicyRefs` not exercised | *Revised 2026-12-10 r3:* the model origin is the provider again (`anthropic.baseUrl` = Model endpoint or default, §3.2); no EgressPolicy entry generated. Check in V-13. |
| GAP-18 | Caller identity on calls into Runtime Agents | `trusted-proxy` ignores `X-User-Id`, trusts an unverified JWT ([K] §6) | *Revised 2026-12-10 r2:* the **Inbound Auth Proxy** forwards a JWT with `sub: endpoint:<e>` (§6.4); NetworkPolicy limits the kagent listener to the ingress Gateway. V-9; shared principal per Endpoint: GAP-36. |
| GAP-19 | AWS Connections: SigV4 request signing per Connection Credential | Not a static header injection; agentgateway `backend.auth.aws` exists ([A] §2) but its use with a per-Connection credential from a materialised Secret is unverified | Spike SP-06; fallback: AWS SigV4 Connections unsupported in MVP (adapter reports `NotSupported`). *Revised r2:* no Connector catalog; applies to any Connection that needs SigV4. (Was `04` GAP-06.) |
| GAP-20 | Credential rotation without restart (UC-14) | Whether kagent (ModelConfig key, EgressPolicy-injected gateway token) and agentgateway (`backend.auth`, `apiKeyAuthentication`) pick up changed Secret data without restart is not stated ([K] §3 `secretHash` suggests yes for models; [K] §4 "live updates" refers to policy changes) | Spike SP-07; fallback: adapter bumps an Agent annotation to force a new revision. (Was `04` GAP-07.) |
| GAP-21 | Token usage per Model/Runtime Agent (FR-153) | Where kagent exposes token usage (A2A task metadata vs GenAI metrics) is not in research ([K] §7) | Spike SP-08; best effort from telemetry. *Revised r3:* inference no longer passes agentgateway, so its LLM metrics are not a source. (Was `04` GAP-08.) |
| GAP-22 | ~~Invocation history (FR-083, no console DB)~~ | — | **Withdrawn (2026-12-10: the console keeps no invocation history, `00` §13.6).** |
| GAP-23 | End-to-end trace (G-6) through the Substrate egress hop | Whether W3C trace context survives kagent's Substrate HTTPS interception to agentgateway is not stated ([K] §1, §7) | Spike SP-11; fallback: correlate by `adc.invocation_id` / log fields. (Was `04` GAP-11.) |
| GAP-24 | Agent name on kagent spans/logs | Attribute carrying the agent name not pinned (assumed `gen_ai.agent.name`; [K] §7 lists `gen_ai.conversation.id`, `a2a.task.id`, `user.id`) | Spike SP-12; fallback: collector `transform` from resource attributes. (Was `04` GAP-12.) |
| GAP-25 | Egress telemetry per Connection | agentgateway tracing/access-log attribute names (route name, rule `sectionName`) not inspected ([A] §7 `schema/tracing.md`) | Spike SP-13; fallback: derive Connection from route name in the collector. (Was `04` GAP-13.) |
| GAP-26 | Prompt edit propagation (FR-066, UC-17) | Whether editing an included prompt-library ConfigMap creates a new kagent Agent revision (or is read per request) is not stated ([K] §5) | Spike SP-18; fallback: adapter writes a content-hash annotation on the AgentTemplate so every Prompt change bumps the revision. (Raised in `07` I-25.) |
| GAP-27 | Agent tools for API calls and git (FR-103) | Stock `golang-adk` image: `git`, BusyBox `wget`; no `curl`, `jq`, `python3`; no HTTP built-in tool; no pre-snapshot install hook; `apk add` fails at runtime (UID 65532) ([KH] Q1, Q3, Q4) | *Resolved 2026-12-10 r3 (`00` §15.5):* this project's own harness image (`FROM golang-adk` + `curl`, `jq`), digest-pinned on Harness `adc-kagent`, rebuilt per kagent release (§5.2.1, V-28). |
| GAP-28 | Default AgentTemplate with platform MCP tools / Skills (`00` §13.2) | kagent has no template inheritance (`template` = inline XOR ref, [K] §2); egress for skill/plugin sources not verified (MCP tool URLs are added automatically, [K:go/core/internal/translator/adkconfig/builder.go:295-302]) | Adapter-side merge (§3.6.1); platform must provide `RemoteMCPServer`s in `adc-runtime`; spike: skills/plugins fetch with `egressPolicyRefs` set. |
| GAP-29 | Console read/write of existing provider entries (`00` §13.8) | ESO PushSecret behaviour for updating single properties of a pre-existing entry and its deletion policy are not covered by research; reveal needs a plaintext copy in the console namespace | §3.1.1 design; mechanics flagged to revisit; spike with the installed ESO version and provider (V-1, V-23). |
| GAP-30 | Inbound A2A through ingress + proxy + agentgateway | SSE pass-through without buffering through the ingress/tunnel/API Gateway, the proxy and the `a2a` backend, and JWT forwarding not verified. *(Card URL rewrite: no longer needed in the MVP — the card is not routed, I-06-23.)* | Spike: `SendMessage`, `SendStreamingMessage`, `GetTask` end to end on both sides (V-19, V-27). |
| GAP-31 | kro / Crossplane storage backends (ADR-001) | Neither project is in `research/`; RGD/XRD field names, per-item fan-out (Worker × Model) and adoption of existing kagent Agents are unverified | Design intent only (`05` §10.3); spike before any migration. |
| GAP-32 | No server-side schema validation / status subresource for ConfigMap storage (ADR-001) | ConfigMaps have neither; Kubernetes CEL cannot parse YAML in `spec.yaml` | Console + controller JSON Schema; VAP for envelope/writer; optional validating webhook; status ConfigMaps in `adc-status` (`05` §2.4–§2.5). |
| GAP-33 | Ingress and DNS per Endpoint side (FR-176) | Ingress controllers/Gateways in front of the proxy, external-dns, Cloudflare tunnel and AWS API Gateway are **not covered by the research files** | Proposed (§6.2): per (Endpoint, side) Gateway API `HTTPRoute adc-ep-<e>-<side>` on the side's Gateway from Helm; DNS via external-dns from route hostnames (one record per side hostname); tunnel/API Gateway configured by the platform. Verify V-26, V-27; `04` owns the Helm schema (I-06-20). |
| GAP-34 | ~~Verbatim pass-through of path segments after the Runtime Agent id to kagent (FR-187)~~ | — | **Resolved (2026-12-10 r6, `00` §18.3): no longer a conflict.** The proxy passes `<rest>` and the query verbatim **to agentgateway**; agentgateway rewrites by design to kagent `POST /agents/<ns>/<a>` and drops them (`ReplaceFullPath` + `:path` transformation, §6.3; V-24, V-30). kagent therefore never sees extra segments; the MVP defines none. |
| GAP-35 | Per-request mode selection via the A2A request form (`00` §17) | kagent returns immediately for `returnImmediately: true` only when it holds an accepted task (`prepared.AcceptedTask`, [K573:go/core/internal/a2agateway/interactions.go:75-79]); otherwise it may run to completion first. Behaviour for `SendMessage` vs `SendStreamingMessage` on all paths not tested | Mode enforcement for webhooks in agentgateway (§6.4); V-25 spike. The webhook accept-timeout of A-02 cannot be expressed in agentgateway (GAP-38); fallback in the proxy (I-06-26). |
| GAP-36 | ~~Per-caller isolation within one Endpoint~~ | The proxy forwards one principal per Endpoint (`endpoint:<e>`). | **Closed — accepted (2026-12-10 r6, `00` §18.5; A-04 accepted):** callers of one Endpoint (for `open`: everyone) share tasks/sessions; to differentiate callers, create several Endpoints. Per-caller identity only after the proxy is replaced (FR-185). |
| GAP-37 | Effort for providers without a typed kagent effort field (*new r6*, `00` §18.1) | Only `OpenAI` has a typed field (`reasoningEffort`). `Anthropic`, `AnthropicVertexAI`, `AzureOpenAI`, `Gemini`, `GeminiVertexAI`, `Ollama`, `Mistral`, `SAPAICore`, `Foundry` have none; `Bedrock` only accepts raw `additionalModelRequestFields` (§3.2 table, evidence there) | Those providers offer only `default` (adapter capability `effortValues`, §11; Helm list validated, DM-INV-41). Bedrock effort via a per-model JSON fragment is possible later but unverified and not offered; Azure OpenAI / Gemini need upstream fields. |
| GAP-38 | Webhook → A2A conversion in agentgateway (*new r6*, `00` §18.3, `02` Q-43) | Building blocks exist (CEL request-body transformation, `toJson`/`uuid`/`json`, `:status` response transformation, conditional `directResponse`; evidence §6.4) but the combination is **not verified end to end**; **stateful delivery-id dedupe** and the **accept timeout with a generated delivery id** (A-02) are not expressible in agentgateway | Design intent: conversion, mode enforcement and the `202 {taskId}` answer in agentgateway (§6.4); verify V-32. MVP without dedupe and accept timeout (redeliveries create new tasks; relies on kagent returning immediately, V-25). Alternative: proxy-side conversion/dedupe/timeout (I-06-26). |

---

## 11. A second Runtime Adapter (neutrality check)

The console core (`04` C6) calls a `RuntimeAdapter` interface; only that implementation knows
runtime kinds. A second runtime would be added like this, without changing any console kind:

1. **Capabilities declaration.** The adapter declares what it supports, e.g.
   `effortValues` **per provider** (*revised r6*: kagent today `openai` → `default, none,
   minimal, low, medium, high, xhigh`; every other provider → `default`; Anthropic values after
   the upstream change, §3.2) — the Helm `models.available[].efforts[]` are validated against it
   (DM-INV-41), `providers` (console providers the adapter maps), `perPathEgress` (native or via a shared gateway), `promptLibrary`
   (native include mechanism vs. pre-rendered text), `maxPromptSources`, `workspaces`
   (none / single / multi), `inboundProtocol` (A2A 1.0 JSON-RPC for kagent) and which modes its
   request forms express, the **inbound rewrite** (target path the gateway rewrites to;
extra path/query are consumed by the gateway, not the runtime, `00` §18.3),
   `pushNotifications`, `defaultTemplate` (platform tools/skills merge). *(`harnessProfiles`,
   `invocationModes`, `reasoning` via gateway body injection: withdrawn r2–r4.)* The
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
5. **Inbound path** (Endpoint → ingress → Inbound Auth Proxy → agentgateway) is
   runtime-independent, including the Endpoint kind, URLs, ingress/DNS and the routing table;
   only the generated per-agent inbound route's backend, path rewrite and request-form
   policies differ (kagent: `a2a` backend, `POST /agents/<ns>/<name>`, A2A 1.0 webhook
   conversion and mode enforcement in agentgateway, §6.3–§6.4); the proxy is
   runtime-independent (authentication only). Replacing the proxy by another API gateway after the MVP (FR-185) changes only the
   routing-table consumer, not the console objects.
6. **Invocation** → not a console concern (`00` §13.6); the adapter only declares which
   protocol callers use (A2A for kagent) so the console can document it next to the Endpoint
   URLs (§7).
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
| V-2 | Service names/ports that agentgateway creates for Gateways `adc-egress` and `adc-ingress` (the proxy's upstream, §6.4 step 5). | agentgateway controller behaviour; else set `runtime.egressGateway.baseUrl` / the proxy upstream explicitly. |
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
| V-14 | ~~Built-in tools of the kagent harness (GAP-27).~~ **Resolved (2026-12-10 r3 by [KH] Q3: `read_file`, `write_file`, `edit_file`, `list_files`, `grep_file`, `bash`, `ask_user`; no HTTP tool).** | — |
| V-15 | Agent revision behaviour when an included prompt-library ConfigMap changes (GAP-26). | kagent translator / revision code. |
| V-16 | ~~LLM route auth (`apiKeyAuthentication` on `x-api-key`, provider key replacement).~~ **Withdrawn (2026-12-10 r2–r5: LLM route withdrawn; r6: not re-openable, the future option is withdrawn too, `00` §18.2).** | — |
| V-17 | ~~AI backend path handling for `/m/<m>/v1/messages` and custom provider host.~~ **Withdrawn (2026-12-10 r2–r5; r6: not re-openable, `00` §18.2).** | — |
| V-18 | ~~Body injection of `thinking` / `output_config.effort` end to end.~~ **Withdrawn (2026-12-10 r2–r5; r6: not re-openable, `00` §18.2).** | — |
| V-19 | A2A through ingress + Inbound Auth Proxy + `adc-ingress`: SSE pass-through, identity header pass-through (GAP-30). *(Revised r6: the card URL rewrite part applies only if the card rule of I-06-23 is adopted.)* | spike. |
| V-20 | The ValidatingAdmissionPolicy CEL of `05` §2.5 (optional-field syntax, map equality on `data`/`labels`) on the target Kubernetes version. | cluster test. |
| V-21 | ArgoCD behaviour with controller-added `metadata.finalizers` on synced ConfigMaps (no OutOfSync, self-heal does not strip them, prune waits for finalizer removal). | ArgoCD docs / test. |
| V-22 | `traffic.rateLimit.concurrency` field shape for a per-route concurrency limit. | AGP lines 3405–3607. |
| V-23 | ESO PushSecret: updating selected properties of a pre-existing provider entry, deletion policy that never deletes it, and an on-demand reveal ExternalSecret (GAP-29). | installed ESO version. |
| V-24 | *(Re-scoped 2026-12-10 r6, `00` §18.3.)* Path handling end to end: `/<e>/<a>/x/%2F?b=2&a=1` reaches **agentgateway** byte for byte (proxy and side ingress: no decoding, re-encoding, reordering; trailing slash kept; no normalisation policy on `adc-ingress`), and **kagent** receives exactly `POST /agents/adc-runtime/<a>` with no extra path and no query. Code basis: [A:crates/agentgateway/src/http/filters.rs:482-498] (`ReplaceFullPath` keeps the query), V-30 (query removal). | e2e test (`07`). |
| V-25 | kagent honours the A2A request form for the three modes: `SendMessage` + `returnImmediately: true` returns a Task without waiting; `SendMessage` returns the final result; `SendStreamingMessage` streams (GAP-35). | [K573:go/core/internal/a2agateway/interactions.go:75-79]; spike. |
| V-26 | DNS automation per side: external-dns (Gateway API HTTPRoute source, `sync` policy) for the side hostnames; record creation for an AWS API Gateway custom domain (MVP) and a Cloudflare tunnel hostname (dev) (GAP-33). | external-dns / platform docs; spike. |
| V-27 | Ingress in front of the proxy (Cloudflare tunnel, AWS API Gateway, the side Gateways) preserves path and query verbatim and does not buffer SSE (GAP-30, GAP-33). | platform test. |
| V-28 | Own harness image: `FROM ghcr.io/kagent-dev/kagent/golang-adk@sha256:…`, `USER root`, `apk add curl jq`, `USER 65532:65532`; digest-pinned `Harness.spec.workload.image`; works with the kagent controller of the same release; rebuild per release ([KH] Q4; [K573:docs/architecture/process-configuration.md:245-249]). | CI build + smoke test. |
| V-29 | ~~Task/session visibility when many callers share the principal `endpoint:<e>` (GAP-36).~~ **Closed (2026-12-10 r6: shared identity accepted, `00` §18.5; GAP-36 closed). Observed behaviour is still documented for callers when SP-33 runs, but it is not blocking.** | — |
| V-30 | *(New r6.)* An `AgentgatewayPolicy` `traffic.transformation.request.set` of `:path` to a CEL string literal, targeted by `sectionName`, replaces path **and** query of the upstream request ([A:crates/agentgateway/src/http/mod.rs:220-226, 365-369]); its order relative to the route's `URLRewrite` filter; works with the `a2a` backend. | e2e test; fallback: `URLRewrite` only (query would reach kagent, which ignores it — documented deviation). |
| V-31 | *(New r6.)* OpenAI effort: `spec.openAI.reasoningEffort` + `maxCompletionTokens` reach the provider as `reasoning_effort` (Chat Completions) / `reasoning.effort` (Responses) for each model listed in `models.available[]` with its `efforts[]` ([K573:go/adk/pkg/models/openai_adk.go:236-237], [K573:go/adk/pkg/models/openai_responses.go:87-89]); unsupported values per model are rejected by the provider, not by kagent. | smoke test per listed model. |
| V-32 | *(New r6.)* agentgateway webhook policy (§6.4): conditional `directResponse` evaluated before the request transformation; request body replaced by the CEL `toJson(...)` A2A 1.0 `SendMessage` (literal escaping of preamble/headers, non-UTF-8 bodies); `A2A-Version` and `Content-Type` set; response transformation sets `:status: 202` and `{"taskId"}` from kagent's response (JSON path `result.task.id` assumed) only on success; body buffering limit ≥ 1 MiB (GAP-38); *(added r6, I-06-29)* a webhook rule without method match plus the `request.method != 'POST'` conditional answers `405` for non-POST requests before any transformation. | [A:crates/agentgateway/src/http/transformation_cel.rs:263-268]; e2e test (`07`). |

GAP numbering: this section and §10 are the **canonical** runtime GAP list for all documents
(`GAP-01`…`GAP-38`; GAP-08, GAP-16, GAP-22 withdrawn on 2026-12-10; GAP-02, GAP-05 withdrawn and GAP-27 resolved in r2–r5; GAP-34 resolved and GAP-36 closed as accepted, GAP-37 and GAP-38 added in r6). `04` refers to these IDs; `07` spikes (SP-xx) reference them.

---

## 13. Issues found

Raised against this document by `07` §8 / `08` §9 and the consistency pass. Precedence: 06 is
authoritative for generated runtime objects (namespaces, object names, header names, egress URL
scheme, ConfigMap keys, gateway-token storage, Prompt include limit); 04 for Helm keys and the
REST contract; 05 for console object fields and the storage envelope.

| ID | Issue | Status |
|---|---|---|
| I-06-1 | Helm keys differed from `04` §9.1 (`runtime.egress.*`, `runtime.kagent.namespace` as runtime namespace, `a2aBaseUrl`, `webhooks.externalBaseUrl`) (`07` I-23). | RESOLVED — §1.1, §2, §7, §9 use `04` keys (`namespaces.*`, `runtime.egressGateway.{name,baseUrl,tokenHeader}`, `runtime.kagent.a2aHost`/`a2aPort` (*revised 2026-12-10:* `a2aBaseURL` withdrawn, `04` §9.1, I-06-17), `endpoints.webhookExternalURL`); values (`adc-runtime`, port 8080, `X-ADC-Gateway-Token`, harness profile shape `{harness, family}`) kept and adopted by `04`. *Superseded in part 2026-12-10 r2–r3:* `endpoints.webhookExternalURL` and harness profiles withdrawn; new keys in I-06-20. |
| I-06-2 | §7 said "invocation id = A2A task id" and state `Waiting` (`07` I-12). | RESOLVED — §7 uses the `04` signed `inv_…` id and state `InputRequired`. |
| I-06-3 | §6 static webhook route matched `/webhooks` without the external path (`07` I-21). | RESOLVED — route matches `<externalPath>/webhooks`; receiver URL from `endpoints.webhookExternalURL`. |
| I-06-4 | §3.5 generated `git.<c>` clone instructions for `ro-api` GitRepositories (`07` I-27, `08` I-5). | RESOLVED — `git.*` keys only for `ro-git`/`rw-branch`; FR-112 updated in `02` (proposed, Q-23).  *Superseded 2026-12-10 r2:* access modes withdrawn; one `git.<c>` key per GitRepository (§3.5).|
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
| I-06-12 | **Inbound Auth Proxy deployable** (ADR-004): separate deployable vs part of the console; build vs adopt. | RESOLVED (2026-12-10 r2, `00` §14.4) — built by this project as a separate deployable for the MVP (§6.1); replaced after the MVP by plugging into another API gateway (FR-185). |
| I-06-13 | **Internal callers**: the internal base URL points at the proxy (through the internal ingress or directly at the proxy Service), so in-cluster callers authenticate per Endpoint type too. Alternative: direct access to `adc-ingress` with NetworkPolicy-only protection — but then kagent's unverified-JWT identity could be forged by any in-cluster caller. | RESOLVED (2026-12-10 r2, `00` §14.1) — Endpoints authenticate per type on both sides, so the internal base URL always reaches the proxy (`04` D-Q-20 withdrawn); the internal-side ingress default remains I-06-22. |
| I-06-14 | ~~**Inference through agentgateway** reverses the earlier ADR-003 scope.~~ | **Withdrawn (2026-12-10 r3: LLM route withdrawn; inference runtime-managed again, §3.2; future option §3.2.1).** *r6: the future option is withdrawn too (`00` §18.2).* |
| I-06-15 | **Thinking-block round trip** in the kagent harness (GAP-01). | *Re-scoped 2026-12-10 r3:* confirmed by [KH] Q5 (blocks dropped at 573be104); not a spike any more but part of the **upstream kagent PR** the product owner plans (§3.2). OPEN until that PR lands; MVP ships `effort: default` only. *Re-scoped 2026-12-10 r6:* effort choices are per model from Helm (`00` §18.1); OpenAI maps natively; the upstream PR remains the path for Anthropic values (GAP-01). |
| I-06-16 | **`curl` not in stock harness images** (§5.2.1). | RESOLVED (2026-12-10 r3, `00` §15.5) — own harness image with `curl`, `jq` (§5.2.1, V-28). |
| I-06-17 | Residual inconsistencies after the 2026-12-10 pass (`04` I-13, I-14, I-15, I-16, I-22): reveal ExternalSecret/Secret namespace listed as `adc-system` in §1.1 but `adc-secrets` in §3.1.1; `runtime.kagent.a2aBaseURL` still named in I-06-1 next to `a2aHost`/`a2aPort`; component still called "SecretWriter"; public edge Gateway not named; reasoning-disabled condition not marked as informational. | RESOLVED — reveal objects only in `adc-secrets` (§1.1, §3.1.1, `04` D-Q-23); `a2aHost`/`a2aPort` only (`a2aBaseURL` withdrawn, `04` §9.1); component renamed **Credential Store** / `CredentialStore` (`04` C5); public edge Gateway `adc-edge` in front of the proxy, `adc-ingress` behind it (§6, §6.1, `04` D-Q-27); `ReasoningDisabledByPlatform` informational, shown on the Model detail page (§3.2, §8, `02` UI-19). |

Issues from the 2026-12-10 r2–r5 decisions (`00` §14–§17):

| ID | Issue | Status |
|---|---|---|
| I-06-18 | `02` UC-22 (async) says the result is retrieved with "the runtime's task path appended after the Runtime Agent id", but kagent serves only JSON-RPC on the bare agent URL; appended paths are passed verbatim and answered 404 by kagent (GAP-34). | OPEN — `02` wording to be aligned by its owner (retrieval = JSON-RPC `GetTask` on the same Endpoint URL, §7); recorded for the product owner in `09` group A; 06 documents the runtime behaviour. **RESOLVED 2026-12-10 r6** (`00` §18.3): extra path/query are consumed by agentgateway and never reach kagent; retrieval is JSON-RPC `GetTask` on the bare URL (§7); GAP-34 resolved. |
| I-06-19 | Async result retrieval on `webhook` Endpoints: `02` FR-180 says async results are retrieved later through the proxy, but webhook senders cannot sign a `GetTask`-style request meaningfully, and the proxy converts every other signed POST into a new message. | OPEN — proposal: not offered on webhook Endpoints (400, §6.4; `05` DM-Q-18); results visible in kagent and telemetry; a caller needing results subscribes the Worker to a `bearer-token` Endpoint too. Product-owner decision (`09` group A). **RESOLVED 2026-12-10 r6** (`00` §18.4; A-03 accepted): webhooks are input-only; no result retrieval (§6.4, §7). |
| I-06-20 | New Helm keys proposed here (`inbound.internal/external.{baseUrl, ingress, dns}`, `inbound.proxy.*`, `runtime.kagent.harness.{name,image}`, `runtime.kagent.defaultTemplate`) replace `endpoints.agents.*`, `endpoints.webhookExternalURL`, `webhooks.defaultId`, `runtime.kagent.harnessProfiles`, `runtime.kagent.reasoning`, `runtime.egressGateway.llmBaseUrl`. | RESOLVED (final pass) — adopted by `04` §9.1 (`04` I-27), which adds `inbound.<side>.ingress.create` and further `inbound.proxy.*` keys. |
| I-06-21 | Shared principal `endpoint:<e>` for all callers of an Endpoint (GAP-36): possible cross-caller task/session visibility, especially on `open` Endpoints. | OPEN — verify V-29; product decision whether `open` Endpoints are acceptable for task-retrieval methods. **RESOLVED 2026-12-10 r6** (`00` §18.5; A-04 accepted): shared identity accepted; GAP-36 closed, V-29 closed. |
| I-06-22 | Internal side without a generated ingress (base URL directly at the proxy Service) vs an internal Gateway with DNS: both are supported by the proposed Helm shape; which one is the default is open. | OPEN — proposal: internal Gateway + DNS when the platform has one; else the proxy Service URL (DNSReady `NotManaged`). **RESOLVED 2026-12-10 r6** (A-13 accepted): proposal adopted (§6.2). |

Issues from the 2026-12-10 decisions, round 6 (`00` §18):

| ID | Issue | Status |
|---|---|---|
| I-06-23 | **Agent card not routed** (`00` §18.3): the card is a `GET` on an extra path element; agentgateway forwards only the rewritten A2A `POST`, so the card (previously served, with URL rewriting, on `open`/`bearer-token` Endpoints) is unavailable in the MVP. A2A clients that discover via the card need the Endpoint URL configured directly. | OPEN (aligned r6) — `02` FR-189 now states the card is **not exposed through Endpoints in the MVP** (proposed), pending product-owner confirmation as `02` **Q-44** (`04` I-33, `08` I-32; `09` A-39). Later option: an explicit agentgateway `GET` rule `/<e>/<a>/.well-known/agent-card.json` → kagent card path on `open`/`bearer-token` rules (V-19). |
| I-06-24 | **New Helm keys** proposed in r6: `models.available[].{provider, modelId, displayName, efforts[]}` (`05` §3.2.1), `defaults.<kind>.{permissions.{adminEdit, adminConnect, adminRelate}, …}` (`05` §2.2.1), `inbound.proxy.instances[].{name, sides, replicas, ports}` (replaces `inbound.proxy.service` / `inbound.proxy.ports`), `inbound.proxy.webhook.{acceptTimeout, dedupeWindow}` (fallback only). | RESOLVED (2026-12-10 r6) — adopted by `04` §9.1 (`04` I-30). Withdrawn keys (`runtime.kagent.reasoning`, `runtime.egressGateway.llmBaseUrl`, `inbound.proxy.service/ports`) are rejected with a message naming the replacement (A-08 (a), accepted 2026-12-10 r6). |
| I-06-25 | **Console provider `openai`** added to offer the only native effort mapping (`05` §3.2, I-30); `02` FR-050 lists only Anthropic examples. | RESOLVED (2026-12-10 r6) — `02` FR-050 / FR-056 take provider and model id from the Helm model list (OpenAI `reasoningEffort` named in FR-054 / Q-37); no effect if installers list only Anthropic models. |
| I-06-26 | **Webhook conversion location** (`00` §18.3 "proxy does auth only", `02` Q-43): moved to agentgateway as design intent (§6.4); not verified end to end (GAP-38, V-32); dedupe and accept timeout (A-02) not expressible there. | OPEN — design intent: agentgateway. **Alternative/fallback:** the proxy performs conversion, dedupe (`deliveryIdHeader`, `inbound.proxy.webhook.dedupeWindow`) and the accept timeout (`inbound.proxy.webhook.acceptTimeout`, `202` with a proxy delivery id) as in the r5 design — chosen only if V-32 fails or dedupe/accept-timeout are required in the MVP; it extends the proxy beyond "auth only" and needs product-owner agreement. *Aligned r6:* `02` Q-43 RESOLVED (conversion and mode enforcement in agentgateway; fallback D-Q-39 / this item if GAP-38 fails); the accept-timeout / dedupe requirements are conditional on D-Q-39 in `02` (FR-180, UC-10 3f) and put to the product owner as `02` **Q-45** (`04` I-34; `09` A-40) — stays OPEN until Q-45 is answered. |
| I-06-27 | **A2A-shaped bodies on webhook Endpoints:** with conversion in agentgateway, a signed JSON-RPC A2A body (incl. `SendMessage` + `returnImmediately`, which r5 forwarded) is refused with `400` so that a webhook sender can neither pick a mode nor register a push URL (input-only, `00` §18.4). | OPEN — proposal (§6.4); alternative: wrap such bodies as text like any other delivery. Product-owner confirmation: `09` A-41 (`08` I-31). |
| I-06-28 | **A2A 1.0 sweep** (`00` §18.9): method/field names checked against kagent (`SendMessage`, `SendStreamingMessage`, `GetTask`, `ListTasks`, `CancelTask`, `SubscribeToTask`, `GetExtendedAgentCard`, `Create/Get/List/DeleteTaskPushNotificationConfig(s)`, `configuration.returnImmediately`, `configuration.taskPushNotificationConfig`, header `A2A-Version: 1.0`). | RESOLVED — this document uses only these names; no v0.3 names remain. |
| I-06-29 | **`405` for non-POST on `webhook` Endpoints** (`02` FR-179, A-03 accepted; `04` I-32): the generated rules were `POST`-only, so agentgateway answered `404`. | RESOLVED (proposed r6) — `webhook` rules of `<a>-inbound` carry no method match and `<a>-ep-<e>-webhook` gets a first conditional `directResponse` `405` (`Allow: POST`) for `request.method != 'POST'` (§6.3, §6.4); verified as part of V-32. If V-32 shows that this cannot be expressed, agentgateway answers `404` and `02` FR-179 needs revisiting. `open`/`bearer-token` rules stay `POST`-only (`404`). |
