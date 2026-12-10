# 03 — Architecture Decisions (proposed)

Status of every ADR below: **Proposed** — made by the design session to unblock detailed
design; each needs product-owner confirmation. Evidence for runtime facts is in
`docs/research/kagent.md` (kagent `main` @ a7a377f2, API `api.kagent.dev/v1alpha3`),
`docs/research/kagent-harness.md` (kagent `main` @ 573be104, the default "kagent" harness) and
`docs/research/agentgateway.md` (agentgateway v1.8.1, `agentgateway.dev/v1alpha1`). Runtime
facts verified after those files were written are cited with a file path in the same clones
(`/tmp/kagent` @ a7a377f2 or @ 573be104 as stated, `/tmp/agentgateway` @ b6313bb).
Runtime gaps are numbered canonically in `06-runtime-mapping.md` §10 (GAP-xx), verification
items in `06` §12 (V-n).

ADRs marked **Revised** were corrected during the cross-document consistency pass to match
the verified runtime facts and the detailed design (`04`–`06`); the note under each says what
changed. Their status remains **Proposed**. ADRs marked **Rewritten (2026-12-10)** were
replaced to apply the product-owner decisions in `00-inputs.md` §13. Notes marked
**Revised 2026-12-10 r2–r5** apply the later rounds `00` §14–§17 (Endpoint kind, no Connector
catalog, thin GitRepository, single harness with this project's own image, effort `default`
only, no fan-out, per-request invocation mode), which supersede anything above that conflicts.

## ADR-001 Console objects are ConfigMaps in the GitOps repo, behind a modular StorageBackend

