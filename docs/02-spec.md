# 02 — Functional Specification: Agent Developer Console

Status: draft for review. Authoritative inputs: `00-inputs.md`. Terminology: `01-glossary.md`.

Conventions:

* Console terms (Worker, Model, Connection, Endpoint, GitRepository, Prompt, Credential, admin,
  user, adminEdit, adminConnect, adminRelate, secret/ESO) are used exactly as defined in the
  glossary.
* Decisions of 2026-12-10 round 2 (`00-inputs.md` §14) are cited as "r2", those of round 3
  (`00-inputs.md` §15, which supersedes §13/§14 where they conflict) as "r3", those of round 4
  (`00-inputs.md` §16) as "r4", those of round 5 (`00-inputs.md` §17) as "r5" and those of round 6
  (`00-inputs.md` §18, which supersedes everything earlier where they conflict) as "r6".
  Requirements removed by them are kept as "Withdrawn (2026-12-10 rN: reason)" so that IDs stay
  stable; new IDs are added at the end of their group.
* **"(accepted 2026-12-10 r6)"** marks a formerly proposed default from the open-questions
  register (`09-open-questions.md` A-01…A-13 and the other group-A rows) that the product owner
  accepted in round 6 (inputs §18.10); the register row is cited, e.g. "(accepted 2026-12-10 r6,
  A-19)".
* All agent-call protocol terms are **A2A 1.0** as served by kagent (inputs §18.9): methods
  `SendMessage`, `SendStreamingMessage`, `GetTask`, `CancelTask`; `configuration.returnImmediately`;
  push-notification configs; header `A2A-Version: 1.0` (FR-189).
* Model names in examples (`alpha`, `beta`, `fable`) are arbitrary admin-chosen names; they do not
  encode provider or effort (inputs §16.1).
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
Connection, Endpoint, GitRepository, Prompt, Credential). A Runtime Adapter translates these objects
into the runtime's objects, so the console is **runtime neutral**. The initial and
MVP-only runtime is **kagent** on Kubernetes, supplemented by an **agentgateway** instance
for egress capabilities (path-level filtering, several Connections to the same origin
with different Credentials per path, credential injection) and inbound routing. Inference calls
to Models are made by the runtime itself and are not routed through agentgateway (inputs §18.2).
Connections are **outbound only**; inbound calls arrive at **Endpoints** (inputs §14.1), to which
Workers subscribe. Every call, internal or external, goes caller → **Inbound Auth Proxy** (built
by this project for the MVP, inputs §14.4; authentication only) → **agentgateway** (processes the
full path and query string and rewrites the request into a kagent A2A call) → **kagent
controller** → the **one** Runtime Agent named in the request path (no fan-out, inputs §15.1,
§18.3; FR-088); the console displays each Runtime Agent's Endpoint URLs.

### 1.2 Scope

In scope:

* Console UI and API for CRUD of Worker, Model, Connection, Endpoint, GitRepository, Prompt,
  Credential.
* Two-role security model (admin, user) and three per-resource permission flags.
* Deployment of one Runtime Agent per Model selected on a Worker, with id
  `<worker-name>-<model-name>` (inputs §15.3); display of each Runtime Agent's Endpoint URLs
  `<base-url>/<endpoint-name>/<runtime-agent-id>` for every subscribed Endpoint and each enabled
  side (internal / external; base URLs from the Helm values; FR-175); invocation modes
  (async, sync, sync-streaming) served per Endpoint type — `open` and `bearer-token`: all three;
  `webhook`: async only (inputs §15.2; FR-186).
* Endpoints (inbound only; types `open`, `webhook`, `bearer-token`; flags `internal`/`external`)
  and Worker subscriptions to them (inputs §14.1, §4.16); the console configures ingress and DNS
  for them. Calls themselves are received, authenticated and routed to the one addressed Runtime
  Agent by the Inbound Auth Proxy and agentgateway, not by the console.
* The Inbound Auth Proxy itself, as a separate deployable built by this project for the MVP
  (inputs §14.4; FR-185).
* One harness for all Workers, set in the Helm values (inputs §14.5; FR-077): this project's own
  harness image, layered on the kagent Go ADK image and adding `curl`, `jq` and other needed tools
  (inputs §15.5; FR-103).
* Persistence exclusively in the GitOps repo (synced by ArgoCD; console objects as ConfigMaps
  behind a modular Storage Backend, inputs §13.11), the Helm values file, and secret/ESO.
* Built-in, correlated observability (logs → Loki, metrics → Thanos, traces → Tempo); the console
  links to the telemetry backends filtered by Worker / Runtime Agent.
* Helm-based installation and configuration.

Out of scope (provided by the platform, not built here): kagent, agentgateway, the
Kubernetes cluster, ArgoCD, ESO, the secret provider, the identity provider, and the
telemetry backends. The Inbound Auth Proxy is built by this project for the MVP (not part of
the console UI/API) and is replaced after the MVP by plugging into another API gateway
(inputs §14.4; Q-30 resolved).

### 1.3 Goals

* G-1 A developer can go from nothing to a deployed agent with a known Endpoint URL using only
  console objects, without knowing runtime internals.
* G-2 Admins keep control of costly or sensitive resources (Models, Connections, Endpoints,
  Credentials) via permission flags, while developers self-serve Workers and Prompts.
* G-3 Every change is declarative, versioned in git with the acting user's identity, and applied
  by ArgoCD.
* G-4 Secrets never reach git and are never shown to someone not permitted to see them.
* G-5 Agents have least-privilege, deny-by-default egress.
* G-6 Every agent call is traceable end to end (Inbound Auth Proxy → agentgateway → Runtime Agent →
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
* Enforcing, prescribing or assigning git branch names; Workers do not get their own branches
  (inputs §13.9, §14.2).
* A catalog of Connection templates ("Connectors"): there is only the Connection object (inputs
  §14.2).
* Per-Worker harness override (inputs §14.5).

### 1.5 MVP vs later

| Capability | MVP | Later |
|---|---|---|
| Worker/Model/Connection/Endpoint/GitRepository/Prompt/Credential CRUD | Yes | — |
| Roles admin/user, flags adminEdit/adminConnect/adminRelate | Yes | Finer RBAC (not planned) |
| Invocation modes async, sync, sync-streaming, chosen by the caller per request within what the Endpoint type allows (`open`/`bearer-token`: all three; `webhook`: async only; inputs §15.2) | Yes | — |
| Console-side invocation (chat panel, invocation API) and invocation history | No (withdrawn 2026-12-10) | Not planned |
| Display of internal/external Endpoint URLs per Runtime Agent | Yes | — |
| Endpoints of type `open` (async, sync, sync-streaming), `webhook` (HMAC with a shared secret held in a separately created Credential; async, input only) and `bearer-token` (async, sync, sync-streaming), verified by the Inbound Auth Proxy; one Runtime Agent per request, no fan-out (inputs §15.1, §15.2, §18.4) | Yes | More flexible Endpoint configuration (inputs §18.3) |
| Result retrieval or responses through `webhook` Endpoints | No (inputs §18.4) | Worker-specific responses by the Worker's own logic (out of scope) |
| Model reasoning effort as a dropdown populated from the per-model effort choices listed in the Helm values (`default` only for models without effort support) | Yes | Further choices as the runtime supports them (e.g. Claude effort once kagent supports it upstream) |
| Inline creation of Credentials from other forms (Endpoint, Model, Connection, GitRepository) | No (inputs §18.7; FR-047) | — |
| Inbound Auth Proxy built by this project | Yes (one proxy deployed) | Separate internal and external proxies (configurable, inputs §18.3); later replaced by plugging into another API gateway |
| Internal inbound auth: Keycloak/OIDC JWT; no-auth with hard-coded identity | No | Yes |
| Outbound calls as API calls through Connections | Yes | — |
| MCP servers (per supported pre-made Connection) | Only preset in the default AgentTemplate, not console-editable | Gradual migration from API calls to console-managed MCP |
| Skills (from S3/OCI, zip file) | Only preset in the default AgentTemplate, not console-editable | Console-managed Skills |
| Harness: one harness for all Workers, set in Helm values (own image layered on the kagent Go ADK image, adding `curl`, `jq`, …; inputs §15.5) | Yes | Per-Worker harness override (not planned for MVP) |
| Console object storage as ConfigMaps (kind in an annotation) behind a Storage Backend interface | Yes | CRDs or kro / Crossplane compositions |
| GitRepository via clone instructions in the system prompt | Yes | — |
| kagent workspaces for GitRepositories | No | When multi-repo workspaces are released (kagent 1.2) |
| CSI volumes | No | When available |
| Connector catalog | Withdrawn (2026-12-10 r2: no catalog; §4.11 is a to-do list of Connections) | — |
| Observability to Loki/Thanos/Tempo | Yes, from the start | Production-grade collector topology |

---

## 2. Personas

| Persona | Role | Goals | Typical actions |
|---|---|---|---|
| **Platform admin** | admin | Install and operate the console; control cost and access; manage secrets and external access. | Helm install; create Credentials, Models, Connections, GitRepositories, Endpoints; enable/disable Endpoints; set permission flags; rotate Credentials; review audit/telemetry. |
| **Developer** | user | Build and iterate on agents quickly. | Create Prompts and Workers; select Models/Connections/GitRepositories; subscribe Workers to Endpoints; copy Endpoint URLs and call agents outside the console (through the Inbound Auth Proxy); follow telemetry links; manage user-managed Credentials. |
| **Product owner (PO)** | user | Define agent behaviour and reuse good prompts; try agents. | Write and refine Prompts; try Runtime Agents via their Endpoint URLs with external clients; review results in telemetry. |
| **External system / caller** | (none in the console; authenticated by the Inbound Auth Proxy according to the Endpoint type) | Trigger Workers on events or call them. | Send webhook requests (HMAC-signed; async) or bearer-token calls (async, sync, sync-streaming) to Endpoint URLs, or call `open` Endpoints (async, sync, sync-streaming) (served by the Inbound Auth Proxy). |

admin ⊇ user: an admin can do everything a user can.

---

## 3. Use cases

Notation: "the console" means UI and API alike; every UI action has an API equivalent.
Common postcondition for every successful mutation (abbreviated **[GitOps]**): the change is
committed to the GitOps repo with the acting user's IdP subject in the commit message, an
audit entry is written, ArgoCD syncs it, and the object's status reflects sync/reconcile state
(FR-134, §8).

Actors of creation use cases (UC-2 to UC-5, UC-19) assume the **shipped** per-kind defaults
(adminEdit set for Model, Connection, GitRepository, Credential and Endpoint). These defaults are
configurable in the Helm values (inputs §18.6; FR-011, FR-012, FR-145): if an installer
configures a kind's default adminEdit as unset, users can create objects of that kind as well,
and the form pre-sets the configured defaults.

### UC-1 Admin bootstraps the console via Helm

* **Actor:** admin (platform operator).
* **Preconditions:** Kubernetes cluster with kagent, agentgateway, ArgoCD and ESO installed;
  an empty or existing GitOps repo; an IdP; telemetry backends reachable; secrets required by the
  console (target-cluster credential, GitOps git credential, cloud credentials, IdP client
  secret) already exist in secret/ESO.
* **Main flow:**
  1. Admin writes a Helm values file (§4.13): target cluster API endpoint and credential reference,
     GitOps repo URL and git credential ExternalSecret, cloud credential ExternalSecret, internal
     and, optionally, external base URL for Endpoint URLs (inputs §14.1, FR-141), ingress and DNS
     configuration for Endpoints (FR-176), the harness — this project's own harness image layered
     on the kagent Go ADK image (FR-077, FR-103; inputs §15.5) —, the list of available models
     with their effort choices (FR-056), the per-kind defaults (FR-145), the inbound proxy
     configuration (FR-188), IdP settings and admin group mapping (accepted 2026-12-10 r6, A-23),
     telemetry endpoints. (The former Helm reasoning switch, FR-055, is withdrawn 2026-12-10 r3.)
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
  * 4a. Authenticated person not in the admin group → signed in with the user role.
* **Postconditions:** console reachable through the configured ingress; health and telemetry
  visible; no console objects exist yet (or existing ones are loaded from the GitOps repo).

### UC-2 Admin creates a Credential

* **Actor:** admin.
* **Preconditions:** admin authenticated; secret/ESO store configured.
* **Main flow:**
  1. Admin opens Credentials → New.
  2. Enters name, description, type (`api-key`, `bearer-token`, `basic-auth`,
     `webhook-shared-secret`, `generic`; accepted 2026-12-10 r6, A-31), and the value source:
     enter a new value (console writes it to secret/ESO), where offered, let the console generate a random
     value (types `webhook-shared-secret` and `bearer-token`; MAY, FR-043), or reference an existing secret/ESO
     entry, whose value the console can then read (and, if permitted, overwrite) (decided, inputs
     §13.8; Q-6 resolved). This is the only place where Credentials are created (FR-047).
  3. Permission checkboxes are pre-set to the configured Credential kind defaults (shipped:
     adminEdit set, adminConnect and adminRelate unset; FR-011, FR-145); admin may change them.
  4. Admin saves; a console-generated value (if generated) is shown once (later reveals per FR-016).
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
* **Preconditions:** an inference Credential exists (created separately, UC-2; FR-047); the Helm
  values list at least one available model (FR-056).
* **Main flow:**
  1. Admin opens Models → New.
  2. Enters a free-form name of the admin's choosing (e.g., `alpha` or `fable`; the console
     neither generates nor constrains it beyond FR-030, inputs §16.1); **selects the model** from
     the list of available models in the Helm values (provider + model id, e.g. Anthropic
     `claude-fable-5-2`; FR-056); selects the reasoning **effort** from a dropdown populated with
     that model's effort choices from the Helm values (only `default` if the model lists none;
     FR-050, FR-054, inputs §18.1); enters the inference endpoint URL and token limit, and selects
     the inference Credential.
  3. Checkbox adminEdit is pre-set (configured Model kind default, FR-145); admin additionally
     ticks **Admin connect**.
  4. Admin saves; the console validates and commits.
* **Alternate / error flows:**
  * 2a. Name longer than the Model name limit (FR-030) → error explaining that the Runtime Agent
    id `<worker-name>-<model-name>` must fit a 63-character DNS label.
  * 2b. Selected Credential is adminConnect → allowed (admin).
  * 2c. Changing the selected model resets the effort to `default` when the previous effort is
    not among the new model's choices (proposed).
  * 4a. Inference endpoint unreachable → saved anyway; status shows a warning from an optional
    connectivity probe (proposed).
  * 4b. Model or effort not (or no longer) in the Helm model list → validation error on save
    (FR-056).
* **Postconditions:** **[GitOps]**; Model appears in all users' Model pickers; for users it is
  greyed out (adminConnect) with a tooltip "Only an admin can attach this Model".

### UC-4 Admin creates a Connection (outbound)

*Revised 2026-12-10 r2:* no Connector templates and no inbound webhook (inputs §14.1, §14.2);
Connections are outbound only. Inbound configuration is UC-19.

* **Actor:** admin.
* **Preconditions:** required Credentials exist; they are created separately as Credentials
  (UC-2). Creating a Credential inline from the Connection form is withdrawn (2026-12-10 r6:
  no inline Credential creation in the MVP, inputs §18.7; FR-047).
* **Main flow:**
  1. Admin opens Connections → New (e.g., to create one of the Connections on the to-do list,
     §4.11, such as a GitHub Actions Connection).
  2. Enters name, origin and allowed path/method rules, and binds Credentials to path rules.
  3. Admin saves; the console validates and commits.
* **Alternate / error flows:**
  * 2a. A path rule is malformed or overlaps another rule with a different Credential binding in
    an ambiguous way → validation error naming the rules.
  * 2b. No egress rules → validation error "Connection has no effect" (proposed).
* **Postconditions:** **[GitOps]**; Connection visible to users; attachable by users unless
  adminConnect set.

### UC-5 Admin creates a GitRepository

*Revised 2026-12-10 r2:* a GitRepository is a thin shell over a Connection (inputs §14.3); no
Connector variants, access modes or branch conventions.

* **Actor:** admin.
* **Preconditions:** git provider Credential exists (created separately, UC-2; no inline
  creation, FR-047).
* **Main flow:**
  1. Admin opens GitRepositories → New.
  2. Enters name and remote URL (e.g., a GitHub repository), and the Connection fields as for any
     Connection (origin, allowed path/method rules, Credential bindings).
  3. If the rules allow writing (e.g., push), the console shows a reminder that the admin is
     responsible for restricting pushes: configure branch rules in the repository and/or scope
     the token (inputs §13.9; FR-113). The console does not prescribe or enforce branch names.
  4. Saves.
* **Alternate / error flows:**
  * 2a. Remote URL does not match the Connection's origin → validation error.
  * 2b. Rules allow push but the Credential lacks push rights → detected only at runtime;
    status warning if an optional probe fails (proposed).
* **Postconditions:** **[GitOps]**; GitRepository selectable on Workers; Runtime Agents of Workers
  that select it receive clone instructions (FR-112).

### UC-6 User creates a Prompt

* **Actor:** user.
* **Preconditions:** authenticated.
* **Main flow:**
  1. User opens Prompts → New, enters name, description and text (Markdown/plain text).
  2. Permission checkboxes are shown unset and greyed out.
  3. User saves.
* **Alternate / error flows:**
  * 1a. Text exceeds the size limit of 64 KiB (decided, inputs §18.8; FR-060) → validation
    error.
  * 3a. Name taken → error.
* **Postconditions:** **[GitOps]**; Prompt available in every user's Prompt picker.

### UC-7 User creates a Worker

* **Actor:** user.
* **Preconditions:** at least the Prompts/Models/Connections/GitRepositories to be used exist.
* **Main flow:**
  1. User opens Workers → New and enters a name.
  2. Builds the system prompt chain: adds Prompt references and inline-text segments, reorders
     them by drag-and-drop; the live preview shows the rendered system prompt.
  3. Selects Connections (outbound) and subscribes the Worker to Endpoints (inbound, UC-21);
     adminConnect Connections and Endpoints are greyed out.
  4. Selects GitRepositories; adminConnect ones are greyed out.
  5. Selects a list of Models, e.g., `alpha` and `beta`; `fable` is greyed out. The form lists
     the Runtime Agents that will be created, one per selected Model, by id
     `<worker-name>-<model-name>`: for Worker `review`, `review-alpha` and `review-beta`
     (inputs §16.2). The harness is the single platform harness from the Helm values and is shown
     read-only (FR-077; the former admin harness override is withdrawn, 2026-12-10 r2).
  6. Withdrawn (2026-12-10 r4: mode chosen per request, constrained by Endpoint type). The Worker
     form has no invocation-mode choice (FR-089, FR-186; inputs §16.3).
  7. Saves.
