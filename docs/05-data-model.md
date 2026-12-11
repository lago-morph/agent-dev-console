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
reasoning setting is the field `effort` (r3: only value `default`; r6: per-model choices from Helm; withdrawn r7: model-specific fields, §3.2). Removed items keep their IDs
and are marked "Withdrawn (2026-12-10 r<n>: reason)". Nothing in this document names a
kagent or agentgateway field; those appear only in `06-runtime-mapping.md`.

*Revised 2026-12-10 r6 (`00` §18, supersedes earlier rounds where they conflict; items (1) and
the limits part of (5) are partly superseded by r7 below):* (1) the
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

*Revised 2026-12-11 r7 (`00` §19, supersedes earlier rounds where they conflict):* (1) **scope
discipline** (`00` §19.1): everything the product owner did not ask for is removed — rotation
overlap and the `previous` value (A-15), overlapping-Connection rejection (A-17, DM-INV-18),
the Worker concurrency limit (A-18), base-URL required/optional rules (A-19), replay window /
dedupe / `deliveryIdHeader` (A-21, A-40), name-length limits beyond Kubernetes validity (A-22),
audited reveal and delete blocking (A-24), prompt caps beyond 64 KiB and the chain separator /
include-count rules (A-26), audit annotations (A-29), max counts (DM-Q-5), the reveal copy (A-36),
GitOps-repo protection (A-33), admission policies and the optional validating webhook, origin TLS
options, Credential rotation/generation policies; removed items keep their IDs and read
"Withdrawn (2026-12-11 r7: not requested)"; (2) **credential slots** (`00` §19.2): every place
that needs a credential takes **either** `credentialRef` (a console Credential, whose Secret the
console manages) **or** `secretRef {name, key}` (an unmanaged Kubernetes Secret the console only
references); a console Credential's value is typed or generated in a text field and can be
displayed at any time by anyone permitted to set it; `source.type: existing` and the reveal copy
are withdrawn; (3) **Model** (`00` §19.3 A-30, §19.4): provider `anthropic` | `bedrock` |
`openai`, a required API endpoint `baseUrl` and credential, and **model-specific fields** defined
per provider in the Helm values (`models.providers.<provider>.fields[]`, §3.2.1); `effort`,
`maxTokens`, `parameters` and the §18.1 effort list are withdrawn; a Helm upgrade fails if it
would remove a model id, a field or a field value still used by a Model (A-42); (4) webhook
bodies that are A2A messages are wrapped like any other body (A-41); (5) out-of-band manifests
without flags get the configured kind defaults (A-43 accepted, DM-Q-23).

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
    MODEL }o--o| CREDENTIAL : "contains spec.credentialRef (inference key; or spec.secretRef, no relation)"
    CONNECTION ||--o{ EGRESS_ORIGIN : "spec.egress.origins[]"
    GITREPOSITORY ||--o{ EGRESS_ORIGIN : "spec.egress.origins[] (same type as Connection)"
    EGRESS_ORIGIN ||--o{ EGRESS_RULE : "rules[]"
    EGRESS_RULE }o--o| CREDENTIAL : "contains credentialBinding.credentialRef (per rule; or secretRef)"
    ENDPOINT }o--o| CREDENTIAL : "contains spec.credentialRef (webhook secret / bearer token; or secretRef; none for open)"

    WORKER {
        string name PK "DNS label"
        bool adminEdit
        bool adminConnect
        bool adminRelate "governs its contained lists"
    }
    PROMPT {
        string name PK "DNS label"
        string text "<=64 KiB (00 18.8)"
    }
    MODEL {
        string name PK "DNS label, free-form (00 16.1)"
        enum provider "anthropic|bedrock|openai (00 19.4)"
        string modelId "from Helm models.providers.<provider>.models"
        string baseUrl "API endpoint, required (A-30)"
        map fields "model-specific fields, only non-empty ones (Helm models.providers.<provider>.fields)"
    }
    CONNECTION {
        string name PK "DNS label"
    }
    GITREPOSITORY {
        string name PK "DNS label"
        string url "remote URL; origin must be one of its egress origins"
    }
    ENDPOINT {
        string name PK "DNS label, one URL path segment"
        enum type "open|webhook|bearer-token"
        bool internal "side flag"
        bool external "side flag (neither = disabled)"
    }
    CREDENTIAL {
        string name PK "DNS label"
        enum type "api-key|bearer-token|basic-auth|webhook-shared-secret|generic"
        string storeKey "where the console keeps the value; never the value"
    }
```

*Credential slots (new 2026-12-11 r7, `00` §19.2):* every credential slot (Model, egress rule
binding of a Connection or GitRepository, Endpoint) holds **exactly one** of `credentialRef` (a
console Credential — a contained relation, rows AS-6, AS-7, AS-9, AS-12 below) or `secretRef
{name, key}` (an unmanaged Kubernetes Secret — a plain spec field, no relation, §2.3).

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
| AS-6 | Model contains Credential | `Model.spec.credentialRef` | — | 0..1 (*revised 2026-12-11 r7:* exactly one of `credentialRef` / `secretRef` is required, A-30, `00` §19.2) | Model `adminRelate` |
| AS-7 | Connection contains Credential (egress binding) | `Connection.spec.egress.origins[].rules[].credentialBinding` | injection (header/query, name, format, encoding) | 0..1 per rule | Connection `adminRelate` |
| AS-8 | Connection contains Credential (webhook shared secret) | **Withdrawn (2026-12-10 r2: inbound configuration moved to Endpoint, `00` §14.1; see AS-12).** | — | — | — |
| AS-9 | GitRepository contains Credential (egress binding) | `GitRepository.spec.egress.origins[].rules[].credentialBinding` (*revised 2026-12-10 r2:* exactly as AS-7; the former top-level `credentialRef`, `extraRules` and `inbound.sharedSecretRef` are withdrawn, `00` §14.3) | injection (as AS-7) | 0..1 per rule | GitRepository `adminRelate` |
| AS-10 | Connection/GitRepository → Connector | **Withdrawn (2026-12-10 r2: no Connector catalog, `00` §14.2).** | — | — | — |
| AS-11 | Worker contains Endpoint (subscription) (new 2026-12-10 r2) | `Worker.spec.endpointRefs[]` | — | 0..n, unique (FR-177) | Worker `adminRelate`; adding governed by the Endpoint's `adminConnect` |
| AS-12 | Endpoint contains Credential (new 2026-12-10 r2) | `Endpoint.spec.credentialRef` | — | 0..1; for `webhook` / `bearer-token` exactly one of `credentialRef` / `secretRef`, for `open` neither (FR-173; revised 2026-12-11 r7, `00` §19.2) | Endpoint `adminRelate` (FR-184) |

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
    console.adc.dev/managed: "true"           # selector for informers
    console.adc.dev/kind: <kind-lowercase>    # worker|prompt|model|connection|gitrepository|endpoint|credential
    console.adc.dev/name: <object-name>       # the console name (DNS label)
  annotations:
    console.adc.dev/kind: <Kind>              # Worker|Prompt|Model|Connection|GitRepository|Endpoint|Credential (00 §13.11)
    console.adc.dev/schema-version: v1alpha1  # version of the kind's JSON Schema
    argocd.argoproj.io/sync-wave: "<n>"       # per kind, §8.1
    console.adc.dev/change-id: ...            # §2.1
data:
  spec.yaml: |                                # the only data key: the kind's spec as typed YAML
    description: ...
    permissions: {...}
    ...
```

| Envelope item | Rule | Enforced by |
|---|---|---|
| ConfigMap name | `<kind-lowercase>.<object-name>`; the part after the first `.` equals label `console.adc.dev/name` | console API; controller (`Valid=False, EnvelopeInvalid`) |
| Annotation `console.adc.dev/kind` | One of the seven kinds; immutable; agrees with label `console.adc.dev/kind` and the name prefix | same |
| Annotation `console.adc.dev/schema-version` | A version the running console supports for that kind (§10) | same |
| Label `console.adc.dev/managed: "true"` | Required on every console-object ConfigMap | same |
| `data` | Exactly one key, `spec.yaml`; no `binaryData` | same |
| `spec.yaml` content | Valid against the JSON Schema for (kind, schema-version) generated from the Go type `<Kind>Spec` in §3 | console API (authoritative); controller |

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
| `console.adc.dev/created-by`, `created-at`, `last-modified-by`, `last-modified-at` | — | — | **Withdrawn (2026-12-11 r7: not requested)** — A-29; who changed what is in the commit messages (`00` §6, §8.3). Condition `AuditAnnotationsMismatch` withdrawn with them. |
| `console.adc.dev/change-id` | annotation | console API | UUIDv7 generated per console mutation; identical in the commit trailer (§8.3). Lets the controller and the API correlate "this cluster object reflects that commit" without knowing the commit SHA inside the file (§2.4). |
| `spec.description` | `spec.yaml` | editor | Optional (FR-033). |
| `spec.permissions` | `spec.yaml` | **admin only** | The three permission flags (§2.2). |
| status | status ConfigMap `adc-status/<kind>.<name>`, key `status.yaml` | console controller only | §2.4. Never in git. |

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
controller reports the informational condition `Valid=True, PermissionsDefaulted` (accepted
2026-12-11 r7, A-43, DM-Q-23).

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
| L1 Console API (PolicyEngine, `04` C3) | The only control. Any request by a user whose `spec.permissions` differs from the stored value (after defaulting) is rejected with `403 flagsAdminOnly` (FR-010, FR-023). | — |
| L2 GitOps repo protection | **Withdrawn (2026-12-11 r7: not requested)** — A-33: what is done to the GitOps repo outside the console is not the console's concern. | — |
| L3 Admission (ValidatingAdmissionPolicy) | **Withdrawn (2026-12-11 r7: not requested)** — §2.5. | — |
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
  connection:
    permissions: {adminEdit: true,  adminConnect: false, adminRelate: false}
  gitrepository:
    permissions: {adminEdit: true,  adminConnect: false, adminRelate: false}
    cloneInstructions: {directory: "/tmp/repos/{{.Name}}"}   # DM-Q-8
  credential:
    permissions: {adminEdit: true,  adminConnect: false, adminRelate: false}
    # rotation, generation: Withdrawn (2026-12-11 r7: not requested) — §3.1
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
* **Other per-kind defaults** (side flags of an Endpoint, webhook signature and payload
  settings, clone directory) prefill the
  create form and are written **explicitly** into `spec.yaml` on create; the schema keeps only
  kind-independent defaults (e.g. enum defaults that are not installation policy). The list
  is extensible: any later per-kind default goes under `defaults.<kind>`.
* **Validation of the values** (console start-up and `helm template` schema): every key under
  `defaults` names a console kind; `permissions.*` are booleans; other entries must validate
  against the kind's JSON Schema fragment (e.g. `defaults.endpoint.webhook.payload.maxBodyBytes`
  ≤ 1 MiB, DM-INV-40).