*Rewritten (2026-12-10, `00` §13.11):* the earlier decision ("console-owned CRDs in
`console.adc.dev/v1alpha1`") is replaced. The CRD option survives as one of the pluggable
backends below.

**Decision.**

* Every console object (Worker, Model, Connection, GitRepository, Endpoint, Prompt,
  Credential) is a **Kubernetes ConfigMap** declared as a YAML manifest in the GitOps repo and
  synced by ArgoCD into the objects namespace (`adc-objects`). One object = one ConfigMap = one
  file.
* **Envelope** (full definition in `05` §2.0):
  * ConfigMap name `<kind-lowercase>.<object-name>` (e.g. `worker.review`). Console names are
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
  limited to 256 KiB in total and status (Runtime Agent lists, Endpoint URLs, effective
  egress) can be large; (4) RBAC: the controller would need update rights on the spec objects,
  which the admission policy otherwise restricts to ArgoCD. A separate namespace gives the
  controller exclusive write rights to status and keeps spec objects write-protected.
* **Git contains only console objects** (the ConfigMaps above), never kagent, agentgateway,
  ingress/DNS or ESO kinds and never status. Runtime objects are derived state, regenerated
  in-cluster by the Runtime Adapter (ADR-002). Commit rules (one commit per user change; acting
  user's IdP subject in the message) are unchanged (`05` §8).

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
| `kro` | Instances of a kro-generated API defined by a `ResourceGraphDefinition` per console kind | the RGD's schema | the generated API's status | **parts of the Runtime Adapter move into RGD resource templates**: the per-object, one-to-one mappings (Model → ModelConfig, Prompt → prompt ConfigMap, Connection/GitRepository origin → AgentgatewayBackend/HTTPRoute/policies, Credential → ExternalSecret, Endpoint → ingress routes). Cross-object logic stays in the adapter/controller: Worker × Model fan-out, Worker × Endpoint subscriptions (inbound routes, proxy routing table), prompt rendering, gateway-token generation and the per-Connection key aggregation, permission checks. |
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

*Revised 2026-12-10 r2–r5:* the kind list gains **Endpoint** (`00` §14.1); the kro row no
longer mentions an LLM route (withdrawn r3, ADR-008) and gains Endpoint → ingress routes; the
Connector catalog is gone (`00` §14.2), so nothing outside the seven kinds is console data.

## ADR-002 Runtime Adapter is an in-cluster controller

* A **Runtime Adapter** controller reconciles console objects (read through the
  StorageBackend, ADR-001) into runtime objects (kagent
  Agent/AgentTemplate/ModelConfig/EgressPolicy/prompt ConfigMaps; agentgateway
  HTTPRoute/AgentgatewayBackend/AgentgatewayPolicy for egress and inbound routing; ingress
  routes and DNS annotations for Endpoints per Helm configuration; the Inbound Auth Proxy
  routing table; ESO ExternalSecrets) and writes runtime state into the console StatusStore.
* The adapter is selected per installation (Helm `runtime.adapter: kagent`). The console
  API/UI never touch runtime kinds directly. **The console does not invoke agents** (ADR-006),
  so there is no runtime invocation client in the console.
* With the `kro` or `crossplane` storage backends (ADR-001) part of this adapter is
  implemented as compositions instead; the adapter interface stays the boundary.

*Revised:* Helm key name aligned with `04` §9.1 (`runtime.adapter`). *Revised (2026-12-10):*
the "Invocation path through an adapter-provided `RuntimeClient`" exception is withdrawn
(`00` §13.6); status is written to the StorageBackend's StatusStore. *Revised 2026-12-10
r2–r5:* generated objects now include the Endpoint ingress/DNS objects and the proxy routing
table (ADR-004); the per-Model LLM route objects are withdrawn (ADR-008).

## ADR-003 Egress: Connection and GitRepository traffic goes only through agentgateway

* kagent EgressPolicy supports only whole-origin allow, no method filtering, and one header
  credential per origin (research/kagent.md §4). agentgateway supports host+path+method
  routes, per-route credential injection and deny-by-default (research/agentgateway.md §2).
* **Scope.** This ADR covers traffic to the external systems of Connections and
  GitRepositories (a GitRepository is a thin shell over a Connection and is translated
  identically, `00` §14.3). **Model inference traffic is runtime-managed by kagent** — not
  routed through agentgateway: the kagent `ModelConfig` references the Model's inference
  Credential (materialised by ESO as a Secret in the runtime namespace) and kagent/Substrate's
  egress gateway injects the key; credentials never enter the runtime
  (research/kagent.md §3; `06` §3.2). The Runtime Agent never sees the value (FR-053).
* Pattern: each Runtime Agent that uses at least one outbound Connection/GitRepository gets a
  kagent EgressPolicy that allows **only** the in-cluster agentgateway egress origin (plain
  HTTP is allowed for in-cluster origins). Agents address each Connection origin by a path
  prefix on that single origin, `<egress base URL>/c/<connection>/<origin-name>/<path>`
  (`06` §2.3, chosen over per-Connection hostnames). The egress Gateway originates TLS to the
  real origin and injects the Connection's Credential; the agent never sees external
  credentials. The egress Gateway terminates no public inbound traffic; inbound calls enter
  through the Endpoint ingress and the Inbound Auth Proxy (ADR-004).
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
the glossary and ADR-004). *Revised (2026-12-10):* point (1) was reversed — inference was
routed through a per-Model agentgateway LLM route to apply reasoning effort (`00` §13.3).
*Revised 2026-12-10 r2–r5:* point (1) is **restored** — the per-Model LLM route is withdrawn
(r3: the only effort value is `default`, which sends no thinking/effort parameters, `00`
§15.4; ADR-008); inference is kagent ModelConfig + Credential via ESO again. The LLM-route
design is retained only as a documented future option (`06` §3.2.1). GitRepository egress is
no longer derived from access modes (withdrawn r2, `00` §14.3); its rules are edited like a
Connection's.

## ADR-004 Inbound calls: Endpoint → ingress (per flags) → Inbound Auth Proxy → agentgateway → kagent A2A

*Rewritten (2026-12-10, `00` §13.6/§13.7):* the console-hosted "Webhook Receiver that invokes
via A2A" is replaced by the **Inbound Auth Proxy**. *Revised 2026-12-10 r2–r5 (`00` §14.1,
§14.4, §15.1–§15.3, §17):* inbound configuration moves from Connection to the new console kind
**Endpoint**; the URL, routing and mode rules below replace the Webhook-ID scheme.

