# 04 — Detailed Design (component level)

Status: **draft, proposed**. Every design choice here is a proposal that implements
`00-inputs.md` (authoritative; its §13 "Decisions of 2026-12-10" supersede anything earlier),
`02-spec.md` (FR/UC/NFR/UI/Q IDs), `05-data-model.md` (console object model and storage),
`06-runtime-mapping.md` (generated runtime objects, GAP/V lists) and the proposed ADRs in
`03-architecture-decisions.md`. Terminology follows `01-glossary.md` exactly. Runtime facts are
taken only from `docs/research/kagent.md` (kagent `main` @ a7a377f2, `api.kagent.dev/v1alpha3`),
`docs/research/agentgateway.md` (agentgateway v1.8.1, `agentgateway.dev/v1alpha1`) and the
file-path citations in `06`.

*Revised (2026-12-10, `00` §13):* this document was reworked for the product-owner decisions of
2026-12-10. The main changes are:

* **The console is setup-only** (`00` §13.6): the Invocation Service (C9), the RuntimeClient (C10),
  all invocation REST endpoints (sync, SSE streaming, async, polling, push callbacks), the
  invocation sequences and the invocation telemetry are **withdrawn**. The console instead
  displays each Runtime Agent's internal and external **endpoint URL**
  `<base-url>/<worker-name>-<model-name>` (`00` §13.7; new C18, E37).
* **Inbound Auth Proxy** (new C17, ADR-004): the former Webhook Receiver (C11, withdrawn) becomes
  a separate deployable in front of agentgateway for *all* inbound calls (webhook verification
  and caller authentication); the console only produces its configuration.
* **Storage** (`00` §13.11, ADR-001): console objects are **ConfigMaps** behind the
  `StorageBackend` / `ObjectCodec` / `StatusStore` interfaces of `05` §10.1; status lives in status
  ConfigMaps in `adc-status`; admission is a ValidatingAdmissionPolicy on ConfigMaps (+ optional
  webhook). CRDs survive only as a later backend (`storage.backend: crd`).
* **Contains relations** (`00` §13.5): the PolicyEngine applies the containing object's
  adminRelate; the contained object's adminConnect governs adding it (`02` §5).
* **Harness, default AgentTemplate, reasoning effort, agent tools** (`00` §13.1–§13.4).
* **Credentials are read and written, incl. existing provider entries** (`00` §13.8): C5 becomes
  the **Credential Store** (ESO PushSecret / ExternalSecret).
* **Branch rules are not enforced** (`00` §13.9): the GitRepository form shows an admin reminder.

Withdrawn components, interfaces, endpoints and questions keep their IDs with the marker
**Withdrawn (2026-12-10)**; new items get new IDs.

Companion documents (not part of this file):

* `05-data-model.md` — the console's logical object model (Go types of Worker, Model,
  Connection, GitRepository, Prompt, Credential, schema version `v1alpha1`), the ConfigMap storage
  envelope (§2.0), status ConfigMaps (§2.4), the admission policy (§2.5), invariants DM-INV-xx,
  GitOps layout (§8) and the `StorageBackend` / `ObjectCodec` interfaces (§10.1). This document
  refers to those kinds by name and defines only API DTOs, component wiring and internal Go
  interfaces.
* `06-runtime-mapping.md` — field-level mapping of console kinds to kagent / agentgateway / ESO
  objects, including the inbound path (§6), the per-Model LLM route (§3.2) and the default
  AgentTemplate merge (§3.6.1). This document defines only the adapter's *interfaces*,
  sub-reconciler responsibilities and the decisions needed to make the interfaces precise.

Markers used in this document:

| Marker | Meaning |
|---|---|
| **(proposed)** | Design choice not decided by inputs; needs confirmation. |
| **06 GAP-xx** | Runtime gap or unverified runtime behaviour, numbered canonically in `06-runtime-mapping.md` §10 (verification items V-xx in `06` §12; spikes SP-xx in `07` §6). Must be verified by spike before implementation of the dependent part. Former IDs of this document are mapped in §12. |
| **ASM-nn** | Assumption about an external system not covered by the research (e.g. ArgoCD, ESO, IdP behaviour). |
| **D-Q-nn** | Open design question (§10). |
| **Withdrawn (2026-12-10)** | Item removed by the 2026-12-10 decisions; ID kept for traceability. |

---

## Table of contents

1. Component overview
2. Implementation languages and frameworks (proposed)
3. Component specifications
4. Interfaces (internal Go interfaces and external REST API)
5. Key sequences
6. Consistency model
7. Security design
8. Observability design
9. Deployment design
10. Open design questions and risks
11. Issues found in input documents
12. Gaps and assumptions register

---


## 1. Component overview

### 1.1 Component diagram

```mermaid
flowchart LR
  subgraph Browser
    UI["Console UI (SPA)"]
  end

  subgraph Callers["Agent callers (outside the console)"]
    EXTSYS["External systems<br/>(webhook senders)"]
    INTC["In-cluster callers<br/>(A2A clients)"]
  end

  subgraph Edge["Ingress edge"]
    CF["dev: Cloudflare tunnel"]
    APIGW["MVP: AWS API Gateway"]
    AGWEDGE["agentgateway<br/>edge Gateway adc-edge"]
  end

  subgraph ADC["namespace adc-system"]
    subgraph APIPOD["Deployment adc-console"]
      API["Console API server"]
      AUTH["AuthN/AuthZ module<br/>(OIDC, roles, PolicyEngine)"]
      OS["Object Store<br/>(GitOpsWriter + StorageBackend reader + snapshot cache)"]
      CS["Credential Store<br/>(PushSecret / reveal ExternalSecret)"]
      EPR["Endpoint URL Resolver"]
      CAT["Connector Catalog"]
      PR["Prompt Renderer"]
      AUD["Audit Logger"]
    end
    subgraph CTRLPOD["Deployment adc-controller"]
      CORE["Console controller core<br/>(ref resolution, fan-out, StatusStore)"]
      RA["Runtime Adapter: kagent<br/>(sub-reconcilers)"]
      ADM["Optional validating webhook<br/>(+ ValidatingAdmissionPolicy)"]
    end
    subgraph PROXYPOD["Deployment adc-inbound-proxy (separate deployable, proposed)"]
      IAP["Inbound Auth Proxy<br/>(WebhookVerifier, caller auth, identity JWT)"]
    end
    AGWIN["agentgateway ingress Gateway adc-ingress<br/>(reachable only from the proxy)"]
    TEL["Telemetry wiring<br/>(OTel SDK, all Go components)"]
  end

  subgraph EXT["External dependencies (provided)"]
    IDP["IdP (OIDC)"]
    GIT["Git server (GitHub)<br/>GitOps repo"]
    ARGO["ArgoCD"]
    ESO["ESO + secret provider<br/>(secret/ESO)"]
    KAG["kagent controller (A2A :8083)<br/>+ Runtime Agents"]
    AGWEG["agentgateway egress Gateway adc-egress<br/>(:8080 Connections, :8081 LLM routes)"]
    OTC["OTel Collector"]
    LOKI["Loki"]
    THANOS["Thanos"]
    TEMPO["Tempo"]
    ORIG["External origins<br/>(GitHub API, EKS, ES, ...)"]
    LLM["Inference endpoints"]
  end

  UI -->|HTTPS| CF & APIGW
  EXTSYS -->|HTTPS webhooks / agent calls| CF & APIGW
  CF --> AGWEDGE
  APIGW --> AGWEDGE
  AGWEDGE -->|console host: /, /api, /auth| API
  AGWEDGE -->|agent + webhook paths| IAP
  INTC -->|internal base URL| IAP
  IAP -->|authenticated, identity JWT| AGWIN
  AGWIN -->|HTTPRoute per Runtime Agent, A2A backend| KAG
  API --- AUTH & OS & CS & EPR & CAT & PR & AUD
  AUTH -->|OIDC code flow, JWKS| IDP
  OS -->|clone/fetch/push ConfigMap manifests| GIT
  OS -->|read object + status ConfigMaps, Application status| K8S[(Kubernetes API)]
  GIT -->|poll / webhook| ARGO
  ARGO -->|apply ConfigMaps in adc-objects| K8S
  CS -->|Secret + PushSecret, reveal ExternalSecret| K8S
  ESO --> K8S
  K8S --> CORE
  CORE --> RA
  CORE -->|status ConfigMaps in adc-status| K8S
  RA -->|kagent + agentgateway + ESO objects, proxy routing table| K8S
  ADM -.->|admission review| K8S
  IAP -.->|watch routing table + webhook Secrets| K8S
  KAG -->|egress: gateway origin only| AGWEG
  KAG -->|inference: per-Model LLM route| AGWEG
  AGWEG -->|TLS + injected Credential| ORIG
  AGWEG -->|provider key, reasoning effort injected| LLM
  TEL --> OTC
  IAP -.->|OTLP| OTC
  KAG -.->|OTLP / stdout logs| OTC
  AGWEG -.->|OTLP traces, access logs, /metrics| OTC
  OTC --> LOKI & THANOS & TEMPO
```

The console (C1–C8, C12–C16, C18) is not on the agent-call path: neither invocations nor webhook
deliveries pass through `adc-console` or `adc-controller` (`00` §13.6, NFR-031).

### 1.2 Component table

| # | Component | Kind | Deployment unit | Purpose (one line) | Main spec refs |
|---|---|---|---|---|---|
| C1 | Console UI | built | static assets served by `adc-console` | SPA for all UC flows (setup only) | UI-1…UI-19 |
| C2 | Console API server | built | `adc-console` Deployment | REST API, BFF for the UI, mutation pipeline | FR-001…FR-162 |
| C3 | AuthN/AuthZ module | built (library in C2) | in `adc-console` | OIDC login, session, role resolution, PolicyEngine (contains relations) | FR-001…FR-023, NFR-007 |
| C4 | Object Store | built (library in C2) | in `adc-console` | Git snapshot cache + GitOps commits (via ObjectCodec) + live/status reads via StorageBackend + ArgoCD status | FR-130…FR-137, FR-034 |
| C5 | Credential Store (secret/ESO) — *renamed from "Secret Writer"* | built (library) | in `adc-console`; linked into `adc-controller` for gateway tokens/keys | Read and write Credential values (managed and existing entries) via ESO PushSecret / ExternalSecret; delete managed entries | FR-040…FR-046, ADR-005 |
| C6 | Console controller core | built | `adc-controller` Deployment | Runtime-neutral reconcile loop: read through StorageBackend, resolve refs, render prompts, compute fan-out, write status via StatusStore, finalizers | FR-071…FR-076, FR-134 |
| C7 | Runtime Adapter (kagent) | built (plug-in to C6) | in `adc-controller` | kagent + agentgateway + ESO object generation; default AgentTemplate merge; per-Model LLM routes; inbound routes and proxy routing table; gateway tokens/keys | ADR-002, ADR-003, ADR-004, ADR-007, ADR-008 |
| C8 | Admission policy (+ optional validating webhook) | built | ValidatingAdmissionPolicy objects (chart); optional webhook endpoint in `adc-controller` | In-cluster guard on ConfigMaps in `adc-objects`: writer identity, envelope, kind immutability; optional JSON Schema + DM-INV-05 | `05` §2.5, FR-030, FR-072 |
| C9 | Invocation Service | **Withdrawn (2026-12-10)** | — | The console does not invoke agents (`00` §13.6). | FR-080…FR-086 (withdrawn) |
| C10 | RuntimeClient (A2A) | **Withdrawn (2026-12-10)** | — | No runtime invocation client in the console (ADR-002, ADR-006). | — |
| C11 | Webhook Receiver | **Withdrawn (2026-12-10)** — replaced by C17 | — | Webhook verification moved to the Inbound Auth Proxy (ADR-004). | — |
| C12 | Connector Catalog | built (library + embedded data) | in `adc-console` | Connector templates and instantiation | FR-120, FR-121, NFR-060 |
| C13 | Prompt Renderer | built (library) | linked into C2 and C6 | Deterministic prompt-chain rendering (preview == deployed) | FR-062…FR-067, FR-102, FR-112 |
| C14 | Audit Logger | built (library) | linked into C2 | Structured audit events to Loki stream | FR-160…FR-162 |
| C15 | Telemetry wiring | built (library) | linked into all Go components (incl. C17) | OTel SDK setup, propagation, standard attributes, redaction | FR-150…FR-155 |
| C16 | Helm chart | built | chart `adc` (+ sub-chart `adc-inbound-proxy`) | Installs C1–C8, C12–C18, VAPs, namespaces (incl. `adc-status`), ArgoCD Application, Gateways, Harness profiles and default AgentTemplates | FR-140…FR-144 |
| C17 | **Inbound Auth Proxy** (new 2026-12-10) | built (proposed; Q-30, `06` I-06-12) | separate Deployment `adc-inbound-proxy`, Service `adc-inbound` | Authenticates every inbound call (webhook shared-secret verification; caller auth for internal/external base URLs, Q-31) and forwards to agentgateway A2A routes | ADR-004, FR-088, FR-095…FR-100, UC-10 |
| C18 | **Endpoint URL Resolver** (new 2026-12-10) | built (library) | linked into C2 and C6 | Computes internal/external endpoint URLs `<base-url>/<worker>-<model>`, agent-card URLs and webhook URLs from Helm values | FR-087, FR-097, UC-18, UI-17 |
| X1 | kagent | external | platform | Runtime: Agents, AgentTemplates, ModelConfigs, EgressPolicies, Harnesses, A2A listener | research/kagent.md |
| X2 | agentgateway | external | platform | Egress Gateway (Connection routes, per-Model LLM routes, credential injection, per-agent authz); edge Gateway; ingress Gateway behind the proxy | research/agentgateway.md |
| X3 | ArgoCD | external | platform | Syncs GitOps repo `console/` (ConfigMaps) into namespace `adc-objects` | ADR-001 |
| X4 | ESO (+ secret provider) | external | platform | Materialises Secrets (ExternalSecret); pushes values (PushSecret) | ADR-005 |
| X5 | Git server (GitHub) | external | SaaS | Hosts the GitOps repo | FR-131 |
| X6 | IdP | external | SaaS / platform | OIDC provider; admin group claim | ADR-010 |
| X7 | OTel Collector → Loki / Thanos / Tempo | external | platform (dev: single collector) | Telemetry pipeline and backends | FR-150 |
| X8 | Ingress: Cloudflare tunnel (dev) / AWS API Gateway → agentgateway on EC2 kind (MVP) | external | platform | Public HTTPS entry | FR-143 |

### 1.3 Adjustments to the expected component list (with justification)

1. **Console controller core (C6) split from Runtime Adapter (C7).** NFR-011/NFR-012 require that
   adding a runtime only requires a new adapter. Reference resolution, prompt rendering, fan-out
   naming, finalizers and status writing are runtime-neutral and live in C6; C7 implements the
   `RuntimeAdapter` interface (§4.2.8) and nothing else. With the `kro`/`crossplane` storage
   backends parts of C7 move into compositions (`05` §10.1 `ComposesRuntimeObjects`); the
   interface stays the boundary.
2. **Prompt Renderer (C13) is a separate library** used by both the API (preview, FR-065) and the
   controller (deployment), so the preview is byte-identical to what is deployed.
3. **No separate status-aggregator component.** The displayed lifecycle state (Committed → … →
   Ready, FR-134) is computed at read time by the Object Store from (git snapshot, ArgoCD
   Application, status ConfigMap written by C6 through the StatusStore). C6 is the only writer of
   status.
4. **Storage is a pluggable backend** (`00` §13.11, ADR-001). C4 and C6 use only the logical
   object model of `05` §3 and the `StorageBackend` / `ObjectCodec` / `StatusStore` interfaces of
   `05` §10.1 (adopted in §4.2.5). The MVP backend is `configmap`; `crd`, `kro` and `crossplane`
   are later backends selected by Helm `storage.backend`.
5. **Inbound Auth Proxy (C17) is a separate deployable** (proposed, Q-30, ADR-004): it is on the
   data path of every agent call and webhook, must stay up while the console is down or being
   upgraded, scales with traffic, and needs neither git nor console-API rights — only its routing
   table and webhook secrets. The console's part is to *produce its configuration* (C7
   `InboundSync`, `06` §6.4).
6. **Endpoint URL Resolver (C18) is a library** shared by the API (display, E37) and the
   controller (status `runtimeAgents[].endpoints`, `webhookEndpoints`), so both always show the
   same URLs.
7. **Admission is declarative** (ValidatingAdmissionPolicy on ConfigMaps — no server needed) plus
   an **optional** validating webhook (`storage.configmap.validatingWebhook.enabled`, default
   false) that runs the JSON Schema and the Runtime Agent name-collision check (DM-INV-05). User
   authorization cannot be enforced at admission because ArgoCD is the applier (§7.2).
8. **No console database** (FR-130) and **no invocation state** (`00` §13.6). Idempotency keys are
   bounded in-memory caches (documented loss on restart).

---

## 2. Implementation languages and frameworks (proposed)

| Component | Language / framework (proposed) | Justification |
|---|---|---|
| C2 API server, C3, C4, C5, C12, C13, C14, C18 | **Go 1.24+**, stdlib `net/http` (1.22+ pattern mux) or `chi`; **oapi-codegen** server stubs from the OpenAPI document (§4.3); `coreos/go-oidc/v3` + `golang.org/x/oauth2`; `go-git/v5` for git (shell-out to `git` CLI as fallback for large repos); `client-go` informers via `controller-runtime` cache; `santhosh-tekuri/jsonschema` (or equivalent) + `cel-go` for the `05` JSON Schema + CEL rules | Same language as kagent/agentgateway controllers and Kubernetes ecosystem; single static binary; first-class OTel SDK; contract-first API keeps UI and server types in sync. |
| C6 controller core, C7 adapter, C8 optional webhook | **Go + controller-runtime** (kubebuilder layout), server-side apply with field managers, `envtest` for tests | Standard for Kubernetes controllers; leader election, informers, field indexes, finalizers out of the box. kagent/agentgateway Go API types can be imported (or applied as unstructured to avoid version coupling — D-Q-01). |
| C9 Invocation Service, C10 RuntimeClient | **Withdrawn (2026-12-10)** | — |
| C17 Inbound Auth Proxy | Go, stdlib `net/http` + `httputil.ReverseProxy` (streaming pass-through with `FlushInterval: -1` for SSE), `crypto/hmac`, `crypto/subtle`, `client-go` informer for its routing table and Secrets; a minimal hand-written A2A `SendMessage` request builder for webhook deliveries (ASM-01) | Small, hardened, low-latency; shares telemetry library; no console dependencies. Adopting an existing proxy with a verification plugin is the alternative (D-Q-19). |
| C1 Console UI | **React 19 + TypeScript + Vite**; TanStack Query (server cache, ETag handling); React Router; `openapi-typescript` generated types; CodeMirror 6 (prompt editing); dnd-kit (chain reordering); native `EventSource` for the status watch stream; Playwright + Vitest | Mainstream, typed, good accessibility tooling (UI-16); generated types prevent drift from API. |
| C8 static rules | Kubernetes **ValidatingAdmissionPolicy** (CEL) shipped in the Helm chart (`05` §2.5) | No extra runtime component; works when the controller is down. |
| C15 Telemetry | OTel Go SDK (traces, metrics via OTLP), `log/slog` JSON handler with trace correlation; browser: `@opentelemetry/sdk-trace-web` (optional, D-Q-12) | OTLP everywhere matches FR-150 and ADR-009. |
| C16 Helm chart | Helm 3, `values.schema.json` generated from the commented values (§9.1) | FR-140/FR-144 startup validation also enforced at `helm install`. |

Repository layout (proposed): one Go module `github.com/<org>/adc` with `cmd/adc-console`,
`cmd/adc-controller`, `cmd/adc-inbound-proxy`, `pkg/api` (OpenAPI + generated),
`pkg/authz`, `pkg/objectstore`, `pkg/storage` (StorageBackend + `configmap` backend, `05` §10.1),
`pkg/credentials`, `pkg/runtime` (interfaces), `pkg/runtime/kagent` (adapter), `pkg/endpoints`,
`pkg/inbound` (proxy), `pkg/prompt`, `pkg/catalog` (+ `catalog/*.yaml`), `pkg/audit`,
`pkg/telemetry`; `web/` (UI); `charts/adc` (+ `charts/adc-inbound-proxy`).

---

## 3. Component specifications

Namespaces used below (configurable, §9.2; authoritative list `06` §1.1): `adc-system` (console
components, Inbound Auth Proxy, ingress Gateway behind the proxy, inbound routes), `adc-objects`
(console-object ConfigMaps, synced by ArgoCD), `adc-status` (status ConfigMaps written by C6, not
managed by ArgoCD), `adc-secrets` (Credential push/reveal Secrets, PushSecrets, gateway tokens and
keys), `adc-runtime` (kagent objects), `adc-egress` (agentgateway egress objects incl. per-Model
LLM routes). Metric names use the prefix `adc_`; all metrics also carry the OTel resource
attributes `service.name`, `service.version`, `k8s.namespace.name`, `k8s.pod.name`.

Common log fields (all components, §8.4): `ts`, `level`, `msg`, `service`, `trace_id`, `span_id`,
`component`, plus the component-specific fields listed below.

### 3.1 C1 Console UI (SPA)

* **Responsibilities:** all screens UI-1…UI-19 (UI-10 withdrawn); form validation mirroring server
  rules (names, sizes, derived Runtime Agent names, collision warnings); greying-out driven by the
  server-computed `allowedActions` on each resource (never computes authorization itself, FR-005);
  lock display of contained lists when the **containing** object has adminRelate set (UI-6);
  prompt chain editor and live preview (calls the render endpoint, debounced 150 ms, NFR-045);
  sync-progress badges using the `/api/v1/watch` SSE stream (lifecycle events only); ETag/If-Match
  handling and 409 reload/diff (UI-14); telemetry deep links from URL templates provided by
  `/api/v1/config` (UC-15, UI-11).
* **Setup-only screens added 2026-12-10:**
  * **Endpoint URLs (UI-17, UC-18):** the Worker page lists, per Runtime Agent, readiness, the
    internal and external endpoint URL (from E37) with copy buttons, the agent-card URL, the
    Worker's invocation mode with the A2A method callers use (`06` §7), and the webhook URLs of
    inbound Connections. No URLs when the Worker has no Models (UC-8); a missing base URL shows a
    hint for the admin (UC-18 1b); a non-`Ready` Runtime Agent shows its URL with the status reason
    (UC-18 1c); when external agent calls are disabled at the proxy (Q-31, D-Q-21) the external
    URL carries the note "external calls not enabled".
  * **Harness and default AgentTemplate (UI-7, FR-077, FR-079):** effective harness profile shown
    read-only to users; editable (allow-list `runtime.kagent.harnessOverride.allowedProfiles`) by
    admins with the confirmation "Runtime Agents will be recreated" (`06` GAP-05); read-only list
    of the default AgentTemplate's MCP tools and Skills (E38).
  * **rw-branch reminder (UI-18, FR-113):** the GitRepository form shows, for access mode
    `rw-branch`, a reminder to configure branch protection rules and/or scope the token; the
    console does not enforce branch names. No other branch-related validation.
  * **Model reasoning (UI-19, FR-054):** reasoning enumeration with the hint "applied as adaptive
    thinking + effort". When the platform has reasoning switched off
    (`runtime.kagent.reasoning.enabled: false`), the Model's status panel shows condition
    `SettingsApplied=False, ReasoningDisabledByPlatform` (platform state; see Issue I-22).
  * **Credential source (UC-2, FR-046):** "new value" vs "existing secret/ESO entry" (store,
    key, properties); existing entries can be revealed and written like managed ones; a pinned
    version is shown read-only.
* **Withdrawn (2026-12-10):** invocation/chat panel (UI-10), Activity/Invocations section,
  invocation SSE handling.
* **Owned data:** none persistent. Never stores secret values in browser storage (NFR-001): a
  revealed value is held only in component state and cleared on navigation/30 s timeout.
* **Dependencies:** Console API (same origin, cookie session + CSRF header).
* **Deployment unit:** static files embedded in the `adc-console` binary (`go:embed`), served
  under `<externalPath>/` with `Cache-Control: no-cache` for `index.html`, immutable hashed assets.
* **Scaling/HA:** follows `adc-console`.
* **Failure modes:** API unreachable → global banner, retry with backoff; watch-stream drop →
  automatic reconnect with `Last-Event-ID`; stale ETag → 409 dialog; session expired (401) →
  redirect to login preserving the route (unsaved form state kept in memory only).
* **Telemetry:** optional browser tracing (D-Q-12) sending `traceparent` on API calls; otherwise
  the API creates the root span. Problem bodies show the `traceId`.

### 3.2 C2 Console API server

* **Responsibilities:** serve the REST API (§4.3) and the SPA; run the **mutation pipeline**
  (below) for every write; serve endpoint-URL and runtime-profile reads (E37, E38); expose
  `/healthz`, `/readyz`, `/metrics`; host the GitOps-repo push hook (`/hooks/gitops`); emit audit
  events. *Withdrawn (2026-12-10):* the A2A push-notification callback `/internal/a2a/push/{token}`
  and all invocation handling.
* **Mutation pipeline** (identical for all kinds; each step is a span):
  1. `authn` — session cookie or bearer token → `Principal` (C3).
  2. `decode` — strict JSON decode (unknown fields rejected), size limits.
  3. `load` — `ObjectStore.Get` current object + snapshot commit `C0`; check `If-Match`
     (stale version → 409 `conflict`, FR-034) early for fast failure.
  4. `default` — kind defaults incl. flags (FR-011), JSON Schema defaults (`05` §2.2), and the
     Helm defaults written explicitly on create (`workers.defaults.invocationMode`,
     `workers.defaults.harnessProfile`, `05` §3.6).
  5. `validate` — envelope-independent JSON Schema + CEL rules of the kind (`05` §2.5, via
     `ObjectCodec.Schema`), names (FR-030), immutability (FR-032), references exist (FR-035),
     Runtime Agent names/collisions (FR-072), rule ambiguity (FR-093), webhook ID uniqueness
     (FR-096), adapter capabilities (e.g. max distinct Prompt refs for the Worker's harness profile,
     §4.2.8), harness profile exists (DM-INV-27), size limits (FR-067), Credential type
     compatibility (DM-INV-14).
  6. `authorize` — `PolicyEngine.AuthorizeChange(principal, before, after)` (contains relations,
     FR-017–FR-021, §4.2.2).
  7. `secrets` — only for Credential value operations: `CredentialStore.Put/Generate` **before**
     the commit for `managed` entries (compensating `Delete` if the commit ultimately fails for a
     newly created value); for `existing` entries the commit comes first (§4.3.5 E13–E16).
  8. `commit` — `GitOpsWriter.Commit(ChangeSet)` with manifests produced by
     `StorageBackend.Codec().Encode`; inside the commit transaction steps 5–6 are **re-executed
     against the tree being committed onto** (closes TOCTOU, UC-7 7a/7b, §6.2).
  9. `audit` — `AuditLogger.Record` (sync, before response).
  10. `refresh` — best-effort ArgoCD refresh request (FR-133), async, never fails the request.
  11. `respond` — 200/201/202 with the new representation, `ETag`, `X-ADC-Commit`, lifecycle
      state `Committed`.
* **Owned data:** none persistent; in-memory: git snapshot (via C4), session-key material,
  idempotency cache.
* **Dependencies:** C3, C4, C5, C12, C13, C14, C18; Kubernetes API (target cluster); IdP; git
  server. No dependency on kagent or the Inbound Auth Proxy.
* **Deployment unit:** Deployment `adc-console` (port 8080 HTTP behind ingress, 9090 metrics,
  8081 health). ServiceAccount `adc-console`.
* **Scaling/HA:** MVP 1 replica (NFR-030). The design is multi-replica-safe: git writes use
  non-fast-forward retry (§6.2); read-your-writes across replicas via `X-ADC-Min-Commit` (§6.1).
  PDB `minAvailable: 0` for MVP.
* **Failure modes:** see §6.4 matrix. Summary: git down → writes 503 `gitUnavailable`, reads from
  last snapshot with `X-ADC-Snapshot-Age`; secret/ESO down → Credential value ops 503; Kubernetes
  API down → status shows `Unknown`, writes still commit; IdP down → no new logins, existing
  sessions continue until expiry. kagent or proxy outages do not affect the API (they show only in
  status).
* **Telemetry:**
  * Spans: `HTTP <method> <route>` (server, semconv `http.*`), `adc.api.mutation` with children
    `adc.authz.decide`, `adc.validate`, `adc.credential.<op>`, `adc.gitops.commit`,
    `adc.audit.record`, `adc.argocd.refresh`.
  * Metrics: `adc_http_requests_total{route,method,code}`, `adc_http_request_duration_seconds{route,method}`
    (histogram), `adc_mutations_total{kind,verb,outcome}`, `adc_authz_denials_total{kind,action,reason}`
    (FR-023), `adc_sessions_active` (gauge), `adc_login_total{outcome}`.
  * Log fields: `route`, `method`, `status`, `duration_ms`, `subject_hash`, `role`, `kind`, `name`,
    `commit_sha`, `problem_code`.

### 3.3 C3 AuthN/AuthZ module

* **Responsibilities:**
  * OIDC authorization-code flow with PKCE (BFF pattern: tokens never reach the browser);
    session issuance as an encrypted, HttpOnly, Secure, `SameSite=Lax` cookie; CSRF token
    (double-submit, header `X-CSRF-Token`) for unsafe methods (NFR-008).
  * Bearer-token authentication for non-browser API clients (JWT validated against IdP JWKS, issuer,
    audience `auth.oidc.apiAudience`) (proposed).
  * Role resolution: `admin` iff the configured groups claim contains `auth.adminGroup`, else
    `user` (FR-002, ADR-010). Role is fixed for the session lifetime (D-Q-05).
  * **PolicyEngine** — single, pure, side-effect-free decision function for every row of the
    permission matrix (§5 of spec; NFR-007), plus `allowedActions` computation for the UI.
* **Owned data:** cookie encryption/signing keys (from secret/ESO, keyset with rotation: newest key
  signs, all keys verify); no user store.
* **Dependencies:** IdP (discovery, JWKS, token endpoint); C4 snapshot (to evaluate flags of
  referenced objects).
* **Deployment unit:** library inside `adc-console` (and the PolicyEngine is also linked into the
  admission webhook for structural checks only, §7.2).
* **Scaling/HA:** stateless; JWKS cached (respect `Cache-Control`, refresh on unknown `kid`).
* **Failure modes:** IdP discovery fails at startup → not ready (UC-1 3a); JWKS refresh fails →
  keep cached keys up to 24 h; missing groups claim → role `user` (fail-safe) + warning log;
  PolicyEngine panics are impossible by construction (pure function, fuzz-tested), but any error
  is treated as deny.
* **Telemetry:** spans `adc.auth.login`, `adc.auth.callback`, `adc.authz.decide`
  (attributes `adc.authz.action`, `adc.authz.allowed`, `adc.authz.reasons`); metrics
  `adc_login_total{outcome}`, `adc_authz_decisions_total{action,allowed}`,
  `adc_authz_denials_total{kind,action,reason}`; log fields `subject_hash`, `role`, `action`,
  `reasons`.

### 3.4 C4 Object Store (GitOps writer + StorageBackend reader/cache)

*Revised (2026-12-10, ADR-001, `05` §2, §8, §10.1):* console objects are ConfigMaps; all
storage-specific code sits behind `StorageBackend` / `ObjectCodec` / `StatusStore`; the former
`ClusterReader` over CRDs is replaced (§4.2.5).

* **Responsibilities:**
  * Maintain an in-memory **snapshot** of all console objects decoded from the GitOps repo at a
    commit (source of truth, FR-135) with `ObjectCodec.Decode` (applies JSON Schema defaults;
    invalid files are exposed with state `Error`, reason `EnvelopeInvalid` / `InvalidSpec`),
    refreshed by: periodic fetch (default 30 s), the GitHub push hook `/hooks/gitops`
    (HMAC-verified), and after own commits.
  * Indexes: by kind/name; **containers index** (contained object → containing objects, i.e.
    referrers, FR-031, "used by" counts UI-2); Runtime Agent name index (FR-072); webhook ID index
    (FR-096).
  * **GitOpsWriter**: one commit per mutation (FR-131), commit message format (`05` §8.3), secret
    scan (FR-132), optimistic concurrency via per-file git blob SHA (ETag) and non-fast-forward
    retry. File paths and contents come from `StorageBackend.Codec()` (`Path`, `Encode`): with the
    `configmap` backend each file `console/<kind-plural>/<name>.yaml` is one ConfigMap
    `<kind>.<name>` in `adc-objects` with the `05` §2.0 envelope (annotations
    `console.adc.dev/kind`, `console.adc.dev/schema-version`, `console.adc.dev/change-id`, audit
    annotations, sync-wave; single data key `spec.yaml`). **Never status, no runtime kinds, no
    secret values** (DM-INV-25, DM-INV-31).
  * **Live and status reads** through `StorageBackend.Get/List/Watch` (informers on ConfigMaps in
    `adc-objects` labelled `console.adc.dev/managed=true`) and `StorageBackend.Status()`
    (informer on status ConfigMaps in `adc-status`, key `status.yaml`), plus the
    **ArgoStatusReader** on the ArgoCD `Application` (sync revision/status/health);
    lifecycle-state computation (§6.1).
  * Repository layout: `05` §8.1 (authoritative): `console/<kind-plural>/<name>.yaml` for Worker,
    Model, Connection, GitRepository, Prompt, Credential; `console/README.md` (generated,
    do-not-edit notice). The path is identical for every storage backend (a backend migration
    rewrites contents, not paths, `05` §10.3).
* **Owned data:** local clone (emptyDir, shallow `--depth 50`, single branch `gitops.branch`);
  in-memory snapshot and indexes.
* **Dependencies:** git server (HTTPS + token from secret/ESO), Kubernetes API, ArgoCD
  Application (ASM-02).
* **Deployment unit:** library in `adc-console`.
* **Scaling/HA:** each replica holds its own clone and snapshot; correctness relies on git
  (§6.2). Memory: ≤ 500 objects × ≤ 64 KiB ≈ 32 MiB worst case (NFR-040).
* **Failure modes:** push rejected non-ff → bounded retry (3×, jittered 100–400 ms) re-running
  validation/authz; push rejected for auth → 503 `gitUnavailable` + alert; repo contains an
  undecodable manifest (out-of-band edit) → object exposed with state `Error`
  (`reason: EnvelopeInvalid | UnsupportedSchemaVersion | InvalidSpec`), others unaffected;
  snapshot older than 5 min → readiness stays OK, `adc_gitops_snapshot_age_seconds` alert.
* **Telemetry:** spans `adc.gitops.fetch`, `adc.gitops.commit` (attrs `adc.commit.sha`,
  `adc.commit.files`, `adc.commit.retries`), `adc.gitops.push`, `adc.storage.status`; metrics
  `adc_gitops_commits_total{outcome}`, `adc_gitops_commit_duration_seconds` (NFR-041),
  `adc_gitops_push_retries_total`, `adc_gitops_snapshot_age_seconds`,
  `adc_gitops_commit_to_synced_seconds{kind}` (FR-153, NFR-042), `adc_secret_scan_blocks_total`;
  log fields `commit_sha`, `parent_sha`, `files`, `retries`.

### 3.5 C5 Credential Store (secret/ESO) — formerly "Secret Writer"

