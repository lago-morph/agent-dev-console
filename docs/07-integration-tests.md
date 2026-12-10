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
(IT-RT, IT-CAUTH, IT-IDF). The SecretWriter suite (IT-SW) now tests the **CredentialStore** (reads
and writes, incl. existing provider entries). New golden tests cover the ConfigMap envelope, the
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
| **Total** | | | **626** | **71** | **182** (+ 98 revised in place) | **555** |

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
| **T3 kind** | kind (single node, Kubernetes version pinned to the platform's) with a **NetworkPolicy-enforcing CNI** (Calico; ASM-14) and **real**: kagent (version under test, `adc-runtime` watched, `trusted-proxy` mode), agentgateway with three Gateways — **`adc-edge`** (public edge, routes to `adc-console` and `adc-inbound:8081`), **`adc-ingress`** (behind the proxy, `AgentgatewayBackend adc-kagent-a2a`) and **`adc-egress`** (listeners `http` 8080 and `llm` 8081) — ESO with two stores — a **Kubernetes-backed ClusterSecretStore** (`adc-store`, "k8s Secret never saved to git") and a **PushSecret-capable fake provider** store (`ext-fake`, standing in for a remote provider with pre-existing entries; A7-2) — ArgoCD (Application `adc-objects`, automated prune/selfHeal, AppProject restricted to ConfigMaps in `adc-objects`), **Gitea** as local git server (HTTP, branch protection, push webhooks; a bare repo over `git http-backend` is the fallback), OpenTelemetry Collector (config of 04 §8.6 plus a **file exporter** for all signals used for assertions and canary scans; Tempo/Loki/Prometheus single-binary optional), **Dex** (or `mock-oidc` as a Pod) as IdP with users `alice` (group `adc-admins`), `bob`, `carol`; **toxiproxy** in front of git, IdP, the Kubernetes API (console side), `adc-ingress` (proxy side), kagent A2A, `stub-llm` (LLM-route side) and the OTLP endpoint for fault injection. Stubs from 08 §3.3 reused unchanged: **`echo-origin`**, **`stub-llm`** (+ the thinking-block extension of §4, I-41), **`hook-sender`**, **`a2a-caller`**, **`stub-mcp`**, **`adc-test-skill`**. The console Helm chart (incl. sub-chart `adc-inbound-proxy`) installed with `test/fixtures/helm/values-kind.yaml` | ~ 7 min cluster + platform (cached images, `kind load`); console install ~ 60 s | Real traffic: agentgateway egress and LLM routes, the inbound path (`adc-edge` → proxy → `adc-ingress` → kagent A2A), ESO materialisation/PushSecret/reveal, ArgoCD sync of ConfigMaps, trace continuity, fault injection, spikes |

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