* **Endpoint** (console kind, `05` §3.8): `type` `open` | `webhook` | `bearer-token`;
  `credentialRef` (required for `webhook` — a `webhook-shared-secret` Credential — and for
  `bearer-token` — a `bearer-token` Credential; forbidden for `open`); flags `internal` and
  `external` (neither = disabled, kept but not callable). Workers **subscribe** to Endpoints
  (`Worker.spec.endpointRefs`). Connection is outbound only.
* **URL:** `<base-url>/<endpoint-name>/<runtime-agent-id>`, Runtime Agent id
  `<worker-name>-<model-name>`; internal and external base URLs from Helm values. Example: base
  `https://api.example.com`, Endpoint `github`, Worker `review`, Model `alpha` →
  `https://api.example.com/github/review-alpha`. Every path segment after the Runtime Agent id
  and the full query string are passed **verbatim** by the proxy and agentgateway (`00` §15.3).
* **Path:** caller → **ingress for the side** (internal and/or external, only for sides whose
  flag is set; ingress class/Gateway, hostnames and DNS zones from Helm values; dev: Cloudflare
  tunnel, MVP: AWS API Gateway in front of the external ingress) → **Inbound Auth Proxy**
  (listener per side) → **agentgateway ingress Gateway** `adc-ingress` → **kagent A2A endpoint**
  `/agents/<namespace>/<runtime-agent>` of the one addressed Runtime Agent. **No fan-out**
  (`00` §15.1). The console is not on this path.
* **Inbound Auth Proxy** (built by this project for the MVP, separate deployable; replaced
  after the MVP by plugging into another API gateway, `00` §14.4) responsibilities:
  1. resolve `<endpoint-name>/<runtime-agent-id>` from the path; answer **404** — identical in
     every case — for an unknown Endpoint, a disabled Endpoint or a side not enabled on it;
  2. authenticate per type: nothing for `open`; HMAC signature over the raw body with the
     shared secret for `webhook`; `Authorization: Bearer` compared with the token for
     `bearer-token`; constant-time; failure on a known Endpoint → **401**; only then answer
     **404** (same body as in step 1) for an unknown Runtime Agent or a Runtime Agent whose
     Worker does not subscribe to the Endpoint — authentication first, so an unauthenticated
     caller learns nothing about subscriptions (`06` §6.4, `04` D-Q-29; proposed);
  3. enforce the mode the type serves, selected by the caller's A2A request form
     (`SendStreamingMessage` → sync-streaming; `SendMessage` → sync; `SendMessage` with
     `configuration.returnImmediately: true` → async); a disallowed mode → **400**
     `modeNotAllowedForEndpointType` (`00` §17); `webhook` serves async only: the proxy
     **converts the webhook POST into an async A2A `SendMessage`**;
  4. forward an identity kagent accepts (`trusted-proxy` mode, subject
     `endpoint:<endpoint-name>`, `06` §6.4) and never pass caller credentials on;
  5. forward to agentgateway with the trailing path and query string unchanged.
* agentgateway has no HMAC verification (research/agentgateway.md §5) and kagent has no
  inbound trigger endpoint (research/kagent.md §6), which is why a proxy is needed in front.
* **Generated configuration** (`06` §6): per enabled side of each Endpoint an ingress route
  (+ DNS entry per Helm configuration; DNS mechanics such as external-dns annotations are
  proposed, `06` GAP-33); one proxy routing-table entry per (Endpoint, Runtime Agent)
  subscription in ConfigMap `adc-inbound-routes`; one agentgateway HTTPRoute per Runtime Agent
  with one rule per subscribed Endpoint; ExternalSecrets for Endpoint Credentials in the proxy
  namespace. The proxy reloads its configuration when it changes.
* agentgateway in front of kagent adds per-route rate/concurrency limits, defence in depth
  (only subscribed pairs are routed) and A2A agent-card URL rewriting (`06` §6).