*Rewritten (2026-12-10, `00` §13.8, ADR-005, `05` §3.1, `06` §3.1.1):* the console **reads and
writes** Credential values for both `source.type: managed` (entry created by the console) and
`source.type: existing` (entry already in the secret provider). The component is renamed
**Credential Store** and its interface `CredentialStore` (§4.2.6) because it now reads as well as
writes; all documents now use this name (`03` ADR-005, `05` §3.1, `06`, `07` §2.6; Issue I-16
resolved).
**The mechanics below are to be revisited** (`00` §13.8; `06` GAP-29, V-1, V-23; `02` Q-29).

* **Responsibilities:**
  * **Write** (create with value, update, rotate, generate webhook secret), `managed` and
    `existing`: write Secret `adc-push-<cred>` in `adc-secrets` (keys = console property names:
    `value`, or `username`/`password`; `previous` during a webhook overlap window) and apply ESO
    `PushSecret adc-push-<cred>` targeting `remoteRef.storeRef` / `remoteRef.key`, mapping each
    console key to the provider property named in `remoteRef.properties` (`06` §3.1.1). For
    `existing` entries only the named properties are pushed and the PushSecret must never delete
    the remote entry (deletion/update policy VERIFY `06` V-23). When `secrets.storeRef` is the
    chart's **Kubernetes-backed store**, C5 writes the store Secret directly instead (store-specific
    key mapping, Issue I-12).
  * **Read** (reveal, only after PolicyEngine `revealValue` and a written audit event): apply ESO
    `ExternalSecret adc-reveal-<cred>` (force-sync) → Secret `adc-reveal-<cred>` in `adc-secrets`,
    wait for `Ready` (≤ `secrets.reveal.timeout`, default 10 s), read the value, then delete both
    objects (proposed, `05` DM-Q-16; avoids a permanent plaintext copy; Issue I-13 on the namespace).
  * **Generation** (FR-043): `spec.generation` (`bytes` ≥ 32 from `crypto/rand`, `encoding`
    hex|base64url); only for `managed` `webhook-shared-secret` Credentials (DM-INV-29). During
    `spec.rotation.overlapSeconds` the old value is kept in property `previous` with
    `previousUntil` (Q-13).
  * **Delete** (FR-045, DM-INV-24): `managed` → remove the provider entry (PushSecret deletion
    policy or provider API, `06` GAP-29) and the push Secret; `existing` → remove only the push
    Secret/PushSecret, **never** the provider entry.
  * **Read-only entries:** `remoteRef.version` pinned → value writes rejected with
    `*ValueReadOnlyError` (409 `valueReadOnly`, DM-INV-32).
  * The **git-side** effect of a value write (bump of `spec.valueVersion` and annotations
    `console.adc.dev/value-written-at|by`, commit verb `write-value` for E13/E14 and `rotate` for
    E15, `05` §3.1/§8.3) is performed by
    the API via the Object Store, not by C5.
* **Gateway tokens and per-Model gateway keys:** the same library is linked into `adc-controller`,
  where C7 writes per-Runtime-Agent gateway tokens (`<secrets.remoteKeyPrefix>gateway-tokens/<a>`,
  `06` §2.4) and per-Model gateway keys (`<secrets.remoteKeyPrefix>gateway-keys/models/<m>`,
  `06` §3.2). These are system values (`managed`, label `console.adc.dev/type=gateway-token|gateway-key`):
  no Credential object, never revealed through the API.
* **Owned data:** push Secrets and PushSecrets in `adc-secrets` (labels
  `console.adc.dev/credential=<name>`, annotation `console.adc.dev/value-version=<n>` mirroring
  `spec.valueVersion`; never the value in annotations); short-lived reveal ExternalSecrets/Secrets.
* **Dependencies:** Kubernetes API (RBAC limited to `secrets`, `pushsecrets`, `externalsecrets` in
  `adc-secrets`), ESO.
* **Deployment unit:** library in `adc-console` (and `adc-controller` for system values).
* **Scaling/HA:** stateless; Secret updates use `resourceVersion` optimistic concurrency.
* **Failure modes:** Kubernetes API unavailable → `*UnavailableError{kubernetes}` (503), nothing
  committed (UC-2 5a); PushSecret not `Ready` within 30 s → the API returns 202 with Credential
  state `Syncing`, and C6 later sets condition `ValueWritable=False, PushSecretFailed` with ESO's
  message (UC-2 5b); reveal ExternalSecret not `Ready` within the timeout →
  `*UnavailableError{secretStore}` (503); conflict on concurrent rotate → `*ConflictError` (409);
  pinned version → `*ValueReadOnlyError` (409).
* **Telemetry:** spans `adc.credential.put|generate|reveal|delete` (attributes: credential name,
  `adc.credential.source_type`, `adc.credential.value_version`; **never the value**); metrics
  `adc_credential_ops_total{op,source_type,outcome}`, `adc_credential_reveals_total{role}`,
  `adc_credential_reveal_wait_seconds`; log fields `credential`, `op`, `source_type`,
  `value_version`.

### 3.6 C6 Console controller core

* **Responsibilities (runtime-neutral):**
  * Read console objects through `StorageBackend.Get/List/Watch` (ConfigMaps in `adc-objects`);
    re-validate envelope + JSON Schema + cross-object invariants (`05` §9 step 4; out-of-band git
    edits) and report `Valid=False` with the `05` §2.4.1 reasons; invalid Workers keep their
    last-known-good runtime objects.
  * Build a fully resolved **desired snapshot** per Worker (`WorkerDesired`, §4.2.8): contained
    Models, Connections, GitRepositories, Credentials, rendered prompt (via C13), Runtime Agent
    names (`<worker>-<model>`, FR-071), harness profile, endpoint URLs (via C18), inbound bindings.
  * Field indexes for reverse lookups so that a change to a Prompt/Model/Connection/GitRepository/
    Credential re-enqueues every containing Worker (FR-052, FR-066, FR-101); watch the default
    AgentTemplates and Harness profiles (via C7 `SetupWatches`) so platform changes regenerate
    dependent Runtime Agents (`06` §3.6.1).
  * Credential rotation propagation: on `spec.valueVersion` > `status.observedValueVersion` call
    `RuntimeAdapter.RefreshCredential` (UC-14).
  * **Finalizers on object ConfigMaps** (the VAP lets the controller change `metadata.finalizers`
    only, `05` §2.5 rule 2): `console.adc.dev/in-use` on Model, Connection, GitRepository, Prompt,
    Credential while contained by any object (DM-INV-22), and `console.adc.dev/runtime-cleanup`
    on objects with generated runtime objects (DM-INV-23, `06` §1.4). ArgoCD interaction `06` V-21.
  * **Write status through `StorageBackend.Status()`** — with the `configmap` backend one status
    ConfigMap per object in `adc-status` (same name `<kind>.<name>`, key `status.yaml`, annotation
    `console.adc.dev/object-uid`, `05` §2.4): `observedSpecHash` (SHA-256 of `spec.yaml`; replaces
    `metadata.generation`), `observedChangeId`, `runtimeSpecHash`, `sync`, `phase`, conditions
    `Synced`, `Valid`, `ReferencesResolved`, `RuntimeReconciled`, `Ready` (+ kind-specific, e.g.
    `SecretResolved`, `ValueWritable`, `SettingsApplied`, `WebhookReady`, `InboundRoutesAccepted`),
    per-Runtime-Agent entries for Worker incl. `endpoints` (FR-075, FR-078),
    `webhookEndpoints`, `Credential.status.materializations` and `observedValueVersion`. A flag-
    or description-only change leaves `runtimeSpecHash` unchanged and triggers no runtime work.
  * Delete status ConfigMaps after their object is gone; orphan sweep by `object-uid` (`05` §2.4).
* **Owned data:** status ConfigMaps in `adc-status`; finalizers on object ConfigMaps.
* **Dependencies:** Kubernetes API, StorageBackend, C7 (adapter), C13, C18.
* **Deployment unit:** Deployment `adc-controller` (2 replicas, leader election via Lease
  `adc-controller`; only the leader reconciles; the optional validating webhook is served by all
  replicas).
* **Scaling/HA:** single active reconciler; `MaxConcurrentReconciles` 4 per kind; requeue with
  exponential backoff (5 ms → 5 min) per controller-runtime defaults.
* **Failure modes:** adapter returns retriable error → condition `RuntimeReconciled=False,
  reason=ApplyFailed`; non-retriable (`*UnsupportedError`, invalid mapping) → `Ready=False,
  reason=<code>` without retry storm; unresolved reference (out-of-band) → `ReferencesResolved=False`,
  previously applied runtime objects are **kept** (no destructive action on partial state); status
  write conflict (object deleted and recreated, `object-uid` changed) → status ConfigMap replaced.
* **Telemetry:** spans `adc.reconcile` (attrs `adc.kind`, `adc.name`, `adc.reconcile.result`);
  metrics `adc_reconcile_total{kind,result}`, `adc_reconcile_duration_seconds{kind}`,
  `adc_objects{kind,state}` (gauge), `adc_runtime_agents{state}` (gauge),
  `adc_status_writes_total{kind,outcome}`; controller-runtime default metrics; log fields `kind`,
  `name`, `spec_hash`, `result`, `requeue_after`.

### 3.7 C7 Runtime Adapter — kagent implementation

Implements `RuntimeAdapter` (§4.2.8). Field-level output is specified in `06-runtime-mapping.md`;
the decisions needed for the interfaces are fixed here.

Sub-reconcilers (each idempotent, server-side apply with field manager `adc-runtime-adapter`,
ownership labels `app.kubernetes.io/managed-by=adc-runtime-adapter`,
`console.adc.dev/owner-kind`, `console.adc.dev/owner-name`, `console.adc.dev/runtime-agent`,
`console.adc.dev/adapter-version` and annotations `console.adc.dev/owner-spec-hash`,
`console.adc.dev/change-id` exactly as in `06` §1.3). Object names, namespaces, header names,
ConfigMap keys and the egress URL scheme below are **summaries of `06-runtime-mapping.md`**, which
is authoritative for them. When `StorageBackend.Capabilities().ComposesRuntimeObjects` is true
(`kro`/`crossplane`), the per-object sub-reconcilers marked † are skipped (`05` §10.1).

| Sub-reconciler | Input | Output objects (runtime namespace `adc-runtime` unless noted) | Basis |
|---|---|---|---|
| **CredentialSync** † | Credential | ESO `ExternalSecret` `adc-cred-<credential>` per consumer namespace — `adc-egress` (Model inference keys, *revised 2026-12-10*; Connection/GitRepository bindings) and `adc-system` (webhook shared secrets read by C17, target Secret labelled `console.adc.dev/type=webhook-shared-secret`) — reading `source.remoteRef`; created only where a consumer exists; reported in `status.materializations` | ADR-005, `05` §3.1, `06` §3.1 |
| **ModelSync** † | Model | kagent `ModelConfig` `adc-model-<m>` (provider, `model`, `anthropic.baseUrl = <runtime.egressGateway.llmBaseUrl>/m/<m>`, `apiKeySecret: adc-llmkey-<m>`, `maxTokens`, sampling/caching; plus `adc-model-<m>-claude` when a Claude-family profile uses it); per-Model gateway key (via C5) + ExternalSecrets `adc-llmkey-<m>` in `adc-runtime` and `adc-egress`; in `adc-egress`: `AgentgatewayBackend`, `HTTPRoute` (listener `llm`) and `AgentgatewayPolicy` `adc-llm-<m>` (gateway-key `apiKeyAuthentication`, provider key `backend.auth`, and — only if `runtime.kagent.reasoning.enabled` — the `thinking` override + `output_config.effort` CEL merge); reasoning off by platform → `SettingsApplied=False, ReasoningDisabledByPlatform` | ADR-003, ADR-008, `06` §3.2 |
| **PromptSync** † | Prompt | ConfigMap `adc-prompt-<p>` (key `prompt`, label `kagent.dev/prompt-library: "true"`), generated **only while** at least one Worker with at least one Runtime Agent contains the Prompt | ADR-007, `06` §3.3 |
| **ConnectionSync** † (incl. GitRepository) | Connection / GitRepository | in `adc-egress`, per used origin `<o>`: `AgentgatewayBackend` `<c>-<o>`, `HTTPRoute` `<c>-<o>` (listener `http`; one named rule per path rule: path-prefix + method match, `URLRewrite`, header strip), access `AgentgatewayPolicy` `<c>-<o>-access` (`traffic.apiKeyAuthentication`), credential `AgentgatewayPolicy` `<c>-<o>-<r>-cred` per rule with a binding (`backend.auth`); ExternalSecret `adc-gwkeys-<c>` | ADR-003, `06` §3.4–§3.5 |
| **WorkerSync** | WorkerDesired | per Runtime Agent `<a>` = `<worker>-<model>`: kagent `AgentTemplate` `<a>` = **merge** of the harness profile's default AgentTemplate (`06` §3.6.1: console owns `modelConfig`, `description`, `systemPrompt`, `promptTemplate` — console data sources appended after the default's; `tools`, `skills`, `plugins`, `outputSchema*` and unknown fields copied verbatim; a default `systemPrompt` is ignored with Worker warning `DefaultTemplateFieldIgnored`) and `Agent` `<a>` (`template.ref: <a>`, `harnessRef` from `runtime.kagent.harnessProfiles.<profile>.harness`, `egressPolicyRefs: [<a>-egress]` only with outbound Connections/GitRepositories); per Worker: ConfigMap `adc-worker-<w>` (inline text, `connections`, `git.<c>[.<m>]`) | ADR-007, ADR-008, `06` §3.6, §5 |
| **InboundSync** (new 2026-12-10) | WorkerDesired + Connections with `inbound` | in `adc-system`: `HTTPRoute <a>-inbound` on Gateway `adc-ingress` (`<agentPathPrefix>/<a>` → `/agents/adc-runtime/<a>`, backend `AgentgatewayBackend adc-kagent-a2a`); `AgentgatewayPolicy <a>-inbound-limits` (`traffic.rateLimit.concurrency`) when `maxConcurrentInvocations` is set (VERIFY `06` V-22); the **Inbound Auth Proxy routing table** ConfigMap `adc-inbound-routes` (§4.2.14) with webhook routes `/webhooks/<c>/<id>` → `<w>-<targetModel or first Model>`, verification scheme per Connection, Secret names `adc-cred-<sharedSecret>`, and the set of known Runtime Agents | ADR-004, ADR-006, `06` §6.2, §6.4 |
| **GatewayToken** | Runtime Agents with egress | per Runtime Agent with at least one outbound Connection/GitRepository: 256-bit token written via C5 to `<secrets.remoteKeyPrefix>gateway-tokens/<a>`; ExternalSecret `<a>-gw-token` (`adc-runtime`); kagent `EgressPolicy` `<a>-egress` (single destination = egress gateway origin, header injection from `<a>-gw-token`); key `<a>` in ExternalSecret `adc-gwkeys-<c>` (`adc-egress`) for every attached `<c>` | ADR-003, `06` §2.4, §4 |
| **Status** | kagent `Agent.status.conditions` (`Accepted`, `EgressPoliciesApplied`, `ResolvedRefs`, `Compatible`, `Ready`), `ModelConfig.status`, ExternalSecret/PushSecret status, HTTPRoute `Accepted`/`ResolvedRefs` (egress, LLM and inbound routes), proxy-reported routing-table hash | `RuntimeStatus` returned to C6 | `06` §8 |

Key mapping decisions (fixed here because interfaces depend on them; details in `06`):

* **Egress addressing (ADR-003): path prefix per Connection origin on one gateway origin.**
  The egress Gateway `adc-egress` listens in-cluster on plain HTTP port 8080 (listener `http`,
  `runtime.egressGateway.baseUrl`, default `http://adc-egress.adc-egress.svc.cluster.local:8080`).
  Every Connection origin is reached at `<baseUrl>/c/<connection>/<origin-name>/<path>` (`06`
  §2.3). Rationale: one origin ⇒ exactly one kagent EgressPolicy destination per Runtime Agent
  (research/kagent.md §4), no per-Connection DNS names.
* **Per-agent authorization:** the kagent EgressPolicy injects header `X-ADC-Gateway-Token`
  (`runtime.egressGateway.tokenHeader`). Each Connection origin's access policy `<c>-<o>-access`
  checks it with `traffic.apiKeyAuthentication` against `adc-gwkeys-<c>`, a Secret holding **one key
  per Runtime Agent allowed to use `<c>`**. Wrong/missing token → 401. A `RequestHeaderModifier`
  removes the header before forwarding upstream. Verification: **06 GAP-07/V-4, V-5** (spike
  SP-01); fallback: CEL `authorization` on `apiKey` metadata.
* **Placeholder header:** kagent replaces an *existing* placeholder header (research §4); agent
  HTTP calls must send `X-ADC-Gateway-Token: kagent-credential-injected`. The generated
  system-prompt section `connections` instructs this (FR-102). Missing header ⇒ 401 at the gateway
  (fail-closed). **06 GAP-07/V-3**.
* **Inference through a per-Model LLM route** (*revised 2026-12-10*, ADR-003/ADR-008, `06` §3.2):
  `ModelConfig.anthropic.baseUrl` points at `<runtime.egressGateway.llmBaseUrl>/m/<m>` (second
  listener `llm`, port 8081, default `http://adc-egress.adc-egress.svc.cluster.local:8081`); kagent
  authenticates with the per-Model gateway key (`x-api-key`); the route injects the provider key
  (which lives only in `adc-egress`, FR-053) and, if enabled, adaptive thinking + effort. kagent
  adds the model base URL to the agent's egress destinations itself, so no EgressPolicy entry is
  generated (**06 GAP-17/V-13**). Verification **06 V-16…V-18**.
* **Reasoning effort** (`00` §13.3, FR-054): Helm **`runtime.kagent.reasoning.enabled`**, default
  **false** until **06 GAP-01** (thinking blocks dropped by the kagent harness in tool loops) is
  verified by spike; when false the adapter omits the body injection and reports
  `SettingsApplied=False, ReasoningDisabledByPlatform` on every Model with `reasoning` set (Model
  `Degraded`, still usable). The feature is not dropped; only its activation is gated.
* **Prompt chain mapping:** one `dataSources` entry per *distinct* Prompt ConfigMap plus one for
  `adc-worker-<w>`, alias = ConfigMap name, appended after the default template's data sources;
  `systemPrompt` contains only `{{include "<configmap>/<key>"}}` lines. Inline text is **never**
  written into `systemPrompt` directly (template-injection safety). Limit: `dataSources`
  MaxItems=20 ⇒ max **18 − D** distinct Prompts per Worker, where D is the number of data sources
  of the Worker's default AgentTemplate (`05` DM-INV-21, `06` §5.3), exposed as
  `Capabilities.MaxDistinctPromptRefs(profile)` and validated by the API.
* **Harness** (`00` §13.1, ADR-008): `harnessRef` = `runtime.kagent.harnessProfiles[<profile>].harness`.
  Default profile `default` → Harness `adc-kagent` (multi-provider kagent harness). Claude/Codex
  profiles only via the **admin-only** per-Worker override, restricted to
  `runtime.kagent.harnessOverride.allowedProfiles` (DM-INV-27). The Claude family accepts only
  `baseUrl` among Anthropic options (`06` GAP-02) — dropped fields are reported in
  `unappliedSettings`; reasoning still applies because the base URL points at the LLM route.
  Harness change ⇒ delete + recreate the Agent (immutable `harnessRef`, `06` GAP-05).
* **Agent tools** (`00` §13.4, FR-103): the generated instructions assume `git` and `curl` in the
  harness image. Verified: `git` present, **`curl` absent** from stock images (`06` §5.2.1,
  GAP-27). Fallbacks in order: (a) preparation step before the golden image/snapshot (no kagent
  hook found → spike SP-21); (b) a `curl` layer on the harness image, set as
  `Harness.spec.workload.image` via Helm `runtime.kagent.harnesses.<name>.image` — no console
  object changes. The `connections` section phrases API calls tool-neutrally with `curl` as the
  example.
* **Responsibilities summary:** translate; never call A2A (the console does not invoke); never
  read git; never serve inbound traffic.
* **Owned data:** all objects labelled `managed-by=adc-runtime-adapter` in `adc-runtime`,
  `adc-egress` and `adc-system` (inbound HTTPRoutes and limits, `adc-inbound-routes`,
  webhook-secret ExternalSecrets); gateway-token and gateway-key values in secret/ESO (via C5).
* **Dependencies:** kagent CRDs `api.kagent.dev/v1alpha3`, agentgateway CRDs
  `agentgateway.dev/v1alpha1` + Gateway API v1, ESO CRDs; Helm-rendered static objects (egress
  Gateway with listeners `http`/`llm`, ingress Gateway `adc-ingress`, `AgentgatewayBackend
  adc-kagent-a2a`, Harness profiles, default AgentTemplates).
* **Deployment unit:** linked into `adc-controller`.
* **Failure modes:** runtime CRD missing / version mismatch at startup → controller not ready with
  `RuntimeCRDMissing`; kagent rejects Agent (`Accepted=False`) → Worker `Error` with kagent's
  message (sanitised); ExternalSecret not synced → Credential `Error`; default AgentTemplate named
  by a profile missing → Worker `Valid=False, UnknownHarnessProfile`; gateway token Secret
  conflict → regenerate; garbage collection label-driven with finalizer
  `console.adc.dev/runtime-cleanup` on the object ConfigMaps (cross-namespace ownerReferences are
  impossible, `06` §1.4).
* **Telemetry:** spans `adc.adapter.apply` (attrs `adc.runtime=kagent`, `adc.adapter.subreconciler`,
  `adc.runtime_agent`), `adc.adapter.delete`; metrics
  `adc_adapter_apply_total{subreconciler,outcome}`, `adc_adapter_objects{gvk}` (gauge),
  `adc_gateway_tokens_rotated_total`; log fields `subreconciler`, `gvk`, `object`, `runtime_agent`.

### 3.8 C8 Admission policy (+ optional validating webhook)

*Rewritten (2026-12-10, ADR-001, `05` §2.5):* admission guards **ConfigMaps** in `adc-objects`.
Kubernetes CEL cannot parse the YAML in `spec.yaml`, so schema validation is done by the API
(authoritative) and the controller; admission checks the **envelope and the writer**.

* **Responsibilities:**
  * **ValidatingAdmissionPolicy** `adc-console-objects` (shipped by C16, matching **every**
    ConfigMap in `adc-objects` via `namespaceSelector`): (1) writer identity — only the ArgoCD
    application controller SA, the `adc-controller` SA and the break-glass group
    (`admission.allowedWriters`, `admission.breakGlassGroup`); (2) `adc-controller` may change
    `metadata.finalizers` only; (3) envelope (`05` §2.0: `console.adc.dev/managed` label, kind and
    schema-version annotations, name = `<kind>.<name>`, exactly one data key `spec.yaml`, no
    `binaryData`); (4) kind immutability. CEL as in `05` §2.5 (VERIFY `06` V-20).
  * **Optional validating webhook** (served by `adc-controller`, Helm
    `storage.configmap.validatingWebhook.enabled`, default **false**, `failurePolicy: Fail`,
    `timeoutSeconds: 5`): runs the kind's JSON Schema + CEL rules and the Runtime Agent
    name-collision check (FR-072, DM-INV-05) on Worker create/update. All other cross-object rules
    (incl. Helm-default Webhook-ID uniqueness, DM-INV-16) are checked by the API on save and
    re-checked by C6 (`Valid=False`), not at admission (sync-wave ordering would cause spurious
    failures).
  * With the `crd` backend (later) the same guards become CRD OpenAPI + CEL plus a VAP on the CRs
    (`StorageBackend.RequiredClusterObjects()`, `05` §10.1).
* **Not enforced at admission:** role/flag authorization (the requester is ArgoCD; the human
  author is unknown — §7.2); referential existence (handled by C6 `ReferencesResolved` +
  finalizers).
* **Owned data:** none.
* **Deployment unit:** VAP + binding in the Helm chart; optional webhook endpoint in
  `adc-controller` (Service `adc-admission`, cert from cert-manager or a chart-generated
  self-signed CA, D-Q-11).
