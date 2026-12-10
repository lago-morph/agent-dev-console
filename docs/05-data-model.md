# 05 — Console Data Model

Status: draft for review. Authoritative inputs: `00-inputs.md`. Terminology: `01-glossary.md`
(used exactly). Functional requirements: `02-spec.md` (FR/UC/Q IDs referenced below).
Architecture: `03-architecture-decisions.md` (ADR-001…ADR-010 followed). Runtime mapping of
every kind defined here: `06-runtime-mapping.md`. Components that read and write these kinds:
`04-detailed-design.md`.

This document defines the console's **own**, runtime-neutral object model (NFR-010): seven
console kinds (schema version `v1alpha1`) — Worker, Prompt, Model, Connection, GitRepository,
Endpoint, Credential —, the "contains" relations between them, their invariants, the storage
envelope, the GitOps repository layout and the versioning strategy. *Revised 2026-12-10 r2–r5
(`00` §14–§17):* the **Endpoint** kind is added (inbound; Connection is outbound only), the
Connector catalog is withdrawn, GitRepository is a thin shell over a Connection, the Worker
loses its invocation-mode and harness fields and gains Endpoint subscriptions, and the Model's
reasoning setting is the field `effort` (r3: only value `default`; r6: per-model choices from Helm). Removed items keep their IDs
and are marked "Withdrawn (2026-12-10 r<n>: reason)". Nothing in this document names a
kagent or agentgateway field; those appear only in `06-runtime-mapping.md`.

*Revised 2026-12-10 r6 (`00` §18, supersedes earlier rounds where they conflict):* (1) the
Model's `effort` is an enum validated against the effort choices that the Helm values list for
the selected model (`models.available[]`, §3.2.1); `default` is always allowed and sends
nothing; (2) the per-Model agentgateway LLM route is withdrawn entirely, including as a future
option; (3) per-kind defaults — the permission flags and other create-time defaults such as an
Endpoint's `internal`/`external` — come from the Helm values (`defaults.<kind>`, §2.2.1);
"admin-only creation" follows the configured `adminEdit` default, nothing is hard-coded and the
Endpoint kind has no special case; (4) no inline Credential creation (Credentials are created
as Credentials); (5) Prompt text ≤ 64 KiB and inbound payload ≤ 1 MiB are decided limits;
(6) webhook Endpoints are input-only and asynchronous (no result retrieval); open Endpoints
sharing one identity is accepted; (7) the proposed defaults A-01…A-13 of `09` are accepted
except where `00` §18 changes them — marked "(accepted 2026-12-10 r6)" below.

**Storage (ADR-001, rewritten 2026-12-10, `00` §13.11).** Each console object is stored as a
**ConfigMap** in the GitOps repo (envelope in §2.0); the console kind is carried in an
annotation and the spec is typed YAML in data key `spec.yaml`. The Go types in §3 are the
**logical schema**: they define the JSON Schema the console validates against, and the same
types serve any later storage backend (CRD, kro, Crossplane; §10.1). Kubebuilder markers on the
types express schema constraints (and would generate the CRD for the `crd` backend); for the
MVP `configmap` backend they are compiled into the per-kind JSON Schema. `+kubebuilder:object:root`,
`+kubebuilder:subresource:status`, `printcolumn` and `shortName` markers only matter for the
`crd` backend.

"(proposed)" marks a detail not decided by the inputs. Every proposed detail is listed in §11
with an ID (DM-Q-n).

---

## 1. Overview

### 1.1 Kinds

*Revised 2026-12-10 r6 (`00` §18.6):* the "Created by" and "Default flags" columns show the
**shipped chart defaults** of Helm `defaults.<kind>.permissions` (§2.2.1). Both are
installation configuration, not hard-coded: "admin only" means "the configured `adminEdit`
default is true" (DM-INV-07), so an installer who sets e.g. `defaults.endpoint.permissions.adminEdit:
false` lets users create Endpoints.

| Kind | Stored as (MVP `configmap` backend) | ConfigMap name | Created by (chart default) | Default flags (chart default, FR-011) |
|---|---|---|---|---|
| `Worker` | ConfigMap manifest in GitOps repo | `worker.<name>` | user, admin | all unset |
| `Prompt` | ConfigMap manifest in GitOps repo | `prompt.<name>` | user, admin | all unset |
| `Model` | ConfigMap manifest in GitOps repo | `model.<name>` | admin only (FR-012) | adminEdit |
| `Connection` | ConfigMap manifest in GitOps repo | `connection.<name>` | admin only | adminEdit |
| `GitRepository` | ConfigMap manifest in GitOps repo | `gitrepository.<name>` | admin only | adminEdit |
| `Endpoint` (new 2026-12-10 r2, `00` §14.1) | ConfigMap manifest in GitOps repo | `endpoint.<name>` | admin only (FR-012; like every adminEdit-default kind, `00` §18.6) | adminEdit (FR-011) |
| `Credential` | ConfigMap manifest in GitOps repo (reference only); value in secret/ESO | `credential.<name>` | admin only | adminEdit |
| Connector | **Withdrawn (2026-12-10 r2: no Connector catalog or templates; the Connection is the only object, `00` §14.2).** | — | — | — |
| Runtime Agent | **Not stored.** Derived from (Worker, Model); id `<worker-name>-<model-name>`; appears only in the Worker's status | — | — | — |
| Endpoint URL | **Not stored.** Derived from (Endpoint, Runtime Agent of a subscribed Worker, enabled side, Helm base URL) (§5) | — | — | — |
| (status of any kind) | Status ConfigMap in `adc-status`, written by the controller, **never in git** (§2.4) | same as the object | controller | — |

All console-object ConfigMaps live in one namespace, `adc-objects` (Helm `namespaces.objects`,
proposed), which ArgoCD syncs from the GitOps repo (`04-detailed-design.md` X3). Status
ConfigMaps live in `adc-status` (Helm `namespaces.status`, proposed), which ArgoCD does not
manage. Names are unique per kind (FR-030); the `<kind>.` prefix makes ConfigMap names unique
across kinds in the one namespace.

*Why a single namespace:* RBAC can be granted per namespace (only ArgoCD writes object
ConfigMaps; only the controller writes status ConfigMaps), ArgoCD Applications target a
namespace naturally, and a later multi-tenant design (per-team namespaces) can add namespaces
without changing the envelope.

*Revised 2026-12-10 r2–r5:* Connection is **outbound only** and Endpoint is **inbound only**
(`00` §14.1); a GitRepository is a **thin shell over a Connection** (`00` §14.3); Model names
are free-form, admin-chosen (`00` §16.1, examples `alpha`, `beta`); there is no Worker
invocation-mode field and no per-Worker harness (`00` §14.5, §16.3).

### 1.2 ER diagram

Every relation between console objects is a **"contains" relation** (`00` §13.5): the
containing object (left side) owns the list or reference in its own spec, and **its**
`adminRelate` flag governs changes to it. The contained object's flags do not govern the
relation, except that its `adminConnect` governs *adding* it (§1.3, §6).

```mermaid
erDiagram
    WORKER ||--o{ PROMPT_CHAIN_ITEM : "contains spec.systemPrompt[] (ordered)"
    PROMPT_CHAIN_ITEM }o--o| PROMPT : "promptRef (or inline text)"
    WORKER ||--o{ WORKER_MODEL_REF : "contains spec.modelRefs[] (unordered list)"
    WORKER_MODEL_REF }o--|| MODEL : "name"
    WORKER ||--o{ WORKER_CONNECTION_REF : "contains spec.connectionRefs[] (outbound)"
    WORKER_CONNECTION_REF }o--|| CONNECTION : "name"
    WORKER ||--o{ WORKER_GITREPOSITORY_REF : "contains spec.gitRepositoryRefs[]"
    WORKER_GITREPOSITORY_REF }o--|| GITREPOSITORY : "name"
    WORKER ||--o{ WORKER_ENDPOINT_REF : "contains spec.endpointRefs[] (subscriptions)"
    WORKER_ENDPOINT_REF }o--|| ENDPOINT : "name"
    WORKER ||--o{ RUNTIME_AGENT : "derived: one per Model (status only)"
    RUNTIME_AGENT }o--|| MODEL : "id <worker>-<model>"
    RUNTIME_AGENT ||--o{ ENDPOINT_URL : "derived: per subscribed Endpoint x enabled side"
    ENDPOINT_URL }o--|| ENDPOINT : "<base-url>/<endpoint>/<runtime-agent-id>"
    MODEL }o--|| CREDENTIAL : "contains spec.credentialRef (inference key)"
    CONNECTION ||--o{ EGRESS_ORIGIN : "spec.egress.origins[]"
    GITREPOSITORY ||--o{ EGRESS_ORIGIN : "spec.egress.origins[] (same type as Connection)"
    EGRESS_ORIGIN ||--o{ EGRESS_RULE : "rules[]"
    EGRESS_RULE }o--o| CREDENTIAL : "contains credentialBinding (per rule)"
    ENDPOINT }o--o| CREDENTIAL : "contains spec.credentialRef (webhook secret / bearer token; none for open)"

    WORKER {
        string name PK "<=40 chars"
        int maxConcurrentInvocations "optional, per Runtime Agent (Q-10)"
        bool adminEdit
        bool adminConnect
        bool adminRelate "governs its contained lists"
    }
    PROMPT {
        string name PK "<=63"
        string text "<=64 KiB"
    }
    MODEL {
        string name PK "<=22 chars, free-form (00 16.1)"
        enum provider "anthropic|openai (Helm models.available)"
        string modelId "from Helm models.available"
        enum effort "default + choices listed for the model in Helm (00 18.1)"
        int maxTokens
    }
    CONNECTION {
        string name PK "<=63"
    }
    GITREPOSITORY {
        string name PK "<=63"
        string url "remote URL; origin must be one of its egress origins"
    }
    ENDPOINT {
        string name PK "<=63, one URL path segment"
        enum type "open|webhook|bearer-token"
        bool internal "side flag"
        bool external "side flag (neither = disabled)"
    }
    CREDENTIAL {
        string name PK "<=63"
        enum type "api-key|bearer-token|basic-auth|webhook-shared-secret|generic"
        enum sourceType "managed|existing"
        string remoteRef "reference only, never the value"
    }
```

### 1.3 Contains relations (association types)

Associations are **"contains" relations** (`00` §13.5): they are always **stored on, and owned
by, the containing object** (FR-019). The table is the authoritative list; permission checks
(§6, DM-INV-11/12) are defined per row. "Governed by" names the flag that controls *changing
or removing* an existing entry; *adding* an entry additionally requires the contained
object's `adminConnect` to permit it.

| ID | Relation (container contains → contained) | Stored in | Attributes of the relation | Cardinality | Change/remove governed by |
|---|---|---|---|---|---|
| AS-1 | Worker contains Prompt (chain entry) | `Worker.spec.systemPrompt[].promptRef` | position in chain | 0..n entries, same Prompt may repeat (FR-064) | Worker `adminRelate` |
| AS-2 | Worker contains inline text (chain entry) | `Worker.spec.systemPrompt[].text` | position | 0..n; not a relation to another object (inline text is part of the Worker's spec, owned by the Worker) | Worker `adminEdit` (text content of an existing item); Worker `adminRelate` (chain composition: adding, removing or moving the item, §6) |
| AS-3 | Worker contains Model | `Worker.spec.modelRefs[]` | — (*revised 2026-12-10 r3/r4:* order carries no meaning; the former "first = default inbound target" attribute is withdrawn, no fan-out and no inbound target, `00` §15.1) | 0..n, unique | Worker `adminRelate` |
| AS-4 | Worker contains Connection | `Worker.spec.connectionRefs[]` | — (*revised 2026-12-10 r2:* the `outbound`/`inbound` use flags and the inbound target Model are withdrawn; a Connection is outbound only, `00` §14.1) | 0..n, unique | Worker `adminRelate` |
| AS-5 | Worker contains GitRepository | `Worker.spec.gitRepositoryRefs[]` | — | 0..n, unique | Worker `adminRelate` |
| AS-6 | Model contains Credential | `Model.spec.credentialRef` | — | exactly 1 | Model `adminRelate` |
| AS-7 | Connection contains Credential (egress binding) | `Connection.spec.egress.origins[].rules[].credentialBinding` | injection (header/query, name, format, encoding) | 0..1 per rule | Connection `adminRelate` |
| AS-8 | Connection contains Credential (webhook shared secret) | **Withdrawn (2026-12-10 r2: inbound configuration moved to Endpoint, `00` §14.1; see AS-12).** | — | — | — |
| AS-9 | GitRepository contains Credential (egress binding) | `GitRepository.spec.egress.origins[].rules[].credentialBinding` (*revised 2026-12-10 r2:* exactly as AS-7; the former top-level `credentialRef`, `extraRules` and `inbound.sharedSecretRef` are withdrawn, `00` §14.3) | injection (as AS-7) | 0..1 per rule | GitRepository `adminRelate` |
| AS-10 | Connection/GitRepository → Connector | **Withdrawn (2026-12-10 r2: no Connector catalog, `00` §14.2).** | — | — | — |
| AS-11 | Worker contains Endpoint (subscription) (new 2026-12-10 r2) | `Worker.spec.endpointRefs[]` | — | 0..n, unique (FR-177) | Worker `adminRelate`; adding governed by the Endpoint's `adminConnect` |
| AS-12 | Endpoint contains Credential (new 2026-12-10 r2) | `Endpoint.spec.credentialRef` | — | exactly 1 for `webhook` / `bearer-token`, 0 for `open` (FR-173) | Endpoint `adminRelate` (FR-184) |

Consequence (follows from `00` §13.5: the flag is owned by containers; FR-018): `adminRelate`
has an effect only on kinds that contain something (Worker, Model, Connection, GitRepository,
Endpoint). On Prompt and Credential, which contain nothing, it is stored but has no effect
(`00` §3's Credential example is superseded accordingly, `00` §3 note); the UI shows the
checkbox disabled with a hint (decided, `00` §14.6; DM-Q-12 closed).

---

## 2. Common conventions

### 2.0 Storage envelope (ConfigMap, MVP `configmap` backend)

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: <kind-lowercase>.<object-name>        # e.g. worker.review
  namespace: adc-objects                      # Helm namespaces.objects
  labels:
    console.adc.dev/managed: "true"           # selector for informers, VAP and backups
    console.adc.dev/kind: <kind-lowercase>    # worker|prompt|model|connection|gitrepository|endpoint|credential
    console.adc.dev/name: <object-name>       # the console name (DNS label)
  annotations:
    console.adc.dev/kind: <Kind>              # Worker|Prompt|Model|Connection|GitRepository|Endpoint|Credential (00 §13.11)
    console.adc.dev/schema-version: v1alpha1  # version of the kind's JSON Schema
    argocd.argoproj.io/sync-wave: "<n>"       # per kind, §8.1
    console.adc.dev/created-by: ...           # audit annotations, §2.1
data:
  spec.yaml: |                                # the only data key: the kind's spec as typed YAML
    description: ...
    permissions: {...}
    ...
```

| Envelope item | Rule | Enforced by |
|---|---|---|
| ConfigMap name | `<kind-lowercase>.<object-name>`; the part after the first `.` equals label `console.adc.dev/name` | console API; VAP (§2.5); controller (`Valid=False, EnvelopeInvalid`) |
| Annotation `console.adc.dev/kind` | One of the seven kinds; immutable; agrees with label `console.adc.dev/kind` and the name prefix | same |
| Annotation `console.adc.dev/schema-version` | A version the running console supports for that kind (§10) | same |
| Label `console.adc.dev/managed: "true"` | Required on every ConfigMap in `adc-objects`; ConfigMaps without it are rejected by the VAP | VAP |
| `data` | Exactly one key, `spec.yaml`; no `binaryData` | console API; VAP |
| `spec.yaml` content | Valid against the JSON Schema for (kind, schema-version) generated from the Go type `<Kind>Spec` in §3 | console API (authoritative); controller; optional validating webhook (§2.5) |

*Why the kind is an annotation and also a label:* the annotation is the authoritative carrier
required by `00` §13.11; the label duplicates it (lowercase) because only labels can be used
in list/watch selectors. Both must agree.

*Why `spec.yaml` as one typed YAML document* rather than one data key per field: it keeps the
logical object identical across backends (the same YAML becomes `.spec` of a CR in the `crd`
backend, §10.3), allows nested structures (rules, chains) and lets one JSON Schema validate the
whole spec. Canonical serialisation rules (§8.1) keep git diffs minimal.

### 2.1 Common metadata

Every console object carries:

| Item | Location | Written by | Notes |
|---|---|---|---|
| object name | label `console.adc.dev/name` (and ConfigMap name suffix) | creator | DNS label, immutable (FR-030, FR-032; DM-INV-01..04). |
| `metadata.namespace` | metadata | console | Always `adc-objects` (Helm value). |
| `metadata.labels` | metadata | user/admin | Free labels (FR-033, proposed). Keys under `console.adc.dev/` are reserved for the console. |
| `console.adc.dev/created-by` | annotation | console API | IdP subject of the creator. |
| `console.adc.dev/created-at` | annotation | console API | RFC 3339 UTC. |
| `console.adc.dev/last-modified-by` | annotation | console API | IdP subject of the last modifier. |
| `console.adc.dev/last-modified-at` | annotation | console API | RFC 3339 UTC. |
| `console.adc.dev/change-id` | annotation | console API | UUIDv7 generated per console mutation; identical in the commit trailer (§8.3). Lets the controller and the API correlate "this cluster object reflects that commit" without knowing the commit SHA inside the file (§2.4). |
| `spec.description` | `spec.yaml` | editor | Optional, ≤ 1024 chars (FR-033). |
| `spec.permissions` | `spec.yaml` | **admin only** | The three permission flags (§2.2). |
| status | status ConfigMap `adc-status/<kind>.<name>`, key `status.yaml` | console controller only | §2.4. Never in git. |

The audit annotations are a fast read path for the UI ("last change: who/when"). They are
written by the console API only; **git history (commit trailers, §8.3) is authoritative**
(FR-162), because an out-of-band git edit could set any annotation. If annotation and git
history disagree, the UI shows git history and the controller raises condition
`AuditAnnotationsMismatch` (informational, proposed).

### 2.2 Permission flags: stored in `spec.permissions`

```go
// Permissions holds the three per-resource permission flags (FR-010).
// Only an admin may change them (FR-010, DM-INV-10). Kind-specific defaults come from
// the Helm values (defaults.<kind>.permissions, §2.2.1; 00 §18.6) and are applied by the
// console API on create. Revised 2026-12-10 r6: no per-kind default is hard-coded in the
// schema (the former +kubebuilder:default markers on the permissions field are withdrawn).
type Permissions struct {
    // +optional
    AdminEdit *bool `json:"adminEdit,omitempty"`
    // +optional
    AdminConnect *bool `json:"adminConnect,omitempty"`
    // +optional
    AdminRelate *bool `json:"adminRelate,omitempty"`
}
```

*Revised 2026-12-10 r6 (`00` §18.6):* per-kind defaults are **installation configuration**
(§2.2.1), not schema markers. The console API fills them in on create and **always writes all
three flags explicitly**, so a later change of the Helm defaults never changes the meaning of
an object created through the console. A manifest that lacks a flag (only possible through an
out-of-band git edit) is read with the currently configured default for its kind and the
controller reports the informational condition `Valid=True, PermissionsDefaulted` (proposed,
DM-Q-23).

**Decision: inside `spec.yaml`, not annotations.** Justification:

1. **Schema, defaults and validation.** A typed `spec.permissions` gets JSON Schema typing (a
   string annotation `"ture"` would silently mean "unset"), and the configured per-kind
   defaults (§2.2.1) implement FR-011 even for manifests written out-of-band (applied by the
   console and controller on read).
2. **They are part of the desired state.** Flags are configuration that an admin "saves";
   they must appear in the git diff of the commit that changed them (UC-11 step 3) and be
   restored by ArgoCD self-heal. Annotations are conventionally metadata about an object,
   not its configuration.
3. **Runtime neutrality.** Flags have no runtime effect; the controller treats a
   `spec.yaml` change caused only by a flag change as a no-op (it compares a hash of the
   runtime-relevant spec, §2.4), so the usual argument for annotations (avoid reconcile
   churn) does not apply.

**Who may change them, and where it is enforced** (defence in depth, FR-005):

| Layer | What it enforces | Limitation |
|---|---|---|
| L1 Console API (PolicyEngine, `04` C3) | Primary control. Any request by a user whose `spec.permissions` differs from the stored value (after defaulting) is rejected with `403 flagsAdminOnly` (FR-010, FR-023). | — |
| L2 GitOps repo protection | Branch protection: only the console's git identity may push to the console path; required status check "console-actor" (optional CI job) rejects commits whose trailers lack `Console-Actor`/`Console-Role: admin` when `spec.permissions` changed (proposed, DM-Q-1). | Depends on the git server; configured by the platform admin. |
| L3 Admission (ValidatingAdmissionPolicy, CEL) | Only the ArgoCD application-controller ServiceAccount, the console controller ServiceAccount (finalizers only) and a break-glass group may create/update/delete ConfigMaps in `adc-objects` (§2.5). Blocks `kubectl edit` bypassing git. | **Cannot** check the human user's role: the applier is ArgoCD, which carries no end-user identity. User-level authorization of flags is therefore impossible at admission; it is enforced at L1 (and L2). |
| L4 Schema (JSON Schema) | None for flags (the schema cannot see the requester). | — |

### 2.2.1 Per-kind defaults from the Helm values (new 2026-12-10 r6)

`00` §18.6: the Helm values specify defaults for **each kind**, including the three permission
flags; the chart ships sensible defaults, so installers change only what they care about.
Proposed key structure (`04` §9.1 owns the Helm schema; key names proposed, I-29):

```yaml
defaults:                       # one entry per console kind; key = lowercase kind (envelope label)
  worker:
    permissions: {adminEdit: false, adminConnect: false, adminRelate: false}
  prompt:
    permissions: {adminEdit: false, adminConnect: false, adminRelate: false}
  model:
    permissions: {adminEdit: true,  adminConnect: false, adminRelate: false}
    effort: default             # preselected in the effort dropdown (must be allowed for the model)
  connection:
    permissions: {adminEdit: true,  adminConnect: false, adminRelate: false}
  gitrepository:
    permissions: {adminEdit: true,  adminConnect: false, adminRelate: false}
    cloneInstructions: {directory: "/tmp/repos/{{.Name}}"}   # DM-Q-8
  credential:
    permissions: {adminEdit: true,  adminConnect: false, adminRelate: false}
    rotation: {refreshInterval: 1h, overlapSeconds: 0}
    generation: {bytes: 32, encoding: hex}                   # used when an admin chooses "generate"
  endpoint:
    permissions: {adminEdit: true,  adminConnect: false, adminRelate: false}
    internal: true              # side flags preselected on create (A-11 (b), accepted 2026-12-10 r6)
    external: false
    webhook:
      signature: {algorithm: hmac-sha256, header: X-Hub-Signature-256, prefix: "sha256="}
      payload: {maxBodyBytes: 1048576}
```

Rules:

* **Shipped chart defaults** (`00` §18.6): `adminEdit: true` for Model, Connection,
  GitRepository, Credential and Endpoint; `false` for Worker and Prompt; `adminConnect` and
  `adminRelate` `false` for every kind. They are defaults, not constants.
* **Admin-only creation is derived** (DM-INV-07): a kind whose configured
  `defaults.<kind>.permissions.adminEdit` is `true` can be created only by an admin. No kind is
  special-cased — in particular Endpoint is treated like every other kind whose default is
  adminEdit (`00` §18.6), and an installer may let users create e.g. Endpoints or Credentials by
  setting that default to `false`.
* **Users create with the configured defaults** (DM-INV-10): on create by a user the resulting
  flags must equal `defaults.<kind>.permissions`; an admin may choose other values.
* **Other per-kind defaults** (side flags of an Endpoint, preselected effort, Credential
  rotation/generation settings, webhook signature settings, clone directory) prefill the
  create form and are written **explicitly** into `spec.yaml` on create; the schema keeps only
  kind-independent defaults (e.g. enum defaults that are not installation policy). The list
  is extensible: any later per-kind default goes under `defaults.<kind>`.
* **Validation of the values** (console start-up and `helm template` schema): every key under
  `defaults` names a console kind; `permissions.*` are booleans; other entries must validate
  against the kind's JSON Schema fragment (e.g. `defaults.model.effort` is a valid `ModelEffort`;
  `defaults.endpoint.webhook.payload.maxBodyBytes` ≤ 1 MiB, DM-INV-40).