* *Verified (2026-12-10 r3):* agentgateway's `ReplacePrefixMatch` keeps the remainder of the
  path and the query string as received, and path normalisation is opt-in
  (`/tmp/agentgateway/crates/agentgateway/src/http/filters.rs:481-528`,
  `/tmp/agentgateway/crates/agentgateway/src/http/route.rs:40-48`,
  `/tmp/agentgateway/controller/api/v1alpha1/agentgateway/agentgateway_policy_types.go:857-878`).
  kagent's A2A router serves only `POST /agents/{ns}/{name}[/]` and the agent card, so other
  trailing paths reach kagent verbatim but are answered 404 by kagent
  (`/tmp/kagent/go/core/internal/a2agateway/http.go:19,34-36` @ 573be104; `06` GAP-34).

*Revised 2026-12-10 r2–r5:* Webhook ID → Worker mapping, the webhook path
`…/webhooks/<connection>/<id>`, the `header-token` webhook scheme and the "deployable: open
question" are withdrawn (the proxy is decided as built by this project, `00` §14.4); the
Endpoint kind, per-side ingress/DNS, subscription-based single-target routing, per-type
authentication and per-request mode enforcement are added.

## ADR-005 Credentials: values only in secret/ESO; git holds references only

* The `Credential` object in git holds metadata + a reference (`source.remoteRef`: store,
  remote key, properties) — never the value.
* *Rewritten (2026-12-10, `00` §13.8):* the console **reads and writes** credential values,
  including entries that **already exist** in the secret provider (`source.type: existing`),
  not only entries it created (`source.type: managed`). Mechanism, through the **Credential Store**
  (`CredentialStore` interface, `04` C5; formerly "SecretWriter"):
  * **Write** (create, update, rotate, generate an Endpoint shared secret or bearer token): the
    Credential Store writes the value into a Kubernetes Secret in the console's secrets
    namespace and an ESO **PushSecret** pushes it to the provider entry `remoteRef`. For
    `existing` entries the push updates only the referenced properties; the console never
    deletes an `existing` entry.
  * **Read** (reveal, allowed only per permission rules, DM-INV-09): an ESO **ExternalSecret**
    materialises the entry into a console-namespace Secret, which the console API reads on an
    audited reveal request.
  * Runtime namespaces (runtime, egress, proxy) receive values via ESO `ExternalSecret`
    objects generated by the Runtime Adapter (never via git).
  * **Mechanics are to be revisited** (`00` §13.8, §14.6): PushSecret update policy for
    existing entries, avoiding a long-lived plaintext copy in the console namespace, and the
    Kubernetes-backed-store case are open (`06` GAP-29, spike).
* Gateway tokens (ADR-003) are written by the Runtime Adapter through the same CredentialStore
  library and follow the same rule (never in git or status).

*Revised:* gateway-token storage added (`06` §2.4 is authoritative for it). *Rewritten
(2026-12-10):* read/write of existing entries via PushSecret/ExternalSecret. *Revised
2026-12-10 r2–r5:* webhook shared secrets and bearer tokens belong to Endpoints (not
Connections); per-Model gateway keys are withdrawn with the LLM route (ADR-008).

## ADR-006 The console is setup-only; callers choose the invocation mode per request

*Rewritten (2026-12-10, `00` §13.6/§13.7):* the earlier ADR ("Invocation via kagent A2A behind
a RuntimeClient interface": sync/streaming/async invocation by the console, push callbacks to
the console, console-minted JWT) is **withdrawn**. The console does not invoke agents and keeps
no invocation history.

* **Inbound path:** ADR-004 (Endpoint → ingress → Inbound Auth Proxy → agentgateway → kagent
  A2A JSON-RPC endpoint `POST /agents/<namespace>/<agent>` on the kagent controller API
  listener, research/kagent.md §6).
* **Invocation mode is chosen per request by the caller** through the A2A request form
  (`00` §16.3, §17): `SendMessage` → **sync**; `SendMessage` with
  `configuration.returnImmediately: true` → **async** (task id now; result via `GetTask` on
  the same Endpoint, or a caller-supplied push URL); `SendStreamingMessage` → **sync-streaming**
  (research/kagent.md §6). The Endpoint type constrains it: `open` and `bearer-token` serve all
  three, `webhook` async only (`00` §15.2); otherwise `400 modeNotAllowedForEndpointType`.
  **There is no Worker-level invocation-mode setting.** That the kagent controller honours the
  request form (in particular `returnImmediately`) is a verification item (`06` V-25, GAP-35).