* **Failure modes:** VAP rejects a commit's ConfigMap → ArgoCD sync fails for that resource and
  retries (status `Syncing` → `Error` after ArgoCD's retry budget); UI shows ArgoCD's message. With
  the optional webhook enabled and down → same.
* **Telemetry:** API-server audit/metrics for the VAP (`apiserver_validating_admission_policy_*`);
  webhook metrics `adc_admission_requests_total{kind,operation,allowed,rule}`; log fields `kind`,
  `name`, `operation`, `user`, `rule`, `allowed`.

### 3.9 C9 Invocation Service — Withdrawn (2026-12-10)

Withdrawn: the console is purely for setup and does not invoke agents or keep invocation history
(`00` §13.6; `02` FR-080…FR-086, UC-9, UI-10 withdrawn). Callers use the endpoint URLs shown by
the console (C18, E37) and reach Runtime Agents through the Inbound Auth Proxy (C17) →
agentgateway → kagent. The former in-memory invocation ids, push-callback handling, concurrency
semaphores and async queue are removed; the per-Runtime-Agent concurrency limit
(`maxConcurrentInvocations`) is now an agentgateway limit on the inbound route (C7 `InboundSync`).

### 3.10 C10 RuntimeClient (A2A) — Withdrawn (2026-12-10)

Withdrawn: the console contains no runtime invocation client (ADR-002, ADR-006 rewritten). The
A2A methods callers use are documented next to the endpoint URLs (`06` §7). Identity forwarding to
kagent `trusted-proxy` mode is done by the Inbound Auth Proxy (C17, `06` §6.3).

### 3.11 C11 Webhook Receiver — Withdrawn (2026-12-10), replaced by C17

Withdrawn as a console component: webhook verification, Webhook-ID resolution, payload-to-message
construction, dedupe and failure rate limiting move to the **Inbound Auth Proxy** (C17, §3.17,
ADR-004). The console keeps the webhook *configuration* (Connection `inbound`, Worker
`connectionRefs[].inbound`, shared-secret Credential) and publishes it via C7 `InboundSync`.

### 3.12 C12 Connector Catalog

* **Responsibilities:** load Connector templates (data, NFR-060) embedded in the binary
  (`catalog/*.yaml`) plus optional extra templates from a ConfigMap named in
  `catalog.extraTemplatesConfigMap`; filter by `catalog.enabled`; validate templates at startup;
  instantiate a template variant with parameters into a **draft** Connection or GitRepository
  spec (not saved — saving goes through the normal create endpoint, FR-120); record
  `connector: {id, variant, version}` on instances (FR-121).
* **Template model (DTO, §4.2.10):** id, displayName, variants[], parameters[] (name, type,
  required, pattern), origins[] (templated), rules[] (templated path prefix, methods, credential
  slot), credentialSlots[] (name, injection method, allowed Credential types), inbound support
  (verification method default, signature header), producesKind (Connection | GitRepository),
  mvpTarget. IDs and fields follow `05` §3.7 (`<category>/<name>`, integer `version`).
* **MVP templates:** the 10 Connectors of spec §4.11 with the variants listed there; GitHub-based
  ones fully specified (`git-provider/github` variants `ro-api`, `ro-git`, `rw-branch`, `webhook`;
  `ci-cd/github-actions`; `issues/github-issues`; `container-registry/ghcr`), EKS read-only (rules exclude `/api/v1/secrets` and
  `/api/v1/namespaces/*/secrets`), AWS restricted read-only (**06 GAP-19**: SigV4 signing is not a
  static-header injection — agentgateway `backend.auth.aws` exists (research §2) but its use
  with per-Connection credentials is unverified).
* **Owned data:** templates (read-only, versioned with the console release).
* **Failure modes:** invalid template at startup → that template disabled + error log
  (console still starts); invalid parameters on instantiate → 422 with field errors.
* **Telemetry:** span `adc.catalog.instantiate`; metric
  `adc_catalog_instantiations_total{connector,variant,outcome}`.

### 3.13 C13 Prompt Renderer

* **Responsibilities:** render a prompt chain (FR-062…FR-067) deterministically:
  items in order, separator `"\n\n"`, then the system-generated section(s) (GitRepository clone
  instructions FR-112/FR-113 for `ro-git`/`rw-branch` only, `connections` usage section FR-102,
  §3.7) — each segment annotated with its
  source; compute character count and an estimated token count (`ceil(bytes/4)`, proposed);
  enforce limits (64 KiB per Prompt, 256 KiB rendered). Both C2 (preview) and C6 (deployment) use
  the same function; C7 maps the *segments* (not the concatenated text) to runtime objects so the
  runtime output equals the preview (golden tests).
* **Generated sections** use templates shipped with the console (`prompt/templates/*.tmpl`,
  Go `text/template` executed by the console, not by kagent), parameterised by GitRepository
  name, remote URL rewritten to the egress gateway address (`<baseUrl>/c/<gitrepo>/git/…`), default branch,
  access mode, and branch prefix from `runtime.kagent.gitBranchTemplate` (default
  `kagent/{{worker}}/{{model}}/`, Q-14) — a **convention** stated in the instructions, not
  enforced by the console or the gateway (`00` §13.9).
* **Owned data:** none. **Telemetry:** span `adc.prompt.render` (attrs segment count, bytes).

### 3.14 C14 Audit Logger

* **Responsibilities:** emit one structured JSON audit event per FR-160 action to stdout with
  `log.type=audit` (collector routes to Loki stream `{stream="audit"}`, Q-18); never values
  (FR-161); synchronous write; for **Credential reveal** the event is written *before* the value
  is returned (fail closed).
* **Schema:** §8.4.2. **Failure modes:** stdout write error → request fails with 500 for reveal,
  logged and counted (`adc_audit_write_failures_total`) for other actions.

### 3.15 C15 Telemetry wiring

* **Responsibilities:** one `telemetry.Setup(ctx, cfg)` used by all binaries: OTLP exporters
  (traces + metrics, gRPC to `telemetry.otlp.endpoint`), W3C `tracecontext` + `baggage`
  propagators, resource attributes (`service.name` = `adc-console` | `adc-controller` |
  `adc-inbound-proxy`, `service.version`, `deployment.environment`, extra from values),
  slog JSON handler adding `trace_id`/`span_id`, redaction hook (drops attributes whose key
  matches `(?i)(secret|token|password|authorization|api[-_]?key|cookie)`), parent-based sampler
  (default ratio 1.0 dev, 0.2 MVP, errors always kept by collector tail sampling — D-Q-13),
  content capture policy (FR-155: prompt/response text off in logs, on in spans truncated to 4 KiB).
* **Metrics endpoint:** Prometheus `/metrics` on :9090 in addition to OTLP push (scraped by the
  collector in dev; one mechanism chosen per environment to avoid double counting —
  `telemetry.metrics.mode: otlp|prometheus`, default `otlp`).

### 3.16 C16 Helm chart

* **Installs:** namespaces (optional) incl. `adc-status`; Deployments `adc-console`,
  `adc-controller` and — as sub-chart `adc-inbound-proxy` (proposed, Q-30) — `adc-inbound-proxy`;
  Services, ServiceAccounts + RBAC (least privilege per §7.5); the **ValidatingAdmissionPolicy**
  `adc-console-objects` + binding (`05` §2.5) and, only if
  `storage.configmap.validatingWebhook.enabled`, the ValidatingWebhookConfiguration; **no console
  CRDs** with the `configmap` backend (CRDs, RGDs or XRDs only for the later backends,
  `StorageBackend.RequiredClusterObjects()`); ArgoCD `Application` `adc-objects` + AppProject
  restricted to ConfigMaps in `adc-objects` (+ optional repository ExternalSecret); egress
  `Gateway` `adc-egress` in `adc-egress` with listeners `http` (8080) and `llm` (8081) (+ frontend
  tracing/access-log `AgentgatewayPolicy`); ingress `Gateway` `adc-ingress` and
  `AgentgatewayBackend adc-kagent-a2a` in `adc-system` (`06` §6.1); the public edge `Gateway`
  `adc-edge` with routes to `adc-console` and `adc-inbound` (§9.3/§9.4); kagent **Harness**
  profiles and **default AgentTemplates** in `adc-runtime` rendered from
  `runtime.kagent.harnesses` / `runtime.kagent.defaultTemplates` (`06` §3.6.1); ExternalSecrets for
  console secrets; NetworkPolicies (§7.2); optional `cloudflared` Deployment (dev);
  PodMonitors/ServiceMonitors (optional).
* **Validates** values via `values.schema.json` (incl.: internal and external agent base URLs share
  the same path, D-Q-25; every harness profile names an existing default template; the default
  profile is not in `harnessOverride.allowedProfiles`); the binaries re-validate at startup and
  report missing references by name (FR-144, UC-1 3a).

### 3.17 C17 Inbound Auth Proxy (new 2026-12-10; replaces C11)

*Basis:* `00` §13.6 ("calls into agents go through a proxy that handles auth, which then forwards
to agentgateway"), ADR-004, `06` §6, `02` FR-088, FR-095…FR-100, UC-10, Q-30, Q-31. **Who builds
and operates it is open (Q-30, `06` I-06-12); proposed: shipped by this project as a separate
deployable.** The console never sits on this path; it only produces the proxy's configuration.

* **Responsibilities:**
  * **Listeners** (one process, two ports, so the proxy knows which base URL a call used):
    `internal` (Service `adc-inbound`, port 8080 — target of `endpoints.agents.internalBaseUrl`)
    and `external` (port 8081 — reachable only from the edge Gateway `adc-edge` by NetworkPolicy;
    target of `endpoints.agents.externalBaseUrl` and `endpoints.webhookExternalURL`).
  * **Webhook deliveries** `POST <webhookPath>/<connection>/<webhookId>` (P1, `06` §6.4): look up
    the route in the routing table (unknown Connection/ID or Worker without Runtime Agents → 404,
    `00` §13.10); read the raw body (≤ `payload.maxBodyBytes`, else 413); verify with
    `WebhookVerifier` (§4.2.11) against Secret `adc-cred-<sharedSecret>` (`value`, `previous`
    during overlap) — 401 on failure; dedupe by `signature.deliveryIdHeader` in an LRU
    (`inboundProxy.webhooks.dedupeWindow`, 10 min; duplicate → 202 with the original task id);
    build the input message (`payload.preamble`, `includeHeaders` lines, body); send A2A
    `SendMessage` with `configuration.returnImmediately: true` to `<agentPathPrefix>/<a>` **through
    `adc-ingress`** with identity `webhook:<connection>`; respond `202 {taskId, traceId}`.
  * **Agent endpoint calls** `<agentPathPrefix>/<a>` (P2: A2A JSON-RPC `POST`, agent card
    `GET …/.well-known/agent-card.json`): authenticate the caller per listener (below); stream the
    request/response through to `adc-ingress` unchanged (no buffering, SSE pass-through for
    `SendStreamingMessage`; idle timeout `inboundProxy.streaming.idleTimeout`); preserve the
    external `Host` / `X-Forwarded-*` so agentgateway rewrites agent-card URLs to the public address
    (`06` GAP-30, V-19); unknown Runtime Agent → 404.
  * **Caller authentication (MVP, proposed per Q-31; `06` I-06-13):**

    | Listener | Webhook routes | Agent endpoint routes | Identity forwarded to kagent |
    |---|---|---|---|
    | `external` | shared-secret verification (decided, `00` §5) | **rejected** with 401 `externalAgentAuthNotConfigured` while `inboundProxy.external.agentCalls.enabled: false` (default) — no external caller auth method is decided (`00` §12: OIDC JWT / hard-coded identity are "not yet") | `webhook:<connection>` |
    | `internal` | not served (404) | accepted from namespaces allowed by NetworkPolicy (`inboundProxy.internal.allowedNamespaceSelector`); caller identity from header `inboundProxy.internal.callerHeader` (default `X-ADC-Caller`), else `internal:anonymous` | `internal:<caller>` |

    Later schemes (OIDC JWT validation on either listener, `00` §12) plug in here
    (`CallerAuthenticator`, §4.2.14) without console changes.
  * **Identity forwarding** (kagent `trusted-proxy`, `06` §6.3, GAP-18): strip every
    client-supplied identity header (`Authorization`, `X-User-Id`, the caller header after reading
    it, `Cookie`), then add a short-lived JWT (`sub` = forwarded identity, `exp` 5 min, signed with
    `inboundProxy.identity.signingKey`; kagent does not verify the signature, so NetworkPolicy
    restricts kagent's A2A port to `adc-ingress` and `adc-ingress` to the proxy). Header name and
    claims: VERIFY `06` V-9.
  * **Config reload (FR-100):** informers on ConfigMap `adc-inbound-routes` (generated by C7
    `InboundSync`, §4.2.14) and on Secrets in `adc-system` labelled
    `console.adc.dev/type=webhook-shared-secret` (materialised by ESO from C7's ExternalSecrets); a
    new table generation is applied atomically; `/readyz` and a response header report the loaded
    table hash so C7 can set `WebhookReady` (`06` §8).
  * **Rate limits:** failed webhook verifications per source IP (`failureRateLimitPerMinute`, 10,
    NFR-005, in-memory token bucket); per-route concurrency is enforced downstream by agentgateway
    (`<a>-inbound-limits`); global request limits at `adc-edge`.
* **Owned data:** none persistent; in-memory routing table, Secret cache, dedupe LRU, rate-limit
  buckets (lost on restart; documented).
* **Dependencies:** Kubernetes API (read-only: one ConfigMap + label-selected Secrets in
  `adc-system`), `adc-ingress` Gateway. **No** dependency on `adc-console`, `adc-controller`, git
  or the IdP at request time.
* **Deployment unit:** Deployment `adc-inbound-proxy` (2 replicas, PDB `minAvailable: 1`),
  ServiceAccount `adc-inbound-proxy`, Service `adc-inbound` (ports 8080 internal, 8081 external),
  health port 8082, metrics 9090.
* **Failure modes:** routing table not loaded → not ready (503 on all routes); unknown
  connection/ID or Worker without Runtime Agents → 404 (identical body, `00` §13.10); verification
  failure → 401 (logged, counted); body too large → 413; `adc-ingress` / kagent unavailable → 503
  with `Retry-After: 30`; streaming idle timeout → connection closed (the runtime task may
  continue; callers poll `GetTask`, `06` §7).
* **Telemetry:** server spans `adc.inbound.webhook` / `adc.inbound.agent_call` (attrs
  `adc.connection`, `adc.webhook.id`, `adc.runtime_agent`, `adc.worker`, `adc.inbound.listener`,
  `adc.inbound.outcome`, `enduser.pseudo_id` for internal callers), child
  `adc.webhook.verify`, client span to `adc-ingress` (`a2a.task.id` when known); metrics
  `adc_inbound_requests_total{listener,kind,runtime_agent,outcome}`,
  `adc_inbound_request_duration_seconds{listener,kind}` (NFR-044 for webhooks),
  `adc_inbound_stream_ttfb_seconds{runtime_agent}`, `adc_webhook_requests_total{connection,outcome}`
  (outcome ∈ accepted, unauthorized, not_found, too_large, rate_limited, unavailable, duplicate),
  `adc_webhook_verify_failures_total{connection,reason}`, `adc_inbound_routes_generation` (gauge);
  log fields `connection`, `webhook_id`, `delivery_id`, `source_ip_hash`, `runtime_agent`,
  `caller_hash`, `outcome`, `a2a_task_id`. These are the agent-call and webhook logs referred to
  by FR-160/Q-31 (not console audit events).

### 3.18 C18 Endpoint URL Resolver (new 2026-12-10)

* **Responsibilities (`00` §13.7, FR-087, FR-097, UC-18):** pure functions computing, from Helm
  values and console names only:
  * agent endpoint URLs `<endpoints.agents.internalBaseUrl>/<worker>-<model>` and
    `<endpoints.agents.externalBaseUrl>/<worker>-<model>` (e.g. base `https://api.example.com/agent`,
    Worker `review`, Model `haiku-low` → `https://api.example.com/agent/review-haiku-low`);
  * agent-card URLs (endpoint + `/.well-known/agent-card.json`, `06` §6.2);
  * webhook URLs `<endpoints.webhookExternalURL>/<connection>/<webhookId>` (FR-097, Q-11);
  * `agentPathPrefix` (path of the base URLs; internal and external must be equal, D-Q-25) used by
    C7 for the inbound HTTPRoute matches.
* **Required vs optional (FR-141, aligned 2026-12-10):** `endpoints.agents.internalBaseUrl` is
  **required** — Helm schema validation (`values.schema.json`, `required`) fails the install/upgrade
  without it, and the constructor rejects an empty value. `endpoints.agents.externalBaseUrl` is
  **optional**: empty = external agent access disabled; then no external endpoint/card URLs are
  produced (UC-18 1b) and `endpoints.webhookExternalURL` must be set explicitly if any Connection
  uses inbound webhooks (Helm validation fails otherwise). No I/O, no runtime knowledge.
* **Used by:** C2 (E2, E37, Worker/Connection representations) and C6 (status
  `runtimeAgents[].endpoints`, `webhookEndpoints`; filled once the inbound route is accepted,
  `05` §3.6). Interface §4.2.15.

## 4. Interfaces

### 4.1 Common Go types and typed errors

All internal interfaces live in `pkg/...` and use these shared types. Console object *specs* are
the logical Go types of `05-data-model.md` §3 (package `pkg/apis/console/v1alpha1`; the same types
serve every storage backend); this document refers to them as `v1alpha1.Worker`,
`v1alpha1.Model`, etc. and only relies on: the console name, `spec.permissions`, the contained
references (associations) and the status types. Storage-level objects (`05` §10.1 `Object`) are
wrapped into `core.Object` by the ObjectStore.

```go
package core

// Kind is one of the six console kinds.
type Kind string

const (
    KindWorker        Kind = "Worker"
    KindModel         Kind = "Model"
    KindConnection    Kind = "Connection"
    KindGitRepository Kind = "GitRepository"
    KindPrompt        Kind = "Prompt"
    KindCredential    Kind = "Credential"
)

type ObjectRef struct {
    Kind Kind
    Name string
}

// Flags are the three permission flags (FR-010), mirrored from spec.permissions (05 §2.2).
type Flags struct {
    AdminEdit    bool `json:"adminEdit"`
    AdminConnect bool `json:"adminConnect"`
    AdminRelate  bool `json:"adminRelate"`
}

// Object is the kind-agnostic view used by store, policy and API layers.
type Object interface {
    Ref() ObjectRef
    Flags() Flags
    // Associations returns the contained references stored on this object (it is always
    // the containing object, 00 §13.5, 05 §1.3 AS-1…AS-9), in a canonical order.
    // Chain items keep their order.
    Associations() []Association
    // HarnessProfile returns Worker spec.runtime.harnessProfile ("" for other kinds).
    HarnessProfile() string
    DeepCopyObject() Object
}

// Association is a "contains" relation stored on the containing object (glossary: Association,
// Contains relation). Source = containing object; Target = contained object.
type Association struct {
    Source ObjectRef
    Target ObjectRef // zero Target for inline chain text (AS-2, not a relation to an object)
    // Role distinguishes multiple associations between the same pair, e.g.
    // "promptChain[3]", "model", "connection", "gitRepository", "credential.inference",
    // "credential.rule/<origin>/<rule-name>", "credential.webhook", "credential.git".
    Role string
    // AS is the 05 §1.3 relation id (AS-1 … AS-9).
    AS string
    // Attrs are association attributes whose change counts as relate-edit (FR-020),
    // e.g. outbound/inbound use and inbound target Model, binding injection.
    Attrs map[string]string
}

// Version is the optimistic-concurrency token of a stored object:
// the git blob SHA-1 of its manifest file at the snapshot commit.
type Version string

// CommitSHA identifies a GitOps repo commit.
type CommitSHA string

// Principal is the authenticated console caller (UI or API client). Agent callers and
// webhook senders are never console principals (they are authenticated by C17).
type Principal struct {
    Subject     string // IdP subject
    Issuer      string
    DisplayName string // for UI only; never used for authorization
    Role        Role   // RoleAdmin | RoleUser
    SessionID   string // empty for bearer-token clients
}

type Role string

const (
    RoleUser  Role = "user"
    RoleAdmin Role = "admin"
)
```

Typed errors (package `pkg/core/errs`). Every interface method returns either `nil` or an error
for which `errors.As` matches exactly one of these types; the API layer maps them to RFC 7807
problems (§4.3.3).

| Error type | Fields | Meaning | HTTP |
|---|---|---|---|
| `*NotFoundError` | `Ref` | Object / connector does not exist | 404 |
| `*AlreadyExistsError` | `Ref` | Create of an existing name | 409 `alreadyExists` |
| `*ConflictError` | `Ref, Expected, Actual Version` | Optimistic concurrency failure: stale `If-Match` version (FR-034) or internal retries exhausted | 409 `conflict` (body carries `currentVersion`) |
| `*NotReadyError` | — | **Withdrawn (2026-12-10)** (was: Runtime Agent not Ready for invocation) | — |
| `*ValidationError` | `Fields []FieldError` (`path`, `code`, `message`) | Input invalid (JSON Schema, FR-030, FR-035, FR-072, FR-093, DM-INV-xx, …) | 422 |
| `*ForbiddenError` | `Reasons []DenialReason` | PolicyEngine denial (FR-023, DM-INV-27) | 403 |
| `*ReferencedError` | `Ref, Referrers []ObjectRef` | Delete blocked: object is contained by others (FR-031, DM-INV-22) | 409 `referenced` |
| `*ExternallyManagedError` | — | **Withdrawn (2026-12-10)** (existing entries are now writable, `00` §13.8); replaced by `*ValueReadOnlyError` | — |
| `*ValueReadOnlyError` | `Ref, Reason` (`versionPinned`) | Value write on a Credential whose `remoteRef.version` is pinned (DM-INV-32) | 409 `valueReadOnly` |
| `*OverwriteRequiredError` | `Ref` | Create (E4) of a Credential with `source: existing` that carries a value without `overwriteExisting: true` (D-Q-24, UI-20; new 2026-12-10, `07` I-33) | 409 `existingEntryOverwriteRequired` |
| `*UnavailableError` | `Dependency` (`git`, `kubernetes`, `secretStore`, `idp`, `argocd`; `runtime` only inside C6/C7), `RetryAfter` | Dependency down | 503 |
| `*TimeoutError` | `Op` | Deadline exceeded | 504 |
| `*SecretLeakError` | `Files []string` | Outgoing commit contained a known secret value (FR-132) | 500 `secretLeakBlocked` (alerted) |
| `*UnsupportedError` | `Feature` | Runtime lacks a capability (adapter capabilities) | 422 `unsupportedByRuntime` |
| `*RuntimeRejectedError` | `Code, Message (sanitised)` | Runtime refused an applied object (C7 → C6 only; surfaced as status, never as an API error since 2026-12-10) | — |
| `*UnauthenticatedError` | `Cause` | No/invalid/expired session or token | 401 `unauthenticated` |
| `*TooManyError` | `RetryAfter` | API rate limit reached (§4.3.1) | 429 `tooManyRequests` |
| `*PreconditionRequiredError` | — | Unsafe method on an existing object without `If-Match` | 428 `preconditionRequired` |
| `*CSRFError` | — | Missing/invalid `X-CSRF-Token` on an unsafe browser request (NFR-008) | 403 `csrf` |
| `*AuditWriteError` | `Cause` | Audit event could not be written (C14) | 500 `internal` (reveal fails closed) |

Violated method preconditions that are caller input (e.g. GitOpsWriter paths outside
`gitops.path`) return `*ValidationError`.

Context and deadlines: every method takes `ctx context.Context` and honours cancellation. The
"Timeout" column in the method tables is the deadline the **caller** applies if `ctx` has none
shorter; implementations return `*TimeoutError` on expiry.

### 4.2 Internal interfaces

#### 4.2.1 Authenticator (C3)

```go
package auth

type Authenticator interface {
    // BeginLogin returns the IdP authorization URL and a login-state cookie (PKCE verifier, nonce, return path).
    BeginLogin(ctx context.Context, returnTo string) (redirectURL string, state *http.Cookie, err error)
    // CompleteLogin exchanges the code, validates the ID token and issues a session cookie.
    CompleteLogin(ctx context.Context, r *http.Request) (core.Principal, *http.Cookie, error)
    // Authenticate resolves the Principal from a session cookie or a bearer token.
    Authenticate(ctx context.Context, r *http.Request) (core.Principal, error)
    // Logout invalidates the cookie client-side and returns the IdP end-session URL if any.
    Logout(ctx context.Context, r *http.Request) (endSessionURL string, clear *http.Cookie, err error)
}
```

| Method | Preconditions | Postconditions | Errors | Idempotency | Concurrency | Timeout |
|---|---|---|---|---|---|---|
| BeginLogin | `returnTo` is a relative path under the external path (open-redirect check) | state cookie (`__Host-adc-login`, 10 min) | `ValidationError` (bad returnTo), `UnavailableError{idp}` (discovery) | yes (new state each call) | stateless | 5 s |
| CompleteLogin | state cookie present; `state` and `nonce` match | session cookie (`__Host-adc-session`, TTL `auth.session.ttl`, default 8 h); `Principal.Role` resolved from groups claim (FR-002); audit `login` | `*UnauthenticatedError{Cause: loginFailed}` → 401 (mismatch, expired, invalid token), `UnavailableError{idp}` | no (code single-use) | stateless | 10 s |
| Authenticate | — | valid Principal; sliding renewal if < 25 % TTL left (Set-Cookie) | `*UnauthenticatedError` → 401 (missing/expired/invalid); CSRF failure on unsafe method → `*CSRFError` → 403 `csrf` | yes | stateless; key rotation: verify with all configured keys | 50 ms (JWKS cached) |
| Logout | — | cookie cleared | none | yes | — | 1 s |

`*UnauthenticatedError` and `*CSRFError` are used only by this interface.

#### 4.2.2 PolicyEngine / Authorizer (C3)

Single source of truth for FR-010…FR-023, DM-INV-07…13, DM-INV-23, DM-INV-27 and the `02` §5
matrix. Pure functions: no I/O; all inputs (including flags of contained objects) are passed in by
the caller from one snapshot. *Rewritten (2026-12-10, `00` §13.5):* associations are **contains**
relations — the **containing** object's adminRelate governs every change to its contained lists;
the contained object's adminConnect governs *adding* it; the contained object's adminRelate plays
no role (the earlier "either endpoint" and "relative order of protected items" rules are
withdrawn).

```go
package authz

type Action string

const (
    ActionCreate         Action = "create"
    ActionUpdate         Action = "update"
    ActionDelete         Action = "delete"
    ActionChangeFlags    Action = "changeFlags"
    ActionRevealValue    Action = "revealValue"
    ActionWriteValue     Action = "writeValue"     // set / generate / rotate (managed and existing)
    ActionRefreshValue   Action = "refreshValue"   // force ESO refresh of a Credential
    ActionInvoke         Action = "invoke"         // Withdrawn (2026-12-10): the console does not invoke agents
    ActionInstantiate    Action = "instantiateConnector"
)

type ReasonCode string

const (
    ReasonAdminEdit                ReasonCode = "adminEdit"
    ReasonAdminConnect             ReasonCode = "adminConnect"
    ReasonAdminRelate              ReasonCode = "adminRelate"
    ReasonAdminOnlyKind            ReasonCode = "adminOnlyKind"
    ReasonFlagsAdminOnly           ReasonCode = "flagsAdminOnly"
    ReasonCredentialValue          ReasonCode = "credentialValue"
    ReasonHarnessOverrideAdminOnly ReasonCode = "harnessOverrideAdminOnly" // 05 DM-INV-27 (new 2026-12-10)
)

type DenialReason struct {
    Code        ReasonCode
    Resource    core.ObjectRef      // resource carrying the flag (for adminRelate: the containing object)
    Association *core.Association   // set for adminConnect / adminRelate
}

type Decision struct {
    Allowed bool
    Reasons []DenialReason // all violations, not only the first (UI shows all)
}

// TargetFlags resolves flags of contained objects from the same snapshot.
type TargetFlags func(core.ObjectRef) (core.Flags, bool)

// HarnessDefaults is the Helm default harness profile (workers.defaults.harnessProfile).
type HarnessDefaults struct{ DefaultProfile string }

type PolicyEngine interface {
    // AuthorizeChange decides create (before == nil), update, delete (after == nil).
    // Applies FR-010..FR-021 and DM-INV-27 in one evaluation.
    AuthorizeChange(p core.Principal, before, after core.Object, flags TargetFlags, h HarnessDefaults) Decision
    // AuthorizeAction decides non-structural actions on an existing object
    // (revealValue, writeValue, refreshValue, instantiateConnector).
    AuthorizeAction(p core.Principal, a Action, obj core.Object) Decision
    // AllowedActions returns the UI affordances for obj, whether its contained lists may be
    // changed by p, and per-candidate-target attachability.
    AllowedActions(p core.Principal, obj core.Object, flags TargetFlags) AllowedActions
}

type AllowedActions struct {
    Update, Delete, ChangeFlags, RevealValue, WriteValue bool
    ChangeContainedLists bool              // false if obj.AdminRelate (container) and p is user (UI-6)
    SetHarnessOverride   bool              // Worker only; admin only
    // Invoke — Withdrawn (2026-12-10)
    ProtectedAssociations []core.Association // contained entries p may not change (all, when ChangeContainedLists=false)
}
```

**Decision algorithm `AuthorizeChange`** (admin short-circuits to Allowed — FR-003; all checks
below are for `RoleUser`; every failed check appends a reason):

1. **Create:** if kind ∈ {Model, Connection, GitRepository, Credential} → `adminOnlyKind`
   (FR-012, DM-INV-07). If `after.Flags() != KindDefaults(kind)` → `flagsAdminOnly` (FR-010,
   FR-011, DM-INV-10). Worker: if `after.HarnessProfile() != h.DefaultProfile` →
   `harnessOverrideAdminOnly` (DM-INV-27).
2. **Update/delete of the object itself:** if `before.Flags().AdminEdit` → `adminEdit` (FR-014,
   DM-INV-08). Update: if `after.Flags() != before.Flags()` → `flagsAdminOnly`. Worker update: if
   `after.HarnessProfile() != before.HarnessProfile()` → `harnessOverrideAdminOnly` (a user may
   save a Worker whose profile an admin set, but not change it).
3. **Contained-list diff** on the object as container: `D = diff(before.Associations(),
   after.Associations())` (delete: all of before are removed) producing `added`, `removed`,
   `changed` (same Source+Role key, different Target or Attrs) and `reordered`. For the Prompt
   chain the diff is taken over the **whole chain composition** — the ordered sequence of all
   items, `promptRef` (AS-1) **and** inline-text (AS-2) items, each inline item identified by its
   position/item id and not by its text. Adding, removing or moving any item (inline or
   `promptRef`) is a change in `D`. Editing the **text of an existing inline item in place**
   (same position, same item kind) is not in `D`: it is a change of the Worker's own content,
   governed by step 2 (Worker adminEdit) only (*revised 2026-12-10*, `02` FR-017/FR-018, `05`
   DM-INV-12, DM-Q-14 closed; the earlier "`promptRef` subsequence only" rule is withdrawn).
4. **adminRelate of the container** (FR-017, FR-018, FR-020, DM-INV-12): if `D` is non-empty and
   `before.Flags().AdminRelate` (the **containing** object; for create there is no before, so no
   check) → one `adminRelate` reason per changed entry, `Resource` = the container. The flags of the
   contained objects are not consulted here.
5. **adminConnect of the contained object on add** (FR-015, DM-INV-11): for each `added`
   association (including a changed Target, which is an add of the new target), if
   `flags(Target).AdminConnect` → `adminConnect` with `Resource` = the contained object. Re-saving
   an existing association is not an add.
6. **Delete of a containing object** with `before.Flags().AdminRelate` that contains at least one
   object → `adminRelate` (FR-021, DM-INV-23; proposed, Q-28). Deleting a *contained* object is
   not a policy decision: it is blocked by `*ReferencedError` while contained (FR-031).

adminRelate on objects that contain nothing (Prompt, Credential) has no effect (FR-018, proposed
Q-28 / `05` DM-Q-12). FR-019's composite rule is the conjunction of steps 2, 4 and 5.

`AuthorizeAction`: `revealValue` on a Credential with `AdminEdit` → `credentialValue` (FR-016);
`writeValue`/`refreshValue` with `AdminEdit` → `adminEdit` (FR-042); `instantiateConnector` →
`adminOnlyKind` for users. `invoke`: **Withdrawn (2026-12-10)** — any call returns
`Allowed=false` with no reason and is never issued by C2.

| Method | Preconditions | Postconditions | Errors | Idempotency / concurrency | Timeout |
|---|---|---|---|---|---|
| AuthorizeChange | `before`/`after` from the **same snapshot** as `flags`; at least one non-nil; same Ref if both | Deterministic `Decision`; reasons sorted by (code, resource). A violated precondition (both nil, mismatched refs) yields `Allowed=false` (fail-safe deny), never a panic | none (pure); unresolvable contained-object flags are treated as all-set (fail-safe) | pure, goroutine-safe | O(n associations), < 1 ms |
| AuthorizeAction | `obj` non-nil | `Decision` | none | pure | < 1 ms |
| AllowedActions | as above | consistent with the two methods above (property-tested) | none | pure | < 1 ms |

Test obligation (NFR-007): a generated table test with one case per `02` §5 row × role × flag
state (incl. the 2026-12-10 rows: container adminRelate, delete with adminRelate, harness
override), plus property tests "admin always allowed", "user decision monotone in flags", and
"contained object's adminRelate never changes a decision".

#### 4.2.3 ObjectStore (C4 facade)

```go
package objectstore

type Snapshot interface {
    Commit() core.CommitSHA
    FetchedAt() time.Time
    Get(ref core.ObjectRef) (core.Object, core.Version, bool)
    List(kind core.Kind) []Entry                 // sorted by name
    Referrers(target core.ObjectRef) []core.ObjectRef
    RuntimeAgentOwner(runtimeAgentName string) (worker, model string, ok bool)
    Flags(ref core.ObjectRef) (core.Flags, bool) // implements authz.TargetFlags
}

type Entry struct {
    Object  core.Object
    Version core.Version
    Meta    GitMeta // created/updated by + at, last commit SHA touching the file (FR-033)
}

type ObjectStore interface {
    // Snapshot returns the current snapshot; if minCommit != "" it waits (≤ 2 s) until the
    // local snapshot contains minCommit, fetching if necessary (read-your-writes, §6.1).
    Snapshot(ctx context.Context, minCommit core.CommitSHA) (Snapshot, error)
    // Mutate runs fn against the latest tree inside a commit transaction and pushes one commit.
    Mutate(ctx context.Context, m Mutation) (CommitResult, error)
    // Status returns the lifecycle state of objects (FR-134) by combining git, ArgoCD and the status ConfigMap (`adc-status`).
    Status(ctx context.Context, refs ...core.ObjectRef) (map[core.ObjectRef]LifecycleStatus, error)
    // Watch streams lifecycle/status changes (used by /api/v1/watch).
    Watch(ctx context.Context, kinds []core.Kind) (<-chan StatusEvent, error)
}

// Mutation: Precheck is re-run against every tree the transaction attempts to commit onto.
type Mutation struct {
    Actor    core.Principal
    Verb     string                 // "create" | "update" | "delete" | "set-flags" | "write-value" (E13/E14) | "rotate" (E15); 05 §8.3
    Primary  core.ObjectRef
    IfMatch  map[core.ObjectRef]core.Version // "" = must not exist; absent key = no check
    // Build computes the change set from the latest snapshot; it must call validation and
    // PolicyEngine and return *ValidationError / *ForbiddenError / *ReferencedError to abort.
    Build    func(s Snapshot) (ChangeSet, error)
    Summary  string                 // human summary for the commit body (e.g. flag changes)
}

type ChangeSet struct {
    Upserts []core.Object
    Deletes []core.ObjectRef
}

type CommitResult struct {
    Commit   core.CommitSHA
    Versions map[core.ObjectRef]core.Version // new versions (deleted refs absent)
    Retries  int
}

type LifecycleState string // Committed | Syncing | Synced | Ready | Degraded | Error | Deleting | Unknown

type LifecycleStatus struct {
    State          LifecycleState
    Reason, Message string
    GitCommit      core.CommitSHA // last commit touching the object
    SyncedRevision core.CommitSHA // ArgoCD Application sync revision
    ObservedAt     time.Time
    RuntimeAgents  []RuntimeAgentStatus // Worker only (FR-075)
    Conditions     []metav1.Condition    // copied from the status ConfigMap (status.yaml)
}
```

| Method | Preconditions | Postconditions | Errors | Idempotency | Consistency / concurrency | Timeout |
|---|---|---|---|---|---|---|
| Snapshot | store started (initial clone done) | returned snapshot is immutable; `Commit()` ⊇ `minCommit` if given | `UnavailableError{git}` only if `minCommit` unknown and fetch fails; `TimeoutError` if `minCommit` not reached in 2 s | yes | snapshot isolation: all reads in one request use one snapshot | 2 s |
| Mutate | `Actor` authenticated; `Build` deterministic and side-effect-free | exactly one commit pushed to `gitops.branch` (FR-131); local snapshot advanced to it before return; message per §4.2.4 | from `Build` (`Validation`, `Forbidden`, `Referenced`, `AlreadyExists`); `ConflictError` if any `IfMatch` mismatches on the latest tree; `SecretLeakError`; `UnavailableError{git}`; `ConflictError{retriesExhausted}` after 3 non-ff retries | **not** idempotent by itself; API makes creates idempotent via `Idempotency-Key` (§4.3.2) | serialisable w.r.t. other console writers: per-process mutex + git non-fast-forward rejection; `Build` re-run on every retry | 15 s total |
| Status | — | state computed by §6.1 algorithm | `UnavailableError{kubernetes}` → state `Unknown` per object instead of error when the cache is stale > 60 s | yes | eventually consistent (informer cache) | 1 s |
| Watch | — | events in order per object; initial `SYNC` marker after current state | `UnavailableError` | — | at-least-once; client dedupes by (ref, resourceVersion) | stream |

#### 4.2.4 GitOpsWriter (C4 internal)

```go
package gitops

type GitOpsWriter interface {
    // Head fetches the remote branch and returns its commit.
    Head(ctx context.Context) (core.CommitSHA, error)
    // Commit writes files atomically on top of parent and pushes.
    Commit(ctx context.Context, c Commit) (core.CommitSHA, error)
    // ReadTree returns all console manifests at a commit.
    ReadTree(ctx context.Context, at core.CommitSHA) (map[string][]byte, error)
}

type Commit struct {
    Parent   core.CommitSHA
    Writes   map[string][]byte // path -> manifest from StorageBackend.Codec() (ConfigMap envelope for the configmap backend)
    Deletes  []string
    Message  CommitMessage
    // KnownSecrets are values the console wrote/generated in this request (for FR-132 scan),
    // held only in memory for the duration of the call.
    KnownSecrets [][]byte
}

type CommitMessage struct {
    Verb, Kind, Name, ActorSubject, Summary, TraceID string
}
```

Commit message format (FR-131): **as specified in `05-data-model.md` §8.3** (subject
`<verb> <kind>/<name> by <idp-subject>`, trailers `Console-Actor`, `Console-Role`,
`Console-Change-Id`, `Console-Action`, `Console-Trace-Id`). `CommitMessage` therefore also
carries `Role`, `ChangeID` (UUIDv7, identical to the `console.adc.dev/change-id` annotation
written into every manifest of the mutation) and `Action`. Author/committer = the console bot
identity (`gitops.commitAuthor`), never the user's e-mail (privacy).

| Method | Preconditions | Postconditions | Errors | Idempotency | Concurrency | Timeout |
|---|---|---|---|---|---|---|
| Head | credentials valid | local ref updated | `UnavailableError{git}` | yes | — | 10 s |
| Commit | `Parent` = current local head; paths under `console/` (else `ValidationError`); content produced by `ObjectCodec.Encode`, canonical per `05` §8.1 (keys in Go struct order, 2-space indent, no status, no managedFields) | remote branch head = new commit whose parent is `Parent`; returns its SHA | `ConflictError` (non-fast-forward: remote moved), `SecretLeakError` (any `KnownSecrets` value in raw, base64, base64url, hex or URL-encoded form found in any written file), `UnavailableError{git}` | **no** (a retry after an ambiguous push failure first fetches and checks whether a commit with identical tree + `Console-Trace-Id` already exists → treated as success) | caller (ObjectStore) holds the process mutex | 10 s |
| ReadTree | commit exists locally | — | `NotFoundError` | yes | — | 5 s |

#### 4.2.5 StorageBackend, ObjectCodec, StatusStore and ArgoStatusReader (C4/C6; replaces ClusterReader)

*Rewritten (2026-12-10, ADR-001, `00` §13.11):* the former `ClusterReader` over console CRDs is
replaced by the storage interfaces of `05` §10.1, which this document **adopts verbatim** as the
contract between the console core and persistence (`Object`, `ObjectCodec`, `StatusStore`,
`BackendCapabilities`, `StorageBackend`; see `05` §10.1 for the Go definitions). Wiring and
pre/postconditions are fixed here; the ArgoCD part, which is not storage-specific, is a separate
interface.

| Interface (`05` §10.1) | Used by | Role in this design |
|---|---|---|
| `StorageBackend` | C4 (reads, lifecycle), C6 (reconcile input), C8 (guards) | Selected once per process from Helm `storage.backend` (`configmap` in the MVP; `crd`, `kro`, `crossplane` later). `Get/List/Watch` are informer-backed reads of the live objects in `adc-objects`. |
| `ObjectCodec` (`Codec()`) | C4 GitOpsWriter, C2 validation, C6 | `Path` = `<gitops.path>/<kind-plural>/<name>.yaml` (all backends); `Encode` = canonical manifest (configmap: `05` §2.0 envelope, `spec.yaml` only, never status); `Decode`/`DecodeLive` apply schema defaults and return envelope/schema errors; `Schema` = JSON Schema + CEL per (kind, schema version) used by the API's `validate` step. |
| `StatusStore` (`Status()`) | C6 writes, C4 reads | configmap: one status ConfigMap per object in `adc-status` (`05` §2.4); `PutStatus` is optimistic by object UID (annotation `console.adc.dev/object-uid`). |
| `BackendCapabilities` | C6, C7, C16 | `ServerSideSchemaValidation` (configmap: only with the optional webhook), `NativeStatus` (configmap: false), `PerKindRBAC` (configmap: false), `ComposesRuntimeObjects` (configmap: false; kro/crossplane: true → C7 skips † sub-reconcilers). |

Additional console-side contract (pre/postconditions of the `05` methods as used here):

| Method | Preconditions | Postconditions | Errors | Idempotency | Consistency | Timeout |
|---|---|---|---|---|---|---|
| `Codec().Encode(obj)` | `obj` passed the kind's JSON Schema; `change-id` annotation set by C2 | byte-identical output for equal input (canonical serialisation `05` §8.1); no status, no `uid`/`resourceVersion`/`managedFields`/`finalizers` | `*ValidationError` (envelope cannot be built) | yes (pure) | — | — |
| `Codec().Decode(bytes)` / `DecodeLive(u)` | — | logical object with schema defaults applied (FR-011 flags defaults) | `*ValidationError{code: EnvelopeInvalid | UnsupportedSchemaVersion | InvalidSpec}` | yes (pure) | — | — |
| `Get/List` | informers synced (`HasSynced`) | live object incl. `metadata.uid`, `deletionTimestamp`, finalizers, `change-id`, and `observedSpecHash` input (`sha256(spec.yaml)`) | `*UnavailableError{kubernetes}` if the cache is stale > 60 s | yes | eventual (informer) | in-memory |
| `Watch(h)` | — | events per object in order | `*UnavailableError` | — | at-least-once | stream |
| `Status().PutStatus(obj, st)` | caller is the C6 leader; `st.ObservedSpecHash` = hash of the processed `spec.yaml` | status ConfigMap `adc-status/<kind>.<name>` created/updated with `object-uid` = `obj` UID; a mismatching existing UID is replaced | `*ConflictError` (retry), `*UnavailableError` (status namespace unavailable or RBAC denied: C6 continues the runtime apply, counts `adc_status_writes_total{outcome="error"}`, logs a warning and retries with backoff; see §6.4) | yes (SSA, field manager `adc-controller`) | last writer = leader | 5 s |
| `Status().GetStatus` | — | decoded `<Kind>Status`; **absent** status (no status ConfigMap, or its `object-uid` ≠ the live object's UID) is returned as `(nil, nil)` — not an error; the lifecycle algorithm treats it as "controller not done" (§6.1 step 5 → `Syncing`) (`07` I-36) | `*UnavailableError` (informer unsynced/stale; lifecycle → `Unknown`, §6.1 step 7) | yes | informer | in-memory |
| `Status().DeleteStatus` | object ConfigMap gone (finalizers removed) | status ConfigMap absent | `*UnavailableError` | yes | — | 5 s |

```go
package argo

// ArgoStatusReader reads the ArgoCD Application that syncs gitops.path into adc-objects.
type ArgoStatusReader interface {
    ArgoApplication() (ArgoAppState, bool)
    // RequestRefresh asks ArgoCD to refresh the Application now (FR-133), best effort.
    RequestRefresh(ctx context.Context) error
    HasSynced() bool
}

type ArgoAppState struct {
    SyncRevision     core.CommitSHA   // status.sync.revision
    SyncStatus       string           // Synced | OutOfSync | Unknown
    Health           string           // Healthy | Progressing | Degraded | Missing | Unknown
    OperationPhase   string           // Running | Succeeded | Failed | Error | ""
    OperationMessage string
    Resources        map[core.ObjectRef]string // per-resource Synced/OutOfSync (ConfigMap <kind>.<name> → console ref)
    ReconciledAt     time.Time
}

// ObservedObject is what C4 combines for the lifecycle algorithm (§6.1).
type ObservedObject struct {
    Exists            bool       // object ConfigMap present in adc-objects
    UID               string
    ChangeID          string     // annotation console.adc.dev/change-id of the live object
    SpecHash          string     // sha256 of live data["spec.yaml"]
    ObservedChangeID  string     // status.observedChangeId (status ConfigMap)
    ObservedSpecHash  string     // status.observedSpecHash
    StatusUID         string     // annotation console.adc.dev/object-uid of the status ConfigMap
    DeletionTimestamp *time.Time
    Finalizers        []string
    Conditions        []metav1.Condition
    RuntimeAgents     []objectstore.RuntimeAgentStatus
}
```

ArgoCD field names are standard ArgoCD `Application` status fields (**ASM-02**). `RequestRefresh`
sets annotation `argocd.argoproj.io/refresh: normal` on the Application (**ASM-03**); errors are
logged and returned but callers ignore them.

| Method | Preconditions | Postconditions | Errors | Idempotency | Consistency | Timeout |
|---|---|---|---|---|---|---|
| ArgoApplication | `HasSynced()` | — | none | yes | informer cache | in-memory |
| RequestRefresh | RBAC `patch applications` on the one Application | annotation set | `*UnavailableError{argocd|kubernetes}` | yes | — | 3 s |

#### 4.2.6 CredentialStore (C5) — formerly SecretWriter

*Rewritten (2026-12-10, `00` §13.8, ADR-005, `05` §3.1, `06` §3.1.1):* reads and writes values
of `managed` and `existing` entries via ESO. **Mechanics to be revisited** (Q-29, `06` GAP-29,
V-1, V-23); the interface is designed so that a later change of mechanism (e.g. direct provider
access instead of PushSecret/ExternalSecret) does not change callers.

```go
package credentials

type SourceType string // "managed" | "existing" (05 CredentialSource.type)

// CredentialRef carries what the store needs from the Credential object (05 §3.1); the
// caller resolves it from the snapshot so the store never reads git.
type CredentialRef struct {
    Name       string
    Type       string            // api-key | bearer-token | basic-auth | webhook-shared-secret | generic
    Source     SourceType
    StoreRef   SecretStoreRef    // remoteRef.storeRef (default secrets.storeRef)
    RemoteKey  string            // remoteRef.key
    Properties map[string]string // console property -> provider property (remoteRef.properties)
    Version    string            // remoteRef.version; non-empty = pinned = read-only
    Generation *GenerationPolicy // managed webhook secrets only
}

// Value is a console-shaped value: keys "value", or "username"/"password". Never logged.
type Value map[string][]byte

type ValueMeta struct {
    Credential    string
    Source        SourceType
    ValueVersion  int64      // mirrors spec.valueVersion of the last write by the console
    UpdatedAt     *time.Time // nil for an existing entry never written by the console
    UpdatedBy     string     // IdP subject
    HasPrevious   bool       // webhook overlap window active
    PreviousUntil *time.Time
    StoreSynced   bool       // PushSecret Ready (or true for the Kubernetes-backed store)
    ReadOnly      bool       // remoteRef.version pinned
}

type CredentialStore interface {
    // Put writes a caller-supplied value to the entry (create with value, update, rotate).
    // expectedVersion 0 = no previous console write expected.
    Put(ctx context.Context, c CredentialRef, v Value, expectedVersion int64, actor string) (ValueMeta, error)
    // Generate creates a random value (managed webhook shared secret, FR-043). keepPrevious > 0
    // keeps the old value valid for that duration (Q-13).
    Generate(ctx context.Context, c CredentialRef, expectedVersion int64, keepPrevious time.Duration, actor string) (Value, ValueMeta, error)
    // Reveal reads the current value through a short-lived ExternalSecret (caller must have
    // authorised revealValue and written the audit event first).
    Reveal(ctx context.Context, c CredentialRef) (Value, ValueMeta, error)
    // Meta returns metadata only (never the value).
    Meta(ctx context.Context, c CredentialRef) (ValueMeta, error)
    // Delete removes console-side objects; for managed entries also the provider entry
    // (FR-045). Never deletes an existing entry (DM-INV-24). Idempotent.
    Delete(ctx context.Context, c CredentialRef, actor string) error
    // WriteSystemValue / DeleteSystemValue: gateway tokens and per-Model gateway keys (C7 only).
    WriteSystemValue(ctx context.Context, remoteKey, property string, v []byte, labels map[string]string) error
    DeleteSystemValue(ctx context.Context, remoteKey string) error
}
```

| Method | Preconditions | Postconditions | Errors | Idempotency | Concurrency | Timeout |
|---|---|---|---|---|---|---|
| Put | PolicyEngine allowed `writeValue` (or create); `c.Version == ""` (not pinned); `v` has exactly the keys required by `c.Type` (`05` §3.1 table), each 1 B…64 KiB; for `existing`: the Credential is already committed (the API commits the reference first) | Secret `adc-push-<name>` (adc-secrets) holds `v`; PushSecret `adc-push-<name>` applied, pushing **only** the properties in `c.Properties` to `c.RemoteKey` (for the Kubernetes-backed store: the store Secret written directly); annotation `value-version` = `expectedVersion+1`; for `existing` the PushSecret has a never-delete policy (`06` V-23) | `*ConflictError` (version mismatch), `*ValueReadOnlyError` (pinned), `*ValidationError` (keys/size/type), `*UnavailableError{secretStore|kubernetes}` | yes for an identical replay: if the stored version is `expectedVersion+1` and the stored value is byte-equal (constant-time compare), returns current `ValueMeta` without a new version; otherwise `*ConflictError`. The API also de-duplicates via `Idempotency-Key` | optimistic via Secret `resourceVersion` + `value-version` annotation | 5 s (+ up to 30 s wait for PushSecret Ready, reported via `StoreSynced`) |
| Generate | as Put; `c.Source == managed`, `c.Type == webhook-shared-secret`, `c.Generation.Mode == random` (DM-INV-29) | `Generation.Bytes` (≥ 32) random bytes encoded per `Generation.Encoding` written as in Put; previous value moved to `previous` with expiry if `keepPrevious>0` | as Put; `*ValidationError` if not generatable | **no** (new random value each call) → API requires `Idempotency-Key` | as Put | 5 s |
| Reveal | PolicyEngine allowed `revealValue`; **audit event already written** | ExternalSecret `adc-reveal-<name>` (force-sync) reached `Ready`, value read from Secret `adc-reveal-<name>`, **both deleted** before return (also on error, best effort; leftovers removed by C6's sweep after 5 min) | `*NotFoundError` (entry/property missing), `*UnavailableError{secretStore}` (not Ready within `secrets.reveal.timeout`) | yes | concurrent reveals of the same Credential share one ExternalSecret (per-process singleflight) | `secrets.reveal.timeout` (10 s) |
| Meta | — | metadata from the push Secret annotations and PushSecret status (no value read) | `*NotFoundError`, `*UnavailableError` | yes | — | 3 s |
| Delete | Credential deletion committed (or create compensation for a `managed` entry) | push Secret + PushSecret absent; `managed`: provider entry deleted (PushSecret deletion policy or provider API, `06` GAP-29 / **ASM-04**); `existing`: provider entry untouched | `*UnavailableError` | yes | — | 5 s |
| WriteSystemValue / DeleteSystemValue | caller is C7 (adc-controller SA) | entry written/removed under `secrets.remoteKeyPrefix` with label `console.adc.dev/type=gateway-token|gateway-key` | `*UnavailableError` | yes | — | 5 s |

#### 4.2.7 PromptRenderer (C13)

```go
package prompt

type ChainItem struct {
    PromptRef string // exactly one of PromptRef / Inline
    Inline    string
}

type GitRepoInfo struct {
    Name, RemoteURL, GatewayURL, DefaultBranch, AccessMode string // ro-api | ro-git | rw-branch
}

type RenderInput struct {
    WorkerName   string
    ModelName    string            // "" for preview across models (branch prefix uses "<model>")
    Chain        []ChainItem
    Prompts      map[string]string // name -> text, from one snapshot
    GitRepos     []GitRepoInfo
    Connections  []string          // for the egress-usage section
    Limits       Limits            // per-prompt 64 KiB, rendered 256 KiB
}

type SegmentSource string // "prompt" | "inline" | "generated"

type Segment struct {
    Source SegmentSource
    Name   string // Prompt name, "inline[i]" or generated section id
    Text   string
}

type Rendered struct {
    Segments        []Segment
    Text            string // segments joined with "\n\n"
    Bytes           int
    EstimatedTokens int
    Warnings        []string // duplicate Prompt (FR-064), etc.
}

type PromptRenderer interface {
    Render(ctx context.Context, in RenderInput) (Rendered, error)
}
```

| Method | Preconditions | Postconditions | Errors | Idempotency | Concurrency | Timeout |
|---|---|---|---|---|---|---|
| Render | all `PromptRef`s present in `Prompts` | output is a pure function of input (byte-identical across calls/components — golden tests); `Text == join(Segments)` | `ValidationError` (unknown Prompt `chain[i].promptRef`, size limits FR-067, item with both/neither fields) | yes | pure | 100 ms |

#### 4.2.8 RuntimeAdapter (C7, called by C6)

```go
package runtime

type Capabilities struct {
    Name string // "kagent"
    // MaxDistinctPromptRefs returns the per-Worker limit for a harness profile:
    // kagent: 18 - D, D = data sources of the profile's default AgentTemplate (05 DM-INV-21).
    MaxDistinctPromptRefs func(harnessProfile string) int
    MaxRuntimeAgentName   int             // 63
    // Reasoning: provider -> how reasoning effort is applied and whether it is enabled
    // (kagent: anthropic -> {Mechanism: "gatewayBodyInjection", Enabled: runtime.kagent.reasoning.enabled}).
    Reasoning          map[string]ReasoningSupport
    SupportedInjection []string // "bearer", "header", "basic" ("query" pending 06 V-7, GAP-13)
    HarnessProfiles    []string // keys of runtime.kagent.harnessProfiles
    CallerProtocol     string   // "a2a" — documented next to endpoint URLs (06 §7); the console never calls it
    InvocationModes    []string // sync | async | sync-streaming (runtime configuration, FR-089)
    // SupportsStreaming, SupportsPushNotify — Withdrawn (2026-12-10): invocation capabilities
    // are not console concerns.
}

type ReasoningSupport struct {
    Mechanism string // "native" | "gatewayBodyInjection" | "none"
    Enabled   bool
}

// WorkerDesired is the fully-resolved, runtime-neutral desired state of one Worker.
type WorkerDesired struct {
    Worker          string
    SpecHash        string                 // observedSpecHash input (replaces Generation, 05 §2.4)
    RuntimeAgents   []RuntimeAgentDesired  // one per Model (FR-071)
    Inbound         []InboundBinding       // Connections used inbound (webhook routes)
    HarnessProfile  string                 // spec.runtime.harnessProfile (pinned on create)
    // TemplateProfile — Withdrawn (2026-12-10): the default AgentTemplate is selected by the
    // harness profile (00 §13.2, 06 §3.6.1).
    MaxConcurrency  int                    // maxConcurrentInvocations; 0 = unlimited (agentgateway limit)
    InvocationMode  string                 // sync | async | sync-streaming (caller documentation)
}

type RuntimeAgentDesired struct {
    Name        string            // <worker>-<model>
    Model       string
    Prompt      prompt.Rendered   // rendered with ModelName set
    Connections []string          // outbound Connections + GitRepositories
    Endpoints   endpoints.AgentEndpoints // from C18 (internal/external URL, path)
}

type InboundBinding struct {
    Connection   string
    WebhookID    string // Worker name or webhooks.defaultId (FR-096)
    RuntimeAgent string // <worker>-<targetModel or first Model>; "" if the Worker has no Models
}

type RuntimeStatus struct {
    Ready      bool
    Reason     string             // machine code = console condition reason (05 §2.4.1, 06 §8), e.g. "RuntimeRejected", "ReasoningDisabledByPlatform"
    Message    string             // sanitised, no secret material
    Warnings   []string           // e.g. "DefaultTemplateFieldIgnored"
    PerAgent   map[string]AgentStatus // incl. route acceptance → endpoints filled
    UnappliedSettings []v1alpha1.UnappliedSetting
}

// TemplateSummary is the read-only view of a default AgentTemplate (E38, FR-079).
type TemplateSummary struct {
    HarnessProfile, Harness, Template string
    MCPTools, Skills, Plugins          []string
    DataSources                        int // D in DM-INV-21
}

type RuntimeAdapter interface {
    Capabilities() Capabilities
    ApplyCredential(ctx context.Context, c *v1alpha1.Credential) (RuntimeStatus, error)
    RefreshCredential(ctx context.Context, name string, valueVersion int64) error
    ApplyModel(ctx context.Context, m *v1alpha1.Model) (RuntimeStatus, error)
    ApplyPrompt(ctx context.Context, p *v1alpha1.Prompt) (RuntimeStatus, error)
    ApplyConnection(ctx context.Context, c ConnectionDesired) (RuntimeStatus, error) // Connection or GitRepository
    ApplyWorker(ctx context.Context, w WorkerDesired) (RuntimeStatus, error)
    // ApplyInbound regenerates the Inbound Auth Proxy routing table from all Workers'
    // inbound bindings and Runtime Agents (one object, adc-inbound-routes, §4.2.14).
    ApplyInbound(ctx context.Context, table inbound.RouteTable) (RuntimeStatus, error)
    Delete(ctx context.Context, ref core.ObjectRef) (done bool, err error)
    // DefaultTemplates returns the read-only summaries of the default AgentTemplates (E38).
    DefaultTemplates(ctx context.Context) ([]TemplateSummary, error)
    // RuntimeRef — Withdrawn (2026-12-10): there is no runtime invocation client.
    // SetupWatches registers watches on runtime objects (incl. default AgentTemplates and
    // Harness profiles) so their changes re-enqueue console objects.
    SetupWatches(mgr ctrl.Manager, enqueue func(core.ObjectRef)) error
}
```

| Method | Preconditions | Postconditions | Errors | Idempotency | Concurrency | Timeout |
|---|---|---|---|---|---|---|
| Capabilities | — | constant per process (except `Reasoning.Enabled`, read from Helm values at start) | — | yes | — | — |
| ApplyCredential | Credential `Valid` | ExternalSecrets `adc-cred-<name>` exist in each consuming namespace (`adc-egress`, `adc-system`) where the Credential is contained; unreferenced copies removed | retriable (`*UnavailableError`), `*RuntimeRejectedError` | yes (SSA) | leader-only; per-object serialised by controller-runtime work queue | 30 s |
| RefreshCredential | `spec.valueVersion` > `status.observedValueVersion` | all ExternalSecrets for the Credential annotated `force-sync` (**ASM-05**, `06` V-1); gateway/kagent/proxy pick up the Secret change (**06 GAP-20**) | retriable | yes | as above | 30 s |
| ApplyModel | Model + inference Credential resolved | ModelConfig(s), gateway key, LLM route objects applied (`06` §3.2); condition `SettingsApplied` True, or False with `ReasoningDisabledByPlatform` (platform flag off) / `ParameterNotSupportedByHarness` (Claude family), with `unappliedSettings` | `*UnsupportedError` (provider not mappable), retriable | yes | as above | 30 s |
| ApplyPrompt | — | ConfigMap applied while contained by ≥ 1 Worker with Runtime Agents, else removed | retriable | yes | as above | 30 s |
| ApplyConnection | all bound Credentials resolved | Backend(s), HTTPRoute, Policies applied; route `Accepted` reflected in status | `*UnsupportedError` (e.g. injection method), retriable | yes | as above | 30 s |
| ApplyWorker | all refs resolved; `len(distinct prompts) ≤ MaxDistinctPromptRefs(profile)`; names valid; profile in `HarnessProfiles` | for each desired Runtime Agent: merged AgentTemplate + Agent + worker CM applied, gateway token + EgressPolicy if it has outbound Connections/GitRepositories, inbound `HTTPRoute <a>-inbound` (+ limits policy); Runtime Agents not in desired set deleted (FR-074) **in the same reconcile**; per-agent readiness and route acceptance returned | `*UnsupportedError`, `*RuntimeRejectedError` (non-retriable, surfaced as status), retriable | yes | as above; Agent recreate on harness change uses delete-then-create (brief unavailability, documented; `06` GAP-05) | 60 s |
| ApplyInbound | table built by C6 from the snapshot of all valid Workers/Connections | ConfigMap `adc-inbound-routes` applied with a new `generation` and content hash; `WebhookReady` computed when the proxy reports that hash | retriable | yes (same content ⇒ no new generation) | leader-only, debounced 1 s | 30 s |
| Delete | console object being deleted (finalizer present) | all runtime objects for ref removed (label-driven, `06` §1.4); `done=true` when gone | retriable | yes | as above | 60 s |
| DefaultTemplates | — | summaries of the Helm-rendered default AgentTemplates | `*UnavailableError` | yes | informer | in-memory |

#### 4.2.9 RuntimeClient (C10) — Withdrawn (2026-12-10)

Withdrawn with C10: no `Invoke`/`Stream`/`Submit`/`Get`/`List`/`Cancel` methods, no `RuntimeRef`,
`TaskResult`, `StreamEvent` or `PushTarget` types in the console (`00` §13.6, ADR-006). The
mapping of invocation modes to A2A methods is caller documentation (`06` §7, E37 field
`a2aMethod`).

#### 4.2.10 ConnectorCatalog (C12)

```go
package catalog

type Connector struct {
    ID, DisplayName, Description, MVPTarget string
    ProducesKind core.Kind // Connection | GitRepository
    Version     int32      // 05 §3.7; ID format "<category>/<name>", e.g. "ci-cd/github-actions"
    Variants    []Variant
    Parameters  []Parameter
}

type Variant struct {
    ID, DisplayName string
    Origins     []OriginTemplate          // alias + URL template
    Rules       []RuleTemplate            // name, pathPrefix template, methods, credentialSlot
    CredentialSlots []CredentialSlot      // name, injection {type, header, prefix}, allowedTypes
    Inbound     *InboundTemplate          // verification method, signature header, delivery-id header
    GitAccessMode string                  // GitRepository only
}

type Parameter struct {
    Name, Type, Description, Pattern string // Type: string | url | list<string>
    Required bool
    Default  string
}

type ConnectorCatalog interface {
    List(ctx context.Context) []Connector
    Get(ctx context.Context, id string) (Connector, error)
    // Instantiate returns an unsaved draft spec (DTO, §4.3.5) for create.
    Instantiate(ctx context.Context, id, variant string, params map[string]string, name string) (DraftObject, error)
}
```

| Method | Preconditions | Postconditions | Errors | Idempotency | Concurrency | Timeout |
|---|---|---|---|---|---|---|
| List | — | enabled connectors, sorted by ID | — | yes | read-only data | — |
| Get | — | — | `NotFoundError` | yes | — | — |
| Instantiate | caller authorised `instantiateConnector` (admin) | draft with `connector: {id, variant, version}`, rules expanded, credential slots unbound; **nothing persisted** | `NotFoundError`, `ValidationError` (missing/invalid params) | yes (pure) | pure | 100 ms |

#### 4.2.11 WebhookVerifier (C17 Inbound Auth Proxy; formerly C11)

*Revised (2026-12-10):* moved unchanged in substance from the withdrawn Webhook Receiver into the
Inbound Auth Proxy. `VerifyConfig` is built from `Connection.spec.inbound.signature` (`05` §3.3) as
carried in the routing table (§4.2.14).

```go
package webhook

type Method string // "hmac-sha256" | "header-token"  (05 WebhookSignature.scheme)

type VerifyConfig struct {
    Method          Method
    Header          string        // signature.header, e.g. X-Hub-Signature-256
    Prefix          string        // signature.prefix, e.g. "sha256=" ("" for raw)
    DeliveryHeader  string        // signature.deliveryIdHeader, e.g. X-GitHub-Delivery (dedupe)
    TimestampHeader string        // optional replay window (proposed, Q-12)
    ReplayWindow    time.Duration // 0 = off; default 5 min when TimestampHeader set
}

type Secrets struct {
    Current   []byte
    Previous  []byte     // nil unless overlap window active (property "previous")
    PrevUntil time.Time
}

type Result struct {
    OK           bool
    UsedPrevious bool
    Reason       string // "missing_signature" | "bad_signature" | "stale_timestamp"
    DeliveryID   string
}

type WebhookVerifier interface {
    Verify(ctx context.Context, cfg VerifyConfig, s Secrets, h http.Header, rawBody []byte, now time.Time) Result
}
```

| Method | Preconditions | Postconditions | Errors | Idempotency | Concurrency | Timeout |
|---|---|---|---|---|---|---|
| Verify | `rawBody` is the exact received body (≤ `maxBodyBytes`, read before any parsing); secrets loaded | `OK` iff HMAC-SHA256(secret, rawBody) (or prefix + token) matches `Current`, or `Previous` while `now < PrevUntil`; comparison via `hmac.Equal`/`subtle.ConstantTimeCompare` for both candidates (no early exit, NFR-005); timestamp within window if configured | none — failures are `Result{OK:false}` (no error path that could leak timing) | yes (pure); duplicate detection is done by the caller's LRU | goroutine-safe | < 1 ms |

#### 4.2.12 AuditLogger (C14)

```go
package audit

type Event struct {
    Time      time.Time
    Actor     string // IdP subject or "system:<component>"
    ActorRole string // admin | user | system
    Action    string // create | update | delete | setFlags | revealValue | writeValue | rotateValue | generateValue | refreshValue | deny | login | logout
                     // (invoke, webhookReject — Withdrawn 2026-12-10: agent calls and webhooks are logged by C17, not audited by the console, FR-160)
    Kind      core.Kind
    Name      string
    Outcome   string // success | denied | failed
    Reasons   []string        // denial reason codes
    TraceID   string
    Commit    core.CommitSHA
    Details   map[string]string // non-secret: e.g. "flags.adminRelate":"false->true", "harnessProfile":"default->claude", "valueVersion":"4", "source":"existing"
}

type AuditLogger interface {
    Record(ctx context.Context, e Event) error
}
```

| Method | Preconditions | Postconditions | Errors | Idempotency | Concurrency | Timeout |
|---|---|---|---|---|---|---|
| Record | `Details` values pass the redaction filter (keys matching the secret regex are dropped, values > 256 chars truncated) | one JSON line on stdout with `log.type=audit` (§8.4.2) flushed | `*AuditWriteError` (stdout failure) | no (duplicate events possible on retry; consumers dedupe by `event_id` ULID) | serialised writer (mutex) | 100 ms |

#### 4.2.13 InvocationService (C9) — Withdrawn (2026-12-10)

Withdrawn with C9 (`00` §13.6). No `Sync`/`Stream`/`Submit`/`Get`/`List`/`Cancel`/`HandlePush`
methods, no invocation ids, no `Invocation` type.

#### 4.2.14 Inbound Auth Proxy configuration and plug-ins (C7 → C17; new 2026-12-10)

The **routing table** is the only contract between the console and the proxy. C7 writes it as
ConfigMap `adc-inbound-routes` in `adc-system` (`06` §6.4), data key `routes.yaml` (proposed;
`06` does not name the key, Issue I-17), schema version `v1`. Secret values are never in it — only
Secret names.

```go
package inbound

// RouteTable is serialised as YAML into ConfigMap adc-inbound-routes, key routes.yaml.
type RouteTable struct {
    SchemaVersion  string          `json:"schemaVersion"`  // "v1"
    Generation     int64           `json:"generation"`     // monotonic, set by C7
    AgentPathPrefix string         `json:"agentPathPrefix"` // e.g. "/agent" (C18)
    WebhookPathPrefix string       `json:"webhookPathPrefix"` // path of endpoints.webhookExternalURL, e.g. "/webhooks"
    Agents         []AgentRoute    `json:"agents"`
    Webhooks       []WebhookRoute  `json:"webhooks"`
}

type AgentRoute struct {
    Name   string `json:"name"`   // <worker>-<model>
    Worker string `json:"worker"`
    Model  string `json:"model"`
    // Forwarded to adc-ingress at <agentPathPrefix>/<name>; adc-ingress rewrites to
    // /agents/<runtime ns>/<name> (06 §6.2).
}

type WebhookRoute struct {
    Connection   string             `json:"connection"`
    WebhookID    string             `json:"webhookId"`
    Worker       string             `json:"worker"`
    RuntimeAgent string             `json:"runtimeAgent"` // "" ⇒ 404 (Worker without Models)
    SecretName   string             `json:"secretName"`   // adc-cred-<sharedSecret> in adc-system
    Verify       webhook.VerifyConfig `json:"verify"`
    Payload      PayloadConfig      `json:"payload"`      // preamble, includeHeaders, maxBodyBytes (05 WebhookPayload)
}

// CallerAuthenticator decides who an agent-endpoint caller is (Q-31). MVP implementations:
// "internalHeader" (internal listener) and "denyAll" (external listener while
// inboundProxy.external.agentCalls.enabled=false). Later: "oidcJWT".
type CallerAuthenticator interface {
    Authenticate(r *http.Request, listener string) (Caller, error)
}

type Caller struct {
    Identity string // "internal:<name>", "webhook:<connection>", later "oidc:<sub>"
}

// IdentityForwarder produces the identity header kagent trusted-proxy mode reads (06 §6.3, V-9).
type IdentityForwarder interface {
    Forward(out *http.Request, c Caller) error // strips client identity headers, sets JWT
}
```

| Method / object | Preconditions | Postconditions | Errors | Idempotency | Concurrency | Timeout |
|---|---|---|---|---|---|---|
| RouteTable (write by C7) | built from one snapshot of valid Workers/Connections; Webhook IDs unique per Connection (DM-INV-16) | ConfigMap content deterministic (sorted); `generation` increases only on content change | — | yes | leader-only | — |
| RouteTable (load by C17) | `schemaVersion` supported | applied atomically (old table serves until the new one is fully parsed and all referenced Secrets are cached); `/readyz` reports `generation` + hash | unsupported version or parse error → keep previous table, log + metric, not-ready only if no table was ever loaded | yes | single writer goroutine, lock-free reads | 1 s |
| CallerAuthenticator.Authenticate | request on a known listener | `Caller` or 401 | `*UnauthenticatedError` (→ 401 problem without detail) | yes | goroutine-safe | 50 ms |
| IdentityForwarder.Forward | caller authenticated | outgoing request carries exactly one identity (JWT) and no client-supplied identity headers | signing key missing → 503 | yes | goroutine-safe | < 1 ms |

#### 4.2.15 EndpointResolver (C18; new 2026-12-10)

```go
package endpoints

type Config struct {
    InternalBaseURL string // endpoints.agents.internalBaseUrl (REQUIRED; Helm validation fails without it)
    ExternalBaseURL string // endpoints.agents.externalBaseUrl (optional; "" = external access disabled)
    WebhookBaseURL  string // endpoints.webhookExternalURL (default <origin of ExternalBaseURL>/webhooks; required if ExternalBaseURL is "")
}

type AgentEndpoints struct {
    Internal, External         string // <base>/<worker>-<model>; External "" if the external base is not configured
    InternalCard, ExternalCard string // + "/.well-known/agent-card.json"
}

type EndpointResolver interface {
    AgentEndpoints(worker, model string) AgentEndpoints
    WebhookURL(connection, webhookID string) string
    AgentPathPrefix() string   // common path of both base URLs, e.g. "/agent"
}
```

| Method | Preconditions | Postconditions | Errors | Idempotency | Concurrency | Timeout |
|---|---|---|---|---|---|---|
| New (constructor) | `InternalBaseURL` non-empty; base URLs absolute (`http`/`https`), no query/fragment; if `ExternalBaseURL` is set, internal and external path equal (D-Q-25) | resolver | startup error naming the Helm key (FR-144) | — | — | — |
| AgentEndpoints | names valid (`<worker>-<model>` ≤ 63) | pure string concatenation with exactly one `/` separator; e.g. `https://api.example.com/agent` + `review` + `haiku-low` → `https://api.example.com/agent/review-haiku-low` | none | yes (pure) | goroutine-safe | — |
| WebhookURL | — | `<WebhookBaseURL>/<connection>/<webhookId>` | none | yes | — | — |

### 4.3 External REST API

The API is contract-first: `api/openapi.yaml` (OpenAPI 3.1) is the source; server stubs and UI
types are generated from it. Snippets below are normative excerpts. The console API is purely for
setup (`00` §13.6): it has **no** invocation endpoints. The HTTP surface of the Inbound Auth Proxy
(C17) is listed separately as P1–P4 (§4.3.4); it is not part of the console API.

#### 4.3.1 Conventions

| Topic | Rule |
|---|---|
| Base path | `<externalPath>/api/v1` (e.g. `https://console.example.com/api/v1`; `endpoints.external.url` may carry a path prefix such as `/adc`). All paths below are relative to `<externalPath>`. |
| Media types | Requests `application/json` (strict: unknown fields → 422). Responses `application/json`; errors `application/problem+json`; the status watch stream (E30) is `text/event-stream`. |
| AuthN | Browser: session cookie `__Host-adc-session` + header `X-CSRF-Token` on POST/PUT/PATCH/DELETE (value from `GET /api/v1/me`). Non-browser: `Authorization: Bearer <IdP access token>` (no CSRF). Exempt: `/healthz`, `/readyz`, `/hooks/gitops` (HMAC). `/metrics` is on the internal port only. *(Withdrawn 2026-12-10: `/webhooks/**` and `/internal/a2a/push/**` are no longer console routes.)* |
| Resource representation | `{kind, metadata, flags, spec, status, allowedActions}`. **`spec` is exactly the kind's `<Kind>Spec` of `05-data-model.md` §3, i.e. the content of the object's `spec.yaml`** (JSON form), so the API adds no second schema and is identical for every storage backend; the API never returns secret values outside the reveal endpoint. `flags` is a convenience mirror of `spec.permissions`: in responses both are equal; in write requests flags are set via `flags` (omitted = kind default on create / unchanged on update); a request whose `spec.permissions` is present and differs from `flags` (or from the stored value when `flags` is omitted) is rejected with 422 `validation`. |
| Versioning / ETag | `ETag: "<git-blob-sha>"` on single-object GET and mutation responses (= `metadata.version`). Collection responses carry `X-ADC-Commit: <commit-sha>`. |
| Preconditions | `PUT`, `PATCH`, `DELETE`, `/flags` and Credential value writes on existing objects **require** `If-Match` (428 if absent; **409 `conflict`** with `currentVersion` on a stale version, FR-034). Create (`POST` collection) implicitly requires non-existence (409 `alreadyExists`). |
| Read-your-writes | Every mutation response carries `X-ADC-Commit`; clients send it back as `X-ADC-Min-Commit` on subsequent reads (UI does so automatically); server waits ≤ 2 s for its snapshot to include that commit (§6.1). |
| Idempotency | Non-idempotent POSTs (create, generate, rotate) accept `Idempotency-Key` (UUID, ≤ 64 chars); the server remembers (key, principal) → response for 10 min **per replica** (in-memory; D-Q-08). Replays return the stored status/body with header `Idempotent-Replayed: true`. |
| Pagination | `?limit=` (default 100, max 500) and `?continue=<opaque>`; response `{items, continue?, commit}`. The cursor encodes (commit, last name); if the commit is no longer held by the replica the server serves the next page from the current snapshot and sets `"snapshotChanged": true` (no 410, list is name-ordered so no duplicates/skips for unchanged names). |
| Filtering / sorting | `?q=` substring on name/description; `?sort=name|updatedAt` (`-` prefix desc); `?usedBy=<kind>/<name>`; `?state=` lifecycle state. |
| Rate limits | per principal: 20 mutations/min (proposed); 429 + `Retry-After`. *(The former invocation rate limit is withdrawn.)* |
| Tracing | Every response carries `traceparent` and `X-Trace-Id`; problem bodies include `traceId`. |
| Caching | `Cache-Control: no-store` on all API responses (mandatory on reveal). |

#### 4.3.2 Common schemas (TypeScript, generated from OpenAPI)

```ts
export type Kind = "Worker" | "Model" | "Connection" | "GitRepository" | "Prompt" | "Credential";
export type KindPlural = "workers" | "models" | "connections" | "gitrepositories" | "prompts" | "credentials";

export interface Flags { adminEdit: boolean; adminConnect: boolean; adminRelate: boolean; }

export interface Metadata {
  name: string;                  // ^[a-z0-9]([-a-z0-9]*[a-z0-9])?$, per-kind max length (FR-030)
  description?: string;          // ≤ 1024 (mirrors spec.description)
  labels?: Record<string, string>;
  version: string;               // git blob SHA (ETag value)
  commit: string;                // last commit touching the object
  schemaVersion: string;         // e.g. "v1alpha1" (05 §10.2)
  createdBy?: string; createdAt?: string;   // from git history (FR-033)
  updatedBy?: string; updatedAt?: string;
}

export type LifecycleState =
  "Committed" | "Syncing" | "Synced" | "Ready" | "Degraded" | "Error" | "Deleting" | "Unknown";

export interface Condition { type: string; status: "True" | "False" | "Unknown"; reason: string; message: string; lastTransitionTime: string; }

export interface AgentEndpoints {           // C18; 00 §13.7, FR-087
  internal?: string;                        // <internalBaseUrl>/<worker>-<model>
  external?: string;                        // <externalBaseUrl>/<worker>-<model>
  internalCard?: string; externalCard?: string;   // + /.well-known/agent-card.json
}

export interface RuntimeAgentStatus {
  name: string;                  // <worker>-<model>
  model: string;
  state: "Pending" | "Ready" | "Error";   // FR-075
  reason?: string; message?: string;
  endpoints: AgentEndpoints;     // always computed; routeAccepted tells whether the inbound route is live
  routeAccepted: boolean;        // InboundRoutesAccepted for this agent (06 §8)
}

export interface ObjectStatus {
  state: LifecycleState;
  reason?: string; message?: string;
  gitCommit: string;             // FR-134
  syncedRevision?: string;
  observedAt: string;
  conditions: Condition[];       // from the status ConfigMap (05 §2.4)
  runtimeAgents?: RuntimeAgentStatus[];   // Worker only
  webhookEndpoints?: { worker: string; webhookId: string; url: string; targetRuntimeAgent?: string }[]; // Worker, Connection, GitRepository
  unappliedSettings?: { field: string; reason: string }[];  // Model (e.g. ReasoningDisabledByPlatform)
  warnings?: string[];           // e.g. "NoModels", "DefaultTemplateFieldIgnored"
}

export interface AllowedActions {
  update: boolean; delete: boolean; changeFlags: boolean;
  changeContainedLists: boolean;                  // false when the containing object has adminRelate (UI-6)
  setHarnessOverride?: boolean;                   // Worker; admin only
  revealValue?: boolean; writeValue?: boolean;    // Credential
  // invoke — Withdrawn (2026-12-10)
  protectedAssociations: AssociationRef[];        // locked for this principal (UI-6)
  denialHints: Problem["violations"];             // why update/delete are false
}

// container = the containing object that owns the relation and its adminRelate (00 §13.5)
export interface AssociationRef { container: ObjRef; target?: ObjRef; role: string; as: string; }
export interface ObjRef { kind: Kind; name: string; }

export interface Resource<S> {
  kind: Kind;
  metadata: Metadata;
  flags: Flags;
  spec: S;                       // <Kind>Spec per 05-data-model.md §3 (= spec.yaml)
  status: ObjectStatus;
  allowedActions: AllowedActions;
  usedBy?: { count: number; runtimeAgents?: number };   // containable kinds (UI-2, UC-17)
}

export interface List<S> { items: Resource<S>[]; continue?: string; commit: string; snapshotChanged?: boolean; }

// Create / update bodies. Flags optional: omitted = kind default on create / unchanged on update.
export interface WriteRequest<S> {
  metadata: { name: string; labels?: Record<string, string> };
  flags?: Flags;
  spec: S;
}

// Credential create adds write-only value input (never echoed back). For source.type
// "existing" a value is optional and overwrites the named properties only when
// overwriteExisting is true (D-Q-24).
export interface CredentialCreateRequest<S> extends WriteRequest<S> {
  value?: ({ data: string } | { generate: true } | { basicAuth: { username: string; password: string } })
          & { overwriteExisting?: boolean };
}

// Connection / GitRepository create or update may generate the inbound shared secret in the same commit:
export interface ConnectionWriteRequest<S> extends WriteRequest<S> {
  generateWebhookSecret?: { credentialName?: string; flags?: Flags };  // default name "<connection>-webhook"
}

export interface CredentialValueMeta {
  valueVersion: number; updatedAt?: string; updatedBy?: string;
  hasPrevious: boolean; previousUntil?: string; storeSynced: boolean;
  sourceType: "managed" | "existing";            // was sourceMode console-managed|external (withdrawn 2026-12-10)
  readOnly: boolean;                             // remoteRef.version pinned (DM-INV-32)
}
```

#### 4.3.3 Error model (RFC 7807)

```yaml
components:
  schemas:
    Problem:
      type: object
      required: [type, title, status, code, traceId]
      properties:
        type:     {type: string, format: uri, example: "https://adc.dev/problems/forbidden"}
        title:    {type: string, example: "Forbidden"}
        status:   {type: integer, example: 403}
        detail:   {type: string, example: "Only an admin can attach Model 'fable' (adminConnect)."}
        instance: {type: string, example: "/api/v1/workers/triage-bot"}
        code:     {type: string, enum: [unauthenticated, csrf, forbidden, notFound, alreadyExists,
                   conflict, preconditionRequired, validation, referenced, valueReadOnly,
                   unsupportedByRuntime, tooManyRequests, gitUnavailable, kubernetesUnavailable,
                   secretStoreUnavailable, idpUnavailable, secretLeakBlocked, internal,
                   existingEntryOverwriteRequired]}   # 409, E4 existing entry + value without overwriteExisting (07 I-33)
                   # Withdrawn 2026-12-10: externallyManaged, runtimeAgentNotReady, sessionBusy,
                   # runtimeUnavailable, invocationTimeout, runtimeRejected
        traceId:  {type: string}
        violations:            # 403 (FR-023)
          type: array
          items:
            type: object
            required: [reason, resource]
            properties:
              reason:      {type: string, enum: [adminEdit, adminConnect, adminRelate, adminOnlyKind, flagsAdminOnly, credentialValue, harnessOverrideAdminOnly]}
              resource:    {$ref: "#/components/schemas/ObjRef"}     # for adminRelate: the containing object
              association: {$ref: "#/components/schemas/AssociationRef"}
        fieldErrors:           # 422
          type: array
          items: {type: object, properties: {path: {type: string}, code: {type: string}, message: {type: string}}}
        referrers:             # 409 referenced (FR-031): the containing objects
          type: array
          items: {$ref: "#/components/schemas/ObjRef"}
        currentVersion: {type: string}   # 409 conflict (stale version)
```

Example 403 (UC-12 cases (b) and (c): user adds `fable` to a Worker whose adminRelate is set):

```json
{
  "type": "https://adc.dev/problems/forbidden", "title": "Forbidden", "status": 403,
  "code": "forbidden", "detail": "Only an admin can change the contained lists of Worker 'triage-bot' and attach Model 'fable'.",
  "instance": "/api/v1/workers/triage-bot", "traceId": "4bf92f3577b34da6a3ce929d0e0e4736",
  "violations": [
    {"reason": "adminRelate", "resource": {"kind": "Worker", "name": "triage-bot"},
     "association": {"container": {"kind": "Worker", "name": "triage-bot"}, "target": {"kind": "Model", "name": "fable"}, "role": "model", "as": "AS-3"}},
    {"reason": "adminConnect", "resource": {"kind": "Model", "name": "fable"},
     "association": {"container": {"kind": "Worker", "name": "triage-bot"}, "target": {"kind": "Model", "name": "fable"}, "role": "model", "as": "AS-3"}}]
}
```

Error-message hygiene: `detail` never contains secret values, raw runtime error bodies, or
stack traces; runtime messages copied into conditions are sanitised (truncated to 512 chars,
secret-regex scrubbed). The `harnessOverrideAdminOnly` reason comes from `05` DM-INV-27 and is
listed in `02` FR-023 (Issue I-19, resolved).

#### 4.3.4 Endpoint catalogue

Authz column: rules reference permission flags and PolicyEngine actions (§4.2.2). "auth" = any
authenticated principal (user or admin). All mutations: audited, one commit, response state
`Committed`.

| # | Method & path | Purpose | AuthZ rule | Success | Main errors |
|---|---|---|---|---|---|
| E1 | `GET /api/v1/me` | principal, role, CSRF token | auth | 200 | 401 |
| E2 | `GET /api/v1/config` | UI config: limits, telemetry link templates, console external URL, **agent base URLs** (`endpoints.agents.internalBaseUrl` / `externalBaseUrl`), webhook base URL, default Webhook ID, default harness profile, capabilities (incl. reasoning enabled), whether external agent calls are enabled at the proxy | auth | 200 | 401 |
| E3 | `GET /api/v1/{kindPlural}` | list | auth (FR-013) | 200 | 401, 503 git (stale served with header) |
| E4 | `POST /api/v1/{kindPlural}` | create | `AuthorizeChange(nil, after)`: users only for Worker, Prompt with default flags and (Worker) default harness profile (FR-011/012, DM-INV-27); adminConnect on each contained object (FR-015) | 201 + `Location`, `ETag` | 403, 409 alreadyExists / existingEntryOverwriteRequired (Credential), 422, 503 |
| E5 | `GET /api/v1/{kindPlural}/{name}` | read | auth | 200 + `ETag` | 404 |
| E6 | `PUT /api/v1/{kindPlural}/{name}` | full replace (metadata.labels, flags?, spec) | `AuthorizeChange(before, after)`: adminEdit (FR-014), flags (FR-010), **container's adminRelate** for any change to its contained lists (FR-017–FR-020), contained object's adminConnect for added entries (FR-015), harness override (DM-INV-27) | 200 + `ETag` | 403, 404, 409 conflict, 428, 422, 503 |
| E7 | `PATCH /api/v1/{kindPlural}/{name}` | JSON Merge Patch (`application/merge-patch+json`) — same semantics as E6 after merge | as E6 | 200 | as E6 |
| E8 | `DELETE /api/v1/{kindPlural}/{name}` | delete | adminEdit; for a containing object with adminRelate set and ≥ 1 contained entry: admin only (FR-021, DM-INV-23); containable kinds blocked while contained (FR-031) | 202 (state `Deleting`) | 403, 404, 409 referenced/conflict, 428 |
| E9 | `GET /api/v1/{kindPlural}/{name}/referrers` | "used by" list (containing objects) | auth | 200 | 404 |
| E10 | `GET /api/v1/{kindPlural}/{name}/status` | lifecycle status only (cheap poll) | auth | 200 | 404 |
| E11 | `PUT /api/v1/{kindPlural}/{name}/flags` | change flags only (UC-11) | admin only (`flagsAdminOnly`) | 200 + `ETag` + `affectedWorkers` | 403, 409 conflict, 428 |
| E12 | `GET /api/v1/credentials/{name}/value` | value metadata (no value) | auth | 200 | 404 |
| E13 | `PUT /api/v1/credentials/{name}/value` | set value (managed **and existing** entries, `00` §13.8) | `writeValue`: adminEdit unset or admin (FR-042/044) | 200 meta | 403, 409 valueReadOnly/conflict, 428, 503 |
| E14 | `POST /api/v1/credentials/{name}/value:generate` | generate / regenerate webhook secret (FR-043; managed only) | `writeValue` | 200 meta + **one-time** `value` | as E13, 422 (not generatable) |
| E15 | `POST /api/v1/credentials/{name}/value:rotate` | rotate: new value or regenerate, optional overlap (UC-14) | `writeValue` | 200 meta (+ value if generated) | as E13 |
| E16 | `POST /api/v1/credentials/{name}/value:reveal` | reveal value (POST: not cacheable, audited; via short-lived ExternalSecret) | `revealValue`: adminEdit unset or admin (FR-016) | 200 `{value}` | 403 credentialValue, 404, 503 |
| E17 | `POST /api/v1/credentials/{name}:refresh` | force ESO refresh of all materialisations ("Force refresh", UC-14 1a) | `refreshValue` | 202 | 403, 404 |
| E18 | `POST /api/v1/prompt-chains:render` | render preview for an unsaved chain (FR-065) | auth (read-only; Prompts are readable by all) | 200 `Rendered` | 422 |
| E19 | `GET /api/v1/workers/{name}/rendered-prompt?model=` | rendered prompt of saved Worker | auth | 200 | 404 |
| E20 | `POST /api/v1/workers/{name}/runtime-agents/{model}/invocations` | **Withdrawn (2026-12-10)** — the console does not invoke agents (`00` §13.6); callers use the endpoint URLs (E37) | — | — | — |
| E21 | `GET /api/v1/invocations/{id}` | **Withdrawn (2026-12-10)** — no invocation history | — | — | — |
| E22 | `GET /api/v1/invocations/{id}/events` | **Withdrawn (2026-12-10)** | — | — | — |
| E23 | `POST /api/v1/invocations/{id}:cancel` | **Withdrawn (2026-12-10)** | — | — | — |
| E24 | `GET /api/v1/workers/{name}/invocations` | **Withdrawn (2026-12-10)** — telemetry links replace history (UC-15) | — | — | — |
| E25 | `GET /api/v1/connectors` | catalog list | auth (gallery visible; instantiate admin) | 200 | — |
| E26 | `GET /api/v1/connectors/{id}` | connector detail | auth | 200 | 404 |
| E27 | `POST /api/v1/connectors/{id}/variants/{variant}:instantiate` | draft Connection/GitRepository (not saved) | admin (`adminOnlyKind`) | 200 draft | 403, 404, 422 |
| E28 | `GET /api/v1/sync` | global GitOps/ArgoCD status: git head, snapshot age, ArgoCD revision/phase, lag | auth | 200 | — |
| E29 | `POST /api/v1/sync:refresh` | ask ArgoCD to refresh + refetch git | auth (rate limited 1/10 s per principal) | 202 | 429 |
| E30 | `GET /api/v1/watch?kinds=` | SSE stream of `StatusEvent` (lifecycle/status changes only; invocation updates withdrawn) | auth | 200 SSE | — |
| E31 | `POST /webhooks/{connection}/{webhookId}` | **Withdrawn (2026-12-10) as a console route** — served by the Inbound Auth Proxy (P1) | — | — | — |
| E32 | `POST /internal/a2a/push/{token}` | **Withdrawn (2026-12-10)** — no push callbacks to the console | — | — | — |
| E33 | `POST /hooks/gitops` | GitOps repo push event → refetch (FR-135) | HMAC (`X-Hub-Signature-256`) with `gitops.webhookSecret` | 204 | 401 |
| E34 | `GET /healthz`, `GET /readyz` | liveness/readiness (NFR-021) | none (health port 8081; `/readyz` also via ingress without detail) | 200 / 503 | — |
| E35 | `GET /metrics` | Prometheus metrics | none, internal port 9090 only (NetworkPolicy) | 200 | — |
| E36 | `GET /auth/login`, `GET /auth/callback`, `POST /auth/logout` | OIDC BFF endpoints | none / session | 302 / 204 | 401 |
| E37 | `GET /api/v1/workers/{name}/endpoints` (new 2026-12-10) | endpoint URLs per Runtime Agent: internal/external URL and card URL, readiness, route acceptance, invocation mode and A2A method for callers, webhook URLs of inbound Connections (UC-18, UI-17, FR-087) | auth (all users see endpoint URLs, `02` §5) | 200 | 404 |
| E38 | `GET /api/v1/runtime/profiles` (new 2026-12-10) | harness profiles (default + admin-override allow-list) with read-only default AgentTemplate summaries (MCP tools, Skills, data-source count D) (FR-077, FR-079, UI-7) | auth | 200 | 503 kubernetes |

**Inbound Auth Proxy HTTP surface (C17; not console routes, listed for completeness):**

| # | Method & path (listener) | Purpose | Auth | Success | Main errors |
|---|---|---|---|---|---|
| P1 | `POST <webhookPath>/{connection}/{webhookId}` (external) | inbound webhook (UC-10, FR-095…FR-099) | shared secret (`WebhookVerifier`) | 202 `{taskId, traceId}` | 401, 404, 413, 429, 503 |
| P2 | `POST <agentPathPrefix>/{worker}-{model}` (internal; external only if `inboundProxy.external.agentCalls.enabled`) | A2A JSON-RPC (`SendMessage`, `SendStreamingMessage` SSE, `GetTask`, …) passed through to `adc-ingress` → kagent (FR-088, `06` §7) | `CallerAuthenticator` per listener (Q-31) | as returned by kagent (200 JSON / SSE) | 401, 404, 503 |
| P3 | `GET <agentPathPrefix>/{worker}-{model}/.well-known/agent-card.json` | agent card (URLs rewritten by agentgateway, `06` §6.2) | as P2 | 200 | 401, 404 |
| P4 | `GET /healthz`, `GET /readyz` (health port) | liveness; readiness = routing table loaded, Secret cache synced; reports table generation/hash | none | 200 / 503 | — |

#### 4.3.5 Endpoint details (normative excerpts)

**E4 Create Worker** (pre/post guarantees apply analogously to all kinds):

```yaml
/api/v1/workers:
  post:
    operationId: createWorker
    parameters:
      - {in: header, name: Idempotency-Key, schema: {type: string, maxLength: 64}}
      - {in: header, name: X-CSRF-Token, required: true, schema: {type: string}}
    requestBody:
      required: true
      content:
        application/json:
          schema: {$ref: "#/components/schemas/WorkerWriteRequest"}   # WriteRequest<WorkerSpec>
    responses:
      "201":
        headers: {ETag: {schema: {type: string}}, Location: {schema: {type: string}}, X-ADC-Commit: {schema: {type: string}}}
        content: {application/json: {schema: {$ref: "#/components/schemas/WorkerResource"}}}
      "403": {$ref: "#/components/responses/Problem"}
      "409": {$ref: "#/components/responses/Problem"}
      "422": {$ref: "#/components/responses/Problem"}
      "503": {$ref: "#/components/responses/Problem"}
```

* **Pre:** authenticated; CSRF valid; name valid and unused (FR-030); all referenced objects
  exist in the snapshot (FR-035); derived Runtime Agent names unique and ≤ 63 (FR-071/072);
  distinct Prompt refs ≤ `capabilities.maxDistinctPromptRefs`; outbound Connection rules not
  ambiguous on the same origin (FR-093); inbound webhook ID unique (FR-096); rendered prompt ≤ 256
  KiB (FR-067); PolicyEngine allows (incl. contains rules, §4.2.2); `spec.runtime.harnessProfile`
  other than the Helm default only for admins and only from
  `runtime.kagent.harnessOverride.allowedProfiles` (DM-INV-27, `ReasonHarnessOverrideAdminOnly`);
  `maxDistinctPromptRefs` already accounts for the dataSources of the profile's default
  AgentTemplate (`18 − D`, §3.7). Omitted `harnessProfile` / `invocationMode` are filled from
  `workers.defaults.*` and written explicitly.
* **Post (201):** one commit containing exactly `console/workers/<name>.yaml` (FR-131);
  response `status.state = Committed`; audit `create`; ArgoCD refresh requested. Zero Models is
  allowed (FR-073) — the response then contains `status.warnings: ["NoModels"]`; the UI shows the
  UC-8 dialog *before* calling the API (the API does not require a confirmation flag).
* **Not guaranteed at 201:** sync or runtime readiness (see §6).

**E6 Update** — same pre-conditions plus `If-Match` = current version and name in body = path
name (FR-032 immutable). **Post:** commit; for Worker: Runtime Agents added/removed/updated after
sync in one reconcile (FR-074); a changed harness profile (admin only) recreates the Agents (`06`
GAP-05); endpoint URLs change only when Model names change (`<base>/<worker>-<model>`).

**E8 Delete.** Pre: `If-Match`; not referenced (for Prompt, Model, Connection, GitRepository,
Credential; FR-031) — evaluated inside the commit transaction; PolicyEngine allows. Post: one
commit removing the manifest (for a managed Credential, the secret/ESO value is deleted **after**
the commit succeeds, then cleanup is retried by C6 if it failed — FR-045); response `202` with
`state: Deleting`; Runtime Agents/routes removed after sync (FR-076). 409 body lists referrers.

**E11 Flags.**

```yaml
/api/v1/{kindPlural}/{name}/flags:
  put:
    requestBody: {content: {application/json: {schema: {$ref: "#/components/schemas/Flags"}}}}
    responses:
      "200":
        content:
          application/json:
            schema:
              type: object
              properties:
                resource: {$ref: "#/components/schemas/AnyResource"}
                affectedWorkers: {type: integer, description: "Workers currently associated (UC-11 2a)"}
```

Pre: admin; `If-Match`. Post: one commit with message summary `flags: <flag> <old> -> <new>`
(UC-11 step 3); new semantics apply to the next PolicyEngine evaluation (immediately, from the
updated local snapshot, FR-011 "immediately"); existing associations unchanged (FR-015).

**E13–E16 Credential values** (*rewritten 2026-12-10*, `00` §13.8; mechanics to revisit, Q-29,
`06` GAP-29).

```yaml
/api/v1/credentials/{name}/value:
  put:
    parameters: [{in: header, name: If-Match, required: true, schema: {type: string}}]  # value ETag: "v<valueVersion>"
    requestBody:
      content:
        application/json:
          schema:
            oneOf:
              - {type: object, required: [data], properties: {data: {type: string, maxLength: 65536}}}
              - {type: object, required: [basicAuth], properties: {basicAuth: {type: object, required: [username, password], properties: {username: {type: string}, password: {type: string}}}}}
    responses: {"200": {content: {application/json: {schema: {$ref: "#/components/schemas/CredentialValueMeta"}}}}}
/api/v1/credentials/{name}/value:rotate:
  post:
    requestBody:
      content:
        application/json:
          schema:
            type: object
            properties:
              data: {type: string}                 # exactly one of data | regenerate
              regenerate: {type: boolean}          # managed webhook-shared-secret only
              overlapSeconds: {type: integer, minimum: 0, maximum: 604800, default: 0}  # webhook secrets (Q-13)
/api/v1/credentials/{name}/value:reveal:
  post:
    responses:
      "200":
        headers: {Cache-Control: {schema: {type: string, enum: ["no-store"]}}}
        content: {application/json: {schema: {type: object, properties: {value: {type: string}, valueVersion: {type: integer}}}}}
```

* Value endpoints use a **separate ETag** `"v<valueVersion>"` (`spec.valueVersion`), so a
  description edit and a rotation do not conflict with each other.
* Pre (all writes): Credential exists and is committed; `source.remoteRef.version` not pinned
  (else 409 `valueReadOnly`, DM-INV-32); `regenerate`/E14 only for `managed`
  `webhook-shared-secret` (else 422); PolicyEngine `writeValue`. Both `managed` and `existing`
  entries are writable (the former 409 `externallyManaged` is withdrawn).
* Order and post (both source types, the Credential reference is already committed):
  (1) `CredentialStore.Put/Generate` writes the new value (push Secret + PushSecret; for
  `existing` only the properties named in `remoteRef.properties`); (2) one commit (verb `write-value` for E13/E14,
  `rotate` for E15, `05` §8.3) bumps `spec.valueVersion` and the `value-written-at|by` annotations — the only git
  change of a value write; (3) audit `writeValue|generateValue|rotateValue` with `valueVersion`
  and `source` (never the value, FR-041); (4) after sync C6 forces refresh in every consumer
  namespace (§5.9). If step 2 fails, the response is 503 `gitUnavailable` with `detail` "value
  stored, propagation pending"; consumers still receive the new value at their next
  `refreshInterval`, and a retry with the same `Idempotency-Key` only re-attempts the commit. The
  generated value is returned **once** in the E14/E15 response (UI-12); afterwards only via E16.
* Reveal pre: `revealValue` allowed; post: audit `revealValue` written **before** the value is
  read; `CredentialStore.Reveal` (short-lived ExternalSecret, deleted after read); failure to
  audit → 500, no value returned; ExternalSecret not Ready in time → 503 `secretStoreUnavailable`.
  Works identically for `managed` and `existing` entries.
* Credential **create with value** (E4 on `credentials`):
  * `managed`: (1) validate + authorize, (2) `CredentialStore.Put/Generate` with
    `expectedVersion=0`, (3) commit the Credential manifest (`valueVersion: 1`), (4) on commit
    failure `CredentialStore.Delete` (compensation, UC-2 5c). Guarantee: no committed Credential
    without a value attempt; an orphaned value without a manifest is removed by C6's orphan sweep
    (push Secrets without a Credential, older than 10 min).
  * `existing` (proposed, D-Q-24): (1) validate + authorize (admin; `remoteRef.key` entered by the
    admin, DM-INV-32), (2) commit the Credential manifest (reference only), (3) only if the request
    carries a value **and** `overwriteExisting: true`: `CredentialStore.Put` to the existing entry;
    a failure here returns 503 `secretStoreUnavailable` with `detail` "reference saved,
    value not written" (the reference stays; the admin retries via E13). Compensation is impossible
    for an overwrite, hence commit-first. Without a value the console writes nothing; the entry's
    resolvability shows as `SecretResolved` after sync (UC-2 5b). A request that carries a value
    **without** `overwriteExisting: true` is rejected in step (1) with **409
    `existingEntryOverwriteRequired`** (`*OverwriteRequiredError`): nothing is committed and no
    `CredentialStore.Put` is issued (`07` I-33, IT-API-26). E13 (explicit value update of an
    existing Credential) needs no flag.

**E18 Render preview.**

```ts
interface RenderRequest {
  worker?: string;               // name for generated sections (branch prefix); default "<worker>"
  model?: string;                // default "<model>"
  chain: { promptRef?: string; inline?: string }[];
  gitRepositories?: string[];
  connections?: string[];
}
interface RenderResponse {
  segments: { source: "prompt" | "inline" | "generated"; name: string; text: string }[];
  text: string; bytes: number; estimatedTokens: number; warnings: string[];
}
```

Pre: referenced Prompts/GitRepositories exist (422 otherwise). Post: no side effects; result
identical to what C6 deploys for the same inputs (golden-tested). Latency target ≤ 300 ms incl.
UI debounce (NFR-045).

**E20–E24 Invocation endpoints — Withdrawn (2026-12-10).** The console does not invoke agents and
keeps no invocation history (`00` §13.6). Their request/response types (`InvokeRequest`,
`InvocationResource`), mode-selection rules and SSE event vocabulary are removed. Callers use the
endpoint URLs from E37 against the Inbound Auth Proxy (P2), choosing the A2A method that matches
the Worker's invocation mode (`06` §7).

**E31 Webhook ingress — Withdrawn (2026-12-10) as a console route**, now P1 (below).

**E37 Endpoint URLs** (new 2026-12-10; UC-18, UI-17, FR-078, FR-087).

```ts
interface WorkerEndpoints {
  worker: string;
  invocationMode: "sync" | "async" | "sync-streaming";   // Worker runtime configuration (FR-089)
  protocol: "a2a";                                         // Capabilities.CallerProtocol
  a2aMethod: "SendMessage" | "SendStreamingMessage";      // from invocationMode (06 §7); async = SendMessage + returnImmediately
  externalAgentCallsEnabled: boolean;                      // inboundProxy.external.agentCalls.enabled (Q-31)
  runtimeAgents: {
    name: string; model: string;                           // <worker>-<model>
    state: "Pending" | "Ready" | "Error"; reason?: string;
    routeAccepted: boolean;
    internal?: string; external?: string;                  // <base-url>/<worker>-<model>; absent if base not configured (UC-18 1b)
    internalCard?: string; externalCard?: string;
  }[];
  webhooks: { connection: string; webhookId: string; url: string; targetRuntimeAgent?: string }[];
  hints: string[];                                         // e.g. "NoModels", "InternalBaseUrlNotConfigured"
}
```

* Pre: Worker exists in the snapshot. Post: no side effects. URLs are computed by C18 from Helm
  values and the Worker's `modelRefs` (so they are shown even before the route is accepted, with
  `routeAccepted=false` and the status reason, UC-18 1c); readiness and route acceptance come from
  the status ConfigMap. Zero Models → empty `runtimeAgents`, hint `NoModels` (UC-8, FR-073).
* Example: base `https://api.example.com/agent`, Worker `review`, Model `haiku-low` →
  `external: "https://api.example.com/agent/review-haiku-low"`.

**E38 Runtime profiles** (new 2026-12-10). Response `{defaultProfile: string, overrideAllowed:
string[], profiles: TemplateSummary[]}` (§4.2.8); read-only; MCP tools and Skills are **not
editable** in the console (`00` §13.2, FR-079).

**P1 Webhook delivery (Inbound Auth Proxy).** Request: any content type, raw body ≤
`payload.maxBodyBytes` (default 1 MiB). Response `202`: `{"taskId":"…","traceId":"…"}`. Errors
return `application/problem+json` with only `type`, `title`, `status`, `traceId` (proxy error
model below). Guarantees:
route lookup and verification take comparable time for unknown and known Webhook IDs (a dummy HMAC
is computed for unknown ones, although 404-vs-401 disclosure is accepted, `00` §13.10);
verification before any payload parsing; at-most-once dispatch per delivery ID within the dedupe
window (per replica). Webhook deliveries are always async (FR-089).

**P2/P3 Agent endpoint calls (Inbound Auth Proxy).** The proxy does not interpret A2A bodies
except to enforce the size limit; responses (incl. SSE) are streamed through unbuffered. Callers
send `A2A-Version: 1.0` (`06` §7). Async results are obtained by `GetTask` on the same endpoint or
by push notifications to a caller-supplied URL (`06` GAP-11); the console is never a callback
target.

**Proxy error model (P1–P3; new 2026-12-10, `07` I-34).** The Inbound Auth Proxy is not the
console API and does not use the console `Problem.code` enum of §4.3.3. Its success bodies and
problems (`application/problem+json`, members **only** `type`, `title`, `status`, `traceId` — no
`detail`, `code` or `violations`, to avoid disclosure) are fixed as follows; the problem is
identified by its `type` URI `https://adc.dev/problems/proxy/<name>`:

| Status | `type` name | When |
|---|---|---|
| 202 | — (body `{"taskId": "<A2A task id>", "traceId": "<trace id>"}`) | P1 delivery accepted and dispatched to the Runtime Agent; duplicate delivery ID within the dedupe window → 202 with the **original** `taskId` (C17, FR-098) |
| 401 | `unauthenticated` | P1 bad/missing signature or shared secret on a known Webhook ID; P2/P3 caller authentication failed on the internal listener (Q-31) |
| 401 | `externalAgentAuthNotConfigured` | P2/P3 on the external listener while `inboundProxy.external.agentCalls.enabled: false` (default, D-Q-21); nothing forwarded |
| 404 | `notFound` | unknown Webhook ID / Connection (P1, `00` §13.10) or unknown `<worker>-<model>` (P2/P3) |
| 413 | `payloadTooLarge` | body above `payload.maxBodyBytes` (P1) or the P2 size limit |
| 429 | `tooManyRequests` | per-source failure rate limit (P1, counts failures only) or concurrency limit (P2, Q-10); `Retry-After` set |
| 503 | `unavailable` | no routing table loaded, Secret cache not synced, or `adc-ingress`/kagent unreachable; `Retry-After` set |

Streaming responses and A2A JSON-RPC errors returned by kagent on P2 are passed through unchanged.

**E34 Readiness semantics.** `adc-console /readyz` = initial git clone done ∧ informers synced
(object and status ConfigMaps, Application) ∧ IdP discovery done ∧ required secrets present (UC-1)
∧ endpoint base URLs valid. After becoming ready, git/IdP outages do **not** flip readiness
(degraded mode, §6.4); they are reported in E28 and alerts. `adc-controller /readyz` = runtime
CRDs present ∧ caches synced ∧ (webhook cert loaded, only if the optional validating webhook is
enabled). `adc-inbound-proxy /readyz` = P4.

---

## 5. Key sequences

Participants: `UI` (C1), `API` (C2 incl. C3/C4/C5/C13/C14/C18 modules), `PE` (PolicyEngine),
`OS` (Object Store), `CS` (Credential Store), `GIT` (GitOps repo), `ARGO` (ArgoCD), `K8S`
(Kubernetes API), `CTRL` (C6 + C7), `KAG` (kagent controller/A2A), `RA` (Runtime Agent),
`AGW` (agentgateway egress), `AGWI` (agentgateway ingress Gateway `adc-ingress`), `EDGE`
(edge Gateway `adc-edge` behind tunnel / API Gateway), `IAP` (Inbound Auth Proxy, C17), `ESO`.

### 5.1 User creates a Worker (UC-7)

```mermaid
sequenceDiagram
  autonumber
  actor U as user
  participant UI
  participant API
  participant PE as PolicyEngine
  participant OS as Object Store
  participant GIT as GitOps repo
  participant ARGO as ArgoCD
  participant K8S as Kubernetes API
  participant CTRL as Controller + kagent adapter
  participant KAG as kagent
  participant IAP as Inbound Auth Proxy
  U->>UI: fill form, Save
  UI->>API: POST /api/v1/workers (X-CSRF-Token, Idempotency-Key)
  API->>OS: Mutate(Build)
  OS->>GIT: fetch head
  OS->>OS: Build on latest tree: JSON Schema, names, refs, collisions, capabilities (18 - D), default harness profile
  OS->>PE: AuthorizeChange(user, nil, worker, flags)
  PE-->>OS: Allowed
  OS->>OS: Codec.Encode -> ConfigMap worker.w (envelope, spec.yaml, change-id)
  OS->>GIT: push commit "create worker/w by sub" (Console-Actor trailer, 05 §8.3)
  GIT-->>OS: ok (sha C1)
  OS-->>API: CommitResult(C1, version)
  API->>API: audit create
  API-)ARGO: request refresh (annotation on Application)
  API-->>UI: 201 state=Committed, ETag, X-ADC-Commit C1
  UI->>API: GET /api/v1/watch (SSE, lifecycle events)
  ARGO->>GIT: fetch C1
  ARGO->>K8S: apply ConfigMap worker.w in adc-objects (VAP: writer, envelope)
  K8S-->>CTRL: watch event (StorageBackend)
  CTRL->>CTRL: decode + re-validate, resolve refs, render prompt per Model, WorkerDesired (+ endpoints via C18)
  CTRL->>K8S: add finalizer runtime-cleanup on worker.w (finalizers only)
  CTRL->>K8S: SSA worker CM, merged AgentTemplates (default template + console fields), Agents w-haiku-low, w-haiku-high, gateway tokens, EgressPolicies (06 §9)
  CTRL->>K8S: inbound HTTPRoutes w-*-inbound (adc-system), keys in adc-gwkeys-<c>
  CTRL->>K8S: regenerate ConfigMap adc-inbound-routes (if inbound Connections)
  K8S-->>IAP: routing table generation n+1
  K8S-->>KAG: Agent objects
  KAG->>KAG: compile revision, start actors
  KAG->>K8S: Agent.status Ready
  K8S-->>CTRL: Agent status, HTTPRoute Accepted
  CTRL->>K8S: status ConfigMap adc-status/worker.w (observedSpecHash, Ready, runtimeAgents[].endpoints)
  K8S-->>API: informer: ArgoCD revision C1 Synced, status ConfigMap Ready
  API-->>UI: SSE StatusEvent Committed -> Syncing -> Synced -> Ready
  UI->>API: GET /api/v1/workers/w/endpoints (E37)
  API-->>UI: internal/external URLs per Runtime Agent (UI-17)
```

Error branches: validation/authorization failures return 422/403 with nothing committed; push
non-ff → Build repeated (≤ 3×); VAP rejection or ArgoCD sync failure → `Error` with ArgoCD's
message; kagent `Accepted=False` → Runtime Agent `Error` with sanitised reason, Worker `Degraded`
(some agents ready) or `Error`.

### 5.2 Admin creates a Connection with a generated webhook secret (UC-2, UC-4)

```mermaid
sequenceDiagram
  autonumber
  actor A as admin
  participant UI
  participant API
  participant CS as Credential Store
  participant K8S as Kubernetes API
  participant ESO
  participant OS as Object Store
  participant GIT as GitOps repo
  participant CTRL as Controller
  participant IAP as Inbound Auth Proxy
  A->>UI: New Connection from connector, enable inbound webhook
  UI->>API: POST /api/v1/connections {inbound, generateWebhookSecret {credentialName}}
  API->>API: authorize create of Connection and Credential (admin), validate both
  API->>CS: Generate(cred managed, expectedVersion 0)
  CS->>K8S: Secret adc-secrets/adc-push-name (value, value-version 1)
  alt remote store
    CS->>K8S: apply PushSecret adc-push-name
    K8S-->>ESO: PushSecret
    ESO->>ESO: push value to secret/ESO provider entry remoteRef.key
  else Kubernetes-backed store
    CS->>K8S: write store Secret directly (I-12)
  end
  CS-->>API: value (in memory), meta
  API->>OS: Mutate: ConfigMaps credential.name (reference only) + connection.c, KnownSecrets=[value]
  OS->>OS: secret scan of outgoing files (FR-132)
  OS->>GIT: push commit (two files, 05 §8.3)
  alt commit fails
    API->>CS: Delete(cred) compensation (managed)
    API-->>UI: 503 or 4xx, nothing committed (UC-2 5a/5c)
  else commit ok
    API->>API: audit create x2 + generateValue (valueVersion 1)
    API-->>UI: 201 Connection + Credential, webhook URL(s) (C18, FR-097), one-time secret
  end
  Note over CTRL,IAP: after sync: CTRL creates ExternalSecret adc-cred-name in adc-system (label webhook-shared-secret);<br/>when a Worker selects the Connection for inbound, CTRL adds routes to adc-inbound-routes;<br/>IAP reloads table and Secret and reports the table hash (Connection WebhookReady)
```

Design note: `POST /api/v1/connections` (and `/gitrepositories`) accepts the write-only request
field `generateWebhookSecret: {credentialName?: string, flags?: Flags}` (default name
`<connection>-webhook`); the API creates the generated Credential and the Connection in one
`Mutation` (two upserts, one commit) as required by `05` §8.3, and audits both creations.
Creating the Credential separately and referencing it via `spec.inbound.sharedSecretRef` remains
possible.

### 5.3 Sync invocation — Withdrawn (2026-12-10)

Withdrawn with C9/C10 and E20 (`00` §13.6). The call path for agent calls is §5.12.

### 5.4 Streaming invocation — Withdrawn (2026-12-10)

Withdrawn. Streaming (`SendStreamingMessage`) is passed through by the Inbound Auth Proxy (§5.12);
the console does not relay streams (`06` GAP-16 withdrawn).

### 5.5 Async invocation with push notification — Withdrawn (2026-12-10)

Withdrawn. Async calls and push notifications are between the caller and kagent through the
proxy path (`06` §7, GAP-11); the console is never a callback target.

### 5.6 Inbound webhook trigger (UC-10) — external system → proxy → agentgateway → kagent

*Rewritten (2026-12-10, ADR-004, `06` §6.4).* The console is not on this path.

```mermaid
sequenceDiagram
  autonumber
  participant GH as External system (GitHub)
  participant EDGE as API Gateway / tunnel + edge Gateway adc-edge
  participant IAP as Inbound Auth Proxy (external listener)
  participant AGWI as agentgateway ingress adc-ingress
  participant KAG as kagent A2A (:8083)
  participant RA as Runtime Agent triage-haiku-low
  GH->>EDGE: POST https://api.example.com/webhooks/github-webhook/triage (X-Hub-Signature-256, X-GitHub-Delivery)
  EDGE->>EDGE: TLS, origin-verify (MVP), rate limit, start/continue trace
  EDGE->>IAP: forward to adc-inbound:8081
  IAP->>IAP: routing table lookup (connection, webhookId), dummy HMAC if unknown
  IAP->>IAP: read raw body (max payload.maxBodyBytes else 413)
  IAP->>IAP: Verify HMAC constant time (value, previous during overlap)
  alt unknown id or Worker has no Runtime Agents
    IAP-->>GH: 404
  else invalid signature
    IAP->>IAP: log, metric, failure bucket per source
    IAP-->>GH: 401
  else duplicate delivery id within window
    IAP-->>GH: 202 {original taskId}
  else valid
    IAP->>IAP: build message (preamble, includeHeaders, body), strip client identity headers
    IAP->>AGWI: POST /agent/triage-haiku-low SendMessage returnImmediately, A2A-Version 1.0, identity JWT sub=webhook:github-webhook, traceparent
    AGWI->>AGWI: HTTPRoute triage-haiku-low-inbound, concurrency limit if set
    AGWI->>KAG: POST /agents/adc-runtime/triage-haiku-low (a2a backend adc-kagent-a2a)
    KAG->>RA: start task (trusted-proxy principal webhook:github-webhook)
    KAG-->>AGWI: task submitted (taskId)
    AGWI-->>IAP: 200 JSON-RPC result
    IAP-->>GH: 202 {taskId, traceId}
  end
```

Results of webhook-triggered runs are visible in kagent and telemetry (UC-15); nothing is
recorded by the console (`06` §6.4).

### 5.7 Egress call from a Runtime Agent through agentgateway

```mermaid
sequenceDiagram
  autonumber
  participant RA as Runtime Agent w-haiku-low
  participant SUB as kagent Substrate egress (EgressPolicy w-haiku-low-egress)
  participant AGW as agentgateway egress Gateway
  participant GH as api.github.com
  RA->>SUB: GET http://adc-egress.adc-egress.svc.cluster.local:8080/c/github-ro/api/repos/acme/app/issues<br/>X-ADC-Gateway-Token: kagent-credential-injected, traceparent
  SUB->>SUB: origin allowed? (only gateway origin) else deny
  SUB->>AGW: replace X-ADC-Gateway-Token with agent token from Secret w-haiku-low-gw-token
  AGW->>AGW: HTTPRoute github-ro-api, rule read: PathPrefix /c/github-ro/api/repos/acme/app + GET
  AGW->>AGW: apiKeyAuthentication (policy github-ro-api-access): token is a key in Secret adc-gwkeys-github-ro?
  alt no route match (path or method)
    AGW-->>RA: 404 route not found (logged as denied)
  else key missing or Worker not attached to Connection
    AGW-->>RA: 401
  else allowed
    AGW->>AGW: remove X-ADC-Gateway-Token, URLRewrite prefix to /repos/acme/app, set Host
    AGW->>AGW: backend.auth inject Authorization Bearer from Secret (ESO-materialised Credential)
    AGW->>GH: GET https://api.github.com/repos/acme/app/issues (TLS, traceparent)
    GH-->>AGW: 200
    AGW-->>RA: 200 (access log: route, code, trace_id)
  end
```

The agent never sees the GitHub token (FR-094) nor any other agent's gateway token. Trace
continuity through the Substrate egress hop is **06 GAP-23**.

### 5.8 Permission-denied flows (UC-12)

*Revised (2026-12-10, `00` §13.5):* the lock on the Worker's lists comes from the **Worker's**
adminRelate (containing object), not from flags on the contained Prompt.

```mermaid
sequenceDiagram
  autonumber
  actor U as user
  participant UI
  participant API
  participant PE as PolicyEngine
  participant OS as Object Store
  U->>UI: open Worker w (adminRelate set, adminEdit unset)
  UI->>API: GET /workers/w, GET /models
  API->>PE: AllowedActions per resource
  API-->>UI: resources + allowedActions (changeContainedLists=false on w, fable not attachable)
  UI-->>U: lock on chain, Models, Connections, GitRepositories; fable greyed out; flag checkboxes disabled; description editable
  U->>API: PUT /workers/w adds Model fable, removes Prompt p, sets adminEdit (crafted request)
  API->>OS: Mutate(Build)
  OS->>PE: AuthorizeChange(before, after)
  PE-->>OS: Denied [adminRelate Worker/w (model +fable), adminRelate Worker/w (chain -p), adminConnect Model/fable, flagsAdminOnly Worker/w]
  OS-->>API: ForbiddenError (nothing committed)
  API->>API: audit deny, adc_authz_denials_total per reason
  API-->>U: 403 problem+json with 4 violations
  U->>API: PUT /workers/w changes only description
  API-->>U: 200 (adminEdit unset; contained lists unchanged)
  U->>API: POST /credentials/db-key/value:reveal (adminEdit set)
  API->>PE: AuthorizeAction(revealValue)
  PE-->>API: Denied credentialValue
  API-->>U: 403 credentialValue (UI shows admin only)
  U->>API: POST /models
  API-->>U: 403 adminOnlyKind
```

### 5.9 Credential rotation (UC-14)

```mermaid
sequenceDiagram
  autonumber
  actor A as admin or permitted user
  participant API
  participant CS as Credential Store
  participant GIT as GitOps repo + ArgoCD
  participant K8S as Kubernetes API
  participant ESO
  participant CTRL as Controller + adapter
  participant AGW as agentgateway
  participant KAG as kagent
  participant IAP as Inbound Auth Proxy
  A->>API: POST /credentials/c/value:rotate {regenerate true, overlapSeconds 86400} If-Match v3
  API->>API: AuthorizeAction(writeValue); not pinned
  API->>CS: Generate(c, expectedVersion 3, keepPrevious 24h)
  CS->>K8S: update push Secret (value, previous, previousUntil, value-version 4)
  CS->>K8S: PushSecret reconciles (remote store)
  ESO->>ESO: push to provider entry (managed: whole entry, existing: named properties only)
  API->>GIT: commit "rotate credential/c by sub" (spec.valueVersion 4)
  API->>API: audit rotateValue v4
  API-->>A: 200 meta v4 + one-time value + link to URL to config on the other end
  GIT-->>K8S: ArgoCD syncs ConfigMap credential.c (valueVersion 4)
  K8S-->>CTRL: valueVersion 4 > status.observedValueVersion 3
  CTRL->>K8S: annotate ExternalSecrets adc-cred-c force-sync (ASM-05)
  ESO->>K8S: update materialised Secrets in adc-egress and adc-system
  K8S-->>AGW: Secret change, new injected credential (06 GAP-20)
  K8S-->>IAP: Secret informer update, accepts value + previous until expiry
  CTRL->>K8S: status ConfigMap credential.c: observedValueVersion 4, materializations refreshed
```

For an `existing` entry rotated in the provider itself (not through the console), the actor uses
E17 "Force refresh" (UC-14 1a); no git change. For a pinned entry (`remoteRef.version`) value
writes are rejected with 409 `valueReadOnly`; rotation means changing the pin (an edit).

### 5.10 Model deletion blocked by references (FR-031)

```mermaid
sequenceDiagram
  autonumber
  actor A as admin
  participant UI
  participant API
  participant OS as Object Store
  participant GIT as GitOps repo
  A->>UI: Delete Model haiku-high
  UI->>API: GET /models/haiku-high/referrers
  API-->>UI: [Worker/triage-bot, Worker/docs-bot]
  UI-->>A: dialog: blocked, lists referencing Workers (UI-15)
  A->>API: DELETE /models/haiku-high If-Match (direct call)
  API->>OS: Mutate(Build)
  OS->>GIT: fetch head
  OS->>OS: Build on latest tree: Referrers(Model/haiku-high) not empty
  OS-->>API: ReferencedError [triage-bot, docs-bot]
  API-->>A: 409 referenced with referrers
  Note over OS,GIT: Concurrent race: a user's Worker save adding haiku-high and the admin's delete<br/>are serialised by the commit transaction, the loser re-runs Build on the new tree and fails (409 or 422)
  Note over GIT: Out-of-band git delete: ArgoCD prunes, but finalizer console.adc.dev/in-use keeps the object ConfigMap<br/>until referrers are gone, status Deleting with reason InUse
```

### 5.11 User views a Runtime Agent's endpoint URLs (UC-18; new 2026-12-10)

```mermaid
sequenceDiagram
  autonumber
  actor U as user
  participant UI
  participant API
  participant OS as Object Store
  participant EPR as Endpoint URL Resolver
  U->>UI: open Worker review
  UI->>API: GET /api/v1/workers/review/endpoints (E37)
  API->>OS: Snapshot + status ConfigMap of worker.review
  API->>EPR: AgentEndpoints(review, m) for each modelRefs entry
  EPR-->>API: internal http://adc-inbound.adc-system.svc.cluster.local:8080/agent/review-haiku-low, external https://api.example.com/agent/review-haiku-low
  API-->>UI: runtimeAgents[] (state, routeAccepted, URLs, card URLs), invocationMode + a2aMethod, webhooks[]
  UI-->>U: copy buttons; "Pending: <reason>" next to non-Ready agents; hint if a base URL is not configured or external agent calls are disabled
```

### 5.12 Caller calls a Runtime Agent endpoint (outside the console; FR-088; new 2026-12-10)

```mermaid
sequenceDiagram
  autonumber
  participant C as In-cluster caller (namespace allowed by NetworkPolicy)
  participant IAP as Inbound Auth Proxy (internal listener :8080)
  participant AGWI as agentgateway ingress adc-ingress
  participant KAG as kagent A2A (:8083)
  participant RA as Runtime Agent review-haiku-low
  C->>IAP: POST http://adc-inbound.adc-system.svc.cluster.local:8080/agent/review-haiku-low<br/>SendStreamingMessage, A2A-Version 1.0, X-ADC-Caller: ci-bot, traceparent
  IAP->>IAP: CallerAuthenticator(internal) -> internal:ci-bot; agent known in routing table?
  alt unknown Runtime Agent
    IAP-->>C: 404
  else known
    IAP->>IAP: strip Authorization, X-User-Id, X-ADC-Caller, Cookie; add identity JWT sub=internal:ci-bot
    IAP->>AGWI: forward unchanged body (streaming, no buffering)
    AGWI->>KAG: /agents/adc-runtime/review-haiku-low (URL rewrite, a2a backend)
    KAG->>RA: execute (session = contextId)
    loop SSE events
      KAG-->>AGWI: status / message / artifact updates
      AGWI-->>IAP: pass-through
      IAP-->>C: pass-through
    end
  end
  Note over C,IAP: External callers on the external base URL get 401 externalAgentAuthNotConfigured<br/>while inboundProxy.external.agentCalls.enabled=false (Q-31, D-Q-21)
```

### 5.13 Inference call with reasoning effort through the per-Model LLM route (FR-054; new 2026-12-10)

```mermaid
sequenceDiagram
  autonumber
  participant RA as Runtime Agent (kagent harness)
  participant AGW as agentgateway egress, listener llm :8081
  participant LLM as api.anthropic.com
  RA->>AGW: POST /m/haiku-low/v1/messages, x-api-key = per-Model gateway key (injected by kagent from adc-llmkey-haiku-low)
  AGW->>AGW: HTTPRoute adc-llm-haiku-low; apiKeyAuthentication on x-api-key (06 V-16)
  alt runtime.kagent.reasoning.enabled = true
    AGW->>AGW: override thinking {type adaptive}; CEL merge output_config.effort = low (06 V-18)
  else disabled (default until 06 GAP-01 is closed)
    AGW->>AGW: no body change; Model reports SettingsApplied=False ReasoningDisabledByPlatform
  end
  AGW->>AGW: backend.auth: replace x-api-key with provider key (adc-egress only)
  AGW->>LLM: POST /v1/messages (TLS, traceparent)
  LLM-->>AGW: response
  AGW-->>RA: response (LLM metrics: tokens per route = per Model, 06 GAP-21)
```

---

## 6. Consistency model

### 6.1 Sources of truth and read-your-writes

| Data | Source of truth | Read path | Staleness bound |
|---|---|---|---|
| Object spec, flags, associations | GitOps repo branch head (ConfigMap manifests) | API snapshot (C4, `ObjectCodec.Decode`) | ≤ fetch interval (30 s) or immediate after own write / push hook |
| Lifecycle state, conditions, Runtime Agent readiness, endpoint route acceptance | computed: git + ArgoCD Application + live object ConfigMap + **status ConfigMap** in `adc-status` | StorageBackend + StatusStore + ArgoStatusReader informers | seconds |
| Credential values | secret/ESO provider entry (managed or existing) | CredentialStore (reveal via short-lived ExternalSecret) | ESO sync of the reveal ExternalSecret (forced); console writes visible to consumers after `force-sync` / `refreshInterval` |
| Invocation state/results | **Withdrawn (2026-12-10)** — not console data; held by the runtime, reachable by callers through the proxy | — | — |
| Inbound Auth Proxy routing table | derived from git state by C7 (ConfigMap `adc-inbound-routes`) | proxy informer | seconds after controller reconcile |
| Endpoint URLs | Helm values + console names (C18, pure) | API / status | restart for Helm changes |
| Configuration | Helm values | process start | restart |

**Read-your-writes guarantee:** after a 2xx mutation response carrying `X-ADC-Commit: C`, any
subsequent read that sends `X-ADC-Min-Commit: C` observes the mutation (spec, flags, version)
on any replica, or fails with 503/504 after 2 s. The same replica guarantees it without the
header (snapshot advanced before responding). It does **not** guarantee cluster/runtime state:
that is surfaced as lifecycle state.

**Lifecycle-state algorithm** (FR-134, `05` §2.4, per object `o`, evaluated in order):

1. `o` absent in git snapshot but its object ConfigMap exists → `Deleting` (or `Error` with
   reason `InUse` if the `console.adc.dev/in-use` finalizer blocks deletion for > 5 min).
2. Manifest in git undecodable → `Error/EnvelopeInvalid | UnsupportedSchemaVersion | InvalidSpec`.
3. Let `Cg` = last commit touching `o`'s file. If ArgoCD `SyncRevision` is not `Cg` and not a
   descendant of `Cg` (ancestry checked in the local clone) → `Committed` (ArgoCD has not seen
   it) — unless ArgoCD `OperationPhase=Running`, then `Syncing`.
4. ArgoCD has seen it but the object ConfigMap is missing, its `console.adc.dev/change-id`
   annotation ≠ the change-id in git, or ArgoCD per-resource status is `OutOfSync` → `Syncing`;
   if the last ArgoCD operation for that revision `Failed`/`Error` (e.g. VAP rejection) → `Error`
   with ArgoCD's message.
5. Status ConfigMap absent, its `object-uid` ≠ the live object's UID, `observedChangeId` ≠
   change-id, or `observedSpecHash` ≠ `sha256(spec.yaml)` of the live object (controller not done)
   → `Syncing`; all equal and `Ready` condition `Unknown` → `Synced`.
6. Conditions: `Ready=True` → `Ready`; `Ready=False` with a reason in the "partial" set
   (`SomeRuntimeAgentsNotReady`, `SettingsPartiallyApplied`, `ReasoningDisabledByPlatform`) →
   `Degraded`; `Ready=False` otherwise → `Error`; Worker with `NoModels` → `Synced` (never `Ready`).
7. Informer cache unsynced or stale > 60 s → `Unknown`.
8. `Committed` or `Syncing` for longer than `gitops.syncTimeout` (default 10 min, proposed) →
   `Error`, reason `SyncTimeout` (the state returns to normal once ArgoCD catches up).

The change-id annotation (UUIDv7 per mutation) is written by the API into every manifest it
commits; manifests edited out-of-band without a new change-id are detected through
`observedSpecHash` (step 5) and ArgoCD's per-resource sync status (step 4).

### 6.2 Write concurrency and conflict handling

* **Object-level optimistic concurrency** (FR-034, Q-16): `If-Match` carries the git blob SHA of
  the object's manifest. Inside the commit transaction the precondition is checked against the
  **latest fetched tree**, not the request's snapshot: mismatch → 409 `conflict` with
  `currentVersion` (409 also when internal non-fast-forward retries are exhausted); the UI offers
  reload/diff (UI-14).
* **Cross-object invariants** (references exist, contained objects' adminConnect, containers'
  adminRelate, Runtime Agent name collisions, webhook ID uniqueness, deletion-while-contained,
  harness profile) are re-validated by re-running `Build` (validation + PolicyEngine) on every tree
  the transaction tries to commit onto. Within one replica a mutex serialises transactions; across
  replicas (and against out-of-band pushes) git's non-fast-forward rejection forces a refetch and
  re-run. This makes console mutations **serialisable** with respect to each other.
* **Out-of-band commits** (humans pushing to the GitOps repo) are not authorised by the console
  (§7.6 threat T-07); the VAP checks only envelope and writer (ArgoCD), the controller re-validates
  the spec (`Valid=False`), and the optional webhook can reject invalid specs at sync time. Branch
  protection should restrict pushes to the console bot (D-Q-04).
* **Status** has a single writer (the C6 leader) per object; status ConfigMaps are never written
  by the API, ArgoCD or the proxy, so there is no write conflict between spec and status (ADR-001).
* **Credential values** have their own version (`valueVersion`) with optimistic concurrency on
  the push Secret; value and metadata are therefore independently versioned. For `existing` entries
  changed directly in the provider, the console's `valueVersion` does not change; ESO refresh
  propagates the provider value (no conflict detection against out-of-console writes — documented,
  `06` GAP-29).

### 6.3 Drift detection and repair

| Drift | Detection | Repair |
|---|---|---|
| Object ConfigMap edited in cluster (kubectl) | VAP denies non-ArgoCD writers (C8); break-glass edits show as ArgoCD OutOfSync | ArgoCD `selfHeal: true` on the `adc-objects` Application |
| Status ConfigMap edited or deleted | controller informer on `adc-status` | rewritten on next reconcile (status is derived) |
| Runtime object edited/deleted (Agent, ModelConfig, HTTPRoute, routing table, …) | controller watches on owned objects (`SetupWatches`) | re-apply via server-side apply (force) on next reconcile; periodic resync 10 min |
| Default AgentTemplate / Harness profile changed by Helm upgrade | watch on Helm-rendered templates (`06` §3.6.1) | regenerate dependent AgentTemplates (new kagent revision, no Agent recreation) |
| Runtime object orphaned (no console source) | periodic sweep by label `managed-by=adc-runtime-adapter` + owner (`console.adc.dev/owner-kind`/`owner-name`) not found (`06` §1.4) | delete after 10 min grace |
| Status ConfigMap orphaned | sweep by `object-uid` (`05` §2.4) | delete |
| Push Secret orphaned / reveal objects left behind | sweep (push Secret without Credential older than 10 min; reveal ExternalSecret/Secret older than 5 min) | delete |
| Git snapshot behind remote | snapshot age metric; push hook | fetch |
| Proxy runs an old routing table | proxy-reported table hash ≠ latest generated | Connection `WebhookReady=False`; proxy reload on informer event; alert |
| Runtime reality vs status (e.g. Agent crash) | kagent `Agent.status` conditions | status only; no console action |

### 6.4 Degraded-mode matrix

| Dependency down | Reads (UI/API) | Mutations | Agent calls & webhooks (proxy path) | Runtime Agents |
|---|---|---|---|---|
| Git server | served from last snapshot, header `X-ADC-Snapshot-Age`, banner | 503 `gitUnavailable` (no queueing) | unaffected | unaffected |
| ArgoCD | normal; objects stay `Committed`, E28 shows "ArgoCD not reconciling since …" | succeed (git), not applied — **no direct-apply fallback** (would break the single source of truth) | unaffected | unaffected |
| Kubernetes API (target) | specs OK, state `Unknown` | commit succeeds; Credential value ops 503 | proxy keeps its loaded table; runtime-dependent | runtime-dependent |
| secret/ESO provider | normal | Credential value ops and reveals 503; Credential create with value 503 (managed: nothing committed) | unaffected (cached Secrets) until refresh fails | unaffected until refresh |
| IdP | existing sessions continue to expiry; new logins fail | as reads | unaffected | unaffected |
| kagent | normal, Runtime Agents `Unknown/Error` | succeed, runtime apply retried | 503 from proxy (`Retry-After`) | — |
| adc-controller | normal; objects stay `Synced` (not `Ready`); routing table frozen | succeed; with the optional webhook enabled, ArgoCD sync fails & retries | unaffected (last table) | unaffected |
| Status namespace `adc-status` / status writes (namespace missing, RBAC denied, `PutStatus` failing; new 2026-12-10, `07` I-35) | normal; objects whose status is absent or stale show `Syncing` (§6.1 step 5), `Unknown` if the status informer is unsynced (step 7), eventually `Error/SyncTimeout` (step 8) | succeed; **runtime apply continues** — status writes are not a precondition for C7; metric `adc_status_writes_total{outcome="error"}`, controller warning event, alert | unaffected | unaffected; once writes succeed again all statuses are rewritten within one resync |
| adc-console | — | — | unaffected (NFR-031) | unaffected |
| Inbound Auth Proxy (C17) | normal; Connections `WebhookReady=Unknown` | succeed | **all agent calls and webhooks fail** (503 at the edge) — R-14 | unaffected (running tasks continue) |
| agentgateway ingress `adc-ingress` | normal | succeed | 503 from proxy | unaffected |
| agentgateway egress (`adc-egress`) | normal | succeed | calls reach agents, but inference (LLM routes) and Connection egress fail | degraded (no model, no egress) |
| OTel Collector | unaffected (exporters drop after bounded queue, metric `otelcol_exporter_send_failed`) | unaffected | unaffected | unaffected |

---

## 7. Security design

### 7.1 Authentication flow

```mermaid
sequenceDiagram
  autonumber
  participant B as Browser
  participant API as Console API (BFF)
  participant IDP as IdP
  B->>API: GET /adc/ (no session)
  API-->>B: SPA, then GET /api/v1/me returns 401
  B->>API: GET /adc/auth/login?returnTo=/workers
  API-->>B: 302 IdP authorize (code, PKCE S256, state, nonce) + __Host-adc-login cookie
  B->>IDP: authenticate (MFA per IdP policy)
  IDP-->>B: 302 /adc/auth/callback?code&state
  B->>API: callback
  API->>IDP: token request (code, verifier, client secret from secret/ESO)
  IDP-->>API: ID token (+ access token)
  API->>API: verify signature (JWKS), iss, aud, exp, nonce, read sub + groups claim
  API->>API: role = admin if adminGroup in groups else user, audit login
  API-->>B: 302 returnTo + __Host-adc-session (encrypted, HttpOnly, Secure, SameSite=Lax)
```

* Session cookie content (AES-GCM encrypted with the session keyset): `sub`, `iss`, display
  name, role, `iat`, `exp`, session id. No IdP tokens are stored (no downstream calls on the
  user's behalf are needed). TTL 8 h absolute, idle 1 h (proposed).
* Bearer tokens for automation: JWT access tokens from the same IdP, audience
  `auth.oidc.apiAudience`; role from the same groups claim.
* kagent-facing identity: **not a console concern** since 2026-12-10 — the console never calls
  kagent; the Inbound Auth Proxy (C17) produces the identity JWT for kagent `trusted-proxy` mode
  (`06` §6.3). *(The former console-minted JWT of §3.10 is withdrawn.)*

### 7.2 Authorization enforcement points

| Point | What is enforced | Why here |
|---|---|---|
| API mutation pipeline (C2 → PolicyEngine) | Every row of the `02` §5 matrix: adminOnlyKind, adminEdit, **container's adminRelate**, contained object's adminConnect on add, flagsAdminOnly, credentialValue, harnessOverrideAdminOnly (FR-010…FR-023, DM-INV-27) | Only place where the human principal is known (FR-005). |
| API read path | Credential values excluded from all responses except E16 | FR-013, FR-016 |
| Commit transaction | Re-evaluation against latest tree (TOCTOU) | UC-7 7a |
| Admission (C8) | VAP on ConfigMaps in `adc-objects`: only ArgoCD SA (and break-glass group) may write; controller may change finalizers only; envelope; kind immutability; optional webhook: JSON Schema + collision check | Protects against out-of-band writers; cannot know the human author. |
| Kubernetes RBAC | Least-privilege SAs (§7.5); users have no direct RBAC on `adc-objects`, `adc-status`, Secrets, kagent kinds. ConfigMap storage gives no per-kind RBAC (ADR-001 consequence) — acceptable because only ArgoCD writes | Prevents bypassing the console. |
| Inbound Auth Proxy (C17) | Webhook shared-secret verification per Connection (FR-095, FR-098); caller authentication per listener (Q-31: external agent calls rejected until decided; internal callers from allowed namespaces); strips client identity headers; forwards one identity JWT | `00` §13.6; agentgateway has no HMAC verification (ADR-004). |
| agentgateway ingress `adc-ingress` | Only routes for existing Runtime Agents; per-agent concurrency limits | ADR-004, `06` §6.2 |
| agentgateway egress | Deny-by-default routes; per-agent gateway token checked against the Connection's key Secret `adc-gwkeys-<c>`; credential injection; per-Model gateway key on LLM routes | FR-091…FR-094, NFR-003, FR-053 |
| kagent EgressPolicy | Runtime Agent can reach only the egress gateway origin (+ model origin derived by kagent, 06 GAP-17) | ADR-003 |
| NetworkPolicies | kagent A2A port 8083 reachable only from `adc-ingress`; `adc-ingress` reachable only from `adc-inbound-proxy`; proxy external port only from `adc-edge`; proxy internal port only from allowed caller namespaces; metrics ports not exposed via ingress; egress namespace reachable only from the runtime namespace | Compensates unverified-signature trusted-proxy JWTs (06 GAP-18, `06` I-06-13) |

### 7.3 Secrets handling

* Values live only in secret/ESO: provider entries (managed or existing), push Secrets in
  `adc-secrets` (+ PushSecret), short-lived reveal Secrets in `adc-secrets` (deleted after read),
  ESO-materialised copies in `adc-runtime` (gateway tokens, per-Model gateway keys), `adc-egress`
  (Connection credentials, provider inference keys, gateway keys) and `adc-system` (webhook shared
  secrets, read by C17) (ADR-005, `06` §1.1). Git holds the Credential ConfigMap (reference only) —
  enforced by the logical schema (no value field), the API, and the commit secret scan (FR-132,
  DM-INV-25).
* In-process: values are `[]byte`, zeroed after use where practical; never logged (slog
  `LogValuer` redaction for types `SecretValue`), never attached to spans, never in error
  messages; HTTP access logs exclude request bodies for `/credentials/*/value*`; the proxy never
  logs webhook bodies or signature headers.
* Console's own secrets (all via ExternalSecret or pre-created Secret, never in values):
  target-cluster credential, GitOps git token, GitOps push-hook HMAC secret, cloud credential,
  OIDC client secret, session keyset, optional webhook TLS. Proxy secret: identity-JWT signing key
  (`inboundProxy.identity.signingKey`). *(Withdrawn 2026-12-10: invocation/push signing key.)*
* Browser: revealed values only in memory, masked by default, auto-hide after 30 s, copy-to-
  clipboard button; no localStorage/sessionStorage (NFR-001).

### 7.4 Gateway token and gateway key lifecycle (ADR-003, `06` §2.4, §3.2)

| Phase | Action |
|---|---|
| Create | On first reconcile of a Runtime Agent that has outbound Connections/GitRepositories: 32 random bytes written via the CredentialStore library (`WriteSystemValue`) to `<secrets.remoteKeyPrefix>gateway-tokens/<agent>` (property `token`); ExternalSecret `<agent>-gw-token` (`adc-runtime`) materialises it; EgressPolicy `<agent>-egress` injects header `X-ADC-Gateway-Token` from it; key `<agent>` is added to ExternalSecret `adc-gwkeys-<c>` (`adc-egress`) for every attached Connection/GitRepository. Hashed `sha256:` keys if supported (06 GAP-07/V-5). |
| Per-Model gateway key | On first use of a Model by a Runtime Agent: random key at `<prefix>gateway-keys/models/<m>`, materialised as `adc-llmkey-<m>` in `adc-runtime` (kagent `apiKeySecret`) and `adc-egress` (LLM route `apiKeyAuthentication`); rotated like gateway tokens; deleted when no Runtime Agent uses the Model. |
| Attach/detach Connection | Add/remove key `<agent>` in `adc-gwkeys-<c>` only (token unchanged); effective after ESO refresh and gateway config push. |
| Rotate | Every `runtime.kagent.gatewayToken.rotationPeriod` (default 30 d) or on demand: write the new token, then bump `force-sync` on `<agent>-gw-token` and every `adc-gwkeys-<c>` containing `<agent>`. A short window where gateway and agent disagree is possible (401, retried by the agent); grace option `gracePeriod` (default 10 min) keeps the previous token as key `<agent>.prev`. |
| Delete | Runtime Agent removed → delete ExternalSecret `<agent>-gw-token`, EgressPolicy `<agent>-egress`, its keys in `adc-gwkeys-*`, then the secret/ESO entry (finalizer `console.adc.dev/runtime-cleanup`, `06` §1.4). |
| Compromise response | Admin action "Revoke gateway tokens" for a Worker = immediate rotate with `gracePeriod: 0` (D-Q-14 API surface). |

### 7.5 Service accounts and RBAC (least privilege, NFR-006)

*Rewritten (2026-12-10) for ConfigMap storage and the Inbound Auth Proxy.*
Restrictions marked "enforced by VAP" below are the guard policies specified in `05` §2.5
("Additional guard policies": `adc-console-secrets`, `adc-controller-secrets`,
`adc-controller-system`, `adc-console-argo-refresh`, `adc-status-writer`; `07` I-44).

| SA | Namespace | Permissions |
|---|---|---|
| `adc-console` | `adc-system` | get/list/watch `configmaps` in `adc-objects` and `adc-status` (read-only; no write — spec reaches the cluster only via git/ArgoCD); get/create/update/delete `secrets`, `pushsecrets`, `externalsecrets` in `adc-secrets` (push and reveal objects; VAP restricts to names `adc-push-*`/`adc-reveal-*`); get/list/watch kagent `AgentTemplate`/`Harness` in `adc-runtime` (E38, read-only); get/list/watch + patch (annotation only, enforced by VAP) ArgoCD `applications/adc-objects`; no other access to runtime namespaces. |
| `adc-controller` | `adc-system` | get/list/watch `configmaps` in `adc-objects` + update (finalizers only, enforced by VAP rule 2, `05` §2.5); full on `configmaps` in `adc-status`; full on kagent kinds, ConfigMaps, ExternalSecrets in `adc-runtime`; full on Gateway API + agentgateway kinds, ExternalSecrets in `adc-egress`; in `adc-system`: HTTPRoutes and AgentgatewayPolicies labelled `managed-by=adc-runtime-adapter`, ConfigMap `adc-inbound-routes`, ExternalSecrets (label enforced by VAP); get/create/update/delete `secrets` and `pushsecrets` in `adc-secrets` for gateway tokens/keys (label `console.adc.dev/type=gateway-token|gateway-key`, enforced by VAP); `validatingwebhookconfigurations` only if the optional webhook is enabled (cert injection); leases. |
| `adc-inbound-proxy` | `adc-system` | get/list/watch `configmaps` with `resourceNames: [adc-inbound-routes]`; get/list/watch `secrets` in `adc-system` (label-selected informer `console.adc.dev/type=webhook-shared-secret`; RBAC cannot filter by label, so a VAP/namespace split is a hardening option, D-Q-19). Nothing else. |
| ArgoCD app controller | `argocd` | write `configmaps` in `adc-objects` only (AppProject `adc` restricts destination namespace to `adc-objects` and kinds to `ConfigMap`). |
| *(withdrawn)* `adc-webhook-receiver` | — | Withdrawn (2026-12-10) with C11. |

### 7.6 Threat model (STRIDE-lite)

| ID | Threat (category) | Asset / entry point | Mitigations | Residual |
|---|---|---|---|---|
| T-01 | User forges a crafted API request to attach an adminConnect Model or change a Worker's lists under adminRelate (E, T) | API | Server-side PolicyEngine on full before/after diff (contains rules); re-check in commit transaction; 403 + audit + metric | Low |
| T-02 | Session theft / CSRF (S) | Browser session | `__Host-` cookie, HttpOnly, Secure, SameSite=Lax, CSRF header, short TTL, CSP `default-src 'self'` | Low |
| T-03 | Secret value leaks to git (I) | GitOps repo | No value fields in the logical schema; API refuses commits with value-looking data keys (single `spec.yaml`); commit secret scan of known values; PushSecret direction reviewed | Low |
| T-04 | Secret value leaks via logs/traces (I) | Telemetry | Redaction hooks; no body logging on sensitive routes or in the proxy; collector `attributes/delete` + `transform` scrubbing processors; content capture truncated/off (FR-155) | Medium (agent-produced content may contain secrets the agent fetched) |
| T-05 | Runtime Agent exfiltrates data to arbitrary hosts (I) | Egress | kagent EgressPolicy allows only gateway origins; gateway deny-by-default routes per path/method | Medium (06 GAP-17 model origin; allowed APIs themselves can be abused) |
| T-06 | Agent A uses Connection of Worker B (E) | agentgateway | Per-agent gateway token + per-Connection key Secret; token injected outside the agent; header stripped upstream | Medium until 06 GAP-07/V-4 verified; later Istio ambient `source.identity` |
| T-07 | Out-of-band git commit bypasses console authorization (E, R) | GitOps repo | Branch protection (only console bot may push, D-Q-04); VAP envelope/writer checks; controller `Valid=False`; optional schema webhook; commit audit via git history; ArgoCD AppProject restrictions | Medium (git admins are de facto admins; ConfigMaps have no server-side schema, 06 GAP-32) |
| T-08 | Forged webhook triggers agent (S) | Proxy P1 | HMAC-SHA256 / token, constant time, optional replay window, dedupe, rate-limited failures, size limit; 404-vs-401 disclosure accepted (`00` §13.10) | Low |
| T-09 | Prompt injection via webhook payload or agent-call input (T, E) | Runtime Agent | Payload passed as data, labelled untrusted in the generated message/prompt section; least-privilege egress limits blast radius | High inherent (LLM) — documented |
| T-10 | Forged identity to kagent A2A (S) | kagent :8083 | NetworkPolicy: 8083 only from `adc-ingress`, `adc-ingress` only from the proxy; proxy strips client identity headers and sets its own JWT (06 GAP-18, V-9) | Medium |
| T-11 | Forged push callback | — | **Withdrawn (2026-12-10)** — the console receives no push callbacks. | — |
| T-12 | Elevation via the console's own credentials (E) | cluster/git/cloud creds | Separate SAs with least privilege; creds only via secret/ESO; no user-supplied kubeconfig paths | Low |
| T-13 | DoS: agent-call / webhook flood, large prompts (D) | Proxy, kagent, API | Edge rate limits, proxy failure buckets, agentgateway per-route concurrency limits, size limits (webhook body, 256 KiB prompt), API mutation rate limits | Medium |
| T-14 | Repudiation of changes/reveals (R) | Audit | Audit events for all FR-160 actions, git trailer `Console-Actor`, trace ids, Loki retention ≥ 90 d (Q-18); agent calls attributed by proxy logs (Q-31) | Low |
| T-15 | Admin role spoofing via IdP claim manipulation (S, E) | OIDC | Signature/iss/aud/nonce validation; groups claim name configured; admin group membership managed in IdP | Low |
| T-16 | Public reachability of EC2 kind cluster bypassing API Gateway (S) | MVP ingress | Security group allows 443 only; origin-verify header injected by API Gateway and required by the edge listener (D-Q-15) | Medium |
| T-17 | Proxy bypass: in-cluster workload calls `adc-ingress` or kagent directly with a self-made identity JWT (S, E) | `adc-ingress`, kagent :8083 | NetworkPolicies (§7.2); later `jwtAuthentication` on `adc-ingress` validating the proxy-signed JWT (`06` §6.3) | Medium (NetworkPolicy enforcement depends on the CNI; kind default CNI does not enforce — ASM-14) |
| T-18 | Unauthenticated internal callers via the internal base URL (S) | Proxy internal listener | Namespace allow-list by NetworkPolicy; caller header is *asserted*, not verified (Q-31 proposal); every call logged with caller identity | Medium until an internal auth scheme is decided (D-Q-20) |
| T-19 | Plaintext reveal copy readable in `adc-secrets` (I) | Reveal Secret | Created on demand, deleted after read, sweep after 5 min; `adc-secrets` access limited to `adc-console`/`adc-controller` SAs | Medium (`06` GAP-29, DM-Q-16) |
| T-20 | Console overwrites a platform-managed existing provider entry (T) | secret/ESO | Admin-only by default (adminEdit); create-time overwrite requires `overwriteExisting: true`; PushSecret limited to named properties, never delete (`06` V-23); audited | Medium (D-Q-24) |
| T-21 | Malicious or broken default AgentTemplate (MCP tools/Skills) affects every Runtime Agent (T, E) | Helm values / platform | Templates only via Helm (platform admins); not editable in the console (`00` §13.2); tool egress still deny-by-default except kagent-derived MCP URLs (`06` GAP-28) | Medium |

---

## 8. Observability design

*Revised (2026-12-10, ADR-009):* the console is no longer on the agent-call path; agent-call
traces start at the Inbound Auth Proxy. Console API requests have their own traces (FR-151).
Invocation telemetry of the console (spans `adc.invoke`, metrics `adc_invocations_*`,
`adc_a2a_*`, push-callback spans) is **withdrawn**.

### 8.1 Trace propagation path

```mermaid
flowchart LR
  B["Browser (optional OTel web)"] -->|traceparent| EDGE1["agentgateway edge span"]
  EDGE1 --> API["adc-console: HTTP server span → adc.api.mutation"]
  API -. "commit change-id / trace id in commit trailer" .-> CTRL["adc-controller: adc.reconcile"]
  EXT["External webhook sender / A2A caller"] --> EDGE2["agentgateway edge span"] --> IAP["adc-inbound-proxy: adc.inbound.webhook | adc.inbound.agent_call"]
  INT["In-cluster caller"] -->|traceparent optional| IAP
  IAP -->|traceparent + baggage| AGWI["agentgateway ingress adc-ingress span"]
  AGWI --> KAG["kagent: invoke_agent → chat / execute_tool spans"]
  KAG -->|traceparent (06 GAP-23 via Substrate egress)| AGWE["agentgateway egress: Connection route span"]
  AGWE -->|traceparent| ORIG["External origin"]
  KAG -->|traceparent| AGWL["agentgateway egress: LLM route span (adc-llm-<m>)"]
  AGWL --> LLM["Inference endpoint"]
```

* W3C `tracecontext` + `baggage` everywhere (`OTEL_PROPAGATORS=tracecontext,baggage`; kagent
  supports baggage via env, research §7). Baggage keys set by the proxy: `adc.worker`,
  `adc.model`, `adc.runtime_agent`, `adc.connection` (webhooks) (non-sensitive only).
* Console mutation traces are linked to the controller's reconcile spans through the
  `Console-Trace-Id` commit trailer / `change-id` annotation (span link created by C6 when it
  observes the change-id), not by propagation (ArgoCD sits in between).
* agentgateway edge/ingress/egress tracing: `AgentgatewayPolicy.spec.frontend.tracing` targeting
  the Gateways, OTLP gRPC to the collector (research §7); `clientSampling` honours incoming parent.

### 8.2 Required span attributes

| Attribute | Set by | Value | Notes |
|---|---|---|---|
| `adc.worker` | proxy, controller | Worker name | |
| `adc.model` | proxy, controller | Model name | |
| `adc.runtime_agent` | proxy, controller | `<worker>-<model>` | kagent spans carry the agent name (assumed `gen_ai.agent.name`, 06 GAP-24) |
| `adc.connection` | proxy (webhooks); agentgateway route name `<c>-<o>` (egress) | Connection name | egress: derived from route name in collector `transform` (06 GAP-25) |
| `adc.inbound.kind` | proxy | `webhook` / `agent_call` | replaces the withdrawn `adc.trigger` |
| `adc.inbound.listener` | proxy | `internal` / `external` | Q-31 |
| `adc.invocation_id`, `adc.invocation.mode` | — | **Withdrawn (2026-12-10)** | runtime task ids (`a2a.task.id`) are used instead |
| `enduser.pseudo_id` | console API (console users); proxy (internal callers) | `HMAC-SHA256(telemetry pepper, subject)` truncated to 16 hex chars | never the raw subject in spans/metrics (audit logs carry the raw IdP subject) |
| `a2a.task.id`, `gen_ai.conversation.id` | proxy (from responses when visible), kagent | task id, context id | kagent emits these (research §7) |
| `adc.kind`, `adc.name`, `adc.commit.sha`, `adc.change_id` | API mutations, controller | object ref, commit, change-id | |
| `adc.authz.allowed`, `adc.authz.reasons` | PolicyEngine span | bool, list | |
| `http.*`, `url.path`, `server.address` | all HTTP spans | semconv | `url.query` dropped |

### 8.3 Metrics (MVP list, FR-153)

| Metric | Type | Labels | Source |
|---|---|---|---|
| `adc_invocations_total`, `adc_invocation_duration_seconds`, `adc_invocation_ttfb_seconds`, `adc_invocations_inflight`, `adc_a2a_requests_total` / `_duration_seconds` | — | — | **Withdrawn (2026-12-10)** (C9/C10) |
| `adc_inbound_requests_total` | counter | listener, kind (webhook/agent_call), runtime_agent, outcome | C17 — agent calls by Worker/Runtime Agent/outcome (FR-153) |
| `adc_inbound_request_duration_seconds` | histogram | listener, kind | C17 (NFR-044 for webhooks) |
| `adc_inbound_stream_ttfb_seconds` | histogram | runtime_agent | C17 (streaming first byte) |
| `adc_inbound_routes_generation` | gauge | — | C17 (compare with controller's generated generation) |
| `gen_ai.client.token.usage` (kagent) / agentgateway LLM metrics per route `adc-llm-<m>` | counter | model, runtime_agent, direction(in/out) | kagent GenAI metrics if emitted, or agentgateway LLM metrics now that all inference passes the LLM route (06 GAP-21) |
| `agentgateway_*` request metrics | counter/histogram | route (→ connection), status | agentgateway `:15020/metrics` (research §7); `adc_egress_requests_total{connection,outcome}` via collector relabel (allowed = 2xx–4xx not 401/403/404-route; denied = 401/403/route-not-found) |
| `adc_webhook_requests_total` | counter | connection, outcome | C17 |
| `adc_authz_denials_total` | counter | kind, action, reason | C2 |
| `adc_gitops_commit_duration_seconds` | histogram | — | C4 (NFR-041) |
| `adc_gitops_commit_to_synced_seconds` | histogram | kind | C4 (NFR-042) |
| `adc_gitops_snapshot_age_seconds` | gauge | — | C4 |
| `adc_objects` | gauge | kind, state | C6 |
| `adc_runtime_agents` | gauge | state | C6 |
| `adc_reconcile_total` / `_duration_seconds` | counter / histogram | kind, result | C6 |
| `adc_status_writes_total` | counter | kind, outcome | C6 |
| `adc_credential_ops_total` | counter | op, source_type, outcome | C5 |
| `adc_credential_reveals_total` | counter | role | C2 |
| `adc_http_requests_total` / `_duration_seconds` | counter / histogram | route, method, code | C2 |
| `adc_audit_write_failures_total` | counter | — | C14 |

Cardinality rule: labels never contain IdP subjects, caller identities, task ids or free text.
Worker/runtime_agent labels are bounded by the number of objects (≤ 500, NFR-040).

### 8.4 Log schema

#### 8.4.1 Operational logs (all console components and the proxy; JSON, one line)

```json
{"ts":"2026-12-09T21:40:00.123Z","level":"info","service":"adc-console","component":"api",
 "msg":"mutation committed","trace_id":"4bf9…","span_id":"00f0…",
 "route":"/api/v1/workers/{name}","method":"PUT","status":200,"duration_ms":412,
 "subject_hash":"9f2c1a7d3b6e4f01","role":"user","kind":"Worker","name":"triage-bot",
 "commit_sha":"a1b2c3d","change_id":"0193aa2c-…"}
```

Required fields: `ts`, `level`, `service`, `component`, `msg`, `trace_id`, `span_id`; contextual:
`worker`, `model`, `runtime_agent`, `connection`, `subject_hash`, `kind`, `name`, `commit_sha`,
`change_id`, `problem_code`; proxy: `listener`, `caller_hash`, `webhook_id`, `delivery_id`,
`a2a_task_id`, `outcome` (FR-152; the former `invocation_id` field is withdrawn). Loki labels (low
cardinality only): `service`, `namespace`, `level`, `stream` (`app` | `audit` | `access`).

#### 8.4.2 Audit events

```json
{"ts":"…","level":"info","log.type":"audit","event_id":"01JF…","service":"adc-console",
 "actor":"<idp-subject>","actor_role":"admin","action":"revealValue","kind":"Credential",
 "name":"gh-actions-webhook","outcome":"success","reasons":[],"trace_id":"…",
 "commit_sha":null,"details":{"valueVersion":"4","source":"managed"}}
```

Collector routes `log.type=audit` to Loki stream `{stream="audit"}` (Q-18); retention ≥ 90 d.
Agent calls and webhook deliveries are **not** console audit events (FR-160); the proxy's access
logs (`stream=access`) record them with caller identity (Q-31).

### 8.5 Dashboards and alerts (MVP)

Dashboards (Grafana JSON shipped in the chart under `observability.dashboards.enabled`):

1. **Console overview:** request rate/error/latency per route, mutations by kind/outcome,
   authz denials by reason, sessions, GitOps commit latency and commit→synced latency, snapshot age,
   objects by state.
2. **Workers & agent calls** (*renamed from "Workers & invocations"*): agent calls by
   Worker/Runtime Agent/listener/outcome and latency from the proxy, TTFB for streams, token usage
   by Model (LLM routes), Runtime Agents by state; links to traces filtered by Runtime Agent
   (UC-15).
3. **Inbound, egress & webhooks:** proxy requests by kind/outcome, routing-table generation lag,
   egress requests by Connection and outcome (allowed/denied), upstream status codes, webhook
   requests by Connection/outcome, verification failures.
4. **Controller:** reconcile rate/errors/duration, status writes, adapter apply errors by
   sub-reconciler, ExternalSecret/PushSecret sync failures.

Alerts (PrometheusRule-compatible, evaluated by the platform's ruler — Thanos Ruler assumed,
ASM-06):

| Alert | Expression (sketch) | Severity |
|---|---|---|
| `ADCApiErrorRateHigh` | 5xx ratio on `adc_http_requests_total` > 5 % for 10 m | warning |
| `ADCGitOpsUnavailable` | `increase(adc_gitops_commits_total{outcome="unavailable"}[5m]) > 0` or snapshot age > 300 s | critical |
| `ADCSyncLagHigh` | p95 `adc_gitops_commit_to_synced_seconds` > 120 s for 15 m (NFR-042) | warning |
| `ADCObjectsInError` | `adc_objects{state="Error"} > 0` for 15 m | warning |
| `ADCRuntimeAgentsNotReady` | `adc_runtime_agents{state!="Ready"} > 0` for 15 m | warning |
| `ADCInboundProxyDown` | no `up` for adc-inbound-proxy for 2 m | critical |
| `ADCInboundRoutesStale` | proxy `adc_inbound_routes_generation` < generated generation for 5 m | warning |
| `ADCWebhookAuthFailures` | `rate(adc_webhook_requests_total{outcome="unauthorized"}[5m]) > 0.2` | warning (possible attack / rotation drift) |
| `ADCEgressDeniedSpike` | denied egress rate per Connection > 1/s for 10 m | info |
| `ADCAuditWriteFailure` | `increase(adc_audit_write_failures_total[5m]) > 0` | critical |
| `ADCSecretScanBlocked` | `increase(adc_secret_scan_blocks_total[1h]) > 0` | critical |
| `ADCControllerDown` | no `up` for adc-controller for 5 m | critical |


### 8.6 Collector configuration for dev (single OTel Collector)

Deployed as a DaemonSet on the single-node kind cluster (needs host log access for `filelog`);
for multi-node MVP use the same config as a DaemonSet (agent) — gateway tier is later.

```yaml
receivers:
  otlp:
    protocols: {grpc: {endpoint: 0.0.0.0:4317}, http: {endpoint: 0.0.0.0:4318}}
  filelog:                       # kagent + agentgateway stdout JSON logs (kagent logs not bridged to OTLP, research §7)
    include: [/var/log/pods/kagent_*/*/*.log, /var/log/pods/adc-runtime_*/*/*.log, /var/log/pods/agentgateway-system_*/*/*.log]
    operators: [{type: container}, {type: json_parser, parse_from: body, if: 'body matches "^\\{"'}]
  prometheus:
    config:
      scrape_configs:
        - job_name: agentgateway       # :15020/metrics (research §7)
          kubernetes_sd_configs: [{role: pod}]
          relabel_configs: [{source_labels: [__meta_kubernetes_pod_label_app_kubernetes_io_name], regex: agentgateway, action: keep},
                            {source_labels: [__address__], regex: '(.+):\d+', replacement: '$1:15020', target_label: __address__}]
        - job_name: kagent-controller  # :8443 secure metrics when enabled (research §7)
          scheme: https
          tls_config: {insecure_skip_verify: true}   # dev only
          kubernetes_sd_configs: [{role: pod, namespaces: {names: [kagent]}}]
processors:
  memory_limiter: {check_interval: 1s, limit_percentage: 80, spike_limit_percentage: 20}
  k8sattributes: {extract: {metadata: [k8s.namespace.name, k8s.pod.name, k8s.deployment.name]}}
  resource/env: {attributes: [{key: deployment.environment, value: dev, action: upsert}]}
  attributes/scrub:              # defence in depth for secrets (T-04)
    actions:
      - {pattern: '(?i).*(authorization|cookie|x-adc-agent-key|api[-_]?key|secret|token|password).*', action: delete}
  transform/connection:          # derive adc.connection from agentgateway route names conn-<name>
    trace_statements:
      - context: span
        statements: ['set(attributes["adc.connection"], ConvertCase(Substring(attributes["route"], 5, Len(attributes["route"]) - 5), "lower")) where attributes["route"] != nil and IsMatch(attributes["route"], "^conn-")']
  routing/audit: {}              # (connector-based routing below)
  batch: {}
connectors:
  routing:
    default_pipelines: [logs/app]
    table:
      - {statement: 'route() where attributes["log.type"] == "audit"', pipelines: [logs/audit]}
exporters:
  otlp/tempo: {endpoint: tempo-distributor.observability.svc:4317, tls: {insecure: true}}
  prometheusremotewrite/thanos: {endpoint: http://thanos-receive.observability.svc:19291/api/v1/receive}
  otlphttp/loki: {endpoint: http://loki-gateway.observability.svc/otlp}            # Loki native OTLP
  otlphttp/loki-audit:
    endpoint: http://loki-gateway.observability.svc/otlp
    headers: {X-Scope-OrgID: audit}   # or stream label via resource attribute, D-Q-16
service:
  pipelines:
    traces:       {receivers: [otlp], processors: [memory_limiter, k8sattributes, resource/env, attributes/scrub, transform/connection, batch], exporters: [otlp/tempo]}
    metrics:      {receivers: [otlp, prometheus], processors: [memory_limiter, k8sattributes, resource/env, batch], exporters: [prometheusremotewrite/thanos]}
    logs/in:      {receivers: [otlp, filelog], processors: [memory_limiter, k8sattributes, resource/env, attributes/scrub], exporters: [routing]}
    logs/app:     {receivers: [routing], processors: [batch], exporters: [otlphttp/loki]}
    logs/audit:   {receivers: [routing], processors: [batch], exporters: [otlphttp/loki-audit]}
```

Notes: exact processor/connector syntax must be validated against the collector-contrib
version in use (ASM-07); the `transform/connection` attribute name for agentgateway route spans
depends on agentgateway's tracing attributes (`schema/tracing.md`, not inspected — 06 GAP-25).
Console components push logs via OTLP *and* write JSON to stdout; in dev the `filelog` include
list deliberately excludes `adc-system` to avoid duplicates.

---

## 9. Deployment design

### 9.1 Helm values schema (commented)

*Revised (2026-12-10):* adopts the keys introduced by `05`/`06` (`namespaces.status`,
`storage.backend`, `storage.configmap.validatingWebhook.enabled`, `endpoints.agents.internalBaseUrl`
/ `externalBaseUrl`, `runtime.egressGateway.llmBaseUrl`, `runtime.kagent.reasoning.enabled`,
`runtime.kagent.harnessProfiles.<p>.template`, `runtime.kagent.a2aHost` / `a2aPort`) and adds the
Inbound Auth Proxy, default AgentTemplate, harness and harness-override keys. Withdrawn keys are
listed at the end of this section.

```yaml
# ---- Global -------------------------------------------------------------------
global:
  environment: dev                 # dev | mvp — selects ingress profile defaults
  imageRegistry: ghcr.io/<org>
  imagePullSecrets: []

namespaces:                        # authoritative list: 06 §1.1
  create: true
  system: adc-system               # console, controller, Inbound Auth Proxy, adc-ingress, inbound routes
  objects: adc-objects             # console-object ConfigMaps (ArgoCD destination, 05 §2.0)
  status: adc-status               # status ConfigMaps written by adc-controller; NOT managed by ArgoCD (05 §2.4)
  secrets: adc-secrets             # push/reveal Secrets, PushSecrets, gateway tokens/keys
  runtime: adc-runtime             # kagent objects (Agents, AgentTemplates, ModelConfigs, EgressPolicies, Harnesses, prompt CMs)
  egress: adc-egress               # agentgateway egress objects (Connection routes, per-Model LLM routes)

# ---- Storage backend (ADR-001, 00 §13.11, 05 §10) -------------------------------
storage:
  backend: configmap               # configmap (MVP) | crd | kro | crossplane (later; a change is a migration, 05 §10.3)
  configmap:
    validatingWebhook:
      enabled: false               # optional admission webhook: JSON Schema + Runtime Agent collision check (05 §2.5, C8)

# ---- Target cluster (FR-141) ---------------------------------------------------
cluster:
  apiEndpoint: ""                  # "" = in-cluster; else https://<api-server>
  credential:                      # required when apiEndpoint != ""
    secretRef: {name: "", key: kubeconfig}           # pre-created k8s Secret, or:
    externalSecret:                                  # rendered as ExternalSecret
      enabled: false
      storeRef: {kind: ClusterSecretStore, name: platform-store}
      remoteKey: ""                                  # secret/ESO key holding a kubeconfig or token
      refreshInterval: 1h
  caBundle: ""                     # optional PEM

cloud:
  credential:                      # cloud credentials via ExternalSecret (inputs §7)
    externalSecret: {enabled: false, storeRef: {kind: ClusterSecretStore, name: platform-store}, remoteKey: ""}

# ---- GitOps (FR-131, FR-141) ----------------------------------------------------
gitops:
  repoUrl: https://github.com/<org>/<gitops-repo>.git
  branch: main
  path: console                    # console/<kind-plural>/<name>.yaml (05 §8.1)
  commitAuthor: {name: adc-console-bot, email: adc-console-bot@noreply.invalid}
  fetchInterval: 30s
  syncTimeout: 10m                 # Committed/Syncing longer than this → Error/SyncTimeout (§6.1)
  credential:                      # git token with push rights to branch
    externalSecret: {enabled: true, storeRef: {kind: ClusterSecretStore, name: platform-store}, remoteKey: adc/gitops-token}
    secretRef: {name: "", key: token}
  webhookSecret:                   # HMAC secret for /hooks/gitops (optional)
    externalSecret: {enabled: false, storeRef: {kind: ClusterSecretStore, name: platform-store}, remoteKey: ""}
  argocd:
    namespace: argocd
    createApplication: true
    applicationName: adc-objects
    project: adc                   # AppProject: destination namespaces.objects only, kinds: ConfigMap only
    createProject: true
    syncPolicy: {automated: {prune: true, selfHeal: true}}
    repoCredentialSecret: {create: true}   # ArgoCD repository Secret via ExternalSecret (same remoteKey)

# ---- Authentication (FR-001, FR-002, Q-7) ---------------------------------------
auth:
  oidc:
    issuerURL: https://idp.example.com/
    clientID: adc-console
    clientSecret:
      externalSecret: {enabled: true, storeRef: {kind: ClusterSecretStore, name: platform-store}, remoteKey: adc/oidc-client-secret}
    scopes: [openid, profile, email, groups]
    groupsClaim: groups
    subjectClaim: sub
    apiAudience: adc-api           # bearer tokens for API clients
  adminGroup: adc-admins           # admin iff groupsClaim contains this value
  session:
    ttl: 8h
    idleTimeout: 1h
    keys:                          # cookie encryption keyset (rotation: first signs, all verify)
      externalSecret: {enabled: true, storeRef: {kind: ClusterSecretStore, name: platform-store}, remoteKey: adc/session-keys}

# ---- Runtime selection (ADR-002) ------------------------------------------------
runtime:
  adapter: kagent                  # only "kagent" in MVP
  kagent:
    namespace: kagent              # kagent controller namespace
    a2aHost: kagent-controller.kagent.svc.cluster.local   # target of AgentgatewayBackend adc-kagent-a2a (06 §6.1, V-10)
    a2aPort: 8083                  # kagent A2A listener, path /agents/<ns>/<name> (research §6)
    authMode: trusted-proxy        # trusted-proxy | insecure (dev) — must match kagent config.server.auth.mode
    harnessProfiles:               # Worker spec.runtime.harnessProfile -> Harness + family + default AgentTemplate (06 §3.6, §3.6.1)
      default: {harness: adc-kagent, family: kagent, template: adc-default-kagent}   # multi-provider kagent harness (00 §13.1)
      claude:  {harness: adc-claude, family: claude, template: adc-default-claude}   # specialized Workers only; Claude family accepts only baseUrl (06 GAP-02)
      codex:   {harness: adc-codex,  family: codex,  template: adc-default-codex}    # specialized Workers only (optional)
    harnessOverride:
      allowedProfiles: [claude, codex]   # profiles an ADMIN may set on a Worker (DM-INV-27); users never change the profile
    harnesses:                     # kagent Harness objects rendered by the chart into namespaces.runtime
      adc-kagent: {image: ""}      # "" = stock image; set a digest-pinned image with a curl layer = fallback (b) of 00 §13.4 (06 §5.2.1, GAP-27)
      adc-claude: {image: ""}
      adc-codex:  {image: ""}
    defaultTemplates:              # default AgentTemplates rendered into namespaces.runtime (00 §13.2, 06 §3.6.1)
      adc-default-kagent:
        spec: {}                   # AgentTemplateSpec fragment: tools (MCP), skills, plugins, outputSchema*, promptTemplate.dataSources.
                                   # Console-owned fields (modelConfig, description, systemPrompt, promptTemplate merge) are
                                   # ignored/merged by the adapter. Not editable in the console; shown read-only (E38).
      adc-default-claude: {spec: {}}
      adc-default-codex:  {spec: {}}
    reasoning:
      enabled: false               # inject adaptive thinking + output_config.effort on per-Model LLM routes (00 §13.3);
                                   # default false until 06 GAP-01 is verified; when false Models report ReasoningDisabledByPlatform
    gitBranchTemplate: "kagent/{{worker}}/{{model}}/"   # rw-branch CONVENTION in generated instructions; not enforced (00 §13.9)
    gatewayToken: {rotationPeriod: 720h, gracePeriod: 10m}
  egressGateway:                   # names/values authoritative in 06 §2, §3.2
    create: true                   # create Gateway <name> in namespaces.egress
    name: adc-egress
    gatewayClassName: agentgateway
    listenerPort: 8080             # listener "http": Connection / GitRepository routes
    llmListenerPort: 8081          # listener "llm": per-Model LLM routes
    baseUrl: http://adc-egress.adc-egress.svc.cluster.local:8080      # agent-facing Connection base URL (06 V-2)
    llmBaseUrl: http://adc-egress.adc-egress.svc.cluster.local:8081   # ModelConfig anthropic.baseUrl = <llmBaseUrl>/m/<model> (06 §3.2)
    tokenHeader: X-ADC-Gateway-Token
    allowInsecureTLS: false        # permits Connection origins with tls.insecureSkipVerify (dev only, 05 §3.3)

# ---- Webhooks (inputs §5, FR-096) ----------------------------------------------
webhooks:
  defaultId: adc-default           # default Webhook ID (05 InboundWebhookSpec helm-default mode)

# ---- Endpoints (FR-141, 00 §13.7) ------------------------------------------------
endpoints:
  external:
    url: https://console.example.com      # console UI/API (path prefix allowed, e.g. https://example.com/adc)
  agents:                                 # endpoint URL = <base>/<worker>-<model>; both bases must have the SAME path (D-Q-25)
    internalBaseUrl: http://adc-inbound.adc-system.svc.cluster.local:8080/agent   # REQUIRED (schema validation fails without it); Inbound Auth Proxy internal listener
    externalBaseUrl: https://api.example.com/agent                               # OPTIONAL; "" = external agent access disabled (FR-141, UC-18 1b); public, via edge → proxy external listener
  webhookExternalURL: ""           # "" = <scheme://host of agents.externalBaseUrl>/webhooks; REQUIRED when externalBaseUrl is "" and inbound webhooks are used; served by the proxy (P1)

# ---- Inbound Auth Proxy (C17; ADR-004; Q-30, Q-31) ---------------------------------
inboundProxy:
  enabled: true                    # separate deployable (sub-chart adc-inbound-proxy), proposed
  image: {repository: adc-inbound-proxy, tag: ""}
  replicas: 2
  service: {name: adc-inbound, internalPort: 8080, externalPort: 8081, healthPort: 8082}
  routesConfigMap: adc-inbound-routes    # generated by adc-controller (C7 InboundSync), key routes.yaml
  external:
    agentCalls:
      enabled: false               # Q-31 proposal: reject direct external agent calls until an external auth method is decided
    trustForwardedHeaders: true    # preserve Host / X-Forwarded-* for agent-card URL rewriting (06 GAP-30)
  internal:
    allowedNamespaceSelector: {matchLabels: {adc.dev/agent-caller: "true"}}   # NetworkPolicy on the internal port
    callerHeader: X-ADC-Caller     # asserted caller name → identity internal:<name> (Q-31, D-Q-20)
    requireCallerHeader: false     # false → internal:anonymous
  webhooks:
    dedupeWindow: 10m              # delivery-id LRU (signature.deliveryIdHeader)
    failureRateLimitPerMinute: 10  # failed verifications per source IP (NFR-005)
    replayWindow: 5m               # used only when a timestamp header is configured (Q-12)
    # max body: per Connection, Connection.spec.inbound.payload.maxBodyBytes (default 1 MiB, 05 §3.3)
  identity:                        # JWT for kagent trusted-proxy mode (06 §6.3, V-9)
    header: Authorization          # VERIFY V-9
    ttl: 5m
    signingKey:
      externalSecret: {enabled: true, storeRef: {kind: ClusterSecretStore, name: platform-store}, remoteKey: adc/inbound-identity-key}
  streaming: {idleTimeout: 300s}
  ingressGateway:                  # agentgateway Gateway behind the proxy (06 §6.1)
    create: true
    name: adc-ingress
    listenerPort: 8080
  kagentBackend: {name: adc-kagent-a2a}   # AgentgatewayBackend type a2a → runtime.kagent.a2aHost:a2aPort
  resources: {requests: {cpu: 50m, memory: 64Mi}, limits: {memory: 256Mi}}

# ---- Ingress edge (FR-143) ------------------------------------------------------------
ingress:
  profile: cloudflare-tunnel       # cloudflare-tunnel (dev) | aws-apigw-agentgateway (mvp) | none
  gateway:                         # public agentgateway edge Gateway (renamed from adc-ingress, Issue I-14)
    create: true
    name: adc-edge
    namespace: adc-system
    listenerPort: 8443
    tls: {secretName: adc-edge-tls}            # in-cluster TLS (dev tunnel may use HTTP)
    rateLimit: {requestsPerMinute: 600, webhookRequestsPerMinute: 120, agentRequestsPerMinute: 600}
    # routes rendered by the chart: host of endpoints.external.url → adc-console;
    # host/path of agents.externalBaseUrl and webhookExternalURL → adc-inbound:externalPort
  cloudflareTunnel:
    enabled: true
    tunnelToken:
      externalSecret: {enabled: true, storeRef: {kind: ClusterSecretStore, name: platform-store}, remoteKey: adc/cloudflare-tunnel-token}
  awsApiGateway:
    originVerifyHeader: X-Origin-Verify          # injected by API Gateway, required by the edge listener (T-16)
    originVerifySecret:
      externalSecret: {enabled: false, storeRef: {kind: ClusterSecretStore, name: platform-store}, remoteKey: adc/origin-verify}

# ---- secret/ESO for Credentials (ADR-005, 00 §13.8; mechanics to revisit, Q-29) --------
secrets:
  storeRef:                        # default source.remoteRef.storeRef for new Credentials (05 §3.1)
    kind: ClusterSecretStore
    name: adc-store                # chart can create a Kubernetes-backed store over namespaces.secrets
    create: true
  remoteKeyPrefix: "adc/"          # managed remoteRef.key = <prefix>credentials/<name>; system values under <prefix>gateway-tokens/, <prefix>gateway-keys/
  pushToRemote: false              # true when storeRef is a remote provider: writes go through PushSecret adc-push-<cred> (06 §3.1.1)
  existingEntries:
    enabled: true                  # allow Credential source.type: existing (00 §13.8)
    allowWrite: true               # console may write named properties of existing entries (PushSecret, never delete; 06 V-23)
  reveal:
    timeout: 10s                   # wait for ExternalSecret adc-reveal-<cred> Ready
    deleteAfterRead: true          # no permanent plaintext copy (05 DM-Q-16, 06 GAP-29)

# ---- Worker defaults (FR-070) -----------------------------------------------------
workers:
  defaults:
    invocationMode: sync           # written explicitly into new Workers (05 §3.6); runtime configuration only
    harnessProfile: default        # pinned into new Workers on create (05 §3.6, DM-INV-27)

gitRepositories:
  cloneInstructionsTemplate: ""    # "" = built-in template (06 §5.2); per-GitRepository override in 05 §3.4
  rwBranchReminder: true           # UI-18 reminder on rw-branch GitRepositories (00 §13.9)

# ---- Limits (FR-142) -------------------------------------------------------------
limits:
  promptBytes: 65536
  renderedPromptBytes: 262144
  rateLimits: {mutationsPerMinute: 20}

# ---- Connector catalog (FR-120) --------------------------------------------------
catalog:
  enabled: [git-provider/github, ci-cd/github-actions, kubernetes/eks, issues/github-issues, observability/loki-tempo-thanos, elasticsearch/elasticsearch, sonarqube/sonarqube, nexus/nexus, container-registry/ghcr, cloud-provider/aws]   # 05 §3.7 IDs
  extraTemplatesConfigMap: ""      # ConfigMap with additional site-specific templates (05 §3.7)

# ---- Telemetry (FR-150, ADR-009) -------------------------------------------------
telemetry:
  otlp:
    endpoint: http://otel-collector.observability.svc:4317
    protocol: grpc
  metrics: {mode: otlp}            # otlp | prometheus
  sampling: {ratio: 1.0}
  resourceAttributes: {deployment.environment: dev}
  contentCapture: {logs: false, spans: true, maxBytes: 4096}   # FR-155, Q-21
  userHashPepper:
    externalSecret: {enabled: true, storeRef: {kind: ClusterSecretStore, name: platform-store}, remoteKey: adc/telemetry-pepper}
  links:                           # UI deep links (UC-15, Q-21); {worker},{runtimeAgent},{from},{to}
    traces: "https://grafana.example.dev/explore?…tempo…{runtimeAgent}…{from}…{to}"
    logs: "https://grafana.example.dev/explore?…loki…{runtimeAgent}…{from}…{to}"
    metrics: "https://grafana.example.dev/d/adc-workers?var-worker={worker}"
  agentgateway:
    configureTracing: true         # frontend tracing/accessLog AgentgatewayPolicy on adc-edge, adc-ingress, adc-egress
  dashboards: {enabled: true}
  alerts: {enabled: true}

# ---- Component deployment ---------------------------------------------------------
console:    {replicas: 1, resources: {requests: {cpu: 100m, memory: 256Mi}, limits: {memory: 512Mi}}}
controller: {replicas: 2, resources: {requests: {cpu: 100m, memory: 256Mi}, limits: {memory: 512Mi}}}
admission:
  allowedWriters:                 # VAP rule 1 (05 §2.5); adc-controller may change finalizers only (rule 2)
    - system:serviceaccount:argocd:argocd-application-controller
    - system:serviceaccount:adc-system:adc-controller
  breakGlassGroup: "adc:break-glass"
  certManager: {enabled: false}    # only used when storage.configmap.validatingWebhook.enabled (D-Q-11)
networkPolicies: {enabled: true}   # §7.2; requires a CNI that enforces them (ASM-14)
```

**Withdrawn keys (2026-12-10):** `runtime.kagent.a2aBaseURL` (→ `a2aHost`/`a2aPort`, `06` §9),
`runtime.kagent.templateProfiles` (→ default AgentTemplate per harness profile),
`runtime.kagent.push.*` (no push callbacks), `webhooks.maxBodyBytes` / `replayWindow` /
`failureRateLimitPerMinute` / `receiver` (→ `inboundProxy.webhooks.*`; body limit per Connection),
`endpoints.internal.url` (no callbacks to the console), `secrets.allowExternalReferences`
(→ `secrets.existingEntries.enabled`), `secrets.invocationSigningKey`, `limits.invocation.*`,
`limits.rateLimits.invocationsPerMinute`, `ingress.gateway.name: adc-ingress` (→ `adc-edge`; the
name `adc-ingress` now denotes the Gateway behind the proxy).

### 9.2 Namespaces and placement

| Namespace | Contents | Written by |
|---|---|---|
| `adc-system` | adc-console, adc-controller, adc-inbound-proxy (+ Service `adc-inbound`), edge Gateway `adc-edge` + routes, ingress Gateway `adc-ingress` + `AgentgatewayBackend adc-kagent-a2a`, generated inbound HTTPRoutes `<a>-inbound` / limits policies, routing table `adc-inbound-routes`, webhook-secret ExternalSecrets, cloudflared (dev), console ExternalSecrets | Helm + adc-controller (C7) |
| `adc-objects` | console-object ConfigMaps `<kind>.<name>` (Worker, Model, Connection, GitRepository, Prompt, Credential) | ArgoCD (from git); finalizers by adc-controller |
| `adc-status` | status ConfigMaps `<kind>.<name>` (key `status.yaml`) | adc-controller (C6) only; not managed by ArgoCD |
| `adc-secrets` | push Secrets + PushSecrets `adc-push-<cred>`, short-lived reveal ExternalSecrets/Secrets `adc-reveal-<cred>`, Kubernetes-backed store Secrets, gateway tokens/keys | adc-console (C5), adc-controller (C5 library) |
| `adc-runtime` | kagent Agents, generated AgentTemplates, **default AgentTemplates** and **Harness profiles** (Helm), ModelConfigs, EgressPolicies, prompt and worker ConfigMaps, ExternalSecrets (gateway tokens, per-Model gateway keys) | adc-controller (C7) + Helm |
| `adc-egress` | egress Gateway (listeners `http`, `llm`), Connection and **LLM** HTTPRoutes/AgentgatewayBackends/AgentgatewayPolicies, Connection-credential and provider-key ExternalSecrets, gateway-key ExternalSecrets `adc-gwkeys-<c>`, `adc-llmkey-<m>` | Helm (Gateway) + adc-controller |
| `kagent`, `agentgateway-system`, `argocd`, `external-secrets`, `observability` | platform | platform |

kagent `global.watchNamespaces` / `rbac.namespaces` must include `adc-runtime` (research §8;
platform configuration, ASM-08).

### 9.3 Dev topology (Cloudflare tunnel → kind on a home machine)

```mermaid
flowchart LR
  DEV["Developer browser"] -->|HTTPS| CFE["Cloudflare edge (TLS, optional Access)"]
  GH["GitHub (webhooks, GitOps repo)"] -->|HTTPS| CFE
  CFE -->|tunnel| CFD["cloudflared Deployment (adc-system)"]
  subgraph KIND["kind cluster (single node, home machine)"]
    CFD --> EDGE["agentgateway edge Gateway adc-edge"]
    EDGE -->|"console host"| API["adc-console"]
    EDGE -->|"/agent/*, /webhooks/*"| IAP["adc-inbound-proxy (external listener)"]
    INC["in-cluster callers"] -->|"internal base URL"| IAPI["adc-inbound-proxy (internal listener)"]
    IAP --> AGWI["agentgateway ingress adc-ingress"]
    IAPI --> AGWI
    AGWI --> KAG["kagent A2A"]
    KAG --> EGW["agentgateway egress Gateway adc-egress (http + llm)"]
    CTRL["adc-controller"]
    OTC["OTel Collector (DaemonSet)"]
    ARGO["ArgoCD"]
    ESO["ESO"]
  end
  EGW -->|HTTPS, provider key injected| LLM["Inference endpoints"]
  EGW -->|HTTPS| EXT["GitHub API, ..."]
  ARGO -->|poll| GH
  OTC --> OBS["Loki / Thanos / Tempo (in-cluster or remote)"]
```

* cloudflared runs in-cluster (outbound-only tunnel), so the home machine opens no inbound ports.
* `endpoints.external.url` = the tunnel hostname for the console; `endpoints.agents.externalBaseUrl`
  = the tunnel hostname (or a second hostname) + `/agent`; `internalBaseUrl` = the proxy Service.
* kagent `authMode: insecure` permitted in dev only (chart refuses `insecure` when
  `global.environment=mvp`).
* kind's default CNI does not enforce NetworkPolicies; dev must install one (e.g. Calico) or accept
  that the proxy-bypass mitigations of §7.2 are inactive (ASM-14).

### 9.4 MVP topology (AWS API Gateway → agentgateway on EC2 kind)

```mermaid
flowchart LR
  USR["Users / GitHub webhooks / external A2A callers"] -->|HTTPS custom domains| APIGW["AWS API Gateway (HTTP API)<br/>TLS, throttling, adds X-Origin-Verify"]
  APIGW -->|HTTPS to EC2 public endpoint, SG 443| EC2
  subgraph EC2["EC2 instance"]
    subgraph KIND["kind cluster (extraPortMappings 443 -> edge NodePort)"]
      EDGE["agentgateway edge Gateway adc-edge<br/>requires X-Origin-Verify, rate limits"]
      EDGE -->|"console host"| API["adc-console"]
      EDGE -->|"/agent/*, /webhooks/*"| IAP["adc-inbound-proxy x2"]
      IAP --> AGWI["agentgateway ingress adc-ingress"]
      AGWI --> KAG["kagent + Runtime Agents"]
      CTRL["adc-controller x2"]
      EGW["agentgateway egress Gateway"]
      OTC["OTel Collector"]
      ARGO["ArgoCD"]
      ESO["ESO"]
    end
  end
  KAG --> EGW --> ORIG["External origins + inference endpoints"]
  ESO -->|cloud credential via ExternalSecret| SM["secret/ESO provider"]
  OTC --> OBS["Loki / Thanos / Tempo"]
```

* API Gateway HTTP API with HTTP proxy integrations to the EC2 endpoint for the console host and
  for the agent/webhook host. The console needs no long-lived connections any more (no streaming
  API). Streaming agent calls (`SendStreamingMessage`) and long sync agent calls through API
  Gateway are subject to its integration timeout (**ASM-09**; D-Q-15 evaluates a direct NLB/ALB
  path for the agent host).
* TLS: public TLS at API Gateway; API Gateway → EC2 over HTTPS with a certificate on the edge
  Gateway (`ingress.gateway.tls`).
* Origin-verify header: API Gateway parameter mapping adds `X-Origin-Verify: <secret>`;
  the edge Gateway rejects requests without it (AgentgatewayPolicy
  `traffic.apiKeyAuthentication` with header location, research §5) — protects against direct
  hits on the EC2 IP (T-16).
* The same agentgateway installation provides three Gateways: `adc-edge` (public listener),
  `adc-ingress` (cluster-internal, only from the proxy) and `adc-egress` (cluster-internal).

### 9.5 Bootstrap order (UC-1)

1. Platform: kind (+ NetworkPolicy-enforcing CNI), kagent (with `adc-runtime` watched,
   `trusted-proxy` mode), agentgateway, ArgoCD, ESO, OTel Collector, ClusterSecretStore(s),
   secret/ESO entries listed in §7.3.
2. `helm install adc` → namespaces (incl. `adc-status`), RBAC, ValidatingAdmissionPolicy (+
   optional webhook), ExternalSecrets, Gateways (`adc-edge`, `adc-ingress`, `adc-egress`),
   `AgentgatewayBackend adc-kagent-a2a`, Harness profiles and default AgentTemplates, AppProject +
   Application, Deployments `adc-console`, `adc-controller`, `adc-inbound-proxy`. No CRDs with the
   `configmap` backend.
3. adc-console start-up checks (FR-144): values schema; required Secrets present (reports names);
   endpoint base URLs valid and with equal paths; git clone and push permission check (dry-run:
   `git push --dry-run` of a no-op ref); IdP discovery; Kubernetes access. adc-controller: runtime
   CRDs present; default templates for every harness profile present. If the repo path is empty
   the console commits `console/README.md` and the kind directories (UC-1 step 3, `05` §8.2).
4. adc-controller writes an initial (empty) `adc-inbound-routes`; the proxy becomes ready.
5. Readiness true → admin logs in (role from group claim).

---

## 10. Open design questions and risks

### 10.1 Open design questions

| ID | Question | Proposal |
|---|---|---|
| D-Q-01 | Import kagent/agentgateway Go API types or apply unstructured objects? | Unstructured + local typed structs for the few fields used, to decouple from upstream module versions; contract tests against the runtime CRD schemas. |
| D-Q-02 | Egress addressing: path prefix on one gateway origin (chosen) vs per-Connection hostnames. | Path prefix `/c/<connection>/<origin-name>/` (`06` §2.3). Revisit with Istio ambient waypoint (agents call real hostnames). |
| D-Q-03 | Per-agent authz mechanism: apiKeyAuthentication with one key Secret per Connection, one key per Runtime Agent (chosen, `06` §2.4) vs `secretSelector` on labels vs CEL on apiKey metadata vs Istio ambient `source.identity`. | Verify 06 GAP-07/V-4 first; ambient later hardening (ADR-003). |
| D-Q-04 | GitOps repo branch protection: only the console bot may push to `gitops.branch`? | Yes for MVP; human edits via PR to a separate branch merged by admins (treated as admin actions). |
| D-Q-05 | Role changes mid-session (admin removed from group). | Session TTL 8 h / idle 1 h; optional re-check of group claim via refresh token later. |
| D-Q-06 | ~~FR-086 async queueing without a store.~~ | **Withdrawn (2026-12-10):** the console does not run invocations (`00` §13.6). |
| D-Q-07 | ~~Visibility of invocation results across users.~~ | **Withdrawn (2026-12-10):** no invocation results in the console. |
| D-Q-08 | Idempotency-Key storage is per replica (no DB). | Acceptable for 1-replica MVP (mutations only); with HA use consistent hashing on key at the edge or accept rare duplicates. |
| D-Q-09 | ~~May API callers stream a `sync` Worker?~~ | **Withdrawn (2026-12-10):** streaming is a property of the runtime A2A endpoint; the proxy passes it through. |
| D-Q-10 | Should `generateWebhookSecret` also be offered when *editing* a Connection to add inbound later? | Yes, same field on PUT (two-file commit); otherwise regenerate via E15. |
| D-Q-11 | Admission webhook certificates: cert-manager dependency vs self-signed CA generated by chart. | *Revised:* the webhook is optional (`storage.configmap.validatingWebhook.enabled`, default false, D-Q-28); when enabled, self-signed by default, cert-manager optional. |
| D-Q-12 | Browser-side tracing. | Off in MVP; API creates root spans. |
| D-Q-13 | Sampling in MVP (ratio vs tail sampling). | Ratio 0.2 + always sample errors via collector tail sampling when moving beyond single collector. |
| D-Q-14 | API surface for gateway-token revocation and Runtime Agent restart. | `POST /api/v1/workers/{name}:revoke-gateway-tokens` (admin) — not in MVP list above. |
| D-Q-15 | AWS API Gateway timeouts vs streaming/long sync agent calls through the proxy (ASM-09); origin protection of EC2. | *Rescoped (2026-12-10):* only the agent host (`endpoints.agents.externalBaseUrl`) is affected; route it via an ALB/NLB (or an API Gateway variant with longer timeout/streaming); origin-verify header for all paths. |
| D-Q-16 | Audit stream separation in Loki: tenant header vs stream label. | Stream label `stream=audit` in one tenant (simplest); tenant split if retention differs. |
| D-Q-17 | Which harness for MVP? | **Resolved by `00` §13.1:** profile `default` → multi-provider kagent harness `adc-kagent`; Claude/Codex harness profiles only for specialized Workers, settable by admins only (`runtime.kagent.harnessOverride.allowedProfiles`). Dropped settings reported in `unappliedSettings` (`06` §3.2). |
| D-Q-18 | Model inference through agentgateway (AI backend) instead of kagent's direct injection. | **Resolved (2026-12-10):** adopted — one per-Model LLM route on the egress `llm` listener (`06` §3.2); required for reasoning effort (`00` §13.3) and gives uniform inference telemetry. |
| D-Q-19 | Inbound Auth Proxy: build a small Go service (proposed) or adopt an off-the-shelf proxy (e.g. oauth2-proxy + custom HMAC filter)? Its Secret read RBAC is limited to webhook-secret Secrets in `adc-system`. | Build (`cmd/adc-inbound-proxy`, sub-chart `adc-inbound-proxy`): HMAC/shared-secret verification and identity minting are small; off-the-shelf proxies lack provider HMAC schemes. Proposal pending Q-30. |
| D-Q-20 | Identity of internal callers (Q-31): asserted `X-ADC-Caller` header vs ServiceAccount token (TokenReview) vs mTLS. | MVP: asserted header + NetworkPolicy on the internal listener (identity `internal:<caller>`, unverified, documented); later TokenReview or mesh identity. |
| D-Q-21 | External direct agent calls (Q-31): which authentication (OIDC bearer, API keys per caller)? | MVP: disabled (`inboundProxy.external.agentCalls.enabled: false` → 401 `externalAgentAuthNotConfigured`); webhooks remain available externally. Product owner decision. |
| D-Q-22 | Rename `SecretWriter` → `CredentialStore` (read/write incl. existing entries) across `03`/`05`/`06`. | **Resolved:** adopted in all documents (C5; `03`, `05`, `06`, `07`; Issue I-16). |
| D-Q-23 | Reveal of Credential values: lifecycle of the temporary ExternalSecret/Secret `adc-reveal-<cred>`. | Created in `adc-secrets` on demand, deleted after read or on timeout (`secrets.reveal`); a periodic sweeper in adc-controller deletes leftovers older than 2× timeout. Mechanics to revisit (Q-29, GAP-29). |
| D-Q-24 | Writing values of an *existing* entry: may a create overwrite properties already present? | No by default: create commits the reference only; property writes require `overwriteExisting: true` and an explicit confirmation by an editor of the Credential (`02` UI-20); a value without the flag → 409 `existingEntryOverwriteRequired` (§4.3.5); never delete the entry (V-23). |
| D-Q-25 | May internal and external agent base URLs have different paths? | No for MVP: both must share the same path (start-up check), so one routing table serves both listeners. |
| D-Q-26 | Routing table format and reload in the proxy. | ConfigMap `adc-inbound-routes`, key `routes.yaml` (proposed, kept; Issue I-17), watched by the proxy; atomic swap on parse success, last good table kept on error (metric + condition). |
| D-Q-27 | Gateway names: public edge `adc-edge` vs `06`'s `adc-ingress` behind the proxy. | `adc-edge` = public edge, `adc-ingress` = Gateway behind the proxy (Issue I-14). |
| D-Q-28 | Optional validating webhook for ConfigMap storage enabled by default? | No (default false): VAP covers writer identity and envelope; JSON Schema is enforced by the console and the controller (`InvalidSpec`), see R-13. |

### 10.2 Risks

| ID | Risk | Impact | Likelihood | Mitigation |
|---|---|---|---|---|
| R-01 | 06 GAP-07 (V-3/V-4/V-5) fails: per-agent gateway authorization cannot be expressed as designed. | Weaker isolation between Workers (T-06). | Medium | Spike in week 1; fallbacks: CEL on apiKey, per-Worker gateway listener/port, Istio ambient. |
| R-02 | Agents do not reliably send the placeholder header / path-prefixed URLs from prompt instructions. | Egress calls fail (fail-closed) → poor UX. | High | Generated "egress usage" section with examples; later MCP tools per Connection (inputs §12) remove the dependency. |
| R-03 | *Rescoped (2026-12-10):* kagent trusted-proxy accepts unverified JWTs; anything that reaches kagent `:8083` or `adc-ingress` without passing the Inbound Auth Proxy can impersonate. | Identity spoofing to kagent; proxy bypass. | Medium | NetworkPolicies: kagent A2A only from `adc-ingress`, `adc-ingress` only from the proxy (§7.2, ASM-14); kagent never exposed publicly; TokenReview mode later (research §6). |
| R-04 | GitOps latency (commit → ArgoCD → controller → kagent) exceeds NFR-042 without refresh hook. | Slow feedback. | Medium | ArgoCD refresh annotation; GitHub push webhook to ArgoCD; UI progress states. |
| R-05 | kagent API churn (alpha, `v1alpha3`, Agent workspace added in 1.1). | Adapter breakage. | High | Adapter isolated (NFR-011); contract tests per kagent version; pin kagent version in platform. |
| R-06 | Prompt injection via webhook payloads or fetched content (T-09). | Agent misuse of allowed Connections. | High | Least-privilege Connections; rw-branch convention in instructions (not enforced, `00` §13.9) plus repository branch protection by admins (UI-18); audit/telemetry; human review of writes. |
| R-07 | ~~No console DB: invocation history depends on kagent retention.~~ | — | — | **Withdrawn (2026-12-10):** no invocation history in the console (06 GAP-22 withdrawn). |
| R-08 | *Rescoped:* API Gateway integration timeouts break streaming / long sync agent calls on the public agent host (ASM-09). | External streaming agent calls unusable via API Gateway. | Medium | D-Q-15; internal callers use the internal base URL. |
| R-09 | Secret rotation not picked up by kagent without restart (06 GAP-20). | Stale credentials until restart. | Medium | Adapter bumps an annotation to trigger Agent revision if needed (`06`). |
| R-10 | Single-replica console (NFR-030) is a SPOF for UI/API. | Setup downtime only; agents, agent calls and webhooks unaffected. | Low | Stateless design permits 2 replicas once D-Q-08 accepted. |
| R-11 | 06 GAP-01 / V-18: adaptive thinking + `output_config.effort` injection on the LLM route does not reach Anthropic, or kagent drops/mishandles thinking blocks in multi-turn tool use. | Reasoning effort ineffective or agent errors. | Medium | `runtime.kagent.reasoning.enabled` default false; Models report `ReasoningDisabledByPlatform`; enable per environment after V-18 passes. |
| R-12 | 06 GAP-27: harness images contain no `curl`; agents cannot call Connections (FR-103). | Connections unusable by agents. | High | `00` §13.4 assumption (a) verified per image (V-14); fallback (b): `runtime.kagent.harnesses.<h>.image` with a curl layer. |
| R-13 | 06 GAP-32: no server-side schema validation / status subresource with ConfigMap storage; a malformed object can reach `adc-objects` via a direct git commit. | Invalid objects reach the controller. | Medium | VAP (writer identity, envelope), console validation before commit, controller `InvalidSpec` condition and no runtime apply; optional webhook (D-Q-28). |
| R-14 | The Inbound Auth Proxy is on the path of every inbound agent call and webhook. | Proxy outage = no agent calls and no webhooks. | Medium | 2 replicas, PodDisruptionBudget, stateless (routing table from ConfigMap, last-good on parse error), readiness on table load. |
| R-15 | 06 GAP-29 / V-23: reveal creates a plaintext Kubernetes Secret copy; PushSecret partial-update semantics for existing entries unverified. | Exposure window; overwrite/deletion of shared provider entries. | Medium | Reveal copy in `adc-secrets` only, deleted after read/sweep (D-Q-23); `deletionPolicy` that never deletes existing entries; `overwriteExisting` guard (D-Q-24); mechanics revisit (Q-29). |
| R-16 | Writing properties of an existing entry used by other systems (V-23). | Breaks other consumers of the entry. | Medium | Owner/admin confirmation, audit, D-Q-24; `secrets.existingEntries.allowWrite` can disable writes. |
| R-17 | Changes to Helm-managed default AgentTemplates change every Worker on the next reconcile. | Unexpected behaviour change across Workers. | Low | Template content hash in the generated AgentTemplate annotation; controller re-derives all Workers and surfaces `RuntimeTemplateChanged` events; change via Helm release only (reviewed). |

---

## 11. Issues found in input documents

Precedence applied: `00-inputs.md` > `02-spec.md` > `05-data-model.md` > `06-runtime-mapping.md` >
`03-architecture-decisions.md`.

| ID | Issue | Documents | Resolution in this design | Status |
|---|---|---|---|---|
| I-01 | ADR-006 says the console forwards identity via `X-User-Id` in kagent `trusted-proxy` mode, but trusted-proxy **ignores** `X-User-Id` and reads an (unverified-signature) JWT. | ADR-006 vs research/kagent.md §6 | *Superseded (2026-12-10):* the console no longer calls kagent; the Inbound Auth Proxy mints the JWT (`webhook:<connection>`, `internal:<caller>`) (§4.2.14, 06 GAP-18 / V-9). | SUPERSEDED |
| I-02 | FR-136/Q-15 propose committing Runtime-Adapter output manifests to the GitOps repo; ADR-001/ADR-002 state git contains **only** console kinds. | 02-spec vs ADR-001/002 | ADR-001 governs: only console-object ConfigMaps in git. | RESOLVED |
| I-03 | UC-2 step 5 / FR-041 give "an ExternalSecret manifest" in git as the example reference; ADR-005 puts the reference in the Credential object. | 02-spec vs ADR-005 | Follow ADR-005 (Credential `source.remoteRef`). | RESOLVED |
| I-04 | ADR-003 omits that kagent EgressPolicy credential injection **replaces an existing placeholder header**. | ADR-003 vs research/kagent.md §4 | Placeholder header `X-ADC-Gateway-Token` (06 GAP-07/V-3, R-02). | RESOLVED |
| I-05 | ADR-007 does not address `dataSources` MaxItems=20 and Go-template evaluation of `systemPrompt`. | ADR-007 vs research/kagent.md §2, §5 | One ConfigMap per Prompt + per-Worker ConfigMap, `{{include}}`; *revised:* `MaxDistinctPromptRefs = 18 − D` where D = dataSources of the default AgentTemplate (`06` §3.6.1). | RESOLVED |
| I-06 | Glossary vs ADR-003/004 on whether agentgateway terminates inbound traffic. | 01-glossary vs ADR-003/004 | *Revised:* edge Gateway `adc-edge` (public) → Inbound Auth Proxy → `adc-ingress` (A2A) → kagent; the egress Gateway terminates nothing inbound. | RESOLVED |
| I-07 | Inputs fix the rw branch prefix as `kagent/<agent-name>/…`. | 00-inputs vs NFR-010 | *Revised:* the prefix is a convention in generated instructions, configurable via `runtime.kagent.gitBranchTemplate`, **not enforced** (`00` §13.9); UI-18 reminder for admins. | RESOLVED |
| I-08 | ADR-006 relied on push-notification callbacks to the console. | ADR-006 vs research/kagent.md §6 | **Withdrawn (2026-12-10):** no callbacks to the console (`00` §13.6). | WITHDRAWN |
| I-09 | FR-086 async queueing vs FR-130 no store. | 02-spec | **Withdrawn (2026-12-10):** the console does not run invocations. | WITHDRAWN |
| I-10 | FR-053 inference injection "by the runtime/gateway" vs kagent's own model-key injection. | 02-spec, ADR-003 | *Superseded:* inference goes through a per-Model LLM route on the egress Gateway; the provider key is injected by agentgateway (`06` §3.2, D-Q-18). | SUPERSEDED |
| I-11 | Model "token limit" only applicable with the `kagent` harness. | ADR-008 vs research/kagent.md §3 | *Updated:* default profile = multi-provider kagent harness (`00` §13.1); Claude/Codex harness only for specialized Workers (admin override); dropped settings → `unappliedSettings`. | RESOLVED |
| I-12 | `remoteKey` path-like vs Kubernetes-backed store Secret names (no `/`). | 05 §3.1 vs ADR-005 | CredentialStore maps managed `remoteRef.key` → Secret `adc-cred-<name>` for the Kubernetes-backed store; remote stores use the key verbatim. | OPEN — 06 V-1, mechanics revisit Q-29 / GAP-29. |
| I-13 | Namespace of reveal ExternalSecret/Secret: `06` §1.1 lists `adc-system`, `06` §3.1.1 `adc-secrets`. | 06 internal | `adc-secrets` (Secret RBAC already scoped there). | RESOLVED — `06` §1.1/§3.1.1 aligned (`06` I-06-17); D-Q-23; `07` I-37. |
| I-14 | `06` §6.1 names the Gateway behind the proxy `adc-ingress`, the former name of the public edge Gateway in this document. | 06 vs 04 (previous) | Public edge renamed `adc-edge`; `adc-ingress` per `06` (D-Q-27). | RESOLVED — `07` (T3, IT-PROXY) and `08` (AC-INST-10, AC-INVOKE) use `adc-edge` / `adc-ingress` accordingly. |
| I-15 | `06` §9 lists `runtime.kagent.a2aBaseURL` and also `a2aHost`/`a2aPort` for `adc-kagent-a2a`. | 06 internal | Adopt `a2aHost`/`a2aPort`; `a2aBaseURL` withdrawn (§9.1). | RESOLVED — `06` uses `a2aHost`/`a2aPort` only (`06` I-06-17). |
| I-16 | `03` ADR-005, `05`, `06` still name the component `SecretWriter`; it now reads and writes, incl. existing entries. | 03/05/06 vs 00 §13.8 | Renamed `CredentialStore` (C5, §4.2.6, D-Q-22). | RESOLVED — `03` ADR-005, `05` §3.1, `06`, `07` renamed (`07` I-38; suite ID IT-SW kept for ID stability). |
| I-17 | Format/key of the proxy routing table not fixed by `06` §6. | 06 | ConfigMap `adc-inbound-routes`, key `routes.yaml` (§4.2.14, D-Q-26); kept as the proposed format, used by `07` goldens (IT-RA-17). | RESOLVED (proposed format; `07` I-39) |
| I-18 | `02` still lists invocation FRs (FR-080…FR-087) and webhook-to-console delivery. | 02 vs 00 §13.6 | Treated as withdrawn per `00` §13.6 (precedence); endpoints E20–E24, E31, E32 withdrawn. | RESOLVED — `02` FR-080…FR-086 and UC-9 marked withdrawn; FR-087–FR-089 restated for the proxy path. |
| I-19 | Field-level rule "harness profile admin-only" (DM-INV-27) is not in `02` FR-023's admin-only list. | 02 FR-023 vs 05 DM-INV-27 / 00 §13.1 | Enforced by PolicyEngine (`ReasonHarnessOverrideAdminOnly`, §4.2.2). | RESOLVED — `02` FR-023 lists the harness override and reason `harnessOverrideAdminOnly`. |
| I-20 | Q-31 (caller authentication) has no product decision. | 00 §13.6, 02 Q-31 | Proposal: webhooks via HMAC/shared secret; internal callers by asserted header + NetworkPolicy; external agent calls disabled (D-Q-20, D-Q-21). | OPEN — product owner. |
| I-21 | Q-30 (proxy deployable) has no product decision. | 02 Q-30 | Separate Deployment `adc-inbound-proxy`, sub-chart, Go (D-Q-19). | PROPOSED |
| I-22 | `02` UI-19 says no "not applied" indicator for reasoning, `05` reports `SettingsApplied=False, ReasoningDisabledByPlatform` when `reasoning.enabled=false`. | 02 UI-19 vs 05 §3.2 | Condition kept in status (API), UI shows it only on the Model detail page, not in Worker forms. | RESOLVED — `02` UI-19 and `05` §3.2 aligned (informational condition, Model detail page). |

---

Issues raised against this document by `07` §8 (`07` I-1…I-31) and resolved in earlier passes. Rows
that concerned the withdrawn invocation path are marked; all others remain valid with the
renames of this revision (CRD → console-object ConfigMap, SecretWriter → CredentialStore):

| Ref | Change in this document | Status |
|---|---|---|
| 07 I-1 | Runtime namespace renamed `adc-agents` → `adc-runtime` everywhere. | RESOLVED |
| 07 I-2, I-3, I-5, I-24, I-30, I-31 | §3.7, §7.4, §7.5, §9 aligned with `06`: header `X-ADC-Gateway-Token`, gateway tokens in secret/ESO via CredentialStore, ExternalSecrets `<a>-gw-token` / `adc-gwkeys-<c>`, EgressPolicy `<a>-egress`, port 8080, URL `/c/<connection>/<origin>/<path>`, separate AgentTemplate, ConfigMap key `prompt`. | RESOLVED |
| 07 I-4 | Max distinct Prompts 19 → 18 (now `18 − D`, §3.7). | RESOLVED |
| 07 I-6 | Stale `If-Match` → 409 `conflict` (FR-034). | RESOLVED |
| 07 I-7 | `*NotReadyError` → 409 `runtimeAgentNotReady`. | WITHDRAWN (2026-12-10; invocation path) |
| 07 I-8 | Async queue per FR-086. | WITHDRAWN (2026-12-10) |
| 07 I-9 | Canonical YAML per `05` §8.1. | RESOLVED |
| 07 I-10 | Connector IDs `<category>/<name>`; Helm keys `catalog.*`. | RESOLVED |
| 07 I-11 | Webhook message built from `Connection.spec.inbound.payload`; now by the Inbound Auth Proxy (P1). | RESOLVED (moved to C17) |
| 07 I-13 | Admission enforces envelope/writer rules (VAP, `05` §2.5); optional webhook. | RESOLVED (revised) |
| 07 I-14 | `flags` mirror of `spec.permissions`; conflicting write → 422. | RESOLVED |
| 07 I-15 | Reasoning status = `SettingsApplied=False` with `ReasoningNotSupported` / `ReasoningDisabledByPlatform`. | RESOLVED (revised) |
| 07 I-16 | Commit subjects use lowercase kind (`05` §8.3). | RESOLVED |
| 07 I-17, I-18, I-19 | Typed errors `*CSRFError`, `*AuditWriteError`, `*UnauthenticatedError{loginFailed}`; `CredentialStore.Put` replay semantics. | RESOLVED |
| 07 I-20 | Commit secret scan also checks hex and URL-encoded forms. | RESOLVED |
| 07 I-21 | Webhook path `<webhookExternalURL>/…`, served by the proxy. | RESOLVED (revised) |
| 07 I-22 | Duplicate delivery → 202 (proxy dedupe); rate limit counts failures only. Original invocation id no longer returned (no console invocation). | RESOLVED (revised) |
| 07 I-23 | Helm schema adopts `06` values (§9.1). | RESOLVED |
| 07 I-26 | GAP IDs canonical in `06`; §12 maps former IDs. | RESOLVED |
| 07 I-29 | `Deleting`/`Unknown` states (FR-134 / Q-16, `05` §2.4). | RESOLVED |
| 08 I-6 | Sync timeout → `Error/SyncTimeout` (§6.1). | RESOLVED (proposed) |
| 07 I-32 | `02` UI-20 added (overwrite confirmation for existing entries); D-Q-24 cites it. | RESOLVED |
| 07 I-33 | E4 `existing` + value without `overwriteExisting` → 409 `existingEntryOverwriteRequired` (`*OverwriteRequiredError`, §4.1, §4.3.3, §4.3.5); nothing committed or written. | RESOLVED |
| 07 I-34 | Proxy error model for P1–P3 (§4.3.5): `type`-URI-identified problems incl. 401 `externalAgentAuthNotConfigured`; 202 body `{taskId, traceId}`. | RESOLVED |
| 07 I-35 | Status-write failure: runtime apply continues, status degraded (§4.2.5 `PutStatus`, §6.4 row "Status namespace"). | RESOLVED |
| 07 I-36 | `GetStatus` absent → `(nil, nil)` (§4.2.5, `05` §10.1). | RESOLVED |
| 07 I-37 | Reveal objects in `adc-secrets` (I-13). | RESOLVED |
| 07 I-38 | CredentialStore naming in all documents (I-16). | RESOLVED |
| 07 I-39 | `routes.yaml` kept as the proposed key (I-17). | RESOLVED (proposed) |
| 07 I-43 | Commit verbs `write-value` (E13/E14) and `rotate` (E15) in `Mutation.Verb` and `05` §8.3. | RESOLVED |
| 07 I-44 | §7.5 VAP restrictions specified in `05` §2.5 ("Additional guard policies"). | RESOLVED |

## 12. Gaps and assumptions register

Runtime gaps are numbered **only** in `06-runtime-mapping.md` §10 (canonical GAP-01…GAP-32) and
its verification items §12 (V-1…V-23); spikes are `07` §6 (SP-xx). This document refers to them as
"06 GAP-xx". Gaps this design depends on (2026-12-10): GAP-01 (reasoning, R-11), GAP-05 (harness
change → Agent recreate), GAP-06 (HMAC → proxy), GAP-07 (per-agent egress authz), GAP-10 (invocation
mode/concurrency as runtime config only), GAP-17 (inference egress), GAP-18 (identity via proxy),
GAP-20 (rotation), GAP-26 (prompt propagation), GAP-27 (curl, R-12), GAP-28 (default template),
GAP-29 (existing entries / reveal, R-15), GAP-30 (inbound A2A through proxy, V-19), GAP-31
(kro/Crossplane backends, later), GAP-32 (no server-side schema, R-13). Withdrawn: GAP-08, GAP-16,
GAP-22; GAP-11 (push callbacks) is no longer a console concern.

Former IDs of this document map as follows:

| Former 04 ID | Topic | Canonical ID (06) | Spike (07) |
|---|---|---|---|
| GAP-01 | `apiKeyAuthentication` per route, key Secret layout, `sha256:` keys | GAP-07 (V-4, V-5) | SP-01 |
| GAP-02 | kagent placeholder-header replacement contract | GAP-07 (V-3) | SP-02 |
| GAP-03 | Model `baseUrl` origin with `egressPolicyRefs` | GAP-17 (V-13) | SP-03 |
| GAP-04 | ~~kagent push callbacks to in-cluster HTTP~~ | GAP-11 (no longer a console concern) | SP-04 |
| GAP-05 | trusted-proxy JWT header/claims (now minted by the proxy) | GAP-18 (V-9, V-10) | SP-05 |
| GAP-06 | AWS SigV4 per Connection Credential | GAP-19 | SP-06 |
| GAP-07 | rotated Secrets picked up without restart | GAP-20 | SP-07 |
| GAP-08 | token usage exposure | GAP-21 | SP-08 |
| GAP-09 | ~~A2A streaming event types~~ | GAP-16 (withdrawn) | — |
| GAP-10 | ~~`ListTasks` filtering/retention~~ | GAP-22 (withdrawn) | — |
| GAP-11 | trace propagation through Substrate egress | GAP-23 | SP-11 |
| GAP-12 | agent-name attribute on kagent spans | GAP-24 | SP-12 |
| GAP-13 | agentgateway tracing/access-log attribute names | GAP-25 | SP-13 |

Assumptions about external systems not covered by the research:

| ID | Statement | Needed for | Verification |
|---|---|---|---|
| ASM-01 | *Rescoped (2026-12-10):* the Inbound Auth Proxy forwards A2A JSON-RPC/SSE transparently (no A2A client SDK needed); agentgateway's `a2a` backend passes the identity header and rewrites the agent card with the external host. | C17 | 06 V-19, GAP-30. |
| ASM-02 | ArgoCD `Application.status` exposes `sync.revision`, `sync.status`, `health.status`, `operationState.phase/message`, per-resource `resources[].status`. | Lifecycle states | ArgoCD docs. |
| ASM-03 | ArgoCD honours annotation `argocd.argoproj.io/refresh` for on-demand refresh. | FR-133 | ArgoCD docs. |
| ASM-04 | *Revised:* ESO `PushSecret` can update selected properties of an existing entry with a deletion policy that never deletes it, and can delete console-managed entries (`deletionPolicy: Delete`). | FR-045, `00` §13.8 | 06 V-23, GAP-29. |
| ASM-05 | ESO `ExternalSecret` supports forced refresh via a `force-sync` annotation. | Rotation propagation, reveal | 06 V-1. |
| ASM-06 | The platform evaluates alert rules (Thanos Ruler or equivalent) and provides Grafana. | Alerts/dashboards | Platform team. |
| ASM-07 | OTel Collector contrib build with `filelog`, `prometheus`, `k8sattributes`, `transform`, `routing` connector, `prometheusremotewrite`, `otlphttp`. | §8.6 | Collector distribution choice. |
| ASM-08 | Platform's kagent installation watches `adc-runtime` and runs in `trusted-proxy` mode for MVP. | Runtime | Platform team. |
| ASM-09 | AWS API Gateway HTTP API integration timeout (≈30 s) limits long-running sync/streaming agent calls on the public agent host. | MVP ingress | AWS docs. |
| ASM-10 | ArgoCD tolerates controller-added `metadata.finalizers` on synced ConfigMaps (no OutOfSync, self-heal keeps them, prune waits for removal). | Deletion flow (§6.3) | 06 V-21. |
| ASM-11 | ESO reveal: an on-demand ExternalSecret for one entry becomes Ready within `secrets.reveal.timeout`. | E16 reveal | 06 V-23. |
| ASM-12 | The ValidatingAdmissionPolicy CEL of `05` §2.5 is accepted by the target Kubernetes version. | C8 | 06 V-20. |
| ASM-13 | kagent harness images contain `git`; `curl` is absent unless a fallback image is configured (`00` §13.4). | FR-103 | 06 V-14, GAP-27. |
| ASM-14 | The cluster CNI enforces NetworkPolicies (kind default CNI does not). | Proxy-bypass protection (R-03, §7.2) | Platform team. |
