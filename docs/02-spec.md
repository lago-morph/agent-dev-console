# 02 — Functional Specification: Agent Developer Console

Status: draft for review. Authoritative inputs: `00-inputs.md`. Terminology: `01-glossary.md`.

Conventions:

* Console terms (Worker, Model, Connection, Endpoint, GitRepository, Prompt, Credential, admin,
  user, adminEdit, adminConnect, adminRelate (a flag on a relationship, not on an object;
  inputs §20.1), secret/ESO) are used exactly as defined in the
  glossary. "Claude" means the Anthropic provider; "Codex" means the OpenAI provider (inputs
  §19.1.4).
* Decisions are cited by round: `00-inputs.md` §14 = "r2", §15 = "r3", §16 = "r4", §17 = "r5",
  §18 = "r6", §19 = "r7", §20 = "r8", §21 = "r9". Later rounds supersede earlier ones where they
  conflict.
* **Scope discipline (inputs §19.1).** This document specifies only what the product owner asked
  for. Anything else that seems necessary is listed as an open question in §10, without a design.
  Requirements removed are kept with their IDs as a one-line "Withdrawn (date rN: reason)" so IDs
  stay stable; new IDs are added at the end of their group. Removals of round 7 read
  "Withdrawn (2026-12-11 r7: not requested)".
* **"(accepted 2026-12-10 r6, A-nn)"** marks a default of `09-open-questions.md` A-01…A-13 accepted
  in round 6 (inputs §18.10). **"(accepted 2026-12-11 r7, A-nn)"** marks a register item accepted
  in round 7 (inputs §19.3, §19.5). A-28 and A-31 were decided in round 7 (inputs §19.5): items that
  existed only for the rejected A-28 (status monitoring) read "Withdrawn (2026-12-11 r7: A-28)".
* **"Unknown — spike required (see 09 group B)"** marks a dependency on runtime behaviour that is
  not yet known. No fallback behaviour is specified for it (inputs §19.1.2). *(2026-12-12 G1
  consistency:)* where the spike has reported, the marker is kept and followed by a dated
  "2026-12-12 G1" note with the result; choices the result left open were `09` group A
  questions (Q-65…Q-73 below, and `09` A-49…A-53, Q-60…Q-64), all answered or accepted on
  2026-12-14 (inputs §26).
* All agent-call protocol terms are **A2A 1.0** as served by kagent (inputs §18.9): methods
  `SendMessage`, `SendStreamingMessage`, `GetTask`, `CancelTask`; `configuration.returnImmediately`;
  push-notification configs; header `A2A-Version: 1.0` (FR-189).
* Model names in examples (`alpha`, `beta`, `fable`) are arbitrary admin-chosen names; they do not
  encode provider or settings (inputs §16.1).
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
into the runtime's objects. The runtime is **kagent** on Kubernetes, the only runtime for the
foreseeable future (*revised 2026-12-16, `00` §32:* the console is no longer runtime neutral),
supplemented by an **agentgateway** instance for egress capabilities (path-level filtering, several Connections to the same origin
with different credentials, credential injection) and inbound routing. Inference calls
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
* Two-role security model (admin, user), two per-resource permission flags and a per-relationship
  Admin relate flag (inputs §20.1); console login
  via OIDC with the admin group set in the Helm values (accepted 2026-12-11 r7, A-23).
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
* Credentials specified either as a console Credential or as a Kubernetes Secret name + key,
  wherever a credential is needed (inputs §19.2; FR-048).
* Models for the provider Anthropic (Claude), with provider-specific fields defined in the Helm
  chart (inputs §19.4; FR-050, FR-056). *Revised 2026-12-12 r9, inputs §21.7, §21.8:* Bedrock and
  OpenAI (Codex) Models are post-MVP (was: "Anthropic (Claude), Bedrock and OpenAI (Codex)").
* One harness for all Workers, set in the Helm values (inputs §14.5; FR-077): this project's own
  harness image, layered on the kagent Go ADK image and adding `curl`, `jq` and other needed tools
  (inputs §15.5; FR-103).
* Persistence exclusively in the GitOps repo (synced by ArgoCD; console objects as ConfigMaps
  behind a modular Storage Backend, inputs §13.11, and the runtime manifests generated for them,
  inputs §19.5; FR-136), the Helm values file, and secret/ESO.
* Built-in, correlated observability: logs → Loki, metrics → Thanos, traces → Tempo (inputs §8).
* Helm-based installation and configuration.

Out of scope (provided by the platform, not built here): kagent, agentgateway, the
Kubernetes cluster, ArgoCD, ESO, the secret provider, the identity provider, and the
telemetry backends. The Inbound Auth Proxy is built by this project for the MVP (not part of
the console UI/API) and is replaced after the MVP by plugging into another API gateway
(inputs §14.4). Authentication / authorization design beyond what the product owner stated
(inputs §19.1.3). What is done to the GitOps repo outside the console (inputs §19.3, A-33, A-35).
Monitoring of ArgoCD sync, the cluster or runtime status (inputs §19.5, A-28 rejected).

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
  egress gateway → external system).
* G-7 Withdrawn (2026-12-16, `00` §32: kagent is the only runtime).

### 1.4 Non-goals

* Building or modifying kagent, agentgateway, ESO, ArgoCD or the cluster.
* Fine-grained RBAC beyond the two roles and the permission flags (no per-user ownership, teams or
  per-namespace tenancy in the MVP).
* *(Multiple runtimes: Withdrawn 2026-12-16, `00` §32 — kagent is the only runtime; no second
  runtime is planned.)*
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
| Roles admin/user, flags adminEdit/adminConnect (per object) and adminRelate (per relationship, inputs §20.1) | Yes | Finer RBAC (not planned) |
| Invocation modes async, sync, sync-streaming, chosen by the caller per request within what the Endpoint type allows (`open`/`bearer-token`: all three; `webhook`: async only; inputs §15.2) | Yes | — |
| Console-side invocation (chat panel, invocation API) and invocation history | No (withdrawn 2026-12-10) | Not planned |
| Display of internal/external Endpoint URLs per Runtime Agent | Yes | — |
| Endpoints of type `open`, `webhook` (HMAC with a shared secret; async, input only) and `bearer-token`, verified by the Inbound Auth Proxy; one Runtime Agent per request, no fan-out (inputs §15.1, §15.2, §18.4) | Yes | More flexible Endpoint configuration (inputs §18.3) |
| Result retrieval or responses through `webhook` Endpoints | No (inputs §18.4) | Worker-specific responses by the Worker's own logic (out of scope) |
| Model provider Anthropic (Claude) with provider-specific fields defined in the Helm chart | Yes (inputs §19.4) | — |
| Model providers Bedrock and OpenAI (Codex) with their provider-specific fields (incl. OpenAI `reasoningEffort`) | No (2026-12-12 r9, inputs §21.7, §21.8) | Yes (inputs §19.4; fields kept in FR-056) |
| Credential specified as console Credential or Kubernetes Secret name + key | Yes (inputs §19.2) | — |
| Inline creation of Credentials from other forms (Endpoint, Model, Connection, GitRepository) | No (inputs §18.7; FR-047) | — |
| Inbound Auth Proxy built by this project | Yes (one proxy deployed) | Separate internal and external proxies (configurable, inputs §18.3); later replaced by plugging into another API gateway (post-MVP note, A-34) |
| Internal inbound auth: Keycloak/OIDC JWT; no-auth with hard-coded identity | No | Yes |
| Outbound calls as API calls through Connections | Yes | — |
| AWS SigV4-signed Connections (agentgateway `backend.auth.aws` signing with the Connection's credential) (*new 2026-12-12 r9, inputs §21.9*) | No (SP-06 deferred) | Post-MVP, after SP-06 (`06` GAP-19) |
| MCP servers (per supported pre-made Connection) | Only preset in the default AgentTemplate, not console-editable | Gradual migration from API calls to console-managed MCP |
| Skills (from S3/OCI, zip file) | Only preset in the default AgentTemplate, not console-editable | Console-managed Skills |
| Harness: one harness for all Workers, set in Helm values (own image layered on the kagent Go ADK image, adding `curl`, `jq`, …; inputs §15.5) | Yes | Per-Worker harness override (not planned for MVP) |
| Console object storage as ConfigMaps (kind in an annotation) behind a Storage Backend interface | Yes | CRDs or kro / Crossplane compositions |
| GitRepository via clone instructions in the system prompt | Yes | — |
| kagent workspaces for GitRepositories | No | When multi-repo workspaces are released (kagent 1.2) |
| CSI volumes | No | When available |
| Connector catalog | Withdrawn (2026-12-10 r2: no catalog; §4.11 is a to-do list of Connections) | — |
| Observability: logs, metrics and traces collected to Loki/Thanos/Tempo | Yes, from the start | — |
| Deployment profile (FR-143): local kind cluster reached through a Cloudflare tunnel; external DNS through external-dns, internal DNS and internal TLS as platform prerequisites (*new 2026-12-12 r9, inputs §21.1, §21.3–§21.5*) | Yes | AWS profile: AWS API Gateway → agentgateway on an EC2 instance running kind (post-MVP note, A-34) |

---

## 2. Personas

| Persona | Role | Goals | Typical actions |
|---|---|---|---|
| **Platform admin** | admin | Install and operate the console; control cost and access; manage secrets and external access. | Helm install; create Credentials, Models, Connections, GitRepositories, Endpoints; enable/disable Endpoints; set permission flags; change Credential values. |
| **Developer** | user | Build and iterate on agents quickly. | Create Prompts and Workers; select Models/Connections/GitRepositories; subscribe Workers to Endpoints; copy Endpoint URLs and call agents outside the console (through the Inbound Auth Proxy); manage user-managed Credentials. |
| **Product owner (PO)** | user | Define agent behaviour and reuse good prompts; try agents. | Write and refine Prompts; try Runtime Agents via their Endpoint URLs with external clients. |
| **External system / caller** | (none in the console; authenticated by the Inbound Auth Proxy according to the Endpoint type) | Trigger Workers on events or call them. | Send webhook requests (HMAC-signed; async) or bearer-token calls (async, sync, sync-streaming) to Endpoint URLs, or call `open` Endpoints (async, sync, sync-streaming). |

admin ⊇ user: an admin can do everything a user can.

---

## 3. Use cases

Notation: "the console" means UI and API alike; every UI action has an API equivalent.
Common postcondition for every successful mutation (abbreviated **[GitOps]**): the change is
committed to the GitOps repo with the acting user's IdP subject in the commit message, together
with the runtime manifests generated for it (FR-136), and ArgoCD syncs it. The console does not
monitor the sync or the resulting runtime state (inputs §19.5). A save whose merge conflicts
fails (FR-034).

Actors of creation use cases (UC-2 to UC-5, UC-19) assume the **shipped** per-kind defaults
(adminEdit set for Model, Connection, GitRepository, Credential and Endpoint). These defaults are
configurable in the Helm values (inputs §18.6; FR-011, FR-012, FR-145): if an installer
configures a kind's default adminEdit as unset, users can create objects of that kind as well,
and the form pre-sets the configured defaults.

Wherever a use case selects a credential, the actor chooses either a console Credential or a
Kubernetes Secret name + key (FR-048).

### UC-1 Admin bootstraps the console via Helm

* **Actor:** admin (platform operator).
* **Preconditions:** Kubernetes cluster with kagent, agentgateway, ArgoCD and ESO installed;
  a GitOps repo; an OIDC identity provider; telemetry backends reachable; secrets required by the
  console (target-cluster credential, GitOps git credential, cloud credentials, IdP client
  secret) already exist in secret/ESO.
* **Main flow:**
  1. Admin writes a Helm values file (§4.13): target cluster API endpoint and credential reference,
     GitOps repo URL and git credential ExternalSecret, cloud credential ExternalSecret, the
     runtime namespace (inputs §19.5; FR-141), internal
     and external base URLs for Endpoint URLs (inputs §7, §14.1), ingress and DNS configuration for
     Endpoints (FR-176), the harness image (FR-077, FR-103), the available models and the
     provider-specific Model fields (FR-056), the per-kind defaults (FR-145), the inbound proxy
     configuration (FR-188), OIDC settings and the admin group (accepted 2026-12-11 r7, A-23), and
     telemetry endpoints.
  2. Admin runs `helm install`.
  3. The console starts and validates its configuration (FR-144).
  4. Admin opens the console URL and logs in via OIDC; the console recognises the admin role.
* **Alternate / error flows:**
  * 3a. Configuration invalid → the console reports the misconfiguration by name (FR-144).
  * 4a. Authenticated person not in the admin group → signed in with the user role.
* **Postconditions:** console reachable through the configured ingress; existing console objects
  are loaded from the GitOps repo.

### UC-2 Admin creates a Credential

* **Actor:** admin.
* **Preconditions:** admin authenticated; secret/ESO store configured.
* **Main flow:**
  1. Admin opens Credentials → New.
  2. Enters name, description, type (accepted 2026-12-11 r7, A-31), and the value: types it
     into the value field, or clicks **Generate** to fill it with a random webhook-compatible
     secret (inputs §19.2; FR-043). (Referencing an existing secret/ESO entry: Withdrawn
     (2026-12-11 r7: Design default (r7, not a product-owner decision), Q-57; FR-046).) This is the only place where Credentials are
     created (FR-047).
  3. Permission checkboxes are pre-set to the configured Credential kind defaults (shipped:
     adminEdit set, adminConnect set (inputs §30); FR-011, FR-145); admin may change them. (A Credential
     has no adminRelate checkbox: Admin relate sits on the relationships that use it, inputs
     §20.1.)
  4. Admin saves. The console writes the value into the Credential's Kubernetes Secret in the
     cluster and commits the Credential object (no value) and, where the value is stored outside
     Kubernetes, the PushSecret manifest that refers to that Secret (inputs §19.6 D-Q-48;
     FR-046).
* **Alternate / error flows:**
  * 2a. Name invalid or already used → validation error (FR-030).
  * 4a. Writing to secret/ESO fails → error shown.
  * 4b. Withdrawn (2026-12-11 r7: A-28).
* **Postconditions:** **[GitOps]**; Credential visible to all users as metadata; value visible
  only to those permitted to set it (FR-016).

### UC-3 Admin creates a Model (and marks adminConnect)

* **Actor:** admin.
* **Preconditions:** the credential exists, as a console Credential (created separately, UC-2;
  FR-047) or as a Kubernetes Secret; the Helm values list at least one model (FR-056).
* **Main flow:**
  1. Admin opens Models → New.
  2. Enters a free-form name of the admin's choosing (e.g., `alpha` or `fable`; inputs §16.1);
     selects the **provider** (MVP: Anthropic only; Bedrock and OpenAI post-MVP — *revised
     2026-12-12 r9, inputs §21.7, §21.8*) and the **model** from the models the
     Helm values list for it; enters the **API endpoint** and selects the **credential** (both
     required; accepted 2026-12-11 r7, A-30; FR-048); fills in any of the provider-specific fields
     the Helm values define for the provider (FR-056), e.g. Anthropic `maxTokens` (post-MVP:
     OpenAI `reasoningEffort`; for a Bedrock Model the Bedrock fields are shown, inputs §19.6
     Q-52). Fields left empty are not stored and not sent.
  3. Checkbox adminEdit is pre-set (configured Model kind default, FR-145); admin additionally
     ticks **Admin connect**.
  4. Admin saves; the console validates and commits.
* **Alternate / error flows:**
  * 2a. Name invalid or already used → validation error (FR-030).
  * 2b. API endpoint or credential missing → validation error (FR-050).
  * 2c. Admin changes the provider of a Model with entered values that the change would erase →
    the console asks for confirmation first (FR-057). (Post-MVP: with Anthropic as the only MVP
    provider there is no provider change; 2026-12-12 r9, inputs §21.7, §21.8.)
  * 4a. Model not in the Helm model list → validation error (FR-056).
* **Postconditions:** **[GitOps]**; Model appears in all users' Model pickers; for users it is
  greyed out (adminConnect).

### UC-4 Admin creates a Connection (outbound)

* **Actor:** admin.
* **Preconditions:** required credentials exist (console Credentials created separately, UC-2,
  FR-047; or Kubernetes Secrets).
* **Main flow:**
  1. Admin opens Connections → New (e.g., to create one of the Connections on the to-do list,
     §4.11).
  2. Enters name, one or more named origins (HTTPS, FR-205), optionally path-prefix/method rules
     per origin (none = all allowed, FR-092), and optionally a credential per origin (FR-048,
     FR-094). *(Revised 2026-12-12 r8, inputs §20.4, §20.5: binding credentials to path rules
     withdrawn.)* *(Changed 2026-12-16, inputs §31: was "optionally one credential for the
     whole Connection".)*
  3. Admin saves; the console validates and commits.
* **Alternate / error flows:**
  * 2a. A path rule is malformed → validation error naming the origin and the rule's position
    (rules have no name, FR-206).
  * 2b. An origin is not `https` → validation error (FR-205).
* **Postconditions:** **[GitOps]**; Connection visible to users; attachable by users unless
  adminConnect set.

### UC-5 Admin creates a GitRepository

* **Actor:** admin.
* **Preconditions:** git provider credential exists (FR-047, FR-048).
* **Main flow:**
  1. Admin opens GitRepositories → New.
  2. Enters a console name and the **one remote URL** (e.g., a GitHub repository; HTTPS, host +
     path, `.git` optional; FR-213), and optionally a credential with its scheme (Bearer, Basic +
     username, or custom header; FR-217). There are no origins, path rules, methods or clone
     directory to enter: the egress is derived from the remote URL (FR-214) and the clone
     location from the values file and the console name (FR-215). *(Rewritten 2026-12-12 r8,
     inputs §20.6–§20.12; the former step "the Connection fields as for any Connection (origin,
     allowed path/method rules, credential bindings)" is superseded.)*
  3. The console shows a reminder to set branch protection rules in the repository and/or scope
     the token (inputs §13.9; FR-113). The console does not prescribe or enforce branch names.
  4. Saves.
* **Alternate / error flows:**
  * 2a. Withdrawn (2026-12-12 r8: no separate origin to match, inputs §20.6).
  * 2b. Remote URL is not an HTTPS URL with a host and a repository path, or carries
    credentials, a query or a fragment → validation error naming the field (FR-213).
* **Postconditions:** **[GitOps]**; GitRepository selectable on Workers; Runtime Agents of Workers
  that select it receive clone instructions (FR-112).

### UC-6 User creates a Prompt

* **Actor:** user.
* **Preconditions:** authenticated.
* **Main flow:**
  1. User opens Prompts → New, enters name, description and text.
  2. Permission checkboxes are shown greyed out.
  3. User saves.
* **Alternate / error flows:**
  * 1a. Text exceeds 64 KiB (inputs §18.8; FR-060) → validation error.
  * 3a. Name taken → error.
* **Postconditions:** **[GitOps]**; Prompt available in every user's Prompt picker.

### UC-7 User creates a Worker

* **Actor:** user.
* **Preconditions:** at least the Prompts/Models/Connections/GitRepositories to be used exist.
* **Main flow:**
  1. User opens Workers → New and enters a name.
  2. Builds the system prompt chain: adds Prompt references and inline-text segments and orders
     them.
  3. Selects Connections (outbound) and subscribes the Worker to Endpoints (inbound, UC-21);
     adminConnect Connections and Endpoints are greyed out.
  4. Selects GitRepositories; adminConnect ones are greyed out.
  5. Selects a list of Models, e.g., `alpha` and `beta`; `fable` is greyed out. The form lists
     the Runtime Agents that will be created, one per selected Model, by id
     `<worker-name>-<model-name>`: for Worker `review`, `review-alpha` and `review-beta`
     (inputs §16.2). Next to each selected Model the form shows the informational message of
     FR-058 (A-30). The harness is the single platform harness from the Helm values and is not
     shown (FR-077; *revised 2026-12-16, `00` §34 item 1: was "shown read-only"*).
  6. Withdrawn (2026-12-10 r4: mode chosen per request, constrained by Endpoint type).
  7. Saves.
* **Alternate / error flows:**
  * 5a. A derived Runtime Agent id is not a valid Kubernetes name or duplicates an existing
    Runtime Agent id (e.g., Worker `a-b` + Model `c` vs Worker `a` + Model `b-c`) → validation
    error (FR-030, FR-072).
  * 7a. A selected resource became adminConnect between loading and saving → save rejected with
    a message naming the resource.
  * 7b. A referenced resource no longer exists → save rejected (FR-035).
  * 7c. No Models → UC-8.
* **Postconditions:** **[GitOps]**; one Runtime Agent per Model is deployed; the Worker page shows
  each Runtime Agent's Endpoint URLs for its subscribed Endpoints (UC-18).

### UC-8 User saves a Worker with no Models

* **Actor:** user.
* **Main flow:**
  1. During UC-7 or an edit, the Models list is empty when the user clicks Save.
  2. The console shows a warning: "No Models selected — this Worker will have no runnable
     agents." with Save anyway / Cancel.
  3. User confirms; the Worker is saved.
* **Alternate flow:** 2a. User cancels → returns to the form.
* **Postconditions:** **[GitOps]**; Worker exists with zero Runtime Agents; no Endpoint URLs are
  shown; its Endpoint subscriptions are kept but no Runtime Agent of it receives calls (`404` at
  the Inbound Auth Proxy, FR-179); existing Runtime Agents (when Models were removed by an edit)
  are removed.

### UC-9 User invokes a Runtime Agent — Withdrawn

Withdrawn (2026-12-10: the console is purely for setup, inputs §13.6; callers use the Endpoint URLs, UC-18).

### UC-10 External system triggers a Worker via a webhook Endpoint

The console's part of this use case is configuration only (UC-19, UC-21); the request is handled
entirely by the Inbound Auth Proxy, agentgateway and the runtime (inputs §15.1, §15.2, §18.3,
§18.4).

* **Actor:** external system that signs per Standard Webhooks or in GitHub's format (FR-172;
  inputs §19.7 Q-58).
* **Preconditions:** a `webhook` Endpoint exists with the flag for the caller's side set
  (`external` for GitHub); the Worker to be triggered subscribes to it and has a running Runtime
  Agent; the external system is configured with that Runtime Agent's Endpoint URL
  `<base-url>/<endpoint-name>/<runtime-agent-id>` (e.g.,
  `https://api.example.com/github/review-alpha`) and the shared secret. To trigger several
  Workers, the external system is configured with several URLs.
* **Main flow:**
  1. External system sends `POST` to the Endpoint URL signed per Standard Webhooks v1 or in
     GitHub's format (`X-Hub-Signature-256`) with the shared secret (FR-172).
  2. Ingress routes the request to the **Inbound Auth Proxy**.
  3. The Inbound Auth Proxy resolves the Endpoint from the path, verifies
     the signature with the Endpoint's credential, then checks that the Runtime Agent named
     in the path exists and that its Worker subscribes to the Endpoint (check order: FR-179), and
     forwards the call to agentgateway, passing any remainder of the path after the Runtime Agent
     id and the query string verbatim (FR-187).
  4. **agentgateway** converts the body into an async A2A 1.0 `SendMessage` whose message carries
     the body; a body that is itself an A2A message is likewise encapsulated as the message body
     of a new A2A message in which the correct fields are set (accepted 2026-12-11 r7, A-41). It
     rewrites the request into the kagent A2A `POST` for that one Runtime Agent; the Endpoint is
     not part of the rewritten request (inputs §18.3; FR-088, FR-180).
  5. agentgateway responds `202 Accepted` (FR-180). Whether kagent returns the task immediately
     is unknown — spike required (see 09 group B). *(2026-12-12 G1 consistency, SP-32, SP-35:)* it does — the
     `202` carries the task id and follows the runtime's accept, before the model runs. *(2026-12-14,
     inputs §26.4; `09` A-51, A-52, A-53, Q-60 accepted:)* body limit one constant 16 MiB (`413`
     above it); non-UTF-8 bodies converted lossily; JSON-RPC errors passed through (`200` + error
     body); `messageId` is a fresh `uuid()`, no dedupe. The sender cannot retrieve the result through
     the Endpoint (inputs §18.4).
