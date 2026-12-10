# 02 — Functional Specification: Agent Developer Console

Status: draft for review. Authoritative inputs: `00-inputs.md`. Terminology: `01-glossary.md`.

Conventions:

* Console terms (Worker, Model, Connection, GitRepository, Prompt, Credential, admin, user,
  adminEdit, adminConnect, adminRelate, secret/ESO) are used exactly as defined in the glossary.
* **"(proposed)"** marks a detail the inputs do not decide. Every proposed detail is listed
  in §10 "Assumptions and Open Questions" with an ID (Q-n) and must be confirmed before it is
  treated as a decision.
* Requirement keywords: **MUST**, **SHOULD**, **MAY**.
* Runtime-specific mapping (kagent, agentgateway) is out of scope for this document; it only
  states *what* the Runtime Adapter must achieve.

---

## 1. Purpose, scope and goals

### 1.1 Purpose

The developer console is a web UI plus API for creating and operating AI agents on an
agent runtime platform. Users work exclusively with console-owned objects (Worker, Model,
Connection, GitRepository, Prompt, Credential). A Runtime Adapter translates these objects
into the runtime's objects, so the console is **runtime neutral**. The initial and
MVP-only runtime is **kagent** on Kubernetes, supplemented by an **agentgateway** instance
for egress capabilities (path-level filtering, several Connections to the same origin
with different Credentials per path, credential injection) and inbound traffic.

### 1.2 Scope

In scope:

* Console UI and API for CRUD of Worker, Model, Connection, GitRepository, Prompt, Credential.
* Two-role security model (admin, user) and three per-resource permission flags.
* Connector catalog of pre-made Connection templates (§9 of inputs).
* Worker fan-out into one Runtime Agent per selected Model; invocation in sync, async and
  sync-streaming modes; inbound triggering via webhooks on Connections.
* Persistence exclusively in the GitOps repo (synced by ArgoCD), the Helm values file, and
  secret/ESO.
* Built-in, correlated observability (logs → Loki, metrics → Thanos, traces → Tempo).
* Helm-based installation and configuration.

Out of scope (provided by the platform, not built here): kagent, agentgateway, the
Kubernetes cluster, ArgoCD, ESO, the secret provider, the identity provider, and the
telemetry backends.

### 1.3 Goals

* G-1 A developer can go from nothing to an invocable agent using only console objects, without
  knowing runtime internals.
* G-2 Admins keep control of costly or sensitive resources (Models, Connections, Credentials)
  via permission flags, while developers self-serve Workers and Prompts.
* G-3 Every change is declarative, versioned in git with the acting user's identity, and applied
  by ArgoCD.
* G-4 Secrets never reach git and are never shown to someone not permitted to see them.
* G-5 Agents have least-privilege, deny-by-default egress.
* G-6 Every invocation is traceable end to end (console → Runtime Agent → gateway → external system).
* G-7 The object model and UI contain nothing runtime specific, so another runtime can be added
  by writing a new Runtime Adapter.

### 1.4 Non-goals

* Building or modifying kagent, agentgateway, ESO, ArgoCD or the cluster.
* Fine-grained RBAC beyond the two roles and three flags (no per-user ownership, teams or
  per-namespace tenancy in the MVP).
* Multiple runtimes in the MVP (neutrality is a design constraint, not an MVP deliverable).
* Storing secrets anywhere other than secret/ESO; a console-owned database.
* Enforcing the CI/CD read-only vs. trigger distinction (explicitly not enforced for now).

### 1.5 MVP vs later

| Capability | MVP | Later |
|---|---|---|
| Worker/Model/Connection/GitRepository/Prompt/Credential CRUD | Yes | — |
| Roles admin/user, flags adminEdit/adminConnect/adminRelate | Yes | Finer RBAC (not planned) |
| Invocation modes sync, async, sync-streaming | Yes | — |
| Inbound webhook with console-generated shared secret | Yes | — |
| Internal inbound auth: Keycloak/OIDC JWT; no-auth with hard-coded identity | No | Yes |
| Outbound calls as API calls through Connections | Yes | — |
| MCP servers (per supported pre-made Connection) | No | Gradual migration from API calls to MCP |
| Skills (from S3/OCI, zip file) | No | Yes |
| GitRepository via clone instructions in the system prompt | Yes | — |
| kagent workspaces for GitRepositories | No | When multi-repo workspaces are released (kagent 1.2) |
| CSI volumes | No | When available |
| Connector catalog (§4.11) | Yes (MVP targets listed) | More connectors/variants |
| Observability to Loki/Thanos/Tempo | Yes, from the start | Production-grade collector topology |

---

## 2. Personas

| Persona | Role | Goals | Typical actions |
|---|---|---|---|
| **Platform admin** | admin | Install and operate the console; control cost and access; manage secrets and external access. | Helm install; create Credentials, Models, Connections, GitRepositories; set permission flags; rotate Credentials; review audit/telemetry. |
| **Developer** | user | Build and iterate on agents quickly. | Create Prompts and Workers; select Models/Connections/GitRepositories; invoke Runtime Agents; read traces/logs; manage user-managed Credentials. |
| **Product owner (PO)** | user | Define agent behaviour and reuse good prompts; try agents. | Write and refine Prompts; invoke Runtime Agents; review results. |
| **External system** | (none; authenticated by shared secret) | Trigger a Worker on events. | Send webhook requests to a Connection's webhook endpoint. |

admin ⊇ user: an admin can do everything a user can.

---

## 3. Use cases

Notation: "the console" means UI and API alike; every UI action has an API equivalent.
Common postcondition for every successful mutation (abbreviated **[GitOps]**): the change is
committed to the GitOps repo with the acting user's IdP subject in the commit message, an
audit entry is written, ArgoCD syncs it, and the object's status reflects sync/reconcile state
(FR-134, §8).

### UC-1 Admin bootstraps the console via Helm

* **Actor:** admin (platform operator).
* **Preconditions:** Kubernetes cluster with kagent, agentgateway, ArgoCD and ESO installed;
  an empty or existing GitOps repo; an IdP; telemetry backends reachable; secrets required by the
  console (target-cluster credential, GitOps git credential, cloud credentials, IdP client
  secret) already exist in secret/ESO.
* **Main flow:**
  1. Admin writes a Helm values file (§4.13): target cluster API endpoint and credential reference,
     GitOps repo URL and git credential ExternalSecret, cloud credential ExternalSecret, internal
     and external endpoint URLs (including path), default Webhook ID, ingress settings, IdP
     settings and admin group mapping (proposed), telemetry endpoints.
  2. Admin runs `helm install`.
  3. The console starts, validates configuration, verifies access to the cluster, the GitOps repo
     and the secret/ESO store, and initialises the GitOps repo layout if empty (proposed).
  4. Admin opens the console URL and authenticates; the console recognises the admin role.
* **Alternate / error flows:**
  * 3a. A referenced secret is missing or invalid → the console reports a readiness failure with
    the missing reference name (never its value) and does not serve mutations.
  * 3b. GitOps repo unreachable or not writable **at startup** → readiness failure; read-only
    degraded mode is not offered at startup in the MVP (proposed). If the GitOps repo or ArgoCD
    becomes unavailable **after** startup, reads continue from the last loaded state, mutations
    fail with `503` while the repo is unreachable, and objects stay `Committed` while ArgoCD is
    unavailable (proposed; detailed in `04` §6.4).
  * 4a. Authenticated person not in the admin group → logged in as user.
* **Postconditions:** console reachable through the configured ingress; health and telemetry
  visible; no console objects exist yet (or existing ones are loaded from the GitOps repo).

### UC-2 Admin creates a Credential

* **Actor:** admin.
* **Preconditions:** admin authenticated; secret/ESO store configured.
* **Main flow:**
  1. Admin opens Credentials → New.
  2. Enters name, description, type (proposed: `api-key`, `bearer-token`, `basic-auth`,
     `webhook-shared-secret`, `generic`), and the value source: either enter a value (console
     writes it to secret/ESO) or reference an existing secret/ESO entry (proposed, Q-6).
  3. Permission checkboxes default to adminEdit set (kind default), adminConnect and adminRelate
     unset; admin may change them.
  4. Admin saves.
  5. The console stores the value in secret/ESO and commits only the reference (the Credential
     manifest, which names the secret/ESO store and key; ADR-005) to the GitOps repo.
