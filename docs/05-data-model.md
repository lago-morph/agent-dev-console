# 05 — Console Data Model

Status: draft for review. Authoritative inputs: `00-inputs.md`. Terminology: `01-glossary.md`
(used exactly). Functional requirements: `02-spec.md` (FR/UC/Q IDs referenced below).
Architecture: `03-architecture-decisions.md` (ADR-001…ADR-010 followed). Runtime mapping of
every kind defined here: `06-runtime-mapping.md`. Components that read and write these kinds:
`04-detailed-design.md`.

This document defines the console's **own**, runtime-neutral object model (NFR-010): six
console kinds (schema version `v1alpha1`), one template type that is not a console object
(Connector), the "contains" relations between them, their invariants, the storage envelope,
the GitOps repository layout and the versioning strategy. Nothing in this document names a
kagent or agentgateway field; those appear only in `06-runtime-mapping.md`.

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

| Kind | Stored as (MVP `configmap` backend) | ConfigMap name | Created by | Default flags (FR-011) |
|---|---|---|---|---|
| `Worker` | ConfigMap manifest in GitOps repo | `worker.<name>` | user, admin | all unset |
| `Prompt` | ConfigMap manifest in GitOps repo | `prompt.<name>` | user, admin | all unset |
| `Model` | ConfigMap manifest in GitOps repo | `model.<name>` | admin only (FR-012) | adminEdit |
| `Connection` | ConfigMap manifest in GitOps repo | `connection.<name>` | admin only | adminEdit |
| `GitRepository` | ConfigMap manifest in GitOps repo | `gitrepository.<name>` | admin only | adminEdit |
| `Credential` | ConfigMap manifest in GitOps repo (reference only); value in secret/ESO | `credential.<name>` | admin only | adminEdit |
| Connector | **Built-in catalog data** in the console image, extensible via Helm values (§3.7) | — | product / admin (Helm) | — |
| Runtime Agent | **Not stored.** Derived from (Worker, Model); appears only in the Worker's status | — | — | — |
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

### 1.2 ER diagram

Every relation between console objects is a **"contains" relation** (`00` §13.5): the
containing object (left side) owns the list or reference in its own spec, and **its**
`adminRelate` flag governs changes to it. The contained object's flags do not govern the
relation, except that its `adminConnect` governs *adding* it (§1.3, §6).

```mermaid
erDiagram
    WORKER ||--o{ PROMPT_CHAIN_ITEM : "contains spec.systemPrompt[] (ordered)"
    PROMPT_CHAIN_ITEM }o--o| PROMPT : "promptRef (or inline text)"
    WORKER ||--o{ WORKER_MODEL_REF : "contains spec.modelRefs[] (ordered)"
    WORKER_MODEL_REF }o--|| MODEL : "name"
    WORKER ||--o{ WORKER_CONNECTION_REF : "contains spec.connectionRefs[]"
    WORKER_CONNECTION_REF }o--|| CONNECTION : "name (+ outbound/inbound use)"
    WORKER ||--o{ WORKER_GITREPOSITORY_REF : "contains spec.gitRepositoryRefs[]"
    WORKER_GITREPOSITORY_REF }o--|| GITREPOSITORY : "name"
    WORKER ||--o{ RUNTIME_AGENT : "derived: one per Model (status only)"
    RUNTIME_AGENT }o--|| MODEL : "<worker>-<model>"
    MODEL }o--|| CREDENTIAL : "contains spec.credentialRef (inference key)"
    CONNECTION ||--o{ EGRESS_ORIGIN : "spec.egress.origins[]"
    EGRESS_ORIGIN ||--o{ EGRESS_RULE : "rules[]"
    EGRESS_RULE }o--o| CREDENTIAL : "contains credentialBinding (per rule)"
    CONNECTION ||--o| INBOUND_WEBHOOK : "spec.inbound"
    INBOUND_WEBHOOK }o--|| CREDENTIAL : "contains sharedSecretRef (webhook-shared-secret)"
    GITREPOSITORY }o--|| CREDENTIAL : "contains spec.credentialRef (git token)"
    GITREPOSITORY ||--o| INBOUND_WEBHOOK : "spec.inbound (optional, same type)"
    GITREPOSITORY ||--o{ EGRESS_RULE : "derived from accessMode (+ extraRules)"
    CONNECTOR ||--o{ CONNECTION : "spec.connectorRef (template provenance)"
    CONNECTOR ||--o{ GITREPOSITORY : "spec.connectorRef (template provenance)"

    WORKER {
        string name PK "<=40 chars"
        enum invocationMode "sync|async|sync-streaming (runtime config)"
        string harnessProfile "Helm default; admin-only override"
        bool adminEdit
        bool adminConnect
        bool adminRelate "governs its contained lists"
    }
    PROMPT {
        string name PK "<=63"
        string text "<=64 KiB"
    }
    MODEL {
        string name PK "<=22 chars"
        enum provider "anthropic"
        string modelId
        enum reasoningEffort "low|medium|high (absent = off)"
        int maxTokens
    }
    CONNECTION {
        string name PK "<=63"
        string connectorRef "template id/variant/version"
    }
    GITREPOSITORY {
        string name PK "<=63"
        string url
        enum accessMode "ro-api|ro-git|rw-branch"
        string defaultBranch
    }
    CREDENTIAL {
        string name PK "<=63"
        enum type "api-key|bearer-token|basic-auth|webhook-shared-secret|generic"
        enum sourceType "managed|existing"
        string remoteRef "reference only, never the value"
    }
    CONNECTOR {
        string id PK "e.g. git-provider/github"
        string variant
        int version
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
| AS-3 | Worker contains Model | `Worker.spec.modelRefs[]` | order (first = default inbound target, Q-11) | 0..n, unique | Worker `adminRelate` |
| AS-4 | Worker contains Connection | `Worker.spec.connectionRefs[]` | `outbound`, `inbound` use flags; inbound target Model | 0..n, unique | Worker `adminRelate` |
| AS-5 | Worker contains GitRepository | `Worker.spec.gitRepositoryRefs[]` | — | 0..n, unique | Worker `adminRelate` |
| AS-6 | Model contains Credential | `Model.spec.credentialRef` | — | exactly 1 | Model `adminRelate` |
| AS-7 | Connection contains Credential (egress binding) | `Connection.spec.egress.origins[].rules[].credentialBinding` | injection (header/query, name, format, encoding) | 0..1 per rule | Connection `adminRelate` |
| AS-8 | Connection contains Credential (webhook shared secret) | `Connection.spec.inbound.sharedSecretRef` | — | 1 if inbound set | Connection `adminRelate` |
| AS-9 | GitRepository contains Credential | `GitRepository.spec.credentialRef` (+ `extraRules[].credentialBinding`, `inbound.sharedSecretRef`) | injection (derived from provider) | 1 (+0..n) | GitRepository `adminRelate` |
| AS-10 | Connection/GitRepository → Connector | `spec.connectorRef` | template id, variant, version, parameters | 0..1; **not** a permission-relevant relation (Connector is not a resource with flags) | — |

Consequence (follows from `00` §13.5: the flag is owned by containers; FR-018): `adminRelate`
has an effect only on kinds that contain something (Worker, Model, Connection, GitRepository).
On Prompt and Credential, which contain nothing, it is stored but has no effect (`00` §3's
Credential example is superseded accordingly, `00` §3 note); the UI shows the checkbox disabled
with a hint (proposed, DM-Q-12).

---

## 2. Common conventions

### 2.0 Storage envelope (ConfigMap, MVP `configmap` backend)

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: <kind-lowercase>.<object-name>        # e.g. worker.triage
  namespace: adc-objects                      # Helm namespaces.objects
  labels:
    console.adc.dev/managed: "true"           # selector for informers, VAP and backups
    console.adc.dev/kind: <kind-lowercase>    # worker|prompt|model|connection|gitrepository|credential
    console.adc.dev/name: <object-name>       # the console name (DNS label)
  annotations:
    console.adc.dev/kind: <Kind>              # Worker|Prompt|Model|Connection|GitRepository|Credential (00 §13.11)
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
| Annotation `console.adc.dev/kind` | One of the six kinds; immutable; agrees with label `console.adc.dev/kind` and the name prefix | same |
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
// Only an admin may change them (FR-010, DM-INV-10). Kind-specific defaults
// are applied by schema defaulting (FR-011) and by the console API on create.
type Permissions struct {
    // +optional
    AdminEdit *bool `json:"adminEdit,omitempty"`
    // +optional
    AdminConnect *bool `json:"adminConnect,omitempty"`
    // +optional
    AdminRelate *bool `json:"adminRelate,omitempty"`
}
```

Per-kind defaults are set on the field in each kind (Go markers), e.g. for Model:
`// +kubebuilder:default={adminEdit: true, adminConnect: false, adminRelate: false}`.
With the `configmap` backend there is no server-side defaulting: the console applies the
JSON Schema defaults when it reads or writes `spec.yaml`, and always writes the flags
explicitly on create.

**Decision: inside `spec.yaml`, not annotations.** Justification:

1. **Schema, defaults and validation.** A typed `spec.permissions` gets JSON Schema typing (a
   string annotation `"ture"` would silently mean "unset"), and per-kind schema defaults
   implement FR-011 even for manifests written out-of-band (applied by the console and
   controller on read).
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

### 2.3 Common spec envelope

