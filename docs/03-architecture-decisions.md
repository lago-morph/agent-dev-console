# 03 — Architecture Decisions (proposed)

Status of every ADR below: **Proposed** — made by the design session to unblock detailed
design; each needs product-owner confirmation. Evidence for runtime facts is in
`docs/research/kagent.md` (kagent `main` @ a7a377f2, API `api.kagent.dev/v1alpha3`),
`docs/research/kagent-harness.md` (kagent `main` @ 573be104, the default "kagent" harness) and
`docs/research/agentgateway.md` (agentgateway v1.8.1, `agentgateway.dev/v1alpha1`). Runtime
facts verified after those files were written are cited with a file path in the same clones
(`/tmp/kagent` @ a7a377f2 or @ 573be104 as stated, `/tmp/agentgateway` @ b6313bb).
Runtime gaps are numbered canonically in `06-runtime-mapping.md` §10 (GAP-xx), verification
items in `06` §12 (V-n).

ADRs marked **Revised** were corrected during the cross-document consistency pass to match
the verified runtime facts and the detailed design (`04`–`06`); the note under each says what
changed. Their status remains **Proposed**. ADRs marked **Rewritten (2026-12-10)** were
replaced to apply the product-owner decisions in `00-inputs.md` §13. Notes marked
**Revised 2026-12-10 r2–r5** apply the later rounds `00` §14–§17 (Endpoint kind, no Connector
catalog, thin GitRepository, single harness with this project's own image, effort `default`
only (superseded r6), no fan-out, per-request invocation mode), which supersede anything above that conflicts.
Notes marked **Revised 2026-12-10 r6** apply `00` §18 (effort choices per model from Helm;
agentgateway LLM route withdrawn entirely; inbound path proxy (auth only) → agentgateway
(rewrite) → kagent; webhooks input-only; shared Endpoint identity accepted; per-kind defaults
in Helm; no inline Credential creation; limits; A2A 1.0 only; A-01…A-13 accepted except where
§18 changes them), which supersede anything above that conflicts. ADR-011 is new in r6.
Notes marked **Revised 2026-12-11 r7** apply `00` §19: only what the product owner asked for
stays (unrequested features, limits, policies and fallbacks are removed and marked
"Withdrawn (2026-12-11 r7: not requested)"); no design ahead of a spike (unknowns are stated with
the spike that resolves them and the decisions that wait); every credential slot is a console
Credential **or** an unmanaged Kubernetes Secret (`00` §19.2); Models have providers `anthropic`,
`bedrock`, `openai`, a required API endpoint and model-specific fields defined in the Helm values
(`00` §19.4; *revised 2026-12-12 r9, `00` §21.7, §21.8:* `anthropic` only for the MVP, `bedrock`
and `openai` post-MVP); webhook A2A bodies are wrapped (A-41); the agent card is not routed (A-39).
Notes marked **Revised 2026-12-11 r7 (§19.5)** apply `00` §19.5: A-28 is rejected — the console
reads and writes only the GitOps repo (console objects and the manifests of the runtime objects
generated for them) and does not monitor ArgoCD sync, the cluster or runtime status (no status
ConfigMaps, no sync timeout); edit conflicts are detected by git alone (A-31); there is one
runtime namespace chosen by the installer in the Helm values and everything else is in one
namespace, called **the console namespace** below.
Notes marked **Revised 2026-12-11 r7 (§19.6)** apply `00` §19.6: the console namespace is the Helm
release namespace; every object has a stable hidden id used for its ConfigMap name, file path and
relations, so renaming is allowed; an object in use cannot be deleted; webhook signatures follow
Standard Webhooks v1 and, per `00` §19.7 Q-58, also GitHub's `X-Hub-Signature-256` format (no
per-Endpoint signature settings); every Endpoint payload limit is removed;
Generate runs in the browser; the Credential value is held in a Kubernetes Secret and the
PushSecret manifest is committed. Design defaults (r7, not product-owner decisions) are marked as
such in `02`/`04`/`05`.
Notes marked **Revised 2026-12-12 round 8** apply `00` §20 (prototype review); for egress
(ADR-003, ADR-005): HTTPS only, optional prefix-only allow rules per Connection origin, one
credential per Connection (§20.4, §20.5).
Notes marked **Revised 2026-12-12 r8** apply `00` §20 (prototype review), cited as §20.N; among
them: no object with a relationship (held or pointing at it) can be deleted by anyone (§20.3);
a GitRepository is a single-remote Connection with derived egress, a credential scheme and a
clone root from the Helm values (§20.6–§20.12; ADR-014 is new in r8); Admin relate is a flag on
each relationship, not on an object, and on a credential relationship locks only the credential
and how it is sent (§20.1, §20.2, §20.17; ADR-012 is new in r8).
Notes marked **Revised 2026-12-12 r9** apply `00` §21 (MVP deployment, providers, spikes), cited
as §21.N: the MVP runs on a local kind cluster behind a Cloudflare tunnel, with DNS and TLS as
platform prerequisites, and the AWS profile is post-MVP (§21.1, §21.3–§21.5; ADR-015 is new in
r9); ESO is the console's only interface to the secret provider, one PushSecret and one store
entry per Credential with `deletionPolicy: Delete` (§21.2; ADR-005 amended, `02` FR-240);
Anthropic is the only MVP Model provider (§21.7, §21.8). §21.9 (AWS SigV4-signed Connections
post-MVP) changes no ADR.
ADR-016 and ADR-017 (new 2026-12-16) are **Accepted** by the product owner, unlike the
Proposed ADRs above: ADR-016 records that the console hides kagent and confines kagent-specific
code to the reconciler (`00` §32); ADR-017 records how releases and the roadmap are kept in beads.

## ADR-001 Console objects are ConfigMaps in the GitOps repo, behind a modular StorageBackend