* **Where it is read:** the Helm chart renders `defaults` into the console configuration
  (`04` owns the mechanism) read by the console API (PolicyEngine: create defaults, DM-INV-07,
  DM-INV-10) and by the controller (re-check of out-of-band manifests, DM-Q-23).
* Changing `defaults` in a Helm upgrade affects only objects created afterwards (flags are
  always written explicitly, §2.2).

### 2.3 Common spec envelope

```go
// CommonSpec is embedded (inline) in every console kind's spec.
type CommonSpec struct {
    // Human-readable description (FR-033).
    // +optional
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

// SecretKeyRef names one key of an unmanaged Kubernetes Secret (new 2026-12-11 r7, 00 §19.2).
// The console does not create, read, change or delete that Secret; it only writes the
// reference into the generated runtime objects. The Secret lives in the namespace where the
// consumer reads it (06 §3.1): Model → runtime namespace, Connection/GitRepository binding →
// egress namespace, Endpoint → system namespace. If its value lives in a remote store, whoever
// owns the Secret provides the mechanism that fills it. Naming a Secret that a console
// Credential created is possible and is neither checked nor prevented (00 §19.2).
type SecretKeyRef struct {
    // Kubernetes Secret name (DNS subdomain).
    // +kubebuilder:validation:Pattern=`^[a-z0-9]([-a-z0-9.]*[a-z0-9])?$`
    // +kubebuilder:validation:MaxLength=253
    Name string `json:"name"`
    // Key inside the Secret (Kubernetes Secret key syntax).
    // +kubebuilder:validation:Pattern=`^[-._a-zA-Z0-9]+$`
    // +kubebuilder:validation:MaxLength=253
    Key string `json:"key"`
}
```

**Credential slot (new 2026-12-11 r7, `00` §19.2).** Every field that needs a credential is a
pair of sibling fields with the CEL rule "exactly one of" (or "neither" where no credential is
allowed, Endpoint `open`):

| Field | Meaning | Console behaviour |
|---|---|---|
| `credentialRef: {name}` | A console **Credential** (§3.1). | The console manages the Secret holding the value (create, write, delete) and, when the value is stored outside Kubernetes, generates the ESO manifests that make it available in the consumer namespace (`06` §3.1). Contained relation (AS-6, AS-7, AS-9, AS-12). |
| `secretRef: {name, key}` | An **unmanaged** Kubernetes Secret (`SecretKeyRef`). | Referenced only; no relation, no permission check beyond the container's `adminEdit` (§6). Its existence is not checked by the console; a missing Secret shows up as a runtime error (`06` §8). |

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
| `Valid` | Object passes the controller's envelope, schema, intra- and cross-object validation (re-checked in-cluster because git can be edited out-of-band). | `Valid`, `PermissionsDefaulted` (informational, r6, §2.2) / `EnvelopeInvalid`, `UnsupportedSchemaVersion`, `InvalidSpec`, `NameTooLong` (Runtime Agent id not a valid name, DM-INV-02), `RuntimeAgentNameCollision`, `CredentialTypeMismatch`, `CredentialAlreadyUsedByEndpoint`, `ReservedName`, `ModelNotAvailable`, `FieldNotAvailable` (r7, DM-INV-41). *Withdrawn (2026-12-11 r7: not requested):* `AmbiguousEgressRules` (A-17), `TooManyPrompts`, `RenderedPromptTooLarge` (A-26), `ExternalBaseUrlNotConfigured` (A-19), `EffortNotAvailable` (§18.1 list superseded by `00` §19.4). |
| `ReferencesResolved` | Every referenced console object exists and is not being deleted. | `Resolved` / `ReferenceNotFound`, `ReferenceDeleting`, `ReferenceInvalid` |
| `RuntimeReconciled` | The Runtime Adapter applied all generated runtime objects. | `Applied` / `ApplyFailed`, `RuntimeRejected` / `Pending` |
| `Ready` | Aggregate; True only if all of the above are True and kind-specific conditions allow. | `Ready` / first failing condition's reason, or a kind-specific aggregate reason |

Kind-specific condition types are listed with each kind. Condition `message` never contains
secret values.

### 2.5 Admission policy (in-cluster guard) — Withdrawn

**Withdrawn (2026-12-11 r7: not requested)** — the ValidatingAdmissionPolicy
`adc-console-objects`, the optional validating webhook (`storage.configmap.validatingWebhook.enabled`)
and the additional guard policies (`adc-console-secrets`, `adc-controller-secrets`,
`adc-controller-system`, `adc-console-argo-refresh`, `adc-status-writer`) were proposals of the
design session, not product-owner requirements (`00` §19.1.1; authorization design is outside this
effort, `00` §19.1.3). Envelope and schema are validated by the console API on save
(authoritative) and re-checked by the controller (condition `Valid=False`); writers are limited by
ordinary RBAC (`04`).

The per-kind intra-object rules shown as `+kubebuilder:validation:XValidation` markers in §3
are part of the logical schema: the console evaluates them (CEL library) together with the
JSON Schema; with the `crd` backend they become CRD `x-kubernetes-validations`.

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

A Credential is a console-managed secret value plus metadata. The value is never a field of any
console kind and never in git (FR-041, ADR-005); the Credential object holds only where the
console keeps the value. Values are written and read only through the console's Credential Store
(`CredentialStore`, `04` C5).

*Rewritten 2026-12-11 r7 (`00` §19.2; supersedes the `00` §13.8 / §14.6 "existing entries"
design):*

* **Credential vs unmanaged Secret.** Wherever a credential is needed, the user chooses a console
  **Credential** (`credentialRef`) or an **unmanaged Kubernetes Secret** (`secretRef {name, key}`,
  §2.3). For a Credential the console controls the lifecycle of the Secret that holds the value
  and, when the installation's secret store is outside Kubernetes, creates the ESO manifests that
  make the value available in the cluster (`06` §3.1). Values that already exist elsewhere are
  used through `secretRef`; someone other than the console provides the mechanism that fills that
  Secret. **Withdrawn (2026-12-11 r7: not requested):** `source.type: existing` (writing
  properties of pre-existing provider entries), `remoteRef.properties`, `remoteRef.version`
  (version pins), DM-INV-32.
* **Value entry.** The value field is a **text field** the user types into, with a **Generate**
  button that fills it with a random value usable as a webhook shared secret (proposed: 32 bytes
  from a CSPRNG, hex-encoded). A generated value is saved like a typed one. (FR-043, A-44.)
  **Withdrawn (2026-12-11 r7: not requested):** `spec.generation` (generation policy), DM-INV-29
  ("webhook shared secrets must be generated").
* **Display.** Anyone permitted to set the value (DM-INV-08: admin if `adminEdit` is set,
  otherwise any user) may display it at any time (DM-INV-09). The console API reads it from the
  Credential's own Secret in the secrets namespace (`06` §3.1.1). **Withdrawn (2026-12-11 r7: not
  requested):** audit-specific handling of reveals, reveal time limits, the reveal copy
  `adc-reveal-<cred>` (A-24, A-36, DM-Q-16), overwrite protection.
* **Delete.** Deleting a Credential deletes its value (A-24; DM-INV-24). Deletion is not blocked
  while the Credential is referenced (A-24, DM-INV-22 withdrawn); referencing objects then report
  `ReferencesResolved=False, ReferenceNotFound`.
* **No rotation policy.** **Withdrawn (2026-12-11 r7: not requested):** `spec.rotation`
  (`refreshInterval`, `rotateAfterDays`, `overlapSeconds`), the `previous` value (A-15, DM-Q-6),
  condition `RotationDue`. Changing the value is an ordinary value write (`valueVersion` bump).
* **No inline Credential creation** (`00` §18.7): a Credential is created only as a Credential;
  the Model, Connection, GitRepository and Endpoint forms select an existing Credential or name a
  Secret.

