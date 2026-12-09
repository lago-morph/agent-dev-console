# 07 — Component Integration Test Plan

Status: draft for review. Authoritative inputs: `00-inputs.md`. Terminology: `01-glossary.md`
(used exactly). Requirement IDs (UC, FR, NFR, UI, Q): `02-spec.md`. ADRs: `03-architecture-decisions.md`.
Components (C1…C16), Go interfaces (§4.2), REST endpoints (E1…E36), GAP/ASM/D-Q IDs:
`04-detailed-design.md` (primary input). CRD schemas and invariants (DM-INV-nn): `05-data-model.md`.
Runtime mapping, generated object names, runtime GAPs (written here as **06/GAP-n**) and
verification items (**V-n**): `06-runtime-mapping.md` (still in progress; this plan follows the
version of 2026-12-09 and must be re-baselined when 06 is final). System-level acceptance
criteria (AC-…): `08-acceptance-criteria.md`. Secret providers are never named; the generic
term is **secret/ESO**. kagent, agentgateway, ArgoCD, ESO and the cluster are provided by the
platform; they are exercised here only as neighbours of console components.

This plan **does not repeat** system ACs. Where a component test checks a lower-level cause of a
system behaviour it cites the AC in "Traces-to"; the AC remains the acceptance evidence.

---

## Table of contents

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

## 1. Test strategy

### 1.1 Pyramid and what belongs where

| Level | Scope | Neighbours | Examples | Owner / gate |
|---|---|---|---|---|
| **Unit (T0)** | One pure function or type; no I/O, no goroutines across packages | none (table data only) | PolicyEngine decision table and property tests; PromptRenderer pure rendering; name/size/rule validators (DM-INV-01/02/17/19/20); WebhookVerifier HMAC; lifecycle-state algorithm (04 §6.1) over synthetic inputs; association diff (04 §4.2.2 step 3); invocation-ID codec; Problem mapping of typed errors | Every push; ≥ 90 % line coverage on `pkg/authz`, `pkg/prompt`, `pkg/webhook`, `pkg/objectstore/lifecycle` |
| **Component integration (T1–T3, this document)** | One console component (or a small group behind one interface) against **real or emulated** neighbours | real git server, envtest API server, real kagent/agentgateway/ESO/ArgoCD in kind, stubs | GitOpsWriter against a real git smart-HTTP server; SecretWriter against envtest + ESO CRDs; Runtime Adapter golden output in envtest and accepted by real kagent; agentgateway traffic with `echo-origin`; RuntimeClient against real kagent A2A | Per PR (T1/T2), merge queue + nightly (T3) |
| **System (08)** | Whole Helm release, black-box via UI/API/git/cluster/telemetry | full platform + real IdP/GitHub/Anthropic | AC-… | Release candidate |

Rules:

* A behaviour is tested at the **lowest** level that can observe it. A component test exists only
  if (a) the neighbour's real behaviour matters (protocol, schema, timing, concurrency), or (b) the
  interface contract (pre/postconditions, typed errors, idempotency, concurrency) must be
  pinned before neighbours are built.
* Contract tests (§2) run against the **real implementation** of the interface. Where the same
  interface is also used by callers through a fake (e.g. `fake.RuntimeClient` in API tests), the
  fake must pass the same contract suite (shared `contracttest` package, run with both
  implementations) so fakes cannot drift.
* Every typed error of 04 §4.1 is asserted with `errors.As` **and** at the HTTP boundary as the
  RFC 7807 `code`/status of 04 §4.3.3 (one mapping table test, IT-API-01).
* No test depends on wall-clock sleeps: fake clocks (`k8s.io/utils/clock/testing`) at T0/T1;
  `Eventually` with explicit bounds at T2/T3 (bounds in §1.5).

### 1.2 Harness tiers

