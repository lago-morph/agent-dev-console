# 04 — Detailed Design (component level)

Status: **draft, proposed**. Every design choice here is a proposal that implements
`00-inputs.md` (authoritative; its §13–§17 "Decisions of 2026-12-10", rounds 1–5, supersede
anything earlier), `02-spec.md` (FR/UC/NFR/UI/Q IDs), `05-data-model.md` (console object model
and storage), `06-runtime-mapping.md` (generated runtime objects, Helm keys it introduced,
canonical GAP-01…GAP-36 and V-1…V-29 lists) and the proposed ADRs in
`03-architecture-decisions.md`. Terminology follows `01-glossary.md` exactly. Runtime facts are
taken only from `docs/research/kagent.md` (kagent `main` @ a7a377f2, `api.kagent.dev/v1alpha3`),
`docs/research/kagent-harness.md` (kagent @ 573be104), `docs/research/agentgateway.md`
(agentgateway v1.8.1, `agentgateway.dev/v1alpha1`) and the file-path citations in `06`.

*Revised (2026-12-10, `00` §13):* the console is **setup-only** (`00` §13.6: Invocation Service
C9, RuntimeClient C10, all invocation REST endpoints, sequences and telemetry withdrawn); an
**Inbound Auth Proxy** (C17, ADR-004) replaces the former Webhook Receiver (C11); console objects
are **ConfigMaps** behind `StorageBackend` / `ObjectCodec` / `StatusStore` (`05` §10.1, ADR-001);
associations are **contains** relations (`00` §13.5); Credentials are **read and written**,
including existing provider entries (C5 **Credential Store**, `00` §13.8).

*Revised (2026-12-10 r2–r5, `00` §14–§17):* this document was reworked again. Main changes:

* **Endpoint** (`00` §14.1, §15.1–§15.3, §17): new console kind for **inbound** calls; Connection
  is **egress only**. New Endpoint REST endpoints (E39–E44), PolicyEngine rules (admin-only
  create, adminEdit default, adminConnect governs subscribing, Worker adminRelate governs the
  subscription list), adapter sub-reconciler `EndpointSync` (ingress route per enabled side,
  DNS, Credential ExternalSecret, routing-table entry), Endpoint URLs
  `<base-url>/<endpoint>/<worker>-<model>` per Endpoint and side (C18), UI-21/UI-22.
* **Inbound Auth Proxy** (C17) rewritten per `06` §6.4: built by this project (`00` §14.4);
  type-based authentication (`open` none, `webhook` HMAC, `bearer-token` token), subscription
  check, mode enforcement from the A2A request form (`webhook` async only, `400
  modeNotAllowedForEndpointType`), verbatim path/query pass-through, no fan-out; identity
  `endpoint:<e>`.
* **Withdrawn:** the Connection template library (C12, E25–E27), the webhook part of
  Connections, GitRepository access modes and branch conventions, per-Worker harness selection,
  the per-Model LLM route and the Helm reasoning switch (Model effort is a dropdown with only
  `default`; inference goes directly through the kagent ModelConfig), the Worker invocation
  mode. Model names are free-form.
* **Helm values** adopt `06` §6.1 `inbound.*` and `runtime.kagent.harness` /
  `defaultTemplate` (§9.1, withdrawn keys listed there).

Withdrawn components, interfaces, endpoints and questions keep their IDs with the marker
**Withdrawn (2026-12-10)** or **Withdrawn (2026-12-10 r2–r5: reason)**; new items get new IDs.

Companion documents (not part of this file):

* `05-data-model.md` — the console's logical object model (Go types of Worker, Model,
  Connection, GitRepository, Prompt, Credential, Endpoint; schema version `v1alpha1`), the
  ConfigMap storage envelope (§2.0), status ConfigMaps (§2.4), the admission policy (§2.5),
  invariants DM-INV-xx, GitOps layout (§8) and the `StorageBackend` / `ObjectCodec` interfaces
  (§10.1). This document refers to those kinds by name and defines only API DTOs, component
  wiring and internal Go interfaces.
* `06-runtime-mapping.md` — field-level mapping of console kinds to kagent / agentgateway / ESO
  objects, including the inbound path (§6: ingress per Endpoint side, proxy processing, routing
  table `adc-inbound-routes`, per-Runtime-Agent inbound routes), the Model → ModelConfig mapping
  (§3.2) and the default AgentTemplate merge (§3.6.1). This document defines only the adapter's
  *interfaces*, sub-reconciler responsibilities and the decisions needed to make the interfaces
  precise.

Markers used in this document:

| Marker | Meaning |
|---|---|
| **(proposed)** | Design choice not decided by inputs; needs confirmation. |
| **06 GAP-xx** / **06 V-n** | Runtime gap or verification item, numbered canonically in `06-runtime-mapping.md` §10 (GAP-01…GAP-36) and §12 (V-1…V-29); spikes SP-xx in `07` §6. Must be verified by spike before implementation of the dependent part. Former IDs of this document are mapped in §12. |
| **ASM-nn** | Assumption about an external system not covered by the research (e.g. ArgoCD, ESO, IdP, external-dns behaviour). |
| **D-Q-nn** | Open design question (§10). |
| **Withdrawn (2026-12-10)** / **Withdrawn (2026-12-10 r2–r5: …)** | Item removed by the 2026-12-10 decisions (round given); ID kept for traceability. |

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

*Revised (2026-12-10 r2–r5):* inbound traffic enters per **Endpoint side** (internal / external
ingress Gateway from Helm `inbound.<side>.ingress`), always through the Inbound Auth Proxy; the
Connection template component (C12) and the per-Model LLM route are gone; inference goes from the Runtime Agent to
the inference endpoint as configured in the kagent ModelConfig (`06` §3.2).

```mermaid
flowchart LR
  subgraph Browser
    UI["Console UI (SPA)"]
  end

  subgraph Callers["Endpoint callers (outside the console)"]
    EXTSYS["External systems<br/>(webhook senders, A2A clients)"]
    INTC["Internal callers<br/>(A2A clients)"]
  end

  subgraph Edge["Ingress (per Endpoint side, Helm inbound.&lt;side&gt;.ingress)"]
    CF["dev: Cloudflare tunnel"]
    APIGW["MVP: AWS API Gateway"]
    AGWEDGE["external ingress Gateway adc-edge<br/>HTTPRoutes adc-ep-&lt;e&gt;-external"]
    AGWINT["internal ingress Gateway (e.g. adc-internal)<br/>HTTPRoutes adc-ep-&lt;e&gt;-internal"]
  end

  subgraph ADC["namespace adc-system"]
    subgraph APIPOD["Deployment adc-console"]
      API["Console API server"]
      AUTH["AuthN/AuthZ module<br/>(OIDC, roles, PolicyEngine)"]
      OS["Object Store<br/>(GitOpsWriter + StorageBackend reader + snapshot cache)"]
      CS["Credential Store<br/>(PushSecret / reveal ExternalSecret)"]
      EPR["Endpoint URL Resolver"]
      PR["Prompt Renderer"]
      AUD["Audit Logger"]
    end
    subgraph CTRLPOD["Deployment adc-controller"]
      CORE["Console controller core<br/>(ref resolution, Runtime Agent fan-out, StatusStore)"]
      RA["Runtime Adapter: kagent<br/>(sub-reconcilers incl. EndpointSync, InboundSync)"]
      ADM["Optional validating webhook<br/>(+ ValidatingAdmissionPolicy)"]
    end
    subgraph PROXYPOD["Deployment adc-inbound-proxy (separate deployable, built by this project)"]
      IAP["Inbound Auth Proxy<br/>(per-type auth, subscription check, mode enforcement, identity endpoint:&lt;e&gt;)"]
    end
    AGWIN["agentgateway Gateway adc-ingress<br/>(reachable only from the proxy)"]
    TEL["Telemetry wiring<br/>(OTel SDK, all Go components)"]
  end

  subgraph EXT["External dependencies (provided)"]
    IDP["IdP (OIDC)"]
    GIT["Git server (GitHub)<br/>GitOps repo"]
    ARGO["ArgoCD"]
    ESO["ESO + secret provider<br/>(secret/ESO)"]
    DNS["DNS automation (e.g. external-dns, proposed)"]
    KAG["kagent controller (A2A :8083)<br/>+ Runtime Agents (single harness adc-kagent)"]
    AGWEG["agentgateway egress Gateway adc-egress<br/>(:8080 Connection / GitRepository routes)"]
    OTC["OTel Collector"]
    LOKI["Loki"]
    THANOS["Thanos"]
    TEMPO["Tempo"]
    ORIG["External origins<br/>(GitHub API, EKS, ES, ...)"]
    LLM["Inference endpoints"]
  end

  UI -->|HTTPS console host| CF & APIGW
  EXTSYS -->|"HTTPS &lt;external base&gt;/&lt;e&gt;/&lt;a&gt;…"| CF & APIGW
  CF --> AGWEDGE
  APIGW --> AGWEDGE
  AGWEDGE -->|console host: /, /api, /auth| API
  AGWEDGE -->|"/&lt;e&gt;… → :8081 external listener"| IAP
  INTC -->|"&lt;internal base&gt;/&lt;e&gt;/&lt;a&gt;…"| AGWINT
  AGWINT -->|":8080 internal listener"| IAP
  IAP -->|"/&lt;e&gt;/&lt;a&gt;&lt;rest&gt;?&lt;query&gt; verbatim, identity JWT"| AGWIN
  AGWIN -->|"HTTPRoute &lt;a&gt;-inbound rule ep-&lt;e&gt;, a2a backend"| KAG
  API --- AUTH & OS & CS & EPR & PR & AUD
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
  RA -->|kagent + agentgateway + ESO objects, ingress routes per side, routing table| K8S
  K8S -.->|HTTPRoute hostnames| DNS
  ADM -.->|admission review| K8S
  IAP -.->|watch adc-inbound-routes + Secrets adc-cred-*| K8S
  KAG -->|egress: gateway origin only| AGWEG
  KAG -->|inference: ModelConfig base URL, key injected by kagent| LLM
  AGWEG -->|TLS + injected Credential| ORIG
  TEL --> OTC
  IAP -.->|OTLP| OTC
  KAG -.->|OTLP / stdout logs| OTC
  AGWEG -.->|OTLP traces, access logs, /metrics| OTC
  OTC --> LOKI & THANOS & TEMPO
```

The console (C1–C8, C13–C16, C18) is not on the agent-call path: no call arriving at an Endpoint
passes through `adc-console` or `adc-controller` (`00` §13.6, FR-182, NFR-031).

### 1.2 Component table

| # | Component | Kind | Deployment unit | Purpose (one line) | Main spec refs |
|---|---|---|---|---|---|
| C1 | Console UI | built | static assets served by `adc-console` | SPA for all UC flows (setup only) | UI-1…UI-22 (UI-10, UI-13 withdrawn) |
| C2 | Console API server | built | `adc-console` Deployment | REST API, BFF for the UI, mutation pipeline | FR-001…FR-187 |
| C3 | AuthN/AuthZ module | built (library in C2) | in `adc-console` | OIDC login, session, role resolution, PolicyEngine (contains relations, incl. Endpoint rules) | FR-001…FR-023, FR-177, FR-184, NFR-007 |
| C4 | Object Store | built (library in C2) | in `adc-console` | Git snapshot cache + GitOps commits (via ObjectCodec) + live/status reads via StorageBackend + ArgoCD status | FR-130…FR-137, FR-034 |
| C5 | Credential Store (secret/ESO) — *renamed from "Secret Writer"* | built (library) | in `adc-console`; linked into `adc-controller` for gateway tokens | Read and write Credential values (managed and existing entries, incl. Endpoint shared secrets and bearer tokens) via ESO PushSecret / ExternalSecret; delete managed entries | FR-040…FR-046, ADR-005 |
| C6 | Console controller core | built | `adc-controller` Deployment | Runtime-neutral reconcile loop: read through StorageBackend, resolve refs, render prompts, compute Runtime Agents and Endpoint subscriptions, write status via StatusStore, finalizers | FR-071…FR-076, FR-134, FR-176…FR-181 |
| C7 | Runtime Adapter (kagent) | built (plug-in to C6) | in `adc-controller` | kagent + agentgateway + ESO object generation; default AgentTemplate merge; Endpoint ingress routes per side, DNS hand-off, per-Runtime-Agent inbound routes and the proxy routing table; gateway tokens | ADR-002, ADR-003, ADR-004, ADR-007, ADR-008 |
| C8 | Admission policy (+ optional validating webhook) | built | ValidatingAdmissionPolicy objects (chart); optional webhook endpoint in `adc-controller` | In-cluster guard on ConfigMaps in `adc-objects`: writer identity, envelope, kind immutability; optional JSON Schema + DM-INV-05 | `05` §2.5, FR-030, FR-072 |
| C9 | Invocation Service | **Withdrawn (2026-12-10)** | — | The console does not invoke agents (`00` §13.6). | FR-080…FR-086 (withdrawn) |
| C10 | RuntimeClient (A2A) | **Withdrawn (2026-12-10)** | — | No runtime invocation client in the console (ADR-002, ADR-006). | — |
| C11 | Webhook Receiver | **Withdrawn (2026-12-10)** — replaced by C17 | — | Webhook verification moved to the Inbound Auth Proxy (ADR-004). | — |
| C12 | *(former template library for Connections)* | **Withdrawn (2026-12-10 r2: no Connection templates; only the Connection object, `00` §14.2)** | — | The `02` §4.11 list is a to-do list of Connections admins create with the normal Connection form. | FR-120, FR-121 (withdrawn) |
| C13 | Prompt Renderer | built (library) | linked into C2 and C6 | Deterministic prompt-chain rendering (preview == deployed) | FR-062…FR-067, FR-102, FR-112 |
| C14 | Audit Logger | built (library) | linked into C2 | Structured audit events to Loki stream | FR-160…FR-162 |
| C15 | Telemetry wiring | built (library) | linked into all Go components (incl. C17) | OTel SDK setup, propagation, standard attributes, redaction | FR-150…FR-155 |
| C16 | Helm chart | built | chart `adc` (+ sub-chart `adc-inbound-proxy`) | Installs C1–C8, C13–C18, VAPs, namespaces (incl. `adc-status`), ArgoCD Application, Gateways, the single Harness `adc-kagent` (this project's image) and the default AgentTemplate | FR-140…FR-144 |
| C17 | **Inbound Auth Proxy** (new 2026-12-10; *rewritten r2–r5*) | built by this project (`00` §14.4, FR-185) | separate Deployment `adc-inbound-proxy`, Service `adc-inbound` | Receives every call to an Endpoint; resolves Endpoint and Runtime Agent from the path; authenticates per Endpoint type; checks the subscription; enforces the modes the type serves; converts webhook deliveries to async A2A; forwards verbatim to agentgateway with identity `endpoint:<e>` | ADR-004, FR-170…FR-187, UC-10, UC-22, UC-23 |
| C18 | **Endpoint URL Resolver** (new 2026-12-10; *rewritten r2*) | built (library) | linked into C2 and C6 | Computes Endpoint URLs `<inbound.<side>.baseUrl>/<endpoint>/<worker>-<model>` per enabled side, Endpoint side base URLs and agent-card URLs from Helm values | FR-175, UC-18, UI-17, UI-22 |
| X1 | kagent | external | platform | Runtime: Agents, AgentTemplates, ModelConfigs, EgressPolicies, Harness, A2A listener | research/kagent.md, research/kagent-harness.md |
| X2 | agentgateway | external | platform | Egress Gateway (Connection / GitRepository routes, credential injection, per-agent authz); ingress Gateway `adc-ingress` behind the proxy; usable as side ingress Gateway (`adc-edge`) | research/agentgateway.md |
| X3 | ArgoCD | external | platform | Syncs GitOps repo `console/` (ConfigMaps) into namespace `adc-objects` | ADR-001 |
| X4 | ESO (+ secret provider) | external | platform | Materialises Secrets (ExternalSecret); pushes values (PushSecret) | ADR-005 |
| X5 | Git server (GitHub) | external | SaaS | Hosts the GitOps repo | FR-131 |
| X6 | IdP | external | SaaS / platform | OIDC provider; admin group claim | ADR-010 |
| X7 | OTel Collector → Loki / Thanos / Tempo | external | platform (dev: single collector) | Telemetry pipeline and backends | FR-150 |
| X8 | Ingress: Cloudflare tunnel (dev) / AWS API Gateway (MVP) in front of the side ingress Gateways | external | platform | Public HTTPS entry; must preserve path/query and not buffer SSE (`06` V-27) | FR-143, FR-176 |
| X9 | DNS automation (e.g. external-dns) (*new r2, proposed*) | external | platform | Publishes the side hostnames of generated ingress routes into the Helm-configured zones (`06` §6.2, GAP-33, V-26) | FR-176 |

### 1.3 Adjustments to the expected component list (with justification)

1. **Console controller core (C6) split from Runtime Adapter (C7).** NFR-011/NFR-012 require that
   adding a runtime only requires a new adapter. Reference resolution, prompt rendering, Runtime
   Agent naming, Endpoint subscription resolution, finalizers and status writing are
   runtime-neutral and live in C6; C7 implements the `RuntimeAdapter` interface (§4.2.8) and
   nothing else. With the `kro`/`crossplane` storage backends parts of C7 move into compositions
   (`05` §10.1 `ComposesRuntimeObjects`); the interface stays the boundary.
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
5. **Inbound Auth Proxy (C17) is a separate deployable, built by this project** (`00` §14.4,
   FR-185): it is on the data path of every call to an Endpoint, must stay up while the console is
   down or being upgraded, scales with traffic, and needs neither git nor console-API rights —
   only its routing table and Endpoint Credential Secrets. The console's part is to *produce its
   configuration* (C7 `EndpointSync` + `InboundSync`, `06` §6.5). The routing table contains no
   proxy-specific concept beyond what `06` §6.5 defines, so replacing the proxy by another API
   gateway after the MVP changes only the table consumer (FR-185, NFR-010).
6. **Endpoint URL Resolver (C18) is a library** shared by the API (display, E37, E44) and the
   controller (status `runtimeAgents[].endpointUrls`, `Endpoint.status.sides` / `subscribers`),
   so both always show the same URLs.
7. **Admission is declarative** (ValidatingAdmissionPolicy on ConfigMaps — no server needed) plus
   an **optional** validating webhook (`storage.configmap.validatingWebhook.enabled`, default
   false) that runs the JSON Schema and the Runtime Agent name-collision check (DM-INV-05). User
   authorization cannot be enforced at admission because ArgoCD is the applier (§7.2).
8. **No console database** (FR-130) and **no invocation state** (`00` §13.6). Idempotency keys are
   bounded in-memory caches (documented loss on restart).
9. **No template library for Connections** (*new r2*, `00` §14.2): the former C12 is withdrawn;
   the `02` §4.11 to-do list is fulfilled by admins with the normal Connection / GitRepository
   forms.

---

## 2. Implementation languages and frameworks (proposed)

| Component | Language / framework (proposed) | Justification |
|---|---|---|
| C2 API server, C3, C4, C5, C13, C14, C18 | **Go 1.24+**, stdlib `net/http` (1.22+ pattern mux) or `chi`; **oapi-codegen** server stubs from the OpenAPI document (§4.3); `coreos/go-oidc/v3` + `golang.org/x/oauth2`; `go-git/v5` for git (shell-out to `git` CLI as fallback for large repos); `client-go` informers via `controller-runtime` cache; `santhosh-tekuri/jsonschema` (or equivalent) + `cel-go` for the `05` JSON Schema + CEL rules | Same language as kagent/agentgateway controllers and Kubernetes ecosystem; single static binary; first-class OTel SDK; contract-first API keeps UI and server types in sync. |
| C6 controller core, C7 adapter, C8 optional webhook | **Go + controller-runtime** (kubebuilder layout), server-side apply with field managers, `envtest` for tests | Standard for Kubernetes controllers; leader election, informers, field indexes, finalizers out of the box. kagent/agentgateway Go API types can be imported (or applied as unstructured to avoid version coupling — D-Q-01). |
| C9 Invocation Service, C10 RuntimeClient | **Withdrawn (2026-12-10)** | — |
| C17 Inbound Auth Proxy | Go, stdlib `net/http` + `httputil.ReverseProxy` (streaming pass-through with `FlushInterval: -1` for SSE; `Rewrite` hook that copies `URL.RawPath`/`RawQuery` unchanged so the path remainder and query are forwarded verbatim, FR-187), `crypto/hmac`, `crypto/subtle`, `client-go` informers for its routing table and Secrets; a minimal hand-written JSON-RPC peek (method + `params.configuration.returnImmediately`) for mode enforcement on `webhook` Endpoints and an A2A `SendMessage` builder for webhook conversion (ASM-01) | Built by this project for the MVP (`00` §14.4, D-Q-19 resolved); small, hardened, low-latency; shares the telemetry library; no console dependencies. Replaced after the MVP by another API gateway consuming the same routing table (FR-185). |
| C1 Console UI | **React 19 + TypeScript + Vite**; TanStack Query (server cache, ETag handling); React Router; `openapi-typescript` generated types; CodeMirror 6 (prompt editing); dnd-kit (chain reordering); native `EventSource` for the status watch stream; Playwright + Vitest | Mainstream, typed, good accessibility tooling (UI-16); generated types prevent drift from API. |
| C8 static rules | Kubernetes **ValidatingAdmissionPolicy** (CEL) shipped in the Helm chart (`05` §2.5) | No extra runtime component; works when the controller is down. |
| C15 Telemetry | OTel Go SDK (traces, metrics via OTLP), `log/slog` JSON handler with trace correlation; browser: `@opentelemetry/sdk-trace-web` (optional, D-Q-12) | OTLP everywhere matches FR-150 and ADR-009. |
| C16 Helm chart | Helm 3, `values.schema.json` generated from the commented values (§9.1) | FR-140/FR-144 startup validation also enforced at `helm install`. |

Repository layout (proposed): one Go module `github.com/<org>/adc` with `cmd/adc-console`,
`cmd/adc-controller`, `cmd/adc-inbound-proxy`, `pkg/api` (OpenAPI + generated),
`pkg/authz`, `pkg/objectstore`, `pkg/storage` (StorageBackend + `configmap` backend, `05` §10.1),
`pkg/credentials`, `pkg/runtime` (interfaces), `pkg/runtime/kagent` (adapter), `pkg/endpoints`,
`pkg/inbound` (proxy), `pkg/prompt`, `pkg/audit`,
`pkg/telemetry`; `web/` (UI); `charts/adc` (+ `charts/adc-inbound-proxy`).

---

## 3. Component specifications

Namespaces used below (configurable, §9.2; authoritative list `06` §1.1): `adc-system` (console
components, Inbound Auth Proxy and its routing table, side ingress Gateways and the generated
Endpoint ingress routes `adc-ep-<e>-<side>`, the Gateway `adc-ingress` behind the proxy and the
per-Runtime-Agent inbound routes, Endpoint Credential ExternalSecrets), `adc-objects`
(console-object ConfigMaps, synced by ArgoCD), `adc-status` (status ConfigMaps written by C6, not
managed by ArgoCD), `adc-secrets` (Credential push/reveal Secrets, PushSecrets, gateway tokens),
`adc-runtime` (kagent objects, inference Credential Secrets), `adc-egress` (agentgateway egress
objects for Connections and GitRepositories). Metric names use the prefix `adc_`; all metrics
also carry the OTel resource attributes `service.name`, `service.version`, `k8s.namespace.name`,
`k8s.pod.name`.

Common log fields (all components, §8.4): `ts`, `level`, `msg`, `service`, `trace_id`, `span_id`,
`component`, plus the component-specific fields listed below.

### 3.1 C1 Console UI (SPA)

* **Responsibilities:** all screens UI-1…UI-22 (UI-10 and UI-13 withdrawn); form validation
  mirroring server rules (names, sizes, derived Runtime Agent ids, collision warnings); greying-out
  driven by the server-computed `allowedActions` on each resource (never computes authorization
  itself, FR-005); lock display of contained lists when the **containing** object has adminRelate
  set (UI-6, incl. the Worker's Endpoint subscription list and an Endpoint's Credential); prompt
  chain editor and live preview (calls the render endpoint, debounced 150 ms, NFR-045);
  sync-progress badges using the `/api/v1/watch` SSE stream (lifecycle events only); ETag/If-Match
  handling and 409 reload/diff (UI-14); telemetry deep links from URL templates provided by
  `/api/v1/config` (UC-15, UI-11).
* **Setup-only screens (2026-12-10; revised r2–r5):**
  * **Endpoints section (UI-1) — Endpoint form (UI-21):** name with live validation (FR-171,
    reserved names rejected); type selector `open` / `webhook` / `bearer-token` showing the modes
    the type serves (`open`, `bearer-token`: async, sync, sync-streaming; `webhook`: async only,
    FR-186); Credential field only for `webhook` and `bearer-token` with "Generate" (one-time
    reveal, E39 `generateCredential`) or "Select existing" (Credential picker filtered by the
    matching type, DM-INV-34; Credentials already used by another Endpoint marked, DM-INV-35);
    checkboxes `Internal` / `External` (External disabled with a hint when
    `inbound.external.baseUrl` is not configured, from E2; "Disabled" indicator when neither is
    set), visually separate from the permission checkboxes next to Save; for `webhook` the
    optional external-system configuration URL and the signature / delivery-id / payload settings
    (`05` §3.8, collapsed "Advanced"); warning for `open` + `External` (proposed, Q-36 f). Create
    is offered only to admins (admin-only kind, proposed).
  * **Endpoint detail (UI-22):** type, served modes, enabled sides with ingress and DNS state per
    side (`status.sides[]`, FR-176), proxy configuration state (`ProxyConfigLoaded`), "Disabled"
    badge (informational, DM-Q-19), list of subscribing Workers and, per subscribed Runtime
    Agent, its Endpoint URL(s) with copy buttons (E44); "used by" count in the list view (UI-2);
    delete blocked while subscribed, with the hint to disable instead (UI-15, FR-183).
  * **Worker form (UI-7):** Endpoints picker (subscriptions) showing each Endpoint's type, served
    modes and enabled sides, disabled Endpoints marked, adminConnect Endpoints greyed out for
    users (UI-5); locked when the Worker has adminRelate (UI-6). Models multi-select with derived
    Runtime Agent ids `<worker>-<model>` (e.g. `review-alpha`, `review-beta`). No
    invocation-mode selector (withdrawn r4) and no harness selector: the platform harness and the
    default AgentTemplate's MCP tools and Skills are shown read-only (E38, FR-077, FR-079).
  * **Endpoint URLs (UI-17, UC-18):** the Worker page lists, per Runtime Agent and subscribed
    Endpoint, readiness, the Endpoint type and served modes, and the URL
    `<base-url>/<endpoint>/<runtime-agent-id>` for each enabled side (from E37) with copy buttons
    and the agent-card URL (not for `webhook` Endpoints), plus a short caller hint per mode (A2A
    request form, `06` §7). Subscriptions to disabled Endpoints are listed as "disabled" without
    URLs; no URLs when the Worker has no Models (UC-8) or no enabled subscribed Endpoint; a
    non-routed pair shows its URL with the status reason (UC-18).
  * **Write-access reminder (UI-18, FR-113):** the GitRepository form shows, when its egress
    rules allow writing (e.g. a `git-receive-pack` POST rule), a reminder to configure branch rules
    in the repository and/or scope the token; the console does not prescribe or enforce branch
    names. No other branch-related validation.
  * **Model effort (UI-19, FR-054):** dropdown with the single entry `default` and the hint that
    no thinking/effort parameters are sent and the provider default applies. Model names are
    free-form (no naming hints derived from provider or effort).
  * **Credential source (UC-2, FR-046):** "new value" vs "existing secret/ESO entry" (store,
    key, properties); existing entries can be revealed and written like managed ones; a pinned
    version is shown read-only; overwrite confirmation for existing entries (UI-20).
* **Withdrawn (2026-12-10):** invocation/chat panel (UI-10), Activity/Invocations section,
  invocation SSE handling. **Withdrawn (2026-12-10 r2–r5):** the template gallery (UI-13), the
  inbound-webhook part of the Connection form and its URL display, the harness selection on the
  Worker form, the reasoning-level selector and the platform reasoning notice on the Model page,
  the Worker invocation-mode selector.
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
  (below) for every write; serve Endpoint-URL and platform-harness reads (E37, E38, E44); expose
  `/healthz`, `/readyz`, `/metrics`; host the GitOps-repo push hook (`/hooks/gitops`); emit audit
  events. *Withdrawn (2026-12-10):* the A2A push-notification callback `/internal/a2a/push/{token}`
  and all invocation handling.
* **Mutation pipeline** (identical for all kinds; each step is a span):
  1. `authn` — session cookie or bearer token → `Principal` (C3).
  2. `decode` — strict JSON decode (unknown fields rejected — e.g. a withdrawn `invocationMode`
     or `runtime` field on a Worker is 422 `InvalidSpec`, `05` §3.6), size limits.
  3. `load` — `ObjectStore.Get` current object + snapshot commit `C0`; check `If-Match`
     (stale version → 409 `conflict`, FR-034) early for fast failure.
  4. `default` — kind defaults incl. flags (FR-011; Endpoint: adminEdit set, proposed), JSON
     Schema defaults (`05` §2.2; Endpoint `internal: true`, `external: false` on create,
     proposed; webhook signature defaults). *(The former Helm Worker defaults for invocation mode
     and harness: Withdrawn 2026-12-10 r2/r4.)*
  5. `validate` — envelope-independent JSON Schema + CEL rules of the kind (`05` §2.5, via
     `ObjectCodec.Schema`), names (FR-030, FR-171 incl. reserved Endpoint names DM-INV-39),
     immutability (FR-032), references exist (FR-035, DM-INV-06 incl. `endpointRefs` and the
     Endpoint `credentialRef`), Runtime Agent ids/collisions (FR-072), rule ambiguity (FR-093),
     adapter capabilities (max distinct Prompt refs `18 − D`, §4.2.8), size limits (FR-067),
     Credential type compatibility (DM-INV-14, DM-INV-34), Endpoint Credential presence
     (DM-INV-33), one Endpoint per Credential (DM-INV-35), `external: true` only with
     `inbound.external.baseUrl` configured (DM-INV-37), subscription list unique (DM-INV-38).
  6. `authorize` — `PolicyEngine.AuthorizeChange(principal, before, after)` (contains relations,
     FR-017–FR-021, FR-177, FR-184, §4.2.2).
  7. `secrets` — only for Credential value operations (incl. a Credential generated together with
     an Endpoint, E39): `CredentialStore.Put/Generate` **before** the commit for `managed` entries
     (compensating `Delete` if the commit ultimately fails for a newly created value); for
     `existing` entries the commit comes first (§4.3.5 E13–E16).
  8. `commit` — `GitOpsWriter.Commit(ChangeSet)` with manifests produced by
     `StorageBackend.Codec().Encode`; inside the commit transaction steps 5–6 are **re-executed
     against the tree being committed onto** (closes TOCTOU, UC-7 7a/7b, §6.2).
  9. `audit` — `AuditLogger.Record` (sync, before response).
  10. `refresh` — best-effort ArgoCD refresh request (FR-133), async, never fails the request.
  11. `respond` — 200/201/202 with the new representation, `ETag`, `X-ADC-Commit`, lifecycle
      state `Committed`.
* **Owned data:** none persistent; in-memory: git snapshot (via C4), session-key material,
  idempotency cache.
* **Dependencies:** C3, C4, C5, C13, C14, C18; Kubernetes API (target cluster); IdP; git
  server. No dependency on kagent or the Inbound Auth Proxy.
* **Deployment unit:** Deployment `adc-console` (port 8080 HTTP behind ingress, 9090 metrics,
  8081 health). ServiceAccount `adc-console`.
* **Scaling/HA:** MVP 1 replica (NFR-030). The design is multi-replica-safe: git writes use
  non-fast-forward retry (§6.2); read-your-writes across replicas via `X-ADC-Min-Commit` (§6.1).
  PDB `minAvailable: 0` for MVP.
* **Failure modes:** see §6.4 matrix. Summary: git down → writes 503 `gitUnavailable`, reads from
  last snapshot with `X-ADC-Snapshot-Age`; secret/ESO down → Credential value ops 503; Kubernetes
  API down → status shows `Unknown`, writes still commit; IdP down → no new logins, existing
  sessions continue until expiry. kagent, proxy, ingress or DNS outages do not affect the API
  (they show only in status).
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
    permission matrix (§5 of spec, incl. the Endpoint rows; NFR-007), plus `allowedActions`
    computation for the UI.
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
    referrers, FR-031, "used by" counts UI-2; for an Endpoint: its subscribing Workers, FR-183);
    Runtime Agent id index (FR-072); Credential → Endpoint index (DM-INV-35). *(The former
    webhook-path index: Withdrawn 2026-12-10 r2 — the Endpoint name is unique per kind.)*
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
    Model, Connection, GitRepository, Prompt, Credential, Endpoint; `console/README.md` (generated,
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
  * **Write** (create with value, update, rotate, generate an Endpoint shared secret or bearer
    token), `managed` and `existing`: write Secret `adc-push-<cred>` in `adc-secrets` (keys =
    console property names: `value`, or `username`/`password`; `previous` during a rotation
    overlap window of an Endpoint Credential) and apply ESO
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
    hex|base64url); only for `managed` Credentials with `generation.mode: random` — always for
    `webhook-shared-secret` (DM-INV-29), optionally for `bearer-token` Credentials used by
    `bearer-token` Endpoints (`05` §3.8 example 2). During `spec.rotation.overlapSeconds` the old
    value is kept in property `previous` with `previousUntil` (Q-13, `05` DM-Q-6); the Inbound Auth
    Proxy accepts both while it is present (`06` §3.1).
  * **Delete** (FR-045, DM-INV-24): `managed` → remove the provider entry (PushSecret deletion
    policy or provider API, `06` GAP-29) and the push Secret; `existing` → remove only the push
    Secret/PushSecret, **never** the provider entry.
  * **Read-only entries:** `remoteRef.version` pinned → value writes rejected with
    `*ValueReadOnlyError` (409 `valueReadOnly`, DM-INV-32).
  * The **git-side** effect of a value write (bump of `spec.valueVersion` and annotations
    `console.adc.dev/value-written-at|by`, commit verb `write-value` for E13/E14 and `rotate` for
    E15, `05` §3.1/§8.3) is performed by
    the API via the Object Store, not by C5.