*Rewritten (2026-12-10, `00` §13.11):* the earlier decision ("console-owned CRDs in
`console.adc.dev/v1alpha1`") is replaced. The CRD option survives as one of the pluggable
backends below.

**Decision.**

* Every console object (Worker, Model, Connection, GitRepository, Endpoint, Prompt,
  Credential) is a **Kubernetes ConfigMap** declared as a YAML manifest in the GitOps repo and
  synced by ArgoCD into the console namespace (*revised 2026-12-11 r7 (§19.5):* no separate
  objects namespace). One object = one ConfigMap = one file.
* **Envelope** (full definition in `05` §2.0):
  * ConfigMap name `<kind-lowercase>.<object-name>` (e.g. `worker.review`). Console names are
    DNS labels without dots, so the dot makes the name unique across kinds in one namespace.
  * Annotation `console.adc.dev/kind: <Kind>` (the console kind, `00` §13.11) and annotation
    `console.adc.dev/schema-version: v1alpha1` (the version of the kind's schema).
  * Labels for selection: `console.adc.dev/managed: "true"`, `console.adc.dev/kind:
    <kind-lowercase>`, `console.adc.dev/name: <object-name>`.
  * Data key **`spec.yaml`**: the object's spec as typed YAML. It is the only data key.
* **Schema validation.** The console owns one **JSON Schema per (kind, schema-version)**,
  generated from the Go types in `05` (the logical schema). The console API validates every
  save against it. *(Re-validation by an in-cluster controller: Withdrawn (2026-12-11 r7: A-28).)* *(In-cluster
  guards — ValidatingAdmissionPolicy and optional validating webhook: Withdrawn (2026-12-11 r7: not requested), `05` §2.5.)*
* **Status:** Withdrawn (2026-12-11 r7: A-28). The console keeps no object status: no status
  ConfigMaps (no `adc-status` namespace), no sync or runtime state, no sync timeout.
* **Git contains the console objects and the manifests generated for them** (*rewritten
  2026-12-11 r7, `00` §19.5, A-28*): the console objects (the ConfigMaps above) and the manifests
  of the runtime objects the Runtime Adapter generates for them (ADR-002) — never secret values
  and never status. Commit rules (one commit per user change; acting user's IdP subject in the
  message) are unchanged (`05` §8).
* **Edit conflicts use git only** (*new 2026-12-11 r7, `00` §19.5, A-31*): when a page loads, the
  console remembers the commit hash it read. On save it creates a branch from that hash, adds one
  commit with the change, then merges it into the branch it read from. If the merge has conflicts
  the save fails with an error naming the conflict detected, the commit of the change and the
  commit it attempted to merge into (FR-034). There is no other conflict-detection logic (no
  object versions, ETags or `409` version checks).

**Modular storage: `StorageBackend` + `ObjectCodec`** (Go interfaces in `05` §10.1). The
console core (API, PolicyEngine, Runtime Adapter, Prompt Renderer) works only with the logical
console object model (the Go types of `05` §3). A storage backend supplies:

1. an **ObjectCodec**: logical object ⇄ manifest file(s) in git (path, canonical YAML,
   envelope);
2. Withdrawn (2026-12-11 r7: A-28) — reader/watcher of the live objects;
3. Withdrawn (2026-12-11 r7: A-28) — StatusStore;
4. **capabilities**: server-side schema validation, whether it *composes runtime objects
   itself*.

| Backend | Git content | Schema enforcement | What moves out of the console |
|---|---|---|---|
| **`configmap` (MVP)** | ConfigMaps with the envelope above | console JSON Schema (console API) | nothing |
| `crd` | Custom resources `console.adc.dev/<v>` (the former ADR-001 design, `05` §10.3) | CRD OpenAPI + CEL | nothing |
| `kro` | Instances of a kro-generated API per console kind | the RGD's schema | unknown — not designed (`06` GAP-31) |
| `crossplane` | Composite resources (XRs) per console kind | the XRD's schema | unknown — not designed (`06` GAP-31) |

*(Status column: Withdrawn (2026-12-11 r7: A-28).)*

Neither kro nor Crossplane is covered by `research/`; what they could take over from the
Runtime Adapter is **unknown** until the GAP-31 spike, and is decided only then. *(The r1–r6
split of adapter work into RGD templates / Composition functions: Withdrawn (2026-12-11 r7: not requested) — speculative
design ahead of a spike, `00` §19.1.2.)* The backend is selected per installation (Helm
`storage.backend`, default `configmap`). Changing backends is a migration (`05` §10.3), not a
runtime switch.

*Alternative considered:* CRDs from the start (the earlier ADR-001). Not chosen by the product
owner for MVP; CRDs remain the first migration target because they add server-side schema
validation and per-kind RBAC.

*Consequences:* all console kinds share ConfigMap RBAC (per-kind RBAC is not possible);
ConfigMap data is limited to 1 MiB, well above the largest object (Prompt ≤ 64 KiB). *Revised
2026-12-11 r7 (§19.6):* ConfigMaps are named `<kind>.<id>` with a stable hidden id (`05` §2.0); the
name is a label and can change. *("Observed"
tracking by spec hash and change-id: Withdrawn (2026-12-11 r7: A-28).)*

*Revised 2026-12-10 r2–r5:* the kind list gains **Endpoint** (`00` §14.1); the kro row no
longer mentions an LLM route (withdrawn r3, ADR-008) and gains Endpoint → ingress routes; the
Connector catalog is gone (`00` §14.2), so nothing outside the seven kinds is console data.

## ADR-002 Runtime Adapter renders runtime manifests into the GitOps repo

*Rewritten 2026-12-11 r7 (`00` §19.5, A-28 rejected):* the earlier decision ("Runtime Adapter is
an in-cluster controller" that read console objects from the cluster, reconciled runtime objects
and wrote runtime state into a StatusStore) is withdrawn.

* The console manipulates only the GitOps repo: the console objects and the manifests of the
  other (runtime) objects. On every save the **Runtime Adapter** translates the affected console
  objects into runtime manifests (kagent Agent/AgentTemplate/ModelConfig/EgressPolicy/prompt
  ConfigMaps; agentgateway HTTPRoute/AgentgatewayBackend/AgentgatewayPolicy for egress and
  inbound routing; ingress routes and DNS annotations for Endpoints per Helm configuration; the
  Inbound Auth Proxy routing table; ExternalSecret manifests) and the console commits them in the
  same commit as the console-object change (ADR-001). ArgoCD syncs them; removing a console
  object removes its generated manifests in the same commit.
* The console does **not** monitor ArgoCD sync, the cluster or runtime status: no status, no
  readers or watchers of runtime objects, no sync timeout.
* The adapter renders the kagent manifests (with the agentgateway, Gateway API and ESO objects
  above); kagent is the only runtime (*revised 2026-12-16, `00` §32*), so there is no selection
  of runtimes (*Helm `runtime.adapter`: Withdrawn 2026-12-16*). Only the adapter knows runtime
  kinds; it is the seam the console core is tested through. **The console
  does not invoke agents** (ADR-006), so there is no runtime invocation client in the console.
* With the `kro` or `crossplane` storage backends (ADR-001) part of this adapter is
  implemented as compositions instead; the adapter interface stays the boundary.

*Revised:* Helm key name aligned with `04` §9.1 (`runtime.adapter`). *Revised (2026-12-10):*
the "Invocation path through an adapter-provided `RuntimeClient`" exception is withdrawn
(`00` §13.6). *Revised 2026-12-10 r2–r5:* generated objects now include the Endpoint
ingress/DNS objects and the proxy routing table (ADR-004); the per-Model LLM route objects are
withdrawn (ADR-008).

## ADR-003 Egress: Connection and GitRepository traffic goes only through agentgateway

* kagent EgressPolicy supports only whole-origin allow, no method filtering, and one header
  credential per origin (research/kagent.md §4). agentgateway supports host+path+method
  routes, per-route credential injection and deny-by-default (research/agentgateway.md §2).
* **Scope.** This ADR covers traffic to the external systems of Connections and
  GitRepositories (a GitRepository is a thin shell over a Connection and is translated
  identically, `00` §14.3). **Model inference traffic is runtime-managed by kagent** — not
  routed through agentgateway: the kagent `ModelConfig` references the Model's inference
  credential (a console Credential materialised by ESO, or an unmanaged Secret named by
  `secretRef`, in the runtime namespace; `00` §19.2, §19.5) and kagent/Substrate's egress gateway
  injects the key; credentials never enter the runtime
  (research/kagent.md §3; `06` §3.2). The Runtime Agent never sees the value (FR-053).
* Pattern: each Runtime Agent that uses at least one outbound Connection/GitRepository gets a
  kagent EgressPolicy that allows **only** the in-cluster agentgateway egress origin (plain
  HTTP is allowed for in-cluster origins). Agents address each Connection origin by a path
  prefix on that single origin, `<egress base URL>/c/<connection>/<origin-name>/<path>`
  (`06` §2.3, chosen over per-Connection hostnames). *(Superseded 2026-12-14, owner decision
  A6, `00` §25: each Connection/GitRepository has its own hostname on the egress Gateway (one
  Service per Connection) and each agent's EgressPolicy allows exactly those hostnames,
  `http://<gw>-<c>.<console-ns>.svc.cluster.local:8080/<origin-name>/<path>`; interim until
  kagent path-based EgressPolicy, `06` §2.)* The egress Gateway originates TLS to the
  real origin and injects the Connection's Credential (*per origin since 2026-12-16, `00` §31*); the agent never sees external
  credentials. The egress Gateway terminates no public inbound traffic; inbound calls enter
  through the Endpoint ingress and the Inbound Auth Proxy (ADR-004).
* *(Withdrawn 2026-12-14, owner decision A6, `00` §25: the next two bullets — gateway token and
  placeholder header — no longer apply; isolation is by per-Connection hostnames, above.)*
* **Per-agent authorization**: the kagent EgressPolicy for the gateway origin injects a
  per-Runtime-Agent **gateway token** as header `X-ADC-Gateway-Token`. The token is generated
  by the adapter and stored in secret/ESO (ADR-005), materialised by ESO into the runtime
  namespace and the console namespace (*revised 2026-12-11 r7 (§19.5):* no separate egress
  namespace). agentgateway validates it with `apiKeyAuthentication` on each Connection
  origin's route, whose key Secret contains only the tokens of Runtime Agents whose Worker
  contains that Connection. This gives a caller identity without requiring a service mesh.
  Whether it works as designed is unknown until `06` V-3 / V-4 (GAP-07). *(Hardening options:
  Withdrawn (2026-12-11 r7: not requested).)* *(2026-12-12 G1, SP-01, SP-02: it works as
  designed, `06` §2.4.)* *(2026-12-14, `00` §25, §26.1 item 6: the per-agent gateway keys and
  their access policies are removed; Connections are isolated by per-Connection hostnames on the
  egress Gateway; `09` A-54 answered — nothing else is built.)*
* **Placeholder header requirement**: kagent credential injection *replaces* a placeholder
  header that the client already sends (research/kagent.md §4: e.g.
  `Authorization: Bearer kagent-credential-injected`). Agents must therefore send
  `X-ADC-Gateway-Token: kagent-credential-injected` on every egress call; the generated
  system-prompt section instructs them to (`06` §5.2). Behaviour when the header is absent and
  the exact contract for a custom header with empty prefix are unverified (`06` GAP-07, V-3).
  *(2026-12-12 G1, SP-02: any value of the header is replaced by the token; an absent header is
  not added, so the gateway answers 401.)*
* CONNECT/TLS-interception is not used for MVP.

*Revised:* (1) inference traffic is runtime-managed by kagent, not routed via agentgateway;
(2) placeholder-header requirement of kagent credential injection added; (3) addressing
scheme fixed to path prefix and header/Secret names aligned with `06` §2; (4) clarified that
"terminates nothing inbound" refers to the egress Gateway only (resolves the conflict with
the glossary and ADR-004). *Revised (2026-12-10):* point (1) was reversed — inference was
routed through a per-Model agentgateway LLM route to apply reasoning effort (`00` §13.3).
*Revised 2026-12-10 r2–r5:* point (1) is **restored** — the per-Model LLM route is withdrawn
(r3: the only effort value is `default`, which sends no thinking/effort parameters, `00`
§15.4; ADR-008); inference is kagent ModelConfig + Credential via ESO again. *Revised
2026-12-10 r6 (`00` §18.2):* the LLM route is **withdrawn entirely** — it is no longer kept as
a documented future option; nothing is added on top of kagent ModelConfig. GitRepository egress is
no longer derived from access modes (withdrawn r2, `00` §14.3); its rules are edited like a
Connection's.
*Revised 2026-12-12 round 8 (`00` §20.4, §20.5, §20.21):* all egress is **HTTPS only** (the
gateway always originates TLS; no plain-HTTP external origin; the in-cluster agent → gateway
hop is not a console URL field and is unchanged). A Connection has named origins
with **optional** allow rules (path prefix + methods; no exact match, no rule names, hidden rule
ids) and **one credential per Connection**: an origin without rules is routed as a single
prefix match on the whole origin (every method, every path); an origin with rules gets one
route rule per rule (default deny for anything else). The Connection's credential is injected
on every route of every origin of that Connection — one credential policy per origin route,
all naming the Connection's one credential, instead of one per rule (`06` §3.4). The research bullet above on per-route credential
injection still holds; the console simply no longer uses it per rule.
*Changed 2026-12-16 (`00` §31; supersedes the "one credential per Connection" of the round-8
note above):* each origin of a Connection has its own optional credential; a credential policy
is generated only for an origin that has one, naming that origin's credential (`06` §3.4). This
matches kagent EgressPolicy, which binds one credential per origin and header, so the planned
move to kagent's path-based egress needs no further model change (`06` §3.4 note, GAP-03).
*Revised 2026-12-12 r8 (`00` §20.6, §20.7, §20.11, §20.12; ADR-014):* a GitRepository is no
longer "translated identically" to an edited Connection: it has **one remote URL**, and its
egress is **derived** — one origin (the remote's) with one route rule, path prefix = the remote
URL's path, methods GET and POST (git smart HTTP), and its one credential with a scheme (Bearer,
Basic + username, custom header). The sentence "its rules are edited like a Connection's" above
is superseded. Whether agentgateway can build the Basic header from a stored token is unknown —
spike required (`09` group B, `02` Q-59). *(2026-12-12 G1, SP-39: it can, with a backend-phase
transformation, `06` §3.5.)*

## ADR-004 Inbound calls: Endpoint → ingress (per flags) → Inbound Auth Proxy (auth only) → agentgateway (rewrite) → kagent A2A

*Rewritten (2026-12-10, `00` §13.6/§13.7):* the console-hosted "Webhook Receiver that invokes
via A2A" is replaced by the **Inbound Auth Proxy**. *Revised 2026-12-10 r2–r5 (`00` §14.1,
§14.4, §15.1–§15.3, §17):* inbound configuration moves from Connection to the new console kind
**Endpoint**; the URL, routing and mode rules below replace the Webhook-ID scheme. *Revised
2026-12-10 r6 (`00` §18.3–§18.5, §18.8, §18.9):* the proxy does **authentication only**;
**agentgateway** processes the full path and query, enforces modes, converts webhooks and
rewrites every request into kagent's A2A 1.0 `POST /agents/{ns}/{name}`; extra path/query are
**not** passed to kagent; internal and external callers both go through a proxy; one or two
proxy instances.

* **Endpoint** (console kind, `05` §3.8): `type` `open` | `webhook` | `bearer-token`;
  credential (for `webhook` and `bearer-token`: a console Credential via `credentialRef` —
  `webhook-shared-secret` / `bearer-token`, selected, never created inline, `00` §18.7 — **or**
  an unmanaged Secret via `secretRef`, `00` §19.2; none for `open`); flags `internal` and `external` (neither = disabled, kept but not
  callable). Workers **subscribe** to Endpoints (`Worker.spec.endpointRefs`). Connection is
  outbound only.
* **URL:** `<base-url>/<endpoint-name>/<runtime-agent-id>`, Runtime Agent id
  `<worker-name>-<model-name>`; internal and external base URLs from Helm values. Example: base
  `https://api.example.com`, Endpoint `github`, Worker `review`, Model `alpha` →
  `https://api.example.com/github/review-alpha`.
* **Path (every call, internal and external, `00` §18.3):** caller → **ingress for the side**
  (internal and/or external, only for sides whose flag is set; ingress class/Gateway,
  hostnames and DNS zones from Helm values — the internal side uses its own DNS zone; MVP:
  Cloudflare tunnel in front of the external ingress, *revised 2026-12-12 r9, `00` §21.1, ADR-015;
  was "dev: Cloudflare tunnel, MVP: AWS API Gateway" — AWS API Gateway is post-MVP*) → **Inbound Auth
  Proxy** instance serving that side → **agentgateway ingress Gateway** `adc-ingress` →
  **kagent A2A endpoint** `POST /agents/<namespace>/<runtime-agent>` of the one addressed
  Runtime Agent. **No fan-out** (`00` §15.1). The console is not on this path.
* **Proxy instances:** the Helm values can configure **two proxies, internal and external**
  (`inbound.proxy.instances[]`, each serving exactly one side), or one serving both; the **MVP
  deploys one** (`06` §6.1). More flexible Endpoint configuration comes after the MVP.
* **Inbound Auth Proxy** (built by this project for the MVP, separate deployable; replaced
  after the MVP by plugging into another API gateway, `00` §14.4) — **authentication only**:
  1. resolve `<endpoint-name>/<runtime-agent-id>` from the path; answer **404** — identical in
     every case — for an unknown Endpoint, a disabled Endpoint or a side not enabled on it;
  2. *(reject bodies over 1 MiB with `413`: Withdrawn (2026-12-11 r7: all Endpoint payload limits
     removed, `00` §19.6).)*
  3. authenticate per type: nothing for `open`; a Standard Webhooks v1 signature (`webhook-id`,
     `webhook-timestamp`, `webhook-signature`; `00` §19.6 Q-50) or a GitHub signature
     (`X-Hub-Signature-256`; `00` §19.7 Q-58) over the raw body with the shared secret for
     `webhook` (either one valid suffices); `Authorization: Bearer` compared with the token for
     `bearer-token`; constant-time (no replay window or failure rate limit — A-21 extras
     withdrawn r7); failure on a known Endpoint → **401**; only then answer
     **404** (same body as in step 1) for an unknown Runtime Agent or a Runtime Agent whose
     Worker does not subscribe to the Endpoint (authentication first; accepted 2026-12-10 r6);
  4. strip caller credentials and identity headers on every type (A-05, accepted r6), forward
     an identity kagent accepts (`trusted-proxy` mode, subject `endpoint:<endpoint-name>`,
     `06` §6.4);
  5. forward to agentgateway with the **remainder of the path and the full query string
     verbatim** (the MVP uses none; the proxy must support them for later use by agentgateway).
* **agentgateway** (per Runtime Agent one HTTPRoute `<a>-inbound` with one `POST` rule per
  subscribed enabled Endpoint, `06` §6.3–§6.4):
  1. rewrites every request to kagent `POST /agents/<ns>/<a>` and **drops** the extra path
     (`URLRewrite ReplaceFullPath`) and the query (request transformation of `:path`); the
     Endpoint is not a kagent concept and disappears in the rewrite;
  2. for `webhook` Endpoints: answers `405` to non-POST and **wraps** every POST body —
     including an A2A JSON-RPC request (A-41, r7) — as the text of a new async A2A 1.0
     `SendMessage` (`configuration.returnImmediately: true`), answering `202 {"taskId"}` (CEL
     body transformation; design intent). Whether agentgateway can do this is **unknown until
     `06` V-32** (GAP-38); if it cannot, where the conversion happens is an open decision
     (`06` I-06-26). *(Proxy-side fallback, dedupe and accept timeout: Withdrawn (2026-12-11 r7: not requested) — A-40.)*
     *(2026-12-12 G1 consistency, SP-35: it can, in agentgateway, with the corrected shape of
     `06` §6.4; `09` A-51, A-52, A-53 accepted 2026-12-14, `00` §26.4.)*
  3. defence in depth: only subscribed pairs are routed. *(Per-route rate/concurrency limits:
     Withdrawn (2026-12-11 r7: not requested) — A-18, A-21.)*
* agentgateway has no HMAC verification (research/agentgateway.md §5) and kagent has no
  inbound trigger endpoint (research/kagent.md §6), which is why authentication sits in a
  proxy in front.
* **Generated configuration** (`06` §6): per enabled side of each Endpoint an ingress route
  (+ DNS entry per Helm configuration; external-dns as accepted with A-12, mechanics `06`
  GAP-33); one proxy routing-table entry per (Endpoint, Runtime Agent) subscription in
  ConfigMap `adc-inbound-routes`; per Runtime Agent one agentgateway HTTPRoute with one rule per
  subscribed Endpoint plus the rewrite policy and, for webhook Endpoints, the webhook policy;
  ExternalSecrets for Endpoint Credentials in the console namespace (kept while the Endpoint is
  disabled, A-07 accepted r6; a `secretRef` is referenced as-is; *revised 2026-12-11 r7 (§19.5):*
  no separate proxy namespace). The proxy reloads its
  configuration when it changes.
* *Verified (code):* `ReplaceFullPath` replaces the whole path and keeps the query
  (`/tmp/agentgateway/crates/agentgateway/src/http/filters.rs:482-498`); setting `:path` in a
  request transformation replaces path and query
  (`/tmp/agentgateway/crates/agentgateway/src/http/mod.rs:220-226, 365-369`); kagent's A2A
  router serves `POST /agents/{ns}/{name}[/]` (`/tmp/kagent/go/core/internal/a2agateway/http.go:19,34-36`
  @ 573be104). End to end: `06` V-24, V-30.

*Revised 2026-12-10 r2–r5:* Webhook ID → Worker mapping, the webhook path
`…/webhooks/<connection>/<id>`, the `header-token` webhook scheme and the "deployable: open
question" are withdrawn (the proxy is decided as built by this project, `00` §14.4); the
Endpoint kind, per-side ingress/DNS, subscription-based single-target routing, per-type
authentication and per-request mode enforcement are added. *Revised 2026-12-10 r6:* verbatim
pass-through of extra path/query **to kagent** (r3, `ReplacePrefixMatch`) is withdrawn —
`06` GAP-34 is resolved (rewrite by design); mode enforcement and webhook conversion move from
the proxy to agentgateway; the agent card is not routed in the MVP (`06` I-06-23). *Revised
2026-12-11 r7:* A2A bodies on webhook Endpoints are wrapped, not refused (A-41); the agent card
does not matter and has no later routing option (A-39); rate/concurrency limits, dedupe, accept
timeout and the proxy-side fallback are withdrawn (A-18, A-21, A-40).

## ADR-005 Credentials: a console Credential or an unmanaged Secret; values never in git

*Rewritten 2026-12-11 r7 (`00` §19.2; replaces the `00` §13.8 "read and write existing provider
entries" design).*

* **Credential slot.** Wherever a credential is needed (Model, the one credential of a
  Connection / GitRepository, Endpoint), the object holds **exactly one** of
  *(revised 2026-12-12 round 8, `00` §20.5: was "egress rule binding"; rules no longer carry
  credentials)*
  * `credentialRef` — a console **Credential**: the console controls the lifecycle of the Secret
    holding the value and, when the installation's secret store is outside Kubernetes, creates
    the ESO manifests that make the value available in the cluster; or
  * `secretRef {name, key}` — an **unmanaged Kubernetes Secret** in its consumer's namespace (the
    runtime namespace for a Model, the console namespace otherwise; `00` §19.5): the
    console only references it; someone else provides it (and, for a remote value, the mechanism
    that fills it).
  Naming a Secret that a console Credential created is neither checked nor prevented.
* **Credential object** in git: type and where the value is kept (`source.remoteRef`: store,
  key) — never the value (`05` §3.1).
* **Value write** (create, or a new value): the user types the value into a text field or presses
  **Generate** (random, Standard Webhooks format `whsec_…`, also usable as a GitHub webhook
  secret; produced in the browser, `00` §19.6).
  The **Credential Store** (`CredentialStore`, `04` C5)
  writes it into the Credential's Secret in the console namespace; for a store outside
  Kubernetes an ESO **PushSecret** pushes it to the store (the PushSecret manifest is committed to
  git and refers to that Secret, `00` §19.6). No inline Credential creation from
  other kinds' forms (`00` §18.7).
* **Display:** anyone permitted to set the value may display it at any time; the console reads
  it from the Credential's Secret. No reveal copy, no time limit, no audit-specific handling, no
  overwrite protection (A-24, A-36).
* **Delete:** deleting a Credential deletes its value (A-24). *Revised 2026-12-11 r7 (§19.6):* a
  Credential (like any object) that is in use cannot be deleted (`02` FR-037). *Revised
  2026-12-12 r8 (`00` §20.3):* no object that holds a relationship or is referenced by one can
  be deleted, by a user or an admin; the delete is refused with `409 inUse` (`02` FR-037,
  FR-200). Nothing is ever deleted in cascade.
* The runtime namespace and the console namespace receive Credential values via ESO
  `ExternalSecret` manifests that the Runtime Adapter generates into the GitOps repo (they hold
  references only, never values; ADR-002); unmanaged Secrets are referenced directly.
  *(Revised 2026-12-11 r7 (§19.5): no separate runtime/egress/proxy/secrets namespaces.)*
* **ESO is the only interface to the secret provider** *(new 2026-12-12 r9, `00` §21.2; `02`
  FR-240)*: the console never calls the provider (no provider API, SDK, CLI, credential or
  network path); it writes the value Secret and commits the PushSecret, and ESO does the rest —
  including deletion. Each Credential gets **one PushSecret and one store entry** (key
  `remoteRef.key`), the whole value under one property; nothing is shared between Credentials,
  because providers such as the MVP's remove single properties and property pushes merge into
  an existing entry. Every generated PushSecret sets `spec.deletionPolicy: Delete` (ESO deletes
  the provider entry when the PushSecret is deleted; the default `None` keeps it).
  *Alternatives rejected:* the console deleting the entry through the provider's API (needs
  provider credentials and a provider-specific client; breaks `00` §6); a shared PushSecret
  with one `spec.data` entry per Credential (removing an entry is undocumented).
