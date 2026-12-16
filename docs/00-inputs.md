# 00 — Consolidated Inputs and Decisions (authoritative source for all docs)

This file captures every requirement and decision given by the product owner so far.
All other documents in `docs/` MUST be consistent with it. Where a later document needs
to make an assumption not covered here, it must be listed in that document's
"Assumptions / Open Questions" section and not presented as a decision.

## 0. Precedence of sources

1. Product owner's typed messages in the design session (current thinking) — highest.
   The latest message wins over earlier ones.
2. Handwritten note "Kagent-dev-portal 2026-12-09" (security / permissions; photographed as two pages, it is one page).
3. Handwritten note "Kagent interface 2026-12-04".
4. Handwritten note "Kagent use 2026-12-07" (within it, lower text beats higher text).

The notes (2–4) were written *before* the decision to use the console's own object
model; their kagent-specific terms are mapped to console terms in §2.

## 1. Product summary

A **developer console** (web UI + API) for creating and operating AI agents on an
agent runtime platform. It is **runtime neutral**: users manipulate console-owned
objects; a runtime adapter translates them to the runtime. **Superseded by §32:** kagent is
the only runtime; the console is no longer runtime neutral. The initial (and MVP-only)
runtime is **kagent** on Kubernetes, supplemented by an **agentgateway** instance for
egress features kagent's EgressPolicy lacks (path-level egress filtering; multiple
Connections to the same origin with different credentials for different paths;
credential injection).

Assume kagent, agentgateway and the Kubernetes cluster are provided (not built by us).

## 2. Terminology (console terms are canonical)

| Console term | Meaning | Runtime counterpart |
|---|---|---|
| **Worker** | A configured agent definition. Encapsulates the kagent `Agent` object and defaults for kagent AgentTemplates and Harnesses. | kagent `Agent` |
| **Model** | An inference endpoint + model + settings (reasoning level, token limit) + inference credential. Created by admins in the console (not fixed). | kagent `ModelConfig` |
| **Connection** | A named external system the Worker may reach and/or be triggered by. Holds egress definition (origin, allowed outbound paths/methods, credential bindings) **plus inbound webhook config**. | kagent `EgressPolicy` + agentgateway routes/policies |
| **GitRepository** | First-class object *derived from* Connection (a Connection specialization) with additional actions, e.g. system-prompt instructions to obtain an up-to-date clone of the remote. | — |
| **Prompt** | First-class reusable prompt text. Worker system prompts are built by chaining Prompts. | kagent: ConfigMap with a specific annotation + key name in the ConfigMap |
| **Credential** | A reference to a secret value held in a secret provider (via "secret/ESO"). Includes inference API keys, connection credentials, **webhook shared secrets**. | Kubernetes Secret / ExternalSecret (secret/ESO) |
| **admin** / **user** | The two security roles. admin has all rights of user plus more. | — |

Webhook is **not** a separate object; it is part of Connection.

## 3. Security model (MVP)

* Two roles: **admin** and **user** (any authenticated person). admin ⊇ user.
  User identity is recorded (e.g., audit, git commit messages) but not otherwise used
  for authorization beyond role.