* **Alternate / error flows:**
  * 2a. Name invalid or already used → inline validation error.
  * 5a. Writing to secret/ESO fails → nothing is committed; error shown; no partial state.
  * 5b. Referenced external entry does not resolve after sync → status `Error` with ESO's message.
  * 5c. The value was written but the commit fails → the console deletes the newly written value
    (compensation) so no orphan value remains; error shown (proposed).
* **Postconditions:** **[GitOps]**; Credential visible to all users as metadata; value visible
  only to admins (adminEdit set).

### UC-3 Admin creates a Model (and marks adminConnect)

* **Actor:** admin.
* **Preconditions:** an inference Credential exists.
* **Main flow:**
  1. Admin opens Models → New.
  2. Enters name (e.g., `fable`), inference endpoint URL, model id (e.g., `claude-fable-5-2`),
     reasoning level, token limit, and selects the inference Credential.
  3. Checkbox adminEdit is pre-set (kind default); admin additionally ticks **Admin connect**.
  4. Admin saves; the console validates and commits.
* **Alternate / error flows:**
  * 2a. Name longer than the Model name limit (FR-030) → error explaining the `<worker>-<model>`
    63-character constraint.
  * 2b. Selected Credential is adminConnect → allowed (admin).
  * 4a. Endpoint unreachable → saved anyway; status shows a warning from an optional
    connectivity probe (proposed).
* **Postconditions:** **[GitOps]**; Model appears in all users' Model pickers; for users it is
  greyed out (adminConnect) with a tooltip "Only an admin can attach this Model".

### UC-4 Admin creates a Connection from a Connector template (incl. webhook)

