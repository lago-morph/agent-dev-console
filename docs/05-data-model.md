# 05 — Console Data Model

Status: draft for review. Authoritative inputs: `00-inputs.md`. Terminology: `01-glossary.md`
(used exactly). Functional requirements: `02-spec.md` (FR/UC/Q IDs referenced below).
Architecture: `03-architecture-decisions.md` (ADR-001…ADR-012, ADR-014, ADR-015 followed). Runtime mapping of
every kind defined here: `06-runtime-mapping.md`. Components that read and write these kinds:
`04-detailed-design.md`.

This document defines the console's **own** object model (NFR-010; kagent is the only runtime,
`00` §32, and the console model stays its own and hides kagent's objects, `00` §34 item 1): seven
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
`openai` (*revised 2026-12-12 r9, `00` §21.7, §21.8:* `anthropic` only for the MVP, `bedrock` and
`openai` post-MVP), a required API endpoint `baseUrl` and credential, and **model-specific fields** defined
per provider in the Helm values (`models.providers.<provider>.fields[]`, §3.2.1); `effort`,
`maxTokens`, `parameters` and the §18.1 effort list are withdrawn; a Helm upgrade fails if it
would remove a model id, a field or a field value still used by a Model (A-42); (4) webhook
bodies that are A2A messages are wrapped like any other body (A-41); (5) out-of-band manifests
without flags get the configured kind defaults (A-43 accepted, DM-Q-23); (6) **git-only console,
edit conflicts, namespaces** (`00` §19.5): A-28 is rejected — the console reads and writes only
the GitOps repo (console objects and the runtime manifests generated for them) and keeps no
status: status ConfigMaps (`adc-status`), the `<Kind>Status` types, conditions, the lifecycle
states, the change-id annotation, controller re-checks and sync waves read "Withdrawn
(2026-12-11 r7: A-28)"; edit conflicts are detected by git alone (A-31, DM-INV-26); the rest of
the A-31 proposal (layout, commit format, Credential types, Prefix/Exact, envelope keys) is
accepted, max counts and the reveal copy are withdrawn; there is one runtime namespace chosen in
the Helm values, and everything else — console-object ConfigMaps included — is in one namespace,
called **the console namespace** here.

*Revised 2026-12-11 r7, third answer set (`00` §19.6; supersedes the above where they conflict):*
(1) **stable identifier** (Q-47): every object has an immutable, hidden `id` assigned by the
console on create; ConfigMap names, git file paths and every relation field use the id; the name
is a mutable attribute (still unique per kind) and renaming is allowed (§2.0, §2.1, §2.3,
DM-INV-03, DM-INV-43); examples write the id of the object named `x` as `<id:x>`; (2) an object
in use cannot be deleted (Q-46, DM-INV-44; *extended 2026-12-12 round 8, `00` §20.3:* nor one
that holds a relation, by anyone; DM-INV-23 rewritten); (3) a newline after each chain item (Q-48, §4);
(4) webhook signatures follow Standard Webhooks v1 or GitHub's `X-Hub-Signature-256` format
(`00` §19.7 Q-58), both checked with the Endpoint's one credential — the per-Endpoint signature
settings are withdrawn (Q-50, §3.8); (5) all Endpoint payload limits are removed (`maxBodyBytes`, DM-INV-40);
(6) one credential per Endpoint stays, but a Credential may be used by several Endpoints
(Q-54, DM-INV-35 withdrawn); (7) Helm-defined Model fields include the provider-independent
ModelConfig fields, provider-required fields must have a default, and the pre-upgrade hook also
checks Endpoint base URLs (Q-51, Q-52, Q-53, §3.2.1); (8) the console namespace is the Helm
release namespace; a Credential's value is in a Kubernetes Secret in the cluster and the
PushSecret manifest in git refers to it (D-Q-48); Generate runs in the browser only (D-Q-43);
DM-Q-25 is out of scope (container trusted CA roots). Design default (r7, not a product-owner decision) (marked where applied):
values are injected exactly as stored — `encoding: basic`, `basicUsername` and the `basic-auth`
type are withdrawn (DM-Q-24); a Credential is always console-created (`02` Q-57); "option" in
A-42 includes an allowed enum value (`08` I-38); generated manifests are regenerated on change
and on console start-up (`02` Q-56, §10.4).

*Revised 2026-12-12 round 8 (`00` §20.16, §20.18, §20.19; Prompt, Endpoint preamble, Model
fields):* Prompt `format` is withdrawn — a Prompt is `{ text }` (§3.5, `00` §20.21); the webhook
`preamble` is documented as text placed before the webhook payload in the message the agent
receives, which the form shows as helper text (§3.8, `02` FR-226); the shipped Anthropic
`maxTokens` field definition has no default (§3.2.1).

*Revised 2026-12-12 round 8 (`00` §20.4, §20.5, §20.21; Connection egress):* HTTPS only; named
origins with optional rules (none = default allow, any = default deny); a rule is a segment-wise
path prefix plus methods with a hidden `id` (rule `name`, `pathMatch`/`Exact` and the per-rule
`credentialBinding` withdrawn); one credential per Connection in `spec.credential` (§3.3, AS-7,
DM-INV-17, DM-Q-4) (*superseded 2026-12-16, `00` §31:* one optional credential per origin,
`spec.egress.origins[].credential`; see below).

*Revised 2026-12-12 r8 (`00` §20.6–§20.12, §20.21; GitRepository):* a GitRepository is a
single-remote Connection `{ url, auth? }`: one HTTPS remote URL (`.git` optional), egress
derived from it (GET + POST under its path; no read-only by path — the token's scopes decide
push), no `egress` and no `cloneInstructions` (clone root from Helm
`gitRepositories.cloneRoot` + console name), `auth.scheme` `basic` (+ `username`) / `bearer` /
`header` (+ `headerName`, `format`) (§3.4, §4, §5, AS-9, DM-INV-19, DM-INV-45, DM-Q-8).

*Revised 2026-12-12 r8 (`00` §20.1, §20.2, §20.17, §20.21; Admin relate):* object
`spec.permissions` holds only `adminEdit` and `adminConnect` (`adminRelate` and its Helm default
withdrawn); `adminRelate?: true` is stored on each relation — every Worker `systemPrompt[]` item
and `modelRefs[]` / `connectionRefs[]` / `gitRepositoryRefs[]` / `endpointRefs[]` entry
(`WorkerRef`), Model and Endpoint `credentialAdminRelate`, Connection `credential.adminRelate`
(*changed 2026-12-16, `00` §31:* `egress.origins[].credential.adminRelate`, per origin),
GitRepository `auth.adminRelate`. A locked relation cannot be changed or removed by a user; a
locked chain item can be moved; a credential lock covers only the credential and how it is sent
(§1.2, §1.3, §2.2, §2.2.1, §3, §6, DM-INV-10, DM-INV-12, DM-INV-13, DM-Q-12, DM-Q-14).

*Revised 2026-12-12 r9 (`00` §21.2, §21.7–§21.9):* ESO is the console's only interface to the
secret provider; one PushSecret and one store entry (property `value`) per Credential, with
`deletionPolicy: Delete`, so ESO deletes the entry (§3.1, DM-INV-24; `02` FR-240); the provider
enum keeps `anthropic` | `bedrock` | `openai`, but the MVP configures `anthropic` only and
DM-INV-41 rejects the others (`00` §21.7, §21.8); AWS SigV4 signing is not a binding option
(comment in §3.3 only, `00` §21.9). §21.1, §21.3–§21.6 (MVP deployment) change nothing here.

*Changed 2026-12-16 (`00` §31, supersedes §20.5 and the Connection line of §20.21; decisions in
`owner-review/2026-12-14-orch/adc-2l2.1.md`):* a Connection's credential is **per origin**:
each origin may hold its own optional credential `spec.egress.origins[].credential` (the same
`CredentialBinding`: `credentialRef` | `secretRef`, `in`, `name`, `format`, `adminRelate`),
injected only on requests to that origin; absent = nothing is injected on that origin. There is
no Connection-level credential and no default; the same Credential may be picked on several
origins. Admin relate sits on each origin's credential. The schema version stays `v1alpha1`;
stored Connections are migrated by one commit to the GitOps repo that copies the former
`spec.credential` into every origin (§3.3, AS-7, DM-INV-12, DM-INV-17). The Connection-level
`spec.credential` ("one credential per Connection, sent on every request to every origin",
round 8) is superseded; during the expand/contract transition (bead epic `adc-2l2`) it is still
read, a Connection may not use both, and after the cleanup a stored `spec.credential` is an
unknown field (InvalidSpec).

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
| `Worker` | ConfigMap manifest in GitOps repo | `worker.<id>` | user, admin | all unset |
| `Prompt` | ConfigMap manifest in GitOps repo | `prompt.<id>` | user, admin | all unset |
| `Model` | ConfigMap manifest in GitOps repo | `model.<id>` | admin only (FR-012) | adminEdit |
| `Connection` | ConfigMap manifest in GitOps repo | `connection.<id>` | admin only | adminEdit |
| `GitRepository` | ConfigMap manifest in GitOps repo | `gitrepository.<id>` | admin only | adminEdit |
| `Endpoint` (new 2026-12-10 r2, `00` §14.1) | ConfigMap manifest in GitOps repo | `endpoint.<id>` | admin only (FR-012; like every adminEdit-default kind, `00` §18.6) | adminEdit (FR-011) |
| `Credential` | ConfigMap manifest in GitOps repo (reference only); value in secret/ESO | `credential.<id>` | admin only | adminEdit |
| Connector | **Withdrawn (2026-12-10 r2: no Connector catalog or templates; the Connection is the only object, `00` §14.2).** | — | — | — |
| Runtime Agent | **Not stored.** Derived from (Worker, Model); id `<worker-name>-<model-name>`; computed by the console API (§5) | — | — | — |
| Endpoint URL | **Not stored.** Derived from (Endpoint, Runtime Agent of a subscribed Worker, enabled side, Helm base URL) (§5) | — | — | — |
| (status of any kind) | **Withdrawn (2026-12-11 r7: A-28).** | — | — | — |

