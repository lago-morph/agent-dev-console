# 06 — Runtime Mapping: console kinds → kagent + agentgateway + ESO

Status: draft for review. Console kinds and field names: `05-data-model.md`. Components
(controller core C6 — no in-cluster controller since ADR-002 was rewritten 2026-12-11 r7, A-28; Runtime Adapter C7, Credential Store C5 — `CredentialStore`, formerly
"SecretWriter"; the **Inbound Auth Proxy** C17, built by this project for the MVP, `00` §14.4;
the former Webhook Receiver C11 and RuntimeClient C10 are withdrawn because the console does
not invoke agents): `04-detailed-design.md` (to be aligned by the later pass). Decisions
followed: ADR-001…ADR-012, ADR-014, ADR-015 (`03-architecture-decisions.md`), including the 2026-12-10 rewrites
(`00` §13) and the **2026-12-10 r2–r5 revisions** (`00` §14–§17): new console kind **Endpoint**
(inbound; Connection outbound only), no Connector catalog, GitRepository as a thin shell over a
Connection, one harness for all Workers (this project's own image on the kagent Go ADK),
Model effort `default` only (superseded r6: per-model choices; the per-Model LLM route is withdrawn), no fan-out, Runtime Agent
id in the request path with verbatim pass-through, invocation mode chosen per request.

*Revised 2026-12-10 r6 (`00` §18, supersedes earlier rounds where they conflict; the effort part is superseded by r7 below):* effort
choices per model come from Helm `models.available[]` and map to the kagent ModelConfig effort
field where a provider has one (§3.2); the agentgateway LLM route is withdrawn **entirely**,
including the former future option (§3.2.1 withdrawn); inbound path caller → Inbound Auth Proxy
(auth only) → agentgateway → kagent, where the proxy forwards the rest of the path and the
query **verbatim to agentgateway** and agentgateway **rewrites** the request to kagent's
`POST /agents/{ns}/{name}` and drops the rest of the path and the query (§6); one or two
proxy instances (internal / external) configurable in Helm, one in the MVP; webhooks are
input-only (no result retrieval); open Endpoints sharing one identity is accepted (GAP-36
closed); inbound payload ≤ 1 MiB; A2A 1.0 names only; the proposed defaults A-01…A-13 of `09`
are accepted except where `00` §18 changes them, marked "(accepted 2026-12-10 r6)".

*Revised 2026-12-12 r9 (`00` §21; supersedes everything below where they conflict):* the MVP
deployment is a local kind cluster behind a Cloudflare tunnel; the external side's DNS record is a
CNAME to the tunnel and the internal side uses BIND9 / MetalLB / cert-manager, all platform
prerequisites the console does not generate (§6.2, GAP-33, V-26, V-27, new V-35, V-36; `00`
§21.1, §21.3–§21.6); the AWS API Gateway is post-MVP. One PushSecret and one store entry per
Credential with `deletionPolicy: Delete`; ESO is the console's only interface to the secret
provider (§3.1.1, GAP-29, V-23; `02` FR-240; `00` §21.2). The MVP ships the `anthropic` provider
only; `bedrock` and `openai` mappings stay as post-MVP (§3.2, GAP-39, V-31, V-33; `00` §21.7,
§21.8). AWS SigV4-signed Connections are post-MVP, SP-06 deferred (GAP-19; `00` §21.9).

*(2026-12-12 G1 egress, spikes SP-01, SP-02, SP-03, SP-19, SP-27, SP-39 and the egress side of
SP-13; results in `test/spikes/<sp-id>/RESULTS.md`):* the per-agent gateway token works as
designed (§2.4: V-3, V-4 answered; GAP-07 resolved); the Model origin stays reachable with
`egressPolicyRefs` (GAP-17, V-13 resolved; §3.6 base set); `in: query` can be expressed (V-7,
GAP-13); the Basic scheme is built by a backend-phase transformation (V-34, GAP-40; §3.5, §9.2);
template MCP tools and OCI skills work, git/S3 skill sources do not (GAP-28, §3.6.1); egress
telemetry attribute names (GAP-25). Doc fix: a route rule with `URLRewrite ReplacePrefixMatch`
takes exactly one match, so a console rule becomes one route rule per method (§3.4, §3.5, §9.2).
Owner decisions the results raised were `09` §A A-54…A-58 (answered or accepted 2026-12-14,
`00` §25, §26); new V-40…V-42.

*(2026-12-14, owner decision A6, `00` §25; spike SP-A6, `test/spikes/sp-a6/RESULTS.md`):* the
per-agent gateway token is **dropped** (no `X-ADC-Gateway-Token`, gateway tokens, `<a>-gw-token`,
`adc-gwkeys-<c>`, `<c>-<o>-access`). Each used Connection/GitRepository gets its own hostname on
the egress Gateway (Service `<gw>-<c>`), its HTTPRoutes match that hostname, and each Runtime
Agent's EgressPolicy lists exactly its Worker's Connection hostnames (§2.3, §4). Interim until
kagent path-based EgressPolicy.

*(2026-12-14 G1 runtime objects, spikes SP-12, SP-17, SP-18, SP-34; bead adc-az3):* the agent
name on kagent telemetry is the runtime's OTel resource (GAP-24 resolved); deleting an Agent
stops only new conversations (V-11 answered); a prompt-library edit reaches new conversations
without any other change (GAP-26 resolved, V-15 answered); the shipped Anthropic fields match
the installed ModelConfig CRD (§3.2). Owner decisions the results raised were `09` §A
A-63…A-69, A-71 (answered or accepted 2026-12-14, `00` §26).

*(2026-12-12 G1 secrets and inbound; summary added in the G1 consistency pass):* SP-07
(kagent / agentgateway parts), SP-15 and SP-24 settle the ESO shapes, create and delete (V-1,
V-23; §3.1, §3.1.1); how a value update reaches Vault, the push / re-read order, the 5-minute
cache and deleting the value Secret alone were `09` A-59…A-62 (answered 2026-12-14, `00` §26.2
item 4; GAP-20, GAP-29). SP-05,
SP-16, SP-29, SP-30, SP-32, SP-35 and SP-36 verify the inbound path (GAP-18, GAP-35, GAP-38;
V-2, V-9, V-10, V-25…V-27, V-30, V-32, V-36; §6); `09` A-49…A-53, Q-60…Q-64 answered or
accepted 2026-12-14 (`00` §26); new V-37.

*(2026-12-14 G2, wave-2 spikes, bead adc-knf):* SP-23 and SP-31 verify the proxy leg of the
inbound path (V-19, V-24; GAP-30 resolved): SSE unbuffered, one proxy JWT upstream, path and
query byte for byte to `adc-ingress`, kagent receives `POST /agents/<runtime-ns>/<a>`. SP-07's
proxy part closes GAP-20 (the proxy uses a new Secret value within about 0.5 s, no restart).
SP-21 verifies the harness image (V-28; §5.2.1). SP-11 resolves GAP-23 as a fact: trace context
survives the Substrate egress, but an agent's tool call carries none, so an egress call is its
own trace — `09` A-72, withdrawn 2026-12-14 by the owner (runtime concern, not console scope;
`00` §24.1). `09` A-73 (agent git identity) answered (bead adc-6yi.9); A-74 (`cloneRoot` default)
withdrawn, default `/data/adc/repos` (`00` §24.2).

*Revised 2026-12-12 round 8 (`00` §20.16, §20.19):* the Prompt's `spec.format` is withdrawn
(§3.3); the shipped Anthropic `maxTokens` field definition has no chart default, so a Model
without a value writes no `maxTokens` to the ModelConfig and the runtime default applies (8192;
*2026-12-14, `00` §26.4, `09` A-71*; §3.2, §9).

*Revised 2026-12-12 round 8 (`00` §20.4, §20.5, §20.21; Connection egress):* every origin is
HTTPS (TLS origination always); an origin without rules becomes one `PathPrefix /c/<c>/<o>` route
rule `all` with no method match (default allow), an origin with rules one route rule per rule
named by the hidden rule id (default deny); prefix only (`Exact` / `ReplaceFullPath` withdrawn);
the Connection's one credential is attached as `AgentgatewayPolicy <c>-<o>-cred` to the whole
HTTPRoute of every origin (per-rule `<c>-<o>-<r>-cred` withdrawn); most-specific-rule precedence
(Q-49) is moot (§1.2, §2.1, §2.3, §3.4, §5.2, §9.2, GAP-14).

*Changed 2026-12-16 (`00` §31, supersedes the Connection's one credential of the round-8 note
above; decisions `owner-review/2026-12-14-orch/adc-2l2.1.md`):* each origin has its own optional
credential (`05` §3.3 `origins[].credential`); `AgentgatewayPolicy <c>-<o>-cred` is generated
only for an origin that has one, from that origin's binding, with the same name and Secret
references as before; an origin without a credential gets no credential policy. The model maps
1:1 onto kagent EgressPolicy destinations for the later move to kagent's egress (§3.4 note,
GAP-03). The prompt text (§5.2) and the ExternalSecrets (`adc-cred-<cred>` once per Credential in
the console namespace, §3.1) are unchanged.

*Revised 2026-12-12 r8 (`00` §20.6–§20.12, §20.21; GitRepository):* a GitRepository is one
remote URL; its egress is derived (origin `git`, one rule `git`: PathPrefix of the URL path,
GET + POST) instead of translated from an edited `egress`; push is decided by the token's
scopes; `auth.scheme` `bearer` / `header` map like a Connection credential, `basic` waits for a
spike (GAP-40, V-34); the clone directory is Helm `gitRepositories.cloneRoot` + the
GitRepository name and the per-object clone template is withdrawn (§3.5, §5.2, §9).

*Revised 2026-12-12 r8 (`00` §20.1, §20.21; Admin relate):* object `permissions` hold only
`adminEdit` and `adminConnect` (the Helm `defaults.<kind>.permissions.adminRelate` key is
withdrawn, §9); the per-relationship `adminRelate` flags (Worker chain entries and references,
`credentialAdminRelate`, `credential.adminRelate`, `auth.adminRelate`, `05` §2.2) are console
permission data only and map to no runtime field.

*Revised 2026-12-11 r7, third answer set (`00` §19.6; supersedes the paragraph below where they
conflict):* the console namespace `<console-ns>` is the Helm release namespace; generated object
names keep using console **names** (so a rename regenerates them and changes Runtime Agent ids and
Endpoint URLs, Q-47), while a Credential's value Secret and remote key use its stable **id**
(§1.2, §3.1.1); the value Secret is written by the console and the PushSecret manifest is
committed to git (D-Q-48); all Endpoint payload limits are removed (proxy step 3, Helm
`inbound.proxy.maxBodyBytes`, `webhook.maxBodyBytes`, `413`); webhook signatures follow Standard
Webhooks v1 (§6.4, §6.5); a newline follows each chain item (§5.1); provider-independent
ModelConfig fields come from Helm `models.commonFields` (§3.2, Q-53); origins use the container's
trusted CA roots (DM-Q-25 closed); most-specific rule wins (Q-49, §2.3). Design default (r7, not a product-owner decision):
values are injected as stored — the ESO `basic` template keys are withdrawn (DM-Q-24, §3.1);
generated manifests are regenerated on console start-up (`02` Q-56, FR-139).

*Revised 2026-12-11 r7 (`00` §19, supersedes earlier rounds where they conflict):* (1) **scope
discipline** — removed as not requested: the `previous` value / rotation overlap (A-15), the
inbound concurrency limit `<a>-inbound-limits` (A-18), base-URL required/optional rules (A-19),
webhook replay window, rate limits, dedupe, `deliveryIdHeader`, `acceptTimeout` /
`dedupeWindow` and the proxy-side fallback design (A-21, A-40), the reveal copy (A-36),
agent-card routing options (A-39), the presets panel (A-16), origin TLS options, gateway-token
rotation and hardening options, the 18 − D include limit and the rendered-prompt cap (A-26);
(2) **no speculative design ahead of a spike** (`00` §19.1.2): every GAP (§10) and V item (§12)
states what is unknown and which decisions wait for it; pre-made fallbacks are deleted;
(3) **credential slots** (`00` §19.2): `credentialRef` (console Credential → ESO objects
generated by the adapter) **or** `secretRef {name, key}` (unmanaged Secret in the consumer
namespace, referenced as-is) (§3.1); (4) **Model** (`00` §19.4, A-30): providers `anthropic`,
`bedrock`, `openai` (*revised 2026-12-12 r9, `00` §21.7, §21.8:* MVP `anthropic` only, `bedrock`
and `openai` post-MVP); required `baseUrl`; only the non-empty model-specific fields are written
into the ModelConfig provider block (§3.2); (5) **webhook bodies** that are A2A requests are
wrapped like any other body (A-41, §6.4); (6) **git-only console, namespaces** (`00` §19.5):
A-28 is rejected — the Runtime Adapter writes the objects below as **manifests into the GitOps
repo** in the same commit as the console change (ADR-002; `05` §8.1 `generated/`), ArgoCD syncs
them, and the console does not monitor sync, the cluster or runtime status: the status
back-mapping (§8), status ConfigMaps, finalizers, reconcile-time diffs, orphan sweeps and
watch-driven regeneration read "Withdrawn (2026-12-11 r7: A-28)"; there are only two namespaces —
the **runtime namespace** chosen by the installer (Helm `namespaces.runtime`, `<runtime-ns>` in
examples) and **the console namespace** for everything else (`<console-ns>` in examples).

**Sources of runtime field names.** Every kagent and agentgateway field below is taken from
`research/kagent.md` (kagent `main` @ a7a377f2, `api.kagent.dev/v1alpha3`),
`research/kagent-harness.md` (kagent `main` @ 573be104, default "kagent" harness) and
`research/agentgateway.md` (agentgateway v1.8.1, `agentgateway.dev/v1alpha1`). Facts added in
r6 were verified in the same clones (`/tmp/kagent` @ 573be104, `/tmp/agentgateway` @ b6313bb)
and are cited as **[K573:path]** / **[A:path]**. Markers:

* **[K]** kagent research, **[KH]** kagent-harness research, **[KM]** kagent ModelConfig
  research (`research/kagent-modelconfig.md`, kagent @ f5926c88; new r7), **[A]** agentgateway
  research;
* **[K:path]** / **[A:path]** a fact verified on 2026-12-10 directly in the clones used by the
  research files (`/tmp/kagent` @ a7a377f2, `/tmp/agentgateway` @ b6313bb), cited by file
  path relative to the clone root (e.g. **[K:go/adk/pkg/models/anthropic_adk.go:64-117]**);
  **[K573:path]** a kagent fact verified in the clone at **573be104** (the commit of
  [KH]) during the r2–r5 update;
* **[GW]** standard Gateway API (`gateway.networking.k8s.io/v1` HTTPRoute/Gateway fields:
  `parentRefs`, `hostnames`, `rules[].name`, `matches[].path/method`, `filters` `URLRewrite` /
  `RequestHeaderModifier`, `backendRefs`, `status.parents[].conditions`) — agentgateway
  consumes Gateway API per [A] §1;
* **[ESO]** External Secrets Operator API (`external-secrets.io/v1` ExternalSecret:
  `secretStoreRef`, `target`, `data[].remoteRef.{key,property}`, `refreshInterval`,
  `target.template`, annotation `force-sync`). ESO is not covered by the research files; these
  fields are flagged for verification against the installed ESO version (V-1). *(Added
  2026-12-12 r9, `00` §21.2:)* PushSecret (`external-secrets.io/v1alpha1` in the ESO docs:
  `secretStoreRefs`, `selector.secret.name`, `data[].match.{secretKey, remoteRef.{remoteKey,
  property}}`, `updatePolicy`, `deletionPolicy` `Delete`|`None`, default `None`) from
  external-secrets.io/latest/api/pushsecret/ and …/guides/pushsecrets/. *(2026-12-12 G1, SP-15,
  SP-24:)* all of these verified on the installed ESO 2.15.0 (V-1, V-23 resolved;
  `test/spikes/sp-15/`, `test/spikes/sp-24/`).
* **[DNS]** DNS automation (e.g. external-dns) and the ingress in front of the cluster
  (Cloudflare tunnel in the MVP; AWS API Gateway post-MVP — *revised 2026-12-12 r9, `00` §21.1*,
  was "Cloudflare tunnel in dev, AWS API Gateway in the MVP", `00` §7) are **not covered by the
  research files**; everything about them is **proposed** and flagged (GAP-33, V-26, V-27,
  V-35, V-36).
* **VERIFY** marks a value or shape that the research does not pin down; each is listed in §12.

Where the console needs something these runtimes lack, it is called out as a **GAP** (§10).
Helm key names introduced here are **proposals**; `04` §9.1 owns the Helm values schema and
adopts or renames them in the later pass.

---

## 1. Namespaces, naming, ownership, garbage collection

### 1.1 Namespace strategy

*Rewritten 2026-12-11 r7 (`00` §19.5): namespaces are not split.* The former `adc-objects`,
`adc-status`, `adc-system`, `adc-secrets` and `adc-egress` namespaces are merged into the console
namespace; `adc-status` is withdrawn (A-28).

| Namespace | Contents | Why |
|---|---|---|
| **Runtime namespace** `<runtime-ns>` (Helm `namespaces.runtime`, chosen by the installer) | kagent `Agent`, `AgentTemplate` (generated + the Helm default template), `ModelConfig`, `EgressPolicy`, prompt ConfigMaps, the single `Harness` `adc-kagent` (Helm-rendered), **inference Credential Secrets** (via ESO), unmanaged Secrets named by a Model `secretRef` (provided by others, `00` §19.2), gateway-token Secrets (via ESO) | kagent references are **same-namespace only** ([K] §2 `template.ref`, `egressPolicyRefs`; §3 `apiKeySecret`; §5 data sources). Must be in kagent's `global.watchNamespaces` ([K] §8) — platform prerequisite. |
| **Console namespace** `<console-ns>` (= the namespace the Helm chart is installed into, `00` §19.6) | Everything else: console-object ConfigMaps (`05` §2.0); the console; the **Inbound Auth Proxy** instance(s) (§6.1) and the routing-table ConfigMap `adc-inbound-routes`; ingress Gateways per Helm configuration and the generated per-Endpoint ingress HTTPRoutes `adc-ep-<e>-<side>` (§6.2); agentgateway inbound `Gateway adc-ingress`, static `AgentgatewayBackend adc-kagent-a2a`, generated per-Runtime-Agent inbound `HTTPRoute`s and policies (§6.3); agentgateway egress `Gateway adc-egress` (Helm-rendered) with the generated `HTTPRoute`s, `AgentgatewayBackend`s and `AgentgatewayPolicy`s for Connections and GitRepositories; the value Secret of every console Credential (`adc-push-<cred-id>`) and ~~gateway-token Secrets written by the Credential Store (`04` C5)~~ (withdrawn 2026-12-14, A6), PushSecrets for a store outside Kubernetes (manifests in git, §3.1.1); ExternalSecrets for Endpoint and egress-binding Credentials and ~~gateway keys~~ (withdrawn 2026-12-14, A6); unmanaged Secrets named by an Endpoint or binding `secretRef` | One namespace for everything that is not a Runtime Agent's (`00` §19.5). agentgateway Secret refs are local to the policy namespace ([A] §2 "LocalSecretKeyRef") and the proxy reads Secrets only here; both hold here. External credentials stay out of the runtime namespace. |

MVP: one target cluster, one runtime namespace (DM-Q-2).

### 1.2 Naming scheme for generated objects

`<w>` = Worker name (≤ 40), `<m>` = Model name (≤ 22), `<a>` = Runtime Agent id `<w>-<m>`
(≤ 63), `<c>` = Connection or GitRepository name, `<o>` = origin name (≤ 20), `<r-id>` = the hidden
rule id (`05` §3.3; *revised 2026-12-12 round 8, `00` §20.5:* was `<r>` = rule name),
`<cred>` = Credential name, `<cred-id>` = Credential id (`05` §2.0; *new r7, Q-47*), `<p>` = Prompt name, `<e>` = Endpoint name (≤ 63), `<side>` =
`internal` | `external`.

| Generated object | Namespace | Name | One per |
|---|---|---|---|
| kagent `Agent` | <runtime-ns> | `<a>` | Runtime Agent |
| kagent `AgentTemplate` | <runtime-ns> | `<a>` | Runtime Agent (model differs per agent) |
| kagent `EgressPolicy` | <runtime-ns> | `<a>-egress` | Runtime Agent with ≥ 1 Connection/GitRepository |
| ESO `ExternalSecret` → `Secret` (gateway token) | — | **Withdrawn (2026-12-14, A6, `00` §25)** | — |
| kagent `ModelConfig` | <runtime-ns> | `adc-model-<m>` | Model used by ≥ 1 Runtime Agent (*revised r2:* no `-claude` variant) |
| ESO `ExternalSecret` → `Secret` (per-Model gateway key) | — | **Withdrawn (2026-12-10 r3: LLM route withdrawn, §3.2)** | — |
| `AgentgatewayBackend` / `HTTPRoute` / `AgentgatewayPolicy` `adc-llm-<m>` | — | **Withdrawn (2026-12-10 r3: LLM route withdrawn; r6: no longer a future option either, `00` §18.2)** | — |
| `HTTPRoute` (inbound, agentgateway) | <console-ns> | `<a>-inbound` | Runtime Agent whose Worker subscribes to ≥ 1 enabled Endpoint; **one rule `ep-<e>` per subscribed enabled Endpoint** (§6.3) |
| `AgentgatewayPolicy` (inbound rewrite: drop extra path and query, *new r6*) | <console-ns> | `<a>-inbound-rewrite` | same as `<a>-inbound` (§6.3) |
| `AgentgatewayPolicy` (webhook mode enforcement + conversion + `202`, *new r6*) | <console-ns> | `<a>-ep-<e>-webhook` | (webhook Endpoint, Runtime Agent) subscription (§6.4) |
| `AgentgatewayPolicy` (inbound concurrency limit) `<a>-inbound-limits` | — | **Withdrawn (2026-12-11 r7: not requested) — A-18** | — |
| `HTTPRoute` (Endpoint ingress, per side) | <console-ns> | `adc-ep-<e>-<side>` | (Endpoint, enabled side) whose Helm side configuration manages an ingress (§6.2); backend = the proxy instance serving that side |
| `ConfigMap` (Inbound Auth Proxy routing table) | <console-ns> | `adc-inbound-routes` | installation; **one entry per enabled Endpoint and one route per (Endpoint, Runtime Agent) subscription** (§6.5) |
| ESO `ExternalSecret` → `Secret` (Endpoint Credential) | <console-ns> | `adc-cred-<cred>` | Credential referenced by an Endpoint |
| Status `ConfigMap` | — | **Withdrawn (2026-12-11 r7: A-28)** | — |
| `ConfigMap` (prompt library) | <runtime-ns> | `adc-prompt-<p>` | Prompt referenced by ≥ 1 Worker |
| `ConfigMap` (Worker generated sections + inline text) | <runtime-ns> | `adc-worker-<w>` | Worker with ≥ 1 Runtime Agent |
| ESO `ExternalSecret` → `Secret` (Credential) | consumer ns | `adc-cred-<cred>` | (Credential, consumer namespace) |
| `AgentgatewayBackend` | <console-ns> | `<c>-<o>` | origin of a used Connection/GitRepository |
| `HTTPRoute` | <console-ns> | `<c>-<o>` | same |
| `AgentgatewayPolicy` (access) | — | **Withdrawn (2026-12-14, A6)** | — |
| `Service` (per-Connection hostname, *new 2026-12-14, A6*) | <console-ns> | `<gw>-<c>` (`<gw>` = Helm `runtime.egressGateway.name`, default `adc-egress`) | used Connection/GitRepository |
| `AgentgatewayPolicy` (credential) | <console-ns> | `<c>-<o>-cred` (*revised 2026-12-12 round 8, `00` §20.5:* was `<c>-<o>-<r>-cred` per rule with a credentialBinding) | origin of a used Connection that has its own `credential` (*changed 2026-12-16, `00` §31:* was every origin of a used Connection that has a `credential`) |
| ESO `ExternalSecret` → `Secret` (gateway keys) | — | **Withdrawn (2026-12-14, A6)** | — |

All names must be valid Kubernetes names (DNS subdomain, ≤ 253) and label values ≤ 63. Console
names are DNS labels (≤ 63) and the Runtime Agent id `<a>` is required to be one (`05`
DM-INV-02, *revised 2026-12-11 r7:* the Worker 40 / Model 22 limits are withdrawn, A-22).
Whether every derived name stays within the Kubernetes limits for long console names (e.g. an
HTTPRoute rule name `ep-<e>` against the Gateway API `SectionName` length [GW], or
`<c>-<o>-cred`) is not checked by the console; an invalid generated name is rejected by the
API server when ArgoCD applies it (not monitored by the console, A-28). Connection and GitRepository
names share one generated namespace (`<c>`); the console rejects a GitRepository whose name
equals a Connection name and vice versa (DM-INV-04).

### 1.3 Ownership labels (every generated object)

```yaml
metadata:
  labels:
    app.kubernetes.io/managed-by: adc-runtime-adapter
    console.adc.dev/owner-kind: Worker          # Worker|Model|Prompt|Connection|GitRepository|Credential|Endpoint
    console.adc.dev/owner-name: review
    console.adc.dev/runtime-agent: review-alpha       # only on per-agent objects
    console.adc.dev/adapter-version: "1"
```

*(Annotations `console.adc.dev/owner-spec-hash` and `console.adc.dev/change-id`: Withdrawn
(2026-12-11 r7: A-28) — they served reconcile and status tracking.)* *Revised 2026-12-11 r7
(`00` §19.5):* generated objects are manifests in the GitOps repo, so ArgoCD tracks and prunes
them like the console objects (the former "the adapter never sets ArgoCD tracking labels, so
ArgoCD neither shows nor prunes runtime objects" is withdrawn).

### 1.4 Garbage collection

*Rewritten 2026-12-11 r7 (`00` §19.5, A-28).* Generated objects are files under `generated/` in
the GitOps repo (`05` §8.1). Every save regenerates the manifests of the owners it affects and
removes, in the same commit, the files that are no longer generated (e.g. removing a Model from
a Worker removes the `<w>-<m>` Agent, AgentTemplate and EgressPolicy (*token ExternalSecret and
`adc-gwkeys-<c>` key: withdrawn 2026-12-14, A6*) and its routes in `adc-inbound-routes`; removing an Endpoint subscription
removes the `ep-<e>` rule of the Worker's `<a>-inbound` route and the routing-table routes;
deleting a console object removes all its generated files; FR-074, FR-076). ArgoCD prune deletes
the objects (`05` §8.1 `prune: true`).

1. Finalizer `console.adc.dev/runtime-cleanup`: **Withdrawn (2026-12-11 r7: A-28).**
2. Desired-set diff on every reconcile: **Withdrawn (2026-12-11 r7: A-28)** — replaced by the
   per-save file removal above.
3. Orphan sweep: **Withdrawn (2026-12-11 r7: A-28).**
4. **Same-namespace ownerReferences** where they help: ESO `creationPolicy: Owner` makes each
   materialised `Secret` owned by its `ExternalSecret` [ESO].
5. *(Withdrawn 2026-12-14, A6: no gateway tokens.)* Gateway-token entries in secret/ESO (`<prefix>gateway-tokens/<a>`) are deleted by the
   adapter (CredentialStore library) when a save removes the Runtime Agent. *(Revised
   2026-12-12 r9, `00` §21.2:)* in a store outside Kubernetes ESO deletes the entry when the
   save removes the token's PushSecret (`deletionPolicy: Delete`, §2.4 step 1); the adapter
   never calls the provider.

---

## 2. Egress design

*(2026-12-14, owner decision A6, `00` §25:)* **Interim design** until kagent ships path-based
EgressPolicies (about kagent 1.2); then the agentgateway egress is removed. Kept minimal:
per-Connection hostnames and EgressPolicy grants for isolation; path/method filtering and
credential injection on the Gateway; nothing more (no extra policies, security layers or
telemetry extras). Isolated in the kagent adapter's egress package.

### 2.1 Overview (ADR-003)

*(Revised 2026-12-14, owner decision A6, `00` §25 — supersedes the diagram and first two
bullets below:)* the agent calls `http://<gw>-<c>.<console-ns>.svc.cluster.local:8080/<o>/<path>`
(plain HTTP, no token header); kagent/Substrate lets it through only if `<gw>-<c>` is in the
agent's EgressPolicy; the Gateway matches the HTTPRoute by hostname, path and method, injects the
credential of the origin it calls (*per origin since 2026-12-16, `00` §31*) and originates TLS to
the real origin.

```mermaid
flowchart LR
  A["Runtime Agent review-alpha<br/>(kagent, ns <runtime-ns>)"] -- "HTTP + X-ADC-Gateway-Token (injected by kagent EgressPolicy)" --> G["agentgateway egress Gateway<br/>ns <console-ns> :8080"]
  G -- "route /c/github-api-ro/api/... → strip prefix, check token, inject Bearer" --> GH["https://api.github.com"]
  G -- "route /c/widgets-repo/git/... → inject Basic" --> GIT["https://github.com"]
  A -. "inference: x-api-key = provider key (kagent ModelConfig apiKeySecret)" .-> LLM["https://api.anthropic.com<br/>(or Model endpoint)"]
```

* Each Runtime Agent's kagent `EgressPolicy` allows **only** the in-cluster gateway origin
  (HTTP allowed for in-cluster services, [K] §4) and injects that agent's gateway token.
* agentgateway: deny-by-default (unmatched request → 404, [A] §2), per-route API-key check
  (only agents of Workers attached to the Connection/GitRepository), credential injection of the
  Connection's one credential on every route of every origin (*revised 2026-12-12 round 8,
  `00` §20.5:* was per-rule; *changed 2026-12-16, `00` §31:* each origin's own credential on
  that origin's route, none for an origin without one), TLS origination to the real origin ([A] §2; HTTPS only, `00`
  §20.4).
* *Revised 2026-12-10 r3 (`00` §15.4, ADR-003/ADR-008):* inference is **runtime-managed again**:
  kagent calls the provider directly with the Model's Credential (§3.2). *Revised r6 (`00`
  §18.2):* the per-Model LLM route through the egress Gateway is withdrawn **entirely** (no
  longer a future option); nothing is added on top of the kagent ModelConfig.

### 2.2 Static objects (Helm chart, not generated)

```yaml
apiVersion: gateway.networking.k8s.io/v1
kind: Gateway
metadata: {name: adc-egress, namespace: <console-ns>}
spec:
  gatewayClassName: agentgateway          # default GatewayClass [A] §1
  infrastructure:                         # 2026-12-12 G1, SP-16: without it the Service is type LoadBalancer
    parametersRef: {group: agentgateway.dev, kind: AgentgatewayParameters, name: adc-clusterip}
  listeners:
  - name: http                            # Connection / GitRepository routes (sectionName: http)
    protocol: HTTP
    port: 8080
    allowedRoutes: {namespaces: {from: Same}}
  # listener "llm" (port 8081) for per-Model LLM routes: Withdrawn (2026-12-10 r3; r6: no
  # future option either, 00 §18.2)
```

Generated routes attach with `parentRefs: [{name: adc-egress, sectionName: http}]` [GW] (the
§9 examples abbreviate this as `[{name: adc-egress}]`).

