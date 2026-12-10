# 06 — Runtime Mapping: console kinds → kagent + agentgateway + ESO

Status: draft for review. Console kinds and field names: `05-data-model.md`. Components
(controller core C6, Runtime Adapter C7, Webhook Receiver C11, RuntimeClient C10, SecretWriter
C5): `04-detailed-design.md`. Decisions followed: ADR-002, ADR-003, ADR-004, ADR-005, ADR-006,
ADR-007, ADR-008 (`03-architecture-decisions.md`).

**Sources of runtime field names.** Every kagent and agentgateway field below is taken from
`research/kagent.md` (kagent `main` @ a7a377f2, `api.kagent.dev/v1alpha3`) and
`research/agentgateway.md` (agentgateway v1.8.1, `agentgateway.dev/v1alpha1`). Markers:

* **[K]** kagent research, **[A]** agentgateway research;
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
| `adc-objects` (`namespaces.objects`) | Console CRDs only (synced by ArgoCD) | Single source of truth, `05` §1.1. |
| `adc-system` (`namespaces.system`) | Console, controller, Webhook Receiver; ExternalSecrets for webhook shared secrets; static ingress HTTPRoute for `<externalPath>/webhooks` | Console components. |
| `adc-secrets` (`namespaces.secrets`) | Canonical Credential Secrets and gateway-token Secrets written by the SecretWriter (`04` C5), PushSecrets | Source for every ESO materialisation below (Kubernetes-backed store `secrets.storeRef`). |
| `adc-runtime` (`namespaces.runtime`) | kagent `Agent`, `AgentTemplate`, `ModelConfig`, `EgressPolicy`, prompt ConfigMaps, `Harness` profiles, gateway-token and inference-key Secrets (via ESO) | kagent references are **same-namespace only** ([K] §2 `template.ref`, `egressPolicyRefs`; §3 `apiKeySecret`; §5 data sources). Must be in kagent's `global.watchNamespaces` ([K] §8) — platform prerequisite. |
| `adc-egress` (`namespaces.egress`) | agentgateway egress `Gateway` (Helm-rendered), `HTTPRoute`s, `AgentgatewayBackend`s, `AgentgatewayPolicy`s, Connection Credential Secrets, gateway-key Secrets (via ESO) | agentgateway Secret refs are local to the policy namespace ([A] §2 "LocalSecretKeyRef"). Separating it keeps external credentials out of the namespace where agents run. |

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
    console.adc.dev/owner-generation: "3"       # console object's metadata.generation
    console.adc.dev/change-id: "0193aa2c-…"     # console change that produced this version
```

The adapter never sets ArgoCD tracking labels/annotations (e.g. `app.kubernetes.io/instance`),
so ArgoCD neither shows nor prunes runtime objects.

### 1.4 Garbage collection

Cross-namespace `ownerReferences` are not allowed by Kubernetes (console objects live in
`adc-objects`), so GC is label-driven:

1. **Finalizer** `console.adc.dev/runtime-cleanup` on every console object that has generated
   objects. On deletion the controller deletes all objects with
   `owner-kind=<Kind>,owner-name=<name>` in the runtime namespaces, waits for them to disappear,
   then removes the finalizer (FR-076).
2. **Desired-set diff** on every reconcile: the adapter computes the full desired set for an
   owner and deletes labelled objects of that owner not in it (e.g. removing a Model from a
   Worker deletes `<w>-<m>` Agent, AgentTemplate, EgressPolicy, token ExternalSecret, and its
   key in `adc-gwkeys-<c>`; FR-074).
3. **Orphan sweep** every 10 minutes (proposed): labelled objects whose owner no longer exists
   are deleted (covers controller crashes between steps).
4. **Same-namespace ownerReferences** where they help: ESO `creationPolicy: Owner` makes each
   materialised `Secret` owned by its `ExternalSecret` [ESO].
5. Gateway-token entries in secret/ESO (`<prefix>gateway-tokens/<a>`) are deleted by the
   adapter (SecretWriter) after the Runtime Agent is gone.

---

## 2. Egress design

### 2.1 Overview (ADR-003)

```mermaid
flowchart LR
  A["Runtime Agent triage-haiku-low<br/>(kagent, ns adc-runtime)"] -- "HTTP + X-ADC-Gateway-Token (injected by kagent EgressPolicy)" --> G["agentgateway egress Gateway<br/>ns adc-egress :8080"]
  G -- "route /c/github-api-ro/api/... → strip prefix, check token, inject Bearer" --> GH["https://api.github.com"]
  G -- "route /c/widgets-repo/git/... → inject Basic" --> GIT["https://github.com"]
  A -. "inference (key injected by kagent ModelConfig)" .-> LLM["https://api.anthropic.com"]
```

* Each Runtime Agent's kagent `EgressPolicy` allows **only** the in-cluster gateway origin
  (HTTP allowed for in-cluster services, [K] §4) and injects that agent's gateway token.
* agentgateway: deny-by-default (unmatched request → 404, [A] §2), per-route API-key check
  (only agents of Workers attached to the Connection), per-rule credential injection, TLS
  origination to the real origin ([A] §2).
* Inference traffic is runtime-managed (§3.2; Issues I-3 in `05`).

### 2.2 Static objects (Helm chart, not generated)

```yaml
apiVersion: gateway.networking.k8s.io/v1
kind: Gateway
metadata: {name: adc-egress, namespace: adc-egress}
spec:
  gatewayClassName: agentgateway          # default GatewayClass [A] §1
  listeners:
  - name: http
    protocol: HTTP
    port: 8080
    allowedRoutes: {namespaces: {from: Same}}
