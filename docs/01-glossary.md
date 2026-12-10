# 01 — Glossary

This glossary defines every term used across the developer-console documentation.
It is consistent with `00-inputs.md`, which is authoritative. Console terms (Worker,
Model, Connection, GitRepository, Prompt, Credential, admin, user, adminEdit,
adminConnect, adminRelate) are canonical and are always written exactly as shown.
Secret providers are never named individually; the generic term is **secret/ESO**.

Terms are listed alphabetically (case-insensitive). Terms marked *(external)* belong to
third-party products and are described only as far as the console needs them.

## Terms

| Term | Definition |
|---|---|
| **A2A** *(external)* | Agent-to-Agent protocol: an open HTTP/JSON-RPC protocol for invoking agents and exchanging messages/tasks, including streamed updates. kagent exposes its agents over A2A; callers reach them through the Inbound Auth Proxy and agentgateway. The console does not invoke agents and never speaks A2A to them. |
| **Adaptive thinking / effort** *(external)* | Anthropic API features for steering Claude's reasoning: adaptive thinking lets the model decide how much to think, and `output_config.effort` sets the effort level (`low`, `medium`, `high`; `max` proposed — verify availability). A Model's reasoning level maps to these (`00-inputs.md` §13.3); how kagent sets the field is a design/spike item. |
| **admin** | One of the two security roles. An admin has every right a user has, plus: creating resources of kinds that default to adminEdit (Model, Connection, GitRepository, Credential); editing/deleting adminEdit resources; attaching adminConnect resources; changing the contained lists of a containing object that has adminRelate set; seeing values of adminEdit Credentials; setting a Worker's harness override (proposed); and changing permission flags on any resource. |
| **adminConnect** | Per-resource permission flag. When set, users can see the resource but only an admin can attach (connect) it to a Worker (or, for a Credential, bind it to another resource). Example: users may attach the Models `haiku-low`/`haiku-high`, while the `fable` Model is adminConnect. Only admins can change the flag. |
| **adminEdit** | Per-resource permission flag (formerly "read only"). When set, users can see the resource but only an admin can edit or delete it. Default **set** for Model, Connection (incl. GitRepository) and Credential; default **unset** for Worker and Prompt. On a Credential it additionally means only an admin can see the secret value. Only admins can change the flag. |
| **adminRelate** | Per-resource permission flag, owned by the **containing object** of a Contains relation (`00-inputs.md` §13.5). When set on a containing object, its contained lists (e.g., a Worker's Prompt chain, Model list, Connection list and GitRepository list; a Connection's Credential bindings; a Model's or GitRepository's Credential) are visible to users but can only be changed (add, remove, replace, reorder, change association attributes) by an admin. For a Worker's Prompt chain this covers the chain composition including inline-text items; editing the content of an existing inline-text item is governed by the Worker's adminEdit (see **Inline text**). The contained object's adminRelate does not govern the association; on a kind that contains nothing (Prompt, Credential) the flag has no effect (follows from `00-inputs.md` §13.5; the UI shows the checkbox disabled with a hint). Only admins can change the flag. See `02-spec.md` FR-017. |
| **agentgateway** *(external)* | An open-source gateway for agent traffic. In the MVP an agentgateway instance supplements kagent for egress features kagent's own egress policy lacks (path-level filtering, several Connections to one origin with different credentials per path, credential injection) and routes inbound calls, forwarded by the Inbound Auth Proxy, to Runtime Agents. Provided by the platform, not built by the console team. |
| **Alertmanager** *(external)* | Prometheus alert-routing component. Included as part of the Observability Connector template (read access). |
| **ArgoCD** *(external)* | GitOps continuous-delivery controller for Kubernetes. It automatically syncs the manifests in the GitOps repo into the cluster. |
| **ArgoCD sync** | The act (and resulting state) of ArgoCD applying the GitOps repo's current commit to the cluster. The console surfaces sync state (e.g., OutOfSync, Synced, Progressing, Degraded) as part of each object's status. |
| **Association** | A **Contains relation** from a containing object to a contained object: Worker → Prompt (chain), Worker → Model, Worker → Connection, Worker → GitRepository, Model → Credential, Connection → Credential (bindings), GitRepository → Credential. Synonym: **Relationship**. Creating an association is "connecting" (governed by the contained object's adminConnect); any change to the contained list is "relate-edit" (governed by the containing object's adminRelate). |
| **async** | Invocation mode in which the caller submits a request, immediately receives a task ID, and retrieves the result later from the runtime (through the Inbound Auth Proxy). Webhook-triggered calls are async. The console does not show results. |
| **Audit log** | Append-only record of security-relevant console actions (who, what, when, outcome), including create/update/delete, flag changes, Credential value reveals and writes, denied actions. Complemented by GitOps commit history. Agent calls and webhooks are not console actions; they are logged by the Inbound Auth Proxy. |
| **Catalog** | See **Connector catalog**. |
| **Connection** | Console object describing a named external system that a Worker may reach (egress) and/or be triggered by (inbound webhook). Holds the egress definition (origin, allowed outbound paths and methods, Credential bindings per path) and the inbound webhook configuration (set up in the console; requests verified by the Inbound Auth Proxy). Contains its Credential bindings. Usually created from a Connector template. Admin-only creation; adminEdit by default. Runtime counterpart: kagent egress policy plus agentgateway routes/policies. |
| **Connector** | A pre-made, parameterised **template** in the Connector catalog (e.g., "Git provider — r/w git on own branch", "Container registry — read-only"). A Connector is not deployed; instantiating it produces a **Connection** (or GitRepository). Connector = template; Connection = instance. |
| **Connector catalog** | The set of Connector templates shipped with the console (Git provider, CI/CD, Kubernetes cluster, Issues, Observability, Elasticsearch, SonarQube, Nexus, Container registry, Cloud provider). |
| **Containing object** | The object that owns a Contains relation and its adminRelate flag (Worker, Connection, Model, GitRepository). See **Contains relation**. |
| **Contains relation** | The semantics of every association (`00-inputs.md` §13.5): one object (the **containing object**) contains a list of references to others. Worker contains its Prompt chain, Model list, Connection list and GitRepository list; Connection contains its Credential bindings; Model contains its Credential reference; GitRepository contains its Credential. The containing object's adminRelate governs changes; the contained object's adminConnect governs adding it. |
| **Credential** | Console object that *references* a secret value held in a secret provider via secret/ESO. Kinds of value include inference API keys, Connection credentials (tokens, API keys, basic auth) and webhook shared secrets. The console reads and writes values — including entries that already exist in the provider (reference existing and/or write new) — via ESO (PushSecret for writes, ExternalSecret for reads; mechanics to be revisited). The value is never stored in git. Admin-only creation; adminEdit by default; with adminEdit set only admins can see the value. An admin may create a Credential with adminEdit and adminRelate unset (inputs §3; adminRelate has no effect on a Credential under §13.5) so that a developer can manage it. |
| **Credential binding** | Part of a Connection's egress definition: which Credential is injected for which path/method rule and how (e.g., as a bearer token header). Allows several Connections to the same origin with different Credentials for different paths. |
| **Default AgentTemplate** | The platform/admin-configured template from which Runtime Agents are created (kagent AgentTemplate counterpart). May preset MCP tools and Skills (`00-inputs.md` §13.2); these are not editable in the console. Console-managed MCP servers and Skills remain "not yet". |
| **Deny-by-default** | Security posture: a Runtime Agent can reach no external destination except its Models' inference endpoints and the origins/paths/methods explicitly allowed by its Worker's Connections and GitRepositories. |
| **Egress** | Outbound network traffic from a Runtime Agent to an external system. Controlled by Connections (origin, allowed paths/methods, Credential injection). |
| **Endpoint URL** | The URL at which a Runtime Agent is called: `<base-url>/<worker-name>-<model-name>`, with separate base URLs for **internal** and **external** callers configured in the Helm values (internal mandatory; external optional, since external agent access may be disabled — `02-spec.md` FR-141). Example: base `https://api.example.com/agent`, Worker `review`, Model `haiku-low` → `https://api.example.com/agent/review-haiku-low`. Displayed by the console. |
| **ESO (External Secrets Operator)** *(external)* | Kubernetes operator that synchronises secrets from an external secret provider into Kubernetes Secrets, based on ExternalSecret manifests. Manages the connection to the secret provider. |
| **ExternalSecret** *(external)* | ESO custom resource that declares which secret-provider entry should be materialised as which Kubernetes Secret. Safe to store in git because it contains only references. |
| **Gateway token** | A random per-Runtime-Agent secret, generated by the Runtime Adapter and stored via secret/ESO, that the runtime injects into the agent's egress requests so the egress gateway can tell which Runtime Agent is calling and allow only the Connections attached to its Worker. Never visible to the agent, never in git. See `06-runtime-mapping.md` §2.4. |
| **GitOps repo** | The git repository that holds the declarative Kubernetes manifests for all console-managed objects (in the MVP, ConfigMaps; see **Storage Backend**). Every console change produces a commit whose message includes the acting user's identity (IdP subject). ArgoCD syncs it into the cluster. Never contains secret values. |
| **GitRepository** | First-class console object *derived from* Connection (a Connection specialisation) for a git remote. Adds an access mode (read-only API, read-only git, or read/write git — by convention on the Worker's own branch `kagent/<worker-name>/...`, communicated in the agent's generated instructions and not enforced by the console) and additional actions, e.g., system-prompt instructions to obtain an up-to-date clone (MVP). For read/write, the console reminds the admin to set branch protection and/or scope the token. Contains its Credential. Admin-only creation; adminEdit by default. |
| **Harness** | The agent execution environment (image + loop) a Runtime Agent runs in. Default: the multi-provider **kagent harness**. The **Claude** and **Codex** harnesses are used only for agents needing provider-specific features (admin-selectable override, proposed). Assumed to provide `curl` and `git` (fallbacks: preparation step before the golden image, or an added image layer). |
| **Helm values file** | The configuration file of the console's Helm release. Holds non-secret configuration (target cluster endpoint, GitOps repo URL, internal and (optional) external Endpoint URL base URLs, default Webhook ID, ingress, telemetry endpoints, role mapping, default harness/AgentTemplate settings). Secrets referenced by it are created separately via secret/ESO. |
| **IdP subject** | The stable user identifier issued by the identity provider for an authenticated person. Recorded in audit entries and GitOps commit messages. |
| **Inbound Auth Proxy** | The component that receives all calls into agents (agent endpoint calls and webhooks), authenticates them — including webhook shared-secret verification — and forwards them to agentgateway, which routes to the Runtime Agent (`00-inputs.md` §13.6). Not part of the console UI/API; configured from console objects. Who builds and operates it is open (proposed: shipped by the console project as a separate deployable). |
| **Ingress** | Inbound network traffic into the platform: console UI/API, and agent calls and webhooks, which go through the Inbound Auth Proxy to agentgateway. Dev: Cloudflare tunnel → kind cluster on a home machine. MVP: cloud API gateway (AWS API Gateway) → agentgateway on an EC2 instance running kind. Gateway names: the public edge Gateway is `adc-edge` (in front of the Inbound Auth Proxy); the Gateway behind the proxy, routing to kagent A2A, is `adc-ingress` (`04-detailed-design.md` D-Q-27). |
| **Inline text** | A literal text segment placed directly in a Worker's system-prompt chain, as an alternative to referencing a Prompt. Belongs to (is contained in) the Worker's spec: editing its content is governed by the Worker's adminEdit; adding, removing or moving it (chain composition) by the Worker's adminRelate (`02-spec.md` FR-018). |
| **Invocation** | A single request to a Runtime Agent and its result, made by a caller **outside the console** at the agent's Endpoint URL, through the Inbound Auth Proxy → agentgateway → Runtime Agent, in one of the invocation modes. The console does not invoke agents and keeps no invocation history (`00-inputs.md` §13.6). |
| **Invocation mode** | How a Worker's Runtime Agents respond to calls: **sync**, **async** or **sync-streaming**. Configured on the Worker ("Concurrency / invocation mode") as runtime configuration honored by the runtime / Inbound Auth Proxy; the console itself does not invoke. |
| **kagent** *(external)* | Kubernetes-native agent runtime. The initial and MVP-only runtime targeted by the console. Provided by the platform. |
| **Loki** *(external)* | Log aggregation system. Destination for logs from the console, Runtime Agents and agentgateway. |
| **Model** | Console object describing an inference endpoint + model id + settings (reasoning level, token limit) + inference Credential. The reasoning level is applied, for Claude models, as adaptive thinking + effort (see **Adaptive thinking / effort**). Contains its Credential reference. Created by admins (not fixed by the product). adminEdit by default. Examples: `haiku-low`, `haiku-high`, `fable` (adminConnect). |
| **Observability signals** | Logs, metrics and traces emitted by the console, Runtime Agents and agentgateway, correlated by trace context. Logs → Loki, metrics → Thanos, traces → Tempo, collected (in dev) by a single OpenTelemetry Collector. |
| **OTel (OpenTelemetry)** *(external)* | Vendor-neutral standard and tooling for telemetry. The OpenTelemetry Collector receives and forwards the console's observability signals; W3C trace context is used for correlation. |
| **Permission flags** | The three per-resource flags adminEdit, adminConnect, adminRelate. Only admins can change them. Shown as checkboxes ("Admin edit", "Admin connect", "Admin relate") next to the Save button; greyed out (but showing current state) for users. |
| **Prompt** | First-class reusable prompt text. Worker system prompts are built by chaining Prompts (and inline text) in order. Any user may create Prompts; all flags unset by default. |
| **Prompt chain** | The ordered list of Prompt references and inline-text segments that, concatenated, form a Worker's system prompt. |
| **relate-edit** | Any change to a containing object's contained list (add, remove, replace, reorder, change attributes), e.g., removing a Prompt from a Worker's chain. Restricted to admins when the **containing** object has adminRelate set. |
| **Relationship** | Synonym for **Association**. |
| **Runtime Adapter** | Console component that translates console objects (Worker, Model, Connection, GitRepository, Prompt, Credential) into runtime-specific objects and maps runtime status back. Makes the console runtime neutral. MVP adapter: kagent (+ agentgateway). |
| **Runtime Agent** | The deployed agent produced for one (Worker, Model) pair. One Runtime Agent per Model selected on a Worker, named `<worker-name>-<model-name>` and reachable at its internal and external Endpoint URL. A Worker with no Models has no Runtime Agents. |
| **Runtime neutrality** | Design principle: users manipulate only console-owned objects; nothing runtime-specific leaks into the console's object model or UI. |
| **secret/ESO** | Generic term for where secret values live: a secret provider (a Kubernetes Secret never saved to git, or an external secret store) whose connection is managed by ESO. Documentation never names a specific provider. |
| **Shared secret (webhook)** | A secret generated by the console for a Connection's inbound webhook and stored as a Credential. The external system uses it to authenticate webhook requests; the Inbound Auth Proxy verifies it. |
| **Storage Backend** | The modular persistence interface for console objects (`00-inputs.md` §13.11). MVP: ConfigMaps in the GitOps repo with the console kind in an annotation. Later: CRDs, or kro / Crossplane compositions that produce the kagent and agentgateway objects — without changing the console object model. |
| **sync** | Invocation mode in which the caller waits for the Runtime Agent's complete answer in a single response. |
| **sync-streaming** | Invocation mode in which the caller holds a connection open and receives the answer incrementally, including streamed "thinking"/progress events, until completion. Served by the runtime through the Inbound Auth Proxy, not by the console. |
| **Tempo** *(external)* | Distributed tracing backend. Destination for traces. |
| **Thanos** *(external)* | Prometheus-compatible long-term metrics store, written to via Prometheus remote write. Destination for metrics. |
| **user** | One of the two security roles: any authenticated person. Can see all resources (but not values of adminEdit Credentials) and Endpoint URLs, create Workers and Prompts, edit resources without adminEdit, attach resources without adminConnect, and change the contained lists of objects without adminRelate. Personas: developer, product owner (PO). |
| **Webhook** | The inbound part of a Connection: lets an external system trigger a Worker. Not a separate object. Fields: Webhook ID, URL to the configuration on the other end (optional), shared secret (Credential); configured in the console. Requests are received and verified by the Inbound Auth Proxy (unknown ID → 404, bad signature → 401), not by the console. MVP authentication: shared secret only. |
| **Webhook ID** | Identifier in the webhook URL that selects the target. Either the Worker (agent) name or a value set in the Helm values file (default Webhook ID; in the kagent quickstart a single admin ID used for everything). |
| **Worker** | Console object defining an agent: name, system prompt (Prompt chain), Connections, GitRepositories, Models (zero or more), invocation mode and harness (kagent default). Contains its Prompt chain, Model list, Connection list and GitRepository list. Fans out into one Runtime Agent per selected Model. Any user may create Workers; all flags unset by default. |