* **Alternate / error flows:**
  * 5a. A derived Runtime Agent id exceeds 63 characters or collides with an existing Runtime
    Agent id (e.g., across different worker/model name splits) → validation error (FR-030,
    FR-072).
  * 7a. A selected resource became adminConnect between loading and saving → save rejected with
    a message naming the resource.
  * 7b. A referenced resource was deleted concurrently → save rejected.
  * 7c. No Models → UC-8.
* **Postconditions:** **[GitOps]**; one Runtime Agent per Model is deployed; Worker status shows
  per-Runtime-Agent readiness and each Runtime Agent's Endpoint URLs for its subscribed Endpoints
  (UC-18).

### UC-8 User saves a Worker with no Models

* **Actor:** user.
* **Main flow:**
  1. During UC-7 or an edit, the Models list is empty when the user clicks Save.
  2. The console shows a warning: "No Models selected — this Worker will have no runnable
     agents." with Save anyway / Cancel.
  3. User confirms; the Worker is saved.
* **Alternate flow:** 2a. User cancels → returns to the form.
* **Postconditions:** **[GitOps]**; Worker exists with zero Runtime Agents; no Endpoint URLs are
  shown (the Worker page repeats the explanation); its Endpoint subscriptions are kept but no
  Runtime Agent of it receives calls (any path naming one of its former Runtime Agent ids answers
  `404` at the Inbound Auth Proxy, FR-179); existing Runtime Agents (when Models were removed by an
  edit) are removed.

### UC-9 User invokes a Runtime Agent — Withdrawn

Withdrawn (2026-12-10: the console is purely for setup and does not invoke agents or keep
invocation history, inputs §13.6). Callers invoke Runtime Agents outside the console at the
Endpoint URLs shown by the console (UC-18), through the Inbound Auth Proxy → agentgateway →
Runtime Agent. Replaced by UC-18 (Endpoint URLs) and UC-15 (telemetry links).

### UC-10 External system triggers a Worker via a webhook Endpoint

*Revised 2026-12-10 r2:* webhooks are a type of Endpoint, no longer part of a Connection (inputs
§14.1). *Revised 2026-12-10 r3:* no fan-out — the request path names exactly one Runtime Agent
(inputs §15.1); `webhook` Endpoints serve **async** calls only (inputs §15.2). *Revised
2026-12-10 r6:* webhooks are input-only — no result retrieval through a `webhook` Endpoint
(inputs §18.4); the call path is proxy → agentgateway → kagent (inputs §18.3). The console's part
of this use case is configuration only (UC-19, UC-21); the request is handled entirely by the
Inbound Auth Proxy, agentgateway and the runtime.

* **Actor:** external system (e.g., GitHub).
* **Preconditions:** a `webhook` Endpoint exists with the flag for the caller's side set
  (`external` for GitHub); the Worker to be triggered subscribes to it and has a `Ready` Runtime
  Agent; the external system is configured with that Runtime Agent's Endpoint URL
  `<base-url>/<endpoint-name>/<runtime-agent-id>` (e.g.,
  `https://api.example.com/github/review-alpha`) and the shared secret; the Inbound Auth
  Proxy has loaded the Endpoint configuration (FR-181). To trigger several Workers, the external
  system is configured with several URLs (e.g., one GitHub hook per URL).
* **Main flow:**
  1. External system sends `POST` to the Endpoint URL with an HMAC signature of the body computed
     with the shared secret.
  2. Ingress routes the request to the **Inbound Auth Proxy**.
  3. The Inbound Auth Proxy resolves the Endpoint from the path, checks the payload size, verifies
     the HMAC signature with the Endpoint's Credential, then checks that the Runtime Agent named
     in the path exists and that its Worker subscribes to the Endpoint (check order: FR-179;
     FR-178), and forwards the call to agentgateway, passing any remainder of the path after the
     Runtime Agent id and the query string verbatim (FR-187).
  4. **agentgateway** enforces the Endpoint type's mode (step 3e) and converts the payload into
     a kagent A2A 1.0 `SendMessage` with `configuration.returnImmediately: true` (an **async**
     call, FR-180, FR-186) whose input message carries the payload; it rewrites the request into
     the kagent A2A `POST` for that one Runtime Agent, and the Endpoint is not part of the
     rewritten request (inputs §18.3; FR-088; Q-43 resolved r6). The Inbound Auth Proxy does not
     parse or convert the body.
  5. agentgateway responds `202 Accepted` with the runtime task ID (FR-180). *Conditional on the
     proxy fallback (`04` D-Q-39; Q-45):* if no task ID is available within the accept timeout
     (5 s), `202` with a proxy-generated delivery ID while the call completes (accepted
     2026-12-10 r6, A-02). The sender cannot retrieve the result through the Endpoint (inputs
     §18.4).
* **Alternate / error flows:**
  * 3a. Unknown or disabled Endpoint → `404`.
  * 3b. Payload exceeds the inbound payload limit of 1 MiB (decided, inputs §18.8; FR-190) →
    `413`.
  * 3c. Signature verification fails → `401`; counted in the proxy's metrics and logged.
  * 3d. Unknown Runtime Agent, or a Runtime Agent whose Worker does not subscribe to the Endpoint
    → `404`, identical to 3a, so subscriptions are not disclosed (inputs §15.1); checked only
    after successful authentication (FR-179). That 404 vs 401 reveals which Endpoints exist is
    accepted (inputs §13.10, applied to Endpoints; Q-25 resolved).
  * 3e. (agentgateway, after the proxy's checks 3a–3d) The request is an A2A sync or
    sync-streaming request, or a task operation (e.g. `GetTask`) → `400` with reason
    `modeNotAllowedForEndpointType` (decided, inputs §17; FR-186); a non-`POST` request (incl. an
    agent-card request) → `405` (accepted 2026-12-10 r6, A-03; FR-179).
  * 3f. *Conditional on the proxy fallback (`04` D-Q-39; Q-45):* duplicate delivery (same
    delivery-ID header within the proxy's cache window) → `202` with the original task ID, no
    new call (accepted 2026-12-10 r6, A-21). Without the fallback a redelivery creates a new
    task.
  * 4a. The addressed Runtime Agent is not available → `503`; external system may retry.
* **Postconditions:** the call is traced and logged by the Inbound Auth Proxy, agentgateway and
  the Runtime Agent with identity "endpoint:<endpoint-name>" (FR-192); nothing is recorded by the
  console. Results are visible in the runtime and in telemetry only; any response the Worker
  sends to the external system is Worker-specific logic and out of scope (inputs §18.4).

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
  * a. **adminEdit:** user opens Model `alpha` → form is read-only; Save/Delete hidden or
    disabled with tooltip "Only an admin can edit this resource". A direct API update/delete
    returns `403` with a machine-readable reason `adminEdit`.
  * b. **adminConnect:** in the Worker form, Model `fable` is greyed out and not selectable. A
    direct API save that references it returns `403` reason `adminConnect`.
  * c. **adminRelate:** a Worker has adminRelate set (adminEdit unset); its Prompt chain and its
    Model, Connection, GitRepository and Endpoint subscription lists show a lock icon and
    add/remove/reorder controls are
    disabled, while other fields (e.g., description) stay editable. An API save that changes any
    of those lists returns `403` reason `adminRelate`. Editing the text of an existing inline
    chain item stays possible (Worker adminEdit, FR-018). (adminRelate on a contained Prompt has no
    effect on the Worker's chain, FR-017.)
  * d. **Admin-only kind:** user opens a kind whose configured default has adminEdit set
    (shipped: Models, Connections, GitRepositories, Credentials, Endpoints; FR-012, FR-145) → no
    "New" button; API create returns `403` reason `adminOnlyKind`.
  * e. **Flags:** user's checkboxes are greyed out; an API request changing flags returns `403`
    reason `flagsAdminOnly`.
  * f. **Credential value:** user requests the value of an adminEdit Credential → `403`; UI shows
    "•••• (admin only)".
* **Postconditions:** nothing changed; denial audited and counted in metrics (FR-160).

### UC-13 User deletes a Worker

* **Actor:** user (or admin).
* **Preconditions:** Worker adminEdit unset (or actor is admin).
* **Main flow:**
  1. User clicks Delete; confirmation dialog lists the Runtime Agents and Endpoint subscriptions
     (with their Endpoint URLs) that will be removed.
  2. User confirms; the console removes the Worker's manifest in one commit. Runtime Agents are
     derived objects (not stored in git, ADR-001); the Runtime Adapter removes them after sync.
* **Alternate / error flows:**
  * 1a. Worker adminEdit set → Delete not available to users.
  * 1b. Worker has adminRelate set → deletion by a user is denied, because it would remove the
    contained lists the flag protects (decided, inputs §14.6; FR-021, Q-28 resolved).
  * 2a. In-flight agent tasks → they may be terminated by the runtime; the dialog warns.
* **Postconditions:** **[GitOps]**; Runtime Agents removed after sync; referenced Prompts/Models/
  Connections/GitRepositories/Endpoints unaffected (other Workers subscribed to its Endpoints keep
  their own Endpoint URLs); the Worker's Endpoint URLs return `404` at the Inbound Auth Proxy.

### UC-14 Credential rotation

* **Actor:** admin (or user for a user-managed Credential, UC-16).
* **Main flow:**
  1. Actor opens the Credential → Rotate. For a console-managed value, enters a new value or (for
     Credentials of type `webhook-shared-secret` or `bearer-token`) clicks Regenerate where offered (MAY, FR-043).
  2. The console writes the new value to secret/ESO (ESO PushSecret; mechanics Q-29). Git changes
     only if the reference changes (e.g., version annotation to trigger refresh, proposed).
  3. ESO refreshes the Kubernetes Secret; consumers (gateway credential injection, Model inference
     auth, Inbound Auth Proxy verification of Endpoint secrets/tokens) pick up the new value;
     Runtime Agents are restarted if the runtime requires it (proposed).
  4. For Endpoint secrets/tokens, the console shows the new value once and reminds the actor to
     update the external system or callers (using the Endpoint's external-system configuration
     URL where set, FR-170). The previous value stays accepted during an overlap window
     (`previous` value) (accepted 2026-12-10 r6, A-15; FR-044).
* **Alternate / error flows:**
  * 1a. Credential references a pre-existing provider entry → the console may write the new value
    to that entry (inputs §13.8; mechanics Q-29) or the rotation happens in the provider and the
    console offers "Force refresh".
  * 3a. Refresh fails → Credential status `Error`; dependents show a warning.
  * 4a. External system still uses the old secret/token after the overlap window → requests fail
    with `401` until updated. Alternative: rotate by subscribing to a second Endpoint (one Endpoint
    per token/secret) (accepted 2026-12-10 r6, A-15; Q-13).
* **Postconditions:** audit entry "credential rotated" (no value logged); dependents use the new value.

### UC-15 Open telemetry for a Worker or Runtime Agent

* **Actor:** user.
* **Main flow:**
  1. On a Worker or one of its Runtime Agents, user clicks "Traces", "Logs" or "Metrics".
  2. The console opens the configured telemetry backend UI (URL templates in Helm values; accepted 2026-12-10 r6, A-26)
     filtered by Worker or Runtime Agent and a default time range. The console does not list or
     store individual invocations.
  3. In the telemetry backend the user finds the calls of interest; a trace shows spans for
     Inbound Auth Proxy → agentgateway → Runtime Agent → model call(s) → egress gateway → external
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

### UC-18 User views a Runtime Agent's Endpoint URLs

*Revised 2026-12-10 r2:* URL form `<base-url>/<endpoint-name>/<runtime-agent-id>` (inputs §14.1).
*Revised 2026-12-10 r3:* one Runtime Agent per URL, modes per Endpoint type, verbatim
pass-through of trailing path and query (inputs §15.1–§15.3). *Revised 2026-12-10 r6:* the
remainder and query reach agentgateway, not the runtime (inputs §18.3).

* **Actor:** user.
* **Preconditions:** Worker has at least one Model and subscribes to at least one Endpoint; the
  internal base URL is configured in the Helm values (mandatory); the external base URL is
  optional (FR-141).
* **Main flow:**
  1. User opens the Worker; for each Runtime Agent and each subscribed Endpoint the console shows
     the Endpoint's name, type and enabled sides, the Runtime Agent's readiness, and its
     **internal** and/or **external** Endpoint URL (one per flag set on the Endpoint), e.g. base
     `https://api.example.com`, Endpoint `github`, Worker `review`, Model `alpha` →
     `https://api.example.com/github/review-alpha`, with a copy button, and the help text that
     the MVP runtime serves only the bare Endpoint URL (A2A 1.0 JSON-RPC: `SendMessage`,
     `SendStreamingMessage`, and `GetTask` for async results); the agent card is not exposed
     through Endpoints in the MVP (proposed, FR-189, Q-44); any further path segments and query
     string are passed to agentgateway, not to the runtime, and have no MVP use (accepted
     2026-12-10 r6, A-01; FR-187).
  2. The console also shows, per Endpoint, the invocation modes its type allows (`open`,
     `bearer-token`: async, sync, sync-streaming; `webhook`: async only; FR-186), so callers know
     which modes they may request.
  3. The user calls the agent from an external client or system; the call goes through the
     Inbound Auth Proxy (which authenticates the caller per Endpoint type) → agentgateway →
     Runtime Agent.
* **Alternate flows:**
  * 1a. Worker has no Models → no URLs; explanation as in UC-8.
  * 1b. Worker subscribes to no Endpoint → no URLs; hint "Subscribe to an Endpoint to make this
    Worker callable" (proposed).
  * 1c. A subscribed Endpoint is disabled (neither flag) → listed as "disabled", no URLs.
  * 1d. An Endpoint has `external` set but the external base URL is not configured → prevented at
    Endpoint save (FR-174); the internal base URL is mandatory (FR-141, FR-144; accepted
    2026-12-10 r6, A-19).
  * 1e. Runtime Agent not `Ready` → URL shown with the status reason.
* **Postconditions:** none (read-only).

### UC-19 Admin creates an Endpoint (open, webhook, bearer-token)

New 2026-12-10 r2 (inputs §14.1). *Revised 2026-12-10 r6:* no inline Credential generation
(inputs §18.7); Endpoint kind defaults come from the Helm values like any other kind (inputs
§18.6).

* **Actor:** admin (with the shipped Endpoint kind default; see the note at the top of §3).
* **Preconditions:** admin authenticated; for `webhook` and `bearer-token`, a Credential of type
  `webhook-shared-secret` or `bearer-token` exists (created separately, UC-2; FR-047); for
  `external`, the external base URL and ingress/DNS configuration exist in the Helm values.
* **Main flow:**
  1. Admin opens Endpoints → New, enters name and description and chooses the **type**:
     * `open` — no Credential; serves async, sync and sync-streaming calls;
     * `webhook` — serves async calls only (input only, inputs §18.4); the admin selects an
       existing Credential holding the shared secret, optionally adjusts the signature settings
       (GitHub-compatible defaults) and optionally enters the URL of the configuration page on
       the external system (FR-170);
     * `bearer-token` — serves async, sync and sync-streaming calls; the admin selects an existing
       Credential holding the token.
     The form shows the invocation modes the chosen type serves (inputs §15.2; FR-186).
     Generating a Credential from the Endpoint form is withdrawn (2026-12-10 r6: Credentials are
     created as Credentials, inputs §18.7).
  2. Admin sets the flags `internal` and/or `external` (default: `internal` only; accepted
     2026-12-10 r6, A-11).
  3. Permission checkboxes are pre-set to the configured Endpoint kind defaults (shipped:
     adminEdit set; FR-011, FR-145).
  4. Admin saves.
  5. After sync, the console has configured the ingress route for each enabled side and the
     side's DNS record exists (FR-176), and the Inbound Auth Proxy has loaded the Endpoint
     (FR-181).
* **Alternate / error flows:**
  * 1a. Name invalid, too long or reserved → validation error (FR-171).
  * 1b. `webhook`/`bearer-token` without a Credential, or `open` with one → validation error.
  * 1c. The chosen Credential is already used by another Endpoint → validation error (one
    Endpoint per token/secret, FR-173; accepted 2026-12-10 r6, A-11).
  * 2a. `open` with `external` set → warning "Anyone on the internet can call subscribed agents"
    (warning only; accepted 2026-12-10 r6, A-11).
  * 4a. Withdrawn (2026-12-10 r6: no secret generation in the Endpoint form, inputs §18.7).
  * 5a. Ingress/DNS update fails → Endpoint status `Error` with the reason.
* **Postconditions:** **[GitOps]**; Endpoint visible to users; users may subscribe Workers to it
  unless adminConnect is set; the Endpoint URLs of subscribed Workers' Runtime Agents appear on
  those Workers and on the Endpoint (UC-18, UI-22).

### UC-20 Admin disables and re-enables an Endpoint

New 2026-12-10 r2 (inputs §14.1).

* **Actor:** admin (or a user if the Endpoint's adminEdit was cleared).
* **Main flow:**
  1. Actor opens the Endpoint, clears both `internal` and `external`, and saves.
  2. The console shows the Endpoint as **disabled**; subscriptions and the Credential are kept.
  3. After sync, the Endpoint's ingress routes are removed (a side's DNS record only when no
     enabled Endpoint remains on that side, FR-176) and the Inbound Auth Proxy answers `404` for
     all its URLs, identical to unknown and non-subscribed paths (accepted 2026-12-10 r6, A-11;
     FR-174, FR-179).
  4. Later the actor sets one or both flags again; routes and URLs are restored.
* **Alternate flows:** 1a. Clearing only one flag → only that side's ingress route and URLs are
  removed.
* **Postconditions:** **[GitOps]**; no deletion of the Endpoint, its subscriptions or its Credential.

### UC-21 User subscribes a Worker to Endpoints

New 2026-12-10 r2 (inputs §14.1).

* **Actor:** user (or admin).
* **Preconditions:** the Worker's adminEdit and adminRelate are unset (or actor is admin).
* **Main flow:**
  1. In the Worker form, the user opens the Endpoints picker, which lists all Endpoints with type
     and enabled sides; adminConnect Endpoints are greyed out for users.
  2. User adds one or more Endpoints (0..n) and/or removes existing subscriptions, then saves.
  3. After sync, the Inbound Auth Proxy accepts paths `<endpoint-name>/<runtime-agent-id>` for each
     of the Worker's Runtime Agents on each newly subscribed Endpoint, and answers `404` for those
     of removed subscriptions (FR-178, FR-179); the Worker page shows the Endpoint URLs (UC-18).
* **Alternate / error flows:**
  * 2a. Worker adminRelate set → subscription list locked for users; API returns `403`
    `adminRelate`.
  * 2b. Endpoint adminConnect set → user cannot add it (`403` `adminConnect`); removing an existing
    subscription is governed only by the Worker's adminRelate.
  * 2c. Subscribing to a disabled Endpoint is allowed; the UI notes it is disabled.
* **Postconditions:** **[GitOps]**; each of the Worker's Runtime Agents is callable at its own
  Endpoint URL on every subscribed, enabled Endpoint; calls addressed to other Workers' Runtime
  Agents are not delivered to this Worker (no fan-out, inputs §15.1).

### UC-22 External caller calls a Worker through a bearer-token Endpoint (async / sync / sync-streaming)

New 2026-12-10 r2 (inputs §14.1). *Revised 2026-12-10 r3:* one Runtime Agent per request, no
fan-out; `bearer-token` Endpoints serve async, sync and sync-streaming, chosen by the caller per
request (inputs §15.1, §15.2). *Revised 2026-12-10 r5/r6:* mode chosen by the A2A 1.0 request
form (inputs §17, §18.9); call path proxy → agentgateway → kagent, async results via `GetTask` on
the bare Endpoint URL (inputs §18.3).

* **Actor:** external caller (a client or system outside the console) holding the token.
* **Preconditions:** a `bearer-token` Endpoint with the caller's side enabled; the Worker
  subscribes to it and has a `Ready` Runtime Agent; the caller knows the Endpoint URL (UC-18).
* **Main flow:**
  1. Caller sends an A2A 1.0 JSON-RPC `POST` (header `A2A-Version: 1.0`) to
     `<base-url>/<endpoint-name>/<runtime-agent-id>` (e.g.,
     `https://api.example.com/github/review-alpha`) with `Authorization: Bearer <token>`,
     selecting the mode by the request form (decided, inputs §17; FR-186): `SendMessage` with
     `configuration.returnImmediately: true` → async; `SendMessage` → sync;
     `SendStreamingMessage` → sync-streaming.
  2. The Inbound Auth Proxy resolves the Endpoint, checks the payload size, verifies the token
     against the Endpoint's Credential (constant-time), checks the Runtime Agent and the
     subscription (FR-178; order FR-179) and forwards to agentgateway, passing any remainder of the
     path after the Runtime Agent id and the full query string verbatim (FR-187). agentgateway
     rewrites the call into a kagent A2A request for that one Runtime Agent (FR-088).
  3. Depending on the requested mode:
     * **async:** the caller immediately receives the A2A Task (with its task ID) and later
       retrieves the result with A2A `GetTask` sent to the **same bare Endpoint URL** with the same
       token (no task sub-path; accepted 2026-12-10 r6, A-01); optionally the request carries a
       push-notification config, and the runtime calls the caller's URL back (a caller concern);
     * **sync:** the caller receives the complete answer in one response;
     * **sync-streaming:** the caller receives the answer incrementally (streamed
       progress/"thinking" events) until completion.
* **Alternate / error flows:**
  * 2a. Unknown/disabled Endpoint → `404`.
  * 2b. Payload larger than 1 MiB → `413` (FR-190).
  * 2c. Missing or wrong token → `401`.
  * 2d. Unknown Runtime Agent, or a Runtime Agent whose Worker does not subscribe to the Endpoint
    → `404`, identical to 2a (inputs §15.1).
  * 3a. Runtime Agent unavailable → `503`.
  * 3b. Concurrency limit reached (if configured, FR-070) → `429` for all modes, no queue
    (accepted 2026-12-10 r6, A-18).
  * 3c. `returnImmediately` may be honoured only when the runtime holds an accepted task; the
    runtime's behaviour is passed through (accepted 2026-12-10 r6, A-02).
* **Postconditions:** traced and logged by the Inbound Auth Proxy, agentgateway and the Runtime
  Agent with identity "endpoint:<endpoint-name>" (FR-192); nothing recorded by the console.

### UC-23 Caller calls a Worker through an open Endpoint (async / sync / sync-streaming)

New 2026-12-10 r2 (inputs §14.1). *Revised 2026-12-10 r3:* one Runtime Agent per request, no
fan-out; `open` Endpoints serve async, sync and sync-streaming, chosen by the caller per request
(inputs §15.1, §15.2). *Revised 2026-12-10 r5/r6:* A2A 1.0 request form (inputs §17, §18.9);
shared identity accepted (inputs §18.5).

* **Actor:** any caller that can reach the Endpoint's enabled side(s).
* **Preconditions:** an `open` Endpoint with at least one flag set; a subscribed Worker with a
  `Ready` Runtime Agent.
* **Main flow:**
  1. Caller sends an A2A 1.0 request to an Endpoint URL
     `<base-url>/<endpoint-name>/<runtime-agent-id>` of the open Endpoint, without credentials,
     selecting async, sync or sync-streaming by the request form as in UC-22 step 1 (decided,
     inputs §17; FR-186).
  2. The Inbound Auth Proxy resolves the Endpoint, checks the payload size, the Runtime Agent and
     the subscription (FR-178, FR-179), accepts the call without authentication and forwards it to
     agentgateway, passing any path remainder and the query string verbatim (FR-187); agentgateway
     rewrites it into a kagent A2A request for that one Runtime Agent (FR-088).
  3. Depending on the requested mode: **async** — A2A Task now, result retrieved later with
     `GetTask` on the same bare Endpoint URL; **sync** — complete answer in one response;
     **sync-streaming** — incremental answer with streamed progress/"thinking" events (FR-180,
     FR-186).
* **Alternate / error flows:**
  * 1a. Unknown/disabled Endpoint, unknown Runtime Agent or non-subscribed Worker → `404`.
  * 1b. Payload larger than 1 MiB → `413` (FR-190).
  * 1c. Optional per-source rate limit (off by default) → `429` (accepted 2026-12-10 r6, A-11;
    NFR-005).
  * 3a. Runtime Agent unavailable → `503`.
* **Postconditions:** traced and logged with identity "endpoint:<endpoint-name>" (no caller
  identity); all callers of the Endpoint share that identity and can therefore see each other's
  tasks — accepted; to differentiate callers, create several Endpoints (inputs §18.5; FR-192).
  Nothing recorded by the console.

---

## 4. Functional requirements

### 4.1 Identity and roles

* **FR-001** The console MUST authenticate every UI and API request via the identity provider
  (OIDC; accepted 2026-12-10 r6, A-23; Q-7). Unauthenticated requests are rejected, except health endpoints. Endpoint
  URLs (agent calls of all Endpoint types) are not served by the console; calls to them are
  authenticated by the Inbound Auth Proxy (FR-088, FR-179).
* **FR-002** Every authenticated person has role **user**. A person is additionally **admin** if
  the IdP asserts membership of the admin group configured in the Helm values (group claim;
  accepted 2026-12-10 r6, A-23; Q-7).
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
* **FR-011 Kind defaults (revised 2026-12-10 r6, inputs §18.6; supersedes the fixed list of
  inputs §3).** The default permission flags of every kind are **configured in the Helm values**
  (FR-145); they are not hard-coded. The chart ships these defaults: Model, Connection,
  GitRepository, Credential, Endpoint — adminEdit **set**, adminConnect and adminRelate unset;
  Worker, Prompt — all unset. Endpoint is handled like every other kind (no special cases).
  Defaults apply at creation; an admin may override them at creation time.
* **FR-012 Admin-only kinds (revised 2026-12-10 r6, inputs §18.6).** Resources of a kind whose
  **configured** default has adminEdit set can only be **created** by an admin, regardless of the
  flags requested. With the shipped defaults these are Model, Connection, GitRepository,
  Credential and Endpoint; an installer who sets a kind's default adminEdit to unset (e.g. for
  Endpoint or Credential) lets users create objects of that kind.
* **FR-013 Read.** All resources (including flags, associations and status) are visible to every
  user. The only hidden data are Credential values (FR-016).
* **FR-014 adminEdit.** If set, only an admin may update or delete the resource. Users see it
  read-only.
* **FR-015 adminConnect.** If set, only an admin may create a *new* association that points to the
  resource: attaching a Model, Connection, GitRepository or Prompt to a Worker, subscribing a
  Worker to an Endpoint (inputs §14.1), or binding a Credential to a Model/Connection/
  GitRepository/Endpoint (accepted 2026-12-10 r6, A-25; Q-3). Existing
  associations are unaffected by setting the flag later. adminConnect on a Worker has no effect in
  the MVP (nothing attaches Workers) (accepted 2026-12-10 r6, A-25).
* **FR-016 Credential value visibility.** If a Credential has adminEdit set, only an admin may see
  its value. If adminEdit is unset, any user may reveal the value via an explicit, audited
  "Reveal" action; values are never included in list/get responses (accepted 2026-12-10 r6, A-24;
  Q-5).
* **FR-017 adminRelate — rule (decided, inputs §13.5; Q-2 resolved).** Associations are
  **contains** relations, not peer relations: the **containing object** owns the association and
  its adminRelate flag governs it. The containment relations are:
  * a **Worker** contains its Prompt chain (Prompt references and inline text), its Model list, its
    Connection list, its GitRepository list and its **Endpoint subscription list** (inputs §14.1).
    Inline text is part
    of the Worker's own spec (not a relation to another object): its **content** is governed by the
    Worker's adminEdit, and the **chain composition** (adding, removing or moving any chain item,
    inline or Prompt reference) by the Worker's adminRelate (FR-018);
  * a **Connection** contains its Credential bindings;
  * a **Model** contains its inference Credential reference;
  * a **GitRepository** contains its Credential bindings (as a Connection);
  * an **Endpoint** contains its Credential reference (shared secret or token; none for `open`).

  If adminRelate is set on the containing object, users can see its contained lists but only an
  admin may change them. The contained object's flags do **not** govern the association
  (adminRelate on a Prompt, Model, Connection, GitRepository, Endpoint or Credential says nothing
  about the Workers or bindings that contain it); its adminConnect still governs whether a user may
  *add* it
  (FR-015).
* **FR-018 adminRelate — scope.** adminRelate on a containing object restricts **every** change to
  its contained lists: adding, removing, replacing and reordering items and changing association
  attributes. For the Prompt chain this includes adding, removing and moving inline-text items;
  editing the text of an existing inline item in place is a change of the Worker's own content and
  is governed by the Worker's adminEdit only (2026-12-10, `05` AS-2). Other fields of the object
  remain governed by adminEdit only. adminRelate is owned by containing objects (inputs §13.5): on
  kinds that contain nothing (Prompt, Credential) it has **no effect** — the field is kept, and the
  UI shows the checkbox disabled with a hint (decided, inputs §14.6). Inputs §3's example of a Credential "with
  adminEdit and adminRelate unset so a developer can manage it" is superseded accordingly (inputs
  §3 note): whether a developer may rebind it depends on the containing Model/Connection/
  GitRepository's adminRelate (UC-16).