* **Gateway tokens:** the same library is linked into `adc-controller`, where C7 writes
  per-Runtime-Agent gateway tokens (`<secrets.remoteKeyPrefix>gateway-tokens/<a>`, `06` §2.4).
  These are system values (`managed`, label `console.adc.dev/type=gateway-token`): no Credential
  object, never revealed through the API. *(Per-Model gateway keys: Withdrawn 2026-12-10 r3 — the
  per-Model LLM route is withdrawn, `06` §3.2.)*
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
    edits) and report `Valid=False` with the `05` §2.4.1 reasons; invalid Workers and Endpoints
    keep their last-known-good runtime objects.
  * Build a fully resolved **desired snapshot** per Worker (`WorkerDesired`, §4.2.8): contained
    Models, Connections, GitRepositories, Credentials, rendered prompt (via C13), Runtime Agent
    ids (`<worker>-<model>`, FR-071), Endpoint subscriptions (`endpointRefs`, resolved to the
    enabled Endpoints and their sides) and Endpoint URLs (via C18).
  * Build a desired snapshot per **Endpoint** (`EndpointDesired`, §4.2.8): type, derived modes
    (FR-186), enabled sides from the flags and the Helm side configuration (ingress, DNS), the
    Credential Secret name, webhook settings, and its subscribers (Worker × Runtime Agent pairs
    of Workers whose `endpointRefs` contain it and whose kagent `Agent` exists).
  * Build the **routing table** (`inbound.RouteTable`, §4.2.14) from all valid enabled Endpoints
    and all (Endpoint, Runtime Agent) subscription pairs of one snapshot and hand it to
    `RuntimeAdapter.ApplyInbound` (debounced 1 s).
  * Field indexes for reverse lookups so that a change to a Prompt/Model/Connection/GitRepository/
    Credential/Endpoint re-enqueues every containing Worker (FR-052, FR-066, FR-101) and every
    affected Endpoint (a Worker's subscription or Model change re-enqueues its Endpoints for
    `status.subscribers`); watch the default AgentTemplate and the Harness `adc-kagent` (via C7
    `SetupWatches`) so platform changes regenerate dependent Runtime Agents (`06` §3.6.1).
  * Credential rotation propagation: on `spec.valueVersion` > `status.observedValueVersion` call
    `RuntimeAdapter.RefreshCredential` (UC-14).
  * **Finalizers on object ConfigMaps** (the VAP lets the controller change `metadata.finalizers`
    only, `05` §2.5 rule 2): `console.adc.dev/in-use` on Model, Connection, GitRepository, Prompt,
    Credential and Endpoint while contained by any object (DM-INV-22), and
    `console.adc.dev/runtime-cleanup` on objects with generated runtime objects (DM-INV-23, `06`
    §1.4; Endpoint: ingress routes and its routing-table entry). ArgoCD interaction `06` V-21.
  * **Write status through `StorageBackend.Status()`** — with the `configmap` backend one status
    ConfigMap per object in `adc-status` (same name `<kind>.<name>`, key `status.yaml`, annotation
    `console.adc.dev/object-uid`, `05` §2.4): `observedSpecHash` (SHA-256 of `spec.yaml`; replaces
    `metadata.generation`), `observedChangeId`, `runtimeSpecHash`, `sync`, `phase`, conditions
    `Synced`, `Valid`, `ReferencesResolved`, `RuntimeReconciled`, `Ready` (+ kind-specific:
    Credential `SecretResolved`, `ValueWritable`; Model `SettingsApplied`; Worker
    `RuntimeAgentsReady`, `InboundRoutesAccepted`, `EgressApplied`, `PromptRendered`; Endpoint
    `Enabled`, `IngressReady`, `DNSReady`, `ProxyConfigLoaded`, `05` §3.8), per-Runtime-Agent
    entries for Worker incl. `endpointUrls[]` (FR-075, FR-078, FR-175), Endpoint `enabled`,
    `modes`, `sides[]`, `subscribers[]`, `proxyConfigHash`, `usedBy` (`05` §3.8),
    `Credential.status.materializations` and `observedValueVersion`. A flag- or description-only
    change leaves `runtimeSpecHash` unchanged and triggers no runtime work.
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
  write conflict (object deleted and recreated, `object-uid` changed) → status ConfigMap replaced;
  proxy `/status` unreachable → Endpoint `ProxyConfigLoaded=False, ProxyNotReady` (`Degraded`),
  nothing else changes.
* **Telemetry:** spans `adc.reconcile` (attrs `adc.kind`, `adc.name`, `adc.reconcile.result`);
  metrics `adc_reconcile_total{kind,result}`, `adc_reconcile_duration_seconds{kind}`,
  `adc_objects{kind,state}` (gauge), `adc_runtime_agents{state}` (gauge),
  `adc_endpoint_subscriptions{endpoint}` (gauge, routed pairs), `adc_status_writes_total{kind,outcome}`;
  controller-runtime default metrics; log fields `kind`, `name`, `spec_hash`, `result`,
  `requeue_after`.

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
| **CredentialSync** † | Credential | ESO `ExternalSecret` `adc-cred-<credential>` per consumer namespace — `adc-runtime` (Model inference keys, *revised r3*), `adc-egress` (Connection/GitRepository bindings) and `adc-system` (Endpoint Credentials — webhook shared secrets and bearer tokens — read by C17, keys `value` and, during an overlap, `previous`) — reading `source.remoteRef`; created only where a consumer exists; reported in `status.materializations` | ADR-005, `05` §3.1, `06` §3.1 |
| **ModelSync** † (*rewritten r3*) | Model | kagent `ModelConfig` `adc-model-<m>` (provider enum, `model`, `anthropic.baseUrl` = `spec.endpoint` if set, `apiKeySecret: adc-cred-<cred>` / `apiKeySecretKey: value` materialised in `adc-runtime`, `maxTokens`, sampling/caching, `stream: true`); `effort: default` maps to **nothing** (no thinking/effort fields exist in kagent). Inference traffic goes directly from the Runtime Agent through kagent's model client (key injected by kagent). *(Per-Model LLM route, gateway key, `-claude` ModelConfig variant and the reasoning switch: Withdrawn 2026-12-10 r2–r3.)* | ADR-003, ADR-008, `06` §3.2 |
| **PromptSync** † | Prompt | ConfigMap `adc-prompt-<p>` (key `prompt`, label `kagent.dev/prompt-library: "true"`), generated **only while** at least one Worker with at least one Runtime Agent contains the Prompt | ADR-007, `06` §3.3 |
| **ConnectionSync** † (incl. GitRepository) | Connection / GitRepository | in `adc-egress`, per used origin `<o>`: `AgentgatewayBackend` `<c>-<o>`, `HTTPRoute` `<c>-<o>` (listener `http`; one named rule per path rule: path-prefix + method match, `URLRewrite`, header strip), access `AgentgatewayPolicy` `<c>-<o>-access` (`traffic.apiKeyAuthentication`), credential `AgentgatewayPolicy` `<c>-<o>-<r>-cred` per rule with a binding (`backend.auth`); ExternalSecret `adc-gwkeys-<c>`. A GitRepository is translated exactly like a Connection (thin shell, `00` §14.3) and adds only its clone instructions. *(Inbound webhook objects on Connections: Withdrawn 2026-12-10 r2.)* | ADR-003, `06` §3.4–§3.5 |
| **WorkerSync** | WorkerDesired | per Runtime Agent `<a>` = `<worker>-<model>`: kagent `AgentTemplate` `<a>` = **merge** of the single default AgentTemplate `runtime.kagent.defaultTemplate.name` (`06` §3.6.1: console owns `modelConfig`, `description`, `systemPrompt`, `promptTemplate` — console data sources appended after the default's; `tools`, `skills`, `plugins`, `outputSchema*` and unknown fields copied verbatim; a default `systemPrompt` is ignored with Worker warning `DefaultTemplateFieldIgnored`) and `Agent` `<a>` (`template.ref: <a>`, `harnessRef.name: <runtime.kagent.harness.name>` — the same for every Worker, `egressPolicyRefs: [<a>-egress]` only with Connections/GitRepositories); per Worker: ConfigMap `adc-worker-<w>` (inline text, `connections`, `git.<c>`) | ADR-007, ADR-008, `06` §3.6, §5 |
| **EndpointSync** (*new r2*) | EndpointDesired | in `adc-system` (or the side Gateway's namespace): per enabled side whose Helm side config has an `ingress`: Gateway API `HTTPRoute adc-ep-<e>-<side>` (parentRef `inbound.<side>.ingress.gateway`, hostname `inbound.<side>.ingress.hostname`, `PathPrefix <basePath>/<e>`, backend `adc-inbound` port `inbound.proxy.ports.<side>`, no rewrite); DNS: nothing generated per Endpoint — with `inbound.<side>.dns.provider: external-dns` the route's `hostnames` are published by external-dns (proposed, `06` §6.2, GAP-33, V-26); the Endpoint Credential's ExternalSecret via CredentialSync; the Endpoint's entry in the routing table (via InboundSync). Clearing a side flag deletes that side's route; disabling deletes both (desired-set diff). | ADR-004, `06` §3.7, §6.2 |
| **InboundSync** (*rewritten r2–r5*) | RouteTable (all Endpoints + subscriptions) and WorkerDesired | in `adc-system`: per Runtime Agent whose Worker subscribes to ≥ 1 enabled Endpoint: `HTTPRoute <a>-inbound` on Gateway `adc-ingress` with **one rule `ep-<e>` per subscribed enabled Endpoint** (`PathPrefix /<e>/<a>` → `URLRewrite ReplacePrefixMatch /agents/adc-runtime/<a>`, backend `AgentgatewayBackend adc-kagent-a2a`; the remainder and query pass verbatim); `AgentgatewayPolicy <a>-inbound-limits` (`traffic.rateLimit.concurrency`) when `maxConcurrentInvocations` is set (VERIFY `06` V-22); the **routing table** ConfigMap `adc-inbound-routes`, key `routes.yaml` (`06` §6.5; §4.2.14): enabled Endpoints (type, sides, modes, Credential Secret name, webhook settings, per-Endpoint hash) and one route per (Endpoint, Runtime Agent) subscription — nothing else is routed (no fan-out) | ADR-004, ADR-006, `06` §6.3, §6.5 |
| **GatewayToken** | Runtime Agents with egress | per Runtime Agent with at least one Connection/GitRepository: 256-bit token written via C5 to `<secrets.remoteKeyPrefix>gateway-tokens/<a>`; ExternalSecret `<a>-gw-token` (`adc-runtime`); kagent `EgressPolicy` `<a>-egress` (single destination = egress gateway origin, header injection from `<a>-gw-token`); key `<a>` in ExternalSecret `adc-gwkeys-<c>` (`adc-egress`) for every attached `<c>` | ADR-003, `06` §2.4, §4 |
| **Status** | kagent `Agent.status.conditions` (`Accepted`, `EgressPoliciesApplied`, `ResolvedRefs`, `Compatible`, `Ready`), `ModelConfig.status`, ExternalSecret/PushSecret status, HTTPRoute `Accepted`/`ResolvedRefs` (egress routes, `<a>-inbound`, `adc-ep-<e>-<side>`), DNS state per side (proposed source: external-dns / resolver check, V-26), proxy `:9090/status` loaded table hash and per-Endpoint hashes | `RuntimeStatus` returned to C6 | `06` §8 |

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
* **Inference** (*revised 2026-12-10 r3*, ADR-003/ADR-008, `06` §3.2): runtime-managed again —
  `ModelConfig` carries the provider base URL (or the provider default) and the inference key
  from `adc-cred-<cred>` in `adc-runtime`; kagent injects the key (`x-api-key`) and adds the
  model origin to the agent's egress destinations itself (**06 GAP-17/V-13**). Inference does not
  pass agentgateway. *(The per-Model LLM route on a second egress listener: Withdrawn r3; kept in
  `06` §3.2.1 as a future option only.)*
* **Model effort** (`00` §15.4, FR-054): required field with the single value `default`, mapped to
  nothing (no thinking/effort parameters are sent). Adding values later is an enum extension plus
  a ModelConfig mapping once upstream kagent supports them (`06` §3.2, GAP-01); the adapter then
  reports `Capabilities.EffortValues`. Model names are free-form and never parsed (`00` §16.1).
* **Prompt chain mapping:** one `dataSources` entry per *distinct* Prompt ConfigMap plus one for
  `adc-worker-<w>`, alias = ConfigMap name, appended after the default template's data sources;
  `systemPrompt` contains only `{{include "<configmap>/<key>"}}` lines. Inline text is **never**
  written into `systemPrompt` directly (template-injection safety). Limit: `dataSources`
  MaxItems=20 ⇒ max **18 − D** distinct Prompts per Worker, where D is the number of data sources
  of the default AgentTemplate (`05` DM-INV-21, `06` §5.3), exposed as
  `Capabilities.MaxDistinctPromptRefs` and validated by the API.
* **Harness** (`00` §13.1, §14.5, §15.5, ADR-008): **one harness for all Workers** — the Harness
  `runtime.kagent.harness.name` (default `adc-kagent`, multi-provider kagent harness) rendered by
  the chart with **this project's own image** `runtime.kagent.harness.image` (layered on the
  kagent Go ADK `golang-adk` image adding `curl`, `jq`; digest-pinned, rebuilt per kagent release,
  `06` §5.2.1, V-28). Because the name is constant, an image change updates only the Harness spec
  and never recreates Agents (`harnessRef` is immutable in kagent). *(Per-Worker harness
  selection, its admin-only rule and the Agent recreation on harness change: Withdrawn 2026-12-10
  r2.)*
* **Agent tools** (`00` §13.4, §15.5, FR-103): the generated instructions may name `git`, `curl`
  and `jq`, all present in this project's harness image (`06` GAP-27 resolved).
* **Inbound path** (`06` §6): the adapter never sees request traffic; it produces the ingress
  routes per (Endpoint, enabled side), the per-Runtime-Agent inbound routes (one rule per
  subscribed enabled Endpoint) and the routing table. A disabled Endpoint produces none of them,
  so every URL on it answers 404 at the proxy (and agentgateway has no rule either, defence in
  depth).
* **Responsibilities summary:** translate; never call A2A (the console does not invoke); never
  read git; never serve inbound traffic.
* **Owned data:** all objects labelled `managed-by=adc-runtime-adapter` in `adc-runtime`,
  `adc-egress` and `adc-system` (Endpoint ingress routes `adc-ep-<e>-<side>` — or in the side
  Gateway's namespace if configured —, inbound HTTPRoutes and limits, `adc-inbound-routes`,
  Endpoint Credential ExternalSecrets); gateway-token values in secret/ESO (via C5).
* **Dependencies:** kagent CRDs `api.kagent.dev/v1alpha3`, agentgateway CRDs
  `agentgateway.dev/v1alpha1` + Gateway API v1, ESO CRDs; Helm-rendered static objects (egress
  Gateway with listener `http`, side ingress Gateways named in `inbound.<side>.ingress.gateway`,
  Gateway `adc-ingress`, `AgentgatewayBackend adc-kagent-a2a`, the Harness `adc-kagent`, the
  default AgentTemplate); the proxy's `:9090/status` (read-only, for `ProxyConfigLoaded`).
* **Deployment unit:** linked into `adc-controller`.
* **Failure modes:** runtime CRD missing / version mismatch at startup → controller not ready with
  `RuntimeCRDMissing`; kagent rejects Agent (`Accepted=False`) → Worker `Error` with kagent's
  message (sanitised); ExternalSecret not synced → Credential `Error`, consumers
  `ReferencesResolved=False`; default AgentTemplate or Harness missing → Worker
  `RuntimeReconciled=False, RuntimeRefsUnresolved`; side ingress Gateway missing or route rejected
  → Endpoint `IngressReady=False, RouteRejected` (`Error`); `external: true` while
  `inbound.external.baseUrl` is absent (out-of-band git edit) → `IngressReady=False,
  ExternalBaseUrlNotConfigured`; no enabled side has a chart-managed ingress
  (`inbound.<side>.ingress.create: false`) → `IngressReady=Unknown, ExternallyManaged`
  (proposed, `06` §8; phase unaffected); proxy reports a stale hash → `ProxyConfigLoaded=False,
  ProxyConfigStale` (`Degraded`); gateway token Secret conflict → regenerate; garbage collection
  label-driven with finalizer `console.adc.dev/runtime-cleanup` on the object ConfigMaps
  (cross-namespace ownerReferences are impossible, `06` §1.4); the routing table is not
  owner-labelled and never pruned by the orphan sweep (`06` §6.5).
* **Telemetry:** spans `adc.adapter.apply` (attrs `adc.runtime=kagent`, `adc.adapter.subreconciler`,
  `adc.runtime_agent`, `adc.endpoint`), `adc.adapter.delete`; metrics
  `adc_adapter_apply_total{subreconciler,outcome}`, `adc_adapter_objects{gvk}` (gauge),
  `adc_inbound_routes_generated_hash_info{hash}` (info gauge of the latest generated table),
  `adc_gateway_tokens_rotated_total`; log fields `subreconciler`, `gvk`, `object`,
  `runtime_agent`, `endpoint`.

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
    (e.g. one Endpoint per Credential DM-INV-35, subscription integrity DM-INV-38) are checked by
    the API on save and re-checked by C6 (`Valid=False`), not at admission (sync-wave ordering
    would cause spurious failures).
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
(`00` §13.6; `02` FR-080…FR-086, UC-9, UI-10 withdrawn). Callers use the Endpoint URLs shown by
the console (C18, E37, E44) and reach Runtime Agents through the Inbound Auth Proxy (C17) →
agentgateway → kagent. The former in-memory invocation ids, push-callback handling, concurrency
semaphores and async queue are removed; the per-Runtime-Agent concurrency limit
(`maxConcurrentInvocations`) is an agentgateway limit on the inbound route (C7 `InboundSync`).

### 3.10 C10 RuntimeClient (A2A) — Withdrawn (2026-12-10)

Withdrawn: the console contains no runtime invocation client (ADR-002, ADR-006 rewritten). The
A2A request forms callers use are documented next to the Endpoint URLs (`06` §7). Identity
forwarding to kagent `trusted-proxy` mode is done by the Inbound Auth Proxy (C17, `06` §6.4).

### 3.11 C11 Webhook Receiver — Withdrawn (2026-12-10), replaced by C17

Withdrawn as a console component: webhook verification, payload-to-message construction, dedupe
and failure rate limiting move to the **Inbound Auth Proxy** (C17, §3.17, ADR-004). *Revised r2:*
the webhook *configuration* is no longer part of Connections or Workers' Connection lists; it is a
`webhook` **Endpoint** (`05` §3.8) with its shared-secret Credential, to which Workers subscribe,
published to the proxy by C7 `EndpointSync` / `InboundSync`.

### 3.12 C12 — Withdrawn (2026-12-10 r2: no Connection templates, `00` §14.2)

Withdrawn with its interface (§4.2.10), REST endpoints (E25–E27), UI gallery (UI-13), Helm keys
(§9.1 withdrawn list) and the template reference field on Connections (`05` §3.7). There is only the Connection
object; the list in `02` §4.11 is a to-do list of Connections that admins create early on with
the normal Connection / GitRepository forms. Information that the templates used to supply
(extra origins such as GitHub `codeload`, read-only rule sets for EKS, AWS SigV4 needs — `06`
GAP-12, GAP-19) is now the admin's responsibility when creating those Connections.

### 3.13 C13 Prompt Renderer

* **Responsibilities:** render a prompt chain (FR-062…FR-067) deterministically:
  items in order, separator `"\n\n"`, then the system-generated section(s) (`connections` usage
  section FR-102, §3.7; one GitRepository clone-instructions section per GitRepository, FR-112 —
  the same form for every GitRepository, *revised r2*) — each segment annotated with its source;
  compute character count and an estimated token count (`ceil(bytes/4)`, proposed); enforce
  limits (64 KiB per Prompt, 256 KiB rendered). Both C2 (preview) and C6 (deployment) use the
  same function; C7 maps the *segments* (not the concatenated text) to runtime objects so the
  runtime output equals the preview (golden tests).
* **Generated sections** use templates shipped with the console (`prompt/templates/*.tmpl`,
  Go `text/template` executed by the console, not by kagent), parameterised by GitRepository
  name, remote URL rewritten to the egress gateway address (`status.gatewayCloneUrl` =
  `<runtime.egressGateway.baseUrl>/c/<gitrepo>/<origin>/<path>`), clone directory and the
  optional per-GitRepository template (`cloneInstructions`, Helm default
  `gitRepositories.cloneInstructionsTemplate`, `06` §3.5, §5.2). The instructions obtain an
  up-to-date clone of the remote's default branch; they name no branch convention (*revised r2*,
  `00` §14.2/§14.3). They may use `git`, `curl` and `jq` (this project's harness image).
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
  matches `(?i)(secret|token|password|authorization|api[-_]?key|cookie|signature)`),
  parent-based sampler (default ratio 1.0 dev, 0.2 MVP, errors always kept by collector tail
  sampling — D-Q-13), content capture policy (FR-155: prompt/response text off in logs, on in
  spans truncated to 4 KiB; the proxy never captures bodies).
* **Metrics endpoint:** Prometheus `/metrics` on :9090 in addition to OTLP push (scraped by the
  collector in dev; one mechanism chosen per environment to avoid double counting —
  `telemetry.metrics.mode: otlp|prometheus`, default `otlp`).

### 3.16 C16 Helm chart

* **Installs:** namespaces (optional) incl. `adc-status`; Deployments `adc-console`,
  `adc-controller` and — as sub-chart `adc-inbound-proxy` — `adc-inbound-proxy` with Service
  `adc-inbound` (ports `internal` 8080, `external` 8081, `ops` 9090); Services, ServiceAccounts +
  RBAC (least privilege per §7.5); the **ValidatingAdmissionPolicy** `adc-console-objects` +
  binding (`05` §2.5) and, only if `storage.configmap.validatingWebhook.enabled`, the
  ValidatingWebhookConfiguration; **no console CRDs** with the `configmap` backend (CRDs, RGDs or
  XRDs only for the later backends, `StorageBackend.RequiredClusterObjects()`); ArgoCD
  `Application` `adc-objects` + AppProject restricted to ConfigMaps in `adc-objects` (+ optional
  repository ExternalSecret); egress `Gateway` `adc-egress` in `adc-egress` with listener `http`
  (8080) (+ frontend tracing/access-log `AgentgatewayPolicy`); `Gateway adc-ingress` and
  `AgentgatewayBackend adc-kagent-a2a` in `adc-system` (`06` §6.1); the side ingress Gateways
  named in `inbound.<side>.ingress.gateway` when `inbound.<side>.ingress.create: true` (e.g. the
  external `adc-edge`, which also routes the console host to `adc-console`, and an internal
  `adc-internal`); the single kagent **Harness** `runtime.kagent.harness.name` with this
  project's image and the **default AgentTemplate** `runtime.kagent.defaultTemplate.name` in
  `adc-runtime` (`06` §3.6, §3.6.1); ExternalSecrets for console secrets; NetworkPolicies (§7.2);
  optional `cloudflared` Deployment (dev); PodMonitors/ServiceMonitors (optional). DNS automation
  (external-dns) is a platform prerequisite, not installed by the chart (proposed, ASM-15).
* **Validates** values via `values.schema.json` (incl.: `inbound.internal.baseUrl` required;
  base URLs absolute, no query/fragment; `inbound.<side>.ingress.hostname` equals the host of
  `inbound.<side>.baseUrl`; `runtime.kagent.harness.image` digest-pinned in `mvp`); the binaries
  re-validate at startup and report missing references by name (FR-144, UC-1 3a).

### 3.17 C17 Inbound Auth Proxy (new 2026-12-10; rewritten 2026-12-10 r2–r5)

*Basis:* `00` §13.6, §13.10, §14.1, §14.4, §15.1–§15.3, §16.3, §17; ADR-004; `02` FR-170…FR-187,
UC-10, UC-22, UC-23; `05` §3.8; `06` §6 (authoritative for processing, routing-table format and
identity). **Built by this project** as a separate deployable for the MVP (`00` §14.4, FR-185);
replaced after the MVP by plugging into another API gateway that consumes the same routing table.
The console never sits on this path; it only produces the proxy's configuration.

* **Listeners** (one process; one port per side so the proxy knows which side a call used):
  `internal` (Service `adc-inbound`, port `inbound.proxy.ports.internal`, default 8080) behind the
  internal ingress route `adc-ep-<e>-internal` or addressed directly when the internal side has no
  ingress (`06` I-06-22); `external` (port 8081) reachable only from the external ingress Gateway
  (NetworkPolicy); `ops` (9090): `/healthz`, `/readyz`, `/metrics`, `/status` (loaded table hash
  and per-Endpoint hashes, proposed).
* **Request processing** (per request on side listener `<side>`; `06` §6.4 — the order is fixed
  so that unauthenticated callers cannot probe subscriptions, FR-179):

  | Step | Check / action | Failure |
  |---|---|---|
  | 1 | Strip the side's `basePath` (from `routes.yaml` `sides`); split `/<e>/<a><rest>`, keeping `<rest>` and the raw query **as received** (no decoding, re-encoding, reordering or trailing-slash normalisation). Fewer than two segments → not an agent address. | 404 `notFound` |
  | 2 | `<e>` is a loaded, **enabled** Endpoint with `<side>` in its `sides` (unknown, disabled or side not enabled look the same). | 404 `notFound` (identical body for steps 1, 2, 4b) |
  | 3 | Read the body up to `min(webhook.payload.maxBodyBytes, inbound.proxy.maxBodyBytes)` (`open`/`bearer-token`: `inbound.proxy.maxBodyBytes`; bodies are streamed, the limit is enforced while reading). | 413 `payloadTooLarge` |
  | 4a | Authenticate per Endpoint type (`EndpointAuthenticator`, §4.2.14), constant time (NFR-005): `open` — none; `bearer-token` — `Authorization: Bearer <t>` equals `value` or, during an overlap, `previous` of Secret `adc-cred-<cred>`; `webhook` — HMAC-SHA256 over the raw body with `value`/`previous`, compared with `signature.header` after `signature.prefix` (`WebhookVerifier`, §4.2.11). | 401 `unauthenticated` (logged, counted, per-source failure bucket) |
  | 4b | `(<e>, <a>)` is a route in the table (unknown Runtime Agent and non-subscribed Worker look the same; no fan-out). | 404 `notFound` |
  | 5 | **Mode enforcement** from the A2A request form (`ModeClassifier`, §4.2.14): `open`/`bearer-token` serve async, sync and sync-streaming, so nothing is parsed; `webhook` serves async only — a JSON-RPC `SendMessage` without `returnImmediately: true`, `SendStreamingMessage` or a task operation (`GetTask`, `ListTasks`, `CancelTask`, `SubscribeToTask`, `GetExtendedAgentCard`) is refused; any other body is a delivery to convert; non-POST (incl. the agent card) on a `webhook` Endpoint → 405 (proposed). | 400 `modeNotAllowedForEndpointType`; 405 `methodNotAllowed` |
  | 6 | `webhook` only: duplicate `deliveryIdHeader` value within `inbound.proxy.webhook.dedupeWindow` → `202` with the original task id, no new call; otherwise convert the delivery into a JSON-RPC `SendMessage` with `params.configuration.returnImmediately: true` and one user message = `payload.preamble`, one `Name: value` line per `payload.includeHeaders` header, the raw body (`WebhookConverter`, §4.2.14; `A2A-Version: 1.0`). A JSON-RPC `SendMessage` that already sets `returnImmediately: true` is forwarded as is. | — |
  | 7 | Forward to `<routes.yaml upstream>/<e>/<a><rest>?<query>` (the `adc-ingress` Service, VERIFY `06` V-2) **verbatim**: remove `Authorization` (bearer), the webhook signature header, `Cookie`, `X-User-Id` and any client-supplied identity header; add the identity JWT (`IdentityForwarder`, principal `endpoint:<e>`); set `X-Forwarded-Host` / `X-Forwarded-Proto` to the original request (agent-card URLs, `06` GAP-30); keep `traceparent`, `A2A-Version`, `Content-Type`, `Accept`; stream the response without buffering (SSE). | upstream status passed on; upstream unreachable → 503 `unavailable` |
  | 8 | `webhook` only: answer `202 {"taskId": "<id>", "traceId": "<trace>"}` from the returned A2A Task. If kagent does not return immediately (`06` GAP-35 / V-25), fallback (proposed, D-Q-32): answer `202` with a proxy-generated delivery id after `inbound.proxy.webhook.acceptTimeout` and let the call complete in the background. | — |

* **No fan-out:** exactly one upstream request per accepted call (except none for a duplicate
  delivery); a Worker's other Runtime Agents and other subscribers never receive it (FR-178).
* **Pass-through and its limit (`06` GAP-34):** the proxy and agentgateway pass `<rest>` and the
  query verbatim (FR-187; agentgateway verified in code, e2e V-24). **Known limitation:** kagent's
  A2A router serves only `POST /agents/{ns}/{name}[/]` and `GET …/.well-known/agent-card.json`, so
  any other remainder (e.g. `/tasks/42`) is forwarded but answered **404 by kagent**. Callers
  retrieve async results with JSON-RPC `GetTask` / `SubscribeToTask` on the bare Endpoint URL
  (`06` §7, I-06-18); the console documents this next to each URL (UI-17). The proxy does not
  rewrite or block remainders (that would violate FR-187).
* **Mode honouring (`06` GAP-35 / V-25):** whether kagent actually returns immediately for
  `returnImmediately: true` (it does only when it holds an accepted task) and blocks for plain
  `SendMessage` is unverified; the proxy enforces only what the type allows, it does not emulate
  modes for `open`/`bearer-token` Endpoints. For `webhook` Endpoints the fallback in step 8
  guarantees the `202` contract.
* **Identity forwarding** (kagent `trusted-proxy`, `06` §6.4, GAP-18): a short-lived JWT
  (`sub: endpoint:<e>`, `exp` 5 min, signed with `inbound.proxy.identityJwt.signingKey`; kagent
  does not verify the signature) in header `inbound.proxy.identityHeader` (VERIFY V-9).
  NetworkPolicy restricts kagent's A2A port to `adc-ingress` and `adc-ingress` to the proxy. All
  callers of one Endpoint share the principal; with one Credential per Endpoint (FR-173) this is
  ≈ one caller for `bearer-token`/`webhook`, but **everyone** on an `open` Endpoint (`06` GAP-36,
  V-29, D-Q-33).
* **Config reload (FR-181):** informers (API watch, not volume mounts) on ConfigMap
  `adc-inbound-routes` (key `routes.yaml`, `06` §6.5, generated by C7 `InboundSync`) and on the
  Secrets `adc-cred-*` in `adc-system` named by the table (materialised by ESO); a new table is
  applied atomically once parsed and all referenced Secrets are cached; `/status` reports the
  loaded table hash and the per-Endpoint hashes so C6 can set `ProxyConfigLoaded` (`06` §8).
* **Rate limits:** failed authentications per (Endpoint, source IP) (`inbound.proxy.authFailureRateLimitPerMinute`,
  10, NFR-005, in-memory token bucket, counts failures only); optional per-source request limit for
  `open` Endpoints (`inbound.proxy.openEndpointRateLimitPerMinute`, proposed, D-Q-37); per-Runtime-
  Agent concurrency is enforced downstream by agentgateway (`<a>-inbound-limits`); global request
  limits at the ingress / API Gateway.
* **Owned data:** none persistent; in-memory routing table, Secret cache, dedupe LRU, rate-limit
  buckets (lost on restart; per replica; documented, D-Q-38).