* **What the console does:** it generates the inbound configuration (ADR-004) and **displays
  the Endpoint URLs** of each Runtime Agent, `<base-url>/<endpoint-name>/<worker-name>-<model-name>`,
  for every subscribed Endpoint and every side (`internal` / `external`) enabled on it, with
  the modes the Endpoint type serves. Base URLs come from Helm values (internal mandatory,
  external optional; `04` owns the Helm schema). Example: base `https://api.example.com`,
  Endpoint `github`, Worker `review`, Model `alpha` → `https://api.example.com/github/review-alpha`.
* **Identity forwarding** is the proxy's job: kagent `trusted-proxy` mode ignores `X-User-Id`
  and takes the principal from a forwarded JWT whose signature it does not verify
  (research/kagent.md §6). The kagent A2A listener must therefore be reachable only from
  agentgateway (NetworkPolicy; platform), and the proxy/gateway must strip any client-supplied
  identity header. Exact header/claims: `06` GAP-18, V-9. kagent Sessions are owned by the
  creating principal, so async results must be fetched through the same Endpoint.
* **Async results** are delivered by kagent push notifications to a URL the *caller* supplies
  (`taskPushNotificationConfig.url`), or polled with `GetTask`; the console is not a callback
  target. Callers inside the cluster need kagent `config.push.allowHttp`/`allowPrivateNetworks`
  (`06` GAP-11).

