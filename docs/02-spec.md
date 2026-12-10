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

The developer console is a web UI plus API for creating and configuring AI agents on an
agent runtime platform. It is **purely for setup** (inputs §13.6): it does not invoke agents
and keeps no invocation history. Users work exclusively with console-owned objects (Worker, Model,
Connection, GitRepository, Prompt, Credential). A Runtime Adapter translates these objects
into the runtime's objects, so the console is **runtime neutral**. The initial and
MVP-only runtime is **kagent** on Kubernetes, supplemented by an **agentgateway** instance
for egress capabilities (path-level filtering, several Connections to the same origin
with different Credentials per path, credential injection) and inbound routing. Callers reach
agents through an **inbound auth proxy** that handles authentication (including webhook
verification) and forwards to agentgateway, which routes to the Runtime Agent; the console
displays each Runtime Agent's endpoint URLs (inputs §13.7).

### 1.2 Scope

In scope:

* Console UI and API for CRUD of Worker, Model, Connection, GitRepository, Prompt, Credential.
* Two-role security model (admin, user) and three per-resource permission flags.
* Connector catalog of pre-made Connection templates (§9 of inputs).
* Worker fan-out into one Runtime Agent per selected Model; display of each Runtime Agent's
  internal and (if configured) external endpoint URL `<base-url>/<worker-name>-<model-name>` (base
  URLs from the Helm values; FR-141); invocation mode (sync, async, sync-streaming) as Worker configuration honored by
  the runtime / inbound auth proxy.
* Configuration of inbound webhooks on Connections (Webhook ID, shared-secret Credential, URL to
  config on the other end); the webhook requests themselves are received and verified by the
  inbound auth proxy, not by the console.
* Worker harness selection: the multi-provider kagent harness by default; Claude or Codex harness
  only for Workers that need provider-specific features (inputs §13.1).
* Persistence exclusively in the GitOps repo (synced by ArgoCD; console objects as ConfigMaps
  behind a modular Storage Backend, inputs §13.11), the Helm values file, and secret/ESO.
* Built-in, correlated observability (logs → Loki, metrics → Thanos, traces → Tempo); the console
  links to the telemetry backends filtered by Worker / Runtime Agent.
* Helm-based installation and configuration.

Out of scope (provided by the platform, not built here): kagent, agentgateway, the
Kubernetes cluster, ArgoCD, ESO, the secret provider, the identity provider, and the
telemetry backends. Who builds and operates the inbound auth proxy is open (proposed: the
console project ships it as a separate deployable, not part of the console UI/API; Q-30).

### 1.3 Goals

* G-1 A developer can go from nothing to a deployed agent with a known endpoint URL using only
  console objects, without knowing runtime internals.
* G-2 Admins keep control of costly or sensitive resources (Models, Connections, Credentials)
  via permission flags, while developers self-serve Workers and Prompts.
* G-3 Every change is declarative, versioned in git with the acting user's identity, and applied
  by ArgoCD.
* G-4 Secrets never reach git and are never shown to someone not permitted to see them.
* G-5 Agents have least-privilege, deny-by-default egress.
* G-6 Every agent call is traceable end to end (inbound auth proxy → agentgateway → Runtime Agent →
  egress gateway → external system), and the console links each Worker / Runtime Agent to its
  telemetry.
* G-7 The object model and UI contain nothing runtime specific, so another runtime can be added
  by writing a new Runtime Adapter.

### 1.4 Non-goals

* Building or modifying kagent, agentgateway, ESO, ArgoCD or the cluster.
* Fine-grained RBAC beyond the two roles and three flags (no per-user ownership, teams or
  per-namespace tenancy in the MVP).
* Multiple runtimes in the MVP (neutrality is a design constraint, not an MVP deliverable).
* Storing secrets anywhere other than secret/ESO; a console-owned database.
* Enforcing the CI/CD read-only vs. trigger distinction (explicitly not enforced for now).
* Invoking agents from the console (no invocation/chat panel, no invocation REST API) and keeping
  invocation history (inputs §13.6).
* Editing MCP tools or Skills in the console. MCP tools and Skills MAY be preset in the default
  AgentTemplate by the admin/platform (inputs §13.2); console-managed MCP servers and Skills remain
  "not yet".
* Enforcing git branch names for `rw-branch` GitRepositories (inputs §13.9).

### 1.5 MVP vs later

| Capability | MVP | Later |
|---|---|---|
| Worker/Model/Connection/GitRepository/Prompt/Credential CRUD | Yes | — |
| Roles admin/user, flags adminEdit/adminConnect/adminRelate | Yes | Finer RBAC (not planned) |
| Invocation modes sync, async, sync-streaming (Worker configuration honored by runtime / inbound auth proxy) | Yes | — |
| Console-side invocation (chat panel, invocation API) and invocation history | No (withdrawn 2026-12-10) | Not planned |
| Display of internal/external Runtime Agent endpoint URLs | Yes | — |
| Inbound webhook with console-generated shared secret (verified by the inbound auth proxy) | Yes | — |
| Internal inbound auth: Keycloak/OIDC JWT; no-auth with hard-coded identity | No | Yes |
| Outbound calls as API calls through Connections | Yes | — |
| MCP servers (per supported pre-made Connection) | Only preset in the default AgentTemplate, not console-editable | Gradual migration from API calls to console-managed MCP |
| Skills (from S3/OCI, zip file) | Only preset in the default AgentTemplate, not console-editable | Console-managed Skills |
| Harness: kagent multi-provider default; Claude/Codex harness per Worker (admin-selectable override, proposed) | Yes | — |
| Console object storage as ConfigMaps (kind in an annotation) behind a Storage Backend interface | Yes | CRDs or kro / Crossplane compositions |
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
| **Developer** | user | Build and iterate on agents quickly. | Create Prompts and Workers; select Models/Connections/GitRepositories; copy Runtime Agent endpoint URLs and call agents outside the console (through the inbound auth proxy); follow telemetry links; manage user-managed Credentials. |
| **Product owner (PO)** | user | Define agent behaviour and reuse good prompts; try agents. | Write and refine Prompts; try Runtime Agents via their endpoint URLs with external clients; review results in telemetry. |
| **External system** | (none in the console; authenticated by the inbound auth proxy via shared secret) | Trigger a Worker on events. | Send webhook requests to a Connection's webhook endpoint (served by the inbound auth proxy). |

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
     agent endpoint base URL and, optionally, external agent endpoint base URL (including path;
     inputs §13.7, FR-141), default Webhook ID,
     ingress settings, IdP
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
     `webhook-shared-secret`, `generic`), and the value source: either enter a new value (console
     writes it to secret/ESO) or reference an existing secret/ESO entry, whose value the console can
     then read (and, if permitted, overwrite) (decided, inputs §13.8; Q-6 resolved).
  3. Permission checkboxes default to adminEdit set (kind default), adminConnect and adminRelate
     unset; admin may change them.
  4. Admin saves.
  5. The console stores the value in secret/ESO (via ESO: PushSecret for writes, ExternalSecret for
     reads; detailed mechanics open, Q-29) and commits only the reference (the Credential
     object, which names the secret/ESO store and key; ADR-005) to the GitOps repo.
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
     reasoning level (applied as Claude adaptive thinking + `output_config.effort`, FR-054), token
     limit, and selects the inference Credential.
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
  5. The console displays the resulting webhook URL(s) (served by the inbound auth proxy) and
     offers the admin a one-time reveal of the shared secret (and later reveals, since admin may
     always see values) to configure the external system. The console makes the webhook
     configuration available to the inbound auth proxy (FR-100); it does not itself receive or
     verify webhook requests.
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
  3. For access mode `rw-branch`, the console shows a reminder that the admin is responsible for
     restricting pushes: configure branch protection rules in the repository and/or scope the
     token (inputs §13.9). The console does not enforce branch names (FR-113).
  4. Saves.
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
  6. Chooses invocation mode (sync, async, sync-streaming) — runtime configuration honored by the
     runtime / inbound auth proxy; the console itself does not invoke. An admin may additionally
     override the harness (default: kagent multi-provider harness; Claude or Codex harness for
     provider-specific features) (proposed; FR-077, Q-32).
  7. Saves.