* **Actor:** admin.
* **Preconditions:** required Credentials exist (or will be created inline, proposed).
* **Main flow:**
  1. Admin opens Connections → New → chooses a Connector from the catalog (e.g., "CI/CD —
     GitHub Actions").
  2. The form is pre-filled from the template: origin, allowed path/method rules, Credential
     binding slots. Admin fills template parameters (e.g., organisation, repository) and binds
     Credentials to path rules.
  3. Admin enables **Inbound webhook**: enters the optional "URL to config on the other end"
     and chooses the Webhook ID mode (per-Worker name, or the Helm default Webhook ID).
  4. On save, the console generates a random shared secret, stores it in secret/ESO as a new
     Credential (type `webhook-shared-secret`, adminEdit set (proposed; Q-26)), and links it to the Connection.
  5. The console displays the resulting webhook URL(s) and offers the admin a one-time reveal of
     the shared secret (and later reveals, since admin may always see values) to configure the
     external system.
* **Alternate / error flows:**
  * 2a. A path rule is malformed or overlaps another rule with a different Credential binding in
    an ambiguous way → validation error naming the rules.
  * 2b. No egress rules and no webhook → validation error "Connection has no effect" (proposed).
  * 4a. Secret generation/storage fails → nothing committed.
* **Postconditions:** **[GitOps]**; Connection visible to users; attachable by users unless
  adminConnect set; the external system can be configured with the URL and secret.

### UC-5 Admin creates a GitRepository

* **Actor:** admin.
* **Preconditions:** git provider Credential exists.
* **Main flow:**
  1. Admin opens GitRepositories → New → chooses a Git provider Connector variant (r/o API,
     r/o git, r/w git on own branch).
  2. Enters name, remote URL (MVP target: GitHub), default branch, access mode, and binds the
     Credential. Egress rules are derived from the variant.
  3. Saves.
* **Alternate / error flows:**
  * 2a. Remote URL does not match the provider origin → validation error.
  * 2b. r/w mode chosen with a Credential that lacks push rights → detected only at runtime;
    status warning if an optional probe fails (proposed).
* **Postconditions:** **[GitOps]**; GitRepository selectable on Workers.

### UC-6 User creates a Prompt

* **Actor:** user.
* **Preconditions:** authenticated.
* **Main flow:**
  1. User opens Prompts → New, enters name, description and text (Markdown/plain text).
  2. Permission checkboxes are shown unset and greyed out.
  3. User saves.
* **Alternate / error flows:**
  * 1a. Text exceeds the size limit (proposed 64 KiB) → validation error.
  * 3a. Name taken → error.
* **Postconditions:** **[GitOps]**; Prompt available in every user's Prompt picker.

### UC-7 User creates a Worker

* **Actor:** user.
* **Preconditions:** at least the Prompts/Models/Connections/GitRepositories to be used exist.
* **Main flow:**
  1. User opens Workers → New and enters a name.
  2. Builds the system prompt chain: adds Prompt references and inline-text segments, reorders
     them by drag-and-drop; the live preview shows the rendered system prompt.
  3. Selects Connections (outbound and/or inbound); adminConnect Connections are greyed out.
  4. Selects GitRepositories; adminConnect ones are greyed out.
  5. Selects Models, e.g., `haiku-low` and `haiku-high`; `fable` is greyed out. The form lists
     the Runtime Agents that will be created: `<name>-haiku-low`, `<name>-haiku-high`.
  6. Chooses invocation mode (sync, async, sync-streaming).
  7. Saves.
* **Alternate / error flows:**
  * 5a. A derived Runtime Agent name exceeds 63 characters or collides with an existing Runtime
    Agent name → validation error (FR-030, FR-072).
  * 7a. A selected resource became adminConnect between loading and saving → save rejected with
    a message naming the resource.
  * 7b. A referenced resource was deleted concurrently → save rejected.
  * 7c. No Models → UC-8.
* **Postconditions:** **[GitOps]**; one Runtime Agent per Model is deployed; Worker status shows
  per-Runtime-Agent readiness.

### UC-8 User saves a Worker with no Models

* **Actor:** user.
* **Main flow:**
  1. During UC-7 or an edit, the Models list is empty when the user clicks Save.
  2. The console shows a warning: "No Models selected — this Worker will have no runnable
     agents." with Save anyway / Cancel.
  3. User confirms; the Worker is saved.
* **Alternate flow:** 2a. User cancels → returns to the form.
* **Postconditions:** **[GitOps]**; Worker exists with zero Runtime Agents; invocation panel and
  webhook endpoints for it are disabled with the same explanation; existing Runtime Agents (when
  Models were removed by an edit) are removed.

### UC-9 User invokes a Runtime Agent (sync / async / sync-streaming)

* **Actor:** user.
* **Preconditions:** Worker has at least one Runtime Agent in `Ready` state.
* **Main flow:**
  1. User opens the Worker → Invoke panel and selects a Runtime Agent (one per Model).
  2. Enters a message and sends.
  3. By the Worker's invocation mode:
     * **sync:** the panel shows a spinner; the complete answer is displayed when it arrives.
     * **sync-streaming:** "thinking"/progress events and answer tokens are rendered
       incrementally; the user can cancel (proposed).
     * **async:** the console returns an invocation ID immediately; the panel shows status
       (`Submitted` → `Running` → `Succeeded`/`Failed`) and the result when done.
  4. The panel shows the trace ID with links to the trace, logs and metrics (UC-15).
* **Alternate / error flows:**
  * 1a. Runtime Agent not ready → invoke disabled with the status reason.
  * 3a. Timeout (proposed default 300 s for sync, configurable) → error with trace link.
  * 3b. Runtime Agent error / egress denied → error message and trace link; the denied
    destination is visible in the trace/logs.
  * 3c. Streaming connection dropped → panel offers to view the result asynchronously if the
    runtime continues the task (proposed).
* **Postconditions:** invocation audited (who, which Runtime Agent, when, outcome); telemetry
  emitted. Invocation results are not stored in git (proposed, Q-17).

### UC-10 External system triggers a Worker via webhook

* **Actor:** external system (e.g., GitHub).
* **Preconditions:** a Connection with inbound webhook is selected on the Worker; the Worker has
  at least one Runtime Agent; the external system is configured with the webhook URL and the
  shared secret.
* **Main flow:**
  1. External system sends `POST <external-endpoint>/webhooks/<connection>/<webhook-id>`
     (URL format proposed) with a signature/secret derived from the shared secret.
  2. Ingress (cloud API gateway → agentgateway) routes the request to the webhook processor.
  3. The processor resolves the target Worker from the Webhook ID, verifies the shared secret,
     and starts an **async** invocation on the Worker's inbound Runtime Agent (proposed: the first
     Model in the Worker's Models list), passing the payload as the input message.
  4. Responds `202 Accepted` with an invocation ID.
* **Alternate / error flows:**
  * 3a. Unknown Webhook ID / Worker has no Runtime Agents → `404` (no information leakage; note
    that 404 vs 401 still reveals which Webhook IDs exist, Q-25).
  * 3b. Secret verification fails → `401`; counted in metrics; audited.
  * 3c. Payload exceeds size limit (proposed 1 MiB) → `413`.
  * 3d. Runtime Agent unavailable → `503`; external system may retry.
* **Postconditions:** invocation traced and audited with identity "webhook:<connection>".

### UC-11 Admin toggles permission flags

* **Actor:** admin.
* **Main flow:**
  1. Admin opens any resource; the "Admin edit / Admin connect / Admin relate" checkboxes next to
     Save are enabled for the admin.
  2. Admin toggles one or more flags and saves.
  3. The change is committed (commit message names the flag change).
* **Alternate flows:** 2a. Admin sets adminConnect on a resource already attached to Workers →
  existing attachments remain (the flag governs new attachments); the console informs the admin
  how many Workers currently use it (proposed).
* **Postconditions:** **[GitOps]**; new flag semantics apply immediately to all users' API and UI.

### UC-12 User attempts forbidden actions and is denied

* **Actor:** user.
* **Main flow (per case):**
  * a. **adminEdit:** user opens Model `haiku-low` → form is read-only; Save/Delete hidden or
    disabled with tooltip "Only an admin can edit this resource". A direct API update/delete
    returns `403` with a machine-readable reason `adminEdit`.
  * b. **adminConnect:** in the Worker form, Model `fable` is greyed out and not selectable. A
    direct API save that references it returns `403` reason `adminConnect`.
  * c. **adminRelate:** a Worker contains a Prompt with adminRelate set; the chain item shows a
    lock icon; remove/edit controls for it are disabled. An API save that removes it returns
    `403` reason `adminRelate`.
  * d. **Admin-only kind:** user opens Models/Connections/GitRepositories/Credentials → no "New"
    button; API create returns `403` reason `adminOnlyKind`.
  * e. **Flags:** user's checkboxes are greyed out; an API request changing flags returns `403`
    reason `flagsAdminOnly`.
  * f. **Credential value:** user requests the value of an adminEdit Credential → `403`; UI shows
    "•••• (admin only)".
* **Postconditions:** nothing changed; denial audited (proposed) and counted in metrics.

### UC-13 User deletes a Worker

* **Actor:** user (or admin).
* **Preconditions:** Worker adminEdit unset (or actor is admin).
* **Main flow:**
  1. User clicks Delete; confirmation dialog lists the Runtime Agents and webhook endpoints that
     will be removed.
  2. User confirms; the console removes the Worker's manifest in one commit. Runtime Agents are
     derived objects (not stored in git, ADR-001); the Runtime Adapter removes them after sync.
* **Alternate / error flows:**
  * 1a. Worker adminEdit set → Delete not available to users.
  * 1b. Worker has associations protected by adminRelate → deletion by a user is denied, because
    it would remove protected associations (proposed, Q-2).
  * 2a. In-flight invocations → they may be terminated by the runtime; the dialog warns.
* **Postconditions:** **[GitOps]**; Runtime Agents removed after sync; referenced Prompts/Models/
  Connections/GitRepositories unaffected; webhook URLs for the Worker return `404`.

### UC-14 Credential rotation

* **Actor:** admin (or user for a user-managed Credential, UC-16).
* **Main flow:**
  1. Actor opens the Credential → Rotate. For a console-managed value, enters a new value or (for
     webhook shared secrets) clicks Regenerate.
  2. The console writes the new value to secret/ESO. Git changes only if the reference changes
     (e.g., version annotation to trigger refresh, proposed).
  3. ESO refreshes the Kubernetes Secret; consumers (gateway credential injection, Model inference
     auth, webhook processor) pick up the new value; Runtime Agents are restarted if the runtime
     requires it (proposed).
  4. For webhook secrets, the console shows the new value once and reminds the actor to update
     the external system (using the "URL to config on the other end" link).
* **Alternate / error flows:**
  * 1a. Credential references an externally managed entry → rotation happens in the provider; the
    console offers "Force refresh" only.
  * 3a. Refresh fails → Credential status `Error`; dependents show a warning.
  * 4a. External system still uses the old webhook secret → requests fail with `401` until updated
    (proposed: optional overlap window during which both secrets are accepted, Q-13).
* **Postconditions:** audit entry "credential rotated" (no value logged); dependents use the new value.

### UC-15 View logs, traces and metrics for a Worker invocation

* **Actor:** user.
* **Main flow:**
  1. From an invocation (UC-9/UC-10) or the Worker's activity list, user clicks "Trace", "Logs" or
     "Metrics".
  2. The console opens the configured telemetry UI (proposed: URL templates in Helm values) with
     the trace ID, Worker, Runtime Agent and time range prefilled.
  3. The trace shows spans for console API → Runtime Agent → model call(s) → gateway egress →
     external system responses (status codes, allowed/denied).
* **Alternate flows:** 2a. Telemetry UI not configured → the console shows the trace ID and LogQL/
  PromQL snippets to copy.
* **Postconditions:** none.

### UC-16 User-managed Credential (flags unset)

* **Actor:** admin, then user.
* **Main flow:**
  1. Admin creates a Credential (UC-2) and unticks adminEdit and adminRelate (adminConnect unset).
  2. Admin creates or edits a Connection with adminEdit unset that binds this Credential (or the
     user binds it, step 4).
  3. User can now reveal, edit and rotate the Credential's value, rename its description, and
     delete it (if unreferenced).
  4. User may bind/unbind it on user-editable Models/Connections because the binding is not
     protected by adminRelate.
* **Alternate flows:** 3a. Admin later sets adminEdit → the user loses edit and value visibility
  immediately.
* **Postconditions:** **[GitOps]** for metadata changes; value changes only in secret/ESO.

### UC-17 User edits a Prompt used by several Workers

* **Actor:** user.
* **Preconditions:** Prompt adminEdit unset.
* **Main flow:**
  1. User edits the Prompt text; the form shows "Used by N Workers (M Runtime Agents)".
  2. On save, all Runtime Agents of referencing Workers receive the new rendered system prompt
     after sync.
* **Alternate flows:** 1a. Prompt adminEdit set → read-only for the user.
* **Postconditions:** **[GitOps]**; affected Workers' status transitions through `Syncing` to `Ready`.

---

## 4. Functional requirements

### 4.1 Identity and roles

* **FR-001** The console MUST authenticate every UI and API request via the identity provider
  (proposed: OIDC; Q-7). Unauthenticated requests are rejected, except the webhook endpoints
  (authenticated by shared secret) and health endpoints.
* **FR-002** Every authenticated person has role **user**. A person is additionally **admin** if
  the IdP asserts membership of the admin group configured in the Helm values (proposed; Q-7).
* **FR-003** admin ⊇ user: every action permitted to a user is permitted to an admin.
* **FR-004** User identity (IdP subject) is recorded in audit entries and GitOps commit messages;
  it is not otherwise used for authorization (no ownership: a user can edit a Worker created by
  another user if its flags allow).
* **FR-005** Authorization MUST be enforced server-side in the API; the UI greying-out is a
  convenience and not a control.

### 4.2 Permission flags

* **FR-010** Every resource carries three boolean flags: adminEdit, adminConnect, adminRelate.
  Only an admin can set or clear them, on create or update. A user request that changes any flag
  value is rejected with `403`.
* **FR-011 Kind defaults.** Model, Connection, GitRepository, Credential: adminEdit **set**,
  adminConnect unset, adminRelate unset. Worker, Prompt: all unset. Defaults apply at creation;
  an admin may override them at creation time.
* **FR-012 Admin-only kinds.** Resources of kinds whose default is adminEdit (Model, Connection,
  GitRepository, Credential) can only be **created** by an admin, regardless of flags.
* **FR-013 Read.** All resources (including flags, associations and status) are visible to every
  user. The only hidden data are Credential values (FR-016).
* **FR-014 adminEdit.** If set, only an admin may update or delete the resource. Users see it
  read-only.
* **FR-015 adminConnect.** If set, only an admin may create a *new* association that points to the
  resource: attaching a Model, Connection, GitRepository or Prompt to a Worker, or binding a
  Credential to a Model/Connection/GitRepository (proposed generalisation; Q-3). Existing
  associations are unaffected by setting the flag later. adminConnect on a Worker has no effect in
  the MVP (nothing attaches Workers) (proposed; Q-3).
* **FR-016 Credential value visibility.** If a Credential has adminEdit set, only an admin may see
  its value. If adminEdit is unset, any user may reveal the value (proposed: via an explicit,
  audited "Reveal" action; values are never included in list/get responses; Q-5).
* **FR-017 adminRelate — rule.** An association A→B is **protected** if adminRelate is set on
  **either** A or B. A protected association is visible to users, but only an admin may edit or
  remove it.
  *Justification:* (1) An admin sets adminRelate on a resource to lock how *that* resource is
  wired, whichever side the association is stored on — e.g., a mandatory safety Prompt must stay in
  every Worker chain it is in (flag on the target), or a curated production Worker must keep its
  composition (flag on the source). Requiring both sides would make the flag ineffective in both
  examples because users' Workers and Prompts default to unset. (2) "Either side" is the
  fail-safe (deny-by-default) interpretation: when two flags disagree, the more restrictive wins.
  (3) It is symmetric and simple to explain and to evaluate.
* **FR-018 adminRelate — scope.** adminRelate restricts editing/removing *existing* associations.
  It does not by itself prevent a user from adding a new association (that is governed by
  adminConnect on the target and adminEdit on the source); once saved, such a new association is
  itself protected if either side has adminRelate (proposed; Q-2).
* **FR-019 Composite checks.** Because associations are stored on the source object (e.g., the
  Worker stores its Prompt chain), a user change to associations requires **all** of: source
  adminEdit unset (FR-014); for each added association, target adminConnect unset (FR-015); for
  each edited/removed association, the association is not protected (FR-017).
* **FR-020 Editing a protected association** includes: removing it; replacing the target; changing
  association attributes (e.g., the Credential binding's path rule; a Prompt chain item's position
  relative to other protected items). For Prompt chains, a user MAY insert, move or remove
  unprotected items anywhere, provided protected items remain present and in the same relative
  order (proposed; Q-2).
* **FR-021 Deleting a resource** that has protected associations (as source) is an edit of those
  associations and is therefore admin-only (proposed; Q-2). Deleting a resource that is the target
  of any association is governed by FR-031.
* **FR-022 "Edit is edit."** Edits are not restricted to additions; any field may be changed by
  anyone permitted to edit.
* **FR-023** Every denial returns `403` with a machine-readable reason (`adminEdit`,
  `adminConnect`, `adminRelate`, `adminOnlyKind`, `flagsAdminOnly`, `credentialValue`) and the
  offending resource/association, and is counted in metrics.

### 4.3 Common object rules

* **FR-030 Names.** Every object has a `name` matching `^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`, unique per
  kind. Maximum lengths (proposed; Q-1): Worker 40, Model 22, all other kinds 63. This guarantees
  that every Runtime Agent name `<worker>-<model>` fits a 63-character DNS label (40 + 1 + 22 = 63).
* **FR-031 Deletion when referenced.** A Prompt, Model, Connection, GitRepository or Credential that
  is referenced by any other object MUST NOT be deleted; the console lists the referencing objects
  (proposed: no cascade; Q-8); the request is rejected with `409` (proposed). A Worker can always
  be deleted subject to FR-014/FR-021.
* **FR-032 Names are immutable** after creation (proposed; Q-1). "Rename" is copy + delete.
* **FR-033 Common fields:** name, description (optional, ≤ 1024 chars, proposed), labels (optional,
  proposed), flags, created-by/updated-by (IdP subject, derived from git history, proposed),
  status (FR-134, §8).
* **FR-034 Concurrency.** Updates carry the version the client loaded; if the object changed since,
  the update is rejected with `409` and the UI offers reload/diff (proposed; Q-16).
* **FR-035 Referential validation.** Saving an object that references a non-existent object is
  rejected.

### 4.4 Credential

* **FR-040 Fields:** name, description, type (proposed set: `api-key`, `bearer-token`, `basic-auth`,
  `webhook-shared-secret`, `generic`), value source (console-managed value | reference to existing
  secret/ESO entry; proposed, Q-6), flags, status (resolved / error, last refreshed).
* **FR-041** The value is stored only in secret/ESO. Git holds only a reference (the Credential
  manifest naming the secret/ESO store and key; ADR-005). The value never appears in git, logs, traces, metrics, audit entries,
  error messages or API list/get responses.
* **FR-042** Value write is write-only for anyone who cannot see it (a user cannot overwrite an
  adminEdit Credential anyway, since that is an edit).
* **FR-043** Webhook shared secrets are generated by the console (proposed: ≥ 256 bits from a CSPRNG)
  and stored as Credentials of type `webhook-shared-secret`.
* **FR-044 Rotation.** A Credential's value can be replaced (or regenerated for webhook secrets) by
  anyone permitted to edit it; dependants pick up the new value without editing them (UC-14).
* **FR-045** Credential deletion is blocked while referenced (FR-031); deleting a console-managed
  Credential also deletes the value from secret/ESO (proposed).

### 4.5 Model

* **FR-050 Fields:** name; inference endpoint URL; model id (e.g., `claude-haiku-5-5`,
  `claude-sonnet-5-5`, `claude-opus-5-5`, `claude-fable-5-2`); reasoning level (proposed
  enumeration: `none`, `low`, `medium`, `high`; Q-19); token limit (positive integer, max output
  tokens); inference Credential (reference); flags.
* **FR-051** Models are created by admins; the set of Models is not fixed by the product. Example
  set: `haiku-low`, `haiku-high` (attachable by users), `fable` (adminConnect).
* **FR-052** Editing a Model re-deploys every Runtime Agent derived from it.
* **FR-053** A Runtime Agent's egress to its Model's inference endpoint is implicitly allowed and the
  inference Credential is injected by the runtime/gateway, not exposed to the agent (proposed).

### 4.6 Prompt and prompt chaining

* **FR-060 Prompt fields:** name, description, text (UTF-8, ≤ 64 KiB, proposed), flags.
* **FR-061** A Prompt contains only text; it cannot reference other Prompts in the MVP, so chains
  cannot form cycles (proposed; Q-9).
* **FR-062 Chain.** A Worker's system prompt is an ordered list of items; each item is either a
  Prompt reference or inline text. The order is user-defined and significant.
* **FR-063 Rendering.** The rendered system prompt is the concatenation of the items in order,
  separated by a blank line (`"\n\n"`) (proposed). In the MVP the console appends
  system-generated, read-only sections after the chain: Connection usage (FR-102) and
  GitRepository instructions (FR-112) (proposed).
* **FR-064** The same Prompt MAY appear more than once in a chain; the UI warns about duplicates
  (proposed).
* **FR-065 Preview.** The Worker form shows a live rendered preview with each segment annotated by
  its source (Prompt name, inline, or system-generated), total character count and an estimated
  token count (proposed). The preview is available for read-only Workers too.
* **FR-066** Editing a Prompt updates the rendered system prompt of every referencing Worker on the
  next sync (UC-17). Prompt references are by name (latest version); pinning versions is not in the
  MVP (proposed).
* **FR-067** Rendered system prompt size limit (proposed: 256 KiB); exceeding it blocks save.

### 4.7 Worker and Runtime Agent fan-out

* **FR-070 Fields:** name; system prompt chain; Connections (each marked used for outbound and/or
  inbound where the Connection offers it); GitRepositories; Models (zero or more, unordered for
  deployment, ordered for inbound default, proposed); invocation mode (`sync` | `async` |
  `sync-streaming`); optional maximum concurrent invocations per Runtime Agent (proposed; Q-10);
  flags. The Worker also carries defaults for runtime agent templates/harnesses, which the Runtime
  Adapter maps; they are not exposed in the MVP UI (proposed).
* **FR-071 Fan-out.** For each selected Model the console deploys exactly one Runtime Agent named
  `<worker-name>-<model-name>`, configured with the Worker's rendered system prompt, Connections,
  GitRepositories and invocation settings, and that Model.
* **FR-072 Collision check.** Because names may contain dashes, two pairs could produce the same
  Runtime Agent name (Worker `a-b` + Model `c` vs Worker `a` + Model `b-c`). The console MUST reject
  a Worker save that would create a duplicate Runtime Agent name (proposed; Q-1). (Creating a Model
  cannot collide, because a new Model has no Worker associations yet.)
* **FR-073 Zero Models.** A Worker with no Models can be saved after a warning (UC-8); it has no
  Runtime Agents, its invocation panel is disabled and its webhooks return `404`.
* **FR-074 Diffing.** Adding a Model creates its Runtime Agent; removing a Model deletes its Runtime
  Agent; any other change updates all Runtime Agents of the Worker. The change is one GitOps commit
  of the Worker manifest; Runtime Agents are derived in-cluster and never committed (ADR-001).
* **FR-075 Status.** Worker status aggregates: GitOps sync state and per-Runtime-Agent readiness
  (`Pending`, `Ready`, `Error` with reason).
* **FR-076 Delete.** Deleting a Worker deletes all its Runtime Agents and inbound routes.

### 4.8 Invocation

* **FR-080** A user may invoke any `Ready` Runtime Agent, including those of adminEdit Workers
  (invocation is not an edit) (proposed; Q-4).
* **FR-081 sync:** single request/response; configurable timeout (proposed default 300 s).
* **FR-082 sync-streaming:** server-sent stream of events: `thinking`/progress, partial answer,
  tool/egress call summaries (proposed), final answer, error; client may cancel (proposed).
* **FR-083 async:** request returns an invocation ID; status and result retrievable by ID; the
  console lists recent invocations of a Worker (sourced from the runtime via the Runtime Adapter,
  proposed; Q-17).
* **FR-084** The Worker's invocation mode determines the mode used by the console UI. API callers
  MAY request `async` for any Worker (proposed; Q-10). Webhook invocations are always async.
* **FR-085** Every invocation carries a trace context; the console returns the trace ID to the
  caller.
* **FR-086** If a maximum concurrency is configured and reached, new sync invocations are rejected
  with `429` and async invocations are queued (proposed; Q-10).

### 4.9 Connection (egress and inbound)

* **FR-090 Fields:** name; connector (template id + variant, optional for hand-built Connections,
  proposed); template parameters; **egress**: origin (scheme + host + optional port), list of
  rules {path pattern (prefix or exact match, proposed; glob/regex deferred, DM-Q-4), HTTP methods, Credential binding (optional:
  Credential + injection method such as `Authorization: Bearer`, custom header, basic auth)};
  **inbound webhook** (optional): enabled, Webhook ID mode (`worker-name` | `helm-default`), URL to
  config on the other end (optional), shared secret Credential (generated); flags.
* **FR-091 Deny by default.** A Runtime Agent may reach only: its Models' inference endpoints, and
  origins/paths/methods allowed by its Worker's selected Connections and GitRepositories. All other
  egress is denied and logged.
* **FR-092 Path rules.** A request is allowed if it matches at least one rule's origin, path and
  method. When several rules match, the most specific path wins (longest prefix, proposed); the
  winning rule's Credential is injected.
* **FR-093 Multiple Connections per origin.** Several Connections MAY target the same origin with
  different path rules and Credentials. If a Worker selects two Connections whose rules overlap on
  the same origin with different Credentials, the Worker save is rejected as ambiguous (proposed; Q-27).
* **FR-094 Credential injection.** Credentials bound to rules are injected by the egress path; the
  Runtime Agent never receives the secret value.
* **FR-095 Inbound webhook.** MVP inbound authentication is **shared secret only**. The shared
  secret is a console-generated Credential.
* **FR-096 Webhook ID.** Either the Worker name (one endpoint per Worker that selects the Connection
  for inbound) or the default Webhook ID from the Helm values. When the Helm default is used, at
  most one Worker may select that Connection for inbound (validation) (proposed; Q-11).
* **FR-097 Webhook URL** (proposed): `<external-endpoint-url>/webhooks/<connection-name>/<webhook-id>`;
  shown on the Connection and on each Worker that uses it.
* **FR-098 Verification** (proposed; Q-12): the processor accepts either an HMAC-SHA256 signature of
  the raw body (header configurable per Connector, e.g., GitHub-compatible) or the secret in a
  configured header; comparison is constant-time; optional timestamp-based replay window.
* **FR-099 Dispatch.** A verified webhook starts an async invocation of the Worker's inbound
  Runtime Agent (proposed: first Model listed; Q-11) with the payload and selected headers as input
  (proposed). The response is `202` with the invocation ID.
* **FR-100 Reload.** Webhook processing components reload their configuration when it changes
  (triggered by GitOps changes or secret/ESO refresh) without restart.
* **FR-101** Changing a Connection updates all Runtime Agents of Workers that use it.
* **FR-102 Agent-visible addresses** (proposed; Q-23). The console tells each Runtime Agent, in a
  system-generated read-only section of its rendered system prompt, the agent-visible base URL of
  every attached Connection/GitRepository origin, the allowed paths/methods, and how to call them
  (the Runtime Adapter defines the address scheme). Without it agents cannot use Connections while
  MCP is not in the MVP.
* **FR-103 Agent capabilities** (proposed; Q-24). Runtime Agents MUST have an HTTP-request
  capability and a git (shell) capability that the model can drive, provided by the runtime
  harness; these are required for "API calls through Connections" and for FR-112. Whether the
  MVP runtime provides them out of the box is a technical verification (`06` GAP-27).

### 4.10 GitRepository

* **FR-110** A GitRepository is a Connection specialisation: it has all Connection fields plus
  remote URL, default branch, and **access mode**: `ro-api` (read-only provider API), `ro-git`
  (read-only clone/fetch), `rw-branch` (clone/fetch plus push and branch-create restricted to
  `kagent/<worker-name>/...`). Egress rules are derived from the access mode and are not edited
  by hand (proposed).
* **FR-111** GitRepositories are selected on Workers separately from Connections; adminConnect and
  adminRelate apply as for Connections.
* **FR-112 MVP behaviour.** For each `ro-git` or `rw-branch` GitRepository on a Worker, the console
  appends system-prompt instructions telling the Runtime Agent to obtain an up-to-date clone of the
  remote (clone if absent, otherwise fetch/reset to the default branch) before working, through the
  egress path with injected Credentials. This is slow but works. An `ro-api` GitRepository gives no
  git access, so it gets API-usage instructions only (its endpoints appear in the FR-102 section)
  (proposed; Q-23).
* **FR-113 rw-branch.** Instructions tell the agent to create and push only branches under
  `kagent/<worker-name>/` (proposed suffix `<model-name>/<topic>` to separate Runtime Agents; Q-14).
  Enforcement beyond instructions is required where technically possible (proposed; Q-14). Branch
  names travel inside the git push body, which the egress path cannot inspect (`06` GAP-08), so in
  the MVP enforcement is provider-side (branch protection / rulesets and a least-privilege token)
  configured by the admin as part of setting up the Git provider Connector.
* **FR-114 Future behaviour.** When multi-repo workspaces are available (kagent 1.2), the Runtime
  Adapter maps GitRepositories to workspaces and stops appending clone instructions; the
  GitRepository object model does not change.

### 4.11 Connector catalog

* **FR-120** The console ships a catalog of Connector templates. Instantiating a template creates a
  Connection (or GitRepository) whose egress rules and Credential slots are pre-filled; the admin
  supplies parameters and Credentials. Credential references point to secret/ESO.
* **FR-121** Instances keep a reference to their template id/variant; template upgrades do not
  silently change existing Connections (proposed).

| Connector | Variant(s) | MVP target | Parameters (proposed) | Credential slots (proposed) | Notes |
|---|---|---|---|---|---|
| Git provider | `ro-api`; `ro-git`; `rw-branch` (own branch `kagent/<worker-name>/...` with branch-create) | GitHub | owner, repository, default branch | token | Produces a **GitRepository**. |
| CI/CD | read-only; read-only + submit/trigger pipeline | GitHub Actions | owner, repository | token | Read vs. trigger distinction **not enforced** for now. |
| Kubernetes cluster | read-only, no secrets | EKS | API endpoint, cluster name, namespaces | cluster read token | Secrets must be excluded from allowed paths. |
| Issues | read-only | GitHub Issues | owner, repository | token | |
| Observability | Loki + Tempo + Thanos (one connector), plus Alertmanager | — | Loki URL, Tempo URL, Thanos URL, Alertmanager URL | per-backend token (optional) | One Connection with rules for several origins (proposed). |
| Elasticsearch | API key; read-only keys pre-made, more on request; each key a separate Connection; repo memory in an ES index (r/w per index) | — | endpoint, index pattern(s), access (ro / rw) | API key | One Connection per key. |
| SonarQube | — | — | URL, project key(s) | token | Read-only (proposed). |
| Nexus | — | — | URL, repository | token | Read-only (proposed). |
| Container registry | read-only | GHCR | registry host, namespace | token | |
| Cloud provider | restricted read-only | AWS | account, regions, allowed services | cloud read credential | Restricted read-only API calls. |

### 4.12 Storage and GitOps

* **FR-130** Every console object is persisted as one of: (1) a Kubernetes manifest in the GitOps
  repo, synced by ArgoCD; (2) an entry in the Helm values file; (3) a secret in secret/ESO. The
  console has no other persistent store.
* **FR-131** Each successful mutation produces exactly one commit (multi-object changes such as
  Worker fan-out are one commit). The commit message includes the action, object kind/name and the
  acting user's IdP subject (proposed format:
  `<verb> <kind>/<name> by <idp-subject>` plus a trailer line `Console-Actor: <idp-subject>`).
