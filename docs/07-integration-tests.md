# 07 — Component Integration Test Plan

Status: draft for review; revised 2026-12-10 for the product-owner decisions of `00-inputs.md`
§13 (round 1), §14–§17 (rounds 2–5) and **§18 (round 6)**, which supersede anything that
conflicts (§18 supersedes everything above it). Authoritative
inputs: `00-inputs.md`. Terminology: `01-glossary.md` (used exactly). Requirement IDs (UC, FR,
NFR, UI, Q): `02-spec.md`. ADRs: `03-architecture-decisions.md`. Components (C1…C18; C9, C10,
C11, C12 withdrawn), Go interfaces (§4.2, incl. **§4.2.16 InboundPolicyGenerator** and **§4.2.17
ModelCatalog**, new r6), console REST endpoints (**E1…E45**; E20–E27, E31, E32 withdrawn; E45
new r6), Inbound Auth Proxy surface (**P1…P5**), Helm values (§9.1, incl. the withdrawn-key
lists), D-Q/R/I/ASM IDs: `04-detailed-design.md` (**primary input**). Logical object model incl.
the **Endpoint** kind (§3.8), ConfigMap storage envelope, status ConfigMaps,
`StorageBackend`/`ObjectCodec` and invariants (**DM-INV-01…42**), per-kind defaults (§2.2.1) and the
models list (§3.2.1): `05-data-model.md`. Runtime
mapping incl. the inbound path (§6), generated object names, the canonical runtime gap list
(**GAP-01…GAP-38**, 06 §10; GAP-02, GAP-05, GAP-08, GAP-16, GAP-22 withdrawn, GAP-27 and GAP-34
resolved, GAP-36 closed) and verification items (**V-1…V-32**, 06 §12; V-8, V-16, V-17, V-18
withdrawn, V-14 resolved, V-29 closed):
`06-runtime-mapping.md`. System-level acceptance criteria (AC-…), stubs (08 §3.3, incl.
`stub-dns` and `agent-recorder`) and fixtures (08 §4): `08-acceptance-criteria.md`. Harness facts:
`research/kagent-harness.md`. Secret providers are never named; the generic term is
**secret/ESO**. kagent, agentgateway, ArgoCD, ESO, DNS automation and the cluster are provided by
the platform; they are exercised here only as neighbours of console components.

This plan **does not repeat** system ACs. Where a component test checks a lower-level cause of a
system behaviour it cites the AC in "Traces-to"; the AC remains the acceptance evidence.

**Revision 2026-12-10 r6 (summary; `00` §18, 04 r6 revision; supersedes the r2–r5 summary below
where they conflict).**

* **Proxy = authentication only (`00` §18.3).** IT-PROXY is reduced to Endpoint/side lookup,
  the 1 MiB limit for every Endpoint type, per-type authentication, the subscription check,
  header stripping, the identity JWT and **verbatim** forwarding of the rest of the path and the
  query to agentgateway; caller-visible order of the proxy 404 → 413 → 401 → 404; the proxy
  parses no body (asserted by a parser spy and a static import check). Rows on mode
  enforcement, webhook conversion, dedupe, accept timeout and the proxy `202`/`400`/`405` are
  withdrawn from IT-PROXY and **re-homed** to the new contract suite **IT-IPG**
  (InboundPolicyGenerator, 04 §4.2.16: agentgateway policy goldens) and the new T3 suite
  **IT-IGW** (agentgateway inbound processing with real traffic: rewrite drops path and query
  to kagent `POST /agents/<ns>/<a>` (V-30), webhook mode enforcement and conversion (V-32)).
  **IT-MODE** and **IT-WCONV** are withdrawn from the MVP; their rows are kept as
  **conditional fallback tests** that run only if D-Q-39 selects the proxy-side fallback
  (`06` I-06-26).
* **Proxy instances (`00` §18.3, FR-188).** Helm `inbound.proxy.instances[]`: one instance
  serving both sides (MVP) or two (internal / external); IT-HELM, IT-RT, IT-RAG and IT-PROXY
  rows; T3 install variant **I2** (two instances).
* **Models and effort (`00` §18.1, §18.2).** New contract suite **IT-MCAT** (ModelCatalog,
  04 §4.2.17); E45 `GET /api/v1/models/available`; Model validation `422 ModelNotAvailable` /
  `EffortNotAvailable` (DM-INV-41); ModelSync goldens for OpenAI `reasoningEffort` and the
  omitted field for `default` (V-31) with `stub-llm` in OpenAI mode. Inference never passes
  agentgateway: every remaining LLM-route reference is a withdrawal marker.
* **Per-kind defaults (`00` §18.6, ADR-011).** PolicyEngine `KindDefaults` table tests incl.
  modified defaults that let users create Endpoints and Credentials; `AdminOnlyKinds` withdrawn;
  E2 `kindDefaults`; T2/T3 variants **K** / **K2** as in 08 §4.1.
* **No inline Credential creation (`00` §18.7).** Every `generateCredential` test (E39/E42) is
  withdrawn; Credential generation is tested only on the Credential form / E14.
* **Limits (`00` §18.8).** Prompt ≤ 64 KiB (`422 PromptTooLarge`), inbound payload ≤ 1 MiB for
  every Endpoint type (`413`; `422 PayloadLimitTooHigh`; Helm schema).
* **A2A 1.0 only (`00` §18.9).** Sweep: tests use only `SendMessage`, `SendStreamingMessage`,
  `GetTask`, `CancelTask`, `configuration.returnImmediately`, the push-notification-config
  methods and `A2A-Version: 1.0`; v0.3 names appear nowhere (static check IT-IGW-12).
* **Spikes** SP-34…SP-37 added for GAP-37, GAP-38 / V-32, V-30 and V-31; SP-31 re-scoped
  (V-24 re-scoped, GAP-34 resolved); SP-33 non-blocking (V-29 closed, GAP-36 closed).

**Revision 2026-12-10 r2–r5 (summary; `00` §14–§17, 04 rewrite).** Inbound configuration is the
new console kind **Endpoint** (`open` / `webhook` / `bearer-token`; `internal` / `external` side
flags; Workers subscribe through `endpointRefs`); Connection is egress only. Consequences here:

* **Withdrawn:** the Connection template suites IT-CAT and IT-CC (C12, E25–E27); GitRepository
  access-mode and branch-convention tests; harness override / profile tests; the per-Model LLM
  route and reasoning-flag tests (suite IT-LLM and the related IT-RA/IT-RAG/IT-UI/IT-TEL rows —
  **IT-RAG-02** is kept, revised, as the single golden asserting that effort `default` sends no
  thinking/effort fields); Worker invocation-mode tests; the listener-based CallerAuthenticator
  suite IT-CAUTH; Connection inbound/webhook tests (re-homed to the Endpoint and proxy suites).
* **Rewritten / revised:** IT-PROXY (Endpoint path `<base>/<e>/<w>-<m>`, status-code order
  404 → 413 → 401 → 404 → 400/405, subscription 404, no fan-out, mode enforcement, verbatim
  path/query pass-through incl. kagent's 404 for extra segments (GAP-34), webhook → async
  `202 {taskId, traceId}`, bearer rotation, rate limits); IT-RT (routing table of 06 §6.5);
  IT-EP (Endpoint URL resolver per side); IT-IDF (identity `endpoint:<e>`); IT-RA and IT-RAG
  (`ApplyEndpoint`, `EndpointDesired`, `WorkerDesired.Subscriptions`, `ApplyInbound`,
  `PlatformTemplate`; ModelSync direct inference).
* **New:** contract suites **IT-EAUTH** (EndpointAuthenticator per type), **IT-MODE**
  (ModeClassifier), **IT-WCONV** (WebhookConverter); component suites **IT-EDGE** (Endpoint
  ingress and DNS with `stub-dns`), **IT-HELM** (values validation for new and withdrawn keys),
  **IT-HIMG** (this project's harness image: `curl`, `jq`, `git`); REST tests for E39–E44 and
  Worker `endpointRefs`; EndpointSync goldens; fault injection for DNS provider down, side ingress
  Gateway missing and a stale proxy routing table; spikes SP-29…SP-33 (SP-22 withdrawn).

**Revision 2026-12-10 r1 (summary; still valid where not superseded).** The console is
setup-only (`00` §13.6): C9, C10, C11 withdrawn, so IT-RC, IT-INV, IT-A2A and IT-WR are withdrawn
row by row and their still-valid behaviour is re-homed to IT-PROXY (C17). `ClusterReader` (IT-CR)
is replaced by `StorageBackend`, `ObjectCodec`, `StatusStore` and `ArgoStatusReader` (IT-SB,
IT-CODEC, IT-SS, IT-ARGO) with a backend-swap suite IT-SWAP. The CredentialStore suite keeps the
ID IT-SW (component formerly named "SecretWriter"). The public edge Gateway is **`adc-edge`**;
`adc-ingress` denotes the Gateway behind the proxy.

**IT IDs are stable:** removed tests stay as "Withdrawn (2026-12-10: reason)", "Withdrawn
(2026-12-10 r2–r5: reason)" or "Withdrawn (2026-12-10 r6: reason)"; revised tests keep their ID
and are marked *Revised 2026-12-10*, *Revised 2026-12-10 r2–r5* or *Revised 2026-12-10 r6*; new
tests are appended at the end of their suite ("new r6"). Rows marked **Conditional (D-Q-39)**
belong to the proxy-side webhook fallback: they are not part of any CI gate and run (tag
`fallback:dq39`) only if D-Q-39 selects the fallback.

---

## Table of contents

0. IT inventory (counts)
1. Test strategy, pyramid, harness tiers, tooling, CI
2. Contract tests per interface (04 §4.2)
3. Component integration suites
4. Golden fixtures catalogue
5. Fault-injection tests
6. Spikes required before tests can be finalised
7. Traceability
8. Issues found
9. Assumptions

---

## 0. IT inventory (after the 2026-12-10 r6 revision)

"Total IDs" includes withdrawn IDs (kept for traceability). "Withdrawn" is cumulative; "Withdrawn
r6", "Added r6" and "Revised r6" count only this revision (rows marked *Revised 2026-12-10 r6* in
place). "Conditional (D-Q-39)" rows run only if the proxy-side mode/conversion fallback is adopted
(CI stage S8, tag `fallback:dq39`) and are not counted as active. Re-homing of withdrawn rows is
listed in each suite.

| Suite | Section | Component / interface | Total IDs | Withdrawn | Withdrawn r6 | Added r6 | Revised r6 | Conditional (D-Q-39) | Active |
|---|---|---|---|---|---|---|---|---|---|
| IT-AUTHN | §2.1 | Authenticator (C3) | 12 | 0 | 0 | 0 | 0 | 0 | 12 |
| IT-PE | §2.2 | PolicyEngine (C3) | 31 | 1 | 0 | 5 | 2 | 0 | 30 |
| IT-OS | §2.3 | ObjectStore (C4) | 24 | 0 | 0 | 0 | 0 | 0 | 24 |
| IT-GOW | §2.4 | GitOpsWriter (C4) | 13 | 0 | 0 | 0 | 0 | 0 | 13 |
| IT-CR | §2.5.1 | ClusterReader | 5 | 5 | 0 | 0 | 0 | 0 | 0 |
| IT-CODEC | §2.5.2 | ObjectCodec (configmap) | 12 | 0 | 0 | 0 | 2 | 0 | 12 |
| IT-SB | §2.5.3 | StorageBackend (configmap) | 8 | 0 | 0 | 0 | 0 | 0 | 8 |
| IT-SS | §2.5.4 | StatusStore (configmap) | 11 | 0 | 0 | 0 | 0 | 0 | 11 |
| IT-ARGO | §2.5.5 | ArgoStatusReader | 5 | 0 | 0 | 0 | 0 | 0 | 5 |
| IT-SW | §2.6 | CredentialStore (C5) | 23 | 1 | 0 | 0 | 1 | 0 | 22 |
| IT-PR | §2.7 | PromptRenderer (C13) | 7 | 0 | 0 | 0 | 0 | 0 | 7 |
| IT-RA | §2.8 | RuntimeAdapter (C7) | 30 | 4 | 0 | 1 | 3 | 0 | 26 |
| IT-RC | §2.9 | RuntimeClient (C10) | 16 | 16 | 0 | 0 | 0 | 0 | 0 |
| IT-CAT | §2.10 | ConnectorCatalog (C12) — withdrawn | 8 | 8 | 0 | 0 | 0 | 0 | 0 |
| IT-WV | §2.11 | WebhookVerifier (C17) | 8 | 1 | 0 | 0 | 1 | 0 | 7 |
| IT-AUD | §2.12 | AuditLogger (C14) | 6 | 0 | 0 | 0 | 1 | 0 | 6 |
| IT-INV | §2.13 | InvocationService (C9) | 14 | 14 | 0 | 0 | 0 | 0 | 0 |
| IT-RT | §2.14.1 | RouteTable (C17) | 14 | 0 | 0 | 3 | 0 | 0 | 14 |
| IT-CAUTH | §2.14.2 | CallerAuthenticator (C17) | 6 | 6 | 0 | 0 | 0 | 0 | 0 |
| IT-IDF | §2.14.3 | IdentityForwarder (C17) | 6 | 0 | 0 | 0 | 1 | 0 | 6 |
| IT-EAUTH | §2.14.4 | EndpointAuthenticator (C17) | 8 | 0 | 0 | 0 | 0 | 0 | 8 |
| IT-MODE | §2.14.5 | ModeClassifier (C17) — conditional (D-Q-39) | 7 | 0 | 0 | 0 | 2 | 7 | 0 |
| IT-WCONV | §2.14.6 | WebhookConverter (C17) — conditional (D-Q-39) | 5 | 0 | 0 | 0 | 0 | 5 | 0 |
| IT-EP | §2.15 | EndpointResolver (C18) | 12 | 1 | 0 | 2 | 2 | 0 | 11 |
| IT-IPG | §2.16 | InboundPolicyGenerator (C18) | 8 | 0 | 0 | 8 | 0 | 0 | 8 |
| IT-MCAT | §2.17 | ModelCatalog (C3/C18) | 6 | 0 | 0 | 6 | 0 | 0 | 6 |
| IT-PM | §3.1.1 | API ↔ PolicyEngine matrix | 16 | 1 | 0 | 2 | 2 | 0 | 15 |
| IT-API | §3.1.2 | Mutation pipeline / REST | 45 | 2 | 1 | 6 | 5 | 0 | 43 |
| IT-GIT | §3.2 | API ↔ GitOpsWriter ↔ git | 17 | 0 | 0 | 0 | 2 | 0 | 17 |
| IT-ESO | §3.3 | CredentialStore ↔ ESO | 15 | 1 | 0 | 0 | 1 | 0 | 14 |
| IT-RAG | §3.4 | Adapter goldens | 52 | 7 | 0 | 6 | 7 | 0 | 45 |
| IT-CTRL | §3.5 | Controller core (C6) | 20 | 0 | 0 | 3 | 0 | 0 | 20 |
| IT-SWAP | §3.5.1 | Storage-backend swap | 7 | 0 | 0 | 0 | 0 | 0 | 7 |
| IT-ADM | §3.6 | Admission (C8) | 18 | 1 | 0 | 1 | 0 | 0 | 17 |
| IT-EGW | §3.7 | agentgateway egress traffic | 17 | 0 | 0 | 0 | 1 | 0 | 17 |
| IT-LLM | §3.7.1 | Per-Model LLM route traffic — withdrawn | 12 | 12 | 0 | 0 | 0 | 0 | 0 |
| IT-A2A | §3.8 | InvocationService ↔ kagent | 15 | 15 | 0 | 0 | 0 | 0 | 0 |
| IT-WR | §3.9 | Webhook Receiver (C11) | 16 | 16 | 0 | 0 | 0 | 0 | 0 |
| IT-PROXY | §3.9.1 | Inbound Auth Proxy (C17) — auth only | 60 | 13 | 7 | 9 | 8 | 3 | 44 |
| IT-EDGE | §3.9.2 | Side ingress, DNS, edge | 8 | 0 | 0 | 0 | 1 | 0 | 8 |
| IT-IGW | §3.9.3 | agentgateway inbound rewrite / webhook policy traffic | 12 | 0 | 0 | 12 | 0 | 0 | 12 |
| IT-CC | §3.10 | Connector catalog — withdrawn | 13 | 13 | 0 | 0 | 0 | 0 | 0 |
| IT-PRS | §3.11 | Prompt rendering integration | 12 | 2 | 0 | 0 | 0 | 0 | 10 |
| IT-TEL | §3.12 | Telemetry (C15) | 17 | 3 | 0 | 0 | 4 | 0 | 14 |
| IT-UI | §3.13 | UI components (C1) | 29 | 1 | 0 | 3 | 5 | 0 | 28 |
| IT-HELM | §3.14 | Helm values validation | 18 | 0 | 0 | 8 | 2 | 0 | 18 |
| IT-HIMG | §3.15 | Harness image | 5 | 0 | 0 | 0 | 0 | 0 | 5 |
| IT-FI | §5 | Fault injection | 33 | 1 | 0 | 2 | 1 | 0 | 32 |
| **Total** | | | **762** | **145** | **8** | **77** | **54** | **15** | **602** |

Before the r6 revision the plan had 685 IDs (137 withdrawn, 548 active). New suites in r6: IT-IPG,
IT-MCAT, IT-IGW; suites moved to Conditional (D-Q-39) in r6: IT-MODE, IT-WCONV (their default-path
coverage is re-homed to IT-IPG goldens and IT-IGW traffic); IT-PROXY is auth-only (7 IDs withdrawn,
3 Conditional). Before r2–r5 the plan had 566 IDs; before the first 2026-12-10 revision 371.
Spikes: SP-01…SP-37 (§6; SP-04, SP-09, SP-10, SP-22 withdrawn; SP-34…SP-37 added in r6).

---

## 1. Test strategy

### 1.1 Pyramid and what belongs where

| Level | Scope | Neighbours | Examples | Owner / gate |
|---|---|---|---|---|
| **Unit (T0)** | One pure function or type; no I/O, no goroutines across packages | none (table data only) | PolicyEngine decision table and property tests (contains rules incl. the Endpoint and subscription rows); PromptRenderer pure rendering; `ObjectCodec` encode/decode of the ConfigMap envelope; name/size/rule validators (DM-INV-01/02/17/19/20/30/33/34/37/39); `WebhookVerifier` HMAC; `EndpointAuthenticator` constant-time compare; `InboundPolicyGenerator` (policy rendering, CEL literal escaping, *r6*); `ModelCatalog` and `KindDefaults` (*r6*); `EndpointResolver`; `ModeClassifier` / `WebhookConverter` only as Conditional (D-Q-39) fallback; routing-table serialisation and request-path splitting; lifecycle-state algorithm (04 §6.1) over synthetic inputs; association diff (04 §4.2.2 step 3); Problem mapping of typed errors | Every push; ≥ 90 % line coverage on `pkg/authz`, `pkg/prompt`, `pkg/inbound`, `pkg/endpoints`, `pkg/models`, `pkg/runtime/kagent/inboundpolicy`, `pkg/storage/configmap` (codec), `pkg/objectstore/lifecycle` |
| **Component integration (T1–T3, this document)** | One console component (or a small group behind one interface) against **real or emulated** neighbours | real git server, envtest API server, real kagent/agentgateway/ESO/ArgoCD/external-dns in kind, stubs | GitOpsWriter against a real git smart-HTTP server; StorageBackend/StatusStore and CredentialStore against envtest + ESO CRDs; Runtime Adapter golden output (incl. Endpoint ingress routes per side, per-Runtime-Agent inbound rules, routing table) in envtest and accepted by real kagent/agentgateway; agentgateway egress traffic with `echo-origin`; Inbound Auth Proxy behind real side ingress Gateways and `adc-ingress` → kagent A2A (or `agent-recorder` as the A2A backend); generated agentgateway inbound policies (rewrite, webhook mode enforcement and conversion) with real traffic (*r6*); external-dns → `stub-dns`; this project's harness image | Per PR (T1/T2), merge queue + nightly (T3) |
| **System (08)** | Whole Helm release, black-box via UI/API/git/cluster/telemetry/Endpoint URLs | full platform + real IdP/GitHub/Anthropic | AC-… | Release candidate |

Rules:

* A behaviour is tested at the **lowest** level that can observe it. A component test exists only
  if (a) the neighbour's real behaviour matters (protocol, schema, timing, concurrency), or (b) the
  interface contract (pre/postconditions, typed errors, idempotency, concurrency) must be
  pinned before neighbours are built.
* Contract tests (§2) run against the **real implementation** of the interface. Where the same
  interface is also used by callers through a fake (e.g. `fake.CredentialStore`,
  `memstore.StorageBackend`, `fake.ArgoStatusReader`, `fakeadapter.RuntimeAdapter` in API and
  controller tests), the fake must pass the same contract suite (shared `contracttest` package,
  run with both implementations) so fakes cannot drift. The `StorageBackend`/`ObjectCodec`/
  `StatusStore` contract suite additionally runs against the test-only `crdfake` backend (§3.5.1)
  to prove that the console core does not depend on ConfigMap storage (`00` §13.11).
* Every typed error of 04 §4.1 is asserted with `errors.As` **and** at the HTTP boundary as the
  RFC 7807 `code`/status of 04 §4.3.3 (one mapping table test, IT-API-01); proxy problems are
  asserted against the proxy error model of 04 §4.3.5 (members `type`, `title`, `status`,
  `traceId` only; *r6:* the proxy produces no 400, statuses produced by agentgateway are passed
  through unchanged, IT-PROXY-60). Withdrawn error types (`*NotReadyError`,
  `*ExternallyManagedError`) must no longer be returned by any method (static check + IT-API-01).
* No test depends on wall-clock sleeps: fake clocks (`k8s.io/utils/clock/testing`) at T0/T1;
  `Eventually` with explicit bounds at T2/T3 (bounds in §1.5).
* Withdrawn console behaviour is tested **by absence** where it could regress silently: no
  invocation, template or `/webhooks/**` routes on the console (IT-API-24), no invocation UI,
  template gallery, invocation-mode or harness selector (IT-UI-21, IT-UI-26), withdrawn spec fields
  rejected on decode (IT-CODEC-12), withdrawn Helm keys rejected (IT-HELM-06, IT-HELM-14);
  *r6:* no `generateCredential` and no inline Credential creation (IT-API-44, IT-UI-29), no
  request-body parsing in the proxy (IT-PROXY-55), no A2A v0.3 names anywhere (IT-IGW-12), no
  agentgateway object for inference (IT-RAG-01, IT-EGW-17).

### 1.2 Harness tiers

| Tier | Contents | Start-up | Used for |
|---|---|---|---|
| **T1 in-process with fakes** | Go test process hosting the component(s) under test; neighbours as fakes: **`git-http`** (bare repo served by `git http-backend` via `httptest`, with fault hooks: reject push, stall, drop connection after receive-pack, inject concurrent commit), **`mock-oidc`** (in-process OIDC provider: discovery, JWKS with rotating keys, configurable claims/groups, outage switch), **`fake-a2a`** (A2A 1.0 JSON-RPC + SSE server standing in for `adc-ingress` → kagent behind the proxy: records method, the **raw request target** (path and query byte for byte), headers incl. the identity JWT, body; scripted responses: complete, return-immediately Task, stream n events, delay, fail, busy-session, refuse connection and (*r6*) agentgateway-like answers (`400` mode error, `202 {taskId}`, `404`, `405`, `429`) to prove pass-through; Task id delayed beyond an accept timeout only for Conditional IT-PROXY-53. *(Kagent-router mode answering 404 for remainders: Withdrawn (2026-12-10 r6: remainders never reach kagent, GAP-34 resolved).)*), **`memstore`** (in-memory `StorageBackend` + `StatusStore` passing the IT-SB/IT-SS contract suites), **`fake-argo`** (`ArgoStatusReader` from fixtures), **`fake-informers`** for the proxy (routing-table ConfigMap `adc-inbound-routes` and `adc-cred-*` Secrets fed from fixtures), **`fake-proxy-status`** (P5 responder with a configurable table hash and per-Endpoint hashes, for `ProxyConfigLoaded`), **`fake-dns-check`** (DNS state per side hostname for `ApplyEndpoint`), controller-runtime **fake client** only for pure wiring tests, `tracetest.SpanRecorder` + `sdkmetric.ManualReader` + slog capture handler for telemetry, fake clock | < 1 s per package | Contract tests of C3, C4 (ObjectStore, GitOpsWriter, ObjectCodec), C13, C14, C17 (WebhookVerifier, RouteTable, EndpointAuthenticator, HeaderFilter, IdentityForwarder; ModeClassifier / WebhookConverter Conditional), C18, C7 `InboundPolicyGenerator` and C2/C6 `ModelCatalog` (*r6*); API pipeline with PolicyEngine and configured `KindDefaults`; proxy request handling |
| **T2 envtest** | `sigs.k8s.io/controller-runtime/pkg/envtest` kube-apiserver + etcd (Kubernetes ≥ 1.30 so ValidatingAdmissionPolicy is GA; version pinned to the platform's for V-20). **No console CRDs** (ConfigMap storage): namespaces `adc-system`, `adc-objects`, `adc-status`, `adc-secrets`, `adc-runtime`, `adc-egress`; Helm-rendered ValidatingAdmissionPolicy `adc-console-objects` + binding (05 §2.5) and, in the `webhook-on` variant, the optional validating webhook served from the test process (`envtest.WebhookInstallOptions`). Installed foreign CRDs: kagent `api.kagent.dev/v1alpha3` (Agent, AgentTemplate, ModelConfig, EgressPolicy, Harness), agentgateway `agentgateway.dev/v1alpha1` (AgentgatewayBackend, AgentgatewayPolicy) + Gateway API v1 (Gateway, HTTPRoute, ReferenceGrant), ESO `external-secrets.io/v1` (ExternalSecret, ClusterSecretStore, SecretStore, PushSecret), ArgoCD `argoproj.io/v1alpha1` Application. **No foreign controllers**: status of foreign objects (incl. HTTPRoute parent conditions of ingress and inbound routes) is written by the test from fixtures (`test/fixtures/runtime-status/**`). Helm-rendered static objects applied from `helm template`: Gateways `adc-egress` (listener `http` only), `adc-ingress`, side ingress Gateways `adc-edge` (external) and `adc-internal` (internal); `AgentgatewayBackend adc-kagent-a2a`; the single Harness `adc-kagent` (this project's image) and the default AgentTemplate `adc-default-kagent`. Impersonation users/SAs for RBAC and writer-identity tests. **Variant `crdfake`:** additionally installs the test-only console CRDs `test/crds/console-crdfake/` (never shipped) for IT-SWAP | ~ 8 s per suite (shared per package) | C4 StorageBackend/StatusStore/ArgoStatusReader, C5 CredentialStore, C6 controller core, C7 Runtime Adapter golden tests (incl. EndpointSync, InboundSync), C8 admission, RBAC (SubjectAccessReview against Helm-rendered Roles), storage swap, Helm render checks |
| **T3 kind** | kind (single node, Kubernetes version pinned to the platform's) with a **NetworkPolicy-enforcing CNI** (Calico; ASM-14) and **real**: kagent (version under test, `adc-runtime` watched, `trusted-proxy` mode), agentgateway with four Gateways — **`adc-edge`** (external side ingress; also routes the console host to `adc-console`), **`adc-internal`** (internal side ingress), **`adc-ingress`** (behind the proxy, `AgentgatewayBackend adc-kagent-a2a`) and **`adc-egress`** (listener `http` 8080) — **external-dns** (Gateway API HTTPRoute source, RFC 2136 provider) writing into **`stub-dns`** (authoritative for `adc.test` and `int.adc.test`, 08 §3.3), ESO with two stores — a **Kubernetes-backed ClusterSecretStore** (`adc-store`) and a **PushSecret-capable fake provider** store (`ext-fake`, standing in for a remote provider with pre-existing entries; A7-2) — ArgoCD (Application `adc-objects`, automated prune/selfHeal, AppProject restricted to ConfigMaps in `adc-objects`), **Gitea** as local git server (HTTP, branch protection, push webhooks; a bare repo over `git http-backend` is the fallback), OpenTelemetry Collector (config of 04 §8.6 plus a **file exporter** for all signals used for assertions and canary scans), **Dex** (or `mock-oidc` as a Pod) as IdP with users `alice` (group `adc-admins`), `bob`, `carol`; **toxiproxy** in front of git, IdP, the Kubernetes API (console side), `adc-ingress` (proxy side), kagent A2A, `stub-llm` (Runtime Agent inference side), `stub-dns` (external-dns side) and the OTLP endpoint. Stubs from 08 §3.3 reused unchanged: **`echo-origin`**, **`stub-llm`**, **`hook-sender`**, **`a2a-caller`**, **`stub-mcp`**, **`adc-test-skill`**, **`stub-dns`**, **`agent-recorder`**. Harness image: **this project's `adc-harness`** built in CI from the pinned kagent `golang-adk` digest (IT-HIMG). The console Helm chart (incl. sub-chart `adc-inbound-proxy`) installed with `test/fixtures/helm/values-kind.yaml`. **Install variants:** standard; **R** (recorder backend: `runtime.kagent.a2aHost`/`a2aPort` point `AgentgatewayBackend adc-kagent-a2a` at a standalone `agent-recorder` Service so the request *after* agentgateway's rewrite and policies is recorded byte for byte — *revised r6:* expected `POST /agents/adc-runtime/<a>` without remainder or query, and converted webhook bodies; the remainder and query are observed in the `adc-ingress` access log); **X** (no external base URL); **N** (internal side without ingress: internal base URL = proxy Service); *new r6:* **I2** (two proxy instances `adc-inbound-internal` / `adc-inbound-external`), **K** / **K2** (per-kind defaults changed as in 08 §4.1), **M** (reduced models list, 08 §4.1) | ~ 8 min cluster + platform (cached images, `kind load`); console install ~ 60 s | Real traffic: agentgateway egress, the inbound path (side ingress → proxy → `adc-ingress` → kagent A2A), ingress routes and DNS records per Endpoint side, ESO materialisation/PushSecret/reveal, ArgoCD sync of ConfigMaps, trace continuity, harness image, fault injection, spikes |

Differences from the 08 system environment: Gitea instead of GitHub; Dex/mock-oidc instead of
the real IdP; `stub-llm` only (no real Anthropic at component level); no AWS API Gateway or
Cloudflare tunnel in front of the side ingress Gateways (the `adc-edge` origin-verify check is
exercised with a test header; edge pass-through and SSE behaviour of those products is SP-30);
ESO stores limited to the Kubernetes-backed and fake providers; DNS through external-dns into
`stub-dns` (08 uses `stub-dns` as the configured DNS provider; the mechanism is SP-29).

### 1.3 Tooling

| Concern | Tool |
|---|---|
| Go tests | `go test` + **testify** (`require`/`assert`) for T0–T2; **Ginkgo v2/Gomega** for T3 suites (`Eventually`, ordered containers, labels `tier:t3`, `suite:egress`, `suite:proxy`, `suite:edge`, …); `go test -race` on T1/T2; `go.uber.org/goleak` in T1 packages with goroutines (proxy streams, informers) |
| Property / fuzz | `pgregory.net/rapid` (PolicyEngine, codec round trip, renderer, verifier, resolver, routing table ↔ subscriptions); native Go fuzzing (`FuzzAuthorizeChange`, `FuzzVerify`, `FuzzRender`, `FuzzDecodeEnvelope`, `FuzzRouteTable`, `FuzzSplitPath`, `FuzzBearerAuth`, `FuzzGeneratePolicy` (*r6*); `FuzzClassify`, `FuzzConvert` Conditional (D-Q-39)) with corpus in `test/fixtures/fuzz/**` (`FuzzCallerHeader`: Withdrawn (2026-12-10 r2–r5: with IT-CAUTH)); `cel-go` parser for the generated CEL (IT-IPG-04) |
| Kubernetes | `controller-runtime/pkg/envtest` + `setup-envtest` (pinned binaries); `sigs.k8s.io/e2e-framework` or plain client-go for T3; `kind` CLI + `test/kind/cluster.yaml` |
| Helm | `helm template` with `test/fixtures/helm/values-*.yaml` feeding T2 (static objects, VAP, RBAC); **`helm-unittest`** for rendered names (`adc-edge`, `adc-internal`, `adc-ingress`, `adc-egress`, `adc-inbound`, `adc-kagent`, `adc-default-kagent`); **values-schema tests** (`helm lint --strict` and `helm template` with `test/fixtures/helm/invalid/*.yaml`, expecting an error that names the key) for IT-HELM |
| Containers | **testcontainers-go** for Gitea and Dex when the in-process fakes are insufficient (e.g. branch protection); **container-structure-test** for the harness image (IT-HIMG) |
| Golden files | `-update` flag (`go test ./pkg/runtime/kagent/... -update`, `./pkg/storage/... -update`, `./pkg/inbound/... -update`, `./pkg/runtime/kagent/inboundpolicy/... -update`), canonical YAML (sorted keys for runtime objects; envelope order of 05 §2.0 for console ConfigMaps; routing table sorted by Endpoint, then Runtime Agent; normalised `change-id`, timestamps, UIDs, table and per-Endpoint hashes, generated tokens replaced by `<redacted:token>`), `github.com/google/go-cmp` diffs |
| HTTP fault injection | toxiproxy (latency, timeout, reset_peer, bandwidth); `git-http` fault hooks; Kubernetes `NetworkPolicy`, RBAC removal and `kubectl scale`; `stub-dns` write rejection (08 A-8) |
| DNS assertions | `stub-dns` record listing (`GET /_zones/<zone>/records`) and `dig @stub-dns <host>` from the test pod |
| Telemetry assertions | OTel `tracetest`/`metricdata` (T1); collector file exporter JSON parsed by `test/telemetry` helpers (T3) |
| Secret hygiene | `test/canary` scanner: canaries `CANARY-<name>-<32 hex>` (08 §2.3), incl. Endpoint bearer tokens and webhook shared secrets, in raw, base64, base64url, hex, URL-encoded; scans git (all blobs + commit messages), logs (console, controller, proxy), telemetry export, events, API responses, ConfigMaps in `adc-objects`/`adc-status`/`adc-system` (routing table), requests recorded by `fake-a2a`/`agent-recorder` (forwarded headers) |
| UI component tests | **Playwright Component Testing** (`@playwright/experimental-ct-react`) with **MSW** handlers generated from `api/openapi.yaml` examples; **Vitest** + Testing Library for hooks/reducers; `@axe-core/playwright` |
| API contract | OpenAPI 3.1 validation of every T1 API response with `kin-openapi` (response validator middleware in tests); proxy problem bodies validated against the proxy error model of 04 §4.3.5 (P1–P5) |
| Import rules | `depguard`: runtime types only in `pkg/runtime/kagent`; ConfigMap storage specifics (`adc-status`, `spec.yaml`, envelope keys) only in `pkg/storage/configmap` (IT-SWAP-06); `pkg/inbound` imports neither `pkg/authz` nor console API packages (calls to Endpoints are never authorised by the PolicyEngine, 04 §4.2.2); *r6:* the proxy binary imports no A2A package and does not decode request bodies (IT-PROXY-55); `pkg/runtime/kagent/inboundpolicy` imported only by the kagent adapter; a static A2A-name check (IT-IGW-12) |

### 1.4 CI stages and runtime budgets

| Stage | Contents | Trigger | Budget (wall clock, p95) | Parallelism |
|---|---|---|---|---|
| S0 lint + unit | `golangci-lint` (+ depguard), `go vet`, T0 (+ `-race`) incl. IT-IPG, IT-MCAT, IT-PE-27…31, short fuzz (10 s per target), UI Vitest, `helm-unittest`, IT-HELM values-schema rows, static checks IT-PROXY-55 and IT-IGW-12 (*r6*) | every push | ≤ 6 min | 4 shards |
| S0b harness image | build `adc-harness` from the pinned `golang-adk` digest; container-structure-test (IT-HIMG-01/02/04) | every PR touching `images/harness/**`; on kagent version bump | ≤ 10 min | 1 |
| S1 T1 integration | all T1 contract and suite tests (`-tags=t1`) incl. IT-PROXY T1 rows, IT-EAUTH, IT-RT, IT-MCAT-05, IT-PM with the shipped / K / K2 defaults and the `memstore` contract run (*r6:* IT-MODE, IT-WCONV and IT-PROXY-52…54 only in S8) | every push | ≤ 8 min | 4 shards |
| S2 T2 envtest | admission (VAP; `webhook-off` and `webhook-on` variants), RBAC, CredentialStore, StorageBackend/StatusStore/ArgoStatusReader, controller core, Runtime Adapter goldens (Endpoint ingress routes per side, inbound rules, generated rewrite and webhook policies, routing table incl. two instances, default-template merge, effort `default`, OpenAI `reasoningEffort`), IT-IPG-08, IT-MCAT-06, IT-SWAP on `crdfake` (`-tags=t2`) | every PR | ≤ 15 min | 4 shards |
| S3 UI component | Playwright CT (Chromium; Firefox nightly) + axe | every PR touching `web/` or `api/` | ≤ 8 min | 2 shards |
| S4a T3 smoke | IT-EGW-01/06/07, IT-PROXY-01/17/18/38/40/46, IT-IGW-01/03/04 (*r6*), IT-EDGE-01/03, IT-RAG-27/28/51, IT-ESO-01, IT-TEL-05, IT-HIMG-03 | every PR touching `pkg/runtime`, `pkg/inbound`, `pkg/endpoints`, `cmd/adc-inbound-proxy`, `pkg/credentials`, `charts/`, `images/harness/` | ≤ 20 min | 1 cluster |
| S4b T3 full | all T3 suites of §3, incl. install variants R, X, N and (*r6*) I2, K, K2, M | merge queue + nightly | ≤ 65 min | 2 clusters (suites partitioned: egress/ESO/edge+DNS vs proxy/agentgateway inbound/telemetry/GitOps) |
| S5 fault injection | §5 | nightly | ≤ 60 min | 1 cluster (destructive) |
| S6 spikes / compatibility | §6 spike suites against the platform's kagent, agentgateway, ESO, ArgoCD, external-dns and Kubernetes versions (+ next candidate versions) | on platform version bump; weekly | ≤ 45 min | 1 cluster per version |
| S7 long fuzz | 30 min per fuzz target | nightly | ≤ 60 min | 8 shards |
| S8 fallback (Conditional, new r6) | rows tagged `fallback:dq39`: IT-MODE, IT-WCONV, IT-PROXY-52…54 against a fallback build of the proxy | only if D-Q-39 selects the proxy-side fallback (manual trigger otherwise) | ≤ 20 min | 1 cluster |

Gate: S0–S3 required for PR merge (S0b when triggered); S4b required in the merge queue; S8 is a gate only if D-Q-39 selects the fallback; S5–S7
failures open severity-ranked tickets and block the next release candidate. Flaky tests are
quarantined only with a ticket and an owner; quarantine > 14 days fails S4b.

### 1.5 Common parameters

| Parameter | Value (component tests) | Note |
|---|---|---|
| `Tc_sync` (commit → ArgoCD Synced, T3, refresh annotation used) | 60 s | NFR-042 target; 08 uses 120 s |
| `Tc_ready` (Synced → Runtime Agent Ready with `stub-llm`) | 120 s | 08 `T_ready` 300 s |
| `Tc_route` (gateway route/policy/rule change effective in agentgateway — egress and `adc-ingress` rules) | 15 s | bound to be confirmed by SP-01 |
| `Tc_rotate` (value write → consumer uses it) | ESO `refreshInterval` of fixture (`30s`) + `force-sync` + 30 s | confirmed by SP-07 |
| `Tc_reload` (routing-table or Endpoint Credential Secret change effective at the proxy) | 10 s after the controller writes it / ESO materialises it | FR-181; 08 `T_reload` |
| `Tc_edge` (side flag change → ingress route `Accepted` and the side hostname record present / absent in `stub-dns`) | `Tc_sync` + 60 s | FR-176; 08 `T_edge` (`T_sync` + 120 s); bound confirmed by SP-29 |
| Reveal timeout | 10 s (`secrets.reveal.timeout`) | 04 §4.2.6 |
| Proxy streaming idle timeout (override) | 5 s | default 300 s (`inbound.proxy.streaming.idleTimeout`) |
| Authentication-failure rate limit | 10 / min per (Endpoint, source IP) (`inbound.proxy.authFailureRateLimitPerMinute`) | NFR-005; D-Q-38 |
| `open`-Endpoint request limit | off (`inbound.proxy.openEndpointRateLimitPerMinute: 0`); 30 / min in variant `values-t1-openlimit.yaml` | D-Q-37 |
| Webhook dedupe window / accept timeout | **Conditional (D-Q-39) only:** 10 min / 5 s (`inbound.proxy.webhook.dedupeWindow`, `acceptTimeout`, fallback-only keys); not used by the MVP design | 04 §9.1 (r6); D-Q-39 (supersedes D-Q-32) |
| Body limit | 1 MiB for **every** Endpoint type (`inbound.proxy.maxBodyBytes` ≤ 1 048 576; Endpoint `webhook.payload.maxBodyBytes` ≤ it) | FR-190; `00` §18.8; DM-INV-40 |
| Prompt limit | 64 KiB = 65 536 B per Prompt text and inline item (`limits.promptBytes`); rendered prompt 256 KiB | `00` §18.8; DM-INV-20 |
| Proxy instances (*r6*) | standard: one `adc-inbound` (ports 8080 internal, 8081 external, 9090 ops); variant I2: `adc-inbound-internal` (8080) and `adc-inbound-external` (8081) | `00` §18.3; FR-188 |
| Models list (*r6*) | 08 §4.1: `anthropic stub-1` (`default` only), `openai stub-o1` (`default`, `none`, `minimal`, `low`, `medium`, `high`, `xhigh`), `openai stub-o2` (`default` only), Claude models; variant M without `stub-o2` and without `high` for `stub-o1` | `00` §18.1; FR-056 |
| Per-kind defaults (*r6*) | shipped chart defaults; variant K (Endpoint, Credential adminEdit unset; Endpoint sides internal + external); variant K2 (Model, Connection, GitRepository unset; Worker, Prompt set) | `00` §18.6; 08 §4.1 |
| Endpoint base URLs (T3, as 08 §2.4) | internal `https://agents.int.adc.test` (via `adc-internal`), external `https://agents.adc.test` (via `adc-edge`); variant N: internal `http://adc-inbound.adc-system.svc.cluster.local:8080`; variant X: no external | FR-141, FR-175; D-Q-35 |
| Base paths (T1/T2 variant `values-golden-basepath.yaml`) | internal `/int`, external `/ext/v1` (different per side) | 04 §3.18; D-Q-25 withdrawn |
| Endpoint URL | `<base-url>/<endpoint>/<worker>-<model>[<rest>][?<query>]` | `00` §14.1, §15.1, §15.3; FR-175, FR-187 |
| Endpoint fixtures (08 §4.6) | `ep-open` (open, internal), `ep-hook` (webhook, both), `ep-bearer` (bearer-token, both), `ep-bearer-2` (bearer-token, internal), `ep-off` (disabled), `ep-locked` (adminConnect), `ep-user` (adminEdit cleared), `ep-user-rel` (adminRelate), `ep-pinned` | 08 §4.6 |
| Identity forwarded to kagent | JWT `sub: endpoint:<e>` in `inbound.proxy.identityHeader` (default `Authorization`, V-9) | 04 §3.17 step 5 |
| Canary format | `CANARY-<credential>-<32 hex>` fresh per run | 08 §2.3 |
| Test identities | `alice` (admin), `bob`, `carol` (users); Endpoint callers are not console principals (`hook-sender`, `a2a-caller`) | 08 §3.2 |

Parameters withdrawn: the reasoning flag (Withdrawn (2026-12-10 r3: `runtime.kagent.reasoning.enabled`
withdrawn)); the webhook base URL, the agent path prefix `/agent` and the internal caller header
(Withdrawn (2026-12-10 r2: Endpoint URL `<base>/<e>/<a>`; callers authenticate by Endpoint type)).

---

## 2. Contract tests per interface (04 §4.2)

Format: **ID — purpose — tier — setup/steps — expected — traces-to.** "Pre-x" / "Post-x" refer to
the precondition/postcondition column of the method table in 04. Expected typed errors are
asserted with `errors.As`; where 04 lists no error type for a precondition violation, the
expected behaviour is stated and the gap is listed in §8.

### 2.1 Authenticator (C3, 04 §4.2.1) — IT-AUTHN

Unchanged by the 2026-12-10 decisions (console principals only; agent callers and webhook senders
are never console principals, 04 §4.1).

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-AUTHN-01 | BeginLogin rejects open redirects (Pre) | T1 | `returnTo` ∈ {`https://evil.test/x`, `//evil.test`, `/\evil.test`, `/../../etc`, path outside `<externalPath>`} | `*ValidationError` for each; no state cookie | BeginLogin; FR-001; T-02 |
| IT-AUTHN-02 | BeginLogin postconditions | T1 | valid `returnTo=/adc/workers`; call twice | redirect URL has `code_challenge_method=S256`, `state`, `nonce`; cookie `__Host-adc-login` (Secure, HttpOnly, Path=/, Max-Age 600); two calls yield different state/nonce/verifier | BeginLogin; NFR-008 |
| IT-AUTHN-03 | BeginLogin with IdP discovery down | T1 | `mock-oidc` outage before first discovery | `*UnavailableError{Dependency: idp}` | BeginLogin; §6.4 IdP row |
| IT-AUTHN-04 | CompleteLogin precondition failures | T1 | (a) no state cookie; (b) `state` mismatch; (c) `nonce` mismatch; (d) state cookie expired (fake clock +11 min); (e) ID token: wrong `aud`, wrong `iss`, expired, bad signature, `alg=none` | `*UnauthenticatedError{Cause: loginFailed}` → 401 for all; no session cookie; audit `login` outcome `failed` | CompleteLogin; FR-001, FR-160 |
| IT-AUTHN-05 | Role resolution and session postconditions | T1 | `mock-oidc` issues tokens with groups `[adc-admins]`, `[other]`, no groups claim | admin / user / user (+ warn log `missing groups claim`); cookie `__Host-adc-session` (Secure, HttpOnly, SameSite=Lax, TTL 8 h); payload decrypts to `sub, iss, role, iat, exp, sid` and contains **no IdP tokens**; audit `login` success | CompleteLogin; FR-002, FR-003, ADR-010 |
| IT-AUTHN-06 | CompleteLogin is single-use | T1 | replay the same callback request | second call `*UnauthenticatedError{loginFailed}` (IdP rejects code reuse) | CompleteLogin (idempotency "no") |
| IT-AUTHN-07 | Authenticate cookie failures | T1 | missing cookie; tampered ciphertext; expired (fake clock +8 h); idle > 1 h | `*UnauthenticatedError` → HTTP 401 `unauthenticated` | Authenticate; FR-001 |
| IT-AUTHN-08 | Key rotation and sliding renewal | T1 | keyset [k1]; issue cookie; rotate keyset to [k2, k1]; authenticate; advance clock to < 25 % TTL remaining | cookie verified with k1; renewal `Set-Cookie` encrypted with k2; after removing k1 old cookie → 401 | Authenticate (concurrency: key rotation) |
| IT-AUTHN-09 | Bearer tokens | T1 | JWT with `aud=adc-api`; wrong `aud`; unknown `kid` (IdP rotated); JWKS endpoint down with cached keys (fake clock +23 h, +25 h) | principal; 401; one JWKS refetch then success; cached keys accepted at 23 h, 401 at 25 h | Authenticate; FR-001 |
| IT-AUTHN-10 | CSRF on unsafe methods | T1 | cookie session `PUT /api/v1/prompts/p` without / with wrong / with correct `X-CSRF-Token`; bearer client without header | `*CSRFError` → 403 `csrf`, 403 `csrf`, 200; bearer 200 | Authenticate; NFR-008 |
| IT-AUTHN-11 | Logout idempotent | T1 | logout twice; logout without session | cookie cleared each time; end-session URL returned when IdP advertises it; no error | Logout |
| IT-AUTHN-12 | Concurrency | T1 (`-race`) | 200 goroutines `Authenticate` with mixed valid/invalid cookies during a keyset reload | no race; results identical to sequential evaluation | Authenticate ("stateless") |

### 2.2 PolicyEngine (C3, 04 §4.2.2) — IT-PE

*Revised 2026-12-10 (`00` §13.5):* associations are **contains** relations. The **containing**
object's adminRelate governs every change to its contained lists; the contained object's
adminConnect governs *adding* it; the contained object's adminRelate plays no role. The earlier
"either endpoint" and "relative order of protected items" expectations are removed from IT-PE-02,
-03, -07, -10 and -11. The full permission matrix through the API is suite IT-PM (§3.1). The
contract tests below run the PolicyEngine in-process (T0/T1) and pin the algorithm of 04 §4.2.2.
*Revised 2026-12-10 r2–r5 (04 §4.2.2):* Endpoint is an admin-only kind with adminEdit set by
default; a Worker's Endpoint subscription list (AS-11) and an Endpoint's Credential reference
(AS-12) are contained lists like any other; the harness-selection rule, its reason code and
`HarnessDefaults` and the template-instantiation action are withdrawn (IT-PE-17 withdrawn;
IT-PE-06/09/11/12/18/21 revised; IT-PE-22…26 added). *Revised 2026-12-10 r6 (`00` §18.6,
ADR-011; 04 §4.2.2; 05 §2.2.1):* the hard-coded `AdminOnlyKinds` list is withdrawn; the engine
is constructed with the configured `KindDefaults` (Helm `defaults.<kind>.permissions`) and
derives admin-only creation from each kind's configured `adminEdit` default — no kind, Endpoint
included, is special-cased. Every table test runs with the shipped defaults **and** with the
flipped variant (all `adminEdit` defaults inverted); IT-PE-09/22 revised, IT-PE-27…31 added.


| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-PE-01 | Precondition violations are fail-safe | T0 | `AuthorizeChange(p, nil, nil, …)`; `before`/`after` with different `Ref`; `after` of a different kind | `Decision{Allowed:false}` (no panic) for user and admin; logged as programming error | AuthorizeChange Pre; I-18 |
| IT-PE-02 | Unresolvable contained-object flags (*Revised 2026-12-10*) | T0 | user adds Model `ghost` for which `TargetFlags` returns `ok=false` to an open Worker; user removes `ghost` from an open Worker; same removal from a Worker with adminRelate | add → `adminConnect` (flags treated as all set, fail-safe); removal from the open Worker → **allowed** (contained flags not consulted for removal); removal from the adminRelate Worker → `adminRelate` with `Resource` = the Worker | AuthorizeChange; FR-015, FR-017; 04 §4.2.2 steps 4–5 |
| IT-PE-03 | Determinism and ordering (*Revised 2026-12-10*) | T0 | crafted request of 04 §5.8 (Worker `w` with adminRelate: add Model `fable` (adminConnect), remove Prompt `p`, set `adminEdit`) evaluated 1 000× and with shuffled association order | identical `Decision`; 4 reasons sorted by (code, resource): `adminConnect Model/fable`, `adminRelate Worker/w (model +fable)`, `adminRelate Worker/w (chain −p)`, `flagsAdminOnly Worker/w`; each `adminRelate` reason carries `Resource` = `Worker/w` and the changed `Association` | AuthorizeChange Post; FR-023; AC-PERM-27 (cause) |
| IT-PE-04 | admin short-circuit (property) (*Revised 2026-12-10 r2–r5*) | T0 | `rapid`: random kinds (all seven incl. Endpoint), flags, before/after diffs incl. `endpointRefs` and Endpoint `credentialRef`, principal admin | always `Allowed` for `AuthorizeChange`, `AuthorizeAction` (except withdrawn `invoke`, IT-PE-12) | FR-003, FR-010 |
| IT-PE-05 | Monotonicity in flags (property) | T0 | random user change; set one more flag on any involved object | a denied decision never becomes allowed | 04 §4.2.2 test obligation |
| IT-PE-06 | AllowedActions consistent with decisions (property, *Revised 2026-12-10 r2–r5*) | T0 | random object (all seven kinds) + principal | `Update` == `AuthorizeChange(before, before+descriptionEdit)`; `Delete` == delete decision; `ChangeFlags` == flag-change decision; `RevealValue/WriteValue` == `AuthorizeAction`; `ChangeContainedLists` == decision for any contained-list change of `obj` (incl. `endpointRefs` on a Worker and `credentialRef` on an Endpoint); `ProtectedAssociations` == all contained entries when `ChangeContainedLists=false`, else empty; no `Invoke` and no `SetHarnessOverride` field (Withdrawn (2026-12-10 r2: one harness for all Workers)) | AllowedActions Post; UI-3…UI-7 |
| IT-PE-07 | Prompt-chain diff under contains rules (*Revised 2026-12-10*) | T0 | Worker chain `[p-safety, A(inline), B(inline), p-base]` where `p-safety` has adminRelate. Container Worker **without** adminRelate: (a) insert `p-style`; (b) move `p-base` to front; (c) remove `p-safety`. Container Worker **with** adminRelate: (d) insert `p-style`; (e) swap `p-safety`/`p-base`; (f) remove `p-base`; (g) edit inline text `A` only; (h) move inline `B` before `p-safety` (promptRef subsequence unchanged) | (a)(b)(c) allowed (contained `p-safety`'s adminRelate irrelevant); (d)(e)(f) one `adminRelate` reason each with `Resource` = Worker; (g)(h) allowed for the user (inline items governed by adminEdit only while the promptRef subsequence is unchanged, proposed DM-Q-14) | FR-017, FR-020, DM-INV-12; AC-PERM-15/30 (cause) |
| IT-PE-08 | Re-save is not an add | T0 | Worker already contains adminConnect Model `fable`; user edits description and re-saves | allowed (DM-INV-11 "re-saving … is not an add") | FR-015 |
| IT-PE-09 | Create rules (*Revised 2026-12-10 r6*) | T0 | shipped `KindDefaults`: user creates Worker with the configured default flags; with `adminRelate:true`; user creates Model, Endpoint with the configured default flags; admin creates Model with `adminEdit:false`; admin creates Endpoint with `adminConnect:true` | allowed; `flagsAdminOnly`; `adminOnlyKind` each (+ no `flagsAdminOnly`) — because their configured `adminEdit` default is set; allowed; allowed. *(Harness-profile cases: Withdrawn (2026-12-10 r2: no per-Worker harness, DM-INV-27 withdrawn).)* | FR-010…FR-012; DM-INV-07/10; `00` §18.6 |
| IT-PE-10 | Delete of a containing object (*Revised 2026-12-10*) | T0 | user deletes (a) Worker with adminRelate set containing ≥ 1 object; (b) Worker with adminRelate set and empty lists; (c) open Worker containing `p-safety` (adminRelate on the Prompt); (d) Worker with adminEdit set | (a) `adminRelate` (FR-021, proposed Q-28); (b) allowed; (c) allowed (contained flags irrelevant); (d) `adminEdit` | FR-021, DM-INV-23; AC-PERM-20 (cause) |
| IT-PE-11 | Association attribute changes (*Revised 2026-12-10 r2–r5*) | T0 | user edits a Credential binding on rule `r1` (change `format`, header name, encoding) of (a) a Connection with adminEdit cleared and adminRelate set; (b) a Connection with adminEdit cleared, adminRelate unset, binding to `pinned-token` (adminRelate on the Credential); (c) a GitRepository (thin shell) with adminEdit cleared and adminRelate set | (a) `adminRelate` per changed entry, `Resource` = the Connection; (b) allowed; (c) `adminRelate`, `Resource` = the GitRepository. *(Connection `inbound` attributes, `connectionRefs[].outbound` and `inbound.targetModel`: Withdrawn (2026-12-10 r2–r3: Connection is egress only; no inbound target).)* | FR-020, DM-INV-12; AC-PERM-16 (cause) |
| IT-PE-12 | AuthorizeAction table (*Revised 2026-12-10 r2–r5*) | T0 | actions × {admin, user} × Credential adminEdit {set, unset} × source {managed, existing} × consumer {Model, Connection, Endpoint} | `revealValue`: user+set → `credentialValue`; `writeValue`/`refreshValue`: user+set → `adminEdit`; source type and consumer never change the decision; `invoke` (withdrawn): `Allowed=false` with **no** reason for every principal and never issued by C2 (static check: no caller). *(Template instantiation action: Withdrawn (2026-12-10 r2: C12 withdrawn).)* | AuthorizeAction; FR-016, FR-042 |
| IT-PE-13 | FR-042 implication (property) | T0 | random Credential/principal | `WriteValue ⇒ RevealValue` and `¬RevealValue ⇒ ¬WriteValue` (write-only never needed in the MVP matrix) | FR-042 (not covered by 08, §7.2) |
| IT-PE-14 | Fuzz robustness | T0 (fuzz) | `FuzzAuthorizeChange` over decoded random manifests (via `ObjectCodec.Decode`) | no panic; any internal error → deny | NFR-007; 04 C3 failure modes |
| IT-PE-15 | Goroutine safety and latency | T1 (`-race`) | 64 goroutines × 10 000 decisions on a 500-object snapshot | no race; p99 < 1 ms | Concurrency "pure, goroutine-safe"; timeout < 1 ms |
| IT-PE-16 | Contained object's adminRelate never changes a decision (property, new) | T0 | `rapid`: random user change; toggle adminRelate on any **contained** object of the change | decision identical before/after the toggle | 04 §4.2.2 test obligation; `00` §13.5; AC-PERM-30 (cause) |
| IT-PE-17 | Harness override is admin-only | — | — | **Withdrawn (2026-12-10 r2–r5: one harness for all Workers set in the Helm values, `00` §14.5; DM-INV-27 and the harness-selection reason withdrawn)** | — |
| IT-PE-18 | Credential-containing kinds as containers (new; *Revised 2026-12-10 r2–r5*) | T0 | user (adminEdit cleared on the container) changes: Model `credentialRef` (AS-6); Connection rule binding (AS-7); GitRepository rule binding (AS-9); Endpoint `credentialRef` (AS-12) — each with container adminRelate set / unset, and new Credential with adminConnect set / unset | container adminRelate set → `adminRelate` (`Resource` = container); unset + adding adminConnect Credential → `adminConnect` (`Resource` = Credential); unset + Credential without adminConnect → allowed. *(Connection `inbound.sharedSecretRef` (AS-8) and the GitRepository top-level `credentialRef`: Withdrawn (2026-12-10 r2).)* | FR-015, FR-017, FR-184; DM-INV-11/12; AC-PERM-11/16, AC-ENDPOINT-22 (cause) |
| IT-PE-19 | adminRelate on objects that contain nothing (new) | T0 | admin sets adminRelate on Prompt and Credential; user edits them and uses them in containers | no decision changes anywhere (FR-018; proposed Q-28 / DM-Q-12) | FR-018 |
| IT-PE-20 | Composite FR-019 (new) | T0 | user adds open Model to (a) Worker with adminEdit set; (b) Worker with adminRelate set; (c) Worker with both; (d) open Worker adding `stub-locked` | (a) `adminEdit`; (b) `adminRelate`; (c) `adminEdit` + `adminRelate`; (d) `adminConnect` | FR-019, DM-INV-13; AC-PERM-19 (cause) |
| IT-PE-21 | ProtectedAssociations shape (new; *Revised 2026-12-10 r2–r5*) | T0 | `AllowedActions` for `bob` on Worker `at-rel-src` (adminRelate) and on `at-beta`; on Endpoint `ep-user-rel` (adminRelate, adminEdit cleared) | `at-rel-src`: `ChangeContainedLists=false`, `ProtectedAssociations` = every chain item, Model, Connection, GitRepository and **Endpoint subscription** entry with `container` = the Worker; `at-beta`: `ChangeContainedLists=true`, empty list; `ep-user-rel`: its Credential reference protected | AllowedActions; UI-6; AC-PERM-15 (cause) |
| IT-PE-22 | Endpoint is admin-only under the shipped defaults (new r2–r5; *Revised 2026-12-10 r6*) | T0 | shipped `KindDefaults`: user creates Endpoint (any type, configured default flags); admin creates; `AdminOnlyCreate(Endpoint)` | user → `adminOnlyKind`; admin allowed; `AdminOnlyCreate(Endpoint)` = true **because** `defaults.endpoint.permissions.adminEdit` is true (shipped `{adminEdit: true, adminConnect: false, adminRelate: false}`) — with the default unset the user is allowed (IT-PE-28) | FR-011, FR-012; DM-INV-07; 04 §4.2.2 step 1; AC-ENDPOINT-05 (cause) |
| IT-PE-23 | Endpoint update, enable / disable (new r2–r5) | T0 | user changes `description`, `type`, webhook settings, `internal`/`external` side flags (enable, disable) on (a) `ep-bearer` (adminEdit set); (b) `ep-user` (adminEdit cleared) | (a) `adminEdit` for every change incl. side flags (enable/disable is an update, not a separate action); (b) allowed | FR-174; 04 §4.2.2 step 2; spec §5 Endpoint rows; AC-ENDPOINT-07 (cause) |
| IT-PE-24 | Subscribe / unsubscribe (AS-11) (new r2–r5) | T0 | user adds to a Worker's `endpointRefs` (a) `ep-open` (flags unset) on an open Worker; (b) `ep-locked` (adminConnect) on an open Worker; (c) `ep-open` on `at-rel-src` (adminRelate); user removes (d) `ep-locked` from an open Worker; (e) any Endpoint from `at-rel-src`; (f) re-saves an existing `ep-locked` subscription unchanged | (a) allowed; (b) `adminConnect`, `Resource` = Endpoint; (c) `adminRelate`, `Resource` = Worker; (d) allowed (Endpoint flags never block removal); (e) `adminRelate`; (f) allowed (re-save is not an add) | FR-177, FR-015, FR-017; DM-INV-11/12; AC-ENDPOINT-20/21 (cause) |
| IT-PE-25 | Endpoint Credential reference (AS-12) (new r2–r5) | T0 | user changes `credentialRef` of (a) `ep-user` (adminEdit cleared, adminRelate unset) to an open Credential; (b) to `restricted-token` (adminConnect); (c) of `ep-user-rel` (adminRelate); (d) of `ep-bearer` (adminEdit set) | (a) allowed; (b) `adminConnect`, `Resource` = Credential; (c) `adminRelate`, `Resource` = Endpoint; (d) `adminEdit` (+ `adminRelate` only if set) | FR-184; 04 §4.2.2 steps 2, 4, 5; AC-ENDPOINT-22 (cause) |
| IT-PE-26 | Deleting containers with adminRelate (Endpoint and subscriptions) (new r2–r5) | T0 | user deletes (a) `ep-user-rel` (adminRelate, has a Credential); (b) an `open` Endpoint with adminRelate and no Credential, adminEdit cleared; (c) Worker with adminRelate and ≥ 1 subscription only; (d) Worker with adminRelate and no contained entries | (a) `adminRelate`; (b) allowed; (c) `adminRelate`; (d) allowed (blocking by subscribers is `*ReferencedError`, not a policy decision, IT-API-35) | FR-021, FR-183; DM-INV-23; 04 §4.2.2 step 6 |
| IT-PE-27 | `KindDefaults.AdminOnlyCreate` table (new r6) | T0 | `AdminOnlyCreate(k)` for all seven kinds with `shipped.yaml`, `k.yaml`, `k2.yaml`, `flipped.yaml` (§4); an unknown kind | shipped: true for Model, Connection, GitRepository, Credential, Endpoint, false for Worker, Prompt; K: Endpoint and Credential false; K2: Model, Connection, GitRepository false, Worker and Prompt true; flipped: exact inverse of shipped; unknown kind → true (fail-safe) | KindDefaults.AdminOnlyCreate; FR-012; DM-INV-07; `00` §18.6 |
| IT-PE-28 | Modified defaults let users create Endpoints and Credentials (new r6) | T0 | variant K: user creates (a) an Endpoint of each type and (b) a Credential, with flags equal to the configured defaults; (c) the same with `adminEdit:true`; (d) a Model; then (e) user subscribes an open Worker to the user-created Endpoint, (f) changes its `credentialRef` with `adminRelate` set on it by an admin | (a), (b) allowed; (c) `flagsAdminOnly` (DM-INV-10: users create with the configured defaults); (d) `adminOnlyKind`; (e) allowed; (f) `adminRelate` — the rest of the algorithm is unchanged for user-created objects | FR-011, FR-012, FR-145; DM-INV-07, DM-INV-10; `00` §18.6; AC-PERM-32 (cause) |
| IT-PE-29 | Generated table test with flipped defaults (new r6) | T0 | the IT-PM matrix expanded in-process (no API) with `shipped.yaml` and `flipped.yaml` | every create cell follows the configured `adminEdit` default (flipped: Worker and Prompt admin-only, the other five user-creatable); all non-create cells identical between the two runs | 04 §4.2.2 test obligation (r6); NFR-007 |
| IT-PE-30 | No Endpoint special case (property, new r6) | T0 | `rapid`: random `KindDefaults`, random create/update/delete/contained-list changes; compare an Endpoint and a Connection with identical flags, defaults and container shape (association role mapped) | identical decisions and reason codes; `create admin-only ⇔ configured adminEdit default` holds for every kind | 04 §4.2.2 property "create admin-only ⇔ configured adminEdit default"; `00` §18.6 |
| IT-PE-31 | Construction and withdrawn symbols (new r6) | T0 (+ static) | `NewPolicyEngine` with a `KindDefaults` lacking `endpoint`; with all kinds; static check of `pkg/authz` | missing kind → error naming `defaults.endpoint` (start-up refuses, FR-144); full map → engine; no exported `AdminOnlyKinds` and no comparison of a kind with `Endpoint` (or any kind constant) in the decision code (AST check) | NewPolicyEngine; 04 §4.2.2; ADR-011 |

### 2.3 ObjectStore facade (C4, 04 §4.2.3) — IT-OS

Setup unless stated: T1, `git-http` remote with seeded fixture tree
`test/fixtures/console/baseline/` (ConfigMap envelopes, 05 §2.0), `memstore` StorageBackend +
StatusStore and `fake-argo` (both pass their contract suites), fake clock. *Revised 2026-12-10:*
the former fake ClusterReader is replaced by these two fakes throughout.

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-OS-01 | Store not started | T1 | call `Snapshot`/`Mutate` before initial clone completes | `*UnavailableError{git}`; API `/readyz` 503 | Snapshot Pre; E34 |
| IT-OS-02 | Read-your-writes across replicas | T1 | two stores A, B on same remote; A `Mutate` → commit C; B `Snapshot(ctx, C)` | B fetches; `Commit()` == C or descendant; within 2 s | Snapshot Post; §6.1 |
| IT-OS-03 | minCommit failures | T1 | (a) unknown SHA and `git-http` down; (b) remote stalls fetch > 2 s | (a) `*UnavailableError{git}`; (b) `*TimeoutError` | Snapshot errors |
| IT-OS-04 | Snapshot immutability and indexes (*Revised 2026-12-10*) | T1 | take S1; Mutate; compare | S1 unchanged; `List` sorted by name; `Referrers(Model/stub-a)` = containing Workers; `RuntimeAgentOwner("at-alpha-stub-a")` = (at-alpha, stub-a); `Flags` equals `spec.permissions` of the decoded `spec.yaml` after defaulting | Snapshot Post; FR-031 |
| IT-OS-05 | Mutate postconditions (*Revised 2026-12-10*) | T1 | create Prompt | exactly one new commit on `gitops.branch`; parent = previous head; local snapshot already contains it when `Mutate` returns; `Versions[Prompt/x]` == blob SHA of `console/prompts/x.yaml`; the file equals `Codec().Encode` output (ConfigMap `prompt.x`) | Mutate Post; FR-131 |
| IT-OS-06 | Build errors abort | T1 | `Build` returns each of `*ValidationError`, `*ForbiddenError`, `*ReferencedError`, `*AlreadyExistsError` | same error type returned; remote head unchanged; no push attempted (`git-http` push counter 0) | Mutate errors |
| IT-OS-07 | IfMatch against latest tree | T1 | load version V; out-of-band commit changes the same file; `Mutate` with `IfMatch=V` | `*ConflictError{Expected:V, Actual:V'}`; nothing pushed | Mutate; FR-034 |
| IT-OS-08 | IfMatch "" (must not exist) | T1 | `IfMatch[ref]=""` for an existing object | `*ConflictError` (API maps create collisions to 409 `alreadyExists`, IT-API-01) | Mutate |
| IT-OS-09 | Non-fast-forward retry re-runs Build | T1 | `git-http` hook pushes one foreign commit between fetch and push | success; `Retries=1`; `Build` invoked twice; second invocation saw the foreign commit's tree | Mutate concurrency; §6.2 |
| IT-OS-10 | Retries exhausted | T1 | hook injects a foreign commit before each of 4 push attempts | `*ConflictError` with `retriesExhausted`; our change absent from remote; jittered back-off 100–400 ms observed on fake clock | Mutate; 04 C4 failure modes |
| IT-OS-11 | TOCTOU re-validation (*Revised 2026-12-10*) | T1 | user saves Worker adding `stub-a`; hook makes an admin commit before our push that (a) sets `stub-a` adminConnect; (b) deletes Prompt `p-style` used by the save; (c) sets adminRelate on the Worker | (a) `*ForbiddenError{adminConnect}`; (b) `*ValidationError` (reference); (c) `*ForbiddenError{adminRelate}`; nothing committed | UC-7 7a/7b; AC-PERM-13 (cause) |
| IT-OS-12 | In-process serialisation | T1 (`-race`) | 20 goroutines create 20 different Prompts; 10 goroutines update the same Prompt with the same `IfMatch` | 20 commits, linear history, all files present; exactly 1 of 10 succeeds, 9 `*ConflictError` | Mutate concurrency |
| IT-OS-13 | Cross-replica serialisability | T1 | stores A and B: A adds Model `stub-b` to Worker `w`; B (admin) deletes Model `stub-b` concurrently, repeated 100× with randomised timing | in every run exactly one outcome: (Worker contains stub-b ∧ Model exists) or (Model deleted ∧ Worker save rejected 422/409); never a dangling reference in the final tree | §6.2; FR-031, FR-035 |
| IT-OS-14 | Secret leak propagates | T1 | `Build` output contains a `KnownSecrets` value | `*SecretLeakError`; no push | Mutate; FR-132 |
| IT-OS-15 | Mutate deadline | T1 | remote stalls receive-pack 20 s | `*TimeoutError` after 15 s; remote ref unchanged or (if the server completed later) the next `Snapshot` contains exactly one commit with the request's `Console-Trace-Id` | Mutate timeout |
| IT-OS-16 | Lifecycle algorithm (*Revised 2026-12-10 r2–r5*) | T1 | table over `memstore` live objects + status ConfigMaps, `fake-argo` and git ancestry fixtures (`test/fixtures/lifecycle/*.yaml`): rules 1–8 of 04 §6.1 incl. absent-in-git with object ConfigMap → `Deleting`, `in-use` finalizer > 5 min → `Error/InUse`, undecodable manifest (`EnvelopeInvalid`, `UnsupportedSchemaVersion`, `InvalidSpec`), ArgoCD revision not descendant, `OperationPhase=Running`, live change-id mismatch, per-resource `OutOfSync`, ArgoCD `Failed` (VAP rejection message), status ConfigMap absent, status `object-uid` ≠ live UID, `observedChangeId` ≠ change-id, `observedSpecHash` ≠ `sha256(spec.yaml)`, `Ready=Unknown`, `Ready=True`, partial reasons (`SomeRuntimeAgentsNotReady`), non-partial `Ready=False`, stale cache 61 s, `SyncTimeout`; Endpoint rows: `IngressReady=False` / `DNSReady=False` → `Error`, `ProxyConfigLoaded=False` → `Degraded`, `Enabled=False, Disabled` → `Ready` (informational, DM-Q-19) | each row yields the documented state/reason; Worker with `NoModels` yields `Synced` (never `Ready`, 05 §3.6). *(`ReasoningDisabledByPlatform` → `Degraded`: Withdrawn (2026-12-10 r3: reasoning flag withdrawn).)* | Status; FR-134, FR-075; 05 §3.8; 06 §8 |
| IT-OS-17 | Status when cluster cache stale (*Revised 2026-12-10*) | T1 | `memstore` reports stale > 60 s (Get/List `*UnavailableError{kubernetes}`); `fake-argo.HasSynced=false` | per-object state `Unknown`, no error returned | Status errors |
| IT-OS-18 | Watch ordering and resume | T1 | subscribe; 50 status changes on 5 objects (status ConfigMap updates); reconnect | per-object order preserved; initial `SYNC` marker after current state; duplicates possible but `(ref, resourceVersion)` unique after client dedupe; ctx cancel closes the channel within 100 ms | Watch |
| IT-OS-19 | Out-of-band invalid manifest (*Revised 2026-12-10*) | T1 | foreign commits write (a) `console/prompts/bad.yaml` that is not a ConfigMap envelope; (b) envelope with `schema-version: v9`; (c) valid envelope with an unknown field in `spec.yaml` | `bad` exposed with `Error/EnvelopeInvalid`, `Error/UnsupportedSchemaVersion`, `Error/InvalidSpec` respectively; all other objects readable; mutations on other objects succeed | 04 C4 failure modes; AC-GITOPS-07 |
| IT-OS-20 | Snapshot age when fetch fails | T1 | `git-http` down for 3 fetch intervals | reads served; `X-ADC-Snapshot-Age` ≥ 60 s; `adc_gitops_snapshot_age_seconds` gauge increases | §6.4 git row |
| IT-OS-21 | Status carries Worker Endpoint URLs (new; *Revised 2026-12-10 r2–r5*) | T1 | status ConfigMap of `worker.at-alpha` with `runtimeAgents[]` and `endpointUrls[]` (one entry per subscribed Endpoint: `ep-bearer` routed, `ep-off` disabled) | `LifecycleStatus.RuntimeAgents` per agent with `state`, `reason` and `endpointUrls[]` (`endpoint`, `type`, `modes`, `internal`, `external`, `disabled`, `routed`) copied unchanged from `status.yaml`; Conditions copied | Status; FR-075, FR-078, FR-175 |
| IT-OS-22 | Codec-independent snapshot (new) | T1 | same baseline tree encoded with the `crdfake` codec; build a snapshot with that backend's `Codec()` | `Snapshot` content (refs, flags, associations, versions as blob SHAs of the respective files) is equal modulo `Version`; no code path outside the codec inspects envelope keys | 04 §1.3 item 4; IT-SWAP |
| IT-OS-23 | Snapshot Endpoint indexes (new r2–r5) | T1 | baseline with `ep-bearer` (Credential `ep-bearer-token`) subscribed by `at-alpha`, `at-beta`, `at-locked`, `at-rel-src`; `ep-open` subscribed by `at-beta` | `EndpointUsingCredential("ep-bearer-token")` = `ep-bearer`; unused Credential → `ok=false`; `Subscribers("ep-bearer")` = the four Workers sorted; `Referrers(Endpoint/ep-open)` = `[Worker/at-beta]`; `Referrers(Credential/ep-bearer-token)` = `[Endpoint/ep-bearer]` | Snapshot; DM-INV-35, FR-183 |
| IT-OS-24 | TOCTOU re-validation for Endpoints (new r2–r5) | T1 | (a) `bob` saves Worker subscribing `ep-open`; hook makes an admin commit before our push that sets `ep-open` adminConnect; (b) admin creates Endpoint `e2` referencing Credential `c`; concurrent commit makes `ep-bearer` reference `c`; (c) admin deletes Endpoint `ep-open` while `bob` subscribes a Worker to it | (a) `*ForbiddenError{adminConnect}`; (b) `*ValidationError` `CredentialAlreadyUsedByEndpoint` (DM-INV-35); (c) exactly one of: delete succeeds and the save fails with `*ValidationError` (reference), or the save succeeds and the delete fails with `*ReferencedError`; nothing dangling in the final tree | UC-7 7a; FR-177, FR-183; DM-INV-35/38 |

### 2.4 GitOpsWriter (C4 internal, 04 §4.2.4) — IT-GOW

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-GOW-01 | Head with invalid credentials | T1 | `git-http` returns 401/403 | `*UnavailableError{git}`; metric `adc_gitops_commits_total{outcome="unavailable"}` unchanged (Head is not a commit) | Head |
| IT-GOW-02 | Stale base SHA | T1 | `Commit{Parent: H0}` after remote moved to H1 | `*ConflictError`; remote head H1 | Commit Pre; §6.2 |
| IT-GOW-03 | Concurrent commits from the same parent | T1 | two writers (separate clones) `Commit{Parent: H0}` released simultaneously by a barrier, 200 iterations | exactly one succeeds per iteration; loser `*ConflictError`; no merge commits ever created | Commit concurrency |
| IT-GOW-04 | Paths outside `console/` | T1 | `Writes["argocd/app.yaml"]`, `Deletes["../x"]` | rejected before any network I/O (`*ValidationError`, 04 §4.1) | Commit Pre |
| IT-GOW-05 | Canonical serialisation (*Revised 2026-12-10*) | T1 | commit the same object built from differently ordered maps; commit an object carrying `status`, `managedFields`, `uid`, `resourceVersion`, `finalizers` | byte-identical files equal to `Codec().Encode` (envelope order of 05 §2.0, `spec.yaml` block scalar with keys in Go struct order); forbidden fields absent | Commit Pre; 05 §8.1; DM-INV-31 |
| IT-GOW-06 | Commit message and identity | T1 | commit with actor `sub-bob` role user, verb update, change-id U, trace id T | subject `update <kind>/<name> by sub-bob`; trailers `Console-Actor: sub-bob`, `Console-Role: user`, `Console-Change-Id: U`, `Console-Action: update`, `Console-Trace-Id: T`; author = committer = `gitops.commitAuthor`; no user e-mail anywhere in the commit object; every written ConfigMap has annotation `console.adc.dev/change-id: U` | Commit Post; FR-004, FR-131 |
| IT-GOW-07 | Secret scan encodings | T1 | `KnownSecrets=[CANARY-x-…]` and a written file containing it raw / base64 / base64url / split across YAML folded lines inside `spec.yaml` / hex / URL-encoded | `*SecretLeakError{Files}` for every case (folded-line case caught because the scan runs on parsed `spec.yaml` scalar values as well as bytes); no push; `adc_secret_scan_blocks_total` +1 | Commit errors; FR-132 |
| IT-GOW-08 | Ambiguous push, server accepted | T1 | `git-http` applies receive-pack then resets the connection | retry fetches; finds commit with identical tree + `Console-Trace-Id`; returns its SHA; remote has exactly one such commit | Commit idempotency |
| IT-GOW-09 | Ambiguous push, server rejected | T1 | connection reset before ref update | retry pushes once; exactly one commit | Commit idempotency |
| IT-GOW-10 | ReadTree | T1 | unknown SHA; known SHA with non-console files in the repo | `*NotFoundError`; map contains only `console/**` manifests | ReadTree |
| IT-GOW-11 | Atomic writes + deletes | T1 | one commit with 2 writes and 1 delete | single commit containing all three changes | Commit Post; FR-131 |
| IT-GOW-12 | Timeout | T1 | remote stalls 12 s | `*TimeoutError` at 10 s; remote ref unchanged | Commit timeout |
| IT-GOW-13 | Real git server parity | T3 (Gitea) | re-run IT-GOW-02/03/06/08 against Gitea over HTTPS with token auth and branch protection "only bot may push" | identical results; a push by a non-bot Gitea user is rejected by the server | Commit; D-Q-04 |

### 2.5 Storage: StorageBackend, ObjectCodec, StatusStore, ArgoStatusReader (C4/C6, 04 §4.2.5, 05 §10.1)

*New 2026-12-10 (ADR-001, `00` §13.11).* These suites replace IT-CR. Unless stated, the
implementation under test is the MVP **`configmap`** backend; every IT-CODEC/IT-SB/IT-SS row is
part of the shared `contracttest` package and is also run against `memstore` (T1) and the
test-only `crdfake` backend (T2 variant `crdfake`, §3.5.1). Rows marked *(configmap)* assert
ConfigMap-specific representation and are replaced by the backend's own representation goldens
for `crdfake`.

#### 2.5.1 ClusterReader (former 04 §4.2.5) — IT-CR — Withdrawn

| ID | Former purpose | Status |
|---|---|---|
| IT-CR-01 | Not synced | Withdrawn (2026-12-10: ClusterReader replaced by StorageBackend, 04 §4.2.5); re-homed as IT-SB-01 |
| IT-CR-02 | Observed object fields | Withdrawn (2026-12-10: console CRDs replaced by ConfigMaps + status ConfigMaps); re-homed as IT-SB-02 and IT-SS-01 |
| IT-CR-03 | ArgoCD Application mapping | Withdrawn (2026-12-10: moved to ArgoStatusReader); re-homed as IT-ARGO-01 |
| IT-CR-04 | RequestRefresh | Withdrawn (2026-12-10: moved to ArgoStatusReader); re-homed as IT-ARGO-02 |
| IT-CR-05 | RequestRefresh without RBAC | Withdrawn (2026-12-10: moved to ArgoStatusReader); re-homed as IT-ARGO-03 |

#### 2.5.2 ObjectCodec — IT-CODEC (golden: ConfigMap envelope encode/decode)

Golden files: `test/fixtures/storage/configmap/<kind>-<case>.yaml` (expected `Encode` output) and
`test/fixtures/storage/configmap/invalid/<case>.yaml` (decode error cases).

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-CODEC-01 | Encode golden per kind *(configmap)* (*Revised 2026-12-10 r2–r5*) | T0 | encode one fixture object per kind — Worker with chain/inline/Models/Connections/`endpointRefs`, Model with `effort: default`, Connection (egress only), GitRepository (thin shell), Prompt with multi-line text, Credential `managed` and `existing` with `remoteRef.properties` and `version`, Endpoint `webhook` with signature/payload settings and `bearer-token` with both side flags — also from differently ordered input maps | byte-identical to golden: `apiVersion: v1`, `kind: ConfigMap`, `metadata.name: <kind-lowercase>.<name>`, `namespace: adc-objects`, labels `console.adc.dev/managed: "true"`, `console.adc.dev/kind`, `console.adc.dev/name`, annotations `console.adc.dev/kind: <Kind>`, `console.adc.dev/schema-version: v1alpha1`, `argocd.argoproj.io/sync-wave` (Credential `-3`, Model/Prompt `-2`, Connection/GitRepository/Endpoint `-1`, Worker `0`), audit annotations and `change-id`; `data` has exactly the key `spec.yaml` written as a block scalar, keys in Go struct order, 2-space indent | Encode Post; 05 §2.0, §8.1; DM-INV-30; AC-GITOPS-10 (cause) |
| IT-CODEC-02 | Encode strips server and status fields | T0 | object with `status`, `uid`, `resourceVersion`, `managedFields`, `finalizers`, `generation` | none present in the output; `status` never in `spec.yaml`; no `status.yaml` key | Encode Post; DM-INV-31 |
| IT-CODEC-03 | Round trip (property) (*Revised 2026-12-10 r2–r5*) | T0 | `rapid` generator over all seven `<Kind>Spec` types (incl. `EndpointSpec`, optional fields, Unicode text, empty lists) | `Decode(Encode(x))` deep-equals `x` after defaulting; `Encode(Decode(b)) == b` for every golden | Encode/Decode; 05 §10.1 |
| IT-CODEC-04 | Defaults applied on decode (*Revised 2026-12-10 r6*) | T0 | manifests without `permissions` per kind, decoded with the shipped `KindDefaults` and with variant K; Endpoint without `internal`/`external`; `webhook` Endpoint without `webhook` settings | flags = the **configured** kind defaults (shipped: Model/Connection/GitRepository/Credential/Endpoint `adminEdit: true`, Worker/Prompt none; K: Endpoint and Credential none), reported as `PermissionsDefaulted` by the controller (IT-CTRL-19); other per-kind defaults (Endpoint sides, webhook signature, effort) are **not** filled by the codec — they are written explicitly at create (05 §2.2.1; IT-API-45); kind-independent JSON Schema defaults applied. *(Worker `invocationMode` default: Withdrawn (2026-12-10 r4: field withdrawn, IT-CODEC-12).)* | Decode Post; FR-011, FR-145; 05 §2.2, §2.2.1; DM-Q-23 |
| IT-CODEC-05 | Envelope errors *(configmap)* | T0 | not a ConfigMap; missing `console.adc.dev/kind` annotation; label/annotation kind mismatch; name ≠ `<kind>.<name-label>`; two data keys; `binaryData`; `status.yaml` key; missing `managed` label | `*ValidationError{code: EnvelopeInvalid}` with the offending path | Decode errors; DM-INV-30/31 |
| IT-CODEC-06 | Schema-version and spec errors (*Revised 2026-12-10 r2–r5*) | T0 | `schema-version: v9`; unknown field in `spec.yaml`; CEL rule violations (`open` Endpoint with `credentialRef`; `webhook` Endpoint without `credentialRef`; `webhook` settings on a `bearer-token` Endpoint; reserved Endpoint name `healthz`; Endpoint name 64 chars); type error (`adminEdit: "ture"`) | `UnsupportedSchemaVersion`; `InvalidSpec` with field path `spec.<…>` (or `metadata.name`) for each | Decode errors; 05 §2.2 point 1, §3.8; DM-INV-33/39 |
| IT-CODEC-07 | DecodeLive equals Decode | T0 | `unstructured` live ConfigMap (with `uid`, `resourceVersion`, `managedFields`, `finalizers`, `deletionTimestamp`) vs git bytes of the same object | equal logical object; server fields ignored by the logical object and exposed only via `StorageBackend.Get` metadata | DecodeLive; 05 §10.1 |
| IT-CODEC-08 | Path is backend-independent (*Revised 2026-12-10 r2–r5*) | T0 | `Path(kind, name)` for all seven kinds with the `configmap` and `crdfake` codecs | `console/<kind-plural>/<name>.yaml` for both (`gitops.path` honoured; Endpoint → `console/endpoints/<name>.yaml`) | Path; 05 §8.1, §10.3 |
| IT-CODEC-09 | Schema lookup | T0 | `Schema(Worker, v1alpha1)`; `Schema(Worker, v9)`; `SupportedSchemaVersions(Worker)` | embedded schema incl. CEL rules (same bytes as published `/api/schemas/worker/v1alpha1.json`, proposed); error for `v9`; `[v1alpha1]` | Schema; 05 §10.2 |
| IT-CODEC-10 | Spec hash stability | T0 | `sha256(data["spec.yaml"])` from git bytes vs from the live ConfigMap after an ArgoCD-style apply (YAML re-serialisation of `metadata` only) | identical (`observedSpecHash` input, 05 §2.4) | 05 §2.4; 04 §6.1 rule 5 |
| IT-CODEC-11 | Fuzz | T0 (fuzz) | `FuzzDecodeEnvelope` over random YAML/ConfigMaps | no panic; every failure is a `*ValidationError` with one of the three codes | Decode; NFR-007 |
| IT-CODEC-12 | Withdrawn fields are rejected (new r2–r5; *Revised 2026-12-10 r6*) | T0 | manifests carrying Worker `invocationMode`, `spec.runtime.harnessProfile`, `connectionRefs[].inbound`/`outbound`; Connection `inbound`; GitRepository access-mode, branch-prefix, `defaultBranch`, top-level `credentialRef`; Connection/GitRepository template reference; Model `reasoning`; Endpoint `generateCredential`; Model `effort: turbo` | `InvalidSpec` naming the field for each (unknown field, DM-INV-36); `effort` outside the `ModelEffort` enum → `InvalidSpec`. *(Model `effort: high` rejected by the codec: Withdrawn (2026-12-10 r6: `high` is a valid `ModelEffort`; whether it is allowed depends on the configured models list — API 422 `EffortNotAvailable`, IT-API-40; controller IT-CTRL-18).)* | Decode errors; 05 §3.2–§3.6; DM-INV-36, DM-INV-41; `00` §14.2, §14.3, §14.5, §16.3, §18.1, §18.7 |

#### 2.5.3 StorageBackend (configmap) — IT-SB

Setup: T2 envtest, namespaces `adc-objects`/`adc-status`, Helm-rendered VAP and RBAC; objects
written as the ArgoCD SA (impersonation) unless stated.

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-SB-01 | Not synced (← IT-CR-01) | T2 | start the backend with informers blocked (RBAC on `configmaps` in `adc-objects` temporarily missing) | `Get/List` → `*UnavailableError{kubernetes}`; console `/readyz` and controller `/readyz` false | Get/List Pre; E34 |
| IT-SB-02 | Live object fields (← IT-CR-02) | T2 | apply ConfigMap `worker.w` with change-id; controller adds finalizer; delete it | `Get` returns the logical object plus metadata: `uid`, `change-id`, spec hash input, `finalizers`, `deletionTimestamp` (after delete) within 2 s | Get Post |
| IT-SB-03 | Selection | T2 | ConfigMaps in `adc-objects` with and without `console.adc.dev/managed=true` (latter applied via break-glass); a console-looking ConfigMap in `default` | `List(kind)` returns only labelled objects of that kind in `adc-objects`, sorted by name; nothing from other namespaces | List; 05 §2.0 |
| IT-SB-04 | Watch | T2 | subscribe; create/update/delete 20 objects; restart the backend mid-way | events per object in order; at-least-once; after restart a full re-list followed by deltas; handler errors do not stop the watch | Watch |
| IT-SB-05 | Capabilities *(configmap)* | T1 | Helm `storage.configmap.validatingWebhook.enabled` false / true | `ServerSideSchemaValidation` false / true; `NativeStatus` false; `PerKindRBAC` false; `ComposesRuntimeObjects` false | Capabilities; 04 §4.2.5 |
| IT-SB-06 | RequiredClusterObjects match the chart | T2 | compare `RequiredClusterObjects()` with `helm template` output for both webhook settings | VAP + binding (+ ValidatingWebhookConfiguration only when enabled); **no** console CRDs | 05 §10.1; 04 C16 |
| IT-SB-07 | Stale cache | T2 | toxiproxy blackholes the API server for 61 s after sync | `Get/List` → `*UnavailableError{kubernetes}`; ObjectStore status `Unknown` (IT-OS-17) | Get/List errors |
| IT-SB-08 | Backend selection | T1 | `storage.backend` ∈ {`configmap`, `crd`, `kro`, `bogus`} in the MVP build | `configmap` → `Name()=="configmap"`; `crd` → available only in builds with the crd backend (test build: `crdfake`); `kro`/`bogus` → startup error naming `storage.backend` (FR-144) | 04 §9.1; FR-137 |

#### 2.5.4 StatusStore (configmap) — IT-SS

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-SS-01 | PutStatus creates the status ConfigMap *(configmap)* | T2 | `PutStatus(worker w, st)` as `adc-controller` SA | ConfigMap `adc-status/worker.w`, label `console.adc.dev/status: "true"`, kind/name labels, annotations `console.adc.dev/kind`, `schema-version`, `console.adc.dev/object-uid` = UID of `adc-objects/worker.w`; single key `status.yaml` decoding to `st` | PutStatus Post; 05 §2.4 |
| IT-SS-02 | UID mismatch replaces | T2 | delete and recreate `worker.w` (new UID); `PutStatus` | old status ConfigMap replaced (annotation = new UID), no stale conditions carried over | PutStatus Post; 04 C6 failure modes |
| IT-SS-03 | Idempotent SSA | T2 | `PutStatus` twice with equal `st` | second call performs no write (`resourceVersion` unchanged); field manager `adc-controller` | PutStatus idempotency |
| IT-SS-04 | Conflict | T2 | concurrent foreign update of the status ConfigMap between read and write | `*ConflictError`; retry succeeds | PutStatus errors |
| IT-SS-05 | GetStatus | T2 | existing / absent status | decoded `<Kind>Status` / absent signalled as `(nil, nil)` (I-36) | GetStatus |
| IT-SS-06 | DeleteStatus | T2 | delete after the object ConfigMap is gone; delete twice | status ConfigMap absent; second call `nil` | DeleteStatus |
| IT-SS-07 | Writer isolation | T2 | SubjectAccessReview / impersonated writes to `adc-status` by `adc-console`, ArgoCD application controller, `adc-inbound-proxy`, `adc-controller` | only `adc-controller` may create/update/delete; `adc-console` get/list/watch only; ArgoCD and proxy no access; `adc-status` is not an ArgoCD destination (Application/AppProject render) | 05 §2.4; 04 §7.5; NFR-006 |
| IT-SS-08 | Orphan sweep | T2 | status ConfigMap whose `object-uid` matches no live object (fake clock past the sweep) | deleted; status with a matching UID kept | 05 §2.4; 04 §6.3 |
| IT-SS-09 | Object ConfigMap untouched | T2 | 100 status writes for `worker.w` | `adc-objects/worker.w` `resourceVersion` unchanged (status never written to the object ConfigMap) | DM-INV-31; ADR-001 |
| IT-SS-10 | Size bound | T2 | GitRepository with 8 origins × 32 rules, all conditions set, `materializations` on a Credential with 3 consumers | status ConfigMap < 256 KiB (well below 1 MiB) | 05 §2.4 |
| IT-SS-11 | Endpoint status size and shape (new r2–r5) | T2 | `PutStatus(endpoint ep-bearer, st)` with 2 sides and 500 subscribers (Runtime Agents with internal and external URLs) | status ConfigMap < 256 KiB; `status.yaml` decodes to `EndpointStatus` (`enabled`, `modes`, `sides[]`, `subscribers[]`, `proxyConfigHash`, `usedBy`) | 05 §2.4, §3.8 |

#### 2.5.5 ArgoStatusReader — IT-ARGO

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-ARGO-01 | Application mapping (← IT-CR-03) | T2 | apply fixtures `test/fixtures/argocd/app-{synced,outofsync,running,failed,degraded,unknown}.yaml` | `ArgoAppState` (`SyncRevision`, `SyncStatus`, `Health`, `OperationPhase/Message`, `ReconciledAt`); `Resources` keyed by console ref, mapping ConfigMap `<kind>.<name>` → `ObjectRef{Kind,Name}` | ArgoApplication; ASM-02 (SP-14) |
| IT-ARGO-02 | RequestRefresh (← IT-CR-04) | T2 | call twice; then impersonate `adc-console` SA attempting a spec patch on the Application | annotation `argocd.argoproj.io/refresh: normal` set (idempotent); spec patch denied (05 §2.5 `adc-console-argo-refresh`, I-44) | RequestRefresh; ASM-03; §7.5 |
| IT-ARGO-03 | RequestRefresh without RBAC (← IT-CR-05) | T2 | remove `patch applications` from the Role | `*UnavailableError{kubernetes}`; caller (API) still returns 2xx for the mutation | RequestRefresh errors; FR-133 |
| IT-ARGO-04 | Not synced | T2 | informer blocked | `HasSynced=false`; `ArgoApplication` `ok=false`; lifecycle `Unknown` (IT-OS-17) | HasSynced |
| IT-ARGO-05 | Foreign resources ignored | T2 | Application status lists a non-console resource and a ConfigMap without the envelope naming | ignored in `Resources`; no error | ArgoApplication |

### 2.6 CredentialStore (C5, 04 §4.2.6) — IT-SW

*Revised 2026-12-10 (`00` §13.8):* the store reads **and** writes values of `managed` and
`existing` entries via ESO (PushSecret for writes, short-lived ExternalSecret for reveal); the
"external mode → `*ExternallyManagedError`" contract is withdrawn. Suite ID kept (`IT-SW`, from the
component's former name "SecretWriter"; renamed CredentialStore, 04 D-Q-22).
Setup: T2 envtest, namespace `adc-secrets`, ESO CRDs installed (**no ESO controller**: the test
plays ESO — it sets PushSecret/ExternalSecret `Ready` and writes reveal Secrets from fixtures),
Credential fixtures `test/fixtures/console/credentials/*.yaml`; store variants `k8s` (chart's
Kubernetes-backed store, Secret written directly, I-12) and `remote` (`secrets.pushToRemote=true`,
PushSecret). All tests capture logs/spans and run the canary scanner at the end (IT-SW-15).

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-SW-01 | External-mode Credential rejects writes | — | — | **Withdrawn (2026-12-10: `*ExternallyManagedError` withdrawn — existing entries are writable, `00` §13.8; read-only behaviour now applies only to pinned versions, IT-SW-16)** | — |
| IT-SW-02 | Value size/type validation | T2 | 0 B; 65 537 B; `basic-auth` missing username; `api-key` with `username` key | `*ValidationError` each; nothing written | Put Pre |
| IT-SW-03 | Version preconditions | T2 | `expectedVersion=0` on existing; stale `expectedVersion=2` when current is 3 | `*ConflictError` each | Put errors; §6.2 |
| IT-SW-04 | Put postconditions (*Revised 2026-12-10*) | T2 | `managed` Credential, Put `CANARY-echo-a-token-…`, expectedVersion 0, store variants `remote` and `k8s` | `remote`: Secret `adc-secrets/adc-push-echo-a-token` (key `value`) + `PushSecret adc-push-echo-a-token` targeting `remoteRef.storeRef`/`remoteRef.key` with property mapping, `deletionPolicy: Delete`; `k8s`: store Secret `adc-cred-echo-a-token` written directly, no PushSecret; both: label `console.adc.dev/credential=echo-a-token`, annotation `console.adc.dev/value-version: "1"`; no value in labels/annotations/events; `ValueMeta{Source: managed, ValueVersion:1, UpdatedBy:sub-alice}` | Put Post; FR-041, FR-046 |
| IT-SW-05 | basic-auth layout | T2 | Put `basicAuth{username,password}` | keys `username`, `password` (console names; provider property names from `remoteRef.properties`) | Put Post; 05 §3.1 |
| IT-SW-06 | PushSecret readiness (*Revised 2026-12-10*) | T2 | variant `remote`; Put; test sets PushSecret `Ready=True` after 5 s; second case never Ready | `StoreSynced=false` until Ready, then true; never Ready within 30 s → Put returns with `StoreSynced=false` (API 202 `Syncing`, IT-API-14) | Put Post; ADR-005 |
| IT-SW-07 | Idempotent replay | T2 | identical `Put(cred, 1, v)` twice sequentially | second call returns the same `ValueMeta` (version not incremented; constant-time compare) — or `*ConflictError` if a third writer moved the version in between | Put idempotency |
| IT-SW-08 | Concurrent rotate | T2 (`-race`) | 10 goroutines `Put(cred, 3, v_i)` | exactly one success (version 4); nine `*ConflictError`; stored value equals the winner's | Put concurrency |
| IT-SW-09 | Generate | T2 | `generation{bytes:32, encoding:hex}` and `{bytes:48, encoding:base64url}`; 1 000 calls | lengths 64 / 64 chars; decoded entropy length correct; no duplicates; `crypto/rand` used (build tag check) | Generate Post; FR-043 |
| IT-SW-10 | Generate with overlap | T2 | rotate with `keepPrevious=24h`, then with 0 | first: properties `previous` = old value, `previousUntil` = now+24h, `HasPrevious=true`; second: no `previous` | Generate Post; Q-13 |
| IT-SW-11 | Generate precondition (*Revised 2026-12-10 r2–r5*) | T2 | `existing` `webhook-shared-secret`; `managed` `api-key`; `managed` `webhook-shared-secret` or `bearer-token` without `generation.mode: random` | `*ValidationError` each (DM-INV-29; only managed Endpoint shared secrets and generated bearer tokens are generatable) | Generate Pre |
| IT-SW-12 | Reveal and Meta (*Revised 2026-12-10*) | T2 | Reveal before any value (test makes the reveal ExternalSecret fail with "key not found"); Reveal after Put (test materialises `adc-reveal-<cred>` and sets Ready); Reveal where Ready never comes; Meta | `*NotFoundError`; value + meta returned, **both** `ExternalSecret adc-reveal-<cred>` (force-sync) and Secret `adc-reveal-<cred>` deleted before return; `*UnavailableError{secretStore}` after `secrets.reveal.timeout` (10 s) with best-effort cleanup; Meta reads no value (no reveal objects created) and `ValueMeta` JSON has no value-bearing field (reflection test) | Reveal, Meta; FR-016, FR-046; DM-Q-16 |
| IT-SW-13 | Delete semantics (*Revised 2026-12-10*) | T2 | Delete `managed` twice; Delete never-written; Delete `existing` | `managed`: push Secret + PushSecret absent; provider entry deletion requested (PushSecret `deletionPolicy: Delete`, ASM-04); `existing`: push Secret/PushSecret absent, **no** deletion of the provider entry (PushSecret deleted with a never-delete policy, V-23); `nil` each time | Delete; FR-045; DM-INV-24 |
| IT-SW-14 | Kubernetes API unavailable | T2 | stop envtest API server (or toxiproxy reset) | `*UnavailableError{kubernetes}` for every method within the 5 s/3 s deadlines | errors; §6.4 |
| IT-SW-15 | No value leakage | T2 | run IT-SW-02…22 with canaries | canary scan of captured logs, span attributes/events, error strings, Kubernetes Events, ConfigMaps: zero matches; spans `adc.credential.<op>` carry name, source type and value version only | NFR-001, FR-041 |
| IT-SW-16 | Pinned version is read-only (new) | T2 | Credential with `remoteRef.version: "3"`: Put, Generate; Meta | `*ValueReadOnlyError{Reason: versionPinned}` for writes, nothing written; `Meta.ReadOnly=true` | Put/Generate Pre; DM-INV-32 |
| IT-SW-17 | Existing entry: named properties only (new) | T2 | `existing` Credential, `remoteRef.properties: {value: api_key}`; Put `v` | PushSecret maps console key `value` → provider property `api_key` only; no other property listed; PushSecret carries the never-delete policy (V-23); `ValueMeta.Source=existing` | Put Post; 05 §3.1; DM-INV-32; SP-24; AC-CRED-17 (cause) |
| IT-SW-18 | Existing entry never written by the console (new) | T2 | Meta on an `existing` Credential that was only referenced | `ValueVersion=0`, `UpdatedAt=nil`, `Source=existing`, `StoreSynced` from reveal-free metadata only | Meta |
| IT-SW-19 | Reveal of an existing entry (new) | T2 | Reveal on `existing` (provider property `api_key`) | value returned under console key `value`; reveal objects deleted; identical code path to managed | Reveal; FR-046; AC-CRED-16 (cause) |
| IT-SW-20 | Concurrent reveals share one ExternalSecret (new) | T2 (`-race`) | 20 concurrent Reveal of the same Credential | exactly one `ExternalSecret adc-reveal-<cred>` created (singleflight); all callers receive the value; cleanup once | Reveal concurrency |
| IT-SW-21 | System values (new; *Revised 2026-12-10 r2–r5*) | T2 | `WriteSystemValue("adc/gateway-tokens/at-beta-stub-a","token",…)` as `adc-controller` SA; same as `adc-console` SA; `DeleteSystemValue` twice | entries written with label `console.adc.dev/type=gateway-token`; console SA denied (VAP/RBAC); delete idempotent; values never revealable through E16 (no Credential object, 404). *(Per-Model gateway keys: Withdrawn (2026-12-10 r3: LLM route withdrawn).)* | WriteSystemValue/DeleteSystemValue; 04 §7.4 |
| IT-SW-22 | Reveal leftovers swept (new) | T2 | crash between create and delete of reveal objects (test hook); controller sweep with fake clock +6 min | `adc-reveal-*` ExternalSecret/Secret older than 5 min deleted by C6's sweep | 04 §6.3; D-Q-23; T-19 |
| IT-SW-23 | Endpoint Credential generation (new r2–r5; *Revised 2026-12-10 r6*) | T2 | `Generate` for a managed `webhook-shared-secret` and a managed `bearer-token` Credential (as issued by E14 on the Credential itself), then `Generate` with `keepPrevious=10m` | ≥ 256-bit values (FR-043), returned once; second call sets `previous` + `previousUntil` and `HasPrevious=true` (the proxy accepts both during the overlap, IT-PROXY-10/41); no value in logs/spans. *(Issued by E39 `generateCredential`: Withdrawn (2026-12-10 r6: no inline Credential creation, `00` §18.7).)* | Generate; FR-043, FR-173; D-Q-36 |

### 2.7 PromptRenderer (C13, 04 §4.2.7) — IT-PR

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-PR-01 | Unknown Prompt | T0 | chain `[promptRef: ghost]` | `*ValidationError` path `chain[0].promptRef` | Render Pre |
| IT-PR-02 | Malformed item | T0 | item with both `PromptRef` and `Inline`; with neither | `*ValidationError` per item index | Render errors |
| IT-PR-03 | Size limits at boundaries | T0 | Prompt 65 536 B / 65 537 B; rendered 262 144 B / 262 145 B (multi-byte UTF-8 at the boundary) | accept / reject; limits counted in bytes | FR-060, FR-067 |
| IT-PR-04 | Output invariants | T0 | fixture chains | `Text == strings.Join(segments, "\n\n")`; `Bytes == len(Text)`; `EstimatedTokens == ceil(Bytes/4)` | Render Post |
| IT-PR-05 | Determinism | T0/T1 | render each `test/fixtures/prompts/*.input.yaml` 1 000× and in two processes | byte-identical to `*.golden.txt` | Render Post; 04 C13 |
| IT-PR-06 | Duplicate warning | T0 | `p-base` twice | rendered twice; `Warnings` contains duplicate notice | FR-064 |
| IT-PR-07 | Concurrency and latency | T1 (`-race`) | 32 goroutines rendering 256 KiB chains | no race; p99 ≤ 100 ms | Render concurrency/timeout |

### 2.8 RuntimeAdapter (C7, 04 §4.2.8) — IT-RA

Setup: T2 envtest with runtime CRDs and Helm-rendered static objects; adapter under test called
directly (no C6) with fixture inputs; golden comparison per §3.4 conventions.
*Revised 2026-12-10 r2–r5 (04 §4.2.8):* per-Worker harness selection, reasoning support,
invocation modes and webhook bindings are removed from the contract; `ApplyEndpoint`,
`EndpointDesired`, `WorkerDesired.Subscriptions`, the 06 §6.5 routing table in `ApplyInbound` and
`PlatformTemplate` (replacing `DefaultTemplates`) are added. Inputs are built by the shared
`desiredtest` helper from 08 §4 fixtures so that IT-RA and IT-RAG use identical `WorkerDesired` /
`EndpointDesired` values.


| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-RA-01 | Capabilities constant and consumed (*Revised 2026-12-10 r6*) | T1 | call twice; default AgentTemplate with D = 0 and D = 2 data sources; API validation of a Worker with `MaxDistinctPromptRefs+1` distinct Prompts | identical values per process; `MaxDistinctPromptRefs` = 18 / 16; API 422 with the capability message; `EffortValues = {anthropic: [default], openai: [default, none, minimal, low, medium, high, xhigh]}` (SP-34); `Providers = [anthropic, openai]`; `CallerProtocol="a2a"`; `RequestForms` = {async: `SendMessage` + `configuration.returnImmediately`, sync: `SendMessage`, sync-streaming: `SendStreamingMessage`}; `InboundRewritePath = /agents/adc-runtime/<a>`; `AgentCardRouted = false`; reflection: no `SubPaths` (withdrawn r6, GAP-34 resolved), `HarnessProfiles`, `InvocationModes`, `Reasoning`, `SupportsStreaming`, `SupportsPushNotify` fields; no `workspaces` capability advertised | Capabilities; DM-INV-21, DM-INV-41; FR-054, FR-186; 06 §7, §11; GAP-37 |
| IT-RA-02 | ApplyCredential per consuming namespace (*Revised 2026-12-10 r2–r5*) | T2 | Credential contained by a Model (inference), a Connection binding, a `webhook` Endpoint and (second Credential) a `bearer-token` Endpoint; then remove the Model's containment | ExternalSecrets `adc-cred-<cred>` in exactly the consuming namespaces — `adc-runtime` (Model inference key, *revised r3*), `adc-egress` (Connection/GitRepository bindings), `adc-system` (Endpoint Credentials, keys `value` and, during an overlap, `previous`); `open` Endpoints cause none; after removal only the no-longer-needed copy is deleted | ApplyCredential Post; 06 §3.1 |
| IT-RA-03 | Apply idempotency (all Apply*) (*Revised 2026-12-10 r2–r5*) | T2 | call each Apply method (incl. `ApplyEndpoint`, `ApplyInbound`) twice with identical input | second call performs zero writes (API-server audit/`resourceVersion` unchanged) and returns equal `RuntimeStatus`; `ApplyInbound` with equal content keeps the same `hash` and writes nothing | Apply* idempotency (SSA) |
| IT-RA-04 | RefreshCredential precondition | T2 | `valueVersion` ≤ `observedValueVersion`; then `valueVersion` = observed+1 | no write; then every ExternalSecret of the Credential annotated `force-sync: "<valueVersion>"` | RefreshCredential; ASM-05 |
| IT-RA-05 | ApplyModel (*Revised 2026-12-10 r6*) | T2 | golden cases G-MODEL-BASIC, G-MODEL-ENDPOINT, G-MODEL-EFFORT-DEFAULT, G-MODEL-OPENAI-EFFORT, G-MODEL-OPENAI-DEFAULT (§4); provider not mappable; `effort` not in `EffortValues[provider]` (e.g. `low` for `anthropic`) | `ModelConfig adc-model-<m>` (`provider`, `model`, `anthropic.baseUrl` / `openAI.baseUrl` = `spec.endpoint` or omitted, `apiKeySecret: adc-cred-<cred>`, `apiKeySecretKey: value`, `maxTokens` / `maxCompletionTokens`, sampling/caching, `stream: true`) matches golden; effort `default` maps to **nothing** (IT-RAG-02, IT-RAG-50); `openai` effort → `spec.openAI.reasoningEffort` (IT-RAG-49); `SettingsApplied=True` with empty `unappliedSettings` (or `SettingNotSupportedByRuntime` for e.g. `openai` + `topK`); unmappable provider → `*UnsupportedError`; effort outside the capability → `*ValidationError` (precondition, normally prevented by DM-INV-41), nothing applied. *(LLM route objects, per-Model gateway key, `-claude` variant and `ReasoningDisabledByPlatform`: Withdrawn (2026-12-10 r2–r3; `00` §18.2).)* | ApplyModel; 06 §3.2; FR-053, FR-054; `00` §18.1 |
| IT-RA-06 | ApplyPrompt | T2 | G-PROMPT-* | ConfigMap matches golden (label `kagent.dev/prompt-library: "true"`, key `prompt`, trailing newline trimmed); removed when no Worker with Runtime Agents contains the Prompt | ApplyPrompt |
| IT-RA-07 | ApplyConnection | T2 | G-CONN-*; binding `in: query` | goldens; query binding → `*UnsupportedError` (or condition `NotSupported`, GAP-13) | ApplyConnection |
| IT-RA-08 | ApplyConnection with unresolved Credential | T2 | call with a binding whose ExternalSecret is not Ready | retriable error; no partial route without credential policy (all-or-nothing per rule: HTTPRoute rule absent or its credential policy present) | ApplyConnection Pre |
| IT-RA-09 | ApplyWorker fan-out and pruning (*Revised 2026-12-10 r2–r5*) | T2 | Worker with Models [stub-a, stub-b] subscribed to [`ep-bearer`, `ep-open`] → remove stub-b in the next call | first: per Runtime Agent the merged AgentTemplate, Agent (`harnessRef` = the single Harness), EgressPolicy (if egress), gateway token, inbound `HTTPRoute <a>-inbound` with rules `ep-ep-bearer` and `ep-ep-open`; second: all `at-alpha-stub-b` objects (incl. its inbound route) deleted **in the same call**; `PerAgent` has only stub-a | ApplyWorker Post; FR-074 |
| IT-RA-10 | ApplyWorker capability precondition (*Revised 2026-12-10 r2–r5*) | T2 | distinct Prompts > `MaxDistinctPromptRefs`; invalid name; Runtime Agent id > 63 | `*UnsupportedError` / `*ValidationError`; nothing applied. *(Profile not in `HarnessProfiles`: Withdrawn (2026-12-10 r2).)* | ApplyWorker Pre |
| IT-RA-11 | Harness change recreates Agent | — | — | **Withdrawn (2026-12-10 r2–r5: one Harness `runtime.kagent.harness.name` for all Workers; `harnessRef` never changes, GAP-05 withdrawn; re-homed: image change without Agent recreation → IT-RA-27)** | — |
| IT-RA-12 | Delete progress | T2 | runtime object with a test finalizer; `Delete(ref)` repeatedly; remove finalizer | `done=false` until gone, then `true`; repeated calls safe | Delete |
| IT-RA-13 | RuntimeRef | — | — | **Withdrawn (2026-12-10: `RuntimeRef` removed with C10; endpoint URLs are computed by C18 — IT-EP)** | — |
| IT-RA-14 | SetupWatches re-enqueue (*Revised 2026-12-10 r2–r5*) | T2 | edit a generated egress HTTPRoute; delete a generated Agent; edit the default AgentTemplate; edit the Harness `adc-kagent`; delete `adc-inbound-routes`; edit `adc-ep-ep-bearer-external`; change a side ingress route's parent status | owner console object(s) re-enqueued (template/Harness changes: every Worker; ingress route: its Endpoint; routing table: the table rebuild); objects restored by next reconcile (SSA force) | SetupWatches; §6.3 |
| IT-RA-15 | Retriable errors | T2 | toxiproxy returns 500/timeout from API server for Agent writes | `*UnavailableError`; C6 sets `RuntimeReconciled=False, ApplyFailed`; retry succeeds after recovery | Apply* errors |
| IT-RA-16 | Leader-only | T2 | two controller managers with leader election | only the leader writes (field manager + pod identity in managedFields); failover within lease duration | concurrency "leader-only" |
| IT-RA-17 | ApplyInbound (new; *Revised 2026-12-10 r6*) | T2 | table built from G-ENDPOINT (Endpoints `ep-open`, `ep-hook`, `ep-bearer`, disabled `ep-off`; Workers `at-alpha` (2 Models; `ep-bearer`, `ep-off`), `at-beta` (`ep-open`, `ep-bearer`), `at-hook` (`ep-hook`), zero-Model Worker subscribed to `ep-bearer`); call with permuted input order; call again unchanged; then rotate one Credential name | ConfigMap `adc-system/adc-inbound-routes`, key `routes.yaml`, equals golden (06 §6.5): `version: 1`, `hash`, `sides` (`basePath`, `port` per configured side), `upstream`, `identity.subjectPrefix: "endpoint:"`, `maxBodyBytes: 1048576` (*r6*), `sides.<side>.instance` (*r6*), `endpoints[]` (enabled only — no `ep-off`; `type`, `sides`, `credentialSecret` absent for `open`, per-Endpoint `hash`, `webhook` only for `ep-hook` with `signature`, `maxBodyBytes`, `forwardHeaders`; *derived `modes`: withdrawn r6 from the table*), `routes[]` = exactly the (enabled Endpoint, Runtime Agent) subscription pairs, sorted (no entry for the zero-Model Worker or for `ep-off`); permutation → byte-identical; unchanged → no write; content change → new `hash` and only the affected per-Endpoint hash changes; no secret value (canary scan). *(`schemaVersion`, `generation`, `agents[]`, `webhooks[]`, `runtimeAgent: ""`: Withdrawn (2026-12-10 r2: 06 §6.5 format).)* | ApplyInbound; 04 §4.2.14; FR-178, FR-181; DM-INV-38 |
| IT-RA-18 | ProxyConfigLoaded from the proxy hash (new; *Revised 2026-12-10 r2–r5*) | T2 | `fake-proxy-status` (P5) reports per-Endpoint hash equal / different / no table (503) / unreachable | Endpoint `ProxyConfigLoaded=True, Loaded` with `status.proxyConfigHash` = reported hash / `False, ProxyConfigStale` (`Degraded`) / `False, ProxyNotReady` (`Degraded`) / `False, ProxyNotReady`; nothing else changes (no runtime writes). *(Connection `WebhookReady`: Withdrawn (2026-12-10 r2: inbound moved to Endpoint).)* | ApplyEndpoint Post (`ProxyHash`); 06 §8; 04 §3.6 failure modes |
| IT-RA-19 | PlatformTemplate (new; *Revised 2026-12-10 r2–r5*) | T2 | Helm-rendered Harness `adc-kagent` (image digest) and default AgentTemplate with MCP tool refs, Skills, plugins and data sources; then delete the default AgentTemplate | `TemplateSummary{Harness: adc-kagent, HarnessImage, Template: adc-default-kagent, MCPTools, Skills, Plugins, DataSources = D}`; template missing → `*UnavailableError` (E38 503) and Workers `RuntimeReconciled=False, RuntimeRefsUnresolved` (IT-RAG-36). *(`DefaultTemplates` per profile: Withdrawn (2026-12-10 r2).)* | PlatformTemplate; FR-077, FR-079; AC-WORKER-18 (cause) |
| IT-RA-20 | Composing backend skips † sub-reconcilers (new; *Revised 2026-12-10 r2–r5*) | T2 | adapter with `StorageBackend.Capabilities().ComposesRuntimeObjects=true` (test flag) | CredentialSync, ModelSync, PromptSync, ConnectionSync produce no objects; WorkerSync, EndpointSync, InboundSync, GatewayToken and Status still run | 04 §3.7 †; 05 §10.1; GAP-31 |
| IT-RA-21 | Per-Model gateway key lifecycle | — | — | **Withdrawn (2026-12-10 r2–r5: per-Model LLM route and gateway key withdrawn, inference direct via the kagent ModelConfig, `00` §15.4, 06 §3.2)** | — |
| IT-RA-22 | Reasoning effort mapping | — | — | **Withdrawn (2026-12-10 r2–r5: effort had the single value `default`, Helm reasoning flag withdrawn, `00` §15.4; re-homed r6: effort per model from `models.available[]` — IT-RA-05, IT-RAG-02, IT-RAG-49/50)** | — |
| IT-RA-23 | ApplyEndpoint: ingress route per enabled side (new r2–r5) | T2 | `EndpointDesired` for `ep-bearer` (both sides), `ep-bearer-2` (internal only), `ep-open` with variant N (internal side without `Ingress`); then clear `external` on `ep-bearer`; then disable it (no sides) | `HTTPRoute adc-ep-ep-bearer-internal` (parentRef `adc-internal`) and `adc-ep-ep-bearer-external` (parentRef `adc-edge`), hostname = side hostname, `PathPrefix <basePath>/ep-bearer`, backend `adc-inbound` port 8080 / 8081, **no** URL rewrite, owner labels `owner-kind=Endpoint`; variant N: no route for the internal side; clearing `external` deletes only the external route; disabling deletes both; `Sides[]` status per enabled side (`ingressRoute`, `ingressAccepted` from `status.parents[].conditions`) | ApplyEndpoint Post; 06 §6.2; FR-174, FR-176; AC-ENDPOINT-06/07 (cause) |
| IT-RA-24 | ApplyEndpoint preconditions and errors (new r2–r5) | T2 | (a) side Gateway `adc-internal` absent; (b) route parent condition `Accepted=False`; (c) `external: true` while `inbound.external.baseUrl` is empty (out-of-band git edit, variant X); (d) Endpoint Credential not resolved (`webhook` / `bearer-token`) | (a) `*UnavailableError` → C6 `IngressReady=False, RouteRejected` and retry; (b) `IngressReady=False, RouteRejected`, Endpoint `Error`; (c) no external route, `IngressReady=False, ExternalBaseUrlNotConfigured`; (d) not called by C6 (`ReferencesResolved=False`); last-known-good routes kept in every case | ApplyEndpoint Pre/errors; DM-INV-37; 04 §3.7 failure modes |
| IT-RA-25 | ApplyEndpoint DNS hand-off and state (new r2–r5) | T2 | side config with `dns: {provider: external-dns, zone}`; without `dns`; `fake-dns-check` reports resolved / pending / error | with `dns`: route `spec.hostnames` = side hostname (plus the external-dns annotations required by the configured provider, parameterised by SP-29); no DNS object generated per Endpoint; `dnsState` `Ready` / `Pending` / `Error` → `DNSReady` `Ready` / `DNSPending` / `DNSError` (Endpoint `Error` for the last two); without `dns`: `dnsState: NotManaged`, `DNSReady=True, NotManaged`, no annotations | ApplyEndpoint Post; 06 §6.2; GAP-33, V-26; D-Q-34 |
| IT-RA-26 | WorkerDesired.Subscriptions → inbound rules (new r2–r5) | T2 | Worker with `Subscriptions` [`ep-bearer` enabled both sides, `ep-bearer-2` enabled internal only, `ep-off` `Enabled=false`]; then unsubscribe `ep-bearer`; then subscribe nothing | one rule per subscribed **enabled** Endpoint (`ep-ep-bearer`, `ep-ep-bearer-2`; side-independent upstream path `/<e>/<a>`), none for `ep-off`; after unsubscribe only `ep-ep-bearer-2` remains; with no enabled subscription `<a>-inbound` (and `<a>-inbound-limits`) is deleted; `PerAgent` reports per-(Endpoint, agent) rule acceptance | ApplyWorker Post; 06 §6.3; FR-177, FR-178; DM-INV-38 |
| IT-RA-27 | Harness image change without Agent recreation (new r2–r5; ← IT-RA-11) | T2 | Helm upgrade changes `runtime.kagent.harness.image` digest | only the Harness `adc-kagent` spec changes; every Agent keeps its UID and `harnessRef` (no delete/create in the API-server audit); Workers re-enqueued once via SetupWatches | 04 §3.7 Harness; 06 §5.2.1; V-28 |
| IT-RA-28 | Delete of an Endpoint (new r2–r5) | T2 | `Delete(Endpoint/ep-open)` with routes on both sides and table entries | ingress routes `adc-ep-ep-open-*` removed (`done=false` until gone); table entries disappear with the next `ApplyInbound` (not by `Delete`); `<a>-inbound` rules of former subscribers are removed by their Worker reconcile; the Credential ExternalSecret is removed by CredentialSync when no other consumer exists | Delete; 06 §1.4; FR-183 |
| IT-RA-29 | EndpointDesired and RouteTable built from one snapshot (new r2–r5) | T2 | Endpoint and subscription changes committed in one ArgoCD sync (subscribe `at-beta` to `ep-bearer-2` + disable `ep-open`) | `ApplyEndpoint` and `ApplyInbound` see the same snapshot: no intermediate table contains a route to a disabled Endpoint or a route without its Endpoint entry (asserted on every written table generation) | ApplyInbound Pre; DM-INV-38 |
| IT-RA-30 | ApplyWorker renders the inbound policies (new r6) | T2 | Worker `at-hook` subscribed to `ep-hook` (webhook) and `ep-bearer`; then unsubscribe `ep-hook`; then delete the Worker's last Model | first call: `<a>-inbound` rules `ep-ep-hook` (no method match) and `ep-ep-bearer` (`POST`), `<a>-inbound-rewrite` with two `targetRefs`, `<a>-ep-ep-hook-webhook` — exactly the `InboundPolicyGenerator` output (IT-IPG) applied by SSA; second: webhook policy deleted and the rewrite policy reduced to one `targetRefs` entry **in the same call**; third: route and both policies deleted; `PerAgent` reports per-(Endpoint, agent) acceptance including policy acceptance | ApplyWorker Post (r6); 04 §4.2.8, §4.2.16; 06 §6.3–§6.4 |

### 2.9 RuntimeClient (C10, former 04 §4.2.9) — IT-RC — Withdrawn

All rows **Withdrawn (2026-12-10: C10 withdrawn — the console contains no runtime invocation
client, `00` §13.6, ADR-006)**. Behaviour that still exists on the call path is now owned by the
Inbound Auth Proxy (pass-through) and kagent, and is tested by IT-PROXY:

| ID | Former purpose | Now covered by |
|---|---|---|
| IT-RC-01 | Message size precondition | — (proxy enforces only the webhook body limit, IT-PROXY-08) |
| IT-RC-02 | Invoke request shape (headers, identity JWT) | IT-IDF-01/02, IT-PROXY-23 |
| IT-RC-03 | insecure mode | — (dev-only kagent `insecure` mode; `runtime.kagent.authMode` is checked by IT-HELM-08) |
| IT-RC-04 | Invoke terminal result | IT-PROXY-17 |
| IT-RC-05 | Unavailable, never retried | IT-PROXY-12 |
| IT-RC-06 | JSON-RPC error sanitised | — (errors are passed through unchanged to callers) |
| IT-RC-07 | Session busy | IT-PROXY-27 |
| IT-RC-08 | Timeout cancels | — (caller concern) |
| IT-RC-09 | Stream ordering and closure | IT-PROXY-18 |
| IT-RC-10 | Stream stall and idle | IT-PROXY-18 (idle timeout) |
| IT-RC-11 | Stream ctx cancel | — (caller concern) |
| IT-RC-12 | Submit | IT-PROXY-19 |
| IT-RC-13 | Get / List retry once | IT-PROXY-19 (GetTask pass-through) |
| IT-RC-14 | Cancel semantics | — (caller concern) |
| IT-RC-15 | Real kagent parity | IT-PROXY-17…20 (T3) |
| IT-RC-16 | Pool and leaks | IT-PROXY-18 (goleak on the proxy) |

### 2.10 Connection template interface (C12, former 04 §4.2.10) — IT-CAT — Withdrawn

All rows **Withdrawn (2026-12-10 r2–r5: no Connection templates — only the Connection object;
C12, E25–E27 and the `catalog.*` Helm keys withdrawn, `00` §14.2)**. Connections and
GitRepositories are created through E4 with their full spec; that path is covered by IT-API and
IT-PM. Absence of the former routes: IT-API-24; absence of the Helm keys: IT-HELM-07.

| ID | Former purpose | Now covered by |
|---|---|---|
| IT-CAT-01 | List | — |
| IT-CAT-02 | Get unknown | — |
| IT-CAT-03 | Instantiate parameter validation | — (Connection validation on E4: IT-API-17) |
| IT-CAT-04 | Instantiate is pure | — |
| IT-CAT-05 | Provenance and unbound slots | — (template reference field rejected: IT-CODEC-12) |
| IT-CAT-06 | Invalid template at startup | — |
| IT-CAT-07 | Authorisation | — (Connection create is admin-only: IT-PE-09, IT-PM-01) |
| IT-CAT-08 | Data-driven extension | — |

### 2.11 WebhookVerifier (C17 Inbound Auth Proxy, 04 §4.2.11; formerly C11) — IT-WV

*Revised 2026-12-10:* the interface moved unchanged in substance into the Inbound Auth Proxy
(package `pkg/inbound/webhook`). *Revised r2–r5:* `VerifyConfig` is built from a `webhook`
**Endpoint** as carried in the routing table (`endpoints[].webhook.signature`,
`deliveryIdHeader`); the secrets are `value`/`previous` of the Endpoint Credential's Secret
`adc-cred-<cred>`; the verifier is the `webhook` implementation of `EndpointAuthenticator`
(IT-EAUTH-03). The `header-token` method is withdrawn (a static token is the `bearer-token`
Endpoint type). *Revised r6:* `deliveryIdHeader` is no longer in the routing table (dedupe
withdrawn, `06` GAP-38; fallback only, D-Q-39); verification is the proxy's only
webhook-specific task.

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-WV-01 | HMAC current / previous | T0 | GitHub vectors `test/fixtures/webhooks/github/*.json` + `.sig`; previous secret before / after `PrevUntil` | OK; OK `UsedPrevious=true`; after expiry `bad_signature` | Verify Post; Q-13 |
| IT-WV-02 | Failure reasons | T0 | missing header; wrong prefix; non-hex; body mutated by 1 byte; empty body | `missing_signature`, `bad_signature` ×4 | Verify |
| IT-WV-03 | header-token | — | — | **Withdrawn (2026-12-10 r2–r5: `header-token` scheme withdrawn; a static token is a `bearer-token` Endpoint; re-homed to IT-EAUTH-02)** | — |
| IT-WV-04 | Replay window | T0 | timestamp header configured; `now−6 min`, `now−4 min`, missing; window 0 | `stale_timestamp`, OK, `missing_signature`, timestamp ignored | Verify; FR-098 (§7.2) |
| IT-WV-05 | Constant-time, no early exit | T0 | instrumented MAC counting both candidates; dudect-style timing test (10⁵ samples, first-byte vs last-byte mismatch) | both candidates always computed; Welch t-statistic below threshold | Verify; NFR-005 |
| IT-WV-06 | Raw-body precondition (*Revised 2026-12-10 r6*) | T1 | proxy P1 path on a `webhook` Endpoint: JSON body with whitespace/unicode escapes, chunked transfer encoding | verification uses the exact received bytes (not re-encoded), read before anything else touches the body; the same bytes are forwarded (IT-PROXY-55). *("incl. the ModeClassifier peek": Withdrawn (2026-12-10 r6: no classification in the proxy).)* | Verify Pre; 04 §3.17 steps 3–5 |
| IT-WV-07 | Fuzz + goroutine safety | T0 (fuzz, `-race`) | random headers/bodies | no panic, no race; never OK without a valid MAC | Verify concurrency |
| IT-WV-08 | VerifyConfig from the Endpoint (new r2–r5) | T0 | routing-table `webhook` entries with defaults (`X-Hub-Signature-256`, `sha256=`), custom header + empty prefix (raw hex), custom prefix; uppercase hex in the request | config equals 05 §3.8 `WebhookSignature`; raw-hex variant verifies without prefix; uppercase hex → `bad_signature` (lowercase hex per 05) | Verify; 05 §3.8; FR-172 |

### 2.12 AuditLogger (C14, 04 §4.2.12) — IT-AUD

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-AUD-01 | Redaction precondition enforced | T0 | `Details{"apiKey":"x","token_hint":"y","note": 300 chars}` | secret-pattern keys dropped; value truncated to 256 | Record Pre; FR-161 |
| IT-AUD-02 | Schema (*Revised 2026-12-10*) | T1 | record each active `Action` (create, update, delete, setFlags, revealValue, writeValue, rotateValue, generateValue, refreshValue, deny, login, logout) | one JSON line each, `log.type=audit`, ULID `event_id` unique, fields of 04 §8.4.2 | Record Post; FR-160 |
| IT-AUD-03 | Write failure | T1 | stdout replaced by closed pipe; reveal request through API | `*AuditWriteError`; E16 → 500 with no value in body and **no** reveal ExternalSecret created (audit precedes reveal); `adc_audit_write_failures_total` +1 | Record errors; 04 C14 |
| IT-AUD-04 | Concurrency | T1 (`-race`) | 1 000 parallel `Record` | 1 000 valid, non-interleaved lines | Record concurrency |
| IT-AUD-05 | Deadline | T1 | writer blocks 1 s | error after 100 ms | Record timeout |
| IT-AUD-06 | Credential and Endpoint details (new; *Revised 2026-12-10 r6*) | T1 | value write on `existing` entry; reveal; admin enables the external side of `ep-bearer-2`; `bob` subscribes `at-beta` to `ep-open`; E14 generate on a managed `bearer-token` Credential | details `source: existing`, `valueVersion`; `endpoint.external: false->true`; `endpointRefs: +ep-open`; `generateValue` (no value); withdrawn actions `invoke`/`webhookReject` never emitted by the console (static check over callers). *(Harness-change detail: Withdrawn (2026-12-10 r2). E39 with `generateCredential` (two `create` events + `generateValue`): Withdrawn (2026-12-10 r6: `00` §18.7).)* | Record; FR-160, FR-161; AC-AUDIT-03 (cause) |

### 2.13 InvocationService (C9, former 04 §4.2.13) — IT-INV — Withdrawn

All rows **Withdrawn (2026-12-10: C9 withdrawn — the console does not invoke agents and keeps no
invocation history or invocation ids, `00` §13.6; E20–E24 and E32 withdrawn)**.

| ID | Former purpose | Now covered by |
|---|---|---|
| IT-INV-01 | Not-ready precondition | — (no console invocation; readiness shown via E37, IT-API-22) |
| IT-INV-02 | Unknown target | IT-PROXY-24 (unknown Runtime Agent → 404 at the proxy) |
| IT-INV-03 | Sync postconditions | IT-PROXY-17 |
| IT-INV-04 | Concurrency limit | IT-PROXY-26 (agentgateway limit on the inbound route) |
| IT-INV-05 | ID integrity and visibility | — (no invocation ids) |
| IT-INV-06 | HandlePush authentication | — (no push callbacks to the console; GAP-11 is a caller concern) |
| IT-INV-07 | Push payload not trusted | — |
| IT-INV-08 | Polling fallback | IT-PROXY-19 (caller polls `GetTask` through the proxy) |
| IT-INV-09 | Cancel | — (caller concern) |
| IT-INV-10 | Stream relay cancel semantics | — (no relay) |
| IT-INV-11 | Sync timeout | — (caller concern) |
| IT-INV-12 | Idempotent async submit | — |
| IT-INV-13 | List visibility | — (no history) |
| IT-INV-14 | Stateless across replicas | — |

### 2.14 Inbound Auth Proxy configuration and plug-ins (C17, 04 §4.2.14; new 2026-12-10; *revised r2–r5, r6*)

Package `pkg/inbound`. The routing table (06 §6.5) is the only contract between the console (C7
writes) and the proxy (C17 loads); both sides use the same Go types, so a shared golden
(`test/fixtures/inbound/routes-*.yaml`, written by IT-RA-17) is decoded here. Request processing
order (04 §3.17): 1 split path → 2 Endpoint enabled on side → 3 body limit → 4a authenticate per
type → 4b subscription route → 5 mode enforcement → 6 webhook dedupe/convert → 7 forward → 8
webhook `202`. *Revised 2026-12-10 r6 (`00` §18.3; 04 §3.17, §4.2.14):* the proxy authenticates
only — steps 1 → 2 → 3 (≤ 1 MiB, every type) → 4a → 4b → 5 forward verbatim (header stripping,
identity JWT). Steps "mode enforcement", "dedupe/convert" and "`202`" moved to agentgateway
(IT-IPG, IT-IGW); `ModeClassifier` and `WebhookConverter` are withdrawn from the proxy and
tested only as **Conditional (D-Q-39)** fallback (§2.14.5, §2.14.6). The routing table carries
`sides.<side>.instance` and `maxBodyBytes`, no `modes`, and per webhook Endpoint only
`signature`, `maxBodyBytes`, `forwardHeaders`.

#### 2.14.1 RouteTable load and lookup — IT-RT

*Revised 2026-12-10 r2–r5:* format of 06 §6.5 (`version`, `hash`, `sides`, `upstream`,
`identity`, `endpoints[]`, `routes[]`); `schemaVersion`, `generation`, `agents[]`, `webhooks[]`
and the agent/webhook path prefixes are withdrawn. *Revised r6 (06 §6.5, 04 §4.2.14):*
`sides.<side>.{basePath, port, instance}`, top-level `maxBodyBytes` (≤ 1 MiB); `endpoints[].modes`
and `webhook.{deliveryIdHeader, payload}` withdrawn; `webhook.forwardHeaders` added
(IT-RT-12…14).

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-RT-01 | Round trip with the adapter's output (*Revised 2026-12-10 r2–r5*) | T1 | decode the IT-RA-17 golden with the proxy loader | identical `RouteTable` value; every `EndpointEntry.Webhook` builds the `VerifyConfig` of IT-WV-08; `hash` recomputed by the loader equals the stored `hash` | RouteTable; 04 §4.2.14; 06 §6.5 |
| IT-RT-02 | Unsupported or broken table (*Revised 2026-12-10 r2–r5*) | T1 | `version: 2`; invalid YAML; duplicate Endpoint name; duplicate (endpoint, runtimeAgent) route; route naming an Endpoint absent from `endpoints[]`; `hash` mismatch | previous table keeps serving; error log + metric `adc_inbound_routes_load_errors_total`; proxy becomes not-ready **only** if no table was ever loaded | RouteTable load errors; D-Q-26 |
| IT-RT-03 | Atomic swap | T1 (`-race`) | 200 concurrent lookups while tables h1 → h2 → h3 are applied | every lookup sees exactly one table (never a mix of Endpoint entries and routes); no race | RouteTable load concurrency |
| IT-RT-04 | Secrets before swap (*Revised 2026-12-10 r2–r5*) | T1 | table h2 references Secret `adc-cred-new` (new `bearer-token` Endpoint) not yet cached; Secret arrives 3 s later | h1 serves until the Secret is cached, then h2 is applied; P5 `/status` reports `hash` and per-Endpoint hashes of the applied table; behaviour when the Secret never arrives: parameterised by I-48 (proposed: apply after a bounded wait; that Endpoint answers 503, IT-PROXY-48) | RouteTable load Pre/Post; P4, P5 |
| IT-RT-05 | Hash reporting (*Revised 2026-12-10 r2–r5*; was "Monotonic generation") | T1 | load h1; load h2 that changes only `ep-bearer`'s Credential name; informer replays h1 | P5 `/status` `{hash, endpoints: {<e>: <hash>}}` equals the loaded table; after h2 only `ep-bearer`'s per-Endpoint hash differs; replay of h1 re-applies h1 and reports h1 (no generation ordering; the controller detects staleness by hash, IT-RA-18) | RouteTable load; P5; FR-181 |
| IT-RT-06 | No secret material | T0 | canary scan of every table produced in IT-RA-17/IT-PROXY runs | only Secret names, never values | 04 §4.2.14; NFR-001 |
| IT-RT-07 | Path splitting and lookup semantics (*Revised 2026-12-10 r2–r5*) | T0 | targets on each side listener: `<basePath>/<e>/<a>`, `…/<a>/`, `…/<a>/x/%2F?b=2&a=1`, `<basePath>/<e>` (one segment), `<basePath>/`, case variants of `<e>` and `<a>`, URL-encoded `/` inside `<e>` or `<a>`, `<a>` prefix of another Runtime Agent (`a-b` vs `a-b-2`), `<e>` prefix of another Endpoint (`ep-bearer` vs `ep-bearer-2`), base path of the other side | exact segment match only; case-sensitive; an encoded `/` is not decoded into a separator; fewer than two segments → not an agent address (404); `<rest>` and raw query returned byte for byte; a request on side S with the other side's base path → no match (404) | 04 §3.17 step 1; 06 §6.4; FR-187 |
| IT-RT-08 | Fuzz (*Revised 2026-12-10 r2–r5*) | T0 (fuzz) | `FuzzRouteTable`, `FuzzSplitPath` | no panic; invalid input never replaces a valid table; split never changes the bytes of `<rest>`/query | RouteTable load |
| IT-RT-09 | Different base paths per side (new r2–r5) | T0 | `sides: {internal: {basePath: /int}, external: {basePath: /ext/v1}}`; requests `/int/ep-bearer/<a>` on the internal and external listener; `/ext/v1/ep-bearer/<a>` on both | each base path matches only on its own side's listener; upstream path `/ep-bearer/<a>` (base path stripped) in both cases | 06 §6.1, §6.5; D-Q-25 withdrawn |
| IT-RT-10 | Disabled and side-restricted Endpoints (new r2–r5) | T0 | table without `ep-off` (disabled); `ep-bearer-2` with `sides: [internal]` | lookups for `ep-off` on any side and for `ep-bearer-2` on the external side → "not an Endpoint" (same result as unknown) | 04 §3.17 step 2; FR-174, FR-179 |
| IT-RT-11 | Routes equal subscriptions (property, new r2–r5) | T0 | `rapid`: random Endpoints (enabled/disabled, sides), Workers with `endpointRefs` and Models; build the table with the C6 builder | `routes` = {(e, w-m) : e ∈ endpointRefs(w), e enabled, m ∈ modelRefs(w), Agent exists}; no other pair (no fan-out); sorted; deterministic hash | DM-INV-38; FR-178; `00` §15.1 |
| IT-RT-12 | r6 table fields and limits (new r6) | T1 | decode the r6 golden (`routes-r6.yaml`); variants: `maxBodyBytes` 1 048 577; a webhook entry with `maxBodyBytes` above the table's; an entry carrying `modes` or `webhook.payload` / `deliveryIdHeader`; `forwardHeaders` containing `Authorization` or the entry's signature header | golden decodes (`sides.<side>.instance`, `maxBodyBytes: 1048576`, webhook entries with `signature`, `maxBodyBytes`, `forwardHeaders` only); every variant rejected as a broken table (IT-RT-02 behaviour: previous table keeps serving, metric +1) | RouteTable; 04 §4.2.14; 06 §6.5; DM-INV-40, DM-INV-42 |
| IT-RT-13 | Instance loads only its sides (new r6) | T1 | the same table loaded by an instance configured as `adc-inbound` (both sides), `adc-inbound-internal` (internal) and `adc-inbound-external` (external); `sides.internal.instance` naming a different instance than the loader | `adc-inbound`: all entries; `-internal`: only Endpoints with `internal` in `sides` and only the internal listener; `-external`: likewise for external; a side not assigned to the loading instance is ignored (no listener); P5 per-Endpoint hashes only for loaded Endpoints | 04 §3.17 instances; 06 §6.1, §6.5; FR-188 |
| IT-RT-14 | Table contains only what authentication needs (new r6) | T0 | reflection / schema over `RouteTable` and the IT-RA-17 golden | fields limited to 04 §4.2.14 (no A2A method names, no mode, no preamble, no `includeHeaders` message lines, no upstream rewrite path); static check that the proxy has no code path reading withdrawn fields | 04 §4.2.14; `00` §18.3 |

#### 2.14.2 CallerAuthenticator — IT-CAUTH — Withdrawn

All rows **Withdrawn (2026-12-10 r2–r5: the listener-based `CallerAuthenticator` (internal
caller header, external deny-all) is replaced by `EndpointAuthenticator` — callers are
authenticated by Endpoint type on both sides, `00` §14.1, §14.6; D-Q-20/D-Q-21 withdrawn)**.

| ID | Former purpose | Now covered by |
|---|---|---|
| IT-CAUTH-01 | internalHeader | — (caller header withdrawn) |
| IT-CAUTH-02 | Header value hygiene | IT-EAUTH-04 (Authorization header hygiene) |
| IT-CAUTH-03 | denyAll on the external listener | — (external calls served per Endpoint type: IT-PROXY-37/40/42) |
| IT-CAUTH-04 | Unknown listener | IT-PROXY-37 (side listeners) |
| IT-CAUTH-05 | Goroutine safety and latency | IT-EAUTH-06 |
| IT-CAUTH-06 | Plug-in seam | IT-EAUTH-07 |

#### 2.14.3 IdentityForwarder — IT-IDF

*Revised 2026-12-10 r2–r5:* principal `endpoint:<e>` for every caller of an Endpoint (GAP-36);
header `inbound.proxy.identityHeader`, key `inbound.proxy.identityJwt.signingKey`.

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-IDF-01 | Strip client identity (*Revised 2026-12-10 r2–r5*) | T1 | outgoing request for each Endpoint type with `Authorization` (bearer token, mixed case, duplicates), the webhook signature header, `X-User-Id`, `Cookie`, a forged JWT in the identity header and the former `X-ADC-Caller` header | all removed (for every type — `open` and `webhook` included, proposed, I-51); exactly one identity header carrying the proxy JWT; the bearer token and the signature never reach upstream (canary in `fake-a2a` records) | Forward Post; 04 §3.17 step 7; 06 §6.4; T-10; 08 I-29 |
| IT-IDF-02 | JWT claims and signature (*Revised 2026-12-10 r2–r5*) | T1 | `Forward(out, "ep-bearer")`, `Forward(out, "ep-hook")` | `sub` = `endpoint:ep-bearer` / `endpoint:ep-hook` (`identity.subjectPrefix` from the table); `exp` ≤ now + `identityJwt.ttl` (5 min); `iat` set; signed with the configured key (`kid` present); verifiable with the public key | Forward; GAP-18; SP-05 |
| IT-IDF-03 | Missing signing key | T1 | key Secret absent | `Forward` error → request answered 503, nothing forwarded | Forward errors |
| IT-IDF-04 | Key rotation | T1 | signing-key Secret updated (ESO refresh) | subsequent JWTs signed with the new key; no restart | 04 §7.3 |
| IT-IDF-05 | Other headers preserved and set (*Revised 2026-12-10 r6*) | T1 | `traceparent`, `baggage`, `A2A-Version`, `Content-Type`, `Accept`; original `Host` and scheme | preserved; `Host` = the `adc-ingress` upstream; baggage gains only `adc.*` keys (`adc.endpoint`, `adc.worker`, `adc.model`, `adc.runtime_agent`); `X-ADC-Endpoint-Type` set. *(`X-Forwarded-Host` / `X-Forwarded-Proto` for agent-card URLs: Withdrawn (2026-12-10 r6: card not routed in the MVP, D-Q-42; `inbound.proxy.trustForwardedHeaders` withdrawn).)* | 04 §3.17 step 5, §8.1 |
| IT-IDF-06 | Goroutine safety | T1 (`-race`) | 10 000 parallel forwards for different Endpoints | no race; no identity cross-over (each JWT `sub` matches its request's Endpoint) | Forward concurrency |

#### 2.14.4 EndpointAuthenticator — IT-EAUTH (new 2026-12-10 r2–r5)

Implementations under test: `open`, `bearer-token`, `webhook` (delegating to `WebhookVerifier`),
registered by `Type()`. Preconditions per 04 §4.2.14 (Endpoint known and enabled on the side,
body read within the limit).

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-EAUTH-01 | `open` | T1 | any request with and without `Authorization` | `OK=true`; no Secret read | Authenticate; FR-172 |
| IT-EAUTH-02 | `bearer-token` (← IT-WV-03) | T1 | Secret `value=T1`; `Authorization: Bearer T1`; `bearer T1` (scheme case); `Bearer  T1` (double space); `Bearer T1x`; `Basic …`; missing header; empty token | OK; OK (scheme case-insensitive, RFC 6750); `bad_token`; `bad_token`; `missing_credentials`; `missing_credentials`; `missing_credentials` (no detail leaves the proxy: 401 problem only) | Authenticate; FR-172 |
| IT-EAUTH-03 | `webhook` delegates to WebhookVerifier | T1 | valid / tampered / missing signature, previous secret during and after overlap | `OK` mirrors `Verify` (`bad_signature`, `missing_credentials`); `UsedPrevious` surfaced to metrics | Authenticate; §4.2.11 |
| IT-EAUTH-04 | Header hygiene (← IT-CAUTH-02) | T1 | two `Authorization` headers; token with CR/LF, NUL, 8 KiB length, non-ASCII | `missing_credentials` / `bad_token`; no panic; nothing logged except the reason | Authenticate Pre; T-18 |
| IT-EAUTH-05 | Constant time and both candidates | T0 | instrumented compare counting `value` and `previous` comparisons; dudect-style timing (10⁵ samples, first- vs last-byte mismatch) for `bearer-token` | both candidates always compared (no early exit); Welch t-statistic below threshold | Authenticate; NFR-005 |
| IT-EAUTH-06 | Secret unavailable, concurrency (← IT-CAUTH-05) | T1 (`-race`) | Secret `adc-cred-<cred>` missing from the cache; 10 000 parallel calls on mixed types | `secret_unavailable` → 503 (not 401); no race; p99 < 1 ms | Authenticate errors/concurrency |
| IT-EAUTH-07 | Plug-in seam (← IT-CAUTH-06) | T1 | register a test `oidc-jwt` implementation and a table entry of that type | requests on that Endpoint authenticated by the plug-in without changes to routing, forwarding or the console; unknown type in a table → table rejected (IT-RT-02) | 04 §4.2.14 ("later types plug in here"); `00` §12 |
| IT-EAUTH-08 | Fuzz | T0 (fuzz) | `FuzzBearerAuth` over random headers and Secrets | no panic; never OK unless the token equals `value` or `previous` | Authenticate |

#### 2.14.5 ModeClassifier — IT-MODE (new 2026-12-10 r2–r5) — Withdrawn r6 from the MVP; Conditional (D-Q-39)

All rows **Withdrawn (2026-12-10 r6: the Inbound Auth Proxy does authentication only, `00`
§18.3; `ModeClassifier` is withdrawn from the proxy, 04 §4.2.14; mode enforcement is the
generated agentgateway policy `<a>-ep-<e>-webhook` — re-homed to IT-IPG-02/03 (goldens) and
IT-IGW-02/03/08 (T3 traffic))**. The rows are kept, revised to A2A 1.0 names only (`00` §18.9;
the v0.3 equivalence of 04 I-26 is withdrawn), as **Conditional (D-Q-39)** tests of the
proxy-side fallback (`06` I-06-26): they run only if D-Q-39 selects the fallback, and their
expected results must then equal the agentgateway behaviour of IT-IGW-03 (an A2A 1.0 JSON-RPC
body on a `webhook` Endpoint — including `SendMessage` with `returnImmediately` — is refused,
`06` I-06-27).

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-MODE-01 | `open` / `bearer-token`: no parsing — **Conditional (D-Q-39)** | T0 | bodies: `SendMessage` with/without `configuration.returnImmediately`, `SendStreamingMessage`, `GetTask`, invalid JSON, 1 MiB binary; methods POST and GET | `Allowed=true`, `Convert=false` for every input; the body is not parsed (parser spy not called) | Classify (fallback); FR-186; D-Q-39 |
| IT-MODE-02 | `webhook`: A2A async form refused — **Conditional (D-Q-39)** (*Revised 2026-12-10 r6*) | T0 | `SendMessage` with `params.configuration.returnImmediately: true` (with and without `taskPushNotificationConfig`) | `Allowed=false` (→ 400 `modeNotAllowedForEndpointType`), equal to IT-IGW-03. *("forwarded as is": Withdrawn (2026-12-10 r6: `06` I-06-27 — a webhook sender cannot select a mode or register a push URL).)* | Classify (fallback); 06 §6.4, I-06-27 |
| IT-MODE-03 | `webhook`: sync, streaming and task operations refused — **Conditional (D-Q-39)** (*Revised 2026-12-10 r6*) | T0 | `SendMessage` without `returnImmediately`; with `returnImmediately: false`; `SendStreamingMessage`; `GetTask`, `ListTasks`, `CancelTask`, `SubscribeToTask`, `GetExtendedAgentCard`, `CreateTaskPushNotificationConfig`, `GetTaskPushNotificationConfig`, `ListTaskPushNotificationConfigs`, `DeleteTaskPushNotificationConfig` | `Allowed=false` (→ 400 `modeNotAllowedForEndpointType`) for every body. *(v0.3 names `message/send`, `message/stream`, `tasks/get` as equivalents: Withdrawn (2026-12-10 r6: A2A 1.0 only, `00` §18.9) — a body with such a method is an ordinary delivery, IT-MODE-04.)* | Classify (fallback); FR-186; `00` §17, §18.4, §18.9 |
| IT-MODE-04 | `webhook`: other bodies are deliveries — **Conditional (D-Q-39)** | T0 | GitHub push event JSON; form-encoded body; non-JSON text; JSON without `jsonrpc`; JSON-RPC batch array | `Mode=delivery`, `Allowed=true`, `Convert=true` (a batch is converted to message text, never executed as JSON-RPC) | Classify (fallback) |
| IT-MODE-05 | `webhook`: non-POST — **Conditional (D-Q-39)** | T0 | GET (agent card), PUT, DELETE | `Allowed=false` → 405 `methodNotAllowed` (FR-179; 04 I-32) | Classify (fallback); 04 §4.3.5 |
| IT-MODE-06 | Peek only, bounded cost — **Conditional (D-Q-39)** | T1 | 1 MiB delivery with the JSON-RPC envelope at the end; deeply nested JSON (10⁴ levels) | classification reads only `jsonrpc`, `method`, `params.configuration`; p99 < 1 ms; nesting does not exhaust the stack (classified as delivery) | Classify (fallback) |
| IT-MODE-07 | Fuzz — **Conditional (D-Q-39)** | T0 (fuzz) | `FuzzClassify` | no panic; for `open`/`bearer-token` always allowed; for `webhook` never `Allowed=true` for a JSON-RPC body with a `method` | Classify (fallback) |

#### 2.14.6 WebhookConverter — IT-WCONV (new 2026-12-10 r2–r5) — Withdrawn r6 from the MVP; Conditional (D-Q-39)

All rows **Withdrawn (2026-12-10 r6: the webhook → A2A 1.0 `SendMessage` conversion is the
generated agentgateway policy, `00` §18.3, 04 §4.2.16 — re-homed to IT-IPG-02/04 (goldens, CEL
literal escaping) and IT-IGW-04/05 (T3 traffic))**. Kept as **Conditional (D-Q-39)** tests of
the proxy-side fallback; when they run, their message shape must equal the agentgateway output
of IT-IPG-02 (same preamble / header-line / raw-body layout, `ROLE_USER`,
`configuration.returnImmediately: true`, `A2A-Version: 1.0`).

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-WCONV-01 | Request shape — **Conditional (D-Q-39)** | T0 | `ep-hook` payload `{preamble: "PR event", includeHeaders: [X-GitHub-Event, X-GitHub-Delivery]}`; GitHub push body | JSON-RPC 2.0 `SendMessage`, `params.configuration.returnImmediately: true`, one user message whose text is the preamble, then `X-GitHub-Event: push` and `X-GitHub-Delivery: <id>` lines (configured order), then the raw body byte for byte; message `role: ROLE_USER`; request header `A2A-Version: 1.0` | Convert (fallback); 06 §6.4; FR-180 (← IT-WR-07); D-Q-39 |
| IT-WCONV-02 | Missing and repeated headers — **Conditional (D-Q-39)** | T0 | listed header absent; header sent twice; header name case variants | absent header omitted (no empty line); repeated values joined per RFC 9110; matching case-insensitive, output uses the configured name | Convert; D-Q-39 |
| IT-WCONV-03 | Non-text bodies — **Conditional (D-Q-39)** | T0 | binary body; invalid UTF-8 | base64 with a note line (proposed, 04 §4.2.14) — or `*ValidationError` if the proposal is rejected (parameterised) | Convert errors; D-Q-39 |
| IT-WCONV-04 | No authentication material in the message — **Conditional (D-Q-39)** | T0 | `includeHeaders` lists `X-Hub-Signature-256`, `Authorization`, `Cookie` | these headers are never copied into the message text (DM-INV-42 rejects such lists at the API, IT-API-42); other listed headers copied | Convert; NFR-001; 08 I-29; D-Q-39 |
| IT-WCONV-05 | Determinism and fuzz — **Conditional (D-Q-39)** | T0 (fuzz) | same input 1 000×; `FuzzConvert` | byte-identical output apart from the JSON-RPC `id`/`messageId` (UUIDs); no panic | Convert; D-Q-39 |

### 2.15 EndpointResolver (C18, 04 §4.2.15; new 2026-12-10; *rewritten r2–r5*) — IT-EP

*Revised 2026-12-10 r2–r5:* URL `<inbound.<side>.baseUrl>/<endpoint>/<worker>-<model>` per enabled
side; the agent URL `<base>/<worker>-<model>`, `AgentPathPrefix` and `WebhookURL` are withdrawn.

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-EP-01 | Constructor validation (*Revised 2026-12-10 r2–r5*) | T0 | internal base empty; relative URL; `ftp://`; query; fragment; trailing `/`; external empty | empty internal → startup error naming `inbound.internal.baseUrl`; invalid values → error naming the side key; trailing `/` normalised; external empty accepted (`SideConfigured(external)=false`) | New; FR-141, FR-144 |
| IT-EP-02 | Decided examples (*Revised 2026-12-10 r6*) | T0 | base `https://api.example.com`, Endpoint `github`, Worker `review`, Models `alpha` and `beta` | `https://api.example.com/github/review-alpha` and `https://api.example.com/github/review-beta`; `CardURL == ""` while `Capabilities.AgentCardRouted=false` (kagent MVP). *(Card URL `…/review-alpha/.well-known/agent-card.json`: Withdrawn (2026-12-10 r6: card not routed in the MVP, D-Q-42; produced again only when `AgentCardRouted=true`, IT-EP-11).)* | URLs; `00` §14.1, §15.3; FR-175; AC-INVOKE-14 (cause) |
| IT-EP-03 | Separator and base-path handling (*Revised 2026-12-10 r2–r5*) | T0 | bases with trailing slash, with port, with nested path `/adc/agents` | exactly one `/` between base, Endpoint and Runtime Agent id; port and path preserved | URLs Post |
| IT-EP-04 | Unset external base (*Revised 2026-12-10 r2–r5*) | T0 | external `""`; Endpoint with sides [internal, external] | `URLs` returns only the internal entry; `EndpointBaseURL(external, e)` → `ok=false` | URLs; UC-18; DM-INV-37; AC-INVOKE-23 (cause) |
| IT-EP-05 | Webhook URL | — | — | **Withdrawn (2026-12-10 r2–r5: no separate webhook URL form; a `webhook` Endpoint uses the Endpoint URL — re-homed to IT-EP-09)** | — |
| IT-EP-06 | Base path per side (*Revised 2026-12-10 r2–r5*; was "AgentPathPrefix") | T0 | bases `https://a.test/int` (internal), `https://b.test/ext/v1` (external), `https://c.test` | `BasePath` = `/int`, `/ext/v1`, `""` — equal to `routes.yaml` `sides.<side>.basePath` and to the ingress match prefix of IT-RAG-39 | BasePath; 06 §6.1, §6.2 |
| IT-EP-07 | Property (*Revised 2026-12-10 r2–r5*) | T0 | `rapid` over valid names, types, side sets and bases | every URL parses; path ends with `/<e>/<w>-<m>`; one URL per enabled configured side; pure | URLs |
| IT-EP-08 | API and controller parity (*Revised 2026-12-10 r2–r5*) | T1 | compute URLs for the baseline through C2 (E37, E44) and C6 (Worker `runtimeAgents[].endpointUrls[]`, Endpoint `status.sides[].baseUrl`, `subscribers[]`) | identical strings (shared library; golden `test/fixtures/endpoints/baseline.json`) | 04 §1.3 item 6; FR-078, FR-175 |
| IT-EP-09 | `webhook` Endpoint URLs (new r2–r5; ← IT-EP-05; *Revised 2026-12-10 r6*) | T0 | `URLs("ep-hook", "webhook", [internal, external], "at-hook", "stub-a")` | two URLs, `CardURL == ""` (card and other non-POST requests are answered `405` by the agentgateway webhook policy, 06 I-06-29, IT-IGW-08) | URLs; 06 §6.6 |
| IT-EP-10 | Disabled Endpoint and side bases (new r2–r5) | T0 | sides `[]`; `EndpointBaseURL(internal, "github")` | `URLs` empty; `https://agents.int.adc.test/github` (05 `EndpointSideStatus.baseUrl`) | URLs; EndpointBaseURL; FR-174 |
| IT-EP-11 | Card URLs follow `AgentCardRouted` (new r6) | T0 | resolver constructed with `AgentCardRouted=false` (kagent MVP) and `true` (test adapter); `open`, `bearer-token`, `webhook` Endpoints | `false`: no card URL for any type (E37, E44, status); `true`: card URL = Endpoint URL + `/.well-known/agent-card.json` for `open`/`bearer-token`, none for `webhook` | 04 §4.2.8 `AgentCardRouted`, §3.18; D-Q-42; 04 I-33 |
| IT-EP-12 | Serving proxy instance per side (new r6) | T0 | `inbound.proxy.instances` = one `adc-inbound` (both sides) / two (`adc-inbound-internal`, `adc-inbound-external`) | resolver reports per side the serving instance, its Service and port (`adc-inbound:8080`/`:8081`; `adc-inbound-internal:8080`, `adc-inbound-external:8081`) — the values used by EndpointSync (IT-RAG-52) and the routing table `sides.<side>.instance` | 04 §3.18 (r6), §3.17 instances; FR-188 |

### 2.16 InboundPolicyGenerator (C7, 04 §4.2.16; new 2026-12-10 r6) — IT-IPG

Package `pkg/runtime/kagent/inboundpolicy` (pure library). Re-homes the agentgateway side of the
former IT-MODE / IT-WCONV / IT-PROXY-07/44/45 rows: the generator renders, per Runtime Agent,
`AgentgatewayPolicy <a>-inbound-rewrite` (all rules) and `<a>-ep-<e>-webhook` (webhook rules)
with the shapes of 06 §6.3–§6.4. Goldens: `test/fixtures/runtime/kagent/inbound-policy/*.yaml`
(G-INB-REWRITE, G-INB-WEBHOOK, §4), shared with IT-RAG-47/48. Real agentgateway behaviour of
the generated objects: IT-IGW (T3) and spikes SP-35 / SP-36.

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-IPG-01 | Rewrite policy golden | T0 | `RuleInput`s of `at-beta-stub-a` for `ep-open` and `ep-bearer` (`RewritePath` `/agents/adc-runtime/at-beta-stub-a`) | `Generated.Rewrite` equals G-INB-REWRITE: `AgentgatewayPolicy at-beta-stub-a-inbound-rewrite` in `adc-system`, owner labels (Worker, runtime agent), **one** `targetRefs` entry per rule (`kind: HTTPRoute`, `name: at-beta-stub-a-inbound`, `sectionName: ep-<e>`, sorted), `traffic.transformation.request.set` = `{name: ":path", value: "'/agents/adc-runtime/at-beta-stub-a'"}` (a CEL **string literal** — path and query replaced, V-30) | Generate; 04 §4.2.16; 06 §6.3; V-30 |
| IT-IPG-02 | Webhook policy golden | T0 | `RuleInput` for `ep-hook` with `Webhook{Preamble: "PR event", IncludeHeaders: [X-GitHub-Event, X-GitHub-Delivery]}` | `Generated.Webhook` equals G-INB-WEBHOOK: `AgentgatewayPolicy at-hook-stub-a-ep-ep-hook-webhook`, `targetRefs` = rule `ep-ep-hook` only; `traffic.directResponse.conditional` with, in this order, (1) `request.method != 'POST'` → `status: 405`, `Allow: POST`, body `{"error":"methodNotAllowed"}` (06 I-06-29, proposed r6) and (2) condition on `json(request.body).jsonrpc == '2.0'` and a non-empty `method` → `status: 400`, `Content-Type: application/json`, body `{"error":"modeNotAllowedForEndpointType"}`; request transformation setting `Content-Type: application/json`, `A2A-Version: 1.0` and a body `toJson({...})` with `"method": "SendMessage"`, `params.configuration.returnImmediately: true`, `message.role: "ROLE_USER"`, one text part = preamble, `X-GitHub-Event: …` and `X-GitHub-Delivery: …` lines (configured order), raw body; response transformation `:status` `202`, body `{"taskId": json(response.body).result.task.id}` guarded by `has(json(response.body).result)` (JSON-RPC errors unchanged) | Generate; 04 §4.2.16; 06 §6.4; GAP-38, V-32; FR-180, FR-186 |
| IT-IPG-03 | Policy set per Endpoint type | T0 | rules of one Runtime Agent: `open`, `bearer-token`, two `webhook` Endpoints; then the same agent with only `open` | rewrite policy with one `targetRefs` entry per rule (4, then 1); exactly one webhook policy per `webhook` rule (2, then 0); `open` / `bearer-token` rules never get a webhook policy (body forwarded unchanged, all three modes allowed) | Generate Post; 06 §6.4 table |
| IT-IPG-04 | CEL literal escaping — no injection (property + fuzz) | T0 (`rapid`, fuzz) | preambles and header names/values containing `'`, `"`, `\`, `\n`, `}`, `' + request.headers['authorization'] + '`, `${…}`, Unicode, 4 KiB text; `FuzzGeneratePolicy` | every Endpoint-supplied string appears in the CEL source only inside a string literal: parsing the generated expressions with `cel-go` (declared functions `json`, `toJson`, `default`, `uuid`, `string`) yields an AST whose only references are `request.body`, `request.headers[<literal>]`, `response.body` and the declared functions; evaluating with a test environment reproduces the input text byte for byte; no panic | Generate ("escaped CEL string literals"); 04 §4.2.16; T-28 |
| IT-IPG-05 | Determinism, purity, concurrency | T0/T1 (`-race`) | same rules permuted; 1 000 calls; 64 goroutines | byte-identical output (sorted `targetRefs`, stable key order); no I/O; no race; p99 < 1 ms | Generate idempotency/concurrency/timeout |
| IT-IPG-06 | Preconditions and errors | T0 | empty `RewritePath`; `webhook` rule without `Webhook`; preamble with invalid UTF-8; `IncludeHeaders` with an invalid header token; adapter test double without the capability | `*ValidationError` (first three, naming the field); `*ValidationError` (header); `*UnsupportedError`; nothing generated | Generate Pre/errors |
| IT-IPG-07 | A2A 1.0 only in generated content | T0 | grep and decode of every generated object and golden | method `SendMessage`, `configuration.returnImmediately`, `ROLE_USER`, header `A2A-Version: 1.0`; none of `message/send`, `message/stream`, `tasks/get`, `tasks/cancel`, `blocking`, `role: "user"`, `kind: "text"` | `00` §18.9; 06 I-06-28 |
| IT-IPG-08 | Generated objects pass the agentgateway schema | T2 | apply the goldens of IT-IPG-01…03 to envtest with the agentgateway CRDs (pinned version) | accepted by the CRD OpenAPI / CEL validation; `targetRefs` reference existing `sectionName`s of the IT-RAG-32 route; server-side dry-run of a policy with a `sectionName` that does not exist → recorded behaviour (accepted, unresolved status) | 06 §6.3–§6.4; SP-16 |

### 2.17 ModelCatalog (C2, C6, 04 §4.2.17; new 2026-12-10 r6) — IT-MCAT

Package `pkg/models`. Inputs: the fixture models list of 08 §4.1 (`anthropic stub-1` — no
effort choices; `openai stub-o1` — `none`, `minimal`, `low`, `medium`, `high`, `xhigh`;
`openai stub-o2` — none; `anthropic claude-haiku-5-5`, `claude-sonnet-5-5`, `claude-fable-5-2`)
and the kagent adapter's `Capabilities` (`EffortValues`: `anthropic` → `default`; `openai` →
`default`, `none`, `minimal`, `low`, `medium`, `high`, `xhigh`; `Providers`: `anthropic`,
`openai`). The same contract suite runs against the fake catalog used by API tests.

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-MCAT-01 | List order and effort choices | T0 | fixture list; an entry listing `default` explicitly and twice in `efforts[]` | `List()` in Helm order; every entry's `Efforts` starts with `default` followed by `efforts[]` deduplicated (`stub-1`: `[default]`; `stub-o1`: `[default, none, minimal, low, medium, high, xhigh]`); explicit `default` has no effect; `DisplayName` as configured | List; `00` §18.1; 05 §3.2.1; FR-056 |
| IT-MCAT-02 | Check table | T0 | (`anthropic`,`stub-1`,`default`); (`openai`,`stub-o1`,`high`); (`openai`,`stub-o1`,`minimal`); (`openai`,`stub-o2`,`high`); (`anthropic`,`stub-1`,`low`); (`anthropic`,`gpt-x`,`default`); (`openai`,`stub-1`,`default`) (pair not listed); (`anthropic`,`claude-sonnet-5-5`,`default`) | nil; nil; nil; `EffortNotAvailable`; `EffortNotAvailable`; `ModelNotAvailable`; `ModelNotAvailable`; nil — errors are `*ValidationError` with field paths `spec.modelId` / `spec.effort` | Check; DM-INV-41 |
| IT-MCAT-03 | DefaultEffort | T0 | `defaults.model.effort` = `default`, then `high` | `default` everywhere; with `high`: `stub-o1` → `high`, `stub-o2` and all `anthropic` models → `default` | DefaultEffort; 05 §2.2.1; FR-145 |
| IT-MCAT-04 | Start-up validation (FR-144) | T0 | `NewModelCatalog` with: empty list; duplicate (`provider`, `modelId`); provider `gemini` (not in `Providers`); `anthropic` entry with `efforts: [low]` (GAP-01); `openai` entry with `efforts: [turbo]`; `displayName` of 65 chars; `defaults.model.effort: turbo` | each fails with an error naming the Helm key (`models.available[<i>]…` or `defaults.model.effort`); the console and the controller refuse to start (readiness never true, IT-HELM-16 for the schema part) | NewModelCatalog; DM-INV-41; GAP-37; FR-144 |
| IT-MCAT-05 | Purity and concurrency | T1 (`-race`) | 64 goroutines × 10 000 `Check`/`List` | no race; `List` returns copies (mutating the result does not change later results) | List / Check concurrency |
| IT-MCAT-06 | Capabilities match the kagent CRD | T2 | read the `ModelConfig` CRD schema (envtest, pinned kagent) | the enum of `spec.openAI.reasoningEffort` equals `EffortValues["openai"]` minus `default`; no effort field under `spec.anthropic` (and the other providers, GAP-37); a change of the CRD enum fails this test (re-run SP-34) | 04 §4.2.8 `EffortValues`; 06 §3.2, GAP-37; V-31 (SP-34) |

---

## 3. Component integration suites

### 3.1 Console API ↔ PolicyEngine (and the mutation pipeline)

#### 3.1.1 Permission matrix, table-driven — IT-PM

**Harness (T1):** real `adc-console` HTTP handler (C2 + C3 + C4 + C5 + C13 + C14 + C18; C12 withdrawn) with
`mock-oidc` sessions for `alice`/`bob`, `git-http` remote seeded with
`test/fixtures/console/baseline/` (the 08 §4 fixture set as ConfigMap envelopes, incl. the
Endpoints `ep-open`, `ep-hook`, `ep-bearer`, `ep-bearer-2`, `ep-off`, `ep-locked`, `ep-user`,
`ep-user-rel`, `ep-pinned`), fake CredentialStore that passes the IT-SW contract suite, `memstore`
StorageBackend/StatusStore and `fake-argo`.

**Generator:** `test/fixtures/policy/matrix.yaml` is a machine-readable copy of spec §5
(*Revised 2026-12-10 r2–r5:* 57 rows, 55 active — the Worker rows "invoke" and "set harness
override" are withdrawn; the Endpoint kind rows (create, read, update, enable/disable, delete,
connect, relate-edit, change flags) and the Worker rows "subscribe to an Endpoint" and
"unsubscribe from an Endpoint" are added; Credential "connect" includes Endpoints). The generator
expands every row × {admin, user} × {flag unset, flag set} (skipping "—" cells) into an HTTP
scenario using the action → request mapping below; additional dimensions are added where FR-019
needs them (container editable vs not). Expected outcome: `Y` → 2xx and exactly one commit (none
for reads); `N` → 403 with the reason code of the governing flag (`adminOnlyKind` for admin-only
kinds, `flagsAdminOnly` for "change flags", `credentialValue` for value reveal), **no commit**,
one audit `deny` event, and `adc_authz_denials_total{kind,action,reason}` +1. A coverage
assertion fails the suite if any active matrix row produces no scenario (NFR-007;
AC-PERM-29/AC-NFR-13 rely on this at system level).

*Revised 2026-12-10 r6 (`00` §18.6, ADR-011; 04 §4.2.2):* the expected outcome of every
"create" row and the flags a user must create with are derived from the **configured** per-kind
defaults (`KindDefaults`, Helm `defaults.<kind>`), not from a fixed kind list. The generator runs
three times: with the shipped chart defaults (`values-t1.yaml`), with variant **K**
(`values-t1-k.yaml`: Endpoint and Credential default adminEdit unset, Endpoint sides on create
`internal` and `external`) and with variant **K2** (`values-t1-k2.yaml`: Model, Connection,
GitRepository default adminEdit unset; Worker and Prompt default adminEdit set) — 08 §4.1. A
matrix cell "admin-only kind" is evaluated as "configured `adminEdit` default set". No Endpoint
special case exists (IT-PE-30).

| Matrix action | Request used | Fixture objects (flag variant) |
|---|---|---|
| create (*Revised 2026-12-10 r6*) | E4 `POST /api/v1/{kind}` (E39 for Endpoints) with the **configured** per-kind default flags (`defaults.<kind>.permissions`) | new `it-<kind>-<n>` |
| read | E3 list + E5 get (E40/E41 for Endpoints) | every baseline object |
| update | E6 `PUT` changing `description` (E42 for Endpoints) | `<kind>-open` (flag unset) / `<kind>-locked` (adminEdit); Endpoints `ep-user` / `ep-bearer` |
| enable / disable (Endpoint, new r2–r5) | E42 setting `internal: false` / `true` | `ep-user` / `ep-bearer` |
| delete | E8 (E43 for Endpoints) on an object contained nowhere | `<kind>-open-unref` / `<kind>-locked-unref`; Endpoints `it-ep-unref-user` / `it-ep-unref-locked` |
| connect (add as contained) | E6 on an editable container (Worker; Model/Connection/GitRepository/Endpoint for Credential) adding the target | `stub-open`/`stub-locked`, `p-base`/`p-restricted`, `echo-userconn`/`echo-b-ro`, `gh-test-open`/`gh-test-restricted`, `dev-managed`/`restricted-token`; Endpoints `ep-open`/`ep-locked` |
| change contained lists (*Revised 2026-12-10 r2–r5*) | E6/E42 on the **container** adding, removing, re-ordering or changing attributes of a contained entry; flag = container's adminRelate | Worker `at-beta` / `at-rel-src` (incl. `endpointRefs`); Model `stub-open` / `stub-open-rel`; Connection `echo-userconn` / `echo-userconn-rel`; GitRepository `gh-test-open` / `gh-test-rel`; Endpoint `ep-user` / `ep-user-rel` (`credentialRef`) |
| subscribe / unsubscribe (Worker, new r2–r5) | E6 Worker adding / removing an `endpointRefs` entry | add: Worker `at-beta`/`at-rel-src` × Endpoint `ep-open`/`ep-locked` (FR-019: both must allow); remove: `at-beta`/`at-rel-src` removing `ep-locked` (Endpoint flags never block removal) |
| invoke | — | **Withdrawn (2026-12-10: console does not invoke, `00` §13.6)** — no scenario generated; IT-PM-04 asserts `allowedActions` has no `invoke` |
| view endpoint URLs | E37 `GET /api/v1/workers/{name}/endpoints`, E44 `GET /api/v1/endpoints/{name}/urls` | `at-beta` / `at-locked`; `ep-bearer` / `ep-locked` (always `Y` for both roles) |
| set harness override | — | **Withdrawn (2026-12-10 r2–r5: no harness override in the MVP, `00` §14.5; FR-077)** — no scenario generated; IT-PM-10 withdrawn |
| change flags | E11 and E6 with changed `flags` | any (incl. Endpoints) |
| view secret value | E16 | `dev-managed` / `echo-a-token` (managed and existing variants); `ep-dev-token` / `ep-bearer-token` |
| update / rotate value | E13, E15 | `dev-managed` / `echo-a-token` (managed and existing variants); `ep-dev-token` / `ep-bearer-token` |

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-PM-01 | Full matrix through the API (*Revised 2026-12-10 r6*) | T1 | generator above (≈ 290 scenarios per defaults variant, parallel subtests) with the shipped defaults, variant K and variant K2 | every cell as in spec §5 (55 active rows) with "admin-only kind" = configured adminEdit default; contained object's adminRelate never consulted; coverage assertion passes for each variant | PolicyEngine.AuthorizeChange/AuthorizeAction; FR-010…FR-023, FR-177; NFR-007; spec §5; `00` §18.6 |
| IT-PM-02 | Composite checks (FR-019) (*Revised 2026-12-10 r2–r5*) | T1 | user edits Worker that is adminEdit (adds open Model); user edits `at-rel-src` (adminRelate) adding `stub-locked` and removing `p-base`; user binds `dev-managed` into an adminEdit Connection; user subscribes `at-rel-src` to `ep-locked` | 403 `adminEdit`; 403 with `adminConnect` (Model/stub-locked) and `adminRelate` (Worker/at-rel-src) ×2; 403 `adminEdit`; 403 with `adminRelate` (Worker) and `adminConnect` (Endpoint/ep-locked) | FR-019, FR-177; AC-PERM-19; AC-ENDPOINT-20 (cause) |
| IT-PM-03 | All violations returned (*Revised 2026-12-10*) | T1 | crafted request of 04 §5.8 | 403 with 4 `violations` (reason, resource, association, `flagOn`) sorted as IT-PE-03; problem `traceId` present | FR-023; 04 §4.3.3 |
| IT-PM-04 | `allowedActions` matches outcomes (*Revised 2026-12-10 r2–r5*) | T1 | for every matrix scenario, GET the resource as the same principal before acting | `allowedActions.update/delete/changeFlags/changeContainedLists/revealValue/writeValue` (and for Endpoints `enableDisable`) and `protectedAssociations` predict the API outcome exactly; no `invoke` and no `setHarnessOverride` field; `denialHints` name the same reasons | AllowedActions; FR-005, UI-3…UI-6 |
| IT-PM-05 | Flag change effective immediately | T1 | `alice` E11 sets `adminConnect` on `stub-open`; `bob` immediately adds it to a Worker (same replica, no `X-ADC-Min-Commit`) | 403 `adminConnect`; E11 response `affectedWorkers` = count of current containers; existing containment unchanged | E11; FR-015, UC-11 |
| IT-PM-06 | Race: flag set between load and save (*Revised 2026-12-10*) | T1 | `bob` loads Worker form (GET); `alice` sets (a) `adminConnect` on `stub-open`, (b) `adminRelate` on the Worker; `bob` saves adding `stub-open` with the old ETag | (a) 403 `adminConnect`; (b) 403 `adminRelate` (re-evaluated in the commit transaction); no commit | UC-7 7a/7b; §6.2; AC-PERM-13 |
| IT-PM-07 | adminConnect on Worker has no effect | T1 | set adminConnect on a Worker; user edits it | allowed | FR-015, Q-3 |
| IT-PM-08 | Precedence of 401/CSRF/403/422 | T1 | unauthenticated; cookie without CSRF; user with invalid body attaching a locked Model | 401; 403 `csrf`; validation and authorisation both evaluated: response 422 if invalid regardless of authz (no information about flags leaked to invalid requests) — order fixed in OpenAPI and asserted | 04 C2 pipeline steps 1–6 |
| IT-PM-09 | Credential value endpoints (*Revised 2026-12-10 r2–r5*) | T1 | E12–E17 × {alice, bob} × {`dev-managed` (managed), `echo-a-token` (managed, adminEdit), `anthropic-inference` (existing), `pinned-token` (existing, `remoteRef.version` pinned), `ep-dev-token` (bearer-token, adminEdit cleared), `ep-bearer-token` (value generated on the Credential form, adminEdit)} | per spec §5 rows for both source types (existing entries are readable and writable, `00` §13.8); pinned writes → 409 `valueReadOnly`; E17 on existing by `bob` with adminEdit set → 403 `adminEdit` | FR-016, FR-042, FR-044; AC-CRED-16/17 (cause) |
| IT-PM-10 | Harness override through the API | — | — | **Withdrawn (2026-12-10 r2–r5: no harness override in the MVP, `00` §14.5; FR-077, DM-INV-27 and AC-WORKER-16 withdrawn; a `harnessProfile` field is rejected as unknown — IT-CODEC-12, IT-API-02)** | — |
| IT-PM-11 | Endpoint URLs visible to everyone (*Revised 2026-12-10 r2–r5*) | T1 | E37 as `bob` and `alice` on `at-locked` (adminEdit), `at-rel-src`, a Worker with zero Models and a Worker without subscriptions; E44 on `ep-locked` and `ep-off` | 200 for both roles; same body; zero-Model Worker → empty `runtimeAgents` with `NoModels`; no subscriptions → `NoEndpoints` hint; `ep-off` → no URLs (disabled) | E37, E44; FR-078, FR-175; spec §5 "view endpoint URLs", "Endpoint read" |
| IT-PM-12 | Endpoint is admin-only under the shipped defaults (new r2–r5; *Revised 2026-12-10 r6*) | T1 | shipped defaults: `bob` E39 (open, webhook, bearer-token — Credentials pre-created with E4); `alice` E39 each type; `bob` E11 on `ep-user` | 403 `adminOnlyKind` (no commit) because `defaults.endpoint.permissions.adminEdit` is set — not because the kind is Endpoint (variant K: IT-PM-15); 201 ×3; 403 `flagsAdminOnly`. *("no generated value": Withdrawn (2026-12-10 r6: no inline Credential creation, `00` §18.7).)* | E39, E11; FR-012; DM-INV-07, DM-INV-33; AC-ENDPOINT-05 (cause) |
| IT-PM-13 | Endpoint updates by users (new r2–r5) | T1 | `bob` on `ep-user` (adminEdit cleared): change description, disable (`internal: false`), re-enable, change `credentialRef` to `ep-dev-token`; same on `ep-user-rel` (adminRelate); same on `ep-bearer` (adminEdit) | `ep-user`: all 200; `ep-user-rel`: description/enable 200, `credentialRef` 403 `adminRelate`; `ep-bearer`: all 403 `adminEdit` | E42; FR-011, FR-017, FR-174; AC-ENDPOINT-05/07/22 (cause) |
| IT-PM-14 | Subscription governed by Worker + Endpoint flags (new r2–r5) | T1 | `bob`: `at-beta` += `ep-open` (200); `at-beta` += `ep-locked` (403 `adminConnect`); `alice` adds `ep-locked` to `at-beta`; `bob` removes it (200); `bob` on `at-rel-src` removes `ep-bearer` (403 `adminRelate`); `ep-pinned` (adminRelate set on the Endpoint) subscribed by `bob` | as listed; adminRelate/adminEdit on the Endpoint never consulted for subscribing or unsubscribing (`ep-pinned` subscribe 200); E37 reflects the new list after commit | FR-177, FR-019; `00` §14.6; AS-11; AC-ENDPOINT-20/21 (cause) |
| IT-PM-15 | Modified defaults let users create Endpoints and Credentials (new r6) | T1 (variant K) | `bob` E4 Credential `it-k-token` (`bearer-token`, flags omitted); `bob` E39 `bearer-token` Endpoint `it-k-ep` referencing it, flags and sides omitted; `bob` E39 with `adminEdit: true`; `bob` E4 Model; `bob` subscribes `at-beta` to `it-k-ep`; E2 as `bob` | 201 with flags = configured defaults (adminEdit unset) written explicitly into `spec.yaml`; 201 with `internal: true`, `external: true` written explicitly; 403 `flagsAdminOnly` (DM-INV-10); 403 `adminOnlyKind` (Model default unchanged); 200; E2 `kindDefaults.endpoint.permissions.adminEdit=false`; every other rule (adminRelate on `it-k-ep`'s Credential reference, adminConnect on subscribing) applies unchanged | FR-011, FR-012, FR-145; `00` §18.6; DM-INV-07, DM-INV-10; AC-PERM-32 (cause) |
| IT-PM-16 | Inverted defaults for the other kinds (new r6) | T1 (variant K2) | `bob` creates Worker, Prompt, Model, Connection, GitRepository with flags omitted | Worker, Prompt → 403 `adminOnlyKind`; Model, Connection, GitRepository → 201 with the configured flags; `alice` creates a Worker with `adminEdit: false` → 201 (admin may choose other values) | FR-011, FR-012; `00` §18.6; AC-PERM-32 (cause) |

#### 3.1.2 Mutation pipeline and REST conventions — IT-API

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-API-01 | Typed error → problem mapping (*Revised 2026-12-10*) | T1 | handler test injecting each typed error of 04 §4.1 | HTTP status and `code` exactly per table (incl. `*ConflictError` → 409 `conflict` for a stale If-Match and for retries exhausted, `*ValueReadOnlyError` → 409 `valueReadOnly`, `*CSRFError` → 403 `csrf`, `*AuditWriteError` → 500, `*UnavailableError{secretStore}` → 503 `secretStoreUnavailable`); withdrawn `*NotReadyError`, `*ExternallyManagedError`, `*RuntimeRejectedError` have no mapping and are not constructible (compile-time check); body valid `application/problem+json`; `detail` sanitised | 04 §4.1, §4.3.3 |
| IT-API-02 | Strict decoding | T1 | unknown field; `flags` and `spec.permissions` both present and different | 422; conflicting flags → 422 (04 §4.3.1) | 04 §4.3.1 |
| IT-API-03 | Preconditions | T1 | PUT without `If-Match`; with stale ETag | 428 `preconditionRequired`; stale → 409 `conflict` with `currentVersion` (FR-034) | FR-034, Q-16 |
| IT-API-04 | Name immutability | T1 | PUT with body name ≠ path name | 422 | FR-032 |
| IT-API-05 | Idempotency-Key | T1 | create twice with same key/principal; same key other principal; replay after 11 min (fake clock) | one commit, replay header `Idempotent-Replayed: true`; other principal not replayed (409 `alreadyExists`); after expiry 409 | 04 §4.3.1 |
| IT-API-06 | Read-your-writes header | T1 | two API replicas; mutate on A, read on B with `X-ADC-Min-Commit` | B returns the new version; without header B may be stale; if not reached in 2 s → 504 | §6.1 |
| IT-API-07 | Mutation rate limit | T1 | 21 mutations in 60 s by `bob` | 21st → 429 + `Retry-After`; `alice` unaffected | 04 §4.3.1 |
| IT-API-08 | OpenAPI conformance | T1 | every T1 test response validated by middleware | zero schema violations; no runtime-specific field names in schemas (`kagent`, `agentgateway`, `EgressPolicy`, …) | NFR-010; AC-NEUT-02 (component cause) |
| IT-API-09 | Pagination across snapshot change | T1 | list with `limit=2`; commit in between | no duplicates/skips for unchanged names; `snapshotChanged: true` | 04 §4.3.1 |
| IT-API-10 | Reveal hygiene (*Revised 2026-12-10*) | T1 | E16 as permitted principal | `Cache-Control: no-store`; audit `revealValue` written **before** `CredentialStore.Reveal` is called (ordering asserted via capture timestamps); access log has no body | FR-016, FR-160; 04 C14 |
| IT-API-11 | Value ETag independence | T1 | description edit (object ETag) and rotation (value ETag `"v<n>"`) concurrently | both succeed; each conflicts only with its own version | 04 §4.3.5 E13 |
| IT-API-12 | Delete referenced | T1 | E8 on `stub-a` | 409 `referenced` with `referrers` list; no commit | FR-031; E8 |
| IT-API-13 | Credential create with value — ordering and compensation (*Revised 2026-12-10*) | T1 | `managed` Credential: (a) normal; (b) `git-http` rejects push | (a) `CredentialStore.Put` before commit, manifest `valueVersion: 1`; (b) 503 `gitUnavailable`, `CredentialStore.Delete` called, no push Secret/PushSecret left | E4 credentials; UC-2 5a |
| IT-API-14 | PushSecret slow | T1 | remote store; fake CredentialStore reports `StoreSynced=false` after 30 s | 202 with Credential state `Syncing` | 04 C5 failure modes |
| IT-API-15 | Connection with generated webhook secret | — | — | **Withdrawn (2026-12-10 r2–r5: webhooks belong to Endpoints, not Connections; no Webhook IDs — re-homed to IT-API-30, itself withdrawn r6: Endpoint Credentials are created as Credentials, E4/E14)** | — |
| IT-API-16 | Zero Models and zero subscriptions (*Revised 2026-12-10 r2–r5*) | T1 | create Worker with `modelRefs: []`; create Worker with Models and `endpointRefs: []` | 201 with `status.warnings: ["NoModels"]`; 201 with hint `NoEndpoints` (Worker not callable); no confirmation flag required; E37 returns no URLs in both cases | FR-073, FR-177; E4, E37 |
| IT-API-17 | Validation rules on save (*Revised 2026-12-10 r6*) | T1 | Runtime Agent name collision (`a-b`+`c` vs `a`+`b-c`); Worker name 41 chars; FR-093 overlapping rules with different Credentials on one Worker; Connection and GitRepository with the same name; distinct Prompt refs over `Capabilities().MaxDistinctPromptRefs` (18 − D of the default template); rendered prompt > 256 KiB; duplicate `endpointRefs` entry; `endpointRefs` naming a missing Endpoint | 422 with the matching `fieldErrors` code each. *(Model effort outside `Capabilities().EffortValues`: re-homed r6 to IT-API-40 — validated against the configured models list, DM-INV-41.)* | FR-030, FR-072, FR-093, FR-096, FR-177; DM-INV-04/21/38 |
| IT-API-18 | Error hygiene | T1 | runtime error message with canary; Kubernetes error with Secret data in message | problem `detail` truncated, scrubbed, no canary | NFR-001; 04 §4.3.3 |
| IT-API-19 | Audit for every mutation | T1 | each successful mutation verb | one audit event with `commit_sha` = `X-ADC-Commit` | FR-160, FR-161 |
| IT-API-20 | Write value of an existing entry (new) | T1 | `bob` E13 on `anthropic-inference` (existing, adminEdit unset) with `If-Match: "v0"`; then E15 rotate | 200; fake CredentialStore received `Put` with source `existing`; value ETag `"v1"`; manifest `valueVersion` bumped by one commit | E13, E15; `00` §13.8; FR-044; AC-CRED-17 (cause) |
| IT-API-21 | Reveal through the CredentialStore (new) | T1 | E16 on `existing` and `managed`; CredentialStore reveal times out | 200 with value; 503 `secretStoreUnavailable` (no partial value, audit outcome `failed`) | E16; FR-046 |
| IT-API-22 | E37 Endpoint URLs of a Worker (*Revised 2026-12-10 r6*) | T1 | Helm internal + external bases set; external base unset; Worker `review` with Models `alpha`, `beta`, subscribed to `ep-bearer` (both sides), `ep-hook` (both sides), `ep-off` (disabled); status ConfigMap marks one inbound route rule not accepted | one entry per (Runtime Agent, subscribed Endpoint): `endpoint`, `type`, per enabled side `url`, served modes with the A2A 1.0 request form per mode (`SendMessage` + `configuration.returnImmediately`, `SendMessage`, `SendStreamingMessage`; `webhook`: async input only, no result retrieval), `routed`, readiness; `cardUrl` absent for every type while the card is not routed (D-Q-42); `ep-off` listed with the disabled marker and no URL; URLs equal C18 output (IT-EP-08); unset external → only internal URLs (UI-17 "not exposed"); `ETag` = Worker version | E37; FR-078, FR-175, FR-186; UC-18; `00` §18.4, §18.9; AC-ENDPOINT-08 (cause) |
| IT-API-23 | E38 platform harness read-only (*Revised 2026-12-10 r2–r5*) | T1 | GET `/api/v1/runtime/platform` as `bob` and `alice`; `PUT`/`POST`/`DELETE` on the same path; old path `/api/v1/runtime/profiles` | 200 with harness `name` (`adc-kagent`), `image`, and the default AgentTemplate summary (MCP tools, Skills, data-source count D) from `RuntimeAdapter.PlatformTemplate`; no override field; write verbs 405; old path 404 | E38; FR-077, FR-079; UI-7 |
| IT-API-24 | Withdrawn routes absent (*Revised 2026-12-10 r2–r5*) | T1 | requests to E20–E27, E31, E32 paths (`/api/v1/workers/{w}/invocations…`, `/webhooks/{c}/{id}`, `/api/v1/connectors…`, `/internal/a2a/push/{t}`) on the console listener; fetch `/api/openapi.json` | 404 for every path (no 405, no redirect); none of these paths, the `Invocation*` or `Connector*` schemas appear in OpenAPI; no invocation, A2A, receiver or catalog package linked into the console binary (`go list -deps` check) | `00` §13.6, §14.4; ADR-006; AC-INVOKE-12 (cause) |
| IT-API-25 | E2 config (*Revised 2026-12-10 r6*) | T1 | GET `/api/v1/config` with Helm internal/external base URLs (external unset in a variant), harness name, Grafana links; shipped defaults and variant K | body has `inbound.{internalBaseUrl, externalBaseUrl}` (null when unset), `harness.name`, trace link templates, `limits` (Prompt 65 536 B, rendered prompt 262 144 B, inbound payload 1 048 576 B), capabilities (`effortValues`, `providers`, `requestForms` with A2A 1.0 names), **`kindDefaults`** (one entry per kind: `permissions` and the other create-time defaults, equal to Helm `defaults.<kind>`; variant K reflected); no `webhookBaseUrl`, no `reasoningEnabled`, no harness profile list, no LLM-route or gateway-key field, no `subPaths`; no secret, no runtime kind name | E2; FR-078, FR-141, FR-145; `00` §18.6, §18.8 |
| IT-API-26 | Overwrite guard for existing entries (new) | T1 | E4 Credential `source: existing` with a value and without `overwriteExisting`; with `overwriteExisting: true`; E13 with `overwriteExisting` absent (update path) | create without flag → 409 `existingEntryOverwriteRequired` (04 §4.3.5), **no** commit and **no** `CredentialStore.Put`; with flag → `Put` + commit; E13 needs no flag (explicit value update) | E4, E13; D-Q-24; I-33 |
| IT-API-27 | Pinned version read-only (new) | T1 | E13/E15 on `pinned-token`; E16 | 409 `valueReadOnly`; reveal allowed | DM-INV-32 |
| IT-API-28 | Existing entries cannot be generated (new) | T1 | E14 generate on `anthropic-inference` (existing); on managed `webhook-shared-secret` | 422 (DM-INV-29); 200 with one-time value | E14; FR-043 |
| IT-API-29 | Credential source change (new) | T1 | E6 changes `source.type` `managed` → `existing` and back; changes `remoteRef.key` of an existing entry | allowed for admin only where `adminEdit` set (normal update rule); after `managed → existing` no deletion of the former managed provider entry until the Credential is deleted (CredentialStore not called on update); `remoteRef` change bumps nothing in the store | E6; 05 §3.1; DM-INV-24 |
| IT-API-30 | E39 create with `generateCredential` (new r2–r5; ← IT-API-15) | — | — | **Withdrawn (2026-12-10 r6: no inline Credential creation in the MVP, `00` §18.7, FR-047; 04 I-31 — E39/E42 `generateCredential`, its DTO and the two-file commit withdrawn; Credential generation is tested on the Credential: IT-API-28, IT-SW-09/23; absence of the field: IT-API-44)** | — |
| IT-API-31 | E39 validation (new r2–r5) | T1 | names `GitHub`, `git_hub`, `-gh`, 64 chars, existing name, `healthz`, `metrics`; `webhook`/`bearer-token` without Credential; `open` with Credential; unknown type; missing Credential; Credential of the wrong type; Credential already referenced by another Endpoint or used as a Model key; `external: true` with external base unset; `invocationMode` field | 422 with field codes (`DM-INV-33`, `CredentialTypeMismatch` DM-INV-34, `CredentialAlreadyUsedByEndpoint` DM-INV-35, `ExternalBaseUrlNotConfigured` DM-INV-37, reserved name DM-INV-39, unknown field DM-INV-36); 409 `alreadyExists` for the existing name; nothing committed; a 63-character name accepted | E39; FR-030, FR-171, FR-173; AC-ENDPOINT-04 (cause) |
| IT-API-32 | E39 defaults (new r2–r5; *Revised 2026-12-10 r6*) | T1 | create with flags and sides omitted under the shipped defaults and under variant K; `open` + `external: true` without and with `confirmExternalOpen` | shipped: `internal: true`, `external: false`, `adminEdit` set; variant K: `internal: true`, `external: true`, `adminEdit` unset — in both cases taken from `defaults.endpoint` and written **explicitly** into `spec.yaml` (accepted 2026-12-10 r6, A-11); `open` + external without confirmation → 422 `confirmationRequired` (A-11 (f)); with confirmation 201 + warning | E39; FR-145, FR-174; `00` §18.6; AC-ENDPOINT-29 (cause) |
| IT-API-33 | E40 list and E41 read (new r2–r5) | T1 | baseline Endpoints; status ConfigMaps with sides, subscribers and `proxyConfigHash` | E40: type, served modes, sides, enabled flag, subscriber count per Endpoint, sorted; E41: spec + `status.sides[]` (`baseUrl`, `ingressReady`, `dnsReady`), `subscribers[]`, `proxyConfigHash`, `ETag`; no secret value; 404 for unknown | E40, E41; UI-2, UI-22; AC-ENDPOINT-19 (cause) |
| IT-API-34 | E42 update, disable and re-enable (new r2–r5; *Revised 2026-12-10 r6*) | T1 | `alice` on `ep-bearer` (subscribed by `at-beta`): description; `internal: false, external: false`; back to `internal: true`; type `bearer-token` → `webhook` without and with a matching `credentialRef` | one commit each; disabled Endpoint keeps its subscriptions and URLs are reported disabled (E37/E44); type change without matching Credential → 422 (DM-INV-34); with it → 200. *(Update with `generateCredential: true`: Withdrawn (2026-12-10 r6: `00` §18.7; the field is rejected, IT-API-44).)* | E42; FR-174, FR-176; UC-20; AC-ENDPOINT-07 (cause) |
| IT-API-35 | E43 delete (new r2–r5) | T1 | delete `ep-bearer` (subscribers); unsubscribe all, delete again; delete a `webhook` Endpoint whose Credential is not referenced elsewhere | 409 `referenced` listing subscribing Workers with hint `disableInstead`; 202 + one commit removing only the Endpoint file; the Credential is **not** deleted (FR-183) | E43; FR-183; DM-INV-22; AC-ENDPOINT-23 (cause) |
| IT-API-36 | E44 Endpoint URLs (new r2–r5) | T1 | `ep-bearer` (both sides; subscribers `at-alpha`, `at-beta`, …); `ep-bearer-2` (internal only); `ep-off`; status marks one route not loaded by the proxy | one entry per subscribed Runtime Agent × enabled side with `url`, `routed` (from `ProxyConfigLoaded`/route status), readiness (`cardUrl` absent in the MVP, D-Q-42, *r6*); `ep-bearer-2` → internal URLs only; `ep-off` → empty list + disabled marker; URLs equal E37 for the same pair (IT-EP-08) | E44; FR-175; UI-22 |
| IT-API-37 | Worker `endpointRefs` (new r2–r5) | T1 | create/update Workers with `endpointRefs: [ep-bearer, ep-off]`; order change; duplicate; missing Endpoint; Endpoint being deleted (two concurrent requests) | stored order preserved; subscribing to a disabled Endpoint allowed (UC-21 2c); duplicate → 422; missing → 422 `referenceNotFound`; concurrent delete vs subscribe → exactly one succeeds (IT-OS-24) | E4, E6; FR-177; DM-INV-38; AS-11 |
| IT-API-38 | Credential referenced by an Endpoint (new r2–r5) | T1 | E8 delete `ep-bearer-token`; E6 bind `ep-bearer-token` into a Model; E16 reveal `ep-bearer-token` as `alice` | 409 `referenced` (referrer `endpoint/ep-bearer`); 422 `CredentialAlreadyUsedByEndpoint` (DM-INV-35); 200 with the value and audit `revealValue` | E8, E6, E16; DM-INV-35; FR-016 |
| IT-API-39 | Endpoint Credential rotation (new r2–r5) | T1 | E15 rotate `ep-hook-secret` with `overlapSeconds: 60`; E15 `ep-bearer-token` with and without overlap | one commit bumping `valueVersion`; response one-time value; overlap carried to the CredentialStore (`previous` kept for 60 s); without overlap → old token invalid after propagation (asserted end to end by IT-PROXY-41) | E15; FR-176; UC-14; Q-13 |
| IT-API-40 | Model validated against the models list (new r6) | T1 | fixture models list (08 §4.1); E4/E6 on `models` with: (`anthropic`, `stub-1`, `default`); (`openai`, `stub-o1`, `high`); (`openai`, `stub-o2`, `high`); (`anthropic`, `stub-1`, `low`); (`anthropic`, `unknown-model`, `default`); (`openai`, `stub-1`, `default`); effort omitted (create) | 201; 201; 422 `EffortNotAvailable` (`spec.effort`); 422 `EffortNotAvailable`; 422 `ModelNotAvailable` (`spec.modelId`); 422 `ModelNotAvailable`; 201 with `effort` = `ModelCatalog.DefaultEffort` written explicitly; nothing committed for 422s; same check on E6 (changing only the model of `oai-high` to `stub-o2` → 422 `EffortNotAvailable`) | E4, E6; DM-INV-41; FR-050, FR-054, FR-056; 04 §4.2.17; AC-MODEL (cause) |
| IT-API-41 | E45 available models (new r6) | T1 | GET `/api/v1/models/available` as `bob`, `alice`, unauthenticated; `POST`/`PUT` on the path | 200 for both roles with `AvailableModel[]` in Helm order (`provider`, `modelId`, `displayName`, `efforts` starting with `default`, `defaultEffort`) equal to `ModelCatalog.List` (IT-MCAT-01); 401 unauthenticated; write verbs 405; no side effects (no commit, no audit mutation event); OpenAPI-valid | E45; FR-056, UI-19; `00` §18.1; 04 §4.3.5 |
| IT-API-42 | Webhook payload limits and forwarded headers (new r6) | T1 | E39/E42 `webhook` Endpoint with `payload.maxBodyBytes` 1 048 576 / 1 048 577; `includeHeaders` with `Authorization`, `proxy-authorization`, `Cookie`, the Endpoint's own `signature.header` in another case, and `X-GitHub-Event` | 201 / 422 `PayloadLimitTooHigh` (DM-INV-40); 422 `AuthHeaderNotForwardable` for each authentication header (case-insensitive, DM-INV-42); `X-GitHub-Event` accepted; nothing committed for 422s | E39, E42; DM-INV-40, DM-INV-42; `00` §18.8; A-05 |
| IT-API-43 | Prompt text limit 64 KiB (new r6) | T1 | E4/E6 Prompt with text of 65 536 B and 65 537 B (multi-byte UTF-8 at the boundary); Worker inline chain item of 65 537 B; E9 preview of a chain whose rendered prompt is 262 145 B | 201 / 422 `PromptTooLarge` (`spec.text`); inline item 422 `PromptTooLarge` (`spec.chain[i].text`); preview 422 `RenderedPromptTooLarge`; limits counted in bytes and equal to E2 `limits` | E4, E6, E9; DM-INV-20; FR-060, FR-067; `00` §18.8 |
| IT-API-44 | `generateCredential` absent (new r6) | T1 | E39 and E42 bodies carrying `generateCredential: true`; OpenAPI document | 422 unknown field (strict decoding, IT-API-02), no commit, no `CredentialStore.Generate` or `Put` call; no `generateCredential` / `generatedCredential` in the OpenAPI schemas | E39, E42; `00` §18.7; FR-047; 04 I-31 |
| IT-API-45 | Other per-kind create defaults applied explicitly (new r6) | T1 | Helm `defaults` with `model.effort: high`, `credential.rotation.overlapSeconds: 300`, `gitrepository.cloneInstructions.directory`, `endpoint.webhook.signature.header: X-Sig`; create one object per kind with those fields omitted | each created `spec.yaml` contains the configured value explicitly (effort `high` only for `stub-o1`, `default` for models without it, IT-MCAT-03); a later Helm change of `defaults` does not change existing objects (no commit) | E4, E39; 05 §2.2.1; FR-145; D-Q-41 |

### 3.2 API ↔ GitOpsWriter ↔ git server — IT-GIT

Harness: T1 (`git-http`) for content assertions; T3 (Gitea + ArgoCD) where marked.

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-GIT-01 | One commit per change, path layout (*Revised 2026-12-10 r2–r5*) | T1 | create one object of each kind (seven kinds, incl. Endpoint) through the API | 7 commits; each touches exactly `console/<kind-plural>/<name>.yaml` (`console/endpoints/<name>.yaml` for Endpoints); each file is a ConfigMap envelope (IT-CODEC-01 golden shape: `metadata` name `<kind>.<name>`, labels, annotations, single `data.spec.yaml`) | FR-131; 05 §2.0, §8.1; AC-GITOPS-10 (cause) |
| IT-GIT-02 | Worker fan-out is one file (*Revised 2026-12-10*) | T1 | create Worker with 3 Models | one commit, one file; tree scan: every file under `console/` is `kind: ConfigMap` with label `console.adc.dev/managed: "true"`; no runtime kind and no `console.adc.dev/*` CRD kind anywhere | FR-071, FR-131; ADR-001; AC-NEUT-01 (component cause) |
| IT-GIT-03 | Multi-object mutation (*Revised 2026-12-10 r6*) | T1 | E11 bulk flag change touching several objects (if offered), otherwise a test-only multi-object mutation through `ObjectStore.Mutate` (two Prompts) | one commit with 2 files; subject lists both refs (05 §8.3). *(E39 Endpoint + generated Credential: Withdrawn (2026-12-10 r6: no inline Credential creation, `00` §18.7).)* | 05 §8.3; Mutate |
| IT-GIT-04 | Rotation commit (*Revised 2026-12-10*) | T1 | E15 rotate (managed and existing) | one commit (verb `rotate`, trailer `Console-Action: rotate`; E13/E14 → verb and trailer `write-value`; 05 §8.3, I-43); diff limited to `valueVersion` inside `spec.yaml` and `value-written-at|by` annotations + change-id | UC-14 step 2; E13–E16 |
| IT-GIT-05 | Flag commit | T1 | E11 | verb `set-flags`; body `flags: adminConnect false -> true`; `Console-Action: set-flags` (05 §8.3) | UC-11 step 3 |
| IT-GIT-06 | User identity trailer | T1 | same change by `bob` and `alice` | subject `… by sub-bob`; trailers `Console-Actor`, `Console-Role`, `Console-Change-Id` (= manifest annotation), `Console-Trace-Id` (= response `X-Trace-Id`); author/committer bot | FR-004, FR-131; NFR-050 |
| IT-GIT-07 | No secret material — full-history scan | T1 + T3 | run all IT-API, IT-PM, IT-ESO flows with canaries | canary scan of every blob in every commit and every commit message (raw, base64, base64url, hex, URL-encoded): zero matches | FR-041, FR-132; NFR-001 |
| IT-GIT-08 | Secret scan blocks commit (*Revised 2026-12-10 r6*) | T1 | test-only hook places the just-generated value of E14 (`generate` on the managed Credential `it-hook-secret`, `webhook-shared-secret`) into the Credential's `description` in the same mutation | 500 `secretLeakBlocked`; no commit; compensation deletes the generated value; alert metric +1. *(Endpoint secret generated by E39 `generateCredential`: Withdrawn (2026-12-10 r6: `00` §18.7).)* | FR-132; 04 §8.5 `ADCSecretScanBlocked` |
| IT-GIT-09 | Out-of-band commit, other object | T1 | foreign commit to `console/prompts/x.yaml`; API updates `console/workers/w.yaml` with fresh ETag | success after non-ff retry; history linear; foreign change preserved | §6.2; AC-GITOPS-06 (component cause) |
| IT-GIT-10 | Out-of-band commit, same object | T1 | foreign commit to `console/workers/w.yaml`; API update with old ETag | 409 `conflict`; foreign change preserved | FR-034 |
| IT-GIT-11 | Bootstrap empty repository | T1 | empty `gitops.path` | one commit `init console repository by <subject>` with `README.md` and `.gitkeep` per kind directory; second start makes no commit | UC-1 step 3; 05 §8.2 |
| IT-GIT-12 | Push hook | T1 | `POST /hooks/gitops` valid HMAC; invalid HMAC | 204 + immediate fetch (snapshot advanced); 401 and no fetch | E33; FR-135 |
| IT-GIT-13 | Shallow clone ancestry | T1 | 60 commits after the object's last change; ArgoCD revision is a descendant beyond depth 50 | lifecycle computation deepens/fetches as needed or treats revision as descendant via ArgoCD per-resource status; never reports `Committed` for an already-synced object | §6.1 rule 3; 04 C4 owned data |
| IT-GIT-14 | ArgoCD round trip (*Revised 2026-12-10*) | T3 | create Worker; observe ArgoCD | Application sync revision = commit; ConfigMap `adc-objects/worker.<w>` with matching change-id; status ConfigMap `adc-status/worker.<w>` with `observedChangeId` = change-id; status `Committed → Syncing → Synced` within `Tc_sync` (refresh annotation used) | FR-133, FR-134; ASM-02/03 |
| IT-GIT-15 | Branch protection compatibility | T3 | Gitea protects branch: only bot pushes, force-push disabled | console mutations succeed; console never force-pushes (server log) | D-Q-04; 05 L2 |
| IT-GIT-16 | No status or derived data in git (new) | T1 + T3 | after the full IT-API/IT-GIT/T3 run: scan every blob | no `status.yaml` key, no `status:` stanza, no runtime-agent endpoints, no gateway tokens or key names, no `object-uid`; only console envelopes and the bootstrap README/`.gitkeep` | DM-INV-31; 05 §2.4; FR-131; AC-GITOPS-12 (cause) |
| IT-GIT-17 | GitRepository manifests carry no access mode or branch convention (new r2–r5) | T1 | create GitRepositories via the API with bindings only; scan the committed files; push a foreign manifest with `accessMode: rw-branch` | committed spec contains URL, description, Credential bindings and flags only (no `accessMode`, no branch template); the foreign manifest → `InvalidSpec` (unknown field) in status, nothing rendered | `00` §14.3; 05 §3.5; FR-090 |

### 3.3 CredentialStore ↔ ESO materialisation — IT-ESO

*Revised 2026-12-10:* the component under test is the CredentialStore (04 C5); existing provider
entries are written via PushSecret and read via short-lived reveal ExternalSecrets.
Harness: T3 (real ESO with the chart's Kubernetes-backed ClusterSecretStore `adc-store` and the
`ext-fake` store — a second Kubernetes-backed store acting as an external provider that supports
PushSecret with per-property writes, I-41; ESO `refreshInterval` for fixtures `30s`). **ESO store
requirement** (also 08 §3.1): every store used for `existing` entries must support PushSecret with
per-property writes that leave other properties intact, a policy that never deletes pre-existing
entries, and single-property ExternalSecret reads; ESO's `fake` provider does not, hence `ext-fake`
is Kubernetes-backed (A7-2).

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-ESO-01 | Console-managed value reaches consumers (*Revised 2026-12-10 r2–r5*) | T3 | create `stub-inference` (managed, value canary) and Model `stub-a` containing it; a Worker using `stub-a` | provider entry written (PushSecret `Ready`); ExternalSecret `adc-cred-stub-inference` in **`adc-runtime`** `Ready=True` (ModelConfig `apiKeySecret`, direct inference, `00` §14.2); materialised Secret value hash equals canary hash (compared via hash only); Credential status `materializations[]` ready; condition `SecretResolved=True` | ApplyCredential; ADR-005; FR-041, FR-053 |
| IT-ESO-02 | PushSecret to the external store (*Revised 2026-12-10*) | T3 | `secrets.pushToRemote=true`; Put on a managed Credential | PushSecret `Ready`; `ext-fake` entry at `remoteRef.key` contains the value; `ValueMeta.StoreSynced=true` | Put; ADR-005 |
| IT-ESO-03 | Existing entry read, written and refreshed (*Revised 2026-12-10*) | T3 | `anthropic-inference`-like Credential `source.type: existing` on `ext-fake`; E16 reveal; E13 write; E17 refresh | reveal returns the seeded value and leaves no `adc-reveal-*` objects; write updates only the named property in `ext-fake` (other properties of the entry unchanged, IT-ESO-13); consumers updated within `Tc_rotate`; E17 bumps `force-sync` and the refresh is observed | UC-14; `00` §13.8; E13, E16, E17; SP-24; AC-CRED-17/18 (cause) |
| IT-ESO-04 | Unresolvable reference | T3 | existing Credential with missing `remoteRef.key` | `SecretResolved=False, RemoteKeyNotFound`; lifecycle `Error` with sanitised ESO message; dependants `ReferencesResolved=False, ReferenceNotReady` | UC-2 5b; 06 §8; AC-CRED-05 (component cause) |
| IT-ESO-05 | Rotation propagation | T3 | E15 rotate `echo-a-token` | commit bumps `valueVersion`; after sync every ExternalSecret of it has `force-sync: "<n>"`; materialised Secrets in `adc-egress` updated within `Tc_rotate`; status `observedValueVersion = n` | RefreshCredential; UC-14; ASM-05 |
| IT-ESO-06 | Endpoint Credential overlap window (*Revised 2026-12-10 r2–r5*) | T3 | rotate `ep-hook-secret` and `ep-bearer-token` with `overlapSeconds: 60` | `adc-system` Secrets `adc-cred-ep-hook-secret`, `adc-cred-ep-bearer-token` (labelled for the proxy) have `value` and `previous`; proxy accepts both (IT-PROXY-10, IT-PROXY-41); `previous` removed after expiry + refresh | Q-13; 06 §3.1, §6.5 |
| IT-ESO-07 | basic encoding via ESO template | T3 | GitRepository with token Credential (`basicUsername: x-access-token`) and a basic-auth Credential | materialised keys `basic.x-access-token` = b64(`x-access-token:value`) and `basic` = b64(`user:password`) | 06 §3.1; DM-INV-14 |
| IT-ESO-08 | Delete Credential (*Revised 2026-12-10*) | T3 | delete unreferenced `managed` Credential | after sync: push Secret, PushSecret, consumer ExternalSecrets/Secrets gone; provider entry deleted (ASM-04) | FR-045; DM-INV-24 |
| IT-ESO-09 | Orphan sweep (*Revised 2026-12-10*) | T2 | push Secret/PushSecret `adc-push-<cred>` without Credential older than grace (fake clock, grace 10 min); younger orphan | old deleted; younger kept; for an orphaned `existing` PushSecret the provider entry is not deleted | §6.3; DM-INV-24 |
| IT-ESO-10 | Least privilege (*Revised 2026-12-10 r2–r5*) | T2 | SubjectAccessReview for `adc-console`, `adc-controller`, `adc-inbound-proxy` SAs against Helm-rendered RBAC | `adc-console`: Secrets, PushSecrets and `adc-reveal-*` ExternalSecrets only in `adc-secrets`, ConfigMaps read in `adc-objects`/`adc-status`; proxy: get/list/watch only label-selected Endpoint Credential Secrets (`webhook-shared-secret`, `bearer-token`), the identity signing key and ConfigMap `adc-inbound-routes` in `adc-system` — nothing in `adc-runtime`/`adc-egress`; controller: as 04 §7.5 (incl. `HTTPRoute` in `adc-system`, `ExternalSecret` for Endpoint Credentials, ModelConfig Secrets in `adc-runtime`) | NFR-006; §7.5 |
| IT-ESO-11 | Existing entries are never deleted (new) | T3 | delete `existing` Credential (unreferenced); delete a Connection whose existing webhook secret is no longer used | console objects (PushSecret, reveal leftovers, consumer ExternalSecrets) removed; `ext-fake` entry still present with unchanged value | DM-INV-24; V-23; AC-CRED-19 (cause) |
| IT-ESO-12 | Reveal end to end (new) | T3 | E16 on managed and existing Credentials; 10 parallel reveals | values equal seeded canaries (hash compare); exactly one reveal ExternalSecret at a time per Credential; none left after 6 min; reveal p95 < 5 s | E16; FR-046; SP-24 |
| IT-ESO-13 | Partial write preserves other properties (new) | T3 | `ext-fake` entry with properties `api_key`, `org`; Credential maps only `value → api_key`; E13 | `api_key` changed; `org` unchanged | 05 §3.1 `remoteRef.properties`; V-23 |
| IT-ESO-14 | Per-Model gateway key materialisation | — | — | **Withdrawn (2026-12-10 r2–r5: per-Model LLM routes and gateway keys withdrawn — ModelConfig references the provider key directly, `00` §14.2; re-homed to IT-ESO-01 and IT-RAG-02)** | — |
| IT-ESO-15 | Endpoint Credentials reach only the proxy (new r2–r5; *Revised 2026-12-10 r6*) | T3 | create `ep-hook` and `ep-bearer` referencing the pre-created Credentials `ep-hook-secret` / `ep-bearer-token` (values generated on the Credential form, no inline creation); subscribe `at-hook`; scan namespaces | ExternalSecrets `adc-cred-ep-hook-secret`, `adc-cred-ep-bearer-token` in `adc-system` `Ready`; no copy in `adc-runtime` or `adc-egress`; proxy loads them (P5 `/status` lists both Endpoints with their hashes); Endpoint condition `ProxyConfigLoaded=True` | ApplyEndpoint; 06 §3.1, §6.5; FR-173; AC-ENDPOINT-24 (cause) |

### 3.4 Runtime Adapter ↔ kagent / agentgateway / ESO CRDs (golden) — IT-RAG

**Conventions.** Input: console manifests (ConfigMap envelopes) in
`test/fixtures/golden/<case>/input/*.yaml` plus Helm values
`test/fixtures/helm/values-golden.yaml` (*Revised 2026-12-10 r2–r5:* variants
`values-golden-internal-noingress.yaml` (internal side without `ingress.create`),
`values-golden-no-external.yaml` (external base unset), `values-golden-dns-none.yaml` (no `dns`
on either side) and `values-golden-basepath.yaml` (bases `https://agents.int.adc.test/int`,
`https://agents.adc.test/ext/v1`); the variants `values-golden-reasoning-off.yaml` and
`values-golden-claude.yaml` are **Withdrawn (2026-12-10 r2–r5: reasoning flag and harness
profiles withdrawn)**; *new r6:* `values-golden-proxy-2inst.yaml` (two proxy instances
`adc-inbound-internal` / `adc-inbound-external`) and the models list of 08 §4.1 in every values
file (`anthropic stub-1`, `openai stub-o1` with effort choices, `openai stub-o2`)). The test runs C6 + C7 against T2 envtest and dumps every object
labelled `app.kubernetes.io/managed-by=adc-runtime-adapter` plus the status ConfigMaps in
`adc-status` to canonical YAML; compared to
`test/fixtures/golden/<case>/expected/<namespace>/<kind>-<name>.yaml`. Normalisation: generated
tokens/keys → `<redacted:token>`, change-id/timestamps/UIDs/table hash → placeholders. Expected
files follow **06 §1–§9** (field-level mapping authority per 04 §3.7); where 04 and 06 disagree
the golden follows 06 and the disagreement is listed in §8. Every expected file is additionally
applied to a T3 cluster in IT-RAG-27/28 so goldens cannot encode objects the real controllers
reject.

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-RAG-01 | Model basic and endpoint override (*Revised 2026-12-10 r6*) | T2 | G-MODEL-BASIC; G-MODEL-ENDPOINT (custom base URL, test CA) | `ModelConfig adc-model-stub-a` in `adc-runtime` (provider Anthropic, `model`, `anthropic.maxTokens`, `apiKeySecret: adc-cred-stub-inference`, key `value`, `stream: true`); no `anthropic.baseUrl` for the default endpoint, `anthropic.baseUrl` = Model endpoint for G-MODEL-ENDPOINT (provider origin directly, `00` §14.2); ExternalSecret `adc-cred-stub-inference` in `adc-runtime`; **no** agentgateway object of any kind references a Model or its endpoint (inference is never routed through agentgateway, `00` §18.2) | ApplyModel; 06 §3.2; FR-053; `00` §18.2 |
| IT-RAG-02 | Effort `default` sends nothing — Anthropic (*Revised 2026-12-10 r6*; was "Reasoning with the platform flag off") | T2 | G-MODEL-EFFORT-DEFAULT (`anthropic stub-1`, `effort: default`) | the ModelConfig has **no** thinking, effort, `output_config` or reasoning-related field and no transformation object exists anywhere; Model `SettingsApplied=True`, empty `unappliedSettings`. OpenAI counterpart: IT-RAG-50. *(Flag-off case, `ReasoningDisabledByPlatform`: Withdrawn (2026-12-10 r2–r5: Helm reasoning flag withdrawn, `00` §15.4; GAP-01).)* | ApplyModel; FR-054; GAP-01; `00` §18.1 |
| IT-RAG-03 | Claude-family harness variant | — | — | **Withdrawn (2026-12-10 r2–r5: single kagent harness, no Claude profile, `00` §14.5; GAP-02 withdrawn)** | — |
| IT-RAG-04 | Prompt library ConfigMap | T2 | G-PROMPT (text incl. `p-template-literal`) | `adc-prompt-<p>` labelled `kagent.dev/prompt-library: "true"`, text verbatim (trailing newlines trimmed); generated only when referenced by a Worker with ≥ 1 Runtime Agent | 06 §3.3; ADR-007 |
| IT-RAG-05 | Chain mapping and default template merge (*Revised 2026-12-10 r2–r5*) | T2 | G-WORKER-CHAIN: `[p-base, inline "INLINE-1", p-style, p-base]`; the default template `adc-default-kagent` contributes 1 data source | merged AgentTemplate `dataSources` = default-template data sources first, then distinct Prompts in first-use order, then `adc-worker-<w>`; `systemPrompt` = include lines only (regex check), blank-line separated, `p-base` included twice; inline text only in `adc-worker-<w>` key `inline-2` | 06 §3.6.1, §5.1; FR-062/063 |
| IT-RAG-06 | Fan-out two Models (*Revised 2026-12-10 r2–r5*) | T2 | G-WORKER-FANOUT (subscribed to `ep-bearer`) | per Runtime Agent: Agent (`harnessRef: adc-kagent`), merged AgentTemplate, EgressPolicy `<a>-egress`, ExternalSecret `<a>-gw-token`, inbound `HTTPRoute <a>-inbound` in `adc-system` with rule `ep-ep-bearer`; key `<a>` in `adc-gwkeys-<c>` for each attached Connection | FR-071; 06 §1.2, §2.4, §6.3 |
| IT-RAG-07 | No outbound Connections | T2 | G-WORKER-NO-EGRESS | no EgressPolicy and no `egressPolicyRefs` (06 §3.6) | 06 §3.6; GAP-17 |
| IT-RAG-08 | Zero Models (*Revised 2026-12-10 r2–r5*) | T2 | G-WORKER-ZERO-MODELS (subscribed to `ep-bearer`) | no runtime objects, no inbound route and no routing-table route for the Worker (`ep-bearer`'s Endpoint entry unaffected); Worker status condition `RuntimeAgentsReady=False, NoModels`; phase `Synced` | FR-073; 05 §3.6; DM-INV-38 |
| IT-RAG-09 | Single-origin Connection | T2 | G-CONN-ECHO-A-ITEMS | `AgentgatewayBackend echo-a-items-main` (static host/port 443, TLS + caBundle); `HTTPRoute echo-a-items-main` (one `matches[]` per method, `PathPrefix /c/echo-a-items/main/items`, `URLRewrite` hostname + `ReplacePrefixMatch`, `RequestHeaderModifier remove X-ADC-Gateway-Token`); access policy `…-access` with `apiKeyAuthentication`; credential policy per rule with `sectionName` | 06 §3.4; FR-090/092/094 |
| IT-RAG-10 | Multi-origin Connection | T2 | G-CONN-OBSERVABILITY (Loki/Tempo/Thanos/Alertmanager) | one Backend/HTTPRoute/access policy per origin; distinct path prefixes | Q-22; 06 §2.3 |
| IT-RAG-11 | Same origin, different Credentials | T2 | G-CONN-SAME-ORIGIN (`echo-a-items`, `echo-a-admin`) | separate routes/policies; each credential policy references its own `adc-cred-*` | inputs §1; FR-093 |
| IT-RAG-12 | GitRepository with bindings (*Revised 2026-12-10 r2–r5*; was "GitRepository rw-branch") | T2 | G-GITREPO (bindings for `git` and `api` origins; the Credential's token permissions decide what is possible) | effective rules for the `git` origin (info-refs, upload-pack, receive-pack) and the `api` origin, identical in shape to a Connection; git rules `Basic` (`basic.x-access-token`); `adc-worker-<w>` key `git.<c>` with clone instructions through the gateway (one per GitRepository, not per Runtime Agent); no branch convention text, no access-mode-dependent rule set, no branch-restriction policy objects. *(Access modes `rw-branch`/`ro-git`/`ro-api` and the `kagent/<w>/<m>/` branch convention: Withdrawn (2026-12-10 r2: `00` §14.3).)* | FR-110…FR-113; 06 §3.5, §5.2 |
| IT-RAG-13 | GitRepository ro-api | — | — | **Withdrawn (2026-12-10 r2–r5: GitRepository access modes withdrawn, `00` §14.3; bindings decide the rules — re-homed to IT-RAG-12)** | — |
| IT-RAG-14 | Inbound-only Connection | — | — | **Withdrawn (2026-12-10 r2–r5: Connections have no inbound role; webhook Credentials belong to Endpoints — re-homed to IT-RAG-41 and IT-RAG-33)** | — |
| IT-RAG-15 | Worked example parity (*Revised 2026-12-10 r6*) | T2 | G-WORKED-EXAMPLE (06 §9 inputs: Endpoints `github` (webhook, external) and `api` (bearer-token, both sides)) | object set and counts equal 06 §9.4: `adc-runtime` 2 Agents, 2 AgentTemplates (+1 Helm default), 2 EgressPolicies, 2 ModelConfigs, 3 ConfigMaps, 3 ExternalSecrets; `adc-egress` 2 Backends, 2 HTTPRoutes (4 rules), 6 Policies, 3 ExternalSecrets; `adc-system` 3 ingress HTTPRoutes (`adc-ep-github-external`, `adc-ep-api-internal`, `adc-ep-api-external`), 2 inbound HTTPRoutes (4 rules) with 2 rewrite policies and 2 webhook policies (*r6*), 1 routing-table ConfigMap (2 Endpoint entries, 4 routes), 2 ExternalSecrets; DNS 2 hostnames (annotations only); `adc-status` 13 ConfigMaps; git 13 ConfigMaps; no agentgateway object for inference | 06 §9 |
| IT-RAG-16 | Status back-mapping table (*Revised 2026-12-10 r2–r5*) | T2 | write fixture statuses `test/fixtures/runtime-status/*.yaml` onto generated objects: Agent `Accepted=False`, `ResolvedRefs=False`, `EgressPoliciesApplied=False` (each kagent reason), `Compatible=False`, `Ready` True/False, revision lag, warnings, `observedGeneration` lag; ModelConfig conditions and `secretHash`; egress, inbound and ingress (`adc-ep-*`) HTTPRoute parent conditions; ExternalSecret `Ready=False`; PushSecret `Ready=False`; `fake-dns-check` states; `fake-proxy-status` hashes | status ConfigMap conditions/reasons, Worker `runtimeAgents[]` (incl. per-Endpoint `routed`) and Endpoint `status.sides[]`, `IngressReady`, `DNSReady`, `ProxyConfigLoaded`, `subscribers[]` exactly per 06 §8; messages sanitised (no Secret data) | 06 §8; FR-075, FR-134, FR-181 |
| IT-RAG-17 | Aggregation | T2 | 2 agents: both Ready / one Ready / none | Worker `Ready` / `Degraded` (`SomeRuntimeAgentsNotReady`) / `Error` (`NoRuntimeAgentsReady`) | FR-075; 05 §3.6 |
| IT-RAG-18 | GC on delete (*Revised 2026-12-10 r2–r5*) | T2 | delete object ConfigMap `worker.<w>` (finalizer `console.adc.dev/runtime-cleanup`); same for `endpoint.<e>` | Worker: all objects with `owner-kind=Worker, owner-name=<w>` in `adc-runtime`/`adc-egress`/`adc-system` deleted (incl. inbound routes), gateway-key entries removed, routing table regenerated without its routes, status ConfigMap deleted, then finalizer removed; Endpoint: ingress routes per side deleted, table entry removed; same for Model (ModelConfig), Prompt, Connection, Credential owners | FR-076, FR-183; 06 §1.4 |
| IT-RAG-19 | GC on Model removal (*Revised 2026-12-10 r2–r5*) | T2 | remove one Model from Worker | only that agent's Agent, AgentTemplate, EgressPolicy, token ExternalSecret, inbound HTTPRoute/limits policy, routing-table routes and `adc-gwkeys-*` key removed; the ModelConfig is kept while another Runtime Agent uses the Model | FR-074; 06 §1.4 step 2 |
| IT-RAG-20 | Orphan sweep | T2 | create labelled object with non-existent owner; controller restart between steps | deleted after grace (10 min, fake clock) | §6.3; 06 §1.4 step 3 |
| IT-RAG-21 | Harness immutability → recreate | — | — | **Withdrawn (2026-12-10 r2–r5: no per-Worker harness, `harnessRef` never changes; GAP-05 withdrawn — re-homed to IT-RA-27 (image change without recreation))** | — |
| IT-RAG-22 | Drift repair (*Revised 2026-12-10 r2–r5*) | T2 | edit generated egress HTTPRoute path; edit `adc-ep-<e>-<side>` hostname; delete ConfigMap `adc-worker-<w>`; edit `adc-inbound-routes`; add a foreign label | restored by next reconcile (≤ resync); foreign labels on generated objects left alone unless in the adapter's field set | §6.3 |
| IT-RAG-23 | No-op reconcile (*Revised 2026-12-10*) | T2 | reconcile unchanged world 10× | zero writes (runtime objects, routing table, status ConfigMaps); `runtimeSpecHash` unchanged; flag-only console change causes no runtime write | 05 §2.2 point 3, §2.4 |
| IT-RAG-24 | Ownership metadata (*Revised 2026-12-10*) | T2 | all goldens | every generated object has the 06 §1.3 labels/annotations incl. `console.adc.dev/owner-spec-hash`; none has ArgoCD tracking labels | 06 §1.3 |
| IT-RAG-25 | Last-known-good on invalid input (*Revised 2026-12-10 r2–r5*) | T2 | out-of-band Worker change that violates DM-INV-18 (or references a missing Prompt or Endpoint, or an envelope with an unknown `schema-version`); out-of-band Endpoint change violating DM-INV-33 | runtime objects, ingress and inbound routes and table entries unchanged; `Valid=False` / `ReferencesResolved=False`; no deletes | 05 §9 step 4; 04 C6 failure modes |
| IT-RAG-26 | Prompt change propagation | T2 | edit Prompt text | only `adc-prompt-<p>` ConfigMap changes; whether an Agent revision bump is also written follows SP-18 outcome (golden parameterised) | FR-066; SP-18 |
| IT-RAG-27 | Goldens accepted by real kagent (*Revised 2026-12-10 r2–r5*) | T3 | apply each kagent golden (ModelConfig `anthropic.baseUrl` → `stub-llm` directly) via the adapter | every Agent `Accepted=True`, `ResolvedRefs=True`, `EgressPoliciesApplied=True`, `Ready=True` within `Tc_ready`; ModelConfig `Accepted`; merged AgentTemplate accepted with default-template MCP/Skills refs; Harness `adc-kagent` with the project image accepted | goldens validity; R-05 |
| IT-RAG-28 | Goldens accepted by real agentgateway and ingress (*Revised 2026-12-10 r6*) | T3 | apply agentgateway goldens (egress on `adc-egress`, inbound routes and the generated `<a>-inbound-rewrite` / `<a>-ep-<e>-webhook` policies on `adc-ingress`) and ingress goldens (`adc-ep-*` on `adc-internal`/`adc-edge`) | every HTTPRoute parent `Accepted=True`, `ResolvedRefs=True`; AgentgatewayPolicies (incl. rewrite and webhook policies) `Accepted`; gateway config dump contains the routes and the transformations; the side Gateways route `<basePath>/<e>` to the serving proxy instance | goldens validity; V-26, V-30, V-32 |
| IT-RAG-29 | Runtime-neutral console status (*Revised 2026-12-10 r2–r5*) | T2 | all goldens | status ConfigMaps (`status.yaml`, incl. Endpoint status) contain no runtime kind names/API groups (string scan for `kagent`, `agentgateway`, `api.kagent.dev`, `ModelConfig`, `HTTPRoute`) except sanitised runtime messages in `message` fields | NFR-010; AC-NEUT-02 (cause) |
| IT-RAG-30 | Per-Model LLM route golden | — | — | **Withdrawn (2026-12-10 r2–r5: per-Model LLM route withdrawn, inference goes from kagent to the provider directly, `00` §14.2; reasoning effort only `default` (nothing sent), `00` §15.4 — re-homed to IT-RAG-01/02)** | — |
| IT-RAG-31 | LLM endpoint override | — | — | **Withdrawn (2026-12-10 r2–r5: no LLM route; Model endpoint maps to `anthropic.baseUrl` — re-homed to IT-RAG-01 (G-MODEL-ENDPOINT))** | — |
| IT-RAG-32 | Inbound A2A route golden (*Revised 2026-12-10 r6*) | T2 | G-ENDPOINT (`at-alpha` 2 Models subscribed to `ep-bearer`, `ep-off`; `at-beta` to `ep-open`, `ep-bearer`; `at-hook` to `ep-hook`); variant `values-golden-basepath` | per Runtime Agent `HTTPRoute <a>-inbound` in `adc-system`: parentRef `adc-ingress`; one rule `ep-<e>` per subscribed enabled Endpoint, match `PathPrefix /<e>/<a>` with `method: POST` for `open`/`bearer-token` rules and **no** method match for `webhook` rules (06 I-06-29), filter `URLRewrite ReplaceFullPath /agents/adc-runtime/<a>` (drops `<rest>`), backendRef `AgentgatewayBackend adc-kagent-a2a`; plus the policies of IT-RAG-47/48; no rule for `ep-off`; identical in the base-path variant (the proxy strips the base path); `AgentgatewayPolicy <a>-inbound-limits` per V-22. *(`ReplacePrefixMatch` keeping the remainder: Withdrawn (2026-12-10 r6: `00` §18.3, GAP-34 resolved).)* | 06 §6.3; FR-178, FR-187; GAP-30; AC-ENDPOINT-08/09 (cause) |
| IT-RAG-33 | Routing table golden (*Revised 2026-12-10 r6*) | T2 | G-ENDPOINT; variants `values-golden-basepath`, `values-golden-no-external`, `values-golden-proxy-2inst` | ConfigMap `adc-system/adc-inbound-routes` key `routes.yaml` equals golden (shared with IT-RT-01/12): 06 §6.5 format (`version: 1`, `hash`, `sides.<side>.{basePath, port, instance}`, `upstream`, `maxBodyBytes: 1048576`, `identity`, `endpoints[]` without `modes`, webhook entries with `signature`, `maxBodyBytes`, `forwardHeaders` only, `routes[]`); base-path variant changes only `sides.*.basePath`; no-external variant has no `sides.external` and Endpoint `sides` without `external`; two-instance variant changes only `sides.<side>.{instance, port}` | 04 §4.2.14; 06 §6.5; FR-178, FR-181, FR-188 |
| IT-RAG-34 | Default template merge golden (new) | T2 | G-TEMPLATE-MERGE: Helm default template with `modelConfig`, `description`, `systemPrompt`, `dataSources`, MCP `tools`, `skills`, plugins, `outputSchema`, an unknown field | merged template: console-owned `modelConfig`, `description`, `systemPrompt` (default's values ignored, warning `DefaultTemplateFieldIgnored` per field in status); `dataSources` = default first then console; `tools`, `skills`, plugins, `outputSchema`, unknown field copied verbatim | 06 §3.6.1; FR-079; AC-WORKER-17 (cause) |
| IT-RAG-35 | Default template change propagates (*Revised 2026-12-10 r2–r5*) | T2 | admin edits the Helm default template `adc-default-kagent` (add one MCP tool) | every Worker re-merged within one reconcile; Agents not recreated | 06 §3.6.1; IT-RA-14; AC-WORKER-19 (cause) |
| IT-RAG-36 | Missing default template or Harness (*Revised 2026-12-10 r2–r5*) | T2 | `runtime.kagent.defaultTemplate` names an absent AgentTemplate; Harness `adc-kagent` deleted | Workers: `RuntimeReconciled=False, RuntimeRefsUnresolved`; last-known-good runtime objects kept; recovery when the object reappears | 04 §3.7 failure modes; 06 §3.6.1 |
| IT-RAG-37 | Per-Model gateway key lifecycle | — | — | **Withdrawn (2026-12-10 r2–r5: per-Model gateway keys withdrawn with the LLM route, `00` §14.2)** | — |
| IT-RAG-38 | Single harness render (*Revised 2026-12-10 r2–r5*; was "Harness image / profile override render") | T2 | any Worker; Helm `runtime.kagent.harness.{name: adc-kagent, image}` | Agent `harnessRef` = `adc-kagent` for every Worker; Harness object rendered by Helm with the digest-pinned image; merged template from `adc-default-kagent`; `MaxDistinctPromptRefs` = 18 − D of that template | FR-077; DM-INV-21; 06 §5.2.1 |
| IT-RAG-39 | Ingress route per Endpoint side golden (new r2–r5; *Revised 2026-12-10 r6*) | T2 | G-ENDPOINT-SIDES: `ep-bearer` (both), `ep-bearer-2` (internal), `ep-hook` (both), `ep-off` (none); variants default and `values-golden-basepath` | `HTTPRoute adc-ep-<e>-<side>` in `adc-system` per enabled side: parentRef `inbound.<side>.ingress.gateway`, `hostnames: [<side hostname>]`, match `PathPrefix <basePath>/<e>`, backendRef = Service of the proxy instance serving the side (default `adc-inbound`, port 8080 internal / 8081 external; two-instance variant: IT-RAG-52), no filters; none for `ep-off` or for `ep-bearer-2`'s external side; base-path variant: `/int/<e>`, `/ext/v1/<e>` (equal to C18 `BasePath`, IT-EP-06) | ApplyEndpoint; 06 §6.2; FR-176; AC-ENDPOINT-06 (cause) |
| IT-RAG-40 | Side without chart-managed ingress (new r2–r5) | T2 | `values-golden-internal-noingress` | no `adc-ep-*-internal` routes; `status.sides[internal].ingressRoute` absent; the side does not count towards `IngressReady`; with no other enabled side having a generated route: `IngressReady=Unknown, ExternallyManaged` (proposed, 06 §8; I-55); the platform routes the base URL to `adc-inbound:8080`; URLs still reported | 06 §6.2; 04 §9.1 `inbound.<side>.ingress.create`; FR-176 |
| IT-RAG-41 | Endpoint Credential ExternalSecret (new r2–r5; ← IT-RAG-14) | T2 | G-ENDPOINT (`ep-hook`, `ep-bearer`, `ep-open`) | ExternalSecret `adc-cred-ep-hook-secret` / `adc-cred-ep-bearer-token` in `adc-system`, target label selecting it for the proxy, keys `value` + `previous`; none for `ep-open`; none in `adc-runtime`/`adc-egress` | ApplyCredential; 06 §3.1, §6.5; FR-173 |
| IT-RAG-42 | DNS hostnames and annotations (new r2–r5) | T2 | G-ENDPOINT-SIDES with `values-golden.yaml` (`dns.provider: external-dns`) and `values-golden-dns-none.yaml` | with `dns`: each ingress route carries the side hostname and the external-dns annotations decided by SP-29 (e.g. target / TTL), one hostname per side shared by all Endpoints (2 records in total regardless of Endpoint count); without `dns`: no annotations, `DNSReady=True, NotManaged` | 06 §6.2; GAP-33; V-26; D-Q-34 |
| IT-RAG-43 | Disabled Endpoint (new r2–r5) | T2 | G-ENDPOINT-OFF: `ep-off` subscribed by `at-alpha`; then enable it (internal), then disable again | disabled: no ingress route, no table entry, no `ep-ep-off` inbound rule, Endpoint `Enabled=False, Disabled`, `IngressReady=Unknown, NotApplicable`, lifecycle stays `Ready` (06 §8, DM-Q-19); subscription kept in the Worker; enable → route, table entry and rules appear; disable → removed again; Credential ExternalSecret of a disabled `bearer-token` Endpoint: kept (proposed, I-52; golden parameterised) | 06 §6.2, §6.5; FR-174; UC-20; AC-ENDPOINT-07 (cause) |
| IT-RAG-44 | Side flag toggles (new r2–r5) | T2 | `ep-bearer` both sides → internal only → external only → both | only the affected side's ingress route is created/deleted each step; table `endpoints[].sides` updated; routes and inbound rules unchanged (side-independent) | 06 §6.2, §6.5; FR-174 |
| IT-RAG-45 | Subscription changes (new r2–r5) | T2 | subscribe `at-beta` to `ep-hook`; unsubscribe `at-alpha` from `ep-bearer`; add a Model to `at-beta` | each step: exactly the affected `ep-<e>` rules and table routes added/removed; other Workers' objects byte-identical | 06 §6.3; FR-177, FR-178 |
| IT-RAG-46 | No fan-out (property, new r2–r5) | T2 | `rapid` over random Endpoints/Workers/Models/subscriptions (100 cases, envtest) | the set of (Endpoint, Runtime Agent) pairs in table routes = set in inbound rules = subscriptions × Runtime Agents of enabled Endpoints; every path `/<e>/<a>` maps to exactly one Runtime Agent | DM-INV-38; `00` §15.1; AC-ENDPOINT-09 (cause) |
| IT-RAG-47 | Inbound rewrite policy golden (new r6) | T2 | G-ENDPOINT (all Runtime Agents with subscriptions) | per Runtime Agent `AgentgatewayPolicy <a>-inbound-rewrite` in `adc-system` = G-INB-REWRITE shape (IT-IPG-01): one `targetRefs` entry per rule of `<a>-inbound`, `:path` set to the CEL literal of `/agents/adc-runtime/<a>`; removed with the last rule (no subscriptions → no route, no policy); owner labels as the route | ApplyWorker; 04 §4.2.16; 06 §6.3; V-30 |
| IT-RAG-48 | Webhook policy golden (new r6) | T2 | G-ENDPOINT (`at-hook` subscribed to `ep-hook` with `payload {preamble, includeHeaders}`); then change `ep-hook`'s preamble; then change its type to `bearer-token` | `AgentgatewayPolicy at-hook-stub-a-ep-ep-hook-webhook` = G-INB-WEBHOOK (IT-IPG-02: 405 for non-POST, 400 for JSON-RPC bodies, conversion to A2A 1.0 `SendMessage` with `returnImmediately`, `202 {taskId}` response shaping); preamble change rewrites only this policy; type change deletes it and adds `method: POST` to the rule; no webhook policy for `open`/`bearer-token` rules; in a D-Q-39 fallback install (Conditional) no webhook policy is generated at all | ApplyWorker; 04 §4.2.16; 06 §6.4; GAP-38, V-32 |
| IT-RAG-49 | OpenAI effort golden (new r6) | T2 | G-MODEL-OPENAI-EFFORT: Model `oai-high` (`openai stub-o1`, `effort: high`, token limit 1024, endpoint `https://stub-llm.test/openai`); variants `none`, `minimal`, `xhigh` | `ModelConfig adc-model-oai-high`: `provider: OpenAI`, `model: stub-o1`, `openAI.baseUrl` = Model endpoint, `openAI.maxCompletionTokens: 1024`, **`openAI.reasoningEffort: high`** (variant value copied verbatim); `SettingsApplied=True` | ApplyModel; 06 §3.2; FR-054, FR-056; `00` §18.1; V-31 |
| IT-RAG-50 | OpenAI effort `default` omits the field (new r6) | T2 | G-MODEL-OPENAI-DEFAULT: `oai-default` (`openai stub-o1`, `effort: default`) and `oai-plain` (`openai stub-o2`, `effort: default`) | both ModelConfigs have **no** `openAI.reasoningEffort` field (omitted, not empty), otherwise identical in shape to IT-RAG-49 | ApplyModel; 06 §3.2; `00` §18.1; V-31 |
| IT-RAG-51 | OpenAI effort reaches the model endpoint (new r6) | T3 | Workers using `oai-high` and `oai-default`; `stub-llm` in OpenAI mode records each inference request (`#script:answer ok`) | requests of the `oai-high` Runtime Agent carry `reasoning_effort: "high"` (Chat Completions) or `reasoning.effort: "high"` (Responses; client recorded by SP-37); requests of `oai-default` carry neither; `max_completion_tokens` = 1024; requests come from the Runtime Agent pod directly (not through agentgateway) | 06 §3.2; V-31 (SP-37); `00` §18.1, §18.2; AC-MODEL (cause) |
| IT-RAG-52 | Ingress routes follow the serving proxy instance (new r6) | T2 | G-ENDPOINT-SIDES with `values-golden-proxy-2inst` | `adc-ep-<e>-internal` → Service `adc-inbound-internal` port 8080; `adc-ep-<e>-external` → Service `adc-inbound-external` port 8081; routing table `sides.internal.instance: adc-inbound-internal`, `sides.external.instance: adc-inbound-external`; all other generated objects byte-identical to the one-instance goldens | EndpointSync; 04 §3.7 (r6); 06 §6.1, §6.2; FR-188 |

### 3.5 Console controller core (C6) — IT-CTRL

Harness: T2 envtest with `configmap` backend, `adc-objects`/`adc-status`, Helm-rendered VAP; T3
where marked.

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-CTRL-01 | Re-enqueue on dependency change (*Revised 2026-12-10 r2–r5*) | T2 | change Prompt, Model, Connection, GitRepository, Credential, Endpoint used by Workers W1, W2 | both Workers reconciled (field-index lookups, incl. `endpointRefs`), unrelated Workers not; Endpoint change also re-enqueues the Endpoint and the routing table | FR-052, FR-066, FR-101, FR-178 |
| IT-CTRL-02 | In-use finalizer (*Revised 2026-12-10*) | T2 | break-glass user deletes ConfigMap `prompt.p-base` (contained by a Worker) | ConfigMap stays with `deletionTimestamp`; finalizer `console.adc.dev/in-use` kept until the container is removed; lifecycle `Deleting` → `Error/InUse` after 5 min | FR-031; DM-INV-22 |
| IT-CTRL-03 | Out-of-band missing reference | T2 | Worker ConfigMap containing an absent Prompt applied (sync order) | `ReferencesResolved=False, ReferenceNotFound`; becomes `True` when the Prompt appears, no restart | 05 §2.5; DM-INV-06 |
| IT-CTRL-04 | Status fields (*Revised 2026-12-10 r2–r5*) | T2 | any reconcile | status ConfigMap `status.yaml`: `observedChangeId`, `observedSpecHash` (= sha256 of `spec.yaml`), `runtimeSpecHash`, conditions `Synced/Valid/ReferencesResolved/RuntimeReconciled/Ready`, Worker `renderedPromptHash` == SHA-256 of E19 output, `runtimeAgents[].endpointUrls[]` (per subscribed Endpoint and side); annotation `object-uid` | 05 §2.4; FR-065, FR-175 |
| IT-CTRL-05 | Writer limits (*Revised 2026-12-10*) | T2 | controller attempts a `data` write on an object ConfigMap (fault-injected code path); finalizer add/remove | data write denied by VAP `adc-console-objects`; finalizer changes allowed | 05 §2.5 |
| IT-CTRL-06 | Non-retriable vs retriable | T2 | adapter returns `*UnsupportedError`; then `*UnavailableError` | `Ready=False, reason=<code>` without requeue storm (≤ 1 retry/5 min); retriable → exponential back-off | 04 C6 failure modes |
| IT-CTRL-07 | Collision re-check (*Revised 2026-12-10*) | T2 | out-of-band commit creating a Runtime Agent name collision (optional webhook disabled, the default) | `Valid=False, RuntimeAgentNameCollision` on the later object; adapter does not generate the colliding agent or its inbound route | DM-INV-05 |
| IT-CTRL-08 | Invalid envelope applied out of band (new) | T2 | ArgoCD SA applies (a) ConfigMap with unsupported `schema-version`; (b) `spec.yaml` with unknown field (VAP passes, webhook disabled) | status ConfigMap with `Valid=False`, reason `UnsupportedSchemaVersion` / `InvalidSpec`; no runtime writes; other objects unaffected | 04 §6.1; DM-INV-30; AC-GITOPS-13 (cause) |
| IT-CTRL-09 | Object replaced (UID change) (new) | T2 | delete and recreate `worker.w` with the same spec | status ConfigMap rewritten for the new UID; lifecycle never shows the old object's `Ready` for the new UID | 05 §2.4; IT-SS-02 |
| IT-CTRL-10 | Status drift repair (new) | T2 | break-glass edits `adc-status/worker.w`; deletes it | rewritten by next reconcile (≤ resync); a status ConfigMap edited by a non-controller identity is denied by RBAC in the default chart | 05 §2.4; IT-SS-07 |
| IT-CTRL-11 | ApplyInbound triggers (*Revised 2026-12-10 r2–r5*) | T2 | subscribe a Worker to `ep-hook`; add a Model; rotate the Endpoint Credential (new Secret name); disable `ep-hook`; delete an Endpoint | routing table regenerated once per change (debounced, ≤ 2 s); `ProxyConfigLoaded` per Endpoint follows the proxy-reported hash (IT-RA-18); value-only rotation (same Secret name) does not rewrite the table | 04 §6.3; FR-178, FR-181 |
| IT-CTRL-12 | Periodic sweeps (*Revised 2026-12-10 r2–r5*) | T2 | orphan status ConfigMaps, reveal leftovers, `adc-push-*` without Credential, inbound and ingress (`adc-ep-*`) routes without owner | each removed after its grace (fake clock); live counterparts untouched; metric `adc_controller_sweep_deleted_total{kind}` | 04 §6.3 |
| IT-CTRL-13 | Endpoint URLs in Worker status (*Revised 2026-12-10 r2–r5*) | T2 | Worker with 2 Models subscribed to `ep-bearer` and `ep-off`; inbound rule of one Runtime Agent not `Accepted` | `runtimeAgents[].endpointUrls[]` from C18 for `ep-bearer` (both sides), `ep-off` marked disabled without URL; `routed` true/false per (Endpoint, agent); aggregated Worker `Degraded` | FR-075, FR-078, FR-175 |
| IT-CTRL-14 | EndpointSync conditions (new r2–r5) | T2 | `ep-bearer` with both sides; drive route acceptance, `fake-dns-check` and `fake-proxy-status` through all states | `Enabled`, `IngressReady`, `DNSReady`, `ProxyConfigLoaded` per 06 §8; lifecycle `Ready` only when all hold; `Error` on route rejection or DNS error; `Degraded` on stale proxy; `status.sides[].baseUrl` from C18 | 04 §3.6 EndpointSync; 06 §8; FR-181 |
| IT-CTRL-15 | Endpoint subscribers and in-use (new r2–r5) | T2 | Workers subscribe/unsubscribe; break-glass deletes ConfigMap `endpoint.ep-bearer` while subscribed | `status.subscribers[]` sorted and current; deletion held by finalizer `console.adc.dev/in-use` (DM-INV-22) until no subscriber; then ingress routes and table entry removed | DM-INV-22, DM-INV-38; FR-183 |
| IT-CTRL-16 | Out-of-band Endpoint edits (new r2–r5) | T2 | ArgoCD applies Endpoint manifests violating DM-INV-33, DM-INV-34, DM-INV-35, DM-INV-37 (external without base URL), DM-INV-39 and one with an `invocationMode` field | `Valid=False` with `InvalidSpec` / `CredentialTypeMismatch` / `CredentialAlreadyUsedByEndpoint` / `IngressReady=False, ExternalBaseUrlNotConfigured` / `InvalidSpec` / `InvalidSpec`; last-known-good ingress routes and table entry kept | 05 §3.8; DM-INV-33…39; AC-GITOPS-13 (cause) |
| IT-CTRL-17 | Credential rotation reaches the proxy (new r2–r5) | T3 | rotate `ep-bearer-token` via E15 | ExternalSecret `force-sync` bumped; proxy Secret cache updated without restart; table unchanged (same Secret name); old token rejected after propagation (IT-PROXY-41) within `Tc_rotate` | 04 §6.3; FR-176; AC-ENDPOINT-24 (cause) |
| IT-CTRL-18 | Models re-validated after a Helm upgrade (new r6) | T2 | Models `oai-high` (`stub-o1`, `high`) and `oai-plain` (`stub-o2`) in use by a Worker; restart the controller with the variant-M models list (08 §4.1: no `stub-o2`, no `high` for `stub-o1`); then an admin edits `oai-high` to `effort: default` | `oai-plain`: `Valid=False, ModelNotAvailable`; `oai-high`: `Valid=False, EffortNotAvailable`; their ModelConfigs and the Runtime Agents keep the last-known-good objects (no write, no delete); after the edit `oai-high` `Valid=True` and its ModelConfig loses `openAI.reasoningEffort` (IT-RAG-50 shape) | 04 §3.6 (r6), D-Q-40; 05 §3.2.1, DM-Q-22; DM-INV-41; AC-MODEL-17 (cause) |
| IT-CTRL-19 | Missing flags read with the configured defaults (new r6) | T2 | out-of-band manifests without `permissions` for a Model and an Endpoint, under the shipped defaults and under variant K | flags read as the **currently configured** `defaults.<kind>.permissions`; condition `Valid=True, PermissionsDefaulted` (informational); nothing committed by the controller; the API's later update writes the flags explicitly | 05 §2.2, DM-Q-23; ADR-011 |
| IT-CTRL-20 | Configuration delivered at start-up only (new r6) | T2 | render `adc-config` with `models.available` and `defaults`; change both via `helm upgrade` | `adc-console` and `adc-controller` read both from the mounted `adc-config` at start-up; the pod template checksum annotation changes so the pods restart; no live reload in between (the old list keeps applying until restart) | 04 D-Q-41; 05 §2.2.1 |

#### 3.5.1 Storage-backend swap — IT-SWAP (new 2026-12-10)

Proves `00` §13.11 / ADR-001 modularity. The test-only backend `crdfake` (package
`test/storage/crdfake`, never shipped) stores each console object as a custom resource
`<Kind>.test.adc.dev/v1` with `spec` = the logical spec, status in a `status` subresource, and its
own `ObjectCodec` (manifest = CR). It is registered under the name `crd` in the test build only.

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-SWAP-01 | Shared contract suites pass on `crdfake` | T2 (variant `crdfake`) | run IT-CODEC-03/04/06/07/08/09/11, IT-SB-01/02/03/04/07, IT-SS-01…06 (representation rows replaced by `crdfake` goldens) | all pass; Capabilities `NativeStatus=true`, `PerKindRBAC=true`, `ServerSideSchemaValidation=true` | 05 §10.1; FR-137 |
| IT-SWAP-02 | Same logical object model | T1 | decode the baseline fixture set through both codecs (configmap envelopes vs `crdfake` CRs generated from the same logical objects) | logical objects deep-equal; `Path(kind,name)` identical; PolicyEngine decisions over both snapshots identical (IT-PE property suite run on both) | 04 §1.3 item 4; 05 §10.3 |
| IT-SWAP-03 | Console unchanged | T1 | run IT-PM-01, IT-API-01…39 and IT-OS-01…24 with `storage.backend=crd` (test build) | identical HTTP results; files written to git are `crdfake` manifests at the same paths; no code outside `pkg/storage/*` was swapped (build graph check) | FR-137; ADR-001; AC-NEUT-06 (cause) |
| IT-SWAP-04 | Controller and runtime goldens unchanged | T2 | run IT-RAG-01…46 inputs (active rows) through the `crdfake` backend | runtime goldens byte-identical (status goldens compared logically: `crdfake` writes the status subresource instead of `adc-status`) | 05 §10.3; ADR-001 |
| IT-SWAP-05 | Lifecycle with native status | T1 | IT-OS-16 table with status read from the status subresource | same states/reasons; `object-uid` check not needed (status lives on the object) | 04 §6.1; 05 §10.1 |
| IT-SWAP-06 | Dependency rule | T0 (lint) | `depguard`: packages outside `pkg/storage/<backend>` import no backend package; no code outside the codec reads `console.adc.dev/kind`, `spec.yaml` or CR `apiVersion` strings | lint passes; a seeded violation fails the stage | 04 §1.3 item 4 |
| IT-SWAP-07 | Composing backend switch | T2 | `crdfake` with `ComposesRuntimeObjects=true` (simulating kro/Crossplane) | † sub-reconcilers skipped (IT-RA-20); Worker fan-out still generated; no duplicate ModelConfig/ExternalSecret writers (managedFields) | 04 §3.7 †; GAP-31; SP-25 |

### 3.6 Admission policies and optional webhook (C8) — IT-ADM

*Revised 2026-12-10:* C8 is a ValidatingAdmissionPolicy `adc-console-objects` (+ binding) on
ConfigMaps in `adc-objects`, plus an optional validating webhook
(`storage.configmap.validatingWebhook.enabled`, default `false`) that adds JSON-Schema/CEL spec
validation and the DM-INV-05 collision check. Harness: T2 envtest with the Helm-rendered
policies; rows marked "webhook" run in both chart variants and state the variant-specific
outcome. Requests are made by impersonating: `argocd-application-controller` SA,
`adc-controller` SA, `adc-console` SA, user `mallory` (no special group), user `breakglass`
(group `adc:break-glass`).

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-ADM-01 | Writer restriction (*Revised 2026-12-10*) | T2 | `mallory` creates/updates/deletes ConfigMap `worker.w` in `adc-objects`; ArgoCD SA; break-glass; `adc-console` SA (console never writes objects to the cluster) | denied with "managed through the console" message; allowed; allowed; denied | 05 §2.5; §7.2; AC-GITOPS-13 (cause) |
| IT-ADM-02 | Flag change by non-admin rejected (cluster path) (*Revised 2026-12-10*) | T2 | `mallory` edits `permissions.adminEdit` inside `data.spec.yaml` of `model.stub-a` (kubectl edit) | denied by writer policy; object unchanged | FR-010; 05 L3 |
| IT-ADM-03 | Flag change via git cannot be role-checked at admission | T2 | ArgoCD SA applies a Model ConfigMap with changed `permissions` (simulating an out-of-band commit) | **accepted** (documented limitation; human role unknown); console marks the change as not console-authored (commit lacks `Console-Role: admin`) — checked by the optional L2 CI job (DM-Q-1), not here | 05 §2.2 L2/L3; T-07 |
| IT-ADM-04 | Controller limited to finalizers (*Revised 2026-12-10*) | T2 | `adc-controller` SA updates `data`; labels/annotations; `metadata.finalizers` only | denied; denied; allowed (status lives in `adc-status`, IT-SS) | 05 §2.5 |
| IT-ADM-05 | Name and length (*Revised 2026-12-10*) | T2 | Worker 40/41 chars; Model 22/23; Prompt 63/64; uppercase; trailing dash — expressed as ConfigMap name `<kind>.<name>` and label `console.adc.dev/name` | VAP: name = `<kind-lowercase>.<name-label>` and label pattern/length per kind (boundary accept/reject per FR-030); webhook variant: identical | FR-030; DM-INV-01/02/30 |
| IT-ADM-06 | Intra-object invariants (*Revised 2026-12-10 r2–r5*) | T2 | Credential `type` change; `webhook-shared-secret` with `source.type: existing` and generation; chain item with both/neither; duplicate `modelRefs`; duplicate `endpointRefs`; Connection without egress rules; Prefix path ending in `/`; binding `encoding: basic` with `in: query`; description 1 025 chars; Prompt text 64 KiB + 1; Endpoint `open` with `credentialRef`, `webhook` without; Endpoint name `healthz` | **webhook enabled:** rejected each with the schema/CEL message of 05; **webhook disabled (default):** accepted at admission, controller `Valid=False, InvalidSpec` (IT-CTRL-08, IT-CTRL-16); the API rejects all of them with 422 regardless | DM-INV-14/17/19/20/28/29/33/38/39; UC-4 2b |
| IT-ADM-07 | No inline secret value (*Revised 2026-12-10*) | T2 | Credential envelope whose `spec.yaml` contains `value: CANARY…`; ConfigMap with a second data key holding the canary | VAP rejects the extra key (envelope rule); `spec.yaml` unknown field: webhook variant rejects, default variant accepts but the controller sets `InvalidSpec` and never materialises it — the canary therefore only reaches etcd through an out-of-band commit that the git secret scan (IT-GIT-07) cannot see (documented, T-03) | FR-041; T-03 |
| IT-ADM-08 | Runtime Agent name collision (*Revised 2026-12-10*) | T2 | existing Worker `a-b` with Model `c`; apply Worker `a` with Model `b-c` | webhook variant: denied; default variant: accepted, controller `RuntimeAgentNameCollision` (IT-CTRL-07); Model creation always accepted | FR-072; DM-INV-05 |
| IT-ADM-09 | Helm-default Webhook ID uniqueness at admission | — | — | **Withdrawn (2026-12-10 r2–r5: Webhook IDs and Helm-default webhooks withdrawn — inbound calls use Endpoints, `00` §14.1; DM-INV-16 withdrawn)** | — |
| IT-ADM-10 | Webhook down / slow (*Revised 2026-12-10*) | T2 | webhook variant: stop webhook server; delay 6 s | apply fails (`failurePolicy: Fail`; timeout 5 s); VAP rules still enforced; default variant unaffected (no webhook registered) | 04 C8 failure modes |
| IT-ADM-11 | References not checked at admission | T2 | ArgoCD SA applies Worker before its Prompt (reverse sync-wave) | accepted; controller reports `ReferencesResolved=False` (IT-CTRL-03) | 05 §2.5 |
| IT-ADM-12 | Envelope rules in the VAP (*Revised 2026-12-10 r2–r5*) | T2 | ConfigMaps missing `console.adc.dev/managed`, with `binaryData`, two data keys, data key ≠ `spec.yaml`, kind annotation ∉ seven kinds (Worker, Prompt, Model, Connection, GitRepository, Credential, Endpoint), label/annotation kind mismatch | denied each with the envelope message; `endpoint.<name>` with kind `Endpoint` accepted | DM-INV-30; 05 §2.5 |
| IT-ADM-13 | Kind immutability (new) | T2 | ArgoCD SA updates `console.adc.dev/kind` of an existing ConfigMap | denied | DM-INV-30 |
| IT-ADM-14 | Unlabelled ConfigMaps in `adc-objects` (new) | T2 | `mallory` creates an unlabelled ConfigMap `foo` in `adc-objects`; ArgoCD SA does the same | both denied (VAP matches every ConfigMap in the namespace, not only labelled ones) | 05 §2.5; T-07 |
| IT-ADM-15 | `adc-status` and `adc-secrets` protection (new) | T2 | ArgoCD SA, `mallory`, `adc-console` write ConfigMaps in `adc-status`; `adc-console` creates a Secret in `adc-secrets` not named `adc-push-*`/`adc-reveal-*` | all `adc-status` writes denied except `adc-controller`; Secret name restriction per 04 §7.5 / 05 §2.5 guard policies `adc-console-secrets`, `adc-status-writer` (I-44) | 04 §7.5; NFR-006 |
| IT-ADM-16 | ArgoCD and finalizers (new) | T3 | real ArgoCD syncs an object ConfigMap that carries controller finalizers; prune of a deleted object | sync not OutOfSync because of finalizers (ignoreDifferences per V-21); prune waits for finalizer removal; no VAP denial during ArgoCD apply (SSA field ownership) | V-20/V-21; SP-26; AC-GITOPS-11 (cause) |
| IT-ADM-17 | Endpoint envelopes (new r2–r5) | T2 | `mallory` creates ConfigMap `endpoint.gh` in `adc-objects`; ArgoCD SA applies it; webhook variant: Endpoint `spec.yaml` with `external: true` while `inbound.external.baseUrl` is unset | denied; allowed; webhook variant: accepted at admission (Helm-dependent rule enforced by API and controller only, IT-CTRL-16) | 05 §2.5, §3.8; DM-INV-37 |
| IT-ADM-18 | r6 invariants at admission (new r6) | T2 | ArgoCD SA applies: Endpoint with `webhook.payload.maxBodyBytes: 2097152`; Endpoint with `includeHeaders: [Authorization]`; Model with `modelId` not in the configured list; Prompt text 65 537 B | **webhook enabled:** rejected (DM-INV-40, DM-INV-42 by schema; DM-INV-41 against the configured models list; DM-INV-20); **webhook disabled (default):** accepted at admission (the VAP reads no Helm values), controller `Valid=False` with `InvalidSpec` / `ModelNotAvailable` (IT-CTRL-18); the API rejects all of them (IT-API-40/42/43) | 05 §2.5, DM-INV-20/40/41/42 |

### 3.7 Runtime Adapter ↔ agentgateway egress with real traffic — IT-EGW

Harness: T3. `echo-origin` (`echo-a.test`, `echo-b.test`, `echo-c.test`, test CA referenced via
`tls.caBundleRef`) and the 08 §4.5 Connections. **Direct probes** use a `probe` Pod in
`adc-runtime` that copies a Runtime Agent's gateway token from its materialised Secret (test RBAC
only) and calls the gateway directly — this isolates agentgateway behaviour from kagent
injection. **Agent probes** use a Runtime Agent backed by `stub-llm` `#script:http` and exercise
the kagent EgressPolicy injection (blocked by SP-02). Primary assertion for "denied" is the
absence of an `echo-origin` record (08 §2.3).

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-EGW-01 | Allowed path and method | T3 | direct probe as `at-beta-stub-a`: `GET /c/echo-a-items/<o>/items/1` | 200; `echo-origin` record: Host `echo-a.test`, path `/items/1`, `Authorization: Bearer <echo-a-token canary>`; **no** `X-ADC-Gateway-Token` header; `traceparent` present | FR-092, FR-094; 06 §2.3/§2.4 |
| IT-EGW-02 | Path deny | T3 | `GET /c/echo-a-items/<o>/admin` ; `GET …/itemsX` (segment-wise prefix) | 404; no record | FR-091, FR-092; DM-Q-4 |
| IT-EGW-03 | Method deny | T3 | `DELETE …/items/1`; `PUT /items` | 404/405; no record | FR-092 |
| IT-EGW-04 | Most specific rule wins | T3 | Connection with rules `/items` (token A) and `/items/special` (token C) and Exact `/items/x` | `/items/special/1` → token C; `/items/x` → Exact rule's credential; `/items/1` → token A | FR-092 |
| IT-EGW-05 | Same origin, different Connections and credentials | T3 | `at-alpha` agent: `/c/echo-a-items/…/items` and `/c/echo-a-admin/…/admin/x` | records show token A and token B respectively | inputs §1; FR-093; AC-EGRESS-06 (cause) |
| IT-EGW-06 | Per-agent gateway token authorisation | T3 | token of `at-beta-stub-a` on `/c/echo-a-admin/…` (not attached to `at-beta`); no token; random token; token of a deleted Runtime Agent (after `Tc_route`) | 401 each; no records | ADR-003; T-06; FR-091 |
| IT-EGW-07 | Attach / detach without restart | T3 | add `echo-a-admin` to `at-beta`; remove it | access granted, then revoked, each within `Tc_sync + Tc_route`; agent Pod not restarted (restartCount, Agent revision unchanged) | FR-101, FR-074; 06 §4 |
| IT-EGW-08 | Agent cannot override injected credential | T3 | probe sends its own `Authorization: Bearer attacker` and `X-Forwarded-Host` | origin receives the Connection credential only; spoofed host ignored | FR-094; NFR-003 |
| IT-EGW-09 | Injection methods | T3 | bindings: `Bearer {{value}}`; custom header `X-Api-Key: {{value}}`; `token {{value}}`; basic-auth Credential; token + `basicUsername`; `in: query` | headers as configured; basic = b64(user:secret); query → route not generated + `NotSupported` condition until V-7 (SP-19) | FR-090; DM-INV-14; GAP-13 |
| IT-EGW-10 | Credential rotation picked up | T3 | rotate `echo-a-token` | origin sees the new value within `Tc_rotate`; no gateway restart; no request ever carries an empty credential | UC-14; GAP-20 (SP-07) |
| IT-EGW-11 | Gateway token rotation with grace | T3 | admin rotate gateway tokens for `at-beta` (D-Q-14 surface) | old and new tokens accepted during grace, old rejected after; agent calls succeed throughout | 04 §7.4 / 06 §2.4 step 5 |
| IT-EGW-12 | TLS origination | T3 | origin with test CA via `caBundleRef`; Connection without CA; `insecureSkipVerify: true` request via API | TLS succeeds; without CA → 503/handshake error and no plaintext fallback; API 422 unless Helm `egress.allowInsecureTLS` | 06 §3.4; 05 TLSSpec |
| IT-EGW-13 | Path normalisation / traversal | T3 | `/c/echo-a-items/<o>/items/../admin`, `%2e%2e`, `//admin`, `/c/echo-a-items/../echo-a-admin/…`, encoded slash `%2F` | either normalised to an allowed path within the same Connection or denied; never reaches `/admin` with Connection A's credential and never reaches another Connection's route with the caller's token | FR-091; NFR-003 |
| IT-EGW-14 | No cross-host redirect following | T3 | origin returns `302 Location: https://echo-b.test/x` | 302 relayed to agent; gateway does not follow; no record on `echo-b.test` | GAP-12 |
| IT-EGW-15 | kagent EgressPolicy blocks bypass (agent probe) | T3 | `stub-llm` script: agent calls `https://echo-b.test/` directly and `http://adc-egress…` with the placeholder header | direct call denied (no record); gateway call succeeds with token injected (placeholder replaced) | ADR-003; FR-091; GAP-07 (SP-02) |
| IT-EGW-16 | Access log for denials | T3 | IT-EGW-02/03/06 | agentgateway access log entries with route/rule name, status, `trace_id`; collector derives `adc.connection` and `adc_egress_requests_total{outcome="denied"}` | FR-153; GAP-25 (SP-13) |
| IT-EGW-17 | Inference path independent of Connections and of agentgateway (*Revised 2026-12-10 r6*) | T3 | Worker with zero Connections calls `stub-llm` (Model endpoint = `stub-llm`, Anthropic and OpenAI mode) | inference succeeds directly from kagent to the Model endpoint — no `adc-egress` hop and no agentgateway object on the path (`00` §18.2); `stub-llm` sees the canary provider key from ModelConfig `apiKeySecret`; no EgressPolicy entry needed for the model origin (kagent adds it, GAP-17) | FR-053; `00` §14.2, §18.2; GAP-17 (SP-03) |

#### 3.7.1 Per-Model LLM route with real traffic — IT-LLM — Withdrawn

All rows **Withdrawn (2026-12-10 r2–r5: the per-Model LLM route, per-Model gateway keys and the
Helm reasoning flag are withdrawn — kagent calls the provider directly and the only effort
value is `default`, which sends nothing, `00` §14.2, §15.4; GAP-01)**. `stub-llm` strict
thinking mode (I-40) is no longer needed. *Revised 2026-12-10 r6:* the withdrawal is final —
inference is not routed through agentgateway, **not even as a future option** (`00` §18.2);
effort choices now come per model from Helm `models.available[]` and map to kagent ModelConfig
fields (OpenAI `reasoningEffort`, IT-RAG-49…51; Anthropic only `default`, GAP-01).

| ID | Former purpose | Now covered by |
|---|---|---|
| IT-LLM-01 | Gateway key authentication | — (no gateway key) |
| IT-LLM-02 | Provider key replacement | IT-EGW-17, IT-RAG-01 (provider key in ModelConfig) |
| IT-LLM-03 | Flag on: adaptive thinking + effort injected | — (r6: OpenAI effort via ModelConfig `reasoningEffort`: IT-RAG-49/51; Anthropic effort values deferred to the upstream kagent PR, GAP-01) |
| IT-LLM-04 | Flag off: nothing injected | IT-RAG-02 (effort `default` sends nothing — single golden) |
| IT-LLM-05 | Effort `none` | IT-RAG-02; r6: OpenAI `none` as a listed choice: IT-RAG-49 (variant) |
| IT-LLM-06 | Path handling | — |
| IT-LLM-07 | Thinking-block round trip | — (SP-22 withdrawn) |
| IT-LLM-08 | Effort change propagates | — (r6: ModelConfig field change, IT-RAG-49/50, IT-CTRL-18) |
| IT-LLM-09 | Claude-family harness through the route | — (no Claude profile) |
| IT-LLM-10 | Gateway key rotation | — |
| IT-LLM-11 | Direct provider access denied | — (direct provider access is the design) |
| IT-LLM-12 | Token usage and spans | IT-TEL-09 (kagent spans, GAP-21) |
### 3.8 InvocationService ↔ kagent A2A — IT-A2A — Withdrawn

All rows **Withdrawn (2026-12-10: C9/C10 withdrawn — the console does not invoke agents; callers
use A2A directly through the Inbound Auth Proxy, `00` §13.6)**. Re-homing:

| ID | Former purpose | Now covered by |
|---|---|---|
| IT-A2A-01 | Sync | IT-PROXY-17 |
| IT-A2A-02 | SSE relay | IT-PROXY-18 |
| IT-A2A-03 | Streaming overhead (NFR-043) | — (NFR-043 withdrawn with the console invocation path; proxy overhead measured in IT-PROXY-18) |
| IT-A2A-04 | Async with push | IT-PROXY-19 (push config is a caller concern, GAP-11) |
| IT-A2A-05 | Async polling fallback | IT-PROXY-19 |
| IT-A2A-06 | Sync timeout | — (caller concern) |
| IT-A2A-07 | Stream cancel | — (caller sends `CancelTask` through the proxy; covered by pass-through in IT-PROXY-17) |
| IT-A2A-08 | Client disconnect continues task | — (kagent behaviour; not a console contract) |
| IT-A2A-09 | Session busy | IT-PROXY-27 |
| IT-A2A-10 | Identity forwarding | IT-PROXY-23 |
| IT-A2A-11 | Webhook principal | IT-PROXY-23 |
| IT-A2A-12 | Runtime failure | — (passed through unchanged) |
| IT-A2A-13 | Not-ready agent | IT-PROXY-24 (route absent → 404 / upstream 503) |
| IT-A2A-14 | A2A port isolation | IT-PROXY-25 |
| IT-A2A-15 | Recent invocations | — (no history; GAP-22 withdrawn) |

### 3.9 Webhook Receiver (C11) — IT-WR — Withdrawn

All rows **Withdrawn (2026-12-10: C11 withdrawn — webhook verification and dispatch moved to
the Inbound Auth Proxy C17, `00` §13.6)**. Every row is still valid in substance and is
re-homed: IT-WR-NN → **IT-PROXY-NN** (NN = 01…16) with the revisions noted there; *revised 2026-12-10 r2–r5:* IT-PROXY-06, -14 and -15 are withdrawn and their content moved as listed.

| ID | Former purpose | Now covered by |
|---|---|---|
| IT-WR-01 | Valid HMAC dispatch | IT-PROXY-01 |
| IT-WR-02 | Invalid / missing / tampered signature | IT-PROXY-02 |
| IT-WR-03 | Delivery-ID replay | IT-PROXY-03 (withdrawn r6: redelivery → IT-IGW-07; fallback Conditional IT-PROXY-52) |
| IT-WR-04 | Timestamp replay window | IT-PROXY-04 |
| IT-WR-05 | Unknown targets, no leakage | IT-PROXY-05 |
| IT-WR-06 | Helm-default Webhook ID | — (withdrawn: IT-PROXY-06) |
| IT-WR-07 | Payload mapping | IT-PROXY-07 (withdrawn r6: IT-IPG-02, IT-IGW-04/05) |
| IT-WR-08 | Body size | IT-PROXY-08 |
| IT-WR-09 | Failure rate limit | IT-PROXY-09 |
| IT-WR-10 | Secret rotation overlap | IT-PROXY-10 |
| IT-WR-11 | Config reload without restart | IT-PROXY-11 |
| IT-WR-12 | Runtime unavailable | IT-PROXY-12 |
| IT-WR-13 | Readiness | IT-PROXY-13 |
| IT-WR-14 | Target Runtime Agent | IT-PROXY-38 (one Runtime Agent per path, no fan-out) |
| IT-WR-15 | header-token mode | IT-PROXY-40 (`bearer-token` Endpoints) |
| IT-WR-16 | Independence from console | IT-PROXY-16 |

### 3.9.1 Inbound Auth Proxy (C17) — IT-PROXY (new 2026-12-10; *rewritten r2–r5; revised r6: authentication only*)

Harness: T1 = proxy in-process with fake informers (routing table + label-selected Secrets),
`fake-a2a` as the `adc-ingress` upstream (records the raw request target), fake clock; T3 = Helm
release with the side ingress Gateways `adc-internal` / `adc-edge` → `adc-inbound` (proxy
Service; ports 8080 internal, 8081 external, 9090 ops) → `adc-ingress` (agentgateway) → kagent
A2A; `hook-sender`, `a2a-caller`, `stub-dns` and `agent-recorder` stubs (08 §3.3); install
variant R puts `agent-recorder` behind `adc-ingress` in place of the kagent A2A backend (§1.2).
Fixture Endpoints of 08 §4: `ep-open` (internal), `ep-hook` and `ep-bearer` (both sides),
`ep-bearer-2` (internal), `ep-off` (disabled); Workers `at-alpha`, `at-beta`, `at-hook`. Base
URLs `https://agents.int.adc.test` (internal) and `https://agents.adc.test` (external).

*Revised 2026-12-10 r2–r5:* the URL is `<base>/<endpoint>/<worker>-<model>[<rest>][?query]` on
both sides; callers are authenticated per Endpoint type on both sides (`open`, `webhook`,
`bearer-token`); one Runtime Agent per request (no fan-out); the mode is chosen per request
within what the type allows. Webhook paths `/webhooks/<connection>/<id>`, the agent prefix, the
internal caller header and the external deny-all are withdrawn. Status order (04 §3.17):
404 (path / Endpoint / side) → 413 → 401 → 404 (subscription) → 400/405 (mode). Problem bodies
from the proxy carry only `type`, `title`, `status`, `traceId` (400 also `reason`).
IT-PROXY-01…16 are the re-homed IT-WR rows.

*Revised 2026-12-10 r6 (`00` §18.3, §18.8; 04 §3.17, §4.3.5; 06 §6.4):* the proxy does
**authentication only**: path split, Endpoint enabled on the side, 1 MiB limit for **every**
Endpoint type, per-type authentication, subscription check, header stripping (FR-191),
identity JWT and **verbatim** forwarding of `/<e>/<a><rest>?<query>` and the unchanged body to
`adc-ingress`. The proxy's own order is **404 → 413 → 401 → 404**; it parses no body and
produces no `400`, `405` or `202` (problem bodies: `type`, `title`, `status`, `traceId` only).
Mode enforcement, webhook conversion, the `202 {taskId}` answer and the rewrite to kagent are
agentgateway policies generated by C7 — tested by IT-IPG (goldens) and IT-IGW (T3 traffic).
In T1 `fake-a2a` stands in for `adc-ingress` only as a **recording upstream** (raw target,
headers, body; scripted statuses incl. agentgateway-like `400`/`202`/`404`/`429` to prove
pass-through). Withdrawn r6: IT-PROXY-03, -07, -20, -34, -44, -45, -47; proxy-side fallback
behaviour is kept as **Conditional (D-Q-39)** rows IT-PROXY-52…54; new auth-only rows
IT-PROXY-55…60. T3 install variant **I2** (two proxy instances, internal / external) runs
IT-PROXY-37, -59 and IT-EDGE-01.

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-PROXY-01 | Valid HMAC delivery (← IT-WR-01; *Revised 2026-12-10 r6*) | T1 + T3 | `hook-sender valid` to `https://agents.adc.test/ep-hook/at-hook-stub-a` (P1, external) and to the internal URL | T1: exactly one upstream request `POST /ep-hook/at-hook-stub-a` to `fake-a2a` with the **raw body unchanged** (byte-identical), signature header stripped, identity JWT `sub=endpoint:ep-hook`; the upstream's scripted `202 {"taskId":"t1"}` passed through unchanged; T3: caller receives agentgateway's `202 {taskId}` (conversion: IT-IGW-04); `at-hook-stub-b` receives nothing. *(Proxy-built `202 {taskId, traceId}` and proxy-side `SendMessage` construction: Withdrawn (2026-12-10 r6: proxy is authentication only, `00` §18.3).)* | FR-172, FR-180; P1; UC-10; AC-ENDPOINT-10 (cause) |
| IT-PROXY-02 | Invalid / missing / tampered signature (← IT-WR-02; *Revised 2026-12-10 r2–r5*) | T1 | modes `wrong-secret`, `missing-signature`, `tampered-body`, signature of `ep-hook-secret` sent to another webhook Endpoint | 401 `unauthenticated` problem with only `type,title,status,traceId`; no upstream call; proxy log outcome `unauthenticated` (no console audit); `adc_inbound_auth_failures_total{endpoint="ep-hook",endpoint_type="webhook",reason}` +1 | FR-172, FR-173; NFR-005; AC-ENDPOINT-11 (cause) |
| IT-PROXY-03 | Delivery-ID dedupe (← IT-WR-03) | — | — | **Withdrawn (2026-12-10 r6: no delivery-id dedupe in the MVP — not expressible in agentgateway, `06` GAP-38; redelivery creates a new task: IT-IGW-07; proxy-side dedupe: Conditional (D-Q-39) IT-PROXY-52)** | — |
| IT-PROXY-04 | Timestamp replay window (← IT-WR-04; *Revised 2026-12-10 r2–r5*) | T1 | Endpoint `webhook.signature` with a timestamp header (if supported by the verifier config, DM-Q-17); stale timestamp | 401; parameterised: skipped if 05 keeps one fixed GitHub-compatible scheme without timestamps (DM-Q-17) | FR-172 |
| IT-PROXY-05 | Unknown targets, no leakage (← IT-WR-05; *Revised 2026-12-10 r2–r5*) | T1 | unknown Endpoint; disabled `ep-off`; `ep-bearer-2` on the external listener; one path segment only; known `ep-open` + unknown Runtime Agent; `ep-open` + Worker not subscribed (`at-hook-stub-a`) | 404 `notFound` with byte-identical bodies (except `traceId`); median latency difference between unknown-Endpoint and known-Endpoint-unknown-agent cases < 1 ms over 2 000 requests; 404-vs-401 distinguishability for known Endpoints accepted (`00` §13.10) | FR-179; UC-10 3a; `00` §13.10; AC-ENDPOINT-08/17 (cause) |
| IT-PROXY-06 | Helm-default Webhook ID (← IT-WR-06) | — | — | **Withdrawn (2026-12-10 r2–r5: Webhook IDs and Helm-default webhooks withdrawn, `00` §14.1; every Runtime Agent is addressed by its id under an Endpoint)** | — |
| IT-PROXY-07 | Delivery conversion end to end (← IT-WR-07) | — | — | **Withdrawn (2026-12-10 r6: the webhook → A2A 1.0 `SendMessage` conversion is the generated agentgateway policy `<a>-ep-<e>-webhook`, `00` §18.3, 04 §4.2.16; re-homed: IT-IPG-02 (golden), IT-IGW-04/05 (T3 traffic, incl. `stub-llm` receiving the message text); proxy forwards the body unchanged: IT-PROXY-55; header stripping: IT-PROXY-56; fallback: Conditional (D-Q-39) IT-PROXY-54)** | — |
| IT-PROXY-08 | Body size (← IT-WR-08; *Revised 2026-12-10 r6*) | T1 | per type (`open`, `bearer-token`, `webhook`): exactly 1 MiB (1 048 576 B); 1 MiB + 1 B; `Content-Length` above the limit; chunked body exceeding the limit; `ep-hook` with `payload.maxBodyBytes` below the global limit | forwarded (upstream status passed through); 413 `payloadTooLarge`; 413 before reading the body; 413 (stream cut, no HMAC on partial data, no upstream call); the smaller of the two limits applies — the 1 MiB limit holds for **every** Endpoint type (`00` §18.8) | 04 §3.17 step 3; FR-190; DM-INV-40; UC-10 3c; AC-ENDPOINT-26 (cause) |
| IT-PROXY-09 | Authentication failure rate limit (← IT-WR-09; *Revised 2026-12-10 r2–r5*) | T1 | 11 failed authentications on `ep-bearer` from source X in 60 s; valid requests from X after; failures from Y; failures from X on `ep-hook` | 11th → 429 with `Retry-After`; valid requests from X still accepted (only failures counted); Y and (X, `ep-hook`) unaffected (bucket per (Endpoint, source)); bucket resets after 60 s | NFR-005; 04 §3.17 rate limits; AC-ENDPOINT-28 (cause) |
| IT-PROXY-10 | Webhook secret rotation overlap (← IT-WR-10; *Revised 2026-12-10 r2–r5*) | T1 + T3 | rotate `ep-hook-secret` with overlap 60 s; send with old and new secret | both accepted during overlap (`UsedPrevious` in metric/log); old rejected after `previous` is removed | Q-13; FR-176 |
| IT-PROXY-11 | Config reload without restart (← IT-WR-11; *Revised 2026-12-10 r2–r5*) | T3 | subscribe a new Worker to `ep-hook`; create a new Endpoint; rotate its Secret; disable `ep-hook` | new routes live within `Tc_sync + Tc_reload`; new secret effective after ESO refresh; disabled → 404; proxy Pod restartCount 0; P5 hash equals the table hash after each step | FR-181; AC-ENDPOINT-24 (cause) |
| IT-PROXY-12 | Runtime unavailable (← IT-WR-12; *Revised 2026-12-10 r2–r5*) | T1 | `fake-a2a` refuses connections; per Endpoint type | 503 `unavailable` with `Retry-After: 30`; outcome `unavailable`; never retried by the proxy | 04 §3.17 failure modes; UC-10 3d; AC-ENDPOINT-27 (cause) |
| IT-PROXY-13 | Readiness (← IT-WR-13; *Revised 2026-12-10 r2–r5*) | T1 | no routing table ever loaded / Secret cache not synced | P4 `/readyz` 503 on the ops port; P1–P3 requests 503; P5 `/status` 503 | P4, P5 |
| IT-PROXY-14 | Target Runtime Agent (← IT-WR-14) | — | — | **Withdrawn (2026-12-10 r2–r5: no target-Model selection — the caller addresses one Runtime Agent in the path, `00` §15.1; re-homed to IT-PROXY-38)** | — |
| IT-PROXY-15 | header-token mode (← IT-WR-15) | — | — | **Withdrawn (2026-12-10 r2–r5: token callers use `bearer-token` Endpoints — re-homed to IT-PROXY-40)** | — |
| IT-PROXY-16 | Independence from console (← IT-WR-16; *Revised 2026-12-10 r2–r5*) | T3 | scale `adc-console` and `adc-controller` to 0; send a valid webhook to `ep-hook` and a bearer call to `ep-bearer` | 202 / 200; task runs (last loaded table keeps serving) | NFR-031; ADR-004; AC-ENDPOINT-25 (cause) |
| IT-PROXY-17 | Sync pass-through (*Revised 2026-12-10 r6*) | T1 + T3 | `a2a-caller` `SendMessage` (no `returnImmediately`, header `A2A-Version: 1.0`) to `https://agents.int.adc.test/ep-bearer/at-beta-stub-a` with the token; also `GetTask`, `CancelTask` on the bare URL | response passed through unchanged (body bytes, status, JSON-RPC errors); T1: upstream target `/ep-bearer/at-beta-stub-a`, body byte-identical; T3: kagent received `POST /agents/adc-runtime/at-beta-stub-a` after agentgateway's rewrite (IT-IGW-01/02) | P2; FR-180, FR-186; UC-23; AC-ENDPOINT-14, AC-INVOKE-15 (cause) |
| IT-PROXY-18 | SSE streaming pass-through (*Revised 2026-12-10 r2–r5*) | T1 + T3 | `SendStreamingMessage` on `ep-bearer` and `ep-open` with `stub-llm #script:stream 50 200`; T3 on both sides (internal Gateway, `adc-edge`) | events relayed in order without buffering (first byte < 200 ms after upstream); stream closes when upstream closes; idle `inbound.proxy.streaming.idleTimeout` → closed; added p95 latency ≤ 50 ms; goleak clean; `adc_inbound_stream_ttfb_seconds` recorded | P2; FR-186; GAP-30; V-27 (SP-30); AC-ENDPOINT-14, AC-INVOKE-17 (cause) |
| IT-PROXY-19 | Async and GetTask (*Revised 2026-12-10 r6*) | T3 | `SendMessage` with `configuration.returnImmediately: true` on `ep-bearer`; caller polls `GetTask` (JSON-RPC on the bare URL); variant: the same `GetTask` body sent to a `/tasks/<id>` remainder | task id returned; polling reaches the same Runtime Agent; final state reported; the remainder variant is forwarded verbatim by the proxy and reaches kagent as the bare `POST /agents/adc-runtime/<a>` (remainder dropped by agentgateway), so the JSON-RPC body decides. *(Expectation "kagent answers 404 for the remainder": Withdrawn (2026-12-10 r6: GAP-34 resolved, `00` §18.3).)* | P2; GAP-11, GAP-35; UC-22; I-28; AC-INVOKE-16 (cause) |
| IT-PROXY-20 | Agent card rewrite | — | — | **Withdrawn (2026-12-10 r6: the agent card is not routed through Endpoints in the MVP — agentgateway rules are `POST`-only, 04 D-Q-42, `06` §6.6, I-06-23; card requests → agentgateway 404: IT-IGW-08; open question 04 I-33 / §8 I-61)** | — |
| IT-PROXY-21 | External agent calls rejected | — | — | **Withdrawn (2026-12-10 r2–r5: the external side serves Endpoints by type like the internal side, `00` §14.1; D-Q-21 withdrawn — re-homed to IT-PROXY-37/40/42)** | — |
| IT-PROXY-22 | Webhooks only on the external listener | — | — | **Withdrawn (2026-12-10 r2–r5: a `webhook` Endpoint is served on each enabled side, `00` §14.1; D-Q-20 withdrawn — re-homed to IT-PROXY-37)** | — |
| IT-PROXY-23 | Identity strip and forward (*Revised 2026-12-10 r2–r5*) | T1 + T3 | bearer call with a forged identity JWT and `X-User-Id`; webhook call; open call | kagent task/session owner (via `ListTasks` as kagent admin) `endpoint:ep-bearer` / `endpoint:ep-hook` / `endpoint:ep-open`; forged headers and the bearer token never reach kagent | IT-IDF-01/02; GAP-18, GAP-36; SP-05; AC-AUDIT-09 (cause) |
| IT-PROXY-24 | Unknown agent and segment prefix (*Revised 2026-12-10 r2–r5*) | T1 | on `ep-bearer` with a valid token: `/<e>/nope`; `/<e>/at-beta` (Worker name only); `/<e>/at-beta-stub-a-x`; Worker deleted after `Tc_reload` | 404 for each (byte-identical body); never routed to a different Runtime Agent | P2; IT-RT-07; FR-179 |
| IT-PROXY-25 | Bypass prevention (*Revised 2026-12-10 r2–r5*) | T3 | Pod in `default` calls kagent A2A port and `adc-ingress` directly; calls `adc-inbound:8081` (external listener) from inside the cluster; `adc-inbound-proxy` Pod calls `adc-ingress` | denied/timeout (NetworkPolicy, Calico); external listener only reachable from the external ingress Gateway; proxy succeeds | GAP-18; R-03; §7.2; AC-INVOKE-21 (cause) |
| IT-PROXY-26 | Concurrency limit (*Revised 2026-12-10 r2–r5*) | T3 | 30 parallel sync calls to one Runtime Agent via `ep-bearer` with `maxConcurrentInvocations=10` | ≥ 20 rejected with 429/503 by agentgateway (`<a>-inbound-limits`, V-22); proxy passes the status through | V-22; SP-28; GAP-10; AC-INVOKE-20 (cause) |
| IT-PROXY-27 | Session busy pass-through | T3 | two concurrent sync calls with the same `contextId` | one success, one kagent error passed through unchanged | research §6 |
| IT-PROXY-28 | Broken table keeps old routes (*Revised 2026-12-10 r2–r5*) | T1 + T3 | apply `adc-inbound-routes` with invalid YAML (break-glass) | old routes keep serving; P5 `/status` reports the old hash (Endpoints `ProxyConfigLoaded=False, ProxyConfigStale`); metric `adc_inbound_routes_load_errors_total` +1; controller repairs the ConfigMap (IT-RAG-22) | IT-RT-02; FR-181 |
| IT-PROXY-29 | Missing Secret delays swap (*Revised 2026-12-10 r2–r5*) | T1 | new `bearer-token` Endpoint whose Secret is not yet materialised | new Endpoint answers 404 (table not applied) or 503 (applied, I-48) until the Secret is cached; existing Endpoints unaffected | IT-RT-04; I-48 |
| IT-PROXY-30 | Ingress routes (*Revised 2026-12-10 r2–r5*) | T3 | inspect `adc-ep-*` HTTPRoutes on `adc-internal` and `adc-edge`; console UI/API host | only `<basePath>/<e>` prefixes of enabled sides routed to `adc-inbound:8080` / `:8081`; console UI/API routed separately; no route to `adc-inbound:9090` | 06 §6.2; 04 §7.2 |
| IT-PROXY-31 | Forwarded headers and client IP (*Revised 2026-12-10 r6*) | T1 | `X-Forwarded-For` from an untrusted peer vs from the side ingress | client IP for rate limiting taken only from trusted hops; `Host` = `adc-ingress` upstream. *(`X-Forwarded-Host`/`-Proto` for agent-card URLs: Withdrawn (2026-12-10 r6: card not routed, `inbound.proxy.trustForwardedHeaders` withdrawn, 04 §9.1).)* | NFR-005 |
| IT-PROXY-32 | No secrets in logs (*Revised 2026-12-10 r2–r5*) | T1 + T3 | run the IT-PROXY suite with canaries (bearer tokens, webhook secrets, signing key, body canary) | proxy logs/spans contain no secret, no body, no token, no signing key; JWTs never logged; source IP only as `source_ip_hash` | NFR-001 |
| IT-PROXY-33 | Spans and metrics (*Revised 2026-12-10 r6*) | T1 | one call per type; one 401, 404, 413; one upstream 400 and 202 passed through | span `adc.inbound.request` (`adc.endpoint`, `adc.endpoint.type`, `adc.inbound.side`, `adc.inbound.instance`, `adc.runtime_agent`, `adc.worker`, `adc.model`, `adc.inbound.outcome`) with children `adc.inbound.authenticate` and client span `adc.inbound.forward`; metrics `adc_inbound_requests_total{instance,side,endpoint,endpoint_type,outcome}`, `adc_inbound_request_duration_seconds`, `adc_inbound_auth_failures_total`, `adc_inbound_config_info{instance,hash}`. *(`adc.inbound.mode` attribute, `mode` label, `adc.inbound.webhook.convert` span, `adc_inbound_webhook_duplicates_total`: Withdrawn (2026-12-10 r6: the proxy no longer classifies, converts or deduplicates; static check that none is emitted).)* | 04 §3.17 telemetry, §8.3; FR-153; IT-TEL-14 |
| IT-PROXY-34 | Replica dedupe | — | — | **Withdrawn (2026-12-10 r6: no dedupe in the MVP, `06` GAP-38; per-replica behaviour of the fallback dedupe: Conditional (D-Q-39) IT-PROXY-52)** | — |
| IT-PROXY-35 | Zero-Model Worker (*Revised 2026-12-10 r2–r5*) | T1 | Worker with zero Models subscribed to `ep-bearer` | every `<e>/<w>-*` path → 404 (no route) | FR-073; DM-INV-38 |
| IT-PROXY-36 | requireCallerHeader | — | — | **Withdrawn (2026-12-10 r2–r5: internal caller header withdrawn with `CallerAuthenticator`, `00` §14.1)** | — |
| IT-PROXY-37 | Side enforcement (new r2–r5) | T1 + T3 | `ep-bearer-2` (internal only) on the external listener; `ep-bearer` on both; a request carrying the internal base path on the external listener | 404 / served on both / 404; T3: the external hostname has no route for `ep-bearer-2` (ingress 404) and a direct call to `adc-inbound:8081` is also 404 | 04 §3.17 step 2; FR-174; DM-INV-37 |
| IT-PROXY-38 | One Runtime Agent per request, no fan-out (new r2–r5; ← IT-PROXY-14) | T1 + T3 | `at-alpha` (Models `stub-a`, `stub-b`) and `at-beta` subscribed to `ep-bearer`; 100 calls to `/ep-bearer/at-alpha-stub-a`, 100 webhook deliveries to `/ep-hook/at-hook-stub-b` | `fake-a2a`/kagent sees exactly one upstream request per call, all for the addressed Runtime Agent; no request for `at-alpha-stub-b`, `at-beta-*` or `at-hook-stub-a` (`stub-llm` records per agent) | FR-178; DM-INV-38; `00` §15.1; AC-ENDPOINT-09 (cause) |
| IT-PROXY-39 | Subscription 404 after authentication (new r2–r5) | T1 | `ep-bearer` + `at-hook-stub-a` (not subscribed): (a) valid token; (b) wrong token; (c) no token | (a) 404 (identical body to unknown Endpoint); (b), (c): 401 — authentication (4a) precedes the subscription check (4b) (proposed by design; 08 `ORDER_404_401` = `401`; I-46 resolved) | 04 §3.17 steps 4a/4b; FR-179; 08 I-23; AC-ENDPOINT-17 (cause) |
| IT-PROXY-40 | Bearer-token authentication (new r2–r5; ← IT-PROXY-15) | T1 + T3 | `ep-bearer` with `Authorization: Bearer <ep-bearer-token>`; the token of `ep-bearer-2`; no header; `Basic`; token in a query parameter | 200; 401; 401; 401; 401 (query never accepted); no upstream call for 401s; `Authorization` stripped before forwarding | FR-172, FR-173; P2; AC-ENDPOINT-12/16 (cause) |
| IT-PROXY-41 | Bearer token rotation (new r2–r5) | T3 | E15 rotate `ep-bearer-token` (a) with overlap 60 s, (b) without | (a) old and new accepted during overlap, old 401 after; (b) old 401 after propagation (≤ `Tc_rotate`), new 200; no proxy restart; table hash unchanged | FR-176; UC-14; Q-13; AC-ENDPOINT-24 (cause) |
| IT-PROXY-42 | Open Endpoint (new r2–r5) | T1 + T3 | `ep-open` without any credential; with a random `Authorization`; `openEndpointRateLimitPerMinute` 0 (default) and 5 | 200 for both (no authentication; the header is stripped, I-51); with limit 5: 6th request per source within 60 s → 429; limit 0 → unlimited | FR-172; D-Q-37; AC-ENDPOINT-13/28 (cause) |
| IT-PROXY-43 | Full status-order matrix (new r2–r5; *Revised 2026-12-10 r6*) | T1 | table-driven over every combination of {path: <2 segments / unknown Endpoint / disabled / wrong side / ok} × {body: ok / too large} × {auth: ok / bad} × {route: subscribed / not} × {body form: JSON-RPC A2A / other / invalid JSON} × {method: POST / GET}, for each type | first failing check wins in the order **404 (step 1/2) → 413 → 401 → 404 (4b)**; `open` never yields 401; problem bodies minimal; zero upstream calls for every proxy non-2xx; every request passing all four checks is forwarded regardless of body form and method (the proxy produces no 400/405). *(Mode dimension and proxy 400 `modeNotAllowedForEndpointType` / 405 `methodNotAllowed`: Withdrawn (2026-12-10 r6: agentgateway policy — caller-visible order incl. the 400: IT-IGW-10).)* | 04 §3.17 steps 1–5, §4.3.5; 06 §6.4; FR-179 |
| IT-PROXY-44 | Webhook mode enforcement (new r2–r5) | — | — | **Withdrawn (2026-12-10 r6: mode enforcement is the generated agentgateway webhook policy, `00` §18.3, 04 §4.2.16; re-homed: IT-IPG-02 (golden), IT-IGW-03 (400 for every A2A 1.0 method, incl. `SendMessage` with `returnImmediately`, `06` I-06-27), IT-IGW-08 (non-POST); fallback: Conditional (D-Q-39) IT-PROXY-54, IT-MODE)** | — |
| IT-PROXY-45 | Webhook → 202 with task id; accept-timeout fallback (new r2–r5) | — | — | **Withdrawn (2026-12-10 r6: the `202 {taskId}` is shaped by the agentgateway webhook policy — re-homed to IT-IGW-04 (incl. the p95 ≤ 2 s bound of NFR-044 and the record of kagent's path, SP-32 / V-25); the accept timeout with a proxy-generated delivery id is not expressible in agentgateway (GAP-38): Conditional (D-Q-39) IT-PROXY-53)** | — |
| IT-PROXY-46 | Verbatim path and query pass-through (new r2–r5; *Revised 2026-12-10 r6*) | T1 + T3 | targets of AC-ENDPOINT-15: `/ep-open/review-alpha/tasks/42?x=1&y=2`; `/ep-bearer/review-alpha/a%2Fb/%7Euser/x;y?q=a%20b&q=c&empty=&Z=1`; `POST /ep-open/review-beta/deep/path/`; `/ep-open/review-alpha/.well-known/agent-card.json?v=1`; base-path variant; same on `ep-hook` | T1: `fake-a2a` raw request target = `/<e>/<a><rest>?<query>` byte for byte (no decoding, re-encoding, reordering, de-duplication or trailing-slash change) for every type; T3: the access log of `adc-ingress` (agentgateway) shows the same raw target — the rest of the path and the query **reach agentgateway** (`00` §18.3); what agentgateway forwards to kagent (no rest, no query): IT-IGW-01. *(Expectation "`agent-recorder` records `/agents/adc-runtime/<a><rest>` and the query": Withdrawn (2026-12-10 r6: agentgateway drops them, `06` §6.3, V-30).)* | FR-187; 06 §6.3; V-24 (SP-31); AC-ENDPOINT-15 (cause) |
| IT-PROXY-47 | kagent behaviour for remainders (characterisation) | — | — | **Withdrawn (2026-12-10 r6: remainders and queries never reach kagent — GAP-34 resolved, `00` §18.3; re-homed to IT-IGW-01 (kagent receives the bare path))** | — |
| IT-PROXY-48 | Endpoint Credential missing (new r2–r5) | T1 | Secret `adc-cred-ep-bearer-token` deleted after the table was loaded | `ep-bearer` → 503 `unavailable`; other Endpoints unaffected; P5 reports a stale per-Endpoint hash for `ep-bearer` (Endpoint `ProxyConfigLoaded=False`) | 04 §3.17 failure modes; I-48 |
| IT-PROXY-49 | Disabled Endpoint (new r2–r5) | T1 + T3 | subscribe `at-beta` to `ep-off`; call it on both sides; then enable `ep-off` (internal) and call; disable again | 404 while disabled (identical to unknown); after enable: served within `Tc_sync + Tc_reload`; after disable: 404 again; subscriptions kept throughout | FR-174; UC-20; AC-ENDPOINT-07 (cause) |
| IT-PROXY-50 | P5 status (new r2–r5) | T1 + T3 | GET `:9090/status` from `adc-controller` and from another Pod; through a side ingress | `{hash, endpoints: {<e>: <hash>}}` equal to the loaded table; reachable only from `adc-controller` (NetworkPolicy); not routed on any side | P5; FR-181; 06 §8 |
| IT-PROXY-51 | Ops paths not on side listeners (new r2–r5) | T1 | `/healthz`, `/readyz`, `/metrics`, `/status` on ports 8080 and 8081 (with and without base path) | 404 (treated as Endpoint names, which are reserved, DM-INV-39); served only on 9090 | DM-INV-39; P4 |
| IT-PROXY-52 | **Conditional (D-Q-39)** — proxy-side delivery-id dedupe (new r6; ← IT-PROXY-03, -34) | T1 + T3 (`fallback:dq39`) | only if D-Q-39 selects the fallback: same body + `deliveryIdHeader` (`X-GitHub-Delivery`) twice within `inbound.proxy.webhook.dedupeWindow` (10 min); again after 11 min; same id on another Endpoint; 2 proxy replicas | first 202; second: no upstream call, 202 with the original `taskId`; after the window dispatched; Endpoints independent; per-replica cache (at-least-once across replicas, D-Q-38) | D-Q-39; 06 I-06-26; 09 A-21 |
| IT-PROXY-53 | **Conditional (D-Q-39)** — accept timeout (new r6; ← IT-PROXY-45) | T1 + T3 (`fallback:dq39`) | only if D-Q-39 selects the fallback: `fake-a2a` / kagent returns the Task only after 30 s | after `inbound.proxy.webhook.acceptTimeout` (5 s) 202 with a proxy-generated delivery id; the call completes in the background | D-Q-39; 06 I-06-26; 09 A-02 |
| IT-PROXY-54 | **Conditional (D-Q-39)** — proxy-side mode enforcement and conversion end to end (new r6; ← IT-PROXY-07, -44) | T1 + T3 (`fallback:dq39`) | only if D-Q-39 selects the fallback: the IT-IGW-03/04 cases sent through the proxy with the fallback enabled | same caller-visible results as IT-IGW-03/04 (`400 modeNotAllowedForEndpointType` for every A2A 1.0 JSON-RPC body, conversion to `SendMessage` + `returnImmediately`, `202 {taskId}`), produced by the proxy (`ModeClassifier`, `WebhookConverter`; IT-MODE, IT-WCONV); C7 then generates **no** `<a>-ep-<e>-webhook` policy (no double conversion) | D-Q-39; 06 I-06-26; FR-186 |
| IT-PROXY-55 | No body parsing, body forwarded unchanged (new r6) | T0 (static) + T1 | (a) static: the proxy binary's packages import no A2A package and decode no request body (`go/analysis` check: no `json.Unmarshal`/`json.NewDecoder` on `http.Request.Body`; JSON only in the table loader and problem writer); (b) T1 with a parser spy: per type, bodies = A2A 1.0 JSON-RPC (`SendMessage`, `SendStreamingMessage`, `GetTask`, `CancelTask`, push-notification-config methods), invalid JSON, binary, empty, 1 MiB | (a) check passes; (b) spy never called; every authenticated, subscribed request is forwarded with a byte-identical body — on `ep-hook` also signed JSON-RPC bodies (the `400` comes from agentgateway, IT-IGW-03) | 04 §3.17 ("parses no JSON"), §2 (C17 libraries); `00` §18.3; ASM-01 |
| IT-PROXY-56 | Header stripping and keep list per type (new r6) | T1 | per type, request with `Authorization` (bearer, duplicate, mixed case), `Proxy-Authorization`, `Cookie`, the Endpoint's signature header (default and custom `signature.header`), `X-User-Id`, `X-Forwarded-User`, a forged JWT in `inbound.proxy.identityHeader`, plus `traceparent`, `baggage`, `A2A-Version: 1.0`, `Content-Type`, `Accept`, `X-GitHub-Event`, `X-GitHub-Delivery`, `X-Other` | upstream request: all authentication and client identity headers absent; exactly one identity header with the proxy JWT; `X-ADC-Endpoint-Type: <type>` added; `traceparent`, `baggage`, `A2A-Version`, `Content-Type`, `Accept` kept; for `ep-hook` the headers of `forwardHeaders` (= `payload.includeHeaders`) kept for the agentgateway webhook policy; canaries of token and secret absent from the `fake-a2a` record | FR-191 (A-05 accepted); 04 §3.17 step 5, §4.2.14 HeaderFilter; DM-INV-42; T-10 |
| IT-PROXY-57 | Rest-of-path and query verbatim (property, new r6) | T1 (`rapid`) | random `<rest>` and query strings (percent-encoded bytes incl. `%2F`, `%00`, non-ASCII, `;`, `+`, repeated and empty keys, trailing `/`, `?` with empty query, very long query up to the header limit) on each type and side, with and without base path | upstream raw target = `/<e>/<a>` + `<rest>` + (`?` + query when present) byte for byte; authentication and subscription decisions independent of `<rest>` and query | FR-187; `00` §18.3; IT-RT-07 |
| IT-PROXY-58 | 1 MiB limit precedes authentication on every type (new r6) | T1 | `open`, `bearer-token` with a wrong token, `webhook` with a wrong signature — each with 1 MiB + 1 B; routing table with `maxBodyBytes` 2 MiB (hand-crafted) | 413 for all three (step 3 before 4a: the oversize body is never authenticated); the hand-crafted table is rejected by the loader (IT-RT-12), previous table keeps serving | 04 §3.17 steps 3–4a; FR-190; DM-INV-40; `00` §18.8 |
| IT-PROXY-59 | One vs two proxy instances (new r6) | T1 (two in-process instances) + T3 (standard; variant I2) | standard: one instance `adc-inbound` (ports 8080/8081/9090) serving both sides; variant I2: `adc-inbound-internal` (internal, 8080) and `adc-inbound-external` (external, 8081) with the shared table; call `ep-bearer` on each side; call an internal-only Endpoint on the external instance; scale the external instance to 0 | standard: both sides served by one Deployment; I2: each instance loads only its side's entries (`sides.<side>.instance`), the other side's paths → 404 (no such port); P5 of each instance reports the per-Endpoint hashes of its sides and `ep-bearer` is `ProxyConfigLoaded=True` only when **both** instances report its hash; scaling the external instance to 0 affects only the external side (internal calls 200, external 503 at the ingress); `adc_inbound_config_info{instance}` per instance | `00` §18.3; FR-188; 04 §3.17 instances, §4.2.14 `SideConf.Instance`; 06 §6.1 |
| IT-PROXY-60 | Statuses behind the proxy passed through unchanged (new r6) | T1 | `fake-a2a` scripted as agentgateway: `400 {"error":"modeNotAllowedForEndpointType"}`, `202 {"taskId":"t"}`, `404` empty, `405`, `429` with `Retry-After`, JSON-RPC error with 200, SSE | caller receives status, headers (except hop-by-hop) and body byte for byte; the proxy never rewrites them into `application/problem+json` and never adds `reason`; outcome `forwarded` with the upstream status recorded | 04 §4.3.5 (origin column); 04 §3.17 step 5 |

### 3.9.2 Side ingress, DNS and edge — IT-EDGE (new 2026-12-10 r2–r5)

Harness: T3 with the side Gateways `adc-internal` (internal) and `adc-edge` (external), external-dns
(RFC2136 provider) pointed at `stub-dns` (08 §3.3), cert-manager test CA; Endpoints per 08 §4.

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-EDGE-01 | End to end per side (*Revised 2026-12-10 r6*) | T3 (standard; variant I2) | `ep-bearer` (both sides): bearer `SendMessage` to `https://agents.int.adc.test/ep-bearer/at-beta-stub-a` and `https://agents.adc.test/ep-bearer/at-beta-stub-a` | 200 on both; the proxy saw side `internal` and `external` respectively (span attrs `adc.inbound.side`, `adc.inbound.instance` = `adc-inbound`, or in I2 `adc-inbound-internal` / `adc-inbound-external`); Endpoint `IngressReady=True`, `DNSReady=True` | FR-174, FR-176, FR-188; AC-ENDPOINT-06 (cause) |
| IT-EDGE-02 | DNS records via external-dns | T3 | create `ep-bearer` and `ep-hook` (both sides); query `stub-dns` | exactly one record per side hostname (`agents.int.adc.test`, `agents.adc.test`), not per Endpoint; records appear within `Tc_edge`; Endpoint `status.sides[].dnsState: Ready` | GAP-33; V-26 (SP-29); D-Q-34 |
| IT-EDGE-03 | Disable and delete keep shared DNS | T3 | disable `ep-hook`; delete `ep-bearer-2` | their ingress routes are gone (404 at the ingress); DNS records remain while any Endpoint uses the side hostname; records removed when the last route of a side is gone (external-dns ownership TXT) | GAP-33; FR-174, FR-183 |
| IT-EDGE-04 | Side not configured | T3 (variant X: external base unset) | E39 with `external: true`; Endpoint with `external: true` via git | 422 `ExternalBaseUrlNotConfigured`; via git: `IngressReady=False, ExternalBaseUrlNotConfigured`, no external route | DM-INV-37; FR-141 |
| IT-EDGE-05 | Internal side without chart ingress | T3 (variant N) | `inbound.internal.ingress.create=false`; internal base URL = `http://adc-inbound.adc-system.svc:8080` | calls to the internal base reach the proxy directly; no `adc-ep-*-internal` route; `DNSReady` `NotManaged` | D-Q-35; 06 I-06-22 |
| IT-EDGE-06 | SSE through each side ingress | T3 | `SendStreamingMessage` via both side Gateways (and the variant with an HTTP/1.1-only edge) | first event < 500 ms after upstream; no buffering by the ingress; connection survives 120 s of heartbeat-only stream | GAP-30; V-27 (SP-30) |
| IT-EDGE-07 | Body limit at the edge | T3 | 1 MiB + 1 B webhook via `adc-edge` | 413 from the proxy (edge limit ≥ proxy limit, documented); never a silent truncation | 04 §3.17 step 3; AC-ENDPOINT-26 (cause) |
| IT-EDGE-08 | TLS and host routing | T3 | wrong `Host` for a side; plain HTTP on the external side | 404 at the ingress; redirect/deny per Gateway config; the proxy never sees the request | 06 §6.2; NFR-003 |

### 3.9.3 agentgateway inbound processing with real traffic — IT-IGW (new 2026-12-10 r6)

Harness: T3 as IT-PROXY (side ingress → proxy → `adc-ingress` → kagent A2A), standard install
and install variant **R** (`agent-recorder` as the A2A backend of `adc-kagent-a2a`, recording
the request **after** agentgateway's rewrite and policies); the `adc-ingress` access log
(raw request target) is read from the collector file export. The objects under test are the
ones C7 generates through the `InboundPolicyGenerator` (IT-IPG, IT-RAG-47/48): the rule rewrite
(`ReplaceFullPath`) plus `<a>-inbound-rewrite` on every rule, and `<a>-ep-<e>-webhook` on
`webhook` rules. Re-homes the agentgateway side of the withdrawn IT-PROXY-07/19 (remainder
part)/20/44/45/47 and IT-MODE / IT-WCONV. Expected results that depend on V-30 / V-32 are fixed
by SP-36 / SP-35; if a spike fails, the D-Q-39 fallback or the documented V-30 deviation
applies (rows parameterised). Requests carry `A2A-Version: 1.0` unless stated.

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-IGW-01 | Rewrite drops extra path and query (V-30) | T3 (variant R) | through the proxy: `POST /ep-bearer/at-beta-stub-a/tasks/42?x=1&y=2`, `/ep-open/at-beta-stub-a/a%2Fb/x;y?q=a%20b&q=c`, `/ep-open/at-beta-stub-a/` and the bare URL; same on `ep-hook` with a signed delivery | `adc-ingress` access log shows each raw target byte for byte (IT-PROXY-46); `agent-recorder` receives **exactly** `POST /agents/adc-runtime/at-beta-stub-a` (resp. `…/at-hook-stub-a`) — no remainder, no `?`, no query — with the body unchanged (open/bearer) or converted (webhook); V-30 fallback (documented deviation): the query reaches the recorder and the row records it | `00` §18.3; 06 §6.3; V-24, V-30 (SP-31, SP-36); FR-187; AC-ENDPOINT-15 (cause) |
| IT-IGW-02 | `open` / `bearer-token`: A2A 1.0 forms pass unchanged | T3 (variant R; standard for the kagent answer) | on `ep-bearer` and `ep-open`: `SendMessage`; `SendMessage` with `configuration.returnImmediately: true`; `SendStreamingMessage`; `GetTask`; `CancelTask`; `CreateTaskPushNotificationConfig`, `GetTaskPushNotificationConfig`, `ListTaskPushNotificationConfigs`, `DeleteTaskPushNotificationConfig`; a non-JSON body | recorder receives each body byte-identical with `A2A-Version: 1.0`, `Content-Type` unchanged; no webhook policy applies; standard install: kagent answers per form (sync result, Task returned immediately, SSE stream, task state, cancellation, push config) — passed through to the caller unchanged; the non-JSON body yields kagent's JSON-RPC error unchanged | 06 §6.4 table; FR-180, FR-186, FR-189; `00` §17, §18.9; V-25 (SP-32) |
| IT-IGW-03 | `webhook`: A2A JSON-RPC bodies refused (mode enforcement) | T3 (variant R) | on `ep-hook` with a **valid** signature: JSON-RPC 2.0 bodies with each A2A 1.0 method of IT-IGW-02 (incl. `SendMessage` with `configuration.returnImmediately: true` and with `configuration.taskPushNotificationConfig.url`) and `ListTasks`, `SubscribeToTask`, `GetExtendedAgentCard` | `400` with `Content-Type: application/json` and body `{"error":"modeNotAllowedForEndpointType"}` produced by agentgateway (`directResponse`); recorder receives nothing; the proxy logged outcome `forwarded` (it does not classify) | `00` §17, §18.4; 06 §6.4, I-06-27; FR-186; V-32 (SP-35); AC-ENDPOINT-14 (cause) |
| IT-IGW-04 | `webhook`: conversion and `202 {taskId}` | T3 (variant R; standard) | `ep-hook` `payload {preamble: "PR event", includeHeaders: [X-GitHub-Event, X-GitHub-Delivery]}`; `hook-sender valid` with a GitHub push body; variant R: recorder answers a Task `t-123`; standard: real kagent with `stub-llm #script:echo-input` | recorder receives one `POST /agents/adc-runtime/at-hook-stub-a` with `Content-Type: application/json`, `A2A-Version: 1.0` and a JSON-RPC 2.0 `SendMessage`: `params.configuration.returnImmediately: true`, one `ROLE_USER` message whose text is the preamble, `X-GitHub-Event: push` and `X-GitHub-Delivery: <id>` lines, then the raw body byte for byte; the caller receives `202` with body `{"taskId":"t-123"}`; standard: `202 {taskId}` within p95 ≤ 2 s (NFR-044), the task id is a kagent task of `at-hook-stub-a` and `stub-llm` receives the message text in the agent's first inference request; which kagent path answers (accepted task or not) is recorded (V-25) | 04 §4.2.16; 06 §6.4; FR-172, FR-180; GAP-35, GAP-38; V-32 (SP-35); NFR-044; AC-ENDPOINT-10 (cause) |
| IT-IGW-05 | Conversion edge cases | T3 (variant R) | signed deliveries with: body containing `"`, `\`, newlines and `{{`; form-encoded body; empty body; non-UTF-8 bytes; exactly 1 MiB; a listed header absent from the request; a header sent twice | text part reproduces the body (escaping only as JSON requires); absent header → empty value line (06 §6.4 `default(…, "")`); repeated header → behaviour recorded; non-UTF-8 → behaviour recorded by SP-35 (lossy replacement or 400; parameterised); 1 MiB body converted completely (agentgateway buffer ≥ 1 MiB) | 06 §6.4 "not verified"; V-32 (SP-35); DM-INV-40 |
| IT-IGW-06 | JSON-RPC errors are not turned into 202 | T3 (variant R) | recorder scripted to answer the converted `SendMessage` with a JSON-RPC error (`-32603`) and with HTTP 503 | caller receives the error unchanged (no `202`, no `taskId`); 503 passed through by agentgateway and the proxy | 04 §4.2.16 (response guarded by `has(result)`); 06 §6.4 |
| IT-IGW-07 | Redelivery creates a new task (no dedupe in the MVP) | T3 (standard) | the same signed delivery with the same `X-GitHub-Delivery` sent twice within 1 min | two `202` with **different** `taskId`s; two `SendMessage` at kagent; no proxy dedupe metric. In a D-Q-39 fallback install this row is replaced by Conditional IT-PROXY-52 | 06 GAP-38; 04 D-Q-39, I-34; `00` §18.3 |
| IT-IGW-08 | Non-POST and the agent card | T3 (standard) | `GET`, `PUT`, `DELETE` on `ep-hook`, `ep-bearer`, `ep-open` URLs (bare and with `/.well-known/agent-card.json`), each authenticated so the proxy forwards | `webhook`: `405` with `Allow: POST` and body `{"error":"methodNotAllowed"}` from the webhook policy (06 I-06-29; 04 I-32 resolved); `open` / `bearer-token`: `404` from agentgateway (rules are POST-only; card not routed in the MVP, D-Q-42); nothing reaches kagent | 06 §6.3, §6.6, I-06-23, I-06-29; FR-179, FR-189; 04 I-32, I-33 |
| IT-IGW-09 | Policies follow subscriptions, type and enablement | T3 | subscribe `at-beta` to `ep-hook`; change `ep-hook`'s preamble; change `ep-hook2` (test Endpoint) from `webhook` to `bearer-token`; unsubscribe; disable `ep-hook` | each change effective at agentgateway within `Tc_sync + Tc_route`: new rule + webhook policy (deliveries converted); new preamble in the next converted message; after the type change bodies pass unchanged and non-POST → 404; after unsubscribe/disable the rule is gone — a request reaching `adc-ingress` for the pair (test pod with a NetworkPolicy exception) → 404 (defence in depth behind the proxy) | 06 §6.3; FR-177, FR-178, FR-181 |
| IT-IGW-10 | Caller-visible order across proxy and agentgateway | T3 | on `ep-hook`: JSON-RPC body unsigned; signed but > 1 MiB; signed, not subscribed (`at-beta-stub-a`); signed and subscribed; `GET` signed and subscribed | `401` (proxy); `413` (proxy); `404` (proxy); `400 modeNotAllowedForEndpointType` (agentgateway); `405` (agentgateway) — overall order 404 → 413 → 401 → 404 → 400/405 as before r6 (04 I-29) | 04 §3.17, §4.3.5; 06 §6.4; FR-179; I-29 |
| IT-IGW-11 | What reaches kagent: headers and identity | T3 (variant R) | calls on each type with `traceparent`, `baggage`, forged identity headers, `Authorization`, the signature header and `X-GitHub-Event` | recorder sees the identity JWT (`sub: endpoint:<e>`), `traceparent` (same trace id as the caller), `A2A-Version: 1.0`; no `Authorization` (other than the identity header if `inbound.proxy.identityHeader` is `Authorization`), no signature header, no `Cookie`, no forged identity; for webhooks the `includeHeaders` values appear only as message lines | FR-191; DM-INV-42; 06 §6.4 identity; GAP-18 |
| IT-IGW-12 | A2A 1.0 sweep (static) | T0 (static check in S0) | scan `test/fixtures/**`, goldens, stubs' scripts (`a2a-caller`, `hook-sender`, `agent-recorder`), the generator, `api/openapi.yaml` examples, UI request-form hints and this repository's docs examples | only A2A 1.0 names occur (`SendMessage`, `SendStreamingMessage`, `GetTask`, `ListTasks`, `CancelTask`, `SubscribeToTask`, `GetExtendedAgentCard`, `Create/Get/List/DeleteTaskPushNotificationConfig(s)`, `configuration.returnImmediately`, `configuration.taskPushNotificationConfig`, `ROLE_USER`/`ROLE_AGENT`); every request fixture sets `A2A-Version: 1.0`; any v0.3 name (`message/send`, `message/stream`, `tasks/get`, `tasks/cancel`, `tasks/pushNotificationConfig/*`, `tasks/resubscribe`, `blocking`) fails the build | `00` §18.9; 06 I-06-28; 04 I-26 |

### 3.10 Connector Catalog (each MVP connector) — IT-CC — Withdrawn

All rows **Withdrawn (2026-12-10 r2–r5: the Connector catalog is withdrawn — admins create
Connections and GitRepositories directly, `00` §14.2; E25–E27 and AC-CAT withdrawn)**. Egress
behaviour of concrete origins is covered generically by IT-EGW and IT-RAG-09…12.

| ID | Former purpose | Now covered by |
|---|---|---|
| IT-CC-01 | GitHub `ro-api` | — (access modes withdrawn; GitRepository bindings: IT-RAG-12) |
| IT-CC-02 | GitHub `ro-git` | — (IT-RAG-12) |
| IT-CC-03 | GitHub `rw-branch` | — (branch convention withdrawn; IT-PRS-12) |
| IT-CC-04 | GitHub Actions | — |
| IT-CC-05 | EKS read-only | — |
| IT-CC-06 | GitHub Issues | — |
| IT-CC-07 | Observability multi-origin | IT-RAG-10 |
| IT-CC-08 | Elasticsearch per index | — |
| IT-CC-09 | SonarQube | — |
| IT-CC-10 | Nexus | IT-EGW-09 (basic-auth injection) |
| IT-CC-11 | GHCR read-only | — |
| IT-CC-12 | AWS SigV4 | — (SP-06 / GAP-19 still apply to any SigV4 Connection) |
| IT-CC-13 | Template upgrade | — |
### 3.11 PromptRenderer (C13) integration — IT-PRS

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-PRS-01 | Ordering | T1 | E18 with chain `[p-style, inline A, p-base, inline B]` | segments in exactly that order, separated by `"\n\n"`; then generated sections (connections, then one per GitRepository in Worker order) | FR-062, FR-063 |
| IT-PRS-02 | Inline text annotation | T1 | same | inline segments named `inline[1]`, `inline[3]` (1-based per 06 §5.1 key `inline-<i>`); source `inline` | FR-065 |
| IT-PRS-03 | Template escaping end-to-end | T2 + T3 | Worker with `p-template-literal` and inline `{{ .Values }} {{include "x/y"}}` | E18 text contains the literal bytes; generated `systemPrompt` contains include lines only (regex `^(\{\{include "[a-z0-9-]+/[a-z0-9.-]+"\}\})?$` per line); T3: `stub-llm #script:echo-system` returns the literal bytes unchanged | FR-063; I-05 (04); 08 I-15; AC-PROMPT-10 (cause) |
| IT-PRS-04 | Generated-section injection safety (*Revised 2026-12-10 r2–r5*) | T1 | GitRepository or Connection description containing `{{`, backticks, newline + `## Fake section` | rendered as inert text inside its section (description); URLs validated by pattern | 06 §5.2 |
| IT-PRS-05 | Include limit (*Revised 2026-12-10 r2–r5*) | T1 + T2 | default template `adc-default-kagent` with D = 0 and a variant with D = 2: Worker with `18 − D` distinct Prompts, +1, and limit+5 duplicates of one Prompt | accepted at `18 − D`; 422 with adapter capability message at `19 − D`; duplicates do not count | DM-INV-21; `Capabilities().MaxDistinctPromptRefs` |
| IT-PRS-06 | Preview equals deployed | T2 | for each `test/fixtures/prompts/*.input.yaml`: E18 output vs resolving the generated `systemPrompt` includes against the generated ConfigMaps | byte-identical; SHA-256 equals `Worker.status.renderedPromptHash` | FR-065; 04 C13 |
| IT-PRS-07 | Whitespace normalisation | T1 + T2 | Prompt text with trailing newlines, CRLF, leading BOM, NUL | identical normalisation in preview and ConfigMap (trailing newlines trimmed; CRLF preserved; NUL rejected) | 06 §3.3 |
| IT-PRS-08 | Per-model branch prefix | — | — | **Withdrawn (2026-12-10 r2–r5: the `kagent/<worker>/<model>/` branch convention is withdrawn, `00` §14.2; FR-113 revised — re-homed to IT-PRS-12)** | — |
| IT-PRS-09 | Preview latency | T1 | 256 KiB chain via E18 | p95 server time ≤ 100 ms (UI debounce 150 ms → NFR-045 budget) | NFR-045 |
| IT-PRS-10 | Tool-neutral generated sections (*Revised 2026-12-10 r2–r5*) | T1 | Worker with a GitRepository and an API Connection | connections section describes base URL, allowed paths and `curl`/`jq`/`git` usage generically; no harness-specific tool names; mentions that `curl`, `jq` and `git` are available in the harness image (`00` §15.5) | FR-112; GAP-27; SP-21; AC-GITREPO-13 (cause) |
| IT-PRS-11 | rw-branch convention text | — | — | **Withdrawn (2026-12-10 r2–r5: access modes and branch convention withdrawn, `00` §14.3; AC-GITREPO-12 withdrawn — re-homed to IT-PRS-12)** | — |
| IT-PRS-12 | No branch convention or access-mode text (new r2–r5; ← IT-PRS-08/11) | T1 | Worker with two GitRepositories (one with a write-capable token) | each GitRepository section: clone URL through the gateway and Credential-independent usage text; no branch prefix, no `kagent/` path, no mode wording; same text in preview and deployed `adc-worker-<w>` (IT-PRS-06) | FR-112, FR-113; `00` §14.3 |

### 3.12 Telemetry (C15) — IT-TEL

Harness: T1 with in-memory exporters; T3 with the collector file exporter (all signals).

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-TEL-01 | Mutation span tree | T1 | PUT Worker | `HTTP PUT /api/v1/workers/{name}` → `adc.api.mutation` → `adc.authz.decide`, `adc.validate`, `adc.gitops.commit`, `adc.audit.record`, `adc.argocd.refresh`; attrs `adc.kind`, `adc.name`, `adc.commit.sha`, `adc.authz.allowed`; `enduser.pseudo_id` = 16-hex HMAC, raw subject absent from all attributes | 04 C2 telemetry, §8.2 |
| IT-TEL-02 | Invocation spans | — | — | **Withdrawn (2026-12-10: no console invocation; call-path spans are tested in IT-TEL-14 and IT-PROXY-33)** | — |
| IT-TEL-03 | Inbound spans (*Revised 2026-12-10 r6*) | T1 | valid and invalid webhook on `ep-hook`; bearer call on `ep-bearer` | `adc.inbound.request` (attrs `adc.endpoint`, `adc.endpoint.type`, `adc.inbound.side`, `adc.inbound.instance`, outcome) with children `adc.inbound.authenticate` and client span `adc.inbound.forward`; emitted by `adc-inbound-proxy`. *(`adc.inbound.mode` and `adc.inbound.webhook.convert`: Withdrawn (2026-12-10 r6: the proxy does not classify or convert).)* | 04 §3.17 telemetry |
| IT-TEL-04 | Controller spans (*Revised 2026-12-10 r2–r5*) | T2 | reconcile Worker and Endpoint | `adc.reconcile` → `adc.storage.status.put`, `adc.adapter.apply` (attrs `adc.runtime=kagent`, sub-reconciler, runtime agent), `adc.adapter.apply_endpoint`, `adc.adapter.apply_inbound` | 04 C6/C7 telemetry |
| IT-TEL-05 | Trace continuity caller → proxy → kagent → agentgateway → origin (*Revised 2026-12-10 r6*) | T3 | `a2a-caller` with `traceparent` calls `at-beta-stub-a` via `https://agents.int.adc.test/ep-bearer/…`; `stub-llm #script:http GET echo-a-items /items/1` | one trace id shared by: side ingress span (if emitted), proxy `adc.inbound.request`, `adc-ingress` span, kagent agent spans, egress route span and the `traceparent` recorded by `echo-origin`; parent/child links unbroken (SP-11); inference to `stub-llm` is a kagent client span directly to the Model endpoint (never through agentgateway, `00` §18.2) | FR-151; G-6; AC-OBS-01 (cause) |
| IT-TEL-06 | Webhook → kagent continuity (*Revised 2026-12-10 r6*) | T3 | `hook-sender valid` with `traceparent` to `ep-hook` via `adc-edge` | proxy span continues the incoming trace (or the `adc-edge` span); the request converted by agentgateway keeps `traceparent` (header not touched by the webhook policy); `adc-ingress` and kagent spans are children; the `202` body is `{taskId}` only. *(`traceId` in the 202 body: Withdrawn (2026-12-10 r6: the `202` is shaped by agentgateway, 04 §4.3.5).)* | FR-151; FR-180; V-32 |
| IT-TEL-07 | Async push link | — | — | **Withdrawn (2026-12-10: no console push callbacks)** | — |
| IT-TEL-08 | Metrics exported (*Revised 2026-12-10*) | T1 + T3 | exercise all flows | every metric of 04 §8.3 present with documented labels (console, controller, proxy) in Prometheus remote-write capture; `/metrics` reachable on :9090 in-cluster only (not via `adc-edge`) | FR-153; NFR-021 |
| IT-TEL-09 | Cardinality rule and token usage (*Revised 2026-12-10 r2–r5*) | T1 + T3 | scan all metric label values; 10 agent calls | no IdP subject, caller identity, task id, trace id, delivery id, source IP or free text in labels (Endpoint name is a bounded label); token usage per Model/Runtime Agent from kagent telemetry where available (best effort, GAP-21, SP-08) | §8.3 cardinality rule; FR-153 |
| IT-TEL-10 | Log schema and correlation | T1 + T3 | sample logs | required fields present; `trace_id`/`span_id` match the active span; audit events routed to Loki stream `audit` (collector routing) | FR-152, FR-162; §8.4 |
| IT-TEL-11 | No secrets in telemetry (*Revised 2026-12-10 r2–r5*) | T3 | after the full T3 run: canary scan of the collector file export (traces, metrics, logs), Pod logs, Kubernetes Events | zero matches; redaction hook drops attributes matching the secret key regex; HTTP access logs contain no bodies for `/credentials/*/value*` and Endpoint paths; bearer tokens, webhook signatures and identity JWTs never logged | FR-155; NFR-001; T-04 |
| IT-TEL-12 | Content capture policy | T1 | prompt 10 KiB | logs contain no prompt/response text; spans contain ≤ 4 KiB truncated text when `contentCapture.spans=true`, none when false | FR-155, Q-21 |
| IT-TEL-13 | Parent-based sampling | T1 | incoming `traceparent` with sampled=0 / =1; ratio 0.2 | honours parent decision; root sampling ≈ ratio over 10 000 roots | 04 C15 |
| IT-TEL-14 | Proxy spans and metrics (*Revised 2026-12-10 r6*) | T1 + T3 | one call per Endpoint type and side, one rejected call per proxy status (401, 404, 413, 429, 503) | span attributes per 04 §3.17; metrics `adc_inbound_requests_total{instance,side,endpoint,endpoint_type,outcome}`, `adc_inbound_request_duration_seconds`, `adc_inbound_stream_ttfb_seconds`, `adc_inbound_auth_failures_total`, `adc_inbound_config_info{instance,hash}`; withdrawn `adc_inbound_routes_generation`, `listener`/`kind`/`mode` labels and (r6) `adc_inbound_webhook_duplicates_total` absent | 04 §3.17, §8.3; FR-153 |
| IT-TEL-15 | LLM route telemetry | — | — | **Withdrawn (2026-12-10 r2–r5: per-Model LLM route withdrawn, `00` §14.2; token usage best effort via IT-TEL-09)** | — |
| IT-TEL-16 | Change-id correlation (new) | T2 | mutation → reconcile | reconcile span has a span link (or attribute `adc.change_id`) matching the commit trailer `Console-Change-Id` and the mutation span | §8.1; FR-134 |
| IT-TEL-17 | Status, credential and Endpoint metrics (*Revised 2026-12-10 r2–r5*) | T2 | status writes, reveals, pushes, Endpoint condition changes | `adc_status_writes_total{outcome}`, `adc_credential_operations_total{op,source,outcome}` (no Credential name label if over cardinality budget), Endpoint readiness metric per 04 §8.3 (`IngressReady`/`DNSReady`/`ProxyConfigLoaded`) | 04 §8.3; FR-181 |

### 3.13 UI component tests (C1) — IT-UI

Harness: Playwright Component Testing (React) with MSW handlers built from OpenAPI examples;
each test mounts one screen/component with fixture resources whose `allowedActions` are
produced by running the real PolicyEngine over 08 fixtures at build time
(`test/fixtures/ui/resources/*.json`), so UI and server cannot disagree silently.

| ID | Purpose | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|
| IT-UI-01 | Flag checkboxes next to Save — user | mount each kind's form as `bob` for all 8 flag combinations | three checkboxes "Admin edit", "Admin connect", "Admin relate" adjacent to Save (DOM order and bounding boxes); `disabled` + `aria-disabled="true"` + visible text reason; checked state equals resource flags | inputs §3; UI-3, UI-16 |
| IT-UI-02 | Flag checkboxes — admin (*Revised 2026-12-10 r6*) | as `alice`: create form per kind; edit form; E2 `kindDefaults` of the shipped chart and of variant K | enabled; create pre-set to the **configured** per-kind defaults from E2 (shipped: Model/Connection/GitRepository/Credential/Endpoint adminEdit checked, Worker/Prompt none; variant K: Endpoint and Credential unchecked); toggling sends `flags` (create) or E11 | FR-011, FR-145; UI-3; `00` §18.6 |
| IT-UI-03 | adminConnect items greyed in pickers | Worker form as `bob`: Models picker with `stub-open`, `stub-locked`, `fable`; same for Connections, GitRepositories, Prompts, Credential pickers on an editable Connection | adminConnect items rendered greyed, `aria-disabled`, not selectable by click, keyboard (Space/Enter) or drag; tooltip "Only an admin can attach …"; as `alice` selectable | UI-5; FR-015 |
| IT-UI-04 | Already-attached adminConnect item stays | Worker already containing `fable` as `bob` | `fable` shown selected; removal control enabled only if not adminRelate-protected; saving unchanged list sends it back | UI-5; DM-INV-11 |
| IT-UI-05 | Zero-Model warning (*Revised 2026-12-10*) | Save with empty Models list | dialog text "No Models selected — this Worker will have no runnable agents." with "Save anyway" / "Cancel"; Cancel → no request; Save anyway → POST without extra flag; after save the endpoints panel shows no agents with the same explanation | inputs §4; UC-8; UI-8 |
| IT-UI-06 | UI follows `allowedActions`, not flags | MSW returns a resource whose flags say editable but `allowedActions.update=false` (and vice versa) | UI follows `allowedActions` in both cases | FR-005; 04 C1 |
| IT-UI-07 | Protected associations (*Revised 2026-12-10*) | `at-rel-src` (adminRelate) and `at-beta` containing `p-safety` (adminRelate on the Prompt) as `bob` | `at-rel-src`: lock icon on every contained entry with explanation naming the **container**; add/remove/re-order disabled; `at-beta`: no lock (contained object's adminRelate irrelevant) | UI-6; FR-020; AC-PERM-30 (cause) |
| IT-UI-08 | Denial and conflict rendering | MSW 403 with 3 violations; 409 conflict | all violations listed in human-readable form naming flag and resource; conflict dialog offers reload/diff | UI-14; FR-023 |
| IT-UI-09 | Read-only rendering | `update=false` resource | form read-only with "Only an admin can edit this resource"; Save/Delete hidden or disabled | UI-4 |
| IT-UI-10 | Credential value handling (*Revised 2026-12-10*) | reveal permitted/not permitted for managed and existing entries; generated secret one-time display | masked by default; Reveal only when `revealValue`; auto-hide after 30 s (fake timers); value never in `localStorage`, `sessionStorage`, IndexedDB, URL or console logs (storage inspection) | UI-12; NFR-001 |
| IT-UI-11 | Derived Runtime Agent names | type Worker name and select Models | live list `<worker>-<model>`; > 63 or collision warning from server validation shown inline | UI-7; FR-071/072 |
| IT-UI-12 | Prompt chain editor and preview | add/reorder/remove; type in inline text | E18 called debounced 150 ms; segments annotated (Prompt name / inline / system-generated); duplicate Prompt warning | FR-064, FR-065; UI-7 |
| IT-UI-13 | Invocation panel streaming | — | **Withdrawn (2026-12-10: console has no invocation UI, `00` §13.6; absence tested by IT-UI-21)** | — |
| IT-UI-14 | Accessibility | axe on every form in user and admin variants | zero serious/critical violations; greyed controls have text reasons | UI-16 |
| IT-UI-15 | No runtime terms in UI (*Revised 2026-12-10 r2–r5*) | render all screens with fixture data | no text matching `kagent|agentgateway|ModelConfig|EgressPolicy|HTTPRoute|AgentTemplate` outside sanitised status messages and the read-only platform harness/template panel of E38 (I-42) | NFR-010; AC-NEUT-03 (cause) |
| IT-UI-16 | Endpoint URLs panel on the Worker (*Revised 2026-12-10 r6*) | Worker detail with E37 fixture: 2 agents subscribed to `ep-bearer` (both sides), `ep-hook`, `ep-off`; external base unset variant; one rule not routed | per Runtime Agent and subscribed Endpoint: type, internal URL, external URL or "not exposed", served modes with the A2A 1.0 request form per mode, copy buttons, state badge; `webhook`: "input only — no result retrieval" (`00` §18.4); no card link (card not routed in the MVP, D-Q-42); `ep-off` "disabled"; not-routed shown as warning; note that async results are fetched with `GetTask` on the bare URL (extra path and query are not passed to the agent, `00` §18.3) | UI-17; FR-078, FR-175, FR-186; AC-INVOKE-13/14 (cause) |
| IT-UI-17 | Platform harness and default template read-only (*Revised 2026-12-10 r2–r5*) | Worker form as `bob` and `alice`; E38 fixture | no harness selector for either role; harness name/image and default-template MCP tools/Skills shown read-only for both | FR-077, FR-079; UI-7; AC-WORKER-18 (cause) |
| IT-UI-18 | Write-capable GitRepository reminder (*Revised 2026-12-10 r2–r5*) | GitRepository form (admin) | non-blocking reminder that what agents may do is decided by the Credential's token permissions and provider branch rules (not by the console); no access-mode selector, no branch template | FR-113; `00` §14.3; AC-GITREPO-11 (cause) |
| IT-UI-19 | Model and effort dropdowns (*Revised 2026-12-10 r6*) | Model form with the E45 fixture list (08 §4.1) and `defaults.model.effort` `default`, then `high` | model dropdown lists the E45 entries grouped by provider and labelled with `displayName` (no free-text model id); after choosing `stub-1` the effort dropdown offers only `default`; after `stub-o1`: `default`, `none`, `minimal`, `low`, `medium`, `high`, `xhigh`; switching from `stub-o1`/`high` to `stub-o2` resets effort to `default` with a notice; preselection follows `DefaultEffort`; a server 422 `ModelNotAvailable` / `EffortNotAvailable` is shown on the field; no platform reasoning hint, no `ReasoningDisabledByPlatform` badge | FR-050, FR-054, FR-056; UI-19; `00` §18.1; GAP-01; AC-MODEL-13 (cause) |
| IT-UI-20 | Credential source and overwrite guard (new) | Credential create form: `managed` vs `existing`; existing + value | existing shows store/key/properties fields; entering a value for existing requires the explicit "overwrite existing entry" checkbox (sends `overwriteExisting: true`); pinned version shows value read-only | 02 UI-20; D-Q-24; DM-INV-32; I-32 |
| IT-UI-21 | No invocation UI (new) | crawl every route and menu as admin and user | no invocation panel, chat box, run button or invocation history; no request to withdrawn endpoints (MSW unhandled-request assertion) | `00` §13.6; AC-INVOKE-12 (cause) |
| IT-UI-22 | Endpoint form (new r2–r5; *Revised 2026-12-10 r6*) | create as `alice`: types `open`, `webhook`, `bearer-token`; external base unset variant; E2 `kindDefaults` shipped and variant K | sides pre-ticked from `kindDefaults.endpoint` (shipped: Internal ticked, External unticked; K: both); Credential picker filtered to the matching type and hidden for `open`, listing existing Credentials only; External disabled with reason when no external base; `open` + External shows the warning and requires confirmation; webhook settings (signature header/prefix, delivery-id header, includeHeaders, preamble, payload limit ≤ 1 MiB) only for `webhook`; includeHeaders refuses authentication headers inline (DM-INV-42); reserved/invalid names rejected inline. *("Generate" option / `generateCredential` with one-time value: Withdrawn (2026-12-10 r6: no inline Credential creation, `00` §18.7; absence: IT-UI-29).)* | UI-21; FR-047, FR-170…FR-174; AC-ENDPOINT-18/29 (cause) |
| IT-UI-23 | Endpoint detail page (new r2–r5) | E41/E44 fixtures with sides, DNS states, subscribers, stale proxy hash | per side: base URL, ingress and DNS state; subscribers with URLs and `routed`; `ProxyConfigLoaded` badge; disable/enable action follows `allowedActions.enableDisable`; Delete disabled with "disable instead" hint while subscribers exist | UI-22; FR-175, FR-181, FR-183; AC-ENDPOINT-19/23 (cause) |
| IT-UI-24 | Worker subscription picker (new r2–r5) | Worker form as `bob`: Endpoints `ep-open`, `ep-locked` (adminConnect), `ep-off` (disabled); `at-rel-src` (adminRelate) | `ep-locked` greyed with reason; `ep-off` selectable with "disabled" badge; on `at-rel-src` the list is locked (container's adminRelate); removal of `ep-locked` allowed where the Worker is editable | UI-7; FR-177; AC-ENDPOINT-20/21 (cause) |
| IT-UI-25 | Endpoint permissions in the UI (new r2–r5; *Revised 2026-12-10 r6*) | Endpoints list/detail as `bob` with the shipped defaults and with variant K | shipped: no "New Endpoint" button (configured adminEdit default set); variant K: "New Endpoint" offered; `ep-user` editable (description, sides), `credentialRef` locked on `ep-user-rel`; `ep-bearer` read-only; flags read-only | FR-012, FR-017; UI-3…UI-6; `00` §18.6; AC-ENDPOINT-05/22 (cause) |
| IT-UI-26 | Withdrawn screens absent (new r2–r5) | crawl every route and menu as admin and user | no Connector catalog, no Connection webhook/inbound tab, no Webhook ID field, no GitRepository access-mode selector, no harness profile selector, no reasoning flag hint; no request to E25–E27 (MSW unhandled-request assertion) | `00` §14.1–§14.5 |
| IT-UI-27 | "New" and create defaults follow the configured defaults (new r6) | crawl the list page of every kind as `bob` with E2 `kindDefaults` of the shipped chart, variant K and variant K2 | "New" offered to users exactly for kinds whose configured adminEdit default is unset (shipped: Worker, Prompt; K: Worker, Prompt, Endpoint, Credential; K2: Model, Connection, GitRepository) and the create form preselects every other configured default; no kind-specific UI rule (the same component renders every kind) | UI-3; FR-012, FR-145; `00` §18.6 |
| IT-UI-28 | Prompt size limit (new r6) | Prompt editor and inline chain item with texts of 65 536 B and 65 537 B (multi-byte characters near the end) | byte counter shows `/ 64 KiB` from E2 `limits`; at 65 537 B Save is disabled with the reason; the server 422 `PromptTooLarge` is rendered on the field when forced through MSW | FR-060; UI-7; `00` §18.8; DM-INV-20 |
| IT-UI-29 | No inline Credential creation (new r6) | crawl the Endpoint, Model, Connection and GitRepository forms as `alice` | no "Generate", "New Credential" or value input inside these forms — only a picker of existing Credentials (with a link to the Credentials page); no request with `generateCredential` (MSW assertion) | FR-047; `00` §18.7 |

### 3.14 Helm values validation — IT-HELM (new 2026-12-10 r2–r5)

Harness: T0 `helm template` + `helm lint --strict` against `values.schema.json`, plus T1
console start-up checks (FR-144) with rendered values. Values files under
`test/fixtures/helm/values-*.yaml`.

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-HELM-01 | Required keys | T0 | omit `inbound.internal.baseUrl`; omit `runtime.kagent.harness.image` | schema error naming the key; `adc-console` start-up check fails with the same name (FR-144) | 04 §9.1; FR-141, FR-144 |
| IT-HELM-02 | Side ingress consistency | T0 | `inbound.external.ingress.create: true` without `gateway.name` / `hostname`; `hostname` ≠ host of `inbound.external.baseUrl`; side without `ingress` | schema errors for the first two; third renders no side route objects | 04 §9.1; 06 §6.2 |
| IT-HELM-03 | Base URL forms | T0 + T1 | `baseUrl` with path (`/int`), trailing `/`, query, `ftp://` | path accepted and rendered into `routes.yaml` `sides.<side>.basePath`; trailing slash normalised; query/scheme rejected (schema or start-up, consistent with IT-EP-01) | 04 §9.1; IT-EP-01 |
| IT-HELM-04 | Proxy settings (*Revised 2026-12-10 r6*) | T0 | `inbound.proxy.maxBodyBytes: 512`, `1048576`, `1048577`; `authFailureRateLimitPerMinute`; `openEndpointRateLimitPerMinute`; `webhook.{dedupeWindow, acceptTimeout}` set | 512 rejected (≥ 1 KiB); 1 048 576 accepted; 1 048 577 rejected (≤ 1 MiB, `00` §18.8, DM-INV-40); defaults 10, 0 rendered into the shared proxy config; `inbound.proxy.webhook.*` accepted but marked fallback-only (lint notice) and **not** rendered into the proxy config unless the D-Q-39 fallback is enabled. *(Defaults of `inbound.proxy.ports`: Withdrawn (2026-12-10 r6: → `inbound.proxy.instances[].ports`, IT-HELM-11).)* | 04 §3.17, §9.1; D-Q-37, D-Q-38, D-Q-39 |
| IT-HELM-05 | Harness image digest | T0 | `runtime.kagent.harness.image` with tag only; with `@sha256:` | tag only: lint warning (not error, 04 §9.1; I-50); digest: clean; Harness `adc-kagent` rendered with the image in `namespaces.runtime` | 04 §9.1; 06 §5.2.1; V-28 |
| IT-HELM-06 | Withdrawn keys | T0 | one values file per withdrawn key of 04 §9.1 (r2–r5 table and the 2026-12-10 list): `runtime.kagent.harnessProfiles`, `runtime.kagent.reasoning.enabled`, `runtime.kagent.gitBranchTemplate`, `runtime.egressGateway.llmListenerPort`, `webhooks.defaultId`, `endpoints.agents.internalBaseUrl`, `endpoints.webhookExternalURL`, `inboundProxy.*`, `workers.defaults.invocationMode`, `gitRepositories.rwBranchReminder`, `catalog.enabled`, … | each rejected by the schema (`additionalProperties: false`) with a message naming the replacement key — or, if I-49 decides "ignore", accepted with a deprecation warning and no effect (parameterised) | 04 §9.1; I-49 |
| IT-HELM-07 | Default template | T0 + T2 | `runtime.kagent.defaultTemplate.{name, spec}` set; unset | rendered AgentTemplate `adc-default-kagent` in `namespaces.runtime`; unset → chart default; adapter merge uses it (IT-RAG-05) | 04 §9.1; 06 §3.6.1 |
| IT-HELM-08 | Single-namespace rendering (← IT-RC-03) | T0 | default values | every rendered object in its documented namespace (04 §9.2): proxy, `adc-inbound`, `adc-ingress`, `adc-kagent-a2a`, side Gateways (dev) in `adc-system`; Harness in `adc-runtime`; no `ClusterRole` granting Secrets cluster-wide | 04 §9.2; NFR-006 |
| IT-HELM-09 | NetworkPolicies (*Revised 2026-12-10 r6*) | T0 | default values; two-instance values | policies: kagent A2A port only from `adc-ingress`; `adc-ingress` only from the proxy instances (all instance pod labels); each instance's external port only from the external ingress Gateway; ops port 9090 only from `adc-controller` and Prometheus — rendered per instance | 04 §3.17, §7.2; IT-PROXY-25/50/59 |
| IT-HELM-10 | DNS settings | T0 | `inbound.<side>.dns: {provider: external-dns, zone}`; `provider: none`; absent | external-dns annotations on generated routes only when a provider is set (adapter config rendered from the values); no DNS objects otherwise | 04 §9.1; D-Q-34; GAP-33 |
| IT-HELM-11 | One proxy instance by default (new r6) | T0 | default values | `inbound.proxy.instances` = `[{name: adc-inbound, sides: [internal, external], replicas: 2, ports: {internal: 8080, external: 8081, ops: 9090}}]`; one Deployment + Service `adc-inbound` with three ports, PDB `minAvailable: 1`, ServiceAccount `adc-inbound-proxy`; routing-table `sides.*.instance: adc-inbound` (via the controller config) | 04 §3.17, §9.1; FR-188; `00` §18.3 |
| IT-HELM-12 | Two proxy instances (new r6) | T0 + T3 (variant I2) | `values-i2.yaml`: `adc-inbound-internal` (`sides: [internal]`, port 8080) and `adc-inbound-external` (`sides: [external]`, port 8081) | two Deployments + Services, each with only its side port and ops; shared ServiceAccount; side ingress routes reference the serving instance (IT-RAG-52); T3: both sides served (IT-PROXY-59) | 04 §9.1 (two-instance alternative); FR-188; `00` §18.3 |
| IT-HELM-13 | Instance validation (new r6) | T0 + T1 | `instances: []`; three entries; a configured side served by two instances; a configured side served by none; an instance without the port of a side it serves; duplicate or non-DNS-label names; `sides: []` | schema error (1–2 entries, unique DNS-label names, non-empty `sides`) or start-up error naming `inbound.proxy.instances[<i>]` for each | 04 §9.1 schema; 06 §6.1 |
| IT-HELM-14 | r6 withdrawn keys (new r6) | T0 | one values file each: `inbound.proxy.service`, `inbound.proxy.ports`, `inbound.proxy.replicas`, `inbound.proxy.trustForwardedHeaders`, `runtime.kagent.reasoning.enabled`, `runtime.egressGateway.llmBaseUrl`, `runtime.egressGateway.llmListenerPort` | each rejected with a message naming the replacement (`inbound.proxy.instances[].{name, ports, replicas}`; models list `models.available[].efforts[]`; "inference is not routed through agentgateway") (accepted 2026-12-10 r6, A-08 (a)) | 04 §9.1 withdrawn keys (r6); `00` §18.2, §18.3 |
| IT-HELM-15 | Limits (new r6) | T0 | `limits.promptBytes` 65 536 / 65 537; `defaults.endpoint.webhook.payload.maxBodyBytes` 1 048 576 / 1 048 577 | accepted / rejected each, error naming the key | 04 §9.1; `00` §18.8; DM-INV-20, DM-INV-40 |
| IT-HELM-16 | Models list (new r6) | T0 + T1 | `models.available` empty; duplicate (`provider`, `modelId`); `displayName` 65 chars; `efforts: [turbo]`; `anthropic` entry with `efforts: [low]`; the shipped list; the 08 fixture list | schema errors for the first four; the `anthropic`/`low` entry passes the schema but the console and controller refuse to start naming `models.available[<i>].efforts` (mappability against `EffortValues`, IT-MCAT-04; GAP-01, GAP-37); shipped and fixture lists start cleanly and are rendered into `adc-config` | 04 §9.1; 05 §3.2.1; DM-INV-41; FR-144 |
| IT-HELM-17 | Per-kind defaults (new r6) | T0 + T1 | shipped values; `defaults.widget`; `defaults.model.permissions.adminEdit: "yes"`; `defaults.model.effort: turbo`; `defaults.endpoint` omitted; variant K and K2 files | shipped: `adminEdit` true for Model, Connection, GitRepository, Credential, Endpoint, false for Worker, Prompt, adminConnect/adminRelate false everywhere, Endpoint `internal: true`, `external: false`; unknown kind, non-boolean flag and invalid effort → errors naming the key; omitted kind → chart default; K/K2 render as specified in 08 §4.1 | 04 §9.1; 05 §2.2.1; ADR-011; FR-145 |
| IT-HELM-18 | Configuration delivery (new r6) | T0 | default values; change `models.available` or `defaults` | `adc-config` ConfigMap contains both (mounted in `adc-console` and `adc-controller`); the pod templates carry a checksum annotation that changes with either (restart on upgrade, IT-CTRL-20) | 04 D-Q-41 |

### 3.15 Harness image — IT-HIMG (new 2026-12-10 r2–r5)

This project builds the kagent harness image (`FROM golang-adk` + `curl`, `jq`; `git` from the base)
per kagent release (06 §5.2.1, V-28; GAP-27 resolved). CI stage S0b (§1.4) runs
`container-structure-test` and a T3 smoke.

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-HIMG-01 | Tools present | T0 (structure test) | run `curl --version`, `jq --version`, `git --version` as UID 65532 in the image | all exit 0; binaries on `PATH`; no package manager needed at runtime | GAP-27; `00` §15.5; AC-GITREPO-13 (cause) |
| IT-HIMG-02 | Base and user unchanged | T0 | inspect image config vs the pinned `golang-adk` base for the kagent version | same entrypoint, user 65532, workdir, env; only added files are the tools and their libraries; base digest recorded in a label | 06 §5.2.1; V-28 |
| IT-HIMG-03 | Agent uses the tools through the gateway | T3 | Runtime Agent with `stub-llm #script:shell` running `curl -s $GW/c/echo-a-items/<o>/items/1 | jq .id` and `git ls-remote $GW/g/<repo>` | `echo-origin` / git server records with injected Credentials; outputs returned to `stub-llm` | FR-103, FR-112; AC-GITREPO-13 (cause) |
| IT-HIMG-04 | Image matches the kagent release | T2 | Helm values pin kagent version K and image built for K; mismatch variant | Harness accepted and Agents `Ready` for the match; mismatch: controller start-up check warns (R-23) | 04 R-23; V-28 |
| IT-HIMG-05 | Vulnerability and SBOM gate | T0 | Trivy scan and SBOM generation in S0b | no critical CVEs introduced by the added packages (allow-list for base findings); SBOM published with the image | NFR-006; 04 §9 |


---

## 4. Golden fixtures catalogue

All paths are relative to the repository root. Fixtures contain **no secret values**: secret
inputs are canary placeholders (`${CANARY:<credential>}`) substituted at run time by the harness
from a per-run generator (`test/canary/gen.go`); generated canaries are never committed.
*Revised 2026-12-10:* console manifests are ConfigMap envelopes; storage, status, LLM-route,
inbound-route, routing-table, default-template and endpoint goldens added; A2A invocation
fixtures withdrawn (recordings now only feed `fake-a2a` as the `adc-ingress` upstream). *Revised 2026-12-10 r2–r5:* Endpoint fixtures, ingress/DNS goldens, the 06 §6.5 routing table, Helm-validation and harness-image fixtures added; catalog, LLM-route, reasoning-flag, harness-profile and Connection-webhook fixtures withdrawn. *Revised 2026-12-10 r6:* models list (08 §4.1) and per-kind defaults variants (shipped, K, K2, M), OpenAI ModelConfig goldens, agentgateway inbound policy goldens (G-INB-REWRITE, G-INB-WEBHOOK), the r6 routing table (instances, `maxBodyBytes`, no `modes`), two-instance values (variant I2) added; A2A request vectors reduced to A2A 1.0 names; `generateCredential`, kagent-remainder and agent-card recordings withdrawn; `stub-llm` OpenAI mode and the post-rewrite `agent-recorder` expectations of 08 §3.3 adopted.

| Path | Purpose | Used by |
|---|---|---|
| `test/fixtures/console/baseline/{credentials,models,prompts,connections,gitrepositories,endpoints,workers}/*.yaml` | Console objects of the 08 §4 fixture set (`stub-a`, `stub-open-rel`, `p-safety`, `echo-a-items`, `gh-test-*`, `at-alpha`, `at-rel-src`, `at-hook`, `anthropic-inference` (existing), `pinned-token`, Endpoints `ep-open`, `ep-hook`, `ep-bearer`, `ep-bearer-2`, `ep-off`, `ep-locked`, `ep-user`, `ep-user-rel`, `ep-pinned` with Credentials `ep-hook-secret`, `ep-bearer-token`, `ep-bearer-2-token`, `ep-dev-token`, `ep-dev-token-2`, …; Models `oai-default`, `oai-high`, `oai-plain` (r6)) as **ConfigMap envelopes** in canonical serialisation (05 §2.0, §8.1); flags exactly as 08 tables (*Revised 2026-12-10 r2–r5:* `hook-main`, `at-reason`, `haiku-none` and access-mode GitRepositories removed; *r6:* Endpoint Credentials are separate objects created before their Endpoints — no generated-with-Endpoint Credentials) | IT-OS, IT-PM, IT-API, IT-GIT, IT-RAG, IT-SWAP, IT-UI resource generation |
| `test/fixtures/console/invalid/*.yaml` | One manifest per invariant violation (DM-INV-01…42, withdrawn invariants removed), named `<inv-id>-<case>.yaml`, incl. envelope violations (DM-INV-30/31), Endpoint rules (DM-INV-33…39), r6 limits and lists (DM-INV-20 64 KiB, DM-INV-40 1 MiB, DM-INV-41 models list, DM-INV-42 auth headers) and withdrawn fields (`harnessProfile`, `invocationMode`, `accessMode`, `inbound`, `generateCredential`) | IT-ADM-05/06/12/17/18, IT-API-17/31/40/42/43/44, IT-CTRL-07/08/16/18, IT-CODEC-05/06/12 |
| `test/fixtures/storage/configmap/<kind>-<case>.yaml`, `…/invalid/<case>.yaml` | `ObjectCodec.Encode` goldens per kind and decode-error cases (new) | IT-CODEC-01…11, IT-GOW-05, IT-GIT-01 |
| `test/fixtures/storage/crdfake/<kind>-<case>.yaml` + `test/crds/crdfake/*.yaml` | Same logical objects through the test-only `crdfake` codec; its CRDs for envtest (new) | IT-SWAP-01…07 |
| `test/fixtures/status/<kind>-<case>.yaml` | Status ConfigMaps (`adc-status/<kind>.<name>`, `status.yaml`, `object-uid`) incl. UID mismatch, stale `observedChangeId`/`observedSpecHash`, `runtimeAgents[]` with endpoints (new) | IT-SS, IT-OS-16/21, IT-CTRL-09/10 |
| `test/fixtures/policy/matrix.yaml` | Machine-readable spec §5 (57 rows; invoke and harness-override rows marked withdrawn; Endpoint and subscription rows) + composite cases; schema-checked against the spec table by a doc-lint job | IT-PM-01, IT-PE |
| `test/fixtures/policy/kinddefaults/{shipped,k,k2,flipped}.yaml` | `KindDefaults` inputs (new r6): chart-shipped defaults, 08 variants K and K2, and the all-`adminEdit`-flipped variant of the 04 §4.2.2 test obligation; the same data renders `values-t1{,-k,-k2}.yaml` | IT-PE-27…31, IT-PM-01/15/16, IT-UI-02/27, IT-HELM-17 |
| `test/fixtures/models/available-{fixture,m,invalid-*}.yaml` | Models lists (new r6): the 08 §4.1 fixture list (`stub-1`; `stub-o1` with `none`, `minimal`, `low`, `medium`, `high`, `xhigh`; `stub-o2`; Claude models), variant M (no `stub-o2`, no `high` for `stub-o1`) and invalid lists | IT-MCAT, IT-API-40/41, IT-CTRL-18, IT-UI-19, IT-HELM-16 |
| `test/fixtures/policy/scenarios/*.yaml` | Hand-written before/after pairs for chain diff, attribute changes, contains rules, subscriptions, Endpoint updates/enable/disable, Endpoint `credentialRef`, delete of containers (*harness override: Withdrawn r2–r5*) | IT-PE-07…11/16…26 |
| `test/fixtures/lifecycle/*.yaml` | (git ancestry, ArgoCD state, object ConfigMap, status ConfigMap) tuples → expected lifecycle state/reason (rules 1–8 of 04 §6.1) | IT-OS-16/17, IT-SWAP-05 |
| `test/fixtures/argocd/app-{synced,outofsync,running,failed,degraded,unknown}.yaml` | ArgoCD `Application` status snapshots (ASM-02 shape, refreshed by SP-14), resources = ConfigMaps `<kind>.<name>` | IT-ARGO-01, IT-OS-16 |
| `test/fixtures/commits/<case>.txt` | Expected commit subject/body/trailers for create, update, delete, value write, set-flags, multi-object, init | IT-GOW-06, IT-GIT-03…06/11 |
| `test/fixtures/prompts/<case>.input.yaml` + `<case>.golden.txt` + `<case>.segments.json` | Renderer inputs and expected rendered text/segments; cases: order, inline, duplicates, template-literal, generated-sections (tool-neutral, no branch convention), size boundaries, CRLF/BOM (*rw-branch per model: Withdrawn r2–r5*) | IT-PR, IT-PRS |
| `test/fixtures/golden/<case>/input/*.yaml` | Console objects per adapter golden case: `MODEL-BASIC`, `MODEL-ENDPOINT`, `MODEL-EFFORT-DEFAULT` (new r2–r5), `PROMPT`, `WORKER-CHAIN`, `WORKER-FANOUT`, `WORKER-NO-EGRESS`, `WORKER-ZERO-MODELS`, `TEMPLATE-MERGE`, `ENDPOINT`, `ENDPOINT-SIDES`, `ENDPOINT-OFF` (new r2–r5), `CONN-ECHO-A-ITEMS`, `CONN-OBSERVABILITY`, `CONN-SAME-ORIGIN`, `GITREPO`, `WORKED-EXAMPLE` (= 06 §9), `MODEL-OPENAI-EFFORT`, `MODEL-OPENAI-DEFAULT` (new r6). *Withdrawn (2026-12-10 r2–r5):* `MODEL-REASONING`, `MODEL-CLAUDE-HARNESS`, `LLM-*`, `INBOUND` (→ `ENDPOINT`), `GITREPO-RW/RO-API/RO-GIT` (→ `GITREPO`), `CONN-WEBHOOK`, `HARNESS-CHANGE` | IT-RAG-01…52, IT-RA |
| `test/fixtures/golden/<case>/expected/<namespace>/<Kind>-<name>.yaml` | Expected kagent (`Agent`, merged `AgentTemplate`, `ModelConfig`, `EgressPolicy`, prompt/worker `ConfigMap`), agentgateway (`AgentgatewayBackend`, `HTTPRoute` — egress, inbound `<a>-inbound` — `AgentgatewayPolicy` incl. `<a>-inbound-limits` and, *r6*, `<a>-inbound-rewrite` and `<a>-ep-<e>-webhook`), ingress (`HTTPRoute adc-ep-<e>-<side>` with DNS annotations per values variant), ESO (`ExternalSecret`, `PushSecret`) and `adc-system/adc-inbound-routes` objects, normalised | IT-RAG, IT-RA-17/23, IT-RAG-27/28 (T3 apply) |
| `test/fixtures/golden/<case>/expected/adc-status/*.yaml` | Expected status ConfigMaps after reconcile (replaces `console-status/`) | IT-RAG-08/16/17/29 |
| `test/fixtures/inbound/routes-<case>.yaml` | Routing-table goldens (06 §6.5) shared between C7 (writer) and C17 (loader): baseline, base-path per side, no-external, disabled-Endpoint, zero-model, broken, hash-mismatch, unknown type (plug-in), `version: 2` (*Revised 2026-12-10 r2–r5*); *r6:* `r6` (`sides.<side>.instance`, `maxBodyBytes`, no `modes`, webhook `forwardHeaders`), `two-instances`, and invalid r6 variants (`maxBodyBytes` > 1 MiB, withdrawn fields, auth header in `forwardHeaders`) | IT-RA-17, IT-RT-01…14, IT-PROXY-28/58, IT-EAUTH-07 |
| `test/fixtures/runtime/kagent/inbound-policy/{rewrite,webhook}-<case>.yaml` | G-INB-REWRITE and G-INB-WEBHOOK (new r6): generated `AgentgatewayPolicy` objects of the `InboundPolicyGenerator` (06 §6.3–§6.4) per case (one / several rules, preamble and header lists with characters needing CEL escaping, no `includeHeaders`) | IT-IPG-01…08, IT-RAG-47/48 |
| `test/fixtures/helm/default-templates/{adc-default-kagent,d2}.yaml` | Helm default AgentTemplate (MCP tools, Skills, plugins, data sources, owned fields to be ignored) and a D = 2 variant (*Revised 2026-12-10 r2–r5:* one template, no per-profile files) | IT-RA-19, IT-RAG-34…36, IT-API-23, IT-PRS-05 |
| `test/fixtures/endpoints/baseline.json` | Expected Endpoint URLs (`<base>/<e>/<w>-<m>` per enabled side; *r6:* no card URLs while `AgentCardRouted=false`) for the baseline Workers and Endpoints (*Revised 2026-12-10 r6*) | IT-EP-08, IT-API-22/36, IT-UI-16/23 |
| `test/fixtures/runtime-status/{agent,modelconfig,httproute,externalsecret,pushsecret}-<condition>.yaml`, `…/dns-<state>.json`, `…/proxy-status-<case>.json` | Foreign-object status snippets written by T2 tests in place of absent controllers; `fake-dns-check` and `fake-proxy-status` (P5) responses (new r2–r5) | IT-RAG-16/17, IT-SW, IT-RA-18/25, IT-CTRL-14 |
| `test/fixtures/eso/reveal/<case>.yaml` | Reveal-Secret contents (property mapping for managed/existing, key-not-found) written by T2 tests playing ESO (new) | IT-SW-12/18/19/20 |
| `test/fixtures/helm/values-{golden,golden-internal-noingress,golden-no-external,golden-dns-none,golden-basepath,golden-proxy-2inst,t1,t1-k,t1-k2,t1-openlimit,kind,kind-i2,kind-k,kind-k2,kind-m,faults,webhook-on,crdfake}.yaml` | Helm values per tier/variant (namespaces, `inbound.<side>.{baseUrl, ingress, dns}`, `inbound.proxy.*` incl. `instances[]` and identity key, `models.available[]` (08 §4.1 list), `defaults.<kind>`, harness and default template, short timeouts, telemetry to collector file exporter, storage backend) (*Revised 2026-12-10 r2–r5:* `golden-reasoning-off`, `golden-claude`, LLM base URL, harness profiles and `webhooks.defaultId` withdrawn; *r6:* two-instance (I2), K, K2, M variants added; `inbound.proxy.{service, ports, replicas}` replaced by `instances[]`) | all tiers |
| `test/fixtures/helm/schema/{valid,invalid,withdrawn}/*.yaml` | One values file per schema rule and per withdrawn key of 04 §9.1 (new r2–r5; *r6:* instances, models list, `defaults`, limits, r6 withdrawn keys) | IT-HELM-01…18 |
| `test/fixtures/catalog/**` | **Withdrawn (2026-12-10 r2–r5: Connector catalog withdrawn)** | — |
| `test/fixtures/catalog/extra/*.yaml` | **Withdrawn (2026-12-10 r2–r5: Connector catalog withdrawn)** | — |
| `test/fixtures/webhooks/github/<event>.json` + `.headers` + `.sig` | GitHub-format payloads (push, issues, workflow_run), headers incl. `X-GitHub-Delivery`, precomputed signatures for a fixed test secret (non-canary, test-only), plus the expected converted A2A 1.0 `SendMessage` per event (*r6:* produced by the agentgateway webhook policy; the same expectation applies to the Conditional proxy fallback) | IT-WV, IT-IGW-04, IT-WCONV (Conditional), IT-PROXY-01…10 |
| `test/fixtures/webhooks/vectors.yaml` | Edge vectors: empty body, 1 MiB, 1 MiB+1, non-JSON, unicode-escaped JSON, non-UTF-8, wrong prefix, uppercase hex | IT-WV-02, IT-PROXY-08/58, IT-IGW-05 |
| `test/fixtures/inbound/requests/<case>.http` | Raw HTTP request vectors for the proxy (new r2–r5): status-order matrix inputs, A2A 1.0 request forms (`SendMessage` with and without `configuration.returnImmediately`, `SendStreamingMessage`, `GetTask`, `CancelTask`, push-notification-config methods; header `A2A-Version: 1.0`), AC-ENDPOINT-15 pass-through targets, oversize bodies, header-hygiene cases (*Revised 2026-12-10 r6:* v0.3 names removed, checked by IT-IGW-12) | IT-PROXY-43/46/55…58, IT-IGW, IT-EAUTH, IT-MODE (Conditional) |
| `test/fixtures/a2a/fake-scripts/*.yaml` | `fake-a2a` scripts as the `adc-ingress` upstream: complete, stream-n, delay, fail, busy, refuse, and (*r6*) agentgateway-like answers (`400` mode error, `202 {taskId}`, `404`, `405`, `429`) for pass-through checks; slow-accept only for Conditional IT-PROXY-53. *(kagent-router mode answering 404 for remainders: Withdrawn (2026-12-10 r6: remainders never reach kagent).)* | IT-PROXY (T1) |
| `test/fixtures/a2a/kagent-<version>-{send,send-async,stream,gettask,canceltask,webhook-converted}.jsonl` | Recorded real kagent A2A 1.0 exchanges captured **through the proxy and agentgateway** (SP-05, SP-23, SP-32, SP-35); replayed by `fake-a2a` / `agent-recorder` to keep the fakes faithful (*r6:* `card` and `remainder-404` withdrawn — card not routed, remainders dropped by agentgateway) | IT-PROXY-17…19, IT-IGW-02/04 |
| `test/fixtures/llm/<case>.jsonl` | **Withdrawn (2026-12-10 r2–r5: strict thinking mode no longer needed, IT-LLM withdrawn)** | — |
| `test/fixtures/oidc/{claims-admin,claims-user,claims-nogroups,jwks-rotated}.json` | `mock-oidc` configurations | IT-AUTHN |
| `test/fixtures/telemetry/expected-spans.yaml` | Required span names/attributes per flow (04 §8.2) incl. proxy spans (`adc.inbound.*`) and Endpoint reconcile spans | IT-TEL-01…17 |
| `test/fixtures/telemetry/expected-metrics.yaml` | Metric names, types, allowed label keys (04 §8.3) | IT-TEL-08/09/14/17 |
| `test/fixtures/ui/resources/*.json` | API resources incl. `allowedActions` (with `changeContainedLists`, `enableDisable`) computed by the real PolicyEngine at build time; E37/E38/E40/E41/E44 fixtures | IT-UI |
| `test/fixtures/ui/msw/*.ts` | MSW handlers (problem responses) generated from OpenAPI examples; unhandled-request assertion | IT-UI |
| `test/fixtures/fuzz/<target>/*` | Seed corpora for fuzz targets (`FuzzAuthorizeChange`, `FuzzVerify`, `FuzzDecodeEnvelope`, `FuzzRouteTable`, `FuzzSplitPath`, `FuzzBearerAuth`, `FuzzGeneratePolicy` (new r6); `FuzzClassify`, `FuzzConvert` Conditional (D-Q-39); `FuzzCallerHeader` withdrawn) | IT-PE-14, IT-WV-07, IT-CODEC-11, IT-RT-08, IT-EAUTH-08, IT-IPG-04, IT-MODE-07, IT-WCONV-05 |
| `test/kind/{cluster.yaml,platform/*.yaml}` | kind config (Calico CNI) and platform manifests (kagent, agentgateway with `adc-egress`/`adc-ingress`, side Gateways `adc-internal`/`adc-edge`, external-dns → `stub-dns`, cert-manager test CA, ESO stores incl. PushSecret-capable `ext-fake`, ArgoCD, Gitea, Dex, collector, toxiproxy, stubs) pinned by version | T3 |
| `test/stubs/{echo-origin,stub-llm,hook-sender,a2a-caller,agent-recorder,stub-dns,stub-mcp,adc-test-skill}/` | Stub images of 08 §3.3 (shared with system tests); `stub-llm` with **Anthropic and OpenAI modes** (records `reasoning_effort` / `reasoning.effort` and `max_completion_tokens`, *r6*); `agent-recorder` as the A2A backend behind `adc-ingress` (variant R) recording the request **after** agentgateway's rewrite and policies (expected `POST /agents/adc-runtime/<a>`, no remainder, no query, *r6*) and formerly as harness image (08 variant P, withdrawn in the final pass); *`stub-llm #mode:thinking-strict`: Withdrawn r2–r5* | T3 |
| `test/stubs/{fake-a2a,fake-proxy-status,fake-dns-check,git-http,mock-oidc}/`, `test/storage/{memstore,crdfake}/`, `test/argo/fake/` | T1 fakes (Go packages, also runnable as Pods where applicable); storage fakes pass the shared contract suites | T1, T2, T3 |
| `build/harness/{Dockerfile,structure-test.yaml}` | Harness image definition and container-structure-test (new r2–r5) | IT-HIMG-01…05 |
| `test/static/a2a-names.yaml` | Allow-list of A2A 1.0 method/field names and deny-list of v0.3 names for the sweep (new r6) | IT-IGW-12, IT-IPG-07 |

Golden maintenance: `make golden-update` regenerates expected files; a CI check fails if
goldens change without the PR label `golden-change`; every regenerated kagent/agentgateway golden
must pass IT-RAG-27/28 before merge; routing-table goldens are regenerated only together with
both C7 and C17 tests (IT-RA-17 and IT-RT-01 must pass on the same commit).

---

## 5. Fault-injection tests (degraded mode, 04 §6.4)

Harness: T3 with toxiproxy on console→git, console→IdP, proxy→`adc-ingress`, console/
controller→Kubernetes API (via `cluster.apiEndpoint` pointing through toxiproxy), controller→DNS provider (`stub-dns`), kagent→
`stub-llm` and all→OTLP; `kubectl scale` for platform controllers and the proxy. Each test asserts
the 04 §6.4 row and full recovery (no lost or duplicated commits, objects converge to `Ready`).

| ID | Fault | Steps | Expected degraded behaviour | Recovery assertion | Traces-to |
|---|---|---|---|---|---|
| IT-FI-01 | Git server down | toxiproxy `reset_peer` on git; GET lists; PUT Worker; Credential rotate | reads 200 from last snapshot with `X-ADC-Snapshot-Age` and E28 banner data; mutations 503 `gitUnavailable` (no queueing); readiness stays true; `ADCGitOpsUnavailable` expression true; Endpoint calls (all types) unaffected | after restore, next mutation succeeds; git history has no commit for the failed requests | §6.4 git row; AC-GITOPS-05 (cause) |
| IT-FI-02 | Git slow | latency 12 s on push | 504/503 within the 15 s `Mutate` deadline; no partial ref update | exactly 0 or 1 commit per request (checked by `Console-Trace-Id`) | Mutate timeout |
| IT-FI-03 | Git credential revoked | rotate Gitea token out-of-band | 503 `gitUnavailable` + error log + metric outcome `unavailable` | after ESO refresh of the git token Secret, mutations succeed without restart | 04 C4 failure modes; NFR-006 |
| IT-FI-04 | Git down during Credential create with value (*Revised 2026-12-10*) | create managed Credential with value | 503; `CredentialStore.Delete` compensation; no push Secret/PushSecret remains (or swept within 10 min, IT-ESO-09) | — | UC-2 5a |
| IT-FI-05 | ArgoCD down | scale application-controller to 0; create Worker | 201; state stays `Committed`; E28 "ArgoCD not reconciling since …"; **no direct apply** (no ConfigMap in `adc-objects`) | scale up → `Synced`/`Ready` within `Tc_sync + Tc_ready` | §6.4 ArgoCD row; AC-GITOPS-04 (cause) |
| IT-FI-06 | ArgoCD lag | disable refresh annotation handling (AppProject/RBAC denies patch), poll 3 min | `Committed` → `Syncing` → `Synced` transitions observed; refresh failure ignored by the API; commit→synced latency metric recorded | latency within poll interval | FR-133; NFR-042; R-04 |
| IT-FI-07 | ArgoCD sync failure (*Revised 2026-12-10*) | (a) default chart: out-of-band commit with an envelope the VAP rejects (two data keys); (b) webhook variant: scale the optional validating webhook endpoint off | ArgoCD operation `Failed`; console state `Error` with ArgoCD message (VAP message); runtime objects unchanged | (a) fix commit → `Synced`; (b) webhook back → ArgoCD retry → `Synced` | 04 C8 failure modes |
| IT-FI-08 | ESO controller down (*Revised 2026-12-10*) | scale ESO to 0; rotate `echo-a-token`; create managed Credential with value; E16 reveal | rotation commit succeeds; `observedValueVersion` lags, Credential warning; egress keeps old value (no outage); PushSecret not Ready → 202 `Syncing`, later `Error`; reveal 503 `secretStoreUnavailable` after 10 s and reveal objects cleaned up | ESO up → propagation within `Tc_rotate`; reveal works | §6.4 secret/ESO row; 04 C5 |
| IT-FI-09 | secret/ESO store failure (*Revised 2026-12-10*) | make `ext-fake` store `Ready=False` | value writes/reveals on Credentials in that store 503 `secretStoreUnavailable`; Credential create with value 503, nothing committed; materialised Secrets keep last value; agent calls/webhooks unaffected | store back → ops succeed | §6.4 |
| IT-FI-10 | Kubernetes API unreachable from console (*Revised 2026-12-10*) | toxiproxy between console and API server | specs readable from git; lifecycle `Unknown` (StorageBackend/StatusStore/ArgoStatusReader stale); mutations still commit; Credential value ops 503 `kubernetesUnavailable`; E37 returns URLs with `state: Unknown` | informers resync; states recomputed | §6.4 Kubernetes row |
| IT-FI-11 | kagent controller down (*Revised 2026-12-10*) | scale kagent controller to 0 | existing Runtime Agents keep serving A2A through the proxy (agent Pods unaffected); mutations succeed; new Runtime Agents not created; status `Unknown`/`Error` | scale up → pending reconciles applied | §6.4 kagent row |
| IT-FI-12 | kagent agent down mid-stream (*Revised 2026-12-10*) | kill the agent Pod during `SendStreamingMessage` through the proxy | stream closed by upstream; proxy closes the client stream without fabricating events; no proxy error state retained | next call succeeds after Pod restart | IT-PROXY-18 |
| IT-FI-13 | agentgateway egress down (*Revised 2026-12-10 r2–r5*) | scale egress data plane to 0 | agent egress fails closed (connection error to gateway); `echo-origin` records nothing; no direct egress (kagent policy); inference unaffected (direct to the Model endpoint, `00` §14.2); console unaffected | scale up → probes succeed without agent restart | ADR-003; AC-NFR-12 (cause) |
| IT-FI-14 | External side Gateway `adc-edge` down (*Revised 2026-12-10 r2–r5*) | scale the `adc-edge` data plane to 0 | external Endpoint URLs and UI unreachable from outside; internal Endpoint URLs (via `adc-internal` / `adc-inbound:8080`) and in-cluster console API healthy; Endpoints `IngressReady` unchanged (routes still accepted) — reachability is not a condition; no state corruption | scale up → external traffic resumes without restarts | 04 §9.3; FR-174 |
| IT-FI-15 | IdP down | toxiproxy reset on IdP after login | existing sessions continue to expiry; new login 503 `idpUnavailable`; bearer tokens accepted with cached JWKS ≤ 24 h; readiness unaffected; at **startup** with IdP down → not ready | IdP back → logins work | §6.4 IdP row; 04 C3 |
| IT-FI-16 | adc-controller down (*Revised 2026-12-10 r2–r5*) | scale to 0 | objects stay `Synced` (not `Ready`); routing table frozen at last hash (proxy keeps serving); new subscriptions/Endpoints get no route; ArgoCD sync unaffected (VAP is in-process in the API server; optional webhook variant → sync errors) | scale up → `Ready`; table regenerated | §6.4 adc-controller row |
| IT-FI-17 | adc-console down (*Revised 2026-12-10*) | scale to 0 during agent-call and webhook traffic | webhooks 202 and agent calls succeed (proxy independent); Runtime Agents keep serving; only UI/API unavailable | console back → no recovery action needed | NFR-031; §6.4 adc-console row |
| IT-FI-18 | OTel collector down | toxiproxy timeout on OTLP | API latency p95 increase ≤ 10 %; bounded exporter queue; no request failures | collector back → export resumes | §6.4 collector row |
| IT-FI-19 | Console crash during save | SIGKILL `adc-console` between push and response (test hook) | client sees connection error; retry with same `Idempotency-Key` on the restarted replica: either replay not possible (per-replica cache, D-Q-08) → 409 `alreadyExists` or 409 `conflict`, never a second commit | git has exactly one commit for the change | AC-NFR-09 (cause); D-Q-08 |
| IT-FI-20 | Proxy replica loss (*Revised 2026-12-10 r6*; was "Receiver replica loss") | delete one of two `adc-inbound` Pods under 20 req/s webhook + 20 req/s internal A2A load | ≥ 99 % success; retried webhook deliveries create new tasks (no dedupe in the MVP, IT-IGW-07); open SSE streams on the lost replica are cut. *("no duplicate dispatch within the dedupe window": Withdrawn (2026-12-10 r6: GAP-38; fallback Conditional IT-PROXY-52).)* | — | 04 C17 scaling |
| IT-FI-21 | Inbound Auth Proxy down (*Revised 2026-12-10 r2–r5*) | scale `adc-inbound-proxy` to 0 | calls on every Endpoint fail (503 from the side Gateways / connection refused internally); **no bypass**: direct calls to `adc-ingress`/kagent still denied (IT-PROXY-25); console, controller and egress unaffected; Endpoints `ProxyConfigLoaded=False, ProxyNotReady` | scale up → serving within `Tc_reload`; table loaded from ConfigMap; `ProxyConfigLoaded=True` | 04 §6.4 proxy row; NFR-031 |
| IT-FI-22 | Stale routing table on one replica (*Revised 2026-12-10 r2–r5*) | block the informer of one of two proxy replicas (toxiproxy on its API connection); subscribe a Worker to `ep-bearer` | stale replica 404s the new route while the other serves it; P5 `/status` of the stale replica reports the old hash; Endpoint `ProxyConfigLoaded=False, ProxyConfigStale` (any replica stale) | unblock → both replicas on the same hash within `Tc_reload` | IT-RT-04; IT-RA-18 |
| IT-FI-23 | Status namespace unavailable (new) | deny `adc-controller` writes to `adc-status` (RBAC removed) or delete the namespace | runtime apply continues (I-35); status writes fail with metric `adc_status_writes_total{outcome="error"}` and controller warning; lifecycle shows `Synced` + stale/absent status → `Unknown`/`Syncing` per 04 §6.1; console reads unaffected | RBAC/namespace restored → status rewritten for all objects within one resync | 05 §2.4; 04 §6.4 |
| IT-FI-24 | Status ConfigMaps mass-deleted (new) | delete all ConfigMaps in `adc-status` | lifecycle `Syncing`/`Unknown` briefly; no runtime writes caused by the deletion (`runtimeSpecHash` recomputed equal) | all status ConfigMaps recreated within one resync | IT-CTRL-10 |
| IT-FI-25 | Reveal ExternalSecret never Ready (new) | ESO up but provider returns errors for the reveal key only | E16 503 `secretStoreUnavailable` after `secrets.reveal.timeout`; no leftovers after sweep; other Credential ops unaffected | — | IT-SW-12/22 |
| IT-FI-26 | LLM provider down | — | — | **Withdrawn (2026-12-10 r2–r5: no LLM route; provider failure is a kagent concern passed through the proxy unchanged — covered by IT-FI-27-style pass-through, `00` §14.2, §18.2)** | — |
| IT-FI-27 | Slow agent behind `adc-ingress` (new) | `stub-llm #script:delay 400` with sync call | proxy/`adc-ingress` timeouts as configured (proxy upstream timeout ≥ agentgateway route timeout); client receives 504 from the layer with the shortest timeout, recorded per layer; SSE keeps alive via upstream events | — | D-Q-15; SP-20 |
| IT-FI-28 | DNS provider down (new r2–r5) | toxiproxy reset between external-dns and `stub-dns`; create Endpoint `ep-new` (both sides, new hostname variant) | ingress routes created; `DNSReady=False, DNSPending` then `DNSError` after the check timeout (Endpoint `Error`); existing records and existing Endpoints keep working; console mutations unaffected | provider back → records created, `DNSReady=True` within `Tc_edge` | GAP-33; V-26; 06 §8 |
| IT-FI-29 | Side ingress Gateway missing (new r2–r5) | delete Gateway `adc-internal` (break-glass) | all Endpoints with the internal side `IngressReady=False, RouteRejected` (Endpoint `Error`); external side unaffected; the proxy keeps serving direct calls; no route deletions by the controller | Gateway restored → routes re-accepted, `IngressReady=True` without console action | 04 §3.7 failure modes; IT-RA-24 |
| IT-FI-30 | Proxy route table stale on all replicas (new r2–r5) | NetworkPolicy blocks both proxy replicas from the API server; disable `ep-bearer` and subscribe a Worker to `ep-open` | proxies keep serving the old table (disabled Endpoint still served, new route 404) — documented; all Endpoints whose hash changed `ProxyConfigStale`; UI shows "proxy configuration not loaded" (IT-UI-23); `/readyz` stays 200 (a table is loaded) | unblock → new table applied atomically; conditions `Loaded` | FR-181; 04 §3.17 config reload |
| IT-FI-31 | Endpoint Credential provider failure (new r2–r5) | make the store of `ep-bearer-token` fail and delete the materialised Secret | `ep-bearer` answers 503 (IT-PROXY-48), other Endpoints unaffected; Credential `SecretResolved=False`; Endpoint `ReferencesResolved=False` / `ProxyConfigLoaded=False` | store back → Secret re-materialised, `ep-bearer` serves again without proxy restart | 04 §3.17 failure modes; I-48 |
| IT-FI-32 | Generated inbound policy not accepted (new r6) | T3: make agentgateway reject `<a>-ep-<e>-webhook` (test-only invalid CEL injected via a build tag of the generator) while the route stays accepted | the controller reports the (Endpoint, Runtime Agent) pair as not routed (`routed=false`, Worker `Degraded`) from the policy status (proposed, §8 I-60); deliveries reaching kagent unconverted are answered with kagent's JSON-RPC error (no task created, no `202`) — the threat T-28 is visible, not silent | valid policy restored → `routed=true` within `Tc_route`; deliveries converted again | 04 R-24, T-28; 06 §8; V-32 |
| IT-FI-33 | One of two proxy instances down (new r6) | T3 variant I2: scale `adc-inbound-external` to 0 | external Endpoint URLs fail at the side ingress (503); internal side fully served by `adc-inbound-internal`; Endpoints enabled on the external side `ProxyConfigLoaded=False, ProxyNotReady`; internal-only Endpoints unaffected | scale up → external served within `Tc_reload` | `00` §18.3; FR-188; 04 §3.17 failure modes |

---

## 6. Spikes required before tests can be finalised

Each spike is a small, throw-away-but-recorded test suite in `test/spikes/<id>/` run on T3 against
the platform's versions (S6). Its **outcome** is (a) a recorded fixture or a confirmed bound used
by the dependent ITs and (b) an update of 04/06 (resolve the GAP/V item or switch to the
documented fallback). Spikes marked **blocking** must pass (or the fallback be chosen) before the
listed ITs can have fixed expected results. *Revised 2026-12-10:* SP-04, SP-09, SP-10 withdrawn
with the console invocation path; SP-22…SP-28 added. *Revised 2026-12-10 r2–r5:* SP-22 withdrawn
(LLM route and reasoning injection withdrawn); SP-29…SP-33 added for GAP-33…36 / V-24…V-29;
sources mapped to the 06 GAP-01…36 / V-1…29 lists. *Revised 2026-12-10 r6:* SP-34…SP-37 added
for GAP-37, GAP-38 / V-32, V-30 and V-31; SP-23, SP-31, SP-32 re-scoped (agent card not routed,
extra path and query dropped by agentgateway, webhook acceptance without accept timeout);
SP-33 no longer blocking (V-29 closed); sources mapped to GAP-01…38 / V-1…32.

| Spike | Source item | Must prove (as test cases) | Blocks | Fallback if disproved |
|---|---|---|---|---|
| **SP-01** (blocking) | 06 GAP-07; 06 V-4, V-5 | (1) `apiKeyAuthentication` attached per HTTPRoute (via policy `targetRefs`) authenticates a key from the referenced Secret(s) → 200, any other key → 401; (2) the chosen Secret layout (06 §2.4: one Secret `adc-gwkeys-<c>` per Connection, one key per agent) is accepted — also test the fallback layout (label `secretSelector`, one Secret per agent) and record which works; (3) `sha256:`-hashed keys accepted; (4) adding/removing a key or label takes effect within a measured bound (sets `Tc_route`); (5) two routes with different key sets are independent; (6) the key header is removable before upstream (`RequestHeaderModifier`) | IT-EGW-06/07/11, IT-RAG-06/09 | CEL `authorization` on API-key metadata; per-Worker listener; Istio ambient (R-01) |
| **SP-02** (blocking) | 06 GAP-07; 06 V-3 | kagent EgressPolicy `authentication{header: X-ADC-Gateway-Token, prefix: ""}`: (1) request **with** placeholder value → header replaced with the Secret value; (2) request **without** the header → recorded behaviour (added or not); (3) request with a non-placeholder value → replaced or forwarded (security-relevant); (4) value change in the Secret propagates live | IT-EGW-15, IT-TEL-05, generated prompt section text (IT-PRS-01/10) | always-inject proxy sidecar; per-agent gateway listener |
| SP-03 (*Revised 2026-12-10 r2–r5*) | 06 GAP-17; 06 V-13 | Runtime Agent with `egressPolicyRefs` (gateway origin only) can still reach its Model provider origin (kagent adds the model destination itself, `anthropic.baseUrl` = Model endpoint or provider default) with the key from `apiKeySecret`; arbitrary origin denied | IT-EGW-17, IT-RAG-01/06/07 goldens | add the provider origin as an extra EgressPolicy destination |
| SP-04 | 06 GAP-11 | — | — | **Withdrawn (2026-12-10: no console push callbacks; GAP-11 is a caller concern)** |
| **SP-05** (blocking, *Revised 2026-12-10 r2–r5*) | 06 GAP-18, GAP-36; 06 V-9, V-10 | kagent trusted-proxy mode with the **proxy-issued** JWT: header (`inbound.proxy.identityHeader`), required claims (`sub` = `endpoint:<e>`, `exp`, `iss`?, `aud`?), key distribution (`kid`), behaviour for unknown key; task/session ownership by `sub`; A2A Service name/port behind `adc-ingress` | IT-IDF-02, IT-PROXY-17/23, `kagent-*-send.jsonl` | ServiceAccount TokenReview mode (04 R-03) |
| SP-06 (*Revised 2026-12-10 r2–r5*) | 06 GAP-19 | agentgateway `backend.auth.aws` signs requests with a per-Connection credential from a materialised Secret for one read-only API (e.g. STS GetCallerIdentity) | IT-EGW-09 (SigV4 variant) | SigV4 Connections unsupported in the MVP (`NotSupported`) |
| **SP-07** (blocking, *Revised 2026-12-10 r2–r5*) | 06 GAP-20 | after updating a materialised Secret: (1) ModelConfig `status.secretHash` changes and the next inference uses the new provider key without Agent restart; (2) EgressPolicy-injected gateway token updates live; (3) agentgateway `backend.auth` and `apiKeyAuthentication` pick up new Secret data; (4) the proxy picks up rotated Endpoint Credentials (webhook secret, bearer token); measure bounds (sets `Tc_rotate`) | IT-ESO-05/06, IT-EGW-10/11, IT-PROXY-10/41, IT-CTRL-17 | adapter bumps an Agent annotation to force a revision (R-09); proxy re-reads Secrets on a timer |
| SP-08 (*Revised 2026-12-10 r2–r5*) | 06 GAP-21 | where token usage appears for the kagent harness (A2A task metadata vs GenAI metrics); inference does not pass agentgateway | IT-TEL-08/09 token metric | best effort; documented gap |
| SP-09 | 06 GAP-16; V-8 | — | — | **Withdrawn (2026-12-10: no console SSE relay; GAP-16 and V-8 withdrawn)** |
| SP-10 | 06 GAP-22 | — | — | **Withdrawn (2026-12-10: no invocation history; GAP-22 withdrawn)** |
| **SP-11** (blocking, *Revised 2026-12-10 r2–r5*) | 06 GAP-23 | one agent call with an egress call yields one trace id across side ingress → proxy span → `adc-ingress` span → kagent spans → egress route span → `traceparent` at `echo-origin` | IT-TEL-05/06 | correlate by `adc.*` baggage/log fields; document broken parentage |
| SP-12 | 06 GAP-24 | attribute carrying the agent name on kagent spans/logs | IT-TEL-05, dashboards | collector `transform` from resource attributes/pod labels |
| SP-13 | 06 GAP-25 | agentgateway tracing/access-log attribute names (route name, rule `sectionName`, status) | IT-EGW-16, IT-TEL-08 (`adc_egress_requests_total`) | derive from route name via `k8sattributes`/log parsing |
| SP-14 (*Revised 2026-12-10*) | 04 ASM-02, ASM-03 | ArgoCD `Application.status` fields used by ArgoStatusReader; `argocd.argoproj.io/refresh: normal` triggers refresh; per-resource status keyed by ConfigMap name `<kind>.<name>` | IT-ARGO-01, IT-OS-16, IT-GIT-14, IT-FI-05/06 | webhook-based refresh only |
| SP-15 (*Revised 2026-12-10*) | 04 ASM-04, ASM-05; 06 V-1 | ESO version fields: `force-sync` annotation, `target.template.data` with `b64enc`, `PushSecret` `deletionPolicy` (Delete and the never-delete variant), `remoteRef.version`, `remoteRef.property`; behaviour with Kubernetes-backed and fake providers | IT-ESO-02/05/07/08/11, IT-RA-04, IT-SW-04/13 | delete-and-recreate ExternalSecret for refresh; explicit remote delete by the CredentialStore |
| SP-16 (*Revised 2026-12-10 r2–r5*) | 06 V-2, V-6, V-10, V-12; GAP-15 | Service DNS/port created for Gateways `adc-egress` and `adc-ingress` (the proxy upstream); kagent A2A Service for `adc-kagent-a2a`; kind referenced by `policies.tls.caCertificateRefs`; ReferenceGrant needs for inbound routes | IT-EGW-01/12, IT-RAG-32, goldens | set base URLs explicitly; CA via ConfigMap |
| SP-17 (*Revised 2026-12-10 r2–r5*) | 06 V-11 | effect of Agent delete/recreate (Worker delete + re-create with the same name) on existing Sessions and running tasks | UI delete-confirmation text; IT-RA-27 (no recreate on image change) | warn "sessions are lost" |
| SP-18 | 06 GAP-26; 06 V-15 (raised in §8 I-25) | editing a prompt-library ConfigMap included by an AgentTemplate triggers a new kagent revision (or is read per request) so FR-066 holds without touching the Agent | IT-RAG-26, AC-PROMPT-04 | adapter writes a content-hash annotation on the AgentTemplate |
| SP-19 | 06 GAP-13; 06 V-7 | query-parameter credential injection field in `backend.auth` | IT-EGW-09, IT-RA-07 | header injection only (MVP) |
| SP-20 (*Revised 2026-12-10 r2–r5*) | 04 ASM-09 (MVP profile, manual) | AWS API Gateway HTTP API integration timeout vs webhook `202` and sync/streaming calls through the external side | IT-FI-27, IT-EDGE-06; AC-INST-10 / D-Q-15 | ALB/NLB path for the external side |
| SP-21 (*Revised 2026-12-10 r2–r5*) | 06 GAP-27; 06 V-28 (V-14 resolved) | this project's harness image (`golang-adk` + `curl`, `jq`) built for the installed kagent release runs as UID 65532; a `stub-llm`-driven agent can (1) issue an HTTP request with `X-ADC-Gateway-Token` placeholder to the egress base URL with `curl` and (2) run `git clone/fetch/push` with `http.extraHeader` | IT-HIMG-01…04, IT-EGW-15, IT-PRS-10, all T3 egress/git tests, 08 AC-EGRESS/AC-GITREPO | pin the previous image/kagent pair (R-23) |
| SP-22 | 06 GAP-01; V-16, V-17, V-18 | — | — | **Withdrawn (2026-12-10 r2–r5: LLM route and reasoning injection withdrawn; V-16…V-18 withdrawn; effort values beyond `default` wait for the upstream kagent PR, GAP-01)** |
| **SP-23** (blocking, *Revised 2026-12-10 r6*) | 06 GAP-30; V-19 | inbound A2A via `adc-ingress` HTTPRoute rule `ep-<e>` + `URLRewrite` to `/agents/adc-runtime/<a>` on `adc-kagent-a2a` (plus the generated `<a>-inbound-rewrite` policy): `SendMessage` (with and without `configuration.returnImmediately`), `SendStreamingMessage`, `GetTask`, `CancelTask` and the push-notification-config methods work with header `A2A-Version: 1.0`; SSE not buffered; identity header passed. *(Agent card through Endpoints: Withdrawn r6 from the MVP — not routed, D-Q-42, `06` I-06-23; the card URL check moves to the post-MVP card rule.)* | IT-RAG-32, IT-PROXY-17…20, IT-IGW-02 | proxy routes directly to the kagent A2A Service (no `adc-ingress`) — contradicts `00` §18.3, needs product-owner agreement |
| SP-24 (new) | 06 GAP-29; V-23, V-1 | ESO with an external-provider-like store: PushSecret writing **one property** of an existing entry without touching other properties; never-delete policy leaves the entry on PushSecret deletion; reveal via short-lived ExternalSecret with `force-sync`; property → key mapping for the Kubernetes-backed store | IT-SW-17/19, IT-ESO-03/11/12/13 | existing entries read-only (writes 409) until supported by the provider |
| SP-25 (new) | 06 GAP-31 | a kro ResourceGraphDefinition or Crossplane Composition can compose the † runtime objects from a console CR, and the controller's `ComposesRuntimeObjects` switch avoids double ownership | IT-SWAP-07, IT-RA-20 | stay on ConfigMap backend (MVP); post-MVP item |
| SP-26 (new) | 06 GAP-32; V-20, V-21 | the VAP CEL for envelope rules works on the platform's Kubernetes version (ConfigMap `data` access, `oldObject` for kind immutability); ArgoCD applies ConfigMaps carrying controller finalizers without perpetual OutOfSync and prunes correctly | IT-ADM-12…16, IT-FI-07 | ArgoCD `ignoreDifferences` on `metadata.finalizers`; optional webhook for envelope rules |
| SP-27 (new) | 06 GAP-28 | default-template Skills/MCP tools that need egress (e.g. `stub-mcp`, `adc-test-skill`) reach their targets only through Connections or explicit Helm-provided egress | IT-RAG-34, IT-RAG-27 | document that default-template tools must be in-cluster |
| SP-28 (*Revised 2026-12-10 r2–r5*) | 06 V-22; GAP-10 | the agentgateway field for per-route concurrency limits on inbound routes (`<a>-inbound-limits`, `maxConcurrentInvocations`) and its rejection status | IT-PROXY-26, IT-RAG-32 | rate limit (requests/min) instead of concurrency |
| **SP-29** (blocking, new r2–r5) | 06 GAP-33; V-26 | external-dns with the Gateway API HTTPRoute source publishes exactly one record per side hostname from `adc-ep-*` routes (`sync` policy, ownership TXT); required annotations (target, TTL); deletion behaviour when the last route of a hostname disappears; how DNS readiness is observed (`fake-dns-check` contract) | IT-RA-25, IT-RAG-42, IT-EDGE-02/03, IT-FI-28 | `DNSReady` `NotManaged` for all sides; the platform creates the side records once (D-Q-34) |
| SP-30 (new r2–r5) | 06 V-27; GAP-30, GAP-33 | the side ingress layers (side Gateways; dev Cloudflare tunnel; MVP AWS API Gateway, manual) preserve path and query byte for byte and do not buffer SSE | IT-EDGE-06, IT-PROXY-18/46 (T3 through the ingress) | document unsupported ingress layers; streaming only on the internal side |
| **SP-31** (blocking, new r2–r5; *Revised 2026-12-10 r6*) | 06 V-24 (re-scoped r6); GAP-34 resolved | `/<e>/<a>/x/%2F?b=2&a=1` passes side ingress and proxy and reaches **agentgateway** byte for byte (access log of `adc-ingress`: raw target, no decoding, re-encoding, reordering; trailing slash kept; no normalisation policy on `adc-ingress`), and the A2A backend (`agent-recorder`, variant R) receives exactly `POST /agents/adc-runtime/<a>` — no extra path, no query. *(Former expectation `/agents/adc-runtime/<a>/x/%2F?…` and kagent's 404 for remainders: Withdrawn (2026-12-10 r6: `00` §18.3 — agentgateway processes path and query and does not pass them to kagent).)* Query removal itself: SP-36 | IT-PROXY-46/47, IT-IGW-01, IT-RAG-32 | proxy forwards remainders; the agentgateway normalisation found is documented in `06` V-24 |
| **SP-32** (blocking, new r2–r5; *Revised 2026-12-10 r6*) | 06 V-25; GAP-35 | kagent honours the A2A 1.0 request form: `SendMessage` + `configuration.returnImmediately: true` returns a Task without waiting (incl. the path without an accepted task); plain `SendMessage` returns the final result; `SendStreamingMessage` streams; for **webhook** Endpoints the converted `SendMessage` returns the accepted task promptly enough for the `202 {taskId}` of the agentgateway policy (no accept timeout in the MVP, GAP-38) | IT-PROXY-17/19/45, IT-IGW-04, `kagent-*-send-async.jsonl` | document mode limits for `open`/`bearer-token`; for webhooks the proxy-side accept timeout of the D-Q-39 fallback (Conditional row IT-PROXY-53) |
| SP-33 (new r2–r5; *Revised 2026-12-10 r6: not blocking*) | 06 V-29 (closed r6); GAP-36 (closed r6) | task/session visibility in kagent trusted-proxy mode when callers share `endpoint:<e>`: `GetTask`/`ListTasks` of another caller's task, `contextId` reuse across callers — **documentation only** (shared identity accepted, `00` §18.5) | IT-PROXY-23 (observations recorded, not asserted) | — (accepted: one Endpoint per caller to differentiate callers, FR-173) |
| SP-34 (new r6) | 06 GAP-37; V-31 (provider side) | kagent `ModelConfig` CRD of the installed release (envtest schema + kind apply): only `spec.openAI.reasoningEffort` exists as a typed effort field; its enum equals the adapter's `EffortValues["openai"]` (`none`, `minimal`, `low`, `medium`, `high`, `xhigh`); `Anthropic` and the other providers have no effort field; a ModelConfig with an unknown effort value is rejected by the CRD | IT-RA-01, IT-MCAT-06, IT-RAG-49/50 | restrict `EffortValues["openai"]` to the CRD enum found; Anthropic stays `default` only (GAP-01) |
| **SP-35** (blocking, new r6) | 06 GAP-38; V-32; 04 R-24, D-Q-39 | the generated webhook policy `<a>-ep-<e>-webhook` on the platform's agentgateway: (1) conditional `directResponse` is evaluated **before** the request transformation on the same rule (signed JSON-RPC body → `400 {"error":"modeNotAllowedForEndpointType"}`, nothing reaches the backend); (2) the CEL body transformation produces an A2A 1.0 `SendMessage` with `configuration.returnImmediately: true`, `ROLE_USER`, text = preamble + header lines + raw body (escaped literals; quotes, newlines, non-UTF-8 bytes, empty body, 1 MiB body within the buffer limit); `Content-Type` and `A2A-Version: 1.0` set; (3) the response transformation runs for the `a2a` backend and yields `202 {"taskId"}` from kagent's response (JSON path `result.task.id` recorded), and only when the response has a `result` (JSON-RPC errors unchanged); (4) non-POST answered `405` (`Allow: POST`) by the first conditional `directResponse` (06 I-06-29) | IT-IPG-02/04, IT-IGW-03…08, IT-RAG-48 | **D-Q-39 fallback**: proxy-side classification, conversion, dedupe and accept timeout (Conditional rows IT-MODE, IT-WCONV, IT-PROXY-52…54); needs product-owner agreement |
| **SP-36** (blocking, new r6) | 06 V-30; 04 R-26 | `AgentgatewayPolicy <a>-inbound-rewrite` (`traffic.transformation.request.set` `:path` = CEL string literal, `targetRefs` by `sectionName`) replaces path **and** query on the `a2a` backend; order relative to the rule's `URLRewrite ReplaceFullPath`; one policy with several `targetRefs` (one per rule) applies to each rule | IT-IPG-01, IT-IGW-01, IT-RAG-47, SP-31 | `URLRewrite` only: the query reaches kagent (ignored by kagent) — documented deviation per `06` V-30; IT-IGW-01 expectation parameterised |
| SP-37 (new r6) | 06 V-31; 04 R-25 | for each `openai` entry of the fixture models list (08 §4.1: `stub-o1`, `stub-o2`) and, on S6, for each model of the platform's Helm values: `spec.openAI.reasoningEffort` + `maxCompletionTokens` reach the provider as `reasoning_effort` (Chat Completions) or `reasoning.effort` (Responses); effort `default` sends neither; record the kagent client used (Chat Completions vs Responses) and provider rejections of listed values | IT-RAG-49…51, IT-MCAT-06 | remove rejected values from the Helm list (start-up check stays); document per model (R-25) |

**GAP / V coverage** (*rebuilt 2026-12-10 r2–r5; revised r6*). Every open 06 item maps to a spike or a test:

| 06 item | Covered by |
|---|---|
| GAP-01 (Anthropic effort values other than `default`) | IT-RAG-02 (nothing sent for `default`), IT-MCAT-04 (Anthropic effort in the Helm list refused at start-up), IT-API-40, IT-UI-19; no spike (upstream kagent PR) |
| GAP-02, GAP-05, GAP-08, GAP-16, GAP-22 | withdrawn (IT-RAG-03/21, IT-RA-11, IT-CC-03, SP-09/10 withdrawn); harness image change without recreation: IT-RA-27 |
| GAP-03, GAP-04, GAP-09, GAP-14 (design decisions, no runtime unknown) | goldens IT-RAG-* (behaviour pinned) |
| GAP-06 (inbound auth outside kagent) | IT-WV, IT-EAUTH, IT-PROXY-01…16/40…43, IT-PROXY-55…60 |
| GAP-07 | SP-01, SP-02 |
| GAP-10 (concurrency limit) | SP-28; IT-PROXY-26 |
| GAP-11 (push notifications) | caller concern; IT-PROXY-19 (polling pass-through) |
| GAP-12 (redirects) | IT-EGW-14 |
| GAP-13 (query injection) | SP-19; IT-EGW-09 |
| GAP-15 (policy/backend status) | SP-16 |
| GAP-17 | SP-03; IT-EGW-17 |
| GAP-18 | SP-05; IT-PROXY-23/25, IT-IDF |
| GAP-19 | SP-06 |
| GAP-20 | SP-07 |
| GAP-21 | SP-08 |
| GAP-23, GAP-24, GAP-25 | SP-11, SP-12, SP-13 |
| GAP-26 | SP-18 |
| GAP-27 (resolved by own harness image) | SP-21; IT-HIMG |
| GAP-28 | SP-27 |
| GAP-29 | SP-24 |
| GAP-30 | SP-23, SP-30; IT-EDGE-06, IT-PROXY-18 (agent-card URL part withdrawn r6 with IT-PROXY-20: card not routed, D-Q-42) |
| GAP-31 | SP-25 |
| GAP-32 | SP-26 |
| GAP-33 (ingress and DNS per side) | SP-29, SP-30; IT-RA-23…25, IT-RAG-39…42, IT-EDGE, IT-FI-28/29 |
| GAP-34 | **resolved r6** (`00` §18.3: path remainder and query go to agentgateway only) — regression tests SP-31, IT-PROXY-46/47, IT-IGW-01 |
| GAP-35 (mode honouring) | SP-32; IT-IGW-02/04 (IT-PROXY-45 withdrawn r6) |
| GAP-36 (shared principal per Endpoint) | **closed r6** (accepted, `00` §18.5); IT-IDF-02, IT-PROXY-23 (SP-33 documentation only) |
| GAP-37 (effort for providers without a kagent field, new r6) | SP-34; IT-MCAT-04/06, IT-RA-01, IT-HELM-16 |
| GAP-38 (webhook conversion in agentgateway, new r6) | SP-35; IT-IPG-02…04, IT-IGW-03…08, IT-RAG-48; fallback D-Q-39: Conditional IT-MODE, IT-WCONV, IT-PROXY-52…54 |
| V-1 | SP-15, SP-24 |
| V-2, V-6, V-10, V-12 | SP-16 (V-10 also SP-05) |
| V-3 | SP-02 |
| V-4, V-5 | SP-01 |
| V-7 | SP-19 |
| V-8, V-16, V-17, V-18 | withdrawn |
| V-9 | SP-05 |
| V-11 | SP-17 |
| V-13 | SP-03 |
| V-14 | resolved in 06 (no HTTP tool) — IT-HIMG-01 |
| V-15 | SP-18 |
| V-19 | SP-23 |
| V-20, V-21 | SP-26 |
| V-22 | SP-28 |
| V-23 | SP-24 |
| V-24 (re-scoped r6) | SP-31; IT-IGW-01 |
| V-25 | SP-32 |
| V-26 | SP-29 |
| V-27 | SP-30 |
| V-28 | SP-21; IT-HIMG-02/04, IT-RA-27 |
| V-29 | **closed r6** (SP-33 documentation only) |
| V-30 (new r6) | SP-36; IT-IGW-01, IT-IPG-01 |
| V-31 (new r6) | SP-37, SP-34; IT-RAG-49…51 |
| V-32 (new r6) | SP-35; IT-IGW-03…08, IT-IPG-02 |


---

## 7. Traceability

### 7.1 Interface method → IT IDs

*Revised 2026-12-10:* rebuilt for 04 §4.2 as revised. *Rebuilt 2026-12-10 r2–r5:* RuntimeAdapter
`ApplyEndpoint`, `PlatformTemplate` (was `DefaultTemplates`), `WorkerDesired.Subscriptions`,
`EndpointDesired`; C17 `EndpointAuthenticator`, `ModeClassifier`, `WebhookConverter`, routing
table 06 §6.5; C18 `EndpointResolver` rewritten. Withdrawn interfaces (ClusterReader, the former
write-only interface's `Read`, RuntimeAdapter.RuntimeRef, RuntimeClient, InvocationService,
ConnectorCatalog, CallerAuthenticator, the per-Model system values) are listed once at the end
with their withdrawn IT IDs. *Revised 2026-12-10 r6:* `InboundPolicyGenerator` (04 §4.2.16),
`ModelCatalog` (04 §4.2.17), `KindDefaults` / `NewPolicyEngine` and `HeaderFilter` added;
`ModeClassifier` / `WebhookConverter` marked Conditional (D-Q-39); `SubPaths`, `AdminOnlyKinds`
and `generateCredential` listed as withdrawn.

| Interface.method (04 §4.2) | IT IDs |
|---|---|
| Authenticator.BeginLogin | IT-AUTHN-01/02/03 |
| Authenticator.CompleteLogin | IT-AUTHN-04/05/06; IT-FI-15 |
| Authenticator.Authenticate | IT-AUTHN-07/08/09/10/12; IT-PM-08; IT-FI-15 |
| Authenticator.Logout | IT-AUTHN-11 |
| PolicyEngine.AuthorizeChange (contains rules) | IT-PE-01…11/14…16/18…20; IT-PM-01…08; IT-OS-11; IT-SWAP-02 |
| PolicyEngine.AuthorizeChange — Endpoint rules (admin-only under the shipped defaults, update/enable/disable, subscribe/unsubscribe AS-11, `credentialRef` AS-12, delete with adminRelate) | IT-PE-22…26; IT-PM-01/02/12/13/14; IT-OS-24; IT-UI-24/25 |
| KindDefaults.AdminOnlyCreate / NewPolicyEngine (configured per-kind defaults, r6) | IT-PE-09/22/27…31; IT-PM-01/12/15/16; IT-CODEC-04; IT-CTRL-19; IT-HELM-17; IT-UI-02/27 |
| PolicyEngine.AuthorizeAction | IT-PE-12/13; IT-PM-01/09; IT-API-10/20/21/38 |
| PolicyEngine.AllowedActions | IT-PE-06/21; IT-PM-04; IT-UI-01…09/23/25 (via generated resources) |
| ObjectStore.Snapshot (incl. Endpoint indexes) | IT-OS-01…04/20/22/23; IT-API-06/09 |
| ObjectStore.Mutate | IT-OS-05…15/19/24; IT-GIT-01…11/16/17; IT-API-05/13/20/26/34/35/37/40/42/43/45; IT-FI-01/02/19 |
| ObjectStore.Status | IT-OS-16/17/21; IT-GIT-13/14; IT-SWAP-05; IT-FI-05/10/23 |
| ObjectStore.Watch | IT-OS-18 |
| GitOpsWriter.Head | IT-GOW-01; IT-FI-03 |
| GitOpsWriter.Commit | IT-GOW-02…09/11/12/13; IT-GIT-03…08/15 |
| GitOpsWriter.ReadTree | IT-GOW-10 |
| ObjectCodec.Encode | IT-CODEC-01/02/03/10; IT-GOW-05; IT-GIT-01/02; IT-SWAP-02 |
| ObjectCodec.Decode / DecodeLive | IT-CODEC-03…07/11/12; IT-OS-19; IT-CTRL-08/16; IT-SWAP-02 |
| ObjectCodec.Path | IT-CODEC-08; IT-SWAP-02/03 |
| ObjectCodec.Schema / SupportedSchemaVersions | IT-CODEC-09; IT-ADM-06 (webhook variant) |
| StorageBackend.Get / List | IT-SB-01/02/03/07; IT-OS-16/17 |
| StorageBackend.Watch | IT-SB-04; IT-CTRL-01 |
| StorageBackend.Capabilities | IT-SB-05; IT-RA-20; IT-SWAP-01/07 |
| StorageBackend.RequiredClusterObjects | IT-SB-06 |
| StorageBackend.Name / selection | IT-SB-08; IT-SWAP-03 |
| StatusStore.PutStatus | IT-SS-01…04/07/09/10/11; IT-CTRL-04/09/10/14; IT-FI-23/24 |
| StatusStore.GetStatus | IT-SS-05; IT-OS-16/21 |
| StatusStore.DeleteStatus | IT-SS-06/08; IT-RAG-18 |
| ArgoStatusReader.ArgoApplication | IT-ARGO-01/05; IT-GIT-14; SP-14 |
| ArgoStatusReader.RequestRefresh | IT-ARGO-02/03; IT-FI-06 |
| ArgoStatusReader.HasSynced | IT-ARGO-04; IT-OS-17 |
| CredentialStore.Put (managed, existing, overwrite guard, pinned) | IT-SW-02…08/14…17; IT-ESO-01/02/03/05/13; IT-API-11/13/14/20/26/27 |
| CredentialStore.Generate (incl. Endpoint Credentials, on the Credential only) | IT-SW-09/10/11/16/23; IT-API-28/39; IT-GIT-08; IT-ESO-06 |
| CredentialStore.Reveal | IT-SW-12/19/20/22; IT-API-10/21/38; IT-ESO-03/12; IT-AUD-03; IT-FI-08/25 |
| CredentialStore.Meta | IT-SW-12/16/18 |
| CredentialStore.Delete | IT-SW-13; IT-ESO-08/09/11; IT-API-13; IT-FI-04 |
| CredentialStore.WriteSystemValue / DeleteSystemValue (gateway tokens, identity key) | IT-SW-21 |
| PromptRenderer.Render | IT-PR-01…07; IT-PRS-01…07/09/10/12 |
| RuntimeAdapter.Capabilities (`MaxDistinctPromptRefs` 18 − D, `EffortValues`, `Providers`, `CallerProtocol`, `RequestForms`, `InboundRewritePath`, `AgentCardRouted`; `SubPaths` withdrawn r6) | IT-RA-01; IT-PRS-05; IT-API-17/25; IT-RAG-38; IT-MCAT-04/06; IT-EP-11; IT-UI-19; SP-34 |
| RuntimeAdapter.ApplyCredential | IT-RA-02/03; IT-ESO-01/07/15; IT-RAG-41 |
| RuntimeAdapter.RefreshCredential | IT-RA-04; IT-ESO-05; IT-EGW-10; IT-CTRL-17 |
| RuntimeAdapter.ApplyModel (ModelConfig; effort `default` → nothing; OpenAI `reasoningEffort`) | IT-RA-05; IT-RAG-01/02/49…51; IT-CTRL-18; IT-EGW-17 |
| RuntimeAdapter.ApplyPrompt | IT-RA-06; IT-RAG-04/26 |
| RuntimeAdapter.ApplyConnection (Connection and GitRepository) | IT-RA-07/08; IT-RAG-09…12; IT-EGW-01…14 |
| RuntimeAdapter.ApplyWorker (incl. default-template merge, `WorkerDesired.Subscriptions` → inbound rules and generated policies) | IT-RA-09/10/26/30; IT-RAG-05…08/15/17/19/25/32/34/35/36/38/43/45/47/48; IT-EGW-07 |
| RuntimeAdapter.ApplyEndpoint (`EndpointDesired`: ingress route per side to the serving proxy instance, DNS hand-off, `ProxyHash`) | IT-RA-18/23/24/25/29; IT-RAG-39/40/42/43/44/52; IT-CTRL-14; IT-EDGE-01…05; IT-FI-28/29 |
| RuntimeAdapter.ApplyInbound (routing table 06 §6.5) | IT-RA-17/29; IT-RAG-33/46; IT-CTRL-11; IT-RT-01/11…14 |
| RuntimeAdapter.PlatformTemplate (`TemplateSummary`) | IT-RA-19; IT-API-23; IT-RAG-34…36; IT-UI-17 |
| RuntimeAdapter.Delete | IT-RA-12/28; IT-RAG-18 |
| RuntimeAdapter.SetupWatches | IT-RA-14/27; IT-RAG-22/35 |
| WebhookVerifier.Verify (C17) | IT-WV-01/02/04…08; IT-EAUTH-03; IT-PROXY-02…04/10 |
| RouteTable load / lookup (C17) | IT-RT-01…14; IT-PROXY-05/11/24/28/29/37/49/58/59; IT-FI-22/30/33 |
| EndpointAuthenticator.Authenticate / Type — `open` | IT-EAUTH-01; IT-PROXY-42 |
| EndpointAuthenticator.Authenticate / Type — `bearer-token` | IT-EAUTH-02/04/05/06/08; IT-PROXY-09/40/41 |
| EndpointAuthenticator.Authenticate / Type — `webhook` | IT-EAUTH-03/05/06; IT-PROXY-01/02/09/10 |
| EndpointAuthenticator plug-in seam | IT-EAUTH-07 |
| ModeClassifier.Classify — *withdrawn r6 from the proxy; Conditional (D-Q-39)* | IT-MODE-01…07; IT-PROXY-54 |
| WebhookConverter.Convert — *withdrawn r6 from the proxy; Conditional (D-Q-39)* | IT-WCONV-01…05; IT-PROXY-54 |
| HeaderFilter.Filter (r6) | IT-PROXY-56; IT-IDF-01/05; IT-IGW-11 |
| InboundPolicyGenerator.Generate (C7, 04 §4.2.16, new r6) | IT-IPG-01…08; IT-RA-30; IT-RAG-15/47/48; IT-IGW-01…11; IT-FI-32; SP-35, SP-36 |
| ModelCatalog.List (04 §4.2.17, new r6) | IT-MCAT-01/05; IT-API-41; IT-UI-19 |
| ModelCatalog.Check | IT-MCAT-02/05; IT-API-40; IT-CTRL-18; IT-ADM-18 |
| ModelCatalog.DefaultEffort | IT-MCAT-03; IT-API-40/45 |
| NewModelCatalog (start-up validation) | IT-MCAT-04/06; IT-HELM-16 |
| IdentityForwarder.Forward | IT-IDF-01…06; IT-PROXY-23 |
| EndpointResolver.New | IT-EP-01; IT-HELM-03 |
| EndpointResolver.SideConfigured / EndpointBaseURL — internal side | IT-EP-02/03/06/10; IT-API-22/36 |
| EndpointResolver.SideConfigured / EndpointBaseURL — external side (configured / unset) | IT-EP-04/10; IT-API-25/31; IT-EDGE-04 |
| EndpointResolver.URLs | IT-EP-02/03/04/07/08/09/10/11; IT-API-22/36; IT-CTRL-13; IT-UI-16 |
| EndpointResolver — serving proxy instance per side (r6) | IT-EP-12; IT-RAG-52 |
| EndpointResolver.BasePath | IT-EP-06; IT-RT-09; IT-RAG-39 |
| AuditLogger.Record | IT-AUD-01…06; IT-API-10/19; IT-PM-01 |
| (non-interface) Admission C8 (VAP + optional webhook) | IT-ADM-01…08/10…18 |
| (non-interface) Controller core C6 (incl. EndpointSync) | IT-CTRL-01…20 |
| (non-interface) Inbound Auth Proxy C17 end to end (authentication only, r6) | IT-PROXY-01/02/04/05/08…13/16…19/23…33/35/37…43/46/48…51/55…60; Conditional (D-Q-39) IT-PROXY-52…54; IT-FI-20/21/22/30/31/33 |
| (non-interface) agentgateway inbound processing (generated policies, real traffic, r6) | IT-IGW-01…12; IT-FI-32 |
| (non-interface) Side ingress, DNS and edge | IT-EDGE-01…08 |
| (non-interface) Helm values schema | IT-HELM-01…18 |
| (non-interface) Harness image | IT-HIMG-01…05 |
| (non-interface) Storage modularity | IT-SWAP-01…07 |
| (non-interface) Telemetry C15 | IT-TEL-01, 03…06, 08…14, 16, 17 |
| (non-interface) UI C1 | IT-UI-01…12, 14…29 |
| *Withdrawn:* ClusterReader.* | IT-CR-01…05 (re-homed: IT-SB-01/02, IT-ARGO-01/02/03) |
| *Withdrawn:* former `Read` of the write-only interface (→ CredentialStore.Reveal), `*ExternallyManagedError` | IT-SW-01 |
| *Withdrawn:* RuntimeAdapter.RuntimeRef | IT-RA-13 |
| *Withdrawn:* RuntimeClient.* | IT-RC-01…16 |
| *Withdrawn:* InvocationService.* | IT-INV-01…14; IT-A2A-01…15; IT-TEL-02/07; IT-UI-13 |
| *Withdrawn:* Webhook Receiver C11 | IT-WR-01…16 (re-homed: IT-PROXY-01…16) |
| *Withdrawn (r2–r5):* ConnectorCatalog.List/Get/Instantiate | IT-CAT-01…08; IT-CC-01…13 |
| *Withdrawn (r2–r5):* CallerAuthenticator.Authenticate | IT-CAUTH-01…06 (re-homed: IT-EAUTH-04/06/07, IT-PROXY-37); IT-PROXY-21/22/36 |
| *Withdrawn (r2–r5):* harness override, per-Model LLM route, per-Model gateway keys, reasoning flag | IT-PE-17; IT-PM-10; IT-RA-11/21/22; IT-RAG-03/21/30/31/37; IT-LLM-01…12; IT-ESO-14; IT-TEL-15; SP-22 |
| *Withdrawn (r2–r5):* Connection inbound / Webhook IDs / GitRepository access modes | IT-RAG-13/14; IT-ADM-09; IT-API-15; IT-PROXY-06/14/15; IT-PRS-08/11; IT-WV-03; IT-EP-05 |
| *Withdrawn (r6):* proxy-side mode enforcement, webhook conversion, dedupe, accept timeout, proxy `202`/`400`/`405`, kagent remainder behaviour, agent-card rewrite; `generateCredential`; `AdminOnlyKinds`; `Capabilities.SubPaths` | IT-PROXY-03/07/20/34/44/45/47; IT-MODE-01…07 and IT-WCONV-01…05 (Conditional, D-Q-39); IT-API-30; IT-RA-01 (`SubPaths` part) |

### 7.2 FR / NFR not (fully) covered at system level (08) → IT IDs

| Spec ID | Why 08 does not cover it | IT IDs |
|---|---|---|
| FR-042 (value write-only for those who cannot see) | vacuous under the matrix | IT-PE-12, IT-PE-13 (property `WriteValue ⇒ RevealValue`) |
| FR-172 webhook replay window (optional) | not tested at system level | IT-WV-04, IT-PROXY-04 (delivery-id dedupe: withdrawn r6, IT-IGW-07; fallback IT-PROXY-52) |
| FR-113 (write access decided by token permissions) | reminder only; nothing to enforce | IT-PRS-12, IT-RAG-12, IT-UI-18 |
| FR-114 (workspaces) | future | none (IT-RA-01 asserts `workspaces` not advertised) |
| FR-137 (modular storage backend) | system level covers only the ConfigMap backend (AC-NEUT-06) | IT-SWAP-01…07, IT-SB-08 |
| FR-178 (no fan-out) — property over all subscriptions | system level samples fixtures only | IT-RT-11, IT-RAG-46, IT-PROXY-38 |
| FR-179 (404/401 ordering; 400/405 behind the proxy) | 08 parameter `ORDER_404_401` = `401` (proposed by design, 08 I-23); r6: 400/405 come from agentgateway | IT-PROXY-39/43 (I-46 resolved), IT-IGW-08/10 |
| FR-185 (proxy replaceable by another gateway) | inspection only | IT-EAUTH-07 (plug-in seam), IT-RT-01 (routing table is the only contract) |
| FR-187 (verbatim pass-through) | *Revised r6 (`00` §18.3):* the rest of the path and the query go verbatim **to agentgateway**, which drops them before kagent; 08 AC-ENDPOINT-15 observes both hops (access log, variant R) | IT-PROXY-46/57 (up to agentgateway), IT-IGW-01 (kagent receives the bare path; V-30); IT-PROXY-47 withdrawn r6 |
| FR-054 / FR-056 effort per provider | 08 covers the fixture models (`stub-1`, `stub-o1`, `stub-o2`) | IT-RA-05, IT-RAG-02/49…51 (OpenAI `reasoningEffort`), IT-MCAT-02/04/06 (providers without an effort field only `default`, GAP-37) |
| NFR-007 (central policy module, matrix tests) | inspection only | IT-PE-01…31 (incl. flipped defaults), IT-PM-01 coverage assertion |
| NFR-011 (runtime translation confined to adapter) | inspection only | IT-RAG-29, IT-API-08, IT-UI-15 + depguard rule (packages outside `pkg/runtime/kagent` must not import kagent/agentgateway types) |
| NFR-012 (new runtime = new adapter) | inspection proxy | `contracttest` suite run against an in-memory `fakeadapter`; IT-CTRL-01…20 pass unchanged with it; IT-IPG-06 (adapter without the inbound-policy capability) |
| NFR-043 (streaming overhead) | **withdrawn with the console invocation path** | none (proxy overhead bound in IT-PROXY-18) |
| NFR-044 (webhook → 202 p95 ≤ 2 s) | measured end to end only | IT-IGW-04 (agentgateway `202 {taskId}`; IT-PROXY-45 withdrawn r6) |
| UC-5 2b (push-rights probe, proposed) | not tested | none (no defined outcome) |
| FR-188 (one or two proxies, internal / external) | 08 deploys one proxy (MVP) | IT-PROXY-59, IT-RT-13, IT-RAG-52, IT-HELM-11…13, IT-EP-12, IT-FI-33 (variant I2) |
| FR-191 (header stripping on every type) | 08 checks a sample of headers | IT-PROXY-56, IT-IDF-01, IT-IGW-11 |
| FR-145 / `00` §18.6 per-kind defaults beyond the K / K2 variants | 08 runs K and K2 only | IT-PE-27…31 (flipped and random defaults), IT-PM-15/16 |
| *Withdrawn rows (r2–r5):* FR-121 (template upgrades), NFR-060 (data-driven catalog), FR-088 / Q-31 caller authentication | catalog and caller header withdrawn | IT-CC-13, IT-CAT-08, IT-CAUTH — all withdrawn |

Note: FR/NFR fully covered by 08 are traced there; this document adds lower-level cause tests
for many of them (column "Traces-to" of §2–§5).

### 7.3 Endpoints → IT IDs

| Endpoint (04 §4.3 / §4.4) | IT IDs |
|---|---|
| E1 login/callback/logout | IT-AUTHN-01…06/11 |
| E2 `/api/v1/config` (incl. `kindDefaults`, limits, r6) | IT-API-25; IT-PM-15; IT-UI-02/27/28 |
| E3–E8 object CRUD | IT-PM-01; IT-API-02…09/12/16/17/29/37/40/43/45; IT-GIT-01…10/17 |
| E4 Credential create (with value, overwrite guard) | IT-API-13/14/26; IT-FI-04 |
| E8 delete referenced (incl. Credential used by an Endpoint) | IT-API-12/38 |
| E11 flags | IT-PM-05/12; IT-GIT-05 |
| E12–E17 Credential value ops | IT-PM-09; IT-API-10/11/20/21/27/28/38/39; IT-ESO-03/05/06/12; IT-AUD-03 |
| E18/E19 prompt preview/rendered | IT-PRS-01…07/09/10/12; IT-CTRL-04 |
| E20–E24 invocations | **withdrawn** — absence: IT-API-24 |
| E25–E27 catalog | **withdrawn (r2–r5)** — absence: IT-API-24, IT-UI-26 (IT-CAT, IT-CC withdrawn) |
| E28 system status | IT-FI-01/05 |
| E31 webhooks (console) | **withdrawn** → P1 — absence: IT-API-24 |
| E32 A2A push callback | **withdrawn** — absence: IT-API-24 |
| E33 git push hook | IT-GIT-12 |
| E34 health/readiness | IT-OS-01; IT-SB-01 |
| E37 Worker Endpoint URLs | IT-API-16/22; IT-PM-11/14; IT-EP-08; IT-CTRL-13; IT-UI-16; IT-FI-10 |
| E38 runtime platform | IT-API-23; IT-RA-19; IT-UI-17 |
| E39 create Endpoint | IT-API-31/32/42/44; IT-PM-12/15; IT-EDGE-04; IT-UI-22. *(`generateCredential`: Withdrawn r6 — IT-API-30, the E39 parts of IT-GIT-03/08, IT-SW-23, IT-AUD-06; absence IT-API-44, IT-UI-29.)* |
| E40 list Endpoints | IT-API-33; IT-PM-01 |
| E41 read Endpoint | IT-API-33; IT-PM-01; IT-UI-23 |
| E42 update / disable Endpoint | IT-API-34/42/44; IT-PM-13; IT-RAG-43/44; IT-PROXY-49 |
| E43 delete Endpoint | IT-API-35; IT-PM-01; IT-RA-28; IT-CTRL-15 |
| E44 Endpoint URLs | IT-API-36; IT-PM-11; IT-EP-08; IT-UI-23 |
| E45 available models (new r6) | IT-API-41; IT-MCAT-01; IT-UI-19 |
| P1 webhook delivery on a `webhook` Endpoint | proxy: IT-PROXY-01/02/04/05/08…13/16/43/55…58/60; IT-WV; IT-EAUTH-03; behind the proxy (r6): IT-IGW-01/03…11; Conditional (D-Q-39): IT-PROXY-52…54, IT-WCONV, IT-MODE-02…05 |
| P2 A2A on an `open` / `bearer-token` Endpoint | IT-PROXY-17…19/23…27/35/37…43/46/48/49/55…60; IT-IGW-01/02/09/11; IT-EAUTH-01/02; IT-IDF; IT-EDGE-01/06 |
| P3 agent card (not routed in the MVP, r6) | IT-IGW-08 (404; 405 on `webhook`); IT-EP-02/09/11. *(IT-PROXY-20 withdrawn r6.)* |
| P4 proxy health/readiness | IT-PROXY-13/51/59; IT-RT-04; IT-FI-21/33 |
| P5 proxy `/status` | IT-PROXY-50/59; IT-RT-04/05/13; IT-RA-18; IT-FI-22/30 |

### 7.4 Decisions of 2026-12-10 (`00` §13–§18) → IT IDs

| Decision | IT IDs |
|---|---|
| §13.1 kagent harness default; override admin-only | *superseded by §14.5* — IT-PE-17, IT-PM-10, IT-RA-11, IT-RAG-21 withdrawn |
| §13.2 MCP/Skills via default AgentTemplate, read-only in the console | IT-RA-19; IT-RAG-34…36; IT-API-23; IT-UI-17; SP-27 |
| §13.3 reasoning behind a Helm flag | *superseded by §15.4* — IT-LLM, IT-RAG-30, SP-22 withdrawn |
| §13.4 `curl` and `git` in the harness | *refined by §15.5* — IT-PRS-10; IT-HIMG; SP-21 |
| §13.5 contains relations | IT-PE-02/03/07/10/11/16/18…21/24/25; IT-PM-02/06/14; IT-UI-07/24 |
| §13.6 console setup-only; proxy → agentgateway → agent | IT-API-24; IT-UI-21; IT-PROXY-*; IT-RT; IT-IDF; withdrawn IT-RC/IT-INV/IT-A2A/IT-WR |
| §13.7 endpoint URLs per side | *URL form superseded by §14.1* — IT-EP-01…10; IT-API-22/36; IT-UI-16 |
| §13.8 Credentials read/write incl. existing entries via ESO | IT-SW-12/16…22; IT-ESO-03/11…13; IT-API-20/21/26…29; SP-24 |
| §13.9 branch rules not enforced | *convention withdrawn by §14.3* — IT-PRS-12; IT-UI-18 |
| §13.10 404 vs 401 accepted | IT-PROXY-05/39/43 |
| §13.11 ConfigMap storage behind a modular backend | IT-CODEC; IT-SB; IT-SS; IT-ARGO; IT-SWAP; IT-ADM-12…17; IT-GIT-01/02/16 |
| §14.1 Endpoint object (types `open`/`webhook`/`bearer-token`, sides, one Credential, subscriptions, URL `<base>/<e>/<w>-<m>`) | IT-PE-22…26; IT-PM-12…14; IT-API-31…37 (IT-API-30 withdrawn r6); IT-CODEC-12; IT-OS-23/24; IT-RA-23…30; IT-RAG-32/33/39…48; IT-CTRL-14…16; IT-EP; IT-EAUTH; IT-PROXY-37…43/46/48…51/55…60; IT-IGW; IT-EDGE; IT-UI-22…25 |
| §14.2 no Connection template catalog | IT-CAT and IT-CC withdrawn; absence IT-API-24, IT-UI-26 |
| §14.3 GitRepository thin shell (no access modes, no branch convention) | IT-RAG-12; IT-GIT-17; IT-PRS-12; IT-UI-18 |
| §14.4 Inbound Auth Proxy built by this project, replaceable | IT-RT-01; IT-EAUTH-07; IT-PROXY-16; IT-HELM-04/09 |
| §14.5 no harness override; one harness in Helm | IT-RAG-38; IT-RA-27; IT-API-23; IT-UI-17/26; IT-HELM-05/06 |
| §14.6 remaining open questions accepted (incl. adminRelate on delete, Endpoint kind defaults) | IT-PE-26; IT-API-32; IT-PM-13 |
| §14.7 terminology (invocation = invocation mode entry) | doc-lint only (no IT) |
| §15.1 no fan-out; one Endpoint + one Runtime Agent per path; 404 for non-subscribed | IT-RT-07/11; IT-RAG-46; IT-PROXY-05/24/38/39 |
| §15.2 modes per Endpoint type | IT-IGW-02/03 (r6: enforced by agentgateway); IT-PROXY-17…19; DM-INV-36 via IT-API-31, IT-CTRL-16; Conditional IT-MODE |
| §15.3 Runtime Agent id unchanged; effort not part of the id | IT-EP-02; IT-API-17 |
| §15.4 effort dropdown; only `default` (nothing sent) | *superseded by §18.1* — IT-RAG-02 (Anthropic `default` sends nothing) |
| §15.5 own harness image (`curl`, `jq`) | IT-HIMG-01…05; IT-RA-27; IT-HELM-05; SP-21 |
| §16.1–§16.2 Model names free-form; Worker → Models list | IT-EP-02; IT-RAG-06 |
| §16.3 no Worker invocation-mode setting | IT-CODEC-12; IT-API-31; IT-CTRL-16 |
| §17 per-request mode selection by A2A request form | IT-IGW-02/03; IT-PROXY-17/19; SP-32 (IT-MODE-01…05: Conditional; IT-PROXY-44/45 withdrawn r6) |
| Side ingress per Endpoint and DNS (06 §6.2, GAP-33) | IT-RA-23…25; IT-RAG-39…42; IT-EDGE; IT-FI-28/29; SP-29/30 |
| §18.1 effort choices per model from the Helm models list | IT-MCAT-01…06; IT-API-40/41; IT-RA-01/05; IT-RAG-49…51; IT-CTRL-18; IT-UI-19; IT-HELM-16; SP-34, SP-37 |
| §18.2 inference not routed through agentgateway (not even as a future option) | IT-RAG-01/15; IT-EGW-17; IT-TEL-05; IT-HELM-14; IT-LLM withdrawn |
| §18.3 inbound path caller → proxy (auth only) → agentgateway → kagent; verbatim rest/query to agentgateway; one or two proxies | IT-PROXY-43/46/55…60; IT-RT-12…14; IT-IPG; IT-IGW-01…11; IT-RA-30; IT-RAG-32/47/48/52; IT-HELM-11…13; IT-FI-32/33; SP-31, SP-35, SP-36 |
| §18.4 webhooks input-only and asynchronous | IT-IGW-03/04/08; IT-API-22; IT-UI-16 |
| §18.5 shared identity per open Endpoint accepted | IT-IDF-02; IT-PROXY-23 (SP-33 documentation only) |
| §18.6 per-kind defaults in Helm values; no Endpoint special case | IT-PE-09/22/27…31; IT-PM-01/12/15/16; IT-API-25/32/45; IT-CODEC-04; IT-CTRL-19; IT-HELM-17/18; IT-UI-02/25/27 |
| §18.7 no inline Credential creation | IT-API-30 withdrawn, IT-API-44; IT-UI-22/29; IT-GIT-03/08, IT-SW-23, IT-AUD-06 revised |
| §18.8 limits: Prompt 64 KiB, inbound payload 1 MiB | IT-PR-03; IT-API-42/43; IT-ADM-06/18; IT-PROXY-08/58; IT-RT-12; IT-HELM-04/15; IT-UI-28; IT-EDGE-07 |
| §18.9 A2A 1.0 everywhere | IT-IGW-12; IT-IPG-07; IT-MODE-03 (Conditional, v0.3 equivalence withdrawn); IT-API-22 |
| §18.10 accepted defaults A-01…A-13 | IT-PROXY-56 (A-05), IT-RT-04 / IT-PROXY-29/48 (A-06), IT-RAG-43 (A-07), IT-HELM-05/06/14 (A-08), IT-API-32 (A-11), IT-RAG-42 (A-12), IT-EDGE-05 (A-13); §8 I-48…I-52 resolved |
| §18.11 glossary contains definitions only | doc-lint only (no IT) |

---
## 8. Issues found

Issues I-1…I-31 were resolved in the earlier consistency pass; their resolutions stand except
where marked *Withdrawn* or *Moved* below. Issues I-32…I-45 were raised against the 2026-12-10
documents; I-32…I-41, I-43 and I-44 were resolved by document edits in the final pass
(2026-12-10). *Revised 2026-12-10 r2–r5:* I-10, I-15, I-21, I-27, I-40 withdrawn with the
features they concerned; I-11 and I-22 moved to Endpoints; I-45 resolved by `00` §14.1; I-42
remains open; I-46…I-55 are new; I-46, I-47, I-53, I-54, I-55 were resolved in the final pass,
I-48…I-52 are proposals awaiting product-owner confirmation (`09` group A). *Revised 2026-12-10 r6
(`00` §18):* I-48…I-52 resolved by the accepted defaults (`00` §18.10); I-11, I-22, I-34, I-47
revised; I-56…I-63 are new; I-56, I-57 and I-63 were resolved in the r6 consistency pass. Tests that depend on open items are parameterised or assert
the proposed behaviour stated here. Remaining runtime uncertainties are spikes (§6);
product-owner decisions are in `09-open-questions.md`.

| ID | Resolution (where changed) | Status |
|---|---|---|
| I-1 | Runtime namespace is `adc-runtime` in all documents (04 renamed). | RESOLVED |
| I-2 | Per-agent gateway authorisation follows 06 §2.4 in 04 §3.7/§7.4 (header `X-ADC-Gateway-Token`, `<a>-gw-token`, `adc-gwkeys-<c>`, `<a>-egress`, port 8080, `/c/<connection>/<origin>/<path>`); SP-01 still records the fallback layout. | RESOLVED |
| I-3 | 04 now uses a separate AgentTemplate `<a>`, ConfigMap key `prompt`, alias = ConfigMap name, per-origin access policy. | RESOLVED |
| I-4 | Max distinct Prompts per Worker = 18 − D (D = data sources of the profile's default template; `MaxDistinctPromptRefs(profile)`). | RESOLVED (revised 2026-12-10) |
| I-5 | EgressPolicy only for Runtime Agents with outbound Connections/GitRepositories (04 aligned to 06); inference reachability without it is 06 GAP-17 / SP-03. | RESOLVED |
| I-6 | Stale `If-Match` → 409 `conflict` (04 §4.1/§4.3/§6.2 changed; FR-034). | RESOLVED |
| I-7 | `*NotReadyError` → 409 `runtimeAgentNotReady`. | Withdrawn (2026-12-10: error type withdrawn with C9) |
| I-8 | In-memory invocation queue (FR-086, Q-10). | Withdrawn (2026-12-10: no console invocation) |
| I-9 | Canonical YAML = 05 §8.1 (Go struct order); 04 §4.2.4 changed. | RESOLVED |
| I-10 | Connector IDs and catalog Helm keys. | Withdrawn (2026-12-10 r2–r5: Connector catalog withdrawn, `00` §14.2) |
| I-11 | Webhook message built from the Endpoint `spec.webhook.payload` (`preamble`, `includeHeaders`, raw body; 05 §3.8, 06 §6.4). | RESOLVED (*moved r2–r5:* from `Connection.spec.inbound.payload` to Endpoints; *moved r6:* built by the generated agentgateway webhook policy, IT-IPG-02 / IT-IGW-04, not by the proxy's `WebhookConverter`, which is Conditional, D-Q-39) |
| I-12 | `inv_…` id and state `InputRequired` in 06 §7. | Withdrawn (2026-12-10: no invocation ids) |
| I-13 | Admission: VAP for envelope/writer rules; optional webhook for spec validation and DM-INV-05. | RESOLVED (revised 2026-12-10) |
| I-14 | `flags` mirrors `spec.permissions`; conflicting write → 422 (04 §4.3.1). | RESOLVED |
| I-15 | Reasoning status `ReasoningDisabledByPlatform`. | Withdrawn (2026-12-10 r2–r5: Helm reasoning flag withdrawn, `00` §15.4) |
| I-16 | Commit subjects use lowercase kind (04 §5 changed to 05 §8.3). | RESOLVED |
| I-17 | 04 §4.1 adds `*CSRFError`, `*AuditWriteError`; `CompleteLogin` → `*UnauthenticatedError{loginFailed}`; caller-input precondition violations → `*ValidationError`. | RESOLVED |
| I-18 | PolicyEngine precondition violation → `Allowed=false` (04 §4.2.2). | RESOLVED |
| I-19 | `CredentialStore.Put` replay semantics defined (read-back compare) (04 §4.2.6). | RESOLVED |
| I-20 | Commit scan covers raw, base64, base64url, hex, URL-encoded (04 §4.2.4). | RESOLVED |
| I-21 | Webhook path `<webhookExternalURL>/<connection>/<webhookId>`. | Withdrawn (2026-12-10 r2–r5: webhooks are `webhook` Endpoints at `<side base>/<e>/<w>-<m>`, `00` §14.1) |
| I-22 | Duplicate delivery → 202 with original task id; rate limit counts failures only, per (Endpoint, source) (C17; D-Q-38). | REVISED (2026-12-10 r6) — failure-only rate limit unchanged (IT-PROXY-09); delivery-id dedupe withdrawn from the MVP (`06` GAP-38; 04 I-34): redelivery creates a new task (IT-IGW-07); proxy dedupe only in the D-Q-39 fallback (IT-PROXY-52) |
| I-23 | One Helm schema: 04 keys, 06 values. *Revised r2–r5:* keys of 04 §9.1 (`inbound.*`, `runtime.kagent.harness`, `defaultTemplate`); withdrawn keys tested by IT-HELM-06. | RESOLVED |
| I-24 | Prompt ConfigMaps only while referenced (04 PromptSync aligned to 06). | RESOLVED |
| I-25 | Added as 06 GAP-26 / V-15; spike SP-18 remains. | RESOLVED (spike open) |
| I-26 | GAP IDs are canonical in 06 (`GAP-01`…`GAP-32`); this plan uses the 06 IDs. | RESOLVED |
| I-27 | `ro-api` API-usage instructions (FR-112). | Withdrawn (2026-12-10 r2–r5: GitRepository access modes withdrawn, `00` §14.3) |
| I-28 | FR-072 and DM-INV-05 check collisions on Worker save only. | RESOLVED |
| I-29 | `Deleting`/`Unknown` added to FR-134, 02 §8, 05 §2.4 (proposed, Q-16). | RESOLVED |
| I-30 | Gateway tokens written by the CredentialStore library linked into `adc-controller` (`WriteSystemValue`); RBAC in 04 §7.5. *(Per-Model gateway keys: withdrawn r2–r5.)* | RESOLVED (revised 2026-12-10 r2–r5) |
| I-31 | `adc-controller` may manage adapter-labelled ExternalSecrets in `adc-system` (04 §7.5). | RESOLVED |
| I-32 | 04 D-Q-24 cited UI requirement "UI-20", which 02 lacked. | RESOLVED — 02 UI-20 added (overwrite confirmation for existing entries); IT-UI-20 cites it. |
| I-33 | E4 for an `existing` Credential with a value but without `overwriteExisting` has no specified status/code in 04 §4.3.5. | RESOLVED — 409 `existingEntryOverwriteRequired` (04 §4.1 `*OverwriteRequiredError`, §4.3.3, §4.3.5); IT-API-26 updated. |
| I-34 | Proxy problem body and 202 body. | REVISED (2026-12-10 r6) — 04 §4.3.5: proxy problems carry `type`, `title`, `status`, `traceId` only (the proxy produces no 400 any more, so no `reason`); `202 {taskId}` and `400 {"error":"modeNotAllowedForEndpointType"}` are produced by agentgateway (IT-PROXY-60, IT-IGW-03/04); *r2–r5:* `externalAgentAuthNotConfigured` withdrawn with D-Q-21. |
| I-35 | Behaviour when status writes fail (status namespace unavailable) is not specified. | RESOLVED — 04 §6.4 row "Status namespace" and §4.2.5 `PutStatus`: runtime apply continues, status degraded, metric + warning. |
| I-36 | `StatusStore.GetStatus` representation of "absent" is not defined (05 §10.1). | RESOLVED — `(nil, nil)` (04 §4.2.5, 05 §10.1 comment). |
| I-37 | Namespace of reveal ExternalSecrets (`adc-secrets` assumed) is listed as open in 04 I-13. | RESOLVED — `adc-secrets` (04 I-13 closed; 06 §1.1, §3.1.1). |
| I-38 | Component C5 was named "Credential Store" in 04 but by its former name in parts of 03/05 (04 I-16). | RESOLVED — `CredentialStore` in all documents (this plan included); suite ID IT-SW kept for ID stability. |
| I-39 | Routing-table ConfigMap key and format. | RESOLVED — 06 §6.5 defines `adc-inbound-routes` key `routes.yaml` (`version: 1`); IT-RT/IT-RA-17 follow it. |
| I-40 | 08 `stub-llm` thinking-block mode. | Withdrawn (2026-12-10 r2–r5: IT-LLM withdrawn; mode no longer needed) |
| I-41 | T3 needs an ESO store that supports PushSecret and per-property writes to emulate an external provider (`ext-fake`); ESO's fake provider does not support PushSecret property semantics fully. | RESOLVED — store requirement stated in §3.3 (IT-ESO) and 08 §3.1; `ext-fake` = second Kubernetes-backed store (A7-2); provider behaviour still verified by SP-24. |
| I-42 | E38 and the Worker form expose harness/default-template details (MCP tools, Skills) whose names may be runtime-specific; NFR-010 neutrality scope for E38 is not stated. IT-UI-15 exempts the E38 panel. | OPEN — product decision (09 group A). |
| I-43 | `Mutation.Verb` has no `rotate`/`writeValue`; commit verb for value writes is ambiguous between 04 §4.2.4 and 05 §8.3. | RESOLVED — verbs `write-value` (E13/E14) and `rotate` (E15) in 05 §8.3 and 04 `Mutation.Verb`; IT-GIT-04 updated. |
| I-44 | 04 §7.5 relies on admission policies (annotation-only patch of the ArgoCD Application by `adc-console`; name restrictions for `adc-console` Secrets in `adc-secrets`) that 05 §2.5 does not specify. | RESOLVED — 05 §2.5 "Additional guard policies" (`adc-console-secrets`, `adc-controller-secrets`, `adc-controller-system`, `adc-console-argo-refresh`, `adc-status-writer`). |
| I-45 | Q-31 caller authentication. | RESOLVED (r2–r5) — `00` §14.1: authentication by Endpoint type on both sides; IT-CAUTH and IT-PROXY-21/36 withdrawn. |
| I-46 | 08 `ORDER_404_401` (08 I-23) proposes 404 for a failed authentication on a known Endpoint naming a non-subscribed Runtime Agent; 04 §3.17 / 06 §6.4 authenticate first (401; 04 I-24, D-Q-29). IT-PROXY-39/43 are parameterised and pinned to 04. | RESOLVED by design (proposed; final pass) — 08 `ORDER_404_401` = `401` (08 I-23); 04 D-Q-29 and I-24 closed; confirmation in `09` group A. |
| I-47 | 08 AC-ENDPOINT-15 expected `agent-recorder` (as harness image, variant P) to record remainders such as `/tasks/42`. | RESOLVED (final pass; *revised r6*) — 08 AC-ENDPOINT-15 uses install variant R; *r6 (`00` §18.3):* the remainder and query are observed in agentgateway's inbound access log and the recorder (agentgateway's A2A backend) receives the bare `POST /agents/adc-runtime/<a>` (IT-PROXY-46, IT-IGW-01); kagent never sees remainders (GAP-34 resolved; IT-PROXY-47 withdrawn). |
| I-48 | 04 §3.17: table swap waiting for Secrets vs a missing Endpoint Secret answering 503. | RESOLVED (2026-12-10 r6, A-06 accepted) — apply after a bounded wait (`inbound.proxy.configSecretWait`); the affected Endpoint answers 503 with a stale per-Endpoint hash (IT-RT-04, IT-PROXY-29/48). |
| I-49 | Withdrawn Helm keys: reject or ignore. | RESOLVED (2026-12-10 r6, A-08 (a) accepted) — rejected with a message naming the replacement (IT-HELM-06/14; parameterisation removed). |
| I-50 | Harness image without digest: warning vs error. | RESOLVED (2026-12-10 r6, A-08 (b) accepted) — error in the `mvp` profile, warning in dev (IT-HELM-05 asserts both). |
| I-51 | Header stripping on `open` and `webhook` Endpoints; authentication headers in `includeHeaders`. | RESOLVED (2026-12-10 r6, A-05 accepted; DM-INV-42) — strip on every type (FR-191, IT-PROXY-56, IT-IDF-01); `includeHeaders` may not list authentication headers (422 `AuthHeaderNotForwardable`, IT-API-42). |
| I-52 | Endpoint Credential ExternalSecret while the Endpoint is disabled. | RESOLVED (2026-12-10 r6, A-07 accepted) — kept (IT-RAG-43). |
| I-53 | 08 §3.1/§3.3 (stub description "through the Model's LLM route") and the inference definition still mention the per-Model LLM route, withdrawn by `00` §14.2 / 06 §3.2. | RESOLVED (final pass) — 08 §2.3, §3.1, §3.3, AC-CRED-08, AC-MODEL-06, AC-OBS-01, §10, A-7 describe direct inference (LLM route marked withdrawn). |
| I-54 | 05 DM-INV-37 names the Helm key `endpoints.external.baseUrl`; 04 §9.1 and 06 use `inbound.external.baseUrl` (04 I-23). IT-HELM and IT-API-31 use the 04 key. | RESOLVED (final pass) — 05 DM-INV-37, §3.8 and §5 use `inbound.<side>.baseUrl` (04 I-23 closed). |
| I-55 | 06 §8 does not state the `IngressReady` condition for a side without chart-managed ingress (`inbound.<side>.ingress.create: false`, D-Q-35). IT-RAG-40 asserts the proposal. | RESOLVED (final pass) — 06 §8 row added (proposed): the side does not count towards `IngressReady`; no enabled side with chart ingress → `IngressReady=Unknown, ExternallyManaged`; 04 C7 failure modes and 05 §3.8 aligned. |
| I-56 | 08 §2.4 still lists the proxy as producing (5) `400 modeNotAllowedForEndpointType` / `405`, and the "Webhook accepted response" with an accept timeout (proxy delivery id) and duplicate-delivery `202` with the original id (A-02, A-21); with `00` §18.3 these come from agentgateway, and dedupe / accept timeout are not expressible there (04 I-34, D-Q-39, `06` GAP-38). This plan tests the r6 design (IT-IGW-03/04/07/08) and keeps the r5 behaviour only as Conditional rows (IT-PROXY-52…54). | RESOLVED (2026-12-10 r6) — 08 §2.4 aligned: check (5) `400` / `405` from agentgateway; "Webhook accepted response" = `202` from agentgateway, delivery-ID / duplicate clauses only with the D-Q-39 fallback. The product-owner choice (MVP without dedupe / accept timeout) is `02` Q-45 (`09` A-40). |
| I-57 | Non-POST on `webhook` Endpoints: `06` I-06-29 (proposed r6) answers `405` from the webhook policy; 04 I-32 / §4.3.5 said `404`. | RESOLVED (2026-12-10 r6) — 04 adopted `06` I-06-29 (§3.17, §4.2.16, §4.3.5; I-32 resolved); IT-IPG-02, IT-IGW-08/10 assert `405` (`Allow: POST`); SP-35 (4) verifies it. |
| I-58 | The D-Q-39 fallback has no enabling switch: 04 §9.1 says `inbound.proxy.webhook.*` is "ignored unless the fallback is enabled" but names no key, and C7 must then stop generating `<a>-ep-<e>-webhook` (IT-PROXY-54). Conditional rows assume a key `inbound.proxy.webhook.fallback.enabled` (proposed). | OPEN — 04 owner (only if D-Q-39 selects the fallback). |
| I-59 | The webhook policy takes the task id from `result.task.id` of kagent's A2A 1.0 `SendMessage` response (assumed, `06` V-32). IT-IPG-02 (golden) and IT-IGW-04 depend on it. | OPEN — SP-35 records the path; goldens regenerated then. |
| I-60 | Acceptance of the generated `AgentgatewayPolicy` objects (`<a>-inbound-rewrite`, `<a>-ep-<e>-webhook`) is not mapped to a console condition in `06` §8 (only HTTPRoute parent conditions feed `routed`); a rejected webhook policy would let signed bodies reach kagent unconverted (04 T-28). IT-FI-32 asserts `routed=false` for the pair (proposed). | OPEN — `06` §8 owner. |
| I-61 | Agent card through Endpoints: `02` FR-189 (aligned r6) says it is not exposed through Endpoints in the MVP (proposed), as 04 D-Q-42 / I-33 and `06` §6.6. IT-IGW-08, IT-EP-02/09/11 assert "not routed"; IT-PROXY-20 withdrawn. | OPEN — product owner, `02` Q-44 (`09` A-39). |
| I-62 | Conversion of non-UTF-8 webhook bodies is unspecified for the agentgateway policy (`string(request.body)`, `06` §6.4 "not verified"); the former proxy proposal was base64 with a note line (IT-WCONV-03). IT-IGW-05 records the behaviour. | OPEN — SP-35; `06` owner to specify. |
| I-63 | `02` FR-088 step 1, FR-179 check (5) and Q-43 assigned mode enforcement to the proxy (04 I-29); `00` §18.3 wins. Tests follow `00` / 04 / 06: the proxy produces no `400`/`405` (IT-PROXY-43/55/60), agentgateway does (IT-IGW-03/08/10). | RESOLVED (2026-12-10 r6) — `02` FR-088, FR-179 and Q-43 aligned (04 I-29 resolved). |

---

## 9. Assumptions

| ID | Assumption |
|---|---|
| A7-1 | kind can run the platform's pinned kagent, agentgateway (Gateways `adc-egress`, `adc-ingress` and the side Gateways `adc-internal`/`adc-edge`), external-dns, ESO and ArgoCD versions on a CI runner (8 vCPU, 16 GiB); otherwise S4/S5 move to a long-lived test cluster with per-run namespaces. |
| A7-2 | A second Kubernetes-backed ClusterSecretStore (`ext-fake`) is an acceptable stand-in for an external provider for `existing` entries, PushSecret writes and reveals (I-41); no named external secret provider is needed at component level. |
| A7-3 | `stub-llm` (08 §3.3) serves as the Model endpoint directly in Anthropic mode (ModelConfig `anthropic.baseUrl`) and in OpenAI mode (`openAI.baseUrl`, *r6*); inference never passes agentgateway (`00` §18.2); the real Anthropic API is not used at component level (*revised r2–r5:* SP-22 withdrawn). |
| A7-4 | Test-only RBAC may let the `probe` Pod read gateway-token Secrets in T3 (never shipped in the chart). |
| A7-5 | kagent and agentgateway CRD manifests for envtest are vendored from the pinned platform versions (`test/crds/<component>/<version>/`); a version bump re-runs S2 and S6. |
| A7-6 | Gitea branch protection and push-webhook semantics are close enough to GitHub for component tests; GitHub-specific behaviour is covered by 08. |
| A7-7 | The T3 kind cluster uses Calico (NetworkPolicy enforcement) so proxy-bypass tests (IT-PROXY-25, IT-FI-21) are meaningful. |
| A7-8 | The test-only `crdfake` storage backend is never shipped and exists only to prove modularity (IT-SWAP); a production `crd` backend will reuse the same contract suites. |
| A7-9 | The Inbound Auth Proxy is built by this project (`00` §14.4) as a separate binary `adc-inbound-proxy`; when it is replaced by another gateway after the MVP (FR-185), IT-RT/IT-EAUTH/IT-IDF become configuration tests and IT-PROXY keeps its black-box rows (*r6:* IT-MODE/IT-WCONV are Conditional fallback tests only; IT-IPG/IT-IGW are unaffected by the replacement). |
| A7-10 | The envtest API server version supports ValidatingAdmissionPolicy (GA) with the CEL functions used by C8 (SP-26). |
| A7-11 | external-dns with the RFC2136 provider against `stub-dns` is a faithful stand-in for the platform DNS automation for component tests; provider-specific behaviour (AWS API Gateway custom domains, Cloudflare tunnel hostnames) is checked by SP-29/SP-30 and 08. |
| A7-12 | The harness image can be built in CI (S0b) from the pinned `golang-adk` base for each supported kagent version without network access beyond the registry mirror. |
| A7-13 | `cel-go` with declared stand-ins for agentgateway's CEL functions (`json`, `toJson`, `default`, `uuid`, `string`) is precise enough to check that Endpoint data appears only as string literals (IT-IPG-04); the real evaluation is covered by IT-IGW on the pinned agentgateway (new r6). |
| A7-14 | `agent-recorder` can answer the converted `SendMessage` with a scripted A2A 1.0 Task result in the shape kagent returns, so the webhook policy's response transformation is exercised in variant R (IT-IGW-04/06); the shape is taken from the SP-35 recording (new r6). |