* **Unknown** (`06` GAP-29, V-1, V-23; spike SP-24): PushSecret field shapes and status, and
  the deletion behaviour ESO does not document — removing a `spec.data` entry, finalizers, the
  value Secret deleted before the PushSecret, and whether the provider's delete is a soft delete
  (`00` §21.2). *(Revised 2026-12-12 r9, §21.2: "whether removing it deletes the remote entry"
  is settled by `deletionPolicy: Delete`; the provider-side delete option is dropped.)*
  *(2026-12-12 G1, SP-15, SP-24: known — shapes and status verified on ESO 2.15; deletion
  removes the whole entry in every order, finalizer retries while the provider is unreachable;
  removing a `spec.data` entry deletes it. New finding: a changed value Secret is pushed only
  when the PushSecret changes or refreshes (default 1 h) — owner decisions `09` A-59, A-60,
  A-62; `06` §3.1.1.)*
* Gateway tokens (ADR-003) are written by the Runtime Adapter through the same CredentialStore
  library and follow the same rule (never in git). *(Withdrawn 2026-12-14, owner decision A6,
  `00` §25: there are no gateway tokens.)*

*Revised:* gateway-token storage added (`06` §2.4 is authoritative for it). *Rewritten
(2026-12-10):* read/write of existing entries via PushSecret/ExternalSecret. *Revised
2026-12-10 r2–r5:* webhook shared secrets and bearer tokens belong to Endpoints. *Revised r6
(`00` §18.7):* no inline Credential creation. *Rewritten 2026-12-11 r7 (`00` §19.2):* existing
provider entries (`source.type: existing`), the audited reveal through a reveal ExternalSecret,
rotation overlap and generation policies are Withdrawn (2026-12-11 r7: not requested); pre-existing values are used
through `secretRef`.