* **FR-132** Secret values are never committed. Git holds only references (Credential manifests;
  ADR-005). The console MUST scan outgoing commits for values it knows to be secret and
  refuse the commit on a match (proposed).
* **FR-133** The console relies on ArgoCD automatic sync; it MAY request an immediate refresh after
  committing (proposed).
* **FR-134 Status** of every object reflects: `Committed` (in git, not yet synced) →
  `Syncing` (ArgoCD OutOfSync/Progressing) → `Synced` → `Ready` (runtime reconciled) or `Degraded`/
  `Error` with reason; additionally `Deleting` (deletion committed, runtime cleanup in progress) and
  `Unknown` (cluster state cannot be read) (proposed state names; Q-16). The commit SHA and ArgoCD
  sync revision are shown.
* **FR-135** The console reads current object state from the GitOps repo (source of truth) and
  live status from the cluster (proposed). Out-of-band changes to the repo are picked up on refresh.
* **FR-136** Repository layout is defined in the architecture documents. Per ADR-001 the GitOps repo
  holds **only console objects**; Runtime-Adapter output (runtime objects) is derived in-cluster and
  never committed. Layout: `05-data-model.md` §8.

### 4.13 Helm configuration

* **FR-140** The console is installed with a Helm chart. The values file holds configuration only;
  secrets are created separately via secret/ESO and referenced by name.