```go
// CommonSpec is embedded (inline) in every console kind's spec.
type CommonSpec struct {
    // Human-readable description (FR-033).
    // +optional
    // +kubebuilder:validation:MaxLength=1024
    Description string `json:"description,omitempty"`

    // Permission flags (FR-010). Defaults differ per kind (FR-011).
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
  name: worker.triage                         # same name as the object ConfigMap
  namespace: adc-status                       # Helm namespaces.status; not managed by ArgoCD
  labels:
    console.adc.dev/status: "true"
    console.adc.dev/kind: worker
    console.adc.dev/name: triage
  annotations:
    console.adc.dev/kind: Worker
    console.adc.dev/schema-version: v1alpha1
    console.adc.dev/object-uid: "<metadata.uid of adc-objects/worker.triage>"   # detects delete+recreate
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
* Size: a status ConfigMap is bounded well below 1 MiB (largest item: GitRepository effective
  egress, ≤ 8 origins × 32 rules).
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
| `Valid` | Object passes the controller's envelope, schema, intra- and cross-object validation (re-checked in-cluster because git can be edited out-of-band). | `Valid` / `EnvelopeInvalid`, `UnsupportedSchemaVersion`, `InvalidSpec`, `NameTooLong`, `RuntimeAgentNameCollision`, `AmbiguousEgressRules`, `CredentialTypeMismatch`, `TooManyPrompts`, `RenderedPromptTooLarge` |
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
    expression: "['Worker','Prompt','Model','Connection','GitRepository','Credential']"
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
    // Default: {adminEdit: true, adminConnect: false, adminRelate: false} (FR-011)

    // +required
    Type CredentialType `json:"type"`

    // Where the value lives in secret/ESO, and who created the entry.
    // +required
    Source CredentialSource `json:"source"`

    // How the value is generated (webhook shared secrets; FR-043). Absent = value is entered
    // by a person (managed) or exists already (existing).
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
    // webhook-shared-secret only: after regeneration the previous value stays valid for this
    // long (Q-13, proposed). The CredentialStore keeps it in property "previous".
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
| `bearer-token` | `value` | GitHub tokens (API and git), cluster read tokens |
| `basic-auth` | `username`, `password` | Nexus, registries |
| `webhook-shared-secret` | `value` (+ `previous` during overlap) | Connection inbound webhook (FR-043) |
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

```go
// +kubebuilder:object:root=true
// +kubebuilder:resource:shortName=mdl,categories=adc
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="Model ID",type=string,JSONPath=`.spec.modelId`
// +kubebuilder:printcolumn:name="Reasoning",type=string,JSONPath=`.spec.reasoning.effort`
// +kubebuilder:validation:XValidation:rule="self.metadata.name.size() <= 22",message="Model names are at most 22 characters so that <worker>-<model> fits 63 (FR-030)"
type Model struct {
    metav1.TypeMeta   `json:",inline"`
    metav1.ObjectMeta `json:"metadata,omitempty"`
    Spec   ModelSpec   `json:"spec"`
    Status ModelStatus `json:"status,omitempty"`
}

// Provider is extensible: new values are added (never renamed) in later API versions.
// +kubebuilder:validation:Enum=anthropic
type ModelProvider string

// Revised 2026-12-10 (00 §13.3): replaces ReasoningLevel none|low|medium|high.
// +kubebuilder:validation:Enum=low;medium;high
type ReasoningEffort string

// ModelReasoning: reasoning/thinking settings. Absent = the console does not enable
// reasoning (provider default). For provider anthropic, present = adaptive thinking enabled
// with output effort = Effort (mapping and its verification status: 06 §3.2, GAP-01).
type ModelReasoning struct {
    // Proposed enumeration (DM-Q-13); extensible additively (e.g. "max") if the provider
    // supports more levels.
    // +required
    Effort ReasoningEffort `json:"effort"`
}

type ModelSpec struct {
    CommonSpec `json:",inline"`
    // Default: {adminEdit: true, adminConnect: false, adminRelate: false} (FR-011)

    // +kubebuilder:default=anthropic
    Provider ModelProvider `json:"provider"`

    // Provider model identifier, e.g. claude-haiku-5-5 (FR-050).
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

    // Reasoning/thinking effort (FR-050, Q-19; 00 §13.3). Absent = off.
    // +optional
    Reasoning *ModelReasoning `json:"reasoning,omitempty"`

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
    // Fields the active runtime could not apply (e.g. reasoning on a harness/route that
    // cannot carry it), so the UI can show "not applied" next to them (ADR-008).
    UnappliedSettings []UnappliedSetting `json:"unappliedSettings,omitempty"`
    // Runtime Agents (<worker>-<model>) currently using this Model.
    UsedBy []string `json:"usedBy,omitempty"`
}

type UnappliedSetting struct {
    Field  string `json:"field"`  // JSON path in spec, e.g. "spec.reasoning.effort"
    Reason string `json:"reason"` // e.g. NotSupportedByRuntime, NotSupportedByHarness, ReasoningDisabledByPlatform
}
```

Kind-specific condition: `SettingsApplied` (True `AllApplied` / False
`ReasoningNotSupported`, `ReasoningDisabledByPlatform`, `ParameterNotSupportedByHarness`; a
False here makes the Model `Degraded`, not `Error`, because the Model is still usable).

Which fields map to kagent / agentgateway (detail in `06` §3.2): `provider`, `modelId`,
`maxTokens`, `parameters.*` map to kagent ModelConfig fields; `endpoint` and `credentialRef`
map to the per-Model agentgateway LLM route (the ModelConfig's base URL points at that route);
**`reasoning.effort`** has no kagent field and is injected into the request body by the LLM
route (`06` §3.2, GAP-01 — pending verification; until verified the platform may disable it
and the Model reports `SettingsApplied=False, ReasoningDisabledByPlatform`). This condition is
**informational** (platform state, not a fault of the Model): the level stays stored and takes
effect as soon as the platform enables `runtime.kagent.reasoning.enabled` (Helm, default `false`,
`06` §3.2); the API returns it in status and the Model detail page displays it (`02` UI-19); Worker
forms do not show it (`04` I-22).

Example — object ConfigMap as committed to git:

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: model.haiku-low
  namespace: adc-objects
  labels:
    console.adc.dev/managed: "true"
    console.adc.dev/kind: model
    console.adc.dev/name: haiku-low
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
    description: Claude Haiku, low reasoning — default for cheap triage
    permissions: {adminEdit: true, adminConnect: false, adminRelate: false}
    provider: anthropic
    modelId: claude-haiku-5-5
    endpoint: https://api.anthropic.com
    credentialRef: {name: anthropic-api-key}
    reasoning: {effort: low}
    maxTokens: 8192
    parameters: {promptCaching: true, cacheTTL: 5m}
```

Status ConfigMap `adc-status/model.haiku-low`, key `status.yaml` (not in git):

```yaml
observedSpecHash: "sha256:41ab…"
phase: Ready
conditions:
- {type: Ready, status: "True", reason: Ready}
- {type: SettingsApplied, status: "True", reason: AllApplied}
usedBy: [triage-haiku-low]
```

### 3.3 Connection

A Connection has an optional **egress** part (one or more origins, each with path/method
rules and per-rule Credential bindings) and an optional **inbound webhook** part (FR-090).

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

// +kubebuilder:validation:XValidation:rule="has(self.egress) || has(self.inbound)",message="Connection has no effect: define egress and/or inbound (UC-4 2b)"
type ConnectionSpec struct {
    CommonSpec `json:",inline"`
    // Default: {adminEdit: true, adminConnect: false, adminRelate: false} (FR-011)

    // Template provenance (FR-121). Absent for hand-built Connections.
    // +optional
    ConnectorRef *ConnectorRef `json:"connectorRef,omitempty"`

    // +optional
    Egress *EgressSpec `json:"egress,omitempty"`

    // +optional
    Inbound *InboundWebhookSpec `json:"inbound,omitempty"`
}

type ConnectorRef struct {
    // Catalog id, e.g. "ci-cd/github-actions".
    // +kubebuilder:validation:Pattern=`^[a-z0-9-]+/[a-z0-9-]+$`
    ID string `json:"id"`
    // e.g. "read-only", "ro-api".
    // +kubebuilder:validation:Pattern=`^[a-z0-9-]+$`
    Variant string `json:"variant"`
    // Template version at instantiation; template upgrades never rewrite instances (FR-121).
    // +kubebuilder:validation:Minimum=1
    Version int32 `json:"version"`
    // Parameters the admin supplied (e.g. owner, repository). Values are non-secret strings.
    // +optional
    // +kubebuilder:validation:MaxProperties=32
    Parameters map[string]string `json:"parameters,omitempty"`
}

type EgressSpec struct {
    // +kubebuilder:validation:MinItems=1
    // +kubebuilder:validation:MaxItems=8
    // +listType=map
    // +listMapKey=name
    Origins []EgressOrigin `json:"origins"`
}

// EgressOrigin is one external origin (scheme + host + optional port) with its rules.
// Several origins per Connection serve multi-backend connectors (Observability, Q-22).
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

// InboundWebhookSpec: the webhook part of a Connection (FR-095..FR-100, ADR-004).
// Verified and forwarded by the Inbound Auth Proxy (not by the console, 00 §13.6).
// Which Worker(s) are triggered is stored on the Worker (AS-4, inbound=true), because the
// Worker contains its Connection list and its adminRelate governs it (00 §13.5, FR-019).
type InboundWebhookSpec struct {
    // worker-name: one endpoint per Worker that selects this Connection for inbound;
    //   Webhook ID = Worker name.
    // helm-default: Webhook ID = Helm value webhooks.defaultId; at most one Worker may use
    //   this Connection for inbound (FR-096, DM-INV-16).
    // +kubebuilder:validation:Enum=worker-name;helm-default
    // +kubebuilder:default=worker-name
    WebhookIDMode string `json:"webhookIdMode"`

    // Shared secret (AS-8). Generated by the console on create (FR-043).
    // +required
    SharedSecretRef LocalObjectRef `json:"sharedSecretRef"`

    // How the request proves knowledge of the shared secret (FR-098, Q-12).
    // +required
    Signature WebhookSignature `json:"signature"`

    // Optional link to the configuration page on the external system (inputs §5).
    // +optional
    // +kubebuilder:validation:Pattern=`^https://\S+$`
    // +kubebuilder:validation:MaxLength=2048
    ExternalConfigURL string `json:"externalConfigUrl,omitempty"`

    // How the request becomes the invocation input (FR-099).
    // +optional
    Payload WebhookPayload `json:"payload,omitempty"`

    // Webhook deliveries are forwarded by the Inbound Auth Proxy as non-blocking A2A
    // SendMessage (returnImmediately) in the MVP (FR-084). Enum kept for evolution.
    // +kubebuilder:validation:Enum=async
    // +kubebuilder:default=async
    InvocationMode string `json:"invocationMode,omitempty"`
}