* **Alternate / error flows:**
  * 5a. A derived Runtime Agent name exceeds 63 characters or collides with an existing Runtime
    Agent name → validation error (FR-030, FR-072).
  * 7a. A selected resource became adminConnect between loading and saving → save rejected with
    a message naming the resource.
  * 7b. A referenced resource was deleted concurrently → save rejected.
  * 7c. No Models → UC-8.
* **Postconditions:** **[GitOps]**; one Runtime Agent per Model is deployed; Worker status shows
  per-Runtime-Agent readiness and each Runtime Agent's internal and (if configured) external
  endpoint URL (UC-18).

### UC-8 User saves a Worker with no Models

* **Actor:** user.
* **Main flow:**
  1. During UC-7 or an edit, the Models list is empty when the user clicks Save.
  2. The console shows a warning: "No Models selected — this Worker will have no runnable
     agents." with Save anyway / Cancel.
  3. User confirms; the Worker is saved.
* **Alternate flow:** 2a. User cancels → returns to the form.
* **Postconditions:** **[GitOps]**; Worker exists with zero Runtime Agents; no endpoint URLs are
  shown (the Worker page repeats the explanation) and its webhook endpoints answer `404` at the
  inbound auth proxy; existing Runtime Agents (when Models were removed by an edit) are removed.

### UC-9 User invokes a Runtime Agent — Withdrawn

Withdrawn (2026-12-10: the console is purely for setup and does not invoke agents or keep
invocation history, inputs §13.6). Callers invoke Runtime Agents outside the console at the
endpoint URLs shown by the console (UC-18), through the inbound auth proxy → agentgateway →
Runtime Agent. Replaced by UC-18 (endpoint URLs) and UC-15 (telemetry links).

### UC-10 External system triggers a Worker via webhook

The console's part of this use case is configuration only (UC-4, UC-7); the request is handled
entirely by the inbound auth proxy, agentgateway and the runtime.

* **Actor:** external system (e.g., GitHub).
* **Preconditions:** a Connection with inbound webhook is selected on the Worker; the Worker has
  at least one Runtime Agent; the external system is configured with the webhook URL and the
  shared secret; the inbound auth proxy has loaded the webhook configuration (FR-100).
* **Main flow:**
  1. External system sends `POST <external-endpoint>/webhooks/<connection>/<webhook-id>`
     (URL format proposed; Q-11) with a signature/secret derived from the shared secret.
  2. Ingress (cloud API gateway, then the agentgateway public edge Gateway `adc-edge`, `04` D-Q-27)
     routes the request to the **inbound auth proxy**.
  3. The inbound auth proxy resolves the target Worker from the Webhook ID, verifies the shared
     secret, and forwards the request to agentgateway, which routes it to the Worker's inbound
     Runtime Agent (proposed: the first Model in the Worker's Models list) as an **async** call,
     with the payload as the input message.
  4. Responds `202 Accepted` with the runtime's task ID (proposed).
* **Alternate / error flows:**
  * 3a. Unknown Webhook ID / Worker has no Runtime Agents → `404`. That 404 vs 401 reveals which
    Webhook IDs exist is accepted (decided, inputs §13.10; Q-25 resolved).
  * 3b. Secret verification fails → `401`; counted in the proxy's metrics and logged.
  * 3c. Payload exceeds size limit (proposed 1 MiB) → `413`.
  * 3d. Runtime Agent unavailable → `503`; external system may retry.
* **Postconditions:** the call is traced and logged by the inbound auth proxy, agentgateway and
  the Runtime Agent with identity "webhook:<connection>"; nothing is recorded by the console.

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
  * c. **adminRelate:** a Worker has adminRelate set (adminEdit unset); its Prompt chain and its
    Model, Connection and GitRepository lists show a lock icon and add/remove/reorder controls are
    disabled, while other fields (e.g., description) stay editable. An API save that changes any
    of those lists returns `403` reason `adminRelate`. Editing the text of an existing inline
    chain item stays possible (Worker adminEdit, FR-018). (adminRelate on a contained Prompt has no
    effect on the Worker's chain, FR-017.)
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
  * 1b. Worker has adminRelate set → deletion by a user is denied, because it would remove the
    contained lists the flag protects (proposed, FR-021, Q-28).
  * 2a. In-flight agent tasks → they may be terminated by the runtime; the dialog warns.
* **Postconditions:** **[GitOps]**; Runtime Agents removed after sync; referenced Prompts/Models/
  Connections/GitRepositories unaffected; endpoint URLs and webhook URLs for the Worker return
  `404` at the inbound auth proxy.

### UC-14 Credential rotation

* **Actor:** admin (or user for a user-managed Credential, UC-16).
* **Main flow:**
  1. Actor opens the Credential → Rotate. For a console-managed value, enters a new value or (for
     webhook shared secrets) clicks Regenerate.
  2. The console writes the new value to secret/ESO (ESO PushSecret; mechanics Q-29). Git changes
     only if the reference changes (e.g., version annotation to trigger refresh, proposed).
  3. ESO refreshes the Kubernetes Secret; consumers (gateway credential injection, Model inference
     auth, inbound auth proxy webhook verification) pick up the new value; Runtime Agents are
     restarted if the runtime requires it (proposed).
  4. For webhook secrets, the console shows the new value once and reminds the actor to update
     the external system (using the "URL to config on the other end" link).
* **Alternate / error flows:**
  * 1a. Credential references a pre-existing provider entry → the console may write the new value
    to that entry (inputs §13.8; mechanics Q-29) or the rotation happens in the provider and the
    console offers "Force refresh".
  * 3a. Refresh fails → Credential status `Error`; dependents show a warning.
  * 4a. External system still uses the old webhook secret → requests fail with `401` until updated
    (proposed: optional overlap window during which both secrets are accepted, Q-13).
* **Postconditions:** audit entry "credential rotated" (no value logged); dependents use the new value.

### UC-15 Open telemetry for a Worker or Runtime Agent

* **Actor:** user.
* **Main flow:**
  1. On a Worker or one of its Runtime Agents, user clicks "Traces", "Logs" or "Metrics".
  2. The console opens the configured telemetry backend UI (proposed: URL templates in Helm values)
     filtered by Worker or Runtime Agent and a default time range. The console does not list or
     store individual invocations.
  3. In the telemetry backend the user finds the calls of interest; a trace shows spans for
     inbound auth proxy → agentgateway → Runtime Agent → model call(s) → egress gateway → external
     system responses (status codes, allowed/denied).
* **Alternate flows:** 2a. Telemetry UI not configured → the console shows LogQL/TraceQL/PromQL
  snippets filtered by Worker / Runtime Agent to copy.
* **Postconditions:** none.

### UC-16 User-managed Credential (flags unset)

* **Actor:** admin, then user.
* **Main flow:**
  1. Admin creates a Credential (UC-2) and unticks adminEdit (adminConnect unset; the Credential's
     own adminRelate has no effect, FR-018).
  2. Admin creates or edits a Connection with adminEdit unset that binds this Credential (or the
     user binds it, step 4).
  3. User can now reveal, edit and rotate the Credential's value, rename its description, and
     delete it (if unreferenced).
  4. User may bind/unbind it on user-editable Models/Connections whose adminRelate is unset (the
     containing Model/Connection owns the binding, FR-017), provided the Credential is not
     adminConnect (for binding).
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

### UC-18 User views a Runtime Agent's endpoint URLs

* **Actor:** user.
* **Preconditions:** Worker has at least one Model; the internal base URL is configured in the
  Helm values (mandatory); the external base URL is optional (FR-141).
* **Main flow:**
  1. User opens the Worker; for each Runtime Agent the console shows its readiness and its
     **internal** and **external** endpoint URL `<base-url>/<worker-name>-<model-name>` (e.g., base
     `https://api.example.com/agent`, Worker `review`, Model `haiku-low` →
     `https://api.example.com/agent/review-haiku-low`), with a copy button.
  2. The console also shows the Worker's invocation mode, so callers know whether to expect a
     sync, async or streamed response.
  3. The user calls the agent from an external client or system; the call goes through the
     inbound auth proxy (which authenticates the caller) → agentgateway → Runtime Agent.
* **Alternate flows:**
  * 1a. Worker has no Models → no URLs; explanation as in UC-8.
  * 1b. The external base URL is not configured (external access disabled, FR-141) → the external
    URL is omitted with a hint for the admin; the internal URL is still shown. (The internal base
    URL is mandatory; without it the console does not start, FR-144.)
  * 1c. Runtime Agent not `Ready` → URL shown with the status reason.
* **Postconditions:** none (read-only).

---

## 4. Functional requirements

### 4.1 Identity and roles

* **FR-001** The console MUST authenticate every UI and API request via the identity provider
  (proposed: OIDC; Q-7). Unauthenticated requests are rejected, except health endpoints. Agent
  endpoints and webhook endpoints are not served by the console; they are authenticated by the
  inbound auth proxy (FR-088, FR-098).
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
* **FR-017 adminRelate — rule (decided, inputs §13.5; Q-2 resolved).** Associations are
  **contains** relations, not peer relations: the **containing object** owns the association and
  its adminRelate flag governs it. The containment relations are:
  * a **Worker** contains its Prompt chain (Prompt references and inline text), its Model list, its
    Connection list (incl. inbound/outbound marks) and its GitRepository list. Inline text is part
    of the Worker's own spec (not a relation to another object): its **content** is governed by the
    Worker's adminEdit, and the **chain composition** (adding, removing or moving any chain item,
    inline or Prompt reference) by the Worker's adminRelate (FR-018);
  * a **Connection** contains its Credential bindings (including the webhook shared-secret
    Credential);
  * a **Model** contains its inference Credential reference;
  * a **GitRepository** contains its Credential (binding).

  If adminRelate is set on the containing object, users can see its contained lists but only an
  admin may change them. The contained object's flags do **not** govern the association
  (adminRelate on a Prompt, Model, Connection, GitRepository or Credential says nothing about the
  Workers or bindings that contain it); its adminConnect still governs whether a user may *add* it
  (FR-015).
* **FR-018 adminRelate — scope.** adminRelate on a containing object restricts **every** change to
  its contained lists: adding, removing, replacing and reordering items and changing association
  attributes. For the Prompt chain this includes adding, removing and moving inline-text items;
  editing the text of an existing inline item in place is a change of the Worker's own content and
  is governed by the Worker's adminEdit only (2026-12-10, `05` AS-2). Other fields of the object
  remain governed by adminEdit only. adminRelate is owned by containing objects (inputs §13.5): on
  kinds that contain nothing (Prompt, Credential) it has **no effect** — it is stored, and the UI
  shows the checkbox disabled with a hint (proposed, `05` §1.3, DM-Q-12). Inputs §3's example of a Credential "with
  adminEdit and adminRelate unset so a developer can manage it" is superseded accordingly (inputs
  §3 note): whether a developer may rebind it depends on the containing Model/Connection/
  GitRepository's adminRelate (UC-16).