* **FR-141** Values MUST include: target cluster API endpoint and credential reference (k8s Secret
  or ExternalSecret); cloud credentials (ExternalSecret); GitOps repo URL and git credentials
  (ExternalSecret); internal and external endpoint URLs including path; default Webhook ID;
  ingress settings.
* **FR-142** Values SHOULD include (proposed): IdP issuer/client id and client-secret reference;
  admin group name; secret/ESO store reference for console-managed Credentials; OTLP endpoint and
  resource attributes; telemetry UI link templates; runtime adapter selection (`kagent`) and
  target namespace; enabled Connector catalog entries; limits (prompt size, timeouts).
* **FR-143 Ingress profiles.** Dev: Cloudflare tunnel → kind cluster on a home machine. MVP: cloud
  API gateway (AWS API Gateway) → agentgateway on an EC2 instance running kind.
* **FR-144** The console validates values on startup and reports misconfiguration by name (UC-1).

### 4.14 Observability

* **FR-150** The console, Runtime Agents and agentgateway emit correlated telemetry: logs → Loki,
  metrics → Thanos (Prometheus remote write), traces → Tempo. Dev uses a single OpenTelemetry
  Collector.
* **FR-151** W3C trace context is propagated from the console (or webhook processor) through the
  Runtime Agent and the egress gateway to external systems.