The agent-facing base URL is the Service that agentgateway creates for this Gateway; its DNS
name is configured as Helm value `runtime.egressGateway.baseUrl`, default
`http://adc-egress.<console-ns>.svc.cluster.local:8080`. *(2026-12-12 G1, SP-16: V-2 resolved.)*
*(Withdrawn 2026-12-14, A6: `baseUrl` is gone; agents use the per-Connection Services `<gw>-<c>`,
§2.3. The facts below about the Gateway's own Service still hold.)*
agentgateway v1.8.1 creates a Deployment and a Service named after the Gateway in the Gateway's
namespace, one Service port per listener (`listener-<port>`, port = targetPort = listener port);
`Gateway.status.addresses` holds only IPs, so the URL follows the name convention. The default
Service type is **LoadBalancer**; the chart therefore renders an `AgentgatewayParameters`
(`spec.service.spec.type: ClusterIP`; the name `adc-clusterip` is illustrative) in `<console-ns>`
and references it from `adc-egress` and `adc-ingress` (`spec.infrastructure.parametersRef`).

### 2.3 Decision: path-prefix scheme per Connection origin

**Superseded 2026-12-14 (owner decision A6, `00` §25): hostname per Connection (option A).**
Verified by SP-A6 (`test/spikes/sp-a6/RESULTS.md`).

* **Service per used Connection/GitRepository `<c>`:** `Service <gw>-<c>` in `<console-ns>`
  (`<gw>` = Helm `runtime.egressGateway.name`, default `adc-egress`), `type: ClusterIP`,
  `selector: {gateway.networking.k8s.io/gateway-name: <gw>}` (the Gateway's pods), one port
  `name: http`, `port` = `targetPort` = `runtime.egressGateway.listenerPort` (8080). Generated
  with the Connection's other egress objects (only while ≥ 1 Runtime Agent uses `<c>`). `<gw>-<c>`
  must be a DNS-1035 label (≤ 63); not checked by the console (an invalid name is rejected at
  apply, §1.2).
* **Agent-facing URL** of origin `<o>`:
  `http://<gw>-<c>.<console-ns>.svc.cluster.local:<listenerPort>/<o><original path>`, e.g.
  `http://adc-egress-github-api-ro.<console-ns>.svc.cluster.local:8080/api/repos/acme/widgets/issues`
  → `https://api.github.com/repos/acme/widgets/issues`. The origin-name segment `/<o>` stays
  (a Connection may have several origins). GitRepository clone URL:
  `http://<gw>-<c>.<console-ns>.svc.cluster.local:<listenerPort>/git<path of url>`. Cluster domain
  `cluster.local`; Helm `runtime.egressGateway.baseUrl` and `.tokenHeader` are withdrawn.
* **Routes:** every `HTTPRoute <c>-<o>` has `hostnames: [<gw>-<c>.<console-ns>.svc.cluster.local]`
  (matches the `Host` with or without `:8080`, SP-A6) and `PathPrefix /<o><path>` (`/<o>` for
  `/`); the consequences below hold with `/<o>` in place of `/c/<c>/<o>`. A request whose
  hostname, path or method matches no rule → 404.
* **Isolation:** each Runtime Agent's EgressPolicy lists exactly the hostnames of its Worker's
  Connections/GitRepositories (§4). kagent's egress is default deny: a non-granted hostname does
  not resolve; a `Host` header or absolute request target naming another Connection over a
  granted connection is denied by Substrate (`403 actor egress policy denied`, SP-A6). Grants
  change live (≈ 8 s, no agent restart).
* **Not covered** (no extra layer, owner guidance): any in-cluster workload other than an agent
  that can reach the Gateway's pods can use every Connection's credential (SP-A6 n0); a
  NetworkPolicy admitting only Substrate's `atenet-egress` would close it — open, `09` A-75.

*(Former text, kept for history:)*

**Agent-facing URL:** `<runtime.egressGateway.baseUrl>/c/<connection>/<origin-name><original path>`
e.g. `http://adc-egress.<console-ns>.svc.cluster.local:8080/c/github-api-ro/api/repos/acme/widgets/issues`
→ `https://api.github.com/repos/acme/widgets/issues`.

Alternatives considered (ADR-003 left the choice to detailed design):

| Option | Verdict |
|---|---|
| A. Hostname per Connection on the gateway (`<connection>.egress…`, [A] §4 pattern A) | Rejected for MVP. Needs a resolvable DNS name per Connection: either a Service per Connection (one more generated object per Connection and per-Connection kagent EgressPolicy destinations) or cluster DNS changes (CoreDNS is platform-owned). Every new Connection would also change every agent's EgressPolicy origins. |
| **B. Path prefix per Connection origin on one gateway hostname** ([A] §4 pattern B, `URLRewrite`) | **Chosen.** One DNS name, one EgressPolicy destination and one gateway-token injection per agent regardless of how many Connections it uses; adding a Connection changes only gateway routes. Connection identity is explicit in the URL, so several Connections to the same origin with different credentials (inputs §1) never collide (cf. `05` I-8). |
| C. Istio ambient egress waypoint ([A] §4 C) | Later hardening (verified `source.identity`); requires a mesh the platform does not provide in MVP. |
| D. CONNECT proxy / TLS interception ([A] §4 D) | Excluded by ADR-003 (route mode has no path filtering or header injection; MITM not documented for Kubernetes). |

Consequences of B:

* Rule matching uses Gateway API `PathPrefix` on the prefixed path and a `URLRewrite` that
  replaces the matched prefix (`ReplacePrefixMatch`) and sets `hostname` to the origin host
  [GW]. An origin without rules is one `PathPrefix /c/<c>/<o>` match with no method (default
  allow); an origin with rules gets one route rule per console rule and nothing else (default
  deny). Regex/glob rules cannot be prefix-stripped reliably, hence `05` allows only prefixes
  (GAP-14). *(Revised 2026-12-12 round 8, `00` §20.5: `Exact` / `ReplaceFullPath` withdrawn —
  prefix only; rules are optional.)*
* `PathPrefix` matching is segment-wise [GW]; `05` defines console prefix semantics identically.
* Absolute URLs returned by origins (pagination `Link` headers, redirects to other hosts) do not
  go through the prefix; the generated prompt section tells agents to rewrite them (GAP-12).
* Most-specific-wins (FR-092; `00` §19.6 Q-49) is Gateway API precedence (Exact over longer
  prefix over shorter prefix) [GW] — no extra logic. *(Withdrawn 2026-12-12 round 8, `00`
  §20.5: rules only allow and the credential is per Connection, attached to the whole route, so
  which rule matches no longer changes what is injected.)*
* Every origin is `https://` (`00` §20.4): the Backend always originates TLS; there is no
  plain-HTTP external origin. (The in-cluster agent → gateway hop is unchanged.)

### 2.4 Per-agent authorization: gateway token per Runtime Agent

**Withdrawn (2026-12-14, owner decision A6, `00` §25):** no gateway tokens, no access policies,
no header strip. Per-agent authorization is the EgressPolicy grant of the Connection hostnames
(§2.3, §4). The text below is kept for history (SP-01/SP-02 facts).

1. **Generate.** When a Runtime Agent with egress is first needed, the adapter generates a
   256-bit random token on the save that first needs it and writes it via the CredentialStore
   library (`04` C5; ADR-005) to secret/ESO at
   `<secrets.remoteKeyPrefix>gateway-tokens/<a>`, property `token`. It is never in git.
   *(Revised 2026-12-12 r9, `00` §21.2, `02` FR-240:)* the same ESO-only rule as Credential
   values (§3.1.1) applies: the library writes a value Secret in the console namespace and, for a
   store outside Kubernetes, the adapter generates one PushSecret per token (one entry, one
   property, `deletionPolicy: Delete`); removing it deletes the entry (§2.3 item 5). The
   library never calls the provider.
2. **Agent side.** ExternalSecret `<a>-gw-token` (runtime namespace) materialises it; the agent's
   `EgressPolicy` destination for the gateway origin injects it ([K] §4
   `authentication.{header,prefix,secretKeyRef}`) as header `X-ADC-Gateway-Token`
   (Helm `runtime.egressGateway.tokenHeader`). kagent injection **replaces a placeholder header the
   client sends** ([K] §4: e.g. `Authorization: Bearer kagent-credential-injected`), so the
   generated prompt section instructs the agent to send
   `X-ADC-Gateway-Token: kagent-credential-injected` (VERIFY V-3: placeholder contract for a
   custom header with empty prefix). *(2026-12-12 G1, SP-02 — V-3 answered:)* for this
   destination the egress layer (Substrate's egress gateway) **replaces any value** the agent
   sends in `X-ADC-Gateway-Token` (placeholder, other value, empty; header name
   case-insensitive; duplicates collapse to one header) with the agent's token, and **adds
   nothing when the header is missing** (→ 401 at the gateway, item 3). The placeholder value is
   a convention, not checked. The agent cannot see the token (not in env or `/run/kagent`), choose
   another agent's token, or reach an origin directly: non-granted hostnames do not resolve,
   IP literals and other spellings of the gateway origin (e.g. `…svc:8080`) get
   `403 actor egress policy denied`. `git -c http.extraHeader` (§5.2) works as written. The token
   Secret must be in the runtime namespace (`secretKeyRef` is same-namespace) and is read under
   the platform's Substrate credential-provider grant for that namespace (`04` §9.5).
3. **Gateway side.** For each used Connection/GitRepository `<c>`, ExternalSecret
   `adc-gwkeys-<c>` (console namespace) materialises a Secret with **one key per Runtime Agent allowed
   to use `<c>`** (key = `<a>`, value = that agent's token). `AgentgatewayPolicy <c>-<o>-access`
   attaches `traffic.apiKeyAuthentication` with `secretRef` to that Secret and a header
   `location` ([A] §3; VERIFY V-4: Secret layout = one key per API key, and `location` shape as
   in BackendAuth). A token not in the set → 401 ([A] §2), so **authentication is the
   authorization**: an agent can use exactly the Connections attached to its Worker.
   *(2026-12-12 G1, SP-01 — V-4 answered on agentgateway v1.8.1:)* the layout above works:
   `traffic.apiKeyAuthentication {secretRef: {name: adc-gwkeys-<c>}, location: {header: {name:
   X-ADC-Gateway-Token}}}` (no `prefix`; `secretRef` has no `key` — the whole Secret is the key
   set); each data entry's value is a key (plain string; JSON `{"key": …}` / `{"keyHash":
   "sha256:…"}` also accepted); the entry **name is only a label** (not matched, and dropped by
   the controller — it reaches no log or span, SP-13). Missing, empty, wrong, prefixed or
   unlisted keys → **401** body `authentication failed`, the origin is not reached. Adding,
   removing or changing an entry takes effect in ≈ 0.3 s without a restart. A missing
   `adc-gwkeys-<c>` Secret **fails closed** (401; policy `Accepted`, reason `PartiallyValid`).
   A missing `<c>-<o>-access` **policy fails open** (the route answers requests without a key);
   how the adapter keeps a route from existing without its access policy is an open decision
   (`09` A-54). (Alternative seen working: one Secret per agent selected with
   `secretSelector.matchLabels`; not adopted, layout above unchanged.)
4. **Strip.** Each generated HTTPRoute rule removes `X-ADC-Gateway-Token` with a
   `RequestHeaderModifier` filter [GW] before forwarding, so the origin never sees it.
   *(2026-12-12 G1, SP-01:)* `apiKeyAuthentication` already removes the header itself; the
   filter is redundant but harmless and stays.
5. *(Admin action "rotate gateway tokens" and the hardening options — hashed keys (V-5), Istio
   ambient `source.identity`: Withdrawn (2026-12-11 r7: not requested).)*

---

## 3. Per-kind mapping tables

### 3.1 Credential slots → Secret references (+ ESO ExternalSecret per consumer namespace)

*Rewritten 2026-12-11 r7 (`00` §19.2).* Every credential slot (`05` §2.3) is resolved to a
(Secret name, key) in the consumer namespace:

| Slot holds | Consumer namespace (Secret must be there) | What the adapter generates | Secret / key written into the runtime object |
|---|---|---|---|
| `credentialRef: {id}` (Credential named `<cred>`) | Model → the runtime namespace; Connection / GitRepository binding and Endpoint → the console namespace (`00` §19.5) | `ExternalSecret adc-cred-<cred>` in that namespace (table below) | `adc-cred-<cred>` / `value` |
| `secretRef: {name: <s>, key: <k>}` | same | nothing; the console neither creates, reads, changes nor deletes `<s>` | `<s>` / `<k>` as given |

For a `secretRef` the console does not check that the Secret exists; a missing Secret is not
reported by the console (A-28). Both kinds of slot are injected exactly as stored; the console
computes no encodings (Design default (r7, not a product-owner decision), `05` DM-Q-24).

ESO `ExternalSecret adc-cred-<cred>` for a console Credential:

| Console field | Runtime object / field | Transform | Notes |
|---|---|---|---|
| `metadata.name` | `ExternalSecret.metadata.name`, `spec.target.name` [ESO] | `adc-cred-<cred>` | One per consumer namespace, created only where a consumer with `credentialRef` exists. |
| `spec.source.remoteRef.storeRef` | `spec.secretStoreRef.{kind,name}` [ESO] | copy | |
| `spec.source.remoteRef.key` | `spec.data[].remoteRef.key` [ESO] | copy | *(2026-12-12 G1, SP-15, I-06-8:)* a Kubernetes-backed store needs `adc-push-<cred-id>` here (a Secret name in the store's `remoteNamespace` = `<console-ns>`; `/` is rejected), not `<prefix>credentials/<id>`; a store outside Kubernetes (the MVP's) uses the key as is (ESO strips the store's path prefix). |
| `spec.type` | `spec.data[].remoteRef.property` [ESO] | `value` (*basic-auth `username` / `password`: Withdrawn (2026-12-11 r7: Design default (r7, not a product-owner decision), DM-Q-24)*) | *(2026-12-12 G1, SP-15:)* required — without it the Secret gets the whole entry as JSON; an unknown property gives `Ready=False`, `SecretSyncedError` and no Secret. |
| `spec.valueVersion` | annotation `force-sync` on the ExternalSecret [ESO] | `"<valueVersion>"` | Makes every consumer re-read a changed value. `refreshInterval` is left to the ESO default. *(2026-12-12 G1, SP-15, SP-07:)* verified: the re-read happens within 1 s of the annotation change (ESO re-reads on any label/annotation change; the name `force-sync` is a convention); without it the default 1 h refresh applies. Consumers then use the value without restart (GAP-20). ESO copies the ExternalSecret's labels and annotations onto the Secret; `creationPolicy: Owner` is the default. |
| binding `encoding: basic` | — | **Withdrawn (2026-12-11 r7: Design default (r7, not a product-owner decision), DM-Q-24)** — no ESO template keys `basic` / `basic.<user>`; a value needing an encoding is stored already encoded. | — |
| flags, description | — | not mapped | Console-only. |

*(Rows `remoteRef.properties`, `remoteRef.version`, `rotation.refreshInterval` and the `previous`
data key for rotation overlap: Withdrawn (2026-12-11 r7: not requested) — A-15, `00` §19.2.)*

Status back-mapping: Withdrawn (2026-12-11 r7: A-28).

#### 3.1.1 Console write, display and delete of a Credential value (ADR-005)

*Rewritten 2026-12-11 r7 (`00` §19.2, §19.6 D-Q-48).* Only console-managed values exist;
pre-existing values are used through `secretRef`. A Credential's value is stored in a Kubernetes
Secret in the cluster (`adc-push-<cred-id>`, written and read by the console — its only cluster
access besides ESO PushSecret use, `00` §19.6); for a store outside Kubernetes the PushSecret
manifest that refers to that Secret is committed to git under `generated/` with the Credential.
The Secret name and the remote key use the Credential's id, so a rename moves no value.

*Revised 2026-12-12 r9 (`00` §21.2; `02` FR-240, ADR-005):* ESO is the console's only interface
to the secret provider — the console never calls the provider, also not to delete. **One
PushSecret and one store entry per Credential:** each Credential's PushSecret has exactly one
`spec.data` entry, pushing the Secret key `value` to the entry `remoteRef.key` (property
`value`), and no other PushSecret writes that entry. Reason: ESO property pushes merge into an
existing entry, and on providers that delete single properties a deleted PushSecret leaves the
entry's other properties behind [ESO] (PushSecret guide, external-secrets.io/latest/guides/pushsecrets/). Every generated PushSecret sets
`spec.deletionPolicy: Delete` (default `None` keeps the provider entry [ESO]). Shape (field
names from the ESO PushSecret docs; API version and status: V-1, V-23):

```yaml
apiVersion: external-secrets.io/v1alpha1         # verified ESO 2.15 (V-1; 2026-12-12 G1, SP-15, SP-24)
kind: PushSecret
metadata: {name: adc-push-<id:github-webhook-secret>, namespace: <console-ns>, labels: <owner labels: Credential github-webhook-secret>}
spec:
  deletionPolicy: Delete                         # ESO deletes the provider entry when this PushSecret is deleted (r9)
  updatePolicy: Replace                          # ESO default
  # refreshInterval: ESO default (1h). G1 SP-15/SP-24: a changed value Secret is pushed only on a PushSecret change or refresh;
  # 2026-12-14 (00 §26.2 item 4, 09 A-59, A-60): the write-value commit bumps a force-sync annotation here; sync waves put this before the consumers' ExternalSecrets
  secretStoreRefs: [{kind: ClusterSecretStore, name: adc-store}]   # = Credential source.remoteRef.storeRef
  selector: {secret: {name: adc-push-<id:github-webhook-secret>}}  # value Secret written by the console
  data:                                          # exactly one entry (r9)
  - match:
      secretKey: value
      remoteRef: {remoteKey: adc/credentials/<id:github-webhook-secret>, property: value}   # = source.remoteRef.key
```

| Operation | Objects (console namespace) | Notes |
|---|---|---|
| Write (create, or a new typed/generated value) | CredentialStore writes Secret `adc-push-<cred-id>` (key `value`) in the cluster and bumps `valueVersion` (one commit, `05` §3.1). **Store outside Kubernetes:** the same commit contains (on create) the manifest of ESO `PushSecret adc-push-<cred-id>` [ESO], which refers to that Secret and pushes it to `remoteRef.storeRef` / `remoteRef.key` (`00` §19.6 D-Q-48; one per Credential, `deletionPolicy: Delete`, shape above — r9 `00` §21.2). **Kubernetes-backed store:** no PushSecret; `adc-push-<cred-id>` is the stored value (key mapping: I-06-8, V-1). *(2026-12-12 G1, SP-15, SP-24:)* create verified: the entry has the single property `value`, ESO marks it `managed-by: external-secrets` and the PushSecret is `Ready=True` in about 2 s. A **new value** in `adc-push-<cred-id>` is **not** pushed by ESO (it does not watch the Secret) until the PushSecret manifest changes (pushed within 0.4 s) or its refresh interval passes (default 1 h); with the manifest committed only on create the store and its consumers stay stale for up to 1 h. *(2026-12-14, `00` §26.2 item 4; `09` A-59, A-60 answered:)* the `write-value` commit also bumps a force-sync annotation on the PushSecret (this also clears a sticky `SourceDeleted`), and ArgoCD sync waves put the PushSecret before the consumers' ExternalSecrets. Each changed push is a new provider version (previous ones stay readable). `updatePolicy: IfNotExists` would never update; `Replace` stays. | PushSecret field names and status: V-1, V-23. *(G1: verified; status is one condition `Ready` — `True`/`Synced`, `False`/`Errored` (generic message, e.g. "set secret failed", "could not get source secret"), `False`/`SourceDeleted`; the console does not read it, A-28.)* |
| Display | The console API reads `adc-push-<cred-id>` and returns the value to a user permitted to set it (`05` DM-INV-09). | No extra object. *(Reveal ExternalSecret/Secret `adc-reveal-<cred>`, audit handling, time limits: Withdrawn (2026-12-11 r7: not requested) — A-24, A-36.)* |
| Delete | CredentialStore deletes `adc-push-<cred-id>`; the same commit removes the PushSecret and `adc-cred-<cred>` ExternalSecret manifests (`05` DM-INV-24). **Store outside Kubernetes** (*revised 2026-12-12 r9, `00` §21.2*): when ArgoCD prunes the PushSecret, ESO deletes the remote entry because the PushSecret has `spec.deletionPolicy: Delete` [ESO]; the console never deletes it through the provider (*superseded: "or the provider"*). Not documented by ESO, checked by SP-24 (V-23): the value Secret is already gone when the PushSecret is pruned; finalizers; whether the provider's delete removes the entry or only its latest version (a key/value store with versions may soft-delete). *(2026-12-12 G1, SP-24, on the MVP's provider:)* ESO adds finalizer `pushsecret.externalsecrets.io/finalizer` and on deletion removes the **whole** entry (data and metadata, all versions — no soft delete) in under 1 s, whatever the order of deleting the value Secret and the PushSecret; if the store is unreachable the PushSecret stays terminating and the delete completes when it returns (nothing orphaned). Re-creating a Credential with the same key starts at version 1. Removing a `spec.data` entry also deletes its entry (not used by the design). Deleting `adc-push-<cred-id>` **alone** while the PushSecret stays also deletes the entry at the next reconcile (`Ready=False`, `SourceDeleted`, sticky until the PushSecret changes) — owner decision `09` A-62. Two PushSecrets on one entry are not detected by ESO (flapping versions; deleting either removes the entry), so one PushSecret per entry is kept by the generator. | A Credential in use cannot be deleted (`00` §19.6 Q-46, `05` DM-INV-44). |

### 3.2 Model → kagent ModelConfig (+ inference credential)

*Rewritten 2026-12-11 r7 (`00` §19.3 A-30, §19.4; replaces the r3–r6 effort mapping and the
§18.1 effort list).* The Model maps to one kagent `ModelConfig`. Only fields that have a value
in `Model.spec.fields` are written; nothing else is added (no agentgateway LLM route, `00` §18.2).
Field facts: research `kagent-modelconfig.md` (kagent @ f5926c88, abbreviated [KM]).
*Revised 2026-12-12 r9 (`00` §21.7, §21.8):* the MVP maps the `anthropic` provider only; the
`bedrock` and `openAI` rows and cells below are **post-MVP** and kept for then (Bedrock not tested
for the MVP; SP-37, SP-38 deferred).

| Console field | Runtime object / field | Transform | Notes |
|---|---|---|---|
| `metadata.name` | `ModelConfig.metadata.name` | `adc-model-<m>` | One per Model used by ≥ 1 Runtime Agent. |
| `spec.provider` | `ModelConfig.spec.provider` ([KM] common fields) | `anthropic` → `Anthropic`; `bedrock` → `Bedrock`; `openai` → `OpenAI` | Provider block: `anthropic`, `bedrock`, `openAI`. MVP: `anthropic` only; `bedrock`, `openai` post-MVP (`00` §21.7, §21.8). |
| `spec.modelId` | `ModelConfig.spec.model` | copy | Listed in Helm `models.providers.<provider>.models` (`05` DM-INV-41). |
| `spec.baseUrl` | `anthropic.baseUrl`; `openAI.baseUrl` ([KM] Anthropic, OpenAI tables); `bedrock`: **unknown** — `BedrockConfig` has no base-URL field ([KM] Bedrock table) | copy | Bedrock: GAP-39. kagent adds the base URL's origin to the agent's egress destinations itself ([K:go/core/internal/translator/adkconfig/builder.go:295-316]); together with `egressPolicyRefs`: GAP-17 / V-13. Also shown on the Worker, taken from the Model object (A-30, `05` §5). |
| `spec.credentialRef` | `ModelConfig.spec.apiKeySecret: adc-cred-<cred>`, `apiKeySecretKey: value` ([K] §3) + `ExternalSecret adc-cred-<cred>` in the runtime namespace (§3.1) | — | kagent injects the value for the provider origin (Anthropic `x-api-key`, [K:go/core/internal/translator/credentials.go:263-267]). Bedrock: unknown whether `apiKeySecret` is used (GAP-39). |
| `spec.secretRef` | `ModelConfig.spec.apiKeySecret: <name>`, `apiKeySecretKey: <key>` | copy | The Secret must be in the runtime namespace (kagent refs are same-namespace, [K] §3). |
| `spec.fields.<name>` | `ModelConfig.spec.<block>.<name>` (`.` in `<name>` = nesting, e.g. `bedrock.guardrail.identifier`) | copy; `decimal` values as strings (kagent types `temperature`, `topP` etc. as strings); `json` (`additionalModelRequestFields`) as the object | Only non-empty fields; an absent field leaves the kagent default ([KM] "Default" column). kagent's own validation (e.g. `maxTokens` XOR `maxCompletionTokens`) is reported via ModelConfig `Accepted=False` (§8). |
| `spec.fields.{stream, defaultHeaders, tls.disableVerify}` (Helm `models.commonFields`, *new r7, `00` §19.6 Q-53*) | `ModelConfig.spec.stream`, `spec.defaultHeaders`, `spec.tls.disableVerify` ([KM] common fields) | copy | Only when set; an absent field leaves the kagent default (`stream` true). *(Constant `stream: true`: replaced r7.)* *(2026-12-14 G1, SP-34:* all three exist in the CRD with these types and defaults; `defaultHeaders` is an object of **string** values (other value types are rejected by the API server); `tls.disableVerify` is stored but does not change origin certificate verification — Substrate's egress gateway verifies the origin itself; whether it stays offered: `09` A-69.) *(2026-12-14, owner B2, inputs §26.2 item 2:* `tls.disableVerify` is not shipped in `models.commonFields`, `09` A-69 withdrawn.)* |
| flags, description | — | not mapped | |

**Fields per provider shipped in the chart** (Helm `models.providers.<provider>.fields[]`, `05`
§3.2.1; = what [KM] lists for each provider block, without `baseUrl`):

| Provider block | Fields (type; kagent default) | Notes from [KM] |
|---|---|---|
| `anthropic` | `maxTokens` (integer; 8192 at runtime; *revised 2026-12-12 round 8, `00` §20.19:* no chart default — left blank, it is not written to the ModelConfig and the runtime default 8192 applies, `09` A-71), `temperature` (decimal), `topP` (decimal), `topK` (integer), `promptCaching` (boolean; false), `cacheTTL` (`5m`\|`1h`; `5m`) | No thinking/effort, stop-sequence or timeout field. *(2026-12-14 G1, SP-34, CRD `v1alpha3`, `test/spikes/sp-34/RESULTS.md`:* confirmed — same names, types, enum values and defaults, nothing else in the block besides `baseUrl`; decimals are strings without a pattern and integers have no minimum (no range check by the CRD); each field reaches the request (`max_tokens`, `temperature`, `top_p`, `top_k` as numbers, `cache_control` with `ttl`). An unset `maxTokens` is sent as `max_tokens: 8192` by the runtime (`09` A-71). The Anthropic API rejects `temperature`, `topP`, `topK` for every shipped model id (`09` A-68).) *(2026-12-14, owner B2, inputs §26.2 item 2:* `temperature`, `topP` and `topK` are not shipped, `09` A-68 withdrawn.)* |
| `bedrock` (**post-MVP**, `00` §21.7) | `region` (string; required in the block, default `AWS_REGION`; marked `required` with a chart default, `00` §19.6 Q-52), `additionalModelRequestFields` (json; passed to Converse as-is), `promptCaching` (boolean; false), `cacheTTL` (`5m`\|`1h`; `5m`), `guardrail.identifier`, `guardrail.version` (strings; required together), `guardrail.trace` (`disabled`\|`enabled`\|`enabled_full`; `disabled`), `readTimeout` (integer s; 30 min), `connectTimeout` (integer s) | No maxTokens/temperature/topP in the CRD; sampling or thinking only via `additionalModelRequestFields`. Whether Converse accepts `{"thinking":{"type":"adaptive"},"output_config":{"effort":…}}` is not determined ([KH] "Bedrock path"). |
| `openAI` (**post-MVP**, `00` §21.8) | `organization` (string), `temperature`, `topP`, `frequencyPenalty`, `presencePenalty` (decimal), `maxTokens`, `maxCompletionTokens`, `seed`, `n`, `timeout` (integer; timeout 30 min), `reasoningEffort` (`none`\|`minimal`\|`low`\|`medium`\|`high`\|`xhigh`), `apiFormat` (`chatCompletions`\|`responses`; `chatCompletions`) | `organization` is not used by the kagent Go ADK harness (env name mismatch); `frequencyPenalty`, `presencePenalty`, `seed`, `n` are used with `chatCompletions` only; `reasoningEffort` is sent as `reasoning_effort` / `reasoning.effort` (V-31); supported values vary by model. |

*(Withdrawn 2026-12-11 r7, superseded by `00` §19.4: the "Effort mapping per provider" table,
adapter capability `effortValues`, `models.available[].efforts[]`, the `maxTokens` →
`maxCompletionTokens` translation for OpenAI, `Model.status.unappliedSettings` /
`SettingsApplied`; providers other than the three are not offered.)*

**Upstream path for Anthropic thinking / effort ([KH] Q2, Q5; product owner's plan, external
dependency).** kagent's `AnthropicConfig` has no thinking/effort field and the Go ADK drops
thinking blocks (GAP-01). The product owner plans an upstream kagent PR that adds the fields and
preserves/replays thinking blocks ([KH] Q2 "Smallest change"). When it lands, installers add the
new fields to `models.providers.anthropic.fields[]`; no console object or adapter mapping changes
(fields are copied by name).

#### 3.2.1 Future option: per-Model LLM route through agentgateway — Withdrawn

**Withdrawn (2026-12-10 r6: `00` §18.2).** V-16…V-18 stay withdrawn.

### 3.3 Prompt → kagent prompt-library ConfigMap

| Console field | Runtime | Transform | Notes |
|---|---|---|---|
| `metadata.name` | `ConfigMap.metadata.name` | `adc-prompt-<p>` | Label `kagent.dev/prompt-library: "true"` ([K] §5; it is a label, not an annotation). |
| `spec.text` | `ConfigMap.data.prompt` | trailing newlines trimmed | Included verbatim; included text is **not** re-rendered ([K] §5), so `{{` in user text is inert. |
| `spec.description` | annotation `console.adc.dev/description` | copy | kagent has no prompt description ([K] §5); our own annotation is harmless. |
| flags | — | not mapped | *(`spec.format`: Withdrawn 2026-12-12 round 8, `00` §20.16 — a Prompt has no format field.)* |

Generated only while ≥ 1 Worker with ≥ 1 Runtime Agent references the Prompt.

The per-Worker ConfigMap `adc-worker-<w>` (§5.1) carries the same label
`kagent.dev/prompt-library: "true"`, so the kagent UI lists it next to the Prompts
(*added 2026-12-15, owner request, adc-6yi.10*). The label only controls visibility in
kagent's PromptTemplate API; the AgentTemplates use the ConfigMaps as data sources with or without
it ([K] §5). kagent v1.1.0-beta1 reads no annotation for display (the PromptTemplate API returns
name, keys and data only), so none is set for kagent.

### 3.4 Connection → agentgateway (egress only)

*Revised 2026-12-10 r2 (`00` §14.1, §14.2):* Connection is **outbound only**; inbound moved to
the Endpoint kind (§3.7, §6). The `inbound.*`, `inbound.webhookIdMode` and `connectorRef` rows
are **withdrawn** (inbound → Endpoint; no Connector catalog).

| Console field | Runtime object / field | Transform | Notes |
|---|---|---|---|
| `egress.origins[o]` | `AgentgatewayBackend <c>-<o>`: `spec.static.{host,port}` ([A] §2) | parse origin; port default 443 | Generated only when ≥ 1 Runtime Agent uses `<c>`. |
| `origins[o]` host | `AgentgatewayBackend.spec.policies.tls.sni` ([A] §2) | host | TLS origination with the container's trusted CA roots (`00` §19.6, `05` DM-Q-25 closed). *(Rows `tls.sni`, `tls.caBundleRef`, `tls.insecureSkipVerify`: Withdrawn (2026-12-11 r7: not requested).)* |
| `origins[o]` | `HTTPRoute <c>-<o>`: `parentRefs: [{name: adc-egress, sectionName: http}]` [GW] | — | No `hostnames` (path-prefix scheme). *(Revised 2026-12-14, A6, §2.3:)* `hostnames: [<gw>-<c>.<console-ns>.svc.cluster.local]`; every match path below is `/<o>…` instead of `/c/<c>/<o>…`. |
| (Connection used) (*new 2026-12-14, A6*) | `Service <gw>-<c>` (ClusterIP, selector `gateway.networking.k8s.io/gateway-name: <gw>`, port `http` = targetPort = listenerPort) | one per Connection | §2.3. |
| `origins[o]` with **no rules** (*new 2026-12-12 round 8, `00` §20.5*) | `HTTPRoute.spec.rules[]`: exactly one rule `name: all`, one `matches[]` entry `path {type: PathPrefix, value: /c/<c>/<o>}` with **no** `method` | default allow: every method on every path of the origin | No collision with rule ids: the origin has no rules. |
| `rules[r]` (origin with ≥ 1 rule) | `HTTPRoute.spec.rules[]`: **one route rule per method** of the rule, `name: <r-id>-<method in lower case>` (the hidden rule `id`, `05` §3.3) [GW] | each with exactly one `matches[]` entry `path {type: PathPrefix, value: /c/<c>/<o><path>}`, `method`, and the filters below | Default deny: a request matching no rule gets 404 ([A] §2). *(Revised 2026-12-12 round 8, `00` §20.5: `type: Exact` and rule names withdrawn — prefix only, the rule id names the route rule.)* *(Corrected 2026-12-12 G1, SP-39: was "one rule `<r-id>` with one `matches[]` entry per method"; the Gateway API v1.7.0 CRD rejects a rule with `URLRewrite ReplacePrefixMatch` unless it has exactly one `PathPrefix` match.)* |
| `rules[r].path` | `filters[]: URLRewrite {hostname: <host>, path: ReplacePrefixMatch <path>}` [GW] | Prefix `/` and the no-rules rule `all` → `ReplacePrefixMatch: /` | *(`ReplaceFullPath` for Exact rules: Withdrawn (2026-12-12 round 8, `00` §20.5).)* |
| (always) | `filters[]: RequestHeaderModifier {remove: [X-ADC-Gateway-Token]}` [GW] | | §2.4 step 4. **Withdrawn (2026-12-14, A6).** |
| `rules[r]` / rule `all` | `backendRefs: [{group: agentgateway.dev, kind: AgentgatewayBackend, name: <c>-<o>}]` ([A] §2) | | |
| `origins[o].credential` (one optional credential per origin, *changed 2026-12-16, `00` §31*; was `credential`, one per Connection, *rewritten 2026-12-12 round 8, `00` §20.5, §20.21*) | per origin `<o>` that has a credential: `AgentgatewayPolicy <c>-<o>-cred`: `targetRefs [{kind: HTTPRoute, name: <c>-<o>}]` (whole route, no `sectionName`), `backend.auth.secretRef {name, key}`, `backend.auth.location.header {name, prefix}` ([A] §2) | `credentialRef` → `adc-cred-<cred>` with key `value`; `secretRef` → `<name>` / `<key>` as given (§3.1); `prefix` = format text before `{{value}}`; the value is injected as stored (DM-Q-24); from that origin's binding; none for an origin without `credential` (*2026-12-16, `00` §31; was: identical on every origin of the Connection, none when `credential` is absent*) | Sent on every request to that origin only (*2026-12-16, `00` §31; was: to every origin of the Connection*). `in: query` → query `location` (field name unknown, V-7; GAP-13). *(2026-12-12 G1, SP-19 — V-7 answered:)* `in: query` → `backend.auth.secretRef {name, key}` + `backend.auth.location.queryParameter {name: <binding name>}` (no `prefix` for query: only `format: "{{value}}"` can be expressed); every client parameter of that name is removed and the stored value appended last, form-urlencoded (whitespace trimmed); with a query location the gateway re-serialises the whole client query form-style (header locations pass it byte for byte). *(2026-12-14, `00` §25.4, §26.2 item 3; `09` A-56:)* `in: query` is **offered** on these terms; documented limitations: only `format: "{{value}}"`, the gateway re-encodes the whole client query, and the value may show in traces. *(2026-12-12 G1, SP-01:)* `secretRef.key` must always be written (without it agentgateway reads key `Authorization` and, if absent, injects an empty `Bearer `). A missing credential Secret or key does not block the request: it is forwarded with an **empty** credential (header, query and the Basic scheme alike; policy `Accepted`, reason `PartiallyValid`) — accepted, nothing is built (`09` A-54; `00` §26.1 item 6, §25.3). *(Superseded: `rules[r].credentialBinding` → per-rule `AgentgatewayPolicy <c>-<o>-<r>-cred` with `sectionName: <r>`; withdrawn 2026-12-12 round 8, `00` §20.5.)* |
| attached Workers' Runtime Agents | **Withdrawn (2026-12-14, A6):** nothing on the Gateway; the agents' EgressPolicies list `<gw>-<c>` (§4). *(Former:)* `AgentgatewayPolicy <c>-<o>-access`: `traffic.apiKeyAuthentication {secretRef: adc-gwkeys-<c>, location: header X-ADC-Gateway-Token}` ([A] §3) + `ExternalSecret adc-gwkeys-<c>` | keys = Runtime Agent ids | §2.4. *(2026-12-12 G1, SP-01: verified; `location: {header: {name: X-ADC-Gateway-Token}}` without `prefix`; the policy and the credential policy coexist on one route.)* |
| `description` | — (prompt only) | copied into the generated `connections` prompt section (§5.2) | |
| flags | — | not mapped | |

*Note 2026-12-16 (`00` §31; checked against kagent `go/api/v1alpha3/egresspolicy_types.go` and
`docs/architecture/egress-policies.md`, pinned v1.1.0-beta1; no decision needed now):* for the
planned move from the agentgateway egress to kagent's path-based EgressPolicy (about kagent 1.2,
`00` §25.3), each Connection origin maps 1:1 onto an EgressPolicy destination `{origin,
authentication {header, prefix, secretKeyRef}}`: `origin` → `origin`; `in: header` + `name` →
`header`; the text of `format` before `{{value}}` → `prefix`; `credentialRef` / `secretRef` →
`secretKeyRef` (a Secret in the EgressPolicy's namespace, i.e. the runtime namespace: the
ExternalSecret `adc-cred-<cred>` moves there, which §3.1 already supports per consumer
namespace). Outside the Connection model: (1) `in: query` has no kagent counterpart (header
only); (2) kagent allows one credential per origin + header **per agent**, so two Connections of
one Worker that reach the same origin with different credentials conflict
(`EgressGrantConflict`; e.g. three GitHub Connections with three tokens on
`https://api.github.com`), which the per-Connection hostnames (§2.3) keep apart today; (3)
kagent replaces a placeholder header the client must send and does not add a missing one, so the
connections prompt section (§5.2) would then have to name the header per origin.

### 3.5 GitRepository → its derived egress + clone instructions

*Rewritten 2026-12-12 r8 (`00` §20.6–§20.12, §20.21; `05` §3.4; ADR-014; supersedes the r2
paragraph and table below where they conflict):* a GitRepository has **one remote URL** and no
`egress`. The adapter derives one origin and one rule from `url` and translates them with the
§3.4 table, with `<c>` = GitRepository name and the fixed origin name `<o>` = `git` (the
GitRepository has no user-named origin):

| Console field | Runtime | Transform | Notes |
|---|---|---|---|
| `url` origin (`https://host[:port]`) | `AgentgatewayBackend <c>-git` (TLS origination, §3.4 rows 1–2), `HTTPRoute <c>-git`, ~~`AgentgatewayPolicy <c>-git-access`, `ExternalSecret adc-gwkeys-<c>`~~ (withdrawn 2026-12-14, A6), `Service <gw>-<c>` (*new 2026-12-14, A6*) | as §3.4 | HTTPS only (`00` §20.4). |
| `url` path (derived rule, `00` §20.7, §20.11) | `HTTPRoute <c>-git` `spec.rules[]`: two rules `name: git-get` / `name: git-post`, each with one `matches[]` entry `path {type: PathPrefix, value: /c/<c>/git<path of url>}` + `method: GET` / `method: POST`, and `URLRewrite ReplacePrefixMatch <path of url>` (*corrected 2026-12-12 G1, SP-39:* was one rule `git` with two matches, rejected by the Gateway API v1.7.0 CRD, §3.4) | fixed; not shown or edited | Covers `…/info/refs?service=…` (GET), `…/git-upload-pack`, `…/git-receive-pack` (POST). No read-only variant: push is allowed by the route and decided by the token's scopes. Everything else is default deny. |
| `auth` absent | no credential policy | — | e.g. public repository. |
| `auth.scheme: bearer` | `AgentgatewayPolicy <c>-git-cred`: `backend.auth.secretRef`, `location.header {name: Authorization, prefix: "Bearer "}` | value as stored | As a Connection credential (§3.4). |
| `auth.scheme: header` | same policy, `location.header {name: <headerName>, prefix: <format text before {{value}}>}` | value as stored | e.g. GitLab `PRIVATE-TOKEN` / `{{value}}`. |
| `auth.scheme: basic` + `username` | header `Authorization: Basic base64(<username>:<value>)` | ~~unknown — spike required~~ *(answered 2026-12-12 G1, SP-39: yes; next column)* (`09` group B, `02` Q-59): whether agentgateway can build this header from the stored token and the username | *(Before SP-39:)* no mapping is designed until the spike reports; the console computes no encoding (`05` DM-Q-24). *(2026-12-12 G1, SP-39 — V-34 answered, yes; agentgateway v1.8.1 has no native backend Basic option:)* one `AgentgatewayPolicy <c>-git-cred` (targets the whole `HTTPRoute <c>-git`) with `backend.auth {secretRef: {name, key}, location: {header: {name: X-ADC-Git-Token}}}` (token as stored, no prefix) and `backend.transformation.request {set: [{name: Authorization, value: '"Basic " + base64.encode(bytes("<username>:" + request.headers["x-adc-git-token"]))'}], remove: [X-ADC-Git-Token]}` — the gateway encodes at request time, the console only writes the username (DM-Q-24 holds). It **must** be the backend phase (`spec.backend.transformation`): a traffic-phase transformation runs before `backend.auth`, builds nothing and leaks the token to the origin. A client `Authorization` is overwritten; rotation is live. How the username enters the policy — a CEL string literal (escaping `"` / `\` or a restricted character set) or a header set by an HTTPRoute `RequestHeaderModifier` and removed by the transformation (both worked) — is an open design choice. Missing Secret → sends `Basic base64("<username>:")` (`09` A-54; accepted 2026-12-14, nothing built, `00` §26.1 item 6). Real git against GitHub / Gitea with a real token: V-40. |
| `auth.credentialRef` / `auth.secretRef` | `ExternalSecret adc-cred-<cred>` in the console namespace (key `value`) / the named Secret | §3.1 | |
| `auth.adminRelate` | — | not mapped | Console permission only (`00` §20.1). |
| `url` | agent-facing clone URL (derived, `05` §5) = `<runtime.egressGateway.baseUrl>/c/<c>/git<path of url>` *(2026-12-14, A6:* `http://<gw>-<c>.<console-ns>.svc.cluster.local:<listenerPort>/git<path of url>`; route match `PathPrefix /git<path of url>`*)* | console | Used in the instructions. |
| (Helm `gitRepositories.cloneRoot`, `00` §20.9) + `metadata.name` | `.Directory` = `<cloneRoot>/<c>` in key `git.<c>` of ConfigMap `adc-worker-<w>` | console template rendering (§5.2) | No per-object directory or template field. A rename changes the directory. |
| (every GitRepository form) | — | console UI reminder only | `00` §13.9 / §20.11: branch rules / token scope decide what the agent can push. |
| (future) | `Agent.spec.workspace.repositories[]` (unchanged from the table below) | §5.4 | Not used in MVP (GAP-04). |

*Superseded (r2–r7; rows `egress.*`, `cloneInstructions.*` and the receive-pack reminder
detection read "Withdrawn (2026-12-12 r8: `00` §20.6, §20.9, §20.11)"):*

*Revised 2026-12-10 r2 (`00` §14.3):* a GitRepository is a **thin shell over a Connection**: its
own `egress` (same `EgressSpec` as a Connection, `05` §3.4) is translated **exactly like a
Connection** with the §3.4 table (`<c>` = GitRepository name), and the GitRepository adds only
the clone instructions. Withdrawn (2026-12-10 r2): access modes (`ro-git`, `ro-api`,
`rw-branch`) and the rules derived from them (`DeriveGitEgress`, `extraRules`),
`defaultBranch`, `branchPrefixTemplate` and every `kagent/<worker>/…` branch convention;
per-Runtime-Agent `git.<c>.<m>` keys.

| Console field | Runtime | Transform | Notes |
|---|---|---|---|
| `egress.*` | same objects as §3.4 (`AgentgatewayBackend <c>-<o>`, `HTTPRoute <c>-<o>`, `AgentgatewayPolicy <c>-<o>-access` / `-<r>-cred`, `ExternalSecret adc-gwkeys-<c>`, `adc-cred-<cred>` in the console namespace) | §3.4 | Git smart-HTTP needs the routes the admin lists (e.g. `info/refs` GET, `git-upload-pack` POST; `git-receive-pack` POST only if pushing is intended). |
| `url` | agent-facing clone URL (derived, `05` §5; *not a status field, revised 2026-12-11 r7, A-28*) = `<runtime.egressGateway.baseUrl>/c/<c>/<o><path of url>` where `<o>` is the origin that contains `url` (`05` §3.4 CEL rule) | console | Used in the instructions. |
| `cloneInstructions.directory`, `cloneInstructions.template` | key `git.<c>` in ConfigMap `adc-worker-<w>` (one per Worker, identical for all its Runtime Agents), included in each AgentTemplate `systemPrompt` | console template rendering (§5.2) | MVP workaround (FR-112). Assumes `git` in the harness image (present, §5.2.1). |
| (save of a GitRepository whose rules allow `git-receive-pack`) | — | console UI reminder only | `00` §13.9 reminder kept (`00` §14.2): configure branch rules / token scope in the repository; nothing is enforced by the console or the routes. |
| (future) | `Agent.spec.workspace.repositories[]` `{url, ref, credentialRef}` ([K] §4) | §5.4 | Not used in MVP: max 1 repo, no fetch at session start (GAP-04). |

### 3.6 Worker → kagent Agent / AgentTemplate / EgressPolicy (per Model) + inbound routes

| Console field | Runtime field | Transform | Notes |
|---|---|---|---|
| `metadata.name` × `modelRefs[m]` | `Agent.metadata.name`, `AgentTemplate.metadata.name` | `<w>-<m>` (Runtime Agent id) | FR-071; e.g. `review` × [`alpha`, `beta`] → `review-alpha`, `review-beta` (`00` §16.2). |
| `modelRefs[m]` | `AgentTemplate.spec.modelConfig.name` ([K] §2) | `adc-model-<m>` | |
| (default template) | all `AgentTemplate.spec` fields not owned by the console (`tools`, `skills`, `plugins`, `outputSchema*`) | copied from the single default AgentTemplate (§3.6.1) | Platform-configured MCP tools and Skills (`00` §13.2); not editable in the console. |
| `description` | `AgentTemplate.spec.description` ([K] §2) | copy | |
| `systemPrompt[]` | `AgentTemplate.spec.promptTemplate.dataSources[]` + `spec.systemPrompt` with `{{include "<cm>/<key>"}}` lines ([K] §5) | §5.1 | Inline text goes to ConfigMap `adc-worker-<w>`, never literally into `systemPrompt` (template-injection safety). |
| (generated sections) | keys `connections`, `git.<c>` in `adc-worker-<w>` | §5 | |
| (Helm `runtime.kagent.harness.name`, proposed key; default `adc-kagent`) | `Agent.spec.harnessRef.name` ([K] §2, **immutable**) | constant for all Workers | *Revised 2026-12-10 r2 (`00` §14.5, §15.5):* **one harness for all Workers**, set in Helm; the Harness object is rendered by the chart with this project's own image (§5.2.1). The Worker has no harness field. Because the name is stable, an image change updates the Harness spec only and never recreates Agents. `runtime.harnessProfile` and the per-Worker override: **Withdrawn (2026-12-10 r2: harness override not in MVP)**. |
| `runtime.templateProfile` | — | — | **Withdrawn (2026-12-10: replaced by the default AgentTemplate, `00` §13.2).** |
| — | `Agent.spec.template.ref.name` ([K] §2) | `<a>` | Separate AgentTemplate (not `inline`) so the template revision is inspectable and diffable on its own. |
| `connectionRefs`, `gitRepositoryRefs` | `Agent.spec.egressPolicyRefs: [{name: <a>-egress}]` ([K] §2, max 16) | one EgressPolicy with one destination (gateway) *(2026-12-14, A6: one destination per Connection/GitRepository hostname `<gw>-<c>`, §4)* | Omitted if the Worker has no Connections/GitRepositories (deny-all except the model origin kagent derives itself, GAP-17). *(2026-12-12 G1, SP-03 — GAP-17 resolved:)* with or without `egressPolicyRefs`, kagent compiles a **base set** per Agent revision — the Model `baseUrl` origin (with the `x-api-key` binding from `apiKeySecret`), `https://api.anthropic.com:443` for every Anthropic Model (even when `baseUrl` points elsewhere), the kagent A2A origin and the OTel endpoint — plus the origins of default-template MCP tools (§3.6.1); EgressPolicy destinations are added on top (union). Everything else is denied (hostname does not resolve; IP literal → `403 actor egress policy denied`). The console adds nothing for the Model. Tool code can call the Model origin and gets the real key injected over any `x-api-key` value it sends (it never sees the key): accepted for the MVP, no mitigation built (`09` A-55; `00` §26.1 item 2). |
| same | ~~key `<a>` in `adc-gwkeys-<c>` for each used `<c>`~~ | §2.4 | Withdrawn (2026-12-14, A6). |
| `endpointRefs[e]` (*new 2026-12-10 r2*, `05` §3.6) | rule `ep-<e>` in agentgateway `HTTPRoute <a>-inbound` (console namespace) for every enabled `<e>`; route entries `(<e>, <a>)` in the proxy routing table `adc-inbound-routes` | §6.3, §6.5 | One route per (Endpoint, Runtime Agent) subscription; nothing in kagent ([K] §6: no inbound trigger). A disabled Endpoint produces no rule and no route entry (404 at the proxy). |
| `endpointRefs[e]` × enabled sides | — (console display only, computed from git and Helm values, `05` §5; *the `Worker.status` field: Withdrawn (2026-12-11 r7: A-28)*) | `<side base URL>/<e>/<a>` (§6.6) | Shown per Runtime Agent and subscribed Endpoint (UC-18). |
| `connectionRefs[inbound]`, `invocationMode` | — | — | **Withdrawn (2026-12-10 r2/r4: inbound moved to Endpoint; the Worker has no invocation-mode setting — the caller picks the mode per request, §7).** |
| `maxConcurrentInvocations` | — | — | **Withdrawn (2026-12-11 r7: not requested) — A-18.** |
| `modelRefs[m]` → Model `baseUrl` | — (console display only, taken from the Model object; *the `Worker.status` field: Withdrawn (2026-12-11 r7: A-28)*) | copy | Informational message on the Worker page with the note that these APIs are permitted for the Worker's agents (A-30, *new r7*). |
| flags | — | not mapped | |

#### 3.6.1 Default AgentTemplate (platform MCP tools and Skills) and the merge rule

*New (2026-12-10, `00` §13.2, ADR-008); revised r2: a **single** default template (single
harness).* MCP tools and Skills are preset by the platform and are not editable in the console.
kagent has no template inheritance: `Agent.spec.template` is exactly one of `inline` / `ref`,
and AgentTemplateSpec has no base/extends field ([K] §2; grep `extends|inherit|base` in
[K:go/api/v1alpha3/agenttemplate_types.go] finds none). The adapter therefore merges:

* **Source:** the default AgentTemplate named by Helm `runtime.kagent.defaultTemplate.name`
  (proposed key, default `adc-default-kagent`), rendered by the console Helm chart from values
  (`runtime.kagent.defaultTemplate.spec`, proposed; `04` owns the schema) into the runtime namespace —
  same namespace as the generated templates, because `RemoteMCPServer` refs, prompt data
  sources and template refs are same-namespace ([K] §2, §5). Any `RemoteMCPServer` it
  references is platform-provided in the runtime namespace. *(The per-harness-profile map
  `runtime.kagent.harnessProfiles.<profile>.template` / `defaultTemplates.<name>`: Withdrawn
  2026-12-10 r2.)*
* **Merge rule** (generated `AgentTemplate <a>` = default spec, then console fields applied):

| AgentTemplateSpec field ([K] §2) | Owner | Rule |
|---|---|---|
| `modelConfig` | console | always `adc-model-<m>`; a value in the default is ignored |
| `description` | console | Worker `description`; default used only if the Worker has none |
| `systemPrompt` / `systemPromptFrom` | console | always the generated include lines (§5.1); a default `systemPrompt`/`systemPromptFrom` is ignored (*warning `DefaultTemplateFieldIgnored` on the Worker: Withdrawn (2026-12-11 r7: A-28)*; platform-wide instructions belong in a Prompt that admins attach, or in a Skill) |
| `promptTemplate.dataSources` | both | default's entries first (kept verbatim, available e.g. to Skills), then the console's entries; aliases must not collide (console aliases are `adc-…`). kagent allows at most 20 entries ([K] §5); more are rejected by kagent (not reported by the console, A-28). *(Console-side check DM-INV-21: Withdrawn (2026-12-11 r7: not requested) — A-26.)* |
| `tools`, `skills`, `plugins` | platform | copied verbatim from the default; never changed by the console *(read-only presets panel on the Worker page: Withdrawn (2026-12-11 r7: not requested) — A-16)* |
| `outputSchema` / `outputSchemaFrom` / `outputSchemaStrict` | platform | copied verbatim |
| any field added by a later kagent version | platform | copied verbatim (the adapter copies unknown fields as raw JSON) |

* **Change propagation:** *(the adapter watching the default template and regenerating every
  dependent AgentTemplate: Withdrawn (2026-12-11 r7: A-28).)* A change of the default template
  arrives with a Helm upgrade, which restarts the console; on start-up the console regenerates
  all generated manifests and commits any difference (Design default (r7, not a product-owner decision), `02` Q-56, FR-139).
* **Egress for tools/skills:** MCP servers and skill sources (OCI/git/S3) the default template
  references must be reachable by the agent. kagent adds the URLs of MCP tools (HTTP and SSE)
  to the agent's egress destinations itself
  ([K:go/core/internal/translator/adkconfig/builder.go:295-302]); for skill/plugin sources
  (fetched at preparation) and for the combination with `egressPolicyRefs` this is not
  verified — GAP-28. *(2026-12-12 G1, SP-27 on kagent v1.1.0-beta1 — GAP-28 resolved:)*
  * **MCP tools** (`RemoteMCPServer`, HTTP/SSE) in the default template work for every Worker,
    with or without Connections: kagent adds their origin to the Actor's allow-list and merges it
    with the `egressPolicyRefs` grant. The calls go through Substrate's egress, not through
    `adc-egress`, and the origin is reachable by **any** agent code (e.g. `wget`), not only by the
    MCP client — accepted for the MVP, no mitigation built (`09` A-55; `00` §26.1 item 2).
  * **Skills / plugins must be OCI images** (digest-pinned; pulled and mounted by Substrate with
    the WorkerPool's registry credentials; the agent needs no registry egress). **git and S3
    sources do not work** with or without Connections: they are fetched while the golden runtime
    is prepared, whose egress holds only the control plane and the `Agent.spec.workspace`
    repository; an EgressPolicy destination does not help. The Agent never becomes Ready
    (`ActorTemplateRetrying`, runtime log `Could not resolve host`). Whether the chart rejects
    git/S3 sources or only documents "OCI only": neither (`09` A-57; `00` §26.3 item 4).
  * MCP servers in a plugin's `mcp.json` are added at runtime and never allow-listed (code
    reading): platform MCP servers belong in the template as `RemoteMCPServer`.
  * The merge (§3.6.1 table) itself works as designed; a Connection still works next to the
    template's egress.

### 3.7 Endpoint → ingress per side + Inbound Auth Proxy routing table + agentgateway rules

*New 2026-12-10 r2–r5 (`00` §14.1, §15.1–§15.3, §17; `05` §3.8; ADR-004).* Nothing in kagent:
kagent has no inbound trigger ([K] §6); every Endpoint call ends as an A2A request on the
kagent A2A listener (§6).

| Console field | Runtime object / field | Transform | Notes |
|---|---|---|---|
| `metadata.name` | path segment `<e>` in every URL; proxy table `endpoints[].name`; agentgateway rule name `ep-<e>` and match `PathPrefix /<e>/<a>` | copy | Reserved names (`healthz`, `livez`, `readyz`, `metrics`) are rejected by the console (DM-INV-39) because the proxy serves them on its own listeners. |
| `spec.type` | proxy table `endpoints[].type`; for `webhook`: `AgentgatewayPolicy <a>-ep-<e>-webhook` on each subscriber's rule `ep-<e>` (§6.4) | `open`/`bearer-token` → modes `[async, sync, sync-streaming]` (no extra policy); `webhook` → `[async]`, input-only | *Revised r6/r7:* authentication in the proxy; webhook conversion (every body wrapped, A-41) in agentgateway (§6.4, `00` §18.3). |
| `spec.credentialRef` / `spec.secretRef` | `credentialRef`: `ExternalSecret adc-cred-<cred>` in the **console namespace** (§3.1) → proxy table `endpoints[].credential: {secret: adc-cred-<cred>, key: value}`; `secretRef`: proxy table `endpoints[].credential: {secret: <name>, key: <key>}` (Secret provided by others in the console namespace) | — | Absent for `open`. The proxy reads only Secrets in the console namespace. The ExternalSecret is kept while the Endpoint is disabled (A-07, accepted 2026-12-10 r6). The Credential is selected, never created here (`00` §18.7). *(Key `previous`: Withdrawn (2026-12-11 r7: not requested) — A-15.)* |
| `spec.internal` / `spec.external` | per enabled side: ingress `HTTPRoute adc-ep-<e>-<side>` on the side's ingress Gateway (if the Helm side config manages an ingress) with the **proxy instance serving that side** as backend + DNS record in the side's zone (if it manages DNS) (§6.2); proxy table `endpoints[].sides` | `true` → generated; `false` → removed | Neither set → **disabled**: no ingress route, no proxy entry, no agentgateway rules; every URL answers 404 at the proxy (UC-20). Create-time values come from Helm `defaults.endpoint` (`05` §2.2.1). *(DM-INV-37: Withdrawn (2026-12-11 r7: not requested) — A-19.)* |
| `spec.webhook.signature` | — | **Withdrawn (2026-12-11 r7: `00` §19.6 Q-50)** — the proxy always verifies Standard Webhooks v1 or GitHub `X-Hub-Signature-256`, either accepted (`00` §19.7 Q-58; §6.4 step 4a); no per-Endpoint settings. | — |
| `spec.webhook.deliveryIdHeader` | — | — | **Withdrawn (2026-12-11 r7: not requested) — A-21, A-40 (no dedupe).** |
| `spec.webhook.payload.{includeHeaders, preamble}` | `includeHeaders`, `preamble` → CEL string literals in the body expression of `AgentgatewayPolicy <a>-ep-<e>-webhook` (§6.4) and `includeHeaders` → proxy table `webhook.forwardHeaders` | copy (*`maxBodyBytes`: Withdrawn (2026-12-11 r7: payload limits removed, `00` §19.6)*) | Builds the A2A 1.0 input message in agentgateway. `includeHeaders` never contains authentication headers (DM-INV-42, A-05 accepted 2026-12-10 r6). |
| `spec.webhook.externalConfigUrl` | — | not mapped | Console reminder link (shown when the secret value changes) only. |
| subscribers (`Worker.spec.endpointRefs` containing `<e>`) × their Runtime Agents | proxy table `routes[] {endpoint: <e>, runtimeAgent: <a>, worker: <w>, upstreamPath: /<e>/<a>}`; rule `ep-<e>` in `HTTPRoute <a>-inbound` and its entry in `AgentgatewayPolicy <a>-inbound-rewrite` | one per (Endpoint, Runtime Agent) | *Revised 2026-12-11 r7 (A-28):* generated for every Runtime Agent of a subscribing Worker (the console does not check that the kagent `Agent` exists). |
| (derived) | Endpoint status — **Withdrawn (2026-12-11 r7: A-28)** | — | |
| description, flags | — | not mapped | |

---

## 4. EgressPolicy for the gateway origin (per Runtime Agent)

*(Rewritten 2026-12-14, owner decision A6, `00` §25; verified SP-A6:)* one destination per
Connection/GitRepository `<c>` of the Worker (in `connectionRefs`, `gitRepositoryRefs` order), no
`authentication`:

```yaml
apiVersion: api.kagent.dev/v1alpha3
kind: EgressPolicy
metadata: {name: <a>-egress, namespace: <runtime-ns>}
spec:
  destinations:                                            # [K] §4; max 64 (kagent CRD)
  - origin: http://<gw>-<c1>.<console-ns>.svc.cluster.local:8080   # HTTP allowed in-cluster [K] §4
  - origin: http://<gw>-<c2>.<console-ns>.svc.cluster.local:8080
```

Omitted when the Worker has no Connection/GitRepository. The kagent CRD allows at most 64
destinations; a Worker with more is not checked by the console (rejected at apply, like the
other derived limits, §1.2). Updates apply live without agent restart ([K] §4; SP-A6: grant and
revoke took ≈ 8 s), so attaching/detaching a Connection changes only this policy (and, for the
first/last user, the Connection's gateway objects). The origin must be spelled exactly (another
port → `403 actor egress policy denied`, SP-A6).

*(Former manifest, 2026-12-12 G1 SP-02/SP-03 — withdrawn 2026-12-14, A6:)* one destination
`http://adc-egress.<console-ns>.svc.cluster.local:8080` with `authentication {header:
X-ADC-Gateway-Token, prefix: "", secretKeyRef: {name: <a>-gw-token, key: token}}`.

---

## 5. Prompt rendering

### 5.1 Chain → `promptTemplate.dataSources` + `{{include}}`

For Runtime Agent `<w>-<m>`:

```yaml
spec:                       # AgentTemplateSpec [K] §2, §5
  promptTemplate:
    dataSources:            # MaxItems 20 [K] §5 (kagent rejects more; DM-INV-21 withdrawn r7)
    - {name: adc-prompt-<p1>, alias: adc-prompt-<p1>}    # one per distinct Prompt, first-use order
    - {name: adc-prompt-<p2>, alias: adc-prompt-<p2>}
    - {name: adc-worker-<w>, alias: adc-worker-<w>}      # inline text + generated sections
  systemPrompt: |
    {{include "adc-prompt-<p1>/prompt"}}
    {{include "adc-prompt-<p2>/prompt"}}
    {{include "adc-worker-<w>/inline-3"}}
    {{include "adc-worker-<w>/connections"}}
    {{include "adc-worker-<w>/git.<repo>"}}
```

Rules:

* Alias = ConfigMap name (unique, avoids alias collisions).
* Every chain item becomes exactly one `include` line, in chain order, followed by a newline
  (`00` §19.6 Q-48; the block scalar `|` keeps the final newline). All ConfigMap values are
  stored with trailing newlines trimmed, so each item is followed by exactly one newline and the
  deployed prompt is byte-identical to the console preview (`04` C13).
* `systemPrompt` contains **only** adapter-generated `include` lines — never
  user text — so no user input is evaluated by the runtime's Go template engine
  ([K] §5: `systemPrompt` is a template; included text is not re-rendered).
* Inline item at chain position *i* (1-based) → key `inline-<i>` in `adc-worker-<w>`.
* `adc-worker-<w>` has the label `kagent.dev/prompt-library: "true"` (§3.3), like `adc-prompt-<p>`.
* A missing ConfigMap/key fails the kagent revision ([K] §5) (surfaced on the kagent Agent, not
  by the console, A-28). The ConfigMaps are generated in the same commit as the AgentTemplates.

### 5.2 Generated sections

`connections` (one per Worker; identical for all its agents) — rendered by the console from
the Connection/GitRepository objects (agent-facing base URLs derived as in `05` §5) and rule lists
(*revised 2026-12-12 round 8, `00` §20.5:* an origin without rules renders
`Allowed: any method, any path`; with rules, one `<methods> <prefix>/…` entry per rule;
*revised 2026-12-14, owner decision A6, `00` §25:* no header sentence, per-Connection base URLs):

```text
## Available connections (system-generated)
You can reach external systems ONLY through the URLs below. Never add credentials yourself:
they are injected by the gateway. If a response contains an absolute URL for the same system
(for example a pagination Link header), replace its origin with the base URL listed here.
Use curl for HTTP requests (jq is available for JSON).

- github-api-ro: Read-only GitHub REST API for acme/widgets (issues, PRs, contents)
  Base URL: http://adc-egress-github-api-ro.<console-ns>.svc.cluster.local:8080/api  (= https://api.github.com)
  Allowed: GET, HEAD /repos/acme/widgets/…; GET /rate_limit/…
```

*(2026-12-14, SP-A6:)* a base URL works only as given (another port → `403 actor egress policy
denied`); a Connection the Worker does not have does not resolve. *(Former, header part withdrawn
2026-12-14, A6 — 2026-12-12 G1, SP-02 — facts for this text, wording unchanged:)* the base URL works only as
given (the full `…svc.cluster.local:8080` name; a short Service name is denied with
`403 actor egress policy denied`); a request without the header gets `401` from the gateway; any
header value works (the platform replaces it). `curl` / `jq` come from this project's harness
image (§5.2.1): the stock image has neither.

`git.<c>` (one per GitRepository the Worker uses; identical for all its Runtime Agents) —
rendered from the GitRepository's clone-instructions template (Helm default
`gitRepositories.cloneInstructionsTemplate` below; overridable per GitRepository, `05` §3.4).
Variables: `.Name .CloneURL .Directory` (*revised 2026-12-10 r2:* `.DefaultBranch`,
`.AccessMode`, `.BranchPrefix` withdrawn; *2026-12-14, A6:* `.GatewayHeaderName`,
`.GatewayHeaderPlaceholder` withdrawn — a Helm template that still uses them fails at start-up;
*2026-12-14, `09` A-73, bead adc-6yi.9:* `.WorkerName` added). The
clone follows the remote's default branch (`origin/HEAD`). *Revised 2026-12-12 r8 (`00`
§20.9):* the template comes only from the Helm values (the per-GitRepository override is
withdrawn with `cloneInstructions`); `.Directory` = `<gitRepositories.cloneRoot>/<GitRepository
name>`; `.CloneURL` = `<egress base URL>/c/<c>/git<path of url>` (§3.5; *2026-12-14 A6:*
`http://<gw>-<c>.<console-ns>.svc.cluster.local:<listenerPort>/git<path of url>`).

```text
## Git repository {{.Name}} (system-generated)
Before working on this repository, make sure you have an up-to-date clone in {{.Directory}}:
  if [ -d {{.Directory}}/.git ]; then
    git -C {{.Directory}} fetch origin && git -C {{.Directory}} remote set-head origin --auto && git -C {{.Directory}} checkout --detach origin/HEAD
  else
    git clone {{.CloneURL}} {{.Directory}}
  fi
  git -C {{.Directory}} config user.name "{{.WorkerName}}" && git -C {{.Directory}} config user.email "{{.WorkerName}}@noreply.invalid"
```

*(2026-12-14, owner decision `09` A-73, bead adc-6yi.9:)* agents commit as their Worker: the last
line sets the clone's `user.name` to the Worker name and `user.email` to
`<worker>@noreply.invalid` (author and committer). It is in the clone template because kagent
v1alpha3 has no per-agent environment (`AgentTemplate` and `Agent` have no `env`; only the one
shared `Harness`), so `GIT_AUTHOR_*` / `GIT_COMMITTER_*` cannot be set per Worker. The setting is
in the clone's `.git/config`, so it persists with the clone. Another
address: override `gitRepositories.cloneInstructionsTemplate`.

This template is evaluated by the **console** (Go `text/template`) when generating the
ConfigMap; the output contains no template syntax and is included verbatim by kagent. Whether
an agent may push is decided only by the token's scope and repository branch rules: the derived
route always allows `git-receive-pack` (*revised 2026-12-12 r8, `00` §20.11;* superseded: "by
the routes the admin configured on the GitRepository (`git-receive-pack`)"); the console shows
the `00` §13.9 reminder on the GitRepository form (`00` §14.2). *(The `rw-branch`
branch convention `kagent/<worker>/…` and its instructions: Withdrawn 2026-12-10 r2 — Workers
do not get their own branches.)*

#### 5.2.1 Agent tools: this project's harness image (`00` §15.5)

*Revised 2026-12-10 r3 with [KH] (kagent @ 573be104).* Verified facts:

| Item | Finding | Evidence |
|---|---|---|
| Built-in tools of the kagent (Go ADK) harness | `read_file`, `write_file`, `edit_file`, `list_files`, `grep_file`, `bash`, `ask_user`. **No built-in HTTP/fetch tool**; HTTP only via the shell or MCP tools. Bash is on by default (`config.runtimeDefaults.builtinTools.disableBash`). | [KH] Q3; [K573:go/adk/pkg/tools/builtin.go:145-284], [K573:go/adk/pkg/tools/ask_user.go:41] |
| Where the shell runs | Same container as the harness, `bash -c` in `/data/workspace`; sees exactly the image's binaries. | [KH] Q3; [K573:go/adk/pkg/tools/command.go:97-108] |
| Stock image `golang-adk` | Alpine; `apk add bash ca-certificates git`; runs as `USER 65532:65532`. Present: `git`, `bash`, BusyBox `wget` (HTTPS via `ssl_client`), `awk`, `sed`, `base64`. **Absent: `curl`, `jq`, `python3`, `openssl`.** | [KH] Q1, Q3; [K573:go/Dockerfile:31-37, 45-46] |
| Installing at runtime | `apk add` fails (non-root UID 65532; inferred, not tested). | [KH] Q3 |
| Pre-snapshot install hook | **None.** Golden preparation only checks out `workspace.repositories[0]`; "dependency installation, setup scripts … are not implemented". | [KH] Q4; [K573:docs/architecture/workspace-sources.md:131-132] |
| Custom image | `Harness.spec.workload.image` (digest-pinned) is supported by all harnesses and chosen over the built-in image. | [KH] Q4; [K573:go/api/v1alpha3/harness_types.go:110-117], [K573:go/core/internal/translator/images.go:10-11] |
| Version coupling | A mismatched controller/ADK version is unsupported → rebuild per kagent release. | [KH] Q4; [K573:docs/architecture/process-configuration.md:245-249] |

**Decision (`00` §15.5, ADR-008):** this project builds its own harness image and the Helm chart
sets it on the single Harness `adc-kagent` (Helm `runtime.kagent.harness.image`, proposed key):

```dockerfile
FROM ghcr.io/kagent-dev/kagent/golang-adk@sha256:<digest of the kagent release in use>
USER root
RUN apk add --no-cache curl jq
USER 65532:65532
```

Pinned by digest, rebuilt and re-pinned with every kagent upgrade (V-28). The generated
instructions may therefore name `curl` and `jq`. *(Fallback (a) "preparation step":
Withdrawn 2026-12-10 r3 — no hook exists, [KH] Q4. The image layer, formerly fallback (b), is
now the decided approach.)*

*(2026-12-14 G2, SP-21, `test/spikes/sp-21/RESULTS.md`, kagent 1.1.0-beta1:)* verified — the
image is accepted, the `bash` tool runs as UID/GID 65532 (`HOME=/home/kagent`, cwd
`/data/workspace`) with `curl`, `jq` and `git` on `PATH` (`git` comes with the base image); no
`python3` or `openssl`; packages cannot be installed at run time. The §5.2 connection text and git
template work verbatim (clone, fetch, push). `/tmp` and `$HOME` are emptied after every turn; only
`/data/workspace` survives between turns of one context, nothing survives into a new context
(`cloneRoot` default: `09` A-74). No git commit identity is set (`09` A-73; *2026-12-14:* set by the clone template, §5.2). *(2026-12-14 owner
decision, `00` §24.2:)* all of `/data` (the actor's durable mount, kagent
`actor_template.go` `durableDataMount`) persists between turns; `/data/workspace` belongs to
kagent's workspace feature, so the console clones into its own directory: `cloneRoot` default
`/data/adc/repos` (A-74 withdrawn). SP-21 observed persistence only for `/data/workspace`; the
first S2 run confirms `/data/adc`. The image must be
served from a registry atelet can pull (digest reference; `kind load` is not enough).

### 5.3 Rendering limits — Withdrawn

Withdrawn (2026-12-11 r7: not requested) — A-26: the rendered-prompt cap (256 KiB) and the console-side limit of 18 − D
distinct Prompts. Runtime facts that remain: kagent accepts at most 20 `dataSources` ([K] §5)
and a ConfigMap holds at most 1 MiB (Kubernetes); exceeding either is reported by kagent or the
API server (§8).

### 5.4 Future: kagent workspaces (FR-114)

When kagent supports multiple repositories per workspace (inputs §11; today `MaxItems=1`,
checkout only during golden preparation, [K] §4), GitRepositories move to
`Agent.spec.workspace.repositories[]`; console objects do not change (FR-114). The mapping is
designed when that kagent release exists (GAP-04). *(The pre-made mapping details and the
admin-action gate: Withdrawn (2026-12-11 r7: not requested).)*

---

## 6. Inbound path: Endpoint → ingress → Inbound Auth Proxy → agentgateway → kagent A2A (ADR-004, ADR-006)

*Rewritten 2026-12-10 r2–r5 (`00` §14.1, §14.4, §15.1–§15.3, §17; `02` FR-170…FR-187).* The
console does not invoke agents and is not on this path. Every call into a Runtime Agent arrives
through an **Endpoint** (`05` §3.8) at

`<base-url>/<endpoint-name>/<runtime-agent-id>[<rest>][?<query>]`, runtime-agent-id = `<w>-<m>`

where `<base-url>` is the internal or external base URL from Helm (one per side enabled on the
Endpoint). The path selects **exactly one** Endpoint and **one** Runtime Agent (no fan-out).

*Revised 2026-12-10 r6 (`00` §18.3):* every call, **internal and external**, goes caller →
**Inbound Auth Proxy** (authentication only; replaced by an API gateway after the MVP) →
**agentgateway** (processes the full URL path and query string and performs any further
actions) → **kagent controller**. The proxy passes `<rest>` and `<query>` **verbatim to
agentgateway** (it must support them although the MVP uses none — they are for later use by
agentgateway); **agentgateway does not pass them to kagent**: it rewrites the request into a
correct kagent A2A 1.0 request `POST /agents/<runtime-namespace>/<a>` (the Endpoint is not a
kagent concept and is removed in the rewrite) and drops the extra path and the query (§6.3).
This replaces the r3 "verbatim to the Runtime Agent" rule (`00` §15.3; A-01 changed, GAP-34
resolved).

```mermaid
flowchart LR
  X["External caller<br/>(webhook sender / A2A client)"] -- "https://api.example.com/&lt;e&gt;/&lt;a&gt;…" --> T["Cloudflare tunnel (MVP; r9) /<br/>AWS API Gateway (post-MVP)<br/>(platform, GAP-33)"]
  T --> EG["external ingress Gateway adc-edge<br/>HTTPRoute adc-ep-&lt;e&gt;-external"]
  CI["Internal caller"] -- "https://agents.internal.example.com/&lt;e&gt;/&lt;a&gt;…" --> IG["internal ingress Gateway (Helm)<br/>HTTPRoute adc-ep-&lt;e&gt;-internal"]
  EG -- ":8081 (external listener)" --> P["Inbound Auth Proxy adc-inbound<br/>(one instance in the MVP; optional<br/>separate internal/external instances)<br/>ns <console-ns><br/>auth only: 404 / 401;<br/>identity endpoint:&lt;e&gt;"]
  IG -- ":8080 (internal listener)" --> P
  P -- "/&lt;e&gt;/&lt;a&gt;&lt;rest&gt;?&lt;query&gt; (verbatim)" --> I["agentgateway Gateway adc-ingress<br/>HTTPRoute &lt;a&gt;-inbound, rule ep-&lt;e&gt; (POST)<br/>+ policy &lt;a&gt;-inbound-rewrite<br/>(+ webhook policy: 405 / wrap → SendMessage / 202)"]
  I -- "rewrite → POST /agents/<runtime-ns>/&lt;a&gt;<br/>(&lt;rest&gt; and &lt;query&gt; dropped)" --> K["kagent A2A listener :8083<br/>POST /agents/{ns}/{name} (A2A 1.0 JSON-RPC)"]
  K --> RA["Runtime Agent &lt;a&gt;"]
```

### 6.1 Static objects (Helm chart) and proposed Helm keys

| Object | Namespace | Content | Evidence |
|---|---|---|---|
| Inbound Auth Proxy instance(s): per entry of `inbound.proxy.instances[]` a `Deployment` + `Service <name>` (shared `ServiceAccount`) | <console-ns> | built by this project, separate deployable (`00` §14.4, FR-185); **one instance in the MVP** (`adc-inbound`, serving both sides); the values may configure **two instances, internal and external** (`00` §18.3), each serving exactly one side. Service ports: one listener per side it serves (`internal` 8080, `external` 8081, so the proxy knows the side) and `ops` 9090 (`/healthz`, `/readyz`, `/metrics`; *`/status`: Withdrawn (2026-12-11 r7: A-28)*); RBAC: get/watch ConfigMap `adc-inbound-routes` and the credential Secrets of Endpoints in `<console-ns>` (`adc-cred-*` and Secrets named by `secretRef`) only | — |
| Ingress Gateways per side | per Helm | the platform's or chart-rendered Gateway API `Gateway`s named in `inbound.<side>.ingress.gateway` (e.g. external `adc-edge`; internal e.g. `adc-internal`); must allow routes from the console namespace | [GW]; mechanics GAP-33 |
| `Gateway adc-ingress` | <console-ns> | `gatewayClassName: agentgateway`, listener `http` port 8080, routes from Same namespace; reachable only from the proxy instances (NetworkPolicy, platform). **No** `AgentgatewayPolicy` with `frontend.http.normalize` on it (normalisation is opt-in; the full received path and query must stay available to agentgateway policies, `00` §18.3). *(2026-12-12 G1, SP-16:)* Service `adc-ingress` port 8080 (`listener-8080`); `infrastructure.parametersRef` to the chart's ClusterIP `AgentgatewayParameters` as for `adc-egress` (§2.2) | [A] §1; [A:controller/api/v1alpha1/agentgateway/agentgateway_policy_types.go:681, 785, 857-878] |
| `AgentgatewayBackend adc-kagent-a2a` | <console-ns> | `spec.a2a: {host: <runtime.kagent.a2aHost>, port: 8083}` — A2A backend type (A2A-aware handling). *(2026-12-12 G1, SP-16:* V-10 resolved — kagent's Service is `kagent-controller` in `kagent`, ClusterIP, port `controller` 8083, no `appProtocol`; default `a2aHost: kagent-controller.kagent.svc.cluster.local`, i.e. `<release>-controller.<kagent-ns>`.) | [A] §5; [A:controller/api/v1alpha1/agentgateway/agentgateway_backend_types.go:136-146]; kagent listener [K] §6 |
| `HTTPRoute adc-webhooks` (static webhook route) | — | **Withdrawn (2026-12-10 r2: replaced by per-Endpoint ingress routes, §6.2)** | — |

The kagent controller Service sets no `appProtocol` ([K:helm/kagent/templates/controller-service.yaml:21-25]),
so the A2A behaviour is selected with the explicit `a2a` backend. kagent `config.gateway.publicUrl`
stays the platform's choice ([K] §6).

*(2026-12-12 G1, SP-16, B-20:)* **No ReferenceGrant** is needed for the inbound path: the
`<a>-inbound` routes and `AgentgatewayBackend adc-kagent-a2a` share `<console-ns>`, and the `a2a`
backend addresses kagent by hostname, which is not a Gateway API object reference. agentgateway
v1.8.1 does enforce kind-specific ReferenceGrants for cross-namespace `backendRefs` (a core
`Service` or an `AgentgatewayBackend` in another namespace → `ResolvedRefs=False RefNotPermitted`,
`500`); the design has none. Routes attach to the side Gateways through their listeners'
`allowedRoutes` (not a ReferenceGrant matter; see §6.2).

Helm keys used by this section (**proposed**; `04` §9.1 owns the schema and adopts them in the
later pass, I-06-20; they replace `endpoints.agents.*`, `endpoints.webhookExternalURL` and
`webhooks.defaultId`):

```yaml
inbound:
  internal:
    baseUrl: https://agents.internal.example.com
    ingress:                                  # optional; absent = baseUrl points at the proxy Service directly (A-13, accepted r6)
      gateway: {name: adc-internal, namespace: <console-ns>, sectionName: https}
      hostname: agents.internal.example.com
    dns: {provider: external-dns, zone: internal.example.com}   # internal DNS zone; absent/none = NotManaged
  external:
    baseUrl: https://api.example.com
    ingress:
      gateway: {name: adc-edge, namespace: <console-ns>, sectionName: https}
      hostname: api.example.com
    dns: {provider: external-dns, zone: example.com}
  proxy:                                      # settings shared by all proxy instances
    # maxBodyBytes — Withdrawn (2026-12-11 r7: all Endpoint payload limits removed, 00 §19.6)
    identityHeader: Authorization             # 2026-12-12 G1, SP-05 (V-9): kagent reads only "Authorization: Bearer <JWT>"; fixed, not configurable in effect
    # webhook.acceptTimeout, webhook.dedupeWindow: Withdrawn (2026-12-11 r7: not requested) — A-40
    instances:                                # new r6 (00 §18.3): one or two; every enabled side served by exactly one
    - name: adc-inbound                       # MVP default: one instance serving both sides
      sides: [internal, external]
      replicas: 2
      ports: {internal: 8080, external: 8081, ops: 9090}
    # Two-instance alternative (post-MVP or where the internal side must be isolated):
    # - {name: adc-inbound-internal, sides: [internal], replicas: 2, ports: {internal: 8080, ops: 9090}}
    # - {name: adc-inbound-external, sides: [external], replicas: 2, ports: {external: 8081, ops: 9090}}
```

Validation of `inbound.proxy.instances` (chart schema / console start-up, proposed): 1–2
entries; names unique DNS labels; `sides` non-empty and each side listed by exactly one
instance; a side listed must have `inbound.<side>.baseUrl`; each instance has a port for each
side it serves. The DNS zone of a side (`inbound.<side>.dns.zone`) is independent of the
instance, so the internal side can use a different zone in both layouts. *(2026-12-12 r9,
`00` §21.3, §21.4:* in the MVP deployment the external zone is the Cloudflare zone and the
internal zone an in-cluster BIND9 zone, each served by its own external-dns instance (§6.2);
the keys are unchanged.) *(Replaces the
single-instance keys `inbound.proxy.service` / `inbound.proxy.ports` of the final pass,
I-06-24.)* *(Whether a side's `baseUrl` is required or optional: Withdrawn (2026-12-11 r7: not requested) — A-19; the r6
comments "required (FR-144)" / "optional (FR-141)" are removed.)*

`<basePath>` below is the path component of a side's `baseUrl` (empty in the examples). Both
sides may have different base paths; the proxy strips the side's base path before parsing.

### 6.2 Generated per (Endpoint, enabled side): ingress route and DNS

For each Endpoint `<e>` and each side whose flag is set and whose Helm side config has an
`ingress`, the adapter generates (owner-kind `Endpoint`):

```yaml
apiVersion: gateway.networking.k8s.io/v1
kind: HTTPRoute
metadata:
  name: adc-ep-<e>-<side>
  namespace: <console-ns>
  labels: {app.kubernetes.io/managed-by: adc-runtime-adapter, console.adc.dev/owner-kind: Endpoint, console.adc.dev/owner-name: <e>, console.adc.dev/adapter-version: "1"}
spec:
  parentRefs: [{name: <inbound.<side>.ingress.gateway.name>, namespace: <…namespace>, sectionName: <…sectionName>}]
  hostnames: [<inbound.<side>.ingress.hostname>]
  rules:
  - name: endpoint
    matches: [{path: {type: PathPrefix, value: <basePath>/<e>}}]   # segment-wise [GW]: /github does not match /github2
    backendRefs: [{name: <instance serving <side>>, port: <its ports.<side>>}]   # no rewrite: path and query reach the proxy as received
  - name: other   # (added 2026-12-14, S3 decision 1, adc-80w)
    matches: [{path: {type: PathPrefix, value: <basePath or />}}]
    backendRefs: [{name: <instance serving <side>>, port: <its ports.<side>>}]
```

* **Rule `other` (2026-12-14, S3, `docs/owner-review/2026-12-14-orch/adc-80w.md` decision 1):**
  every side route also sends the rest of the side's base path (`PathPrefix <basePath>`, or `/`
  when the base path is empty) to the proxy, so that unknown and disabled Endpoints get the
  proxy's `404` (`00` §15.1) instead of the Gateway's own; the most specific match (`endpoint`)
  still wins for `<e>`.

* **DNS (A-12, accepted 2026-12-10 r6; mechanics verified 2026-12-12 G1, SP-29 — below):** the hostname is per side, not per Endpoint (all Endpoints share
  `<base-url>`), so one DNS record per side hostname serves every Endpoint. With
  `dns.provider: external-dns`, external-dns (Gateway API HTTPRoute source) publishes
  `spec.hostnames` of the generated routes into `dns.zone`; the record exists while ≥ 1
  enabled Endpoint has the side and is removed with the last route (external-dns `sync`
  policy). *(Was: external-dns source/annotations and the Cloudflare tunnel record to be
  verified (V-26) — resolved 2026-12-12 G1, SP-29.)* *(AWS API Gateway
  custom domain: post-MVP, 2026-12-12 r9, `00` §21.1.)* *(DNS state `NotManaged` etc.:
  Withdrawn (2026-12-11 r7: A-28).)*
  *MVP deployment (2026-12-12 r9, `00` §21.3, §21.4; `04` ASM-19–ASM-21):* the platform runs one
  external-dns instance per side, each with the HTTPRoute source and filtered to its side's
  zone — the **external** one with the Cloudflare provider, whose record is a **CNAME to the
  tunnel** (`<tunnel-id>.cfargotunnel.com`, from the external-dns target annotation, not the
  Gateway address; V-26), the **internal** one with the RFC 2136 provider writing into an
  in-cluster BIND9 zone (TSIG-signed updates) that CoreDNS forwards to; MetalLB gives the
  internal Gateway its address, which external-dns takes from the Gateway status (V-36). The
  console's output (`inbound.<side>.dns`, the generated routes) is the same for both.
  *Verified 2026-12-12 G1, SP-29 (external-dns v0.24, dev cluster; V-26, V-36 resolved):* one
  record (+ one ownership TXT) per side hostname, created ~7 s (BIND) / ~9 s (Cloudflare) after
  the first route, kept while any route with that hostname remains, removed ~7 s / ~9.5 s after
  the last one; a hostname change creates the new record in ~6 s and removes the old in ~7 s.
  The generated route needs **only `spec.hostnames`, no annotation**: the external CNAME target is
  read **only from the Gateway annotation** `external-dns.kubernetes.io/target` (a platform
  prerequisite, `04` ASM-19; a target on the route is ignored); the route annotations
  `external-dns.kubernetes.io/ttl` and `…/cloudflare-proxied` are honoured if ever wanted. Only
  routes **Accepted** by the side Gateway are published: the dev cluster's `adc-*` listeners
  admit `allowedRoutes: Same` only, so the console namespace must be the Gateways' namespace or
  the listeners must admit it (owner decision, `09` Q-63). The console gets **no DNS status**
  (no route status or events with the shared instances' configuration; events only with
  external-dns `--events-emit`, a platform setting) — consistent with A-28. Failure mode: a
  provider refusal can leave an orphan ownership TXT that external-dns never removes (`09` Q-64).
* **In front of the external ingress** (`00` §7; *revised 2026-12-12 r9, `00` §21.1*): in the
  MVP a Cloudflare tunnel, configured by the platform to forward `https://api.example.com/*` to
  the external ingress Gateway; Cloudflare's edge presents the public certificate (`00` §21.5).
  It must forward path and query unchanged and must not buffer SSE (V-27). *(AWS API Gateway:
  post-MVP; was "Cloudflare tunnel (dev) or AWS API Gateway (MVP)".)* *Verified 2026-12-12 G1,
  SP-30 (V-27; agentgateway v1.8.1, cloudflared 2026.12.0):* `adc-edge`, `adc-internal` and the
  tunnel forward path and query byte for byte for any RFC 3986-valid target (`%2F`, `//`, `;`,
  dot segments, encoded UTF-8, query order/duplicates/empty values) and pass SSE unbuffered
  (Cloudflare adds a fixed ~150–220 ms, no gzip of `text/event-stream`). Limits: Cloudflare
  answers `400` to raw non-ASCII bytes in the URL; agentgateway's HTTP/2 listeners answer `431`
  above ~16 KiB of path + headers. Cloudflare's response timeout measured **~125 s** on the dev
  zone: a sync call with no response by then gets `524`; an SSE stream silent that long is reset
  (HTTP/2 stream reset, no clean end); `adc-edge` alone cuts neither (`04` ASM-23, R-08). Header
  facts (input for the proxy, `09` Q-62): the side Gateways add only `traceparent` and append
  no `X-Forwarded-For`; Cloudflare sets `CF-Connecting-IP`, appends the real client IP to
  `X-Forwarded-For`, overwrites `X-Forwarded-Proto: https`, drops `X-Real-IP`, passes
  `True-Client-IP` / `Forwarded` / `X-Forwarded-Host` unchanged (spoofable) and sets `Host` to
  the public hostname.
* **Internal-side TLS** (*new 2026-12-12 r9, `00` §21.5*): in the MVP deployment the internal
  Gateway presents a wildcard Let's Encrypt certificate for the internal zone, issued by
  cert-manager with a DNS-01 challenge through Cloudflare (V-35); not generated by the console.
* Clearing a side flag removes the `adc-ep-<e>-<side>` manifest in the same commit (§1.4);
  disabling the Endpoint removes both. *(Status mapping to `IngressReady`: Withdrawn (2026-12-11
  r7: A-28).)*
* A side configured without `ingress` (e.g. internal base URL
  `http://adc-inbound.<console-ns>.svc.cluster.local:8080`) gets no generated route; the proxy
  instance serving that side is reached directly. Default (A-13, accepted 2026-12-10 r6):
  internal Gateway + DNS when the platform has one, otherwise the proxy Service URL; dev
  default: proxy Service. Internal callers also go through the proxy (`00` §18.3).

### 6.3 Generated per Runtime Agent: agentgateway inbound route and rewrite (one rule per subscribed Endpoint)

*Rewritten 2026-12-10 r6 (`00` §18.3):* agentgateway receives the full path and query from the
proxy and rewrites each request into the kagent A2A request; it does not forward `<rest>` or
`<query>`.

```yaml
apiVersion: gateway.networking.k8s.io/v1
kind: HTTPRoute
metadata:
  name: <a>-inbound
  namespace: <console-ns>
  labels: {app.kubernetes.io/managed-by: adc-runtime-adapter, console.adc.dev/owner-kind: Worker, console.adc.dev/owner-name: <w>, console.adc.dev/runtime-agent: <a>, console.adc.dev/adapter-version: "1"}
spec:
  parentRefs: [{name: adc-ingress}]
  rules:
  - name: ep-<e>                                  # one rule per enabled Endpoint the Worker subscribes to
    matches:
    - path: {type: PathPrefix, value: /<e>/<a>}   # proxy-side upstream path, independent of side/base path; any <rest> matches
      method: POST                                # open/bearer-token rules: POST only (kagent A2A JSON-RPC), other methods → agentgateway 404;
                                                  # webhook rules: no method match (proposed r6, I-06-29) so that <a>-ep-<e>-webhook answers 405
    filters:
    - type: URLRewrite
      urlRewrite:
        path: {type: ReplaceFullPath, replaceFullPath: /agents/<runtime-ns>/<a>}   # drops <rest>; kagent A2A path [K] §6
    backendRefs: [{group: agentgateway.dev, kind: AgentgatewayBackend, name: adc-kagent-a2a}]
---
apiVersion: agentgateway.dev/v1alpha1
kind: AgentgatewayPolicy
metadata:
  name: <a>-inbound-rewrite
  namespace: <console-ns>
  labels: {<same owner labels as the route>}
spec:
  targetRefs:                                     # one entry per open / bearer-token rule (sectionName) of <a>-inbound;
  - {group: gateway.networking.k8s.io, kind: HTTPRoute, name: <a>-inbound, sectionName: ep-<e>}   # NOT webhook rules (2026-12-12 G1, SP-35; §6.4)
  traffic:
    transformation:
      request:
        set:
        - {name: ":path", value: "'/agents/<runtime-ns>/<a>'"}   # CEL string literal: path AND query replaced → query dropped (verified SP-36)
```

* Created only for Runtime Agents whose kagent `Agent` exists and whose Worker subscribes to
  ≥ 1 enabled Endpoint; a rule (and its `targetRefs` entry) disappears when the subscription
  is removed or the Endpoint is disabled, so agentgateway itself refuses unsubscribed pairs
  (defence in depth behind the proxy's 404).
* **Dropping the extra path (code-verified):** `ReplaceFullPath` replaces the whole path with
  the configured value, so `<rest>` is not forwarded; it **keeps the query string**
  ([A:crates/agentgateway/src/http/filters.rs:482-498] `rewrite_path`, `PathRedirect::Full`
  "Preserve query parameters from the original URI").
* **Dropping the query (code-verified; e2e verified 2026-12-12 G1, SP-36, V-30):** a request transformation that sets
  the `:path` pseudo-header replaces the request's whole `path_and_query`
  ([A:crates/agentgateway/src/http/mod.rs:220-226, 365-369]; `:path` is an allowed pseudo-header
  in `traffic.transformation`, [A:controller/api/v1alpha1/agentgateway/agentgateway_policy_types.go:2940-2965, 2989]).
  Setting it to the literal kagent path therefore removes the query as well; on its own it
  would also drop `<rest>`, the `URLRewrite` is kept as the standard Gateway API expression.
  *(2026-12-12 G1, SP-36, agentgateway v1.8.1; replaces "order … unknown until V-30":)* the
  policy's `:path` set (by `sectionName`) replaces path **and** query and runs **before** the
  route's `URLRewrite` (its CEL sees the original request); `ReplaceFullPath` then sets the path
  and keeps the (now empty) query. Result for every tested input (`/tasks/42?x=1&y=2`,
  `/a%2Fb/x;y?q=a%20b&q=c`, trailing `/`, bare URL, lone `?`): exactly
  `POST /agents/<runtime-ns>/<a>`, no `<rest>`, no query — with the `a2a` backend as with a
  `static` one, also for `SendStreamingMessage`. If the two values differed the `URLRewrite`
  path would win, so the generator keeps them **equal**. One policy with one `targetRefs` entry
  per rule is `Accepted`/`Attached` ("Attached to all targets"); removing an entry takes effect
  for that rule within ~1 s. The order is implementation behaviour of v1.8.1, not a documented
  contract (`07` IT-IGW-01 is its regression guard). R-26 does not occur.
* **One transformation per rule (generator invariant, 2026-12-12 G1, SP-35):** transformations
  of two policies on the same rule do **not** merge — only the **older** policy's applies
  (equal timestamps: name order); other fields (`directResponse`, `buffer`) do merge. A
  `webhook` rule is therefore **not** a target of `<a>-inbound-rewrite`; its webhook policy
  (§6.4) sets `:path` itself.
* Example: `POST /github/review-alpha/tasks/42?x=1&y=2` → kagent `POST /agents/<runtime-ns>/review-alpha`
  (no `/tasks/42`, no query). In the MVP callers send neither (`00` §18.3); the proxy still
  forwards them so that later agentgateway policies can use them (e.g. as CEL input).
* **What kagent serves:** the kagent A2A router registers `POST /agents/{ns}/{name}`,
  `POST /agents/{ns}/{name}/` and `GET /agents/{ns}/{name}/.well-known/agent-card.json`
  ([K573:go/core/internal/a2agateway/http.go:19, 34-36]), speaking JSON-RPC with the A2A 1.0
  methods `SendMessage`, `SendStreamingMessage`, `GetTask`, `ListTasks`, `CancelTask`,
  `SubscribeToTask`, `GetExtendedAgentCard` and the push-notification-config methods
  (`CreateTaskPushNotificationConfig`, `GetTaskPushNotificationConfig`,
  `ListTaskPushNotificationConfigs`, `DeleteTaskPushNotificationConfig`)
  ([K573:docs/architecture/a2a-transports.md:33-38], [K573:docs/architecture/a2a-push-notifications.md:8-15],
  [K573:go/core/internal/a2agateway/version_test.go:29]). All of them are POSTs on the bare
  agent URL, so every A2A operation reaches kagent through the rewrite. The agent card (a GET
  on a sub-path) is **not** routed (A-39: the agent card does not matter; I-06-23).
* *(`<a>-inbound-limits` concurrency policy: Withdrawn (2026-12-11 r7: not requested) — A-18.)*
* *(Status mapping to `InboundRoutesAccepted` and `routed`: Withdrawn (2026-12-11 r7: A-28).)*

### 6.4 Inbound Auth Proxy (authentication only) and agentgateway processing: webhook conversion, identity

*Rewritten 2026-12-10 r6 (`00` §18.3, §18.4, §18.9); revised 2026-12-11 r7 (A-21, A-40, A-41).*
The proxy does **authentication only** (plus the transport checks it must apply before
authenticating: routing to an enabled Endpoint, body size). The **webhook → A2A 1.0
`SendMessage` conversion**, the `202` answer for webhooks and the rewrite to the kagent path are
done by **agentgateway** policies on the per-Runtime-Agent route (§6.3). *(2026-12-12 G1, SP-35:
V-32 holds with the corrected policy shape below; the conversion runs in agentgateway, I-06-26
resolved, GAP-38 closed.)* *(The r5/r6 proxy-side conversion, dedupe and
accept-timeout fallback design: Withdrawn (2026-12-11 r7: not requested) — A-40.)*

**Proxy steps** per request on side listener `<side>` (order chosen so that unauthenticated
callers cannot probe subscriptions, FR-179; accepted 2026-12-10 r6 with A-10 (b)):

| Step | Check / action | Result on failure |
|---|---|---|
| 1 | Strip `<basePath>` of the side; split `/<e>/<a><rest>` keeping `<rest>` and the raw query **as received** (no decoding/re-encoding). Fewer than two segments (`<base-url>/<e>` alone is not an agent address) | 404 |
| 2 | `<e>` is a loaded, enabled Endpoint with `<side>` in `sides` | 404 (identical body for steps 1, 2, 4b) |
| 3 | **Withdrawn (2026-12-11 r7: all Endpoint payload limits removed, `00` §19.6)** — no size check, no `413`. A `webhook` body is read in full for the signature. | — |
| 4a | Authenticate per type: `open` — nothing; `bearer-token` — `Authorization: Bearer <t>` equals the value of the Endpoint's credential (§3.7); `webhook` — **Standard Webhooks v1** (`00` §19.6 Q-50): key = base64-decode of the credential value after `whsec_`; expected = base64(HMAC-SHA256(key, `<webhook-id>.<webhook-timestamp>.<raw body>`)) from headers `webhook-id`, `webhook-timestamp`; `webhook-signature` holds space-separated `v1,<base64>` entries and authenticates if one equals the expected value (A-21: HMAC verification stays). The timestamp-tolerance check and `webhook-id` dedupe of that spec are not performed (A-21, A-40). **Or GitHub format** (`00` §19.7 Q-58): `X-Hub-Signature-256: sha256=<hex>` equals hex(HMAC-SHA256(credential value exactly as stored, `<raw body>`)). A valid signature in either format authenticates; constant-time comparison; no per-Endpoint format setting. | 401 |
| 4b | `(<e>, <a>)` is in `routes` (unknown Runtime Agent and unsubscribed Worker look the same) | 404 |
| 5 | Forward to the agentgateway inbound Service (`http://adc-ingress.<console-ns>.svc.cluster.local:8080`; V-2 resolved 2026-12-12 G1, SP-16) with path `/<e>/<a><rest>?<query>` **verbatim** (`00` §18.3) and the body unchanged. Remove **every** incoming `Authorization` (all occurrences), the webhook signature headers `webhook-signature` and `X-Hub-Signature-256`, `Cookie`, `Proxy-Authorization`, `X-User-Id`, `X-Share-Token` and any client-supplied identity header **on every Endpoint type** (A-05, accepted 2026-12-10 r6; `X-Share-Token` and "all occurrences" added 2026-12-12 G1, SP-05: agentgateway's `a2a` backend strips nothing, kagent answers `401` to a second `Authorization` and honours `X-Share-Token` for session sharing; always stripped — `09` A-50 accepted 2026-12-14, `00` §26.4); add exactly one identity JWT header (below); keep `traceparent`, `A2A-Version`, `Content-Type`, `Accept` and the headers listed in `webhook.payload.includeHeaders`; stream the response without buffering (SSE) | upstream errors passed on; proxy cannot reach agentgateway → 503 |

The proxy parses no JSON and makes no A2A decision. *(Withdrawn (2026-12-11 r7: not requested):
the `previous` value during rotation overlap (A-15), failure counting / rate limits and replay
window (A-21), header `X-ADC-Endpoint-Type`.)*

**agentgateway processing** (per rule `ep-<e>` of `<a>-inbound`; policies generated by the
adapter from the Endpoint type, all attached by `sectionName`):

| Endpoint type | Policy on rule `ep-<e>` | Effect |
|---|---|---|
| `open`, `bearer-token` | `<a>-inbound-rewrite` only (§6.3) | Body forwarded unchanged; the caller picks async / sync / sync-streaming through the A2A 1.0 request form; kagent answers. |
| `webhook` | `<a>-ep-<e>-webhook` **only** (below; it sets `:path` itself — *2026-12-12 G1, SP-35:* two transformations on one rule do not merge, §6.3) | `405` for non-POST; **every** POST body — including a JSON-RPC A2A request (A-41) — is wrapped as the text of a new async A2A 1.0 `SendMessage`; response shaped to `202 {"taskId": …}`. |

**Request forms** (caller picks the mode per request; the Worker has no mode setting, `00`
§16.3, §17):

| A2A 1.0 request form ([K573:docs/architecture/a2a-transports.md:33-38], [K573:docs/architecture/a2a-push-notifications.md:8-15]) | Mode | `open` / `bearer-token` | `webhook` |
|---|---|---|---|
| `SendMessage` with `params.configuration.returnImmediately: true` (optionally `configuration.taskPushNotificationConfig.url`) | async | forward | wrapped as text (A-41) → new async `SendMessage` → `202` |
| `SendMessage` without `returnImmediately` | sync | forward | wrapped as text (A-41) → `202` |
| `SendStreamingMessage` | sync-streaming | forward | wrapped as text (A-41) → `202` |
| `GetTask`, `ListTasks`, `CancelTask`, `SubscribeToTask`, `GetExtendedAgentCard`, `Create/Get/List/DeleteTaskPushNotificationConfig(s)` | task operations | forward | wrapped as text (A-41) → `202`; no result retrieval through webhooks (`00` §18.4) |
| any other body (e.g. a GitHub event) | — | forward (kagent answers with a JSON-RPC error) | wrapped → `202` |
| non-POST (e.g. `GET …/.well-known/agent-card.json`) | — | no route → agentgateway `404` | **405** (`directResponse` in `<a>-ep-<e>-webhook`; `02` FR-179; I-06-29, V-32) |

*(Revised 2026-12-11 r7, A-41: the r6 `400 modeNotAllowedForEndpointType` refusal of A2A bodies
on webhook Endpoints is withdrawn; such bodies are wrapped like any other delivery. With
`open` / `bearer-token` serving all three modes and webhooks wrapping everything, no request is
refused for its mode.)* *Verified 2026-12-12 G1, SP-32 (kagent v1.1.0-beta1; V-25, GAP-35
resolved; replaces "unknown until V-25"):* `SendMessage` + `returnImmediately: true` → HTTP 200
`result.task` in `TASK_STATE_SUBMITTED` (task id `result.task.id`) **after the runtime accepted
the message**, before the model runs — ≈0.7–1.6 s (median ~1 s) on a quiet node, 2–3 s under
heavy host load; `GetTask` then shows `WORKING` → `COMPLETED`. Plain `SendMessage` blocks until the
terminal task with artifacts (model failure = HTTP 200 `FAILED` task). `SendStreamingMessage` →
`text/event-stream`, unbuffered per model delta (`SUBMITTED`, `WORKING`, artifact updates, final
task `COMPLETED`; no `final: true` status update; `returnImmediately` ignored). kagent answers
every JSON-RPC outcome with HTTP 200 (errors `-32600`, `-32700`, `-32004 KAGENT_TURN_ACTIVE` for a
send on an active turn, `-32602`); only auth (`401`) and method (`405`) are HTTP errors; it never
answers `202` and ignores `webhook-*` headers. The same `messageId` returns the same task without
a second run.

**Webhook policy `<a>-ep-<e>-webhook`** (*verified 2026-12-12 G1, SP-35, agentgateway v1.8.1
against `agent-recorder` and real kagent; V-32 holds with four corrections to the r7 shape:*
(1) it is the **only** policy with a transformation on rule `ep-<e>` and carries the `:path`
rewrite itself (§6.3); (2) the transformation sits under a `conditional` on
`request.method == 'POST'`, because the response transformation also runs on the `405`
`directResponse` and turned every non-POST into `503`; (3) `directResponse` header values are CEL
expressions — a bare `POST` is silently dropped, so they are CEL string literals; (4) an included
header sent twice becomes a list in `request.headers[...]` (CEL error → `503`), so header values
are read with `request.headers.join()[...]`, which joins repeats as `a,b`.)

```yaml
apiVersion: agentgateway.dev/v1alpha1
kind: AgentgatewayPolicy
metadata: {name: <a>-ep-<e>-webhook, namespace: <console-ns>, labels: <owner labels: Worker <w>, runtime-agent <a>>}
spec:
  targetRefs: [{group: gateway.networking.k8s.io, kind: HTTPRoute, name: <a>-inbound, sectionName: ep-<e>}]
  traffic:
    buffer: {request: {maxBytes: 16Mi}}   # 2026-12-12 G1, SP-35: the wrap buffers the whole body; one constant 16Mi (09 A-51, 00 §26.4)
    directResponse:                       # 02 FR-179: 405 for non-POST on webhook Endpoints (I-06-29); evaluated before the transformation
      conditional:
      - condition: "request.method != 'POST'"
        policy:
          status: 405
          headers: [{name: Allow, value: "'POST'"}, {name: Content-Type, value: "'application/json'"}]   # CEL literals
          body: '{"error":"methodNotAllowed"}'
    transformation:
      conditional:
      - condition: "request.method == 'POST'"   # keeps the response transformation off the 405
        policy:
          request:                        # every POST body (A2A or not, A-41) → A2A 1.0 SendMessage, async
            set:
            - {name: ":path", value: "'/agents/<runtime-ns>/<a>'"}   # as <a>-inbound-rewrite (not a target here)
            - {name: Content-Type, value: "'application/json'"}
            - {name: A2A-Version, value: "'1.0'"}
            body: >-
              toJson({"jsonrpc": "2.0", "id": uuid(), "method": "SendMessage",
                "params": {"configuration": {"returnImmediately": true},
                  "message": {"messageId": uuid(), "role": "ROLE_USER",
                    "parts": [{"text": "<preamble>\n\n" + "<Header-1>: " + default(request.headers.join()["<header-1>"], "") + "\n" + … + "\n\n" + string(request.body)}]}}})
          response:                       # kagent's Task result → 202 {"taskId"}; anything else passes through (09 A-53)
            set:
            - {name: ":status", value: "coalesce(json(response.body).result.task.id, '') != '' ? 202 : response.code"}
            body: "coalesce(json(response.body).result.task.id, '') != '' ? toJson({'taskId': json(response.body).result.task.id}) : string(response.body)"
```

* The `<preamble>` and the `includeHeaders` list are rendered into the CEL expression by the
  adapter as **CEL string literals** (escaped), never as expression text, so Endpoint data
  cannot inject CEL. Message shape (`messageId`, `role: ROLE_USER`, `parts[].text`,
  `configuration.returnImmediately`) as in [K573:docs/architecture/a2a-transports.md:66-80] and
  [K573:docs/architecture/a2a-push-notifications.md:17-33].
* **Evidence for the building blocks:** body replacement by a CEL expression —
  `Transform.body` [A:controller/api/v1alpha1/agentgateway/agentgateway_policy_types.go:2970-2972],
  runtime [A:crates/agentgateway/src/http/transformation_cel.rs:66-69, 89-101, 263-268];
  `request.body` / `request.headers` / `response.body` variables [A:schema/cel.md:13-15],
  body buffering (default limit 2 MiB) [A:schema/cel-functions.md:6-14] — *(2026-12-12 G1,
  SP-35:)* a webhook body is always fully buffered (no streaming of a wrapped body); without
  `buffer.request.maxBytes` the effective limit is just under 2 MiB (2 096 695 B) and a larger
  body gets **`503`** (the CEL fails); with `maxBytes: 16Mi`, 10 MiB passed and 17 MiB got
  **`413`**. There is no Endpoint payload limit (`00` §19.6), but agentgateway needs one; its value
  is one constant, `16Mi`, with `413` above it (`09` A-51, accepted 2026-12-14, `00` §26.4);
  `json`, `toJson`, `default`, `uuid` [A:schema/cel-functions.md:20-21, 41, 46]; `:status` as a
  settable pseudo-header [A:controller/api/v1alpha1/agentgateway/agentgateway_policy_types.go:2989],
  [A:crates/agentgateway/src/http/mod.rs:344-349]; conditional direct responses with status
  and body [A:controller/api/v1alpha1/agentgateway/agentgateway_policy_types.go:1088-1165].
* **Verified 2026-12-12 G1, SP-35 (V-32, GAP-38; replaces "Unknown until V-32"):** the
  `directResponse` is evaluated before the request transformation (non-POST → `405`,
  `Allow: POST`, `Content-Type: application/json`, body `{"error":"methodNotAllowed"}`, empty for
  `HEAD`; the backend is not reached); any body — JSON, text (byte-identical, incl. quotes,
  backslashes, newlines, `"}]}`, `${x}`, non-ASCII, U+2028), A2A JSON-RPC bodies (kept verbatim
  as text, A-41), empty — is wrapped into an A2A 1.0 `SendMessage` with `returnImmediately`,
  string `id` / `messageId` (UUIDv4) and a recomputed `Content-Length`; CEL-literal preamble and
  header names render correctly; a missing included header gives an empty value. The response
  transformation runs for the `a2a` backend; the task id is at **`result.task.id`** of kagent's
  answer, so the sender gets `202 {"taskId": "<kagent task id>"}` (kagent's `GetTask` on that id
  shows the wrapped text as `history[0]` and reaches `COMPLETED`). **Non-UTF-8 bodies** are
  converted **lossily** by `string(request.body)` (each invalid sequence → U+FFFD; NUL kept) and
  accepted by kagent; the original bytes cannot be recovered (lossless alternative, e.g. base64:
  not adopted, `09` A-52 accepted lossy 2026-12-14, `00` §26.4). **Answers that carry no task** pass through with the shape above:
  a kagent JSON-RPC error → kagent's `200` + error body; backend unreachable → agentgateway's
  `503`; missing identity JWT → kagent's `401` (the r7 expression turned all of them into
  `503 internal error`); a JSON-RPC error reaches the sender as `200` + error body (`09` A-53,
  accepted 2026-12-14, `00` §26.4). Signature headers are forwarded by agentgateway — stripping them is proxy step 5.
* **No dedupe, no accept timeout** (A-40, `00` §19.3): a redelivered webhook creates a new task.
  *(2026-12-12 G1, SP-32/SP-35:)* the `202` arrives after kagent's accept (≈1 s quiet, 2–3 s
  under heavy load; 2–3.7 s through `adc-ingress` on a warm runtime in SP-35); no latency bound
  applies (`02` NFR-044 withdrawn r7, A-20). kagent returns the existing task for a repeated
  `messageId`; deriving `messageId` from `webhook-id` would give retry dedupe — not adopted:
  `messageId` is a fresh `uuid()`, no dedupe (`09` Q-60 accepted 2026-12-14, `00` §26.4; A-21 / A-40 stand).

**Identity** (ADR-004, GAP-18): kagent runs with `config.server.auth.mode: trusted-proxy`
([K] §6): it ignores `X-User-Id` and takes the principal from a forwarded JWT whose signature it
does **not** verify (`userIdClaim`, default `sub`). The proxy forwards a JWT with
`sub: endpoint:<e>`. *(2026-12-12 G1, SP-05, kagent v1.1.0-beta1 through the `a2a` backend; V-9
resolved, replaces "header and format unknown until V-9":)* kagent reads **only one
`Authorization: Bearer <JWT>`** header (lower-case `bearer`, duplicates, `Basic` → `401`;
`X-User-Id`, `?user_id` ignored); the signature is not verified (`alg: none` accepted; the
signature segment must be valid base64url); `sub` must be a non-empty string; `exp` is optional
but enforced (future number); `aud`, `nbf`, `iat`, `kid`, `jti`, `groups` are ignored; `iss`
must not be `https://idp.ate-system.svc` and the JWT must not carry an `actor.ate.dev` claim (both
route to the Substrate verifier → `401`). Principal = `b64url("trusted-proxy:"+iss) "."
b64url(sub)`; tasks and sessions are visible only to that principal (others get `-32001`, an
empty `ListTasks`), so the proxy's `iss` must stay constant (changing it orphans existing
sessions and tasks) and the JWT carries `exp`. The Endpoint path is not part of the principal.
The `a2a` backend passes `Authorization` byte for byte and strips no header; `traceparent`'s
trace id is kept. Auth failures are HTTP `401 Unauthorized` (plain text). Whether the proxy keeps
signing the JWT (no effect on kagent) and whether `iss` is a Helm value: `09` A-49. `adc-ingress` is reachable only from
the proxy instances and the kagent listener only from `adc-ingress` (NetworkPolicy, platform).
All callers of one Endpoint share this principal (one token/secret per Endpoint, FR-173); for
`open` Endpoints everyone shares it. **Accepted** (`00` §18.5; A-04 accepted 2026-12-10 r6): to
differentiate callers, create several Endpoints. GAP-36 is closed.

**Reload** (A-06, accepted 2026-12-10 r6): each proxy instance watches `adc-inbound-routes`
and the credential Secrets it names in the console namespace through the API (not volume mounts, which
update with kubelet delay) and swaps its table atomically **after a bounded wait** for newly
referenced Secrets; an Endpoint whose Secret is still missing answers `503` (FR-181). *(The
controller reading the proxy's loaded hashes on `:9090/status` for `ProxyConfigLoaded`: Withdrawn
(2026-12-11 r7: A-28).)*

### 6.5 Inbound Auth Proxy routing table (generated)

One ConfigMap manifest per installation, regenerated as a whole by the adapter on every save
that affects it, from Endpoints, Workers' `endpointRefs` and their Runtime Agents (label
`app.kubernetes.io/managed-by: adc-runtime-adapter`; not owner-labelled because it aggregates
many owners). *Revised 2026-12-10 r6:* shared by all proxy instances — each instance loads
only the entries of the sides it serves (`inbound.proxy.instances[].sides`); it carries only
what authentication needs (webhook payload options moved to the agentgateway webhook policy,
§6.4).

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: adc-inbound-routes
  namespace: <console-ns>
  labels: {app.kubernetes.io/managed-by: adc-runtime-adapter, console.adc.dev/adapter-version: "1"}
data:
  routes.yaml: |
    version: 1
    hash: "sha256:…"                                   # of everything below
    sides:
      internal: {basePath: "", port: 8080, instance: adc-inbound}
      external: {basePath: "", port: 8081, instance: adc-inbound}
    upstream: http://adc-ingress.<console-ns>.svc.cluster.local:8080
    identity: {subjectPrefix: "endpoint:"}             # header from inbound.proxy.identityHeader = Authorization (V-9, SP-05)
    endpoints:                                         # enabled Endpoints only; disabled ones are omitted (→ 404)
    - name: <e>
      type: open|webhook|bearer-token
      sides: [internal, external]                      # enabled sides
      credential: {secret: adc-cred-<cred>, key: value}  # absent for open; secretRef → {secret: <name>, key: <key>}
      hash: "sha256:…"                                 # per-Endpoint hash
      webhook:                                         # webhook only: what the proxy needs to forward (signature: Standard Webhooks v1 or GitHub, fixed)
        forwardHeaders: [...]                          # = payload.includeHeaders (not stripped; used by the agentgateway policy)
    routes:                                            # one per (enabled Endpoint, Runtime Agent) subscription
    - {endpoint: <e>, runtimeAgent: <a>, worker: <w>, upstreamPath: /<e>/<a>}
      filters:                                         # adc-eye.1, webhook routes only, only if a gitRepositoryRefs entry of <w> has filterTo
      - {gitRepository: <g>, url: <spec.url>, path: <filterTo or absent>,
         auth: {credential: {secret: adc-cred-<cred>, key: value}, scheme: basic|bearer|header, username: …}}  # auth absent = anonymous
```

*Added 2026-12-16 (bead adc-eye.1, owner request for a demo; provisional decisions in
`owner-review/2026-12-14-orch/adc-eye.1.md`):* a route with `filters` is forwarded only for a
verified delivery that announces a newly opened pull request (GitHub `X-GitHub-Event:
pull_request`, action `opened`; Bitbucket Cloud `X-Event-Key: pullrequest:created`) of one of
the listed repositories (matched on the remote URL) whose changed files — listed by the proxy
from the provider API with the repository credential (GitHub `GET
/repos/{o}/{r}/pulls/{n}/files`; Bitbucket Cloud `GET
/2.0/repositories/{w}/{s}/pullrequests/{id}/diffstat`) — include one at or below `path` (no
`path` = any). Every other delivery is answered `202 {"forwarded":false,"reason":…}` and not
forwarded; a failed API lookup is `502`. The Bitbucket Cloud parts (and its `X-Hub-Signature:
sha256=…` signature, now accepted by the webhook verifier) are not tested against a live
Bitbucket endpoint.


### 6.6 Endpoint URLs shown by the console (agent cards not routed)

Per Runtime Agent `<a>` and subscribed Endpoint `<e>`, for each enabled side:
`<inbound.<side>.baseUrl>/<e>/<a>` — computed by the console from git and the Helm values (`05`
§5) and shown on the Worker and Endpoint pages together with the Endpoint type and its modes. A
disabled Endpoint is listed as disabled, without URLs. *(Status fields `endpointUrls[]`,
`subscribers[]` and the `routed` flag: Withdrawn (2026-12-11 r7: A-28).)*

The agent card (`<Endpoint URL>/.well-known/agent-card.json`) is not routed: agentgateway does
not forward extra path elements to kagent and the product owner decided that the agent card does
not matter (A-39, 2026-12-11 r7). Callers use the Endpoint URL as the A2A 1.0 JSON-RPC interface
URL. *(The r6 "later option" of a card `GET` rule with URL rewriting: Withdrawn (2026-12-11 r7: not requested) — A-39.)*

### 6.7 Removed

| Removed | Reason |
|---|---|
| Console Webhook Receiver; static route to `adc-webhook-receiver`; push-notification callback to the console | Withdrawn (2026-12-10: replaced by the Inbound Auth Proxy; the console keeps no invocation history, `00` §13.6). |
| Webhook path `<externalPath>/webhooks/<c>/<id>`, webhook-id modes (`worker-name`, `helm-default`), `inbound.targetModel`, `header-token` signature scheme, identity `webhook:<connection>` | Withdrawn (2026-12-10 r2–r3: inbound is the Endpoint kind; the URL names the Runtime Agent; `00` §14.1, §15.1). |
| Agent path prefix `<agentPathPrefix>/<a>` (`endpoints.agents.*BaseUrl`, e.g. `/agent/<a>`) | Withdrawn (2026-12-10 r2: URL is `<base-url>/<e>/<a>`). |
| Fan-out / duplication of one call to several subscribed Workers | Withdrawn (2026-12-10 r3, `00` §15.1). |
| Verbatim forwarding of `<rest>`/`<query>` to kagent (`ReplacePrefixMatch` on `<a>-inbound`) | Withdrawn (2026-12-10 r6, `00` §18.3: agentgateway rewrites to `POST /agents/<ns>/<a>` and drops them, §6.3). |
| Proxy-side mode classification, webhook → `SendMessage` conversion, `202 {taskId}` answer, `405` for non-POST on webhook Endpoints | Moved to agentgateway (2026-12-10 r6, `00` §18.3: proxy does authentication only, §6.4; the `405` is the `directResponse` of the webhook policy, I-06-29). The proxy variant as a fallback: Withdrawn (2026-12-11 r7: not requested) (A-40); if V-32 fails, where conversion happens is an open decision (I-06-26). |
| `400 modeNotAllowedForEndpointType` for A2A bodies on webhook Endpoints | Withdrawn (2026-12-11 r7, A-41: such bodies are wrapped like any other delivery). |
| Webhook delivery-id dedupe, accept timeout, replay window, failure rate limits; rotation overlap (`previous`); inbound concurrency limit `<a>-inbound-limits`; agent-card routing option | Withdrawn (2026-12-11 r7: not requested) (A-15, A-18, A-21, A-39, A-40). |
| Webhook result retrieval of any kind | Withdrawn (2026-12-10 r6, `00` §18.4: webhooks are input-only and asynchronous). |

---

## 7. A2A usage reference for callers (ADR-006)

*Rewritten 2026-12-10 r3–r5 (`00` §15.2, §16.3, §17); revised r6 (`00` §18.3–§18.5, §18.9):*
the caller chooses the mode **per request** with the **A2A 1.0** request form; the Endpoint
type limits the choice. Only A2A 1.0 method and field names are used (pre-1.0 names are
forbidden; the deny-list is `07` IT-IGW-12; [K573:docs/architecture/a2a-transports.md:33-38]).
The console shows this next to each Endpoint URL (UI-17, UI-22):

| Mode | A2A 1.0 request form ([K] §6) | `open` | `bearer-token` | `webhook` |
|---|---|---|---|---|
| async | `SendMessage` with `params.configuration.returnImmediately: true` → Task; then `GetTask` / `SubscribeToTask` (JSON-RPC on the same URL) or push to a **caller-supplied** `params.configuration.taskPushNotificationConfig.url` (or `CreateTaskPushNotificationConfig`) | yes | yes (same token) | every signed POST body — including an A2A request (A-41) — is wrapped by agentgateway into a new async `SendMessage` and answered `202 {"taskId"}`; **input-only** — no result retrieval, no task operations (`00` §18.4) |
| sync | `SendMessage` (no `returnImmediately`) | yes | yes | — (body wrapped as async input) |
| sync-streaming | `SendStreamingMessage` (SSE) | yes | yes | — (body wrapped as async input) |

* Header `A2A-Version: 1.0` (kagent treats a missing version as `0.3` and rejects it,
  [K573:docs/architecture/a2a-transports.md:58-64]); `bearer-token` callers send
  `Authorization: Bearer <token>`. For webhooks agentgateway sets the header itself (§6.4).
* All A2A operations are JSON-RPC `POST`s on the bare Endpoint URL. Extra path segments and
  query strings are accepted by the proxy and passed to agentgateway but never reach kagent
  (§6.3); the MVP defines no use for them. The agent card is not routed (§6.6, A-39).
* Results of webhook-triggered work are not retrievable through the webhook Endpoint; a Worker
  may report results through its own logic (e.g. an outbound Connection), which is
  Worker-specific. Callers that need results use an `open` or `bearer-token` Endpoint.
* Streaming: the ingress, the proxy and agentgateway must not buffer SSE ([K] §6 "Forward
  streaming responses without buffering"); the side ingress and the Cloudflare tunnel do not
  (V-27 verified 2026-12-12 G1, SP-30); neither do the proxy and `adc-ingress` (V-19 verified
  2026-12-14 G2, SP-23: events keep the model's spacing on both sides). On the external
  side a sync call without response for ~125 s gets `524` and an SSE stream silent that long
  is reset (Cloudflare, `04` ASM-23): long calls use `returnImmediately` + `GetTask` / push, or
  streaming with events or comments more often (proxy keep-alive: `09` Q-61).
* Push to in-cluster or HTTP URLs needs kagent `config.push.allowHttp` / `allowPrivateNetworks`
  (GAP-11).
* Sessions: `contextId` = kagent Session; one active execution per Session ([K] §6) — caller
  responsibility. All callers of one Endpoint share the principal `endpoint:<e>` — accepted
  (`00` §18.5); create several Endpoints to separate callers.
* Tracing: callers may send W3C `traceparent`; the proxy and agentgateway propagate it ([A] §7);
  kagent propagates `tracecontext` ([K] §7).

---

## 8. Status back-mapping (runtime → console conditions) — Withdrawn

**Withdrawn (2026-12-11 r7: A-28).** The console does not monitor ArgoCD sync, the cluster or
runtime status (`00` §19.5): no runtime field is mapped back to the console, and there are no
status ConfigMaps.

---

## 9. Worked example

*Rewritten 2026-12-10 r2–r5 (`00` §14.1, §15.3, §16.1–§16.2).* Console objects (full manifests
in `05` §3): Credentials `anthropic-api-key` (api-key), `github-ro-token` (bearer-token),
`github-webhook-secret` (webhook-shared-secret), `api-bearer-token` (bearer-token, value
generated in the Credential form — no inline creation, `00` §18.7);
Models `alpha` (`claude-haiku-5-5`, fields `maxTokens: 8192, promptCaching: true, cacheTTL: 5m`)
and `beta` (below); Prompts
`base-rules`, `pr-review` (below); Connection `github-api-ro` (read-only GitHub API);
GitRepository `widgets-repo` (*revised 2026-12-12 r8, `00` §20.6–§20.12:* `url:
https://github.com/acme/widgets`, `auth: {scheme: basic, username: x-access-token}` with a
token whose scopes allow fetch only; was "clone/fetch only, rules `info-refs`, `upload-pack`");
Endpoints
`github` (`webhook`, external only) and `api` (`bearer-token`, internal + external); Worker
`review` (`05` §3.6) with chain [base-rules, pr-review, inline text], Models [alpha, beta],
Connection github-api-ro, GitRepository widgets-repo, Endpoints [github, api].
→ Runtime Agents **`review-alpha`**, **`review-beta`**.

Additional console manifests not shown in `05` (`spec.yaml` only; envelope as in `05` §2.0):

```yaml
# model.beta
description: Stronger tier for complex reviews
permissions: {adminEdit: true, adminConnect: false}
provider: anthropic
modelId: claude-sonnet-5-5
baseUrl: https://api.anthropic.com
credentialRef: {name: anthropic-api-key}
fields: {maxTokens: 16000}
---
# prompt.pr-review
permissions: {adminEdit: false, adminConnect: false}
text: |
  You review pull requests on acme/widgets. Clone the repository as instructed, read the diff,
  and report correctness, security and style findings with file and line references.
```

Helm values used by the adapter (key names: `04` §9.1 is authoritative; `inbound.*`,
`runtime.kagent.harness` / `defaultTemplate` are proposals, I-06-20; `defaults`,
`inbound.proxy.instances` are r6 proposals, `models.providers` is an r7 proposal, I-06-24):

```yaml
namespaces: {runtime: <runtime-ns>}                         # chosen by the installer (00 §19.5); everything else is in the console namespace <console-ns>
storage: {backend: configmap}
runtime:
  adapter: kagent
  kagent:
    namespace: kagent
    a2aHost: kagent-controller.kagent.svc.cluster.local      # V-10 resolved 2026-12-12 G1 (SP-16)
    a2aPort: 8083
    harness:                                                 # single harness (00 §14.5, §15.5)
      name: adc-kagent
      image: registry.example.com/adc/kagent-harness@sha256:<digest>   # own image, §5.2.1
    defaultTemplate: {name: adc-default-kagent, spec: {tools: [], skills: []}}
  egressGateway:
    name: adc-egress
    listenerPort: 8080             # baseUrl, tokenHeader: withdrawn 2026-12-14 (A6, §2.3)
secrets:
  storeRef: {kind: ClusterSecretStore, name: adc-store}
  remoteKeyPrefix: adc/
endpoints:
  external: {url: https://console.example.com}               # console UI/API (unchanged)
inbound:                                                     # §6.1
  internal:
    baseUrl: https://agents.internal.example.com
    ingress: {gateway: {name: adc-internal, namespace: <console-ns>, sectionName: https}, hostname: agents.internal.example.com}
    dns: {provider: external-dns, zone: internal.example.com}
  external:
    baseUrl: https://api.example.com
    ingress: {gateway: {name: adc-edge, namespace: <console-ns>, sectionName: https}, hostname: api.example.com}
    dns: {provider: external-dns, zone: example.com}
  proxy:
    instances: [{name: adc-inbound, sides: [internal, external], replicas: 2, ports: {internal: 8080, external: 8081, ops: 9090}}]
gitRepositories:
  cloneRoot: /data/adc/repos                                 # r8, 00 §20.9: <cloneRoot>/<GitRepository name>; default 00 §24.2
  cloneInstructionsTemplate: <default of §5.2>
models:                                                      # r7, 05 §3.2.1 (fields abbreviated)
  providers:
    anthropic: {models: [claude-haiku-5-5, claude-sonnet-5-5], fields: [{name: maxTokens, type: integer}, {name: promptCaching, type: boolean, default: false}, {name: cacheTTL, type: enum, values: ["5m", "1h"], default: "5m"}, …]}
    # bedrock: {models: [], fields: […]}                    # post-MVP (r9, 00 §21.7)
    # openai:  {models: [], fields: […]}                    # post-MVP (r9, 00 §21.8)
defaults:                                                    # new r6, 05 §2.2.1 (shipped chart defaults)
  worker:        {permissions: {adminEdit: false, adminConnect: false}}
  prompt:        {permissions: {adminEdit: false, adminConnect: false}}
  model:         {permissions: {adminEdit: true,  adminConnect: false}}
  connection:    {permissions: {adminEdit: true,  adminConnect: false}}
  gitrepository: {permissions: {adminEdit: true,  adminConnect: false}}
  credential:    {permissions: {adminEdit: true,  adminConnect: true}}   # 00 §30
  endpoint:      {permissions: {adminEdit: true,  adminConnect: false}, internal: true, external: false}
```

*(2026-12-14, bead adc-6yi.7:)* the manifests of §9.1-§9.3 are generated by the generator core
and the kagent adapter from the objects above in `pkg/runtime/kagent/worked_example_test.go`
(`TestWorkedExample`); the full output is the golden file
`pkg/runtime/kagent/testdata/worked-example.golden.yaml`, accepted by the pinned CRDs (server-side
dry-run, `make golden`). Where this section and the golden file differ, the golden file shows the
current output. The `connections` and `git.widgets-repo` texts below follow it: the
GitRepository is listed like a Connection (§5.2: origin `git`, its derived rule `GET, POST
/acme/widgets/…`), and the clone instructions end with the commit identity (A-73).

Labels are abbreviated below as `<owner labels>` (§1.3: `managed-by`, `owner-kind`,
`owner-name`, `runtime-agent` on per-agent objects, `adapter-version`).

### 9.1 Generated in the runtime namespace (kagent + ESO)

```yaml
# --- Helm-rendered (referenced, not generated) ---
apiVersion: api.kagent.dev/v1alpha3
kind: Harness
metadata: {name: adc-kagent, namespace: <runtime-ns>}
spec:
  kagent: {}                                   # [K] §2: exactly one of kagent|codex|claude|byo
  workload:
    image: registry.example.com/adc/kagent-harness@sha256:<digest>   # [K573:go/api/v1alpha3/harness_types.go:110-117]
  substrate:
    workerPoolRef: {name: kagent-default}      # [K] §2
---
apiVersion: api.kagent.dev/v1alpha3
kind: AgentTemplate
metadata: {name: adc-default-kagent, namespace: <runtime-ns>}
spec: {tools: [], skills: []}                  # platform MCP tools / Skills (§3.6.1)
---
# --- Inference Credential (one per Credential used by a Model) ---
apiVersion: external-secrets.io/v1
kind: ExternalSecret
metadata: {name: adc-cred-anthropic-api-key, namespace: <runtime-ns>, labels: <owner labels: Credential anthropic-api-key>, annotations: {force-sync: "1"}}
spec:
  # refreshInterval: ESO default (r7)
  secretStoreRef: {kind: ClusterSecretStore, name: adc-store}
  target: {name: adc-cred-anthropic-api-key, creationPolicy: Owner}
  data:
  - secretKey: value
    remoteRef: {key: adc/credentials/<id:anthropic-api-key>, property: value}
---
# --- Models (adc-model-beta identical except model: claude-sonnet-5-5, anthropic: {baseUrl, maxTokens: 16000}) ---
apiVersion: api.kagent.dev/v1alpha3
kind: ModelConfig
metadata: {name: adc-model-alpha, namespace: <runtime-ns>, labels: <owner labels: Model alpha>}
spec:
  provider: Anthropic
  model: claude-haiku-5-5
  apiKeySecret: adc-cred-anthropic-api-key     # injected as x-api-key [K:go/core/internal/translator/credentials.go:263-267]
  apiKeySecretKey: value
  anthropic:
    baseUrl: https://api.anthropic.com         # Model baseUrl
    maxTokens: 8192                            # only the fields set on the Model (§3.2)
    promptCaching: true
    cacheTTL: 5m
---
# --- Prompt library: adc-prompt-base-rules, adc-prompt-pr-review (label kagent.dev/prompt-library: "true", data.prompt; §3.3) ---
# --- Worker-owned prompt segments ---
apiVersion: v1
kind: ConfigMap
metadata: {name: adc-worker-review, namespace: <runtime-ns>, labels: {<owner labels: Worker review>, kagent.dev/prompt-library: "true"}}
data:
  inline-3: |-
    Only comment on lines changed by the pull request.
  connections: |-
    ## Available connections (system-generated)
    You can reach external systems ONLY through the URLs below. Never add credentials yourself:
    they are injected by the gateway. If a response contains an absolute URL for the same system
    (for example a pagination Link header), replace its origin with the base URL listed here.
    Use curl for HTTP requests (jq is available for JSON, git for repositories).

    - github-api-ro: Read-only GitHub REST API for acme/widgets (issues, PRs, contents)
      Base URL: http://adc-egress-github-api-ro.<console-ns>.svc.cluster.local:8080/api  (= https://api.github.com)
      Allowed: GET, HEAD /repos/acme/widgets/…; GET /rate_limit/…
    - widgets-repo: acme/widgets source
      Base URL: http://adc-egress-widgets-repo.<console-ns>.svc.cluster.local:8080/git  (= https://github.com)
      Allowed: GET, POST /acme/widgets/…
  git.widgets-repo: |-
    ## Git repository widgets-repo (system-generated)
    Before working on this repository, make sure you have an up-to-date clone in /data/adc/repos/widgets-repo:
      if [ -d /data/adc/repos/widgets-repo/.git ]; then
        git -C /data/adc/repos/widgets-repo fetch origin && git -C /data/adc/repos/widgets-repo remote set-head origin --auto && git -C /data/adc/repos/widgets-repo checkout --detach origin/HEAD
      else
        git clone http://adc-egress-widgets-repo.<console-ns>.svc.cluster.local:8080/git/acme/widgets /data/adc/repos/widgets-repo
      fi
      git -C /data/adc/repos/widgets-repo config user.name "review" && git -C /data/adc/repos/widgets-repo config user.email "review@noreply.invalid"
---
# --- Per Runtime Agent (review-beta identical except names and modelConfig adc-model-beta) ---
# EgressPolicy review-alpha-egress as in §4 with two destinations (revised 2026-12-14, A6):
#   http://adc-egress-github-api-ro.<console-ns>.svc.cluster.local:8080 and
#   http://adc-egress-widgets-repo.<console-ns>.svc.cluster.local:8080 (no gateway token).
apiVersion: api.kagent.dev/v1alpha3
kind: AgentTemplate
metadata: {name: review-alpha, namespace: <runtime-ns>, labels: <owner labels: Worker review, runtime-agent review-alpha>}
spec:
  description: Reviews pull requests on acme/widgets and comments with findings
  modelConfig: {name: adc-model-alpha}
  tools: []                                    # copied from adc-default-kagent (§3.6.1)
  skills: []
  promptTemplate:
    dataSources:
    - {name: adc-prompt-base-rules, alias: adc-prompt-base-rules}
    - {name: adc-prompt-pr-review, alias: adc-prompt-pr-review}
    - {name: adc-worker-review, alias: adc-worker-review}
  systemPrompt: |-
    {{include "adc-prompt-base-rules/prompt"}}

    {{include "adc-prompt-pr-review/prompt"}}

    {{include "adc-worker-review/inline-3"}}

    {{include "adc-worker-review/connections"}}

    {{include "adc-worker-review/git.widgets-repo"}}
---
apiVersion: api.kagent.dev/v1alpha3
kind: Agent
metadata: {name: review-alpha, namespace: <runtime-ns>, labels: <owner labels: Worker review, runtime-agent review-alpha>}
spec:
  template: {ref: {name: review-alpha}}
  harnessRef: {name: adc-kagent}               # same for every Worker; immutable [K] §2
  egressPolicyRefs: [{name: review-alpha-egress}]
```

### 9.2 Generated in the console namespace: egress (agentgateway + ESO)

Connection `github-api-ro` (origin `api`) and GitRepository `widgets-repo` (origin `git`) are
translated with the same §3.4 table. *(Revised 2026-12-14, owner decision A6, `00` §25:)* add
`Service adc-egress-github-api-ro` and `Service adc-egress-widgets-repo` (§2.3); each HTTPRoute
gets `hostnames: [<service>.<console-ns>.svc.cluster.local]` and its match paths lose the
`/c/<c>` prefix (`/api/repos/acme/widgets`, `/api/rate_limit`, `/git/acme/widgets`); the access
policy and gateway-keys rows below are withdrawn.

| Object | `github-api-ro` | `widgets-repo` |
|---|---|---|
| `AgentgatewayBackend` | `github-api-ro-api` → `api.github.com:443`, SNI | `widgets-repo-git` → `github.com:443`, SNI |
| `HTTPRoute` (rules) | `github-api-ro-api`: `r-7f3a9c` (PathPrefix `/c/github-api-ro/api/repos/acme/widgets`, GET/HEAD → `ReplacePrefixMatch /repos/acme/widgets`), `r-2b81d0` (PathPrefix `/c/github-api-ro/api/rate_limit`, GET → `ReplacePrefixMatch /rate_limit`) (*revised 2026-12-12 round 8, `00` §20.5:* rule ids instead of names, no Exact) *(corrected 2026-12-12 G1, SP-39, §3.4: one route rule per method — `r-7f3a9c-get`, `r-7f3a9c-head`, `r-2b81d0-get`)* | `widgets-repo-git`: one derived rule `git` (PathPrefix `/c/widgets-repo/git/acme/widgets`, GET and POST → `ReplacePrefixMatch /acme/widgets`; *revised 2026-12-12 r8, `00` §20.6, §20.7, §20.11, §3.5*) *(corrected 2026-12-12 G1, SP-39: route rules `git-get` and `git-post`, one method each)*. Push requests pass the gateway; GitHub refuses them because the token cannot push. *(Superseded: Exact rules `info-refs` / `upload-pack`, "no `receive-pack` rule → pushing is impossible through the gateway".)* |
| access policy *(withdrawn 2026-12-14, A6)* | `github-api-ro-api-access` (`apiKeyAuthentication` on `adc-gwkeys-github-api-ro`) | `widgets-repo-git-access` (`adc-gwkeys-widgets-repo`) |
| credential policies | `github-api-ro-api-cred` (targets the whole HTTPRoute `github-api-ro-api`; the credential of origin `api`, `00` §31 — was the Connection's one credential, r8 `00` §20.5): `adc-cred-github-ro-token` key `value`, `Authorization: Bearer ` | `widgets-repo-git-cred` for `auth.scheme: basic`, username `x-access-token`, `adc-cred-github-widgets-token` key `value` (the token as stored): building `Authorization: Basic base64(x-access-token:<token>)` is **unknown — spike required** (`09` group B, `02` Q-59); no manifest is shown until then (*revised 2026-12-12 r8, `00` §20.12; superseded: per-rule `…-info-refs-cred`, `…-upload-pack-cred` with a pre-encoded `adc-cred-github-git-basic`*) *(2026-12-12 G1, SP-39: manifest below the table)* |
| gateway keys *(withdrawn 2026-12-14, A6)* | `adc-gwkeys-github-api-ro` keys `review-alpha`, `review-beta` | `adc-gwkeys-widgets-repo` keys `review-alpha`, `review-beta` |

`ExternalSecret adc-cred-github-ro-token` serves the API Connection and `adc-cred-github-git-basic`
the GitRepository (key `value` each; the git Credential holds `base64("x-access-token:" + token)`,
Design default (r7, not a product-owner decision), `05` DM-Q-24, §3.1). *Revised 2026-12-12 r8
(`00` §20.12):* the GitRepository's Credential is `adc-cred-github-widgets-token` and holds the
plain token; the username is in `auth.username` (superseded: the pre-encoded
`adc-cred-github-git-basic`).

*(2026-12-12 G1, SP-39 — shape verified on agentgateway v1.8.1; the username is shown as a CEL
string literal, which is one of the two open options of §3.5:)*

```yaml
apiVersion: agentgateway.dev/v1alpha1
kind: AgentgatewayPolicy
metadata: {name: widgets-repo-git-cred, namespace: <console-ns>}
spec:
  targetRefs: [{group: gateway.networking.k8s.io, kind: HTTPRoute, name: widgets-repo-git}]
  backend:
    auth:
      secretRef: {name: adc-cred-github-widgets-token, key: value}   # token as stored
      location: {header: {name: X-ADC-Git-Token}}                     # temporary header, no prefix
    transformation:                                                   # backend phase only
      request:
        set:
        - name: Authorization
          value: '"Basic " + base64.encode(bytes("x-access-token:" + request.headers["x-adc-git-token"]))'
        remove: [X-ADC-Git-Token]
```

### 9.3 Generated in the console namespace: inbound (Endpoints `github`, `api`)

```yaml
# --- Endpoint Credentials (read by the proxy) ---
apiVersion: external-secrets.io/v1
kind: ExternalSecret
metadata: {name: adc-cred-github-webhook-secret, namespace: <console-ns>, labels: <owner labels: Credential github-webhook-secret>, annotations: {force-sync: "1"}}
spec:
  # refreshInterval: ESO default (r7)
  secretStoreRef: {kind: ClusterSecretStore, name: adc-store}
  target: {name: adc-cred-github-webhook-secret, creationPolicy: Owner}
  data:
  - secretKey: value
    remoteRef: {key: adc/credentials/<id:github-webhook-secret>, property: value}
---
# adc-cred-api-bearer-token: identical shape (remoteRef adc/credentials/<id:api-bearer-token>)
# Store outside Kubernetes (r9, 00 §21.2): also one PushSecret adc-push-<id> per Credential
# (github-webhook-secret, api-bearer-token, and anthropic-api-key of §9.1), shape in §3.1.1.
# --- Ingress routes: one per (Endpoint, enabled side) ---
apiVersion: gateway.networking.k8s.io/v1
kind: HTTPRoute
metadata: {name: adc-ep-github-external, namespace: <console-ns>, labels: <owner labels: Endpoint github>}
spec:
  parentRefs: [{name: adc-edge, namespace: <console-ns>, sectionName: https}]
  hostnames: [api.example.com]
  rules:
  - name: endpoint
    matches: [{path: {type: PathPrefix, value: /github}}]
    backendRefs: [{name: adc-inbound, port: 8081}]
---
# adc-ep-api-external: same with /api; adc-ep-api-internal: parentRef adc-internal,
# hostnames [agents.internal.example.com], /api, backend port 8080. No adc-ep-github-internal
# (github has internal: false).
# --- agentgateway inbound routes: one per Runtime Agent, one rule per subscribed Endpoint ---
apiVersion: gateway.networking.k8s.io/v1
kind: HTTPRoute
metadata: {name: review-alpha-inbound, namespace: <console-ns>, labels: <owner labels: Worker review, runtime-agent review-alpha>}
spec:
  parentRefs: [{name: adc-ingress}]
  rules:
  - name: ep-github                                # webhook rule: no method match (§6.3; 405 from the webhook policy)
    matches: [{path: {type: PathPrefix, value: /github/review-alpha}}]
    filters:
    - {type: URLRewrite, urlRewrite: {path: {type: ReplaceFullPath, replaceFullPath: /agents/<runtime-ns>/review-alpha}}}
    backendRefs: [{group: agentgateway.dev, kind: AgentgatewayBackend, name: adc-kagent-a2a}]
  - name: ep-api
    matches: [{path: {type: PathPrefix, value: /api/review-alpha}, method: POST}]
    filters:
    - {type: URLRewrite, urlRewrite: {path: {type: ReplaceFullPath, replaceFullPath: /agents/<runtime-ns>/review-alpha}}}
    backendRefs: [{group: agentgateway.dev, kind: AgentgatewayBackend, name: adc-kagent-a2a}]
---
apiVersion: agentgateway.dev/v1alpha1
kind: AgentgatewayPolicy
metadata: {name: review-alpha-inbound-rewrite, namespace: <console-ns>, labels: <owner labels: Worker review, runtime-agent review-alpha>}
spec:
  targetRefs:                                      # ep-api only: the webhook rule ep-github is not a target (2026-12-12 G1, SP-35)
  - {group: gateway.networking.k8s.io, kind: HTTPRoute, name: review-alpha-inbound, sectionName: ep-api}
  traffic:
    transformation:
      request:
        set: [{name: ":path", value: "'/agents/<runtime-ns>/review-alpha'"}]   # drops <rest> and query (§6.3)
---
# AgentgatewayPolicy review-alpha-ep-github-webhook: as in §6.4 (incl. its own :path set) with sectionName ep-github,
# preamble "A GitHub webhook event was received. Review it according to your instructions."
# and header lines for X-GitHub-Event, X-GitHub-Delivery.
# review-beta-inbound, review-beta-inbound-rewrite, review-beta-ep-github-webhook: identical except names/paths (review-beta)
# --- Proxy routing table ---
apiVersion: v1
kind: ConfigMap
metadata: {name: adc-inbound-routes, namespace: <console-ns>, labels: {app.kubernetes.io/managed-by: adc-runtime-adapter, console.adc.dev/adapter-version: "1"}}
data:
  routes.yaml: |
    version: 1
    hash: "sha256:9c41…"
    sides: {internal: {basePath: "", port: 8080, instance: adc-inbound}, external: {basePath: "", port: 8081, instance: adc-inbound}}
    upstream: http://adc-ingress.<console-ns>.svc.cluster.local:8080
    identity: {subjectPrefix: "endpoint:"}
    endpoints:
    - name: github
      type: webhook
      sides: [external]
      credential: {secret: adc-cred-github-webhook-secret, key: value}
      hash: "sha256:1e07…"
      webhook:
        forwardHeaders: [X-GitHub-Event, X-GitHub-Delivery]
    - name: api
      type: bearer-token
      sides: [internal, external]
      credential: {secret: adc-cred-api-bearer-token, key: value}
      hash: "sha256:5b2d…"
    routes:
    - {endpoint: github, runtimeAgent: review-alpha, worker: review, upstreamPath: /github/review-alpha}
    - {endpoint: github, runtimeAgent: review-beta,  worker: review, upstreamPath: /github/review-beta}
    - {endpoint: api,    runtimeAgent: review-alpha, worker: review, upstreamPath: /api/review-alpha}
    - {endpoint: api,    runtimeAgent: review-beta,  worker: review, upstreamPath: /api/review-beta}
```

Endpoint URLs displayed by the console (computed from git and the Helm values, `05` §5):

| Runtime Agent | `github` (webhook, async) | `api` (bearer-token, async/sync/sync-streaming) |
|---|---|---|
| `review-alpha` | `https://api.example.com/github/review-alpha` | `https://agents.internal.example.com/api/review-alpha`, `https://api.example.com/api/review-alpha` |
| `review-beta` | `https://api.example.com/github/review-beta` | `https://agents.internal.example.com/api/review-beta`, `https://api.example.com/api/review-beta` |

Request walk-through (proxy steps and agentgateway processing §6.4; *revised r6*):

| Request | Result |
|---|---|
| GitHub `POST https://api.example.com/github/review-alpha` with a valid `X-Hub-Signature-256` (`00` §19.7 Q-58; a sender using Standard Webhooks headers `webhook-id`, `webhook-timestamp`, `webhook-signature` is handled the same) | Cloudflare tunnel (MVP; *was "tunnel/API Gateway", r9 `00` §21.1*) → `adc-edge` → `adc-ep-github-external` → proxy :8081 (signature checked, signature header stripped, identity `endpoint:github`) → `adc-ingress` `/github/review-alpha` → policy `review-alpha-ep-github-webhook` converts the body into `SendMessage` + `returnImmediately` → kagent `POST /agents/<runtime-ns>/review-alpha` → response shaped to `202 {"taskId"}` |
| same with a bad signature | 401 (proxy) |
| `POST https://api.example.com/github/review-gamma` (no such Runtime Agent) or `…/github` (no agent segment) | 404 (proxy) |
| `POST https://agents.internal.example.com/github/review-alpha` (github has no internal side) | 404 (no ingress route; if reached directly, the proxy answers 404) |
| `POST https://api.example.com/api/review-beta`, `Authorization: Bearer <token>`, `A2A-Version: 1.0`, `SendStreamingMessage` | 200 SSE stream (sync-streaming) |
| same on `…/github/review-beta` with a valid signature and a JSON-RPC `SendStreamingMessage` (or `GetTask`) body | wrapped as text into a new async `SendMessage` → `202 {"taskId"}` (A-41; webhooks are input-only) |
| `POST https://api.example.com/api/review-alpha`, `SendMessage` with `returnImmediately: true`, then `GetTask` on the same URL | Task id, then task state/result |
| `POST https://api.example.com/api/review-alpha/tasks/42?x=1` (with token) | proxy forwards `/api/review-alpha/tasks/42?x=1` verbatim to agentgateway; agentgateway sends kagent `POST /agents/<runtime-ns>/review-alpha` (no `/tasks/42`, no query); kagent answers per the JSON-RPC body |
| `GET https://api.example.com/api/review-alpha/.well-known/agent-card.json` (with token) | 404 from agentgateway (card not routed, A-39) |
| `GET https://api.example.com/github/review-alpha` (valid signature over the empty body) | 405 from agentgateway (webhook policy, I-06-29; verified SP-35) |
| Body of 2 MiB | no proxy limit (`00` §19.6); agentgateway buffers the whole body up to `buffer.request.maxBytes` (`413` above it; without the key ~2 MiB and `503`; value 16Mi, `09` A-51, `00` §26.4; SP-35) |
| Endpoint `api` set to `internal: false, external: false` | all `…/api/…` URLs → 404; `adc-ep-api-*`, the `ep-api` rules and the `api` entries/routes are removed; `adc-cred-api-bearer-token` kept (A-07); the console shows the Endpoint as disabled |

### 9.4 Object count for this example

*(Recomputed 2026-12-14 after owner decision A6, bead adc-6yi.7, from the generated output:
`TestWorkedExample` checks these counts per namespace and kind.)* 34 generated objects:

Runtime namespace (12): 2 Agents, 2 AgentTemplates, 2 EgressPolicies (one destination per
Connection / GitRepository Service each), 2 ModelConfigs, 3 ConfigMaps (`adc-prompt-base-rules`,
`adc-prompt-pr-review`, `adc-worker-review`), 1 ExternalSecret (`adc-cred-anthropic-api-key`,
+1 Secret). Helm-rendered, not generated: 1 Harness, 1 AgentTemplate `adc-default-kagent`.

Console namespace, egress (10): 2 Services (`adc-egress-github-api-ro`,
`adc-egress-widgets-repo`), 2 AgentgatewayBackends, 2 HTTPRoutes (5 rules: `r-7f3a9c-get`,
`r-7f3a9c-head`, `r-2b81d0-get`, `git-get`, `git-post`), 2 credential AgentgatewayPolicies
(`github-api-ro-api-cred`, `widgets-repo-git-cred`), 2 ExternalSecrets (`adc-cred-github-ro-token`,
`adc-cred-github-widgets-token`, +2 Secrets). No access policies and no `adc-gwkeys-*` (withdrawn,
A6).

Console namespace, inbound (12): 3 ingress HTTPRoutes (`adc-ep-github-external`,
`adc-ep-api-internal`, `adc-ep-api-external`), 2 agentgateway inbound HTTPRoutes (4 rules) with
2 rewrite policies and 2 webhook policies, 1 routing-table ConfigMap (2 Endpoint entries, 4
routes), 2 ExternalSecrets (`adc-cred-github-webhook-secret`, `adc-cred-api-bearer-token`, +2
Secrets). A Credential store outside Kubernetes adds one PushSecret `adc-push-<id>` per
Credential (5; §3.1.1); the example uses the chart's Kubernetes-backed store `adc-store`.

DNS: 2 hostnames (proposed via external-dns; *r9, `00` §21.3, §21.4:* in the MVP deployment
`api.example.com` would be a CNAME to the tunnel and `agents.internal.example.com` a BIND9
record, §6.2). Git: 14 console-object ConfigMaps (5 Credentials: `anthropic-api-key`,
`github-ro-token`, `github-widgets-token`, `github-webhook-secret`, `api-bearer-token`; 2 Models,
2 Prompts, 1 Connection, 1 GitRepository, 2 Endpoints, 1 Worker) plus the 34 generated
manifests under `generated/` (*revised 2026-12-11 r7, `00` §19.5*), not the Helm-rendered ones
and not the Secrets that ESO creates. *(Status ConfigMaps: Withdrawn (2026-12-11 r7: A-28).)*
*(Withdrawn vs r1: 2 LLM Backends/Routes/Policies, 2 per-Model gateway keys, the `-claude`
ModelConfig variants, per-agent `git.<c>.<m>` keys. Withdrawn by A6: 2 gateway-token
ExternalSecrets, 2 access policies, 2 `adc-gwkeys-*` ExternalSecrets.)*

---

## 10. GAP list (console features the runtimes cannot express today)

*Revised 2026-12-11 r7 (`00` §19.1.2):* the last column no longer contains fallbacks designed
ahead of a spike. For each open GAP it states what is unknown, the spike / verification item, and
which decisions wait for the result. Known limitations that need no spike say so.

| ID | Console feature | Runtime limitation / what is unknown (evidence) | Status; decisions waiting on the result |
|---|---|---|---|
| GAP-01 | Thinking / effort for **Anthropic** models (adaptive thinking + `output_config.effort`) | kagent `AnthropicConfig` has no thinking/effort field; the Go ADK request builder never sets them; the Anthropic client drops `thinking` blocks and never replays them ([KH] Q2, Q5; [K573:go/adk/pkg/models/anthropic_adk.go:64-117, 350-394, 445-464]). | Known limitation; external dependency: the product owner's upstream kagent PR (§3.2; `09` group B, GAP-01 note). Until then the `anthropic` field list has no such field (`00` §19.4). Waits for the PR: which fields installers add to `models.providers.anthropic.fields[]`. |
| GAP-02 | ~~`maxTokens` / sampling parameters with a Claude-family harness~~ | — | **Withdrawn (2026-12-10 r2–r5: single kagent harness for all Workers, `00` §14.5).** |
| GAP-03 | Path/method egress rules; several Connections per origin with different Credentials; per-rule credential injection | kagent EgressPolicy is origin-only, no methods, one credential per origin+header ([K] §4) | Known limitation, addressed by design: agentgateway behind a single gateway origin (ADR-003, §2). *(2026-12-16, `00` §31:)* Connection credentials are per origin, matching kagent's one credential per origin; for the later move to kagent's egress, `in: query` and two Connections of one Worker on the same origin with different credentials remain outside kagent's model (§3.4 note). |
| GAP-04 | Several GitRepositories per Worker, always up to date | kagent workspace: max 1 repo, checkout at preparation only, no fetch at session start, credential only during preparation; not for Python ADK/BYO ([K] §4) | Known limitation; clone instructions in the system prompt (§5.2, FR-112, `00` §11). The workspace mapping is designed when kagent ships multi-repo workspaces (§5.4). |
| GAP-05 | ~~Changing a Worker's harness profile~~ | — | **Withdrawn (2026-12-10 r2–r5, `00` §14.5).** Sessions after Agent recreation: V-11. |
| GAP-06 | Inbound calls with HMAC signatures (webhook Endpoints) and bearer tokens | agentgateway has no HMAC verification ([A] §5); kagent has no inbound trigger endpoint ([K] §6) | Known limitation, addressed by design: authentication in the Inbound Auth Proxy built by this project (`00` §14.4, §18.3). |
| GAP-07 | Per-agent caller identity at the gateway | No verified workload identity without a mesh/mTLS ([A] §3); kagent injection requires the client to send a placeholder header ([K] §4). **Unknown:** the placeholder contract for a custom header with empty prefix (V-3); the `apiKeyAuthentication` Secret layout and `location` shape (V-4). | Design: per-agent gateway token (§2.4). Waits for SP-01 / SP-02 (V-3, V-4): whether per-agent authorization works as designed; if not, how Worker isolation on egress is achieved is an open decision (`09` R-01). *(Istio ambient hardening option: Withdrawn (2026-12-11 r7: not requested).)* **Resolved 2026-12-12 G1 (SP-01, SP-02; `test/spikes/sp-01/RESULTS.md`, `test/spikes/sp-02/RESULTS.md`):** works as designed — the token is injected over any header value and never added, the agent cannot see or choose it, `apiKeyAuthentication` with `adc-gwkeys-<c>` (one entry per agent) admits exactly the attached agents (§2.4 items 2–4). Open: a route whose access policy is missing is open (`09` A-54). *(Moot 2026-12-14, owner decision A6, `00` §25: gateway tokens dropped; per-Connection hostnames, §2.3.)* |
| GAP-08 | ~~`rw-branch` branch-prefix enforcement~~ | — | **Withdrawn (2026-12-10, `00` §13.9, §14.2).** |
| GAP-09 | Prompt metadata and many Prompts per Worker | Prompt library is a label; no description; `dataSources` MaxItems 20 ([K] §5) | Known limitation. Description kept in the console (and our own annotation). More than 20 data sources are rejected by kagent (not reported by the console, A-28). *(Console-side limit 18 − D, DM-INV-21: Withdrawn (2026-12-11 r7: not requested) — A-26.)* |
| GAP-10 | ~~Max concurrency per Worker~~; invocation mode | Not kagent concepts; one active execution per Session ([K] §6) | No Worker invocation mode (caller picks per request, §7). *(Concurrency limit `maxConcurrentInvocations`: Withdrawn (2026-12-11 r7: not requested) — A-18.)* |
| GAP-11 | Async push callbacks to in-cluster/HTTP URLs | kagent push defaults `allowHttp`/`allowPrivateNetworks` false ([K] §6, `config.push.*`) | Known limitation; concerns **callers** that register push URLs (platform sets the flags if needed). No console decision waits. |
| GAP-12 | Absolute URLs / cross-host redirects from origins | Path-prefix scheme only routes URLs the agent builds from the base URL (§2.3) | Known limitation; prompt instruction to rewrite origins; the admin adds extra origins to the Connection where needed. |
| GAP-13 | Credential injection into a query parameter (`in: query`) | Supported as a `location` kind in agentgateway, but the field name was not captured ([A] §2). **Unknown:** the field (V-7). | Waits for SP-19 (V-7): the generated `location` for `in: query`; whether `in: query` is offered in the MVP if it cannot be expressed is an open decision. **Resolved 2026-12-12 G1 (SP-19, `test/spikes/sp-19/RESULTS.md`): supported** — `backend.auth.location.queryParameter.name` (§3.4 credential row). Limits: no prefix (format `{{value}}` only), value form-urlencoded, the whole client query re-serialised form-style; `in: query` is offered on these terms (`09` A-56; `00` §25.4, §26.2 item 3). |
| GAP-14 | Glob/regex path rules | Prefix stripping per Connection works only with PathPrefix/Exact matches [GW] | Known limitation; `pathMatch: Prefix|Exact` only (`05` I-4). *Revised 2026-12-12 round 8 (`00` §20.5):* prefix only — the product owner chose path prefixes, no exact match. |
| GAP-15 | Status of agentgateway policies/backends | **Withdrawn (2026-12-11 r7: A-28)** — the console maps no runtime status. | — |
| GAP-16 | ~~Streamed "thinking" in sync-streaming~~ | — | **Withdrawn (2026-12-10, `00` §13.6).** |
| GAP-17 | Inference egress while an EgressPolicy is attached | kagent adds the model base-URL origin to the agent's egress destinations itself ([K:go/core/internal/translator/adkconfig/builder.go:295-316]). **Unknown:** whether this still holds with `egressPolicyRefs` (V-13). | Waits for SP-03 (V-13): whether Workers with Connections can reach their Model's `baseUrl`; if not, how inference egress is allowed is an open decision (A-30 says these APIs are permitted for the Worker's agents). **Resolved 2026-12-12 G1 (SP-03, `test/spikes/sp-03/RESULTS.md`):** yes — the Model origin is part of the base set kagent compiles per Agent revision; EgressPolicy grants are added on top (§3.6 `connectionRefs` row); nothing to add in the console. Side facts accepted for the MVP (`09` A-55; `00` §26.1 item 2): `https://api.anthropic.com:443` is always reachable for Anthropic Models, and tool code can call the Model origin with the key injected. |
| GAP-18 | Caller identity on calls into Runtime Agents | `trusted-proxy` ignores `X-User-Id`, trusts an unverified JWT ([K] §6). **Unknown:** header and claims kagent expects (V-9). | Design: the proxy forwards a JWT `sub: endpoint:<e>` (§6.4). **Resolved 2026-12-12 G1, SP-05 (V-9):** header `Authorization: Bearer <JWT>` (exactly one), claims `sub`, constant `iss`, `exp` (§6.4 Identity); R-03 confirmed by test. Open owner decisions: `09` A-49 (signing, `iss` value), A-50 (`X-Share-Token`). |
| GAP-19 | AWS Connections: SigV4 request signing per Connection credential | Not a static header injection; agentgateway `backend.auth.aws` exists ([A] §2). **Unknown:** its use with a per-Connection credential from a materialised Secret. | **Post-MVP** (*2026-12-12 r9, `00` §21.9:* SigV4-signed Connections are not offered in the MVP; SP-06 deferred). After the MVP: waits for SP-06 — whether SigV4 Connections can be offered and with which binding fields. *(Pre-made fallback "SigV4 unsupported, `NotSupported`": Withdrawn (2026-12-11 r7: not requested).)* |
| GAP-20 | Changed credential values reach consumers without restart (UC-14) | **Unknown:** whether kagent (ModelConfig key, EgressPolicy-injected gateway token), agentgateway (`backend.auth`, `apiKeyAuthentication`) and the proxy pick up changed Secret data without restart ([K] §3 `secretHash` suggests yes for models; [K] §4 "live updates" refers to policy changes). | Waits for SP-07: whether anything must be done after a value write besides `force-sync`. *(Pre-made fallback "bump an Agent annotation": Withdrawn (2026-12-11 r7: not requested).)* **RESOLVED for kagent and agentgateway (2026-12-12 G1, SP-07, `test/spikes/sp-07/RESULTS.md`):** nothing besides the `force-sync` bump — no restart, no Agent change (kagent only updates `ModelConfig.status.secretHash`). No Secret is mounted into the agent: the Substrate egress gateway injects the Model key and the gateway token. Delays: ESO Secret under 1 s after the bump; agentgateway about 1 s; kagent new A2A contexts about 4–10 s; running contexts up to about 5 min (per-session credential cache; whether configurable is unknown) — owner decision `09` A-61. With one gateway key per agent (§2.4), changing `adc-gwkeys-<c>` and `<a>-gw-token` at once gave 401 for about 5–8 s on new contexts and up to about 5 min on running ones (gateway-token rotation is withdrawn, item 5). **Proxy RESOLVED (2026-12-14 G2, SP-07 proxy part, `test/spikes/sp-07/proxy/RESULTS.md`):** the proxy watches its Secrets; a new value is accepted and the old one rejected (`401`) within about 0.5 s of the Secret write, no overlap, no restart; a deleted value Secret gives `503` for that Endpoint (`04` A-06). |
| GAP-21 | Token usage per Model/Runtime Agent | **Withdrawn (2026-12-11 r7: not requested — token-usage metric FR-153 withdrawn; SP-08 withdrawn).** | — |
| GAP-22 | ~~Invocation history~~ | — | **Withdrawn (2026-12-10, `00` §13.6).** |
| GAP-23 | End-to-end trace (`00` §8) through the Substrate egress hop | **Unknown:** whether W3C trace context survives kagent's Substrate HTTPS interception to agentgateway ([K] §1, §7). | Waits for SP-11: how correlation across that hop is achieved. *(Pre-made fallback: Withdrawn (2026-12-11 r7: not requested).)* **RESOLVED as a fact (2026-12-14 G2, SP-11, `test/spikes/sp-11/RESULTS.md`):** W3C context **survives** the Substrate egress (it keeps the trace id and adds an unexported span) and `adc-egress` continues it to the origin — **when the request carries one**. The agent's tool process (`bash` → `curl`/`git`) gets no trace context, so an egress call made by a tool starts a new trace at `adc-egress`. Inbound, one trace id runs from the caller to the runtime and its model call. How (whether) an egress call is correlated with its inbound call: owner question `09` A-72 — *withdrawn 2026-12-14 (owner, `00` §24.1): runtime configuration, not console scope; nothing to build in the console.* |
| GAP-24 | Agent name on kagent spans/logs | **Unknown:** the attribute carrying the agent name ([K] §7 lists `gen_ai.conversation.id`, `a2a.task.id`, `user.id`). | Waits for SP-12: the attribute used for correlation. *(Pre-made fallback: Withdrawn (2026-12-11 r7: not requested).)* **Resolved 2026-12-14 G1 (SP-12, `test/spikes/sp-12/RESULTS.md`, kagent v1.1.0-beta1, `adk-go` runtime only):** the agent is the OTel **resource** of the runtime — `service.name` = Agent name, `service.namespace` = Agent namespace, `service.version` = revision[:12], also `gen_ai.main_agent.name` and `gen_ai.main_agent.id` (`<ns>/<name>`) — on every runtime span and metric; the correlation key is `service.namespace` + `service.name`. Session = `gen_ai.conversation.id` (A2A `contextId`), task = `a2a.task.id`, principal = `user.id` (`b64url("trusted-proxy:<iss>").b64url(<sub>)`): span attributes, never on resources or metrics. `gen_ai.agent.name` is not a key: the ADK `invoke_agent` span writes the name with `-` as `_`. Controller spans have no agent, task, session or user attribute (only `url.path` `/agents/<ns>/<name>`); the controller continues the caller's `traceparent`, so they join by trace id. Substrate's `atenet-router` exports no span (`09` A-65). Logs: no OTLP logs with the platform configuration; stdout lines join by `trace_id`, runtime lines come from the shared worker pod with labels `ate.template.name` (`<agent>-<rev12>`), `ate.atespace`, `ate.actor.name` (`session-<contextId>`) (`09` A-63). `user.id` encoding: `09` A-64. |
| GAP-25 | Egress telemetry per Connection | **Unknown:** agentgateway tracing/access-log attribute names (route name, rule `sectionName`) ([A] §7). | Waits for SP-13: how egress telemetry is attributed to a Connection. *(Pre-made fallback: Withdrawn (2026-12-11 r7: not requested).)* **Resolved 2026-12-12 G1, egress side (SP-13, `test/spikes/sp-13/RESULTS.md`, agentgateway v1.8.1):** server span and default access log carry `gateway` (`<console-ns>/adc-egress`), `listener`, `route` (`<console-ns>/<c>-<o>`), `route_rule` (the route rule name; absent if unnamed), `endpoint`, status (`http.response.status_code` / `http.status`), `error.type` / `reason` (e.g. `APIKeyAuth`, `NotFound`, `UpstreamFailure`), `url.path` / `http.path`; `traceparent` is continued and propagated upstream. Connection and origin are unambiguous from the path `/c/<c>/<o>/…` (also on 404s, which have no `route`); parsing `<c>-<o>` is ambiguous. The calling Runtime Agent is in no built-in field (the gateway-key entry name is dropped); it would need JSON key values with metadata plus a CEL attribute `apiKey.agent` — per-agent attribution is not required (`09` A-58, accepted 2026-12-14, `00` §26.4). |
| GAP-26 | Prompt edit propagation (FR-066, UC-17) | **Unknown:** whether editing an included prompt-library ConfigMap creates a new kagent Agent revision (or is read per request) ([K] §5). | Waits for SP-18 (V-15): whether the adapter must do anything to make Prompt edits take effect. *(Pre-made fallback "content-hash annotation": Withdrawn (2026-12-11 r7: not requested).)* **Resolved 2026-12-14 G1 (SP-18, `test/spikes/sp-18/RESULTS.md`):** the adapter does nothing beyond writing the ConfigMap (§3.3). The edit gives a new kagent revision for every Agent whose resolved prompt changed: `status.desiredRevision` changes after 0.3–0.7 s, `latestSuccessfulRevision` equals it with `Ready=True` after 12.9–18.2 s; Agent and AgentTemplate generation unchanged, no pod restart. Revision ids follow the resolved prompt: a key no `include` uses gives no revision, a revert brings the original id back. New conversations use the new text; a conversation already open stays pinned to its revision until `SessionService/UpgradeSession` — edits reach new conversations only (`09` A-67, answered 2026-12-14, `00` §26.3 item 2). Not measured: a failing revision; whether the `prompt-library` label is needed. |
| GAP-27 | Agent tools for API calls and git (FR-103) | Stock `golang-adk` image lacks `curl`, `jq` ([KH] Q1, Q3, Q4) | **Resolved 2026-12-10 r3** (`00` §15.5): own harness image (§5.2.1, V-28). |
| GAP-28 | Default AgentTemplate with platform MCP tools / Skills (`00` §13.2) | kagent has no template inheritance ([K] §2). **Unknown:** egress for skill/plugin sources with `egressPolicyRefs` set (MCP tool URLs are added automatically, [K:go/core/internal/translator/adkconfig/builder.go:295-302]). | Adapter-side merge (§3.6.1). Waits for SP-27: whether default-template skills/plugins work for Workers with Connections. **Resolved 2026-12-12 G1 (SP-27, `test/spikes/sp-27/RESULTS.md`):** MCP tools (`RemoteMCPServer`) and OCI skills work with and without Connections; git/S3 skill and plugin sources never work (golden-runtime egress), plugin `mcp.json` servers are not allow-listed (§3.6.1). MCP origins bypass `adc-egress` and are reachable by any agent code — accepted for the MVP (`09` A-55; `00` §26.1 item 2); the chart neither rejects nor documents git/S3 sources (`09` A-57; `00` §26.3 item 4). |
| GAP-29 | Console-managed Credential values in a store outside Kubernetes (`00` §19.2) | ESO PushSecret is not covered by research. **Unknown:** PushSecret fields, status, and whether deleting the PushSecret (deletion policy) deletes the remote entry (V-1, V-23). *Revised 2026-12-12 r9 (`00` §21.2):* the ESO docs settle the main deletion question — `spec.deletionPolicy: Delete` deletes the provider entry when the PushSecret is deleted (default `None` keeps it); the design uses it with one PushSecret and one entry per Credential (§3.1.1). Still unknown: field shapes / API version, status, removing a `spec.data` entry, finalizers, the value Secret deleted first, the provider's delete semantics (soft delete of the latest version vs. the whole entry). | Waits for SP-24 / SP-15 (V-1, V-23); SP-24 runs against the MVP's provider (`07` §1). *(Revised r7: updating properties of pre-existing entries and the reveal copy are withdrawn, `00` §19.2.)* **Partly RESOLVED (2026-12-12 G1, SP-15, SP-24):** shapes, status, create and delete (all cases) as in §3.1.1. **Open (owner):** a value update is not pushed until the PushSecret changes or refreshes (`09` A-59, A-60); deleting the value Secret alone deletes the entry (`09` A-62). |
| GAP-30 | Inbound A2A through ingress + proxy + agentgateway | **Unknown:** SSE pass-through without buffering through the ingress/tunnel (API Gateway post-MVP, r9), the proxy and the `a2a` backend; JWT forwarding (V-19, V-27). | Waits for SP-23 / SP-30: whether sync-streaming works end to end on each side. *(2026-12-12 G1, SP-30:* ingress part done — side Gateways and tunnel pass SSE unbuffered (V-27, §6.2); the proxy → `adc-ingress` → kagent leg stays with SP-23 / V-19.) **RESOLVED (2026-12-14 G2, SP-23):** the proxy → `adc-ingress` → kagent leg streams unbuffered on both sides; the identity header passes (V-19). |
| GAP-31 | kro / Crossplane storage backends (ADR-001) | Neither project is in `research/`. **Unknown:** RGD/XRD field names, per-item fan-out (Worker × Model), adoption of existing kagent Agents. | Post-MVP (SP-25). Waits: whether and how either backend is used. |
| GAP-32 | No server-side schema validation / status subresource for ConfigMap storage (ADR-001) | ConfigMaps have neither; Kubernetes CEL cannot parse YAML in `spec.yaml` | Known limitation: JSON Schema validation in the console API. *(Status ConfigMaps: Withdrawn (2026-12-11 r7: A-28).)* *(VAP and optional validating webhook: Withdrawn (2026-12-11 r7: not requested), `05` §2.5.)* |
| GAP-33 | Ingress and DNS per Endpoint side (FR-176) | Ingress controllers/Gateways in front of the proxy, external-dns, Cloudflare tunnel and AWS API Gateway (post-MVP, r9) are **not covered by the research files**. **Unknown:** V-26, V-27; *r9 (`00` §21.4, §21.5):* V-35, V-36 for the MVP deployment's internal DNS and TLS. | Proposed design §6.2 (A-12, A-13 accepted). *(2026-12-12 G1:* DNS part resolved by SP-29 (V-26, V-36) and edge part by SP-30 (V-27), §6.2; V-35 (TLS) remains an MVP setup task. Open owner decisions: `09` Q-62 (proxy forwarding headers), Q-63 (console namespace vs side listeners), Q-64 (orphan TXT, DNS state).) |
| GAP-34 | ~~Verbatim pass-through of path segments to kagent~~ | — | **Resolved (2026-12-10 r6, `00` §18.3).** |
| GAP-35 | Per-request mode selection via the A2A request form (`00` §17); immediate return for webhook deliveries | **Unknown:** kagent returns immediately for `returnImmediately: true` only when it holds an accepted task ([K573:go/core/internal/a2agateway/interactions.go:75-79]); behaviour for `SendMessage` vs `SendStreamingMessage` on all paths not tested (V-25). | **Resolved 2026-12-12 G1, SP-32 (V-25):** the three modes behave as documented (§6.4, §7); the webhook `202` follows kagent's accept (≈1 s quiet, 2–3 s loaded). `09` Q-60 accepted 2026-12-14 (`00` §26.4): `uuid()` `messageId`, no dedupe. *(Was: waits for SP-32.)* *(Accept timeout and proxy fallback: Withdrawn (2026-12-11 r7: not requested) — A-40.)* |
| GAP-36 | ~~Per-caller isolation within one Endpoint~~ | — | **Closed — accepted (2026-12-10 r6, `00` §18.5).** |
| GAP-37 | ~~Effort for providers without a typed kagent effort field~~ | — | **Withdrawn (2026-12-11 r7: superseded by `00` §19.4)** — effort is no separate console concept; each provider exposes the fields kagent has (§3.2). Anthropic: GAP-01. |
| GAP-38 | Webhook → A2A conversion in agentgateway (`00` §18.3) | Building blocks exist (CEL body transformation, `toJson`/`uuid`/`json`, `:status` response transformation, conditional `directResponse`; evidence §6.4). **Unknown:** whether the combination works end to end (V-32). | **Closed 2026-12-12 G1, SP-35 (V-32 holds with the corrected shape, §6.4):** the conversion runs in agentgateway (I-06-26), `202 {"taskId": result.task.id}`, `405` produced (I-06-29), non-UTF-8 lossy. `09` A-51 (body limit 16Mi), A-52 (lossy non-UTF-8), A-53 (JSON-RPC error passed as `200`) accepted 2026-12-14 (`00` §26.4). *(Was: waits for SP-35.)* *(Dedupe, accept timeout and the proxy fallback design: Withdrawn (2026-12-11 r7: not requested) — A-40.)* |
| GAP-39 | Bedrock Models (*new r7*, `00` §19.4; **post-MVP**, 2026-12-12 r9, `00` §21.7): `baseUrl` and credential | `BedrockConfig` has `region` but no base-URL field; the research does not say how kagent authenticates to Bedrock (whether `apiKeySecret` is used, or AWS credentials) ([KM] Bedrock table; `actorJwt` "not for Bedrock"). **Unknown:** V-33. | Waits for SP-38 (V-33): how the Model's `baseUrl` and credential reach a Bedrock ModelConfig (mapping rows in §3.2); whether a Bedrock Model needs a different credential shape (`02`/`05` open). |
| GAP-40 | GitRepository Basic scheme (*new 2026-12-12 r8*, `00` §20.12) | agentgateway `backend.auth` injects a Secret value with a header name and prefix ([A] §2); the research does not show a way to inject `base64(<username>:<stored token>)`. **Unknown:** V-34. | Waits for the spike (`09` group B, `02` Q-59): the `auth.scheme: basic` row of §3.5. No fallback is designed (the console computes no encodings, `05` DM-Q-24). **Resolved 2026-12-12 G1 (SP-39, `test/spikes/sp-39/RESULTS.md`):** yes — `backend.auth` into a temporary header plus a backend-phase `transformation` that sets `Authorization: Basic base64(<username>:<token>)` (§3.5, §9.2). Open: how the username enters the policy (design choice, §3.5); missing Secret → empty password (`09` A-54); real git end to end (V-40). |

---

## 11. A second Runtime Adapter (neutrality check)

The console core (`04` C6) calls a `RuntimeAdapter` interface; only that implementation knows
runtime kinds. A second runtime would be added like this, without changing any console kind:

1. **Capabilities declaration.** The adapter declares what it supports, e.g. `providers`
   (console providers the adapter maps; *revised r7:* the provider field lists live in Helm,
   `05` §3.2.1, and a second runtime ships its own chart defaults for them), `perPathEgress`
   (native or via a shared gateway), `promptLibrary` (native include mechanism vs. pre-rendered
   text), `workspaces` (none / single / multi), `inboundProtocol` (A2A 1.0 JSON-RPC for kagent)
   and which modes its request forms express, the **inbound rewrite** (target path the gateway
   rewrites to; extra path/query are consumed by the gateway, not the runtime, `00` §18.3),
   `pushNotifications`, `defaultTemplate` (platform tools/skills merge). *(`harnessProfiles`,
   `invocationModes`, `reasoning` via gateway body injection: withdrawn r2–r4; `effortValues`,
   `maxPromptSources`, `unappliedSettings`: withdrawn r7.)*
2. **Model** → the runtime's model binding (base URL, model id, credential reference, the
   model-specific fields by name); a Credential is materialised with the same ESO pattern into
   whatever namespace/store the runtime reads, a `secretRef` is passed through.
3. **Worker × Model** → one runtime "agent unit" named `<worker>-<model>` (the name rule is
   console-level, DM-INV-02/05), with the rendered system prompt. If the runtime has no prompt
   include mechanism, the adapter passes the console-rendered full text (the Prompt Renderer
   already produces it for previews), losing only shared-prompt deduplication.
4. **Connection / GitRepository** → if the runtime can direct an agent's outbound HTTP to a
   given base URL with an injected header, the **same agentgateway egress layer** (§2–§3.5)
   is reused unchanged; only the agent-side token injection (§2.4 step 2) is
   runtime-specific. Otherwise the adapter maps rules to the runtime's own egress controls and
   reports anything it cannot express (paths, methods, multiple credentials per origin) as
   GAPs via capabilities.
5. **Inbound path** (Endpoint → ingress → Inbound Auth Proxy → agentgateway) is
   runtime-independent, including the Endpoint kind, URLs, ingress/DNS and the routing table;
   only the generated per-agent inbound route's backend, path rewrite and request-form
   policies differ (kagent: `a2a` backend, `POST /agents/<ns>/<name>`, A2A 1.0 webhook
   conversion and mode enforcement in agentgateway, §6.3–§6.4); the proxy is
   runtime-independent (authentication only). Replacing the proxy by another API gateway after the MVP (FR-185) changes only the
   routing-table consumer, not the console objects.
6. **Invocation** → not a console concern (`00` §13.6); the adapter only declares which
   protocol callers use (A2A for kagent) so the console can document it next to the Endpoint
   URLs (§7).
7. **Status** → Withdrawn (2026-12-11 r7: A-28): no adapter maps runtime status.

Selection stays per installation (`runtime.adapter`, ADR-002); generated objects carry
`console.adc.dev/adapter-version` and owner labels. After switching adapters the console
regenerates all generated manifests on start-up and commits the difference (Design default (r7, not a product-owner decision),
`02` Q-56); *(the former "old adapter's orphan sweep removes
its objects": Withdrawn (2026-12-11 r7: A-28))*.

---

## 12. Verification items (assumptions about runtime details)

*Revised 2026-12-11 r7 (`00` §19.1.2):* each item states what is unknown, where it is verified,
and which decisions wait for the result. Fallbacks designed ahead of the result are removed.

| ID | What is unknown | Where to verify | Decisions waiting for the result |
|---|---|---|---|
| V-1 | ESO API version and fields (`external-secrets.io/v1`, `target.template.data`, `b64enc`, `force-sync` annotation, PushSecret fields) and the key mapping for a Kubernetes-backed store (I-06-8). | Installed ESO version docs/CRDs (SP-15). | Exact ExternalSecret / PushSecret shapes (§3.1, §3.1.1); store key naming (I-06-8). **RESOLVED (2026-12-12 G1, SP-15, SP-24):** ESO 2.15.0 serves ExternalSecret / (Cluster)SecretStore at `v1` only and PushSecret at `v1alpha1` only; every generated field passes strict server-side validation; defaults `refreshInterval` 1h, `creationPolicy: Owner`, `target.deletionPolicy: Retain`, PushSecret `updatePolicy: Replace`; Secret key `value` byte-exact, `Opaque`; `remoteRef.property` required; `force-sync` re-reads in under 1 s; `b64enc` in a template encodes once (no template is generated); key mapping I-06-8. |
| V-2 | Service names/ports agentgateway creates for Gateways `adc-egress` and `adc-ingress`. | agentgateway controller behaviour (SP-16). | **Resolved 2026-12-12 G1, SP-16:** Service = Gateway name in its namespace, port = listener port (`listener-8080`); default type LoadBalancer → chart renders a ClusterIP `AgentgatewayParameters` (§2.2); `runtime.egressGateway.baseUrl` default and proxy upstream `http://adc-ingress.<console-ns>.svc.cluster.local:8080` stand. |
| V-3 | kagent placeholder contract for a custom header with empty prefix (`X-ADC-Gateway-Token: kagent-credential-injected`). | kagent `docs/architecture/egress-policies.md:115-127` (SP-02). | Whether per-agent gateway tokens work as designed (GAP-07). **Answered 2026-12-12 G1 (SP-02):** any value of the header is replaced by the token (case-insensitive, one header results); a missing header is not added (§2.4 item 2). *(Moot 2026-12-14, owner decision A6, `00` §25: gateway tokens dropped; per-Connection hostnames, §2.3.)* |
| V-4 | `apiKeyAuthentication.secretRef` Secret layout (one key per API key) and `location` shape. | agentgateway AGP lines 1606–1634 (SP-01). | Shape of `adc-gwkeys-<c>` and the access policy (GAP-07). **Answered 2026-12-12 G1 (SP-01):** one Secret per Connection, one entry per Runtime Agent (name = label only, value = token); `location: {header: {name: X-ADC-Gateway-Token}}`, no prefix (§2.4 item 3). *(Moot 2026-12-14, owner decision A6, `00` §25: gateway tokens dropped; per-Connection hostnames, §2.3.)* |
| V-5 | ~~`sha256:` hashed key format~~ | — | **Withdrawn (2026-12-11 r7: not requested)** — the hashed-key hardening option is removed (§2.4). |
| V-6 | ~~Kind referenced by `policies.tls.caCertificateRefs`~~ | — | **Withdrawn (2026-12-11 r7: not requested)** — `tls.caBundleRef` removed (`05` DM-Q-25). |
| V-7 | Query-parameter `location` field name in `BackendAuth`. | AGP lines 1739–1830 (SP-19). | Mapping of `in: query`; whether `in: query` is offered (GAP-13). **Answered 2026-12-12 G1 (SP-19):** `backend.auth.location.queryParameter.name` (one of `header {name, prefix}` / `queryParameter {name}` / `cookie {name}`; §3.4). Offering it: `09` A-56. |
| V-8 | ~~A2A streaming event types~~ | — | **Withdrawn (2026-12-10).** |
| V-9 | Header and JWT format expected in kagent `trusted-proxy` mode, passed through agentgateway's `a2a` backend. | kagent `oidc-proxy-authentication.md:85-104` (SP-05). | **Resolved 2026-12-12 G1, SP-05:** `identityHeader: Authorization` (one `Bearer` header); claims `sub` (non-empty string), constant `iss`, `exp`; signature, `aud`, `nbf`, `iat`, `kid` not checked (§6.4 Identity). Open: `09` A-49, A-50. |
| V-10 | kagent controller Service name for the A2A listener (`:8083`). | kagent Helm chart ([K:helm/kagent/values.yaml:353-355]) (SP-05). | **Resolved 2026-12-12 G1, SP-16 / SP-05:** `kagent-controller.kagent.svc.cluster.local`, port `controller` 8083, no `appProtocol` (§6.1). |
| V-11 | Effect of Agent delete/recreate on existing Sessions. | kagent `a2a-gateway.md` (SP-17). | Text of the delete confirmation. **Answered 2026-12-14 G1 (SP-17, `test/spikes/sp-17/RESULTS.md`, `stub-llm`, direct to the controller):** the delete returns in about 150 ms (no finalizer); kagent only retires the Agent identity. No Session or task is deleted, cancelled or changed; a running task (and its SSE stream) completes. While the Agent is absent old Sessions answer on `/agents/<ns>/<name>`; a new conversation gets `-32001 task not found`, the agent card `404`. A re-created Agent of the same name has a new UID; old Sessions stay pinned to the old UID and revision (no upgrade), are reachable through the new Agent's URL with the old configuration, and `ListTasks` mixes old and new tasks. Old Sessions end by idle TTL (`config.sessions.idleTtl`, 7 days per kagent's values and docs; not observed). After the Agent, its ModelConfig and the model key Secret were deleted together (C14; not separated) their calls failed with `403 … egress policy denied`: first failures at 193 s and 210 s (busy Session, two runs) and about 6 min (exploratory run); an idle Session still answered at 212 s and failed at its first poll at 449 s. What the console does on removal and the confirmation wording: `09` A-66. |
| V-12 | Status fields of `AgentgatewayPolicy` / `AgentgatewayBackend`. **Withdrawn (2026-12-11 r7: A-28).** | — | — |
| V-13 | Whether the model destinations kagent derives itself ([K:go/core/internal/translator/adkconfig/builder.go:295-316]) are still allowed when an Agent has `egressPolicyRefs`. | kagent compiler / `egress.CanonicalAccess` (SP-03). | How inference egress to the Model `baseUrl` is allowed for Workers with Connections (GAP-17, A-30). **Answered 2026-12-12 G1 (SP-03):** still allowed — base set ∪ EgressPolicy grants (§3.6). |
| V-14 | ~~Built-in tools of the kagent harness~~ | — | **Resolved (2026-12-10 r3, [KH] Q3).** |
| V-15 | Agent revision behaviour when an included prompt-library ConfigMap changes. | kagent translator / revision code (SP-18). | Whether the adapter must act on Prompt edits (GAP-26). **Answered 2026-12-14 G1 (SP-18):** a new content-addressed revision without any other change; the adapter does not act (GAP-26). |
| V-16 | ~~LLM route auth~~ | — | **Withdrawn (2026-12-10 r2–r5; r6 not re-openable).** |
| V-17 | ~~AI backend path handling~~ | — | **Withdrawn (2026-12-10 r2–r5; r6 not re-openable).** |
| V-18 | ~~Body injection of `thinking` / `output_config.effort`~~ | — | **Withdrawn (2026-12-10 r2–r5; r6 not re-openable).** |
| V-19 | A2A through ingress + Inbound Auth Proxy + `adc-ingress`: SSE pass-through, identity header pass-through (GAP-30). *(Card part: Withdrawn 2026-12-11 r7, A-39.)* | spike (SP-23). | Whether sync-streaming and identity forwarding work end to end. **Verified 2026-12-14 G2, SP-23** (`test/spikes/sp-23/RESULTS.md`): SSE unbuffered through side Gateway → proxy → `adc-ingress` → kagent on both sides and both Endpoint types; upstream gets exactly one `Authorization: Bearer <JWT>` (`iss: adc-inbound-proxy`, `sub: endpoint:<e>`), client identity headers stripped; kagent's principal as SP-05, tasks private per Endpoint. |
| V-20 | ~~VAP CEL on the target Kubernetes version~~ | — | **Withdrawn (2026-12-11 r7: not requested)** — the VAP is removed (`05` §2.5). |
| V-21 | ArgoCD behaviour with controller-added finalizers on synced ConfigMaps. **Withdrawn (2026-12-11 r7: A-28)** — no finalizers (§1.4). | — | — |
| V-22 | ~~`traffic.rateLimit.concurrency` field shape~~ | — | **Withdrawn (2026-12-11 r7: not requested)** — A-18. |
| V-23 | ESO PushSecret for a console-managed value in a store outside Kubernetes: create/update of the entry and whether deletion removes it (GAP-29). *(Revised r7: pre-existing entries and the reveal ExternalSecret withdrawn.)* *Revised 2026-12-12 r9 (`00` §21.2):* with `spec.deletionPolicy: Delete` (documented) on a one-entry PushSecret per Credential, verify: the entry is created/updated with property `value`; deleting the PushSecret removes the whole entry, also when the value Secret was deleted first; finalizer behaviour; removing a `spec.data` entry (undocumented; the design avoids it); whether the provider delete is a soft delete of the latest version or removes all versions and metadata. | installed ESO version (SP-24). | How the console writes and deletes values in a remote store (§3.1.1). **RESOLVED (2026-12-12 G1, SP-24, on the MVP's provider):** create writes the single property `value` (version 1); a changed push is a new version; deleting the PushSecret removes the whole entry (all versions, metadata) also when the value Secret was deleted first, with finalizer `pushsecret.externalsecrets.io/finalizer` and retry while the store is unreachable; removing a `spec.data` entry deletes that entry. The update trigger and the lone-Secret delete are owner decisions (`09` A-59, A-60, A-62; §3.1.1). |
| V-24 | Path handling end to end: `/<e>/<a>/x/%2F?b=2&a=1` reaches **agentgateway** byte for byte (proxy and side ingress: no decoding, re-encoding, reordering), and **kagent** receives exactly `POST /agents/<runtime-ns>/<a>` with no extra path and no query. | e2e test (`07`, SP-31). | None in the console model; confirms FR-187 / `00` §18.3 as designed. **Verified 2026-12-14 G2, SP-31** (`test/spikes/sp-31/RESULTS.md`): byte for byte to `adc-ingress` on both sides, http and https (also `%2F`, `;`, dot segments, `//`, invalid and mixed-case escapes, empty query); kagent receives `POST /agents/<runtime-ns>/<a>`, no rest, no query. |
| V-25 | kagent honours the A2A request form for the three modes: `SendMessage` + `returnImmediately: true` returns a Task without waiting; `SendMessage` returns the final result; `SendStreamingMessage` streams (GAP-35). | [K573:go/core/internal/a2agateway/interactions.go:75-79]; spike (SP-32). | **Verified 2026-12-12 G1, SP-32** (all three modes; immediate return after the runtime's accept, ≈1 s quiet / 2–3 s loaded; §6.4). Open: `09` Q-60 (dedupe option). |
| V-26 | DNS automation per side: external-dns (Gateway API HTTPRoute source) for the side hostnames; records for an AWS API Gateway custom domain (MVP) and a Cloudflare tunnel hostname (dev) (GAP-33). *Revised 2026-12-12 r9 (`00` §21.1, §21.3):* MVP: the external-side record in the Cloudflare zone is a CNAME to the tunnel (`<tunnel-id>.cfargotunnel.com`) set through the external-dns target annotation, not a Gateway address — where the annotation sits (Gateway or route) and whether the record is proxied; the AWS API Gateway custom domain is post-MVP; the internal side: V-36. | external-dns / platform docs; spike (SP-29, run on the dev cluster for the Cloudflare part). | **Resolved 2026-12-12 G1, SP-29:** proxied CNAME to the tunnel, target **only** from the Gateway annotation (platform, ASM-19); routes carry only `spec.hostnames` (`ttl` / `cloudflare-proxied` route annotations honoured, optional); no DNS status for the console (§6.2). Open: `09` Q-63, Q-64. |
| V-27 | Ingress in front of the proxy (Cloudflare tunnel, side Gateways; *AWS API Gateway post-MVP, dropped from the MVP check 2026-12-12 r9, `00` §21.1, §21.10*) preserves path and query verbatim and does not buffer SSE; *(r9)* the Cloudflare response timeout on long sync calls (`04` ASM-23) (GAP-30, GAP-33). | platform test (SP-30). | **Verified 2026-12-12 G1, SP-30:** path/query byte for byte, SSE unbuffered; limits: Cloudflare `400` on raw non-ASCII URL bytes, agentgateway HTTP/2 `431` above ~16 KiB; Cloudflare timeout ~125 s (`524` sync, silent SSE reset) (§6.2, `04` ASM-23). Open: `09` Q-61 (SSE keep-alive), Q-62. |
| V-28 | Own harness image: `FROM golang-adk@sha256:…` + `curl`, `jq`, digest-pinned `Harness.spec.workload.image`, works with the kagent controller of the same release ([KH] Q4). | CI build + smoke test (SP-21). | None (decided `00` §15.5); confirms the image. **Verified (SP-21, 2026-12-12; recorded 2026-12-14 G2)** for kagent 1.1.0-beta1: Agent Ready with the digest-pinned image; tools run as UID/GID 65532 with `curl`, `jq`, `git`; see §5.2.1. |
| V-29 | ~~Task/session visibility with a shared principal~~ | — | **Closed (2026-12-10 r6, `00` §18.5).** |
| V-30 | An `AgentgatewayPolicy` `traffic.transformation.request.set` of `:path` to a CEL string literal, targeted by `sectionName`, replaces path **and** query of the upstream request; its order relative to the route's `URLRewrite`; works with the `a2a` backend. | e2e test (SP-36). | **Verified 2026-12-12 G1, SP-36** (agentgateway v1.8.1): replaces path and query, runs before the `URLRewrite`, works with the `a2a` backend; the decision "how the query is kept from kagent" is moot (§6.3). *(Pre-made fallback "URLRewrite only, documented deviation": Withdrawn (2026-12-11 r7: not requested).)* |
| V-31 | *(Post-MVP, 2026-12-12 r9, `00` §21.8: SP-37 deferred; SP-34 checks Anthropic fields only.)* OpenAI: `openAI.reasoningEffort` and the other `openAI.*` fields reach the provider (`reasoning_effort` / `reasoning.effort`) ([K573:go/adk/pkg/models/openai_adk.go:236-237], [K573:go/adk/pkg/models/openai_responses.go:87-89]); which values a given model accepts is model-specific. | smoke test (SP-34/SP-37). *(2026-12-14 G1: SP-34 done for the Anthropic fields, §3.2; the OpenAI part stays with SP-37, post-MVP.)* | None in the console (the field list comes from Helm; installers adjust `values`). |
| V-32 | agentgateway webhook policy (§6.4): `directResponse` `405` evaluated before the request transformation; request body replaced by the CEL `toJson(...)` A2A 1.0 `SendMessage` (literal escaping of preamble/headers, non-UTF-8 bodies, A2A bodies wrapped like others, A-41); `A2A-Version` / `Content-Type` set; response transformation `:status: 202` + `{"taskId"}` (JSON path `result.task.id` assumed); body buffering limit (default 2 MiB) versus no Endpoint payload limit (`00` §19.6) (GAP-38). | [A:crates/agentgateway/src/http/transformation_cel.rs:263-268]; e2e test (SP-35). | **Holds 2026-12-12 G1, SP-35** with four corrections to the shape (§6.4): conversion in agentgateway (I-06-26), `202 {"taskId"}`, `405` (I-06-29), non-UTF-8 lossy, whole body buffered (`maxBytes`). Open: `09` A-51, A-52, A-53. |
| V-33 | *(New 2026-12-11 r7; post-MVP, 2026-12-12 r9, `00` §21.7: SP-38 deferred.)* Bedrock ModelConfig: how kagent authenticates to Bedrock (`apiKeySecret` vs AWS credentials) and whether / how a custom endpoint URL can be set (`BedrockConfig` has no `baseUrl`) ([KM] Bedrock table). | kagent source (`modelconfig_types.go`, `adkconfig/model.go`, `adk/pkg/agent/agent.go:392-408`) + smoke test (SP-38). | Mapping of `baseUrl` and the credential for `bedrock` Models (§3.2, GAP-39). |
| V-34 | *(New 2026-12-12 r8, `00` §20.12.)* Whether agentgateway can build `Authorization: Basic base64(<username>:<token>)` from a stored token and a configured username (e.g. a CEL request transformation with base64 over a Secret value, or a native basic-auth backend option), so that a GitRepository with `auth.scheme: basic` works with a plain token. | agentgateway source / CRDs (`backend.auth`, transformation CEL functions and Secret access) + smoke test against a git smart-HTTP stub (spike, `09` group B). | `auth.scheme: basic` mapping (§3.5, GAP-40; `02` Q-59). **Answered 2026-12-12 G1 (SP-39):** yes, `backend.auth` + backend-phase `transformation` with `base64.encode` (§3.5, §9.2). |
| V-35 | *(New 2026-12-12 r9, `00` §21.5.)* cert-manager obtains a wildcard Let's Encrypt certificate for the internal zone with a DNS-01 challenge through the Cloudflare zone (the internal zone itself is served only inside the cluster), renews it, and the internal side Gateway presents it (GAP-33). | MVP deployment spike task (`00` §21.5) on the dev cluster. | None in the console (platform prerequisite, `04` ASM-22); internal-side TLS of the MVP deployment (`02` NFR-004). |
| V-36 | *(New 2026-12-12 r9, `00` §21.4.)* Internal DNS chain: external-dns (HTTPRoute source, RFC 2136 provider, TSIG) writes the internal-side hostnames into BIND9 and removes them with the last route; CoreDNS forwards the internal zone to BIND9 so pods resolve it; MetalLB addresses of the internal Gateway appear in its status and are used as record targets (GAP-33). | MVP deployment on the dev cluster (SP-29). | **Resolved 2026-12-12 G1, SP-29:** A record to the MetalLB status address in BIND ~6.5 s, resolvable from a pod via CoreDNS ~6.7 s, removed ~7 s after the last route (TTL 0). None in the console. |
| V-37 | *(New 2026-12-12 G1, still open after SP-32.)* kagent `CancelTask`, `ListTasks`, the push-notification-config methods and push delivery through `adc-ingress` (SP-32 saw: a push `token` is refused, `http://` push URLs need kagent `push.allowHttp`); accept time under concurrent `returnImmediately` sends on one replica. | `07` IT-IGW-02 (T3), AC-NFR-10 run. | None in the console (callers' documentation, §7). |
| V-40 | *(New 2026-12-12 G1, SP-39.)* Smart-HTTP git (`ls-remote`, `clone`, `push`) through `<c>-git` with the Basic scheme succeeds against a real remote (GitHub fine-grained token on a throwaway repository, `00` §21.11, or Gitea). SP-39 proved the header bytes only (the origin was not a git server). | IT-EGW-18 (c) on T3 (Gitea); AC-GITREPO-15 on the dev cluster. | None (confirms §3.5). |
| V-41 | *(New 2026-12-12 G1, SP-19.)* Whether spans of the egress Gateway's tracing policy record the upstream URL with an injected query credential (`in: query`); the access log records only the client's path and query (checked). | Egress tracing on `adc-egress` with a query binding. | Whether `in: query` leaks the credential into traces (`09` A-56). |
| V-42 | *(New 2026-12-12 G1, SP-03.)* A Model `baseUrl` over HTTPS with a private CA (all egress is HTTPS, `00` §20.4) is reachable through Substrate's egress, which must trust that CA; SP-03 used plain-HTTP `stub-llm` and the public provider. *(2026-12-14 G1, SP-34 D3 / D4:* an HTTPS origin with a private-CA certificate was not reached — `atenet-egress`: `invalid peer certificate: UnknownIssuer` — with `tls.disableVerify` true and false alike.) | T3 with `stub-llm` behind the test CA. | Test setup of IT-EGW-17 / AC-MODEL-07 with an HTTPS `stub-llm`. |

GAP numbering: §10 and this section are the **canonical** runtime GAP / V lists for all documents
(`GAP-01`…`GAP-40`, `V-1`…`V-37`, `V-40`…`V-42`; GAP-40 / V-34 new 2026-12-12 r8; V-35, V-36 new 2026-12-12 r9; V-37 new 2026-12-12 G1 inbound; V-40…V-42 new 2026-12-12 G1 egress). Withdrawn: GAP-02, GAP-05, GAP-08, GAP-16, GAP-22, GAP-37 (r7);
V-5, V-6, V-20, V-22 (r7), V-8, V-16…V-18; resolved / closed: GAP-27, GAP-34, GAP-36, V-14, V-29;
*2026-12-12 G1 (inbound spikes):* GAP-18, GAP-35, GAP-38, V-2, V-9, V-10, V-25, V-26, V-27, V-30,
V-32, V-36 resolved; V-37 new (still open after SP-32);
*2026-12-12 G1 (egress spikes):* GAP-07, GAP-13, GAP-17, GAP-25, GAP-28, GAP-40 resolved; V-3, V-4, V-7, V-13, V-34 answered.
*2026-12-12 G1 (secrets spikes; listed in the G1 consistency pass):* V-1, V-23 resolved; GAP-20 resolved for kagent and agentgateway (proxy part open, SP-07); GAP-29 partly resolved (value update and value-Secret deletion: `09` A-59, A-60, A-62, answered 2026-12-14, `00` §26.2 item 4). V-38 and V-39 are not assigned.
*2026-12-14 G1 (runtime-object spikes, adc-az3):* GAP-24, GAP-26 resolved; V-11, V-15 answered; `09` A-63…A-69, A-71 (answered or accepted 2026-12-14, `00` §26).
*2026-12-14 G2 (wave-2 spikes, adc-knf):* GAP-20 (proxy part), GAP-23 (as a fact), GAP-30 resolved; V-19, V-24, V-28 verified; `09` A-72…A-74 (*2026-12-14 owner: A-72 and A-74 withdrawn, `00` §24; A-73 answered*).
`04` refers to these IDs; `07` spikes (SP-xx) reference them.

---

## 13. Issues found

Raised against this document by `07` §8 / `08` §9 and the consistency pass. Precedence: 06 is
authoritative for generated runtime objects (namespaces, object names, header names, egress URL
scheme, ConfigMap keys, gateway-token storage, Prompt include limit); 04 for Helm keys and the
REST contract; 05 for console object fields and the storage envelope.

| ID | Issue | Status |
|---|---|---|
| I-06-1 | Helm keys differed from `04` §9.1 (`runtime.egress.*`, `runtime.kagent.namespace` as runtime namespace, `a2aBaseUrl`, `webhooks.externalBaseUrl`) (`07` I-23). | RESOLVED — §1.1, §2, §7, §9 use `04` keys (`namespaces.*`, `runtime.egressGateway.{name,baseUrl,tokenHeader}`, `runtime.kagent.a2aHost`/`a2aPort` (*revised 2026-12-10:* `a2aBaseURL` withdrawn, `04` §9.1, I-06-17), `endpoints.webhookExternalURL`); values (`adc-runtime`, port 8080, `X-ADC-Gateway-Token`, harness profile shape `{harness, family}`) kept and adopted by `04`. *Superseded in part 2026-12-10 r2–r3:* `endpoints.webhookExternalURL` and harness profiles withdrawn; new keys in I-06-20. |
| I-06-2 | §7 said "invocation id = A2A task id" and state `Waiting` (`07` I-12). | RESOLVED — §7 uses the `04` signed `inv_…` id and state `InputRequired`. |
| I-06-3 | §6 static webhook route matched `/webhooks` without the external path (`07` I-21). | RESOLVED — route matches `<externalPath>/webhooks`; receiver URL from `endpoints.webhookExternalURL`. |
| I-06-4 | §3.5 generated `git.<c>` clone instructions for `ro-api` GitRepositories (`07` I-27, `08` I-5). | RESOLVED — `git.*` keys only for `ro-git`/`rw-branch`; FR-112 updated in `02` (proposed, Q-23).  *Superseded 2026-12-10 r2:* access modes withdrawn; one `git.<c>` key per GitRepository (§3.5).|
| I-06-5 | GAP IDs collided with `04` GAP-01…13 (`07` I-26). | RESOLVED — renumbered to `GAP-01`…`GAP-18`; `04` items without a match added as GAP-19…GAP-25; GAP-26 (`07` I-25) and GAP-27 (`08` I-3) added. |
| I-06-6 | Gateway-token writes "via SecretWriter" but the adapter runs in `adc-controller` without Secret write rights (`07` I-30). | RESOLVED — kept (06 authoritative); `04` links the CredentialStore library (formerly SecretWriter) into `adc-controller` and grants RBAC in `adc-secrets`. |
| I-06-7 | Webhook-secret ExternalSecret in `adc-system` lacked controller RBAC (`07` I-31). | RESOLVED in `04` §7.5. |
| I-06-8 | Remote key `adc/credentials/<name>` (*r7:* `<id>`) cannot be a Kubernetes Secret name when the store is Kubernetes-backed (`04` I-12). | RESOLVED (2026-12-12 G1, SP-15): for a Kubernetes-backed store `remoteRef.key` is a Secret name in the store's `remoteNamespace` (verbatim, `/` rejected); the working mapping is `{key: adc-push-<cred-id>, property: value}` with `remoteNamespace: <console-ns>` (§3.1). Not needed for the MVP, whose store is outside Kubernetes (`00` §21.2). |
| I-06-9 | GAP-17/V-13 (Model origin with `egressPolicyRefs`), V-3 placeholder contract, V-4/V-5 key Secret layout, V-9 trusted-proxy header remain unverified. | OPEN — spikes SP-01, SP-02, SP-03, SP-05 (`07` §6). *(2026-12-12 G1 egress: GAP-17/V-13, V-3 and V-4 answered by SP-03, SP-02, SP-01 (§2.4, §3.6).)* *(2026-12-12 G1: V-9 resolved by SP-05.)* |

Issues from the 2026-12-10 product-owner decisions (`00` §13; the canonical spike list in `07`
is updated by the later pass):

| ID | Issue | Status |
|---|---|---|
| I-06-10 | Storage changed to ConfigMaps (ADR-001): `owner-generation` annotation, finalizers on CRDs, `.status` targets. | RESOLVED — `owner-spec-hash` (§1.3), finalizers on object ConfigMaps (§1.4), status targets are status ConfigMaps (§8), namespaces `adc-objects`/`adc-status` (§1.1). |
| I-06-11 | Console invocation removed (`00` §13.6): §6 Webhook Receiver and §7 RuntimeClient mapping, console push callbacks, console JWT, SSE relay. | RESOLVED — §6 rewritten as the inbound path (proxy → agentgateway → kagent A2A), §7 reduced to caller documentation; GAP-16/GAP-22 and V-8 withdrawn; GAP-10/11/18 revised. |
| I-06-12 | **Inbound Auth Proxy deployable** (ADR-004): separate deployable vs part of the console; build vs adopt. | RESOLVED (2026-12-10 r2, `00` §14.4) — built by this project as a separate deployable for the MVP (§6.1); replaced after the MVP by plugging into another API gateway (FR-185). |
| I-06-13 | **Internal callers**: the internal base URL points at the proxy (through the internal ingress or directly at the proxy Service), so in-cluster callers authenticate per Endpoint type too. Alternative: direct access to `adc-ingress` with NetworkPolicy-only protection — but then kagent's unverified-JWT identity could be forged by any in-cluster caller. | RESOLVED (2026-12-10 r2, `00` §14.1) — Endpoints authenticate per type on both sides, so the internal base URL always reaches the proxy (`04` D-Q-20 withdrawn); the internal-side ingress default remains I-06-22. |
| I-06-14 | ~~**Inference through agentgateway** reverses the earlier ADR-003 scope.~~ | **Withdrawn (2026-12-10 r3: LLM route withdrawn; inference runtime-managed again, §3.2; future option §3.2.1).** *r6: the future option is withdrawn too (`00` §18.2).* |
| I-06-15 | **Thinking-block round trip** in the kagent harness (GAP-01). | *Re-scoped 2026-12-10 r3:* confirmed by [KH] Q5 (blocks dropped at 573be104); not a spike any more but part of the **upstream kagent PR** the product owner plans (§3.2). OPEN until that PR lands; MVP ships `effort: default` only. *Re-scoped 2026-12-10 r6:* effort choices are per model from Helm (`00` §18.1); OpenAI maps natively; the upstream PR remains the path for Anthropic values (GAP-01). *Re-scoped 2026-12-11 r7 (`00` §19.4):* no effort field; Anthropic thinking/effort fields arrive with the upstream PR and are then added to the Helm field list (GAP-01). |
| I-06-16 | **`curl` not in stock harness images** (§5.2.1). | RESOLVED (2026-12-10 r3, `00` §15.5) — own harness image with `curl`, `jq` (§5.2.1, V-28). |
| I-06-17 | Residual inconsistencies after the 2026-12-10 pass (`04` I-13, I-14, I-15, I-16, I-22): reveal ExternalSecret/Secret namespace listed as `adc-system` in §1.1 but `adc-secrets` in §3.1.1; `runtime.kagent.a2aBaseURL` still named in I-06-1 next to `a2aHost`/`a2aPort`; component still called "SecretWriter"; public edge Gateway not named; reasoning-disabled condition not marked as informational. | RESOLVED — reveal objects only in `adc-secrets` (§1.1, §3.1.1, `04` D-Q-23); `a2aHost`/`a2aPort` only (`a2aBaseURL` withdrawn, `04` §9.1); component renamed **Credential Store** / `CredentialStore` (`04` C5); public edge Gateway `adc-edge` in front of the proxy, `adc-ingress` behind it (§6, §6.1, `04` D-Q-27); `ReasoningDisabledByPlatform` informational, shown on the Model detail page (§3.2, §8, `02` UI-19). |

Issues from the 2026-12-10 r2–r5 decisions (`00` §14–§17):

| ID | Issue | Status |
|---|---|---|
| I-06-18 | `02` UC-22 (async) says the result is retrieved with "the runtime's task path appended after the Runtime Agent id", but kagent serves only JSON-RPC on the bare agent URL; appended paths are passed verbatim and answered 404 by kagent (GAP-34). | OPEN — `02` wording to be aligned by its owner (retrieval = JSON-RPC `GetTask` on the same Endpoint URL, §7); recorded for the product owner in `09` group A; 06 documents the runtime behaviour. **RESOLVED 2026-12-10 r6** (`00` §18.3): extra path/query are consumed by agentgateway and never reach kagent; retrieval is JSON-RPC `GetTask` on the bare URL (§7); GAP-34 resolved. |
| I-06-19 | Async result retrieval on `webhook` Endpoints: `02` FR-180 says async results are retrieved later through the proxy, but webhook senders cannot sign a `GetTask`-style request meaningfully, and the proxy converts every other signed POST into a new message. | OPEN — proposal: not offered on webhook Endpoints (400, §6.4; `05` DM-Q-18); results visible in kagent and telemetry; a caller needing results subscribes the Worker to a `bearer-token` Endpoint too. Product-owner decision (`09` group A). **RESOLVED 2026-12-10 r6** (`00` §18.4; A-03 accepted): webhooks are input-only; no result retrieval (§6.4, §7). |
| I-06-20 | New Helm keys proposed here (`inbound.internal/external.{baseUrl, ingress, dns}`, `inbound.proxy.*`, `runtime.kagent.harness.{name,image}`, `runtime.kagent.defaultTemplate`) replace `endpoints.agents.*`, `endpoints.webhookExternalURL`, `webhooks.defaultId`, `runtime.kagent.harnessProfiles`, `runtime.kagent.reasoning`, `runtime.egressGateway.llmBaseUrl`. | RESOLVED (final pass) — adopted by `04` §9.1 (`04` I-27), which adds `inbound.<side>.ingress.create` and further `inbound.proxy.*` keys. |
| I-06-21 | Shared principal `endpoint:<e>` for all callers of an Endpoint (GAP-36): possible cross-caller task/session visibility, especially on `open` Endpoints. | OPEN — verify V-29; product decision whether `open` Endpoints are acceptable for task-retrieval methods. **RESOLVED 2026-12-10 r6** (`00` §18.5; A-04 accepted): shared identity accepted; GAP-36 closed, V-29 closed. |
| I-06-22 | Internal side without a generated ingress (base URL directly at the proxy Service) vs an internal Gateway with DNS: both are supported by the proposed Helm shape; which one is the default is open. | OPEN — proposal: internal Gateway + DNS when the platform has one; else the proxy Service URL (DNSReady `NotManaged`). **RESOLVED 2026-12-10 r6** (A-13 accepted): proposal adopted (§6.2). |

Issues from the 2026-12-10 decisions, round 6 (`00` §18):

| ID | Issue | Status |
|---|---|---|
| I-06-23 | **Agent card not routed** (`00` §18.3): the card is a `GET` on an extra path element; agentgateway forwards only the rewritten A2A `POST`. | **RESOLVED 2026-12-11 r7** (A-39: the agent card does not matter) — not routed; the r6 "later option" card rule is withdrawn (§6.6). |
| I-06-24 | **New Helm keys** proposed in r6/r7: `defaults.<kind>.{permissions.{adminEdit, adminConnect}, …}` (`05` §2.2.1; `adminRelate` withdrawn 2026-12-12 r8, `00` §20.1: it is a per-relationship flag with no default), `inbound.proxy.instances[].{name, sides, replicas, ports}`; *r7:* `models.providers.<provider>.{models[], fields[].{name, type, values, default}}` (`05` §3.2.1) replaces `models.available[]`; `inbound.proxy.webhook.{acceptTimeout, dedupeWindow}` and `runtime.egressGateway.allowInsecureTLS` withdrawn (not requested). | r6 keys RESOLVED (adopted by `04` §9.1, `04` I-30). r7 changes RESOLVED (2026-12-11 r7 consistency pass: `04` §9.1 has `models.providers` and lists the withdrawn keys). |
| I-06-25 | **Console provider `openai`** added in r6 for effort mapping. | **Superseded 2026-12-11 r7** (`00` §19.4): providers are `anthropic`, `bedrock`, `openai` with model-specific fields from Helm (§3.2). |
| I-06-26 | **Webhook conversion location** (`00` §18.3 "proxy does auth only"): design intent is agentgateway (§6.4); whether it works is unknown until V-32 (GAP-38). | **RESOLVED 2026-12-12 G1 (SP-35, V-32 holds):** the conversion runs in agentgateway, policy `<a>-ep-<e>-webhook` (§6.4); R-24 does not occur. *(Was: OPEN — waits for V-32.)* *(The r6 proxy-side fallback design with dedupe, `deliveryIdHeader`, `acceptTimeout`, `dedupeWindow` and a proxy delivery id: Withdrawn (2026-12-11 r7: not requested) — A-40.)* |
| I-06-27 | **A2A-shaped bodies on webhook Endpoints.** | **RESOLVED 2026-12-11 r7** (A-41): accepted and wrapped as the message text of a new async A2A `SendMessage`, like any other body; no `400` (§6.4, §7). |
| I-06-28 | **A2A 1.0 sweep** (`00` §18.9): method/field names checked against kagent (`SendMessage`, `SendStreamingMessage`, `GetTask`, `ListTasks`, `CancelTask`, `SubscribeToTask`, `GetExtendedAgentCard`, `Create/Get/List/DeleteTaskPushNotificationConfig(s)`, `configuration.returnImmediately`, `configuration.taskPushNotificationConfig`, header `A2A-Version: 1.0`). | RESOLVED — this document uses only these names; no v0.3 names remain. |
| I-06-29 | **`405` for non-POST on `webhook` Endpoints** (`02` FR-179, A-03 accepted; `04` I-32): the generated rules were `POST`-only, so agentgateway answered `404`. | RESOLVED (proposed r6) — `webhook` rules of `<a>-inbound` carry no method match and `<a>-ep-<e>-webhook` gets a first conditional `directResponse` `405` (`Allow: POST`) for `request.method != 'POST'` (§6.3, §6.4); **verified 2026-12-12 G1, SP-35** (with `Allow` as a CEL literal and the transformation guarded by `request.method == 'POST'`). `open`/`bearer-token` rules stay `POST`-only (`404`). *r7:* with A-41 the webhook policy has only the `405` direct response (no `400`). |

Issues from the 2026-12-11 decisions, round 7 (`00` §19):

| ID | Issue | Status |
|---|---|---|
| I-06-30 | **Scope discipline and spike discipline** (`00` §19.1, §19.3): removed as not requested — `previous` / rotation overlap (A-15), `<a>-inbound-limits` and V-22 (A-18), base-URL required/optional comments and DM-INV-37 mapping (A-19), replay window / failure counting / dedupe / `deliveryIdHeader` / `acceptTimeout` / `dedupeWindow` / proxy fallback (A-21, A-40), reveal copy `adc-reveal-<cred>` (A-36), agent-card later option (A-39), presets panel (A-16), 18 − D limit and rendered cap (A-26), origin `tls` rows and V-6, gateway-token rotation action and hardening (V-5), `X-ADC-Endpoint-Type`, VAP (V-20), routing-table sharding note, workspace pre-design (§5.4), fallbacks in GAP-13, -19, -20, -23…-26, -35, -38 and V-30. GAP/V tables now state what is unknown and which decisions wait (§10, §12). | RESOLVED here. `09` B-rows to be aligned by its owner. |
| I-06-31 | **Credential slots** (`00` §19.2): `credentialRef` → `ExternalSecret adc-cred-<cred>` per consumer namespace; `secretRef {name, key}` → referenced as-is in the consumer's namespace (runtime namespace or `<console-ns>`, `00` §19.5); display reads `adc-push-<cred>` (*r7:* `adc-push-<cred-id>`); PushSecret only for stores outside Kubernetes (§3.1, §3.1.1). Basic encoding with `secretRef`: closed r7, values injected as stored (Design default (r7, not a product-owner decision), `05` DM-Q-24). | RESOLVED here (open part: GAP-29). |
| I-06-32 | **Model** (`00` §19.4, A-30): providers `Anthropic` / `Bedrock` / `OpenAI`; `baseUrl` → provider base-URL field; only non-empty `fields` copied into `anthropic.*` / `bedrock.*` / `openAI.*`; chart field lists from [KM]; `modelBaseUrl` on Worker status. Bedrock `baseUrl` / credential mapping unknown (GAP-39, V-33). | RESOLVED here, except GAP-39. |
| I-06-33 | **Git-only console and namespaces** (`00` §19.5): A-28 rejected — generated objects are manifests committed to the GitOps repo with the console change (ADR-002); §8 status back-mapping, status ConfigMaps, finalizer, reconcile diffs, orphan sweep, default-template watch, proxy status read-back, `owner-spec-hash` / `change-id` annotations, GAP-15, V-12, V-21 withdrawn; regeneration after Helm/mapping changes is `02` Q-56. Namespaces: the runtime namespace (Helm `namespaces.runtime`, installer-chosen) and the console namespace for everything else; `secretRef` Secrets in the consumer's namespace (§1.1, §3.1). | RESOLVED — intro, §1, §2.4, §3, §5.1, §6, §8, §9, §10, §11, §12. `04`/`07` to be aligned by their owners. |
| I-06-34 | **`00` §19.6 (r7 third answer set) and design defaults:** console namespace = Helm release namespace; value Secret `adc-push-<cred-id>` and remote key by Credential id, PushSecret manifest in git (D-Q-48, §3.1.1); payload limits removed (proxy step 3, Helm and routing-table `maxBodyBytes`, `413`); Standard Webhooks v1 verification and `webhook-signature` stripping (Q-50, §6.4); per-Endpoint signature settings withdrawn; newline after each chain item (Q-48, §5.1); `models.commonFields` mapping (Q-53, §3.2); container CA roots (DM-Q-25); generated names stay name-based, so renames regenerate them (Q-47). Design defaults (r7, not product-owner decisions): ESO `basic` template keys withdrawn (DM-Q-24); regeneration on console start-up (`02` Q-56). | RESOLVED here. Unknown: agentgateway's 2 MiB body-buffering default with no payload limit (V-32, SP-35). |
| I-06-35 | **Owner decision A6** (`00` §25, 2026-12-14): per-agent gateway token (§2.4) dropped; per-Connection Services `<gw>-<c>`, hostname routes and per-agent EgressPolicy grants (§2.3, §4); verified SP-A6. Gap: non-agent in-cluster workloads can reach the Connection Services (`09` A-75). | RESOLVED (A-75 open) |