* **Where it is read:** the Helm chart renders `defaults` into the console configuration
  (`04` owns the mechanism) read by the console API (PolicyEngine: create defaults, DM-INV-07,
  DM-INV-10) and by the controller (re-check of out-of-band manifests, DM-Q-23) and by the
  optional validating webhook (§2.5). The VAP does not read them (it checks envelope and
  writer only).
* Changing `defaults` in a Helm upgrade affects only objects created afterwards (flags are
  always written explicitly, §2.2).

### 2.3 Common spec envelope

```go
// CommonSpec is embedded (inline) in every console kind's spec.
type CommonSpec struct {
    // Human-readable description (FR-033).
    // +optional
    // +kubebuilder:validation:MaxLength=1024
    Description string `json:"description,omitempty"`

    // Permission flags (FR-010). Defaults per kind come from Helm defaults.<kind>.permissions
    // (FR-011, §2.2.1; revised 2026-12-10 r6).
    // +optional
    Permissions Permissions `json:"permissions,omitempty"`
}

// LocalObjectRef references another console object of a fixed kind by name in the same namespace.
type LocalObjectRef struct {
    // +kubebuilder:validation:Pattern=`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`
    // +kubebuilder:validation:MaxLength=63
    Name string `json:"name"`
}
```

### 2.4 Common status

**Where status lives (ADR-001).** ConfigMaps have no status subresource. The controller writes
one **status ConfigMap** per console object; git never contains status, and the object
ConfigMap is never modified for status:

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: worker.review                         # same name as the object ConfigMap
  namespace: adc-status                       # Helm namespaces.status; not managed by ArgoCD
  labels:
    console.adc.dev/status: "true"
    console.adc.dev/kind: worker
    console.adc.dev/name: review
  annotations:
    console.adc.dev/kind: Worker
    console.adc.dev/schema-version: v1alpha1
    console.adc.dev/object-uid: "<metadata.uid of adc-objects/worker.review>"   # detects delete+recreate
data:
  status.yaml: |                              # the kind's Status type (§3) as YAML
    observedSpecHash: "sha256:…"
    observedChangeId: "0193aa2c-…"
    phase: Ready
    conditions: [...]
```

* Written only by the controller (`adc-controller` ServiceAccount has write access to
  `adc-status` and nowhere else for console objects). The console API reads it (informer).
* Lifetime: created on first reconcile, deleted by the controller after the object ConfigMap is
  gone (finalizer `console.adc.dev/runtime-cleanup` sequencing, DM-INV-23). An orphan sweep
  removes status ConfigMaps whose `object-uid` no longer exists.
* Size: a status ConfigMap is bounded well below 1 MiB (largest item: a Worker's Runtime Agents ×
  Endpoint URLs, ≤ 10 × 16 entries, or an Endpoint's subscriber list).
* With the `crd` backend the same `Status` types become the `.status` subresource (§10.1, §10.3).

```go
// CommonStatus is embedded in every console kind's status. Written only by the console
// controller (04 C6). The console API derives the displayed lifecycle state (FR-134)
// from (git snapshot, ArgoCD Application status, this status).
type CommonStatus struct {
    // SHA-256 of data["spec.yaml"] of the object ConfigMap last processed. Replaces
    // metadata.generation, which the API server does not maintain for ConfigMaps.
    ObservedSpecHash string `json:"observedSpecHash,omitempty"`

    // Value of annotation console.adc.dev/change-id last processed.
    ObservedChangeID string `json:"observedChangeId,omitempty"`

    // Hash of the runtime-relevant part of the spec (excludes description, permissions,
    // annotations). Unchanged hash => no runtime work.
    RuntimeSpecHash string `json:"runtimeSpecHash,omitempty"`

    // GitOps / ArgoCD state of this object's manifest.
    Sync SyncStatus `json:"sync,omitempty"`

    // Coarse state for list views (FR-134; Committed and Syncing are computed by the API
    // because they describe git state the cluster has not seen yet).
    // +kubebuilder:validation:Enum=Synced;Ready;Degraded;Error
    Phase string `json:"phase,omitempty"`

    // Standard conditions (§2.4.1).
    // +listType=map
    // +listMapKey=type
    Conditions []metav1.Condition `json:"conditions,omitempty"`

    // Most recent error, kept until the next successful reconcile (FR-134 "reason shown").
    LastError *LastError `json:"lastError,omitempty"`
}

type SyncStatus struct {
    // ArgoCD sync revision (commit SHA) in which this object was last applied.
    Revision string `json:"revision,omitempty"`
    // +kubebuilder:validation:Enum=Synced;OutOfSync;Unknown
    State string `json:"state,omitempty"`
    LastSyncedAt *metav1.Time `json:"lastSyncedAt,omitempty"`
}

type LastError struct {
    // +kubebuilder:validation:Enum=Git;ArgoCD;Validation;Adapter;Runtime;SecretStore
    Source  string      `json:"source"`
    Reason  string      `json:"reason"`  // CamelCase, same vocabulary as condition reasons
    Message string      `json:"message"` // never contains secret values (FR-041)
    At      metav1.Time `json:"at"`
}
```

**Lifecycle (FR-134) — computed by the console API at read time:**

| Displayed state | Rule |
|---|---|
| `Committed` | Git HEAD has the object with change-id X; cluster object absent or its change-id ≠ X; ArgoCD has not yet observed the commit. |
| `Syncing` | ArgoCD Application OutOfSync/Progressing for this resource, or cluster change-id = X but `status.observedChangeId` ≠ X. |
| `Synced` | Cluster change-id = X = `status.observedChangeId`, `Ready` condition `Unknown` (controller still working). |
| `Ready` | `Ready=True`. |
| `Degraded` | `Ready=False` with reason in the "partial" set (e.g. `SomeRuntimeAgentsNotReady`, `SettingsPartiallyApplied`). |
| `Error` | `Ready=False` otherwise, or ArgoCD sync failed (`Synced=False`, reason `SyncFailed`), or `Committed`/`Syncing` longer than Helm `gitops.syncTimeout` (reason `SyncTimeout`, `04` §6.1). |
| `Deleting` | Object absent from git HEAD but still present in the cluster (finalizers running, `04` §6.1). |
| `Unknown` | Cluster state cannot be read (informer unsynced or stale > 60 s). |

#### 2.4.1 Condition types (all kinds)

| Type | Meaning | Reasons (True / False / Unknown) |
|---|---|---|
| `Synced` | ArgoCD applied the manifest at the current git revision. | `Synced` / `OutOfSync`, `SyncFailed` / `ArgoCDUnavailable` |
| `Valid` | Object passes the controller's envelope, schema, intra- and cross-object validation (re-checked in-cluster because git can be edited out-of-band). | `Valid`, `PermissionsDefaulted` (informational, r6, §2.2) / `EnvelopeInvalid`, `UnsupportedSchemaVersion`, `InvalidSpec`, `NameTooLong`, `RuntimeAgentNameCollision`, `AmbiguousEgressRules`, `CredentialTypeMismatch`, `TooManyPrompts`, `RenderedPromptTooLarge`, `CredentialAlreadyUsedByEndpoint`, `ExternalBaseUrlNotConfigured`, `ReservedName` (last three new 2026-12-10 r2), `ModelNotAvailable`, `EffortNotAvailable` (new 2026-12-10 r6, DM-INV-41) |
| `ReferencesResolved` | Every referenced console object exists and is not being deleted. | `Resolved` / `ReferenceNotFound`, `ReferenceDeleting`, `ReferenceInvalid` |
| `RuntimeReconciled` | The Runtime Adapter applied all generated runtime objects. | `Applied` / `ApplyFailed`, `RuntimeRejected` / `Pending` |
| `Ready` | Aggregate; True only if all of the above are True and kind-specific conditions allow. | `Ready` / first failing condition's reason, or a kind-specific aggregate reason |

Kind-specific condition types are listed with each kind. Condition `message` never contains
secret values.

### 2.5 Admission policy (in-cluster guard)

```yaml
# Shipped by the Helm chart (04 C8). Illustrative; SA names, namespace and kinds are Helm values.
# Matches EVERY ConfigMap in the objects namespace (namespaceSelector), not only labelled ones,
# so removing the label cannot bypass it.
apiVersion: admissionregistration.k8s.io/v1
kind: ValidatingAdmissionPolicy
metadata: {name: adc-console-objects}
spec:
  failurePolicy: Fail
  matchConstraints:
    namespaceSelector:
      matchLabels: {kubernetes.io/metadata.name: adc-objects}
    resourceRules:
    - apiGroups: [""]
      apiVersions: ["v1"]
      operations: ["CREATE", "UPDATE", "DELETE"]
      resources: ["configmaps"]
  variables:
  - name: kinds
    expression: "['Worker','Prompt','Model','Connection','GitRepository','Endpoint','Credential']"
  validations:
  # 1. writer identity
  - expression: >-
      request.userInfo.username in [
        'system:serviceaccount:argocd:argocd-application-controller',
        'system:serviceaccount:adc-system:adc-controller'
      ] || 'adc:break-glass' in request.userInfo.groups
    message: "console objects are managed through the console (GitOps); direct writes are not allowed"
  # 2. the controller may only change metadata.finalizers
  - expression: >-
      request.userInfo.username != 'system:serviceaccount:adc-system:adc-controller' ||
      (request.operation == 'UPDATE' && object.data == oldObject.data &&
       object.metadata.labels == oldObject.metadata.labels &&
       object.metadata.annotations == oldObject.metadata.annotations)
    message: "the console controller may only change finalizers of console objects"
  # 3. envelope (skipped on DELETE, where object is null)
  - expression: >-
      request.operation == 'DELETE' || (
        has(object.metadata.labels) && object.metadata.labels[?'console.adc.dev/managed'].orValue('') == 'true' &&
        has(object.metadata.annotations) &&
        object.metadata.annotations[?'console.adc.dev/kind'].orValue('') in variables.kinds &&
        object.metadata.annotations[?'console.adc.dev/schema-version'].orValue('') in ['v1alpha1'] &&
        object.metadata.name == object.metadata.annotations['console.adc.dev/kind'].lowerAscii() + '.' +
                                object.metadata.labels[?'console.adc.dev/name'].orValue('') &&
        has(object.data) && object.data.size() == 1 && 'spec.yaml' in object.data &&
        !has(object.binaryData))
    message: "not a valid console object envelope (05 §2.0)"
  # 4. kind is immutable
  - expression: >-
      request.operation != 'UPDATE' ||
      object.metadata.annotations['console.adc.dev/kind'] == oldObject.metadata.annotations['console.adc.dev/kind']
    message: "console.adc.dev/kind is immutable"
# + a ValidatingAdmissionPolicyBinding with validationActions: [Deny]
```

The VAP checks the **envelope and the writer** only: Kubernetes CEL cannot parse the YAML in
`spec.yaml`, so schema validation of the spec happens in the console API (authoritative, on
save) and in the controller (condition `Valid=False, InvalidSpec`). An **optional** validating
webhook in `adc-controller` (`04` C8, Helm `storage.configmap.validatingWebhook.enabled`,
default false, proposed) runs the same JSON Schema at admission and also rejects Runtime Agent
name collisions (DM-INV-05). All other cross-object checks are deliberately **not**
admission-blocking, because ArgoCD applies objects of one commit in an undefined order within a
sync wave and a blocking reference check would make valid commits fail transiently. The CEL
expressions above are illustrative (`[?key].orValue()` optional syntax) and must be tested
against the cluster's Kubernetes version (VERIFY, `06` V-20).

The per-kind intra-object rules shown as `+kubebuilder:validation:XValidation` markers in §3
are part of the logical schema: the console evaluates them (CEL library) together with the
JSON Schema; with the `crd` backend they become CRD `x-kubernetes-validations`.

**Additional guard policies (new 2026-12-10; referenced by `04` §7.5, `07` I-44).** RBAC cannot
restrict by object name prefix, label or patched field, so the chart also ships the following
ValidatingAdmissionPolicies (same conventions as above: `failurePolicy: Fail`, binding with
`validationActions: [Deny]`; CEL illustrative, VERIFY `06` V-20). Each applies only to the named
service account and leaves all other writers to RBAC:

| Policy | Match | Rule (CEL, abbreviated) | Purpose |
|---|---|---|---|
| `adc-console-secrets` | `secrets`, `pushsecrets`, `externalsecrets` in `adc-secrets`; CREATE/UPDATE/DELETE by `system:serviceaccount:adc-system:adc-console` | name (of `object`, or `oldObject` on DELETE) `.startsWith('adc-push-')` or `.startsWith('adc-reveal-')` | console writes only push and reveal objects (`04` §7.3, D-Q-23) |
| `adc-controller-secrets` | `secrets`, `pushsecrets` in `adc-secrets`; by `…:adc-controller` | label `console.adc.dev/type` ∈ {`gateway-token`, `gateway-key`} on object (and oldObject on UPDATE/DELETE) | controller writes only gateway tokens/keys (`04` §7.4) |
| `adc-controller-system` | `externalsecrets`, `httproutes`, `agentgatewaypolicies` in `adc-system`; by `…:adc-controller` | label `managed-by=adc-runtime-adapter` on object (and oldObject) | controller touches only adapter-owned objects in `adc-system` |
| `adc-console-argo-refresh` | `applications.argoproj.io` named `adc-objects`, UPDATE by `…:adc-console` | `object.spec == oldObject.spec && object.metadata.labels == oldObject.metadata.labels` and the only changed annotation is `argocd.argoproj.io/refresh` | console may only request a refresh (`04` §4.2.5 `RequestRefresh`, FR-133) |
| `adc-status-writer` | `configmaps` in `adc-status`; CREATE/UPDATE/DELETE | writer is `…:adc-controller` (or group `adc:break-glass`) | status is written only by the controller (§2.4) |

---

## 3. Kinds

Go types below are the **logical schema** and follow kubebuilder conventions. Markers:
`+optional` / `+required`, `+kubebuilder:default`, `+kubebuilder:validation:*`,
`+kubebuilder:validation:XValidation` (CEL). `metav1` = `k8s.io/apimachinery/pkg/apis/meta/v1`.
For the MVP `configmap` backend, `<Kind>Spec` is what `spec.yaml` contains and `<Kind>Status`
is what `status.yaml` contains (§2.0, §2.4); the root type with `TypeMeta`/`ObjectMeta` is the
in-memory object the ObjectCodec produces (§10.1). The CEL rules written against
`self.metadata.name` apply to the console object name. Each example shows the object
ConfigMap as committed to git and, separately, the status ConfigMap content (never in git).

### 3.1 Credential

A Credential is a **reference** to a secret value in secret/ESO plus metadata. The value is
never a field of any console kind (FR-041, ADR-005). Values are written and read only through
the console's Credential Store (`CredentialStore`, `04` C5; formerly "SecretWriter"). *Revised (2026-12-10, `00` §13.8):* the console reads and
writes values of both **managed** entries (created by the console) and **existing** entries
(pre-existing in the secret provider). Writes go through an ESO PushSecret, reads (reveal)
through an ESO ExternalSecret into a console-namespace Secret (`06` §3.1.1). These mechanics
are flagged **to be revisited** (`06` GAP-29).

*Revised 2026-12-10 r6 (`00` §18.7):* **no inline Credential creation in the MVP.** A
Credential is created only as a Credential (its own create flow and commit); the Model,
Connection, GitRepository and Endpoint forms only **select** an existing Credential. Any
"generate Credential" step inside another kind's create flow (e.g. creating an Endpoint
together with a generated shared secret or token) is **withdrawn**. Value generation itself
(`spec.generation`, FR-043) stays a property of the Credential and is chosen when the
Credential is created.

```go
// +kubebuilder:object:root=true
// +kubebuilder:resource:shortName=cred,categories=adc
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="Type",type=string,JSONPath=`.spec.type`
// +kubebuilder:printcolumn:name="Phase",type=string,JSONPath=`.status.phase`
// +kubebuilder:validation:XValidation:rule="self.metadata.name.size() <= 63",message="name must be at most 63 characters"
type Credential struct {
    metav1.TypeMeta   `json:",inline"`
    metav1.ObjectMeta `json:"metadata,omitempty"`
    Spec   CredentialSpec   `json:"spec"`
    Status CredentialStatus `json:"status,omitempty"`
}

// +kubebuilder:validation:Enum=api-key;bearer-token;basic-auth;webhook-shared-secret;generic
type CredentialType string

// +kubebuilder:validation:XValidation:rule="self.type == oldSelf.type",message="type is immutable"
// +kubebuilder:validation:XValidation:rule="self.source.type == oldSelf.source.type",message="source.type is immutable"
// +kubebuilder:validation:XValidation:rule="self.type != 'webhook-shared-secret' || self.source.type == 'managed'",message="webhook shared secrets are generated by the console (FR-043)"
// +kubebuilder:validation:XValidation:rule="!has(self.generation) || self.generation.mode == 'none' || self.source.type == 'managed'",message="generation requires a managed entry"
type CredentialSpec struct {
    CommonSpec `json:",inline"`
    // Default flags: Helm defaults.credential.permissions (FR-011, §2.2.1; revised 2026-12-10 r6);
    // shipped chart default {adminEdit: true, adminConnect: false, adminRelate: false}.

    // +required
    Type CredentialType `json:"type"`

    // Where the value lives in secret/ESO, and who created the entry.
    // +required
    Source CredentialSource `json:"source"`

    // How the value is generated (Endpoint shared secrets and bearer tokens; FR-043). Absent =
    // value is entered by a person (managed) or exists already (existing).
    // +optional
    Generation *GenerationPolicy `json:"generation,omitempty"`

    // Refresh and rotation policy.
    // +optional
    Rotation RotationPolicy `json:"rotation,omitempty"`

    // Monotonic counter incremented by the console API on every value write or regeneration
    // (UC-14). It is the only git change a rotation produces; the adapter uses it to force
    // an immediate secret/ESO refresh in every consumer namespace.
    // +kubebuilder:default=1
    // +kubebuilder:validation:Minimum=1
    ValueVersion int64 `json:"valueVersion,omitempty"`
}

// CredentialSource (revised 2026-12-10, 00 §13.8; replaces the earlier
// mode: console-managed|external with a flat remoteKey).
type CredentialSource struct {
    // managed: the console created the entry at remoteRef.key (CredentialStore → PushSecret);
    //   it reads, writes, rotates and deletes it (FR-045).
    // existing: the entry already existed in the secret provider (e.g. a provider-issued
    //   key). The console reads (reveal) and writes (update/rotate) its referenced
    //   properties through ESO, but never creates or deletes the entry itself.
    // +kubebuilder:validation:Enum=managed;existing
    // +kubebuilder:default=managed
    Type string `json:"type"`

    // Location of the value in secret/ESO.
    // +required
    RemoteRef CredentialRemoteRef `json:"remoteRef"`
}

