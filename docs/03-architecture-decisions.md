# 03 — Architecture Decisions (proposed)

Status of every ADR below: **Proposed** — made by the design session to unblock detailed
design; each needs product-owner confirmation. Evidence for runtime facts is in
`docs/research/kagent.md` (kagent `main` @ a7a377f2, API `api.kagent.dev/v1alpha3`) and
`docs/research/agentgateway.md` (agentgateway v1.8.1, `agentgateway.dev/v1alpha1`).
Runtime gaps are numbered canonically in `06-runtime-mapping.md` §10 (GAP-xx).

ADRs marked **Revised** were corrected during the cross-document consistency pass to match
the verified runtime facts and the detailed design (`04`–`06`); the note under each says what
changed. Their status remains **Proposed**.

## ADR-001 Console objects are console-owned CRDs, declared in the GitOps repo

* Console kinds (Worker, Model, Connection, GitRepository, Prompt, Credential) are
  Kubernetes custom resources in API group `console.adc.dev/v1alpha1` (group name
  proposed; placeholder until product name is chosen).
* The console API writes them as YAML manifests to the GitOps repo (one commit per
  user change; commit message carries the acting user's IdP subject). ArgoCD syncs
  them to the cluster. This satisfies "everything is a k8s object / Helm value /
  secret/ESO" and keeps the source of truth runtime-neutral: **git contains only
  console kinds, never kagent, agentgateway or ESO kinds.** Runtime objects are derived
  state, regenerated in-cluster by the Runtime Adapter (ADR-002).
* Alternative considered: ConfigMaps carrying console objects (closer to note wording
  "CMs in git repo"). Rejected for MVP because CRDs give schema validation, status
  subresources and RBAC per kind; revisit if CRD install is a deployment problem.

*Revised:* `02-spec.md` FR-136 deferred the "are Runtime-Adapter manifests committed?" choice
(Q-15) to this ADR. Decision applied across all documents: git holds console kinds only;
FR-136, FR-074, UC-2 and UC-13 were reworded accordingly and Q-15 is closed for that point.

## ADR-002 Runtime Adapter is an in-cluster controller

* A **Runtime Adapter** controller reconciles console CRDs into runtime objects
  (kagent Agent/AgentTemplate/ModelConfig/EgressPolicy/prompt ConfigMaps;
  agentgateway HTTPRoute/AgentgatewayBackend/AgentgatewayPolicy; ESO ExternalSecrets)
  and writes runtime state back to console CRD `.status`.
* The adapter is selected per installation (Helm `runtime.adapter: kagent`). The
  console API/UI never touch runtime kinds directly, except the Invocation path which
  goes through an adapter-provided `RuntimeClient` interface.

*Revised:* Helm key name aligned with `04` §9.1 (`runtime.adapter`).

## ADR-003 Egress: Connection and GitRepository traffic goes only through agentgateway

* kagent EgressPolicy supports only whole-origin allow, no method filtering, and one header
  credential per origin (research/kagent.md §4). agentgateway supports host+path+method
  routes, per-route credential injection and deny-by-default (research/agentgateway.md §2).
* **Scope.** This ADR covers traffic to the external systems of Connections and
  GitRepositories. **Model inference traffic does not go through agentgateway**: kagent
  calls the Model endpoint itself and injects the inference key from
  `ModelConfig.apiKeySecret` through its own (Substrate) egress gateway, so the Runtime Agent
  never sees it (research/kagent.md §3; satisfies FR-053). Whether the Model origin must also
  be listed in the agent's EgressPolicy is unverified (`06` GAP-17). Routing inference through
  an agentgateway AI backend is a later option (`04` D-Q-18).
* Pattern: each Runtime Agent that uses at least one outbound Connection/GitRepository gets a
  kagent EgressPolicy that allows **only** the in-cluster agentgateway egress origin (plain
  HTTP is allowed for in-cluster origins). Agents address each Connection origin by a path
  prefix on that single origin, `<egress base URL>/c/<connection>/<origin-name>/<path>`
  (`06` §2.3, chosen over per-Connection hostnames). The egress Gateway originates TLS to the
  real origin and injects the Connection's Credential; the agent never sees external
  credentials. The egress Gateway terminates no public inbound traffic; inbound webhooks enter
  through a separate ingress Gateway (ADR-004).
* **Per-agent authorization**: the kagent EgressPolicy for the gateway origin injects a
  per-Runtime-Agent **gateway token** as header `X-ADC-Gateway-Token`. The token is generated
  by the adapter and stored in secret/ESO (ADR-005), materialised by ESO into the runtime and
  egress namespaces. agentgateway validates it with `apiKeyAuthentication` on each Connection
  origin's route, whose key Secret contains only the tokens of Runtime Agents whose Worker
  attaches that Connection. This gives a caller identity without requiring a service mesh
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
the glossary and ADR-004).

## ADR-004 Inbound webhooks are handled by a console Webhook Receiver

* agentgateway has no HMAC verification (research/agentgateway.md §5) and kagent has no inbound
  trigger endpoint (research/kagent.md §6). The console ships a **Webhook Receiver** component
  that: authenticates the request using the Connection's webhook shared secret Credential
  (HMAC signature for providers that sign, e.g. GitHub `X-Hub-Signature-256`; static
  shared-token header otherwise), maps Webhook ID → Worker → Runtime Agent, and invokes via
  A2A (always async).
