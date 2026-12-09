# Research: kagent object model (for console → kagent mapping)

Source: `git clone --depth 50 https://github.com/kagent-dev/kagent /tmp/kagent`, `main` at
commit `a7a377f2` (2026-12-09). All paths below are relative to `/tmp/kagent`.
kagent.dev web docs were **not** fetched; everything is cited from the repo
(Go API types are the source of truth per `docs/kubernetes-api.md:9-10`).

---

## 1. Versions and CRDs

| Item | Value | Evidence |
|---|---|---|
| Latest tag | `v1.1.0-alpha1` (commit b1782f68, 2026-12-07) | `git ls-remote --tags origin` |
| Latest stable tag | `v1.0.1` (2026-11-11) | same |
| Default branch | `main`; version is computed from `git describe --tags` (no fixed version string) | `Makefile:18`, `helm/kagent/Chart-template.yaml:5` (`version: ${VERSION}`) |
| API group / version | `api.kagent.dev/v1alpha3` only (single served+storage version) | `helm/kagent-crds/templates/*.yaml` (`name: v1alpha3`, `served: true`, `storage: true`) |

CRD kinds (all `api.kagent.dev/v1alpha3`, all in `helm/kagent-crds/templates/`):
`Agent`, `AgentTemplate`, `Harness`, `ModelConfig`, `ModelProviderConfig`,
`RemoteMCPServer`, `EgressPolicy`, `SandboxTemplate`.

* `Agent.spec.workspace` was added between v1.0.1 and v1.1.0-alpha1
  (`git diff v1.0.1 v1.1.0-alpha1 -- go/api/v1alpha3/agent_types.go`); `workspace_types.go`
  does not exist in v1.0.1. All other kinds already existed in v1.0.1.
* The legacy `kagent.dev` group (old `Agent` with declarative/BYO, `systemMessage`,
  `a2aConfig`, Deployment spec) is **not** in this repo; docs call it legacy
  (`docs/architecture/configuration-and-compilation.md:38-44`). No `v1alpha2` types exist under `go/api`.
* Not CRDs (stored in PostgreSQL, exposed via gRPC/A2A): Session, Sandbox, A2A
  tasks/contexts, checkpoints, ScheduledRun (`docs/architecture/README.md:11-26`,
  `proto/kagent/api/v1/scheduled_runs.proto`).
* Runtime substrate: agents run as **Substrate Actors** (kagent-dev/substrate v1.0.0),
  not Deployments/Pods per agent (`docs/architecture/README.md:5-7`,
  `docs/architecture/credential-injection.md:3`). PostgreSQL is required (`helm/README.md:92`).

---

## 2. Agent CRD (`go/api/v1alpha3/agent_types.go`)

An Agent = one template (inline or ref) + one Harness ref + optional workspace + egress refs.

```yaml
apiVersion: api.kagent.dev/v1alpha3
kind: Agent
spec:
  workspace:                 # agent_types.go:50, optional (v1.1+)
    repositories:            # workspace_types.go:17, MaxItems=1
    - url: https://...       # :27  HTTPS only, no creds/query
      ref: <sha|branch|tag>  # :35
      credentialRef: {name, key}   # :40 Secret key = full Authorization header value
  template:                  # :54 required, ExactlyOneOf inline|ref
    inline: <AgentTemplateSpec>    # :81
    ref: {name: my-template}       # :86 same namespace
  harnessRef: {name: kagent-default}   # :61 required, IMMUTABLE (CEL :59)
  egressPolicyRefs:          # :72 MaxItems=16, same namespace
  - name: ticket-api
status:
  observedGeneration, desiredRevision, latestSuccessfulRevision,   # :100-106
  workloadImage (digest), warnings[],                              # :111-117
  conditions[]: Accepted | EgressPoliciesApplied | ResolvedRefs | Compatible | Ready   # :90-94
```

Behavior lives in **AgentTemplateSpec** (`go/api/v1alpha3/agenttemplate_types.go:178-219`):

