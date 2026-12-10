# 03 — Architecture Decisions (proposed)

Status of every ADR below: **Proposed** — made by the design session to unblock detailed
design; each needs product-owner confirmation. Evidence for runtime facts is in
`docs/research/kagent.md` (kagent `main` @ a7a377f2, API `api.kagent.dev/v1alpha3`) and
`docs/research/agentgateway.md` (agentgateway v1.8.1, `agentgateway.dev/v1alpha1`). Runtime
facts verified after those files were written are cited with a file path in the same clones
(`/tmp/kagent` @ a7a377f2, `/tmp/agentgateway` @ b6313bb).
Runtime gaps are numbered canonically in `06-runtime-mapping.md` §10 (GAP-xx).

ADRs marked **Revised** were corrected during the cross-document consistency pass to match
the verified runtime facts and the detailed design (`04`–`06`); the note under each says what
changed. Their status remains **Proposed**. ADRs marked **Rewritten (2026-12-10)** were
replaced to apply the product-owner decisions in `00-inputs.md` §13, which supersede anything
conflicting.

## ADR-001 Console objects are ConfigMaps in the GitOps repo, behind a modular StorageBackend

*Rewritten (2026-12-10, `00` §13.11):* the earlier decision ("console-owned CRDs in
`console.adc.dev/v1alpha1`") is replaced. The CRD option survives as one of the pluggable
backends below.

**Decision.**

* Every console object (Worker, Model, Connection, GitRepository, Prompt, Credential) is a
  **Kubernetes ConfigMap** declared as a YAML manifest in the GitOps repo and synced by ArgoCD
  into the objects namespace (`adc-objects`). One object = one ConfigMap = one file.
* **Envelope** (full definition in `05` §2.0):
  * ConfigMap name `<kind-lowercase>.<object-name>` (e.g. `worker.triage`). Console names are
    DNS labels without dots, so the dot makes the name unique across kinds in one namespace.
  * Annotation `console.adc.dev/kind: <Kind>` (the console kind, `00` §13.11) and annotation
    `console.adc.dev/schema-version: v1alpha1` (the version of the kind's schema).
  * Labels for selection: `console.adc.dev/managed: "true"`, `console.adc.dev/kind:
    <kind-lowercase>`, `console.adc.dev/name: <object-name>`.
  * Data key **`spec.yaml`**: the object's spec as typed YAML. It is the only data key.
* **Schema validation.** The console owns one **JSON Schema per (kind, schema-version)**,
  generated from the Go types in `05` (the logical schema). The console API validates every
  save against it; the controller re-validates what it reads from the cluster. Optional
  in-cluster guards: a **ValidatingAdmissionPolicy** on ConfigMaps in `adc-objects` (envelope
  shape and writer identity; CEL cannot parse the YAML in `spec.yaml`) and an optional
  validating webhook in `adc-controller` that runs the same JSON Schema.
* **Status is never in git and never on the spec ConfigMap.** ConfigMaps have no status
  subresource. The controller writes one **status ConfigMap per object** into a separate
  status namespace (`adc-status`, Helm `namespaces.status`), same name as the object
  ConfigMap, data key `status.yaml`, label `console.adc.dev/status: "true"`. The ArgoCD
  Application does not include that namespace, so ArgoCD neither diffs nor prunes it.
  *Why not annotations on the object ConfigMap:* (1) ArgoCD self-heal and diffing operate on
  the object ConfigMap; controller-written annotations would make it drift from git (or need
  `ignoreDifferences` rules per annotation); (2) every status write would change the watched
  object's `resourceVersion` and wake every informer on spec objects; (3) annotation size is
  limited to 256 KiB in total and status (Runtime Agent lists, effective egress) can be large;
  (4) RBAC: the controller would need update rights on the spec objects, which the admission
  policy otherwise restricts to ArgoCD. A separate namespace gives the controller exclusive
  write rights to status and keeps spec objects write-protected.
* **Git contains only console objects** (the ConfigMaps above), never kagent, agentgateway or
  ESO kinds and never status. Runtime objects are derived state, regenerated in-cluster by the
  Runtime Adapter (ADR-002). Commit rules (one commit per user change; acting user's IdP
  subject in the message) are unchanged (`05` §8).

**Modular storage: `StorageBackend` + `ObjectCodec`** (Go interfaces in `05` §10.1). The
console core (API, PolicyEngine, controller, Prompt Renderer) works only with the logical
console object model (the Go types of `05` §3). A storage backend supplies:

1. an **ObjectCodec**: logical object ⇄ manifest file(s) in git (path, canonical YAML,
   envelope) and ⇄ live cluster object(s);
2. a **reader/watcher** of the live objects (informers);
3. a **StatusStore** (where controller-written status lives);
4. **capabilities**: server-side schema validation, native status, whether it *composes
   runtime objects itself*.

| Backend | Git content | Schema enforcement | Status | What moves out of the console |
|---|---|---|---|---|
| **`configmap` (MVP)** | ConfigMaps with the envelope above | console JSON Schema; VAP for envelope/writer | status ConfigMaps in `adc-status` | nothing |
| `crd` | Custom resources `console.adc.dev/<v>` (the former ADR-001 design, `05` §10.3) | CRD OpenAPI + CEL | `.status` subresource | nothing; status store becomes the subresource |
| `kro` | Instances of a kro-generated API defined by a `ResourceGraphDefinition` per console kind | the RGD's schema | the generated API's status | **parts of the Runtime Adapter move into RGD resource templates**: the per-object, one-to-one mappings (Model → ModelConfig + LLM route, Prompt → prompt ConfigMap, Connection origin → AgentgatewayBackend/HTTPRoute/policies, Credential → ExternalSecret). Cross-object logic stays in the adapter/controller: Worker × Model fan-out, prompt rendering, gateway-token generation and the per-Connection key aggregation, permission checks. |
| `crossplane` | Composite resources (XRs) of a `CompositeResourceDefinition` (XRD) per console kind | the XRD's schema | XR status (composed-resource readiness) | **most of the Runtime Adapter moves into Composition functions** (a function pipeline can run the adapter's Go mapping code); the console controller keeps cross-object validation and the console-side status aggregation. |

The kro and Crossplane rows are design intent only: neither project is covered by `research/`,
so their field names and capabilities (e.g. per-item fan-out in kro) are **not verified**
(`06` GAP-31, spike). The backend is selected per installation (Helm `storage.backend`,
default `configmap`). Changing backends is a migration (`05` §10.3), not a runtime switch.

*Alternative considered:* CRDs from the start (the earlier ADR-001). Not chosen by the product
owner for MVP; CRDs remain the first migration target because they add server-side schema
validation, a status subresource and per-kind RBAC.

*Consequences:* all console kinds share ConfigMap RBAC (per-kind RBAC is not possible; only
ArgoCD writes them, so this is acceptable); `metadata.generation` is not maintained for
ConfigMaps, so "observed" tracking uses a hash of `spec.yaml` plus the change-id annotation
(`05` §2.4); ConfigMap data is limited to 1 MiB, well above the largest object (Prompt
≤ 64 KiB).

## ADR-002 Runtime Adapter is an in-cluster controller

* A **Runtime Adapter** controller reconciles console objects (read through the
  StorageBackend, ADR-001) into runtime objects (kagent
  Agent/AgentTemplate/ModelConfig/EgressPolicy/prompt ConfigMaps; agentgateway
  HTTPRoute/AgentgatewayBackend/AgentgatewayPolicy for egress, inference and inbound routing;
  ESO ExternalSecrets) and writes runtime state into the console StatusStore.
* The adapter is selected per installation (Helm `runtime.adapter: kagent`). The console
  API/UI never touch runtime kinds directly. **The console does not invoke agents** (ADR-006),
  so there is no runtime invocation client in the console.
* With the `kro` or `crossplane` storage backends (ADR-001) part of this adapter is
  implemented as compositions instead; the adapter interface stays the boundary.

*Revised:* Helm key name aligned with `04` §9.1 (`runtime.adapter`). *Revised (2026-12-10):*
the "Invocation path through an adapter-provided `RuntimeClient`" exception is withdrawn
(`00` §13.6); status is written to the StorageBackend's StatusStore.

## ADR-003 Egress: Connection and GitRepository traffic goes only through agentgateway

* kagent EgressPolicy supports only whole-origin allow, no method filtering, and one header
  credential per origin (research/kagent.md §4). agentgateway supports host+path+method
  routes, per-route credential injection and deny-by-default (research/agentgateway.md §2).
* **Scope.** This ADR covers traffic to the external systems of Connections and
  GitRepositories. *Revised (2026-12-10):* **Model inference traffic also goes through
  agentgateway** — through a per-Model LLM route on the same egress Gateway — because that is
  the only verified way to set Anthropic reasoning effort (ADR-008, `06` §3.2). kagent still
  injects a credential into the inference call (`ModelConfig.apiKeySecret`, injected as
  `x-api-key` for the `anthropic.baseUrl` origin,
  `/tmp/kagent/go/core/internal/translator/credentials.go:263-267`), but that credential is a
  per-Model **gateway key**; the real provider key lives only in the egress namespace and is
  injected by agentgateway. The Runtime Agent never sees either value (FR-053).
* Pattern: each Runtime Agent that uses at least one outbound Connection/GitRepository gets a
  kagent EgressPolicy that allows **only** the in-cluster agentgateway egress origin (plain
  HTTP is allowed for in-cluster origins). Agents address each Connection origin by a path
  prefix on that single origin, `<egress base URL>/c/<connection>/<origin-name>/<path>`
  (`06` §2.3, chosen over per-Connection hostnames). The egress Gateway originates TLS to the
  real origin and injects the Connection's Credential; the agent never sees external
  credentials. The egress Gateway terminates no public inbound traffic; inbound calls enter
  through the ingress Gateway behind the Inbound Auth Proxy (ADR-004).
* **Per-agent authorization**: the kagent EgressPolicy for the gateway origin injects a
  per-Runtime-Agent **gateway token** as header `X-ADC-Gateway-Token`. The token is generated
  by the adapter and stored in secret/ESO (ADR-005), materialised by ESO into the runtime and
  egress namespaces. agentgateway validates it with `apiKeyAuthentication` on each Connection
  origin's route, whose key Secret contains only the tokens of Runtime Agents whose Worker
  contains that Connection. This gives a caller identity without requiring a service mesh
  (Istio ambient + `source.identity` is the later hardening option).
* **Placeholder header requirement**: kagent credential injection *replaces* a placeholder
  header that the client already sends (research/kagent.md §4: e.g.
  `Authorization: Bearer kagent-credential-injected`). Agents must therefore send
  `X-ADC-Gateway-Token: kagent-credential-injected` on every egress call; the generated
  system-prompt section instructs them to (`06` §5.2). Behaviour when the header is absent and
  the exact contract for a custom header with empty prefix are unverified (`06` GAP-07, V-3).
* CONNECT/TLS-interception is not used for MVP.

*Revised:* (1) inference traffic is runtime-managed by kagent, not routed via agentgateway;
(2) placeholder-header requirement of kagent credential injection added; (3) addressing
scheme fixed to path prefix and header/Secret names aligned with `06` §2; (4) clarified that
"terminates nothing inbound" refers to the egress Gateway only (resolves the conflict with
the glossary and ADR-004). *Revised (2026-12-10):* point (1) is reversed — inference is
routed through a per-Model agentgateway LLM route to apply reasoning effort (`00` §13.3).

## ADR-004 Inbound calls pass an Inbound Auth Proxy, then agentgateway, then kagent A2A

*Rewritten (2026-12-10, `00` §13.6/§13.7):* the console-hosted "Webhook Receiver that invokes
via A2A" is replaced. The receiver's verification logic becomes part of the **Inbound Auth
Proxy**.

* **Path:** caller → (dev: Cloudflare tunnel; MVP: AWS API Gateway) → agentgateway public edge
  Gateway `adc-edge` → **Inbound Auth Proxy** → **agentgateway ingress Gateway** `adc-ingress`
  → **kagent A2A endpoint** of the Runtime Agent. The
  console is not on this path.
* **Inbound Auth Proxy** responsibilities: authenticate the caller (MVP: webhook shared secret
  — HMAC signature for providers that sign, e.g. GitHub `X-Hub-Signature-256`, or a static
  shared-token header — read from the Connection's webhook-secret Credential); map Webhook ID →
  Worker → Runtime Agent; for webhook deliveries, wrap the payload into an A2A `SendMessage`
  request (non-blocking); forward an identity the runtime accepts (kagent `trusted-proxy`
  mode, `06` §7.4); never pass caller credentials on. Later auth schemes (OIDC JWT, `00` §12)
  are added here.
* agentgateway has no HMAC verification (research/agentgateway.md §5) and kagent has no
  inbound trigger endpoint (research/kagent.md §6), which is why a proxy is needed in front.
* **Deployable (proposed, open):** the project ships the Inbound Auth Proxy as a **separate
  deployable** (own image, own Helm sub-chart/Deployment, own ServiceAccount), not as part of
  the console process. Reasons: it is on the data path and must stay up when the console is
  down or being upgraded (the console is setup-only); it scales with traffic, not with admin
  activity; and it needs no git or console-API rights — it reads only its routing table and
  webhook secrets. Open question in `06` §13 (I-06-12).
* The proxy's configuration (routing table, verification scheme per Connection) is derived from
  console objects by the controller/adapter (`06` §6); the proxy reloads it when it changes
  (`00` §5 "can be told to reload").
* agentgateway in front of kagent adds per-route rate limiting and A2A agent-card URL rewriting
  (`06` §6).

## ADR-005 Credentials: values only in secret/ESO; git holds references only

* The `Credential` object in git holds metadata + a reference (`source.remoteRef`: store,
  remote key, properties) — never the value.
* *Rewritten (2026-12-10, `00` §13.8):* the console **reads and writes** credential values,
  including entries that **already exist** in the secret provider (`source.type: existing`),
  not only entries it created (`source.type: managed`). Mechanism, through the **Credential Store**
  (`CredentialStore` interface, `04` C5; formerly "SecretWriter"):
  * **Write** (create, update, rotate, generate webhook secret): the Credential Store writes the
    value into a Kubernetes Secret in the console's secrets namespace and an ESO **PushSecret**
    pushes it to the provider entry `remoteRef`. For `existing` entries the push updates only
    the referenced properties; the console never deletes an `existing` entry.
  * **Read** (reveal, allowed only per permission rules, DM-INV-09): an ESO **ExternalSecret**
    materialises the entry into a console-namespace Secret, which the console API reads on an
    audited reveal request.
  * Runtime namespaces receive values via ESO `ExternalSecret` objects generated by the
    Runtime Adapter (never via git).
  * **Mechanics are to be revisited** (`00` §13.8): PushSecret update policy for existing
    entries, avoiding a long-lived plaintext copy in the console namespace, and the
    Kubernetes-backed-store case are open (`06` GAP-29, spike).
* Gateway tokens (ADR-003) and per-Model gateway keys are written by the Runtime Adapter
  through the same CredentialStore library and follow the same rule (never in git or status).

*Revised:* gateway-token storage added (`06` §2.4 is authoritative for it). *Rewritten
(2026-12-10):* read/write of existing entries via PushSecret/ExternalSecret.

## ADR-006 The console is setup-only; agents are called through the inbound path

*Rewritten (2026-12-10, `00` §13.6/§13.7):* the earlier ADR ("Invocation via kagent A2A behind
a RuntimeClient interface": sync/streaming/async invocation by the console, push callbacks to
the console, console-minted JWT) is **withdrawn**. The console does not invoke agents and keeps
no invocation history.

* **Inbound path:** caller → Inbound Auth Proxy → agentgateway ingress Gateway → kagent A2A
  JSON-RPC endpoint `POST /agents/<namespace>/<agent>` on the kagent controller API listener
  (research/kagent.md §6). The invocation mode of a Worker (`sync`, `async`,
  `sync-streaming`) is runtime configuration and documentation for callers; it maps to the A2A
  method the caller uses (`SendMessage`, `SendMessage` with `returnImmediately`,
  `SendStreamingMessage`).
* **What the console does:** it generates the routing configuration (agentgateway routes per
  Runtime Agent, `06` §6; Inbound Auth Proxy routing table) and **displays the endpoint URLs**
  of each Runtime Agent: `<base-url>/<worker-name>-<model-name>`, once for the **internal**
  base URL (mandatory) and, if configured, once for the **external** base URL (optional: external
  agent access may be disabled, `02` FR-141, `04` D-Q-21), from Helm values
  (`endpoints.agents.internalBaseUrl`, `endpoints.agents.externalBaseUrl`; `04` owns the Helm schema). Example:
  base `https://api.example.com/agent`, Worker `review`, Model `haiku-low` →
  `https://api.example.com/agent/review-haiku-low`.
* **Identity forwarding** is the proxy's job: kagent `trusted-proxy` mode ignores `X-User-Id`
  and takes the principal from a forwarded JWT whose signature it does not verify
  (research/kagent.md §6). The kagent A2A listener must therefore be reachable only from
  agentgateway (NetworkPolicy; platform), and the proxy/gateway must strip any client-supplied
  identity header. Exact header/claims: `06` GAP-18, V-9.
* **Async results** are delivered by kagent push notifications to a URL the *caller* supplies
  (`taskPushNotificationConfig.url`), or polled with `GetTask`; the console is not a callback
  target. Callers inside the cluster need kagent `config.push.allowHttp`/`allowPrivateNetworks`
  (`06` GAP-11).

## ADR-007 Prompts → kagent prompt-library ConfigMaps

* Each console Prompt referenced by at least one Worker with a Runtime Agent becomes **its own
  ConfigMap** `adc-prompt-<prompt>` (key `prompt`) labelled `kagent.dev/prompt-library: "true"`
  (a label, not an annotation; research/kagent.md §5) in the runtime namespace. Inline chain
  text and system-generated sections (Connections usage, GitRepository clone instructions)
  are keys in one per-Worker ConfigMap `adc-worker-<worker>`.
* A Worker's prompt chain is rendered as `promptTemplate.dataSources` (one entry per distinct
  ConfigMap, alias = ConfigMap name) + `{{include "<configmap>/<key>"}}` lines in the
  generated AgentTemplate `systemPrompt`.
* **User text is never template-evaluated.** `systemPrompt` is a Go template; it contains only
  adapter-generated `include` lines. Prompt and inline text live only in ConfigMap values,
  which kagent includes verbatim (included text is not re-rendered).
* **Include limit.** `dataSources` has MaxItems=20, so a Worker may reference at most
  **18 − D distinct Prompts**, where D is the number of data sources of the default
  AgentTemplate (ADR-008; D = 0 by default) (20 − 1 per-Worker ConfigMap − 1 reserve − D),
  declared as an adapter capability and validated on save (`05` DM-INV-21).
* These runtime prompt ConfigMaps are generated in the runtime namespace and are unrelated to
  the console-object ConfigMaps of ADR-001 (different namespace, no `console.adc.dev/managed`
  label).

*Revised:* per-Prompt ConfigMaps instead of keys in one shared ConfigMap; include limit added;
template-injection safety rule added (`06` §3.3, §5). *Revised (2026-12-10):* include limit
accounts for default-template data sources.

## ADR-008 Worker → kagent objects; harness and default AgentTemplate; reasoning effort

* One console Worker with N Models → N kagent Agents named `<worker>-<model>`, each referencing
  its own AgentTemplate `<worker>-<model>` (prompt, model ref).
* *Revised (2026-12-10, `00` §13.1):* **Harness.** Workers use the multi-provider **kagent
  harness** by default (harness profile `default` → Harness `adc-kagent`, kagent family,
  rendered by the console chart). The **Claude** and **Codex** harnesses are only for
  specialized Workers that need Claude- or Codex-specific features: an **admin-only per-Worker
  override** of the harness profile (`05` DM-INV-27). Harness ref is immutable in kagent, so
  changing the profile = delete and recreate the Agent (`06` GAP-05).
* *New (2026-12-10, `00` §13.2):* **Default AgentTemplate.** MCP tools and Skills are preset by
  the platform in a **default AgentTemplate** (Helm-configured, rendered by the chart in the
  runtime namespace, one per harness profile) and are **not editable in the console**. kagent
  has no template inheritance (`Agent.spec.template` is exactly one of `inline`/`ref`,
  research/kagent.md §2), so the adapter merges: the generated per-agent AgentTemplate is a
  copy of the default template's spec in which the console **owns exactly** `modelConfig`,
  `description`, `systemPrompt` and `promptTemplate` (console data sources appended after the
  default's). All other fields (`tools`, `skills`, `plugins`, `outputSchema*`) come from the
  default template verbatim. Merge rule detail in `06` §3.6.1.
* *Revised (2026-12-10):* the Claude harness accepts only `baseUrl` among Anthropic options and
  rejects `maxTokens` (research/kagent.md §3). This now matters **only for specialized Workers**
  with the Claude harness profile; with the default kagent harness every Model setting maps
  (`06` GAP-02).
* *Rewritten (2026-12-10, `00` §13.3):* **Reasoning effort.** Model `reasoning` (effort
  `low|medium|high`, proposed) maps to Anthropic **adaptive thinking** (`thinking: {type:
  adaptive}`) plus **`output_config.effort`**. Findings:
  * kagent: `AnthropicConfig` has no thinking/effort/extra-body field (research/kagent.md §3),
    and the kagent harness builds the Messages request from a fixed set of fields
    (`/tmp/kagent/go/adk/pkg/models/anthropic_adk.go:64-117`: model, max_tokens, system,
    temperature/top_p/top_k, `output_config.format`, tools, cache breakpoints). Only headers
    are configurable (`defaultHeaders`). **No way to set the body field through kagent.**
  * agentgateway: an AI backend policy can **override or compute request-body fields**:
    `AgentgatewayPolicy.spec.backend.ai.overrides[] {field, value}` and
    `.transformations[] {field, expression}` (CEL; `llmRequest` is the raw request, `merge`
    joins maps)
    (`/tmp/agentgateway/controller/api/v1alpha1/agentgateway/agentgateway_policy_types.go:2512-2577`,
    `/tmp/agentgateway/crates/agentgateway/src/llm/policy/mod.rs:860-896`,
    `/tmp/agentgateway/schema/cel.md:153`, `/tmp/agentgateway/schema/cel-functions.md:27`). The
    Anthropic Messages request type keeps `output_config.effort` and passes unknown fields such
    as `thinking` through (`/tmp/agentgateway/crates/llm/src/types/messages.rs:14-45`).
  * **Design:** ModelConfig `anthropic.baseUrl` → a **per-Model agentgateway LLM route** that
    injects `thinking: {type: adaptive}` and merges `effort` into `output_config` (keeping a
    structured-output `format` kagent may send), and injects the provider API key (`06` §3.2).
  * **Risk (GAP-01, spike):** the kagent harness discards `thinking` blocks from responses
    (`anthropic_adk.go:350-392, 446-463` keep only `text` and `tool_use`), so they are not sent
    back on the next turn of a tool loop. Whether the Anthropic API accepts that with thinking
    enabled must be verified end to end before the mapping is switched on. Until then the
    adapter can generate the route without the thinking injection (Helm flag
    `runtime.kagent.reasoning.enabled`, default `false`) and reports the informational condition
    `SettingsApplied=False, ReasoningDisabledByPlatform`, which the Model detail page displays
    (`02` UI-19, `05` §3.2).

*Revised:* separate AgentTemplate per Runtime Agent; default Harness name and Claude-harness
restriction added; status naming aligned with `05`/`06`. *Revised (2026-12-10):* harness
default/override, default AgentTemplate merge, reasoning via agentgateway LLM route.

## ADR-009 Observability

* One OpenTelemetry Collector (dev) receiving OTLP from console, controller/adapter, Inbound
  Auth Proxy, kagent (config.telemetry / runtimeDefaults.telemetry) and agentgateway (OTLP
  traces, access logs); exporting traces → Tempo, metrics → Prometheus remote-write → Thanos,
  logs → Loki. kagent logs are **not** exported over OTLP (research/kagent.md §7): stdout JSON
  logs are collected by the collector's filelog receiver. agentgateway metrics are scraped from
  its Prometheus endpoint `:15020/metrics`.
* W3C `traceparent` propagated caller → Inbound Auth Proxy → agentgateway (ingress) → kagent →
  agentgateway (egress/LLM) → origin. The console shows Grafana deep links per Runtime Agent
  (it holds no invocation records). Propagation through kagent's Substrate egress hop is
  unverified (`06` GAP-23).

*Revised:* kagent log export and agentgateway metrics scraping made explicit; trace-propagation
gap referenced. *Revised (2026-12-10):* the console is no longer on the invocation path
(ADR-006); the trace starts at the Inbound Auth Proxy.

## ADR-010 Console identity

* Console authenticates users via OIDC (IdP configured in Helm). Role = admin if the
  user is in the configured admin group claim, else user. Group names configurable.