All console-object ConfigMaps live in **the console namespace** (*revised 2026-12-11 r7,
`00` §19.5:* no separate objects or status namespace), which ArgoCD syncs from the GitOps repo
(`04-detailed-design.md` X3). Names are unique per kind (FR-030); the `<kind>.` prefix and the
id make ConfigMap names unique across kinds in the one namespace. *(Revised 2026-12-11 r7, `00`
§19.6:* the console namespace is the namespace the Helm chart is installed into; ConfigMap names
use the object's id, not its name, Q-47.)

*Revised 2026-12-10 r2–r5:* Connection is **outbound only** and Endpoint is **inbound only**
(`00` §14.1); a GitRepository is a **thin shell over a Connection** (`00` §14.3; *superseded
2026-12-12 r8, `00` §20.6:* a single-remote Connection with derived egress, §3.4); Model names
are free-form, admin-chosen (`00` §16.1, examples `alpha`, `beta`); there is no Worker
invocation-mode field and no per-Worker harness (`00` §14.5, §16.3).

### 1.2 ER diagram

Every relation between console objects is a **"contains" relation** (`00` §13.5): the
containing object (left side) owns the list or reference in its own spec, and *(rewritten
2026-12-12 r8, `00` §20.1, §20.21)* **each reference** carries its own optional `adminRelate`
flag that governs changing or removing that reference (there is no object-level `adminRelate`).
The contained object's flags do not govern the relation, except that its `adminConnect` governs
*adding* it (§1.3, §6).

```mermaid
erDiagram
    WORKER ||--o{ PROMPT_CHAIN_ITEM : "contains spec.systemPrompt[] (ordered; each item and ref has adminRelate, r8 00 20.1)"
    PROMPT_CHAIN_ITEM }o--o| PROMPT : "promptRef (or inline text)"
    WORKER ||--o{ WORKER_MODEL_REF : "contains spec.modelRefs[] (unordered list)"
    WORKER_MODEL_REF }o--|| MODEL : "id"
    WORKER ||--o{ WORKER_CONNECTION_REF : "contains spec.connectionRefs[] (outbound)"
    WORKER_CONNECTION_REF }o--|| CONNECTION : "id"
    WORKER ||--o{ WORKER_GITREPOSITORY_REF : "contains spec.gitRepositoryRefs[]"
    WORKER_GITREPOSITORY_REF }o--|| GITREPOSITORY : "id"
    WORKER ||--o{ WORKER_ENDPOINT_REF : "contains spec.endpointRefs[] (subscriptions)"
    WORKER_ENDPOINT_REF }o--|| ENDPOINT : "id"
    WORKER ||--o{ RUNTIME_AGENT : "derived: one per Model (not stored)"
    RUNTIME_AGENT }o--|| MODEL : "id <worker>-<model>"
    RUNTIME_AGENT ||--o{ ENDPOINT_URL : "derived: per subscribed Endpoint x enabled side"
    ENDPOINT_URL }o--|| ENDPOINT : "<base-url>/<endpoint>/<runtime-agent-id>"
    MODEL }o--o| CREDENTIAL : "contains spec.credentialRef (inference key; or spec.secretRef, no relation)"
    CONNECTION ||--o{ EGRESS_ORIGIN : "spec.egress.origins[]"
    GITREPOSITORY }o--o| CREDENTIAL : "contains spec.auth.credentialRef (one, with scheme; or secretRef; r8 00 20.12)"
    EGRESS_ORIGIN ||--o{ EGRESS_RULE : "rules[]"
    EGRESS_ORIGIN }o--o| CREDENTIAL : "contains origins[].credential.credentialRef (0..1 per origin; or secretRef; 00 31, was one per Connection r8 00 20.5)"
    ENDPOINT }o--o| CREDENTIAL : "contains spec.credentialRef (webhook secret / bearer token; or secretRef; none for open)"

    WORKER {
        string id PK "stable, hidden (Q-47)"
        string name "DNS label, unique per kind, renamable"
        bool adminEdit
        bool adminConnect
    }
    PROMPT {
        string id PK "stable, hidden (Q-47)"
        string name "DNS label"
        string text "<=64 KiB (00 18.8)"
    }
    MODEL {
        string id PK "stable, hidden (Q-47)"
        string name "DNS label, free-form (00 16.1)"
        enum provider "anthropic|bedrock|openai (00 19.4); MVP anthropic only (00 21.7, 21.8)"
        string modelId "from Helm models.providers.<provider>.models"
        string baseUrl "API endpoint, required (A-30)"
        map fields "model-specific fields, only non-empty ones (Helm models.providers.<provider>.fields)"
    }
    CONNECTION {
        string id PK "stable, hidden (Q-47)"
        string name "DNS label"
    }
    GITREPOSITORY {
        string id PK "stable, hidden (Q-47)"
        string name "DNS label"
        string url "the one remote URL, https host+path, .git optional; egress derived (r8 00 20.6-20.8)"
        enum authScheme "basic|bearer|header (spec.auth.scheme, r8 00 20.12)"
    }
    ENDPOINT {
        string id PK "stable, hidden (Q-47)"
        string name "DNS label, one URL path segment"
        enum type "open|webhook|bearer-token"
        bool internal "side flag"
        bool external "side flag (neither = disabled)"
    }
    CREDENTIAL {
        string id PK "stable, hidden (Q-47)"
        string name "DNS label"
        enum type "api-key|bearer-token|webhook-shared-secret|generic"
        string storeKey "where the console keeps the value; never the value"
    }
```

*Credential slots (new 2026-12-11 r7, `00` §19.2):* every credential slot (Model, the
credential of a Connection origin (*changed 2026-12-16, `00` §31:* one per origin; *round 8,
`00` §20.5:* was one per Connection; before that "egress rule binding") or GitRepository,
Endpoint) holds **exactly one** of `credentialRef` (a
console Credential — a contained relation, rows AS-6, AS-7, AS-9, AS-12 below) or `secretRef
{name, key}` (an unmanaged Kubernetes Secret — a plain spec field, no relation, §2.3).

### 1.3 Contains relations (association types)

Associations are **"contains" relations** (`00` §13.5): they are always **stored on, and owned
by, the containing object** (FR-019). The table is the authoritative list; permission checks
(§6, DM-INV-11/12) are defined per row. "Governed by" names the flag that controls *changing
or removing* an existing entry; *adding* an entry additionally requires the contained
object's `adminConnect` to permit it. *Rewritten 2026-12-12 r8 (`00` §20.1, §20.17, §20.21):*
"entry `adminRelate`" is the flag stored on that entry (§2.2, §3.x schemas); every change also
requires the container's `adminEdit` to permit it (DM-INV-08, DM-INV-13).

| ID | Relation (container contains → contained) | Stored in | Attributes of the relation | Cardinality | Change/remove governed by |
|---|---|---|---|---|---|
| AS-1 | Worker contains Prompt (chain entry) | `Worker.spec.systemPrompt[].promptRef` | position in chain | 0..n entries, same Prompt may repeat (duplicate-Prompt warning FR-064: withdrawn r7) | entry `adminRelate` (`systemPrompt[].adminRelate`; r8 `00` §20.1); a locked entry may still be moved (§20.17) |
| AS-2 | Worker contains inline text (chain entry) | `Worker.spec.systemPrompt[].text` | position | 0..n; not a relation to another object (inline text is part of the Worker's spec, owned by the Worker) | *(rewritten 2026-12-12 r8, `00` §20.1, §20.17)* entry `adminRelate` (`systemPrompt[].adminRelate`): if set, a user can neither edit the text nor remove the item, but may move it; if unset, Worker `adminEdit` (§6) |
| AS-3 | Worker contains Model | `Worker.spec.modelRefs[]` | — (*revised 2026-12-10 r3/r4:* order carries no meaning; the former "first = default inbound target" attribute is withdrawn, no fan-out and no inbound target, `00` §15.1) | 0..n, unique | entry `adminRelate` (`modelRefs[].adminRelate`; r8 `00` §20.1) |
| AS-4 | Worker contains Connection | `Worker.spec.connectionRefs[]` | — (*revised 2026-12-10 r2:* the `outbound`/`inbound` use flags and the inbound target Model are withdrawn; a Connection is outbound only, `00` §14.1) | 0..n, unique | entry `adminRelate` (`connectionRefs[].adminRelate`; r8 `00` §20.1) |
| AS-5 | Worker contains GitRepository | `Worker.spec.gitRepositoryRefs[]` | — | 0..n, unique | entry `adminRelate` (`gitRepositoryRefs[].adminRelate`; r8 `00` §20.1); optional `filterTo` path per entry, locked with the entry (*added 2026-12-16, bead adc-eye.1*: webhook pull-request filter, `06` §6.5) |
| AS-6 | Model contains Credential | `Model.spec.credentialRef` | — | 0..1 (*revised 2026-12-11 r7:* exactly one of `credentialRef` / `secretRef` is required, A-30, `00` §19.2) | `Model.spec.credentialAdminRelate` (r8 `00` §20.1, §20.21; locks `credentialRef` / `secretRef` only, DM-INV-12) |
| AS-7 | Connection contains Credential (*changed 2026-12-16, `00` §31:* one optional credential per origin, sent only on requests to that origin; *round 8, `00` §20.5, §20.21:* was the Connection's one credential, sent on every request to every origin) | `Connection.spec.egress.origins[].credential.credentialRef` (or `origins[].credential.secretRef`, no relation) (*superseded 2026-12-16:* `Connection.spec.credential`, one per Connection, r8; *superseded r8:* `Connection.spec.egress.origins[].rules[].credentialBinding`, 0..1 per rule) | origin (by its `name`); injection (header/query, name, format; *encoding withdrawn r7, DM-Q-24*) | 0..1 per origin (`00` §31; was 0..1 per Connection, r8); the same Credential may be contained by several origins (the graph lists the Connection once as its referrer) | `origins[].credential.adminRelate` per origin (`00` §31, §20.1; locks that origin's credential and `in` / `name` / `format`, not the origin's URL or rules; a user cannot remove an origin whose credential is locked, but may rename it, DM-INV-12) |
| AS-8 | Connection contains Credential (webhook shared secret) | **Withdrawn (2026-12-10 r2: inbound configuration moved to Endpoint, `00` §14.1; see AS-12).** | — | — | — |
| AS-9 | GitRepository contains Credential (*rewritten 2026-12-12 r8, `00` §20.6, §20.12, §20.21:* the GitRepository's one credential) | `GitRepository.spec.auth.credentialRef` (or `auth.secretRef`, no relation) (*superseded:* `GitRepository.spec.egress.origins[].rules[].credentialBinding`, r2 "exactly as AS-7"; the GitRepository has no `egress`) | `auth.scheme` (`basic` + `username` / `bearer` / `header` + `headerName`, `format`), §3.4 | 0..1 per GitRepository | `GitRepository.spec.auth.adminRelate` (r8 `00` §20.1, §20.21; locks `auth` only, not `url`, DM-INV-12) |
| AS-10 | Connection/GitRepository → Connector | **Withdrawn (2026-12-10 r2: no Connector catalog, `00` §14.2).** | — | — | — |
| AS-11 | Worker contains Endpoint (subscription) (new 2026-12-10 r2) | `Worker.spec.endpointRefs[]` | — | 0..n, unique (FR-177) | entry `adminRelate` (`endpointRefs[].adminRelate`; r8 `00` §20.1); adding governed by the Endpoint's `adminConnect` |
| AS-12 | Endpoint contains Credential (new 2026-12-10 r2) | `Endpoint.spec.credentialRef` | — | 0..1; for `webhook` / `bearer-token` exactly one of `credentialRef` / `secretRef`, for `open` neither (FR-173; revised 2026-12-11 r7, `00` §19.2); a Credential may be contained by several Endpoints (`00` §19.6 Q-54) | `Endpoint.spec.credentialAdminRelate` (FR-184; r8 `00` §20.1, §20.21; locks `credentialRef` / `secretRef` only, DM-INV-12) |

Consequence *(rewritten 2026-12-12 r8, `00` §20.1, §20.21; supersedes the `00` §13.5 / §14.6
rule "the flag is owned by containers", DM-Q-12)*: `adminRelate` exists only on the relations
above, stored on the reference itself; no object's `permissions` carries it. Prompt and
Credential hold no relations and have no `adminRelate`.

---

## 2. Common conventions

### 2.0 Storage envelope (ConfigMap, MVP `configmap` backend)

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: <kind-lowercase>.<object-id>          # e.g. worker.<id:review> (00 §19.6 Q-47)
  namespace: <console namespace>             # 00 §19.5; = Helm release namespace (00 §19.6)
  labels:
    console.adc.dev/managed: "true"           # selector
    console.adc.dev/kind: <kind-lowercase>    # worker|prompt|model|connection|gitrepository|endpoint|credential
    console.adc.dev/id: <object-id>           # stable identifier, immutable, never shown (Q-47)
    console.adc.dev/name: <object-name>       # the console name (DNS label); an attribute, may change
  annotations:
    console.adc.dev/kind: <Kind>              # Worker|Prompt|Model|Connection|GitRepository|Endpoint|Credential (00 §13.11)
    console.adc.dev/schema-version: v1alpha1  # version of the kind's JSON Schema
data:
  spec.yaml: |                                # the only data key: the kind's spec as typed YAML
    description: ...
    permissions: {...}
    ...
```

| Envelope item | Rule | Enforced by |
|---|---|---|
| ConfigMap name | `<kind-lowercase>.<object-id>`; the part after the first `.` equals label `console.adc.dev/id` (*revised 2026-12-11 r7, Q-47*) | console API |
| Label `console.adc.dev/id` | *(New 2026-12-11 r7, `00` §19.6 Q-47.)* Lowercase UUID (v4) generated by the console on create; immutable; never shown in the UI or API; used by every relation (§2.3) | console API |
| Label `console.adc.dev/name` | The object's name (FR-030); unique per kind; may change (rename) | console API |
| Annotation `console.adc.dev/kind` | One of the seven kinds; immutable; agrees with label `console.adc.dev/kind` and the name prefix | same |
| Annotation `console.adc.dev/schema-version` | A version the running console supports for that kind (§10) | same |
| Label `console.adc.dev/managed: "true"` | Required on every console-object ConfigMap | same |
| `data` | Exactly one key, `spec.yaml`; no `binaryData` | same |
| `spec.yaml` content | Valid against the JSON Schema for (kind, schema-version) generated from the Go type `<Kind>Spec` in §3 | console API |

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
| object id | label `console.adc.dev/id` (and ConfigMap name suffix, git file name §8.1) | console, on create | *(New 2026-12-11 r7, `00` §19.6 Q-47; `02` FR-036.)* Stable identifier; never changes and is not shown; relations use it (DM-INV-43). |
| object name | label `console.adc.dev/name` | creator; editor (rename) | DNS label (FR-030; DM-INV-01, DM-INV-02, DM-INV-04). An attribute: renaming is allowed (`00` §19.6 Q-47; DM-INV-43). |
| `metadata.namespace` | metadata | console | Always the console namespace (`00` §19.5). |
| `metadata.labels` | metadata | user/admin | Free labels (FR-033, proposed). Keys under `console.adc.dev/` are reserved for the console. |
| `console.adc.dev/created-by`, `created-at`, `last-modified-by`, `last-modified-at` | — | — | **Withdrawn (2026-12-11 r7: not requested)** — A-29; who changed what is in the commit messages (`00` §6, §8.3). Condition `AuditAnnotationsMismatch` withdrawn with them. |
| `console.adc.dev/change-id` | — | — | **Withdrawn (2026-12-11 r7: A-28)** — it only correlated cluster objects with commits for status. |
| `spec.description` | `spec.yaml` | editor | Optional (FR-033). |
| `spec.permissions` | `spec.yaml` | **admin only** | The two object permission flags (§2.2; *revised 2026-12-12 r8, `00` §20.1:* `adminRelate` moved to each relation). |
| status | — | — | **Withdrawn (2026-12-11 r7: A-28)** (§2.4). |

### 2.2 Permission flags: stored in `spec.permissions`

```go
// Permissions holds the two per-resource permission flags (FR-010).
// Only an admin may change them (FR-010, DM-INV-10). Kind-specific defaults come from
// the Helm values (defaults.<kind>.permissions, §2.2.1; 00 §18.6) and are applied by the
// console API on create. Revised 2026-12-10 r6: no per-kind default is hard-coded in the
// schema (the former +kubebuilder:default markers on the permissions field are withdrawn).
// Rewritten 2026-12-12 r8 (00 §20.1, §20.21): AdminRelate is withdrawn here; it is a flag
// on each relation (RelationLock below).
type Permissions struct {
    // +optional
    AdminEdit *bool `json:"adminEdit,omitempty"`
    // +optional
    AdminConnect *bool `json:"adminConnect,omitempty"`
}

// RelationLock is embedded in every stored relation that carries Admin relate
// (00 §20.1, §20.21; FR-017): Worker systemPrompt[] items and modelRefs[],
// connectionRefs[], gitRepositoryRefs[], endpointRefs[] entries; Connection
// spec.credential (changed 2026-12-16, 00 §31: spec.egress.origins[].credential, per origin);
// GitRepository spec.auth. Model and Endpoint store the same flag as
// spec.credentialAdminRelate beside credentialRef / secretRef. A manifest whose
// spec.permissions still carries adminRelate is rejected as InvalidSpec (withdrawn field,
// 07 IT-CODEC-12). Absent = unset; only an
// admin may set or clear it (DM-INV-10, DM-INV-12); there is no Helm default (§2.2.1).
type RelationLock struct {
    // +optional
    AdminRelate *bool `json:"adminRelate,omitempty"`
}
```

*Rewritten 2026-12-12 r8 (`00` §20.1, §20.21):* `spec.permissions` holds only `adminEdit` and
`adminConnect`. `adminRelate` is stored on each relation (`RelationLock`) and written only when
`true` (the prototype's `adminRelate?: true`); it is not defaulted from the Helm values.

*Revised 2026-12-10 r6 (`00` §18.6):* per-kind defaults are **installation configuration**
(§2.2.1), not schema markers. The console API fills them in on create and **always writes all
object flags explicitly** (two since r8), so a later change of the Helm defaults never changes the meaning of
an object created through the console. A manifest that lacks a flag (only possible through an
out-of-band git edit) is read with the currently configured default for its kind (accepted
2026-12-11 r7, A-43, DM-Q-23).

**Decision: inside `spec.yaml`, not annotations.** Justification:

1. **Schema, defaults and validation.** A typed `spec.permissions` gets JSON Schema typing (a
   string annotation `"ture"` would silently mean "unset"), and the configured per-kind
   defaults (§2.2.1) implement FR-011 even for manifests written out-of-band (applied by the
   console on read).
2. **They are part of the desired state.** Flags are configuration that an admin "saves";
   they must appear in the git diff of the commit that changed them (UC-11 step 3) and be
   restored by ArgoCD self-heal. Annotations are conventionally metadata about an object,
   not its configuration.
3. **No runtime effect.** Flags have no runtime effect; a change of only the flags changes no
   generated runtime manifest, so the usual argument for annotations (avoid reconcile churn)
   does not apply.

**Who may change them, and where it is enforced** (defence in depth, FR-005):

| Layer | What it enforces | Limitation |
|---|---|---|
| L1 Console API (PolicyEngine, `04` C3) | The only control. Any request by a user whose `spec.permissions` differs from the stored value (after defaulting), or that sets or clears `adminRelate` on any relation (*r8*, `00` §20.1; DM-INV-10, DM-INV-12), is rejected with `403 flagsAdminOnly` (FR-010, FR-023). | — |
| L2 GitOps repo protection | **Withdrawn (2026-12-11 r7: not requested)** — A-33: what is done to the GitOps repo outside the console is not the console's concern. | — |
| L3 Admission (ValidatingAdmissionPolicy) | **Withdrawn (2026-12-11 r7: not requested)** — §2.5. | — |
| L4 Schema (JSON Schema) | None for flags (the schema cannot see the requester). | — |

### 2.2.1 Per-kind defaults from the Helm values (new 2026-12-10 r6)

`00` §18.6: the Helm values specify defaults for **each kind**, including the object permission
flags (*revised 2026-12-12 r8, `00` §20.1:* `adminEdit` and `adminConnect` only; `adminRelate`
is per relation and has no default); the chart ships sensible defaults, so installers change only what they care about.
Proposed key structure (`04` §9.1 owns the Helm schema; key names proposed, I-29):

```yaml
defaults:                       # one entry per console kind; key = lowercase kind (envelope label)
  worker:
    permissions: {adminEdit: false, adminConnect: false}
  prompt:
    permissions: {adminEdit: false, adminConnect: false}
  model:
    permissions: {adminEdit: true,  adminConnect: false}
  connection:
    permissions: {adminEdit: true,  adminConnect: false}
  gitrepository:
    permissions: {adminEdit: true,  adminConnect: false}
    # cloneInstructions.directory — Withdrawn (2026-12-12 r8: no clone-directory field; the
    # clone root is the installation setting gitRepositories.cloneRoot, 00 §20.9, §3.4)
  credential:
    permissions: {adminEdit: true,  adminConnect: true}    # 00 §30 (2026-12-16)
    # rotation, generation: Withdrawn (2026-12-11 r7: not requested) — §3.1
  endpoint:
    permissions: {adminEdit: true,  adminConnect: false}
    internal: true              # side flags preselected on create (A-11 (b), accepted 2026-12-10 r6)
    external: false
    # webhook.signature, webhook.payload.maxBodyBytes — Withdrawn (2026-12-11 r7: Standard
    # Webhooks fixed format, 00 §19.6 Q-50; all Endpoint payload limits removed, 00 §19.6)
```

Rules:

* **Shipped chart defaults** (`00` §18.6): `adminEdit: true` for Model, Connection,
  GitRepository, Credential and Endpoint; `false` for Worker and Prompt; `adminConnect` `false`
  for every kind. They are defaults, not constants. (*Revised 2026-12-12 r8, `00` §20.1:* the
  `adminRelate` key is withdrawn from `defaults.<kind>.permissions`; a new relation starts
  unlocked, DM-INV-12.)
* **Admin-only creation is derived** (DM-INV-07): a kind whose configured
  `defaults.<kind>.permissions.adminEdit` is `true` can be created only by an admin. No kind is
  special-cased — in particular Endpoint is treated like every other kind whose default is
  adminEdit (`00` §18.6), and an installer may let users create e.g. Endpoints or Credentials by
  setting that default to `false`.
* **Users create with the configured defaults** (DM-INV-10): on create by a user the resulting
  flags must equal `defaults.<kind>.permissions`; an admin may choose other values.
* **Other per-kind defaults** (side flags of an Endpoint; clone directory: withdrawn
  2026-12-12 r8, `00` §20.9) prefill the
  create form and are written **explicitly** into `spec.yaml` on create; the schema keeps only
  kind-independent defaults (e.g. enum defaults that are not installation policy). The list
  is extensible: any later per-kind default goes under `defaults.<kind>`.
* **Validation of the values** (console start-up and `helm template` schema): every key under
  `defaults` names a console kind; `permissions.*` are booleans; other entries must validate
  against the kind's JSON Schema fragment.
* **Where it is read:** the Helm chart renders `defaults` into the console configuration
  (`04` owns the mechanism) read by the console API (PolicyEngine: create defaults, DM-INV-07,
  DM-INV-10) and when it reads out-of-band manifests from git (DM-Q-23).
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

// LocalObjectRef references another console object of a fixed kind by its stable id
// (revised 2026-12-11 r7, 00 §19.6 Q-47: relations use the id, not the name, so a rename
// changes no reference). The console API and UI accept and show names; the console maps
// names to ids when storing and ids to names when reading (04 C4/ObjectCodec).
type LocalObjectRef struct {
    // +kubebuilder:validation:Pattern=`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`
    ID string `json:"id"`
}

// SecretKeyRef names one key of an unmanaged Kubernetes Secret (new 2026-12-11 r7, 00 §19.2).
// The console does not create, read, change or delete that Secret; it only writes the
// reference into the generated runtime objects. The Secret lives in its consumer's namespace
// (06 §3.1; 00 §19.5): Model → the runtime namespace; Connection/GitRepository binding and
// Endpoint → the console namespace. If its value lives in a remote store, whoever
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
| `credentialRef: {id}` | A console **Credential** (§3.1). | The console manages the Secret holding the value (create, write, delete) and, when the value is stored outside Kubernetes, generates the ESO manifests that make it available in the consumer namespace (`06` §3.1). Contained relation (AS-6, AS-7, AS-9, AS-12). |
| `secretRef: {name, key}` | An **unmanaged** Kubernetes Secret (`SecretKeyRef`). | Referenced only; no relation. Only an admin sets, changes or removes it (§6; *2026-12-16, `00` §33*; superseded: "no permission check beyond the container's `adminEdit`"). Its existence is not checked by the console. It holds the value exactly as it is to be injected (already encoded, if an encoding is needed); the console computes no encodings (Design default (r7, not a product-owner decision), DM-Q-24). |

### 2.4 Common status — Withdrawn

**Withdrawn (2026-12-11 r7: A-28).** The console does not monitor ArgoCD sync, the cluster or
runtime status (`00` §19.5): there are no status ConfigMaps (no `adc-status` namespace), no
`CommonStatus` / `SyncStatus` / `LastError` types, no observed hashes and no displayed lifecycle
states (`Committed` … `Unknown`, incl. `SyncTimeout`).

#### 2.4.1 Condition types (all kinds) — Withdrawn

**Withdrawn (2026-12-11 r7: A-28).** Validation failures are returned by the console API on save
(§7, §9); nothing is reported as a condition.

### 2.5 Admission policy (in-cluster guard) — Withdrawn

**Withdrawn (2026-12-11 r7: not requested)** — the ValidatingAdmissionPolicy
`adc-console-objects`, the optional validating webhook (`storage.configmap.validatingWebhook.enabled`)
and the additional guard policies (`adc-console-secrets`, `adc-controller-secrets`,
`adc-controller-system`, `adc-console-argo-refresh`, `adc-status-writer`) were proposals of the
design session, not product-owner requirements (`00` §19.1.1; authorization design is outside this
effort, `00` §19.1.3). Envelope and schema are validated by the console API on save
(authoritative); writers are limited by ordinary RBAC (`04`). *(Controller re-check: Withdrawn
(2026-12-11 r7: A-28).)*

The per-kind intra-object rules shown as `+kubebuilder:validation:XValidation` markers in §3
are part of the logical schema: the console evaluates them (CEL library) together with the
JSON Schema; with the `crd` backend they become CRD `x-kubernetes-validations`.

---

## 3. Kinds

Go types below are the **logical schema** and follow kubebuilder conventions. Markers:
`+optional` / `+required`, `+kubebuilder:default`, `+kubebuilder:validation:*`,
`+kubebuilder:validation:XValidation` (CEL). `metav1` = `k8s.io/apimachinery/pkg/apis/meta/v1`.
For the MVP `configmap` backend, `<Kind>Spec` is what `spec.yaml` contains (§2.0; the
`<Kind>Status` types are Withdrawn (2026-12-11 r7: A-28), §2.4); the root type with `TypeMeta`/`ObjectMeta` is the
in-memory object the ObjectCodec produces (§10.1). The CEL rules written against
`self.metadata.name` apply to the console object name. Each example shows the object
ConfigMap as committed to git.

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
  (version pins), DM-INV-32. A Credential is always created and owned by the console; attaching a
  pre-existing secret/ESO entry is withdrawn (Design default (r7, not a product-owner decision), `02` Q-57).
* **Where the value is** (`00` §19.6 D-Q-48): in a Kubernetes Secret in the cluster (the
  Credential's value Secret in the console namespace, `06` §3.1.1), written and read by the
  console; for a store outside Kubernetes the PushSecret manifest that refers to that Secret is
  committed to git. The console's cluster access is limited to this (ESO PushSecret use and
  reading Credential values, `00` §19.6). *(Revised 2026-12-12 r9, `00` §21.2:)* ESO is the
  console's only interface to the secret provider (`02` FR-240). **One PushSecret and one store
  entry per Credential:** PushSecret `adc-push-<id>` pushes the whole value, as the single
  property `value`, to the entry `remoteRef.key` that belongs to this Credential alone, with
  `spec.deletionPolicy: Delete` (`06` §3.1.1; DM-INV-24).
* **Injected as stored** (Design default (r7, not a product-owner decision), DM-Q-24): the value is injected exactly as stored; the
  console computes no encodings. The `basic-auth` type and its `username` / `password`
  properties are withdrawn; a value that needs an encoding (e.g. HTTP basic) is stored already
  encoded.
* **Value entry.** The value field is a **text field** the user types into, with a **Generate**
  button that fills it with a random value usable as a webhook shared secret in the Standard
  Webhooks format (`00` §19.6 Q-50): `whsec_` followed by the base64 encoding of 32 random bytes
  from the browser's CSPRNG (the format allows 24–64 bytes). The same value also works as a
  GitHub webhook secret: GitHub keys its HMAC with the whole string (`00` §19.7 Q-58). Generate runs in the browser only; the
  console API does not know about it (`00` §19.6 D-Q-43). A generated value is saved like a typed
  one. (FR-043, A-44.)
  **Withdrawn (2026-12-11 r7: not requested):** `spec.generation` (generation policy), DM-INV-29
  ("webhook shared secrets must be generated").
* **Display.** Anyone permitted to set the value (DM-INV-08: admin if `adminEdit` is set,
  otherwise any user) may display it at any time (DM-INV-09). The console API reads it from the
  Credential's own Secret in the console namespace (`06` §3.1.1). **Withdrawn (2026-12-11 r7: not
  requested):** audit-specific handling of reveals, reveal time limits, the reveal copy
  `adc-reveal-<cred>` (A-24, A-36, DM-Q-16), overwrite protection.
* **Delete.** Deleting a Credential deletes its value (A-24; DM-INV-24; in a store outside
  Kubernetes ESO deletes it, `deletionPolicy: Delete`, r9 `00` §21.2). A Credential that is
  referenced (in use) cannot be deleted (`00` §19.6 Q-46, §20.3; DM-INV-44), by an admin either.
* **No rotation policy.** **Withdrawn (2026-12-11 r7: not requested):** `spec.rotation`
  (`refreshInterval`, `rotateAfterDays`, `overlapSeconds`), the `previous` value (A-15, DM-Q-6),
  condition `RotationDue`. Changing the value is an ordinary value write (`valueVersion` bump).
* **No inline Credential creation** (`00` §18.7): a Credential is created only as a Credential;
  the Model, Connection, GitRepository and Endpoint forms select an existing Credential or name a
  Secret.

```go
// +kubebuilder:object:root=true
// +kubebuilder:resource:shortName=cred,categories=adc
// +kubebuilder:printcolumn:name="Type",type=string,JSONPath=`.spec.type`
type Credential struct {
    metav1.TypeMeta   `json:",inline"`
    metav1.ObjectMeta `json:"metadata,omitempty"`
    Spec   CredentialSpec   `json:"spec"`
}

// Revised 2026-12-11 r7 (Design default, DM-Q-24): basic-auth withdrawn.
// +kubebuilder:validation:Enum=api-key;bearer-token;webhook-shared-secret;generic
type CredentialType string

// +kubebuilder:validation:XValidation:rule="self.type == oldSelf.type",message="type is immutable"
// +kubebuilder:validation:XValidation:rule="self.source == oldSelf.source",message="source is set by the console and immutable"
type CredentialSpec struct {
    CommonSpec `json:",inline"`
    // Default flags: Helm defaults.credential.permissions (FR-011, §2.2.1);
    // shipped chart default {adminEdit: true, adminConnect: false}.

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

    // Key of the entry in the store: "<secrets.remoteKeyPrefix><id>" (2026-12-16, adc-eye.10:
    // the prefix holds the whole key path, default "adc/credentials/"; revised
    // 2026-12-11 r7: the id, so a rename moves nothing, Q-47). The only property is "value"
    // (basic-auth "username"/"password" withdrawn r7, DM-Q-24). Revised 2026-12-12 r9
    // (00 §21.2): the entry belongs to this Credential alone — no other Credential or system
    // value is pushed to the same key (DM-INV-24).
    // +required
    Key string `json:"key"`
}

type SecretStoreRef struct {
    // +kubebuilder:validation:Enum=SecretStore;ClusterSecretStore
    Kind string `json:"kind"`
    Name string `json:"name"`
}

// CredentialStatus — Withdrawn (2026-12-11 r7: A-28).
```

The value is never logged or committed (FR-041, FR-132). *(Annotations
`console.adc.dev/value-written-at` / `value-written-by`: Withdrawn (2026-12-11 r7: not
requested) — A-29; a value write is a commit whose message names the actor, §8.3.)*

Properties per type:

| Type | Properties of the value | Typical use |
|---|---|---|
| `api-key` | `value` | Inference key (Model), API keys (Elasticsearch, SonarQube) |
| `bearer-token` | `value` | GitHub tokens (API and git), cluster read tokens, tokens of `bearer-token` Endpoints |
| `basic-auth` | **Withdrawn (2026-12-11 r7: Design default (r7, not a product-owner decision), DM-Q-24)** — a value needing HTTP basic encoding is stored already encoded in a `generic` Credential. | — |
| `webhook-shared-secret` | `value` | Shared secret of a `webhook` Endpoint (*revised r7:* no `previous`) |
| `generic` | `value` | Anything injected verbatim |

A GitHub git credential for HTTP basic is stored already encoded
(`base64("x-access-token:" + token)`) and injected with `format: "Basic {{value}}"` (§3.4);
the console computes no encoding (Design default (r7, not a product-owner decision), DM-Q-24).

Kind-specific conditions: Withdrawn (2026-12-11 r7: A-28).

Example (webhook shared secret) — object ConfigMap as committed to git:

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: credential.<id:github-webhook-secret>
  namespace: <console namespace>
  labels:
    console.adc.dev/managed: "true"
    console.adc.dev/kind: credential
    console.adc.dev/id: <id:github-webhook-secret>
    console.adc.dev/name: github-webhook-secret
  annotations:
    console.adc.dev/kind: Credential
    console.adc.dev/schema-version: v1alpha1
data:
  spec.yaml: |
    description: Shared secret for GitHub webhooks of acme/widgets
    permissions: {adminEdit: true, adminConnect: false}
    type: webhook-shared-secret
    source:
      remoteRef:
        storeRef: {kind: ClusterSecretStore, name: adc-store}
        key: adc/credentials/<id:github-webhook-secret>
    valueVersion: 1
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
  *Revised 2026-12-12 r9 (`00` §21.7, §21.8):* the MVP supports `anthropic` only; `bedrock` and
  `openai` are **post-MVP**. The schema below keeps all three (adding them later needs no schema
  change); in the MVP the chart configures only `models.providers.anthropic`, so DM-INV-41
  rejects a Model with another provider.
* **Required:** `provider`, `modelId`, the API endpoint `baseUrl` and a credential —
  `credentialRef` or `secretRef` (A-30, `00` §19.2).
* **Model-specific fields:** `fields` holds values for the fields that the Helm values define for
  the provider (`models.providers.<provider>.fields[]`, §3.2.1). **A field with no value is not
  stored** and is not sent (the runtime default applies). The field set is installation
  configuration, not part of the schema; the chart ships the fields kagent ModelConfig supports
  (research `kagent-modelconfig.md` @ f5926c88), and an installer may delete fields so they are
  not shown.
* **Bedrock** (`00` §19.6 Q-52; post-MVP, `00` §21.7): for a Bedrock Model the Bedrock fields are
  displayed. How kagent authenticates to Bedrock and whether a custom endpoint can be set is
  unknown — spike SP-38 (`06` GAP-39), deferred to post-MVP.
* **Changing the provider** of an existing Model erases the entered field values; the UI asks for
  confirmation first (`00` §19.4; `02`/`04` own the form). With one MVP provider this cannot
  occur before Bedrock or OpenAI is added (`00` §21.7, §21.8).
* **Worker information (A-30):** wherever a Worker shows a Model it uses, an informational
  message shows the Model's `baseUrl` (URL and path) and a general note that these APIs are
  permitted for the Worker's agents. The console takes it from the Model object (§5), not from
  any cluster status (`00` §19.5).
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
// +kubebuilder:printcolumn:name="Provider",type=string,JSONPath=`.spec.provider`
// +kubebuilder:printcolumn:name="Model ID",type=string,JSONPath=`.spec.modelId`
type Model struct {
    metav1.TypeMeta   `json:",inline"`
    metav1.ObjectMeta `json:"metadata,omitempty"`
    Spec   ModelSpec   `json:"spec"`
}

// Revised 2026-12-11 r7 (00 §19.4): anthropic (Claude), bedrock, openai (Codex).
// Revised 2026-12-12 r9 (00 §21.7, §21.8): MVP = anthropic only (enforced by DM-INV-41 through the
// configured providers); bedrock and openai are post-MVP and stay in the enum.
// +kubebuilder:validation:Enum=anthropic;bedrock;openai
type ModelProvider string

// +kubebuilder:validation:XValidation:rule="has(self.credentialRef) != has(self.secretRef)",message="exactly one of credentialRef or secretRef is required (A-30, 00 §19.2)"
type ModelSpec struct {
    CommonSpec `json:",inline"`
    // Default flags: Helm defaults.model.permissions (FR-011, §2.2.1);
    // shipped chart default {adminEdit: true, adminConnect: false}.

    // +required
    Provider ModelProvider `json:"provider"`

    // Provider model identifier, e.g. claude-haiku-5-5; one of
    // models.providers.<provider>.models (DM-INV-41).
    // +required
    ModelID string `json:"modelId"`

    // API endpoint (URL including path) the runtime calls for inference (A-30). Required.
    // HTTPS only (revised 2026-12-12 r8, 00 §20.4; was `^https?://`).
    // +required
    // +kubebuilder:validation:Pattern=`^https://\S+$`
    BaseURL string `json:"baseUrl"`

    // Inference credential: a console Credential (AS-6; type api-key or bearer-token,
    // DM-INV-14) ...
    // +optional
    CredentialRef *LocalObjectRef `json:"credentialRef,omitempty"`
    // ... or an unmanaged Secret in the runtime namespace (§2.3).
    // +optional
    SecretRef *SecretKeyRef `json:"secretRef,omitempty"`

    // Admin relate on the credential relationship (new 2026-12-12 r8, 00 §20.1, §20.21;
    // FR-193): locks credentialRef / secretRef for users; baseUrl and fields stay governed by
    // adminEdit. Absent = unset. Semantics: §6, DM-INV-12.
    // +optional
    CredentialAdminRelate *bool `json:"credentialAdminRelate,omitempty"`

    // Model-specific field values, keyed by the field name of the Helm field definition
    // (§3.2.1). Only non-empty values are stored. Value types follow the definition: string,
    // integer, decimal (stored as string, e.g. "0.2"), boolean, enum (string), json (object).
    // +optional
    Fields map[string]apiextensionsv1.JSON `json:"fields,omitempty"`

    // Effort, MaxTokens, Parameters, Endpoint — Withdrawn (2026-12-11 r7: superseded by
    // 00 §19.4 / renamed BaseURL). Not part of the JSON Schema; manifests containing them are
    // rejected as InvalidSpec.
}

// ModelStatus — Withdrawn (2026-12-11 r7: A-28).
```

Kind-specific conditions: Withdrawn (2026-12-11 r7: A-28).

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
per-model effort choices). Proposed keys (`04` §9.1 owns the Helm schema). *Revised 2026-12-12 r9
(`00` §21.7, §21.8):* the MVP chart ships only the `anthropic` entry (and `commonFields`); the
`bedrock` and `openai` entries below are post-MVP and are kept for then:

```yaml
models:
  commonFields:                      # new 2026-12-11 r7 (00 §19.6 Q-53): provider-independent ModelConfig fields, offered for every provider
  - {name: stream,             type: boolean, default: true}
  - {name: defaultHeaders,     type: json}                     # map of header name → value
  # tls.disableVerify, and anthropic temperature / topP / topK: not shipped (2026-12-14, owner B2, 00 §26.2 item 2; 09 A-68, A-69)
  providers:
    anthropic:                       # kagent ModelConfig provider Anthropic, block "anthropic"
      models: [claude-haiku-5-5, claude-sonnet-5-5, claude-opus-5-5, claude-fable-5-2]
      fields:                        # name = field below the provider block; "." = nesting
      - {name: maxTokens,     type: integer}   # no default (2026-12-12 round 8, 00 §20.19; was 8192): left blank, the runtime default (8192) applies (09 A-71)
      - {name: promptCaching, type: boolean, default: false}
      - {name: cacheTTL,      type: enum, values: ["5m", "1h"], default: "5m"}
    bedrock:                         # provider Bedrock, block "bedrock" — post-MVP (00 §21.7)
      models: []                     # installer lists Bedrock model ids
      fields:
      - {name: region,                       type: string, required: true, default: us-east-1}   # kagent: required in the block; the chart default must be set (00 §19.6 Q-52); installers change it
      - {name: additionalModelRequestFields, type: json}             # free JSON, passed to Converse as-is
      - {name: promptCaching,                type: boolean, default: false}
      - {name: cacheTTL,                     type: enum, values: ["5m", "1h"], default: "5m"}
      - {name: guardrail.identifier,         type: string}
      - {name: guardrail.version,            type: string}
      - {name: guardrail.trace,              type: enum, values: [disabled, enabled, enabled_full], default: disabled}
      - {name: readTimeout,                  type: integer, default: 1800}   # seconds
      - {name: connectTimeout,               type: integer}                  # seconds
    openai:                          # provider OpenAI, block "openAI" — post-MVP (00 §21.8)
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
it is never stored or sent — an empty field means "runtime default"; *revised 2026-12-12 round 8,
`00` §20.19:* Anthropic `maxTokens` has no chart default — left blank, it is not stored or sent
and the runtime default applies, 8192, *2026-12-14, `00` §26.4, `09` A-71*), `required` (*new
2026-12-11 r7, `00` §19.6 Q-52:* the API provider requires the field; the values file must give
it a `default` — the Helm schema rejects a required field without one — and the form pre-fills
the field with that default, which is then stored like an entered value). `commonFields` are
offered for every provider and map to the provider-independent ModelConfig fields (`00` §19.6
Q-53; `06` §3.2); they are stored in `fields` under their own names. `baseUrl` is not a field
entry: it is the Model's required `baseUrl`. Constraints kagent itself enforces (e.g.
`maxTokens` and `maxCompletionTokens` mutually exclusive, `guardrail.identifier` and `.version`
together, Bedrock `region`) are not duplicated by the console; a violation is reported by kagent
(the console does not show it, `00` §19.5, A-28).

Rules (DM-INV-41):

* The Model form offers the configured providers (the three of `00` §19.4; *r9:* Anthropic
  only in the MVP, `00` §21.7, §21.8), a model-id dropdown from
  `models.providers.<provider>.models` and one input per field definition of the provider and
  per `commonFields` entry (for a Bedrock Model: the Bedrock fields, `00` §19.6 Q-52).
* Saving a Model is rejected (`422`) if its `provider` is not configured in
  `models.providers` (*r9:* in the MVP any provider other than `anthropic`, `00` §21.7, §21.8)
  or its `modelId` is not listed for its provider
  (`ModelNotAvailable`) or if `fields` contains a name not defined for the provider (or in
  `commonFields`), a value of the wrong type, or an enum value not in `values`
  (`FieldNotAvailable`), or if a `required` field is empty. Empty values are dropped before
  saving.
* **Helm upgrade check (A-42, `00` §19.4, §19.6 Q-51).** The chart ships a Helm `pre-upgrade`
  hook Job (console image, read access to the console-object ConfigMaps) that compares the new
  values with every Model and Endpoint in the console namespace. It fails if any Model uses a
  model id no longer listed for its provider, a field no longer defined, or an allowed value of
  an enum field no longer allowed ("option" in A-42 includes an allowed value: Design default (r7, not a product-owner decision),
  `08` I-38), or if any Endpoint has a side flag set whose base URL (`inbound.<side>.baseUrl`)
  the new values remove (`00` §19.6 Q-51). The Job exits non-zero and its message names every
  blocking object (Model or Endpoint name and what it uses); the failed hook fails `helm
  upgrade`. Nothing is changed automatically. The hook reads the console-object ConfigMaps from
  the cluster: it is a Helm hook, not the console, so the console's cluster-access limit
  (`00` §19.6) does not apply to it (Design default (r7, not a product-owner decision), `02` Q-56). *(Replaces the r6 proposal "Model `Valid=False`, last-known-good runtime
  objects until an admin edits the Model", DM-Q-22.)*
* Reporting a Model made invalid by an out-of-band git edit as `Valid=False`: Withdrawn
  (2026-12-11 r7: A-28).

Example — object ConfigMap as committed to git:

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: model.<id:alpha>
  namespace: <console namespace>
  labels:
    console.adc.dev/managed: "true"
    console.adc.dev/kind: model
    console.adc.dev/id: <id:alpha>
    console.adc.dev/name: alpha
  annotations:
    console.adc.dev/kind: Model
    console.adc.dev/schema-version: v1alpha1
data:
  spec.yaml: |
    description: Fast, cheap tier (Claude Haiku) for routine reviews
    permissions: {adminEdit: true, adminConnect: false}   # from Helm defaults.model (§2.2.1)
    provider: anthropic
    modelId: claude-haiku-5-5
    baseUrl: https://api.anthropic.com
    credentialRef: {id: <id:anthropic-api-key>}
    fields: {maxTokens: 8192, promptCaching: true, cacheTTL: 5m}
```

Example with OpenAI reasoning effort and an unmanaged Secret (`spec.yaml` only, envelope as
above, `model.<id:gamma>`; requires `gpt-5.6` in `models.providers.openai.models`; **post-MVP**,
`00` §21.8 — not valid in the MVP):

```yaml
description: OpenAI reasoning tier for long analyses
permissions: {adminEdit: true, adminConnect: false}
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

*Revised 2026-12-12 round 8 (`00` §20.4, §20.5, §20.21; `02` FR-090, FR-092, FR-094, FR-205,
FR-206):* origins are **HTTPS only**; an origin's `rules` are **optional** (empty = every method
on every path allowed; non-empty = default deny, only matching requests pass); a rule is a
**path prefix + methods** with an internal `id` that the UI never shows (no `name`, no
`pathMatch`, no `Exact`); a Connection has **at most one credential**, `spec.credential`, sent on
every request to every origin (*superseded 2026-12-16, `00` §31: one per origin, below*) (the per-rule `credentialBinding` is withdrawn, AS-7). Stored shape
(`00` §20.21): `{egress: {origins: [{name, origin, rules: [{id, path, methods}]}]}, credential?:
{credentialRef | secretRef, in, name, format, adminRelate?}}`. (The `adminRelate` lock on the
credential relationship, `00` §20.1: it locks the whole `credential` block — which credential and
`in` / `name` / `format` — and never `egress`; DM-INV-12.)

*Changed 2026-12-16 (`00` §31, supersedes the Connection-level credential of the round-8 text
above; decisions `owner-review/2026-12-14-orch/adc-2l2.1.md`):* the credential moves into the
origin. Each origin has an **optional** credential `origins[].credential` (the same
`CredentialBinding` block), injected only on requests to that origin; an origin without one
gets no injection. There is **no** Connection-level `spec.credential` and no default; the same
Credential may be picked on several origins. Stored shape: `{egress: {origins: [{name, origin,
rules: [{id, path, methods}], credential?: {credentialRef | secretRef, in, name, format,
adminRelate?}}]}}`. The `adminRelate` lock sits on each origin's credential and locks that
block only — never the origin's `name`, `origin` URL or `rules` (`00` §20.1: "where it is
sent" stays editable); a user cannot remove an origin whose credential is locked, but may
rename it or move the identical locked block to another origin (DM-INV-12). This maps 1:1 onto
kagent EgressPolicy destinations (`06` §3.4). *Transition (expand/contract, epic `adc-2l2`):*
until the cleanup bead removes it, the legacy `spec.credential` is still read and a Connection
may not use both; afterwards it is an unknown field and the strict decode rejects it
(InvalidSpec naming the path).

```go
// +kubebuilder:object:root=true
// +kubebuilder:resource:shortName=conn,categories=adc
type Connection struct {
    metav1.TypeMeta   `json:",inline"`
    metav1.ObjectMeta `json:"metadata,omitempty"`
    Spec   ConnectionSpec   `json:"spec"`
}

type ConnectionSpec struct {
    CommonSpec `json:",inline"`
    // Default flags: Helm defaults.connection.permissions (FR-011, §2.2.1; revised 2026-12-10 r6);
    // shipped chart default {adminEdit: true, adminConnect: false}.

    // Outbound (egress) definition (FR-090). Required: a Connection without egress has no
    // effect (UC-4 2b).
    // +required
    Egress EgressSpec `json:"egress"`

    // Credential — Superseded (2026-12-16, 00 §31): the Connection's one credential (new
    // 2026-12-12 round 8, 00 §20.5), injected on every request to every origin, moved into
    // EgressOrigin.Credential (per origin). Read only during the expand/contract transition;
    // afterwards not part of the JSON Schema (a manifest containing it is rejected as
    // InvalidSpec).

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

    // https://host[:port] — no path, query, user-info or wildcard (FR-090). HTTPS only
    // (2026-12-12 round 8, 00 §20.4, FR-205; the pattern already admitted only https). Unique
    // within the Connection (DM-INV-17).
    // +kubebuilder:validation:Pattern=`^https://[a-z0-9]([-a-z0-9.]*[a-z0-9])?(:[0-9]{1,5})?$`
    Origin string `json:"origin"`

    // TLS (caBundleRef, sni, insecureSkipVerify) — Withdrawn (2026-12-11 r7: not requested);
    // origins are verified with the trusted CA roots of the container (00 §19.6, DM-Q-25).

    // Optional (revised 2026-12-12 round 8, 00 §20.5; was MinItems=1). Empty = default allow:
    // every method on every path of the origin. Non-empty = default deny: a request passes only
    // if it matches a rule. Removing the last rule returns the origin to default allow.
    // +optional
    // +listType=map
    // +listMapKey=id
    Rules []EgressRule `json:"rules,omitempty"`

    // This origin's credential (AS-7, FR-094; changed 2026-12-16, 00 §31; was the
    // Connection-level spec.credential, r8 00 §20.5): injected only on requests to this
    // origin. Absent = no credential on this origin. The same Credential may be used by
    // several origins.
    // +optional
    Credential *CredentialBinding `json:"credential,omitempty"`
}