## ADR-006 The console is setup-only; callers choose the invocation mode per request

*Rewritten (2026-12-10, `00` §13.6/§13.7):* the earlier ADR ("Invocation via kagent A2A behind
a RuntimeClient interface": sync/streaming/async invocation by the console, push callbacks to
the console, console-minted JWT) is **withdrawn**. The console does not invoke agents and keeps
no invocation history.

* **Inbound path:** ADR-004 (Endpoint → ingress → Inbound Auth Proxy (auth only) →
  agentgateway (rewrite) → kagent A2A JSON-RPC endpoint `POST /agents/<namespace>/<agent>` on
  the kagent controller API listener, research/kagent.md §6).
* **A2A 1.0 only** (`00` §18.9): method and field names are those kagent serves —
  `SendMessage`, `SendStreamingMessage`, `GetTask`, `ListTasks`, `CancelTask`,
  `SubscribeToTask`, `GetExtendedAgentCard`, `Create/Get/List/DeleteTaskPushNotificationConfig(s)`,
  `configuration.returnImmediately`, `configuration.taskPushNotificationConfig`, header
  `A2A-Version: 1.0` (`/tmp/kagent/docs/architecture/a2a-transports.md:33-38, 58-64`,
  `/tmp/kagent/docs/architecture/a2a-push-notifications.md:8-33` @ 573be104). No pre-1.0 names.