* **FR-019 Composite checks.** A user change to a containing object's associations requires
  **all** of: containing object adminEdit unset (FR-014); containing object adminRelate unset
  (FR-017); for each added contained object, its adminConnect unset (FR-015).
* **FR-020 Changing a contained list** includes: adding an item; removing it; replacing the target;
  reordering (e.g., Prompt chain order); changing association attributes (e.g., the Credential
  binding's path rule or injection method; a Connection's inbound/outbound mark on a Worker). The
  earlier per-item rule ("protected chain items keep their relative order") is withdrawn
  (2026-12-10: protection is per containing object, inputs §13.5).
* **FR-021 Deleting a containing object** that has adminRelate set removes its contained lists and
  is therefore admin-only (proposed; Q-28). Deleting an object that is contained by another object
  is governed by FR-031.
* **FR-022 "Edit is edit."** Edits are not restricted to additions; any field may be changed by
  anyone permitted to edit.
* **FR-023** Every denial returns `403` with a machine-readable reason (`adminEdit`,
  `adminConnect`, `adminRelate`, `adminOnlyKind`, `flagsAdminOnly`, `credentialValue`,
  `harnessOverrideAdminOnly`) and the offending resource/association, and is counted in metrics.
  Admin-only actions independent of flags: creating objects of admin-only kinds (FR-012),
  setting or clearing flags (FR-010), and setting or changing a Worker's **harness override**
  (a profile other than the Helm default; FR-077, `05` DM-INV-27, reason
  `harnessOverrideAdminOnly`; proposed, Q-32). A user may still save a Worker whose override an
  admin set, as long as the user does not change it.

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
  `webhook-shared-secret`, `generic`), value source (new value written by the console | reference to
  an existing secret/ESO entry; both supported, decided, inputs §13.8; Q-6 resolved), flags, status
  (resolved / error, last refreshed).
* **FR-041** The value is stored only in secret/ESO. Git holds only a reference (the Credential
  object naming the secret/ESO store and key; ADR-005). The value never appears in git, logs, traces, metrics, audit entries,
  error messages or API list/get responses.
* **FR-042** Value write is write-only for anyone who cannot see it (a user cannot overwrite an
  adminEdit Credential anyway, since that is an edit).
* **FR-043** Webhook shared secrets are generated by the console (proposed: ≥ 256 bits from a CSPRNG)
  and stored as Credentials of type `webhook-shared-secret`.
* **FR-044 Rotation.** A Credential's value can be replaced (or regenerated for webhook secrets) by
  anyone permitted to edit it; dependants pick up the new value without editing them (UC-14).
* **FR-045** Credential deletion is blocked while referenced (FR-031); deleting a console-managed
  Credential also deletes the value from secret/ESO (proposed).
* **FR-046 Read and write of values (decided, inputs §13.8).** The console both **reads and
  writes** Credential values, including entries that already exist in the secret provider: an
  admin may reference an existing entry and/or write a new value. The mechanism is ESO —
  **PushSecret** for writes, **ExternalSecret** for reads. Detailed mechanics (e.g., how the
  console reads an existing entry's value for reveal, ownership and deletion policy of pre-existing
  entries, required provider permissions) are to be revisited (Q-29).

### 4.5 Model

* **FR-050 Fields:** name; inference endpoint URL; model id (e.g., `claude-haiku-5-5`,
  `claude-sonnet-5-5`, `claude-opus-5-5`, `claude-fable-5-2`); reasoning level (proposed
  enumeration: `none`, `low`, `medium`, `high`, plus `max` if supported by the model — to be
  verified; Q-33); token limit (positive integer, max output tokens); inference Credential
  (reference); flags.
* **FR-051** Models are created by admins; the set of Models is not fixed by the product. Example
  set: `haiku-low`, `haiku-high` (attachable by users), `fable` (adminConnect).