// +kubebuilder:validation:XValidation:rule="self.scheme != 'hmac-sha256' || has(self.prefix)",message="hmac-sha256 requires prefix (may be empty string)"
type WebhookSignature struct {
    // hmac-sha256: header carries prefix + hex(HMAC-SHA256(secret, raw body)), e.g. GitHub
    //   X-Hub-Signature-256: sha256=<hex>.
    // header-token: header carries prefix + secret verbatim.
    // Comparison is constant-time (NFR-005).
    // +kubebuilder:validation:Enum=hmac-sha256;header-token
    Scheme string `json:"scheme"`
    // +kubebuilder:validation:Pattern=`^[A-Za-z0-9-]{1,128}$`
    Header string `json:"header"`
    // e.g. "sha256=" for GitHub, "" for raw.
    // +optional
    // +kubebuilder:validation:MaxLength=32
    Prefix *string `json:"prefix,omitempty"`
    // Optional replay protection header carrying a delivery id; duplicates within the
    // Inbound Auth Proxy's cache window are answered 202 without re-forwarding (proposed).
    // +optional
    DeliveryIDHeader string `json:"deliveryIdHeader,omitempty"`
}

type WebhookPayload struct {
    // Request headers copied into the invocation input (e.g. X-GitHub-Event).
    // +optional
    // +kubebuilder:validation:MaxItems=16
    IncludeHeaders []string `json:"includeHeaders,omitempty"`
    // Text placed before the payload in the input message (plain text; no templating).
    // +optional
    // +kubebuilder:validation:MaxLength=4096
    Preamble string `json:"preamble,omitempty"`
    // Max accepted body (FR proposal: 1 MiB, Q-12).
    // +kubebuilder:default=1048576
    // +kubebuilder:validation:Minimum=1024
    // +kubebuilder:validation:Maximum=10485760
    MaxBodyBytes int32 `json:"maxBodyBytes,omitempty"`
}

type ConnectionStatus struct {
    CommonStatus `json:",inline"`
    // Agent-facing base URL per origin (06 §2.3), for display and prompt rendering.
    EgressEndpoints []EgressEndpointStatus `json:"egressEndpoints,omitempty"`
    // One per Worker using the Connection for inbound (FR-097).
    WebhookEndpoints []WebhookEndpointStatus `json:"webhookEndpoints,omitempty"`
    UsedBy []string `json:"usedBy,omitempty"` // Worker names
}

type EgressEndpointStatus struct {
    Origin  string `json:"origin"`  // origin name
    BaseURL string `json:"baseUrl"` // e.g. http://<gateway>/c/<connection>/<origin>
}

type WebhookEndpointStatus struct {
    Worker    string `json:"worker"`
    WebhookID string `json:"webhookId"`
    URL       string `json:"url"`  // <webhook external base URL>/webhooks/<connection>/<webhook-id> (served by the Inbound Auth Proxy)
    TargetRuntimeAgent string `json:"targetRuntimeAgent,omitempty"` // empty if Worker has no Models
}
```

Kind-specific conditions: `EgressRoutesAccepted` (True `Accepted` / False `RouteRejected`,
`BackendTLSInvalid`, `CredentialNotMaterialized`), `WebhookReady` (True `Ready` / False
`SharedSecretNotResolved`, `NoInboundWorkers` (informational)).

Example (Connection from Connector "Issues — read-only" / GitHub-API style; egress only) —
object ConfigMap as committed to git:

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
    connectorRef:
      id: issues/github-issues
      variant: read-only
      version: 1
      parameters: {owner: acme, repository: widgets}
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
usedBy: [triage]
```

Example (inbound-only webhook Connection) — envelope as above (`connection.github-webhook`,
change-id `0193a9f5-77aa-7b10-9e02-a3c4d5e6f701`); `spec.yaml`:

```yaml
description: GitHub issue/PR events from acme/widgets
permissions: {adminEdit: true, adminConnect: false, adminRelate: false}
connectorRef:
  id: git-provider/github
  variant: webhook
  version: 1
  parameters: {owner: acme, repository: widgets}
inbound:
  webhookIdMode: worker-name
  sharedSecretRef: {name: github-webhook-secret}
  signature:
    scheme: hmac-sha256
    header: X-Hub-Signature-256
    prefix: "sha256="
    deliveryIdHeader: X-GitHub-Delivery
  externalConfigUrl: https://github.com/acme/widgets/settings/hooks
  payload:
    includeHeaders: [X-GitHub-Event, X-GitHub-Delivery]
    preamble: "A GitHub webhook event was received. Triage it according to your instructions."
    maxBodyBytes: 1048576
  invocationMode: async
```

`status.yaml`:

```yaml
phase: Ready
conditions:
- {type: Ready, status: "True", reason: Ready}
- {type: WebhookReady, status: "True", reason: Ready}
webhookEndpoints:
- worker: triage
  webhookId: triage
  url: https://api.example.com/webhooks/github-webhook/triage
  targetRuntimeAgent: triage-haiku-low
usedBy: [triage]
```

### 3.4 GitRepository ("derived from Connection")

**Decision: GitRepository is its own console kind that *embeds* the Connection building blocks; it
does not generate a Connection object.** Concretely:

* The Go type reuses the Connection types: `TLSSpec`, `EgressRule`, `CredentialBinding`,
  `InboundWebhookSpec`, `ConnectorRef` (same definitions, same validation, same runtime
  translation code).
* Its egress origins and rules are **derived** deterministically from `url` + `accessMode`
  + `provider` by a pure function `DeriveGitEgress(spec) EgressSpec` (FR-110: "derived from
  the access mode and not edited by hand"). Admins may add `extraRules` (e.g. allow creating
  pull requests via the provider API) — these are ordinary `EgressRule`s.
* The controller and the Runtime Adapter treat a GitRepository as an *effective Connection*:
  `EffectiveConnection = {name, egress: DeriveGitEgress(spec) ∪ extraRules, inbound}` and
  translate it with the same code as a Connection. The effective rules are published in
  `status.effectiveEgress` so users see exactly what is allowed.
* Additional actions beyond a Connection: clone instructions (MVP, FR-112) and, later,
  mapping to runtime workspaces (FR-114).

*Why embedding rather than a generated Connection object:* a generated `Connection` would be
a second object in git with its own flags, could be attached to Workers independently of
the GitRepository (bypassing the GitRepository's adminConnect), would need ownership/GC
rules in git, and would double every audit entry. Embedding keeps one object, one set of
flags (FR-111) and one association (AS-5), while still sharing all egress semantics.

```go
// +kubebuilder:object:root=true
// +kubebuilder:resource:shortName=gitrepo,categories=adc
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="URL",type=string,JSONPath=`.spec.url`
// +kubebuilder:printcolumn:name="Access",type=string,JSONPath=`.spec.accessMode`
// +kubebuilder:validation:XValidation:rule="self.metadata.name.size() <= 63",message="name must be at most 63 characters"
type GitRepository struct {
    metav1.TypeMeta   `json:",inline"`
    metav1.ObjectMeta `json:"metadata,omitempty"`
    Spec   GitRepositorySpec   `json:"spec"`
    Status GitRepositoryStatus `json:"status,omitempty"`
}

// +kubebuilder:validation:XValidation:rule="self.accessMode == 'rw-branch' || !has(self.branchPrefixTemplate)",message="branchPrefixTemplate only applies to rw-branch"
type GitRepositorySpec struct {
    CommonSpec `json:",inline"`
    // Default: {adminEdit: true, adminConnect: false, adminRelate: false} (FR-011)

    // +optional
    ConnectorRef *ConnectorRef `json:"connectorRef,omitempty"`

    // Provider determines derived API origin and path layout. MVP: github (inputs §9).
    // generic = git smart-HTTP only (ro-git, rw-branch).
    // +kubebuilder:validation:Enum=github;generic
    // +kubebuilder:default=github
    Provider string `json:"provider"`

    // HTTPS clone URL, no credentials or query (DM-INV-18).
    // +kubebuilder:validation:Pattern=`^https://[a-z0-9.-]+(:[0-9]{1,5})?/[A-Za-z0-9._/-]+\.git$`
    // +kubebuilder:validation:MaxLength=512
    URL string `json:"url"`

    // +kubebuilder:default=main
    // +kubebuilder:validation:Pattern=`^[A-Za-z0-9._/-]{1,255}$`
    DefaultBranch string `json:"defaultBranch"`

    // ro-api: read-only provider API; ro-git: clone/fetch; rw-branch: clone/fetch + push
    // and branch-create (FR-110). Revised 2026-12-10 (00 §13.9): the branch prefix is a
    // convention placed in the generated agent instructions, NOT enforced by the console or
    // the egress path; on save of an rw-branch GitRepository the console reminds the admin to
    // set branch protection rules in the repository and/or scope the token (FR-113).
    // +kubebuilder:validation:Enum=ro-api;ro-git;rw-branch
    AccessMode string `json:"accessMode"`

    // rw-branch only. Branch-name convention written into the agent instructions (not
    // enforced, 00 §13.9). Placeholders {{worker}} and {{model}} are substituted per Runtime
    // Agent. Default "kagent/{{worker}}/{{model}}/" (inputs §9 `kagent/<worker-name>/...`;
    // the model segment separates Runtime Agents of one Worker, DM-Q-7).
    // +optional
    // +kubebuilder:validation:Pattern=`^kagent/\{\{worker\}\}/([A-Za-z0-9._-]+/|\{\{model\}\}/)*$`
    BranchPrefixTemplate string `json:"branchPrefixTemplate,omitempty"`

    // Credential used for all derived rules (AS-9). Type bearer-token or basic-auth.
    // Injection is derived from provider (github: git = Basic x-access-token, API = Bearer).
    // +required
    CredentialRef LocalObjectRef `json:"credentialRef"`

    // +optional
    TLS *TLSSpec `json:"tls,omitempty"`

    // Additional admin-defined rules on the derived origins (e.g. POST /repos/<o>/<r>/pulls).
    // +optional
    // +kubebuilder:validation:MaxItems=16
    ExtraRules []GitExtraRule `json:"extraRules,omitempty"`

    // Optional inbound webhook (e.g. push events), same type as Connection.inbound.
    // +optional
    Inbound *InboundWebhookSpec `json:"inbound,omitempty"`

    // MVP workaround (FR-112): system-prompt clone instructions. The instructions assume
    // `git` (and, for API use, `curl`) in the harness image (00 §13.4; 06 §5.2.1 lists the
    // verified tool availability and the fallbacks).
    // +optional
    CloneInstructions CloneInstructionsSpec `json:"cloneInstructions,omitempty"`
}