```yaml
spec:
  modelConfig: {name, namespace?, group?, kind?}  # :183 (ModelConfigReference, common_types.go)
  description: ""                                 # :185
  systemPrompt: "..."                             # :187  AtMostOneOf systemPrompt|systemPromptFrom (:177)
  systemPromptFrom: {name: <configmap>, key: <k>} # :190
  promptTemplate:                                 # :207 enables Go text/template + include()
    dataSources: [{name: <configmap>, alias: <a>}]  # :39 MaxItems=20
  outputSchema / outputSchemaFrom / outputSchemaStrict   # :196-205
  tools:                                          # :210 MaxItems=50, ExactlyOneOf mcp|subAgent
  - mcp: {server: {name, kind: RemoteMCPServer}, tools: [..], requireApproval: bool}   # :57-70
  - subAgent: {name, description, templateRef: {name}}                                # :77-85
  skills: [{name, source: {oci|git{url,commit}|bucket{s3{...}}, path}}]               # :215, :104-161
  plugins: [{source: <ArtifactSource>, skills: [..]}]                                 # :218, :167-173
```

Mapping of requested legacy concepts:

| Requested field | Current location / status |
|---|---|
| type declarative / BYO | Moved to **Harness**: exactly one of `kagent` / `codex` / `claude` / `byo` (`harness_types.go:150-159`, CEL `:142-147`). No `type` on Agent. |
| systemMessage / systemMessageFrom | Renamed `systemPrompt` / `systemPromptFrom` on AgentTemplateSpec (`agenttemplate_types.go:187-190`). |
| prompt templates | `promptTemplate.dataSources` + `{{include "alias/key"}}` (see §5). |
| modelConfig ref | `AgentTemplateSpec.modelConfig` (`:183`); required for managed harnesses, optional for BYO. |
| tools | `tools[]` (MCP via RemoteMCPServer, or shared subagent). |
| a2aConfig (agent card skills) | **NOT FOUND** as a spec field (grep `a2aConfig|A2AConfig` in `go/api`, `go/core/internal/translator`). Card is compiled by `go/core/internal/translator/agentcard.go`. |
| deployment env | `Harness.spec.env[]` literal name/value only (`harness_types.go:169`, `runtime_types.go:9-20`; secret-backed env deferred `runtime_types.go:18-19`). |
| volumes / serviceAccount / resources | **NOT FOUND** on Agent/Harness. CPU/memory are global `config.runtimeDefaults.cpu/memory` (`helm/kagent/values.yaml:226-230`); placement via `Harness.spec.substrate.workerPoolRef` (`runtime_types.go:36`). |
| image / command / args | `Harness.spec.workload` (`harness_types.go:117-131`, digest-pinned). |
| stream | `ModelConfig.spec.stream` (default true, kagent harness only) (`modelconfig_types.go:592-596`; `configuration-and-compilation.md:46-70`). |
| skills | `AgentTemplateSpec.skills` / `plugins` (OCI digest, git commit, or S3 version). |
| memory | `Harness.spec.kagent.memory {modelConfigRef (embedding), ttlDays}` (`harness_types.go:28, 91-99`); also `compaction` (`:33-87`). Needs pgvector (`config.database.vectorEnabled`, `values.yaml:178`). |
| workspace / git repo | `Agent.spec.workspace.repositories[]` max 1 (§4). |

Harness CRD (`harness_types.go:140-173`):

```yaml
kind: Harness
spec:
  kagent: {memory: {...}, compaction: {...}}   # or codex: {} | claude: {} | byo: {}  (type immutable)
  workload: {image: repo@sha256:..., command: [..], args: [..]}  # byo requires image+command
  env: [{name: X, value: "y"}]                 # MaxItems=100
  substrate:
    workerPoolRef: {name: kagent-default}
    snapshotPolicy: {location: s3://...}
```
Harness has no status (`configuration-and-compilation.md:8-9`). Helm can render
`kagent-default`, `codex-default`, `claude-default` (`values.yaml:487-507`).

---

## 3. ModelConfig (`go/api/v1alpha3/modelconfig_types.go`)