* **Alternate / error flows:**
  * 3a. Unknown or disabled Endpoint → `404`.
  * 3b. Withdrawn (2026-12-11 r7: Endpoint payload limits removed, inputs §19.6; FR-190).
  * 3c. Signature verification fails → `401`.
  * 3d. Unknown Runtime Agent, or a Runtime Agent whose Worker does not subscribe to the Endpoint
    → `404`, identical to 3a, so subscriptions are not disclosed (inputs §15.1); checked only
    after successful authentication (FR-179; inputs §13.10).
  * 3e. (agentgateway) A non-`POST` request → `405` (accepted 2026-12-10 r6, A-03; FR-179).
  * 3f. Withdrawn (2026-12-11 r7: not requested — dedupe, A-40).
  * 4a. The addressed Runtime Agent is not available → `503`.
* **Postconditions:** the call is traced and logged by the Inbound Auth Proxy, agentgateway and
  the Runtime Agent with identity "endpoint:<endpoint-name>" (FR-192); nothing is recorded by the
  console. Any response the Worker sends to the external system is Worker-specific logic and out
  of scope (inputs §18.4).

### UC-11 Admin toggles permission flags

* **Actor:** admin.
* **Main flow:**
  1. Admin opens any resource; the "Admin edit / Admin connect" checkboxes next to Save, and the
     "Admin relate" checkbox on each relationship the resource holds (each Worker prompt chain
     entry and Model, Connection, GitRepository and Endpoint reference; the credential of a
     Model, Connection, GitRepository or Endpoint), are enabled for the admin (rewritten
     2026-12-12 r8, inputs §20.1; FR-017, UI-3, UI-6).
  2. Admin toggles one or more flags and saves.
  3. The change is committed.
* **Alternate flows:** 2a. Admin sets adminConnect on a resource already attached to Workers →
  existing attachments remain (the flag governs new attachments, FR-015).
* **Postconditions:** **[GitOps]**; new flag semantics apply to all users' API and UI.

### UC-12 User attempts forbidden actions and is denied

* **Actor:** user.
* **Main flow (per case):**
  * a. **adminEdit:** user opens Model `alpha` → form is read-only; Save/Delete hidden or
    disabled with tooltip "Only an admin can edit this resource". A direct API update/delete
    returns `403` with a machine-readable reason `adminEdit`.
  * b. **adminConnect:** in the Worker form, Model `fable` is greyed out and not selectable. A
    direct API save that references it returns `403` reason `adminConnect`.
  * c. **adminRelate** *(rewritten 2026-12-12 r8, inputs §20.1, §20.17)*: a Worker (adminEdit
    unset) has Admin relate set on its reference to Model `alpha` and on one inline prompt chain
    entry. Those two entries show a lock icon; their remove/edit controls are disabled and the
    inline text is read-only, while the Worker's other entries, its other fields (e.g.,
    description) and adding new unlocked entries stay editable. The locked chain entry can still
    be moved up or down with the others (FR-018). An API save that removes, replaces or changes a
    locked entry returns `403` reason `adminRelate`. Likewise, on a Connection whose credential
    relationship has Admin relate set (Connection adminEdit unset), the credential and how it is
    sent are read-only, while origins and rules stay editable (FR-193).
  * d. **Admin-only kind:** user opens a kind whose configured default has adminEdit set
    (shipped: Models, Connections, GitRepositories, Credentials, Endpoints; FR-012, FR-145) → no
    "New" button; API create returns `403` reason `adminOnlyKind`.
  * e. **Flags:** user's checkboxes are greyed out; an API request changing flags returns `403`
    reason `flagsAdminOnly`.
  * f. **Credential value:** user requests the value of an adminEdit Credential → `403`; UI shows
    "•••• (admin only)".
* **Postconditions:** nothing changed.

### UC-13 User deletes a Worker

* **Actor:** user (or admin).
* **Preconditions:** Worker adminEdit unset (or actor is admin). *Revised 2026-12-12 r8
  (inputs §20.3):* the Worker holds no relationship — its Prompt chain has no Prompt references
  and it references no Model, Connection, GitRepository or Endpoint — and nothing references it
  (FR-037). So it has no Runtime Agents and no Endpoint subscriptions when it is deleted.
* **Main flow:**
  1. User first removes the Worker's relationships (UC-7; each removal is a normal edit, subject
     to FR-019). Removing its Models removes its Runtime Agents (FR-074); removing its Endpoint
     subscriptions removes their URLs.
  2. User clicks Delete and confirms; the console removes the Worker's manifest in one commit.
     (Superseded 2026-12-12 r8, inputs §20.3: the confirmation dialog no longer lists Runtime
     Agents and Endpoint subscriptions "that will be removed"; a deletable Worker has none.)
* **Alternate / error flows:**
  * 1a. Worker adminEdit set → Delete not available to users.
  * 1b. Withdrawn (2026-12-12 r8: inputs §20.3 — deletion no longer depends on adminRelate; FR-021
    withdrawn). A relationship with Admin relate set cannot be removed by a user (FR-017), so
    such a Worker stays undeletable for the user until an admin removes that relationship.
  * 1c. *New 2026-12-12 r8 (inputs §20.3):* the Worker still holds or is held by any relationship
    → Delete is disabled and the page lists the relationships to remove (UI-40); a direct API
    delete, by a user or an admin, is rejected with `409 inUse` (FR-200).
  * 2a. *(Answered 2026-12-14 G1, SP-17; was "unknown — spike required".)* Agent tasks in flight
    when a Runtime Agent is removed (step 1) are not cancelled: they run to completion, and
    existing conversations are not deleted by the runtime (`06` V-11). *(2026-12-14, inputs
    §26.3 item 2; 09 A-66 answered:)* the console leaves them to the runtime and deletes no
    conversations; the Worker page says so (UI-40).
* **Postconditions:** **[GitOps]**; Prompts/Models/Connections/GitRepositories/Endpoints it once
  referenced are unaffected.

### UC-14 Change a Credential value

* **Actor:** admin (or user for a user-managed Credential, UC-16).
* **Main flow:**
  1. Actor opens the Credential and types a new value or clicks **Generate** (FR-043).
  2. The console writes the new value into the Credential's Kubernetes Secret; where the value is
     stored outside Kubernetes, ESO pushes it (PushSecret in git, FR-046). *(2026-12-12 G1,
     SP-15, SP-24:)* ESO does not push a changed value Secret until the PushSecret itself changes
     or its refresh interval (default 1 h) passes. *(2026-12-14, inputs §26.2 item 4; Q-70,
     Q-71 resolved:)* the `write-value` commit bumps a force-sync annotation on the PushSecret,
     and ArgoCD sync waves put the PushSecret before the consumers' ExternalSecrets.
  3. ESO refreshes the Kubernetes Secret. *(2026-12-12 G1, SP-07:)* consumers pick up the new
     value without restart (FR-044); whether the Inbound Auth Proxy does is still a spike (09
     group B, SP-07 proxy part).
  4. For Endpoint secrets/tokens, the actor updates the external system or callers (the Endpoint
     may hold the URL of the external system's configuration page, FR-170).
* **Alternate / error flows:**
  * 1a. Withdrawn (2026-12-11 r7: Design default (r7, not a product-owner decision) — no pre-existing provider entries, Q-57).
  * 3a. Withdrawn (2026-12-11 r7: A-28).
  * 4a. Withdrawn (2026-12-11 r7: not requested — rotation overlap, A-15).
* **Postconditions:** dependants use the new value as soon as they pick it up (step 3). A
  credential given as a Kubernetes Secret name + key is not changed through the console (FR-048).

### UC-15 Open telemetry for a Worker or Runtime Agent — Withdrawn

Withdrawn (2026-12-11 r7: not requested — telemetry deep links, A-26).

### UC-16 User-managed Credential (flags unset)

* **Actor:** admin, then user.
* **Main flow:**
  1. Admin creates a Credential (UC-2) and unticks adminEdit and adminConnect (a Credential has
     no adminRelate of its own, inputs §20.1).
  2. Admin creates or edits a Connection with adminEdit unset that binds this Credential (or the
     user binds it, step 4).
  3. User can now display, edit and change the Credential's value (FR-016), change its
     description, and delete it once no object references it (deleting it deletes its value,
     FR-045; FR-037 revised 2026-12-12 r8, inputs §20.3).
  4. User may bind/unbind it on user-editable Models/Connections whose credential relationship
     does not have Admin relate set (the containing Model/Connection owns the relationship and
     its Admin relate flag, FR-017, FR-193; inputs §20.1), provided the Credential is not
     adminConnect (for binding).
* **Alternate flows:** 3a. Admin later sets adminEdit → the user loses edit and value visibility.
* **Postconditions:** **[GitOps]** for metadata changes; value changes only in secret/ESO.

### UC-17 User edits a Prompt used by several Workers

* **Actor:** user.
* **Preconditions:** Prompt adminEdit unset.
* **Main flow:**
  1. User edits the Prompt text and saves.
  2. The rendered system prompt of every referencing Worker changes accordingly (FR-066).
* **Alternate flows:** 1a. Prompt adminEdit set → read-only for the user.
* **Postconditions:** **[GitOps]**.

### UC-18 User views a Runtime Agent's Endpoint URLs

* **Actor:** user.
* **Preconditions:** Worker has at least one Model and subscribes to at least one Endpoint.
* **Main flow:**
  1. User opens the Worker; for each Runtime Agent and each subscribed Endpoint the console shows
     the Endpoint's name, type and enabled sides, and the Runtime Agent's
     **internal** and/or **external** Endpoint URL (one per flag set on the Endpoint), e.g. base
     `https://api.example.com`, Endpoint `github`, Worker `review`, Model `alpha` →
     `https://api.example.com/github/review-alpha`, with a copy button.
  2. The console also shows, per Endpoint, the invocation modes its type allows (FR-186).
  3. The user calls the agent from an external client or system through the Inbound Auth Proxy
     → agentgateway → Runtime Agent.
* **Alternate flows:**
  * 1a. Worker has no Models → no URLs; explanation as in UC-8.
  * 1b. Worker subscribes to no Endpoint → no URLs.
  * 1c. A subscribed Endpoint is disabled (neither flag) → listed as "disabled", no URLs.
  * 1d. Withdrawn (2026-12-11 r7: not requested — base-URL policy, A-19; see Q-51).
  * 1e. Withdrawn (2026-12-11 r7: A-28).
* **Postconditions:** none (read-only).

### UC-19 Admin creates an Endpoint (open, webhook, bearer-token)

* **Actor:** admin (with the shipped Endpoint kind default; see the note at the top of §3).
* **Preconditions:** admin authenticated; for `webhook` and `bearer-token`, the credential holding
  the shared secret or token exists (FR-047, FR-048); ingress/DNS configuration for the chosen
  sides exists in the Helm values.
* **Main flow:**
  1. Admin opens Endpoints → New, enters name and description and chooses the **type**:
     * `open` — no credential; serves async, sync and sync-streaming calls;
     * `webhook` — serves async calls only (input only, inputs §18.4); the admin selects the
       credential holding the shared secret and optionally enters the URL of the configuration
       page on the external system (inputs §5; FR-170);
     * `bearer-token` — serves async, sync and sync-streaming calls; the admin selects the
       credential holding the token.
     The form shows the invocation modes the chosen type serves (FR-186).
  2. Admin sets the flags `internal` and/or `external` (default: `internal` only; accepted
     2026-12-10 r6, A-11). A side's checkbox is greyed out when that side's base URL is not
     configured in the Helm values (inputs §19.6 Q-51; FR-174).
  3. Permission checkboxes are pre-set to the configured Endpoint kind defaults (FR-011, FR-145).
  4. Admin saves.
  5. After sync, the ingress route for each enabled side and the side's DNS record exist
     (FR-176), and the Inbound Auth Proxy has loaded the Endpoint (FR-181).
* **Alternate / error flows:**
  * 1a. Name invalid, duplicate or reserved → validation error (FR-171).
  * 1b. `webhook`/`bearer-token` without a credential, or `open` with one → validation error.
  * 1c. Withdrawn (2026-12-11 r7: no rule that a credential is used by only one Endpoint, inputs
    §19.6 Q-54; FR-173).
  * 2a. `open` with `external` set → warning "Anyone on the internet can call subscribed agents"
    (warning only; accepted 2026-12-10 r6, A-11).
  * 4a. Withdrawn (2026-12-10 r6: no secret generation in the Endpoint form, inputs §18.7).
  * 5a. Withdrawn (2026-12-11 r7: A-28).
* **Postconditions:** **[GitOps]**; Endpoint visible to users; users may subscribe Workers to it
  unless adminConnect is set; the Endpoint URLs of subscribed Workers' Runtime Agents appear on
  those Workers and on the Endpoint (UC-18, UI-22).

### UC-20 Admin disables and re-enables an Endpoint

* **Actor:** admin (or a user if the Endpoint's adminEdit was cleared).
* **Main flow:**
  1. Actor opens the Endpoint, clears both `internal` and `external`, and saves.
  2. The console shows the Endpoint as **disabled**; subscriptions and the credential are kept.
  3. After sync, the Endpoint's ingress routes are removed (a side's DNS record only when no
     enabled Endpoint remains on that side, FR-176) and the Inbound Auth Proxy answers `404` for
     all its URLs, identical to unknown and non-subscribed paths (accepted 2026-12-10 r6, A-11;
     FR-174, FR-179).
  4. Later the actor sets one or both flags again; routes and URLs are restored.
* **Alternate flows:** 1a. Clearing only one flag → only that side's ingress route and URLs are
  removed.
* **Postconditions:** **[GitOps]**; no deletion of the Endpoint, its subscriptions or its credential.

### UC-21 User subscribes a Worker to Endpoints

* **Actor:** user (or admin).
* **Preconditions:** the Worker's adminEdit is unset (or actor is admin).
* **Main flow:**
  1. In the Worker form, the user opens the Endpoints picker, which lists all Endpoints with type
     and enabled sides; adminConnect Endpoints are greyed out for users.
  2. User adds one or more Endpoints (0..n) and/or removes existing subscriptions, then saves.
  3. After sync, the Inbound Auth Proxy accepts paths `<endpoint-name>/<runtime-agent-id>` for each
     of the Worker's Runtime Agents on each newly subscribed Endpoint, and answers `404` for those
     of removed subscriptions (FR-178, FR-179).
* **Alternate / error flows:**
  * 2a. *(Rewritten 2026-12-12 r8, inputs §20.1.)* A subscription whose relationship has Admin
    relate set → the user cannot remove it (lock icon; API returns `403` `adminRelate`); other
    subscriptions can still be added and removed.
  * 2b. Endpoint adminConnect set → user cannot add it (`403` `adminConnect`); removing an existing
    subscription is governed only by that subscription's Admin relate (inputs §20.1, §20.2).
  * 2c. Subscribing to a disabled Endpoint is allowed; the UI notes it is disabled.
* **Postconditions:** **[GitOps]**; each of the Worker's Runtime Agents is callable at its own
  Endpoint URL on every subscribed, enabled Endpoint; no fan-out (inputs §15.1).

### UC-22 External caller calls a Worker through a bearer-token Endpoint (async / sync / sync-streaming)

* **Actor:** external caller holding the token.
* **Preconditions:** a `bearer-token` Endpoint with the caller's side enabled; the Worker
  subscribes to it and has a running Runtime Agent; the caller knows the Endpoint URL (UC-18).
* **Main flow:**
  1. Caller sends an A2A 1.0 JSON-RPC `POST` (header `A2A-Version: 1.0`) to
     `<base-url>/<endpoint-name>/<runtime-agent-id>` with `Authorization: Bearer <token>`,
     selecting the mode by the request form (inputs §17; FR-186): `SendMessage` with
     `configuration.returnImmediately: true` → async; `SendMessage` → sync;
     `SendStreamingMessage` → sync-streaming.
  2. The Inbound Auth Proxy resolves the Endpoint, verifies the token
     against the Endpoint's credential, checks the Runtime Agent and the subscription (FR-178;
     order FR-179) and forwards to agentgateway, passing any path remainder and the query string
     verbatim (FR-187). agentgateway rewrites the call into a kagent A2A request for that one
     Runtime Agent (FR-088).
  3. Depending on the requested mode:
     * **async:** the caller receives the A2A Task and later retrieves the result with `GetTask`
       sent to the same bare Endpoint URL with the same token (accepted 2026-12-10 r6, A-01);
       whether kagent honours `returnImmediately` is unknown — spike required (see 09 group B)
       *(2026-12-12 G1 consistency, SP-32: it does — a submitted task is returned after the runtime's
       accept)*;
     * **sync:** the caller receives the complete answer in one response;
     * **sync-streaming:** the caller receives the answer incrementally until completion.
* **Alternate / error flows:**
  * 2a. Unknown/disabled Endpoint → `404`.
  * 2b. Withdrawn (2026-12-11 r7: Endpoint payload limits removed, inputs §19.6; FR-190).
  * 2c. Missing or wrong token → `401`.
  * 2d. Unknown Runtime Agent, or a Runtime Agent whose Worker does not subscribe to the Endpoint
    → `404`, identical to 2a (inputs §15.1).
  * 3a. Runtime Agent unavailable → `503`.
  * 3b. Withdrawn (2026-12-11 r7: not requested — concurrency limit / `429`, A-18).
  * 3c. Withdrawn (2026-12-11 r7: `returnImmediately` behaviour is a spike, A-40; see step 3).
* **Postconditions:** traced and logged by the Inbound Auth Proxy, agentgateway and the Runtime
  Agent with identity "endpoint:<endpoint-name>" (FR-192); nothing recorded by the console.

### UC-23 Caller calls a Worker through an open Endpoint (async / sync / sync-streaming)

* **Actor:** any caller that can reach the Endpoint's enabled side(s).
* **Preconditions:** an `open` Endpoint with at least one flag set; a subscribed Worker with a
  running Runtime Agent.