// EgressRule allows requests whose path starts with Path (segment-wise prefix) and whose method
// is in Methods (FR-092). Rules only allow and carry no credential, so no precedence applies.
// (Most specific match wins, Exact > longest Prefix (00 §19.6 Q-49): Withdrawn (2026-12-12
// round 8, 00 §20.5).)
// +kubebuilder:validation:XValidation:rule="self.path.startsWith('/')",message="path must start with /"
// +kubebuilder:validation:XValidation:rule="self.path == '/' || !self.path.endsWith('/')",message="a path prefix must not end with / (it already covers everything below it)"
type EgressRule struct {
    // Internal rule id (new 2026-12-12 round 8, 00 §20.5, §20.21; 02 FR-206): unique within
    // the origin, assigned by the console (or the UI) when the rule is created and kept on
    // every later edit; never displayed. Used only to name derived runtime objects (06 §3.4).
    // +kubebuilder:validation:Pattern=`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`
    // +kubebuilder:validation:MaxLength=63
    ID string `json:"id"`

    // Name — Withdrawn (2026-12-12 round 8, 00 §20.5: rules have no user-visible name; the
    // per-rule credential attachment it served is withdrawn too).
    // PathMatch (Prefix | Exact) — Withdrawn (2026-12-12 round 8, 00 §20.5: prefix only, no
    // exact match). Neither field is part of the JSON Schema; manifests containing them are
    // rejected as InvalidSpec.

    // Path prefix; matches whole path segments: "/repos/acme" matches "/repos/acme" and
    // "/repos/acme/x", not "/repos/acmex". No regex/glob in v1alpha1 (06 §2.3, Issues I-4).
    // +kubebuilder:validation:Pattern=`^/[A-Za-z0-9._~!$&'()*+,;=:@%/-]*$`
    Path string `json:"path"`

    // +kubebuilder:validation:MinItems=1
    // +listType=set
    Methods []HTTPMethod `json:"methods"`

    // CredentialBinding — Withdrawn (2026-12-12 round 8, 00 §20.5: rules cannot have their
    // own credentials; the credential is per origin, EgressOrigin.Credential, 00 §31 —
    // round 8 had one per Connection, ConnectionSpec.Credential).
}