Providers enum (`:32`): `Anthropic, OpenAI, AzureOpenAI, Ollama, Gemini, GeminiVertexAI,
AnthropicVertexAI, Bedrock, SAPAICore, Foundry, Mistral`. Default `OpenAI` (`:620`).

```yaml
kind: ModelConfig            # shortName mc (:689)
spec:
  model: claude-haiku-5-5    # :585 required
  provider: Anthropic        # :622
  apiKeySecret: anthropic    # :602  same-namespace Secret name
  apiKeySecretKey: API_KEY   # :607
  # AtMostOneOf actorJwt | apiKeySecret | tokenPassthrough (:575)
  actorJwt: {audiences: [..], expirationSeconds: 900}   # :582
  tokenPassthrough: false    # :614 forward inbound A2A bearer to provider
  defaultHeaders: {}         # :617
  stream: true               # :596
  allowedNamespaces: {from: Same|All|Selector, selector: {...}}  # :590
  tls: {disableVerify: false}  # :672
  anthropic:                 # AnthropicConfig :129-193
    baseUrl: ""              # :132
    maxTokens: 0             # :136
    temperature: "" ; topP: "" ; topK: 0   # :140-148
    promptCaching: false     # :173
    cacheTTL: 5m|1h          # :192
status:
  conditions (Accepted, ResolvedRefs :27-28), observedGeneration, secretHash   # :676-684
```

* **Thinking / reasoning for Anthropic: NOT FOUND.** `AnthropicConfig` has no thinking/effort
  field. Reasoning exists only for OpenAI (`reasoningEffort` enum none..xhigh, `:269,295`) and
  for Bedrock via raw `additionalModelRequestFields` (e.g. `thinking.budget_tokens`, `:368-376`).
* **Claude harness restriction:** the Claude (Claude Code) harness accepts Anthropic provider
  options only `baseUrl` (+ default cacheTTL); any `maxTokens`/temperature/etc. is a validation
  error (`go/core/internal/translator/claude/compiler.go:197-210`). It supports providers
  Anthropic, Bedrock, AnthropicVertexAI only (`:197-287`) and requires apiKeySecret(+Key) unless actorJwt (`:212-216`, `:301`).
* kagent (ADK) harness maps `anthropic.{baseUrl,temperature,...}` (`go/core/internal/translator/adkconfig/model.go:146-175`).
* Credentials never enter the runtime: Substrate's egress gateway injects the key from the
  Secret (`docs/architecture/credential-injection.md:3-9`).
* `ModelProviderConfig` (discovery of OpenAI-compatible endpoints only, creates ModelConfigs):
  `spec.type` (must be `OpenAI`), `endpoint`, `discoveryAuth.secretRef`,
  `modelConfigTemplate.{auth, allowedNamespaces}`; status `Ready`, `modelCount`
  (`modelproviderconfig_types.go:52-142`).

---

## 4. EgressPolicy / AgentTemplate / Harness / Workspace

All four exist.

**EgressPolicy** (`go/api/v1alpha3/egresspolicy_types.go`; doc `docs/architecture/egress-policies.md`):

```yaml
kind: EgressPolicy
spec:
  destinations:                    # :22  1..64, keyed by origin
  - origin: https://api.github.com # :33  scheme+host[:port]; wildcard one leftmost label
    authentication:                # :37  requires exact origin
      header: Authorization        # :49
      prefix: "Bearer "            # :55
      secretKeyRef: {name, key}    # :60  ExactlyOneOf secretKeyRef | actorJwt (:43)
      actorJwt: {audiences: [..]}  # :63
```
* No status on EgressPolicy; Agent reports `EgressPoliciesApplied` (Applied /
  EgressPolicyNotFound / InvalidEgressPolicy / EgressGrantConflict) (`egresspolicy_types.go:95-103`, `egress-policies.md:160-172`).
* **Origin-only:** "Every path on that origin is allowed. URL paths, queries ... are rejected"
  (`egress-policies.md:45-47`). No method filtering. One credential binding per origin+header;
  conflicting Secret refs for same origin/header are a conflict (`:133-139`). → path-level
  filtering and multiple credentials per origin are **NOT FOUND** (confirms need for agentgateway).