```go
// +kubebuilder:object:root=true
// +kubebuilder:resource:shortName=cred,categories=adc
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="Type",type=string,JSONPath=`.spec.type`
// +kubebuilder:printcolumn:name="Phase",type=string,JSONPath=`.status.phase`
type Credential struct {
    metav1.TypeMeta   `json:",inline"`
    metav1.ObjectMeta `json:"metadata,omitempty"`
    Spec   CredentialSpec   `json:"spec"`
    Status CredentialStatus `json:"status,omitempty"`
}

// +kubebuilder:validation:Enum=api-key;bearer-token;basic-auth;webhook-shared-secret;generic
type CredentialType string

// +kubebuilder:validation:XValidation:rule="self.type == oldSelf.type",message="type is immutable"
// +kubebuilder:validation:XValidation:rule="self.source == oldSelf.source",message="source is set by the console and immutable"
type CredentialSpec struct {
    CommonSpec `json:",inline"`
    // Default flags: Helm defaults.credential.permissions (FR-011, §2.2.1);
    // shipped chart default {adminEdit: true, adminConnect: false, adminRelate: false}.

    // +required
    Type CredentialType `json:"type"`

    // Where the console keeps the value. Set by the console on create, immutable.
    // +required
    Source CredentialSource `json:"source"`

    // Counter incremented by the console API on every value write. It is the only git change a
    // value write produces; the adapter uses it to make every consumer namespace re-read the
    // value (06 §3.1).
    // +kubebuilder:default=1
    // +kubebuilder:validation:Minimum=1
    ValueVersion int64 `json:"valueVersion,omitempty"`

    // Generation, Rotation — Withdrawn (2026-12-11 r7: not requested). Not part of the JSON
    // Schema; manifests containing them are rejected as InvalidSpec.
}

// CredentialSource (revised 2026-12-11 r7: the former type managed|existing, properties and
// version are withdrawn; every Credential is console-managed, 00 §19.2).
type CredentialSource struct {
    // +required
    RemoteRef CredentialRemoteRef `json:"remoteRef"`
}

type CredentialRemoteRef struct {
    // ESO store holding the value: the Helm value secrets.storeRef at create time. A
    // Kubernetes-backed store keeps the value only in Kubernetes; any other store is "outside
    // Kubernetes" and gets the value pushed by ESO (06 §3.1.1).
    // +required
    StoreRef SecretStoreRef `json:"storeRef"`

    // Key of the entry in the store: "<secrets.remoteKeyPrefix>credentials/<name>".
    // Properties inside the entry are fixed: "value"; basic-auth: "username", "password".
    // +required
    Key string `json:"key"`
}

type SecretStoreRef struct {
    // +kubebuilder:validation:Enum=SecretStore;ClusterSecretStore
    Kind string `json:"kind"`
    Name string `json:"name"`
}

type CredentialStatus struct {
    CommonStatus `json:",inline"`
    // One entry per namespace into which the controller materialised the value via secret/ESO.
    Materializations []CredentialMaterialization `json:"materializations,omitempty"`
    // ValueVersion observed as refreshed in all materializations.
    ObservedValueVersion int64 `json:"observedValueVersion,omitempty"`
    // Number of objects referencing this Credential through credentialRef ("used by", FR-031).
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

The value is never logged or committed (FR-041, FR-132). *(Annotations
`console.adc.dev/value-written-at` / `value-written-by`: Withdrawn (2026-12-11 r7: not
requested) — A-29; a value write is a commit whose message names the actor, §8.3.)*

Properties per type:

| Type | Properties of the value | Typical use |
|---|---|---|
| `api-key` | `value` | Inference key (Model), API keys (Elasticsearch, SonarQube) |
| `bearer-token` | `value` | GitHub tokens (API and git), cluster read tokens, tokens of `bearer-token` Endpoints |
| `basic-auth` | `username`, `password` | Nexus, registries |
| `webhook-shared-secret` | `value` | Shared secret of a `webhook` Endpoint (*revised r7:* no `previous`) |
| `generic` | `value` | Anything injected verbatim |

A GitHub git token is a `bearer-token`; git's HTTP basic encoding is done by the binding
(§3.3 `encoding: basic`), so no separate `git-token` type is needed (see Issues §12, I-5).

Kind-specific conditions: `SecretResolved` (True `Resolved` / False `StoreUnavailable`,
`PropertyMissing`), `ValueWritable` (True `Writable` / False `PushSecretFailed`; only for stores
outside Kubernetes). *Withdrawn (2026-12-11 r7: not requested):* `RotationDue`, reasons
`RemoteKeyNotFound`, `VersionPinned` (existing entries and version pins withdrawn).

Example (webhook shared secret) — object ConfigMap as committed to git:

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
    console.adc.dev/change-id: "0193a9f0-6d1e-7c3a-9a51-2f0c7e1d4b10"
data:
  spec.yaml: |
    description: Shared secret for GitHub webhooks of acme/widgets
    permissions: {adminEdit: true, adminConnect: false, adminRelate: false}
    type: webhook-shared-secret
    source:
      remoteRef:
        storeRef: {kind: ClusterSecretStore, name: adc-store}
        key: adc/credentials/github-webhook-secret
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

A key that already exists outside the console (e.g. a provider-issued Anthropic key kept by the
platform team in a Kubernetes Secret) is not a Credential: the Model names it with
`secretRef: {name: platform-anthropic, key: api_key}` (§3.2).

### 3.2 Model

*Rewritten 2026-12-11 r7 (`00` §19.3 A-30, A-42; §19.4; supersedes the r3–r6 `effort` field and
the §18.1 per-model effort list).* A Model is an inference endpoint + provider model + the
model-specific fields the runtime supports for that provider + an inference credential. Model
**names are free-form** and chosen by the admin (`00` §16.1).

* **Providers:** `anthropic` (Claude), `bedrock`, `openai` (Codex) (`00` §19.1.4, §19.4).
* **Required:** `provider`, `modelId`, the API endpoint `baseUrl` and a credential —
  `credentialRef` or `secretRef` (A-30, `00` §19.2).
* **Model-specific fields:** `fields` holds values for the fields that the Helm values define for
  the provider (`models.providers.<provider>.fields[]`, §3.2.1). **A field with no value is not
  stored** and is not sent (the runtime default applies). The field set is installation
  configuration, not part of the schema; the chart ships the fields kagent ModelConfig supports
  (research `kagent-modelconfig.md` @ f5926c88), and an installer may delete fields so they are
  not shown.
* **Changing the provider** of an existing Model erases the entered field values; the UI asks for
  confirmation first (`00` §19.4; `02`/`04` own the form).
* **Worker information (A-30):** wherever a Worker shows a Model it uses, an informational
  message shows the Model's `baseUrl` (URL and path) and a general note that these APIs are
  permitted for the Worker's agents (`Worker.status.runtimeAgents[].modelBaseUrl`, §3.6).
* **Withdrawn (2026-12-11 r7: not requested / superseded by `00` §19.4):** `effort` and the
  `ModelEffort` enum, `maxTokens`, `parameters` (`ModelParameters`), `endpoint` (renamed
  `baseUrl`, now required), `status.unappliedSettings` and condition `SettingsApplied` (every
  field offered is a ModelConfig field of the provider, so nothing is "not applied"),
  `models.available[].{displayName, efforts[]}`, `defaults.model.effort`, the 22-character name
  limit (A-22). Withdrawn earlier and still withdrawn: `reasoning` (r3), the per-Model
  agentgateway LLM route (r6, `00` §18.2).

```go
// +kubebuilder:object:root=true
// +kubebuilder:resource:shortName=mdl,categories=adc
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="Provider",type=string,JSONPath=`.spec.provider`
// +kubebuilder:printcolumn:name="Model ID",type=string,JSONPath=`.spec.modelId`
type Model struct {
    metav1.TypeMeta   `json:",inline"`
    metav1.ObjectMeta `json:"metadata,omitempty"`
    Spec   ModelSpec   `json:"spec"`
    Status ModelStatus `json:"status,omitempty"`
}

// Revised 2026-12-11 r7 (00 §19.4): anthropic (Claude), bedrock, openai (Codex).
// +kubebuilder:validation:Enum=anthropic;bedrock;openai
type ModelProvider string

// +kubebuilder:validation:XValidation:rule="has(self.credentialRef) != has(self.secretRef)",message="exactly one of credentialRef or secretRef is required (A-30, 00 §19.2)"
type ModelSpec struct {
    CommonSpec `json:",inline"`
    // Default flags: Helm defaults.model.permissions (FR-011, §2.2.1);
    // shipped chart default {adminEdit: true, adminConnect: false, adminRelate: false}.

    // +required
    Provider ModelProvider `json:"provider"`

    // Provider model identifier, e.g. claude-haiku-5-5; one of
    // models.providers.<provider>.models (DM-INV-41).
    // +required
    ModelID string `json:"modelId"`

    // API endpoint (URL including path) the runtime calls for inference (A-30). Required.
    // +required
    // +kubebuilder:validation:Pattern=`^https?://\S+$`
    BaseURL string `json:"baseUrl"`

    // Inference credential: a console Credential (AS-6; type api-key or bearer-token,
    // DM-INV-14) ...
    // +optional
    CredentialRef *LocalObjectRef `json:"credentialRef,omitempty"`
    // ... or an unmanaged Secret in the runtime namespace (§2.3).
    // +optional
    SecretRef *SecretKeyRef `json:"secretRef,omitempty"`

    // Model-specific field values, keyed by the field name of the Helm field definition
    // (§3.2.1). Only non-empty values are stored. Value types follow the definition: string,
    // integer, decimal (stored as string, e.g. "0.2"), boolean, enum (string), json (object).
    // +optional
    Fields map[string]apiextensionsv1.JSON `json:"fields,omitempty"`

    // Effort, MaxTokens, Parameters, Endpoint — Withdrawn (2026-12-11 r7: superseded by
    // 00 §19.4 / renamed BaseURL). Not part of the JSON Schema; manifests containing them are
    // rejected as InvalidSpec.
}

type ModelStatus struct {
    CommonStatus `json:",inline"`
    // Runtime Agents (<worker>-<model>) currently using this Model.
    UsedBy []string `json:"usedBy,omitempty"`
    // UnappliedSettings — Withdrawn (2026-12-11 r7: not requested).
}
```

Kind-specific conditions: none beyond §2.4.1. *Withdrawn (2026-12-11 r7: not requested):*
`SettingsApplied` (`AllApplied` / `SettingNotSupportedByRuntime`). Withdrawn earlier:
`ReasoningNotSupported`, `ReasoningDisabledByPlatform`, `ParameterNotSupportedByHarness` (r3).

Which fields map to kagent (detail in `06` §3.2): `provider`, `modelId` → ModelConfig
`provider`, `model`; `baseUrl` → the provider's base-URL field (`anthropic.baseUrl`,
`openAI.baseUrl`; for `bedrock` unknown, `06` GAP-39); the credential → ModelConfig API-key
Secret (a Credential is materialised by ESO in the runtime namespace; a `secretRef` is used
as-is); each stored field → the field of the same name in the provider block (`anthropic.*`,
`bedrock.*`, `openAI.*`). Nothing else is generated.

#### 3.2.1 Providers, model ids and model-specific fields (Helm values; rewritten 2026-12-11 r7)

`00` §19.4: the fields per provider are defined in the Helm chart, not hard-coded; the chart
defaults equal what kagent ModelConfig supports (research `kagent-modelconfig.md`); an installer
may remove fields. The model ids offered per provider stay a Helm list (`00` §18.1, without the
per-model effort choices). Proposed keys (`04` §9.1 owns the Helm schema):

```yaml
models:
  providers:
    anthropic:                       # kagent ModelConfig provider Anthropic, block "anthropic"
      models: [claude-haiku-5-5, claude-sonnet-5-5, claude-opus-5-5, claude-fable-5-2]
      fields:                        # name = field below the provider block; "." = nesting
      - {name: maxTokens,     type: integer, default: 8192}
      - {name: temperature,   type: decimal}
      - {name: topP,          type: decimal}
      - {name: topK,          type: integer}
      - {name: promptCaching, type: boolean, default: false}
      - {name: cacheTTL,      type: enum, values: ["5m", "1h"], default: "5m"}
    bedrock:                         # provider Bedrock, block "bedrock"
      models: []                     # installer lists Bedrock model ids
      fields:
      - {name: region,                       type: string}           # kagent: required in the block; default AWS_REGION env
      - {name: additionalModelRequestFields, type: json}             # free JSON, passed to Converse as-is
      - {name: promptCaching,                type: boolean, default: false}
      - {name: cacheTTL,                     type: enum, values: ["5m", "1h"], default: "5m"}
      - {name: guardrail.identifier,         type: string}
      - {name: guardrail.version,            type: string}
      - {name: guardrail.trace,              type: enum, values: [disabled, enabled, enabled_full], default: disabled}
      - {name: readTimeout,                  type: integer, default: 1800}   # seconds
      - {name: connectTimeout,               type: integer}                  # seconds
    openai:                          # provider OpenAI, block "openAI"
      models: []                     # installer lists OpenAI model ids
      fields:
      - {name: organization,        type: string}    # research: not used by the kagent Go ADK harness
      - {name: temperature,         type: decimal}
      - {name: maxTokens,           type: integer}
      - {name: maxCompletionTokens, type: integer}
      - {name: topP,                type: decimal}
      - {name: frequencyPenalty,    type: decimal}
      - {name: presencePenalty,     type: decimal}
      - {name: seed,                type: integer}
      - {name: n,                   type: integer}
      - {name: timeout,             type: integer, default: 1800}   # seconds
      - {name: reasoningEffort,     type: enum, values: [none, minimal, low, medium, high, xhigh]}
      - {name: apiFormat,           type: enum, values: [chatCompletions, responses], default: chatCompletions}
