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
| **06 GAP-xx** | Runtime gap or unverified runtime behaviour, numbered canonically in `06-runtime-mapping.md` §10 (verification items V-xx in `06` §12; spikes SP-xx in `07` §6). Must be verified by spike before implementation of the dependent part. Former IDs of this document are mapped in §12. |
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
Secrets), `adc-runtime` (runtime namespace: kagent objects), `adc-egress` (agentgateway egress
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
     (stale version → 409 `conflict`, FR-034) early for fast failure.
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

* **Responsibilities (ADR-005; Credential fields per `05-data-model.md` §3.1):** for every
  Credential there is one **canonical Secret** `adc-cred-<credential-name>` in `adc-secrets`:
  * *console-managed value* (`spec.source.mode: console-managed`): C5 writes the canonical Secret
    directly (properties `value`, or `username`/`password` for `basic-auth`); when
    `spec.source.storeRef` is a remote store, C5 also writes an ESO `PushSecret` that pushes the
    Secret to `spec.source.remoteKey` (the provider holds the durable copy). When the store is the
    console's Kubernetes-backed store, the canonical Secret *is* the entry (see Issue I-12).
  * *external reference* (`spec.source.mode: external`, Q-6): C6 creates an ESO `ExternalSecret`
    that materialises the canonical Secret from `storeRef`/`remoteKey`; C5 never writes it and
    `Put` returns `ExternallyManagedError`.
  * Generation (FR-043): `spec.generation` (`bytes` ≥ 32 from `crypto/rand`, `encoding`
    hex|base64url); the old value is kept in property `previous` with `previousUntil` while
    `spec.rotation.overlapSeconds` > 0 (Q-13).
  * Read (reveal) and delete (FR-045).
  * The **git-side** effect of a value write (bump of `spec.valueVersion` and annotations
    `console.adc.dev/value-written-at|by`, commit verb `rotate`, `05-data-model.md` §3.1/§8.3) is
    performed by the API via the Object Store, not by C5.
* **Gateway tokens:** the same library is linked into `adc-controller`, where C7 uses it to write
  per-Runtime-Agent gateway tokens to secret/ESO (`<secrets.remoteKeyPrefix>gateway-tokens/<agent>`,
  canonical Secret in `adc-secrets` labelled `console.adc.dev/type=gateway-token`; `06` §2.4). These
  are system values: no Credential object, never revealed through the API.
* **Owned data:** canonical Secrets in `adc-secrets` (labels `console.adc.dev/credential=<name>`,
  annotation `console.adc.dev/value-version=<n>` mirroring `spec.valueVersion`, never the value
  in annotations), PushSecrets.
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
  * Credential materialisation: for `spec.source.mode: external` create the ExternalSecret into
    `adc-secrets`; watch canonical Secrets and, on value-version change, call
    `RuntimeAdapter.RefreshCredential` (rotation propagation, UC-14).
  * **In-use finalizer** `console.adc.dev/in-use` on Model, Connection, GitRepository, Prompt,
    Credential while referenced (defence for FR-031 against out-of-band git deletes).
  * Write `.status` of every console CRD (`05-data-model.md` §2.4): `observedGeneration`,
    `observedChangeId`, `runtimeSpecHash`, `sync`, `phase`, conditions `Synced`, `Valid`,
    `ReferencesResolved`, `RuntimeReconciled`, `Ready` (+ kind-specific, e.g. `SecretResolved`),
    per-Runtime-Agent entries for Worker (FR-075), `Credential.status.materializations` and
    `observedValueVersion`.
* **Owned data:** console CRD `.status`; finalizers; ExternalSecrets in `adc-secrets`.
* **Dependencies:** Kubernetes API, C7 (adapter), C13.
* **Deployment unit:** Deployment `adc-controller` (2 replicas, leader election via Lease
  `adc-controller`; only the leader reconciles; the admission webhook is served by all replicas).
* **Scaling/HA:** single active reconciler; `MaxConcurrentReconciles` 4 per kind; requeue with
  exponential backoff (5 ms → 5 min) per controller-runtime defaults.
* **Failure modes:** adapter returns retriable error → condition `RuntimeReconciled=False,
  reason=ApplyFailed`; non-retriable (`ErrUnsupported`, invalid mapping) → `Ready=False,
  reason=<code>` without retry storm; unresolved reference (out-of-band) → `ReferencesResolved=False`,
  previously applied runtime objects are **kept** (no destructive action on partial state).
* **Telemetry:** spans `adc.reconcile` (attrs `adc.kind`, `adc.name`, `adc.reconcile.result`);
  metrics `adc_reconcile_total{kind,result}`, `adc_reconcile_duration_seconds{kind}`,
  `adc_objects{kind,state}` (gauge), `adc_runtime_agents{state}` (gauge); controller-runtime
  default metrics; log fields `kind`, `name`, `generation`, `result`, `requeue_after`.

### 3.7 C7 Runtime Adapter — kagent implementation

Implements `RuntimeAdapter` (§4.2.8). Field-level output is specified in `06-runtime-mapping.md`;
the decisions needed for the interfaces are fixed here.

Sub-reconcilers (each idempotent, server-side apply with field manager `adc-runtime-adapter`,
ownership labels `app.kubernetes.io/managed-by=adc-runtime-adapter`,
`console.adc.dev/owner-kind`, `console.adc.dev/owner-name`, `console.adc.dev/runtime-agent` and
`console.adc.dev/adapter-version` exactly as in `06` §1.3). Object names, namespaces, header names,
ConfigMap keys and the egress URL scheme below are **summaries of `06-runtime-mapping.md`**, which
is authoritative for them:

| Sub-reconciler | Input | Output objects (runtime namespace `adc-runtime` unless noted) | Basis |
|---|---|---|---|
| **CredentialSync** | Credential | ESO `ExternalSecret` `adc-cred-<credential>` per consuming namespace (`adc-runtime` for inference keys, `adc-egress` for Connection credentials, `adc-system` for webhook shared secrets read by C11) reading `spec.source.storeRef`/`remoteKey`; created only where a consumer exists; reported in `status.materializations` | ADR-005, `05` §3.1, `06` §3.1 |
| **ModelSync** | Model | kagent `ModelConfig` `adc-model-<model>` (provider, `model`, `apiKeySecret`, `anthropic.baseUrl`, `anthropic.maxTokens` ← token limit; plus `adc-model-<model>-claude` when a Claude-family harness profile uses it); reasoning level → Model condition `SettingsApplied=False`, reason `ReasoningNotSupported`, and `status.unappliedSettings` (ADR-008) | `06` §3.2 |
| **PromptSync** | Prompt | ConfigMap `adc-prompt-<prompt>` (key `prompt`, label `kagent.dev/prompt-library: "true"`), generated **only while** at least one Worker with at least one Runtime Agent references the Prompt | ADR-007, `06` §3.3 |
| **ConnectionSync** (incl. GitRepository) | Connection / GitRepository | in `adc-egress`, per used origin `<o>`: `AgentgatewayBackend` `<c>-<o>` (static + TLS), `HTTPRoute` `<c>-<o>` with one named rule per path rule (path-prefix + method match, `URLRewrite`, header strip), access `AgentgatewayPolicy` `<c>-<o>-access` (`traffic.apiKeyAuthentication`, per-agent authz, below), credential `AgentgatewayPolicy` `<c>-<o>-<r>-cred` per rule with a binding (`backend.auth`); ExternalSecret `adc-gwkeys-<c>` | ADR-003, `06` §3.4–§3.5 |
| **WorkerSync** | WorkerDesired | per Runtime Agent `<a>` = `<worker>-<model>`: kagent `AgentTemplate` `<a>` (modelConfig ref, `promptTemplate.dataSources`, `systemPrompt` of `{{include}}` lines) and `Agent` `<a>` (`template.ref: <a>`, `harnessRef` from the Worker's harness profile, `egressPolicyRefs: [<a>-egress]` only if the Worker has outbound Connections/GitRepositories); per Worker: ConfigMap `adc-worker-<worker>` (inline text `inline-<i>`, `connections`, `git.<repo>[.<model>]`) | ADR-007, ADR-008, `06` §3.6, §5 |
| **GatewayToken** | Runtime Agents with egress | per Runtime Agent with at least one outbound Connection/GitRepository: 256-bit token written via the SecretWriter library (C5) to secret/ESO at `<secrets.remoteKeyPrefix>gateway-tokens/<a>`; ExternalSecret `<a>-gw-token` (`adc-runtime`); kagent `EgressPolicy` `<a>-egress` (single destination = egress gateway origin, header injection from `<a>-gw-token`); key `<a>` in ExternalSecret `adc-gwkeys-<c>` (`adc-egress`) for every attached `<c>` | ADR-003, `06` §2.4, §4 |
| **Status** | kagent `Agent.status.conditions` (`Accepted`, `EgressPoliciesApplied`, `ResolvedRefs`, `Compatible`, `Ready`), `ModelConfig.status`, ExternalSecret status, HTTPRoute `Accepted`/`ResolvedRefs` | `RuntimeStatus` returned to C6 | `06` §8 |

Key mapping decisions (fixed here because interfaces depend on them; details in `06`):

* **Egress addressing (ADR-003): path prefix per Connection origin on one gateway origin.**
  The egress Gateway `adc-egress` listens in-cluster on plain HTTP port 8080
  (`runtime.egressGateway.baseUrl`, default `http://adc-egress.adc-egress.svc.cluster.local:8080`,
  allowed by kagent for in-cluster origins). Every Connection origin is reached at
  `<baseUrl>/c/<connection>/<origin-name>/<path>` — always with the origin-name segment, also for
  single-origin Connections (`06` §2.3). The HTTPRoute rule rewrites the matched prefix
  (`URLRewrite ReplacePrefixMatch`/`ReplaceFullPath`) and sets the Host to the origin. Rationale:
  one origin ⇒ exactly one kagent EgressPolicy destination per Runtime Agent (kagent allows one
  credential binding per origin+header and requires an exact origin for authentication,
  research/kagent.md §4), no per-Connection DNS names.
* **Per-agent authorization:** the kagent EgressPolicy injects header `X-ADC-Gateway-Token`
  (`runtime.egressGateway.tokenHeader`; a custom header, so it never collides with the
  `Authorization` header that agentgateway injects for the origin). Each Connection origin's access
  policy `<c>-<o>-access` attaches `traffic.apiKeyAuthentication` with header location
  `X-ADC-Gateway-Token` and `secretRef` to `adc-gwkeys-<c>`, a Secret holding **one key per
  Runtime Agent allowed to use `<c>`**. A request with no or wrong token → 401; token of an agent
  whose Worker does not attach the Connection → 401. A `RequestHeaderModifier` filter removes
  `X-ADC-Gateway-Token` before forwarding upstream. Verification: **06 GAP-07/V-4, V-5** (key Secret
  layout, `sha256:` hashed keys; spike SP-01); fallback: CEL `authorization` on `apiKey` metadata.
* **Placeholder header:** kagent replaces an *existing* placeholder header (research §4); agent
  HTTP calls must send `X-ADC-Gateway-Token: kagent-credential-injected`. The generated system-prompt
  section `connections` instructs this (FR-102; MVP, same hack-level as clone instructions).
  Missing header ⇒ 401 at the gateway (fail-closed). **06 GAP-07/V-3** (is a header absent from the
  request added or only replaced?).
* **Prompt chain mapping:** one `dataSources` entry per *distinct* Prompt ConfigMap plus one for
  `adc-worker-<worker>`, alias = ConfigMap name; `systemPrompt` contains only
  `{{include "<configmap>/<key>"}}` lines separated by blank lines. Inline text is **never** written
  into `systemPrompt` directly (it would be interpreted as a Go template); included text is not
  re-rendered (research §5). Limit: `dataSources` MaxItems=20 ⇒ max **18** distinct Prompts per
  Worker (20 − 1 Worker ConfigMap − 1 reserve, `05` DM-INV-21), exposed as
  `Capabilities.MaxDistinctPromptRefs = 18` and validated by the API (runtime-neutral via
  capabilities).
* **Inference egress (FR-053):** inference is called by kagent with the key injected by kagent's
  own Substrate egress gateway from `ModelConfig.apiKeySecret` (research §3). Inference traffic
  does not traverse agentgateway in the MVP. **06 GAP-17**: whether the Model's `baseUrl` origin must
  additionally be granted in the agent's EgressPolicy.
* **Harness:** `harnessRef` = `runtime.kagent.harnessProfiles[<Worker harnessProfile>].harness`
  (default profile `default` → Harness `adc-kagent`, family `kagent`, rendered by the chart; the
  Claude-family harness rejects `maxTokens`, research §3, `06` GAP-02). Harness change ⇒
  delete+recreate the Agent (immutable `harnessRef`, `06` GAP-05).
* **Responsibilities summary:** translate; never call A2A (that is C10); never read git.
* **Owned data:** all objects labelled `managed-by=adc-runtime-adapter` in `adc-runtime`,
  `adc-egress` and `adc-system` (webhook-secret ExternalSecrets); gateway-token values in
  secret/ESO (written through C5).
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
    for the one cross-object rule that is admission-blocking: Runtime Agent name collisions
    (FR-072, `05` DM-INV-05) on Worker create/update. All other cross-object rules (incl.
    Helm-default Webhook-ID uniqueness, DM-INV-16) are checked by the API on save and re-checked by
    C6 (`Valid=False`), not at admission (`05` §2.5).
  * Restrict writers: a ValidatingAdmissionPolicy denies create/update/delete of console CRD
    objects (not `/status`) unless the requester is the ArgoCD application controller
    ServiceAccount or a break-glass group (`admission.allowedWriters`).
* **Not enforced at admission:** role/flag authorization (the requester is ArgoCD, the human
  author is unknown — §7.2); referential existence (sync ordering would cause spurious failures;
  handled by C6 `ReferencesResolved` + finalizers; see `05-data-model.md` §2.5).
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
  the callback payload is not trusted for content. **06 GAP-11:** kagent `config.push.allowHttp`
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
  8083 to the console namespace and the platform must not expose it publicly (**06 GAP-18**,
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
  Helm default ID, FR-096); select inbound Runtime Agent `<worker>-<targetModel>` where
  `targetModel` is the Worker's `connectionRefs[].inbound.targetModel`, defaulting to the first
  Model in `modelRefs` (Q-11, `05-data-model.md` AS-4/DM-INV-28); verify via `WebhookVerifier`
  configured from `Connection.spec.inbound.signature` (`hmac-sha256` or `header-token`, header,
  prefix; constant time; optional replay window, Q-12); enforce `inbound.payload.maxBodyBytes` (default 1 MiB, 413); per-source-IP failure rate limit
  (10 failures/min, NFR-005; in-memory token bucket — agentgateway ingress `rateLimit` adds a
  global limit); dedupe delivery IDs (e.g. `X-GitHub-Delivery`) in an LRU (10 min); submit async
  invocation via RuntimeClient with identity `webhook:<connection>`; respond `202` with
  invocation ID (FR-099).
* **Config reload (FR-100):** informers on Connection, GitRepository, Worker CRDs
  (`adc-objects`) and on the webhook shared-secret Secrets **materialised into `adc-system`** by
  C6/C7 (`Credential.status.materializations`, label-selected); no restart needed when git or
  secret/ESO changes.
* **Message construction:** per Connection, from `Connection.spec.inbound.payload` (`05` §3.3):
  one A2A text part = `payload.preamble`, then the headers listed in `payload.includeHeaders` as
  `Name: value` lines, then the raw body (≤ `payload.maxBodyBytes`, else 413) (`06` §6).
* **Duplicates:** a delivery id (`inbound.signature.deliveryIdHeader`) already seen within the LRU
  window is answered `202` with the original invocation id and no new invocation (outcome
  `duplicate`). The per-source rate limit counts **failed verifications only** (NFR-005).
* **Owned data:** in-memory replay/dedupe LRU and rate-limit buckets.
* **Dependencies:** Kubernetes API (read-only: console CRDs, label-selected Secrets in
  `adc-system`), C10, C14.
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
  `kagent/{{worker}}/{{model}}/`, Q-14).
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
| `*ConflictError` | `Ref, Expected, Actual Version` | Optimistic concurrency failure: stale `If-Match` version (FR-034) or internal retries exhausted | 409 `conflict` (body carries `currentVersion`) |
| `*NotReadyError` | `Ref, Reason` | Target Runtime Agent not `Ready` (FR-080) | 409 `runtimeAgentNotReady` |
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
| `*CSRFError` | — | Missing/invalid `X-CSRF-Token` on an unsafe browser request (NFR-008) | 403 `csrf` |
| `*AuditWriteError` | `Cause` | Audit event could not be written (C14) | 500 `internal` (reveal fails closed) |

Violated method preconditions that are caller input (e.g. GitOpsWriter paths outside `console/`,
RuntimeClient message > 1 MiB) return `*ValidationError`.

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
| AuthorizeChange | `before`/`after` from the **same snapshot** as `flags`; at least one non-nil; same Ref if both | Deterministic `Decision`; reasons sorted by (code, resource). A violated precondition (both nil, mismatched refs) yields `Allowed=false` (fail-safe deny), never a panic | none (pure); unresolvable target flags are treated as all-set (fail-safe) | pure, goroutine-safe | O(n associations), < 1 ms |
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

Commit message format (FR-131): **as specified in `05-data-model.md` §8.3** (subject
`<verb> <kind>/<name> by <idp-subject>`, trailers `Console-Actor`, `Console-Role`,
`Console-Change-Id`, `Console-Action`, `Console-Trace-Id`). `CommitMessage` therefore also
carries `Role`, `ChangeID` (UUIDv7, identical to the `console.adc.dev/change-id` annotation
written into every manifest of the mutation) and `Action`. Author/committer = the console bot
identity (`gitops.commitAuthor`), never the user's e-mail (privacy).

| Method | Preconditions | Postconditions | Errors | Idempotency | Concurrency | Timeout |
|---|---|---|---|---|---|---|
| Head | credentials valid | local ref updated | `UnavailableError{git}` | yes | — | 10 s |
| Commit | `Parent` = current local head; paths under `console/` (else `ValidationError`); YAML serialised canonically as defined in `05` §8.1 (keys in Go struct order, 2-space indent, no status, no managedFields) | remote branch head = new commit whose parent is `Parent`; returns its SHA | `ConflictError` (non-fast-forward: remote moved), `SecretLeakError` (any `KnownSecrets` value in raw, base64, base64url, hex or URL-encoded form found in any written file), `UnavailableError{git}` | **no** (a retry after an ambiguous push failure first fetches and checks whether a commit with identical tree + `Console-Trace-Id` already exists → treated as success) | caller (ObjectStore) holds the process mutex | 10 s |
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
    ChangeID           string // annotation console.adc.dev/change-id (written by console in the manifest)
    ObservedChangeID   string // status.observedChangeId (written by controller)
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
| Put | PolicyEngine allowed `writeValue` (or create); Credential `spec.source.mode=console-managed`; `len(value)` 1 B…64 KiB; value never logged | canonical Secret has `value` (and type-specific keys, e.g. `username`/`password` for basic-auth); `value-version` incremented; PushSecret applied if remote store configured | `ConflictError` (version mismatch), `ExternallyManagedError`, `ValidationError` (size/type), `UnavailableError{secretStore|kubernetes}` | yes for an identical replay: if the stored version is `expectedVersion+1` and the stored value is byte-equal to `value` (constant-time compare of the read-back Secret data), Put returns the current `ValueMeta` without a new version; otherwise a moved version → `ConflictError`. The API additionally de-duplicates via `Idempotency-Key` | optimistic via Secret `resourceVersion` + `value-version` annotation | 5 s (+ 30 s optional wait for PushSecret Ready, reported via `StoreSynced`) |
| Generate | as Put; Credential has `spec.generation.mode: random` | `spec.generation.bytes` (≥ 32) random bytes encoded per `spec.generation.encoding`; previous value moved to `previous` with expiry if `keepPrevious>0` | as Put | **no** (new random value each call) → API requires `Idempotency-Key` | as Put | 5 s |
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
    MaxDistinctPromptRefs int    // kagent: 18 (dataSources MaxItems=20 minus worker CM minus reserve; 05 DM-INV-21)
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
    HarnessProfile  string               // Worker spec.runtime.harnessProfile (FR-070), "" = "default"
    TemplateProfile string               // Worker spec.runtime.templateProfile, "" = "default"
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
    Reason     string             // machine code = console condition reason (05 §2.4.1, 06 §8), e.g. "RuntimeRejected", "ReasoningNotSupported"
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
| ApplyCredential | Credential `Valid` | ExternalSecrets `adc-cred-<name>` exist in each consuming namespace (`adc-runtime`, `adc-egress`, `adc-system`) where the Credential is referenced; unreferenced copies removed | retriable (`UnavailableError`), `RuntimeRejectedError` | yes (SSA) | leader-only; per-object serialised by controller-runtime work queue | 30 s |
| RefreshCredential | `spec.valueVersion` > `status.observedValueVersion` | all ExternalSecrets for the Credential annotated to force a refresh (ESO `force-sync` annotation, **ASM-05**); gateway/kagent pick up the Secret change (**06 GAP-20**: whether kagent EgressPolicy / ModelConfig re-read rotated Secrets without Agent restart — ModelConfig has `status.secretHash`, research §3, suggesting yes for models) | retriable | yes | as above | 30 s |
| ApplyModel | Model + inference Credential resolved | ModelConfig applied; condition `SettingsApplied=False`, reason `ReasoningNotSupported` (+ `unappliedSettings`) when reasoning ≠ none and unsupported | `UnsupportedError` (provider not mappable), retriable | yes | as above | 30 s |
| ApplyPrompt | — | ConfigMap applied | retriable | yes | as above | 30 s |
| ApplyConnection | all bound Credentials resolved | Backend(s), HTTPRoute, Policies applied; route `Accepted` reflected in status | `UnsupportedError` (e.g. injection method), retriable | yes | as above | 30 s |
| ApplyWorker | all refs resolved; `len(distinct prompts) ≤ MaxDistinctPromptRefs`; names valid | for each desired Runtime Agent: AgentTemplate + Agent + worker CM applied, and gateway token + EgressPolicy if it has outbound Connections/GitRepositories; Runtime Agents not in desired set deleted (FR-074) **in the same reconcile**; per-agent readiness returned | `UnsupportedError`, `RuntimeRejectedError` (non-retriable, surfaced), retriable | yes | as above; Agent recreate on harness change uses delete-then-create (brief unavailability, documented) | 60 s |
| Delete | console object being deleted (finalizer present) | all runtime objects for ref removed; `done=true` when gone | retriable | yes | as above | 60 s |
| RuntimeRef | name valid | e.g. `{Namespace: adc-runtime, Name: <agent>, Endpoint: <kagentA2ABase>/agents/adc-runtime/<agent>}` | — | yes | pure | — |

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
    Usage     *TokenUsage // if reported by runtime (06 GAP-21)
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
`StreamEvent.Type` (`thinking` vs `partial`) depends on what kagent emits (**06 GAP-16**); unknown
events are relayed as `status`.

| Method | Preconditions | Postconditions | Errors | Idempotency | Concurrency | Timeout |
|---|---|---|---|---|---|---|
| Invoke | target Ready; message ≤ 1 MiB (else `ValidationError`) | terminal `TaskResult` or error; spans carry task/context ids | `UnavailableError{runtime}`, `RuntimeRejectedError`, `TimeoutError` (default 300 s, FR-081; on timeout `Cancel` best effort) | **no** — never retried automatically | kagent: one active execution per Session (research §6) → concurrent calls with same `ContextID` return `RuntimeRejectedError{busy}` → API 409 `sessionBusy` | 300 s |
| Stream | as Invoke | channel yields events in `Seq` order, closed after `final`/`error`; first event within 30 s or `ErrStreamStalled` | as Invoke + stall | no | channel single consumer; ctx cancel closes HTTP stream (task may continue) | idle 60 s; total 30 min |
| Submit | as Invoke | task exists in runtime in state `submitted`/`working` | as Invoke | no (API idempotency key) | — | 10 s |
| Get | task belongs to `caller` principal in kagent (sessions owned by creator, research §6) | — | `NotFoundError`, `UnavailableError` | yes (1 retry) | — | 5 s |
| List | — | ≤ limit items, cursor | as Get (**06 GAP-22**: ListTasks filtering by agent/user) | yes | — | 5 s |
| Cancel | task non-terminal | task `canceled` eventually | `NotFoundError`, `RuntimeRejectedError{terminal}` | yes (cancel of canceled = success) | — | 5 s |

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
(else `*NotReadyError` → 409 `runtimeAgentNotReady`); postcondition audit `invoke` event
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
| Resource representation | `{kind, metadata, flags, spec, status, allowedActions}`. **`spec` is exactly the CRD `spec` defined in `05-data-model.md`** (JSON form), so the API adds no second schema; the API never returns secret values outside the reveal endpoint. `flags` is a convenience mirror of `spec.permissions`: in responses both are equal; in write requests flags are set via `flags` (omitted = kind default on create / unchanged on update); a request whose `spec.permissions` is present and differs from `flags` (or from the stored value when `flags` is omitted) is rejected with 422 `validation`. |
| Versioning / ETag | `ETag: "<git-blob-sha>"` on single-object GET and mutation responses (= `metadata.version`). Collection responses carry `X-ADC-Commit: <commit-sha>`. |
| Preconditions | `PUT`, `PATCH`, `DELETE`, `/flags` and Credential value writes on existing objects **require** `If-Match` (428 if absent; **409 `conflict`** with `currentVersion` on a stale version, FR-034). Create (`POST` collection) implicitly requires non-existence (409 `alreadyExists`). |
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
  warnings?: string[];                    // e.g. "ReasoningNotSupported" (mirrors condition reasons, 05 §2.4.1)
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

// Connection / GitRepository create or update may generate the inbound shared secret in the same commit:
export interface ConnectionWriteRequest<S> extends WriteRequest<S> {
  generateWebhookSecret?: { credentialName?: string; flags?: Flags };  // default name "<connection>-webhook"
}

export interface CredentialValueMeta {
  valueVersion: number; updatedAt: string; updatedBy: string;
  hasPrevious: boolean; previousUntil?: string; storeSynced: boolean;
  sourceMode: "console-managed" | "external";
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
                   conflict, preconditionRequired, validation, referenced,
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
        currentVersion: {type: string}   # 409 conflict (stale version)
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
| E6 | `PUT /api/v1/{kindPlural}/{name}` | full replace (metadata.description/labels, flags?, spec) | `AuthorizeChange(before, after)`: adminEdit (FR-014), flags (FR-010), adminConnect for added, adminRelate for changed/removed (FR-017–020) | 200 + `ETag` | 403, 404, 409 conflict, 428, 422, 503 |
| E7 | `PATCH /api/v1/{kindPlural}/{name}` | JSON Merge Patch (`application/merge-patch+json`) — same semantics as E6 after merge | as E6 | 200 | as E6 |
| E8 | `DELETE /api/v1/{kindPlural}/{name}` | delete | adminEdit; for Worker also adminRelate on all its associations (FR-021); referenceable kinds blocked if referenced (FR-031) | 202 (state `Deleting`) | 403, 404, 409 referenced/conflict, 428 |
| E9 | `GET /api/v1/{kindPlural}/{name}/referrers` | "used by" list | auth | 200 | 404 |
| E10 | `GET /api/v1/{kindPlural}/{name}/status` | lifecycle status only (cheap poll) | auth | 200 | 404 |
| E11 | `PUT /api/v1/{kindPlural}/{name}/flags` | change flags only (UC-11) | admin only (`flagsAdminOnly`) | 200 + `ETag` + `affectedWorkers` | 403, 409 conflict, 428 |
| E12 | `GET /api/v1/credentials/{name}/value` | value metadata (no value) | auth | 200 | 404 |
| E13 | `PUT /api/v1/credentials/{name}/value` | set value (managed) | `writeValue`: adminEdit unset or admin (FR-042/044) | 200 meta | 403, 409 externallyManaged/conflict, 428, 503 |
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

* Value endpoints use a **separate ETag** `"v<valueVersion>"` (`spec.valueVersion`), so a
  description edit and a rotation do not conflict with each other.
* Pre (all writes): Credential exists and is committed; `spec.source.mode = console-managed`
  (else 409 `externallyManaged`, UI offers E17); PolicyEngine `writeValue`.
* Order and post: (1) `SecretWriter.Put/Generate` writes the new value to secret/ESO;
  (2) one commit (verb `rotate`, `05-data-model.md` §8.3) bumps `spec.valueVersion` and the
  `value-written-at|by` annotations — the only git change of a value write (UC-14 step 2: "git
  changes only if the reference changes … version annotation to trigger refresh"); (3) audit
  `writeValue|generateValue|rotateValue` with `valueVersion` (never the value, FR-041); (4) after
  sync C6 forces refresh in every consumer namespace (§5.9). If step 2 fails, the response is
  503 `gitUnavailable` with `detail` "value stored, propagation pending"; consumers still receive
  the new value at their next `refreshInterval`, and a retry of the same request with the same
  `Idempotency-Key` only re-attempts the commit. The generated value is
  returned **once** in the E14/E15 response (UI-12); afterwards only via E16.
* Reveal pre: `revealValue` allowed; post: audit `revealValue` written **before** the response;
  failure to audit → 500, no value returned.
* Credential **create with value** (E4 on `credentials`): order is (1) validate+authorize,
  (2) `SecretWriter.Put/Generate` with `expectedVersion=0`, (3) commit the Credential manifest
  (`valueVersion: 1`),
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
  OS->>GIT: push commit "create worker/w by sub" (Console-Actor trailer, 05 §8.3)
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
  CTRL->>K8S: SSA worker CM, gateway-token ExternalSecrets, EgressPolicies, AgentTemplates + Agents w-haiku-low, w-haiku-high (06 §9)
  CTRL->>K8S: add agent keys to ExternalSecrets adc-gwkeys-<c> in adc-egress per Connection
  K8S-->>KAG: Agent objects
  KAG->>KAG: compile revision, start actors
  KAG->>K8S: Agent.status Ready
  K8S-->>AGW: key Secrets adc-gwkeys-<c> (apiKeyAuthentication secretRef)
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
  UI->>API: POST /api/v1/connections {inbound, generateWebhookSecret {credentialName}}
  API->>API: authorize create of Connection and Credential (admin), validate both
  API->>SW: Generate(cred, expectedVersion 0)
  SW->>K8S: create Secret adc-secrets/adc-cred-name (value, value-version 1)
  opt remote store configured
    SW->>K8S: apply PushSecret
    K8S-->>ESO: PushSecret
    ESO->>ESO: push value to secret/ESO provider
  end
  SW-->>API: value (in memory), meta
  API->>OS: Mutate: Credential manifest (reference only) + Connection manifest, KnownSecrets=[value]
  OS->>OS: secret scan of outgoing files (FR-132)
  OS->>GIT: push commit
  alt commit fails
    API->>SW: Delete(cred) compensation
    API-->>UI: 503 or 4xx, nothing committed (UC-2 5a)
  else commit ok
    API->>API: audit create + generateValue (valueVersion 1)
    API-->>UI: 201 Credential + one-time value
  end
  Note over UI,API: Credential and Connection are created in ONE commit with two files (05-data-model §8.3): the request is POST /api/v1/connections with generateWebhookSecret, steps above run inside that request
  API-->>UI: 201 Connection + Credential, webhook URL(s) (FR-097), one-time secret
  Note over CTRL,K8S: after sync, CTRL creates ExternalSecrets for consuming namespaces and the Receiver informer picks up the Connection
```

Design note: `POST /api/v1/connections` (and `/gitrepositories`) accepts the write-only request
field `generateWebhookSecret: {credentialName?: string, flags?: Flags}` (default name
`<connection>-webhook`); the API creates the generated Credential and the Connection in one
`Mutation` (two upserts, one commit) as required by `05-data-model.md` §8.3, and audits both
creations. Creating the Credential separately and referencing it via
`spec.inbound.sharedSecretRef` remains possible.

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
  RC->>KAG: POST /agents/adc-runtime/w-haiku-low SendMessage (A2A-Version 1.0, traceparent, Bearer console JWT)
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
    RC-->>API: StreamEvent (mapped, 06 GAP-16)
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
  alt push not possible (06 GAP-11)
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
    WR->>WR: resolve Worker by Webhook ID, Runtime Agent = worker-targetModel, dedupe delivery id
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
  participant GIT as GitOps repo + ArgoCD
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
  API->>GIT: commit "rotate credential/c by sub" (spec.valueVersion 4)
  API->>API: audit rotateValue v4
  API-->>A: 200 meta v4 + one-time value + link to URL to config on the other end
  GIT-->>K8S: ArgoCD syncs Credential (valueVersion 4)
  K8S-->>CTRL: Credential valueVersion 4 > observedValueVersion 3
  CTRL->>K8S: annotate ExternalSecrets of c to force refresh (ASM-05)
  ESO->>K8S: update materialised Secrets in adc-runtime and adc-egress
  K8S-->>AGW: Secret change, new injected credential
  K8S-->>KAG: Secret change, ModelConfig secretHash (06 GAP-20)
  K8S-->>WR: Secret informer update, accepts current + previous until expiry
  CTRL->>K8S: Credential.status observedValueVersion 4, materializations refreshed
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

---

## 6. Consistency model

### 6.1 Sources of truth and read-your-writes

| Data | Source of truth | Read path | Staleness bound |
|---|---|---|---|
| Object spec, flags, associations | GitOps repo branch head | API snapshot (C4) | ≤ fetch interval (30 s) or immediate after own write / push hook |
| Lifecycle state, conditions, Runtime Agent readiness | computed: git + ArgoCD Application + CRD `.status` | ClusterReader informers | seconds |
| Credential values | secret/ESO (canonical Secret) | SecretWriter | none (direct read) |
| Invocation state/results | runtime (kagent tasks) | RuntimeClient | none (direct read); push cache is an optimisation |
| Configuration | Helm values | process start | restart |

**Read-your-writes guarantee:** after a 2xx mutation response carrying `X-ADC-Commit: C`, any
subsequent read that sends `X-ADC-Min-Commit: C` observes the mutation (spec, flags, version)
on any replica, or fails with 503/504 after 2 s. The same replica guarantees it without the
header (snapshot advanced before responding). It does **not** guarantee cluster/runtime state:
that is surfaced as lifecycle state.

**Lifecycle-state algorithm** (FR-134, per object `o`, evaluated in order):

1. `o` absent in git snapshot but CR exists → `Deleting` (or `Error` with reason `InUse` if a
   console finalizer blocks deletion for > 5 min).
2. Manifest in git unparsable → `Error/InvalidManifest`.
3. Let `Cg` = last commit touching `o`'s file. If ArgoCD `SyncRevision` is not `Cg` and not a
   descendant of `Cg` (ancestry checked in the local clone) → `Committed` (ArgoCD has not seen
   it) — unless ArgoCD `OperationPhase=Running`, then `Syncing`.
4. ArgoCD has seen it but the CR is missing, the CR's `console.adc.dev/change-id` annotation ≠
   the change-id in git, or ArgoCD per-resource status is `OutOfSync` → `Syncing`; if the last
   ArgoCD operation for that revision `Failed`/`Error` → `Error` with ArgoCD's message.
5. CR change-id matches but `status.observedChangeId` ≠ change-id (controller not done) →
   `Syncing`; equal and `Ready` condition `Unknown` → `Synced`.
6. Conditions: `Ready=True` → `Ready`; Worker with some Runtime Agents Ready and some not →
   `Degraded`; `Ready=False` with non-retriable reason → `Error`; otherwise `Synced`.
7. Informer cache unsynced or stale > 60 s → `Unknown`.
8. `Committed` or `Syncing` for longer than `gitops.syncTimeout` (default 10 min, proposed) →
   `Error`, reason `SyncTimeout` (the state returns to normal once ArgoCD catches up).

This is the rule table of `05-data-model.md` §2.4 expressed as an algorithm. The change-id
annotation (UUIDv7 per mutation) is written by the API into every manifest it commits;
manifests edited out-of-band without a new change-id fall back to ArgoCD's per-resource sync
status (step 4).

### 6.2 Write concurrency and conflict handling

* **Object-level optimistic concurrency** (FR-034, Q-16): `If-Match` carries the git blob SHA of
  the object's manifest. Inside the commit transaction the precondition is checked against the
  **latest fetched tree**, not the request's snapshot: mismatch → 409 `conflict` with
  `currentVersion` (FR-034; 409 also when internal non-fast-forward retries are exhausted);
  the UI offers reload/diff (UI-14).
* **Cross-object invariants** (references exist, targets' adminConnect, Runtime Agent name
  collisions, webhook ID uniqueness, deletion-when-referenced, adminRelate) are re-validated by
  re-running `Build` (validation + PolicyEngine) on every tree the transaction tries to commit
  onto. Within one replica a mutex serialises transactions; across replicas (and against
  out-of-band pushes) git's non-fast-forward rejection forces a refetch and re-run. This makes
  console mutations **serialisable** with respect to each other.
* **Out-of-band commits** (humans pushing to the GitOps repo) are not authorised by the console
  (§7.6 threat T-07); they are validated by admission (C8) and surfaced via status. Branch
  protection should restrict pushes to the console bot (D-Q-04).
* **Credential values** have their own version (`valueVersion`) with optimistic concurrency on
  the canonical Secret; value and metadata are therefore independently versioned.

### 6.3 Drift detection and repair

| Drift | Detection | Repair |
|---|---|---|
| Console CR edited in cluster (kubectl) | ArgoCD OutOfSync; admission blocks non-ArgoCD writers (C8) | ArgoCD `selfHeal: true` on the `adc-objects` Application |
| Runtime object edited/deleted (Agent, ModelConfig, HTTPRoute, …) | controller watches on owned objects (`SetupWatches`) | re-apply via server-side apply (force) on next reconcile; periodic resync 10 min |
| Runtime object orphaned (no console source) | periodic sweep by label `managed-by=adc-runtime-adapter` + owner (`console.adc.dev/owner-kind`/`owner-name`) not found (`06` §1.4) | delete after 10 min grace |
| Canonical Secret orphaned | sweep (Secret without Credential CR, older than 10 min) | delete |
| Git snapshot behind remote | snapshot age metric; push hook | fetch |
| Runtime reality vs status (e.g. Agent crash) | kagent `Agent.status` conditions | status only; no console action |

### 6.4 Degraded-mode matrix

| Dependency down | Reads (UI/API) | Mutations | Invocations | Webhooks | Runtime Agents |
|---|---|---|---|---|---|
| Git server | served from last snapshot, header `X-ADC-Snapshot-Age`, banner | 503 `gitUnavailable` (no queueing) | unaffected | unaffected | unaffected |
| ArgoCD | normal; objects stay `Committed`, E28 shows "ArgoCD not reconciling since …" | succeed (git), not applied — **no direct-apply fallback** (would break the single source of truth) | unaffected | unaffected | unaffected |
| Kubernetes API (target) | specs OK, state `Unknown` | commit succeeds; Credential value ops 503 | likely fail (runtime unreachable) | 503 | runtime-dependent |
| secret/ESO provider | normal | Credential value ops 503; Credential create with value 503 (nothing committed) | unaffected until Secrets expire | unaffected (cached Secrets) | unaffected until refresh |
| IdP | existing sessions continue to expiry; new logins fail | as reads | as reads | unaffected | unaffected |
| kagent | normal, Runtime Agents `Unknown/Error` | succeed, runtime apply retried | 503 `runtimeUnavailable` | 503 + `Retry-After` | — |
| adc-controller | normal; objects stay `Synced` (not `Ready`) | succeed; admission webhook down ⇒ ArgoCD sync fails & retries | unaffected | unaffected | unaffected |
| adc-console | — | — | — | unaffected (NFR-031) | unaffected |
| OTel Collector | unaffected (exporters drop after bounded queue, metric `otelcol_exporter_send_failed`) | unaffected | unaffected | unaffected | unaffected |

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
* kagent-facing identity: console-minted short-lived JWT (§3.10).

### 7.2 Authorization enforcement points

| Point | What is enforced | Why here |
|---|---|---|
| API mutation pipeline (C2 → PolicyEngine) | Every row of the permission matrix: adminOnlyKind, adminEdit, adminConnect, adminRelate, flagsAdminOnly, credentialValue (FR-010…FR-023) | Only place where the human principal is known (FR-005). |
| API read path | Credential values excluded from all responses except E16; invocation visibility (D-Q-07) | FR-013, FR-016 |
| Commit transaction | Re-evaluation against latest tree (TOCTOU) | UC-7 7a |
| Admission (C8) | Structural invariants; only ArgoCD SA (and break-glass group) may write console CRs; collision check | Protects against out-of-band writers; cannot know the human author. |
| Kubernetes RBAC | Least-privilege SAs (§7.5); users have no direct RBAC on console CRDs, Secrets, kagent kinds | Prevents bypassing the console. |
| agentgateway egress | Deny-by-default routes; per-agent gateway token checked against the Connection's key Secret `adc-gwkeys-<c>`; credential injection | FR-091…FR-094, NFR-003 |
| kagent EgressPolicy | Runtime Agent can reach only the egress gateway origin (+ model per 06 GAP-17) | ADR-003 |
| Webhook Receiver | Shared-secret verification per Connection | FR-095, FR-098 |
| NetworkPolicies | kagent A2A port reachable only from `adc-system`; `/internal/*` and metrics ports not exposed via ingress; egress namespace reachable only from kagent runtime | Compensates unverified-signature trusted-proxy JWTs (06 GAP-18) |

### 7.3 Secrets handling

* Values live only in secret/ESO: canonical Secrets in `adc-secrets` (+ remote store via
  PushSecret), ESO-materialised copies in `adc-runtime` / `adc-egress` (ADR-005). Git holds the
  Credential CR (reference only) — enforced by CRD schema (no value field), admission policy, and
  the commit secret scan (FR-132).
* In-process: values are `[]byte`, zeroed after use where practical; never logged (slog
  `LogValuer` redaction for types `SecretValue`), never attached to spans, never in error
  messages; HTTP access logs exclude request bodies for `/credentials/*/value*` and `/webhooks/*`.
* Console's own secrets (all via ExternalSecret or pre-created Secret, never in values):
  target-cluster credential, GitOps git token, GitOps push-hook HMAC secret, cloud credential,
  OIDC client secret, session keyset, invocation/push signing key, admission webhook TLS.
* Browser: revealed values only in memory, masked by default, auto-hide after 30 s, copy-to-
  clipboard button; no localStorage/sessionStorage (NFR-001).

### 7.4 Gateway token lifecycle (ADR-003)

| Phase | Action |
|---|---|
| Create | On first reconcile of a Runtime Agent that has outbound Connections/GitRepositories: 32 random bytes written via the SecretWriter library to secret/ESO at `<secrets.remoteKeyPrefix>gateway-tokens/<agent>` (property `token`); ExternalSecret `<agent>-gw-token` (`adc-runtime`) materialises it; EgressPolicy `<agent>-egress` injects header `X-ADC-Gateway-Token` from it; key `<agent>` is added to ExternalSecret `adc-gwkeys-<c>` (`adc-egress`) for every attached Connection/GitRepository (`06` §2.4). Hashed `sha256:` keys if supported (06 GAP-07/V-5). |
| Attach/detach Connection | Add/remove key `<agent>` in `adc-gwkeys-<c>` only (token unchanged); effective after ESO refresh and gateway config push. |
| Rotate | Every `runtime.kagent.gatewayToken.rotationPeriod` (default 30 d) or on demand: write the new token to secret/ESO, then bump `force-sync` on `<agent>-gw-token` and every `adc-gwkeys-<c>` containing `<agent>`. A short window where gateway and agent disagree is possible (requests get 401 and are retried by the agent); a grace mechanism with two keys per agent is a hardening option (`gracePeriod`, default 10 min, keeps the previous token as key `<agent>.prev`). |
| Delete | Runtime Agent removed → delete ExternalSecret `<agent>-gw-token`, EgressPolicy `<agent>-egress`, its keys in `adc-gwkeys-*`, then the secret/ESO entry (finalizer `console.adc.dev/runtime-cleanup`, `06` §1.4). |
| Compromise response | Admin action "Revoke gateway tokens" for a Worker = immediate rotate with `gracePeriod: 0` (D-Q-14 API surface). |

### 7.5 Service accounts and RBAC (least privilege, NFR-006)

| SA | Namespace | Permissions |
|---|---|---|
| `adc-console` | `adc-system` | get/list/watch console CRDs (`adc-objects`); get/create/update/delete `secrets`, `pushsecrets` in `adc-secrets`; get/list/watch + patch (annotation only, enforced by VAP) ArgoCD `applications/adc-objects`; no access to runtime namespaces. |
| `adc-controller` | `adc-system` | update `*/status` and finalizers of console CRDs; full on kagent kinds, ConfigMaps, Secrets in `adc-runtime`; full on Gateway API + agentgateway kinds, Secrets in `adc-egress`; ExternalSecrets in `adc-runtime`, `adc-egress`, `adc-secrets` and (label `app.kubernetes.io/managed-by=adc-runtime-adapter`, enforced by VAP) `adc-system`; get/create/update/delete `secrets` and `pushsecrets` in `adc-secrets` for gateway tokens (label `console.adc.dev/type=gateway-token`, enforced by VAP); leases. |
| `adc-webhook-receiver` | `adc-system` | get/list/watch console CRDs; get/list/watch Secrets in `adc-system` with label `console.adc.dev/type=webhook-shared-secret` (label-selected informer). |
| ArgoCD app controller | `argocd` | write console CRDs in `adc-objects` only (AppProject `adc` restricts destinations and kinds to `console.adc.dev/*`). |

### 7.6 Threat model (STRIDE-lite)

| ID | Threat (category) | Asset / entry point | Mitigations | Residual |
|---|---|---|---|---|
| T-01 | User forges a crafted API request to attach adminConnect Model or edit protected association (E, T) | API | Server-side PolicyEngine on full before/after diff; re-check in commit transaction; 403 + audit + metric | Low |
| T-02 | Session theft / CSRF (S) | Browser session | `__Host-` cookie, HttpOnly, Secure, SameSite=Lax, CSRF header, short TTL, CSP `default-src 'self'` | Low |
| T-03 | Secret value leaks to git (I) | GitOps repo | No value fields in CRD; VAP; commit secret scan of known values; review of PushSecret direction | Low |
| T-04 | Secret value leaks via logs/traces (I) | Telemetry | Redaction hooks; no body logging on sensitive routes; collector `attributes/delete` + `transform` scrubbing processors; content capture truncated/off (FR-155) | Medium (agent-produced content may contain secrets the agent fetched) |
| T-05 | Runtime Agent exfiltrates data to arbitrary hosts (I) | Egress | kagent EgressPolicy allows only gateway origin; gateway deny-by-default routes per path/method | Medium (06 GAP-17 model origin; allowed APIs themselves can be abused, e.g. writing issues) |
| T-06 | Agent A uses Connection of Worker B (E) | agentgateway | Per-agent gateway token + per-Connection key Secret; token injected outside the agent; header stripped upstream | Medium until 06 GAP-07/V-4 verified; later Istio ambient `source.identity` |
| T-07 | Out-of-band git commit bypasses console authorization (E, R) | GitOps repo | Branch protection (only console bot may push, D-Q-04); admission structural checks; commit audit via git history; ArgoCD AppProject restrictions | Medium (git admins are de facto admins) |
| T-08 | Forged webhook triggers agent (S) | `/webhooks` | HMAC-SHA256 / token, constant time, replay window, dedupe, rate-limited failures, 1 MiB limit, no information leakage on 404 | Low |
| T-09 | Prompt injection via webhook payload (T, E) | Runtime Agent | Payload passed as data part, labelled untrusted in the generated system-prompt section; least-privilege egress limits blast radius | High inherent (LLM) — documented |
| T-10 | Forged identity to kagent A2A (S) | kagent :8083 | NetworkPolicy to `adc-system` only; short-lived console-signed JWT; platform must not expose 8083 (06 GAP-18) | Medium |
| T-11 | Forged push callback (S, T) | `/internal/a2a/push` | Signed push token per invocation; optional kagent Ed25519 JWT verification; result always re-read via GetTask; not routed by ingress | Low |
| T-12 | Elevation via the console's own credentials (E) | cluster/git/cloud creds | Separate SAs with least privilege; creds only via secret/ESO; no user-supplied kubeconfig paths | Low |
| T-13 | DoS: invocation flood / large prompts (D) | API, kagent | Per-principal rate limits, concurrency limits, size limits (1 MiB message, 256 KiB prompt), agentgateway ingress rate limits | Medium |
| T-14 | Repudiation of changes/reveals (R) | Audit | Audit events for all FR-160 actions, git trailer `Console-Actor`, trace ids, Loki retention ≥ 90 d (Q-18) | Low |
| T-15 | Admin role spoofing via IdP claim manipulation (S, E) | OIDC | Signature/iss/aud/nonce validation; groups claim name configured; admin group membership managed in IdP | Low |
| T-16 | Public reachability of EC2 kind cluster bypassing API Gateway (S) | MVP ingress | Security group allows 443 only; origin-verify header injected by API Gateway and required by the agentgateway ingress listener (D-Q-15) | Medium |

---

## 8. Observability design

### 8.1 Trace propagation path

```mermaid
flowchart LR
  B["Browser (optional OTel web)"] -->|traceparent| AGWI["agentgateway ingress span"]
  AGWI --> API["adc-console: HTTP server span → adc.invoke"]
  EXT["External webhook sender"] --> AGWI2["agentgateway ingress span"] --> WR["adc-webhook-receiver: adc.webhook.receive"]
  API -->|traceparent + baggage| KAG["kagent: invoke_agent → chat / execute_tool spans"]
  WR -->|traceparent + baggage| KAG
  KAG -->|traceparent (06 GAP-23 via Substrate egress)| AGWE["agentgateway egress: route span"]
  AGWE -->|traceparent| ORIG["External origin"]
  KAG -->|GenAI chat span| LLM["Inference endpoint"]
  API -. push callback, links to invocation trace .-> API
```

* W3C `tracecontext` + `baggage` everywhere (`OTEL_PROPAGATORS=tracecontext,baggage`; kagent
  supports baggage via env, research §7). Baggage keys set by the console:
  `adc.invocation_id`, `adc.worker`, `adc.model`, `adc.runtime_agent` (non-sensitive only).
* Async invocations: the push-callback span is a new trace **linked** (span link) to the
  original invocation span; the invocation id ties them together in logs.
* agentgateway ingress/egress tracing: `AgentgatewayPolicy.spec.frontend.tracing` targeting the
  Gateways, OTLP gRPC to the collector (research §7); `clientSampling` honours incoming parent.

### 8.2 Required span attributes

| Attribute | Set by | Value | Notes |
|---|---|---|---|
| `adc.worker` | console, receiver | Worker name | |
| `adc.model` | console, receiver | Model name | |
| `adc.runtime_agent` | console, receiver | `<worker>-<model>` | kagent spans carry the agent name (assumed `gen_ai.agent.name`, 06 GAP-24) |
| `adc.connection` | receiver (inbound); agentgateway route name `conn-<connection>` (egress) | Connection name | egress: derived from route name in collector `transform` |
| `adc.invocation_id` | console, receiver | `inv_…` (payload hash, not the signed token) | also baggage |
| `adc.invocation.mode` | console | sync / sync-streaming / async | |
| `adc.trigger` | console, receiver | console / api / webhook | |
| `enduser.pseudo_id` | console | `HMAC-SHA256(telemetry pepper, IdP subject)` truncated to 16 hex chars | user subject **hash**; never the raw subject in spans/metrics (audit logs carry the raw subject) |
| `a2a.task.id`, `gen_ai.conversation.id` | RuntimeClient; kagent | task id, context id | kagent emits these (research §7) |
| `adc.kind`, `adc.name`, `adc.commit.sha` | API mutations, controller | object ref, commit | |
| `adc.authz.allowed`, `adc.authz.reasons` | PolicyEngine span | bool, list | |
| `http.*`, `url.path`, `server.address` | all HTTP spans | semconv | `url.query` dropped |

### 8.3 Metrics (MVP list, FR-153)

| Metric | Type | Labels | Source |
|---|---|---|---|
| `adc_invocations_total` | counter | worker, runtime_agent, mode, outcome, trigger | C9/C11 |
| `adc_invocation_duration_seconds` | histogram | worker, runtime_agent, mode | C9 |
| `adc_invocation_ttfb_seconds` | histogram | runtime_agent | C9 (streaming) |
| `adc_invocations_inflight` | gauge | runtime_agent | C9 |
| `gen_ai.client.token.usage` (kagent) / `adc_tokens_total` | counter | model, runtime_agent, direction(in/out) | kagent GenAI metrics if emitted (06 GAP-21); else from A2A usage metadata |
| `agentgateway_*` request metrics | counter/histogram | route (→ connection), status | agentgateway `:15020/metrics` (research §7); `adc_egress_requests_total{connection,outcome}` via collector relabel (allowed = 2xx–4xx not 401/403/404-route; denied = 401/403/route-not-found) |
| `adc_webhook_requests_total` | counter | connection, outcome | C11 |
| `adc_authz_denials_total` | counter | kind, action, reason | C2 |
| `adc_gitops_commit_duration_seconds` | histogram | — | C4 (NFR-041) |
| `adc_gitops_commit_to_synced_seconds` | histogram | kind | C4 (NFR-042) |
| `adc_gitops_snapshot_age_seconds` | gauge | — | C4 |
| `adc_objects` | gauge | kind, state | C6 |
| `adc_runtime_agents` | gauge | state | C6 |
| `adc_reconcile_total` / `_duration_seconds` | counter / histogram | kind, result | C6 |
| `adc_secret_ops_total` | counter | op, outcome | C5 |
| `adc_credential_reveals_total` | counter | role | C2 |
| `adc_http_requests_total` / `_duration_seconds` | counter / histogram | route, method, code | C2, C11 |
| `adc_a2a_requests_total` / `_duration_seconds` | counter / histogram | method, outcome | C10 |
| `adc_audit_write_failures_total` | counter | — | C14 |

Cardinality rule: labels never contain IdP subjects, invocation ids, task ids or free text.
Worker/runtime_agent labels are bounded by the number of objects (≤ 500, NFR-040).

### 8.4 Log schema

#### 8.4.1 Operational logs (all console components; JSON, one line)

```json
{"ts":"2026-12-09T21:40:00.123Z","level":"info","service":"adc-console","component":"api",
 "msg":"mutation committed","trace_id":"4bf9…","span_id":"00f0…",
 "route":"/api/v1/workers/{name}","method":"PUT","status":200,"duration_ms":412,
 "subject_hash":"9f2c1a7d3b6e4f01","role":"user","kind":"Worker","name":"triage-bot",
 "commit_sha":"a1b2c3d","worker":"triage-bot","invocation_id":null}
```

Required fields: `ts`, `level`, `service`, `component`, `msg`, `trace_id`, `span_id`; contextual:
`worker`, `model`, `runtime_agent`, `connection`, `invocation_id`, `subject_hash`, `kind`, `name`,
`commit_sha`, `problem_code` (FR-152). Loki labels (low cardinality only): `service`,
`namespace`, `level`, `stream` (`app` | `audit` | `access`).

#### 8.4.2 Audit events

```json
{"ts":"…","level":"info","log.type":"audit","event_id":"01JF…","service":"adc-console",
 "actor":"<idp-subject>","actor_role":"admin","action":"revealValue","kind":"Credential",
 "name":"gh-actions-webhook","outcome":"success","reasons":[],"trace_id":"…",
 "commit_sha":null,"details":{"valueVersion":"4"}}
```

Collector routes `log.type=audit` to Loki stream `{stream="audit"}` (Q-18); retention ≥ 90 d.

### 8.5 Dashboards and alerts (MVP)

Dashboards (Grafana JSON shipped in the chart under `observability.dashboards.enabled`):

1. **Console overview:** request rate/error/latency per route, mutations by kind/outcome,
   authz denials by reason, sessions, GitOps commit latency and commit→synced latency, snapshot age,
   objects by state.
2. **Workers & invocations:** invocations by Worker/Runtime Agent/mode/outcome, latency
   percentiles, TTFB, inflight, token usage by Model, Runtime Agents by state; table of recent
   failed invocations with trace links.
3. **Egress & webhooks:** egress requests by Connection and outcome (allowed/denied), upstream
   status codes, webhook requests by Connection/outcome, verification failures.
4. **Controller:** reconcile rate/errors/duration, adapter apply errors by sub-reconciler,
   ExternalSecret sync failures.

Alerts (PrometheusRule-compatible, evaluated by the platform's ruler — Thanos Ruler assumed,
ASM-06):

| Alert | Expression (sketch) | Severity |
|---|---|---|
| `ADCApiErrorRateHigh` | 5xx ratio on `adc_http_requests_total` > 5 % for 10 m | warning |
| `ADCGitOpsUnavailable` | `increase(adc_gitops_commits_total{outcome="unavailable"}[5m]) > 0` or snapshot age > 300 s | critical |
| `ADCSyncLagHigh` | p95 `adc_gitops_commit_to_synced_seconds` > 120 s for 15 m (NFR-042) | warning |
| `ADCObjectsInError` | `adc_objects{state="Error"} > 0` for 15 m | warning |
| `ADCRuntimeAgentsNotReady` | `adc_runtime_agents{state!="Ready"} > 0` for 15 m | warning |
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

```yaml
# ---- Global -------------------------------------------------------------------
global:
  environment: dev                 # dev | mvp — selects ingress profile defaults
  imageRegistry: ghcr.io/<org>
  imagePullSecrets: []

namespaces:
  create: true
  system: adc-system               # console components
  objects: adc-objects             # console CRD instances (ArgoCD destination)
  secrets: adc-secrets             # canonical Credential Secrets
  runtime: adc-runtime              # kagent objects (Agents, ModelConfigs, EgressPolicies, prompt CMs)
  egress: adc-egress               # agentgateway egress objects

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
  path: console                    # console/<kind-plural>/<name>.yaml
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
    project: adc                   # AppProject restricting kinds to console.adc.dev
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
    a2aBaseURL: http://kagent-controller.kagent.svc:8083   # A2A at /agents/<ns>/<name> (research §6)
    authMode: trusted-proxy        # trusted-proxy | insecure (dev) — must match kagent config.server.auth.mode
    harnessProfiles:               # Worker spec.runtime.harnessProfile -> kagent Harness (05 I-6, 06 §3.6)
      default: {harness: adc-kagent, family: kagent}   # Harness rendered by this chart; kagent family supports maxTokens
      claude:  {harness: adc-claude, family: claude}   # optional; Claude family rejects maxTokens (research §3, 06 GAP-02)
    templateProfiles:              # Worker spec.runtime.templateProfile -> AgentTemplateSpec defaults merged by the adapter (06)
      default: {}
    gitBranchTemplate: "kagent/{{worker}}/{{model}}/"   # rw-branch prefix (inputs §9, Q-14, 05 I-7)
    push:
      enabled: true                # requires kagent config.push.allowHttp/allowPrivateNetworks (06 GAP-11)
      jwksURL: http://kagent-controller.kagent.svc:8083/.well-known/jwks.json   # optional callback signature check
    gatewayToken: {rotationPeriod: 720h, gracePeriod: 10m}
  egressGateway:                   # names/values authoritative in 06 §2
    create: true                   # create Gateway <name> in namespaces.egress
    name: adc-egress
    gatewayClassName: agentgateway
    listenerPort: 8080
    baseUrl: http://adc-egress.adc-egress.svc.cluster.local:8080   # agent-facing base URL (06 V-2)
    tokenHeader: X-ADC-Gateway-Token
    allowInsecureTLS: false        # permits Connection origins with tls.insecureSkipVerify (dev only, 05 §3.3)

# ---- Webhooks (inputs §5, FR-096) ----------------------------------------------
webhooks:
  defaultId: admin                 # default Webhook ID (kagent quickstart style)
  maxBodyBytes: 1048576
  replayWindow: 5m
  failureRateLimitPerMinute: 10
  receiver: {replicas: 2}

# ---- Endpoints (FR-141: internal/external URL incl. path) -----------------------
endpoints:
  external:
    url: https://console.example.dev/adc   # browser + webhook base; path prefix "/adc" honoured by all routes
  internal:
    url: http://adc-console.adc-system.svc:8080/adc   # used for kagent push callbacks
  webhookExternalURL: ""           # default: <external.url>/webhooks

# ---- Ingress (FR-143) ---------------------------------------------------------------
ingress:
  profile: cloudflare-tunnel       # cloudflare-tunnel (dev) | aws-apigw-agentgateway (mvp) | none
  gateway:                         # agentgateway ingress Gateway (both profiles)
    create: true
    name: adc-ingress
    namespace: adc-system
    listenerPort: 8443
    tls: {secretName: adc-ingress-tls}          # in-cluster TLS (dev tunnel may use HTTP)
    rateLimit: {requestsPerMinute: 600, webhookRequestsPerMinute: 120}
  cloudflareTunnel:
    enabled: true
    tunnelToken:
      externalSecret: {enabled: true, storeRef: {kind: ClusterSecretStore, name: platform-store}, remoteKey: adc/cloudflare-tunnel-token}
  awsApiGateway:
    originVerifyHeader: X-Origin-Verify          # injected by API Gateway, required by the ingress listener (T-16)
    originVerifySecret:
      externalSecret: {enabled: false, storeRef: {kind: ClusterSecretStore, name: platform-store}, remoteKey: adc/origin-verify}

# ---- secret/ESO for Credentials (ADR-005, Q-6) ----------------------------------
secrets:
  storeRef:                        # default spec.source.storeRef for new Credentials (05 §3.1)
    kind: ClusterSecretStore
    name: adc-store                # chart can create a Kubernetes-backed store over namespaces.secrets
    create: true
  remoteKeyPrefix: "adc/"          # console-managed remoteKey = <prefix>credentials/<name> (05 §3.1, see I-12)
  pushToRemote: false              # true when storeRef is a remote provider: canonical Secret is pushed via PushSecret (ADR-005)
  allowExternalReferences: true    # Credential spec.source.mode=external (Q-6)
  invocationSigningKey:
    externalSecret: {enabled: true, storeRef: {kind: ClusterSecretStore, name: platform-store}, remoteKey: adc/invocation-key}

# ---- Worker defaults (FR-070) -----------------------------------------------------
workers:
  defaults:
    invocationMode: sync           # written explicitly into new Workers (05 §3.6)
    harnessProfile: default        # pinned into new Workers on create (05 §3.6, DM-INV-27)

gitRepositories:
  cloneInstructionsTemplate: ""    # "" = built-in template (06 §5.2); per-GitRepository override in 05 §3.4

# ---- Limits (FR-142) -------------------------------------------------------------
limits:
  promptBytes: 65536
  renderedPromptBytes: 262144
  invocation: {syncTimeout: 300s, streamIdleTimeout: 60s, maxMessageBytes: 1048576, queueLimit: 100}
  rateLimits: {mutationsPerMinute: 20, invocationsPerMinute: 60}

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
  links:                           # UI deep links (UC-15, Q-21); {traceId},{worker},{runtimeAgent},{from},{to}
    trace: "https://grafana.example.dev/explore?…tempo…{traceId}"
    logs: "https://grafana.example.dev/explore?…loki…{runtimeAgent}…{from}…{to}"
    metrics: "https://grafana.example.dev/d/adc-workers?var-worker={worker}"
  agentgateway:
    configureTracing: true         # create frontend tracing/accessLog AgentgatewayPolicy on adc Gateways
  dashboards: {enabled: true}
  alerts: {enabled: true}

# ---- Component deployment ---------------------------------------------------------
console:    {replicas: 1, resources: {requests: {cpu: 100m, memory: 256Mi}, limits: {memory: 512Mi}}}
controller: {replicas: 2, resources: {requests: {cpu: 100m, memory: 256Mi}, limits: {memory: 512Mi}}}
admission:
  certManager: {enabled: false}    # else chart-generated self-signed CA (D-Q-11)
  allowedWriters:                 # spec writers; adc-controller may write status/finalizers only (05 §2.5)
    - system:serviceaccount:argocd:argocd-application-controller
    - system:serviceaccount:adc-system:adc-controller
  breakGlassGroup: "adc:break-glass"   # matches 05-data-model §2.5 policy
networkPolicies: {enabled: true}
```

### 9.2 Namespaces and placement

| Namespace | Contents | Written by |
|---|---|---|
| `adc-system` | adc-console, adc-controller, adc-webhook-receiver, ingress Gateway + routes, cloudflared (dev), console ExternalSecrets | Helm |
| `adc-objects` | Worker, Model, Connection, GitRepository, Prompt, Credential CRs | ArgoCD (from git); status by adc-controller |
| `adc-secrets` | canonical Credential Secrets, PushSecrets, ExternalSecrets for external Credentials | adc-console (C5), adc-controller |
| `adc-runtime` | kagent Agents, AgentTemplates, ModelConfigs, EgressPolicies, Harness profiles (Helm), prompt and worker ConfigMaps, ExternalSecrets (inference keys, gateway tokens) | adc-controller (C7) |
| `adc-egress` | egress Gateway, HTTPRoutes, AgentgatewayBackends, AgentgatewayPolicies, Connection-credential ExternalSecrets, gateway-key ExternalSecrets `adc-gwkeys-<c>` | Helm (Gateway) + adc-controller |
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
    CFD --> IGW["agentgateway ingress Gateway adc-ingress"]
    IGW -->|"/adc/webhooks/*"| WR["adc-webhook-receiver"]
    IGW -->|"/adc/*"| API["adc-console"]
    API --> KAG["kagent"]
    WR --> KAG
    KAG --> EGW["agentgateway egress Gateway adc-egress"]
    OTC["OTel Collector (DaemonSet)"]
    ARGO["ArgoCD"]
    ESO["ESO"]
  end
  KAG -->|inference, key injected by kagent| LLM["Inference endpoints"]
  EGW -->|HTTPS| EXT["GitHub API, ..."]
  ARGO -->|poll| GH
  OTC --> OBS["Loki / Thanos / Tempo (in-cluster or remote)"]
```

* cloudflared runs in-cluster (outbound-only tunnel), so the home machine opens no inbound ports.
* `endpoints.external.url` = the tunnel hostname + `/adc`; `endpoints.internal.url` = Service URL.
* kagent `authMode: insecure` permitted in dev only (chart refuses `insecure` when
  `global.environment=mvp`).

### 9.4 MVP topology (AWS API Gateway → agentgateway on EC2 kind)

```mermaid
flowchart LR
  USR["Users / GitHub webhooks"] -->|HTTPS custom domain| APIGW["AWS API Gateway (HTTP API)<br/>TLS, throttling, adds X-Origin-Verify"]
  APIGW -->|HTTPS to EC2 public endpoint, SG 443| EC2
  subgraph EC2["EC2 instance"]
    subgraph KIND["kind cluster (extraPortMappings 443 -> ingress NodePort)"]
      IGW["agentgateway ingress Gateway<br/>requires X-Origin-Verify, rate limits"]
      IGW -->|"/adc/webhooks/*"| WR["adc-webhook-receiver x2"]
      IGW -->|"/adc/*"| API["adc-console"]
      CTRL["adc-controller x2"]
      KAG["kagent + Runtime Agents"]
      EGW["agentgateway egress Gateway"]
      OTC["OTel Collector"]
      ARGO["ArgoCD"]
      ESO["ESO"]
    end
  end
  KAG --> EGW --> ORIG["External origins"]
  ESO -->|cloud credential via ExternalSecret| SM["secret/ESO provider"]
  OTC --> OBS["Loki / Thanos / Tempo"]
```

* API Gateway HTTP API with an HTTP proxy integration to the EC2 endpoint, path `/adc/{proxy+}`;
  streaming responses (SSE) through API Gateway are subject to its integration timeout
  (**ASM-09**: HTTP API integration timeout max 30 s would cut sync-streaming and long sync
  invocations — D-Q-15 evaluates a direct ALB/NLB path or WebSocket alternative for
  `/api/v1/**/invocations`).
* TLS: public TLS at API Gateway; API Gateway → EC2 over HTTPS with a certificate on the ingress
  Gateway (`ingress.gateway.tls`).
* Origin-verify header: API Gateway parameter mapping adds `X-Origin-Verify: <secret>`;
  the ingress Gateway rejects requests without it (AgentgatewayPolicy
  `traffic.apiKeyAuthentication` with header location, research §5) — protects against direct
  hits on the EC2 IP (T-16).
* The same agentgateway installation provides two Gateways: `adc-ingress` (public listener) and
  `adc-egress` (cluster-internal ClusterIP listener only).

### 9.5 Bootstrap order (UC-1)

1. Platform: kind, kagent (with `adc-runtime` watched, push settings), agentgateway, ArgoCD, ESO,
   OTel Collector, ClusterSecretStore(s), secret/ESO entries listed in §7.3.
2. `helm install adc` → CRDs, namespaces, RBAC, ExternalSecrets, Gateways, AppProject +
   Application, Deployments.
3. adc-console start-up checks (FR-144): values schema; required Secrets present (reports names);
   git clone and push permission check (dry-run: `git push --dry-run` of a no-op ref);
   IdP discovery; Kubernetes access; runtime CRDs present (controller). If the repo path is empty
   it commits `console/README.md` (UC-1 step 3).
4. Readiness true → admin logs in (role from group claim).

---

## 10. Open design questions and risks

### 10.1 Open design questions

| ID | Question | Proposal |
|---|---|---|
| D-Q-01 | Import kagent/agentgateway Go API types or apply unstructured objects? | Unstructured + local typed structs for the few fields used, to decouple from upstream module versions; contract tests against CRD schemas. |
| D-Q-02 | Egress addressing: path prefix on one gateway origin (chosen) vs per-Connection hostnames. | Path prefix `/c/<connection>/<origin-name>/` (`06` §2.3). Revisit with Istio ambient waypoint (agents call real hostnames). |
| D-Q-03 | Per-agent authz mechanism: apiKeyAuthentication with one key Secret per Connection, one key per Runtime Agent (chosen, `06` §2.4) vs `secretSelector` on labels vs CEL on apiKey metadata vs Istio ambient `source.identity`. | Spike 06 GAP-07/V-4 first; ambient later hardening (ADR-003). |
| D-Q-04 | GitOps repo branch protection: only the console bot may push to `gitops.branch`? | Yes for MVP; human edits via PR to a separate branch merged by admins (treated as admin actions). |
| D-Q-05 | Role changes mid-session (admin removed from group). | Session TTL 8 h / idle 1 h; optional re-check of group claim via refresh token later. |
| D-Q-06 | FR-086 async queueing without a store. | Implemented as specified by FR-086 (proposed): in-memory per-replica queue up to `limits.invocation.queueLimit`, lost on restart (documented). The alternative (429 for async too) is a product choice listed under Q-10. |
| D-Q-07 | Visibility of invocation results across users (not specified by inputs). | Owner + admins; webhook-triggered visible to all users. Requires impersonating the owner principal toward kagent (sessions owned by creator). |
| D-Q-08 | Idempotency-Key storage is per replica (no DB). | Acceptable for 1-replica MVP; with HA use consistent hashing on key at ingress or accept rare duplicates. |
| D-Q-09 | May API callers stream a `sync` Worker? | Yes (transport choice); Worker mode only drives the UI default (FR-084). |
| D-Q-10 | Should `generateWebhookSecret` also be offered when *editing* a Connection to add inbound later? | Yes, same field on PUT (two-file commit); otherwise regenerate via E15. |
| D-Q-11 | Admission webhook certificates: cert-manager dependency vs self-signed CA generated by chart. | Self-signed by default (no extra dependency), cert-manager optional. |
| D-Q-12 | Browser-side tracing. | Off in MVP; API creates root spans. |
| D-Q-13 | Sampling in MVP (ratio vs tail sampling). | Ratio 0.2 + always sample errors via collector tail sampling when moving beyond single collector. |
| D-Q-14 | API surface for gateway-token revocation and Runtime Agent restart. | `POST /api/v1/workers/{name}:revoke-gateway-tokens` (admin) — not in MVP list above. |
| D-Q-15 | AWS API Gateway timeouts vs streaming/long sync (ASM-09); origin protection of EC2. | Route invocation paths via an ALB/NLB (or API Gateway REST API with longer timeout/streaming if available); origin-verify header for all paths. |
| D-Q-16 | Audit stream separation in Loki: tenant header vs stream label. | Stream label `stream=audit` in one tenant (simplest); tenant split if retention differs. |
| D-Q-17 | Which harness for MVP? `kagent` harness supports `maxTokens`; `claude` harness rejects it (research §3). | Profile `default` → Harness `adc-kagent` (kagent family); with a Claude-family profile dropped settings are reported in `unappliedSettings` (`06` §3.2). |
| D-Q-18 | Model inference through agentgateway (AI backend) instead of kagent's direct injection. | Later; would give uniform egress telemetry and per-agent model authz. |

### 10.2 Risks

| ID | Risk | Impact | Likelihood | Mitigation |
|---|---|---|---|---|
| R-01 | 06 GAP-07 (V-3/V-4/V-5) fails: per-agent gateway authorization cannot be expressed as designed. | Weaker isolation between Workers (T-06). | Medium | Spike in week 1; fallbacks: CEL on apiKey, per-Worker gateway listener/port, Istio ambient. |
| R-02 | Agents do not reliably send the placeholder header / path-prefixed URLs from prompt instructions. | Egress calls fail (fail-closed) → poor UX. | High | Generated "egress usage" section with examples; later MCP tools per Connection (inputs §12) remove the dependency. |
| R-03 | kagent trusted-proxy accepts unverified JWTs; anyone reaching :8083 can impersonate. | Identity spoofing to kagent. | Medium | NetworkPolicy; do not expose kagent publicly; ServiceAccount TokenReview mode later (research §6). |
| R-04 | GitOps latency (commit → ArgoCD → controller → kagent) exceeds NFR-042 without refresh hook. | Slow feedback. | Medium | ArgoCD refresh annotation; GitHub push webhook to ArgoCD; UI progress states. |
| R-05 | kagent API churn (alpha, `v1alpha3`, Agent workspace added in 1.1). | Adapter breakage. | High | Adapter isolated (NFR-011); contract tests per kagent version; pin kagent version in platform. |
| R-06 | Prompt injection via webhook payloads or fetched content (T-09). | Agent misuse of allowed Connections. | High | Least-privilege Connections; rw only on own branch; audit/telemetry; human review of writes. |
| R-07 | No console DB: invocation history depends on kagent retention/ListTasks capabilities (06 GAP-22). | FR-083 partially unmet. | Medium | Telemetry (Tempo/Loki) as fallback history view. |
| R-08 | API Gateway integration timeouts break streaming in MVP (ASM-09). | sync-streaming unusable via public path. | Medium | D-Q-15. |
| R-09 | Secret rotation not picked up by kagent without restart (06 GAP-20). | Stale credentials until restart. | Medium | Adapter bumps an annotation to trigger Agent revision if needed (06-runtime-mapping). |
| R-10 | Single-replica console (NFR-030) is a SPOF for UI/API. | Downtime; agents and webhooks unaffected. | Low | Stateless design permits 2 replicas once D-Q-08 accepted. |

---

## 11. Issues found in input documents

Precedence applied: `00-inputs.md` > `02-spec.md` > `03-architecture-decisions.md`.

| ID | Issue | Documents | Resolution in this design | Status |
|---|---|---|---|---|
| I-01 | ADR-006 says the console forwards identity via `X-User-Id` in kagent `trusted-proxy` mode, but the research shows trusted-proxy **ignores** `X-User-Id` and reads an (unverified-signature) JWT; `X-User-Id` works only in `insecure` mode. | ADR-006 vs research/kagent.md §6 | Console sends a console-minted JWT (`sub` = IdP subject) in trusted-proxy mode; `X-User-Id` only in dev `insecure` mode (§3.10). ADR-006 should be amended. | RESOLVED — ADR-006 revised (console-minted JWT; `X-User-Id` only in dev `insecure` mode). Header/claims verification remains 06 GAP-18 / SP-05. |
| I-02 | FR-136/Q-15 propose committing Runtime-Adapter output manifests to the GitOps repo alongside console objects; ADR-001/ADR-002 state git contains **only** console kinds and the adapter applies runtime objects directly. | 02-spec FR-136/Q-15 vs ADR-001/002 | The spec explicitly defers this choice to the architecture documents ("defined in the architecture documents", proposed), so ADR-001 governs: only console kinds in git. Q-15 should be closed accordingly. | RESOLVED — FR-136, FR-074, UC-13, Q-15 updated in `02`; ADR-001 revised note. |
| I-03 | UC-2 step 5 / FR-041 give "an ExternalSecret manifest" in git as the example reference; ADR-005 puts the reference in the Credential CR and generates ExternalSecrets in runtime namespaces from the adapter (never via git). | 02-spec vs ADR-005 | Compatible ("e.g."); follow ADR-005. Spec example wording could be aligned. | RESOLVED — UC-2 step 5, FR-041, FR-132 now say "the Credential manifest". |
| I-04 | ADR-003 omits that kagent EgressPolicy credential injection **replaces an existing placeholder header** — the agent must send the header for the gateway token to be injected. | ADR-003 vs research/kagent.md §4 | Placeholder header `X-ADC-Gateway-Token` sent by agents per generated instructions (§3.7, 06 GAP-07/V-3, R-02). | RESOLVED — ADR-003 revised; header is `X-ADC-Gateway-Token` (`06` §2.4), §3.7 aligned. |
| I-05 | ADR-007 maps Prompts to keys in a ConfigMap and chains via `{{include}}`, but does not address (a) `dataSources` MaxItems=20 and (b) that `systemPrompt` is a Go template, so inline chain text placed directly into it would be template-evaluated. | ADR-007 vs research/kagent.md §2, §5 | One ConfigMap per Prompt + one per-Worker ConfigMap for inline/generated segments, all included via `{{include}}`; max 19 distinct Prompts per Worker exposed as an adapter capability (§3.7). | RESOLVED — ADR-007 revised; limit is **18** (`05` DM-INV-21, `06` §5.3); §3.7/§4.2.8 changed from 19 to 18. |
| I-06 | Glossary says agentgateway "terminates inbound traffic (webhooks)"; ADR-003 says "agentgateway terminates nothing inbound"; ADR-004 routes webhooks through agentgateway to the console receiver. | 01-glossary vs ADR-003/004 | Read ADR-003's sentence as referring to the egress Gateway only. Design: separate ingress Gateway (public, terminates inbound HTTP and forwards to receiver/API) and egress Gateway (in-cluster only). | RESOLVED — ADR-003 revised: "terminates nothing inbound" applies to the egress Gateway only. |
| I-07 | Inputs §9 / FR-110 fix the rw branch prefix as `kagent/<agent-name>/…`, a runtime name inside a console behaviour (NFR-010 runtime neutrality). | 00-inputs vs 02-spec NFR-010 | Inputs win: default prefix `kagent/{{worker}}/{{model}}/`, made configurable (`runtime.kagent.gitBranchTemplate`) so a different runtime can change it without object-model changes. | RESOLVED — no change needed; default kept, configurable. |
| I-08 | ADR-006 relies on push-notification callbacks to the console, but kagent defaults `config.push.allowHttp=false` and `allowPrivateNetworks=false`, which block an in-cluster HTTP callback. | ADR-006 vs research/kagent.md §6 | Platform must enable both (06 GAP-11); console falls back to polling `GetTask`. | RESOLVED (design) — ADR-006 revised with the push prerequisite and polling fallback; verification open as 06 GAP-11 / SP-04. |
| I-09 | FR-086 proposes queueing async invocations when the concurrency limit is reached, but FR-130 forbids any other persistent store. | 02-spec FR-086 vs FR-130 | Queue only in memory (lossy) or reject with 429 — D-Q-06 recommends 429 for MVP. | RESOLVED — aligned to FR-086 (proposed in-memory queue); the 429-only alternative is listed under Q-10 for the product owner (D-Q-06). |
| I-10 | FR-053 says inference Credentials are injected "by the runtime/gateway"; ADR-003 routes all external egress through agentgateway, but kagent injects model keys itself (Substrate egress gateway), so inference traffic does not traverse agentgateway. | 02-spec FR-053, ADR-003 vs research/kagent.md §3 | MVP uses kagent's own model-key injection; agentgateway handles Connection egress only; D-Q-18 for later unification; 06 GAP-17 on whether the model origin must be in the EgressPolicy. | RESOLVED — ADR-003 revised (inference via kagent, not agentgateway); model-origin question is 06 GAP-17 / SP-03. |
| I-11 | ADR-008 says the default Harness comes from Helm values; research shows the `claude` harness rejects `maxTokens`, so the Model "token limit" (inputs §4/§10) is only applicable with the `kagent` harness. | ADR-008 vs research/kagent.md §3 | Default harness profile maps to the kagent-family Harness `adc-kagent` (D-Q-17); with a Claude-family profile the adapter reports dropped settings in `unappliedSettings`. | RESOLVED — default profile `default` → Harness `adc-kagent` (kagent family); dropped settings reported as `unappliedSettings` / `ParameterNotSupportedByHarness` (`05` §3.2, `06` §3.2). |
| I-12 | (Coordination with `05-data-model.md`, not an input contradiction.) 05 fixes console-managed `remoteKey = <secrets.remoteKeyPrefix>credentials/<name>` (path-like). With the default Kubernetes-backed store (k8s Secret never saved to git) the entry is a Secret whose name cannot contain `/`. | 05 §3.1 vs ADR-005 MVP implementation | For the Kubernetes-backed store the SecretWriter maps `remoteKey` → canonical Secret `adc-cred-<name>` (store-specific key mapping) and the chart's store uses that mapping; for remote stores the PushSecret writes to `remoteKey` verbatim. To be confirmed jointly with 05. | OPEN — needs ESO verification of the Kubernetes-provider key mapping (06 V-1, I-06-8; spike SP-15). |

---

Issues raised against this document by `07` §8 (I-1…I-31) and resolved in this pass (precedence:
06 for generated runtime objects, 05 for CRD fields/invariants/GitOps layout, 02 for functional
behaviour incl. 409 on stale version, 04 for components/API/Helm keys):

| Ref | Change in this document | Status |
|---|---|---|
| 07 I-1 | Runtime namespace renamed `adc-agents` → `adc-runtime` everywhere. | RESOLVED |
| 07 I-2, I-3, I-5, I-24, I-30, I-31 | §3.7, §7.4, §7.5, §9 aligned with `06`: header `X-ADC-Gateway-Token`, gateway tokens in secret/ESO via SecretWriter (linked into `adc-controller`, RBAC added), ExternalSecrets `<a>-gw-token` / `adc-gwkeys-<c>`, EgressPolicy `<a>-egress` only for agents with egress, port 8080, URL `/c/<connection>/<origin>/<path>`, separate AgentTemplate, ConfigMap key `prompt`, alias = ConfigMap name, per-origin access policy, Prompt ConfigMaps only while referenced, ExternalSecret rights in `adc-system`. | RESOLVED |
| 07 I-4 | Max distinct Prompts 19 → 18. | RESOLVED |
| 07 I-6 | Stale `If-Match` → 409 `conflict` (FR-034); `412`/`preconditionFailed` removed. | RESOLVED |
| 07 I-7 | New typed error `*NotReadyError` → 409 `runtimeAgentNotReady`. | RESOLVED |
| 07 I-8 | Async queue kept as in FR-086 (proposed); decision stays with Q-10. | RESOLVED (proposed default) |
| 07 I-9 | Canonical YAML per `05` §8.1 (Go struct order). | RESOLVED |
| 07 I-10 | Connector IDs `<category>/<name>`, integer version (`05` §3.7); Helm keys `catalog.enabled` / `catalog.extraTemplatesConfigMap` kept (04 owns Helm keys; `05` updated). | RESOLVED |
| 07 I-11 | Webhook message built from `Connection.spec.inbound.payload` (`05`); Helm `webhooks.forwardHeaders` removed. | RESOLVED |
| 07 I-13 | Admission webhook enforces only DM-INV-05 (`05` §2.5). | RESOLVED |
| 07 I-14 | `flags` defined as mirror of `spec.permissions`; conflicting write → 422. | RESOLVED |
| 07 I-15 | Reasoning status = condition `SettingsApplied=False, ReasoningNotSupported` (`05`/`06`). | RESOLVED |
| 07 I-16 | Commit subjects use lowercase kind (`05` §8.3). | RESOLVED |
| 07 I-17, I-18, I-19 | Typed errors `*CSRFError`, `*AuditWriteError`, `*UnauthenticatedError{loginFailed}`; precondition violations → `*ValidationError` / fail-safe deny; `SecretWriter.Put` replay semantics defined. | RESOLVED |
| 07 I-20 | Commit secret scan also checks hex and URL-encoded forms. | RESOLVED |
| 07 I-21 | Webhook path `<externalPath>/webhooks/…` kept; `06` §6 aligned. | RESOLVED |
| 07 I-22 | Duplicate delivery → 202 with original invocation id; rate limit counts failures only. | RESOLVED (proposed) |
| 07 I-23 | Helm schema: 04 keys kept, `06` values adopted (`runtime.egressGateway.{name,listenerPort,baseUrl,tokenHeader,allowInsecureTLS}`, `harnessProfiles.<p>.{harness,family}`, `workers.defaults.harnessProfile`, `gitRepositories.cloneInstructionsTemplate`). | RESOLVED |
| 07 I-26 | GAP IDs moved to `06` (canonical); §12 maps former IDs. | RESOLVED |
| 07 I-29 | `Deleting`/`Unknown` added to FR-134 / Q-16 (`02`) and `05` §2.4. | RESOLVED |
| 08 I-6 | Sync timeout → `Error/SyncTimeout` added to §6.1 (proposed `gitops.syncTimeout`). | RESOLVED (proposed) |

## 12. Gaps and assumptions register

Runtime gaps are numbered **only** in `06-runtime-mapping.md` §10 (canonical GAP-xx list) and its
verification items §12 (V-xx); spikes are `07` §6 (SP-xx). This document refers to them as
"06 GAP-xx". Former IDs of this document map as follows:

| Former 04 ID | Topic | Canonical ID (06) | Spike (07) |
|---|---|---|---|
| GAP-01 | `apiKeyAuthentication` per route, key Secret layout, `sha256:` keys | GAP-07 (V-4, V-5) | SP-01 |
| GAP-02 | kagent placeholder-header replacement contract | GAP-07 (V-3) | SP-02 |
| GAP-03 | Model `baseUrl` origin with `egressPolicyRefs` | GAP-17 (V-13) | SP-03 |
| GAP-04 | kagent push callbacks to in-cluster HTTP | GAP-11 | SP-04 |
| GAP-05 | trusted-proxy JWT header/claims | GAP-18 (V-9, V-10) | SP-05 |
| GAP-06 | AWS SigV4 per Connection Credential | GAP-19 | SP-06 |
| GAP-07 | rotated Secrets picked up without restart | GAP-20 | SP-07 |
| GAP-08 | token usage exposure | GAP-21 | SP-08 |
| GAP-09 | A2A streaming event types (thinking vs text) | GAP-16 (V-8) | SP-09 |
| GAP-10 | `ListTasks` filtering/retention | GAP-22 | SP-10 |
| GAP-11 | trace propagation through Substrate egress | GAP-23 | SP-11 |
| GAP-12 | agent-name attribute on kagent spans | GAP-24 | SP-12 |
| GAP-13 | agentgateway tracing/access-log attribute names | GAP-25 | SP-13 |

Assumptions about external systems not covered by the research:

| ID | Statement | Needed for | Verification |
|---|---|---|---|
| ASM-01 | An A2A 1.0 Go client SDK may not exist/fit; hand-written client planned. | C10 | — |
| ASM-02 | ArgoCD `Application.status` exposes `sync.revision`, `sync.status`, `health.status`, `operationState.phase/message`, per-resource `resources[].status` (standard ArgoCD). | Lifecycle states | ArgoCD docs (not in research). |
| ASM-03 | ArgoCD honours annotation `argocd.argoproj.io/refresh` for on-demand refresh. | FR-133 | ArgoCD docs. |
| ASM-04 | ESO `PushSecret` supports deleting the remote entry on PushSecret deletion (`deletionPolicy: Delete`). | FR-045 | ESO docs. |
| ASM-05 | ESO `ExternalSecret` supports forced refresh via a `force-sync` annotation. | Rotation propagation | ESO docs. |
| ASM-06 | The platform evaluates alert rules (Thanos Ruler or equivalent) and provides Grafana. | Alerts/dashboards | Platform team. |
| ASM-07 | OTel Collector contrib build with `filelog`, `prometheus`, `k8sattributes`, `transform`, `routing` connector, `prometheusremotewrite`, `otlphttp`. | §8.6 | Collector distribution choice. |
| ASM-08 | Platform's kagent installation watches `adc-runtime` and runs in `trusted-proxy` mode for MVP. | Runtime | Platform team. |
| ASM-09 | AWS API Gateway HTTP API integration timeout (≈30 s) limits long-running sync/streaming invocations. | MVP ingress | AWS docs. |