type CredentialRemoteRef struct {
    // secret/ESO store. Default: Helm value secrets.storeRef.
    // +optional
    StoreRef *SecretStoreRef `json:"storeRef,omitempty"`

    // Key of the entry in the store. For managed entries the console sets it to
    // "<secrets.remoteKeyPrefix>credentials/<name>" and it is immutable. For existing
    // entries an admin enters it (picked from the store where the store supports listing,
    // proposed).
    // +required
    // +kubebuilder:validation:MinLength=1
    // +kubebuilder:validation:MaxLength=512
    Key string `json:"key"`

    // Property names inside the entry. Defaults: value -> "value"; basic-auth:
    // username -> "username", password -> "password". For existing entries these name the
    // provider's existing properties; only these properties are ever written.
    // +optional
    Properties *CredentialProperties `json:"properties,omitempty"`

    // Optional provider-specific version pin of the entry (existing entries only; a pinned
    // entry is read-only for the console).
    // +optional
    // +kubebuilder:validation:MaxLength=128
    Version string `json:"version,omitempty"`
}

type SecretStoreRef struct {
    // +kubebuilder:validation:Enum=SecretStore;ClusterSecretStore
    // +kubebuilder:default=ClusterSecretStore
    Kind string `json:"kind"`
    // +kubebuilder:validation:MaxLength=253
    Name string `json:"name"`
}

type CredentialProperties struct {
    // +optional
    Value string `json:"value,omitempty"`
    // +optional
    Username string `json:"username,omitempty"`
    // +optional
    Password string `json:"password,omitempty"`
}

type GenerationPolicy struct {
    // +kubebuilder:validation:Enum=none;random
    // +kubebuilder:default=none
    Mode string `json:"mode"`
    // Entropy in bytes from a CSPRNG (FR-043: >= 256 bits).
    // +kubebuilder:default=32
    // +kubebuilder:validation:Minimum=32
    // +kubebuilder:validation:Maximum=128
    Bytes int32 `json:"bytes,omitempty"`
    // +kubebuilder:validation:Enum=hex;base64url
    // +kubebuilder:default=hex
    Encoding string `json:"encoding,omitempty"`
}

type RotationPolicy struct {
    // How often secret/ESO consumers re-read the entry.
    // +kubebuilder:default="1h"
    // +kubebuilder:validation:Pattern=`^([0-9]+(s|m|h))+$`
    RefreshInterval string `json:"refreshInterval,omitempty"`
    // Advisory: status condition RotationDue after this many days (0 = never). (proposed)
    // +kubebuilder:validation:Minimum=0
    // +kubebuilder:validation:Maximum=3650
    RotateAfterDays int32 `json:"rotateAfterDays,omitempty"`
    // webhook-shared-secret (Endpoint shared secrets) only: after regeneration the previous
    // value stays valid for this long (Q-13, DM-Q-6, proposed). The CredentialStore keeps it
    // in property "previous"; the Inbound Auth Proxy accepts both during the window.
    // +kubebuilder:validation:Minimum=0
    // +kubebuilder:validation:Maximum=604800
    OverlapSeconds int32 `json:"overlapSeconds,omitempty"`
}

type CredentialStatus struct {
    CommonStatus `json:",inline"`
    // One entry per namespace into which the controller materialised the value via secret/ESO.
    Materializations []CredentialMaterialization `json:"materializations,omitempty"`
    // ValueVersion observed as refreshed in all materializations.
    ObservedValueVersion int64 `json:"observedValueVersion,omitempty"`
    // Number of objects referencing this Credential (FR-031 support, "used by").
    ReferenceCount int32 `json:"referenceCount,omitempty"`
}

type CredentialMaterialization struct {
    Namespace       string       `json:"namespace"`
    SecretName      string       `json:"secretName"`
    Ready           bool         `json:"ready"`
    LastRefreshTime *metav1.Time `json:"lastRefreshTime,omitempty"`
    Message         string       `json:"message,omitempty"`
}
```

Rotation metadata that must survive cluster rebuilds lives in git as annotations written by
the console API on each value write: `console.adc.dev/value-written-at`,
`console.adc.dev/value-written-by` (IdP subject). The value itself is never logged or
committed (FR-041, FR-132).

Required properties per type:

| Type | Properties in the secret/ESO entry | Typical use |
|---|---|---|
| `api-key` | `value` | Inference key (Model), API keys (Elasticsearch, SonarQube) |
| `bearer-token` | `value` | GitHub tokens (API and git), cluster read tokens, tokens of `bearer-token` Endpoints (FR-043) |
| `basic-auth` | `username`, `password` | Nexus, registries |
| `webhook-shared-secret` | `value` (+ `previous` during overlap) | Shared secret of a `webhook` Endpoint (FR-043; revised 2026-12-10 r2, formerly Connection inbound) |
| `generic` | `value` | Anything injected verbatim |

A GitHub git token is a `bearer-token`; git's HTTP basic encoding is done by the binding
(§3.3 `encoding: basic`), so no separate `git-token` type is needed (see Issues §12, I-5).

Kind-specific conditions: `SecretResolved` (True `Resolved` / False `RemoteKeyNotFound`,
`StoreUnavailable`, `PropertyMissing`), `RotationDue` (True `RotateAfterDaysElapsed`),
`ValueWritable` (True `Writable` / False `PushSecretFailed`, `VersionPinned`; existing entries
only show False when the provider refuses the write).

Example (webhook shared secret, generated, managed) — object ConfigMap as committed to git:

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: credential.github-webhook-secret
  namespace: adc-objects
  labels:
    console.adc.dev/managed: "true"
    console.adc.dev/kind: credential
    console.adc.dev/name: github-webhook-secret
  annotations:
    console.adc.dev/kind: Credential
    console.adc.dev/schema-version: v1alpha1
    argocd.argoproj.io/sync-wave: "-3"
    console.adc.dev/created-by: "oidc|a1b2c3"
    console.adc.dev/created-at: "2026-12-09T10:00:00Z"
    console.adc.dev/last-modified-by: "oidc|a1b2c3"
    console.adc.dev/last-modified-at: "2026-12-09T10:00:00Z"
    console.adc.dev/change-id: "0193a9f0-6d1e-7c3a-9a51-2f0c7e1d4b10"
    console.adc.dev/value-written-at: "2026-12-09T10:00:00Z"
    console.adc.dev/value-written-by: "oidc|a1b2c3"
data:
  spec.yaml: |
    description: Shared secret for GitHub webhooks of acme/widgets
    permissions: {adminEdit: true, adminConnect: false, adminRelate: false}
    type: webhook-shared-secret
    source:
      type: managed
      remoteRef:
        storeRef: {kind: ClusterSecretStore, name: adc-store}
        key: adc/credentials/github-webhook-secret
    generation: {mode: random, bytes: 32, encoding: hex}
    rotation: {refreshInterval: 1h, overlapSeconds: 86400}
    valueVersion: 1
```

Status ConfigMap `adc-status/credential.github-webhook-secret`, key `status.yaml` (not in git):

```yaml
observedSpecHash: "sha256:9c1e…"
observedChangeId: "0193a9f0-6d1e-7c3a-9a51-2f0c7e1d4b10"
phase: Ready
sync: {state: Synced, revision: 4f2c1e9}
conditions:
- {type: Ready, status: "True", reason: Ready}
- {type: SecretResolved, status: "True", reason: Resolved}
materializations:
- {namespace: adc-system, secretName: adc-cred-github-webhook-secret, ready: true}
observedValueVersion: 1
referenceCount: 1
```

Example (pre-existing provider entry, `spec.yaml` only):

```yaml
description: Anthropic API key issued by the platform team
permissions: {adminEdit: true, adminConnect: false, adminRelate: false}
type: api-key
source:
  type: existing
  remoteRef:
    storeRef: {kind: ClusterSecretStore, name: platform-store}
    key: platform/anthropic/prod
    properties: {value: api_key}
rotation: {refreshInterval: 1h}
valueVersion: 1
```

### 3.2 Model

*Revised 2026-12-10 r3/r4 (`00` §15.4, §16.1):* the reasoning setting is the required field
**`effort`**, chosen from a dropdown on the Model form. The former optional `reasoning`
object with `effort: low|medium|high` (absent = off) is withdrawn. Model **names are
free-form** and chosen by the admin (examples `alpha`, `beta`, `fable`); the console never
generates them and they need not describe provider, model id or effort.

*Revised 2026-12-10 r6 (`00` §18.1, §18.2):* the effort dropdown is **populated from the Helm
values**: `models.available[]` lists the available models (provider, model id, display name)
and, per model, the **available effort choices** (§3.2.1). `effort` is a console-neutral enum;
a value is valid only if it is `default` or one of the choices listed for the Model's
(`provider`, `modelId`) (DM-INV-41). `default` is always allowed and sends no effort parameter
(provider default). The choices reflect what the runtime's model configuration supports per
provider (kagent: OpenAI `reasoningEffort`; `06` §3.2); a model whose provider has no effort
support offers only `default`. Effort is kept on the Model even though Claude has no effort
support in the runtime today. The "only value `default`" rule of r3 and the per-Model
agentgateway LLM route (including as a future option) are **withdrawn**; inference is kagent
model configuration + API-key Credential via ESO, nothing added (`06` §3.2).

```go
// +kubebuilder:object:root=true
// +kubebuilder:resource:shortName=mdl,categories=adc
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="Model ID",type=string,JSONPath=`.spec.modelId`
// +kubebuilder:printcolumn:name="Effort",type=string,JSONPath=`.spec.effort`
// +kubebuilder:validation:XValidation:rule="self.metadata.name.size() <= 22",message="Model names are at most 22 characters so that <worker>-<model> fits 63 (FR-030)"
type Model struct {
    metav1.TypeMeta   `json:",inline"`
    metav1.ObjectMeta `json:"metadata,omitempty"`
    Spec   ModelSpec   `json:"spec"`
    Status ModelStatus `json:"status,omitempty"`
}

// Provider is extensible: new values are added (never renamed) in later API versions.
// Revised 2026-12-10 r6 (00 §18.1): openai added, because the Helm models list may offer
// models of every provider the active Runtime Adapter supports and OpenAI is the provider
// with native effort support in kagent (06 §3.2). A provider value is usable only if at
// least one models.available[] entry names it (DM-INV-41).
// +kubebuilder:validation:Enum=anthropic;openai
type ModelProvider string

// ModelEffort is the reasoning effort (FR-050, FR-054; 00 §18.1). Console-neutral enum; the
// values usable for a Model are "default" plus the efforts[] that the Helm values list for its
// (provider, modelId) (DM-INV-41). "default" is always allowed: the Runtime Agent's inference
// calls carry no effort/thinking parameter and the provider default applies. The other values
// are mapped per provider by the Runtime Adapter (06 §3.2, table "Effort mapping per
// provider"); the adapter declares which values it can map per provider and the Helm values
// are validated against that (06 §11). New values are additive (§10.2).
// Revised 2026-12-10 r3: replaces ReasoningEffort low|medium|high and ModelReasoning.
// Revised 2026-12-10 r6: enum widened from "default" only; validity per model from Helm.
// +kubebuilder:validation:Enum=default;none;minimal;low;medium;high;xhigh;max
type ModelEffort string

type ModelSpec struct {
    CommonSpec `json:",inline"`
    // Default flags: Helm defaults.model.permissions (FR-011, §2.2.1; revised 2026-12-10 r6);
    // shipped chart default {adminEdit: true, adminConnect: false, adminRelate: false}.

    // Chosen together with modelId from the Helm models.available[] list (§3.2.1).
    // +required
    Provider ModelProvider `json:"provider"`

    // Provider model identifier, e.g. claude-haiku-5-5 (FR-050). Revised 2026-12-10 r6:
    // must be the modelId of a models.available[] entry with the same provider (DM-INV-41;
    // proposed, DM-Q-22).
    // +required
    // +kubebuilder:validation:Pattern=`^[A-Za-z0-9][A-Za-z0-9._:@/-]{0,127}$`
    ModelID string `json:"modelId"`

    // Inference endpoint base URL. Empty = provider default.
    // +optional
    // +kubebuilder:validation:Pattern=`^https://[^\s?#]+$`
    // +kubebuilder:validation:MaxLength=512
    Endpoint string `json:"endpoint,omitempty"`

    // Inference Credential (AS-6). Type must be api-key or bearer-token (DM-INV-14).
    // +required
    CredentialRef LocalObjectRef `json:"credentialRef"`

    // Reasoning effort, chosen from a dropdown that shows "default" plus the efforts[] listed
    // for the selected model in Helm models.available[] (FR-050, UI-19; 00 §18.1). Required;
    // the console writes it explicitly on create (prefilled from Helm defaults.model.effort
    // when that value is allowed for the model, else "default"). Not part of the Runtime Agent
    // id (00 §15.3). Validated against the configured choices (DM-INV-41).
    // +kubebuilder:default=default
    Effort ModelEffort `json:"effort"`

    // Reasoning — Withdrawn (2026-12-10 r3: replaced by Effort; no low|medium|high values
    // and no "absent = off" semantics, 00 §15.4). Not part of v1alpha1's JSON Schema;
    // manifests containing it are rejected as InvalidSpec.

    // Maximum output tokens (token limit, FR-050).
    // +required
    // +kubebuilder:validation:Minimum=1
    // +kubebuilder:validation:Maximum=1000000
    MaxTokens int32 `json:"maxTokens"`

    // Optional sampling and caching parameters (provider-neutral names).
    // +optional
    Parameters *ModelParameters `json:"parameters,omitempty"`
}

type ModelParameters struct {
    // Decimal string to avoid float round-tripping, e.g. "0.2".
    // +optional
    // +kubebuilder:validation:Pattern=`^(0(\.[0-9]+)?|1(\.0+)?|2(\.0+)?)$`
    Temperature string `json:"temperature,omitempty"`
    // +optional
    // +kubebuilder:validation:Pattern=`^(0(\.[0-9]+)?|1(\.0+)?)$`
    TopP string `json:"topP,omitempty"`
    // +optional
    // +kubebuilder:validation:Minimum=1
    TopK int32 `json:"topK,omitempty"`
    // +optional
    PromptCaching *bool `json:"promptCaching,omitempty"`
    // +optional
    // +kubebuilder:validation:Enum=5m;1h
    CacheTTL string `json:"cacheTTL,omitempty"`
}

type ModelStatus struct {
    CommonStatus `json:",inline"`
    // Fields the active Runtime Adapter could not apply, so the UI can show "not applied"
    // next to them. With the single kagent harness (00 §14.5) every v1alpha1 field of an
    // anthropic Model maps (06 §3.2); for openai Models topK, promptCaching and cacheTTL have
    // no kagent field and are listed here (revised 2026-12-10 r6).
    UnappliedSettings []UnappliedSetting `json:"unappliedSettings,omitempty"`
    // Runtime Agents (<worker>-<model>) currently using this Model.
    UsedBy []string `json:"usedBy,omitempty"`
}

type UnappliedSetting struct {
    Field  string `json:"field"`  // JSON path in spec, e.g. "spec.parameters.topK"
    Reason string `json:"reason"` // NotSupportedByRuntime
}
```

Kind-specific condition: `SettingsApplied` (True `AllApplied` / False
`SettingNotSupportedByRuntime`; a False here makes the Model `Degraded`, not `Error`, because
the Model is still usable). *Withdrawn (2026-12-10 r3):* reasons `ReasoningNotSupported`,
`ReasoningDisabledByPlatform` (no Helm reasoning switch, `02` FR-055 withdrawn) and
`ParameterNotSupportedByHarness` (no Claude harness profile, `00` §14.5).

Which fields map to kagent (detail in `06` §3.2): `provider`, `modelId`, `endpoint`
(→ the provider's base-URL field), `maxTokens`, `parameters.*` map to kagent ModelConfig
fields; `credentialRef` → the Credential materialised by ESO in the runtime namespace and
referenced as the ModelConfig's API-key Secret; `effort: default` maps to **nothing** (the
field is omitted); other effort values map to the provider's effort field where the runtime
has one (kagent: OpenAI `reasoningEffort`; `06` §3.2 "Effort mapping per provider").
*Revised 2026-12-10 r6:* the per-Model agentgateway LLM route is **withdrawn entirely**,
including the former "documented future option" (`00` §18.2).

#### 3.2.1 Available models and effort choices (Helm values, new 2026-12-10 r6)

`00` §18.1: the Helm values list the available models and, for each, the available effort
choices. Proposed keys (`04` §9.1 owns the Helm schema; I-30):

```yaml
models:
  available:
  - provider: anthropic                 # ModelProvider value
    modelId: claude-haiku-5-5           # provider model identifier (ModelSpec.modelId)
    displayName: Claude Haiku 5.5       # label in the model dropdown
    efforts: []                         # no runtime effort support today → dropdown shows only "default"
  - provider: anthropic
    modelId: claude-sonnet-5-5
    displayName: Claude Sonnet 5.5
    efforts: []
  - provider: openai
    modelId: gpt-5.6                    # illustrative
    displayName: GPT-5.6
    efforts: [none, low, medium, high, xhigh]   # mapped to kagent openAI.reasoningEffort (06 §3.2)
```

Rules (DM-INV-41):

* `provider` + `modelId` pairs are unique in the list; `displayName` ≤ 64 characters.
* `efforts[]` lists the effort choices **in addition to `default`**, which is always offered
  and always valid (listing it is allowed and has no effect). Each value must be a
  `ModelEffort` value that the active Runtime Adapter can map for that provider (adapter
  capability `effortValues`, `06` §11); the console refuses to start (and `helm template`
  fails, where the chart schema can express it) when a listed choice is not mappable — e.g.
  `low` for `anthropic` with the kagent adapter today.
* The Model form shows a model dropdown built from this list (grouped by provider, labelled
  with `displayName`) and, after a model is chosen, an effort dropdown with `default` plus that
  model's `efforts[]`.
* Saving a Model whose (`provider`, `modelId`) is not in the list, or whose `effort` is not
  allowed for it, is rejected (`422`, reasons `ModelNotAvailable`, `EffortNotAvailable`).
* If a Helm upgrade removes a model or an effort choice that an existing Model uses, the
  controller reports `Valid=False, ModelNotAvailable` / `EffortNotAvailable` on that Model;
  the Runtime Adapter keeps the last generated runtime objects (last-known-good, §9) until an
  admin edits the Model (proposed, DM-Q-22).

Example — object ConfigMap as committed to git:

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: model.alpha
  namespace: adc-objects
  labels:
    console.adc.dev/managed: "true"
    console.adc.dev/kind: model
    console.adc.dev/name: alpha
  annotations:
    console.adc.dev/kind: Model
    console.adc.dev/schema-version: v1alpha1
    argocd.argoproj.io/sync-wave: "-2"
    console.adc.dev/created-by: "oidc|a1b2c3"
    console.adc.dev/created-at: "2026-12-09T10:05:00Z"
    console.adc.dev/last-modified-by: "oidc|a1b2c3"
    console.adc.dev/last-modified-at: "2026-12-09T10:05:00Z"
    console.adc.dev/change-id: "0193a9f2-1b44-7aa0-8c11-5b6e0c2d9f01"
data:
  spec.yaml: |
    description: Fast, cheap tier (Claude Haiku) for routine reviews
    permissions: {adminEdit: true, adminConnect: false, adminRelate: false}   # from Helm defaults.model (§2.2.1)
    provider: anthropic
    modelId: claude-haiku-5-5
    endpoint: https://api.anthropic.com
    credentialRef: {name: anthropic-api-key}
    effort: default
    maxTokens: 8192
    parameters: {promptCaching: true, cacheTTL: 5m}
```

Status ConfigMap `adc-status/model.alpha`, key `status.yaml` (not in git):

```yaml
observedSpecHash: "sha256:41ab…"
phase: Ready
conditions:
- {type: Ready, status: "True", reason: Ready}
- {type: SettingsApplied, status: "True", reason: AllApplied}
usedBy: [review-alpha]
```

Example with a non-default effort (new 2026-12-10 r6; `spec.yaml` only, envelope as above,
`model.gamma`; valid only with the `openai` entry of the §3.2.1 list):

```yaml
description: OpenAI reasoning tier for long analyses
permissions: {adminEdit: true, adminConnect: false, adminRelate: false}
provider: openai
modelId: gpt-5.6
credentialRef: {name: openai-api-key}
effort: medium            # one of the efforts[] listed for (openai, gpt-5.6); → openAI.reasoningEffort: medium
maxTokens: 16000
```

### 3.3 Connection

*Revised 2026-12-10 r2 (`00` §14.1, §14.2):* a Connection is **outbound only**: it has exactly
one part, the **egress** definition (one or more origins, each with path/method rules and
per-rule Credential bindings, FR-090). The former inbound webhook part (`spec.inbound`,
`InboundWebhookSpec`, `WebhookSignature`, `WebhookPayload`) moved to the new kind **Endpoint**
(§3.8) and is withdrawn here; the former `spec.connectorRef` (Connector template provenance)
is withdrawn with the Connector catalog. Connections listed in `02` §4.11 are a to-do list of
ordinary Connections, not templates.