* **FR-052** Editing a Model re-deploys every Runtime Agent derived from it.
* **FR-053** A Runtime Agent's egress to its Model's inference endpoint is implicitly allowed and the
  inference Credential is injected by the runtime/gateway, not exposed to the agent (proposed).
* **FR-054 Reasoning is applied (decided, inputs §13.3).** For Claude models the Model's reasoning
  level MUST take effect: the Runtime Agent's Anthropic API calls enable **adaptive thinking** and
  set `output_config.effort` to the Model's level (`low` / `medium` / `high`; `max` proposed,
  verify; `none` = adaptive thinking not enabled and no effort set, proposed; Q-33). How the request
  field is set through kagent is a design/spike item, not a reason to drop the feature.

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
  `sync-streaming`; runtime configuration honored by the runtime / inbound auth proxy, FR-089);
  optional maximum concurrent calls per Runtime Agent (proposed; Q-10); harness override (admin
  only, proposed; FR-077); flags. The Worker also carries defaults for runtime agent
  templates (the default AgentTemplate, FR-079), which the Runtime Adapter maps; they are not
  editable in the MVP UI.
* **FR-071 Fan-out.** For each selected Model the console deploys exactly one Runtime Agent named
  `<worker-name>-<model-name>`, configured with the Worker's rendered system prompt, Connections,
  GitRepositories, invocation mode and harness, and that Model.
* **FR-072 Collision check.** Because names may contain dashes, two pairs could produce the same
  Runtime Agent name (Worker `a-b` + Model `c` vs Worker `a` + Model `b-c`). The console MUST reject
  a Worker save that would create a duplicate Runtime Agent name (proposed; Q-1). (Creating a Model
  cannot collide, because a new Model has no Worker associations yet.)
* **FR-073 Zero Models.** A Worker with no Models can be saved after a warning (UC-8); it has no
  Runtime Agents, no endpoint URLs are shown and its webhooks return `404` at the inbound auth proxy.
* **FR-074 Diffing.** Adding a Model creates its Runtime Agent; removing a Model deletes its Runtime
  Agent; any other change updates all Runtime Agents of the Worker. The change is one GitOps commit
  of the Worker manifest; Runtime Agents are derived in-cluster and never committed (ADR-001).
* **FR-075 Status.** Worker status aggregates: GitOps sync state and per-Runtime-Agent readiness
  (`Pending`, `Ready`, `Error` with reason).
* **FR-076 Delete.** Deleting a Worker deletes all its Runtime Agents and inbound routes.
* **FR-077 Harness (decided default, inputs §13.1).** Runtime Agents use the multi-provider
  **kagent harness** by default. The Claude or Codex harness is used only for Workers that need
  features specific to Claude or Codex. Selection is an admin-only harness override on the Worker
  (proposed; Q-32); users see the effective harness read-only.
* **FR-078 Endpoint URLs.** For each Runtime Agent the console displays its internal and (if the
  external base URL is configured) external endpoint URL (FR-087, FR-141).
* **FR-079 Default AgentTemplate (inputs §13.2).** MCP tools and Skills MAY be preset in the default
  AgentTemplate, configured by the admin/platform (Helm values or platform manifests, proposed).
  They are shown read-only (proposed) and are **not editable in the console**; console-managed MCP
  servers and Skills remain "not yet".

### 4.8 Invocation (outside the console) and endpoints

The console is purely for setup (inputs §13.6): it does not invoke Runtime Agents and keeps no
invocation history. FR-080 to FR-086 are withdrawn accordingly.

* **FR-080** Withdrawn (2026-12-10: the console does not invoke agents; who may call an agent is
  decided by the inbound auth proxy, Q-31). Q-4 resolved.
* **FR-081** Withdrawn (2026-12-10: sync request/response is served by the runtime via the inbound
  auth proxy, not the console; FR-089).
* **FR-082** Withdrawn (2026-12-10: sync-streaming is served by the runtime via the inbound auth
  proxy, not the console; FR-089).
* **FR-083** Withdrawn (2026-12-10: no console invocation history; async results are retrieved from
  the runtime through the inbound auth proxy). Q-17 resolved.
* **FR-084** Withdrawn (2026-12-10: there is no console invocation UI; the Worker's invocation mode
  is honored by the runtime / proxy, FR-089).
* **FR-085** Withdrawn (2026-12-10: trace context originates at the inbound auth proxy, FR-151).
* **FR-086** Withdrawn (2026-12-10: concurrency limits are enforced by the runtime / inbound auth
  proxy, not the console; Q-10).
* **FR-087 Endpoint URL (decided, inputs §13.7).** A base URL is configured in the Helm values
  separately for **internal** and **external** callers (FR-141). The endpoint of a Runtime Agent is
  `<base-url>/<worker-name>-<model-name>`. Example: base `https://api.example.com/agent`, Worker
  `review`, Model `haiku-low` → `https://api.example.com/agent/review-haiku-low`. The console
  displays the internal URL and, when the external base URL is configured, the external URL per
  Runtime Agent (UC-18, UI-17).
* **FR-088 Call path (decided, inputs §13.6).** Callers reach Runtime Agents through the
  **inbound auth proxy**, which handles authentication and forwards to **agentgateway**, which
  routes to the Runtime Agent. How the proxy authenticates internal vs external callers is open
  (Q-31); in the MVP only webhook shared-secret auth is decided (inputs §5, §12).
* **FR-089 Invocation mode honored.** The Worker's invocation mode (`sync`, `async`,
  `sync-streaming`) is runtime configuration: the Runtime Adapter configures the runtime and
  inbound routing so that calls to the Runtime Agent behave in that mode (proposed: the
  runtime/proxy MAY still accept async calls for any mode). Webhook calls are always async.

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
  secret is a console-generated Credential. The webhook configuration (Webhook ID, shared-secret
  Credential, URL to config on the other end) is part of the Connection and is set up in the
  console; webhook requests are received and verified by the **inbound auth proxy**, not by the
  console UI/API (FR-104).
* **FR-096 Webhook ID.** Either the Worker name (one endpoint per Worker that selects the Connection
  for inbound) or the default Webhook ID from the Helm values. When the Helm default is used, at
  most one Worker may select that Connection for inbound (validation) (proposed; Q-11).
* **FR-097 Webhook URL** (proposed): `<external-endpoint-url>/webhooks/<connection-name>/<webhook-id>`,
  served by the inbound auth proxy; shown on the Connection and on each Worker that uses it.
* **FR-098 Verification** (proposed; Q-12): the **inbound auth proxy** accepts either an HMAC-SHA256
  signature of the raw body (header configurable per Connector, e.g., GitHub-compatible) or the
  secret in a configured header; comparison is constant-time; optional timestamp-based replay
  window. Unknown Webhook ID → `404`, bad signature on a known ID → `401` (decided, inputs §13.10;
  Q-25 resolved).
* **FR-099 Dispatch.** The inbound auth proxy forwards a verified webhook through agentgateway as an
  async call to the Worker's inbound Runtime Agent (proposed: first Model listed; Q-11) with the
  payload and selected headers as input (proposed). The response is `202` with the runtime's task ID
  (proposed).
* **FR-100 Reload.** The inbound auth proxy reloads its webhook configuration (Webhook IDs, target
  Runtime Agents, shared secrets) when it changes (triggered by GitOps changes or secret/ESO
  refresh) without restart. The console's responsibility is to publish that configuration (via its
  stored objects and secret/ESO); the exact hand-over format is a design item.