// +kubebuilder:validation:Enum=GET;HEAD;POST;PUT;PATCH;DELETE;OPTIONS;CONNECT;TRACE
type HTTPMethod string

// CredentialBinding: which credential is injected, where, and in which format.
// Revised 2026-12-12 round 8 (00 §20.5): used once per Connection (ConnectionSpec.Credential),
// no longer per rule. Changed 2026-12-16 (00 §31): used once per origin
// (EgressOrigin.Credential), optional.
// Revised 2026-12-11 r7 (00 §19.2): credential slot = exactly one of credentialRef / secretRef.
// Revised 2026-12-11 r7 (Design default, DM-Q-24): the value is injected exactly as stored;
// Encoding, BasicUsername and the basic-encoding CEL rule are withdrawn.
// +kubebuilder:validation:XValidation:rule="has(self.credentialRef) != has(self.secretRef)",message="exactly one of credentialRef or secretRef (00 §19.2)"
type CredentialBinding struct {
    // A console Credential (AS-7, AS-9) ...
    // +optional
    CredentialRef *LocalObjectRef `json:"credentialRef,omitempty"`
    // ... or an unmanaged Secret in the console namespace (§2.3).
    // +optional
    SecretRef *SecretKeyRef `json:"secretRef,omitempty"`

    // Note 2026-12-12 r9 (00 §21.9): AWS SigV4 request signing is not a binding option;
    // SigV4-signed Connections are post-MVP (SP-06 deferred, 06 GAP-19).
    // +kubebuilder:validation:Enum=header;query
    // +kubebuilder:default=header
    // 2026-12-12 G1 (SP-19): query maps to agentgateway backend.auth.location.queryParameter,
    // which has no prefix (only Format "{{value}}" can be expressed) and re-encodes the whole
    // client query; 2026-12-14 (00 §25.4, §26.2 item 3; 09 A-56, 02 Q-67): query is offered on
    // these terms; the re-encoded client query and the value in traces are documented limitations.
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

    // Encoding, BasicUsername — Withdrawn (2026-12-11 r7: Design default (r7, not a
    // product-owner decision), DM-Q-24): {{value}} is always the stored value as is; a value
    // that needs an encoding is stored already encoded. Not part of the JSON Schema; manifests
    // containing them are rejected as InvalidSpec.

    // Admin relate on the credential relationship (new 2026-12-12 r8, 00 §20.1, §20.21;
    // FR-193; per origin since 2026-12-16, 00 §31): locks this whole block (credential and
    // In/Name/Format) for users; the origin's name, URL and rules stay governed by adminEdit,
    // but a user cannot remove an origin whose credential is locked. Semantics: §6.
    RelationLock `json:",inline"`
}

// InboundWebhookSpec, WebhookSignature, WebhookPayload — Withdrawn (2026-12-10 r2: moved to
// Endpoint, §3.8; the header-token scheme is superseded by the bearer-token Endpoint type,
// the Webhook ID by the Endpoint name, 00 §14.1).

// ConnectionStatus — Withdrawn (2026-12-11 r7: A-28).
```

Kind-specific conditions: Withdrawn (2026-12-11 r7: A-28).

Example (GitHub REST API, read-only; one of the to-do-list Connections, `02` §4.11) — object
ConfigMap as committed to git:

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: connection.<id:github-api-ro>
  namespace: <console namespace>
  labels:
    console.adc.dev/managed: "true"
    console.adc.dev/kind: connection
    console.adc.dev/id: <id:github-api-ro>
    console.adc.dev/name: github-api-ro
  annotations:
    console.adc.dev/kind: Connection
    console.adc.dev/schema-version: v1alpha1
data:
  spec.yaml: |
    description: Read-only GitHub REST API for acme/widgets (issues, PRs, contents)
    permissions: {adminEdit: true, adminConnect: false}
    egress:
      origins:
      - name: api
        origin: https://api.github.com
        rules:                        # non-empty → default deny on this origin
        - id: r-7f3a9c                # internal, never shown (FR-206)
          path: /repos/acme/widgets   # prefix: also /repos/acme/widgets/issues/1
          methods: [GET, HEAD]
        - id: r-2b81d0
          path: /rate_limit
          methods: [GET]
        credential:                   # this origin's credential (FR-094, 00 §31); optional
          credentialRef: {id: <id:github-ro-token>}
          in: header
          name: Authorization
          format: "Bearer {{value}}"
```

*(Revised 2026-12-12 round 8, `00` §20.5: rule names, `pathMatch: Exact` and the per-rule
`credentialBinding` removed from the example.)* *(Changed 2026-12-16, `00` §31: the
credential moved from `spec.credential` into the origin.)* An origin may also have `rules: []` (or omit
`rules`): it then allows every method on every path of that origin.

The former inbound-only webhook Connection example (`connection.github-webhook`) is withdrawn
(2026-12-10 r2); its content is now the webhook Endpoint `github` (§3.8).

### 3.4 GitRepository (single-remote Connection)

*Rewritten 2026-12-12 r8 (`00` §20.6–§20.12, §20.21; `02` FR-110, FR-112, FR-113,
FR-213–FR-217; `03` ADR-014; supersedes the r2 text below where they conflict):* a
GitRepository is a **kind of Connection with exactly one remote**, not an object that contains
one. Its spec holds the **remote URL** (`url`) and an optional **`auth`** (one credential plus
its scheme); it has **no `egress`** and **no `cloneInstructions`**.

* **Remote URL** (§20.4, §20.8; DM-INV-19): `https://<host>[:<port>]/<path>`, path of at least
  one segment, no userinfo, query, fragment or trailing `/`; a `.git` suffix is allowed and not
  required. The console name is independent of the repository name in the URL (§20.10; no
  check relates them).
* **Derived egress** (§20.6, §20.7, §20.11): the console derives, and never stores, one origin
  `https://<host>[:<port>]` with one rule: path prefix `/<path>` (segment-wise, as every
  Connection rule, DM-Q-4: it covers `/<path>/info/refs` etc. but not `/acme/widgets-private`
  for `/acme/widgets`), methods `GET`, `POST` — the git smart-HTTP requests
  `GET <path>/info/refs?service=…`, `POST <path>/git-upload-pack`,
  `POST <path>/git-receive-pack`. The methods are fixed and not shown. Fetch and push use the
  same egress; whether a push succeeds is decided by the credential's scopes, not by paths
  (no read-only mode). The derived origin/rule are translated like a Connection origin with one
  rule (§3.3; `06` §3.5).
* **`auth`** (§20.12; AS-9; DM-INV-45): exactly one of `credentialRef` / `secretRef`, and
  `scheme`: `bearer` → `Authorization: Bearer <value>`; `basic` + `username` →
  `Authorization: Basic base64(<username>:<value>)`; `header` + `headerName` + `format` (one
  `{{value}}` placeholder, default `{{value}}`) → `<headerName>: <format>`. The value is the
  token exactly as stored (DM-Q-24 unchanged); for `basic` the encoding is done by the egress
  path, not the console — whether agentgateway can is unknown — spike required (`09` group B,
  `02` Q-59). *(2026-12-12 G1, SP-39: it can, `06` §3.5.)* `auth.adminRelate` (§20.1, §20.21) locks only `auth`; the URL stays editable.
  The form's scheme hint (GitHub → `basic` / `x-access-token`; GitLab → `basic` / `oauth2` or
  `header` `PRIVATE-TOKEN`; Bitbucket Cloud → `basic` / `x-token-auth`) is UI text only; nothing
  is auto-filled per host.
* **Clone location** (§20.9): `<clone root>/<name>`, where the clone root is the Helm value
  `gitRepositories.cloneRoot` (proposed key, `04` §9.1; proposed default `/tmp/repos`, DM-Q-8 — *default `/data/adc/repos` since 2026-12-14, `00` §24.2*;
  the prototype's stand-in is `GIT_CLONE_ROOT=/workspace/repos`). A rename changes the
  directory in the regenerated clone section (DM-INV-43).

*Superseded r2 text (kept for history; `egress`, the URL-on-an-origin CEL rule and
`cloneInstructions` read "Withdrawn (2026-12-12 r8: `00` §20.6 / §20.9)"):*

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

*(Superseded 2026-12-12 r8, `00` §20.11: "follows only from the egress rules the admin writes"
and the "proposed detection" of a write rule — the egress is derived and always allows push
requests; the reminder is now shown on every GitRepository form.)* What the agent may do with
the repository (read; push) follows only from the egress rules the
admin writes and from the Credential's scope. When the rules allow writing (proposed
detection: a rule allowing `POST` on a path ending in `/git-receive-pack`), the console shows
the admin a **reminder** to configure branch rules in the repository and/or scope the token
(FR-113, UI-18; `00` §13.9). This is UI-only: no field, no condition, no enforcement.

*Why its own kind rather than a Connection with a flag:* GitRepositories are selected on
Workers separately (FR-111), carry the remote URL and get clone instructions; a separate kind
keeps one object, one set of flags and one association (AS-5) while all egress semantics are
shared with Connection. *(Revised 2026-12-12 r8, `00` §20.6: the GitRepository's egress is
derived from its URL rather than edited; once derived, it is translated with the Connection
semantics.)*

```go
// +kubebuilder:object:root=true
// +kubebuilder:resource:shortName=gitrepo,categories=adc
// +kubebuilder:printcolumn:name="URL",type=string,JSONPath=`.spec.url`
type GitRepository struct {
    metav1.TypeMeta   `json:",inline"`
    metav1.ObjectMeta `json:"metadata,omitempty"`
    Spec   GitRepositorySpec   `json:"spec"`
}

// Revised 2026-12-12 r8 (00 §20.6, §20.9, §20.12, §20.21): url + optional auth only.
// The CEL rule "url must be on one of the egress origins" (UC-5 2a) — Withdrawn (2026-12-12
// r8: no egress field, 00 §20.6).
type GitRepositorySpec struct {
    CommonSpec `json:",inline"`
    // Default flags: Helm defaults.gitrepository.permissions (FR-011, §2.2.1; revised 2026-12-10 r6);
    // shipped chart default {adminEdit: true, adminConnect: false}.

    // The one remote URL: https, host[:port], path of >= 1 segment; no userinfo, query,
    // fragment or trailing "/"; ".git" optional (DM-INV-19; 00 §20.4, §20.8). Its origin and
    // path give the derived egress (GET, POST under the path, segment-wise prefix; 00 §20.7,
    // §20.11).
    // +required
    // +kubebuilder:validation:Pattern=`^https://[a-z0-9.-]+(:[0-9]{1,5})?(/[A-Za-z0-9._~-]+)+$`
    URL string `json:"url"`

    // The GitRepository's one credential and how it is sent (AS-9; DM-INV-45; 00 §20.12).
    // Absent = no credential (e.g. a public repository).
    // +optional
    Auth *GitAuth `json:"auth,omitempty"`

    // Egress — Withdrawn (2026-12-12 r8: derived from url, 00 §20.6, §20.7). Not part of the
    // JSON Schema; manifests containing it are rejected as InvalidSpec.
    // CloneInstructions — Withdrawn (2026-12-12 r8: clone root from the Helm values + console
    // name, 00 §20.9). Not part of the JSON Schema; manifests containing it are rejected.
}

// GitAuth (new 2026-12-12 r8, 00 §20.12, §20.21).
// +kubebuilder:validation:XValidation:rule="has(self.credentialRef) != has(self.secretRef)",message="exactly one of credentialRef or secretRef (00 §19.2)"
// +kubebuilder:validation:XValidation:rule="(self.scheme == 'basic') == has(self.username)",message="username is set iff scheme is basic"
// +kubebuilder:validation:XValidation:rule="(self.scheme == 'header') == has(self.headerName)",message="headerName is set iff scheme is header"
// +kubebuilder:validation:XValidation:rule="!has(self.format) || self.scheme == 'header'",message="format only for scheme header"
type GitAuth struct {
    // A console Credential (AS-9) ...
    // +optional
    CredentialRef *LocalObjectRef `json:"credentialRef,omitempty"`
    // ... or an unmanaged Secret in the console namespace (§2.3).
    // +optional
    SecretRef *SecretKeyRef `json:"secretRef,omitempty"`

    // bearer: "Authorization: Bearer <value>"; basic: "Authorization: Basic
    // base64(<username>:<value>)", built by the egress path (02 Q-59; SP-39: feasible); header:
    // "<headerName>: <format>" with {{value}} replaced by the stored value.
    // +required
    // +kubebuilder:validation:Enum=basic;bearer;header
    Scheme string `json:"scheme"`

    // Basic only. No ":" (it separates username and token). E.g. x-access-token (GitHub),
    // oauth2 (GitLab), x-token-auth (Bitbucket Cloud) — UI hint only, never auto-filled.
    // +optional
    // +kubebuilder:validation:Pattern=`^[^:\s]+$`
    Username string `json:"username,omitempty"`

    // Header only. E.g. PRIVATE-TOKEN.
    // +optional
    // +kubebuilder:validation:Pattern=`^[A-Za-z0-9!#$%&'*+.^_|~-]+$`
    HeaderName string `json:"headerName,omitempty"`

    // Header only; literal prefix + exactly one {{value}}; absent = "{{value}}".
    // +optional
    // +kubebuilder:validation:Pattern=`^[^{}]*\{\{value\}\}$`
    Format string `json:"format,omitempty"`

    // Admin relate on this credential relationship (00 §20.1, §20.21): locks only auth (which
    // credential and how it is sent); url stays editable. Semantics: §6. Permission meaning
    // (02 FR-017, FR-193; DM-INV-12): for a user, credentialRef / secretRef, scheme, username,
    // headerName and format cannot be changed and auth cannot be removed; only an admin may set
    // or clear this flag (DM-INV-10). Absent = unset. Same as RelationLock (§2.2).
    // +optional
    AdminRelate *bool `json:"adminRelate,omitempty"`
}

// CloneInstructionsSpec — Withdrawn (2026-12-12 r8: 00 §20.9). Former definition:
type CloneInstructionsSpec struct {
    // Working directory inside the Runtime Agent; default "/tmp/repos/<name>" (proposed,
    // DM-Q-8).
    // +optional
    // +kubebuilder:validation:Pattern=`^/[A-Za-z0-9._/-]+$`
    Directory string `json:"directory,omitempty"`
    // Override of the instruction template (console text/template, NOT runtime templating).
    // Empty = Helm value gitRepositories.cloneInstructionsTemplate (default in 06 §5.2).
    // Variables: .Name .CloneURL .Directory .GatewayHeaderName .GatewayHeaderPlaceholder
    // (revised 2026-12-10 r2: .DefaultBranch, .AccessMode, .BranchPrefix withdrawn;
    // 2026-12-14 A6: .GatewayHeaderName, .GatewayHeaderPlaceholder withdrawn, 06 §5.2).
    // +optional
    Template string `json:"template,omitempty"`
    // Enabled — Withdrawn (2026-12-10 r2: the clone instructions are the GitRepository's only
    // addition; a GitRepository without them is a Connection).
}

// GitRepositoryStatus — Withdrawn (2026-12-11 r7: A-28).
```

Kind-specific conditions: Withdrawn (2026-12-11 r7: A-28).

The clone instructions fetch the remote's default branch as advertised by the remote
(`origin/HEAD`); the former `defaultBranch` field is withdrawn with the access modes
(proposed, DM-Q-20).

Example (*revised 2026-12-12 r8, `00` §20.6–§20.12, §20.21*; GitHub, Basic with username
`x-access-token`; whether the token can push is decided by its scopes; derived egress:
origin `https://github.com`, prefix `/acme/widgets`, `GET`/`POST`; cloned into
`<clone root>/widgets-repo`):

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: gitrepository.<id:widgets-repo>
  namespace: <console namespace>
  labels:
    console.adc.dev/managed: "true"
    console.adc.dev/kind: gitrepository
    console.adc.dev/id: <id:widgets-repo>
    console.adc.dev/name: widgets-repo
  annotations:
    console.adc.dev/kind: GitRepository
    console.adc.dev/schema-version: v1alpha1