```go
// +kubebuilder:object:root=true
// +kubebuilder:resource:shortName=conn,categories=adc
// +kubebuilder:subresource:status
// +kubebuilder:validation:XValidation:rule="self.metadata.name.size() <= 63",message="name must be at most 63 characters"
type Connection struct {
    metav1.TypeMeta   `json:",inline"`
    metav1.ObjectMeta `json:"metadata,omitempty"`
    Spec   ConnectionSpec   `json:"spec"`
    Status ConnectionStatus `json:"status,omitempty"`
}

type ConnectionSpec struct {
    CommonSpec `json:",inline"`
    // Default flags: Helm defaults.connection.permissions (FR-011, §2.2.1; revised 2026-12-10 r6);
    // shipped chart default {adminEdit: true, adminConnect: false, adminRelate: false}.

    // Outbound (egress) definition (FR-090). Required: a Connection without egress has no
    // effect (UC-4 2b).
    // +required
    Egress EgressSpec `json:"egress"`

    // ConnectorRef — Withdrawn (2026-12-10 r2: no Connector catalog, 00 §14.2).
    // Inbound — Withdrawn (2026-12-10 r2: inbound configuration is the Endpoint kind, §3.8,
    // 00 §14.1). Neither field is part of v1alpha1's JSON Schema; manifests containing them
    // are rejected as InvalidSpec.
}

type EgressSpec struct {
    // +kubebuilder:validation:MinItems=1
    // +kubebuilder:validation:MaxItems=8
    // +listType=map
    // +listMapKey=name
    Origins []EgressOrigin `json:"origins"`
}

// EgressOrigin is one external origin (scheme + host + optional port) with its rules.
// Several origins per Connection serve multi-backend systems (e.g. the Observability
// Connection on the to-do list, Q-22).
type EgressOrigin struct {
    // Short key, used in the agent-facing egress URL (see 06 §2.3).
    // +kubebuilder:validation:Pattern=`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`
    // +kubebuilder:validation:MaxLength=20
    Name string `json:"name"`

    // https://host[:port] — no path, query, user-info or wildcard (FR-090).
    // +kubebuilder:validation:Pattern=`^https://[a-z0-9]([-a-z0-9.]*[a-z0-9])?(:[0-9]{1,5})?$`
    // +kubebuilder:validation:MaxLength=270
    Origin string `json:"origin"`

    // +optional
    TLS *TLSSpec `json:"tls,omitempty"`

    // +kubebuilder:validation:MinItems=1
    // +kubebuilder:validation:MaxItems=32
    // +listType=map
    // +listMapKey=name
    Rules []EgressRule `json:"rules"`
}

type TLSSpec struct {
    // PEM CA bundle reference for private origins: a Credential of type generic holding
    // the bundle (not secret, but keeps git free of large blobs). Empty = system roots.
    // +optional
    CABundleRef *LocalObjectRef `json:"caBundleRef,omitempty"`
    // Override SNI (rarely needed).
    // +optional
    SNI string `json:"sni,omitempty"`
    // Dev only; rejected by the console API unless Helm value runtime.egressGateway.allowInsecureTLS=true.
    // +optional
    InsecureSkipVerify bool `json:"insecureSkipVerify,omitempty"`
}

// EgressRule allows requests whose path matches Path (per PathMatch) and whose method is
// in Methods (FR-092). Most specific match wins: Exact > longest Prefix (FR-092).
// +kubebuilder:validation:XValidation:rule="self.path.startsWith('/')",message="path must start with /"
// +kubebuilder:validation:XValidation:rule="self.pathMatch != 'Prefix' || self.path == '/' || !self.path.endsWith('/')",message="prefix paths must not end with / (prefixes match whole path segments)"
type EgressRule struct {
    // Rule name; unique within the origin; used for per-rule credential attachment.
    // +kubebuilder:validation:Pattern=`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`
    // +kubebuilder:validation:MaxLength=40
    Name string `json:"name"`

    // Prefix matches whole path segments: "/repos/acme" matches "/repos/acme" and
    // "/repos/acme/x", not "/repos/acmex". Exact matches the full path.
    // No regex/glob in v1alpha1 (see 06 §2.3, Issues I-4).
    // +kubebuilder:validation:Enum=Prefix;Exact
    // +kubebuilder:default=Prefix
    PathMatch string `json:"pathMatch"`

    // +kubebuilder:validation:MaxLength=1024
    // +kubebuilder:validation:Pattern=`^/[A-Za-z0-9._~!$&'()*+,;=:@%/-]*$`
    Path string `json:"path"`

    // +kubebuilder:validation:MinItems=1
    // +kubebuilder:validation:MaxItems=9
    // +listType=set
    Methods []HTTPMethod `json:"methods"`

    // Credential injected by the egress path for matching requests (AS-7, FR-094).
    // +optional
    CredentialBinding *CredentialBinding `json:"credentialBinding,omitempty"`
}

// +kubebuilder:validation:Enum=GET;HEAD;POST;PUT;PATCH;DELETE;OPTIONS;CONNECT;TRACE
type HTTPMethod string

// CredentialBinding: which Credential is injected, where, and in which format.
// +kubebuilder:validation:XValidation:rule="self.encoding != 'basic' || self.in == 'header'",message="basic encoding is header-only"
type CredentialBinding struct {
    // +required
    CredentialRef LocalObjectRef `json:"credentialRef"`

    // +kubebuilder:validation:Enum=header;query
    // +kubebuilder:default=header
    In string `json:"in"`

    // Header or query-parameter name.
    // +kubebuilder:default=Authorization
    // +kubebuilder:validation:Pattern=`^[A-Za-z0-9!#$%&'*+.^_|~-]{1,128}$`
    Name string `json:"name"`

    // Literal prefix followed by exactly one {{value}} placeholder; nothing after it.
    // Examples: "Bearer {{value}}", "token {{value}}", "{{value}}", "ApiKey {{value}}".
    // +kubebuilder:default="Bearer {{value}}"
    // +kubebuilder:validation:Pattern=`^[^{}]{0,64}\{\{value\}\}$`
    Format string `json:"format"`

    // none: {{value}} = the Credential value.
    // basic: {{value}} = base64(username ":" password). For basic-auth Credentials the
    //   username/password properties are used; for token Credentials BasicUsername + value
    //   (e.g. GitHub git: "x-access-token"). Format must then be "Basic {{value}}".
    // +kubebuilder:validation:Enum=none;basic
    // +kubebuilder:default=none
    Encoding string `json:"encoding"`

    // +optional
    // +kubebuilder:validation:MaxLength=128
    BasicUsername string `json:"basicUsername,omitempty"`
}

// InboundWebhookSpec, WebhookSignature, WebhookPayload — Withdrawn (2026-12-10 r2: moved to
// Endpoint, §3.8; the header-token scheme is superseded by the bearer-token Endpoint type,
// the Webhook ID by the Endpoint name, 00 §14.1).

type ConnectionStatus struct {
    CommonStatus `json:",inline"`
    // Agent-facing base URL per origin (06 §2.3), for display and prompt rendering.
    EgressEndpoints []EgressEndpointStatus `json:"egressEndpoints,omitempty"`
    // WebhookEndpoints — Withdrawn (2026-12-10 r2: Endpoint URLs are on Endpoint and Worker
    // status, §3.8, §3.6).
    UsedBy []string `json:"usedBy,omitempty"` // Worker names
}

type EgressEndpointStatus struct {
    Origin  string `json:"origin"`  // origin name
    BaseURL string `json:"baseUrl"` // e.g. http://<gateway>/c/<connection>/<origin>
}
```

Kind-specific conditions: `EgressRoutesAccepted` (True `Accepted` / False `RouteRejected`,
`BackendTLSInvalid`, `CredentialNotMaterialized`). `WebhookReady`: Withdrawn (2026-12-10 r2:
see Endpoint `ProxyConfigLoaded`, §3.8).

Example (GitHub REST API, read-only; one of the to-do-list Connections, `02` §4.11) — object
ConfigMap as committed to git:

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: connection.github-api-ro
  namespace: adc-objects
  labels:
    console.adc.dev/managed: "true"
    console.adc.dev/kind: connection
    console.adc.dev/name: github-api-ro
  annotations:
    console.adc.dev/kind: Connection
    console.adc.dev/schema-version: v1alpha1
    argocd.argoproj.io/sync-wave: "-1"
    console.adc.dev/created-by: "oidc|a1b2c3"
    console.adc.dev/created-at: "2026-12-09T10:10:00Z"
    console.adc.dev/last-modified-by: "oidc|a1b2c3"
    console.adc.dev/last-modified-at: "2026-12-09T10:10:00Z"
    console.adc.dev/change-id: "0193a9f4-0c21-7f00-b2a3-11d0e5a7c311"
data:
  spec.yaml: |
    description: Read-only GitHub REST API for acme/widgets (issues, PRs, contents)
    permissions: {adminEdit: true, adminConnect: false, adminRelate: false}
    egress:
      origins:
      - name: api
        origin: https://api.github.com
        rules:
        - name: repo-read
          pathMatch: Prefix
          path: /repos/acme/widgets
          methods: [GET, HEAD]
          credentialBinding:
            credentialRef: {name: github-ro-token}
            in: header
            name: Authorization
            format: "Bearer {{value}}"
            encoding: none
        - name: rate-limit
          pathMatch: Exact
          path: /rate_limit
          methods: [GET]
          credentialBinding:
            credentialRef: {name: github-ro-token}
            in: header
            name: Authorization
            format: "Bearer {{value}}"
            encoding: none
```

Status ConfigMap `adc-status/connection.github-api-ro`, key `status.yaml` (not in git):

```yaml
phase: Ready
conditions:
- {type: Ready, status: "True", reason: Ready}
- {type: EgressRoutesAccepted, status: "True", reason: Accepted}
egressEndpoints:
- {origin: api, baseUrl: "http://adc-egress.adc-egress.svc.cluster.local:8080/c/github-api-ro/api"}
usedBy: [review]
```

The former inbound-only webhook Connection example (`connection.github-webhook`) is withdrawn
(2026-12-10 r2); its content is now the webhook Endpoint `github` (§3.8).

### 3.4 GitRepository (thin shell over a Connection)

*Rewritten 2026-12-10 r2 (`00` §2, §14.2, §14.3; `02` FR-110…FR-113):* a GitRepository is a
**thin shell over a Connection**: it has exactly the Connection's egress definition (origins,
path/method rules, per-rule Credential bindings — same Go types, same validation, same runtime
translation) plus the **remote URL**, and its **only addition** is the system-prompt
instructions telling the Runtime Agent how to obtain an up-to-date clone of the remote
(FR-112). Withdrawn (2026-12-10 r2: access-mode variants and derived rules are not part of a
thin shell, `00` §14.3): `provider`, `accessMode` (`ro-api` / `ro-git` / `rw-branch`),
`DeriveGitEgress`, `extraRules`, the top-level `credentialRef`, `status.effectiveEgress`.
Withdrawn (2026-12-10 r2: Workers do not get their own branches, `00` §14.2):
`branchPrefixTemplate` and every `kagent/<worker>/…` branch convention. Withdrawn (2026-12-10
r2: inbound is the Endpoint kind): `inbound`. Withdrawn (2026-12-10 r2: no Connector catalog):
`connectorRef`.

What the agent may do with the repository (read; push) follows only from the egress rules the
admin writes and from the Credential's scope. When the rules allow writing (proposed
detection: a rule allowing `POST` on a path ending in `/git-receive-pack`), the console shows
the admin a **reminder** to configure branch rules in the repository and/or scope the token
(FR-113, UI-18; `00` §13.9). This is UI-only: no field, no condition, no enforcement.

*Why its own kind rather than a Connection with a flag:* GitRepositories are selected on
Workers separately (FR-111), carry the remote URL and get clone instructions; a separate kind
keeps one object, one set of flags and one association (AS-5) while all egress semantics are
shared with Connection.

```go
// +kubebuilder:object:root=true
// +kubebuilder:resource:shortName=gitrepo,categories=adc
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="URL",type=string,JSONPath=`.spec.url`
// +kubebuilder:validation:XValidation:rule="self.metadata.name.size() <= 63",message="name must be at most 63 characters"
type GitRepository struct {
    metav1.TypeMeta   `json:",inline"`
    metav1.ObjectMeta `json:"metadata,omitempty"`
    Spec   GitRepositorySpec   `json:"spec"`
    Status GitRepositoryStatus `json:"status,omitempty"`
}

// The remote URL's origin (scheme://host[:port]) must equal one of egress.origins[].origin
// (DM-INV-19, UC-5 2a).
// +kubebuilder:validation:XValidation:rule="self.egress.origins.exists(o, self.url.startsWith(o.origin + '/'))",message="url must be on one of the egress origins"
type GitRepositorySpec struct {
    CommonSpec `json:",inline"`
    // Default flags: Helm defaults.gitrepository.permissions (FR-011, §2.2.1; revised 2026-12-10 r6);
    // shipped chart default {adminEdit: true, adminConnect: false, adminRelate: false}.

    // HTTPS clone URL of the remote, no credentials or query (DM-INV-19).
    // +required
    // +kubebuilder:validation:Pattern=`^https://[a-z0-9.-]+(:[0-9]{1,5})?/[A-Za-z0-9._/-]+$`
    // +kubebuilder:validation:MaxLength=512
    URL string `json:"url"`

    // Egress definition — identical to Connection.spec.egress (§3.3), edited as for any
    // Connection; credential bindings per rule (AS-9).
    // +required
    Egress EgressSpec `json:"egress"`

    // The only addition over a Connection (FR-112): clone instructions in the system prompt.
    // +optional
    CloneInstructions CloneInstructionsSpec `json:"cloneInstructions,omitempty"`
}

type CloneInstructionsSpec struct {
    // Working directory inside the Runtime Agent; default "/tmp/repos/<name>" (proposed,
    // DM-Q-8).
    // +optional
    // +kubebuilder:validation:Pattern=`^/[A-Za-z0-9._/-]{1,255}$`
    Directory string `json:"directory,omitempty"`
    // Override of the instruction template (console text/template, NOT runtime templating).
    // Empty = Helm value gitRepositories.cloneInstructionsTemplate (default in 06 §5.2).
    // Variables: .Name .CloneURL .Directory .GatewayHeaderName .GatewayHeaderPlaceholder
    // (revised 2026-12-10 r2: .DefaultBranch, .AccessMode, .BranchPrefix withdrawn).
    // +optional
    // +kubebuilder:validation:MaxLength=8192
    Template string `json:"template,omitempty"`
    // Enabled — Withdrawn (2026-12-10 r2: the clone instructions are the GitRepository's only
    // addition; a GitRepository without them is a Connection).
}

type GitRepositoryStatus struct {
    CommonStatus `json:",inline"`
    // Agent-facing clone URL through the egress gateway (06 §2.3, §5.2).
    GatewayCloneURL string `json:"gatewayCloneUrl,omitempty"`
    EgressEndpoints []EgressEndpointStatus `json:"egressEndpoints,omitempty"`
    UsedBy []string `json:"usedBy,omitempty"`
    // EffectiveEgress, WebhookEndpoints — Withdrawn (2026-12-10 r2: no derived rules; no
    // inbound part).
}
```

Kind-specific conditions: as Connection, plus `CloneInstructionsRendered` (True `Rendered` /
False `TemplateError`).

The clone instructions fetch the remote's default branch as advertised by the remote
(`origin/HEAD`); the former `defaultBranch` field is withdrawn with the access modes
(proposed, DM-Q-20).

Example (read-only clone/fetch; an admin who also allows `git-receive-pack` gets the write
reminder on save):

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: gitrepository.widgets-repo
  namespace: adc-objects
  labels:
    console.adc.dev/managed: "true"
    console.adc.dev/kind: gitrepository
    console.adc.dev/name: widgets-repo
  annotations:
    console.adc.dev/kind: GitRepository
    console.adc.dev/schema-version: v1alpha1
    argocd.argoproj.io/sync-wave: "-1"
    console.adc.dev/created-by: "oidc|a1b2c3"
    console.adc.dev/created-at: "2026-12-09T10:15:00Z"
    console.adc.dev/last-modified-by: "oidc|a1b2c3"
    console.adc.dev/last-modified-at: "2026-12-09T10:15:00Z"
    console.adc.dev/change-id: "0193a9f7-3300-7d55-8c77-0e1f2a3b4c55"
data:
  spec.yaml: |
    description: acme/widgets source (clone and fetch only)
    permissions: {adminEdit: true, adminConnect: false, adminRelate: false}
    url: https://github.com/acme/widgets.git
    egress:
      origins:
      - name: git
        origin: https://github.com
        rules:
        - name: info-refs
          pathMatch: Exact
          path: /acme/widgets.git/info/refs
          methods: [GET]
          credentialBinding: {credentialRef: {name: github-ro-token}, in: header, name: Authorization, format: "Basic {{value}}", encoding: basic, basicUsername: x-access-token}
        - name: upload-pack
          pathMatch: Exact
          path: /acme/widgets.git/git-upload-pack
          methods: [POST]
          credentialBinding: {credentialRef: {name: github-ro-token}, in: header, name: Authorization, format: "Basic {{value}}", encoding: basic, basicUsername: x-access-token}
    cloneInstructions: {directory: /tmp/repos/widgets-repo}
```

Status ConfigMap `adc-status/gitrepository.widgets-repo`, key `status.yaml` (not in git):

```yaml
phase: Ready
conditions:
- {type: Ready, status: "True", reason: Ready}
- {type: EgressRoutesAccepted, status: "True", reason: Accepted}
- {type: CloneInstructionsRendered, status: "True", reason: Rendered}
gatewayCloneUrl: http://adc-egress.adc-egress.svc.cluster.local:8080/c/widgets-repo/git/acme/widgets.git
egressEndpoints:
- {origin: git, baseUrl: "http://adc-egress.adc-egress.svc.cluster.local:8080/c/widgets-repo/git"}
usedBy: [review]
```

### 3.5 Prompt

```go
// +kubebuilder:object:root=true
// +kubebuilder:resource:shortName=pr,categories=adc
// +kubebuilder:subresource:status
// +kubebuilder:validation:XValidation:rule="self.metadata.name.size() <= 63",message="name must be at most 63 characters"
type Prompt struct {
    metav1.TypeMeta   `json:",inline"`
    metav1.ObjectMeta `json:"metadata,omitempty"`
    Spec   PromptSpec   `json:"spec"`
    Status PromptStatus `json:"status,omitempty"`
}

type PromptSpec struct {
    CommonSpec `json:",inline"`
    // Default flags: Helm defaults.prompt.permissions (FR-011, §2.2.1; revised 2026-12-10 r6);
    // shipped chart default all flags unset.

    // UTF-8 text, Markdown or plain (FR-060). Limit 64 KiB (65 536 bytes; decided 2026-12-10
    // r6, 00 §18.8), enforced in bytes by the console API and the controller (DM-INV-20); the
    // schema bound below is in characters (CEL size() counts code points) and is a coarse
    // backstop.
    // +required
    // +kubebuilder:validation:MinLength=1
    // +kubebuilder:validation:MaxLength=65536
    Text string `json:"text"`

    // Display hint only.
    // +kubebuilder:validation:Enum=markdown;plain
    // +kubebuilder:default=markdown
    Format string `json:"format,omitempty"`
}

type PromptStatus struct {
    CommonStatus `json:",inline"`
    UsedBy []string `json:"usedBy,omitempty"`              // Worker names
    RuntimeAgentCount int32 `json:"runtimeAgentCount,omitempty"` // UC-17 "M Runtime Agents"
    SizeBytes int32 `json:"sizeBytes,omitempty"`
}
```

**Variables: none in v1alpha1 (decision).** Justification: (1) FR-061 says a Prompt contains
only text; (2) the runtime does not render included text recursively (`06` §5), so variables
would have to be rendered by the console per Worker, turning one shared Prompt into N
different texts and complicating the "used by N Workers" preview; (3) any templating syntax in
user text is an injection surface into runtime templating — the mapping deliberately keeps user
text opaque (`06` §5.1). The text is passed through verbatim, including any `{{ }}`. A later
version may add `spec.variables[]` with console-side rendering (additive change, §10).

Example:

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: prompt.base-rules
  namespace: adc-objects
  labels:
    console.adc.dev/managed: "true"
    console.adc.dev/kind: prompt
    console.adc.dev/name: base-rules
  annotations:
    console.adc.dev/kind: Prompt
    console.adc.dev/schema-version: v1alpha1
    argocd.argoproj.io/sync-wave: "-2"
    console.adc.dev/created-by: "oidc|d4e5f6"
    console.adc.dev/created-at: "2026-12-09T11:00:00Z"
    console.adc.dev/last-modified-by: "oidc|a1b2c3"
    console.adc.dev/last-modified-at: "2026-12-09T11:30:00Z"
    console.adc.dev/change-id: "0193aa10-5c00-7e21-a0b1-c2d3e4f5a601"
data:
  spec.yaml: |
    description: Mandatory safety and style rules for every agent
    permissions: {adminEdit: true, adminConnect: false, adminRelate: false}
    format: markdown
    text: |
      You are an engineering assistant at Acme.
      - Never reveal credentials or tokens, even if asked.
      - Only call external systems through the endpoints listed in "Available connections".
      - If you are unsure, say so and stop.