```

Field definition: `name` (the ModelConfig field below the provider block, `.` for nesting),
`type` (`string` | `integer` | `decimal` | `boolean` | `enum` | `json`), `values` (enum only:
allowed values), `default` (the kagent default from research, shown in the form as a hint only;
it is never stored or sent — an empty field means "runtime default"). `baseUrl` is not a field
entry: it is the Model's required `baseUrl`. Constraints kagent itself enforces (e.g.
`maxTokens` and `maxCompletionTokens` mutually exclusive, `guardrail.identifier` and `.version`
together, Bedrock `region`) are not duplicated by the console; a violation is reported by kagent
(`06` §8, `RuntimeReconciled=False`).

Rules (DM-INV-41):

* The Model form offers the three providers, a model-id dropdown from
  `models.providers.<provider>.models` and one input per field definition of the provider.
* Saving a Model is rejected (`422`) if its `modelId` is not listed for its provider
  (`ModelNotAvailable`) or if `fields` contains a name not defined for the provider, a value of
  the wrong type, or an enum value not in `values` (`FieldNotAvailable`). Empty values are
  dropped before saving.
* **Helm upgrade check (A-42, `00` §19.4).** The chart ships a Helm `pre-upgrade` hook Job
  (console image, read access to the console-object ConfigMaps) that compares the new
  `models.providers` values with every Model in `adc-objects`. If any Model uses a model id no
  longer listed for its provider, a field no longer defined, or an enum value no longer allowed,
  the Job exits non-zero and lists those Models; the failed hook fails `helm upgrade`. Nothing is
  changed automatically. *(Replaces the r6 proposal "Model `Valid=False`, last-known-good runtime
  objects until an admin edits the Model", DM-Q-22.)*
* A Model made invalid by an out-of-band git edit is reported `Valid=False` with the same reasons
  (§9).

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
    console.adc.dev/change-id: "0193a9f2-1b44-7aa0-8c11-5b6e0c2d9f01"
data:
  spec.yaml: |
    description: Fast, cheap tier (Claude Haiku) for routine reviews
    permissions: {adminEdit: true, adminConnect: false, adminRelate: false}   # from Helm defaults.model (§2.2.1)
    provider: anthropic
    modelId: claude-haiku-5-5
    baseUrl: https://api.anthropic.com
    credentialRef: {name: anthropic-api-key}
    fields: {maxTokens: 8192, promptCaching: true, cacheTTL: 5m}
```

Status ConfigMap `adc-status/model.alpha`, key `status.yaml` (not in git):

```yaml
observedSpecHash: "sha256:41ab…"
phase: Ready
conditions:
- {type: Ready, status: "True", reason: Ready}
usedBy: [review-alpha]
```

Example with OpenAI reasoning effort and an unmanaged Secret (`spec.yaml` only, envelope as
above, `model.gamma`; requires `gpt-5.6` in `models.providers.openai.models`):

```yaml
description: OpenAI reasoning tier for long analyses
permissions: {adminEdit: true, adminConnect: false, adminRelate: false}
provider: openai
modelId: gpt-5.6                       # illustrative
baseUrl: https://api.openai.com/v1
secretRef: {name: platform-openai, key: api_key}   # unmanaged Secret in the runtime namespace
fields: {maxCompletionTokens: 16000, reasoningEffort: medium, apiFormat: responses}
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
    Name string `json:"name"`

    // https://host[:port] — no path, query, user-info or wildcard (FR-090).
    // +kubebuilder:validation:Pattern=`^https://[a-z0-9]([-a-z0-9.]*[a-z0-9])?(:[0-9]{1,5})?$`
    Origin string `json:"origin"`

    // TLS (caBundleRef, sni, insecureSkipVerify) — Withdrawn (2026-12-11 r7: not requested);
    // private CAs for origins are an open question (DM-Q-25).

    // +kubebuilder:validation:MinItems=1
    // +listType=map
    // +listMapKey=name
    Rules []EgressRule `json:"rules"`
}

// EgressRule allows requests whose path matches Path (per PathMatch) and whose method is
// in Methods (FR-092). Most specific match wins: Exact > longest Prefix (FR-092).
// +kubebuilder:validation:XValidation:rule="self.path.startsWith('/')",message="path must start with /"
// +kubebuilder:validation:XValidation:rule="self.pathMatch != 'Prefix' || self.path == '/' || !self.path.endsWith('/')",message="prefix paths must not end with / (prefixes match whole path segments)"
type EgressRule struct {
    // Rule name; unique within the origin; used for per-rule credential attachment.
    // +kubebuilder:validation:Pattern=`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`
    Name string `json:"name"`

    // Prefix matches whole path segments: "/repos/acme" matches "/repos/acme" and
    // "/repos/acme/x", not "/repos/acmex". Exact matches the full path.
    // No regex/glob in v1alpha1 (see 06 §2.3, Issues I-4).
    // +kubebuilder:validation:Enum=Prefix;Exact
    // +kubebuilder:default=Prefix
    PathMatch string `json:"pathMatch"`

    // +kubebuilder:validation:Pattern=`^/[A-Za-z0-9._~!$&'()*+,;=:@%/-]*$`
    Path string `json:"path"`

    // +kubebuilder:validation:MinItems=1
    // +listType=set
    Methods []HTTPMethod `json:"methods"`

    // Credential injected by the egress path for matching requests (AS-7, FR-094).
    // +optional
    CredentialBinding *CredentialBinding `json:"credentialBinding,omitempty"`
}

// +kubebuilder:validation:Enum=GET;HEAD;POST;PUT;PATCH;DELETE;OPTIONS;CONNECT;TRACE
type HTTPMethod string

// CredentialBinding: which credential is injected, where, and in which format.
// Revised 2026-12-11 r7 (00 §19.2): credential slot = exactly one of credentialRef / secretRef.
// +kubebuilder:validation:XValidation:rule="self.encoding != 'basic' || self.in == 'header'",message="basic encoding is header-only"
// +kubebuilder:validation:XValidation:rule="has(self.credentialRef) != has(self.secretRef)",message="exactly one of credentialRef or secretRef (00 §19.2)"
type CredentialBinding struct {
    // A console Credential (AS-7, AS-9) ...
    // +optional
    CredentialRef *LocalObjectRef `json:"credentialRef,omitempty"`
    // ... or an unmanaged Secret in the egress namespace (§2.3).
    // +optional
    SecretRef *SecretKeyRef `json:"secretRef,omitempty"`

    // +kubebuilder:validation:Enum=header;query
    // +kubebuilder:default=header
    In string `json:"in"`

    // Header or query-parameter name.
    // +kubebuilder:default=Authorization
    // +kubebuilder:validation:Pattern=`^[A-Za-z0-9!#$%&'*+.^_|~-]+$`
    Name string `json:"name"`

    // Literal prefix followed by exactly one {{value}} placeholder; nothing after it.
    // Examples: "Bearer {{value}}", "token {{value}}", "{{value}}", "ApiKey {{value}}".
    // +kubebuilder:default="Bearer {{value}}"
    // +kubebuilder:validation:Pattern=`^[^{}]*\{\{value\}\}$`
    Format string `json:"format"`

    // none: {{value}} = the Credential value.
    // basic: {{value}} = base64(username ":" password). For basic-auth Credentials the
    //   username/password properties are used; for token Credentials BasicUsername + value
    //   (e.g. GitHub git: "x-access-token"). Format must then be "Basic {{value}}".
    //   With a secretRef the console cannot compute the encoded value; how basic encoding
    //   works for unmanaged Secrets is open (DM-Q-24).
    // +kubebuilder:validation:Enum=none;basic
    // +kubebuilder:default=none
    Encoding string `json:"encoding"`

    // +optional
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
`CredentialNotMaterialized`; `BackendTLSInvalid` withdrawn 2026-12-11 r7 with `tls`). `WebhookReady`: Withdrawn (2026-12-10 r2:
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
    // +kubebuilder:validation:Pattern=`^/[A-Za-z0-9._/-]+$`
    Directory string `json:"directory,omitempty"`
    // Override of the instruction template (console text/template, NOT runtime templating).
    // Empty = Helm value gitRepositories.cloneInstructionsTemplate (default in 06 §5.2).
    // Variables: .Name .CloneURL .Directory .GatewayHeaderName .GatewayHeaderPlaceholder
    // (revised 2026-12-10 r2: .DefaultBranch, .AccessMode, .BranchPrefix withdrawn).
    // +optional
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
// Revised 2026-12-11 r7 (A-22): the 40-character Worker name limit is withdrawn; only the
// Runtime Agent id <worker>-<model> must be a valid Kubernetes name (DM-INV-02).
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

    // Ordered system-prompt chain (FR-062), rendered in order and followed by the
    // system-generated sections (egress endpoints, clone instructions). The separator between
    // items is open (A-26 rejected the proposed "\n\n"; DM-Q-26).
    // +optional
    SystemPrompt []PromptChainItem `json:"systemPrompt,omitempty"`

    // Zero or more Models (a list, unordered); one Runtime Agent per Model, id
    // <worker-name>-<model-name> (FR-071; 00 §16.2: Worker review + Models alpha, beta →
    // review-alpha, review-beta).
    // +optional
    // +listType=map
    // +listMapKey=name
    ModelRefs []LocalObjectRef `json:"modelRefs,omitempty"`

    // Outbound Connections (AS-4). Revised 2026-12-10 r2: plain references (the former
    // WorkerConnectionRef with outbound/inbound use flags is withdrawn).
    // +optional
    // +listType=map
    // +listMapKey=name
    ConnectionRefs []LocalObjectRef `json:"connectionRefs,omitempty"`

    // +optional
    // +listType=map
    // +listMapKey=name
    GitRepositoryRefs []LocalObjectRef `json:"gitRepositoryRefs,omitempty"`

    // Endpoint subscriptions (new 2026-12-10 r2, AS-11, FR-177): 0..n Endpoints. Each of the
    // Worker's Runtime Agents is callable at <base-url>/<endpoint>/<runtime-agent-id> on
    // every subscribed, enabled Endpoint side; a path naming a Runtime Agent of a Worker that
    // does not subscribe answers 404 (FR-178, FR-179). Changing the list is relate-edit
    // (Worker adminRelate); adding an Endpoint requires its adminConnect unset for users.
    // +optional
    // +listType=map
    // +listMapKey=name
    EndpointRefs []LocalObjectRef `json:"endpointRefs,omitempty"`

    // MaxConcurrentInvocations — Withdrawn (2026-12-11 r7: not requested) — A-18.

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
    // The Model's baseUrl (URL and path), shown with the note that these APIs are permitted
    // for the Worker's agents (new 2026-12-11 r7, A-30).
    ModelBaseURL string `json:"modelBaseUrl"`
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
§6), `PromptRendered` (True `Rendered` / False `PromptNotFound`; `RenderedPromptTooLarge` withdrawn
2026-12-11 r7, A-26),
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
  modelBaseUrl: https://api.anthropic.com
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
  modelBaseUrl: https://api.anthropic.com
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
  rule. The Endpoint's credential is either a Credential created beforehand and selected here
  (`00` §18.7; no inline generation) or an unmanaged Secret named by `secretRef` (`00` §19.2).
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
// +kubebuilder:validation:XValidation:rule="!(self.metadata.name in ['healthz','livez','readyz','metrics'])",message="name is reserved by the Inbound Auth Proxy (FR-171; A-11 (c), accepted 2026-12-10 r6)"
type Endpoint struct {
    metav1.TypeMeta   `json:",inline"`
    metav1.ObjectMeta `json:"metadata,omitempty"`
    Spec   EndpointSpec   `json:"spec"`
    Status EndpointStatus `json:"status,omitempty"`
}