* **Invocation mode is chosen per request by the caller** through the A2A 1.0 request form
  (`00` §16.3, §17): `SendMessage` → **sync**; `SendMessage` with
  `configuration.returnImmediately: true` → **async** (task id now; result via `GetTask` on
  the same Endpoint, or a caller-supplied push URL); `SendStreamingMessage` → **sync-streaming**
  (research/kagent.md §6). The Endpoint type constrains it: `open` and `bearer-token` serve all
  three, `webhook` async input only (`00` §15.2, §18.4). *Revised 2026-12-11 r7 (A-41):* on a
  `webhook` Endpoint every body, including an A2A request, is wrapped as async input, so no
  request is refused for its mode.
* **Webhooks are input-only and asynchronous** (`00` §18.4): a `webhook` Endpoint accepts a
  delivery (converted by agentgateway into an async `SendMessage`) and answers `202`; it
  offers **no result retrieval** — no `GetTask`, no streaming, no task operations. Sync or
  streaming communication and result retrieval require an `open` or `bearer-token` Endpoint.
  A Worker may send responses by its own logic (Worker-specific, out of scope).
  **There is no Worker-level invocation-mode setting.** That the kagent controller honours the
  request form (in particular `returnImmediately`) is **unknown until `06` V-25** (GAP-35);
  what, if anything, is needed if webhook acceptance is slow is decided after it (A-40).
  *(2026-12-12 G1 consistency, SP-32: all three request forms are honoured; `returnImmediately`
  returns a submitted task after the runtime's accept, `06` §6.4, §7; `09` Q-60 accepted
  2026-12-14, `00` §26.4: a `uuid()` `messageId`, no dedupe.)*
* **What the console does:** it generates the inbound configuration (ADR-004) and **displays
  the Endpoint URLs** of each Runtime Agent, `<base-url>/<endpoint-name>/<worker-name>-<model-name>`,
  for every subscribed Endpoint and every side (`internal` / `external`) enabled on it, with
  the modes the Endpoint type serves. Base URLs come from Helm values (`04` owns the Helm
  schema; *the "internal mandatory, external optional" rule: Withdrawn (2026-12-11 r7: not requested) — A-19*). Example: base `https://api.example.com`,
  Endpoint `github`, Worker `review`, Model `alpha` → `https://api.example.com/github/review-alpha`.
* **Identity forwarding** is the proxy's job: kagent `trusted-proxy` mode ignores `X-User-Id`
  and takes the principal from a forwarded JWT whose signature it does not verify
  (research/kagent.md §6). The kagent A2A listener must therefore be reachable only from
  agentgateway (NetworkPolicy; platform), and the proxy/gateway must strip any client-supplied
  identity header. Exact header/claims: unknown until `06` V-9 (GAP-18) *(2026-12-12 G1
  consistency, SP-05: one `Authorization: Bearer <JWT>` with `sub`, constant `iss`, `exp`, `06`
  §6.4; `09` A-49 answered 2026-12-14, `00` §26.1 item 1: HS256, 5 min, `iss` the fixed
  constant `adc-inbound-proxy`; A-50 accepted, `00` §26.4: `X-Share-Token` always stripped)*. kagent Sessions are owned by the
  creating principal, so async results must be fetched through the same Endpoint.
  **All callers of one Endpoint share its identity** (`endpoint:<name>`; for `open` Endpoints
  everyone): **accepted** (`00` §18.5; A-04 accepted 2026-12-10 r6) — to differentiate callers,
  create several Endpoints. `06` GAP-36 is closed.
* **Async results** are delivered by kagent push notifications to a URL the *caller* supplies
  (`taskPushNotificationConfig.url`), or polled with `GetTask`; the console is not a callback
  target. Callers inside the cluster need kagent `config.push.allowHttp`/`allowPrivateNetworks`
  (`06` GAP-11).

