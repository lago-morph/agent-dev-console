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
| **A2A** *(external)* | Agent-to-Agent protocol: an open HTTP/JSON-RPC protocol for invoking agents and exchanging messages/tasks, including streamed updates. kagent exposes its agents over A2A; the Runtime Adapter for kagent uses it to invoke Runtime Agents. Console users never interact with A2A directly. |
| **admin** | One of the two security roles. An admin has every right a user has, plus: creating resources of kinds that default to adminEdit (Model, Connection, GitRepository, Credential); editing/deleting adminEdit resources; attaching adminConnect resources; editing/removing associations protected by adminRelate; seeing values of adminEdit Credentials; and changing permission flags on any resource. |
| **adminConnect** | Per-resource permission flag. When set, users can see the resource but only an admin can attach (connect) it to a Worker (or, for a Credential, bind it to another resource). Example: users may attach the Models `haiku-low`/`haiku-high`, while the `fable` Model is adminConnect. Only admins can change the flag. |
| **adminEdit** | Per-resource permission flag (formerly "read only"). When set, users can see the resource but only an admin can edit or delete it. Default **set** for Model, Connection (incl. GitRepository) and Credential; default **unset** for Worker and Prompt. On a Credential it additionally means only an admin can see the secret value. Only admins can change the flag. |
| **adminRelate** | Per-resource permission flag. When set, any *existing* association between this resource and another resource (e.g., a Prompt attached to a Worker) is visible to users but can only be edited or removed by an admin. An association is protected if **either** endpoint has adminRelate set (see `02-spec.md`). Only admins can change the flag. |
| **agentgateway** *(external)* | An open-source gateway for agent traffic. In the MVP an agentgateway instance supplements kagent for egress features kagent's own egress policy lacks (path-level filtering, several Connections to one origin with different credentials per path, credential injection) and terminates inbound traffic (webhooks). Provided by the platform, not built by the console team. |
| **Alertmanager** *(external)* | Prometheus alert-routing component. Included as part of the Observability Connector template (read access). |
| **ArgoCD** *(external)* | GitOps continuous-delivery controller for Kubernetes. It automatically syncs the manifests in the GitOps repo into the cluster. |
| **ArgoCD sync** | The act (and resulting state) of ArgoCD applying the GitOps repo's current commit to the cluster. The console surfaces sync state (e.g., OutOfSync, Synced, Progressing, Degraded) as part of each object's status. |
| **Association** | A directed reference from one console object to another, e.g., Worker → Prompt, Worker → Model, Worker → Connection, Worker → GitRepository, Model → Credential, Connection → Credential. Synonym: **Relationship**. Creating an association is "connecting"; editing or removing an existing one is "relate-edit". |
| **async** | Invocation mode in which the caller submits a request, immediately receives a task/invocation ID, and retrieves the result later (polling or viewing it in the console). Webhook-triggered invocations are async. |
| **Audit log** | Append-only record of security-relevant actions (who, what, when, outcome), including create/update/delete, flag changes, Credential value reveals, invocations, denied actions. Complemented by GitOps commit history. |
| **Catalog** | See **Connector catalog**. |
| **Connection** | Console object describing a named external system that a Worker may reach (egress) and/or be triggered by (inbound webhook). Holds the egress definition (origin, allowed outbound paths and methods, Credential bindings per path) and the inbound webhook configuration. Usually created from a Connector template. Admin-only creation; adminEdit by default. Runtime counterpart: kagent egress policy plus agentgateway routes/policies. |
| **Connector** | A pre-made, parameterised **template** in the Connector catalog (e.g., "Git provider — r/w git on own branch", "Container registry — read-only"). A Connector is not deployed; instantiating it produces a **Connection** (or GitRepository). Connector = template; Connection = instance. |
| **Connector catalog** | The set of Connector templates shipped with the console (Git provider, CI/CD, Kubernetes cluster, Issues, Observability, Elasticsearch, SonarQube, Nexus, Container registry, Cloud provider). |
| **Credential** | Console object that *references* a secret value held in a secret provider via secret/ESO. Kinds of value include inference API keys, Connection credentials (tokens, API keys, basic auth) and webhook shared secrets. The value is never stored in git. Admin-only creation; adminEdit by default; with adminEdit set only admins can see the value. An admin may create a Credential with adminEdit and adminRelate unset so that a developer can manage it. |
| **Credential binding** | Part of a Connection's egress definition: which Credential is injected for which path/method rule and how (e.g., as a bearer token header). Allows several Connections to the same origin with different Credentials for different paths. |
| **Deny-by-default** | Security posture: a Runtime Agent can reach no external destination except its Models' inference endpoints and the origins/paths/methods explicitly allowed by its Worker's Connections and GitRepositories. |
| **Egress** | Outbound network traffic from a Runtime Agent to an external system. Controlled by Connections (origin, allowed paths/methods, Credential injection). |
| **ESO (External Secrets Operator)** *(external)* | Kubernetes operator that synchronises secrets from an external secret provider into Kubernetes Secrets, based on ExternalSecret manifests. Manages the connection to the secret provider. |
| **ExternalSecret** *(external)* | ESO custom resource that declares which secret-provider entry should be materialised as which Kubernetes Secret. Safe to store in git because it contains only references. |
| **Gateway token** | A random per-Runtime-Agent secret, generated by the Runtime Adapter and stored via secret/ESO, that the runtime injects into the agent's egress requests so the egress gateway can tell which Runtime Agent is calling and allow only the Connections attached to its Worker. Never visible to the agent, never in git. See `06-runtime-mapping.md` §2.4. |
| **GitOps repo** | The git repository that holds the declarative Kubernetes manifests for all console-managed objects. Every console change produces a commit whose message includes the acting user's identity (IdP subject). ArgoCD syncs it into the cluster. Never contains secret values. |
| **GitRepository** | First-class console object *derived from* Connection (a Connection specialisation) for a git remote. Adds an access mode (read-only API, read-only git, or read/write git on the Worker's own branch `kagent/<worker-name>/...`) and additional actions, e.g., system-prompt instructions to obtain an up-to-date clone (MVP). Admin-only creation; adminEdit by default. |
| **Helm values file** | The configuration file of the console's Helm release. Holds non-secret configuration (target cluster endpoint, GitOps repo URL, endpoint URLs, default Webhook ID, ingress, telemetry endpoints, role mapping). Secrets referenced by it are created separately via secret/ESO. |
| **IdP subject** | The stable user identifier issued by the identity provider for an authenticated person. Recorded in audit entries and GitOps commit messages. |
| **Ingress** | Inbound network traffic into the platform (console UI/API, webhooks, invocations). Dev: Cloudflare tunnel → kind cluster on a home machine. MVP: cloud API gateway (AWS API Gateway) → agentgateway on an EC2 instance running kind. |
| **Inline text** | A literal text segment placed directly in a Worker's system-prompt chain, as an alternative to referencing a Prompt. Belongs to the Worker. |
| **Invocation** | A single request to a Runtime Agent and its result. Performed in one of the invocation modes: sync, async or sync-streaming. |
| **Invocation mode** | How a Worker's Runtime Agents are invoked: **sync**, **async** or **sync-streaming**. Configured on the Worker ("Concurrency / invocation mode"). |
| **kagent** *(external)* | Kubernetes-native agent runtime. The initial and MVP-only runtime targeted by the console. Provided by the platform. |
| **Loki** *(external)* | Log aggregation system. Destination for logs from the console, Runtime Agents and agentgateway. |
| **Model** | Console object describing an inference endpoint + model id + settings (reasoning level, token limit) + inference Credential. Created by admins (not fixed by the product). adminEdit by default. Examples: `haiku-low`, `haiku-high`, `fable` (adminConnect). |
| **Observability signals** | Logs, metrics and traces emitted by the console, Runtime Agents and agentgateway, correlated by trace context. Logs → Loki, metrics → Thanos, traces → Tempo, collected (in dev) by a single OpenTelemetry Collector. |
| **OTel (OpenTelemetry)** *(external)* | Vendor-neutral standard and tooling for telemetry. The OpenTelemetry Collector receives and forwards the console's observability signals; W3C trace context is used for correlation. |
| **Permission flags** | The three per-resource flags adminEdit, adminConnect, adminRelate. Only admins can change them. Shown as checkboxes ("Admin edit", "Admin connect", "Admin relate") next to the Save button; greyed out (but showing current state) for users. |
| **Prompt** | First-class reusable prompt text. Worker system prompts are built by chaining Prompts (and inline text) in order. Any user may create Prompts; all flags unset by default. |
| **Prompt chain** | The ordered list of Prompt references and inline-text segments that, concatenated, form a Worker's system prompt. |
| **Relationship** | Synonym for **Association**. |
| **relate-edit** | Editing or removing an existing association (e.g., removing a Prompt from a Worker's chain). Restricted to admins when either endpoint has adminRelate set. |
| **Runtime Adapter** | Console component that translates console objects (Worker, Model, Connection, GitRepository, Prompt, Credential) into runtime-specific objects and maps runtime status back. Makes the console runtime neutral. MVP adapter: kagent (+ agentgateway). |
| **Runtime Agent** | The deployed, invocable agent produced for one (Worker, Model) pair. One Runtime Agent per Model selected on a Worker, named `<worker-name>-<model-name>`. A Worker with no Models has no Runtime Agents. |
| **Runtime neutrality** | Design principle: users manipulate only console-owned objects; nothing runtime-specific leaks into the console's object model or UI. |
| **secret/ESO** | Generic term for where secret values live: a secret provider (a Kubernetes Secret never saved to git, or an external secret store) whose connection is managed by ESO. Documentation never names a specific provider. |
| **Shared secret (webhook)** | A secret generated by the console for a Connection's inbound webhook and stored as a Credential. The external system uses it to authenticate webhook requests. |
| **sync** | Invocation mode in which the caller waits for the Runtime Agent's complete answer in a single response. |
| **sync-streaming** | Invocation mode in which the caller holds a connection open and receives the answer incrementally, including streamed "thinking"/progress events, until completion. |
| **Thanos** *(external)* | Prometheus-compatible long-term metrics store, written to via Prometheus remote write. Destination for metrics. |
| **Tempo** *(external)* | Distributed tracing backend. Destination for traces. |
| **user** | One of the two security roles: any authenticated person. Can see all resources (but not values of adminEdit Credentials), create Workers and Prompts, edit resources without adminEdit, attach resources without adminConnect, and edit associations not protected by adminRelate. Personas: developer, product owner (PO). |
| **Webhook** | The inbound part of a Connection: lets an external system trigger a Worker. Not a separate object. Fields: Webhook ID, URL to the configuration on the other end (optional), shared secret (Credential). MVP authentication: shared secret only. |
| **Webhook ID** | Identifier in the webhook URL that selects the target. Either the Worker (agent) name or a value set in the Helm values file (default Webhook ID; in the kagent quickstart a single admin ID used for everything). |
| **Worker** | Console object defining an agent: name, system prompt (Prompt chain), Connections, GitRepositories, Models (zero or more) and invocation mode. Fans out into one Runtime Agent per selected Model. Any user may create Workers; all flags unset by default. |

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
| Bitbucket (r/o git, r/w git on branch) | **GitRepository** from the Git provider Connector | MVP target is GitHub. |
| Jira | **Connection** from the Issues Connector | MVP target is GitHub Issues. |
| Jenkins | **Connection** from the CI/CD Connector | MVP target is GitHub Actions. |
| luna-low / luna-high | **Model** `haiku-low` / `haiku-high` | Claude Haiku (`claude-haiku-5-5`). |
| astra | **Model** `fable` | Claude Fable (`claude-fable-5-2`); adminConnect example. |
| terra-medium | **Model** `sonnet-medium` *(assumption, to confirm)* | Claude Sonnet (`claude-sonnet-5-5`). |
| sol-medium | **Model** `opus-medium` *(assumption, to confirm)* | Claude Opus (`claude-opus-5-5`). |