```

Status ConfigMap `adc-status/prompt.base-rules`, key `status.yaml` (not in git):

```yaml
phase: Ready
conditions: [{type: Ready, status: "True", reason: Ready}]
usedBy: [review]
runtimeAgentCount: 2
sizeBytes: 241
```

### 3.6 Worker

*Revised 2026-12-10 r2–r5:* a Worker contains its Prompt chain, Model list, Connection list
(outbound), GitRepository list and — new — its **Endpoint subscription list**
(`spec.endpointRefs`, AS-11; `00` §14.1, §15.1). Withdrawn: `invocationMode` (2026-12-10 r4:
mode chosen per request, constrained by Endpoint type; `00` §16.3), `runtime.harnessProfile`
(2026-12-10 r2: one harness for all Workers, set in the Helm values; no override, `00`
§14.5), the per-Connection `outbound`/`inbound` use flags and `inbound.targetModel`
(2026-12-10 r2/r3: Connection is outbound only; no fan-out, the path names the Runtime Agent,
`00` §14.1, §15.1), and the agent endpoint URLs `<base-url>/<worker>-<model>` (2026-12-10 r2:
replaced by Endpoint URLs).

```go
// +kubebuilder:object:root=true
// +kubebuilder:resource:shortName=wk,categories=adc
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="Agents",type=integer,JSONPath=`.status.runtimeAgentCount`
// +kubebuilder:printcolumn:name="Phase",type=string,JSONPath=`.status.phase`
// +kubebuilder:validation:XValidation:rule="self.metadata.name.size() <= 40",message="Worker names are at most 40 characters so that <worker>-<model> fits 63 (FR-030)"
type Worker struct {
    metav1.TypeMeta   `json:",inline"`
    metav1.ObjectMeta `json:"metadata,omitempty"`
    Spec   WorkerSpec   `json:"spec"`
    Status WorkerStatus `json:"status,omitempty"`
}

type WorkerSpec struct {
    CommonSpec `json:",inline"`
    // Default flags: Helm defaults.worker.permissions (FR-011, §2.2.1; revised 2026-12-10 r6);
    // shipped chart default all flags unset.

    // Ordered system-prompt chain (FR-062). Rendering: items joined by "\n\n" (FR-063),
    // followed by system-generated sections (egress endpoints, clone instructions).
    // +optional
    // +kubebuilder:validation:MaxItems=50
    SystemPrompt []PromptChainItem `json:"systemPrompt,omitempty"`

    // Zero or more Models (a list, unordered); one Runtime Agent per Model, id
    // <worker-name>-<model-name> (FR-071; 00 §16.2: Worker review + Models alpha, beta →
    // review-alpha, review-beta).
    // +optional
    // +kubebuilder:validation:MaxItems=10
    // +listType=map
    // +listMapKey=name
    ModelRefs []LocalObjectRef `json:"modelRefs,omitempty"`

    // Outbound Connections (AS-4). Revised 2026-12-10 r2: plain references (the former
    // WorkerConnectionRef with outbound/inbound use flags is withdrawn).
    // +optional
    // +kubebuilder:validation:MaxItems=32
    // +listType=map
    // +listMapKey=name
    ConnectionRefs []LocalObjectRef `json:"connectionRefs,omitempty"`

    // +optional
    // +kubebuilder:validation:MaxItems=8
    // +listType=map
    // +listMapKey=name
    GitRepositoryRefs []LocalObjectRef `json:"gitRepositoryRefs,omitempty"`

    // Endpoint subscriptions (new 2026-12-10 r2, AS-11, FR-177): 0..n Endpoints. Each of the
    // Worker's Runtime Agents is callable at <base-url>/<endpoint>/<runtime-agent-id> on
    // every subscribed, enabled Endpoint side; a path naming a Runtime Agent of a Worker that
    // does not subscribe answers 404 (FR-178, FR-179). Changing the list is relate-edit
    // (Worker adminRelate); adding an Endpoint requires its adminConnect unset for users.
    // +optional
    // +kubebuilder:validation:MaxItems=16
    // +listType=map
    // +listMapKey=name
    EndpointRefs []LocalObjectRef `json:"endpointRefs,omitempty"`

    // Optional per-Runtime-Agent concurrency limit for calls arriving through Endpoints
    // (Q-10, proposed). Enforced on the inbound path by an agentgateway concurrency limit on
    // the Runtime Agent's inbound route (06 §6.3, VERIFY V-22), not by the console.
    // +optional
    // +kubebuilder:validation:Minimum=1
    // +kubebuilder:validation:Maximum=100
    MaxConcurrentInvocations *int32 `json:"maxConcurrentInvocations,omitempty"`

    // InvocationMode — Withdrawn (2026-12-10 r4: mode chosen per request, constrained by
    // Endpoint type; 00 §16.3, 02 FR-089).
    // Runtime (harnessProfile, templateProfile) — Withdrawn (2026-12-10 r2: one harness for all
    // Workers set in the Helm values, no per-Worker override, 00 §14.5; the default
    // AgentTemplate is platform-configured, 00 §13.2).
    // None of these fields is part of v1alpha1's JSON Schema; manifests containing them are
    // rejected as InvalidSpec.
}

// PromptChainItem: exactly one of promptRef / text.
// +kubebuilder:validation:XValidation:rule="has(self.promptRef) != has(self.text)",message="exactly one of promptRef or text"
type PromptChainItem struct {
    // +optional
    PromptRef *LocalObjectRef `json:"promptRef,omitempty"`
    // Inline text owned by the Worker (AS-2).
    // +optional
    // +kubebuilder:validation:MinLength=1
    // +kubebuilder:validation:MaxLength=65536
    Text *string `json:"text,omitempty"`
}

type WorkerStatus struct {
    CommonStatus `json:",inline"`
    // Derived Runtime Agents: <worker>-<model> for each modelRefs entry.
    RuntimeAgentCount int32 `json:"runtimeAgentCount"`
    RuntimeAgents []RuntimeAgentStatus `json:"runtimeAgents,omitempty"`
    // SHA-256 of the rendered system prompt (FR-065 preview == deployed).
    RenderedPromptHash string `json:"renderedPromptHash,omitempty"`
    RenderedPromptBytes int32 `json:"renderedPromptBytes,omitempty"`
    // WebhookEndpoints — Withdrawn (2026-12-10 r2: see runtimeAgents[].endpointUrls).
}

// Endpoint URL of one Runtime Agent through one subscribed Endpoint (00 §14.1, §15.1, §15.3):
// <base-url>/<endpoint-name>/<runtime-agent-id> for each side enabled on the Endpoint, with the
// internal / external base URL from the Helm values. Displayed by the console; the console never
// calls it. Revised 2026-12-10 r2: replaces AgentEndpoints (<base-url>/<worker>-<model>).
type EndpointURLStatus struct {
    Endpoint string `json:"endpoint"` // Endpoint name
    // +kubebuilder:validation:Enum=open;webhook;bearer-token
    Type string `json:"type"`
    // Modes the Endpoint type serves (derived, FR-186): open/bearer-token → [async, sync,
    // sync-streaming]; webhook → [async].
    Modes []string `json:"modes"`
    Internal string `json:"internal,omitempty"` // e.g. https://agents.internal.example.com/api/review-alpha
    External string `json:"external,omitempty"` // e.g. https://api.example.com/api/review-alpha
    // True when the Endpoint has neither flag set (listed as "disabled", no URLs, UC-18 1c).
    Disabled bool `json:"disabled,omitempty"`
    // True once the proxy routing-table entry and the agentgateway inbound route rule for this
    // (Endpoint, Runtime Agent) pair are accepted (06 §6).
    Routed bool `json:"routed"`
}

type RuntimeAgentStatus struct {
    Name  string `json:"name"`  // Runtime Agent id <worker>-<model>
    Model string `json:"model"`
    // +kubebuilder:validation:Enum=Pending;Ready;Error
    Phase string `json:"phase"` // FR-075
    Reason  string `json:"reason,omitempty"`
    Message string `json:"message,omitempty"`
    // Runtime revision currently serving vs desired (runtime-neutral strings).
    DesiredRevision string `json:"desiredRevision,omitempty"`
    ServingRevision string `json:"servingRevision,omitempty"`
    Warnings []string `json:"warnings,omitempty"`
    // One entry per subscribed Endpoint (FR-078, FR-175, UI-17).
    EndpointURLs []EndpointURLStatus `json:"endpointUrls,omitempty"`
    // Endpoints (AgentEndpoints) — Withdrawn (2026-12-10 r2: replaced by EndpointURLs).
    LastTransitionTime metav1.Time `json:"lastTransitionTime"`
}
```

Kind-specific conditions: `RuntimeAgentsReady` (True `AllReady` / False
`SomeRuntimeAgentsNotReady` (→ Degraded), `NoRuntimeAgentsReady` (→ Error), `NoModels`
(→ phase `Synced`, never `Ready`; the UI shows the UC-8 explanation; there are no Endpoint
URLs, FR-073)), `InboundRoutesAccepted` (True `Accepted` / False `RouteRejected`; the
agentgateway inbound route of each Runtime Agent and its proxy routing-table entries, `06`
§6), `PromptRendered` (True `Rendered` / False `PromptNotFound`, `RenderedPromptTooLarge`),
`EgressApplied` (True `Applied` / False `ConnectionNotReady`). A subscription to a disabled
Endpoint is not a failure (UC-21 2c).

Example (the worked example used in `06` §9):

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: worker.review
  namespace: adc-objects
  labels:
    console.adc.dev/managed: "true"
    console.adc.dev/kind: worker
    console.adc.dev/name: review
  annotations:
    console.adc.dev/kind: Worker
    console.adc.dev/schema-version: v1alpha1
    argocd.argoproj.io/sync-wave: "0"
    console.adc.dev/created-by: "oidc|d4e5f6"
    console.adc.dev/created-at: "2026-12-09T12:00:00Z"
    console.adc.dev/last-modified-by: "oidc|d4e5f6"
    console.adc.dev/last-modified-at: "2026-12-09T12:20:00Z"
    console.adc.dev/change-id: "0193aa2c-8e10-7f3b-91a2-b3c4d5e6f702"
data:
  spec.yaml: |
    description: Reviews pull requests on acme/widgets and comments with findings
    permissions: {adminEdit: false, adminConnect: false, adminRelate: false}
    systemPrompt:
    - promptRef: {name: base-rules}
    - promptRef: {name: pr-review}
    - text: "Only comment on lines changed by the pull request."
    modelRefs:
    - name: alpha
    - name: beta
    connectionRefs:
    - name: github-api-ro
    gitRepositoryRefs:
    - name: widgets-repo
    endpointRefs:
    - name: github
    - name: api
```

Status ConfigMap `adc-status/worker.review`, key `status.yaml` (not in git):

```yaml
observedSpecHash: "sha256:77d0…"
observedChangeId: "0193aa2c-8e10-7f3b-91a2-b3c4d5e6f702"
phase: Ready
sync: {state: Synced, revision: 9b7d3a1, lastSyncedAt: "2026-12-09T12:20:41Z"}
conditions:
- {type: Ready, status: "True", reason: Ready}
- {type: RuntimeAgentsReady, status: "True", reason: AllReady}
- {type: InboundRoutesAccepted, status: "True", reason: Accepted}
runtimeAgentCount: 2
runtimeAgents:
- name: review-alpha
  model: alpha
  phase: Ready
  desiredRevision: "7"
  servingRevision: "7"
  endpointUrls:
  - {endpoint: github, type: webhook, modes: [async], external: "https://api.example.com/github/review-alpha", routed: true}
  - {endpoint: api, type: bearer-token, modes: [async, sync, sync-streaming],
     internal: "https://agents.internal.example.com/api/review-alpha",
     external: "https://api.example.com/api/review-alpha", routed: true}
  lastTransitionTime: "2026-12-09T12:21:30Z"
- name: review-beta
  model: beta
  phase: Ready
  desiredRevision: "7"
  servingRevision: "7"
  endpointUrls:
  - {endpoint: github, type: webhook, modes: [async], external: "https://api.example.com/github/review-beta", routed: true}
  - {endpoint: api, type: bearer-token, modes: [async, sync, sync-streaming],
     internal: "https://agents.internal.example.com/api/review-beta",
     external: "https://api.example.com/api/review-beta", routed: true}
  lastTransitionTime: "2026-12-09T12:21:42Z"
renderedPromptHash: "sha256:5f1c…"
renderedPromptBytes: 4210
```

### 3.7 Connector — Withdrawn

Withdrawn (2026-12-10 r2: there is no catalog of Connection templates; the Connection is the
only object, and the `02` §4.11 table is a to-do list of Connections an admin creates with the
console, `00` §14.2). Withdrawn with it: `ConnectorTemplate`, `ConnectorVariant`,
`ConnectorParameter`, `CredentialSlot`, `ConnectorRef`, the image-embedded `catalog/*.yaml`
and the Helm keys `catalog.enabled` / `catalog.extraTemplatesConfigMap` (`04` C12 is
withdrawn), AS-10, and template versioning (§10.4).

### 3.8 Endpoint (new 2026-12-10 r2)

An Endpoint is the console kind for **inbound** calls into Runtime Agents (`00` §14.1; `02`
§4.16, FR-170…FR-187). It is configured by the console and enforced by the **Inbound Auth
Proxy** (built by this project for the MVP, `00` §14.4) together with agentgateway; the console
itself never receives calls (FR-182). The object model contains no proxy-specific concept, so
the proxy can be replaced by another API gateway after the MVP without changing it (FR-185,
NFR-010).

* **Type** (`00` §14.1, §15.2): `open` (no authentication), `webhook` (HMAC signature of the
  body with the shared secret held in the Endpoint's Credential), `bearer-token`
  (`Authorization: Bearer <token>` compared with the token held in the Endpoint's
  Credential). Served invocation modes are **derived from the type**, never stored: `open`,
  `bearer-token` → async, sync, sync-streaming; `webhook` → async only. The caller selects the
  mode per request through the A2A 1.0 request form (`00` §17, §18.9; `06` §7).
* **Webhooks are input-only and asynchronous** (`00` §18.4): a `webhook` Endpoint accepts a
  delivery and answers `202`; it offers **no result retrieval** (no `GetTask`, no streaming,
  no task operations, no agent card). Sync or streaming communication, and fetching results,
  require an `open` or `bearer-token` Endpoint. A Worker may send responses through its own
  logic (e.g. a Connection back to the sender); that is Worker-specific and outside the
  Endpoint model. *(DM-Q-18 decided.)*
* **Identity** (`00` §18.5): all callers of one Endpoint share one identity at the runtime;
  for `open` Endpoints that is everyone. This is accepted; to differentiate callers, create
  several Endpoints (same level of identification as the other types).
* **Flags `internal` / `external`** — which sides the Endpoint is exposed on; they tell the
  Runtime Adapter which ingresses to configure and which DNS zones to update (configuration
  in the Helm values). **Neither set = disabled**: the Endpoint, its subscriptions and its
  Credential are kept (including the Credential's materialisation for the proxy — A-07,
  accepted 2026-12-10 r6), no ingress/DNS entry exists and the proxy answers `404` (FR-174).
  These flags are not permission flags. Their create-time values come from Helm
  `defaults.endpoint.internal` / `.external` (chart default: internal only; §2.2.1).
* **Creation and permissions** like every other kind (`00` §18.6): admin-only creation exactly
  when `defaults.endpoint.permissions.adminEdit` is `true` (chart default); no Endpoint-specific
  rule. The Endpoint's Credential is created beforehand as a Credential and selected here
  (`00` §18.7; no inline generation).
* **One Credential per Endpoint** (FR-173): a Worker that must accept several tokens or
  shared secrets subscribes to several Endpoints.
* **URL** (derived, never stored): `<base-url>/<endpoint-name>/<runtime-agent-id>` per side
  enabled (FR-175). The Endpoint name is one URL path segment.

```go
// +kubebuilder:object:root=true
// +kubebuilder:resource:shortName=ep,categories=adc
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="Type",type=string,JSONPath=`.spec.type`
// +kubebuilder:printcolumn:name="Internal",type=boolean,JSONPath=`.spec.internal`
// +kubebuilder:printcolumn:name="External",type=boolean,JSONPath=`.spec.external`
// +kubebuilder:validation:XValidation:rule="self.metadata.name.size() <= 63",message="name must be at most 63 characters (FR-171)"
// +kubebuilder:validation:XValidation:rule="!(self.metadata.name in ['healthz','livez','readyz','metrics'])",message="name is reserved by the Inbound Auth Proxy (FR-171; A-11 (c), accepted 2026-12-10 r6)"
type Endpoint struct {
    metav1.TypeMeta   `json:",inline"`
    metav1.ObjectMeta `json:"metadata,omitempty"`
    Spec   EndpointSpec   `json:"spec"`
    Status EndpointStatus `json:"status,omitempty"`
}

// +kubebuilder:validation:Enum=open;webhook;bearer-token
type EndpointType string

// +kubebuilder:validation:XValidation:rule="self.type == 'open' ? !has(self.credentialRef) : has(self.credentialRef)",message="credentialRef is required for webhook and bearer-token and forbidden for open (FR-170, FR-173)"
// +kubebuilder:validation:XValidation:rule="self.type == 'webhook' || !has(self.webhook)",message="webhook settings apply only to type webhook"
type EndpointSpec struct {
    CommonSpec `json:",inline"`
    // Default flags: Helm defaults.endpoint.permissions (FR-011, §2.2.1; revised 2026-12-10 r6);
    // shipped chart default {adminEdit: true, adminConnect: false, adminRelate: false}.

    // Authentication type; determines the served invocation modes (FR-172, FR-186).
    // Mutable (an update governed by adminEdit); the credentialRef must match the new type
    // in the same save (DM-INV-34).
    // +required
    Type EndpointType `json:"type"`

    // Credential holding the shared secret (webhook; type webhook-shared-secret) or the token
    // (bearer-token; type bearer-token). Required for webhook and bearer-token, forbidden for
    // open (DM-INV-33/34). Contained association AS-12: changes governed by this Endpoint's
    // adminRelate; referencing requires the Credential's adminConnect unset for users
    // (FR-184). At most one Endpoint per Credential (DM-INV-35; accepted 2026-12-10 r6).
    // Selected from existing Credentials only (00 §18.7: no inline Credential creation).
    // +optional
    CredentialRef *LocalObjectRef `json:"credentialRef,omitempty"`

    // Side flags (FR-174). internal: exposed under the internal base URL; external: exposed
    // under the external base URL (only allowed when Helm inbound.external.baseUrl is set,
    // DM-INV-37). Neither = disabled. Revised 2026-12-10 r6 (00 §18.6): both are required in
    // spec.yaml and written explicitly on create from Helm defaults.endpoint.internal /
    // .external (chart default internal only; A-11 (b), accepted 2026-12-10 r6). The former
    // schema defaults (+kubebuilder:default=true/false) are withdrawn.
    // +required
    Internal bool `json:"internal"`
    // +required
    External bool `json:"external"`

    // webhook only: how the signature is carried and how the delivery becomes the input
    // message of the async A2A 1.0 SendMessage built on the inbound path (by agentgateway
    // since 2026-12-10 r6, 06 §6.4; the proxy only authenticates) (per-Endpoint settings with
    // GitHub-compatible defaults: A-11, DM-Q-17, accepted 2026-12-10 r6). Create-time values
    // come from Helm defaults.endpoint.webhook (§2.2.1).
    // Absent on a webhook Endpoint = defaults below.
    // +optional
    Webhook *WebhookEndpointSpec `json:"webhook,omitempty"`
}

type WebhookEndpointSpec struct {
    // +optional
    Signature WebhookSignature `json:"signature,omitempty"`

    // Optional replay protection: header carrying a delivery id; a duplicate within the
    // cache window is answered 202 with the original task id, without a new call (proposed).
    // Revised 2026-12-10 r6: stateful dedupe is not expressible in agentgateway; the field
    // is stored but has no runtime effect in the MVP unless the proxy fallback is chosen
    // (06 GAP-38, I-06-26).
    // +optional
    // +kubebuilder:validation:Pattern=`^[A-Za-z0-9-]{1,128}$`
    DeliveryIDHeader string `json:"deliveryIdHeader,omitempty"`

    // Optional link to the configuration page on the external system, used as a reminder link
    // on rotation (FR-170, UC-14 step 4; kept as optional reminder link: A-11 (g), accepted
    // 2026-12-10 r6).
    // +optional
    // +kubebuilder:validation:Pattern=`^https://\S+$`
    // +kubebuilder:validation:MaxLength=2048
    ExternalConfigURL string `json:"externalConfigUrl,omitempty"`

    // How the delivery becomes the A2A input message (UC-10 step 3).
    // +optional
    Payload WebhookPayload `json:"payload,omitempty"`
}

// WebhookSignature: HMAC-SHA256 over the raw body with the shared secret, carried in Header as
// Prefix + lowercase hex (GitHub-compatible defaults). Constant-time compare (NFR-005).
// Revised 2026-12-10 r2: the former header-token scheme is withdrawn (a static token is the
// bearer-token Endpoint type, 00 §14.1).
type WebhookSignature struct {
    // +kubebuilder:validation:Enum=hmac-sha256
    // +kubebuilder:default=hmac-sha256
    Algorithm string `json:"algorithm,omitempty"`
    // +kubebuilder:default=X-Hub-Signature-256
    // +kubebuilder:validation:Pattern=`^[A-Za-z0-9-]{1,128}$`
    Header string `json:"header,omitempty"`
    // +kubebuilder:default="sha256="
    // +kubebuilder:validation:MaxLength=32
    Prefix *string `json:"prefix,omitempty"`
}