* **FR-019 Composite checks.** A user change to a containing object's associations requires
  **all** of: containing object adminEdit unset (FR-014); containing object adminRelate unset
  (FR-017); for each added contained object, its adminConnect unset (FR-015).
* **FR-020 Changing a contained list** includes: adding an item; removing it; replacing the target;
  reordering (e.g., Prompt chain order); changing association attributes (e.g., the Credential
  binding's path rule or injection method; an Endpoint's Credential reference). The
  earlier per-item rule ("protected chain items keep their relative order") is withdrawn
  (2026-12-10: protection is per containing object, inputs §13.5).
* **FR-021 Deleting a containing object** that has adminRelate set removes its contained lists and
  is therefore admin-only (decided, inputs §14.6; Q-28 resolved). Deleting an object that is
  contained by another object is governed by FR-031.
* **FR-022 "Edit is edit."** Edits are not restricted to additions; any field may be changed by
  anyone permitted to edit.
* **FR-023** Every denial returns `403` with a machine-readable reason (`adminEdit`,
  `adminConnect`, `adminRelate`, `adminOnlyKind`, `flagsAdminOnly`, `credentialValue`) and the
  offending resource/association, and is counted in metrics. Admin-only actions independent of
  flags: creating objects of admin-only kinds (FR-012) and setting or clearing flags (FR-010).
  (The former reason for a per-Worker harness override is withdrawn, 2026-12-10 r2: no harness
  override in the MVP, inputs §14.5; FR-077.)

### 4.3 Common object rules

* **FR-030 Names.** Every object has a `name` matching `^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`, unique per
  kind. Maximum lengths (accepted 2026-12-10 r6, A-22; Q-1): Worker 40, Model 22, all other kinds
  63. This guarantees
  that every Runtime Agent id `<worker-name>-<model-name>` fits a 63-character DNS label
  (40 + 1 + 22 = 63). The Model's effort is **not** part of the id (inputs §15.3). Endpoint names
  follow the same rules; see FR-171 for the Endpoint URL path.
* **FR-031 Deletion when referenced.** A Prompt, Model, Connection, GitRepository, Endpoint or
  Credential that
  is referenced by any other object MUST NOT be deleted; the console lists the referencing objects
  (no cascade); the request is rejected with `409` (accepted 2026-12-10 r6, A-24; Q-8). A Worker can always
  be deleted subject to FR-014/FR-021.
* **FR-032 Names are immutable** after creation (accepted 2026-12-10 r6, A-22; Q-1). "Rename" is copy + delete.
* **FR-033 Common fields:** name, description (optional, ≤ 1024 chars, proposed), labels (optional,
  proposed), flags, created-by/updated-by (IdP subject, derived from git history, proposed),
  status (FR-134, §8).
* **FR-034 Concurrency.** Updates carry the version the client loaded; if the object changed since,
  the update is rejected with `409` and the UI offers reload/diff (accepted 2026-12-10 r6, A-28;
  Q-16).
* **FR-035 Referential validation.** Saving an object that references a non-existent object is
  rejected.

### 4.4 Credential

* **FR-040 Fields:** name, description, type (`api-key`, `bearer-token`, `basic-auth`,
  `webhook-shared-secret`, `generic`; accepted 2026-12-10 r6, A-31), value source (new value
  written by the console — entered or generated, FR-043 | reference to an existing secret/ESO
  entry; both supported, decided, inputs §13.8; Q-6 resolved), flags, status (resolved / error,
  last refreshed).
* **FR-041** The value is stored only in secret/ESO. Git holds only a reference (the Credential
  object naming the secret/ESO store and key; ADR-005). The value never appears in git, logs, traces, metrics, audit entries,
  error messages or API list/get responses.
* **FR-042** Value write is write-only for anyone who cannot see it (a user cannot overwrite an
  adminEdit Credential anyway, since that is an edit).
* **FR-043 (revised 2026-12-10 r6, inputs §18.7).** Shared secrets for `webhook` Endpoints and
  tokens for `bearer-token` Endpoints are Credentials of type `webhook-shared-secret` and
  `bearer-token`, created as Credentials (UC-2) before the Endpoint refers to them (FR-173). For
  these types the Credential form MAY let the console generate the value (proposed: ≥ 256 bits
  from a CSPRNG, shown once) instead of entering it; the same applies to Regenerate on rotation
  (UC-14). The former generation of a Credential while creating an Endpoint is withdrawn
  (2026-12-10 r6, FR-047).
* **FR-044 Rotation.** A Credential's value can be replaced (or regenerated, FR-043) by anyone
  permitted to edit it; dependants pick up the new value without editing them (UC-14). For
  Credentials used by Endpoints, the previous value stays accepted by the Inbound Auth Proxy during
  an overlap window (`previous` value), for webhook secrets and bearer tokens alike (accepted
  2026-12-10 r6, A-15; Q-13).
* **FR-045** Credential deletion is blocked while referenced (FR-031); deleting a console-managed
  Credential also deletes the value from secret/ESO (accepted 2026-12-10 r6, A-24; Q-8).
* **FR-046 Read and write of values (decided, inputs §13.8).** The console both **reads and
  writes** Credential values, including entries that already exist in the secret provider: an
  admin may reference an existing entry and/or write a new value. The mechanism is ESO —
  **PushSecret** for writes, **ExternalSecret** for reads. Detailed mechanics (e.g., how the
  console reads an existing entry's value for reveal, ownership and deletion policy of pre-existing
  entries, required provider permissions) are to be revisited (Q-29).
* **FR-047 No inline Credential creation (new 2026-12-10 r6, inputs §18.7).** In the MVP,
  Credentials are created only as Credentials (UC-2). The forms of other kinds (Endpoint, Model,
  Connection, GitRepository) only **select** existing Credentials; they offer no "create" or
  "generate Credential" action.

### 4.5 Model

* **FR-050 Fields (revised 2026-12-10 r6, inputs §18.1):** name (free-form, chosen by the admin;
  never generated by the console and not required to encode provider or effort — inputs §16.1;
  only the name rules of FR-030 apply); **model** (provider + model id, selected from the list of
  available models in the Helm values, FR-056; e.g., `claude-haiku-5-5`, `claude-sonnet-5-5`,
  `claude-opus-5-5`, `claude-fable-5-2`); inference endpoint URL; **effort** (reasoning effort;
  required; chosen from a dropdown populated with the selected model's effort choices from the
  Helm values; a model without effort choices offers only `default`); token limit (positive
  integer, max output tokens); inference Credential (reference to an existing Credential, FR-047);
  flags. The effort is set on the Model create/edit form and is **not** part of the Runtime Agent
  id (inputs §15.3). (Supersedes the `low`/`medium`/`high`/absent values of inputs §14.6 and the
  "`default` only" rule of inputs §15.4.)
* **FR-051** Models are created by admins; the set of Models is not fixed by the product. Model
  names are **free-form and chosen by the admin**; the console never generates them, proposes no
  naming convention and does not require a name to describe provider, model id or effort
  (revised 2026-12-10 r4, inputs §16.1; Q-19 resolved). Example set (Claude models currently offer
  only effort `default`, FR-054): `alpha` (Claude Haiku, attachable by users), `beta` (Claude
  Sonnet, attachable by users), `fable` (Claude Fable, adminConnect).