* **FR-152** Logs are structured and include trace ID, span ID, Worker, Runtime Agent, Model,
  Connection (for egress), invocation ID and (for console actions) IdP subject (proposed field set).
* **FR-153 Metrics** (proposed minimum): invocations by Worker/Runtime Agent/mode/outcome; latency
  histograms; tokens in/out per Model; egress requests by Connection/outcome (allowed/denied);
  webhook requests by Connection/outcome; API denials by reason; GitOps commit-to-sync latency.
* **FR-154** The UI links each invocation and Worker to its traces, logs and metrics (UC-15).
* **FR-155** Telemetry MUST NOT contain secret values; prompt and response content logging is
  configurable (proposed default: off in logs, on in traces truncated to 4 KiB; Q-21).

### 4.15 Audit

* **FR-160** Audit entries are written for: every create/update/delete; flag changes; Credential
  value reveals, writes, rotations; invocations (console and webhook); authorization denials;
  login (proposed).
* **FR-161** Audit entries contain timestamp, actor (IdP subject or `webhook:<connection>`), action,
  object kind/name, outcome, trace ID, commit SHA where applicable — never secret values.
* **FR-162** Audit entries are emitted as structured logs to Loki with a dedicated stream label
  (proposed; Q-18); GitOps commit history is the authoritative change audit.

---

## 5. Permission matrix

Legend: **Y** allowed, **N** denied, **—** not applicable. "Flag" is the flag that governs the
action. "user (flag unset)" / "user (flag set)" refer to that flag on the relevant resource. Where
two resources are involved, FR-019 applies (all conditions must hold). Read access for all kinds
is unconditional.