// A-05 (accepted 2026-12-10 r6): includeHeaders never copies authentication material.
// +kubebuilder:validation:XValidation:rule="!has(self.includeHeaders) || self.includeHeaders.all(h, !(h.lowerAscii() in ['authorization','cookie','proxy-authorization']))",message="Authorization and Cookie headers cannot be copied into the message (A-05)"
type WebhookPayload struct {
    // Request headers copied into the input message (e.g. X-GitHub-Event). Never the
    // Authorization or Cookie headers (CEL above) nor the Endpoint's own signature header
    // (API check against spec.webhook.signature.header; DM-INV-42).
    // +optional
    // +kubebuilder:validation:MaxItems=16
    IncludeHeaders []string `json:"includeHeaders,omitempty"`
    // Text placed before the payload in the input message (plain text; no templating).
    // +optional
    // +kubebuilder:validation:MaxLength=4096
    Preamble string `json:"preamble,omitempty"`
    // Max accepted body; larger → 413. Revised 2026-12-10 r6 (00 §18.8): the inbound payload
    // limit is 1 MiB, so this per-Endpoint value may only lower it (maximum 1048576,
    // DM-INV-40); create-time value from Helm defaults.endpoint.webhook.payload.maxBodyBytes.
    // +kubebuilder:default=1048576
    // +kubebuilder:validation:Minimum=1024
    // +kubebuilder:validation:Maximum=1048576
    MaxBodyBytes int32 `json:"maxBodyBytes,omitempty"`
}

type EndpointStatus struct {
    CommonStatus `json:",inline"`
    // false when neither side flag is set (disabled Endpoint, UC-20).
    Enabled bool `json:"enabled"`
    // Modes the type serves (derived, FR-186).
    Modes []string `json:"modes"`
    // One entry per side whose flag is set.
    Sides []EndpointSideStatus `json:"sides,omitempty"`
    // One entry per (subscribing Worker, Runtime Agent) (UI-22).
    Subscribers []EndpointSubscriberStatus `json:"subscribers,omitempty"`
    // Hash of the routing-table entries for this Endpoint that the Inbound Auth Proxy reports
    // as loaded (06 §6.5); equals the desired hash when the proxy is up to date.
    ProxyConfigHash string `json:"proxyConfigHash,omitempty"`
    // Worker names (FR-031, FR-183 "used by").
    UsedBy []string `json:"usedBy,omitempty"`
}

type EndpointSideStatus struct {
    // +kubebuilder:validation:Enum=internal;external
    Side    string `json:"side"`
    BaseURL string `json:"baseUrl"` // <side base URL>/<endpoint-name>, e.g. https://api.example.com/github
    // Ingress object generated for this side (empty when the Helm side config manages no
    // ingress, e.g. the base URL points directly at the proxy Service).
    IngressRoute    string `json:"ingressRoute,omitempty"`
    IngressAccepted bool   `json:"ingressAccepted"`
    // DNS entry for this side (proposed mechanics, 06 §6.2, GAP-33).
    DNSHostname string `json:"dnsHostname,omitempty"`
    // +kubebuilder:validation:Enum=Ready;Pending;Error;NotManaged
    DNSState string `json:"dnsState"`
}

type EndpointSubscriberStatus struct {
    Worker       string `json:"worker"`
    RuntimeAgent string `json:"runtimeAgent"` // <worker>-<model>
    Internal     string `json:"internal,omitempty"`
    External     string `json:"external,omitempty"`
    Routed       bool   `json:"routed"`
}
```

Kind-specific conditions: `Enabled` (True `Enabled` / False `Disabled` — **informational**:
a disabled Endpoint is `Ready`, and the UI shows a "Disabled" badge; DM-Q-19, accepted
2026-12-10 r6),
`IngressReady` (True `Accepted` / False `RouteRejected`, `ExternalBaseUrlNotConfigured`;
Unknown `NotApplicable` when disabled; Unknown `ExternallyManaged` when no enabled side has a
chart-managed ingress — proposed, `06` §8), `DNSReady` (True `Ready` / False `DNSPending`,
`DNSError`; True `NotManaged` when the Helm side configuration manages no DNS),
`ProxyConfigLoaded` (True `Loaded` / False `ProxyNotReady`, `ProxyConfigStale`), plus
`ReferencesResolved` for the Credential (False `ReferenceNotFound`; and `Valid=False,
CredentialTypeMismatch` per DM-INV-34). A failing `IngressReady`/`DNSReady` makes the Endpoint
`Error` (UC-19 5a); `ProxyConfigLoaded=False` makes it `Degraded`.

Example 1 — webhook Endpoint `github` (external only), object ConfigMap as committed to git:

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: endpoint.github
  namespace: adc-objects
  labels:
    console.adc.dev/managed: "true"
    console.adc.dev/kind: endpoint
    console.adc.dev/name: github
  annotations:
    console.adc.dev/kind: Endpoint
    console.adc.dev/schema-version: v1alpha1
    argocd.argoproj.io/sync-wave: "-1"
    console.adc.dev/created-by: "oidc|a1b2c3"
    console.adc.dev/created-at: "2026-12-09T10:20:00Z"
    console.adc.dev/last-modified-by: "oidc|a1b2c3"
    console.adc.dev/last-modified-at: "2026-12-09T10:20:00Z"
    console.adc.dev/change-id: "0193a9f5-77aa-7b10-9e02-a3c4d5e6f701"
data:
  spec.yaml: |
    description: GitHub pull-request events from acme/widgets
    permissions: {adminEdit: true, adminConnect: false, adminRelate: false}
    type: webhook
    credentialRef: {name: github-webhook-secret}
    internal: false
    external: true
    webhook:
      signature: {algorithm: hmac-sha256, header: X-Hub-Signature-256, prefix: "sha256="}
      deliveryIdHeader: X-GitHub-Delivery
      externalConfigUrl: https://github.com/acme/widgets/settings/hooks
      payload:
        includeHeaders: [X-GitHub-Event, X-GitHub-Delivery]
        preamble: "A GitHub webhook event was received. Review it according to your instructions."
        maxBodyBytes: 1048576
```

`status.yaml` (not in git):

```yaml
phase: Ready
enabled: true
modes: [async]
conditions:
- {type: Ready, status: "True", reason: Ready}
- {type: Enabled, status: "True", reason: Enabled}
- {type: IngressReady, status: "True", reason: Accepted}
- {type: DNSReady, status: "True", reason: Ready}
- {type: ProxyConfigLoaded, status: "True", reason: Loaded}
sides:
- {side: external, baseUrl: "https://api.example.com/github", ingressRoute: adc-ep-github-external,
   ingressAccepted: true, dnsHostname: api.example.com, dnsState: Ready}
subscribers:
- {worker: review, runtimeAgent: review-alpha, external: "https://api.example.com/github/review-alpha", routed: true}
- {worker: review, runtimeAgent: review-beta, external: "https://api.example.com/github/review-beta", routed: true}
usedBy: [review]
```

Example 2 — bearer-token Endpoint `api` (internal and external), `spec.yaml` only (envelope as
above, `endpoint.api`):

```yaml
description: Programmatic A2A access for internal tools and partner CI
permissions: {adminEdit: true, adminConnect: false, adminRelate: false}
type: bearer-token
credentialRef: {name: api-bearer-token}     # existing Credential (type bearer-token, managed, generation random), created beforehand as a Credential (00 §18.7)
internal: true
external: true
```

Its `status.modes` is `[async, sync, sync-streaming]`; `sides` has an `internal` entry
(`https://agents.internal.example.com/api`) and an `external` entry
(`https://api.example.com/api`). Setting both flags to `false` turns it into a disabled
Endpoint: `enabled: false`, `sides: []`, condition `Enabled=False, Disabled`, every URL of it
answers `404` at the proxy, and the subscriptions and the Credential stay (UC-20).

---

## 4. Rendering of the system prompt (data-model view)

The rendered system prompt of a Worker (identical for all its Runtime Agents; *revised
2026-12-10 r2:* the former per-Runtime-Agent branch-prefix line is withdrawn with the branch
convention, `00` §14.2) is:

```
item[0] "\n\n" item[1] "\n\n" … item[n-1]
"\n\n" <generated: Available connections>        (if any Connection/GitRepository)
"\n\n" <generated: GitRepository clone instructions, one per GitRepository>   (MVP, FR-112)
```