* Public exposure: dev = Cloudflare tunnel → kind; MVP = AWS API Gateway → agentgateway
  ingress Gateway (EC2 kind) → Webhook Receiver / Console. agentgateway in front of the
  receiver can add rate limiting.

## ADR-005 Credentials: values only in secret/ESO; git holds references only

* The `Credential` CRD in git holds metadata + a reference (`secretStoreRef`, remote key)
  — never the value.
* Writing a value (create/rotate/generate webhook secret): the console API calls a
  **SecretWriter** interface. MVP implementation: create/update a Kubernetes Secret in
  the console's secrets namespace and, if a remote provider is configured, an ESO
  `PushSecret` to push it to the provider. Runtime namespaces receive values via ESO
  `ExternalSecret` objects generated by the Runtime Adapter (never via git).
* Reading a value (allowed only per permission rules) goes through the same interface.
* Gateway tokens (ADR-003) are written by the Runtime Adapter through the same SecretWriter
  library and follow the same rule (never in git or status).

*Revised:* gateway-token storage added (`06` §2.4 is authoritative for it).

## ADR-006 Invocation via kagent A2A behind a RuntimeClient interface

* Sync → A2A `SendMessage`; sync-streaming → `SendStreamingMessage` (SSE relayed to the
  browser); async → `configuration.returnImmediately: true` + push-notification callback to
  the console, with polling of `GetTask` as fallback.
* **Identity forwarding.** kagent `trusted-proxy` mode **ignores `X-User-Id`** and takes the
  principal from a forwarded JWT whose signature it does not verify (`userIdClaim`, default
  `sub`; research/kagent.md §6). The console's RuntimeClient therefore acts as the trusted
  proxy by sending a short-lived **console-minted JWT** with `sub` = the acting user's IdP
  subject (or `webhook:<connection>`). Because kagent does not verify the signature, the
  kagent A2A listener must be reachable only from the console namespace (NetworkPolicy;
  platform). `X-User-Id` is used only with kagent `insecure` mode in dev. The exact header and
  claims kagent expects are unverified (`06` GAP-18, V-9).
* kagent push callbacks to an in-cluster HTTP URL require the platform to set kagent
  `config.push.allowHttp` and `config.push.allowPrivateNetworks` (both default false); otherwise
  the console polls `GetTask` (`06` GAP-11).

*Revised:* the original text ("console calls kagent with `X-User-Id` using trusted-proxy mode")
contradicted research/kagent.md §6; replaced by the console-issued JWT design of `04` §3.10 and
`06` §7. Push-notification prerequisite added.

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
* **Include limit.** `dataSources` has MaxItems=20, so a Worker may reference at most **18
  distinct Prompts** (20 − 1 per-Worker ConfigMap − 1 reserve), declared as an adapter
  capability and validated on save (`05` DM-INV-21).

*Revised:* per-Prompt ConfigMaps instead of keys in one shared ConfigMap; include limit added;
template-injection safety rule added (`06` §3.3, §5).

## ADR-008 Worker → kagent objects

* One console Worker with N Models → N kagent Agents named `<worker>-<model>`, each referencing
  its own AgentTemplate `<worker>-<model>` (prompt, model ref) and the Harness selected by the
  Worker's harness profile (Helm `runtime.kagent.harnessProfiles`; default profile `default` →
  Harness `adc-kagent`, kagent family, rendered by the console chart). Harness ref is immutable
  in kagent, so changing the harness profile = delete and recreate the Agent (`06` GAP-05).
* The Claude harness accepts only `baseUrl` among Anthropic options and rejects `maxTokens`
  (research/kagent.md §3); the Model token limit therefore applies only with the kagent-family
  harness (`06` GAP-02).
* Model `reasoning` has **no Anthropic field in kagent ModelConfig** (only OpenAI
  `reasoningEffort`). MVP: stored on Model, not applied, surfaced as Model condition
  `SettingsApplied=False, reason ReasoningNotSupported` (`06` GAP-01; product-owner question
  Q-19).

*Revised:* separate AgentTemplate per Runtime Agent; default Harness name and Claude-harness
restriction added; status naming aligned with `05`/`06`.

## ADR-009 Observability

* One OpenTelemetry Collector (dev) receiving OTLP from console, adapter, receiver,
  kagent (config.telemetry / runtimeDefaults.telemetry) and agentgateway (OTLP traces,
  access logs); exporting traces → Tempo, metrics → Prometheus remote-write → Thanos,
  logs → Loki. kagent logs are **not** exported over OTLP (research/kagent.md §7): stdout JSON
  logs are collected by the collector's filelog receiver. agentgateway metrics are scraped from
  its Prometheus endpoint `:15020/metrics`.
* W3C `traceparent` propagated console → kagent → agentgateway → origin; trace id
  recorded on every invocation record and shown in the UI with Grafana deep links. Propagation
  through kagent's Substrate egress hop is unverified (`06` GAP-23).

*Revised:* kagent log export and agentgateway metrics scraping made explicit; trace-propagation
gap referenced.

## ADR-010 Console identity

* Console authenticates users via OIDC (IdP configured in Helm). Role = admin if the
  user is in the configured admin group claim, else user. Group names configurable.