* Credential injection replaces an existing placeholder header (client must send e.g.
  `Authorization: Bearer kagent-credential-injected`) (`egress-policies.md:115-127`).
* HTTP origins allowed for in-cluster services (`egress-policies.md:84-86`) — usable to point
  agents at an in-cluster agentgateway.
* Selected only by `Agent.spec.egressPolicyRefs` / `SandboxTemplate.spec.egressPolicyRefs`, not by
  AgentTemplate/Harness (`egress-policies.md:8-13`). Live updates without restart (`:229-231`).
  No per-policy "use" authorization; namespace is the boundary (`:266-272`).
* Inbound webhook config on EgressPolicy: **NOT FOUND**.

**AgentTemplate** / **Harness**: see §2. **SandboxTemplate** (`sandboxtemplate_types.go:24-55`):
workspace, workload.image, env, substrate, egressPolicyRefs — standalone sandboxes, not agents.

**Workspace** is not a CRD; it is `WorkspaceSpec` embedded in Agent and SandboxTemplate
(`workspace_types.go`; doc `docs/architecture/workspace-sources.md`):
* max 1 repository (`workspace_types.go:14-16`), checked out to `/data/workspace` during golden
  preparation, captured in snapshot; **no fetch at session start**; branch refs resolve only at
  preparation (`workspace-sources.md:3-11, 40-51`).
* Credential is used **only during preparation**; ongoing git fetch/push needs a separate
  EgressPolicy grant (`workspace-sources.md:112-117`).
* Supported by Go ADK (kagent harness), Codex, Claude; **Python ADK and BYO reject** sources
  (`workspace-sources.md:119-126`). No submodules/LFS/SSH/multiple repos (`:131-132`).
* AgentTemplates have no workspace field (`workspace-sources.md:33-36`).

---

## 5. Prompt library (ConfigMaps)

* It is a **label**, not an annotation: `kagent.dev/prompt-library: "true"`
  (`go/api/v1alpha3/agenttemplate_types.go:26-30`, const `PromptLibraryLabel`). The label only
  controls visibility in the gRPC PromptTemplate API (List/Get/Create/Update/Delete,
  `proto/kagent/api/v1/prompts.proto:10-14`; `go/core/internal/service/prompttemplate/service.go:180-181, 252`).
  Any same-namespace ConfigMap may be used as a data source, labeled or not (`agenttemplate_types.go:28-29`).
* Each ConfigMap key = one prompt (service returns keys/data only; no description annotation,
  `service.go:184-204`). Annotation for prompts: **NOT FOUND**.
* Referencing:
  1. whole prompt: `systemPromptFrom: {name: <cm>, key: <key>}` (`agenttemplate_types.go:190`, `common_types.go` ConfigMapKeyReference);
  2. chaining: `promptTemplate.dataSources: [{name: <cm>, alias: <a>}]` and in `systemPrompt`
     `{{include "<alias-or-cm-name>/<key>"}}`; included text is not recursively rendered; template
     vars `AgentTemplateName`, `AgentTemplateNamespace`, `Description`, `ToolNames`
     (`docs/architecture/prompt-templates.md:3-28`, `go/core/internal/translator/template.go:19-26, 76-91`).
  Missing CM/key fails the revision (`prompt-templates.md:24-26`). Same-namespace only.
* Example shipped by chart: `helm/kagent/templates/builtin-prompts-configmap.yaml:1-9` (CM
  `kagent-builtin-prompts` with the label) and `helm/kagent/templates/example-agents.yaml`
  (`dataSources: [{name: kagent-builtin-prompts, alias: builtin}]`, `{{include "builtin/skills-usage"}}`).

```yaml
spec:   # AgentTemplateSpec
  promptTemplate:
    dataSources: [{name: team-prompts, alias: p}]
  systemPrompt: |
    {{include "p/base"}}
    {{include "p/git-clone-instructions"}}
```

---

## 6. Invocation (A2A), async, webhooks, identity