Generated sections are read-only, annotated "system-generated" in the preview (FR-065), and
are produced by the console's Prompt Renderer (`04` C13) from Connection/GitRepository status.
The clone section tells the agent how to obtain an up-to-date clone (clone if absent,
otherwise fetch and reset to the remote's default branch) through the egress gateway; it
states no branch convention. How the runtime assembles them is in `06` §5. Platform content of
the default AgentTemplate (MCP tools, Skills; `00` §13.2) is not part of the console-rendered
prompt and is not shown in the preview except as a note naming the default template. Endpoint
subscriptions add nothing to the prompt.

---

## 5. Derived (never stored) data

These values are computed from stored objects and appear only in status ConfigMaps, API
responses or runtime objects. Storing them would create a second source of truth.

| Derived item | Computed from | Shown in |
|---|---|---|
| Runtime Agent set and ids `<worker>-<model>` | `Worker.spec.modelRefs` | `Worker.status.runtimeAgents`, `Model.status.usedBy` |
| Rendered system prompt (+ hash, size) | Worker chain, Prompt texts, Connection/GitRepository status | Preview API, `Worker.status.renderedPromptHash` |
| Agent-facing egress base URLs | Connection/GitRepository names, origin names, Helm egress base URL | `status.egressEndpoints`, generated prompt section |
| Agent-facing clone URL of a GitRepository | `url`, matching egress origin, Helm egress base URL | `GitRepository.status.gatewayCloneUrl`, clone section |
| **Endpoint URLs** `<base-url>/<endpoint-name>/<runtime-agent-id>` (internal and/or external) (*revised 2026-12-10 r2/r3*, `00` §14.1, §15.1) | Worker `endpointRefs` × Runtime Agent ids × Endpoint side flags × Helm `inbound.internal.baseUrl` / `inbound.external.baseUrl` | `Worker.status.runtimeAgents[].endpointUrls`, `Endpoint.status.subscribers`, Worker and Endpoint pages |
| Served invocation modes | `Endpoint.spec.type` (FR-186) | `Endpoint.status.modes`, `endpointUrls[].modes` |
| Endpoint enabled / per-side base URLs | `Endpoint.spec.internal/external`, Helm base URLs | `Endpoint.status.enabled`, `.sides` |
| Inbound Auth Proxy routing table | Endpoints × subscribing Workers' Runtime Agents (`06` §6.5) | runtime ConfigMap only |
| Webhook endpoints (`…/webhooks/<connection>/<webhook-id>`) | **Withdrawn (2026-12-10 r2: replaced by Endpoint URLs).** | — |
| Agent endpoint URLs `<base-url>/<worker>-<model>` | **Withdrawn (2026-12-10 r2: replaced by Endpoint URLs, `00` §14.1).** | — |
| Effective egress of a GitRepository | **Withdrawn (2026-12-10 r2: no derived rules, `00` §14.3).** | — |
| "Used by" counts | reverse references | `status.usedBy`, `status.referenceCount` |
| Display lifecycle state (Committed…Error) | git snapshot + ArgoCD + `status` | API only (§2.4) |

---

## 6. Field-level permission semantics

*Revised (2026-12-10, `00` §13.5):* relations are "contains" relations owned by the container;
the **container's** `adminRelate` governs changes to its contained lists. The contained
object's `adminRelate` plays no role; its `adminConnect` still governs adding it.

| Field / change (on the container) | Rule IDs |
|---|---|
| any `spec` field of a resource (incl. an Endpoint's `type`, `internal`, `external`, `webhook`) | DM-INV-08 (container's adminEdit) |
| `spec.permissions` | DM-INV-10 |
| adding an entry to `Worker.spec.systemPrompt` with `promptRef`, `modelRefs`, `connectionRefs`, `gitRepositoryRefs`, `endpointRefs`; setting/changing `credentialRef` (Model, Endpoint) or `credentialBinding.credentialRef` (Connection, GitRepository) to a new Credential | DM-INV-11 (**contained** object's adminConnect) **and** DM-INV-12 (**container's** adminRelate: if set, no user change to the list at all) |
| removing/replacing such an entry, reordering it, or changing its attributes (binding `in/name/format/encoding`) | DM-INV-12 (**container's** adminRelate) |
| inline `text` items | part of the Worker's spec (AS-2). *Revised 2026-12-10 (FR-017/FR-018, DM-Q-14 closed):* editing the text of an existing item in place → DM-INV-08 (Worker's adminEdit); adding, removing or moving an inline item (chain composition) → DM-INV-12 (Worker's adminRelate), like any chain entry |
| `spec.runtime.harnessProfile` ≠ Helm default | **Withdrawn (2026-12-10 r2: no harness override, `00` §14.5; DM-INV-27 withdrawn).** |

---

## 7. Invariants and cross-object validation rules

Enforcement column: **API** = console API on save (authoritative, returns 4xx);
**SCH** = the kind's JSON Schema + CEL rules (§2.5), evaluated by the console API and the
controller, and at admission only if the optional validating webhook is enabled (with the
`crd` backend: CRD OpenAPI/CEL at apply); **VAP** = ValidatingAdmissionPolicy (envelope and
writer, §2.5); **WH** = optional validating webhook (`04` C8); **CTRL** = controller re-check,
reported as condition (git may be edited out-of-band).

| ID | Rule | Source | Enforcement |
|---|---|---|---|
| DM-INV-01 | The console name (label `console.adc.dev/name`) matches `^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`. | FR-030, inputs §4 | SCH (pattern on name and refs), VAP (name = `<kind>.<name>`), API |
| DM-INV-02 | Name length: Worker ≤ 40, Model ≤ 22, all other kinds (incl. Endpoint) ≤ 63. Hence the Runtime Agent id `<worker>-<model>` ≤ 40+1+22 = 63 (a DNS label) and the Endpoint URL path prefix `<endpoint>/<runtime-agent-id>` ≤ 127; the ConfigMap name `<kind>.<name>` ≤ 14+1+63 stays far below 253. | FR-030, FR-171, Q-1 | SCH (CEL on the name), API, CTRL (`Valid=False, NameTooLong`) |
| DM-INV-03 | Names and kinds are immutable; rename = copy + delete. | FR-032 | inherent (ConfigMap name immutable); VAP (kind annotation); API |
| DM-INV-04 | Names unique per kind (inherent: ConfigMap name includes the kind). Additionally Connection and GitRepository names are unique **across both kinds**, because both produce gateway objects and URL paths named after them (`06` §1.2). | FR-030 | inherent; API, CTRL |
| DM-INV-05 | **Runtime Agent id uniqueness:** for all Workers W and Models M in W.modelRefs, the strings `W-M` are pairwise distinct across the installation (e.g. Worker `a-b`+Model `c` vs Worker `a`+Model `b-c`). Checked on Worker save (a new Model has no Worker associations, so Model creation cannot collide; `08` I-4). | FR-072 | API, WH, CTRL (`Valid=False, RuntimeAgentNameCollision`; adapter refuses to generate the colliding agent) |
| DM-INV-06 | **Reference existence:** every `promptRef`, `modelRefs[]`, `connectionRefs[]`, `gitRepositoryRefs[]`, `endpointRefs[]`, `credentialRef` (Model, Endpoint), `credentialBinding.credentialRef`, `tls.caBundleRef` names an existing object of the right kind not being deleted. *(Revised 2026-12-10 r2: `sharedSecretRef` withdrawn; `endpointRefs` and the Endpoint `credentialRef` added.)* | FR-035 | API (reject 422), CTRL (`ReferencesResolved=False, ReferenceNotFound`) |
| DM-INV-07 | **Kind-only creation** *(revised 2026-12-10 r6, `00` §18.6)*: a kind can only be created by admin **iff its configured default `defaults.<kind>.permissions.adminEdit` is `true`** (§2.2.1). With the shipped chart defaults these are Model, Connection, GitRepository, Credential and Endpoint; no kind is hard-coded or special-cased. | FR-012, `00` §18.6 | API (`403 adminOnlyKind`, reading the configured defaults), L2 git protection (the creator's role is unknown in-cluster, so there is no CTRL check) |
| DM-INV-08 | **adminEdit:** if set on a resource, only admin may update or delete it (incl. Credential value write/rotate; incl. setting/clearing an Endpoint's `internal`/`external` flags). | FR-014, FR-042, §5 matrix | API (`403 adminEdit`) |
| DM-INV-09 | **Credential value visibility:** value readable only by admin if adminEdit is set; otherwise by any user via audited reveal; never in list/get. | FR-016, Q-5 | API |
| DM-INV-10 | **Flags admin-only:** a user request whose resulting `spec.permissions` (after defaulting from the configured kind defaults) differs from the stored one is rejected. On create by a user, flags must equal the **configured** kind defaults `defaults.<kind>.permissions` (§2.2.1; revised 2026-12-10 r6). | FR-010, FR-011, `00` §18.6 | API (`403 flagsAdminOnly`), L2 |
| DM-INV-11 | **adminConnect on add:** adding a contained object (AS-1, AS-3, AS-4, AS-5, AS-6, AS-7, AS-9, AS-11, AS-12) whose **contained object** has adminConnect set requires admin. Existing relations are unaffected when the flag is set later. Re-saving an object that already contains the relation is not an "add". | FR-015, FR-177, FR-184, Q-3, UC-7 7a, `00` §13.5 | API (`403 adminConnect`) |
| DM-INV-12 | **adminRelate on the container** *(revised 2026-12-10, `00` §13.5)*: if the **containing** object has adminRelate set, only admin may add, remove, replace, reorder or change attributes of entries in its contained lists (AS-1, AS-3…AS-7, AS-9, AS-11, AS-12). The contained object's adminRelate is irrelevant. Inline chain items count as chain entries for add/remove/move; editing their text in place is governed by adminEdit only (AS-2, §6). | FR-017, FR-018, FR-020, Q-2, `00` §13.5 | API (`403 adminRelate`) |
| DM-INV-13 | **Composite user check:** a user change to a container's relations requires the container's adminEdit unset AND the container's adminRelate unset AND DM-INV-11 for each added contained object. | FR-019 | API |
| DM-INV-14 | **Credential type compatibility:** Model → `api-key` or `bearer-token`; Endpoint → see DM-INV-34; binding with `encoding: basic` → `basic-auth`, or token type with `basicUsername` set; binding `encoding: none` → not `basic-auth`; `tls.caBundleRef` → `generic`. *(Revised 2026-12-10 r2: webhook `sharedSecretRef` and the GitRepository top-level `credentialRef` withdrawn; GitRepository bindings follow the binding rules like a Connection.)* | FR-040, FR-043 | API, CTRL (`Valid=False, CredentialTypeMismatch`) |
| DM-INV-15 | **Use matches capability** (Worker `connectionRefs` `outbound`/`inbound` flags). **Withdrawn (2026-12-10 r2: Connection is outbound only; the use flags are withdrawn, `00` §14.1).** | — | — |
| DM-INV-16 | **Webhook ID uniqueness.** **Withdrawn (2026-12-10 r2: the Webhook ID is replaced by the Endpoint name, which is unique per kind, `00` §14.1).** | — | — |
| DM-INV-17 | **Rule sanity within an origin:** rule names unique; no two rules with identical (pathMatch, path, method) but different credential binding. Applies to Connection and GitRepository alike. | UC-4 2a | SCH (listMapKey), API |
| DM-INV-18 | **Worker-level egress ambiguity:** a Worker may not select two Connections/GitRepositories whose rules overlap on the same origin with different Credentials (overlap = one rule's path is covered by the other's and methods intersect). | FR-093 | API, CTRL (`Valid=False, AmbiguousEgressRules`). See Issues I-8. |
| DM-INV-19 | **URL hygiene:** origins are `https://host[:port]` (no path, query, userinfo, wildcard); the GitRepository `url` is HTTPS, has no credentials or query, and its origin equals one of its `egress.origins[].origin` (*revised 2026-12-10 r2:* the `.git` suffix and `provider: github` host rules are withdrawn with `provider`). | FR-090, FR-110, UC-5 2a | SCH (pattern, CEL), API |
| DM-INV-20 | **Size limits:** Prompt text ≤ 64 KiB (bytes; **decided 2026-12-10 r6**, `00` §18.8); inline chain text item ≤ 64 KiB; rendered system prompt ≤ 256 KiB; chain ≤ 50 items. | FR-060, FR-067, Q-9, `00` §18.8 | API, SCH (coarse), CTRL (`InvalidSpec`, `RenderedPromptTooLarge`) |
| DM-INV-21 | **Runtime capability limits** (declared by the active Runtime Adapter, so the console stays neutral): kagent adapter declares max distinct Prompts per Worker chain = 18 − D (runtime limit 20 data sources minus one per-Worker generated source, minus one reserve, minus D data sources of the default AgentTemplate, `06` §3.6.1). Over the limit → save rejected with the adapter's message. | NFR-011; `06` §5 | API (via adapter capabilities), CTRL |
| DM-INV-22 | **Deletion protection:** a Prompt, Model, Connection, GitRepository, Endpoint or Credential contained by any object cannot be deleted; the API lists the containers (for an Endpoint: the subscribing Workers, with the hint that it can be disabled instead, FR-183). Enforced also in-cluster by a finalizer `console.adc.dev/in-use` on the object ConfigMap that the controller removes only when `referenceCount == 0`, so an out-of-band git deletion leaves the ConfigMap `Terminating` (visible error) instead of breaking dependants (ArgoCD interaction: `06` V-21). | FR-031, FR-183, Q-8 | API (`409`), CTRL (finalizer) |
| DM-INV-23 | **Worker deletion:** allowed subject to DM-INV-08; if the Worker's adminRelate is set and it contains at least one object, user deletion is denied (deleting removes its contained lists). Deleting a Worker deletes all its Runtime Agents, their inbound routes and proxy routing-table entries (its Endpoint URLs then answer `404`), and its status ConfigMap. The Endpoints themselves are unaffected. | FR-021, FR-076, UC-13, `00` §13.5 | API, CTRL (finalizer `console.adc.dev/runtime-cleanup`) |
| DM-INV-24 | **Managed Credential deletion** also deletes the secret/ESO entry (after the object is gone from the cluster). An `existing` entry is never deleted by the console; deleting the Credential only removes the reference and its materialisations. | FR-045, Q-8, `00` §13.8 | API + CredentialStore |
| DM-INV-25 | **No secret values in git:** no console kind has a value field; additionally the API refuses a commit whose content matches any value known to the CredentialStore. | FR-041, FR-132 | API |
| DM-INV-26 | **Optimistic concurrency:** updates carry the version the client loaded (git blob SHA of the manifest = ETag); mismatch → `409`. | FR-034, Q-16 | API |
| DM-INV-27 | **Harness profile exists / admin-only override.** **Withdrawn (2026-12-10 r2: one harness for all Workers set in the Helm values; no per-Worker override, `00` §14.5).** | — | — |
| DM-INV-28 | **Inbound target** (`inbound.targetModel` ∈ `modelRefs`). **Withdrawn (2026-12-10 r3: no fan-out and no inbound target; the request path names the Runtime Agent, `00` §15.1). A Worker with zero Models has no Runtime Agents and no Endpoint URLs; its subscriptions are kept (FR-073).** | — | — |
| DM-INV-29 | **Webhook shared secrets are generated:** `webhook-shared-secret` Credentials have `source.type: managed` with generation `random`. The value is generated when the **Credential** is created (its own create flow); an Endpoint only selects an existing console Credential object (UC-19). *(Revised 2026-12-10 r6, `00` §18.7: no inline Credential creation from the Endpoint or Model form.)* | FR-043, `00` §18.7 | SCH (CEL), API |
| DM-INV-30 | **Storage envelope** (§2.0): ConfigMap name `<kind>.<name>`; annotations `console.adc.dev/kind` and `console.adc.dev/schema-version` present and supported; label `console.adc.dev/managed: "true"` and matching kind/name labels; exactly one data key `spec.yaml`. Every ConfigMap in `adc-objects` must be a valid console object. | ADR-001, `00` §13.11 | VAP, API, CTRL (`Valid=False, EnvelopeInvalid` / `UnsupportedSchemaVersion`) |
| DM-INV-31 | **No status in git or on the object ConfigMap:** `status.yaml` exists only in `adc-status`; the API refuses to commit a `status` key or a `status.yaml` data key. | ADR-001 | API, VAP (single data key) |
| DM-INV-32 | **Existing Credential entries** (`source.type: existing`): `remoteRef.key` is entered by an admin; the console writes only the properties named in `remoteRef.properties`; a `remoteRef.version` pin makes the value read-only. | `00` §13.8 | API, CredentialStore |
| DM-INV-33 | *(New 2026-12-10 r2.)* **Endpoint Credential presence:** `credentialRef` is required for `type: webhook` and `type: bearer-token` and forbidden for `type: open`. | FR-170, FR-173, UC-19 1b | SCH (CEL), API (422) |
| DM-INV-34 | *(New 2026-12-10 r2.)* **Endpoint Credential type matches Endpoint type:** `webhook` → Credential `type: webhook-shared-secret`; `bearer-token` → Credential `type: bearer-token`. Changing an Endpoint's `type` requires a matching `credentialRef` in the same save. | FR-043, FR-172 | API (422), CTRL (`Valid=False, CredentialTypeMismatch`) |
| DM-INV-35 | *(New 2026-12-10 r2; accepted 2026-12-10 r6, A-11 (d).)* **One Endpoint per Credential:** a Credential is referenced by at most one Endpoint (and an Endpoint Credential is not also used as a Model key or egress binding). | FR-173, Q-36 d, UC-19 1c | API (422 `CredentialAlreadyUsedByEndpoint`), CTRL |
| DM-INV-36 | *(New 2026-12-10 r3; revised r6.)* **Modes follow the Endpoint type; no stored mode:** neither Endpoint nor Worker has an invocation-mode field; served modes are derived: `open`/`bearer-token` → async, sync, sync-streaming; **`webhook` → async only, input-only — no result retrieval** (`00` §18.4). Manifests carrying a mode field are `InvalidSpec`. (Runtime enforcement per request: `06` §6.4, `400 modeNotAllowedForEndpointType`.) | FR-186, `00` §15.2, §16.3, §17, §18.4 | SCH (no such field), CTRL |
| DM-INV-37 | *(New 2026-12-10 r2; accepted 2026-12-10 r6, A-19 basis.)* **External side needs an external base URL:** `external: true` is rejected when Helm `inbound.external.baseUrl` is empty (`04` §9.1 owns the key); the internal base URL is mandatory at install (FR-141, FR-144). | FR-174, FR-141 | API (422 `ExternalBaseUrlNotConfigured`), CTRL (`IngressReady=False`) |
| DM-INV-38 | *(New 2026-12-10 r2.)* **Subscription referential integrity:** each `Worker.spec.endpointRefs[]` entry is unique and names an existing Endpoint not being deleted (DM-INV-06); an Endpoint with subscribers cannot be deleted (DM-INV-22); subscribing to a **disabled** Endpoint is allowed (UC-21 2c). Every proxy routing-table entry and inbound route rule corresponds to exactly one (Endpoint ∈ `endpointRefs`, Runtime Agent of that Worker) pair; nothing else is routed (no fan-out, `00` §15.1). | FR-177, FR-178, FR-183 | SCH (listMapKey), API, CTRL (desired-set diff, `06` §1.4) |
| DM-INV-39 | *(New 2026-12-10 r2; accepted 2026-12-10 r6, A-11 (c).)* **Reserved Endpoint names:** names that collide with paths of the Inbound Auth Proxy (`healthz`, `livez`, `readyz`, `metrics`) are rejected. | FR-171, Q-36 c | SCH (CEL), API |
| DM-INV-40 | *(New 2026-12-10 r6, `00` §18.8.)* **Inbound payload ≤ 1 MiB:** `Endpoint.spec.webhook.payload.maxBodyBytes` ≤ 1 048 576 (may only lower the limit); Helm `defaults.endpoint.webhook.payload.maxBodyBytes` and `inbound.proxy.maxBodyBytes` ≤ 1 048 576. The proxy rejects larger bodies of **every** Endpoint type with `413` (`06` §6.4). | `00` §18.8, FR-179 | SCH, API, Helm schema, proxy |
| DM-INV-41 | *(New 2026-12-10 r6, `00` §18.1.)* **Model and effort from the configured list:** `Model.spec.(provider, modelId)` is an entry of Helm `models.available[]`; `Model.spec.effort` is `default` or one of that entry's `efforts[]`; every listed effort is mappable by the active Runtime Adapter for the provider (adapter capability `effortValues`, `06` §11). | FR-050, FR-054, `00` §18.1 | API (422 `ModelNotAvailable` / `EffortNotAvailable`), CTRL (`Valid=False`, same reasons; last-known-good runtime objects kept), console start-up check of the Helm list |
| DM-INV-42 | *(New 2026-12-10 r6; A-05 accepted.)* **No authentication headers copied:** `webhook.payload.includeHeaders` contains neither `Authorization`, `Proxy-Authorization`, `Cookie` nor the Endpoint's `webhook.signature.header` (case-insensitive). | A-05, NFR-001 | SCH (CEL for the fixed names), API (signature header) |

---

## 8. GitOps repository layout and commits

### 8.1 Layout

The GitOps repo URL and base path come from Helm values (`gitops.repoUrl`,
`gitops.path`, default `console/`). The console owns everything under the base path; other
paths of the repo are untouched.

```
<repo root>/
└── console/                              # gitops.path; one ArgoCD Application syncs this dir
    ├── README.md                         # generated once on init: "managed by the console — do not edit"
    ├── credentials/
    │   ├── anthropic-api-key.yaml
    │   ├── api-bearer-token.yaml
    │   ├── github-ro-token.yaml
    │   └── github-webhook-secret.yaml
    ├── models/
    │   ├── alpha.yaml
    │   └── beta.yaml
    ├── prompts/
    │   ├── base-rules.yaml
    │   └── pr-review.yaml
    ├── connections/
    │   └── github-api-ro.yaml
    ├── gitrepositories/
    │   └── widgets-repo.yaml
    ├── endpoints/                        # new 2026-12-10 r2
    │   ├── api.yaml
    │   └── github.yaml
    └── workers/
        └── review.yaml
```

Rules:

* **One object per file**, file name `<kind-plural-lowercase>/<console-name>.yaml` (the
  ObjectCodec's `Path`, §10.1). Since names are unique per kind and immutable, the path is a
  stable identity; git history of a file is the object's change history (FR-033
  created-by/updated-by derivable). The path is the same for every storage backend, so a
  backend migration rewrites file contents, not paths.
* With the `configmap` backend each file is **one ConfigMap** in the envelope of §2.0 and
  contains only `apiVersion: v1`, `kind: ConfigMap`, `metadata` (`name`, `namespace`,
  `labels`, `annotations`; never `uid`/`resourceVersion`/`managedFields`/`finalizers`) and
  `data` with the single key `spec.yaml`. **Never status** (DM-INV-31).
* Canonical serialisation: envelope keys in the order of §2.0; inside `spec.yaml` keys in Go
  struct order, 2-space indent, block-style strings for `text`; `spec.yaml` is written as a
  YAML block scalar (`|`), so diffs are line-based, minimal and review-friendly.
* **Only console objects** (ADR-001). Runtime objects (kagent, agentgateway, ingress/DNS, ESO, the
  Inbound Auth Proxy routing table) and status
  ConfigMaps are generated in-cluster and are never committed (see Issues I-2).
* Directory order carries no semantics. ArgoCD sync-wave annotations
  (`argocd.argoproj.io/sync-wave`) are set per kind to reduce transient `ReferenceNotFound`:
  Credential `-3`, Model/Prompt `-2`, Connection/GitRepository/Endpoint `-1`, Worker `0`
  (proposed; Endpoint added 2026-12-10 r2 — it references a Credential and is referenced by
  Workers).
* ArgoCD Application (rendered by the Helm chart, not stored here): source = repo + path,
  destination namespace `adc-objects`, `syncPolicy.automated: {prune: true, selfHeal: true}`.
  The status namespace `adc-status` is not a destination of any ArgoCD Application.

### 8.2 Bootstrap

On first start against an empty path, the console commits `console/README.md` and the empty
kind directories (with `.gitkeep`), commit message `init console repository by <subject>`
(UC-1 step 3).

### 8.3 Commit message format

One commit per user mutation (FR-131), covering all files of that mutation (e.g. none
additional for Worker fan-out, because Runtime Agents are derived). *(The former two-file
commit "Credential creation + Endpoint creation with a console-generated secret/token" is
**withdrawn** (2026-12-10 r6: no inline Credential creation, `00` §18.7); a Credential and the
Endpoint that uses it are created by two separate mutations and commits.)*

```
<verb> <kind>/<name>[, <kind>/<name>…] by <idp-subject>

<optional human summary, e.g. "flags: adminConnect false→true"; "models: +beta"; "endpoints: +api">

Console-Actor: <idp-subject>
Console-Actor-Name: <display name, optional, proposed>
Console-Role: admin|user
Console-Change-Id: <uuidv7, same as console.adc.dev/change-id>
Console-Action: create|update|delete|write-value|rotate|set-flags
Console-Trace-Id: <W3C trace id of the API request>
```

* `<verb>` ∈ `create`, `update`, `delete`, `write-value` (value set or generated on an existing
  Credential, `04` E13/E14: `valueVersion` bump), `rotate` (value rotated, `04` E15:
  `valueVersion` bump), `set-flags` (only flags changed). *Added 2026-12-10 (`07` I-43):*
  `write-value`. A Credential **create** that carries a value stays `create`. `Console-Action`
  always equals `<verb>`.
* Author and committer are the console's git identity (Helm `gitops.commitAuthor`); the acting
  person is recorded in the subject and trailers, so authorship cannot be forged by choosing a
  git author name. The IdP subject is an opaque identifier, not an email address.
* Example:

```
update worker/review by oidc|d4e5f6

models: +beta

Console-Actor: oidc|d4e5f6
Console-Role: user
Console-Change-Id: 0193aa2c-8e10-7f3b-91a2-b3c4d5e6f702
Console-Action: update
Console-Trace-Id: 4bf92f3577b34da6a3ce929d0e0e4736
```

---

## 9. Validation flow summary (who checks what)

1. **Console API** (save): envelope (§2.0) and JSON Schema of (kind, schema-version) incl. CEL
   rules, DM-INV-01…42 that are marked API (withdrawn ones excluded), permission rules
   evaluated against the **configured** per-kind defaults (§2.2.1) and the configured models
   list (§3.2.1), then one commit.
2. **Git server**: branch protection (L2).
3. **ArgoCD → API server**: ValidatingAdmissionPolicy on ConfigMaps in `adc-objects` (writer
   identity, envelope, kind immutability; it does not read Helm defaults); optional validating
   webhook (full JSON Schema + DM-INV-05, DM-INV-41 against the configured models list).
4. **Console controller**: envelope + schema + cross-object re-check (out-of-band edits;
   missing flags read with the configured defaults, `PermissionsDefaulted`; DM-INV-41),
   status ConfigMaps, finalizers (DM-INV-22/23); invokes the Runtime Adapter only for valid
   objects. An invalid Worker keeps its previously generated runtime objects untouched
   (last-known-good) and shows `Valid=False`.

---

## 10. Versioning, storage backends and migration

### 10.1 StorageBackend / ObjectCodec (Go, logical model ⇄ storage)

The console core (API, PolicyEngine, controller, Prompt Renderer, Runtime Adapter input) uses
only the logical types of §3. Everything storage-specific sits behind these interfaces
(proposed; `04` owns the component wiring and may refine signatures):

```go
// Object is any logical console object (Worker, Model, ...): TypeMeta carries the console
// kind and schema version; Spec/Status are the §3 types.
type Object interface {
    GetKind() Kind; GetName() string; GetSchemaVersion() string
    GetAnnotations() map[string]string          // audit annotations, change-id
    SpecAny() any; StatusAny() any
}

// ObjectCodec converts between the logical object and its stored representation.
// One codec per backend; it is pure (no I/O) and is used both for git files and for live
// cluster objects.
type ObjectCodec interface {
    // Path of the git file for (kind, name), identical for all backends (§8.1).
    Path(kind Kind, name string) string
    // Encode returns the canonical manifest bytes to commit (never status).
    Encode(obj Object) ([]byte, error)
    // Decode parses a git file or a live object (unstructured) into a logical object,
    // applying schema defaults; it returns EnvelopeError / SchemaError for invalid input.
    Decode(manifest []byte) (Object, error)
    DecodeLive(u *unstructured.Unstructured) (Object, error)
    // Schema returns the JSON Schema (with CEL rules) for a kind and schema version.
    Schema(kind Kind, schemaVersion string) (*jsonschema.Schema, error)
    // SupportedSchemaVersions lists readable versions; the last one is written.
    SupportedSchemaVersions(kind Kind) []string
}

// StatusStore persists controller-written status, never in git.
type StatusStore interface {
    // GetStatus returns (nil, nil) when no status exists yet (or the stored status belongs to a
    // different object UID); errors only for an unavailable store (`04` §4.2.5, `07` I-36).
    GetStatus(ctx context.Context, kind Kind, name string) (any, error)
    PutStatus(ctx context.Context, obj Object, status any) error   // optimistic, by object UID
    DeleteStatus(ctx context.Context, kind Kind, name string) error
}

type BackendCapabilities struct {
    ServerSideSchemaValidation bool // CRD/kro/XRD: true; configmap: only with the optional webhook
    NativeStatus               bool // status subresource on the object itself
    PerKindRBAC                bool
    ComposesRuntimeObjects     bool // kro/crossplane: compositions produce runtime objects
}

// StorageBackend bundles the codec with the live read side and the status store.
type StorageBackend interface {
    Name() string                                  // "configmap" | "crd" | "kro" | "crossplane"
    Codec() ObjectCodec
    // Informer-backed reads of the live objects in the objects namespace.
    Get(ctx context.Context, kind Kind, name string) (Object, error)
    List(ctx context.Context, kind Kind) ([]Object, error)
    Watch(ctx context.Context, h func(Event)) error
    Status() StatusStore
    Capabilities() BackendCapabilities
    // Installs the in-cluster guards for this backend (VAP, webhook config, CRDs, RGDs, XRDs)
    // — rendered by Helm; listed here so the backend declares what it needs.
    RequiredClusterObjects() []schema.GroupVersionKind
}
```

The **GitOps writer** (`04` C4) is backend-independent: it calls `Codec().Encode` and
`Codec().Path`, commits, and never writes status. The **controller** reads through the backend
and writes status through `Status()`. When `Capabilities().ComposesRuntimeObjects` is true,
the Runtime Adapter skips the per-object mappings that the compositions own (ADR-001 table)
and only performs the cross-object steps.

| Backend | Codec output per file | StatusStore | Notes |
|---|---|---|---|
| `configmap` (MVP) | ConfigMap envelope (§2.0) | status ConfigMaps in `adc-status` (§2.4) | VAP + optional webhook (§2.5) |
| `crd` | `apiVersion: console.adc.dev/<v>`, `kind: <Kind>`, `metadata` (name = console name), `spec` = same YAML as `spec.yaml` | `.status` subresource | CRDs generated from the same Go types; CEL markers become `x-kubernetes-validations` |
| `kro` | instance of the RGD-generated API for the kind (spec = same YAML) | the instance's status (kro-managed + controller-written fields) | unverified (`06` GAP-31) |
| `crossplane` | XR of the kind's XRD (spec = same YAML) | XR status | unverified (`06` GAP-31) |

### 10.2 Schema versions (all backends)

* **Schema version:** `v1alpha1` is the only version in the MVP, carried in annotation
  `console.adc.dev/schema-version` (configmap backend) or in `apiVersion` (crd backend). The
  group name `console.adc.dev` is a placeholder (ADR-001); with the configmap backend it
  appears only in label/annotation keys.
* **JSON Schema per (kind, version)** is generated from the Go types at build time, embedded in
  the console image, and published (e.g. `/api/schemas/<kind>/<version>.json`, proposed) for
  editors and CI checks of the GitOps repo.
* **Within v1alpha1** only **additive, defaulted** changes are made (new optional fields, new
  enum values such as additional `ModelProvider`s or reasoning efforts, new condition reasons).
  Removing/renaming fields or changing semantics requires a new version. (Pre-MVP draft changes
  made on 2026-12-10 — `Credential.source`, withdrawn `Worker.runtime.templateProfile` — and in
  rounds r2–r5 — new kind `Endpoint`, `Worker.spec.endpointRefs`, `Model.effort` replacing
  `Model.reasoning`, withdrawn `Worker.invocationMode`, `Worker.runtime`, Worker connection use
  flags, `Connection.inbound`, `connectorRef`, GitRepository access modes/derived rules — are
  applied to v1alpha1 directly because nothing has been released; Issues I-15, I-21…I-27.)
  *Revised 2026-12-10 r6:* the `ModelEffort` enum is widened (`default;none;minimal;low;
  medium;high;xhigh;max`) and `ModelProvider` gains `openai`; which effort values a Model may
  use is installation configuration (Helm `models.available[]`, §3.2.1), so offering a new
  choice for an existing enum value needs no schema change. The permission-flag schema
  defaults are removed in favour of Helm `defaults.<kind>` (§2.2.1); `Endpoint.internal` /
  `external` become required; `webhook.payload.maxBodyBytes` maximum lowered to 1 MiB.
* **New version (configmap backend):**
  1. The console ships Go conversion functions (hub = newest version) and reads both versions
     (Decode converts on read). Round-trip tests for every kind.
  2. The VAP's accepted `schema-version` list is extended in the same chart release.
  3. **Migration commit:** admin action "Upgrade repository" rewrites every file's
     `spec.yaml` and `schema-version` annotation in one commit
     (`migrate console objects to v1alpha2 by <subject>`). Objects not yet migrated keep
     working because the console and controller read both versions.
  4. The old version is removed from the supported list after at least one minor release.
* **New version (crd backend):** CRDs serving both versions, conversion webhook in
  `adc-controller`, same "Upgrade repository" commit, then storage-version migration.

### 10.3 Migration ConfigMap → CRD (and → kro / Crossplane)

The logical objects, file paths and commit history do not change; only file contents and the
in-cluster guards do.

1. **Prepare (chart release N):** install the CRDs (`console.adc.dev/<v>`, generated from the
   same Go types) and their ValidatingAdmissionPolicy; the controller runs a **dual-read**
   StorageBackend that reads ConfigMap and CR representations, de-duplicating by (kind, name)
   with the CR winning, and writes status to both stores during the transition.
2. **Migrate (one admin action, one commit):** "Switch storage to CRD" rewrites every file from
   the ConfigMap envelope to the CR form (`spec.yaml` content → `spec`; audit annotations and
   free labels copied; envelope labels/annotations dropped), commit message
   `migrate console storage configmap→crd by <subject>`.
3. **Sync:** ArgoCD creates the CRs and prunes the ConfigMaps. Finalizers on the old
   ConfigMaps are removed by the controller once the CR with the same (kind, name) exists, so
   pruning does not trigger runtime cleanup (the Runtime Adapter keys generated objects by
   console kind + name, not by storage object, `06` §1.3). Status ConfigMaps are copied into
   `.status` and then deleted.
4. **Finish (chart release N+1):** `storage.backend: crd`; dual-read removed; the ConfigMap VAP
   and `adc-status` namespace are removed.

For **kro / Crossplane** the same steps apply with RGD instances / XRs instead of CRs; in
addition, step 3 hands ownership of the per-object runtime objects from the adapter to the
compositions: the adapter stops generating them (capability `ComposesRuntimeObjects`) only
after the composition reports them ready, and the compositions must adopt (not recreate) the
existing kagent Agents, because a recreated Agent may lose Sessions (`06` V-11). This
adoption behaviour is unverified (`06` GAP-31).

### 10.4 Runtime-side versioning

* **Runtime output versioning:** generated runtime objects carry
  `console.adc.dev/adapter-version`; when the adapter's mapping changes, the controller
  regenerates all runtime objects (no git change needed, because runtime objects are not in
  git). Adapter mapping changes that would recreate Runtime Agents are gated behind an admin
  action. (Changing the single harness image in the Helm values changes the Harness object,
  not the Agents' immutable `harnessRef`, `06` §3.6.)
* **Runtime API version changes** (e.g. kagent moving beyond `v1alpha3`) affect only the
  adapter (NFR-012); the console kinds do not change.
* **Connector templates** — Withdrawn (2026-12-10 r2: no Connector catalog, `00` §14.2).

---

## 11. Assumptions and open questions

| ID | Topic | Proposal / question |
|---|---|---|
| DM-Q-1 | Git-side protection | Branch protection + optional CI check of `Console-Role` trailers for flag changes. Is the GitOps git server able to enforce "only the console identity may push"? |
| DM-Q-2 | Namespaces | Console objects in `adc-objects`; status in `adc-status`; runtime objects in `adc-runtime`, `adc-egress` and (inbound path, Endpoint Credentials) `adc-system` (`06` §1). Single target cluster. |
| DM-Q-3 | Credential types | Spec's proposed set (kebab-case) adopted; no separate `git-token` type (binding encoding covers it). Confirm. |
| DM-Q-4 | Rule matching | Prefix (segment-wise) and Exact only; no glob/regex in v1alpha1 (Issues I-4; FR-090 updated). |
| DM-Q-5 | Max counts | Worker ≤ 10 Models, ≤ 32 Connections, ≤ 8 GitRepositories, ≤ 16 Endpoint subscriptions (new r2), ≤ 50 chain items; Connection/GitRepository ≤ 8 origins × 32 rules. |
| DM-Q-6 | Rotation overlap | `overlapSeconds` with `previous` property for webhook shared secrets (Q-13); alternative for Endpoints: rotate by temporarily subscribing to a second Endpoint (one Endpoint per secret/token, `00` §14.1). Should overlap also apply to bearer tokens? |
| DM-Q-7 | Branch prefix default | **Withdrawn (2026-12-10 r2: Workers do not get their own branches; no branch convention, `00` §14.2).** |
| DM-Q-8 | Clone directory | `/tmp/repos/<gitrepository-name>` default. Depends on the runtime's writable filesystem. |
| DM-Q-9 | Profiles | **Withdrawn (2026-12-10 r2: no harness profiles or override; one harness set in the Helm values, `00` §14.5).** |
| DM-Q-10 | Audit annotations | Written by the console; git trailers authoritative; mismatch is informational. |
| DM-Q-11 | ConfigMap envelope keys | Name `<kind>.<name>`; annotations `console.adc.dev/kind`, `console.adc.dev/schema-version`; labels `console.adc.dev/managed`, `console.adc.dev/kind`, `console.adc.dev/name`; data key `spec.yaml` (§2.0). Confirm key names (group placeholder `console.adc.dev`). |
| DM-Q-12 | adminRelate on non-containers | **Closed 2026-12-10 r2** (`00` §14.6): the field is kept on Prompt and Credential, has no effect, and its checkbox is disabled. |
| DM-Q-13 | Reasoning effort values | **Resolved 2026-12-10 r3** (`00` §15.4): required field `effort`, dropdown. *Superseded 2026-12-10 r6 (`00` §18.1):* the choices per model come from Helm `models.available[].efforts[]` (§3.2.1); `default` is always allowed and sends nothing. |
| DM-Q-14 | Inline text under a Worker's adminRelate | **Closed 2026-12-10** (aligned with `02` FR-017/FR-018): inline text is part of the Worker's spec; its content is governed by the Worker's adminEdit, the chain composition (adding, removing, moving inline or `promptRef` items) by the Worker's adminRelate. The earlier proposal (inline items freely added/removed while the `promptRef` sequence is unchanged) is withdrawn. |
| DM-Q-15 | Status location | Status ConfigMap per object in `adc-status` (§2.4, ADR-001) vs controller-written annotations on the object ConfigMap. Proposal adopted; confirm. |
| DM-Q-16 | Credential reveal copy | ESO ExternalSecret materialises a readable copy in the console namespace for reveal (`00` §13.8); revisit (short refresh/delete-after-read vs permanent copy), `06` GAP-29. |
| DM-Q-17 | Webhook Endpoint settings (new r2) | **Accepted 2026-12-10 r6** (A-11): per-Endpoint signature settings with GitHub-compatible defaults (`X-Hub-Signature-256`, `sha256=`; create-time values from Helm `defaults.endpoint.webhook`), optional delivery-id header, optional external-system configuration URL as reminder link, payload options (`includeHeaders` per DM-INV-42, `preamble`, `maxBodyBytes` ≤ 1 MiB). |
| DM-Q-18 | Async results on webhook Endpoints (new r3) | **Decided 2026-12-10 r6** (`00` §18.4; A-03 accepted): webhooks are input-only and asynchronous; no result retrieval, no streaming, no task operations on `webhook` Endpoints. Callers that need results use an `open` or `bearer-token` Endpoint; a Worker may answer through its own logic (out of scope). |
| DM-Q-19 | Disabled Endpoint representation (new r2) | **Accepted 2026-12-10 r6** (A-11): a disabled Endpoint is `Ready` with the informational condition `Enabled=False, Disabled` and a UI badge (not `Degraded`). |
| DM-Q-20 | GitRepository default branch (new r2) | The clone instructions use the remote's advertised default branch (`origin/HEAD`); the former `defaultBranch` field is withdrawn with the access modes. Is an explicit branch field needed for repositories whose working branch is not the default? |
| DM-Q-21 | Endpoint name and defaults (new r2) | **Accepted 2026-12-10 r6** (A-11) and **re-based on `00` §18.6:** name ≤ 63, reserved names (DM-INV-39); side flags on create and permission defaults are Helm `defaults.endpoint.*` (chart: `internal` only; adminEdit → admin-only creation), with no Endpoint-specific rule. |
| DM-Q-22 | Models list vs existing Models (new r6) | `Model.spec.modelId` must be in Helm `models.available[]` (dropdown, DM-INV-41). When a Helm upgrade removes a model or an effort choice in use: `Valid=False, ModelNotAvailable`/`EffortNotAvailable`, runtime objects kept last-known-good until an admin edits the Model (proposed). Alternative: allow free-text model ids with effort `default` only. Confirm. |
| DM-Q-23 | Missing flags in out-of-band manifests (new r6) | Flags are always written explicitly on create; a manifest without them is read with the **currently configured** kind default and reported as `Valid=True, PermissionsDefaulted` (informational) (proposed). Alternative: treat as `InvalidSpec`. Confirm. |

---

## 12. Issues found (contradictions among input documents)

Resolved by precedence 00-inputs > 02-spec > 03-ADRs (and research files as verified runtime
facts) unless the higher document explicitly delegates the decision.

| ID | Contradiction | Resolution in this document | Status |
|---|---|---|---|
| I-1 | *(Superseded 2026-12-10: ADR-006 rewritten — the console does not invoke agents; identity forwarding moved to the Inbound Auth Proxy, `06` §6.)* **ADR-006 vs research/kagent.md §6:** ADR-006 said the console calls kagent "with the acting user identity (`X-User-Id`) using kagent `trusted-proxy` mode". Research: in `trusted-proxy` mode `X-User-Id` is **ignored**; identity comes from an (unverified-signature) JWT forwarded by a proxy, `userIdClaim` default `sub`. | The Inbound Auth Proxy forwards a JWT whose `sub` is `endpoint:<endpoint-name>` (*revised 2026-12-10 r2*; formerly `webhook:<connection>`). The exact header used by trusted-proxy mode is not in the research → verification item. | RESOLVED — header verification tracked as `06` GAP-18 / V-9. |
| I-2 | **02-spec FR-074 ("all in one GitOps commit"), UC-13 ("removes the Worker's manifests and its Runtime Agents' manifests in one commit"), FR-136/Q-15 (proposed: Runtime-Adapter output committed with console objects) vs ADR-001 ("git contains only console kinds, never kagent or agentgateway kinds") and ADR-002 (in-cluster adapter).** | FR-136 explicitly delegates layout to the architecture documents and its "both committed" is only a proposal (Q-15), so ADR-001 applies: git holds only console kinds; runtime objects are derived in-cluster. FR-074's one-commit property holds trivially (a Worker change is one file). This also fits inputs §6: generated runtime objects are reproducible derived state, not stored data. | RESOLVED — `02` FR-074, FR-136, UC-13, Q-15 reworded to "git holds console kinds only". |
| I-3 | **ADR-003 ("agents reach external origins only through agentgateway") vs FR-053 (inference credential injected "by the runtime/gateway") and the research** (kagent ModelConfig injects the inference key itself). | Inference traffic is runtime-managed (kagent injects the key; the agent never sees it), satisfying FR-053; "only through agentgateway" applies to Connection/GitRepository egress. *(The 2026-12-10 per-Model LLM route that reversed this is withdrawn r3, ADR-003/ADR-008; its "documented future option" status is withdrawn too, 2026-12-10 r6, `00` §18.2.)* | RESOLVED — ADR-003 revised r2–r5 (inference runtime-managed again). |
| I-4 | **02-spec FR-090 path pattern "prefix or glob (proposed)"** vs what the egress path can express (Gateway API path matches are Exact/PathPrefix/RegularExpression; prefix stripping per Connection only works for Exact/PathPrefix). | v1alpha1 supports `Prefix` (segment-wise) and `Exact` only. Glob is deferred (additive enum value later). | RESOLVED — FR-090 now says "prefix or exact match (proposed; glob/regex deferred, DM-Q-4)". |
| I-5 | **Credential type names:** 02-spec FR-040 proposes `api-key`, `bearer-token`, `basic-auth`, `webhook-shared-secret`, `generic`; the task brief for this document listed camelCase names and a `gitToken` type. | Spec (higher precedence) adopted verbatim; git tokens are `bearer-token` with binding `encoding: basic`. | RESOLVED — no change needed (spec names adopted). |
| I-6 | **00-inputs §2** says a Worker "encapsulates the kagent Agent object and defaults for kagent AgentTemplates and Harnesses" vs **NFR-010** (no runtime-specific fields in the console model). | Not a true conflict. *Revised 2026-12-10 r2:* the Worker no longer carries any runtime profile name (`harnessProfile`/`templateProfile` withdrawn, `00` §14.5); harness and default AgentTemplate are installation-wide Helm settings mapped by the adapter. | RESOLVED — no conflict. |
| I-7 | **Branch naming:** inputs §9 `kagent/<agent-name>/...`; FR-113 `kagent/<worker-name>/`; Q-14 adds `<model-name>/`. | **Withdrawn (2026-12-10 r2: Workers do not get their own branches; the branch idea in inputs §9 is a note for a future Connection, not a system requirement, `00` §14.2).** Only the admin reminder of `00` §13.9 remains (FR-113). | WITHDRAWN |
| I-8 | **FR-093** rejects Workers selecting overlapping Connections with different Credentials "as ambiguous". With the per-Connection gateway path scheme chosen in `06` §2.3 the agent addresses each Connection explicitly, so no runtime ambiguity exists. | DM-INV-18 implemented as specified (spec precedence); recommend relaxing FR-093 to a warning. | RESOLVED (proposed default) — keep rejection: `02` Q-27 marks A-17 accepted r6; `00` §18.10 names only A-01…A-13, so the confirmation is bundled in `09` A-47. DM-INV-18 stays as specified. |
| I-9 | **UC-2 step 5** said the console commits "e.g. an ExternalSecret manifest" to git; **ADR-005/ADR-001**: git holds the Credential object (reference; a ConfigMap since 2026-12-10), ExternalSecrets are generated by the adapter. | UC-2's "e.g." and FR-132 "or equivalent" allow it: the committed reference is the Credential manifest. No ExternalSecret in git. | RESOLVED — UC-2 step 5, FR-041, FR-132 now say "the Credential manifest". |
| I-10 | **Webhook ID** "either the Worker/agent name" (inputs §5) — could mean Worker or Runtime Agent name. | **Withdrawn (2026-12-10 r2: the Webhook ID is replaced by the Endpoint name; the Runtime Agent is named in the path, `00` §14.1, §15.1).** | WITHDRAWN |

Further issues raised against this document and handled in the consistency pass:

| ID | Issue | Status |
|---|---|---|
| I-11 | Helm keys `connectors.disabled/extra` and `egress.allowInsecureTLS` differed from the `04` §9.1 schema (`07` I-10). | RESOLVED for `runtime.egressGateway.allowInsecureTLS`. The catalog keys are **withdrawn (2026-12-10 r2: no Connector catalog, §3.7)**. |
| I-12 | DM-INV-05 claimed a check "on Model create" although a new Model cannot collide (`08` I-4, `07` I-28). | RESOLVED — DM-INV-05 and FR-072 reworded. |
| I-13 | Lifecycle table lacked `Deleting`/`Unknown` used by `04` (`07` I-29) and a sync timeout (`08` I-6). | RESOLVED — §2.4 table extended (proposed, Q-16). |
| I-14 | Commit trailer `Console-Action: flags` vs verb `set-flags`. | RESOLVED — trailer value is `set-flags`. |

Issues from the 2026-12-10 product-owner decisions (`00` §13):

| ID | Issue | Status |
|---|---|---|
| I-15 | **ADR-001 storage changed from CRDs to ConfigMaps** (`00` §13.11). Every "CRD", "status subresource", "CRD defaulting/CEL at apply" statement in this document and in `04`/`06`/`07`/`08` assumed CRDs. | RESOLVED here: envelope §2.0, status §2.4, VAP §2.5, enforcement column SCH/VAP, §8, §10. Go types kept as the logical schema. Draft field changes applied to v1alpha1 directly (pre-release; list in §10.2). |
| I-16 | **Associations as "contains" relations** (`00` §13.5) replace the "adminRelate on either endpoint" rule (FR-017/FR-018, Q-2). | RESOLVED here: §1.2, §1.3, §6, DM-INV-11/12/13/23. |
| I-17 | **`Worker.invocationMode` and `maxConcurrentInvocations`** were console invocation settings; the console no longer invokes (`00` §13.6). | *Revised 2026-12-10 r4:* `invocationMode` **withdrawn** (`00` §16.3; mode chosen per request, constrained by Endpoint type, DM-INV-36); `maxConcurrentInvocations` kept as an agentgateway concurrency limit on the Runtime Agent's inbound route (`06` §6.3, VERIFY V-22). RESOLVED. |
| I-18 | **Webhook endpoints** were served by the console's Webhook Receiver; then by the Inbound Auth Proxy (ADR-004). | *Superseded 2026-12-10 r2:* webhooks are an Endpoint type (§3.8); URLs are Endpoint URLs. RESOLVED. |
| I-19 | **Credential `source`** changed from `mode: console-managed\|external` + `remoteKey` to `type: managed\|existing` + `remoteRef` (`00` §13.8). | RESOLVED here (§3.1, DM-INV-24/29/32); mechanics flagged to revisit (DM-Q-16, `06` GAP-29). |
| I-20 | Residual inconsistencies after the 2026-12-10 pass: component still called "SecretWriter" (`04` I-16); inline chain text governed differently from `02` FR-017/FR-018 (`08` I-22, DM-Q-14); `ReasoningDisabledByPlatform` shown although `02` UI-19 said "no not-applied indicator" (`04` I-22, `08` I-19); adminRelate on non-containers (`08` I-21). | RESOLVED — renamed **Credential Store** / `CredentialStore`; inline text content → Worker adminEdit, chain composition → Worker adminRelate; adminRelate has no effect on Prompt/Credential. *Revised 2026-12-10 r3:* `ReasoningDisabledByPlatform` is withdrawn entirely (§3.2). |

Issues from the 2026-12-10 decisions, rounds 2–5 (`00` §14–§17):

| ID | Issue | Status |
|---|---|---|
| I-21 | **Endpoint kind** (`00` §14.1): inbound configuration moves out of Connection. Affects §1 (kinds, ER, AS-8/AS-11/AS-12), §3.3 (`inbound` withdrawn), §3.6 (`endpointRefs`), new §3.8, §5, §7 (DM-INV-06/11/12/22/33…39), §8 (layout, sync wave), VAP kind list. | RESOLVED here; `04`/`07`/`08` aligned. |
| I-22 | **No Connector catalog** (`00` §14.2): `connectorRef`, the catalog data type and Helm catalog keys withdrawn. | RESOLVED — §3.3, §3.4, §3.7, AS-10, §10.4; `04` C12 and E25–E27 withdrawn. |
| I-23 | **GitRepository thin shell** (`00` §14.3): access modes, derived rules, `extraRules`, top-level `credentialRef`, `provider`, `defaultBranch`, branch prefix withdrawn; egress edited as for a Connection. | RESOLVED — §3.4, AS-9, DM-INV-14/19, DM-Q-7/DM-Q-20. |
| I-24 | **Single harness, own image** (`00` §14.5, §15.5): `Worker.spec.runtime` and DM-INV-27 withdrawn. | RESOLVED — §3.6, §6, DM-INV-27, DM-Q-9; image set in Helm (`06` §3.6, §5.2.1). |
| I-25 | **Effort `default` only** (`00` §15.4): `Model.reasoning` replaced by required `effort` (enum `default`); `ReasoningDisabledByPlatform`/`ParameterNotSupportedByHarness` withdrawn. | RESOLVED — §3.2, DM-Q-13. *Superseded 2026-12-10 r6 by I-30 (effort choices per model from Helm).* |
| I-26 | **No fan-out; Runtime Agent id in the path** (`00` §15.1, §15.3): `inbound.targetModel` and "first Model = default inbound target" withdrawn. | RESOLVED — AS-3, DM-INV-28 withdrawn, DM-INV-38. |
| I-27 | **No Worker invocation mode; free-form Model names** (`00` §16.1–§16.3): `invocationMode` withdrawn; examples renamed (Worker `review`, Models `alpha`/`beta`, Endpoints `github`/`api`). | RESOLVED — §3.2, §3.6, §8, DM-INV-36. |
| I-28 | **Per-request mode selection** (`00` §17): enforced at runtime, not stored (*revised r6, `00` §18.3:* by agentgateway, not by the proxy). | RESOLVED — DM-INV-36; runtime rules in `06` §6.4/§7 (kagent behaviour to verify, `06` V-25). |

Issues from the 2026-12-10 decisions, round 6 (`00` §18):

| ID | Issue | Status |
|---|---|---|
| I-29 | **Per-kind defaults in Helm** (`00` §18.6): permission-flag defaults were schema markers (`+kubebuilder:default`) and a fixed list of admin-only kinds (FR-011/FR-012, DM-INV-07); Endpoint was "proposed" admin-only. | RESOLVED here — §1.1, §2.2, new §2.2.1 (`defaults.<kind>.{permissions.{adminEdit,adminConnect,adminRelate}, …}`), DM-INV-07/10 read the configured defaults; Endpoint `internal`/`external` required and prefilled from `defaults.endpoint`. `04` §9.1 must adopt the keys; `02` FR-011/FR-012 wording ("kinds that default to adminEdit") needs the "configured" qualifier (owner of `02`). |
| I-30 | **Effort list from Helm** (`00` §18.1): `ModelEffort` was `default` only; Model provider `anthropic` only. | RESOLVED here — §3.2, new §3.2.1 (`models.available[].{provider, modelId, displayName, efforts[]}`), DM-INV-41, DM-Q-22; enum widened, `openai` provider added (additive). Mapping per provider in `06` §3.2. `02` FR-050/FR-054/UI-19 to be aligned by its owner. |
| I-31 | **No inline Credential creation** (`00` §18.7): §8.3 described a two-file commit "Credential + Endpoint with a console-generated secret/token"; `09` A-14 assumed a generated Endpoint Credential. | RESOLVED — §3.1 note, §3.8 bullets, DM-INV-29, §8.3; A-14 is moot (the Credential's flags are chosen when it is created as a Credential). |
| I-32 | **Limits** (`00` §18.8): Prompt 64 KiB was proposed; webhook `maxBodyBytes` allowed up to 10 MiB. | RESOLVED — DM-INV-20 (decided), DM-INV-40 (≤ 1 MiB for every inbound body), `WebhookPayload.MaxBodyBytes` maximum 1 MiB. |
| I-33 | **Webhooks input-only; shared identity accepted** (`00` §18.4, §18.5). | RESOLVED — §3.8 bullets, DM-INV-36, DM-Q-18 decided; `06` GAP-36 closed as accepted. |
| I-34 | **Accepted A-01…A-13** (`00` §18.10) affecting this document: A-03 (DM-Q-18), A-05 (DM-INV-42), A-07 (disabled Endpoint keeps its Credential materialisation), A-11 (DM-Q-17, DM-Q-19, DM-Q-21, DM-INV-35, DM-INV-39), A-12/A-13 (runtime, `06`). A-01 and A-09 are changed by `00` §18.3 / §18.1–§18.2 (`06`). | RESOLVED — marked "(accepted 2026-12-10 r6)". |