type GitExtraRule struct {
    // Which derived origin: "git" or "api" (06 §2.3).
    // +kubebuilder:validation:Enum=git;api
    Origin string `json:"origin"`
    Rule EgressRule `json:"rule"`
}

type CloneInstructionsSpec struct {
    // +kubebuilder:default=true
    Enabled *bool `json:"enabled,omitempty"`
    // Working directory inside the Runtime Agent; default "/tmp/repos/<name>". (proposed)
    // +optional
    // +kubebuilder:validation:Pattern=`^/[A-Za-z0-9._/-]{1,255}$`
    Directory string `json:"directory,omitempty"`
    // Override of the instruction template (console text/template, NOT runtime templating).
    // Empty = Helm value gitRepositories.cloneInstructionsTemplate (default in 06 §5.2).
    // Variables: .Name .CloneURL .DefaultBranch .Directory .AccessMode .BranchPrefix
    //            .GatewayHeaderName .GatewayHeaderPlaceholder
    // +optional
    // +kubebuilder:validation:MaxLength=8192
    Template string `json:"template,omitempty"`
}

type GitRepositoryStatus struct {
    CommonStatus `json:",inline"`
    // Derived + extra rules actually deployed (same shape as Connection.spec.egress).
    EffectiveEgress *EgressSpec `json:"effectiveEgress,omitempty"`
    // Agent-facing clone URL through the egress gateway.
    GatewayCloneURL string `json:"gatewayCloneUrl,omitempty"`
    EgressEndpoints []EgressEndpointStatus `json:"egressEndpoints,omitempty"`
    WebhookEndpoints []WebhookEndpointStatus `json:"webhookEndpoints,omitempty"`
    UsedBy []string `json:"usedBy,omitempty"`
}
```

Derived egress (provider `github`, URL `https://github.com/<owner>/<repo>.git`):

| accessMode | Origin `git` = `https://github.com` | Origin `api` = `https://api.github.com` |
|---|---|---|
| `ro-api` | — | Prefix `/repos/<owner>/<repo>` GET, HEAD (Bearer) |
| `ro-git` | Exact `/<owner>/<repo>.git/info/refs` GET; Exact `/<owner>/<repo>.git/git-upload-pack` POST (Basic `x-access-token`) | — |
| `rw-branch` | `ro-git` rules + Exact `/<owner>/<repo>.git/git-receive-pack` POST | Prefix `/repos/<owner>/<repo>` GET, HEAD (to discover default branch/PRs) |

The branch prefix of `rw-branch` is a **convention, not a restriction** (`00` §13.9): it is
written into the generated instructions; ref names travel inside the pack protocol body and are
not inspected. Enforcement is the admin's responsibility (branch protection / rulesets in the
repository, least-privilege token); the console shows a reminder when an admin saves an
`rw-branch` GitRepository (UI only; no condition). `06` GAP-08 is withdrawn.

Kind-specific conditions: as Connection, plus `CloneInstructionsRendered` (True `Rendered` /
False `TemplateError`).

Example:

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
    description: acme/widgets source; agents push to their own branches
    permissions: {adminEdit: true, adminConnect: false, adminRelate: false}
    connectorRef: {id: git-provider/github, variant: rw-branch, version: 1, parameters: {owner: acme, repository: widgets}}
    provider: github
    url: https://github.com/acme/widgets.git
    defaultBranch: main
    accessMode: rw-branch
    branchPrefixTemplate: "kagent/{{worker}}/{{model}}/"
    credentialRef: {name: github-widgets-rw-token}
    cloneInstructions: {enabled: true, directory: /tmp/repos/widgets-repo}
```

Status ConfigMap `adc-status/gitrepository.widgets-repo`, key `status.yaml` (not in git):

```yaml
phase: Ready
conditions:
- {type: Ready, status: "True", reason: Ready}
- {type: CloneInstructionsRendered, status: "True", reason: Rendered}
gatewayCloneUrl: http://adc-egress.adc-egress.svc.cluster.local:8080/c/widgets-repo/git/acme/widgets.git
effectiveEgress:
  origins:
  - name: git
    origin: https://github.com
    rules:
    - {name: info-refs, pathMatch: Exact, path: /acme/widgets.git/info/refs, methods: [GET],
       credentialBinding: {credentialRef: {name: github-widgets-rw-token}, in: header, name: Authorization, format: "Basic {{value}}", encoding: basic, basicUsername: x-access-token}}
    - {name: upload-pack, pathMatch: Exact, path: /acme/widgets.git/git-upload-pack, methods: [POST],
       credentialBinding: {credentialRef: {name: github-widgets-rw-token}, in: header, name: Authorization, format: "Basic {{value}}", encoding: basic, basicUsername: x-access-token}}
    - {name: receive-pack, pathMatch: Exact, path: /acme/widgets.git/git-receive-pack, methods: [POST],
       credentialBinding: {credentialRef: {name: github-widgets-rw-token}, in: header, name: Authorization, format: "Basic {{value}}", encoding: basic, basicUsername: x-access-token}}
  - name: api
    origin: https://api.github.com
    rules:
    - {name: repo-read, pathMatch: Prefix, path: /repos/acme/widgets, methods: [GET, HEAD],
       credentialBinding: {credentialRef: {name: github-widgets-rw-token}, in: header, name: Authorization, format: "Bearer {{value}}", encoding: none}}
usedBy: [triage]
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
    // Default: all flags unset (FR-011)

    // UTF-8 text, Markdown or plain (FR-060). 64 KiB limit is enforced in bytes by the
    // console API; the schema bound below is in characters (CEL size() counts code points)
    // and is a coarse backstop.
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
usedBy: [triage]
runtimeAgentCount: 2
sizeBytes: 241
```

### 3.6 Worker

```go
// +kubebuilder:object:root=true
// +kubebuilder:resource:shortName=wk,categories=adc
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="Mode",type=string,JSONPath=`.spec.invocationMode`
// +kubebuilder:printcolumn:name="Agents",type=integer,JSONPath=`.status.runtimeAgentCount`
// +kubebuilder:printcolumn:name="Phase",type=string,JSONPath=`.status.phase`
// +kubebuilder:validation:XValidation:rule="self.metadata.name.size() <= 40",message="Worker names are at most 40 characters so that <worker>-<model> fits 63 (FR-030)"
type Worker struct {
    metav1.TypeMeta   `json:",inline"`
    metav1.ObjectMeta `json:"metadata,omitempty"`
    Spec   WorkerSpec   `json:"spec"`
    Status WorkerStatus `json:"status,omitempty"`
}