| Kind | Action | Governing flag | admin | user (flag unset) | user (flag set) |
|---|---|---|---|---|---|
| Worker | create | — (kind: all unset) | Y | Y | — |
| Worker | read | — | Y | Y | Y |
| Worker | update | adminEdit | Y | Y | N |
| Worker | delete | adminEdit (+ adminRelate, FR-021) | Y | Y | N |
| Worker | connect (attach Worker elsewhere) | adminConnect | — (no effect in MVP) | — | — |
| Worker | relate-edit (its associations) | adminRelate (either side) | Y | Y | N |
| Worker | invoke Runtime Agent | — (proposed) | Y | Y | Y |
| Worker | change flags | — | Y | N | N |
| Prompt | create | — (kind: all unset) | Y | Y | — |
| Prompt | read | — | Y | Y | Y |
| Prompt | update | adminEdit | Y | Y | N |
| Prompt | delete (if unreferenced) | adminEdit | Y | Y | N |
| Prompt | connect (add to a Worker chain) | adminConnect | Y | Y | N |
| Prompt | relate-edit (remove/move in a chain) | adminRelate (either side) | Y | Y | N |
| Prompt | change flags | — | Y | N | N |
| Model | create | admin-only kind | Y | N | N |
| Model | read | — | Y | Y | Y |
| Model | update | adminEdit (default set) | Y | Y | N |
| Model | delete (if unreferenced) | adminEdit | Y | Y | N |
| Model | connect (attach to a Worker) | adminConnect | Y | Y | N |
| Model | relate-edit (remove from a Worker; change its Credential) | adminRelate (either side) | Y | Y | N |
| Model | change flags | — | Y | N | N |
| Connection | create | admin-only kind | Y | N | N |
| Connection | read | — | Y | Y | Y |
| Connection | update (incl. rules, webhook) | adminEdit (default set) | Y | Y | N |
| Connection | delete (if unreferenced) | adminEdit | Y | Y | N |
| Connection | connect (attach to a Worker) | adminConnect | Y | Y | N |
| Connection | relate-edit (remove from a Worker; change Credential bindings) | adminRelate (either side) | Y | Y | N |
| Connection | change flags | — | Y | N | N |
| GitRepository | create | admin-only kind | Y | N | N |
| GitRepository | read | — | Y | Y | Y |
| GitRepository | update | adminEdit (default set) | Y | Y | N |
| GitRepository | delete (if unreferenced) | adminEdit | Y | Y | N |
| GitRepository | connect (attach to a Worker) | adminConnect | Y | Y | N |
| GitRepository | relate-edit | adminRelate (either side) | Y | Y | N |
| GitRepository | change flags | — | Y | N | N |
| Credential | create | admin-only kind | Y | N | N |
| Credential | read metadata | — | Y | Y | Y |
| Credential | view secret value | adminEdit (default set) | Y | Y (audited reveal, proposed) | N |
| Credential | update / rotate value | adminEdit | Y | Y | N |
| Credential | delete (if unreferenced) | adminEdit | Y | Y | N |
| Credential | connect (bind to Model/Connection/GitRepository) | adminConnect (proposed) | Y | Y | N |
| Credential | relate-edit (unbind/rebind) | adminRelate (either side) | Y | Y | N |
| Credential | change flags | — | Y | N | N |

Notes:

1. For Model, Connection, GitRepository and Credential, "user (flag unset)" for update/delete only
   occurs when an admin has explicitly cleared adminEdit (e.g., UC-16).
2. "connect" by a user also requires the source (Worker, or the Model/Connection binding a
   Credential) to be editable by the user (adminEdit unset).
3. "relate-edit" is denied to a user if adminRelate is set on **either** endpoint (FR-017), and also
   requires the source to be editable.

---

## 6. UI requirements (feature level)

* **UI-1 Navigation.** Sections: Workers, Prompts, Models, Connections, GitRepositories,
  Credentials, Connector catalog (admin), Activity/Invocations. Header shows the signed-in identity
  and role badge (admin/user).
* **UI-2 Lists.** Each kind has a searchable, sortable list with name, description, flag icons
  (lock for adminEdit, plug-with-shield for adminConnect, chain-lock for adminRelate — proposed),
  status/sync indicator, last change (who/when, from git), and "used by" count for referenceable
  kinds. "New" is shown only when the role may create the kind.
* **UI-3 Forms.** Every form has, next to the Save button, three checkboxes "Admin edit",
  "Admin connect", "Admin relate". For users they are always greyed out but show the current state;
  for admins they are enabled and pre-set to kind defaults on create.
* **UI-4 Read-only rendering.** When the user may not edit a resource, the form is shown read-only
  with an explanation ("Only an admin can edit this resource").
* **UI-5 Pickers.** Pickers for Models, Connections, GitRepositories, Prompts and Credentials list
  all resources; adminConnect items are greyed out and unselectable for users with a tooltip.
  Already-attached adminConnect items remain shown and selected.
* **UI-6 Protected associations.** Associations protected by adminRelate show a lock and have
  remove/reorder/edit controls disabled for users, with an explanation naming which side carries
  the flag.
* **UI-7 Worker form.** Name field with live validation and derived Runtime Agent names; prompt
  chain editor (add Prompt / add inline text / drag-to-reorder / remove); live rendered preview
  (FR-065); Connections picker with inbound/outbound indicators; GitRepositories picker with access
  mode; Models multi-select; invocation-mode selector; webhook URL display for inbound Connections.
* **UI-8 Warnings.** Saving a Worker without Models shows the warning in UC-8. Other warnings
  (proposed): duplicate Prompt in chain; ambiguous overlapping Connection rules; editing a Prompt or
  Model used by many Workers ("affects N Runtime Agents").
* **UI-9 Status / sync indicators.** Per object: state badge (Committed, Syncing, Synced, Ready,
  Degraded, Error), commit SHA link, last sync time, error message. Per Worker: a row per Runtime
  Agent with readiness.
* **UI-10 Invocation / chat panel.** Select Runtime Agent; message input; mode-specific rendering
  (sync spinner, streaming tokens with collapsible "thinking", async status list); cancel for
  streaming (proposed); per-message trace ID and telemetry links; disabled with reason when not
  ready or no Models.
* **UI-11 Telemetry links.** "Trace", "Logs", "Metrics" links on invocations, Workers and Runtime
  Agents, opening the configured telemetry UI with filters pre-applied.
* **UI-12 Credentials.** Values are masked; "Reveal" is shown only when permitted and is audited;
  "Rotate/Regenerate" for editors; webhook secrets show the one-time display after generation.
* **UI-13 Connector catalog.** Gallery of templates with variants and MVP target; "Create
  Connection" opens a pre-filled Connection/GitRepository form (admin only).
* **UI-14 Denials.** API `403` responses are shown as human-readable messages naming the flag and
  resource; `409` conflicts offer reload.
* **UI-15 Delete confirmations** list what will be removed (Runtime Agents, webhook endpoints) or,
  if blocked, which objects reference the resource.
* **UI-16 Accessibility** (proposed): keyboard-navigable forms, WCAG 2.1 AA contrast; greyed-out
  controls are also marked with `aria-disabled` and a text reason.

---

## 7. Non-functional requirements

### 7.1 Security

* **NFR-001** Secret values are never written to git, logs, traces, metrics, audit entries, error
  messages or browser storage. They exist only in secret/ESO and in memory of components that need
  them.
* **NFR-002** Secret values are never shown to a person not permitted to see them (FR-016);
  server-side enforcement only.
* **NFR-003** Egress is deny-by-default and least-privilege: per-path/method rules, per-path
  Credentials, Credentials injected outside the Runtime Agent.
* **NFR-004** All console and webhook endpoints are served over TLS via the configured ingress.
* **NFR-005** Webhook secret verification is constant-time; failures are rate-limited per source
  (proposed: 10/min) and audited.
* **NFR-006** The console's own credentials (cluster, git, cloud) are least-privilege and supplied
  via secret/ESO.
* **NFR-007** Authorization decisions are centralised in one policy module and covered by tests for
  every row of the permission matrix (proposed).
* **NFR-008** CSRF protection and secure, HTTP-only session cookies for the UI (proposed).

### 7.2 Runtime neutrality

* **NFR-010** The console object model, API and UI contain no runtime-specific types or fields.
* **NFR-011** All runtime-specific translation and status mapping is confined to the Runtime Adapter
  behind a documented interface (create/update/delete Runtime Agents, egress/inbound routes,
  invocation, status).
* **NFR-012** Adding another runtime requires a new adapter only, not changes to console objects.

### 7.3 Observability

* **NFR-020** Telemetry is present from the first MVP build; every request and invocation produces a
  trace with correlated logs (FR-150–FR-155).
* **NFR-021** The console exposes health (liveness/readiness) and its own metrics.

### 7.4 Availability (MVP)

* **NFR-030** MVP target (proposed): single-replica console, best-effort 99% monthly availability;
  restart recovers all state from the GitOps repo and secret/ESO (stateless console).