| Tier | Contents | Start-up | Used for |
|---|---|---|---|
| **T1 in-process with fakes** | Go test process hosting the component(s) under test; neighbours as fakes: **`git-http`** (bare repo served by `git http-backend` via `httptest`, with fault hooks: reject push, stall, drop connection after receive-pack, inject concurrent commit), **`mock-oidc`** (in-process OIDC provider: discovery, JWKS with rotating keys, configurable claims/groups, outage switch), **`fake-a2a`** (A2A 1.0 JSON-RPC + SSE server; scripted tasks: complete, stream n events, delay, fail, busy-session, push callback with/without Ed25519 JWT), controller-runtime **fake client** only for pure wiring tests, `tracetest.SpanRecorder` + `sdkmetric.ManualReader` + slog capture handler for telemetry, fake clock | < 1 s per package | Contract tests of C3, C4 (GitOpsWriter, ObjectStore), C9, C10, C11, C12, C13, C14; API pipeline with PolicyEngine |
| **T2 envtest** | `sigs.k8s.io/controller-runtime/pkg/envtest` kube-apiserver + etcd (Kubernetes ≥ 1.30 so ValidatingAdmissionPolicy is GA). Installed CRDs: console CRDs (`console.adc.dev/v1alpha1`, generated from 05), kagent `api.kagent.dev/v1alpha3` (Agent, AgentTemplate, ModelConfig, EgressPolicy, Harness), agentgateway `agentgateway.dev/v1alpha1` (AgentgatewayBackend, AgentgatewayPolicy) + Gateway API v1 (Gateway, HTTPRoute), ESO `external-secrets.io/v1` (ExternalSecret, ClusterSecretStore, SecretStore, PushSecret), ArgoCD `argoproj.io/v1alpha1` Application. **No foreign controllers**: status of foreign objects is written by the test from fixtures (`test/fixtures/runtime-status/**`). Helm-rendered VAPs + bindings applied; the admission webhook served from the test process (`envtest.WebhookInstallOptions`). Namespaces `adc-system`, `adc-objects`, `adc-secrets`, `adc-runtime`, `adc-egress`. Impersonation users/SAs for RBAC and writer-identity tests | ~ 8 s per suite (shared per package) | C4 ClusterReader, C5 SecretWriter, C6 controller core, C7 Runtime Adapter golden tests, C8 admission, RBAC (SubjectAccessReview against Helm-rendered Roles) |
| **T3 kind** | kind (single node, Kubernetes version pinned to the platform's) with **real**: kagent (version under test, `adc-runtime` watched, push `allowHttp`/`allowPrivateNetworks` per SP-04), agentgateway (ingress `adc-ingress` + egress `adc-egress` Gateways), ESO with two stores — a **Kubernetes-backed ClusterSecretStore** (`adc-store`, "k8s Secret never saved to git") and an **ESO fake-provider** store (`ext-fake`, for `source.mode: external`) — ArgoCD (Application `adc-objects`, automated prune/selfHeal), **Gitea** as local git server (HTTP, branch protection, push webhooks; a bare repo over `git http-backend` is the fallback), OpenTelemetry Collector (config of 04 §8.6 plus a **file exporter** for all signals used for assertions and canary scans; Tempo/Loki/Prometheus single-binary optional), **Dex** (or `mock-oidc` as a Pod) as IdP with users `alice` (group `adc-admins`), `bob`, `carol`; **toxiproxy** in front of git, IdP, kagent A2A, Kubernetes API (console side) and the OTLP endpoint for fault injection. Stubs from 08 §3.3 reused unchanged: **`echo-origin`**, **`stub-llm`**, **`hook-sender`**. The console Helm chart installed with `test/fixtures/helm/values-kind.yaml` | ~ 6 min cluster + platform (cached images, `kind load`); console install ~ 60 s | Real traffic: agentgateway egress, kagent A2A, ESO materialisation, ArgoCD sync, Webhook Receiver through ingress, trace continuity, fault injection, spikes |

Differences from the 08 system environment: Gitea instead of GitHub; Dex/mock-oidc instead of
the real IdP; `stub-llm` only (no Anthropic); no AWS API Gateway/Cloudflare edge; ESO stores
limited to the Kubernetes-backed and fake providers.

### 1.3 Tooling

| Concern | Tool |
|---|---|
| Go tests | `go test` + **testify** (`require`/`assert`) for T0–T2; **Ginkgo v2/Gomega** for T3 suites (`Eventually`, ordered containers, labels `tier:t3`, `suite:egress`, …); `go test -race` on T1/T2; `go.uber.org/goleak` in T1 packages with goroutines (streams, informers) |
| Property / fuzz | `testing/quick` or `pgregory.net/rapid` (PolicyEngine, renderer, verifier); native Go fuzzing (`FuzzAuthorizeChange`, `FuzzVerify`, `FuzzRender`, `FuzzDecodeWorker`) with corpus in `test/fixtures/fuzz/**` |
| Kubernetes | `controller-runtime/pkg/envtest` + `setup-envtest` (pinned binaries); `sigs.k8s.io/e2e-framework` or plain client-go for T3; `kind` CLI + `test/kind/cluster.yaml` |
| Containers in T1/T2 (optional) | **testcontainers-go** for Gitea and Dex when the in-process fakes are insufficient (e.g. branch protection) |
| Golden files | `-update` flag (`go test ./pkg/runtime/kagent/... -update`), canonical YAML (sorted keys, normalised `change-id`, timestamps, generated tokens replaced by `<redacted:token>`), `github.com/google/go-cmp` diffs |
| HTTP fault injection | toxiproxy (latency, timeout, reset_peer, bandwidth); `git-http` fault hooks; Kubernetes `NetworkPolicy` and `kubectl scale` |
| Telemetry assertions | OTel `tracetest`/`metricdata` (T1); collector file exporter JSON parsed by `test/telemetry` helpers (T3) |
| Secret hygiene | `test/canary` scanner: canaries `CANARY-<name>-<32 hex>` (08 §2.3) in raw, base64, base64url, hex, URL-encoded; scans git (all blobs + commit messages), logs, telemetry export, events, API responses |
| UI component tests | **Playwright Component Testing** (`@playwright/experimental-ct-react`) with **MSW** handlers generated from `api/openapi.yaml` examples; **Vitest** + Testing Library for hooks/reducers; `@axe-core/playwright` |
| API contract | OpenAPI 3.1 validation of every T1 API response with `kin-openapi` (response validator middleware in tests) |

### 1.4 CI stages and runtime budgets

| Stage | Contents | Trigger | Budget (wall clock, p95) | Parallelism |
|---|---|---|---|---|
| S0 lint + unit | `golangci-lint`, `go vet`, T0 (+ `-race`), short fuzz (10 s per target), UI Vitest | every push | ≤ 6 min | 4 shards |
| S1 T1 integration | all T1 contract and suite tests (`-tags=t1`) | every push | ≤ 8 min | 4 shards |
| S2 T2 envtest | admission, RBAC, SecretWriter, ClusterReader, controller core, Runtime Adapter goldens (`-tags=t2`) | every PR | ≤ 12 min | 3 shards |
| S3 UI component | Playwright CT (Chromium; Firefox nightly) + axe | every PR touching `web/` or `api/` | ≤ 8 min | 2 shards |
| S4a T3 smoke | IT-EGW-01/06/07, IT-A2A-01/02/04, IT-WR-01, IT-RAG-27/28, IT-TEL-05 | every PR touching `pkg/runtime`, `cmd/adc-webhook-receiver`, `charts/` | ≤ 20 min | 1 cluster |
| S4b T3 full | all T3 suites of §3 | merge queue + nightly | ≤ 45 min | 2 clusters (suites partitioned: egress/ESO/catalog vs A2A/webhook/telemetry) |
| S5 fault injection | §5 | nightly | ≤ 50 min | 1 cluster (destructive) |
| S6 spikes / compatibility | §6 spike suites against the platform's kagent, agentgateway, ESO, ArgoCD versions (+ next candidate versions) | on platform version bump; weekly | ≤ 40 min | 1 cluster per version |
| S7 long fuzz | 30 min per fuzz target | nightly | ≤ 60 min | 8 shards |

Gate: S0–S3 required for PR merge; S4b required in the merge queue; S5–S7 failures open
severity-ranked tickets and block the next release candidate. Flaky tests are quarantined only
with a ticket and an owner; quarantine > 14 days fails S4b.

### 1.5 Common parameters

| Parameter | Value (component tests) | Note |
|---|---|---|
| `Tc_sync` (commit → ArgoCD Synced, T3, refresh annotation used) | 60 s | NFR-042 target; 08 uses 120 s |
| `Tc_ready` (Synced → Runtime Agent Ready with `stub-llm`) | 120 s | 08 `T_ready` 300 s |
| `Tc_route` (gateway key/route change effective in agentgateway) | 15 s | bound to be confirmed by SP-01 |
| `Tc_rotate` (value write → consumer uses it) | ESO `refreshInterval` of fixture (`30s`) + `force-sync` + 30 s | confirmed by SP-07 |
| Sync invocation timeout (Helm override) | 5 s | default 300 s (FR-081) |
| Stream first-event / idle timeouts (override) | 2 s / 5 s | defaults 30 s / 60 s |
| Webhook failure rate limit | 10 / min / source IP | NFR-005 |
| Canary format | `CANARY-<credential>-<32 hex>` fresh per run | 08 §2.3 |
| Test identities | `alice` (admin), `bob`, `carol` (users) | 08 §3.2 |

---

## 2. Contract tests per interface (04 §4.2)

Format: **ID — purpose — tier — setup/steps — expected — traces-to.** "Pre-x" / "Post-x" refer to
the precondition/postcondition column of the method table in 04. Expected typed errors are
asserted with `errors.As`; where 04 lists no error type for a precondition violation, the
expected behaviour is stated and the gap is listed in §8.

### 2.1 Authenticator (C3, 04 §4.2.1) — IT-AUTHN

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-AUTHN-01 | BeginLogin rejects open redirects (Pre) | T1 | `returnTo` ∈ {`https://evil.test/x`, `//evil.test`, `/\evil.test`, `/../../etc`, path outside `<externalPath>`} | `*ValidationError` for each; no state cookie | BeginLogin; FR-001; T-02 |
| IT-AUTHN-02 | BeginLogin postconditions | T1 | valid `returnTo=/adc/workers`; call twice | redirect URL has `code_challenge_method=S256`, `state`, `nonce`; cookie `__Host-adc-login` (Secure, HttpOnly, Path=/, Max-Age 600); two calls yield different state/nonce/verifier | BeginLogin; NFR-008 |
| IT-AUTHN-03 | BeginLogin with IdP discovery down | T1 | `mock-oidc` outage before first discovery | `*UnavailableError{Dependency: idp}` | BeginLogin; §6.4 IdP row |
| IT-AUTHN-04 | CompleteLogin precondition failures | T1 | (a) no state cookie; (b) `state` mismatch; (c) `nonce` mismatch; (d) state cookie expired (fake clock +11 min); (e) ID token: wrong `aud`, wrong `iss`, expired, bad signature, `alg=none` | `*ForbiddenError` with reason `loginFailed` for all; no session cookie; audit `login` outcome `failed` | CompleteLogin; FR-001, FR-160 |
| IT-AUTHN-05 | Role resolution and session postconditions | T1 | `mock-oidc` issues tokens with groups `[adc-admins]`, `[other]`, no groups claim | admin / user / user (+ warn log `missing groups claim`); cookie `__Host-adc-session` (Secure, HttpOnly, SameSite=Lax, TTL 8 h); payload decrypts to `sub, iss, role, iat, exp, sid` and contains **no IdP tokens**; audit `login` success | CompleteLogin; FR-002, FR-003, ADR-010 |
| IT-AUTHN-06 | CompleteLogin is single-use | T1 | replay the same callback request | second call `*ForbiddenError{loginFailed}` (IdP rejects code reuse) | CompleteLogin (idempotency "no") |
| IT-AUTHN-07 | Authenticate cookie failures | T1 | missing cookie; tampered ciphertext; expired (fake clock +8 h); idle > 1 h | `*UnauthenticatedError` → HTTP 401 `unauthenticated` | Authenticate; FR-001 |
| IT-AUTHN-08 | Key rotation and sliding renewal | T1 | keyset [k1]; issue cookie; rotate keyset to [k2, k1]; authenticate; advance clock to < 25 % TTL remaining | cookie verified with k1; renewal `Set-Cookie` encrypted with k2; after removing k1 old cookie → 401 | Authenticate (concurrency: key rotation) |
| IT-AUTHN-09 | Bearer tokens | T1 | JWT with `aud=adc-api`; wrong `aud`; unknown `kid` (IdP rotated); JWKS endpoint down with cached keys (fake clock +23 h, +25 h) | principal; 401; one JWKS refetch then success; cached keys accepted at 23 h, 401 at 25 h | Authenticate; FR-001 |
| IT-AUTHN-10 | CSRF on unsafe methods | T1 | cookie session `PUT /api/v1/prompts/p` without / with wrong / with correct `X-CSRF-Token`; bearer client without header | 403 `csrf`, 403 `csrf`, 200; bearer 200 | Authenticate; NFR-008 |
| IT-AUTHN-11 | Logout idempotent | T1 | logout twice; logout without session | cookie cleared each time; end-session URL returned when IdP advertises it; no error | Logout |
| IT-AUTHN-12 | Concurrency | T1 (`-race`) | 200 goroutines `Authenticate` with mixed valid/invalid cookies during a keyset reload | no race; results identical to sequential evaluation | Authenticate ("stateless") |

### 2.2 PolicyEngine (C3, 04 §4.2.2) — IT-PE

The full permission matrix through the API is suite IT-PM (§3.1). The contract tests below run
the PolicyEngine in-process (T0/T1) and pin the algorithm of 04 §4.2.2.

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-PE-01 | Precondition violations are fail-safe | T0 | `AuthorizeChange(p, nil, nil)`; `before`/`after` with different `Ref`; `after` of a different kind | `Decision{Allowed:false}` (no panic) for user and admin; logged as programming error | AuthorizeChange Pre; §8 issue I-18 |
| IT-PE-02 | Unresolvable target flags | T0 | user adds Model `ghost` for which `TargetFlags` returns `ok=false`; user removes association to `ghost` | adding → `adminConnect`; removing → `adminRelate` (flags treated as all set) | AuthorizeChange; FR-015, FR-017 |
| IT-PE-03 | Determinism and ordering | T0 | crafted change with 3 violations (UC-12 crafted request of 04 §5.8) evaluated 1 000× and with shuffled association order | identical `Decision`; reasons sorted by (code, resource): `adminConnect Model/fable`, `adminRelate Prompt/p`, `flagsAdminOnly Worker/w` | AuthorizeChange Post; FR-023 |
| IT-PE-04 | admin short-circuit (property) | T0 | `rapid`: random kinds, flags, before/after diffs, principal admin | always `Allowed` for `AuthorizeChange`, `AuthorizeAction` | FR-003, FR-010 |
| IT-PE-05 | Monotonicity in flags (property) | T0 | random user change; set one more flag on any involved object | a denied decision never becomes allowed | 04 §4.2.2 test obligation |
| IT-PE-06 | AllowedActions consistent with decisions (property) | T0 | random object + principal | `Update` == `AuthorizeChange(before, before+descriptionEdit)`, `Delete` == delete decision, `ChangeFlags` == flag-change decision, `RevealValue/WriteValue/Invoke` == `AuthorizeAction`; `ProtectedAssociations` == associations whose removal is denied | AllowedActions Post; UI-3…UI-6 |
| IT-PE-07 | Prompt-chain identity diff | T0 | chain `[p-safety(R), A, B, p-base]` → (a) insert `C` before `p-safety`; (b) move `B` to front; (c) remove `A`; (d) move `p-base` before `p-safety` where `p-base` unflagged; (e) swap two protected items; (f) remove protected item; (g) duplicate protected Prompt appears twice, remove one occurrence | (a)–(d) allowed; (e)(f)(g) `adminRelate` with `FlagOn=[Prompt/p-safety]` | FR-020, DM-INV-12 |
| IT-PE-08 | Re-save is not an add | T0 | Worker already references adminConnect Model `fable`; user edits description and re-saves | allowed (DM-INV-11 "re-saving … is not an add") | FR-015 |
| IT-PE-09 | Create rules | T0 | user creates Worker with explicit default flags; with `adminRelate:true`; user creates Model with default flags; admin creates Model with `adminEdit:false` | allowed; `flagsAdminOnly`; `adminOnlyKind` (+ no `flagsAdminOnly`); allowed | FR-010…FR-012 |
| IT-PE-10 | Worker delete with protected associations | T0 | user deletes Worker (adminEdit unset) whose chain contains `p-safety(R)`; another Worker with `adminRelate` on itself | both `adminRelate` | FR-021, DM-INV-23 |
| IT-PE-11 | Association attribute changes | T0 | user edits a Connection (adminEdit cleared) binding on rule `r1` to pinned Credential `pinned-token(R)`: change `format`, `name` header, rule path; change `connectionRefs[].outbound` on protected Connection | `adminRelate` for each | FR-020, DM-INV-12 |
| IT-PE-12 | AuthorizeAction table | T0 | actions × {admin, user} × Credential adminEdit {set, unset} × external/managed | `revealValue`: user+set → `credentialValue`; `writeValue`/`refreshValue`: user+set → `adminEdit`; `invoke` always allowed; `instantiateConnector`: user → `adminOnlyKind` | AuthorizeAction; FR-016, FR-042, FR-080 |
| IT-PE-13 | FR-042 implication (property) | T0 | random Credential/principal | `WriteValue ⇒ RevealValue` and `¬RevealValue ⇒ ¬WriteValue` (write-only never needed in the MVP matrix) | FR-042 (not covered by 08, §7.2) |
| IT-PE-14 | Fuzz robustness | T0 (fuzz) | `FuzzAuthorizeChange` over decoded random manifests | no panic; any internal error → deny | NFR-007; 04 C3 failure modes |
| IT-PE-15 | Goroutine safety and latency | T1 (`-race`) | 64 goroutines × 10 000 decisions on a 500-object snapshot | no race; p99 < 1 ms | Concurrency "pure, goroutine-safe"; timeout < 1 ms |

### 2.3 ObjectStore facade (C4, 04 §4.2.3) — IT-OS

Setup unless stated: T1, `git-http` remote with seeded fixture tree
`test/fixtures/console/baseline/`, fake ClusterReader, fake clock.

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-OS-01 | Store not started | T1 | call `Snapshot`/`Mutate` before initial clone completes | `*UnavailableError{git}`; API `/readyz` 503 | Snapshot Pre; E34 |
| IT-OS-02 | Read-your-writes across replicas | T1 | two stores A, B on same remote; A `Mutate` → commit C; B `Snapshot(ctx, C)` | B fetches; `Commit()` == C or descendant; within 2 s | Snapshot Post; §6.1 |
| IT-OS-03 | minCommit failures | T1 | (a) unknown SHA and `git-http` down; (b) remote stalls fetch > 2 s | (a) `*UnavailableError{git}`; (b) `*TimeoutError` | Snapshot errors |
| IT-OS-04 | Snapshot immutability and indexes | T1 | take S1; Mutate; compare | S1 unchanged; `List` sorted by name; `Referrers(Model/stub-a)` = Workers referencing it; `RuntimeAgentOwner("at-alpha-stub-a")` = (at-alpha, stub-a); `Flags` equals manifest `spec.permissions` after defaulting | Snapshot Post |
| IT-OS-05 | Mutate postconditions | T1 | create Prompt | exactly one new commit on `gitops.branch`; parent = previous head; local snapshot already contains it when `Mutate` returns; `Versions[Prompt/x]` == blob SHA of `console/prompts/x.yaml` | Mutate Post; FR-131 |
| IT-OS-06 | Build errors abort | T1 | `Build` returns each of `*ValidationError`, `*ForbiddenError`, `*ReferencedError`, `*AlreadyExistsError` | same error type returned; remote head unchanged; no push attempted (`git-http` push counter 0) | Mutate errors |
| IT-OS-07 | IfMatch against latest tree | T1 | load version V; out-of-band commit changes the same file; `Mutate` with `IfMatch=V` | `*ConflictError{Expected:V, Actual:V'}`; nothing pushed | Mutate; FR-034 |
| IT-OS-08 | IfMatch "" (must not exist) | T1 | `IfMatch[ref]=""` for an existing object | `*ConflictError` (API maps create collisions to 409 `alreadyExists`, IT-API-01) | Mutate |
| IT-OS-09 | Non-fast-forward retry re-runs Build | T1 | `git-http` hook pushes one foreign commit between fetch and push | success; `Retries=1`; `Build` invoked twice; second invocation saw the foreign commit's tree | Mutate concurrency; §6.2 |
| IT-OS-10 | Retries exhausted | T1 | hook injects a foreign commit before each of 4 push attempts | `*ConflictError` with `retriesExhausted`; our change absent from remote; jittered back-off 100–400 ms observed on fake clock | Mutate; 04 C4 failure modes |
| IT-OS-11 | TOCTOU re-validation | T1 | user saves Worker adding `stub-a`; hook makes admin commit setting `stub-a` adminConnect (a) / deleting Prompt `p-style` used by the save (b) before our push | (a) `*ForbiddenError{adminConnect}`; (b) `*ValidationError` (reference); nothing committed | UC-7 7a/7b; AC-PERM-13 (component cause) |
| IT-OS-12 | In-process serialisation | T1 (`-race`) | 20 goroutines create 20 different Prompts; 10 goroutines update the same Prompt with the same `IfMatch` | 20 commits, linear history, all files present; exactly 1 of 10 succeeds, 9 `*ConflictError` | Mutate concurrency |
| IT-OS-13 | Cross-replica serialisability | T1 | stores A and B: A adds Model `stub-b` to Worker `w`; B (admin) deletes Model `stub-b` concurrently, repeated 100× with randomised timing | in every run exactly one outcome: (Worker references stub-b ∧ Model exists) or (Model deleted ∧ Worker save rejected 422/409); never a dangling reference in the final tree | §6.2; FR-031, FR-035 |
| IT-OS-14 | Secret leak propagates | T1 | `Build` output contains a `KnownSecrets` value | `*SecretLeakError`; no push | Mutate; FR-132 |
| IT-OS-15 | Mutate deadline | T1 | remote stalls receive-pack 20 s | `*TimeoutError` after 15 s; remote ref unchanged or (if the server completed later) the next `Snapshot` contains exactly one commit with the request's `Console-Trace-Id` | Mutate timeout |
| IT-OS-16 | Lifecycle algorithm | T1 | table over fake ClusterReader + git ancestry fixtures (`test/fixtures/lifecycle/*.yaml`): rules 1–7 of 04 §6.1 incl. `OperationPhase=Running`, change-id mismatch, ArgoCD `Failed`, observedChangeId lag, `Ready=True`, partial Worker, non-retriable `Ready=False`, stale cache 61 s, absent-in-git with CR → `Deleting`, finalizer > 5 min → `Error/InUse`, unparsable manifest | each row yields the documented state/reason; Worker with zero Models yields `Synced` (never `Ready`, 05 §3.6) | Status; FR-134, FR-075 |
| IT-OS-17 | Status when cluster cache stale | T1 | fake ClusterReader `HasSynced=false` / last update > 60 s | per-object state `Unknown`, no error returned | Status errors |
| IT-OS-18 | Watch ordering and resume | T1 | subscribe; 50 status changes on 5 objects; reconnect | per-object order preserved; initial `SYNC` marker after current state; duplicates possible but `(ref, resourceVersion)` unique after client dedupe; ctx cancel closes the channel within 100 ms | Watch |
| IT-OS-19 | Out-of-band invalid manifest | T1 | foreign commit writes unparsable `console/prompts/bad.yaml` | `bad` exposed with `Error/InvalidManifest`; all other objects readable; mutations on other objects succeed | 04 C4 failure modes; AC-GITOPS-07 |
| IT-OS-20 | Snapshot age when fetch fails | T1 | `git-http` down for 3 fetch intervals | reads served; `X-ADC-Snapshot-Age` ≥ 60 s; `adc_gitops_snapshot_age_seconds` gauge increases | §6.4 git row |

### 2.4 GitOpsWriter (C4 internal, 04 §4.2.4) — IT-GOW

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-GOW-01 | Head with invalid credentials | T1 | `git-http` returns 401/403 | `*UnavailableError{git}`; metric `adc_gitops_commits_total{outcome="unavailable"}` unchanged (Head is not a commit) | Head |
| IT-GOW-02 | Stale base SHA | T1 | `Commit{Parent: H0}` after remote moved to H1 | `*ConflictError`; remote head H1 | Commit Pre; §6.2 |
| IT-GOW-03 | Concurrent commits from the same parent | T1 | two writers (separate clones) `Commit{Parent: H0}` released simultaneously by a barrier, 200 iterations | exactly one succeeds per iteration; loser `*ConflictError`; no merge commits ever created | Commit concurrency |
| IT-GOW-04 | Paths outside `console/` | T1 | `Writes["argocd/app.yaml"]`, `Deletes["../x"]` | rejected before any network I/O (error type: see §8 I-17; tests assert `*ValidationError`) | Commit Pre |
| IT-GOW-05 | Canonical serialisation | T1 | commit the same object built from differently ordered maps; commit an object carrying `status`, `managedFields`, `uid`, `resourceVersion` | byte-identical files; forbidden fields stripped; key order per the canonical rule (§8 I-9) | Commit Pre; 05 §8.1 |
| IT-GOW-06 | Commit message and identity | T1 | commit with actor `sub-bob` role user, verb update, change-id U, trace id T | subject `update <kind>/<name> by sub-bob`; trailers `Console-Actor: sub-bob`, `Console-Role: user`, `Console-Change-Id: U`, `Console-Action: update`, `Console-Trace-Id: T`; author = committer = `gitops.commitAuthor`; no user e-mail anywhere in the commit object; every written manifest has annotation `console.adc.dev/change-id: U` | Commit Post; FR-004, FR-131 |
| IT-GOW-07 | Secret scan encodings | T1 | `KnownSecrets=[CANARY-x-…]` and a written file containing it raw / base64 / base64url / split across YAML folded lines / hex / URL-encoded | raw, base64, base64url → `*SecretLeakError{Files}`; folded-line case → blocked (scan runs on parsed scalar values as well as bytes); hex / URL-encoded → **pending decision §8 I-20** (test exists, expected value parameterised); no push in any blocked case; `adc_secret_scan_blocks_total` +1 | Commit errors; FR-132 |
| IT-GOW-08 | Ambiguous push, server accepted | T1 | `git-http` applies receive-pack then resets the connection | retry fetches; finds commit with identical tree + `Console-Trace-Id`; returns its SHA; remote has exactly one such commit | Commit idempotency |
| IT-GOW-09 | Ambiguous push, server rejected | T1 | connection reset before ref update | retry pushes once; exactly one commit | Commit idempotency |
| IT-GOW-10 | ReadTree | T1 | unknown SHA; known SHA with non-console files in the repo | `*NotFoundError`; map contains only `console/**` manifests | ReadTree |
| IT-GOW-11 | Atomic writes + deletes | T1 | one commit with 2 writes and 1 delete | single commit containing all three changes | Commit Post; FR-131 |
| IT-GOW-12 | Timeout | T1 | remote stalls 12 s | `*TimeoutError` at 10 s; remote ref unchanged | Commit timeout |
| IT-GOW-13 | Real git server parity | T3 (Gitea) | re-run IT-GOW-02/03/06/08 against Gitea over HTTPS with token auth and branch protection "only bot may push" | identical results; a push by a non-bot Gitea user is rejected by the server | Commit; D-Q-04 |

### 2.5 ClusterReader (C4 internal, 04 §4.2.5) — IT-CR

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-CR-01 | Not synced | T2 | start reader with informers blocked (RBAC temporarily missing) | `HasSynced=false`; `ConsoleObjectStatus` returns `ok=false`; API readiness false | Pre `HasSynced()`; E34 |
| IT-CR-02 | Observed object fields | T2 | create Worker CR with change-id annotation; write status (observedChangeId, conditions, runtimeAgents) as the controller would | returned `ObservedObject` mirrors annotation, generation, observedGeneration, deletionTimestamp, conditions, runtime agents within 2 s | ConsoleObjectStatus |
| IT-CR-03 | ArgoCD Application mapping | T2 | apply fixtures `test/fixtures/argocd/app-{synced,outofsync,running,failed,degraded}.yaml` | `ArgoAppState` fields (SyncRevision, SyncStatus, Health, OperationPhase/Message, per-resource status keyed by console ObjectRef) as in fixtures | ArgoApplication; ASM-02 (SP-14) |
| IT-CR-04 | RequestRefresh | T2 | call twice; then impersonate `adc-console` SA attempting a spec patch on the Application | annotation `argocd.argoproj.io/refresh: normal` set (idempotent); spec patch denied by VAP (annotation-only) | RequestRefresh; §7.5 |
| IT-CR-05 | RequestRefresh without RBAC | T2 | remove `patch applications` from the Role | `*UnavailableError{kubernetes}`; caller (API) still returns 2xx for the mutation | RequestRefresh errors; FR-133 |

### 2.6 SecretWriter (C5, 04 §4.2.6) — IT-SW

Setup: T2 envtest, namespace `adc-secrets`, ESO CRDs installed (no ESO controller), Credential
fixtures `test/fixtures/console/credentials/*.yaml`. All tests capture logs/spans and run the
canary scanner at the end (IT-SW-15).

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-SW-01 | External-mode Credential | T2 | `Put`/`Generate` on `source.mode: external` | `*ExternallyManagedError`; no Secret written | Put Pre; FR-040, Q-6 |
| IT-SW-02 | Value size/type validation | T2 | 0 B; 65 537 B; `basic-auth` missing username | `*ValidationError` each; nothing written | Put Pre |
| IT-SW-03 | Version preconditions | T2 | `expectedVersion=0` on existing; stale `expectedVersion=2` when current is 3 | `*ConflictError` each | Put errors; §6.2 |
| IT-SW-04 | Put postconditions | T2 | Put `CANARY-echo-a-token-…`, expectedVersion 0 | Secret `adc-secrets/adc-cred-echo-a-token` with key `value`; label `console.adc.dev/credential=echo-a-token`; annotation `console.adc.dev/value-version: "1"`; no value in labels/annotations/events; `ValueMeta{ValueVersion:1, UpdatedBy:sub-alice, StoreSynced:true}` | Put Post; FR-041 |
| IT-SW-05 | basic-auth layout | T2 | Put `basicAuth{username,password}` | keys `username`, `password` | Put Post; 05 §3.1 |
| IT-SW-06 | Remote store via PushSecret | T2 | Helm `secrets.pushToRemote=true`; Put; then test sets PushSecret `Ready=True` after 5 s | PushSecret applied (selector → canonical Secret, `remoteKey` from Credential, `deletionPolicy: Delete`); `StoreSynced=false` until Ready, then true; with no Ready in 30 s → API returns 202 `Syncing` (IT-API-14) | Put Post; ADR-005 |
| IT-SW-07 | Idempotent replay | T2 | identical `Put(cred, 1, v)` twice sequentially | second call returns the same `ValueMeta` (version not incremented) — or `*ConflictError` if a third writer moved the version in between (§8 I-19) | Put idempotency |
| IT-SW-08 | Concurrent rotate | T2 (`-race`) | 10 goroutines `Put(cred, 3, v_i)` | exactly one success (version 4); nine `*ConflictError`; Secret value equals the winner's | Put concurrency |
| IT-SW-09 | Generate | T2 | `generation{bytes:32, encoding:hex}` and `{bytes:48, encoding:base64url}`; 1 000 calls | lengths 64 / 64 chars; decoded entropy length correct; no duplicates; `crypto/rand` used (build tag check) | Generate Post; FR-043 |
| IT-SW-10 | Generate with overlap | T2 | rotate with `keepPrevious=24h`, then with 0 | first: properties `previous` = old value, `previousUntil` = now+24h, `HasPrevious=true`; second: no `previous` | Generate Post; Q-13 |
| IT-SW-11 | Generate precondition | T2 | Credential without `generation.mode: random` | `*ValidationError` | Generate Pre |
| IT-SW-12 | Read / Meta | T2 | Read before any value; Read after Put; Meta | `*NotFoundError`; value + meta and Secret `resourceVersion` unchanged (no side effect); `ValueMeta` JSON has no value-bearing field (reflection test) | Read, Meta |
| IT-SW-13 | Delete idempotent | T2 | Delete twice; Delete of never-written | Secret and PushSecret absent; `nil` each time | Delete; FR-045 |
| IT-SW-14 | Kubernetes API unavailable | T2 | stop envtest API server (or toxiproxy reset) | `*UnavailableError{kubernetes}` for every method within the 5 s/3 s deadlines | errors; §6.4 |
| IT-SW-15 | No value leakage | T2 | run IT-SW-01…14 with canaries | canary scan of captured logs, span attributes/events, error strings, Kubernetes Events: zero matches | NFR-001, FR-041 |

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

Setup: T2 envtest with runtime CRDs; adapter under test called directly (no C6) with fixture
inputs; golden comparison per §3.4 conventions.

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-RA-01 | Capabilities constant and consumed | T1 | call twice; API validation of a Worker with `MaxDistinctPromptRefs+1` distinct Prompts | identical values; API 422 with the capability message (value per §8 I-4) | Capabilities; DM-INV-21 |
| IT-RA-02 | ApplyCredential per consuming namespace | T2 | Credential referenced by Model (runtime ns), Connection binding (egress ns), webhook (system ns); then remove the Model reference | ExternalSecrets `adc-cred-<cred>` in exactly the consuming namespaces; after removal the runtime-namespace copy is deleted | ApplyCredential Post |
| IT-RA-03 | Apply idempotency (all Apply*) | T2 | call each Apply method twice with identical input | second call performs zero writes (API-server audit/`resourceVersion` unchanged) and returns equal `RuntimeStatus` | Apply* idempotency (SSA) |
| IT-RA-04 | RefreshCredential precondition | T2 | `valueVersion` ≤ `observedValueVersion`; then `valueVersion` = observed+1 | no write; then every ExternalSecret of the Credential annotated `force-sync: "<valueVersion>"` | RefreshCredential; ASM-05 |
| IT-RA-05 | ApplyModel | T2 | golden cases G-MODEL-* (§4) | ModelConfig matches golden; `reasoningLevel≠none` → warning (name per §8 I-15); provider not mappable → `*UnsupportedError` | ApplyModel |
| IT-RA-06 | ApplyPrompt | T2 | G-PROMPT-* | ConfigMap matches golden (label `kagent.dev/prompt-library: "true"`, key per §8 I-3, trailing newline trimmed) | ApplyPrompt |
| IT-RA-07 | ApplyConnection | T2 | G-CONN-*; binding `in: query` | goldens; query binding → `*UnsupportedError` (or condition `NotSupported`, 06/GAP-13) | ApplyConnection |
| IT-RA-08 | ApplyConnection with unresolved Credential | T2 | call with a binding whose ExternalSecret is not Ready | retriable error; no partial route without credential policy (all-or-nothing per rule: HTTPRoute rule absent or its credential policy present) | ApplyConnection Pre |
| IT-RA-09 | ApplyWorker fan-out and pruning | T2 | Worker with Models [stub-a, stub-b] → remove stub-b in the next call | first: objects per Runtime Agent per golden; second: all `at-alpha-stub-b` objects and its gateway key entries deleted **in the same call**; `PerAgent` has only stub-a | ApplyWorker Post; FR-074 |
| IT-RA-10 | ApplyWorker capability precondition | T2 | distinct Prompts > capability; invalid name | `*UnsupportedError`; nothing applied | ApplyWorker Pre |
| IT-RA-11 | Harness change recreates Agent | T2 | kagent Agent CRD with its `harnessRef` immutability CEL installed; change Worker `harnessProfile` | adapter deletes then creates the Agent (UID changes; watch shows DELETED before ADDED); an in-place update is never attempted (API-server audit) | ApplyWorker concurrency note; 06/GAP-5 |
| IT-RA-12 | Delete progress | T2 | runtime object with a test finalizer; `Delete(ref)` repeatedly; remove finalizer | `done=false` until gone, then `true`; repeated calls safe | Delete |
| IT-RA-13 | RuntimeRef | T0 | names | endpoint `<a2aBase>/agents/<runtime-ns>/<agent>`; pure | RuntimeRef |
| IT-RA-14 | SetupWatches re-enqueue | T2 | edit a generated HTTPRoute and delete a generated Agent | owner console object re-enqueued; objects restored by next reconcile (SSA force) | SetupWatches; §6.3 |
| IT-RA-15 | Retriable errors | T2 | toxiproxy returns 500/timeout from API server for Agent writes | `*UnavailableError`; C6 sets `RuntimeReconciled=False, ApplyFailed`; retry succeeds after recovery | Apply* errors |
| IT-RA-16 | Leader-only | T2 | two controller managers with leader election | only the leader writes (field manager + pod identity in managedFields); failover within lease duration | concurrency "leader-only" |

### 2.9 RuntimeClient (C10, 04 §4.2.9) — IT-RC

Setup: T1 with `fake-a2a`; IT-RC-15 at T3 against real kagent.

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-RC-01 | Message size precondition | T1 | message 1 MiB + 1 B | rejected before network I/O (assert `*ValidationError`, §8 I-17) | Invoke Pre |
| IT-RC-02 | Invoke request shape | T1 | Invoke as `sub-bob` | `POST <endpoint>` JSON-RPC `SendMessage`; headers `A2A-Version: 1.0`, `traceparent` (child of caller span), `baggage` with `adc.*` keys only, `Authorization: Bearer <JWT>` with `iss`=console issuer, `sub=sub-bob`, `exp` ≤ now+5 min, signed with invocation key | Invoke; §3.10; ADR-006 (I-01) |
| IT-RC-03 | insecure mode | T1 | `authMode: insecure` | `X-User-Id: sub-bob`, no Bearer | Invoke; §3.10 |
| IT-RC-04 | Invoke terminal result | T1 | fake completes with artifacts and usage metadata | `TaskResult{State: completed, Output, Usage?}`; spans carry `a2a.task.id`, `gen_ai.conversation.id` | Invoke Post |
| IT-RC-05 | Unavailable, never retried | T1 | connection refused; HTTP 503 | `*UnavailableError{runtime}`; exactly one request observed by fake | Invoke errors/idempotency |
| IT-RC-06 | JSON-RPC error sanitised | T1 | fake returns error message 2 KiB containing `Bearer abc…` and a canary | `*RuntimeRejectedError`; message ≤ 512 chars, secret regex scrubbed, no canary | Invoke errors; §4.3.3 hygiene |
| IT-RC-07 | Session busy | T1 | two concurrent Invoke with the same `ContextID` (fake enforces one execution per session) | second `*RuntimeRejectedError{Code: busy}` → API 409 `sessionBusy` | Invoke concurrency |
| IT-RC-08 | Timeout cancels | T1 | fake delays 10 s, ctx deadline 1 s | `*TimeoutError`; `CancelTask` received by fake within 1 s after timeout | Invoke timeout |
| IT-RC-09 | Stream ordering and closure | T1 | fake streams 20 events incl. unknown event kind | channel yields `Seq` 1…20 in order; unknown kind mapped to `status`; channel closed after `final` | Stream Post; GAP-09 |
| IT-RC-10 | Stream stall and idle | T1 | first event after 3 s (override 2 s); idle gap 6 s (override 5 s) | `ErrStreamStalled` surfaced as `error` event, channel closed; no goroutine leak (goleak) | Stream timeouts |
| IT-RC-11 | Stream ctx cancel | T1 | cancel ctx mid-stream | HTTP stream closed; **no** `CancelTask` sent | Stream concurrency; UC-9 3c |
| IT-RC-12 | Submit | T1 | Submit with push target | request has `configuration.returnImmediately: true`, `taskPushNotificationConfig.url` = push URL (+ token when supported); returns `TaskRefs`; state submitted | Submit |
| IT-RC-13 | Get / List retry once | T1 | fake 503 then 200; 503 twice; unknown task | success after 1 retry; `*UnavailableError`; `*NotFoundError` | Get, List |
| IT-RC-14 | Cancel semantics | T1 | cancel working task; cancel again; cancel completed task; unknown | nil; nil (idempotent); `*RuntimeRejectedError{terminal}`; `*NotFoundError` | Cancel |
| IT-RC-15 | Real kagent parity | T3 | re-run IT-RC-02/04/07/09/12/14 against a `stub-llm`-backed Runtime Agent | same outcomes; recorded stream stored as fixture `test/fixtures/a2a/kagent-<version>-stream.jsonl` (SP-09) | all methods; research §6 |
| IT-RC-16 | Pool and leaks | T1 | 100 concurrent streams then close | ≤ 100 idle connections; zero leaked goroutines | RuntimeClient resources |

### 2.10 ConnectorCatalog (C12, 04 §4.2.10) — IT-CAT

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-CAT-01 | List | T1 | Helm `catalog.enabled` subset | only enabled; sorted by ID | List |
| IT-CAT-02 | Get unknown | T1 | `Get("nope")` | `*NotFoundError` → E26 404 | Get |
| IT-CAT-03 | Instantiate parameter validation | T1 | missing required; pattern violation (`owner="a/b"`, `${x}`, newline, `../`) | `*ValidationError` with one `FieldError` per parameter; E27 422 | Instantiate Pre |
| IT-CAT-04 | Instantiate is pure | T1 | instantiate 100× | identical drafts; zero git pushes, zero Kubernetes writes | Instantiate Post |
| IT-CAT-05 | Provenance and unbound slots | T1 | instantiate `github-actions/read-only` | draft has `connectorRef{id, variant, version}`; credential slots unbound | Instantiate Post; FR-121 |
| IT-CAT-06 | Invalid template at startup | T1 | extra template with malformed rule | that template disabled + error log; others listed; process ready | 04 C12 failure modes; FR-144 |
| IT-CAT-07 | Authorisation | T1 | E27 as `bob` | 403 `adminOnlyKind` | Instantiate Pre; FR-012 |
| IT-CAT-08 | Data-driven extension | T1 | add a new template (existing injection method) via `catalog.extraTemplatesConfigMap` | listed and instantiable without code change | NFR-060 (§7.2) |

### 2.11 WebhookVerifier (C11, 04 §4.2.11) — IT-WV

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-WV-01 | HMAC current / previous | T0 | GitHub vectors `test/fixtures/webhooks/github/*.json` + `.sig`; previous secret before / after `PrevUntil` | OK; OK `UsedPrevious=true`; after expiry `bad_signature` | Verify Post; Q-13 |
| IT-WV-02 | Failure reasons | T0 | missing header; wrong prefix; non-hex; body mutated by 1 byte; empty body | `missing_signature`, `bad_signature` ×4 | Verify |
| IT-WV-03 | header-token | T0 | token with/without configured prefix | OK / `bad_signature` | Verify; FR-098 |
| IT-WV-04 | Replay window | T0 | timestamp header configured; `now−6 min`, `now−4 min`, missing; window 0 | `stale_timestamp`, OK, `missing_signature`, timestamp ignored | Verify; FR-098 (§7.2) |
| IT-WV-05 | Constant-time, no early exit | T0 | instrumented MAC counting both candidates; dudect-style timing test (10⁵ samples, first-byte vs last-byte mismatch) | both candidates always computed; Welch t-statistic below threshold | Verify; NFR-005 |
| IT-WV-06 | Raw-body precondition | T1 | receiver path: JSON body with whitespace/unicode escapes | verification uses exact received bytes (not re-encoded) | Verify Pre |
| IT-WV-07 | Fuzz + goroutine safety | T0 (fuzz, `-race`) | random headers/bodies | no panic, no race; never OK without a valid MAC | Verify concurrency |

### 2.12 AuditLogger (C14, 04 §4.2.12) — IT-AUD

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-AUD-01 | Redaction precondition enforced | T0 | `Details{"apiKey":"x","token_hint":"y","note": 300 chars}` | secret-pattern keys dropped; value truncated to 256 | Record Pre; FR-161 |
| IT-AUD-02 | Schema | T1 | record each `Action` | one JSON line each, `log.type=audit`, ULID `event_id` unique, fields of 04 §8.4.2 | Record Post; FR-160 |
| IT-AUD-03 | Write failure | T1 | stdout replaced by closed pipe; reveal request through API | `*AuditWriteError`; E16 → 500 with no value in body; `adc_audit_write_failures_total` +1 | Record errors; 04 C14 |
| IT-AUD-04 | Concurrency | T1 (`-race`) | 1 000 parallel `Record` | 1 000 valid, non-interleaved lines | Record concurrency |
| IT-AUD-05 | Deadline | T1 | writer blocks 1 s | error after 100 ms | Record timeout |

### 2.13 InvocationService (C9, 04 §4.2.13) — IT-INV

Setup: T1 with `fake-a2a`, fake ObjectStore snapshot (Workers `at-alpha`, `at-async`, …) and
fake lifecycle status.

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-INV-01 | Not-ready precondition | T1 | Runtime Agent state `Pending` / `Error` | error `runtimeAgentNotReady` → HTTP 409 (§8 I-7) with status reason; no A2A call | Sync/Stream/Submit Pre; UC-9 1a |
| IT-INV-02 | Unknown target | T1 | unknown Worker; Model not in Worker | `*NotFoundError` | Pre |
| IT-INV-03 | Sync postconditions | T1 | sync invoke | `Invocation{State: Succeeded, TraceID, ID=inv_…}`; ID decodes to (ra, task, ctx, owner); audit `invoke` start + terminal; metrics `adc_invocations_total{outcome=success}` | Sync Post; FR-085 |
| IT-INV-04 | Concurrency limit | T1 | `maxConcurrentInvocations: 1`; two sync; two async with `queueLimit` 1 | second sync `*TooManyError` + `Retry-After`; async behaviour parameterised (queue vs 429, §8 I-8) | FR-086, D-Q-06 |
| IT-INV-05 | ID integrity and visibility | T1 | tamper one byte of ID; `carol` gets `bob`'s console invocation; admin gets it; anyone gets a webhook-triggered one | 404; 404; 200; 200 | Get; D-Q-07 |
| IT-INV-06 | HandlePush authentication | T1 | bad token; expired token (+25 h); valid token with bad Ed25519 JWT when JWKS configured; valid | 401; 401; 401; 204 and cache updated | HandlePush; T-11 |
| IT-INV-07 | Push payload not trusted | T1 | push body claims `completed` with forged output; `GetTask` returns `failed` | Invocation state `Failed` from `GetTask` | HandlePush |
| IT-INV-08 | Polling fallback | T1 | push disabled | `GetTask` polls at 2 s, backing off to 30 s (fake clock); terminal state reached | Submit; GAP-04 |
| IT-INV-09 | Cancel | T1 | owner cancels running; non-owner; terminal | 202 + `CancelTask`; 404; 409 terminal | Cancel |
| IT-INV-10 | Stream relay cancel semantics | T1 | client disconnect; explicit cancel | no `CancelTask`; `CancelTask` | Stream; UC-9 3c |
| IT-INV-11 | Sync timeout | T1 | fake delays beyond override 5 s | 504 `invocationTimeout` problem with `instance` = invocation ID; `CancelTask` best effort | Sync; FR-081 |
| IT-INV-12 | Idempotent async submit | T1 | same `Idempotency-Key` twice | one `SendMessage`; second response `Idempotent-Replayed: true` | Submit idempotency |
| IT-INV-13 | List visibility | T1 | List as `carol` with mixed owners | only own + webhook-triggered | List; D-Q-07 |
| IT-INV-14 | Stateless across replicas | T1 | invocation started on service A; `Get` on new service B (same key) | B resolves via `GetTask` | §3.9 "no DB"; NFR-030 |

---

## 3. Component integration suites

### 3.1 Console API ↔ PolicyEngine (and the mutation pipeline)

#### 3.1.1 Permission matrix, table-driven — IT-PM

**Harness (T1):** real `adc-console` HTTP handler (C2 + C3 + C4 + C5 + C12 + C13 + C14) with
`mock-oidc` sessions for `alice`/`bob`, `git-http` remote seeded with
`test/fixtures/console/baseline/` (the 08 §4 fixture set as manifests), envtest-less fake
SecretWriter that passes the IT-SW contract suite, fake ClusterReader.

**Generator:** `test/fixtures/policy/matrix.yaml` is a machine-readable copy of spec §5 (44 rows:
kind, action, governing flag, admin/user-unset/user-set expectations). The generator expands
every row × {admin, user} × {flag unset, flag set} (skipping "—" cells) into an HTTP scenario
using the action → request mapping below; additional dimensions are added where FR-019 needs
them (source editable vs not). Expected outcome: `Y` → 2xx and exactly one commit; `N` → 403 with
the reason code of the governing flag (`adminOnlyKind` for admin-only kinds, `flagsAdminOnly` for
"change flags", `credentialValue` for value reveal), **no commit**, one audit `deny` event, and
`adc_authz_denials_total{kind,action,reason}` +1. A coverage assertion fails the suite if any
matrix row produces no scenario (NFR-007, AC-PERM-29/AC-NFR-13 rely on this at system level).

| Matrix action | Request used | Fixture objects (flag variant) |
|---|---|---|
| create | E4 `POST /api/v1/{kind}` with kind-default flags | new `it-<kind>-<n>` |
| read | E3 list + E5 get | every baseline object |
| update | E6 `PUT` changing `description` | `<kind>-open` (flag unset) / `<kind>-locked` (adminEdit) |
| delete | E8 on an unreferenced object | `<kind>-open-unref` / `<kind>-locked-unref` |
| connect | E6 on an editable Worker (or editable Model/Connection for Credential) adding the target | `stub-open`/`stub-locked`, `p-base`/`p-restricted`, `echo-userconn`/`echo-b-ro`, `gh-test-open`/`gh-test-restricted`, `dev-managed`/`restricted-token` |
| relate-edit | E6 removing (and, separately, re-ordering or changing attributes of) the association | `p-base`/`p-safety`, `stub-open`/`stub-pinned`, `echo-userconn`/`echo-userconn-rel`, `gh-test-open`/`gh-test-pinned`, `dev-managed`/`pinned-token` |
| invoke | E20 sync on a Ready Runtime Agent (fake RuntimeClient) | `at-beta` / `at-locked` |
| change flags | E11 and E6 with changed `flags` | any |
| view secret value | E16 | `dev-managed` / `echo-a-token` |
| update / rotate value | E13, E15 | `dev-managed` / `echo-a-token` |

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-PM-01 | Full matrix through the API | T1 | generator above (≈ 230 scenarios, parallel subtests) | every cell as in spec §5; coverage assertion passes | PolicyEngine.AuthorizeChange/AuthorizeAction; FR-010…FR-023; NFR-007; spec §5 |
| IT-PM-02 | Composite checks (FR-019) | T1 | user edits Worker that is adminEdit (adds open Model); user edits open Worker adding `stub-locked` and removing `p-safety`; user binds `dev-managed` into an adminEdit Connection | 403 `adminEdit`; 403 with both `adminConnect` and `adminRelate`; 403 `adminEdit` | FR-019; AC-PERM-19 |
| IT-PM-03 | All violations returned | T1 | crafted request of 04 §5.8 | 403 with 3 `violations` (reason, resource, association, `flagOn`) in sorted order; problem `traceId` present | FR-023; 04 §4.3.3 |
| IT-PM-04 | `allowedActions` matches outcomes | T1 | for every matrix scenario, GET the resource as the same principal before acting | `allowedActions.update/delete/changeFlags/revealValue/writeValue/invoke` and `protectedAssociations` predict the API outcome exactly; `denialHints` name the same reasons | AllowedActions; FR-005, UI-3…UI-6 |
| IT-PM-05 | Flag change effective immediately | T1 | `alice` E11 sets `adminConnect` on `stub-open`; `bob` immediately adds it to a Worker (same replica, no `X-ADC-Min-Commit`) | 403 `adminConnect`; E11 response `affectedWorkers` = count of current users; existing attachments unchanged | E11; FR-015, UC-11 |
| IT-PM-06 | Race: flag set between load and save | T1 | `bob` loads Worker form (GET), `alice` sets `adminConnect` on `stub-open`, `bob` saves adding it with the old ETag of the Worker | 403 `adminConnect` (re-evaluated in the commit transaction), no commit | UC-7 7a; §6.2; AC-PERM-13 |
| IT-PM-07 | adminConnect on Worker has no effect | T1 | set adminConnect on a Worker; user edits it | allowed | FR-015, Q-3 |
| IT-PM-08 | Precedence of 401/CSRF/403/422 | T1 | unauthenticated; cookie without CSRF; user with invalid body attaching a locked Model | 401; 403 `csrf`; validation and authorisation both evaluated: response 422 if invalid regardless of authz (no information about flags leaked to invalid requests) — order fixed in OpenAPI and asserted | 04 C2 pipeline steps 1–6 |
| IT-PM-09 | Credential value endpoints | T1 | E12–E17 × {alice, bob} × {`dev-managed`, `echo-a-token`, external `anthropic-inference`} | per spec §5 rows; external writes → 409 `externallyManaged`; E17 on external by bob with adminEdit set → 403 `adminEdit` | FR-016, FR-042, FR-044 |

#### 3.1.2 Mutation pipeline and REST conventions — IT-API

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-API-01 | Typed error → problem mapping | T1 | handler test injecting each typed error of 04 §4.1 | HTTP status and `code` exactly per table (incl. `*ConflictError` → 412 for If-Match and 409 for retries exhausted, `*RuntimeRejectedError{busy}` → 409 `sessionBusy`); body valid `application/problem+json`; `detail` sanitised | 04 §4.1, §4.3.3 |
| IT-API-02 | Strict decoding | T1 | unknown field; `flags` and `spec.permissions` both present and different | 422; conflicting flags → 422 (§8 I-14) | 04 §4.3.1 |
| IT-API-03 | Preconditions | T1 | PUT without `If-Match`; with stale ETag | 428 `preconditionRequired`; stale → 412 `preconditionFailed` with `currentVersion` (status parameterised, §8 I-6) | FR-034, Q-16 |
| IT-API-04 | Name immutability | T1 | PUT with body name ≠ path name | 422 | FR-032 |
| IT-API-05 | Idempotency-Key | T1 | create twice with same key/principal; same key other principal; replay after 11 min (fake clock) | one commit, replay header `Idempotent-Replayed: true`; other principal not replayed (409 `alreadyExists`); after expiry 409 | 04 §4.3.1 |
| IT-API-06 | Read-your-writes header | T1 | two API replicas; mutate on A, read on B with `X-ADC-Min-Commit` | B returns the new version; without header B may be stale; if not reached in 2 s → 504 | §6.1 |
| IT-API-07 | Mutation rate limit | T1 | 21 mutations in 60 s by `bob` | 21st → 429 + `Retry-After`; `alice` unaffected | 04 §4.3.1 |
| IT-API-08 | OpenAPI conformance | T1 | every T1 test response validated by middleware | zero schema violations; no runtime-specific field names in schemas (`kagent`, `agentgateway`, `EgressPolicy`, …) | NFR-010; AC-NEUT-02 (component cause) |
| IT-API-09 | Pagination across snapshot change | T1 | list with `limit=2`; commit in between | no duplicates/skips for unchanged names; `snapshotChanged: true` | 04 §4.3.1 |
| IT-API-10 | Reveal hygiene | T1 | E16 as permitted principal | `Cache-Control: no-store`; audit `revealValue` written before the response body (ordering asserted via capture timestamps); access log has no body | FR-016, FR-160; 04 C14 |
| IT-API-11 | Value ETag independence | T1 | description edit (object ETag) and rotation (value ETag `"v<n>"`) concurrently | both succeed; each conflicts only with its own version | 04 §4.3.5 E13 |
| IT-API-12 | Delete referenced | T1 | E8 on `stub-a` | 409 `referenced` with `referrers` list; no commit | FR-031; E8 |
| IT-API-13 | Credential create with value — ordering and compensation | T1 | (a) normal; (b) `git-http` rejects push | (a) `SecretWriter.Put` before commit, manifest `valueVersion: 1`; (b) 503 `gitUnavailable`, `SecretWriter.Delete` called, no canonical value left | E4 credentials; UC-2 5a; 08 I-7 |
| IT-API-14 | PushSecret slow | T1 | remote store; fake SecretWriter reports `StoreSynced=false` after 30 s | 202 with Credential state `Syncing` | 04 C5 failure modes |
| IT-API-15 | Connection with generated webhook secret | T1 | `POST /connections` with `generateWebhookSecret` | one commit with two files (Connection, Credential `<connection>-webhook` type `webhook-shared-secret`, adminEdit); response contains webhook URL(s) and the one-time value; a later GET never contains the value | §5.2; FR-043, FR-097 |
| IT-API-16 | Zero Models | T1 | create Worker with `modelRefs: []` | 201 with `status.warnings: ["NoModels"]`; no confirmation flag required | FR-073; E4 |
| IT-API-17 | Validation rules on save | T1 | Runtime Agent name collision (`a-b`+`c` vs `a`+`b-c`); Worker name 41 chars; FR-093 overlapping rules with different Credentials on one Worker; second Worker on a Helm-default webhook Connection; Connection and GitRepository with the same name; distinct Prompt refs over capability; rendered prompt > 256 KiB; harness change without confirmation | 422 with the matching `fieldErrors` code each | FR-030, FR-072, FR-093, FR-096, DM-INV-04/21/27 |
| IT-API-18 | Error hygiene | T1 | runtime error message with canary; Kubernetes error with Secret data in message | problem `detail` truncated, scrubbed, no canary | NFR-001; 04 §4.3.3 |
| IT-API-19 | Audit for every mutation | T1 | each successful mutation verb | one audit event with `commit_sha` = `X-ADC-Commit` | FR-160, FR-161 |

### 3.2 API ↔ GitOpsWriter ↔ git server — IT-GIT

Harness: T1 (`git-http`) for content assertions; T3 (Gitea + ArgoCD) where marked.

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-GIT-01 | One commit per change, path layout | T1 | create one object of each kind through the API | 6 commits; each touches exactly `console/<kind-plural>/<name>.yaml`; files contain only `apiVersion`, `kind`, `metadata` (name, namespace, labels, annotations), `spec` | FR-131; 05 §8.1 |
| IT-GIT-02 | Worker fan-out is one file | T1 | create Worker with 3 Models | one commit, one file; repository contains no object whose `apiVersion` is not `console.adc.dev/*` (tree scan) | FR-071, FR-131; ADR-001; AC-NEUT-01 (component cause) |
| IT-GIT-03 | Multi-object mutation | T1 | Connection + generated webhook Credential | one commit with 2 files; subject lists both refs (05 §8.3) | 05 §8.3 |
| IT-GIT-04 | Rotation commit | T1 | E15 rotate | one commit (verb `rotate`); diff limited to `spec.valueVersion` and `value-written-at|by` annotations + change-id | UC-14 step 2; E13–E16 |
| IT-GIT-05 | Flag commit | T1 | E11 | verb `set-flags`; body `flags: adminConnect false -> true`; `Console-Action: flags` | UC-11 step 3 |
| IT-GIT-06 | User identity trailer | T1 | same change by `bob` and `alice` | subject `… by sub-bob`; trailers `Console-Actor`, `Console-Role`, `Console-Change-Id` (= manifest annotation), `Console-Trace-Id` (= response `X-Trace-Id`); author/committer bot | FR-004, FR-131; NFR-050 |
| IT-GIT-07 | No secret material — full-history scan | T1 + T3 | run all IT-API, IT-PM, IT-ESO flows with canaries | canary scan of every blob in every commit and every commit message (raw, base64, base64url, hex, URL-encoded): zero matches | FR-041, FR-132; NFR-001 |
| IT-GIT-08 | Secret scan blocks commit | T1 | test-only hook places the just-generated webhook secret into the Connection `description` | 500 `secretLeakBlocked`; no commit; compensation deletes the generated value; alert metric +1 | FR-132; 04 §8.5 `ADCSecretScanBlocked` |
| IT-GIT-09 | Out-of-band commit, other object | T1 | foreign commit to `prompts/x.yaml`; API updates `workers/w` with fresh ETag | success after non-ff retry; history linear; foreign change preserved | §6.2; AC-GITOPS-06 (component cause) |
| IT-GIT-10 | Out-of-band commit, same object | T1 | foreign commit to `workers/w.yaml`; API update with old ETag | 412/409 per §8 I-6; foreign change preserved | FR-034 |
| IT-GIT-11 | Bootstrap empty repository | T1 | empty `gitops.path` | one commit `init console repository by <subject>` with `README.md` and `.gitkeep` per kind directory; second start makes no commit | UC-1 step 3; 05 §8.2 |
| IT-GIT-12 | Push hook | T1 | `POST /hooks/gitops` valid HMAC; invalid HMAC | 204 + immediate fetch (snapshot advanced); 401 and no fetch | E33; FR-135 |
| IT-GIT-13 | Shallow clone ancestry | T1 | 60 commits after the object's last change; ArgoCD revision is a descendant beyond depth 50 | lifecycle computation deepens/fetches as needed or treats revision as descendant via ArgoCD per-resource status; never reports `Committed` for an already-synced object | §6.1 rule 3; 04 C4 owned data |
| IT-GIT-14 | ArgoCD round trip | T3 | create Worker; observe ArgoCD | Application sync revision = commit; CR in `adc-objects` with matching change-id; status `Committed → Syncing → Synced` within `Tc_sync` (refresh annotation used) | FR-133, FR-134; ASM-02/03 |
| IT-GIT-15 | Branch protection compatibility | T3 | Gitea protects branch: only bot pushes, force-push disabled | console mutations succeed; console never force-pushes (server log) | D-Q-04; 05 L2 |

### 3.3 SecretWriter ↔ ESO materialisation — IT-ESO

Harness: T3 (real ESO with `adc-store` Kubernetes-backed ClusterSecretStore and `ext-fake` fake
provider store; ESO `refreshInterval` for fixtures `30s`).

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-ESO-01 | Console-managed value reaches consumers | T3 | create `stub-inference` (value canary) and Model `stub-a` referencing it | canonical Secret in `adc-secrets`; ExternalSecret `adc-cred-stub-inference` in `adc-runtime` `Ready=True`; materialised Secret value hash equals canary hash (compared via hash only); `Credential.status.materializations[]` ready; condition `SecretResolved=True` | ApplyCredential; ADR-005; FR-041 |
| IT-ESO-02 | PushSecret to a remote store | T3 | `secrets.pushToRemote=true` with a second Kubernetes-backed store acting as "remote" | PushSecret `Ready`; remote entry at `remoteKey` contains the value; `ValueMeta.StoreSynced=true` | Put; ADR-005 |
| IT-ESO-03 | External reference | T3 | `anthropic-inference`-like Credential `source.mode: external` on `ext-fake` | C6 creates ExternalSecret into `adc-secrets`; canonical Secret materialised; E13 → 409 `externallyManaged`; E17 → `force-sync` annotation bumped and refresh observed | UC-14 1a; Q-6; E17 |
| IT-ESO-04 | Unresolvable reference | T3 | external Credential with missing `remoteKey` | `SecretResolved=False, RemoteKeyNotFound`; lifecycle `Error` with sanitised ESO message; dependants `ReferencesResolved=False, ReferenceNotReady` | UC-2 5b; 06 §8; AC-CRED-05 (component cause) |
| IT-ESO-05 | Rotation propagation | T3 | E15 rotate `echo-a-token` | commit bumps `valueVersion`; after sync every ExternalSecret of it has `force-sync: "<n>"`; materialised Secrets in `adc-egress` updated within `Tc_rotate`; `status.observedValueVersion = n` | RefreshCredential; UC-14; ASM-05 |
| IT-ESO-06 | Webhook overlap window | T3 | rotate webhook secret with `overlapSeconds: 60` | `adc-system` Secret has `value` and `previous`; `previous` removed after expiry + refresh | Q-13; 06 §3.1 |
| IT-ESO-07 | basic encoding via ESO template | T3 | GitRepository with token Credential (`basicUsername: x-access-token`) and a basic-auth Credential | materialised keys `basic.x-access-token` = b64(`x-access-token:value`) and `basic` = b64(`user:password`) | 06 §3.1; DM-INV-14 |
| IT-ESO-08 | Delete Credential | T3 | delete unreferenced console-managed Credential | after sync: canonical Secret, PushSecret, consumer ExternalSecrets/Secrets gone; remote entry deleted (ASM-04) | FR-045; DM-INV-24 |
| IT-ESO-09 | Orphan sweep | T2 | canonical Secret without Credential older than grace (fake clock, grace 10 min) | deleted; younger orphan kept | §6.3 |
| IT-ESO-10 | Least privilege | T2 | SubjectAccessReview for `adc-console`, `adc-controller`, `adc-webhook-receiver` SAs against Helm-rendered RBAC | `adc-console`: Secrets only in `adc-secrets`; receiver: only label-selected Secrets in `adc-system` (list with other label denied by RBAC + selector); controller: as §7.5 (see §8 I-30/I-31 for gaps) | NFR-006; §7.5 |

### 3.4 Runtime Adapter ↔ kagent / agentgateway / ESO CRDs (golden) — IT-RAG

**Conventions.** Input: console manifests in `test/fixtures/golden/<case>/input/*.yaml` plus
Helm values `test/fixtures/helm/values-golden.yaml`. The test runs C6 + C7 against T2 envtest
and dumps every object labelled `app.kubernetes.io/managed-by=adc-runtime-adapter` (plus status
writes on console CRs) to canonical YAML; compared to
`test/fixtures/golden/<case>/expected/<namespace>/<kind>-<name>.yaml`. Normalisation: generated
tokens → `<redacted:token>`, change-id/timestamps/UIDs → placeholders. Expected files follow
**06 §1–§9** (field-level mapping authority per 04 §3.7); where 04 and 06 disagree the golden
follows 06 and the disagreement is listed in §8. Every expected file is additionally applied to
a T3 cluster in IT-RAG-27/28 so goldens cannot encode objects the real controllers reject.

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-RAG-01 | Model basic | T2 | G-MODEL-BASIC | `ModelConfig adc-model-stub-a` (provider Anthropic, `model`, `anthropic.baseUrl`, `anthropic.maxTokens`, `apiKeySecret: adc-cred-stub-inference`, key `value`, `stream: true`) + ExternalSecret in `adc-runtime` | ApplyModel; 06 §3.2 |
| IT-RAG-02 | Reasoning not applied | T2 | G-MODEL-REASONING (`reasoningLevel: high`) | no reasoning field in ModelConfig; Model status warning/condition (name per §8 I-15) | ADR-008; 06/GAP-1; AC-MODEL-05 (cause) |
| IT-RAG-03 | Claude-family harness variant | T2 | G-MODEL-CLAUDE-HARNESS (Worker profile `claude`) | extra `adc-model-<m>-claude` with only provider/model/apiKeySecret/baseUrl; `unappliedSettings` lists maxTokens | 06 §3.2, 06/GAP-2 |
| IT-RAG-04 | Prompt library ConfigMap | T2 | G-PROMPT (text incl. `p-template-literal`) | `adc-prompt-<p>` labelled `kagent.dev/prompt-library: "true"`, text verbatim (trailing newlines trimmed); generated only when referenced by a Worker with ≥ 1 Runtime Agent | 06 §3.3; ADR-007 |
| IT-RAG-05 | Chain mapping | T2 | G-WORKER-CHAIN: `[p-base, inline "INLINE-1", p-style, p-base]` | `dataSources` = distinct Prompts in first-use order + `adc-worker-<w>`; `systemPrompt` = include lines only (regex check), blank-line separated, `p-base` included twice; inline text only in `adc-worker-<w>` key `inline-2` | 06 §5.1; FR-062/063 |
| IT-RAG-06 | Fan-out two Models | T2 | G-WORKER-FANOUT | per Runtime Agent: Agent, AgentTemplate, EgressPolicy `<a>-egress`, ExternalSecret `<a>-gw-token`; key `<a>` in `adc-gwkeys-<c>` for each attached Connection | FR-071; 06 §1.2, §2.4 |
| IT-RAG-07 | No outbound Connections | T2 | G-WORKER-NO-EGRESS | no EgressPolicy and no `egressPolicyRefs` (06 §3.6) — see §8 I-5 | 06 §3.6; 06/GAP-17 |
| IT-RAG-08 | Zero Models | T2 | G-WORKER-ZERO-MODELS | no runtime objects; Worker condition `RuntimeAgentsReady=False, NoModels`; phase `Synced` | FR-073; 05 §3.6 |
| IT-RAG-09 | Single-origin Connection | T2 | G-CONN-ECHO-A-ITEMS | `AgentgatewayBackend echo-a-items-main` (static host/port 443, TLS + caBundle); `HTTPRoute echo-a-items-main` (one `matches[]` per method, `PathPrefix /c/echo-a-items/main/items`, `URLRewrite` hostname + `ReplacePrefixMatch`, `RequestHeaderModifier remove X-ADC-Gateway-Token`); access policy `…-access` with `apiKeyAuthentication`; credential policy per rule with `sectionName` | 06 §3.4; FR-090/092/094 |
| IT-RAG-10 | Multi-origin Connection | T2 | G-CONN-OBSERVABILITY (Loki/Tempo/Thanos/Alertmanager) | one Backend/HTTPRoute/access policy per origin; distinct path prefixes | Q-22; 06 §2.3 |
| IT-RAG-11 | Same origin, different Credentials | T2 | G-CONN-SAME-ORIGIN (`echo-a-items`, `echo-a-admin`) | separate routes/policies; each credential policy references its own `adc-cred-*` | inputs §1; FR-093 |
| IT-RAG-12 | GitRepository rw-branch | T2 | G-GITREPO-RW | effective rules for `git` origin (info-refs, upload-pack, receive-pack) and `api` origin; git rules `Basic` (`basic.x-access-token`); `adc-worker-<w>` keys `git.<c>.<m>` per Runtime Agent with branch prefix `kagent/<w>/<m>/` | FR-110…FR-113; 06 §3.5, §5.2 |
| IT-RAG-13 | GitRepository ro-api | T2 | G-GITREPO-RO-API | API rules only; generated section contains API-usage instructions and **no** clone commands (pending §8 I-27) | FR-112; 08 I-5 |
| IT-RAG-14 | Inbound-only Connection | T2 | G-CONN-WEBHOOK | ExternalSecret `adc-cred-<secret>` in `adc-system` with `value` + `previous`; no agentgateway objects | 06 §3.4, §9.3 |
| IT-RAG-15 | Worked example parity | T2 | G-WORKED-EXAMPLE (06 §9 inputs) | object set and counts equal 06 §9.4 (adc-runtime: 2 Agents, 2 AgentTemplates, 2 EgressPolicies, 2 ModelConfigs, 3 ConfigMaps, 3 ExternalSecrets; adc-egress: 3 Backends, 3 HTTPRoutes, 9 Policies, 4 ExternalSecrets; adc-system: 1 ExternalSecret) | 06 §9 |
| IT-RAG-16 | Status back-mapping table | T2 | write fixture statuses `test/fixtures/runtime-status/*.yaml` onto generated objects: Agent `Accepted=False`, `ResolvedRefs=False`, `EgressPoliciesApplied=False` (each kagent reason), `Compatible=False`, `Ready` True/False, revision lag, warnings, `observedGeneration` lag; ModelConfig conditions and `secretHash`; HTTPRoute parent conditions; ExternalSecret `Ready=False` | console conditions/reasons and `runtimeAgents[]` exactly per 06 §8; messages sanitised (no Secret data) | 06 §8; FR-075, FR-134 |
| IT-RAG-17 | Aggregation | T2 | 2 agents: both Ready / one Ready / none | Worker `Ready` / `Degraded` (`SomeRuntimeAgentsNotReady`) / `Error` (`NoRuntimeAgentsReady`) | FR-075; 05 §3.6 |
| IT-RAG-18 | GC on delete | T2 | delete Worker CR (finalizer `console.adc.dev/runtime-cleanup`) | all objects with `owner-kind=Worker, owner-name=<w>` in `adc-runtime`/`adc-egress` deleted, gateway-key entries removed, then finalizer removed; same for Model, Prompt, Connection, Credential owners | FR-076; 06 §1.4 |
| IT-RAG-19 | GC on Model removal | T2 | remove one Model from Worker | only that agent's Agent, AgentTemplate, EgressPolicy, token ExternalSecret and `adc-gwkeys-*` key removed | FR-074; 06 §1.4 step 2 |
| IT-RAG-20 | Orphan sweep | T2 | create labelled object with non-existent owner; controller restart between steps | deleted after grace (10 min, fake clock) | §6.3; 06 §1.4 step 3 |
| IT-RAG-21 | Harness immutability → recreate | T2 | change `harnessProfile` with API confirmation | Agent deleted then recreated with same name, new UID; AgentTemplate updated in place; other agents untouched | 06/GAP-5; DM-INV-27; ADR-008 |
| IT-RAG-22 | Drift repair | T2 | edit generated HTTPRoute path; delete ConfigMap `adc-worker-<w>`; add a foreign label | restored by next reconcile (≤ resync); foreign labels on generated objects left alone unless in the adapter's field set | §6.3 |
| IT-RAG-23 | No-op reconcile | T2 | reconcile unchanged world 10× | zero writes; `runtimeSpecHash` unchanged; flag-only console change causes no runtime write | 05 §2.2 point 3, §2.4 |
| IT-RAG-24 | Ownership metadata | T2 | all goldens | every generated object has the 06 §1.3 labels/annotations; none has ArgoCD tracking labels | 06 §1.3 |
| IT-RAG-25 | Last-known-good on invalid input | T2 | out-of-band Worker change that violates DM-INV-18 (or references a missing Prompt) | runtime objects unchanged; `Valid=False` / `ReferencesResolved=False`; no deletes | 05 §9 step 4; 04 C6 failure modes |
| IT-RAG-26 | Prompt change propagation | T2 | edit Prompt text | only `adc-prompt-<p>` ConfigMap changes; whether an Agent revision bump is also written follows SP-18 outcome (golden parameterised) | FR-066; SP-18 |
| IT-RAG-27 | Goldens accepted by real kagent | T3 | apply each kagent golden (with `stub-llm` endpoint) via the adapter | every Agent `Accepted=True`, `ResolvedRefs=True`, `EgressPoliciesApplied=True`, `Ready=True` within `Tc_ready`; ModelConfig `Accepted` | goldens validity; R-05 |
| IT-RAG-28 | Goldens accepted by real agentgateway | T3 | apply agentgateway goldens | every HTTPRoute parent `Accepted=True`, `ResolvedRefs=True`; gateway config contains the routes (admin config dump) | goldens validity |
| IT-RAG-29 | Runtime-neutral console status | T2 | all goldens | console CR `.status` contains no runtime kind names/API groups (string scan for `kagent`, `agentgateway`, `api.kagent.dev`, `ModelConfig`, `HTTPRoute`) except sanitised runtime messages in `message` fields | NFR-010; AC-NEUT-02 (cause) |

### 3.5 Console controller core (C6) — IT-CTRL

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-CTRL-01 | Re-enqueue on dependency change | T2 | change Prompt, Model, Connection, GitRepository, Credential used by Workers W1, W2 | both Workers reconciled (field-index lookups), unrelated Workers not | FR-052, FR-066, FR-101 |
| IT-CTRL-02 | In-use finalizer | T2 | delete referenced Prompt CR directly (break-glass user) | CR stays with deletionTimestamp; finalizer `console.adc.dev/in-use` kept until the referrer is removed; lifecycle `Deleting` → `Error/InUse` after 5 min | FR-031; DM-INV-22 |
| IT-CTRL-03 | Out-of-band missing reference | T2 | Worker CR referencing absent Prompt applied (sync order) | `ReferencesResolved=False, ReferenceNotFound`; becomes `True` when Prompt appears, no restart | 05 §2.5; DM-INV-06 |
| IT-CTRL-04 | Status fields | T2 | any reconcile | `observedGeneration`, `observedChangeId`, `runtimeSpecHash`, conditions `Synced/Valid/ReferencesResolved/RuntimeReconciled/Ready`, Worker `renderedPromptHash` == SHA-256 of E19 output | 05 §2.4; FR-065 |
| IT-CTRL-05 | Status-only writer | T2 | controller attempts spec write (fault-injected code path) | denied by VAP (05 §2.5) | 05 §2.5 |
| IT-CTRL-06 | Non-retriable vs retriable | T2 | adapter returns `*UnsupportedError`; then `*UnavailableError` | `Ready=False, reason=<code>` without requeue storm (≤ 1 retry/5 min); retriable → exponential back-off | 04 C6 failure modes |
| IT-CTRL-07 | Collision re-check | T2 | out-of-band commit creating a Runtime Agent name collision that bypassed admission (webhook disabled) | `Valid=False, RuntimeAgentNameCollision`; adapter does not generate the colliding agent | DM-INV-05 |

### 3.6 Admission webhook and policies (C8) — IT-ADM

Harness: T2 envtest with the Helm-rendered ValidatingAdmissionPolicies/bindings, CRDs with CEL,
and the validating webhook served by the test process. Requests are made by impersonating:
`argocd-application-controller` SA, `adc-controller` SA, user `mallory` (no special group),
user `breakglass` (group `adc:break-glass`).

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-ADM-01 | Writer restriction | T2 | `mallory` creates/updates/deletes a Worker CR; ArgoCD SA; break-glass | denied with "managed through the console" message; allowed; allowed | 05 §2.5; §7.2 |
| IT-ADM-02 | Flag change by non-admin rejected (cluster path) | T2 | `mallory` patches `spec.permissions.adminEdit=false` on Model `stub-a` (kubectl edit) | denied by writer policy; object unchanged | FR-010; 05 L3 |
| IT-ADM-03 | Flag change via git cannot be role-checked at admission | T2 | ArgoCD SA applies a Model with changed `spec.permissions` (simulating an out-of-band commit) | **accepted** (documented limitation; human role unknown); console marks the change as not console-authored (commit lacks `Console-Role: admin`) — checked by the optional L2 CI job (DM-Q-1) in IT-GIT, not here | 05 §2.2 L2/L3; T-07 |
| IT-ADM-04 | Controller limited to status/finalizers | T2 | `adc-controller` SA updates spec; status; finalizers only | denied; allowed; allowed | 05 §2.5 |
| IT-ADM-05 | Name and length (CEL) | T2 | Worker 40/41 chars; Model 22/23; Prompt 63/64; uppercase; trailing dash | boundary accept/reject per FR-030 | FR-030; DM-INV-01/02 |
| IT-ADM-06 | Intra-object invariants (CEL) | T2 | Credential `type` change; `webhook-shared-secret` with `mode: external`; chain item with both/neither; duplicate `modelRefs`; `inbound.targetModel` not in `modelRefs`; Connection without egress and inbound; Prefix path ending in `/`; binding `encoding: basic` with `in: query`; description 1 025 chars; Prompt text 64 KiB + 1 | rejected each with the CEL message of 05 | DM-INV-14/17/19/20/28/29; UC-4 2b |
| IT-ADM-07 | No inline secret value | T2 | Credential manifest with `spec.value: CANARY…` applied with server-side field validation `Strict` and with ArgoCD's apply mode | rejected (strict) or pruned (never stored: GET shows no field, etcd dump has no canary) | FR-041; T-03 |
| IT-ADM-08 | Runtime Agent name collision webhook | T2 | existing Worker `a-b` with Model `c`; apply Worker `a` with Model `b-c`; then apply Model creation that would collide (05 DM-INV-05) | Worker denied; Model case per §8 I-28 (08 I-4: cannot collide on create) | FR-072; DM-INV-05 |
| IT-ADM-09 | Helm-default Webhook ID uniqueness at admission | T2 | second Worker selecting a `helm-default` Connection for inbound | expected outcome parameterised: denied (04 C8) or accepted with `Valid=False` (05 §9) — §8 I-13 | FR-096; DM-INV-16 |
| IT-ADM-10 | Webhook down / slow | T2 | stop webhook server; delay 6 s | apply fails (`failurePolicy: Fail`; timeout 5 s); VAP-only rules still enforced | 04 C8 failure modes |
| IT-ADM-11 | References not checked at admission | T2 | ArgoCD SA applies Worker before its Prompt (reverse sync-wave) | accepted; controller reports `ReferencesResolved=False` (IT-CTRL-03) | 05 §2.5 |

### 3.7 Runtime Adapter ↔ agentgateway with real traffic — IT-EGW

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
| IT-EGW-09 | Injection methods | T3 | bindings: `Bearer {{value}}`; custom header `X-Api-Key: {{value}}`; `token {{value}}`; basic-auth Credential; token + `basicUsername`; `in: query` | headers as configured; basic = b64(user:secret); query → route not generated + `NotSupported` condition until V-7 (SP-19) | FR-090; DM-INV-14; 06/GAP-13 |
| IT-EGW-10 | Credential rotation picked up | T3 | rotate `echo-a-token` | origin sees the new value within `Tc_rotate`; no gateway restart; no request ever carries an empty credential | UC-14; GAP-07 (SP-07) |
| IT-EGW-11 | Gateway token rotation with grace | T3 | admin rotate gateway tokens for `at-beta` (D-Q-14 surface) | old and new tokens accepted during grace, old rejected after; agent calls succeed throughout | 04 §7.4 / 06 §2.4 step 5 |
| IT-EGW-12 | TLS origination | T3 | origin with test CA via `caBundleRef`; Connection without CA; `insecureSkipVerify: true` request via API | TLS succeeds; without CA → 503/handshake error and no plaintext fallback; API 422 unless Helm `egress.allowInsecureTLS` | 06 §3.4; 05 TLSSpec |
| IT-EGW-13 | Path normalisation / traversal | T3 | `/c/echo-a-items/<o>/items/../admin`, `%2e%2e`, `//admin`, `/c/echo-a-items/../echo-a-admin/…`, encoded slash `%2F` | either normalised to an allowed path within the same Connection or denied; never reaches `/admin` with Connection A's credential and never reaches another Connection's route with the caller's token | FR-091; NFR-003 |
| IT-EGW-14 | No cross-host redirect following | T3 | origin returns `302 Location: https://echo-b.test/x` | 302 relayed to agent; gateway does not follow; no record on `echo-b.test` | 06/GAP-12 |
| IT-EGW-15 | kagent EgressPolicy blocks bypass (agent probe) | T3 | `stub-llm` script: agent calls `https://echo-b.test/` directly and `http://adc-egress…` with the placeholder header | direct call denied (no record); gateway call succeeds with token injected (placeholder replaced) | ADR-003; FR-091; GAP-02 (SP-02) |
| IT-EGW-16 | Access log for denials | T3 | IT-EGW-02/03/06 | agentgateway access log entries with route/rule name, status, `trace_id`; collector derives `adc.connection` and `adc_egress_requests_total{outcome="denied"}` | FR-153; GAP-13 (SP-13) |
| IT-EGW-17 | Inference path independent of Connections | T3 | Worker with zero Connections invokes `stub-llm` | inference succeeds (implicit, key injected by kagent); `stub-llm` sees the canary key, agent never reads it (agent env/files scan) | FR-053; GAP-03 (SP-03) |

### 3.8 InvocationService ↔ kagent A2A — IT-A2A

Harness: T3 (real kagent, `stub-llm`), console installed with sync timeout 5 s, stream idle 5 s.

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-A2A-01 | Sync | T3 | E20 sync `#script:answer OK-1` | 200 `Succeeded`, output `OK-1`, `traceId`, `usage` when available (SP-08) | FR-081; ADR-006 |
| IT-A2A-02 | SSE relay | T3 | E20 `Accept: text/event-stream`, `#script:stream 5 200` | first SSE event `invocation`; then thinking/partial events in `seq` order (mapping per SP-09); `final`; headers `X-Accel-Buffering: no`, `Cache-Control: no-store`; keepalive comment with a 20 s `#script:delay` | FR-082; E20 |
| IT-A2A-03 | Streaming overhead | T3 | 50 runs; timestamps from `stub-llm` emission vs SSE receipt at the test client (same node) | p95 added latency ≤ 500 ms (component approximation of NFR-043; 08 I-11) | NFR-043 (§7.2) |
| IT-A2A-04 | Async with push | T3 | E20 async; kagent push enabled (SP-04 config) | 202 + `Location`; push callback received on `/internal/a2a/push/<token>`; E21/E22 report `Succeeded` with output re-read via `GetTask` | FR-083; ADR-006; GAP-04 |
| IT-A2A-05 | Async polling fallback | T3 | kagent push disabled | E21 reaches `Succeeded` via `GetTask` polling within 35 s | GAP-04 |
| IT-A2A-06 | Sync timeout | T3 | `#script:delay 30` | 504 `invocationTimeout` with invocation id; `CancelTask` sent; E21 later shows `Canceled` (or `Succeeded` if kagent ignores cancel — recorded) | FR-081; UC-9 3a |
| IT-A2A-07 | Stream cancel | T3 | E23 during `#script:stream 50 200` | `CancelTask`; SSE `final` with state `Canceled`; `stub-llm` stops receiving continuation calls | FR-082; AC-INVOKE-04 (cause) |
| IT-A2A-08 | Client disconnect continues task | T3 | close SSE after 2 events | task completes; E21 `Succeeded` | UC-9 3c |
| IT-A2A-09 | Session busy | T3 | two concurrent sync calls with the same `contextId` | one 200, one 409 `sessionBusy` | research §6; E20 |
| IT-A2A-10 | Identity forwarding | T3 | `bob` starts async; `carol` E21 on it; kagent session owner via `ListTasks` as kagent admin | `carol` 404; kagent session owner = `sub-bob` | ADR-006 (I-01); GAP-05 (SP-05) |
| IT-A2A-11 | Webhook principal | T3 | invocation started by receiver | kagent session owner `webhook:<connection>` | FR-099; UC-10 |
| IT-A2A-12 | Runtime failure | T3 | `#script:fail` | `Failed` with sanitised `error.message`; audit outcome `failed` | UC-9 3b |
| IT-A2A-13 | Not-ready agent | T3 | Agent `Ready=False` (ModelConfig pointing to unreachable endpoint) | 409 `runtimeAgentNotReady` with reason | UC-9 1a |
| IT-A2A-14 | A2A port isolation | T3 | Pod in `default` namespace curls kagent `:8083` | connection refused/timeout (NetworkPolicy); Pod in `adc-system` succeeds | GAP-05; R-03; §7.2 |
| IT-A2A-15 | Recent invocations | T3 | 3 invocations by `bob`, 1 webhook; E24 as `carol` | only the webhook one (and none of `bob`'s); behaviour of `ListTasks` filtering recorded (SP-10) | FR-083; GAP-10 |

### 3.9 Webhook Receiver (C11) — IT-WR

Harness: T1 (receiver in-process with envtest-free fake informers, `fake-a2a`, fake clock) unless
marked T3 (through `adc-ingress` with `hook-sender`).

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-WR-01 | Valid HMAC dispatch | T1 + T3 | `hook-sender valid` to `/webhooks/hook-main/at-hook` | 202 `{invocationId, traceId}`; one A2A `SendMessage` with `returnImmediately`, caller `webhook:hook-main`, target `at-hook-<targetModel or first model>`; audit `invoke` actor `webhook:hook-main` | FR-095, FR-099; E31 |
| IT-WR-02 | Invalid / missing / tampered signature | T1 | modes `wrong-secret`, `missing-signature`, `tampered-body` | 401 problem with only `type,title,status,traceId`; no dispatch; audit `webhookReject`; `adc_webhook_requests_total{outcome="unauthorized"}` and `adc_webhook_verify_failures_total{reason}` | FR-098; NFR-005 |
| IT-WR-03 | Delivery-ID replay | T1 | same body + `X-GitHub-Delivery` twice within 10 min; again after 11 min | first 202; second: no dispatch, outcome `duplicate` (response code per §8 I-22); after window: dispatched | E31 at-most-once; FR-098 |
| IT-WR-04 | Timestamp replay window | T1 | Connection with timestamp header; stale timestamp | 401 `stale_timestamp` | FR-098 (§7.2) |
| IT-WR-05 | Unknown targets, no leakage | T1 | unknown connection; known connection + unknown id; inbound disabled; Worker with zero Models; Worker not selecting this Connection | 404 with byte-identical bodies (except `traceId`); median latency difference between unknown-connection and bad-signature cases < 1 ms over 2 000 requests (dummy HMAC) | UC-10 3a; FR-073; 08 I-8 |
| IT-WR-06 | Helm-default Webhook ID | T1 | `hook-default` (`helm-default`, Helm `webhooks.defaultId: adc-default`) selected by one Worker | `/webhooks/hook-default/adc-default` dispatches to that Worker; `/webhooks/hook-default/<worker-name>` → 404 | FR-096; inputs §5 |
| IT-WR-07 | Payload mapping | T1 | JSON body; form-encoded body; binary body; headers incl. non-allow-listed `Authorization`, `Cookie` | A2A message per the payload rule (04 §3.11 or 05/06 `payload`, §8 I-11): JSON as data part / non-JSON as text; only allow-listed headers forwarded; `Authorization`/`Cookie` never forwarded | FR-099 |
| IT-WR-08 | Body size | T1 | exactly 1 MiB; 1 MiB + 1 B; chunked body without length exceeding limit | 202; 413; 413 (stream cut, no HMAC on partial data) | UC-10 3c |
| IT-WR-09 | Failure rate limit | T1 | 11 failures from IP X in 60 s; valid requests from X after; failures from IP Y | 11th → 429 `rate_limited`; valid requests from X still accepted (failure bucket only — confirm, §8 I-22); Y unaffected; bucket resets after 60 s | NFR-005 |
| IT-WR-10 | Secret rotation overlap | T1 + T3 | rotate with overlap 60 s; send with old and new secret | both accepted during overlap (`UsedPrevious` metric/log); old rejected after `previousUntil` | Q-13; FR-100 |
| IT-WR-11 | Config reload without restart | T3 | new Worker selects `hook-main` inbound; Secret rotated; Connection disabled inbound | endpoint live within `Tc_sync + 10 s`; new secret effective after ESO refresh; disabled → 404; receiver Pod restartCount 0 | FR-100 |
| IT-WR-12 | Runtime unavailable | T1 | `fake-a2a` refuses connections | 503 with `Retry-After: 30`; outcome `unavailable` | UC-10 3d |
| IT-WR-13 | Readiness | T1 | informers/Secret cache not synced | `/readyz` 503; requests 503 | E34 |
| IT-WR-14 | Target Runtime Agent | T1 | `inbound.targetModel: stub-b`; unset | dispatch to `at-hook-stub-b`; unset → first of `modelRefs` | Q-11; DM-INV-28 |
| IT-WR-15 | header-token mode | T1 | `signature.scheme: header-token`, header `X-Webhook-Token`, prefix `Token ` | valid 202; missing prefix 401 | FR-098 |
| IT-WR-16 | Independence from console | T3 | scale `adc-console` to 0; send valid webhook | 202 and task runs | NFR-031; ADR-004 |

### 3.10 Connector Catalog (each MVP connector) — IT-CC

Harness: T1 for instantiate + API validation; T2 server-side dry-run of the draft against the
console CRD schema; adapter goldens `test/fixtures/catalog/<connector>/<variant>/expected/**`;
T3 acceptance by agentgateway (+ `echo-origin` impersonation for egress smoke, 08 §3.3).
Each row: instantiate with `params.json` → assert draft equals `draft.yaml` → bind Credential
fixtures to slots → create via E4 → adapter output equals golden → (T3) routes `Accepted`, one
allowed and one denied probe against `echo-origin` impersonating the target host.

| ID | Connector / variants | Specific assertions | Traces-to |
|---|---|---|---|
| IT-CC-01 | Git provider GitHub `ro-api` | produces GitRepository; API rules only under `/repos/<owner>/<repo>`; no git origin | FR-110, FR-120; AC-CAT-02 |
| IT-CC-02 | Git provider GitHub `ro-git` | info-refs + `git-upload-pack` only; `git-receive-pack` denied | FR-110; AC-CAT-03 |
| IT-CC-03 | Git provider GitHub `rw-branch` | adds `git-receive-pack`; branch prefix template present in generated section; status warning that branch enforcement is provider-side (06/GAP-8) | FR-113; AC-CAT-04 |
| IT-CC-04 | CI/CD GitHub Actions read-only / read-only+trigger | trigger variant adds `POST …/actions/workflows/*/dispatches`; notes "not enforced" present | inputs §9; AC-CAT-05 |
| IT-CC-05 | Kubernetes cluster EKS read-only | rules exclude `/api/v1/secrets` and `/api/v1/namespaces/*/secrets` (probe to secrets path denied); only GET/LIST-style methods | inputs §9; AC-CAT-06 |
| IT-CC-06 | Issues GitHub Issues read-only | GET only under issues paths | AC-CAT-07 |
| IT-CC-07 | Observability (Loki+Tempo+Thanos+Alertmanager) | one Connection, 4 origins, 4 prefixes; per-backend optional tokens | Q-22; AC-CAT-08 |
| IT-CC-08 | Elasticsearch API key, per index | index pattern rules; rw variant allows writes only on the configured index; root multi-index endpoints (`/_search`, `/_msearch`) denied | inputs §9; 08 I-10; AC-CAT-09 |
| IT-CC-09 | SonarQube | read-only API paths; token header | AC-CAT-10 |
| IT-CC-10 | Nexus | read-only; basic-auth slot | AC-CAT-11 |
| IT-CC-11 | Container registry GHCR read-only | registry GET/HEAD manifests/blobs; push (`PUT`, `POST …/uploads`) denied | AC-CAT-12 |
| IT-CC-12 | Cloud provider AWS restricted read-only | **blocked by SP-06** (SigV4); until then: template renders, adapter reports `UnsupportedError`/`NotSupported`, no route generated | GAP-06; AC-CAT-13 |
| IT-CC-13 | Template upgrade does not change instances | instantiate v1, ship v2 of the same template, restart | existing Connection unchanged (git diff empty); UI/E26 offers "re-apply vN" only | FR-121 (§7.2); AC-CAT-14 |

### 3.11 PromptRenderer (C13) integration — IT-PRS

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-PRS-01 | Ordering | T1 | E18 with chain `[p-style, inline A, p-base, inline B]` | segments in exactly that order, separated by `"\n\n"`; then generated sections (connections, then one per GitRepository in Worker order) | FR-062, FR-063 |
| IT-PRS-02 | Inline text annotation | T1 | same | inline segments named `inline[1]`, `inline[3]` (1-based per 06 §5.1 key `inline-<i>`); source `inline` | FR-065 |
| IT-PRS-03 | Template escaping end-to-end | T2 + T3 | Worker with `p-template-literal` and inline `{{ .Values }} {{include "x/y"}}` | E18 text contains the literal bytes; generated `systemPrompt` contains include lines only (regex `^(\{\{include "[a-z0-9-]+/[a-z0-9.-]+"\}\})?$` per line); T3: `stub-llm #script:echo-system` returns the literal bytes unchanged | FR-063; I-05 (04); 08 I-15; AC-PROMPT-10 (cause) |
| IT-PRS-04 | Generated-section injection safety | T1 | GitRepository default branch / description containing `{{`, backticks, newline + `## Fake section` | rejected by validation (branch pattern) or rendered as inert text inside its section (description) | 06 §5.2 |
| IT-PRS-05 | Include limit | T1 + T2 | Worker with capability-limit distinct Prompts, +1, and limit+5 duplicates of one Prompt | accepted; 422 with adapter capability message; duplicates do not count | DM-INV-21; §8 I-4 |
| IT-PRS-06 | Preview equals deployed | T2 | for each `test/fixtures/prompts/*.input.yaml`: E18 output vs resolving the generated `systemPrompt` includes against the generated ConfigMaps | byte-identical; SHA-256 equals `Worker.status.renderedPromptHash` | FR-065; 04 C13 |
| IT-PRS-07 | Whitespace normalisation | T1 + T2 | Prompt text with trailing newlines, CRLF, leading BOM, NUL | identical normalisation in preview and ConfigMap (trailing newlines trimmed; CRLF preserved; NUL rejected) | 06 §3.3 |
| IT-PRS-08 | Per-model branch prefix | T1 | preview with `model` absent vs deployed per agent | preview shows `kagent/<w>/<model>/` placeholder; deployed keys contain the concrete model | FR-113; Q-14 |
| IT-PRS-09 | Preview latency | T1 | 256 KiB chain via E18 | p95 server time ≤ 100 ms (UI debounce 150 ms → NFR-045 budget) | NFR-045 |

### 3.12 Telemetry (C15) — IT-TEL

Harness: T1 with in-memory exporters; T3 with the collector file exporter (all signals).

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-TEL-01 | Mutation span tree | T1 | PUT Worker | `HTTP PUT /api/v1/workers/{name}` → `adc.api.mutation` → `adc.authz.decide`, `adc.validate`, `adc.gitops.commit`, `adc.audit.record`, `adc.argocd.refresh`; attrs `adc.kind`, `adc.name`, `adc.commit.sha`, `adc.authz.allowed`; `enduser.pseudo_id` = 16-hex HMAC, raw subject absent from all attributes | 04 C2 telemetry, §8.2 |
| IT-TEL-02 | Invocation spans | T1 | sync, stream, async | `adc.invoke` with `adc.worker/model/runtime_agent/invocation_id/invocation.mode/trigger`; child `a2a.SendMessage`/`SendStreamingMessage` with `rpc.system=jsonrpc`, `a2a.task.id`; baggage keys only `adc.*` | §8.1, §8.2; FR-085 |
| IT-TEL-03 | Webhook spans | T1 | valid and invalid webhook | `adc.webhook.receive` (attrs connection, webhook id, outcome, verify method) with child `adc.webhook.verify` | §3.11 telemetry |
| IT-TEL-04 | Controller spans | T2 | reconcile Worker | `adc.reconcile` → `adc.adapter.apply` (attrs `adc.runtime=kagent`, sub-reconciler, runtime agent) | 04 C6/C7 telemetry |
| IT-TEL-05 | Trace continuity console → kagent → agentgateway → origin | T3 | E20 sync with `#script:http GET echo-a-items /items/1` | one trace id shared by: console `adc.invoke`, kagent agent spans (child), agentgateway egress route span, and the `traceparent` recorded by `echo-origin`; parent/child links unbroken (SP-11) | FR-151; G-6; AC-OBS-01 (cause) |
| IT-TEL-06 | Webhook → kagent continuity | T3 | `hook-sender valid` with `traceparent` | receiver span continues the incoming trace (or ingress span), kagent spans are children | FR-151 |
| IT-TEL-07 | Async push link | T3 | async invocation | push-callback span is a new trace with a span link to the invocation span; logs of both carry `invocation_id` | §8.1 |
| IT-TEL-08 | Metrics exported | T1 + T3 | exercise all flows | every metric of 04 §8.3 present with documented labels in Prometheus remote-write capture; `/metrics` reachable on :9090 in-cluster only (not via ingress) | FR-153; NFR-021 |
| IT-TEL-09 | Cardinality rule | T1 | scan all metric label values | no IdP subject, invocation id, task id, trace id or free text in labels | §8.3 cardinality rule |
| IT-TEL-10 | Log schema and correlation | T1 + T3 | sample logs | required fields present; `trace_id`/`span_id` match the active span; audit events routed to Loki stream `audit` (collector routing) | FR-152, FR-162; §8.4 |
| IT-TEL-11 | No secrets in telemetry | T3 | after the full T3 run: canary scan of the collector file export (traces, metrics, logs), Pod logs, Kubernetes Events | zero matches; redaction hook drops attributes matching the secret key regex; HTTP access logs contain no bodies for `/credentials/*/value*` and `/webhooks/*` | FR-155; NFR-001; T-04 |
| IT-TEL-12 | Content capture policy | T1 | prompt 10 KiB | logs contain no prompt/response text; spans contain ≤ 4 KiB truncated text when `contentCapture.spans=true`, none when false | FR-155, Q-21 |
| IT-TEL-13 | Parent-based sampling | T1 | incoming `traceparent` with sampled=0 / =1; ratio 0.2 | honours parent decision; root sampling ≈ ratio over 10 000 roots | 04 C15 |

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
| IT-UI-05 | Zero-Model warning | Save with empty Models list | dialog text "No Models selected — this Worker will have no runnable agents." with "Save anyway" / "Cancel"; Cancel → no request; Save anyway → POST without extra flag; after save invocation panel disabled with the same explanation | inputs §4; UC-8; UI-8, UI-10 |
| IT-UI-06 | UI follows `allowedActions`, not flags | MSW returns a resource whose flags say editable but `allowedActions.update=false` (and vice versa) | UI follows `allowedActions` in both cases | FR-005; 04 C1 |
| IT-UI-07 | Protected associations | chain with `p-safety` (adminRelate) as `bob` | lock icon with explanation naming the flagged side; remove/edit disabled; dragging unprotected items around it allowed; moving it disabled | UI-6; FR-020 |
| IT-UI-08 | Denial and conflict rendering | MSW 403 with 3 violations; 412/409 | all violations listed in human-readable form naming flag and resource; conflict dialog offers reload/diff | UI-14; FR-023 |
| IT-UI-09 | Read-only rendering | `update=false` resource | form read-only with "Only an admin can edit this resource"; Save/Delete hidden or disabled | UI-4 |
| IT-UI-10 | Credential value handling | reveal permitted/not permitted; generated secret one-time display | masked by default; Reveal only when `revealValue`; auto-hide after 30 s (fake timers); value never in `localStorage`, `sessionStorage`, IndexedDB, URL or console logs (storage inspection) | UI-12; NFR-001 |
| IT-UI-11 | Derived Runtime Agent names | type Worker name and select Models | live list `<worker>-<model>`; > 63 or collision warning from server validation shown inline | UI-7; FR-071/072 |
| IT-UI-12 | Prompt chain editor and preview | add/reorder/remove; type in inline text | E18 called debounced 150 ms; segments annotated (Prompt name / inline / system-generated); duplicate Prompt warning | FR-064, FR-065; UI-7 |
| IT-UI-13 | Invocation panel streaming | MSW SSE stream with thinking/partial/final; Cancel | thinking collapsible; partial text appended in order; Cancel calls E23; trace links from `/api/v1/config` templates | UI-10, UI-11 |
| IT-UI-14 | Accessibility | axe on every form in user and admin variants | zero serious/critical violations; greyed controls have text reasons | UI-16 |
| IT-UI-15 | No runtime terms in UI | render all screens with fixture data | no text matching `kagent|agentgateway|ModelConfig|EgressPolicy|HTTPRoute` outside sanitised status messages | NFR-010; AC-NEUT-03 (cause) |

---

## 4. Golden fixtures catalogue

All paths are relative to the repository root. Fixtures contain **no secret values**: secret
inputs are canary placeholders (`${CANARY:<credential>}`) substituted at run time by the harness
from a per-run generator (`test/canary/gen.go`); generated canaries are never committed.

| Path | Purpose | Used by |
|---|---|---|
| `test/fixtures/console/baseline/{credentials,models,prompts,connections,gitrepositories,workers}/*.yaml` | Console manifests of the 08 §4.2–§4.6 fixture set (`stub-a`, `stub-locked`, `p-safety`, `echo-a-items`, `hook-main`, `at-alpha`, …) in canonical serialisation; flags exactly as 08 tables | IT-OS, IT-PM, IT-API, IT-GIT, IT-RAG, IT-UI resource generation |
| `test/fixtures/console/invalid/*.yaml` | One manifest per invariant violation (DM-INV-01…29), named `<inv-id>-<case>.yaml` | IT-ADM-05/06, IT-API-17, IT-CTRL-07 |
| `test/fixtures/policy/matrix.yaml` | Machine-readable spec §5 (44 rows) + composite cases; schema-checked against the spec table by a doc-lint job | IT-PM-01, IT-PE |
| `test/fixtures/policy/scenarios/*.yaml` | Hand-written before/after pairs for chain diff, attribute changes, delete with protected associations | IT-PE-07…11 |
| `test/fixtures/lifecycle/*.yaml` | (git ancestry, ArgoCD state, CR status) tuples → expected lifecycle state/reason (rules 1–7 of 04 §6.1) | IT-OS-16/17 |
| `test/fixtures/argocd/app-{synced,outofsync,running,failed,degraded,unknown}.yaml` | ArgoCD `Application` status snapshots (ASM-02 shape, refreshed by SP-14) | IT-CR-03, IT-OS-16 |
| `test/fixtures/commits/<case>.txt` | Expected commit subject/body/trailers for create, update, delete, rotate, set-flags, multi-object, init | IT-GOW-06, IT-GIT-03…06/11 |
| `test/fixtures/prompts/<case>.input.yaml` + `<case>.golden.txt` + `<case>.segments.json` | Renderer inputs (chain, Prompts, GitRepos, Connections, worker/model) and expected rendered text/segments; cases: order, inline, duplicates, template-literal, generated-sections, rw-branch per model, size boundaries, CRLF/BOM | IT-PR, IT-PRS |
| `test/fixtures/golden/<case>/input/*.yaml` | Console objects per adapter golden case: `MODEL-BASIC`, `MODEL-REASONING`, `MODEL-CLAUDE-HARNESS`, `PROMPT`, `WORKER-CHAIN`, `WORKER-FANOUT`, `WORKER-NO-EGRESS`, `WORKER-ZERO-MODELS`, `CONN-ECHO-A-ITEMS`, `CONN-OBSERVABILITY`, `CONN-SAME-ORIGIN`, `GITREPO-RW`, `GITREPO-RO-API`, `GITREPO-RO-GIT`, `CONN-WEBHOOK`, `WORKED-EXAMPLE` (= 06 §9), `HARNESS-CHANGE` | IT-RAG-01…15/21 |
| `test/fixtures/golden/<case>/expected/<namespace>/<Kind>-<name>.yaml` | Expected kagent (`Agent`, `AgentTemplate`, `ModelConfig`, `EgressPolicy`, prompt/worker `ConfigMap`), agentgateway (`AgentgatewayBackend`, `HTTPRoute`, `AgentgatewayPolicy`), ESO (`ExternalSecret`) objects, normalised | IT-RAG, IT-RAG-27/28 (T3 apply) |
| `test/fixtures/golden/<case>/expected/console-status/*.yaml` | Expected console CR `.status` after reconcile | IT-RAG-08/16/17 |
| `test/fixtures/runtime-status/{agent,modelconfig,httproute,externalsecret}-<condition>.yaml` | Foreign-object status snippets written by T2 tests in place of absent controllers | IT-RAG-16/17 |
| `test/fixtures/helm/values-{golden,t1,kind,faults}.yaml` | Helm values per tier (namespaces, egress base URL/header, harness profiles, short timeouts, push settings, telemetry to collector file exporter, `webhooks.defaultId: adc-default`) | all tiers |
| `test/fixtures/catalog/<connector-id>/<variant>/{params.json,draft.yaml,bindings.yaml,expected/**,probes.yaml}` | Per MVP Connector: instantiate parameters, expected draft, credential bindings, expected runtime objects, one allowed and one denied probe for `echo-origin` impersonation | IT-CC-01…13 |
| `test/fixtures/catalog/extra/*.yaml` | Valid and invalid extra templates (ConfigMap content) | IT-CAT-06/08 |
| `test/fixtures/webhooks/github/<event>.json` + `.headers` + `.sig` | GitHub-format payloads (push, issues, workflow_run), headers incl. `X-GitHub-Delivery`, precomputed signatures for a fixed test secret (non-canary, test-only) | IT-WV, IT-WR |
| `test/fixtures/webhooks/vectors.yaml` | Edge vectors: empty body, 1 MiB, 1 MiB+1, non-JSON, unicode-escaped JSON, wrong prefix, uppercase hex | IT-WV-02, IT-WR-07/08 |
| `test/fixtures/a2a/fake-scripts/*.yaml` | `fake-a2a` scripts: complete, stream-n, delay, fail, busy, push-with-jwt, push-forged | IT-RC, IT-INV |
| `test/fixtures/a2a/kagent-<version>-{send,stream,push,gettask,listtasks}.jsonl` | Recorded real kagent A2A exchanges (from SP-04/05/09/10); replayed by `fake-a2a` to keep the fake faithful | IT-RC-15, IT-INV, IT-A2A |
| `test/fixtures/oidc/{claims-admin,claims-user,claims-nogroups,jwks-rotated}.json` | `mock-oidc` configurations | IT-AUTHN |
| `test/fixtures/telemetry/expected-spans.yaml` | Required span names/attributes per flow (04 §8.2) | IT-TEL-01…07 |
| `test/fixtures/telemetry/expected-metrics.yaml` | Metric names, types, allowed label keys (04 §8.3) | IT-TEL-08/09 |
| `test/fixtures/ui/resources/*.json` | API resources incl. `allowedActions` computed by the real PolicyEngine at build time | IT-UI |
| `test/fixtures/ui/msw/*.ts` | MSW handlers (problem responses, SSE streams) generated from OpenAPI examples | IT-UI |
| `test/fixtures/fuzz/<target>/*` | Seed corpora for fuzz targets | IT-PE-14, IT-WV-07 |
| `test/kind/{cluster.yaml,platform/*.yaml}` | kind config and platform manifests (kagent, agentgateway, ESO stores incl. `ext-fake`, ArgoCD, Gitea, Dex, collector, toxiproxy, stubs) pinned by version | T3 |
| `test/stubs/{echo-origin,stub-llm,hook-sender}/` | Stub images of 08 §3.3 (shared with system tests) | T3 |
| `test/stubs/{fake-a2a,git-http,mock-oidc}/` | T1 fakes (Go packages, also runnable as Pods) | T1, T3 |

Golden maintenance: `make golden-update` regenerates expected files; a CI check fails if
goldens change without the PR label `golden-change`; every regenerated kagent/agentgateway golden
must pass IT-RAG-27/28 before merge.

---

## 5. Fault-injection tests (degraded mode, 04 §6.4)

Harness: T3 with toxiproxy on console→git, console→IdP, console/receiver→kagent A2A,
console→Kubernetes API (via `cluster.apiEndpoint` pointing through toxiproxy) and all→OTLP;
`kubectl scale` for platform controllers. Each test asserts the 04 §6.4 row and full recovery
(no lost or duplicated commits, objects converge to `Ready`).

| ID | Fault | Steps | Expected degraded behaviour | Recovery assertion | Traces-to |
|---|---|---|---|---|---|
| IT-FI-01 | Git server down | toxiproxy `reset_peer` on git; GET lists; PUT Worker; Credential rotate | reads 200 from last snapshot with `X-ADC-Snapshot-Age` and E28 banner data; mutations 503 `gitUnavailable` (no queueing); readiness stays true; `ADCGitOpsUnavailable` expression true; invocations and webhooks unaffected | after restore, next mutation succeeds; git history has no commit for the failed requests | §6.4 git row; AC-GITOPS-05 (cause) |
| IT-FI-02 | Git slow | latency 12 s on push | 504/503 within the 15 s `Mutate` deadline; no partial ref update | exactly 0 or 1 commit per request (checked by `Console-Trace-Id`) | Mutate timeout |
| IT-FI-03 | Git credential revoked | rotate Gitea token out-of-band | 503 `gitUnavailable` + error log + metric outcome `unavailable` | after ESO refresh of the git token Secret, mutations succeed without restart | 04 C4 failure modes; NFR-006 |
| IT-FI-04 | Git down during Credential create with value | create Credential with value | 503; `SecretWriter.Delete` compensation; no canonical Secret remains (or swept within 10 min) | — | UC-2 5a; 08 I-7 |
| IT-FI-05 | ArgoCD down | scale application-controller to 0; create Worker | 201; state stays `Committed`; E28 "ArgoCD not reconciling since …"; **no direct apply** (no CR in `adc-objects`) | scale up → `Synced`/`Ready` within `Tc_sync + Tc_ready` | §6.4 ArgoCD row; AC-GITOPS-04 (cause) |
| IT-FI-06 | ArgoCD lag | disable refresh annotation handling (AppProject/RBAC denies patch), poll 3 min | `Committed` → `Syncing` → `Synced` transitions observed; refresh failure ignored by the API; commit→synced latency metric recorded | latency within poll interval | FR-133; NFR-042; R-04 |
| IT-FI-07 | ArgoCD sync failure | admission webhook down (scale `adc-controller` webhook endpoint off) | ArgoCD operation `Failed`; console state `Error` with ArgoCD message; runtime objects unchanged | webhook back → ArgoCD retry → `Synced` | 04 C8 failure modes |
| IT-FI-08 | ESO controller down | scale ESO to 0; rotate `echo-a-token`; create remote-store Credential | rotation commit succeeds; `observedValueVersion` lags, Credential warning; egress keeps old value (no outage); PushSecret not Ready → 202 `Syncing`, later `Error` | ESO up → propagation within `Tc_rotate` | §6.4 secret/ESO row; 04 C5 |
| IT-FI-09 | secret/ESO store failure | make `ext-fake` / remote store `Ready=False` | Credential value ops on remote-store Credentials 503 `secretStoreUnavailable`; Credential create with value 503, nothing committed; materialised Secrets keep last value; invocations/webhooks unaffected | store back → ops succeed | §6.4 |
| IT-FI-10 | Kubernetes API unreachable from console | toxiproxy between console and API server | specs readable; lifecycle `Unknown`; mutations still commit; Credential value ops 503 `kubernetesUnavailable` | informers resync; states recomputed | §6.4 Kubernetes row |
| IT-FI-11 | kagent controller down | scale kagent controller to 0 | invocations 503 `runtimeUnavailable`; webhooks 503 + `Retry-After`; mutations succeed; Runtime Agents `Unknown`/`Error` | scale up → pending reconciles applied; invocations succeed | §6.4 kagent row |
| IT-FI-12 | kagent down mid-stream | kill kagent during `#script:stream 50 200` | SSE `error` event with `runtimeUnavailable`; stream closed; invocation state retrievable later or `Failed` | — | FR-082 |
| IT-FI-13 | agentgateway egress down | scale egress data plane to 0 | agent egress fails closed (connection error to gateway origin); `echo-origin` records nothing; no direct egress (kagent policy); console unaffected | scale up → probes succeed without agent restart | ADR-003; AC-NFR-12 (cause) |
| IT-FI-14 | agentgateway ingress down | scale ingress data plane to 0 | webhooks/UI unreachable from outside; in-cluster console API and receiver healthy; no state corruption | — | 04 §9.3 |
| IT-FI-15 | IdP down | toxiproxy reset on IdP after login | existing sessions continue to expiry; new login 503 `idpUnavailable`; bearer tokens accepted with cached JWKS ≤ 24 h; readiness unaffected; at **startup** with IdP down → not ready | IdP back → logins work | §6.4 IdP row; 04 C3 |
| IT-FI-16 | adc-controller down | scale to 0 | objects stay `Synced` (not `Ready`); admission webhook unavailable → ArgoCD sync errors; invocations/webhooks unaffected | scale up → `Ready` | §6.4 adc-controller row |
| IT-FI-17 | adc-console down | scale to 0 during async invocation and webhook traffic | webhooks 202 (receiver independent); Runtime Agents keep serving; push callbacks fail | console back → invocation resolvable via `GetTask` (IT-INV-14) | NFR-031; §6.4 adc-console row |
| IT-FI-18 | OTel collector down | toxiproxy timeout on OTLP | API latency p95 increase ≤ 10 %; bounded exporter queue; no request failures | collector back → export resumes | §6.4 collector row |
| IT-FI-19 | Console crash during save | SIGKILL `adc-console` between push and response (test hook) | client sees connection error; retry with same `Idempotency-Key` on the restarted replica: either replay not possible (per-replica cache, D-Q-08) → 409 `alreadyExists`/412, never a second commit | git has exactly one commit for the change | AC-NFR-09 (cause); D-Q-08 |
| IT-FI-20 | Receiver replica loss | delete one of two receiver Pods under 20 req/s webhook load | ≥ 99 % 202; no duplicate dispatch for retried deliveries on the surviving replica within dedupe window (cross-replica duplicates documented) | — | 04 C11 scaling |

---

## 6. Spikes required before tests can be finalised

Each spike is a small, throw-away-but-recorded test suite in `test/spikes/<id>/` run on T3 against
the platform's versions (S6). Its **outcome** is (a) a recorded fixture or a confirmed bound used
by the dependent ITs and (b) an update of 04/06 (resolve the GAP or switch to the documented
fallback). Spikes marked **blocking** must pass (or the fallback be chosen) before the listed ITs
can have fixed expected results.

| Spike | Source item | Must prove (as test cases) | Blocks | Fallback if disproved |
|---|---|---|---|---|
| **SP-01** (blocking) | 04 GAP-01; 06 V-4, V-5 | (1) `apiKeyAuthentication` attached per HTTPRoute (via policy `targetRefs`) authenticates a key from the referenced Secret(s) → 200, any other key → 401; (2) the Secret layout used by 04 (label `secretSelector`, one Secret per agent) **or** 06 (one Secret per Connection, one key per agent) is accepted — test both, record which works; (3) `sha256:`-hashed keys accepted; (4) adding/removing a key or label takes effect within a measured bound (sets `Tc_route`); (5) two routes with different key sets are independent; (6) the key header is removable before upstream (`RequestHeaderModifier`) | IT-EGW-06/07/11, IT-RAG-06/09, IT-CC (all T3) | CEL `authorization` on API-key metadata; per-Worker listener; Istio ambient (R-01) |
| **SP-02** (blocking) | 04 GAP-02; 06 V-3 | kagent EgressPolicy `authentication{header: X-ADC-Gateway-Token, prefix: ""}`: (1) request **with** placeholder value → header replaced with the Secret value; (2) request **without** the header → recorded behaviour (added or not); (3) request with a non-placeholder value → replaced or forwarded (security-relevant); (4) value change in the Secret propagates live | IT-EGW-15, IT-TEL-05, generated prompt section text (IT-PRS-01) | always-inject proxy sidecar; per-agent gateway listener |
| SP-03 | 04 GAP-03; 06/GAP-17; V-13 | Runtime Agent with `egressPolicyRefs` (gateway origin only) can reach its ModelConfig `baseUrl` (`stub-llm`) without listing it; with the Model origin listed without authentication the key is still injected by ModelConfig; arbitrary origin denied | IT-EGW-17, IT-RAG-06/07 goldens | add Model origin as an extra EgressPolicy destination (06 fallback) |
| **SP-04** (blocking) | 04 GAP-04; 06/GAP-11 | with `config.push.allowHttp=true`, `allowPrivateNetworks=true`: kagent POSTs to `http://adc-console.adc-system.svc:8080/adc/internal/a2a/push/<token>` on COMPLETED/FAILED/CANCELED/INPUT_REQUIRED; record payload schema, headers, JWT (Ed25519, `kid`, JWKS URL), retry policy; with defaults false → no callback (fallback path) | IT-A2A-04/05, IT-INV-06/07 expected payloads, `test/fixtures/a2a/kagent-*-push.jsonl` | polling only (`runtime.kagent.push.enabled=false`) |
| **SP-05** (blocking) | 04 GAP-05; 06 V-9, V-10 | trusted-proxy mode: header carrying the JWT, required claims (`sub`, `iss`, `exp`, `aud`?), behaviour for unknown `iss`; session ownership by `sub` (GetTask/ListTasks by another `sub` fails); A2A Service name/port | IT-RC-02, IT-A2A-10/11/15, IT-INV-05 | ServiceAccount TokenReview mode (per-user ownership lost; D-Q-07 revisited) |
| SP-06 | 04 GAP-06 | agentgateway `backend.auth.aws` signs requests with a per-Connection credential from a materialised Secret (static keys and/or assumed role) for one read-only API (e.g. STS GetCallerIdentity) | IT-CC-12 | AWS connector manual/unsupported for MVP (AC-CAT-13 manual) |
| **SP-07** (blocking) | 04 GAP-07 | after updating a materialised Secret: (1) ModelConfig `status.secretHash` changes and the next inference uses the new key without Agent restart; (2) EgressPolicy-injected gateway token updates live; (3) agentgateway `backend.auth` and `apiKeyAuthentication` pick up new Secret data; measure bounds (sets `Tc_rotate`) | IT-ESO-05, IT-EGW-10/11, IT-WR-10 | adapter bumps an Agent annotation to force a revision (R-09) |
| SP-08 | 04 GAP-08 | where token usage appears (A2A task metadata vs GenAI metrics `gen_ai.client.token.usage`) for the kagent harness | IT-A2A-01 `usage`, IT-TEL-08 token metric | derive from `stub-llm`/telemetry only; FR-153 token metric best effort |
| **SP-09** (blocking) | 04 GAP-09; 06 V-8, 06/GAP-16 | capture `SendStreamingMessage` SSE for a `stub-llm` stream with thinking blocks: event kinds, where thinking text appears, final event shape; store as `test/fixtures/a2a/kagent-<version>-stream.jsonl` | IT-RC-09/15, IT-A2A-02/07, IT-UI-13 mapping | relay all as `status`/`partial` (no thinking separation) |
| SP-10 | 04 GAP-10 | `ListTasks` filters (agent, context, user), paging, retention after Agent recreate | IT-A2A-15, IT-INV-13 | history from telemetry (R-07) |
| **SP-11** (blocking) | 04 GAP-11 | one invocation with an egress call yields one trace id across console span → kagent spans → Substrate egress hop → agentgateway route span → `traceparent` at `echo-origin` | IT-TEL-05/06 | correlate by `adc.invocation_id` baggage/log fields; document broken parentage |
| SP-12 | 04 GAP-12 | attribute carrying the agent name on kagent spans/logs | IT-TEL-05, dashboards | collector `transform` from resource attributes/pod labels |
| SP-13 | 04 GAP-13 | agentgateway tracing/access-log attribute names (route name, rule `sectionName`, status) | IT-EGW-16, IT-TEL-08 (`adc_egress_requests_total`) | derive from route name via `k8sattributes`/log parsing |
| SP-14 | 04 ASM-02, ASM-03 | ArgoCD `Application.status` fields used by ClusterReader; `argocd.argoproj.io/refresh: normal` triggers refresh; per-resource status keyed by group/kind/name | IT-CR-03, IT-OS-16, IT-GIT-14, IT-FI-05/06 | webhook-based refresh only |
| SP-15 | 04 ASM-04, ASM-05; 06 V-1 | ESO version fields: `force-sync` annotation, `target.template.data` with `b64enc`, `PushSecret` `deletionPolicy: Delete`, `remoteRef.version`; behaviour with Kubernetes-backed and fake providers | IT-ESO-02/05/07/08, IT-RA-04 | delete-and-recreate ExternalSecret for refresh; explicit remote delete by SecretWriter |
| SP-16 | 06 V-2, V-6 | Service DNS/port created for Gateway `adc-egress`; kind referenced by `policies.tls.caCertificateRefs` | IT-EGW-01/12, goldens | set `runtime.egress.baseUrl` explicitly; CA via ConfigMap |
| SP-17 | 06 V-11 | effect of Agent delete/recreate (harness change) on existing Sessions and running tasks | IT-RAG-21, UI confirmation text | warn "sessions are lost" |
| SP-18 | new (not in 04/06 GAP lists, §8 I-25) | editing a prompt-library ConfigMap included by an AgentTemplate triggers a new kagent revision (or is read per request) so FR-066 holds without touching the Agent | IT-RAG-26, AC-PROMPT-04 | adapter writes a content-hash annotation on the AgentTemplate |
| SP-19 | 06 V-7, 06/GAP-13 | query-parameter credential injection field in `backend.auth` | IT-EGW-09, IT-RA-07 | header injection only (MVP) |
| SP-20 | 04 ASM-09 (MVP profile, manual) | AWS API Gateway HTTP API integration timeout vs 60 s sync / 5 min stream | none at component level; AC-INST-10 / D-Q-15 | ALB/NLB path for invocation routes |

---

## 7. Traceability

### 7.1 Interface method → IT IDs

| Interface.method (04 §4.2) | IT IDs |
|---|---|
| Authenticator.BeginLogin | IT-AUTHN-01/02/03 |
| Authenticator.CompleteLogin | IT-AUTHN-04/05/06; IT-FI-15 |
| Authenticator.Authenticate | IT-AUTHN-07/08/09/10/12; IT-PM-08; IT-FI-15 |
| Authenticator.Logout | IT-AUTHN-11 |
| PolicyEngine.AuthorizeChange | IT-PE-01…11/14/15; IT-PM-01…08; IT-OS-11; IT-CAT-07 |
| PolicyEngine.AuthorizeAction | IT-PE-12/13; IT-PM-01/09; IT-API-10 |
| PolicyEngine.AllowedActions | IT-PE-06; IT-PM-04; IT-UI-01…09 (via generated resources) |
| ObjectStore.Snapshot | IT-OS-01…04/20; IT-API-06/09 |
| ObjectStore.Mutate | IT-OS-05…15/19; IT-GIT-01…11; IT-API-05/13/15; IT-FI-01/02/19 |
| ObjectStore.Status | IT-OS-16/17; IT-GIT-13/14; IT-FI-05/10 |
| ObjectStore.Watch | IT-OS-18 |
| GitOpsWriter.Head | IT-GOW-01; IT-FI-03 |
| GitOpsWriter.Commit | IT-GOW-02…09/11/12/13; IT-GIT-03…08/15 |
| GitOpsWriter.ReadTree | IT-GOW-10 |
| ClusterReader.ConsoleObjectStatus | IT-CR-01/02; IT-OS-16 |
| ClusterReader.ArgoApplication | IT-CR-03; IT-GIT-14; SP-14 |
| ClusterReader.RequestRefresh | IT-CR-04/05; IT-FI-06 |
| ClusterReader.HasSynced | IT-CR-01; IT-OS-17 |
| SecretWriter.Put | IT-SW-01…08/14/15; IT-ESO-01/02/05; IT-API-11/13/14 |
| SecretWriter.Generate | IT-SW-09/10/11; IT-API-15; IT-ESO-06 |
| SecretWriter.Read | IT-SW-12; IT-API-10; IT-AUD-03 |
| SecretWriter.Meta | IT-SW-12 |
| SecretWriter.Delete | IT-SW-13; IT-ESO-08/09; IT-API-13; IT-FI-04 |
| PromptRenderer.Render | IT-PR-01…07; IT-PRS-01…09 |
| RuntimeAdapter.Capabilities | IT-RA-01; IT-PRS-05 |
| RuntimeAdapter.ApplyCredential | IT-RA-02/03; IT-ESO-01/07; IT-RAG-14 |
| RuntimeAdapter.RefreshCredential | IT-RA-04; IT-ESO-05; IT-EGW-10 |
| RuntimeAdapter.ApplyModel | IT-RA-05; IT-RAG-01/02/03 |
| RuntimeAdapter.ApplyPrompt | IT-RA-06; IT-RAG-04/26 |
| RuntimeAdapter.ApplyConnection | IT-RA-07/08; IT-RAG-09…14; IT-CC-01…13; IT-EGW-01…14 |
| RuntimeAdapter.ApplyWorker | IT-RA-09/10/11; IT-RAG-05…08/15/17/19/21/25; IT-EGW-07 |
| RuntimeAdapter.Delete | IT-RA-12; IT-RAG-18 |
| RuntimeAdapter.RuntimeRef | IT-RA-13 |
| RuntimeAdapter.SetupWatches | IT-RA-14; IT-RAG-22 |
| RuntimeClient.Invoke | IT-RC-01…08/15; IT-A2A-01/06/09/12 |
| RuntimeClient.Stream | IT-RC-09/10/11/16; IT-A2A-02/03/07/08; IT-FI-12 |
| RuntimeClient.Submit | IT-RC-12; IT-A2A-04/05/11; IT-WR-01 |
| RuntimeClient.Get | IT-RC-13; IT-INV-07/14 |
| RuntimeClient.List | IT-RC-13; IT-A2A-15 |
| RuntimeClient.Cancel | IT-RC-08/14; IT-A2A-06/07 |
| ConnectorCatalog.List | IT-CAT-01/08 |
| ConnectorCatalog.Get | IT-CAT-02 |
| ConnectorCatalog.Instantiate | IT-CAT-03…07; IT-CC-01…13 |
| WebhookVerifier.Verify | IT-WV-01…07; IT-WR-02…04/10/15 |
| AuditLogger.Record | IT-AUD-01…05; IT-API-10/19; IT-PM-01 |
| InvocationService.Sync | IT-INV-01/02/03/04/11; IT-A2A-01/06/13 |
| InvocationService.Stream | IT-INV-10; IT-A2A-02/07/08 |
| InvocationService.Submit | IT-INV-04/08/12; IT-A2A-04/05; IT-WR-01/12/14 |
| InvocationService.Get | IT-INV-05/14; IT-A2A-10 |
| InvocationService.List | IT-INV-13; IT-A2A-15 |
| InvocationService.Cancel | IT-INV-09; IT-A2A-07 |
| InvocationService.HandlePush | IT-INV-06/07; IT-A2A-04; IT-TEL-07 |
| (non-interface) Admission C8 | IT-ADM-01…11 |
| (non-interface) Controller core C6 | IT-CTRL-01…07 |
| (non-interface) Telemetry C15 | IT-TEL-01…13 |
| (non-interface) UI C1 | IT-UI-01…15 |

### 7.2 FR / NFR not (fully) covered at system level (08 §7–§8) → IT IDs

| Spec ID | Why 08 does not cover it | IT IDs |
|---|---|---|
| FR-042 (value write-only for those who cannot see) | vacuous under the matrix (08 §8) | IT-PE-12, IT-PE-13 (property `WriteValue ⇒ RevealValue`) |
| FR-098 replay window (optional) | not tested at system level | IT-WV-04, IT-WR-03, IT-WR-04 |
| FR-113 enforcement beyond instructions | partial (08 AC-GITREPO-07) | IT-CC-03 (status warning), IT-RAG-12 (branch prefix per agent); enforcement itself out of console scope (06/GAP-8) |
| FR-114 (workspaces) | future | none (only capability flag absent: IT-RA-01 asserts `workspaces` not advertised) |
| FR-121 (template upgrades) | manual only | IT-CC-13 (automated) |
| NFR-007 (central policy module, matrix tests) | inspection only | IT-PE-01…15, IT-PM-01 coverage assertion |
| NFR-011 (runtime translation confined to adapter) | inspection only | IT-RAG-29, IT-API-08, IT-UI-15 + build check: packages outside `pkg/runtime/kagent` must not import kagent/agentgateway types (depguard rule) |
| NFR-012 (new runtime = new adapter) | inspection proxy | `contracttest` suite run against a second, in-memory `fakeadapter` implementing `RuntimeAdapter`; C6 tests IT-CTRL-01…07 pass unchanged with it |
| NFR-043 (streaming overhead, wording) | approximated | IT-A2A-03 |
| NFR-060 (data-driven catalog) | inspection only | IT-CAT-08 |
| UC-5 2b (push-rights probe, proposed) | not tested | none (no defined outcome) |

Note: FR/NFR fully covered by 08 are traced there; this document adds lower-level cause tests
for many of them (column "Traces-to" of §2–§5).

---

## 8. Issues found

Precedence applied: 00 > 02 > 03 > 04/05/06. 04/05/06 are peers; where they conflict, the plan
follows 06 for field-level runtime output (04 §3.7 delegates field-level output to 06), 05 for CRD
schema, and 04 for component behaviour, and parameterises the affected tests.

| ID | Issue | Documents | Effect on tests / proposed resolution |
|---|---|---|---|
| I-1 | Runtime namespace named `adc-agents` (04 §3, §9.1/9.2, RBAC §7.5) vs `adc-runtime` (05 DM-Q-2, 06 §1.1). | 04 vs 05/06 | Goldens use `adc-runtime`; align 04. |
| I-2 | Per-agent gateway authorisation designed twice: 04 §3.7/§7.4 — header `X-ADC-Agent-Key`, adapter-generated Secrets `adc-gwt-<agent>`/`adc-gwk-<agent>`, `secretSelector` on labels `conn.console.adc.dev/<c>=allow`, EgressPolicy `adc-gw-<agent>`, gateway port 80, URL `/c/<connection>[.<alias>]/<path>`; 06 §2 — header `X-ADC-Gateway-Token`, token written via SecretWriter to secret/ESO and materialised by ExternalSecrets `<a>-gw-token` / `adc-gwkeys-<c>` (one key per agent, `secretRef`), EgressPolicy `<a>-egress`, port 8080, URL `/c/<connection>/<origin-name>/<path>` always with origin segment. | 04 vs 06 | Goldens follow 06; SP-01 tests both key layouts; 04 §3.7/§7.4 must be aligned before IT-EGW expected values are final. |
| I-3 | Agent template: 04 uses an inline `template` on the Agent, Prompt ConfigMap key `text`, aliases `p<i>`/`w`, one `AgentgatewayPolicy` per rule + route-level auth; 06 uses a separate `AgentTemplate <a>`, key `prompt`, alias = ConfigMap name, access policy per origin. | 04 vs 06 | Goldens follow 06. |
| I-4 | Max distinct Prompts per Worker: 19 (04 §3.7, §4.2.8 `Capabilities`) vs 18 (05 DM-INV-21, 06 §5.3). | 04 vs 05/06 | IT-RA-01/IT-PRS-05 read the value from `Capabilities`; one number must be chosen (18 keeps a reserve). |
| I-5 | EgressPolicy always generated per Runtime Agent (04 GatewayToken row) vs omitted when the Worker has no outbound Connections (06 §3.6). | 04 vs 06 | IT-RAG-07 follows 06; deny-all behaviour then depends on SP-03. |
| I-6 | Stale-version status code: FR-034 (proposed, Q-16) and 05 DM-INV-26 say 409; 04 §4.1/§4.3.1/§6.2 use 412 for `If-Match` mismatch (409 only after internal retries). | 02/05 vs 04 | Spec precedence → 409 unless Q-16 is answered otherwise; IT-API-03, IT-GIT-10 parameterised. |
| I-7 | `runtimeAgentNotReady` is raised as `*ValidationError` (04 §4.2.13) whose mapping is 422 (04 §4.1), but E20 specifies 409. | 04 internal | Introduce a dedicated typed error or mapping; IT-INV-01 expects 409. |
| I-8 | FR-086 queues async invocations at the concurrency limit; 04 §4.2.13 queues in memory (`queueLimit`), D-Q-06 recommends 429-only for MVP, FR-130 forbids other stores. | 02 vs 04 internal | IT-INV-04 parameterised until D-Q-06 is decided. |
| I-9 | Canonical YAML: 04 §4.2.4 "sorted keys" vs 05 §8.1 "keys in Go struct order". | 04 vs 05 | Choose one; IT-GOW-05 asserts byte stability plus the chosen order. |
| I-10 | Connector identity: 04 ids `github-git`, `github-actions`, `version string`, Helm `catalog.enabled` + `catalog.extraTemplatesConfigMap`; 05 ids `<category>/<name>` (ConnectorRef pattern requires a `/`), `version int32`, Helm `connectors.disabled/extra`. 04 ids would fail 05's CRD pattern. | 04 vs 05 | IT-CC fixtures use 05 ids; align 04 and Helm schema. |
| I-11 | Webhook → message: 04 §3.11 (text part + data part, Helm `webhooks.forwardHeaders`) vs 05/06 (`Connection.spec.inbound.payload.preamble`, `includeHeaders`, body as text). | 04 vs 05/06 | IT-WR-07 parameterised; decide one model (per-Connection config is more flexible). |
| I-12 | Invocation identity/state: 04 signed `inv_…` id and state `InputRequired`; 06 §7 "invocation id = A2A task id" and state `Waiting`. | 04 vs 06 | Tests follow 04 (C9 owns the API contract); fix 06. |
| I-13 | Admission webhook scope: 04 C8 also enforces Helm-default Webhook-ID uniqueness; 05 §2.5/§9 say the webhook checks only DM-INV-05 (others are not admission-blocking). | 04 vs 05 | IT-ADM-09 parameterised. |
| I-14 | API resource carries top-level `flags` **and** `spec` "exactly the CRD spec", which contains `spec.permissions` (05 §2.2). Two sources for flags; conflict handling undefined. | 04 vs 05 | Define one (e.g. `flags` read-only mirror; writes via `flags` only); IT-API-02 expects 422 on conflict. |
| I-15 | Reasoning-not-applied naming: 04 warning `ReasoningNotApplied`; 06 condition `SettingsApplied=False, ReasoningNotSupported` + `unappliedSettings`. | 04 vs 06 | IT-RAG-02 follows 06. |
| I-16 | Commit subject kind casing: `create Worker/w` (04 §5.1) vs `update worker/triage` (05 §8.3). | 04 vs 05 | Fixtures `test/fixtures/commits` follow 05 (format owner). |
| I-17 | Typed-error gaps: `CompleteLogin` uses `ForbiddenError{reason: loginFailed}` but `loginFailed` is not a `ReasonCode`; CSRF 403 `csrf` has no typed error; `AuditLogger.Record` returns `*AuditWriteError` (not in 04 §4.1, violating "exactly one of these types"); GitOpsWriter "paths under console/" and RuntimeClient "message ≤ 1 MiB" preconditions have no error type. | 04 internal | Tests assume `*ValidationError` for the last two; add missing types to 04 §4.1. |
| I-18 | PolicyEngine methods have "errors: none" but preconditions (both nil, mismatched refs) have no defined outcome. | 04 internal | IT-PE-01 expects deny (fail-safe, consistent with C3 failure modes). |
| I-19 | `SecretWriter.Put` idempotency text ("second call returns ConflictError only if version moved by another writer") cannot be satisfied without remembering the first call; it is also not what the API's `Idempotency-Key` handling needs. | 04 internal | IT-SW-07 expects equal `ValueMeta` for an identical replay; clarify the mechanism (e.g. value hash annotation). |
| I-20 | Secret scan encodings: FR-132/04 §4.2.4 check raw, base64, base64url; 08 canary scan also covers hex and URL-encoded. A leak in those encodings would pass the console but fail acceptance. | 04 vs 08 | Extend the commit scan; IT-GOW-07 parameterised. |
| I-21 | Webhook ingress path/URLs: 04 routes `<externalPath>/webhooks/…` and Helm `endpoints.webhookExternalURL`; 06 §6 static HTTPRoute matches `PathPrefix /webhooks` (no external path) and uses Helm `webhooks.externalBaseUrl`. | 04 vs 06 | IT-WR (T3) uses the 04 path with external path `/adc`; fix 06 route. |
| I-22 | Unspecified: HTTP response for a duplicate delivery ID (04 E31 "at-most-once" + metric outcome `duplicate`); whether successful requests from a source over the failure limit are throttled (NFR-005 limits failures). | 02/04 | IT-WR-03/09 propose 202 (original id) and "failures only"; confirm. |
| I-23 | Helm values schema differs: 04 §9.1 (`runtime.kagent.a2aBaseURL`, `harnessProfiles: {default: kagent-default}`, `runtime.egressGateway.*`, `agentKeyHeader`) vs 06 §9 (`a2aBaseUrl`, `harnessProfiles: {default: {harness, family}}`, `runtime.egress.{namespace,baseUrl,tokenHeader}`). | 04 vs 06 | `values-*.yaml` fixtures cannot satisfy both; one schema needed before T3 automation. |
| I-24 | Prompt ConfigMaps: 04 PromptSync generates one per Prompt; 06 §3.3 only while referenced by a Worker with ≥ 1 Runtime Agent. | 04 vs 06 | IT-RAG-04 follows 06. |
| I-25 | Missing GAP: neither 04 nor 06 states whether kagent creates a new Agent revision when an included prompt-library ConfigMap changes; FR-066/UC-17 depend on it. | 04/06 | New spike SP-18. |
| I-26 | GAP numbering collision: 04 `GAP-01…13` and 06 `GAP-1…18` denote different items (e.g. 04 GAP-04 = push callbacks, 06 GAP-4 = workspaces). | 04 vs 06 | This plan writes `06/GAP-n`; rename 06 items (e.g. `RGAP-n`). |
| I-27 | Generated clone instructions for `ro-api` GitRepositories: FR-112 appends clone instructions for every GitRepository; 06 §3.5 generates `git.<c>` for every GitRepository though `ro-api` has no git origin (08 I-5 still open). | 02 vs 06 | IT-RAG-13 expects API-usage text and no clone commands; needs spec change (FR-112). |
| I-28 | 05 DM-INV-05 says the collision check runs "on Model create"; 08 I-4 shows a new Model has no Worker associations, so only Worker saves can collide (FR-072 wording). | 02/05 vs 08 | IT-ADM-08/IT-API-17 test Worker saves; Model-create case expects acceptance. |
| I-29 | Lifecycle state set: FR-134/02 §8 and 05 §2.4 define six states; 04 `LifecycleState` and the OpenAPI enum add `Deleting` and `Unknown` (and 05 computes `Committed`/`Syncing` only in the API). | 02/05 vs 04 | IT-OS-16/17 assert all eight; Q-16 should list the two extra states. |
| I-30 | 06 §2.4 writes gateway tokens "via SecretWriter" to secret/ESO, but SecretWriter is a library in `adc-console` (04 C5) and the `adc-controller` SA (where the adapter runs) has no write access to Secrets in `adc-secrets` (04 §7.5). | 04 vs 06 | IT-ESO-10 will fail one of the designs; decide where token values are written and grant RBAC accordingly. |
| I-31 | 04 C7 CredentialSync (and 06 §9.3) create the webhook-secret ExternalSecret in `adc-system`, but 04 §7.5 grants `adc-controller` ExternalSecret rights only in agents/egress/secrets namespaces. | 04 internal / 06 | Add `adc-system` ExternalSecret rights (label-restricted) or move the materialisation namespace; IT-ESO-10. |

---

## 9. Assumptions

| ID | Assumption |
|---|---|
| A7-1 | kind can run the platform's pinned kagent, agentgateway, ESO and ArgoCD versions on a CI runner (8 vCPU, 16 GiB); otherwise S4/S5 move to a long-lived test cluster with per-run namespaces. |
| A7-2 | ESO's fake provider suffices for `source.mode: external` tests, and the Kubernetes-backed store (k8s Secret never saved to git) is an acceptable "remote" for PushSecret tests; no named external secret provider is needed at component level. |
| A7-3 | `stub-llm` (08 §3.3) can be used as a kagent Model endpoint (Anthropic-compatible) in T3 (08 A-7). |
| A7-4 | Test-only RBAC may let the `probe` Pod read gateway-token Secrets in T3 (never shipped in the chart). |
| A7-5 | kagent and agentgateway CRD manifests for envtest are vendored from the pinned platform versions (`test/crds/<component>/<version>/`); a version bump re-runs S2 and S6. |
| A7-6 | Gitea branch protection and push-webhook semantics are close enough to GitHub for component tests; GitHub-specific behaviour is covered by 08. |
