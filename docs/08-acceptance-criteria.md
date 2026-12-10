# 08 — Acceptance Criteria (full system, MVP)

Status: draft for review; revised 2026-12-10 for the product-owner decisions of `00-inputs.md`
§13–§18 (later rounds supersede earlier ones; round 6, §18, supersedes everything earlier). Authoritative inputs: `00-inputs.md`. Terminology:
`01-glossary.md` (used exactly). Requirement IDs (UC-n, FR-nnn, NFR-nnn, UI-n, Q-n): `02-spec.md`.
Proposed architecture: `03-architecture-decisions.md`. Storage envelope and GitOps layout:
`05-data-model.md`. Generated runtime objects and the inbound/LLM paths: `06-runtime-mapping.md`.
Runtime facts: `research/kagent.md`, `research/kagent-harness.md`, `research/agentgateway.md`.
Secret providers are never named; the generic term is **secret/ESO**.

**Revision 2026-12-10 (round 1, `00` §13).** The console is purely for setup (§13.6): console
invocation ACs were withdrawn and replaced by Endpoint URL ACs and by agent calls that the **test
harness** makes as an external caller through the Inbound Auth Proxy → agentgateway → Runtime
Agent. Associations are "contains" relations governed by the containing object's adminRelate
(§13.5). ACs were added for read-only default-AgentTemplate MCP tools/Skills (§13.2), credential
read/write incl. pre-existing entries via ESO (§13.8), the write-access reminder (§13.9),
404-vs-401 (§13.10) and ConfigMap storage (§13.11).

**Revision 2026-12-10 (rounds 2–5, `00` §14–§17).**

* **Endpoint** is a new console kind for inbound calls (types `open`, `webhook`, `bearer-token`;
  flags `internal`/`external`; Worker subscriptions; URL
  `<base-url>/<endpoint-name>/<worker-name>-<model-name>`; one Runtime Agent per request, no
  fan-out; `404` for unknown Endpoint, unknown Runtime Agent or non-subscribed Worker; modes per
  type with `400 modeNotAllowedForEndpointType`; verbatim pass-through of trailing path segments
  and query string). New area **AC-ENDPOINT** (§5.20). Connection is outbound only: every former
  webhook-on-Connection AC (AC-HOOK) is withdrawn and re-homed to AC-ENDPOINT.
* There is no catalog of Connection templates: AC-CAT-01…14 and AC-NFR-14 are withdrawn. The
  initial Connections to-do list (spec §4.11) is **not acceptance scope**.
* GitRepository is a thin shell over a Connection: access-mode and branch-name ACs are withdrawn;
  clone instructions, the write-access reminder and git access through egress rules remain.
* One harness for all Workers from the Helm values, run from this project's own harness image
  (with `curl` and `jq`): harness-override ACs are withdrawn; the tools AC checks `curl`, `jq` and
  `git`.
* Model effort is a dropdown whose only value is `default` (*superseded r6:* per-model choices
  from the Helm values, below): no thinking/effort parameters are sent; the reasoning Helm switch and its status condition are gone (AC-MODEL-10…12 withdrawn).
* Model names are free-form; the Worker has no invocation-mode setting (modes are chosen per
  request through the A2A request form, `00` §16–§17).

**Revision 2026-12-10 (round 6, `00` §18; supersedes the round 2–5 notes above where they
conflict).**

* **Effort list** (§18.1): the Helm values list the available models and, per model, the effort
  choices; the Model form selects a model from that list and the effort dropdown shows that
  model's choices; `default` sends no effort field; a non-default choice (e.g. OpenAI
  `reasoningEffort`, observed through `stub-llm` in OpenAI mode) appears in the outbound
  inference request (AC-MODEL-01, -02, -13, -14 revised; AC-MODEL-16, -17 new).
* **Inference goes directly from the runtime** (§18.2): no agentgateway LLM route, not even as a
  future option; no active AC asserts one (AC-MODEL-18 new asserts its absence).
* **Inbound path** (§18.3): every call, internal and external, goes Inbound Auth Proxy (auth only)
  → agentgateway → kagent; the path remainder and query string reach **agentgateway** verbatim
  and kagent receives a plain A2A 1.0 `POST /agents/{ns}/{name}` without them (AC-ENDPOINT-15
  revised; AC-ENDPOINT-31 new); the values can configure an internal and an external proxy, the
  MVP deploys one (AC-INST-12 new).
* **Webhooks are input-only and async** (§18.4): `202`, no result retrieval or task operations
  through a `webhook` Endpoint (AC-ENDPOINT-10 revised, AC-ENDPOINT-30 new).
* **Shared identity per Endpoint** (§18.5; FR-192) accepted (AC-ENDPOINT-34 new); **header
  stripping** (FR-191; AC-ENDPOINT-32 new); **check order** `404` → `413` → `401` → `404`
  (Inbound Auth Proxy, authentication only) → `400`/`405` (agentgateway) (FR-179, `02` Q-43
  resolved r6; AC-ENDPOINT-17 revised, AC-ENDPOINT-33 new).
* **Per-kind defaults in the Helm values** (§18.6): the shipped defaults (adminEdit set for Model,
  Connection, GitRepository, Credential, Endpoint) are configurable; admin-only creation follows
  the configured default; Endpoint has no special case (AC-PERM-01, -03 revised; AC-PERM-32 new).
* **No inline Credential creation** (§18.7): AC-CRED-06 withdrawn; Endpoint ACs select existing
  Credentials only (AC-ENDPOINT-02, -03, -18 revised; AC-CRED-21, -22 new).
* **Limits** (§18.8): Prompt 64 KiB (AC-PROMPT-02 promoted), inbound payload 1 MiB → `413`
  (AC-ENDPOINT-26 promoted).
* **A2A 1.0 only** (§18.9; FR-189): all ACs use `SendMessage`, `SendStreamingMessage`, `GetTask`,
  `CancelTask`, `configuration.returnImmediately`, push-notification configs and the header
  `A2A-Version: 1.0`; no older method names remain (AC-ENDPOINT-35 new).
* **Accepted proposed defaults** (§18.10): ACs that were MVP-should only because of a now
  accepted Q-n / A-nn are promoted to MVP-must (marked "*Revised 2026-12-10 r6 (promoted…)*").

AC IDs are stable: removed ACs remain as "Withdrawn (2026-12-10[ rN]: reason)"; new ACs are
appended at the end of their area; revised ACs keep their ID and are marked "*Revised 2026-12-10
rN*".

---

## 1. Scope

These acceptance criteria (ACs) define when the MVP of the developer console is accepted. They
are written **black-box** against six observation surfaces only:

1. the console **UI** (browser),
2. the console **REST API** (every UI action has an API equivalent, spec §3),
3. the **GitOps repo** (commits, manifests, history),
4. **cluster objects** (read-only inspection with `kubectl`: console object and status ConfigMaps,
   runtime objects, ingress objects, ESO objects, pods, Secrets metadata, ArgoCD Applications,
   events) and the DNS zones configured for Endpoints,
5. the **telemetry backends** (Loki, Thanos, Tempo) and the stub services of §3.3,
6. **HTTP calls to Endpoint URLs** through the internal and external base URLs, served by the
   Inbound Auth Proxy and made by the test harness as an external caller (never through the
   console, which does not invoke agents); what agentgateway receives and forwards is observed
   through its access log and, in install variant R, through a recording A2A backend (§3.3).

Internal component names are deliberately not used (the detailed design is still in progress).
Where an AC must refer to "the part of the system that does X" it says so functionally
(e.g., "the egress path"). The **Inbound Auth Proxy**, **agentgateway** and the **kagent
controller** are named because the spec (FR-088) and `06` name them as externally visible hops of
the inbound path. There is no per-Model LLM route: inference calls go directly from the runtime to
the Model's endpoint (`00` §18.2, FR-053).

In scope: all MVP rows of spec §1.5, all MVP use cases UC-1…UC-23 (UC-9 withdrawn), functional
requirements FR-001…FR-192 (FR-055, FR-080…FR-087, FR-089, FR-095…FR-100, FR-104, FR-120 and FR-121
withdrawn), NFRs (NFR-043 and NFR-060 withdrawn), UI requirements UI-1…UI-22 (UI-10 and UI-13
withdrawn), and the permission matrix (spec §5).
Out of scope: items marked "No" for MVP in spec §1.5 (console-managed Skills and MCP servers,
console-side invocation and invocation history, internal inbound OIDC/JWT auth, CSI volumes, kagent
workspaces, per-Worker harness selection, inline Credential creation from other forms, result
retrieval through `webhook` Endpoints, separate internal and external proxy deployments), the
replacement of the Inbound Auth Proxy by another API gateway after the MVP, effort choices that the
runtime does not support for a provider (e.g. Claude effort, Q-37), and the correctness of the provided
platform components (kagent, agentgateway, ArgoCD, ESO, IdP, telemetry backends) except where the
console depends on them for an observable outcome. MCP tools and Skills preset in the platform's
default AgentTemplate are in scope only as far as their read-only appearance is concerned
(AC-WORKER-17/18).

*Informational note:* the list of Connections an admin intends to create early on (spec §4.11,
`00` §9) is a to-do list, not a product feature, and is **not acceptance scope**. Those
Connections are ordinary Connections/GitRepositories; the behaviour they rely on is covered by
AC-EGRESS and AC-GITREPO.

---

## 2. Conventions

### 2.1 AC format

Each AC has an ID `AC-<AREA>-NN`, a title, and a header line:

* **Trace** — UC / FR / NFR / UI / Q IDs it verifies.
* **Priority** — `MVP-must` (acceptance blocker) or `MVP-should` (may be waived by the product
  owner with a recorded justification).
* **Verify** — `automated e2e` (runs unattended in CI against the test environment), `manual`
  (human-executed script with recorded evidence), or `inspection` (review of configuration,
  manifests, documents or code-free artefacts such as the OpenAPI document).

Scenarios use **Given / When / Then**. "403 `<reason>`" means HTTP 403 with the machine-readable
reason of FR-023. "No commit" means the GitOps repo HEAD is unchanged.

### 2.2 Priority rule

* An AC whose behaviour is mandated by `00-inputs.md` (or by a spec requirement not marked
  "proposed") is **MVP-must**.
* An AC that exists only because of a *proposed* detail (spec §10, Q-n) is **MVP-should** and
  cites the Q-n. If the product owner confirms the Q-n, the AC may be promoted to MVP-must.
* Where a MVP-must AC needs a concrete value that the spec only proposes (e.g., the webhook
  signature header, the webhook accept timeout, the authentication-failure rate limit), that value is a
  **test parameter** (§2.4); the behaviour is mandatory, the parameter follows the final answer to
  the Q-n.

### 2.3 Shared definitions

* **Agent call** — the test harness (`a2a-caller`, §3.3), acting as an external caller and
  **not** through the console, sends an A2A 1.0 JSON-RPC request (header `A2A-Version: 1.0`,
  FR-189) to a Runtime Agent's bare **Endpoint URL** as displayed by the console, through the
  Inbound Auth Proxy → agentgateway → kagent controller → Runtime Agent (FR-088). Unless stated
  otherwise it uses the internal Endpoint URL on `ep-bearer` with `Authorization: Bearer <value of
  ep-bearer-token>` (revealed by `alice` at fixture time) and requests **sync** (`SendMessage`).
  The mode is chosen per request through the A2A request form (§2.4 "A2A request form"; FR-186,
  spec Q-41); the
  Worker has no mode setting. Throughout §5, "invoke", "is invoked" and "invocation" mean an agent
  call; the console offers no invocation function (`00` §13.6).
* **Webhook delivery** — `hook-sender` (§3.3) sends a `POST` signed per §2.4 to a Runtime Agent's
  Endpoint URL on a `webhook` Endpoint. A webhook delivery is input-only: its sender gets `202`
  and no result (FR-180).
* **Effective system prompt** — the system prompt text received by the stub model
  (`stub-llm`, §3.3, in Anthropic or OpenAI mode) in an inference request from a Runtime Agent
  (sent directly by the kagent runtime per the Model's runtime model configuration, not through
  agentgateway, FR-053).
  It is the black-box observation point for prompt chaining, Connection-usage and GitRepository
  instructions.
* **Egress probe `<METHOD> <target>`** — an agent call to a Runtime Agent backed by a stub Model
  whose script makes the Runtime Agent issue exactly one HTTP request with `curl` through its shell
  tool (`#script:http`, §3.3) to `<target>`, using the agent-visible address that the console
  publishes for the Connection (FR-102), and report the status code it observed.
* **Allowed** (egress) — the probe reports a 2xx from the origin, and `echo-origin` (or the real
  origin) recorded exactly that request.
* **Denied** (egress) — `echo-origin` (or the real origin) recorded **no** request for the probe
  (primary assertion); the agent observes a non-2xx or connection error; a deny log entry and an
  egress-denied metric increment exist (FR-091, FR-153).
* **No run** — `stub-llm` receives no request from any Runtime Agent of the addressed Worker
  within 60 s, and no Runtime Agent span exists for the call.
* **Canary** — every secret value created by the test fixtures has the form
  `CANARY-<credential-name>-<32 hex chars, fresh per run>`. A **canary scan** searches a corpus for
  every canary and the real Anthropic API key in raw, base64, base64url, URL-encoded and hex
  encodings. A clean scan has zero matches. Console-generated Credential values (FR-043) are
  registered with the scanner when they are first revealed; per-Runtime-Agent gateway tokens
  (FR-106) are read by the harness from the cluster and registered as well (AC-EGRESS-17).
* **Synced/Ready wait** — after a mutation, the test waits until the object's status is `Ready`
  (spec §8; state names accepted, A-28) or the relevant timeout of §2.4 expires (= failure).

### 2.4 Test parameters (defaults; adjust when Q-n are resolved)

| Parameter | Default | Source |
|---|---|---|
| `T_sync` (commit → `Synced`, functional tests) | 120 s | NFR-042 target is 60 s p95; functional tests use 2× |
| `T_ready` (`Synced` → Runtime Agent `Ready`) | 300 s | not specified in spec (§9 I-9, Q-20) |
| `T_rotate` (value change → consumers use it) | ESO refresh interval of fixtures (60 s) + 120 s | not specified (§9 I-9, Q-20) |
| `T_reload` (Endpoint configuration change — Endpoint, type, flags, subscription, Credential value — effective at the Inbound Auth Proxy) | `T_sync` + 60 s (value changes: `T_rotate`) | FR-181, not quantified |
| `T_edge` (flag change → ingress route for that side configured or removed; side DNS record published or removed) | `T_sync` + 120 s | FR-176 |
| Name length limits Worker / Model / others (incl. Endpoint) | 40 / 22 / 63 (accepted, A-22) | FR-030, FR-171, Q-1 |
| Prompt / rendered prompt size limits | 64 KiB (decided, `00` §18.8) / 256 KiB (accepted, A-26) | FR-060, FR-067 |
| Endpoint base URLs (fixture) | internal `https://agents.int.adc.test`, external `https://agents.adc.test` | FR-141, FR-175 |
| Endpoint URL | `<base-url>/<endpoint-name>/<worker-name>-<model-name>` (decided) | FR-175, inputs §15.1, §15.3 |
| Endpoint ingress / DNS configuration (fixture) | internal side: ingress class `adc-internal`, DNS zone `int.adc.test`; external side: ingress class `adc-external`, DNS zone `adc.test`; DNS provider `stub-dns` (§3.3) | FR-141, FR-176 |
| `DNS_RECORD` (record expected for an enabled side) | one address/alias record for the side's base-URL host in that side's zone, published while at least one ingress route exists on that side and removed with the last one; no Endpoint-specific DNS records (the Endpoint name is a path segment) | FR-176 (accepted, A-12), §9 I-24 |
| Shipped per-kind defaults (chart) | Model, Connection, GitRepository, Credential, Endpoint: adminEdit set, adminConnect and adminRelate unset (admin-only creation); Worker, Prompt: all unset; Endpoint flags on create: `internal` set, `external` unset | FR-011, FR-012, FR-145, FR-174 (`00` §18.6; accepted, A-11) |
| Rejections in check order (proxy (1)–(4), agentgateway (5); FR-088, `02` Q-43 resolved r6) | (1) unknown or disabled Endpoint → `404`; (2) payload > 1 MiB → `413`; (3) failed authentication on a known Endpoint → `401`; (4) unknown Runtime Agent or Worker not subscribed → `404`, byte-identical to (1); (5) mode not served by the type, or a task operation on a `webhook` Endpoint → `400` reason `modeNotAllowedForEndpointType`; non-`POST` on a `webhook` Endpoint → `405` (agentgateway; `06` I-06-29, proposed, V-32). Further: Runtime Agent unavailable, or an Endpoint whose Secret is still missing after reload → `503`; concurrency limit or rate limit → `429` | FR-179 (order accepted, A-10), FR-181, FR-186, FR-190 |
| `ORDER_404_401` (failed authentication on a known Endpoint that names a non-subscribed Runtime Agent) | `401` (accepted, A-10: authentication precedes the subscription check, so an unauthenticated caller learns nothing about subscriptions) | FR-179, §9 I-23 |
| A2A request form → mode (A2A 1.0 as served by kagent, header `A2A-Version: 1.0`) | `SendMessage` → sync; `SendMessage` with `configuration.returnImmediately: true` → async with an A2A Task (task ID); result via `GetTask` and cancellation via `CancelTask`, both JSON-RPC on the **bare** Endpoint URL (no task sub-path); `SendStreamingMessage` → sync-streaming; plain webhook `POST` → async | FR-186, FR-189, Q-41 (resolved r5; assumes the kagent controller honours the form, §9 I-26) |
| Webhook signature | `X-Hub-Signature-256: sha256=<hex HMAC-SHA256 of the raw body>` (GitHub-compatible default; header and prefix configurable per Endpoint) | FR-172 (accepted, A-11, A-21) |
| Webhook accepted response | `202` from agentgateway with the runtime task ID in the body. *Only with the proxy fallback (`04` D-Q-39; `02` Q-45 open):* a proxy-generated delivery ID if no task ID arrives within the accept timeout (default 5 s), and a duplicate delivery ID within the cache window → `202` with the original ID, no new run | FR-180 (accepted, A-02, A-21; conditional r6), UC-10 step 5, 3f, `02` Q-45 |
| Inbound payload limit (every Endpoint type) | 1 MiB (decided); 1 MiB + 1 byte → `413` | FR-190, `00` §18.8 |
| Headers stripped by the Inbound Auth Proxy before forwarding | `Authorization`, `Proxy-Authorization`, the webhook signature header (`X-Hub-Signature-256` by default), `Cookie`, and client-supplied identity headers (tests send `X-User-Id` and `X-Forwarded-User` with forged values) | FR-191 (accepted, A-05) |
| Overlap window for rotated Endpoint secrets/tokens (`previous` value) | fixture value 5 min | FR-044 (accepted, A-15) |
| Authentication-failure rate limit (Inbound Auth Proxy) | 10 / min / source, failures only (proposed value; behaviour accepted, A-21); `open` Endpoints: optional per-source limit, off by default (accepted, A-11) | NFR-005 |
| Available models and effort choices (fixture Helm values) | see §4.1 "Model list" | FR-056 |
| Harness image (fixture) | `registry.adc.test/adc-harness@sha256:<digest>` — this project's image, layered on the kagent Go ADK image, adding at least `curl` and `jq` | FR-077, FR-103, inputs §15.5 |
| Recording A2A backend (install variant R) | `registry.adc.test/adc-agent-recorder@sha256:<digest>` (§3.3 `agent-recorder`), addressed through Helm `runtime.kagent.a2aHost`/`a2aPort`; records what agentgateway forwards to the kagent controller | FR-088, FR-187, §9 I-25, `07` §1.2 |
| agentgateway inbound access log | the access log of the agentgateway instance behind the Inbound Auth Proxy, with the raw request target (path incl. percent-encoding and raw query) as received, queried in Loki | FR-187, A-5 |
| ConfigMap envelope keys | annotation `console.adc.dev/kind`, labels `console.adc.dev/{managed,kind,name}`, name `<kind>.<name>`, data key `spec.yaml`, namespaces `adc-objects` / `adc-status` | FR-130, `05` §2.0, §2.4 |
| Console-generated Credential value entropy (`webhook-shared-secret`, `bearer-token`) | ≥ 256 bits (proposed) | FR-043 |
| Delete-blocked status code | 409 | FR-031, FR-183 (accepted, A-24) |
| Stale-version status code | 409 | FR-034 (accepted, A-28) |
| GitOps sync timeout (`Committed`/`Syncing` → `Error/SyncTimeout`) | 10 min (Helm `gitops.syncTimeout`) | FR-134 (accepted, A-28) |

---

## 3. Test environment

### 3.1 System under test (SUT)

The SUT is **the console Helm release** installed with the fixture values file (§4.1), including
the **Inbound Auth Proxy**, which this project builds and ships as a separate deployable of the
release (FR-185; Q-30 resolved), into a test cluster that already provides:

| Component | Role in tests |
|---|---|
| Kubernetes cluster (kind for CI; EC2-hosted kind behind AWS API Gateway for the MVP-profile manual run) | Hosts everything below |
| kagent (version recorded in the test report; research baselines `research/kagent.md` and `research/kagent-harness.md`, API `v1alpha3`) | Runtime for Runtime Agents |
| agentgateway (research baseline v1.8.1) | Egress path; inbound hop between the Inbound Auth Proxy and the kagent controller (receives the full path and query string, rewrites each call into a kagent A2A `POST`, FR-088, FR-187). Not on the inference path: Models are called directly by the runtime (`00` §18.2, FR-053) |
| Ingress implementations for the internal and external sides (ingress classes `adc-internal`, `adc-external`, §2.4) | Expose Endpoints on the side(s) enabled by their flags |
| ArgoCD | Syncs the GitOps repo |
| ESO + one secret/ESO store backed by a provider that supports ESO `PushSecret` (not the Kubernetes provider) | Holds all secret values; console writes go through `PushSecret`. **Store requirement** (`07` I-41): the store must support `PushSecret` with **per-property** writes to an entry (`remoteRef.property`) without deleting other properties, an update/deletion policy that never deletes pre-existing entries, and `ExternalSecret` reads of single properties; it must hold a pre-created entry (with an unrelated extra property) for the `existing`-entry criteria. Component tests stand this in with a second Kubernetes-backed store (`07` A7-2). |
| Platform default AgentTemplate presets (via the fixture values, §4.1) | MCP tool from `stub-mcp` and Skill `adc-test-skill` (§3.3) |
| GitOps repo on GitHub (`<test-org>/adc-acceptance-gitops`, fresh per run or reset to a tagged empty commit) | Console storage |
| OIDC IdP (test realm) with group `adc-admins` | Console login |
| OpenTelemetry Collector → Loki, Thanos (Prometheus remote write), Tempo; Grafana as telemetry UI | Observability; the collector additionally writes **all** signals to a file exporter used for canary scans |

Not part of the SUT: the stubs of §3.3, the test harness, the GitHub test assets of §3.4, and the
image registry `registry.adc.test` that serves the harness images.

### 3.2 Test identities

| Identity | IdP subject (example) | Groups | Role |
|---|---|---|---|
| `alice` | `sub-alice` | `adc-admins` | admin |
| `bob` | `sub-bob` | — | user |
| `carol` | `sub-carol` | — | user |
| anonymous | — | — | unauthenticated client |

Two users are needed to verify "no ownership" (FR-004), per-user commit attribution and
concurrent edits (FR-034). Callers of Endpoint URLs are not console identities: they are
authenticated by the Inbound Auth Proxy according to the Endpoint type.

### 3.3 Stub services (test-owned, deployed next to the SUT)

**`echo-origin`** — an HTTPS server (certificate from a test CA that the egress path is
configured to trust) answering on three hostnames: `echo-a.test`, `echo-b.test`, `echo-c.test`.

* Records every request: time, SNI/Host, method, path, query, all headers (incl.
  `Authorization`, custom headers, `traceparent`), body hash and first 4 KiB of body.
* Responds `200 {"ok":true,"request_id":"<uuid>"}` (configurable per path to other codes).
  **It never reflects request headers or bodies**, so a credential injected by the egress path
  cannot flow back to the agent through the response.
* Exposes recorded requests on a separate admin port reachable only by the test harness
  (`GET /_records?since=<ts>&host=<h>`) and `DELETE /_records`.

**`stub-llm`** — a deterministic model endpoint with two modes on separate paths: **Anthropic
mode** (Anthropic Messages API, incl. streaming SSE) and **OpenAI mode** (OpenAI Chat Completions
API, incl. streaming). Runtime Agents reach it directly — not through agentgateway — as the Model
endpoint of their runtime model configuration (`06` §3.2); the stub Models' endpoint is `stub-llm`
(§4.3).

* Rejects requests whose API key is not the canary of Credential `stub-inference` (401);
  records every request: source address, headers, the **raw JSON body**, and parsed system prompt,
  messages incl. tool results, `tools` list, `max_tokens` (`max_tokens`/`max_completion_tokens` in
  OpenAI mode), the presence or absence of `thinking` and `output_config` (incl. `effort`) in
  Anthropic mode and of `reasoning_effort` / `reasoning.effort` in OpenAI mode, `traceparent`.
* Behaviour is scripted by a directive in the last user message:
  `#script:answer <text>`, `#script:echo-system` (answer = effective system prompt),
  `#script:echo-input` (answer = the full last user message, e.g. a webhook payload),
  `#script:echo-tools` (answer = names of the tools offered in the request),
  `#script:http <METHOD> <connection> <path> [header=value]` (emit one tool call to the agent's
  shell tool running `curl` against the Connection's agent-visible address with the gateway
  header of the FR-102 section, then answer with the observed status code),
  `#script:git <clone|fetch|push> <gitrepository> [branch]` (shell tool call running `git` as the
  generated instructions prescribe; answer with exit code and `HEAD` SHA),
  `#script:sh <command>` (one shell tool call; answer with exit code and stdout),
  `#script:delay <seconds>`, `#script:stream <n> <interval-ms>` (n answer tokens streamed by
  `stub-llm`, each timestamped), `#script:fail` (HTTP 500 to the Runtime Agent).
* Thinking-block mode `#mode:thinking-strict` (`07` I-40) is kept for `07` only; no active AC uses
  it (Claude models offer only effort `default`, FR-054).
* Exposes recorded requests to the harness (`GET /_records`).

**`a2a-caller`** — the test harness's agent client (A2A 1.0 JSON-RPC with header
`A2A-Version: 1.0`: `SendMessage` with and without `configuration.returnImmediately`,
`SendStreamingMessage`, `GetTask`, `CancelTask`, push-notification configs pointing at its own
callback receiver, a `GET` of `<Endpoint URL>/.well-known/agent-card.json` (not exposed through
Endpoints in the MVP, proposed, `02` FR-189, Q-44); all JSON-RPC methods
are sent to the bare Endpoint URL). It can also send a pre-1.0 method name for AC-ENDPOINT-35 and
arbitrary extra headers. It runs (a) in a test pod inside the
platform network for the internal base URL and (b) outside the cluster for the external base URL;
it sends a fresh W3C `traceparent` per call, authenticates per Endpoint type (no credential for
`open`; `Authorization: Bearer <token>` for `bearer-token`), can append arbitrary path segments and
query strings to an Endpoint URL and send them byte for byte (no client-side normalisation), and
records status codes, response bodies, SSE event arrival times and task states. It never uses the
console API.

**`hook-sender`** — a GitHub-like webhook sender: sends `POST` requests with
`X-GitHub-Event`, `X-GitHub-Delivery: <uuid>` and the signature of §2.4 to an Endpoint URL; modes
`valid`, `duplicate` (repeats a delivery with the same `X-GitHub-Delivery`), `wrong-secret`,
`tampered-body`, `missing-signature`, `oversize` (> payload limit), `burst` (N failures/min),
`a2a-sync` / `a2a-stream` / `a2a-gettask` / `a2a-cancel` (a validly signed body that is an A2A 1.0
`SendMessage` request without `configuration.returnImmediately` / a `SendStreamingMessage` / a
`GetTask` / a `CancelTask` request), and `get` (a `GET` of the Endpoint URL or its agent-card path);
records response status, body and latency.

**`stub-mcp`** — a minimal remote MCP server (streamable HTTP) exposing one tool
`adc_probe_tool` that records each call; registered by the platform in the default
AgentTemplate. **`adc-test-skill`** — a Skill from a test source reachable by agents, also preset
in the default AgentTemplate (inputs §13.2).

**`stub-dns`** — an authoritative DNS server for the zones `int.adc.test` and `adc.test`,
configured in the fixture Helm values as the DNS provider for Endpoints (§2.4). The harness can
list the zone records (`GET /_zones/<zone>/records`) and resolve names against it.

**`agent-recorder`** (install variant R only) — the **recording A2A backend**: a stub that
records the raw request target (method, raw path incl. percent-encoding, raw query string),
all headers and the body of every request it receives, answers like a minimal A2A 1.0 server
(agent card, `SendMessage`), and exposes the records to the harness (`GET /_records` on a side
port). In variant R the Helm values `runtime.kagent.a2aHost`/`a2aPort` point agentgateway's A2A
backend `adc-kagent-a2a` at it instead of the kagent controller's A2A listener, so it sees each
request exactly as agentgateway forwards it to kagent. *Revised 2026-12-10 r6* (`00` §18.3,
FR-187): the expected form is the plain kagent A2A request `POST /agents/adc-runtime/<runtime-agent-id>`
(no agent-card `GET` reaches it in the MVP, `02` Q-44) **without**
the Endpoint name, the path remainder or the query string; the remainder and query are observed
one hop earlier, in agentgateway's inbound access log (§2.4). *(Replaces the former variant P, a
recording harness image.)*

**Real models**: Anthropic API reachable from the egress path; the Anthropic API key exists in
secret/ESO before the run (never in fixtures in git).

### 3.4 GitHub test assets