```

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
   256-bit random token and writes it via the SecretWriter library (`04` C5, linked into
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
| `metadata.name` | `ExternalSecret.metadata.name`, `spec.target.name` [ESO] | `adc-cred-<cred>` | One per consumer namespace: adc-runtime (Model), adc-egress (Connection/GitRepository bindings), adc-system (webhook secrets). Created only where a consumer exists. |
| `spec.source.storeRef` | `spec.secretStoreRef.{kind,name}` [ESO] | copy; default Helm `secrets.storeRef` | |
| `spec.source.remoteKey` | `spec.data[].remoteRef.key` [ESO] | copy | |
| `spec.source.properties` | `spec.data[].remoteRef.property` [ESO] | `value` → key `value`; basic-auth → keys `username`, `password` | |
| `spec.source.version` | `spec.data[].remoteRef.version` [ESO] | copy if set | VERIFY V-1 |
| `spec.rotation.refreshInterval` | `spec.refreshInterval` [ESO] | copy | |
| `spec.valueVersion` | annotation `force-sync` on the ExternalSecret [ESO] | `"<valueVersion>"` | Forces an immediate refresh on rotation (UC-14). |
| binding `encoding: basic` | `spec.target.template.data` [ESO] | adds key `basic.<username>` = `b64enc(username ":" value)`; for basic-auth: key `basic` = `b64enc(username ":" password)` | agentgateway only prepends a prefix to a Secret value ([A] §2), so encoding is done by ESO templating. |
| `type: webhook-shared-secret` + `rotation.overlapSeconds` | additional data key `previous` | copy property `previous` | Receiver accepts both during overlap (Q-13). |
| `spec.type`, `generation`, flags, description | — | not mapped | Console-only. Generation runs in SecretWriter. |

Status back-mapping: ExternalSecret `Ready` condition [ESO] → `Credential.status.materializations[]`
and condition `SecretResolved`; kagent `ModelConfig.status.secretHash` ([K] §3) shows that kagent
observed a rotated inference key.

### 3.2 Model → kagent ModelConfig

| Console field | kagent field ([K] §3) | Transform | Notes |
|---|---|---|---|
| `metadata.name` | `ModelConfig.metadata.name` | `adc-model-<m>` | |
| `spec.provider: anthropic` | `spec.provider: Anthropic` | enum map | Further providers map to other kagent enum values (`OpenAI`, `Bedrock`, …) when added to the console enum. |
| `spec.modelId` | `spec.model` | copy | |
| `spec.endpoint` | `spec.anthropic.baseUrl` | copy; omitted if empty | |
| `spec.credentialRef` | `spec.apiKeySecret`, `spec.apiKeySecretKey` | `adc-cred-<cred>`, `value` | Secret in adc-runtime via §3.1. Key is injected by kagent/Substrate, never visible to the agent ([K] §3) — FR-053. |
| `spec.maxTokens` | `spec.anthropic.maxTokens` | copy | Only for the kagent (ADK) harness; the Claude harness rejects it ([K] §3) → GAP-02. |
| `spec.parameters.temperature` / `topP` / `topK` | `spec.anthropic.temperature` / `topP` / `topK` | copy (strings / int) | Same harness restriction. |
| `spec.parameters.promptCaching` / `cacheTTL` | `spec.anthropic.promptCaching` / `cacheTTL` | copy | |
| `spec.reasoningLevel` | **none** | not mapped | **GAP-01**: no Anthropic thinking field in ModelConfig ([K] §3). Status `SettingsApplied=False, ReasoningNotSupported`; `unappliedSettings`. |
| — | `spec.stream` | constant `true` | Needed for sync-streaming; harmless for sync/async ([K] §3 default true). |
| flags, description | — | not mapped | |

Harness-specific variants: if any Worker using Model `<m>` has a harness profile of the
**Claude** family, the adapter additionally generates `adc-model-<m>-claude` containing only
`provider`, `model`, `apiKeySecret(Key)` and `anthropic.baseUrl` (the only Anthropic option
the Claude harness accepts, [K] §3), and reports the dropped fields in `unappliedSettings`.

Later option (not MVP): set `anthropic.baseUrl` to an agentgateway AI route
(`AgentgatewayBackend.spec.ai.provider.anthropic`, [A] §6) for token metrics/rate limits; the
key would then be injected by the gateway and `apiKeySecret` omitted ([A] §6). Not chosen
because the Claude harness requires `apiKeySecret` unless `actorJwt` ([K] §3).

### 3.3 Prompt → kagent prompt-library ConfigMap

| Console field | Runtime | Transform | Notes |
|---|---|---|---|
| `metadata.name` | `ConfigMap.metadata.name` | `adc-prompt-<p>` | Label `kagent.dev/prompt-library: "true"` ([K] §5; it is a label, not an annotation). |
| `spec.text` | `ConfigMap.data.prompt` | trailing newlines trimmed | Included verbatim; included text is **not** re-rendered ([K] §5), so `{{` in user text is inert. |
| `spec.description` | annotation `console.adc.dev/description` | copy (truncated 256) | kagent has no prompt description ([K] §5); our own annotation is harmless. |
| `spec.format`, flags | — | not mapped | |

Generated only while ≥ 1 Worker with ≥ 1 Runtime Agent references the Prompt.

### 3.4 Connection → agentgateway (egress) + Webhook Receiver config (inbound)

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
| `inbound.*` | Webhook Receiver in-memory config (from CRD informer) + `ExternalSecret adc-cred-<sharedSecret>` in adc-system | — | No per-Connection agentgateway object: agentgateway has no HMAC verification ([A] §5) → ADR-004. |
| `inbound.webhookIdMode` | receiver route table key `/webhooks/<c>/<id>` | `worker-name` → Worker name; `helm-default` → Helm `webhooks.defaultId` | FR-096/FR-097. |
| `connectorRef`, flags, description | — | not mapped | Description is copied into the generated prompt section (§5). |

### 3.5 GitRepository → same as Connection, via its effective Connection

The adapter translates `EffectiveConnection = DeriveGitEgress(spec) ∪ extraRules` (`05` §3.4)
with the §3.4 table (origins `git` = `https://github.com`, `api` = `https://api.github.com`), plus:

| Console field | Runtime | Transform | Notes |
|---|---|---|---|
| `url`, `defaultBranch`, `cloneInstructions`, `accessMode`, `branchPrefixTemplate` | key `git.<c>` (`ro-git`) or `git.<c>.<m>` (`rw-branch`) in ConfigMap `adc-worker-<w>`, included in the AgentTemplate `systemPrompt`. **No `git.*` key for `ro-api`**: it has no git origin; its API endpoints appear only in the `connections` section | console template rendering (§5.2) | MVP workaround (FR-112, FR-102). |
| `credentialRef` | `backend.auth` on every derived rule; git rules `Basic` (`basic.x-access-token`), API rules `Bearer` | §3.1 basic encoding | |
| (future) | `Agent.spec.workspace.repositories[]` `{url, ref, credentialRef}` ([K] §4) | §5.4 | Not used in MVP: max 1 repo, no fetch at session start (GAP-04). |

### 3.6 Worker → kagent Agent / AgentTemplate / EgressPolicy (per Model)

| Console field | kagent field | Transform | Notes |
|---|---|---|---|
| `metadata.name` × `modelRefs[m]` | `Agent.metadata.name`, `AgentTemplate.metadata.name` | `<w>-<m>` | FR-071. |
| `modelRefs[m]` | `AgentTemplate.spec.modelConfig.name` ([K] §2) | `adc-model-<m>` (or `-claude` variant) | |
| `description` | `AgentTemplate.spec.description` ([K] §2) | copy | |
| `systemPrompt[]` | `AgentTemplate.spec.promptTemplate.dataSources[]` + `spec.systemPrompt` with `{{include "<cm>/<key>"}}` lines ([K] §5) | §5.1 | Inline text goes to ConfigMap `adc-worker-<w>`, never literally into `systemPrompt` (template-injection safety). |
| (generated sections) | keys `connections`, `git.<c>[.<m>]` in `adc-worker-<w>` | §5 | |
| `runtime.harnessProfile` | `Agent.spec.harnessRef.name` ([K] §2, **immutable**) | Helm map `runtime.kagent.harnessProfiles.<profile>.harness` → Harness name (`.family` selects the ModelConfig variant, §3.2) | Change ⇒ adapter deletes and recreates the Agent (GAP-05). |
| `runtime.templateProfile` | defaults merged into `AgentTemplate.spec` (none in MVP besides description) | Helm | Tools/skills/plugins are not MVP (inputs §12). |
| — | `Agent.spec.template.ref.name` ([K] §2) | `<a>` | Separate AgentTemplate (not `inline`) so the template revision is inspectable and diffable on its own. |
| `connectionRefs[outbound]`, `gitRepositoryRefs` | `Agent.spec.egressPolicyRefs: [{name: <a>-egress}]` ([K] §2, max 16) | one EgressPolicy with one destination (gateway) | Omitted if the Worker has no outbound Connections/GitRepositories (deny-all except runtime-managed inference, GAP-17). |
| same | key `<a>` in `adc-gwkeys-<c>` for each used `<c>` | §2.4 | |
| `connectionRefs[inbound]` | Webhook Receiver route `/webhooks/<c>/<id>` → `<w>-<targetModel or first model>` | — | Nothing in kagent ([K] §6: no inbound trigger). |
| `invocationMode` | — (console RuntimeClient method choice, §7) | — | Not a kagent concept (GAP-10). |
| `maxConcurrentInvocations` | — (console-enforced) | — | GAP-10. |
| flags | — | not mapped | |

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
You may create and push branches ONLY under "{{.BranchPrefix}}", e.g.
  git -C {{.Directory}} push origin HEAD:refs/heads/{{.BranchPrefix}}<short-topic>
Never push to {{.DefaultBranch}} or any other branch.
{{- else}}
This repository is read-only for you. Do not attempt to push.
{{- end}}
```

This template is evaluated by the **console** (Go `text/template`) when generating the
ConfigMap; the output contains no template syntax and is included verbatim by kagent.

### 5.3 Rendering limits

* Rendered prompt ≤ 256 KiB (DM-INV-20). `adc-worker-<w>` therefore stays below the 1 MiB
  ConfigMap limit.
* Distinct Prompts per Worker ≤ 18 (DM-INV-21: 20 data sources − 1 Worker ConfigMap − 1 reserve).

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

## 6. Inbound webhooks (ADR-004)

Static (Helm-rendered) ingress route; nothing is generated per Connection in agentgateway:

```yaml
apiVersion: gateway.networking.k8s.io/v1
kind: HTTPRoute
metadata: {name: adc-webhooks, namespace: adc-system}
spec:
  parentRefs: [{name: <ingress.gateway.name>, namespace: <ingress.gateway.namespace>}]
  rules:
  - name: webhooks
    matches: [{path: {type: PathPrefix, value: <externalPath>/webhooks}, method: POST}]   # e.g. /adc/webhooks (Helm endpoints.external.url path)
    backendRefs: [{name: adc-webhook-receiver, port: 8080}]
```

An optional `AgentgatewayPolicy` with `traffic.rateLimit` ([A] §8) on this route provides the
per-source rate limit of NFR-005 (values from Helm).

Receiver processing of `POST <externalPath>/webhooks/<c>/<id>` (path of Helm `endpoints.webhookExternalURL`, default `<endpoints.external.url>/webhooks`; `04` E31):

1. Look up Connection `<c>` (must have `inbound`) and Worker by `<id>` (`worker-name` mode:
   Worker named `<id>` that selects `<c>` for inbound; `helm-default`: the single Worker that
   does). Not found / no Runtime Agents → 404 (FR-073, UC-10 3a).
2. Read Secret `adc-cred-<sharedSecret>` (adc-system; keys `value`, `previous`) and verify per
   `inbound.signature` (`hmac-sha256` over the raw body, or `header-token`), constant-time
   (NFR-005). Fail → 401.
3. Build the input message: `payload.preamble`, then `includeHeaders` as `Name: value` lines,
   then the body (≤ `maxBodyBytes`, else 413).
4. Invoke Runtime Agent `<w>-<targetModel|first Model>` **async** (§7) with identity
   `webhook:<c>`; respond `202 {invocationId}`. A duplicate delivery id (if
   `signature.deliveryIdHeader` is set) seen within the receiver's cache window is answered `202`
   with the original invocation id, without a new invocation (`05` §3.3).

---

## 7. Invocation mapping (ADR-006) — kagent A2A

Endpoint: `POST <runtime.kagent.a2aBaseURL>/agents/adc-runtime/<a>` (JSON-RPC), header
`A2A-Version: 1.0` ([K] §6). Base URL is a Helm value (kagent controller listener `:8083`).

| Console mode | A2A method ([K] §6) | Parameters | Console behaviour |
|---|---|---|---|
| `sync` | `SendMessage` | message; no `returnImmediately` | Wait up to the sync timeout (300 s, FR-081). On timeout return 504 with the task id so the user can follow it asynchronously (UC-9 3a/3c). |
| `sync-streaming` | `SendStreamingMessage` (SSE) | message | Relay SSE events to the browser (FR-082). Cancel → `CancelTask`. Event → UI mapping: task status updates → progress/"thinking", artifact updates → partial answer, final status → done/error (VERIFY V-8: which events carry model thinking; GAP-16). |
| `async` (UI choice, API request, all webhooks) | `SendMessage` | `configuration.returnImmediately: true`, `configuration.taskPushNotificationConfig.url: <console callback>` ([K] §6) | Return the console invocation id (`inv_…`, a signed token that wraps the A2A task id and context id; `04` §3.9). Callback on INPUT_REQUIRED / AUTH_REQUIRED / COMPLETED / FAILED / CANCELED / REJECTED ([K] §6). Callbacks may be Ed25519-JWT-signed; the console verifies against kagent's `/.well-known/jwks.json` ([K] §6). Fallback: poll `GetTask` (GAP-11). |
| status / history | `GetTask`, `ListTasks` | task id / agent | FR-083, Q-17 — history is read from the runtime, not stored. |

* **Sessions:** `contextId` = kagent Session; omitted → new Session ([K] §6). The invocation
  panel reuses the `contextId` for follow-up messages in the same chat; webhooks always start a
  new Session. kagent allows **one active execution per Session** ([K] §6) → the console
  serialises messages per `contextId`.
* **Status mapping:** A2A task state submitted/working → `Running`; completed → `Succeeded`;
  failed/rejected → `Failed`; canceled → `Canceled`; input-required/auth-required → `InputRequired`
  (`04` §4.2.13; no interactive continuation in MVP UI except a follow-up message).
* **Identity (corrects ADR-006, `05` I-1):** kagent `trusted-proxy` mode ignores `X-User-Id`
  and takes the principal from a forwarded JWT (`userIdClaim`, default `sub`; signature not
  verified) ([K] §6). The RuntimeClient therefore sends a short-lived console-minted JWT with
  `iss = <console issuer>`, `sub = <IdP subject>` (or `webhook:<connection>`); because the
  signature is not verified by kagent, the kagent controller listener must be reachable only
  from the console namespace (NetworkPolicy; platform). VERIFY V-9: header name/format expected
  in trusted-proxy mode. Alternative: ServiceAccount TokenReview auth with audience
  `kagent-invocation` ([K] §6) — authenticates the console, but then all Sessions belong to the
  console principal (per-user Session ownership lost).
* **Tracing:** the RuntimeClient sends W3C `traceparent`; kagent propagates `tracecontext` by
  default ([K] §7) and the agent → agentgateway hop is traced by agentgateway ([A] §7).

---

## 8. Status back-mapping (runtime → console conditions)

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
| aggregate over agents | all Ready / some / none | Worker `RuntimeAgentsReady` `AllReady` / `SomeRuntimeAgentsNotReady` (Degraded) / `NoRuntimeAgentsReady` (Error) |
| `ModelConfig.status.conditions` `Accepted`, `ResolvedRefs` ([K] §3) | False | Model `RuntimeReconciled=False` |
| `ModelConfig.status.secretHash` | changed | Credential rotation observed (inference) |
| `HTTPRoute.status.parents[].conditions` `Accepted`, `ResolvedRefs` [GW] | False | Connection/GitRepository `EgressRoutesAccepted=False, RouteRejected` |
| `AgentgatewayPolicy` / `AgentgatewayBackend` status | — | Not used (not in research, GAP-15) |
| ESO `ExternalSecret` `Ready` [ESO] | False | Credential `SecretResolved=False`; consumers get `ReferencesResolved=False, ReferenceNotReady` |
| Webhook Receiver readiness (its own metrics/health) | — | Connection `WebhookReady` |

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

Additional console manifests not shown in `05`:

```yaml
apiVersion: console.adc.dev/v1alpha1
kind: Model
metadata: {name: sonnet-medium, namespace: adc-objects}
spec:
  permissions: {adminEdit: true, adminConnect: false, adminRelate: false}
  provider: anthropic
  modelId: claude-sonnet-5-5
  endpoint: https://api.anthropic.com
  credentialRef: {name: anthropic-api-key}
  reasoningLevel: medium
  maxTokens: 16000
---
apiVersion: console.adc.dev/v1alpha1
kind: Prompt
metadata: {name: github-triage, namespace: adc-objects}
spec:
  permissions: {adminEdit: false, adminConnect: false, adminRelate: false}
  text: |
    You triage GitHub issues for acme/widgets.
    For each issue: classify (bug, feature, question), estimate severity, suggest labels,
    and, if it is a small bug, prepare a fix on your own branch and describe it.
```

Helm values used by the adapter in this example:

```yaml
# Key names follow the Helm values schema in 04 §9.1 (authoritative for keys).
namespaces: {objects: adc-objects, system: adc-system, secrets: adc-secrets, runtime: adc-runtime, egress: adc-egress}
runtime:
  adapter: kagent
  kagent:
    namespace: kagent                                                    # kagent controller namespace
    a2aBaseURL: http://kagent-controller.kagent.svc.cluster.local:8083   # VERIFY V-10
    harnessProfiles:
      default: {harness: adc-kagent, family: kagent}
      claude:  {harness: adc-claude, family: claude}
  egressGateway:
    name: adc-egress
    baseUrl: http://adc-egress.adc-egress.svc.cluster.local:8080
    tokenHeader: X-ADC-Gateway-Token
secrets:
  storeRef: {kind: ClusterSecretStore, name: adc-store}
  remoteKeyPrefix: adc/
endpoints:
  external: {url: https://console.example.com}
  webhookExternalURL: ""          # default <endpoints.external.url>/webhooks
webhooks:
  defaultId: adc-default
```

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
# --- Inference Credential materialisation ---
apiVersion: external-secrets.io/v1
kind: ExternalSecret
metadata:
  name: adc-cred-anthropic-api-key
  namespace: adc-runtime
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
# --- Models ---
apiVersion: api.kagent.dev/v1alpha3
kind: ModelConfig
metadata:
  name: adc-model-haiku-low
  namespace: adc-runtime
  labels: {app.kubernetes.io/managed-by: adc-runtime-adapter, console.adc.dev/owner-kind: Model, console.adc.dev/owner-name: haiku-low, console.adc.dev/adapter-version: "1"}
spec:
  provider: Anthropic
  model: claude-haiku-5-5
  apiKeySecret: adc-cred-anthropic-api-key
  apiKeySecretKey: value
  stream: true
  anthropic:
    baseUrl: https://api.anthropic.com
    maxTokens: 8192
    promptCaching: true
    cacheTTL: 5m
  # reasoningLevel=low: no field (GAP-01) → Model status SettingsApplied=False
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
  apiKeySecret: adc-cred-anthropic-api-key
  apiKeySecretKey: value
  stream: true
  anthropic:
    baseUrl: https://api.anthropic.com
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
    You may create and push branches ONLY under "kagent/triage/haiku-low/", e.g.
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
    You may create and push branches ONLY under "kagent/triage/sonnet-medium/", e.g.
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
  annotations: {console.adc.dev/owner-generation: "3"}
spec:
  description: Triages new GitHub issues on acme/widgets and proposes fixes on a branch
  modelConfig: {name: adc-model-haiku-low}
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
  annotations: {console.adc.dev/owner-generation: "3"}
spec:
  description: Triages new GitHub issues on acme/widgets and proposes fixes on a branch
  modelConfig: {name: adc-model-sonnet-medium}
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
  annotations: {console.adc.dev/owner-generation: "3"}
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
  annotations: {console.adc.dev/owner-generation: "3"}
spec:
  template:
    ref: {name: triage-sonnet-medium}
  harnessRef: {name: adc-kagent}
  egressPolicyRefs:
  - name: triage-sonnet-medium-egress
```

### 9.2 Generated in `adc-egress` (agentgateway + ESO)

```yaml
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

Webhook Receiver route table entry (in memory, derived from the CRDs; not a Kubernetes object):

| URL | Verify | Target | Mode | Identity |
|---|---|---|---|---|
| `https://console.example.com/webhooks/github-webhook/triage` | HMAC-SHA256, header `X-Hub-Signature-256`, prefix `sha256=`, Secret `adc-cred-github-webhook-secret` | `triage-haiku-low` (`inbound.targetModel`) | async (`SendMessage`, `returnImmediately: true`) | `webhook:github-webhook` |

### 9.4 Object count for this example

adc-runtime: 2 Agents, 2 AgentTemplates, 2 EgressPolicies, 2 ModelConfigs, 3 ConfigMaps,
3 ExternalSecrets (+3 Secrets). adc-egress: 3 Backends, 3 HTTPRoutes, 9 Policies,
4 ExternalSecrets (+4 Secrets). adc-system: 1 ExternalSecret (+1 Secret). Git: 12 console
manifests (4 Credentials, 2 Models, 2 Prompts, 2 Connections, 1 GitRepository, 1 Worker).

---

## 10. GAP list (console features the runtimes cannot express today)

| ID | Console feature | Runtime limitation (evidence) | MVP mitigation |
|---|---|---|---|
| GAP-01 | Model `reasoningLevel` for Anthropic | kagent `AnthropicConfig` has no thinking/effort field; only OpenAI `reasoningEffort` and Bedrock raw fields ([K] §3) | Stored on Model; not applied; `SettingsApplied=False, ReasoningNotSupported`, UI shows "not applied" (ADR-008). Product-owner question remains open (Q-19). Revisit when kagent adds a field, or route inference through an agentgateway AI backend if it can set thinking parameters (not verified). |
| GAP-02 | `maxTokens` / sampling parameters with a Claude-family harness | Claude harness accepts only `baseUrl` (+ cacheTTL); other options are validation errors ([K] §3) | Default harness profile is the kagent (ADK) harness, where these map. For Claude-family profiles the adapter generates a stripped `adc-model-<m>-claude` and reports dropped fields in `unappliedSettings`. |
| GAP-03 | Path/method egress rules; several Connections per origin with different Credentials; per-rule credential injection | kagent EgressPolicy is origin-only, no methods, one credential per origin+header ([K] §4) | agentgateway behind a single gateway origin (ADR-003, §2). |
| GAP-04 | Several GitRepositories per Worker, always up to date | kagent workspace: max 1 repo, checkout at preparation only, no fetch at session start, credential only during preparation; not for Python ADK/BYO ([K] §4) | Clone instructions in the system prompt through the gateway (§5.2, FR-112). Switch to workspaces when multi-repo ships (§5.4). |
| GAP-05 | Changing a Worker's harness profile | `Agent.spec.harnessRef` is immutable (CEL) ([K] §2) | Adapter deletes and recreates the Agent (same name). Console warns "Runtime Agents will be recreated" and requires confirmation (DM-INV-27); in-flight invocations are terminated; Sessions tied to the old Agent may become unusable (VERIFY V-11). Profiles are pinned on Worker create, so Helm default changes never trigger recreation. |
| GAP-06 | Inbound webhooks with HMAC signatures | agentgateway has no HMAC verification ([A] §5); kagent has no inbound trigger endpoint ([K] §6) | Console Webhook Receiver (ADR-004, §6). |
| GAP-07 | Verified per-agent caller identity at the gateway | No verified workload identity without a mesh/mTLS ([A] §3); kagent injection requires the client to send a placeholder header ([K] §4) | Per-agent gateway token injected by kagent (§2.4); prompt instructs agents to send the placeholder; token never visible to the agent. Later: Istio ambient `source.identity`. |
| GAP-08 | `rw-branch` branch-prefix enforcement (`kagent/<worker>/<model>/`) | Ref names are inside the git pack protocol body; HTTP routes can only allow/deny `git-receive-pack` as a whole. No HMAC/body-parsing policy verified ([A] §5) | Instructions in the prompt + provider-side enforcement configured by the admin (branch protection / rulesets on the default and protected branches, least-privilege token). Status warning on GitRepository if `rw-branch` is used (UC-5 2b). Later: CEL on buffered body or extAuth ([A] §5) to inspect ref updates. |
| GAP-09 | Prompt metadata and large chains | Prompt library is a label; no description; `dataSources` MaxItems 20 ([K] §5) | Description kept in console (and our own annotation); DM-INV-21 limits distinct Prompts per Worker to 18. |
| GAP-10 | Invocation mode and max concurrency per Worker | Not kagent concepts; one active execution per Session ([K] §6) | Console RuntimeClient chooses the A2A method (§7) and enforces `maxConcurrentInvocations` (429 / queue, FR-086). |
| GAP-11 | Async push callbacks to the in-cluster console | kagent push defaults `allowHttp`/`allowPrivateNetworks` false ([K] §6, `config.push.*`) | Platform sets kagent `config.push.allowPrivateNetworks`/`allowHttp` (or the console exposes an HTTPS callback URL); otherwise the console polls `GetTask`. |
| GAP-12 | Absolute URLs / cross-host redirects from origins | Path-prefix scheme only routes URLs the agent builds from the base URL (§2.3) | Prompt instruction to rewrite origins; Connectors add needed extra origins (e.g. GitHub `codeload`); denied calls are visible as 404 in gateway access logs/traces. |
| GAP-13 | Credential injection into a query parameter | Supported as a `location` kind, exact field not captured ([A] §2) | MVP: header injection only; `in: query` accepted by the CRD but the adapter reports `RuntimeReconciled=False, NotSupported` until V-7 is verified. |
| GAP-14 | Glob/regex path rules | Prefix stripping per Connection works only with PathPrefix/Exact matches [GW] | `pathMatch: Prefix|Exact` only (`05` I-4). |
| GAP-15 | Status of agentgateway policies/backends | Status fields of `AgentgatewayPolicy`/`AgentgatewayBackend` not in research | Use HTTPRoute parent conditions [GW] and gateway access logs; revisit after V-12. |
| GAP-16 | Streamed "thinking" in sync-streaming | Which A2A stream events carry model thinking is not documented in research ([K] §6) | Relay all status/artifact events as progress; label as "thinking" only where the event type allows (V-8). |
| GAP-17 | Inference egress while an EgressPolicy is attached | Research does not state whether a ModelConfig endpoint is implicitly allowed when `egressPolicyRefs` is set ([K] §3/§4) | VERIFY V-13; fallback: add the Model origin as an extra EgressPolicy destination without `authentication` (key still injected by ModelConfig). |
| GAP-18 | Per-user identity on invocations | `trusted-proxy` ignores `X-User-Id` ([K] §6) | Console-minted JWT (§7); NetworkPolicy restricting access to the kagent listener. |
| GAP-19 | Cloud provider (AWS) Connector: SigV4 request signing per Connection Credential | Not a static header injection; agentgateway `backend.auth.aws` exists ([A] §2) but its use with a per-Connection credential from a materialised Secret is unverified | Spike SP-06; fallback: AWS Connector manual/unsupported in MVP (adapter reports `NotSupported`). (Was `04` GAP-06.) |
| GAP-20 | Credential rotation without restart (UC-14) | Whether kagent (ModelConfig key, EgressPolicy-injected gateway token) and agentgateway (`backend.auth`, `apiKeyAuthentication`) pick up changed Secret data without restart is not stated ([K] §3 `secretHash` suggests yes for models; [K] §4 "live updates" refers to policy changes) | Spike SP-07; fallback: adapter bumps an Agent annotation to force a new revision. (Was `04` GAP-07.) |
| GAP-21 | Token usage per Model/Runtime Agent (FR-153) | Where kagent exposes token usage (A2A task metadata vs GenAI metrics) is not in research ([K] §7) | Spike SP-08; best effort from telemetry. (Was `04` GAP-08.) |
| GAP-22 | Invocation history (FR-083, no console DB) | `ListTasks` filtering by agent/user, paging and retention not documented ([K] §6) | Spike SP-10; fallback: history view from telemetry (R-07). (Was `04` GAP-10.) |
| GAP-23 | End-to-end trace (G-6) through the Substrate egress hop | Whether W3C trace context survives kagent's Substrate HTTPS interception to agentgateway is not stated ([K] §1, §7) | Spike SP-11; fallback: correlate by `adc.invocation_id` / log fields. (Was `04` GAP-11.) |
| GAP-24 | Agent name on kagent spans/logs | Attribute carrying the agent name not pinned (assumed `gen_ai.agent.name`; [K] §7 lists `gen_ai.conversation.id`, `a2a.task.id`, `user.id`) | Spike SP-12; fallback: collector `transform` from resource attributes. (Was `04` GAP-12.) |
| GAP-25 | Egress telemetry per Connection | agentgateway tracing/access-log attribute names (route name, rule `sectionName`) not inspected ([A] §7 `schema/tracing.md`) | Spike SP-13; fallback: derive Connection from route name in the collector. (Was `04` GAP-13.) |
| GAP-26 | Prompt edit propagation (FR-066, UC-17) | Whether editing an included prompt-library ConfigMap creates a new kagent Agent revision (or is read per request) is not stated ([K] §5) | Spike SP-18; fallback: adapter writes a content-hash annotation on the AgentTemplate so every Prompt change bumps the revision. (Raised in `07` I-25.) |
| GAP-27 | Agent tools for API calls and git (FR-103) | The tools a kagent-harness agent has out of the box (`config.runtimeDefaults.builtinTools`, [K] §8) — in particular an HTTP request tool that can set a custom header, and shell/git — are not documented in research; MCP is not in MVP | Spike SP-21; fallback: a minimal HTTP/git tool via a `RemoteMCPServer` or harness image (would need a product decision since MCP is "not yet"). (Raised in `08` I-3.) |

---

## 11. A second Runtime Adapter (neutrality check)

The console core (`04` C6) calls a `RuntimeAdapter` interface; only that implementation knows
runtime kinds. A second runtime would be added like this, without changing any console kind:

1. **Capabilities declaration.** The adapter declares what it supports, e.g.
   `reasoningLevel`, `perPathEgress` (native or via a shared gateway), `promptLibrary`
   (native include mechanism vs. pre-rendered text), `maxPromptSources`, `workspaces`
   (none / single / multi), `invocationModes`, `pushNotifications`, `harnessProfiles`. The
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
5. **Inbound webhooks** are runtime-independent (Webhook Receiver); only the final
   `RuntimeClient.Invoke` differs.
6. **Invocation** → the runtime's protocol behind `RuntimeClient` (sync / streaming / async
   with callback or polling).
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
| V-8 | A2A streaming event types emitted by kagent harnesses (thinking vs. text). | kagent `a2a-transports.md`, harness code. |
| V-9 | Header and JWT format expected in kagent `trusted-proxy` mode. | kagent `oidc-proxy-authentication.md:85-104`. |
| V-10 | kagent controller Service name for the A2A listener (`:8083`). | kagent Helm chart (`controller.service`). |
| V-11 | Effect of Agent delete/recreate on existing Sessions. | kagent `a2a-gateway.md`. |
| V-12 | Status fields of `AgentgatewayPolicy` / `AgentgatewayBackend`. | agentgateway CRDs. |
| V-13 | Whether a ModelConfig endpoint is implicitly allowed when an Agent has `egressPolicyRefs`. | kagent `credential-injection.md`, compiler code. |
| V-14 | Built-in tools of the kagent harness (HTTP request with custom headers, shell/git) (GAP-27). | kagent `config.runtimeDefaults.builtinTools`, harness code. |
| V-15 | Agent revision behaviour when an included prompt-library ConfigMap changes (GAP-26). | kagent translator / revision code. |

GAP numbering: this section and §10 are the **canonical** runtime GAP list for all documents
(`GAP-01`…`GAP-27`). `04` refers to these IDs; `07` spikes (SP-xx) reference them.

---

## 13. Issues found

Raised against this document by `07` §8 / `08` §9 and the consistency pass. Precedence: 06 is
authoritative for generated runtime objects (namespaces, object names, header names, egress URL
scheme, ConfigMap keys, gateway-token storage, Prompt include limit); 04 for Helm keys and the
REST/invocation contract; 05 for console CRD fields.

| ID | Issue | Status |
|---|---|---|
| I-06-1 | Helm keys differed from `04` §9.1 (`runtime.egress.*`, `runtime.kagent.namespace` as runtime namespace, `a2aBaseUrl`, `webhooks.externalBaseUrl`) (`07` I-23). | RESOLVED — §1.1, §2, §7, §9 use `04` keys (`namespaces.*`, `runtime.egressGateway.{name,baseUrl,tokenHeader}`, `runtime.kagent.a2aBaseURL`, `endpoints.webhookExternalURL`); values (`adc-runtime`, port 8080, `X-ADC-Gateway-Token`, harness profile shape `{harness, family}`) kept and adopted by `04`. |
| I-06-2 | §7 said "invocation id = A2A task id" and state `Waiting` (`07` I-12). | RESOLVED — §7 uses the `04` signed `inv_…` id and state `InputRequired`. |
| I-06-3 | §6 static webhook route matched `/webhooks` without the external path (`07` I-21). | RESOLVED — route matches `<externalPath>/webhooks`; receiver URL from `endpoints.webhookExternalURL`. |
| I-06-4 | §3.5 generated `git.<c>` clone instructions for `ro-api` GitRepositories (`07` I-27, `08` I-5). | RESOLVED — `git.*` keys only for `ro-git`/`rw-branch`; FR-112 updated in `02` (proposed, Q-23). |
| I-06-5 | GAP IDs collided with `04` GAP-01…13 (`07` I-26). | RESOLVED — renumbered to `GAP-01`…`GAP-18`; `04` items without a match added as GAP-19…GAP-25; GAP-26 (`07` I-25) and GAP-27 (`08` I-3) added. |
| I-06-6 | Gateway-token writes "via SecretWriter" but the adapter runs in `adc-controller` without Secret write rights (`07` I-30). | RESOLVED — kept (06 authoritative); `04` links the SecretWriter library into `adc-controller` and grants RBAC in `adc-secrets`. |
| I-06-7 | Webhook-secret ExternalSecret in `adc-system` lacked controller RBAC (`07` I-31). | RESOLVED in `04` §7.5. |
| I-06-8 | Remote key `adc/credentials/<name>` cannot be a Kubernetes Secret name when the store is Kubernetes-backed (`04` I-12). | OPEN — store-specific key mapping must be verified with the installed ESO version (V-1, spike SP-15). |
| I-06-9 | GAP-17/V-13 (Model origin with `egressPolicyRefs`), V-3 placeholder contract, V-4/V-5 key Secret layout, V-9 trusted-proxy header remain unverified. | OPEN — spikes SP-01, SP-02, SP-03, SP-05 (`07` §6). |
