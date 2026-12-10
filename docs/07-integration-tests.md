# 07 — Component Integration Test Plan

Status: draft for review; revised 2026-12-10 for the product-owner decisions of `00-inputs.md`
§13 (which supersede anything that conflicts). Authoritative inputs: `00-inputs.md`. Terminology:
`01-glossary.md` (used exactly). Requirement IDs (UC, FR, NFR, UI, Q): `02-spec.md`. ADRs:
`03-architecture-decisions.md`. Components (C1…C18; C9, C10, C11 withdrawn), Go interfaces (§4.2),
console REST endpoints (E1…E38; E20–E24, E31, E32 withdrawn), Inbound Auth Proxy endpoints
(P1…P4), ASM/D-Q IDs: `04-detailed-design.md` (primary input). Logical object model, ConfigMap
storage envelope, status ConfigMaps, `StorageBackend`/`ObjectCodec` and invariants (DM-INV-nn):
`05-data-model.md`. Runtime mapping, generated object names, the canonical runtime gap list
(**GAP-01…GAP-32**, 06 §10; GAP-08, GAP-16, GAP-22 withdrawn) and verification items
(**V-1…V-23**, 06 §12; V-8 withdrawn): `06-runtime-mapping.md`. System-level acceptance criteria
(AC-…), stubs (08 §3.3) and fixtures (08 §4): `08-acceptance-criteria.md`. Secret providers are
never named; the generic term is **secret/ESO**. kagent, agentgateway, ArgoCD, ESO and the
cluster are provided by the platform; they are exercised here only as neighbours of console
components.

This plan **does not repeat** system ACs. Where a component test checks a lower-level cause of a
system behaviour it cites the AC in "Traces-to"; the AC remains the acceptance evidence.

**Revision 2026-12-10 (summary).** The console is setup-only (`00` §13.6): the Invocation
Service (C9), RuntimeClient (C10) and Webhook Receiver (C11) are withdrawn, so suites IT-RC,
IT-INV, IT-A2A and IT-WR are withdrawn row by row. Still-valid webhook-verification and
call-path tests are **re-homed** to the new **Inbound Auth Proxy** suite IT-PROXY (C17); the
`WebhookVerifier` contract (IT-WV) is unchanged and now runs against the proxy package. The
`ClusterReader` (IT-CR) is replaced by the storage interfaces of `05` §10.1 — `StorageBackend`,
`ObjectCodec`, `StatusStore` — and `ArgoStatusReader` (new suites IT-SB, IT-CODEC, IT-SS,
IT-ARGO), and a backend-swap suite (IT-SWAP) proves storage modularity with a test-only `crd`
backend. New contract suites cover the Endpoint URL Resolver (IT-EP, C18) and the proxy plug-ins
(IT-RT, IT-CAUTH, IT-IDF). The Credential Store suite (IT-SW; the suite ID is kept for ID stability although C5 was
renamed from "SecretWriter" to **CredentialStore**) tests reads
and writes, incl. existing provider entries. New golden tests cover the ConfigMap envelope, the
per-Model LLM route (adaptive thinking + `output_config.effort` behind
`runtime.kagent.reasoning.enabled`), the inbound A2A routes and the proxy routing table, and the
default-AgentTemplate merge; a new suite IT-LLM exercises the LLM route with real traffic. The
public edge Gateway is **`adc-edge`**; `adc-ingress` now denotes the Gateway behind the proxy.
**IT IDs are stable:** removed tests stay as "Withdrawn (2026-12-10: reason)"; revised tests keep
their ID and are marked *Revised 2026-12-10*; new tests are appended at the end of their suite.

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

## 0. IT inventory (after the 2026-12-10 revision)

"Total IDs" includes withdrawn IDs (kept for traceability). "Re-homed" counts withdrawn rows
whose still-valid behaviour is tested under a new ID (mapping in the suite).

| Suite | Section | Component / interface | Total IDs | Withdrawn | Added 2026-12-10 | Active |
|---|---|---|---|---|---|---|
| IT-AUTHN | §2.1 | Authenticator (C3) | 12 | 0 | 0 | 12 |
| IT-PE | §2.2 | PolicyEngine (C3) | 21 | 0 | 6 | 21 |
| IT-OS | §2.3 | ObjectStore (C4) | 22 | 0 | 2 | 22 |
| IT-GOW | §2.4 | GitOpsWriter (C4) | 13 | 0 | 0 | 13 |
| IT-CR | §2.5.1 | ClusterReader | 5 | 5 (re-homed to IT-SB/IT-ARGO) | 0 | 0 |
| IT-CODEC | §2.5.2 | ObjectCodec (configmap) | 11 | 0 | 11 | 11 |
| IT-SB | §2.5.3 | StorageBackend (configmap) | 8 | 0 | 8 | 8 |
| IT-SS | §2.5.4 | StatusStore (configmap) | 10 | 0 | 10 | 10 |
| IT-ARGO | §2.5.5 | ArgoStatusReader | 5 | 0 | 5 | 5 |
| IT-SW | §2.6 | CredentialStore (C5) | 22 | 1 | 7 | 21 |
| IT-PR | §2.7 | PromptRenderer (C13) | 7 | 0 | 0 | 7 |
| IT-RA | §2.8 | RuntimeAdapter (C7) | 22 | 1 | 6 | 21 |
| IT-RC | §2.9 | RuntimeClient (C10) | 16 | 16 | 0 | 0 |
| IT-CAT | §2.10 | ConnectorCatalog (C12) | 8 | 0 | 0 | 8 |
| IT-WV | §2.11 | WebhookVerifier (C17) | 7 | 0 | 0 | 7 |
| IT-AUD | §2.12 | AuditLogger (C14) | 6 | 0 | 1 | 6 |
| IT-INV | §2.13 | InvocationService (C9) | 14 | 14 | 0 | 0 |
| IT-RT | §2.14.1 | RouteTable load (C17) | 8 | 0 | 8 | 8 |
| IT-CAUTH | §2.14.2 | CallerAuthenticator (C17) | 6 | 0 | 6 | 6 |
| IT-IDF | §2.14.3 | IdentityForwarder (C17) | 6 | 0 | 6 | 6 |
| IT-EP | §2.15 | EndpointResolver (C18) | 8 | 0 | 8 | 8 |
| IT-PM | §3.1.1 | API ↔ PolicyEngine matrix | 11 | 0 | 2 | 11 |
| IT-API | §3.1.2 | Mutation pipeline / REST | 29 | 0 | 10 | 29 |
| IT-GIT | §3.2 | API ↔ GitOpsWriter ↔ git | 16 | 0 | 1 | 16 |
| IT-ESO | §3.3 | CredentialStore ↔ ESO | 14 | 0 | 4 | 14 |
| IT-RAG | §3.4 | Adapter goldens | 38 | 0 | 9 | 38 |
| IT-SWAP | §3.5.1 | Storage-backend swap | 7 | 0 | 7 | 7 |
| IT-CTRL | §3.5 | Controller core (C6) | 13 | 0 | 6 | 13 |
| IT-ADM | §3.6 | Admission (C8) | 16 | 0 | 5 | 16 |
| IT-EGW | §3.7 | agentgateway egress traffic | 17 | 0 | 0 | 17 |
| IT-LLM | §3.7.1 | Per-Model LLM route traffic | 12 | 0 | 12 | 12 |
| IT-A2A | §3.8 | InvocationService ↔ kagent | 15 | 15 (8 re-homed to IT-PROXY) | 0 | 0 |
| IT-WR | §3.9 | Webhook Receiver (C11) | 16 | 16 (all re-homed to IT-PROXY) | 0 | 0 |
| IT-PROXY | §3.9.1 | Inbound Auth Proxy (C17) | 36 | 0 | 36 | 36 |
| IT-CC | §3.10 | Connector catalog | 13 | 0 | 0 | 13 |
| IT-PRS | §3.11 | Prompt rendering integration | 11 | 0 | 2 | 11 |
| IT-TEL | §3.12 | Telemetry (C15) | 17 | 2 | 4 | 15 |
| IT-UI | §3.13 | UI components (C1) | 21 | 1 | 6 | 20 |
| IT-FI | §5 | Fault injection | 27 | 0 | 7 | 27 |
| **Total** | | | **566** | **71** | **195** (+ 109 revised in place) | **495** |

Before the revision the plan had 371 IDs (all active). Spikes: SP-01…SP-28 (§6; SP-04, SP-09,
SP-10 withdrawn; SP-22…SP-28 added).

---

## 1. Test strategy

### 1.1 Pyramid and what belongs where

| Level | Scope | Neighbours | Examples | Owner / gate |
|---|---|---|---|---|
| **Unit (T0)** | One pure function or type; no I/O, no goroutines across packages | none (table data only) | PolicyEngine decision table and property tests (contains rules); PromptRenderer pure rendering; `ObjectCodec` encode/decode of the ConfigMap envelope; name/size/rule validators (DM-INV-01/02/17/19/20/30); `WebhookVerifier` HMAC; `EndpointResolver`; routing-table serialisation; lifecycle-state algorithm (04 §6.1) over synthetic inputs; association diff (04 §4.2.2 step 3); Problem mapping of typed errors | Every push; ≥ 90 % line coverage on `pkg/authz`, `pkg/prompt`, `pkg/inbound`, `pkg/endpoints`, `pkg/storage/configmap` (codec), `pkg/objectstore/lifecycle` |
| **Component integration (T1–T3, this document)** | One console component (or a small group behind one interface) against **real or emulated** neighbours | real git server, envtest API server, real kagent/agentgateway/ESO/ArgoCD in kind, stubs | GitOpsWriter against a real git smart-HTTP server; StorageBackend/StatusStore and CredentialStore against envtest + ESO CRDs; Runtime Adapter golden output in envtest and accepted by real kagent/agentgateway; agentgateway egress and LLM-route traffic with `echo-origin`/`stub-llm`; Inbound Auth Proxy against real agentgateway (`adc-ingress`) + kagent A2A | Per PR (T1/T2), merge queue + nightly (T3) |
| **System (08)** | Whole Helm release, black-box via UI/API/git/cluster/telemetry/proxy endpoints | full platform + real IdP/GitHub/Anthropic | AC-… | Release candidate |

Rules:

* A behaviour is tested at the **lowest** level that can observe it. A component test exists only
  if (a) the neighbour's real behaviour matters (protocol, schema, timing, concurrency), or (b) the
  interface contract (pre/postconditions, typed errors, idempotency, concurrency) must be
  pinned before neighbours are built.
* Contract tests (§2) run against the **real implementation** of the interface. Where the same
  interface is also used by callers through a fake (e.g. `fake.CredentialStore`,
  `memstore.StorageBackend`, `fake.ArgoStatusReader` in API tests), the fake must pass the same
  contract suite (shared `contracttest` package, run with both implementations) so fakes cannot
  drift. The `StorageBackend`/`ObjectCodec`/`StatusStore` contract suite additionally runs against
  the test-only `crdfake` backend (§3.5.1) to prove that the console core does not depend on
  ConfigMap storage (`00` §13.11).
* Every typed error of 04 §4.1 is asserted with `errors.As` **and** at the HTTP boundary as the
  RFC 7807 `code`/status of 04 §4.3.3 (one mapping table test, IT-API-01). Withdrawn error types
  (`*NotReadyError`, `*ExternallyManagedError`) must no longer be returned by any method (static
  check + IT-API-01).
* No test depends on wall-clock sleeps: fake clocks (`k8s.io/utils/clock/testing`) at T0/T1;
  `Eventually` with explicit bounds at T2/T3 (bounds in §1.5).
* Withdrawn console behaviour is tested **by absence** where it could regress silently (no
  invocation routes, no `/webhooks/**` or `/internal/a2a/push/**` routes on the console, no
  invocation UI): IT-API-24, IT-UI-21.

### 1.2 Harness tiers