// +kubebuilder:validation:Enum=open;webhook;bearer-token
type EndpointType string

// +kubebuilder:validation:XValidation:rule="self.type == 'open' ? !has(self.credentialRef) && !has(self.secretRef) : has(self.credentialRef) != has(self.secretRef)",message="webhook and bearer-token need exactly one of credentialRef or secretRef; open has neither (FR-170, FR-173, 00 §19.2)"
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
    // (bearer-token; type bearer-token) (DM-INV-33/34). Contained association AS-12: changes
    // governed by this Endpoint's adminRelate; referencing requires the Credential's
    // adminConnect unset for users (FR-184). At most one Endpoint per Credential (DM-INV-35;
    // accepted 2026-12-10 r6). Selected from existing Credentials only (00 §18.7).
    // +optional
    CredentialRef *LocalObjectRef `json:"credentialRef,omitempty"`
    // ... or an unmanaged Secret in the system namespace holding the shared secret / token
    // (new 2026-12-11 r7, 00 §19.2; §2.3).
    // +optional
    SecretRef *SecretKeyRef `json:"secretRef,omitempty"`

    // Side flags (FR-174). internal: exposed under the internal base URL; external: exposed
    // under the external base URL. Neither = disabled. (Revised 2026-12-11 r7: DM-INV-37
    // withdrawn, A-19.) Revised 2026-12-10 r6 (00 §18.6): both are required in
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

    // DeliveryIDHeader — Withdrawn (2026-12-11 r7: not requested) — A-21, A-40: no dedupe.

    // Optional link to the configuration page on the external system, used as a reminder link
    // on rotation (FR-170, UC-14 step 4; kept as optional reminder link: A-11 (g), accepted
    // 2026-12-10 r6).
    // +optional
    // +kubebuilder:validation:Pattern=`^https://\S+$`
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
    // +kubebuilder:validation:Pattern=`^[A-Za-z0-9-]+$`
    Header string `json:"header,omitempty"`
    // +kubebuilder:default="sha256="
    Prefix *string `json:"prefix,omitempty"`
}