*Revised 2026-12-10 r2–r5:* the Worker-level `invocationMode` (formerly "runtime configuration
and caller documentation") is withdrawn (`00` §16.3); the URL form `<base-url>/<worker>-<model>`
is replaced by the Endpoint URL (`00` §14.1, §15.1); modes are constrained by Endpoint type
and selected per request (`00` §15.2, §17). *Revised 2026-12-10 r6 (`00` §18.3–§18.5,
§18.9):* A2A 1.0 names only; webhooks input-only (no result retrieval through them); shared
Endpoint identity accepted; mode enforcement for webhooks happens in agentgateway (ADR-004).

## ADR-007 Prompts → kagent prompt-library ConfigMaps

* Each console Prompt referenced by at least one Worker with a Runtime Agent becomes **its own
  ConfigMap** `adc-prompt-<prompt>` (key `prompt`) labelled `kagent.dev/prompt-library: "true"`
  (a label, not an annotation; research/kagent.md §5) in the runtime namespace. Inline chain
  text and system-generated sections (Connections usage, GitRepository clone instructions)
  are keys in one per-Worker ConfigMap `adc-worker-<worker>`.
* A Worker's prompt chain is rendered as `promptTemplate.dataSources` (one entry per distinct
  ConfigMap, alias = ConfigMap name) + `{{include "<configmap>/<key>"}}` lines in the
  generated AgentTemplate `systemPrompt`.
* **User text is never template-evaluated.** `systemPrompt` is a Go template; it contains only
  adapter-generated `include` lines. Prompt and inline text live only in ConfigMap values,
  which kagent includes verbatim (included text is not re-rendered).
* **Include limit.** *(The console-side limit of 18 − D distinct Prompts (`05` DM-INV-21):
  Withdrawn (2026-12-11 r7: not requested) — A-26.)* kagent's own limit (`dataSources` MaxItems=20) remains a runtime fact;
  exceeding it is reported by kagent (the console does not show runtime status, A-28).
* **Separator.** The separator between chain items is not decided (A-26 rejected the proposed
  `"\n\n"`; `05` DM-Q-26).
* These runtime prompt ConfigMaps are generated in the runtime namespace and are unrelated to
  the console-object ConfigMaps of ADR-001 (different namespace, no `console.adc.dev/managed`
  label).

*Revised:* per-Prompt ConfigMaps instead of keys in one shared ConfigMap; include limit added;
template-injection safety rule added (`06` §3.3, §5). *Revised (2026-12-10):* include limit
accounts for default-template data sources. *Revised 2026-12-10 r2–r5:* the GitRepository
clone section is one key per GitRepository (identical for all Runtime Agents of a Worker); the
per-Runtime-Agent branch-convention variant is withdrawn (`00` §14.2). *Revised 2026-12-12 r8
(`00` §20.9; ADR-014):* the clone section names the directory `<clone root>/<GitRepository
console name>`, the clone root coming from the Helm values; nothing clone-related is stored on
the GitRepository.

## ADR-008 Worker → kagent objects; single harness and default AgentTemplate; Model fields

* One console Worker with N Models → N kagent Agents named `<worker>-<model>` (the Runtime
  Agent ids; e.g. Worker `review` with Models `alpha`, `beta` → `review-alpha`, `review-beta`),
  each referencing its own AgentTemplate `<worker>-<model>` (prompt, model ref).
* *Revised 2026-12-10 r2–r5 (`00` §14.5, §15.5):* **Harness.** **One harness for all
  Workers**, set in the Helm values: the multi-provider **kagent harness** (Harness
  `adc-kagent`, `spec.kagent: {}`, rendered by the console chart) running **this project's own
  harness image** — `FROM` the kagent Go ADK image `golang-adk`, adding `curl` and `jq` (and
  further tools as needed) — set as `Harness.spec.workload.image`, pinned by digest
  (research/kagent-harness.md Q1, Q4: `workload.image` is supported by all harnesses and must
  be digest-pinned; the stock image has `git` and BusyBox `wget` but no `curl`/`jq`; there is
  no pre-snapshot package-install hook; a mismatched controller/ADK version is unsupported, so
  the image is rebuilt per kagent release). There is **no per-Worker harness override**: the
  earlier admin-only override (Claude/Codex harness profiles, `05` DM-INV-27) is withdrawn.
  Because `Agent.spec.harnessRef` is immutable, the Harness name is stable; changing the image
  changes the Harness spec, not the Agents' `harnessRef` (`06` §3.6).
* *New (2026-12-10, `00` §13.2):* **Default AgentTemplate.** MCP tools and Skills are preset by
  the platform in a **default AgentTemplate** (Helm-configured, rendered by the chart in the
  runtime namespace; *revised r2:* a single default template, since there is a single
  harness) and are **not editable in the console**. kagent has no template inheritance
  (`Agent.spec.template` is exactly one of `inline`/`ref`, research/kagent.md §2), so the
  adapter merges: the generated per-agent AgentTemplate is a copy of the default template's
  spec in which the console **owns exactly** `modelConfig`, `description`, `systemPrompt` and
  `promptTemplate` (console data sources appended after the default's). All other fields
  (`tools`, `skills`, `plugins`, `outputSchema*`) come from the default template verbatim.
  Merge rule detail in `06` §3.6.1.
* *Rewritten 2026-12-11 r7 (`00` §19.3 A-30, A-42; §19.4; replaces the r6 effort list):*
  **Model → kagent ModelConfig with model-specific fields.** Console providers are `anthropic`
  (Claude), `bedrock` and `openai` (Codex) (`00` §19.1.4). A Model requires a provider, a model
  id from the Helm list `models.providers.<provider>.models`, an **API endpoint** (`baseUrl`) and
  a credential (ADR-005) (A-30). The **model-specific fields** offered per provider are defined in
  the Helm values (`models.providers.<provider>.fields[]`: `name`, `type`, `values`, `default`),
  not hard-coded; chart defaults equal what kagent ModelConfig supports
  (research/kagent-modelconfig.md @ f5926c88: `anthropic.*`, `bedrock.*` incl.
  `additionalModelRequestFields` JSON, `openAI.*` incl. `reasoningEffort` and `apiFormat`); an
  installer may delete fields. A Model stores only non-empty fields and the adapter writes only
  those into the ModelConfig provider block; `baseUrl` maps to the provider's base-URL field
  (`06` §3.2). A Helm `pre-upgrade` hook fails the upgrade if it would remove a model id, a field
  or an enum value still used by a Model, or a base URL used by an Endpoint (A-42, `05` §3.2.1;
`00` §19.6 Q-51; the error names the blocking objects). *Revised 2026-12-11 r7 (§19.6):* the common
ModelConfig fields are Helm-defined Model fields as well (`models.commonFields`, Q-53). The Worker shows each Model's
  `baseUrl` with a note that these APIs are permitted for its agents (A-30). Nothing else is
  added on top of the ModelConfig (no LLM route, `00` §18.2). **Unknown:** how `baseUrl` and the
  credential reach a Bedrock ModelConfig (`06` GAP-39, V-33) — the Bedrock mapping waits for it.
  *Revised 2026-12-12 r9 (`00` §21.7, §21.8):* the MVP supports the `anthropic` provider only;
  `bedrock` and `openai` (and with them GAP-39 / SP-38 and SP-37) are post-MVP, kept as designed
  here; the MVP chart ships only `models.providers.anthropic`.
  Anthropic thinking/effort fields arrive with the product owner's **upstream kagent PR** (`06`
  GAP-01); installers then add them to the Anthropic field list. *(Withdrawn by r7: the Model
  `effort` field, `models.available[].efforts[]`, adapter capability `effortValues`,
  `maxTokens` / `parameters` as fixed fields, `unappliedSettings`.)*