* **FR-101** Changing a Connection updates all Runtime Agents of Workers that use it.
* **FR-102 Agent-visible addresses** (proposed; Q-23). The console tells each Runtime Agent, in a
  system-generated read-only section of its rendered system prompt, the agent-visible base URL of
  every attached Connection/GitRepository origin, the allowed paths/methods, and how to call them
  (the Runtime Adapter defines the address scheme). Without it agents cannot use Connections while
  MCP is not in the MVP.
* **FR-103 Agent capabilities** (decided, inputs §13.4; Q-24 resolved). Runtime Agents MUST be
  able to make HTTP requests and run git; these are required for "API calls through Connections"
  and for FR-112. Assumption: the harness image provides `curl` and `git` (and a shell the model can
  drive). Fallbacks, in order: (a) the agent's preparation step that runs before the golden
  image/snapshot is created installs them; (b) a layer is added to the kagent harness image.
  Confirming the assumption remains a technical verification (`06` GAP-27).
* **FR-104 No console-side inbound handling.** The console UI/API does not receive, verify or
  dispatch webhook or agent requests; it only configures them (FR-090, FR-095–FR-097) and displays
  the resulting URLs.

### 4.10 GitRepository

* **FR-110** A GitRepository is a Connection specialisation: it has all Connection fields plus
  remote URL, default branch, and **access mode**: `ro-api` (read-only provider API), `ro-git`
  (read-only clone/fetch), `rw-branch` (clone/fetch plus push and branch-create; by convention on
  branches `kagent/<worker-name>/...`, FR-113). Egress rules are derived from the access mode and
  are not edited by hand (proposed).
* **FR-111** GitRepositories are selected on Workers separately from Connections; adminConnect and
  adminRelate apply as for Connections (the Worker contains its GitRepository list; the
  GitRepository contains its Credential; FR-017).
* **FR-112 MVP behaviour.** For each `ro-git` or `rw-branch` GitRepository on a Worker, the console
  appends system-prompt instructions telling the Runtime Agent to obtain an up-to-date clone of the
  remote (clone if absent, otherwise fetch/reset to the default branch) before working, through the
  egress path with injected Credentials. This is slow but works. An `ro-api` GitRepository gives no
  git access, so it gets API-usage instructions only (its endpoints appear in the FR-102 section)
  (proposed; Q-23).