*Revised 2026-12-10 r2–r5:* the Worker-level `invocationMode` (formerly "runtime configuration
and caller documentation") is withdrawn (`00` §16.3); the URL form `<base-url>/<worker>-<model>`
is replaced by the Endpoint URL (`00` §14.1, §15.1); modes are constrained by Endpoint type
and selected per request (`00` §15.2, §17).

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
accounts for default-template data sources. *Revised 2026-12-10 r2–r5:* the GitRepository
clone section is one key per GitRepository (identical for all Runtime Agents of a Worker); the
per-Runtime-Agent branch-convention variant is withdrawn (`00` §14.2).

## ADR-008 Worker → kagent objects; single harness and default AgentTemplate; reasoning effort

* One console Worker with N Models → N kagent Agents named `<worker>-<model>` (the Runtime
  Agent ids; e.g. Worker `review` with Models `alpha`, `beta` → `review-alpha`, `review-beta`),
  each referencing its own AgentTemplate `<worker>-<model>` (prompt, model ref).
* *Revised 2026-12-10 r2–r5 (`00` §14.5, §15.5):* **Harness.** **One harness for all
  Workers**, set in the Helm values: the multi-provider **kagent harness** (Harness
  `adc-kagent`, `spec.kagent: {}`, rendered by the console chart) running **this project's own
  harness image** — `FROM` the kagent Go ADK image `golang-adk`, adding `curl` and `jq` (and
  further tools as needed) — set as `Harness.spec.workload.image`, pinned by digest
  (research/kagent-harness.md Q1, Q4: `workload.image` is supported by all harnesses and must
  be digest-pinned; the stock image has `git` and BusyBox `wget` but no `curl`/`jq`; there is
  no pre-snapshot package-install hook; a mismatched controller/ADK version is unsupported, so
  the image is rebuilt per kagent release). There is **no per-Worker harness override**: the
  earlier admin-only override (Claude/Codex harness profiles, `05` DM-INV-27) is withdrawn.
  Because `Agent.spec.harnessRef` is immutable, the Harness name is stable; changing the image
  changes the Harness spec, not the Agents' `harnessRef` (`06` §3.6).
* *New (2026-12-10, `00` §13.2):* **Default AgentTemplate.** MCP tools and Skills are preset by
  the platform in a **default AgentTemplate** (Helm-configured, rendered by the chart in the
  runtime namespace; *revised r2:* a single default template, since there is a single
  harness) and are **not editable in the console**. kagent has no template inheritance
  (`Agent.spec.template` is exactly one of `inline`/`ref`, research/kagent.md §2), so the
  adapter merges: the generated per-agent AgentTemplate is a copy of the default template's
  spec in which the console **owns exactly** `modelConfig`, `description`, `systemPrompt` and
  `promptTemplate` (console data sources appended after the default's). All other fields
  (`tools`, `skills`, `plugins`, `outputSchema*`) come from the default template verbatim.
  Merge rule detail in `06` §3.6.1.
* *Revised 2026-12-10 r2–r5 (`00` §15.4):* **Reasoning effort.** The Model has a required
  field `effort`, chosen from a dropdown; its only value is **`default`**, which sends **no**
  thinking/effort parameters (provider default). The Model maps to a kagent **ModelConfig**
  (provider, model id, max tokens, sampling/caching parameters, `anthropic.baseUrl` from the
  Model endpoint) whose `apiKeySecret` is the Model's inference Credential materialised by ESO
  in the runtime namespace (`06` §3.2). Findings that keep further effort values out of the
  MVP (research/kagent-harness.md Q2, Q5, kagent @ 573be104): `AnthropicConfig` has no
  thinking/effort field; the Go ADK request builder never sets `thinking` or
  `output_config.effort`; the Anthropic client drops `thinking` blocks and never replays them,
  which tool-use turns with thinking enabled require. Further values (e.g. `low`, `medium`,
  `high`) are added when **upstream kagent** supports them — work planned by the product
  owner; the smallest change is one kagent PR: fields in `AnthropicConfig` → proto
  `ADKAnthropic` → translator → `applyAnthropicConfig`, **plus thinking-block preservation and
  replay with signatures** (research/kagent-harness.md Q2 "Smallest change"). The
  per-Model agentgateway LLM route that injected `thinking`/`output_config.effort`, the Helm
  flag `runtime.kagent.reasoning.enabled` and the condition `ReasoningDisabledByPlatform` are
  **withdrawn**. The LLM-route design is retained only as a documented **future option** for
  effort if upstream kagent support does not land (`06` §3.2.1); note that research shows it
  alone does not solve the thinking-block loss (research/kagent-harness.md Q2 "A proxy
  workaround is not viable").

*Revised:* separate AgentTemplate per Runtime Agent; default Harness name and Claude-harness
restriction added; status naming aligned with `05`/`06`. *Revised (2026-12-10):* harness
default/override, default AgentTemplate merge, reasoning via agentgateway LLM route.
*Revised 2026-12-10 r2–r5:* single harness from Helm with this project's own image (override
and harness profiles withdrawn; the Claude-harness `maxTokens` restriction, `06` GAP-02, no
longer applies); effort `default` only; LLM route, Helm reasoning flag and
`ReasoningDisabledByPlatform` withdrawn; Model mapping reverted to ModelConfig + Credential
via ESO.

## ADR-009 Observability

* One OpenTelemetry Collector (dev) receiving OTLP from console, controller/adapter, Inbound
  Auth Proxy, kagent (config.telemetry / runtimeDefaults.telemetry) and agentgateway (OTLP
  traces, access logs); exporting traces → Tempo, metrics → Prometheus remote-write → Thanos,
  logs → Loki. kagent logs are **not** exported over OTLP (research/kagent.md §7): stdout JSON
  logs are collected by the collector's filelog receiver. agentgateway metrics are scraped from
  its Prometheus endpoint `:15020/metrics`.
* W3C `traceparent` propagated caller → Inbound Auth Proxy → agentgateway (ingress) → kagent →
  agentgateway (egress) → origin. The console shows Grafana deep links per Runtime Agent
  (it holds no invocation records). Propagation through kagent's Substrate egress hop is
  unverified (`06` GAP-23). The proxy labels its telemetry with the Endpoint name and type and
  the requested mode.

*Revised:* kagent log export and agentgateway metrics scraping made explicit; trace-propagation
gap referenced. *Revised (2026-12-10):* the console is no longer on the invocation path
(ADR-006); the trace starts at the Inbound Auth Proxy. *Revised 2026-12-10 r2–r5:* the
agentgateway LLM hop is withdrawn (inference is runtime-managed again, ADR-003); Endpoint
labels added.

## ADR-010 Console identity

* Console authenticates users via OIDC (IdP configured in Helm). Role = admin if the
  user is in the configured admin group claim, else user. Group names configurable.