* **FR-052** Editing a Model re-deploys every Runtime Agent derived from it. Changing a Model's
  effort (or any other field) does not change Runtime Agent ids or Endpoint URLs, because the id
  uses only the Model name (inputs §15.3, §16.1).
* **FR-053** A Runtime Agent's egress to its Model's inference endpoint is implicitly allowed and the
  inference Credential is injected by the runtime from the Model's runtime configuration, not
  exposed to the agent (accepted 2026-12-10 r6, A-30). Inference calls are made by the runtime
  and are **not** routed through agentgateway; nothing is added on top of the runtime's model
  configuration (decided, inputs §18.2; the former per-Model gateway route, including as a future
  option, is withdrawn 2026-12-10 r6).
* **FR-054 Reasoning effort applied (revised 2026-12-10 r6, inputs §18.1; supersedes §13.3,
  §14.6, §15.4).** The Runtime Adapter maps a Model's effort to the reasoning setting the runtime
  supports for the model's provider (in kagent: the ModelConfig provider field, e.g. OpenAI
  `reasoningEffort`). Effort `default` sets no effort parameter; the provider's default behaviour
  applies. The console never injects provider parameters itself. Background (kagent research
  2026-12-10): kagent's ModelConfig has a reasoning field only for OpenAI (`reasoningEffort`) and
  none for Anthropic, so Claude models currently offer only `default`; effort is kept as a field
  regardless (inputs §18.1). Claude effort support in kagent upstream is work owned by the
  product owner (Q-37; accepted 2026-12-10 r6, A-09).
* **FR-055** Withdrawn (2026-12-10 r3: the Helm switch for reasoning is no longer needed — the only
  effort value is `default`, which sends no thinking/effort parameters; further values follow
  upstream kagent support, inputs §15.4; FR-054, Q-37).
* **FR-056 Available models and effort choices (new 2026-12-10 r6, inputs §18.1).** The Helm
  values list the **available models** (provider + model id) and, per model, the **effort
  choices** offered in the Model form. The shipped choices reflect what the runtime's model
  configuration supports per provider (kagent ModelConfig; e.g. the OpenAI `reasoningEffort`
  values); a model with no effort support lists none and offers only `default`. The console
  rejects a Model whose model or effort is not in this list. A Model whose model or effort is
  later removed from the list shows status `Error` with a reason until edited (proposed, Q-42).

### 4.6 Prompt and prompt chaining

* **FR-060 Prompt fields:** name, description, text (UTF-8, at most **64 KiB**; decided, inputs
  §18.8), flags.
* **FR-061** A Prompt contains only text; it cannot reference other Prompts in the MVP, so chains
  cannot form cycles (accepted 2026-12-10 r6, A-26; Q-9).
* **FR-062 Chain.** A Worker's system prompt is an ordered list of items; each item is either a
  Prompt reference or inline text. The order is user-defined and significant.
* **FR-063 Rendering.** The rendered system prompt is the concatenation of the items in order,
  separated by a blank line (`"\n\n"`) (accepted 2026-12-10 r6, A-26). In the MVP the console
  appends system-generated, read-only sections after the chain: Connection usage (FR-102) and
  GitRepository instructions (FR-112) (accepted 2026-12-10 r6, A-27).
* **FR-064** The same Prompt MAY appear more than once in a chain; the UI warns about duplicates
  (proposed).
* **FR-065 Preview.** The Worker form shows a live rendered preview with each segment annotated by
  its source (Prompt name, inline, or system-generated), total character count and an estimated
  token count (proposed). The preview is available for read-only Workers too.
* **FR-066** Editing a Prompt updates the rendered system prompt of every referencing Worker on the
  next sync (UC-17). Prompt references are by name (latest version); pinning versions is not in the
  MVP (accepted 2026-12-10 r6, A-26).
* **FR-067** Rendered system prompt size limit 256 KiB, and a cap on the number of distinct
  Prompts per chain (`05` DM-INV-21); exceeding either blocks save (accepted 2026-12-10 r6, A-26).

### 4.7 Worker and its Runtime Agents (one per Model)

* **FR-070 Fields:** name; system prompt chain; Connections (outbound); GitRepositories; Endpoint
  subscriptions (0..n Endpoints, FR-177); Models (zero or more; unordered); optional maximum
  concurrent calls per Runtime Agent — when reached, calls in every mode get `429`, nothing is
  queued (accepted 2026-12-10 r6, A-18; Q-10); flags. Invocation-mode field: Withdrawn
  (2026-12-10 r4: mode chosen per request, constrained by Endpoint type; inputs §16.3, FR-089,
  FR-186). (The harness override field is withdrawn, 2026-12-10 r2, FR-077.) The
  Worker also carries defaults for runtime agent
  templates (the default AgentTemplate, FR-079), which the Runtime Adapter maps; they are not
  editable in the MVP UI.