*Revised:* separate AgentTemplate per Runtime Agent; default Harness name and Claude-harness
restriction added; status naming aligned with `05`/`06`. *Revised (2026-12-10):* harness
default/override, default AgentTemplate merge, reasoning via agentgateway LLM route.
*Revised 2026-12-10 r2–r5:* single harness from Helm with this project's own image (override
and harness profiles withdrawn; the Claude-harness `maxTokens` restriction, `06` GAP-02, no
longer applies); effort `default` only; LLM route, Helm reasoning flag and
`ReasoningDisabledByPlatform` withdrawn; Model mapping reverted to ModelConfig + Credential
via ESO. *Revised 2026-12-10 r6:* effort choices per model from Helm `models.available[]`,
mapped per provider (OpenAI native); LLM route future option withdrawn. *Rewritten 2026-12-11
r7:* model-specific fields per provider from Helm (`00` §19.4) replace the effort list.

## ADR-009 Observability

* One OpenTelemetry Collector (dev) receiving OTLP from console (incl. the Runtime Adapter), Inbound
  Auth Proxy, kagent (config.telemetry / runtimeDefaults.telemetry) and agentgateway (OTLP
  traces, access logs); exporting traces → Tempo, metrics → Prometheus remote-write → Thanos,
  logs → Loki. kagent logs are **not** exported over OTLP (research/kagent.md §7): stdout JSON
  logs are collected by the collector's filelog receiver. agentgateway metrics are scraped from
  its Prometheus endpoint `:15020/metrics`.
* W3C `traceparent` propagated caller → Inbound Auth Proxy → agentgateway (ingress) → kagent →
  agentgateway (egress) → origin. The console shows Grafana deep links per Runtime Agent
  (it holds no invocation records). Propagation through kagent's Substrate egress hop is
  unknown until its spike runs (`06` GAP-23); how correlation across it works is decided then. The proxy labels its telemetry with the Endpoint name and type and
  the requested mode.

*Revised:* kagent log export and agentgateway metrics scraping made explicit; trace-propagation
gap referenced. *Revised (2026-12-10):* the console is no longer on the invocation path
(ADR-006); the trace starts at the Inbound Auth Proxy. *Revised 2026-12-10 r2–r5:* the
agentgateway LLM hop is withdrawn (inference is runtime-managed again, ADR-003); Endpoint
labels added.

## ADR-010 Console identity

* Console authenticates users via OIDC (IdP configured in Helm). Role = admin if the
  user is in the configured admin group claim, else user. Group names configurable.

## ADR-011 Per-kind defaults are installation configuration (Helm values)

*New 2026-12-10 r6 (`00` §18.6; supersedes the fixed list of `00` §3).*

* The Helm values specify defaults for **each console kind** under `defaults.<kind>` (key =
  lowercase kind: `worker`, `prompt`, `model`, `connection`, `gitrepository`, `credential`,
  `endpoint`), including the permission flags `defaults.<kind>.permissions.{adminEdit,
  adminConnect, adminRelate}` and other create-time defaults (e.g. `defaults.endpoint.internal`
  / `.external`, `defaults.endpoint.webhook`). Full proposal: `05` §2.2.1; `04` §9.1 owns the
  schema. *(`defaults.model.effort`, `defaults.credential.rotation` / `.generation`: withdrawn
  2026-12-11 r7.)*
* **Shipped chart defaults:** `adminEdit: true` for Model, Connection, GitRepository,
  Credential and Endpoint; `false` for Worker and Prompt; `adminConnect` and `adminRelate`
  `false` everywhere. These are defaults, **not hard-coded rules**.
* **Admin-only creation is derived:** a kind can be created only by admin iff its configured
  `adminEdit` default is `true` (`05` DM-INV-07). An installer can let users create e.g.
  Endpoints or Credentials by changing the default. **Endpoint has no special case.**
* The console API (PolicyEngine) applies and enforces the configured defaults on create
  (users must create with them, DM-INV-10) and writes all flags explicitly, so changing the
  defaults later never changes existing objects; the console applies the same configuration
  when it reads out-of-band manifests from git (`05` DM-Q-23; accepted 2026-12-11 r7, A-43;
  *revised 2026-12-11 r7 (§19.5):* no in-cluster controller, ADR-002).
* The JSON Schema carries no per-kind permission defaults any more (`05` §2.2).

*Alternative considered:* hard-coded kind defaults in the schema (previous design). Rejected by
the product owner: installations differ in how much they let developers self-serve.

*Revised 2026-12-12 r8 (`00` §20.9):* `defaults.gitrepository` no longer carries a clone
directory; the clone root is an installation setting of its own (ADR-014).

*Revised 2026-12-12 r8 (`00` §20.1, §20.21; ADR-012):* objects carry only `adminEdit` and
`adminConnect`, so `defaults.<kind>.permissions` has only those two keys; `adminRelate` is a flag
on each relationship and has no per-kind default (a new relationship starts unlocked).

## ADR-012 Admin relate is a flag on each relationship, not on an object

*New 2026-12-12 r8 (`00` §20.1, §20.2, §20.17, §20.21; supersedes the object-level adminRelate
of `00` §3, §13.5, §14.6 and the adminRelate default of §18.6).*

* **Where it sits.** Every reference a containing object holds carries its own optional
  `adminRelate` flag, stored on the reference itself in the containing object's ConfigMap
  (`05` §2.2): each Worker prompt chain entry (Prompt reference or inline text) and each Worker
  reference to a Model, Connection, GitRepository or Endpoint; and the credential relationship
  of a Model, Endpoint (`credentialAdminRelate` beside the reference), Connection
  (`credential.adminRelate`) and GitRepository (`auth.adminRelate`). Object `permissions` keep
  only `adminEdit` and `adminConnect` (`02` FR-010, FR-017).