* **Main flow:**
  1. Caller sends an A2A 1.0 request to an Endpoint URL of the open Endpoint, without
     credentials, selecting the mode as in UC-22 step 1 (FR-186).
  2. The Inbound Auth Proxy resolves the Endpoint, checks the Runtime Agent and
     the subscription (FR-178, FR-179) and forwards the call to agentgateway, passing any path
     remainder and the query string verbatim (FR-187); agentgateway rewrites it into a kagent A2A
     request for that one Runtime Agent (FR-088).
  3. Responses per mode as in UC-22 step 3 (FR-180, FR-186).
* **Alternate / error flows:**
  * 1a. Unknown/disabled Endpoint, unknown Runtime Agent or non-subscribed Worker → `404`.
  * 1b. Withdrawn (2026-12-11 r7: Endpoint payload limits removed, inputs §19.6; FR-190).
  * 1c. Withdrawn (2026-12-11 r7: not requested — rate limit).
  * 3a. Runtime Agent unavailable → `503`.
* **Postconditions:** traced and logged with identity "endpoint:<endpoint-name>"; all callers of
  the Endpoint share that identity and can therefore see each other's tasks — accepted; to
  differentiate callers, create several Endpoints (inputs §18.5; FR-192).

---

## 4. Functional requirements

### 4.1 Identity and roles

* **FR-001** The console MUST authenticate every UI and API request via OIDC login (accepted
  2026-12-11 r7, A-23). Endpoint URLs are not served by the console; calls to them are
  authenticated by the Inbound Auth Proxy (FR-088, FR-179).
* **FR-002** Every authenticated person has role **user**. A person is additionally **admin** if
  they belong to the group that grants admin, which is set in the Helm values file (accepted
  2026-12-11 r7, A-23). *(2026-12-14, inputs §23 and §26.1 item 3, after SP-40; 09 A-70
  answered:)* a person is also **admin** if their OIDC subject (`sub`) is listed in the
  whitelist ConfigMap `adc-admins` in the console namespace (data key `subjects`, one `sub` per
  line), which the chart renders from the Helm value `auth.adminSubjects`; the console re-reads
  it on change. The Helm admin group is kept beside it: a person is admin if their `sub` is
  listed **or**, when a groups claim is configured (`auth.oidc.groupsClaim`), they are in the
  admin group (`auth.adminGroup`).
* **FR-003** admin ⊇ user: every action permitted to a user is permitted to an admin.
* **FR-004** User identity (IdP subject) is recorded in GitOps commit messages; it is not
  otherwise used for authorization (no ownership: a user can edit a Worker created by another
  user if its flags allow).
* **FR-005** Authorization MUST be enforced server-side in the API; the UI greying-out is a
  convenience and not a control.
* **FR-241 Act as user (new 2026-12-15, inputs §28).** An admin can switch between admin and
  user permissions. While switched to user, the API decides every authorization of the admin's
  requests (writes, allowed actions, Credential value display and write, flags) exactly as for
  a user; the request carries the header `X-ADC-Act-As: user`. The header can only lower the
  role: for a user it is ignored. `GET /me` returns the real role and `actingAsUser`. The
  admin's identity (subject) is unchanged, so commits record it as usual (FR-004).

### 4.2 Permission flags

* **FR-010** *(Rewritten 2026-12-12 r8, inputs §20.1, §20.21.)* Every resource carries two
  boolean flags: adminEdit and adminConnect. Every **relationship** listed in FR-017 carries one
  boolean flag, adminRelate. Only an admin can set or clear any of these flags, on create or
  update. A user request that changes any flag value — including setting adminRelate on a
  relationship the user adds — is rejected with `403`.
* **FR-011 Kind defaults (inputs §18.6; rewritten 2026-12-12 r8, inputs §20.1).** The default
  permission flags of every kind are **configured in the Helm values** (FR-145); they are not
  hard-coded. The chart ships these defaults: Model, Connection, GitRepository, Credential,
  Endpoint — adminEdit **set**, adminConnect unset, except Credential: adminConnect **set** too
  (changed 2026-12-16, inputs §30); Worker, Prompt — both unset. Endpoint is
  handled like every other kind. Defaults apply at creation; an admin may override them at
  creation time. There is no configured default for adminRelate: a new relationship starts with
  it unset (FR-194).
* **FR-012 Admin-only kinds (inputs §18.6).** Resources of a kind whose **configured** default has
  adminEdit set can only be **created** by an admin. With the shipped defaults these are Model,
  Connection, GitRepository, Credential and Endpoint.
* **FR-013 Read.** All resources (including flags and associations) are visible to every
  user. The only hidden data are Credential values (FR-016).
* **FR-014 adminEdit.** If set, only an admin may update or delete the resource. Users see it
  read-only.
* **FR-015 adminConnect (inputs §3; A-25 resolved r7).** If set, only an admin may create a *new*
  association that points to the resource (attaching a Model, Connection, GitRepository or Prompt
  to a Worker, subscribing a Worker to an Endpoint, binding a Credential to a Model, Connection,
  GitRepository or Endpoint). adminConnect works the same for every kind; there is no special rule
  for any kind. Existing associations are unaffected by setting the flag later.
* **FR-016 Credential value visibility (inputs §3, §19.2).** If a Credential has adminEdit set,
  only an admin may see its value. Anyone permitted to set a Credential's value may display it at
  any time. Values are never included in list responses.
* **FR-017 adminRelate — rule (inputs §13.5; rewritten 2026-12-12 r8, inputs §20.1).**
  Associations are **contains** relations: the **containing object** holds each relationship,
  and adminRelate is a flag on **each relationship**, not on an object. The relationships that
  carry it are:
  * on a **Worker**: each Prompt chain entry (a Prompt reference or an inline prompt text), each
    Model reference, each Connection reference, each GitRepository reference and each Endpoint
    subscription;
  * on a **Model**, **Connection**, **GitRepository** and **Endpoint**: its credential
    relationship (a console Credential or a Kubernetes Secret name + key, FR-048; an Endpoint of
    type `open` has none). What the lock covers there: FR-193.

  If adminRelate is set on a relationship, users can see it but only an admin may change or
  remove it (FR-018). The contained object's flags do **not** govern the relationship; its
  adminConnect still governs whether a user may *add* it (FR-015, inputs §20.2). Prompt and
  Credential hold no relationships and have no adminRelate.
* **FR-018 adminRelate — scope (rewritten 2026-12-12 r8, inputs §20.1, §20.17).** For a user, a
  relationship with adminRelate set cannot be removed, cannot have its target replaced and cannot
  have its attributes changed; for an inline prompt chain entry this includes its text. A user
  **may** move a locked Prompt chain entry up or down with the other entries (FR-195).
  Relationships without adminRelate on the same object stay editable and removable, and the user
  may add new relationships (without adminRelate, FR-010), subject to FR-019.
* **FR-019 Composite checks (rewritten 2026-12-12 r8, inputs §20.1).** A user change to a
  containing object's relationships requires **all** of: containing object adminEdit unset
  (FR-014); for each relationship changed or removed, its adminRelate unset (FR-017, FR-018); for
  each added contained object, its adminConnect unset (FR-015).
* **FR-020 Changing a relationship (rewritten 2026-12-12 r8, inputs §20.1, §20.17)** includes:
  removing it; replacing its target; changing its attributes (the text of an inline prompt chain
  entry; on a credential relationship, the fields of FR-193); setting or clearing its adminRelate
  (admin only, FR-010). Reordering the Prompt chain and adding a new relationship are not changes
  to an existing relationship.
* **FR-021** Withdrawn (2026-12-12 r8: inputs §20.3 — an object that holds any relationship
  cannot be deleted by anyone, so "deleting a containing object that has adminRelate set is
  admin-only" (inputs §14.6) no longer applies; superseded by FR-037).
* **FR-022 "Edit is edit."** Edits are not restricted to additions; any field may be changed by
  anyone permitted to edit.
* **FR-023** Every denial returns `403` with a machine-readable reason (`adminEdit`,
  `adminConnect`, `adminRelate`, `adminOnlyKind`, `flagsAdminOnly`, `credentialValue`,
  `secretRefAdminOnly` (added 2026-12-16, inputs §33)) and the offending resource/association
  (for `adminRelate`, the locked relationship; for `secretRefAdminOnly`, the object and its
  credential slot).
* **FR-193 Credential relationship lock (inputs §20.1, §20.21).** adminRelate on the credential
  relationship of a Model, Connection, GitRepository or Endpoint locks only **which credential is
  used and how it is sent**: the credential reference (Credential or Secret name + key) and the
  fields that say how it is sent — for a Connection, where in the request it goes, its name and
  format; for a GitRepository, the scheme, username, header name and format. It does **not** lock
  where the credential is sent: a GitRepository's remote URL, a Connection's origins and rules, a
  Model's base URL and the object's other fields stay governed by the object's adminEdit alone.
  The shape of those fields is specified elsewhere (Connection egress: inputs §20.5;
  GitRepository: inputs §20.6, §20.12).
* **FR-194 Setting adminRelate (inputs §20.1, §20.21).** adminRelate is unset on every
  relationship unless an admin sets it, on create or update of the containing object; clearing it
  is also admin-only (FR-010). Removing a relationship removes its flag. There is no per-kind or
  Helm default for it (FR-011).
* **FR-195 Prompt chain reorder (inputs §20.17).** A user may reorder the whole Prompt chain,
  including entries with adminRelate set. A user save that only moves locked entries is accepted;
  one that removes a locked entry or changes its target or text is rejected with `403`
  `adminRelate`.

### 4.3 Common object rules

* **FR-030 Names (A-22 resolved r7).** Every object has a `name` that is a valid Kubernetes name
  (lowercase letters, digits, dash; inputs §4) and unique per kind; duplicate names are rejected.
  The Runtime Agent id `<worker-name>-<model-name>` must be a valid Kubernetes name. No other name
  length policy applies.
* **FR-031** Withdrawn (2026-12-11 r7: not requested — delete blocking on references, A-24;
  superseded by FR-037, inputs §19.6 Q-46).
* **FR-032** Withdrawn (2026-12-11 r7: not requested — immutable names, A-22; renaming: FR-036).
* **FR-033 Common fields:** name, description (optional), flags. (Status withdrawn 2026-12-11 r7:
  A-28.)
* **FR-034 Concurrent edits (revised 2026-12-11 r7, inputs §19.5, A-31).** When a page loads, the
  console remembers the commit hash it read. On save it creates a branch from that hash, adds a
  commit with the changes, then merges. If the merge has conflicts, the edit fails with an error
  that names the conflict detected, the commit of the change and the commit it attempted to merge
  into. The console has no other conflict-detection logic (no version check, no `409` on a stale
  version). After a merge without conflict the console re-runs its normal save validation on the
  merged result; if that fails, the merge is not pushed and the edit fails with an error that
  names the violated rule, the commit of the change and the commit it attempted to merge into
  (Design default (r7, not a product-owner decision); `04` D-Q-47).
* **FR-035 Referential validation.** Saving an object that references a non-existent console
  object is rejected.
* **FR-036 Stable identifier and renaming (new 2026-12-11 r7, inputs §19.6 Q-47).** Every object
  has a stable identifier, assigned by the console on create, that never changes and is not shown.
  Relations between objects use this identifier; the name is an attribute. Renaming is allowed;
  the new name is validated like any name (FR-030: duplicates rejected; FR-072). Stated
  consequence: Runtime Agent ids (FR-071) and Endpoint URLs (FR-175) are built from names, so
  renaming a Worker, Model or Endpoint changes the affected Runtime Agent ids and Endpoint URLs;
  the old URLs answer `404` (FR-179). No other mechanism is provided.
* **FR-037 Objects with relationships cannot be deleted (new 2026-12-11 r7, inputs §19.6 Q-46;
  revised 2026-12-12 r8, inputs §20.3).** An object cannot be deleted while it has any
  relationship, in either direction: neither one it **holds** (it references another console
  object) nor one that **points at it** (another console object references it). This applies to
  every actor, user and admin alike; the relationships must be removed first, each by a normal
  edit of the object that holds it. A relationship is a reference to another console object
  (FR-035, FR-036): a Worker's Prompt chain entry that references a Prompt and its Model,
  Connection, GitRepository and Endpoint references; a Model's, Connection's, GitRepository's or
  Endpoint's reference to a console Credential. Inline prompt text in a chain entry and a
  credential given as a Kubernetes Secret name + key (FR-048) are not relationships. A user who
  cannot remove a relationship (Admin relate set on it, FR-017) therefore cannot delete the
  object. (r7 text, superseded: only an object that another object references could not be
  deleted.)
* **FR-200 Delete refusal (new 2026-12-12 r8, inputs §20.3, §20.21).** A delete of an object
  that has relationships (FR-037) is rejected with `409` and the body
  `{ "code": "inUse", "contains": [...], "referrers": [...] }`: `contains` names each object it
  holds a relationship to, `referrers` each object that holds a relationship to it (each by kind
  and name, e.g. `Worker 'review'`); either list may be empty. Nothing is deleted. A user's
  delete of an object with adminEdit set is denied with `403` (FR-014, FR-023) whether or not
  it has relationships.

### 4.4 Credential

* **FR-040 Fields:** name, description, type (`api-key`, `bearer-token`,
  `webhook-shared-secret`, `generic`; accepted 2026-12-11 r7, A-31), value (FR-043), flags. A
  console Credential is always created and owned by the console. (Type `basic-auth`: Withdrawn
  (2026-12-11 r7: Design default (r7, not a product-owner decision), FR-049). Reference to an existing secret/ESO entry: Withdrawn
  (2026-12-11 r7: Design default (r7, not a product-owner decision), Q-57 — values managed elsewhere are given as a Kubernetes
  Secret name + key, FR-048).)
* **FR-041** The value is stored only in secret/ESO: in a Kubernetes Secret in the cluster
  (inputs §19.6 D-Q-48; FR-046). Git holds only the Credential object (no value) and, where the
  value is stored outside Kubernetes, the PushSecret manifest that refers to that Secret. The value never appears in git, logs, traces, metrics or error messages.
* **FR-042** Withdrawn (2026-12-11 r7: superseded by inputs §19.2, FR-016).
* **FR-043 Value entry (inputs §19.2, A-44).** The Credential value field is a text field the user
  may type into, with a **Generate** button that fills it with a random webhook-compatible secret
  in the Standard Webhooks format (FR-172); the same value is usable as a GitHub webhook secret,
  which GitHub uses as the key unchanged (FR-172). Generate runs in the browser only; the console API
  does not know about it (inputs §19.6 D-Q-43).
* **FR-044 Changing the value.** A Credential's value can be changed by anyone permitted to edit
  it (UC-14). Whether dependants pick up a changed value without restart is unknown — spike
  required (see 09 group B). *(2026-12-12 G1, SP-07:)* kagent (Model key, injected gateway
  token) and agentgateway pick up a changed value without restart; nothing is needed after a
  value write besides the ESO re-read of the consumer ExternalSecrets (`valueVersion`, `06`
  §3.1). Running conversations keep the old value for up to about 5 minutes (Q-72). Still
  unknown: the Inbound Auth Proxy (spike SP-07 proxy part). For a store outside Kubernetes the
  value must first reach the store (Q-70, Q-71).
* **FR-045 Deletion (A-24 resolved r7; revised 2026-12-12 r9, inputs §21.2).** Deleting a console
  Credential deletes its value. Where the value is stored outside Kubernetes, ESO deletes the
  provider entry (the PushSecret is generated with deletion policy `Delete`, FR-240); the console
  does not delete it in the provider itself.
* **FR-046 Read and write of values (inputs §13.8; revised 2026-12-11 r7, inputs §19.6
  D-Q-48).** The console both **reads and writes** Credential values. A Credential's value is
  stored in a Kubernetes Secret in the cluster, which the console writes and reads; where the
  value is stored outside Kubernetes, the console commits an ESO **PushSecret** manifest that
  refers to that Secret; consumers elsewhere receive the value through ESO (Q-29). (Entries that
  already exist in the secret provider: Withdrawn (2026-12-11 r7: Design default (r7, not a product-owner decision), Q-57).)
* **FR-240 ESO is the only interface to the secret provider (new 2026-12-12 r9, inputs §21.2).**
  The console never calls a secret provider (its API, CLI or SDK) directly, for any operation —
  write, read, display or delete. Its only means of getting a value into or out of a store
  outside Kubernetes is ESO: the value Secret it writes in the cluster and the ESO **PushSecret**
  manifest it commits (FR-046, FR-138). Each Credential has **its own** PushSecret and its own
  entry (key) in the store, holding the whole value under one property; no PushSecret or store
  entry is shared between Credentials. Every generated PushSecret has deletion policy `Delete`,
  so deleting the PushSecret deletes the provider entry (FR-045). The console holds no provider
  credentials and needs no network access to the provider. Behaviour that ESO does not document
  (removing a PushSecret data entry, finalizers, the value Secret deleted before the PushSecret,
  provider soft-delete semantics) is checked by spike SP-24 (09). *(2026-12-12 G1, SP-24:)*
  deleting the PushSecret removes the whole provider entry (all versions) in every order of
  deleting the value Secret and the PushSecret, and is retried until the provider is reachable;
  deleting the value Secret alone also deletes the entry (Q-73). ESO does not detect two
  PushSecrets on one entry, so the one-entry-per-Credential rule is kept by the console.
* **FR-047 No inline Credential creation (inputs §18.7).** Credentials are created only as
  Credentials (UC-2). The forms of other kinds only **select** an existing Credential (or name a
  Kubernetes Secret, FR-048); they offer no "create Credential" action.
* **FR-048 Specifying a credential (new 2026-12-11 r7, inputs §19.2).** Wherever an object needs a
  credential (Model credential, a Connection origin's credential (changed 2026-12-16, inputs §31; r8, inputs §20.5: was the one Connection credential), GitRepository credential, Endpoint shared
  secret or token, …), the user chooses **one** of:
  * **a console Credential** — the console controls the lifecycle of the associated secret and,
    if the value is stored outside Kubernetes, creates the manifests that make it available in the
    cluster; or
  * **a Kubernetes Secret name + key** — the console does **not** control that secret's lifecycle;
    if the value lives in a remote store, someone else must provide the mechanism that puts it
    into that Kubernetes Secret.

  Naming (by name + key) the Secret that a console Credential created is neither checked nor
  prevented.

  *(2026-12-16, inputs §33:)* only an **admin** may set, change or remove a Kubernetes Secret
  name + key (`secretRef`) in any credential slot, whatever the object's flags; a user's create or
  update that does is rejected with `403 secretRefAdminOnly` naming the object and the slot. An
  unchanged `secretRef` does not block a user's other edits of an object they may edit (a
  Connection origin carrying one may be renamed and its URL and rules changed, not removed).
  Users may still select a console Credential (FR-015 applies). In the form the "Kubernetes
  Secret" choice is disabled for users with the reason, and a stored Secret reference is
  read-only.
* **FR-049 Values are injected as stored (new 2026-12-11 r7; Design default (r7, not a product-owner decision), `05` DM-Q-24).** A
  Kubernetes Secret named by name + key holds the value exactly as it is to be injected (already
  encoded, if an encoding is needed); a Credential value is likewise injected as stored. The
  console computes no encodings. *(2026-12-12 r8, inputs §20.12:)* the GitRepository **Basic**
  scheme (FR-217) sends `base64(<username>:<token>)`, built from the stored token by the egress
  path, not by the console — unknown — spike required (see 09 group B; Q-59). *(2026-12-12 G1,
  SP-39: agentgateway can build it; Q-59 closed.)*

### 4.5 Model

* **FR-050 Fields (revised 2026-12-11 r7, inputs §19.3 A-30, §19.4).** name (free-form, FR-051);
  **provider** — Anthropic (Claude), Bedrock or OpenAI (Codex) (*revised 2026-12-12 r9, inputs
  §21.7, §21.8:* the MVP supports **Anthropic only**; Bedrock and OpenAI are post-MVP and their
  facts are kept for then; the MVP console rejects any other provider with a validation error);
  **model** (one of the models the
  Helm values list for the provider, FR-056); **API endpoint** (required); **credential**
  (required; FR-048); the **provider-specific fields** defined in the Helm chart for the provider
  (FR-056); flags. A field with no value is not stored and is not sent in the inference call.
  Reasoning effort is not a separate field: it is the OpenAI field `reasoningEffort` (post-MVP,
  inputs §21.8). No Model
  field is part of the Runtime Agent id (inputs §15.3). *Revised 2026-12-12 r8 (inputs §20.4):*
  the API endpoint is an `https://` URL; any other scheme (incl. `http://`) is rejected. The form
  shows it as a URL field with a fixed `https://` label (UI-50).
* **FR-051** Models are created by admins; the set of Models is not fixed by the product. Model
  names are **free-form and chosen by the admin**; the console never generates them and does not
  require a name to describe provider, model or settings (inputs §16.1). Example set: `alpha`
  (Claude Haiku, attachable by users), `beta` (Claude Sonnet, attachable by users), `fable`
  (Claude Fable, adminConnect).
