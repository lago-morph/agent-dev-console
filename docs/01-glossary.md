# 01 — Glossary

Definitions of the terms used across the developer-console documentation. Requirements, design
and decisions are in `02-spec.md` and the design documents, not here. Console terms (Worker,
Model, Connection, Endpoint, GitRepository, Prompt, Credential, admin, user, adminEdit,
adminConnect, adminRelate) are written exactly as shown. Secret providers are never named
individually; the generic term is **secret/ESO**.

Terms are listed alphabetically (case-insensitive). Terms marked *(external)* belong to
third-party products and are described only as far as the console needs them.

## Terms

| Term | Definition |
|---|---|
| **A2A** *(external)* | Agent-to-Agent protocol, version 1.0: a JSON-RPC-over-HTTP protocol for sending messages to agents and managing the resulting tasks (`SendMessage`, `SendStreamingMessage`, `GetTask`, `CancelTask`, push-notification configs; header `A2A-Version: 1.0`). kagent serves its agents over it. |
| **admin** | The security role with every right of a user plus the rights reserved to admins by the permission flags. See `02-spec.md` §4.2, §5. |
| **adminConnect** | Permission flag that reserves attaching the resource to another object (e.g., a Model to a Worker) to admins. See `02-spec.md` FR-015. |
| **adminEdit** | Permission flag that reserves editing and deleting the resource to admins; on a Credential it also reserves seeing the value to admins. See `02-spec.md` FR-014, FR-016. |
| **adminRelate** | Permission flag on a single relationship (not on an object) that reserves changing or removing that relationship to admins: each Worker prompt chain entry and Model, Connection, GitRepository and Endpoint reference, and the credential relationship of a Model, Connection, GitRepository or Endpoint, where it locks only the credential and how it is sent. Locked prompt chain entries can still be reordered. Shown in the UI as "Admin relate". See `02-spec.md` FR-017, FR-018, FR-193 (rewritten 2026-12-12 r8, `00` §20.1, §20.17). |
| **agentgateway** *(external)* | An open-source gateway for agent traffic, provided by the platform; it carries Runtime Agents' egress and the inbound calls passed on by the Inbound Auth Proxy. See `06-runtime-mapping.md` §2, §6. |
| **Alertmanager** *(external)* | The Prometheus alert-routing component. |
| **ArgoCD** *(external)* | A GitOps continuous-delivery controller that syncs a git repository's manifests into a Kubernetes cluster. |
| **ArgoCD sync** | ArgoCD applying the GitOps repo's current commit to the cluster. The console does not monitor it (`00` §19.5, A-28). |
| **Association** | A Contains relation between two console objects. Synonym: **Relationship**. |
| **async** | Invocation mode in which the caller receives a task at once and obtains the result later. See **Invocation**. |
| **Bedrock** *(external)* | Amazon Bedrock, one of the three Model providers; post-MVP (`00` §21.7). |
| **Claude** | The **Anthropic** Model provider (and its models). |
| **Clone root** | The directory inside a Runtime Agent's sandbox, set in the Helm values file, into which GitRepositories are cloned, one subdirectory per GitRepository console name (`00` §20.9). See `02-spec.md` FR-215. |
| **Codex** | The **OpenAI** Model provider (and its models); post-MVP (`00` §21.8). |
| **Connection** | Console object describing an external system that Workers may call — **outbound only**: one or more named HTTPS origins, optional egress rules per origin, and per origin at most one credential, injected only on requests to that origin (*changed 2026-12-16, `00` §31; was "at most one credential, injected on every request to every origin"*). See `02-spec.md` FR-090–FR-094 (`00` §20.4, §20.5, §31). |
| **Console namespace** | The one Kubernetes namespace that holds everything of the installation except the runtime objects: console-object ConfigMaps, console components, the Inbound Auth Proxy, agentgateway objects and the Secrets of console Credentials (`00` §19.5). It is the namespace the Helm release is installed into (`00` §19.6). |
| **Containing object** | The object in a Contains relation that holds the references; each reference carries its own adminRelate flag (`00` §20.1). |
| **Contains relation** | The relation in which one object (e.g., a Worker) holds a list of references to other objects (e.g., its Prompt chain). See `02-spec.md` FR-017. |
| **Credential** | Console object for a secret value (API key, token, shared secret, …) held in secret/ESO, whose lifecycle the console controls. Wherever a credential is needed, it is specified either as a Credential or as a **Kubernetes Secret reference**. |
| **Credential binding** | The part of a Connection origin that names that origin's credential (Credential or Kubernetes Secret reference) and how it is injected (header or query, name, format); it applies to every request to that origin. Optional per origin; a Connection has no credential binding of its own (*changed 2026-12-16, `00` §31; was the Connection's one credential, applied to every request to every origin*). Rules have no credential binding of their own (`00` §20.5). |
| **Default AgentTemplate** | The platform-configured template from which Runtime Agents are created; it may preset MCP tools and Skills. |
| **Deny-by-default** | The egress posture in which a Runtime Agent can reach only what its configuration explicitly allows. |
| **Egress** | Outbound network traffic from a Runtime Agent to an external system. HTTPS only (`00` §20.4). |
| **Egress rule** | A path prefix plus a set of HTTP methods on one origin of a Connection; it allows the prefix and anything after it. Rules have no user-visible name (only a hidden internal id). An origin without rules allows everything; an origin with rules allows only what they match. See `02-spec.md` FR-092, FR-206. |
| **Endpoint** | Console object for **inbound** calls into agents. Its type is `open` (no authentication), `webhook` (HMAC-signed per Standard Webhooks v1 or in GitHub's `X-Hub-Signature-256` format, `00` §19.6, §19.7; input-only event delivery) or `bearer-token` (token authentication); its `internal` and `external` flags say on which sides it is exposed, and with neither set it is **disabled**. See `02-spec.md` §4.16. |
| **Endpoint subscription** | An entry in a Worker's list of Endpoints through which its Runtime Agents can be called. |
| **Endpoint URL** | The URL at which one Runtime Agent is called through one Endpoint on one side: `<base-url>/<endpoint-name>/<runtime-agent-id>`. See `02-spec.md` FR-175. |
| **ESO (External Secrets Operator)** *(external)* | A Kubernetes operator that synchronises secrets between an external secret provider and Kubernetes Secrets. It is the console's only interface to the secret provider: the console never calls the provider directly (*2026-12-12 r9, `00` §21.2*; `02` FR-240). |
| **ExternalSecret** *(external)* | The ESO resource that declares which secret-provider entry is materialised as which Kubernetes Secret; it contains only references. |
| **Gateway token** | *Withdrawn 2026-12-14 (owner decision A6, `00` §25):* was a per-Runtime-Agent secret by which the egress gateway recognised the calling Runtime Agent. Connections are now isolated by per-Connection hostnames (`02-spec.md` FR-106). |
| **GitOps repo** | The git repository holding the declarative manifests of all console objects and of the runtime objects generated for them, which ArgoCD syncs into the cluster. The console reads and writes only this repo (`00` §19.5, A-28). |
| **GitRepository** | Console object for a git remote: a kind of Connection with exactly one remote URL, from which its egress is derived; the console adds instructions for obtaining an up-to-date clone into the **clone root** under the GitRepository's console name (`00` §20.6, §20.9). See `02-spec.md` §4.10. || **Harness** | The agent execution environment (container image and agent loop) in which a Runtime Agent runs. |
| **Helm values file** | The configuration file of the console's Helm release, holding all non-secret installation settings. |
| **IdP subject** | The stable identifier of an authenticated person issued by the identity provider. |
| **Inbound Auth Proxy** | The component that authenticates calls arriving at Endpoints before they are passed on to agentgateway. See `02-spec.md` FR-088, FR-185. |
| **Ingress** | Inbound network traffic into the platform, and the configuration that admits it. |
| **Inline text** | A literal text item in a Worker's Prompt chain, used instead of a Prompt reference. |
| **Invocation** (incl. invocation mode) | One call to a Runtime Agent by a caller outside the console, and its result. The **invocation mode** is how the result is delivered: **sync** (one complete response), **async** (a task now, the result later) or **sync-streaming** (the answer streamed incrementally). |
| **kagent** *(external)* | A Kubernetes-native agent runtime; the MVP runtime. |
| **Kind defaults** | The permission flags (and other settings) a new object of a kind starts with. See `02-spec.md` FR-011, FR-145. |
| **Kubernetes Secret reference** | A credential specified by Kubernetes Secret name + key; the console does not control that Secret's lifecycle. |
| **Loki** *(external)* | A log aggregation system. |
| **Model** | Console object naming an inference model of a provider (Anthropic, Bedrock or OpenAI; the MVP supports Anthropic only, `00` §21.7, §21.8) with its API endpoint, credential and **provider-specific fields**, for use by Workers. |
| **Observability signals** | The logs, metrics and traces emitted by the console, the Inbound Auth Proxy, Runtime Agents and agentgateway. |
| **Origin** (Connection origin) | A named `https://` host (and optional port) a Connection allows egress to; the name is unique within the Connection. See `02-spec.md` FR-090. |
| **OTel (OpenTelemetry)** *(external)* | A vendor-neutral standard and toolset for collecting and exporting telemetry. |
| **Permission flags** | The two per-resource flags adminEdit and adminConnect, and the per-relationship flag adminRelate (`00` §20.1). |
| **Prompt** | Console object holding reusable prompt text. |
| **Prompt chain** | The ordered list of Prompt references and inline-text items that together form a Worker's system prompt. |
| **Provider-specific fields** (model-specific fields) | The per-provider settings of a Model (e.g. `maxTokens`, `temperature`, OpenAI `reasoningEffort`) that the runtime's model configuration supports; their set is defined in the Helm chart. |
| **PushSecret** *(external)* | The ESO resource that pushes a Kubernetes Secret's key to a secret-provider entry. The console generates one per Credential (one entry, one property) with `deletionPolicy: Delete`, so deleting it deletes the provider entry (*new 2026-12-12 r9, `00` §21.2*; `06` §3.1.1). |
| **Reasoning effort** (effort) | The OpenAI provider-specific field `reasoningEffort`, which selects how much reasoning the model applies. |
| **relate-edit** | Any change to a containing object's contained list: add, remove, replace, reorder, or change an item's attributes. |
| **Relationship** | Synonym for **Association**. |
| **Runtime Adapter** | The console component that translates console objects into the manifests of runtime objects, which the console commits to the GitOps repo. |
| **Runtime Agent** | The deployed agent for one (Worker, Model) pair, identified by `<worker-name>-<model-name>`. |
| **Runtime namespace** | The Kubernetes namespace of the Runtime Agents and their runtime objects, chosen by the installer in the Helm values (`00` §19.5). |
| **Runtime neutrality** | The principle that console objects and UI contain nothing specific to one agent runtime. |
| **secret/ESO** | Generic term for where secret values live: a secret provider whose connection is managed by ESO. |
| **Shared secret (webhook)** | The secret a webhook sender and a `webhook` Endpoint share to sign and verify requests; held in a Credential or a Kubernetes Secret reference. |
| **Spike** | A short technical investigation that establishes an unknown runtime behaviour before decisions that depend on it are made. |
| **Storage Backend** | The modular persistence interface through which the console stores its objects. |
| **sync** | Invocation mode in which the caller receives the complete answer in one response. See **Invocation**. |
| **sync-streaming** | Invocation mode in which the caller receives the answer incrementally. See **Invocation**. |
| **Tempo** *(external)* | A distributed tracing backend. |
| **Thanos** *(external)* | A Prometheus-compatible long-term metrics store. |
| **user** | The security role of every authenticated person. |
| **Worker** | Console object defining an agent: its Prompt chain, Connections, GitRepositories, Endpoint subscriptions and list of Models; it is deployed as one Runtime Agent per Model. |