* **What it locks.** For a user, a locked relationship cannot be removed, retargeted or have its
  attributes changed (including inline prompt text); locked prompt chain entries can still be
  reordered with the others (`02` FR-018, FR-195). On a credential relationship the lock covers
  only which credential is used and how it is sent, never where it is sent (remote URL, origins
  and rules stay under the object's adminEdit) (`02` FR-193).
* **Enforcement.** The PolicyEngine compares the stored and submitted relationship sets of a
  user save: every locked relationship in the stored object must be present unchanged in the
  submission (position in the prompt chain may differ); no submitted relationship may set or
  clear `adminRelate`. Violations return `403 adminRelate` naming the relationship; setting or clearing the flag returns `403 flagsAdminOnly`
(`04` §4.2.2).
  Deleting an object while relationships exist is governed separately (`00` §20.3, `02` FR-037).
* **Why per relationship:** an admin wants to pin one mandatory prompt, Model or credential on
  an object while leaving the rest of it to the user; an object-level flag forced all-or-nothing.

*Alternative considered:* object-level adminRelate governing all contained lists (`00` §13.5,
r2–r7 design) — superseded by §20.1.

## ADR-014 GitRepository is a single-remote Connection with derived egress and a generated clone location

*New 2026-12-12 r8 (`00` §20.6–§20.12, §20.21).*

* **One remote, no egress editing.** A GitRepository stores only its remote URL (`https`, host
  + path, `.git` optional) and an optional `auth` (one credential + scheme). It has no
  `egress` block and no `cloneInstructions`. The Runtime Adapter derives its egress: the
  remote's origin with a single allow rule, path prefix = the URL path, methods GET and POST —
  the only methods of git smart HTTP (`02` FR-213, FR-214). Fetch and push share this egress;
  whether push works is decided by the token's scopes (§20.11), so there is no read-only
  variant.
* **Credential scheme.** `auth.scheme` is `bearer`, `basic` (+ `username`) or `header` (+
  `headerName`, `format`); the credential is injected on every request to the remote (ADR-003,
  ADR-005). The console computes no encoding (`02` FR-049); for `basic` the egress path must
  build `base64(username:token)` — unknown — spike required (`09` group B, `02` Q-59). No
  fallback is designed. *(2026-12-12 G1, SP-39: agentgateway builds it, `06` §3.5.)*
* **Clone location.** A Helm value (the **clone root**; prototype stand-in `GIT_CLONE_ROOT`,
  `/workspace/repos`) gives the directory inside the agent's sandbox; each GitRepository is
  cloned into `<clone root>/<console name>`. The console name is independent of the remote
  repository name (§20.10), so two GitRepositories whose remotes share a repository name get
  different directories.
* **Why derived rather than edited:** the methods and paths git needs are fixed by the protocol;
  letting admins edit them only allowed configurations that break git or that pretend to be
  read-only while the token decides.

*Alternatives considered:* (1) keep the GitRepository as a thin shell over an editable
Connection (r2–r7 design, `00` §14.3) — superseded by §20.6; (2) a per-object clone-directory
field — superseded by §20.9.

## ADR-015 MVP deployment: local kind behind a Cloudflare tunnel; DNS and TLS are platform prerequisites

*New 2026-12-12 r9 (`00` §21.1, §21.3–§21.5; supersedes the MVP line of `00` §7).*

* **Profile.** The MVP runs on a **local kind cluster**; the external side is reached only
  through a **Cloudflare tunnel** (`cloudflared` in the cluster, outbound-only) that forwards the
  console host and the external base-URL host to the external side Gateway `adc-edge`
  (`02` FR-143, `04` §9.3). The AWS profile (AWS API Gateway → agentgateway on an EC2 instance
  running kind, `04` §9.4) is **post-MVP** (A-34 post-MVP note).
* **External DNS.** external-dns (Gateway API HTTPRoute source, Cloudflare provider) publishes
  the external-side hostnames into the Cloudflare zone. Because the side is behind the tunnel,
  the record is a **CNAME to `<tunnel-id>.cfargotunnel.com`**, set through the external-dns
  target annotation, not the Gateway's address (`06` V-26, SP-29).
* **Internal DNS.** A second external-dns instance (HTTPRoute source, RFC 2136 provider)
  publishes the internal-side hostnames into an internal zone served by an in-cluster BIND9
  (TSIG-signed dynamic updates); CoreDNS forwards that zone to BIND9; MetalLB gives the Gateway
  Services addresses from kind's Docker network, which external-dns takes from the Gateway status
  (`04` §12 ASM-19–ASM-21, `06` V-36).
* **TLS.** Cloudflare's edge presents the public certificate for external hostnames. The
  internal side uses a wildcard Let's Encrypt certificate for the internal zone, issued by
  cert-manager with a DNS-01 challenge through Cloudflare (getting it is a spike task, `06`
  V-35); in-cluster HTTPS test origins use a cert-manager private CA (`04` ASM-22).
* **Why platform prerequisites, not console features:** the console only renders routes per
  (Endpoint, side) and the DNS annotations the Helm values ask for (`02` FR-176); everything
  above is installed and owned by the platform, and the console design stays provider-neutral
  (`00` §6). The Helm keys (`ingress.profile`, `inbound.<side>.dns`) are unchanged.

*Alternative considered:* AWS API Gateway in front of an EC2-hosted kind cluster for the MVP
(`00` §7, r2–r8 design) — moved to post-MVP by §21.1.

## ADR-016 The console hides kagent; kagent-specific code is confined to the reconciler

*New 2026-12-16 (`00` §32 and the owner's answer to Q1 on bead adc-dqr.6; promoted from the
retrospective draft ADR-475283c46e, `retrospective/2026-12-16-247.md`). **Status: Accepted by
the product owner 2026-12-16.** Supersedes the runtime-neutrality aim of ADR-002 and `02`
NFR-010 where they conflict.*

* **Why:** the prime goal of the console is to expose only the absolutely necessary abstractions
  to developers and to **hide kagent's complexity**. Developers do not care about Agents,
  Harnesses, AgentTemplates, ModelConfigs or EgressPolicies; those suit kagent experts. kagent
  also changes very fast, so code that depends on its exact objects must stay small. (kagent
  does the same with agent-substrate: a kagent session maps to a substrate Actor, and kagent
  users rarely need to know.)
* **Console objects, the API and the UI expose only console abstractions** (Worker, Prompt,
  Model, Connection, GitRepository, Endpoint, Credential, Runtime Agent). Where the console
  connects to a kagent Agent, the UI calls it a **Worker**. kagent's terms **session** and
  **task** are adopted, because the console has no abstraction of its own for them.
* **kagent is the only runtime** (`00` §32); it, agentgateway, ArgoCD and ESO are supplied by
  the platform, never bundled or built by the console.
* **Code that depends on kagent's exact objects and interfaces lives only in the component that
  reconciles console objects with the runtime objects.** Everything else processes console
  objects as console objects.
* **Secret store, ingress and DNS are not part of the kagent adapter.** They follow the
  "Backend contract points" shape of `04` §4.4 (one package per point, wired in
  `cmd/adc-console/compose.go`); moving them out of `pkg/runtime/kagent` is bead adc-eye.19
  (package layout to be agreed with the owner). Generated manifests stay byte-identical.

*Alternatives considered:* (a) keep full runtime neutrality — rejected: it forces made-up neutral
equivalents for a second runtime nobody plans; (c) rename console objects and fields to kagent
terms — rejected: a breaking change of the API and the GitOps repo that exposes exactly the
complexity the console exists to hide; leaving secret store, ingress and DNS in the kagent
adapter — rejected by the owner: a component called an adapter must not own other backends.

*Consequences:* kagent upgrades touch one small area; backend points can be documented and
swapped alone; every new kagent capability needs a deliberate console-side abstraction or a
decision that none is needed. `02` NFR-010, `08` AC-NEUT-02/03, `07` IT-API-08/IT-UI-15 and `05`
I-6 are restated accordingly (bead adc-eye.18).

## ADR-017 Releases are beads epics; the roadmap document is generated from them

*New 2026-12-16 (owner roadmap instructions of 2026-12-16; promoted from the retrospective draft
ADR-31b2800c2e, `retrospective/2026-12-16-247.md`). **Status: Accepted by the product owner
2026-12-16.** A project-process decision, recorded here because it binds every later
release.*

* **A release is a beads epic** labelled `release` and `v<version>`. A bead belongs to a release
  **only by being its child**; moving it is `bd update <id> --parent <epic>`.
* **Versions are positional:** inserting a release renumbers the later epics (title and `v0.N`
  label) and their check beads; each keeps its children. `util/roadmap-board/apply` does this
  from the owner's saved board.
* **Unscheduled work:** the Backlog epic (label `backlog`: decided, expected after 0.3),
  Possible future development (label `future`: undecided) and todo (label `todo`: utility and
  cleanup work, not tied to a release).
* **Idea stages are labels:** `stage:idea` → `stage:pending-feature` → `stage:researched` →
  `stage:refined`; `tentative` marks a tentative placement. Refining an idea may end in an
  inference-driven implementation in one release and a follow-up bead to implement it in code
  later.
* **Every release ends with a consistency-and-completeness check bead** (checklist in bead
  adc-0ob.1), run after all implementation and before tagging; tagging needs the owner's
  go-ahead.
* **`docs/roadmap.md` is generated** from the epics by `docs/tools/roadmap.sh` and never edited
  by hand. Only epics count as releases: bd copies an epic's labels to children created under
  it, so new children get `release`, `v0.N`, `backlog`, `future` and `todo` stripped.

*Alternatives considered:* a release label on every bead — rejected: two sources of truth that
can disagree, made worse by label inheritance; a hand-written roadmap document — rejected: it
drifts from the beads within hours; fixed version numbers per epic — rejected: the owner splits
releases and wants later content to keep its order.

*Consequences:* re-planning is one re-parent per bead and the board and generated document always
match the beads; text written before a renumbering may cite old version numbers (each
renumbered epic carries a dated note).