* **FR-052** Editing a Model re-deploys every Runtime Agent derived from it. Changing a Model's
  fields does not change Runtime Agent ids or Endpoint URLs (inputs §15.3, §16.1).
* **FR-053 Inference (inputs §18.2, §19.3 A-30).** Inference calls are made by the runtime and are
  **not** routed through agentgateway; nothing is added on top of the runtime's model
  configuration. The Model's API endpoint is permitted for the agents of Workers that use the
  Model (FR-058, FR-091). Whether a Runtime Agent with egress restrictions still reaches its
  Model's API endpoint is unknown — spike required (see 09 group B). *(2026-12-12 G1, SP-03:
  it does — the runtime allows the Model's API endpoint with or without Connections; nothing is
  added by the console. Side effects for the threat model: Q-66.)*
* **FR-054 Provider-specific fields applied (revised 2026-12-11 r7, inputs §19.4).** The Runtime
  Adapter sets each stored provider-specific field in the runtime's model configuration (kagent
  ModelConfig provider block); fields without a value are not sent. The console sends no other
  provider parameters. (MVP: the `anthropic` block only; the `bedrock` and `openAI` blocks are
  post-MVP — 2026-12-12 r9, inputs §21.7, §21.8.)
* **FR-055** Withdrawn (2026-12-10 r3: Helm reasoning switch no longer needed).
* **FR-056 Models and fields defined in the Helm chart (revised 2026-12-11 r7, inputs §19.4,
  §19.3 A-42).** The Helm chart defines, per provider, the available models and the
  provider-specific fields shown in the Model form; fields are not hard-coded in the console. The
  chart's shipped field set and defaults equal the kagent ModelConfig fields and defaults recorded
  in `research/kagent-modelconfig.md` (kagent @ f5926c88). *Revised 2026-12-12 r9 (inputs §21.7,
  §21.8):* the MVP chart defines the provider-independent fields and the **Anthropic** row only;
  the Bedrock and OpenAI rows are **post-MVP** and are kept here for then:

  | Provider | Fields (kagent ModelConfig provider block) |
  |---|---|
  | All providers (provider-independent ModelConfig fields; inputs §19.6 Q-53) | `stream`, `defaultHeaders` |
  | Anthropic (Claude) — `anthropic` | `baseUrl` (set from the Model's API endpoint, FR-050), `maxTokens`, `promptCaching`, `cacheTTL` |
  | Bedrock — `bedrock` (**post-MVP**, inputs §21.7) | `region`, `additionalModelRequestFields`, `promptCaching`, `cacheTTL`, `guardrail.identifier`, `guardrail.version`, `guardrail.trace`, `readTimeout`, `connectTimeout` |
  | OpenAI (Codex) — `openAI` (**post-MVP**, inputs §21.8) | `baseUrl` (set from the Model's API endpoint, FR-050), `organization`, `temperature`, `maxTokens`, `maxCompletionTokens`, `topP`, `frequencyPenalty`, `presencePenalty`, `seed`, `n`, `timeout`, `reasoningEffort`, `apiFormat` |

  *(2026-12-14, owner B2, inputs §26.2 item 2; 09 A-68, A-69 withdrawn:)* the Anthropic `temperature`, `topP` and `topK` and the
  provider-independent `tls.disableVerify` are **not shipped** in the MVP chart: the Anthropic API
  rejects the first three for every shipped model id, and `tls.disableVerify` has no effect behind
  the runtime's egress gateway (SP-34). Fields stay configuration; an installer may add them.

  Types, allowed values and defaults are those of the research file, except that Anthropic
  `maxTokens` has **no default** (*revised 2026-12-12 r8, inputs §20.19*): left blank it is not
  stored or sent and the runtime default applies (8192; *2026-12-14, inputs §26.4, 09 A-71*). An installer may remove
  fields from the configuration so they are not shown. For a Bedrock Model the Bedrock fields are
  shown (inputs §19.6 Q-52; post-MVP, inputs §21.7). The values file must provide a default for
  every field the API provider requires (inputs §19.6 Q-52; for the MVP this is narrowed to the
  Anthropic provider, inputs §21.7, §21.8). The console rejects a Model whose model is not in the
  list. A Helm upgrade **fails** if it would remove a model id, a field, or an allowed value of an
  enum field that a Model uses (A-42, inputs §19.4; "option" includes an allowed value:
  Design default (r7, not a product-owner decision), `08` I-38), or a base URL used by any Endpoint (inputs §19.6 Q-51, FR-174).
  Every such failure message names the objects blocking the upgrade.
* **FR-057 Provider change (new 2026-12-11 r7, inputs §19.4).** When editing a Model, changing its
  provider in a way that would erase entered values requires a confirmation first. *Post-MVP
  (2026-12-12 r9, inputs §21.7, §21.8):* with Anthropic as the only MVP provider a provider change
  cannot occur; the rule applies once Bedrock or OpenAI is added.
* **FR-058 Model API note on the Worker (new 2026-12-11 r7, inputs §19.3 A-30).** Where a Worker
  shows a Model it uses, the console shows an informational message with the URL and path set for
  that Model and a general note that these APIs are permitted for the Worker's agents.

### 4.6 Prompt and prompt chaining

* **FR-060 Prompt fields:** name, description, text (at most **64 KiB**; inputs §18.8), flags.
  A Prompt has **no format field** (markdown / plain was never requested; *revised 2026-12-12 r8,
  inputs §20.16*).
* **FR-061** Withdrawn (2026-12-11 r7: not requested — prompt nesting rule, A-26).
* **FR-062 Chain.** A Worker's system prompt is an ordered list of items; each item is either a
  Prompt reference or inline text (inputs §4). The order is user-defined and significant.
* **FR-063 Rendering.** The rendered system prompt is the items concatenated in order, each item
  followed by a newline (inputs §19.6 Q-48). The console appends system-generated, read-only sections after the chain: Connection
  usage (FR-102) and GitRepository instructions (FR-112) (accepted 2026-12-11 r7, A-27).
* **FR-064** Withdrawn (2026-12-11 r7: not requested — duplicate-Prompt warning).
* **FR-065** Withdrawn (2026-12-11 r7: not requested — live preview, counts).
* **FR-066** Editing a Prompt changes the rendered system prompt of every referencing Worker
  (UC-17). *(Answered 2026-12-14 G1, SP-18; was "unknown — spike required".)* The runtime picks
  up such a change without another change, for conversations started after it (within about
  20 s in the spike). Conversations already open keep the old prompt *(2026-12-14, inputs
  §26.3 item 2; 09 A-67 answered: a Prompt edit reaches new conversations only)*.
* **FR-067** Withdrawn (2026-12-11 r7: not requested — rendered-size and distinct-Prompt caps, A-26).

### 4.7 Worker and its Runtime Agents (one per Model)

* **FR-070 Fields:** name; system prompt chain; Connections (outbound); GitRepositories; Endpoint
  subscriptions (0..n Endpoints, FR-177); Models (zero or more); flags. The Worker also carries
  defaults for runtime agent templates and harnesses (inputs §2; FR-079), which the Runtime
  Adapter maps; they are not editable in the MVP UI. (Invocation-mode field withdrawn r4; harness
  override withdrawn r2; concurrency limit withdrawn 2026-12-11 r7: not requested, A-18.)
* **FR-071 One Runtime Agent per Model (inputs §15.3, §16.2).** A Worker's Models are a **list**.
  For each selected Model the console deploys exactly one Runtime Agent whose **id** is
  `<worker-name>-<model-name>`. Example: Worker `review` with Models `alpha` and `beta` → two
  Runtime Agents, `review-alpha` and `review-beta`. Each Runtime Agent is configured with the
  Worker's rendered system prompt, Connections, GitRepositories, the platform harness (FR-077) and
  that Model, and made reachable through the Worker's subscribed Endpoints (FR-175).
* **FR-072 Duplicate Runtime Agent ids (A-22 resolved r7).** Because names may contain dashes, two
  pairs could produce the same Runtime Agent id (Worker `a-b` + Model `c` vs Worker `a` + Model
  `b-c`). The console MUST reject a save that would create a duplicate Runtime Agent id.
* **FR-073 Zero Models.** A Worker with no Models can be saved after a warning (UC-8); it has no
  Runtime Agents and no Endpoint URLs; its Endpoint subscriptions are kept.
* **FR-074 Diffing.** Adding a Model creates its Runtime Agent; removing a Model deletes its Runtime
  Agent; any other change updates all Runtime Agents of the Worker. The change is one GitOps commit
  containing the Worker manifest and the generated manifests of its Runtime Agents (FR-136).
* **FR-075** Withdrawn (2026-12-11 r7: A-28).
* **FR-076 Delete (revised 2026-12-12 r8, inputs §20.3).** A Worker can be deleted only when it
  has no relationships (FR-037), so it has no Models (hence no Runtime Agents, FR-074) and no
  Endpoint subscriptions; deleting it removes only its own manifest. Removing a Model or an
  Endpoint subscription from a Worker removes that Runtime Agent or subscription and its inbound
  routes. (r7 text, superseded: "Deleting a Worker deletes all its Runtime Agents, its Endpoint
  subscriptions and the inbound routes for them.")
* **FR-077 Harness (inputs §13.1, §14.5, §15.5).** All Runtime Agents use **one harness**, set in
  the Helm values: the multi-provider **kagent harness**, run from **this project's own harness
  image**, layered on the kagent Go ADK image (`golang-adk`) and adding `curl`, `jq` and other
  tools agents need (FR-103). There is no per-Worker harness override in the MVP. The Worker form
  does not show the harness (*revised 2026-12-16, `00` §34 item 1: the console hides kagent
  objects; was "shows the platform harness read-only"*), and the console API does not expose it
  (*revised 2026-12-16, `00` §34 item 1, adc-dqr.6.2: the read-only platform harness endpoint E38
  and the harness name in the configuration E2 are withdrawn*). The harness is an operator
  setting in the Helm values, used only by the generator.
* **FR-078 Endpoint URLs.** For each Runtime Agent the console displays one Endpoint URL per
  subscribed Endpoint and per side (`internal` / `external`) enabled on it (FR-175).
* **FR-079 Default AgentTemplate (inputs §13.2).** MCP tools and Skills MAY be preset in the
  default AgentTemplate by the admin/platform. They are **not editable in the console**. (The
  read-only presets panel and its neutrality exemption are withdrawn 2026-12-11 r7: not
  requested, A-16.)

* **FR-242 Worker sessions (new 2026-12-15, inputs §29).** For each Worker the console lists the
  sessions the runtime recorded for its Runtime Agents (one per Model) from the callers of its
  Endpoints, newest first, with metadata only: start time, time of the last activity, Runtime
  Agent and its Model, Endpoint. Anyone who may view the Worker may see the list. The console
  only reads the runtime's records; it never changes, continues or deletes a session.
* **FR-243 Session transcript and download (new 2026-12-15, inputs §29).** A user who may edit
  the Worker (FR-014: admin, or user when adminEdit is not set) may open one
  session: a read-only transcript in time order (user and agent messages, the agent's tool
  calls and their results, timestamps) and the complete session as JSONL (one JSON object per
  line, the runtime's own records) for download. Anyone else gets `403 forbidden`.

### 4.8 Invocation (outside the console) and endpoints

The console is purely for setup (inputs §13.6): it does not invoke Runtime Agents and keeps no
invocation history.

* **FR-080** Withdrawn (2026-12-10: the console does not invoke agents).
* **FR-081** Withdrawn (2026-12-10: sync is served by the runtime, FR-186).
* **FR-082** Withdrawn (2026-12-10: sync-streaming is served by the runtime, FR-186).
* **FR-083** Withdrawn (2026-12-10: no console invocation history).
* **FR-084** Withdrawn (2026-12-10: no console invocation UI).
* **FR-085** Withdrawn (2026-12-10: trace context originates at the Inbound Auth Proxy, FR-151).
* **FR-086** Withdrawn (2026-12-10: no console-side concurrency limits).
* **FR-087** Withdrawn (2026-12-10 r2: URL form replaced by the Endpoint URL, FR-175).
* **FR-088 Call path (inputs §13.6, §14.1, §14.4, §18.3).** Callers reach Runtime Agents only
  through an **Endpoint**, and every call — internal and external alike — takes the same path:
  1. **Inbound Auth Proxy** (built by this project for the MVP, FR-185; later replaced by an API
     gateway): authentication only — it resolves the Endpoint and side, authenticates the call according to the Endpoint's type (FR-172),
     checks that the addressed Runtime Agent's Worker subscribes to the Endpoint (FR-178),
     strips credential and identity headers (FR-191), and forwards the call, including the path
     remainder and query string (FR-187), to agentgateway;
  2. **agentgateway**: processes the full URL path and query string and performs any further
     actions — for `webhook` Endpoints it encapsulates the body in an async A2A 1.0 `SendMessage`
     (FR-180) — and rewrites the request into a correct kagent A2A `POST` for the one addressed
     Runtime Agent; the Endpoint is removed in the rewrite. Whether agentgateway can do this as
     intended is unknown — spike required (see 09 group B) *(2026-12-12 G1 consistency, SP-35, SP-36: it can,
     `06` §6.3, §6.4; the webhook body limit, non-UTF-8 bodies and JSON-RPC errors were
     accepted 2026-12-14, inputs §26.4: `09` A-51, A-52, A-53)*;
  3. **kagent controller**, which serves the Runtime Agent (no fan-out, inputs §15.1).
* **FR-089** Withdrawn (2026-12-10 r4: mode chosen per request, constrained by Endpoint type).

### 4.9 Connection (outbound)

A Connection is **outbound only**; inbound configuration is on Endpoints (inputs §14.1, §4.16).

* **FR-090 Fields (revised 2026-12-12 r8, inputs §20.4, §20.5, §20.21):** name; **egress**:
  one or more **named origins**, each {origin name (unique within the Connection), origin
  (`https://` host + optional port; HTTPS only, FR-205), list of **rules** (optional, may be
  empty)}; a rule is {**path prefix**, HTTP methods} plus an internal rule id that is never shown
  (FR-206); **credential** (optional, **one per Connection**: a credential per FR-048 + injection
  method such as `Authorization: Bearer` or a custom header; the value is injected as stored,
  FR-049); flags.
  (Basic-auth encoding by the console: Withdrawn (2026-12-11 r7: Design default (r7, not a product-owner decision), FR-049).)
  (Single origin per Connection, exact-match path patterns, user-visible rule names and per-rule
  credential bindings: Withdrawn (2026-12-12 r8: inputs §20.5).)
* **FR-091 Deny by default.** A Runtime Agent may reach only: its Models' API endpoints (FR-053),
  and origins/paths/methods allowed by its Worker's selected Connections and GitRepositories. All
  other egress is denied.
* **FR-092 Path rules (revised 2026-12-12 r8, inputs §20.5).** Per origin of a Connection:
  * an origin with **no rules** allows every method on every path (**default allow**);
  * an origin with **at least one rule** is **default deny**: a request is allowed only if its
    path starts with a rule's path prefix (the prefix itself and anything after it; there is no
    exact match) and its method is one of that rule's methods;
  * removing the last rule of an origin returns it to default allow.
  Rules only allow; they carry no credential, so no precedence between rules is needed. (Most
  specific matching rule wins and its credential is injected (inputs §19.6 Q-49): Withdrawn
  (2026-12-12 r8: inputs §20.5, no per-rule credentials).)
* **FR-093 Multiple Connections per origin (inputs §1).** Several Connections MAY target the same
  origin with different path rules and credentials. (Rejecting Workers with overlapping
  Connections is withdrawn 2026-12-11 r7: not requested, A-17.)
* **FR-094 Credential injection (revised 2026-12-12 r8, inputs §20.5; changed 2026-12-16,
  inputs §31).** Each origin of a Connection has its own optional credential; if set, it is
  injected by the egress path on every request to **that origin** only, and an origin without a
  credential gets none. There is no Connection-level credential or default; the same Credential
  may be chosen on several origins. The Runtime Agent never receives the secret value.
  (Credentials bound to individual rules: Withdrawn (2026-12-12 r8: inputs §20.5).) *(Superseded
  2026-12-16, inputs §31: "A Connection's credential, if set, is injected … on every request to
  every origin of that Connection" (r8).)*
* **FR-095** Withdrawn (2026-12-10 r2: inbound configuration moved to Endpoint).
* **FR-096** Withdrawn (2026-12-10 r2: Webhook ID replaced by the Endpoint name).
* **FR-097** Withdrawn (2026-12-10 r2: webhook URL replaced by the Endpoint URL).
* **FR-098** Withdrawn (2026-12-10 r2: verification defined per Endpoint type, FR-172).
* **FR-099** Withdrawn (2026-12-10 r2/r3: dispatch defined for Endpoints, no fan-out).
* **FR-100** Withdrawn (2026-12-10 r2: replaced by FR-181).
* **FR-101** Changing a Connection updates all Runtime Agents of Workers that use it.
* **FR-102 Agent-visible addresses (accepted 2026-12-11 r7, A-27).** The console tells each
  Runtime Agent, in a system-generated read-only section of its rendered system prompt, the
  agent-visible base URL of every attached Connection/GitRepository origin, the allowed
  paths/methods (or that all are allowed, for an origin without rules, FR-092; r8), and how to
  call them (the Runtime Adapter defines the address scheme).
* **FR-103 Agent capabilities (inputs §13.4, §15.5).** Runtime Agents MUST be able to make HTTP
  requests and run git. Verified (kagent harness research 2026-12-10): the stock Go ADK image
  `golang-adk` has `git` but no `curl` or `jq`, and has no pre-snapshot install hook. This project
  therefore builds its **own harness image** (`FROM golang-adk` + the tools agents need, `curl`
  and `jq`; built in CI per kagent release from the digest-pinned base; accepted 2026-12-10 r6,
  A-08), set in the Helm values (FR-077). The generated instructions (FR-102, FR-112) rely only on
  tools present in that image.
* **FR-104** Withdrawn (2026-12-10 r2: replaced by FR-182).
* **FR-105 Connection is outbound only (inputs §14.1).** A Worker's Connection list only grants
  egress.
* **FR-106 Per-Runtime-Agent egress authorization.** The egress path MUST allow each Runtime Agent
  only the Connections and GitRepositories of its Worker. *(Rewritten 2026-12-14, owner decision
  A6, inputs §25:)* each Connection and GitRepository has its own hostname on the egress gateway,
  and each Runtime Agent's runtime egress policy grants exactly the hostnames of its Worker's
  Connections and GitRepositories (`06` §2.3, §4; verified by SP-A6). There is no per-agent
  gateway token. *(Superseded: per-Runtime-Agent gateway token checked by the gateway, `06`
  §2.4 — withdrawn 2026-12-14, A6.)*
* **FR-205 HTTPS only (new 2026-12-12 r8, inputs §20.4).** All egress is HTTPS; HTTP is not
  supported for now. The console accepts only `https` URLs in Connection origins, the
  GitRepository remote URL, the Model base URL and the Endpoint external configuration URL, and
  rejects any other scheme with a validation error naming the field (`422`). (How the form shows
  the scheme: UI-50, inputs §20.4.)
* **FR-206 Rule identity (new 2026-12-12 r8, inputs §20.5, §20.21).** Egress rules have no
  user-visible name. The console gives each rule an internal id, unique within its origin and
  stable across edits, that is never displayed. Origin names stay user-visible and unique within
  the Connection.

### 4.10 GitRepository

* **FR-110 (inputs §2, §14.3; rewritten 2026-12-12 r8, inputs §20.6).** A GitRepository is a
  **kind of Connection with exactly one remote**, not an object that contains a Connection. Its
  fields are: name (FR-216), the **remote URL** (FR-213), an optional credential with its scheme
  (FR-217), and flags. The remote URL is its only origin: it has no origins list, no path rules,
  no user-named egress origin or rule (its egress is derived, FR-214) and no clone directory
  (FR-215). Its addition over a Connection is the clone instructions of FR-112. *(Superseded
  text: "it has the Connection fields (origin, egress rules, credential bindings) plus the remote
  URL".)*
* **FR-111** GitRepositories are selected on Workers separately from Connections; adminConnect
  applies as for Connections (FR-015). *(Rewritten 2026-12-12 r8, inputs §20.1:)* adminRelate
  sits on each Worker reference to a GitRepository and on the GitRepository's credential
  relationship, where it locks the credential and its scheme fields but not the remote URL
  (FR-017, FR-193).
* **FR-112 Clone instructions (inputs §11, §14.3; accepted 2026-12-11 r7, A-27).** For each
  GitRepository on a Worker, the console appends system-prompt instructions telling the Runtime
  Agent to obtain an up-to-date clone of the remote through the egress path with injected
  credentials: one instruction form per GitRepository, default branch from `origin/HEAD`, no
  branch field. *(Revised 2026-12-12 r8, inputs §20.9:)* the clone goes into
  `<clone root>/<GitRepository console name>` (FR-215); the instructions are generated, not
  stored on the GitRepository (no per-object instruction or directory field).
* **FR-113 Reminder (inputs §13.9, §14.2; revised 2026-12-12 r8, inputs §20.11).** When an admin
  configures a GitRepository, the console reminds them to set branch protection rules in the
  repository and/or scope the token; enforcement is the admin's responsibility. Whether the agent
  can push is decided by the credential's scopes, not by egress paths (FR-214). The console does
  not prescribe, assign or enforce branch names.
* **FR-114 Future behaviour.** When multi-repo workspaces are available (kagent 1.2), the Runtime
  Adapter maps GitRepositories to workspaces instead of clone instructions; the GitRepository
  object model does not change.
* **FR-213 Remote URL (new 2026-12-12 r8, inputs §20.4, §20.6, §20.8).** A GitRepository has
  exactly **one remote URL**: HTTPS only (FR-205), a host (optional port) and the repository
  path; no credentials, query or fragment. The URL is **not** required to end in
  `.git`. How the `https://` prefix is shown in the form is common to every URL field (inputs
  §20.4).
* **FR-214 Derived egress (new 2026-12-12 r8, inputs §20.6, §20.7, §20.11).** A GitRepository's
  egress is derived from its remote URL and is not edited: requests with method **GET** or
  **POST** to the remote URL's origin, on the remote URL's path and anything below it (path
  prefix), are allowed; nothing else of that GitRepository is. These are the methods of git smart
  HTTP (`GET …/info/refs?service=…`, `POST …/git-upload-pack`, `POST …/git-receive-pack`); they
  are fixed and not shown. There is **no read-only mode by path**: fetch and push use the same
  derived egress, and whether a push succeeds is decided by the credential's scopes (FR-113).
  In terms of §4.9 the GitRepository is one origin with one fixed rule {path prefix = the remote
  URL's path, methods GET and POST} and one credential (FR-217); the generic Connection egress
  rules (FR-091, FR-092, FR-094) apply unchanged.
* **FR-215 Clone root (new 2026-12-12 r8, inputs §20.9).** The Helm values file sets the
  directory inside the agent's sandbox into which GitRepositories are cloned (the **clone
  root**). Each GitRepository is cloned into the subdirectory of the clone root named after the
  GitRepository's console name. A GitRepository has no clone-directory field. (A rename changes
  the subdirectory, as it changes other name-derived values, FR-036.)
* **FR-216 Name independent of the remote (new 2026-12-12 r8, inputs §20.10).** A GitRepository's
  console name is chosen freely (FR-030) and is independent of the remote repository's name; the
  console neither derives the name from the URL nor rejects two GitRepositories whose remotes have
  the same repository name.
* **FR-217 Credential scheme (new 2026-12-12 r8, inputs §20.12).** A GitRepository has at most
  **one** credential (FR-048), sent on every request to its remote, with a **scheme**:
  * **Bearer** — `Authorization: Bearer <token>`;
  * **Basic** — plus a **username**; sends `Authorization: Basic base64(<username>:<token>)`;
  * **Custom header** — a header name and a format (e.g. `PRIVATE-TOKEN` / `{{value}}`).

  The scheme selector carries a hint: GitHub → Basic, username `x-access-token`; GitLab → Basic,
  username `oauth2` (or Custom header `PRIVATE-TOKEN`); Bitbucket Cloud → Basic, username
  `x-token-auth`. The console does not auto-fill per host. The console computes no encoding
  itself (FR-049); for Basic the header is built from the stored token by the egress path —
  whether agentgateway can do that is unknown — spike required (see 09 group B; Q-59).
  *(2026-12-12 G1, SP-39: it can — the egress gateway encodes the stored token with the username
  at request time, `06` §3.5.)*

### 4.11 Initial Connections to create (to-do list)

There is **no Connector catalog** and no Connection templates (inputs §14.2).

* **FR-120** Withdrawn (2026-12-10 r2: no Connector catalog / templates).
* **FR-121** Withdrawn (2026-12-10 r2: no templates).

The table below is **informational, not a requirement**: the Connections an admin intends to
create early on (inputs §9), each as an ordinary Connection (or GitRepository).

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
| Cloud provider | restricted read-only | AWS (*2026-12-12 r9, inputs §21.9:* not delivered in the MVP if it needs SigV4 signing — SigV4-signed Connections are post-MVP) |

### 4.12 Storage and GitOps

* **FR-130** Every console object is persisted as one of: (1) a Kubernetes manifest in the GitOps
  repo, synced by ArgoCD; (2) an entry in the Helm values file; (3) a secret in secret/ESO. The
  console has no other persistent store. Console objects are stored as **ConfigMaps**, with the
  console kind carried in an annotation (inputs §13.11, ADR-001).
* **FR-131** Each successful mutation produces one commit whose message includes the acting
  user's IdP subject (inputs §6); commit format: `05-data-model.md` §8.3 (accepted 2026-12-11 r7,
  A-31).
* **FR-132** Withdrawn (2026-12-11 r7: not requested — commit secret scanning).
* **FR-133** Withdrawn (2026-12-11 r7: not requested — ArgoCD refresh request).
* **FR-134** Withdrawn (2026-12-11 r7: A-28).
* **FR-135** The console reads object state only from the GitOps repo; it does not read live or
  runtime status from the cluster (inputs §19.5, A-28). Out-of-band manifests without permission
  flags get the configured kind defaults (accepted 2026-12-11 r7, A-43).
* **FR-136 (revised 2026-12-11 r7, inputs §19.5, A-28).** The GitOps repo holds the console objects
  and the manifests of the runtime objects the Runtime Adapter generates for them; the console
  commits both in the same commit (ADR-001, ADR-002). Layout: `05-data-model.md` §8 (accepted
  2026-12-11 r7, A-31).
* **FR-137 Storage Backend (inputs §13.11).** All persistence of console objects goes through a
  modular **Storage Backend** interface that MUST allow switching later to CRDs, or to kro /
  Crossplane compositions, without changing the console object model, API or UI (NFR-010).
* **FR-138 Cluster access (new 2026-12-11 r7, inputs §19.6).** The console has no cluster access
  except using the ESO PushSecret feature and reading the values of Credentials (FR-046). It does
  not read the values of Secrets that are not Credentials. *(Revised 2026-12-12 r9, inputs
  §21.2:)* it has no access to the secret provider either; ESO is its only interface to it
  (FR-240).
* **FR-139 Regeneration of generated manifests (new 2026-12-11 r7; Design default (r7, not a product-owner decision), Q-56).** A change
  made in the console regenerates the generated manifests it affects in the same commit (FR-136).
  On startup the console regenerates all generated manifests and commits any difference. This
  covers Helm values changes (a Helm upgrade restarts the console) and out-of-band git edits of
  console objects (at the next restart).

### 4.13 Helm configuration

* **FR-140** The console is installed with a Helm chart. The values file holds configuration only;
  secrets are created separately via secret/ESO and referenced by name.
* **FR-141** Values include (inputs §7, §14.1, §18.3, §18.6, §19.3, §19.4): target cluster API
  endpoint and credential reference (k8s Secret or ExternalSecret); cloud credentials
  (ExternalSecret); GitOps repo URL and git credentials (ExternalSecret); the **internal** and
  **external** base URLs for Endpoint URLs (FR-175); the **runtime namespace**, chosen by the
  installer (inputs §19.5; everything else is in one namespace, the console namespace, which is
  the namespace the Helm chart is installed into, inputs §19.6); the ingress and DNS configuration for
  Endpoints (FR-176); the inbound proxy configuration (FR-188); the harness image (FR-077,
  FR-103); the GitRepository **clone root** (FR-215; 2026-12-12 r8, inputs §20.9); the models
  and provider-specific Model fields (FR-056); the per-kind defaults (FR-145);
  OIDC settings and the admin group (A-23).
* **FR-142** Values also hold the settings the components need to run (e.g., secret/ESO store
  reference, OTLP endpoint, default AgentTemplate presets, FR-079); keys are
  defined in the design documents.
* **FR-143 Ingress profiles (inputs §7; rewritten 2026-12-12 r9, inputs §21.1).** MVP: a
  **local kind cluster** whose external side is reached through a **Cloudflare tunnel** (the
  former dev profile of inputs §7 is the MVP profile). The external side's public TLS
  certificate is presented by Cloudflare's edge (inputs §21.5). Post-MVP: cloud API gateway
  (AWS API Gateway) → agentgateway on an EC2 instance running kind (post-MVP note, A-34).
  *(Superseded r9: "Dev: Cloudflare tunnel → kind cluster on a home machine. MVP: cloud API
  gateway (AWS API Gateway) → agentgateway on an EC2 instance running kind.")* DNS automation,
  internal DNS and internal-side certificates are platform prerequisites, not console features
  (inputs §21.3–§21.5; `04` §12 ASM-15, ASM-18–ASM-22). The installation strictness setting
  (`dev` / `mvp`, FR-144) is independent of the ingress profile.
* **FR-144** The console validates values on startup and reports misconfiguration by name.
  Withdrawn Helm keys are rejected with a message naming the replacement key; a harness image
  without a digest is an error in the MVP profile and a warning in dev (accepted 2026-12-10 r6,
  A-08; *2026-12-12 r9, inputs §21.1:* "MVP profile" / "dev" here mean the installation setting
  `mvp` / `dev`, not the ingress profile, FR-143). Helm upgrade checks: FR-056, FR-174. The pre-upgrade check is a Helm hook, not the
  console; it reads the console-object ConfigMaps from the cluster (Design default (r7, not a product-owner decision), Q-56).
* **FR-145 Per-kind defaults (inputs §18.6).** The Helm values specify, for each console kind, the
  default permission flags and other per-kind defaults (e.g., the Endpoint flags on create,
  FR-174). The chart ships defaults (FR-011) so installers change only what they care about. The
  configured defaults pre-set the create forms (UI-3) and decide which kinds are admin-only
  (FR-012).

### 4.14 Observability

* **FR-150 (inputs §8).** The console, the Inbound Auth Proxy, Runtime Agents and agentgateway
  emit correlated telemetry: logs → Loki, metrics → Thanos (Prometheus remote write), traces →
  Tempo. Dev uses a single OpenTelemetry Collector.
* **FR-151** W3C trace context is propagated from the Inbound Auth Proxy through agentgateway, the
  Runtime Agent and the egress gateway to external systems, so the telemetry is correlated.
* **FR-152** Withdrawn (2026-12-11 r7: not requested — prescribed log field set).
* **FR-153** Withdrawn (2026-12-11 r7: not requested — prescribed metric set).
* **FR-154** Withdrawn (2026-12-11 r7: not requested — telemetry deep links, A-26).
* **FR-155** Telemetry MUST NOT contain secret values. (Content-logging rules withdrawn
  2026-12-11 r7: not requested, A-26.)

### 4.15 Audit

* **FR-160 (inputs §3, §6).** Changes are attributable through GitOps commit history, which
  records the acting user's IdP subject (FR-004, FR-131). There is no separate audit log
  (A-29 rejected r7).
* **FR-161** Withdrawn (2026-12-11 r7: not requested — audit entry format, A-29).
* **FR-162** Withdrawn (2026-12-11 r7: not requested — audit log stream, A-29).

### 4.16 Endpoint (inbound)

An Endpoint is a first-class console kind for **inbound** calls; Connection is outbound only
(FR-105). Each request path selects exactly one Endpoint and one Runtime Agent; there is no
fan-out (inputs §14.1, §15.1–§15.3, §18.3–§18.9).

* **FR-170 Fields.** name; description; **type** (`open` | `webhook` | `bearer-token`, FR-172);
  **credential** (FR-048; required for `webhook` and `bearer-token`, absent for `open`, FR-173);
  flags **`internal`** and **`external`** (FR-174); for `webhook`, an optional URL of the
  configuration page on the external system (inputs §5; accepted 2026-12-10 r6, A-11); permission
  flags (FR-011, FR-145). *Revised 2026-12-12 r8 (inputs §20.4):* the external-system
  configuration URL is an `https://` URL; any other scheme is rejected; the form shows it with a
  fixed `https://` label (UI-50).
* **FR-171 Name.** Endpoint names follow FR-030. The name is one path segment of the Endpoint URL.
  Names that collide with paths reserved by the Inbound Auth Proxy — `healthz`, `livez`,
  `readyz`, `metrics` — are rejected (accepted 2026-12-10 r6, A-11).
* **FR-172 Types and authentication (inputs §14.1, §15.2).** The Inbound Auth Proxy authenticates
  each call according to the Endpoint type:
  * `open` — no authentication; serves **async**, **sync** and **sync-streaming** calls;
  * `webhook` — HMAC signature of the request body computed with the shared secret held in the
    Endpoint's credential, per **Standard Webhooks** v1.0.0 (inputs §19.6 Q-50): headers
    `webhook-id`, `webhook-timestamp` and `webhook-signature`; HMAC-SHA256 over
    `<webhook-id>.<webhook-timestamp>.<body>`, keyed with the base64-decoded part of the shared
    secret after `whsec_`; signature `v1,<base64>`, several signatures separated by spaces, the
    call is authenticated if one matches; shared secret `whsec_` + base64 of 24–64 random bytes.
    The timestamp-tolerance check and the `webhook-id` deduplication of that spec are not adopted
    (A-21, A-40). **GitHub format (inputs §19.7 Q-58):** alternatively, header
    `X-Hub-Signature-256: sha256=<hex>` where `<hex>` is the lowercase hex HMAC-SHA256 of the raw
    body keyed with the shared secret exactly as stored (the whole string, `whsec_` prefix
    included). The call is authenticated if it carries a valid signature in **either** format,
    both verified with the Endpoint's one credential, with constant-time comparison; there is no
    per-Endpoint format setting (designer's choice, r7). *Added 2026-12-16 (bead adc-eye.1,
    `docs/owner-review/2026-12-14-orch/adc-eye.1.md` item 8; recorded here by the release 0.2
    check, adc-eye.5.2):* a third accepted format, **Bitbucket Cloud**: header
    `X-Hub-Signature: sha256=<hex>`, the same HMAC as GitHub's format (a `sha1=` value is
    ignored); built for the pull-request filter of FR-244 but not tested against a live
    Bitbucket endpoint. Serves **async** calls only and is input-only (FR-180);
  * `bearer-token` — `Authorization: Bearer <token>` compared with the token held in the
    Endpoint's credential; serves **async**, **sync** and **sync-streaming** calls.
  All three types identify callers at the same level — per Endpoint (FR-192). (Replay window,
  failure rate limits and comparison details are withdrawn 2026-12-11 r7: not requested, A-21.)
* **FR-173 One credential per Endpoint (inputs §14.1; revised 2026-12-11 r7, inputs §19.6
  Q-54).** For the MVP an Endpoint refers to exactly one credential (or none for `open`). A Worker
  that must accept several bearer tokens or several webhook shared secrets subscribes to one
  Endpoint per token/secret. (Rejecting an Endpoint whose credential another Endpoint uses:
  Withdrawn (2026-12-11 r7: misreading of inputs §14.1, Q-54).) Post-MVP note: a full n:n
  Endpoint↔credential mapping is planned.
* **FR-174 internal / external flags (inputs §14.1).** Both set, or either one set, are normal.
  **Neither set disables the Endpoint without deleting it** (subscriptions and credential are
  kept; UC-20; accepted 2026-12-10 r6, A-07). A disabled Endpoint accepts no calls: `404` at the
  Inbound Auth Proxy, identical to an unknown Endpoint (FR-179); the console shows it as disabled
  (UI-21; accepted 2026-12-10 r6, A-11). Default on create: `internal` set, `external`
  unset (accepted 2026-12-10 r6, A-11; configurable as a per-kind default, FR-145). A side's flag
  checkbox is greyed out when that side's base URL is not configured in the Helm values; a Helm
  upgrade fails if it would remove a base URL used by any Endpoint, and the failure message names
  the Endpoints blocking the upgrade (inputs §19.6 Q-51).
* **FR-175 Endpoint URL (inputs §14.1, §15.1, §15.3).** The URL of a Runtime Agent through an
  Endpoint is `<base-url>/<endpoint-name>/<runtime-agent-id>`, with the Runtime Agent id
  `<worker-name>-<model-name>` (FR-071), where `<base-url>` is the internal or external base URL
  from the Helm values (FR-141), for each side enabled on the Endpoint. Example: base
  `https://api.example.com`, Endpoint `github`, Worker `review`, Model `alpha` →
  `https://api.example.com/github/review-alpha`. `<base-url>/<endpoint-name>` alone is **not** an
  agent address. All A2A 1.0 methods, including `GetTask`, are sent to the bare Endpoint URL
  (accepted 2026-12-10 r6, A-01). Because the URL is built from names, renaming the Endpoint, the
  Worker or the Model changes it and the old URL answers `404` (FR-036). The console displays these URLs on the Worker and on the
  Endpoint (UC-18, UI-17, UI-22).
* **FR-176 Ingress and DNS (inputs §14.1; accepted 2026-12-10 r6, A-12, A-13).** From each
  Endpoint's flags the console (via the Runtime Adapter) configures one **ingress route per
  (Endpoint, enabled side)**, using the ingress and DNS configuration in the Helm values. DNS
  records are **per side hostname**: the side's record exists while at least one route exists on
  that side; without DNS configuration for a side the console reports DNS as not managed. Internal
  side: an internal Gateway with DNS when the platform has one, otherwise the internal base URL
  points directly at the proxy Service. Mechanics: `04`, `06`.
* **FR-177 Worker subscriptions (inputs §14.1, §13.5).** A Worker subscribes to **0..n**
  Endpoints. Removing a subscription is governed by that subscription's adminRelate (FR-017;
  rewritten 2026-12-12 r8, inputs §20.1); adding an Endpoint requires the Endpoint's adminConnect
  to be unset for users (FR-015, FR-019).
* **FR-178 Single-target routing (inputs §15.1).** Each call is delivered to exactly the one
  Runtime Agent named in its path. A Worker must subscribe to an Endpoint for its Runtime Agents to
  be callable through it; otherwise `404` (FR-179).
* **FR-179 Rejections (inputs §13.10, §15.1, §17, §18.3).** Checks run in this order (accepted
  2026-12-10 r6, A-10): **Inbound Auth Proxy** — (1) unknown or disabled Endpoint, or Endpoint not
  enabled on the side → `404`; (2) Withdrawn (2026-12-11 r7: Endpoint payload limits removed,
  inputs §19.6); (3) failed authentication → `401`; (4) unknown Runtime Agent or Worker not
  subscribed → `404`, identical to (1) so subscriptions are not disclosed; then **agentgateway** —
  (5) a non-`POST` request on a `webhook` Endpoint → `405` (accepted 2026-12-10 r6, A-03). Which
  other `4xx` is returned under which conditions is owned by the design (`04`; inputs §19.6
  Q-55). (`400 modeNotAllowedForEndpointType`: Withdrawn (2026-12-11 r7: no case remains after
  A-41, Q-55).)
* **FR-180 Response semantics (inputs §15.2, §18.4).** The caller receives the response of the
  one addressed Runtime Agent: **async** → the A2A Task; **sync** → the complete answer in one
  response; **sync-streaming** → the answer streamed incrementally (FR-186).
  * On `open` and `bearer-token` Endpoints, async results are retrieved with `GetTask` on the same
    bare Endpoint URL with the same credentials (accepted 2026-12-10 r6, A-01). Whether kagent
    honours `returnImmediately` is unknown — spike required (see 09 group B). *(2026-12-12 G1 consistency,
    SP-32: it does.)*
  * **`webhook` Endpoints are input-only** (inputs §18.4). agentgateway encapsulates the body as
    the message body of a new async A2A message in which the correct fields are set — also when
    the body is itself an A2A message (accepted 2026-12-11 r7, A-41) — and answers `202
    Accepted`. Whether kagent returns the task immediately is unknown — spike required (see 09
    group B). *(2026-12-12 G1 consistency, SP-32, SP-35: it does — `202` with the task id after the
    runtime's accept; `09` A-51, A-52, A-53 accepted 2026-12-14, inputs §26.4.)* There is no dedupe (A-40;
    *`09` Q-60 accepted 2026-12-14, inputs §26.4: a fresh `uuid()` `messageId`, no redelivery dedupe*). No result retrieval is offered through a `webhook`
    Endpoint. Responses a Worker sends by its own logic are out of scope.
* **FR-181 Reload.** The Inbound Auth Proxy reloads its Endpoint configuration (Endpoints, types,
  flags, subscriptions, Runtime Agent ids, credential values) when it changes, without restart. A
  new configuration is applied after a bounded wait for referenced Secrets; an Endpoint whose
  Secret is still missing answers `503` while all others use the new configuration (accepted
  2026-12-10 r6, A-06).
* **FR-182 No console-side inbound handling.** The console UI/API does not receive, verify,
  route or dispatch calls to Endpoints; it only configures Endpoints and subscriptions and
  displays the resulting URLs.
* **FR-183 Deletion (revised 2026-12-12 r8, inputs §20.3).** Deleting an Endpoint does not delete
  its credential (accepted 2026-12-10 r6, A-11). An Endpoint to which a Worker subscribes, or
  which references a console Credential, has a relationship and cannot be deleted until it is
  removed (FR-037, inputs §19.6 Q-46, §20.3); an Endpoint whose credential is a Kubernetes
  Secret name + key holds no relationship for it.
* **FR-184 Endpoint contains its credential.** Changing the Endpoint's credential reference is
  governed by the Endpoint's adminEdit and the adminRelate of its credential relationship
  (rewritten 2026-12-12 r8, inputs §20.1; FR-193); referencing a Credential requires the
  Credential's adminConnect to be unset for users (FR-015).
* **FR-185 Inbound Auth Proxy (inputs §14.4).** Built by this project for the MVP as a separate
  deployable, configured from console objects and secret/ESO. After the MVP it is replaced by
  plugging into another API gateway; the Endpoint object model MUST NOT depend on proxy-specific
  concepts (NFR-010). (Post-MVP note: AWS API Gateway behaviour for sync / streaming calls, A-34;
  *extended 2026-12-12 r9, inputs §21.1:* the whole AWS API Gateway profile is post-MVP, FR-143.)
* **FR-186 Invocation modes per Endpoint type (inputs §15.2, §17).** `open` and `bearer-token`
  Endpoints serve **async**, **sync** and **sync-streaming** calls; `webhook` Endpoints serve
  **async** calls only. The caller chooses the mode per request through the A2A 1.0 request form:
  `SendMessage` with `configuration.returnImmediately: true` → async; `SendMessage` → sync;
  `SendStreamingMessage` → sync-streaming. On a `webhook` Endpoint every `POST` body is
  encapsulated as an async call (FR-180), so no request is rejected for its mode (`400
  modeNotAllowedForEndpointType`: Withdrawn (2026-12-11 r7: inputs §19.6 Q-55)). The console
  shows the modes each Endpoint serves (UI-17, UI-21, UI-22).
* **FR-187 Path remainder and query string (inputs §15.3, §18.3).** The Inbound Auth Proxy uses
  only `<endpoint-name>/<runtime-agent-id>` for authentication and passes **every path segment
  after the Runtime Agent id** and the **full query string verbatim to agentgateway**. agentgateway
  does **not** pass them to kagent. The MVP defines no remainders or query strings, but the proxy
  MUST support passing them.
* **FR-188 Inbound proxies per side (inputs §18.3).** The Helm values can configure **two**
  Inbound Auth Proxies, one for the **internal** and one for the **external** side. The MVP
  deploys **one** proxy serving both sides.
* **FR-189 A2A 1.0 only (inputs §18.9).** All agent calls through Endpoints use A2A **1.0** as
  served by the runtime: JSON-RPC `POST` to the bare Endpoint URL with header `A2A-Version: 1.0`.
  Documents and UI text use only A2A 1.0 names. (Agent-card statements withdrawn 2026-12-11 r7:
  not requested, A-39.)
* **FR-190** Withdrawn (2026-12-11 r7: all Endpoint payload limits removed, inputs §19.6).
* **FR-191 Header stripping (accepted 2026-12-10 r6, A-05; 2026-12-11 r7, A-46).** On every
  Endpoint type the Inbound Auth Proxy removes `Authorization`, the webhook signature header
  (`webhook-signature` and `X-Hub-Signature-256`, FR-172),
  `Cookie` and client-supplied identity headers (every header the proxy itself sets for identity,
  plus `X-User-Id` and `X-Forwarded-User`) before forwarding.
* **FR-192 Caller identity per Endpoint (inputs §18.5; accepted 2026-12-10 r6, A-04).** The proxy
  forwards one identity per Endpoint (`endpoint:<endpoint-name>`). All callers of one Endpoint
  share it — and with it runtime tasks and sessions; callers that must be distinguished use
  separate Endpoints.
* **FR-226 Webhook preamble (new 2026-12-12 r8, inputs §20.18; field accepted 2026-12-10 r6,
  A-11).** A `webhook` Endpoint has an optional **preamble**: text placed before the webhook
  payload in the message the agent receives (FR-180). The Endpoint form shows this description as
  the field's helper text (UI-21).
* **FR-244 Pull-request path filter (new 2026-12-16, bead adc-eye.1, owner request; provisional
  decisions in `docs/owner-review/2026-12-14-orch/adc-eye.1.md`, the proxy's file lookup confirmed
  in inputs §34 item 6; recorded here by the release 0.2 check, adc-eye.5.2).** Each
  GitRepository on a Worker may carry a **filter to** path (`filterTo` on the Worker's
  `gitRepositoryRefs[]` entry: `/`-separated segments, no empty, `.` or `..` segment, at most 1024
  characters; part of the relation, so the entry's Admin relate locks it). When any of a Worker's
  GitRepositories has one, the Worker's `webhook` Endpoints start it only for a newly opened pull
  request (GitHub `pull_request` `opened`, Bitbucket Cloud `pullrequest:created`) of one of the
  Worker's GitRepositories that changes a file at or below that repository's path (none = any
  file). The Inbound Auth Proxy decides after verifying the signature, listing the changed files
  from the provider API with the GitRepository's credential (API derived from the git remote:
  `api.github.com`, GitHub Enterprise `https://<host>/api/v3`, `api.bitbucket.org`). Any other
  delivery is answered `202 {"forwarded":false,"reason":…}` without a run; a failed lookup is
  `502` (`filterLookup`), never fail-open. `open` and `bearer-token` Endpoints are never filtered.
  GitHub is tested live; Bitbucket Cloud is not tested against a live endpoint; Bitbucket Data
  Center is not supported. See `06` §6.5, `08` AC-ENDPOINT-38.

---

## 5. Permission matrix

Legend: **Y** allowed, **N** denied, **—** not applicable. "user (flag unset)" / "user (flag
set)" refer to the governing flag on the relevant resource. Where two resources are involved,
FR-019 applies. Read access for all kinds is unconditional. For **create**, the flag is the
**configured kind default** adminEdit (FR-011, FR-012, FR-145); "(default set)" and "(default
unset)" name the chart's shipped defaults.