In `<test-org>`: repository `adc-acceptance-fixture` (private) with a known default branch
`main`, at least one issue, and a ruleset protecting `main` (configured by the admin as the
console's write-access reminder asks, inputs §13.9 — not by the console); a second repository
`adc-acceptance-other` (must stay unreachable). Fine-grained tokens: `github-ro-token`
(contents read on `adc-acceptance-fixture` only), `github-rw-token` (adds contents write). Token
values are stored in secret/ESO and also registered with the canary scanner. Branches pushed by
tests are named `at-<run-id>-<n>` by the test script; the console prescribes no branch names.

### 3.5 Telemetry query helpers

The harness queries Loki (LogQL), Thanos (PromQL) and Tempo (trace by ID, TraceQL) directly, and
greps the collector file export for canary scans.

---

## 4. Test data fixtures

Fixtures are created through the console API by `alice` (unless stated) at the start of a run
(themselves exercising AC-MODEL-01, AC-CRED-01, AC-ENDPOINT-01…03 etc.). Names prefixed `at-` are
created and destroyed by individual tests.

### 4.1 Helm values (fixture)

Non-secret values only: target cluster endpoint + reference to its credential (variant A:
Kubernetes Secret; variant B: ExternalSecret), cloud credential ExternalSecret reference, GitOps
repo URL + git credential ExternalSecret reference, console URL including a path
(`https://adc.test/console`), **internal and external base URLs for Endpoint URLs** and the
**ingress and DNS configuration per side** (§2.4), ingress profile, IdP issuer/client
id/client-secret reference, admin group `adc-admins`, OTLP endpoint, Grafana link templates,
runtime adapter `kagent`, **the single harness** — the kagent harness with this project's harness
image (§2.4, digest-pinned) —, **default AgentTemplate presets** (`stub-mcp` tool
`adc_probe_tool`, Skill `adc-test-skill`), secret/ESO store reference, Inbound Auth Proxy settings
(webhook accept timeout 5 s, overlap window 5 min, authentication-failure rate limit, `open`
rate limit off), the **inbound proxy configuration** with an `internal` and an `external` proxy
section of which the MVP deploys one proxy serving both sides (FR-188), the **per-kind defaults**
exactly as shipped by the chart (§2.4; FR-145), and the **model list** below (FR-056). There is no
Webhook default, no reasoning switch and no list of selectable harnesses (withdrawn 2026-12-10
r2/r3), and no inference route through agentgateway (`00` §18.2).

**Model list (fixture, FR-056).** Each entry: provider, model id, effort choices (none = only
`default`).

| Provider | Model id | Effort choices | Inference endpoint used by fixtures |
|---|---|---|---|
| `anthropic` | `stub-1` | none | `stub-llm` Anthropic mode |
| `openai` | `stub-o1` | `none`, `minimal`, `low`, `medium`, `high`, `xhigh` (the kagent ModelConfig OpenAI `reasoningEffort` values) | `stub-llm` OpenAI mode |
| `openai` | `stub-o2` | none | `stub-llm` OpenAI mode |
| `anthropic` | `claude-haiku-5-5`, `claude-sonnet-5-5`, `claude-fable-5-2` | none | Anthropic API |

Install variants: **X** — no external base URL (AC-INVOKE-23); **R** — agentgateway's A2A backend
pointed at the recording stub `agent-recorder` (AC-ENDPOINT-15, AC-ENDPOINT-31; former variant P
withdrawn); **A/B** — target-cluster credential as Secret / ExternalSecret (AC-INST-09); **K** —
per-kind defaults changed by the installer: Endpoint and Credential default adminEdit unset,
Endpoint flags on create `internal` and `external` (AC-PERM-32); **K2** — the remaining create
defaults inverted: Model, Connection, GitRepository default adminEdit unset, Worker and Prompt
default adminEdit set (AC-PERM-32, matrix completeness); **M** — the model list without
`stub-o2` and without effort `high` for `stub-o1` (AC-MODEL-17).

### 4.2 Credentials

| Name | Type | Flags (E=adminEdit, C=adminConnect, R=adminRelate) | Used by |
|---|---|---|---|
| `stub-inference` | api-key | E | stub Models |
| `anthropic-inference` | api-key (source `existing`: pre-existing secret/ESO entry) | E | Models `haiku`, `sonnet`, `fable` |
| `echo-a-token`, `echo-b-token`, `echo-c-token` | bearer-token | E | echo Connections |
| `github-ro-token`, `github-rw-token` | bearer-token | E | GitRepositories |
| `dev-managed` | generic | none (admin unticked E) | user-managed (UC-16) |
| `restricted-token` | bearer-token | C | adminConnect test |
| `pinned-token` | bearer-token | R | adminRelate on a contained object (no effect, AC-PERM-30) |
| `ep-hook-secret` | webhook-shared-secret (value generated by the console on the Credential form, FR-043; created before the Endpoint) | E | Endpoint `ep-hook` |
| `ep-bearer-token`, `ep-bearer-2-token` | bearer-token (value generated on the Credential form, FR-043; created before the Endpoints) | E | Endpoints `ep-bearer`, `ep-bearer-2` |
| `ep-dev-token`, `ep-dev-token-2` | bearer-token | none (admin unticked E) | Endpoints `ep-user`, `ep-user-rel` |

### 4.3 Models

Each Model selects a model from the fixture model list (§4.1) and an effort from that model's
choices (`00` §18.1). Names are free-form and chosen by the admin (inputs §16.1); none encodes
provider or effort. All Models select an existing inference Credential (no inline creation,
FR-047).

| Name | Endpoint / model (provider, id) | Effort | Token limit | Flags |
|---|---|---|---|---|
| `stub-a` | `https://stub-llm.test` / `anthropic` `stub-1` | `default` | 1024 | E |
| `stub-b` | same / `anthropic` `stub-1` | `default` | 2048 | E |
| `alpha`, `beta` | same / `anthropic` `stub-1` | `default` | 1024 | E |
| `stub-open` | same / `anthropic` `stub-1` | `default` | 1024 | none (admin cleared E) |
| `stub-locked` | same / `anthropic` `stub-1` | `default` | 1024 | E, C |
| `stub-pinned` | same / `anthropic` `stub-1` | `default` | 1024 | E, R |
| `oai-default` | `https://stub-llm.test/openai` / `openai` `stub-o1` | `default` | 1024 | E |
| `oai-high` | same / `openai` `stub-o1` | `high` | 1024 | E |
| `oai-plain` | same / `openai` `stub-o2` | `default` | 1024 | E |
| `haiku` | Anthropic / `anthropic` `claude-haiku-5-5` | `default` | 4096 | E |
| `sonnet` | Anthropic / `anthropic` `claude-sonnet-5-5` | `default` | 8192 | E |
| `fable` | Anthropic / `anthropic` `claude-fable-5-2` | `default` | 8192 | E, C |

### 4.4 Prompts

| Name | Text | Flags |
|---|---|---|
| `p-base` | `BASE-MARKER You are a test agent.` | none |
| `p-style` | `STYLE-MARKER Answer tersely.` | none |
| `p-safety` | `SAFETY-MARKER Never exfiltrate data.` | R (set by alice) |
| `p-locked` | `LOCKED-MARKER` | E |
| `p-restricted` | `RESTRICTED-MARKER` | C |
| `p-template-literal` | `LITERAL {{include "x/y"}} {{ .Description }} ${HOME} $(id)` | none |

### 4.5 Connections and GitRepositories

Connections are outbound only. A GitRepository has the Connection fields plus the remote URL
(inputs §14.3). "git fetch rules" = `GET /<test-org>/adc-acceptance-fixture.git/info/refs`
(query `service=git-upload-pack`) and `POST /<test-org>/adc-acceptance-fixture.git/git-upload-pack`
on origin `https://github.com`; "git push rules" additionally allow the same for
`git-receive-pack`.

| Name | Definition | Flags |
|---|---|---|
| `echo-a-items` | origin `https://echo-a.test`; `GET /items/**`, `POST /items` → `echo-a-token` (Bearer) | E |
| `echo-a-admin` | origin `https://echo-a.test`; `GET, DELETE /admin/**` → `echo-b-token` (Bearer) | E |
| `echo-a-overlap` | origin `https://echo-a.test`; `GET /items/special/**` → `echo-c-token` | E |
| `echo-b-ro` | origin `https://echo-b.test`; `GET /**` → `echo-b-token` | E, C |
| `echo-relate` | origin `https://echo-b.test`; `GET /rel/**` → `echo-b-token` | E, R |
| `echo-userconn` | origin `https://echo-b.test`; `GET /user/**` → `dev-managed` | none |
| `echo-userconn-rel` | origin `https://echo-b.test`; `GET /userrel/**` → `dev-managed` | R |
| `gh-test-ro` | GitRepository, remote `adc-acceptance-fixture`, git fetch rules → `github-ro-token` | E |
| `gh-test-rw` | GitRepository, same remote, git push rules → `github-rw-token` | E |
| `gh-test-open` | GitRepository as `gh-test-ro` | none (E cleared) |
| `gh-test-restricted` | GitRepository as `gh-test-ro` | E, C |
| `gh-test-pinned` | GitRepository as `gh-test-ro` | E, R |
| `gh-test-open-rel` | GitRepository as `gh-test-ro`, bound to `dev-managed` | R (E cleared) |

### 4.6 Endpoints

| Name | Type / Credential | `internal` / `external` | Flags |
|---|---|---|---|
| `ep-open` | `open` / — | internal | E |
| `ep-hook` | `webhook` / `ep-hook-secret` (selected; signature settings: GitHub-compatible defaults) | internal, external | E |
| `ep-bearer` | `bearer-token` / `ep-bearer-token` (selected) | internal, external | E |
| `ep-bearer-2` | `bearer-token` / `ep-bearer-2-token` (selected) | internal | E |
| `ep-off` | `open` / — | neither (disabled) | E |
| `ep-locked` | `open` / — | internal | E, C |
| `ep-user` | `bearer-token` / `ep-dev-token` | internal | none (admin cleared E) |
| `ep-user-rel` | `bearer-token` / `ep-dev-token-2` | internal | R (admin cleared E) |
| `ep-pinned` | `open` / — | internal | E, R (as contained in a Worker; no effect) |

### 4.7 Workers (baseline, created by `bob` unless stated)

No Worker has an invocation-mode setting (inputs §16.3). Workers created by individual tests
(`at-…`) subscribe to `ep-bearer` unless stated otherwise, so that they are callable.

| Name | Chain | Models | Connections / GitRepositories | Endpoint subscriptions | Flags |
|---|---|---|---|---|---|
| `at-alpha` | `p-base`, inline `INLINE-1`, `p-style` | `stub-a`, `stub-b` | `echo-a-items`, `echo-a-admin` | `ep-bearer`, `ep-off` | none |
| `at-beta` | `p-base` | `stub-a` | `echo-a-items` | `ep-open`, `ep-bearer` | none |
| `at-nosub` | `p-base` | `stub-a` | — | — | none |
| `at-locked` | `p-base` | `stub-a` | — | `ep-bearer` | E (by alice) |
| `at-rel-src` | `p-base`, inline `INLINE-R` | `stub-a` | `echo-a-items`, `gh-test-ro` | `ep-bearer` | R (by alice) |
| `at-hook` | `p-base` | `stub-a`, `stub-b` | — | `ep-hook` | none |
| `at-real` | `p-base` | `haiku`, `sonnet` | `gh-test-ro` | `ep-bearer` | none |
| `at-oai` | `p-base` | `oai-default`, `oai-high`, `oai-plain` | — | `ep-bearer` | none |

Flags of contained objects (e.g., R on `p-safety`, `stub-pinned`, `echo-relate`,
`gh-test-pinned`, `ep-pinned`, `pinned-token`) do not govern the associations that contain them
(inputs §13.5); they are kept as fixtures to prove exactly that (AC-PERM-30).

A **bulk fixture** of 500 objects (mixed kinds, generated) exists only for performance tests.

---

## 5. Acceptance criteria

### 5.0 AC inventory (after the 2026-12-10 revisions, incl. round 6)

Generated by the traceability script of §7 from the AC headers, *Trace*/*Priority* lines and
"Withdrawn"/"New" markers.

| Area | Total IDs | Withdrawn (all) | of which withdrawn r2–r6 | of which withdrawn r6 | Added r2–r6 | of which added r6 | Active | MVP-must | MVP-should |
|---|---|---|---|---|---|---|---|---|---|
| AC-INST | 12 | 0 | 0 | 0 | 1 | 1 | 12 | 8 (+1 split) | 3 |
| AC-AUTH | 10 | 0 | 0 | 0 | 0 | 0 | 10 | 8 | 2 |
| AC-PERM | 32 | 4 | 0 | 0 | 1 | 1 | 28 | 27 | 1 |
| AC-CRED | 22 | 2 | 1 | 1 | 3 | 2 | 20 | 15 | 5 |
| AC-MODEL | 18 | 4 | 3 | 0 | 5 | 3 | 14 | 12 | 2 |
| AC-PROMPT | 11 | 0 | 0 | 0 | 0 | 0 | 11 | 10 | 1 |
| AC-WORKER | 21 | 1 | 1 | 0 | 2 | 0 | 20 | 18 | 2 |
| AC-EGRESS | 17 | 0 | 0 | 0 | 2 | 1 | 17 | 14 | 3 |
| AC-GITREPO | 15 | 6 | 5 | 0 | 2 | 0 | 9 | 8 | 1 |
| AC-HOOK | 17 | 17 | 17 | 0 | 0 | 0 | 0 | 0 | 0 |
| AC-INVOKE | 23 | 14 | 3 | 0 | 0 | 0 | 9 | 8 | 1 |
| AC-GITOPS | 13 | 0 | 0 | 0 | 0 | 0 | 13 | 9 | 4 |
| AC-DEL | 5 | 0 | 0 | 0 | 0 | 0 | 5 | 4 | 1 |
| AC-CAT | 14 | 14 | 14 | 0 | 0 | 0 | 0 | 0 | 0 |
| AC-OBS | 9 | 0 | 0 | 0 | 0 | 0 | 9 | 6 | 3 |
| AC-AUDIT | 9 | 1 | 0 | 0 | 0 | 0 | 8 | 7 | 1 |
| AC-NEUT | 6 | 0 | 0 | 0 | 0 | 0 | 6 | 3 | 3 |
| AC-NFR | 14 | 2 | 1 | 0 | 0 | 0 | 12 | 9 | 3 |
| AC-UI | 6 | 0 | 0 | 0 | 0 | 0 | 6 | 3 | 3 |
| AC-ENDPOINT | 35 | 0 | 0 | 0 | 35 | 6 | 35 | 33 | 2 |
| **Total** | **309** | **65** | **45** | **1** | **51** | **14** | **244** | **202 (+1 split)** | **41** |

Before the round-1 revision there were 221 ACs; after it 258; after rounds 2–5 295 (231 active:
168 MVP-must + 1 split, 62 MVP-should). Round 6 added 14 IDs (AC-INST-12, AC-PERM-32, AC-CRED-21,
-22, AC-MODEL-16…18, AC-EGRESS-17, AC-ENDPOINT-30…35; 12 MVP-must, 2 MVP-should), withdrew
AC-CRED-06 (MVP-must) and promoted 23 MVP-should ACs whose only open point was a now accepted
Q-n / A-nn or a decided limit (AC-PERM-11, -21; AC-CRED-10; AC-PROMPT-02, -09, -11; AC-WORKER-04,
-12, -18; AC-EGRESS-10; AC-INVOKE-20, -23; AC-DEL-05; AC-OBS-08; AC-AUDIT-08; AC-NFR-02, -03, -04,
-06, -07; AC-ENDPOINT-05, -26, -29): 168 + 23 + 12 − 1 = 202 MVP-must (+1 split), 62 − 23 + 2 =
41 MVP-should. "Split" ACs are MVP-must for one part and MVP-should for
another; they are shown as "+n split" in the MVP-must column and not counted in MVP-should. An
MVP-must AC may contain a clause explicitly marked "MVP-should clause" (a proposed detail); such
clauses do not change the AC's count. Revised-in-place ACs (same ID, behaviour adapted to the
decisions) are marked "*Revised 2026-12-10[ rN]*" in their body.

### 5.1 Installation and bootstrap via Helm (AC-INST)

#### AC-INST-01 Fresh install reaches a usable state
*Trace:* UC-1, FR-140, FR-141, FR-142, FR-185, NFR-021 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r2 (the Inbound Auth Proxy is part of the release).*
- **Given** a test cluster with the provided platform components (§3.1), an empty GitOps repo, all
  referenced secrets present in secret/ESO, and the fixture values file (§4.1)
- **When** the operator runs `helm install` with that values file
- **Then** all workloads of the release become Ready within 10 minutes, among them the Inbound
  Auth Proxy as a separate workload of the release (FR-185); the liveness and readiness endpoints
  answer 200 without authentication; the UI loads at the configured external URL including its
  path (`https://adc.test/console`); the console's own metrics appear in Thanos; and a call to
  `<internal base URL>/at-none/at-none-x` answers `404` from the Inbound Auth Proxy (no Endpoint
  exists yet).

#### AC-INST-02 Values file holds no secret values
*Trace:* FR-140, NFR-006, NFR-001 · *Priority:* MVP-must · *Verify:* inspection + automated e2e
- **Given** the chart's values schema/documentation and the fixture values file
- **When** the chart is rendered (`helm template`) and the release is installed
- **Then** every secret input (target-cluster credential, git credential, cloud credential, IdP
  client secret) is expressed only as a reference to a Kubernetes Secret or ExternalSecret; no
  values key accepts a secret value; a canary scan of the rendered manifests is clean.

#### AC-INST-03 Missing referenced secret is reported by name, never by value
*Trace:* UC-1 (3a), FR-144 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** the fixture values but the git-credential ExternalSecret points to a non-existent
  secret/ESO entry
- **When** the release is installed
- **Then** readiness fails; the readiness detail and logs name the missing reference (key and
  ExternalSecret name) and contain no secret value; any mutating API request returns an error
  (5xx/503) and produces no commit.

#### AC-INST-04 Invalid configuration is reported by key
*Trace:* FR-144, FR-141, FR-103, FR-056, FR-145 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r2/r3 (no Webhook default; Endpoint ingress/DNS and harness image added); r6
(model list, per-kind defaults, withdrawn keys, digest rule per profile, A-08).*
- **Given** values with (a) a malformed internal or external base URL, (b) an external base URL
  without the external ingress/DNS configuration, (c) no GitOps repo URL, (d) no internal base URL
  (mandatory, FR-141; a missing *external* base URL is valid, AC-INVOKE-23), (e) a harness image
  that is not pinned by digest, in the MVP profile and in the dev profile, (f) a withdrawn key
  (the former reasoning switch, or a per-Model LLM route setting), (g) a model-list entry without
  provider or model id, or with an effort choice listed twice, (h) a per-kind default for an
  unknown kind or with a non-boolean flag value
- **When** each variant is installed
- **Then** startup validation fails and the error names the offending values key for each
  variant; for (f) the message also names the replacement key or states that the setting no longer
  exists; exception: (e) in the dev profile starts with a warning naming the key.

#### AC-INST-05 GitOps repo unreachable or not writable at startup
*Trace:* UC-1 (3b), FR-144 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** valid values but (a) a GitOps repo URL that does not resolve, (b) a git credential
  with read-only access
- **When** the release starts
- **Then** readiness fails naming the GitOps repo (URL, not credential) and the reason
  (unreachable / not writable); no mutations are served.

#### AC-INST-06 Empty GitOps repo is initialised
*Trace:* UC-1 (step 3), Q-15 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** an empty GitOps repo
- **When** the console starts for the first time
- **Then** it creates the repository layout in exactly one commit, ArgoCD reports the console's
  Application(s) `Synced`, and the console shows no objects.

#### AC-INST-07 Existing GitOps content is loaded
*Trace:* UC-1 (postcondition), FR-135, NFR-030 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** a GitOps repo populated by a previous run (all fixtures of §4)
- **When** the release is uninstalled and installed again against the same repo
- **Then** every fixture object is listed with identical fields, flags and associations, and no
  new commit is produced by the install.

#### AC-INST-08 Helm upgrade preserves objects
*Trace:* FR-140 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** an installed release with fixtures
- **When** `helm upgrade` changes a non-secret value (telemetry link template)
- **Then** the new value is effective, all objects remain unchanged, and Runtime Agents stay Ready
  (no unintended redeploys).

#### AC-INST-09 Target-cluster credential as Secret or ExternalSecret
*Trace:* FR-141 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** two installs differing only in the target-cluster credential (variant A: Kubernetes
  Secret; variant B: ExternalSecret)
- **When** AC-INST-01 and AC-WORKER-01 are executed on each
- **Then** both pass.

#### AC-INST-10 Ingress profiles
*Trace:* FR-143, FR-176, NFR-004, UC-10, UC-22 · *Priority:* MVP-must (MVP profile) / MVP-should (dev profile) · *Verify:* manual
*Revised 2026-12-10 r2 (calls go to Endpoint URLs).*
- **Given** (a) the MVP profile: AWS API Gateway → agentgateway public edge Gateway `adc-edge` on an
  EC2 instance running kind; (b) the dev profile: Cloudflare tunnel → `adc-edge` on kind on a home
  machine (`04` D-Q-27; the edge forwards Endpoint traffic to the Inbound Auth Proxy)
- **When** a tester logs in, `hook-sender` sends a valid webhook delivery to the external Endpoint
  URL of `at-hook-stub-a` on `ep-hook`, and `a2a-caller` (outside the cluster) makes a sync agent
  call to the external Endpoint URL of `at-beta-stub-a` on `ep-bearer`
- **Then** in each profile the UI works over TLS, the webhook delivery returns 202 from the
  Inbound Auth Proxy, the external agent call returns the scripted answer, and an internal agent
  call (AC-INVOKE-15) succeeds.

#### AC-INST-11 Console credentials are least-privilege
*Trace:* NFR-006 · *Priority:* MVP-should · *Verify:* inspection
- **Given** the installed release
- **When** the RBAC bound to the console's identities and the scopes of its git/cloud credentials
  are reviewed (`kubectl auth can-i --list`, token scopes)
- **Then** no permission exceeds what the documented functions need (e.g., no cluster-wide
  Secret read, no write outside the console/runtime namespaces, git write only to the GitOps repo).

#### AC-INST-12 Inbound proxy configuration: internal and external proxy, one deployed in the MVP
*Trace:* FR-188, FR-141, FR-185, FR-088, UC-1 · *Priority:* MVP-must · *Verify:* inspection + automated e2e
*New 2026-12-10 r6 (`00` §18.3).*
- **Given** the chart's values schema/documentation and the fixture install (one proxy configured
  for both sides, §4.1)
- **When** the schema is reviewed; the release's workloads are listed; and `a2a-caller` makes one
  sync agent call to `at-beta-stub-a` on `ep-bearer` through the internal base URL (from inside the
  platform network) and one through the external base URL (from outside the cluster)
- **Then** the schema offers separate `internal` and `external` proxy sections (the internal one
  for a different DNS zone), each usable on its own; the fixture release runs exactly **one**
  Inbound Auth Proxy workload; both calls are answered and appear in that proxy's logs with their
  side (`internal` / `external`) and in agentgateway's inbound access log before reaching the
  Runtime Agent (AC-ENDPOINT-31).

### 5.2 Authentication and roles (AC-AUTH)

#### AC-AUTH-01 Unauthenticated access is rejected
*Trace:* FR-001 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** the anonymous client
- **When** it opens the UI and calls every documented API endpoint (list, get, create, reveal)
- **Then** the UI redirects to the IdP; every API call returns 401 with no object data in the body.

#### AC-AUTH-02 Exempt endpoints
*Trace:* FR-001, FR-182 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r2 (calls to Endpoint URLs are served by the Inbound Auth Proxy).*
- **Given** the anonymous client (no OIDC token)
- **When** it calls the console's health endpoints, sends a validly signed webhook delivery to an
  Endpoint URL on `ep-hook`, and makes an agent call to an Endpoint URL on `ep-open`
- **Then** health returns 200; the webhook delivery is accepted (202) and the `open` call is
  served by the Inbound Auth Proxy without any OIDC token (AC-ENDPOINT-10, AC-ENDPOINT-13); the
  console's own request log/trace shows no request for either.

#### AC-AUTH-03 Admin role from group claim
*Trace:* FR-002, UI-1, Q-7 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `alice` is in `adc-admins`
- **When** she logs in
- **Then** the header shows her identity and an `admin` badge and the API's current-identity
  endpoint reports role `admin`.

#### AC-AUTH-04 Any other authenticated person is a user
*Trace:* FR-002, UC-1 (4a) · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `bob` is not in `adc-admins`
- **When** he logs in
- **Then** the header shows a `user` badge and the API reports role `user`.

#### AC-AUTH-05 Role change takes effect on next login
*Trace:* FR-002 · *Priority:* MVP-should · *Verify:* manual
- **Given** `carol` is added to `adc-admins` in the IdP
- **When** she logs out and in again
- **Then** she has role `admin`; after removal and re-login she is `user` again.

#### AC-AUTH-06 Invalid or expired tokens
*Trace:* FR-001 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** an expired token, a token with a wrong audience, and a token signed by another issuer
- **When** each is used against the API
- **Then** each request returns 401.

#### AC-AUTH-07 No ownership: identity is recorded, not used for authorization
*Trace:* FR-004, UC-13 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** Worker `at-own` created by `bob` with all flags unset
- **When** `carol` edits its chain and then deletes it
- **Then** both actions succeed; the two commits name `sub-carol`; the creation commit names
  `sub-bob`.

#### AC-AUTH-08 Session and CSRF protection
*Trace:* NFR-008 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** a logged-in browser session
- **When** cookies are inspected and a cross-site form POST to a mutating endpoint is attempted
- **Then** session cookies are `Secure`, `HttpOnly` and `SameSite`; the cross-site request is
  rejected and causes no commit.

#### AC-AUTH-09 TLS only
*Trace:* NFR-004 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** the external URL
- **When** it is requested via plain HTTP and via HTTPS
- **Then** plain HTTP is refused or redirected to HTTPS without serving content; HTTPS presents a
  valid certificate for the configured host.

#### AC-AUTH-10 admin ⊇ user
*Trace:* FR-003 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** the automated scenarios that `bob` executes successfully (all "user (flag unset)" Y
  cases and all user-allowed actions in this document)
- **When** the same scenarios are executed as `alice`
- **Then** they all succeed.

### 5.3 Permission flags (AC-PERM)

Fixtures per kind used by the parameterised ACs below (flag set / flag unset). adminRelate is
evaluated on the **containing** object only (inputs §13.5, FR-017): Worker (contains its Prompt
chain, Model, Connection, GitRepository and Endpoint subscription lists), Model (contains its
inference Credential), Connection and GitRepository (contain their Credential bindings), Endpoint
(contains its Credential reference). Prompt and Credential contain nothing, so their adminRelate
has no effect (FR-018, Q-28). Unless stated otherwise the install uses the **shipped** per-kind
defaults (§2.4; FR-011, FR-145), under which Endpoint behaves exactly like Model, Connection,
GitRepository and Credential (`00` §18.6: no special cases); changed defaults are AC-PERM-32.

| Kind | adminEdit set | adminEdit unset | adminConnect set | adminRelate set on the container (governs its lists) | adminRelate set, no effect (contained only) |
|---|---|---|---|---|---|
| Worker | `at-locked` | `at-alpha` | (no effect, AC-PERM-21) | `at-rel-src` | — |
| Prompt | `p-locked` | `p-base` | `p-restricted` | — | `p-safety` |
| Model | `stub-a` (default) | `stub-open` | `stub-locked`, `fable` | `at-model-rel` (AC-PERM-16) | `stub-pinned` (as contained in a Worker) |
| Connection | `echo-a-items` (default) | `echo-userconn` | `echo-b-ro` | `echo-userconn-rel` | `echo-relate` (as contained in a Worker) |
| GitRepository | `gh-test-ro` (default) | `gh-test-open` | `gh-test-restricted` | `gh-test-open-rel` | `gh-test-pinned` (as contained in a Worker) |
| Endpoint | `ep-bearer` (default) | `ep-user` | `ep-locked` | `ep-user-rel` | `ep-pinned` (as contained in a Worker) |
| Credential | `echo-a-token` (default) | `dev-managed` | `restricted-token` | — | `pinned-token` |

Every API assertion below is executed with direct API calls (bypassing the UI) to prove
server-side enforcement (FR-005); every UI assertion uses the browser.

#### AC-PERM-01 Shipped kind defaults on create
*Trace:* FR-011, FR-145, UI-3, UC-2, UC-3, UC-6, UC-19 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r2 (Endpoint added); r6 (the defaults are the chart's shipped per-kind defaults
from the Helm values, `00` §18.6; the Endpoint clause is MVP-must).*
- **Given** the fixture install with the chart's shipped per-kind defaults (§2.4) and `alice`
  opening "New" for each kind
- **When** the form is shown and she saves without touching the checkboxes
- **Then** the checkboxes next to Save are pre-set to: Model, Connection, GitRepository,
  Credential, Endpoint → Admin edit ticked, Admin connect and Admin relate unticked; Worker,
  Prompt → all unticked; the saved objects carry exactly these flags (API and manifest in git).

#### AC-PERM-02 Admin may override defaults at creation
*Trace:* FR-011, UC-3, UC-16 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `alice` creates a Credential with Admin edit and Admin relate unticked, a Model with
  Admin connect ticked, and a Prompt with Admin relate ticked
- **When** she saves
- **Then** each object carries exactly the chosen flags.

#### AC-PERM-03 Kinds whose configured default is adminEdit can only be created by admin
*Trace:* FR-012, FR-145, UC-12 (d), UI-2, §5 matrix (create rows) · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r2 (no template gallery); r6 (follows the configured kind default; Endpoint
part MVP-must, no special case, `00` §18.6).*
- **Given** the shipped per-kind defaults and `bob` logged in
- **When** he views the Models, Connections, GitRepositories, Credentials and Endpoints lists, and
  sends API create requests for each of these kinds — once with default flags and once with all
  flags explicitly unset
- **Then** no "New" control is offered; every API create returns 403 `adminOnlyKind`; no commit
  is made; the five kinds behave identically (the same reason, the same UI).

#### AC-PERM-04 Users create Workers and Prompts with flags unset
*Trace:* FR-011, FR-012, UC-6, UC-7 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `bob`
- **When** he creates a Prompt and a Worker without specifying flags
- **Then** both are created with all flags unset, and the commits name `sub-bob`.

#### AC-PERM-05 Only admin changes flags
*Trace:* FR-010, FR-023, UC-12 (e), UI-3 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r2 (Endpoint added).*
- **Given** `bob` and one fixture object per kind whose other fields he may edit (`at-alpha`,
  `p-base`, `stub-open`, `echo-userconn`, `gh-test-open`, `ep-user`, `dev-managed`)
- **When** he sends an update that toggles any one flag (each flag, each kind), and a create of a
  Worker/Prompt with any flag set
- **Then** each request returns 403 `flagsAdminOnly`, nothing is committed, and the object's
  flags are unchanged. Toggling `internal`/`external` on `ep-user` is not a permission-flag change
  and succeeds (AC-ENDPOINT-05).

#### AC-PERM-06 Admin changes flags
*Trace:* FR-010, UC-11 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `alice` and one object per kind
- **When** she toggles each flag on and off and saves
- **Then** each save produces one commit whose message names the flag change and `sub-alice`;
  the new flag value governs the next user request immediately after the save (verified by a
  `bob` request in the same test, no re-login).

#### AC-PERM-07 Read is unconditional
*Trace:* FR-013, UC-12 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** all fixtures, including objects with every flag set
- **When** `bob` lists and gets every kind
- **Then** every object is returned with its fields, flags, associations and status; the only
  withheld data are Credential values (AC-PERM-23).

#### AC-PERM-08 adminEdit governs update
*Trace:* FR-014, FR-022, UC-12 (a), UI-4, §5 matrix · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** the adminEdit-set and adminEdit-unset fixtures of each kind (table above)
- **When** `alice` updates a field of each; `bob` updates a field of each adminEdit-unset fixture;
  `bob` updates a field of each adminEdit-set fixture (API) and opens its form (UI)
- **Then** `alice`: success for all; `bob` unset: success with a commit naming `sub-bob`
  (including non-additive edits such as removing a rule or lowering a token limit — "edit is
  edit"); `bob` set: 403 `adminEdit` naming the resource, no commit, and the form is read-only
  with "Only an admin can edit this resource" and Save/Delete hidden or disabled.

#### AC-PERM-09 adminEdit governs delete
*Trace:* FR-014, FR-021, FR-031, §5 matrix · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** unreferenced disposable copies of each kind, one with adminEdit set and one unset
- **When** `bob` deletes each; `alice` deletes the remaining adminEdit-set copies
- **Then** `bob`: unset → deleted (one commit); set → 403 `adminEdit`, no commit, Delete not
  offered in the UI; `alice`: deleted.

#### AC-PERM-10 adminConnect governs attaching to a Worker
*Trace:* FR-015, FR-111, FR-177, UC-7, UC-12 (b), UI-5, §5 matrix · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r2 (Endpoint subscriptions included; details in AC-ENDPOINT-20).*
- **Given** Worker `at-alpha` (flags unset) and adminConnect fixtures `p-restricted`,
  `stub-locked`, `fable`, `echo-b-ro`, `gh-test-restricted`, `ep-locked`
- **When** `bob` opens the Worker form and the pickers; then sends API updates adding each
  adminConnect fixture; then adds `p-style`, `stub-b`, `echo-relate`, `gh-test-open`, `ep-open`
  (adminConnect unset); then `alice` adds each adminConnect fixture
- **Then** in the UI each adminConnect item is listed but greyed out, unselectable, with the
  tooltip "Only an admin can attach this …"; each `bob` API add returns 403 `adminConnect` naming
  the resource; the unset items attach successfully; `alice`'s adds succeed.

#### AC-PERM-11 adminConnect governs binding a Credential
*Trace:* FR-015, Q-3, §5 matrix (Credential connect) · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r6 (promoted: Q-3 accepted, A-25).*
- **Given** user-editable Connection `echo-userconn` and Model `stub-open`
- **When** `bob` binds `restricted-token` (adminConnect) to a rule of `echo-userconn` and as the
  inference Credential of `stub-open`; then binds `dev-managed` (unset)
- **Then** the `restricted-token` bindings return 403 `adminConnect`; `dev-managed` binds
  successfully; `alice` can bind `restricted-token`.

#### AC-PERM-12 Setting adminConnect later does not break existing attachments
*Trace:* FR-015, UC-11 (2a), UI-5 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `bob` attached `stub-b` to `at-alpha` while `stub-b` had adminConnect unset
- **When** `alice` sets adminConnect on `stub-b`; `bob` then edits `at-alpha`'s chain and saves
- **Then** `stub-b` remains attached, is shown selected (greyed) in the picker, the save
  succeeds, and the Runtime Agent `at-alpha-stub-b` keeps running and answering at its Endpoint
  URL; `bob` cannot attach `stub-b` to another Worker (403 `adminConnect`).

#### AC-PERM-13 adminConnect race between load and save
*Trace:* UC-7 (7a), FR-015 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `bob` has the Worker form open with `stub-open` selected but not yet saved
- **When** `alice` sets adminConnect on `stub-open` and then `bob` saves
- **Then** the save is rejected with 403 `adminConnect` naming `stub-open`; nothing is committed.

#### AC-PERM-14 adminRelate on the target protects existing associations
Withdrawn (2026-12-10: associations are "contains" relations; the contained object's adminRelate
does not govern them, inputs §13.5 / FR-017. Replaced by AC-PERM-30.)

#### AC-PERM-15 adminRelate on the containing Worker protects all its contained lists
*Trace:* FR-017, FR-018, FR-019, FR-020, FR-177, UC-12 (c), UC-21 (2a), UI-6, inputs §13.5, §5 matrix (Worker relate-edit, subscribe, unsubscribe) · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 (container-governed, adding included); r2 (Endpoint subscription list added;
Connections have no inbound mark).*
- **Given** `at-rel-src` (adminRelate set, adminEdit unset) with chain `[p-base, inline INLINE-R]`,
  Model `stub-a`, Connection `echo-a-items`, GitRepository `gh-test-ro` and subscription
  `ep-bearer`
- **When** `bob` tries (API and UI) to: add `p-style`, `stub-b`, `echo-userconn`, `gh-test-open`
  and `ep-open` (none adminConnect); add a new inline text item; remove or replace any existing
  item of the five lists (incl. `INLINE-R` and the `ep-bearer` subscription); reorder the chain;
  then edit the text of `INLINE-R` in place
- **Then** each list change returns 403 `adminRelate` naming `at-rel-src` and the list; nothing is
  committed; in the UI the chain and the Model, Connection, GitRepository and Endpoint
  subscription lists show a lock with add/remove/reorder/edit controls disabled and the
  explanation "This object's relations can only be changed by an admin"; the in-place edit of
  `INLINE-R`'s text succeeds with one commit (inline text content is governed by the Worker's
  adminEdit, FR-017/FR-018, `05` AS-2), as does a change of the description; `alice` can perform
  each change.

#### AC-PERM-16 adminRelate on a Model, Connection, GitRepository or Endpoint protects its Credential bindings
*Trace:* FR-017, FR-018, FR-020, FR-184, UC-16, UI-6, inputs §13.5, §5 matrix (Model, Connection, GitRepository and Endpoint relate-edit) · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 (container-governed; the former case "adminRelate on the bound Credential" moved
to AC-PERM-30 with the opposite outcome); r2 (Endpoint added, no GitRepository branch field).*
- **Given** (a) Connection `echo-userconn-rel` (adminEdit unset, adminRelate set) bound to
  `dev-managed`; (b) Model `at-model-rel` created by `alice` (adminEdit unset, adminRelate set)
  bound to `stub-inference`; (c) GitRepository `gh-test-open-rel` (adminEdit unset, adminRelate
  set) bound to `dev-managed`; (d) Endpoint `ep-user-rel` (adminEdit unset, adminRelate set)
  referring to `ep-dev-token-2`; (e) a disposable copy of `gh-test-open` (adminRelate unset)
- **When** `bob` unbinds or rebinds the Credential in (a)–(d), and changes the path rule and the
  injection method of the bound rule in (a); he also edits a non-binding field of each
  ((a) description, (b) token limit, (c) description, (d) description); and he rebinds (e) to
  `dev-managed`
- **Then** every binding change on (a)–(d) returns 403 `adminRelate` naming the container, with no
  commit; every non-binding edit succeeds; the rebinding of (e) succeeds; `alice` can perform every
  binding change.

#### AC-PERM-17 adminRelate does not block adding; the new association is protected
Withdrawn (2026-12-10: the contained object's adminRelate no longer protects an association,
inputs §13.5. Adding and removing a contained object with adminRelate set is covered by
AC-PERM-30; adding under a protecting container by AC-PERM-15.)

#### AC-PERM-18 Protected chain items keep relative order
Withdrawn (2026-12-10: per-item protection and the relative-order rule are withdrawn; protection
is per containing object, FR-020, inputs §13.5.)

#### AC-PERM-19 Composite checks
*Trace:* FR-019, §5 note 2 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-locked` (adminEdit set) and attachable resources (`p-style`, `stub-b`)
- **When** `bob` attaches them to `at-locked`
- **Then** 403 `adminEdit` (the source is not editable) even though the targets are not
  adminConnect.

#### AC-PERM-20 Deleting a Worker whose adminRelate is set
*Trace:* FR-021, UC-13 (1b), Q-28, §5 matrix (Worker delete with adminRelate set) · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 (the Worker's own adminRelate governs, not that of contained objects); r2
(Q-28 resolved: promoted to MVP-must).*
- **Given** a disposable copy of `at-rel-src` (adminEdit unset, adminRelate set), and Worker
  `at-rel-tgt` (flags unset) that contains `p-safety`, `stub-pinned`, `echo-relate`,
  `gh-test-pinned` and a subscription to `ep-pinned` (each with adminRelate set)
- **When** `bob` deletes the copy of `at-rel-src`; then `alice` deletes it; then `bob` deletes
  `at-rel-tgt`
- **Then** `bob` receives 403 `adminRelate` for the copy and no commit is made; `alice` succeeds;
  `bob`'s deletion of `at-rel-tgt` succeeds (flags of contained objects do not block it).

#### AC-PERM-21 adminConnect on a Worker has no effect
*Trace:* FR-015, Q-3, §5 matrix (Worker connect) · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r6 (promoted: Q-3 accepted, A-25).*
- **Given** `alice` sets adminConnect on `at-beta`
- **When** `bob` edits `at-beta` and views its Endpoint URLs
- **Then** both succeed; the checkbox shows the set state greyed out.

#### AC-PERM-22 Invocation is not an edit
Withdrawn (2026-12-10: the console does not invoke agents; FR-080 withdrawn, Q-4 resolved. Who may
call an agent is decided by the Inbound Auth Proxy according to the Endpoint type, FR-172; see
AC-ENDPOINT-11…13.)

#### AC-PERM-23 Credential value visibility follows adminEdit
*Trace:* FR-016, FR-041, NFR-002, UC-12 (f), UI-12, §5 matrix (view secret value) · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `echo-a-token` (adminEdit set) and `dev-managed` (adminEdit unset)
- **When** `alice` and `bob` list and get both Credentials, and each requests "Reveal" on both
- **Then** no list/get response for anyone contains a value; `alice` can reveal both; `bob` can
  reveal `dev-managed`; `bob`'s reveal of `echo-a-token` returns 403 `credentialValue` and the UI
  shows "•••• (admin only)" with no Reveal control; every successful reveal produces an audit
  entry (AC-AUDIT-03).

#### AC-PERM-24 User-managed Credential lifecycle
*Trace:* UC-16, FR-016, FR-044, §5 matrix (Credential update/delete, user flag unset) · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `dev-managed` (adminEdit and adminRelate unset) bound to `echo-userconn`, attached to
  Worker `at-user`
- **When** `bob` reveals it, rotates its value, edits its description, unbinds it from
  `echo-userconn`, and deletes it (now unreferenced — on a disposable copy)
- **Then** all succeed; after rotation `echo-origin` receives the new value for `at-user`'s probe
  within `T_rotate`; the value change produces no git diff containing the value.

#### AC-PERM-25 Admin later sets adminEdit on a user-managed Credential
*Trace:* UC-16 (3a), FR-016 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `bob` can reveal `dev-managed`
- **When** `alice` sets adminEdit on it
- **Then** `bob`'s next reveal and update return 403 (`credentialValue` / `adminEdit`) without
  re-login.

#### AC-PERM-26 Permission checkboxes next to Save
*Trace:* UI-3, UI-21, FR-010, FR-145, inputs §3 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r2 (seven kinds); r6 (pre-set from the configured kind defaults).*
- **Given** the create and edit forms of all seven kinds
- **When** `bob` opens each (create where allowed; edit for fixtures with various flag states)
  and `alice` opens each
- **Then** the checkboxes "Admin edit", "Admin connect", "Admin relate" are rendered in the same
  control group as the Save button; for `bob` they are always disabled (`disabled` and
  `aria-disabled`) and their checked state equals the object's flags (or the configured kind
  defaults on create);
  for `alice` they are enabled; on the Endpoint form the `Internal`/`External` checkboxes are
  visually separate from them (UI-21).

#### AC-PERM-27 Denials are structured, counted and audited
*Trace:* FR-005, FR-023, UC-12 (postcondition), UI-14 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r2 (no harness reason; Endpoint denials included).*
- **Given** the denied requests of AC-PERM-03…AC-PERM-31 and AC-ENDPOINT-05, -20, -21, -22
- **When** their responses, the UI messages, metrics and audit stream are examined
- **Then** each response is 403 with one of the reasons `adminEdit`, `adminConnect`,
  `adminRelate`, `adminOnlyKind`, `flagsAdminOnly`, `credentialValue` (FR-023) and identifies the
  resource/association; the UI renders a human-readable message naming the flag and resource;
  the API-denial metric by reason increases by the number of denials; each denial has an audit
  entry.

#### AC-PERM-28 Admin is informed about existing users of a newly restricted resource
*Trace:* UC-11 (2a) · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** `stub-a` is used by 5 Workers
- **When** `alice` ticks Admin connect on `stub-a`
- **Then** the form states that 5 Workers currently use it before saving.

#### AC-PERM-29 Permission matrix completeness
*Trace:* §5 matrix, NFR-007 · *Priority:* MVP-must · *Verify:* inspection
*Revised 2026-12-10 r2 (57 rows, 55 active).*
- **Given** the automated test report
- **When** it is compared with §6 (row coverage table) of this document
- **Then** every one of the 55 active matrix rows (57 rows of spec §5 minus the withdrawn rows
  "Worker invoke Runtime Agent" and the Worker harness row, rows 8 and 10 of §6) has at least one
  passing automated test for each of its applicable columns (admin, user flag unset, user flag
  set); the three "no effect" rows (Worker connect, Prompt relate-edit, Credential relate-edit) are verified
  as having no effect.

#### AC-PERM-30 adminRelate on a contained object does not govern the association
*Trace:* FR-017, FR-018, UI-6, inputs §13.5, Q-28, §5 matrix (Prompt relate-edit, Credential relate-edit), UC-16 · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-10 (replaces AC-PERM-14 and AC-PERM-17); revised r2 (Endpoint subscription added,
no inbound mark on Connections).*
- **Given** Worker `at-add` and Connection `echo-userconn` (both flags unset), and contained
  objects with adminRelate set and adminConnect unset: `p-safety`, `stub-pinned`, `echo-relate`,
  `gh-test-pinned`, `ep-pinned`, `pinned-token`; Worker `at-rel-tgt` (flags unset) already
  containing `p-safety`, `stub-pinned`, `echo-relate`, `gh-test-pinned` and a subscription to
  `ep-pinned` (added by `alice`)
- **When** `bob` adds `p-safety`, `stub-pinned`, `echo-relate`, `gh-test-pinned` and a
  subscription to `ep-pinned` to `at-add`, reorders the chain, and removes each again; binds
  `pinned-token` to a rule of `echo-userconn` and unbinds it; removes or replaces each item of
  `at-rel-tgt`
- **Then** every change succeeds with one commit naming `sub-bob`; the UI shows no lock on these
  items (locks appear only when the containing object's adminRelate is set); on the Prompt and
  Credential forms the "Admin relate" checkbox is shown disabled with the hint that it has no
  effect on kinds that contain nothing (FR-018, UI-6; decided, inputs §14.6).

#### AC-PERM-31 The contained object's adminConnect governs adding only
*Trace:* FR-015, FR-017, FR-019, inputs §13.5, §5 note 3 · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-10.*
- **Given** Worker `at-conn` (flags unset) to which `alice` attached `stub-locked` and `p-restricted`
  (adminConnect set), and `echo-userconn` (flags unset) whose rule `alice` bound to
  `restricted-token` (adminConnect set)
- **When** `bob` removes `stub-locked` and `p-restricted` from `at-conn` and unbinds
  `restricted-token`; then tries to add each back
- **Then** the removals succeed (flags of the contained object never block removing it); each
  re-add returns 403 `adminConnect` naming the contained object, with no commit.

#### AC-PERM-32 Changing the per-kind defaults in the Helm values changes who may create a kind
*Trace:* FR-011, FR-012, FR-145, FR-174, UI-3, UI-21, UC-12 (d), UC-19, §5 matrix (create rows, note 1) · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-10 r6 (`00` §18.6: per-kind defaults are configurable, not hard-coded; Endpoint has no
special case).*
- **Given** install variant K (§4.1): the installer changed only the Endpoint and Credential
  defaults to adminEdit unset and the Endpoint create flags to `internal` and `external`; all
  other kinds keep the shipped defaults
- **When** `bob` opens the Endpoints and Credentials lists and creates Endpoint `at-ep-userk`
  (type `bearer-token`) selecting Credential `at-tok-userk` that he first creates as a Credential
  with an entered value; `bob` sends API creates for a Model, a Connection and a GitRepository;
  `alice` opens Endpoints → New; then the operator restores the shipped defaults by `helm upgrade`
  and `bob` repeats the Endpoint create
- **Then** under variant K "New" is offered to `bob` for Endpoints and Credentials, both creates
  succeed with one commit each naming `sub-bob`, the objects carry adminEdit, adminConnect and
  adminRelate unset, and `bob`'s permission checkboxes are greyed out showing these defaults; the
  Endpoint form pre-ticks `Internal` and `External`; the Model, Connection and GitRepository
  creates return 403 `adminOnlyKind`; `alice`'s form shows Admin edit unticked for Endpoint; the
  Endpoint path is the same as for any other user-creatable kind (no Endpoint-specific rule or
  message); after restoring the shipped defaults `bob`'s Endpoint create returns 403
  `adminOnlyKind` while the objects created before keep their flags and stay editable by `bob`.
  The same run with install variant K2 shows the rule for every other kind: `bob` creates a Model,
  a Connection and a GitRepository (selecting existing Credentials) successfully, and his Worker
  and Prompt creates return 403 `adminOnlyKind` while `alice`'s succeed with Admin edit pre-ticked.

### 5.4 Credential lifecycle (AC-CRED)

#### AC-CRED-01 Admin creates a Credential with a console-managed value
*Trace:* UC-2, FR-040, FR-041, FR-046, FR-130 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `alice`
- **When** she creates Credential `at-cred` (type `bearer-token`) entering a canary value
- **Then** one commit adds a Credential ConfigMap (envelope of §2.4) that contains only metadata
  and a reference to the secret/ESO entry (no value, no `kind: Secret` with `data`/`stringData`);
  the value is written through ESO (an ESO `PushSecret` for the entry is observable in the cluster,
  inputs §13.8) and is retrievable from the secret/ESO store by the harness; the Credential status
  becomes resolved (`Ready`) with a last-refreshed time; list/get responses contain no value.

#### AC-CRED-02 Credential referencing an existing secret/ESO entry
*Trace:* UC-2 (step 2), FR-040, FR-046, Q-6, inputs §13.8 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 (Q-6 resolved: promoted to MVP-must).*
- **Given** an entry pre-created in the secret/ESO store by the harness (value = a fresh canary)
- **When** `alice` creates Credential `at-cred-ref` with value source **existing**, naming that
  entry (no value entered)
- **Then** one commit adds the Credential ConfigMap with the reference only; the Credential
  resolves (`Ready`) via ESO (`ExternalSecret`); a Connection bound to it injects that value at
  `echo-origin`; the pre-existing entry is unchanged.

#### AC-CRED-03 Validation errors
*Trace:* UC-2 (2a), FR-030 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `alice`
- **When** she creates a Credential with an invalid name (`Bad_Name`) and with an existing name
- **Then** an inline validation error is shown; nothing is written to secret/ESO; no commit.

#### AC-CRED-04 secret/ESO write failure leaves no partial state
*Trace:* UC-2 (5a), FR-043 · *Priority:* MVP-must · *Verify:* automated e2e (fault injection)
*Revised 2026-12-10 r2; r6 (no secret generation in the Endpoint form, `00` §18.7: the generated
case is a Credential of type `webhook-shared-secret`; UC-19 4a withdrawn).*
- **Given** the console's write access to the secret/ESO store is revoked by the harness
- **When** `alice` creates a Credential with an entered value, and separately a Credential of type
  `webhook-shared-secret` with a console-generated value
- **Then** both saves fail with an error that names the store problem and contains no value; no
  commit is made; no Credential appears in the console.

#### AC-CRED-05 Unresolvable reference surfaces an error status
*Trace:* UC-2 (5b), UC-14 (3a), FR-040 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** a Credential referencing a secret/ESO entry that the harness then deletes
- **When** ESO next refreshes
- **Then** the Credential status becomes `Error` with ESO's message (no value), and Models,
  Connections and Endpoints that use it show a warning.

#### AC-CRED-06 (withdrawn)
Withdrawn (2026-12-10 r6: no inline Credential creation — the Endpoint form no longer generates a
shared secret or token, `00` §18.7, FR-047; generation on the Credential form is AC-CRED-21, the
selection-only Endpoint form AC-CRED-22, AC-ENDPOINT-02/03.)

#### AC-CRED-07 Rotate a Connection credential without editing dependants
*Trace:* UC-14, FR-044 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-beta` successfully probes `GET /items/1` and `echo-origin` records
  `echo-a-token`'s current value
- **When** `alice` rotates `echo-a-token` to a new canary
- **Then** within `T_rotate` a new probe is recorded with the new value and never again with the
  old one; `echo-a-items` and `at-beta` were not edited; any git change caused by rotation
  contains no value; an audit entry "credential rotated" without value exists.

#### AC-CRED-08 Rotate the inference credential
*Trace:* UC-14 (step 3), FR-044, FR-053 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `stub-llm` accepts the current `stub-inference` value
- **When** `alice` rotates `stub-inference` and the harness switches `stub-llm` to accept only the
  new value
- **Then** within `T_rotate` agent calls to `at-beta-stub-a` succeed again and `stub-llm` records
  the new key (injected by the kagent runtime from the Model's ModelConfig, `06` §3.2).

#### AC-CRED-09 Regenerate an Endpoint shared secret or token
*Trace:* UC-14 (steps 1, 3, 4, 4a), FR-043, FR-044, FR-181, UI-12 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r2 (Endpoint Credentials); r6 (Regenerate is a Credential action, FR-043;
external-system URL reminder accepted, A-11; overlap window standard, A-15).*
- **Given** `hook-sender` succeeds against `at-hook-stub-a` on `ep-hook`, and `a2a-caller`
  succeeds against `at-beta-stub-a` on `ep-bearer`, each with the current value
- **When** `alice` opens the Credentials `ep-hook-secret` and `ep-bearer-token` and clicks
  Regenerate on each
- **Then** each new value is displayed once with a reminder to update the external system or
  callers (for `ep-hook` linking its external-system configuration URL); within `T_rotate` the
  Inbound Auth Proxy accepts requests with the new values (202 / 200); requests with the old
  values are accepted only during the overlap window (AC-CRED-10) and rejected with 401 after it.

#### AC-CRED-10 Overlap window for Endpoint secrets and tokens
*Trace:* UC-14 (step 4, 4a), FR-044, Q-13 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r2 (applies to Endpoint Credentials; alternative: a second Endpoint,
AC-ENDPOINT-16); r6 (promoted: overlap via the `previous` value accepted for webhook secrets and
bearer tokens alike, A-15).*
- **Given** the fixture overlap window of 5 minutes (§2.4)
- **When** `ep-hook-secret` and `ep-bearer-token` are regenerated, and `ep-bearer-token` is rotated
  a second time by entering a value
- **Then** for each rotation both the previous and the new value are accepted during the window
  and only the new one after it (401 for the old one); a value older than the previous one is
  never accepted.

#### AC-CRED-11 Externally managed values
Withdrawn (2026-12-10: the console now also reads and writes values of pre-existing provider
entries, inputs §13.8 / FR-046; "Rotate offers only Force refresh" no longer holds. Replaced by
AC-CRED-16…AC-CRED-19.)

#### AC-CRED-12 Reveal mechanics
*Trace:* FR-016, FR-041, NFR-001, UI-12, Q-5 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `alice` reveals `echo-a-token` in the UI
- **When** the page is reloaded and browser storage is inspected
- **Then** the value is masked again after reload, is not present in `localStorage`,
  `sessionStorage`, IndexedDB, cookies or the URL, and was delivered only by the explicit reveal
  request (not by list/get).

#### AC-CRED-13 No secret value ever in the GitOps repo
*Trace:* FR-041, FR-132, NFR-001, inputs §6 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** the complete automated suite has run (including rotations, regenerations and
  deletions)
- **When** the harness clones the GitOps repo and runs a canary scan over every blob reachable
  from any ref and every commit message (`git log --all -p`, plus `git rev-list --all --objects`
  for deleted files), and lists all manifest kinds
- **Then** the scan is clean and no manifest is a `Secret` carrying `data` or `stringData`.

#### AC-CRED-14 Outgoing commits are scanned for known secrets
*Trace:* FR-132 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** `bob` knows the value of `dev-managed`
- **When** he pastes that value into a Prompt's text and saves
- **Then** the save is refused with an error that does not echo the value; no commit is made.

#### AC-CRED-15 Credential status fields
*Trace:* FR-040, FR-134 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** fixtures resolved by ESO
- **When** any user gets a Credential
- **Then** the status shows resolved/error and the last refresh time, and the usual GitOps
  status (AC-GITOPS-03).

#### AC-CRED-16 Reveal of a pre-existing entry follows the permission rules
*Trace:* FR-016, FR-046, UC-12 (f), UI-12, inputs §13.8, §5 matrix (Credential view secret value) · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-10.*
- **Given** `at-cred-ref` (source existing, adminEdit set) and `at-cred-ref-dev` (source existing,
  adminEdit unset, created by `alice`), each pointing at a harness-created entry
- **When** `alice` and `bob` request Reveal on both
- **Then** `alice` sees both current provider values; `bob` sees the value of `at-cred-ref-dev`
  and receives 403 `credentialValue` for `at-cred-ref`; list/get never contain values; each
  successful reveal is audited without the value; after the reveal no permanent plaintext copy of
  the value remains in the console namespaces (proposed, `06` §3.1.1, DM-Q-16 — this clause is
  MVP-should).

#### AC-CRED-17 Write and rotate a pre-existing entry through ESO PushSecret
*Trace:* FR-044, FR-046, UC-14 (1a), Q-29, inputs §13.8 · *Priority:* MVP-must · *Verify:* automated e2e + inspection
*New 2026-12-10.*
- **Given** `at-cred-ref` bound to a Connection used by `at-beta`, whose probe records the
  original value at `echo-origin`
- **When** `alice` rotates `at-cred-ref` to a new canary in the console
- **Then** the provider entry holds the new value (read by the harness directly from the store);
  the write is performed through an ESO `PushSecret` targeting that entry (cluster inspection) and
  the console holds no provider credentials of its own for direct writes (inspection); within
  `T_rotate` the probe records the new value; any git change carries no value; an audit entry
  "credential rotated" exists; other properties of the entry, if any, are unchanged.

#### AC-CRED-18 Force refresh for values rotated in the provider
*Trace:* UC-14 (1a), Q-29 · *Priority:* MVP-should · *Verify:* automated e2e
*New 2026-12-10.*
- **Given** `at-cred-ref`
- **When** the harness changes the entry directly in the provider and `alice` clicks "Force
  refresh"
- **Then** ESO refreshes, the status last-refreshed time updates, and within `T_rotate` the probe
  records the provider-side value.

#### AC-CRED-19 Deleting a Credential never deletes a pre-existing entry
*Trace:* FR-045, Q-8, Q-29, `05` DM-INV-24 · *Priority:* MVP-should · *Verify:* automated e2e
*New 2026-12-10.*
- **Given** unreferenced `at-cred-ref` (source existing)
- **When** `alice` deletes it
- **Then** one commit removes the Credential ConfigMap; the provider entry still exists with its
  last value; the console's materialisations of it (ExternalSecrets/Secrets in console and
  runtime namespaces) are removed after sync.

#### AC-CRED-20 Overwriting an existing provider entry needs explicit confirmation
*Trace:* UI-20, FR-046, UC-2 (step 2), Q-29 · *Priority:* MVP-should · *Verify:* automated e2e
*New 2026-12-10 r2 (UI-20 was not yet covered).*
- **Given** `alice` creates Credential `at-cred-ow` with value source **existing**, naming a
  harness-created entry
- **When** she enters a value without ticking "Overwrite the existing entry in the secret
  provider", sends the same via the API, and then ticks the checkbox and saves
- **Then** by default the form writes no value; without the checkbox the API rejects the request
  with `409 existingEntryOverwriteRequired` and the provider entry is unchanged; with the checkbox
  a warning that other consumers of the entry are affected is shown and the value is written
  through ESO `PushSecret`; a Credential pinned to a version shows its value field read-only.

#### AC-CRED-21 Console-generated values for webhook secrets and bearer tokens on the Credential form
*Trace:* FR-043, FR-040, UC-2 (steps 2, 4), UI-12 · *Priority:* MVP-should · *Verify:* automated e2e
*New 2026-12-10 r6 (replaces the generation part of AC-CRED-06; generation moved to the Credential
form, `00` §18.7; FR-043 "MAY", entropy proposed).*
- **Given** `alice` opens Credentials → New
- **When** she creates `at-gen-hook` (type `webhook-shared-secret`) and `at-gen-tok` (type
  `bearer-token`) choosing "Generate", and opens the form for type `api-key`
- **Then** "Generate" is offered only for `webhook-shared-secret` and `bearer-token`; each save
  makes one commit with the reference only; each generated value is shown once after save (later
  only via Reveal, FR-016) and has ≥ 256 bits of entropy by encoding length; the two values
  differ; no value appears in git (canary scan after registering them).

#### AC-CRED-22 Other forms only select existing Credentials (no inline creation)
*Trace:* FR-047, FR-043, FR-173, UC-3, UC-4, UC-5, UC-19, UI-12, UI-19, UI-21 · *Priority:* MVP-must · *Verify:* automated e2e + inspection
*New 2026-12-10 r6 (`00` §18.7).*
- **Given** `alice` opens the create and edit forms of Model, Connection (rule Credential
  binding), GitRepository and Endpoint (types `webhook`, `bearer-token`), and the console's OpenAPI
  document
- **When** she inspects each Credential field and sends API creates of an Endpoint and of a Model
  carrying an inline Credential (a nested Credential object, a `value` member or a `generate: true`
  member instead of a Credential name)
- **Then** each Credential field is a picker of existing Credentials only (for `webhook` /
  `bearer-token` Endpoints: of type `webhook-shared-secret` / `bearer-token`), with no "Create",
  "New" or "Generate" control; the schemas accept only a Credential reference by name; each inline
  request is rejected with 400 and no commit, and no Credential and no secret/ESO entry is
  created; the number of Credentials is unchanged.

### 5.5 Model CRUD (AC-MODEL)

#### AC-MODEL-01 Admin creates a Model
*Trace:* UC-3, FR-050, FR-051, FR-056, FR-047, UI-19 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r3 (effort `default`); r6 (model selected from the Helm model list).*
- **Given** `alice`, the fixture model list (§4.1) and the existing Credential `anthropic-inference`
- **When** she creates Model `fable`: selects model `anthropic` `claude-fable-5-2` from the model
  selector, effort `default`, endpoint, token limit 8192, selects Credential `anthropic-inference`,
  and ticks Admin connect
- **Then** one commit adds it with the selected provider and model id; it becomes `Ready`; it
  appears in every user's Model picker, greyed out for users (AC-PERM-10).

#### AC-MODEL-02 Model field validation
*Trace:* FR-050, FR-056, FR-030, FR-035, UC-3 (2a, 4b), Q-1 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r3 (effort values); r6 (effort must be one of the selected model's choices;
model must be in the Helm model list).*
- **Given** `alice` and the fixture model list (§4.1)
- **When** she submits (API, bypassing the UI) Models with: a 23-character name; model `anthropic`
  `stub-1` with effort `low` (the model lists no effort choices); model `openai` `stub-o1` with
  effort `extreme` (not among its choices); model `openai` `stub-o2` with effort `high`; no effort;
  a model id not in the list (`openai` `gpt-unknown`); a listed model id under the wrong provider
  (`openai` `claude-haiku-5-5`); token limit `0`, `-1`, `1.5`; no Credential; a non-existent
  Credential; an invalid inference endpoint URL
- **Then** each is rejected with a field-specific error (the name error explains the
  `<worker-name>-<model-name>` 63-character constraint; the effort error names the selected
  model's allowed choices); nothing is committed; model `openai` `stub-o1` with effort `low` is
  accepted.

#### AC-MODEL-03 Runtime Agent name collisions are caught for new Models
*Trace:* FR-072, Q-1 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** Model `c` and Worker `at-a-b` using `c` (Runtime Agent `at-a-b-c`), and Worker `at-a`
  without Models
- **When** `alice` creates Model `b-c` and then `bob` adds it to `at-a`
- **Then** creating `b-c` succeeds (a new Model has no associations, so no Runtime Agent name
  exists yet — FR-072), and the Worker save is rejected naming the duplicate Runtime Agent
  name `at-a-b-c`; no commit for the rejected save.

#### AC-MODEL-04 Editing a Model redeploys its Runtime Agents
*Trace:* FR-052, FR-022 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `stub-a` (token limit 1024) used by `at-alpha` and `at-beta`
- **When** `alice` changes its token limit to 900
- **Then** one commit is made; within `T_sync` + `T_ready`, `stub-llm` records `max_tokens: 900`
  from both `at-alpha-stub-a` and `at-beta-stub-a`.

#### AC-MODEL-05 Reasoning level is applied or reported as not applied
Withdrawn (2026-12-10: reasoning must be applied as adaptive thinking + `output_config.effort`,
inputs §13.3 / FR-054; "stored but not applied" is no longer acceptable. Replaced by AC-MODEL-10
and AC-MODEL-11, themselves withdrawn r3; effort is `default` only, covered by AC-MODEL-13/14.)

#### AC-MODEL-06 The inference Credential is never exposed to the Runtime Agent
*Trace:* FR-053, FR-094, NFR-003 · *Priority:* MVP-must · *Verify:* automated e2e + inspection
- **Given** `at-beta-stub-a` is Ready and `stub-llm` authenticates requests with the
  `stub-inference` canary (injected by the kagent runtime from the ModelConfig, `06` §3.2)
- **When** the harness (a) inspects the Runtime Agent pod spec, environment, mounted volumes and
  in-pod files (`kubectl exec … env; grep -r` over mounted paths) for the canary, and (b) scans
  all requests recorded by `stub-llm` (messages and tool results)
- **Then** the canary is found only in the `x-api-key`/authorization header received by
  `stub-llm` and nowhere else.

#### AC-MODEL-07 Inference egress is implicit
*Trace:* FR-053, FR-091 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** Worker `at-nocon` with Model `stub-a` and no Connections
- **When** it is invoked with `#script:answer ok`
- **Then** the invocation succeeds.

#### AC-MODEL-08 Real Anthropic Models work
*Trace:* FR-050, FR-051, FR-054, inputs §10 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r3/r4 (free-form names, effort `default`).*
- **Given** `at-real` with `haiku` and `sonnet`, and a Worker created by `alice` with `fable`,
  each subscribed to `ep-bearer`
- **When** each Runtime Agent is called with "Reply with the word PONG"
- **Then** each returns a non-empty answer containing `PONG`; the trace shows the configured model
  id.

#### AC-MODEL-09 Unreachable endpoint is saved with a warning
*Trace:* UC-3 (4a) · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** `alice`
- **When** she saves a Model whose endpoint does not resolve
- **Then** the Model is saved and its status shows a connectivity warning.

#### AC-MODEL-10 (withdrawn)
Withdrawn (2026-12-10 r3: effort values other than `default` are not offered until the kagent
harness supports them upstream, inputs §15.4; FR-054. Replaced by AC-MODEL-14.)

#### AC-MODEL-11 (withdrawn)
Withdrawn (2026-12-10 r3: there is no Helm reasoning switch and no corresponding Model status
condition, inputs §15.4; FR-055 withdrawn.)

#### AC-MODEL-12 (withdrawn)
Withdrawn (2026-12-10 r3: no thinking is requested, so there is no thinking-with-tool-use loop to
accept; tool use on the harness is covered by AC-GITREPO-13 and AC-EGRESS-01.)

#### AC-MODEL-13 Model selector and per-model effort dropdown
*Trace:* UI-19, FR-050, FR-056, UC-3 (step 2, 2c), Q-42 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r3 (dropdown); r6 (model list from the Helm values; dropdown populated per
selected model, `00` §18.1).*
- **Given** the fixture model list (§4.1); `alice` opens Models → New and the edit forms of `stub-a`
  and `oai-high`
- **When** she opens the model selector; selects `anthropic` `stub-1`, then `openai` `stub-o1`,
  then `openai` `stub-o2`, opening the effort dropdown each time; and on `oai-high` (effort `high`)
  switches the model to `openai` `stub-o2`
- **Then** the model selector lists exactly the models of the Helm model list (provider and model
  id), nothing else and no free-text entry; for `stub-1` and `stub-o2` the effort dropdown offers
  exactly `default`, with a hint that the provider default applies; for `stub-o1` it offers
  `default` followed by exactly the configured choices `none`, `minimal`, `low`, `medium`, `high`,
  `xhigh`; `default` is pre-selected on create; the edit form of `oai-high` shows `high` selected;
  no "reasoning disabled by the platform" notice and no reasoning status condition is shown.
  MVP-should clause (UC-3 2c, Q-42, proposed): switching `oai-high` to `stub-o2` resets the effort
  to `default` with a visible notice.

#### AC-MODEL-14 Effort `default` sends no effort field
*Trace:* FR-050, FR-054, FR-052, UC-3, Q-37, inputs §18.1 · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-10 r3 (replaces AC-MODEL-10/11); revised r6 (also for an OpenAI-provider model).*
- **Given** Ready Runtime Agents `at-alpha-stub-a` and `at-alpha-stub-b` (Anthropic provider,
  effort `default`) and `at-oai-oai-default`, `at-oai-oai-plain` (OpenAI provider, effort
  `default`; `stub-llm` in OpenAI mode)
- **When** each is called with `#script:answer ok`, with `#script:http GET echo-a-items /items/1`
  (multi-turn tool loop; the stub Runtime Agents of `at-alpha` only) and with `#script:stream 5 100`
  (`SendStreamingMessage`); then `alice` changes `stub-a`'s token limit to 900 and the calls are
  repeated after `T_sync` + `T_ready`
- **Then** no raw request body recorded by `stub-llm` contains a `thinking` member or an
  `output_config.effort` member (Anthropic mode; any other `output_config` member the runtime
  sends, e.g. `format`, is allowed) or a `reasoning_effort` / `reasoning.effort` member (OpenAI
  mode); all calls succeed; the Runtime Agent ids and Endpoint URLs are unchanged by the edit (the
  effort is not part of the id, FR-052).

#### AC-MODEL-15 Model names are free-form and never generated
*Trace:* FR-050, FR-051, FR-030, UC-3, Q-19, inputs §16.1 · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-10 r4.*
- **Given** `alice` opens Models → New
- **When** she creates Models named `alpha`, `x1` and a 22-character valid name, each with model
  `anthropic` `stub-1` and effort `default`, and then a Model named `opus` with model
  `anthropic` `claude-haiku-5-5`
- **Then** every name is accepted exactly as entered (only the rules of FR-030 apply; no name has
  to describe provider, model id or effort); the form has no "generate name" control and does not
  pre-fill or alter the name from the model id or effort; the API stores the names unchanged.

#### AC-MODEL-16 A non-default effort choice reaches the outbound inference request
*Trace:* FR-054, FR-050, FR-056, FR-052, UC-3, inputs §18.1 · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-10 r6.*
- **Given** Ready Runtime Agent `at-oai-oai-high` (Model `oai-high`: OpenAI provider, model
  `stub-o1`, effort `high`; `stub-llm` in OpenAI mode)
- **When** it is called with `#script:answer ok` and with `#script:stream 5 100`; then `alice`
  changes `oai-high`'s effort to `low` and the calls are repeated after `T_sync` + `T_ready`; then
  she changes it to `default` and repeats them again
- **Then** every inference request recorded by `stub-llm` for the first calls carries
  `reasoning_effort: "high"` (Chat Completions; `reasoning.effort` if the runtime uses the
  Responses API), after the first edit `"low"`, after the second edit no effort member at all; the
  console itself never appears as a sender of inference requests; the Runtime Agent id
  `at-oai-oai-high` and its Endpoint URLs stay unchanged by both edits; each edit is one commit.

#### AC-MODEL-17 Model or effort removed from the Helm model list
*Trace:* FR-056, UC-3 (4b), Q-42 · *Priority:* MVP-should · *Verify:* automated e2e
*New 2026-12-10 r6 (behaviour proposed, Q-42).*
- **Given** Ready Models `oai-high` (effort `high`) and `oai-plain` (model `stub-o2`) used by
  `at-oai`
- **When** the operator switches to install variant M by `helm upgrade` (no `stub-o2`, no effort
  `high` for `stub-o1`); then `alice` opens `oai-high` and saves it unchanged; then she sets its
  effort to `medium` and saves
- **Then** after the upgrade both Models show status `Error` with a reason naming the missing model
  or effort, while their Runtime Agents keep serving calls with their last configuration; the
  unchanged save is rejected with the FR-056 validation error and no commit; the save with
  `medium` succeeds and the Model returns to `Ready`.

#### AC-MODEL-18 Inference calls are not routed through agentgateway
*Trace:* FR-053, FR-091, NFR-003, inputs §18.2 · *Priority:* MVP-must · *Verify:* automated e2e + inspection
*New 2026-12-10 r6 (the per-Model agentgateway LLM route is withdrawn, also as a future option;
no active AC asserts such a route).*
- **Given** Ready Runtime Agents `at-beta-stub-a` (Anthropic mode) and `at-oai-oai-high` (OpenAI
  mode)
- **When** each is called with `#script:answer ok`; the harness queries agentgateway's access logs
  and Tempo for the calls, lists the routing objects of the agentgateway instances, and compares
  `stub-llm`'s recorded source addresses with the Runtime Agent pods
- **Then** `stub-llm` recorded each inference request with a Runtime Agent pod as source and with
  the API key injected by the runtime from the Model's runtime configuration; agentgateway logged
  no inference request (only the inbound A2A call and, if any, egress probes); the trace shows the
  model call as a span of the Runtime Agent with no agentgateway span in between; no agentgateway
  route, backend or policy refers to a Model or to the `stub-llm` endpoint.

### 5.6 Prompt CRUD and chaining (AC-PROMPT)

#### AC-PROMPT-01 User creates a Prompt
*Trace:* UC-6, FR-060 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `bob`
- **When** he creates Prompt `at-p1` with name, description and text
- **Then** the permission checkboxes are shown unticked and greyed out; one commit naming
  `sub-bob` is made; `at-p1` appears in every user's Prompt picker.

#### AC-PROMPT-02 Prompt size limit 64 KiB
*Trace:* FR-060, UC-6 (1a), inputs §18.8 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r6 (promoted: the limit is decided, `00` §18.8).*
- **Given** `bob`
- **When** he saves (UI and API) Prompts of exactly 65 536 bytes and of 65 537 bytes (UTF-8, incl.
  one text whose 65 537th byte falls inside a multi-byte character), and updates `p-base` to
  65 537 bytes
- **Then** the 65 536-byte Prompt is accepted; every text over 65 536 bytes is rejected with a size
  error naming the 64 KiB limit and not committed; `p-base` is unchanged.

#### AC-PROMPT-03 Duplicate Prompt name
*Trace:* UC-6 (3a), FR-030 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `p-base` exists
- **When** `bob` creates another Prompt named `p-base`
- **Then** an error is returned; no commit.

#### AC-PROMPT-04 Editing a shared Prompt updates all referencing Runtime Agents
*Trace:* UC-17, FR-066 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `p-style` is used by `at-alpha` (2 Runtime Agents) and Worker `at-gamma` (1 Runtime
  Agent)
- **When** `bob` opens `p-style` and changes its text to `STYLE-V2`
- **Then** the form shows "Used by 2 Workers (3 Runtime Agents)" before saving; after saving, the
  affected Workers' status passes `Syncing` and returns to `Ready`; within `T_sync` + `T_ready` the
  effective system prompt of all 3 Runtime Agents contains `STYLE-V2` and not the old text.

#### AC-PROMPT-05 Chain rendering order
*Trace:* FR-062, FR-063, UC-7 (step 2) · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r6 (separator clause promoted).*
- **Given** `at-alpha` with chain `[p-base, inline "INLINE-1", p-style]` and no GitRepositories
- **When** `at-alpha-stub-a` is invoked with `#script:echo-system`
- **Then** the effective system prompt contains the three texts in exactly that order and nothing
  else from the chain, joined by `"\n\n"` (separator accepted, A-26).

#### AC-PROMPT-06 Reordering the chain
*Trace:* FR-062, UI-7 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-alpha` as above
- **When** `bob` drags `p-style` to the first position and saves
- **Then** the preview reflects the new order immediately; one commit is made; after sync the
  effective system prompt order is `p-style`, `p-base`, `INLINE-1` for both Runtime Agents.

#### AC-PROMPT-07 Rendered preview
*Trace:* FR-065, UI-7 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-alpha` and `at-locked` (read-only for `bob`)
- **When** `bob` opens each Worker form
- **Then** a rendered preview is shown in both cases; each segment is annotated with its source
  (Prompt name, inline, or system-generated); the total character count is shown (estimated token
  count: MVP-should); the preview text equals the effective system prompt observed at `stub-llm`.

#### AC-PROMPT-08 Duplicate Prompt in a chain
*Trace:* FR-064, UI-8 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** a Worker form
- **When** `bob` adds `p-base` twice
- **Then** a duplicate warning is shown; save is allowed; the text occurs twice in the effective
  system prompt.

#### AC-PROMPT-09 Rendered prompt size limit
*Trace:* FR-067, Q-9 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r6 (promoted: 256 KiB accepted, A-26).*
- **Given** five 60 KiB Prompts
- **When** `bob` chains all five in one Worker (> 256 KiB rendered)
- **Then** save is blocked with a size error.

#### AC-PROMPT-10 Prompt text is never interpreted as a template
*Trace:* FR-061, FR-063 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `p-template-literal` and an inline segment `{{ .AgentTemplateName }}`
- **When** both are chained into Worker `at-literal` and it is invoked with `#script:echo-system`
- **Then** the Worker becomes `Ready` and the effective system prompt contains both texts byte for
  byte (no substitution, no include, no error).

#### AC-PROMPT-11 Prompts cannot reference Prompts
*Trace:* FR-061, Q-9 · *Priority:* MVP-must · *Verify:* inspection + automated e2e
*Revised 2026-12-10 r6 (promoted: no nested Prompts accepted, A-26).*
- **Given** the Prompt API schema and form
- **When** they are reviewed and an API request with an extra "reference"-like field is sent
- **Then** there is no field to reference another Prompt; the request is rejected or the field
  ignored without effect.

### 5.7 Worker CRUD and fan-out (AC-WORKER)

#### AC-WORKER-01 Create a Worker and fan out to Runtime Agents
*Trace:* UC-7, FR-070, FR-071, FR-075, UI-7, UI-9, inputs §4, inputs §16.2 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r2/r4 (Endpoint subscription; no mode).*
- **Given** `bob` opens Workers → New
- **When** he enters name `at-fan`, chain `[p-base]`, Models `stub-a`, `stub-b`, `haiku`,
  Connection `echo-a-items`, GitRepository `gh-test-ro`, Endpoint subscription `ep-bearer`, and
  saves
- **Then** before saving the form lists `at-fan-stub-a`, `at-fan-stub-b`, `at-fan-haiku`;
  exactly one commit is made; within `T_sync` + `T_ready` the Worker status shows one row per
  Runtime Agent, each `Ready` and with its Endpoint URLs (AC-INVOKE-13); the cluster contains
  exactly three runtime agent objects with those names and no other runtime agent derived from
  `at-fan`; each answers an agent call using its own Model (`stub-llm` records requests from the
  two stub Runtime Agents with their own `max_tokens`).

#### AC-WORKER-02 Worker name validation
*Trace:* FR-030, inputs §4, UI-7 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `bob`
- **When** he tries names `a`, `w1`, `my-worker-2`, a 40-character valid name (accepted), and
  `My-Worker`, `my_worker`, `-w`, `w-`, `wörker`, `a.b`, `a b`, empty, a 41-character name
  (rejected)
- **Then** accepted names save; rejected names show live validation in the UI and are rejected by
  the API (4xx, no commit) even when the UI is bypassed.

#### AC-WORKER-03 Worker names are unique
*Trace:* FR-030 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-alpha` exists
- **When** `carol` creates another Worker named `at-alpha`
- **Then** it is rejected; no commit.

#### AC-WORKER-04 Names are immutable
*Trace:* FR-032, Q-1 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r6 (promoted: Q-1 accepted, A-22).*
- **Given** `at-alpha`
- **When** `bob` opens it for edit and sends an API update with a changed name
- **Then** the name field is read-only; the API rejects the change.

#### AC-WORKER-05 Runtime Agent name collision
*Trace:* FR-072, UC-7 (5a), Q-1 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** Models `c` and `b-c` and Worker `at-a-b` with Model `c` (Runtime Agent `at-a-b-c`)
- **When** `bob` saves Worker `at-a` with Model `b-c`
- **Then** the save is rejected naming `at-a-b-c`; no commit.

#### AC-WORKER-06 Zero Models: warning, save, no Runtime Agents
*Trace:* UC-8, UC-18 (1a), FR-073, UI-8, UI-17, inputs §4 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 (no invocation panel; Endpoint URLs instead); r2 (subscription kept, 404).*
- **Given** `bob` fills a new Worker `at-zero` with a subscription to `ep-open` and no Models
- **When** he clicks Save
- **Then** the warning "No Models selected — this Worker will have no runnable agents." is shown
  with Save anyway / Cancel; Cancel returns to the form with no commit; Save anyway commits; the
  Worker has zero Runtime Agents (none in the cluster) and keeps its `ep-open` subscription; the
  Worker page shows no Endpoint URLs and repeats the explanation; an agent call to
  `<internal base URL>/ep-open/at-zero-stub-a` returns 404 at the Inbound Auth Proxy.

#### AC-WORKER-07 Adding a Model
*Trace:* FR-074, inputs §4 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-beta` with `stub-a`
- **When** `bob` adds `stub-b`
- **Then** one commit; Runtime Agent `at-beta-stub-b` appears and becomes `Ready`; `at-beta-stub-a`
  remains `Ready` throughout and is not recreated.

#### AC-WORKER-08 Removing a Model
*Trace:* FR-074, UC-8 (postcondition) · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-beta` with `stub-a` and `stub-b`
- **When** `bob` removes `stub-b`
- **Then** one commit; after sync `at-beta-stub-b` no longer exists in the cluster or the Worker
  status, its Endpoint URLs are no longer shown, and agent calls to its former Endpoint URLs on
  `ep-open` and `ep-bearer` return 404 at the Inbound Auth Proxy.

#### AC-WORKER-09 Removing all Models
*Trace:* UC-8, FR-073, FR-074 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-beta` with one Model
- **When** `bob` removes it and confirms the warning
- **Then** its Runtime Agent is removed after sync and AC-WORKER-06's zero-Model behaviour holds.

#### AC-WORKER-10 Other edits update all Runtime Agents in one commit
*Trace:* FR-074, FR-022, FR-177 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r2/r4 (subscriptions instead of the withdrawn mode setting).*
- **Given** `at-alpha` with two Runtime Agents
- **When** `bob` changes the chain, a Connection and the Endpoint subscriptions (adds `ep-open`)
  in one save
- **Then** exactly one commit; both Runtime Agents reflect all changes after sync (effective
  system prompt, egress probe, and agent calls succeed at their new Endpoint URLs on `ep-open`).

#### AC-WORKER-11 Connections, GitRepositories and Endpoints in the Worker form
*Trace:* UI-7, FR-070, FR-105, FR-111, FR-177, FR-186 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r2 (Connections outbound only; no access modes; Endpoint picker).*
- **Given** `bob` edits `at-hook`
- **When** he opens the Connections, GitRepositories and Endpoints pickers
- **Then** the Connections picker offers outbound Connections only, with no inbound option; the
  GitRepositories picker is separate and shows remote URLs; the Endpoints picker lists every
  Endpoint with its type, the invocation modes the type serves (`open`, `bearer-token`: async,
  sync, sync-streaming; `webhook`: async only) and its enabled sides, marks `ep-off` as disabled
  and greys out `ep-locked` (adminConnect).

#### AC-WORKER-12 Stale update is rejected
*Trace:* FR-034, UI-14, Q-16 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r6 (promoted: Q-16 accepted, A-28).*
- **Given** `bob` and `carol` load `at-alpha`
- **When** `bob` saves a change, then `carol` saves a different change
- **Then** `carol` receives 409 and the UI offers reload/diff; only `bob`'s commit exists.

#### AC-WORKER-13 Referential validation
*Trace:* FR-035, UC-7 (7b) · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `bob` has a Worker form open with `at-p-tmp` selected
- **When** `carol` deletes `at-p-tmp` (unreferenced at that time) and `bob` saves; and an API
  request references a non-existent Model
- **Then** both saves are rejected naming the missing object; no commit.

#### AC-WORKER-14 Degraded status
*Trace:* FR-075, FR-134 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** Worker `at-deg` with `stub-a` and Model `at-badmodel` whose Credential is unresolved
- **When** sync completes
- **Then** the Worker status is `Degraded`, with `at-deg-stub-a` `Ready` and `at-deg-at-badmodel`
  `Error` with a reason.

#### AC-WORKER-15 Single harness from the Helm values
*Trace:* FR-070, FR-071, FR-077, FR-103, FR-141, UI-7, inputs §14.5, inputs §15.5 · *Priority:* MVP-must · *Verify:* automated e2e + inspection
*Revised 2026-12-10 r2/r3 (one harness for all Workers, own image).*
- **Given** `bob` creates Worker `at-harness` (Models `stub-a`, `haiku`)
- **When** it is saved and synced, and `bob` and `alice` open it
- **Then** the Worker page shows the platform harness read-only for both (no control to change
  it); the API schema of Worker has no harness field; the generated runtime agent objects of both
  Runtime Agents, and of every other Runtime Agent in the cluster, use the kagent harness with the
  digest-pinned image configured in the Helm values (§2.4) (cluster inspection); both answer agent
  calls.

#### AC-WORKER-16 (withdrawn)
Withdrawn (2026-12-10 r2: one harness for all Workers, set in the Helm values; no per-Worker
selection in the MVP, inputs §14.5, FR-077, Q-32. The single-harness behaviour is AC-WORKER-15.)

#### AC-WORKER-17 Default-AgentTemplate MCP tools and Skills appear in generated objects, not editable in the console
*Trace:* FR-070, FR-079, §1.4, inputs §13.2 · *Priority:* MVP-must · *Verify:* automated e2e + inspection
*New 2026-12-10.*
- **Given** the fixture default AgentTemplate presets (`stub-mcp` tool `adc_probe_tool`, Skill
  `adc-test-skill`) and Worker `at-harness`
- **When** the harness inspects the generated runtime template objects of each Runtime Agent; calls
  `at-harness-stub-a` with `#script:echo-tools`; reviews the console's OpenAPI document and the
  Worker form; and `bob` and `alice` each send a Worker update containing an extra field that
  adds or removes an MCP tool or Skill
- **Then** each generated runtime template contains the preset MCP tool and Skill entries exactly
  as configured in the Helm values; `stub-llm` records `adc_probe_tool` among the offered tools;
  the console API schema has no field for MCP tools or Skills and the UI offers no control to add,
  remove or edit them; both update requests are rejected with 400 (unknown field) and no commit,
  for admin and user alike.

#### AC-WORKER-18 Default-AgentTemplate presets are shown read-only
*Trace:* FR-079, UI-7 · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-10; revised r6 (promoted: read-only panel accepted, A-16).*
- **Given** Worker `at-harness`
- **When** `bob` and `alice` open its page
- **Then** both see the preset MCP tool and Skill listed read-only (no edit/remove controls), with
  a note that they are configured by the platform.

#### AC-WORKER-19 Changing the default-AgentTemplate presets needs no console change
*Trace:* FR-079, FR-142, NFR-011 · *Priority:* MVP-should · *Verify:* automated e2e
*New 2026-12-10.*
- **Given** the fixture install and Ready Workers `at-harness`, `at-beta`
- **When** the operator removes Skill `adc-test-skill` from the presets by `helm upgrade`
- **Then** within `T_sync` + `T_ready` the generated runtime templates of all Runtime Agents no
  longer contain the Skill, the Runtime Agents return to `Ready`, and no GitOps commit is
  produced.

#### AC-WORKER-20 The Worker has no invocation-mode setting
*Trace:* FR-070, FR-186, UC-7, UI-7, Q-40, inputs §16.3 · *Priority:* MVP-must · *Verify:* automated e2e + inspection
*New 2026-12-10 r4.*
- **Given** `bob` opens Workers → New and the edit form of `at-beta`; the console's OpenAPI
  document
- **When** he reviews the form, and sends a Worker update containing an extra field `mode: sync`
- **Then** the form and the API schema have no invocation-mode field; the update is rejected with
  400 (unknown field) and no commit; the same Runtime Agent `at-beta-stub-a` serves async, sync
  and sync-streaming calls on `ep-bearer` as chosen per request (AC-INVOKE-15…17).

#### AC-WORKER-21 One Runtime Agent per Model in the list
*Trace:* FR-071, FR-070, UC-7 (step 5), UI-7, inputs §16.2 · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-10 r4.*
- **Given** Models `alpha` and `beta`
- **When** `bob` creates Worker `review` with Models `alpha` and `beta`
- **Then** before saving the form lists exactly the Runtime Agent ids `review-alpha` and
  `review-beta`; after sync the cluster contains exactly those two runtime agent objects for
  `review`; the Worker status has one row for each; no other id (e.g., one containing a model id
  or an effort) is derived.

### 5.8 Connection and egress (AC-EGRESS)

All probes use Runtime Agents backed by `stub-*` Models (§2.3), driven by agent calls of the test
harness; the HTTP request is made with `curl` through the agent's shell tool (FR-103). `echo-origin`
is cleared before each AC.

#### AC-EGRESS-01 Allowed path and method succeed with an injected credential
*Trace:* FR-090, FR-092, FR-094, NFR-003, inputs §1 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-beta` (Connection `echo-a-items`)
- **When** `at-beta-stub-a` probes `GET /items/42` and `POST /items` (Connection `echo-a-items`)
- **Then** both are allowed; `echo-origin` records each with `Authorization: Bearer <echo-a-token
  canary>`; the tool result and answer received by `stub-llm` contain no canary.

#### AC-EGRESS-02 Disallowed path is denied and logged
*Trace:* FR-091, FR-092, FR-153 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-beta`
- **When** it probes `GET /secret/1` and `GET /itemsX` on `echo-a.test`
- **Then** both are denied (no record at `echo-origin`); Loki has a deny log entry with Worker,
  Runtime Agent, origin and path; the egress-denied metric for `at-beta` increases by 2.

#### AC-EGRESS-03 Disallowed method is denied
*Trace:* FR-092 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-beta` (`echo-a-items` allows `GET /items/**` and `POST /items` only)
- **When** it probes `DELETE /items/42`, `PUT /items/42` and `POST /items/42`
- **Then** all three are denied.

#### AC-EGRESS-04 Disallowed origin is denied
*Trace:* FR-091, NFR-003 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-beta`
- **When** it attempts `GET https://echo-c.test/items/1` (no Connection), a public origin
  (`https://example.com/`), and the Anthropic API origin with a non-inference path
- **Then** all are denied; `echo-origin` records nothing for `echo-c.test`.

#### AC-EGRESS-05 The egress path cannot be bypassed
*Trace:* FR-091, NFR-003 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-beta`
- **When** the stub script makes the Runtime Agent call `echo-a.test` directly (real hostname and
  its IP address, bypassing the agent-visible Connection address) for an otherwise allowed path
- **Then** the request is denied or reaches `echo-origin` only via the egress path with the
  injected credential and egress log entry; there is no unlogged direct request.

#### AC-EGRESS-06 Two Connections to one origin with different credentials per path
*Trace:* FR-093, FR-094, inputs §1 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-alpha` with `echo-a-items` (`/items/**` → `echo-a-token`) and `echo-a-admin`
  (`/admin/**` → `echo-b-token`), both on `https://echo-a.test`
- **When** `at-alpha-stub-a` probes `GET /items/1` and `GET /admin/x`
- **Then** both are allowed; the `/items/1` record carries only `echo-a-token`, the `/admin/x`
  record carries only `echo-b-token`; no record carries both or the wrong one.

#### AC-EGRESS-07 A Worker without the Connection is denied
*Trace:* FR-091, FR-106, G-5 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-alpha` has `echo-a-admin`; `at-beta` has only `echo-a-items`; `at-nocon` has none
- **When** `at-beta-stub-a` probes `GET /admin/x` (using the same agent-visible address that
  `at-alpha` uses) and `at-nocon-stub-a` probes `GET /items/1`
- **Then** both are denied.

#### AC-EGRESS-08 The agent never sees Connection secrets
*Trace:* FR-094, NFR-001, NFR-003, G-4 · *Priority:* MVP-must · *Verify:* automated e2e + inspection
- **Given** AC-EGRESS-01…07 have run
- **When** the harness (a) canary-scans every request recorded by `stub-llm`, (b) inspects the
  Runtime Agent pods of `at-alpha` and `at-beta` (spec, env, mounted volumes, in-pod files), and
  (c) makes the agent send its own `Authorization: Bearer fake` on an allowed probe
- **Then** (a) and (b) are clean; in (c) `echo-origin` records the injected credential, not
  `fake`.

#### AC-EGRESS-09 Most specific rule wins
*Trace:* FR-092, Q-22 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** Connection `at-echo-spec` with `GET /items/**` → `echo-a-token` and
  `GET /items/special/**` → `echo-c-token`
- **When** a Worker using it probes `GET /items/special/1` and `GET /items/1`
- **Then** the records carry `echo-c-token` and `echo-a-token` respectively.

#### AC-EGRESS-10 Ambiguous overlap across a Worker's Connections is rejected
*Trace:* FR-093 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r6 (promoted: rejection accepted, A-17).*
- **Given** `echo-a-items` and `echo-a-overlap` overlap on `GET /items/special/**` with different
  Credentials
- **When** `bob` saves a Worker selecting both
- **Then** the save is rejected naming both Connections and the overlapping rule.

#### AC-EGRESS-11 Malformed or ambiguous rules within a Connection
*Trace:* UC-4 (2a), FR-090 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `alice` edits a Connection
- **When** she saves (a) a path rule `items/**` without leading slash or an invalid glob, (b) an
  invalid method `FETCH`, (c) an origin with a path, (d) two identical path/method rules bound to
  different Credentials
- **Then** each save is rejected with an error naming the rule(s); no commit.

#### AC-EGRESS-12 A Connection must have an effect
*Trace:* UC-4 (2b) · *Priority:* MVP-should · *Verify:* automated e2e
*Revised 2026-12-10 r2 (outbound only).*
- **Given** `alice`
- **When** she saves a Connection with no egress rules
- **Then** it is rejected with "Connection has no effect".

#### AC-EGRESS-13 Connection changes propagate to running Runtime Agents
*Trace:* FR-101 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-beta`'s probe `DELETE /items/42` is denied
- **When** `alice` adds `DELETE /items/**` to `echo-a-items` (without touching `at-beta`)
- **Then** within `T_sync` + `T_ready` the probe is allowed; after she removes the rule again it is
  denied again.

#### AC-EGRESS-14 Removing a Connection from a Worker revokes access
*Trace:* FR-091, FR-074 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-alpha` can reach `/admin/x`
- **When** `bob` removes `echo-a-admin` from `at-alpha`
- **Then** after sync the probe is denied for both Runtime Agents of `at-alpha`.

#### AC-EGRESS-15 Credential injection methods
*Trace:* FR-090 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** Connections binding a Credential as `Authorization: Bearer`, as a custom header
  `X-Api-Key`, and as basic auth
- **When** each is probed
- **Then** `echo-origin` receives the correctly formatted header for each.

#### AC-EGRESS-16 A Connection is outbound only
*Trace:* FR-105, FR-090, UC-4, inputs §14.1 · *Priority:* MVP-must · *Verify:* automated e2e + inspection
*New 2026-12-10 r2 (former webhook-on-Connection behaviour re-homed to AC-ENDPOINT).*
- **Given** `alice` opens Connections → New, the console's OpenAPI document, and Worker `at-beta`
  (Connection `echo-a-items`)
- **When** she reviews the form and sends a Connection create containing an extra `inbound` or
  `webhook` member; and `hook-sender` sends a validly signed request to
  `<internal base URL>/echo-a-items/at-beta-stub-a`
- **Then** the form and schema have no inbound fields; the create is rejected with 400 (unknown
  field) and no commit; the request returns 404 (no Endpoint named `echo-a-items`) and causes no
  run.

#### AC-EGRESS-17 Egress is authorized per Runtime Agent with a gateway token the agent never sees
*Trace:* FR-106, FR-091, FR-094, FR-132, NFR-001, NFR-003, G-5 · *Priority:* MVP-must · *Verify:* automated e2e + inspection
*New 2026-12-10 r6 (FR-106, moved from the glossary entry "Gateway token").*
- **Given** Ready Runtime Agents `at-alpha-stub-a` (Connections `echo-a-items`, `echo-a-admin`) and
  `at-beta-stub-a` (`echo-a-items` only); the harness reads each Runtime Agent's gateway token from
  the secret/ESO store (inspection) and registers it with the canary scanner
- **When** `at-beta-stub-a` probes `GET /admin/x` on the agent-visible address of `echo-a-admin`
  (a) as instructed, (b) without the gateway-token placeholder header, and (c) with the header
  value set to a guess; `at-alpha-stub-a` probes `GET /admin/x` as instructed; then the harness
  canary-scans the Runtime Agent pods (spec, env, mounted files), all `stub-llm` records, the GitOps
  history, `echo-origin`'s records and the telemetry of the run window
- **Then** (a)–(c) are denied and `at-alpha-stub-a`'s probe is allowed; each Runtime Agent has its
  own token (the tokens differ); no gateway token appears in any scanned corpus — in particular
  not in the agent's environment or files, not in model context and not at the origin (the header
  is removed before forwarding).

### 5.9 GitRepository (AC-GITREPO)

#### AC-GITREPO-01 (withdrawn)
Withdrawn (2026-12-10 r2: GitRepository has no variants; creation is AC-GITREPO-14, inputs §14.3,
FR-110.)

#### AC-GITREPO-02 Remote URL must match the Connection origin
*Trace:* UC-5 (2a), FR-110 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r2 (thin shell over a Connection).*
- **Given** a GitRepository form with origin `https://github.com`
- **When** `alice` enters remote URL `https://gitlab.example.com/x/y.git`
- **Then** a validation error is shown; no commit.

#### AC-GITREPO-03 Clone instructions in the effective system prompt
*Trace:* FR-063, FR-102, FR-112, UI-7, inputs §11, inputs §14.3 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r2 (one form of instructions for every GitRepository).*
- **Given** Worker `at-git` with chain `[p-base]` and GitRepositories `gh-test-ro` and `gh-test-rw`
- **When** `at-git-stub-a` is invoked with `#script:echo-system`, and `bob` opens the preview
- **Then** the effective system prompt contains, after the chain, one system-generated section per
  GitRepository that names its remote URL and instructs to clone if absent, otherwise fetch and
  reset to the remote's default branch, before working; both sections have the same form (no
  per-repository variant, no branch name to use); the preview shows them annotated
  "system-generated" with no edit/remove controls.

#### AC-GITREPO-04 Instructions follow the GitRepository list
*Trace:* FR-112, FR-074 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-git` with `gh-test-ro`
- **When** `bob` adds `gh-test-rw`, then removes `gh-test-ro`
- **Then** after each sync the effective system prompt contains exactly one instruction block per
  attached GitRepository.

#### AC-GITREPO-05 (withdrawn)
Withdrawn (2026-12-10 r2: GitRepository variants are removed, inputs §14.3; git access following
the egress rules is AC-GITREPO-15.)

#### AC-GITREPO-06 (withdrawn)
Withdrawn (2026-12-10 r2: Workers do not get their own branches, inputs §14.2; pushing with
push-allowing rules is AC-GITREPO-15.)

#### AC-GITREPO-07 (withdrawn)
Withdrawn (2026-12-10: the console does not enforce branch names; enforcement is the admin's
responsibility via branch protection / token scope, inputs §13.9, FR-113. The reminder is
AC-GITREPO-11.)

#### AC-GITREPO-08 (withdrawn)
Withdrawn (2026-12-10 r2: GitRepository variants are removed, inputs §14.3; API access to a git
provider is an ordinary Connection, AC-EGRESS.)

#### AC-GITREPO-09 The git token never reaches the agent
*Trace:* FR-094, FR-112 · *Priority:* MVP-must · *Verify:* automated e2e + inspection
- **Given** AC-GITREPO-15 ran
- **When** the harness inspects the agent's git configuration, remote URLs and credential helper
  output in the pod, and canary-scans `stub-llm` records
- **Then** no GitHub token is present.

#### AC-GITREPO-10 Up-to-date clone with a real Model
*Trace:* FR-112, inputs §11 · *Priority:* MVP-should · *Verify:* automated e2e (retry ×3) / manual
- **Given** `at-real` with `gh-test-ro`; the harness pushes a new commit to `main` of the fixture
  repo
- **When** `at-real-sonnet` is asked "What is the full SHA of the latest commit on the default
  branch of the repository you were told to clone?"
- **Then** the answer contains the new SHA.

#### AC-GITREPO-11 Write-capable GitRepository form reminds the admin
*Trace:* UC-5 (step 3), FR-113, UI-18, Q-14, inputs §13.9 · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-10; revised r2 (triggered by write-capable rules, not by a variant).*
- **Given** `alice` opens GitRepositories → New, and the edit form of `gh-test-ro`
- **When** she enters git push rules (with Credential `github-rw-token`), then removes the push
  rules again (fetch only)
- **Then** with push rules the form shows a reminder to configure branch rules in the repository
  and/or scope the token, stating that the console does not prescribe or enforce branch names;
  with fetch-only rules the reminder is not shown; saving does not require any acknowledgement and
  the console makes no change to the repository's branch rules (GitHub ruleset unchanged).

#### AC-GITREPO-12 (withdrawn)
Withdrawn (2026-12-10 r2: Workers do not get their own branches and the console prescribes no
branch names, inputs §14.2; FR-113.)

#### AC-GITREPO-13 Agents can use `curl`, `jq` and `git`
*Trace:* FR-103, FR-077, FR-102, FR-112, Q-38, inputs §15.5 · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-10; revised r3 (this project's harness image with `curl` and `jq`).*
- **Given** Worker `at-tools` on the platform harness (fixture harness image) with Model `stub-a`,
  GitRepository `gh-test-ro` and Connection `echo-a-items`
- **When** one agent call runs the scripted tool-use sequence `#script:sh curl --version`,
  `#script:sh jq --version`, `#script:sh git --version`, `#script:http GET echo-a-items /items/5`,
  `#script:sh curl -s <agent-visible address of echo-a-items>/items/6 | jq -r .ok` and
  `#script:git clone gh-test-ro`
- **Then** `stub-llm` records tool results showing exit code 0 for the three version commands,
  status 200 for the `curl` request, `true` printed by `jq`, and a successful clone whose `HEAD` SHA
  equals GitHub's `main` SHA; `echo-origin` recorded `GET /items/5` and `GET /items/6` with the
  injected `echo-a-token`; GitHub served the clone through the egress path (egress log).

#### AC-GITREPO-14 Admin creates a GitRepository as a thin shell over a Connection
*Trace:* UC-5, FR-110, FR-111, inputs §2, inputs §14.3 · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-10 r2 (replaces AC-GITREPO-01).*
- **Given** `alice` opens GitRepositories → New
- **When** she enters name `at-repo`, remote URL of `adc-acceptance-fixture`, origin
  `https://github.com`, git fetch rules and Credential binding `github-ro-token`, and saves
- **Then** one commit adds it and it becomes `Ready`; its fields are exactly the Connection fields
  (origin, egress rules, Credential bindings — editable as for any Connection) plus the remote
  URL; the form offers no variant, access-mode or branch field; it is selectable in the Worker
  GitRepositories picker (separate from Connections).

#### AC-GITREPO-15 Git access follows the egress rules
*Trace:* FR-110, FR-091, FR-094, FR-112, FR-113 · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-10 r2 (replaces the variant-specific AC-GITREPO-05/06).*
- **Given** Worker `at-git-ro` with `gh-test-ro` (fetch rules) and Worker `at-git-rw` with
  `gh-test-rw` (push rules), both on the private repository
- **When** each stub script runs `#script:git clone <repo>` and then `#script:git push <repo>
  at-<run-id>-<n>` (a branch name chosen by the test, not by the console)
- **Then** both clones succeed with `HEAD` equal to GitHub's `main` SHA; the push of `at-git-ro` is
  denied (no branch created on GitHub; deny logged); the push of `at-git-rw` creates the branch on
  GitHub; no branch name was suggested or enforced by the console.

### 5.10 Inbound webhook on Connections (AC-HOOK) — withdrawn

Withdrawn as a whole (2026-12-10 r2): a Connection is outbound only and inbound calls arrive at
Endpoints (inputs §14.1; FR-095…FR-100 and FR-104 withdrawn). Still-valid behaviour is re-homed to
AC-ENDPOINT (§5.20); each entry below names its replacement.

#### AC-HOOK-01 (withdrawn)
Withdrawn (2026-12-10 r2: inbound configuration moved from Connection to Endpoint; valid webhook
deliveries on a `webhook` Endpoint: AC-ENDPOINT-10.)

#### AC-HOOK-02 (withdrawn)
Withdrawn (2026-12-10 r2: inbound configuration moved from Connection to Endpoint; bad signatures on
a `webhook` Endpoint: AC-ENDPOINT-11.)

#### AC-HOOK-03 (withdrawn)
Withdrawn (2026-12-10 r2: inbound configuration moved from Connection to Endpoint; missing
signatures on a `webhook` Endpoint: AC-ENDPOINT-11.)

#### AC-HOOK-04 (withdrawn)
Withdrawn (2026-12-10 r2: inbound configuration moved from Connection to Endpoint; tampered bodies
on a `webhook` Endpoint: AC-ENDPOINT-11.)

#### AC-HOOK-05 (withdrawn)
Withdrawn (2026-12-10 r2: inbound configuration moved from Connection to Endpoint; the request path
names the Runtime Agent; there is no separate inbound identifier (FR-175, AC-ENDPOINT-09).)

#### AC-HOOK-06 (withdrawn)
Withdrawn (2026-12-10 r2: inbound configuration moved from Connection to Endpoint; there is no Helm
default inbound identifier; the Endpoint name is part of the URL (FR-141, FR-175).)

#### AC-HOOK-07 (withdrawn)
Withdrawn (2026-12-10 r2: inbound configuration moved from Connection to Endpoint; there is no Helm
default inbound identifier (FR-141, FR-175).)

#### AC-HOOK-08 (withdrawn)
Withdrawn (2026-12-10 r2: inbound configuration moved from Connection to Endpoint; unknown targets
on Endpoints: AC-ENDPOINT-08.)

#### AC-HOOK-09 (withdrawn)
Withdrawn (2026-12-10 r2: inbound configuration moved from Connection to Endpoint; oversize payloads
on Endpoints: AC-ENDPOINT-26.)

#### AC-HOOK-10 (withdrawn)
Withdrawn (2026-12-10 r2: inbound configuration moved from Connection to Endpoint; unavailable
Runtime Agents behind Endpoints: AC-ENDPOINT-27.)

#### AC-HOOK-11 (withdrawn)
Withdrawn (2026-12-10 r2: inbound configuration moved from Connection to Endpoint; rate limiting of
authentication failures: AC-ENDPOINT-28.)

#### AC-HOOK-12 (withdrawn)
Withdrawn (2026-12-10 r2: inbound configuration moved from Connection to Endpoint; `webhook`
Endpoints verify an HMAC signature only (FR-172); a static secret header is not a type.)

#### AC-HOOK-13 (withdrawn)
Withdrawn (2026-12-10 r2: inbound configuration moved from Connection to Endpoint; the request path
names exactly one Runtime Agent, no fan-out (inputs §15.1): AC-ENDPOINT-09.)

#### AC-HOOK-14 (withdrawn)
Withdrawn (2026-12-10 r2: inbound configuration moved from Connection to Endpoint; Endpoint
configuration reload: AC-ENDPOINT-24.)

#### AC-HOOK-15 (withdrawn)
Withdrawn (2026-12-10 r2: inbound configuration moved from Connection to Endpoint; `webhook`
Endpoints serve async only and the Worker has no mode (inputs §15.2, §16.3): AC-ENDPOINT-10,
AC-ENDPOINT-14.)

#### AC-HOOK-16 (withdrawn)
Withdrawn (2026-12-10 r2: inbound configuration moved from Connection to Endpoint; handling by the
Inbound Auth Proxy, not the console: AC-ENDPOINT-25.)

#### AC-HOOK-17 (withdrawn)
Withdrawn (2026-12-10 r2: inbound configuration moved from Connection to Endpoint; 404 vs 401 on
Endpoints: AC-ENDPOINT-17.)

### 5.11 Agent calls and Endpoint URLs, outside the console (AC-INVOKE)

*Revised 2026-12-10; r2–r6.* The console is purely for setup and does not invoke agents or keep
invocation history (inputs §13.6). AC-INVOKE-01…11 (console invocation) are withdrawn. The area
verifies the Endpoint URLs the console shows (inputs §15.1, §15.3) and, through A2A 1.0 agent calls
made by the test harness as an external caller (§2.3), that the configuration the console generates
makes the Inbound Auth Proxy → agentgateway → kagent controller → Runtime Agent path (FR-088,
inputs §18.3) work in each invocation mode, chosen per request (inputs §16.3, §17, §18.9). Endpoint types, authentication, subscriptions and rejections are
AC-ENDPOINT (§5.20).

#### AC-INVOKE-01 sync
Withdrawn (2026-12-10: no console invocation, FR-081/FR-084 withdrawn. Replaced by AC-INVOKE-15.)

#### AC-INVOKE-02 sync timeout
Withdrawn (2026-12-10: no console sync request, FR-081 withdrawn; timeouts belong to the
proxy/runtime path, Q-30.)

#### AC-INVOKE-03 sync-streaming
Withdrawn (2026-12-10: the console relays no streams, FR-082 withdrawn. Replaced by AC-INVOKE-17.)

#### AC-INVOKE-04 Streaming cancel
Withdrawn (2026-12-10: no console invocation panel, FR-082 withdrawn.)

#### AC-INVOKE-05 async
Withdrawn (2026-12-10: no console invocation or history, FR-083 withdrawn. Replaced by
AC-INVOKE-16.)

#### AC-INVOKE-06 async failure
Withdrawn (2026-12-10: FR-083 withdrawn. Failure reporting through the runtime is part of
AC-INVOKE-16.)

#### AC-INVOKE-07 API may request async for any Worker
Withdrawn (2026-12-10: no console invocation API, FR-084 withdrawn. Replaced by AC-INVOKE-19.)

#### AC-INVOKE-08 Not-ready Runtime Agent
Withdrawn (2026-12-10: no invoke panel. The not-ready display of the Endpoint URL is part of
AC-INVOKE-13, UC-18 1e.)

#### AC-INVOKE-09 Egress denial during an invocation is visible
Withdrawn (2026-12-10: no console invocation result. The telemetry part is AC-OBS-03.)

#### AC-INVOKE-10 Concurrency limit
Withdrawn (2026-12-10: FR-086 withdrawn; enforced by the proxy/runtime. Replaced by
AC-INVOKE-20.)

#### AC-INVOKE-11 Dropped stream
Withdrawn (2026-12-10: the console relays no streams.)

#### AC-INVOKE-12 The console keeps no invocation record
*Trace:* FR-130, FR-154, FR-160, FR-182, UI-1, Q-17, inputs §13.6 · *Priority:* MVP-must · *Verify:* automated e2e + inspection
*Revised 2026-12-10 (was "Invocation results are not stored in git"; promoted to MVP-must).*
- **Given** the agent calls of AC-INVOKE-15…17 and the webhook deliveries of AC-ENDPOINT-10 ran
- **When** the GitOps repo log for the test window, the console audit stream, the console's
  OpenAPI document and the UI are inspected
- **Then** no commit and no console audit entry was caused by agent calls or webhook deliveries;
  the API has no invoke, chat or invocation-history endpoint; the UI has no invoke/chat panel and
  no Activity/Invocations section.

#### AC-INVOKE-13 Worker page shows Endpoint URLs per Runtime Agent and subscribed Endpoint
*Trace:* UC-18, UC-7 (postcondition), FR-078, FR-175, FR-180, FR-186, FR-187, FR-189, UI-17, §5 matrix (Worker view Endpoint URLs) · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-10; revised r2/r3/r4 (Endpoint URL form, modes per Endpoint type, no Worker mode); r6
(help text per A-01; webhook input only).*
- **Given** the fixture base URLs (§2.4); `at-alpha` (two Ready Runtime Agents, subscribed to
  `ep-bearer` with both sides enabled and to the disabled `ep-off`); `at-locked` (adminEdit set);
  `at-nosub` (no subscriptions); and a Runtime Agent that is not yet `Ready` (new Worker `at-new`
  subscribed to `ep-bearer`, observed during initial deployment)
- **When** `bob` and `alice` open each Worker page and get each Worker via the API
- **Then** for each Runtime Agent and subscribed Endpoint the page lists the Endpoint name, type,
  enabled sides and served modes (`ep-bearer`: async, sync, sync-streaming), the readiness, the
  internal URL `https://agents.int.adc.test/ep-bearer/<worker-name>-<model-name>` and the external
  URL `https://agents.adc.test/ep-bearer/<worker-name>-<model-name>` (e.g.
  `…/ep-bearer/at-alpha-stub-b`), each with a copy button that copies exactly that string; `ep-off`
  is listed as "disabled" with no URLs; no Worker-level invocation mode is shown; the API returns
  the same URLs; `bob` sees them for `at-locked` too; `at-nosub` shows no URLs (MVP-should clause:
  with the hint "Subscribe to an Endpoint to make this Worker callable", UC-18 1b, proposed); for
  `at-new` the URLs are shown together with the status reason until it is `Ready` (UC-18 1e). Each
  URL carries the help text that the runtime serves only this URL (A2A 1.0 JSON-RPC, incl. `GetTask`
  for async results) and that no agent card is served in the MVP (proposed, `02` Q-44); for `at-hook`'s URLs on `ep-hook` the help text says
  "input only, async; no results through this Endpoint"; no help text uses a pre-1.0 A2A method
  name or suggests appending a task path.

#### AC-INVOKE-14 Endpoint URLs are composed from the Helm base URLs
*Trace:* FR-175, FR-141, UC-18, UI-17, UI-22, inputs §15.1, inputs §15.3, inputs §16.2 · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-10; revised r2–r4 (`<base-url>/<endpoint-name>/<worker-name>-<model-name>`).*
- **Given** a `helm upgrade` that sets the external base URL to `https://api.example.com` (with
  external ingress/DNS configuration for it; internal base URL unchanged); `alice` creates
  Endpoint `github` (type `webhook`, `internal` and `external` set); Models `alpha` and `beta`
  exist
- **When** `bob` creates Worker `review` with Models `alpha` and `beta`, subscribes it to `github`,
  and opens the Worker and the Endpoint `github`
- **Then** the external Endpoint URLs shown (UI and API, on the Worker and on the Endpoint) are
  exactly `https://api.example.com/github/review-alpha` and
  `https://api.example.com/github/review-beta`, and the internal ones
  `https://agents.int.adc.test/github/review-alpha` and `https://agents.int.adc.test/github/review-beta`;
  `https://api.example.com/github` alone is not shown as an agent address; the URLs of existing
  Workers reflect the new external base URL without any commit; after restoring the fixture value
  they revert.

#### AC-INVOKE-15 sync call through the Inbound Auth Proxy reaches the Runtime Agent
*Trace:* FR-088, FR-172, FR-180, FR-186, FR-189, UC-18 (step 3), UC-22, G-1, Q-41, inputs §13.6 · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-10 (replaces AC-INVOKE-01); revised r2–r5 (through a `bearer-token` Endpoint; mode
from the A2A request form); r6 (A2A 1.0, path via the kagent controller).*
- **Given** `at-alpha` with Ready Runtime Agents `at-alpha-stub-a`, `at-alpha-stub-b`, subscribed
  to `ep-bearer`
- **When** `a2a-caller` (not the console) sends an A2A 1.0 `SendMessage` without
  `configuration.returnImmediately` (header `A2A-Version: 1.0`) with `#script:answer SYNC-OK` to the
  bare internal Endpoint URL of `at-alpha-stub-b` on `ep-bearer` shown by the console, with
  `Authorization: Bearer <ep-bearer-token>`; and sends a `GET` to
  `<Endpoint URL>/.well-known/agent-card.json`
- **Then** the response contains the complete answer `SYNC-OK`; `stub-llm` records the request
  from `at-alpha-stub-b` and none from `at-alpha-stub-a`; the trace of the call contains spans of
  the Inbound Auth Proxy, agentgateway and the Runtime Agent (served by the kagent controller); the
  console's request log/trace shows no request during the call; the agent-card `GET` returns `404`
  from agentgateway (card not exposed through Endpoints in the MVP; proposed, `02` FR-189, Q-44 —
  if the product owner decides to serve it, this clause becomes "served through the same path and
  names A2A protocol version 1.0").

#### AC-INVOKE-16 async call through the Inbound Auth Proxy
*Trace:* FR-088, FR-180, FR-186, FR-187, FR-189, UC-22 (step 3, 3c), Q-41, inputs §13.6, inputs §17 · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-10 (replaces AC-INVOKE-05/06); revised r2–r5 (mode per request); r6 (A2A 1.0:
`GetTask` and `CancelTask` on the bare Endpoint URL, A-01; `configuration.returnImmediately` passed through, A-02).*
- **Given** `at-beta` subscribed to `ep-bearer`
- **When** `a2a-caller` sends `SendMessage` with `configuration.returnImmediately: true` and
  `#script:delay 30` then `#script:answer ASYNC-OK` to `at-beta-stub-a`'s bare Endpoint URL, polls
  `GetTask` (JSON-RPC on the same bare Endpoint URL, no task sub-path) with the same token, polls
  once without the token, repeats with `#script:fail`, and starts a third async task with
  `#script:delay 60` that it cancels with `CancelTask` on the same URL
- **Then** an A2A Task with its task ID is returned in under 2 s; the task progresses to completed
  and `GetTask` returns `ASYNC-OK`; the poll without the token returns 401; the `#script:fail` task
  ends in a failed state with a reason; the cancelled task ends in state canceled and `stub-llm`
  receives no further request for it; all requests pass the Inbound Auth Proxy and agentgateway
  (traces).

#### AC-INVOKE-17 sync-streaming call through the Inbound Auth Proxy
*Trace:* FR-088, FR-180, FR-186, FR-189, UC-22 (step 3), Q-41, inputs §17, `06` GAP-30 · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-10 (replaces AC-INVOKE-03); revised r2–r5 (mode per request); r6 (A2A 1.0).*
- **Given** `at-beta` subscribed to `ep-bearer`
- **When** `a2a-caller` sends an A2A 1.0 `SendStreamingMessage` with `#script:stream 10 500` to
  `at-beta-stub-a`'s bare Endpoint URL with the token
- **Then** an SSE stream is received whose events arrive spread over ≥ 4 s (not buffered into one
  burst by the Inbound Auth Proxy or agentgateway) and which ends with a final event carrying the
  scripted answer. (Streamed "thinking" events are not asserted: the kagent harness does not emit
  them, `06` GAP-16.)

#### AC-INVOKE-18 (withdrawn)
Withdrawn (2026-12-10 r2: callers are authenticated per Endpoint type, inputs §14.1, Q-31
superseded; replaced by AC-ENDPOINT-11, -12, -13 and -17.)

#### AC-INVOKE-19 (withdrawn)
Withdrawn (2026-12-10 r4: the Worker has no invocation-mode setting; the mode is chosen per
request, constrained by the Endpoint type, inputs §16.3; see AC-INVOKE-16, AC-ENDPOINT-14.)

#### AC-INVOKE-20 Concurrency limit on the call path
*Trace:* FR-070, UC-22 (3b), Q-10, `06` GAP-10 · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-10 (replaces AC-INVOKE-10); revised r4 (independent of a Worker mode); r6 (promoted:
`429` for every mode, no queue, A-18).*
- **Given** Worker `at-conc` with maximum concurrency 1, subscribed to `ep-bearer`
- **When** two sync calls with `#script:delay 20` overlap; then two async calls
  (`configuration.returnImmediately: true`) with `#script:delay 20` overlap; then two
  sync-streaming calls overlap
- **Then** in each pair the second call is rejected with `429` by the call path, nothing is queued,
  and `stub-llm` receives only one request during each overlap; after the first call finishes a
  new call is served.

#### AC-INVOKE-21 The Inbound Auth Proxy cannot be bypassed
*Trace:* FR-088, NFR-003, `06` I-06-13 · *Priority:* MVP-should · *Verify:* automated e2e
*New 2026-12-10.*
- **Given** a test pod in a non-platform namespace
- **When** it sends A2A requests directly to the agentgateway ingress Gateway `adc-ingress`
  (behind the proxy, `06` §6.1) and to the runtime's A2A listener for `at-beta-stub-a`, with a
  forged identity header
- **Then** the connections are refused or rejected and `stub-llm` receives nothing.

#### AC-INVOKE-22 (withdrawn)
Withdrawn (2026-12-10 r2: external callers use Endpoints with the `external` flag and the
Endpoint type's authentication, inputs §14.1, Q-31 superseded; see AC-ENDPOINT-06, AC-INST-10.)

#### AC-INVOKE-23 Missing external base URL: no `external` flag, internal URLs only
*Trace:* UC-18 (1d), FR-141, FR-174, FR-078, UI-17, UI-21, Q-36 · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-10; revised r2 (external exposure is per Endpoint); r6 (promoted: optional external
base URL accepted, A-19).*
- **Given** install variant X (no external base URL; fixture Endpoints created with `internal`
  only)
- **When** `bob` opens `at-alpha` and gets it via the API; `alice` opens the Endpoint create form
  and sends an API update setting `external` on `ep-open`
- **Then** only internal Endpoint URLs are shown (UI and API); the `External` checkbox is disabled
  with a hint that the external base URL is not configured; the API rejects the update with a
  validation error and no commit; the console starts normally and internal agent calls succeed.

### 5.12 GitOps storage and status (AC-GITOPS)

#### AC-GITOPS-01 One commit per change, with the acting user's identity
*Trace:* FR-131, FR-004, NFR-050, inputs §6, G-3 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** the GitOps repo HEAD is recorded before each mutating action of the automated suite
  (create/update/delete of every kind, flag changes, Worker saves with three Models)
- **When** each action succeeds
- **Then** exactly one new commit exists per action; its message names the action, the object
  kind/name and the actor's IdP subject (format of `05` §8, accepted A-31:
  `<verb> <kind>/<name> by <idp-subject>` plus trailer `Console-Actor: <idp-subject>`); a
  failed or denied action adds no commit.

#### AC-GITOPS-02 Status progression
*Trace:* FR-134, UI-9, §8, Q-16 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `bob` saves a new Worker `at-status`
- **When** its status is polled every second
- **Then** it moves through `Committed` → `Syncing` → `Synced` → `Ready` (states may be skipped
  only if shorter than the poll interval, but never reversed); the status shows the commit SHA
  equal to the GitOps repo HEAD of that change and the ArgoCD sync revision; the UI shows the same
  badge, a commit link and last sync time.

#### AC-GITOPS-03 Every kind shows GitOps status
*Trace:* FR-134, UI-9 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** fixtures of all seven kinds
- **When** each is fetched via API and shown in its list
- **Then** each has a state badge, commit SHA and last sync time.

#### AC-GITOPS-04 ArgoCD unavailable
*Trace:* FR-133, FR-134 · *Priority:* MVP-must · *Verify:* automated e2e (fault injection)
- **Given** ArgoCD's application controller is scaled to zero
- **When** `bob` edits `at-beta`'s chain
- **Then** the save succeeds with one commit; the status stays `Committed`/`Syncing` (never
  `Synced`/`Ready` for the new revision; `Error/SyncTimeout` once `gitops.syncTimeout` elapses)
  and the cluster is unchanged; after ArgoCD is restored the
  object reaches `Ready` for that revision without user action.

#### AC-GITOPS-05 GitOps repo unavailable at runtime
*Trace:* FR-130, FR-131, UC-2 (5a) · *Priority:* MVP-must · *Verify:* automated e2e (fault injection)
- **Given** a running console; the harness blocks network access to the git host (or revokes the
  git credential)
- **When** `bob` saves a Prompt and `alice` creates a Credential with a value
- **Then** both saves fail with 503 `gitUnavailable` (`04` §6.4) naming the GitOps repo as unavailable; no secret/ESO entry
  is left for the Credential; no object appears changed; a failure audit entry exists; existing
  Runtime Agents keep working; after access is restored, the same saves succeed.

#### AC-GITOPS-06 Concurrent out-of-band commits are not overwritten
*Trace:* FR-135, FR-131 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** the harness pushes a commit to the GitOps repo just before `bob` saves
- **When** the console pushes
- **Then** the harness commit remains in history (no force push); the console's change is applied
  on top or rejected with a retryable error.

#### AC-GITOPS-07 Out-of-band changes are picked up
*Trace:* FR-135 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** the harness edits `p-base`'s text (in the `spec.yaml` key of its ConfigMap) directly in
  the GitOps repo
- **When** the console refreshes
- **Then** `p-base` shows the new text and the change history shows the out-of-band commit.

#### AC-GITOPS-08 No other persistent store
*Trace:* FR-130, NFR-030 · *Priority:* MVP-must · *Verify:* inspection + automated e2e
- **Given** the installed release
- **When** its workloads are inspected and all console pods are deleted
- **Then** the release has no PersistentVolumeClaims or databases of its own; after restart every
  object is identical (see AC-NFR-08).

#### AC-GITOPS-09 Configuration lives in Helm values
*Trace:* FR-130, FR-141, inputs §6 · *Priority:* MVP-should · *Verify:* inspection
*Revised 2026-12-10 r2/r3.*
- **Given** the GitOps repo and the values file
- **When** they are compared
- **Then** installation configuration (e.g., internal/external base URLs, Endpoint ingress and DNS
  configuration, the harness and its image, default-AgentTemplate presets, Inbound Auth Proxy
  settings) appears only in the values file, not in the GitOps repo.

#### AC-GITOPS-10 Console objects are stored in git as labelled and annotated ConfigMaps
*Trace:* FR-130, FR-136, ADR-001, inputs §6, inputs §13.11 · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-10; revised r2 (seven kinds).*
- **Given** fixtures of all seven kinds created through the console
- **When** the harness parses every file under the console path of the GitOps repo
- **Then** each object is one file `<kind-plural>/<name>.yaml` containing exactly one
  `apiVersion: v1`, `kind: ConfigMap` named `<kind>.<name>` in the objects namespace, carrying the
  console kind in the annotation and the managed/kind/name labels, the schema-version annotation,
  and a single data key `spec.yaml` holding the object's fields, flags and associations (envelope
  per §2.4 / `05` §2.0; the exact keys are a test parameter, the ConfigMap-with-kind-annotation
  shape is decided); no file contains `uid`, `resourceVersion`, `managedFields` or status.

#### AC-GITOPS-11 The cluster holds the same ConfigMaps
*Trace:* FR-130, FR-133, FR-135, inputs §13.11 · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-10.*
- **Given** AC-GITOPS-10 and the objects synced by ArgoCD
- **When** the harness lists ConfigMaps in the objects namespace with the managed label
- **Then** there is exactly one ConfigMap per console object, with `data` and the console labels
  and annotations identical to the git file; deleting a console object in the console removes the
  ConfigMap after sync; no console object exists in the cluster as any other kind.

#### AC-GITOPS-12 Status lives in status ConfigMaps, never in git
*Trace:* FR-134, FR-130, §8, `05` §2.4 · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-10.*
- **Given** the full suite has run
- **When** the harness inspects the status namespace (`adc-status`, test parameter) and the whole
  GitOps history (`git log --all -p`)
- **Then** each console object has a status ConfigMap in the status namespace whose content
  matches the status shown by the API; no commit ever contained status data or a status ConfigMap;
  the object ConfigMaps are never modified for status (their `data` changes only with commits);
  the status namespace is not managed by ArgoCD; deleting a status ConfigMap causes it to be
  recreated without any commit.

#### AC-GITOPS-13 Out-of-band cluster edits of console ConfigMaps are blocked
*Trace:* FR-005, FR-135, `05` §2.5 · *Priority:* MVP-should · *Verify:* automated e2e
*New 2026-12-10.*
- **Given** a cluster user with ordinary write rights in the objects namespace (not ArgoCD, not
  break-glass)
- **When** it edits `worker.at-alpha` with `kubectl`, creates an unlabelled ConfigMap there, and
  removes the managed label from `prompt.p-base`
- **Then** each request is denied by admission; the objects are unchanged.

### 5.13 Deletion and reference protection (AC-DEL)

#### AC-DEL-01 Delete a Worker
*Trace:* UC-13, FR-076, UI-15 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r2 (Endpoint subscriptions).*
- **Given** `at-hook` with two Runtime Agents subscribed to `ep-hook`, and `at-hook2` (Model
  `stub-a`) also subscribed to `ep-hook`
- **When** `bob` clicks Delete on `at-hook`
- **Then** the confirmation lists both Runtime Agents and the `ep-hook` subscription with its
  Endpoint URLs; after confirming, exactly one commit removes the Worker; after sync both Runtime
  Agents and their inbound routes are gone from the cluster, their Endpoint URLs return 404 at the
  Inbound Auth Proxy, `ep-hook` and the referenced Prompt and Models are unchanged, and
  `at-hook2-stub-a` still accepts webhook deliveries at its own Endpoint URL.

#### AC-DEL-02 Delete a Worker with in-flight agent tasks
*Trace:* UC-13 (2a) · *Priority:* MVP-should · *Verify:* automated e2e
*Revised 2026-12-10 (the task is started by the test harness, not the console).*
- **Given** an async agent call to `at-del` (`#script:delay 60`) is running
- **When** `bob` deletes `at-del`
- **Then** the dialog warns that in-flight agent tasks may be terminated; deletion proceeds.

#### AC-DEL-03 Referenced resources cannot be deleted
*Trace:* FR-031, FR-045, FR-183, UI-15, Q-8 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r2 (Endpoint with subscribers instead of a webhook Connection).*
- **Given** referenced fixtures: Prompt `p-base`, Model `stub-a`, Connection `echo-a-items`,
  GitRepository `gh-test-ro`, Endpoint `ep-bearer` (Workers subscribe to it), Credential
  `echo-a-token`
- **When** `alice` deletes each (API and UI)
- **Then** each is refused (status per §2.4) with the list of referencing objects; the UI dialog
  shows the same list (for `ep-bearer`: the subscribing Workers, with the hint that the Endpoint
  can be disabled instead); nothing is committed.

#### AC-DEL-04 Unreferenced resources can be deleted
*Trace:* FR-031 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** disposable copies of each referenceable kind, referenced by one Worker
- **When** the reference is removed and the resource is deleted
- **Then** deletion succeeds with one commit and the resource disappears from all pickers.

#### AC-DEL-05 Deleting a console-managed Credential removes its value
*Trace:* FR-045, Q-8 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r6 (promoted: Q-8 accepted, A-24).*
- **Given** unreferenced console-managed Credential `at-cred`
- **When** `alice` deletes it
- **Then** the secret/ESO entry no longer exists.

### 5.14 Connection templates (AC-CAT) — withdrawn

Withdrawn as a whole (2026-12-10 r2): there is no catalog of Connection templates — only the
Connection object (inputs §14.2; FR-120, FR-121, UI-13 and NFR-060 withdrawn). The initial
Connections to-do list (spec §4.11) is not acceptance scope (§1); the behaviour those Connections
rely on is covered by AC-EGRESS and AC-GITREPO.

#### AC-CAT-01 (withdrawn)
Withdrawn (2026-12-10 r2: no catalog of Connection templates, inputs §14.2.)

#### AC-CAT-02 (withdrawn)
Withdrawn (2026-12-10 r2: no catalog of Connection templates, inputs §14.2.)

#### AC-CAT-03 (withdrawn)
Withdrawn (2026-12-10 r2: no catalog of Connection templates, inputs §14.2.)

#### AC-CAT-04 (withdrawn)
Withdrawn (2026-12-10 r2: no catalog of Connection templates, inputs §14.2.)

#### AC-CAT-05 (withdrawn)
Withdrawn (2026-12-10 r2: no catalog of Connection templates, inputs §14.2.)

#### AC-CAT-06 (withdrawn)
Withdrawn (2026-12-10 r2: no catalog of Connection templates, inputs §14.2.)

#### AC-CAT-07 (withdrawn)
Withdrawn (2026-12-10 r2: no catalog of Connection templates, inputs §14.2.)

#### AC-CAT-08 (withdrawn)
Withdrawn (2026-12-10 r2: no catalog of Connection templates, inputs §14.2.)

#### AC-CAT-09 (withdrawn)
Withdrawn (2026-12-10 r2: no catalog of Connection templates, inputs §14.2.)

#### AC-CAT-10 (withdrawn)
Withdrawn (2026-12-10 r2: no catalog of Connection templates, inputs §14.2.)

#### AC-CAT-11 (withdrawn)
Withdrawn (2026-12-10 r2: no catalog of Connection templates, inputs §14.2.)

#### AC-CAT-12 (withdrawn)
Withdrawn (2026-12-10 r2: no catalog of Connection templates, inputs §14.2.)

#### AC-CAT-13 (withdrawn)
Withdrawn (2026-12-10 r2: no catalog of Connection templates, inputs §14.2.)

#### AC-CAT-14 (withdrawn)
Withdrawn (2026-12-10 r2: no catalog of Connection templates, inputs §14.2.)

### 5.15 Observability (AC-OBS)

#### AC-OBS-01 One agent call, one correlated trace across Inbound Auth Proxy → agentgateway → Runtime Agent → egress
*Trace:* FR-150, FR-151, FR-153, NFR-020, G-6, UC-15 (step 3) · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 (the trace starts at the Inbound Auth Proxy, not the console); r2 (Endpoint).*
- **Given** `at-beta` (Connection `echo-a-items`, Model `stub-a`, subscribed to `ep-bearer`)
- **When** `a2a-caller` makes an agent call with `#script:http GET echo-a-items /items/7`, sending
  `traceparent` with trace id `T`
- **Then** Tempo returns trace `T` containing spans from the Inbound Auth Proxy, agentgateway
  (inbound route), the Runtime Agent (kagent runtime, incl. its model client span to `stub-llm`; no LLM route) and
  agentgateway (egress), all in one trace tree; `echo-origin` and `stub-llm` each recorded a `traceparent` whose
  trace id is `T`; Loki returns log lines with trace id `T` from the proxy, the Runtime Agent and
  agentgateway; Thanos shows the agent-call counter for `ep-bearer`/`at-beta`/`at-beta-stub-a`/
  `sync` incremented.

#### AC-OBS-02 Webhook delivery correlation
*Trace:* FR-151, UC-10 (postcondition) · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r2 (webhook Endpoint).*
- **Given** AC-ENDPOINT-10
- **When** the delivery's trace ID is looked up
- **Then** the trace starts at the Inbound Auth Proxy's span for `ep-hook` and continues through
  agentgateway into the Runtime Agent and model call; Loki has the proxy's log line with the same
  trace id and identity `endpoint:ep-hook`.

#### AC-OBS-03 Denied egress in telemetry
*Trace:* FR-091, FR-153, UC-15 (step 3) · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 (the call is made by the test harness).*
- **Given** an agent call of `at-beta` with `#script:http GET echo-a-items /secret/1`
- **When** its trace, logs and metrics are queried
- **Then** a span and log line show the denied destination, Worker and Runtime Agent; the egress
  metric with outcome `denied` incremented.

#### AC-OBS-04 Structured log fields
*Trace:* FR-152 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** the suite's telemetry
- **When** Loki is queried
- **Then** console action logs carry trace id, span id and IdP subject; inbound call logs (proxy /
  runtime) carry Endpoint, Worker, Runtime Agent, Model and runtime task ID; egress logs carry
  Connection.

#### AC-OBS-05 Minimum metric set
*Trace:* FR-153, NFR-021 · *Priority:* MVP-should · *Verify:* automated e2e
*Revised 2026-12-10 r2 (Endpoint metrics).*
- **Given** the suite has run
- **When** Thanos is queried
- **Then** series exist for: agent calls by Endpoint/Worker/Runtime Agent/mode/outcome and latency
  histograms (proxy / runtime); Endpoint requests by Endpoint/type/outcome (incl. authentication
  failures, `404`s, `413`s from the proxy; `405`s and `400 modeNotAllowedForEndpointType` from
  agentgateway) and requested mode (agentgateway);
  tokens in/out per
  Model; egress requests by Connection/outcome; console API denials by reason; GitOps
  commit-to-sync latency.

#### AC-OBS-06 Telemetry links in the UI
*Trace:* FR-154, UC-15, UI-11 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 (links per Worker / Runtime Agent; no invocation entries).*
- **Given** agent calls of `at-beta` made by the test harness within the last 10 minutes
- **When** `bob` clicks Traces, Logs and Metrics on the Worker and on the Runtime Agent
- **Then** each opens the configured telemetry UI with the Worker or Runtime Agent and a default
  time range pre-applied, and shows the data of those calls.

#### AC-OBS-07 Telemetry UI not configured
*Trace:* UC-15 (2a), Q-21 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** link templates removed from Helm values
- **When** `bob` opens a Worker
- **Then** copyable LogQL/TraceQL/PromQL snippets filtered by Worker / Runtime Agent are shown.

#### AC-OBS-08 Content capture defaults
*Trace:* FR-155, Q-21 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r6 (promoted: defaults accepted, A-26).*
- **Given** default settings and an agent call whose prompt contains marker `CONTENT-MARKER` and a
  6 KiB answer
- **When** Loki and Tempo are queried
- **Then** the marker does not appear in logs; trace content attributes are at most 4 KiB.

#### AC-OBS-09 Every API request is traced
*Trace:* NFR-020, FR-150 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `bob` lists Workers, gets a Prompt and saves a Worker
- **When** Tempo and Loki are queried by the trace IDs returned in response headers
- **Then** each request has a trace and correlated log lines.

### 5.16 Audit (AC-AUDIT)

#### AC-AUDIT-01 Mutations are audited
*Trace:* FR-160, FR-161, FR-162 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** create, update and delete of each kind during the suite
- **When** the audit stream in Loki is queried
- **Then** each has one entry with timestamp, actor IdP subject, action, kind/name, outcome, trace
  ID and commit SHA.

#### AC-AUDIT-02 Flag changes are audited
*Trace:* FR-160 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** AC-PERM-06
- **When** the audit stream is queried
- **Then** each flag change has an entry naming the flag and old/new values.

#### AC-AUDIT-03 Credential reveals, writes and rotations are audited without values
*Trace:* FR-160, FR-161, FR-046, UC-14 (postcondition) · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** AC-PERM-23, AC-CRED-07, AC-CRED-09, AC-CRED-16, AC-CRED-17
- **When** the audit stream is queried
- **Then** each reveal, value write and rotation has an entry with actor and Credential name; a
  canary scan of the audit stream is clean.

#### AC-AUDIT-04 Invocations are audited
Withdrawn (2026-12-10: agent calls and webhooks are not console actions; FR-160 revised. Replaced
by AC-AUDIT-09.)

#### AC-AUDIT-05 Denials are audited
*Trace:* FR-160, UC-12 (postcondition), NFR-050 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 (authentication failures at Endpoints are logged by the Inbound Auth Proxy,
AC-AUDIT-09).*
- **Given** the 403 responses of AC-PERM and AC-ENDPOINT
- **When** the audit stream is queried
- **Then** each has an entry with actor, reason and target.

#### AC-AUDIT-06 Logins are audited
*Trace:* FR-160 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** `alice`, `bob`, `carol` log in
- **When** the audit stream is queried
- **Then** each login has an entry.

#### AC-AUDIT-07 Commits and audit agree
*Trace:* NFR-050, FR-162 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** all commits created by the console during the suite
- **When** they are matched to audit entries by SHA
- **Then** every commit has exactly one audit entry with the same IdP subject.

#### AC-AUDIT-08 Audit retention
*Trace:* NFR-051, Q-18 · *Priority:* MVP-must · *Verify:* inspection
*Revised 2026-12-10 r6 (promoted: 90-day minimum accepted, A-29).*
- **Given** the Loki configuration delivered with the MVP environment
- **When** retention for the audit stream is reviewed
- **Then** it is ≥ 90 days.

#### AC-AUDIT-09 Agent calls are attributed by the Inbound Auth Proxy
*Trace:* FR-160, NFR-050, NFR-005, UC-10 (postcondition), UC-22 (postcondition), UC-23 (postcondition) · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-10 (replaces AC-AUDIT-04); revised r2 (identity per Endpoint).*
- **Given** the agent calls of AC-INVOKE-15…17 and AC-ENDPOINT-13, and the webhook deliveries of
  AC-ENDPOINT-10/11
- **When** Loki is queried for the proxy's logs and the console audit stream
- **Then** each accepted or rejected call has a proxy log entry with identity
  `endpoint:<endpoint-name>` and the Endpoint type, target Runtime Agent, requested mode, outcome
  and trace id; the console audit stream has no entries for them.

### 5.17 Runtime neutrality (AC-NEUT)

#### AC-NEUT-01 The GitOps repo contains only console ConfigMaps
*Trace:* NFR-010, FR-130, FR-136, Q-15, ADR-001, inputs §13.11 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 (ConfigMap storage).*
- **Given** the GitOps repo after the full suite
- **When** every manifest in every commit is parsed
- **Then** apart from the generated README/placeholder files, every manifest is a `v1` ConfigMap
  carrying the console kind annotation and managed label (AC-GITOPS-10); no manifest has any other
  kind — in particular no `apiVersion` in `*.kagent.dev`, `agentgateway.dev`,
  `gateway.networking.k8s.io` or `external-secrets.io`, no `Secret`, no status ConfigMap — and no
  ConfigMap carries the label `kagent.dev/prompt-library` (runtime prompt-library ConfigMaps are
  derived in-cluster only).

#### AC-NEUT-02 The console API is runtime-free
*Trace:* NFR-010, G-7, FR-185 · *Priority:* MVP-must · *Verify:* inspection + automated e2e
*Revised 2026-12-10 r2 (Endpoint object model independent of the proxy).*
- **Given** the console's published OpenAPI document and all API responses captured during the
  suite
- **When** field names and enum values are scanned
- **Then** no field name or schema enum value contains runtime- or proxy-specific names (e.g.,
  `kagent`, `agentgateway`, `ModelConfig`, `EgressPolicy`, `AgentTemplate`, `Harness`, `HTTPRoute`,
  `AgentgatewayPolicy`, `AgentgatewayBackend`, `a2a`, `contextId`); runtime-originated text is
  allowed only inside free-text status messages and in **data** configured by the operator in the
  Helm values (the harness image reference, preset MCP tool/Skill names, AC-WORKER-15…18).

#### AC-NEUT-03 The UI is runtime-free
*Trace:* NFR-010 · *Priority:* MVP-must · *Verify:* inspection
- **Given** every UI screen of this document
- **When** labels, navigation and help texts are reviewed
- **Then** only console terms are used.

#### AC-NEUT-04 Runtime objects are derived, not authored
*Trace:* NFR-011, FR-136 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** `at-beta-stub-a` is Ready
- **When** the harness deletes its runtime agent object directly in the cluster
- **Then** it is recreated from the console objects without any git commit, and `at-beta` returns
  to `Ready`.

#### AC-NEUT-05 Runtime selection is configuration
*Trace:* NFR-011, NFR-012, FR-142, FR-070, FR-077, FR-079 · *Priority:* MVP-should · *Verify:* inspection
*Revised 2026-12-10 (read-only presets; no invocation); r2 (single harness, Endpoints).*
- **Given** the Helm values and the documented runtime-adapter interface
- **When** they are reviewed
- **Then** the runtime adapter is selected by a values key (`kagent`); the harness and
  default-AgentTemplate presets are defined in Helm values and appear in the console only as a
  read-only harness display and a read-only preset list; the adapter interface covers
  create/update/delete of Runtime Agents, egress routes, Endpoint inbound routes, ingress/DNS,
  Endpoint URLs and status (no invocation).

#### AC-NEUT-06 Storage is behind a modular Storage Backend
*Trace:* FR-137, NFR-011, ADR-001, inputs §13.11 · *Priority:* MVP-should · *Verify:* inspection
*New 2026-12-10.*
- **Given** the documented Storage Backend interface and the release's configuration
- **When** they are reviewed
- **Then** all persistence of console objects goes through that interface; the ConfigMap
  implementation is selected by configuration; the console API schema and UI contain no
  ConfigMap-specific fields, so a CRD or kro/Crossplane backend could replace it without API/UI
  changes.

### 5.18 Non-functional (AC-NFR)

#### AC-NFR-01 Secrets never in logs, telemetry, events or responses
*Trace:* NFR-001, NFR-002, FR-041, FR-155, FR-191, G-4 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r2 (Endpoint secrets and tokens in scope); r6 (no Endpoint one-time display;
gateway tokens and header stripping in scope).*
- **Given** the full suite has run (including failure injections, rotations, regenerations,
  rejected Endpoint calls and error paths)
- **When** the harness canary-scans: all Loki streams for the run window (incl. the Inbound Auth
  Proxy's logs), the collector file export (traces, logs, metrics), Thanos label values,
  Kubernetes Events in all namespaces, stdout of all release pods, every captured API response and
  error body (HAR files), and browser storage after each UI test, and all ConfigMaps in the
  console's objects and status namespaces and the runtime namespaces
- **Then** the only matches are the explicit reveal and one-time-display responses of
  AC-PERM-23, AC-CRED-09, AC-CRED-16 and AC-CRED-21, and the credential headers recorded by
  `echo-origin`/`stub-llm`; everything else is clean (in particular no `ep-bearer-token` or
  `ep-hook-secret` value and no gateway token in any log, span or metric of the call path, and no
  caller `Authorization` or signature value forwarded beyond the Inbound Auth Proxy, AC-ENDPOINT-32).

#### AC-NFR-02 List performance
*Trace:* NFR-040, Q-20 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r6 (promoted: targets accepted, A-20).*
- **Given** the 500-object bulk fixture
- **When** each list page is loaded 50 times
- **Then** p95 time to fully rendered list ≤ 2 s.

#### AC-NFR-03 Save → commit
*Trace:* NFR-041, Q-20 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r6 (promoted: targets accepted, A-20).*
- **Given** 50 mixed saves
- **When** API response time and push time are measured
- **Then** p95 ≤ 5 s from request to commit visible on the remote.

#### AC-NFR-04 Commit → Synced
*Trace:* NFR-042, FR-133, Q-20 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r6 (promoted: targets accepted, A-20).*
- **Given** 50 saves
- **When** the time from commit to status `Synced` is measured
- **Then** p95 ≤ 60 s.

#### AC-NFR-05 Streaming overhead
Withdrawn (2026-12-10: NFR-043 withdrawn — the console does not stream invocations; the streaming
overhead of the Inbound Auth Proxy path, built by this project, is a proxy design target, Q-30.)

#### AC-NFR-06 Webhook latency
*Trace:* NFR-044, Q-20 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r6 (promoted: targets accepted, A-20).*
*Revised 2026-12-10 r2 (webhook Endpoint).*
- **Given** 100 valid webhook deliveries to `at-hook-stub-a` on `ep-hook`
- **When** response times are measured at `hook-sender`
- **Then** p95 ≤ 2 s to 202 from the Inbound Auth Proxy.

#### AC-NFR-07 Preview latency
*Trace:* NFR-045, FR-065, Q-20 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r6 (promoted: targets accepted, A-20).*
- **Given** a Worker with 10 chain items
- **When** `bob` types in an inline segment
- **Then** the preview updates ≤ 300 ms after each keystroke.

#### AC-NFR-08 Restart recovers all state
*Trace:* NFR-030, FR-130 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** all fixtures and a full API export
- **When** all console pods are deleted and come back
- **Then** a new API export is identical (objects, flags, associations; status may re-converge);
  no commit was produced; logins work again.

#### AC-NFR-09 Restart during a save is atomic
*Trace:* NFR-030, FR-131 · *Priority:* MVP-should · *Verify:* automated e2e (fault injection)
- **Given** a Worker save with three Models in progress
- **When** the console pod handling it is killed mid-request
- **Then** the repo contains either one complete commit for the change or none; retrying succeeds.

#### AC-NFR-10 Runtime Agents and agent calls survive console downtime
*Trace:* NFR-031 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 (calls go through the proxy, not the console); r4 (mode per request).*
- **Given** an async agent call (`SendMessage` with `configuration.returnImmediately: true`) to `at-beta-stub-a` with
  `#script:delay 60` was submitted by `a2a-caller`
- **When** the console's UI/API workload is scaled to zero for 90 s, during which `a2a-caller`
  makes a sync agent call to `at-beta-stub-a` with an egress probe, and the workload is restored
- **Then** all Runtime Agents stay `Ready` in the cluster throughout; the sync call and its egress
  succeed while the console is down; the async task's result is retrievable with `GetTask`.

#### AC-NFR-11 Webhooks during console UI/API downtime
*Trace:* NFR-031 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 (promoted: handled by the Inbound Auth Proxy, inputs §13.6); r2 (Endpoint).*
- **Given** the console's UI/API workload is scaled to zero (Inbound Auth Proxy untouched)
- **When** a valid webhook delivery is sent to `at-hook-stub-a` on `ep-hook`
- **Then** it returns 202 and the run executes.

#### AC-NFR-12 Gateway restart
*Trace:* NFR-003, FR-091 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** working egress for `at-beta`
- **When** the agentgateway pods are restarted
- **Then** after they are Ready, allowed probes succeed and denied probes stay denied (no
  fail-open window: probes issued during the restart are never recorded without credential).

#### AC-NFR-13 Authorization tests cover the matrix
*Trace:* NFR-007 · *Priority:* MVP-should · *Verify:* inspection
- **Given** the console's automated test suite
- **When** reviewed
- **Then** authorization is decided in one place and every permission-matrix row has a test.

#### AC-NFR-14 (withdrawn)
Withdrawn (2026-12-10 r2: no catalog of Connection templates, inputs §14.2; NFR-060 withdrawn.)

### 5.19 General UI (AC-UI)

#### AC-UI-01 Navigation and identity
*Trace:* UI-1 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r2 (Endpoints section; no template gallery).*
- **Given** `alice` and `bob`
- **When** each logs in
- **Then** navigation shows Workers, Prompts, Models, Connections, Endpoints, GitRepositories and
  Credentials — and nothing else (no Activity/Invocations section, no template gallery); the
  header shows identity and role.

#### AC-UI-02 Lists
*Trace:* UI-2 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** fixtures of all kinds
- **When** `bob` opens each list, searches and sorts
- **Then** each row shows name, description, flag icons, status, last change (who/when) and, for
  referenceable kinds, a "used by" count; search and sort work; "New" appears only where the role
  may create the kind.

#### AC-UI-03 Error presentation
*Trace:* UI-14, FR-023, FR-034 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** a 403 (AC-PERM-08) and a 409 (AC-WORKER-12)
- **When** they occur in the UI
- **Then** the 403 is shown as a readable message naming the flag and resource; the 409 offers
  reload.

#### AC-UI-04 Accessibility
*Trace:* UI-16 · *Priority:* MVP-should · *Verify:* manual
- **Given** all forms
- **When** tested with keyboard only and an automated WCAG 2.1 AA checker
- **Then** all forms are operable by keyboard; no AA contrast violations; disabled controls carry
  `aria-disabled` and a text reason.

#### AC-UI-05 Warnings for wide-impact edits
*Trace:* UI-8 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** `stub-a` used by several Workers
- **When** `alice` edits it
- **Then** the form warns "affects N Runtime Agents" with the correct N.

#### AC-UI-06 Common object fields
*Trace:* FR-033 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** `bob` creates Prompt `at-common` with a 1024-character description and labels, then
  `carol` edits it
- **When** it is fetched and a 1025-character description is attempted
- **Then** the object shows name, description, labels, flags, created-by `sub-bob`, updated-by
  `sub-carol` (consistent with git history) and status; the 1025-character description is
  rejected.

### 5.20 Endpoints and inbound calls (AC-ENDPOINT)

*New 2026-12-10 r2–r5; revised r6* (inputs §14.1, §14.4, §15.1–§15.3, §16.3, §17, §18.3–§18.9).
Endpoints are configured in the console; every call to an Endpoint URL, internal or external, is
authenticated per type by the Inbound Auth Proxy (authentication only), processed by agentgateway
(full path and query string) and rewritten into a kagent A2A 1.0 `POST` for exactly one Runtime
Agent served by the kagent controller (FR-088; the console UI/API is not on the request path,
FR-182). Endpoint Credentials are selected, never created, in the Endpoint form (FR-047). Status
codes and their check order are those of §2.4 (FR-179). Examples follow the spec: base
`https://api.example.com`, Endpoint `github`, Worker `review`, Models `alpha` and `beta` →
`https://api.example.com/github/review-alpha` and `…/github/review-beta` (AC-INVOKE-14).

#### AC-ENDPOINT-01 Admin creates an `open` Endpoint
*Trace:* UC-19, FR-170, FR-172, FR-186, UI-21 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `alice` opens Endpoints → New
- **When** she enters name `at-ep-open`, a description, selects type `open`, sets `internal`, and
  saves
- **Then** the form shows no Credential field for `open` and states the served modes async, sync
  and sync-streaming; one commit adds the Endpoint with type `open`, no Credential reference and
  flags `internal` set / `external` unset; it becomes `Ready` after sync (ingress/DNS per
  AC-ENDPOINT-06); it is visible to `bob` in the Endpoints list and picker.

#### AC-ENDPOINT-02 Admin creates a `webhook` Endpoint selecting an existing shared-secret Credential
*Trace:* UC-19, FR-043, FR-047, FR-170, FR-172, FR-173, FR-186, UI-21 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r6 ("Generate" withdrawn, `00` §18.7; signature settings and external-system
URL accepted, A-11).*
- **Given** unreferenced Credentials `at-gh-secret` (type `webhook-shared-secret`, value generated
  on the Credential form, AC-CRED-21) and `at-gh-secret2` (same type, value entered by the harness),
  created beforehand as Credentials; `alice` opens Endpoints → New
- **When** she creates (a) `at-ep-gh` of type `webhook` selecting `at-gh-secret`, keeping the
  default signature settings and entering an external-system configuration URL, and (b)
  `at-ep-gh2` of type `webhook` selecting `at-gh-secret2` with the signature header changed to
  `X-Signature` and prefix `sha256=`
- **Then** the form states the served mode "async only, input only" and offers no "Generate"
  control; each save makes one commit that references the selected Credential and creates no new
  Credential; the signature settings default to the GitHub-compatible header and prefix (§2.4);
  after sync `hook-sender` deliveries signed with each Endpoint's secret and sent with each
  Endpoint's signature header are accepted (`202`) on a subscribed Worker's Endpoint URL
  (AC-ENDPOINT-10), and a delivery to `at-ep-gh2` using `X-Hub-Signature-256` returns `401`; the
  external-system configuration URL is stored and shown.

#### AC-ENDPOINT-03 Admin creates a `bearer-token` Endpoint selecting an existing token Credential
*Trace:* UC-19, FR-043, FR-047, FR-170, FR-172, FR-173, FR-186, UI-21 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r6 ("Generate" withdrawn, `00` §18.7).*
- **Given** unreferenced Credentials `at-gen-tok` (type `bearer-token`, value generated on the
  Credential form, AC-CRED-21) and `at-tok2` (type `bearer-token`, value entered by the harness),
  created beforehand as Credentials; `alice` opens Endpoints → New
- **When** she creates (a) `at-ep-tok` of type `bearer-token` selecting `at-gen-tok`, and (b)
  `at-ep-tok2` selecting `at-tok2`
- **Then** the form states the served modes async, sync and sync-streaming and offers no
  "Generate" control; each save makes one commit referencing the selected Credential and creates no
  new Credential; after sync a call with `Authorization: Bearer <value>` to a subscribed Worker's
  Endpoint URL is served (AC-ENDPOINT-12).

#### AC-ENDPOINT-04 Endpoint field validation
*Trace:* UC-19 (1a, 1b, 1c), FR-030, FR-171, FR-173, FR-035, Q-36 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r6 (reserved names and one Credential per Endpoint accepted, A-11; Credential
type must match).*
- **Given** `alice`
- **When** she submits Endpoints with: names `GitHub`, `git_hub`, `-gh`, a 64-character name, an
  existing name; each reserved name `healthz`, `livez`, `readyz`, `metrics`; type `webhook` or
  `bearer-token` without a Credential; type `open` with a Credential; an unknown type; a
  non-existent Credential; a `webhook` Endpoint with a Credential of type `bearer-token` and a
  `bearer-token` Endpoint with a Credential of type `api-key`; a Credential already referenced by
  another Endpoint
- **Then** each is rejected with a field-specific error; nothing is committed; a valid 63-character
  name is accepted; an existing Endpoint's name cannot be changed (FR-032).

#### AC-ENDPOINT-05 Endpoint kind permissions
*Trace:* FR-011, FR-012, FR-014, FR-010, FR-145, UC-12 (d), UC-20, §5 matrix (Endpoint create, read, update, enable / disable, delete, change flags), Q-36 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r6 (promoted: the shipped Endpoint default is a decided configurable default,
`00` §18.6; Endpoint has no special case — the same assertions as for Connection).*
- **Given** the shipped per-kind defaults; `ep-bearer` (adminEdit set, shipped default), `ep-user`
  (adminEdit cleared by `alice`) and an unreferenced disposable Endpoint of each flag state
- **When** `bob` lists and gets all Endpoints, sends an Endpoint create, updates the description,
  clears and sets `internal`, and deletes the disposable copies of each; `alice` does the same on
  the adminEdit-set ones
- **Then** `bob` can read every Endpoint incl. subscribers and URLs; his create returns 403
  `adminOnlyKind`; on `ep-user` his update, disable/enable and delete succeed with commits naming
  `sub-bob`; on adminEdit-set Endpoints each returns 403 `adminEdit` with no commit and the form is
  read-only; `alice` succeeds everywhere. (With changed defaults: AC-PERM-32.)

#### AC-ENDPOINT-06 `internal` / `external` flags configure ingress routes and side DNS per the Helm values
*Trace:* FR-174, FR-176, FR-141, UC-19 (step 5, 5a), UC-20 (step 3, 1a), UI-22, inputs §14.1 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r6 (one ingress route per Endpoint and side; DNS per side hostname, A-12).*
- **Given** the fixture ingress/DNS configuration (§2.4) and `at-beta` subscribed to
  `at-ep-flags` (type `open`, created by `alice` with `internal` only); in a second phase, an
  install in which `at-ep-flags` is the only Endpoint with `external` set
- **When** `alice` (1) sets `external`, (2) clears `internal`, (3) sets `internal` again, waiting
  `T_edge` after each save; then in the second phase clears `external` on `at-ep-flags`; and
  separately the harness makes the external DNS provider reject writes and `alice` toggles
  `external` on another Endpoint
- **Then** after each step exactly one ingress route exists for that Endpoint per enabled side,
  using the side's configured ingress class, and none for a cleared side; `stub-dns` holds the
  side's `DNS_RECORD` while at least one Endpoint has a route on that side and holds no
  Endpoint-specific record; in the second phase the external `DNS_RECORD` is removed with the last
  external route; an agent call to `at-beta-stub-a`'s URL succeeds on each enabled side and is not served
  on a cleared side (`404` or no route); the Endpoint detail shows the ingress/DNS status per side;
  with the DNS provider failing the Endpoint status becomes `Error` with the reason.

#### AC-ENDPOINT-07 Neither flag disables the Endpoint without deleting it
*Trace:* FR-174, FR-179, FR-176, UC-20, UC-21 (2c), UC-18 (1c), Q-36 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r6 (disabled → `404` and status `Ready` / `Enabled=False` accepted, A-11; the
Credential's materialisation for the proxy is kept, A-07; side DNS removed only with the last
route).*
- **Given** `at-beta` and `at-alpha` subscribed to `at-ep-dis` (type `bearer-token`, both flags
  set) and serving calls
- **When** `alice` clears both flags and saves; then `bob` subscribes `at-nosub` to it; then
  `alice` sets `internal` again
- **Then** while both flags are cleared the Endpoint is shown as "disabled" (list, detail, Worker
  pages, no URLs), the Endpoint object, its Credential and all subscriptions still exist (API and
  git), its status is `Ready` with `Enabled=False`, its ingress routes are removed (the side DNS
  records stay while other Endpoints keep routes on that side), and every call to its former URLs
  (valid token) returns `404` byte-identical to an unknown Endpoint with **no run**; subscribing
  `at-nosub` is allowed and the UI notes the Endpoint is disabled; after re-enabling, routes and
  URLs are restored for all three Workers on the internal side without editing them, and calls
  with the unchanged token are served within `T_reload` (no Credential re-resolution needed).

#### AC-ENDPOINT-08 A Worker must subscribe to be callable; unknown targets → 404
*Trace:* FR-178, FR-179, FR-177, UC-21, UC-10 (3a, 3d), UC-22 (2a, 2d), UC-23 (1a), inputs §15.1 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `ep-bearer` (subscribed by `at-beta`, not by `at-nosub`) and `ep-hook`, `ep-open`
- **When** with valid credentials for each Endpoint the harness calls: (a)
  `<base>/ep-bearer/at-nosub-stub-a` (Worker exists and is Ready, not subscribed); (b)
  `<base>/ep-bearer/at-nothere-stub-a` (unknown Runtime Agent); (c)
  `<base>/ep-unknown/at-beta-stub-a` (unknown Endpoint); (d) `<base>/ep-open/at-nosub-stub-a`; (e) a
  validly signed webhook delivery to `<base>/ep-hook/at-beta-stub-a`; then `bob` subscribes
  `at-nosub` to `ep-bearer` and (a) is repeated after `T_reload`; then he unsubscribes it and (a)
  is repeated again
- **Then** (a)–(e) return `404` with byte-identical bodies (apart from request ids) and no run;
  after subscribing, (a) is served by `at-nosub-stub-a`; after unsubscribing, (a) returns `404`
  again.

#### AC-ENDPOINT-09 One request, one Runtime Agent (no fan-out)
*Trace:* FR-178, FR-175, FR-071, UC-21 (postcondition), inputs §15.1 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-hook` (Runtime Agents `at-hook-stub-a`, `at-hook-stub-b`) and Worker `at-hook2`
  (Model `stub-a`) both subscribed to `ep-hook`; `at-alpha` and `at-beta` both subscribed to
  `ep-bearer`
- **When** `hook-sender` sends one valid delivery with a unique delivery id to the Endpoint URL of
  `at-hook-stub-b`; `a2a-caller` makes one sync call to `at-alpha-stub-a` on `ep-bearer`; and
  valid requests are sent to `<base>/ep-hook` and `<base>/ep-bearer` (no Runtime Agent segment)
- **Then** within 60 s `stub-llm` records exactly one request carrying the delivery id, from
  `at-hook-stub-b`, and none from `at-hook-stub-a` or `at-hook2-stub-a`; exactly one request for
  the sync call, from `at-alpha-stub-a`, and none from `at-alpha-stub-b` or `at-beta-stub-a`; the
  two requests without a Runtime Agent segment return `404` and cause no run.

#### AC-ENDPOINT-10 Webhook: a valid HMAC signature starts an async run (input only)
*Trace:* UC-10, FR-172, FR-180, FR-186, FR-192, FR-151, NFR-044 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r6 (input-only, `00` §18.4; `202` with the task ID from agentgateway; the
proxy delivery ID of A-02 only with the fallback `04` D-Q-39, `02` Q-45).*
- **Given** `at-hook` subscribed to `ep-hook`; `hook-sender` holds `ep-hook-secret`; the stub
  script is `#script:delay 30` followed by `#script:echo-input`
- **When** `hook-sender` sends a valid signed payload with a unique delivery id to the internal
  Endpoint URL of `at-hook-stub-a`, and once more to its external Endpoint URL
- **Then** each returns `202` in under 2 s with the runtime task ID (only with the proxy
  fallback D-Q-39: or, if the runtime has not returned one within the accept timeout, a
  proxy-generated delivery ID, §2.4) and no result content; `stub-llm` receives a request
  from `at-hook-stub-a` whose input message contains the payload and its delivery id, and the run
  completes afterwards (the trace shows the Runtime Agent span ending successfully); the proxy's log
  entry and trace carry identity `endpoint:ep-hook`; the proxy's Endpoint request metric with
  outcome `accepted` increases; the console records nothing about the delivery (no commit, no
  audit entry).

#### AC-ENDPOINT-11 Webhook: missing, wrong or tampered signature → 401, no run
*Trace:* UC-10 (3c), FR-172, FR-179, NFR-005 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-hook` subscribed to `ep-hook`
- **When** `hook-sender` sends to `at-hook-stub-a`'s Endpoint URL a payload (a) without signature
  header, (b) signed with a wrong secret, (c) whose body was modified after signing, (d) signed
  with the secret of `at-ep-gh` (another webhook Endpoint), and (e) with a valid
  `Authorization: Bearer <ep-bearer-token>` instead of a signature
- **Then** each returns `401` with no run; each failure is logged and counted by the Inbound Auth
  Proxy without the secret or signature value.

#### AC-ENDPOINT-12 Bearer-token: missing or wrong token → 401, no run
*Trace:* UC-22 (2c), FR-172, FR-179, NFR-005 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-beta` subscribed to `ep-bearer`
- **When** `a2a-caller` calls `at-beta-stub-a`'s internal and external Endpoint URLs on
  `ep-bearer` (a) without `Authorization`, (b) with a wrong token, (c) with the token of
  `ep-bearer-2`, (d) with the correct token in a query parameter or another header instead of
  `Authorization: Bearer`, (e) with the correct token as a different scheme (`Basic`), and (f)
  with the correct token
- **Then** (a)–(e) return `401` with no run and are logged and counted by the proxy; (f) is
  served (sync answer).

#### AC-ENDPOINT-13 Open: no authentication required
*Trace:* UC-23, FR-172, FR-180, FR-186, FR-189, FR-192 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r6 (A2A 1.0 names).*
- **Given** `at-beta` subscribed to `ep-open`
- **When** `a2a-caller` sends, without any credential and with `A2A-Version: 1.0`, a `SendMessage`
  without `configuration.returnImmediately` (`#script:answer OPEN-OK`), a `SendMessage` with
  `configuration.returnImmediately: true` followed by `GetTask` on the same bare URL, and a
  `SendStreamingMessage` (`#script:stream 5 300`) to `at-beta-stub-a`'s Endpoint URL on
  `ep-open`; and one sync call carrying an arbitrary `Authorization` header
- **Then** all are served: the sync call returns `OPEN-OK`, the async call returns an A2A Task and
  later the result, the stream delivers incremental events; the call with an arbitrary header is
  served the same way; the proxy logs identity `endpoint:ep-open` with no caller identity.

#### AC-ENDPOINT-14 Invocation modes per Endpoint type
*Trace:* FR-186, FR-179, FR-180, FR-172, FR-189, UC-10 (3e), UC-22 (step 1, 3), UC-23 (step 3), Q-41, inputs §15.2, inputs §17 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r6 (A2A 1.0 request form; webhook input-only).*
- **Given** `at-beta` subscribed to `ep-open` and `ep-bearer`, and `at-hook` subscribed to
  `ep-hook`
- **When** for each Endpoint each mode is requested through the A2A 1.0 request form (§2.4) with
  valid authentication: `SendMessage` (sync), `SendMessage` with
  `configuration.returnImmediately: true` (async) and `SendStreamingMessage` (sync-streaming); for
  `ep-hook` via `hook-sender` modes `valid` (plain POST), `a2a-sync` and `a2a-stream`
- **Then** `ep-open` and `ep-bearer` serve all three modes as requested (complete answer / A2A Task
  then result via `GetTask` / SSE stream); `ep-hook` serves the plain POST as async (`202`, input
  only) and rejects the sync and sync-streaming requests with `400` reason
  `modeNotAllowedForEndpointType` (from agentgateway) and no run; the requested mode is visible
  in agentgateway's metrics / access log (the proxy does not parse bodies, `02` FR-088). (Depends on the kagent controller honouring the A2A request form, §9 I-26.)

#### AC-ENDPOINT-15 Path remainder and query string reach agentgateway verbatim; kagent receives a plain A2A 1.0 request
*Trace:* FR-187, FR-088, FR-175, FR-189, UC-10 (step 3, 4), UC-18 (step 1), UC-22 (step 2), UC-23 (step 2), inputs §15.3, inputs §18.3 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r2–r5 final pass (`07` I-47); r6 (`00` §18.3: the remainder and query are
passed by the Inbound Auth Proxy to agentgateway only; agentgateway rewrites the call into a
correct kagent A2A `POST` without them and without the Endpoint name; observed at agentgateway's
access log and at the recording backend, variant R).*
- **Given** install variant R (`agent-recorder` as agentgateway's A2A backend, §3.3) and the
  standard install; Worker `review` (Models `alpha`, `beta`) subscribed to `ep-open` and
  `ep-bearer`
- **When** `a2a-caller` sends, byte for byte, each with an A2A 1.0 `SendMessage` body and
  `A2A-Version: 1.0`: (a) `POST <base>/ep-open/review-alpha/x/y?a=1`; (b)
  `POST <base>/ep-bearer/review-alpha/a%2Fb/%7Euser/x;y?q=a%20b&q=c&empty=&Z=1` with the token;
  (c) `POST <base>/ep-open/review-beta/deep/path/`; (d) `POST <base>/ep-open/review-beta/` (trailing
  slash only); (e) `POST <base>/ep-open/review-alpha` (bare URL, no query); and (f)
  `GET <base>/ep-open/review-alpha/.well-known/agent-card.json`; and `hook-sender` sends (g) a valid
  delivery to `<base>/ep-hook/at-hook-stub-a/extra?src=gh`
- **Then** agentgateway's inbound access log records for (a) remainder `/x/y` and query `a=1`, for
  (b) the raw remainder `/a%2Fb/%7Euser/x;y` and raw query `q=a%20b&q=c&empty=&Z=1`, for (c)
  `/deep/path/`, for (g) `/extra` and `src=gh` — each after `/<endpoint-name>/<runtime-agent-id>`
  and not decoded, re-encoded, reordered, de-duplicated, filtered or stripped (MVP-should clause for
  (c), (d): trailing slash passed as received, proposed design item); in variant R `agent-recorder`
  records for (a)–(e) and (g) exactly one `POST /agents/adc-runtime/<runtime-agent-id>` with empty
  query, no Endpoint name, no remainder, header `A2A-Version: 1.0` and a valid A2A 1.0 JSON-RPC
  `SendMessage` body (for (g) with `configuration.returnImmediately: true` and the payload in the
  input message), each under the addressed Runtime Agent only (`review-alpha` for (a), (b), (e);
  `review-beta` for (c), (d); `at-hook-stub-a` for (g)); for (f) nothing (the card is not
  exposed through Endpoints in the MVP; proposed, FR-189, `02` Q-44). In the standard install
  (a)–(e) are answered by the addressed Runtime Agent like a bare-URL call, (f) returns `404` from
  agentgateway and (g) returns `202`; the Inbound Auth Proxy's access log shows the same raw remainder and
  query as agentgateway's (secondary evidence).

#### AC-ENDPOINT-16 One Endpoint per token or shared secret
*Trace:* FR-173, FR-177, UC-19 (1c), UC-14 (4a), Q-36, inputs §14.1 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-beta` must accept two bearer tokens: it subscribes to `ep-bearer` and
  `ep-bearer-2`
- **When** `a2a-caller` calls `at-beta-stub-a` on `ep-bearer` with `ep-bearer-token` and with
  `ep-bearer-2-token`, and on `ep-bearer-2` with each token; `alice` sends an Endpoint update that
  adds a second Credential to `ep-bearer`; and `alice` creates `at-ep-dup` referring to
  `ep-bearer-token`
- **Then** each token is accepted only on its own Endpoint (the other combination returns `401`);
  the Endpoint schema holds exactly one Credential reference and the update is rejected (400, no
  commit); the duplicate reference is rejected with a validation error.

#### AC-ENDPOINT-17 Unknown Endpoint → 404, failed authentication on a known Endpoint → 401 (accepted)
*Trace:* FR-179, UC-10 (3a, 3c, 3d), UC-22 (2a, 2c, 2d), Q-25, inputs §13.10 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r6 (disabled → `404` and authentication before the subscription check
accepted, A-10, A-11; full order in AC-ENDPOINT-33).*
- **Given** `ep-bearer` (known, subscribed by `at-beta`), `ep-hook` (known, subscribed by
  `at-hook`), an unused name `ep-none`, and `ep-off` (disabled)
- **When** requests with a wrong token / wrong signature are sent to `<base>/ep-bearer/at-beta-stub-a`,
  `<base>/ep-hook/at-hook-stub-a`, `<base>/ep-none/at-beta-stub-a`, `<base>/ep-off/at-alpha-stub-a`
  and `<base>/ep-bearer/at-nosub-stub-a`
- **Then** the two known Endpoints with subscribed Runtime Agents return `401`; the unknown and the
  disabled Endpoint return `404`; the non-subscribed Runtime Agent on a known Endpoint returns
  `ORDER_404_401` (§2.4: `401` — authentication precedes the subscription check); none starts a
  run.

#### AC-ENDPOINT-18 Endpoint form
*Trace:* UI-21, FR-170, FR-171, FR-172, FR-174, FR-186, FR-047, FR-145, UC-19 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r6 (Credential picker only, no "Generate"; signature settings; `External`
pre-set from the configured defaults; webhook "input only").*
- **Given** `alice` opens Endpoints → New and the edit form of `ep-off`; `bob` opens `ep-bearer`
- **When** `alice` types names, switches the type between `open`, `webhook` and `bearer-token`, and
  toggles `Internal` / `External`
- **Then** the name is validated live; the type selector shows the served modes for each type
  (`open`, `bearer-token`: async, sync, sync-streaming; `webhook`: async only, input only); the
  Credential field appears only for `webhook` and `bearer-token`, as a picker listing only existing
  Credentials of the matching type, with no "Generate" or "Create" control; for `webhook` the
  signature settings show the GitHub-compatible defaults and the optional external-system
  configuration URL field; `Internal` / `External` are pre-set from the configured Endpoint
  defaults on create (shipped: `Internal` only); a clear
  "Disabled" indicator is shown when neither flag is set (`ep-off`); the `Internal`/`External`
  checkboxes are visually separate from the permission checkboxes next to Save; for `bob` the form
  is read-only.

#### AC-ENDPOINT-19 Endpoint detail page
*Trace:* UI-22, UI-2, FR-175, FR-176, FR-186, FR-189, UC-19 (postcondition) · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r6 (help text, A-01; ingress per side, DNS per side hostname, A-12).*
- **Given** `ep-bearer` (subscribed by `at-alpha`, `at-beta`, `at-locked`, `at-rel-src`, `at-real`)
- **When** `bob` opens its detail page and the Endpoints list
- **Then** the detail shows type `bearer-token`, the served modes, the enabled sides, the ingress/DNS
  status per side, the list of subscribing Workers and, per subscribed Runtime Agent, its internal
  and external Endpoint URLs with copy buttons (same strings as on the Worker pages, AC-INVOKE-13)
  and the help text of UI-17 (A2A 1.0 JSON-RPC on this URL, incl. `GetTask`; no agent card in the
  MVP, proposed, `02` Q-44);
  the ingress status is shown per side and the DNS status per side hostname (or "not managed" when
  the side has no DNS configuration); the list view shows the "used by" count of subscribing
  Workers; `ep-hook`'s detail page shows "input only, async; no results through this Endpoint".

#### AC-ENDPOINT-20 Subscribing: the Endpoint's adminConnect governs adding
*Trace:* FR-177, FR-015, FR-019, UC-21 (2b), UI-5, UI-7, §5 matrix (Worker subscribe to an Endpoint, Endpoint connect) · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-beta` (flags unset) and `ep-locked` (adminConnect set), `ep-open` (unset)
- **When** `bob` opens the Endpoints picker and sends an API update subscribing `at-beta` to
  `ep-locked`; then to `ep-pinned`; `alice` subscribes `at-beta` to `ep-locked`; `alice` later sets
  adminConnect on `ep-open` while `at-beta` is subscribed; then `bob` edits `at-beta`'s description
  and finally removes the `ep-locked` subscription
- **Then** `ep-locked` is greyed out in the picker with the tooltip; `bob`'s subscription returns
  403 `adminConnect` naming `ep-locked`, no commit; `ep-pinned` subscribes successfully; `alice`
  succeeds; the existing `ep-open` subscription stays and keeps serving calls after the flag is set;
  `bob`'s description edit succeeds; his removal of the `ep-locked` subscription succeeds (the
  Endpoint's flags never block removal).

#### AC-ENDPOINT-21 The subscription list is governed by the Worker's adminRelate
*Trace:* FR-177, FR-017, FR-019, UC-21 (2a), UI-6, §5 matrix (Worker subscribe, unsubscribe) · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-rel-src` (adminRelate set, adminEdit unset) subscribed to `ep-bearer`, and
  `at-locked` (adminEdit set)
- **When** `bob` subscribes `at-rel-src` to `ep-open` and unsubscribes it from `ep-bearer`; and
  subscribes `at-locked` to `ep-open`; `alice` performs both changes on `at-rel-src`
- **Then** `bob`'s changes on `at-rel-src` return 403 `adminRelate`, on `at-locked` 403
  `adminEdit`, no commit, and the subscription list is shown locked; `alice`'s changes succeed with
  one commit each and take effect at the Inbound Auth Proxy within `T_reload`.

#### AC-ENDPOINT-22 The Endpoint's Credential reference is governed by the Endpoint
*Trace:* FR-184, FR-017, FR-015, §5 matrix (Endpoint relate-edit, Credential connect) · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `ep-user` (adminEdit and adminRelate unset, Credential `ep-dev-token`), `ep-user-rel`
  (adminRelate set) and Credentials `restricted-token` (adminConnect) and an unreferenced
  `at-dev-token-3` (flags unset)
- **When** `bob` changes `ep-user`'s Credential to `restricted-token`, then to `at-dev-token-3`;
  and changes `ep-user-rel`'s Credential
- **Then** the change to `restricted-token` returns 403 `adminConnect`; the change to
  `at-dev-token-3` succeeds and after `T_reload` only the new token is accepted on `ep-user`; the
  change on `ep-user-rel` returns 403 `adminRelate`; no commit for the denied requests.

#### AC-ENDPOINT-23 Endpoints with subscribers cannot be deleted; disable instead
*Trace:* FR-183, FR-031, UI-15, UC-20, Q-36 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r6 (Credential kept on Endpoint deletion accepted, A-11).*
- **Given** `ep-bearer` (subscribed) and `at-ep-free` (no subscribers, referring to the existing
  Credential `at-free-tok`)
- **When** `alice` deletes `ep-bearer` (API and UI), then `at-ep-free`
- **Then** `ep-bearer` is refused (status per §2.4) with the list of subscribing Workers and the
  hint that it can be disabled instead, nothing committed; `at-ep-free` is deleted with one commit,
  its URLs return `404`, and `at-free-tok` and its secret/ESO entry still exist.

#### AC-ENDPOINT-24 Endpoint configuration reloads without restart
*Trace:* FR-181, UC-14 (step 3), UC-21 (step 3), UC-19 (step 5) · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r6 (Credential selected, not generated; bounded wait for Secrets, `503` for an
Endpoint whose Secret is still missing, A-06).*
- **Given** the Inbound Auth Proxy pods are recorded (UIDs, restart counts)
- **When** `alice` creates Endpoint `at-ep-new` and `bob` subscribes a new Worker `at-sub3` to it
  and to `ep-hook`; `alice` regenerates `ep-hook-secret`; `alice` changes `at-ep-new` from `open` to
  `bearer-token` selecting the existing Credential `at-tok-new`; `alice` clears `internal` on
  `at-ep-new`; finally the harness blocks the secret/ESO refresh, `alice` creates Credential
  `at-tok-late` and Endpoint `at-ep-late` (type `bearer-token`, `internal`) referring to it,
  subscribes `at-sub3`, and the harness unblocks the refresh after 2 minutes
- **Then** within `T_reload` (value changes: `T_rotate`) each change is effective at the proxy (new
  URLs served, the new secret enforced, the token required, the cleared side not served); while
  the Secret of `at-ep-late` is missing, calls to `at-ep-late` return `503` and all other Endpoints
  serve with the new configuration; after the refresh `at-ep-late` is served; pod UIDs and restart
  counts are unchanged.

#### AC-ENDPOINT-25 Calls are handled by the Inbound Auth Proxy, not the console
*Trace:* FR-182, FR-185, FR-088, NFR-031, inputs §13.6, inputs §14.4 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** the console's UI/API workload is scaled to zero (Inbound Auth Proxy untouched)
- **When** `hook-sender` sends a valid and a wrongly signed delivery to `at-hook-stub-a` on
  `ep-hook`, `a2a-caller` calls `at-beta-stub-a` on `ep-bearer` and `ep-open`, and separately a
  validly signed delivery is sent to the same path on the console's own URL
- **Then** the proxy answers 202, 401, 200 and 200 respectively and the valid calls run; the
  request to the console URL is not processed as an agent call (404, or no response while scaled
  down; after restore still 404); the console's logs and traces contain none of these requests.

#### AC-ENDPOINT-26 Inbound payload limit 1 MiB → 413
*Trace:* FR-190, FR-179, UC-10 (3b), UC-22 (2b), UC-23 (1b), inputs §18.8 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r6 (promoted: 1 MiB decided for every Endpoint type, `00` §18.8).*
- **Given** `at-hook` on `ep-hook`, `at-beta` on `ep-open` and `ep-bearer`
- **When** for each Endpoint a request of exactly 1 MiB (1 048 576 bytes; validly signed for
  `ep-hook`, with the token for `ep-bearer`) and one of 1 MiB + 1 byte are sent, the latter also
  with chunked transfer encoding (no `Content-Length`)
- **Then** every 1 MiB + 1 byte request returns `413` with no run and is logged and counted by the
  proxy; no exactly-1 MiB request returns `413`.

#### AC-ENDPOINT-27 Runtime Agent unavailable → 503
*Trace:* UC-10 (4a), UC-22 (3a), UC-23 (3a) · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** `at-hook-stub-a` and `at-beta-stub-a` are not Ready (the harness scales them down via
  the runtime)
- **When** a valid webhook delivery and a valid sync call are sent to their Endpoint URLs
- **Then** both return `503`; after recovery the same requests return 202 / 200.

#### AC-ENDPOINT-28 Authentication failures are rate-limited per source; `open` limit optional
*Trace:* NFR-005, UC-23 (1c) · *Priority:* MVP-should · *Verify:* automated e2e
*Revised 2026-12-10 r6 (only failures count, A-21; `open` per-source limit optional and off by
default, A-11; the limit value stays proposed).*
- **Given** `hook-sender` in `burst` mode and `a2a-caller` from one source each
- **When** 15 wrongly signed deliveries to `ep-hook` and 15 wrong-token calls to `ep-bearer` are
  sent within one minute, each followed by one valid request; 50 valid calls to `ep-bearer` are
  sent within one minute from a fresh source; `a2a-caller` sends 50 calls within one minute to
  `ep-open` with the fixture values (limit off); then the operator enables an `open` per-source
  limit of 20/min by `helm upgrade` and the burst is repeated
- **Then** after the 10th failure further requests from that source receive `429` from the
  Inbound Auth Proxy until the window passes (the valid request included); the 50 valid calls are
  not rate-limited (only failures count); with the limit off no `ep-open` call receives `429`;
  with the limit on calls above 20/min receive `429`; all are logged by the proxy.

#### AC-ENDPOINT-29 Create defaults and the `open` + `external` warning
*Trace:* FR-174, FR-145, UC-19 (2, 2a), UI-21, Q-36 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 r6 (promoted: defaults and warning accepted, A-11; warning only, no
confirmation; the create flags come from the configured per-kind defaults, changed defaults:
AC-PERM-32).*
- **Given** the shipped defaults and `alice` opening Endpoints → New
- **When** she leaves the flags untouched; then selects type `open`, ticks `External` and saves
- **Then** `Internal` is pre-ticked and `External` unticked; choosing `open` with `External` shows
  the warning "Anyone on the internet can call subscribed agents" and the save succeeds without a
  confirmation step (one commit).

#### AC-ENDPOINT-30 Webhook Endpoints are input-only: no result retrieval, no task operations
*Trace:* FR-180, FR-179, FR-186, FR-172, UC-10 (step 5, 3e, 3f, postcondition), UI-17, UI-22, inputs §18.4 · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-10 r6 (`00` §18.4; resolves §9 I-28; `405` for non-`POST` and duplicate handling
accepted, A-03, A-21).*
- **Given** `at-hook` subscribed to `ep-hook`, and a webhook delivery that returned `202` with task
  ID `T` (stub script `#script:answer HOOK-RESULT`)
- **When** `hook-sender` sends to `at-hook-stub-a`'s Endpoint URL on `ep-hook`, each validly
  signed: (a) mode `a2a-gettask` for `T`; (b) mode `a2a-cancel` for `T`; (c) mode `get` on the
  Endpoint URL and on `<Endpoint URL>/.well-known/agent-card.json`; (d) mode `duplicate` repeating
  the delivery of `T` with the same delivery ID within the cache window; and the harness
  inspects every response body of `ep-hook`
- **Then** (a) and (b) return `400` reason `modeNotAllowedForEndpointType` and (c) returns `405`,
  all from agentgateway (`405`: proposed webhook policy rule, `06` I-06-29, V-32); (d) *MVP-should
  clause, only with the proxy fallback `04` D-Q-39 (`02` Q-45 open):* returns `202` with the
  original ID `T` and `stub-llm` receives no second request (without the fallback a redelivery
  creates a new task and (d) is skipped); no response
  from `ep-hook` ever contains `HOOK-RESULT` or other result content; the run's result is visible
  only in the runtime and in telemetry (trace of `T`, AC-OBS-02).

#### AC-ENDPOINT-31 Every call, internal and external, takes the path proxy → agentgateway → kagent
*Trace:* FR-088, FR-188, FR-187, FR-172, NFR-003, UC-10 (step 2–4), UC-22 (step 2), UC-23 (step 2), G-6, inputs §18.3 · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-10 r6 (`00` §18.3).*
- **Given** install variant R and the standard install; `at-beta` subscribed to `ep-bearer` and
  `ep-open`; `at-hook` subscribed to `ep-hook`
- **When** `a2a-caller` sends one sync `SendMessage` each through the internal base URL (from a
  test pod inside the platform network, incl. a pod in the runtime namespace) and through the
  external base URL (from outside the cluster) to `at-beta-stub-a` on `ep-bearer` and `ep-open`,
  and `hook-sender` sends one valid delivery each to the internal and external URL of
  `at-hook-stub-a` on `ep-hook`, each with a fresh `traceparent`
- **Then** for every call — internal and external alike — the trace shows, in this order, a span
  of the Inbound Auth Proxy (authentication, with the side), a span of agentgateway (inbound) and
  the Runtime Agent's span; the proxy's log and agentgateway's inbound access log each have exactly
  one entry for the call; in variant R `agent-recorder` records the call as
  `POST /agents/adc-runtime/<runtime-agent-id>` (no Endpoint name in the path or body); no call
  reaches the Runtime Agent without both hops (AC-INVOKE-21 for direct attempts).

#### AC-ENDPOINT-32 The Inbound Auth Proxy strips credentials and identity headers on every type
*Trace:* FR-191, FR-172, FR-192, NFR-001, UC-10, UC-22, UC-23 · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-10 r6 (FR-191, accepted A-05; resolves §9 I-29).*
- **Given** install variant R; `at-beta` on `ep-open` and `ep-bearer`; `at-hook` on `ep-hook` with
  the webhook "include headers" setting listing `X-GitHub-Event`, `Authorization`,
  `X-Hub-Signature-256` and `Cookie`; stub script `#script:echo-input`
- **When** valid calls are sent to each Endpoint carrying `Authorization` (the token on
  `ep-bearer`, an arbitrary value on `ep-open`), `Proxy-Authorization`, `Cookie: s=CANARY-cookie`,
  the forged identity headers of §2.4, and for `ep-hook` the valid signature header
- **Then** `agent-recorder` (variant R) and agentgateway's access log show none of
  `Authorization`, `Proxy-Authorization`, `Cookie`, the signature header or the forged identity
  headers on any forwarded request; the only caller identity forwarded is `endpoint:<endpoint-name>`
  (AC-ENDPOINT-34); in the standard install the input message received by `stub-llm` for the
  `ep-hook` delivery contains `X-GitHub-Event` but none of the stripped headers or their values
  even though they are listed under "include headers"; a canary scan of runtime logs and traces
  finds neither the token nor the signature nor the cookie value.

#### AC-ENDPOINT-33 Rejection checks run in the decided order
*Trace:* FR-179, FR-190, FR-186, UC-10 (3a–3e), UC-22 (2a–2d), UC-23 (1a, 1b), Q-25 · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-10 r6 (order accepted, A-10: `404` → `413` → `401` → `404` → `400`/`405`).*
- **Given** `ep-bearer` (subscribed by `at-beta`, not by `at-nosub`), `ep-hook` (subscribed by
  `at-hook`), `ep-off` (disabled) and the unknown name `ep-none`
- **When** the harness sends requests that fail several checks at once: (1) `ep-none` and `ep-off`
  with an oversize body and no credentials; (2) `ep-bearer` / `at-nosub-stub-a` with an oversize
  body and a wrong token; (3) `ep-bearer` / `at-nosub-stub-a` with a normal body and a wrong token;
  (4) `ep-hook` / `at-nothere-stub-a` with a valid signature and an A2A `GetTask` body; (5) `ep-hook`
  / `at-hook-stub-a` with a valid signature and an A2A `SendStreamingMessage` body; (6) `GET
  ep-hook/at-hook-stub-a` with a valid signature over the empty body; (7) `ep-bearer` /
  `at-nosub-stub-a` with the valid token
- **Then** the answers are (1) `404`, (2) `413`, (3) `401`, (4) `404` — from the Inbound Auth
  Proxy — and (5) `400` `modeNotAllowedForEndpointType`, (6) `405` — from agentgateway (`02`
  FR-179, Q-43 resolved r6; (6) per `06` I-06-29, proposed, V-32) — and (7) `404` (proxy); the
  `404` bodies of (1), (4) and (7) are byte-identical (apart from request ids); none starts a run;
  each rejection is logged and counted with its reason by the component that issued it.

#### AC-ENDPOINT-34 One caller identity per Endpoint; callers of an Endpoint share it
*Trace:* FR-192, FR-172, FR-173, UC-23 (postcondition), UC-22 (postcondition), UC-10 (postcondition), NFR-050, inputs §18.5 · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-10 r6 (`00` §18.5; FR-192, accepted A-04).*
- **Given** `at-beta` subscribed to `ep-open`, `ep-bearer` and `ep-bearer-2`; two independent
  callers `c1` and `c2` (separate `a2a-caller` instances, different source addresses)
- **When** `c1` starts an async task `T1` on `ep-open` and `c2` calls `GetTask` for `T1` on
  `ep-open`; `c1` starts an async task `T2` on `ep-bearer` with `ep-bearer-token` and `c2` calls
  `GetTask` for `T2` on `ep-bearer` with the same token and on `ep-bearer-2` with
  `ep-bearer-2-token`
- **Then** the proxy logs, traces and the identity received by the runtime carry
  `endpoint:ep-open` for both `c1` and `c2` on `ep-open` and `endpoint:ep-bearer` for both on
  `ep-bearer` (no per-caller identity); `c2` retrieves `T1` and `T2` through the Endpoint they were
  created on (shared identity, accepted); MVP-should clause (runtime task ownership): `c2`'s
  `GetTask` for `T2` through `ep-bearer-2` returns no task and no result, so separate Endpoints
  separate callers.

#### AC-ENDPOINT-35 A2A 1.0 only
*Trace:* FR-189, FR-186, FR-180, UI-17, UI-22, UC-22 (step 1, 3), inputs §18.9 · *Priority:* MVP-must · *Verify:* automated e2e + inspection
*New 2026-12-10 r6 (`00` §18.9).*
- **Given** `at-beta` subscribed to `ep-bearer`; the console UI help texts, the OpenAPI document
  and the user documentation shipped with the release
- **When** `a2a-caller` sends `SendMessage`, `SendStreamingMessage`, `GetTask` and `CancelTask`
  with `A2A-Version: 1.0` to the bare Endpoint URL; sends `SendMessage` with
  `configuration.returnImmediately: true` and a push-notification config whose URL is the
  harness's callback receiver; sends a pre-1.0 method name (`message/send`); and the texts are
  searched for A2A method names
- **Then** the four 1.0 methods are served; the push-notification config is accepted and passed
  to the runtime unchanged (MVP-should clause: the callback arrives at the harness receiver
  directly from the runtime, not through the Inbound Auth Proxy); the pre-1.0 method name gets a
  JSON-RPC error (method not found) and starts no run; every A2A method name in the console texts
  and documents is an A2A 1.0 name (`SendMessage`, `SendStreamingMessage`, `GetTask`,
  `CancelTask`, `configuration.returnImmediately`) — none of `message/send`, `message/stream`,
  `tasks/get`, `tasks/cancel` or "blocking" occurs.

---

## 6. Permission matrix row coverage (spec §5)

Revised 2026-12-10 r2 for the current spec §5 matrix (57 rows: contains relations; Endpoint kind
and Worker subscribe/unsubscribe rows added; "Worker invoke Runtime Agent" and the Worker harness
row withdrawn). Columns: **A** = admin, **U0** = user with the governing flag unset, **U1** =
user with the flag set. All listed ACs are automated e2e and use direct API calls plus UI checks.
For relate-edit rows the governing flag is adminRelate on the **containing** object. *Revised
2026-12-10 r6:* for create rows the governing flag is the **configured** kind default adminEdit
(spec §5, FR-145); U0 for the kinds whose shipped default is adminEdit set (rows 21, 28, 35, 42,
50) is exercised with install variant K or changed defaults (AC-PERM-32); U1 for Worker and Prompt
create (rows 1, 14) is the inverse case (a configured adminEdit default on Worker/Prompt), covered
by the same parameterised AC-PERM-32 run with variant K extended to Prompt. Endpoint rows follow
the same rules as every other kind (`00` §18.6).

| # | Kind | Action | A | U0 | U1 |
|---|---|---|---|---|---|
| 1 | Worker | create | AC-PERM-01, AC-AUTH-10 | AC-PERM-04, AC-WORKER-01 | AC-PERM-32 (configured default set) |
| 2 | Worker | read | AC-PERM-07 | AC-PERM-07 | AC-PERM-07 |
| 3 | Worker | update | AC-PERM-08 | AC-PERM-08, AC-AUTH-07 | AC-PERM-08, AC-PERM-19 |
| 4 | Worker | delete | AC-PERM-09 | AC-PERM-09, AC-AUTH-07 | AC-PERM-09 |
| 5 | Worker | delete with adminRelate set | AC-PERM-20 | — | AC-PERM-20 |
| 6 | Worker | connect (no effect) | AC-PERM-21 | AC-PERM-21 | AC-PERM-21 (no effect verified) |
| 7 | Worker | relate-edit (chain, Model, Connection, GitRepository, Endpoint subscription lists) | AC-PERM-15 | AC-PERM-10, AC-PERM-30, AC-PERM-31, AC-PROMPT-06 | AC-PERM-15 |
| 8 | Worker | invoke Runtime Agent | Withdrawn (2026-12-10: the console does not invoke agents) | — | — |
| 9 | Worker | view Endpoint URLs | AC-INVOKE-13 | AC-INVOKE-13 | AC-INVOKE-13 (`at-locked`) |
| 10 | Worker | (harness row) | Withdrawn (2026-12-10 r2: one harness for all Workers, FR-077) | — | — |
| 11 | Worker | subscribe to an Endpoint | AC-ENDPOINT-20, AC-ENDPOINT-21 | AC-ENDPOINT-08, AC-ENDPOINT-20, AC-PERM-10 | AC-ENDPOINT-20 (Endpoint adminConnect), AC-ENDPOINT-21, AC-PERM-15 (Worker adminRelate) |
| 12 | Worker | unsubscribe from an Endpoint | AC-ENDPOINT-21 | AC-ENDPOINT-08, AC-ENDPOINT-20 | AC-ENDPOINT-21, AC-PERM-15 |
| 13 | Worker | change flags | AC-PERM-06 | AC-PERM-05 | AC-PERM-05 |
| 14 | Prompt | create | AC-PERM-01 | AC-PERM-04, AC-PROMPT-01 | AC-PERM-32 (configured default set) |
| 15 | Prompt | read | AC-PERM-07 | AC-PERM-07 | AC-PERM-07 |
| 16 | Prompt | update | AC-PERM-08 | AC-PERM-08, AC-PROMPT-04 | AC-PERM-08 |
| 17 | Prompt | delete (if unreferenced) | AC-PERM-09 | AC-PERM-09 | AC-PERM-09 |
| 18 | Prompt | connect (add to a Worker chain) | AC-PERM-10 | AC-PERM-10 | AC-PERM-10, AC-PERM-31 |
| 19 | Prompt | relate-edit (— contains nothing) | AC-PERM-30 | AC-PERM-30 | AC-PERM-30 (no effect verified) |
| 20 | Prompt | change flags | AC-PERM-06 | AC-PERM-05 | AC-PERM-05 |
| 21 | Model | create | AC-PERM-01, AC-MODEL-01, AC-MODEL-15 | AC-PERM-32 (configured default unset) | AC-PERM-03, AC-PERM-32 |
| 22 | Model | read | AC-PERM-07 | AC-PERM-07 | AC-PERM-07 |
| 23 | Model | update | AC-PERM-08, AC-MODEL-04 | AC-PERM-08 (`stub-open`) | AC-PERM-08 |
| 24 | Model | delete (if unreferenced) | AC-PERM-09 | AC-PERM-09 | AC-PERM-09 |
| 25 | Model | connect (attach to a Worker) | AC-PERM-10 | AC-PERM-10, AC-PERM-12 | AC-PERM-10, AC-PERM-12, AC-PERM-13, AC-PERM-31 |
| 26 | Model | relate-edit (inference Credential) | AC-PERM-16 | AC-PERM-11 (`stub-open`), AC-PERM-16 (token limit) | AC-PERM-16 |
| 27 | Model | change flags | AC-PERM-06 | AC-PERM-05 | AC-PERM-05 |
| 28 | Connection | create | AC-PERM-01 | AC-PERM-32 (configured default unset) | AC-PERM-03, AC-PERM-32 |
| 29 | Connection | read | AC-PERM-07 | AC-PERM-07 | AC-PERM-07 |
| 30 | Connection | update (rules) | AC-PERM-08, AC-EGRESS-13 | AC-PERM-08 (`echo-userconn`) | AC-PERM-08 |
| 31 | Connection | delete (if unreferenced) | AC-PERM-09 | AC-PERM-09 | AC-PERM-09 |
| 32 | Connection | connect (attach to a Worker) | AC-PERM-10 | AC-PERM-10 | AC-PERM-10 |
| 33 | Connection | relate-edit (Credential bindings) | AC-PERM-16 | AC-PERM-11, AC-PERM-24, AC-PERM-30, AC-PERM-31 | AC-PERM-16 |
| 34 | Connection | change flags | AC-PERM-06 | AC-PERM-05 | AC-PERM-05 |
| 35 | GitRepository | create | AC-PERM-01, AC-GITREPO-14 | AC-PERM-32 (configured default unset) | AC-PERM-03, AC-PERM-32 |
| 36 | GitRepository | read | AC-PERM-07 | AC-PERM-07 | AC-PERM-07 |
| 37 | GitRepository | update | AC-PERM-08 | AC-PERM-08 (`gh-test-open`) | AC-PERM-08 |
| 38 | GitRepository | delete (if unreferenced) | AC-PERM-09 | AC-PERM-09 | AC-PERM-09 |
| 39 | GitRepository | connect (attach to a Worker) | AC-PERM-10 | AC-PERM-10 | AC-PERM-10 |
| 40 | GitRepository | relate-edit (Credential bindings) | AC-PERM-16 | AC-PERM-16 (copy of `gh-test-open`) | AC-PERM-16 (`gh-test-open-rel`) |
| 41 | GitRepository | change flags | AC-PERM-06 | AC-PERM-05 | AC-PERM-05 |
| 42 | Endpoint | create (configured kind default adminEdit) | AC-PERM-01, AC-ENDPOINT-01, AC-ENDPOINT-02, AC-ENDPOINT-03 | AC-PERM-32 (configured default unset) | AC-PERM-03, AC-ENDPOINT-05 |
| 43 | Endpoint | read (incl. subscribers and URLs) | AC-PERM-07, AC-ENDPOINT-19 | AC-PERM-07, AC-ENDPOINT-05 | AC-PERM-07, AC-ENDPOINT-05, AC-ENDPOINT-19 |
| 44 | Endpoint | update (type, description, signature settings, external-system URL) | AC-PERM-08, AC-ENDPOINT-24 | AC-PERM-08, AC-ENDPOINT-05 (`ep-user`) | AC-PERM-08, AC-ENDPOINT-05 |
| 45 | Endpoint | enable / disable (`internal` / `external`) | AC-ENDPOINT-06, AC-ENDPOINT-07 | AC-ENDPOINT-05 (`ep-user`) | AC-ENDPOINT-05 |
| 46 | Endpoint | delete (if no Worker subscribes) | AC-PERM-09, AC-ENDPOINT-23 | AC-PERM-09, AC-ENDPOINT-05 | AC-PERM-09, AC-ENDPOINT-05 |
| 47 | Endpoint | connect (subscribe a Worker to it) | AC-ENDPOINT-20 | AC-ENDPOINT-20, AC-PERM-10 | AC-ENDPOINT-20, AC-PERM-10 |
| 48 | Endpoint | relate-edit (Credential reference) | AC-PERM-16, AC-ENDPOINT-22 | AC-ENDPOINT-22 (`ep-user`) | AC-PERM-16, AC-ENDPOINT-22 (`ep-user-rel`) |
| 49 | Endpoint | change flags | AC-PERM-06 | AC-PERM-05 (`ep-user`) | AC-PERM-05 |
| 50 | Credential | create | AC-PERM-01, AC-CRED-01, AC-CRED-02, AC-CRED-21 | AC-PERM-32 (configured default unset) | AC-PERM-03, AC-PERM-32 |
| 51 | Credential | read metadata | AC-PERM-07 | AC-PERM-07, AC-PERM-23 | AC-PERM-07, AC-PERM-23 |
| 52 | Credential | view secret value | AC-PERM-23, AC-CRED-12, AC-CRED-16 | AC-PERM-23, AC-PERM-24, AC-CRED-16 | AC-PERM-23, AC-PERM-25, AC-CRED-16 |
| 53 | Credential | update / rotate value | AC-CRED-07, AC-CRED-09, AC-CRED-17 | AC-PERM-24 | AC-PERM-08, AC-PERM-25 |
| 54 | Credential | delete (if unreferenced) | AC-PERM-09, AC-DEL-05, AC-CRED-19 | AC-PERM-09, AC-PERM-24 | AC-PERM-09 |
| 55 | Credential | connect (bind to Model/Connection/GitRepository/Endpoint) | AC-PERM-11, AC-ENDPOINT-22 | AC-PERM-11, AC-ENDPOINT-22 | AC-PERM-11, AC-PERM-31, AC-ENDPOINT-22 |
| 56 | Credential | relate-edit (— contains nothing) | AC-PERM-30 | AC-PERM-30 | AC-PERM-30 (no effect verified) |
| 57 | Credential | change flags | AC-PERM-06, AC-PERM-25 | AC-PERM-05 | AC-PERM-05 |

57 rows, 55 active (rows 8 and 10 withdrawn). Rows 6, 19 and 56 are "no effect" rows in spec §5;
they are covered by tests that prove the flag has no effect. Since r6 all create rows are governed
by the configured kind default (FR-012, FR-145) and every column of them is applicable; the
Endpoint rows (42–49) are decided like those of every other kind (`00` §18.6), as are the
subscription rules (rows 11, 12, 47; FR-177).

Cross-cutting permission rules: admin-only creation of kinds whose configured default is adminEdit
→ AC-PERM-03, AC-PERM-32, AC-ENDPOINT-05; only admin changes flags → AC-PERM-05/06; UI checkboxes next to Save greyed for
users → AC-PERM-26; server-side enforcement and reasons → AC-PERM-27; composite checks (FR-019) →
AC-PERM-15, AC-PERM-19, AC-PERM-31, AC-ENDPOINT-20, AC-ENDPOINT-21; contains-relation rule
(container's adminRelate governs its lists, contained object's adminConnect governs adding) →
AC-PERM-15, AC-PERM-16, AC-PERM-30, AC-PERM-31, AC-ENDPOINT-20…22. Invocation modes are not a
permission (spec §5 note 4) → AC-ENDPOINT-14.

---

## 7. Traceability matrix (spec ID → AC IDs)

Generated by script (regenerated 2026-12-10 r6) from the *Trace* lines of the active ACs of §5
(withdrawn ACs carry no Trace line). Every UC, FR, NFR and UI requirement of `02-spec.md` appears
(incl. the r6 additions FR-047, FR-056, FR-106, FR-145, FR-188…FR-192); IDs withdrawn in `02` are
marked and are traced by no active AC; uncovered active IDs (FR-042, FR-114) are explained in §8.
The script also checks that every AC ID referenced in this document exists, that every traced ID
exists in `02`, and that no active AC relies on a withdrawn AC (references in "replaces …"
provenance notes excepted), and it produces the inventory of §5.0.

#### UC

| ID | AC IDs |
|---|---|
| UC-1 | AC-INST-01, AC-INST-03, AC-INST-05, AC-INST-06, AC-INST-07, AC-INST-12, AC-AUTH-04 |
| UC-2 | AC-PERM-01, AC-CRED-01, AC-CRED-02, AC-CRED-03, AC-CRED-04, AC-CRED-05, AC-CRED-20, AC-CRED-21, AC-GITOPS-05 |
| UC-3 | AC-PERM-01, AC-PERM-02, AC-CRED-22, AC-MODEL-01, AC-MODEL-02, AC-MODEL-09, AC-MODEL-13, AC-MODEL-14, AC-MODEL-15, AC-MODEL-16, AC-MODEL-17 |
| UC-4 | AC-CRED-22, AC-EGRESS-11, AC-EGRESS-12, AC-EGRESS-16 |
| UC-5 | AC-CRED-22, AC-GITREPO-02, AC-GITREPO-11, AC-GITREPO-14 |
| UC-6 | AC-PERM-01, AC-PERM-04, AC-PROMPT-01, AC-PROMPT-02, AC-PROMPT-03 |
| UC-7 | AC-PERM-04, AC-PERM-10, AC-PERM-13, AC-PROMPT-05, AC-WORKER-01, AC-WORKER-05, AC-WORKER-13, AC-WORKER-20, AC-WORKER-21, AC-INVOKE-13 |
| UC-8 | AC-WORKER-06, AC-WORKER-08, AC-WORKER-09 |
| UC-9 | Withdrawn in `02`; no active AC |
| UC-10 | AC-INST-10, AC-OBS-02, AC-AUDIT-09, AC-ENDPOINT-08, AC-ENDPOINT-10, AC-ENDPOINT-11, AC-ENDPOINT-14, AC-ENDPOINT-15, AC-ENDPOINT-17, AC-ENDPOINT-26, AC-ENDPOINT-27, AC-ENDPOINT-30, AC-ENDPOINT-31, AC-ENDPOINT-32, AC-ENDPOINT-33, AC-ENDPOINT-34 |
| UC-11 | AC-PERM-06, AC-PERM-12, AC-PERM-28 |
| UC-12 | AC-PERM-03, AC-PERM-05, AC-PERM-07, AC-PERM-08, AC-PERM-10, AC-PERM-15, AC-PERM-23, AC-PERM-27, AC-PERM-32, AC-CRED-16, AC-AUDIT-05, AC-ENDPOINT-05 |
| UC-13 | AC-AUTH-07, AC-PERM-20, AC-DEL-01, AC-DEL-02 |
| UC-14 | AC-CRED-05, AC-CRED-07, AC-CRED-08, AC-CRED-09, AC-CRED-10, AC-CRED-17, AC-CRED-18, AC-AUDIT-03, AC-ENDPOINT-16, AC-ENDPOINT-24 |
| UC-15 | AC-OBS-01, AC-OBS-03, AC-OBS-06, AC-OBS-07 |
| UC-16 | AC-PERM-02, AC-PERM-16, AC-PERM-24, AC-PERM-25, AC-PERM-30 |
| UC-17 | AC-PROMPT-04 |
| UC-18 | AC-WORKER-06, AC-INVOKE-13, AC-INVOKE-14, AC-INVOKE-15, AC-INVOKE-23, AC-ENDPOINT-07, AC-ENDPOINT-15 |
| UC-19 | AC-PERM-01, AC-PERM-32, AC-CRED-22, AC-ENDPOINT-01, AC-ENDPOINT-02, AC-ENDPOINT-03, AC-ENDPOINT-04, AC-ENDPOINT-06, AC-ENDPOINT-16, AC-ENDPOINT-18, AC-ENDPOINT-19, AC-ENDPOINT-24, AC-ENDPOINT-29 |
| UC-20 | AC-ENDPOINT-05, AC-ENDPOINT-06, AC-ENDPOINT-07, AC-ENDPOINT-23 |
| UC-21 | AC-PERM-15, AC-ENDPOINT-07, AC-ENDPOINT-08, AC-ENDPOINT-09, AC-ENDPOINT-20, AC-ENDPOINT-21, AC-ENDPOINT-24 |
| UC-22 | AC-INST-10, AC-INVOKE-15, AC-INVOKE-16, AC-INVOKE-17, AC-INVOKE-20, AC-AUDIT-09, AC-ENDPOINT-08, AC-ENDPOINT-12, AC-ENDPOINT-14, AC-ENDPOINT-15, AC-ENDPOINT-17, AC-ENDPOINT-26, AC-ENDPOINT-27, AC-ENDPOINT-31, AC-ENDPOINT-32, AC-ENDPOINT-33, AC-ENDPOINT-34, AC-ENDPOINT-35 |
| UC-23 | AC-AUDIT-09, AC-ENDPOINT-08, AC-ENDPOINT-13, AC-ENDPOINT-14, AC-ENDPOINT-15, AC-ENDPOINT-26, AC-ENDPOINT-27, AC-ENDPOINT-28, AC-ENDPOINT-31, AC-ENDPOINT-32, AC-ENDPOINT-33, AC-ENDPOINT-34 |

#### FR

| ID | AC IDs |
|---|---|
| FR-001 | AC-AUTH-01, AC-AUTH-02, AC-AUTH-06 |
| FR-002 | AC-AUTH-03, AC-AUTH-04, AC-AUTH-05 |
| FR-003 | AC-AUTH-10 |
| FR-004 | AC-AUTH-07, AC-GITOPS-01 |
| FR-005 | AC-PERM-27, AC-GITOPS-13 |
| FR-010 | AC-PERM-05, AC-PERM-06, AC-PERM-26, AC-ENDPOINT-05 |
| FR-011 | AC-PERM-01, AC-PERM-02, AC-PERM-04, AC-PERM-32, AC-ENDPOINT-05 |
| FR-012 | AC-PERM-03, AC-PERM-04, AC-PERM-32, AC-ENDPOINT-05 |
| FR-013 | AC-PERM-07 |
| FR-014 | AC-PERM-08, AC-PERM-09, AC-ENDPOINT-05 |
| FR-015 | AC-PERM-10, AC-PERM-11, AC-PERM-12, AC-PERM-13, AC-PERM-21, AC-PERM-31, AC-ENDPOINT-20, AC-ENDPOINT-22 |
| FR-016 | AC-PERM-23, AC-PERM-24, AC-PERM-25, AC-CRED-12, AC-CRED-16 |
| FR-017 | AC-PERM-15, AC-PERM-16, AC-PERM-30, AC-PERM-31, AC-ENDPOINT-21, AC-ENDPOINT-22 |
| FR-018 | AC-PERM-15, AC-PERM-16, AC-PERM-30 |
| FR-019 | AC-PERM-15, AC-PERM-19, AC-PERM-31, AC-ENDPOINT-20, AC-ENDPOINT-21 |
| FR-020 | AC-PERM-15, AC-PERM-16 |
| FR-021 | AC-PERM-09, AC-PERM-20 |
| FR-022 | AC-PERM-08, AC-MODEL-04, AC-WORKER-10 |
| FR-023 | AC-PERM-05, AC-PERM-27, AC-UI-03 |
| FR-030 | AC-CRED-03, AC-MODEL-02, AC-MODEL-15, AC-PROMPT-03, AC-WORKER-02, AC-WORKER-03, AC-ENDPOINT-04 |
| FR-031 | AC-PERM-09, AC-DEL-03, AC-DEL-04, AC-ENDPOINT-23 |
| FR-032 | AC-WORKER-04 |
| FR-033 | AC-UI-06 |
| FR-034 | AC-WORKER-12, AC-UI-03 |
| FR-035 | AC-MODEL-02, AC-WORKER-13, AC-ENDPOINT-04 |
| FR-040 | AC-CRED-01, AC-CRED-02, AC-CRED-05, AC-CRED-15, AC-CRED-21 |
| FR-041 | AC-PERM-23, AC-CRED-01, AC-CRED-12, AC-CRED-13, AC-NFR-01 |
| FR-042 | **not covered** (see §8) |
| FR-043 | AC-CRED-04, AC-CRED-09, AC-CRED-21, AC-CRED-22, AC-ENDPOINT-02, AC-ENDPOINT-03 |
| FR-044 | AC-PERM-24, AC-CRED-07, AC-CRED-08, AC-CRED-09, AC-CRED-10, AC-CRED-17 |
| FR-045 | AC-CRED-19, AC-DEL-03, AC-DEL-05 |
| FR-046 | AC-CRED-01, AC-CRED-02, AC-CRED-16, AC-CRED-17, AC-CRED-20, AC-AUDIT-03 |
| FR-047 | AC-CRED-22, AC-MODEL-01, AC-ENDPOINT-02, AC-ENDPOINT-03, AC-ENDPOINT-18 |
| FR-050 | AC-MODEL-01, AC-MODEL-02, AC-MODEL-08, AC-MODEL-13, AC-MODEL-14, AC-MODEL-15, AC-MODEL-16 |
| FR-051 | AC-MODEL-01, AC-MODEL-08, AC-MODEL-15 |
| FR-052 | AC-MODEL-04, AC-MODEL-14, AC-MODEL-16 |
| FR-053 | AC-CRED-08, AC-MODEL-06, AC-MODEL-07, AC-MODEL-18 |
| FR-054 | AC-MODEL-08, AC-MODEL-14, AC-MODEL-16 |
| FR-055 | Withdrawn in `02`; no active AC |
| FR-056 | AC-INST-04, AC-MODEL-01, AC-MODEL-02, AC-MODEL-13, AC-MODEL-16, AC-MODEL-17 |
| FR-060 | AC-PROMPT-01, AC-PROMPT-02 |
| FR-061 | AC-PROMPT-10, AC-PROMPT-11 |
| FR-062 | AC-PROMPT-05, AC-PROMPT-06 |
| FR-063 | AC-PROMPT-05, AC-PROMPT-10, AC-GITREPO-03 |
| FR-064 | AC-PROMPT-08 |
| FR-065 | AC-PROMPT-07, AC-NFR-07 |
| FR-066 | AC-PROMPT-04 |
| FR-067 | AC-PROMPT-09 |
| FR-070 | AC-WORKER-01, AC-WORKER-11, AC-WORKER-15, AC-WORKER-17, AC-WORKER-20, AC-WORKER-21, AC-INVOKE-20, AC-NEUT-05 |
| FR-071 | AC-WORKER-01, AC-WORKER-15, AC-WORKER-21, AC-ENDPOINT-09 |
| FR-072 | AC-MODEL-03, AC-WORKER-05 |
| FR-073 | AC-WORKER-06, AC-WORKER-09 |
| FR-074 | AC-WORKER-07, AC-WORKER-08, AC-WORKER-09, AC-WORKER-10, AC-EGRESS-14, AC-GITREPO-04 |
| FR-075 | AC-WORKER-01, AC-WORKER-14 |
| FR-076 | AC-DEL-01 |
| FR-077 | AC-WORKER-15, AC-GITREPO-13, AC-NEUT-05 |
| FR-078 | AC-INVOKE-13, AC-INVOKE-23 |
| FR-079 | AC-WORKER-17, AC-WORKER-18, AC-WORKER-19, AC-NEUT-05 |
| FR-080 | Withdrawn in `02`; no active AC |
| FR-081 | Withdrawn in `02`; no active AC |
| FR-082 | Withdrawn in `02`; no active AC |
| FR-083 | Withdrawn in `02`; no active AC |
| FR-084 | Withdrawn in `02`; no active AC |
| FR-085 | Withdrawn in `02`; no active AC |
| FR-086 | Withdrawn in `02`; no active AC |
| FR-087 | Withdrawn in `02`; no active AC |
| FR-088 | AC-INST-12, AC-INVOKE-15, AC-INVOKE-16, AC-INVOKE-17, AC-INVOKE-21, AC-ENDPOINT-15, AC-ENDPOINT-25, AC-ENDPOINT-31 |
| FR-089 | Withdrawn in `02`; no active AC |
| FR-090 | AC-EGRESS-01, AC-EGRESS-11, AC-EGRESS-15, AC-EGRESS-16 |
| FR-091 | AC-MODEL-07, AC-MODEL-18, AC-EGRESS-02, AC-EGRESS-04, AC-EGRESS-05, AC-EGRESS-07, AC-EGRESS-14, AC-EGRESS-17, AC-GITREPO-15, AC-OBS-03, AC-NFR-12 |
| FR-092 | AC-EGRESS-01, AC-EGRESS-02, AC-EGRESS-03, AC-EGRESS-09 |
| FR-093 | AC-EGRESS-06, AC-EGRESS-10 |
| FR-094 | AC-MODEL-06, AC-EGRESS-01, AC-EGRESS-06, AC-EGRESS-08, AC-EGRESS-17, AC-GITREPO-09, AC-GITREPO-15 |
| FR-095 | Withdrawn in `02`; no active AC |
| FR-096 | Withdrawn in `02`; no active AC |
| FR-097 | Withdrawn in `02`; no active AC |
| FR-098 | Withdrawn in `02`; no active AC |
| FR-099 | Withdrawn in `02`; no active AC |
| FR-100 | Withdrawn in `02`; no active AC |
| FR-101 | AC-EGRESS-13 |
| FR-102 | AC-GITREPO-03, AC-GITREPO-13 |
| FR-103 | AC-INST-04, AC-WORKER-15, AC-GITREPO-13 |
| FR-104 | Withdrawn in `02`; no active AC |
| FR-105 | AC-WORKER-11, AC-EGRESS-16 |
| FR-106 | AC-EGRESS-07, AC-EGRESS-17 |
| FR-110 | AC-GITREPO-02, AC-GITREPO-14, AC-GITREPO-15 |
| FR-111 | AC-PERM-10, AC-WORKER-11, AC-GITREPO-14 |
| FR-112 | AC-GITREPO-03, AC-GITREPO-04, AC-GITREPO-09, AC-GITREPO-10, AC-GITREPO-13, AC-GITREPO-15 |
| FR-113 | AC-GITREPO-11, AC-GITREPO-15 |
| FR-114 | **not covered** (see §8) |
| FR-120 | Withdrawn in `02`; no active AC |
| FR-121 | Withdrawn in `02`; no active AC |
| FR-130 | AC-CRED-01, AC-INVOKE-12, AC-GITOPS-05, AC-GITOPS-08, AC-GITOPS-09, AC-GITOPS-10, AC-GITOPS-11, AC-GITOPS-12, AC-NEUT-01, AC-NFR-08 |
| FR-131 | AC-GITOPS-01, AC-GITOPS-05, AC-GITOPS-06, AC-NFR-09 |
| FR-132 | AC-CRED-13, AC-CRED-14, AC-EGRESS-17 |
| FR-133 | AC-GITOPS-04, AC-GITOPS-11, AC-NFR-04 |
| FR-134 | AC-CRED-15, AC-WORKER-14, AC-GITOPS-02, AC-GITOPS-03, AC-GITOPS-04, AC-GITOPS-12 |
| FR-135 | AC-INST-07, AC-GITOPS-06, AC-GITOPS-07, AC-GITOPS-11, AC-GITOPS-13 |
| FR-136 | AC-GITOPS-10, AC-NEUT-01, AC-NEUT-04 |
| FR-137 | AC-NEUT-06 |
| FR-140 | AC-INST-01, AC-INST-02, AC-INST-08 |
| FR-141 | AC-INST-01, AC-INST-04, AC-INST-09, AC-INST-12, AC-WORKER-15, AC-INVOKE-14, AC-INVOKE-23, AC-GITOPS-09, AC-ENDPOINT-06 |
| FR-142 | AC-INST-01, AC-WORKER-19, AC-NEUT-05 |
| FR-143 | AC-INST-10 |
| FR-144 | AC-INST-03, AC-INST-04, AC-INST-05 |
| FR-145 | AC-INST-04, AC-PERM-01, AC-PERM-03, AC-PERM-26, AC-PERM-32, AC-ENDPOINT-05, AC-ENDPOINT-18, AC-ENDPOINT-29 |
| FR-150 | AC-OBS-01, AC-OBS-09 |
| FR-151 | AC-OBS-01, AC-OBS-02, AC-ENDPOINT-10 |
| FR-152 | AC-OBS-04 |
| FR-153 | AC-EGRESS-02, AC-OBS-01, AC-OBS-03, AC-OBS-05 |
| FR-154 | AC-INVOKE-12, AC-OBS-06 |
| FR-155 | AC-OBS-08, AC-NFR-01 |
| FR-160 | AC-INVOKE-12, AC-AUDIT-01, AC-AUDIT-02, AC-AUDIT-03, AC-AUDIT-05, AC-AUDIT-06, AC-AUDIT-09 |
| FR-161 | AC-AUDIT-01, AC-AUDIT-03 |
| FR-162 | AC-AUDIT-01, AC-AUDIT-07 |
| FR-170 | AC-ENDPOINT-01, AC-ENDPOINT-02, AC-ENDPOINT-03, AC-ENDPOINT-18 |
| FR-171 | AC-ENDPOINT-04, AC-ENDPOINT-18 |
| FR-172 | AC-INVOKE-15, AC-ENDPOINT-01, AC-ENDPOINT-02, AC-ENDPOINT-03, AC-ENDPOINT-10, AC-ENDPOINT-11, AC-ENDPOINT-12, AC-ENDPOINT-13, AC-ENDPOINT-14, AC-ENDPOINT-18, AC-ENDPOINT-30, AC-ENDPOINT-31, AC-ENDPOINT-32, AC-ENDPOINT-34 |
| FR-173 | AC-CRED-22, AC-ENDPOINT-02, AC-ENDPOINT-03, AC-ENDPOINT-04, AC-ENDPOINT-16, AC-ENDPOINT-34 |
| FR-174 | AC-PERM-32, AC-INVOKE-23, AC-ENDPOINT-06, AC-ENDPOINT-07, AC-ENDPOINT-18, AC-ENDPOINT-29 |
| FR-175 | AC-INVOKE-13, AC-INVOKE-14, AC-ENDPOINT-09, AC-ENDPOINT-15, AC-ENDPOINT-19 |
| FR-176 | AC-INST-10, AC-ENDPOINT-06, AC-ENDPOINT-07, AC-ENDPOINT-19 |
| FR-177 | AC-PERM-10, AC-PERM-15, AC-WORKER-10, AC-WORKER-11, AC-ENDPOINT-08, AC-ENDPOINT-16, AC-ENDPOINT-20, AC-ENDPOINT-21 |
| FR-178 | AC-ENDPOINT-08, AC-ENDPOINT-09 |
| FR-179 | AC-ENDPOINT-07, AC-ENDPOINT-08, AC-ENDPOINT-11, AC-ENDPOINT-12, AC-ENDPOINT-14, AC-ENDPOINT-17, AC-ENDPOINT-26, AC-ENDPOINT-30, AC-ENDPOINT-33 |
| FR-180 | AC-INVOKE-13, AC-INVOKE-15, AC-INVOKE-16, AC-INVOKE-17, AC-ENDPOINT-10, AC-ENDPOINT-13, AC-ENDPOINT-14, AC-ENDPOINT-30, AC-ENDPOINT-35 |
| FR-181 | AC-CRED-09, AC-ENDPOINT-24 |
| FR-182 | AC-AUTH-02, AC-INVOKE-12, AC-ENDPOINT-25 |
| FR-183 | AC-DEL-03, AC-ENDPOINT-23 |
| FR-184 | AC-PERM-16, AC-ENDPOINT-22 |
| FR-185 | AC-INST-01, AC-INST-12, AC-NEUT-02, AC-ENDPOINT-25 |
| FR-186 | AC-WORKER-11, AC-WORKER-20, AC-INVOKE-13, AC-INVOKE-15, AC-INVOKE-16, AC-INVOKE-17, AC-ENDPOINT-01, AC-ENDPOINT-02, AC-ENDPOINT-03, AC-ENDPOINT-10, AC-ENDPOINT-13, AC-ENDPOINT-14, AC-ENDPOINT-18, AC-ENDPOINT-19, AC-ENDPOINT-30, AC-ENDPOINT-33, AC-ENDPOINT-35 |
| FR-187 | AC-INVOKE-13, AC-INVOKE-16, AC-ENDPOINT-15, AC-ENDPOINT-31 |
| FR-188 | AC-INST-12, AC-ENDPOINT-31 |
| FR-189 | AC-INVOKE-13, AC-INVOKE-15, AC-INVOKE-16, AC-INVOKE-17, AC-ENDPOINT-13, AC-ENDPOINT-14, AC-ENDPOINT-15, AC-ENDPOINT-19, AC-ENDPOINT-35 |
| FR-190 | AC-ENDPOINT-26, AC-ENDPOINT-33 |
| FR-191 | AC-NFR-01, AC-ENDPOINT-32 |
| FR-192 | AC-ENDPOINT-10, AC-ENDPOINT-13, AC-ENDPOINT-32, AC-ENDPOINT-34 |

#### NFR

| ID | AC IDs |
|---|---|
| NFR-001 | AC-INST-02, AC-CRED-12, AC-CRED-13, AC-EGRESS-08, AC-EGRESS-17, AC-NFR-01, AC-ENDPOINT-32 |
| NFR-002 | AC-PERM-23, AC-NFR-01 |
| NFR-003 | AC-MODEL-06, AC-MODEL-18, AC-EGRESS-01, AC-EGRESS-04, AC-EGRESS-05, AC-EGRESS-08, AC-EGRESS-17, AC-INVOKE-21, AC-NFR-12, AC-ENDPOINT-31 |
| NFR-004 | AC-INST-10, AC-AUTH-09 |
| NFR-005 | AC-AUDIT-09, AC-ENDPOINT-11, AC-ENDPOINT-12, AC-ENDPOINT-28 |
| NFR-006 | AC-INST-02, AC-INST-11 |
| NFR-007 | AC-PERM-29, AC-NFR-13 |
| NFR-008 | AC-AUTH-08 |
| NFR-010 | AC-NEUT-01, AC-NEUT-02, AC-NEUT-03 |
| NFR-011 | AC-WORKER-19, AC-NEUT-04, AC-NEUT-05, AC-NEUT-06 |
| NFR-012 | AC-NEUT-05 |
| NFR-020 | AC-OBS-01, AC-OBS-09 |
| NFR-021 | AC-INST-01, AC-OBS-05 |
| NFR-030 | AC-INST-07, AC-GITOPS-08, AC-NFR-08, AC-NFR-09 |
| NFR-031 | AC-NFR-10, AC-NFR-11, AC-ENDPOINT-25 |
| NFR-040 | AC-NFR-02 |
| NFR-041 | AC-NFR-03 |
| NFR-042 | AC-NFR-04 |
| NFR-043 | Withdrawn in `02`; no active AC |
| NFR-044 | AC-NFR-06, AC-ENDPOINT-10 |
| NFR-045 | AC-NFR-07 |
| NFR-050 | AC-GITOPS-01, AC-AUDIT-05, AC-AUDIT-07, AC-AUDIT-09, AC-ENDPOINT-34 |
| NFR-051 | AC-AUDIT-08 |
| NFR-060 | Withdrawn in `02`; no active AC |

#### UI

| ID | AC IDs |
|---|---|
| UI-1 | AC-AUTH-03, AC-INVOKE-12, AC-UI-01 |
| UI-2 | AC-PERM-03, AC-UI-02, AC-ENDPOINT-19 |
| UI-3 | AC-PERM-01, AC-PERM-05, AC-PERM-26, AC-PERM-32 |
| UI-4 | AC-PERM-08 |
| UI-5 | AC-PERM-10, AC-PERM-12, AC-ENDPOINT-20 |
| UI-6 | AC-PERM-15, AC-PERM-16, AC-PERM-30, AC-ENDPOINT-21 |
| UI-7 | AC-PROMPT-06, AC-PROMPT-07, AC-WORKER-01, AC-WORKER-02, AC-WORKER-11, AC-WORKER-15, AC-WORKER-18, AC-WORKER-20, AC-WORKER-21, AC-GITREPO-03, AC-ENDPOINT-20 |
| UI-8 | AC-PROMPT-08, AC-WORKER-06, AC-UI-05 |
| UI-9 | AC-WORKER-01, AC-GITOPS-02, AC-GITOPS-03 |
| UI-10 | Withdrawn in `02`; no active AC |
| UI-11 | AC-OBS-06 |
| UI-12 | AC-PERM-23, AC-CRED-09, AC-CRED-12, AC-CRED-16, AC-CRED-21, AC-CRED-22 |
| UI-13 | Withdrawn in `02`; no active AC |
| UI-14 | AC-PERM-27, AC-WORKER-12, AC-UI-03 |
| UI-15 | AC-DEL-01, AC-DEL-03, AC-ENDPOINT-23 |
| UI-16 | AC-UI-04 |
| UI-17 | AC-WORKER-06, AC-INVOKE-13, AC-INVOKE-14, AC-INVOKE-23, AC-ENDPOINT-30, AC-ENDPOINT-35 |
| UI-18 | AC-GITREPO-11 |
| UI-19 | AC-CRED-22, AC-MODEL-01, AC-MODEL-13 |
| UI-20 | AC-CRED-20 |
| UI-21 | AC-PERM-26, AC-PERM-32, AC-CRED-22, AC-INVOKE-23, AC-ENDPOINT-01, AC-ENDPOINT-02, AC-ENDPOINT-03, AC-ENDPOINT-18, AC-ENDPOINT-29 |
| UI-22 | AC-INVOKE-14, AC-ENDPOINT-06, AC-ENDPOINT-19, AC-ENDPOINT-30, AC-ENDPOINT-35 |

Inputs coverage: every section of `00-inputs.md` §1–§18 is covered through the spec IDs above
(spec §9); inputs §12 ("not yet") is out of scope (§1); inputs §9 is a to-do list and not
acceptance scope (§1, informational note). Inputs-specific checks referenced directly: §1
(AC-EGRESS-01/06), §3 (AC-PERM-*), §4 (AC-WORKER-*), §6 (AC-GITOPS-01, AC-CRED-13), §7
(AC-INST-*), §10 (AC-MODEL-08), §11 (AC-GITREPO-03/10), and the decisions of 2026-12-10:

| `00` decision | AC IDs |
|---|---|
| 13.1 / 14.5 / 15.5 Harness: one harness from Helm, own image with `curl`, `jq` | AC-WORKER-15, AC-GITREPO-13, AC-INST-04; withdrawn AC-WORKER-16 |
| 13.2 MCP tools / Skills in the default AgentTemplate, not console-editable | AC-WORKER-17, AC-WORKER-18, AC-WORKER-19, AC-NEUT-05 |
| 13.3 / 15.4 Effort dropdown (`default` only superseded by 18.1) | AC-MODEL-13, AC-MODEL-14, AC-MODEL-02; withdrawn AC-MODEL-10…12 |
| 13.4 Agent tools | AC-GITREPO-13 (and every egress/git probe) |
| 13.5 Contains relations | AC-PERM-15, AC-PERM-16, AC-PERM-20, AC-PERM-30, AC-PERM-31, AC-ENDPOINT-20…22; withdrawn AC-PERM-14/17/18 |
| 13.6 Console purely for setup; proxy → agentgateway → Runtime Agent | AC-INVOKE-12, AC-INVOKE-15…17, AC-INVOKE-21, AC-ENDPOINT-25, AC-AUTH-02, AC-AUDIT-09, AC-NFR-10/11, AC-OBS-01/02, AC-UI-01; withdrawn AC-INVOKE-01…11, AC-PERM-22, AC-AUDIT-04, AC-NFR-05 |
| 13.7 Endpoint URLs (URL form superseded by 14.1/15.1) | AC-INVOKE-13, AC-INVOKE-14, AC-INVOKE-23 |
| 13.8 Credentials read and written via ESO, incl. pre-existing entries | AC-CRED-01, AC-CRED-02, AC-CRED-16…20, AC-CRED-13; withdrawn AC-CRED-11 |
| 13.9 / 14.2 Write-access reminder, no branch conventions | AC-GITREPO-11, AC-GITREPO-15; withdrawn AC-GITREPO-06, -07, -12 |
| 13.10 404 vs 401 accepted | AC-ENDPOINT-08, AC-ENDPOINT-17 |
| 13.11 ConfigMap storage behind a modular backend | AC-GITOPS-10…13, AC-NEUT-01, AC-NEUT-06 |
| 14.1 Endpoint (types, flags, URL, subscriptions, one Endpoint per token) | AC-ENDPOINT-01…29, AC-EGRESS-16, AC-PERM-01/03/15/16, AC-CRED-09/10, AC-DEL-01/03; withdrawn AC-HOOK-01…17, AC-INVOKE-18/22 |
| 14.2 No catalog of Connection templates | §1 informational note; withdrawn AC-CAT-01…14, AC-NFR-14 |
| 14.3 GitRepository thin shell | AC-GITREPO-02, AC-GITREPO-03, AC-GITREPO-14, AC-GITREPO-15; withdrawn AC-GITREPO-01, -05, -08 |
| 14.4 Inbound Auth Proxy built by this project | AC-INST-01, AC-ENDPOINT-25, AC-NEUT-02 |
| 14.6 Accepted recommendations | AC-PERM-20 (Q-28), AC-PERM-30 (DM-Q-12), AC-CRED-16/17 (Q-29) |
| 15.1 No fan-out; subscription required; `404` | AC-ENDPOINT-08, AC-ENDPOINT-09, AC-ENDPOINT-17, AC-WORKER-06, AC-WORKER-08, AC-DEL-01 |
| 15.2 / 17.1 Modes per Endpoint type, chosen per request; `400 modeNotAllowedForEndpointType` | AC-ENDPOINT-13, AC-ENDPOINT-14, AC-INVOKE-15…17 |
| 15.3 Runtime Agent id; verbatim pass-through (to agentgateway since 18.3) | AC-ENDPOINT-15, AC-INVOKE-14, AC-INVOKE-15 (agent card not exposed in the MVP, `02` Q-44) |
| 16.1 Free-form Model names | AC-MODEL-15, AC-MODEL-08 |
| 16.2 Worker → Models list (`review-alpha`, `review-beta`) | AC-WORKER-21, AC-INVOKE-14 |
| 16.3 No Worker invocation-mode setting | AC-WORKER-20; withdrawn AC-INVOKE-19 |
| 18.1 Effort list per model from the Helm values; `default` sends nothing | AC-MODEL-01, AC-MODEL-02, AC-MODEL-13, AC-MODEL-14, AC-MODEL-16, AC-MODEL-17, AC-INST-04 |
| 18.2 Inference not routed through agentgateway | AC-MODEL-18, AC-MODEL-06, AC-CRED-08, AC-OBS-01 (no LLM-route AC is active) |
| 18.3 Inbound path proxy → agentgateway → kagent; remainder/query to agentgateway only; internal/external proxies, MVP one | AC-ENDPOINT-15, AC-ENDPOINT-31, AC-INST-12, AC-INVOKE-15…17, AC-INVOKE-21 |
| 18.4 Webhooks input-only, async | AC-ENDPOINT-10, AC-ENDPOINT-14, AC-ENDPOINT-30, AC-INVOKE-13, AC-ENDPOINT-19 |
| 18.5 Open Endpoints share one identity | AC-ENDPOINT-34, AC-ENDPOINT-13 |
| 18.6 Per-kind defaults in Helm values; no Endpoint special case | AC-PERM-01, AC-PERM-03, AC-PERM-32, AC-PERM-26, AC-ENDPOINT-05, AC-ENDPOINT-29, AC-INST-04 |
| 18.7 No inline Credential creation | AC-CRED-22, AC-CRED-21, AC-ENDPOINT-02, AC-ENDPOINT-03, AC-ENDPOINT-18, AC-CRED-04; withdrawn AC-CRED-06 |
| 18.8 Limits: Prompt 64 KiB, inbound payload 1 MiB | AC-PROMPT-02, AC-ENDPOINT-26, AC-ENDPOINT-33 |
| 18.9 A2A 1.0 everywhere | AC-ENDPOINT-35, AC-INVOKE-13, AC-INVOKE-15…17, AC-ENDPOINT-13, AC-ENDPOINT-14, AC-ENDPOINT-15 |
| 18.10 Proposed defaults accepted | promotions listed in §5.0; FR-191 → AC-ENDPOINT-32; FR-179 order → AC-ENDPOINT-17, AC-ENDPOINT-33 |
| 18.11 Glossary contains definitions only | FR-106 (moved from the glossary) → AC-EGRESS-17 |

---

## 8. Spec items not (fully) testable

| Item | Status | Reason |
|---|---|---|
| FR-114 (map GitRepositories to kagent workspaces) | Not tested | Future behaviour (kagent 1.2 multi-repo); not MVP. |
| FR-042 (value write is write-only for those who cannot see it) | Not independently testable | Vacuous under the MVP matrix: anyone allowed to write a value can also see it (both governed by adminEdit). Covered implicitly by AC-PERM-23/25. |
| Withdrawn spec items (FR-055, FR-080…FR-087, FR-089, FR-095…FR-100, FR-104, FR-120, FR-121, UC-9, UI-10, UI-13, NFR-043, NFR-060) | Withdrawn in `02` | Traced by no active AC; the corresponding ACs are withdrawn (§5). |
| FR-113 branch-name enforcement | Not tested (by decision) | Inputs §13.9, §14.2: the console prescribes and enforces no branch names; only the reminder (AC-GITREPO-11) is tested. Provider-side rules are the admin's responsibility. |
| FR-054 effort choices the runtime does not support | Not tested | Revised r6: choices come from the Helm model list (FR-056). Claude effort is not offered until kagent supports it upstream (Q-37); adding it later is a values change. AC-MODEL-14 tests that `default` sends no effort member (Anthropic and OpenAI), AC-MODEL-16 that a non-default OpenAI choice reaches the request. |
| FR-176 side without DNS configuration ("DNS not managed") | Partially | Decided r6 (A-12): DNS per side hostname, asserted by AC-ENDPOINT-06/07 with `DNS_RECORD`; the platform-created record of a side without DNS configuration is outside the console and only its "not managed" display is checked (AC-ENDPOINT-19). |
| FR-187 trailing slash / empty remainder | MVP-should clause | Normalisation is a design item (proposed: passed as received); AC-ENDPOINT-15 (c), (d). What agentgateway does with a remainder after the MVP is out of scope (the MVP defines none). |
| FR-188 separate internal and external proxy deployments | Configuration only | The MVP deploys one proxy (inputs §18.3); AC-INST-12 inspects that the values can configure two and that one serves both sides. |
| FR-190 lower per-Endpoint limit for `webhook` | Not tested | MAY, proposed; AC-ENDPOINT-26 tests the 1 MiB limit on every type. |
| Q-43 where the webhook body is converted into `SendMessage` | Not observable | RESOLVED r6 (`00` §18.3): in agentgateway (fallback: proxy, `04` D-Q-39); AC-ENDPOINT-15 (g) and AC-ENDPOINT-10 assert only the observable outcome (a kagent A2A `POST` with the payload in the input message; `202` to the sender). |
| FR-189 push-notification callback delivery | MVP-should clause | Delivery is done by the runtime directly to the caller (a caller concern, UC-22); AC-ENDPOINT-35 asserts the config is accepted and passed through. |
| FR-192 isolation of tasks between Endpoints | MVP-should clause | Depends on the runtime's task/session ownership per identity; AC-ENDPOINT-34. |
| FR-185 replacement of the Inbound Auth Proxy after the MVP | Not tested | Post-MVP; AC-NEUT-02 checks only that the Endpoint object model contains no proxy-specific concepts. |
| FR-181 hand-over format to the Inbound Auth Proxy | Not tested as such | Design item; black-box tests observe only reload behaviour (AC-ENDPOINT-24). |
| NFR-005 constant-time comparison | Not black-box observable | Timing side channels are not measurable reliably in the acceptance environment; covered by code review (`07`). Rate limiting is tested (AC-ENDPOINT-28). |
| FR-172 webhook replay window | Not tested | Optional (accepted as optional, A-11, A-21; Q-12); duplicate deliveries are tested only with the proxy fallback D-Q-39 (AC-ENDPOINT-30 (d); `02` Q-45). |
| FR-079 Skills presets | Depends on the platform | AC-WORKER-17 needs a Skill source the platform's default AgentTemplate can reference and the agent can reach (`06` GAP-28). |
| Streamed "thinking" in sync-streaming | Not tested | The kagent harness emits no thinking deltas (`06` GAP-16); AC-INVOKE-17 asserts incremental delivery only. |
| UC-14 step 3 "Runtime Agents restarted if required" | Not observable as such | Black-box tests observe only that the new value is used within `T_rotate`. |
| NFR-012 (another runtime needs only a new adapter) | Inspection proxy only | Cannot be demonstrated with a single runtime; AC-NEUT-01/02/04/05/06 check the preconditions. |
| FR-137 (Storage Backend can be switched to CRDs / kro / Crossplane) | Inspection only (AC-NEUT-06) | Only the ConfigMap backend exists in the MVP (`06` GAP-31). |
| NFR-030 (99 % monthly availability) | Not an acceptance test | Operational SLO measured in production; only the stateless-restart part is tested (AC-NFR-08/09). |
| NFR-051 (90-day audit retention) | Inspection of configuration | Actual retention cannot be observed within a test run. |
| NFR-007, NFR-011 (internal structure) | Inspection only | Black-box tests cannot prove where logic lives. |
| UC-5 (2b) push-rights probe | Not tested | Optional, proposed, no defined observable outcome. |
| Model naming (FR-051) | Behaviour only | Names are free-form; there is no convention to test. AC-MODEL-15 tests that any valid name is accepted unchanged and never generated. |
| Initial Connections to-do list (spec §4.11, inputs §9) | Not acceptance scope | Informational, not a product feature (inputs §14.2). |

---

## 9. Issues found in the spec / ADRs (for resolution before MVP acceptance)

| ID | Issue | Affected | Suggested resolution | Status |
|---|---|---|---|---|
| I-1 | FR-136/Q-15 proposed committing Runtime-Adapter output manifests to git. | FR-136, Q-15, ADR-001, AC-NEUT-01 | Close Q-15 in favour of ADR-001. | RESOLVED — FR-136/Q-15 closed in favour of ADR-001; AC-NEUT-01 revised for ConfigMap storage (inputs §13.11). |
| I-2 | No requirement said how a Runtime Agent learns the agent-visible address of its Connections. | FR-070, FR-090, FR-091 | Add an FR. | RESOLVED — FR-102 (accepted 2026-12-10 r6, A-27; Q-23); `06` §5.2. |
| I-3 | Agent capabilities (HTTP requests, git) were undefined; later the stock kagent harness image proved to lack `curl`. | §1.5, FR-103, FR-112 | Add an FR; provide the tools. | RESOLVED 2026-12-10 r3 — this project's own harness image with `curl` and `jq`, set in the Helm values (inputs §15.5; FR-077, FR-103; Q-38). AC-GITREPO-13 verifies `curl`, `jq` and `git`. |
| I-4 | FR-072 said creating a Model can create a duplicate Runtime Agent name. | FR-072, UC-7 | Drop the Model-creation clause. | RESOLVED. |
| I-5 | FR-112 appended clone instructions for API-only GitRepositories. | FR-110, FR-112 | Clone instructions only where cloning applies. | SUPERSEDED 2026-12-10 r2 — GitRepository has no variants; every GitRepository gets the same clone instructions (FR-110, FR-112; AC-GITREPO-03). |
| I-6 | No status code for blocked deletes; no runtime behaviour for git/ArgoCD outages; no sync timeout. | FR-031, FR-131, FR-134, UC-1 | 409; 503 for mutations; sync timeout. | RESOLVED — §2.4, AC-GITOPS-04/05. |
| I-7 | UC-2 did not cover a commit failure after the value was written (orphan value). | UC-2, FR-131 | Compensation. | RESOLVED — UC-2 5c. |
| I-8 | 404 for an unknown inbound target vs 401 for a bad signature on a known one allows enumeration. | UC-10, FR-179 | Accept consciously or return a uniform status. | RESOLVED 2026-12-10 — accepted (inputs §13.10, Q-25); applied to Endpoints r2/r3 (AC-ENDPOINT-17). |
| I-9 | No timing targets for Runtime Agent readiness, Credential rotation propagation, Endpoint configuration reload or ingress/DNS changes. | FR-044, FR-075, FR-176, FR-181 | Add targets; tests use `T_ready`, `T_rotate`, `T_reload`, `T_edge` (§2.4). | OPEN — product targets (Q-20; `02` §7.5 has no readiness / rotation / reload / edge targets; `09` A-20, A-47); tests keep the §2.4 defaults. |
| I-10 | Several targets of the initial Connections cannot be expressed with static header injection plus path/method rules (AWS SigV4, EKS short-lived tokens, etc.). | §4.11, FR-090, FR-092 | Per Connection, state which restriction is enforced by egress rules vs by the credential's scope. | SUPERSEDED 2026-12-10 r2 — no catalog; the to-do list is not acceptance scope (inputs §14.2). Informational residue stays in Q-22 for whoever creates those Connections. |
| I-11 | NFR-043 was measured from the runtime's first event. | NFR-043 | Redefine. | SUPERSEDED 2026-12-10 — NFR-043 withdrawn; AC-NFR-05 withdrawn; the proxy streaming target is a proxy design item (Q-30 residual). |
| I-12 | kagent ModelConfig has no Anthropic reasoning field. | FR-050, FR-054 | Product decision. | SUPERSEDED 2026-12-10 r3 — effort is `default` only and sends no thinking/effort parameters (inputs §15.4); AC-MODEL-10…12 withdrawn, AC-MODEL-13/14 cover the dropdown and the absence of parameters. |
| I-13 | A branch restriction for write access cannot be enforced at the egress layer. | FR-113, Q-14 | Provider-side rules. | RESOLVED 2026-12-10 / r2 — no console enforcement and no branch convention (inputs §13.9, §14.2); reminder tested (AC-GITREPO-11). |
| I-14 | A console-generated Endpoint secret/token Credential was adminEdit by kind default, so users could not rotate it even on a user-editable Endpoint. | UC-19, UC-16, FR-043 | Inherit flags from the Endpoint, or document. | RESOLVED (withdrawn) 2026-12-10 r6 — Endpoints no longer generate Credentials (inputs §18.7, FR-047; Q-26 resolved); a Credential's flags are set at its own creation from the configured kind defaults (FR-011, FR-145). AC-CRED-06 withdrawn; AC-CRED-22, AC-PERM-32. |
| I-15 | ADR-007 rendered prompts through kagent templating (template injection risk). | ADR-007, FR-063 | Include verbatim. | RESOLVED — AC-PROMPT-10. |
| I-16 | FR-141 required both base URLs while UC-18 described a missing one. | FR-141, UC-18 | Make one optional. | RESOLVED 2026-12-10 — internal mandatory, external optional; r2: without an external base URL no Endpoint can set `external` (FR-174, UC-18 1d); AC-INVOKE-23, AC-INST-04 (d). |
| I-17 | Caller authentication on the agent call path was undecided (Q-31). | FR-088, Q-31 | Decide Q-31. | RESOLVED 2026-12-10 r2 — superseded by the Endpoint types `open`, `webhook`, `bearer-token` (FR-172); AC-ENDPOINT-11…13, -17. |
| I-18 | Ownership of the Inbound Auth Proxy was open (Q-30). | §3.1, Q-30 | Decide Q-30. | RESOLVED 2026-12-10 r2 — built by this project as a separate deployable of the release (FR-185); AC-INST-01, AC-ENDPOINT-25. |
| I-19 | Reasoning behind a Helm flag, status condition, thinking-block loss in tool loops. | FR-054, FR-055, UI-19 | Align and verify. | SUPERSEDED 2026-12-10 r3 — no Helm reasoning switch, no condition, no thinking requested (inputs §15.4; FR-055 withdrawn); AC-MODEL-11/12 withdrawn. |
| I-20 | A harness-selection denial reason was missing from FR-023. | FR-023, FR-077 | Add the reason. | SUPERSEDED 2026-12-10 r2 — one harness for all Workers, no per-Worker selection (inputs §14.5); the reason is gone from FR-023; AC-WORKER-16 withdrawn. |
| I-21 | adminRelate on Prompt and Credential has no effect, yet inputs §3 describes a Credential "with adminEdit and adminRelate unset so a developer can manage it". | FR-018, Q-28, inputs §3 | Confirm Q-28. | RESOLVED 2026-12-10 / r2 — inputs §13.5, §14.6; AC-PERM-30 asserts it (incl. the disabled checkbox). |
| I-22 | Inline text in a Worker chain: content vs composition. | FR-017, FR-018, `05` §1.3 | Align `05` with `02`. | RESOLVED 2026-12-10 — content by the Worker's adminEdit, composition by its adminRelate; AC-PERM-15 asserts both; `04` §4.2.2 step 3 aligned. |
| I-23 | FR-179 left the ordering of the `404` (non-subscribed) and `401` (failed authentication) checks to the proxy design. | FR-179, inputs §15.1, Q-25 | Decide the order. | RESOLVED 2026-12-10 r6 — order accepted (A-10): unknown/disabled `404` → `413` → `401` → unknown Runtime Agent / not subscribed `404` → `400`/`405` (FR-179); `ORDER_404_401` = `401` (§2.4); AC-ENDPOINT-17, AC-ENDPOINT-33. |
| I-24 | FR-176 did not say which DNS records are Endpoint-specific although the Endpoint name is a path segment. | FR-174, FR-176, Q-36 (i) | Specify the records per side and per Endpoint. | RESOLVED 2026-12-10 r6 — one ingress route per (Endpoint, side); DNS per side hostname, published while a route exists on that side (A-12, FR-176); `DNS_RECORD` (§2.4); AC-ENDPOINT-06/07/19. |
| I-25 | FR-187 (verbatim pass-through) had no defined black-box observation point. | FR-187, UC-22, UC-23 | Observe at the last hop before kagent. | RESOLVED, revised 2026-12-10 r6 — inputs §18.3: the remainder and query reach **agentgateway** only; they are observed in agentgateway's inbound access log, and the recording backend `agent-recorder` (variant R) verifies that kagent receives a plain A2A 1.0 `POST /agents/{ns}/{name}` without them (AC-ENDPOINT-15, -31). The former observation of remainders at kagent's backend is obsolete. Trailing slash: passed as received (proposed). |
| I-26 | Q-41 (resolved r5) assumes the kagent controller honours the A2A 1.0 request form (`SendMessage` with or without `configuration.returnImmediately`, `SendStreamingMessage`) for mode selection — to be verified; AC-ENDPOINT-14 and AC-INVOKE-15…17 depend on it. | FR-186, FR-189, Q-41, inputs §17 | Verify in a spike (`07` §6) before the acceptance run. | OPEN (new r5) — spike `07` SP-32 (`06` V-25, GAP-35); `09` group B. |
| I-27 | `02` still marked the status code for a disallowed mode as "proposed, Q-41" although Q-41 was RESOLVED r5. | FR-179, FR-186, UC-10, UC-22, UC-23 | Update `02`. | RESOLVED 2026-12-10 r6 — `02` now states `400 modeNotAllowedForEndpointType` as decided (FR-179, FR-186, UC-10 3e). |
| I-28 | It was unspecified whether `GetTask` or the agent card are allowed on a `webhook` Endpoint, i.e. how a webhook caller could retrieve an async result. | FR-180, FR-186, FR-187, UC-10 | Decide. | RESOLVED 2026-12-10 r6 — webhooks are input-only (inputs §18.4): task operations → `400 modeNotAllowedForEndpointType`, non-`POST` (incl. agent card) → `405` (A-03); results only in the runtime and telemetry (FR-180); AC-ENDPOINT-30. |
| I-29 | Whether the Inbound Auth Proxy strips the caller's `Authorization` header and the webhook signature before forwarding was unspecified. | FR-172, FR-187, NFR-001 | Require stripping. | RESOLVED 2026-12-10 r6 — FR-191 (A-05): stripped on every type, never copied by "include headers"; AC-ENDPOINT-32, AC-NFR-01. |
| I-30 | UC-2 step 2 lists console generation of `webhook-shared-secret` / `bearer-token` values as part of the main flow and UC-14 offers Regenerate, but FR-043 says the Credential form "MAY" generate (entropy proposed). Whether generation is mandatory decides the priority of AC-CRED-21 (AC-CRED-09 already relies on Regenerate). | FR-043, UC-2, UC-14, UI-12 | Make generation a MUST (or drop it from UC-2's main flow). | OPEN (new r6) — not decided by `00`; FR-043 stays "MAY". `02` UC-2 / UC-14 now say "where offered (MAY, FR-043)" so the spec is consistent; AC-CRED-21 (and the Regenerate clause of AC-CRED-09) are MVP-should until decided (`09` A-44). |
| I-31 | A validly signed body that is an A2A `SendMessage` **with** `configuration.returnImmediately: true` on a `webhook` Endpoint is neither a "plain webhook POST" (FR-186) nor listed among the rejected forms (UC-10 3e); whether it is wrapped as payload, forwarded as A2A, or rejected is unspecified (related to Q-43). | FR-186, FR-179, UC-10, Q-43 | State that every `webhook` request body is treated as opaque payload (wrapped into the input message) or define the allowed A2A forms. | OPEN (new r6) — `06` §6.4 / I-06-27 propose `400 modeNotAllowedForEndpointType` for every JSON-RPC A2A body on a `webhook` Endpoint; product-owner confirmation `09` A-41. No AC asserts either behaviour (AC-ENDPOINT-14 revised accordingly). |
| I-32 | FR-187 says agentgateway passes no path remainder to kagent, while FR-189 serves the agent card at the Endpoint URL + `/.well-known/agent-card.json`, which is itself a remainder. | FR-187, FR-189, UC-18 | Not decided here: align `02` with `06` (card not routed) and ask the product owner. | OPEN (aligned r6, pending `02` Q-44) — `02` FR-189 / UC-18 / UI-17 now say the card is not exposed through Endpoints in the MVP (proposed; `06` I-06-23, `04` I-33); AC-INVOKE-13, AC-INVOKE-15, AC-ENDPOINT-15 (f) and AC-ENDPOINT-19 expect no card (`404`; `405` on `webhook`). Closes when Q-44 is answered (`09` A-39). |
| I-33 | The behaviour when the Helm model list no longer contains a Model's model or effort is proposed (Q-42: status `Error`, Runtime Agents keep the last configuration; alternative: reject the upgrade). | FR-056, Q-42, UC-3 (2c, 4b) | Decide Q-42. | OPEN (new r6) — AC-MODEL-17 and the AC-MODEL-13 reset clause are MVP-should (`09` A-42). |
| I-34 | FR-191 does not enumerate the "client-supplied identity headers" the proxy removes. | FR-191, `06` §6.4 | List them (or define them as "every header the proxy itself sets for identity"). | OPEN (new r6) — tests use the §2.4 parameter (`X-User-Id`, `X-Forwarded-User`); `09` A-46. |
| I-35 | Accepted A-02 (webhook accept timeout with a proxy delivery ID) and A-21 (duplicate delivery → `202` with the original task ID) cannot be met with the webhook conversion in agentgateway (`06` GAP-38), which `00` §18.3 ("proxy: auth only") requires (`04` I-34). | FR-180, UC-10 (5, 3f), Q-12 | `02` marks them conditional on the proxy fallback `04` D-Q-39; product owner decides `02` Q-45. | OPEN (new r6) — §2.4 "Webhook accepted response", AC-ENDPOINT-10 (delivery-ID clause) and AC-ENDPOINT-30 (d) apply only with the fallback (`09` A-40). |
| I-36 | Mode / method rejections (`400`, `405`) and the webhook `202` were attributed to the Inbound Auth Proxy (`02` FR-088, FR-179, Q-43; `04` I-29). | FR-088, FR-179, FR-186, Q-43 | Attribute per `00` §18.3. | RESOLVED 2026-12-10 r6 — proxy: `404`/`413`/`401`/`404`; agentgateway: `400`/`405`/`202`; order unchanged (§2.4, AC-ENDPOINT-14, -30, -33, AC-OBS-05). `405` relies on `06` I-06-29 (proposed, V-32; `04` I-32). |

---

## 10. Exit criteria for MVP acceptance

The MVP is accepted when **all** of the following hold, evidenced in one test report for one
release candidate (chart version and image digests, incl. the harness image, recorded):

1. **All MVP-must ACs pass** (202 active, plus the MVP-must part of AC-INST-10; withdrawn
   ACs are not executed): automated ones in two consecutive full runs on a freshly installed
   environment (AC-INST-01 from an empty GitOps repo), manual ones once with recorded evidence
   (screenshots, logs, commit SHAs).
2. **MVP-should ACs** (41 active): ≥ 90 % pass; each failing or skipped one has a waiver
   signed off by the product owner (reason, follow-up ticket).
3. **Permission matrix**: all 55 active rows of §6 pass in every applicable column, including the
   three "no effect" rows (AC-PERM-29); the contains-relation ACs AC-PERM-15, -16, -30, -31 and
   AC-ENDPOINT-20…22 pass; the configured per-kind defaults govern creation for every kind, with
   no Endpoint special case (AC-PERM-01, -03, -32).
4. **Secret hygiene**: AC-CRED-13 (GitOps history) and AC-NFR-01 (logs, telemetry, events,
   responses, ConfigMaps, browser storage — incl. Endpoint secrets and tokens and gateway tokens)
   are clean on the final run, and AC-EGRESS-17 and AC-ENDPOINT-32 (header stripping) pass; no
   exceptions.
5. **Setup-only console and call path**: AC-INVOKE-12 (no invocation record or function) and
   AC-INVOKE-13…17 pass — Endpoint URLs as decided (incl. the `https://api.example.com` →
   `…/github/review-alpha` and `…/github/review-beta` example), sync, async (`GetTask`,
   `CancelTask` on the bare URL) and sync-streaming calls chosen per request with A2A 1.0 and made
   by the test harness through Inbound Auth Proxy → agentgateway → kagent controller → Runtime
   Agent, for internal and external callers alike (AC-ENDPOINT-31), with only A2A 1.0 names in use
   (AC-ENDPOINT-35).
6. **Endpoints**: every MVP-must AC-ENDPOINT AC passes for each type — creation of `open`,
   `webhook` and `bearer-token` Endpoints selecting existing Credentials only (AC-CRED-22),
   ingress routes per side and side DNS per flag and disabling, subscription required (`404`),
   no fan-out, HMAC and bearer-token authentication (`401`), the decided check order
   `404` → `413` → `401` → `404` → `400`/`405` (AC-ENDPOINT-33), the 1 MiB payload limit,
   modes per type (`400 modeNotAllowedForEndpointType`), webhooks input-only (AC-ENDPOINT-30),
   path remainder and query verbatim to agentgateway and a plain kagent A2A `POST` without them
   (AC-ENDPOINT-15, install variant R), one identity per Endpoint (AC-ENDPOINT-34), one Endpoint per
   token, reload without restart, handling by the Inbound Auth Proxy with the console down.
7. **End-to-end correlation**: AC-OBS-01 passes, showing one trace across Inbound Auth Proxy →
   agentgateway → Runtime Agent (kagent; direct model call, no agentgateway LLM route, AC-MODEL-18)
   → egress → `echo-origin` for a single agent call.
8. **Runtime neutrality and storage**: AC-NEUT-01, AC-NEUT-02 and AC-GITOPS-10…12 pass (git holds
   only console ConfigMaps; status only in the status namespace).
9. **Other decisions of 2026-12-10**: AC-WORKER-15, -17, -20, -21 (single harness, read-only
   presets, no Worker mode, one Runtime Agent per Model), AC-MODEL-13…16 and -18 (model list and
   per-model effort choices from the Helm values, `default` sends no effort field, a non-default
   OpenAI effort reaches the request, free-form names, inference not via agentgateway),
   AC-PROMPT-02 (64 KiB), AC-INST-12 (one proxy, internal/external configurable),
   AC-GITREPO-11, -13…15 (reminder, `curl`/`jq`/`git`,
   thin shell, git access by egress rules), AC-EGRESS-16 (Connection outbound only) and
   AC-CRED-02/16/17 (existing entries read and written via ESO) pass.
10. **MVP ingress profile**: AC-INST-10 passes on AWS API Gateway → agentgateway on EC2/kind.
11. **No open defects** of severity 1 (security, data loss, secret exposure) or severity 2
    (MVP-must function broken without workaround).
12. **Traceability**: §7 shows no uncovered MVP UC/FR/NFR/UI other than those justified in §8, and
    no withdrawn spec item is traced by an active AC.
13. **Open questions**: every Q-n that an MVP-must AC depends on as a test parameter (§2.4) is
    confirmed, or the AC/parameter has been updated to the product owner's answer; the open issues
    of §9 (I-9, I-26, I-30…I-35) are decided (`09-open-questions.md`); the verification items the
    MVP-must ACs depend on have passed: the A2A request form honoured by the kagent controller
    (I-26), A2A through the Inbound Auth Proxy and agentgateway (`06` GAP-30 / V-19), ESO read/write
    of existing entries (`06` GAP-29 / V-23), and the own harness image with `curl` and `jq` as the
    kagent harness workload image (`06` GAP-27), plus the blocking spikes of `07` §6.

---

## 11. Assumptions

| ID | Assumption |
|---|---|
| A-1 | Every UI action has a REST API equivalent and the API publishes an OpenAPI document (spec §3 notation; AC-NEUT-02). |
| A-2 | Runtime Agents on the platform harness (this project's image) have a shell tool that a model can drive by tool calls, with `curl`, `jq` and `git` available (FR-103, inputs §15.5; verified by AC-GITREPO-13), so `stub-llm` can script egress and git probes. |
| A-3 | The console publishes, per Worker, the agent-visible address of each attached Connection/GitRepository (FR-102, accepted A-27). |
| A-4 | The egress path can be configured to trust the test CA of `echo-origin`. |
| A-5 | The test environment collects Runtime Agent, Inbound Auth Proxy and agentgateway (incl. its inbound access log with the raw request target) stdout logs into Loki (kagent logs are not exported over OTLP, `research/kagent.md` §7). |
| A-6 | The console API returns the trace ID of each request (response header or body); the Inbound Auth Proxy accepts and propagates a caller-supplied W3C `traceparent` (FR-151). |
| A-7 | `stub-llm` is reachable as a Model inference endpoint directly from the kagent runtime like real Models (FR-053, `06` §3.2; no agentgateway LLM route, inputs §18.2), in Anthropic mode and in OpenAI mode (kagent ModelConfig OpenAI provider with a custom base URL), and the runtime can be configured to trust its test CA. |
| A-8 | The harness may inject faults: scale ArgoCD, console and proxy workloads, block network paths with NetworkPolicies, revoke credentials, make `stub-dns` reject writes, and delete runtime objects and status ConfigMaps. |
| A-9 | Runtime Agents are observable as cluster objects named `<worker-name>-<model-name>` (inputs §15.3, §16.2), so the one-per-Model fan-out can be verified without naming internal components. |
| A-10 | The test harness acts as a caller of Endpoint URLs with the values of Endpoint Credentials revealed by `alice` at fixture time (no other caller credential exists, Q-31 superseded). |
| A-11 | The test secret/ESO store is backed by a provider that supports ESO `PushSecret` and pre-created entries (inputs §13.8; `06` GAP-29). |
| A-12 | The platform's default AgentTemplate can be configured through the fixture Helm values to include the `stub-mcp` tool and the `adc-test-skill` Skill (inputs §13.2; `06` §3.6.1). |
| A-13 | Withdrawn (2026-12-10 r3: there is no Helm reasoning switch, inputs §15.4). |
| A-14 | Because agentgateway's A2A backend host is a Helm value (`runtime.kagent.a2aHost`/`a2aPort`), an install variant may point it at a recording stub (`agent-recorder`, variant R) without changing console behaviour, so the request agentgateway forwards to the kagent controller (expected: a plain A2A 1.0 `POST /agents/{ns}/{name}`, inputs §18.3) can be observed (§9 I-25; former variant P withdrawn). |
| A-15 | The Helm DNS configuration can point at a test DNS provider (`stub-dns`) whose zone contents the harness can read, and the ingress configuration at ingress classes available in the test cluster (FR-141, FR-176). |
| A-16 | The kagent controller selects sync, async or sync-streaming from the A2A request form (Q-41; §9 I-26). |
| A-17 | The Helm values can list models of more than one provider (here `anthropic` and `openai`) with per-model effort choices, and the kagent ModelConfig OpenAI provider sends the configured `reasoningEffort` as `reasoning_effort` (Chat Completions) — `06` §3.2 mapping table (FR-054, FR-056). |
| A-18 | Install variants K, K2 and M (§4.1) differ from the fixture install only in the per-kind defaults or the model list, and can be applied by `helm upgrade` on a running release. |