* **Dependencies:** Kubernetes API (read-only: one ConfigMap + the `adc-cred-*` Secrets in
  `adc-system`), `adc-ingress` Gateway. **No** dependency on `adc-console`, `adc-controller`, git
  or the IdP at request time.
* **Deployment unit:** Deployment `adc-inbound-proxy` (2 replicas, PDB `minAvailable: 1`),
  ServiceAccount `adc-inbound-proxy`, Service `adc-inbound` (ports `internal` 8080, `external`
  8081, `ops` 9090).
* **Failure modes:** routing table not loaded → not ready (503 on all requests); Endpoint
  Credential Secret missing for an Endpoint → that Endpoint answers 503 (others unaffected) and is
  reported with a stale per-Endpoint hash; unknown/disabled Endpoint, unknown Runtime Agent or
  non-subscribed Worker → 404 (identical body); authentication failure → 401; disallowed mode →
  400; body too large → 413; `adc-ingress` / kagent unavailable → 503 with `Retry-After: 30`;
  streaming idle timeout (`inbound.proxy.streaming.idleTimeout`) → connection closed (the runtime
  task may continue; callers use `GetTask`, `06` §7).
* **Telemetry:** server span `adc.inbound.request` (attrs `adc.endpoint`, `adc.endpoint.type`,
  `adc.inbound.side`, `adc.inbound.mode`, `adc.runtime_agent`, `adc.worker`, `adc.model`,
  `adc.inbound.outcome`), children `adc.inbound.authenticate` (attr `adc.auth.result`) and — for
  webhooks — `adc.inbound.webhook.convert`, client span to `adc-ingress` (`a2a.task.id` when
  known); metrics (§8.3) `adc_inbound_requests_total{side,endpoint,endpoint_type,mode,outcome}`,
  `adc_inbound_request_duration_seconds{side,endpoint,endpoint_type,mode}`,
  `adc_inbound_stream_ttfb_seconds{endpoint}`, `adc_inbound_auth_failures_total{endpoint,endpoint_type,reason}`,
  `adc_inbound_webhook_duplicates_total{endpoint}`, `adc_inbound_config_info{hash}` (loaded
  table); log fields `endpoint`, `endpoint_type`, `side`, `mode`, `runtime_agent`, `worker`,
  `delivery_id`, `source_ip_hash`, `outcome`, `a2a_task_id`, identity `endpoint:<e>`. These are
  the per-call logs referred to by FR-160 and `08` AC-AUDIT-09 (not console audit events).

### 3.18 C18 Endpoint URL Resolver (new 2026-12-10; rewritten 2026-12-10 r2)

* **Responsibilities (`00` §14.1, §15.1, §15.3; FR-175, UC-18, UI-17, UI-22):** pure functions
  computing, from Helm values and console names only:
  * the side base URL of an Endpoint `<inbound.<side>.baseUrl>/<endpoint>` (e.g.
    `https://api.example.com/github`, `05` `EndpointSideStatus.baseUrl`);
  * the **Endpoint URL** of a Runtime Agent through an Endpoint on a side
    `<inbound.<side>.baseUrl>/<endpoint>/<worker>-<model>` (e.g. base `https://api.example.com`,
    Endpoint `github`, Worker `review`, Model `alpha` → `https://api.example.com/github/review-alpha`);
  * the agent-card URL (Endpoint URL + `/.well-known/agent-card.json`, `06` §6.6; not produced for
    `webhook` Endpoints, whose card requests the proxy refuses);
  * the side base paths (path component of each `baseUrl`) written into the routing table
    (`routes.yaml` `sides.<side>.basePath`) and the ingress route match `PathPrefix <basePath>/<e>`.
* **Required vs optional (FR-141, FR-144):** `inbound.internal.baseUrl` is **required** — Helm
  schema validation fails the install/upgrade without it, and the constructor rejects an empty
  value. `inbound.external.baseUrl` is **optional**: empty ⇒ no external URLs, the UI disables the
  `External` checkbox and the API rejects `external: true` (DM-INV-37, 422
  `ExternalBaseUrlNotConfigured`). The two sides may have **different** base paths (the proxy
  strips each side's base path, `06` §6.1; D-Q-25 withdrawn). No I/O, no runtime knowledge.
* **Used by:** C2 (E2, E37, E44, Worker and Endpoint representations) and C6 (status
  `runtimeAgents[].endpointUrls[]`, `Endpoint.status.sides[]` / `subscribers[]`; `routed` set once
  the `<a>-inbound` rule is accepted and the proxy reports the Endpoint hash as loaded, `05`
  §3.6/§3.8). Interface §4.2.15. *(The former agent URL `<base-url>/<worker>-<model>`, its common
  path prefix and the webhook URL form: Withdrawn 2026-12-10 r2.)*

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

// Kind is one of the seven console kinds (Endpoint added 2026-12-10 r2, 05 §3.8).
type Kind string

const (
    KindWorker        Kind = "Worker"
    KindModel         Kind = "Model"
    KindConnection    Kind = "Connection"
    KindGitRepository Kind = "GitRepository"
    KindPrompt        Kind = "Prompt"
    KindCredential    Kind = "Credential"
    KindEndpoint      Kind = "Endpoint"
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
    // the containing object, 00 §13.5, 05 §1.3 AS-1…AS-12; AS-8 and AS-10 withdrawn), in a
    // canonical order. Chain items keep their order.
    Associations() []Association
    // HarnessProfile — Withdrawn (2026-12-10 r2: one harness for all Workers, 00 §14.5).
    DeepCopyObject() Object
}

// Association is a "contains" relation stored on the containing object (glossary: Association,
// Contains relation). Source = containing object; Target = contained object.
type Association struct {
    Source ObjectRef
    Target ObjectRef // zero Target for inline chain text (AS-2, not a relation to an object)
    // Role distinguishes multiple associations between the same pair, e.g.
    // "promptChain[3]", "model", "connection", "gitRepository", "endpoint" (AS-11),
    // "credential.inference" (AS-6), "credential.rule/<origin>/<rule-name>" (AS-7, AS-9),
    // "credential.endpoint" (AS-12). ("credential.webhook", "credential.git": Withdrawn r2.)
    Role string
    // AS is the 05 §1.3 relation id (AS-1 … AS-12).
    AS string
    // Attrs are association attributes whose change counts as relate-edit (FR-020),
    // e.g. binding injection (AS-7, AS-9). (Connection use flags and inbound target Model:
    // Withdrawn r2/r3.)
    Attrs map[string]string
}

// Version is the optimistic-concurrency token of a stored object:
// the git blob SHA-1 of its manifest file at the snapshot commit.
type Version string

// CommitSHA identifies a GitOps repo commit.
type CommitSHA string

// Principal is the authenticated console caller (UI or API client). Callers of Endpoints
// (webhook senders, A2A clients) are never console principals (they are authenticated by C17
// according to the Endpoint type).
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
| `*NotFoundError` | `Ref` | Object does not exist | 404 |
| `*AlreadyExistsError` | `Ref` | Create of an existing name | 409 `alreadyExists` |
| `*ConflictError` | `Ref, Expected, Actual Version` | Optimistic concurrency failure: stale `If-Match` version (FR-034) or internal retries exhausted | 409 `conflict` (body carries `currentVersion`) |
| `*NotReadyError` | — | **Withdrawn (2026-12-10)** (was: Runtime Agent not Ready for invocation) | — |
| `*ValidationError` | `Fields []FieldError` (`path`, `code`, `message`) | Input invalid (JSON Schema, FR-030, FR-035, FR-072, FR-093, DM-INV-xx; Endpoint field codes `CredentialRequired`, `CredentialForbidden` (DM-INV-33), `CredentialTypeMismatch` (DM-INV-34), `CredentialAlreadyUsedByEndpoint` (DM-INV-35), `ExternalBaseUrlNotConfigured` (DM-INV-37), `ReservedName` (DM-INV-39), …) | 422 |
| `*ForbiddenError` | `Reasons []DenialReason` | PolicyEngine denial (FR-023) | 403 |
| `*ReferencedError` | `Ref, Referrers []ObjectRef` | Delete blocked: object is contained by others (FR-031, DM-INV-22; for an Endpoint: its subscribing Workers, FR-183) | 409 `referenced` |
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

Single source of truth for FR-010…FR-023, FR-177, FR-184, DM-INV-07…13, DM-INV-23 and the `02`
§5 matrix (incl. the Endpoint rows). Pure functions: no I/O; all inputs (including flags of
contained objects) are passed in by the caller from one snapshot. *Rewritten (2026-12-10, `00`
§13.5):* associations are **contains** relations — the **containing** object's adminRelate
governs every change to its contained lists; the contained object's adminConnect governs
*adding* it; the contained object's adminRelate plays no role. *Revised (2026-12-10 r2–r5):*
Endpoint added (admin-only kind, adminEdit default, AS-11 subscriptions governed by the Worker's
adminRelate and the Endpoint's adminConnect, AS-12 Endpoint Credential governed by the Endpoint's
adminRelate); the harness-selection rule, its reason code and `HarnessDefaults` are withdrawn
(one harness for all Workers); the template-instantiation action is withdrawn.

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
    // ActionInstantiate — Withdrawn (2026-12-10 r2: no Connection templates, 00 §14.2)
)

type ReasonCode string