* Three per-resource permission flags (only **admin** can change them):
  1. **adminEdit** — if set, only admin can edit/delete the
     resource; users can see it.
  2. **adminConnect** — if set, users can see the resource but only admin can attach
     (connect) it to a Worker. Example: users may use `haiku-low`/`haiku-high` Models,
     while a `fable` Model is adminConnect and only admin can attach it.
  3. **adminRelate** — if set on a resource, an *existing* association between it and
     another resource (e.g., a Prompt attached to a Worker) can be seen by users but
     only edited/removed by admin. **Superseded by §13.5:** associations are "contains"
     relations and the flag is owned by the *containing* object (in the example, the
     Worker's adminRelate governs its Prompt chain).
* Resource kinds that are **adminEdit by default**: Model, Connection (incl.
  GitRepository), Credential. Resources of kinds that default to adminEdit **can only
  be created by admin**. Other kinds (Worker, Prompt) default to all flags unset.
* **Credential visibility:** if a Credential has adminEdit set, only admin can see its
  value. An admin may create a Credential with adminEdit and adminRelate unset so a
  developer can manage it themselves.
* **UI:** next to the Save button are the permission checkboxes ("Admin edit",
  "Admin connect", "Admin relate"). For non-admins they are always greyed out but show
  the current state.
* Webhook shared secrets are Credentials.
* "Edit is edit" — editing is not restricted to add-only (the old note "edit can only
  add" for models is dropped).

## 4. Worker configuration (form fields)

* **Name**: lowercase letters, digits, dash.
* **System prompt**: an ordered chain of Prompts (and/or inline text).
* **Connections**: inbound (webhook) and outbound (egress) — chosen from a list of
  Connections; adminConnect ones are greyed out for users.
* **GitRepositories**: chosen from list.
* **Models**: a list (zero or more). One runtime agent is deployed per selected Model,
  named `<worker-name>-<model-name>`. If no Model is selected the user can still save
  but is told no runnable agents will be available.
* **Concurrency / invocation mode** (runtime configuration only — the console does not invoke agents, see §13.6): `sync`, `async`, `sync-streaming` (streamed
  "thinking").
* Model settings live on Model: model id, reasoning level, token limit.
* MVP CRUD: create, read, edit, delete.

## 5. Inbound (webhook) on Connections

* MVP inbound auth: **webhook with shared secret only** (shared secret = Credential,
  generated by the console).
* Webhook fields: ID, URL to config on the other end (optional), shared secret.
* Webhook ID is either the Worker/agent name or a value set in the Helm values file.
  (In kagent quickstart this is a single admin id used for everything.)
* Note history: "each external does webhook processing; can be told to reload via a
  git-provider webhook or secret-provider trigger" — external webhook processors reload
  their config when it changes.

## 6. Storage rule

Everything is stored as one of:
1. a **Kubernetes object** — declared as manifests (e.g., ConfigMaps) in a **GitOps git
   repo** that **ArgoCD** automatically syncs into the cluster;
2. an entry in the console's **Helm values file**;
3. a secret in a **secret provider** ("secret/ESO": a k8s Secret never saved to git,
   Vault, AWS Secrets Manager, Azure Key Vault, etc.). **External Secrets Operator (ESO)**
   manages the connection to the secret provider.

Never refer to a specific secret provider in docs; write "secret/ESO".
Commit messages in the GitOps repo include the acting user's identity (IdP subject).

## 7. Helm / deployment configuration

* Values file holds config; secrets created separately (secret/ESO).
* Target cluster: API endpoint + credential (k8s Secret or ExternalSecret).
* Cloud credentials via ExternalSecret.
* GitOps repo URL in values; git credentials via ExternalSecret.
* Internal/external endpoint URL including path.
* Default webhook ID.
* Ingress — dev: Cloudflare (tunnel) → home-machine kind cluster. MVP: cloud API
  gateway (AWS API Gateway) → agentgateway on an EC2 instance running kind.

## 8. Observability (MVP, baked in from the start)

Logs → Loki, metrics → Thanos (Prometheus-compatible remote write), traces → Tempo.
Use the simplest collectors for dev (e.g., a single OpenTelemetry Collector).
Console, runtime agents and agentgateway must all emit correlated telemetry.

## 9. Initial Connections to create (to-do list, not a product feature — see §14.2)

Connections an admin will create early on using the console; credential refs point to
secret/ESO.

| Connection | Ideas / variants | First target |
|---|---|---|
| Git provider | r/o API; r/o git; r/w git (idea: agent works on its own branch, with branch-create) | GitHub |
| CI/CD | read-only; read-only + submit/trigger pipeline (distinction **not enforced** for now) | GitHub Actions |
| Kubernetes cluster | read-only, no secrets | EKS |
| Issues | read-only | GitHub Issues |
| Observability | Loki + Tempo + Thanos together (one Connection), plus Alertmanager | — |
| Elasticsearch | API key; read-only keys pre-made, more on request; each key a separate Connection; esp. repo memory in an ES index (r/w per index) | — |
| SonarQube | — | — |
| Nexus | — | — |
| Container registry | read-only | GHCR |
| Cloud provider | restricted read-only | AWS |

## 10. Models (examples, created by admin, not fixed)

Example Models: `haiku-low` / `haiku-high` (Claude Haiku), `fable` (Claude Fable),
`sonnet-medium` (Claude Sonnet) and `opus-medium` (Claude Opus) — the last two decided in
§14.6. Current model ids: `claude-haiku-5-5`, `claude-sonnet-5-5`, `claude-opus-5-5`,
`claude-fable-5-2`.

## 11. Git repositories / workspaces

* kagent 1.1 "workspaces" can check out **one** repo in the template; kagent 1.2 will
  allow multiple.
* MVP: preload repos in a hack-ish way — add instructions to the system prompt to clone
  the repo (slow but works). Move to kagent workspaces when multi-repo is released.

## 12. Not in MVP ("not yet")

* Skills (from S3/OCI, zip file)
* MCP servers (plan: start with API calls through Connections; move to MCP over time
  for each supported pre-made Connection)
* Internal inbound auth: Keycloak/OIDC JWT; no-auth with hard-coded identity
* CSI volumes (when available)
* kagent workspaces (until multi-repo)

## 13. Decisions of 2026-12-10 (supersede anything above that conflicts)

1. **Harness.** Workers use the multi-provider **kagent harness** by default. The Claude
   and Codex harnesses are only for agents that need features specific to Claude or
   Codex.
2. **MCP tools and Skills** may be included in the **default AgentTemplate** (admin /
   platform configured). They are **not editable in the console**. Console-managed MCP
   servers and Skills remain "not yet".
3. **Reasoning effort for Claude** is steerable: enable adaptive thinking and set
   `output_config.effort` in the Anthropic API call. Model `reasoning` maps to this.
   (How the request field is set through kagent is a design/spike item, not a reason to
   drop the feature.)
4. **Agent tools.** Assume the harness image has `curl` and `git`. Fallbacks, in order:
   (a) the agent's preparation step that runs before the golden image/snapshot is created
   installs them; (b) we add a layer to the kagent harness image.
5. **Associations are "contains" relations, not peers.** The containing object owns the
   relationship flag (`adminRelate`). Example: a Worker contains its Prompt chain,
   Model list, Connection list and GitRepository list; the Worker's `adminRelate` governs
   whether users may change those lists. The contained object's flags do not govern the
   association (its `adminConnect` still governs whether a user may *add* it).
6. **The console is purely for setup.** It does not invoke agents and keeps no
   invocation history. Calls into agents go through a **proxy that handles auth**, which
   then forwards to **agentgateway**, which routes to the runtime agent.
7. **Agent endpoint URLs.** A base URL is configured separately for **internal** and
   **external** callers. The agent endpoint is `<base-url>/<worker-name>-<model-name>`.
   Example: base `https://api.example.com/agent`, Worker `review`, Model `haiku-low` →
   `https://api.example.com/agent/review-haiku-low`. The console displays these URLs.
8. **Credentials.** The console both **reads and writes** credential values, including
   credentials that already exist in the secret provider. Mechanism: ESO (PushSecret for
   writes, ExternalSecret for reads). Detailed mechanics to be revisited.
9. **Branch rules for read-write GitRepositories (was Q-14).** When an admin configures a
   GitRepository, the console reminds them to set branch protection rules in the repo
   and/or scope the token. Enforcement is the admin's responsibility; the console does
   not enforce branch names.
10. **Webhook 404 vs 401 (was Q-25):** accepted as proposed.
11. **Storage of console objects (ADR-001).** Start with **ConfigMaps**, with the console
    kind carried in an annotation. The storage interface must be modular so it can be
    switched later to CRDs, or to kro / Crossplane compositions that produce the kagent
    and agentgateway objects.

## 14. Decisions of 2026-12-10, round 2 (supersede anything above that conflicts)

1. **Endpoint — new first-class console object (inbound).** Inbound configuration moves
   out of Connection into **Endpoint**. Connection is now **outbound only**; Endpoint is
   **inbound only**; they hold different data.
   * **Types:** `open` (no authentication), `webhook` (HMAC signature; refers to a
     Credential holding the shared secret), `bearer-token` (refers to a Credential holding
     the token). Bearer-token Endpoints serve **sync and sync-streaming** calls.
   * **Flags:** `internal` and `external`. Both set, or either one set, are normal. Neither
     set **disables** the Endpoint without deleting it. The flags tell the console which
     ingresses to configure and which DNS zones to update; the configuration needed to do
     that (ingress classes, DNS zones/providers, base URLs, etc.) is in the Helm values.
   * **URL:** `<base-url>/<endpoint-name>/<worker-name>-<model-name>`. Example: base
     `https://api.example.com`, Endpoint `github`, Worker `review`, Model `sonnet-medium`
     (Sonnet at medium effort) → `https://api.example.com/github/review-sonnet-medium`.
     Base URLs (internal, external) come from Helm values.
   * **Subscriptions:** a Worker subscribes to **0..n** Endpoints. *(The earlier
     "proxy duplicates each message to every subscribed Worker" is withdrawn — see §15.1.)*
   * A Worker that must accept several bearer tokens or several webhook shared secrets
     needs one Endpoint per token/secret.
   * This replaces §5 (webhook on Connection) and §13.7's URL form.
2. **No catalog of Connection templates.** There is only the Connection object. The §9 table is a
   **to-do list of Connections to create early on** using the console, not a product
   feature. The branch idea in its git r/w row is a note for
   that future Connection, **not a system requirement**; Workers do not get their own
   branches. (Supersedes the branch convention in §13.9; the §13.9 admin reminder about
   repository branch rules / token scope remains.)
3. **GitRepository** stays as originally described in §2: a thin shell over a Connection
   that adds system-prompt instructions for obtaining an up-to-date clone of the remote.
   No access-mode variants or branch conventions beyond that.
4. **Inbound Auth Proxy** is built by this project for now. After MVP it will be replaced
   by plugging into another API gateway.
5. **Harness override is not in MVP.** One harness for all Workers, set in the Helm values
   file.
6. **Remaining open questions — accepted as recommended:**
   * Deleting a containing object that has adminRelate set is admin-only (Q-28).
   * adminRelate field kept on kinds that contain nothing; it has no effect there and its
     checkbox is disabled (DM-Q-12).
   * Model naming examples use Claude names, e.g. `sonnet-medium`, `opus-medium` (Q-19).
   * Reasoning effort values: `low`, `medium`, `high`; absent = reasoning off.
   * Reasoning is behind a Helm flag, off by default until the thinking-block spike passes.
   * ESO mechanics for reading/writing existing secret entries: as proposed (Q-29),
     revisit later.
   * Caller authentication (Q-31) is superseded by the Endpoint types in §14.1.
7. **Terminology:** "invocation" and "invocation mode" are one glossary entry. Old note
   terms are removed from the docs once no longer used.

## 15. Decisions of 2026-12-10, round 3 (supersede anything above that conflicts)

1. **No fan-out.** The request path selects exactly one Endpoint and one Runtime Agent:
   `<base-url>/<endpoint-name>/<runtime-agent-id>`. A Worker must **subscribe** to an
   Endpoint to listen on it. A path naming an Endpoint the Worker is not subscribed to
   returns **404** (same as an unknown Endpoint or Runtime Agent, so subscriptions are not
   disclosed).
2. **Invocation modes per Endpoint type:** `open` and `bearer-token` serve **async, sync
   and sync-streaming**; `webhook` serves **async only**.
3. **Runtime Agent id** is as before: `<worker-name>-<model-name>`. Reasoning effort is
   **not** a separate part of the id. Example: base `https://api.example.com`, Endpoint
   `github`, Worker `review`, Model `sonnet-default` →
   `https://api.example.com/github/review-sonnet-default`.
   **Pass-through:** the Inbound Auth Proxy and agentgateway pass every path segment after
   the Runtime Agent id, and the full query string, to the Runtime Agent **verbatim**.
4. **Reasoning effort** is selected from a **dropdown** when creating/editing a Model
   (a field of the Model object). For now the
   only choice is **`default`** (send no thinking/effort parameters; provider default).
   More values (e.g. `low`, `medium`, `high`) will be added when the product owner gets
   effort support into the kagent harness upstream. The Helm reasoning flag is no longer
   needed. (Supersedes §13.3 / §14.6 effort values.)
5. **Harness image:** we build and use our own harness image (layered on the kagent Go ADK
   harness image, adding the tools agents need, e.g. `curl`, `jq`). Set in Helm values.

## 16. Decisions of 2026-12-10, round 4

1. **Model names are free-form and chosen by the admin; never generated.** They need not
   describe the provider or effort (e.g. `alpha`, `beta` for arbitrary capability tiers).
2. **Worker → Models is a list.** Worker `review` with Models `alpha` and `beta` selected
   produces two Runtime Agent ids: `review-alpha` and `review-beta`.
3. **The Worker has no invocation-mode setting.** Async / sync / sync-streaming are chosen
   per request, constrained only by the Endpoint type (§15.2). (Resolves Q-40.)

## 17. Decisions of 2026-12-10, round 5

1. **Per-request mode selection (Q-41) accepted as proposed:** the caller selects async /
   sync / sync-streaming through the A2A request form; a mode the Endpoint type does not
   serve returns `400` (`modeNotAllowedForEndpointType`). Assumes the kagent controller
   honours the A2A request form — to be verified.

## 18. Decisions of 2026-12-10, round 6 (supersede anything above that conflicts)

1. **Reasoning effort is a list, populated from the runtime's capabilities.** The Helm
   values file lists the **available models** and, for each, the **available effort
   choices**. When configuring a console Model, the effort dropdown shows the choices for
   the selected model. Choices reflect what kagent ModelConfig supports per provider (e.g.
   OpenAI `reasoningEffort`); a model with no effort support offers only `default`. Effort
   is kept even though Claude does not support it today. (Supersedes §15.4's "only
   `default`".)
2. **Inference calls are not routed through agentgateway.** kagent / agent-substrate
   already handle outgoing model calls; nothing is added on top of kagent ModelConfig.
   (Withdraws the per-Model agentgateway LLM route, including as a "future option".)
3. **Inbound request path.** Every call to a Worker, **internal and external**, goes:
   caller → **Inbound Auth Proxy** (auth only; later replaced by an API gateway) →
   **agentgateway** (processes the full URL path and query string and performs any further
   actions) → **kagent controller** (agentgateway rewrites the request into a correct
   kagent A2A POST; the Endpoint is not a kagent concept and is removed in the rewrite).
   * The proxy passes the remainder of the path after the Runtime Agent id and the full
     query string **verbatim to agentgateway**. agentgateway does **not** pass them to
     kagent. For MVP there are no extra path elements or query strings, but the proxy must
     support passing them (post-MVP use by agentgateway). (Clarifies §15.3.)
   * The values file can configure **two proxies, internal and external** (internal uses
     a different DNS zone). MVP deploys **one** proxy. More flexible Endpoint
     configuration comes after MVP.
4. **Webhooks are input-only and asynchronous.** No result retrieval through a webhook
   Endpoint. Sync or streaming communication requires an Endpoint type that supports it.
   A Worker may send responses by its own logic; that is Worker-specific and out of scope.
5. **Open Endpoints sharing one identity is fine.** To differentiate callers, create
   multiple Endpoints (same level of identification as the other Endpoint types).
6. **Per-kind defaults in Helm values.** The values file specifies defaults for each
   resource kind (incl. permission flags adminEdit / adminConnect / adminRelate), with
   sensible defaults shipped in the chart so installers change only what they care about.
   **adminEdit = true for Model, Connection, GitRepository, Credential, Endpoint is a
   configurable default, not hard-coded.** "Only admin can create kinds whose default is
   adminEdit" follows the configured default, so an installer can let users create e.g.
   Endpoints or Credentials. **Endpoint is handled like any other adminEdit-default kind —
   no special cases.** (Supersedes §3's fixed list.)
7. **No inline Credential creation in MVP** (e.g., no "generate Credential" while
   creating an Endpoint or Model). Credentials are created as Credentials.
8. **Limits:** Prompt text max **64 KiB**; inbound payload max **1 MiB**.
9. **A2A 1.0 everywhere.** No mixing of A2A versions or method names.
10. **Proposed defaults in the open-questions register (A-01…A-13) are accepted** except
    where changed above.
11. **Glossary contains definitions only.** Requirements, design and decisions belong in
    the spec / design docs, not in the glossary.

## 19. Decisions of 2026-12-11, round 7 (supersede anything above that conflicts)

### 19.1 Scope discipline (applies to every document)
1. **MVP contains only what the product owner asked for.** Features, limits, policies or
   behaviours not requested are removed — not proposed, not designed, not tested. If
   something seems necessary, it goes into the open-questions register as a question,
   with no design attached. (Examples removed: rate limits, dedupe, replay windows,
   accept timeouts, concurrency limits, performance targets, max-count limits, a separate
   audit log, reveal time limits, overwrite protection.)
2. **No speculative design ahead of a spike.** When something is unknown, say it is
   unknown, define the spike, and list which open questions / decisions depend on its
   result. Do not pre-make those decisions or design fallbacks "just in case". The spike
   register must reference the open questions that need its result.
3. **Authentication / authorization design is outside this effort** except what the
   product owner states (§19.3 A-23).
4. Terminology: "Claude" means the **Anthropic** provider; "Codex" means the **OpenAI**
   provider.

### 19.2 Credentials in any object that needs one
Wherever a credential must be specified, the user chooses **one** of:
* **A console Credential** — the console controls the lifecycle of the associated secret
  and, if the value is stored outside Kubernetes, creates the manifests that make it
  available in the cluster; or
* **A Kubernetes Secret name + key** — the console does **not** control that secret's
  lifecycle; if the value lives in a remote store, someone else must provide the mechanism
  that puts it into that Kubernetes Secret.
Specifying (by name + key) the Secret that a console Credential created is a bad idea but
is neither checked nor prevented. Deleting a console Credential deletes its value.
Anyone permitted to set a Credential value may display it at any time (no time limits,
no audit-specific handling, no overwrite protection). The Credential value field is a
text field the user may type into, with a **Generate** button that creates a random
webhook-compatible secret.

### 19.3 Answers to the open-questions register (A-items)
* **A-15, A-16, A-17, A-18, A-19, A-20, A-21, A-26, A-29: rejected** (removed).
  A-21: HMAC verification of webhooks stays; its extras (replay window, failure rate
  limits, etc.) are removed.
* **A-22:** only "duplicate names are rejected" (and duplicate Runtime Agent ids) —
  obviously required. The rest of A-22 is rejected.
* **A-23: accepted** — console login via OIDC; the group that grants admin is set in the
  Helm values file.
* **A-24:** only "deleting a Credential deletes its value"; the rest is rejected.
* **A-25:** adminConnect works the same for every kind; no special rule for Credentials.
* **A-27:** accepted (already decided: clone instructions for GitRepositories).
* **A-30 — Models and egress for inference:** creating a Model requires a credential
  (per §19.2) and an API endpoint. Where a Worker shows a Model it uses, an informational
  message shows the URL and path set for that Model and a general note that these APIs
  are permitted for the Worker's agents.
* **A-32:** informational only — removed from the register.
* **A-33, A-35:** out of scope. The console has an identity to push and merge to the
  GitOps repo; what is done to that repo outside the console is not our concern.
* **A-34:** recorded as a post-MVP note only (the API gateway is post-MVP).
* **A-36:** see §19.2 (display any time with permission; no reveal copy lifetime; no
  overwrite protection).
* **A-37: removed** (auth decision outside this effort).
* **A-39:** the agent card does not matter — removed.
* **A-40:** no dedupe. No accept timeout or fallback design; whether kagent returns
  immediately is a **spike**; decisions wait for its result.
* **A-41:** accept A2A bodies on webhook Endpoints; they are encapsulated as the message
  body of a new A2A message in which the correct fields are set.
* **A-42:** a Helm upgrade **fails** if it would remove a model / option still used by a
  Model.
* **A-43:** accepted (out-of-band manifests without permission flags get the configured
  kind defaults).
* **A-44:** see §19.2 (text field + Generate).
* **A-46:** accepted.
* **A-28, A-31:** see §19.5.

### 19.4 Model-specific fields (supersedes the effort-only list of §18.1)
* The console supports the **Anthropic (Claude)**, **Bedrock** and **OpenAI (Codex)**
  providers and exposes the model-specific fields that kagent ModelConfig supports for
  each (per research of kagent @ f5926c88), including OpenAI `reasoningEffort`.
* The set of fields per provider is **defined in the Helm chart, not hard-coded**; chart
  defaults equal the kagent defaults found in research. An installer may remove fields
  from the config so they are not shown.
* A field with no value is not stored and is not sent in the inference call.
* A Helm upgrade cannot proceed if it would remove a field that has a non-null value in
  an existing Model.
* When editing a Model, changing its provider/type in a way that would erase entered
  values requires a confirmation first.

### 19.5 Git-only console, edit conflicts, namespaces (round 7, second answer set)
* **A-28 (rejected):** the console manipulates console objects and the manifests for the
  other objects in the GitOps repo. It does **not** monitor sync, the cluster, or runtime
  status. There are **no status ConfigMaps** (no `adc-status`) and **no sync timeout**.
* **A-31 (edit conflicts use git, no special check):** when a page loads, the console
  remembers the commit hash it read. On save it creates a branch from that hash, adds a
  commit with the changes, then merges. If the merge has conflicts the edit fails with an
  error that names the conflict detected, the commit of the change, and the commit it
  attempted to merge into. There is no other conflict-detection logic in the console.
  The two parts of the A-31 proposal that went beyond this (maximum counts; reveal copy)
  are removed.
* **Namespaces:** do not split namespaces. The runtime namespace is chosen by the
  installer and set in the Helm chart values. Everything else is in **one** namespace.

### 19.6 Answers to the r7 open questions (round 7, third answer set)
* **Round-6 items stay:** reserved Endpoint names, one Credential per Endpoint, A-06
  (wait then 503) were approved and remain.
* **Console namespace:** the namespace the Helm chart is installed into.
* **Q-46:** an object that is in use cannot be deleted.
* **Q-47:** renaming is allowed. Every object has a stable identifier that cannot change
  and is not shown; relations use it. The name is just an attribute.
* **Q-48:** a newline after each prompt in the chain.
* **Q-49:** when several egress rules match, the most specific matching criteria win.
* **Q-50:** webhook signatures follow Standard Webhooks (standardwebhooks.com, spec v1.0.0).
* **Q-51:** an Endpoint's flag checkbox is greyed out if that side's base URL is not
  configured. A Helm upgrade fails if it would remove a base URL used by any Endpoint; the
  failure message names the objects blocking the upgrade.
* **Q-52:** if the Model is a Bedrock model, the Bedrock fields are displayed. The values
  file must provide defaults for any fields required by the API provider.
* **Q-53:** yes — provider-independent ModelConfig fields are included in the
  Helm-defined Model fields.
* **Q-54:** there is no rule that a credential can be used by only one Endpoint (the
  FR-173 rejection was a misreading of §14.1). For MVP an Endpoint has exactly one
  credential; a full n:n Endpoint↔credential mapping is a planned post-MVP feature.
* **Q-55:** which 4xx is returned under which conditions is delegated to the design.
* **DM-Q-25:** out of scope; use the trusted CA roots in the container.
* **D-Q-43:** Generate runs on the client only; the backend does not know about it.
* **D-Q-44:** detailed design, not a product-owner decision.
* **Console cluster access:** the console has no cluster access except using the ESO
  PushSecret feature and reading the values of Credentials. It does not look at values of
  Secrets that are not Credentials.
* **D-Q-48:** a Credential's value is stored in a Kubernetes Secret in the cluster; the
  PushSecret manifest in git refers to that Secret.
* **R-27:** noted; not a concern for MVP.
* **Payload limits:** remove all Endpoint payload limits.
* **Pending (explanation requested):** DM-Q-24 (basic encoding), FR-045 / Q-57
  (pre-existing entries), FR-056 "option", Q-56 (subtleties), D-Q-47 (examples).

### 19.7 GitHub webhook signatures (round 7, fourth answer)
* **Q-58:** GitHub is needed as a webhook sender. `webhook` Endpoints also accept GitHub's
  signature format (`X-Hub-Signature-256`) in addition to Standard Webhooks.

## 20. Decisions of 2026-12-11/12, round 8 — prototype review (supersede anything above that conflicts)

Decisions made by the product owner while reviewing the clickable prototype
(`prototype/devconsole/`), recorded from `prototype/devconsole/spec-changes.md`.
**Citation mapping:** §20.1–§20.20 are items 1–20 of that file, in order and with the same
numbers; §20.21 is its section "How the prototype stores these (for the data-model update)".

*Permissions*

1. **Admin relate is a property of a relationship, not of an object.** It sits on each
   reference a containing object holds; when set, a user cannot change or remove that
   reference. Objects keep only **Admin edit** and **Admin connect**. Relationships that
   carry Admin relate:
   * each Worker prompt chain entry (Prompt references and inline prompt text), and each
     Worker reference to a Model, Connection, GitRepository and Endpoint;
   * each Credential reference used by a Model, Connection, Endpoint or GitRepository. On a
     credential relationship it locks only which credential is used and how it is sent; a
     user may still change where it is sent (a GitRepository's remote URL, a Connection's
     origins and rules).
   Affects FR-010, FR-011, FR-017, FR-018, FR-111 and the use cases that describe a
   Worker-level Admin relate. (Supersedes the object-level / Worker-level adminRelate of §3,
   §13.5, §14.6 (DM-Q-12) and the adminRelate per-kind default of §18.6.)
2. **Admin connect** on an object still means a user cannot add that object to a container.
3. **No object can be deleted while it has relationships** — neither one it holds nor one
   that points at it — by a user or an admin. The relationships must be removed first; a
   user who cannot remove one (Admin relate) cannot delete the object. (Extends §19.6 Q-46;
   supersedes §14.6 Q-28.)

*Egress and URLs*

4. **All egress is HTTPS; HTTP is not supported for now.** Every URL field shows a fixed
   `https://` label and takes only the rest of the URL. Applies to Connection origins,
   GitRepository remote URL, Model base URL and Endpoint external config URL.
5. **Connections** keep multiple named origins, with these rules:
   * **Rules are optional.** An origin with no rules allows every method on every path (the
     form says so). Once an origin has a rule it is default deny: only requests matching a
     rule pass. Deleting the last rule returns the origin to default allow.
   * **A rule is a path prefix plus methods**; it allows the prefix and anything after it.
     There is no exact match.
   * **Rules have no user-visible name**; each has an internal id that is never displayed.
     Origin names stay.
   * **One credential per Connection**, sent on every request to every origin of the
     Connection. Rules cannot have their own credentials.

*GitRepository*

6. **One remote per GitRepository.** The remote URL is the only origin; there is no separate
   origins list and no user-named egress origin or rule. A GitRepository is a kind of
   Connection, not an object that contains one.
7. **Methods are fixed and not shown.** Git smart HTTP uses only GET and POST
   (`GET …/info/refs?service=…`, `POST …/git-upload-pack`, `POST …/git-receive-pack`).
8. **The remote URL is not required to end in `.git`.**
9. **No clone directory field.** A values-file setting gives the directory GitRepositories
   are cloned into inside the agent's sandbox; each repository is cloned into a
   subdirectory named after the GitRepository's console name. (The prototype stores no
   `cloneInstructions`; see §20.21.)
10. **A GitRepository's console name is independent of the remote repository's name**, so
    two GitRepositories can point at remotes with the same repository name.
11. **No read-only mode by path.** Egress allows GET and POST under the remote URL's path;
    whether the agent can push is controlled by the credential's scopes, not by egress paths.
12. **Credential scheme.** The GitRepository credential has a scheme dropdown:
    * Bearer — `Authorization: Bearer <token>`;
    * Basic — plus a Username field; sends `Authorization: Basic base64(username:token)`;
    * Custom header — header name and format (e.g. `PRIVATE-TOKEN` / `{{value}}`).
    The dropdown carries a hint: GitHub → Basic, username `x-access-token`; GitLab → Basic,
    username `oauth2` (or Custom header `PRIVATE-TOKEN`); Bitbucket Cloud → Basic, username
    `x-token-auth`. No per-host auto-fill.
    **Open:** whether agentgateway can build a Basic header (base64 of `username:token`)
    from a stored token.

*Form inputs*

13. **DNS-label fields** (lowercase letters, digits, `-`) show that rule next to the field,
    turn off auto-capitalisation and autocorrect, convert uppercase to lowercase as typed and
    drop other characters.
14. **Disabled checkboxes gray out their label text** as well as the box.
15. **Required fields** are marked `*`, with a "* required" note on the form.

*Worker, Prompt, Endpoint, Model*

16. **Prompt has no format field** (markdown / plain was never requested).
17. **Prompt chain entries with Admin relate can be reordered** with the others by a user;
    they still cannot be edited or removed.
18. **Endpoint preamble** has helper text: text placed before the webhook payload in the
    message the agent receives.
19. **Anthropic `maxTokens` has no default**: left blank, the provider decides (§19.4: a
    field with no value is not stored and not sent).
20. **Dark mode:** a "Dark mode" switch at the top of every screen (also before sign-in);
    the choice is remembered per browser and starts from the system preference.

*Storage shape*

21. **How the prototype stores these (input for the data-model update):**
    * Object `permissions` has only `adminEdit` and `adminConnect`.
    * Prompt: `{ text }`, no `format`.
    * Worker: each `systemPrompt` item and each entry of `modelRefs`, `connectionRefs`,
      `gitRepositoryRefs`, `endpointRefs` is `{ …, adminRelate?: true }`.
    * Model and Endpoint: `credentialAdminRelate?: true` beside `credentialRef` / `secretRef`.
    * Connection: `{ egress: { origins: [{ name, origin, rules: [{ id, path, methods }] }] },
      credential?: { credentialRef | secretRef, in, name, format, adminRelate? } }`; rules may
      be empty.
    * GitRepository: `{ url, auth?: { credentialRef | secretRef, scheme: basic|bearer|header,
      username?, headerName?, format?, adminRelate? } }`; no `egress` and no
      `cloneInstructions`. `auth.adminRelate` locks only `auth`; the URL stays editable.
    * Values-file setting for the clone root: `GIT_CLONE_ROOT` in the prototype
      (`/workspace/repos`).
    * Delete refusal: `409 { code: "inUse", contains: [...], referrers: [...] }`.

## 21. Decisions of 2026-12-12, round 9 — MVP deployment, providers and spikes (supersede anything above that conflicts)

Decisions typed by the product owner in the design session on 2026-12-12, after the round-8
docs update (PR #13). Not yet applied to `01`–`09`.

*MVP deployment*

1. **MVP runs on a local kind cluster** (the owner's ai-sandbox host), with outside access
   through a **Cloudflare tunnel**. The AWS profile (AWS API Gateway → agentgateway on an EC2
   instance running kind) is **post-MVP**. (Supersedes the MVP line of §7; the dev profile of
   §7 becomes the MVP profile.)
2. **Secrets provider for the MVP: HashiCorp Vault installed in the same kind cluster.**
   **ESO is the console's only interface to the secrets provider**: the console never calls
   Vault (or any provider) directly. Console-managed values go through ESO **PushSecret**
   (§19.2, §19.6 D-Q-48), and deletion of a console-managed value in Vault is done by ESO.
   * *Recording note (not a decision):* the ESO docs say a PushSecret with
     `spec.deletionPolicy: Delete` deletes the provider secret when the PushSecret is deleted
     (default `None` keeps it); removing one `spec.data` entry, finalizers, deleting the
     source Secret first and Vault KV v2 delete semantics are not documented — SP-24 checks
     them on Vault. Vault removes single properties, so the design should use one PushSecret
     and one Vault path per Credential.
   * §6's rule ("write secret/ESO, never name a provider") still governs the console design;
     Vault is named only where the MVP deployment and its tests are described.
3. **External DNS:** external-dns publishes external-side hostnames into the owner's real
   Cloudflare zone, **`shareplay.com`**. The external side is reached through the Cloudflare
   tunnel (V-26: the record is a CNAME to the tunnel, not a Gateway address).
4. **Internal DNS (plan accepted):** inside the kind cluster —
   * BIND9 is authoritative for an internal zone **`int.shareplay.com`** and accepts
     TSIG-signed dynamic updates;
   * a second external-dns instance (Gateway API HTTPRoute source, RFC 2136 provider)
     publishes internal-side hostnames into it;
   * the cluster's CoreDNS forwards `int.shareplay.com` to BIND, so every pod resolves it;
   * MetalLB gives Gateway Services addresses from kind's Docker network (external-dns takes
     targets from Gateway status addresses);
   * cert-manager issues certificates; the in-cluster HTTPS test origins use a private CA.
5. **TLS for the internal side:** a wildcard Let's Encrypt certificate for
   **`*.int.shareplay.com`** (DNS-01 challenge through Cloudflare). Getting it is tracked as
   a spike task. The owner's existing Let's Encrypt certificate covers `shareplay.com`; with
   the tunnel, Cloudflare's edge presents the public certificate for external hostnames.
6. **Dev cluster:** a new kind cluster for this work, named **`dev`** by the owner (on this
   host the kind rules require the repo prefix, so the cluster is `agent-dev-console-dev`,
   context `kind-agent-dev-console-dev`). Vault is installed in it and exposed at
   **`vault.shareplay.com`** through the Cloudflare tunnel. The owner logs in to Vault through
   Vault's **OIDC auth method with Cloudflare as the OIDC provider** — "Sign in with
   Cloudflare" (issuer `https://dash.cloudflare.com`), as the prototype's production stages do,
   not Cloudflare Zero Trust / Access — instead of a Vault token; only the owner is allowed. Vault's master secrets (unseal keys, initial root token)
   are kept in `~/.secrets/agent-dev-console/vault` on the host. The CNI is **Calico**
   (any NetworkPolicy-enforcing CNI meets ASM-14; Calico confirmed by the owner).

*Scope moved to post-MVP*

7. **Bedrock** Model support is **post-MVP**; Bedrock is not tested for the MVP (SP-38
   deferred).
8. **OpenAI (Codex)** Model support is **post-MVP** (SP-37 deferred). (Together with 7,
   narrows §19.4 and §19.6 Q-52 to the **Anthropic** provider for the MVP.)
9. **AWS SigV4-signed Connections** are **post-MVP** (SP-06 deferred). The "Cloud provider —
   AWS" Connection of §9 is a to-do list item; it is not delivered in the MVP if it needs
   SigV4.

*Spikes and test resources*

10. **Spikes for the MVP:** the 28 spikes of `09` minus SP-06, SP-37 and SP-38 (25). SP-30
    loses its AWS API Gateway part (side Gateways and the Cloudflare tunnel remain); SP-24 is
    run against Vault; SP-34 checks Anthropic fields only.
11. **Resources available for spikes and tests:** a live Anthropic API key, the owner's
    Cloudflare account (zone `shareplay.com`, tunnels, Access), the owner's GitHub account
    (throwaway repos and fine-grained tokens), and a 4-hour disposable AWS account (no
    longer needed for MVP spikes after 7–9). Credentials are never written to the repo,
    beads or logs.

## 22. Decisions of 2026-12-12, round 10 — MVP planning session (supersede anything above that conflicts)

Decisions typed by the product owner in the MVP planning session on 2026-12-12, after the
round-9 decisions (§21). Quoted text is the owner's own words. Not yet applied to `01`–`09`.

*Audience and login*

1. **Audience:** "The mvp will only be used by me at first, but may be picked up by some
   friends to try out with small dev teams."
2. **Console login:** "Will use cloudflare for my mvp, friends may use google auth oidc. One
   of those already set up in the Cloudflare account."
   * *Recording note (reading, not confirmed by the owner):* read as — the owner's MVP uses
     Cloudflare as the OIDC provider and an OIDC client already exists in the owner's
     Cloudflare account; friends may use Google OIDC.

*Cluster*

3. The MVP is installed on a **fresh cluster**, not on the spike cluster
   `agent-dev-console-dev` (§21.6).

*Test scope*

4. The test plan of `07` / `08` is to be cut down and distributed "to be reasonable for mvp".
   **No fault injection, no fuzzing and no other install variants in the MVP.** "Don't want
   regression testing to take so long it impedes progress."

*Plan*

5. More spikes may be added when needed (first one: **SP-40**, OIDC claims and admin role).
6. The **Inbound Auth Proxy** and the **harness image** are now planned (the placeholders of
   the spike epic are converted).
7. **Plan structure approved:** foundations, parallel component epics, integration slices,
   spike incorporation split by topic (G1) plus a second gate (G2), progress reviews.

## 23. Decision of 2026-12-14 — admin role after SP-40 (supersedes anything above that conflicts)

Decision of the product owner on 2026-12-14, after the result of spike SP-40
(`test/spikes/sp-40/RESULTS.md`: no group or role claim in the one captured Sign in with
Cloudflare login, scopes `openid user-details.read`; none in Google OIDC per Google's
documentation, no real token taken). Quoted text is the owner's own words, as relayed to the G1 runtime-and-identity
work (bead adc-az3).

1. **Admin role:** "admin roles can come from a whitelist of subjects in a configmap on the
   cluster."
   * *Recording note (not decided by these words; open in `09` §A, A-70):* which ConfigMap it
     is, its name, namespace and format; who writes it; and how it relates to "the group that
     grants admin is set in the Helm values file" (§19.3 A-23).

## 24. Decisions of 2026-12-14 — runtime scope and the agents' clone root (supersede anything above that conflicts)

Decisions of the product owner on 2026-12-14, relayed by the orchestrator after the G2 spike
results (bead adc-knf; recorded on bead adc-f2v.3.46). They answer the owner questions `09`
A-72 and A-74, which the owner said should not have been asked: the console is a **static
configuration console**; how the runtime behaves (its traces, its filesystem) is kagent/runtime
configuration, not console scope.

1. **Egress trace correlation (`09` A-72) — withdrawn, not a console question.** How runtime
   traces are handled is kagent/runtime configuration. The console's tests cover only the
   telemetry the console and its own components (console, Inbound Auth Proxy) emit, plus
   whatever the runtime emits by default; there is **no requirement for one trace across the
   egress hop** (SP-11: an egress call made by an agent's tool is its own trace). Applied to
   `08` AC-OBS-01, `07` IT-TEL-05 and the S4 smoke set of `10` (the egress clauses are removed)
   and to the S4 epic (adc-bvw).
2. **Agents' git clone root (`09` A-74) — default `/data/adc/repos`.** In agent-substrate all of
   `/data` persists between turns. `/data/workspace` belongs to another feature (kagent's
   workspace checkout) and is not used. The console uses its own directory under `/data`: the
   Helm default of `gitRepositories.cloneRoot` is **`/data/adc/repos`** (supersedes the
   `/tmp/repos` of §20.9 and the prototype's `/workspace/repos`; the key itself is unchanged).
   * *Recording note (research, not the owner's words):* in the kagent source, `/data` is the
     actor's durable mount (`go/core/internal/substrate/actor_template.go`, `durableDataMount`);
     the names kagent and its harnesses use under it are `workspace`, `.kagent-workspace`,
     `kagent`, `plugins`, `guest-logs`, `sessions.db`, `adapter`, `codex` and `generated`;
     nothing uses `adc`.

## 25. Decision of 2026-12-14 — Review A6: egress isolation by per-Connection hostnames (supersedes anything above that conflicts)

Decisions of the product owner on 2026-12-14 in owner review A (item A6, bead adc-f2v.3.45),
relayed by the orchestrator. Quoted text is the owner's own words. Checked on the dev cluster by
spike SP-A6 (`test/spikes/sp-a6/RESULTS.md`).

1. **Per-agent gateway keys dropped.** The per-Runtime-Agent gateway-token mechanism of FR-106
   (header `X-ADC-Gateway-Token`, gateway tokens written through the CredentialStore and pushed
   with a PushSecret, ExternalSecrets `<a>-gw-token` and `adc-gwkeys-<c>`, the
   `apiKeyAuthentication` access policies `<c>-<o>-access`) is removed. The owner never asked for
   it: "an over-eager agent added a requirement; I really don't like those."
2. **Replacement:** Connections are isolated by **per-Connection hostnames** on the egress
   Gateway: one Kubernetes Service per Connection (and per GitRepository) selecting the
   Gateway's pods, and each Runtime Agent's kagent EgressPolicy lists exactly the hostnames of
   its Worker's Connections and GitRepositories (kagent EgressPolicy is default deny; a
   non-granted hostname does not resolve). The Gateway keeps doing only path/method filtering
   and credential injection (§1). Model inference egress is unchanged (kagent adds the model
   origin itself).
3. **Interim design:** kagent (about release 1.2) will ship path-based EgressPolicies; when it
   does, the agentgateway egress is removed (pointing each agent's EgressPolicy at the Gateway is
   a bypass the owner does not want long-term). Keep the agentgateway egress minimal and easy to
   delete: per-Connection hostnames and EgressPolicy grants for isolation, path/method filtering
   and credential injection on the Gateway, **nothing more** (no extra policies, security layers
   or telemetry extras), isolated in the kagent adapter's egress part.
4. Credential injection with `in: query` stays (owner leaning yes; `09` A-56).

## 26. Decisions of 2026-12-14 — owner reviews A, B and C (supersede anything above that conflicts)

Answers of the product owner on 2026-12-14 to owner reviews A (bead adc-f2v.3.45), B
(adc-f2v.3.46) and C (adc-f2v.3.49), relayed by the orchestrator and recorded as comments on
those beads. Quoted text is the owner's own words. Each review item stated a provisional choice
(what was already built); "accepted" means that choice is now the plan. Item A6 is recorded in
§25; the withdrawn questions `09` A-72 and A-74 in §24. §26.4 records the provisional choices the
owner did **not** review but that were accepted by the triage of 2026-12-14.

### 26.1 Review A

1. **Proxy identity JWT (A1; `09` A-49) — accepted.** The Inbound Auth Proxy keeps signing the
   identity JWT (HS256, key `inbound.proxy.identityJwt.signingKey`, 5 min lifetime); its `iss` is
   the fixed constant `adc-inbound-proxy` (not a Helm value). Changing `iss` later orphans every
   existing kagent session and task.
2. **Agent reach to kagent's A2A port and egress bypass (A2; `09` A-55) — accepted for the
   MVP.** A Runtime Agent can reach kagent's A2A port (8083) through Substrate's egress gateway
   and post with a forged identity JWT (SP-03, SP-05; NetworkPolicy cannot narrow it); egress that
   bypasses `adc-egress` (the Model origin with the injected key, `api.anthropic.com` always
   reachable, default-template MCP origins) is accepted. No mitigation is built; the `04` threat
   model states the accepted risk (T-05, T-10, T-17, R-03).
3. **Admin role (A3; `09` A-70; completes §23) — accepted, and `auth.adminGroup` stays.** The
   whitelist is ConfigMap `adc-admins` in the console namespace, data key `subjects`, one OIDC
   `sub` per line, mounted into the console as a file and re-read on change; the chart renders it
   from the Helm value `auth.adminSubjects`. `auth.adminGroup` (§19.3 A-23) is **kept in the
   MVP** beside it: a person is admin if their `sub` is listed **or**, when a groups claim is
   configured (`auth.oidc.groupsClaim`), they are in the admin group. Reason: the owner plans
   Keycloak as an IdP broker soon after the MVP. **Sign in with Cloudflare is for development and
   the owner's acceptance testing only.** The login client asks only for `user-details.read` (no
   `memberships.read`).
   * *Recording note (not the owner's words):* the first admin's `sub` has to be learned from a
     first login before it can be listed.
4. **Console login sessions (A4) — accepted.** Stateless HMAC-signed cookies, 12 h lifetime
   (independent of the ID token's ~1 h `exp`), key random per process; Logout clears the cookie
   but cannot revoke a copied one; every console restart logs everyone out; the role is
   re-checked on each request.
5. **Inbound proxy reads Secrets (A5) — accepted.** The proxy may get/list/watch all Secrets of
   the console namespace (a namespace-wide Role; RBAC cannot grant by name prefix); it reads only
   the ones its routing table names.
6. **Egress fail-open (A6; `09` A-54) — see §25.** The per-agent gateway keys and their access
   policies are removed, so "a route without its access policy lets every caller through" no
   longer applies. Nothing else is built for the remaining case (a missing credential Secret
   sends an empty credential; route, policy and Secrets are applied together from git): the
   interim egress stays minimal (§25.3).
7. **GitOps writer (A7) — accepted.** The writer uses the `git` command (plumbing on a bare
   clone, `merge-tree --write-tree`), not go-git (supersedes `04` §2 "go-git/v5 with git CLI as
   fallback"), because go-git merges only by fast-forward and A-31 needs a line-based three-way
   merge. The console image needs git ≥ 2.38.

### 26.2 Review B

Already answered before the review: rebuilding the MVP cluster `agent-dev-console-mvp` from
scratch is approved (a third Let's Encrypt certificate this week and a new console login client
id are fine; bead adc-njl.13).

1. **Owner-held credentials (B1).** (a) The dev Vault's initial root token is **kept**; the
   platform scripts keep using it. (b) The fine-grained GitHub token for
   `lago-morph/adc-gitops-mvp` already exists (30-day lifetime); the item was stale. (c) Token
   lifetimes (the Cloudflare API token and the like) "are not our concern": nothing is planned
   for them; the account-wide Cloudflare token stays.
2. **Model fields that do not work (B2; `09` A-68, A-69) — dropped.** `temperature`, `topP` and
   `topK` are removed from the shipped `models.providers.anthropic.fields[]`, and
   `tls.disableVerify` from the shipped `models.commonFields` (the chart defaults of `04` §9.1 /
   `05` §3.2.1). Fields stay configuration (§19.4): an installer may still add them.
3. **Connection credential `in: query` (B3; `09` A-56) — offered** (as §25.4). Only
   `format: "{{value}}"` can be expressed for it; the gateway re-encodes the whole client query,
   and the value may show in traces — both are documented limitations.
4. **Credential value changes to Vault and consumers (B4; `09` A-59…A-62) — accepted.** The
   `write-value` commit bumps a force-sync annotation on the PushSecret (this also clears a sticky
   `SourceDeleted`); ArgoCD sync waves put the PushSecret before the consumers' ExternalSecrets;
   running conversations keep the old key for up to about 5 minutes (A-61); deleting the value
   Secret alone deletes the Vault entry (A-62; no other design).
5. **Storage format in git (B5) — accepted.** The ConfigMap envelope is exactly `05` §2.0 (kind
   and schema-version annotations only; no change-id or sync-wave annotations); Decode is strict
   (any other label, annotation or metadata is `EnvelopeInvalid`); free labels (FR-033) are not
   stored and a write with labels is rejected `422 LabelsUnsupported`; the kind rules are
   hand-written Go validators, not a generated JSON Schema + CEL engine.
6. **R0 contract changes (B6) — approved.** The interface changes made by the contract review R0
   (bead adc-mee; `docs/owner-review/2026-12-14-orch/adc-mee.md`) and the later F0 changes are the
   documented contract; `04` §4 now matches the code (bead adc-xq7.6).
7. **Chart vs platform ownership (B7; `09` Q-63).** Rule: "only what a production cluster would
   already have is owned outside the chart". So the **adc Helm chart creates the namespaces**
   `adc-system` (console) and `adc-runtime` (runtime); the release is installed into the console
   namespace with `helm install … -n adc-system --create-namespace` (the owner's correction of a
   first reading that had the chart avoid its release namespace). cloudflared stays owned by the
   platform (`ingress.cloudflareTunnel.enabled=false`); `adc-edge` serves the tunnel on port 80
   (not 8443 as `04` §9.1 said); the console is installed in `adc-system`, the side Gateways'
   namespace, so their listeners keep `from: Same` (`09` Q-63 option a).

### 26.3 Review C (optional list; "the rest are fine")

The owner accepted every item; for items 3 and 5 the recommendation was to change the
provisional choice, and that recommendation is accepted.

1. **`user.id` on kagent telemetry (`09` A-64)** stays as kagent writes it (decodable,
   `b64url("trusted-proxy:<iss>").b64url(<sub>)`), not hashed.
2. **Removed Runtime Agents and Prompt edits (`09` A-66, A-67).** A removed Runtime Agent's
   conversations are left to kagent (the console deletes no Sessions); a Prompt edit reaches new
   conversations only. The UI text (UI-15 / UI-40) and FR-066 / AC-PROMPT-04 say so.
3. **SSE keep-alive (`09` Q-61) — changed.** The Inbound Auth Proxy sends an SSE comment on idle
   streams every `inbound.proxy.streaming.keepAliveInterval` (default 30 s), so Cloudflare does
   not cut streams that are silent for about 125 s (bead adc-vg1.9).
4. **Git or S3 skill sources in `runtime.kagent.defaultTemplate` (`09` A-57):** the chart
   neither rejects nor documents them (only OCI works on kagent v1.1.0-beta1).
5. **Agents' git commit identity (`09` A-73) — changed.** Agents get one: the clone-instructions
   template sets `user.name` = the Worker name and `user.email` = `<worker>@noreply.invalid`
   (beads adc-6yi.9, adc-r6u.6). The clone root is §24.2.
6. **MVP names (adc-njl.1):** console `adc.shareplay.com`, external `adc-api.shareplay.com`,
   internal zone `mvp.int.shareplay.com`, GitOps repo `lago-morph/adc-gitops-mvp`, bot author
   `adc-console-bot`.
7. **Test plan:** the cut list of `10` is the working plan; Google OIDC is not in acceptance; UI
   tests use Vitest + jsdom + MSW in the PR gate instead of Playwright component tests (no layout
   checks).
8. **Process:** self-merge after an independent review and the PR gate continues; Proposed ADRs
   are the build baseline.

### 26.4 Provisional choices accepted without owner review (triage of 2026-12-14)

Not owner answers: the owner declined to review these one by one and had the high-impact items
batched into reviews A and B; the rest were accepted as the plan. Full table with pointers:
`docs/owner-review/README.md`, "Accepted without owner review" (files under
`docs/owner-review/`). In short:

* **F0 contract (`adc-mee.md`):** `ObjectCodec.Schema` not declared; routing-table hash = sha256
  of compact JSON (`inbound.SetHashes`); depguard exception for `inboundpolicy`; `pkg/models/**`
  owned by C1; Credential `spec.source` not in the OpenAPI; `timeout` code + 504; Model name
  `providers` reserved; `Config` names as `04`; log redaction by key; the canary misses wrapped
  base64/hex; OTLP only, no Prometheus `/metrics`; F0 Q20 b–j and R-a…R-i as logged.
* **Platform (C11):** decisions E, F, G (ArgoCD API server kept as ClusterIP; proxy label
  `app.kubernetes.io/name=adc-inbound-proxy`; stub-llm `#script:http` takes a base URL) and H, I,
  K, L, M, N as logged in `2026-12-12-decisions.md`; one cluster at a time runs external-dns with
  the `adc-mvp-*` owner ids; telemetry retention at chart defaults; Vault path
  `~/.secrets/agent-dev-console-mvp/vault`.
* **Test environment (C10) and stub-llm git directive:** as logged (service names in
  `adc-stubs`, plain-HTTP stub-llm, `CANARY-` form only, `kubectl logs`, the GitOps token of
  adc-njl.8; the git URL from the `git.<c>` prompt section, push `HEAD` without a commit, two
  calls of one context). The clone root there is superseded by §24.2.
* **`09` §A questions:** A-50 always strip `X-Share-Token`; A-51 `maxBytes` one constant 16Mi
  (`413` above it); A-52 lossy UTF-8; A-53 JSON-RPC errors passed through (`200` + error body);
  Q-60 `uuid()` messageId (no dedupe); Q-62 forwarding headers passed as they arrive, none
  trusted; Q-64 no orphan-TXT cleanup, DNS state stays withdrawn; A-58 Runtime Agent attribution
  in egress telemetry not required; A-63 kagent logs from stdout only; A-65 the Substrate router
  span gap accepted; A-71 a blank `maxTokens` = the runtime default (8192; "the provider decides"
  texts to be aligned).
* **Component logs (as logged in `2026-12-14-orch/`):** `adc-w0t.md` C1, C2, C9, D6; `adc-24f.md`
  1–5, 10–13; `adc-5fz.md` all but 7, 9, 13 (those are B5); `adc-6yi.md` 1–12; `adc-8b9.md` 2–16;
  `adc-b1y.md` all but 10, 14 (B5); `adc-njl.9.md` 2–3; `adc-pyt.md` 2–13; `adc-r6u.md` 1–17;
  `adc-xq7.1.md` 1; `adc-vg1.md` 3–7, 10–13.

## 27. Decisions of 2026-12-15 — console UI changes (supersede anything above that conflicts)

Requested by the product owner on 2026-12-15, relayed by the orchestrator (beads adc-pyt.11,
adc-pyt.12, adc-pyt.13). The API and the stored objects do not change.

1. **Worker references without a checkbox per object.** On the Worker form the Connections,
   Models, GitRepositories and Endpoints sections no longer list every existing object with a
   checkbox ("does not scale"). Each section has an "Add <kind>…" drop-down of the objects not
   yet attached (choosing one attaches it; no separate Add button), and lists the attached
   objects below it, one row each: the object's name as a link to its page, its description on
   one line (the full text in a tooltip), the per-relationship "Admin relate" control as before
   (same permission and greyed-out rules: adminConnect objects cannot be chosen by users, a
   relationship with Admin relate cannot be removed by users) and a trash button that removes
   it (disabled, with the reason, when Admin relate locks it for a user).
2. **Connection description is agent instructions.** The Connection form shows helper text by
   the Description field: the text is put into the agent's system prompt with the Connection
   (base URLs, allowed calls) when a session starts, so it should say how to use the API
   (endpoints, headers, paging); several lines are fine; no credentials. (The GitRepository
   description is not put into the system prompt, so it gets no such text.)
3. **Copy an Endpoint's credential value.** On the Endpoint form, when the credential is a
   console Credential (webhook shared secret or bearer token) whose value the user may display
   (the same rule as Display on the Credential page), a copy-to-clipboard button sits next to
   the credential selector, right of "Admin relate". It fetches the value when clicked and
   copies it without showing it, with a short "Copied" confirmation. It is not shown when the
   user may not display the value, nor for a Kubernetes Secret reference.

Added the same day (beads adc-pyt.14, adc-pyt.15, adc-pyt.16):

4. **The Endpoint copy control is a "Copy" button.** The copy control of item 3 was too small and
   not obvious: it is a normal push button labelled "Copy", styled like the other secondary
   buttons. Same visibility rules and "Copied" feedback as in item 3.
5. **Copy on the Credential page.** Next to Display, a "Copy" push button copies the stored value
   to the clipboard without showing it, with "Copied" feedback. Same permission rule as Display
   (it uses the same value:display call).
6. **Generate asks before replacing a value.** When the value field is not empty — typed, or, when
   editing an existing Credential, a stored value exists (it counts as non-empty even though the
   field shows nothing) — clicking Generate first asks "Replace the current value with a
   generated one?" (confirm / cancel, the same confirmation dialog as delete). Cancel changes
   nothing.

Added the same day (bead adc-pyt.17; orchestrator decision, offered to the product owner):

7. **Hidden on Worker: adminConnect has no effect because nothing attaches a Worker.** The Worker
   form does not show the "Admin connect" checkbox and the Worker list shows no adminConnect
   badge. The stored field and the API are unchanged: a Worker still carries
   permissions.adminConnect and the UI sends the existing value back unchanged. Prompts, Models,
   Connections, GitRepositories, Endpoints and Credentials keep their "Admin connect".

## 28. Decision of 2026-12-15 — admin "act as user" toggle (supersedes anything above that conflicts)

Feature requested by the product owner on 2026-12-15, relayed by the orchestrator (beads
adc-b1y.16, adc-pyt.18). The owner's words:

> "the admin user should have an 'act as user' toggle. Admin user can switch between user
> permissions and admin permissions. Obviously users don't see this."

* *Recording note (design details chosen by the implementing agent, provisional, logged in
  `docs/owner-review/2026-12-14-orch/adc-b1y.16.md`):* the switch is enforced by the API
  server, not only by the UI: while it is on, the UI sends the request header
  `X-ADC-Act-As: user` and the server decides every authorization of that request as for a
  user. The header can only lower the role; a user's header is ignored. `GET /me` reports the
  real role plus `actingAsUser`. Commits still record the admin's subject. The UI remembers
  the choice per browser. See `02` FR-241 and UI-55.

## 29. Decisions of 2026-12-15 — Worker session viewer (supersede anything above that conflicts)

Requested by the product owner on 2026-12-15, relayed by the orchestrator (epic adc-f2v.4).

1. **Feature request, in the owner's words:** "For each Worker, there should be a popup where we
   can see all the sessions for that agent. If one is selected, it shows a read-only nicely
   formatted transcript of the agent session. There should be a 'download' option that will
   download the full jsonl session to a file on the user's computer."
2. **Who may see what, in the owner's words (decided the same day):** "anyone who can VIEW the
   Worker can see the LIST of sessions (metadata only: times, Runtime Agent/Model, Endpoint).
   Only users who can EDIT the Worker (PolicyEngine's edit decision for that Worker: admin, or
   user when adminEdit is not set) may open an individual session transcript or download the
   JSONL." The API enforces it (403 with the usual problem response); the UI shows the rows
   not clickable and no Download, with the reason, like other disabled controls.

The console only reads the runtime's session records; it does not change, continue or delete
sessions. Provisional choices made while building it: docs/owner-review/2026-12-14-orch/adc-f2v.4.md.

## 30. Decision of 2026-12-16 — Credentials are adminConnect by default (supersedes anything above that conflicts)

Requested by the product owner on 2026-12-16, in the owner's words: "make credentials
adminconnect by default if created by an administrator".

The shipped Credential kind default (Helm `defaults.credential.permissions`) becomes adminEdit
set **and adminConnect set**, so the Credential create form starts with "Admin connect" ticked
and only an admin may attach a new Credential; the admin may untick it, as with every default.
Existing Credentials keep their flags (defaults apply only at creation). With the shipped
defaults only admins create Credentials (adminEdit set makes the kind admin-only), so "created
by an administrator" is every new Credential. See `02` FR-011.

## 31. Decision of 2026-12-15/16 — Connection credentials per origin (supersedes anything above that conflicts)

Requested by the product owner on 2026-12-15 while using the MVP (bead adc-2l2.1, epic adc-2l2
"first features after the MVP"), in the owner's words: "We indeed do need credentials to be
associated with origins in the connection." Further statements of the owner on the same bead,
recorded as relayed:

* kagent already uses, and will continue to use, a credential per origin (its EgressPolicy binds
  one credential per origin and header). Per-origin credentials are the **target shape**, not an
  option: the Connection's object model is to map 1:1 onto kagent EgressPolicy destinations
  (origin → credential), so that the planned move from the agentgateway egress to kagent's
  path-based EgressPolicy (about kagent 1.2, §25.3) needs no further model change.
* It is done **right after the MVP** (the MVP was accepted on 2026-12-16), independent of
  kagent 1.2.

So each origin of a Connection has its own optional credential (the same choice of a console
Credential or a Kubernetes Secret name + key, §19.2, and the same "how it is sent" fields),
injected only on requests to that origin. This supersedes "one credential per Connection, sent on
every request to every origin" (§20.5) and the Connection line of the storage shape (§20.21).
Admin relate (§20.1) sits on each origin's credential relationship. GitRepository (one remote,
§20.6) is unchanged.

* *Recording note (design choices made by the analysis, provisional, logged in
  `docs/owner-review/2026-12-14-orch/adc-2l2.1.md`):* stored shape `spec.egress.origins[].credential`
  (absent = no credential for that origin); no Connection-level credential or default; stored
  Connections are migrated by one commit to the GitOps repo (the Connection-level credential is
  copied to every origin); the schema version stays `v1alpha1`.

## 32. Decision of 2026-12-16 — kagent is the only runtime (supersedes anything above that conflicts)

Requested by the product owner on 2026-12-16 (bead adc-dqr.6, release 0.2), in the owner's
words: "drop the illusion that this works with other agent runtimes; kagent is the only runtime
for the foreseeable future. Keep abstractions where we can, but it should make clean interfaces
easier if we are not pretending kagent is only one possible runtime."

* **kagent is the only agent runtime**, for the foreseeable future. The console is no longer
  runtime neutral (supersedes "It is runtime neutral" of §1): no second runtime is planned,
  designed or selected per installation, and no design work is done to keep one possible.
* **Abstractions stay where they help.** The console keeps its own object model and terms
  (Worker, Prompt, Model, Connection, GitRepository, Endpoint, Credential, Runtime Agent);
  nothing is renamed. The Runtime Adapter stays as the component that translates console
  objects into the kagent manifests (with agentgateway, ESO and Gateway API objects) and as the
  seam the console core is tested through; interfaces between components are kept where they
  make them cleaner, not to allow a second runtime.
* **Supplied by the platform, not bundled.** kagent, agentgateway, ArgoCD and ESO (and the
  Kubernetes cluster) are supplied by the platform the console is installed on; the console
  does not bundle or install them (as §1: "Assume kagent, agentgateway and the Kubernetes
  cluster are provided").
* **Pending:** whether the console's API, UI and object model may now name kagent things
  directly (`02` NFR-010, `08` AC-NEUT-02 and AC-NEUT-03) waits for an owner answer (bead
  adc-dqr.6, question 1); until then those requirements stay as written. *Answered 2026-12-16:
  §34 item 1.*

## 33. Decision of 2026-12-16 — only admins set or change a Kubernetes Secret reference (supersedes anything above that conflicts)

Decided by the product owner on 2026-12-16 (bead adc-0ob.6, after the release 0.1 security sweep,
`docs/owner-review/2026-12-14-orch/adc-0ob.4.md` item 1): only admins may set or change a
`secretRef` in any credential slot (Model, Connection origin credential, GitRepository, Endpoint).
Users may still create console-managed Credentials and use a `credentialRef` where their
permissions allow: a console Credential only exposes the value its creator provided.

Why: a `secretRef` names a Kubernetes Secret by name + key (§19.2). It can name **any** Secret in
the console namespace (for a Model: the runtime namespace), including the console's own Secrets
and the value Secret of an adminConnect Credential, and the egress sends that value to the host
the object points at. adminConnect cannot guard it, because a `secretRef` names no console object.

So, for a user's create or update, adding, changing or removing a `secretRef` in a credential slot
is refused with `403 secretRefAdminOnly`, naming the object and the slot, whatever the object's
flags; an admin may do it. As with the Admin relate locks (§20.1), an unchanged `secretRef` does
not block a user's other edits of an object they may edit; a Connection origin carrying one may be
renamed and its URL and rules changed (by origin, like DM-INV-12), but not removed. Deleting the
object is governed by its adminEdit alone. In the UI the "Kubernetes Secret" option of a
credential slot is disabled for users with the reason; a stored `secretRef` is shown read-only.
This supersedes "setting a `secretRef` is governed only by the container's adminEdit" (§19.2,
`05` §6, `07` IT-PE-32).

## 34. Decisions of 2026-12-16 — kagent hidden, release artefacts, platform scripts, credential destinations (supersede anything above that conflicts)

Answers of the product owner on 2026-12-16 to the questions of the release 0.2 research and of
the 0.2 implementation (beads adc-dqr.6, adc-dqr.14, adc-0ob.6, adc-eye.1), recorded in the
owner's words where they exist.

1. **The console hides kagent** (bead adc-dqr.6, question 1, answer (b); answers the pending item
   of §32). Keep the console's own objects and terms (Worker, Prompt, Model, Connection,
   GitRepository, Endpoint, Credential, Runtime Agent); nothing is renamed. The owner's
   rationale: "the prime goal of the console is to expose only the absolutely necessary
   abstractions to developers and to HIDE kagent's complexity."
   * **Console objects and the UI do not expose kagent objects** (Agent, Harness, AgentTemplate,
     ModelConfig, EgressPolicy, ...): these are fine for kagent experts but do not map to how the
     owner's developers work. When the console connects to a kagent Agent, the UI calls it a
     **Worker**.
   * **Exception: session and task.** The console adopts kagent's terminology for session and
     task, since it has no abstractions of its own for them — like kagent hides agent-substrate
     (a kagent session maps to a substrate Actor; kagent users rarely need to know).
   * **kagent-specific code is confined to the reconciler.** kagent changes very fast: code that
     depends on kagent's exact objects and interfaces is confined to a relatively small part —
     the part that reconciles console objects with the underlying runtime objects; everything
     else processes console objects as console objects.

   See `02` NFR-010, NFR-011, `05` I-6, `07` IT-API-08, IT-UI-15, `08` AC-NEUT-02, AC-NEUT-03.
2. **No published images** (bead adc-dqr.14, question 1, answer (a)). The owner does not want to
   maintain images: there are no published console, proxy or harness images and no published
   chart. The docs provide the information to build them and, where helpful, the build files
   (Dockerfiles) (`docs/install/integration/README.md` §7).
3. **API login: undecided** (bead adc-dqr.14, question 2). Whether there will be an API
   interface (a non-interactive login for agents or tools) at all is undecided; it belongs in
   Possible future development (bead adc-bqu.3). The integration guide documents today's way
   (browser OIDC sign-in by a person).
4. **Platform scripts are a worked example** (bead adc-dqr.14, question 3, answer (a)). The
   scripts in `platform/` are advertised explicitly as a worked example (also for the test
   environment); anyone adapting them has to adapt them. Everyone's production environment looks
   different, and in production all platform pieces are provided, not built by the console.
   Making the scripts configurable for contributors' development environments is a separate
   release 0.3 idea (bead adc-dqr.29).
5. **Credential destinations stay editable; admins must be aware** (bead adc-0ob.6, question
   from the implementation of §33, answer (a)). Keep as is, no feature to block it: a user who
   may edit a Model, Connection or GitRepository can still change where its credential is sent
   (Model `baseUrl`, Connection origin URL, GitRepository `url`), including a `secretRef` or an
   Admin-relate-locked credential an admin set (FR-193 unchanged). Admins setting up the
   environment must be aware of this; it is documented for admins
   (`docs/install/README.md` §2, `charts/adc/values.yaml` `defaults`). Longer term the
   credential broker means real secrets are not stored as Credentials (e.g. a high-privilege
   token in a Vault AWS plugin; calls only see least-privilege, short-lived minted tokens). In
   the owner's words: "A user intentionally trying to steal a secret is a workplace
   administration issue, not a computer-security issue."
6. **The Inbound Auth Proxy uses the GitRepository's credential for the pull-request file
   lookup** (bead adc-eye.1, `docs/owner-review/2026-12-14-orch/adc-eye.1.md` item 10), in the
   owner's words: "yes - the Inbound Auth Proxy using the GitRepository's credential for the PR
   file lookup was the design and is OK". On a filtered webhook route the proxy parses the verified body and
   queries the provider API for the pull request's changed files with that credential; kept as
   built, no host allow-list.