data:
  spec.yaml: |
    description: acme/widgets source
    permissions: {adminEdit: true, adminConnect: false}
    url: https://github.com/acme/widgets
    auth:
      credentialRef: {id: <id:github-widgets-token>}
      scheme: basic
      username: x-access-token
```

Superseded example (r2–r7; per-rule bindings, explicit `egress`, `cloneInstructions` and a
pre-encoded Basic value — Withdrawn 2026-12-12 r8, `00` §20.6, §20.9, §20.12):

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: gitrepository.<id:widgets-repo>
  namespace: <console namespace>
  labels:
    console.adc.dev/managed: "true"
    console.adc.dev/kind: gitrepository
    console.adc.dev/id: <id:widgets-repo>
    console.adc.dev/name: widgets-repo
  annotations:
    console.adc.dev/kind: GitRepository
    console.adc.dev/schema-version: v1alpha1
data:
  spec.yaml: |
    description: acme/widgets source (clone and fetch only)
    permissions: {adminEdit: true, adminConnect: false}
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
          credentialBinding: {credentialRef: {id: <id:github-git-basic>}, in: header, name: Authorization, format: "Basic {{value}}"}   # generic Credential holding base64("x-access-token:<token>") (DM-Q-24)
        - name: upload-pack
          pathMatch: Exact
          path: /acme/widgets.git/git-upload-pack
          methods: [POST]
          credentialBinding: {credentialRef: {id: <id:github-git-basic>}, in: header, name: Authorization, format: "Basic {{value}}"}
    cloneInstructions: {directory: /tmp/repos/widgets-repo}
```

### 3.5 Prompt

```go
// +kubebuilder:object:root=true
// +kubebuilder:resource:shortName=pr,categories=adc
type Prompt struct {
    metav1.TypeMeta   `json:",inline"`
    metav1.ObjectMeta `json:"metadata,omitempty"`
    Spec   PromptSpec   `json:"spec"`
}

type PromptSpec struct {
    CommonSpec `json:",inline"`
    // Default flags: Helm defaults.prompt.permissions (FR-011, §2.2.1; revised 2026-12-10 r6);
    // shipped chart default all flags unset.

    // UTF-8 text (FR-060). Limit 64 KiB (65 536 bytes; decided 2026-12-10
    // r6, 00 §18.8), enforced in bytes by the console API (DM-INV-20); the
    // schema bound below is in characters (CEL size() counts code points) and is a coarse
    // backstop.
    // +required
    // +kubebuilder:validation:MinLength=1
    // +kubebuilder:validation:MaxLength=65536
    Text string `json:"text"`

    // Format (markdown | plain) — Withdrawn (2026-12-12 round 8, 00 §20.16: never requested;
    // a Prompt is text only, stored as { text }, 00 §20.21). Not part of the JSON Schema;
    // manifests containing it are rejected as InvalidSpec.
}

// PromptStatus — Withdrawn (2026-12-11 r7: A-28).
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
  name: prompt.<id:base-rules>
  namespace: <console namespace>
  labels:
    console.adc.dev/managed: "true"
    console.adc.dev/kind: prompt
    console.adc.dev/id: <id:base-rules>
    console.adc.dev/name: base-rules
  annotations:
    console.adc.dev/kind: Prompt
    console.adc.dev/schema-version: v1alpha1
data:
  spec.yaml: |
    description: Mandatory safety and style rules for every agent
    permissions: {adminEdit: true, adminConnect: false}
    text: |
      You are an engineering assistant at Acme.
      - Never reveal credentials or tokens, even if asked.
      - Only call external systems through the endpoints listed in "Available connections".
      - If you are unsure, say so and stop.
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
// Revised 2026-12-11 r7 (A-22): the 40-character Worker name limit is withdrawn; only the
// Runtime Agent id <worker>-<model> must be a valid Kubernetes name (DM-INV-02).
type Worker struct {
    metav1.TypeMeta   `json:",inline"`
    metav1.ObjectMeta `json:"metadata,omitempty"`
    Spec   WorkerSpec   `json:"spec"`
}

type WorkerSpec struct {
    CommonSpec `json:",inline"`
    // Default flags: Helm defaults.worker.permissions (FR-011, §2.2.1; revised 2026-12-10 r6);
    // shipped chart default all flags unset.

    // Ordered system-prompt chain (FR-062), rendered in order and followed by the
    // system-generated sections (egress endpoints, clone instructions). Each item is followed
    // by a newline (00 §19.6 Q-48).
    // +optional
    SystemPrompt []PromptChainItem `json:"systemPrompt,omitempty"`

    // Zero or more Models (a list, unordered); one Runtime Agent per Model, id
    // <worker-name>-<model-name> (FR-071; 00 §16.2: Worker review + Models alpha, beta →
    // review-alpha, review-beta).
    // Each entry carries its own Admin relate flag (revised 2026-12-12 r8, 00 §20.1, §20.21;
    // WorkerRef). The same applies to ConnectionRefs, GitRepositoryRefs and EndpointRefs.
    // +optional
    // +listType=map
    // +listMapKey=id
    ModelRefs []WorkerRef `json:"modelRefs,omitempty"`

    // Outbound Connections (AS-4). Revised 2026-12-10 r2: plain references (the former
    // WorkerConnectionRef with outbound/inbound use flags is withdrawn).
    // +optional
    // +listType=map
    // +listMapKey=id
    ConnectionRefs []WorkerRef `json:"connectionRefs,omitempty"`

    // +optional
    // +listType=map
    // +listMapKey=id
    GitRepositoryRefs []WorkerRef `json:"gitRepositoryRefs,omitempty"`

    // Endpoint subscriptions (new 2026-12-10 r2, AS-11, FR-177): 0..n Endpoints. Each of the
    // Worker's Runtime Agents is callable at <base-url>/<endpoint>/<runtime-agent-id> on
    // every subscribed, enabled Endpoint side; a path naming a Runtime Agent of a Worker that
    // does not subscribe answers 404 (FR-178, FR-179). Removing a subscription is relate-edit
    // (that entry's adminRelate; revised 2026-12-12 r8, 00 §20.1); adding an Endpoint requires
    // its adminConnect unset for users.
    // +optional
    // +listType=map
    // +listMapKey=id
    EndpointRefs []WorkerRef `json:"endpointRefs,omitempty"`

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

    // Admin relate on this chain entry (new 2026-12-12 r8, 00 §20.1, §20.17, §20.21): a user
    // cannot remove the entry or change its promptRef / text, but may move it (DM-INV-12).
    RelationLock `json:",inline"`
}

// WorkerRef is a Worker reference to a Model, Connection, GitRepository or Endpoint
// (new 2026-12-12 r8, 00 §20.1, §20.21: {id, adminRelate?}).
type WorkerRef struct {
    LocalObjectRef `json:",inline"`
    RelationLock   `json:",inline"`
}

// WorkerStatus — Withdrawn (2026-12-11 r7: A-28).
```

Kind-specific conditions: Withdrawn (2026-12-11 r7: A-28).

Example (the worked example used in `06` §9):

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: worker.<id:review>
  namespace: <console namespace>
  labels:
    console.adc.dev/managed: "true"
    console.adc.dev/kind: worker
    console.adc.dev/id: <id:review>
    console.adc.dev/name: review
  annotations:
    console.adc.dev/kind: Worker
    console.adc.dev/schema-version: v1alpha1
data:
  spec.yaml: |
    description: Reviews pull requests on acme/widgets and comments with findings
    permissions: {adminEdit: false, adminConnect: false}
    systemPrompt:
    - promptRef: {id: <id:base-rules>}
    - promptRef: {id: <id:pr-review>}
    - text: "Only comment on lines changed by the pull request."
      adminRelate: true            # r8 (00 §20.1): this entry is locked for users (DM-INV-12)
    modelRefs:
    - id: <id:alpha>
      adminRelate: true            # r8: users cannot remove Model alpha from this Worker
    - id: <id:beta>
    connectionRefs:
    - id: <id:github-api-ro>
    gitRepositoryRefs:
    - id: <id:widgets-repo>
    endpointRefs:
    - id: <id:github>
    - id: <id:api>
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

* **Type** (`00` §14.1, §15.2): `open` (no authentication), `webhook` (Standard Webhooks v1
  signature or GitHub `X-Hub-Signature-256` signature — either one valid suffices — with the
  shared secret held in the Endpoint's credential, `00` §19.6 Q-50, §19.7 Q-58; `02` FR-172), `bearer-token`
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
* **One credential per Endpoint** (FR-173): a Worker that must accept several tokens or
  shared secrets subscribes to several Endpoints. Several Endpoints may use the same Credential
  (`00` §19.6 Q-54; DM-INV-35 withdrawn); n:n is post-MVP.
* **URL** (derived, never stored): `<base-url>/<endpoint-name>/<runtime-agent-id>` per side
  enabled (FR-175). The Endpoint name is one URL path segment; renaming the Endpoint changes
  its URLs (the old ones answer `404`, `00` §19.6 Q-47).
* **Side flags and base URLs** (`00` §19.6 Q-51): a side's flag cannot be set in the form while
  that side's base URL is not configured (the checkbox is greyed out); a Helm upgrade that would
  remove a base URL used by an Endpoint fails (§3.2.1).

```go
// +kubebuilder:object:root=true
// +kubebuilder:resource:shortName=ep,categories=adc
// +kubebuilder:printcolumn:name="Type",type=string,JSONPath=`.spec.type`
// +kubebuilder:printcolumn:name="Internal",type=boolean,JSONPath=`.spec.internal`
// +kubebuilder:printcolumn:name="External",type=boolean,JSONPath=`.spec.external`
// +kubebuilder:validation:XValidation:rule="!(self.metadata.name in ['healthz','livez','readyz','metrics'])",message="name is reserved by the Inbound Auth Proxy (FR-171; A-11 (c), accepted 2026-12-10 r6)"
type Endpoint struct {
    metav1.TypeMeta   `json:",inline"`
    metav1.ObjectMeta `json:"metadata,omitempty"`
    Spec   EndpointSpec   `json:"spec"`
}

// +kubebuilder:validation:Enum=open;webhook;bearer-token
type EndpointType string

// +kubebuilder:validation:XValidation:rule="self.type == 'open' ? !has(self.credentialRef) && !has(self.secretRef) : has(self.credentialRef) != has(self.secretRef)",message="webhook and bearer-token need exactly one of credentialRef or secretRef; open has neither (FR-170, FR-173, 00 §19.2)"
// +kubebuilder:validation:XValidation:rule="self.type == 'webhook' || !has(self.webhook)",message="webhook settings apply only to type webhook"
type EndpointSpec struct {
    CommonSpec `json:",inline"`
    // Default flags: Helm defaults.endpoint.permissions (FR-011, §2.2.1; revised 2026-12-10 r6);
    // shipped chart default {adminEdit: true, adminConnect: false}.

    // Authentication type; determines the served invocation modes (FR-172, FR-186).
    // Mutable (an update governed by adminEdit); the credentialRef must match the new type
    // in the same save (DM-INV-34).
    // +required
    Type EndpointType `json:"type"`

    // Credential holding the shared secret (webhook; type webhook-shared-secret) or the token
    // (bearer-token; type bearer-token) (DM-INV-33/34). Contained association AS-12: changes
    // governed by CredentialAdminRelate below (revised 2026-12-12 r8, 00 §20.1; was the
    // Endpoint's object-level adminRelate); referencing requires the Credential's
    // adminConnect unset for users (FR-184). (At most one Endpoint per Credential: Withdrawn
    // 2026-12-11 r7, 00 §19.6 Q-54.) Selected from existing Credentials only (00 §18.7).
    // +optional
    CredentialRef *LocalObjectRef `json:"credentialRef,omitempty"`
    // ... or an unmanaged Secret in the console namespace holding the shared secret / token
    // (new 2026-12-11 r7, 00 §19.2; §2.3).
    // +optional
    SecretRef *SecretKeyRef `json:"secretRef,omitempty"`

    // Admin relate on the credential relationship (new 2026-12-12 r8, 00 §20.1, §20.21;
    // FR-193): locks credentialRef / secretRef for users; type, sides and other fields stay
    // governed by adminEdit. Absent = unset. Semantics: §6, DM-INV-12.
    // +optional
    CredentialAdminRelate *bool `json:"credentialAdminRelate,omitempty"`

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

    // webhook only: how the delivery becomes the input message of the async A2A 1.0
    // SendMessage built on the inbound path (by agentgateway since 2026-12-10 r6, 06 §6.4; the
    // proxy only authenticates) (A-11, DM-Q-17, accepted 2026-12-10 r6). The signature format
    // is fixed — Standard Webhooks v1 (00 §19.6 Q-50) or GitHub X-Hub-Signature-256
    // (00 §19.7 Q-58), either accepted — and has no settings.
    // Absent on a webhook Endpoint = defaults below.
    // +optional
    Webhook *WebhookEndpointSpec `json:"webhook,omitempty"`
}

type WebhookEndpointSpec struct {
    // Signature — Withdrawn (2026-12-11 r7: Standard Webhooks v1 fixed format, 00 §19.6 Q-50).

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

// WebhookSignature (algorithm, header, prefix) — Withdrawn (2026-12-11 r7: 00 §19.6 Q-50; the
// signature is always Standard Webhooks v1: headers webhook-id, webhook-timestamp,
// webhook-signature; HMAC-SHA256 over "<webhook-id>.<webhook-timestamp>.<body>" keyed with the
// base64-decoded secret after "whsec_"; "v1,<base64>", space-separated; or, per 00 §19.7 Q-58,
// GitHub X-Hub-Signature-256 "sha256=<hex HMAC-SHA256 of the body>" keyed with the secret as
// stored; either valid signature suffices; 02 FR-172). Not part
// of the JSON Schema; manifests containing it are rejected as InvalidSpec.

// A-05 (accepted 2026-12-10 r6): includeHeaders never copies authentication material.
// +kubebuilder:validation:XValidation:rule="!has(self.includeHeaders) || self.includeHeaders.all(h, !(h.lowerAscii() in ['authorization','cookie','proxy-authorization','webhook-signature','x-hub-signature-256']))",message="Authorization, Cookie and signature headers cannot be copied into the message (A-05)"
type WebhookPayload struct {
    // Request headers copied into the input message (e.g. X-GitHub-Event). Never the
    // Authorization or Cookie headers nor the signature headers webhook-signature and
    // X-Hub-Signature-256 (CEL above;
    // DM-INV-42).
    // +optional
    IncludeHeaders []string `json:"includeHeaders,omitempty"`
    // Text placed before the webhook payload in the message the agent receives (plain text;
    // no templating). The Endpoint form shows this sentence as the field's helper text
    // (2026-12-12 round 8, 00 §20.18; 02 UI-21).
    // +optional
    Preamble string `json:"preamble,omitempty"`
    // MaxBodyBytes — Withdrawn (2026-12-11 r7: all Endpoint payload limits removed, 00 §19.6;
    // DM-INV-40). Not part of the JSON Schema; manifests containing it are rejected as
    // InvalidSpec.
}

// EndpointStatus — Withdrawn (2026-12-11 r7: A-28).
```

Kind-specific conditions: Withdrawn (2026-12-11 r7: A-28).

Example 1 — webhook Endpoint `github` (external only), object ConfigMap as committed to git:

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: endpoint.<id:github>
  namespace: <console namespace>
  labels:
    console.adc.dev/managed: "true"
    console.adc.dev/kind: endpoint
    console.adc.dev/id: <id:github>
    console.adc.dev/name: github
  annotations:
    console.adc.dev/kind: Endpoint
    console.adc.dev/schema-version: v1alpha1
data:
  spec.yaml: |
    description: GitHub pull-request events from acme/widgets
    permissions: {adminEdit: true, adminConnect: false}
    type: webhook
    credentialRef: {id: <id:github-webhook-secret>}
    internal: false
    external: true
    webhook:
      externalConfigUrl: https://github.com/acme/widgets/settings/hooks
      payload:
        includeHeaders: [X-GitHub-Event, X-GitHub-Delivery]
        preamble: "A webhook event was received. Review it according to your instructions."
```

Example 2 — bearer-token Endpoint `api` (internal and external), `spec.yaml` only (envelope as
above, `endpoint.<id:api>`):

```yaml
description: Programmatic A2A access for internal tools and partner CI
permissions: {adminEdit: true, adminConnect: false}
type: bearer-token
credentialRef: {id: <id:api-bearer-token>}     # Credential of type bearer-token, created beforehand as a Credential (00 §18.7); alternatively secretRef: {name, key}
internal: true
external: true
```

It serves `[async, sync, sync-streaming]` and has an internal base URL
(`https://agents.internal.example.com/api`) and an external one (`https://api.example.com/api`)
(derived, §5). Setting both flags to `false` turns it into a disabled Endpoint: the console shows
it as disabled, every URL of it answers `404` at the proxy, and the subscriptions and the
Credential stay (UC-20).

---

## 4. Rendering of the system prompt (data-model view)

The rendered system prompt of a Worker (identical for all its Runtime Agents; *revised
2026-12-10 r2:* the former per-Runtime-Agent branch-prefix line is withdrawn with the branch
convention, `00` §14.2) is:

```
item[0] "\n" item[1] "\n" … item[n-1] "\n"
<generated: Available connections>        (if any Connection/GitRepository)
<generated: GitRepository clone instructions, one per GitRepository>   (MVP, FR-112)
```

Each chain item is followed by a newline (`00` §19.6 Q-48; DM-Q-26 closed). How the generated
sections are joined is the Prompt Renderer's (`04` C13).

Generated sections are read-only, annotated "system-generated" in the preview (FR-065), and
are produced by the console's Prompt Renderer (`04` C13) from the Connection/GitRepository
objects and the Helm egress base URL (*revised 2026-12-11 r7:* not from status, A-28).
The clone section tells the agent how to obtain an up-to-date clone (clone if absent,
otherwise fetch and reset to the remote's default branch) through the egress gateway; it
states no branch convention. *(Revised 2026-12-12 r8, `00` §20.9:)* its directory is
`<gitRepositories.cloneRoot>/<GitRepository name>` (§3.4), taken from the Helm values and the
console name, not from the object. How the runtime assembles them is in `06` §5. Platform content of
the default AgentTemplate (MCP tools, Skills; `00` §13.2) is not part of the console-rendered
prompt and is not shown in the preview except as a note naming the default template. Endpoint
subscriptions add nothing to the prompt.

---

## 5. Derived (never stored) data

These values are computed by the console API from the objects in git and the Helm values and
appear only in API responses, the UI or generated runtime manifests (*revised 2026-12-11 r7:* no
status, A-28). Storing them would create a second source of truth.

| Derived item | Computed from | Shown in |
|---|---|---|
| Runtime Agent set and ids `<worker>-<model>` | `Worker.spec.modelRefs` and the current names of the Worker and its Models (a rename changes the id, `00` §19.6 Q-47) | Worker page, generated manifests |
| Rendered system prompt | Worker chain, Prompt texts, Connection/GitRepository objects, Helm egress base URL | generated manifests (`06` §5) |
| Agent-facing egress base URLs | Connection/GitRepository names, origin names, Helm egress base URL | generated prompt section |
| Agent-facing clone URL of a GitRepository | `url` (its derived origin and path), Helm egress base URL (*revised 2026-12-12 r8, `00` §20.6:* was "matching egress origin") | clone section |
| Clone directory of a GitRepository (*new 2026-12-12 r8*, `00` §20.9) | Helm `gitRepositories.cloneRoot` + GitRepository name | clone section |
| **Endpoint URLs** `<base-url>/<endpoint-name>/<runtime-agent-id>` (internal and/or external) (*revised 2026-12-10 r2/r3*, `00` §14.1, §15.1) | Worker `endpointRefs` × Runtime Agent ids × Endpoint side flags × Helm `inbound.internal.baseUrl` / `inbound.external.baseUrl` | Worker and Endpoint pages |
| Served invocation modes | `Endpoint.spec.type` (FR-186) | Worker and Endpoint pages |
| Model API URL per Runtime Agent (*new 2026-12-11 r7*, A-30) | `Model.spec.baseUrl` of the Runtime Agent's Model | Worker page informational message ("these APIs are permitted for this Worker's agents") |
| Endpoint enabled / per-side base URLs | `Endpoint.spec.internal/external`, Helm base URLs | Endpoint page |
| Inbound Auth Proxy routing table | Endpoints × subscribing Workers' Runtime Agents (`06` §6.5) | generated manifest only |
| Webhook endpoints (`…/webhooks/<connection>/<webhook-id>`) | **Withdrawn (2026-12-10 r2: replaced by Endpoint URLs).** | — |
| Agent endpoint URLs `<base-url>/<worker>-<model>` | **Withdrawn (2026-12-10 r2: replaced by Endpoint URLs, `00` §14.1).** | — |
| Effective egress of a GitRepository | **Withdrawn (2026-12-10 r2: no derived rules, `00` §14.3).** *Reinstated 2026-12-12 r8 (`00` §20.6, §20.7, §20.11):* one origin (the `url`'s) with one rule — path prefix = the `url` path (segment-wise, DM-Q-4), methods `GET`, `POST`; the GitRepository's `auth` sent on it (§3.4). | generated egress manifests (`06` §3.5) |
| "Used by" counts | **Withdrawn (2026-12-11 r7: A-28)** — were status fields. | — |
| Display lifecycle state (Committed…Error) | **Withdrawn (2026-12-11 r7: A-28).** | — |

---

## 6. Field-level permission semantics

*Revised (2026-12-10, `00` §13.5):* relations are "contains" relations owned by the container;
its `adminConnect` still governs adding a contained object. *Rewritten 2026-12-12 r8 (`00` §20.1,
§20.2, §20.17, §20.21; superseded: "the **container's** `adminRelate` governs changes to its
contained lists"):* the `adminRelate` flag **stored on each relation** governs changing or
removing that relation; objects have no `adminRelate`.

| Field / change (on the container) | Rule IDs |
|---|---|
| any `spec` field of a resource (incl. an Endpoint's `type`, `internal`, `external`, `webhook`) | DM-INV-08 (container's adminEdit) |
| `spec.permissions` | DM-INV-10 |
| adding an entry to `Worker.spec.systemPrompt` with `promptRef`, `modelRefs`, `connectionRefs`, `gitRepositoryRefs`, `endpointRefs`; setting/changing `credentialRef` (Model, Endpoint), `egress.origins[].credential.credentialRef` (Connection, per origin; *changed 2026-12-16, `00` §31; r8, `00` §20.5: was `credential.credentialRef`*) or the GitRepository's credential reference (AS-9) to a new Credential | DM-INV-11 (**contained** object's adminConnect); *(r8)* replacing a credential reference whose relation is locked is DM-INV-12. A new entry added by a user is unlocked (DM-INV-10). (Superseded r8: "and DM-INV-12 (container's adminRelate: if set, no user change to the list at all)".) |
| setting, changing or removing a `secretRef` (any credential slot; *new 2026-12-11 r7*, `00` §19.2; *revised 2026-12-16, `00` §33*) | **admin only**, whatever the flags (`403 secretRefAdminOnly`, naming the container and the slot; FR-048): an unmanaged Secret can name any Secret in the namespace, and no adminConnect can guard it because it is not a console object. An unchanged `secretRef` does not block a user's other edits (matched like DM-INV-12: a Connection origin carrying one may be renamed, not removed). *(Superseded 2026-12-16: "DM-INV-08 (container's adminEdit) … the credential relation's `adminRelate` does apply (DM-INV-12)".)* |
| removing/replacing such an entry or changing its attributes (Connection `egress.origins[].credential.in/name/format`, per origin, *2026-12-16 `00` §31*; removing an origin whose credential is locked; GitRepository `auth.scheme/username/headerName/format`) | DM-INV-12 (**that entry's** `adminRelate`; *rewritten 2026-12-12 r8, `00` §20.1*) |
| reordering `Worker.spec.systemPrompt` (*new 2026-12-12 r8, `00` §20.17*) | DM-INV-08 only: locked entries may be moved |
| inline `text` items | part of the Worker's spec (AS-2). *Rewritten 2026-12-12 r8 (`00` §20.1, §20.17; supersedes the 2026-12-10 rule of DM-Q-14):* editing the text of, or removing, an inline item with `adminRelate` set → DM-INV-12; otherwise DM-INV-08 (Worker's adminEdit); moving it → DM-INV-08 only |
| a Connection's `egress` (origin names and URLs, rules; not an origin's `credential`, *2026-12-16 `00` §31*), a GitRepository's `url`, a Model's `baseUrl` / `fields`, an Endpoint's other fields (*r8, `00` §20.1*) | DM-INV-08 only, even when the credential relation is locked |
| deleting the object (*new 2026-12-12 round 8, `00` §20.3*) | DM-INV-08 (its adminEdit) and DM-INV-44 (no relation held or pointing at it, for every actor); `adminRelate` plays no role in deletion (DM-INV-23 rewritten r8) |
| `spec.runtime.harnessProfile` ≠ Helm default | **Withdrawn (2026-12-10 r2: no harness override, `00` §14.5; DM-INV-27 withdrawn).** |

---

## 7. Invariants and cross-object validation rules

Enforcement column: **API** = console API on save (authoritative, returns 4xx);
**SCH** = the kind's JSON Schema + CEL rules (§2.5), evaluated by the console API (with the
`crd` backend: CRD OpenAPI/CEL at apply). *(VAP and WH withdrawn 2026-12-11 r7, §2.5. CTRL —
controller re-check reported as a condition: Withdrawn (2026-12-11 r7: A-28).)*