const (
    ReasonAdminEdit       ReasonCode = "adminEdit"
    ReasonAdminConnect    ReasonCode = "adminConnect"
    ReasonAdminRelate     ReasonCode = "adminRelate"
    ReasonAdminOnlyKind   ReasonCode = "adminOnlyKind"
    ReasonFlagsAdminOnly  ReasonCode = "flagsAdminOnly"
    ReasonCredentialValue ReasonCode = "credentialValue"
    // Harness-selection reason — Withdrawn (2026-12-10 r2: one harness, 00 §14.5; 05 DM-INV-27)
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

// AdminOnlyKinds are the kinds only admins may create (FR-012, DM-INV-07):
// Model, Connection, GitRepository, Credential and Endpoint (proposed, Q-36 a).
var AdminOnlyKinds = []core.Kind{core.KindModel, core.KindConnection, core.KindGitRepository,
    core.KindCredential, core.KindEndpoint}

type PolicyEngine interface {
    // AuthorizeChange decides create (before == nil), update, delete (after == nil).
    // Applies FR-010..FR-021, FR-177 and FR-184 in one evaluation.
    AuthorizeChange(p core.Principal, before, after core.Object, flags TargetFlags) Decision
    // AuthorizeAction decides non-structural actions on an existing object
    // (revealValue, writeValue, refreshValue).
    AuthorizeAction(p core.Principal, a Action, obj core.Object) Decision
    // AllowedActions returns the UI affordances for obj, whether its contained lists may be
    // changed by p, and per-candidate-target attachability.
    AllowedActions(p core.Principal, obj core.Object, flags TargetFlags) AllowedActions
}

type AllowedActions struct {
    Update, Delete, ChangeFlags, RevealValue, WriteValue bool
    ChangeContainedLists bool              // false if obj.AdminRelate (container) and p is user (UI-6)
    // SetHarnessOverride — Withdrawn (2026-12-10 r2)
    // Invoke — Withdrawn (2026-12-10)
    ProtectedAssociations []core.Association // contained entries p may not change (all, when ChangeContainedLists=false)
}
```

**Decision algorithm `AuthorizeChange`** (admin short-circuits to Allowed — FR-003; all checks
below are for `RoleUser`; every failed check appends a reason):

1. **Create:** if kind ∈ `AdminOnlyKinds` (Model, Connection, GitRepository, Credential,
   Endpoint) → `adminOnlyKind` (FR-012, DM-INV-07). If `after.Flags() != KindDefaults(kind)` →
   `flagsAdminOnly` (FR-010, FR-011, DM-INV-10).
2. **Update/delete of the object itself:** if `before.Flags().AdminEdit` → `adminEdit` (FR-014,
   DM-INV-08). For an Endpoint, every change of its own fields — `type`, `description`,
   webhook settings and the `internal` / `external` side flags (enable / disable, UC-20) — is an
   update governed by adminEdit (default set, so admin-only by default; `02` §5). Update: if
   `after.Flags() != before.Flags()` → `flagsAdminOnly`.
3. **Contained-list diff** on the object as container: `D = diff(before.Associations(),
   after.Associations())` (delete: all of before are removed) producing `added`, `removed`,
   `changed` (same Source+Role key, different Target or Attrs) and `reordered`. For the Prompt
   chain the diff is taken over the **whole chain composition** — the ordered sequence of all
   items, `promptRef` (AS-1) **and** inline-text (AS-2) items, each inline item identified by its
   position/item id and not by its text. Adding, removing or moving any item (inline or
   `promptRef`) is a change in `D`. Editing the **text of an existing inline item in place**
   (same position, same item kind) is not in `D`: it is a change of the Worker's own content,
   governed by step 2 (Worker adminEdit) only (*revised 2026-12-10*, `02` FR-017/FR-018, `05`
   DM-INV-12, DM-Q-14 closed). The Worker's **Endpoint subscription list** (AS-11, role
   `endpoint`) and an Endpoint's **Credential reference** (AS-12, role `credential.endpoint`) are
   contained lists like any other.
4. **adminRelate of the container** (FR-017, FR-018, FR-020, FR-177, FR-184, DM-INV-12): if `D`
   is non-empty and `before.Flags().AdminRelate` (the **containing** object; for create there is
   no before, so no check) → one `adminRelate` reason per changed entry, `Resource` = the
   container. Hence: subscribing or unsubscribing a Worker is governed by the **Worker's**
   adminRelate; changing an Endpoint's Credential by the **Endpoint's** adminRelate (and its
   adminEdit, step 2, because the reference is a field of the Endpoint). The flags of the
   contained objects are not consulted here.
5. **adminConnect of the contained object on add** (FR-015, FR-177, FR-184, DM-INV-11): for each
   `added` association (including a changed Target, which is an add of the new target), if
   `flags(Target).AdminConnect` → `adminConnect` with `Resource` = the contained object. Hence:
   **subscribing a Worker to an Endpoint with adminConnect set is admin-only**; unsubscribing is
   not affected by the Endpoint's flags. Re-saving an existing association is not an add.
6. **Delete of a containing object** with `before.Flags().AdminRelate` that contains at least one
   object → `adminRelate` (FR-021, DM-INV-23; decided `00` §14.6, Q-28) — e.g. a Worker with
   adminRelate and ≥ 1 subscription, or an Endpoint with adminRelate and a Credential. Deleting a
   *contained* object is not a policy decision: it is blocked by `*ReferencedError` while
   contained (FR-031; an Endpoint with subscribers, FR-183).

adminRelate on objects that contain nothing (Prompt, Credential) has no effect (FR-018, decided
`00` §14.6 / `05` DM-Q-12). FR-019's composite rule is the conjunction of steps 2, 4 and 5.

`AuthorizeAction`: `revealValue` on a Credential with `AdminEdit` → `credentialValue` (FR-016);
`writeValue`/`refreshValue` with `AdminEdit` → `adminEdit` (FR-042). Generating the Credential of
a new Endpoint (E39 `generateCredential`) is part of an admin create and needs no extra check.
`invoke`: **Withdrawn (2026-12-10)** — any call returns `Allowed=false` with no reason and is
never issued by C2. Calls arriving at Endpoints are never authorised by the PolicyEngine — they
are authenticated by C17 according to the Endpoint type, and invocation modes are not a
permission (`02` §5 note 4).

| Method | Preconditions | Postconditions | Errors | Idempotency / concurrency | Timeout |
|---|---|---|---|---|---|
| AuthorizeChange | `before`/`after` from the **same snapshot** as `flags`; at least one non-nil; same Ref if both | Deterministic `Decision`; reasons sorted by (code, resource). A violated precondition (both nil, mismatched refs) yields `Allowed=false` (fail-safe deny), never a panic | none (pure); unresolvable contained-object flags are treated as all-set (fail-safe) | pure, goroutine-safe | O(n associations), < 1 ms |
| AuthorizeAction | `obj` non-nil | `Decision` | none | pure | < 1 ms |
| AllowedActions | as above | consistent with the two methods above (property-tested) | none | pure | < 1 ms |

Test obligation (NFR-007): a generated table test with one case per `02` §5 row × role × flag
state (incl. the 2026-12-10 rows: container adminRelate, delete with adminRelate; and the r2
Endpoint rows: create, update, enable/disable, delete, connect/subscribe, unsubscribe,
relate-edit of the Credential), plus property tests "admin always allowed", "user decision
monotone in flags", and "contained object's adminRelate never changes a decision".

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
    // EndpointUsingCredential returns the Endpoint referencing a Credential (DM-INV-35).
    EndpointUsingCredential(credential string) (endpoint string, ok bool)
    // Subscribers returns the Workers whose endpointRefs contain the Endpoint (FR-183).
    Subscribers(endpoint string) []string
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
    Generation *GenerationPolicy // managed Endpoint shared secrets and bearer tokens only
}

// Value is a console-shaped value: keys "value", or "username"/"password". Never logged.
type Value map[string][]byte

type ValueMeta struct {
    Credential    string
    Source        SourceType
    ValueVersion  int64      // mirrors spec.valueVersion of the last write by the console
    UpdatedAt     *time.Time // nil for an existing entry never written by the console
    UpdatedBy     string     // IdP subject
    HasPrevious   bool       // rotation overlap window active (Endpoint Credentials)
    PreviousUntil *time.Time
    StoreSynced   bool       // PushSecret Ready (or true for the Kubernetes-backed store)
    ReadOnly      bool       // remoteRef.version pinned
}

type CredentialStore interface {
    // Put writes a caller-supplied value to the entry (create with value, update, rotate).
    // expectedVersion 0 = no previous console write expected.
    Put(ctx context.Context, c CredentialRef, v Value, expectedVersion int64, actor string) (ValueMeta, error)
    // Generate creates a random value (managed webhook shared secret or bearer token of an
    // Endpoint, FR-043). keepPrevious > 0 keeps the old value valid for that duration (Q-13).
    Generate(ctx context.Context, c CredentialRef, expectedVersion int64, keepPrevious time.Duration, actor string) (Value, ValueMeta, error)
    // Reveal reads the current value through a short-lived ExternalSecret (caller must have
    // authorised revealValue and written the audit event first).
    Reveal(ctx context.Context, c CredentialRef) (Value, ValueMeta, error)
    // Meta returns metadata only (never the value).
    Meta(ctx context.Context, c CredentialRef) (ValueMeta, error)
    // Delete removes console-side objects; for managed entries also the provider entry
    // (FR-045). Never deletes an existing entry (DM-INV-24). Idempotent.
    Delete(ctx context.Context, c CredentialRef, actor string) error
    // WriteSystemValue / DeleteSystemValue: gateway tokens (C7 only).
    WriteSystemValue(ctx context.Context, remoteKey, property string, v []byte, labels map[string]string) error
    DeleteSystemValue(ctx context.Context, remoteKey string) error
}
```

| Method | Preconditions | Postconditions | Errors | Idempotency | Concurrency | Timeout |
|---|---|---|---|---|---|---|
| Put | PolicyEngine allowed `writeValue` (or create); `c.Version == ""` (not pinned); `v` has exactly the keys required by `c.Type` (`05` §3.1 table), each 1 B…64 KiB; for `existing`: the Credential is already committed (the API commits the reference first) | Secret `adc-push-<name>` (adc-secrets) holds `v`; PushSecret `adc-push-<name>` applied, pushing **only** the properties in `c.Properties` to `c.RemoteKey` (for the Kubernetes-backed store: the store Secret written directly); annotation `value-version` = `expectedVersion+1`; for `existing` the PushSecret has a never-delete policy (`06` V-23) | `*ConflictError` (version mismatch), `*ValueReadOnlyError` (pinned), `*ValidationError` (keys/size/type), `*UnavailableError{secretStore|kubernetes}` | yes for an identical replay: if the stored version is `expectedVersion+1` and the stored value is byte-equal (constant-time compare), returns current `ValueMeta` without a new version; otherwise `*ConflictError`. The API also de-duplicates via `Idempotency-Key` | optimistic via Secret `resourceVersion` + `value-version` annotation | 5 s (+ up to 30 s wait for PushSecret Ready, reported via `StoreSynced`) |
| Generate | as Put; `c.Source == managed`, `c.Type` ∈ {`webhook-shared-secret`, `bearer-token`}, `c.Generation.Mode == random` (DM-INV-29; `05` §3.8 example 2) | `Generation.Bytes` (≥ 32) random bytes encoded per `Generation.Encoding` written as in Put; previous value moved to `previous` with expiry if `keepPrevious>0` | as Put; `*ValidationError` if not generatable | **no** (new random value each call) → API requires `Idempotency-Key` | as Put | 5 s |
| Reveal | PolicyEngine allowed `revealValue`; **audit event already written** | ExternalSecret `adc-reveal-<name>` (force-sync) reached `Ready`, value read from Secret `adc-reveal-<name>`, **both deleted** before return (also on error, best effort; leftovers removed by C6's sweep after 5 min) | `*NotFoundError` (entry/property missing), `*UnavailableError{secretStore}` (not Ready within `secrets.reveal.timeout`) | yes | concurrent reveals of the same Credential share one ExternalSecret (per-process singleflight) | `secrets.reveal.timeout` (10 s) |
| Meta | — | metadata from the push Secret annotations and PushSecret status (no value read) | `*NotFoundError`, `*UnavailableError` | yes | — | 3 s |
| Delete | Credential deletion committed (or create compensation for a `managed` entry) | push Secret + PushSecret absent; `managed`: provider entry deleted (PushSecret deletion policy or provider API, `06` GAP-29 / **ASM-04**); `existing`: provider entry untouched | `*UnavailableError` | yes | — | 5 s |
| WriteSystemValue / DeleteSystemValue | caller is C7 (adc-controller SA) | entry written/removed under `secrets.remoteKeyPrefix` with label `console.adc.dev/type=gateway-token` | `*UnavailableError` | yes | — | 5 s |

#### 4.2.7 PromptRenderer (C13)

```go
package prompt

type ChainItem struct {
    PromptRef string // exactly one of PromptRef / Inline
    Inline    string
}

type GitRepoInfo struct {
    Name, RemoteURL, GatewayURL string // GatewayURL = status.gatewayCloneUrl (06 §3.5)
    CloneDirectory, CloneTemplate string // cloneInstructions (05 §3.4); "" = Helm default
    // Access mode and default branch — Withdrawn (2026-12-10 r2: thin GitRepository, 00 §14.3)
}

type RenderInput struct {
    WorkerName   string
    ModelName    string            // "" for preview across models (generated sections are identical for all Models)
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

*Revised (2026-12-10 r2–r5):* per-Worker harness selection, reasoning support, invocation modes and webhook
bindings are removed from the contract; Endpoints are added (`ApplyEndpoint`, `EndpointDesired`,
Endpoint subscriptions in `WorkerDesired`); `ApplyInbound` takes the `06` §6.5 routing table.

```go
package runtime

type Capabilities struct {
    Name string // "kagent"
    // MaxDistinctPromptRefs is the per-Worker limit: kagent 18 - D, D = data sources of the
    // single default AgentTemplate (05 DM-INV-21).
    MaxDistinctPromptRefs int
    MaxRuntimeAgentName   int      // 63
    // EffortValues per provider (kagent today: anthropic -> ["default"]; native values after the
    // upstream change, 06 §3.2, GAP-01). Replaces the withdrawn Reasoning map (r3).
    EffortValues       map[string][]string
    SupportedInjection []string // "bearer", "header", "basic" ("query" pending 06 V-7, GAP-13)
    CallerProtocol     string   // "a2a" — documented next to Endpoint URLs (06 §7); the console never calls it
    // RequestForms maps each invocation mode to the A2A request form callers use (06 §7):
    // async -> SendMessage + configuration.returnImmediately; sync -> SendMessage;
    // sync-streaming -> SendStreamingMessage. Shown in UI-17 / E37.
    RequestForms map[string]string
    // SubPaths lists what the runtime serves after the Runtime Agent id (kagent: "" (JSON-RPC
    // POST) and "/.well-known/agent-card.json"; anything else 404 at kagent, 06 GAP-34).
    SubPaths []string
    // HarnessProfiles, InvocationModes, Reasoning — Withdrawn (2026-12-10 r2–r4).
    // SupportsStreaming, SupportsPushNotify — Withdrawn (2026-12-10).
}

// WorkerDesired is the fully-resolved, runtime-neutral desired state of one Worker.
type WorkerDesired struct {
    Worker         string
    SpecHash       string                // observedSpecHash input (replaces Generation, 05 §2.4)
    RuntimeAgents  []RuntimeAgentDesired // one per Model (FR-071)
    // Subscriptions are the Worker's endpointRefs resolved against the snapshot (AS-11);
    // disabled Endpoints are included with Enabled=false (no route, URLs "disabled").
    Subscriptions  []EndpointSubscription
    MaxConcurrency int                   // maxConcurrentInvocations; 0 = unlimited (agentgateway limit)
    // Inbound (webhook bindings), HarnessProfile, TemplateProfile, InvocationMode —
    // Withdrawn (2026-12-10 r2–r4).
}

type EndpointSubscription struct {
    Endpoint string
    Type     string   // open | webhook | bearer-token
    Enabled  bool     // internal || external
    Sides    []string // enabled sides
}

type RuntimeAgentDesired struct {
    Name         string          // <worker>-<model>
    Model        string
    Prompt       prompt.Rendered // rendered with ModelName set
    Connections  []string        // Connections + GitRepositories (egress)
    EndpointURLs []endpoints.EndpointURL // from C18, one per (subscribed Endpoint, enabled side)
}

// EndpointDesired is the fully-resolved desired state of one Endpoint (05 §3.8).
type EndpointDesired struct {
    Endpoint         string
    SpecHash         string
    Type             string            // open | webhook | bearer-token
    Modes            []string          // derived (FR-186): open/bearer-token -> async, sync, sync-streaming; webhook -> async
    Sides            []EndpointSide    // enabled sides only; empty = disabled
    CredentialSecret string            // adc-cred-<cred> in adc-system; "" for open
    Webhook          *v1alpha1.WebhookEndpointSpec // webhook only (signature, deliveryIdHeader, payload)
    Subscribers      []Subscriber      // (Worker, Runtime Agent) pairs whose kagent Agent exists
}

type EndpointSide struct {
    Side     string // internal | external
    BaseURL  string // inbound.<side>.baseUrl
    BasePath string // path component of BaseURL
    Ingress  *IngressConfig // inbound.<side>.ingress; nil = no generated route (proxy addressed directly)
    DNS      *DNSConfig     // inbound.<side>.dns; nil = NotManaged
}

type Subscriber struct{ Worker, RuntimeAgent string }

type RuntimeStatus struct {
    Ready      bool
    Reason     string             // machine code = console condition reason (05 §2.4.1, 06 §8), e.g. "RuntimeRejected", "RouteRejected", "ProxyConfigStale"
    Message    string             // sanitised, no secret material
    Warnings   []string           // e.g. "DefaultTemplateFieldIgnored"
    PerAgent   map[string]AgentStatus // incl. per (Endpoint, Runtime Agent) routed flags
    Sides      []SideStatus       // Endpoint only: ingressRoute, ingressAccepted, dnsHostname, dnsState
    ProxyHash  string             // Endpoint only: per-Endpoint hash reported as loaded by the proxy
    UnappliedSettings []v1alpha1.UnappliedSetting
}

// TemplateSummary is the read-only view of the platform harness and default AgentTemplate
// (E38, FR-077, FR-079).
type TemplateSummary struct {
    Harness, HarnessImage, Template string
    MCPTools, Skills, Plugins       []string
    DataSources                     int // D in DM-INV-21
}

type RuntimeAdapter interface {
    Capabilities() Capabilities
    ApplyCredential(ctx context.Context, c *v1alpha1.Credential) (RuntimeStatus, error)
    RefreshCredential(ctx context.Context, name string, valueVersion int64) error
    ApplyModel(ctx context.Context, m *v1alpha1.Model) (RuntimeStatus, error)
    ApplyPrompt(ctx context.Context, p *v1alpha1.Prompt) (RuntimeStatus, error)
    ApplyConnection(ctx context.Context, c ConnectionDesired) (RuntimeStatus, error) // Connection or GitRepository (egress only)
    ApplyWorker(ctx context.Context, w WorkerDesired) (RuntimeStatus, error)
    // ApplyEndpoint generates the ingress route per enabled side (and leaves DNS to the
    // configured provider), and reports ingress/DNS/proxy state (new 2026-12-10 r2).
    ApplyEndpoint(ctx context.Context, e EndpointDesired) (RuntimeStatus, error)
    // ApplyInbound regenerates the Inbound Auth Proxy routing table (one object,
    // adc-inbound-routes, 06 §6.5) from all enabled Endpoints and subscriptions.
    ApplyInbound(ctx context.Context, table inbound.RouteTable) (RuntimeStatus, error)
    Delete(ctx context.Context, ref core.ObjectRef) (done bool, err error)
    // PlatformTemplate returns the read-only summary of the harness and default AgentTemplate
    // (E38). Replaces DefaultTemplates (one per harness), withdrawn r2.
    PlatformTemplate(ctx context.Context) (TemplateSummary, error)
    // RuntimeRef — Withdrawn (2026-12-10): there is no runtime invocation client.
    // SetupWatches registers watches on runtime objects (incl. the default AgentTemplate, the
    // Harness, generated HTTPRoutes) so their changes re-enqueue console objects.
    SetupWatches(mgr ctrl.Manager, enqueue func(core.ObjectRef)) error
}
```

| Method | Preconditions | Postconditions | Errors | Idempotency | Concurrency | Timeout |
|---|---|---|---|---|---|---|
| Capabilities | — | constant per process | — | yes | — | — |
| ApplyCredential | Credential `Valid` | ExternalSecrets `adc-cred-<name>` exist in each consuming namespace (`adc-runtime` for Models, `adc-egress` for Connections/GitRepositories, `adc-system` for Endpoints) where the Credential is contained; unreferenced copies removed | retriable (`*UnavailableError`), `*RuntimeRejectedError` | yes (SSA) | leader-only; per-object serialised by controller-runtime work queue | 30 s |
| RefreshCredential | `spec.valueVersion` > `status.observedValueVersion` | all ExternalSecrets for the Credential annotated `force-sync` (**ASM-05**, `06` V-1); kagent/agentgateway/proxy pick up the Secret change (**06 GAP-20**; the proxy via its Secret informer) | retriable | yes | as above | 30 s |
| ApplyModel | Model + inference Credential resolved; `spec.effort ∈ EffortValues[provider]` | `ModelConfig adc-model-<m>` applied (`06` §3.2) while used by ≥ 1 Runtime Agent; `SettingsApplied=True` (empty `unappliedSettings` for every v1alpha1 field) | `*UnsupportedError` (provider not mappable), retriable | yes | as above | 30 s |
| ApplyPrompt | — | ConfigMap applied while contained by ≥ 1 Worker with Runtime Agents, else removed | retriable | yes | as above | 30 s |
| ApplyConnection | all bound Credentials resolved | Backend(s), HTTPRoute, Policies applied; route `Accepted` reflected in status | `*UnsupportedError` (e.g. injection method), retriable | yes | as above | 30 s |
| ApplyWorker | all refs resolved; `len(distinct prompts) ≤ MaxDistinctPromptRefs`; names valid | for each desired Runtime Agent: merged AgentTemplate + Agent (`harnessRef` = the single Harness) + worker CM applied, gateway token + EgressPolicy if it has Connections/GitRepositories, `HTTPRoute <a>-inbound` with one rule per subscribed **enabled** Endpoint (+ limits policy); Runtime Agents and rules not in the desired set deleted (FR-074) **in the same reconcile**; per-agent readiness and per-(Endpoint, agent) rule acceptance returned | `*UnsupportedError`, `*RuntimeRejectedError` (non-retriable, surfaced as status), retriable | yes | as above | 60 s |
| ApplyEndpoint | Endpoint `Valid` (DM-INV-33…39); Credential resolved (not `open`); each enabled side configured in Helm (`external` needs `inbound.external.baseUrl`) | for each enabled side with `Ingress`: `HTTPRoute adc-ep-<e>-<side>` applied, other sides' routes deleted; disabled ⇒ both deleted; `Sides[]` status with `ingressAccepted` from `status.parents[].conditions`, `dnsState` (`NotManaged` without `DNS`; else from the DNS provider check, V-26); `ProxyHash` = per-Endpoint hash reported by the proxy | `*UnavailableError` (side Gateway missing → `IngressReady=False, RouteRejected`), retriable | yes (SSA) | as above | 30 s |
| ApplyInbound | table built by C6 from one snapshot of all valid enabled Endpoints and subscriptions of existing Runtime Agents | ConfigMap `adc-inbound-routes` (key `routes.yaml`) applied with the content hash and per-Endpoint hashes (`06` §6.5); the routing table lists nothing but those pairs (no fan-out, DM-INV-38) | retriable | yes (same content ⇒ same hash, no write) | leader-only, debounced 1 s | 30 s |
| Delete | console object being deleted (finalizer present) | all runtime objects for ref removed (label-driven, `06` §1.4; for an Endpoint: its ingress routes; its table entries disappear with the next `ApplyInbound`); `done=true` when gone | retriable | yes | as above | 60 s |
| PlatformTemplate | — | summary of the Helm-rendered Harness and default AgentTemplate | `*UnavailableError` | yes | informer | in-memory |

#### 4.2.9 RuntimeClient (C10) — Withdrawn (2026-12-10)

Withdrawn with C10: no `Invoke`/`Stream`/`Submit`/`Get`/`List`/`Cancel` methods, no `RuntimeRef`,
`TaskResult`, `StreamEvent` or `PushTarget` types in the console (`00` §13.6, ADR-006). The
mapping of invocation modes to A2A request forms is caller documentation (`06` §7,
`Capabilities.RequestForms`, E37).

#### 4.2.10 Connection template interface (C12) — Withdrawn (2026-12-10 r2: no Connection templates, `00` §14.2)

Withdrawn with C12: no `List`/`Get`/`Instantiate` methods and no template, variant, parameter or
credential-slot types. Connections and GitRepositories are created only through E4 with their
full spec (`05` §3.3, §3.4).

#### 4.2.11 WebhookVerifier (C17 Inbound Auth Proxy; formerly C11)

*Revised (2026-12-10 r2):* configured from a `webhook` **Endpoint** (`05` §3.8
`spec.webhook.signature`, `deliveryIdHeader`) as carried in the routing table (`06` §6.5
`endpoints[].webhook`); the secret is the Endpoint Credential's Secret `adc-cred-<cred>` (keys
`value`, `previous`). It is the `webhook` implementation of `EndpointAuthenticator` (§4.2.14).
The former `header-token` method is withdrawn (a static token is the `bearer-token` Endpoint
type).

```go
package webhook

type Algorithm string // "hmac-sha256" (05 WebhookSignature.algorithm; only value)

type VerifyConfig struct {
    Algorithm       Algorithm
    Header          string        // signature.header, default X-Hub-Signature-256
    Prefix          string        // signature.prefix, default "sha256=" ("" for raw hex)
    DeliveryHeader  string        // deliveryIdHeader, e.g. X-GitHub-Delivery (dedupe, optional)
    TimestampHeader string        // optional replay window (proposed, Q-12; not in 05 v1alpha1)
    ReplayWindow    time.Duration // 0 = off
}

type Secrets struct {
    Current   []byte
    Previous  []byte     // nil unless overlap window active (Secret key "previous")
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
| Verify | `rawBody` is the exact received body (≤ the Endpoint's `maxBodyBytes`, read before any parsing); secrets loaded | `OK` iff `Prefix + hex(HMAC-SHA256(secret, rawBody))` equals the header value for `Current`, or for `Previous` while present; comparison via `hmac.Equal` for both candidates (no early exit, NFR-005); timestamp within window if configured | none — failures are `Result{OK:false}` (no error path that could leak timing) | yes (pure); duplicate detection is done by the caller's LRU | goroutine-safe | < 1 ms |

#### 4.2.12 AuditLogger (C14)

```go
package audit

type Event struct {
    Time      time.Time
    Actor     string // IdP subject or "system:<component>"
    ActorRole string // admin | user | system
    Action    string // create | update | delete | setFlags | revealValue | writeValue | rotateValue | generateValue | refreshValue | deny | login | logout
                     // (invoke, webhookReject — Withdrawn 2026-12-10: calls to Endpoints are logged by C17, not audited by the console, FR-160)
    Kind      core.Kind
    Name      string
    Outcome   string // success | denied | failed
    Reasons   []string        // denial reason codes
    TraceID   string
    Commit    core.CommitSHA
    Details   map[string]string // non-secret: e.g. "flags.adminRelate":"false->true", "endpoint.external":"false->true", "endpointRefs":"+github", "valueVersion":"4", "source":"existing"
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

#### 4.2.14 Inbound Auth Proxy configuration and plug-ins (C7 → C17; new 2026-12-10; rewritten 2026-12-10 r2–r5)

The **routing table** is the only contract between the console and the proxy. C7 writes it as
ConfigMap `adc-inbound-routes` in `adc-system`, data key `routes.yaml`, in the format defined by
`06` §6.5 (authoritative; I-17 resolved). Secret values are never in it — only Secret names.
The Go types below are the proxy-side (and generator-side) representation.

```go
package inbound

// RouteTable is serialised as YAML into ConfigMap adc-inbound-routes, key routes.yaml (06 §6.5).
type RouteTable struct {
    Version   int                 `json:"version"`  // 1
    Hash      string              `json:"hash"`     // sha256 of everything below; reported back by the proxy
    Sides     map[string]SideConf `json:"sides"`    // "internal", "external" (only configured sides)
    Upstream  string              `json:"upstream"` // http://adc-ingress.adc-system.svc.cluster.local:8080 (06 V-2)
    Identity  IdentityConf        `json:"identity"` // {subjectPrefix: "endpoint:"}
    Endpoints []EndpointEntry     `json:"endpoints"` // enabled Endpoints only; disabled ones omitted (→ 404)
    Routes    []Route             `json:"routes"`    // one per (enabled Endpoint, Runtime Agent) subscription
    // SchemaVersion, Generation, AgentPathPrefix, WebhookPathPrefix, Agents, Webhooks —
    // Withdrawn (2026-12-10 r2: replaced by the 06 §6.5 format).
}

type SideConf struct {
    BasePath string `json:"basePath"` // path of inbound.<side>.baseUrl ("" in the examples)
    Port     int    `json:"port"`     // inbound.proxy.ports.<side>
}

type IdentityConf struct{ SubjectPrefix string `json:"subjectPrefix"` }

type EndpointEntry struct {
    Name             string        `json:"name"`
    Type             string        `json:"type"`  // open | webhook | bearer-token
    Sides            []string      `json:"sides"` // enabled sides
    Modes            []string      `json:"modes"` // derived from type (FR-186)
    CredentialSecret string        `json:"credentialSecret,omitempty"` // adc-cred-<cred>; absent for open
    Hash             string        `json:"hash"`  // per-Endpoint hash → Endpoint.status.proxyConfigHash
    Webhook          *WebhookEntry `json:"webhook,omitempty"`          // webhook only
}

type WebhookEntry struct {
    Signature        webhook.VerifyConfig `json:"signature"`        // algorithm, header, prefix
    DeliveryIDHeader string               `json:"deliveryIdHeader,omitempty"`
    Payload          PayloadConfig        `json:"payload"`          // includeHeaders, preamble, maxBodyBytes (05 WebhookPayload)
}

type Route struct {
    Endpoint     string `json:"endpoint"`
    RuntimeAgent string `json:"runtimeAgent"` // <worker>-<model>
    Worker       string `json:"worker"`
    UpstreamPath string `json:"upstreamPath"` // /<endpoint>/<runtime-agent>
}

// EndpointAuthenticator authenticates one request for one Endpoint type (replaces the former
// listener-based CallerAuthenticator, withdrawn r2: callers are authenticated by Endpoint type,
// not by side). Implementations: "open" (always OK), "bearer-token" (constant-time compare of
// Authorization: Bearer <t> with value / previous), "webhook" (WebhookVerifier, §4.2.11).
// Later types (e.g. OIDC JWT, 00 §12 "not yet") plug in here without console changes.
type EndpointAuthenticator interface {
    Type() string
    Authenticate(ctx context.Context, e EndpointEntry, s webhook.Secrets, r *http.Request, rawBody []byte) AuthResult
}

type AuthResult struct {
    OK     bool
    Reason string // "missing_credentials" | "bad_token" | "bad_signature" | "secret_unavailable"
}

// ModeClassifier derives the invocation mode from the A2A request form (00 §17, 06 §6.4) and
// decides whether the Endpoint type serves it. Only webhook Endpoints need body inspection.
// Method names: A2A v1 (SendMessage, SendStreamingMessage, …) as used by kagent; the v0.3 names
// of 02 Q-41 (message/send, message/stream) are treated as equivalent (Issue I-26).
type ModeClassifier interface {
    Classify(e EndpointEntry, method string, rawBody []byte) Classification
}

type Classification struct {
    Mode    string // "async" | "sync" | "sync-streaming" | "task-operation" | "delivery" | "other"
    Allowed bool   // false → 400 modeNotAllowedForEndpointType (405 for non-POST on webhook)
    Convert bool   // webhook delivery to convert into SendMessage + returnImmediately
}

// WebhookConverter builds the async A2A request for a webhook delivery (06 §6.4).
type WebhookConverter interface {
    Convert(w WebhookEntry, h http.Header, rawBody []byte) (jsonRPC []byte, err error)
}

// IdentityForwarder produces the identity header kagent trusted-proxy mode reads (06 §6.4, V-9).
type IdentityForwarder interface {
    Forward(out *http.Request, endpoint string) error // strips client identity headers, sets JWT sub=endpoint:<e>
}
```

| Method / object | Preconditions | Postconditions | Errors | Idempotency | Concurrency | Timeout |
|---|---|---|---|---|---|---|
| RouteTable (write by C7) | built from one snapshot of valid, enabled Endpoints and of subscriptions of existing Runtime Agents (DM-INV-38) | ConfigMap content deterministic (sorted by Endpoint, then Runtime Agent); `hash` and per-Endpoint `hash` change only on content change | — | yes | leader-only | — |
| RouteTable (load by C17) | `version` supported | applied atomically (old table serves until the new one is fully parsed and all referenced Secrets are cached); `/status` reports `hash` and per-Endpoint hashes | unsupported version or parse error → keep previous table, log + metric, not-ready only if no table was ever loaded | yes | single writer goroutine, lock-free reads | 1 s |
| EndpointAuthenticator.Authenticate | Endpoint known and enabled on the side (steps 1–2); body read within the limit (step 3) | `OK` per type; both `value` and `previous` always compared (no early exit) | none — failures are `AuthResult{OK:false}` → 401 without detail; `secret_unavailable` → 503 | yes (pure) | goroutine-safe | < 1 ms |
| ModeClassifier.Classify | step 4 passed (authenticated, route exists) | `open`/`bearer-token`: `Allowed=true` without parsing; `webhook`: per the `06` §6.4 table | none | yes (pure) | goroutine-safe | < 1 ms (JSON peek of method and `params.configuration` only) |
| WebhookConverter.Convert | `Classification.Convert` | JSON-RPC 2.0 `SendMessage` with `configuration.returnImmediately: true`, one user message (preamble, header lines, raw body) | `*ValidationError` (body not representable as text → base64 with a note, proposed) | yes | goroutine-safe | < 1 ms |
| IdentityForwarder.Forward | authenticated request | outgoing request carries exactly one identity (JWT `sub: endpoint:<e>`) and no client-supplied identity headers | signing key missing → 503 | yes | goroutine-safe | < 1 ms |

#### 4.2.15 EndpointResolver (C18; new 2026-12-10; rewritten 2026-12-10 r2)

```go
package endpoints

type Side string // "internal" | "external"

type Config struct {
    InternalBaseURL string // inbound.internal.baseUrl (REQUIRED; Helm validation fails without it)
    ExternalBaseURL string // inbound.external.baseUrl (optional; "" = no external side)
    // AgentBaseURLs and WebhookBaseURL — Withdrawn (2026-12-10 r2: URL is <base>/<endpoint>/<agent>).
}

type EndpointURL struct {
    Endpoint string
    Side     Side
    URL      string // <base>/<endpoint>/<worker>-<model>
    CardURL  string // URL + "/.well-known/agent-card.json"; "" for webhook Endpoints
}

type EndpointResolver interface {
    // SideConfigured reports whether a base URL exists for the side (external is optional).
    SideConfigured(side Side) bool
    // EndpointBaseURL returns <base>/<endpoint> (05 EndpointSideStatus.baseUrl).
    EndpointBaseURL(side Side, endpoint string) (string, bool)
    // URLs returns one EndpointURL per enabled and configured side of the Endpoint.
    URLs(endpoint, endpointType string, sides []Side, worker, model string) []EndpointURL
    // BasePath returns the path component of a side's base URL (routing table, ingress match).
    BasePath(side Side) string
}
```

| Method | Preconditions | Postconditions | Errors | Idempotency | Concurrency | Timeout |
|---|---|---|---|---|---|---|
| New (constructor) | `InternalBaseURL` non-empty; base URLs absolute (`http`/`https`), no query/fragment, no trailing `/` (normalised) | resolver | startup error naming the Helm key (FR-144) | — | — | — |
| SideConfigured / BasePath | — | pure | none | yes | goroutine-safe | — |
| EndpointBaseURL | Endpoint name valid (≤ 63, DM-INV-02) | `<base>/<endpoint>`; `ok=false` if the side is not configured | none | yes (pure) | goroutine-safe | — |
| URLs | names valid (`<worker>-<model>` ≤ 63) | pure string concatenation with exactly one `/` between parts; e.g. `https://api.example.com` + `github` + `review` + `alpha` → `https://api.example.com/github/review-alpha`; sides without a base URL are skipped; disabled Endpoint (no sides) → empty | none | yes (pure) | goroutine-safe | — |

### 4.3 External REST API

The API is contract-first: `api/openapi.yaml` (OpenAPI 3.1) is the source; server stubs and UI
types are generated from it. Snippets below are normative excerpts. The console API is purely for
setup (`00` §13.6): it has **no** invocation operations. To avoid confusion with the console kind
**Endpoint**, REST paths are called *operations* (E-numbers); the HTTP surface of the Inbound Auth
Proxy (C17) is listed separately as P1–P5 (§4.3.4); it is not part of the console API.

#### 4.3.1 Conventions

| Topic | Rule |
|---|---|
| Base path | `<externalPath>/api/v1` (e.g. `https://console.example.com/api/v1`; `endpoints.external.url` may carry a path prefix such as `/adc`). All paths below are relative to `<externalPath>`. |
| Media types | Requests `application/json` (strict: unknown fields → 422). Responses `application/json`; errors `application/problem+json`; the status watch stream (E30) is `text/event-stream`. |
| AuthN | Browser: session cookie `__Host-adc-session` + header `X-CSRF-Token` on POST/PUT/PATCH/DELETE (value from `GET /api/v1/me`). Non-browser: `Authorization: Bearer <IdP access token>` (no CSRF). Exempt: `/healthz`, `/readyz`, `/hooks/gitops` (HMAC). `/metrics` is on the internal port only. *(Withdrawn 2026-12-10: `/webhooks/**` and `/internal/a2a/push/**` are no longer console routes; Endpoint URLs are served only by C17, FR-182.)* |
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
export type Kind = "Worker" | "Model" | "Connection" | "GitRepository" | "Prompt" | "Credential" | "Endpoint";
export type KindPlural = "workers" | "models" | "connections" | "gitrepositories" | "prompts" | "credentials" | "endpoints";

export interface Flags { adminEdit: boolean; adminConnect: boolean; adminRelate: boolean; }

export interface Metadata {
  name: string;                  // ^[a-z0-9]([-a-z0-9]*[a-z0-9])?$, per-kind max length (FR-030, FR-171)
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

export type EndpointType = "open" | "webhook" | "bearer-token";
export type Mode = "async" | "sync" | "sync-streaming";
export type Side = "internal" | "external";

// One Runtime Agent through one subscribed Endpoint (05 EndpointURLStatus; C18; FR-175).
export interface EndpointUrl {
  endpoint: string;
  type: EndpointType;
  modes: Mode[];                 // derived from type (FR-186)
  internal?: string;             // <inbound.internal.baseUrl>/<endpoint>/<worker>-<model>
  external?: string;             // <inbound.external.baseUrl>/<endpoint>/<worker>-<model>
  internalCard?: string; externalCard?: string;   // + /.well-known/agent-card.json (not for webhook)
  disabled?: boolean;            // Endpoint has neither side flag (UC-18; no URLs)
  routed: boolean;               // proxy table entry + agentgateway rule accepted (06 §6.6)
}

export interface RuntimeAgentStatus {
  name: string;                  // <worker>-<model>
  model: string;
  state: "Pending" | "Ready" | "Error";   // FR-075
  reason?: string; message?: string;
  endpointUrls: EndpointUrl[];   // one per subscribed Endpoint (FR-078, FR-175, UI-17)
  // endpoints (AgentEndpoints), routeAccepted — Withdrawn (2026-12-10 r2: replaced by endpointUrls)
}

export interface EndpointSideStatus {        // 05 §3.8
  side: Side;
  baseUrl: string;               // <side base URL>/<endpoint>
  ingressRoute?: string;         // adc-ep-<e>-<side>; absent when the side has no generated ingress
  ingressAccepted: boolean;
  dnsHostname?: string;
  dnsState: "Ready" | "Pending" | "Error" | "NotManaged";
}

export interface EndpointSubscriber {        // 05 §3.8
  worker: string; runtimeAgent: string;
  internal?: string; external?: string;
  routed: boolean;
}

export interface ObjectStatus {
  state: LifecycleState;
  reason?: string; message?: string;
  gitCommit: string;             // FR-134
  syncedRevision?: string;
  observedAt: string;
  conditions: Condition[];       // from the status ConfigMap (05 §2.4)
  runtimeAgents?: RuntimeAgentStatus[];   // Worker only
  // Endpoint only (05 §3.8):
  enabled?: boolean; modes?: Mode[];
  sides?: EndpointSideStatus[]; subscribers?: EndpointSubscriber[];
  proxyConfigHash?: string;
  unappliedSettings?: { field: string; reason: string }[];  // Model (empty with the kagent adapter for v1alpha1)
  warnings?: string[];           // e.g. "NoModels", "DefaultTemplateFieldIgnored"
  // webhookEndpoints — Withdrawn (2026-12-10 r2: inbound moved to Endpoint)
}

export interface AllowedActions {
  update: boolean; delete: boolean; changeFlags: boolean;
  changeContainedLists: boolean;                  // false when the containing object has adminRelate (UI-6)
  revealValue?: boolean; writeValue?: boolean;    // Credential
  // setHarnessOverride — Withdrawn (2026-12-10 r2); invoke — Withdrawn (2026-12-10)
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
  spec: S;                       // <Kind>Spec per 05-data-model.md §3 (= spec.yaml); Worker spec includes endpointRefs
  status: ObjectStatus;
  allowedActions: AllowedActions;
  usedBy?: { count: number; runtimeAgents?: number };   // containable kinds (UI-2, UC-17); Endpoint: subscribing Workers
}

export interface List<S> { items: Resource<S>[]; continue?: string; commit: string; snapshotChanged?: boolean; }

// Create / update bodies. Flags optional: omitted = kind default on create / unchanged on update.
export interface WriteRequest<S> {
  metadata: { name: string; labels?: Record<string, string> };
  flags?: Flags;
  spec: S;
}

// Worker DTO excerpt (spec = 05 WorkerSpec): endpointRefs is the subscription list (AS-11).
export interface WorkerSpecDTO {
  description?: string;
  permissions?: Flags;
  systemPrompt?: ({ promptRef: { name: string } } | { text: string })[];
  modelRefs?: { name: string }[];
  connectionRefs?: { name: string }[];        // egress only
  gitRepositoryRefs?: { name: string }[];
  endpointRefs?: { name: string }[];          // 0..16, unique (DM-Q-5, DM-INV-38)
  maxConcurrentInvocations?: number;
  // invocationMode, runtime.harnessProfile — Withdrawn (2026-12-10 r2/r4); rejected as unknown fields
}

// Endpoint DTO (spec = 05 EndpointSpec).
export interface EndpointSpecDTO {
  description?: string;
  permissions?: Flags;
  type: EndpointType;
  credentialRef?: { name: string };           // required for webhook / bearer-token, forbidden for open
  internal: boolean;                          // default true on create (proposed)
  external: boolean;                          // default false; needs inbound.external.baseUrl
  webhook?: {
    signature?: { algorithm?: "hmac-sha256"; header?: string; prefix?: string };
    deliveryIdHeader?: string;
    externalConfigUrl?: string;
    payload?: { includeHeaders?: string[]; preamble?: string; maxBodyBytes?: number };
  };
}

// Endpoint create / update may generate its Credential in the same commit (E39/E42; UC-19).
export interface EndpointWriteRequest extends WriteRequest<EndpointSpecDTO> {
  generateCredential?: {
    credentialName?: string;     // default "<endpoint>-webhook-secret" (webhook) / "<endpoint>-bearer-token" (bearer-token)
    flags?: Flags;               // default: Credential kind defaults (adminEdit set; Q-26)
    overlapSeconds?: number;     // rotation overlap for later regenerations (05 rotation.overlapSeconds)
  };
}
// ConnectionWriteRequest.generateWebhookSecret — Withdrawn (2026-12-10 r2: Connection is egress only)

// Credential create adds write-only value input (never echoed back). For source.type
// "existing" a value is optional and overwrites the named properties only when
// overwriteExisting is true (D-Q-24).
export interface CredentialCreateRequest<S> extends WriteRequest<S> {
  value?: ({ data: string } | { generate: true } | { basicAuth: { username: string; password: string } })
          & { overwriteExisting?: boolean };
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
        instance: {type: string, example: "/api/v1/workers/review"}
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
              reason:      {type: string, enum: [adminEdit, adminConnect, adminRelate, adminOnlyKind, flagsAdminOnly, credentialValue]}
                           # harness-selection reason: Withdrawn 2026-12-10 r2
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

Example 403 (UC-12 cases (b) and (c): user adds Model `fable` and subscribes Endpoint `api` (adminConnect set) on a Worker whose adminRelate is set):

```json
{
  "type": "https://adc.dev/problems/forbidden", "title": "Forbidden", "status": 403,
  "code": "forbidden", "detail": "Only an admin can change the contained lists of Worker 'review', attach Model 'fable' and subscribe it to Endpoint 'api'.",
  "instance": "/api/v1/workers/review", "traceId": "4bf92f3577b34da6a3ce929d0e0e4736",
  "violations": [
    {"reason": "adminRelate", "resource": {"kind": "Worker", "name": "review"},
     "association": {"container": {"kind": "Worker", "name": "review"}, "target": {"kind": "Model", "name": "fable"}, "role": "model", "as": "AS-3"}},
    {"reason": "adminRelate", "resource": {"kind": "Worker", "name": "review"},
     "association": {"container": {"kind": "Worker", "name": "review"}, "target": {"kind": "Endpoint", "name": "api"}, "role": "endpoint", "as": "AS-11"}},
    {"reason": "adminConnect", "resource": {"kind": "Model", "name": "fable"},
     "association": {"container": {"kind": "Worker", "name": "review"}, "target": {"kind": "Model", "name": "fable"}, "role": "model", "as": "AS-3"}},
    {"reason": "adminConnect", "resource": {"kind": "Endpoint", "name": "api"},
     "association": {"container": {"kind": "Worker", "name": "review"}, "target": {"kind": "Endpoint", "name": "api"}, "role": "endpoint", "as": "AS-11"}}]
}
```

Error-message hygiene: `detail` never contains secret values, raw runtime error bodies, or
stack traces; runtime messages copied into conditions are sanitised (truncated to 512 chars,
secret-regex scrubbed). *(The harness-selection reason of `05` DM-INV-27 is withdrawn with it,
2026-12-10 r2; Issue I-19.)*

#### 4.3.4 Operation list (E- and P-numbers)

Authz column: rules reference permission flags and PolicyEngine actions (§4.2.2). "auth" = any
authenticated principal (user or admin). All mutations: audited, one commit, response state
`Committed`. E3–E11 apply to every kind including `endpoints`; E39–E44 name the Endpoint-specific
behaviour explicitly (new 2026-12-10 r2).

| # | Method & path | Purpose | AuthZ rule | Success | Main errors |
|---|---|---|---|---|---|
| E1 | `GET /api/v1/me` | principal, role, CSRF token | auth | 200 | 401 |
| E2 | `GET /api/v1/config` | UI config: limits, telemetry link templates, console external URL, **Endpoint base URLs per side** (`inbound.internal.baseUrl`, `inbound.external.baseUrl` or absent) and whether each side manages ingress/DNS, the platform harness name, capabilities (`effortValues`, `requestForms`, `subPaths`), reserved Endpoint names | auth | 200 | 401 |
| E3 | `GET /api/v1/{kindPlural}` | list | auth (FR-013) | 200 | 401, 503 git (stale served with header) |
| E4 | `POST /api/v1/{kindPlural}` | create | `AuthorizeChange(nil, after)`: users only for Worker, Prompt with default flags (FR-011/012); adminConnect on each contained object (FR-015, FR-177) | 201 + `Location`, `ETag` | 403, 409 alreadyExists / existingEntryOverwriteRequired (Credential), 422, 503 |
| E5 | `GET /api/v1/{kindPlural}/{name}` | read | auth | 200 + `ETag` | 404 |
| E6 | `PUT /api/v1/{kindPlural}/{name}` | full replace (metadata.labels, flags?, spec) | `AuthorizeChange(before, after)`: adminEdit (FR-014), flags (FR-010), **container's adminRelate** for any change to its contained lists incl. a Worker's `endpointRefs` and an Endpoint's `credentialRef` (FR-017–FR-020, FR-177, FR-184), contained object's adminConnect for added entries (FR-015) | 200 + `ETag` | 403, 404, 409 conflict, 428, 422, 503 |
| E7 | `PATCH /api/v1/{kindPlural}/{name}` | JSON Merge Patch (`application/merge-patch+json`) — same semantics as E6 after merge | as E6 | 200 | as E6 |
| E8 | `DELETE /api/v1/{kindPlural}/{name}` | delete | adminEdit; for a containing object with adminRelate set and ≥ 1 contained entry: admin only (FR-021, DM-INV-23); containable kinds (incl. Endpoint with subscribers) blocked while contained (FR-031, FR-183) | 202 (state `Deleting`) | 403, 404, 409 referenced/conflict, 428 |
| E9 | `GET /api/v1/{kindPlural}/{name}/referrers` | "used by" list (containing objects; for an Endpoint: subscribing Workers) | auth | 200 | 404 |
| E10 | `GET /api/v1/{kindPlural}/{name}/status` | lifecycle status only (cheap poll) | auth | 200 | 404 |
| E11 | `PUT /api/v1/{kindPlural}/{name}/flags` | change flags only (UC-11) | admin only (`flagsAdminOnly`) | 200 + `ETag` + `affectedWorkers` | 403, 409 conflict, 428 |
| E12 | `GET /api/v1/credentials/{name}/value` | value metadata (no value) | auth | 200 | 404 |
| E13 | `PUT /api/v1/credentials/{name}/value` | set value (managed **and existing** entries, `00` §13.8) | `writeValue`: adminEdit unset or admin (FR-042/044) | 200 meta | 403, 409 valueReadOnly/conflict, 428, 503 |
| E14 | `POST /api/v1/credentials/{name}/value:generate` | generate / regenerate an Endpoint shared secret or bearer token (FR-043; managed, `generation.mode: random` only) | `writeValue` | 200 meta + **one-time** `value` | as E13, 422 (not generatable) |
| E15 | `POST /api/v1/credentials/{name}/value:rotate` | rotate: new value or regenerate, optional overlap (UC-14; the proxy accepts `value` and `previous` during the overlap) | `writeValue` | 200 meta (+ value if generated) | as E13 |
| E16 | `POST /api/v1/credentials/{name}/value:reveal` | reveal value (POST: not cacheable, audited; via short-lived ExternalSecret) | `revealValue`: adminEdit unset or admin (FR-016) | 200 `{value}` | 403 credentialValue, 404, 503 |
| E17 | `POST /api/v1/credentials/{name}:refresh` | force ESO refresh of all materialisations ("Force refresh", UC-14 1a) | `refreshValue` | 202 | 403, 404 |
| E18 | `POST /api/v1/prompt-chains:render` | render preview for an unsaved chain (FR-065) | auth (read-only; Prompts are readable by all) | 200 `Rendered` | 422 |
| E19 | `GET /api/v1/workers/{name}/rendered-prompt?model=` | rendered prompt of saved Worker | auth | 200 | 404 |
| E20 | `POST /api/v1/workers/{name}/runtime-agents/{model}/invocations` | **Withdrawn (2026-12-10)** — the console does not invoke agents (`00` §13.6); callers use the Endpoint URLs (E37, E44) | — | — | — |
| E21 | `GET /api/v1/invocations/{id}` | **Withdrawn (2026-12-10)** — no invocation history | — | — | — |
| E22 | `GET /api/v1/invocations/{id}/events` | **Withdrawn (2026-12-10)** | — | — | — |
| E23 | `POST /api/v1/invocations/{id}:cancel` | **Withdrawn (2026-12-10)** | — | — | — |
| E24 | `GET /api/v1/workers/{name}/invocations` | **Withdrawn (2026-12-10)** — telemetry links replace history (UC-15) | — | — | — |
| E25 | *(template list)* | **Withdrawn (2026-12-10 r2: no Connection templates, `00` §14.2)** | — | — | — |
| E26 | *(template detail)* | **Withdrawn (2026-12-10 r2: as E25)** | — | — | — |
| E27 | *(template instantiation)* | **Withdrawn (2026-12-10 r2: as E25; Connections are created with E4 only)** | — | — | — |
| E28 | `GET /api/v1/sync` | global GitOps/ArgoCD status: git head, snapshot age, ArgoCD revision/phase, lag | auth | 200 | — |
| E29 | `POST /api/v1/sync:refresh` | ask ArgoCD to refresh + refetch git | auth (rate limited 1/10 s per principal) | 202 | 429 |
| E30 | `GET /api/v1/watch?kinds=` | SSE stream of `StatusEvent` (lifecycle/status changes only; invocation updates withdrawn) | auth | 200 SSE | — |
| E31 | `POST /webhooks/…` | **Withdrawn (2026-12-10) as a console route** — calls to `webhook` Endpoints are served by the Inbound Auth Proxy (P1) | — | — | — |
| E32 | `POST /internal/a2a/push/{token}` | **Withdrawn (2026-12-10)** — no push callbacks to the console | — | — | — |
| E33 | `POST /hooks/gitops` | GitOps repo push event → refetch (FR-135) | HMAC (`X-Hub-Signature-256`) with `gitops.webhookSecret` | 204 | 401 |
| E34 | `GET /healthz`, `GET /readyz` | liveness/readiness (NFR-021) | none (health port 8081; `/readyz` also via ingress without detail) | 200 / 503 | — |
| E35 | `GET /metrics` | Prometheus metrics | none, internal port 9090 only (NetworkPolicy) | 200 | — |
| E36 | `GET /auth/login`, `GET /auth/callback`, `POST /auth/logout` | OIDC BFF operations | none / session | 302 / 204 | 401 |
| E37 | `GET /api/v1/workers/{name}/endpoints` (new 2026-12-10; *rewritten r2*) | Endpoint URLs of the Worker: per Runtime Agent and subscribed Endpoint, the URL per enabled side, card URL, type, served modes with the A2A request form per mode, readiness, `routed`, disabled marker (UC-18, UI-17, FR-078, FR-175) | auth (all users see Endpoint URLs, `02` §5) | 200 | 404 |
| E38 | `GET /api/v1/runtime/platform` (new 2026-12-10; *re-scoped r2:* was the harness-profile list) | read-only display of the platform harness (name, image) and the default AgentTemplate's MCP tools, Skills and data-source count D (FR-077, FR-079, UI-7); no override exists | auth | 200 | 503 kubernetes |
| E39 | `POST /api/v1/endpoints` (new r2) | create an Endpoint (UC-19) — E4 on `endpoints` with the optional write-only `generateCredential` (Credential generated in the same commit, one-time value in the response) | admin only (`adminOnlyKind`, proposed Q-36 a); referencing an existing Credential: its adminConnect (FR-184) | 201 + `ETag` (+ `generatedCredential {name, value}` once) | 403, 409 alreadyExists, 422 (DM-INV-33/34/35/37/39), 503 |
| E40 | `GET /api/v1/endpoints` (new r2) | list Endpoints with type, modes, sides, enabled flag, subscriber count (UI-2) — E3 on `endpoints` | auth | 200 | 401 |
| E41 | `GET /api/v1/endpoints/{name}` (new r2) | read an Endpoint incl. `status.sides[]`, `subscribers[]`, `proxyConfigHash` (UI-22) — E5 on `endpoints` | auth | 200 + `ETag` | 404 |
| E42 | `PUT` / `PATCH /api/v1/endpoints/{name}` (new r2) | update type, description, webhook settings, side flags (enable / disable, UC-20), Credential reference (optionally `generateCredential`) — E6/E7 on `endpoints` | adminEdit (default set); Credential change additionally Endpoint adminRelate + Credential adminConnect (FR-184) | 200 + `ETag` | 403, 404, 409 conflict, 422, 428 |
| E43 | `DELETE /api/v1/endpoints/{name}` (new r2) | delete an Endpoint without subscribers; its Credential is not deleted (FR-183) — E8 on `endpoints` | adminEdit; Endpoint adminRelate with a Credential → admin only (FR-021) | 202 | 403, 404, 409 referenced (lists subscribing Workers, hint "disable instead") |
| E44 | `GET /api/v1/endpoints/{name}/urls` (new r2) | Endpoint URLs per subscribed Runtime Agent and enabled side, with `routed` and readiness (UI-22, FR-175) | auth | 200 | 404 |

Worker subscriptions are changed with E6/E7 on the Worker (`spec.endpointRefs`); there is no
separate subscription operation (one commit per Worker change, FR-131).

**Inbound Auth Proxy HTTP surface (C17; not console routes, listed for completeness;
*rewritten 2026-12-10 r2–r5*).** All agent-facing requests use the Endpoint URL
`<base-url>/<endpoint>/<worker>-<model>[<rest>][?<query>]`; the Endpoint **type** decides which of
P1–P3 applies. The former paths `<webhookPath>/<connection>/<id>` and `<agentPathPrefix>/<agent>`
are withdrawn (r2).

| # | Method & path (listener) | Purpose | Auth | Success | Main errors |
|---|---|---|---|---|---|
| P1 | `POST <base>/<e>/<a>[<rest>][?<query>]` on a `webhook` Endpoint (side listener of each enabled side) | webhook delivery (UC-10) → converted to async A2A `SendMessage` + `returnImmediately` (FR-172, FR-186) | HMAC-SHA256 signature (`WebhookVerifier`) | 202 `{taskId, traceId}` | 404, 413, 401, 400 `modeNotAllowedForEndpointType`, 405, 429, 503 |
| P2 | `POST <base>/<e>/<a>[<rest>][?<query>]` on an `open` or `bearer-token` Endpoint | A2A JSON-RPC (`SendMessage` with or without `returnImmediately`, `SendStreamingMessage` SSE, `GetTask`, `SubscribeToTask`, …) forwarded verbatim to `adc-ingress` → kagent (UC-22, UC-23, FR-180, FR-187) | `open`: none; `bearer-token`: `Authorization: Bearer <token>` | as returned by kagent (200 JSON / SSE); kagent 404 for unserved remainders (GAP-34) | 404, 413, 401, 429, 503 |
| P3 | `GET <base>/<e>/<a>/.well-known/agent-card.json` on an `open` or `bearer-token` Endpoint (and other non-POST requests) | agent card (URLs rewritten by agentgateway, `06` §6.6, V-19) | as P2 | 200 | 404, 401, 503; on `webhook` Endpoints 405 |
| P4 | `GET /healthz`, `GET /readyz` (ops port 9090) | liveness; readiness = routing table loaded, Secret cache synced | none (not exposed through ingress) | 200 / 503 | — |
| P5 | `GET /status` (ops port 9090; new r2, proposed) | loaded routing-table `hash` and per-Endpoint hashes for `ProxyConfigLoaded` (FR-181, `06` §8) | none; reachable only from `adc-controller` (NetworkPolicy) | 200 JSON | 503 (no table) |

#### 4.3.5 Operation details (normative excerpts)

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
  exist in the snapshot (FR-035), incl. every `endpointRefs[]` entry (DM-INV-06, DM-INV-38;
  subscribing to a **disabled** Endpoint is allowed, UC-21 2c); derived Runtime Agent ids unique
  and ≤ 63 (FR-071/072); distinct Prompt refs ≤ `capabilities.maxDistinctPromptRefs` (`18 − D`,
  §3.7); Connection rules not ambiguous on the same origin (FR-093); rendered prompt ≤ 256 KiB
  (FR-067); PolicyEngine allows (incl. contains rules and the adminConnect of each added Model,
  Connection, GitRepository and Endpoint, §4.2.2); no withdrawn field (`invocationMode`,
  `runtime`) present (422 `InvalidSpec`). *(Harness-selection checks and Helm Worker defaults:
  Withdrawn 2026-12-10 r2/r4.)*
* **Post (201):** one commit containing exactly `console/workers/<name>.yaml` (FR-131);
  response `status.state = Committed`; audit `create`; ArgoCD refresh requested. Zero Models is
  allowed (FR-073) — the response then contains `status.warnings: ["NoModels"]`; the UI shows the
  UC-8 dialog *before* calling the API (the API does not require a confirmation flag).
  Subscriptions are kept with zero Models; such a Worker has no Endpoint URLs (DM-INV-28 note).
* **Not guaranteed at 201:** sync, runtime readiness or routing (see §6).

**E6 Update** — same pre-conditions plus `If-Match` = current version and name in body = path
name (FR-032 immutable). **Post:** commit; for Worker: Runtime Agents added/removed/updated after
sync in one reconcile (FR-074); changed `endpointRefs` add/remove the `ep-<e>` rules of the
Worker's `<a>-inbound` routes and the routing-table routes (`06` §1.4); Endpoint URLs change when
Model names or subscriptions change (`<base>/<endpoint>/<worker>-<model>`). The single platform
harness never changes per Worker (no Agent recreation from a Worker edit).

**E8 Delete.** Pre: `If-Match`; not referenced (for Prompt, Model, Connection, GitRepository,
Credential, Endpoint; FR-031, FR-183) — evaluated inside the commit transaction; PolicyEngine
allows. Post: one commit removing the manifest (for a managed Credential, the secret/ESO value is
deleted **after** the commit succeeds, then cleanup is retried by C6 if it failed — FR-045);
response `202` with `state: Deleting`; Runtime Agents/routes removed after sync (FR-076); after a
Worker delete its Endpoint URLs answer 404 at the proxy and the Endpoints are unaffected
(DM-INV-23). 409 body lists referrers (for an Endpoint: the subscribing Workers, plus `detail`
"disable the Endpoint instead", UI-15).

**E39 / E42 Create or update an Endpoint** (new 2026-12-10 r2; UC-19, UC-20; `05` §3.8).

```yaml
/api/v1/endpoints:
  post:
    operationId: createEndpoint
    parameters:
      - {in: header, name: Idempotency-Key, schema: {type: string, maxLength: 64}}   # required when generateCredential is set
      - {in: header, name: X-CSRF-Token, required: true, schema: {type: string}}
    requestBody:
      required: true
      content: {application/json: {schema: {$ref: "#/components/schemas/EndpointWriteRequest"}}}
    responses:
      "201":
        headers: {ETag: {schema: {type: string}}, Location: {schema: {type: string}}, X-ADC-Commit: {schema: {type: string}}}
        content:
          application/json:
            schema:
              allOf:
                - {$ref: "#/components/schemas/EndpointResource"}
                - type: object
                  properties:
                    generatedCredential: {type: object, properties: {name: {type: string}, value: {type: string}}}   # once
      "403": {$ref: "#/components/responses/Problem"}
      "409": {$ref: "#/components/responses/Problem"}
      "422": {$ref: "#/components/responses/Problem"}
      "503": {$ref: "#/components/responses/Problem"}
```

* **Pre:** admin (admin-only kind, proposed; users get 403 `adminOnlyKind`); name valid, ≤ 63,
  not reserved (`healthz`, `livez`, `readyz`, `metrics`; DM-INV-39); `credentialRef` present for
  `webhook` / `bearer-token` and absent for `open` (DM-INV-33) — or `generateCredential` set
  instead (then the generated Credential has the matching type, `webhook-shared-secret` or
  `bearer-token`, `source.type: managed`, `generation.mode: random`); the referenced Credential's
  type matches (DM-INV-34) and it is not used by another Endpoint, a Model or a binding
  (DM-INV-35, 422 `CredentialAlreadyUsedByEndpoint`); `external: true` only when
  `inbound.external.baseUrl` is configured (DM-INV-37, 422 `ExternalBaseUrlNotConfigured`);
  `webhook` settings only for type `webhook`; `payload.maxBodyBytes ≤ inbound.proxy.maxBodyBytes`
  (proposed); PolicyEngine allows (E42: adminEdit; a changed `credentialRef` additionally the
  Endpoint's adminRelate and the new Credential's adminConnect). Changing `type` requires a
  matching Credential in the same request (DM-INV-34).
* **Post (201/200):** with `generateCredential`: `CredentialStore.Generate` first, then **one
  commit with two files** (`console/credentials/<cred>.yaml`, `console/endpoints/<e>.yaml`; `05`
  §8.2) with `KnownSecrets=[value]`; compensation `CredentialStore.Delete` on commit failure
  (as E4 for Credentials); the value is returned **once** (UI-12). Without it: one file. Audit
  `create` (×2 with a generated Credential) + `generateValue`. After sync C7 creates the
  Credential ExternalSecret in `adc-system`, the ingress routes of the enabled sides, the routing
  table entry (once a Worker subscribes, also its routes); the proxy reloads (§5.14).
* **Disable / re-enable (UC-20):** E42 with `internal: false, external: false` — the Endpoint,
  its subscriptions and its Credential stay; after sync the ingress routes, `ep-<e>` rules and
  table entries are removed and every URL answers 404; `status.enabled=false`, condition
  `Enabled=False, Disabled` (informational, phase stays `Ready`, DM-Q-19).
* **Not guaranteed at 201/200:** ingress acceptance, DNS publication or proxy reload (see
  `IngressReady`, `DNSReady`, `ProxyConfigLoaded`, §6.1).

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
              regenerate: {type: boolean}          # managed Credentials with generation.mode random only (Endpoint secrets/tokens)
              overlapSeconds: {type: integer, minimum: 0, maximum: 604800, default: 0}  # Endpoint Credentials: proxy accepts value + previous (Q-13)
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
  (else 409 `valueReadOnly`, DM-INV-32); `regenerate`/E14 only for `managed` Credentials with
  `generation.mode: random` — Endpoint shared secrets and generated bearer tokens (else 422);
  PolicyEngine `writeValue`. Both `managed` and `existing`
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
  worker?: string;               // name for generated sections; default "<worker>"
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

**E20–E24 Invocation operations — Withdrawn (2026-12-10).** The console does not invoke agents
and keeps no invocation history (`00` §13.6). Their request/response types (`InvokeRequest`,
`InvocationResource`), mode-selection rules and SSE event vocabulary are removed. Callers use the
Endpoint URLs from E37/E44 against the Inbound Auth Proxy (P1–P3), choosing the mode per request
through the A2A request form within what the Endpoint type serves (`06` §7).

**E31 Webhook ingress — Withdrawn (2026-12-10) as a console route**, now P1 (below).

**E37 Endpoint URLs of a Worker** (new 2026-12-10; *rewritten r2–r5*; UC-18, UI-17, FR-078,
FR-175, FR-186).

```ts
interface WorkerEndpoints {
  worker: string;
  protocol: "a2a";                                         // Capabilities.CallerProtocol
  requestForms: Record<Mode, string>;                      // Capabilities.RequestForms (06 §7)
  runtimeAgents: {
    name: string; model: string;                           // <worker>-<model>
    state: "Pending" | "Ready" | "Error"; reason?: string;
    endpointUrls: EndpointUrl[];                           // one per subscribed Endpoint (§4.3.2)
  }[];
  hints: string[];  // e.g. "NoModels", "NoEnabledEndpoint", "ExternalBaseUrlNotConfigured", "SubPathsServedByRuntime"
  // invocationMode, a2aMethod, externalAgentCallsEnabled, webhooks[] — Withdrawn (2026-12-10 r2–r4)
}
```

* Pre: Worker exists in the snapshot. Post: no side effects. URLs are computed by C18 from Helm
  values, the Worker's `modelRefs` and its subscribed Endpoints' types and side flags (so they are
  shown even before routing, with `routed=false` and the status reason, UC-18); readiness and
  `routed` come from the status ConfigMap. Zero Models → empty `runtimeAgents`, hint `NoModels`
  (UC-8, FR-073); a disabled subscribed Endpoint → entry with `disabled: true` and no URLs.
* The response carries the caller hint that further path segments and the query are passed
  through verbatim but kagent serves only JSON-RPC on the bare URL and the agent card (`06`
  GAP-34; hint `SubPathsServedByRuntime` with `Capabilities.SubPaths`).
* Example: base `https://api.example.com`, Endpoint `github`, Worker `review`, Model `alpha` →
  `{endpoint: "github", type: "webhook", modes: ["async"], external:
  "https://api.example.com/github/review-alpha", routed: true}`.

**E44 Endpoint URLs of an Endpoint** (new 2026-12-10 r2; UI-22). Response
`{endpoint, type, modes, enabled, sides: EndpointSideStatus[], subscribers:
EndpointSubscriber[]}` (§4.3.2; computed by C18 like E37, readiness from the Endpoint's and the
Workers' status ConfigMaps). Pre: Endpoint exists. Post: no side effects.

**E38 Platform harness and default AgentTemplate** (new 2026-12-10; *re-scoped r2*). Response
`TemplateSummary` (§4.2.8): `{harness: "adc-kagent", harnessImage, template:
"adc-default-kagent", mcpTools, skills, plugins, dataSources}`; read-only. There is one harness for
all Workers (`00` §14.5); MCP tools and Skills are **not editable** in the console (`00` §13.2,
FR-079). *(The profile list and the admin override allow-list: Withdrawn 2026-12-10 r2.)*

**P1 Webhook delivery (Inbound Auth Proxy; rewritten r2–r5).** `POST
<base>/<e>/<a>[<rest>][?<query>]` on a `webhook` Endpoint. Request: any content type, raw body ≤
`min(webhook.payload.maxBodyBytes, inbound.proxy.maxBodyBytes)` (default 1 MiB), signature header
per the Endpoint (default `X-Hub-Signature-256: sha256=<hex>`). Response `202`:
`{"taskId":"…","traceId":"…"}`. Guarantees: processing order of §3.17 (404 → 413 → 401 → 404 →
400); verification before any payload parsing; the converted message is sent to exactly the
Runtime Agent named in the path (no fan-out); at-most-once dispatch per delivery id within the
dedupe window (per replica, D-Q-38). Webhook Endpoints serve **async only** (FR-186): sync,
streaming and task-operation request forms → 400 `modeNotAllowedForEndpointType`; result
retrieval is not offered on webhook Endpoints (proposed, `05` DM-Q-18, D-Q-30).

**P2/P3 Calls on `open` and `bearer-token` Endpoints (Inbound Auth Proxy; rewritten r2–r5).** The
proxy does not interpret A2A bodies on these types (all three modes are allowed, so no
classification is needed) except to enforce the size limit; the caller selects async (`SendMessage`
+ `configuration.returnImmediately: true`), sync (`SendMessage`) or sync-streaming
(`SendStreamingMessage`) per request (`00` §17; kagent honouring the form: `06` V-25 / GAP-35).
Responses (incl. SSE) are streamed through unbuffered. Callers send `A2A-Version: 1.0` and, for
`bearer-token`, `Authorization: Bearer <token>` (`06` §7). Async results are obtained by `GetTask`
/ `SubscribeToTask` on the **same** Endpoint URL or by push notifications to a caller-supplied URL
(`06` GAP-11); REST-style paths appended to the URL are forwarded verbatim but answered 404 by
kagent (`06` GAP-34). The console is never a callback target.

**Proxy error model (P1–P5; new 2026-12-10, `07` I-34; rewritten r2–r5).** The Inbound Auth
Proxy is not the console API and does not use the console `Problem.code` enum of §4.3.3. Its
problems (`application/problem+json`, members **only** `type`, `title`, `status`, `traceId` — no
`detail`, `code` or `violations`, to avoid disclosure; **exception:** the 400 carries
`reason: "modeNotAllowedForEndpointType"` because the caller is already authenticated and the
reason is decided, `00` §17) are identified by the `type` URI
`https://adc.dev/problems/proxy/<name>`. Checks run in the order of §3.17 (step in brackets):

| Status | `type` name | When |
|---|---|---|
| 202 | — (body `{"taskId": "<A2A task id>", "traceId": "<trace id>"}`) | P1 delivery accepted and dispatched to the Runtime Agent; duplicate delivery id within the dedupe window → 202 with the **original** `taskId`; GAP-35 fallback → 202 with a proxy-generated id (D-Q-32) |
| 404 | `notFound` | [1] path has fewer than two segments after the side's base path; [2] unknown Endpoint, **disabled** Endpoint or Endpoint not enabled on this side; [4b] unknown Runtime Agent or Runtime Agent whose Worker does not subscribe to the Endpoint — identical bodies and comparable timing (`00` §13.10, §15.1, FR-179) |
| 413 | `payloadTooLarge` | [3] body above the Endpoint / proxy limit |
| 401 | `unauthenticated` | [4a] `bearer-token`: missing/wrong token; `webhook`: missing/invalid signature — on a known, enabled Endpoint, **before** the subscription check, so an unauthenticated caller learns nothing about subscriptions (I-24) |
| 400 | `modeNotAllowedForEndpointType` (also as body member `reason`) | [5] a mode the Endpoint type does not serve (`webhook`: sync, sync-streaming, task operations) (`00` §17, FR-186) |
| 405 | `methodNotAllowed` | [5] non-POST (incl. agent card) on a `webhook` Endpoint (proposed) |
| 429 | `tooManyRequests` | per-(Endpoint, source) authentication-failure bucket exhausted, `open`-Endpoint request limit (proposed), or concurrency limit returned by agentgateway (Q-10); `Retry-After` set |
| 503 | `unavailable` | no routing table loaded, the Endpoint's Credential Secret not cached, or `adc-ingress`/kagent unreachable; `Retry-After` set |

Streaming responses, A2A JSON-RPC errors and HTTP statuses returned by kagent on P2/P3 (incl. its
404 for unserved remainders, GAP-34) are passed through unchanged. *(Withdrawn r2: 401
`externalAgentAuthNotConfigured` — callers are authenticated by Endpoint type on both sides.)*

**E34 Readiness semantics.** `adc-console /readyz` = initial git clone done ∧ informers synced
(object and status ConfigMaps, Application) ∧ IdP discovery done ∧ required secrets present (UC-1)
∧ Endpoint base URLs valid (`inbound.internal.baseUrl` present). After becoming ready, git/IdP
outages do **not** flip readiness (degraded mode, §6.4); they are reported in E28 and alerts.
`adc-controller /readyz` = runtime CRDs present ∧ caches synced ∧ (webhook cert loaded, only if the
optional validating webhook is enabled). `adc-inbound-proxy /readyz` = P4.

---

## 5. Key sequences

Participants: `UI` (C1), `API` (C2 incl. C3/C4/C5/C13/C14/C18 modules), `PE` (PolicyEngine),
`OS` (Object Store), `CS` (Credential Store), `GIT` (GitOps repo), `ARGO` (ArgoCD), `K8S`
(Kubernetes API), `CTRL` (C6 + C7), `KAG` (kagent controller/A2A), `RA` (Runtime Agent),
`AGW` (agentgateway egress), `AGWI` (agentgateway Gateway `adc-ingress` behind the proxy),
`ING` (side ingress Gateway, e.g. external `adc-edge`, behind tunnel / API Gateway), `IAP`
(Inbound Auth Proxy, C17), `ESO`, `DNS` (DNS automation, proposed). Examples use Worker
`review`, Models `alpha`/`beta`, Endpoints `github` (webhook, external only) and `api`
(bearer-token, both sides) as in `05`/`06` §9.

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
  U->>UI: fill form (Models alpha, beta; Endpoints github, api), Save
  UI->>API: POST /api/v1/workers (X-CSRF-Token, Idempotency-Key)
  API->>OS: Mutate(Build)
  OS->>GIT: fetch head
  OS->>OS: Build on latest tree: JSON Schema, names, refs (incl. endpointRefs), collisions, capabilities (18 - D)
  OS->>PE: AuthorizeChange(user, nil, worker, flags)
  PE-->>OS: Allowed (no added object has adminConnect)
  OS->>OS: Codec.Encode -> ConfigMap worker.review (envelope, spec.yaml, change-id)
  OS->>GIT: push commit "create worker/review by sub" (Console-Actor trailer, 05 §8.3)
  GIT-->>OS: ok (sha C1)
  OS-->>API: CommitResult(C1, version)
  API->>API: audit create
  API-)ARGO: request refresh (annotation on Application)
  API-->>UI: 201 state=Committed, ETag, X-ADC-Commit C1
  UI->>API: GET /api/v1/watch (SSE, lifecycle events)
  ARGO->>GIT: fetch C1
  ARGO->>K8S: apply ConfigMap worker.review in adc-objects (VAP: writer, envelope)
  K8S-->>CTRL: watch event (StorageBackend)
  CTRL->>CTRL: decode + re-validate, resolve refs, render prompt per Model, WorkerDesired (+ Endpoint URLs via C18)
  CTRL->>K8S: add finalizer runtime-cleanup on worker.review (finalizers only)
  CTRL->>K8S: SSA worker CM, merged AgentTemplates (default template + console fields), Agents review-alpha, review-beta (harnessRef adc-kagent), gateway tokens, EgressPolicies (06 §9)
  K8S-->>KAG: Agent objects
  KAG->>KAG: compile revision, start actors
  KAG->>K8S: Agent.status Ready
  CTRL->>K8S: HTTPRoutes review-alpha-inbound, review-beta-inbound (rules ep-github, ep-api), keys in adc-gwkeys-<c>
  CTRL->>K8S: regenerate adc-inbound-routes (routes github/review-alpha, github/review-beta, api/review-alpha, api/review-beta)
  K8S-->>IAP: routing table watch event, atomic swap
  CTRL->>IAP: GET :9090/status (per-Endpoint hashes)
  K8S-->>CTRL: Agent status, HTTPRoute Accepted
  CTRL->>K8S: status ConfigMap adc-status/worker.review (Ready, runtimeAgents[].endpointUrls routed=true)
  CTRL->>K8S: status ConfigMaps endpoint.github, endpoint.api (subscribers, usedBy)
  K8S-->>API: informer: ArgoCD revision C1 Synced, status ConfigMap Ready
  API-->>UI: SSE StatusEvent Committed -> Syncing -> Synced -> Ready
  UI->>API: GET /api/v1/workers/review/endpoints (E37)
  API-->>UI: Endpoint URLs per Runtime Agent and subscribed Endpoint (UI-17)
```

Error branches: validation/authorization failures return 422/403 with nothing committed (e.g.
subscribing to an Endpoint with adminConnect set → 403 `adminConnect`); push non-ff → Build
repeated (≤ 3×); VAP rejection or ArgoCD sync failure → `Error` with ArgoCD's message; kagent
`Accepted=False` → Runtime Agent `Error` with sanitised reason, Worker `Degraded` (some agents
ready) or `Error`; inbound route rejected → `InboundRoutesAccepted=False`, the affected
`endpointUrls[].routed=false`.

### 5.2 Admin creates a Connection with a generated webhook secret — Withdrawn (2026-12-10 r2)

Withdrawn: a Connection is egress only (`00` §14.1); inbound configuration and its generated
shared secret belong to an Endpoint — see §5.14. Connections are created with E4 like every other
admin-only kind (no template step, `00` §14.2).

### 5.3 Sync invocation — Withdrawn (2026-12-10)

Withdrawn with C9/C10 and E20 (`00` §13.6). The call path for calls to Endpoints is §5.12.

### 5.4 Streaming invocation — Withdrawn (2026-12-10)

Withdrawn. Streaming (`SendStreamingMessage`) on `open` / `bearer-token` Endpoints is passed
through by the Inbound Auth Proxy (§5.12); the console does not relay streams (`06` GAP-16
withdrawn).

### 5.5 Async invocation with push notification — Withdrawn (2026-12-10)

Withdrawn. Async calls and push notifications are between the caller and kagent through the
proxy path (`06` §7, GAP-11); the console is never a callback target.

### 5.6 Inbound webhook trigger (UC-10) — external system → `webhook` Endpoint → proxy → agentgateway → kagent

*Rewritten (2026-12-10 r2–r5, ADR-004, `06` §6.4).* The console is not on this path.

```mermaid
sequenceDiagram
  autonumber
  participant GH as External system (GitHub)
  participant ING as API Gateway / tunnel + external ingress Gateway adc-edge
  participant IAP as Inbound Auth Proxy (external listener :8081)
  participant AGWI as agentgateway adc-ingress
  participant KAG as kagent A2A (:8083)
  participant RA as Runtime Agent review-alpha
  GH->>ING: POST https://api.example.com/github/review-alpha (X-Hub-Signature-256, X-GitHub-Delivery, X-GitHub-Event)
  ING->>ING: TLS, origin-verify (MVP), rate limit, HTTPRoute adc-ep-github-external (PathPrefix /github, no rewrite)
  ING->>IAP: forward path and query unchanged to adc-inbound:8081
  IAP->>IAP: [1] strip base path, split /github + /review-alpha + rest
  alt [2] github unknown, disabled or not enabled on external
    IAP-->>GH: 404
  else [3] body over maxBodyBytes
    IAP-->>GH: 413
  else [4a] HMAC-SHA256 invalid (value and previous, constant time)
    IAP->>IAP: log, metric, failure bucket per (Endpoint, source)
    IAP-->>GH: 401
  else [4b] review-alpha unknown or review not subscribed to github
    IAP-->>GH: 404 (same body as [2])
  else [5] JSON-RPC sync / streaming / task operation
    IAP-->>GH: 400 modeNotAllowedForEndpointType
  else [6] duplicate X-GitHub-Delivery within the window
    IAP-->>GH: 202 {original taskId}
  else valid delivery
    IAP->>IAP: [6] convert: SendMessage, returnImmediately true, message = preamble + X-GitHub-Event line + raw body
    IAP->>IAP: [7] strip signature header, Authorization, Cookie, X-User-Id; identity JWT sub=endpoint:github; X-Forwarded-Host
    IAP->>AGWI: POST /github/review-alpha (A2A-Version 1.0, traceparent)
    AGWI->>AGWI: HTTPRoute review-alpha-inbound rule ep-github, concurrency limit if set
    AGWI->>KAG: POST /agents/adc-runtime/review-alpha (ReplacePrefixMatch, a2a backend adc-kagent-a2a)
    KAG->>RA: start task (trusted-proxy principal endpoint:github)
    KAG-->>AGWI: Task (accepted, returnImmediately; GAP-35 / V-25)
    AGWI-->>IAP: 200 JSON-RPC result
    IAP-->>GH: [8] 202 {taskId, traceId}
  end
```

Only `review-alpha` receives the delivery — no other Runtime Agent of `review` and no other
subscriber of `github` (no fan-out, FR-178). Results of webhook-triggered runs are visible in
kagent and telemetry (UC-15); nothing is recorded by the console. If kagent does not return
immediately, the D-Q-32 fallback answers `202` after `inbound.proxy.webhook.acceptTimeout`.

### 5.7 Egress call from a Runtime Agent through agentgateway

```mermaid
sequenceDiagram
  autonumber
  participant RA as Runtime Agent review-alpha
  participant SUB as kagent Substrate egress (EgressPolicy review-alpha-egress)
  participant AGW as agentgateway egress Gateway
  participant GH as api.github.com
  RA->>SUB: GET http://adc-egress.adc-egress.svc.cluster.local:8080/c/github-api/api/repos/acme/app/issues<br/>X-ADC-Gateway-Token: kagent-credential-injected, traceparent
  SUB->>SUB: origin allowed? (only gateway origin) else deny
  SUB->>AGW: replace X-ADC-Gateway-Token with agent token from Secret review-alpha-gw-token
  AGW->>AGW: HTTPRoute github-api-api, rule read: PathPrefix /c/github-api/api/repos/acme/app + GET
  AGW->>AGW: apiKeyAuthentication (policy github-api-api-access): token is a key in Secret adc-gwkeys-github-api?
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
  UI-->>U: lock on chain, Models, Connections, GitRepositories, Endpoint subscriptions; fable greyed out; flag checkboxes disabled; description editable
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
  A->>API: POST /credentials/github-webhook-secret/value:rotate {regenerate true, overlapSeconds 86400} If-Match v3
  API->>API: AuthorizeAction(writeValue); not pinned
  API->>CS: Generate(c, expectedVersion 3, keepPrevious 24h)
  CS->>K8S: update push Secret (value, previous, previousUntil, value-version 4)
  CS->>K8S: PushSecret reconciles (remote store)
  ESO->>ESO: push to provider entry (managed: whole entry, existing: named properties only)
  API->>GIT: commit "rotate credential/c by sub" (spec.valueVersion 4)
  API->>API: audit rotateValue v4
  API-->>A: 200 meta v4 + one-time value + link to the Endpoint's webhook.externalConfigUrl (UC-14 step 4)
  GIT-->>K8S: ArgoCD syncs ConfigMap credential.c (valueVersion 4)
  K8S-->>CTRL: valueVersion 4 > status.observedValueVersion 3
  CTRL->>K8S: annotate ExternalSecrets adc-cred-c force-sync (ASM-05)
  ESO->>K8S: update materialised Secrets where consumed (adc-system for Endpoint Credentials; adc-egress / adc-runtime for bindings and Model keys)
  K8S-->>AGW: Secret change, new injected credential (egress bindings only, 06 GAP-20)
  K8S-->>IAP: Secret informer update (adc-cred-github-webhook-secret), accepts value + previous until expiry
  CTRL->>K8S: status ConfigMap credential.c: observedValueVersion 4, materializations refreshed
```

The example rotates the shared secret of the `webhook` Endpoint `github`; a `bearer-token`
Endpoint's token rotates the same way (the proxy accepts `value` and `previous` during the
overlap; alternative without overlap: subscribe the Workers to a second Endpoint, `05` DM-Q-6,
D-Q-36). For an `existing` entry rotated in the provider itself (not through the console), the actor uses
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
  A->>UI: Delete Model beta
  UI->>API: GET /models/beta/referrers
  API-->>UI: [Worker/review, Worker/docs]
  UI-->>A: dialog: blocked, lists referencing Workers (UI-15)
  A->>API: DELETE /models/beta If-Match (direct call)
  API->>OS: Mutate(Build)
  OS->>GIT: fetch head
  OS->>OS: Build on latest tree: Referrers(Model/beta) not empty
  OS-->>API: ReferencedError [review, docs]
  API-->>A: 409 referenced with referrers
  Note over OS,GIT: Concurrent race: a user's Worker save adding beta and the admin's delete<br/>are serialised by the commit transaction, the loser re-runs Build on the new tree and fails (409 or 422)
  Note over GIT: Out-of-band git delete: ArgoCD prunes, but finalizer console.adc.dev/in-use keeps the object ConfigMap<br/>until referrers are gone, status Deleting with reason InUse
```

### 5.11 User views a Runtime Agent's Endpoint URLs (UC-18; new 2026-12-10; rewritten r2)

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
  API->>OS: Snapshot (worker.review, endpoint.github, endpoint.api) + status ConfigMap of worker.review
  API->>EPR: URLs(e, type, enabled sides, review, m) for each subscribed Endpoint e and each modelRefs entry m
  EPR-->>API: github (external only): https://api.example.com/github/review-alpha; api: https://agents.internal.example.com/api/review-alpha and https://api.example.com/api/review-alpha (and the same for review-beta)
  API-->>UI: runtimeAgents[] (state, endpointUrls[] with type, modes, routed, card URLs), requestForms, hints
  UI-->>U: copy buttons; per URL the type and served modes (github: async only); "Pending: <reason>" for non-routed pairs; disabled Endpoints listed without URLs
```

### 5.12 Caller calls a Runtime Agent through a `bearer-token` Endpoint (UC-22; outside the console; rewritten r2–r5)

```mermaid
sequenceDiagram
  autonumber
  participant C as Internal caller (partner CI)
  participant ING as internal ingress Gateway adc-internal
  participant IAP as Inbound Auth Proxy (internal listener :8080)
  participant AGWI as agentgateway adc-ingress
  participant KAG as kagent A2A (:8083)
  participant RA as Runtime Agent review-beta
  C->>ING: POST https://agents.internal.example.com/api/review-beta<br/>SendStreamingMessage, Authorization: Bearer t, A2A-Version 1.0, traceparent
  ING->>IAP: HTTPRoute adc-ep-api-internal (PathPrefix /api) → adc-inbound:8080, path and query unchanged
  IAP->>IAP: [1] split /api + /review-beta; [2] api enabled on internal; [3] size ok
  IAP->>IAP: [4a] constant-time compare of t with value / previous of adc-cred-api-bearer-token
  alt token wrong or missing
    IAP-->>C: 401
  else [4b] review-beta not routed for api
    IAP-->>C: 404
  else authenticated and routed (bearer-token serves all three modes: no body parsing)
    IAP->>IAP: [7] strip Authorization, Cookie, X-User-Id; identity JWT sub=endpoint:api
    IAP->>AGWI: POST /api/review-beta (body unchanged, streaming, no buffering)
    AGWI->>KAG: /agents/adc-runtime/review-beta (rule ep-api, ReplacePrefixMatch, a2a backend)
    KAG->>RA: execute (session = contextId)
    loop SSE events
      KAG-->>AGWI: status / message / artifact updates
      AGWI-->>IAP: pass-through
      IAP-->>C: pass-through
    end
  end
  Note over C,IAP: async: SendMessage + configuration.returnImmediately true → Task; later GetTask on the same URL.<br/>POST …/api/review-beta/tasks/42 is forwarded verbatim but answered 404 by kagent (06 GAP-34).<br/>open Endpoints: same flow without step 4a (identity endpoint:<e> shared by all callers, GAP-36).
```

### 5.13 Inference call through a per-Model LLM route — Withdrawn (2026-12-10 r3)

Withdrawn with the per-Model LLM route and the Helm reasoning switch (`00` §15.4, `06` §3.2):
inference goes from the Runtime Agent directly to the Model's endpoint with the key injected by
kagent from the ModelConfig; the only effort value `default` sends no thinking/effort
parameters. The future option is documented in `06` §3.2.1 only.

### 5.14 Admin creates an Endpoint with a generated Credential (UC-19; new 2026-12-10 r2)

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
  participant CTRL as Controller + adapter
  participant ING as side ingress Gateways
  participant DNS as DNS automation
  participant IAP as Inbound Auth Proxy
  A->>UI: New Endpoint github: type webhook, External only, Generate secret
  UI->>API: POST /api/v1/endpoints {spec, generateCredential {credentialName github-webhook-secret}} (Idempotency-Key)
  API->>API: authorize (admin-only kind), validate DM-INV-33/34/35/37/39, Credential type webhook-shared-secret
  API->>CS: Generate(cred managed, expectedVersion 0)
  CS->>K8S: Secret adc-secrets/adc-push-github-webhook-secret (+ PushSecret for a remote store)
  CS-->>API: value (in memory), meta
  API->>OS: Mutate: ConfigMaps credential.github-webhook-secret + endpoint.github, KnownSecrets=[value]
  OS->>GIT: push one commit (two files, 05 §8.2/§8.3)
  alt commit fails
    API->>CS: Delete(cred) compensation
    API-->>UI: 503 or 4xx, nothing committed
  else commit ok
    API->>API: audit create x2 + generateValue (valueVersion 1)
    API-->>UI: 201 Endpoint + generatedCredential (one-time value), side base URL https://api.example.com/github
  end
  Note over CTRL,IAP: after ArgoCD sync
  CTRL->>K8S: ExternalSecret adc-cred-github-webhook-secret in adc-system (CredentialSync)
  ESO->>K8S: Secret adc-cred-github-webhook-secret (value)
  CTRL->>K8S: HTTPRoute adc-ep-github-external on adc-edge (EndpointSync)
  K8S-->>ING: route attached; status.parents Accepted
  K8S-->>DNS: hostname api.example.com published (external-dns, proposed, V-26)
  CTRL->>K8S: adc-inbound-routes: endpoints[github] (no routes until a Worker subscribes)
  K8S-->>IAP: table + Secret loaded; /status reports the github hash
  CTRL->>K8S: status endpoint.github: Enabled, IngressReady, DNSReady, ProxyConfigLoaded, modes [async]
```

The admin then enters the URL(s) of the subscribing Runtime Agents and the one-time secret in the
external system (link `webhook.externalConfigUrl`). An Endpoint referencing an existing Credential
is a one-file commit without the Credential Store step.

### 5.15 User subscribes a Worker to an Endpoint (UC-21; new 2026-12-10 r2)

```mermaid
sequenceDiagram
  autonumber
  actor U as user
  participant API
  participant PE as PolicyEngine
  participant OS as Object Store
  participant CTRL as Controller + adapter
  participant K8S as Kubernetes API
  participant IAP as Inbound Auth Proxy
  U->>API: PATCH /api/v1/workers/review {spec.endpointRefs: [github, api]} If-Match
  API->>OS: Mutate(Build)
  OS->>PE: AuthorizeChange(before, after)
  alt Worker review has adminRelate
    PE-->>OS: Denied adminRelate (Worker review, endpoint +api)
    OS-->>U: 403
  else Endpoint api has adminConnect
    PE-->>OS: Denied adminConnect (Endpoint api)
    OS-->>U: 403
  else allowed
    OS->>OS: commit worker.review
    OS-->>U: 200 Committed
    Note over CTRL,IAP: after sync
    CTRL->>K8S: add rule ep-api to review-alpha-inbound and review-beta-inbound
    CTRL->>K8S: adc-inbound-routes: routes (api, review-alpha), (api, review-beta)
    K8S-->>IAP: table reload, /status hash for api
    CTRL->>K8S: status worker.review endpointUrls (api, routed) and endpoint.api subscribers
  end
```

Unsubscribing is the reverse (rule and routes removed; the URL answers 404 at the proxy);
the Endpoint's flags never block removal (FR-177).

### 5.16 Admin disables and re-enables an Endpoint (UC-20; new 2026-12-10 r2)

```mermaid
sequenceDiagram
  autonumber
  actor A as admin
  participant API
  participant CTRL as Controller + adapter
  participant K8S as Kubernetes API
  participant IAP as Inbound Auth Proxy
  participant X as Caller
  A->>API: PATCH /api/v1/endpoints/api {spec.internal false, spec.external false} If-Match
  API-->>A: 200 Committed (subscriptions and Credential unchanged)
  CTRL->>K8S: delete adc-ep-api-internal, adc-ep-api-external; remove ep-api rules; drop api from adc-inbound-routes
  K8S-->>IAP: table reload (api absent)
  X->>IAP: POST …/api/review-alpha
  IAP-->>X: 404 (same as unknown Endpoint)
  CTRL->>K8S: status endpoint.api: enabled false, Enabled=False Disabled (phase Ready), Worker endpointUrls disabled
  A->>API: PATCH /api/v1/endpoints/api {spec.internal true}
  CTRL->>K8S: recreate adc-ep-api-internal, ep-api rules, routes; proxy reload; URLs routed again
```

---

## 6. Consistency model

### 6.1 Sources of truth and read-your-writes

| Data | Source of truth | Read path | Staleness bound |
|---|---|---|---|
| Object spec, flags, associations | GitOps repo branch head (ConfigMap manifests) | API snapshot (C4, `ObjectCodec.Decode`) | ≤ fetch interval (30 s) or immediate after own write / push hook |
| Lifecycle state, conditions, Runtime Agent readiness, `routed` per (Endpoint, Runtime Agent), Endpoint ingress / DNS / proxy state | computed: git + ArgoCD Application + live object ConfigMap + **status ConfigMap** in `adc-status` | StorageBackend + StatusStore + ArgoStatusReader informers | seconds |
| Credential values | secret/ESO provider entry (managed or existing) | CredentialStore (reveal via short-lived ExternalSecret) | ESO sync of the reveal ExternalSecret (forced); console writes visible to consumers after `force-sync` / `refreshInterval` |
| Invocation state/results | **Withdrawn (2026-12-10)** — not console data; held by the runtime, reachable by callers through the proxy | — | — |
| Inbound Auth Proxy routing table | derived from git state (Endpoints, `endpointRefs`) and existing Runtime Agents by C7 (ConfigMap `adc-inbound-routes`) | proxy informer (API watch) | seconds after controller reconcile; loaded hash reported on `/status` → `ProxyConfigLoaded` |
| Endpoint Credential values at the proxy | secret/ESO entry → ExternalSecret `adc-cred-<cred>` in `adc-system` | proxy Secret informer | ESO `refreshInterval` or `force-sync` on rotation |
| Endpoint ingress / DNS | generated HTTPRoutes `adc-ep-<e>-<side>`; DNS records by the DNS automation (proposed) | route `status.parents`, DNS check | seconds (route); DNS propagation (minutes, V-26) |
| Endpoint URLs | Helm values (`inbound.<side>.baseUrl`) + console names (C18, pure) | API / status | restart for Helm changes |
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
   (`SomeRuntimeAgentsNotReady`, `SettingsPartiallyApplied`, Endpoint `ProxyConfigStale` /
   `ProxyNotReady`) → `Degraded`; `Ready=False` otherwise → `Error` (e.g. Endpoint
   `IngressReady=False` or `DNSReady=False`); Worker with `NoModels` → `Synced` (never `Ready`);
   a disabled Endpoint stays `Ready` (`Enabled=False` is informational, DM-Q-19).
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
  adminRelate, Runtime Agent id collisions, one Endpoint per Credential, Endpoint Credential type,
  deletion-while-contained incl. Endpoints with subscribers) are re-validated by re-running `Build` (validation + PolicyEngine) on every tree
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
| Runtime object edited/deleted (Agent, ModelConfig, HTTPRoute incl. `adc-ep-<e>-<side>` and `<a>-inbound`, routing table, …) | controller watches on owned objects (`SetupWatches`) | re-apply via server-side apply (force) on next reconcile; periodic resync 10 min |
| Default AgentTemplate or Harness `adc-kagent` (image) changed by Helm upgrade | watch on the Helm-rendered objects (`06` §3.6.1) | regenerate dependent AgentTemplates (new kagent revision); an image change updates only the Harness — no Agent recreation |
| Runtime object orphaned (no console source) | periodic sweep by label `managed-by=adc-runtime-adapter` + owner (`console.adc.dev/owner-kind`/`owner-name`) not found (`06` §1.4) | delete after 10 min grace |
| Status ConfigMap orphaned | sweep by `object-uid` (`05` §2.4) | delete |
| Push Secret orphaned / reveal objects left behind | sweep (push Secret without Credential older than 10 min; reveal ExternalSecret/Secret older than 5 min) | delete |
| Git snapshot behind remote | snapshot age metric; push hook | fetch |
| Proxy runs an old routing table | proxy-reported table / per-Endpoint hash ≠ latest generated | Endpoint `ProxyConfigLoaded=False, ProxyConfigStale` (`Degraded`); proxy reload on informer event; alert `ADCInboundRoutesStale` |
| DNS record missing or wrong for a side hostname | DNS check per side (proposed, V-26) | Endpoint `DNSReady=False`; DNS automation re-syncs from the route hostnames (no console write) |
| Runtime reality vs status (e.g. Agent crash) | kagent `Agent.status` conditions | status only; no console action |

### 6.4 Degraded-mode matrix

| Dependency down | Reads (UI/API) | Mutations | Calls to Endpoints (proxy path) | Runtime Agents |
|---|---|---|---|---|
| Git server | served from last snapshot, header `X-ADC-Snapshot-Age`, banner | 503 `gitUnavailable` (no queueing) | unaffected | unaffected |
| ArgoCD | normal; objects stay `Committed`, E28 shows "ArgoCD not reconciling since …" | succeed (git), not applied — **no direct-apply fallback** (would break the single source of truth) | unaffected | unaffected |
| Kubernetes API (target) | specs OK, state `Unknown` | commit succeeds; Credential value ops 503 | proxy keeps its loaded table; runtime-dependent | runtime-dependent |
| secret/ESO provider | normal | Credential value ops and reveals 503; Credential create with value 503 (managed: nothing committed) | unaffected (cached Secrets) until refresh fails | unaffected until refresh |
| IdP | existing sessions continue to expiry; new logins fail | as reads | unaffected | unaffected |
| kagent | normal, Runtime Agents `Unknown/Error` | succeed, runtime apply retried | 503 from proxy (`Retry-After`) | — |
| adc-controller | normal; objects stay `Synced` (not `Ready`); routing table, ingress routes and inbound rules frozen (new subscriptions / Endpoints not routed yet) | succeed; with the optional webhook enabled, ArgoCD sync fails & retries | unaffected (last table) | unaffected |
| Status namespace `adc-status` / status writes (namespace missing, RBAC denied, `PutStatus` failing; new 2026-12-10, `07` I-35) | normal; objects whose status is absent or stale show `Syncing` (§6.1 step 5), `Unknown` if the status informer is unsynced (step 7), eventually `Error/SyncTimeout` (step 8) | succeed; **runtime apply continues** — status writes are not a precondition for C7; metric `adc_status_writes_total{outcome="error"}`, controller warning event, alert | unaffected | unaffected; once writes succeed again all statuses are rewritten within one resync |
| adc-console | — | — | unaffected (NFR-031) | unaffected |
| Inbound Auth Proxy (C17) | normal; Endpoints `ProxyConfigLoaded=False, ProxyNotReady` (`Degraded`) | succeed | **all calls to all Endpoints fail** (503 at the ingress) — R-14 | unaffected (running tasks continue) |
| Side ingress Gateway / tunnel / API Gateway (one side) | normal; Endpoints `IngressReady=False` for that side (if the route is rejected) | succeed | calls on that side fail; the other side unaffected | unaffected |
| DNS automation | normal; `DNSReady=False, DNSPending/DNSError` for new hostnames | succeed | existing records keep working; a new side hostname is not resolvable | unaffected |
| Endpoint Credential Secret (ESO / provider) | normal; Credential `SecretResolved=False`, Endpoint `ReferencesResolved=False` | succeed | proxy keeps the cached value; an Endpoint whose Secret was never loaded answers 503 | unaffected |
| agentgateway ingress `adc-ingress` | normal | succeed | 503 from proxy | unaffected |
| agentgateway egress (`adc-egress`) | normal | succeed | calls reach agents; inference works (direct via ModelConfig), Connection / GitRepository egress fails | degraded (no Connection egress) |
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
  kagent; the Inbound Auth Proxy (C17) produces the identity JWT (`sub: endpoint:<e>`) for
  kagent `trusted-proxy` mode (`06` §6.4). *(The former console-minted JWT of §3.10 is withdrawn.)*

### 7.2 Authorization enforcement points

| Point | What is enforced | Why here |
|---|---|---|
| API mutation pipeline (C2 → PolicyEngine) | Every row of the `02` §5 matrix: adminOnlyKind (incl. Endpoint), adminEdit (incl. Endpoint side flags), **container's adminRelate** (incl. a Worker's Endpoint subscriptions and an Endpoint's Credential), contained object's adminConnect on add (incl. subscribing to an Endpoint), flagsAdminOnly, credentialValue (FR-010…FR-023, FR-177, FR-184) | Only place where the human principal is known (FR-005). |
| API read path | Credential values excluded from all responses except E16 and the one-time value of E14/E15/E39 | FR-013, FR-016 |
| Commit transaction | Re-evaluation against latest tree (TOCTOU) | UC-7 7a |
| Admission (C8) | VAP on ConfigMaps in `adc-objects`: only ArgoCD SA (and break-glass group) may write; controller may change finalizers only; envelope; kind immutability; optional webhook: JSON Schema + collision check | Protects against out-of-band writers; cannot know the human author. |
| Kubernetes RBAC | Least-privilege SAs (§7.5); users have no direct RBAC on `adc-objects`, `adc-status`, Secrets, kagent kinds. ConfigMap storage gives no per-kind RBAC (ADR-001 consequence) — acceptable because only ArgoCD writes | Prevents bypassing the console. |
| Side ingress (Helm `inbound.<side>.ingress`) | Only paths `<basePath>/<e>` of **enabled** Endpoints on that side are routed to the proxy (generated `adc-ep-<e>-<side>`); an internal-only Endpoint has no route on the external Gateway | FR-174, FR-176; defence in depth (the proxy re-checks the side, step 2) |
| Inbound Auth Proxy (C17) | Per Endpoint: enabled on this side; authentication by type (`open` none, `webhook` HMAC, `bearer-token` token; constant time); subscription of the named Runtime Agent's Worker; modes served by the type; size limit; strips client identity headers; forwards one identity JWT `endpoint:<e>` | `00` §13.6, §14.1, §15.1, §17; agentgateway has no HMAC verification (ADR-004, `06` GAP-06). |
| agentgateway `adc-ingress` | Only (Endpoint, Runtime Agent) pairs with an `ep-<e>` rule are routed; per-agent concurrency limits | ADR-004, `06` §6.3 (defence in depth behind the proxy's 404) |
| agentgateway egress | Deny-by-default routes; per-agent gateway token checked against the Connection's key Secret `adc-gwkeys-<c>`; credential injection | FR-091…FR-094, NFR-003 |
| kagent EgressPolicy | Runtime Agent can reach only the egress gateway origin (+ the model origin kagent derives itself, 06 GAP-17) | ADR-003 |
| NetworkPolicies | kagent A2A port 8083 reachable only from `adc-ingress`; `adc-ingress` reachable only from `adc-inbound-proxy`; proxy `external` port only from the external ingress Gateway; proxy `internal` port only from the internal ingress Gateway (or, without an internal ingress, from caller namespaces allowed by Helm `inbound.proxy.internalCallerNamespaceSelector`); proxy `ops` port only from `adc-controller` and the metrics scraper; egress namespace reachable only from the runtime namespace | Compensates unverified-signature trusted-proxy JWTs (06 GAP-18, `06` I-06-13); proxy bypass (T-17) |

### 7.3 Secrets handling

* Values live only in secret/ESO: provider entries (managed or existing), push Secrets in
  `adc-secrets` (+ PushSecret), short-lived reveal Secrets in `adc-secrets` (deleted after read),
  ESO-materialised copies in `adc-runtime` (inference keys of Models, gateway tokens),
  `adc-egress` (Connection / GitRepository binding credentials, gateway keys `adc-gwkeys-<c>`) and
  `adc-system` (Endpoint Credentials — webhook shared secrets and bearer tokens — read only by C17)
  (ADR-005, `06` §1.1, §3.1). Git holds the Credential ConfigMap (reference only) — enforced by
  the logical schema (no value field), the API, and the commit secret scan (FR-132, DM-INV-25).
* In-process: values are `[]byte`, zeroed after use where practical; never logged (slog
  `LogValuer` redaction for types `SecretValue`), never attached to spans, never in error
  messages; HTTP access logs exclude request bodies for `/credentials/*/value*` and E39/E42 with
  `generateCredential`; the proxy never logs request bodies, `Authorization` or signature headers.
* Console's own secrets (all via ExternalSecret or pre-created Secret, never in values):
  target-cluster credential, GitOps git token, GitOps push-hook HMAC secret, cloud credential,
  OIDC client secret, session keyset, optional webhook TLS. Proxy secret: identity-JWT signing key
  (`inbound.proxy.identityJwt.signingKey`). *(Withdrawn 2026-12-10: invocation/push signing key.
  Withdrawn r3: provider inference keys in `adc-egress` and per-Model gateway keys.)*
* Browser: revealed values only in memory, masked by default, auto-hide after 30 s, copy-to-
  clipboard button; no localStorage/sessionStorage (NFR-001).

### 7.4 Gateway token lifecycle (ADR-003, `06` §2.4)

| Phase | Action |
|---|---|
| Create | On first reconcile of a Runtime Agent that has Connections/GitRepositories: 32 random bytes written via the CredentialStore library (`WriteSystemValue`) to `<secrets.remoteKeyPrefix>gateway-tokens/<agent>` (property `token`); ExternalSecret `<agent>-gw-token` (`adc-runtime`) materialises it; EgressPolicy `<agent>-egress` injects header `X-ADC-Gateway-Token` from it; key `<agent>` is added to ExternalSecret `adc-gwkeys-<c>` (`adc-egress`) for every attached Connection/GitRepository. Hashed `sha256:` keys if supported (06 GAP-07/V-5). |
| Per-Model gateway key | **Withdrawn (2026-12-10 r3: per-Model LLM route withdrawn, `06` §3.2).** |
| Attach/detach Connection | Add/remove key `<agent>` in `adc-gwkeys-<c>` only (token unchanged); effective after ESO refresh and gateway config push. |
| Rotate | Every `runtime.kagent.gatewayToken.rotationPeriod` (default 30 d) or on demand: write the new token, then bump `force-sync` on `<agent>-gw-token` and every `adc-gwkeys-<c>` containing `<agent>`. A short window where gateway and agent disagree is possible (401, retried by the agent); grace option `gracePeriod` (default 10 min) keeps the previous token as key `<agent>.prev`. |
| Delete | Runtime Agent removed → delete ExternalSecret `<agent>-gw-token`, EgressPolicy `<agent>-egress`, its keys in `adc-gwkeys-*`, then the secret/ESO entry (finalizer `console.adc.dev/runtime-cleanup`, `06` §1.4). |
| Compromise response | Admin action "Revoke gateway tokens" for a Worker = immediate rotate with `gracePeriod: 0` (D-Q-14 API surface). |

Endpoint Credentials (shared secrets, bearer tokens) are ordinary Credentials (C5, E13–E17); their
rotation is §5.9.

### 7.5 Service accounts and RBAC (least privilege, NFR-006)

*Rewritten (2026-12-10) for ConfigMap storage and the Inbound Auth Proxy; revised r2–r5 for
Endpoints.* Restrictions marked "enforced by VAP" below are the guard policies specified in `05`
§2.5 ("Additional guard policies": `adc-console-secrets`, `adc-controller-secrets`,
`adc-controller-system`, `adc-console-argo-refresh`, `adc-status-writer`; `07` I-44).

| SA | Namespace | Permissions |
|---|---|---|
| `adc-console` | `adc-system` | get/list/watch `configmaps` in `adc-objects` and `adc-status` (read-only; no write — spec reaches the cluster only via git/ArgoCD); get/create/update/delete `secrets`, `pushsecrets`, `externalsecrets` in `adc-secrets` (push and reveal objects; VAP restricts to names `adc-push-*`/`adc-reveal-*`); get/list/watch kagent `AgentTemplate`/`Harness` in `adc-runtime` (E38, read-only); get/list/watch + patch (annotation only, enforced by VAP) ArgoCD `applications/adc-objects`; no other access to runtime namespaces; no access to the proxy or ingress objects. |
| `adc-controller` | `adc-system` | get/list/watch `configmaps` in `adc-objects` + update (finalizers only, enforced by VAP rule 2, `05` §2.5); full on `configmaps` in `adc-status`; full on kagent kinds, ConfigMaps, ExternalSecrets in `adc-runtime`; full on Gateway API + agentgateway kinds, ExternalSecrets in `adc-egress`; in `adc-system` (and in the namespaces of the side ingress Gateways if different): HTTPRoutes (`<a>-inbound`, `adc-ep-<e>-<side>`) and AgentgatewayPolicies labelled `managed-by=adc-runtime-adapter`, ConfigMap `adc-inbound-routes`, ExternalSecrets `adc-cred-*` (label enforced by VAP); get on Gateways named in `inbound.<side>.ingress.gateway` (status only); get/create/update/delete `secrets` and `pushsecrets` in `adc-secrets` for gateway tokens (label `console.adc.dev/type=gateway-token`, enforced by VAP); `validatingwebhookconfigurations` only if the optional webhook is enabled (cert injection); leases. No DNS-provider credentials (DNS records are written by the platform's DNS automation from route hostnames). |
| `adc-inbound-proxy` | `adc-system` | get/list/watch `configmaps` with `resourceNames: [adc-inbound-routes]`; get/list/watch `secrets` in `adc-system` (informer restricted to the `adc-cred-*` names listed in the table; RBAC cannot filter by name prefix for list/watch, so a dedicated namespace for Endpoint Credential Secrets is a hardening option, D-Q-19). Nothing else. |
| ArgoCD app controller | `argocd` | write `configmaps` in `adc-objects` only (AppProject `adc` restricts destination namespace to `adc-objects` and kinds to `ConfigMap`). |
| *(withdrawn)* `adc-webhook-receiver` | — | Withdrawn (2026-12-10) with C11. |

### 7.6 Threat model (STRIDE-lite)

| ID | Threat (category) | Asset / entry point | Mitigations | Residual |
|---|---|---|---|---|
| T-01 | User forges a crafted API request to attach an adminConnect Model or Endpoint, or change a Worker's lists under adminRelate (E, T) | API | Server-side PolicyEngine on full before/after diff (contains rules); re-check in commit transaction; 403 + audit + metric | Low |
| T-02 | Session theft / CSRF (S) | Browser session | `__Host-` cookie, HttpOnly, Secure, SameSite=Lax, CSRF header, short TTL, CSP `default-src 'self'` | Low |
| T-03 | Secret value leaks to git (I) | GitOps repo | No value fields in the logical schema; API refuses commits with value-looking data keys (single `spec.yaml`); commit secret scan of known values (incl. Credentials generated with an Endpoint); PushSecret direction reviewed | Low |
| T-04 | Secret value leaks via logs/traces (I) | Telemetry | Redaction hooks; no body, `Authorization` or signature logging in the proxy or on sensitive routes; collector `attributes/delete` + `transform` scrubbing processors; content capture truncated/off (FR-155) | Medium (agent-produced content may contain secrets the agent fetched) |
| T-05 | Runtime Agent exfiltrates data to arbitrary hosts (I) | Egress | kagent EgressPolicy allows only gateway origins; gateway deny-by-default routes per path/method | Medium (06 GAP-17 model origin; allowed APIs themselves can be abused) |
| T-06 | Agent A uses Connection of Worker B (E) | agentgateway | Per-agent gateway token + per-Connection key Secret; token injected outside the agent; header stripped upstream | Medium until 06 GAP-07/V-4 verified; later Istio ambient `source.identity` |
| T-07 | Out-of-band git commit bypasses console authorization (E, R) | GitOps repo | Branch protection (only console bot may push, D-Q-04); VAP envelope/writer checks; controller `Valid=False`; optional schema webhook; commit audit via git history; ArgoCD AppProject restrictions | Medium (git admins are de facto admins; ConfigMaps have no server-side schema, 06 GAP-32) |
| T-08 | Forged call to a `webhook` or `bearer-token` Endpoint (S) | Proxy P1/P2 | HMAC-SHA256 / bearer token per Endpoint, constant time (both `value` and `previous`), optional replay window, delivery-id dedupe, per-(Endpoint, source) failure buckets, size limit; one Credential per Endpoint (FR-173) limits blast radius; 404-vs-401 disclosure of Endpoint names accepted (`00` §13.10) | Low |
| T-09 | Prompt injection via webhook payload or call input (T, E) | Runtime Agent | Payload passed as data, labelled untrusted in the converted message (preamble); least-privilege egress limits blast radius | High inherent (LLM) — documented |
| T-10 | Forged identity to kagent A2A (S) | kagent :8083 | NetworkPolicy: 8083 only from `adc-ingress`, `adc-ingress` only from the proxy; proxy strips client identity headers and sets its own JWT `endpoint:<e>` (06 GAP-18, V-9) | Medium |
| T-11 | Forged push callback | — | **Withdrawn (2026-12-10)** — the console receives no push callbacks. | — |
| T-12 | Elevation via the console's own credentials (E) | cluster/git/cloud creds | Separate SAs with least privilege; creds only via secret/ESO; no user-supplied kubeconfig paths; the controller holds no DNS-provider credentials | Low |
| T-13 | DoS: call / delivery flood, large bodies, large prompts (D) | Proxy, kagent, API | Ingress / API Gateway rate limits, proxy failure buckets and optional `open`-Endpoint request limit, agentgateway per-route concurrency limits, size limits (proxy body limit, 256 KiB prompt), API mutation rate limits | Medium (higher for `open` Endpoints, T-22) |
| T-14 | Repudiation of changes/reveals (R) | Audit | Audit events for all FR-160 actions, git trailer `Console-Actor`, trace ids, Loki retention ≥ 90 d (Q-18); calls to Endpoints attributed by proxy logs with identity `endpoint:<e>` (AC-AUDIT-09) | Low (per Endpoint, not per caller on `open` Endpoints) |
| T-15 | Admin role spoofing via IdP claim manipulation (S, E) | OIDC | Signature/iss/aud/nonce validation; groups claim name configured; admin group membership managed in IdP | Low |
| T-16 | Public reachability of EC2 kind cluster bypassing API Gateway (S) | MVP ingress | Security group allows 443 only; origin-verify header injected by API Gateway and required by the external ingress Gateway (D-Q-15) | Medium |
| T-17 | Proxy bypass: in-cluster workload calls `adc-ingress` or kagent directly with a self-made identity JWT (S, E) | `adc-ingress`, kagent :8083 | NetworkPolicies (§7.2); later `jwtAuthentication` on `adc-ingress` validating the proxy-signed JWT | Medium (NetworkPolicy enforcement depends on the CNI; kind default CNI does not enforce — ASM-14) |
| T-18 | Unauthenticated internal callers via the internal base URL (S) | Proxy internal listener | *Revised r2:* internal callers are authenticated by the Endpoint type exactly like external ones (`bearer-token`, `webhook`); only `open` Endpoints accept anyone who can reach the internal side (by design); the former asserted caller header is withdrawn | Low (`open` Endpoints: T-22) |
| T-19 | Plaintext reveal copy readable in `adc-secrets` (I) | Reveal Secret | Created on demand, deleted after read, sweep after 5 min; `adc-secrets` access limited to `adc-console`/`adc-controller` SAs | Medium (`06` GAP-29, DM-Q-16) |
| T-20 | Console overwrites a platform-managed existing provider entry (T) | secret/ESO | Admin-only by default (adminEdit); create-time overwrite requires `overwriteExisting: true`; PushSecret limited to named properties, never delete (`06` V-23); audited | Medium (D-Q-24) |
| T-21 | Malicious or broken default AgentTemplate (MCP tools/Skills) or harness image affects every Runtime Agent (T, E) | Helm values / platform | Template and harness image only via Helm (platform admins); image digest-pinned and built in CI (`06` V-28); not editable in the console (`00` §13.2); tool egress still deny-by-default except kagent-derived MCP URLs (`06` GAP-28) | Medium |
| T-22 | Abuse of an `open` Endpoint (new r2): anyone who reaches the side calls the Runtime Agent, consumes inference budget and can use its Connections within their limits (S, D, E) | Proxy P2 on `open` | Admin-only Endpoint creation (proposed); UI warning for `open` + `External` (Q-36 f); optional per-source request limit; per-agent concurrency limit; egress least privilege; telemetry per Endpoint | Medium–High when external (product decision, D-Q-37) |
| T-23 | Cross-caller task/session visibility within one Endpoint (new r3, I) | kagent tasks via `GetTask`/`ListTasks` | All callers of an Endpoint share the principal `endpoint:<e>`; one Credential per Endpoint makes it ≈ one caller for `bearer-token`; webhook Endpoints refuse task operations (400); `open` Endpoints: everyone shares it | Medium until `06` V-29 (GAP-36, I-06-21, D-Q-33) |
| T-24 | Subscription probing (new r3, I) | Proxy | Authentication (step 4a) runs before the subscription check (4b) and unknown / disabled / non-subscribed answers are identical 404s with comparable timing (dummy HMAC for unknown Endpoints) | Low (on `open` Endpoints subscriptions are discoverable by design — anyone may call) |
| T-25 | Path / query smuggling through verbatim pass-through (new r3, T) | Proxy → agentgateway → kagent | Routing and auth use only the first two segments; the remainder is never decoded by the proxy; no normalisation on `adc-ingress` (`06` §6.1) so `..` cannot be re-interpreted into another agent's prefix (rewrite replaces only the matched `/<e>/<a>` prefix); kagent serves only its fixed routes (GAP-34) | Low (verify with V-24) |
| T-26 | Internal-only Endpoint exposed externally by ingress / DNS misconfiguration (new r2, I, E) | Side ingress, DNS | Routes generated only for enabled sides; the proxy re-checks that the Endpoint is enabled on the listener's side (step 2) and the external listener port is reachable only from the external ingress | Low |

---

## 8. Observability design

*Revised (2026-12-10, ADR-009):* the console is no longer on the agent-call path; agent-call
traces start at the Inbound Auth Proxy. Console API requests have their own traces (FR-151).
Invocation telemetry of the console (spans `adc.invoke`, metrics `adc_invocations_*`,
`adc_a2a_*`, push-callback spans) is **withdrawn**. *Revised r2–r5:* proxy telemetry is
labelled per Endpoint and side; the LLM route telemetry is withdrawn (inference goes direct,
`06` §3.2).

### 8.1 Trace propagation path

```mermaid
flowchart LR
  B["Browser (optional OTel web)"] -->|traceparent| EDGE1["agentgateway edge span"]
  EDGE1 --> API["adc-console: HTTP server span → adc.api.mutation"]
  API -. "commit change-id / trace id in commit trailer" .-> CTRL["adc-controller: adc.reconcile"]
  EXT["External caller (webhook sender / A2A client)"] --> INGX["external side ingress (route adc-ep-<e>-external)"] --> IAP["adc-inbound-proxy: adc.inbound <endpoint>"]
  INT["Internal caller"] -->|traceparent optional| INGI["internal side ingress (route adc-ep-<e>-internal)"] --> IAP
  IAP -->|traceparent + baggage| AGWI["agentgateway ingress adc-ingress span (route <a>-inbound / ep-<e>)"]
  AGWI --> KAG["kagent: invoke_agent → chat / execute_tool spans"]
  KAG -->|traceparent (06 GAP-23 via Substrate egress)| AGWE["agentgateway egress: Connection route span"]
  AGWE -->|traceparent| ORIG["External origin"]
  KAG -->|"direct (kagent ModelConfig)"| LLM["Inference endpoint"]
```

* W3C `tracecontext` + `baggage` everywhere (`OTEL_PROPAGATORS=tracecontext,baggage`; kagent
  supports baggage via env, research §7). Baggage keys set by the proxy: `adc.endpoint`,
  `adc.worker`, `adc.model`, `adc.runtime_agent` (non-sensitive only).
* Console mutation traces are linked to the controller's reconcile spans through the
  `Console-Trace-Id` commit trailer / `change-id` annotation (span link created by C6 when it
  observes the change-id), not by propagation (ArgoCD sits in between).
* agentgateway edge/ingress/egress tracing: `AgentgatewayPolicy.spec.frontend.tracing` targeting
  the Gateways, OTLP gRPC to the collector (research §7); `clientSampling` honours incoming parent.
  The side ingress Gateways are platform-owned; their spans appear if the platform enables tracing.
* Inference calls are no longer visible at a gateway; model telemetry comes from kagent GenAI
  spans/metrics only (`06` GAP-21).

### 8.2 Required span attributes

| Attribute | Set by | Value | Notes |
|---|---|---|---|
| `adc.worker` | proxy, controller | Worker name | |
| `adc.model` | proxy, controller | Model name | |
| `adc.runtime_agent` | proxy, controller | `<worker>-<model>` | kagent spans carry the agent name (assumed `gen_ai.agent.name`, 06 GAP-24) |
| `adc.connection` | agentgateway route name `<c>-<o>` (egress) | Connection name | derived from the route name in collector `transform` (06 GAP-25). *Revised r2: no longer set by the proxy.* |
| `adc.endpoint` | proxy | Endpoint name | new r2 |
| `adc.endpoint.type` | proxy | `open` / `webhook` / `bearer-token` | new r2 |
| `adc.inbound.side` | proxy | `internal` / `external` | replaces `adc.inbound.listener` (withdrawn r2) |
| `adc.inbound.mode` | proxy | `async` / `sync` / `sync-streaming` / `other` (card, task operations) | new r3; replaces `adc.inbound.kind` (withdrawn r2: webhook vs agent call is now the Endpoint type) |
| `adc.invocation_id`, `adc.invocation.mode` | — | **Withdrawn (2026-12-10)** | runtime task ids (`a2a.task.id`) are used instead |
| `enduser.pseudo_id` | console API (console users) | `HMAC-SHA256(telemetry pepper, subject)` truncated to 16 hex chars | never the raw subject in spans/metrics (audit logs carry the raw IdP subject). *Revised r2: not set by the proxy; the inbound principal is `endpoint:<e>`.* |
| `a2a.task.id`, `gen_ai.conversation.id` | proxy (from responses when visible), kagent | task id, context id | kagent emits these (research §7) |
| `adc.kind`, `adc.name`, `adc.commit.sha`, `adc.change_id` | API mutations, controller | object ref, commit, change-id | |
| `adc.authz.allowed`, `adc.authz.reasons` | PolicyEngine span | bool, list | |
| `http.*`, `url.path`, `server.address` | all HTTP spans | semconv | `url.query` dropped |

Proxy span name: `adc.inbound` (one server span per request; child span `adc.inbound.forward`
for the upstream call; for webhook Endpoints a child `adc.inbound.webhook.accept`).

### 8.3 Metrics (MVP list, FR-153)

| Metric | Type | Labels | Source |
|---|---|---|---|
| `adc_invocations_total`, `adc_invocation_duration_seconds`, `adc_invocation_ttfb_seconds`, `adc_invocations_inflight`, `adc_a2a_requests_total` / `_duration_seconds` | — | — | **Withdrawn (2026-12-10)** (C9/C10) |
| `adc_inbound_requests_total` | counter | side, endpoint, endpoint_type, mode, runtime_agent, outcome (`2xx`/`400`/`401`/`404`/`405`/`413`/`5xx`) | C17 — calls by Endpoint/Worker/Runtime Agent/outcome (FR-153). *Revised r2: labels `listener`, `kind` withdrawn.* `runtime_agent` is empty for 404s on unknown pairs. |
| `adc_inbound_request_duration_seconds` | histogram | side, endpoint, mode | C17 (NFR-044 for webhook acceptance) |
| `adc_inbound_stream_ttfb_seconds` | histogram | endpoint, runtime_agent | C17 (streaming first byte) |
| `adc_inbound_auth_failures_total` | counter | endpoint, endpoint_type, reason (`missing_credentials`/`bad_token`/`bad_signature`/`secret_unavailable`, as `AuthResult.Reason`, §4.2.14) | C17 (new r2; unknown Endpoints are counted with `endpoint=""`) |
| `adc_inbound_webhook_duplicates_total` | counter | endpoint | C17 (new r2) |
| `adc_inbound_config_info` | gauge (=1) | hash | C17 (new r2; loaded routing-table hash, compared with the controller's `proxyConfigHash`) |
| `adc_endpoint_subscriptions` | gauge | endpoint | C6 (new r2; number of subscribed enabled Runtime Agents) |
| `adc_inbound_config_generated_info` | gauge (=1) | hash | C7 InboundSync (new r2; hash of the routing table last written to `adc-inbound-routes`) |
| `adc_inbound_routes_generation` | — | — | **Withdrawn (2026-12-10 r2: replaced by `adc_inbound_config_info{hash}`)** |
| `gen_ai.client.token.usage` (kagent) | counter | model, runtime_agent, direction(in/out) | kagent GenAI metrics if emitted (06 GAP-21). *Revised r3: no LLM route metrics — inference goes direct.* |
| `agentgateway_*` request metrics | counter/histogram | route (→ connection), status | agentgateway `:15020/metrics` (research §7); `adc_egress_requests_total{connection,outcome}` via collector relabel (allowed = 2xx–4xx not 401/403/404-route; denied = 401/403/route-not-found) |
| `adc_webhook_requests_total` | — | — | **Withdrawn (2026-12-10 r2: webhooks are Endpoints; use `adc_inbound_requests_total{endpoint_type="webhook"}`)** |
| `adc_authz_denials_total` | counter | kind, action, reason | C2 |
| `adc_gitops_commit_duration_seconds` | histogram | — | C4 (NFR-041) |
| `adc_gitops_commit_to_synced_seconds` | histogram | kind | C4 (NFR-042) |
| `adc_gitops_snapshot_age_seconds` | gauge | — | C4 |
| `adc_objects` | gauge | kind, state | C6 (kind includes Endpoint) |
| `adc_runtime_agents` | gauge | state | C6 |
| `adc_reconcile_total` / `_duration_seconds` | counter / histogram | kind, result | C6 |
| `adc_status_writes_total` | counter | kind, outcome | C6 |
| `adc_credential_ops_total` | counter | op, source_type, outcome | C5 |
| `adc_credential_reveals_total` | counter | role | C2 |
| `adc_http_requests_total` / `_duration_seconds` | counter / histogram | route, method, code | C2 |
| `adc_audit_write_failures_total` | counter | — | C14 |

Cardinality rule: labels never contain IdP subjects, caller identities, source addresses, paths
beyond the Endpoint name, task ids or free text. Endpoint/Worker/runtime_agent labels are bounded
by the number of objects (≤ 500, NFR-040); unknown Endpoint names from the request path are never
used as label values (`endpoint=""`).

### 8.4 Log schema

#### 8.4.1 Operational logs (all console components and the proxy; JSON, one line)

```json
{"ts":"2026-12-09T21:40:00.123Z","level":"info","service":"adc-console","component":"api",
 "msg":"mutation committed","trace_id":"4bf9…","span_id":"00f0…",
 "route":"/api/v1/workers/{name}","method":"PUT","status":200,"duration_ms":412,
 "subject_hash":"9f2c1a7d3b6e4f01","role":"user","kind":"Worker","name":"review",
 "commit_sha":"a1b2c3d","change_id":"0193aa2c-…"}
```

Required fields: `ts`, `level`, `service`, `component`, `msg`, `trace_id`, `span_id`; contextual:
`worker`, `model`, `runtime_agent`, `connection`, `endpoint`, `subject_hash`, `kind`, `name`,
`commit_sha`, `change_id`, `problem_code`; proxy: `side`, `endpoint`, `endpoint_type`, `mode`,
`identity` (`endpoint:<e>`), `delivery_id`, `a2a_task_id`, `status`, `outcome` (FR-152; the
former `invocation_id`, `listener`, `caller_hash` and webhook-identifier fields are withdrawn). The
proxy logs the method and the path only up to `/<endpoint>/<agent>`; never bodies, query strings,
`Authorization` or signature headers. Loki labels (low cardinality only): `service`, `namespace`,
`level`, `stream` (`app` | `audit` | `access`).

#### 8.4.2 Audit events

```json
{"ts":"…","level":"info","log.type":"audit","event_id":"01JF…","service":"adc-console",
 "actor":"<idp-subject>","actor_role":"admin","action":"revealValue","kind":"Credential",
 "name":"github-webhook-secret","outcome":"success","reasons":[],"trace_id":"…",
 "commit_sha":null,"details":{"valueVersion":"4","source":"managed"}}
```

Collector routes `log.type=audit` to Loki stream `{stream="audit"}` (Q-18); retention ≥ 90 d.
Calls to Endpoints are **not** console audit events (FR-160); the proxy's access logs
(`stream=access`) record them with identity `endpoint:<e>` (AC-AUDIT-09).

### 8.5 Dashboards and alerts (MVP)

Dashboards (Grafana JSON shipped in the chart under `observability.dashboards.enabled`):

1. **Console overview:** request rate/error/latency per route, mutations by kind/outcome,
   authz denials by reason, sessions, GitOps commit latency and commit→synced latency, snapshot age,
   objects by state.
2. **Workers & agent calls** (*renamed from "Workers & invocations"*): calls by
   Worker/Runtime Agent/Endpoint/outcome and latency from the proxy, TTFB for streams, token usage
   by Model (kagent GenAI metrics, if emitted), Runtime Agents by state; links to traces filtered
   by Runtime Agent (UC-15).
3. **Endpoints, inbound & egress** (*revised r2*): per Endpoint and side: requests by mode and
   outcome, auth failures by reason, webhook duplicates, subscriber count, routing-table hash
   (proxy vs controller); egress requests by Connection and outcome (allowed/denied), upstream
   status codes.
4. **Controller:** reconcile rate/errors/duration, status writes, adapter apply errors by
   sub-reconciler, ExternalSecret/PushSecret sync failures, Endpoint conditions (IngressReady,
   DNSReady, ProxyConfigLoaded).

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
| `ADCInboundRoutesStale` | *Revised r2:* proxy `adc_inbound_config_info{hash}` differs from the hash in ConfigMap `adc-inbound-routes` (exported by the controller as `adc_inbound_config_generated_info{hash}`) for 5 m | warning |
| `ADCWebhookAuthFailures` | **Withdrawn (2026-12-10 r2: replaced by `ADCInboundAuthFailures`)** | — |
| `ADCInboundAuthFailures` | `sum by (endpoint) (rate(adc_inbound_auth_failures_total[5m])) > 0.2` | warning (possible attack / rotation drift) |
| `ADCEndpointIngressNotReady` | `adc_objects{kind="Endpoint",state!="Ready"} > 0` for 15 m (IngressReady / DNSReady / ProxyConfigLoaded false) | warning |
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
      - {pattern: '(?i).*(authorization|cookie|signature|api[-_]?key|secret|token|password).*', action: delete}
  transform/connection:          # derive adc.connection from egress route names <c>-<o> (06 §3.3); the
    trace_statements:            # Connection name is the label console.adc.dev/connection on the route, so
      - context: span            # prefer the k8s label if agentgateway exports it (06 GAP-25)
        statements: ['set(attributes["adc.connection"], attributes["route.label.console.adc.dev/connection"]) where attributes["route.label.console.adc.dev/connection"] != nil']
  routing/audit: {}              # (OTel routing connector below)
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
`storage.backend`, `storage.configmap.validatingWebhook.enabled`, `runtime.kagent.a2aHost` /
`a2aPort`). *Revised r2–r5:* adopts the `06` §6.1 / §9 keys (`06` I-06-20): `inbound.internal` /
`inbound.external` (`baseUrl`, `ingress`, `dns` per side), `inbound.proxy.*`,
`runtime.kagent.harness.{name, image}`, `runtime.kagent.defaultTemplate.{name, spec}`; 04 adds
`inbound.<side>.ingress.create`, the remaining `inbound.proxy.*` settings and
`inbound.proxy.identityJwt`. Withdrawn keys are listed at the end of this section.

```yaml
# ---- Global -------------------------------------------------------------------
global:
  environment: dev                 # dev | mvp — selects ingress profile defaults
  imageRegistry: ghcr.io/<org>
  imagePullSecrets: []

namespaces:                        # authoritative list: 06 §1.1
  create: true
  system: adc-system               # console, controller, Inbound Auth Proxy, adc-ingress, inbound routes, adc-ep-* routes, Endpoint Credential Secrets
  objects: adc-objects             # console-object ConfigMaps (ArgoCD destination, 05 §2.0)
  status: adc-status               # status ConfigMaps written by adc-controller; NOT managed by ArgoCD (05 §2.4)
  secrets: adc-secrets             # push/reveal Secrets, PushSecrets, gateway tokens
  runtime: adc-runtime             # kagent objects (Agents, AgentTemplate, ModelConfigs, EgressPolicies, Harness, prompt CMs, Model inference keys)
  egress: adc-egress               # agentgateway egress objects (Connection / GitRepository routes, binding credentials, gateway keys)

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
    harness:                       # the single kagent Harness rendered into namespaces.runtime (00 §14.5, §15.5; 06 §3.6, §5.2.1)
      name: adc-kagent
      image: registry.example.com/adc/kagent-harness@sha256:<digest>   # this project's image (curl etc.), built per kagent release (06 V-28); REQUIRED
    defaultTemplate:               # the single default AgentTemplate rendered into namespaces.runtime (00 §13.2, 06 §3.6.1)
      name: adc-default-kagent
      spec: {}                     # AgentTemplateSpec fragment: tools (MCP), skills, plugins, outputSchema*, promptTemplate.dataSources.
                                   # Console-owned fields (modelConfig, description, systemPrompt, promptTemplate merge) are
                                   # ignored/merged by the adapter. Not editable in the console; shown read-only (E38).
    gatewayToken: {rotationPeriod: 720h, gracePeriod: 10m}
  egressGateway:                   # names/values authoritative in 06 §2, §3.3
    create: true                   # create Gateway <name> in namespaces.egress
    name: adc-egress
    gatewayClassName: agentgateway
    listenerPort: 8080             # listener "http": Connection / GitRepository routes (the only listener; model traffic is direct, 06 §3.2)
    baseUrl: http://adc-egress.adc-egress.svc.cluster.local:8080      # agent-facing Connection base URL (06 V-2)
    tokenHeader: X-ADC-Gateway-Token
    allowInsecureTLS: false        # permits Connection origins with tls.insecureSkipVerify (dev only, 05 §3.3)

# ---- Console URL (FR-141, 00 §13.7) ------------------------------------------------
endpoints:
  external:
    url: https://console.example.com      # console UI/API (path prefix allowed, e.g. https://example.com/adc); unchanged

# ---- Endpoints: base URLs, side ingress, DNS, Inbound Auth Proxy (C17; ADR-004; 06 §6.1, §6.2) ----
inbound:
  internal:                        # REQUIRED (FR-144); Endpoint URL = <baseUrl>/<endpoint>/<worker>-<model>
    baseUrl: https://agents.internal.example.com   # or the proxy Service directly: http://adc-inbound.adc-system.svc.cluster.local:8080 (I-06-22, D-Q-35)
    ingress:                       # optional; absent = baseUrl points at the proxy Service directly (no adc-ep-*-internal routes)
      create: false                # true = the chart renders the Gateway itself (dev); false = platform-owned Gateway
      gateway: {name: adc-internal, namespace: adc-system, sectionName: https}
      hostname: agents.internal.example.com
    dns: {provider: external-dns, zone: internal.example.com}   # optional; absent / provider none = DNSReady NotManaged (D-Q-34)
  external:                        # OPTIONAL (FR-141); "" baseUrl = no Endpoint may set external: true (422 ExternalBaseUrlNotConfigured)
    baseUrl: https://api.example.com
    ingress:
      create: true                 # the external side reuses the edge Gateway adc-edge (see ingress.gateway)
      gateway: {name: adc-edge, namespace: adc-system, sectionName: https}
      hostname: api.example.com
    dns: {provider: external-dns, zone: example.com}
  proxy:
    enabled: true                  # separate deployable (sub-chart adc-inbound-proxy), proposed
    image: {repository: adc-inbound-proxy, tag: ""}
    replicas: 2
    service: adc-inbound
    ports: {internal: 8080, external: 8081, ops: 9090}   # ops: /healthz /readyz /metrics /status (P4, P5)
    routesConfigMap: adc-inbound-routes                  # generated by adc-controller (C7 InboundSync), key routes.yaml (06 §6.5)
    maxBodyBytes: 1048576          # upper bound for Endpoint webhook.payload.maxBodyBytes and for all bodies (413)
    identityHeader: Authorization  # header carrying the trusted-proxy JWT to kagent — VERIFY V-9
    identityJwt:                   # JWT sub endpoint:<e> for kagent trusted-proxy mode (06 §6.4, V-9)
      ttl: 5m
      signingKey:
        externalSecret: {enabled: true, storeRef: {kind: ClusterSecretStore, name: platform-store}, remoteKey: adc/inbound-identity-key}
    trustForwardedHeaders: true    # preserve Host / X-Forwarded-* for agent-card URL rewriting (06 GAP-30)
    internalCallerNamespaceSelector: {matchLabels: {adc.dev/agent-caller: "true"}}   # NetworkPolicy on the internal port when the internal side has no ingress
    authFailureRateLimitPerMinute: 10    # failed authentications per (Endpoint, source) (NFR-005, D-Q-38)
    openEndpointRateLimitPerMinute: 0    # 0 = off; per-source request limit on open Endpoints (D-Q-37)
    webhook:
      dedupeWindow: 10m            # delivery-id LRU per Endpoint (webhook.signature.deliveryIdHeader)
      acceptTimeout: 5s            # wait for the task id before answering 202 (GAP-35, D-Q-32)
    streaming: {idleTimeout: 300s}
    resources: {requests: {cpu: 50m, memory: 64Mi}, limits: {memory: 256Mi}}
  ingressGateway:                  # agentgateway Gateway behind the proxy (06 §6.1)
    create: true
    name: adc-ingress
    listenerPort: 8080
  kagentBackend: {name: adc-kagent-a2a}   # AgentgatewayBackend type a2a → runtime.kagent.a2aHost:a2aPort

# ---- Ingress edge (FR-143) ------------------------------------------------------------
ingress:
  profile: cloudflare-tunnel       # cloudflare-tunnel (dev) | aws-apigw-agentgateway (mvp) | none
  gateway:                         # public agentgateway edge Gateway (renamed from adc-ingress, Issue I-14)
    create: true
    name: adc-edge
    namespace: adc-system
    listenerPort: 8443
    tls: {secretName: adc-edge-tls}            # in-cluster TLS (dev tunnel may use HTTP)
    rateLimit: {requestsPerMinute: 600, endpointRequestsPerMinute: 600}
    # chart-rendered route: host of endpoints.external.url → adc-console; per-Endpoint routes
    # adc-ep-<e>-external are generated by adc-controller (C7 EndpointSync) when inbound.external.ingress.gateway is adc-edge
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
  remoteKeyPrefix: "adc/"          # managed remoteRef.key = <prefix>credentials/<name>; system values under <prefix>gateway-tokens/
  pushToRemote: false              # true when storeRef is a remote provider: writes go through PushSecret adc-push-<cred> (06 §3.1.1)
  existingEntries:
    enabled: true                  # allow Credential source.type: existing (00 §13.8)
    allowWrite: true               # console may write named properties of existing entries (PushSecret, never delete; 06 V-23)
  reveal:
    timeout: 10s                   # wait for ExternalSecret adc-reveal-<cred> Ready
    deleteAfterRead: true          # no permanent plaintext copy (05 DM-Q-16, 06 GAP-29)

gitRepositories:
  cloneInstructionsTemplate: ""    # "" = built-in template (06 §5.2); per-GitRepository override in 05 §3.4

# ---- Limits (FR-142) -------------------------------------------------------------
limits:
  promptBytes: 65536
  renderedPromptBytes: 262144
  rateLimits: {mutationsPerMinute: 20}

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
  links:                           # UI deep links (UC-15, Q-21); {worker},{runtimeAgent},{endpoint},{from},{to}
    traces: "https://grafana.example.dev/explore?…tempo…{runtimeAgent}…{from}…{to}"
    logs: "https://grafana.example.dev/explore?…loki…{runtimeAgent}…{from}…{to}"
    metrics: "https://grafana.example.dev/d/adc-workers?var-worker={worker}"
  agentgateway:
    configureTracing: true         # frontend tracing/accessLog AgentgatewayPolicy on adc-edge, adc-ingress, adc-egress (side Gateways not owned by the chart: platform)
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

Schema validation (chart `values.schema.json`): `inbound.internal.baseUrl` required;
`runtime.kagent.harness.image` required and digest-pinned (warning otherwise); a side with
`ingress` requires `gateway.name` and `hostname`, and `hostname` must equal the host of the side's
`baseUrl`; `inbound.proxy.maxBodyBytes` ≥ 1 KiB.

**Withdrawn keys (2026-12-10):** `runtime.kagent.a2aBaseURL` (→ `a2aHost`/`a2aPort`, `06` §9),
`runtime.kagent.templateProfiles` (→ default AgentTemplate), `runtime.kagent.push.*` (no push
callbacks), `webhooks.maxBodyBytes` / `replayWindow` / `failureRateLimitPerMinute` / `receiver`,
`endpoints.internal.url` (no callbacks to the console), `secrets.allowExternalReferences`
(→ `secrets.existingEntries.enabled`), `secrets.invocationSigningKey`, `limits.invocation.*`,
`limits.rateLimits.invocationsPerMinute`, `ingress.gateway.name: adc-ingress` (→ `adc-edge`; the
name `adc-ingress` now denotes the Gateway behind the proxy).

**Withdrawn keys (2026-12-10 r2–r5):**

| Withdrawn key | Reason / replacement |
|---|---|
| `runtime.kagent.harnessProfiles.*`, `runtime.kagent.harnessOverride.*`, `runtime.kagent.harnesses.*` | single harness, no override (`00` §14.5, §15.5) → `runtime.kagent.harness.{name, image}` |
| `runtime.kagent.defaultTemplates.*` | → `runtime.kagent.defaultTemplate.{name, spec}` |
| `runtime.kagent.reasoning.enabled` | Model effort has only `default`; no reasoning injection (r3) |
| `runtime.kagent.gitBranchTemplate` | GitRepository is thin; no branch convention (r2) |
| `runtime.egressGateway.llmListenerPort`, `runtime.egressGateway.llmBaseUrl` | LLM route withdrawn; inference direct via kagent ModelConfig (r3, `06` §3.2) |
| `webhooks.defaultId` | webhooks are `webhook` Endpoints (r2) |
| `endpoints.agents.internalBaseUrl`, `endpoints.agents.externalBaseUrl` | → `inbound.internal.baseUrl`, `inbound.external.baseUrl` (`06` I-06-20) |
| `endpoints.webhookExternalURL` | webhooks are served per Endpoint under the side base URL (r2) |
| `inboundProxy.*` | → `inbound.proxy.*` (`service.{name, internalPort, externalPort, healthPort}` → `inbound.proxy.{service, ports}`; `webhooks.*` → `inbound.proxy.webhook.*`; `identity.*` → `inbound.proxy.identityJwt.*` + `identityHeader`; `ingressGateway`/`kagentBackend` → `inbound.ingressGateway`/`inbound.kagentBackend`) |
| `inboundProxy.external.agentCalls.enabled` | external calls are authenticated by Endpoint type (r2; D-Q-21 withdrawn) |
| `inboundProxy.internal.callerHeader`, `requireCallerHeader` | internal callers authenticate by Endpoint type (r2; D-Q-20 withdrawn); `allowedNamespaceSelector` → `inbound.proxy.internalCallerNamespaceSelector` |
| `ingress.gateway.rateLimit.webhookRequestsPerMinute`, `agentRequestsPerMinute` | → `endpointRequestsPerMinute` |
| `workers.defaults.invocationMode`, `workers.defaults.harnessProfile` | Worker invocation mode and harness profile withdrawn (r2) |
| `gitRepositories.rwBranchReminder` | access modes withdrawn (r2); UI-18 shows a generic write-access reminder |
| `catalog.enabled`, `catalog.extraTemplatesConfigMap` | Connection template catalog withdrawn (r2, `00` §14) |

### 9.2 Namespaces and placement

| Namespace | Contents | Written by |
|---|---|---|
| `adc-system` | adc-console, adc-controller, adc-inbound-proxy (+ Service `adc-inbound`), edge Gateway `adc-edge` + console route, optional internal Gateway `adc-internal` (dev), generated per-Endpoint side routes `adc-ep-<e>-<side>`, ingress Gateway `adc-ingress` + `AgentgatewayBackend adc-kagent-a2a`, generated inbound HTTPRoutes `<a>-inbound` / limits policies, routing table `adc-inbound-routes`, Endpoint Credential ExternalSecrets `adc-cred-<cred>`, cloudflared (dev), console ExternalSecrets | Helm + adc-controller (C7) |
| `adc-objects` | console-object ConfigMaps `<kind>.<name>` (Worker, Model, Connection, GitRepository, Prompt, Credential, Endpoint) | ArgoCD (from git); finalizers by adc-controller |
| `adc-status` | status ConfigMaps `<kind>.<name>` (key `status.yaml`) | adc-controller (C6) only; not managed by ArgoCD |
| `adc-secrets` | push Secrets + PushSecrets `adc-push-<cred>`, short-lived reveal ExternalSecrets/Secrets `adc-reveal-<cred>`, Kubernetes-backed store Secrets, gateway tokens | adc-console (C5), adc-controller (C5 library) |
| `adc-runtime` | kagent Agents, generated AgentTemplates, the **default AgentTemplate** and the single **Harness** (Helm), ModelConfigs, EgressPolicies, prompt and worker ConfigMaps, ExternalSecrets (gateway tokens, Model inference keys) | adc-controller (C7) + Helm |
| `adc-egress` | egress Gateway (listener `http`), Connection / GitRepository HTTPRoutes/AgentgatewayBackends/AgentgatewayPolicies, binding-credential ExternalSecrets, gateway-key ExternalSecrets `adc-gwkeys-<c>` | Helm (Gateway) + adc-controller |
| `kagent`, `agentgateway-system`, `argocd`, `external-secrets`, `external-dns`, `observability` | platform | platform |

kagent `global.watchNamespaces` / `rbac.namespaces` must include `adc-runtime` (research §8;
platform configuration, ASM-08). external-dns (if `inbound.<side>.dns.provider: external-dns`)
must watch Gateway API HTTPRoutes in `adc-system` (ASM-15).

### 9.3 Dev topology (Cloudflare tunnel → kind on a home machine)

```mermaid
flowchart LR
  DEV["Developer browser"] -->|HTTPS| CFE["Cloudflare edge (TLS, optional Access)"]
  GH["GitHub (webhooks to /github/review-alpha, GitOps repo)"] -->|HTTPS| CFE
  CFE -->|tunnel| CFD["cloudflared Deployment (adc-system)"]
  subgraph KIND["kind cluster (single node, home machine)"]
    CFD --> EDGE["agentgateway edge Gateway adc-edge (external side)"]
    EDGE -->|"console host"| API["adc-console"]
    EDGE -->|"api host: /&lt;e&gt;/… (adc-ep-&lt;e&gt;-external)"| IAP["adc-inbound-proxy :8081 (external)"]
    INC["in-cluster callers"] -->|"internal base URL /&lt;e&gt;/…"| IAPI["adc-inbound-proxy :8080 (internal)"]
    IAP --> AGWI["agentgateway ingress adc-ingress"]
    IAPI --> AGWI
    AGWI --> KAG["kagent A2A"]
    KAG --> EGW["agentgateway egress Gateway adc-egress (http)"]
    KAG -->|"direct (ModelConfig)"| LLM["Inference endpoints"]
    CTRL["adc-controller"]
    OTC["OTel Collector (DaemonSet)"]
    ARGO["ArgoCD"]
    ESO["ESO"]
  end
  EGW -->|HTTPS, binding credential injected| EXT["GitHub API, ..."]
  ARGO -->|poll| GH
  OTC --> OBS["Loki / Thanos / Tempo (in-cluster or remote)"]
```

* cloudflared runs in-cluster (outbound-only tunnel), so the home machine opens no inbound ports.
* `endpoints.external.url` = the tunnel hostname for the console; `inbound.external.baseUrl` =
  a second tunnel hostname (e.g. `https://api.example.com`) routed to `adc-edge`;
  `inbound.internal.baseUrl` = the proxy Service (`http://adc-inbound.adc-system.svc.cluster.local:8080`,
  no internal ingress, DNSReady `NotManaged`). The tunnel hostnames are configured by the
  developer in Cloudflare (`06` GAP-33; no external-dns in dev).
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
      EDGE["agentgateway edge Gateway adc-edge (external side)<br/>requires X-Origin-Verify, rate limits"]
      EDGE -->|"console host"| API["adc-console"]
      EDGE -->|"api host: /&lt;e&gt;/… (adc-ep-&lt;e&gt;-external)"| IAP["adc-inbound-proxy x2"]
      INT["internal Gateway adc-internal (internal side, optional)"] -->|"/&lt;e&gt;/… (adc-ep-&lt;e&gt;-internal)"| IAP
      IAP --> AGWI["agentgateway ingress adc-ingress"]
      AGWI --> KAG["kagent + Runtime Agents"]
      CTRL["adc-controller x2"]
      EGW["agentgateway egress Gateway"]
      OTC["OTel Collector"]
      ARGO["ArgoCD"]
      ESO["ESO"]
    end
  end
  KAG --> EGW --> ORIG["External origins"]
  KAG -->|direct| LLM["Inference endpoints"]
  ESO -->|cloud credential via ExternalSecret| SM["secret/ESO provider"]
  OTC --> OBS["Loki / Thanos / Tempo"]
```

* API Gateway HTTP API with HTTP proxy integrations to the EC2 endpoint for the console host and
  for the external Endpoint host (`inbound.external.baseUrl`); path and query forwarded unchanged,
  SSE not buffered (ASM-16, `06` V-27). Streaming calls (`SendStreamingMessage`) and long sync
  calls through API Gateway are subject to its integration timeout (**ASM-09**; D-Q-15 evaluates a
  direct NLB/ALB path for the Endpoint host).
* DNS: the custom domain of the external base URL points at API Gateway; whether external-dns can
  manage it is open (`06` V-26, D-Q-34); otherwise the platform creates the record once (one
  record per side hostname, not per Endpoint).
* TLS: public TLS at API Gateway; API Gateway → EC2 over HTTPS with a certificate on the edge
  Gateway (`ingress.gateway.tls`).
* Origin-verify header: API Gateway parameter mapping adds `X-Origin-Verify: <secret>`;
  the edge Gateway rejects requests without it (AgentgatewayPolicy
  `traffic.apiKeyAuthentication` with header location, research §5) — protects against direct
  hits on the EC2 IP (T-16).
* The same agentgateway installation provides the Gateways `adc-edge` (public listener),
  optionally `adc-internal` (internal side), `adc-ingress` (cluster-internal, only from the proxy)
  and `adc-egress` (cluster-internal).

### 9.5 Bootstrap order (UC-1)

1. Platform: kind (+ NetworkPolicy-enforcing CNI), kagent (with `adc-runtime` watched,
   `trusted-proxy` mode), agentgateway, ArgoCD, ESO, optional external-dns, OTel Collector,
   ClusterSecretStore(s), secret/ESO entries listed in §7.3; the harness image
   `runtime.kagent.harness.image` built for the installed kagent release (`06` V-28).
2. `helm install adc` → namespaces (incl. `adc-status`), RBAC, ValidatingAdmissionPolicy (+
   optional webhook), ExternalSecrets, Gateways (`adc-edge`, optional `adc-internal`,
   `adc-ingress`, `adc-egress`), `AgentgatewayBackend adc-kagent-a2a`, the single Harness and the
   default AgentTemplate, AppProject + Application, Deployments `adc-console`, `adc-controller`,
   `adc-inbound-proxy`. No CRDs with the `configmap` backend.
3. adc-console start-up checks (FR-144): values schema; required Secrets present (reports names);
   `inbound.internal.baseUrl` valid (and `inbound.external.baseUrl` if set; base paths may differ);
   git clone and push permission check (dry-run: `git push --dry-run` of a no-op ref); IdP
   discovery; Kubernetes access. adc-controller: runtime CRDs present; Harness and default
   AgentTemplate present; side Gateways named in `inbound.<side>.ingress.gateway` exist. If the
   repo path is empty the console commits `console/README.md` and the kind directories (UC-1
   step 3, `05` §8.2).
4. adc-controller writes an initial `adc-inbound-routes` with no Endpoints and no routes; the proxy
   becomes ready (every Endpoint path answers 404 until an admin creates an Endpoint).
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
| D-Q-10 | ~~Should `generateWebhookSecret` also be offered when *editing* a Connection to add inbound later?~~ | **Withdrawn (2026-12-10 r2–r5: Connections are egress only; replaced by `generateCredential` on E39/E42 for Endpoints).** |
| D-Q-11 | Admission webhook certificates: cert-manager dependency vs self-signed CA generated by chart. | *Revised:* the webhook is optional (`storage.configmap.validatingWebhook.enabled`, default false, D-Q-28); when enabled, self-signed by default, cert-manager optional. |
| D-Q-12 | Browser-side tracing. | Off in MVP; API creates root spans. |
| D-Q-13 | Sampling in MVP (ratio vs tail sampling). | Ratio 0.2 + always sample errors via collector tail sampling when moving beyond single collector. |
| D-Q-14 | API surface for gateway-token revocation and Runtime Agent restart. | `POST /api/v1/workers/{name}:revoke-gateway-tokens` (admin) — not in MVP list above. |
| D-Q-15 | AWS API Gateway timeouts vs streaming/long sync agent calls through the proxy (ASM-09); origin protection of EC2. | *Rescoped (2026-12-10; keys r2):* only the Endpoint host (`inbound.external.baseUrl`) is affected; route it via an ALB/NLB (or an API Gateway variant with longer timeout/streaming); origin-verify header for all paths. |
| D-Q-16 | Audit stream separation in Loki: tenant header vs stream label. | Stream label `stream=audit` in one tenant (simplest); tenant split if retention differs. |
| D-Q-17 | Which harness for MVP? | **Resolved (2026-12-10 r2, `00` §14.5, §15.5):** one kagent Harness `adc-kagent` for all Workers with this project's image (`runtime.kagent.harness`); no per-Worker profile or admin override. |
| D-Q-18 | Model inference through agentgateway (AI backend) instead of kagent's direct injection. | **Withdrawn (2026-12-10 r2–r5: reversed in r3 — inference goes direct via kagent ModelConfig; Model effort offers only `default`, so no route is needed, `06` §3.2, GAP-01).** |
| D-Q-19 | Inbound Auth Proxy: build a small Go service or adopt an off-the-shelf proxy? | **Resolved (2026-12-10 r2, `00` §14.1):** built (`cmd/adc-inbound-proxy`, sub-chart `adc-inbound-proxy`). Open hardening: a dedicated namespace for Endpoint Credential Secrets so the proxy's Secret RBAC covers nothing else (§7.5). |
| D-Q-20 | ~~Identity of internal callers (Q-31).~~ | **Withdrawn (2026-12-10 r2–r5: internal callers authenticate by Endpoint type like external ones; identity `endpoint:<e>`).** |
| D-Q-21 | ~~External direct agent calls (Q-31): which authentication?~~ | **Withdrawn (2026-12-10 r2–r5: authentication by Endpoint type — `open`, `webhook`, `bearer-token` — on both sides, `00` §14.1).** |
| D-Q-22 | Rename `SecretWriter` → `CredentialStore` (read/write incl. existing entries) across `03`/`05`/`06`. | **Resolved:** adopted in all documents (C5; `03`, `05`, `06`, `07`; Issue I-16). |
| D-Q-23 | Reveal of Credential values: lifecycle of the temporary ExternalSecret/Secret `adc-reveal-<cred>`. | Created in `adc-secrets` on demand, deleted after read or on timeout (`secrets.reveal`); a periodic sweeper in adc-controller deletes leftovers older than 2× timeout. Mechanics to revisit (Q-29, GAP-29). |
| D-Q-24 | Writing values of an *existing* entry: may a create overwrite properties already present? | No by default: create commits the reference only; property writes require `overwriteExisting: true` and an explicit confirmation by an editor of the Credential (`02` UI-20); a value without the flag → 409 `existingEntryOverwriteRequired` (§4.3.5); never delete the entry (V-23). |
| D-Q-25 | ~~May internal and external agent base URLs have different paths?~~ | **Withdrawn (2026-12-10 r2–r5: the routing table carries `basePath` per side (`06` §6.5), so the base paths may differ).** |
| D-Q-26 | Routing table format and reload in the proxy. | **Resolved (2026-12-10 r2):** ConfigMap `adc-inbound-routes`, key `routes.yaml`, format of `06` §6.5 (version, hash, sides, endpoints, routes); atomic swap on parse success, last good table kept on error; Endpoint `ProxyConfigLoaded` compares hashes. |
| D-Q-27 | Gateway names: public edge `adc-edge` vs `06`'s `adc-ingress` behind the proxy. | `adc-edge` = public edge, `adc-ingress` = Gateway behind the proxy (Issue I-14). |
| D-Q-28 | Optional validating webhook for ConfigMap storage enabled by default? | No (default false): VAP covers writer identity and envelope; JSON Schema is enforced by the console and the controller (`InvalidSpec`), see R-13. |
| D-Q-29 | *(New r3.)* Order of the 401 and 404 checks for a failed authentication on a known Endpoint naming a non-subscribed Runtime Agent: `06` §6.4 authenticates first (401); `08` `ORDER_404_401` proposes 404. | **Resolved by design (proposed; final pass):** keep the `06` order (401): authentication needs only the Endpoint, so an unauthenticated caller learns nothing about subscriptions (T-24); a caller *with* valid credentials may learn subscriptions (acceptable). `08` `ORDER_404_401` set to `401`; `07` I-46, `08` I-23 closed; confirmation in `09` group A. Issue I-24. |
| D-Q-30 | *(New r3.)* Webhook Endpoints: retrieval of the result of an async task (`GetTask`) and non-POST requests. | Not offered in MVP: task operations → 400 `modeNotAllowedForEndpointType`; non-POST (incl. agent card) → 405 (proposed). Revisit with `05` DM-Q-18 / `06` I-06-19 (Issue I-28). |
| D-Q-31 | *(New r3.)* GAP-34: kagent serves only `POST /agents/{ns}/{name}` (plus card), so extra path segments after `/<e>/<a>` reach kagent verbatim and get its 404. | Pass-through as specified (FR-187); document in the Endpoint URL help (UI-22) that only the base Endpoint URL and the agent card are served by the MVP runtime; no proxy-side rejection (Issue I-25). |
| D-Q-32 | *(New r3.)* GAP-35: async webhook acceptance when kagent does not return a task id promptly. | Wait up to `inbound.proxy.webhook.acceptTimeout` (5 s) for the task id; then answer 202 with a proxy-generated delivery id and keep the upstream call running; verify V-25. |
| D-Q-33 | *(New r3.)* GAP-36: all callers of one Endpoint share the principal `endpoint:<e>` (task/session visibility). | Accept for MVP (one Credential per Endpoint ≈ one caller for `bearer-token`); document for `open` Endpoints; verify V-29; per-caller sub-identities later. |
| D-Q-34 | *(New r2.)* DNS per side hostname. | external-dns with the Gateway API HTTPRoute source publishes the hostnames of `adc-ep-*` routes (`inbound.<side>.dns`); otherwise `NotManaged` and the platform creates one record per side (`06` GAP-33, V-26). |
| D-Q-35 | *(New r2.)* Internal side default: internal Gateway + DNS vs base URL directly at the proxy Service. | Internal Gateway + DNS when the platform has one; else the proxy Service URL (DNSReady `NotManaged`) (`06` I-06-22). Dev default: proxy Service. |
| D-Q-36 | *(New r2.)* Rotation of a `bearer-token` Endpoint without caller downtime. | Overlap via `previous` (proxy accepts both during the window); alternative: subscribe the Workers to a second Endpoint (`05` DM-Q-6, `02` Q-13). |
| D-Q-37 | *(New r2.)* Abuse protection for `open` Endpoints (T-22). | UI warning for `open` + External (Q-36 f); optional per-source limit `inbound.proxy.openEndpointRateLimitPerMinute` (default off); edge rate limits; per-agent concurrency limits. Product owner decision whether `open` + External needs a second confirmation. |
| D-Q-38 | *(New r2.)* Dedupe windows and auth-failure buckets are per proxy replica (no shared store). | Accept for MVP (2 replicas → a duplicate can be dispatched twice if deliveries hit different replicas); sticky routing by delivery id at the edge or a shared store later. |

### 10.2 Risks

| ID | Risk | Impact | Likelihood | Mitigation |
|---|---|---|---|---|
| R-01 | 06 GAP-07 (V-3/V-4/V-5) fails: per-agent gateway authorization cannot be expressed as designed. | Weaker isolation between Workers (T-06). | Medium | Spike in week 1; fallbacks: CEL on apiKey, per-Worker gateway listener/port, Istio ambient. |
| R-02 | Agents do not reliably send the placeholder header / path-prefixed URLs from prompt instructions. | Egress calls fail (fail-closed) → poor UX. | High | Generated "egress usage" section with examples; later MCP tools per Connection (inputs §12) remove the dependency. |
| R-03 | *Rescoped (2026-12-10):* kagent trusted-proxy accepts unverified JWTs; anything that reaches kagent `:8083` or `adc-ingress` without passing the Inbound Auth Proxy can impersonate. | Identity spoofing to kagent; proxy bypass. | Medium | NetworkPolicies: kagent A2A only from `adc-ingress`, `adc-ingress` only from the proxy (§7.2, ASM-14); kagent never exposed publicly; TokenReview mode later (research §6). |
| R-04 | GitOps latency (commit → ArgoCD → controller → kagent) exceeds NFR-042 without refresh hook. | Slow feedback. | Medium | ArgoCD refresh annotation; GitHub push webhook to ArgoCD; UI progress states. |
| R-05 | kagent API churn (alpha, `v1alpha3`, Agent workspace added in 1.1). | Adapter breakage. | High | Adapter isolated (NFR-011); contract tests per kagent version; pin kagent version in platform. |
| R-06 | Prompt injection via webhook payloads or fetched content (T-09). | Agent misuse of allowed Connections. | High | Least-privilege Connections and GitRepository bindings; repository branch protection by admins (UI-18 reminder, *revised r2:* no branch convention); audit/telemetry; human review of writes. |
| R-07 | ~~No console DB: invocation history depends on kagent retention.~~ | — | — | **Withdrawn (2026-12-10):** no invocation history in the console (06 GAP-22 withdrawn). |
| R-08 | *Rescoped:* API Gateway integration timeouts break `sync` / `sync-streaming` calls on the external Endpoint host (ASM-09). | External streaming calls unusable via API Gateway. | Medium | D-Q-15; internal callers use the internal base URL; `async` (webhook) unaffected. |
| R-09 | Secret rotation not picked up by kagent without restart (06 GAP-20). | Stale credentials until restart. | Medium | Adapter bumps an annotation to trigger Agent revision if needed (`06`). |
| R-10 | Single-replica console (NFR-030) is a SPOF for UI/API. | Setup downtime only; agents, agent calls and webhooks unaffected. | Low | Stateless design permits 2 replicas once D-Q-08 accepted. |
| R-11 | ~~06 GAP-01 / V-18: reasoning injection on the LLM route.~~ | — | — | **Withdrawn (2026-12-10 r2–r5: Model effort offers only `default`; no LLM route, no reasoning flag; further values depend on an upstream kagent change, `06` GAP-01).** |
| R-12 | 06 GAP-27: stock harness images contain no `curl`. *Re-scoped r3:* resolved by this project's own harness image (`runtime.kagent.harness.image`, `06` V-28); the remaining risk is R-23. | — | — | **Resolved (2026-12-10 r3).** |
| R-13 | 06 GAP-32: no server-side schema validation / status subresource with ConfigMap storage; a malformed object can reach `adc-objects` via a direct git commit. | Invalid objects reach the controller. | Medium | VAP (writer identity, envelope), console validation before commit, controller `InvalidSpec` condition and no runtime apply; optional webhook (D-Q-28). |
| R-14 | The Inbound Auth Proxy is on the path of every call to every Endpoint. | Proxy outage = no calls on any Endpoint. | Medium | 2 replicas, PodDisruptionBudget, stateless (routing table from ConfigMap, last-good on parse error), readiness on table load. |
| R-15 | 06 GAP-29 / V-23: reveal creates a plaintext Kubernetes Secret copy; PushSecret partial-update semantics for existing entries unverified. | Exposure window; overwrite/deletion of shared provider entries. | Medium | Reveal copy in `adc-secrets` only, deleted after read/sweep (D-Q-23); `deletionPolicy` that never deletes existing entries; `overwriteExisting` guard (D-Q-24); mechanics revisit (Q-29). |
| R-16 | Writing properties of an existing entry used by other systems (V-23). | Breaks other consumers of the entry. | Medium | Owner/admin confirmation, audit, D-Q-24; `secrets.existingEntries.allowWrite` can disable writes. |
| R-17 | Changes to the Helm-managed default AgentTemplate change every Worker on the next reconcile. | Unexpected behaviour change across Workers. | Low | Template content hash in the generated AgentTemplate annotation; controller re-derives all Workers and surfaces `RuntimeTemplateChanged` events; change via Helm release only (reviewed). |
| R-18 | *(New r3.)* 06 GAP-34: kagent serves only `POST /agents/{ns}/{name}`; callers that append task paths (`02` UC-22) get kagent's 404. | Callers expect REST-style task URLs that do not exist. | High | D-Q-31: document in UI-22; A2A task operations via JSON-RPC methods on the base Endpoint URL; Issue I-25. |
| R-19 | *(New r3.)* 06 GAP-35 / V-25: kagent does not honour `returnImmediately` / the request form as assumed. | Webhook acceptance slow (sender timeouts, retries) or modes indistinguishable. | Medium | D-Q-32 accept-timeout fallback; webhook dedupe absorbs sender retries; V-25 early spike. |
| R-20 | *(New r3.)* 06 GAP-36 / V-29: one principal per Endpoint lets callers of the same Endpoint see each other's tasks/sessions. | Information disclosure between callers. | Medium | D-Q-33; one Credential per Endpoint; `bearer-token` per caller group; webhook Endpoints refuse task operations (T-23). |
| R-21 | *(New r2.)* `open` Endpoints on the external side invite abuse (cost, misuse of Connections) (T-22). | Inference cost, data exposure through the agent. | Medium | D-Q-37; admin-only Endpoint creation; UI warning; rate and concurrency limits; per-Endpoint telemetry and `ADCInboundAuthFailures` / request-rate dashboards. |
| R-22 | *(New r2.)* 06 GAP-33 / V-26 / V-27: side ingress and DNS mechanics (external-dns sources, API Gateway custom domains, tunnel hostnames, SSE buffering) are not covered by the research. | Endpoints `IngressReady`/`DNSReady` never true, or streaming broken at the edge. | Medium | One DNS record per side hostname (not per Endpoint), `NotManaged` mode, early spike; Endpoint conditions make failures visible (§6.4). |
| R-23 | *(New r3.)* Own harness image must be rebuilt for every kagent release (06 V-28). | Agent pods fail or lack tools after a kagent upgrade. | Medium | CI builds the image per kagent version from the digest-pinned base; controller checks the Harness image at start-up; upgrade runbook pins kagent and image together. |

---

## 11. Issues found in input documents

Precedence applied: `00-inputs.md` > `02-spec.md` > `05-data-model.md` > `06-runtime-mapping.md` >
`03-architecture-decisions.md`.

| ID | Issue | Documents | Resolution in this design | Status |
|---|---|---|---|---|
| I-01 | ADR-006 says the console forwards identity via `X-User-Id` in kagent `trusted-proxy` mode, but trusted-proxy **ignores** `X-User-Id` and reads an (unverified-signature) JWT. | ADR-006 vs research/kagent.md §6 | *Superseded (2026-12-10):* the console no longer calls kagent; the Inbound Auth Proxy mints the JWT (*revised r2:* `sub: endpoint:<e>` for every Endpoint type) (§4.2.14, 06 GAP-18 / V-9). | SUPERSEDED |
| I-02 | FR-136/Q-15 propose committing Runtime-Adapter output manifests to the GitOps repo; ADR-001/ADR-002 state git contains **only** console kinds. | 02-spec vs ADR-001/002 | ADR-001 governs: only console-object ConfigMaps in git. | RESOLVED |
| I-03 | UC-2 step 5 / FR-041 give "an ExternalSecret manifest" in git as the example reference; ADR-005 puts the reference in the Credential object. | 02-spec vs ADR-005 | Follow ADR-005 (Credential `source.remoteRef`). | RESOLVED |
| I-04 | ADR-003 omits that kagent EgressPolicy credential injection **replaces an existing placeholder header**. | ADR-003 vs research/kagent.md §4 | Placeholder header `X-ADC-Gateway-Token` (06 GAP-07/V-3, R-02). | RESOLVED |
| I-05 | ADR-007 does not address `dataSources` MaxItems=20 and Go-template evaluation of `systemPrompt`. | ADR-007 vs research/kagent.md §2, §5 | One ConfigMap per Prompt + per-Worker ConfigMap, `{{include}}`; *revised:* `MaxDistinctPromptRefs = 18 − D` where D = dataSources of the default AgentTemplate (`06` §3.6.1). | RESOLVED |
| I-06 | Glossary vs ADR-003/004 on whether agentgateway terminates inbound traffic. | 01-glossary vs ADR-003/004 | *Revised:* edge Gateway `adc-edge` (public) → Inbound Auth Proxy → `adc-ingress` (A2A) → kagent; the egress Gateway terminates nothing inbound. | RESOLVED |
| I-07 | ~~Inputs fixed an agent branch prefix.~~ | 00-inputs vs NFR-010 | **Withdrawn (2026-12-10 r2–r5: GitRepository is thin; no branch convention, `00` §14).** | WITHDRAWN |
| I-08 | ADR-006 relied on push-notification callbacks to the console. | ADR-006 vs research/kagent.md §6 | **Withdrawn (2026-12-10):** no callbacks to the console (`00` §13.6). | WITHDRAWN |
| I-09 | FR-086 async queueing vs FR-130 no store. | 02-spec | **Withdrawn (2026-12-10):** the console does not run invocations. | WITHDRAWN |
| I-10 | FR-053 inference injection "by the runtime/gateway" vs kagent's own model-key injection. | 02-spec, ADR-003 | *Superseded r3:* inference goes direct via kagent ModelConfig; kagent injects the Model's inference key from `adc-runtime` (`06` §3.2, D-Q-18 withdrawn). | SUPERSEDED |
| I-11 | Model "token limit" only applicable with the `kagent` harness. | ADR-008 vs research/kagent.md §3 | *Resolved r2:* single kagent harness for all Workers (`00` §14.5); every Model field maps (`06` GAP-02 withdrawn). | RESOLVED |
| I-12 | `remoteKey` path-like vs Kubernetes-backed store Secret names (no `/`). | 05 §3.1 vs ADR-005 | CredentialStore maps managed `remoteRef.key` → Secret `adc-cred-<name>` for the Kubernetes-backed store; remote stores use the key verbatim. | OPEN — 06 V-1, mechanics revisit Q-29 / GAP-29. |
| I-13 | Namespace of reveal ExternalSecret/Secret: `06` §1.1 lists `adc-system`, `06` §3.1.1 `adc-secrets`. | 06 internal | `adc-secrets` (Secret RBAC already scoped there). | RESOLVED — `06` §1.1/§3.1.1 aligned (`06` I-06-17); D-Q-23; `07` I-37. |
| I-14 | `06` §6.1 names the Gateway behind the proxy `adc-ingress`, the former name of the public edge Gateway in this document. | 06 vs 04 (previous) | Public edge renamed `adc-edge`; `adc-ingress` per `06` (D-Q-27). | RESOLVED — `07` (T3, IT-PROXY) and `08` (AC-INST-10, AC-INVOKE) use `adc-edge` / `adc-ingress` accordingly. |
| I-15 | `06` §9 lists `runtime.kagent.a2aBaseURL` and also `a2aHost`/`a2aPort` for `adc-kagent-a2a`. | 06 internal | Adopt `a2aHost`/`a2aPort`; `a2aBaseURL` withdrawn (§9.1). | RESOLVED — `06` uses `a2aHost`/`a2aPort` only (`06` I-06-17). |
| I-16 | `03` ADR-005, `05`, `06` still name the component `SecretWriter`; it now reads and writes, incl. existing entries. | 03/05/06 vs 00 §13.8 | Renamed `CredentialStore` (C5, §4.2.6, D-Q-22). | RESOLVED — `03` ADR-005, `05` §3.1, `06`, `07` renamed (`07` I-38; suite ID IT-SW kept for ID stability). |
| I-17 | Format/key of the proxy routing table not fixed by `06` §6. | 06 | ConfigMap `adc-inbound-routes`, key `routes.yaml` (§4.2.14, D-Q-26); kept as the proposed format, used by `07` goldens (IT-RA-17). | RESOLVED (proposed format; `07` I-39) |
| I-18 | `02` still lists invocation FRs (FR-080…FR-087) and webhook-to-console delivery. | 02 vs 00 §13.6 | Treated as withdrawn per `00` §13.6 (precedence); endpoints E20–E24, E31, E32 withdrawn. | RESOLVED — `02` FR-080…FR-086 and UC-9 marked withdrawn; FR-087–FR-089 restated for the proxy path. |
| I-19 | ~~Field-level rule for a per-Worker harness was not in `02` FR-023.~~ | 02 FR-023 vs 05 DM-INV-27 | **Withdrawn (2026-12-10 r2–r5: single harness, no per-Worker field).** | WITHDRAWN |
| I-20 | Q-31 (caller authentication) had no product decision. | 00 §13.6, 02 Q-31 | *Resolved r2 (`00` §14.1):* authentication by Endpoint type (`open` / `webhook` HMAC / `bearer-token`) on both sides (C17; D-Q-20, D-Q-21 withdrawn). | RESOLVED |
| I-21 | Q-30 (proxy deployable) had no product decision. | 02 Q-30 | *Resolved r2:* separate Deployment `adc-inbound-proxy`, sub-chart, Go, built by this project (D-Q-19). | RESOLVED |
| I-22 | ~~`02` UI-19 vs `05` reasoning condition.~~ | 02 UI-19 vs 05 §3.2 | **Withdrawn (2026-12-10 r2–r5: no reasoning flag and no reasoning-disabled condition; effort offers only `default`).** | WITHDRAWN |
| I-23 | *(New r2–r5.)* `05` DM-INV-37 names the Helm key `endpoints.external.baseUrl`; `06` and this document use `inbound.external.baseUrl` (`endpoints.external.url` stays the console URL). | 05 DM-INV-37 vs 06 §6.1, 04 §9.1 | `inbound.external.baseUrl` adopted (04 owns Helm keys). | RESOLVED (final pass) — `05` DM-INV-37, §3.8, §5 use `inbound.<side>.baseUrl` (`07` I-54). |
| I-24 | *(New r2–r5.)* `08` I-23 / `ORDER_404_401` proposes 404 for a failed authentication on a known Endpoint naming a non-subscribed Runtime Agent; `06` §6.4 authenticates before the subscription check (401). | 08 §2.4 vs 06 §6.4 | Keep 401 (D-Q-29, T-24): subscriptions are not disclosed to unauthenticated callers either way. | RESOLVED by design (proposed; final pass) — `08` `ORDER_404_401` = `401`. |
| I-25 | *(New r2–r5.)* `02` UC-22 / FR-180 describe task retrieval by appending a task path to the Endpoint URL; kagent serves no such path (06 GAP-34, I-06-18). | 02 UC-22, FR-180 vs 06 GAP-34 | Verbatim pass-through kept; task operations via A2A JSON-RPC methods on the base URL; documented in UI-22 (D-Q-31, R-18). | OPEN — needs a `02` edit; recorded for the product owner in `09` group A. |
| I-26 | *(New r2–r5.)* `02` Q-41 uses the A2A v0.3 method names (`message/send`, `message/stream`); kagent and `06` §6.4 use A2A v1 (`SendMessage`, `SendStreamingMessage`, `returnImmediately`). | 02 Q-41 vs 06 §6.4 | The ModeClassifier (§4.2.14) recognises both forms; the names of `06` are used here (and in `07`, `08`). | OPEN — needs a `02` edit; recorded for the product owner in `09` group A. |
| I-27 | *(New r2–r5.)* `06` I-06-20 proposed new Helm keys and listed the keys they replace. | 06 I-06-20 | Adopted in §9.1 (`inbound.*`, `runtime.kagent.harness`, `runtime.kagent.defaultTemplate`); 04 adds `inbound.<side>.ingress.create`, `inbound.proxy.{identityJwt, webhook, streaming, …}`, `inbound.ingressGateway`, `inbound.kagentBackend`; replaced keys listed as withdrawn. | RESOLVED — `06` I-06-20 closed. |
| I-28 | *(New r2–r5.)* `02` FR-180 implies result retrieval for async calls on every Endpoint; `05` DM-Q-18 / `06` I-06-19 leave it open for webhook Endpoints. | 02 FR-180 vs 05 DM-Q-18, 06 I-06-19 | Not offered on webhook Endpoints in MVP (400 / 405, D-Q-30); available on `open` and `bearer-token` Endpoints via `GetTask`. | OPEN — product owner (`09` group A). |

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
| 07 I-10 | ~~Template IDs and Helm keys for Connection templates.~~ | WITHDRAWN (2026-12-10 r2–r5: Connection templates withdrawn, C12) |
| 07 I-11 | Webhook message built by the Inbound Auth Proxy (P1) from the webhook Endpoint's `webhook.payload` (*revised r2:* no longer on the Connection). | RESOLVED (revised r2) |
| 07 I-13 | Admission enforces envelope/writer rules (VAP, `05` §2.5); optional webhook. | RESOLVED (revised) |
| 07 I-14 | `flags` mirror of `spec.permissions`; conflicting write → 422. | RESOLVED |
| 07 I-15 | Reasoning status conditions. *Revised r3:* effort offers only `default`; the reasoning-flag condition is withdrawn. | RESOLVED (revised r3) |
| 07 I-16 | Commit subjects use lowercase kind (`05` §8.3). | RESOLVED |
| 07 I-17, I-18, I-19 | Typed errors `*CSRFError`, `*AuditWriteError`, `*UnauthenticatedError{loginFailed}`; `CredentialStore.Put` replay semantics. | RESOLVED |
| 07 I-20 | Commit secret scan also checks hex and URL-encoded forms. | RESOLVED |
| 07 I-21 | Webhook path. *Revised r2:* `<base-url>/<endpoint>/<worker>-<model>` per side, served by the proxy (P1). | RESOLVED (revised r2) |
| 07 I-22 | Duplicate delivery → 202 with the original `taskId` (proxy dedupe per Endpoint); rate limit counts failures only. | RESOLVED (revised r2) |
| 07 I-23 | Helm schema adopts `06` values (§9.1). | RESOLVED |
| 07 I-26 | GAP IDs canonical in `06`; §12 maps former IDs. | RESOLVED |
| 07 I-29 | `Deleting`/`Unknown` states (FR-134 / Q-16, `05` §2.4). | RESOLVED |
| 08 I-6 | Sync timeout → `Error/SyncTimeout` (§6.1). | RESOLVED (proposed) |
| 07 I-32 | `02` UI-20 added (overwrite confirmation for existing entries); D-Q-24 cites it. | RESOLVED |
| 07 I-33 | E4 `existing` + value without `overwriteExisting` → 409 `existingEntryOverwriteRequired` (`*OverwriteRequiredError`, §4.1, §4.3.3, §4.3.5); nothing committed or written. | RESOLVED |
| 07 I-34 | Proxy error model for P1–P5 (§4.3.5). *Revised r2–r5:* processing order 404 → 413 → 401 → 404 → 400/405, 400 `modeNotAllowedForEndpointType`; the former external-auth-not-configured 401 is withdrawn; 202 body `{taskId, traceId}`. | RESOLVED (revised r2) |
| 07 I-35 | Status-write failure: runtime apply continues, status degraded (§4.2.5 `PutStatus`, §6.4 row "Status namespace"). | RESOLVED |
| 07 I-36 | `GetStatus` absent → `(nil, nil)` (§4.2.5, `05` §10.1). | RESOLVED |
| 07 I-37 | Reveal objects in `adc-secrets` (I-13). | RESOLVED |
| 07 I-38 | CredentialStore naming in all documents (I-16). | RESOLVED |
| 07 I-39 | `routes.yaml` kept as the proposed key (I-17). | RESOLVED (proposed) |
| 07 I-43 | Commit verbs `write-value` (E13/E14) and `rotate` (E15) in `Mutation.Verb` and `05` §8.3. | RESOLVED |
| 07 I-44 | §7.5 VAP restrictions specified in `05` §2.5 ("Additional guard policies"). | RESOLVED |

## 12. Gaps and assumptions register

Runtime gaps are numbered **only** in `06-runtime-mapping.md` §10 (canonical GAP-01…GAP-36) and
its verification items §12 (V-1…V-29); spikes are `07` §6 (SP-xx). This document refers to them as
"06 GAP-xx" / "06 V-xx". Gaps this design depends on (2026-12-10 r2–r5): GAP-01 (Model effort:
only `default` in MVP, further values need an upstream kagent change), GAP-06 (HMAC and bearer
tokens → proxy), GAP-07 (per-agent egress authz), GAP-10 (no invocation mode; concurrency as an
agentgateway limit), GAP-11 (push callbacks — not a console concern), GAP-17 (inference egress,
direct), GAP-18 (identity via proxy, `endpoint:<e>`), GAP-20 (rotation), GAP-26 (prompt
propagation), GAP-28 (default template), GAP-29 (existing entries / reveal, R-15), GAP-30 (inbound
A2A through ingress + proxy, V-19), GAP-31 (kro/Crossplane backends, later), GAP-32 (no
server-side schema, R-13), GAP-33 (side ingress and DNS, R-22, V-26, V-27), GAP-34 (kagent serves
only its fixed A2A paths, R-18, V-24), GAP-35 (mode from the request form, R-19, V-25), GAP-36 (one
principal per Endpoint, R-20, V-29). Resolved: GAP-27 (own harness image, V-28). Withdrawn:
GAP-02, GAP-05, GAP-08, GAP-16, GAP-22. Withdrawn verification items: V-8, V-16, V-17, V-18
(LLM route withdrawn); V-14 resolved.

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
| ASM-01 | *Rescoped (2026-12-10; r3):* the Inbound Auth Proxy forwards A2A JSON-RPC/SSE and the path/query verbatim (no A2A client SDK needed; only webhook bodies are converted); agentgateway's `a2a` backend passes the identity header and rewrites the agent card with the side's host and the `/<e>/<a>` prefix. | C17 | 06 V-19, V-24, GAP-30. |
| ASM-02 | ArgoCD `Application.status` exposes `sync.revision`, `sync.status`, `health.status`, `operationState.phase/message`, per-resource `resources[].status`. | Lifecycle states | ArgoCD docs. |
| ASM-03 | ArgoCD honours annotation `argocd.argoproj.io/refresh` for on-demand refresh. | FR-133 | ArgoCD docs. |
| ASM-04 | *Revised:* ESO `PushSecret` can update selected properties of an existing entry with a deletion policy that never deletes it, and can delete console-managed entries (`deletionPolicy: Delete`). | FR-045, `00` §13.8 | 06 V-23, GAP-29. |
| ASM-05 | ESO `ExternalSecret` supports forced refresh via a `force-sync` annotation. | Rotation propagation, reveal | 06 V-1. |
| ASM-06 | The platform evaluates alert rules (Thanos Ruler or equivalent) and provides Grafana. | Alerts/dashboards | Platform team. |
| ASM-07 | OTel Collector contrib build with `filelog`, `prometheus`, `k8sattributes`, `transform`, `routing` connector, `prometheusremotewrite`, `otlphttp`. | §8.6 | Collector distribution choice. |
| ASM-08 | Platform's kagent installation watches `adc-runtime` and runs in `trusted-proxy` mode for MVP. | Runtime | Platform team. |
| ASM-09 | AWS API Gateway HTTP API integration timeout (≈30 s) limits long-running `sync` / `sync-streaming` calls on the external Endpoint host (`inbound.external.baseUrl`). | MVP ingress | AWS docs. |
| ASM-10 | ArgoCD tolerates controller-added `metadata.finalizers` on synced ConfigMaps (no OutOfSync, self-heal keeps them, prune waits for removal). | Deletion flow (§6.3) | 06 V-21. |
| ASM-11 | ESO reveal: an on-demand ExternalSecret for one entry becomes Ready within `secrets.reveal.timeout`. | E16 reveal | 06 V-23. |
| ASM-12 | The ValidatingAdmissionPolicy CEL of `05` §2.5 is accepted by the target Kubernetes version. | C8 | 06 V-20. |
| ASM-13 | ~~kagent harness images contain `git`; `curl` absent unless a fallback image is configured.~~ **Resolved (2026-12-10 r3):** this project's own harness image adds `curl`/`jq` (`runtime.kagent.harness.image`). | FR-103 | 06 V-28, GAP-27 (resolved). |
| ASM-14 | The cluster CNI enforces NetworkPolicies (kind default CNI does not). | Proxy-bypass protection (R-03, §7.2) | Platform team. |
| ASM-15 | *(New r2.)* The platform's DNS automation (external-dns with the Gateway API HTTPRoute source) publishes the hostnames of the generated `adc-ep-<e>-<side>` routes into `inbound.<side>.dns.zone`; otherwise the platform creates one record per side hostname. | Endpoint `DNSReady`, FR-176 | 06 V-26, GAP-33. |
| ASM-16 | *(New r2.)* Cloudflare tunnel, AWS API Gateway and the side ingress Gateways forward path and query verbatim and do not buffer SSE. | Verbatim pass-through (FR-187), `sync-streaming` | 06 V-27, GAP-33. |