* **NFR-031** Console downtime does not stop deployed Runtime Agents; webhook processing availability
  depends on the ingress/agentgateway path, not on the console UI (proposed).

### 7.5 Performance (proposed targets)

| ID | Metric | Target |
|---|---|---|
| NFR-040 | List page load with ≤ 500 objects | p95 ≤ 2 s |
| NFR-041 | Save → commit pushed | p95 ≤ 5 s |
| NFR-042 | Commit → Synced (with ArgoCD refresh request) | p95 ≤ 60 s |
| NFR-043 | Streaming overhead (model endpoint first token → first event in the browser, minus a no-console baseline) | p95 ≤ 500 ms |
| NFR-044 | Webhook request → `202` response | p95 ≤ 2 s |
| NFR-045 | Rendered-prompt preview update | ≤ 300 ms after keystroke |

### 7.6 Auditability

* **NFR-050** Every state change is attributable to an IdP subject via git commit messages and audit
  entries; every invocation and denial is attributable to a person or a Connection's webhook.
* **NFR-051** Audit retention follows the Loki retention configuration (proposed minimum 90 days;
  Q-18); git history is retained indefinitely.

### 7.7 Maintainability

* **NFR-060** The Connector catalog is data-driven (templates as data), so new Connectors do not
  require code changes beyond new injection methods (proposed).

---

## 8. Object status model (summary)

| State | Meaning |
|---|---|
| Committed | Change pushed to the GitOps repo; ArgoCD has not yet observed it. |
| Syncing | ArgoCD OutOfSync or Progressing for the object's manifests. |
| Synced | ArgoCD applied the commit. |
| Ready | Runtime reconciled the object (e.g., Runtime Agent running, Credential resolved). |
| Degraded | Partially ready (e.g., one of several Runtime Agents failing). |
| Error | Sync or reconcile failed; reason shown. |
| Deleting | Deletion committed; runtime objects being removed. |
| Unknown | Cluster/runtime state cannot currently be read. |

State names are proposed (Q-16).

---

## 9. Traceability to inputs

| Input section | Covered by |
|---|---|
| §1 Product summary | §1, NFR-010–012 |
| §2 Terminology | Glossary; §4 |
| §3 Security model | §4.1, §4.2, §5, UI-3–UI-6, UC-11, UC-12, UC-16 |
| §4 Worker configuration | §4.7, §4.8, UC-7, UC-8 |
| §5 Inbound webhook | FR-095–FR-100, UC-10 |
| §6 Storage rule | §4.12 |
| §7 Helm | §4.13, UC-1 |
| §8 Observability | §4.14, UC-15 |
| §9 Connector catalog | §4.11 |
| §10 Models | §4.5, Q-19 |
| §11 Git repositories | §4.10 |
| §12 Not in MVP | §1.5 |

---

## 10. Assumptions and Open Questions

Each entry records proposed details from this document that need confirmation.

| ID | Topic | Proposal / question |
|---|---|---|
| Q-1 | Names | Max length Worker 40, Model 22, others 63 so `<worker>-<model>` ≤ 63; names immutable; reject saves that create duplicate Runtime Agent names (e.g., `a-b`+`c` vs `a`+`b-c`). Confirm split. |
| Q-2 | adminRelate details | Either-endpoint rule (FR-017, decided here as proposal); adminRelate does not block *adding* associations; protected chain items keep relative order; deleting a Worker with protected associations is admin-only. |
| Q-3 | adminConnect generalisation | adminConnect on Credential governs binding it to Models/Connections/GitRepositories; on Worker it has no MVP effect. |
| Q-4 | Invocation rights | Users may invoke Runtime Agents of adminEdit Workers; no flag gates invocation. Is an "admin invoke" restriction needed? |
| Q-5 | Credential reveal | Non-adminEdit Credential values are revealable by users through an explicit, audited action; never in list/get responses. |
| Q-6 | Credential value source | Console writes values to a configured secret/ESO store (needs write access) or references an existing entry. Which modes are required for MVP? |
| Q-7 | Console authentication | OIDC login via the IdP; admin role from a group claim configured in Helm values. (§12 "internal inbound auth" is read as agent-inbound auth, not console login.) |
| Q-8 | Deletion | Referenced resources cannot be deleted (no cascade); deleting a console-managed Credential deletes its secret/ESO value. |
| Q-9 | Prompt chain | No nested Prompts (no cycles); `"\n\n"` separator; system-generated GitRepository section appended; size limits 64 KiB/Prompt, 256 KiB rendered; reference latest version (no pinning). |
| Q-10 | Invocation mode | One mode per Worker drives UI; API may always request async; optional max concurrency per Runtime Agent: sync → 429, async → queued in memory (lost on console restart, since FR-130 allows no store). Alternative: 429 for async too (`04` D-Q-06). |
| Q-11 | Webhook routing | URL `/webhooks/<connection>/<webhook-id>`; per-Worker ID by default; Helm default ID usable by only one Worker per Connection; target Runtime Agent = first listed Model. |
| Q-12 | Webhook verification | HMAC-SHA256 body signature or secret header, constant-time compare, optional replay window; payload passed as input message; 1 MiB limit. |
| Q-13 | Credential rotation | Propagation via ESO refresh (+ Runtime Agent restart if required); optional overlap window accepting old and new webhook secrets. |
| Q-14 | rw-branch | Branch naming `kagent/<worker-name>/<model-name>/<topic>` to separate Runtime Agents; enforcement via egress rules and/or provider-side branch protection. |
| Q-15 | GitOps layout | Repo layout and commit message format (`05` §8); single target cluster/namespace in MVP. *Closed in part:* Runtime-Adapter output is **not** committed (ADR-001, FR-136). |
| Q-16 | Status & concurrency | State names (Committed/Syncing/Synced/Ready/Degraded/Error, plus Deleting/Unknown); optimistic concurrency with 409 on stale version. |
| Q-17 | Invocation history | Console persists no invocation results (storage rule); history/async results come from the runtime via the adapter and from telemetry. Retention? |
| Q-18 | Audit storage | Audit as structured logs to Loki (dedicated stream) plus git history; minimum retention 90 days. |
| Q-19 | Models | Mapping of the notes' two medium-tier models to `sonnet-medium` (Claude Sonnet) and `opus-medium` (Claude Opus) (from inputs §10, assumption to confirm; old names in the glossary's historical table); reasoning level enumeration `none/low/medium/high`; inference egress implicitly allowed with injected Credential. |
| Q-20 | NFR targets | Performance targets in §7.5 and single-replica 99% availability for MVP. |
| Q-21 | Telemetry content & links | Prompt/response content off in logs, truncated in traces; telemetry UI deep links via URL templates in Helm values. |
| Q-22 | Connector details | Parameters/credential slots in §4.11; Observability connector as one multi-origin Connection; ES per-index r/w naming; SonarQube/Nexus read-only; template upgrades do not alter instances. Per Connector, which restrictions are enforced by egress rules vs by the credential's own scope (AWS SigV4, EKS short-lived tokens, SonarQube query scoping, ES multi-index endpoints, GHCR redirects; `08` I-10). |
| Q-23 | Generated prompt sections | FR-102 Connection-usage section and FR-112 per-access-mode GitRepository instructions (clone for `ro-git`/`rw-branch`, API usage for `ro-api`). |
| Q-24 | Agent capabilities | FR-103: Runtime Agents need HTTP-request and git/shell tools from the runtime harness (MCP not in MVP). |
| Q-25 | Webhook ID enumeration | UC-10 answers `404` for unknown Webhook IDs and `401` for bad signatures on known ones, which reveals which IDs (= Worker names) exist. Accept, or return a uniform status? |
| Q-26 | Webhook secret flags | The generated webhook-secret Credential is adminEdit (UC-4), so users cannot rotate it even on a user-managed Connection. Inherit flags from the Connection instead? |
| Q-27 | Overlapping Connections | FR-093 rejects Workers whose Connections overlap on one origin with different Credentials. With per-Connection addressing (`06` §2.3) no runtime ambiguity exists; keep rejection or relax to a warning? |