* **FR-071 One Runtime Agent per Model — Worker fan-out to Models (revised 2026-12-10 r3/r4,
  inputs §15.3, §16.2).** A Worker's Models are a **list**. For each selected Model the console
  deploys exactly one Runtime Agent whose **id** is `<worker-name>-<model-name>`. Example: Worker
  `review` with Models `alpha` and `beta` → two Runtime Agents, `review-alpha` and `review-beta`
  (the Model's effort is not part of the id). Each Runtime Agent is configured with the Worker's rendered
  system prompt, Connections, GitRepositories, the platform harness (FR-077) and that Model, and
  made reachable through the Worker's subscribed Endpoints (FR-175). Each Runtime Agent serves the
  invocation modes allowed by the Endpoint type through which it is called (FR-186).
* **FR-072 Collision check.** Because names may contain dashes, two pairs could produce the same
  Runtime Agent id (Worker `a-b` + Model `c` vs Worker `a` + Model `b-c`). The console MUST reject
  a Worker save that would create a duplicate Runtime Agent id (accepted 2026-12-10 r6, A-22;
  Q-1). (Creating a Model
  cannot collide, because a new Model has no Worker associations yet.)
* **FR-073 Zero Models.** A Worker with no Models can be saved after a warning (UC-8); it has no
  Runtime Agents and no Endpoint URLs are shown; its Endpoint subscriptions are kept, and calls
  addressed to it return `404` at the Inbound Auth Proxy (FR-179).
* **FR-074 Diffing.** Adding a Model creates its Runtime Agent; removing a Model deletes its Runtime
  Agent; any other change updates all Runtime Agents of the Worker. The change is one GitOps commit
  of the Worker manifest; Runtime Agents are derived in-cluster and never committed (ADR-001).
* **FR-075 Status.** Worker status aggregates: GitOps sync state and per-Runtime-Agent readiness
  (`Pending`, `Ready`, `Error` with reason).
* **FR-076 Delete.** Deleting a Worker deletes all its Runtime Agents, its Endpoint subscriptions
  and the inbound routes for them.
* **FR-077 Harness (revised 2026-12-10 r2, inputs §13.1, §14.5; r3, inputs §15.5).** All Runtime
  Agents use **one harness**, set in the Helm values: the multi-provider **kagent harness**, run
  from **this project's own harness image**, layered on the kagent Go ADK image (`golang-adk`) and
  adding `curl`, `jq` and other tools agents need (FR-103). There is **no per-Worker harness override in the MVP**: the earlier admin-only
  override (and with it the Claude/Codex harness choice per Worker) is withdrawn (Q-32 resolved).
  The Worker form shows the platform harness read-only.
* **FR-078 Endpoint URLs.** For each Runtime Agent the console displays one Endpoint URL per
  subscribed Endpoint and per side (`internal` / `external`) enabled on it (FR-175).
* **FR-079 Default AgentTemplate (inputs §13.2).** MCP tools and Skills MAY be preset in the default
  AgentTemplate, configured by the admin/platform (Helm values or platform manifests, proposed).
  They are shown in a read-only panel using console wording — the only exemption from NFR-010
  (accepted 2026-12-10 r6, A-16) — and are **not editable in the console**; console-managed MCP
  servers and Skills remain "not yet".

### 4.8 Invocation (outside the console) and endpoints

The console is purely for setup (inputs §13.6): it does not invoke Runtime Agents and keeps no
invocation history. FR-080 to FR-086 are withdrawn accordingly.

* **FR-080** Withdrawn (2026-12-10: the console does not invoke agents; who may call an agent is
  decided by the Inbound Auth Proxy according to the Endpoint type, FR-172). Q-4 resolved.
* **FR-081** Withdrawn (2026-12-10: sync request/response is served by the runtime via the inbound
  auth proxy, not the console; FR-186).
* **FR-082** Withdrawn (2026-12-10: sync-streaming is served by the runtime via the inbound auth
  proxy, not the console; FR-186).
* **FR-083** Withdrawn (2026-12-10: no console invocation history; async results are retrieved from
  the runtime through the Inbound Auth Proxy with A2A `GetTask`, not on `webhook` Endpoints,
  FR-180). Q-17 resolved.
* **FR-084** Withdrawn (2026-12-10: there is no console invocation UI; invocation modes are served
  by the runtime and enforced by agentgateway per Endpoint type, FR-186).
* **FR-085** Withdrawn (2026-12-10: trace context originates at the Inbound Auth Proxy, FR-151).
* **FR-086** Withdrawn (2026-12-10: concurrency limits are enforced by the runtime / agentgateway,
  not the console; Q-10; r6: not by the Inbound Auth Proxy, which does authentication only).
* **FR-087** Withdrawn (2026-12-10 r2: the URL form `<base-url>/<worker-name>-<model-name>` of
  inputs §13.7 is replaced by the Endpoint URL `<base-url>/<endpoint-name>/<runtime-agent-id>`,
  inputs §14.1, §15.1, with the Runtime Agent id `<worker-name>-<model-name>`; see FR-175).
* **FR-088 Call path (decided, inputs §13.6, §14.1, §14.4; revised 2026-12-10 r6, inputs
  §18.3).** Callers reach Runtime Agents only through an **Endpoint**, and every call — internal
  and external alike — takes the same path:
  1. **Inbound Auth Proxy** (built by this project for the MVP, FR-185; later replaced by an API
     gateway): authentication only — it resolves the Endpoint and side, enforces the 1 MiB
     payload limit (FR-190), authenticates the call according to the Endpoint's type (FR-172),
     checks that the addressed Runtime Agent's Worker subscribes to the Endpoint (FR-178),
     strips credential and identity headers (FR-191), and forwards the call, including the path
     remainder and query string (FR-187), unchanged to agentgateway; it does not parse the body;
  2. **agentgateway**: processes the full URL path and query string and performs any further
     actions — it enforces the modes and methods the Endpoint type serves (FR-186, FR-179),
     converts `webhook` payloads into an async A2A 1.0 `SendMessage` and answers `202` (FR-180),
     and rewrites the request into a correct kagent A2A `POST` for the one addressed Runtime
     Agent; the Endpoint is not a runtime concept and is removed in the rewrite (Q-43 resolved
     r6);
  3. **kagent controller**, which serves the Runtime Agent (no fan-out, inputs §15.1).
  Caller authentication is defined by the Endpoint types (Q-31 superseded).
* **FR-089** Withdrawn (2026-12-10 r4: mode chosen per request, constrained by Endpoint type).
  The Worker has no invocation-mode setting (inputs §16.3, resolving Q-40); the caller chooses
  async, sync or sync-streaming per request within what the Endpoint type allows (FR-186). The
  optional per-Runtime-Agent concurrency limit is unaffected (FR-070, Q-10).

### 4.9 Connection (outbound)

Revised 2026-12-10 r2: a Connection is **outbound only**; all inbound configuration moved to
Endpoint (inputs §14.1, §4.16). FR-095 to FR-100 and FR-104 are withdrawn accordingly.

* **FR-090 Fields:** name; **egress**: origin (scheme + host + optional port), list of
  rules {path pattern (prefix or exact match, accepted 2026-12-10 r6, A-31; glob/regex deferred, DM-Q-4), HTTP methods, Credential binding (optional:
  Credential + injection method such as `Authorization: Bearer`, custom header, basic auth)};
  flags. (Revised 2026-12-10 r2: the connector/template fields and the inbound webhook fields are
  removed, inputs §14.1, §14.2.)
* **FR-091 Deny by default.** A Runtime Agent may reach only: its Models' inference endpoints, and
  origins/paths/methods allowed by its Worker's selected Connections and GitRepositories. All other
  egress is denied and logged.
* **FR-092 Path rules.** A request is allowed if it matches at least one rule's origin, path and
  method. When several rules match, the most specific path wins (longest prefix, proposed); the
  winning rule's Credential is injected.
* **FR-093 Multiple Connections per origin.** Several Connections MAY target the same origin with
  different path rules and Credentials. If a Worker selects two Connections whose rules overlap on
  the same origin with different Credentials, the Worker save is rejected as ambiguous (accepted
  2026-12-10 r6, A-17; Q-27).
* **FR-094 Credential injection.** Credentials bound to rules are injected by the egress path; the
  Runtime Agent never receives the secret value.
* **FR-095** Withdrawn (2026-12-10 r2: inbound configuration is no longer part of a Connection;
  `webhook` is an Endpoint type, and `open` and `bearer-token` are added, inputs §14.1; see
  FR-170, FR-172).
* **FR-096** Withdrawn (2026-12-10 r2: the Webhook ID and Helm default Webhook ID are replaced by
  the Endpoint name in the Endpoint URL, inputs §14.1; see FR-175).
* **FR-097** Withdrawn (2026-12-10 r2: the webhook URL `…/webhooks/<connection>/<webhook-id>` is
  replaced by the Endpoint URL, inputs §14.1; see FR-175).
* **FR-098** Withdrawn (2026-12-10 r2: verification is defined per Endpoint type; see FR-179).
* **FR-099** Withdrawn (2026-12-10 r2: dispatch is defined for Endpoints; since r3 each call goes
  to the one Runtime Agent named in the path, no fan-out; see FR-178, FR-180).
* **FR-100** Withdrawn (2026-12-10 r2: reload now covers Endpoint configuration; see FR-181).
* **FR-101** Changing a Connection updates all Runtime Agents of Workers that use it.
* **FR-102 Agent-visible addresses** (accepted 2026-12-10 r6, A-27; Q-23). The console tells each Runtime Agent, in a
  system-generated read-only section of its rendered system prompt, the agent-visible base URL of
  every attached Connection/GitRepository origin, the allowed paths/methods, and how to call them
  (the Runtime Adapter defines the address scheme). Without it agents cannot use Connections while
  MCP is not in the MVP.
* **FR-103 Agent capabilities** (requirement decided, inputs §13.4; revised 2026-12-10 r2 with
  verified facts; harness image decided r3, inputs §15.5). Runtime Agents MUST be able to make HTTP requests and run git; these are
  required for "API calls through Connections" and for FR-112. Verified facts (kagent harness
  research 2026-12-10, kagent main @573be104):
  * The default kagent harness is the Go ADK image `golang-adk` (Alpine 3.24, `apk add bash
    ca-certificates git`, runs as UID 65532). Its built-in agent tools are file
    read/write/edit/list/grep, bash and ask_user — **there is no HTTP tool**.
  * Available binaries: bash, sh/ash, git, BusyBox `wget` (HTTPS via `ssl_client`), `nc`, awk,
    sed, base64. **Not available:** curl, python3, node, go, perl, jq, openssl. No interpreted
    language beyond shell is available.
  * The inputs §13.4 assumption "the harness image has `curl`" is **false** for the stock image
    (`git` is present). Fallback (a) — installing tools in a preparation step before the golden
    image/snapshot — **does not exist**: there is no pre-snapshot setup or package-install hook
    (golden preparation only does a git checkout). Fallback (b) — an image layer — is the
    available path: a custom image (`FROM golang-adk` + `apk add …`) set as the Harness workload
    image.
  * **Decided (2026-12-10 r3, inputs §15.5; Q-38 resolved):** this project builds and uses its
    **own harness image**, layered on the kagent Go ADK image (`FROM golang-adk` + `apk add …`),
    adding the tools agents need — `curl` and `jq` (accepted 2026-12-10 r6, A-08; built in CI per
    kagent release from the digest-pinned base) —
    and set as the harness image in the Helm values (FR-077, FR-142; the kagent Harness workload
    image must be pinned by digest). Agents therefore make HTTP requests with `curl`; the BusyBox
    `wget` workaround and its method limits are no longer blocking (Q-39 obsolete). The generated
    instructions (FR-102, FR-112) MUST only rely on tools present in the configured image
    (proposed).
* **FR-104** Withdrawn (2026-12-10 r2: replaced by FR-182, which states the same rule for
  Endpoints).
* **FR-105 Connection is outbound only (decided, inputs §14.1).** A Connection carries no inbound
  configuration; inbound calls are configured exclusively through Endpoints (§4.16). A Worker's
  Connection list therefore only grants egress.
* **FR-106 Per-Runtime-Agent egress authorization (moved from the glossary entry "Gateway token",
  2026-12-10 r6).** The egress path MUST identify which Runtime Agent sends each request and allow
  it only the Connections and GitRepositories of its Worker. The identifying secret is generated
  per Runtime Agent by the Runtime Adapter, stored via secret/ESO, injected by the runtime into the
  agent's egress requests, never visible to the agent and never in git (`06` §2.4).

### 4.10 GitRepository

* **FR-110 (revised 2026-12-10 r2, inputs §2, §14.3).** A GitRepository is a **thin shell over a
  Connection** (a Connection specialisation): it has the Connection fields (origin, egress rules,
  Credential bindings; edited as for any Connection) plus the **remote URL**. Its only addition
  is the clone instructions of FR-112. There are no access-mode variants, no derived egress rules
  and no branch conventions; what the agent may do (read, push) follows from the egress rules and
  the Credential's scope.
* **FR-111** GitRepositories are selected on Workers separately from Connections; adminConnect and
  adminRelate apply as for Connections (the Worker contains its GitRepository list; the
  GitRepository contains its Credential bindings; FR-017).
* **FR-112 MVP behaviour.** For each GitRepository on a Worker, the console appends system-prompt
  instructions telling the Runtime Agent to obtain an up-to-date clone of the remote (clone if
  absent, otherwise fetch and reset to the remote's default branch) before working, through the
  egress path with injected Credentials. This is slow but works (accepted 2026-12-10 r6, A-27;
  one instruction form per GitRepository, default branch from `origin/HEAD`, no branch field).
* **FR-113 Write-access reminder (decided, inputs §13.9, §14.2; Q-14 resolved).** When an admin
  configures a GitRepository that can write (its rules allow push; proposed detection: write
  methods on the git push path), the console reminds them to set branch rules in the repository
  and/or scope the token (UC-5, UI-18); enforcement is the admin's responsibility. The console
  does not prescribe, assign or enforce branch names; Workers do not get their own branches.
* **FR-114 Future behaviour.** When multi-repo workspaces are available (kagent 1.2), the Runtime
  Adapter maps GitRepositories to workspaces and stops appending clone instructions; the
  GitRepository object model does not change.

### 4.11 Initial Connections to create (to-do list)

Revised 2026-12-10 r2 (inputs §14.2): there is **no Connector catalog** and no Connection
templates; there is only the Connection object. FR-120 and FR-121 are withdrawn.

* **FR-120** Withdrawn (2026-12-10 r2: no Connector catalog / templates, inputs §14.2).
* **FR-121** Withdrawn (2026-12-10 r2: no templates, so no template references or upgrades,
  inputs §14.2).

The table below is **informational, not a requirement**: it lists the Connections an admin
intends to create early on with the console (inputs §9), each as an ordinary Connection (or
GitRepository).

| Connection to create | Scope noted in inputs §9 | Initial target |
|---|---|---|
| Git provider (as GitRepositories) | read via API; read via git; read/write via git | GitHub |
| CI/CD | read-only; read-only + submit/trigger pipeline (distinction not enforced for now) | GitHub Actions |
| Kubernetes cluster | read-only, no secrets | EKS |
| Issues | read-only | GitHub Issues |
| Observability | Loki + Tempo + Thanos together, plus Alertmanager | — |
| Elasticsearch | API key; read-only keys pre-made, more on request; each key a separate Connection; repo memory in an ES index (r/w per index) | — |
| SonarQube | — | — |
| Nexus | — | — |
| Container registry | read-only | GHCR |
| Cloud provider | restricted read-only | AWS |

Idea recorded for the read/write git Connection only (not a system requirement, inputs §14.2):
restrict pushes to a dedicated branch prefix, with branch-create allowed.

### 4.12 Storage and GitOps

* **FR-130** Every console object is persisted as one of: (1) a Kubernetes manifest in the GitOps
  repo, synced by ArgoCD; (2) an entry in the Helm values file; (3) a secret in secret/ESO. The
  console has no other persistent store. In the MVP, console objects (Worker, Model, Connection,
  Endpoint, GitRepository, Prompt, Credential reference) are stored as **ConfigMaps**, with the console kind
  carried in an annotation (decided, inputs §13.11 / ADR-001; annotation key and layout are defined
  in the design documents).
* **FR-131** Each successful mutation produces exactly one commit (multi-object changes, such as a
  Worker save that adds or removes Runtime Agents, are one commit). The commit message includes the action, object kind/name and the
  acting user's IdP subject (format as in `05` §8, accepted 2026-12-10 r6, A-31; e.g.
  `<verb> <kind>/<name> by <idp-subject>` plus a trailer line `Console-Actor: <idp-subject>`).
* **FR-132** Secret values are never committed. Git holds only references (Credential manifests;
  ADR-005). The console MUST scan outgoing commits for values it knows to be secret and
  refuse the commit on a match (proposed).
* **FR-133** The console relies on ArgoCD automatic sync; it MAY request an immediate refresh after
  committing (proposed).
* **FR-134 Status** of every object reflects: `Committed` (in git, not yet synced) →
  `Syncing` (ArgoCD OutOfSync/Progressing) → `Synced` → `Ready` (runtime reconciled) or `Degraded`/
  `Error` with reason; additionally `Deleting` (deletion committed, runtime cleanup in progress) and
  `Unknown` (cluster state cannot be read) (accepted 2026-12-10 r6, A-28; Q-16); an object not
  synced within 10 minutes shows `Error` with reason `SyncTimeout`. The commit SHA and ArgoCD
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
  (ExternalSecret); the **internal** base URL for Endpoint URLs (FR-175); the ingress and DNS
  configuration the console needs to expose Endpoints on each side (ingress classes, DNS
  zones/providers, etc.; FR-176; inputs §14.1); the inbound proxy configuration (FR-188); the
  harness (single, FR-077) with this project's own harness image (FR-103; inputs §15.5); the list
  of available models with their effort choices (FR-056); the per-kind defaults (FR-145; shipped
  values in the chart). (The Helm reasoning switch, FR-055, is withdrawn 2026-12-10 r3.) The
  **external** base URL is **optional** (accepted 2026-12-10 r6, A-19): when it is not set,
  Endpoints cannot have the `external` flag (FR-174) and no external Endpoint URLs are displayed.
  (Revised 2026-12-10 r2: the default Webhook ID is removed, inputs §14.1.)
* **FR-142** Values SHOULD include (proposed): IdP issuer/client id and client-secret reference;
  admin group name; secret/ESO store reference for console-managed Credentials; OTLP endpoint and
  resource attributes; telemetry UI link templates; runtime adapter selection (`kagent`) and
  target namespace; default AgentTemplate presets (MCP tools,
  Skills; FR-079); Inbound Auth Proxy settings (FR-185, FR-188; the webhook accept timeout and
  dedupe window only with the proxy fallback, `04` D-Q-39, Q-45); limits (timeouts; the Prompt and inbound payload limits are fixed by FR-060 and
  FR-190).
* **FR-143 Ingress profiles.** Dev: Cloudflare tunnel → kind cluster on a home machine. MVP: cloud
  API gateway (AWS API Gateway) → agentgateway on an EC2 instance running kind.
* **FR-144** The console validates values on startup and reports misconfiguration by name (UC-1).
  Withdrawn Helm keys are rejected with a message naming the replacement key; a harness image
  without a digest is an error in the MVP profile and a warning in dev (accepted 2026-12-10 r6,
  A-08).
* **FR-145 Per-kind defaults (new 2026-12-10 r6, inputs §18.6).** The Helm values specify, for each
  console kind, the default permission flags (adminEdit, adminConnect, adminRelate) and other
  per-kind defaults where sensible (e.g., the Endpoint flags on create, FR-174). The chart ships
  sensible defaults (FR-011) so that installers change only what they care about. The configured
  defaults pre-set the create forms (UI-3) and decide which kinds are admin-only (FR-012).

### 4.14 Observability

* **FR-150** The console, the Inbound Auth Proxy, Runtime Agents and agentgateway emit correlated
  telemetry: logs → Loki, metrics → Thanos (Prometheus remote write), traces → Tempo. Dev uses a
  single OpenTelemetry Collector.
* **FR-151** W3C trace context is propagated from the Inbound Auth Proxy (calls of every Endpoint
  type) through
  agentgateway, the Runtime Agent and the egress gateway to external systems. Console API
  requests have their own traces.
* **FR-152** Logs are structured and include trace ID, span ID, Worker, Runtime Agent, Model,
  Connection (for egress), Endpoint (for inbound calls), runtime task ID (for agent calls) and (for
  console actions) IdP subject (proposed field set).
* **FR-153 Metrics** (proposed minimum): agent calls by Endpoint/Worker/Runtime Agent/mode/outcome
  and latency histograms (emitted by the Inbound Auth Proxy / runtime); tokens in/out per Model;
  egress requests by Connection/outcome (allowed/denied); Endpoint requests by Endpoint/type/outcome
  (incl. authentication failures and `404`s; Inbound Auth Proxy) and requested mode / mode
  rejections (agentgateway); console
  API denials by reason; GitOps commit-to-sync latency.
* **FR-154** The UI links each Worker and Runtime Agent to the telemetry backends (traces, logs,
  metrics) filtered by Worker / Runtime Agent (UC-15). The console does not list individual
  invocations.
* **FR-155** Telemetry MUST NOT contain secret values; prompt and response content logging is
  configurable (default: off in logs, on in traces truncated to 4 KiB; accepted 2026-12-10 r6,
  A-26; Q-21).

### 4.15 Audit

* **FR-160** Console audit entries are written for: every create/update/delete; flag changes;
  Credential value reveals, writes, rotations; authorization denials; login (proposed). Calls
  arriving at Endpoints are not console actions; they are logged by the Inbound Auth Proxy (and
  agentgateway).
* **FR-161** Audit entries contain timestamp, actor (IdP subject), action, object kind/name,
  outcome, trace ID, commit SHA where applicable — never secret values.
* **FR-162** Audit entries are emitted as structured logs to Loki with a dedicated stream label
  (`stream=audit`; accepted 2026-12-10 r6, A-29; Q-18); GitOps commit history is the authoritative
  change audit.

### 4.16 Endpoint (inbound)

New 2026-12-10 r2 (inputs §14.1); revised 2026-12-10 r3 (inputs §15.1–§15.3) and r6 (inputs
§18.3–§18.9). An Endpoint is a first-class console kind for **inbound** calls; Connection is
outbound only (FR-105). Each request
path selects exactly one Endpoint and one Runtime Agent; there is no fan-out (Q-34 resolved).

* **FR-170 Fields.** name; description; **type** (`open` | `webhook` | `bearer-token`, FR-172);
  **Credential** reference (required for `webhook` and `bearer-token`, absent for `open`,
  FR-173); flags **`internal`** and **`external`** (FR-174); for `webhook`, the signature
  settings (per Endpoint, GitHub-compatible defaults, FR-172) and an optional URL of the
  configuration page on the external system, used as a reminder link on rotation (accepted
  2026-12-10 r6, A-11); permission flags (adminEdit, adminConnect, adminRelate; defaults FR-011,
  FR-145).
* **FR-171 Name.** Endpoint names follow FR-030 (DNS-label rules: `^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`,
  unique among Endpoints, immutable). Maximum length 63 (accepted 2026-12-10 r6, A-11). The name is one path
  segment of the Endpoint URL; together with the Runtime Agent id segment
  `<worker-name>-<model-name>` (≤ 63, FR-030) the path prefix `<endpoint-name>/<runtime-agent-id>`
  is at most 127 characters and always a valid URL path (any further segments: FR-187). Where the Runtime Adapter needs a single derived Kubernetes name from
  both (e.g., for a route), it shortens it deterministically (e.g., hash suffix; design item).
  Names that collide with paths reserved by the Inbound Auth Proxy — `healthz`, `livez`,
  `readyz`, `metrics` — are rejected (accepted 2026-12-10 r6, A-11).
* **FR-172 Types and authentication (decided, inputs §14.1).** The Inbound Auth Proxy authenticates
  each call according to the Endpoint type:
  * `open` — no authentication; serves **async**, **sync** and **sync-streaming** calls;
  * `webhook` — serves **async** calls only and is input-only (FR-180); HMAC-SHA256 signature
    over the raw request body computed with the shared secret held in the Endpoint's Credential;
    signature header and prefix configurable per Endpoint with GitHub-compatible defaults;
    optional replay window (accepted 2026-12-10 r6, A-11, A-21; Q-12);
  * `bearer-token` — `Authorization: Bearer <token>` compared with the token held in the
    Endpoint's Credential; serves **async**, **sync** and **sync-streaming** calls.
  Comparisons are constant-time (NFR-005). Modes per type: inputs §15.2 (supersedes the "sync and
  sync-streaming" of §14.1 for `bearer-token`); FR-186. All three types identify callers at the
  same level — per Endpoint (FR-192).
* **FR-173 One Endpoint per token/secret (decided, inputs §14.1).** An Endpoint refers to exactly one
  Credential (or none for `open`). A Worker that must accept several bearer tokens or several
  webhook shared secrets subscribes to one Endpoint per token/secret. The console rejects an
  Endpoint whose Credential is already referenced by another Endpoint (accepted 2026-12-10 r6,
  A-11). The Credential is selected from existing Credentials of the matching type; it is created
  beforehand as a Credential (FR-043, FR-047).
* **FR-174 internal / external flags (decided, inputs §14.1).** Both set, or either one set, are
  normal: the Endpoint is exposed on the internal and/or external side. **Neither set disables
  the Endpoint without deleting it** (subscriptions and Credential — including its
  materialisation for the Inbound Auth Proxy, for fast re-enabling — are kept; UC-20; accepted
  2026-12-10 r6, A-07). A disabled
  Endpoint accepts no calls: `404` at the Inbound Auth Proxy, identical to an unknown Endpoint, an
  unknown Runtime Agent or a non-subscribed Worker (FR-179); its status is `Ready` with
  `Enabled=False` (accepted 2026-12-10 r6, A-11).
  `external` cannot be set when no external base URL is configured (FR-141; accepted 2026-12-10
  r6, A-19). Default on create: `internal` set, `external` unset (accepted 2026-12-10 r6, A-11;
  configurable as a per-kind default, FR-145).
* **FR-175 Endpoint URL (decided, inputs §14.1, §15.1, §15.3).** The URL of a Runtime Agent through
  an Endpoint is `<base-url>/<endpoint-name>/<runtime-agent-id>`, with the Runtime Agent id
  `<worker-name>-<model-name>` (FR-071), where `<base-url>` is the internal or external base URL
  from the Helm values (FR-141), for each side enabled on the Endpoint. Example: base
  `https://api.example.com`, Endpoint `github`, Worker `review`, Model `alpha` →
  `https://api.example.com/github/review-alpha`. The path selects exactly one Endpoint and
  one Runtime Agent; any further path segments and the query string are passed to agentgateway
  verbatim (FR-187); `<base-url>/<endpoint-name>` alone is **not** an agent address (no fan-out,
  inputs §15.1). All A2A 1.0 methods, including `GetTask` for async results, are sent to the bare
  Endpoint URL (FR-189). The console displays these URLs on the Worker (per Runtime Agent and subscribed
  Endpoint) and on the Endpoint (per subscribed Runtime Agent) (UC-18, UI-17, UI-22).
* **FR-176 Ingress and DNS (decided, inputs §14.1; DNS automation accepted 2026-12-10 r6, A-12).**
  From each Endpoint's flags the console (via the Runtime Adapter / platform configuration)
  configures one **ingress route per (Endpoint, enabled side)**, using the ingress and DNS
  configuration in the Helm values. Because the Endpoint name is a path segment, **DNS records are
  per side hostname**, not per Endpoint: the side's record is published (external-dns) into the
  side's DNS zone while at least one route exists on that side and removed with the last one;
  without DNS configuration for a side, its record is created once by the platform and the
  console reports DNS as not managed. Clearing a flag removes that side's ingress route. Internal
  side: an internal Gateway with DNS when the platform has one, otherwise the internal base URL
  points directly at the proxy Service (dev default); a side without chart-managed ingress reports
  its ingress state as externally managed (accepted 2026-12-10 r6, A-13). Mechanics: `04`, `06`.
* **FR-177 Worker subscriptions (decided, inputs §14.1, §13.5).** A Worker subscribes to **0..n**
  Endpoints. The Worker contains its Endpoint subscription list: changing it is relate-edit
  governed by the Worker's adminRelate (FR-017); adding an Endpoint requires the Endpoint's
  adminConnect to be unset for users (FR-015, FR-019).
* **FR-178 Single-target routing and subscription check (revised 2026-12-10 r3, inputs §15.1;
  replaces the former duplication requirement of r2).** Each call is delivered to exactly the one
  Runtime Agent named in its path; the Inbound Auth Proxy does **not** duplicate calls to other
  subscribed Workers or to the Worker's other Runtime Agents. A Worker must subscribe to an
  Endpoint for its Runtime Agents to be callable through it; a path naming a Runtime Agent whose
  Worker does not subscribe to the Endpoint is rejected with `404` (FR-179).
* **FR-179 Rejections (revised 2026-12-10 r3, inputs §15.1; r5, inputs §17; r6).** An unknown
  Endpoint, a disabled Endpoint (FR-174), an unknown Runtime Agent id, or a Runtime Agent whose
  Worker does not subscribe to the Endpoint → `404`, with identical responses in all these cases
  so that subscriptions are not disclosed; failed authentication on a known Endpoint → `401`
  (inputs §13.10 applied to Endpoints; Q-25 resolved); payload larger than 1 MiB → `413`
  (FR-190); a requested mode that the Endpoint type does not serve (e.g., sync on a `webhook`
  Endpoint) → `400` with reason `modeNotAllowedForEndpointType` (decided, inputs §17; FR-186); a
  non-`POST` request on a `webhook` Endpoint → `405` (accepted 2026-12-10 r6, A-03). The checks
  run in this order (accepted 2026-12-10 r6, A-10; `06` §6.4; `04` §4.3.4 proxy error model):
  **Inbound Auth Proxy** (authentication only, inputs §18.3) — (1) unknown or disabled Endpoint,
  or Endpoint not enabled on the side → `404`; (2) payload size → `413`; (3) authentication →
  `401`; (4) unknown Runtime Agent or Worker not subscribed → `404`; then **agentgateway** —
  (5) mode / method on the Endpoint type → `400` / `405` (Q-43 resolved r6). So the subscription
  `404` is returned only after successful authentication, and unauthenticated callers cannot
  probe subscriptions. Proxy failures are logged and counted by the proxy; mode / method
  rejections by agentgateway (FR-153).
* **FR-180 Response semantics (revised 2026-12-10 r3, inputs §15.2; r6, inputs §18.4).** The
  caller receives the response of the one addressed Runtime Agent: **async** → the A2A Task with
  its task ID immediately; **sync** → the complete answer in one response; **sync-streaming** →
  the answer streamed incrementally. Which modes are available depends on the Endpoint type
  (FR-186). Q-35 resolved (no duplication, so no aggregation or partial-delivery semantics).
  * On `open` and `bearer-token` Endpoints, async results are retrieved with A2A `GetTask` on the
    same bare Endpoint URL with the same credentials (FR-189); the runtime's `returnImmediately`
    behaviour is passed through (accepted 2026-12-10 r6, A-02).
  * **`webhook` Endpoints are input-only** (decided, inputs §18.4): agentgateway answers `202
    Accepted` with the runtime task ID. *Conditional on the proxy fallback (`04` D-Q-39; Q-45):*
    if none arrives within the accept timeout (5 s, configurable), `202` with a proxy-generated
    delivery ID while the call completes (accepted 2026-12-10 r6, A-02), and duplicate
    deliveries are answered with the original task ID (A-21, UC-10 3f); with the conversion in
    agentgateway (design intent) neither is available in the MVP (`06` GAP-38). No result retrieval and no task operations are offered through a `webhook` Endpoint
    (FR-179); results are visible in the runtime and in telemetry. A caller that needs results or
    sync/streaming communication uses an `open` or `bearer-token` Endpoint. Responses a Worker
    sends by its own logic are Worker-specific and out of scope.
* **FR-181 Reload.** The Inbound Auth Proxy reloads its Endpoint configuration (Endpoints, types,
  flags, subscriptions, the Runtime Agent ids of subscribed Workers, Credential values) when it changes (on
  GitOps changes or secret/ESO refresh) without restart. The console's responsibility is to
  publish that configuration (via its stored objects and secret/ESO); the hand-over format is a
  design item. A new configuration is applied after a bounded wait for referenced Secrets; an
  Endpoint whose Secret is still missing answers `503` while all others use the new configuration
  (accepted 2026-12-10 r6, A-06). (Replaces FR-100.)
* **FR-182 No console-side inbound handling.** The console UI/API does not receive, verify,
  route or dispatch calls to Endpoints; it only configures Endpoints and subscriptions and
  displays the resulting URLs. (Replaces FR-104.)
* **FR-183 Deletion.** An Endpoint to which Workers subscribe is referenced and MUST NOT be deleted
  (FR-031); the console lists the subscribing Workers. Disabling (FR-174) is the non-destructive
  alternative. Deleting an Endpoint does not delete its Credential (FR-045 applies separately)
  (accepted 2026-12-10 r6, A-11).
* **FR-184 Endpoint contains its Credential.** The Endpoint's Credential reference is a contained
  association (FR-017): changing it is governed by the Endpoint's adminRelate and adminEdit;
  referencing a Credential requires the Credential's adminConnect to be unset for users (FR-015).
* **FR-185 Inbound Auth Proxy (decided, inputs §14.4).** The Inbound Auth Proxy is **built by this
  project** for the MVP, as a separate deployable (not part of the console UI/API), configured from
  console objects and secret/ESO. After the MVP it is replaced by plugging into another API
  gateway; the Endpoint object model MUST NOT depend on proxy-specific concepts so that the
  replacement does not change it (NFR-010). Q-30 resolved.
* **FR-186 Invocation modes per Endpoint type (new 2026-12-10 r3, inputs §15.2).** `open` and
  `bearer-token` Endpoints serve **async**, **sync** and **sync-streaming** calls; `webhook`
  Endpoints serve **async** calls only. The caller chooses the mode per request within what the
  Endpoint type allows, through the A2A 1.0 request form (decided, inputs §17; Q-41 resolved r5):
  `SendMessage` with `configuration.returnImmediately: true` → async; `SendMessage` → sync;
  `SendStreamingMessage` → sync-streaming; a plain webhook `POST` on a `webhook` Endpoint → async.
  A mode the type does not serve → `400` `modeNotAllowedForEndpointType`, enforced by
  agentgateway, not by the Inbound Auth Proxy (FR-088, FR-179; Q-43 resolved r6). The Worker has
  no invocation-mode setting (inputs §16.3; FR-089 withdrawn r4). The console shows the modes each Endpoint serves on the Endpoint form and detail page and
  next to each Endpoint URL (UI-17, UI-21, UI-22).
* **FR-187 Path remainder and query string (new 2026-12-10 r3, inputs §15.3; revised 2026-12-10
  r6, inputs §18.3).** The Inbound Auth Proxy uses only `<endpoint-name>/<runtime-agent-id>` for
  authentication and passes **every path segment after the Runtime Agent id** and the **full
  query string verbatim to agentgateway** (not decoded, re-encoded, reordered, filtered or
  stripped). agentgateway processes the full path and query string but does **not** pass the
  remainder or the query string to kagent: the rewritten kagent request is the plain A2A `POST`
  for the Runtime Agent (FR-088). Example: `https://api.example.com/github/review-alpha/x/y?a=1`
  reaches agentgateway with remainder `/x/y` and query `a=1`; kagent receives neither. The MVP
  defines **no** remainders or query strings (they are reserved for later use by agentgateway),
  but the proxy MUST support passing them. Task retrieval is **not** a sub-path: async results
  use A2A `GetTask` on the bare Endpoint URL (accepted 2026-12-10 r6, A-01). Whether a trailing
  slash or an empty remainder is normalised is a design item (proposed: passed as received).
* **FR-188 Inbound proxies per side (new 2026-12-10 r6, inputs §18.3).** The Helm values can
  configure **two** Inbound Auth Proxies, one for the **internal** and one for the **external**
  side (the internal side uses a different DNS zone). The MVP deploys **one** proxy serving both
  enabled sides. More flexible Endpoint configuration follows after the MVP.
* **FR-189 A2A 1.0 only (new 2026-12-10 r6, inputs §18.9).** All agent calls through Endpoints
  use A2A **1.0** as served by the runtime: JSON-RPC `POST` to the bare Endpoint URL with header
  `A2A-Version: 1.0`; methods `SendMessage`, `SendStreamingMessage`, `GetTask`, `CancelTask`
  (and the other A2A 1.0 task methods the runtime serves); `configuration.returnImmediately` for
  async; push-notification configs for callbacks, delivered by the runtime directly to the
  caller. The agent card is **not exposed through Endpoints in the MVP** (proposed r6, pending
  product-owner confirmation, Q-44): agentgateway passes no path remainder to kagent (FR-187), so
  `<Endpoint URL>/.well-known/agent-card.json` is answered `404` on `open` / `bearer-token`
  Endpoints and `405` on `webhook` Endpoints (FR-179); callers configure the Endpoint URL
  directly as the A2A interface URL. Documents and UI text use only A2A 1.0 names.
* **FR-190 Inbound payload limit (new 2026-12-10 r6, inputs §18.8).** The maximum inbound request
  payload on every Endpoint type is **1 MiB**; larger payloads → `413` (FR-179). A `webhook`
  Endpoint MAY set a lower per-Endpoint limit (proposed).
* **FR-191 Header stripping (new 2026-12-10 r6; accepted 2026-12-10 r6, A-05).** On every
  Endpoint type the Inbound Auth Proxy removes `Authorization`, webhook signature headers,
  `Cookie` and client-supplied identity headers before forwarding; a `webhook` Endpoint's
  "include headers" setting never copies them into the input message.
* **FR-192 Caller identity per Endpoint (new 2026-12-10 r6, inputs §18.5; accepted A-04).** The
  proxy forwards one identity per Endpoint (`endpoint:<endpoint-name>`). All callers of one
  Endpoint share it — and with it runtime tasks and sessions; for `open` Endpoints that is
  everyone who can reach the Endpoint. This is accepted: callers that must be distinguished use
  separate Endpoints (one Credential each, FR-173), the same level of identification as for the
  other types. Per-caller identity comes after the proxy is replaced (FR-185).

---

## 5. Permission matrix

Legend: **Y** allowed, **N** denied, **—** not applicable. "Flag" is the flag that governs the
action. "user (flag unset)" / "user (flag set)" refer to that flag on the relevant resource. Where
two resources are involved, FR-019 applies (all conditions must hold). Read access for all kinds
is unconditional. For **create**, the flag is the **configured kind default** adminEdit (FR-011,
FR-012, FR-145); "(default set)" and "(default unset)" name the chart's shipped defaults.

| Kind | Action | Governing flag | admin | user (flag unset) | user (flag set) |
|---|---|---|---|---|---|
| Worker | create | configured kind default adminEdit (default unset) | Y | Y | N |
| Worker | read | — | Y | Y | Y |
| Worker | update | adminEdit | Y | Y | N |
| Worker | delete | adminEdit | Y | Y | N |
| Worker | delete with adminRelate set | adminRelate (decided, inputs §14.6; FR-021) | Y | — | N |
| Worker | connect (attach Worker elsewhere) | adminConnect | — (no effect in MVP) | — | — |
| Worker | relate-edit (change its Prompt chain, Model list, Connection list, GitRepository list, Endpoint subscription list) | adminRelate on the Worker (containing object) | Y | Y | N |
| Worker | invoke Runtime Agent | Withdrawn (2026-12-10: the console does not invoke agents) | — | — | — |
| Worker | view Endpoint URLs | — | Y | Y | Y |
| Worker | set harness override | Withdrawn (2026-12-10 r2: no harness override in the MVP, inputs §14.5; FR-077) | — | — | — |
| Worker | subscribe to an Endpoint (add to its Endpoint subscription list) | adminRelate on the Worker (relate-edit) + adminConnect on the Endpoint (FR-177) | Y | Y (both unset) | N (either set) |
| Worker | unsubscribe from an Endpoint | adminRelate on the Worker (relate-edit; the Endpoint's flags do not block removal) | Y | Y | N |
| Worker | change flags | — | Y | N | N |
| Prompt | create | configured kind default adminEdit (default unset) | Y | Y | N |
| Prompt | read | — | Y | Y | Y |
| Prompt | update | adminEdit | Y | Y | N |
| Prompt | delete (if unreferenced) | adminEdit | Y | Y | N |
| Prompt | connect (add to a Worker chain) | adminConnect on the Prompt (+ Worker relate-edit) | Y | Y | N |
| Prompt | relate-edit | — (a Prompt contains nothing; its place in a chain is governed by the containing Worker's adminRelate) | — | — | — |
| Prompt | change flags | — | Y | N | N |
| Model | create | configured kind default adminEdit (default set: admin-only) | Y | Y | N |
| Model | read | — | Y | Y | Y |
| Model | update | adminEdit (default set) | Y | Y | N |
| Model | delete (if unreferenced) | adminEdit | Y | Y | N |
| Model | connect (attach to a Worker) | adminConnect on the Model (+ Worker relate-edit) | Y | Y | N |
| Model | relate-edit (change its inference Credential reference) | adminRelate on the Model (containing object) | Y | Y | N |
| Model | change flags | — | Y | N | N |
| Connection | create | configured kind default adminEdit (default set: admin-only) | Y | Y | N |
| Connection | read | — | Y | Y | Y |
| Connection | update (rules) | adminEdit (default set) | Y | Y | N |
| Connection | delete (if unreferenced) | adminEdit | Y | Y | N |
| Connection | connect (attach to a Worker) | adminConnect on the Connection (+ Worker relate-edit) | Y | Y | N |
| Connection | relate-edit (change its Credential bindings) | adminRelate on the Connection (containing object) | Y | Y | N |
| Connection | change flags | — | Y | N | N |
| GitRepository | create | configured kind default adminEdit (default set: admin-only) | Y | Y | N |
| GitRepository | read | — | Y | Y | Y |
| GitRepository | update | adminEdit (default set) | Y | Y | N |
| GitRepository | delete (if unreferenced) | adminEdit | Y | Y | N |
| GitRepository | connect (attach to a Worker) | adminConnect on the GitRepository (+ Worker relate-edit) | Y | Y | N |
| GitRepository | relate-edit (change its Credential bindings) | adminRelate on the GitRepository (containing object) | Y | Y | N |
| GitRepository | change flags | — | Y | N | N |
| Endpoint | create | configured kind default adminEdit (default set: admin-only) | Y | Y | N |
| Endpoint | read (incl. subscribers and URLs) | — | Y | Y | Y |
| Endpoint | update (type, description, signature settings, external-system URL) | adminEdit (default set) | Y | Y | N |
| Endpoint | enable / disable (set or clear `internal` / `external`) | adminEdit (an update) | Y | Y | N |
| Endpoint | delete (if no Worker subscribes) | adminEdit | Y | Y | N |
| Endpoint | connect (subscribe a Worker to it) | adminConnect on the Endpoint (+ Worker relate-edit) | Y | Y | N |
| Endpoint | relate-edit (change its Credential reference) | adminRelate on the Endpoint (containing object) | Y | Y | N |
| Endpoint | change flags (adminEdit / adminConnect / adminRelate) | — | Y | N | N |
| Credential | create | configured kind default adminEdit (default set: admin-only) | Y | Y | N |
| Credential | read metadata | — | Y | Y | Y |
| Credential | view secret value | adminEdit (default set) | Y | Y (audited reveal; accepted 2026-12-10 r6, A-24) | N |
| Credential | update / rotate value | adminEdit | Y | Y | N |
| Credential | delete (if unreferenced) | adminEdit | Y | Y | N |
| Credential | connect (bind to Model/Connection/GitRepository/Endpoint) | adminConnect on the Credential (accepted 2026-12-10 r6, A-25) (+ container relate-edit) | Y | Y | N |
| Credential | relate-edit | — (a Credential contains nothing; unbind/rebind is governed by the containing Model/Connection/GitRepository/Endpoint's adminRelate) | — | — | — |
| Credential | change flags | — | Y | N | N |

Notes:

1. *(Revised 2026-12-10 r6, inputs §18.6.)* For Model, Connection, GitRepository, Endpoint and
   Credential, "user (flag unset)" for update/delete occurs when an admin has explicitly cleared
   adminEdit on the object (e.g., UC-16) or when the object was created under a configured kind
   default with adminEdit unset. "user (flag unset)" for **create** occurs only when the installer
   has configured that kind's default adminEdit as unset (FR-012). All kinds — Endpoint included —
   follow the same rules; there are no kind-specific exceptions.
2. "connect" by a user also requires the containing object (Worker, or the Model/Connection/
   GitRepository/Endpoint binding a Credential) to be editable by the user (adminEdit unset) and
   its adminRelate unset (FR-019).
3. "relate-edit" (any change to a contained list: add, remove, replace, reorder, change attributes)
   is governed only by adminRelate on the **containing** object (FR-017, inputs §13.5), and also
   requires the containing object to be editable (adminEdit unset). Flags of the contained object
   never block removing it; its adminConnect blocks adding it.
4. *(New 2026-12-10 r3.)* Invocation modes are not a permission: whoever can reach an Endpoint
   URL and passes the Endpoint type's authentication may request any mode the type serves
   (`open`, `bearer-token`: async, sync, sync-streaming; `webhook`: async only; FR-186). Changing
   an Endpoint's type is an Endpoint update (adminEdit) and changes the modes for every subscribed
   Worker; subscribing a Worker (connect + relate-edit) makes **each** of its Runtime Agents
   callable at its own URL on that Endpoint — no other Worker receives those calls (no fan-out,
   inputs §15.1). A path naming a non-subscribed Worker's Runtime Agent answers `404` (FR-179).

---

## 6. UI requirements (feature level)

* **UI-1 Navigation.** Sections: Workers, Prompts, Models, Connections, Endpoints,
  GitRepositories, Credentials. (The former "Activity/Invocations" section is withdrawn,
  2026-12-10: no console invocation history; the former catalog section is withdrawn, 2026-12-10
  r2: no Connector catalog.) Header shows the signed-in identity and role badge
  (admin/user).
* **UI-2 Lists.** Each kind has a searchable, sortable list with name, description, flag icons
  (lock for adminEdit, plug-with-shield for adminConnect, chain-lock for adminRelate — proposed),
  status/sync indicator, last change (who/when, from git), and "used by" count for referenceable
  kinds. "New" is shown only when the role may create the kind.
* **UI-3 Forms.** Every form has, next to the Save button, three checkboxes "Admin edit",
  "Admin connect", "Admin relate". For users they are always greyed out but show the current state;
  for admins they are enabled and pre-set to the configured kind defaults on create (FR-145).
* **UI-4 Read-only rendering.** When the user may not edit a resource, the form is shown read-only
  with an explanation ("Only an admin can edit this resource").
* **UI-5 Pickers.** Pickers for Models, Connections, GitRepositories, Endpoints, Prompts and Credentials list
  all resources; adminConnect items are greyed out and unselectable for users with a tooltip.
  Already-attached adminConnect items remain shown and selected.
* **UI-6 Protected associations.** When the containing object has adminRelate set, its contained
  lists (Worker: Prompt chain, Models, Connections, GitRepositories, Endpoint subscriptions;
  Model/Connection/GitRepository/Endpoint: Credential bindings or reference) show a lock and have
  add/remove/reorder/edit controls disabled for users,
  with the explanation "This object's relations can only be changed by an admin". The text of
  existing inline chain items stays editable if the Worker's adminEdit is unset (FR-018). On
  Prompt and Credential forms the "Admin relate" checkbox is shown disabled with the hint that it
  has no effect on kinds that contain nothing (FR-018; decided, inputs §14.6).
* **UI-7 Worker form.** Name field with live validation and derived Runtime Agent ids; prompt
  chain editor (add Prompt / add inline text / drag-to-reorder / remove); live rendered preview
  (FR-065); Connections picker (outbound); GitRepositories picker; Endpoints picker (subscriptions,
  showing each Endpoint's type, served invocation modes and enabled sides; disabled Endpoints
  marked); Models multi-select (a list) with derived Runtime Agent ids `<worker-name>-<model-name>`
  (e.g., `review-alpha`, `review-beta`); invocation-mode selector: Withdrawn (2026-12-10 r4: mode
  chosen per request, constrained by Endpoint type; FR-089); read-only display of the platform harness
  (FR-077; no override, 2026-12-10 r2); read-only view of default AgentTemplate presets (MCP tools,
  Skills; FR-079, accepted 2026-12-10 r6, A-16); Endpoint URLs per Runtime Agent and subscribed Endpoint (UI-17).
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
  "Rotate/Regenerate" for editors; a value generated by the console (Credential create or
  Regenerate, FR-043) is shown once after generation. Credentials are created only from the
  Credentials section (FR-047).
* **UI-13** Withdrawn (2026-12-10 r2: no Connector catalog or templates, inputs §14.2).
* **UI-14 Denials.** API `403` responses are shown as human-readable messages naming the flag and
  resource; `409` conflicts offer reload.
* **UI-15 Delete confirmations** list what will be removed (Runtime Agents, Endpoint
  subscriptions) or, if blocked, which objects reference the resource (e.g., Workers subscribing
  to an Endpoint, with the hint that the Endpoint can be disabled instead).
* **UI-16 Accessibility** (proposed): keyboard-navigable forms, WCAG 2.1 AA contrast; greyed-out
  controls are also marked with `aria-disabled` and a text reason.
* **UI-17 Endpoint URLs.** The Worker page lists, per Runtime Agent and subscribed Endpoint, the
  Endpoint URL `<base-url>/<endpoint-name>/<runtime-agent-id>` (Runtime Agent id
  `<worker-name>-<model-name>`, e.g. `https://api.example.com/github/review-alpha`)
  for each side (`internal` / `external`) enabled on the Endpoint (FR-175), with copy buttons,
  Endpoint type, readiness and the invocation modes the Endpoint type serves (FR-186; UC-18), and
  the help text "The runtime serves only this URL (A2A 1.0 JSON-RPC, incl. `GetTask` for async
  results); no agent card in the MVP" (proposed, Q-44) (`webhook`: "input only, async; no results through this Endpoint")
  (accepted 2026-12-10 r6, A-01; FR-180, FR-187). No URLs when the Worker has no Models or no
  enabled subscribed Endpoint.
* **UI-18 Write-access reminder.** The GitRepository form shows, when its rules allow writing, a
  reminder to configure branch rules in the repository and/or scope the token; the console does
  not prescribe or enforce branch names (FR-113).
* **UI-19 Model and effort (revised 2026-12-10 r6, inputs §18.1).** The Model form shows a
  **model** selector listing the available models from the Helm values (provider + model id,
  FR-056) and an **effort** dropdown populated with the selected model's effort choices (FR-050);
  for a model without effort choices its only entry is `default`, with a hint that the provider
  default applies (FR-054). The effort is not part of the Runtime Agent id (FR-071). The former
  platform-switch notice on the Model detail page (status condition for "reasoning disabled by
  the platform") is withdrawn (2026-12-10 r3: no Helm reasoning switch, FR-055 withdrawn). The
  Credential field selects an existing Credential only (FR-047).
* **UI-20 Overwrite confirmation for existing entries** (proposed, new 2026-12-10; `04` D-Q-24).
  When a Credential references an **existing** secret-provider entry (FR-046), the create form
  writes no value by default. Entering a value requires ticking an explicit "Overwrite the
  existing entry in the secret provider" checkbox with a warning that other consumers of the entry
  are affected; without it the API rejects the request (`409 existingEntryOverwriteRequired`,
  `04` §4.3.5). A Credential with a pinned version shows its value field read-only (`05`
  DM-INV-32).
* **UI-21 Endpoint form** (new 2026-12-10 r2). Name with live validation (FR-171); type selector
  (`open` / `webhook` / `bearer-token`) that shows the invocation modes the type serves (`open`,
  `bearer-token`: async, sync, sync-streaming; `webhook`: async only, input only; FR-186) and
  shows the Credential field only for `webhook` and `bearer-token`, as a picker of existing
  Credentials of the matching type ("Generate" withdrawn 2026-12-10 r6: no inline Credential
  creation, FR-047); checkboxes `Internal` and `External` (External disabled with a hint when no
  external base URL is configured; pre-set from the configured Endpoint defaults, FR-145), with a
  clear "Disabled" indicator when neither is set; for `webhook`, the signature settings
  (GitHub-compatible defaults) and the optional external-system configuration URL; warning (no
  confirmation) for `open` + `External` (accepted 2026-12-10 r6, A-11). These two checkboxes are
  visually separate from the permission checkboxes next to Save.
* **UI-22 Endpoint detail** (new 2026-12-10 r2; revised r3). Shows type, served invocation modes
  (FR-186), enabled sides, status of ingress/DNS configuration (FR-176), the list of subscribing
  Workers and, per subscribed Runtime Agent, its Endpoint URL(s)
  `<base-url>/<endpoint-name>/<runtime-agent-id>` with copy buttons and the help text of UI-17
  (accepted 2026-12-10 r6, A-01); "used by" count in the list view (UI-2).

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
* **NFR-004** All console endpoints, and all Endpoint URLs served by the Inbound Auth Proxy, are
  served over TLS via the configured ingress.
* **NFR-005** Webhook signature and bearer-token verification (performed by the Inbound Auth Proxy)
  is constant-time; authentication failures (only failures count) are rate-limited per source
  (proposed: 10/min) and logged (accepted 2026-12-10 r6, A-21); `open` Endpoints have an optional
  per-source rate limit, off by default (accepted 2026-12-10 r6, A-11).
* **NFR-006** The console's own credentials (cluster, git, cloud) are least-privilege and supplied
  via secret/ESO.
* **NFR-007** Authorization decisions are centralised in one policy module and covered by tests for
  every row of the permission matrix (proposed).
* **NFR-008** CSRF protection and secure, HTTP-only session cookies for the UI (proposed).

### 7.2 Runtime neutrality

* **NFR-010** The console object model, API and UI contain no runtime-specific types or fields.
* **NFR-011** All runtime-specific translation and status mapping is confined to the Runtime Adapter
  behind a documented interface (create/update/delete Runtime Agents, egress routes, Endpoint
  inbound routes, ingress/DNS, status). Persistence specifics are likewise confined to the Storage
  Backend (FR-137); proxy specifics to the Inbound Auth Proxy, which is replaceable (FR-185).
* **NFR-012** Adding another runtime requires a new adapter only, not changes to console objects.

### 7.3 Observability

* **NFR-020** Telemetry is present from the first MVP build; every console request, and every agent
  call through the Inbound Auth Proxy, produces a trace with correlated logs (FR-150–FR-155).
* **NFR-021** The console exposes health (liveness/readiness) and its own metrics.

### 7.4 Availability (MVP)

* **NFR-030** MVP target (proposed): single-replica console, best-effort 99% monthly availability;
  restart recovers all state from the GitOps repo and secret/ESO (stateless console).
* **NFR-031** Console downtime does not stop deployed Runtime Agents; calls to Endpoints depend on
  the ingress / Inbound Auth Proxy / agentgateway path, not on the console.

### 7.5 Performance (targets accepted 2026-12-10 r6, A-20)

| ID | Metric | Target |
|---|---|---|
| NFR-040 | List page load with ≤ 500 objects | p95 ≤ 2 s |
| NFR-041 | Save → commit pushed | p95 ≤ 5 s |
| NFR-042 | Commit → Synced (with ArgoCD refresh request) | p95 ≤ 60 s |
| NFR-043 | Withdrawn (2026-12-10: the console does not stream invocations). Streaming overhead of the Inbound Auth Proxy path (built by this project, FR-185) is a proxy design target. | — |
| NFR-044 | `webhook` Endpoint request → `202` response (through the Inbound Auth Proxy and agentgateway, call dispatched to the addressed Runtime Agent; *r6:* without the accept timeout this depends on kagent returning the accepted task promptly, `06` V-25 — Q-45) | p95 ≤ 2 s |
| NFR-045 | Rendered-prompt preview update | ≤ 300 ms after keystroke |

### 7.6 Auditability

* **NFR-050** Every state change is attributable to an IdP subject via git commit messages and audit
  entries; every console denial is attributable to a person. Agent calls are attributed by the
  Inbound Auth Proxy to the Endpoint (and type) through which they arrived, in its telemetry.
* **NFR-051** Audit retention follows the Loki retention configuration (minimum 90 days; accepted
  2026-12-10 r6, A-29; Q-18); git history is retained indefinitely.

### 7.7 Maintainability

* **NFR-060** Withdrawn (2026-12-10 r2: no Connector catalog or templates, inputs §14.2).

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

State names: accepted 2026-12-10 r6 (A-28; Q-16). The states describe what the console reports; they are derived
by the console from git, ArgoCD and runtime state rather than stored on the console object
(ConfigMap storage has no status subresource; mechanics in the design documents, FR-134).

---

## 9. Traceability to inputs

| Input section | Covered by |
|---|---|
| §1 Product summary | §1, NFR-010–012 |
| §2 Terminology | Glossary; §4 |
| §3 Security model | §4.1, §4.2, §5, UI-3–UI-6, UC-11, UC-12, UC-16 (fixed kind-default list superseded by §18.6: FR-011, FR-012, FR-145) |
| §4 Worker configuration | §4.7, §4.8, UC-7, UC-8 (invocation-mode field withdrawn by §15.2/§16.3: FR-089, Q-40) |
| §5 Inbound webhook | Superseded by §14.1: FR-095–FR-100, FR-104 withdrawn; see §4.16, UC-10 (console-generated shared secret superseded by §18.7: FR-043, FR-047) |
| §6 Storage rule | §4.12 |
| §7 Helm | §4.13, UC-1 |
| §8 Observability | §4.14, UC-15 |
| §9 Connector catalog | Superseded by §14.2: §4.11 (to-do list, informational), FR-120/FR-121 withdrawn |
| §10 Models | §4.5, FR-051, Q-19 (example names superseded by §15.3/§15.4 and §16.1) |
| §11 Git repositories | §4.10 |
| §12 Not in MVP | §1.4, §1.5 |
| §13.1 Harness | Revised by §14.5: FR-077, Q-32 |
| §13.2 MCP tools / Skills in default AgentTemplate | §1.4, §1.5, FR-079 |
| §13.3 Reasoning effort | Superseded by §15.4 and §18.1: FR-050, FR-054, FR-055 (withdrawn), FR-056, UI-19, Q-33, Q-37 |
| §13.4 Agent tools | FR-103 (revised with verified facts; image decided by §15.5), Q-24, Q-38, Q-39 |
| §13.5 Contains relations | FR-017–FR-021, §5, UC-12, UC-13, UC-16, UI-6, Q-2, Q-28 |
| §13.6 Console purely for setup | §1.1, §1.4, UC-9 (withdrawn), UC-10, UC-15, FR-080–FR-089, FR-182, UI-10 (withdrawn), Q-4, Q-17 |
| §13.7 Endpoint URLs | URL form superseded by §14.1: FR-087 withdrawn; FR-175, FR-141, UC-18, UI-17 |
| §13.8 Credentials read/write | UC-2, UC-14, FR-040, FR-046, UI-20, Q-6, Q-29 |
| §13.9 Branch rules | UC-5, FR-113, UI-18, Q-14 (branch convention superseded by §14.2) |
| §13.10 Webhook 404 vs 401 | UC-10, FR-179, Q-25 |
| §13.11 Storage | FR-130, FR-134, FR-137, §8 |
| §14.1 Endpoint | §1.2, §4.16 (FR-170–FR-184), FR-011, FR-012, FR-015, FR-017, FR-088, FR-089, FR-105, FR-141, §5 (Endpoint and subscription rows), UC-10, UC-18–UC-23, UI-1, UI-7, UI-17, UI-21, UI-22, Q-11, Q-31, Q-34–Q-36 |
| §14.2 No Connector catalog; no per-Worker branches | §1.4, §1.5, §4.11, FR-090, FR-110, FR-113, UC-4, UC-5, UI-13 (withdrawn), NFR-060 (withdrawn), Q-14, Q-22 |
| §14.3 GitRepository thin shell | FR-110–FR-113, UC-5, UI-18, Q-23 |
| §14.4 Inbound Auth Proxy | §1.2, FR-185, Q-30 |
| §14.5 Harness (no override) | FR-023, FR-070, FR-077, §5, UC-7, UI-7, Q-32 |
| §14.6 Accepted recommendations | FR-018, FR-021, FR-050, FR-051, FR-055, Q-19, Q-28, Q-29, Q-31, Q-33 (effort values and Helm reasoning flag superseded by §15.4) |
| §14.7 Terminology | Glossary (single Invocation entry; old note terms removed) |
| §15.1 No fan-out; one Endpoint + one Runtime Agent per path; `404` for non-subscribed | §1.1, §1.2, §1.5, FR-073, FR-187, FR-088, FR-099, FR-175, FR-178, FR-179, FR-180, FR-181, FR-182, FR-151, NFR-044, UC-8, UC-10, UC-13, UC-20–UC-23, Q-34, Q-35 |
| §15.2 Invocation modes per Endpoint type | §1.2, §1.5, §2, FR-070, FR-071, FR-089 (withdrawn r4), FR-172, FR-180, FR-186, UC-7, UC-10, UC-18, UC-19, UC-22, UC-23, UI-7, UI-17, UI-21, UI-22, Q-10, Q-35, Q-40, Q-41 |
| §15.3 Runtime Agent id `<worker-name>-<model-name>` (effort not part of it); verbatim pass-through of trailing path segments and query string (clarified by §18.3: to agentgateway only) | §1.2, FR-030, FR-050, FR-051, FR-052, FR-071, FR-087, FR-171, FR-175, FR-187, UC-3, UC-7, UC-10, UC-18, UC-22, UC-23, UI-7, UI-17, UI-19, UI-22, Q-1, Q-19 |
| §15.4 Reasoning effort dropdown (`default` only) | Superseded by §18.1 ("`default` only" dropped; dropdown kept): §1.5, FR-050, FR-051, FR-054, FR-055 (withdrawn), FR-141, UC-1, UC-3, UI-19, Q-19, Q-33, Q-37 |
| §15.5 Own harness image | §1.2, §1.5, FR-077, FR-103, FR-141, FR-142, UC-1, Q-23, Q-24, Q-38, Q-39 |
| §16.1 Model names free-form, admin-chosen, never generated | Conventions, FR-050, FR-051, FR-052, FR-071, FR-175, FR-187, UC-3, UC-7, UC-10, UC-12, UC-18, UC-22, UI-17, Q-19 |
| §16.2 Worker → Models is a list (`review` + `alpha`, `beta` → `review-alpha`, `review-beta`) | FR-070, FR-071, UC-7, UI-7 |
| §16.3 No Worker invocation-mode setting | FR-070, FR-089 (withdrawn r4), FR-186, UC-7 (step 6 withdrawn), UI-7, Q-10, Q-35, Q-40 (resolved r4), Q-41 |
| §17 Per-request mode selection via the A2A request form; `400 modeNotAllowedForEndpointType` | FR-179, FR-186, FR-189, UC-10, UC-22, UC-23, Q-41 (resolved r5) |
| §18.1 Effort choices per model listed in Helm values | §1.5, FR-050, FR-051, FR-054, FR-056, FR-141, UC-1, UC-3, UI-19, Q-33, Q-37, Q-42 |
| §18.2 Inference not routed through agentgateway | §1.1, FR-053, Q-19, Q-37 |
| §18.3 Inbound path proxy (auth only) → agentgateway (path + query, rewrite) → kagent; remainder/query to agentgateway only; internal/external proxies (MVP one) | §1.1, §1.5, FR-088, FR-141, FR-175, FR-187, FR-188, UC-10, UC-18, UC-22, UC-23, UI-17, UI-22, Q-34, Q-43 (resolved r6), Q-44, Q-45 |
| §18.4 Webhooks input-only, async; no result retrieval | §1.5, FR-083, FR-172, FR-179, FR-180, UC-10, UI-17, UI-21, Q-45 |
| §18.5 Open Endpoints share one identity | FR-172, FR-192, UC-23 |
| §18.6 Per-kind defaults in Helm values; admin-only creation follows configured defaults; Endpoint without special cases | §3 (actor note), FR-011, FR-012, FR-141, FR-145, FR-174, §5 (create rows, note 1), UC-2, UC-3, UC-12, UC-19, UI-3, UI-21, Q-36 |
| §18.7 No inline Credential creation | §1.5, FR-043, FR-047, FR-173, UC-2, UC-3, UC-4, UC-5, UC-19, UI-12, UI-19, UI-21, Q-26 |
| §18.8 Limits: Prompt 64 KiB, inbound payload 1 MiB | FR-060, FR-179, FR-190, UC-6, UC-10, UC-22, UC-23, Q-9, Q-12 |
| §18.9 A2A 1.0 everywhere | Conventions, FR-088, FR-180, FR-186, FR-189, UC-10, UC-18, UC-22, UC-23, UI-17, Q-41 |
| §18.10 Proposed defaults A-01…A-13 accepted | Marked "(accepted 2026-12-10 r6, A-nn)" throughout; §10 |
| §18.11 Glossary contains definitions only | Glossary; FR-106 (moved from the glossary) |

---

## 10. Assumptions and Open Questions

Each entry records proposed details from this document that need confirmation. Entries decided by
the product owner on 2026-12-10 (`00-inputs.md` §13) are marked **RESOLVED 2026-12-10**, those
decided in round 2 (`00-inputs.md` §14) **RESOLVED 2026-12-10 r2**, those decided in round 3
(`00-inputs.md` §15) **RESOLVED 2026-12-10 r3**, those decided in round 4 (`00-inputs.md` §16)
**RESOLVED 2026-12-10 r4**, in round 5 (`00-inputs.md` §17) **RESOLVED 2026-12-10 r5** and in
round 6 (`00-inputs.md` §18) **RESOLVED 2026-12-10 r6**. Proposed defaults accepted in round 6
(inputs §18.10, `09-open-questions.md` group A) are marked **ACCEPTED 2026-12-10 r6 (A-nn)**; all
entries are kept for traceability. Inputs §18.10 names **A-01…A-13** only; marks citing A-15…A-32
record the proposed default that this document implements and are pending product-owner
confirmation (`09` A-47).

| ID | Topic | Proposal / question |
|---|---|---|
| Q-1 | Names | **ACCEPTED 2026-12-10 r6 (A-22)** (inputs §18.10). Was: Max length Worker 40, Model 22, others (incl. Endpoint) 63 so the Runtime Agent id `<worker-name>-<model-name>` ≤ 63 (unchanged r3: the effort is not part of the id, inputs §15.3); names immutable; reject saves that create duplicate Runtime Agent ids (e.g., `a-b`+`c` vs `a`+`b-c`). Confirm split. Endpoint name details: Q-36. |
| Q-2 | adminRelate details | **RESOLVED 2026-12-10** (inputs §13.5): associations are "contains" relations; the containing object owns adminRelate (Worker contains Prompt chain, Model/Connection/GitRepository lists and — r2 — its Endpoint subscription list; Connection contains its Credential bindings; Model its Credential ref; GitRepository its Credential bindings; Endpoint its Credential ref). Contained objects' flags do not govern the association; their adminConnect governs adding. The earlier peer-relation rule and relative-order rule are withdrawn (FR-017–FR-020). Residual details: Q-28 (resolved r2). |
| Q-3 | adminConnect generalisation | **ACCEPTED 2026-12-10 r6 (A-25)** (inputs §18.10). Was: adminConnect on Credential governs binding it to Models/Connections/GitRepositories/Endpoints; on Worker it has no MVP effect. |
| Q-4 | Invocation rights | **RESOLVED 2026-12-10** (inputs §13.6): the console does not invoke agents (FR-080 withdrawn). Who may call an agent is decided by the Inbound Auth Proxy according to the Endpoint type (r2, FR-172). |
| Q-5 | Credential reveal | **ACCEPTED 2026-12-10 r6 (A-24)** (inputs §18.10). Was: Non-adminEdit Credential values are revealable by users through an explicit, audited action; never in list/get responses. |
| Q-6 | Credential value source | **RESOLVED 2026-12-10** (inputs §13.8): the console both reads and writes values, including pre-existing provider entries (reference existing and/or write new), via ESO (PushSecret for writes, ExternalSecret for reads) (FR-040, FR-046). Mechanics: Q-29. |
| Q-7 | Console authentication | **ACCEPTED 2026-12-10 r6 (A-23)** (inputs §18.10). Was: OIDC login via the IdP; admin role from a group claim configured in Helm values. (§12 "internal inbound auth" is read as agent-inbound auth, not console login.) |
| Q-8 | Deletion | **ACCEPTED 2026-12-10 r6 (A-24)** (inputs §18.10). Was: Referenced resources cannot be deleted (no cascade); deleting a console-managed Credential deletes its secret/ESO value. |
| Q-9 | Prompt chain | **ACCEPTED 2026-12-10 r6 (A-26)** (inputs §18.10). No nested Prompts (no cycles); `"\n\n"` separator; system-generated GitRepository section appended; reference latest version (no pinning); rendered limit 256 KiB and distinct-Prompt cap (FR-067). Prompt size 64 KiB **decided** (inputs §18.8; FR-060). |
| Q-10 | Invocation mode | Re-scoped 2026-12-10 (console does not invoke, inputs §13.6). *Mode part* **RESOLVED 2026-12-10 r3** (inputs §15.2): modes are served per Endpoint type (`open`, `bearer-token`: async, sync, sync-streaming; `webhook`: async only) and chosen by the caller per request (FR-186); the Worker-level setting is withdrawn (**RESOLVED 2026-12-10 r4**, inputs §16.3; FR-089, Q-40). *Concurrency part* **ACCEPTED 2026-12-10 r6 (A-18)** (inputs §18.10). optional max concurrency per Runtime Agent; `429` for all modes, no queue (FR-070). |
| Q-11 | Webhook routing | **RESOLVED 2026-12-10 r2** (inputs §14.1): superseded by Endpoints — no Webhook ID, no `/webhooks/...` URL and no Helm default ID; the URL is the Endpoint URL `<base-url>/<endpoint-name>/<runtime-agent-id>` (FR-175; id `<worker-name>-<model-name>`). The residual question of which Runtime Agent receives a message moved to Q-34 (resolved r3: the one named in the path). |
| Q-12 | Webhook verification | **ACCEPTED 2026-12-10 r6 (A-21)** (inputs §18.10). HMAC-SHA256 over the raw body, signature settings per Endpoint with GitHub-compatible defaults, constant-time compare, optional replay window; payload passed as input message; duplicate delivery → `202` with the original task ID (*r6:* conditional on the proxy fallback `04` D-Q-39, see Q-45); rate limit counts failures only (FR-172, FR-179). Payload limit 1 MiB **decided** (inputs §18.8; FR-190). |
| Q-13 | Credential rotation | **ACCEPTED 2026-12-10 r6 (A-15)** (inputs §18.10). Overlap window via the `previous` value for webhook secrets and bearer tokens; rotation via a second Endpoint documented as the alternative (FR-044, UC-14). |
| Q-14 | Branch rules | **RESOLVED 2026-12-10** (inputs §13.9) and **RESOLVED 2026-12-10 r2** (inputs §14.2): the console does not prescribe, assign or enforce branch names, and Workers do not get their own branches; when an admin configures a GitRepository that can write, it reminds them to configure branch rules in the repo and/or scope the token (FR-113). |
| Q-15 | GitOps layout | **ACCEPTED 2026-12-10 r6 (A-31)** (inputs §18.10). Was: Repo layout and commit message format (`05` §8); single target cluster/namespace in MVP. *Closed in part:* Runtime-Adapter output is **not** committed (ADR-001, FR-136). |
| Q-16 | Status & concurrency | **ACCEPTED 2026-12-10 r6 (A-28)** (inputs §18.10). `Error/SyncTimeout` after 10 min (FR-134). Was: State names (Committed/Syncing/Synced/Ready/Degraded/Error, plus Deleting/Unknown); optimistic concurrency with 409 on stale version. |
| Q-17 | Invocation history | **RESOLVED 2026-12-10** (inputs §13.6): no invocation history in the console (FR-083 withdrawn). Users follow telemetry links filtered by Worker / Runtime Agent (UC-15); retention is the telemetry backends'. |
| Q-18 | Audit storage | **ACCEPTED 2026-12-10 r6 (A-29)** (inputs §18.10). Was: Audit as structured logs to Loki (dedicated stream) plus git history; minimum retention 90 days. |
| Q-19 | Models | *Reasoning part* **RESOLVED 2026-12-10 r3** (inputs §15.4, superseding §13.3): effort is a field of the Model chosen from a dropdown on the create/edit form, populated per model from the Helm values since **r6** (inputs §18.1; FR-050, FR-054, FR-056). *Naming* **RESOLVED 2026-12-10 r4** (inputs §16.1): Model names are free-form and chosen by the admin, never generated, and need not encode provider or effort; there is no naming convention; the Runtime Agent id stays `<worker-name>-<model-name>`; examples now `alpha`, `beta`, `fable` (FR-051). *Inference part* **ACCEPTED 2026-12-10 r6 (A-30)** (inputs §18.10). inference egress implicitly allowed, key injected by the runtime; inference is not routed through agentgateway (decided r6, inputs §18.2; FR-053). |
| Q-20 | NFR targets | **ACCEPTED 2026-12-10 r6 (A-20)** (inputs §18.10). Was: Performance targets in §7.5 and single-replica 99% availability for MVP. |
| Q-21 | Telemetry content & links | **ACCEPTED 2026-12-10 r6 (A-26)** (inputs §18.10). Was: Prompt/response content off in logs, truncated in traces; telemetry UI deep links via URL templates in Helm values. |
| Q-22 | Connection details | **RESOLVED 2026-12-10 r2** (inputs §14.2): no Connector catalog, templates, parameters or credential slots. Informational residue for whoever creates the to-do-list Connections (§4.11): which restrictions are enforced by egress rules vs by the credential's own scope (AWS SigV4, EKS short-lived tokens, SonarQube query scoping, ES multi-index endpoints, GHCR redirects; `08` I-10). Informational only (`09` A-32). |
| Q-23 | Generated prompt sections | **ACCEPTED 2026-12-10 r6 (A-27)** (inputs §18.10). One clone-instruction form per GitRepository, default branch from `origin/HEAD`, no branch field. Was: FR-102 Connection-usage section and FR-112 GitRepository clone instructions (one form for every GitRepository; access modes removed r2). The instructions must only use tools present in the harness image (FR-103; since r3 this project's own image with `curl` and `jq`, Q-38 resolved). |
| Q-24 | Agent capabilities | **RESOLVED 2026-12-10** (inputs §13.4), **revised 2026-12-10 r2 by verification** (kagent harness research 2026-12-10): the stock `golang-adk` image has `git` but **not** `curl`; fallback (a) does not exist; fallback (b) (custom image layer) is the available path (FR-103). Follow-ups: Q-38 (resolved r3: own harness image), Q-39 (obsolete r3). |
| Q-25 | 404 vs 401 enumeration | **RESOLVED 2026-12-10** (inputs §13.10): accepted as proposed; applied r2 to Endpoints — the Inbound Auth Proxy answers `404` for unknown/disabled Endpoints and `401` for failed authentication on known ones. Check order **ACCEPTED 2026-12-10 r6 (A-10)** (inputs §18.10). unknown/disabled Endpoint `404` → `413` → `401` → unknown Runtime Agent / not subscribed `404` → `400`/`405`, so the subscription `404` follows successful authentication (UC-10, FR-179). |
| Q-26 | Endpoint Credential flags | **RESOLVED (withdrawn) 2026-12-10 r6** (inputs §18.7): Endpoints no longer generate Credentials; an Endpoint selects an existing Credential created as a Credential, whose flags are set at its own creation (kind defaults, FR-011, FR-145). Was: a console-generated Endpoint secret/token Credential is adminEdit by kind default, so users cannot rotate it even on a user-editable Endpoint; inherit flags from the Endpoint? (`09` A-14.) |
| Q-27 | Overlapping Connections | **ACCEPTED 2026-12-10 r6 (A-17)** (inputs §18.10). Keep rejection. Was: FR-093 rejects Workers whose Connections overlap on one origin with different Credentials. With per-Connection addressing (`06` §2.3) no runtime ambiguity exists; keep rejection or relax to a warning? |
| Q-28 | Contains-relation details | **RESOLVED 2026-12-10 r2** (inputs §14.6): deleting a containing object (e.g., a Worker) with adminRelate set is admin-only (FR-021). Earlier closed parts (2026-12-10, inputs §13.5): adminRelate is kept on kinds that contain nothing (Prompt, Credential) but has no effect and its checkbox is disabled (FR-018, also accepted r2); inputs §3's Credential example is superseded (UC-16); inline chain text: content by the Worker's adminEdit, chain composition by its adminRelate. |
| Q-29 | ESO mechanics for Credentials | **RESOLVED 2026-12-10 r2** (inputs §14.6): accepted as proposed, revisit later — ExternalSecret for reads, PushSecret for writes (to new and pre-existing entries); ownership/deletion policy for pre-existing entries, required provider permissions and refresh latency to be revisited (FR-046). |
| Q-30 | Inbound Auth Proxy ownership | **RESOLVED 2026-12-10 r2** (inputs §14.4): built by this project for the MVP as a separate deployable; replaced after the MVP by plugging into another API gateway (FR-185). Residual design item: its performance targets (streaming overhead, formerly NFR-043). |
| Q-31 | Proxy authentication of callers | **RESOLVED 2026-12-10 r2** (inputs §14.6): superseded by the Endpoint types `open`, `webhook`, `bearer-token` and the `internal`/`external` flags (FR-172, FR-174). Keycloak/OIDC JWT remains "not yet" (inputs §12). |
| Q-32 | Harness selection | **RESOLVED 2026-12-10 r2** (inputs §14.5): no harness override in the MVP; one harness for all Workers, set in the Helm values (FR-077). The admin-only override and its denial reason are withdrawn (FR-023). |
| Q-33 | Reasoning enumeration | **Superseded 2026-12-10 r6** (inputs §18.1): the effort dropdown is populated per model from the Helm values (FR-056); `default` only for models without effort choices. Was: **RESOLVED 2026-12-10 r3** (inputs §15.4, superseding the r2 resolution `low`/`medium`/`high`/absent): the effort is a required Model field chosen from a dropdown whose only value for now is `default` (no thinking/effort parameters sent; provider default) (FR-050, FR-054). Future values (e.g., `low`, `medium`, `high`) are added once the kagent harness supports them upstream; their mapping per provider is specified then. |
| Q-34 | Endpoint addressing and fan-out | **RESOLVED 2026-12-10 r3** (inputs §15.1, §15.3): no fan-out. The path `<base-url>/<endpoint-name>/<runtime-agent-id>` selects exactly one Endpoint and one Runtime Agent (id `<worker-name>-<model-name>`); `<base-url>/<endpoint-name>` alone is not an agent address; further path segments and the query string are passed verbatim to agentgateway, not to the runtime (r6, inputs §18.3; FR-187). A Worker must subscribe to the Endpoint; otherwise `404`, identical to an unknown Endpoint or Runtime Agent (and, proposed, a disabled Endpoint), so subscriptions are not disclosed. An external webhook sender is configured with one Runtime Agent's URL per hook (FR-175, FR-178, FR-179; UC-10, UC-22, UC-23). |
| Q-35 | Responses when duplicated | **RESOLVED 2026-12-10 r3** (inputs §15.1, §15.2): nothing is duplicated, so the caller always gets the one addressed Runtime Agent's response; modes are per Endpoint type (`open`, `bearer-token`: async, sync, sync-streaming; `webhook`: async only) (FR-180, FR-186). Residual: how the mode is requested (Q-41); the Worker-level mode setting is withdrawn (Q-40, resolved r4). |
| Q-36 | Endpoint details (new r2) | **ACCEPTED 2026-12-10 r6 (A-11, A-12)** (inputs §18.10). (a) kind defaults like Connection — superseded by r6 (inputs §18.6): configured per kind in the Helm values, shipped adminEdit set, no Endpoint special cases (FR-011, FR-012, FR-145); (b) default flags on create `internal` only (FR-174); (c) name ≤ 63, reserved `healthz`, `livez`, `readyz`, `metrics` (FR-171); (d) one Credential per Endpoint enforced (FR-173); (e) disabled → `404`, status `Ready` with `Enabled=False` (FR-174); (f) warning only for `open` + `external`, optional per-source rate limit off (UC-19, NFR-005); (g) external-system configuration URL kept as optional reminder link (FR-170); (h) deletion blocked while Workers subscribe, Credential not deleted with the Endpoint (FR-183); (i) one ingress route per (Endpoint, side), DNS per side hostname (FR-176). Signature settings per Endpoint with GitHub-compatible defaults (FR-172). |
| Q-37 | Reasoning enablement path | **RESOLVED / re-scoped 2026-12-10 r3** (inputs §15.4) and **r6** (inputs §18.1, §18.2): no Helm reasoning switch and no gateway route for inference (FR-053, FR-054; FR-055 withdrawn). Effort choices per model come from the Helm values and reflect the runtime's ModelConfig capabilities (FR-056); Claude models offer only `default` until kagent supports Claude effort upstream — work owned by the product owner; **ACCEPTED 2026-12-10 r6 (A-09)** (inputs §18.10). further Claude choices are an additive Helm-values change once it lands. Background (kagent research 2026-12-10): kagent's Anthropic provider has no thinking/effort field and the Go ADK drops thinking blocks without replaying them; smallest upstream fix: fields in `AnthropicConfig` → translator → `applyAnthropicConfig`, plus preserving/replaying thinking blocks with signatures. |
| Q-38 | Harness image layer | **RESOLVED 2026-12-10 r3** (inputs §15.5): this project builds and uses its own harness image, layered on the kagent Go ADK image (`golang-adk`), adding the tools agents need, e.g. `curl`, `jq`; set in the Helm values (FR-077, FR-103). Residual **ACCEPTED 2026-12-10 r6 (A-08)** (inputs §18.10). tools `curl`, `jq`; CI build per kagent release from the digest-pinned base; missing digest is an error in the MVP profile (FR-144). |
| Q-39 | BusyBox wget methods | **RESOLVED (obsolete) 2026-12-10 r3** (inputs §15.5): with this project's own harness image providing `curl` (Q-38), agents do not depend on BusyBox `wget`; its PUT/PATCH/DELETE support is no longer blocking. |
| Q-40 | Worker-level invocation mode (new r3) | **RESOLVED 2026-12-10 r4** (inputs §16.3): the Worker has no invocation-mode setting; async / sync / sync-streaming are chosen per request, constrained only by the Endpoint type (§15.2, FR-186). FR-089, the FR-070 field, UC-7 step 6 and the UI-7 selector are withdrawn (2026-12-10 r4). The per-Runtime-Agent concurrency limit (Q-10) is unaffected. |
| Q-41 | Per-request mode selection | **RESOLVED 2026-12-10 r5** (inputs §17), assuming the kagent controller honours the A2A request form (to verify, `09` B-01). A2A 1.0 request form (r6, inputs §18.9; FR-189): `SendStreamingMessage` → sync-streaming; `SendMessage` → sync; `SendMessage` with `configuration.returnImmediately: true` → async with an A2A Task; plain webhook `POST` → async; a disallowed mode or task operation on a `webhook` Endpoint → `400` with reason `modeNotAllowedForEndpointType` (FR-179, FR-186; UC-10, UC-22, UC-23). |
| Q-42 | Model list changes (new r6, proposed) | When the Helm model list (FR-056) no longer contains a Model's model or effort: Model status `Error` with a reason, its Runtime Agents keep their last configuration until the Model is edited; the Model form resets the effort to `default` when the selected model changes and the old effort is not offered. Alternatively reject the Helm upgrade. |
| Q-43 | Webhook conversion location (new r6) | **RESOLVED 2026-12-10 r6 per inputs §18.3.** The Inbound Auth Proxy does authentication only: Endpoint / side check, 1 MiB payload limit, authentication by Endpoint type, subscription check, header stripping and verbatim forwarding (FR-088, FR-179, FR-190, FR-191). Mode / method enforcement (`400 modeNotAllowedForEndpointType`, `405`) and the webhook → A2A 1.0 `SendMessage` (`returnImmediately: true`) conversion with the `202` answer are done by agentgateway (FR-088, FR-180, FR-186; `06` §6.4). The check order of FR-179 is unchanged. If the agentgateway webhook policy fails verification (`06` GAP-38, V-32), the documented fallback is proxy-side conversion (`04` D-Q-39, `06` I-06-26), which would extend the proxy beyond authentication and needs product-owner agreement (Q-45). |
| Q-44 | Agent card through Endpoints (new r6, proposed) | Proposed: the A2A agent card is **not exposed through Endpoints in the MVP** (FR-189): agentgateway rewrites every call to the plain kagent A2A `POST` and passes no path remainder (FR-187), so `<Endpoint URL>/.well-known/agent-card.json` answers `404` (`open`, `bearer-token`) / `405` (`webhook`); A2A clients configure the Endpoint URL directly. Later option: an agentgateway `GET` rule mapping the card path to kagent's card on `open` / `bearer-token` Endpoints (`06` I-06-23, V-19). Needs product-owner confirmation (supersedes the card sentence of A-01 / A-03 as accepted r6). |
| Q-45 | Webhook accept timeout and duplicate handling (new r6, open) | Accepted A-02 (accept timeout 5 s with a proxy-generated delivery ID) and A-21 (duplicate delivery → `202` with the original task ID) cannot be implemented with the conversion in agentgateway (`06` GAP-38: stateless, can only time out with an error). Product owner to choose: **(a)** accept **no** accept timeout and **no** dedupe in the MVP (redeliveries create new tasks; `202` only when kagent returns the task, `06` V-25) — the design intent; or **(b)** adopt proxy-side conversion, dedupe and accept timeout (`04` D-Q-39, `06` I-06-26), which makes the proxy more than auth-only (deviation from inputs §18.3). Until decided, FR-180's accept-timeout clause, UC-10 step 5 (delivery ID) and 3f, the duplicate clause of Q-12 and the accept-timeout setting of FR-142 are conditional on D-Q-39. |