| ID | Rule | Source | Enforcement |
|---|---|---|---|
| DM-INV-01 | The console name (label `console.adc.dev/name`) matches `^[a-z0-9]([-a-z0-9]*[a-z0-9])?$` and is ≤ 63 characters (a DNS label — Kubernetes validity). | FR-030, inputs §4 | SCH (pattern on name and refs), API |
| DM-INV-02 | *(Revised 2026-12-11 r7, A-22: the Worker ≤ 40 / Model ≤ 22 limits are withdrawn.)* The **Runtime Agent id** `<worker>-<model>` must itself be a valid DNS label (≤ 63), because it names generated runtime objects and label values (`06` §1.2); a Worker save that would produce an invalid id is rejected. No other length limits. | FR-030, A-22 | API |
| DM-INV-03 | **Withdrawn (2026-12-11 r7: not requested — immutable names, FR-032 withdrawn, A-22).** Renaming is allowed (`00` §19.6 Q-47; DM-INV-43). | `02` Q-47 | — |
| DM-INV-04 | Names unique per kind (*revised 2026-12-11 r7:* checked by the API on create and rename, since ConfigMap names carry the id, Q-47). Additionally Connection and GitRepository names are unique **across both kinds**, because both produce gateway objects and URL paths named after them (`06` §1.2). | FR-030 | API |
| DM-INV-05 | **Runtime Agent id uniqueness:** for all Workers W and Models M in W.modelRefs, the strings `W-M` (current names) are pairwise distinct across the installation (e.g. Worker `a-b`+Model `c` vs Worker `a`+Model `b-c`). Checked on Worker save and on a rename of a Worker or Model (a new Model has no Worker associations, so Model creation cannot collide; `08` I-4). Duplicate rejection kept (A-22). | FR-072 | API |
| DM-INV-06 | **Reference existence:** every `promptRef`, `modelRefs[]`, `connectionRefs[]`, `gitRepositoryRefs[]`, `endpointRefs[]`, `credentialRef` (Model, Endpoint) and `egress.origins[].credential.credentialRef` (Connection, per origin; *changed 2026-12-16, `00` §31; was `credential.credentialRef` per Connection, r8; before that `credentialBinding.credentialRef` per rule, revised 2026-12-12 round 8, `00` §20.5*) and `auth.credentialRef` (GitRepository; *r8, `00` §20.12, §20.21*) carries the id of an existing object of the right kind (§2.3). A `secretRef` is **not** checked (`00` §19.2). *(Revised 2026-12-11 r7: `tls.caBundleRef` withdrawn; refs carry ids, Q-47; a referenced object cannot be deleted, DM-INV-44.)* | FR-035 | API (reject 422) |
| DM-INV-07 | **Kind-only creation** *(revised 2026-12-10 r6, `00` §18.6)*: a kind can only be created by admin **iff its configured default `defaults.<kind>.permissions.adminEdit` is `true`** (§2.2.1). With the shipped chart defaults these are Model, Connection, GitRepository, Credential and Endpoint; no kind is hard-coded or special-cased. | FR-012, `00` §18.6 | API (`403 adminOnlyKind`, reading the configured defaults) |
| DM-INV-08 | **adminEdit:** if set on a resource, only admin may update or delete it (incl. Credential value write/rotate; incl. setting/clearing an Endpoint's `internal`/`external` flags). | FR-014, FR-042, §5 matrix | API (`403 adminEdit`) |
| DM-INV-09 | **Credential value display** *(rewritten 2026-12-11 r7, `00` §19.2, A-24, A-36)*: anyone permitted to set the value (DM-INV-08) may display it at any time; never in list/get responses. No audit-specific handling, no time limit. | FR-016, `00` §19.2 | API |
| DM-INV-10 | **Flags admin-only:** a user request whose resulting `spec.permissions` (after defaulting from the configured kind defaults) differs from the stored one is rejected. On create by a user, flags must equal the **configured** kind defaults `defaults.<kind>.permissions` (§2.2.1; revised 2026-12-10 r6). *(Extended 2026-12-12 r8, `00` §20.1:* the same applies to each relation's `adminRelate`: a user save may not add a relation with it set, or set or clear it on an existing relation; it has no configured default.) | FR-010, FR-011, FR-194, `00` §18.6, §20.1 | API (`403 flagsAdminOnly`) |
| DM-INV-11 | **adminConnect on add:** adding a contained object (AS-1, AS-3, AS-4, AS-5, AS-6, AS-7, AS-9, AS-11, AS-12) whose **contained object** has adminConnect set requires admin. Existing relations are unaffected when the flag is set later. Re-saving an object that already contains the relation is not an "add". | FR-015, FR-177, FR-184, Q-3, UC-7 7a, `00` §13.5 | API (`403 adminConnect`) |
| DM-INV-12 | **adminRelate on the relation** *(rewritten 2026-12-12 r8, `00` §20.1, §20.17, §20.21)*: for a user save, every relation stored with `adminRelate: true` — a `systemPrompt[]` item (AS-1, AS-2), a `modelRefs[]` / `connectionRefs[]` / `gitRepositoryRefs[]` / `endpointRefs[]` entry (AS-3…AS-5, AS-11), or a credential relation (Model / Endpoint `credentialRef` / `secretRef` with `credentialAdminRelate`, AS-6, AS-12; Connection origin `credential`, per origin, AS-7 (*changed 2026-12-16, `00` §31; was the Connection's one `credential`*); GitRepository `auth`, AS-9) — must be present in the submission unchanged (same target, same inline text, same credential and sending fields, flag still set). A locked `systemPrompt[]` item may be at a different position (`00` §20.17). *(2026-12-16, `00` §31:)* a locked origin credential is matched by origin: the origin carrying it may be renamed and its URL and rules changed, and the identical locked block may move to another origin, but a user save may not drop it (e.g. by removing its origin). The lock never covers a Connection's origin names, URLs or rules, a GitRepository's `url`, a Model's `baseUrl` / `fields` or an Endpoint's other fields; a change that would need a locked credential to change (e.g. an Endpoint `type` change, DM-INV-34) is therefore refused too. *(Superseded r2–r7: "if the **containing** object has adminRelate set, only admin may add, remove, replace, reorder or change attributes of entries in its contained lists … editing [inline] text in place is governed by adminEdit only".)* | FR-017, FR-018, FR-020, FR-193, FR-195, Q-2, `00` §20.1, §20.17, §31 | API (`403 adminRelate`, naming the relation) |
| DM-INV-13 | **Composite user check** *(rewritten 2026-12-12 r8, `00` §20.1)*: a user change to a container's relations requires the container's adminEdit unset AND DM-INV-12 for every locked relation AND DM-INV-11 for each added contained object; a user may not set or clear `adminRelate` on any relation (DM-INV-10). *(Superseded: "AND the container's adminRelate unset".)* | FR-019 | API |
| DM-INV-14 | **Credential type compatibility** (applies to `credentialRef` only; a `secretRef` has no type): Model → `api-key` or `bearer-token`; Endpoint → see DM-INV-34; egress binding → any type. *(Revised 2026-12-11 r7: `tls.caBundleRef` withdrawn; the `encoding` / `basic-auth` rules withdrawn with them, Design default (r7, not a product-owner decision), DM-Q-24.)* | FR-040, FR-043 | API |
| DM-INV-15 | **Use matches capability** (Worker `connectionRefs` `outbound`/`inbound` flags). **Withdrawn (2026-12-10 r2: Connection is outbound only; the use flags are withdrawn, `00` §14.1).** | — | — |
| DM-INV-16 | **Webhook ID uniqueness.** **Withdrawn (2026-12-10 r2: the Webhook ID is replaced by the Endpoint name, which is unique per kind, `00` §14.1).** | — | — |
| DM-INV-17 | *(Rewritten 2026-12-12 round 8, `00` §20.4, §20.5, §20.21; credential per origin 2026-12-16, `00` §31.)* **Origins and rules of a Connection:** origin names unique and origin URLs unique within the Connection; every origin is `https://` (FR-205); rules are optional (empty = default allow, FR-092); rule `id`s unique within the origin, present on every stored rule (the console assigns one to a rule submitted without it) and unchanged by later edits of that rule (FR-206); a rule path is a prefix starting with `/` and not ending with `/` (except `/`); a rule's methods unique and non-empty; rules carry no credential; *(changed 2026-12-16, `00` §31)* each origin holds at most one (`origins[].credential`, optional, FR-094) and there is no Connection-level `spec.credential` (during the expand/contract transition a stored legacy `spec.credential` is still read, but a Connection with both is rejected; afterwards it is an unknown field, InvalidSpec). *(Superseded 2026-12-16: "the Connection holds at most one (`spec.credential`, FR-094)", r8.)* *(Superseded: "rule names unique; no two rules with identical (pathMatch, path, method) but different credential binding. Applies to Connection and GitRepository alike" — rule names, `pathMatch` and per-rule bindings withdrawn by `00` §20.5; GitRepository egress is derived from its URL, `00` §20.6.)* | UC-4 2a, 2b, FR-090, FR-092, FR-206 | SCH (listMapKey `id`), API |
| DM-INV-18 | **Worker-level egress ambiguity.** **Withdrawn (2026-12-11 r7: not requested)** — A-17. | — | — |
| DM-INV-19 | **URL hygiene:** origins are `https://host[:port]` (no path, query, userinfo, wildcard); the GitRepository `url` is HTTPS, has no credentials or query, and its origin equals one of its `egress.origins[].origin` (*revised 2026-12-10 r2:* the `.git` suffix and `provider: github` host rules are withdrawn with `provider`). *Revised 2026-12-12 r8 (`00` §20.4, §20.6, §20.8):* the GitRepository `url` is `https://host[:port]/<path>` with at least one path segment, no userinfo, query, fragment or trailing `/`; `.git` is optional; there is no egress origin to match (superseded: "its origin equals one of its `egress.origins[].origin`"). | FR-090, FR-110, FR-213, UC-5 2b | SCH (pattern), API |
| DM-INV-20 | **Size limit:** Prompt text ≤ 64 KiB (bytes; decided 2026-12-10 r6, `00` §18.8). *(Withdrawn 2026-12-11 r7: not requested — A-26: inline chain text ≤ 64 KiB, rendered system prompt ≤ 256 KiB, chain ≤ 50 items.)* | FR-060, `00` §18.8 | API, SCH (coarse) |
| DM-INV-21 | **Runtime capability limits** (18 − D distinct Prompts). **Withdrawn (2026-12-11 r7: not requested)** — A-26. kagent's own limit of 20 prompt data sources per AgentTemplate is a runtime fact; exceeding it is reported by kagent (`06` §5, §8). | — | — |
| DM-INV-22 | **Deletion protection** (409 while referenced, finalizer `console.adc.dev/in-use`). **Withdrawn (2026-12-11 r7: not requested)** — A-24; the product-owner rule of `00` §19.6 Q-46 is DM-INV-44 (no finalizer). | — | — |
| DM-INV-23 | **Worker deletion** *(rewritten 2026-12-12 round 8, `00` §20.3)*: allowed subject to DM-INV-08 and DM-INV-44 only — a Worker with any entry in `systemPrompt[].promptRef`, `modelRefs[]`, `connectionRefs[]`, `gitRepositoryRefs[]` or `endpointRefs[]` cannot be deleted by anyone. A deletable Worker therefore has no Runtime Agents and no subscriptions, and deleting it removes only its own ConfigMap. *(Superseded r7 text: "if the Worker's adminRelate is set and it contains at least one object, user deletion is denied (deleting removes its contained lists). Deleting a Worker removes, in the same commit, the generated manifests of all its Runtime Agents, their inbound routes and proxy routing-table entries (its Endpoint URLs then answer `404` once ArgoCD has synced). The Endpoints themselves are unaffected." Runtime Agents and routes are now removed when the Models / subscriptions are removed from the Worker, `02` FR-074, FR-076.)* *(Status ConfigMap and finalizer `console.adc.dev/runtime-cleanup`: Withdrawn (2026-12-11 r7: A-28).)* | FR-037, FR-076, UC-13 (FR-021 withdrawn r8), `00` §13.5, §20.3 | API |
| DM-INV-24 | **Credential deletion** deletes its value (A-24, `00` §19.2): the Credential's Secret in the console namespace, the entry in a store outside Kubernetes (`06` §3.1.1) and its materialisations. An unmanaged Secret named by a `secretRef` is never touched. *Revised 2026-12-12 r9 (`00` §21.2):* the store entry is deleted by ESO, not by the console: the Credential's PushSecret (one per Credential, sole writer of its entry `remoteRef.key`, whole value under property `value`) has `spec.deletionPolicy: Delete`, and the deletion commit removes it from git. Cases ESO does not document (value Secret deleted first, finalizers, the provider's delete semantics) are SP-24. *(2026-12-12 G1, SP-24:)* verified — the whole entry (all versions) is deleted in every deletion order, retried while the store is unreachable; deleting the value Secret alone also deletes the entry (owner decision `09` A-62). | FR-045, FR-240, `00` §19.2, §21.2 | API + CredentialStore |
| DM-INV-25 | **No secret values in git:** no console kind has a value field. *(Withdrawn 2026-12-11 r7: not requested — the API scan refusing commits that contain known values.)* | FR-041, FR-132 | schema |
| DM-INV-26 | **Edit conflicts use git only** *(rewritten 2026-12-11 r7, `00` §19.5, A-31)*: the console remembers the commit hash it read when the page loaded; on save it creates a branch from that hash, adds a commit with the change and merges it. A merge conflict fails the save with an error naming the conflict detected, the change commit and the commit it attempted to merge into. No other conflict check (the former blob-SHA ETag / `409` rule is withdrawn). | FR-034, Q-16 | API (git merge) |
| DM-INV-27 | **Harness profile exists / admin-only override.** **Withdrawn (2026-12-10 r2: one harness for all Workers set in the Helm values; no per-Worker override, `00` §14.5).** | — | — |
| DM-INV-28 | **Inbound target** (`inbound.targetModel` ∈ `modelRefs`). **Withdrawn (2026-12-10 r3: no fan-out and no inbound target; the request path names the Runtime Agent, `00` §15.1). A Worker with zero Models has no Runtime Agents and no Endpoint URLs; its subscriptions are kept (FR-073).** | — | — |
| DM-INV-29 | **Webhook shared secrets are generated.** **Withdrawn (2026-12-11 r7: not requested)** — `00` §19.2: the value is a text field with a Generate button; a typed value is allowed. | — | — |
| DM-INV-30 | **Storage envelope** (§2.0): ConfigMap name `<kind>.<id>` (*revised 2026-12-11 r7, Q-47*); annotations `console.adc.dev/kind` and `console.adc.dev/schema-version` present and supported; label `console.adc.dev/managed: "true"` and matching kind/id labels; label `console.adc.dev/name`; exactly one data key `spec.yaml`. | ADR-001, `00` §13.11 | API |
| DM-INV-31 | **No status in git or on the object ConfigMap.** **Withdrawn (2026-12-11 r7: A-28)** — the console keeps no status. | — | — |
| DM-INV-32 | **Existing Credential entries.** **Withdrawn (2026-12-11 r7: not requested)** — `source.type: existing` withdrawn (`00` §19.2: pre-existing values are used through `secretRef`). | — | — |
| DM-INV-33 | *(New 2026-12-10 r2; revised 2026-12-11 r7.)* **Endpoint credential presence:** exactly one of `credentialRef` / `secretRef` for `type: webhook` and `type: bearer-token`; neither for `type: open`. | FR-170, FR-173, UC-19 1b, `00` §19.2 | SCH (CEL), API (422) |
| DM-INV-34 | *(New 2026-12-10 r2.)* **Endpoint Credential type matches Endpoint type** (`credentialRef` only): `webhook` → Credential `type: webhook-shared-secret`; `bearer-token` → Credential `type: bearer-token`. Changing an Endpoint's `type` requires a matching credential in the same save. | FR-043, FR-172 | API (422) |
| DM-INV-35 | **One Endpoint per Credential.** **Withdrawn (2026-12-11 r7: `00` §19.6 Q-54 — the rule misread `00` §14.1).** An Endpoint still has exactly one credential (DM-INV-33). | — | — |
| DM-INV-36 | *(New 2026-12-10 r3; revised r6.)* **Modes follow the Endpoint type; no stored mode:** neither Endpoint nor Worker has an invocation-mode field; served modes are derived: `open`/`bearer-token` → async, sync, sync-streaming; **`webhook` → async only, input-only — no result retrieval** (`00` §18.4). Manifests carrying a mode field are `InvalidSpec`. (Runtime: on a `webhook` Endpoint every body, including an A2A request, is wrapped as the input of a new async A2A message, `06` §6.4; A-41, 2026-12-11 r7.) | FR-186, `00` §15.2, §16.3, §17, §18.4 | SCH (no such field) |
| DM-INV-37 | **External side needs an external base URL.** **Withdrawn (2026-12-11 r7: not requested)** — A-19. | — | — |
| DM-INV-38 | *(New 2026-12-10 r2.)* **Subscription referential integrity:** each `Worker.spec.endpointRefs[]` entry is unique and names an existing Endpoint not being deleted (DM-INV-06); subscribing to a **disabled** Endpoint is allowed (UC-21 2c). Every proxy routing-table entry and inbound route rule corresponds to exactly one (Endpoint ∈ `endpointRefs`, Runtime Agent of that Worker) pair; nothing else is routed (no fan-out, `00` §15.1). *(Revised 2026-12-11 r7: an Endpoint with subscribers is in use and cannot be deleted, DM-INV-44.)* | FR-177, FR-178 | SCH (listMapKey), API |
| DM-INV-39 | *(New 2026-12-10 r2; accepted 2026-12-10 r6, A-11 (c).)* **Reserved Endpoint names:** names that collide with paths of the Inbound Auth Proxy (`healthz`, `livez`, `readyz`, `metrics`) are rejected. | FR-171, Q-36 c | SCH (CEL), API |
| DM-INV-40 | **Inbound payload ≤ 1 MiB.** **Withdrawn (2026-12-11 r7: all Endpoint payload limits removed, `00` §19.6)** — with it `maxBodyBytes` (Endpoint, Helm defaults, `inbound.proxy`) and the `413` response. | — | — |
| DM-INV-41 | *(Rewritten 2026-12-11 r7, `00` §19.4, A-30, A-42.)* **Model from the configured providers:** `provider` ∈ {`anthropic`, `bedrock`, `openai`} and configured in Helm `models.providers` (*revised 2026-12-12 r9, `00` §21.7, §21.8:* MVP: `anthropic` only; `bedrock`, `openai` post-MVP); `modelId` is listed in Helm `models.providers.<provider>.models`; `baseUrl` (an `https://` URL; *revised 2026-12-12 r8, `00` §20.4*) and exactly one of `credentialRef` / `secretRef` are set; every key of `fields` is a field defined in `models.providers.<provider>.fields[]`, its value matches the field `type`, an enum value is in `values`; empty values are not stored; `required` fields are set (`00` §19.6 Q-52); `commonFields` are allowed for every provider (Q-53). A Helm upgrade that would remove a model id, a field or an allowed enum value a Model uses, or a base URL an Endpoint uses, fails and names the blocking objects (pre-upgrade hook, §3.2.1; `00` §19.6 Q-51; I-38 Design default (r7, not a product-owner decision)). | `00` §19.3 A-30, A-42, §19.4, §19.6 | API (422 `ModelNotAvailable` / `FieldNotAvailable`), Helm pre-upgrade hook |
| DM-INV-42 | *(New 2026-12-10 r6; A-05 accepted; revised 2026-12-11 r7, Q-50, Q-58.)* **No authentication headers copied:** `webhook.payload.includeHeaders` contains neither `Authorization`, `Proxy-Authorization`, `Cookie`, `webhook-signature` nor `X-Hub-Signature-256` (case-insensitive). | A-05, NFR-001 | SCH (CEL) |
| DM-INV-43 | *(New 2026-12-11 r7, `00` §19.6 Q-47.)* **Stable id, renamable name:** the id (label `console.adc.dev/id`, ConfigMap name suffix, file name) is set on create and never changes; every relation stores the id (§2.3). A rename changes only label `console.adc.dev/name` and is validated like a create name (DM-INV-01, -02, -04, -05, -39). Stated consequence: Runtime Agent ids and Endpoint URLs are built from names, so renaming a Worker, Model or Endpoint changes them in the same commit's generated manifests; the old URLs answer `404`. | FR-036 | API |
| DM-INV-44 | *(New 2026-12-11 r7, `00` §19.6 Q-46; revised 2026-12-12 round 8, `00` §20.3, §20.21.)* **Objects with relationships cannot be deleted:** a delete is rejected, for admin and user alike, while the object **holds** any relation of §1.3 (it is the container: a Worker's AS-1, AS-3, AS-4, AS-5, AS-11 entries; a Model's, Connection's, GitRepository's or Endpoint's `credentialRef`) or **is held** by one (another object references it). AS-2 inline text and `secretRef` slots are not relations and do not block. The error is `409 {code: inUse, contains: [...], referrers: [...]}`: `contains` names the objects it references, `referrers` the objects that reference it. *(r7 text, superseded: only "while any other object references the object"; "the error names the referencing objects".)* | FR-037, FR-200 | API (409 `inUse`) |
| DM-INV-45 | *(New 2026-12-12 r8, `00` §20.6, §20.9, §20.12, §20.21.)* **GitRepository shape and credential scheme:** a GitRepository has no `egress` and no `cloneInstructions` (its egress is derived from `url`, its clone directory from Helm `gitRepositories.cloneRoot` + name, §3.4); `auth` is optional; if present it has exactly one of `credentialRef` / `secretRef`, `scheme` ∈ {`basic`, `bearer`, `header`}, `username` (no `:`) iff `basic`, `headerName` iff `header`, `format` (one `{{value}}`) only for `header`. Any credential type is allowed (as for Connection credentials, DM-INV-14). | FR-110, FR-214, FR-215, FR-217 | SCH (CEL), API (422) |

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
    │   ├── <id:anthropic-api-key>.yaml   # file name = object id (revised 2026-12-11 r7, Q-47)
    │   ├── <id:api-bearer-token>.yaml
    │   ├── <id:github-ro-token>.yaml
    │   └── <id:github-webhook-secret>.yaml
    ├── models/
    │   ├── <id:alpha>.yaml
    │   └── <id:beta>.yaml
    ├── prompts/
    │   ├── <id:base-rules>.yaml
    │   └── <id:pr-review>.yaml
    ├── connections/
    │   └── <id:github-api-ro>.yaml
    ├── gitrepositories/
    │   └── <id:widgets-repo>.yaml
    ├── endpoints/                        # new 2026-12-10 r2
    │   ├── <id:api>.yaml
    │   └── <id:github>.yaml
    ├── workers/
    │   └── <id:review>.yaml
    └── generated/                        # new 2026-12-11 r7 (00 §19.5): runtime manifests written by the Runtime Adapter (ADR-002, 06)
```

Rules:

* **One object per file**, file name `<kind-plural-lowercase>/<object-id>.yaml` (the
  ObjectCodec's `Path`, §10.1; *revised 2026-12-11 r7:* the id, not the name, `00` §19.6 Q-47).
  Since the id never changes, the path is a stable identity across renames; git history of a file is the object's change history (FR-033
  created-by/updated-by derivable). The path is the same for every storage backend, so a
  backend migration rewrites file contents, not paths.
* With the `configmap` backend each file is **one ConfigMap** in the envelope of §2.0 and
  contains only `apiVersion: v1`, `kind: ConfigMap`, `metadata` (`name`, `namespace`,
  `labels`, `annotations`; never `uid`/`resourceVersion`/`managedFields`/`finalizers`) and
  `data` with the single key `spec.yaml`. **Never status** (DM-INV-31).
* Canonical serialisation: envelope keys in the order of §2.0; inside `spec.yaml` keys in Go
  struct order, 2-space indent, block-style strings for `text`; `spec.yaml` is written as a
  YAML block scalar (`|`), so diffs are line-based, minimal and review-friendly.
* **Console objects and their generated manifests** (*rewritten 2026-12-11 r7, `00` §19.5,
  A-28; ADR-001, ADR-002*): besides the console objects, the console commits the manifests of the
  runtime objects the Runtime Adapter generates for them (kagent, agentgateway, ingress/DNS,
  ExternalSecret, PushSecret, the Inbound Auth Proxy routing table; `06`) under `generated/`, in
  the same commit as the console-object change. Never status, never secret values. *(Supersedes
  Issues I-2.)* On start-up the console regenerates all generated manifests and commits any
  difference (Design default (r7, not a product-owner decision), `02` Q-56, FR-139; §8.3 verb `regenerate`).
* Directory order carries no semantics. *(ArgoCD sync-wave annotations per kind: Withdrawn
  (2026-12-11 r7: A-28) — they only reduced transient `ReferenceNotFound` conditions.)*
* ArgoCD Application (rendered by the Helm chart, not stored here): source = repo + path,
  destination namespace the console namespace (generated runtime manifests name their own
  namespace: the runtime namespace or the console namespace, `00` §19.5),
  `syncPolicy.automated: {prune: true, selfHeal: true}`. *(Status namespace `adc-status`:
  Withdrawn (2026-12-11 r7: A-28).)*
* **Saving** (*new 2026-12-11 r7, A-31*): the commit of a mutation is made on a branch created
  from the commit hash the console read when the page loaded, then merged; a merge conflict
  fails the save (DM-INV-26, `02` FR-034). After a merge without conflict the console re-runs
  its normal save validation (§9 step 1) on the merged result; if it fails, the merge is not
  pushed and the save fails naming the violated rule, the change commit and the commit it
  attempted to merge into (Design default (r7, not a product-owner decision), `04` D-Q-47).

### 8.2 Bootstrap

On first start against an empty path, the console commits `console/README.md` and the empty
kind directories (with `.gitkeep`), commit message `init console repository by <subject>`
(UC-1 step 3).

### 8.3 Commit message format

One commit per user mutation (FR-131), covering all files of that mutation, including the
generated runtime manifests that change with it (*revised 2026-12-11 r7, `00` §19.5*). *(The former two-file
commit "Credential creation + Endpoint creation with a console-generated secret/token" is
**withdrawn** (2026-12-10 r6: no inline Credential creation, `00` §18.7); a Credential and the
Endpoint that uses it are created by two separate mutations and commits.)*

```
<verb> <kind>/<name>[, <kind>/<name>…] by <idp-subject>

<optional human summary, e.g. "flags: adminConnect false→true"; "models: +beta"; "endpoints: +api">

Console-Actor: <idp-subject>
Console-Change-Id: <uuidv7 per mutation>
Console-Action: create|update|delete|write-value|set-flags|regenerate
Console-Trace-Id: <W3C trace id of the API request>
```

* `<verb>` ∈ `create`, `update`, `delete`, `write-value` (value typed or generated on an existing
  Credential: `valueVersion` bump), `set-flags` (only flags changed). *Added 2026-12-10 (`07`
  I-43):* `write-value`. A Credential **create** that carries a value stays `create`.
  `Console-Action` always equals `<verb>`. *New 2026-12-11 r7 (Design default (r7, not a product-owner decision), `02` Q-56):*
  `regenerate` — the start-up commit of regenerated manifests (no console object changes);
  subject `regenerate generated manifests by console`, `Console-Actor: console`. In subjects,
  `<name>` is the object's current name (a rename is an `update`). *Withdrawn (2026-12-11 r7: not requested):* verb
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
   `models` values and Endpoints against the new base URLs and fails the upgrade, naming the
   blocking objects, if one would become invalid (DM-INV-41, A-42, `00` §19.6 Q-51).
3. **Console controller** re-check, status ConfigMaps and finalizer: **Withdrawn (2026-12-11
   r7: A-28).** The Runtime Adapter generates runtime manifests on save (ADR-002); out-of-band
   manifests are read from git with the configured defaults (DM-Q-23).

*(Withdrawn 2026-12-11 r7: not requested — git-server branch protection (A-33), admission
policy and optional validating webhook (§2.5).)*

---

## 10. Versioning, storage backends and migration

### 10.1 StorageBackend / ObjectCodec (Go, logical model ⇄ storage)

The console core (API, PolicyEngine, Prompt Renderer, Runtime Adapter input) uses
only the logical types of §3. Everything storage-specific sits behind these interfaces
(proposed; `04` owns the component wiring and may refine signatures):

```go
// Object is any logical console object (Worker, Model, ...): TypeMeta carries the console
// kind and schema version; Spec is the §3 type (Status withdrawn 2026-12-11 r7: A-28).
type Object interface {
    GetKind() Kind; GetID() string; GetName() string; GetSchemaVersion() string
    GetAnnotations() map[string]string
    SpecAny() any
}

// ObjectCodec converts between the logical object and its stored representation.
// One codec per backend; it is pure (no I/O) and is used for git files.
type ObjectCodec interface {
    // Path of the git file for (kind, id), identical for all backends (§8.1; revised r7, Q-47).
    Path(kind Kind, id string) string
    // Encode returns the canonical manifest bytes to commit (never status).
    Encode(obj Object) ([]byte, error)
    // Decode parses a git file into a logical object, applying schema defaults; it returns
    // EnvelopeError / SchemaError for invalid input.
    Decode(manifest []byte) (Object, error)
    // DecodeLive — Withdrawn (2026-12-11 r7: A-28; the console reads no live objects).
    // Schema returns the JSON Schema (with CEL rules) for a kind and schema version.
    Schema(kind Kind, schemaVersion string) (*jsonschema.Schema, error)
    // SupportedSchemaVersions lists readable versions; the last one is written.
    SupportedSchemaVersions(kind Kind) []string
}

// StatusStore — Withdrawn (2026-12-11 r7: A-28).

type BackendCapabilities struct {
    ServerSideSchemaValidation bool // CRD/kro/XRD: true; configmap: false
    PerKindRBAC                bool
    ComposesRuntimeObjects     bool // kro/crossplane: compositions produce runtime objects
}

// StorageBackend bundles the codec with the backend's capabilities.
type StorageBackend interface {
    Name() string                                  // "configmap" | "crd" | "kro" | "crossplane"
    Codec() ObjectCodec
    // Get, List, Watch (informer-backed live reads) and Status() — Withdrawn (2026-12-11 r7:
    // A-28; the console reads objects only from git).
    Capabilities() BackendCapabilities
    // Cluster objects this backend needs (e.g. CRDs, RGDs, XRDs)
    // — rendered by Helm; listed here so the backend declares what it needs.
    RequiredClusterObjects() []schema.GroupVersionKind
}
```

The **GitOps writer** (`04` C4) is backend-independent: it calls `Codec().Encode` and
`Codec().Path`, commits, and never writes status. *(Controller reads through the backend and
status writes: Withdrawn (2026-12-11 r7: A-28).)* When `Capabilities().ComposesRuntimeObjects` is true,
the Runtime Adapter skips the per-object mappings that the compositions own (ADR-001 table)
and only performs the cross-object steps.

| Backend | Codec output per file | Notes |
|---|---|---|
| `configmap` (MVP) | ConfigMap envelope (§2.0) | validation in the console API (§2.5) |
| `crd` | `apiVersion: console.adc.dev/<v>`, `kind: <Kind>`, `metadata` (name = object id, label `console.adc.dev/name` = console name), `spec` = same YAML as `spec.yaml` | CRDs generated from the same Go types; CEL markers become `x-kubernetes-validations` |
| `kro` | instance of the RGD-generated API for the kind (spec = same YAML) | unverified (`06` GAP-31) |
| `crossplane` | XR of the kind's XRD (spec = same YAML) | unverified (`06` GAP-31) |

*(StatusStore column: Withdrawn (2026-12-11 r7: A-28).)*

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
storage object (`06` §1.3); renaming regenerates them (Q-47). *(Withdrawn (2026-12-11 r7: not requested) — the step-by-step
migration design (dual-read backend, "Switch storage to CRD" commit, finalizer hand-over,
composition adoption). kro / Crossplane are unverified (`06` GAP-31); the migration is designed
when a switch is decided.)*

### 10.4 Runtime-side versioning

* **Runtime output versioning:** generated runtime manifests carry
  `console.adc.dev/adapter-version`. *(Revised 2026-12-11 r7, `00` §19.5: generated manifests are
  in git, so the former "controller regenerates all runtime objects without a git change" is
  withdrawn. Manifests already in git are regenerated on console start-up and any difference is
  committed — a Helm upgrade restarts the console, so Helm values changes are covered; out-of-band
  git edits are covered at the next restart (Design default (r7, not a product-owner decision), `02` Q-56, FR-139).)* *(Admin-action gate for mapping changes that recreate Runtime Agents: Withdrawn
  (2026-12-11 r7: not requested).)* (Changing the single harness image in the Helm values changes the Harness object,
  not the Agents' immutable `harnessRef`, `06` §3.6.)
* **Runtime API version changes** (e.g. kagent moving beyond `v1alpha3`) affect only the
  adapter (NFR-011); the console kinds do not change.
* **Connector templates** — Withdrawn (2026-12-10 r2: no Connector catalog, `00` §14.2).

---

## 11. Assumptions and open questions

| ID | Topic | Proposal / question |
|---|---|---|
| DM-Q-1 | Git-side protection | **Withdrawn (2026-12-11 r7: not requested)** — A-33: what is done to the GitOps repo outside the console is not the console's concern. |
| DM-Q-2 | Namespaces | **Decided 2026-12-11 r7** (`00` §19.5): no split. The runtime namespace is chosen by the installer in the Helm values; everything else — console-object ConfigMaps, console components, the Inbound Auth Proxy, agentgateway objects, Credential Secrets — is in **the console namespace**. An unmanaged Secret named by `secretRef` lives in its consumer's namespace (§2.3). Single target cluster. *(`adc-objects`, `adc-status`, `adc-system`, `adc-secrets`, `adc-egress` as separate namespaces: withdrawn.)* |
| DM-Q-3 | Credential types | Spec's proposed set (kebab-case) adopted; no separate `git-token` type. **Accepted 2026-12-11 r7** (A-31). `basic-auth` withdrawn r7 (Design default (r7, not a product-owner decision), DM-Q-24). |
| DM-Q-4 | Rule matching | Prefix (segment-wise) and Exact only; no glob/regex in v1alpha1 (Issues I-4; FR-090 updated). **Accepted 2026-12-11 r7** (A-31). *Revised 2026-12-12 round 8 (`00` §20.5):* **prefix only** — Exact withdrawn; segment-wise prefix kept (a prefix allows itself and anything below it). |
| DM-Q-5 | Max counts | **Withdrawn (2026-12-11 r7: not requested)** — no list counts or field lengths beyond Kubernetes validity (`00` §19.1). |
| DM-Q-6 | Rotation overlap | **Withdrawn (2026-12-11 r7: not requested)** — A-15. |
| DM-Q-7 | Branch prefix default | **Withdrawn (2026-12-10 r2: Workers do not get their own branches; no branch convention, `00` §14.2).** |
| DM-Q-8 | Clone directory | `/tmp/repos/<gitrepository-name>` default. Depends on the runtime's writable filesystem. *Decided 2026-12-12 r8 (`00` §20.9):* no per-object directory; the clone root is a values-file setting (`gitRepositories.cloneRoot`, proposed default `/tmp/repos`, writable in the harness image, SP-21) and each GitRepository goes into `<clone root>/<name>`. *2026-12-14 owner decision (`00` §24.2):* default `/data/adc/repos` (all of `/data` persists between turns; `/data/workspace` is kagent's). |
| DM-Q-9 | Profiles | **Withdrawn (2026-12-10 r2: no harness profiles or override; one harness set in the Helm values, `00` §14.5).** |
| DM-Q-10 | Audit annotations | **Withdrawn (2026-12-11 r7: not requested)** — A-29; annotations removed (§2.1). |
| DM-Q-11 | ConfigMap envelope keys | Name `<kind>.<name>` (*revised 2026-12-11 r7:* `<kind>.<id>`, plus label `console.adc.dev/id`, `00` §19.6 Q-47); annotations `console.adc.dev/kind`, `console.adc.dev/schema-version`; labels `console.adc.dev/managed`, `console.adc.dev/kind`, `console.adc.dev/name`; data key `spec.yaml` (§2.0). **Accepted 2026-12-11 r7** (A-31; group placeholder `console.adc.dev`). |
| DM-Q-12 | adminRelate on non-containers | **Closed 2026-12-10 r2** (`00` §14.6): the field is kept on Prompt and Credential, has no effect, and its checkbox is disabled. **Superseded 2026-12-12 r8** (`00` §20.1, §20.21): no object carries `adminRelate`; it is a flag on each relation (§1.3, §2.2, DM-INV-12). |
| DM-Q-13 | Reasoning effort values | **Resolved 2026-12-10 r3** (`00` §15.4); superseded r6 (`00` §18.1); **superseded 2026-12-11 r7** (`00` §19.4): no effort field; OpenAI `reasoningEffort` and Bedrock `additionalModelRequestFields` are model-specific fields from Helm (§3.2.1). |
| DM-Q-14 | Inline text under a Worker's adminRelate | **Closed 2026-12-10** (aligned with `02` FR-017/FR-018): inline text is part of the Worker's spec; its content is governed by the Worker's adminEdit, the chain composition (adding, removing, moving inline or `promptRef` items) by the Worker's adminRelate. The earlier proposal (inline items freely added/removed while the `promptRef` sequence is unchanged) is withdrawn. **Superseded 2026-12-12 r8** (`00` §20.1, §20.17): each inline item has its own `adminRelate`; a locked item's text cannot be edited and it cannot be removed by a user, but it can be moved (DM-INV-12, §6). |
| DM-Q-15 | Status location | **Withdrawn (2026-12-11 r7: A-28)** — the console keeps no status. |
| DM-Q-16 | Credential reveal copy | **Withdrawn (2026-12-11 r7: not requested)** — A-36: the console displays the value from the Credential's own Secret (§3.1, `06` §3.1.1). |
| DM-Q-17 | Webhook Endpoint settings (new r2) | **Accepted 2026-12-10 r6** (A-11): per-Endpoint signature settings with GitHub-compatible defaults (`X-Hub-Signature-256`, `sha256=`; create-time values from Helm `defaults.endpoint.webhook`), optional external-system configuration URL as reminder link, payload options (`includeHeaders` per DM-INV-42, `preamble`, `maxBodyBytes` ≤ 1 MiB). *(Delivery-id header withdrawn 2026-12-11 r7, A-21/A-40.)* *(Signature settings and `maxBodyBytes`: Withdrawn 2026-12-11 r7 — Standard Webhooks v1, `00` §19.6 Q-50; payload limits removed, `00` §19.6.)* |
| DM-Q-18 | Async results on webhook Endpoints (new r3) | **Decided 2026-12-10 r6** (`00` §18.4; A-03 accepted): webhooks are input-only and asynchronous; no result retrieval, no streaming, no task operations on `webhook` Endpoints. Callers that need results use an `open` or `bearer-token` Endpoint; a Worker may answer through its own logic (out of scope). |
| DM-Q-19 | Disabled Endpoint representation (new r2) | **Accepted 2026-12-10 r6** (A-11): a UI badge "Disabled". *(The `Ready` / `Enabled=False, Disabled` status part: Withdrawn (2026-12-11 r7: A-28).)* |
| DM-Q-20 | GitRepository default branch (new r2) | **Accepted 2026-12-11 r7** (A-27, `00` §19.3): the clone instructions use the remote's advertised default branch (`origin/HEAD`); no branch field. |
| DM-Q-21 | Endpoint name and defaults (new r2) | **Accepted 2026-12-10 r6** (A-11) and **re-based on `00` §18.6:** name ≤ 63, reserved names (DM-INV-39); side flags on create and permission defaults are Helm `defaults.endpoint.*` (chart: `internal` only; adminEdit → admin-only creation), with no Endpoint-specific rule. |
| DM-Q-22 | Models list vs existing Models (new r6) | **Decided 2026-12-11 r7** (A-42, `00` §19.4): a Helm upgrade fails if it would remove a model id, a field or a field value still used by a Model (pre-upgrade hook, §3.2.1). |
| DM-Q-23 | Missing flags in out-of-band manifests (new r6) | **Accepted 2026-12-11 r7** (A-43): read with the currently configured kind default. *(Reporting `Valid=True, PermissionsDefaulted`: Withdrawn (2026-12-11 r7: A-28).)* |
| DM-Q-24 | `secretRef` with `encoding: basic` (new r7) | **Closed 2026-12-11 r7 — Design default (r7, not a product-owner decision):** a Kubernetes Secret named by name + key holds the value exactly as it is to be injected (already encoded, if needed); a Credential value is likewise injected as stored. `encoding`, `basicUsername` and the `basic-auth` type are withdrawn (§2.3, §3.1, §3.3, DM-INV-14). |
| DM-Q-25 | TLS to private origins (new r7) | **Closed 2026-12-11 r7** (`00` §19.6): out of scope; origins are verified with the trusted CA roots in the container. |
| DM-Q-26 | System-prompt chain separator (new r7) | **Closed 2026-12-11 r7** (`00` §19.6 Q-48): a newline after each chain item (§4). |

---

## 12. Issues found (contradictions among input documents)

Resolved by precedence 00-inputs > 02-spec > 03-ADRs (and research files as verified runtime
facts) unless the higher document explicitly delegates the decision.

| ID | Contradiction | Resolution in this document | Status |
|---|---|---|---|
| I-1 | *(Superseded 2026-12-10: ADR-006 rewritten — the console does not invoke agents; identity forwarding moved to the Inbound Auth Proxy, `06` §6.)* **ADR-006 vs research/kagent.md §6:** ADR-006 said the console calls kagent "with the acting user identity (`X-User-Id`) using kagent `trusted-proxy` mode". Research: in `trusted-proxy` mode `X-User-Id` is **ignored**; identity comes from an (unverified-signature) JWT forwarded by a proxy, `userIdClaim` default `sub`. | The Inbound Auth Proxy forwards a JWT whose `sub` is `endpoint:<endpoint-name>` (*revised 2026-12-10 r2*; formerly `webhook:<connection>`). The exact header used by trusted-proxy mode is not in the research → verification item. | RESOLVED — header verification tracked as `06` GAP-18 / V-9. |
| I-2 | **02-spec FR-074 ("all in one GitOps commit"), UC-13 ("removes the Worker's manifests and its Runtime Agents' manifests in one commit"), FR-136/Q-15 (proposed: Runtime-Adapter output committed with console objects) vs ADR-001 ("git contains only console kinds, never kagent or agentgateway kinds") and ADR-002 (in-cluster adapter).** | FR-136 explicitly delegates layout to the architecture documents and its "both committed" is only a proposal (Q-15), so ADR-001 applies: git holds only console kinds; runtime objects are derived in-cluster. FR-074's one-commit property holds trivially (a Worker change is one file). This also fits inputs §6: generated runtime objects are reproducible derived state, not stored data. | RESOLVED — `02` FR-074, FR-136, UC-13, Q-15 reworded to "git holds console kinds only". *Superseded 2026-12-11 r7 (`00` §19.5, A-28):* the generated runtime manifests are committed with the console objects (ADR-001, ADR-002, §8.1). |
| I-3 | **ADR-003 ("agents reach external origins only through agentgateway") vs FR-053 (inference credential injected "by the runtime/gateway") and the research** (kagent ModelConfig injects the inference key itself). | Inference traffic is runtime-managed (kagent injects the key; the agent never sees it), satisfying FR-053; "only through agentgateway" applies to Connection/GitRepository egress. *(The 2026-12-10 per-Model LLM route that reversed this is withdrawn r3, ADR-003/ADR-008; its "documented future option" status is withdrawn too, 2026-12-10 r6, `00` §18.2.)* | RESOLVED — ADR-003 revised r2–r5 (inference runtime-managed again). |
| I-4 | **02-spec FR-090 path pattern "prefix or glob (proposed)"** vs what the egress path can express (Gateway API path matches are Exact/PathPrefix/RegularExpression; prefix stripping per Connection only works for Exact/PathPrefix). | v1alpha1 supports `Prefix` (segment-wise) and `Exact` only. Glob is deferred (additive enum value later). | RESOLVED — FR-090 now says "prefix or exact match (proposed; glob/regex deferred, DM-Q-4)". *Revised 2026-12-12 round 8 (`00` §20.5): prefix only; `pathMatch` withdrawn.* |
| I-5 | **Credential type names:** 02-spec FR-040 proposes `api-key`, `bearer-token`, `basic-auth`, `webhook-shared-secret`, `generic`; the task brief for this document listed camelCase names and a `gitToken` type. | Spec (higher precedence) adopted verbatim; git tokens are `bearer-token` with binding `encoding: basic`. *Superseded 2026-12-11 r7 (I-40):* `basic-auth` and `encoding` withdrawn; values injected as stored. | RESOLVED — no change needed (spec names adopted). |
| I-6 | **00-inputs §2** says a Worker "encapsulates the kagent Agent object and defaults for kagent AgentTemplates and Harnesses" vs **NFR-010** (no runtime-specific fields in the console model). | Not a true conflict. *Revised 2026-12-10 r2:* the Worker no longer carries any runtime profile name (`harnessProfile`/`templateProfile` withdrawn, `00` §14.5); harness and default AgentTemplate are installation-wide Helm settings mapped by the adapter. *Restated 2026-12-16 (`00` §34 item 1):* NFR-010 now says the console hides kagent: the Worker is the console's object for what kagent runs as an Agent, and console objects do not expose kagent objects (Agent, Harness, AgentTemplate, ModelConfig, EgressPolicy, ...); only the kagent-specific reconciling part (the Runtime Adapter) maps a Worker to them (NFR-011). | RESOLVED — no conflict. |
| I-7 | **Branch naming:** inputs §9 `kagent/<agent-name>/...`; FR-113 `kagent/<worker-name>/`; Q-14 adds `<model-name>/`. | **Withdrawn (2026-12-10 r2: Workers do not get their own branches; the branch idea in inputs §9 is a note for a future Connection, not a system requirement, `00` §14.2).** Only the admin reminder of `00` §13.9 remains (FR-113). | WITHDRAWN |
| I-8 | **FR-093** rejects Workers selecting overlapping Connections with different Credentials "as ambiguous". With the per-Connection gateway path scheme chosen in `06` §2.3 the agent addresses each Connection explicitly, so no runtime ambiguity exists. | DM-INV-18 implemented as specified (spec precedence); recommend relaxing FR-093 to a warning. | RESOLVED (proposed default) — keep rejection: `02` Q-27 marks A-17 accepted r6; `00` §18.10 names only A-01…A-13, so the confirmation is bundled in `09` A-47. DM-INV-18 stays as specified. *Superseded 2026-12-11 r7:* A-17 rejected; DM-INV-18 withdrawn. |
| I-9 | **UC-2 step 5** said the console commits "e.g. an ExternalSecret manifest" to git; **ADR-005/ADR-001**: git holds the Credential object (reference; a ConfigMap since 2026-12-10), ExternalSecrets are generated by the adapter. | UC-2's "e.g." and FR-132 "or equivalent" allow it: the committed reference is the Credential manifest. No ExternalSecret in git. | RESOLVED — UC-2 step 5, FR-041, FR-132 now say "the Credential manifest". |
| I-10 | **Webhook ID** "either the Worker/agent name" (inputs §5) — could mean Worker or Runtime Agent name. | **Withdrawn (2026-12-10 r2: the Webhook ID is replaced by the Endpoint name; the Runtime Agent is named in the path, `00` §14.1, §15.1).** | WITHDRAWN |

Further issues raised against this document and handled in the consistency pass:

| ID | Issue | Status |
|---|---|---|
| I-11 | Helm keys `connectors.disabled/extra` and `egress.allowInsecureTLS` differed from the `04` §9.1 schema (`07` I-10). | RESOLVED for `runtime.egressGateway.allowInsecureTLS`. The catalog keys are **withdrawn (2026-12-10 r2: no Connector catalog, §3.7)**. |
| I-12 | DM-INV-05 claimed a check "on Model create" although a new Model cannot collide (`08` I-4, `07` I-28). | RESOLVED — DM-INV-05 and FR-072 reworded. |
| I-13 | Lifecycle table lacked `Deleting`/`Unknown` used by `04` (`07` I-29) and a sync timeout (`08` I-6). | RESOLVED — §2.4 table extended (proposed, Q-16). *Superseded 2026-12-11 r7:* §2.4 withdrawn (A-28). |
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
| I-36 | **Credential slots** (`00` §19.2): `credentialRef` or `secretRef {name, key}` on Model, egress bindings (Connection, GitRepository) and Endpoint; Credential reduced to console-managed values (`source.type: existing`, `properties`, `version`, DM-INV-32 withdrawn); value text field + Generate; display by anyone permitted to set it; deleting deletes the value. | RESOLVED — §2.3, §3.1, §3.2, §3.3, §3.8, §6, DM-INV-06/09/14/24/33/34/35; DM-Q-24 closed r7 (I-40). |
| I-37 | **Model** (`00` §19.3 A-30, A-42; §19.4): providers `anthropic`/`bedrock`/`openai`; required `baseUrl` and credential; `fields` from Helm `models.providers.<provider>.{models, fields[]}`; Helm pre-upgrade hook; the Model's `baseUrl` shown on the Worker (*revised 2026-12-11 r7:* taken from the Model object, not from Worker status, I-39). `effort`, `maxTokens`, `parameters`, `endpoint`, `unappliedSettings`, `SettingsApplied`, `models.available[]`, `defaults.model.effort` withdrawn. | RESOLVED — §3.2, §3.2.1, §3.6, §5, DM-INV-41, DM-Q-13, DM-Q-22. Bedrock endpoint/credential mapping unknown (`06` GAP-39). `02`/`04`/`08` to be aligned by their owners. |
| I-38 | **A-41, A-43** accepted: webhook A2A bodies wrapped (DM-INV-36); missing flags defaulted (DM-Q-23). | RESOLVED. |
| I-39 | **Git-only console, edit conflicts, namespaces** (`00` §19.5): A-28 rejected — status ConfigMaps, `<Kind>Status` types, conditions, lifecycle states, change-id annotation, sync waves, controller re-checks, `StatusStore` and live reads withdrawn; generated runtime manifests committed under `generated/`. A-31 — edit conflicts by git branch-and-merge (DM-INV-26); layout, commit format, Credential types, Prefix/Exact and envelope keys accepted (DM-Q-3, DM-Q-4, DM-Q-11); max counts and reveal copy already withdrawn (DM-Q-5, DM-Q-16). Namespaces — the runtime namespace from the Helm values and **the console namespace** for everything else (DM-Q-2, §1.1, §2.3). | RESOLVED — §1.1, §2.0–§2.5, §3, §5, §7, §8, §9, §10, §11. `04`/`06`/`07`/`08` to be aligned by their owners. |

Issues from the 2026-12-11 decisions, round 7 third answer set (`00` §19.6):

| ID | Issue | Status |
|---|---|---|
| I-40 | **`00` §19.6 answers and design defaults:** stable hidden id per object for ConfigMap names, file paths and relations, renaming allowed (Q-47; §2.0, §2.1, §2.3, §8.1, DM-INV-43); objects in use cannot be deleted (Q-46, DM-INV-44); newline after each chain item (Q-48, §4); Standard Webhooks v1 signature, per-Endpoint signature settings withdrawn (Q-50, §3.8); base-URL and enum-value checks in the pre-upgrade hook (Q-51, I-38, §3.2.1); `required` and `commonFields` Model field definitions (Q-52, Q-53); DM-INV-35 withdrawn (Q-54); all payload limits removed (DM-INV-40); value Secret + PushSecret in git (D-Q-48, §3.1); Generate client-only (D-Q-43); DM-Q-25 closed. Design defaults (r7, not product-owner decisions): values injected as stored, `encoding` / `basicUsername` / `basic-auth` withdrawn (DM-Q-24); Credentials always console-created (`02` Q-57); regeneration on start-up (`02` Q-56, §8.1, §8.3, §10.4); validation after a clean merge (`04` D-Q-47, §8.1). | RESOLVED here. `04`/`06`/`07`/`08` aligned in the same pass. |