## Deprecated / historical terms

The handwritten notes predate the console object model. Their terms map as follows; use
only the current terms in new documents.

| Old term (notes) | Current term | Notes |
|---|---|---|
| Agent | **Worker** (definition) / **Runtime Agent** (deployed per Model) | kagent `Agent` is the runtime counterpart of a Runtime Agent. |
| AgentGroup | **Worker** | A Worker groups the Runtime Agents for its Models. |
| ModelConfig; "Models (4 choices)" | **Model** | Models are created by admins, not a fixed list of four. |
| EgressPolicy | **Connection** (egress part) | Runtime counterpart: kagent egress policy + agentgateway routes/policies. |
| Destination | **Connection** | |
| Int/ext | **Connection** inbound (webhook) / outbound (egress) | |
| Webhook (as an object) | **Webhook** part of a **Connection** | Not a separate object. |
| Shared secret | **Credential** (webhook shared secret) | Generated by the console. |
| Credentials (named providers) | **Credential** stored via **secret/ESO** | Never name the provider. |
| Shared Prompt(s) | **Prompt** | |
| System Prompt (can chain existing) | **Prompt chain** on a Worker | |
| read-only | **adminEdit** | |
| priv | **admin** | |
| unpriv | **user** | |
| logged in | **user** | Any authenticated person. |
| "edit can only add" (models) | *(dropped)* | "Edit is edit." |
| Invocation / chat panel; Activity/Invocations; invocation history (earlier drafts) | *(withdrawn 2026-12-10)* | The console does not invoke agents or keep history; see **Endpoint URL**, **Inbound Auth Proxy** (`00-inputs.md` §13.6). |
| Webhook processor (earlier drafts) | **Inbound Auth Proxy** | Webhook verification is done by the proxy, not the console. |
| adminRelate "either endpoint" rule (earlier drafts) | *(withdrawn 2026-12-10)* | Replaced by the **Contains relation** rule (`00-inputs.md` §13.5). |
| Reasoning "stored but not applied" (earlier drafts) | *(withdrawn 2026-12-10)* | Reasoning is applied via **Adaptive thinking / effort**. |
| Bitbucket (r/o git, r/w git on branch) | **GitRepository** from the Git provider Connector | MVP target is GitHub. |
| Jira | **Connection** from the Issues Connector | MVP target is GitHub Issues. |
| Jenkins | **Connection** from the CI/CD Connector | MVP target is GitHub Actions. |
| luna-low / luna-high | **Model** `haiku-low` / `haiku-high` | Claude Haiku (`claude-haiku-5-5`). |
| astra | **Model** `fable` | Claude Fable (`claude-fable-5-2`); adminConnect example. |
| terra-medium | **Model** `sonnet-medium` *(assumption, to confirm)* | Claude Sonnet (`claude-sonnet-5-5`). |
| sol-medium | **Model** `opus-medium` *(assumption, to confirm)* | Claude Opus (`claude-opus-5-5`). |