| Tier | Contents | Start-up | Used for |
|---|---|---|---|
| **T1 in-process with fakes** | Go test process hosting the component(s) under test; neighbours as fakes: **`git-http`** (bare repo served by `git http-backend` via `httptest`, with fault hooks: reject push, stall, drop connection after receive-pack, inject concurrent commit), **`mock-oidc`** (in-process OIDC provider: discovery, JWKS with rotating keys, configurable claims/groups, outage switch), **`fake-a2a`** (A2A 1.0 JSON-RPC + SSE server standing in for `adc-ingress` → kagent behind the proxy: records method, path, headers incl. identity JWT, body; scripted responses: complete, stream n events, delay, fail, busy-session, refuse connection), **`memstore`** (in-memory `StorageBackend` + `StatusStore` passing the IT-SB/IT-SS contract suites), **`fake-argo`** (`ArgoStatusReader` from fixtures), **`fake-informers`** for the proxy (routing-table ConfigMap and webhook Secrets fed from fixtures), controller-runtime **fake client** only for pure wiring tests, `tracetest.SpanRecorder` + `sdkmetric.ManualReader` + slog capture handler for telemetry, fake clock | < 1 s per package | Contract tests of C3, C4 (ObjectStore, GitOpsWriter, ObjectCodec), C12, C13, C14, C17 (WebhookVerifier, RouteTable, CallerAuthenticator, IdentityForwarder), C18; API pipeline with PolicyEngine; proxy request handling |
| **T2 envtest** | `sigs.k8s.io/controller-runtime/pkg/envtest` kube-apiserver + etcd (Kubernetes ≥ 1.30 so ValidatingAdmissionPolicy is GA; version pinned to the platform's for V-20). **No console CRDs** (ConfigMap storage): namespaces `adc-system`, `adc-objects`, `adc-status`, `adc-secrets`, `adc-runtime`, `adc-egress`; Helm-rendered ValidatingAdmissionPolicy `adc-console-objects` + binding (05 §2.5) and, in the `webhook-on` variant, the optional validating webhook served from the test process (`envtest.WebhookInstallOptions`). Installed foreign CRDs: kagent `api.kagent.dev/v1alpha3` (Agent, AgentTemplate, ModelConfig, EgressPolicy, Harness), agentgateway `agentgateway.dev/v1alpha1` (AgentgatewayBackend, AgentgatewayPolicy) + Gateway API v1 (Gateway, HTTPRoute), ESO `external-secrets.io/v1` (ExternalSecret, ClusterSecretStore, SecretStore, PushSecret), ArgoCD `argoproj.io/v1alpha1` Application. **No foreign controllers**: status of foreign objects is written by the test from fixtures (`test/fixtures/runtime-status/**`). Helm-rendered static objects (Gateways `adc-egress` with listeners `http`/`llm`, `adc-ingress`, `adc-edge`; `AgentgatewayBackend adc-kagent-a2a`; Harness profiles; default AgentTemplates) applied from `helm template`. Impersonation users/SAs for RBAC and writer-identity tests. **Variant `crdfake`:** additionally installs the test-only console CRDs `test/crds/console-crdfake/` (never shipped) for IT-SWAP | ~ 8 s per suite (shared per package) | C4 StorageBackend/StatusStore/ArgoStatusReader, C5 CredentialStore, C6 controller core, C7 Runtime Adapter golden tests, C8 admission, RBAC (SubjectAccessReview against Helm-rendered Roles), storage swap |
| **T3 kind** | kind (single node, Kubernetes version pinned to the platform's) with a **NetworkPolicy-enforcing CNI** (Calico; ASM-14) and **real**: kagent (version under test, `adc-runtime` watched, `trusted-proxy` mode), agentgateway with three Gateways — **`adc-edge`** (public edge, routes to `adc-console` and `adc-inbound:8081`), **`adc-ingress`** (behind the proxy, `AgentgatewayBackend adc-kagent-a2a`) and **`adc-egress`** (listeners `http` 8080 and `llm` 8081) — ESO with two stores — a **Kubernetes-backed ClusterSecretStore** (`adc-store`, "k8s Secret never saved to git") and a **PushSecret-capable fake provider** store (`ext-fake`, standing in for a remote provider with pre-existing entries; A7-2) — ArgoCD (Application `adc-objects`, automated prune/selfHeal, AppProject restricted to ConfigMaps in `adc-objects`), **Gitea** as local git server (HTTP, branch protection, push webhooks; a bare repo over `git http-backend` is the fallback), OpenTelemetry Collector (config of 04 §8.6 plus a **file exporter** for all signals used for assertions and canary scans; Tempo/Loki/Prometheus single-binary optional), **Dex** (or `mock-oidc` as a Pod) as IdP with users `alice` (group `adc-admins`), `bob`, `carol`; **toxiproxy** in front of git, IdP, the Kubernetes API (console side), `adc-ingress` (proxy side), kagent A2A, `stub-llm` (LLM-route side) and the OTLP endpoint for fault injection. Stubs from 08 §3.3 reused unchanged: **`echo-origin`**, **`stub-llm`** (+ the thinking-block mode `#mode:thinking-strict` of 08 §3.3, I-40), **`hook-sender`**, **`a2a-caller`**, **`stub-mcp`**, **`adc-test-skill`**. The console Helm chart (incl. sub-chart `adc-inbound-proxy`) installed with `test/fixtures/helm/values-kind.yaml` | ~ 7 min cluster + platform (cached images, `kind load`); console install ~ 60 s | Real traffic: agentgateway egress and LLM routes, the inbound path (`adc-edge` → proxy → `adc-ingress` → kagent A2A), ESO materialisation/PushSecret/reveal, ArgoCD sync of ConfigMaps, trace continuity, fault injection, spikes |

Differences from the 08 system environment: Gitea instead of GitHub; Dex/mock-oidc instead of
the real IdP; `stub-llm` only (real Anthropic only in spike SP-22); no AWS API Gateway/Cloudflare
edge (the `adc-edge` origin-verify check is exercised with a test header); ESO stores limited to
the Kubernetes-backed and fake providers.

### 1.3 Tooling

| Concern | Tool |
|---|---|
| Go tests | `go test` + **testify** (`require`/`assert`) for T0–T2; **Ginkgo v2/Gomega** for T3 suites (`Eventually`, ordered containers, labels `tier:t3`, `suite:egress`, `suite:proxy`, …); `go test -race` on T1/T2; `go.uber.org/goleak` in T1 packages with goroutines (proxy streams, informers) |
| Property / fuzz | `pgregory.net/rapid` (PolicyEngine, codec round trip, renderer, verifier, resolver); native Go fuzzing (`FuzzAuthorizeChange`, `FuzzVerify`, `FuzzRender`, `FuzzDecodeEnvelope`, `FuzzRouteTable`, `FuzzCallerHeader`) with corpus in `test/fixtures/fuzz/**` |
| Kubernetes | `controller-runtime/pkg/envtest` + `setup-envtest` (pinned binaries); `sigs.k8s.io/e2e-framework` or plain client-go for T3; `kind` CLI + `test/kind/cluster.yaml` |
| Helm | `helm template` with `test/fixtures/helm/values-*.yaml` feeding T2 (static objects, VAP, RBAC) and a chart unit test (`helm-unittest`) for rendered names (`adc-edge`, `adc-ingress`, `adc-egress`, `adc-inbound`) |
| Containers in T1/T2 (optional) | **testcontainers-go** for Gitea and Dex when the in-process fakes are insufficient (e.g. branch protection) |
| Golden files | `-update` flag (`go test ./pkg/runtime/kagent/... -update`, `./pkg/storage/... -update`, `./pkg/inbound/... -update`), canonical YAML (sorted keys for runtime objects; envelope order of 05 §2.0 for console ConfigMaps; normalised `change-id`, timestamps, UIDs, generated tokens replaced by `<redacted:token>`), `github.com/google/go-cmp` diffs |
| HTTP fault injection | toxiproxy (latency, timeout, reset_peer, bandwidth); `git-http` fault hooks; Kubernetes `NetworkPolicy`, RBAC removal and `kubectl scale` |
| Telemetry assertions | OTel `tracetest`/`metricdata` (T1); collector file exporter JSON parsed by `test/telemetry` helpers (T3) |
| Secret hygiene | `test/canary` scanner: canaries `CANARY-<name>-<32 hex>` (08 §2.3) in raw, base64, base64url, hex, URL-encoded; scans git (all blobs + commit messages), logs (console, controller, proxy), telemetry export, events, API responses, ConfigMaps in `adc-objects`/`adc-status`/`adc-system` (routing table) |
| UI component tests | **Playwright Component Testing** (`@playwright/experimental-ct-react`) with **MSW** handlers generated from `api/openapi.yaml` examples; **Vitest** + Testing Library for hooks/reducers; `@axe-core/playwright` |
| API contract | OpenAPI 3.1 validation of every T1 API response with `kin-openapi` (response validator middleware in tests); proxy problem bodies validated against the P1–P4 schema |
| Import rules | `depguard`: runtime types only in `pkg/runtime/kagent`; ConfigMap storage specifics (`adc-status`, `spec.yaml`, envelope keys) only in `pkg/storage/configmap` (IT-SWAP-06) |

### 1.4 CI stages and runtime budgets

| Stage | Contents | Trigger | Budget (wall clock, p95) | Parallelism |
|---|---|---|---|---|
| S0 lint + unit | `golangci-lint` (+ depguard), `go vet`, T0 (+ `-race`), short fuzz (10 s per target), UI Vitest, `helm-unittest` | every push | ≤ 6 min | 4 shards |
| S1 T1 integration | all T1 contract and suite tests (`-tags=t1`) incl. IT-PROXY T1 rows and the `memstore` contract run | every push | ≤ 8 min | 4 shards |
| S2 T2 envtest | admission (VAP; `webhook-off` and `webhook-on` variants), RBAC, CredentialStore, StorageBackend/StatusStore/ArgoStatusReader, controller core, Runtime Adapter goldens (incl. LLM route flag-on/flag-off, inbound routes, routing table, default-template merge), IT-SWAP on `crdfake` (`-tags=t2`) | every PR | ≤ 15 min | 4 shards |
| S3 UI component | Playwright CT (Chromium; Firefox nightly) + axe | every PR touching `web/` or `api/` | ≤ 8 min | 2 shards |
| S4a T3 smoke | IT-EGW-01/06/07, IT-LLM-01/02/03, IT-PROXY-01/17/18/23, IT-RAG-27/28, IT-ESO-01, IT-TEL-05 | every PR touching `pkg/runtime`, `pkg/inbound`, `cmd/adc-inbound-proxy`, `pkg/credentials`, `charts/` | ≤ 20 min | 1 cluster |
| S4b T3 full | all T3 suites of §3 | merge queue + nightly | ≤ 50 min | 2 clusters (suites partitioned: egress/LLM/ESO/catalog vs proxy/telemetry/GitOps) |
| S5 fault injection | §5 | nightly | ≤ 55 min | 1 cluster (destructive) |
| S6 spikes / compatibility | §6 spike suites against the platform's kagent, agentgateway, ESO, ArgoCD and Kubernetes versions (+ next candidate versions); SP-22 against the real Anthropic API (key from secret/ESO, budget-capped) | on platform version bump; weekly | ≤ 45 min | 1 cluster per version |
| S7 long fuzz | 30 min per fuzz target | nightly | ≤ 60 min | 8 shards |

Gate: S0–S3 required for PR merge; S4b required in the merge queue; S5–S7 failures open
severity-ranked tickets and block the next release candidate. Flaky tests are quarantined only
with a ticket and an owner; quarantine > 14 days fails S4b.

### 1.5 Common parameters

| Parameter | Value (component tests) | Note |
|---|---|---|
| `Tc_sync` (commit → ArgoCD Synced, T3, refresh annotation used) | 60 s | NFR-042 target; 08 uses 120 s |
| `Tc_ready` (Synced → Runtime Agent Ready with `stub-llm`) | 120 s | 08 `T_ready` 300 s |
| `Tc_route` (gateway key/route/policy change effective in agentgateway) | 15 s | bound to be confirmed by SP-01 |
| `Tc_rotate` (value write → consumer uses it) | ESO `refreshInterval` of fixture (`30s`) + `force-sync` + 30 s | confirmed by SP-07 |
| `Tc_reload` (routing-table generation or webhook Secret change effective at the proxy) | 10 s after the controller writes it | FR-100; 08 `T_reload` |
| Reveal timeout | 10 s (`secrets.reveal.timeout`) | 04 §4.2.6 |
| Proxy streaming idle timeout (override) | 5 s | default 300 s (`inboundProxy.streaming.idleTimeout`) |
| Webhook failure rate limit | 10 / min / source IP | NFR-005 |
| Reasoning flag | `runtime.kagent.reasoning.enabled`: golden variants `flag-on` and `flag-off`; T3 default `true` (as 08 fixture), fault/compat runs also `false` | FR-054, GAP-01 |
| Agent base URLs (T3) | internal `http://adc-inbound.adc-system.svc.cluster.local:8080/agent`, external `https://agents.adc.test/agent` (via `adc-edge`) | FR-087, D-Q-25 (same path) |
| Webhook base URL (T3) | `https://agents.adc.test/webhooks` | FR-097 |
| Internal caller header | `X-ADC-Caller` (`inboundProxy.internal.callerHeader`); caller namespace labelled `adc.dev/agent-caller: "true"` | Q-31 proposal, D-Q-20 |
| Canary format | `CANARY-<credential>-<32 hex>` fresh per run | 08 §2.3 |
| Test identities | `alice` (admin), `bob`, `carol` (users); agent callers `internal:ci-bot`, `webhook:<connection>` | 08 §3.2 |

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

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-PE-01 | Precondition violations are fail-safe | T0 | `AuthorizeChange(p, nil, nil, …)`; `before`/`after` with different `Ref`; `after` of a different kind | `Decision{Allowed:false}` (no panic) for user and admin; logged as programming error | AuthorizeChange Pre; I-18 |
| IT-PE-02 | Unresolvable contained-object flags (*Revised 2026-12-10*) | T0 | user adds Model `ghost` for which `TargetFlags` returns `ok=false` to an open Worker; user removes `ghost` from an open Worker; same removal from a Worker with adminRelate | add → `adminConnect` (flags treated as all set, fail-safe); removal from the open Worker → **allowed** (contained flags not consulted for removal); removal from the adminRelate Worker → `adminRelate` with `Resource` = the Worker | AuthorizeChange; FR-015, FR-017; 04 §4.2.2 steps 4–5 |
| IT-PE-03 | Determinism and ordering (*Revised 2026-12-10*) | T0 | crafted request of 04 §5.8 (Worker `w` with adminRelate: add Model `fable` (adminConnect), remove Prompt `p`, set `adminEdit`) evaluated 1 000× and with shuffled association order | identical `Decision`; 4 reasons sorted by (code, resource): `adminConnect Model/fable`, `adminRelate Worker/w (model +fable)`, `adminRelate Worker/w (chain −p)`, `flagsAdminOnly Worker/w`; each `adminRelate` reason carries `Resource` = `Worker/w` and the changed `Association` | AuthorizeChange Post; FR-023; AC-PERM-27 (cause) |
| IT-PE-04 | admin short-circuit (property) | T0 | `rapid`: random kinds, flags, harness profiles, before/after diffs, principal admin | always `Allowed` for `AuthorizeChange`, `AuthorizeAction` (except withdrawn `invoke`, IT-PE-12) | FR-003, FR-010 |
| IT-PE-05 | Monotonicity in flags (property) | T0 | random user change; set one more flag on any involved object | a denied decision never becomes allowed | 04 §4.2.2 test obligation |
| IT-PE-06 | AllowedActions consistent with decisions (property, *Revised 2026-12-10*) | T0 | random object + principal | `Update` == `AuthorizeChange(before, before+descriptionEdit)`; `Delete` == delete decision; `ChangeFlags` == flag-change decision; `RevealValue/WriteValue` == `AuthorizeAction`; `ChangeContainedLists` == decision for any contained-list change of `obj`; `SetHarnessOverride` == decision for a profile change (Worker only); `ProtectedAssociations` == all contained entries when `ChangeContainedLists=false`, else empty; no `Invoke` field | AllowedActions Post; UI-3…UI-7 |
| IT-PE-07 | Prompt-chain diff under contains rules (*Revised 2026-12-10*) | T0 | Worker chain `[p-safety, A(inline), B(inline), p-base]` where `p-safety` has adminRelate. Container Worker **without** adminRelate: (a) insert `p-style`; (b) move `p-base` to front; (c) remove `p-safety`. Container Worker **with** adminRelate: (d) insert `p-style`; (e) swap `p-safety`/`p-base`; (f) remove `p-base`; (g) edit inline text `A` only; (h) move inline `B` before `p-safety` (promptRef subsequence unchanged) | (a)(b)(c) allowed (contained `p-safety`'s adminRelate irrelevant); (d)(e)(f) one `adminRelate` reason each with `Resource` = Worker; (g)(h) allowed for the user (inline items governed by adminEdit only while the promptRef subsequence is unchanged, proposed DM-Q-14) | FR-017, FR-020, DM-INV-12; AC-PERM-15/30 (cause) |
| IT-PE-08 | Re-save is not an add | T0 | Worker already contains adminConnect Model `fable`; user edits description and re-saves | allowed (DM-INV-11 "re-saving … is not an add") | FR-015 |
| IT-PE-09 | Create rules (*Revised 2026-12-10*) | T0 | user creates Worker with explicit default flags and default profile; with `adminRelate:true`; with `harnessProfile: claude`; user creates Model with default flags; admin creates Model with `adminEdit:false`; admin creates Worker with `harnessProfile: claude` | allowed; `flagsAdminOnly`; `harnessOverrideAdminOnly`; `adminOnlyKind` (+ no `flagsAdminOnly`); allowed; allowed (allow-list check is validation, IT-API-17) | FR-010…FR-012, FR-077; DM-INV-27 |
| IT-PE-10 | Delete of a containing object (*Revised 2026-12-10*) | T0 | user deletes (a) Worker with adminRelate set containing ≥ 1 object; (b) Worker with adminRelate set and empty lists; (c) open Worker containing `p-safety` (adminRelate on the Prompt); (d) Worker with adminEdit set | (a) `adminRelate` (FR-021, proposed Q-28); (b) allowed; (c) allowed (contained flags irrelevant); (d) `adminEdit` | FR-021, DM-INV-23; AC-PERM-20 (cause) |
| IT-PE-11 | Association attribute changes (*Revised 2026-12-10*) | T0 | user edits Connection binding on rule `r1` (change `format`, header name, rule path) and `inbound` attributes: (a) Connection with adminEdit cleared and adminRelate set; (b) Connection with adminEdit cleared, adminRelate unset, binding to `pinned-token` (adminRelate on the Credential); (c) Worker with adminRelate changes `connectionRefs[].outbound` or `inbound.targetModel` | (a) `adminRelate` per changed entry, `Resource` = the Connection; (b) allowed; (c) `adminRelate` with `Resource` = the Worker | FR-020, DM-INV-12; AC-PERM-16 (cause) |
| IT-PE-12 | AuthorizeAction table (*Revised 2026-12-10*) | T0 | actions × {admin, user} × Credential adminEdit {set, unset} × source {managed, existing} | `revealValue`: user+set → `credentialValue`; `writeValue`/`refreshValue`: user+set → `adminEdit`; source type never changes the decision; `instantiateConnector`: user → `adminOnlyKind`; `invoke` (withdrawn): `Allowed=false` with **no** reason for every principal and never issued by C2 (static check: no caller) | AuthorizeAction; FR-016, FR-042, FR-046 |
| IT-PE-13 | FR-042 implication (property) | T0 | random Credential/principal | `WriteValue ⇒ RevealValue` and `¬RevealValue ⇒ ¬WriteValue` (write-only never needed in the MVP matrix) | FR-042 (not covered by 08, §7.2) |
| IT-PE-14 | Fuzz robustness | T0 (fuzz) | `FuzzAuthorizeChange` over decoded random manifests (via `ObjectCodec.Decode`) | no panic; any internal error → deny | NFR-007; 04 C3 failure modes |
| IT-PE-15 | Goroutine safety and latency | T1 (`-race`) | 64 goroutines × 10 000 decisions on a 500-object snapshot | no race; p99 < 1 ms | Concurrency "pure, goroutine-safe"; timeout < 1 ms |
| IT-PE-16 | Contained object's adminRelate never changes a decision (property, new) | T0 | `rapid`: random user change; toggle adminRelate on any **contained** object of the change | decision identical before/after the toggle | 04 §4.2.2 test obligation; `00` §13.5; AC-PERM-30 (cause) |
| IT-PE-17 | Harness override is admin-only (new) | T0 | Worker with Helm default `default`: user update keeping an admin-set `claude` profile (description edit); user update changing `claude` → `default`; user update `default` → `codex`; admin update `default` → `claude`; `HarnessDefaults{DefaultProfile: default}` vs `{DefaultProfile: kagent2}` | allowed; `harnessOverrideAdminOnly`; `harnessOverrideAdminOnly`; allowed; create-time comparison uses the passed `HarnessDefaults` | FR-077, DM-INV-27; Q-32; AC-WORKER-16 (cause) |
| IT-PE-18 | Credential-containing kinds as containers (new) | T0 | user (adminEdit cleared on the container) changes: Model `credentialRef` (AS-6); Connection rule binding (AS-7); Connection `inbound.sharedSecretRef` (AS-8); GitRepository `credentialRef` (AS-9) — each with container adminRelate set / unset, and new Credential with adminConnect set / unset | container adminRelate set → `adminRelate` (`Resource` = container); unset + adding adminConnect Credential → `adminConnect` (`Resource` = Credential); unset + Credential without adminConnect → allowed | FR-015, FR-017; DM-INV-11/12; AC-PERM-11/16 (cause) |
| IT-PE-19 | adminRelate on objects that contain nothing (new) | T0 | admin sets adminRelate on Prompt and Credential; user edits them and uses them in containers | no decision changes anywhere (FR-018; proposed Q-28 / DM-Q-12) | FR-018 |
| IT-PE-20 | Composite FR-019 (new) | T0 | user adds open Model to (a) Worker with adminEdit set; (b) Worker with adminRelate set; (c) Worker with both; (d) open Worker adding `stub-locked` | (a) `adminEdit`; (b) `adminRelate`; (c) `adminEdit` + `adminRelate`; (d) `adminConnect` | FR-019, DM-INV-13; AC-PERM-19 (cause) |
| IT-PE-21 | ProtectedAssociations shape (new) | T0 | `AllowedActions` for `bob` on Worker `at-rel-src` (adminRelate) and on `at-beta` | `at-rel-src`: `ChangeContainedLists=false`, `ProtectedAssociations` = every chain promptRef, Model, Connection and GitRepository entry with `container` = the Worker; `at-beta`: `ChangeContainedLists=true`, empty list | AllowedActions; UI-6; AC-PERM-15 (cause) |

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
| IT-OS-16 | Lifecycle algorithm (*Revised 2026-12-10*) | T1 | table over `memstore` live objects + status ConfigMaps, `fake-argo` and git ancestry fixtures (`test/fixtures/lifecycle/*.yaml`): rules 1–8 of 04 §6.1 incl. absent-in-git with object ConfigMap → `Deleting`, `in-use` finalizer > 5 min → `Error/InUse`, undecodable manifest (`EnvelopeInvalid`, `UnsupportedSchemaVersion`, `InvalidSpec`), ArgoCD revision not descendant, `OperationPhase=Running`, live change-id mismatch, per-resource `OutOfSync`, ArgoCD `Failed` (VAP rejection message), status ConfigMap absent, status `object-uid` ≠ live UID, `observedChangeId` ≠ change-id, `observedSpecHash` ≠ `sha256(spec.yaml)`, `Ready=Unknown`, `Ready=True`, partial reasons (`SomeRuntimeAgentsNotReady`, `SettingsPartiallyApplied`, `ReasoningDisabledByPlatform`), non-partial `Ready=False`, stale cache 61 s, `SyncTimeout` | each row yields the documented state/reason; Worker with `NoModels` yields `Synced` (never `Ready`, 05 §3.6); a Model with `ReasoningDisabledByPlatform` yields `Degraded` | Status; FR-134, FR-075 |
| IT-OS-17 | Status when cluster cache stale (*Revised 2026-12-10*) | T1 | `memstore` reports stale > 60 s (Get/List `*UnavailableError{kubernetes}`); `fake-argo.HasSynced=false` | per-object state `Unknown`, no error returned | Status errors |
| IT-OS-18 | Watch ordering and resume | T1 | subscribe; 50 status changes on 5 objects (status ConfigMap updates); reconnect | per-object order preserved; initial `SYNC` marker after current state; duplicates possible but `(ref, resourceVersion)` unique after client dedupe; ctx cancel closes the channel within 100 ms | Watch |
| IT-OS-19 | Out-of-band invalid manifest (*Revised 2026-12-10*) | T1 | foreign commits write (a) `console/prompts/bad.yaml` that is not a ConfigMap envelope; (b) envelope with `schema-version: v9`; (c) valid envelope with an unknown field in `spec.yaml` | `bad` exposed with `Error/EnvelopeInvalid`, `Error/UnsupportedSchemaVersion`, `Error/InvalidSpec` respectively; all other objects readable; mutations on other objects succeed | 04 C4 failure modes; AC-GITOPS-07 |
| IT-OS-20 | Snapshot age when fetch fails | T1 | `git-http` down for 3 fetch intervals | reads served; `X-ADC-Snapshot-Age` ≥ 60 s; `adc_gitops_snapshot_age_seconds` gauge increases | §6.4 git row |
| IT-OS-21 | Status carries Worker runtime-agent endpoints (new) | T1 | status ConfigMap of `worker.at-alpha` with `runtimeAgents[]` (one route accepted, one not) | `LifecycleStatus.RuntimeAgents` per agent with `state`, `reason`, `endpoints` and `routeAccepted` copied unchanged from `status.yaml`; Conditions copied | Status; FR-075, FR-078 |
| IT-OS-22 | Codec-independent snapshot (new) | T1 | same baseline tree encoded with the `crdfake` codec; build a snapshot with that backend's `Codec()` | `Snapshot` content (refs, flags, associations, versions as blob SHAs of the respective files) is equal modulo `Version`; no code path outside the codec inspects envelope keys | 04 §1.3 item 4; IT-SWAP |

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
| IT-CODEC-01 | Encode golden per kind *(configmap)* | T0 | encode one fixture object per kind (Worker with chain/inline/Models/Connections, Model with reasoning, Connection with egress + inbound, GitRepository `rw-branch`, Prompt with multi-line text, Credential `managed` and `existing` with `remoteRef.properties` and `version`), also from differently ordered input maps | byte-identical to golden: `apiVersion: v1`, `kind: ConfigMap`, `metadata.name: <kind-lowercase>.<name>`, `namespace: adc-objects`, labels `console.adc.dev/managed: "true"`, `console.adc.dev/kind`, `console.adc.dev/name`, annotations `console.adc.dev/kind: <Kind>`, `console.adc.dev/schema-version: v1alpha1`, `argocd.argoproj.io/sync-wave` (Credential `-3`, Model/Prompt `-2`, Connection/GitRepository `-1`, Worker `0`), audit annotations and `change-id`; `data` has exactly the key `spec.yaml` written as a block scalar, keys in Go struct order, 2-space indent | Encode Post; 05 §2.0, §8.1; DM-INV-30; AC-GITOPS-10 (cause) |
| IT-CODEC-02 | Encode strips server and status fields | T0 | object with `status`, `uid`, `resourceVersion`, `managedFields`, `finalizers`, `generation` | none present in the output; `status` never in `spec.yaml`; no `status.yaml` key | Encode Post; DM-INV-31 |
| IT-CODEC-03 | Round trip (property) | T0 | `rapid` generator over all six `<Kind>Spec` types (incl. optional fields, Unicode text, empty lists) | `Decode(Encode(x))` deep-equals `x` after defaulting; `Encode(Decode(b)) == b` for every golden | Encode/Decode; 05 §10.1 |
| IT-CODEC-04 | Defaults applied on decode | T0 | manifests without `permissions` per kind; Worker without `invocationMode` | flags = kind defaults (Model/Connection/GitRepository/Credential `adminEdit: true`; Worker/Prompt none, FR-011); other JSON Schema defaults applied | Decode Post; FR-011; 05 §2.2 |
| IT-CODEC-05 | Envelope errors *(configmap)* | T0 | not a ConfigMap; missing `console.adc.dev/kind` annotation; label/annotation kind mismatch; name ≠ `<kind>.<name-label>`; two data keys; `binaryData`; `status.yaml` key; missing `managed` label | `*ValidationError{code: EnvelopeInvalid}` with the offending path | Decode errors; DM-INV-30/31 |
| IT-CODEC-06 | Schema-version and spec errors | T0 | `schema-version: v9`; unknown field in `spec.yaml`; CEL rule violation (e.g. `inbound.targetModel` not in `modelRefs`); type error (`adminEdit: "ture"`) | `UnsupportedSchemaVersion`; `InvalidSpec` with field path `spec.<…>` for each | Decode errors; 05 §2.2 point 1; DM-INV-28 |
| IT-CODEC-07 | DecodeLive equals Decode | T0 | `unstructured` live ConfigMap (with `uid`, `resourceVersion`, `managedFields`, `finalizers`, `deletionTimestamp`) vs git bytes of the same object | equal logical object; server fields ignored by the logical object and exposed only via `StorageBackend.Get` metadata | DecodeLive; 05 §10.1 |
| IT-CODEC-08 | Path is backend-independent | T0 | `Path(kind, name)` for all kinds with the `configmap` and `crdfake` codecs | `console/<kind-plural>/<name>.yaml` for both (`gitops.path` honoured) | Path; 05 §8.1, §10.3 |
| IT-CODEC-09 | Schema lookup | T0 | `Schema(Worker, v1alpha1)`; `Schema(Worker, v9)`; `SupportedSchemaVersions(Worker)` | embedded schema incl. CEL rules (same bytes as published `/api/schemas/worker/v1alpha1.json`, proposed); error for `v9`; `[v1alpha1]` | Schema; 05 §10.2 |
| IT-CODEC-10 | Spec hash stability | T0 | `sha256(data["spec.yaml"])` from git bytes vs from the live ConfigMap after an ArgoCD-style apply (YAML re-serialisation of `metadata` only) | identical (`observedSpecHash` input, 05 §2.4) | 05 §2.4; 04 §6.1 rule 5 |
| IT-CODEC-11 | Fuzz | T0 (fuzz) | `FuzzDecodeEnvelope` over random YAML/ConfigMaps | no panic; every failure is a `*ValidationError` with one of the three codes | Decode; NFR-007 |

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
| IT-SW-11 | Generate precondition (*Revised 2026-12-10*) | T2 | `existing` webhook secret; `managed` `api-key`; `managed` `webhook-shared-secret` without `generation.mode: random` | `*ValidationError` each (DM-INV-29) | Generate Pre |
| IT-SW-12 | Reveal and Meta (*Revised 2026-12-10*) | T2 | Reveal before any value (test makes the reveal ExternalSecret fail with "key not found"); Reveal after Put (test materialises `adc-reveal-<cred>` and sets Ready); Reveal where Ready never comes; Meta | `*NotFoundError`; value + meta returned, **both** `ExternalSecret adc-reveal-<cred>` (force-sync) and Secret `adc-reveal-<cred>` deleted before return; `*UnavailableError{secretStore}` after `secrets.reveal.timeout` (10 s) with best-effort cleanup; Meta reads no value (no reveal objects created) and `ValueMeta` JSON has no value-bearing field (reflection test) | Reveal, Meta; FR-016, FR-046; DM-Q-16 |
| IT-SW-13 | Delete semantics (*Revised 2026-12-10*) | T2 | Delete `managed` twice; Delete never-written; Delete `existing` | `managed`: push Secret + PushSecret absent; provider entry deletion requested (PushSecret `deletionPolicy: Delete`, ASM-04); `existing`: push Secret/PushSecret absent, **no** deletion of the provider entry (PushSecret deleted with a never-delete policy, V-23); `nil` each time | Delete; FR-045; DM-INV-24 |
| IT-SW-14 | Kubernetes API unavailable | T2 | stop envtest API server (or toxiproxy reset) | `*UnavailableError{kubernetes}` for every method within the 5 s/3 s deadlines | errors; §6.4 |
| IT-SW-15 | No value leakage | T2 | run IT-SW-02…22 with canaries | canary scan of captured logs, span attributes/events, error strings, Kubernetes Events, ConfigMaps: zero matches; spans `adc.credential.<op>` carry name, source type and value version only | NFR-001, FR-041 |
| IT-SW-16 | Pinned version is read-only (new) | T2 | Credential with `remoteRef.version: "3"`: Put, Generate; Meta | `*ValueReadOnlyError{Reason: versionPinned}` for writes, nothing written; `Meta.ReadOnly=true` | Put/Generate Pre; DM-INV-32 |
| IT-SW-17 | Existing entry: named properties only (new) | T2 | `existing` Credential, `remoteRef.properties: {value: api_key}`; Put `v` | PushSecret maps console key `value` → provider property `api_key` only; no other property listed; PushSecret carries the never-delete policy (V-23); `ValueMeta.Source=existing` | Put Post; 05 §3.1; DM-INV-32; SP-24; AC-CRED-17 (cause) |
| IT-SW-18 | Existing entry never written by the console (new) | T2 | Meta on an `existing` Credential that was only referenced | `ValueVersion=0`, `UpdatedAt=nil`, `Source=existing`, `StoreSynced` from reveal-free metadata only | Meta |
| IT-SW-19 | Reveal of an existing entry (new) | T2 | Reveal on `existing` (provider property `api_key`) | value returned under console key `value`; reveal objects deleted; identical code path to managed | Reveal; FR-046; AC-CRED-16 (cause) |
| IT-SW-20 | Concurrent reveals share one ExternalSecret (new) | T2 (`-race`) | 20 concurrent Reveal of the same Credential | exactly one `ExternalSecret adc-reveal-<cred>` created (singleflight); all callers receive the value; cleanup once | Reveal concurrency |
| IT-SW-21 | System values (new) | T2 | `WriteSystemValue("adc/gateway-tokens/at-beta-stub-a","token",…)` and a per-Model gateway key as `adc-controller` SA; same as `adc-console` SA; `DeleteSystemValue` twice | entries written with label `console.adc.dev/type=gateway-token` / `gateway-key`; console SA denied (VAP/RBAC); delete idempotent; values never revealable through E16 (no Credential object, 404) | WriteSystemValue/DeleteSystemValue; 04 §7.4 |
| IT-SW-22 | Reveal leftovers swept (new) | T2 | crash between create and delete of reveal objects (test hook); controller sweep with fake clock +6 min | `adc-reveal-*` ExternalSecret/Secret older than 5 min deleted by C6's sweep | 04 §6.3; D-Q-23; T-19 |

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

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-RA-01 | Capabilities constant and consumed (*Revised 2026-12-10*) | T1 | call twice; default templates with D = 0 (`default`) and D = 2 (`claude`); API validation of a Worker with `MaxDistinctPromptRefs(profile)+1` distinct Prompts; Helm `reasoning.enabled` false/true | identical values per process; `MaxDistinctPromptRefs("default")=18`, `("claude")=16`; API 422 with the capability message; `Reasoning["anthropic"] = {Mechanism: gatewayBodyInjection, Enabled: <flag>}`; `CallerProtocol="a2a"`; `HarnessProfiles` = Helm keys; no `workspaces` capability advertised | Capabilities; DM-INV-21; FR-054; AC-WORKER-15 (cause) |
| IT-RA-02 | ApplyCredential per consuming namespace (*Revised 2026-12-10*) | T2 | Credential contained by a Model (inference), a Connection binding, a webhook (`sharedSecretRef`); then remove the Model's containment | ExternalSecrets `adc-cred-<cred>` in exactly the consuming namespaces — `adc-egress` (Model inference and Connection bindings) and `adc-system` (webhook, target Secret labelled `console.adc.dev/type=webhook-shared-secret`); **never** `adc-runtime`; after removal only the no-longer-needed copy is deleted | ApplyCredential Post; 06 §3.1 |
| IT-RA-03 | Apply idempotency (all Apply*) | T2 | call each Apply method (incl. `ApplyInbound`) twice with identical input | second call performs zero writes (API-server audit/`resourceVersion` unchanged) and returns equal `RuntimeStatus` | Apply* idempotency (SSA) |
| IT-RA-04 | RefreshCredential precondition | T2 | `valueVersion` ≤ `observedValueVersion`; then `valueVersion` = observed+1 | no write; then every ExternalSecret of the Credential annotated `force-sync: "<valueVersion>"` | RefreshCredential; ASM-05 |
| IT-RA-05 | ApplyModel (*Revised 2026-12-10*) | T2 | golden cases G-MODEL-* and G-LLM-* (§4) with reasoning flag on/off; provider not mappable | ModelConfig + per-Model gateway key + LLM route objects match goldens; flag off with `reasoning` set → `SettingsApplied=False, ReasoningDisabledByPlatform`, `unappliedSettings` lists `spec.reasoning`; Claude-family use → `ParameterNotSupportedByHarness` for dropped fields; provider not mappable → `*UnsupportedError` | ApplyModel; 06 §3.2 |
| IT-RA-06 | ApplyPrompt | T2 | G-PROMPT-* | ConfigMap matches golden (label `kagent.dev/prompt-library: "true"`, key `prompt`, trailing newline trimmed); removed when no Worker with Runtime Agents contains the Prompt | ApplyPrompt |
| IT-RA-07 | ApplyConnection | T2 | G-CONN-*; binding `in: query` | goldens; query binding → `*UnsupportedError` (or condition `NotSupported`, GAP-13) | ApplyConnection |
| IT-RA-08 | ApplyConnection with unresolved Credential | T2 | call with a binding whose ExternalSecret is not Ready | retriable error; no partial route without credential policy (all-or-nothing per rule: HTTPRoute rule absent or its credential policy present) | ApplyConnection Pre |
| IT-RA-09 | ApplyWorker fan-out and pruning (*Revised 2026-12-10*) | T2 | Worker with Models [stub-a, stub-b] → remove stub-b in the next call | first: per Runtime Agent the merged AgentTemplate, Agent, EgressPolicy (if outbound), gateway token, inbound `HTTPRoute <a>-inbound` per golden; second: all `at-alpha-stub-b` objects (incl. inbound route and gateway key entries) deleted **in the same call**; `PerAgent` has only stub-a | ApplyWorker Post; FR-074 |
| IT-RA-10 | ApplyWorker capability precondition (*Revised 2026-12-10*) | T2 | distinct Prompts > `MaxDistinctPromptRefs(profile)`; invalid name; profile not in `HarnessProfiles` | `*UnsupportedError` / `*ValidationError`; nothing applied | ApplyWorker Pre |
| IT-RA-11 | Harness change recreates Agent | T2 | kagent Agent CRD with its `harnessRef` immutability CEL installed; admin changes Worker `harnessProfile` | adapter deletes then creates the Agent (UID changes; watch shows DELETED before ADDED); an in-place update is never attempted (API-server audit) | ApplyWorker concurrency note; GAP-05 |
| IT-RA-12 | Delete progress | T2 | runtime object with a test finalizer; `Delete(ref)` repeatedly; remove finalizer | `done=false` until gone, then `true`; repeated calls safe | Delete |
| IT-RA-13 | RuntimeRef | — | — | **Withdrawn (2026-12-10: `RuntimeRef` removed with C10; endpoint URLs are computed by C18 — IT-EP)** | — |
| IT-RA-14 | SetupWatches re-enqueue (*Revised 2026-12-10*) | T2 | edit a generated HTTPRoute; delete a generated Agent; edit a Helm default AgentTemplate; edit a Harness profile; delete `adc-inbound-routes` | owner console object(s) re-enqueued (for template/harness changes: every Worker using that profile); objects restored by next reconcile (SSA force) | SetupWatches; §6.3 |
| IT-RA-15 | Retriable errors | T2 | toxiproxy returns 500/timeout from API server for Agent writes | `*UnavailableError`; C6 sets `RuntimeReconciled=False, ApplyFailed`; retry succeeds after recovery | Apply* errors |
| IT-RA-16 | Leader-only | T2 | two controller managers with leader election | only the leader writes (field manager + pod identity in managedFields); failover within lease duration | concurrency "leader-only" |
| IT-RA-17 | ApplyInbound (new) | T2 | table built from G-INBOUND (2 Workers, 3 Runtime Agents, `hook-main` worker-name mode, `hook-default` helm-default, a Worker with zero Models selecting `hook-main`); call with permuted input order; call again unchanged; then change one Secret name | ConfigMap `adc-system/adc-inbound-routes`, key `routes.yaml` (I-39), equals golden (sorted, `schemaVersion: v1`); permutation → byte-identical content; unchanged → no new `generation`; content change → `generation` +1 and new content hash; zero-Model Worker → `runtimeAgent: ""`; no secret value anywhere (canary scan) | ApplyInbound; 04 §4.2.14; FR-100 |
| IT-RA-18 | WebhookReady from proxy hash (new) | T2 | proxy-reported hash (fixture `/readyz` payload or response header captured by the adapter's status reader) equal / different / absent | Connection `WebhookReady=True` / `False` (stale table) / `Unknown` (proxy down) | ApplyInbound Post; 06 §8; 04 §6.3 |
| IT-RA-19 | DefaultTemplates (new) | T2 | Helm-rendered default templates with MCP tool refs, Skills, plugins and data sources; one template missing | `TemplateSummary` per profile (`MCPTools`, `Skills`, `Plugins`, `DataSources` = D); missing template → `*UnavailableError` for E38 and Worker `Valid=False, UnknownHarnessProfile` (IT-RAG-36) | DefaultTemplates; FR-079; AC-WORKER-18 (cause) |
| IT-RA-20 | Composing backend skips † sub-reconcilers (new) | T2 | adapter with `StorageBackend.Capabilities().ComposesRuntimeObjects=true` (test flag) | CredentialSync, ModelSync, PromptSync, ConnectionSync produce no objects; WorkerSync, InboundSync, GatewayToken and Status still run | 04 §3.7 †; 05 §10.1; GAP-31 |
| IT-RA-21 | Per-Model gateway key lifecycle (new) | T2 | Model `stub-a` first used by one Runtime Agent; second Worker uses it; both removed | one `WriteSystemValue(<prefix>gateway-keys/models/stub-a)` on first use; ExternalSecrets `adc-llmkey-stub-a` in `adc-runtime` and `adc-egress`; no second write; `DeleteSystemValue` + ExternalSecrets removed when no Runtime Agent uses the Model | 04 §7.4; 06 §3.2 |
| IT-RA-22 | Reasoning effort mapping (new) | T1 | `reasoning.effort` ∈ {`none`, `low`, `medium`, `high`, `max`} × flag {on, off} | flag on: `none` → no `thinking` override and no `output_config` transformation; `low/medium/high` → override `thinking: {type: adaptive}` + CEL merge with that effort; `max` → per Q-33 (parameter; default: rejected by validation); flag off → neither, reason `ReasoningDisabledByPlatform` | ApplyModel; FR-054; Q-33 |

### 2.9 RuntimeClient (C10, former 04 §4.2.9) — IT-RC — Withdrawn

All rows **Withdrawn (2026-12-10: C10 withdrawn — the console contains no runtime invocation
client, `00` §13.6, ADR-006)**. Behaviour that still exists on the call path is now owned by the
Inbound Auth Proxy (pass-through) and kagent, and is tested by IT-PROXY:

| ID | Former purpose | Now covered by |
|---|---|---|
| IT-RC-01 | Message size precondition | — (proxy enforces only the webhook body limit, IT-PROXY-08) |
| IT-RC-02 | Invoke request shape (headers, identity JWT) | IT-IDF-01/02, IT-PROXY-23 |
| IT-RC-03 | insecure mode | — (dev-only kagent `insecure` mode; chart refusal tested in IT-PROXY-30) |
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

### 2.10 ConnectorCatalog (C12, 04 §4.2.10) — IT-CAT

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-CAT-01 | List | T1 | Helm `catalog.enabled` subset | only enabled; sorted by ID | List |
| IT-CAT-02 | Get unknown | T1 | `Get("nope")` | `*NotFoundError` → E26 404 | Get |
| IT-CAT-03 | Instantiate parameter validation | T1 | missing required; pattern violation (`owner="a/b"`, `${x}`, newline, `../`) | `*ValidationError` with one `FieldError` per parameter; E27 422 | Instantiate Pre |
| IT-CAT-04 | Instantiate is pure | T1 | instantiate 100× | identical drafts; zero git pushes, zero Kubernetes writes | Instantiate Post |
| IT-CAT-05 | Provenance and unbound slots | T1 | instantiate `git-provider/github` variant `ro-api` | draft has `connectorRef{id, variant, version}`; credential slots unbound | Instantiate Post; FR-121 |
| IT-CAT-06 | Invalid template at startup | T1 | extra template with malformed rule | that template disabled + error log; others listed; process ready | 04 C12 failure modes; FR-144 |
| IT-CAT-07 | Authorisation | T1 | E27 as `bob` | 403 `adminOnlyKind` | Instantiate Pre; FR-012 |
| IT-CAT-08 | Data-driven extension | T1 | add a new template (existing injection method) via `catalog.extraTemplatesConfigMap` | listed and instantiable without code change | NFR-060 (§7.2) |

### 2.11 WebhookVerifier (C17 Inbound Auth Proxy, 04 §4.2.11; formerly C11) — IT-WV

*Revised 2026-12-10:* the interface moved unchanged in substance into the Inbound Auth Proxy
(package `pkg/inbound/webhook`); `VerifyConfig` is built from the routing table. The contract
rows stay valid and keep their IDs; the end-to-end webhook rows of the withdrawn IT-WR are
re-homed to IT-PROXY.

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-WV-01 | HMAC current / previous | T0 | GitHub vectors `test/fixtures/webhooks/github/*.json` + `.sig`; previous secret before / after `PrevUntil` | OK; OK `UsedPrevious=true`; after expiry `bad_signature` | Verify Post; Q-13 |
| IT-WV-02 | Failure reasons | T0 | missing header; wrong prefix; non-hex; body mutated by 1 byte; empty body | `missing_signature`, `bad_signature` ×4 | Verify |
| IT-WV-03 | header-token | T0 | token with/without configured prefix | OK / `bad_signature` | Verify; FR-098 |
| IT-WV-04 | Replay window | T0 | timestamp header configured; `now−6 min`, `now−4 min`, missing; window 0 | `stale_timestamp`, OK, `missing_signature`, timestamp ignored | Verify; FR-098 (§7.2) |
| IT-WV-05 | Constant-time, no early exit | T0 | instrumented MAC counting both candidates; dudect-style timing test (10⁵ samples, first-byte vs last-byte mismatch) | both candidates always computed; Welch t-statistic below threshold | Verify; NFR-005 |
| IT-WV-06 | Raw-body precondition (*Revised 2026-12-10*) | T1 | proxy P1 path: JSON body with whitespace/unicode escapes, chunked transfer encoding | verification uses the exact received bytes (not re-encoded), read before any parsing | Verify Pre |
| IT-WV-07 | Fuzz + goroutine safety | T0 (fuzz, `-race`) | random headers/bodies | no panic, no race; never OK without a valid MAC | Verify concurrency |

### 2.12 AuditLogger (C14, 04 §4.2.12) — IT-AUD

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-AUD-01 | Redaction precondition enforced | T0 | `Details{"apiKey":"x","token_hint":"y","note": 300 chars}` | secret-pattern keys dropped; value truncated to 256 | Record Pre; FR-161 |
| IT-AUD-02 | Schema (*Revised 2026-12-10*) | T1 | record each active `Action` (create, update, delete, setFlags, revealValue, writeValue, rotateValue, generateValue, refreshValue, deny, login, logout) | one JSON line each, `log.type=audit`, ULID `event_id` unique, fields of 04 §8.4.2 | Record Post; FR-160 |
| IT-AUD-03 | Write failure | T1 | stdout replaced by closed pipe; reveal request through API | `*AuditWriteError`; E16 → 500 with no value in body and **no** reveal ExternalSecret created (audit precedes reveal); `adc_audit_write_failures_total` +1 | Record errors; 04 C14 |
| IT-AUD-04 | Concurrency | T1 (`-race`) | 1 000 parallel `Record` | 1 000 valid, non-interleaved lines | Record concurrency |
| IT-AUD-05 | Deadline | T1 | writer blocks 1 s | error after 100 ms | Record timeout |
| IT-AUD-06 | Credential and harness details (new) | T1 | value write on `existing` entry; reveal; harness change by admin | details `source: existing`, `valueVersion`; `harnessProfile: default->claude`; withdrawn actions `invoke`/`webhookReject` never emitted by the console (static check over callers) | Record; FR-160, FR-161; AC-AUDIT-03/09 (cause) |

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

### 2.14 Inbound Auth Proxy configuration and plug-ins (C17, 04 §4.2.14; new 2026-12-10)

Package `pkg/inbound`. The routing table is the only contract between the console (C7 writes)
and the proxy (C17 loads); both sides use the same Go types, so a shared golden
(`test/fixtures/inbound/routes-*.yaml`, written by IT-RA-17) is decoded here.

#### 2.14.1 RouteTable load — IT-RT

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-RT-01 | Round trip with the adapter's output | T1 | decode the IT-RA-17 golden with the proxy loader | identical `RouteTable` value; every `WebhookRoute.Verify` builds the same `VerifyConfig` as 05 §3.3 | RouteTable; 04 §4.2.14 |
| IT-RT-02 | Unsupported or broken table | T1 | `schemaVersion: v2`; invalid YAML; duplicate (connection, webhookId) | previous table keeps serving; error log + metric; proxy becomes not-ready **only** if no table was ever loaded | RouteTable load errors; D-Q-26 |
| IT-RT-03 | Atomic swap | T1 (`-race`) | 200 concurrent lookups while generations n → n+1 → n+2 are applied | every lookup sees exactly one generation (never a mix); no race | RouteTable load concurrency |
| IT-RT-04 | Secrets before swap | T1 | generation n+1 references Secret `adc-cred-new` not yet cached; Secret arrives 3 s later | generation n serves until the Secret is cached, then n+1 is applied; `/readyz` reports `generation` + hash of the applied table | RouteTable load Pre/Post; P4 |
| IT-RT-05 | Monotonic generation | T1 | informer replays generation n−1 after n | ignored; metric `adc_inbound_routes_generation` stays n | RouteTable load |
| IT-RT-06 | No secret material | T0 | canary scan of every table produced in IT-RA-17/IT-PROXY runs | only Secret names, never values | 04 §4.2.14; NFR-001 |
| IT-RT-07 | Lookup semantics | T0 | lookups for `<webhookPath>/<c>/<id>` and `<agentPathPrefix>/<a>` with trailing slash, case variants, URL-encoded segments, `<a>` prefix of another agent (`a-b` vs `a-b-2`) | exact segment match only; case-sensitive; encoded `/` not decoded into a separator | P1/P2; 06 §6.2 |
| IT-RT-08 | Fuzz | T0 (fuzz) | `FuzzRouteTable` | no panic; invalid input never replaces a valid table | RouteTable load |

#### 2.14.2 CallerAuthenticator — IT-CAUTH

Implementations under test: `internalHeader` (internal listener) and `denyAll` (external
listener while `inboundProxy.external.agentCalls.enabled=false`), Q-31 proposal (D-Q-20/21).

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-CAUTH-01 | internalHeader | T1 | `X-ADC-Caller: ci-bot`; header absent with `requireCallerHeader` false / true | `Caller{internal:ci-bot}`; `internal:anonymous`; `*UnauthenticatedError` → 401 | Authenticate; Q-31 |
| IT-CAUTH-02 | Header value hygiene | T1 | values with CR/LF, `:`, spaces, 300 chars, non-ASCII, two header instances | `*UnauthenticatedError` (no header injection into the identity JWT `sub`) | Authenticate Pre; T-18 |
| IT-CAUTH-03 | denyAll on the external listener | T1 | any request on `external` agent routes | 401 problem with only `type`, `title`, `status`, `traceId`; `type` identifies `externalAgentAuthNotConfigured` (I-34) | Authenticate; D-Q-21 |
| IT-CAUTH-04 | Unknown listener | T1 | listener name `admin` | `*UnauthenticatedError` | Authenticate Pre |
| IT-CAUTH-05 | Goroutine safety and latency | T1 (`-race`) | 10 000 parallel calls | no race; p99 < 50 ms (in practice < 1 ms) | Authenticate concurrency/timeout |
| IT-CAUTH-06 | Plug-in seam | T1 | register a test `oidcJWT` stub implementation for the external listener via configuration only | external agent routes accept the stub's callers (`oidc:<sub>`) without changes to routing, forwarding or the console | 04 §4.2.14 ("later schemes plug in here"); `00` §12 |

#### 2.14.3 IdentityForwarder — IT-IDF

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-IDF-01 | Strip client identity | T1 | outgoing request with `Authorization`, `X-User-Id`, `X-ADC-Caller`, `Cookie` (mixed case, duplicates), plus a forged JWT in the identity header | all removed; exactly one identity header (`inboundProxy.identity.header`, default `Authorization`, V-9) carrying the proxy JWT | Forward Post; 06 §6.3; T-10 |
| IT-IDF-02 | JWT claims and signature | T1 | `Caller{internal:ci-bot}` and `{webhook:hook-main}` | `sub` = identity; `exp` ≤ now + 5 min; `iat` set; signed with `inboundProxy.identity.signingKey` (`kid` present); verifiable with the public key | Forward; GAP-18; SP-05 |
| IT-IDF-03 | Missing signing key | T1 | key Secret absent | `Forward` error → request answered 503, nothing forwarded | Forward errors |
| IT-IDF-04 | Key rotation | T1 | signing-key Secret updated (ESO refresh) | subsequent JWTs signed with the new key; no restart | 04 §7.3 |
| IT-IDF-05 | Other headers preserved | T1 | `traceparent`, `baggage`, `A2A-Version`, `Content-Type`, `Host`/`X-Forwarded-*` (trusted) | preserved; baggage gains only `adc.*` keys (`adc.worker`, `adc.model`, `adc.runtime_agent`, `adc.connection`) | 04 §8.1; GAP-30 |
| IT-IDF-06 | Goroutine safety | T1 (`-race`) | 10 000 parallel forwards with different callers | no race; no identity cross-over (each JWT `sub` matches its request) | Forward concurrency |

### 2.15 EndpointResolver (C18, 04 §4.2.15; new 2026-12-10) — IT-EP

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-EP-01 | Constructor validation | T0 | relative URL; `ftp://`; query; fragment; internal path `/agent` vs external `/agents` | startup error naming the Helm key (`endpoints.agents.internalBaseUrl` / `externalBaseUrl`) | New; FR-144; D-Q-25 |
| IT-EP-02 | Decided example | T0 | base `https://api.example.com/agent`, Worker `review`, Model `haiku-low` | `External = https://api.example.com/agent/review-haiku-low`; card `…/review-haiku-low/.well-known/agent-card.json` | AgentEndpoints; `00` §13.7; FR-087; AC-INVOKE-14 (cause) |
| IT-EP-03 | Separator and prefix handling | T0 | bases with trailing slash, with port, with nested path `/adc/agent` | exactly one `/` between base and `<worker>-<model>`; port and path preserved | AgentEndpoints Post |
| IT-EP-04 | Unset base | T0 | internal set, external `""`; both `""` | `External == ""`, `ExternalCard == ""`; both empty (UC-18 1b) | AgentEndpoints; UC-18; AC-INVOKE-23 (cause) |
| IT-EP-05 | Webhook URL | T0 | `webhookExternalURL` unset (derived `<scheme://host of externalBaseUrl>/webhooks`) and explicit | `<base>/<connection>/<webhookId>` in both cases | WebhookURL; FR-097 |
| IT-EP-06 | AgentPathPrefix | T0 | bases `…/agent`, `…/adc/agent` | `/agent`, `/adc/agent` (used by C7 for inbound route matches and by the routing table) | AgentPathPrefix; 06 §6.2 |
| IT-EP-07 | Property | T0 | `rapid` over valid names and bases | result parses as URL; path ends with `/<worker>-<model>`; pure (same input → same output) | AgentEndpoints |
| IT-EP-08 | API and controller parity | T1 | compute endpoints for the baseline Workers through C2 (E37 handler) and C6 (status builder) | identical strings (shared library; golden `test/fixtures/endpoints/baseline.json`) | 04 §1.3 item 6; FR-078 |

---

## 3. Component integration suites

### 3.1 Console API ↔ PolicyEngine (and the mutation pipeline)

#### 3.1.1 Permission matrix, table-driven — IT-PM

**Harness (T1):** real `adc-console` HTTP handler (C2 + C3 + C4 + C5 + C12 + C13 + C14 + C18) with
`mock-oidc` sessions for `alice`/`bob`, `git-http` remote seeded with
`test/fixtures/console/baseline/` (the 08 §4 fixture set as ConfigMap envelopes), fake
CredentialStore that passes the IT-SW contract suite, `memstore` StorageBackend/StatusStore and
`fake-argo` (*Revised 2026-12-10:* replaces the fake ClusterReader and fake RuntimeClient).

**Generator:** `test/fixtures/policy/matrix.yaml` is a machine-readable copy of spec §5
(*Revised 2026-12-10:* 47 rows — the Worker "invoke" row is withdrawn; rows "view endpoint URLs"
and "set harness override" are added). The generator expands every row × {admin, user} ×
{flag unset, flag set} (skipping "—" cells) into an HTTP scenario using the action → request
mapping below; additional dimensions are added where FR-019 needs them (container editable vs
not). Expected outcome: `Y` → 2xx and exactly one commit (none for reads); `N` → 403 with the
reason code of the governing flag (`adminOnlyKind` for admin-only kinds, `flagsAdminOnly` for
"change flags", `credentialValue` for value reveal, `harnessOverrideAdminOnly` for the harness
override), **no commit**, one audit `deny` event, and
`adc_authz_denials_total{kind,action,reason}` +1. A coverage assertion fails the suite if any
active matrix row produces no scenario (NFR-007; AC-PERM-29/AC-NFR-13 rely on this at system
level).

| Matrix action | Request used | Fixture objects (flag variant) |
|---|---|---|
| create | E4 `POST /api/v1/{kind}` with kind-default flags | new `it-<kind>-<n>` |
| read | E3 list + E5 get | every baseline object |
| update | E6 `PUT` changing `description` | `<kind>-open` (flag unset) / `<kind>-locked` (adminEdit) |
| delete | E8 on an object contained nowhere | `<kind>-open-unref` / `<kind>-locked-unref` |
| connect (add as contained) | E6 on an editable container (Worker; Model/Connection/GitRepository for Credential) adding the target | `stub-open`/`stub-locked`, `p-base`/`p-restricted`, `echo-userconn`/`echo-b-ro`, `gh-test-open`/`gh-test-restricted`, `dev-managed`/`restricted-token` |
| change contained lists (*Revised 2026-12-10*) | E6 on the **container** adding, removing, re-ordering or changing attributes of a contained entry; flag = container's adminRelate | Worker `at-beta` / `at-rel-src`; Model `stub-open` / `stub-open-rel`; Connection `echo-userconn` / `echo-userconn-rel`; GitRepository `gh-test-open` / `gh-test-rel` |
| invoke | — | **Withdrawn (2026-12-10: console does not invoke, `00` §13.6)** — no scenario generated; IT-PM-04 asserts `allowedActions` has no `invoke` |
| view endpoint URLs (new) | E37 `GET /api/v1/workers/{name}/endpoints` | `at-beta` / `at-locked` (always `Y` for both roles) |
| set harness override (new) | E4/E6 Worker with `harnessProfile ≠ runtime.harness.default` | `at-beta` (user → 403 `harnessOverrideAdminOnly`, admin → 2xx) |
| change flags | E11 and E6 with changed `flags` | any |
| view secret value | E16 | `dev-managed` / `echo-a-token` (managed and existing variants) |
| update / rotate value | E13, E15 | `dev-managed` / `echo-a-token` (managed and existing variants) |

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-PM-01 | Full matrix through the API (*Revised 2026-12-10*) | T1 | generator above (≈ 240 scenarios, parallel subtests) | every cell as in spec §5 (47 rows); contained object's adminRelate never consulted; coverage assertion passes | PolicyEngine.AuthorizeChange/AuthorizeAction; FR-010…FR-023; NFR-007; spec §5 |
| IT-PM-02 | Composite checks (FR-019) (*Revised 2026-12-10*) | T1 | user edits Worker that is adminEdit (adds open Model); user edits `at-rel-src` (adminRelate) adding `stub-locked` and removing `p-base`; user binds `dev-managed` into an adminEdit Connection | 403 `adminEdit`; 403 with `adminConnect` (Model/stub-locked) and `adminRelate` (Worker/at-rel-src) ×2; 403 `adminEdit` | FR-019; AC-PERM-19 |
| IT-PM-03 | All violations returned (*Revised 2026-12-10*) | T1 | crafted request of 04 §5.8 | 403 with 4 `violations` (reason, resource, association, `flagOn`) sorted as IT-PE-03; problem `traceId` present | FR-023; 04 §4.3.3 |
| IT-PM-04 | `allowedActions` matches outcomes (*Revised 2026-12-10*) | T1 | for every matrix scenario, GET the resource as the same principal before acting | `allowedActions.update/delete/changeFlags/changeContainedLists/setHarnessOverride/revealValue/writeValue` and `protectedAssociations` predict the API outcome exactly; no `invoke` field; `denialHints` name the same reasons | AllowedActions; FR-005, UI-3…UI-6 |
| IT-PM-05 | Flag change effective immediately | T1 | `alice` E11 sets `adminConnect` on `stub-open`; `bob` immediately adds it to a Worker (same replica, no `X-ADC-Min-Commit`) | 403 `adminConnect`; E11 response `affectedWorkers` = count of current containers; existing containment unchanged | E11; FR-015, UC-11 |
| IT-PM-06 | Race: flag set between load and save (*Revised 2026-12-10*) | T1 | `bob` loads Worker form (GET); `alice` sets (a) `adminConnect` on `stub-open`, (b) `adminRelate` on the Worker; `bob` saves adding `stub-open` with the old ETag | (a) 403 `adminConnect`; (b) 403 `adminRelate` (re-evaluated in the commit transaction); no commit | UC-7 7a/7b; §6.2; AC-PERM-13 |
| IT-PM-07 | adminConnect on Worker has no effect | T1 | set adminConnect on a Worker; user edits it | allowed | FR-015, Q-3 |
| IT-PM-08 | Precedence of 401/CSRF/403/422 | T1 | unauthenticated; cookie without CSRF; user with invalid body attaching a locked Model | 401; 403 `csrf`; validation and authorisation both evaluated: response 422 if invalid regardless of authz (no information about flags leaked to invalid requests) — order fixed in OpenAPI and asserted | 04 C2 pipeline steps 1–6 |
| IT-PM-09 | Credential value endpoints (*Revised 2026-12-10*) | T1 | E12–E17 × {alice, bob} × {`dev-managed` (managed), `echo-a-token` (managed, adminEdit), `anthropic-inference` (existing), `pinned-token` (existing, `remoteRef.version` pinned)} | per spec §5 rows for both source types (existing entries are readable and writable, `00` §13.8); pinned writes → 409 `valueReadOnly`; E17 on existing by `bob` with adminEdit set → 403 `adminEdit` | FR-016, FR-042, FR-044; AC-CRED-16/17 (cause) |
| IT-PM-10 | Harness override through the API (new) | T1 | `bob` creates Worker with default profile, then with `harnessProfile: claude`; `alice` sets `claude` on `at-beta`; `bob` edits `at-beta` description (profile unchanged) and then sets it back to `default` | 201; 403 `harnessOverrideAdminOnly`; 200; 200; 403 `harnessOverrideAdminOnly` | FR-077; DM-INV-27; AC-WORKER-16 (cause) |
| IT-PM-11 | Endpoint URLs visible to everyone (new) | T1 | E37 as `bob` and `alice` on `at-locked` (adminEdit), `at-rel-src` and a Worker with zero Models | 200 for both roles; same body; zero-Model Worker → empty `runtimeAgents` with `NoModels` | E37; FR-078; spec §5 "view endpoint URLs" |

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
| IT-API-15 | Connection with generated webhook secret (*Revised 2026-12-10*) | T1 | `POST /connections` with `generateWebhookSecret` | one commit with two files (Connection, Credential `<connection>-webhook` type `webhook-shared-secret`, adminEdit); response contains webhook URL(s) computed by C18 (`<webhookExternalURL>/<connection>/<webhookId>`) and the one-time value; a later GET never contains the value | §5.2; FR-043, FR-097 |
| IT-API-16 | Zero Models (*Revised 2026-12-10*) | T1 | create Worker with `modelRefs: []` | 201 with `status.warnings: ["NoModels"]`; no confirmation flag required; E37 returns no endpoints | FR-073; E4, E37 |
| IT-API-17 | Validation rules on save (*Revised 2026-12-10*) | T1 | Runtime Agent name collision (`a-b`+`c` vs `a`+`b-c`); Worker name 41 chars; FR-093 overlapping rules with different Credentials on one Worker; second Worker on a Helm-default webhook Connection; Connection and GitRepository with the same name; distinct Prompt refs over `MaxDistinctPromptRefs(profile)`; rendered prompt > 256 KiB; harness profile not in `runtime.harness.profiles`; harness change without confirmation; `reasoning.effort` outside the enum | 422 with the matching `fieldErrors` code each | FR-030, FR-054, FR-072, FR-093, FR-096, DM-INV-04/21/27 |
| IT-API-18 | Error hygiene | T1 | runtime error message with canary; Kubernetes error with Secret data in message | problem `detail` truncated, scrubbed, no canary | NFR-001; 04 §4.3.3 |
| IT-API-19 | Audit for every mutation | T1 | each successful mutation verb | one audit event with `commit_sha` = `X-ADC-Commit` | FR-160, FR-161 |
| IT-API-20 | Write value of an existing entry (new) | T1 | `bob` E13 on `anthropic-inference` (existing, adminEdit unset) with `If-Match: "v0"`; then E15 rotate | 200; fake CredentialStore received `Put` with source `existing`; value ETag `"v1"`; manifest `valueVersion` bumped by one commit | E13, E15; `00` §13.8; FR-044; AC-CRED-17 (cause) |
| IT-API-21 | Reveal through the CredentialStore (new) | T1 | E16 on `existing` and `managed`; CredentialStore reveal times out | 200 with value; 503 `secretStoreUnavailable` (no partial value, audit outcome `failed`) | E16; FR-046 |
| IT-API-22 | E37 endpoint URLs (new) | T1 | Helm internal + external bases set; external base unset; Worker `review` with Models `haiku-low`, `haiku-high`; status ConfigMap marks one inbound route not accepted | one entry per Runtime Agent: `runtimeAgent`, `model`, `internal`, `external`, `agentCard`, `state`, `routeAccepted`; URLs equal C18 output (IT-EP-08); unset external → `external: null` (UI-18 "not exposed"); `ETag` = Worker version | E37; FR-078, FR-087; AC-INVOKE-13/14 (cause) |
| IT-API-23 | E38 runtime profiles read-only (new) | T1 | GET as `bob` and `alice`; `PUT`/`POST`/`DELETE` on the same path | 200 with `default`, profile list and per-profile `TemplateSummary` (MCP tools, Skills, plugins, data-source count) from `RuntimeAdapter.DefaultTemplates`; write verbs 405 | E38; FR-079; AC-WORKER-17 (cause) |
| IT-API-24 | Withdrawn routes absent (new) | T1 | requests to E20–E24, E31, E32 paths (`/api/v1/workers/{w}/invocations…`, `/webhooks/{c}/{id}`, `/internal/a2a/push/{t}`) on the console listener; fetch `/api/openapi.json` | 404 for every path (no 405, no redirect); none of these paths or the `Invocation*` schemas appear in OpenAPI; no invocation, A2A or receiver package linked into the console binary (`go list -deps` check) | `00` §13.6; ADR-006; AC-INVOKE-12 (cause) |
| IT-API-25 | E2 config (new) | T1 | GET `/api/v1/config` with Helm endpoint bases, reasoning flag, harness default, Grafana links | body has `endpoints.{internalBaseUrl, externalBaseUrl, webhookBaseUrl}`, `reasoningEnabled`, `harness.default`, trace link templates; no secret, no runtime kind name | E2; FR-078, FR-054 |
| IT-API-26 | Overwrite guard for existing entries (new) | T1 | E4 Credential `source: existing` with a value and without `overwriteExisting`; with `overwriteExisting: true`; E13 with `overwriteExisting` absent (update path) | create without flag → 409 `existingEntryOverwriteRequired` (04 §4.3.5), **no** commit and **no** `CredentialStore.Put`; with flag → `Put` + commit; E13 needs no flag (explicit value update) | E4, E13; D-Q-24; I-33 |
| IT-API-27 | Pinned version read-only (new) | T1 | E13/E15 on `pinned-token`; E16 | 409 `valueReadOnly`; reveal allowed | DM-INV-32 |
| IT-API-28 | Existing entries cannot be generated (new) | T1 | E14 generate on `anthropic-inference` (existing); on managed `webhook-shared-secret` | 422 (DM-INV-29); 200 with one-time value | E14; FR-043 |
| IT-API-29 | Credential source change (new) | T1 | E6 changes `source.type` `managed` → `existing` and back; changes `remoteRef.key` of an existing entry | allowed for admin only where `adminEdit` set (normal update rule); after `managed → existing` no deletion of the former managed provider entry until the Credential is deleted (CredentialStore not called on update); `remoteRef` change bumps nothing in the store | E6; 05 §3.1; DM-INV-24 |

### 3.2 API ↔ GitOpsWriter ↔ git server — IT-GIT

Harness: T1 (`git-http`) for content assertions; T3 (Gitea + ArgoCD) where marked.

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-GIT-01 | One commit per change, path layout (*Revised 2026-12-10*) | T1 | create one object of each kind through the API | 6 commits; each touches exactly `console/<kind-plural>/<name>.yaml`; each file is a ConfigMap envelope (IT-CODEC-01 golden shape: `metadata` name `<kind>.<name>`, labels, annotations, single `data.spec.yaml`) | FR-131; 05 §2.0, §8.1; AC-GITOPS-10 (cause) |
| IT-GIT-02 | Worker fan-out is one file (*Revised 2026-12-10*) | T1 | create Worker with 3 Models | one commit, one file; tree scan: every file under `console/` is `kind: ConfigMap` with label `console.adc.dev/managed: "true"`; no runtime kind and no `console.adc.dev/*` CRD kind anywhere | FR-071, FR-131; ADR-001; AC-NEUT-01 (component cause) |
| IT-GIT-03 | Multi-object mutation | T1 | Connection + generated webhook Credential | one commit with 2 files; subject lists both refs (05 §8.3) | 05 §8.3 |
| IT-GIT-04 | Rotation commit (*Revised 2026-12-10*) | T1 | E15 rotate (managed and existing) | one commit (verb `rotate`, trailer `Console-Action: rotate`; E13/E14 → verb and trailer `write-value`; 05 §8.3, I-43); diff limited to `valueVersion` inside `spec.yaml` and `value-written-at|by` annotations + change-id | UC-14 step 2; E13–E16 |
| IT-GIT-05 | Flag commit | T1 | E11 | verb `set-flags`; body `flags: adminConnect false -> true`; `Console-Action: set-flags` (05 §8.3) | UC-11 step 3 |
| IT-GIT-06 | User identity trailer | T1 | same change by `bob` and `alice` | subject `… by sub-bob`; trailers `Console-Actor`, `Console-Role`, `Console-Change-Id` (= manifest annotation), `Console-Trace-Id` (= response `X-Trace-Id`); author/committer bot | FR-004, FR-131; NFR-050 |
| IT-GIT-07 | No secret material — full-history scan | T1 + T3 | run all IT-API, IT-PM, IT-ESO flows with canaries | canary scan of every blob in every commit and every commit message (raw, base64, base64url, hex, URL-encoded): zero matches | FR-041, FR-132; NFR-001 |
| IT-GIT-08 | Secret scan blocks commit | T1 | test-only hook places the just-generated webhook secret into the Connection `description` | 500 `secretLeakBlocked`; no commit; compensation deletes the generated value; alert metric +1 | FR-132; 04 §8.5 `ADCSecretScanBlocked` |
| IT-GIT-09 | Out-of-band commit, other object | T1 | foreign commit to `console/prompts/x.yaml`; API updates `console/workers/w.yaml` with fresh ETag | success after non-ff retry; history linear; foreign change preserved | §6.2; AC-GITOPS-06 (component cause) |
| IT-GIT-10 | Out-of-band commit, same object | T1 | foreign commit to `console/workers/w.yaml`; API update with old ETag | 409 `conflict`; foreign change preserved | FR-034 |
| IT-GIT-11 | Bootstrap empty repository | T1 | empty `gitops.path` | one commit `init console repository by <subject>` with `README.md` and `.gitkeep` per kind directory; second start makes no commit | UC-1 step 3; 05 §8.2 |
| IT-GIT-12 | Push hook | T1 | `POST /hooks/gitops` valid HMAC; invalid HMAC | 204 + immediate fetch (snapshot advanced); 401 and no fetch | E33; FR-135 |
| IT-GIT-13 | Shallow clone ancestry | T1 | 60 commits after the object's last change; ArgoCD revision is a descendant beyond depth 50 | lifecycle computation deepens/fetches as needed or treats revision as descendant via ArgoCD per-resource status; never reports `Committed` for an already-synced object | §6.1 rule 3; 04 C4 owned data |
| IT-GIT-14 | ArgoCD round trip (*Revised 2026-12-10*) | T3 | create Worker; observe ArgoCD | Application sync revision = commit; ConfigMap `adc-objects/worker.<w>` with matching change-id; status ConfigMap `adc-status/worker.<w>` with `observedChangeId` = change-id; status `Committed → Syncing → Synced` within `Tc_sync` (refresh annotation used) | FR-133, FR-134; ASM-02/03 |
| IT-GIT-15 | Branch protection compatibility | T3 | Gitea protects branch: only bot pushes, force-push disabled | console mutations succeed; console never force-pushes (server log) | D-Q-04; 05 L2 |
| IT-GIT-16 | No status or derived data in git (new) | T1 + T3 | after the full IT-API/IT-GIT/T3 run: scan every blob | no `status.yaml` key, no `status:` stanza, no runtime-agent endpoints, no gateway tokens or key names, no `object-uid`; only console envelopes and the bootstrap README/`.gitkeep` | DM-INV-31; 05 §2.4; FR-131; AC-GITOPS-12 (cause) |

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
| IT-ESO-01 | Console-managed value reaches consumers (*Revised 2026-12-10*) | T3 | create `stub-inference` (managed, value canary) and Model `stub-a` containing it; a Worker using `stub-a` | provider entry written (PushSecret `Ready`); ExternalSecret `adc-cred-stub-inference` in **`adc-egress`** `Ready=True` (never in `adc-runtime`); materialised Secret value hash equals canary hash (compared via hash only); Credential status (status ConfigMap) `materializations[]` ready; condition `SecretResolved=True` | ApplyCredential; ADR-005; FR-041 |
| IT-ESO-02 | PushSecret to the external store (*Revised 2026-12-10*) | T3 | `secrets.pushToRemote=true`; Put on a managed Credential | PushSecret `Ready`; `ext-fake` entry at `remoteRef.key` contains the value; `ValueMeta.StoreSynced=true` | Put; ADR-005 |
| IT-ESO-03 | Existing entry read, written and refreshed (*Revised 2026-12-10*) | T3 | `anthropic-inference`-like Credential `source.type: existing` on `ext-fake`; E16 reveal; E13 write; E17 refresh | reveal returns the seeded value and leaves no `adc-reveal-*` objects; write updates only the named property in `ext-fake` (other properties of the entry unchanged, IT-ESO-13); consumers updated within `Tc_rotate`; E17 bumps `force-sync` and the refresh is observed | UC-14; `00` §13.8; E13, E16, E17; SP-24; AC-CRED-17/18 (cause) |
| IT-ESO-04 | Unresolvable reference | T3 | existing Credential with missing `remoteRef.key` | `SecretResolved=False, RemoteKeyNotFound`; lifecycle `Error` with sanitised ESO message; dependants `ReferencesResolved=False, ReferenceNotReady` | UC-2 5b; 06 §8; AC-CRED-05 (component cause) |
| IT-ESO-05 | Rotation propagation | T3 | E15 rotate `echo-a-token` | commit bumps `valueVersion`; after sync every ExternalSecret of it has `force-sync: "<n>"`; materialised Secrets in `adc-egress` updated within `Tc_rotate`; status `observedValueVersion = n` | RefreshCredential; UC-14; ASM-05 |
| IT-ESO-06 | Webhook overlap window (*Revised 2026-12-10*) | T3 | rotate webhook secret with `overlapSeconds: 60` | `adc-system` Secret `adc-cred-<secret>` (label `console.adc.dev/type=webhook-shared-secret`) has `value` and `previous`; proxy accepts both (IT-PROXY-10); `previous` removed after expiry + refresh | Q-13; 06 §3.1 |
| IT-ESO-07 | basic encoding via ESO template | T3 | GitRepository with token Credential (`basicUsername: x-access-token`) and a basic-auth Credential | materialised keys `basic.x-access-token` = b64(`x-access-token:value`) and `basic` = b64(`user:password`) | 06 §3.1; DM-INV-14 |
| IT-ESO-08 | Delete Credential (*Revised 2026-12-10*) | T3 | delete unreferenced `managed` Credential | after sync: push Secret, PushSecret, consumer ExternalSecrets/Secrets gone; provider entry deleted (ASM-04) | FR-045; DM-INV-24 |
| IT-ESO-09 | Orphan sweep (*Revised 2026-12-10*) | T2 | push Secret/PushSecret `adc-push-<cred>` without Credential older than grace (fake clock, grace 10 min); younger orphan | old deleted; younger kept; for an orphaned `existing` PushSecret the provider entry is not deleted | §6.3; DM-INV-24 |
| IT-ESO-10 | Least privilege (*Revised 2026-12-10*) | T2 | SubjectAccessReview for `adc-console`, `adc-controller`, `adc-inbound-proxy` SAs against Helm-rendered RBAC | `adc-console`: Secrets, PushSecrets and `adc-reveal-*` ExternalSecrets only in `adc-secrets`, ConfigMaps read in `adc-objects`/`adc-status`; proxy: get/list/watch only label-selected Secrets (`webhook-shared-secret`, identity signing key) and ConfigMap `adc-inbound-routes` in `adc-system`; controller: as 04 §7.5 (incl. gateway-token/key entries and adapter-labelled ExternalSecrets in `adc-system`) | NFR-006; §7.5 |
| IT-ESO-11 | Existing entries are never deleted (new) | T3 | delete `existing` Credential (unreferenced); delete a Connection whose existing webhook secret is no longer used | console objects (PushSecret, reveal leftovers, consumer ExternalSecrets) removed; `ext-fake` entry still present with unchanged value | DM-INV-24; V-23; AC-CRED-19 (cause) |
| IT-ESO-12 | Reveal end to end (new) | T3 | E16 on managed and existing Credentials; 10 parallel reveals | values equal seeded canaries (hash compare); exactly one reveal ExternalSecret at a time per Credential; none left after 6 min; reveal p95 < 5 s | E16; FR-046; SP-24 |
| IT-ESO-13 | Partial write preserves other properties (new) | T3 | `ext-fake` entry with properties `api_key`, `org`; Credential maps only `value → api_key`; E13 | `api_key` changed; `org` unchanged | 05 §3.1 `remoteRef.properties`; V-23 |
| IT-ESO-14 | Per-Model gateway key materialisation (new) | T3 | first Worker using `stub-a` | system entry `<prefix>gateway-keys/models/stub-a` exists; ExternalSecrets `adc-llmkey-stub-a` in `adc-runtime` and `adc-egress` `Ready`; ModelConfig `apiKeySecret` points to it; the provider key (`stub-inference`) is **not** present in `adc-runtime` (Secret scan) | 04 §7.4; 06 §3.2; FR-053 |

### 3.4 Runtime Adapter ↔ kagent / agentgateway / ESO CRDs (golden) — IT-RAG

**Conventions.** Input: console manifests (ConfigMap envelopes) in
`test/fixtures/golden/<case>/input/*.yaml` plus Helm values
`test/fixtures/helm/values-golden.yaml` (variants `values-golden-reasoning-off.yaml`,
`values-golden-claude.yaml`). The test runs C6 + C7 against T2 envtest and dumps every object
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
| IT-RAG-01 | Model basic (*Revised 2026-12-10*) | T2 | G-MODEL-BASIC | `ModelConfig adc-model-stub-a` (provider Anthropic, `model`, `anthropic.baseUrl: <llmBaseUrl>/m/stub-a`, `anthropic.maxTokens`, `apiKeySecret: adc-llmkey-stub-a`, key `key`, `stream: true`); ExternalSecret `adc-llmkey-stub-a` in `adc-runtime`; LLM route objects per IT-RAG-30; **no** provider-key ExternalSecret in `adc-runtime` | ApplyModel; 06 §3.2 |
| IT-RAG-02 | Reasoning with the platform flag off (*Revised 2026-12-10*) | T2 | G-MODEL-REASONING (`reasoning.effort: high`) with `runtime.kagent.reasoning.enabled=false` | no `thinking` override and no `output_config` transformation in the LLM route policy; Model condition `SettingsApplied=False`, reason `ReasoningDisabledByPlatform`, `unappliedSettings` lists `spec.reasoning`; lifecycle `Degraded` (IT-OS-16) | FR-054; ADR-008; AC-MODEL-11 (cause) |
| IT-RAG-03 | Claude-family harness variant (*Revised 2026-12-10*) | T2 | G-MODEL-CLAUDE-HARNESS (Worker profile `claude`) | extra `adc-model-<m>-claude` with only provider/model/apiKeySecret (`adc-llmkey-<m>`)/baseUrl (`…/m/<m>`); `unappliedSettings` lists `maxTokens`; reasoning still applied by the LLM route (gateway-side) | 06 §3.2; GAP-02 |
| IT-RAG-04 | Prompt library ConfigMap | T2 | G-PROMPT (text incl. `p-template-literal`) | `adc-prompt-<p>` labelled `kagent.dev/prompt-library: "true"`, text verbatim (trailing newlines trimmed); generated only when referenced by a Worker with ≥ 1 Runtime Agent | 06 §3.3; ADR-007 |
| IT-RAG-05 | Chain mapping and default template merge (*Revised 2026-12-10*) | T2 | G-WORKER-CHAIN: `[p-base, inline "INLINE-1", p-style, p-base]`; default template of the profile contributes 1 data source | merged AgentTemplate `dataSources` = default-template data sources first, then distinct Prompts in first-use order, then `adc-worker-<w>`; `systemPrompt` = include lines only (regex check), blank-line separated, `p-base` included twice; inline text only in `adc-worker-<w>` key `inline-2` | 06 §3.6.1, §5.1; FR-062/063 |
| IT-RAG-06 | Fan-out two Models (*Revised 2026-12-10*) | T2 | G-WORKER-FANOUT | per Runtime Agent: Agent, merged AgentTemplate, EgressPolicy `<a>-egress`, ExternalSecret `<a>-gw-token`, inbound `HTTPRoute <a>-inbound` in `adc-system`; key `<a>` in `adc-gwkeys-<c>` for each attached Connection | FR-071; 06 §1.2, §2.4, §6.2 |
| IT-RAG-07 | No outbound Connections | T2 | G-WORKER-NO-EGRESS | no EgressPolicy and no `egressPolicyRefs` (06 §3.6) | 06 §3.6; GAP-17 |
| IT-RAG-08 | Zero Models (*Revised 2026-12-10*) | T2 | G-WORKER-ZERO-MODELS | no runtime objects and no inbound route; routing-table webhook entries with `runtimeAgent: ""`; Worker status condition `RuntimeAgentsReady=False, NoModels`; phase `Synced` | FR-073; 05 §3.6 |
| IT-RAG-09 | Single-origin Connection | T2 | G-CONN-ECHO-A-ITEMS | `AgentgatewayBackend echo-a-items-main` (static host/port 443, TLS + caBundle); `HTTPRoute echo-a-items-main` (one `matches[]` per method, `PathPrefix /c/echo-a-items/main/items`, `URLRewrite` hostname + `ReplacePrefixMatch`, `RequestHeaderModifier remove X-ADC-Gateway-Token`); access policy `…-access` with `apiKeyAuthentication`; credential policy per rule with `sectionName` | 06 §3.4; FR-090/092/094 |
| IT-RAG-10 | Multi-origin Connection | T2 | G-CONN-OBSERVABILITY (Loki/Tempo/Thanos/Alertmanager) | one Backend/HTTPRoute/access policy per origin; distinct path prefixes | Q-22; 06 §2.3 |
| IT-RAG-11 | Same origin, different Credentials | T2 | G-CONN-SAME-ORIGIN (`echo-a-items`, `echo-a-admin`) | separate routes/policies; each credential policy references its own `adc-cred-*` | inputs §1; FR-093 |
| IT-RAG-12 | GitRepository rw-branch (*Revised 2026-12-10*) | T2 | G-GITREPO-RW | effective rules for `git` origin (info-refs, upload-pack, receive-pack) and `api` origin; git rules `Basic` (`basic.x-access-token`); `adc-worker-<w>` keys `git.<c>.<m>` per Runtime Agent with branch convention `kagent/<w>/<m>/` (documented, **not enforced**, `00` §13.9); no branch-restriction policy objects generated | FR-110…FR-113; 06 §3.5, §5.2 |
| IT-RAG-13 | GitRepository ro-api | T2 | G-GITREPO-RO-API | API rules only; no `git.<c>` key; the `connections` section lists the API endpoints; **no** clone commands (FR-112 updated, 06 §3.5) | FR-112; 08 I-5 |
| IT-RAG-14 | Inbound-only Connection (*Revised 2026-12-10*) | T2 | G-CONN-WEBHOOK | ExternalSecret `adc-cred-<secret>` in `adc-system` (target label `console.adc.dev/type=webhook-shared-secret`) with `value` + `previous`; routing-table `webhooks[]` entry; no agentgateway egress objects | 06 §3.4, §9.3 |
| IT-RAG-15 | Worked example parity (*Revised 2026-12-10*) | T2 | G-WORKED-EXAMPLE (06 §9 inputs) | object set and counts equal 06 §9.4: `adc-runtime` 2 Agents, 3 AgentTemplates (2 merged + 1 Helm default), 2 EgressPolicies, 2 ModelConfigs, 3 ConfigMaps, 4 ExternalSecrets; `adc-egress` 5 Backends, 5 HTTPRoutes, 11 Policies, 7 ExternalSecrets; `adc-system` 2 HTTPRoutes, 1 ExternalSecret, 1 ConfigMap (`adc-inbound-routes`); `adc-status` 12 ConfigMaps; git 12 ConfigMaps | 06 §9 |
| IT-RAG-16 | Status back-mapping table (*Revised 2026-12-10*) | T2 | write fixture statuses `test/fixtures/runtime-status/*.yaml` onto generated objects: Agent `Accepted=False`, `ResolvedRefs=False`, `EgressPoliciesApplied=False` (each kagent reason), `Compatible=False`, `Ready` True/False, revision lag, warnings, `observedGeneration` lag; ModelConfig conditions and `secretHash`; egress, LLM and inbound HTTPRoute parent conditions; ExternalSecret `Ready=False`; PushSecret `Ready=False` | status ConfigMap conditions/reasons and `runtimeAgents[]` (incl. `routeAccepted`, endpoints) exactly per 06 §8; messages sanitised (no Secret data) | 06 §8; FR-075, FR-134 |
| IT-RAG-17 | Aggregation | T2 | 2 agents: both Ready / one Ready / none | Worker `Ready` / `Degraded` (`SomeRuntimeAgentsNotReady`) / `Error` (`NoRuntimeAgentsReady`) | FR-075; 05 §3.6 |
| IT-RAG-18 | GC on delete (*Revised 2026-12-10*) | T2 | delete object ConfigMap `worker.<w>` (finalizer `console.adc.dev/runtime-cleanup`) | all objects with `owner-kind=Worker, owner-name=<w>` in `adc-runtime`/`adc-egress`/`adc-system` deleted (incl. inbound routes), gateway-key entries removed, routing table regenerated, status ConfigMap deleted, then finalizer removed; same for Model (LLM route, `adc-llmkey-*`), Prompt, Connection, Credential owners | FR-076; 06 §1.4 |
| IT-RAG-19 | GC on Model removal (*Revised 2026-12-10*) | T2 | remove one Model from Worker | only that agent's Agent, AgentTemplate, EgressPolicy, token ExternalSecret, inbound HTTPRoute/limits policy and `adc-gwkeys-*` key removed; LLM route kept while another Runtime Agent uses the Model | FR-074; 06 §1.4 step 2 |
| IT-RAG-20 | Orphan sweep | T2 | create labelled object with non-existent owner; controller restart between steps | deleted after grace (10 min, fake clock) | §6.3; 06 §1.4 step 3 |
| IT-RAG-21 | Harness immutability → recreate | T2 | admin changes `harnessProfile` with API confirmation | Agent deleted then recreated with same name, new UID; AgentTemplate re-merged from the new profile's default template and updated in place; other agents untouched | GAP-05; DM-INV-27; ADR-008 |
| IT-RAG-22 | Drift repair (*Revised 2026-12-10*) | T2 | edit generated HTTPRoute path; delete ConfigMap `adc-worker-<w>`; edit `adc-inbound-routes`; add a foreign label | restored by next reconcile (≤ resync); foreign labels on generated objects left alone unless in the adapter's field set | §6.3 |
| IT-RAG-23 | No-op reconcile (*Revised 2026-12-10*) | T2 | reconcile unchanged world 10× | zero writes (runtime objects, routing table, status ConfigMaps); `runtimeSpecHash` unchanged; flag-only console change causes no runtime write | 05 §2.2 point 3, §2.4 |
| IT-RAG-24 | Ownership metadata (*Revised 2026-12-10*) | T2 | all goldens | every generated object has the 06 §1.3 labels/annotations incl. `console.adc.dev/owner-spec-hash`; none has ArgoCD tracking labels | 06 §1.3 |
| IT-RAG-25 | Last-known-good on invalid input (*Revised 2026-12-10*) | T2 | out-of-band Worker change that violates DM-INV-18 (or references a missing Prompt, or an envelope with an unknown `schema-version`) | runtime objects and inbound routes unchanged; `Valid=False` / `ReferencesResolved=False`; no deletes | 05 §9 step 4; 04 C6 failure modes |
| IT-RAG-26 | Prompt change propagation | T2 | edit Prompt text | only `adc-prompt-<p>` ConfigMap changes; whether an Agent revision bump is also written follows SP-18 outcome (golden parameterised) | FR-066; SP-18 |
| IT-RAG-27 | Goldens accepted by real kagent (*Revised 2026-12-10*) | T3 | apply each kagent golden (ModelConfig `baseUrl` → LLM route → `stub-llm`) via the adapter | every Agent `Accepted=True`, `ResolvedRefs=True`, `EgressPoliciesApplied=True`, `Ready=True` within `Tc_ready`; ModelConfig `Accepted`; merged AgentTemplate accepted with default-template MCP/Skills refs | goldens validity; R-05 |
| IT-RAG-28 | Goldens accepted by real agentgateway (*Revised 2026-12-10*) | T3 | apply agentgateway goldens (egress, LLM routes on `adc-egress`, inbound routes on `adc-ingress`) | every HTTPRoute parent `Accepted=True`, `ResolvedRefs=True`; AgentgatewayPolicies (incl. `ai.routes`, `overrides`, `transformations` CEL) `Accepted`; gateway config dump contains the routes | goldens validity; V-16/V-17 |
| IT-RAG-29 | Runtime-neutral console status (*Revised 2026-12-10*) | T2 | all goldens | status ConfigMaps (`status.yaml`) contain no runtime kind names/API groups (string scan for `kagent`, `agentgateway`, `api.kagent.dev`, `ModelConfig`, `HTTPRoute`) except sanitised runtime messages in `message` fields | NFR-010; AC-NEUT-02 (cause) |
| IT-RAG-30 | Per-Model LLM route golden (new) | T2 | G-LLM-{BASIC, EFFORT-LOW, EFFORT-HIGH, EFFORT-NONE, FLAG-OFF} | `AgentgatewayBackend adc-llm-<m>` (`ai.provider.anthropic`, model, host per Model endpoint); `HTTPRoute adc-llm-<m>` (parentRef `adc-egress` sectionName `llm`, `PathPrefix /m/<m>`, method POST, `ReplacePrefixMatch` to provider path, `RequestHeaderModifier remove x-api-key`); `AgentgatewayPolicy adc-llm-<m>` with `apiKeyAuthentication` (header `x-api-key`, Secret `adc-llmkey-<m>`), `backend.auth` from `adc-cred-<cred>`, `ai.routes {"/v1/messages": Messages}`; flag on + effort ∈ low/medium/high: `overrides.thinking: {type: adaptive}` and `transformations` setting `output_config` to `(has(llmRequest.output_config) ? llmRequest.output_config : {}).merge({"effort": "<effort>"})`; effort `none` or flag off: neither | 06 §3.2; FR-053, FR-054; ADR-008; AC-MODEL-10 (cause) |
| IT-RAG-31 | LLM endpoint override (new) | T2 | Model with `endpoint` (custom base URL, test CA) | Backend host/port/TLS from `endpoint`; path rewrite keeps the endpoint path prefix; HTTPRoute unchanged otherwise | 06 §3.2; V-17 |
| IT-RAG-32 | Inbound A2A route golden (new) | T2 | G-INBOUND (`at-alpha` with 2 Models, `agentPathPrefix=/agent`) | per Runtime Agent `HTTPRoute <a>-inbound` in `adc-system`: parentRef `adc-ingress`, match `PathPrefix /agent/<a>`, filter `URLRewrite ReplacePrefixMatch /agents/adc-runtime/<a>`, backendRef Service `adc-kagent-a2a` (ReferenceGrant present); `AgentgatewayPolicy <a>-inbound-limits` per V-22 (concurrency) | 06 §6.2; FR-087; GAP-30; AC-INVOKE-15 (cause) |
| IT-RAG-33 | Routing table golden (new) | T2 | G-INBOUND + G-CONN-WEBHOOK | ConfigMap `adc-system/adc-inbound-routes` key `routes.yaml` equals golden (shared with IT-RT-01): `schemaVersion: v1`, `generation`, `agents[]` (`pathPrefix`, `runtimeAgent`, `worker`, `model`), `webhooks[]` (`connection`, `webhookId`, `runtimeAgent`, `secretName`, verification config, `payload`) | 04 §4.2.14; 06 §6; FR-100 |
| IT-RAG-34 | Default template merge golden (new) | T2 | G-TEMPLATE-MERGE: Helm default template with `modelConfig`, `description`, `systemPrompt`, `dataSources`, MCP `tools`, `skills`, plugins, `outputSchema`, an unknown field | merged template: console-owned `modelConfig`, `description`, `systemPrompt` (default's values ignored, warning `DefaultTemplateFieldIgnored` per field in status); `dataSources` = default first then console; `tools`, `skills`, plugins, `outputSchema`, unknown field copied verbatim | 06 §3.6.1; FR-079; AC-WORKER-17 (cause) |
| IT-RAG-35 | Default template change propagates (new) | T2 | admin edits the Helm default template (add one MCP tool) | every Worker with that profile re-merged within one reconcile; Agents not recreated; no other profile's Workers touched | 06 §3.6.1; IT-RA-14; AC-WORKER-19 (cause) |
| IT-RAG-36 | Missing default template (new) | T2 | profile `codex` configured without template | Workers with that profile: `Valid=False, UnknownHarnessProfile`; last-known-good runtime objects kept | 06 §3.6.1; FR-077 |
| IT-RAG-37 | Per-Model gateway key lifecycle (new) | T2 | add `stub-b` to a second Worker; remove all uses | ExternalSecrets `adc-llmkey-stub-b` (`adc-runtime`, `adc-egress`) and route created on first use and removed with the last use; key entry written once (IT-RA-21) | 04 §7.4; 06 §3.2 |
| IT-RAG-38 | Harness image / profile override render (new) | T2 | admin Worker with `harnessProfile: claude` | Agent `harnessRef` = Helm harness of `claude`; merged template from `claude` default template; `MaxDistinctPromptRefs` uses that template's D | FR-077; DM-INV-21/27 |

### 3.5 Console controller core (C6) — IT-CTRL

Harness: T2 envtest with `configmap` backend, `adc-objects`/`adc-status`, Helm-rendered VAP; T3
where marked.

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-CTRL-01 | Re-enqueue on dependency change | T2 | change Prompt, Model, Connection, GitRepository, Credential used by Workers W1, W2 | both Workers reconciled (field-index lookups), unrelated Workers not | FR-052, FR-066, FR-101 |
| IT-CTRL-02 | In-use finalizer (*Revised 2026-12-10*) | T2 | break-glass user deletes ConfigMap `prompt.p-base` (contained by a Worker) | ConfigMap stays with `deletionTimestamp`; finalizer `console.adc.dev/in-use` kept until the container is removed; lifecycle `Deleting` → `Error/InUse` after 5 min | FR-031; DM-INV-22 |
| IT-CTRL-03 | Out-of-band missing reference | T2 | Worker ConfigMap containing an absent Prompt applied (sync order) | `ReferencesResolved=False, ReferenceNotFound`; becomes `True` when the Prompt appears, no restart | 05 §2.5; DM-INV-06 |
| IT-CTRL-04 | Status fields (*Revised 2026-12-10*) | T2 | any reconcile | status ConfigMap `status.yaml`: `observedChangeId`, `observedSpecHash` (= sha256 of `spec.yaml`), `runtimeSpecHash`, conditions `Synced/Valid/ReferencesResolved/RuntimeReconciled/Ready`, Worker `renderedPromptHash` == SHA-256 of E19 output, `runtimeAgents[].endpoints`; annotation `object-uid` | 05 §2.4; FR-065 |
| IT-CTRL-05 | Writer limits (*Revised 2026-12-10*) | T2 | controller attempts a `data` write on an object ConfigMap (fault-injected code path); finalizer add/remove | data write denied by VAP `adc-console-objects`; finalizer changes allowed | 05 §2.5 |
| IT-CTRL-06 | Non-retriable vs retriable | T2 | adapter returns `*UnsupportedError`; then `*UnavailableError` | `Ready=False, reason=<code>` without requeue storm (≤ 1 retry/5 min); retriable → exponential back-off | 04 C6 failure modes |
| IT-CTRL-07 | Collision re-check (*Revised 2026-12-10*) | T2 | out-of-band commit creating a Runtime Agent name collision (optional webhook disabled, the default) | `Valid=False, RuntimeAgentNameCollision` on the later object; adapter does not generate the colliding agent or its inbound route | DM-INV-05 |
| IT-CTRL-08 | Invalid envelope applied out of band (new) | T2 | ArgoCD SA applies (a) ConfigMap with unsupported `schema-version`; (b) `spec.yaml` with unknown field (VAP passes, webhook disabled) | status ConfigMap with `Valid=False`, reason `UnsupportedSchemaVersion` / `InvalidSpec`; no runtime writes; other objects unaffected | 04 §6.1; DM-INV-30; AC-GITOPS-13 (cause) |
| IT-CTRL-09 | Object replaced (UID change) (new) | T2 | delete and recreate `worker.w` with the same spec | status ConfigMap rewritten for the new UID; lifecycle never shows the old object's `Ready` for the new UID | 05 §2.4; IT-SS-02 |
| IT-CTRL-10 | Status drift repair (new) | T2 | break-glass edits `adc-status/worker.w`; deletes it | rewritten by next reconcile (≤ resync); a status ConfigMap edited by a non-controller identity is denied by RBAC in the default chart | 05 §2.4; IT-SS-07 |
| IT-CTRL-11 | ApplyInbound triggers (new) | T2 | create Worker selecting `hook-main`; add a Model; rotate the webhook Credential; delete Connection | routing table regenerated once per change (debounced, ≤ 2 s); `WebhookReady` per Connection follows the proxy-reported hash (IT-RA-18) | 04 §6.3; FR-100 |
| IT-CTRL-12 | Periodic sweeps (new) | T2 | orphan status ConfigMaps, reveal leftovers, `adc-push-*` without Credential, inbound routes without owner | each removed after its grace (fake clock); live counterparts untouched; metric `adc_controller_sweep_deleted_total{kind}` | 04 §6.3 |
| IT-CTRL-13 | Endpoints in status (new) | T2 | Worker with 2 Models; inbound route of one not `Accepted` | `runtimeAgents[]` carry `endpoints.internal/external` from C18 and `routeAccepted` true/false; aggregated Worker `Degraded` | FR-075, FR-078 |

#### 3.5.1 Storage-backend swap — IT-SWAP (new 2026-12-10)

Proves `00` §13.11 / ADR-001 modularity. The test-only backend `crdfake` (package
`test/storage/crdfake`, never shipped) stores each console object as a custom resource
`<Kind>.test.adc.dev/v1` with `spec` = the logical spec, status in a `status` subresource, and its
own `ObjectCodec` (manifest = CR). It is registered under the name `crd` in the test build only.

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-SWAP-01 | Shared contract suites pass on `crdfake` | T2 (variant `crdfake`) | run IT-CODEC-03/04/06/07/08/09/11, IT-SB-01/02/03/04/07, IT-SS-01…06 (representation rows replaced by `crdfake` goldens) | all pass; Capabilities `NativeStatus=true`, `PerKindRBAC=true`, `ServerSideSchemaValidation=true` | 05 §10.1; FR-137 |
| IT-SWAP-02 | Same logical object model | T1 | decode the baseline fixture set through both codecs (configmap envelopes vs `crdfake` CRs generated from the same logical objects) | logical objects deep-equal; `Path(kind,name)` identical; PolicyEngine decisions over both snapshots identical (IT-PE property suite run on both) | 04 §1.3 item 4; 05 §10.3 |
| IT-SWAP-03 | Console unchanged | T1 | run IT-PM-01, IT-API-01…29 and IT-OS-01…22 with `storage.backend=crd` (test build) | identical HTTP results; files written to git are `crdfake` manifests at the same paths; no code outside `pkg/storage/*` was swapped (build graph check) | FR-137; ADR-001; AC-NEUT-06 (cause) |
| IT-SWAP-04 | Controller and runtime goldens unchanged | T2 | run IT-RAG-01…38 inputs through the `crdfake` backend | runtime goldens byte-identical (status goldens compared logically: `crdfake` writes the status subresource instead of `adc-status`) | 05 §10.3; ADR-001 |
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
| IT-ADM-06 | Intra-object invariants (*Revised 2026-12-10*) | T2 | Credential `type` change; `webhook-shared-secret` with `source.type: existing` and generation; chain item with both/neither; duplicate `modelRefs`; `inbound.targetModel` not in `modelRefs`; Connection without egress and inbound; Prefix path ending in `/`; binding `encoding: basic` with `in: query`; description 1 025 chars; Prompt text 64 KiB + 1 | **webhook enabled:** rejected each with the schema/CEL message of 05; **webhook disabled (default):** accepted at admission, controller `Valid=False, InvalidSpec` (IT-CTRL-08); the API rejects all of them with 422 regardless | DM-INV-14/17/19/20/28/29; UC-4 2b |
| IT-ADM-07 | No inline secret value (*Revised 2026-12-10*) | T2 | Credential envelope whose `spec.yaml` contains `value: CANARY…`; ConfigMap with a second data key holding the canary | VAP rejects the extra key (envelope rule); `spec.yaml` unknown field: webhook variant rejects, default variant accepts but the controller sets `InvalidSpec` and never materialises it — the canary therefore only reaches etcd through an out-of-band commit that the git secret scan (IT-GIT-07) cannot see (documented, T-03) | FR-041; T-03 |
| IT-ADM-08 | Runtime Agent name collision (*Revised 2026-12-10*) | T2 | existing Worker `a-b` with Model `c`; apply Worker `a` with Model `b-c` | webhook variant: denied; default variant: accepted, controller `RuntimeAgentNameCollision` (IT-CTRL-07); Model creation always accepted | FR-072; DM-INV-05 |
| IT-ADM-09 | Helm-default Webhook ID uniqueness at admission | T2 | second Worker selecting a `helm-default` Connection for inbound | accepted at admission; controller sets `Valid=False` (05 §2.5; the optional webhook enforces only schema rules and DM-INV-05); the API rejects the same save with 422 | FR-096; DM-INV-16 |
| IT-ADM-10 | Webhook down / slow (*Revised 2026-12-10*) | T2 | webhook variant: stop webhook server; delay 6 s | apply fails (`failurePolicy: Fail`; timeout 5 s); VAP rules still enforced; default variant unaffected (no webhook registered) | 04 C8 failure modes |
| IT-ADM-11 | References not checked at admission | T2 | ArgoCD SA applies Worker before its Prompt (reverse sync-wave) | accepted; controller reports `ReferencesResolved=False` (IT-CTRL-03) | 05 §2.5 |
| IT-ADM-12 | Envelope rules in the VAP (new) | T2 | ConfigMaps missing `console.adc.dev/managed`, with `binaryData`, two data keys, data key ≠ `spec.yaml`, kind annotation ∉ six kinds, label/annotation kind mismatch | denied each with the envelope message | DM-INV-30; 05 §2.5 |
| IT-ADM-13 | Kind immutability (new) | T2 | ArgoCD SA updates `console.adc.dev/kind` of an existing ConfigMap | denied | DM-INV-30 |
| IT-ADM-14 | Unlabelled ConfigMaps in `adc-objects` (new) | T2 | `mallory` creates an unlabelled ConfigMap `foo` in `adc-objects`; ArgoCD SA does the same | both denied (VAP matches every ConfigMap in the namespace, not only labelled ones) | 05 §2.5; T-07 |
| IT-ADM-15 | `adc-status` and `adc-secrets` protection (new) | T2 | ArgoCD SA, `mallory`, `adc-console` write ConfigMaps in `adc-status`; `adc-console` creates a Secret in `adc-secrets` not named `adc-push-*`/`adc-reveal-*` | all `adc-status` writes denied except `adc-controller`; Secret name restriction per 04 §7.5 / 05 §2.5 guard policies `adc-console-secrets`, `adc-status-writer` (I-44) | 04 §7.5; NFR-006 |
| IT-ADM-16 | ArgoCD and finalizers (new) | T3 | real ArgoCD syncs an object ConfigMap that carries controller finalizers; prune of a deleted object | sync not OutOfSync because of finalizers (ignoreDifferences per V-21); prune waits for finalizer removal; no VAP denial during ArgoCD apply (SSA field ownership) | V-20/V-21; SP-26; AC-GITOPS-11 (cause) |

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
| IT-EGW-17 | Inference path independent of Connections (*Revised 2026-12-10*) | T3 | Worker with zero Connections calls `stub-llm` | inference succeeds via the per-Model LLM route (`/m/<m>` on `adc-egress`); `stub-llm` sees the canary **provider** key (injected by agentgateway `backend.auth`); the agent Pod only holds the per-Model gateway key (`adc-llmkey-<m>`), never the provider key (agent env/files scan) | FR-053; GAP-17 (SP-03) |

#### 3.7.1 Per-Model LLM route with real traffic — IT-LLM (new 2026-12-10)

Harness: T3. `stub-llm` in Anthropic Messages mode (08 §3.3) extended with a **strict thinking
mode** (`#mode:thinking-strict`, I-40): it records each request body and, when
`thinking.type=adaptive` is present, returns `thinking` blocks with a `signature` and rejects
follow-up requests whose assistant turns lack the unmodified thinking blocks (mimicking the
provider's round-trip rule). Direct probes use a `probe` Pod in `adc-runtime` holding the
Model's gateway key (test RBAC only); agent probes run a Runtime Agent backed by the LLM route.
Helm variants: `runtime.kagent.reasoning.enabled` true / false.

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-LLM-01 | Gateway key authentication | T3 | probe `POST /m/stub-a/v1/messages` with the `stub-a` gateway key; with the `stub-b` key; no key; random key | 200; 401; 401; 401 — no `stub-llm` record for denials | 06 §3.2; ADR-003 |
| IT-LLM-02 | Provider key replacement | T3 | probe with gateway key in `x-api-key` | `stub-llm` record carries the provider canary in `x-api-key`; the gateway key never reaches `stub-llm`; no `Authorization` header forwarded | 06 §3.2; FR-053 |
| IT-LLM-03 | Flag on: adaptive thinking + effort injected | T3 | Model `haiku-high` (effort `high`); probe request without `thinking`/`output_config`; request with `output_config: {format: …}`; request with its own `thinking: {type: enabled, budget_tokens: 1024}` | recorded body has `thinking: {type: adaptive}` (client value overridden) and `output_config.effort: high`; existing `output_config.format` preserved by the CEL merge; all other fields byte-equal | FR-054; ADR-008; V-16/V-17; AC-MODEL-10 (cause) |
| IT-LLM-04 | Flag off: nothing injected | T3 | variant `reasoning.enabled=false`; same requests | bodies forwarded unchanged; Model status `ReasoningDisabledByPlatform` (IT-RAG-02) | FR-054; AC-MODEL-11 (cause) |
| IT-LLM-05 | Effort `none` | T3 | Model `haiku-none` | no `thinking` and no `output_config.effort` added; client-supplied values preserved | FR-054 |
| IT-LLM-06 | Path handling | T3 | `/m/stub-a/v1/messages` POST; GET; `/m/stub-a/v1/models`; `/m/stub-ab/v1/messages` (prefix of another Model); `/m/stub-a/../stub-b/v1/messages` | 200; 404/405; 404 (only `/v1/messages` routed, `ai.routes`); key of `stub-a` rejected on `stub-ab`; traversal normalised or denied, never routed to `stub-b` | 06 §3.2; NFR-003 |
| IT-LLM-07 | Thinking-block round trip (GAP-01) | T3 | agent probe: `stub-llm` strict mode scripts a tool call after a thinking block; kagent harness (`default` profile) continues the conversation | follow-up request contains the original thinking blocks with signature unchanged; `stub-llm` strict check passes; task completes. Fail → recorded as GAP-01 blocker (SP-22) and the Helm default stays `reasoning.enabled=false` | GAP-01; V-18; SP-22; AC-MODEL-12 (cause) |
| IT-LLM-08 | Effort change propagates without restart | T3 | admin changes `haiku-low` effort `low → high` | next request after `Tc_sync + Tc_route` carries `high`; agent Pod not restarted; ModelConfig unchanged (only the gateway policy changed) | FR-052, FR-054 |
| IT-LLM-09 | Claude-family harness through the route | T3 | Worker profile `claude` with `haiku-high` | requests from the Claude harness go through `/m/haiku-high` and receive the same injection; `maxTokens` not applied (`ParameterNotSupportedByHarness`) | 06 §3.2; GAP-02 |
| IT-LLM-10 | Gateway key rotation | T3 | rotate the per-Model gateway key (admin action, D-Q-14 surface) | old and new keys accepted during grace; agent calls succeed throughout; old key rejected after | 04 §7.4 |
| IT-LLM-11 | Direct provider access denied | T3 | agent probe calls `stub-llm` directly (bypassing the route) | denied by EgressPolicy/NetworkPolicy; no `stub-llm` record | ADR-003; NFR-003 |
| IT-LLM-12 | Token usage and spans | T3 | 10 requests | agentgateway LLM spans/metrics carry `gen_ai.usage.*` and `adc.model`; collector derives `adc_llm_tokens_total{model}`; no prompt text in logs | FR-153; FR-155; V-13 |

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
re-homed 1:1: IT-WR-NN → **IT-PROXY-NN** (NN = 01…16) with the revisions noted there.

| ID | Former purpose | Now covered by |
|---|---|---|
| IT-WR-01 | Valid HMAC dispatch | IT-PROXY-01 |
| IT-WR-02 | Invalid / missing / tampered signature | IT-PROXY-02 |
| IT-WR-03 | Delivery-ID replay | IT-PROXY-03 |
| IT-WR-04 | Timestamp replay window | IT-PROXY-04 |
| IT-WR-05 | Unknown targets, no leakage | IT-PROXY-05 |
| IT-WR-06 | Helm-default Webhook ID | IT-PROXY-06 |
| IT-WR-07 | Payload mapping | IT-PROXY-07 |
| IT-WR-08 | Body size | IT-PROXY-08 |
| IT-WR-09 | Failure rate limit | IT-PROXY-09 |
| IT-WR-10 | Secret rotation overlap | IT-PROXY-10 |
| IT-WR-11 | Config reload without restart | IT-PROXY-11 |
| IT-WR-12 | Runtime unavailable | IT-PROXY-12 |
| IT-WR-13 | Readiness | IT-PROXY-13 |
| IT-WR-14 | Target Runtime Agent | IT-PROXY-14 |
| IT-WR-15 | header-token mode | IT-PROXY-15 |
| IT-WR-16 | Independence from console | IT-PROXY-16 |

### 3.9.1 Inbound Auth Proxy (C17) — IT-PROXY (new 2026-12-10)

Harness: T1 = proxy in-process with fake informers (routing table + label-selected Secrets),
`fake-a2a` as the `adc-ingress` upstream, fake clock; T3 = Helm release with `adc-edge`
(public) → `adc-inbound` (proxy Service; ports 8080 internal, 8081 external, 8082 health) →
`adc-ingress` (agentgateway) → kagent A2A, `hook-sender` and `a2a-caller` stubs (08 §3.3).
IT-PROXY-01…16 are the re-homed IT-WR rows.

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-PROXY-01 | Valid HMAC dispatch (← IT-WR-01) | T1 + T3 | `hook-sender valid` to `https://agents.adc.test/webhooks/hook-main/at-hook` (P1, external listener) | 202 `{taskId, traceId}` (I-34); one A2A `SendMessage` with `returnImmediately` to `<agentPathPrefix>/at-hook-<targetModel or first model>` via `adc-ingress`, identity JWT `sub=webhook:hook-main` | FR-095, FR-099; P1; AC-HOOK-01 (cause) |
| IT-PROXY-02 | Invalid / missing / tampered signature (← IT-WR-02) | T1 | modes `wrong-secret`, `missing-signature`, `tampered-body` | 401 problem with only `type,title,status,traceId`; no dispatch; proxy log `webhook_rejected` (no console audit); `adc_webhook_requests_total{outcome="unauthorized"}` and `adc_webhook_verify_failures_total{reason}` | FR-098; NFR-005 |
| IT-PROXY-03 | Delivery-ID replay (← IT-WR-03) | T1 | same body + `X-GitHub-Delivery` twice within 10 min; again after 11 min | first 202; second: no dispatch, outcome `duplicate`, 202 with the original task id; after window: dispatched | P1 at-most-once; FR-098 |
| IT-PROXY-04 | Timestamp replay window (← IT-WR-04) | T1 | Connection with timestamp header; stale timestamp | 401 `stale_timestamp` | FR-098 (§7.2) |
| IT-PROXY-05 | Unknown targets, no leakage (← IT-WR-05) | T1 | unknown connection; known connection + unknown id; inbound disabled; Worker not selecting this Connection | 404 with byte-identical bodies (except `traceId`); median latency difference between unknown-connection and bad-signature cases < 1 ms over 2 000 requests (dummy HMAC); 404-vs-401 distinguishability accepted (`00` §13.10) — the test asserts only the documented behaviour | UC-10 3a; `00` §13.10; AC-HOOK-17 (cause) |
| IT-PROXY-06 | Helm-default Webhook ID (← IT-WR-06) | T1 | `hook-default` (`helm-default`, Helm `webhooks.defaultId: adc-default`) selected by one Worker | `/webhooks/hook-default/adc-default` dispatches to that Worker; `/webhooks/hook-default/<worker-name>` → 404 | FR-096 |
| IT-PROXY-07 | Payload mapping (← IT-WR-07) | T1 | JSON body; form-encoded body; binary body; headers incl. non-allow-listed `Authorization`, `Cookie` | A2A text message per `Connection.spec.inbound.payload` (05 §3.3, 06 §6.1): JSON as data part / non-JSON as text; only allow-listed headers included; `Authorization`/`Cookie` never forwarded | FR-099 |
| IT-PROXY-08 | Body size (← IT-WR-08) | T1 | exactly 1 MiB; 1 MiB + 1 B; chunked body exceeding the limit | 202; 413; 413 (stream cut, no HMAC on partial data) | UC-10 3c |
| IT-PROXY-09 | Failure rate limit (← IT-WR-09) | T1 | 11 failures from IP X in 60 s; valid requests from X after; failures from IP Y | 11th → 429 `rate_limited`; valid requests from X still accepted; Y unaffected; bucket resets after 60 s | NFR-005 |
| IT-PROXY-10 | Secret rotation overlap (← IT-WR-10) | T1 + T3 | rotate with overlap 60 s; send with old and new secret | both accepted during overlap (`UsedPrevious` metric/log); old rejected after `previousUntil` | Q-13; FR-100 |
| IT-PROXY-11 | Config reload without restart (← IT-WR-11) | T3 | new Worker selects `hook-main` inbound; Secret rotated; Connection disables inbound | endpoint live within `Tc_sync + Tc_reload`; new secret effective after ESO refresh; disabled → 404; proxy Pod restartCount 0 | FR-100 |
| IT-PROXY-12 | Runtime unavailable (← IT-WR-12) | T1 | `fake-a2a` refuses connections | 503 with `Retry-After: 30`; outcome `unavailable`; never retried by the proxy | UC-10 3d |
| IT-PROXY-13 | Readiness (← IT-WR-13) | T1 | no routing table ever loaded / Secret cache not synced | P4 `/readyz` 503; P1/P2 requests 503 | P4 |
| IT-PROXY-14 | Target Runtime Agent (← IT-WR-14) | T1 | `inbound.targetModel: stub-b`; unset | dispatch to `at-hook-stub-b`; unset → first of `modelRefs` | Q-11; DM-INV-28 |
| IT-PROXY-15 | header-token mode (← IT-WR-15) | T1 | `signature.scheme: header-token`, header `X-Webhook-Token`, prefix `Token ` | valid 202; missing prefix 401 | FR-098 |
| IT-PROXY-16 | Independence from console (← IT-WR-16) | T3 | scale `adc-console` and `adc-controller` to 0; send valid webhook and an internal A2A call | 202 / 200; task runs (last loaded table keeps serving) | NFR-031; ADR-004; AC-HOOK-16 (cause) |
| IT-PROXY-17 | Internal A2A sync pass-through | T1 + T3 | `a2a-caller` `message/send` to `http://adc-inbound.adc-system.svc.cluster.local:8080/agent/at-beta-stub-a`; also `tasks/get`, `tasks/cancel` | response from kagent passed through unchanged (body bytes, status, JSON-RPC errors); request reached `/agents/adc-runtime/at-beta-stub-a` on kagent | P2; FR-086; AC-INVOKE-15 (cause) |
| IT-PROXY-18 | SSE streaming pass-through | T1 + T3 | `message/stream` with `stub-llm #script:stream 50 200` | events relayed in order without buffering (first byte < 200 ms after upstream); stream closes when upstream closes; idle 300 s without events → closed with a final comment; added p95 latency ≤ 50 ms; goleak clean | P2; FR-086; AC-INVOKE-17 (cause) |
| IT-PROXY-19 | Async and GetTask | T3 | `message/send` with `returnImmediately`; caller polls `tasks/get` | task id returned; polling through the proxy reaches the same Runtime Agent; final state reported | P2; GAP-11 (caller concern); AC-INVOKE-16/19 (cause) |
| IT-PROXY-20 | Agent card rewrite | T3 | GET `<base>/at-beta-stub-a/.well-known/agent-card.json` on internal and external base | card served; `url` points to the requested base + agent path (not kagent's internal URL); per V-19 | P3; FR-087; V-19; AC-INVOKE-22 (cause) |
| IT-PROXY-21 | External agent calls rejected | T1 + T3 | `https://agents.adc.test/agent/at-beta-stub-a` via `adc-edge` with `inboundProxy.external.agentCalls.enabled=false` (default) | 401 `externalAgentAuthNotConfigured` problem (I-34); nothing forwarded; card on the external base also 401 | D-Q-21; Q-31; AC-INVOKE-18 (cause) |
| IT-PROXY-22 | Webhooks only on the external listener | T1 | P1 path on the internal listener | 404 | 04 C17; D-Q-20 |
| IT-PROXY-23 | Identity strip and forward | T1 + T3 | internal call with `X-ADC-Caller: ci-bot` and a forged `Authorization`; webhook call; call without the header | kagent session owner (via `ListTasks` as kagent admin) `internal:ci-bot` / `webhook:hook-main` / `internal:anonymous`; forged header never reaches kagent | IT-IDF-01/02; GAP-18; SP-05; AC-AUDIT-09 (cause) |
| IT-PROXY-24 | Unknown agent and segment prefix | T1 | `<prefix>/nope`; `<prefix>/at-beta` (Worker name only); `<prefix>/at-beta-stub-a-x`; Worker deleted after `Tc_reload` | 404 for each (byte-identical body); never routed to a different Runtime Agent | P2; IT-RT-07 |
| IT-PROXY-25 | Bypass prevention | T3 | Pod in `default` calls kagent `:8083` and `adc-ingress` directly; `adc-inbound-proxy` Pod does the same | denied/timeout (NetworkPolicy, Calico); proxy succeeds; `adc-ingress` has no `adc-edge` route | GAP-18; R-03; §7.2; AC-INVOKE-21 (cause) |
| IT-PROXY-26 | Concurrency limit | T3 | 30 parallel sync calls to one Runtime Agent with `inbound.maxConcurrent=10` | ≥ 20 rejected with 429/503 by agentgateway (`<a>-inbound-limits`, V-22); proxy passes the status through | V-22; SP-28; AC-INVOKE-20 (cause) |
| IT-PROXY-27 | Session busy pass-through | T3 | two concurrent sync calls with the same `contextId` | one success, one kagent error passed through unchanged | research §6 |
| IT-PROXY-28 | Broken table keeps old routes | T1 + T3 | apply `adc-inbound-routes` with invalid YAML (break-glass) | old routes keep serving; `/readyz` reports old generation; metric `adc_inbound_routes_load_errors_total` +1; controller repairs the ConfigMap (IT-RAG-22) | IT-RT-02 |
| IT-PROXY-29 | Missing Secret delays swap | T1 | new webhook route whose Secret is not yet materialised | new route 404 until Secret cached; existing routes unaffected | IT-RT-04 |
| IT-PROXY-30 | Edge routes | T3 | inspect `adc-edge` HTTPRoutes; Helm with `edge.originVerify` enabled | only `<webhook path>/**` and `<external agent prefix>/**` routed to `adc-inbound:8081`; console UI/API routed separately; requests without the origin-verify header rejected by the proxy when enabled | 04 §7.2 |
| IT-PROXY-31 | Forwarded headers | T1 | `X-Forwarded-For` from untrusted peer vs from `adc-edge` | client IP for rate limiting taken only from trusted hops; `Host` rewritten to the `adc-ingress` Service | NFR-005 |
| IT-PROXY-32 | No secrets in logs | T1 + T3 | run IT-PROXY suite with canaries | proxy logs/spans contain no secret, no body, no signing key; JWTs never logged | NFR-001 |
| IT-PROXY-33 | Spans and metrics | T1 | webhook, internal call, rejected external call | spans `adc.inbound.request` (listener, route kind, outcome) with child `adc.webhook.verify`; metrics `adc_inbound_requests_total{listener,kind,outcome}` | FR-153; IT-TEL-14 |
| IT-PROXY-34 | Replica dedupe | T3 | 2 proxy replicas; same delivery to both within 1 s | 2 dispatches possible (per-replica dedupe, documented at-least-once across replicas); single replica → 1 | 04 C17; D-Q-26 |
| IT-PROXY-35 | Zero-Model Worker webhook | T1 | Worker with zero Models selecting `hook-main` | 404 (table has `runtimeAgent: ""`) | FR-073 |
| IT-PROXY-36 | requireCallerHeader | T1 + T3 | `inboundProxy.internal.requireCallerHeader=true`; call without `X-ADC-Caller` | 401; with header → forwarded | Q-31; IT-CAUTH-01 |

### 3.10 Connector Catalog (each MVP connector) — IT-CC

Harness: T1 for instantiate + API validation; T2 server-side dry-run of the draft against the
console object schema (`ObjectCodec.Schema`); adapter goldens `test/fixtures/catalog/<connector>/<variant>/expected/**`;
T3 acceptance by agentgateway (+ `echo-origin` impersonation for egress smoke, 08 §3.3).
Each row: instantiate with `params.json` → assert draft equals `draft.yaml` → bind Credential
fixtures to slots → create via E4 → adapter output equals golden → (T3) routes `Accepted`, one
allowed and one denied probe against `echo-origin` impersonating the target host.

| ID | Connector / variants | Specific assertions | Traces-to |
|---|---|---|---|
| IT-CC-01 | Git provider GitHub `ro-api` | produces GitRepository; API rules only under `/repos/<owner>/<repo>`; no git origin | FR-110, FR-120; AC-CAT-02 |
| IT-CC-02 | Git provider GitHub `ro-git` | info-refs + `git-upload-pack` only; `git-receive-pack` denied | FR-110; AC-CAT-03 |
| IT-CC-03 | Git provider GitHub `rw-branch` (*Revised 2026-12-10*) | adds `git-receive-pack`; branch-prefix convention present in the generated prompt section; status/UI reminder that branch rules are **not enforced** (`00` §13.9; GAP-08 withdrawn) | FR-113; AC-CAT-04; AC-GITREPO-12 (cause) |
| IT-CC-04 | CI/CD GitHub Actions read-only / read-only+trigger | trigger variant adds `POST …/actions/workflows/*/dispatches`; notes "not enforced" present | inputs §9; AC-CAT-05 |
| IT-CC-05 | Kubernetes cluster EKS read-only | rules exclude `/api/v1/secrets` and `/api/v1/namespaces/*/secrets` (probe to secrets path denied); only GET/LIST-style methods | inputs §9; AC-CAT-06 |
| IT-CC-06 | Issues GitHub Issues read-only | GET only under issues paths | AC-CAT-07 |
| IT-CC-07 | Observability (Loki+Tempo+Thanos+Alertmanager) | one Connection, 4 origins, 4 prefixes; per-backend optional tokens | Q-22; AC-CAT-08 |
| IT-CC-08 | Elasticsearch API key, per index | index pattern rules; rw variant allows writes only on the configured index; root multi-index endpoints (`/_search`, `/_msearch`) denied | inputs §9; 08 I-10; AC-CAT-09 |
| IT-CC-09 | SonarQube | read-only API paths; token header | AC-CAT-10 |
| IT-CC-10 | Nexus | read-only; basic-auth slot | AC-CAT-11 |
| IT-CC-11 | Container registry GHCR read-only | registry GET/HEAD manifests/blobs; push (`PUT`, `POST …/uploads`) denied | AC-CAT-12 |
| IT-CC-12 | Cloud provider AWS restricted read-only | **blocked by SP-06** (SigV4); until then: template renders, adapter reports `UnsupportedError`/`NotSupported`, no route generated | GAP-19; AC-CAT-13 |
| IT-CC-13 | Template upgrade does not change instances | instantiate v1, ship v2 of the same template, restart | existing Connection unchanged (git diff empty); UI/E26 offers "re-apply vN" only | FR-121 (§7.2); AC-CAT-14 |

### 3.11 PromptRenderer (C13) integration — IT-PRS

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-PRS-01 | Ordering | T1 | E18 with chain `[p-style, inline A, p-base, inline B]` | segments in exactly that order, separated by `"\n\n"`; then generated sections (connections, then one per GitRepository in Worker order) | FR-062, FR-063 |
| IT-PRS-02 | Inline text annotation | T1 | same | inline segments named `inline[1]`, `inline[3]` (1-based per 06 §5.1 key `inline-<i>`); source `inline` | FR-065 |
| IT-PRS-03 | Template escaping end-to-end | T2 + T3 | Worker with `p-template-literal` and inline `{{ .Values }} {{include "x/y"}}` | E18 text contains the literal bytes; generated `systemPrompt` contains include lines only (regex `^(\{\{include "[a-z0-9-]+/[a-z0-9.-]+"\}\})?$` per line); T3: `stub-llm #script:echo-system` returns the literal bytes unchanged | FR-063; I-05 (04); 08 I-15; AC-PROMPT-10 (cause) |
| IT-PRS-04 | Generated-section injection safety | T1 | GitRepository default branch / description containing `{{`, backticks, newline + `## Fake section` | rejected by validation (branch pattern) or rendered as inert text inside its section (description) | 06 §5.2 |
| IT-PRS-05 | Include limit (*Revised 2026-12-10*) | T1 + T2 | profile `default` (D = 0) and `claude` (D = 2): Worker with `18 − D` distinct Prompts, +1, and limit+5 duplicates of one Prompt | accepted at `18 − D`; 422 with adapter capability message at `19 − D`; duplicates do not count | DM-INV-21; `MaxDistinctPromptRefs` |
| IT-PRS-06 | Preview equals deployed | T2 | for each `test/fixtures/prompts/*.input.yaml`: E18 output vs resolving the generated `systemPrompt` includes against the generated ConfigMaps | byte-identical; SHA-256 equals `Worker.status.renderedPromptHash` | FR-065; 04 C13 |
| IT-PRS-07 | Whitespace normalisation | T1 + T2 | Prompt text with trailing newlines, CRLF, leading BOM, NUL | identical normalisation in preview and ConfigMap (trailing newlines trimmed; CRLF preserved; NUL rejected) | 06 §3.3 |
| IT-PRS-08 | Per-model branch prefix (*Revised 2026-12-10*) | T1 | preview with `model` absent vs deployed per agent | preview shows `kagent/<w>/<model>/` placeholder; deployed keys contain the concrete model; section text states the convention is not enforced | FR-113; Q-14; `00` §13.9 |
| IT-PRS-09 | Preview latency | T1 | 256 KiB chain via E18 | p95 server time ≤ 100 ms (UI debounce 150 ms → NFR-045 budget) | NFR-045 |
| IT-PRS-10 | Tool-neutral generated sections (new) | T1 | Worker with a GitRepository and an API Connection | connections section describes base URL, allowed paths and `curl`/`git` usage generically; no harness-specific tool names; mentions that `curl` and `git` are available in the harness image (`00` §13.4) | FR-112; GAP-27; SP-21; AC-GITREPO-13 (cause) |
| IT-PRS-11 | rw-branch convention text (new) | T1 | GitRepository `rw-branch` vs `ro-git` | rw: branch-prefix convention sentence present; ro: absent | FR-113; AC-GITREPO-12 (cause) |

### 3.12 Telemetry (C15) — IT-TEL

Harness: T1 with in-memory exporters; T3 with the collector file exporter (all signals).

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-TEL-01 | Mutation span tree | T1 | PUT Worker | `HTTP PUT /api/v1/workers/{name}` → `adc.api.mutation` → `adc.authz.decide`, `adc.validate`, `adc.gitops.commit`, `adc.audit.record`, `adc.argocd.refresh`; attrs `adc.kind`, `adc.name`, `adc.commit.sha`, `adc.authz.allowed`; `enduser.pseudo_id` = 16-hex HMAC, raw subject absent from all attributes | 04 C2 telemetry, §8.2 |
| IT-TEL-02 | Invocation spans | — | — | **Withdrawn (2026-12-10: no console invocation; call-path spans are tested in IT-TEL-14 and IT-PROXY-33)** | — |
| IT-TEL-03 | Webhook spans (*Revised 2026-12-10*) | T1 | valid and invalid webhook at the proxy | `adc.inbound.request` (attrs connection, webhook id, outcome, verify method) with child `adc.webhook.verify`; emitted by `adc-inbound-proxy` | 04 C17 telemetry |
| IT-TEL-04 | Controller spans (*Revised 2026-12-10*) | T2 | reconcile Worker | `adc.reconcile` → `adc.storage.status.put`, `adc.adapter.apply` (attrs `adc.runtime=kagent`, sub-reconciler, runtime agent), `adc.adapter.apply_inbound` | 04 C6/C7 telemetry |
| IT-TEL-05 | Trace continuity caller → proxy → kagent → agentgateway → origin (*Revised 2026-12-10*) | T3 | `a2a-caller` with `traceparent` calls `at-beta-stub-a` via the internal base; `stub-llm #script:http GET echo-a-items /items/1` | one trace id shared by: proxy `adc.inbound.request`, `adc-ingress` span, kagent agent spans, LLM route span, egress route span and the `traceparent` recorded by `echo-origin`; parent/child links unbroken (SP-11) | FR-151; G-6; AC-OBS-01 (cause) |
| IT-TEL-06 | Webhook → kagent continuity (*Revised 2026-12-10*) | T3 | `hook-sender valid` with `traceparent` via `adc-edge` | proxy span continues the incoming trace (or the `adc-edge` span); kagent spans are children | FR-151 |
| IT-TEL-07 | Async push link | — | — | **Withdrawn (2026-12-10: no console push callbacks)** | — |
| IT-TEL-08 | Metrics exported (*Revised 2026-12-10*) | T1 + T3 | exercise all flows | every metric of 04 §8.3 present with documented labels (console, controller, proxy) in Prometheus remote-write capture; `/metrics` reachable on :9090 in-cluster only (not via `adc-edge`) | FR-153; NFR-021 |
| IT-TEL-09 | Cardinality rule (*Revised 2026-12-10*) | T1 | scan all metric label values | no IdP subject, caller identity, task id, trace id, delivery id or free text in labels | §8.3 cardinality rule |
| IT-TEL-10 | Log schema and correlation | T1 + T3 | sample logs | required fields present; `trace_id`/`span_id` match the active span; audit events routed to Loki stream `audit` (collector routing) | FR-152, FR-162; §8.4 |
| IT-TEL-11 | No secrets in telemetry (*Revised 2026-12-10*) | T3 | after the full T3 run: canary scan of the collector file export (traces, metrics, logs), Pod logs, Kubernetes Events | zero matches; redaction hook drops attributes matching the secret key regex; HTTP access logs contain no bodies for `/credentials/*/value*`, `/webhooks/*` and agent paths; identity JWTs never logged | FR-155; NFR-001; T-04 |
| IT-TEL-12 | Content capture policy | T1 | prompt 10 KiB | logs contain no prompt/response text; spans contain ≤ 4 KiB truncated text when `contentCapture.spans=true`, none when false | FR-155, Q-21 |
| IT-TEL-13 | Parent-based sampling | T1 | incoming `traceparent` with sampled=0 / =1; ratio 0.2 | honours parent decision; root sampling ≈ ratio over 10 000 roots | 04 C15 |
| IT-TEL-14 | Proxy spans and metrics (new) | T1 + T3 | internal call, webhook, rejected external call | `adc.inbound.request` with `adc.inbound.listener`, `adc.inbound.kind`, `adc.runtime_agent`, outcome; metrics `adc_inbound_requests_total`, `adc_inbound_request_duration_seconds`, `adc_inbound_routes_generation` | 04 C17; FR-153 |
| IT-TEL-15 | LLM route telemetry (new) | T3 | IT-LLM-12 traffic | spans carry `adc.model`; `gen_ai.request.model`, usage tokens; reasoning effort attribute when injected | FR-153; V-13 |
| IT-TEL-16 | Change-id correlation (new) | T2 | mutation → reconcile | reconcile span has a span link (or attribute `adc.change_id`) matching the commit trailer `Console-Change-Id` and the mutation span | §8.1; FR-134 |
| IT-TEL-17 | Status and credential metrics (new) | T2 | status writes, reveals, pushes | `adc_status_writes_total{outcome}`, `adc_credential_operations_total{op,source,outcome}` (no Credential name label if over cardinality budget) | 04 §8.3 |

### 3.13 UI component tests (C1) — IT-UI

Harness: Playwright Component Testing (React) with MSW handlers built from OpenAPI examples;
each test mounts one screen/component with fixture resources whose `allowedActions` are
produced by running the real PolicyEngine over 08 fixtures at build time
(`test/fixtures/ui/resources/*.json`), so UI and server cannot disagree silently.

| ID | Purpose | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|
| IT-UI-01 | Flag checkboxes next to Save — user | mount each kind's form as `bob` for all 8 flag combinations | three checkboxes "Admin edit", "Admin connect", "Admin relate" adjacent to Save (DOM order and bounding boxes); `disabled` + `aria-disabled="true"` + visible text reason; checked state equals resource flags | inputs §3; UI-3, UI-16 |
| IT-UI-02 | Flag checkboxes — admin | as `alice`: create form per kind; edit form | enabled; create pre-set to kind defaults (Model/Connection/GitRepository/Credential: adminEdit checked; Worker/Prompt: none); toggling sends `flags` (create) or E11 | FR-011; UI-3 |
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
| IT-UI-15 | No runtime terms in UI (*Revised 2026-12-10*) | render all screens with fixture data | no text matching `kagent|agentgateway|ModelConfig|EgressPolicy|HTTPRoute|AgentTemplate` outside sanitised status messages and the admin-only harness/template detail of E38 (I-42) | NFR-010; AC-NEUT-03 (cause) |
| IT-UI-16 | Endpoint URLs panel (new) | Worker detail with E37 fixture: 2 agents, external base unset, one route not accepted | per Runtime Agent: internal URL, external URL or "not exposed", agent-card link, copy buttons, state badge; not-accepted route shown as warning | UI-18; FR-078; AC-INVOKE-13/14 (cause) |
| IT-UI-17 | Harness profile and default template read-only (new) | Worker form as `bob` and `alice`; E38 fixture | `bob`: profile shown read-only with "Only an admin can change the harness"; `alice`: select with confirmation dialog (Agent recreate); default-template MCP tools/Skills listed read-only for both | FR-077, FR-079; UI-7; AC-WORKER-16/18 (cause) |
| IT-UI-18 | rw-branch reminder (new) | GitRepository form with `rw-branch` | non-blocking reminder that branch rules are not enforced by the platform and must be configured at the provider | FR-113; `00` §13.9; AC-GITREPO-11 (cause) |
| IT-UI-19 | Reasoning hint (new) | Model form with `reasoningEnabled=false` in E2 and a Model with `ReasoningDisabledByPlatform` | effort select visible with hint "reasoning is disabled by the platform"; status badge `Degraded` with explanation | FR-054; I-22 (04); AC-MODEL-11/13 (cause) |
| IT-UI-20 | Credential source and overwrite guard (new) | Credential create form: `managed` vs `existing`; existing + value | existing shows store/key/properties fields; entering a value for existing requires the explicit "overwrite existing entry" checkbox (sends `overwriteExisting: true`); pinned version shows value read-only | 02 UI-20; D-Q-24; DM-INV-32; I-32 |
| IT-UI-21 | No invocation UI (new) | crawl every route and menu as admin and user | no invocation panel, chat box, run button or invocation history; no request to withdrawn endpoints (MSW unhandled-request assertion) | `00` §13.6; AC-INVOKE-12 (cause) |

---

## 4. Golden fixtures catalogue

All paths are relative to the repository root. Fixtures contain **no secret values**: secret
inputs are canary placeholders (`${CANARY:<credential>}`) substituted at run time by the harness
from a per-run generator (`test/canary/gen.go`); generated canaries are never committed.
*Revised 2026-12-10:* console manifests are ConfigMap envelopes; storage, status, LLM-route,
inbound-route, routing-table, default-template and endpoint goldens added; A2A invocation
fixtures withdrawn (recordings now only feed `fake-a2a` as the `adc-ingress` upstream).

| Path | Purpose | Used by |
|---|---|---|
| `test/fixtures/console/baseline/{credentials,models,prompts,connections,gitrepositories,workers}/*.yaml` | Console objects of the 08 §4.2–§4.6 fixture set (`stub-a`, `stub-open-rel`, `haiku-low/high/none`, `p-safety`, `echo-a-items`, `hook-main`, `at-alpha`, `at-rel-src`, `at-reason`, `anthropic-inference` (existing), `pinned-token`, …) as **ConfigMap envelopes** in canonical serialisation (05 §2.0, §8.1); flags exactly as 08 tables | IT-OS, IT-PM, IT-API, IT-GIT, IT-RAG, IT-SWAP, IT-UI resource generation |
| `test/fixtures/console/invalid/*.yaml` | One manifest per invariant violation (DM-INV-01…32), named `<inv-id>-<case>.yaml`, incl. envelope violations (DM-INV-30/31) | IT-ADM-05/06/12, IT-API-17, IT-CTRL-07/08, IT-CODEC-05/06 |
| `test/fixtures/storage/configmap/<kind>-<case>.yaml`, `…/invalid/<case>.yaml` | `ObjectCodec.Encode` goldens per kind and decode-error cases (new) | IT-CODEC-01…11, IT-GOW-05, IT-GIT-01 |
| `test/fixtures/storage/crdfake/<kind>-<case>.yaml` + `test/crds/crdfake/*.yaml` | Same logical objects through the test-only `crdfake` codec; its CRDs for envtest (new) | IT-SWAP-01…07 |
| `test/fixtures/status/<kind>-<case>.yaml` | Status ConfigMaps (`adc-status/<kind>.<name>`, `status.yaml`, `object-uid`) incl. UID mismatch, stale `observedChangeId`/`observedSpecHash`, `runtimeAgents[]` with endpoints (new) | IT-SS, IT-OS-16/21, IT-CTRL-09/10 |
| `test/fixtures/policy/matrix.yaml` | Machine-readable spec §5 (47 rows; invoke row marked withdrawn) + composite cases; schema-checked against the spec table by a doc-lint job | IT-PM-01, IT-PE |
| `test/fixtures/policy/scenarios/*.yaml` | Hand-written before/after pairs for chain diff, attribute changes, contains rules, harness override, delete of containers | IT-PE-07…11/16…21 |
| `test/fixtures/lifecycle/*.yaml` | (git ancestry, ArgoCD state, object ConfigMap, status ConfigMap) tuples → expected lifecycle state/reason (rules 1–8 of 04 §6.1) | IT-OS-16/17, IT-SWAP-05 |
| `test/fixtures/argocd/app-{synced,outofsync,running,failed,degraded,unknown}.yaml` | ArgoCD `Application` status snapshots (ASM-02 shape, refreshed by SP-14), resources = ConfigMaps `<kind>.<name>` | IT-ARGO-01, IT-OS-16 |
| `test/fixtures/commits/<case>.txt` | Expected commit subject/body/trailers for create, update, delete, value write, set-flags, multi-object, init | IT-GOW-06, IT-GIT-03…06/11 |
| `test/fixtures/prompts/<case>.input.yaml` + `<case>.golden.txt` + `<case>.segments.json` | Renderer inputs and expected rendered text/segments; cases: order, inline, duplicates, template-literal, generated-sections (tool-neutral), rw-branch per model, size boundaries, CRLF/BOM | IT-PR, IT-PRS |
| `test/fixtures/golden/<case>/input/*.yaml` | Console objects per adapter golden case: `MODEL-BASIC`, `MODEL-REASONING`, `MODEL-CLAUDE-HARNESS`, `LLM-{BASIC,EFFORT-LOW,EFFORT-HIGH,EFFORT-NONE,FLAG-OFF,ENDPOINT}` (new), `PROMPT`, `WORKER-CHAIN`, `WORKER-FANOUT`, `WORKER-NO-EGRESS`, `WORKER-ZERO-MODELS`, `TEMPLATE-MERGE` (new), `INBOUND` (new), `CONN-ECHO-A-ITEMS`, `CONN-OBSERVABILITY`, `CONN-SAME-ORIGIN`, `GITREPO-RW`, `GITREPO-RO-API`, `GITREPO-RO-GIT`, `CONN-WEBHOOK`, `WORKED-EXAMPLE` (= 06 §9), `HARNESS-CHANGE` | IT-RAG-01…38 |
| `test/fixtures/golden/<case>/expected/<namespace>/<Kind>-<name>.yaml` | Expected kagent (`Agent`, merged `AgentTemplate`, `ModelConfig`, `EgressPolicy`, prompt/worker `ConfigMap`), agentgateway (`AgentgatewayBackend`, `HTTPRoute` — egress, LLM `adc-llm-<m>`, inbound `<a>-inbound` — `AgentgatewayPolicy` incl. `<a>-inbound-limits`), ESO (`ExternalSecret`, `PushSecret`) and `adc-system/adc-inbound-routes` objects, normalised | IT-RAG, IT-RA-17, IT-RAG-27/28 (T3 apply) |
| `test/fixtures/golden/<case>/expected/adc-status/*.yaml` | Expected status ConfigMaps after reconcile (replaces `console-status/`) | IT-RAG-08/16/17/29 |
| `test/fixtures/inbound/routes-<case>.yaml` | Routing-table goldens shared between C7 (writer) and C17 (loader): baseline, zero-model, helm-default, broken, `schemaVersion: v2` (new) | IT-RA-17, IT-RT-01…08, IT-PROXY-28 |
| `test/fixtures/helm/default-templates/<profile>.yaml` | Helm default AgentTemplates per harness profile (MCP tools, Skills, plugins, data sources, owned fields to be ignored) (new) | IT-RA-19, IT-RAG-34…36, IT-API-23 |
| `test/fixtures/endpoints/baseline.json` | Expected internal/external/agent-card/webhook URLs for the baseline Workers and Connections (new) | IT-EP-08, IT-API-22, IT-UI-16 |
| `test/fixtures/runtime-status/{agent,modelconfig,httproute,externalsecret,pushsecret}-<condition>.yaml` | Foreign-object status snippets written by T2 tests in place of absent controllers | IT-RAG-16/17, IT-SW |
| `test/fixtures/eso/reveal/<case>.yaml` | Reveal-Secret contents (property mapping for managed/existing, key-not-found) written by T2 tests playing ESO (new) | IT-SW-12/18/19/20 |
| `test/fixtures/helm/values-{golden,golden-reasoning-off,golden-claude,t1,kind,faults,webhook-on,crdfake}.yaml` | Helm values per tier/variant (namespaces, egress/LLM base URL, harness profiles and default templates, reasoning flag, endpoint bases, proxy listeners and identity key, short timeouts, push settings, telemetry to collector file exporter, `webhooks.defaultId: adc-default`, storage backend) | all tiers |
| `test/fixtures/catalog/<connector-id>/<variant>/{params.json,draft.yaml,bindings.yaml,expected/**,probes.yaml}` | Per MVP Connector: instantiate parameters, expected draft, credential bindings, expected runtime objects, one allowed and one denied probe for `echo-origin` impersonation | IT-CC-01…13 |
| `test/fixtures/catalog/extra/*.yaml` | Valid and invalid extra templates (ConfigMap content) | IT-CAT-06/08 |
| `test/fixtures/webhooks/github/<event>.json` + `.headers` + `.sig` | GitHub-format payloads (push, issues, workflow_run), headers incl. `X-GitHub-Delivery`, precomputed signatures for a fixed test secret (non-canary, test-only) | IT-WV, IT-PROXY-01…16 |
| `test/fixtures/webhooks/vectors.yaml` | Edge vectors: empty body, 1 MiB, 1 MiB+1, non-JSON, unicode-escaped JSON, wrong prefix, uppercase hex | IT-WV-02, IT-PROXY-07/08 |
| `test/fixtures/a2a/fake-scripts/*.yaml` | `fake-a2a` scripts as the `adc-ingress` upstream: complete, stream-n, delay, fail, busy, refuse | IT-PROXY (T1) |
| `test/fixtures/a2a/kagent-<version>-{send,stream,gettask,card}.jsonl` | Recorded real kagent A2A exchanges captured **through the proxy** (SP-05, SP-23); replayed by `fake-a2a` to keep the fake faithful | IT-PROXY-17…20 |
| `test/fixtures/llm/<case>.jsonl` | `stub-llm` request/response recordings incl. thinking blocks with signatures (strict mode) and the provider round-trip rule (new; from SP-22) | IT-LLM-03/07 |
| `test/fixtures/oidc/{claims-admin,claims-user,claims-nogroups,jwks-rotated}.json` | `mock-oidc` configurations | IT-AUTHN |
| `test/fixtures/telemetry/expected-spans.yaml` | Required span names/attributes per flow (04 §8.2) incl. proxy and LLM-route spans | IT-TEL-01…17 |
| `test/fixtures/telemetry/expected-metrics.yaml` | Metric names, types, allowed label keys (04 §8.3) | IT-TEL-08/09/14/17 |
| `test/fixtures/ui/resources/*.json` | API resources incl. `allowedActions` (with `changeContainedLists`, `setHarnessOverride`) computed by the real PolicyEngine at build time; E37/E38 fixtures | IT-UI |
| `test/fixtures/ui/msw/*.ts` | MSW handlers (problem responses) generated from OpenAPI examples; unhandled-request assertion | IT-UI |
| `test/fixtures/fuzz/<target>/*` | Seed corpora for fuzz targets (`FuzzAuthorizeChange`, `FuzzVerify`, `FuzzDecodeEnvelope`, `FuzzRouteTable`, `FuzzCallerHeader`) | IT-PE-14, IT-WV-07, IT-CODEC-11, IT-RT-08, IT-CAUTH-02 |
| `test/kind/{cluster.yaml,platform/*.yaml}` | kind config (Calico CNI) and platform manifests (kagent, agentgateway with `adc-edge`/`adc-ingress`/`adc-egress`, ESO stores incl. PushSecret-capable `ext-fake`, ArgoCD, Gitea, Dex, collector, toxiproxy, stubs) pinned by version | T3 |
| `test/stubs/{echo-origin,stub-llm,hook-sender,a2a-caller,stub-mcp,adc-test-skill}/` | Stub images of 08 §3.3 (shared with system tests); `stub-llm` extended with `#mode:thinking-strict` (I-40) | T3 |
| `test/stubs/{fake-a2a,git-http,mock-oidc}/`, `test/storage/{memstore,crdfake}/`, `test/argo/fake/` | T1 fakes (Go packages, also runnable as Pods where applicable); storage fakes pass the shared contract suites | T1, T2, T3 |

Golden maintenance: `make golden-update` regenerates expected files; a CI check fails if
goldens change without the PR label `golden-change`; every regenerated kagent/agentgateway golden
must pass IT-RAG-27/28 before merge; routing-table goldens are regenerated only together with
both C7 and C17 tests (IT-RA-17 and IT-RT-01 must pass on the same commit).

---

## 5. Fault-injection tests (degraded mode, 04 §6.4)

Harness: T3 with toxiproxy on console→git, console→IdP, proxy→`adc-ingress`, console/
controller→Kubernetes API (via `cluster.apiEndpoint` pointing through toxiproxy), LLM route→
`stub-llm` and all→OTLP; `kubectl scale` for platform controllers and the proxy. Each test asserts
the 04 §6.4 row and full recovery (no lost or duplicated commits, objects converge to `Ready`).

| ID | Fault | Steps | Expected degraded behaviour | Recovery assertion | Traces-to |
|---|---|---|---|---|---|
| IT-FI-01 | Git server down | toxiproxy `reset_peer` on git; GET lists; PUT Worker; Credential rotate | reads 200 from last snapshot with `X-ADC-Snapshot-Age` and E28 banner data; mutations 503 `gitUnavailable` (no queueing); readiness stays true; `ADCGitOpsUnavailable` expression true; agent calls and webhooks unaffected | after restore, next mutation succeeds; git history has no commit for the failed requests | §6.4 git row; AC-GITOPS-05 (cause) |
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
| IT-FI-12 | kagent agent down mid-stream (*Revised 2026-12-10*) | kill the agent Pod during `message/stream` through the proxy | stream closed by upstream; proxy closes the client stream without fabricating events; no proxy error state retained | next call succeeds after Pod restart | IT-PROXY-18 |
| IT-FI-13 | agentgateway egress down (*Revised 2026-12-10*) | scale egress data plane to 0 | agent egress and inference via LLM routes fail closed (connection error to gateway); `echo-origin` and `stub-llm` record nothing; no direct egress (kagent policy); console unaffected | scale up → probes succeed without agent restart | ADR-003; AC-NFR-12 (cause) |
| IT-FI-14 | Edge gateway `adc-edge` down (*Revised 2026-12-10*) | scale the `adc-edge` data plane to 0 | webhooks, external endpoints and UI unreachable from outside; internal agent calls via `adc-inbound:8080` and in-cluster console API healthy; no state corruption | scale up → external traffic resumes without restarts | 04 §9.3 |
| IT-FI-15 | IdP down | toxiproxy reset on IdP after login | existing sessions continue to expiry; new login 503 `idpUnavailable`; bearer tokens accepted with cached JWKS ≤ 24 h; readiness unaffected; at **startup** with IdP down → not ready | IdP back → logins work | §6.4 IdP row; 04 C3 |
| IT-FI-16 | adc-controller down (*Revised 2026-12-10*) | scale to 0 | objects stay `Synced` (not `Ready`); routing table frozen at last generation (proxy keeps serving); new Workers get no inbound route; ArgoCD sync unaffected (VAP is in-process in the API server; optional webhook variant → sync errors) | scale up → `Ready`; table regenerated | §6.4 adc-controller row |
| IT-FI-17 | adc-console down (*Revised 2026-12-10*) | scale to 0 during agent-call and webhook traffic | webhooks 202 and agent calls succeed (proxy independent); Runtime Agents keep serving; only UI/API unavailable | console back → no recovery action needed | NFR-031; §6.4 adc-console row |
| IT-FI-18 | OTel collector down | toxiproxy timeout on OTLP | API latency p95 increase ≤ 10 %; bounded exporter queue; no request failures | collector back → export resumes | §6.4 collector row |
| IT-FI-19 | Console crash during save | SIGKILL `adc-console` between push and response (test hook) | client sees connection error; retry with same `Idempotency-Key` on the restarted replica: either replay not possible (per-replica cache, D-Q-08) → 409 `alreadyExists` or 409 `conflict`, never a second commit | git has exactly one commit for the change | AC-NFR-09 (cause); D-Q-08 |
| IT-FI-20 | Proxy replica loss (*Revised 2026-12-10*; was "Receiver replica loss") | delete one of two `adc-inbound-proxy` Pods under 20 req/s webhook + 20 req/s internal A2A load | ≥ 99 % success; no duplicate dispatch for retried deliveries on the surviving replica within the dedupe window (cross-replica duplicates documented, IT-PROXY-34); open SSE streams on the lost replica are cut | — | 04 C17 scaling |
| IT-FI-21 | Inbound Auth Proxy down (new) | scale `adc-inbound-proxy` to 0 | webhooks and internal/external agent calls fail (503 from `adc-edge` / connection refused internally); **no bypass**: direct calls to `adc-ingress`/kagent still denied (IT-PROXY-25); console, controller and egress unaffected; Connections `WebhookReady=Unknown` | scale up → serving within `Tc_reload`; table loaded from ConfigMap | 04 §6.4 proxy row; NFR-031 |
| IT-FI-22 | Stale routing table on one replica (new) | block the informer of one of two proxy replicas (toxiproxy on its API connection); add a Worker | stale replica 404s the new agent while the other serves it; `/readyz` of the stale replica reports the old generation/hash; Connection `WebhookReady=False` (hash mismatch) | unblock → both replicas on the same generation within `Tc_reload` | IT-RT-04; IT-RA-18 |
| IT-FI-23 | Status namespace unavailable (new) | deny `adc-controller` writes to `adc-status` (RBAC removed) or delete the namespace | runtime apply continues (I-35); status writes fail with metric `adc_status_writes_total{outcome="error"}` and controller warning; lifecycle shows `Synced` + stale/absent status → `Unknown`/`Syncing` per 04 §6.1; console reads unaffected | RBAC/namespace restored → status rewritten for all objects within one resync | 05 §2.4; 04 §6.4 |
| IT-FI-24 | Status ConfigMaps mass-deleted (new) | delete all ConfigMaps in `adc-status` | lifecycle `Syncing`/`Unknown` briefly; no runtime writes caused by the deletion (`runtimeSpecHash` recomputed equal) | all status ConfigMaps recreated within one resync | IT-CTRL-10 |
| IT-FI-25 | Reveal ExternalSecret never Ready (new) | ESO up but provider returns errors for the reveal key only | E16 503 `secretStoreUnavailable` after `secrets.reveal.timeout`; no leftovers after sweep; other Credential ops unaffected | — | IT-SW-12/22 |
| IT-FI-26 | LLM provider down (new) | toxiproxy reset on route → `stub-llm` | agent calls return the runtime's error through the proxy; LLM route 5xx metrics increase; no retry storms (≤ configured retries); console status unaffected | provider back → next request succeeds without restart | 06 §3.2; FR-053 |
| IT-FI-27 | Slow agent behind `adc-ingress` (new) | `stub-llm #script:delay 400` with sync call | proxy/`adc-ingress` timeouts as configured (proxy upstream timeout ≥ agentgateway route timeout); client receives 504 from the layer with the shortest timeout, recorded per layer; SSE keeps alive via upstream events | — | D-Q-15; SP-20 |

---

## 6. Spikes required before tests can be finalised

Each spike is a small, throw-away-but-recorded test suite in `test/spikes/<id>/` run on T3 against
the platform's versions (S6). Its **outcome** is (a) a recorded fixture or a confirmed bound used
by the dependent ITs and (b) an update of 04/06 (resolve the GAP/V item or switch to the
documented fallback). Spikes marked **blocking** must pass (or the fallback be chosen) before the
listed ITs can have fixed expected results. *Revised 2026-12-10:* SP-04, SP-09, SP-10 withdrawn
with the console invocation path; SP-22…SP-28 added; sources mapped to the 06 GAP-01…32 /
V-1…23 lists.

| Spike | Source item | Must prove (as test cases) | Blocks | Fallback if disproved |
|---|---|---|---|---|
| **SP-01** (blocking) | 06 GAP-07; 06 V-4, V-5 | (1) `apiKeyAuthentication` attached per HTTPRoute (via policy `targetRefs`) authenticates a key from the referenced Secret(s) → 200, any other key → 401; (2) the chosen Secret layout (06 §2.4: one Secret `adc-gwkeys-<c>` per Connection, one key per agent) is accepted — also test the fallback layout (label `secretSelector`, one Secret per agent) and record which works; (3) `sha256:`-hashed keys accepted; (4) adding/removing a key or label takes effect within a measured bound (sets `Tc_route`); (5) two routes with different key sets are independent; (6) the key header is removable before upstream (`RequestHeaderModifier`) | IT-EGW-06/07/11, IT-RAG-06/09, IT-CC (all T3) | CEL `authorization` on API-key metadata; per-Worker listener; Istio ambient (R-01) |
| **SP-02** (blocking) | 06 GAP-07; 06 V-3 | kagent EgressPolicy `authentication{header: X-ADC-Gateway-Token, prefix: ""}`: (1) request **with** placeholder value → header replaced with the Secret value; (2) request **without** the header → recorded behaviour (added or not); (3) request with a non-placeholder value → replaced or forwarded (security-relevant); (4) value change in the Secret propagates live | IT-EGW-15, IT-TEL-05, generated prompt section text (IT-PRS-01/10) | always-inject proxy sidecar; per-agent gateway listener |
| SP-03 (*Revised 2026-12-10*) | 06 GAP-17; 06 V-13 | Runtime Agent with `egressPolicyRefs` (gateway origin only) can reach its ModelConfig `baseUrl` (`<llmBaseUrl>/m/<m>` on `adc-egress`) with the per-Model gateway key; arbitrary origin denied; no extra EgressPolicy destination needed for the LLM route | IT-EGW-17, IT-LLM-01/11, IT-RAG-06/07 goldens | add the LLM route origin as an extra EgressPolicy destination |
| SP-04 | 06 GAP-11 | — | — | **Withdrawn (2026-12-10: no console push callbacks; GAP-11 is a caller concern)** |
| **SP-05** (blocking, *Revised 2026-12-10*) | 06 GAP-18; 06 V-9, V-10 | kagent trusted-proxy mode with the **proxy-issued** JWT: header (`inboundProxy.identity.header`), required claims (`sub`, `exp`, `iss`?, `aud`?), key distribution (`kid`, public key / JWKS), behaviour for unknown key; session ownership by `sub` (`GetTask` by another `sub` fails); A2A Service name/port behind `adc-ingress` | IT-IDF-02, IT-PROXY-17/23, `kagent-*-send.jsonl` | ServiceAccount TokenReview mode (per-caller ownership lost; D-Q-07 revisited) |
| SP-06 | 06 GAP-19 | agentgateway `backend.auth.aws` signs requests with a per-Connection credential from a materialised Secret (static keys and/or assumed role) for one read-only API (e.g. STS GetCallerIdentity) | IT-CC-12 | AWS connector manual/unsupported for MVP (AC-CAT-13 manual) |
| **SP-07** (blocking) | 06 GAP-20 | after updating a materialised Secret: (1) ModelConfig `status.secretHash` changes and the next inference uses the new gateway key without Agent restart; (2) EgressPolicy-injected gateway token updates live; (3) agentgateway `backend.auth` and `apiKeyAuthentication` pick up new Secret data; (4) the proxy picks up a rotated webhook Secret; measure bounds (sets `Tc_rotate`) | IT-ESO-05, IT-EGW-10/11, IT-LLM-10, IT-PROXY-10 | adapter bumps an Agent annotation to force a revision (R-09) |
| SP-08 (*Revised 2026-12-10*) | 06 GAP-21 | where token usage appears for the kagent harness (A2A task metadata vs GenAI metrics vs agentgateway LLM route telemetry) | IT-LLM-12, IT-TEL-08/15 token metric | derive from agentgateway LLM telemetry only |
| SP-09 | 06 GAP-16; V-8 | — | — | **Withdrawn (2026-12-10: no console SSE relay; GAP-16 and V-8 withdrawn)** |
| SP-10 | 06 GAP-22 | — | — | **Withdrawn (2026-12-10: no invocation history; GAP-22 withdrawn)** |
| **SP-11** (blocking, *Revised 2026-12-10*) | 06 GAP-23 | one agent call with an egress call yields one trace id across proxy span → `adc-ingress` span → kagent spans → LLM route span → egress route span → `traceparent` at `echo-origin` | IT-TEL-05/06 | correlate by `adc.*` baggage/log fields; document broken parentage |
| SP-12 | 06 GAP-24 | attribute carrying the agent name on kagent spans/logs | IT-TEL-05, dashboards | collector `transform` from resource attributes/pod labels |
| SP-13 | 06 GAP-25 | agentgateway tracing/access-log attribute names (route name, rule `sectionName`, status) | IT-EGW-16, IT-TEL-08 (`adc_egress_requests_total`) | derive from route name via `k8sattributes`/log parsing |
| SP-14 (*Revised 2026-12-10*) | 04 ASM-02, ASM-03 | ArgoCD `Application.status` fields used by ArgoStatusReader; `argocd.argoproj.io/refresh: normal` triggers refresh; per-resource status keyed by ConfigMap name `<kind>.<name>` | IT-ARGO-01, IT-OS-16, IT-GIT-14, IT-FI-05/06 | webhook-based refresh only |
| SP-15 (*Revised 2026-12-10*) | 04 ASM-04, ASM-05; 06 V-1 | ESO version fields: `force-sync` annotation, `target.template.data` with `b64enc`, `PushSecret` `deletionPolicy` (Delete and the never-delete variant), `remoteRef.version`, `remoteRef.property`; behaviour with Kubernetes-backed and fake providers | IT-ESO-02/05/07/08/11, IT-RA-04, IT-SW-04/13 | delete-and-recreate ExternalSecret for refresh; explicit remote delete by the CredentialStore |
| SP-16 (*Revised 2026-12-10*) | 06 V-2, V-6, V-12; GAP-15 | Service DNS/port created for Gateways `adc-egress` and `adc-ingress`; kind referenced by `policies.tls.caCertificateRefs`; ReferenceGrant needs for inbound routes → `adc-kagent-a2a` | IT-EGW-01/12, IT-RAG-32, goldens | set base URLs explicitly; CA via ConfigMap |
| SP-17 | 06 V-11 | effect of Agent delete/recreate (harness change) on existing Sessions and running tasks | IT-RAG-21, UI confirmation text | warn "sessions are lost" |
| SP-18 | 06 GAP-26; 06 V-15 (raised in §8 I-25) | editing a prompt-library ConfigMap included by an AgentTemplate triggers a new kagent revision (or is read per request) so FR-066 holds without touching the Agent | IT-RAG-26, AC-PROMPT-04 | adapter writes a content-hash annotation on the AgentTemplate |
| SP-19 | 06 GAP-13; 06 V-7 | query-parameter credential injection field in `backend.auth` | IT-EGW-09, IT-RA-07 | header injection only (MVP) |
| SP-20 (*Revised 2026-12-10*) | 04 ASM-09 (MVP profile, manual) | AWS API Gateway HTTP API integration timeout vs webhook dispatch and external agent calls through `adc-edge` | IT-FI-27; AC-INST-10 / D-Q-15 | ALB/NLB path for agent routes |
| SP-21 (*Revised 2026-12-10*) | 06 GAP-27; 06 V-14 | the kagent harness image contains `curl` and `git` (`00` §13.4) and a `stub-llm`-driven agent can (1) issue an HTTP request with `X-ADC-Gateway-Token` placeholder to the egress base URL with `curl` and (2) run `git clone/fetch/push` with `http.extraHeader` | IT-EGW-15, IT-PRS-01/10, all T3 egress/git tests, 08 AC-EGRESS/AC-GITREPO | Helm harness image override with the tools (IT-RAG-38) |
| **SP-22** (blocking, new) | 06 GAP-01; V-16, V-17, V-18 | against the **real** Anthropic API (one canary key, CI secret, manual-approval job): (1) `overrides.thinking: {type: adaptive}` and the `output_config` CEL merge are applied by agentgateway (`ai.routes` Messages); (2) kagent's default harness preserves thinking blocks with signatures across tool-use turns (no 400 from the provider); (3) Claude harness likewise; (4) streaming responses with thinking pass through the route | IT-LLM-03/07/09, IT-RAG-30, `test/fixtures/llm/*.jsonl` (strict-mode stub behaviour) | keep `runtime.kagent.reasoning.enabled=false` by default; Models show `ReasoningDisabledByPlatform` |
| **SP-23** (blocking, new) | 06 GAP-30; V-19 | inbound A2A via `adc-ingress` HTTPRoute + `URLRewrite` to `/agents/adc-runtime/<a>` on `adc-kagent-a2a`: `message/send`, `message/stream`, `tasks/get` work; agent card served and its `url` field (rewrite needed by the proxy?); SSE not buffered | IT-RAG-32, IT-PROXY-17…20 | proxy routes directly to kagent A2A Service (no `adc-ingress`) |
| SP-24 (new) | 06 GAP-29; V-23, V-1 | ESO with an external-provider-like store: PushSecret writing **one property** of an existing entry without touching other properties; never-delete policy leaves the entry on PushSecret deletion; reveal via short-lived ExternalSecret with `force-sync`; property → key mapping for the Kubernetes-backed store | IT-SW-17/19, IT-ESO-03/11/12/13 | existing entries read-only (writes 409) until supported by the provider |
| SP-25 (new) | 06 GAP-31 | a kro ResourceGraphDefinition or Crossplane Composition can compose the † runtime objects from a console CR, and the controller's `ComposesRuntimeObjects` switch avoids double ownership | IT-SWAP-07, IT-RA-20 | stay on ConfigMap backend (MVP); post-MVP item |
| SP-26 (new) | 06 GAP-32; V-20, V-21 | the VAP CEL for envelope rules works on the platform's Kubernetes version (ConfigMap `data` access, `oldObject` for kind immutability); ArgoCD applies ConfigMaps carrying controller finalizers without perpetual OutOfSync and prunes correctly | IT-ADM-12…16, IT-FI-07 | ArgoCD `ignoreDifferences` on `metadata.finalizers`; optional webhook for envelope rules |
| SP-27 (new) | 06 GAP-28 | default-template Skills/MCP tools that need egress (e.g. `stub-mcp`, `adc-test-skill`) reach their targets only through Connections or explicit Helm-provided egress | IT-RAG-34, IT-RAG-27 | document that default-template tools must be in-cluster |
| SP-28 (new) | 06 V-22; GAP-10 | the agentgateway field for per-route concurrency limits on inbound routes (`<a>-inbound-limits`) and its rejection status | IT-PROXY-26, IT-RAG-32 | rate limit (requests/min) instead of concurrency |

**GAP / V coverage.** Every open 06 item maps to a spike or a test:

| 06 item | Covered by |
|---|---|
| GAP-01 (thinking blocks) | SP-22; IT-LLM-07 |
| GAP-02 (Claude harness settings) | IT-RAG-03, IT-LLM-09 |
| GAP-03, GAP-04, GAP-09, GAP-14 (design decisions, no runtime unknown) | goldens IT-RAG-* (behaviour pinned) |
| GAP-05 (harness immutability) | IT-RA-11, IT-RAG-21; SP-17 |
| GAP-06 (webhook verification outside kagent) | IT-WV, IT-PROXY-01…16 |
| GAP-07 | SP-01, SP-02 |
| GAP-08 (branch enforcement) | withdrawn (`00` §13.9); reminder tested by IT-CC-03, IT-UI-18 |
| GAP-10 (concurrency limit) | SP-28; IT-PROXY-26 |
| GAP-11 (push notifications) | caller concern; IT-PROXY-19 (polling pass-through) |
| GAP-12 (redirects) | IT-EGW-14 |
| GAP-13 (query injection) | SP-19; IT-EGW-09 |
| GAP-15 (Gateway Service names) | SP-16 |
| GAP-16, GAP-22 | withdrawn (SP-09, SP-10 withdrawn) |
| GAP-17 | SP-03 |
| GAP-18 | SP-05; IT-PROXY-23/25 |
| GAP-19 | SP-06 |
| GAP-20 | SP-07 |
| GAP-21 | SP-08 |
| GAP-23, GAP-24, GAP-25 | SP-11, SP-12, SP-13 |
| GAP-26 | SP-18 |
| GAP-27 | SP-21 |
| GAP-28 | SP-27 |
| GAP-29 | SP-24 |
| GAP-30 | SP-23 |
| GAP-31 | SP-25 |
| GAP-32 | SP-26 |
| V-1 | SP-15, SP-24 |
| V-2, V-6, V-12 | SP-16 |
| V-3 | SP-02 |
| V-4, V-5 | SP-01 |
| V-7 | SP-19 |
| V-8 | withdrawn |
| V-9, V-10 | SP-05 |
| V-11 | SP-17 |
| V-13 | SP-03 |
| V-14 | SP-21 |
| V-15 | SP-18 |
| V-16, V-17, V-18 | SP-22 |
| V-19 | SP-23 |
| V-20, V-21 | SP-26 |
| V-22 | SP-28 |
| V-23 | SP-24 |

---

## 7. Traceability

### 7.1 Interface method → IT IDs

*Revised 2026-12-10:* rebuilt for 04 §4.2 as revised. Withdrawn interfaces (ClusterReader,
the former write-only interface's `Read`, RuntimeAdapter.RuntimeRef, RuntimeClient, InvocationService) are listed once
at the end with their withdrawn IT IDs.

| Interface.method (04 §4.2) | IT IDs |
|---|---|
| Authenticator.BeginLogin | IT-AUTHN-01/02/03 |
| Authenticator.CompleteLogin | IT-AUTHN-04/05/06; IT-FI-15 |
| Authenticator.Authenticate | IT-AUTHN-07/08/09/10/12; IT-PM-08; IT-FI-15 |
| Authenticator.Logout | IT-AUTHN-11 |
| PolicyEngine.AuthorizeChange (contains rules, harness override) | IT-PE-01…11/14…20; IT-PM-01…08/10; IT-OS-11; IT-CAT-07; IT-SWAP-02 |
| PolicyEngine.AuthorizeAction | IT-PE-12/13; IT-PM-01/09; IT-API-10/20/21 |
| PolicyEngine.AllowedActions | IT-PE-06/21; IT-PM-04; IT-UI-01…09/17 (via generated resources) |
| ObjectStore.Snapshot | IT-OS-01…04/20/22; IT-API-06/09 |
| ObjectStore.Mutate | IT-OS-05…15/19; IT-GIT-01…11/16; IT-API-05/13/15/20/26; IT-FI-01/02/19 |
| ObjectStore.Status | IT-OS-16/17/21; IT-GIT-13/14; IT-SWAP-05; IT-FI-05/10/23 |
| ObjectStore.Watch | IT-OS-18 |
| GitOpsWriter.Head | IT-GOW-01; IT-FI-03 |
| GitOpsWriter.Commit | IT-GOW-02…09/11/12/13; IT-GIT-03…08/15 |
| GitOpsWriter.ReadTree | IT-GOW-10 |
| ObjectCodec.Encode | IT-CODEC-01/02/03/10; IT-GOW-05; IT-GIT-01/02; IT-SWAP-02 |
| ObjectCodec.Decode / DecodeLive | IT-CODEC-03…07/11; IT-OS-19; IT-CTRL-08; IT-SWAP-02 |
| ObjectCodec.Path | IT-CODEC-08; IT-SWAP-02/03 |
| ObjectCodec.Schema / SupportedSchemaVersions | IT-CODEC-09; IT-ADM-06 (webhook variant) |
| StorageBackend.Get / List | IT-SB-01/02/03/07; IT-OS-16/17 |
| StorageBackend.Watch | IT-SB-04; IT-CTRL-01 |
| StorageBackend.Capabilities | IT-SB-05; IT-RA-20; IT-SWAP-01/07 |
| StorageBackend.RequiredClusterObjects | IT-SB-06 |
| StorageBackend.Name / selection | IT-SB-08; IT-SWAP-03 |
| StatusStore.PutStatus | IT-SS-01…04/07/09/10; IT-CTRL-04/09/10; IT-FI-23/24 |
| StatusStore.GetStatus | IT-SS-05; IT-OS-16/21 |
| StatusStore.DeleteStatus | IT-SS-06/08; IT-RAG-18 |
| ArgoStatusReader.ArgoApplication | IT-ARGO-01/05; IT-GIT-14; SP-14 |
| ArgoStatusReader.RequestRefresh | IT-ARGO-02/03; IT-FI-06 |
| ArgoStatusReader.HasSynced | IT-ARGO-04; IT-OS-17 |
| CredentialStore.Put (managed, existing, overwrite guard, pinned) | IT-SW-02…08/14…17/21; IT-ESO-01/02/03/05/13; IT-API-11/13/14/20/26/27 |
| CredentialStore.Generate | IT-SW-09/10/11/16; IT-API-15/28; IT-ESO-06 |
| CredentialStore.Reveal | IT-SW-12/19/20/22; IT-API-10/21; IT-ESO-03/12; IT-AUD-03; IT-FI-08/25 |
| CredentialStore.Meta | IT-SW-12/16/18 |
| CredentialStore.Delete | IT-SW-13; IT-ESO-08/09/11; IT-API-13; IT-FI-04 |
| CredentialStore.WriteSystemValue / DeleteSystemValue | IT-SW-21; IT-RA-21; IT-ESO-14; IT-RAG-37; IT-LLM-10 |
| PromptRenderer.Render | IT-PR-01…07; IT-PRS-01…11 |
| RuntimeAdapter.Capabilities (incl. `MaxDistinctPromptRefs`, reasoning) | IT-RA-01; IT-PRS-05; IT-RAG-38 |
| RuntimeAdapter.ApplyCredential | IT-RA-02/03; IT-ESO-01/07; IT-RAG-14 |
| RuntimeAdapter.RefreshCredential | IT-RA-04; IT-ESO-05; IT-EGW-10 |
| RuntimeAdapter.ApplyModel (ModelConfig + LLM route + gateway key) | IT-RA-05/21/22; IT-RAG-01/02/03/30/31/37; IT-LLM-01…12 |
| RuntimeAdapter.ApplyPrompt | IT-RA-06; IT-RAG-04/26 |
| RuntimeAdapter.ApplyConnection | IT-RA-07/08; IT-RAG-09…14; IT-CC-01…13; IT-EGW-01…14 |
| RuntimeAdapter.ApplyWorker (incl. default-template merge, inbound routes) | IT-RA-09/10/11/19; IT-RAG-05…08/15/17/19/21/25/32/34/35/36/38; IT-EGW-07 |
| RuntimeAdapter.ApplyInbound | IT-RA-17/18/22; IT-RAG-33; IT-CTRL-11; IT-RT-01 |
| RuntimeAdapter.DefaultTemplates | IT-RA-19; IT-API-23; IT-RAG-34…36 |
| RuntimeAdapter.Delete | IT-RA-12; IT-RAG-18 |
| RuntimeAdapter.SetupWatches | IT-RA-14; IT-RAG-22/35 |
| ConnectorCatalog.List | IT-CAT-01/08 |
| ConnectorCatalog.Get | IT-CAT-02 |
| ConnectorCatalog.Instantiate | IT-CAT-03…07; IT-CC-01…13 |
| WebhookVerifier.Verify (C17) | IT-WV-01…07; IT-PROXY-02…04/10/15 |
| RouteTable load (C17) | IT-RT-01…08; IT-PROXY-11/24/28/29; IT-FI-22 |
| CallerAuthenticator.Authenticate | IT-CAUTH-01…06; IT-PROXY-21/36 |
| IdentityForwarder.Forward | IT-IDF-01…06; IT-PROXY-23 |
| EndpointResolver.New / AgentEndpoints / WebhookURL / AgentPathPrefix | IT-EP-01…08; IT-API-15/22/25; IT-CTRL-13; IT-UI-16 |
| AuditLogger.Record | IT-AUD-01…06; IT-API-10/19; IT-PM-01 |
| (non-interface) Admission C8 (VAP + optional webhook) | IT-ADM-01…16 |
| (non-interface) Controller core C6 | IT-CTRL-01…13 |
| (non-interface) Inbound Auth Proxy C17 end to end | IT-PROXY-01…36; IT-FI-20/21/22 |
| (non-interface) Storage modularity | IT-SWAP-01…07 |
| (non-interface) Telemetry C15 | IT-TEL-01, 03…06, 08…17 |
| (non-interface) UI C1 | IT-UI-01…12, 14…21 |
| *Withdrawn:* ClusterReader.* | IT-CR-01…05 (re-homed: IT-SB-01/02, IT-ARGO-01/02/03) |
| *Withdrawn:* former `Read` of the write-only interface (→ CredentialStore.Reveal), `*ExternallyManagedError` | IT-SW-01 |
| *Withdrawn:* RuntimeAdapter.RuntimeRef | IT-RA-13 |
| *Withdrawn:* RuntimeClient.* | IT-RC-01…16 |
| *Withdrawn:* InvocationService.* | IT-INV-01…14; IT-A2A-01…15; IT-TEL-02/07; IT-UI-13 |
| *Withdrawn:* Webhook Receiver C11 | IT-WR-01…16 (re-homed: IT-PROXY-01…16) |

### 7.2 FR / NFR not (fully) covered at system level (08) → IT IDs

| Spec ID | Why 08 does not cover it | IT IDs |
|---|---|---|
| FR-042 (value write-only for those who cannot see) | vacuous under the matrix | IT-PE-12, IT-PE-13 (property `WriteValue ⇒ RevealValue`) |
| FR-098 replay window (optional) | not tested at system level | IT-WV-04, IT-PROXY-03, IT-PROXY-04 |
| FR-113 branch rules | not enforced by decision (`00` §13.9) | IT-CC-03, IT-PRS-08/11, IT-RAG-12, IT-UI-18 (convention and reminder only) |
| FR-114 (workspaces) | future | none (IT-RA-01 asserts `workspaces` not advertised) |
| FR-121 (template upgrades) | manual only | IT-CC-13 (automated) |
| FR-137 (modular storage backend) | system level covers only the ConfigMap backend (AC-NEUT-06) | IT-SWAP-01…07, IT-SB-08 |
| FR-088 / Q-31 (caller authentication on the call path) | external scheme not configured in MVP | IT-CAUTH-01…06, IT-PROXY-21/36 (parameterised on Q-31) |
| FR-054 for non-Anthropic providers | MVP Models are Anthropic only | IT-RA-22 (mapping table), IT-RA-05 (`*UnsupportedError` for unmappable providers) |
| NFR-007 (central policy module, matrix tests) | inspection only | IT-PE-01…21, IT-PM-01 coverage assertion |
| NFR-011 (runtime translation confined to adapter) | inspection only | IT-RAG-29, IT-API-08, IT-UI-15 + depguard rule (packages outside `pkg/runtime/kagent` must not import kagent/agentgateway types) |
| NFR-012 (new runtime = new adapter) | inspection proxy | `contracttest` suite run against an in-memory `fakeadapter`; IT-CTRL-01…13 pass unchanged with it |
| NFR-060 (data-driven catalog) | inspection only | IT-CAT-08 |
| NFR-043 (streaming overhead) | **withdrawn with the console invocation path** | none (proxy overhead bound in IT-PROXY-18) |
| UC-5 2b (push-rights probe, proposed) | not tested | none (no defined outcome) |

Note: FR/NFR fully covered by 08 are traced there; this document adds lower-level cause tests
for many of them (column "Traces-to" of §2–§5).

### 7.3 Endpoints → IT IDs

| Endpoint (04 §4.3 / §4.4) | IT IDs |
|---|---|
| E1 login/callback/logout | IT-AUTHN-01…06/11 |
| E2 `/api/v1/config` | IT-API-25 |
| E3–E8 object CRUD | IT-PM-01; IT-API-02…09/12/16/17/29; IT-GIT-01…10 |
| E4 Credential create (with value, overwrite guard) | IT-API-13/14/26; IT-FI-04 |
| E11 flags | IT-PM-05; IT-GIT-05 |
| E12–E17 Credential value ops | IT-PM-09; IT-API-10/11/20/21/27/28; IT-ESO-03/05/12; IT-AUD-03 |
| E18/E19 prompt preview/rendered | IT-PRS-01…09; IT-CTRL-04 |
| E20–E24 invocations | **withdrawn** — absence: IT-API-24 |
| E25–E27 catalog | IT-CAT-01…08; IT-CC-01…13 |
| E28 system status | IT-FI-01/05 |
| E31 webhooks (console) | **withdrawn** → P1 — absence: IT-API-24 |
| E32 A2A push callback | **withdrawn** — absence: IT-API-24 |
| E33 git push hook | IT-GIT-12 |
| E34 health/readiness | IT-OS-01; IT-SB-01 |
| E37 Worker endpoints | IT-API-16/22; IT-PM-11; IT-EP-08; IT-UI-16; IT-FI-10 |
| E38 runtime profiles | IT-API-23; IT-RA-19; IT-UI-17 |
| P1 webhooks (proxy, external listener) | IT-PROXY-01…16/22/35; IT-WV-06 |
| P2 agent A2A (internal/external) | IT-PROXY-17…19/21/23/24/26/27/36; IT-CAUTH; IT-IDF |
| P3 agent card | IT-PROXY-20 |
| P4 proxy health/readiness | IT-PROXY-13; IT-RT-04; IT-FI-22 |

### 7.4 Decisions of 2026-12-10 (`00` §13) → IT IDs

| Decision | IT IDs |
|---|---|
| §13.1 kagent multi-provider harness default; override admin-only | IT-PE-09/17; IT-PM-10; IT-RA-01/11; IT-RAG-21/38; IT-UI-17 |
| §13.2 MCP/Skills via default AgentTemplate, read-only in the console | IT-RA-19; IT-RAG-34…36; IT-API-23; IT-UI-17; SP-27 |
| §13.3 reasoning = adaptive thinking + `output_config.effort` behind a Helm flag | IT-RA-22; IT-RAG-02/30; IT-LLM-03…09; IT-UI-19; SP-22 |
| §13.4 `curl` and `git` in the harness | IT-PRS-10; SP-21 |
| §13.5 contains relations | IT-PE-02/03/07/10/11/16/18…21; IT-PM-02/06; IT-UI-07 |
| §13.6 console setup-only; proxy → agentgateway → agent | IT-API-24; IT-UI-21; IT-PROXY-*; IT-RT; IT-CAUTH; IT-IDF; withdrawn IT-RC/IT-INV/IT-A2A/IT-WR |
| §13.7 endpoint URLs `<base>/<worker>-<model>` | IT-EP-01…08; IT-API-22; IT-UI-16 |
| §13.8 Credentials read/write incl. existing entries via ESO | IT-SW-12/16…22; IT-ESO-03/11…13; IT-API-20/21/26…29; SP-24 |
| §13.9 branch rules not enforced | IT-CC-03; IT-RAG-12; IT-PRS-11; IT-UI-18 |
| §13.10 webhook 404 vs 401 accepted | IT-PROXY-05 |
| §13.11 ConfigMap storage behind a modular backend | IT-CODEC; IT-SB; IT-SS; IT-ARGO; IT-SWAP; IT-ADM-12…16; IT-GIT-01/02/16 |
| Public edge Gateway `adc-edge` | IT-PROXY-30; IT-FI-14; IT-TEL-06/08 |

---

## 8. Issues found

Issues I-1…I-31 were resolved in the earlier consistency pass; their resolutions stand except
where marked *Withdrawn* or *Moved* below. Issues I-32…I-45 are raised by this revision against
the 2026-12-10 documents; I-32…I-41, I-43 and I-44 were resolved by document edits in the final
pass (2026-12-10), I-42 and I-45 remain open product decisions (`09` group A). Tests that depend on
open items are parameterised or assert the proposed
behaviour stated here. Remaining runtime uncertainties are spikes (§6); product-owner decisions
are in `09-open-questions.md`.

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
| I-10 | Connector IDs `<category>/<name>`, integer version (05); Helm keys `catalog.enabled`/`catalog.extraTemplatesConfigMap` (04); 05 updated. | RESOLVED |
| I-11 | Webhook message from `Connection.spec.inbound.payload` (05/06); now implemented by C17. | RESOLVED (moved to C17) |
| I-12 | `inv_…` id and state `InputRequired` in 06 §7. | Withdrawn (2026-12-10: no invocation ids) |
| I-13 | Admission: VAP for envelope/writer rules; optional webhook for spec validation and DM-INV-05. | RESOLVED (revised 2026-12-10) |
| I-14 | `flags` mirrors `spec.permissions`; conflicting write → 422 (04 §4.3.1). | RESOLVED |
| I-15 | Reasoning status = `SettingsApplied=False, ReasoningDisabledByPlatform` when the Helm flag is off. | RESOLVED (revised 2026-12-10) |
| I-16 | Commit subjects use lowercase kind (04 §5 changed to 05 §8.3). | RESOLVED |
| I-17 | 04 §4.1 adds `*CSRFError`, `*AuditWriteError`; `CompleteLogin` → `*UnauthenticatedError{loginFailed}`; caller-input precondition violations → `*ValidationError`. | RESOLVED |
| I-18 | PolicyEngine precondition violation → `Allowed=false` (04 §4.2.2). | RESOLVED |
| I-19 | `CredentialStore.Put` replay semantics defined (read-back compare) (04 §4.2.6). | RESOLVED |
| I-20 | Commit scan covers raw, base64, base64url, hex, URL-encoded (04 §4.2.4). | RESOLVED |
| I-21 | Webhook path `<webhookExternalURL>/<connection>/<webhookId>`, served by C17 behind `adc-edge`. | RESOLVED (moved to C17) |
| I-22 | Duplicate delivery → 202 with original task id; rate limit counts failures only (C17, proposed). | RESOLVED (moved to C17; proposed) |
| I-23 | One Helm schema: 04 keys, 06 values (`runtime.egressGateway.*`, `harnessProfiles.<p>.{harness,family}`); 06 §9 updated. | RESOLVED |
| I-24 | Prompt ConfigMaps only while referenced (04 PromptSync aligned to 06). | RESOLVED |
| I-25 | Added as 06 GAP-26 / V-15; spike SP-18 remains. | RESOLVED (spike open) |
| I-26 | GAP IDs are canonical in 06 (`GAP-01`…`GAP-32`); this plan uses the 06 IDs. | RESOLVED |
| I-27 | FR-112 now gives `ro-api` API-usage instructions only (proposed, Q-23); 06 §3.5 generates no `git.<c>` for `ro-api`. | RESOLVED |
| I-28 | FR-072 and DM-INV-05 check collisions on Worker save only. | RESOLVED |
| I-29 | `Deleting`/`Unknown` added to FR-134, 02 §8, 05 §2.4 (proposed, Q-16). | RESOLVED |
| I-30 | Gateway tokens and per-Model gateway keys written by the CredentialStore library linked into `adc-controller` (`WriteSystemValue`); RBAC in 04 §7.5. | RESOLVED (revised 2026-12-10) |
| I-31 | `adc-controller` may manage adapter-labelled ExternalSecrets in `adc-system` (04 §7.5). | RESOLVED |
| I-32 | 04 D-Q-24 cited UI requirement "UI-20", which 02 lacked. | RESOLVED — 02 UI-20 added (overwrite confirmation for existing entries); IT-UI-20 cites it. |
| I-33 | E4 for an `existing` Credential with a value but without `overwriteExisting` has no specified status/code in 04 §4.3.5. | RESOLVED — 409 `existingEntryOverwriteRequired` (04 §4.1 `*OverwriteRequiredError`, §4.3.3, §4.3.5); IT-API-26 updated. |
| I-34 | The proxy's 401 for external agent calls uses code `externalAgentAuthNotConfigured`, but the P1/P2 problem body is restricted to `type,title,status,traceId` and the code is not in the 04 §4.3.3 enum; webhook 202 body field name (`taskId`) not fixed in 04 §4.4. | RESOLVED — 04 §4.3.5 "Proxy error model": problems identified by `type` URI `…/problems/proxy/<name>` (incl. `externalAgentAuthNotConfigured`), 202 body `{taskId, traceId}`. |
| I-35 | Behaviour when status writes fail (status namespace unavailable) is not specified. | RESOLVED — 04 §6.4 row "Status namespace" and §4.2.5 `PutStatus`: runtime apply continues, status degraded, metric + warning. |
| I-36 | `StatusStore.GetStatus` representation of "absent" is not defined (05 §10.1). | RESOLVED — `(nil, nil)` (04 §4.2.5, 05 §10.1 comment). |
| I-37 | Namespace of reveal ExternalSecrets (`adc-secrets` assumed) is listed as open in 04 I-13. | RESOLVED — `adc-secrets` (04 I-13 closed; 06 §1.1, §3.1.1). |
| I-38 | Component C5 was named "Credential Store" in 04 but by its former name in parts of 03/05 (04 I-16). | RESOLVED — `CredentialStore` in all documents (this plan included); suite ID IT-SW kept for ID stability. |
| I-39 | Routing-table ConfigMap key `routes.yaml` is "proposed" (04 I-17). | RESOLVED (proposed format) — `routes.yaml` kept as proposed (04 I-17, D-Q-26). |
| I-40 | 08 `stub-llm` has no thinking-block mode; IT-LLM-03/07 need `#mode:thinking-strict` (signature round-trip check). | RESOLVED — 08 §3.3 `stub-llm` thinking-block mode `#mode:thinking-strict`. |
| I-41 | T3 needs an ESO store that supports PushSecret and per-property writes to emulate an external provider (`ext-fake`); ESO's fake provider does not support PushSecret property semantics fully. | RESOLVED — store requirement stated in §3.3 (IT-ESO) and 08 §3.1; `ext-fake` = second Kubernetes-backed store (A7-2); provider behaviour still verified by SP-24. |
| I-42 | E38 and the Worker form expose harness/default-template details (MCP tools, Skills) whose names may be runtime-specific; NFR-010 neutrality scope for E38 is not stated. IT-UI-15 exempts the E38 detail. | OPEN — product decision (09 group A). |
| I-43 | `Mutation.Verb` has no `rotate`/`writeValue`; commit verb for value writes is ambiguous between 04 §4.2.4 and 05 §8.3. | RESOLVED — verbs `write-value` (E13/E14) and `rotate` (E15) in 05 §8.3 and 04 `Mutation.Verb`; IT-GIT-04 updated. |
| I-44 | 04 §7.5 relies on admission policies (annotation-only patch of the ArgoCD Application by `adc-console`; name restrictions for `adc-console` Secrets in `adc-secrets`) that 05 §2.5 does not specify. | RESOLVED — 05 §2.5 "Additional guard policies" (`adc-console-secrets`, `adc-controller-secrets`, `adc-controller-system`, `adc-console-argo-refresh`, `adc-status-writer`). |
| I-45 | Q-31 (caller authentication on the internal listener; external scheme) is open; IT-CAUTH-01/03 and IT-PROXY-21/36 test the proposed defaults (header identity, external deny-all). | OPEN — product decision (Q-31; 09 group A). |

---

## 9. Assumptions

| ID | Assumption |
|---|---|
| A7-1 | kind can run the platform's pinned kagent, agentgateway (three Gateways `adc-edge`, `adc-ingress`, `adc-egress`), ESO and ArgoCD versions on a CI runner (8 vCPU, 16 GiB); otherwise S4/S5 move to a long-lived test cluster with per-run namespaces. |
| A7-2 | A second Kubernetes-backed ClusterSecretStore (`ext-fake`) is an acceptable stand-in for an external provider for `existing` entries, PushSecret writes and reveals (I-41); no named external secret provider is needed at component level. |
| A7-3 | `stub-llm` (08 §3.3), extended with a strict thinking mode, can be used behind the per-Model LLM route as an Anthropic-compatible endpoint in T3; the real Anthropic API is used only in SP-22. |
| A7-4 | Test-only RBAC may let the `probe` Pod read gateway-token and per-Model gateway-key Secrets in T3 (never shipped in the chart). |
| A7-5 | kagent and agentgateway CRD manifests for envtest are vendored from the pinned platform versions (`test/crds/<component>/<version>/`); a version bump re-runs S2 and S6. |
| A7-6 | Gitea branch protection and push-webhook semantics are close enough to GitHub for component tests; GitHub-specific behaviour is covered by 08. |
| A7-7 | The T3 kind cluster uses Calico (NetworkPolicy enforcement) so proxy-bypass tests (IT-PROXY-25, IT-FI-21) are meaningful. |
| A7-8 | The test-only `crdfake` storage backend is never shipped and exists only to prove modularity (IT-SWAP); a production `crd` backend will reuse the same contract suites. |
| A7-9 | The Inbound Auth Proxy is built by this project (Q-30 proposal) as a separate binary `adc-inbound-proxy`; if a platform component is chosen instead, IT-RT/IT-CAUTH/IT-IDF become configuration tests and IT-PROXY keeps its black-box rows. |
| A7-10 | The envtest API server version supports ValidatingAdmissionPolicy (GA) with the CEL functions used by C8 (SP-26). |