* Endpoint on the controller API listener (`:8083`, `server.bindAddress`):
  `GET /agents/{namespace}/{name}/.well-known/agent-card.json`,
  `POST /agents/{namespace}/{name}` (JSON-RPC); also gRPC with `tenant=namespace/name`
  (`docs/architecture/a2a-transports.md:3-16`). A2A protocol **1.0**; clients must send header
  `A2A-Version: 1.0` (`:58-64`). External base URL: Helm `config.gateway.publicUrl` (`:44-49`).
* Methods: `SendMessage` (sync), `SendStreamingMessage` (SSE streaming), `GetTask`, `ListTasks`,
  `CancelTask`, `SubscribeToTask`, `GetExtendedAgentCard` (`a2a-transports.md:33-38`).
* Async: `configuration.returnImmediately: true` + `taskPushNotificationConfig.url` (outbound
  callback on INPUT_REQUIRED/AUTH_REQUIRED/COMPLETED/FAILED/CANCELED/REJECTED) (`docs/architecture/a2a-push-notifications.md:8-50`).
  Optional Ed25519 JWT signing of callbacks, JWKS at `/.well-known/jwks.json` (same file, lines 132-151).
  Helm `config.push.*` (`values.yaml:186-201`; `allowHttp`, `allowPrivateNetworks` default false).
* `contextId` = Session id; omitting it creates a new Session (`a2a-gateway.md:22-30`).
  **One active execution per Session/actor** (`a2a-gateway.md:212-214`).
* Scheduled triggers: gRPC `ScheduledRunService` (cron `schedule`, `time_zone`, `prompt`,
  `TriggerScheduledRun`) (`proto/kagent/api/v1/scheduled_runs.proto:15-34`).
* **Inbound webhook / generic trigger endpoint (HMAC shared secret): NOT FOUND** (searched
  `docs/`, `design/`, `proto/`, grep "webhook"/"trigger"; only outbound push and ScheduledRun exist).
* MCP endpoint `/mcp` on 8083 with `invoke_agent`, `list_agents` (`docs/architecture/mcp.md:3-5`, `a2a-gateway.md:167-181`).
* Identity: `config.server.auth.mode` = `insecure` (default) | `trusted-proxy`
  (`values.yaml:159-162`; `docs/architecture/oidc-proxy-authentication.md:9-13,157`).
  Insecure mode: user = `user_id` query param, else `X-User-Id` header, else `admin@kagent.dev`
  (`go/core/internal/httpserver/auth/authn.go:24-31`). Trusted-proxy: unverified-signature JWT
  from oauth2-proxy, `userIdClaim` default `sub`, principal = issuer+subject; `X-User-Id` ignored
  (`oidc-proxy-authentication.md:85-104`). Optional k8s ServiceAccount TokenReview auth with
  audience `kagent-invocation` (`:106-111`). Sessions are owned by the creating user (`a2a-gateway.md:25-27`).
  `user.id` on spans = forwarded `x-user-id` (`docs/architecture/telemetry.md:235`).

---

## 7. Observability

* Helm: controller `config.telemetry.{traces,metrics,logs}.{endpoint,protocol(grpc|http/protobuf),timeout}`;
  agents `config.runtimeDefaults.telemetry` (+ `captureContent`, `maxCaptureBytes`, `resourceAttributes`)
  (`docs/architecture/telemetry.md:74-93`; `values.yaml:225, 252`). Absent signal = disabled.
* Env overrides: standard `OTEL_*` (signal-specific > generic > file), `OTEL_SDK_DISABLED`,
  `OTEL_PROPAGATORS` (default `tracecontext`; add `baggage` for GenAI identity baggage),
  `OTEL_SERVICE_NAME`, `OTEL_RESOURCE_ATTRIBUTES`; set via `controller.env` or `Harness.spec.env`
  (`telemetry.md:95-156`). Runtime env budget is 32 vars (`telemetry.md:199`).
* Traces: GenAI semconv (`invoke_agent`, `chat`, `execute_tool`), attributes `gen_ai.conversation.id`,
  `a2a.task.id`, `user.id`; contract in `telemetry/registry` (`telemetry.md:5-27`).