* **FR-113 rw-branch (decided, inputs §13.9; Q-14 resolved).** The branch naming
  `kagent/<worker-name>/...` is a **convention** communicated to the agent in its generated
  instructions (proposed convention detail: suffix `<model-name>/<topic>` so Runtime Agents of the
  same Worker don't collide). The console does **not** enforce branch names. When an admin
  configures a `rw-branch` GitRepository, the console reminds them to set branch protection rules
  in the repository and/or scope the token (UC-5, UI-18); enforcement is the admin's
  responsibility.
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
| Git provider | `ro-api`; `ro-git`; `rw-branch` (own branch `kagent/<worker-name>/...` by convention, with branch-create) | GitHub | owner, repository, default branch | token | Produces a **GitRepository**. For `rw-branch`, branch protection / token scope is the admin's responsibility (FR-113). |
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
  console has no other persistent store. In the MVP, console objects (Worker, Model, Connection,
  GitRepository, Prompt, Credential reference) are stored as **ConfigMaps**, with the console kind
  carried in an annotation (decided, inputs §13.11 / ADR-001; annotation key and layout are defined
  in the design documents).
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
  sync revision are shown. Status is a functional requirement on what the console reports; it is
  computed by the console from git, ArgoCD and runtime state and is not part of the stored object.
  (ConfigMaps have no status subresource; where and how status is derived or cached is defined in
  the design documents.)
* **FR-135** The console reads current object state from the GitOps repo (source of truth) and
  live status from the cluster (proposed). Out-of-band changes to the repo are picked up on refresh.
* **FR-136** Repository layout is defined in the architecture documents. Per ADR-001 the GitOps repo
  holds **only console objects**; Runtime-Adapter output (runtime objects) is derived in-cluster and
  never committed. Layout: `05-data-model.md` §8.
* **FR-137 Storage Backend (decided, inputs §13.11).** All persistence of console objects goes
  through a modular **Storage Backend** interface. The MVP implementation stores ConfigMaps (kind in
  an annotation). The interface MUST allow switching later to CRDs, or to kro / Crossplane
  compositions that produce the kagent and agentgateway objects, without changing the console
  object model, API or UI (NFR-010).

### 4.13 Helm configuration

* **FR-140** The console is installed with a Helm chart. The values file holds configuration only;
  secrets are created separately via secret/ESO and referenced by name.
* **FR-141** Values MUST include: target cluster API endpoint and credential reference (k8s Secret
  or ExternalSecret); cloud credentials (ExternalSecret); GitOps repo URL and git credentials
  (ExternalSecret); the **internal** agent endpoint base URL including path (FR-087); default
  Webhook ID; ingress settings. The **external** agent endpoint base URL (including path) is
  **optional** (2026-12-10): external access may be disabled (proposed, `04` D-Q-21, Q-31); when it
  is not set, no external endpoint URLs are displayed (UC-18 1b) and a webhook external URL must be
  configured explicitly if Connections use inbound webhooks (it otherwise derives from the external
  base URL, `04` §9.1). If both base URLs are set they share the same path (proposed, `04` D-Q-25).
* **FR-142** Values SHOULD include (proposed): IdP issuer/client id and client-secret reference;
  admin group name; secret/ESO store reference for console-managed Credentials; OTLP endpoint and
  resource attributes; telemetry UI link templates; runtime adapter selection (`kagent`) and
  target namespace; default harness and default AgentTemplate presets (MCP tools, Skills; FR-077,
  FR-079); enabled Connector catalog entries; limits (prompt size, timeouts).
* **FR-143 Ingress profiles.** Dev: Cloudflare tunnel → kind cluster on a home machine. MVP: cloud
  API gateway (AWS API Gateway) → agentgateway on an EC2 instance running kind.
* **FR-144** The console validates values on startup and reports misconfiguration by name (UC-1).

### 4.14 Observability

* **FR-150** The console, the inbound auth proxy, Runtime Agents and agentgateway emit correlated
  telemetry: logs → Loki, metrics → Thanos (Prometheus remote write), traces → Tempo. Dev uses a
  single OpenTelemetry Collector.
* **FR-151** W3C trace context is propagated from the inbound auth proxy (agent calls and webhooks)
  through agentgateway, the Runtime Agent and the egress gateway to external systems. Console API
  requests have their own traces.
* **FR-152** Logs are structured and include trace ID, span ID, Worker, Runtime Agent, Model,
  Connection (for egress), runtime task ID (for agent calls) and (for console actions) IdP subject
  (proposed field set).
* **FR-153 Metrics** (proposed minimum): agent calls by Worker/Runtime Agent/mode/outcome and
  latency histograms (emitted by the inbound auth proxy / runtime); tokens in/out per Model;
  egress requests by Connection/outcome (allowed/denied); webhook requests by Connection/outcome
  (inbound auth proxy); console API denials by reason; GitOps commit-to-sync latency.
* **FR-154** The UI links each Worker and Runtime Agent to the telemetry backends (traces, logs,
  metrics) filtered by Worker / Runtime Agent (UC-15). The console does not list individual
  invocations.
* **FR-155** Telemetry MUST NOT contain secret values; prompt and response content logging is
  configurable (proposed default: off in logs, on in traces truncated to 4 KiB; Q-21).

### 4.15 Audit

* **FR-160** Console audit entries are written for: every create/update/delete; flag changes;
  Credential value reveals, writes, rotations; authorization denials; login (proposed). Agent calls
  and webhook requests are not console actions; they are logged by the inbound auth proxy (Q-31).
* **FR-161** Audit entries contain timestamp, actor (IdP subject), action, object kind/name,
  outcome, trace ID, commit SHA where applicable — never secret values.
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
| Worker | delete | adminEdit | Y | Y | N |
| Worker | delete with adminRelate set | adminRelate (proposed, FR-021) | Y | — | N |
| Worker | connect (attach Worker elsewhere) | adminConnect | — (no effect in MVP) | — | — |
| Worker | relate-edit (change its Prompt chain, Model list, Connection list, GitRepository list) | adminRelate on the Worker (containing object) | Y | Y | N |
| Worker | invoke Runtime Agent | Withdrawn (2026-12-10: the console does not invoke agents) | — | — | — |
| Worker | view endpoint URLs | — | Y | Y | Y |
| Worker | set harness override | — (admin only, proposed; FR-077) | Y | N | N |
| Worker | change flags | — | Y | N | N |
| Prompt | create | — (kind: all unset) | Y | Y | — |
| Prompt | read | — | Y | Y | Y |
| Prompt | update | adminEdit | Y | Y | N |
| Prompt | delete (if unreferenced) | adminEdit | Y | Y | N |
| Prompt | connect (add to a Worker chain) | adminConnect on the Prompt (+ Worker relate-edit) | Y | Y | N |
| Prompt | relate-edit | — (a Prompt contains nothing; its place in a chain is governed by the containing Worker's adminRelate) | — | — | — |
| Prompt | change flags | — | Y | N | N |
| Model | create | admin-only kind | Y | N | N |
| Model | read | — | Y | Y | Y |
| Model | update | adminEdit (default set) | Y | Y | N |
| Model | delete (if unreferenced) | adminEdit | Y | Y | N |
| Model | connect (attach to a Worker) | adminConnect on the Model (+ Worker relate-edit) | Y | Y | N |
| Model | relate-edit (change its inference Credential reference) | adminRelate on the Model (containing object) | Y | Y | N |
| Model | change flags | — | Y | N | N |
| Connection | create | admin-only kind | Y | N | N |
| Connection | read | — | Y | Y | Y |
| Connection | update (incl. rules, webhook) | adminEdit (default set) | Y | Y | N |
| Connection | delete (if unreferenced) | adminEdit | Y | Y | N |
| Connection | connect (attach to a Worker) | adminConnect on the Connection (+ Worker relate-edit) | Y | Y | N |
| Connection | relate-edit (change its Credential bindings, incl. webhook secret) | adminRelate on the Connection (containing object) | Y | Y | N |
| Connection | change flags | — | Y | N | N |
| GitRepository | create | admin-only kind | Y | N | N |
| GitRepository | read | — | Y | Y | Y |
| GitRepository | update | adminEdit (default set) | Y | Y | N |
| GitRepository | delete (if unreferenced) | adminEdit | Y | Y | N |
| GitRepository | connect (attach to a Worker) | adminConnect on the GitRepository (+ Worker relate-edit) | Y | Y | N |
| GitRepository | relate-edit (change its Credential) | adminRelate on the GitRepository (containing object) | Y | Y | N |
| GitRepository | change flags | — | Y | N | N |
| Credential | create | admin-only kind | Y | N | N |
| Credential | read metadata | — | Y | Y | Y |
| Credential | view secret value | adminEdit (default set) | Y | Y (audited reveal, proposed) | N |
| Credential | update / rotate value | adminEdit | Y | Y | N |
| Credential | delete (if unreferenced) | adminEdit | Y | Y | N |
| Credential | connect (bind to Model/Connection/GitRepository) | adminConnect on the Credential (proposed) (+ container relate-edit) | Y | Y | N |
| Credential | relate-edit | — (a Credential contains nothing; unbind/rebind is governed by the containing Model/Connection/GitRepository's adminRelate) | — | — | — |
| Credential | change flags | — | Y | N | N |

Notes:

1. For Model, Connection, GitRepository and Credential, "user (flag unset)" for update/delete only
   occurs when an admin has explicitly cleared adminEdit (e.g., UC-16).
2. "connect" by a user also requires the containing object (Worker, or the Model/Connection/
   GitRepository binding a Credential) to be editable by the user (adminEdit unset) and its
   adminRelate unset (FR-019).
3. "relate-edit" (any change to a contained list: add, remove, replace, reorder, change attributes)
   is governed only by adminRelate on the **containing** object (FR-017, inputs §13.5), and also
   requires the containing object to be editable (adminEdit unset). Flags of the contained object
   never block removing it; its adminConnect blocks adding it.

---

## 6. UI requirements (feature level)

* **UI-1 Navigation.** Sections: Workers, Prompts, Models, Connections, GitRepositories,
  Credentials, Connector catalog (admin). (The former "Activity/Invocations" section is withdrawn,
  2026-12-10: no console invocation history.) Header shows the signed-in identity and role badge
  (admin/user).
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
* **UI-6 Protected associations.** When the containing object has adminRelate set, its contained
  lists (Worker: Prompt chain, Models, Connections, GitRepositories; Model/Connection/GitRepository:
  Credential bindings) show a lock and have add/remove/reorder/edit controls disabled for users,
  with the explanation "This object's relations can only be changed by an admin". The text of
  existing inline chain items stays editable if the Worker's adminEdit is unset (FR-018). On
  Prompt and Credential forms the "Admin relate" checkbox is shown disabled with the hint that it
  has no effect on kinds that contain nothing (FR-018; proposed, `05` DM-Q-12).
* **UI-7 Worker form.** Name field with live validation and derived Runtime Agent names; prompt
  chain editor (add Prompt / add inline text / drag-to-reorder / remove); live rendered preview
  (FR-065); Connections picker with inbound/outbound indicators; GitRepositories picker with access
  mode; Models multi-select; invocation-mode selector (runtime configuration); harness display
  (override editable by admins only, proposed); read-only view of default AgentTemplate presets
  (MCP tools, Skills; proposed); endpoint URLs per Runtime Agent (UI-17); webhook URL display for
  inbound Connections.
* **UI-8 Warnings.** Saving a Worker without Models shows the warning in UC-8. Other warnings
  (proposed): duplicate Prompt in chain; ambiguous overlapping Connection rules; editing a Prompt or
  Model used by many Workers ("affects N Runtime Agents").
* **UI-9 Status / sync indicators.** Per object: state badge (Committed, Syncing, Synced, Ready,
  Degraded, Error), commit SHA link, last sync time, error message. Per Worker: a row per Runtime
  Agent with readiness.
* **UI-10** Withdrawn (2026-12-10: no invocation / chat panel; the console is purely for setup,
  inputs §13.6). Replaced by UI-17.
* **UI-11 Telemetry links.** "Traces", "Logs", "Metrics" links on Workers and Runtime Agents,
  opening the configured telemetry backend UI filtered by Worker / Runtime Agent.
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
* **UI-17 Endpoint URLs.** The Worker page lists, per Runtime Agent, the internal and (if the
  external base URL is configured, FR-141) external endpoint URL
  `<base-url>/<worker-name>-<model-name>` with copy buttons, readiness and the Worker's invocation
  mode (UC-18). No URLs when the Worker has no Models.
* **UI-18 rw-branch reminder.** The GitRepository form shows, for access mode `rw-branch`, a
  reminder to configure branch protection rules in the repository and/or scope the token; the
  console does not enforce branch names (FR-113).
* **UI-19 Model reasoning.** The Model form offers the reasoning level enumeration (FR-050) with a
  hint that it maps to adaptive thinking + effort (FR-054). *Revised 2026-12-10:* while the
  platform's reasoning switch is off (Helm `runtime.kagent.reasoning.enabled`, default `false`
  until verified, `06` §3.2 / GAP-01), the Model reports the informational status condition
  `ReasoningDisabledByPlatform` (`SettingsApplied=False`; the Model stays usable, state
  `Degraded`, `05` §3.2, `04` §6) and the **Model detail page** displays it as an informational
  notice (the level is stored and takes effect once the switch is enabled). Worker forms do not
  show it (`04` I-22).
* **UI-20 Overwrite confirmation for existing entries** (proposed, new 2026-12-10; `04` D-Q-24).
  When a Credential references an **existing** secret-provider entry (FR-046), the create form
  writes no value by default. Entering a value requires ticking an explicit "Overwrite the
  existing entry in the secret provider" checkbox with a warning that other consumers of the entry
  are affected; without it the API rejects the request (`409 existingEntryOverwriteRequired`,
  `04` §4.3.5). A Credential with a pinned version shows its value field read-only (`05`
  DM-INV-32).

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
* **NFR-004** All console endpoints, and the agent and webhook endpoints of the inbound auth proxy,
  are served over TLS via the configured ingress.
* **NFR-005** Webhook secret verification (performed by the inbound auth proxy) is constant-time;
  failures are rate-limited per source (proposed: 10/min) and logged.
* **NFR-006** The console's own credentials (cluster, git, cloud) are least-privilege and supplied
  via secret/ESO.
* **NFR-007** Authorization decisions are centralised in one policy module and covered by tests for
  every row of the permission matrix (proposed).
* **NFR-008** CSRF protection and secure, HTTP-only session cookies for the UI (proposed).

### 7.2 Runtime neutrality

* **NFR-010** The console object model, API and UI contain no runtime-specific types or fields.
* **NFR-011** All runtime-specific translation and status mapping is confined to the Runtime Adapter
  behind a documented interface (create/update/delete Runtime Agents, egress/inbound routes,
  status). Persistence specifics are likewise confined to the Storage Backend (FR-137).
* **NFR-012** Adding another runtime requires a new adapter only, not changes to console objects.

### 7.3 Observability

* **NFR-020** Telemetry is present from the first MVP build; every console request, and every agent
  call through the inbound auth proxy, produces a trace with correlated logs (FR-150–FR-155).
* **NFR-021** The console exposes health (liveness/readiness) and its own metrics.

### 7.4 Availability (MVP)

* **NFR-030** MVP target (proposed): single-replica console, best-effort 99% monthly availability;
  restart recovers all state from the GitOps repo and secret/ESO (stateless console).
* **NFR-031** Console downtime does not stop deployed Runtime Agents; agent calls and webhook
  processing depend on the ingress / inbound auth proxy / agentgateway path, not on the console.

### 7.5 Performance (proposed targets)

| ID | Metric | Target |
|---|---|---|
| NFR-040 | List page load with ≤ 500 objects | p95 ≤ 2 s |
| NFR-041 | Save → commit pushed | p95 ≤ 5 s |
| NFR-042 | Commit → Synced (with ArgoCD refresh request) | p95 ≤ 60 s |
| NFR-043 | Withdrawn (2026-12-10: the console does not stream invocations). Streaming overhead of the inbound auth proxy path is a proxy target (Q-30). | — |
| NFR-044 | Webhook request → `202` response (inbound auth proxy) | p95 ≤ 2 s |
| NFR-045 | Rendered-prompt preview update | ≤ 300 ms after keystroke |

### 7.6 Auditability

* **NFR-050** Every state change is attributable to an IdP subject via git commit messages and audit
  entries; every console denial is attributable to a person. Agent calls are attributed by the
  inbound auth proxy (to a caller identity or a Connection's webhook) in its telemetry (Q-31).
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

State names are proposed (Q-16). The states describe what the console reports; they are derived
by the console from git, ArgoCD and runtime state rather than stored on the console object
(ConfigMap storage has no status subresource; mechanics in the design documents, FR-134).

---

## 9. Traceability to inputs

| Input section | Covered by |
|---|---|
| §1 Product summary | §1, NFR-010–012 |
| §2 Terminology | Glossary; §4 |
| §3 Security model | §4.1, §4.2, §5, UI-3–UI-6, UC-11, UC-12, UC-16 |
| §4 Worker configuration | §4.7, §4.8, UC-7, UC-8 |
| §5 Inbound webhook | FR-095–FR-100, FR-104, UC-10 |
| §6 Storage rule | §4.12 |
| §7 Helm | §4.13, UC-1 |
| §8 Observability | §4.14, UC-15 |
| §9 Connector catalog | §4.11 |
| §10 Models | §4.5, Q-19 |
| §11 Git repositories | §4.10 |
| §12 Not in MVP | §1.4, §1.5 |
| §13.1 Harness | FR-077, Q-32 |
| §13.2 MCP tools / Skills in default AgentTemplate | §1.4, §1.5, FR-079 |
| §13.3 Reasoning effort | FR-050, FR-054, UI-19, Q-19, Q-33 |
| §13.4 Agent tools | FR-103, Q-24 |
| §13.5 Contains relations | FR-017–FR-021, §5, UC-12, UC-13, UC-16, UI-6, Q-2, Q-28 |
| §13.6 Console purely for setup | §1.1, §1.4, UC-9 (withdrawn), UC-10, UC-15, FR-080–FR-089, UI-10 (withdrawn), Q-4, Q-17, Q-30, Q-31 |
| §13.7 Endpoint URLs | FR-087, FR-141, UC-18, UI-17 |
| §13.8 Credentials read/write | UC-2, UC-14, FR-040, FR-046, UI-20, Q-6, Q-29 |
| §13.9 Branch rules | UC-5, FR-113, UI-18, Q-14 |
| §13.10 Webhook 404 vs 401 | UC-10, FR-098, Q-25 |
| §13.11 Storage | FR-130, FR-134, FR-137, §8 |

---

## 10. Assumptions and Open Questions

Each entry records proposed details from this document that need confirmation. Entries decided by
the product owner on 2026-12-10 (`00-inputs.md` §13) are marked **RESOLVED 2026-12-10** and kept
for traceability.

| ID | Topic | Proposal / question |
|---|---|---|
| Q-1 | Names | Max length Worker 40, Model 22, others 63 so `<worker>-<model>` ≤ 63; names immutable; reject saves that create duplicate Runtime Agent names (e.g., `a-b`+`c` vs `a`+`b-c`). Confirm split. |
| Q-2 | adminRelate details | **RESOLVED 2026-12-10** (inputs §13.5): associations are "contains" relations; the containing object owns adminRelate (Worker contains Prompt chain, Model/Connection/GitRepository lists; Connection contains its Credential bindings; Model its Credential ref; GitRepository its Credential). Contained objects' flags do not govern the association; their adminConnect governs adding. The earlier either-endpoint rule and relative-order rule are withdrawn (FR-017–FR-020). Residual details: Q-28. |
| Q-3 | adminConnect generalisation | adminConnect on Credential governs binding it to Models/Connections/GitRepositories; on Worker it has no MVP effect. |
| Q-4 | Invocation rights | **RESOLVED 2026-12-10** (inputs §13.6): the console does not invoke agents (FR-080 withdrawn). Who may call an agent is decided by the inbound auth proxy (Q-31). |
| Q-5 | Credential reveal | Non-adminEdit Credential values are revealable by users through an explicit, audited action; never in list/get responses. |
| Q-6 | Credential value source | **RESOLVED 2026-12-10** (inputs §13.8): the console both reads and writes values, including pre-existing provider entries (reference existing and/or write new), via ESO (PushSecret for writes, ExternalSecret for reads) (FR-040, FR-046). Mechanics: Q-29. |
| Q-7 | Console authentication | OIDC login via the IdP; admin role from a group claim configured in Helm values. (§12 "internal inbound auth" is read as agent-inbound auth, not console login.) |
| Q-8 | Deletion | Referenced resources cannot be deleted (no cascade); deleting a console-managed Credential deletes its secret/ESO value. |
| Q-9 | Prompt chain | No nested Prompts (no cycles); `"\n\n"` separator; system-generated GitRepository section appended; size limits 64 KiB/Prompt, 256 KiB rendered; reference latest version (no pinning). |
| Q-10 | Invocation mode | Re-scoped 2026-12-10 (console does not invoke, inputs §13.6): invocation mode is Worker runtime configuration honored by the runtime / inbound auth proxy (FR-089). Open: may callers request async for any mode (proposed: yes); optional max concurrency per Runtime Agent — enforced by the proxy/runtime with sync → 429, async → queued or 429 (proposed; design item for the proxy). |
| Q-11 | Webhook routing | URL `/webhooks/<connection>/<webhook-id>` served by the inbound auth proxy; per-Worker ID by default; Helm default ID usable by only one Worker per Connection; target Runtime Agent = first listed Model. Relation to the agent endpoint URL `<base-url>/<worker-name>-<model-name>` (same base URL or separate path) to be confirmed. |
| Q-12 | Webhook verification | Performed by the inbound auth proxy (not the console): HMAC-SHA256 body signature or secret header, constant-time compare, optional replay window; payload passed as input message; 1 MiB limit. |
| Q-13 | Credential rotation | Propagation via ESO refresh (+ Runtime Agent restart if required; inbound auth proxy reloads webhook secrets); optional overlap window accepting old and new webhook secrets. |
| Q-14 | rw-branch | **RESOLVED 2026-12-10** (inputs §13.9): the console does not enforce branch names; for `rw-branch` GitRepositories it reminds the admin to configure branch protection in the repo and/or scope the token; enforcement is the admin's responsibility. `kagent/<worker-name>/...` is a convention in the agent's generated instructions (proposed convention detail: suffix `<model-name>/` so Runtime Agents of the same Worker don't collide) (FR-113). |
| Q-15 | GitOps layout | Repo layout and commit message format (`05` §8); single target cluster/namespace in MVP. *Closed in part:* Runtime-Adapter output is **not** committed (ADR-001, FR-136). |
| Q-16 | Status & concurrency | State names (Committed/Syncing/Synced/Ready/Degraded/Error, plus Deleting/Unknown); optimistic concurrency with 409 on stale version. |
| Q-17 | Invocation history | **RESOLVED 2026-12-10** (inputs §13.6): no invocation history in the console (FR-083 withdrawn). Users follow telemetry links filtered by Worker / Runtime Agent (UC-15); retention is the telemetry backends'. |
| Q-18 | Audit storage | Audit as structured logs to Loki (dedicated stream) plus git history; minimum retention 90 days. |
| Q-19 | Models | *Reasoning part* **RESOLVED 2026-12-10** (inputs §13.3): reasoning level is applied as Claude adaptive thinking + `output_config.effort` (FR-054); "stored but not applied" is withdrawn; how kagent sets the field is a design/spike item. *Still open:* mapping of the notes' two medium-tier models to `sonnet-medium` (Claude Sonnet) and `opus-medium` (Claude Opus) (inputs §10 assumption); enumeration details in Q-33; inference egress implicitly allowed with injected Credential. |
| Q-20 | NFR targets | Performance targets in §7.5 and single-replica 99% availability for MVP. |
| Q-21 | Telemetry content & links | Prompt/response content off in logs, truncated in traces; telemetry UI deep links via URL templates in Helm values. |
| Q-22 | Connector details | Parameters/credential slots in §4.11; Observability connector as one multi-origin Connection; ES per-index r/w naming; SonarQube/Nexus read-only; template upgrades do not alter instances. Per Connector, which restrictions are enforced by egress rules vs by the credential's own scope (AWS SigV4, EKS short-lived tokens, SonarQube query scoping, ES multi-index endpoints, GHCR redirects; `08` I-10). |
| Q-23 | Generated prompt sections | FR-102 Connection-usage section and FR-112 per-access-mode GitRepository instructions (clone for `ro-git`/`rw-branch`, API usage for `ro-api`). |
| Q-24 | Agent capabilities | **RESOLVED 2026-12-10** (inputs §13.4): assume the harness image has `curl` and `git`; fallbacks (a) install in the preparation step before the golden image/snapshot, (b) add a layer to the kagent harness image (FR-103). Verification remains (`06` GAP-27). |
| Q-25 | Webhook ID enumeration | **RESOLVED 2026-12-10** (inputs §13.10): accepted as proposed — the inbound auth proxy answers `404` for unknown Webhook IDs and `401` for bad signatures on known ones (UC-10, FR-098). |
| Q-26 | Webhook secret flags | The generated webhook-secret Credential is adminEdit (UC-4), so users cannot rotate it even on a user-managed Connection. Inherit flags from the Connection instead? (Under inputs §13.5 its binding is governed by the Connection's adminRelate.) |
| Q-27 | Overlapping Connections | FR-093 rejects Workers whose Connections overlap on one origin with different Credentials. With per-Connection addressing (`06` §2.3) no runtime ambiguity exists; keep rejection or relax to a warning? |
| Q-28 | Contains-relation details | *Partly closed 2026-12-10 (inputs §13.5):* adminRelate is owned by containing objects, so on kinds that contain nothing (Prompt, Credential) it has no effect (FR-018); inputs §3's Credential example is superseded (developer rebinding depends on the containing Model/Connection/GitRepository's adminRelate, UC-16); inline chain text: content by the Worker's adminEdit, chain composition by its adminRelate (FR-017/FR-018). *Still proposed:* deleting a containing object (e.g., a Worker) with adminRelate set is admin-only (FR-021). Confirm. |
| Q-29 | ESO mechanics for Credentials | How the console reads values of pre-existing provider entries (ExternalSecret materialising a Secret the console may read vs direct provider access), writes via PushSecret (to new and to pre-existing entries), ownership/deletion policy for pre-existing entries, required provider permissions, and refresh latency. To be revisited (inputs §13.8). |
| Q-30 | Inbound auth proxy ownership | Who builds and operates the inbound auth proxy (inputs §13.6)? Proposed: the console project ships it as a separate deployable (own Helm chart/sub-chart), not part of the console UI/API, configured from console objects and secret/ESO. Also: its performance targets (streaming overhead, formerly NFR-043). |
| Q-31 | Proxy authentication of callers | How the inbound auth proxy authenticates internal vs external callers (internal base URL vs external base URL). MVP decided only for webhooks (shared secret, inputs §5); Keycloak/OIDC JWT and no-auth with hard-coded identity are "not yet" (inputs §12). Proposed for MVP: on the external base URL only webhook routes (shared secret) are accepted and direct agent endpoint calls are rejected until an external auth method is decided; the internal base URL is reachable only from inside the platform network (network policy) with the caller identity passed in a header. Also: which caller identity it forwards to the runtime and logs. |
| Q-32 | Harness selection | Default kagent multi-provider harness (inputs §13.1). Proposed: admin-only per-Worker harness override (`kagent` default, `claude`, `codex`); how the choice interacts with the Model (e.g., Claude harness only with Claude Models) and whether a Worker may mix harnesses per Model. |
| Q-33 | Reasoning enumeration | Proposed console values `none`, `low`, `medium`, `high` mapped to `output_config.effort` with adaptive thinking enabled (`none` = thinking not enabled). Whether to add `max` (believed to exist for some Claude models — verify against the current Anthropic API) and how non-Claude providers (kagent harness is multi-provider) interpret the level. |