// +kubebuilder:validation:XValidation:rule="!has(self.modelRefs) || self.modelRefs.all(m, self.modelRefs.exists_one(n, n.name == m.name))",message="modelRefs must be unique"
// +kubebuilder:validation:XValidation:rule="!has(self.connectionRefs) || self.connectionRefs.all(c, c.outbound || has(c.inbound))",message="each connectionRef must be used outbound and/or inbound"
// +kubebuilder:validation:XValidation:rule="!has(self.connectionRefs) || self.connectionRefs.all(c, !has(c.inbound) || !has(c.inbound.targetModel) || (has(self.modelRefs) && self.modelRefs.exists(m, m.name == c.inbound.targetModel)))",message="inbound.targetModel must be one of modelRefs"
type WorkerSpec struct {
    CommonSpec `json:",inline"`
    // Default: all flags unset (FR-011)

    // Ordered system-prompt chain (FR-062). Rendering: items joined by "\n\n" (FR-063),
    // followed by system-generated sections (egress endpoints, clone instructions).
    // +optional
    // +kubebuilder:validation:MaxItems=50
    SystemPrompt []PromptChainItem `json:"systemPrompt,omitempty"`

    // Zero or more Models; one Runtime Agent per Model (FR-071). Order matters only for the
    // default inbound target (first Model, Q-11).
    // +optional
    // +kubebuilder:validation:MaxItems=10
    // +listType=atomic
    ModelRefs []LocalObjectRef `json:"modelRefs,omitempty"`

    // +optional
    // +kubebuilder:validation:MaxItems=32
    // +listType=map
    // +listMapKey=name
    ConnectionRefs []WorkerConnectionRef `json:"connectionRefs,omitempty"`

    // +optional
    // +kubebuilder:validation:MaxItems=8
    // +listType=map
    // +listMapKey=name
    GitRepositoryRefs []LocalObjectRef `json:"gitRepositoryRefs,omitempty"`

    // Revised 2026-12-10 (00 §4, §13.6): runtime configuration only — the console does not
    // invoke agents. It documents which A2A method callers use (sync → SendMessage,
    // async → SendMessage with returnImmediately, sync-streaming → SendStreamingMessage;
    // 06 §6.3) and is shown next to the endpoint URLs.
    // Default: Helm value workers.defaults.invocationMode (written explicitly on create).
    // +kubebuilder:validation:Enum=sync;async;sync-streaming
    // +kubebuilder:default=sync
    InvocationMode string `json:"invocationMode"`

    // Optional per-Runtime-Agent concurrency limit (Q-10). Revised 2026-12-10: enforced on the
    // inbound path by an agentgateway concurrency limit on the Runtime Agent's route
    // (06 §6.2, VERIFY), not by the console.
    // +optional
    // +kubebuilder:validation:Minimum=1
    // +kubebuilder:validation:Maximum=100
    MaxConcurrentInvocations *int32 `json:"maxConcurrentInvocations,omitempty"`

    // Runtime defaults, expressed as runtime-neutral profile names (NFR-010). Not shown in
    // the MVP UI (FR-070). See below.
    // +optional
    Runtime WorkerRuntime `json:"runtime,omitempty"`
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

type WorkerConnectionRef struct {
    // +kubebuilder:validation:Pattern=`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`
    // +kubebuilder:validation:MaxLength=63
    Name string `json:"name"`
    // Use the Connection's egress part. Requires Connection.spec.egress.
    // +kubebuilder:default=true
    Outbound bool `json:"outbound"`
    // Use the Connection's inbound webhook to trigger this Worker. Requires
    // Connection.spec.inbound.
    // +optional
    Inbound *WorkerInboundUse `json:"inbound,omitempty"`
}

type WorkerInboundUse struct {
    // Runtime Agent that receives webhook invocations: <worker>-<targetModel>.
    // Empty = first entry of modelRefs (Q-11).
    // +optional
    TargetModel string `json:"targetModel,omitempty"`
}

type WorkerRuntime struct {
    // Named harness profile; the Runtime Adapter maps it to runtime objects via Helm values
    // (runtime.kagent.harnessProfiles: harness, family and default AgentTemplate). The console
    // API writes the Helm default (workers.defaults.harnessProfile, = the multi-provider
    // kagent harness, 00 §13.1) explicitly on create, so a later Helm change never silently
    // changes existing Workers (changing a harness recreates Runtime Agents, 06 GAP-05).
    // Revised 2026-12-10: setting any other profile (Claude / Codex harness, for specialized
    // Workers only) is an admin-only override (DM-INV-27).
    // +kubebuilder:validation:Pattern=`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`
    // +kubebuilder:validation:MaxLength=63
    HarnessProfile string `json:"harnessProfile,omitempty"`
    // TemplateProfile — Withdrawn (2026-12-10: the default AgentTemplate, which carries the
    // platform's MCP tools and Skills, is selected by the harness profile and is not
    // editable in the console, 00 §13.2; 06 §3.6.1). The field is not part of v1alpha1's
    // JSON Schema; manifests containing it are rejected as InvalidSpec.
}

type WorkerStatus struct {
    CommonStatus `json:",inline"`
    // Derived Runtime Agent names: <worker>-<model> for each modelRefs entry, in order.
    RuntimeAgentCount int32 `json:"runtimeAgentCount"`
    RuntimeAgents []RuntimeAgentStatus `json:"runtimeAgents,omitempty"`
    // SHA-256 of the rendered system prompt (FR-065 preview == deployed).
    RenderedPromptHash string `json:"renderedPromptHash,omitempty"`
    RenderedPromptBytes int32 `json:"renderedPromptBytes,omitempty"`
    // Webhook endpoints targeting this Worker (FR-097).
    WebhookEndpoints []WebhookEndpointStatus `json:"webhookEndpoints,omitempty"`
}

// Agent endpoint URLs (00 §13.7): <base-url>/<worker-name>-<model-name> for the internal
// and the external base URL from Helm values. Displayed by the console; the console never
// calls them.
type AgentEndpoints struct {
    Internal string `json:"internal,omitempty"` // e.g. http://adc-inbound.adc-system.svc:8080/agent/triage-haiku-low (Inbound Auth Proxy Service)
    External string `json:"external,omitempty"` // e.g. https://api.example.com/agent/triage-haiku-low
}

type RuntimeAgentStatus struct {
    Name  string `json:"name"`  // <worker>-<model>
    Model string `json:"model"`
    // +kubebuilder:validation:Enum=Pending;Ready;Error
    Phase string `json:"phase"` // FR-075
    Reason  string `json:"reason,omitempty"`
    Message string `json:"message,omitempty"`
    // Runtime revision currently serving vs desired (runtime-neutral strings).
    DesiredRevision string `json:"desiredRevision,omitempty"`
    ServingRevision string `json:"servingRevision,omitempty"`
    Warnings []string `json:"warnings,omitempty"`
    // Endpoint URLs of this Runtime Agent (empty until its route is accepted).
    Endpoints AgentEndpoints `json:"endpoints,omitempty"`
    LastTransitionTime metav1.Time `json:"lastTransitionTime"`
}
```

Kind-specific conditions: `RuntimeAgentsReady` (True `AllReady` / False
`SomeRuntimeAgentsNotReady` (→ Degraded), `NoRuntimeAgentsReady` (→ Error), `NoModels`
(→ phase `Synced`, never `Ready`; the UI shows the UC-8 explanation; there are no endpoint
URLs and no webhook endpoints, FR-073)), `InboundRoutesAccepted` (True `Accepted` / False
`RouteRejected`; agent endpoint routes, `06` §6), `PromptRendered` (True `Rendered` / False `PromptNotFound`,
`RenderedPromptTooLarge`), `EgressApplied` (True `Applied` / False `ConnectionNotReady`).

Example (the worked example used in `06` §9):

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: worker.triage
  namespace: adc-objects
  labels:
    console.adc.dev/managed: "true"
    console.adc.dev/kind: worker
    console.adc.dev/name: triage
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
    description: Triages new GitHub issues on acme/widgets and proposes fixes on a branch
    permissions: {adminEdit: false, adminConnect: false, adminRelate: false}
    systemPrompt:
    - promptRef: {name: base-rules}
    - promptRef: {name: github-triage}
    - text: "Label suggestions must use the existing labels of the repository only."
    modelRefs:
    - name: haiku-low
    - name: sonnet-medium
    connectionRefs:
    - name: github-api-ro
      outbound: true
    - name: github-webhook
      outbound: false
      inbound: {targetModel: haiku-low}
    gitRepositoryRefs:
    - name: widgets-repo
    invocationMode: sync-streaming
    runtime:
      harnessProfile: default
```

Status ConfigMap `adc-status/worker.triage`, key `status.yaml` (not in git):

```yaml
observedSpecHash: "sha256:77d0…"
observedChangeId: "0193aa2c-8e10-7f3b-91a2-b3c4d5e6f702"
phase: Ready
sync: {state: Synced, revision: 9b7d3a1, lastSyncedAt: "2026-12-09T12:20:41Z"}
conditions:
- {type: Ready, status: "True", reason: Ready}
- {type: RuntimeAgentsReady, status: "True", reason: AllReady}
runtimeAgentCount: 2
runtimeAgents:
- name: triage-haiku-low
  model: haiku-low
  phase: Ready
  desiredRevision: "7"
  servingRevision: "7"
  endpoints:
    internal: http://adc-inbound.adc-system.svc.cluster.local:8080/agent/triage-haiku-low
    external: https://api.example.com/agent/triage-haiku-low
  lastTransitionTime: "2026-12-09T12:21:30Z"
- name: triage-sonnet-medium
  model: sonnet-medium
  phase: Ready
  desiredRevision: "7"
  servingRevision: "7"
  endpoints:
    internal: http://adc-inbound.adc-system.svc.cluster.local:8080/agent/triage-sonnet-medium
    external: https://api.example.com/agent/triage-sonnet-medium
  lastTransitionTime: "2026-12-09T12:21:42Z"
renderedPromptHash: "sha256:5f1c…"
renderedPromptBytes: 4210
webhookEndpoints:
- {worker: triage, webhookId: triage, url: "https://api.example.com/webhooks/github-webhook/triage", targetRuntimeAgent: triage-haiku-low}
```

### 3.7 Connector (catalog template) — built-in data, not a console object

**Decision:** Connectors are **built-in catalog data** shipped in the console image
(`catalog/*.yaml`, `04` C12), with an **optional Helm values extension**
(`catalog.enabled: [ids]` filter and `catalog.extraTemplatesConfigMap` naming a ConfigMap with
site-specific templates; key names per the Helm schema in `04` §9.1) for site-specific templates.
They are **not** a console object (neither a console ConfigMap nor, later, a CRD).

Justification:

1. A Connector is product content, versioned with the console code that knows its injection
   methods and derived rules (NFR-060 "new Connectors do not require code changes beyond new
   injection methods"). Shipping it in the image keeps template and code in lock-step.
2. The storage rule (inputs §6) is satisfied: built-in data is code; site additions are Helm
   values entries.
3. A Connector has no runtime effect and no permission flags; a console object would add an editable
   object without a UI to edit it (UI-13 is a gallery, admin-only instantiation) and would
   raise the question of who may change templates (outside the two-role model).
4. FR-121 requires instances not to change on template upgrade; instances copy everything they
   need and record `connectorRef.{id, variant, version}` (provenance only).

```go
// Not a console object. Loaded from the image and Helm values; validated at startup (FR-144).
type ConnectorTemplate struct {
    ID          string             `json:"id"`          // "ci-cd/github-actions"
    DisplayName string             `json:"displayName"`
    Category    string             `json:"category"`    // git-provider, ci-cd, kubernetes, issues, observability, elasticsearch, sonarqube, nexus, container-registry, cloud-provider
    MVPTarget   string             `json:"mvpTarget,omitempty"` // "GitHub Actions"
    Version     int32              `json:"version"`
    Produces    string             `json:"produces"`    // Connection | GitRepository
    Variants    []ConnectorVariant `json:"variants"`
}

type ConnectorVariant struct {
    Name        string               `json:"name"`        // "read-only", "ro-api", "rw-branch", "webhook"
    Parameters  []ConnectorParameter `json:"parameters"`
    // Connection skeleton with ${param} placeholders in origin/path/headers only; rendered
    // by the console when the admin instantiates; result validated as a normal Connection.
    ConnectionTemplate *ConnectionSpec   `json:"connectionTemplate,omitempty"`
    GitTemplate        *GitRepositorySpec `json:"gitTemplate,omitempty"`
    CredentialSlots    []CredentialSlot  `json:"credentialSlots"`
    Notes              string            `json:"notes,omitempty"` // e.g. "read vs trigger not enforced"
}

type ConnectorParameter struct {
    Name     string `json:"name"`
    Required bool   `json:"required"`
    Pattern  string `json:"pattern,omitempty"`
    Default  string `json:"default,omitempty"`
}

type CredentialSlot struct {
    Name          string   `json:"name"`          // "token"
    AllowedTypes  []string `json:"allowedTypes"`  // ["bearer-token"]
    AppliesToRules []string `json:"appliesToRules"` // rule names that receive this binding
}
```

Example catalog entry (abridged):

```yaml
id: ci-cd/github-actions
displayName: "CI/CD — GitHub Actions"
category: ci-cd
mvpTarget: GitHub Actions
version: 1
produces: Connection
variants:
- name: read-only
  notes: "read-only vs trigger distinction is not enforced for now (inputs §9)"
  parameters:
  - {name: owner, required: true, pattern: "^[A-Za-z0-9-]{1,39}$"}
  - {name: repository, required: true, pattern: "^[A-Za-z0-9._-]{1,100}$"}
  credentialSlots:
  - {name: token, allowedTypes: [bearer-token], appliesToRules: [actions-read]}
  connectionTemplate:
    egress:
      origins:
      - name: api
        origin: https://api.github.com
        rules:
        - {name: actions-read, pathMatch: Prefix, path: "/repos/${owner}/${repository}/actions", methods: [GET]}
```

---

## 4. Rendering of the system prompt (data-model view)

The rendered system prompt of a Worker (identical for all its Runtime Agents except the
per-agent branch-prefix line) is:

```
item[0] "\n\n" item[1] "\n\n" … item[n-1]
"\n\n" <generated: Available connections>        (if any outbound Connection/GitRepository)
"\n\n" <generated: GitRepository clone instructions, one per GitRepository>   (MVP, FR-112)
```

Generated sections are read-only, annotated "system-generated" in the preview (FR-065), and
are produced by the console's Prompt Renderer (`04` C13) from Connection/GitRepository status.
For `rw-branch` repositories the clone section states the branch-name **convention**
`kagent/<worker>/<model>/…` (`00` §13.9; not enforced). How the runtime assembles them is in
`06` §5. Platform content of the default AgentTemplate (MCP tools, Skills; `00` §13.2) is not
part of the console-rendered prompt and is not shown in the preview except as a note naming
the default template.

---

## 5. Derived (never stored) data

These values are computed from stored objects and appear only in status ConfigMaps, API
responses or runtime objects. Storing them would create a second source of truth.

| Derived item | Computed from | Shown in |
|---|---|---|
| Runtime Agent set and names `<worker>-<model>` | `Worker.spec.modelRefs` | `Worker.status.runtimeAgents`, `Model.status.usedBy` |
| Rendered system prompt (+ hash, size) | Worker chain, Prompt texts, Connection/GitRepository status | Preview API, `Worker.status.renderedPromptHash` |
| Effective egress of a GitRepository | `url`, `accessMode`, `provider`, `extraRules` | `GitRepository.status.effectiveEgress` |
| Agent-facing egress base URLs | Connection/GitRepository names, origin names, Helm egress base URL | `status.egressEndpoints`, generated prompt section |
| Webhook endpoints | Connection `inbound` + Workers selecting it for inbound + Helm external URL / default Webhook ID | `Connection.status.webhookEndpoints`, `Worker.status.webhookEndpoints` |
| Agent endpoint URLs `<base-url>/<worker>-<model>` (internal and external) | Runtime Agent names + Helm internal/external agent base URLs (`00` §13.7) | `Worker.status.runtimeAgents[].endpoints`, Worker page |
| "Used by" counts | reverse references | `status.usedBy`, `status.referenceCount` |
| Display lifecycle state (Committed…Error) | git snapshot + ArgoCD + `status` | API only (§2.4) |

---

## 6. Field-level permission semantics

*Revised (2026-12-10, `00` §13.5):* relations are "contains" relations owned by the container;
the **container's** `adminRelate` governs changes to its contained lists. The contained
object's `adminRelate` plays no role; its `adminConnect` still governs adding it.

| Field / change (on the container) | Rule IDs |
|---|---|
| any `spec` field of a resource | DM-INV-08 (container's adminEdit) |
| `spec.permissions` | DM-INV-10 |
| adding an entry to `Worker.spec.systemPrompt` with `promptRef`, `modelRefs`, `connectionRefs`, `gitRepositoryRefs`; setting/changing `credentialRef`/`credentialBinding.credentialRef`/`sharedSecretRef` to a new Credential | DM-INV-11 (**contained** object's adminConnect) **and** DM-INV-12 (**container's** adminRelate: if set, no user change to the list at all) |
| removing/replacing such an entry, reordering it, or changing its attributes (`outbound`, `inbound`, binding `in/name/format/encoding`) | DM-INV-12 (**container's** adminRelate) |
| inline `text` items | part of the Worker's spec (AS-2). *Revised 2026-12-10 (FR-017/FR-018, DM-Q-14 closed):* editing the text of an existing item in place → DM-INV-08 (Worker's adminEdit); adding, removing or moving an inline item (chain composition) → DM-INV-12 (Worker's adminRelate), like any chain entry |
| `spec.runtime.harnessProfile` ≠ Helm default | DM-INV-27 (admin only) |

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
| DM-INV-02 | Name length: Worker ≤ 40, Model ≤ 22, all other kinds ≤ 63. Hence `<worker>-<model>` ≤ 40+1+22 = 63 (a DNS label); the ConfigMap name `<kind>.<name>` ≤ 14+1+63 stays far below 253. | FR-030, Q-1 | SCH (CEL on the name), API, CTRL (`Valid=False, NameTooLong`) |
| DM-INV-03 | Names and kinds are immutable; rename = copy + delete. | FR-032 | inherent (ConfigMap name immutable); VAP (kind annotation); API |
| DM-INV-04 | Names unique per kind (inherent: ConfigMap name includes the kind). Additionally Connection and GitRepository names are unique **across both kinds**, because both produce gateway objects and URL paths named after them (`06` §1.2). | FR-030 | inherent; API, CTRL |
| DM-INV-05 | **Runtime Agent name uniqueness:** for all Workers W and Models M in W.modelRefs, the strings `W-M` are pairwise distinct across the installation (e.g. Worker `a-b`+Model `c` vs Worker `a`+Model `b-c`). Checked on Worker save (a new Model has no Worker associations, so Model creation cannot collide; `08` I-4). | FR-072 | API, WH, CTRL (`Valid=False, RuntimeAgentNameCollision`; adapter refuses to generate the colliding agent) |
| DM-INV-06 | **Reference existence:** every `promptRef`, `modelRefs[]`, `connectionRefs[]`, `gitRepositoryRefs[]`, `credentialRef`, `credentialBinding.credentialRef`, `sharedSecretRef`, `tls.caBundleRef` names an existing object of the right kind not being deleted. | FR-035 | API (reject 422), CTRL (`ReferencesResolved=False, ReferenceNotFound`) |
| DM-INV-07 | **Kind-only creation:** Model, Connection, GitRepository, Credential can only be created by admin. | FR-012 | API (`403 adminOnlyKind`), L2 git protection |
| DM-INV-08 | **adminEdit:** if set on a resource, only admin may update or delete it (incl. Credential value write/rotate). | FR-014, FR-042 | API (`403 adminEdit`) |
| DM-INV-09 | **Credential value visibility:** value readable only by admin if adminEdit is set; otherwise by any user via audited reveal; never in list/get. | FR-016, Q-5 | API |
| DM-INV-10 | **Flags admin-only:** a user request whose resulting `spec.permissions` (after kind defaulting) differs from the stored one is rejected. On create by a user, flags must equal kind defaults. | FR-010, FR-011 | API (`403 flagsAdminOnly`), L2 |
| DM-INV-11 | **adminConnect on add:** adding a contained object (AS-1, AS-3, AS-4, AS-5, AS-6, AS-7, AS-8, AS-9) whose **contained object** has adminConnect set requires admin. Existing relations are unaffected when the flag is set later. Re-saving an object that already contains the relation is not an "add". | FR-015, Q-3, UC-7 7a, `00` §13.5 | API (`403 adminConnect`) |
| DM-INV-12 | **adminRelate on the container** *(revised 2026-12-10, `00` §13.5)*: if the **containing** object has adminRelate set, only admin may add, remove, replace, reorder or change attributes of entries in its contained lists (AS-1, AS-3…AS-9). The contained object's adminRelate is irrelevant (the earlier "either endpoint" rule is withdrawn). Inline chain items count as chain entries for add/remove/move; editing their text in place is governed by adminEdit only (AS-2, §6). | FR-017, FR-018, FR-020, Q-2, `00` §13.5 | API (`403 adminRelate`) |
| DM-INV-13 | **Composite user check:** a user change to a container's relations requires the container's adminEdit unset AND the container's adminRelate unset AND DM-INV-11 for each added contained object. | FR-019 | API |
| DM-INV-14 | **Credential type compatibility:** Model → `api-key` or `bearer-token`; webhook `sharedSecretRef` → `webhook-shared-secret`; GitRepository → `bearer-token` or `basic-auth`; binding with `encoding: basic` → `basic-auth`, or token type with `basicUsername` set; binding `encoding: none` → not `basic-auth`; `tls.caBundleRef` → `generic`. | FR-040, FR-043 | API, CTRL (`Valid=False, CredentialTypeMismatch`) |
| DM-INV-15 | **Use matches capability:** a Worker connectionRef with `outbound: true` requires the Connection to have `egress`; `inbound` requires `inbound`. | FR-070 | API, CTRL |
| DM-INV-16 | **Webhook ID uniqueness:** per Connection, the set of Webhook IDs is unique; with `webhookIdMode: helm-default` at most one Worker may select the Connection for inbound. | FR-096, Q-11 | API, CTRL (`Valid=False`) |
| DM-INV-17 | **Rule sanity within an origin:** rule names unique; no two rules with identical (pathMatch, path, method) but different credential binding. | UC-4 2a | SCH (listMapKey), API |
| DM-INV-18 | **Worker-level egress ambiguity:** a Worker may not select two Connections/GitRepositories whose rules overlap on the same origin with different Credentials (overlap = one rule's path is covered by the other's and methods intersect). | FR-093 | API, CTRL (`Valid=False, AmbiguousEgressRules`). See Issues I-8. |
| DM-INV-19 | **URL hygiene:** origins are `https://host[:port]` (no path, query, userinfo, wildcard); GitRepository URL HTTPS, ends in `.git`, no credentials/query, and for `provider: github` host is `github.com`. | FR-090, UC-5 2a | SCH (pattern), API |
| DM-INV-20 | **Size limits:** Prompt text ≤ 64 KiB (bytes); rendered system prompt ≤ 256 KiB; chain ≤ 50 items. | FR-060, FR-067, Q-9 | API, SCH (coarse), CTRL (`RenderedPromptTooLarge`) |
| DM-INV-21 | **Runtime capability limits** (declared by the active Runtime Adapter, so the console stays neutral): kagent adapter declares max distinct Prompts per Worker chain = 18 − D (runtime limit 20 data sources minus one per-Worker generated source, minus one reserve, minus D data sources of the Worker's default AgentTemplate, `06` §3.6.1). Over the limit → save rejected with the adapter's message. | NFR-011; `06` §5 | API (via adapter capabilities), CTRL |
| DM-INV-22 | **Deletion protection:** a Prompt, Model, Connection, GitRepository or Credential contained by any object cannot be deleted; the API lists the containers. Enforced also in-cluster by a finalizer `console.adc.dev/in-use` on the object ConfigMap that the controller removes only when `referenceCount == 0`, so an out-of-band git deletion leaves the ConfigMap `Terminating` (visible error) instead of breaking dependants (ArgoCD interaction: `06` V-21). | FR-031, Q-8 | API (`409`), CTRL (finalizer) |
| DM-INV-23 | **Worker deletion:** allowed subject to DM-INV-08; if the Worker's adminRelate is set and it contains at least one object, user deletion is denied (deleting removes its contained lists). Deleting a Worker deletes all its Runtime Agents, agent endpoint routes, webhook endpoints and its status ConfigMap. | FR-021, FR-076, UC-13, `00` §13.5 | API, CTRL (finalizer `console.adc.dev/runtime-cleanup`) |
| DM-INV-24 | **Managed Credential deletion** also deletes the secret/ESO entry (after the object is gone from the cluster). An `existing` entry is never deleted by the console; deleting the Credential only removes the reference and its materialisations. | FR-045, Q-8, `00` §13.8 | API + CredentialStore |
| DM-INV-25 | **No secret values in git:** no console kind has a value field; additionally the API refuses a commit whose content matches any value known to the CredentialStore. | FR-041, FR-132 | API |
| DM-INV-26 | **Optimistic concurrency:** updates carry the version the client loaded (git blob SHA of the manifest = ETag); mismatch → `409`. | FR-034, Q-16 | API |
| DM-INV-27 | **Harness profile exists** in Helm values `runtime.<adapter>.harnessProfiles`; changing it requires confirmation ("Runtime Agents will be recreated"). *Revised 2026-12-10 (`00` §13.1):* only an **admin** may set or change a profile other than the Helm default (`workers.defaults.harnessProfile`, the kagent harness); a user may save a Worker whose existing profile was set by an admin, but not change it. | FR-070, ADR-008 | API (`403 harnessOverrideAdminOnly`), CTRL (`Valid=False, UnknownHarnessProfile`) |
| DM-INV-28 | **Inbound target:** `inbound.targetModel`, if set, is in `modelRefs`; a Worker with zero Models has no webhook endpoints (`404`) and no agent endpoint URLs. | FR-073, FR-099 | SCH (CEL), API |
| DM-INV-29 | **Webhook shared secrets are generated:** `webhook-shared-secret` Credentials have `source.type: managed` with generation `random`. | FR-043 | SCH (CEL), API |
| DM-INV-30 | **Storage envelope** (§2.0): ConfigMap name `<kind>.<name>`; annotations `console.adc.dev/kind` and `console.adc.dev/schema-version` present and supported; label `console.adc.dev/managed: "true"` and matching kind/name labels; exactly one data key `spec.yaml`. Every ConfigMap in `adc-objects` must be a valid console object. | ADR-001, `00` §13.11 | VAP, API, CTRL (`Valid=False, EnvelopeInvalid` / `UnsupportedSchemaVersion`) |
| DM-INV-31 | **No status in git or on the object ConfigMap:** `status.yaml` exists only in `adc-status`; the API refuses to commit a `status` key or a `status.yaml` data key. | ADR-001 | API, VAP (single data key) |
| DM-INV-32 | **Existing Credential entries** (`source.type: existing`): `remoteRef.key` is entered by an admin; the console writes only the properties named in `remoteRef.properties`; a `remoteRef.version` pin makes the value read-only. | `00` §13.8 | API, CredentialStore |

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
    │   ├── github-ro-token.yaml
    │   ├── github-webhook-secret.yaml
    │   └── github-widgets-rw-token.yaml
    ├── models/
    │   ├── haiku-low.yaml
    │   └── sonnet-medium.yaml
    ├── prompts/
    │   ├── base-rules.yaml
    │   └── github-triage.yaml
    ├── connections/
    │   ├── github-api-ro.yaml
    │   └── github-webhook.yaml
    ├── gitrepositories/
    │   └── widgets-repo.yaml
    └── workers/
        └── triage.yaml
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
* **Only console objects** (ADR-001). Runtime objects (kagent, agentgateway, ESO) and status
  ConfigMaps are generated in-cluster and are never committed (see Issues I-2).
* Directory order carries no semantics. ArgoCD sync-wave annotations
  (`argocd.argoproj.io/sync-wave`) are set per kind to reduce transient `ReferenceNotFound`:
  Credential `-3`, Model/Prompt `-2`, Connection/GitRepository `-1`, Worker `0` (proposed).
* ArgoCD Application (rendered by the Helm chart, not stored here): source = repo + path,
  destination namespace `adc-objects`, `syncPolicy.automated: {prune: true, selfHeal: true}`.
  The status namespace `adc-status` is not a destination of any ArgoCD Application.

### 8.2 Bootstrap

On first start against an empty path, the console commits `console/README.md` and the empty
kind directories (with `.gitkeep`), commit message `init console repository by <subject>`
(UC-1 step 3).

### 8.3 Commit message format

One commit per user mutation (FR-131), covering all files of that mutation (e.g. none
additional for Worker fan-out, because Runtime Agents are derived; Credential creation +
webhook Connection creation in UC-4 is one commit with two files).

```
<verb> <kind>/<name>[, <kind>/<name>…] by <idp-subject>

<optional human summary, e.g. "flags: adminConnect false→true"; "models: +sonnet-medium">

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
update worker/triage by oidc|d4e5f6

models: +sonnet-medium

Console-Actor: oidc|d4e5f6
Console-Role: user
Console-Change-Id: 0193aa2c-8e10-7f3b-91a2-b3c4d5e6f702
Console-Action: update
Console-Trace-Id: 4bf92f3577b34da6a3ce929d0e0e4736
```

---

## 9. Validation flow summary (who checks what)

1. **Console API** (save): envelope (§2.0) and JSON Schema of (kind, schema-version) incl. CEL
   rules, DM-INV-01…32 that are marked API, permission rules, then one commit.
2. **Git server**: branch protection (L2).
3. **ArgoCD → API server**: ValidatingAdmissionPolicy on ConfigMaps in `adc-objects` (writer
   identity, envelope, kind immutability); optional validating webhook (full JSON Schema +
   DM-INV-05).
4. **Console controller**: envelope + schema + cross-object re-check (out-of-band edits),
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
  made on 2026-12-10 — `Credential.source`, `Model.reasoning`, withdrawn
  `Worker.runtime.templateProfile` — are applied to v1alpha1 directly because nothing has been
  released; Issues I-15.)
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
existing kagent Agents, because a recreated Agent loses Sessions (`06` GAP-05/V-11). This
adoption behaviour is unverified (`06` GAP-31).

### 10.4 Runtime-side versioning

* **Runtime output versioning:** generated runtime objects carry
  `console.adc.dev/adapter-version`; when the adapter's mapping changes, the controller
  regenerates all runtime objects (no git change needed, because runtime objects are not in
  git). Adapter mapping changes that would recreate Runtime Agents (e.g. harness) are gated
  behind an admin action.
* **Runtime API version changes** (e.g. kagent moving beyond `v1alpha3`) affect only the
  adapter (NFR-012); the console kinds do not change.
* **Connector templates** are versioned by `version` integer; instances never auto-upgrade
  (FR-121); the UI offers "re-apply template vN" which produces a normal update commit.

---

## 11. Assumptions and open questions

| ID | Topic | Proposal / question |
|---|---|---|
| DM-Q-1 | Git-side protection | Branch protection + optional CI check of `Console-Role` trailers for flag changes. Is the GitOps git server able to enforce "only the console identity may push"? |
| DM-Q-2 | Namespaces | Console objects in `adc-objects`; status in `adc-status`; runtime objects in `adc-runtime` and `adc-egress` (`06` §1). Single target cluster. |
| DM-Q-3 | Credential types | Spec's proposed set (kebab-case) adopted; no separate `git-token` type (binding encoding covers it). Confirm. |
| DM-Q-4 | Rule matching | Prefix (segment-wise) and Exact only; no glob/regex in v1alpha1 (Issues I-4; FR-090 updated). |
| DM-Q-5 | Max counts | Worker ≤ 10 Models, ≤ 32 Connections, ≤ 8 GitRepositories, ≤ 50 chain items; Connection ≤ 8 origins × 32 rules. |
| DM-Q-6 | Rotation overlap | `overlapSeconds` with `previous` property for webhook secrets (Q-13). |
| DM-Q-7 | Branch prefix default | `kagent/{{worker}}/{{model}}/` as an instruction **convention**, not enforced (`00` §13.9; Q-14 closed by the product owner). The `<model>` segment is a proposal beyond `kagent/<worker-name>/...`; confirm. |
| DM-Q-8 | Clone directory | `/tmp/repos/<gitrepository-name>` default. Depends on the runtime's writable filesystem. |
| DM-Q-9 | Profiles | `harnessProfile` names and their Helm mapping (harness, family, default AgentTemplate); pinned on create; non-default = admin-only (DM-INV-27). `templateProfile` withdrawn (2026-12-10). |
| DM-Q-10 | Audit annotations | Written by the console; git trailers authoritative; mismatch is informational. |
| DM-Q-11 | ConfigMap envelope keys | Name `<kind>.<name>`; annotations `console.adc.dev/kind`, `console.adc.dev/schema-version`; labels `console.adc.dev/managed`, `console.adc.dev/kind`, `console.adc.dev/name`; data key `spec.yaml` (§2.0). Confirm key names (group placeholder `console.adc.dev`). |
| DM-Q-12 | adminRelate on non-containers | On Prompt and Credential (which contain nothing) adminRelate has no effect after `00` §13.5. Proposal: keep the field for schema uniformity, show the checkbox disabled. Alternative: drop it from those kinds' schema. |
| DM-Q-13 | Reasoning effort values | `reasoning.effort: low\|medium\|high`, absent = off (proposed, `00` §13.3). Should `max` (if offered by the provider) or an explicit `off` be exposed? |
| DM-Q-14 | Inline text under a Worker's adminRelate | **Closed 2026-12-10** (aligned with `02` FR-017/FR-018): inline text is part of the Worker's spec; its content is governed by the Worker's adminEdit, the chain composition (adding, removing, moving inline or `promptRef` items) by the Worker's adminRelate. The earlier proposal (inline items freely added/removed while the `promptRef` sequence is unchanged) is withdrawn. |
| DM-Q-15 | Status location | Status ConfigMap per object in `adc-status` (§2.4, ADR-001) vs controller-written annotations on the object ConfigMap. Proposal adopted; confirm. |
| DM-Q-16 | Credential reveal copy | ESO ExternalSecret materialises a readable copy in the console namespace for reveal (`00` §13.8); revisit (short refresh/delete-after-read vs permanent copy), `06` GAP-29. |

---

## 12. Issues found (contradictions among input documents)

Resolved by precedence 00-inputs > 02-spec > 03-ADRs (and research files as verified runtime
facts) unless the higher document explicitly delegates the decision.

| ID | Contradiction | Resolution in this document | Status |
|---|---|---|---|
| I-1 | *(Superseded 2026-12-10: ADR-006 rewritten — the console does not invoke agents; identity forwarding moved to the Inbound Auth Proxy, `06` §6.)* **ADR-006 vs research/kagent.md §6:** ADR-006 says the console calls kagent "with the acting user identity (`X-User-Id`) using kagent `trusted-proxy` mode". Research: in `trusted-proxy` mode `X-User-Id` is **ignored**; identity comes from an (unverified-signature) JWT forwarded by a proxy, `userIdClaim` default `sub`. | `06` §7.4: the console acts as trusted proxy by forwarding a JWT whose `sub` is the IdP subject (or `webhook:<connection>`). ADR-006 needs correcting. The exact header used by trusted-proxy mode is not in the research → verification item. | RESOLVED — ADR-006 revised to the console-minted JWT; header verification tracked as `06` GAP-18 / V-9 (spike SP-05). |
| I-2 | **02-spec FR-074 ("all in one GitOps commit"), UC-13 ("removes the Worker's manifests and its Runtime Agents' manifests in one commit"), FR-136/Q-15 (proposed: Runtime-Adapter output committed with console objects) vs ADR-001 ("git contains only console kinds, never kagent or agentgateway kinds") and ADR-002 (in-cluster adapter).** | FR-136 explicitly delegates layout to the architecture documents and its "both committed" is only a proposal (Q-15), so ADR-001 applies: git holds only console kinds; runtime objects are derived in-cluster. FR-074's one-commit property holds trivially (a Worker change is one file). UC-13's wording "Runtime Agents' manifests" should be updated. This also fits inputs §6: generated runtime objects are reproducible derived state, not stored data. | RESOLVED — `02` FR-074, FR-136, UC-13, Q-15 reworded to "git holds console kinds only". |
| I-3 | *(Revised 2026-12-10: inference is now routed through a per-Model agentgateway LLM route to apply reasoning effort, ADR-003/ADR-008, `06` §3.2.)* **ADR-003 ("agents reach external origins only through agentgateway") vs FR-053 (inference credential injected "by the runtime/gateway") and the research** (kagent ModelConfig injects the inference key itself; Claude harness accepts only `baseUrl`). | Inference traffic is runtime-managed (kagent injects the key; the agent never sees it), satisfying FR-053; "only through agentgateway" applies to Connection/GitRepository egress. Routing inference via an agentgateway AI backend is a later option (`06` §3.2). | RESOLVED — ADR-003 revised (inference runtime-managed; Connection egress only via agentgateway). |
| I-4 | **02-spec FR-090 path pattern "prefix or glob (proposed)"** vs what the egress path can express (Gateway API path matches are Exact/PathPrefix/RegularExpression; prefix stripping per Connection only works for Exact/PathPrefix). | v1alpha1 supports `Prefix` (segment-wise) and `Exact` only. Glob is deferred (additive enum value later). | RESOLVED — FR-090 now says "prefix or exact match (proposed; glob/regex deferred, DM-Q-4)". |
| I-5 | **Credential type names:** 02-spec FR-040 proposes `api-key`, `bearer-token`, `basic-auth`, `webhook-shared-secret`, `generic`; the task brief for this document listed camelCase names and a `gitToken` type. | Spec (higher precedence) adopted verbatim; git tokens are `bearer-token` with binding `encoding: basic`. | RESOLVED — no change needed (spec names adopted). |
| I-6 | **00-inputs §2** says a Worker "encapsulates the kagent Agent object and defaults for kagent AgentTemplates and Harnesses" vs **NFR-010** (no runtime-specific fields in the console model). | Not a true conflict: the Worker carries runtime-neutral **profile names** (`spec.runtime.harnessProfile/templateProfile`) that the adapter maps to kagent objects via Helm values. | RESOLVED — no conflict; no change. |
| I-7 | **Branch naming:** inputs §9 `kagent/<agent-name>/...`; FR-113 `kagent/<worker-name>/`; Q-14 adds `<model-name>/`. "Agent" in the notes maps to Worker or Runtime Agent (glossary). | Default `kagent/{{worker}}/{{model}}/` satisfies all three readings. *Revised 2026-12-10 (`00` §13.9):* a convention in the agent instructions only; no enforcement; admin reminder on save. | RESOLVED — `06` GAP-08 withdrawn. |
| I-8 | **FR-093** rejects Workers selecting overlapping Connections with different Credentials "as ambiguous". With the per-Connection gateway path scheme chosen in `06` §2.3 the agent addresses each Connection explicitly, so no runtime ambiguity exists. | DM-INV-18 implemented as specified (spec precedence); recommend relaxing FR-093 to a warning. | OPEN — product decision (keep rejection vs relax to warning), listed as Q-27; DM-INV-18 stays as specified. |
| I-9 | **UC-2 step 5** says the console commits "e.g. an ExternalSecret manifest" to git; **ADR-005/ADR-001**: git holds the Credential object (reference; a ConfigMap since 2026-12-10), ExternalSecrets are generated by the adapter. | UC-2's "e.g." and FR-132 "or equivalent" allow it: the committed reference is the Credential manifest. No ExternalSecret in git. | RESOLVED — UC-2 step 5, FR-041, FR-132 now say "the Credential manifest". |
| I-10 | **Webhook ID** "either the Worker/agent name" (inputs §5) — could mean Worker or Runtime Agent name. | Worker name (FR-096); the Runtime Agent is selected by `inbound.targetModel`. | RESOLVED — no change needed. |

Further issues raised against this document and handled in the consistency pass:

| ID | Issue | Status |
|---|---|---|
| I-11 | Helm keys `connectors.disabled/extra` and `egress.allowInsecureTLS` differed from the `04` §9.1 schema (`07` I-10). | RESOLVED — §3.3/§3.7 use `catalog.enabled`, `catalog.extraTemplatesConfigMap`, `runtime.egressGateway.allowInsecureTLS`; Connector IDs/version of this document adopted by `04`. |
| I-12 | DM-INV-05 claimed a check "on Model create" although a new Model cannot collide (`08` I-4, `07` I-28). | RESOLVED — DM-INV-05 and FR-072 reworded. |
| I-13 | Lifecycle table lacked `Deleting`/`Unknown` used by `04` (`07` I-29) and a sync timeout (`08` I-6). | RESOLVED — §2.4 table extended (proposed, Q-16). |
| I-14 | Commit trailer `Console-Action: flags` vs verb `set-flags`. | RESOLVED — trailer value is `set-flags`. |

Issues from the 2026-12-10 product-owner decisions (`00` §13):

| ID | Issue | Status |
|---|---|---|
| I-15 | **ADR-001 storage changed from CRDs to ConfigMaps** (`00` §13.11). Every "CRD", "status subresource", "CRD defaulting/CEL at apply" statement in this document and in `04`/`06`/`07`/`08` assumed CRDs. | RESOLVED here: envelope §2.0, status §2.4, VAP §2.5, enforcement column SCH/VAP, §8, §10. Go types kept as the logical schema. `04`/`07`/`08` still describe CRDs — to be updated by the later pass. Draft field changes (`Credential.source`, `Model.reasoning`, `templateProfile` withdrawn) applied to v1alpha1 directly (pre-release). |
| I-16 | **Associations as "contains" relations** (`00` §13.5) replace the "adminRelate on either endpoint" rule (FR-017/FR-018, Q-2). | RESOLVED here: §1.2, §1.3, §6, DM-INV-11/12/13/23. `02` FR-017/018 are being updated concurrently; if `02` keeps "either endpoint", `00` §13.5 prevails. |
| I-17 | **`Worker.invocationMode` and `maxConcurrentInvocations`** were console invocation settings; the console no longer invokes (`00` §13.6). | RESOLVED: invocationMode kept as runtime configuration/documentation for callers; maxConcurrentInvocations mapped to an agentgateway concurrency limit on the inbound route (`06` §6.2, VERIFY V-22). |
| I-18 | **Webhook endpoints** were served by the console's Webhook Receiver; now by the Inbound Auth Proxy (ADR-004). Example URLs changed from the console host to the API host. | RESOLVED in §3.3/§3.6 examples; base URL key owned by `04`. |
| I-19 | **Credential `source`** changed from `mode: console-managed\|external` + `remoteKey` to `type: managed\|existing` + `remoteRef` (`00` §13.8); "external = reference only, force refresh only" (UC-14 1a, Q-6) is superseded: the console now also writes existing entries. | RESOLVED here (§3.1, DM-INV-24/29/32); mechanics flagged to revisit (DM-Q-16, `06` GAP-29). `02` UC-14/Q-6 to be aligned by the concurrent pass. |

| I-20 | Residual inconsistencies after the 2026-12-10 pass: component still called "SecretWriter" (`04` I-16); inline chain text governed differently from `02` FR-017/FR-018 (`08` I-22, DM-Q-14); `ReasoningDisabledByPlatform` shown although `02` UI-19 said "no not-applied indicator" (`04` I-22, `08` I-19); adminRelate on non-containers (`08` I-21). | RESOLVED — renamed **Credential Store** / `CredentialStore` (§3.1, DM-INV-24/25/32); inline text content → Worker adminEdit, chain composition → Worker adminRelate (AS-2, §6, DM-INV-12; DM-Q-14 closed); the condition is informational and displayed on the Model detail page (§3.2, `02` UI-19 revised); adminRelate has no effect on Prompt/Credential per `00` §13.5 (§1.3; DM-Q-12 remains for the UI/schema detail). |
