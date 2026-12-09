# 04 — Detailed Design (component level)

Status: **draft, proposed**. Every design choice here is a proposal that implements
`00-inputs.md` (authoritative), `02-spec.md` (FR/UC/NFR/Q IDs) and the proposed ADRs in
`03-architecture-decisions.md`. Terminology follows `01-glossary.md` exactly. Runtime facts
are taken only from `docs/research/kagent.md` (kagent `main` @ a7a377f2, `api.kagent.dev/v1alpha3`)
and `docs/research/agentgateway.md` (agentgateway v1.8.1, `agentgateway.dev/v1alpha1`).

Companion documents written in parallel (not part of this file):

* `05-data-model.md` — field-level CRD schemas of the console kinds Worker, Model, Connection,
  GitRepository, Prompt, Credential (`console.adc.dev/v1alpha1`). This document refers to
  those kinds by name and defines only API DTOs and internal Go interface types.
* `06-runtime-mapping.md` — field-level mapping of console kinds to kagent / agentgateway /
  ESO objects. This document defines only the adapter's *interfaces*, sub-reconciler
  responsibilities and the mapping decisions needed to make the interfaces precise.

Markers used in this document:

| Marker | Meaning |
|---|---|
| **(proposed)** | Design choice not decided by inputs; needs confirmation. |
| **GAP-nn** | Runtime behaviour the design depends on that the research did **not** verify. Must be verified by spike before implementation of the dependent part. |
| **ASM-nn** | Assumption about an external system not covered by the research (e.g. ArgoCD, ESO, IdP behaviour). |
| **D-Q-nn** | Open design question (§10). |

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

  subgraph Edge["Ingress edge"]
    CF["dev: Cloudflare tunnel"]
    APIGW["MVP: AWS API Gateway"]
    AGWIN["agentgateway<br/>ingress Gateway"]
  end

  subgraph ADC["namespace adc-system (console)"]
    subgraph APIPOD["Deployment adc-console"]
      API["Console API server"]
      AUTH["AuthN/AuthZ module<br/>(OIDC, roles, PolicyEngine)"]
      OS["Object Store<br/>(GitOpsWriter + ClusterReader + snapshot cache)"]
      SW["Secret Writer"]
      INV["Invocation Service"]
      CAT["Connector Catalog"]
      PR["Prompt Renderer"]
      AUD["Audit Logger"]
    end
    subgraph CTRLPOD["Deployment adc-controller"]
      CORE["Console controller core<br/>(ref resolution, fan-out, status)"]
      RA["Runtime Adapter: kagent<br/>(sub-reconcilers)"]
      ADM["Admission webhook<br/>(+ ValidatingAdmissionPolicies)"]
    end
    subgraph RCVPOD["Deployment adc-webhook-receiver"]
      WR["Webhook Receiver<br/>(WebhookVerifier)"]
    end
    RC["RuntimeClient (A2A)<br/>library used by API + Receiver"]
    TEL["Telemetry wiring<br/>(OTel SDK, all Go components)"]
  end

  subgraph EXT["External dependencies (provided)"]
    IDP["IdP (OIDC)"]
    GIT["Git server (GitHub)<br/>GitOps repo"]
    ARGO["ArgoCD"]
    ESO["ESO + secret provider<br/>(secret/ESO)"]
    KAG["kagent controller + Runtime Agents<br/>(Substrate actors)"]
    AGWEG["agentgateway<br/>egress Gateway"]
    OTC["OTel Collector"]
    LOKI["Loki"]
    THANOS["Thanos"]
    TEMPO["Tempo"]
    ORIG["External origins<br/>(GitHub API, EKS, ES, ...)"]
    LLM["Inference endpoints"]
  end

  UI -->|HTTPS| CF & APIGW
  CF --> AGWIN
  APIGW --> AGWIN
  AGWIN -->|/api, /, /auth| API
  AGWIN -->|/webhooks| WR
  API --- AUTH & OS & SW & INV & CAT & PR & AUD
  AUTH -->|OIDC code flow, JWKS| IDP
  OS -->|clone/fetch/push| GIT
  OS -->|read CRDs, Application status| K8S[(Kubernetes API)]
  GIT -->|poll / webhook| ARGO
  ARGO -->|apply console CRDs| K8S
  SW -->|Secret, PushSecret| K8S
  ESO --> K8S
  K8S --> CORE
  CORE --> RA
  RA -->|kagent + agentgateway + ESO objects| K8S
  ADM -.->|admission review| K8S
  INV --> RC
  WR --> RC
  RC -->|A2A JSON-RPC / SSE| KAG
  KAG -->|push notification| API
  KAG -->|egress: gateway origin only| AGWEG
  AGWEG -->|TLS + injected Credential| ORIG
  KAG -->|inference, key injected by kagent| LLM
  TEL --> OTC
  KAG -.->|OTLP / stdout logs| OTC
  AGWEG -.->|OTLP traces, access logs, /metrics| OTC
  OTC --> LOKI & THANOS & TEMPO