* Metrics: OTLP; controller also serves Prometheus `/metrics` on `config.metrics.bindAddress: ":8443"`
  (`secure: true`) when `controller.metrics.enabled` (`values.yaml:222-224, 359`;
  `helm/kagent/templates/controller-servicemonitor.yaml:24-25`; `telemetry.md:209`).
* Logs: single-line JSON with trace_id/span_id; **not bridged to OTLP** (`telemetry.md:213`) →
  must be scraped (e.g. to Loki) from stdout. Level: `config.logging.level`, `config.runtimeDefaults.logging.level`.
* Compilers add the runtime's OTLP endpoint to its egress destinations automatically (`telemetry.md:114`).

---

## 8. Helm values (`helm/kagent/values.yaml`, CRDs in separate chart `helm/kagent-crds`)

| Area | Keys |
|---|---|
| Namespaces/RBAC | `global.watchNamespaces` (:46), `rbac.namespaces` (:129-151) |
| Database (required, external PostgreSQL) | `database.postgres.{ownerConnectionStringSecretRef, readWriteConnectionStringSecretRef, clientCertificate}` (:108-127); `config.database.{schema, vectorEnabled, skipMigrations}` (:168-185) |
| Auth | `config.server.auth.mode`, `.serviceAccount.authority` (:159-163); `oauth2-proxy.*` (:900+) |
| Controller | `controller.{replicas, env, envFrom, image, resources, service (8083), metrics}` (:255-447) |
| Runtime defaults | `config.runtimeDefaults.{cpu, memory, idleTimeout, drainTimeout, builtinTools, logging, telemetry}` (:226-252) |
| Sessions / push | `config.sessions.{idleTtl, automaticRecovery}` (:202-208), `config.push.*` (:186-201) |
| Substrate | `config.substrate.{apiEndpoint, routerUrl, actorJwtIssuer}` (:215-219), `substrateWorkerPool.*` (:451-479), `harnesses.*` (:487-507) |
| UI | `ui.{enabled, externalUrl, auth, streamTimeoutSeconds, httpRoute, ...}` (:509-740) |
| Models | `providers.default` + `providers.anthropic.{model, apiKeySecretRef, apiKeySecretKey, config}` → generates default ModelConfig (:744-819) |
| Tools | `kagent-tools.enabled` subchart (:820) |
| Proxy | `proxy.url` for internally-built k8s URLs (:884-891) |
| Gateway URL | `config.gateway.publicUrl` (`a2a-transports.md:44`) |

Chart does **not** install PostgreSQL or Substrate; `kagent install` CLI does for dev (`helm/README.md:90-94`).

---

## 9. agentgateway integration

**NOT FOUND.** `grep -ri agentgateway` over the repo yields only two code comments
(`go/core/internal/controller/apiclient/types.go:20`, `go/core/internal/grpcserver/task_store_restart_test.go:167`);
no Helm values, CRD fields, or docs. Egress enforcement and credential injection are done by
**Substrate's HTTPS interception gateway** (`docs/architecture/credential-injection.md:3-9, 21-24`),
not agentgateway. MCP is via `RemoteMCPServer` (any URL, e.g. an agentgateway MCP route) and
kagent's own `/mcp` endpoint. Integration path for the console: point `RemoteMCPServer.url`
or agent HTTP calls at an in-cluster agentgateway origin and grant it via an EgressPolicy
(HTTP origins allowed in-cluster, `egress-policies.md:84-86`).

---

## NOT FOUND summary
- Anthropic thinking/reasoning-effort field on ModelConfig (only OpenAI `reasoningEffort`, Bedrock raw fields).
- `a2aConfig` / agent-card skills field; declarative/BYO `type` on Agent (moved to Harness); `systemMessage*` names (now `systemPrompt*`).
- Agent/Harness volumes, serviceAccount, per-agent resources, secret-backed env.
- Prompt annotation (it is a label `kagent.dev/prompt-library`); prompt descriptions/metadata.
- EgressPolicy path/method filtering; multiple credentials per origin+header.
- Inbound webhook / shared-secret trigger endpoint.
- agentgateway integration of any kind.
- Multi-repo workspaces; workspace support in Python ADK / BYO; ongoing git refresh.