| Kind | Action | Governing flag | admin | user (flag unset) | user (flag set) |
|---|---|---|---|---|---|
| Worker | create | configured kind default adminEdit (default unset) | Y | Y | N |
| Worker | read | — | Y | Y | Y |
| Worker | update | adminEdit | Y | Y | N |
| Worker | delete | adminEdit | Y | Y | N |
| Worker | delete with adminRelate set | Withdrawn (2026-12-12 r8: inputs §20.3 — FR-021 withdrawn; any object with a relationship cannot be deleted by anyone, note 6) | — | — | — |
| Worker | connect (attach Worker elsewhere) | No effect (2026-12-15, inputs §27 item 7: nothing attaches a Worker; the stored adminConnect is kept but not shown in the UI) | — | — | — |
| Worker | relate-edit (change or remove one Prompt chain entry, incl. inline text, or one Model, Connection, GitRepository or Endpoint reference) | adminRelate on that relationship (rewritten 2026-12-12 r8, inputs §20.1; FR-017, FR-018) | Y | Y | N |
| Worker | reorder the Prompt chain, locked entries included (FR-195) | adminEdit on the Worker (inputs §20.17) | Y | Y | N |
| Worker | invoke Runtime Agent | Withdrawn (2026-12-10: the console does not invoke agents) | — | — | — |
| Worker | view Endpoint URLs | — | Y | Y | Y |
| Worker | set harness override | Withdrawn (2026-12-10 r2: no harness override) | — | — | — |
| Worker | subscribe to an Endpoint | adminConnect on the Endpoint (FR-177; rewritten 2026-12-12 r8, inputs §20.1, §20.2) | Y | Y | N |
| Worker | unsubscribe from an Endpoint | adminRelate on that subscription (rewritten 2026-12-12 r8, inputs §20.1) | Y | Y | N |
| Worker | change flags | — | Y | N | N |
| Prompt | create | configured kind default adminEdit (default unset) | Y | Y | N |
| Prompt | read | — | Y | Y | Y |
| Prompt | update | adminEdit | Y | Y | N |
| Prompt | delete | adminEdit | Y | Y | N |
| Prompt | connect (add to a Worker chain) | adminConnect on the Prompt (+ Worker relate-edit) | Y | Y | N |
| Prompt | relate-edit | — (holds no relationships; no adminRelate, inputs §20.1) | — | — | — |
| Prompt | change flags | — | Y | N | N |
| Model | create | configured kind default adminEdit (default set: admin-only) | Y | Y | N |
| Model | read | — | Y | Y | Y |
| Model | update | adminEdit (default set) | Y | Y | N |
| Model | delete | adminEdit | Y | Y | N |
| Model | connect (attach to a Worker) | adminConnect on the Model (+ Worker relate-edit) | Y | Y | N |
| Model | relate-edit (change or remove its credential reference) | adminRelate on the Model's credential relationship (rewritten 2026-12-12 r8, inputs §20.1; FR-193) | Y | Y | N |
| Model | set, change or remove a Kubernetes Secret reference (`secretRef`) in its credential slot (new 2026-12-16, inputs §33; FR-048) | admin only, whatever the flags (`secretRefAdminOnly`) | Y | N | N |
| Model | change flags | — | Y | N | N |
| Connection | create | configured kind default adminEdit (default set: admin-only) | Y | Y | N |
| Connection | read | — | Y | Y | Y |
| Connection | update (rules) | adminEdit (default set) | Y | Y | N |
| Connection | delete | adminEdit | Y | Y | N |
| Connection | connect (attach to a Worker) | adminConnect on the Connection (+ Worker relate-edit) | Y | Y | N |
| Connection | relate-edit (change or remove an origin's credential or how it is sent, or remove an origin whose credential is locked; origin names, URLs and rules are an update) | adminRelate on that origin's credential relationship (rewritten 2026-12-12 r8, inputs §20.1; FR-193; per origin since 2026-12-16, inputs §31) | Y | Y | N |
| Connection | set, change or remove a Kubernetes Secret reference (`secretRef`) in its credential slot (new 2026-12-16, inputs §33; FR-048) | admin only, whatever the flags (`secretRefAdminOnly`) | Y | N | N |
| Connection | change flags | — | Y | N | N |
| GitRepository | create | configured kind default adminEdit (default set: admin-only) | Y | Y | N |
| GitRepository | read | — | Y | Y | Y |
| GitRepository | update | adminEdit (default set) | Y | Y | N |
| GitRepository | delete | adminEdit | Y | Y | N |
| GitRepository | connect (attach to a Worker) | adminConnect on the GitRepository (+ Worker relate-edit) | Y | Y | N |
| GitRepository | relate-edit (change or remove its credential or scheme fields; the remote URL is an update) | adminRelate on the GitRepository's credential relationship (rewritten 2026-12-12 r8, inputs §20.1; FR-193) | Y | Y | N |
| GitRepository | set, change or remove a Kubernetes Secret reference (`secretRef`) in its credential slot (new 2026-12-16, inputs §33; FR-048) | admin only, whatever the flags (`secretRefAdminOnly`) | Y | N | N |
| GitRepository | change flags | — | Y | N | N |
| Endpoint | create | configured kind default adminEdit (default set: admin-only) | Y | Y | N |
| Endpoint | read (incl. subscribers and URLs) | — | Y | Y | Y |
| Endpoint | update (type, description, external-system URL) | adminEdit (default set) | Y | Y | N |
| Endpoint | enable / disable (set or clear `internal` / `external`) | adminEdit (an update) | Y | Y | N |
| Endpoint | delete | adminEdit | Y | Y | N |
| Endpoint | connect (subscribe a Worker to it) | adminConnect on the Endpoint (+ Worker relate-edit) | Y | Y | N |
| Endpoint | relate-edit (change or remove its credential reference) | adminRelate on the Endpoint's credential relationship (rewritten 2026-12-12 r8, inputs §20.1; FR-193) | Y | Y | N |
| Endpoint | set, change or remove a Kubernetes Secret reference (`secretRef`) in its credential slot (new 2026-12-16, inputs §33; FR-048) | admin only, whatever the flags (`secretRefAdminOnly`) | Y | N | N |
| Endpoint | change flags | — | Y | N | N |
| Credential | create | configured kind default adminEdit (default set: admin-only) | Y | Y | N |
| Credential | read metadata | — | Y | Y | Y |
| Credential | display value | adminEdit (default set) (FR-016) | Y | Y | N |
| Credential | set value | adminEdit | Y | Y | N |
| Credential | delete (deletes its value, FR-045) | adminEdit | Y | Y | N |
| Credential | connect (bind to Model/Connection/GitRepository/Endpoint) | adminConnect on the Credential (+ container relate-edit) | Y | Y | N |
| Credential | relate-edit | — (holds no relationships; no adminRelate, inputs §20.1) | — | — | — |
| Credential | change flags | — | Y | N | N |

Notes:

1. For Model, Connection, GitRepository, Endpoint and Credential, "user (flag unset)" for
   update/delete occurs when an admin has cleared adminEdit on the object or when the object was
   created under a configured kind default with adminEdit unset. "user (flag unset)" for
   **create** occurs only when the installer has configured that kind's default adminEdit as unset
   (FR-012). All kinds follow the same rules.
2. "connect" by a user also requires the containing object to be editable by the user (adminEdit
   unset) (FR-019). *(Rewritten 2026-12-12 r8, inputs §20.1, §20.2:)* there is no object-level
   adminRelate; locked relationships on the containing object do not stop a user adding another.
3. "relate-edit" is governed only by adminRelate on **that relationship**, which the containing
   object holds (FR-017; rewritten 2026-12-12 r8, inputs §20.1), and also requires the containing
   object to be editable. Flags of the contained object never block removing it; its adminConnect
   blocks adding it. On a credential relationship the lock covers only the credential and how it
   is sent (FR-193).
4. Invocation modes are not a permission: whoever can reach an Endpoint URL and passes the
   Endpoint type's authentication may request any mode the type serves (FR-186).
5. A credential given as a Kubernetes Secret name + key (FR-048) is not a console object; no
   adminConnect applies to it. *(Revised 2026-12-16, inputs §33:)* only an admin sets, changes
   or removes it; an unchanged one leaves the object's other fields to its adminEdit and the
   adminRelate of the credential relationship (inputs §20.1). (Superseded: "only the containing
   object's flags and the adminRelate of the credential relationship apply to it".)
6. *New 2026-12-12 r8 (inputs §20.3).* Every "delete" row also requires that the object has no
   relationship in either direction (FR-037); otherwise the delete is rejected for admin and
   user alike with `409 inUse` (FR-200). The Y entries above apply only to an object with no
   relationships.

---

## 6. UI requirements (feature level)

* **UI-1 Navigation.** Sections: Workers, Prompts, Models, Connections, Endpoints,
  GitRepositories, Credentials. Header shows the signed-in identity and role (admin/user).
* **UI-2 Lists.** Each kind has a list with name, description and flags. "New" is shown
  only when the role may create the kind.
* **UI-3 Forms** *(rewritten 2026-12-12 r8, inputs §20.1)*. Every form has, next to the Save
  button, two checkboxes "Admin edit" and "Admin connect". For users they are always greyed out
  but show the current state; for admins they are enabled and pre-set to the configured kind
  defaults on create (FR-145). The "Admin relate" checkbox is shown per relationship (UI-6), not
  next to Save.
  *(Revised 2026-12-15, inputs §27 item 7:)* the Worker form has no "Admin connect" checkbox and
  the Worker list no adminConnect badge (nothing attaches a Worker, so the flag has no effect);
  the stored value is sent back unchanged.
* **UI-4 Read-only rendering.** When the user may not edit a resource, the form is shown read-only
  with an explanation ("Only an admin can edit this resource").
* **UI-5 Pickers.** Pickers for Models, Connections, GitRepositories, Endpoints, Prompts and
  Credentials list all resources; adminConnect items are greyed out and unselectable for users.
  *(Revised 2026-12-15, inputs §27 item 1:)* the Worker's Models, Connections, GitRepositories
  and Endpoints pickers are an "Add <kind>…" drop-down of the objects not yet attached (choosing
  one attaches it) above a list of the attached objects; each row shows the name as a link to
  the object, the description on one line (full text in a tooltip), the relationship's "Admin
  relate" (UI-6) and a trash button to remove it, disabled with the reason when Admin relate
  locks it for a user. No checkbox per existing object.
  Every credential field offers both choices of FR-048: a console Credential, or a Kubernetes
  Secret name + key.
* **UI-6 Protected associations** *(rewritten 2026-12-12 r8, inputs §20.1, §20.17)*. Each
  relationship of FR-017 has its own "Admin relate" checkbox: on each Worker Prompt chain entry and
  each selected Model, Connection, GitRepository and Endpoint, and beside the credential of a
  Model, Connection, GitRepository or Endpoint. Admins can tick or clear it; users see it greyed
  out with the current state. A relationship with Admin relate set shows a lock; for users its
  remove and edit controls are disabled and inline prompt text is read-only (FR-018), while
  unlocked entries and adding new entries stay available. Prompt and Credential forms have no
  "Admin relate" checkbox. Reordering locked chain entries: UI-36; credential lock: UI-37.
* **UI-7 Worker form.** Name field with derived Runtime Agent ids; prompt chain editor (add Prompt
  / add inline text / reorder / remove); Connections picker; GitRepositories picker; Endpoints
  picker (showing each Endpoint's type, served invocation modes and enabled sides; disabled
  Endpoints marked); Models multi-select with derived Runtime Agent ids
  `<worker-name>-<model-name>` and, next to each Model, the informational message of FR-058 (the
  Model's URL and path, and a note that these APIs are permitted for the Worker's agents);
  no harness field or display: every Runtime Agent uses the single platform harness of FR-077,
  which the form does not show and the console API does not report (*revised 2026-12-16, `00`
  §34 item 1, beads adc-dqr.6.1 and adc-dqr.6.2: was "read-only display of the platform
  harness"; E38 and the harness of E2 are withdrawn, FR-077*); a **filter to** path next to each
  GitRepository (FR-244, *new 2026-12-16, adc-eye.1*); Endpoint URLs per Runtime Agent and
  subscribed Endpoint (UI-17). (Invocation-mode selector withdrawn r4; live preview and presets
  panel withdrawn 2026-12-11 r7: not requested, A-16.) The four reference pickers follow UI-5
  (revised 2026-12-15, inputs §27 item 1).
* **UI-8 Warnings.** Saving a Worker without Models shows the warning in UC-8. (Other proposed
  warnings withdrawn 2026-12-11 r7: not requested.)
* **UI-9** Withdrawn (2026-12-11 r7: A-28).
* **UI-10** Withdrawn (2026-12-10: no invocation / chat panel).
* **UI-11** Withdrawn (2026-12-11 r7: not requested — telemetry links, A-26).
* **UI-12 Credentials (inputs §19.2).** The value field is a text field with a **Generate** button
  (FR-043; runs in the browser only). Users permitted to set the value can display it at any time (FR-016); for others it is
  masked. Credentials are created only from the Credentials section (FR-047).
  *(New 2026-12-15, inputs §27 items 5, 6:)* a **Copy** push button next to Display copies the
  stored value without showing it ("Copied" feedback; same permission rule as Display). Generate
  asks "Replace the current value with a generated one?" first when the field holds a typed value
  or the Credential already has a stored value; cancel changes nothing.
* **UI-13** Withdrawn (2026-12-10 r2: no Connector catalog).
* **UI-14 Denials.** API `403` responses are shown as human-readable messages naming the flag and
  resource; a save that fails on a merge conflict shows the conflict detected, the commit of the
  change and the commit it attempted to merge into (FR-034).
* **UI-15 Delete confirmations (revised 2026-12-12 r8, inputs §20.3).** Delete asks for
  confirmation; for a Credential the dialog says that its value is deleted (FR-045). Deleting
  removes only the object itself: nothing else is removed with it (FR-037). (r7 text,
  superseded: "list what will be removed (e.g., a Worker's Runtime Agents and Endpoint
  subscriptions …)"; deleting an object with relationships: UI-40.) A deletable Worker has no
  Runtime Agents (UC-13); what happens to a removed Runtime Agent's conversations is said where
  its Model is removed (UI-40, 09 A-66).
* **UI-16** Withdrawn (2026-12-11 r7: not requested — accessibility targets).
* **UI-17 Endpoint URLs.** The Worker page lists, per Runtime Agent and subscribed Endpoint, the
  Endpoint URL `<base-url>/<endpoint-name>/<runtime-agent-id>` for each enabled side (FR-175),
  with copy buttons, Endpoint type and the invocation modes the Endpoint type serves
  (FR-186; `webhook`: input only, async). No URLs when the Worker has no Models or no enabled
  subscribed Endpoint.
* **UI-18 GitRepository form and reminder (rewritten 2026-12-12 r8, inputs §20.6–§20.12).** Name
  (FR-216); one remote URL field (FR-213); optional credential (FR-048) with a scheme selector —
  Bearer, Basic (shows a Username field), Custom header (shows header name and format) — and the
  provider hint of FR-217 next to the selector, with no per-host auto-fill. No origins, rules,
  methods or clone-directory fields (FR-214, FR-215). The form shows a reminder to configure
  branch protection rules in the repository and/or scope the token, since the token's scopes
  decide whether the agent can push (FR-113). *(Superseded text: "The GitRepository form shows a
  reminder …" only.)*
* **UI-19 Model form (revised 2026-12-11 r7, inputs §19.3 A-30, §19.4).** Provider selector
  (Anthropic, Bedrock, OpenAI; *revised 2026-12-12 r9, inputs §21.7, §21.8:* the MVP offers
  Anthropic only, Bedrock and OpenAI are post-MVP); model selector listing the Helm-defined models for that provider;
  API endpoint (required; `https://` only, URL field per UI-50 — *revised 2026-12-12 r8, inputs
  §20.4*); credential (required; FR-048); the provider-specific fields defined in
  the Helm values for the provider (FR-056), e.g. OpenAI `reasoningEffort`; for a Bedrock Model
  the Bedrock fields (inputs §19.6 Q-52) — both post-MVP (inputs §21.7, §21.8). Empty fields are
  not stored. A field without a chart
  default starts blank — Anthropic `maxTokens` has none (*revised 2026-12-12 r8, inputs §20.19*).
  Changing the provider in a way that would erase entered values asks for confirmation
  (FR-057; post-MVP, inputs §21.7, §21.8).
* **UI-20** Withdrawn (2026-12-11 r7: not requested — overwrite guard, A-36).
* **UI-21 Endpoint form.** Name; type selector (`open` / `webhook` / `bearer-token`) that shows the
  invocation modes the type serves (FR-186) and shows the credential field (FR-048) only for
  `webhook` and `bearer-token`; checkboxes `Internal` and `External` (pre-set from the configured
  Endpoint defaults, FR-145; greyed out when that side's base URL is not configured, FR-174), with
  a "Disabled" indicator when neither is set; for `webhook`, the
  optional external-system configuration URL (`https://` only, URL field per UI-50 — *revised
  2026-12-12 r8, inputs §20.4*) and the optional preamble with the helper text "Text placed before
  the webhook payload in the message the agent receives." (FR-226; *revised 2026-12-12 r8, inputs
  §20.18*); warning for `open` + `External` (accepted
  2026-12-10 r6, A-11). These two checkboxes are visually separate from the permission checkboxes.
  *(New 2026-12-15, inputs §27 item 3:)* when the credential is a console Credential whose value
  the user may display (UI-12, FR-016), a copy-to-clipboard button right of the credential's
  "Admin relate" fetches the value on click and copies it without showing it ("Copied"
  feedback); not shown otherwise, nor for a Kubernetes Secret reference.
  *(Revised 2026-12-15, inputs §27 item 4:)* that control is a normal push button labelled
  **Copy**, styled like the other secondary buttons.
* **UI-22 Endpoint detail.** Shows type, served invocation modes (FR-186), enabled sides, the
  subscribing Workers and, per subscribed Runtime Agent,
  its Endpoint URL(s) with copy buttons.
* **UI-36 Locked prompt chain entries can be reordered (new 2026-12-12 r8, inputs §20.17).** In
  the Worker prompt chain editor, the move up / move down controls stay enabled for users on
  entries with Admin relate set, so locked entries move with the others (FR-195).
* **UI-37 Credential lock scope in forms (new 2026-12-12 r8, inputs §20.1).** When a Model's,
  Connection's, GitRepository's or Endpoint's credential relationship has Admin relate set, the
  form shows the lock on the credential block only: for users the credential picker and the
  how-it-is-sent fields (Connection: where it goes, name, format; GitRepository: scheme,
  username, header name, format) are read-only, while the remote URL, origins and rules, base URL
  and other fields follow the object's adminEdit (FR-193). *(Changed 2026-12-16, inputs §31:)* on
  a Connection the lock is per origin card: it covers that origin's credential block only; a
  user cannot remove an origin while its credential is locked (DM-INV-12), and the origin's name,
  URL and rules stay editable.
* **UI-40 Delete blocked by relationships (new 2026-12-12 r8, inputs §20.3).** On an object's
  page, when the object holds or is held by any relationship (FR-037), the Delete button is
  disabled (for admin and user alike) with the tooltip "Remove this object's relationships
  before deleting it.", and the page says it cannot be deleted while it has relationships,
  listing the objects it holds and the objects that use it, by kind and name, and asking to
  remove them first. If a delete is nevertheless refused with `409 inUse` (FR-200, e.g. a
  relationship added elsewhere since the page loaded), the error box lists "It holds:" (the
  `contains` list) and "It is used by:" (the `referrers` list). Where the user may not delete
  the object at all (adminEdit, FR-014), Delete is not shown (UI-4). *(2026-12-14, inputs §26.3
  item 2; 09 A-66 answered:)* on a Worker, the text says that removing a Model removes its
  Runtime Agent and that the Runtime Agent's existing conversations are left to the runtime: the
  console deletes none, and running tasks finish.
* **UI-43 Connection form (new 2026-12-12 r8, inputs §20.5).** Name; a list of origins, each with
  an origin name and an origin URL (HTTPS only, FR-205), and its own list of rules. A rule is a
  path prefix plus method checkboxes; there is no rule-name field, no match-type choice and no
  per-rule credential, and the rule id is never shown (FR-206). An origin with no rules shows that
  every method on every path is allowed; once it has a rule, the form says only matching requests
  pass (FR-092). *(Changed 2026-12-16, inputs §31; was "One credential section for the whole
  Connection, stating that it is sent on every request to every origin":)* each origin card has
  its own optional credential section ("Inject a credential": the credential slot, where it goes,
  name, format and, for admins, Admin relate; FR-048, FR-094), stating that it is sent only on
  requests to that origin.
  *(New 2026-12-15, inputs §27 item 2:)* helper text by the Description field says that the
  text goes into the agent's system prompt with the Connection (base URLs, allowed calls) when a
  session starts, should say how to use the API (endpoints, headers, paging), may span several
  lines and must not contain credentials.
* **UI-50 URL fields (new 2026-12-12 r8, inputs §20.4).** Every field that takes a URL — Connection
  origin URLs (UI-43), the GitRepository remote URL, the Model API endpoint (UI-19, FR-050) and
  the Endpoint external-system configuration URL (UI-21, FR-170) — shows a fixed, non-editable
  `https://` label in front of the input, and the input takes only the rest of the URL. A
  leading `https://` typed or pasted into the input is dropped. The value saved is `https://`
  followed by the input; an empty input means no value. No other scheme can be entered. (Which
  URLs the API accepts is stated with each field: FR-050, FR-170 and the Connection and
  GitRepository requirements.)
* **UI-51 DNS-label fields (new 2026-12-12 r8, inputs §20.13).** Fields whose value must be a DNS
  label (lowercase letters, digits, `-`) — every object name (FR-030, FR-171) and Connection
  origin names — show that rule next to the field, have auto-capitalisation and autocorrect turned
  off, convert uppercase letters to lowercase as they are typed and drop every other character
  (also when pasted). Server-side validation (FR-030) is unchanged.
* **UI-52 Disabled checkboxes (new 2026-12-12 r8, inputs §20.14).** A disabled checkbox shows its
  label text greyed out as well as the box — e.g. the permission checkboxes for users (UI-3), the
  per-relationship "Admin relate" checkboxes for users (UI-6) and an Endpoint side whose base URL
  is not configured (UI-21).
* **UI-53 Required fields (new 2026-12-12 r8, inputs §20.15).** The label of every required field
  is marked `*`, and every form that has a required field shows the note "* required".
* **UI-54 Dark mode (new 2026-12-12 r8, inputs §20.20).** A "Dark mode" switch is shown at the top
  of every console screen, including console screens shown before sign-in. The choice is
  remembered per browser (not per user, not stored by the console server); until the user has
  chosen, the mode follows the system preference (the browser's colour-scheme setting).
* **UI-55 Act as user toggle (new 2026-12-15, inputs §28; FR-241).** For an admin only, the
  header shows an "Act as user" switch next to the role badge. While it is on, the UI sends
  `X-ADC-Act-As: user` on every API call, the badge reads "user (acting)", and every screen
  re-reads its data so that greyed-out states and read-only forms are a user's. The choice is
  remembered per browser. A user never sees the switch.

* **UI-56 Worker sessions (new 2026-12-15, inputs §29; FR-242, FR-243).** The Worker page has a
  "Sessions" button that opens a popup listing the Worker's sessions (newest first: started, last
  activity, Runtime Agent/Model, Endpoint), with loading, empty and error states. Selecting a
  session shows its read-only transcript: user and agent messages as chat bubbles with
  timestamps, markdown rendered safely (no raw HTML), tool calls and results collapsible; and a
  "Download JSONL" button that saves the full session as `<worker>-<session-id>.jsonl`. For a
  user who may not edit the Worker the rows are not selectable and there is no Download, with
  the reason shown.

---

## 7. Non-functional requirements

### 7.1 Security

* **NFR-001** Secret values are never written to git, logs, traces, metrics, error messages or
  browser storage. They exist only in secret/ESO and in memory of components that need them.
* **NFR-002** Secret values are never shown to a person not permitted to see them (FR-016);
  server-side enforcement.
* **NFR-003** Egress is deny-by-default and least-privilege: only the origins of attached
  Connections, optionally narrowed by path-prefix/method rules, at most one credential per
  origin, credentials injected outside the Runtime Agent; HTTPS only. *(Revised 2026-12-12 r8,
  inputs §20.4, §20.5: "per-path credentials" withdrawn.)* *(Changed 2026-12-16, inputs §31:
  "one credential per Connection" became "at most one credential per origin".)*
* **NFR-004** All console endpoints, and all Endpoint URLs served by the Inbound Auth Proxy, are
  served over TLS via the configured ingress.
* **NFR-005** Withdrawn (2026-12-11 r7: not requested — constant-time detail, rate limits, A-21).
* **NFR-006** The console's own credentials (cluster, git, cloud) are supplied via secret/ESO.
* **NFR-007** Withdrawn (2026-12-11 r7: not requested — policy-module test rule).
* **NFR-008** Withdrawn (2026-12-11 r7: auth design outside this effort, inputs §19.1.3).

### 7.2 Runtime neutrality

*(Revised 2026-12-16, `00` §32: kagent is the only runtime. NFR-010 and NFR-011 restated
2026-12-16, `00` §34 item 1: the console hides kagent.)*

* **NFR-010** The console hides kagent (*restated 2026-12-16, `00` §34 item 1*). The console
  object model, API and UI expose only the console's own objects and terms (Worker, Prompt,
  Model, Connection, GitRepository, Endpoint, Credential, Runtime Agent), not kagent objects
  (Agent, Harness, AgentTemplate, ModelConfig, EgressPolicy, ...): what kagent runs as an Agent
  is a **Worker** in the UI. Exception: the console adopts kagent's terms **session** and
  **task**, for which it has no abstractions of its own. The provider-specific Model fields are
  configuration defined in the Helm chart, not console types (FR-056).
* **NFR-011** Code that depends on kagent's exact objects and interfaces is confined to the part
  that reconciles console objects with the underlying runtime objects, the Runtime Adapter
  (`pkg/runtime/kagent`); everything else processes console objects as console objects
  (*revised 2026-12-16, `00` §32, §34 item 1*). Persistence specifics are confined to the
  Storage Backend (FR-137); proxy specifics to the Inbound Auth Proxy, which is replaceable
  (FR-185).
* **NFR-012** Withdrawn (2026-12-16, `00` §32: kagent is the only runtime; no second runtime is
  planned).

### 7.3 Observability

* **NFR-020** Telemetry is present from the first MVP build: logs, metrics and traces are
  collected (FR-150, FR-151).
* **NFR-021** The console exposes health (liveness/readiness) for Kubernetes.

### 7.4 Availability

* **NFR-030** Withdrawn (2026-12-11 r7: not requested — availability target).
* **NFR-031** Console downtime does not stop deployed Runtime Agents; calls to Endpoints do not
  pass through the console.

### 7.5 Performance

* **NFR-040** Withdrawn (2026-12-11 r7: not requested — performance target, A-20).
* **NFR-041** Withdrawn (2026-12-11 r7: not requested — performance target, A-20).
* **NFR-042** Withdrawn (2026-12-11 r7: not requested — performance target, A-20).
* **NFR-043** Withdrawn (2026-12-10: the console does not stream invocations).
* **NFR-044** Withdrawn (2026-12-11 r7: not requested — performance target, A-20).
* **NFR-045** Withdrawn (2026-12-11 r7: not requested — performance target, A-20).

### 7.6 Auditability

* **NFR-050** Every state change is attributable to an IdP subject via git commit messages
  (FR-160). Agent calls are attributed by the Inbound Auth Proxy to the Endpoint through which they
  arrived, in its telemetry (FR-192).
* **NFR-051** Withdrawn (2026-12-11 r7: not requested — audit retention, A-29).

### 7.7 Maintainability

* **NFR-060** Withdrawn (2026-12-10 r2: no Connector catalog or templates).

---

## 8. Object status model — Withdrawn

Withdrawn (2026-12-11 r7: A-28). The console does not monitor ArgoCD sync, the cluster or runtime
status (inputs §19.5).

---

## 9. Traceability to inputs

| Input section | Covered by |
|---|---|
| §1 Product summary | §1, FR-093, NFR-010–012 |
| §2 Terminology | Glossary; §4 |
| §3 Security model | §4.1, §4.2, §5, UI-3–UI-6, UC-11, UC-12, UC-16 (fixed kind-default list superseded by §18.6) |
| §4 Worker configuration | §4.7, UC-7, UC-8 (invocation-mode field withdrawn r4) |
| §5 Inbound webhook | Superseded by §14.1: §4.16, UC-10; config-page URL: FR-170 |
| §6 Storage rule | §4.12, FR-160 |
| §7 Helm | §4.13, UC-1 |
| §8 Observability | §4.14, NFR-020 |
| §9 Connections to create | §4.11 (informational) |
| §10 Models | §4.5, FR-051 |
| §11 Git repositories | §4.10 |
| §12 Not in MVP | §1.4, §1.5 |
| §13.1 Harness | FR-077 |
| §13.2 MCP tools / Skills in default AgentTemplate | §1.4, FR-079 |
| §13.3 Reasoning effort | Superseded by §15.4, §18.1, §19.4: effort is the OpenAI field `reasoningEffort` (FR-050, FR-056); post-MVP with OpenAI (§21.8) |
| §13.4 Agent tools | FR-103 |
| §13.5 Contains relations | FR-017–FR-021, §5, UC-12, UC-13, UC-16, UI-6 |
| §13.6 Console purely for setup | §1.1, §1.4, UC-9 (withdrawn), FR-080–FR-089, FR-182 |
| §13.7 Endpoint URLs | Superseded by §14.1: FR-175, UC-18, UI-17 |
| §13.8 Credentials read/write | UC-2, UC-14, FR-040, FR-046, Q-29 |
| §13.9 Branch rules | UC-5, FR-113, UI-18 |
| §13.10 Webhook 404 vs 401 | UC-10, FR-179 |
| §13.11 Storage | FR-130, FR-137 |
| §14.1 Endpoint | §4.16, FR-015, FR-017, FR-088, FR-105, FR-141, §5, UC-10, UC-18–UC-23, UI-17, UI-21, UI-22 |
| §14.2 No Connector catalog; no per-Worker branches | §1.4, §4.11, FR-110, FR-113 |
| §14.3 GitRepository thin shell | FR-110–FR-113, UC-5 |
| §14.4 Inbound Auth Proxy | §1.2, FR-185 |
| §14.5 Harness (no override) | FR-077 |
| §14.6 Accepted recommendations | FR-018, FR-021, Q-29 (effort values superseded) |
| §14.7 Terminology | Glossary |
| §15.1 No fan-out | FR-175, FR-178, FR-179, UC-10, UC-21–UC-23 |
| §15.2 Invocation modes per Endpoint type | FR-172, FR-180, FR-186, UC-18, UC-19, UC-22, UC-23 |
| §15.3 Runtime Agent id; pass-through | FR-030, FR-071, FR-072, FR-175, FR-187 |
| §15.4 Effort dropdown | Superseded by §18.1 and §19.4 |
| §15.5 Own harness image | FR-077, FR-103 |
| §16.1 Model names free-form | FR-050, FR-051 |
| §16.2 Worker → Models is a list | FR-070, FR-071, UC-7 |
| §16.3 No Worker invocation-mode setting | FR-089 (withdrawn), FR-186 |
| §17 Per-request mode selection | FR-179, FR-186, UC-22, UC-23 |
| §18.1 Effort choices per model in Helm | Superseded by §19.4: FR-056 |
| §18.2 Inference not routed through agentgateway | §1.1, FR-053 |
| §18.3 Inbound path; proxies per side | FR-088, FR-187, FR-188 |
| §18.4 Webhooks input-only, async | FR-180, UC-10 |
| §18.5 Open Endpoints share one identity | FR-192, UC-23 |
| §18.6 Per-kind defaults in Helm | FR-011, FR-012, FR-145 |
| §18.7 No inline Credential creation | FR-047 |
| §18.8 Limits: Prompt 64 KiB, payload 1 MiB | FR-060; payload limit removed by §19.6 (FR-190 withdrawn) |
| §18.9 A2A 1.0 everywhere | FR-189 |
| §18.10 A-01…A-13 accepted | Marked "(accepted 2026-12-10 r6, A-nn)"; A-02 superseded by §19.3 A-40; A-11 per-source rate limit withdrawn by §19.1 |
| §18.11 Glossary definitions only | Glossary |
| §19.1 Scope discipline; no speculative design ahead of spikes; auth outside this effort; Claude = Anthropic, Codex = OpenAI | Conventions; all "Withdrawn (2026-12-11 r7: not requested)" items; "Unknown — spike required" in UC-10, UC-13, UC-14, UC-22, FR-044, FR-053, FR-066, FR-088, FR-106, FR-180; NFR-008; glossary |
| §19.2 Credentials in any object (Credential or Kubernetes Secret name + key); deletion deletes value; display any time; text + Generate | FR-016, FR-043, FR-045, FR-048, UC-2, UC-14, UC-16, UI-5, UI-12, §5 note 5 |
| §19.3 A-15, A-16, A-17, A-18, A-19, A-20, A-21 extras, A-26, A-29 rejected | Withdrawn: UC-14 4a, FR-044 overlap, FR-079 panel, FR-093 rejection, FR-070 / UC-22 3b concurrency, UC-18 1d, NFR-040–NFR-045, FR-172 extras, NFR-005, FR-061, FR-063 separator, FR-064, FR-065, FR-067, FR-152–FR-155 parts, UC-15, UI-11, FR-161, FR-162, NFR-051 |
| §19.3 A-22, A-24, A-25 partial | FR-030, FR-072 (kept); FR-031, FR-032 withdrawn; FR-045, FR-016; FR-015 |
| §19.3 A-23, A-27, A-43, A-46 accepted | FR-001, FR-002, FR-141; FR-063, FR-102, FR-112; FR-135; FR-191 |
| §19.5 A-28 rejected (git-only console, no status) | §1.2, §3 [GitOps], FR-074, FR-135, FR-136; withdrawn: UC-2 4b, UC-14 3a, UC-18 1e, UC-19 5a, FR-075, FR-134, UI-9, §8, Q-16 |
| §19.5 A-31 edit conflicts via git; rest of A-31 accepted except max counts and reveal copy | FR-034, UI-14, FR-040, FR-090, FR-131, FR-136, Q-15 |
| §19.5 Namespaces: runtime namespace in Helm, everything else in one namespace | FR-141, Q-15 |
| §19.3 A-30 Models: credential + API endpoint required; Worker note | FR-050, FR-053, FR-058, UC-3, UC-7, UI-7, UI-19 |
| §19.3 A-32, A-33, A-35, A-37, A-39 removed; A-34 post-MVP note; A-36, A-44 per §19.2 | §1.2 out of scope; FR-185; FR-189; FR-016, FR-043; UI-20 withdrawn |
| §19.3 A-40 no dedupe, no accept timeout; spike | FR-180, UC-10, UC-22 |
| §19.3 A-41 A2A bodies on webhook Endpoints encapsulated | FR-180, FR-186, UC-10 |
| §19.3 A-42 Helm upgrade fails if a used model/option is removed | FR-056 |
| §19.4 Model-specific fields | FR-050, FR-054, FR-056, FR-057, UC-3, UI-19, NFR-010 |
| §19.6 Round-6 items stay; console namespace = Helm release namespace; console cluster access | FR-171, FR-173, FR-181; FR-141; FR-138 |
| §19.6 Q-46 in-use objects not deletable; Q-47 stable identifier, rename | FR-037, FR-183; FR-036, FR-175 |
| §19.6 Q-48 newline; Q-49 most specific rule; Q-50 Standard Webhooks | FR-063; FR-092; FR-172, FR-043, FR-191 |
| §19.6 Q-51 base URL; Q-52 Bedrock fields, required-field defaults; Q-53 common fields | FR-174, FR-056, UC-19, UI-21; FR-056, UI-19, UC-3 |
| §19.6 Q-54 one credential per Endpoint, no uniqueness rule; Q-55 4xx to design | FR-173, UC-19 1c; FR-179, FR-186 |
| §19.6 D-Q-43 Generate client-only; D-Q-48 value Secret + PushSecret in git; payload limits removed | FR-043, UI-12; FR-041, FR-046, UC-2, UC-14; FR-088, FR-179, FR-190, UC-10, UC-22, UC-23 |
| §19.6 pending items, design defaults (r7) | FR-049 (DM-Q-24); FR-040, FR-046 (Q-57); FR-056 (`08` I-38); FR-139, FR-144 (Q-56); FR-034 (D-Q-47) |
| §19.7 Q-58 GitHub signature format on `webhook` Endpoints | FR-172, FR-043, FR-191, UC-10 |
| §20.3, §20.21 No delete while any relationship exists (either direction, any actor); `409 inUse` with `contains` / `referrers` | FR-037, FR-200, FR-021 (withdrawn), FR-076, FR-183, UC-13, UC-16, UI-15, UI-40, §5 note 6, Q-8, Q-28, Q-46 |
| §20.1, §20.2, §20.17, §20.21 Admin relate per relationship (Worker chain entries and refs; credential relationships lock only the credential and how it is sent); Admin connect unchanged; locked chain entries reorderable | FR-010, FR-011, FR-017–FR-020, FR-023, FR-111, FR-177, FR-184, FR-193–FR-195, §5, UC-2, UC-11, UC-12, UC-16, UC-21, UI-3, UI-6, UI-36, UI-37, Q-2 |
| §20.4 HTTPS-only egress (the rule; the URL label is UI-level) | FR-205, FR-090, NFR-003, UC-4 |
| §20.4 Fixed `https://` label on every URL field; Model API endpoint and Endpoint configuration URL `https://` only | UI-50, FR-050, FR-170, UI-19, UI-21 |
| §20.13 DNS-label fields; §20.14 disabled checkbox labels; §20.15 required marks | UI-51, UI-52, UI-53 |
| §20.20 Dark mode switch | UI-54 |
| §20.16 Prompt has no format field; §20.18 Endpoint preamble helper text; §20.19 Anthropic `maxTokens` has no default | FR-060; FR-226, UI-21; FR-056, UI-19 |
| §20.6–§20.12, §20.21 GitRepository: one remote URL, derived GET/POST egress, `.git` optional, clone root + console name, name independent of the remote, push decided by token scopes, credential scheme (Bearer / Basic + username / custom header) with provider hint | FR-110, FR-112, FR-113, FR-213–FR-217, FR-049, UC-5, UI-18, Q-23, Q-59 |
| §20.5, §20.21 Connection origins, optional prefix rules (default allow), hidden rule ids, one credential per Connection (*credential part superseded by §31*) | FR-090, FR-092, FR-094, FR-206, UI-43, UC-4, NFR-003, Q-49, Q-15 |
| §21.1, §21.3–§21.6 MVP on a local kind cluster behind a Cloudflare tunnel; AWS profile post-MVP; external and internal DNS, internal TLS and the dev cluster are platform prerequisites | §1.5, FR-143, FR-185 (A-34 extended) |
| §21.2 ESO is the only interface to the secret provider; PushSecret deletionPolicy Delete; one PushSecret / store entry per Credential | FR-240, FR-045, FR-046, FR-138 |
| §21.7, §21.8 Anthropic only for the MVP; Bedrock and OpenAI (Codex) post-MVP (narrows §19.4 and §19.6 Q-52, not withdrawn) | §1.2, §1.5, FR-050, FR-054, FR-056, FR-057, UC-3, UI-19, Q-33, Q-52 |
| §21.9 AWS SigV4-signed Connections post-MVP (SP-06 deferred) | §1.5, §4.11 |
| §28 Admin "act as user" toggle | FR-241, UI-55 |
| §29 Worker session viewer: list for viewers, transcript and JSONL download for editors | FR-242, FR-243, UI-56 |
| §31 Connection credentials per origin (optional per origin, no Connection-level credential; Admin relate per origin credential; supersedes §20.5 and the Connection line of §20.21) | FR-094, FR-048, UC-4, UI-37, UI-43, NFR-003, §5 (Connection relate-edit), Q-49 |

---

## 10. Assumptions and Open Questions

Status marks: **RESOLVED** (decided by the product owner; round cited), **ACCEPTED** (register
default accepted; round and A-item cited), **WITHDRAWN** (rejected or removed; round cited),
**PENDING** (awaiting product-owner review), **OPEN** (new question; no design proposed, inputs
§19.1). The register in `09-open-questions.md` is the single list of open product-owner questions (group A) and spikes (group B).

| ID | Topic | Status / question |
|---|---|---|
| Q-1 | Names | **RESOLVED r7 (A-22):** duplicate names and duplicate Runtime Agent ids are rejected; `<worker>-<model>` must be a valid Kubernetes name (FR-030, FR-072). Name length limits and immutability **WITHDRAWN r7**. |
| Q-2 | adminRelate details | **RESOLVED 2026-12-10** (inputs §13.5): contains relations; the containing object owns adminRelate (FR-017–FR-020). **Rewritten 2026-12-12 r8** (inputs §20.1, §20.17): adminRelate is a flag on each relationship, not on an object; on a credential relationship it locks only the credential and how it is sent; locked prompt chain entries can be reordered (FR-017–FR-020, FR-193–FR-195). |
| Q-3 | adminConnect generalisation | **RESOLVED r7 (A-25):** adminConnect works the same for every kind; no special rule (FR-015). |
| Q-4 | Invocation rights | **RESOLVED 2026-12-10** (inputs §13.6): the console does not invoke agents. |
| Q-5 | Credential value display | **RESOLVED r7** (inputs §19.2, A-24, A-36): anyone permitted to set the value may display it at any time; no audit-specific handling, time limit or overwrite protection (FR-016). |
| Q-6 | Credential value source | **RESOLVED 2026-12-10** (inputs §13.8): the console reads and writes values (FR-046). Pre-existing entries: Q-57. |
| Q-7 | Console authentication | **ACCEPTED r7 (A-23):** OIDC login; the admin group is set in the Helm values (FR-001, FR-002). |
| Q-8 | Deletion | **RESOLVED r7 (A-24):** deleting a Credential deletes its value (FR-045). Delete blocking (`409`) **WITHDRAWN r7**; objects in use cannot be deleted: Q-46. **Revised r8** (inputs §20.3): an object with any relationship, in either direction, cannot be deleted by anyone; refusal is `409 inUse` (FR-037, FR-200). |
| Q-9 | Prompt chain | **WITHDRAWN r7 (A-26):** nesting rule, separator, rendered cap, distinct-Prompt cap. Prompt size 64 KiB **RESOLVED** (inputs §18.8; FR-060). Separator: newline (Q-48). |
| Q-10 | Invocation mode / concurrency | Mode part **RESOLVED r3/r4** (FR-186). Concurrency part **WITHDRAWN r7 (A-18)**. |
| Q-11 | Webhook routing | **RESOLVED r2** (inputs §14.1): Endpoint URL (FR-175). |
| Q-12 | Webhook verification | **RESOLVED r7 (A-21):** HMAC verification of the body with the shared secret (FR-172); replay window, failure rate limits, comparison detail and duplicate handling **WITHDRAWN r7**. Payload limit 1 MiB **WITHDRAWN r7** (inputs §19.6: all Endpoint payload limits removed). Signature format: Q-50. |
| Q-13 | Credential rotation overlap | **WITHDRAWN r7 (A-15).** |
| Q-14 | Branch rules | **RESOLVED 2026-12-10 / r2** (inputs §13.9, §14.2): reminder only (FR-113). |
| Q-15 | GitOps layout and data-model details | **RESOLVED r7** (inputs §19.5, A-31): repo layout and commit format (`05` §8), Credential types, Prefix/Exact rules and envelope keys **ACCEPTED** (*Exact rules withdrawn 2026-12-12 r8, inputs §20.5: prefix only, FR-092*); namespaces: one runtime namespace set in the Helm values, everything else in one namespace (FR-141); size caps (maximum counts) and the reveal copy **WITHDRAWN r7**; status ConfigMaps **WITHDRAWN r7 (A-28)**. |
| Q-16 | Status vocabulary and concurrent edits | Status vocabulary, `409` on stale version and `Error/SyncTimeout` **WITHDRAWN r7 (A-28)**. Concurrent edits **RESOLVED r7 (A-31)**: git branch-and-merge; a merge conflict fails the edit (FR-034). |
| Q-17 | Invocation history | **RESOLVED 2026-12-10** (inputs §13.6): none. |
| Q-18 | Audit storage | **WITHDRAWN r7 (A-29):** no separate audit log or retention; git history records the actor (FR-160). |
| Q-19 | Models | Naming **RESOLVED r4** (inputs §16.1). Inference **RESOLVED r6/r7** (inputs §18.2; A-30: credential and API endpoint required, Worker note; FR-050, FR-053, FR-058). Effort **superseded r7** (inputs §19.4). |
| Q-20 | NFR targets | **WITHDRAWN r7 (A-20).** |
| Q-21 | Telemetry content & links | **WITHDRAWN r7 (A-26).** |
| Q-22 | Connection details | **RESOLVED r2** (inputs §14.2); informational residue **WITHDRAWN r7 (A-32)**. |
| Q-23 | Generated prompt sections | **ACCEPTED r7 (A-27):** Connection usage section; one clone-instruction form per GitRepository, default branch from `origin/HEAD`, no branch field (FR-102, FR-112). Clone location **RESOLVED 2026-12-12 r8** (inputs §20.9): values-file clone root + console name, no clone-directory field (FR-215). |
| Q-24 | Agent capabilities | **RESOLVED** (inputs §13.4, §15.5): own harness image (FR-103). |
| Q-25 | 404 vs 401 | **RESOLVED 2026-12-10** (inputs §13.10); check order **ACCEPTED r6 (A-10)** (FR-179). |
| Q-26 | Endpoint Credential flags | **WITHDRAWN r6** (inputs §18.7). |
| Q-27 | Overlapping Connections | **WITHDRAWN r7 (A-17).** Rule precedence: most specific wins (Q-49). *(Precedence moot 2026-12-12 r8, inputs §20.5: Q-49.)* |
| Q-28 | Contains-relation details | **RESOLVED r2** (inputs §14.6; FR-021). Delete part **superseded r8** (inputs §20.3): FR-021 withdrawn; no object with a relationship can be deleted (FR-037). |
| Q-29 | ESO mechanics for Credentials | **RESOLVED r2** (inputs §14.6): ExternalSecret for reads, PushSecret for writes; revisit later. |
| Q-30 | Inbound Auth Proxy ownership | **RESOLVED r2** (inputs §14.4; FR-185). Performance residue **WITHDRAWN r7 (A-20)**. |
| Q-31 | Proxy authentication of callers | **RESOLVED r2**: Endpoint types (FR-172). |
| Q-32 | Harness selection | **RESOLVED r2** (FR-077). |
| Q-33 | Reasoning enumeration | **Superseded r7** (inputs §19.4): effort is the OpenAI provider field `reasoningEffort` (FR-050, FR-056). OpenAI is post-MVP (2026-12-12 r9, inputs §21.8). |
| Q-34 | Endpoint addressing | **RESOLVED r3** (inputs §15.1, §15.3; FR-175, FR-178, FR-179). |
| Q-35 | Responses when duplicated | **RESOLVED r3**: nothing is duplicated (FR-180). |
| Q-36 | Endpoint details | **ACCEPTED r6 (A-11, A-12)**: default `internal` only; reserved names; one Credential per Endpoint; disabled → `404`, shown as disabled (`Ready` / `Enabled=False` status withdrawn r7, A-28); warning for `open` + `external`; external-system URL; Credential not deleted with the Endpoint; ingress per (Endpoint, side), DNS per side hostname. **WITHDRAWN r7:** per-source rate limit, name length 63, deletion blocking while subscribed, signature settings. |
| Q-37 | Reasoning enablement path | **Superseded r7** (inputs §19.4): Model fields follow kagent ModelConfig as defined in the Helm chart (FR-056). |
| Q-38 | Harness image layer | **RESOLVED r3**; residual **ACCEPTED r6 (A-08)** (FR-103, FR-144). |
| Q-39 | BusyBox wget methods | **RESOLVED (obsolete) r3.** |
| Q-40 | Worker-level invocation mode | **RESOLVED r4** (inputs §16.3). |
| Q-41 | Per-request mode selection | **RESOLVED r5** (inputs §17; FR-186). Whether kagent honours the request form is unknown — spike required (see 09 group B). *(2026-12-12 G1 consistency, SP-32: it honours all three forms.)* |
| Q-42 | Helm model list changes | **RESOLVED r7 (A-42):** a Helm upgrade fails if it would remove a model / option still used by a Model, or a field with a non-null value in an existing Model (FR-056; "option" includes an allowed value: design default r7). |
| Q-43 | Webhook conversion location | **RESOLVED r6** (inputs §18.3): in agentgateway (FR-088). Whether agentgateway can do it is unknown — spike required (see 09 group B). *(2026-12-12 G1 consistency, SP-35: it can; `09` A-51…A-53 accepted 2026-12-14, inputs §26.4.)* |
| Q-44 | Agent card through Endpoints | **WITHDRAWN r7 (A-39).** |
| Q-45 | Webhook accept timeout and dedupe | **RESOLVED r7 (A-40):** no dedupe, no accept timeout, no fallback design; whether kagent returns immediately is unknown — spike required (see 09 group B). *(2026-12-12 G1 consistency, SP-32: it does; `09` Q-60 accepted 2026-12-14, inputs §26.4: no dedupe by `messageId`.)* |
| Q-46 | Deleting a referenced object (new r7) | **RESOLVED r7** (inputs §19.6): an object in use cannot be deleted (FR-037, FR-183). **Extended r8** (inputs §20.3): also an object that holds a relationship; applies to admins too (FR-037, FR-200, UI-40). |
| Q-47 | Renaming (new r7) | **RESOLVED r7** (inputs §19.6): renaming allowed; stable hidden identifier used by relations; name is an attribute (FR-036). Consequence: Runtime Agent ids and Endpoint URLs change on rename (FR-036, FR-175). |
| Q-48 | Prompt chain separator (new r7) | **RESOLVED r7** (inputs §19.6): a newline after each prompt (FR-063). |
| Q-49 | Egress rule precedence (new r7) | **RESOLVED r7** (inputs §19.6): the most specific matching criteria win (FR-092). *Superseded 2026-12-12 r8 (inputs §20.5):* rules only allow and carry no credential (one credential per Connection; *per origin since 2026-12-16, inputs §31*), so no precedence is needed (FR-092, FR-094). |
| Q-50 | Webhook signature format (new r7) | **RESOLVED r7** (inputs §19.6): Standard Webhooks v1.0.0 symmetric signatures (FR-172); its timestamp-tolerance and dedupe recommendations not adopted (A-21, A-40). |
| Q-51 | Base URL not configured (new r7) | **RESOLVED r7** (inputs §19.6): the side's flag checkbox is greyed out; a Helm upgrade that removes a used base URL fails, naming the blocking objects (FR-174). |
| Q-52 | Model API endpoint and credential per provider (new r7) | **RESOLVED r7** (inputs §19.6): Bedrock fields shown for Bedrock Models; the values file provides defaults for provider-required fields (FR-056). Bedrock authentication and endpoint mapping remain a spike (SP-38, see 09 group B). **Narrowed 2026-12-12 r9** (inputs §21.7, §21.8): Anthropic only for the MVP; Bedrock is post-MVP and SP-38 is deferred, not withdrawn. |
| Q-53 | Common ModelConfig fields (new r7) | **RESOLVED r7** (inputs §19.6): included in the Helm-defined Model fields (FR-056). |
| Q-54 | One Endpoint per secret with Kubernetes Secret references (new r7) | **RESOLVED r7** (inputs §19.6): no such rule; the FR-173 rejection is withdrawn; one credential per Endpoint for the MVP, n:n post-MVP (FR-173). |
| Q-55 | `400` on `webhook` Endpoints after A-41 (new r7) | **RESOLVED r7** (inputs §19.6): `4xx` codes are owned by the design; no `400 modeNotAllowedForEndpointType`; non-`POST` on `webhook` → `405` (FR-179, FR-186). |
| Q-56 | Generated manifests after a Helm values change (new r7, inputs §19.5) | **CLOSED r7 — Design default (r7, not a product-owner decision):** console changes regenerate affected manifests in the same commit; on startup the console regenerates all generated manifests and commits any difference; the pre-upgrade hook reads the console-object ConfigMaps from the cluster (FR-139, FR-144). |
| Q-57 | Pre-existing secret/ESO entries as Credentials (new r7, consistency pass) | **CLOSED r7 — Design default (r7, not a product-owner decision):** a console Credential is always created and owned by the console; attaching a pre-existing entry is withdrawn; externally managed values use a Kubernetes Secret name + key (FR-040, FR-046, FR-048). |
| Q-58 | GitHub as a `webhook` sender (new r7, after inputs §19.6 Q-50) | **RESOLVED r7** (inputs §19.7): `webhook` Endpoints also accept GitHub's `X-Hub-Signature-256` signature, verified with the same credential; a call is authenticated by a valid signature in either format; no per-Endpoint format setting (FR-172, FR-191). |
| Q-59 | Basic header built from a stored token (new 2026-12-12 r8, inputs §20.12) | **RESOLVED 2026-12-12 G1 (SP-39): yes** (`06` §3.5, FR-217). *Was:* **OPEN — unknown — spike required (see 09 group B, SP-39):** can agentgateway build `Authorization: Basic base64(<username>:<token>)` from a stored token and the GitRepository's username, for the Basic scheme (FR-217)? The console computes no encodings (FR-049); no fallback is specified. |
| Q-65 | Egress route without its access policy / missing credential Secret (new 2026-12-12 G1, SP-01, SP-19, SP-39) | **RESOLVED 2026-12-14 (inputs §25, §26.1 item 6; `09` A-54):** nothing is built; the interim egress stays minimal. *Was:* ~~a missing access policy leaves the route open~~ (moot 2026-12-14, A6: no access policies); a missing credential Secret sends an empty credential. Options and facts in `09` A-54 (FR-106, FR-094). |
| Q-66 | Egress outside the egress gateway (new 2026-12-12 G1, SP-03, SP-27) | **ACCEPTED 2026-12-14 for the MVP (inputs §26.1 item 2; `09` A-55):** no mitigation is built; `04` states the accepted risk. *Was open:* Model origin usable by tool code with the injected key, `api.anthropic.com` always reachable, template MCP origins open to any agent code (FR-053, FR-091). |
| Q-67 | `in: query` credential injection (new 2026-12-12 G1, SP-19) | **RESOLVED 2026-12-14 (inputs §25.4, §26.2 item 3; `09` A-56): offered**, only with `{{value}}`; the re-encoded client query and the value in traces are documented limitations (FR-090). |
| Q-68 | git / S3 skill sources in the default template (new 2026-12-12 G1, SP-27) | **RESOLVED 2026-12-14 (inputs §26.3 item 4; `09` A-57):** they never work; the chart neither rejects nor documents them (FR-079). |
| Q-69 | Runtime Agent in egress telemetry (new 2026-12-12 G1, SP-13) | **ACCEPTED 2026-12-14 (inputs §26.4; `09` A-58): not required.** *Was open:* not available by default; needs JSON gateway-key values and a tracing attribute (NFR-020, inputs §8). |
| Q-70 | Changed value reaching a store outside Kubernetes (new 2026-12-12 G1, SP-15, SP-24) | **RESOLVED 2026-12-14 (inputs §26.2 item 4; 09 A-59):** the `write-value` commit bumps a force-sync annotation on the PushSecret. *Was open:* ESO pushes a changed value Secret only when the PushSecret changes or its refresh interval (default 1 h) passes; options found: the `write-value` commit also changes the PushSecret, a short PushSecret refresh interval, or both (UC-14, FR-044). |
| Q-71 | Order of push and consumer re-read (new 2026-12-12 G1, SP-15) | **RESOLVED 2026-12-14 (inputs §26.2 item 4; 09 A-60):** ArgoCD sync waves put the PushSecret before the consumers' ExternalSecrets. *Was open:* a consumer that re-reads before the push keeps the old value up to 1 h; options found: ArgoCD sync waves, a short ExternalSecret refresh interval, accept (UC-14). |
| Q-72 | Old value in running conversations (new 2026-12-12 G1, SP-07) | **ACCEPTED 2026-12-14 (inputs §26.2 item 4; 09 A-61):** running conversations keep the old key for up to about 5 minutes. *Was open:* kagent caches a credential per conversation for about 5 minutes; accept, or keep the old key valid that long (FR-044). |
| Q-73 | Value Secret deleted alone (new 2026-12-12 G1, SP-24) | **ACCEPTED 2026-12-14 (inputs §26.2 item 4; 09 A-62):** deleting the value Secret alone deletes the store entry. *Was open:* deleting `adc-push-<cred-id>` while its PushSecret stays deletes the store entry; accept or not (FR-045, FR-240). |