// A-05 (accepted 2026-12-10 r6): includeHeaders never copies authentication material.
// +kubebuilder:validation:XValidation:rule="!has(self.includeHeaders) || self.includeHeaders.all(h, !(h.lowerAscii() in ['authorization','cookie','proxy-authorization']))",message="Authorization and Cookie headers cannot be copied into the message (A-05)"
type WebhookPayload struct {
    // Request headers copied into the input message (e.g. X-GitHub-Event). Never the
    // Authorization or Cookie headers (CEL above) nor the Endpoint's own signature header
    // (API check against spec.webhook.signature.header; DM-INV-42).
    // +optional
    IncludeHeaders []string `json:"includeHeaders,omitempty"`
    // Text placed before the payload in the input message (plain text; no templating).
    // +optional
    Preamble string `json:"preamble,omitempty"`
    // Max accepted body; larger → 413. Revised 2026-12-10 r6 (00 §18.8): the inbound payload
    // limit is 1 MiB, so this per-Endpoint value may only lower it (maximum 1048576,
    // DM-INV-40); create-time value from Helm defaults.endpoint.webhook.payload.maxBodyBytes.
    // +kubebuilder:default=1048576
    // +kubebuilder:validation:Minimum=1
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
`IngressReady` (True `Accepted` / False `RouteRejected`;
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
credentialRef: {name: api-bearer-token}     # Credential of type bearer-token, created beforehand as a Credential (00 §18.7); alternatively secretRef: {name, key}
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
item[0] <sep> item[1] <sep> … item[n-1]
<sep> <generated: Available connections>        (if any Connection/GitRepository)
<sep> <generated: GitRepository clone instructions, one per GitRepository>   (MVP, FR-112)
```

`<sep>` is not decided: the proposed `"\n\n"` was part of A-26, which the product owner
rejected (2026-12-11 r7); open as DM-Q-26.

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
| Model API URL per Runtime Agent (*new 2026-12-11 r7*, A-30) | `Model.spec.baseUrl` of the Runtime Agent's Model | `Worker.status.runtimeAgents[].modelBaseUrl`; Worker page informational message ("these APIs are permitted for this Worker's agents") |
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
| setting/changing a `secretRef` (any credential slot; *new 2026-12-11 r7*, `00` §19.2) | DM-INV-08 only (container's adminEdit): an unmanaged Secret is not a console object, so no adminConnect / adminRelate applies |
| removing/replacing such an entry, reordering it, or changing its attributes (binding `in/name/format/encoding`) | DM-INV-12 (**container's** adminRelate) |
| inline `text` items | part of the Worker's spec (AS-2). *Revised 2026-12-10 (FR-017/FR-018, DM-Q-14 closed):* editing the text of an existing item in place → DM-INV-08 (Worker's adminEdit); adding, removing or moving an inline item (chain composition) → DM-INV-12 (Worker's adminRelate), like any chain entry |
| `spec.runtime.harnessProfile` ≠ Helm default | **Withdrawn (2026-12-10 r2: no harness override, `00` §14.5; DM-INV-27 withdrawn).** |

---

## 7. Invariants and cross-object validation rules

Enforcement column: **API** = console API on save (authoritative, returns 4xx);
**SCH** = the kind's JSON Schema + CEL rules (§2.5), evaluated by the console API and the
controller (with the `crd` backend: CRD OpenAPI/CEL at apply); **CTRL** = controller re-check,
reported as condition (git may be edited out-of-band). *(VAP and WH withdrawn 2026-12-11 r7,
§2.5.)*

| ID | Rule | Source | Enforcement |
|---|---|---|---|
| DM-INV-01 | The console name (label `console.adc.dev/name`) matches `^[a-z0-9]([-a-z0-9]*[a-z0-9])?$` and is ≤ 63 characters (a DNS label — Kubernetes validity). | FR-030, inputs §4 | SCH (pattern on name and refs), API, CTRL |
| DM-INV-02 | *(Revised 2026-12-11 r7, A-22: the Worker ≤ 40 / Model ≤ 22 limits are withdrawn.)* The **Runtime Agent id** `<worker>-<model>` must itself be a valid DNS label (≤ 63), because it names generated runtime objects and label values (`06` §1.2); a Worker save that would produce an invalid id is rejected. No other length limits. | FR-030, A-22 | API, CTRL (`Valid=False, NameTooLong`) |
| DM-INV-03 | Names and kinds are immutable; rename = copy + delete. | FR-032 | inherent (ConfigMap name immutable); API, CTRL |
| DM-INV-04 | Names unique per kind (inherent: ConfigMap name includes the kind). Additionally Connection and GitRepository names are unique **across both kinds**, because both produce gateway objects and URL paths named after them (`06` §1.2). | FR-030 | inherent; API, CTRL |
| DM-INV-05 | **Runtime Agent id uniqueness:** for all Workers W and Models M in W.modelRefs, the strings `W-M` are pairwise distinct across the installation (e.g. Worker `a-b`+Model `c` vs Worker `a`+Model `b-c`). Checked on Worker save (a new Model has no Worker associations, so Model creation cannot collide; `08` I-4). Duplicate rejection kept (A-22). | FR-072 | API, CTRL (`Valid=False, RuntimeAgentNameCollision`; adapter refuses to generate the colliding agent) |
| DM-INV-06 | **Reference existence:** every `promptRef`, `modelRefs[]`, `connectionRefs[]`, `gitRepositoryRefs[]`, `endpointRefs[]`, `credentialRef` (Model, Endpoint) and `credentialBinding.credentialRef` names an existing object of the right kind not being deleted. A `secretRef` is **not** checked (`00` §19.2; a missing Secret surfaces at runtime, `06` §8). *(Revised 2026-12-11 r7: `tls.caBundleRef` withdrawn; deleting a referenced object is not blocked, DM-INV-22, so the check also reports references that became dangling.)* | FR-035 | API (reject 422), CTRL (`ReferencesResolved=False, ReferenceNotFound`) |
| DM-INV-07 | **Kind-only creation** *(revised 2026-12-10 r6, `00` §18.6)*: a kind can only be created by admin **iff its configured default `defaults.<kind>.permissions.adminEdit` is `true`** (§2.2.1). With the shipped chart defaults these are Model, Connection, GitRepository, Credential and Endpoint; no kind is hard-coded or special-cased. | FR-012, `00` §18.6 | API (`403 adminOnlyKind`, reading the configured defaults) |
| DM-INV-08 | **adminEdit:** if set on a resource, only admin may update or delete it (incl. Credential value write/rotate; incl. setting/clearing an Endpoint's `internal`/`external` flags). | FR-014, FR-042, §5 matrix | API (`403 adminEdit`) |
| DM-INV-09 | **Credential value display** *(rewritten 2026-12-11 r7, `00` §19.2, A-24, A-36)*: anyone permitted to set the value (DM-INV-08) may display it at any time; never in list/get responses. No audit-specific handling, no time limit. | FR-016, `00` §19.2 | API |
| DM-INV-10 | **Flags admin-only:** a user request whose resulting `spec.permissions` (after defaulting from the configured kind defaults) differs from the stored one is rejected. On create by a user, flags must equal the **configured** kind defaults `defaults.<kind>.permissions` (§2.2.1; revised 2026-12-10 r6). | FR-010, FR-011, `00` §18.6 | API (`403 flagsAdminOnly`) |
| DM-INV-11 | **adminConnect on add:** adding a contained object (AS-1, AS-3, AS-4, AS-5, AS-6, AS-7, AS-9, AS-11, AS-12) whose **contained object** has adminConnect set requires admin. Existing relations are unaffected when the flag is set later. Re-saving an object that already contains the relation is not an "add". | FR-015, FR-177, FR-184, Q-3, UC-7 7a, `00` §13.5 | API (`403 adminConnect`) |
| DM-INV-12 | **adminRelate on the container** *(revised 2026-12-10, `00` §13.5)*: if the **containing** object has adminRelate set, only admin may add, remove, replace, reorder or change attributes of entries in its contained lists (AS-1, AS-3…AS-7, AS-9, AS-11, AS-12). The contained object's adminRelate is irrelevant. Inline chain items count as chain entries for add/remove/move; editing their text in place is governed by adminEdit only (AS-2, §6). | FR-017, FR-018, FR-020, Q-2, `00` §13.5 | API (`403 adminRelate`) |
| DM-INV-13 | **Composite user check:** a user change to a container's relations requires the container's adminEdit unset AND the container's adminRelate unset AND DM-INV-11 for each added contained object. | FR-019 | API |
| DM-INV-14 | **Credential type compatibility** (applies to `credentialRef` only; a `secretRef` has no type): Model → `api-key` or `bearer-token`; Endpoint → see DM-INV-34; binding with `encoding: basic` → `basic-auth`, or token type with `basicUsername` set; binding `encoding: none` → not `basic-auth`. *(Revised 2026-12-11 r7: `tls.caBundleRef` withdrawn.)* | FR-040, FR-043 | API, CTRL (`Valid=False, CredentialTypeMismatch`) |
| DM-INV-15 | **Use matches capability** (Worker `connectionRefs` `outbound`/`inbound` flags). **Withdrawn (2026-12-10 r2: Connection is outbound only; the use flags are withdrawn, `00` §14.1).** | — | — |
| DM-INV-16 | **Webhook ID uniqueness.** **Withdrawn (2026-12-10 r2: the Webhook ID is replaced by the Endpoint name, which is unique per kind, `00` §14.1).** | — | — |
| DM-INV-17 | **Rule sanity within an origin:** rule names unique; no two rules with identical (pathMatch, path, method) but different credential binding. Applies to Connection and GitRepository alike. | UC-4 2a | SCH (listMapKey), API |
| DM-INV-18 | **Worker-level egress ambiguity.** **Withdrawn (2026-12-11 r7: not requested)** — A-17. | — | — |
| DM-INV-19 | **URL hygiene:** origins are `https://host[:port]` (no path, query, userinfo, wildcard); the GitRepository `url` is HTTPS, has no credentials or query, and its origin equals one of its `egress.origins[].origin` (*revised 2026-12-10 r2:* the `.git` suffix and `provider: github` host rules are withdrawn with `provider`). | FR-090, FR-110, UC-5 2a | SCH (pattern, CEL), API |
| DM-INV-20 | **Size limit:** Prompt text ≤ 64 KiB (bytes; decided 2026-12-10 r6, `00` §18.8). *(Withdrawn 2026-12-11 r7: not requested — A-26: inline chain text ≤ 64 KiB, rendered system prompt ≤ 256 KiB, chain ≤ 50 items.)* | FR-060, `00` §18.8 | API, SCH (coarse), CTRL (`InvalidSpec`) |
| DM-INV-21 | **Runtime capability limits** (18 − D distinct Prompts). **Withdrawn (2026-12-11 r7: not requested)** — A-26. kagent's own limit of 20 prompt data sources per AgentTemplate is a runtime fact; exceeding it is reported by kagent (`06` §5, §8). | — | — |
| DM-INV-22 | **Deletion protection** (409 while referenced, finalizer `console.adc.dev/in-use`). **Withdrawn (2026-12-11 r7: not requested)** — A-24. Deleting a referenced object is allowed; its containers report `ReferencesResolved=False, ReferenceNotFound` (DM-INV-06). | — | — |
| DM-INV-23 | **Worker deletion:** allowed subject to DM-INV-08; if the Worker's adminRelate is set and it contains at least one object, user deletion is denied (deleting removes its contained lists). Deleting a Worker deletes all its Runtime Agents, their inbound routes and proxy routing-table entries (its Endpoint URLs then answer `404`), and its status ConfigMap. The Endpoints themselves are unaffected. | FR-021, FR-076, UC-13, `00` §13.5 | API, CTRL (finalizer `console.adc.dev/runtime-cleanup`) |
| DM-INV-24 | **Credential deletion** deletes its value (A-24, `00` §19.2): the Credential's Secret in the secrets namespace, the entry in a store outside Kubernetes (`06` §3.1.1) and its materialisations. An unmanaged Secret named by a `secretRef` is never touched. | FR-045, `00` §19.2 | API + CredentialStore |
| DM-INV-25 | **No secret values in git:** no console kind has a value field. *(Withdrawn 2026-12-11 r7: not requested — the API scan refusing commits that contain known values.)* | FR-041, FR-132 | schema |
| DM-INV-26 | **Optimistic concurrency:** updates carry the version the client loaded (git blob SHA of the manifest = ETag); mismatch → `409`. | FR-034, Q-16 | API |
| DM-INV-27 | **Harness profile exists / admin-only override.** **Withdrawn (2026-12-10 r2: one harness for all Workers set in the Helm values; no per-Worker override, `00` §14.5).** | — | — |
| DM-INV-28 | **Inbound target** (`inbound.targetModel` ∈ `modelRefs`). **Withdrawn (2026-12-10 r3: no fan-out and no inbound target; the request path names the Runtime Agent, `00` §15.1). A Worker with zero Models has no Runtime Agents and no Endpoint URLs; its subscriptions are kept (FR-073).** | — | — |
| DM-INV-29 | **Webhook shared secrets are generated.** **Withdrawn (2026-12-11 r7: not requested)** — `00` §19.2: the value is a text field with a Generate button; a typed value is allowed. | — | — |
| DM-INV-30 | **Storage envelope** (§2.0): ConfigMap name `<kind>.<name>`; annotations `console.adc.dev/kind` and `console.adc.dev/schema-version` present and supported; label `console.adc.dev/managed: "true"` and matching kind/name labels; exactly one data key `spec.yaml`. | ADR-001, `00` §13.11 | API, CTRL (`Valid=False, EnvelopeInvalid` / `UnsupportedSchemaVersion`) |
| DM-INV-31 | **No status in git or on the object ConfigMap:** `status.yaml` exists only in `adc-status`; the API refuses to commit a `status` key or a `status.yaml` data key. | ADR-001 | API |
| DM-INV-32 | **Existing Credential entries.** **Withdrawn (2026-12-11 r7: not requested)** — `source.type: existing` withdrawn (`00` §19.2: pre-existing values are used through `secretRef`). | — | — |
| DM-INV-33 | *(New 2026-12-10 r2; revised 2026-12-11 r7.)* **Endpoint credential presence:** exactly one of `credentialRef` / `secretRef` for `type: webhook` and `type: bearer-token`; neither for `type: open`. | FR-170, FR-173, UC-19 1b, `00` §19.2 | SCH (CEL), API (422) |
| DM-INV-34 | *(New 2026-12-10 r2.)* **Endpoint Credential type matches Endpoint type** (`credentialRef` only): `webhook` → Credential `type: webhook-shared-secret`; `bearer-token` → Credential `type: bearer-token`. Changing an Endpoint's `type` requires a matching credential in the same save. | FR-043, FR-172 | API (422), CTRL (`Valid=False, CredentialTypeMismatch`) |
| DM-INV-35 | *(New 2026-12-10 r2; accepted 2026-12-10 r6, A-11 (d).)* **One Endpoint per Credential:** a Credential is referenced by at most one Endpoint (and an Endpoint Credential is not also used as a Model key or egress binding). Not checked for `secretRef` (`00` §19.2). | FR-173, Q-36 d, UC-19 1c | API (422 `CredentialAlreadyUsedByEndpoint`), CTRL |
| DM-INV-36 | *(New 2026-12-10 r3; revised r6.)* **Modes follow the Endpoint type; no stored mode:** neither Endpoint nor Worker has an invocation-mode field; served modes are derived: `open`/`bearer-token` → async, sync, sync-streaming; **`webhook` → async only, input-only — no result retrieval** (`00` §18.4). Manifests carrying a mode field are `InvalidSpec`. (Runtime: on a `webhook` Endpoint every body, including an A2A request, is wrapped as the input of a new async A2A message, `06` §6.4; A-41, 2026-12-11 r7.) | FR-186, `00` §15.2, §16.3, §17, §18.4 | SCH (no such field), CTRL |
| DM-INV-37 | **External side needs an external base URL.** **Withdrawn (2026-12-11 r7: not requested)** — A-19. | — | — |
| DM-INV-38 | *(New 2026-12-10 r2.)* **Subscription referential integrity:** each `Worker.spec.endpointRefs[]` entry is unique and names an existing Endpoint not being deleted (DM-INV-06); subscribing to a **disabled** Endpoint is allowed (UC-21 2c). Every proxy routing-table entry and inbound route rule corresponds to exactly one (Endpoint ∈ `endpointRefs`, Runtime Agent of that Worker) pair; nothing else is routed (no fan-out, `00` §15.1). *(Revised 2026-12-11 r7: "an Endpoint with subscribers cannot be deleted" withdrawn with DM-INV-22, A-24.)* | FR-177, FR-178 | SCH (listMapKey), API, CTRL (desired-set diff, `06` §1.4) |
| DM-INV-39 | *(New 2026-12-10 r2; accepted 2026-12-10 r6, A-11 (c).)* **Reserved Endpoint names:** names that collide with paths of the Inbound Auth Proxy (`healthz`, `livez`, `readyz`, `metrics`) are rejected. | FR-171, Q-36 c | SCH (CEL), API |
| DM-INV-40 | *(New 2026-12-10 r6, `00` §18.8.)* **Inbound payload ≤ 1 MiB:** `Endpoint.spec.webhook.payload.maxBodyBytes` ≤ 1 048 576 (may only lower the limit); Helm `defaults.endpoint.webhook.payload.maxBodyBytes` and `inbound.proxy.maxBodyBytes` ≤ 1 048 576. The proxy rejects larger bodies of **every** Endpoint type with `413` (`06` §6.4). | `00` §18.8, FR-179 | SCH, API, Helm schema, proxy |
| DM-INV-41 | *(Rewritten 2026-12-11 r7, `00` §19.4, A-30, A-42.)* **Model from the configured providers:** `provider` ∈ {`anthropic`, `bedrock`, `openai`}; `modelId` is listed in Helm `models.providers.<provider>.models`; `baseUrl` and exactly one of `credentialRef` / `secretRef` are set; every key of `fields` is a field defined in `models.providers.<provider>.fields[]`, its value matches the field `type`, an enum value is in `values`; empty values are not stored. A Helm upgrade that would invalidate an existing Model fails (pre-upgrade hook, §3.2.1). | `00` §19.3 A-30, A-42, §19.4 | API (422 `ModelNotAvailable` / `FieldNotAvailable`), CTRL (`Valid=False`, same reasons), Helm pre-upgrade hook |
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
Console-Change-Id: <uuidv7, same as console.adc.dev/change-id>
Console-Action: create|update|delete|write-value|set-flags
Console-Trace-Id: <W3C trace id of the API request>
```

* `<verb>` ∈ `create`, `update`, `delete`, `write-value` (value typed or generated on an existing
  Credential: `valueVersion` bump), `set-flags` (only flags changed). *Added 2026-12-10 (`07`
  I-43):* `write-value`. A Credential **create** that carries a value stays `create`.
  `Console-Action` always equals `<verb>`. *Withdrawn (2026-12-11 r7: not requested):* verb
  `rotate` (a new value is a `write-value`, `00` §19.2), trailers `Console-Role` (only used by
  the withdrawn git-side check, A-33) and `Console-Actor-Name`.
* Author and committer are the console's git identity (Helm `gitops.commitAuthor`); the acting
  person is recorded in the subject and trailers, so authorship cannot be forged by choosing a
  git author name. The IdP subject is an opaque identifier, not an email address.
* Example:

```
update worker/review by oidc|d4e5f6

models: +beta

Console-Actor: oidc|d4e5f6
Console-Change-Id: 0193aa2c-8e10-7f3b-91a2-b3c4d5e6f702
Console-Action: update
Console-Trace-Id: 4bf92f3577b34da6a3ce929d0e0e4736
```

---

## 9. Validation flow summary (who checks what)

1. **Console API** (save): envelope (§2.0) and JSON Schema of (kind, schema-version) incl. CEL
   rules, the DM-INV rules marked API (withdrawn ones excluded), permission rules evaluated
   against the **configured** per-kind defaults (§2.2.1) and the configured model providers
   (§3.2.1), then one commit.
2. **Helm upgrade**: the pre-upgrade hook checks existing Models against the new
   `models.providers` values and fails the upgrade if one would become invalid (DM-INV-41, A-42).
3. **Console controller**: envelope + schema + cross-object re-check (out-of-band edits;
   missing flags read with the configured defaults, `PermissionsDefaulted`; DM-INV-41),
   status ConfigMaps, finalizer `console.adc.dev/runtime-cleanup` (DM-INV-23); invokes the
   Runtime Adapter only for valid objects. An invalid object keeps its previously generated
   runtime objects untouched and shows `Valid=False`.

*(Withdrawn 2026-12-11 r7: not requested — git-server branch protection (A-33), admission
policy and optional validating webhook (§2.5).)*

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
    ServerSideSchemaValidation bool // CRD/kro/XRD: true; configmap: false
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
    // Cluster objects this backend needs (e.g. CRDs, RGDs, XRDs)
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
| `configmap` (MVP) | ConfigMap envelope (§2.0) | status ConfigMaps in `adc-status` (§2.4) | validation in console API and controller (§2.5) |
| `crd` | `apiVersion: console.adc.dev/<v>`, `kind: <Kind>`, `metadata` (name = console name), `spec` = same YAML as `spec.yaml` | `.status` subresource | CRDs generated from the same Go types; CEL markers become `x-kubernetes-validations` |
| `kro` | instance of the RGD-generated API for the kind (spec = same YAML) | the instance's status (kro-managed + controller-written fields) | unverified (`06` GAP-31) |
| `crossplane` | XR of the kind's XRD (spec = same YAML) | XR status | unverified (`06` GAP-31) |

### 10.2 Schema versions (all backends)

* **Schema version:** `v1alpha1` is the only version in the MVP, carried in annotation
  `console.adc.dev/schema-version` (configmap backend) or in `apiVersion` (crd backend). The
  group name `console.adc.dev` is a placeholder (ADR-001); with the configmap backend it
  appears only in label/annotation keys.
* **JSON Schema per (kind, version)** is generated from the Go types at build time and embedded
  in the console image. *(Publishing it at `/api/schemas/…`: Withdrawn (2026-12-11 r7: not
  requested).)*
* Nothing has been released, so all draft changes of 2026-12-10 … 2026-12-11 (rounds r1–r7:
  e.g. Endpoint kind, `Worker.endpointRefs`, the Model `fields` / `baseUrl` replacing `effort`,
  `maxTokens`, `parameters`, `endpoint`, the credential-slot `secretRef`, the reduced Credential)
  are applied to v1alpha1 directly (Issues I-15, I-21…I-35).
* *(Withdrawn 2026-12-11 r7: not requested — the procedure for a later schema version: dual
  read, conversion functions, the admin action "Upgrade repository", conversion webhook. It is
  designed when a second version is needed.)*

### 10.3 Migration ConfigMap → CRD (and → kro / Crossplane)

`00` §13.11 asks only that storage be modular so it can be switched later. What the MVP
guarantees for such a switch: the logical objects (§3) and the git file paths (§8.1) are
backend-independent, and runtime objects are keyed by (console kind, console name), not by the
storage object (`06` §1.3). *(Withdrawn (2026-12-11 r7: not requested) — the step-by-step
migration design (dual-read backend, "Switch storage to CRD" commit, finalizer hand-over,
composition adoption). kro / Crossplane are unverified (`06` GAP-31); the migration is designed
when a switch is decided.)*

### 10.4 Runtime-side versioning

* **Runtime output versioning:** generated runtime objects carry
  `console.adc.dev/adapter-version`; when the adapter's mapping changes, the controller
  regenerates all runtime objects (no git change needed, because runtime objects are not in
  git). *(Admin-action gate for mapping changes that recreate Runtime Agents: Withdrawn
  (2026-12-11 r7: not requested).)* (Changing the single harness image in the Helm values changes the Harness object,
  not the Agents' immutable `harnessRef`, `06` §3.6.)
* **Runtime API version changes** (e.g. kagent moving beyond `v1alpha3`) affect only the
  adapter (NFR-012); the console kinds do not change.
* **Connector templates** — Withdrawn (2026-12-10 r2: no Connector catalog, `00` §14.2).

---

## 11. Assumptions and open questions

| ID | Topic | Proposal / question |
|---|---|---|
| DM-Q-1 | Git-side protection | **Withdrawn (2026-12-11 r7: not requested)** — A-33: what is done to the GitOps repo outside the console is not the console's concern. |
| DM-Q-2 | Namespaces | Console objects in `adc-objects`; status in `adc-status`; runtime objects in `adc-runtime`, `adc-egress` and (inbound path, Endpoint credentials) `adc-system` (`06` §1). Unmanaged Secrets named by `secretRef` must exist in the consumer namespace (§2.3). Single target cluster. |
| DM-Q-3 | Credential types | Spec's proposed set (kebab-case) adopted; no separate `git-token` type (binding encoding covers it). Confirm. |
| DM-Q-4 | Rule matching | Prefix (segment-wise) and Exact only; no glob/regex in v1alpha1 (Issues I-4; FR-090 updated). |
| DM-Q-5 | Max counts | **Withdrawn (2026-12-11 r7: not requested)** — no list counts or field lengths beyond Kubernetes validity (`00` §19.1). |
| DM-Q-6 | Rotation overlap | **Withdrawn (2026-12-11 r7: not requested)** — A-15. |
| DM-Q-7 | Branch prefix default | **Withdrawn (2026-12-10 r2: Workers do not get their own branches; no branch convention, `00` §14.2).** |
| DM-Q-8 | Clone directory | `/tmp/repos/<gitrepository-name>` default. Depends on the runtime's writable filesystem. |
| DM-Q-9 | Profiles | **Withdrawn (2026-12-10 r2: no harness profiles or override; one harness set in the Helm values, `00` §14.5).** |
| DM-Q-10 | Audit annotations | **Withdrawn (2026-12-11 r7: not requested)** — A-29; annotations removed (§2.1). |
| DM-Q-11 | ConfigMap envelope keys | Name `<kind>.<name>`; annotations `console.adc.dev/kind`, `console.adc.dev/schema-version`; labels `console.adc.dev/managed`, `console.adc.dev/kind`, `console.adc.dev/name`; data key `spec.yaml` (§2.0). Confirm key names (group placeholder `console.adc.dev`). |
| DM-Q-12 | adminRelate on non-containers | **Closed 2026-12-10 r2** (`00` §14.6): the field is kept on Prompt and Credential, has no effect, and its checkbox is disabled. |
| DM-Q-13 | Reasoning effort values | **Resolved 2026-12-10 r3** (`00` §15.4); superseded r6 (`00` §18.1); **superseded 2026-12-11 r7** (`00` §19.4): no effort field; OpenAI `reasoningEffort` and Bedrock `additionalModelRequestFields` are model-specific fields from Helm (§3.2.1). |
| DM-Q-14 | Inline text under a Worker's adminRelate | **Closed 2026-12-10** (aligned with `02` FR-017/FR-018): inline text is part of the Worker's spec; its content is governed by the Worker's adminEdit, the chain composition (adding, removing, moving inline or `promptRef` items) by the Worker's adminRelate. The earlier proposal (inline items freely added/removed while the `promptRef` sequence is unchanged) is withdrawn. |
| DM-Q-15 | Status location | Status ConfigMap per object in `adc-status` (§2.4, ADR-001) vs controller-written annotations on the object ConfigMap. Proposal adopted; confirm. |
| DM-Q-16 | Credential reveal copy | **Withdrawn (2026-12-11 r7: not requested)** — A-36: the console displays the value from the Credential's own Secret (§3.1, `06` §3.1.1). |
| DM-Q-17 | Webhook Endpoint settings (new r2) | **Accepted 2026-12-10 r6** (A-11): per-Endpoint signature settings with GitHub-compatible defaults (`X-Hub-Signature-256`, `sha256=`; create-time values from Helm `defaults.endpoint.webhook`), optional external-system configuration URL as reminder link, payload options (`includeHeaders` per DM-INV-42, `preamble`, `maxBodyBytes` ≤ 1 MiB). *(Delivery-id header withdrawn 2026-12-11 r7, A-21/A-40.)* |
| DM-Q-18 | Async results on webhook Endpoints (new r3) | **Decided 2026-12-10 r6** (`00` §18.4; A-03 accepted): webhooks are input-only and asynchronous; no result retrieval, no streaming, no task operations on `webhook` Endpoints. Callers that need results use an `open` or `bearer-token` Endpoint; a Worker may answer through its own logic (out of scope). |
| DM-Q-19 | Disabled Endpoint representation (new r2) | **Accepted 2026-12-10 r6** (A-11): a disabled Endpoint is `Ready` with the informational condition `Enabled=False, Disabled` and a UI badge (not `Degraded`). |
| DM-Q-20 | GitRepository default branch (new r2) | The clone instructions use the remote's advertised default branch (`origin/HEAD`); the former `defaultBranch` field is withdrawn with the access modes. Is an explicit branch field needed for repositories whose working branch is not the default? |
| DM-Q-21 | Endpoint name and defaults (new r2) | **Accepted 2026-12-10 r6** (A-11) and **re-based on `00` §18.6:** name ≤ 63, reserved names (DM-INV-39); side flags on create and permission defaults are Helm `defaults.endpoint.*` (chart: `internal` only; adminEdit → admin-only creation), with no Endpoint-specific rule. |
| DM-Q-22 | Models list vs existing Models (new r6) | **Decided 2026-12-11 r7** (A-42, `00` §19.4): a Helm upgrade fails if it would remove a model id, a field or a field value still used by a Model (pre-upgrade hook, §3.2.1). |
| DM-Q-23 | Missing flags in out-of-band manifests (new r6) | **Accepted 2026-12-11 r7** (A-43): read with the currently configured kind default, reported `Valid=True, PermissionsDefaulted` (informational). |
| DM-Q-24 | `secretRef` with `encoding: basic` (new r7) | Open question, no design: the console cannot compute `base64(username:value)` from an unmanaged Secret (for a Credential, ESO templating does it, `06` §3.1). How basic-encoded injection works for a `secretRef` is undecided. |
| DM-Q-25 | TLS to private origins (new r7) | Open question, no design: with `tls` withdrawn, Connections reach origins with system CA roots only. Is a private CA needed for any MVP Connection (e.g. Nexus, SonarQube)? |
| DM-Q-26 | System-prompt chain separator (new r7) | Open question, no design: A-26 (including the `"\n\n"` separator) was rejected; what separates chain items in the rendered prompt? |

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
| I-8 | **FR-093** rejects Workers selecting overlapping Connections with different Credentials "as ambiguous". With the per-Connection gateway path scheme chosen in `06` §2.3 the agent addresses each Connection explicitly, so no runtime ambiguity exists. | DM-INV-18 implemented as specified (spec precedence); recommend relaxing FR-093 to a warning. | RESOLVED (proposed default) — keep rejection: `02` Q-27 marks A-17 accepted r6; `00` §18.10 names only A-01…A-13, so the confirmation is bundled in `09` A-47. DM-INV-18 stays as specified. *Superseded 2026-12-11 r7:* A-17 rejected; DM-INV-18 withdrawn. |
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
| I-17 | **`Worker.invocationMode` and `maxConcurrentInvocations`** were console invocation settings; the console no longer invokes (`00` §13.6). | *Revised 2026-12-10 r4:* `invocationMode` **withdrawn** (`00` §16.3; mode chosen per request, constrained by Endpoint type, DM-INV-36); `maxConcurrentInvocations` kept as an agentgateway concurrency limit on the Runtime Agent's inbound route (`06` §6.3, VERIFY V-22). RESOLVED. *Superseded 2026-12-11 r7:* `maxConcurrentInvocations` withdrawn (A-18). |
| I-18 | **Webhook endpoints** were served by the console's Webhook Receiver; then by the Inbound Auth Proxy (ADR-004). | *Superseded 2026-12-10 r2:* webhooks are an Endpoint type (§3.8); URLs are Endpoint URLs. RESOLVED. |
| I-19 | **Credential `source`** changed from `mode: console-managed\|external` + `remoteKey` to `type: managed\|existing` + `remoteRef` (`00` §13.8). | RESOLVED here (§3.1, DM-INV-24/29/32); mechanics flagged to revisit (DM-Q-16, `06` GAP-29). *Superseded 2026-12-11 r7 (I-36):* `type: managed|existing` withdrawn; Credentials are console-managed, pre-existing values use `secretRef`. |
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
| I-30 | **Effort list from Helm** (`00` §18.1): `ModelEffort` was `default` only; Model provider `anthropic` only. | RESOLVED here — §3.2, new §3.2.1 (`models.available[].{provider, modelId, displayName, efforts[]}`), DM-INV-41, DM-Q-22; enum widened, `openai` provider added (additive). Mapping per provider in `06` §3.2. `02` FR-050/FR-054/UI-19 to be aligned by its owner. *Superseded 2026-12-11 r7 (I-37):* model-specific fields per provider from Helm replace the effort list. |
| I-31 | **No inline Credential creation** (`00` §18.7): §8.3 described a two-file commit "Credential + Endpoint with a console-generated secret/token"; `09` A-14 assumed a generated Endpoint Credential. | RESOLVED — §3.1 note, §3.8 bullets, DM-INV-29, §8.3; A-14 is moot (the Credential's flags are chosen when it is created as a Credential). |
| I-32 | **Limits** (`00` §18.8): Prompt 64 KiB was proposed; webhook `maxBodyBytes` allowed up to 10 MiB. | RESOLVED — DM-INV-20 (decided), DM-INV-40 (≤ 1 MiB for every inbound body), `WebhookPayload.MaxBodyBytes` maximum 1 MiB. |
| I-33 | **Webhooks input-only; shared identity accepted** (`00` §18.4, §18.5). | RESOLVED — §3.8 bullets, DM-INV-36, DM-Q-18 decided; `06` GAP-36 closed as accepted. |
| I-34 | **Accepted A-01…A-13** (`00` §18.10) affecting this document: A-03 (DM-Q-18), A-05 (DM-INV-42), A-07 (disabled Endpoint keeps its Credential materialisation), A-11 (DM-Q-17, DM-Q-19, DM-Q-21, DM-INV-35, DM-INV-39), A-12/A-13 (runtime, `06`). A-01 and A-09 are changed by `00` §18.3 / §18.1–§18.2 (`06`). | RESOLVED — marked "(accepted 2026-12-10 r6)". |

Issues from the 2026-12-11 decisions, round 7 (`00` §19):

| ID | Issue | Status |
|---|---|---|
| I-35 | **Scope discipline** (`00` §19.1, §19.3): removed as not requested — A-15 (rotation overlap, `previous`, DM-Q-6), A-17 (DM-INV-18, `AmbiguousEgressRules`), A-18 (`maxConcurrentInvocations`), A-19 (DM-INV-37, `ExternalBaseUrlNotConfigured`), A-21/A-40 (`deliveryIdHeader`), A-22 (Worker 40 / Model 22 name limits; duplicate rejection kept, DM-INV-02/05), A-24 (audited reveal, DM-INV-22 deletion blocking and the `in-use` finalizer), A-26 (DM-INV-21, rendered/inline/chain caps, separator → DM-Q-26), A-29 (audit annotations, `AuditAnnotationsMismatch`, DM-Q-10), A-33 (L2 git protection, DM-Q-1, `Console-Role`), A-36 (reveal copy, DM-Q-16), DM-Q-5 (MaxItems / MaxLength beyond Kubernetes validity), admission policies and optional webhook (§2.5), origin `tls` (→ DM-Q-25), Credential `generation` / `rotation` / `RotationDue`, DM-INV-25 value scan, DM-INV-29, schema publishing, versioning/migration procedures (§10.2, §10.3), mapping-change admin gate (§10.4). | RESOLVED here. |
| I-36 | **Credential slots** (`00` §19.2): `credentialRef` or `secretRef {name, key}` on Model, egress bindings (Connection, GitRepository) and Endpoint; Credential reduced to console-managed values (`source.type: existing`, `properties`, `version`, DM-INV-32 withdrawn); value text field + Generate; display by anyone permitted to set it; deleting deletes the value. | RESOLVED — §2.3, §3.1, §3.2, §3.3, §3.8, §6, DM-INV-06/09/14/24/33/34/35; open: DM-Q-24. |
| I-37 | **Model** (`00` §19.3 A-30, A-42; §19.4): providers `anthropic`/`bedrock`/`openai`; required `baseUrl` and credential; `fields` from Helm `models.providers.<provider>.{models, fields[]}`; Helm pre-upgrade hook; `modelBaseUrl` on Worker status. `effort`, `maxTokens`, `parameters`, `endpoint`, `unappliedSettings`, `SettingsApplied`, `models.available[]`, `defaults.model.effort` withdrawn. | RESOLVED — §3.2, §3.2.1, §3.6, §5, DM-INV-41, DM-Q-13, DM-Q-22. Bedrock endpoint/credential mapping unknown (`06` GAP-39). `02`/`04`/`08` to be aligned by their owners. |
| I-38 | **A-41, A-43** accepted: webhook A2A bodies wrapped (DM-INV-36); missing flags defaulted (DM-Q-23). | RESOLVED. |