```

### 1.2 Component table

| # | Component | Kind | Deployment unit | Purpose (one line) | Main spec refs |
|---|---|---|---|---|---|
| C1 | Console UI | built | static assets served by `adc-console` | SPA for all UC flows | UI-1…UI-16 |
| C2 | Console API server | built | `adc-console` Deployment | REST API, BFF for the UI, mutation pipeline | FR-001…FR-162 |
| C3 | AuthN/AuthZ module | built (library in C2) | in `adc-console` | OIDC login, session, role resolution, PolicyEngine | FR-001…FR-023, NFR-007 |
| C4 | Object Store | built (library in C2) | in `adc-console` | Git snapshot cache + GitOps commits + cluster/ArgoCD status | FR-130…FR-136, FR-034 |
| C5 | Secret Writer | built (library in C2) | in `adc-console` | Write/read/delete Credential values in secret/ESO | FR-040…FR-045, ADR-005 |
| C6 | Console controller core | built | `adc-controller` Deployment | Runtime-neutral reconcile loop: resolve refs, render prompts, compute fan-out, aggregate status, Credential materialisation | FR-071…FR-076, FR-134 |
| C7 | Runtime Adapter (kagent) | built (plug-in to C6) | in `adc-controller` | kagent + agentgateway + ESO object generation; gateway tokens | ADR-002, ADR-003, ADR-007, ADR-008 |
| C8 | Admission webhook / policies | built | ValidatingAdmissionPolicy objects + webhook endpoint in `adc-controller` | Defence in depth for out-of-band git edits | FR-030, FR-072, FR-031 |
| C9 | Invocation Service | built (library in C2) | in `adc-console` | sync / sync-streaming / async invocations, push callback handling | FR-080…FR-086, UC-9 |
| C10 | RuntimeClient (A2A) | built (library) | linked into C2 and C11 | Runtime-neutral invoke interface; kagent A2A implementation | ADR-006 |
| C11 | Webhook Receiver | built | `adc-webhook-receiver` Deployment | Verify inbound webhooks, dispatch async invocations | FR-095…FR-100, UC-10, ADR-004 |
| C12 | Connector Catalog | built (library + embedded data) | in `adc-console` | Connector templates and instantiation | FR-120, FR-121, NFR-060 |
| C13 | Prompt Renderer | built (library) | linked into C2 and C6 | Deterministic prompt-chain rendering (preview == deployed) | FR-062…FR-067 |
| C14 | Audit Logger | built (library) | linked into C2, C11 | Structured audit events to Loki stream | FR-160…FR-162 |
| C15 | Telemetry wiring | built (library) | linked into all Go components | OTel SDK setup, propagation, standard attributes, redaction | FR-150…FR-155 |
| C16 | Helm chart | built | chart `adc` | Installs C1–C15, CRDs, ArgoCD Application, policies | FR-140…FR-144 |
| X1 | kagent | external | platform | Runtime: Agents, AgentTemplates, ModelConfigs, EgressPolicies, A2A | research/kagent.md |
| X2 | agentgateway | external | platform | Egress Gateway (routes, credential injection, per-agent authz); ingress Gateway | research/agentgateway.md |
| X3 | ArgoCD | external | platform | Syncs GitOps repo `console/` into namespace `adc-objects` | ADR-001 |
| X4 | ESO (+ secret provider) | external | platform | Materialises Secrets from secret/ESO; PushSecret | ADR-005 |
| X5 | Git server (GitHub) | external | SaaS | Hosts the GitOps repo | FR-131 |
| X6 | IdP | external | SaaS / platform | OIDC provider; admin group claim | ADR-010 |
| X7 | OTel Collector → Loki / Thanos / Tempo | external | platform (dev: single collector) | Telemetry pipeline and backends | FR-150 |
| X8 | Ingress: Cloudflare tunnel (dev) / AWS API Gateway → agentgateway on EC2 kind (MVP) | external | platform | Public HTTPS entry | FR-143 |

### 1.3 Adjustments to the expected component list (with justification)

1. **Console controller core (C6) split from Runtime Adapter (C7).** NFR-011/NFR-012 require that
   adding a runtime only requires a new adapter. Reference resolution, prompt rendering, fan-out
   naming, Credential materialisation into the console secrets namespace, finalizers and status
   aggregation are runtime-neutral and live in C6; C7 implements the `RuntimeAdapter` interface
   (§4.2.8) and nothing else.
2. **Prompt Renderer (C13) is a separate library** used by both the API (preview, FR-065) and the
   controller (deployment), so the preview is byte-identical to what is deployed.
3. **No separate status-aggregator component.** The lifecycle state (Committed → … → Ready,
   FR-134) is computed at read time by the Object Store from (git snapshot, ArgoCD Application,
   CRD `.status` written by C6). This avoids a second writer of status.
4. **Webhook Receiver is its own Deployment** (not a module of the API) so that webhook
   availability does not depend on the API/UI (NFR-031) and it can be scaled independently.
5. **Admission is mostly declarative** (ValidatingAdmissionPolicy with CEL — no server needed)
   plus one small validating webhook for cross-object rules (Runtime Agent name collisions,
   FR-072). User authorization cannot be enforced at admission because ArgoCD is the applier
   (§7.2).
6. **No console database** (FR-130). Invocation history and async results are read from the
   runtime via RuntimeClient (Q-17); webhook replay protection and push-notification fan-out use
   bounded in-memory caches (documented loss on restart).

---

## 2. Implementation languages and frameworks (proposed)

| Component | Language / framework (proposed) | Justification |
|---|---|---|
| C2 API server, C3, C4, C5, C9, C12, C13, C14 | **Go 1.24+**, stdlib `net/http` (1.22+ pattern mux) or `chi`; **oapi-codegen** server stubs from the OpenAPI document (§4.3); `coreos/go-oidc/v3` + `golang.org/x/oauth2`; `go-git/v5` for git (shell-out to `git` CLI as fallback for large repos); `client-go` informers via `controller-runtime` cache | Same language as kagent/agentgateway controllers and Kubernetes ecosystem; single static binary; first-class OTel SDK; contract-first API keeps UI and server types in sync. |
| C6 controller core, C7 adapter, C8 webhook | **Go + controller-runtime** (kubebuilder layout), server-side apply with field managers, `envtest` for tests | Standard for Kubernetes controllers; leader election, informers, field indexes, finalizers out of the box. kagent/agentgateway Go API types can be imported (or applied as unstructured to avoid version coupling — D-Q-01). |
| C10 RuntimeClient | Go; hand-written minimal A2A 1.0 JSON-RPC + SSE client (≈500 LOC) behind the interface; an upstream A2A Go SDK may replace it if it supports A2A 1.0 (ASM-01) | Small surface (SendMessage, SendStreamingMessage, GetTask, ListTasks, CancelTask); avoids an unverified dependency. |
| C11 Webhook Receiver | Go, stdlib `net/http`, `crypto/hmac`, `crypto/subtle` | Small, hardened, low-latency; shares RuntimeClient + telemetry libraries. |
| C1 Console UI | **React 19 + TypeScript + Vite**; TanStack Query (server cache, ETag handling); React Router; `openapi-typescript` generated types; CodeMirror 6 (prompt editing); dnd-kit (chain reordering); native `EventSource`/`fetch` streaming for SSE; Playwright + Vitest | Mainstream, typed, good accessibility tooling (UI-16); generated types prevent drift from API. |
| C8 static rules | Kubernetes **ValidatingAdmissionPolicy** (CEL) shipped in the Helm chart | No extra runtime component; works when the controller is down. |
| C15 Telemetry | OTel Go SDK (traces, metrics via OTLP), `log/slog` JSON handler with trace correlation; browser: `@opentelemetry/sdk-trace-web` (optional, D-Q-12) | OTLP everywhere matches FR-150 and ADR-009. |
| C16 Helm chart | Helm 3, `values.schema.json` generated from the commented values (§9.1) | FR-140/FR-144 startup validation also enforced at `helm install`. |

Repository layout (proposed): one Go module `github.com/<org>/adc` with `cmd/adc-console`,
`cmd/adc-controller`, `cmd/adc-webhook-receiver`, `pkg/api` (OpenAPI + generated),
`pkg/authz`, `pkg/objectstore`, `pkg/secrets`, `pkg/runtime` (interfaces),
`pkg/runtime/kagent` (adapter + client), `pkg/prompt`, `pkg/catalog` (+ `catalog/*.yaml`),
`pkg/audit`, `pkg/telemetry`; `web/` (UI); `charts/adc`.

---

## 3. Component specifications

Namespaces used below (configurable, §9.2): `adc-system` (console components),
`adc-objects` (console CRD instances, synced by ArgoCD), `adc-secrets` (canonical Credential
Secrets), `adc-agents` (runtime namespace: kagent objects), `adc-egress` (agentgateway egress
objects). Metric names use the prefix `adc_`; all metrics also carry the OTel resource
attributes `service.name`, `service.version`, `k8s.namespace.name`, `k8s.pod.name`.

Common log fields (all components, §8.4): `ts`, `level`, `msg`, `service`, `trace_id`, `span_id`,
`component`, plus the component-specific fields listed below.

### 3.1 C1 Console UI (SPA)

* **Responsibilities:** all screens UI-1…UI-16; form validation mirroring server rules (names,
  sizes, derived Runtime Agent names, collision warnings); greying-out driven by the
  server-computed `allowedActions` on each resource (never computes authorization itself, FR-005);
  prompt chain editor and live preview (calls the render endpoint, debounced 150 ms, NFR-045);
  invocation panel (sync/streaming/async); sync-progress badges using the `/api/v1/watch` SSE stream;
  ETag/If-Match handling and 409 reload/diff (UI-14); telemetry deep links from URL templates
  provided by `/api/v1/config`.
* **Owned data:** none persistent. Never stores secret values in browser storage (NFR-001): a
  revealed value is held only in component state and cleared on navigation/30 s timeout.
* **Dependencies:** Console API (same origin, cookie session + CSRF header).
* **Deployment unit:** static files embedded in the `adc-console` binary (`go:embed`), served
  under `<externalPath>/` with `Cache-Control: no-cache` for `index.html`, immutable hashed assets.
* **Scaling/HA:** follows `adc-console`.
* **Failure modes:** API unreachable → global banner, retry with backoff; SSE drop → automatic
  reconnect with `Last-Event-ID`; stale ETag → 409 dialog; session expired (401) → redirect to
  login preserving the route (unsaved form state kept in memory only).
* **Telemetry:** optional browser tracing (D-Q-12) sending `traceparent` on API calls; otherwise
  the API creates the root span. UI shows `traceId` returned by the API on every invocation.

### 3.2 C2 Console API server

* **Responsibilities:** serve the REST API (§4.3) and the SPA; run the **mutation pipeline**
  (below) for every write; expose `/healthz`, `/readyz`, `/metrics`; host the A2A push-notification
  callback (`/internal/a2a/push/{token}`); host the GitOps-repo push hook (`/hooks/gitops`); emit
  audit events.
* **Mutation pipeline** (identical for all kinds; each step is a span):
  1. `authn` — session cookie or bearer token → `Principal` (C3).
  2. `decode` — strict JSON decode (unknown fields rejected), size limits.
  3. `load` — `ObjectStore.Get` current object + snapshot commit `C0`; check `If-Match`
     (precondition, 412) early for fast failure.
  4. `default` — kind defaults incl. flags (FR-011) when creating.
  5. `validate` — schema, names (FR-030), immutability (FR-032), references exist (FR-035),
     Runtime Agent names/collisions (FR-072), rule ambiguity (FR-093), webhook ID uniqueness
     (FR-096), adapter capabilities (e.g. max Prompt refs, §4.2.8), size limits (FR-067).
  6. `authorize` — `PolicyEngine.AuthorizeChange(principal, before, after)` (FR-019, §4.2.2).
  7. `secrets` — only for Credential value operations: `SecretWriter.Put/Generate` **before** the
     commit; compensating `Delete` if the commit ultimately fails for a newly created value.
  8. `commit` — `GitOpsWriter.Commit(ChangeSet)`; inside the commit transaction steps 5–6 are
     **re-executed against the tree being committed onto** (closes TOCTOU, UC-7 7a/7b, §6.2).
  9. `audit` — `AuditLogger.Record` (sync, before response).
  10. `refresh` — best-effort ArgoCD refresh request (FR-133), async, never fails the request.
  11. `respond` — 200/201/202 with the new representation, `ETag`, `X-ADC-Commit`, lifecycle
      state `Committed`.
* **Owned data:** none persistent; in-memory: git snapshot (via C4), session-key material,
  invocation push-token cache (§3.9).
* **Dependencies:** C3, C4, C5, C9, C12, C13, C14; Kubernetes API (target cluster); IdP; git server.
* **Deployment unit:** Deployment `adc-console` (port 8080 HTTP behind ingress, 9090 metrics,
  8081 health). ServiceAccount `adc-console`.
* **Scaling/HA:** MVP 1 replica (NFR-030). The design is multi-replica-safe: git writes use
  non-fast-forward retry (§6.2); push tokens are self-contained signed tokens (any replica can
  handle a callback); read-your-writes across replicas via `X-ADC-Min-Commit` (§6.1). PDB
  `minAvailable: 0` for MVP.
* **Failure modes:** see §6.4 matrix. Summary: git down → writes 503 `gitUnavailable`, reads from
  last snapshot with `X-ADC-Snapshot-Age`; secret/ESO down → Credential value ops 503; Kubernetes
  API down → status shows `Unknown`, writes still commit; IdP down → no new logins, existing
  sessions continue until expiry; kagent down → invocations 503 `runtimeUnavailable`.
* **Telemetry:**
  * Spans: `HTTP <method> <route>` (server, semconv `http.*`), `adc.api.mutation` with children
    `adc.authz.decide`, `adc.validate`, `adc.secret.<op>`, `adc.gitops.commit`, `adc.audit.record`,
    `adc.argocd.refresh`.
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

### 3.4 C4 Object Store (GitOps writer + cluster reader/cache)

* **Responsibilities:**
  * Maintain an in-memory **snapshot** of all console objects parsed from the GitOps repo at a
    commit (source of truth, FR-135), refreshed by: periodic fetch (default 30 s), the GitHub push
    hook `/hooks/gitops` (HMAC-verified), and after own commits.
  * Indexes: by kind/name; **referrers index** (target → sources, FR-031, "used by" counts UI-2);
    Runtime Agent name index (FR-072); webhook ID index (FR-096).
  * **GitOpsWriter**: one commit per mutation (FR-131), commit message format, secret scan
    (FR-132), optimistic concurrency via per-file git blob SHA (ETag) and non-fast-forward retry.
  * **ClusterReader**: informer cache over console CRDs in `adc-objects` (status written by C6)
    and the ArgoCD `Application` (sync revision/status/health); lifecycle-state computation (§6.1).
  * Repository layout (proposed, resolves Q-15 per ADR-001): `console/<kind-plural>/<name>.yaml`
    for Worker, Model, Connection, GitRepository, Prompt, Credential; `console/README.md`
    (generated, do-not-edit notice). **No runtime kinds and no secret values in git.**
* **Owned data:** local clone (emptyDir, shallow `--depth 50`, single branch `gitops.branch`);
  in-memory snapshot and indexes.
* **Dependencies:** git server (HTTPS + token from secret/ESO), Kubernetes API, ArgoCD
  Application CR (ASM-02).
* **Deployment unit:** library in `adc-console`.
* **Scaling/HA:** each replica holds its own clone and snapshot; correctness relies on git
  (§6.2). Memory: ≤ 500 objects × ≤ 64 KiB ≈ 32 MiB worst case (NFR-040).
* **Failure modes:** push rejected non-ff → bounded retry (3×, jittered 100–400 ms) re-running
  validation/authz; push rejected for auth → 503 `gitUnavailable` + alert; repo contains an
  unparsable manifest (out-of-band edit) → object exposed with state `Error`
  (`reason: InvalidManifest`), others unaffected; snapshot older than 5 min → readiness stays OK,
  `adc_gitops_snapshot_age_seconds` alert.
* **Telemetry:** spans `adc.gitops.fetch`, `adc.gitops.commit` (attrs `adc.commit.sha`,
  `adc.commit.files`, `adc.commit.retries`), `adc.gitops.push`, `adc.cluster.status`; metrics
  `adc_gitops_commits_total{outcome}`, `adc_gitops_commit_duration_seconds` (NFR-041),
  `adc_gitops_push_retries_total`, `adc_gitops_snapshot_age_seconds`,
  `adc_gitops_commit_to_synced_seconds{kind}` (FR-153, NFR-042), `adc_secret_scan_blocks_total`;
  log fields `commit_sha`, `parent_sha`, `files`, `retries`.

### 3.5 C5 Secret Writer (secret/ESO)

* **Responsibilities (ADR-005):** for every Credential there is one **canonical Secret**
  `adc-cred-<credential-name>` in `adc-secrets`:
  * *console-managed value* (`valueSource: managed`): C5 writes the Secret directly; if
    `secrets.remoteStore` is configured it also writes an ESO `PushSecret` that pushes the Secret
    to the remote store (so the provider holds the durable copy).
  * *external reference* (`valueSource: external`, Q-6): C6 creates an ESO `ExternalSecret` that
    materialises the canonical Secret from the referenced remote key; C5 never writes it and
    `Put` returns `ErrExternallyManaged`.
  * Webhook shared-secret generation: 32 bytes from `crypto/rand`, base64url (FR-043), stored with
    an optional `previous` value and `previousExpiresAt` for the rotation overlap window (Q-13).
  * Read (reveal) and delete (FR-045).
* **Owned data:** canonical Secrets in `adc-secrets` (labels `console.adc.dev/credential=<name>`,
  annotation `console.adc.dev/value-version=<n>`, never the value in annotations), PushSecrets.
* **Dependencies:** Kubernetes API (RBAC limited to `secrets`, `pushsecrets` in `adc-secrets`),
  ESO.
* **Deployment unit:** library in `adc-console`.
* **Scaling/HA:** stateless; Secret updates use `resourceVersion` optimistic concurrency.
* **Failure modes:** Kubernetes API unavailable → `ErrUnavailable` (503), nothing committed
  (UC-2 5a); PushSecret not `Ready` within 30 s → the API returns 202 with Credential state
  `Syncing`, and C6 later sets `Error` with ESO's message (UC-2 5b); conflict on concurrent rotate
  → `ErrConflict` (409).
* **Telemetry:** spans `adc.secret.put|generate|read|delete` (attributes: credential name,
  `adc.secret.value_version`; **never the value**); metrics
  `adc_secret_ops_total{op,outcome}`, `adc_credential_reveals_total{role}`; log fields
  `credential`, `op`, `value_version`.

### 3.6 C6 Console controller core

* **Responsibilities (runtime-neutral):**
  * Watch console CRDs in `adc-objects`; build a fully resolved **desired snapshot** per Worker
    (`WorkerDesired`, §4.2.8): referenced Models, Connections, GitRepositories, Credentials, rendered
    prompt (via C13), Runtime Agent names (`<worker>-<model>`, FR-071), inbound bindings.
  * Field indexes for reverse lookups so that a change to a Prompt/Model/Connection/GitRepository/
    Credential re-enqueues every referencing Worker (FR-052, FR-066, FR-101).
  * Credential materialisation: for `valueSource: external` create the ExternalSecret into
    `adc-secrets`; watch canonical Secrets and, on value-version change, call
    `RuntimeAdapter.RefreshCredential` (rotation propagation, UC-14).
  * **In-use finalizer** `console.adc.dev/in-use` on Model, Connection, GitRepository, Prompt,
    Credential while referenced (defence for FR-031 against out-of-band git deletes).
  * Write `.status` of every console CRD: `observedGeneration`, conditions `ResolvedRefs`,
    `RuntimeApplied`, `Ready`, per-Runtime-Agent entries for Worker (FR-075). Field names are
    defined in `05-data-model.md`.
* **Owned data:** console CRD `.status`; finalizers; ExternalSecrets in `adc-secrets`.
* **Dependencies:** Kubernetes API, C7 (adapter), C13.
* **Deployment unit:** Deployment `adc-controller` (2 replicas, leader election via Lease
  `adc-controller`; only the leader reconciles; the admission webhook is served by all replicas).
* **Scaling/HA:** single active reconciler; `MaxConcurrentReconciles` 4 per kind; requeue with
  exponential backoff (5 ms → 5 min) per controller-runtime defaults.
* **Failure modes:** adapter returns retriable error → condition `RuntimeApplied=False,
  reason=Retrying`; non-retriable (`ErrUnsupported`, invalid mapping) → `Ready=False,
  reason=<code>` without retry storm; unresolved reference (out-of-band) → `ResolvedRefs=False`,
  previously applied runtime objects are **kept** (no destructive action on partial state).
* **Telemetry:** spans `adc.reconcile` (attrs `adc.kind`, `adc.name`, `adc.reconcile.result`);
  metrics `adc_reconcile_total{kind,result}`, `adc_reconcile_duration_seconds{kind}`,
  `adc_objects{kind,state}` (gauge), `adc_runtime_agents{state}` (gauge); controller-runtime
  default metrics; log fields `kind`, `name`, `generation`, `result`, `requeue_after`.

### 3.7 C7 Runtime Adapter — kagent implementation

Implements `RuntimeAdapter` (§4.2.8). Field-level output is specified in `06-runtime-mapping.md`;
the decisions needed for the interfaces are fixed here.

Sub-reconcilers (each idempotent, server-side apply with field manager `adc-runtime-adapter`,
label `app.kubernetes.io/managed-by=adc-runtime-adapter`, `console.adc.dev/source=<kind>/<name>`):

| Sub-reconciler | Input | Output objects (runtime namespace unless noted) | Basis |
|---|---|---|---|
| **CredentialSync** | Credential | ESO `ExternalSecret` per consuming namespace (`adc-agents` for inference keys, `adc-egress` for Connection credentials) reading the canonical Secret / remote key | ADR-005 |
| **ModelSync** | Model | kagent `ModelConfig` `adc-model-<model>` (provider, `model`, `apiKeySecret`, `anthropic.baseUrl`, `anthropic.maxTokens` ← token limit); reasoning level → status warning `ReasoningNotApplied` (ADR-008, research §3) | research/kagent.md §3 |
| **PromptSync** | Prompt | ConfigMap `adc-prompt-<prompt>` (key `text`, label `kagent.dev/prompt-library: "true"`) | ADR-007, research §5 |
| **ConnectionSync** (incl. GitRepository) | Connection / GitRepository | in `adc-egress`: `AgentgatewayBackend` per origin (static + TLS), `HTTPRoute` per Connection with one named rule per path rule (path prefix + method match, URLRewrite), `AgentgatewayPolicy` per rule carrying `backend.auth` (Credential injection) and a route-level `traffic.apiKeyAuthentication` (per-agent authz, below) | ADR-003, agentgateway research §2–3 |
| **WorkerSync** | WorkerDesired | per Runtime Agent: kagent `Agent` `<worker>-<model>` with inline `template` (modelConfig ref, `promptTemplate.dataSources`, `systemPrompt` of `{{include}}` lines), `harnessRef` (default from Helm), `egressPolicyRefs: [adc-gw-<agent>]`; per-Worker ConfigMap `adc-worker-<worker>` holding inline text segments and generated GitRepository instructions | ADR-007, ADR-008 |
| **GatewayToken** | Runtime Agent set | per Runtime Agent: random 256-bit token; Secret `adc-gwt-<agent>` in `adc-agents`; kagent `EgressPolicy` `adc-gw-<agent>` (single destination = egress gateway origin, header injection from that Secret); hashed key Secret `adc-gwk-<agent>` in `adc-egress` labelled with the Worker's Connections | ADR-003 |
| **Status** | kagent `Agent.status.conditions` (`Accepted`, `EgressPoliciesApplied`, `ResolvedRefs`, `Compatible`, `Ready`), `ModelConfig.status`, ExternalSecret status, Gateway/HTTPRoute `Accepted`/`ResolvedRefs` | `RuntimeStatus` returned to C6 | research §2–4 |

Key mapping decisions (fixed here because interfaces depend on them):

* **Egress addressing (ADR-003 "detailed design picks one"): path prefix on one gateway origin.**
  The egress Gateway listens on `http://adc-egress.adc-egress.svc.cluster.local` (port 80,
  in-cluster plain HTTP, allowed by kagent for in-cluster origins). A Connection is reached at
  `/c/<connection>/<path>`; a multi-origin Connection (Observability connector, Q-22) uses
  `/c/<connection>.<origin-alias>/<path>` (Connection names are DNS labels without dots, so the
  dot is unambiguous). The HTTPRoute rule rewrites the prefix to `/` (`URLRewrite
  ReplacePrefixMatch`) and the Host to the origin. Rationale: one origin ⇒ exactly one kagent
  EgressPolicy destination per Runtime Agent (kagent allows one credential binding per
  origin+header and requires an exact origin for authentication, research §4), no per-Connection
  DNS names.
* **Per-agent authorization:** the kagent EgressPolicy injects header `X-ADC-Agent-Key: <token>`
  (custom header, so it never collides with the `Authorization` header that agentgateway injects
  for the origin). Each Connection's HTTPRoute has `traffic.apiKeyAuthentication` with
  `location: header X-ADC-Agent-Key` and a **`secretSelector`** matching
  `conn.console.adc.dev/<connection>=allow`; the GatewayToken reconciler labels each agent's
  hashed-key Secret with one such label per attached Connection/GitRepository. A request with no
  or wrong key → 401; key of an agent whose Worker does not attach the Connection → 401 (no
  matching key). A `traffic.headerModifiers` remove of `X-ADC-Agent-Key` prevents forwarding it
  upstream. **GAP-01** (secretSelector semantics + `sha256:` hashed keys), fallback: CEL
  `authorization` on `apiKey` metadata.
* **Placeholder header:** kagent replaces an *existing* placeholder header (research §4); agent
  HTTP calls must send `X-ADC-Agent-Key: kagent-credential-injected`. The generated system prompt
  section "Egress usage" instructs this (MVP, same hack-level as clone instructions, §4.10 spec).
  Missing header ⇒ 401 at the gateway (fail-closed). **GAP-02** (is a header absent from the
  request added or only replaced?).
* **Prompt chain mapping:** one `dataSources` entry per *distinct* Prompt (`alias = p<i>`) plus one
  for `adc-worker-<worker>` (`alias = w`); `systemPrompt` contains only `{{include "…"}}` lines
  separated by blank lines. Inline text is **never** written into `systemPrompt` directly
  (it would be interpreted as a Go template); included text is not re-rendered (research §5).
  Limit: `dataSources` MaxItems=20 ⇒ max 19 distinct Prompts per Worker, exposed as
  `Capabilities.MaxDistinctPromptRefs = 19` and validated by the API (runtime-neutral via
  capabilities).
* **Inference egress (FR-053):** inference is called by kagent with the key injected by kagent's
  own Substrate egress gateway from `ModelConfig.apiKeySecret` (research §3). Inference traffic
  does not traverse agentgateway in the MVP. **GAP-03**: whether the Model's `baseUrl` origin must
  additionally be granted in the agent's EgressPolicy.
* **Harness:** `harnessRef` = Helm `runtime.kagent.defaultHarness` (default `kagent-default`; the
  `claude` harness rejects `maxTokens`, research §3). Harness change ⇒ delete+recreate the Agent
  (immutable `harnessRef`).
* **Responsibilities summary:** translate; never call A2A (that is C10); never read git.
* **Owned data:** all objects labelled `managed-by=adc-runtime-adapter` in `adc-agents` and
  `adc-egress`; gateway tokens (Secrets only).
* **Dependencies:** kagent CRDs `api.kagent.dev/v1alpha3`, agentgateway CRDs
  `agentgateway.dev/v1alpha1` + Gateway API v1, ESO CRDs; the egress `Gateway` object (created by
  the Helm chart, §9).
* **Deployment unit:** linked into `adc-controller`.
* **Failure modes:** CRD missing / version mismatch at startup → controller not ready with
  `RuntimeCRDMissing`; kagent rejects Agent (`Accepted=False`) → Worker `Error` with kagent's
  message (sanitised); ExternalSecret not synced → Credential `Error`; gateway token Secret
  conflict → regenerate; garbage collection via ownerReferences within a namespace and a
  finalizer `console.adc.dev/runtime-cleanup` on Worker/Connection/Model/Prompt/Credential CRDs
  for cross-namespace objects.
* **Telemetry:** spans `adc.adapter.apply` (attrs `adc.runtime=kagent`, `adc.adapter.subreconciler`,
  `adc.runtime_agent`), `adc.adapter.delete`; metrics
  `adc_adapter_apply_total{subreconciler,outcome}`, `adc_adapter_objects{gvk}` (gauge),
  `adc_gateway_tokens_rotated_total`; log fields `subreconciler`, `gvk`, `object`, `runtime_agent`.

### 3.8 C8 Admission webhook / validating policy

* **Responsibilities:** reject invalid console CRDs **regardless of who applies them** (ArgoCD
  from out-of-band git commits, kubectl):
  * ValidatingAdmissionPolicies (CEL): name regex and per-kind max length (FR-030); name
    immutability is implicit (k8s name); description ≤ 1024; Prompt text ≤ 64 KiB; enum fields;
    Credential manifests contain no inline value fields; flags present.
  * Validating webhook (served by `adc-controller`, `failurePolicy: Fail`, `timeoutSeconds: 5`)
    for cross-object rules: Runtime Agent name collisions (FR-072) on Worker/Model
    create/update; webhook-ID uniqueness for the Helm default (FR-096).
  * Restrict writers: a ValidatingAdmissionPolicy denies create/update/delete of console CRD
    objects (not `/status`) unless the requester is the ArgoCD application controller
    ServiceAccount or a break-glass group (`admission.allowedWriters`).
* **Not enforced at admission:** role/flag authorization (the requester is ArgoCD, the human
  author is unknown — §7.2); referential existence (sync ordering would cause spurious failures;
  handled by C6 `ResolvedRefs` + finalizers).
* **Owned data:** none.
* **Deployment unit:** policies in the Helm chart; webhook endpoint in `adc-controller`
  (Service `adc-admission`, cert from cert-manager or a chart-generated self-signed CA, D-Q-11).
* **Failure modes:** webhook down → ArgoCD sync of console CRDs fails and retries (status
  `Syncing` → `Error` after ArgoCD's retry budget); UI shows ArgoCD's message.
* **Telemetry:** metrics `adc_admission_requests_total{kind,operation,allowed,rule}`; log fields
  `kind`, `name`, `operation`, `user`, `rule`, `allowed`.

### 3.9 C9 Invocation Service

* **Responsibilities:** authorise (FR-080: any authenticated principal may invoke a `Ready`
  Runtime Agent), resolve Worker + Model → Runtime Agent and its `RuntimeRef`, enforce
  per-Runtime-Agent concurrency limit if configured (FR-086, in-memory semaphore per replica,
  D-Q-06), call RuntimeClient for sync / stream / async, relay SSE (FR-082), handle push
  callbacks, list invocations (FR-083), audit every invocation (FR-160).
* **Invocation ID (no DB):** `inv_<base64url(payload)>.<sig>` where payload =
  `{ra: runtimeAgent, task: taskId, ctx: contextId, own: principalId, ts}` and sig =
  HMAC-SHA256 with the console invocation key (secret/ESO). Any replica can decode it; tampering
  → 404. Visibility: owner and admins; webhook-triggered invocations visible to all users
  (D-Q-07).
* **Push callbacks:** async submissions register
  `taskPushNotificationConfig.url = <internalURL>/internal/a2a/push/<pushToken>` where
  `pushToken` is a signed, expiring (24 h) token naming the invocation. On callback the service
  verifies the token (and kagent's Ed25519 JWT if `runtime.kagent.push.jwks` is configured,
  research §6), updates the in-memory status cache, notifies SSE watchers (`/api/v1/watch`),
  records outcome metrics and an audit event. Results are always re-read with `GetTask`;
  the callback payload is not trusted for content. **GAP-04:** kagent `config.push.allowHttp`
  / `allowPrivateNetworks` default `false` — the platform must enable them for an in-cluster
  callback URL; otherwise the service falls back to polling `GetTask` (interval 2 s → 30 s
  backoff) for invocations started by this replica.
* **Owned data:** in-memory status cache (LRU 10 000 entries, TTL 1 h); no persistence.
* **Dependencies:** C10, C4 (Worker/Model lookup and Runtime Agent readiness), C14.
* **Failure modes:** runtime unavailable → 503 `runtimeUnavailable` (sync/stream) or 503 before
  task creation (async); sync timeout (default 300 s, FR-081) → 504 `invocationTimeout`, the
  runtime task is cancelled (`CancelTask`) best effort; client disconnect during streaming →
  context cancelled; the stream relay calls `CancelTask` only if the client sent explicit cancel,
  otherwise the task continues and can be viewed as async (UC-9 3c); replica restart loses the
  push cache only (results still readable via `GetTask`).
* **Telemetry:** spans `adc.invoke` (kind server→internal; attrs §8.2), child `a2a.SendMessage`
  / `a2a.SendStreamingMessage` / `a2a.GetTask` (client); metrics
  `adc_invocations_total{worker,runtime_agent,mode,outcome,trigger}`,
  `adc_invocation_duration_seconds{worker,runtime_agent,mode}`,
  `adc_invocation_ttfb_seconds{runtime_agent}` (streaming first event, NFR-043),
  `adc_invocations_inflight{runtime_agent}`, `adc_push_callbacks_total{outcome}`; log fields
  `invocation_id`, `task_id`, `context_id`, `worker`, `model`, `runtime_agent`, `mode`, `outcome`.

### 3.10 C10 RuntimeClient (A2A)

* **Responsibilities:** runtime-neutral invocation interface (§4.2.9); kagent implementation over
  A2A 1.0 JSON-RPC at `POST <kagentBase>/agents/<ns>/<name>` with header `A2A-Version: 1.0`
  (research §6): `SendMessage`, `SendStreamingMessage` (SSE), `GetTask`, `ListTasks`,
  `CancelTask`; maps A2A task states to console invocation states; injects `traceparent` /
  `baggage`; forwards the acting identity (below).
* **Identity forwarding (ADR-006, corrected — Issue I-01):** in kagent `trusted-proxy` mode the
  `X-User-Id` header is ignored and the principal is taken from an unverified-signature JWT
  (`userIdClaim`, default `sub`) (research §6). The client therefore sends
  `Authorization: Bearer <console-minted JWT>` with `iss = <console issuer>`, `sub = <IdP subject>`
  (or `webhook:<connection>`), `exp = 5 min`, signed with the console invocation key.
  Because kagent does not verify the signature, a NetworkPolicy must restrict kagent's A2A port
  8083 to the console namespace and the platform must not expose it publicly (**GAP-05**,
  **R-03**). In `insecure` mode (dev) the same subject is sent as `X-User-Id`.
* **Owned data:** none; HTTP connection pool (max 100 idle, HTTP/1.1 keep-alive for SSE).
* **Failure modes:** connection refused / 5xx → `ErrRuntimeUnavailable` (retry once for
  idempotent reads only — `GetTask`, `ListTasks`; never auto-retry `SendMessage`); JSON-RPC error
  → `ErrRuntimeRejected` with sanitised message; SSE idle > `stream.idleTimeout` (60 s) →
  `ErrStreamStalled`; unknown task → `ErrNotFound`.
* **Telemetry:** client spans `a2a.<method>` with `rpc.system=jsonrpc`, `rpc.method`,
  `a2a.task.id`, `gen_ai.conversation.id`, `server.address`; metric
  `adc_a2a_requests_total{method,outcome}`, `adc_a2a_request_duration_seconds{method}`.

### 3.11 C11 Webhook Receiver

* **Responsibilities (ADR-004, FR-095…FR-100):** serve `POST <externalPath>/webhooks/{connection}/{webhookId}`;
  resolve Connection (must have inbound enabled) and target Worker (by Webhook ID: Worker name or
  Helm default ID, FR-096); select inbound Runtime Agent (first Model in the Worker's list, Q-11);
  verify via `WebhookVerifier` (HMAC-SHA256 or static header, constant time, optional replay
  window, Q-12); enforce 1 MiB body limit (413); per-source-IP failure rate limit
  (10 failures/min, NFR-005; in-memory token bucket — agentgateway ingress `rateLimit` adds a
  global limit); dedupe delivery IDs (e.g. `X-GitHub-Delivery`) in an LRU (10 min); submit async
  invocation via RuntimeClient with identity `webhook:<connection>`; respond `202` with
  invocation ID (FR-099).
* **Config reload (FR-100):** informers on Connection, Worker, Model CRDs (`adc-objects`) and
  canonical Secrets (`adc-secrets`, label-selected); no restart needed when git or secret/ESO
  changes.
* **Message construction (proposed):** A2A message with one text part
  `"Webhook event from connection <c> (event <type>, delivery <id>)"` and one data part
  containing the parsed JSON payload (or text part if not JSON) and allow-listed headers
  (`webhook.forwardHeaders`, default: event-type and delivery-id headers).
* **Owned data:** in-memory replay/dedupe LRU and rate-limit buckets.
* **Dependencies:** Kubernetes API (read-only: console CRDs, Secrets in `adc-secrets` with
  label selector), C10, C14.
* **Deployment unit:** Deployment `adc-webhook-receiver`, 2 replicas, PDB `minAvailable: 1`,
  Service port 8080; ingress route `<externalPath>/webhooks/` only.
* **Failure modes:** unknown connection/ID, inbound disabled, Worker without Runtime Agents →
  404 (identical body, no leakage, UC-10 3a); verification failure → 401 + audit; runtime
  unavailable → 503 with `Retry-After: 30`; informer not synced → 503 (readiness false).
* **Telemetry:** server span `adc.webhook.receive` (attrs `adc.connection`, `adc.webhook.id`,
  `adc.webhook.outcome`, `adc.webhook.verify_method`), child `adc.webhook.verify`,
  `a2a.SendMessage`; metrics `adc_webhook_requests_total{connection,outcome}` (outcome ∈
  accepted, unauthorized, not_found, too_large, rate_limited, unavailable, duplicate),
  `adc_webhook_verify_failures_total{connection,reason}`,
  `adc_webhook_duration_seconds{connection}` (NFR-044); log fields `connection`, `webhook_id`,
  `delivery_id`, `source_ip_hash`, `outcome`, `invocation_id`.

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
  mvpTarget.
* **MVP templates:** the 10 Connectors of spec §4.11 with the variants listed there; GitHub-based
  ones fully specified (`github-git` variants `ro-api`, `ro-git`, `rw-branch`; `github-actions`;
  `github-issues`; `ghcr`), EKS read-only (rules exclude `/api/v1/secrets` and
  `/api/v1/namespaces/*/secrets`), AWS restricted read-only (**GAP-06**: SigV4 signing is not a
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
  instructions FR-112/FR-113, egress-usage instructions §3.7) — each segment annotated with its
  source; compute character count and an estimated token count (`ceil(bytes/4)`, proposed);
  enforce limits (64 KiB per Prompt, 256 KiB rendered). Both C2 (preview) and C6 (deployment) use
  the same function; C7 maps the *segments* (not the concatenated text) to runtime objects so the
  runtime output equals the preview (golden tests).
* **Generated sections** use templates shipped with the console (`prompt/templates/*.tmpl`,
  Go `text/template` executed by the console, not by kagent), parameterised by GitRepository
  name, remote URL rewritten to the egress gateway address (`/c/<gitrepo>/…`), default branch,
  access mode, and branch prefix `<gitBranchPrefix><worker>/<model>/` (default prefix `kagent/`,
  Q-14).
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
  `adc-webhook-receiver`, `service.version`, `deployment.environment`, extra from values),
  slog JSON handler adding `trace_id`/`span_id`, redaction hook (drops attributes whose key
  matches `(?i)(secret|token|password|authorization|api[-_]?key|cookie)`), parent-based sampler
  (default ratio 1.0 dev, 0.2 MVP, errors always kept by collector tail sampling — D-Q-13),
  content capture policy (FR-155: prompt/response text off in logs, on in spans truncated to 4 KiB).
* **Metrics endpoint:** Prometheus `/metrics` on :9090 in addition to OTLP push (scraped by the
  collector in dev; one mechanism chosen per environment to avoid double counting —
  `telemetry.metrics.mode: otlp|prometheus`, default `otlp`).

### 3.16 C16 Helm chart

* **Installs:** console CRDs (6 kinds), Deployments `adc-console`, `adc-controller`,
  `adc-webhook-receiver`, Services, ServiceAccounts + RBAC (least privilege per §7.5), namespaces
  (optional), ValidatingAdmissionPolicies + bindings, ValidatingWebhookConfiguration, ArgoCD
  `Application` `adc-objects` (+ optional repository ExternalSecret), egress `Gateway` in
  `adc-egress` (+ frontend tracing/access-log `AgentgatewayPolicy`), ingress routes (HTTPRoute to
  the ingress Gateway), ExternalSecrets for console secrets, NetworkPolicies, optional
  `cloudflared` Deployment (dev), PodMonitors/ServiceMonitors (optional).
* **Validates** values via `values.schema.json`; the binaries re-validate at startup and report
  missing references by name (FR-144, UC-1 3a).

---

## 4. Interfaces

### 4.1 Common Go types and typed errors

All internal interfaces live in `pkg/...` and use these shared types. Console object *specs* are
the CRD Go types defined by `05-data-model.md` (package `pkg/apis/console/v1alpha1`); this
document refers to them as `v1alpha1.Worker`, `v1alpha1.Model`, etc. and only relies on:
`metadata.name`, the permission flags, the outgoing references (associations) and `.status`.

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

// Flags are the three permission flags (FR-010).
type Flags struct {
    AdminEdit    bool `json:"adminEdit"`
    AdminConnect bool `json:"adminConnect"`
    AdminRelate  bool `json:"adminRelate"`
}

// Object is the kind-agnostic view used by store, policy and API layers.
type Object interface {
    Ref() ObjectRef
    Flags() Flags
    // Associations returns the outgoing associations stored on this object,
    // in a canonical order (FR-019). Chain items keep their order.
    Associations() []Association
    DeepCopyObject() Object
}

// Association is a directed reference stored on the source (glossary: Association).
type Association struct {
    Source ObjectRef
    Target ObjectRef
    // Role distinguishes multiple associations between the same pair, e.g.
    // "promptChain[3]", "model", "connection.outbound", "connection.inbound",
    // "gitRepository", "credential.inference", "credential.rule/<rule-name>",
    // "credential.webhook".
    Role string
    // Attrs are association attributes whose change counts as relate-edit (FR-020),
    // e.g. the rule a Credential is bound to, injection method.
    Attrs map[string]string
}

// Version is the optimistic-concurrency token of a stored object:
// the git blob SHA-1 of its manifest file at the snapshot commit.
type Version string

// CommitSHA identifies a GitOps repo commit.
type CommitSHA string

// Principal is the authenticated caller.
type Principal struct {
    Subject     string // IdP subject, or "webhook:<connection>" for webhook dispatch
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
| `*NotFoundError` | `Ref` | Object / invocation / connector does not exist (or is hidden) | 404 |
| `*AlreadyExistsError` | `Ref` | Create of an existing name | 409 `alreadyExists` |
| `*ConflictError` | `Ref, Expected, Actual Version` | Optimistic concurrency failure | 412 `preconditionFailed` (If-Match) / 409 `conflict` (internal retry exhausted) |
| `*ValidationError` | `Fields []FieldError` (`path`, `code`, `message`) | Input invalid (FR-030, FR-035, FR-072, FR-093, …) | 422 |
| `*ForbiddenError` | `Reasons []DenialReason` | PolicyEngine denial (FR-023) | 403 |
| `*ReferencedError` | `Ref, Referrers []ObjectRef` | Delete blocked (FR-031) | 409 `referenced` |
| `*ExternallyManagedError` | `Ref` | Value op on an external-reference Credential | 409 `externallyManaged` |
| `*UnavailableError` | `Dependency` (`git`, `kubernetes`, `secretStore`, `runtime`, `idp`, `argocd`), `RetryAfter` | Dependency down | 503 |
| `*TimeoutError` | `Op` | Deadline exceeded | 504 |
| `*SecretLeakError` | `Files []string` | Outgoing commit contained a known secret value (FR-132) | 500 `secretLeakBlocked` (alerted) |
| `*UnsupportedError` | `Feature` | Runtime lacks a capability | 422 `unsupportedByRuntime` |
| `*RuntimeRejectedError` | `Code, Message (sanitised)` | Runtime refused a call (`Code=busy` → 409 `sessionBusy`) | 502 `runtimeRejected` |
| `*UnauthenticatedError` | `Cause` | No/invalid/expired session or token | 401 `unauthenticated` |
| `*TooManyError` | `RetryAfter` | Concurrency or rate limit reached (FR-086, NFR-005) | 429 `tooManyRequests` |
| `*PreconditionRequiredError` | — | Unsafe method on an existing object without `If-Match` | 428 `preconditionRequired` |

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
| CompleteLogin | state cookie present; `state` and `nonce` match | session cookie (`__Host-adc-session`, TTL `auth.session.ttl`, default 8 h); `Principal.Role` resolved from groups claim (FR-002); audit `login` | `ForbiddenError{reason: loginFailed}` (mismatch, expired, invalid token), `UnavailableError{idp}` | no (code single-use) | stateless | 10 s |
| Authenticate | — | valid Principal; sliding renewal if < 25 % TTL left (Set-Cookie) | `*UnauthenticatedError` → 401 (missing/expired/invalid); CSRF failure on unsafe method → 403 `csrf` | yes | stateless; key rotation: verify with all configured keys | 50 ms (JWKS cached) |
| Logout | — | cookie cleared | none | yes | — | 1 s |

`*UnauthenticatedError` is used only by this interface.

#### 4.2.2 PolicyEngine / Authorizer (C3)

Single source of truth for FR-010…FR-023 and the spec §5 matrix. Pure functions: no I/O; all
inputs (including flags of association targets) are passed in by the caller from one snapshot.

```go
package authz

type Action string

const (
    ActionCreate         Action = "create"
    ActionUpdate         Action = "update"
    ActionDelete         Action = "delete"
    ActionChangeFlags    Action = "changeFlags"
    ActionRevealValue    Action = "revealValue"
    ActionWriteValue     Action = "writeValue"     // set / generate / rotate
    ActionRefreshValue   Action = "refreshValue"   // force refresh of external Credential
    ActionInvoke         Action = "invoke"
    ActionInstantiate    Action = "instantiateConnector"
)

type ReasonCode string

const (
    ReasonAdminEdit       ReasonCode = "adminEdit"
    ReasonAdminConnect    ReasonCode = "adminConnect"
    ReasonAdminRelate     ReasonCode = "adminRelate"
    ReasonAdminOnlyKind   ReasonCode = "adminOnlyKind"
    ReasonFlagsAdminOnly  ReasonCode = "flagsAdminOnly"
    ReasonCredentialValue ReasonCode = "credentialValue"
)

type DenialReason struct {
    Code        ReasonCode
    Resource    core.ObjectRef      // resource carrying the flag
    Association *core.Association   // set for adminConnect / adminRelate
    FlagOn      []core.ObjectRef    // for adminRelate: which endpoint(s) carry the flag
}

type Decision struct {
    Allowed bool
    Reasons []DenialReason // all violations, not only the first (UI shows all)
}

// TargetFlags resolves flags of association targets from the same snapshot.
type TargetFlags func(core.ObjectRef) (core.Flags, bool)

type PolicyEngine interface {
    // AuthorizeChange decides create (before == nil), update, delete (after == nil).
    // Applies FR-012, FR-010, FR-014, FR-015, FR-017..FR-021 in one evaluation.
    AuthorizeChange(p core.Principal, before, after core.Object, flags TargetFlags) Decision
    // AuthorizeAction decides non-structural actions on an existing object
    // (revealValue, writeValue, refreshValue, invoke, instantiateConnector).
    AuthorizeAction(p core.Principal, a Action, obj core.Object) Decision
    // AllowedActions returns the UI affordances for obj and, for each association,
    // whether the principal may edit/remove it, plus per-candidate-target attachability.
    AllowedActions(p core.Principal, obj core.Object, flags TargetFlags) AllowedActions
}

type AllowedActions struct {
    Update, Delete, ChangeFlags, RevealValue, WriteValue, Invoke bool
    ProtectedAssociations []core.Association // relate-edit denied for p
}
```

**Decision algorithm `AuthorizeChange`** (admin short-circuits to Allowed — FR-003; all checks
below are for `RoleUser`; every failed check appends a reason):

1. Create: if kind ∈ {Model, Connection, GitRepository, Credential} → `adminOnlyKind` (FR-012).
   If `after.Flags() != KindDefaults(kind)` → `flagsAdminOnly` (FR-010, FR-011).
2. Update/delete: if `before.Flags().AdminEdit` → `adminEdit` (FR-014). Update: if
   `after.Flags() != before.Flags()` → `flagsAdminOnly`.
3. Association diff `D = diff(before.Associations(), after.Associations())` (delete: all of
   before are removed) producing `added`, `removed`, `changed` (same Source+Role key, different
   Target or Attrs). For Prompt chains (`Role` prefix `promptChain`), the diff is computed by
   *identity of protected items and their relative order*, not index (FR-020): user may
   insert/move/remove unprotected items iff the subsequence of protected items in `after` equals
   that in `before`.
4. For each `added` association: if target `AdminConnect` → `adminConnect` (FR-015).
5. For each `removed` or `changed` association: if `source.AdminRelate || target.AdminRelate`
   (flags of the source taken from `before`) → `adminRelate` (FR-017, FR-021).

`AuthorizeAction`: `revealValue` on Credential with `AdminEdit` → `credentialValue` (FR-016);
`writeValue`/`refreshValue` with `AdminEdit` → `adminEdit`; `invoke` always allowed (FR-080, Q-4);
`instantiateConnector` → `adminOnlyKind` for users.

| Method | Preconditions | Postconditions | Errors | Idempotency / concurrency | Timeout |
|---|---|---|---|---|---|
| AuthorizeChange | `before`/`after` from the **same snapshot** as `flags`; at least one non-nil; same Ref if both | Deterministic `Decision`; reasons sorted by (code, resource) | none (pure); unresolvable target flags are treated as all-set (fail-safe) | pure, goroutine-safe | O(n associations), < 1 ms |
| AuthorizeAction | `obj` non-nil | `Decision` | none | pure | < 1 ms |
| AllowedActions | as above | consistent with the two methods above (property-tested) | none | pure | < 1 ms |

Test obligation (NFR-007): a generated table test with one case per spec §5 row × role × flag
state, plus property tests "admin always allowed", "user decision monotone in flags".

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
    // Status returns the lifecycle state of objects (FR-134) by combining git, ArgoCD and CRD status.
    Status(ctx context.Context, refs ...core.ObjectRef) (map[core.ObjectRef]LifecycleStatus, error)
    // Watch streams lifecycle/status changes (used by /api/v1/watch).
    Watch(ctx context.Context, kinds []core.Kind) (<-chan StatusEvent, error)
}

// Mutation: Precheck is re-run against every tree the transaction attempts to commit onto.
type Mutation struct {
    Actor    core.Principal
    Verb     string                 // "create" | "update" | "delete" | "set-flags"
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
    Conditions     []metav1.Condition    // copied from CRD .status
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
    Writes   map[string][]byte // path -> YAML manifest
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

Commit message format (FR-131, proposed):

```
update Worker/triage-bot by <idp-subject>

<summary, e.g. "flags: adminRelate false -> true" or "models: +haiku-high">

Console-Actor: <idp-subject>
Console-Trace-Id: <trace-id>
```

Author/committer = the console bot identity (`gitops.author`), never the user's e-mail (privacy).

| Method | Preconditions | Postconditions | Errors | Idempotency | Concurrency | Timeout |
|---|---|---|---|---|---|---|
| Head | credentials valid | local ref updated | `UnavailableError{git}` | yes | — | 10 s |
| Commit | `Parent` = current local head; paths under `console/`; YAML serialised canonically (sorted keys, no status, no managedFields) | remote branch head = new commit whose parent is `Parent`; returns its SHA | `ConflictError` (non-fast-forward: remote moved), `SecretLeakError` (any `KnownSecrets` value, its base64 or base64url form, found in any written file), `UnavailableError{git}` | **no** (a retry after an ambiguous push failure first fetches and checks whether a commit with identical tree + `Console-Trace-Id` already exists → treated as success) | caller (ObjectStore) holds the process mutex | 10 s |
| ReadTree | commit exists locally | — | `NotFoundError` | yes | — | 5 s |

#### 4.2.5 ClusterReader (C4 internal)

```go
package cluster

type ClusterReader interface {
    // ConsoleObjectStatus returns CRD status + metadata needed for lifecycle computation.
    ConsoleObjectStatus(ref core.ObjectRef) (ObservedObject, bool)
    // ArgoApplication returns the sync/health state of the configured Application.
    ArgoApplication() (ArgoAppState, bool)
    // RequestRefresh asks ArgoCD to refresh the Application now (FR-133), best effort.
    RequestRefresh(ctx context.Context) error
    HasSynced() bool
}

type ObservedObject struct {
    Exists             bool
    SpecHash           string // annotation console.adc.dev/spec-hash (written by console in the manifest)
    Generation         int64
    ObservedGeneration int64
    DeletionTimestamp  *time.Time
    Conditions         []metav1.Condition
    RuntimeAgents      []objectstore.RuntimeAgentStatus
}

type ArgoAppState struct {
    SyncRevision  core.CommitSHA   // status.sync.revision
    SyncStatus    string           // Synced | OutOfSync | Unknown
    Health        string           // Healthy | Progressing | Degraded | Missing | Unknown
    OperationPhase string          // Running | Succeeded | Failed | Error | ""
    OperationMessage string
    Resources     map[core.ObjectRef]string // per-resource Synced/OutOfSync
    ReconciledAt  time.Time
}
```

ArgoCD field names are standard ArgoCD `Application` status fields (**ASM-02**, not covered by
the research). `RequestRefresh` sets annotation `argocd.argoproj.io/refresh: normal` on the
Application (**ASM-03**); errors are logged and returned but callers ignore them.

| Method | Preconditions | Postconditions | Errors | Idempotency | Consistency | Timeout |
|---|---|---|---|---|---|---|
| ConsoleObjectStatus | `HasSynced()` | — | none (`ok=false` if absent) | yes | informer cache (eventual) | in-memory |
| ArgoApplication | `HasSynced()` | — | none | yes | informer cache | in-memory |
| RequestRefresh | RBAC `patch applications` on the one Application | annotation set | `UnavailableError{argocd|kubernetes}` | yes | — | 3 s |

#### 4.2.6 SecretWriter (C5)

```go
package secrets

type ValueMeta struct {
    Credential    string
    ValueVersion  int64     // monotonically increasing per Credential
    UpdatedAt     time.Time
    UpdatedBy     string    // IdP subject
    HasPrevious   bool      // webhook overlap window active
    PreviousUntil *time.Time
    StoreSynced   bool      // PushSecret Ready (or true when no remote store)
}

type SecretWriter interface {
    // Put stores a caller-supplied value (create or rotate). expectedVersion 0 = must not exist.
    Put(ctx context.Context, cred string, value []byte, expectedVersion int64, actor string) (ValueMeta, error)
    // Generate creates a random value (webhook shared secret, FR-043). keepPrevious > 0
    // keeps the old value valid for that duration (Q-13).
    Generate(ctx context.Context, cred string, expectedVersion int64, keepPrevious time.Duration, actor string) (value []byte, meta ValueMeta, err error)
    // Read returns the current value (caller must have authorised revealValue and audited first).
    Read(ctx context.Context, cred string) (value []byte, meta ValueMeta, err error)
    // Meta returns metadata only (never the value).
    Meta(ctx context.Context, cred string) (ValueMeta, error)
    // Delete removes the canonical Secret and PushSecret (FR-045). Idempotent.
    Delete(ctx context.Context, cred string, actor string) error
}
```

| Method | Preconditions | Postconditions | Errors | Idempotency | Concurrency | Timeout |
|---|---|---|---|---|---|---|
| Put | PolicyEngine allowed `writeValue` (or create); Credential `valueSource=managed`; `len(value)` 1 B…64 KiB; value never logged | canonical Secret has `value` (and type-specific keys, e.g. `username`/`password` for basic-auth); `value-version` incremented; PushSecret applied if remote store configured | `ConflictError` (version mismatch), `ExternallyManagedError`, `ValidationError` (size/type), `UnavailableError{secretStore|kubernetes}` | yes for identical (cred, expectedVersion, value): second call returns `ConflictError` only if version moved by another writer; API layer de-duplicates via `Idempotency-Key` | optimistic via Secret `resourceVersion` + `value-version` annotation | 5 s (+ 30 s optional wait for PushSecret Ready, reported via `StoreSynced`) |
| Generate | as Put; Credential type `webhook-shared-secret` (or `generic` if allowed by type) | 32 random bytes base64url; previous value moved to `previous` with expiry if `keepPrevious>0` | as Put | **no** (new random value each call) → API requires `Idempotency-Key` | as Put | 5 s |
| Read | PolicyEngine allowed `revealValue`; **audit event already written** | value returned; no side effects | `NotFoundError` (no value yet), `UnavailableError` | yes | reads latest | 3 s |
| Meta | — | — | `NotFoundError`, `UnavailableError` | yes | — | 3 s |
| Delete | Credential deletion committed (or create compensation) | Secret + PushSecret absent; remote entry deletion delegated to PushSecret `deletionPolicy: Delete` (**ASM-04**) | `UnavailableError` | yes | — | 5 s |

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
    Name                  string // "kagent"
    MaxDistinctPromptRefs int    // kagent: 19 (dataSources MaxItems=20 minus worker CM)
    MaxRuntimeAgentName   int    // 63
    SupportsReasoning     map[string]bool // provider -> bool; Anthropic=false (ADR-008)
    SupportsStreaming     bool
    SupportsPushNotify    bool
    SupportedInjection    []string // "bearer", "header", "basic", "query"
}

// WorkerDesired is the fully-resolved, runtime-neutral desired state of one Worker.
type WorkerDesired struct {
    Worker        string
    Generation    int64
    RuntimeAgents []RuntimeAgentDesired // one per Model (FR-071)
    Inbound       []InboundBinding       // Connections used inbound
    DefaultsRef   string                 // harness/template defaults (FR-070), "" = Helm default
}

type RuntimeAgentDesired struct {
    Name        string            // <worker>-<model>
    Model       string
    Prompt      prompt.Rendered   // rendered with ModelName set
    Connections []string          // outbound Connections + GitRepositories
    InvocationMode string         // sync | async | sync-streaming
    MaxConcurrency int            // 0 = unlimited
}

type RuntimeStatus struct {
    Ready      bool
    Reason     string             // machine code, e.g. "AgentNotAccepted", "ReasoningNotApplied"
    Message    string             // sanitised, no secret material
    Warnings   []string
    PerAgent   map[string]AgentStatus
}

type RuntimeAdapter interface {
    Capabilities() Capabilities
    ApplyCredential(ctx context.Context, c *v1alpha1.Credential) (RuntimeStatus, error)
    RefreshCredential(ctx context.Context, name string, valueVersion int64) error
    ApplyModel(ctx context.Context, m *v1alpha1.Model) (RuntimeStatus, error)
    ApplyPrompt(ctx context.Context, p *v1alpha1.Prompt) (RuntimeStatus, error)
    ApplyConnection(ctx context.Context, c ConnectionDesired) (RuntimeStatus, error) // Connection or GitRepository
    ApplyWorker(ctx context.Context, w WorkerDesired) (RuntimeStatus, error)
    Delete(ctx context.Context, ref core.ObjectRef) (done bool, err error)
    // RuntimeRef returns how RuntimeClient addresses a Runtime Agent.
    RuntimeRef(runtimeAgent string) RuntimeRef
    // Owns registers watches on runtime objects so their changes re-enqueue console objects.
    SetupWatches(mgr ctrl.Manager, enqueue func(core.ObjectRef)) error
}
```

| Method | Preconditions | Postconditions | Errors | Idempotency | Concurrency | Timeout |
|---|---|---|---|---|---|---|
| Capabilities | — | constant per process | — | yes | — | — |
| ApplyCredential | Credential `ResolvedRefs` | ExternalSecrets exist in each consuming namespace (`adc-agents`, `adc-egress`) where the Credential is referenced; unreferenced copies removed | retriable (`UnavailableError`), `RuntimeRejectedError` | yes (SSA) | leader-only; per-object serialised by controller-runtime work queue | 30 s |
| RefreshCredential | value-version increased | all ExternalSecrets for the Credential annotated to force a refresh (ESO `force-sync` annotation, **ASM-05**); gateway/kagent pick up the Secret change (**GAP-07**: whether kagent EgressPolicy / ModelConfig re-read rotated Secrets without Agent restart — ModelConfig has `status.secretHash`, research §3, suggesting yes for models) | retriable | yes | as above | 30 s |
| ApplyModel | Model + inference Credential resolved | ModelConfig applied; status warning `ReasoningNotApplied` when reasoning ≠ none and unsupported | `UnsupportedError` (provider not mappable), retriable | yes | as above | 30 s |
| ApplyPrompt | — | ConfigMap applied | retriable | yes | as above | 30 s |
| ApplyConnection | all bound Credentials resolved | Backend(s), HTTPRoute, Policies applied; route `Accepted` reflected in status | `UnsupportedError` (e.g. injection method), retriable | yes | as above | 30 s |
| ApplyWorker | all refs resolved; `len(distinct prompts) ≤ MaxDistinctPromptRefs`; names valid | for each desired Runtime Agent: Agent + worker CM + gateway token + EgressPolicy applied; Runtime Agents not in desired set deleted (FR-074) **in the same reconcile**; per-agent readiness returned | `UnsupportedError`, `RuntimeRejectedError` (non-retriable, surfaced), retriable | yes | as above; Agent recreate on harness change uses delete-then-create (brief unavailability, documented) | 60 s |
| Delete | console object being deleted (finalizer present) | all runtime objects for ref removed; `done=true` when gone | retriable | yes | as above | 60 s |
| RuntimeRef | name valid | e.g. `{Namespace: adc-agents, Name: <agent>, Endpoint: <kagentA2ABase>/agents/adc-agents/<agent>}` | — | yes | pure | — |

#### 4.2.9 RuntimeClient (C10)

```go
package runtime

type RuntimeRef struct {
    Namespace, Name, Endpoint string
}

type InvokeRequest struct {
    Target     RuntimeRef
    Caller     core.Principal  // forwarded identity (§3.10)
    Message    Message         // text + optional data parts
    ContextID  string          // "" = new session (kagent: contextId == Session)
    Metadata   map[string]string // invocation id, worker, model (non-secret)
}

type Message struct {
    Parts []Part // {Kind: "text"|"data", Text string, Data json.RawMessage}
}

type TaskState string // submitted | working | input-required | completed | failed | canceled | rejected | auth-required

type TaskResult struct {
    TaskID, ContextID string
    State     TaskState
    Output    []Message
    Error     *TaskError
    Usage     *TokenUsage // if reported by runtime (GAP-08)
    StartedAt, FinishedAt *time.Time
}

type StreamEvent struct {
    Seq   int64
    Type  string // "status" | "thinking" | "partial" | "tool" | "artifact" | "final" | "error"
    Data  json.RawMessage
}

type PushTarget struct {
    URL   string // <internalURL>/internal/a2a/push/<token>
    Token string // also sent as push auth token if supported
}

type RuntimeClient interface {
    Invoke(ctx context.Context, r InvokeRequest) (TaskResult, error)                       // sync
    Stream(ctx context.Context, r InvokeRequest) (TaskRefs, <-chan StreamEvent, error)      // sync-streaming
    Submit(ctx context.Context, r InvokeRequest, push *PushTarget) (TaskRefs, error)        // async
    Get(ctx context.Context, t RuntimeRef, taskID string, caller core.Principal) (TaskResult, error)
    List(ctx context.Context, t RuntimeRef, f ListFilter, caller core.Principal) ([]TaskResult, string, error)
    Cancel(ctx context.Context, t RuntimeRef, taskID string, caller core.Principal) error
}

type TaskRefs struct{ TaskID, ContextID string }
```

kagent mapping: Invoke → `SendMessage`; Stream → `SendStreamingMessage`; Submit → `SendMessage`
with `configuration.returnImmediately: true` + `taskPushNotificationConfig.url`; Get → `GetTask`;
List → `ListTasks`; Cancel → `CancelTask` (research §6). Mapping of A2A stream events to
`StreamEvent.Type` (`thinking` vs `partial`) depends on what kagent emits (**GAP-09**); unknown
events are relayed as `status`.

| Method | Preconditions | Postconditions | Errors | Idempotency | Concurrency | Timeout |
|---|---|---|---|---|---|---|
| Invoke | target Ready; message ≤ 1 MiB | terminal `TaskResult` or error; spans carry task/context ids | `UnavailableError{runtime}`, `RuntimeRejectedError`, `TimeoutError` (default 300 s, FR-081; on timeout `Cancel` best effort) | **no** — never retried automatically | kagent: one active execution per Session (research §6) → concurrent calls with same `ContextID` return `RuntimeRejectedError{busy}` → API 409 `sessionBusy` | 300 s |
| Stream | as Invoke | channel yields events in `Seq` order, closed after `final`/`error`; first event within 30 s or `ErrStreamStalled` | as Invoke + stall | no | channel single consumer; ctx cancel closes HTTP stream (task may continue) | idle 60 s; total 30 min |
| Submit | as Invoke | task exists in runtime in state `submitted`/`working` | as Invoke | no (API idempotency key) | — | 10 s |
| Get | task belongs to `caller` principal in kagent (sessions owned by creator, research §6) | — | `NotFoundError`, `UnavailableError` | yes (1 retry) | — | 5 s |
| List | — | ≤ limit items, cursor | as Get (**GAP-10**: ListTasks filtering by agent/user) | yes | — | 5 s |
| Cancel | task non-terminal | task `canceled` eventually | `NotFoundError`, `RuntimeRejectedError{terminal}` | yes (cancel of canceled = success) | — | 5 s |

#### 4.2.10 ConnectorCatalog (C12)

```go
package catalog

type Connector struct {
    ID, DisplayName, Description, MVPTarget string
    ProducesKind core.Kind // Connection | GitRepository
    Version     string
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

#### 4.2.11 WebhookVerifier (C11)

```go
package webhook

type Method string // "hmac-sha256" | "header-token"

type VerifyConfig struct {
    Method          Method
    SignatureHeader string        // e.g. X-Hub-Signature-256 (value "sha256=<hex>")
    TokenHeader     string        // for header-token
    TimestampHeader string        // optional replay window
    ReplayWindow    time.Duration // 0 = off; default 5 min when TimestampHeader set
    DeliveryHeader  string        // e.g. X-GitHub-Delivery for dedupe
}

type Secrets struct {
    Current  []byte
    Previous []byte     // nil unless overlap window active
    PrevUntil time.Time
}

type Result struct {
    OK         bool
    UsedPrevious bool
    Reason     string // "missing_signature" | "bad_signature" | "stale_timestamp" | "duplicate"
    DeliveryID string
}

type WebhookVerifier interface {
    Verify(ctx context.Context, cfg VerifyConfig, s Secrets, h http.Header, rawBody []byte, now time.Time) Result
}
```

| Method | Preconditions | Postconditions | Errors | Idempotency | Concurrency | Timeout |
|---|---|---|---|---|---|---|
| Verify | `rawBody` is the exact received body (≤ 1 MiB, read before any parsing); secrets loaded | `OK` iff HMAC-SHA256(secret, rawBody) (or token) matches `Current`, or `Previous` while `now < PrevUntil`; comparison via `hmac.Equal`/`subtle.ConstantTimeCompare` for both candidates (no early exit, NFR-005); timestamp within window if configured | none — failures are `Result{OK:false}` (no error path that could leak timing) | yes (pure) except duplicate detection done by caller's LRU | goroutine-safe | < 1 ms |

#### 4.2.12 AuditLogger (C14)

```go
package audit

type Event struct {
    Time      time.Time
    Actor     string // IdP subject or "webhook:<connection>" or "system:<component>"
    ActorRole string // admin | user | system | webhook
    Action    string // create | update | delete | setFlags | revealValue | writeValue | rotateValue | generateValue | invoke | deny | login | logout | webhookReject
    Kind      core.Kind
    Name      string
    Outcome   string // success | denied | failed
    Reasons   []string        // denial reason codes
    TraceID   string
    Commit    core.CommitSHA
    Details   map[string]string // non-secret: e.g. "flags.adminRelate":"false->true", "runtimeAgent":"x-haiku-low", "valueVersion":"4"
}

type AuditLogger interface {
    Record(ctx context.Context, e Event) error
}
```

| Method | Preconditions | Postconditions | Errors | Idempotency | Concurrency | Timeout |
|---|---|---|---|---|---|---|
| Record | `Details` values pass the redaction filter (keys matching the secret regex are dropped, values > 256 chars truncated) | one JSON line on stdout with `log.type=audit` (§8.4.2) flushed | `*AuditWriteError` (stdout failure) | no (duplicate events possible on retry; consumers dedupe by `event_id` ULID) | serialised writer (mutex) | 100 ms |

#### 4.2.13 InvocationService (C9, used by API handlers and Webhook Receiver)

```go
package invoke

type Mode string // "sync" | "sync-streaming" | "async"

type Request struct {
    Caller    core.Principal
    Worker    string
    Model     string // selects Runtime Agent <worker>-<model>
    Mode      Mode
    Message   runtime.Message
    ContextID string
    Trigger   string // "console" | "api" | "webhook"
}

type Invocation struct {
    ID           string // inv_... (signed, §3.9)
    Worker, Model, RuntimeAgent string
    Mode         Mode
    State        string // Submitted | Running | Succeeded | Failed | Canceled | InputRequired
    TraceID      string
    Result       *runtime.TaskResult
    SubmittedAt  time.Time
}

type InvocationService interface {
    Sync(ctx context.Context, r Request) (Invocation, error)
    Stream(ctx context.Context, r Request) (Invocation, <-chan runtime.StreamEvent, error)
    Submit(ctx context.Context, r Request) (Invocation, error)
    Get(ctx context.Context, caller core.Principal, id string) (Invocation, error)
    List(ctx context.Context, caller core.Principal, worker string, page Page) ([]Invocation, string, error)
    Cancel(ctx context.Context, caller core.Principal, id string) error
    HandlePush(ctx context.Context, token string, body []byte, h http.Header) error
}
```

Pre/postconditions mirror RuntimeClient, plus: precondition Runtime Agent lifecycle `Ready`
(else `ValidationError{code: runtimeAgentNotReady}` → 409); postcondition audit `invoke` event
(start and terminal outcome); `Get` of another user's non-webhook invocation by a `user` →
`NotFoundError` (D-Q-07); concurrency limit reached → sync/stream `*TooManyError` (429,
`Retry-After`), async queued in memory up to `invocation.queueLimit` (FR-086, D-Q-06).

### 4.3 External REST API

The API is contract-first: `api/openapi.yaml` (OpenAPI 3.1) is the source; server stubs and UI
types are generated from it. Snippets below are normative excerpts.

#### 4.3.1 Conventions

| Topic | Rule |
|---|---|
| Base path | `<externalPath>/api/v1` (e.g. `https://console.example.dev/adc/api/v1`). All paths below are relative to `<externalPath>`. |
| Media types | Requests `application/json` (strict: unknown fields → 422). Responses `application/json`; errors `application/problem+json`; streams `text/event-stream`. |
| AuthN | Browser: session cookie `__Host-adc-session` + header `X-CSRF-Token` on POST/PUT/PATCH/DELETE (value from `GET /api/v1/me`). Non-browser: `Authorization: Bearer <IdP access token>` (no CSRF). Exempt: `/healthz`, `/readyz`, `/webhooks/**` (shared secret), `/internal/a2a/push/**` (signed token), `/hooks/gitops` (HMAC). `/metrics` is on the internal port only. |
| Resource representation | `{kind, metadata, flags, spec, status, allowedActions}`. **`spec` is exactly the CRD `spec` defined in `05-data-model.md`** (JSON form), so the API adds no second schema; the API never returns secret values outside the reveal endpoint. |
| Versioning / ETag | `ETag: "<git-blob-sha>"` on single-object GET and mutation responses (= `metadata.version`). Collection responses carry `X-ADC-Commit: <commit-sha>`. |
| Preconditions | `PUT`, `PATCH`, `DELETE`, `/flags` and Credential value writes on existing objects **require** `If-Match` (428 if absent, 412 on mismatch). Create (`POST` collection) implicitly requires non-existence (409 `alreadyExists`). |
| Read-your-writes | Every mutation response carries `X-ADC-Commit`; clients send it back as `X-ADC-Min-Commit` on subsequent reads (UI does so automatically); server waits ≤ 2 s for its snapshot to include that commit (§6.1). |
| Idempotency | Non-idempotent POSTs (create, generate, rotate, invocations) accept `Idempotency-Key` (UUID, ≤ 64 chars); the server remembers (key, principal) → response for 10 min **per replica** (in-memory; D-Q-08). Replays return the stored status/body with header `Idempotent-Replayed: true`. |
| Pagination | `?limit=` (default 100, max 500) and `?continue=<opaque>`; response `{items, continue?, commit}`. The cursor encodes (commit, last name); if the commit is no longer held by the replica the server serves the next page from the current snapshot and sets `"snapshotChanged": true` (no 410, list is name-ordered so no duplicates/skips for unchanged names). |
| Filtering / sorting | `?q=` substring on name/description; `?sort=name|updatedAt` (`-` prefix desc); `?usedBy=<kind>/<name>`; `?state=` lifecycle state. |
| Rate limits | per principal: 20 mutations/min, 60 invocations/min (proposed); 429 + `Retry-After`. |
| Tracing | Every response carries `traceparent` and `X-Trace-Id`; problem bodies include `traceId`. |
| Caching | `Cache-Control: no-store` on all API responses (mandatory on reveal). |

#### 4.3.2 Common schemas (TypeScript, generated from OpenAPI)

```ts
export type Kind = "Worker" | "Model" | "Connection" | "GitRepository" | "Prompt" | "Credential";
export type KindPlural = "workers" | "models" | "connections" | "gitrepositories" | "prompts" | "credentials";

export interface Flags { adminEdit: boolean; adminConnect: boolean; adminRelate: boolean; }

export interface Metadata {
  name: string;                  // ^[a-z0-9]([-a-z0-9]*[a-z0-9])?$, per-kind max length (FR-030)
  description?: string;          // ≤ 1024
  labels?: Record<string, string>;
  version: string;               // git blob SHA (ETag value)
  commit: string;                // last commit touching the object
  createdBy?: string; createdAt?: string;   // from git history (FR-033)
  updatedBy?: string; updatedAt?: string;
}

export type LifecycleState =
  "Committed" | "Syncing" | "Synced" | "Ready" | "Degraded" | "Error" | "Deleting" | "Unknown";

export interface Condition { type: string; status: "True" | "False" | "Unknown"; reason: string; message: string; lastTransitionTime: string; }

export interface RuntimeAgentStatus {
  name: string;                  // <worker>-<model>
  model: string;
  state: "Pending" | "Ready" | "Error";   // FR-075
  reason?: string; message?: string;
}

export interface ObjectStatus {
  state: LifecycleState;
  reason?: string; message?: string;
  gitCommit: string;             // FR-134
  syncedRevision?: string;
  observedAt: string;
  conditions: Condition[];
  runtimeAgents?: RuntimeAgentStatus[];   // Worker only
  warnings?: string[];                    // e.g. "ReasoningNotApplied"
}

export interface AllowedActions {
  update: boolean; delete: boolean; changeFlags: boolean;
  revealValue?: boolean; writeValue?: boolean;    // Credential
  invoke?: boolean;                               // Worker
  protectedAssociations: AssociationRef[];        // locked for this principal (UI-6)
  denialHints: Problem["violations"];             // why update/delete are false
}

export interface AssociationRef { source: ObjRef; target: ObjRef; role: string; flagOn: ObjRef[]; }
export interface ObjRef { kind: Kind; name: string; }

export interface Resource<S> {
  kind: Kind;
  metadata: Metadata;
  flags: Flags;
  spec: S;                       // CRD spec per 05-data-model.md
  status: ObjectStatus;
  allowedActions: AllowedActions;
  usedBy?: { count: number; runtimeAgents?: number };   // referenceable kinds (UI-2, UC-17)
}

export interface List<S> { items: Resource<S>[]; continue?: string; commit: string; snapshotChanged?: boolean; }

// Create / update bodies. Flags optional: omitted = kind default on create / unchanged on update.
export interface WriteRequest<S> {
  metadata: { name: string; description?: string; labels?: Record<string, string> };
  flags?: Flags;
  spec: S;
}

// Credential create adds write-only value input (never echoed back):
export interface CredentialCreateRequest<S> extends WriteRequest<S> {
  value?: { data: string } | { generate: true } | { basicAuth: { username: string; password: string } };
}

export interface CredentialValueMeta {
  valueVersion: number; updatedAt: string; updatedBy: string;
  hasPrevious: boolean; previousUntil?: string; storeSynced: boolean;
  valueSource: "managed" | "external";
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
        instance: {type: string, example: "/adc/api/v1/workers/triage-bot"}
        code:     {type: string, enum: [unauthenticated, csrf, forbidden, notFound, alreadyExists,
                   conflict, preconditionFailed, preconditionRequired, validation, referenced,
                   externallyManaged, runtimeAgentNotReady, sessionBusy, unsupportedByRuntime,
                   tooManyRequests, gitUnavailable, kubernetesUnavailable, secretStoreUnavailable,
                   runtimeUnavailable, idpUnavailable, invocationTimeout, runtimeRejected,
                   secretLeakBlocked, internal]}
        traceId:  {type: string}
        violations:            # 403 (FR-023)
          type: array
          items:
            type: object
            required: [reason, resource]
            properties:
              reason:      {type: string, enum: [adminEdit, adminConnect, adminRelate, adminOnlyKind, flagsAdminOnly, credentialValue]}
              resource:    {$ref: "#/components/schemas/ObjRef"}
              association: {$ref: "#/components/schemas/AssociationRef"}
        fieldErrors:           # 422
          type: array
          items: {type: object, properties: {path: {type: string}, code: {type: string}, message: {type: string}}}
        referrers:             # 409 referenced (FR-031)
          type: array
          items: {$ref: "#/components/schemas/ObjRef"}
        currentVersion: {type: string}   # 412
```

Example 403 (UC-12b):

```json
{
  "type": "https://adc.dev/problems/forbidden", "title": "Forbidden", "status": 403,
  "code": "forbidden", "detail": "Only an admin can attach Model 'fable'.",
  "instance": "/adc/api/v1/workers/triage-bot", "traceId": "4bf92f3577b34da6a3ce929d0e0e4736",
  "violations": [{"reason": "adminConnect", "resource": {"kind": "Model", "name": "fable"},
                  "association": {"source": {"kind": "Worker", "name": "triage-bot"},
                                  "target": {"kind": "Model", "name": "fable"}, "role": "model", "flagOn": [{"kind":"Model","name":"fable"}]}}]
}
```

Error-message hygiene: `detail` never contains secret values, raw runtime error bodies, or
stack traces; runtime messages are sanitised (truncated to 512 chars, secret-regex scrubbed).
Webhook endpoints return problem bodies without `detail` (no leakage, UC-10 3a).

#### 4.3.4 Endpoint catalogue

Authz column: rules reference permission flags and PolicyEngine actions (§4.2.2). "auth" = any
authenticated principal (user or admin). All mutations: audited, one commit, response state
`Committed`.

| # | Method & path | Purpose | AuthZ rule | Success | Main errors |
|---|---|---|---|---|---|
| E1 | `GET /api/v1/me` | principal, role, CSRF token | auth | 200 | 401 |
| E2 | `GET /api/v1/config` | UI config: limits, telemetry link templates, external/webhook base URL, capabilities, default Webhook ID | auth | 200 | 401 |
| E3 | `GET /api/v1/{kindPlural}` | list | auth (FR-013) | 200 | 401, 503 git (stale served with header) |
| E4 | `POST /api/v1/{kindPlural}` | create | `AuthorizeChange(nil, after)`: users only for Worker, Prompt with default flags (FR-011/012); adminConnect on each target (FR-015) | 201 + `Location`, `ETag` | 403, 409 alreadyExists, 422, 503 |
| E5 | `GET /api/v1/{kindPlural}/{name}` | read | auth | 200 + `ETag` | 404 |
| E6 | `PUT /api/v1/{kindPlural}/{name}` | full replace (metadata.description/labels, flags?, spec) | `AuthorizeChange(before, after)`: adminEdit (FR-014), flags (FR-010), adminConnect for added, adminRelate for changed/removed (FR-017–020) | 200 + `ETag` | 403, 404, 412, 428, 422, 503 |
| E7 | `PATCH /api/v1/{kindPlural}/{name}` | JSON Merge Patch (`application/merge-patch+json`) — same semantics as E6 after merge | as E6 | 200 | as E6 |
| E8 | `DELETE /api/v1/{kindPlural}/{name}` | delete | adminEdit; for Worker also adminRelate on all its associations (FR-021); referenceable kinds blocked if referenced (FR-031) | 202 (state `Deleting`) | 403, 404, 409 referenced, 412, 428 |
| E9 | `GET /api/v1/{kindPlural}/{name}/referrers` | "used by" list | auth | 200 | 404 |
| E10 | `GET /api/v1/{kindPlural}/{name}/status` | lifecycle status only (cheap poll) | auth | 200 | 404 |
| E11 | `PUT /api/v1/{kindPlural}/{name}/flags` | change flags only (UC-11) | admin only (`flagsAdminOnly`) | 200 + `ETag` + `affectedWorkers` | 403, 412, 428 |
| E12 | `GET /api/v1/credentials/{name}/value` | value metadata (no value) | auth | 200 | 404 |
| E13 | `PUT /api/v1/credentials/{name}/value` | set value (managed) | `writeValue`: adminEdit unset or admin (FR-042/044) | 200 meta | 403, 409 externallyManaged/conflict, 412, 428, 503 |
| E14 | `POST /api/v1/credentials/{name}/value:generate` | generate / regenerate webhook secret (FR-043) | `writeValue` | 200 meta + **one-time** `value` | as E13 |
| E15 | `POST /api/v1/credentials/{name}/value:rotate` | rotate: new value or regenerate, optional overlap (UC-14) | `writeValue` | 200 meta (+ value if generated) | as E13 |
| E16 | `POST /api/v1/credentials/{name}/value:reveal` | reveal value (POST: not cacheable, audited) | `revealValue`: adminEdit unset or admin (FR-016) | 200 `{value}` | 403 credentialValue, 404, 503 |
| E17 | `POST /api/v1/credentials/{name}:refresh` | force ESO refresh (external Credentials) | `refreshValue` | 202 | 403, 404 |
| E18 | `POST /api/v1/prompt-chains:render` | render preview for an unsaved chain (FR-065) | auth (read-only; Prompts are readable by all) | 200 `Rendered` | 422 |
| E19 | `GET /api/v1/workers/{name}/rendered-prompt?model=` | rendered prompt of saved Worker | auth | 200 | 404 |
| E20 | `POST /api/v1/workers/{name}/runtime-agents/{model}/invocations` | invoke (mode via body/Accept/Prefer) | `invoke` (all principals, FR-080); Runtime Agent must be Ready | 200 (sync), 200 SSE (stream), 202 + `Location` (async) | 404, 409 runtimeAgentNotReady/sessionBusy, 429, 503, 504 |
| E21 | `GET /api/v1/invocations/{id}` | async status (+ result when terminal) | owner or admin; webhook-triggered: auth (D-Q-07) | 200 | 404 |
| E22 | `GET /api/v1/invocations/{id}/events` | SSE: status updates of an async invocation (from push/poll) | as E21 | 200 SSE | 404 |
| E23 | `POST /api/v1/invocations/{id}:cancel` | cancel | as E21 | 202 | 404, 409 terminal |
| E24 | `GET /api/v1/workers/{name}/invocations` | recent invocations (FR-083) | auth; items filtered by E21 visibility | 200 list | 404, 503 runtime |
| E25 | `GET /api/v1/connectors` | catalog list | auth (gallery visible; instantiate admin) | 200 | — |
| E26 | `GET /api/v1/connectors/{id}` | connector detail | auth | 200 | 404 |
| E27 | `POST /api/v1/connectors/{id}/variants/{variant}:instantiate` | draft Connection/GitRepository (not saved) | admin (`adminOnlyKind`) | 200 draft | 403, 404, 422 |
| E28 | `GET /api/v1/sync` | global GitOps/ArgoCD status: git head, snapshot age, ArgoCD revision/phase, lag | auth | 200 | — |
| E29 | `POST /api/v1/sync:refresh` | ask ArgoCD to refresh + refetch git | auth (rate limited 1/10 s per principal) | 202 | 429 |
| E30 | `GET /api/v1/watch?kinds=` | SSE stream of `StatusEvent` (lifecycle changes, invocation updates for the principal) | auth | 200 SSE | — |
| E31 | `POST /webhooks/{connection}/{webhookId}` | inbound webhook (C11) | shared secret (WebhookVerifier); no session | 202 `{invocationId}` | 401, 404, 413, 429, 503 |
| E32 | `POST /internal/a2a/push/{token}` | kagent push callback (internal URL only; not routed by ingress) | signed push token (+ optional kagent JWT) | 204 | 401, 404 |
| E33 | `POST /hooks/gitops` | GitOps repo push event → refetch (FR-135) | HMAC (`X-Hub-Signature-256`) with `gitops.webhookSecretRef` | 204 | 401 |
| E34 | `GET /healthz`, `GET /readyz` | liveness/readiness (NFR-021) | none (health port 8081; `/readyz` also via ingress without detail) | 200 / 503 | — |
| E35 | `GET /metrics` | Prometheus metrics | none, internal port 9090 only (NetworkPolicy) | 200 | — |
| E36 | `GET /auth/login`, `GET /auth/callback`, `POST /auth/logout` | OIDC BFF endpoints | none / session | 302 / 204 | 401 |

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
  KiB (FR-067); PolicyEngine allows.
* **Post (201):** one commit containing exactly `console/workers/<name>.yaml` (FR-131);
  response `status.state = Committed`; audit `create`; ArgoCD refresh requested. Zero Models is
  allowed (FR-073) — the response then contains `status.warnings: ["NoModels"]`; the UI shows the
  UC-8 dialog *before* calling the API (the API does not require a confirmation flag).
* **Not guaranteed at 201:** sync or runtime readiness (see §6).

**E6 Update** — same pre-conditions plus `If-Match` = current version and name in body = path
name (FR-032 immutable). **Post:** commit; for Worker: Runtime Agents added/removed/updated after
sync in one reconcile (FR-074).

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

**E13–E16 Credential values.**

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
              regenerate: {type: boolean}
              overlapSeconds: {type: integer, minimum: 0, maximum: 604800, default: 0}  # webhook secrets (Q-13)
/api/v1/credentials/{name}/value:reveal:
  post:
    responses:
      "200":
        headers: {Cache-Control: {schema: {type: string, enum: ["no-store"]}}}
        content: {application/json: {schema: {type: object, properties: {value: {type: string}, valueVersion: {type: integer}}}}}
```

* Value endpoints use a **separate ETag** `"v<valueVersion>"` (value version), not the git blob
  SHA, because value changes do not produce git commits (UC-14 step 2, UC-16).
* Pre (all writes): Credential exists and is committed; `valueSource = managed` (else 409
  `externallyManaged`, UI offers E17); PolicyEngine `writeValue`.
* Post: value in secret/ESO only; `valueVersion+1`; audit `writeValue|generateValue|rotateValue`
  with `valueVersion` (never the value, FR-041); C6 propagates (§5.10). The generated value is
  returned **once** in the E14/E15 response (UI-12); afterwards only via E16.
* Reveal pre: `revealValue` allowed; post: audit `revealValue` written **before** the response;
  failure to audit → 500, no value returned.
* Credential **create with value** (E4 on `credentials`): order is (1) validate+authorize,
  (2) `SecretWriter.Put/Generate` with `expectedVersion=0`, (3) commit the Credential manifest,
  (4) on commit failure `SecretWriter.Delete` (compensation). Guarantee: no committed Credential
  without a value attempt; an orphaned value without a manifest is cleaned up by C6's orphan sweep
  (canonical Secrets without a Credential older than 10 min).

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

**E20 Invocation.**

```ts
interface InvokeRequest {
  mode?: "sync" | "sync-streaming" | "async"; // default: Worker's invocation mode (FR-084)
  message: { text: string; data?: unknown };   // ≤ 1 MiB total
  contextId?: string;                          // continue a session (same Runtime Agent)
}
interface InvocationResource {
  id: string;                                  // inv_...
  worker: string; model: string; runtimeAgent: string;
  mode: "sync" | "sync-streaming" | "async";
  trigger: "console" | "api" | "webhook";
  state: "Submitted" | "Running" | "InputRequired" | "Succeeded" | "Failed" | "Canceled";
  contextId: string; traceId: string;
  submittedAt: string; finishedAt?: string;
  output?: { text?: string; data?: unknown }[];
  error?: { code: string; message: string };
  usage?: { inputTokens?: number; outputTokens?: number };
  links: { self: string; events: string; trace?: string; logs?: string; metrics?: string };
}
```

Mode selection precedence: body `mode` > `Accept: text/event-stream` (⇒ sync-streaming) >
`Prefer: respond-async` (⇒ async) > Worker default. API callers may always request `async`
(FR-084, Q-10); requesting `sync-streaming` on a Worker whose mode is `sync` is allowed (it is a
transport choice; D-Q-09).

* **sync:** `200 InvocationResource` with terminal state; on timeout `504 invocationTimeout`
  with `id` in the problem (`instance`), so the client can poll E21 if the runtime continued.
* **sync-streaming:** `200 text/event-stream`; events:

  ```
  event: invocation      data: {"id":"inv_…","traceId":"…","runtimeAgent":"…"}
  event: thinking        data: {"seq":3,"text":"…"}
  event: partial         data: {"seq":4,"text":"…"}
  event: tool            data: {"seq":5,"name":"http","summary":"GET /c/github-ro/repos/… 200"}
  event: final           data: {InvocationResource}
  event: error           data: {Problem}
  : keepalive (every 15 s)
  ```

  Client cancel = `POST /api/v1/invocations/{id}:cancel` (closing the stream alone does not
  cancel; UC-9 3c). Proxies: response sets `X-Accel-Buffering: no`, `Cache-Control: no-store`.
* **async:** `202` + `Location: /api/v1/invocations/{id}` + body `InvocationResource`
  (`Submitted`). Status via E21 polling (`Retry-After` hint 2 s) or E22/E30 SSE.
* Pre: Runtime Agent `<worker>-<model>` exists and is `Ready` (else 409
  `runtimeAgentNotReady` with the status reason, UC-9 1a); concurrency limit not exceeded (429).
* Post: audit `invoke` (start) and terminal outcome event; metrics; trace id returned (FR-085).
  No result persisted by the console (Q-17).

**E31 Webhook ingress.** Request: any content type, raw body ≤ 1 MiB. Response `202`:
`{"invocationId":"inv_…","traceId":"…"}`. Errors return `application/problem+json` with only
`type`, `title`, `status`, `traceId`. Guarantees: verification before any parsing or Worker
lookup that could change timing observable per Worker (lookup of the Connection's secret happens
first; unknown connection and bad signature take comparable time — a dummy HMAC is computed for
unknown connections); at-most-once dispatch per delivery ID within the dedupe window (per
replica).

**E34 Readiness semantics.** `adc-console /readyz` = initial git clone done ∧ informers synced ∧
IdP discovery done ∧ required secrets present (UC-1). After becoming ready, git/IdP outages do
**not** flip readiness (degraded mode, §6.4); they are reported in E28 and alerts.
`adc-webhook-receiver /readyz` = informers synced ∧ Secret cache synced.
`adc-controller /readyz` = runtime CRDs present ∧ caches synced ∧ webhook cert loaded.

---

## 5. Key sequences

Participants: `UI` (C1), `API` (C2 incl. C3/C4/C5/C9/C13/C14 modules), `PE` (PolicyEngine),
`OS` (Object Store), `SW` (Secret Writer), `GIT` (GitOps repo), `ARGO` (ArgoCD), `K8S`
(Kubernetes API), `CTRL` (C6 + C7), `KAG` (kagent controller/A2A), `RA` (Runtime Agent),
`AGW` (agentgateway egress), `WR` (Webhook Receiver), `ESO`.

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
  participant AGW as agentgateway
  U->>UI: fill form, Save
  UI->>API: POST /api/v1/workers (X-CSRF-Token, Idempotency-Key)
  API->>OS: Mutate(Build)
  OS->>GIT: fetch head
  OS->>OS: Build on latest tree: validate names, refs, collisions, capabilities
  OS->>PE: AuthorizeChange(user, nil, worker, flags)
  PE-->>OS: Allowed
  OS->>GIT: push commit "create Worker/w by sub" (Console-Actor trailer)
  GIT-->>OS: ok (sha C1)
  OS-->>API: CommitResult(C1, version)
  API->>API: audit create
  API-)ARGO: request refresh (annotation on Application)
  API-->>UI: 201 state=Committed, ETag, X-ADC-Commit C1
  UI->>API: GET /api/v1/watch (SSE)
  ARGO->>GIT: fetch C1
  ARGO->>K8S: apply Worker CR in adc-objects (admission: VAP + collision webhook)
  K8S-->>CTRL: watch event Worker w
  CTRL->>CTRL: resolve refs, render prompt per Model, WorkerDesired
  CTRL->>K8S: SSA worker CM, gateway-token Secrets, EgressPolicy, Agent w-haiku-low, Agent w-haiku-high
  CTRL->>K8S: relabel gateway key Secrets in adc-egress per Connection
  K8S-->>KAG: Agent objects
  KAG->>KAG: compile revision, start actors
  KAG->>K8S: Agent.status Ready
  K8S-->>AGW: key Secrets (apiKeyAuthentication selector)
  K8S-->>CTRL: Agent status change
  CTRL->>K8S: Worker.status (per Runtime Agent Ready)
  K8S-->>API: informer: ArgoCD revision C1 Synced, Worker status Ready
  API-->>UI: SSE StatusEvent Committed -> Syncing -> Synced -> Ready
```

Error branches: step 6/8 failures return 422/403 with nothing committed; push non-ff → step 5
repeated (≤ 3×); ArgoCD sync failure → `Error` with ArgoCD message; kagent `Accepted=False` →
Runtime Agent `Error` with sanitised reason, Worker `Degraded` (some agents ready) or `Error`.

### 5.2 Admin creates a Credential with a generated webhook secret, then a Connection (UC-2, UC-4)

```mermaid
sequenceDiagram
  autonumber
  actor A as admin
  participant UI
  participant API
  participant SW as Secret Writer
  participant K8S as Kubernetes API
  participant ESO
  participant OS as Object Store
  participant GIT as GitOps repo
  participant CTRL as Controller
  A->>UI: New Connection from connector, enable inbound webhook
  UI->>API: POST /api/v1/credentials {type webhook-shared-secret, value.generate true}
  API->>API: authorize create (admin), validate
  API->>SW: Generate(cred, expectedVersion 0)
  SW->>K8S: create Secret adc-secrets/adc-cred-name (value, value-version 1)
  opt remote store configured
    SW->>K8S: apply PushSecret
    K8S-->>ESO: PushSecret
    ESO->>ESO: push value to secret/ESO provider
  end
  SW-->>API: value (in memory), meta
  API->>OS: Mutate: Credential manifest (reference only), KnownSecrets=[value]
  OS->>OS: secret scan of outgoing files (FR-132)
  OS->>GIT: push commit
  alt commit fails
    API->>SW: Delete(cred) compensation
    API-->>UI: 503 or 4xx, nothing committed (UC-2 5a)
  else commit ok
    API->>API: audit create + generateValue (valueVersion 1)
    API-->>UI: 201 Credential + one-time value
  end
  UI->>API: POST /api/v1/connections {inbound webhook, sharedSecretRef cred}
  API-->>UI: 201 (separate commit, webhook URL shown, FR-097)
  Note over CTRL,K8S: after sync, CTRL creates ExternalSecrets for consuming namespaces and the Receiver informer picks up the Connection
```

Design note: the UI performs two API calls (Credential, then Connection) so that each is an
independent, authorised, audited mutation. A combined "create Connection with inline secret" is
D-Q-10 (would need a two-object commit; supported by `Mutation.ChangeSet`).

### 5.3 Sync invocation (UC-9, mode sync)

```mermaid
sequenceDiagram
  autonumber
  actor U as user
  participant UI
  participant API as API + Invocation Service
  participant RC as RuntimeClient
  participant KAG as kagent A2A
  participant RA as Runtime Agent
  U->>UI: send message
  UI->>API: POST /workers/w/runtime-agents/haiku-low/invocations {mode sync}
  API->>API: authn, invoke allowed, Runtime Agent Ready, concurrency slot
  API->>API: span adc.invoke, mint inv id, audit invoke start
  API->>RC: Invoke(target, caller, message)
  RC->>KAG: POST /agents/adc-agents/w-haiku-low SendMessage (A2A-Version 1.0, traceparent, Bearer console JWT)
  KAG->>RA: execute
  RA-->>KAG: completed task
  KAG-->>RC: Task(completed, artifacts)
  RC-->>API: TaskResult
  API->>API: audit invoke outcome, metrics
  API-->>UI: 200 InvocationResource (traceId, links)
  alt timeout 300 s
    API->>RC: Cancel (best effort)
    API-->>UI: 504 invocationTimeout (id, traceId)
  end
```

### 5.4 Streaming invocation (sync-streaming)

```mermaid
sequenceDiagram
  autonumber
  participant UI
  participant API as API + Invocation Service
  participant RC as RuntimeClient
  participant KAG as kagent A2A
  UI->>API: POST .../invocations (Accept text/event-stream)
  API->>RC: Stream(req)
  RC->>KAG: SendStreamingMessage (SSE)
  API-->>UI: 200 event invocation {id, traceId}
  loop until final
    KAG-->>RC: SSE task status / message / artifact update
    RC-->>API: StreamEvent (mapped, GAP-09)
    API-->>UI: event thinking | partial | tool
  end
  KAG-->>RC: final status (completed)
  API-->>UI: event final {InvocationResource}
  opt user clicks Cancel
    UI->>API: POST /invocations/{id}:cancel
    API->>RC: Cancel -> CancelTask
  end
  opt browser disconnects
    API->>API: close upstream stream, task continues, viewable via GET /invocations/{id}
  end
```

### 5.5 Async invocation with push notification

```mermaid
sequenceDiagram
  autonumber
  participant C as API client or UI
  participant API as API + Invocation Service
  participant RC as RuntimeClient
  participant KAG as kagent
  C->>API: POST .../invocations {mode async} (Idempotency-Key)
  API->>API: mint inv id + push token (signed, 24 h)
  API->>RC: Submit(req, push URL internal/a2a/push/token)
  RC->>KAG: SendMessage returnImmediately true, taskPushNotificationConfig.url
  KAG-->>RC: Task submitted (taskId, contextId)
  API-->>C: 202 Location /api/v1/invocations/inv_x (Submitted)
  C->>API: GET /api/v1/invocations/inv_x/events (SSE) or poll GET
  KAG->>API: POST /internal/a2a/push/token (state COMPLETED, optional Ed25519 JWT)
  API->>API: verify token (+JWT via JWKS), update cache, audit outcome
  API->>RC: GetTask(taskId) as owner principal
  RC->>KAG: GetTask
  KAG-->>RC: Task completed + artifacts
  API-->>C: SSE status Succeeded (or next poll returns result)
  alt push not possible (GAP-04)
    API->>RC: poll GetTask with backoff 2 s to 30 s
  end
```

### 5.6 Inbound webhook trigger (UC-10)

```mermaid
sequenceDiagram
  autonumber
  participant GH as External system (GitHub)
  participant EDGE as API Gateway or Cloudflare
  participant AGWI as agentgateway ingress
  participant WR as Webhook Receiver
  participant RC as RuntimeClient
  participant KAG as kagent
  GH->>EDGE: POST https://host/adc/webhooks/gh-actions/triage-bot (X-Hub-Signature-256)
  EDGE->>AGWI: forward (+ origin-verify header on MVP)
  AGWI->>AGWI: route /adc/webhooks/*, local rate limit, start/continue trace
  AGWI->>WR: POST /adc/webhooks/gh-actions/triage-bot
  WR->>WR: read raw body (max 1 MiB else 413)
  WR->>WR: lookup Connection inbound + secret (cache), dummy HMAC if unknown
  WR->>WR: Verify HMAC constant time (current, previous)
  alt invalid
    WR->>WR: audit webhookReject, metric, failure bucket
    WR-->>GH: 401
  else unknown id or Worker has no Runtime Agents
    WR-->>GH: 404
  else valid
    WR->>WR: resolve Worker by Webhook ID, Runtime Agent = first Model, dedupe delivery id
    WR->>RC: Submit(caller webhook:gh-actions, message from payload)
    RC->>KAG: SendMessage returnImmediately
    KAG-->>RC: task submitted
    WR->>WR: audit invoke (actor webhook:gh-actions)
    WR-->>GH: 202 {invocationId, traceId}
  end
```

### 5.7 Egress call from a Runtime Agent through agentgateway

```mermaid
sequenceDiagram
  autonumber
  participant RA as Runtime Agent w-haiku-low
  participant SUB as kagent Substrate egress (EgressPolicy adc-gw-agent)
  participant AGW as agentgateway egress Gateway
  participant GH as api.github.com
  RA->>SUB: GET http://adc-egress.adc-egress.svc/c/github-ro/repos/acme/app/issues<br/>X-ADC-Agent-Key: kagent-credential-injected, traceparent
  SUB->>SUB: origin allowed? (only gateway origin) else deny
  SUB->>AGW: replace X-ADC-Agent-Key with agent token from Secret adc-gwt-agent
  AGW->>AGW: HTTPRoute conn github-ro, rule read: PathPrefix /c/github-ro/repos/acme/ + GET
  AGW->>AGW: apiKeyAuthentication: key in Secret selected by conn label github-ro?
  alt no route match (path or method)
    AGW-->>RA: 404 route not found (logged as denied)
  else key missing or Worker not attached to Connection
    AGW-->>RA: 401
  else allowed
    AGW->>AGW: remove X-ADC-Agent-Key, URLRewrite prefix to /, set Host
    AGW->>AGW: backend.auth inject Authorization Bearer from Secret (ESO-materialised Credential)
    AGW->>GH: GET https://api.github.com/repos/acme/app/issues (TLS, traceparent)
    GH-->>AGW: 200
    AGW-->>RA: 200 (access log: route, code, trace_id)
  end
```

The agent never sees the GitHub token (FR-094) nor any other agent's gateway token. Trace
continuity through the Substrate egress hop is **GAP-11**.

### 5.8 Permission-denied flows (UC-12)

```mermaid
sequenceDiagram
  autonumber
  actor U as user
  participant UI
  participant API
  participant PE as PolicyEngine
  participant OS as Object Store
  U->>UI: open Worker form
  UI->>API: GET /workers/w, GET /models
  API->>PE: AllowedActions per resource
  API-->>UI: resources + allowedActions (fable not attachable, prompt p locked)
  UI-->>U: fable greyed out, lock icon on p, flag checkboxes disabled
  U->>API: PUT /workers/w adds fable, removes p, sets adminEdit (crafted request)
  API->>OS: Mutate(Build)
  OS->>PE: AuthorizeChange(before, after)
  PE-->>OS: Denied [adminConnect Model/fable, adminRelate Prompt/p, flagsAdminOnly Worker/w]
  OS-->>API: ForbiddenError (nothing committed)
  API->>API: audit deny, adc_authz_denials_total per reason
  API-->>U: 403 problem+json with 3 violations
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
  participant SW as Secret Writer
  participant K8S as Kubernetes API
  participant ESO
  participant CTRL as Controller + adapter
  participant AGW as agentgateway
  participant KAG as kagent
  participant WR as Webhook Receiver
  A->>API: POST /credentials/c/value:rotate {regenerate true, overlapSeconds 86400} If-Match v3
  API->>API: AuthorizeAction(writeValue)
  API->>SW: Generate(c, expectedVersion 3, keepPrevious 24h)
  SW->>K8S: update canonical Secret (value, previous, previousUntil, value-version 4)
  opt remote store
    SW->>K8S: PushSecret reconciles, ESO pushes new value
  end
  API->>API: audit rotateValue v4 (no git commit)
  API-->>A: 200 meta v4 + one-time value + link to URL to config on the other end
  K8S-->>CTRL: Secret value-version changed
  CTRL->>K8S: annotate ExternalSecrets of c to force refresh (ASM-05)
  ESO->>K8S: update materialised Secrets in adc-agents and adc-egress
  K8S-->>AGW: Secret change, new injected credential
  K8S-->>KAG: Secret change, ModelConfig secretHash (GAP-07)
  K8S-->>WR: Secret informer update, accepts current + previous until expiry
  CTRL->>K8S: Credential.status lastRefreshed, dependents ok
```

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
  Note over GIT: Out-of-band git delete: ArgoCD prunes, but finalizer console.adc.dev/in-use keeps the CR<br/>until referrers are gone, status Deleting with reason InUse
```

