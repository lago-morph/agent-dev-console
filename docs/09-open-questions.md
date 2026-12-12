# 09 — Open Questions, Spike Register and Risks (round 9)

Status: **Draft — pending product-owner review.** Rewritten in the round-7 consistency pass
(2026-12-11, after `00-inputs.md` §19 incl. §19.5); updated for the third round-7 answer set
(`00` §19.6): every group-A question of the previous version is answered or closed with a design
default (see "Closed in r7"); the one question that followed from the Q-50 answer (Q-58) is
answered by `00` §19.7. *Updated 2026-12-12 r8 (`00` §20):* SP-39 added (GitRepository Basic
scheme, `00` §20.12; `02` Q-59). *Updated 2026-12-12 r9 (`00` §21):* MVP spike set = 25 (SP-06,
SP-37, SP-38 deferred to post-MVP, `00` §21.7–§21.10); SP-24 run against Vault, SP-29 / SP-30 on
the dev cluster, SP-34 Anthropic only; V-35 recorded as an MVP setup task (no SP number).
*Updated 2026-12-12 G1 egress (adc-1g1):* results of SP-01, SP-02, SP-03, SP-19, SP-27, SP-39 and
the egress side of SP-13 entered in group B; owner questions A-54…A-58 added to group A; R-01,
R-02 updated.
*Updated 2026-12-12 G1 secrets (adc-ca2):* results of SP-07 (kagent and agentgateway parts; the
proxy part is still open), SP-15 and SP-24 entered in group B; owner questions A-59…A-62 added;
R-09 updated. *Updated 2026-12-12 G1 inbound (adc-7ri):* results of SP-05, SP-16, SP-29, SP-30,
SP-32, SP-35 and SP-36 entered in group B; owner questions A-49…A-53 and Q-60…Q-64 added.
*(2026-12-12 G1 consistency:)* group A now holds **19 open questions** (A-49…A-62, Q-60…Q-64);
`02` Q-65…Q-73 are the `02` rows of A-54…A-62; A-49…A-53 and Q-60…Q-64 have no `02` row.

This register is the single list of what is still open across `01`–`08`. It decides nothing and
proposes no design (`00` §19.1). Every row cites the **source IDs** of the other documents; the
first ID of a row is its **canonical ID**, further IDs that ask the same thing are **aliases**.
Groups: **A** open product-owner questions, **B** spike register, **C** risks. Former register
row IDs (A-nn, B-nn, C-nn of rounds 1–6) are listed as aliases or under "Closed in r7".

---

## A. Open product-owner questions

None open before the G1 spike results (2026-12-12); **19 open** since then (A-49…A-62, Q-60…Q-64; tables below).

(`02` Q-58 was answered by `00` §19.7; see "Closed in r7".) *(2026-12-12 r8:* the
question left open by `00` §20.12 — can agentgateway build a Basic header (base64 of
`username:token`) from a stored token? (`02` Q-59) — is a runtime unknown and is tracked as
spike **SP-39** in group B; the product owner decides only if the spike shows it cannot.)
*(2026-12-12 G1: SP-39 answered yes; `02` Q-59 is closed.)*

*(2026-12-12 G1, inbound spikes SP-05, SP-16, SP-29, SP-30, SP-32, SP-35, SP-36:)* the spikes
answered every runtime question of their topic; where a result leaves a choice, it is listed
below as an open owner question with the facts and the options the spike found — no option is
chosen here (`00` §19.1.2). IDs A-49…A-53 and Q-60…Q-64 are register IDs of this block (no `02`
row). Not questions: the agent card (SP-16 / SP-05 found that routed cards need the identity JWT
and get URLs from `X-Forwarded-Proto` + `Host`; A-39 already decided cards are not routed) and
the SP-32 remark on a webhook `202` p95 ≤ 2 s (`02` NFR-044 was withdrawn in r7, A-20).

| ID | Question | Facts (spike) | Options found by the spike | Affects |
|---|---|---|---|---|
| A-49 | Does the proxy keep **signing** the identity JWT, and is its **`iss`** a Helm value or fixed in code? | kagent does not verify the signature (`alg: none` accepted); `aud`, `kid`, `iat` ignored; the principal is `b64url("trusted-proxy:"+iss).b64url(sub)`, so changing `iss` hides all existing sessions and tasks of every Endpoint; `iss` must not be `https://idp.ate-system.svc` (SP-05). | (a) keep signing with `inbound.proxy.identityJwt.signingKey` (useful only if another consumer verifies) or (b) mint unsigned; `iss` (c) a Helm value (documented as never to be changed) or (d) a constant in code. | `04` §3.17, §9.1; `06` §6.4; IT-IDF-02 |
| A-50 | May callers ever send kagent's session-sharing header **`X-Share-Token`**, or does the proxy always strip it? | agentgateway's `a2a` backend forwards it unchanged; kagent answers a random token with `403`; valid-token semantics (sharing a session between principals) were not exercised (SP-05). | (a) always strip (written into the strip list of `04` §3.17 / `06` §6.4 step 5, pending this confirmation) or (b) pass it through for some Endpoint types. | FR-191; IT-PROXY-23, IT-IGW-11 |
| A-51 | What is the **webhook body limit** of the agentgateway policy, and are **`413`** (above the set limit) / **`503`** (default limit) acceptable answers? | No Endpoint payload limit exists (`00` §19.6), but the wrap buffers the whole body: without `buffer.request.maxBytes` the limit is ~2 MiB (2 096 695 B) and a larger body gets `503 internal error`; with `maxBytes: 16Mi` 10 MiB passed and 17 MiB got `413` (SP-35). | (a) set `maxBytes` to a chosen value (Helm value or constant) → `413` above it; (b) leave the default → ~2 MiB and `503`. | `06` §6.4; IT-IGW-05; IT-RAG-48 |
| A-52 | Are **non-UTF-8 webhook bodies** delivered lossily or losslessly? | `string(request.body)` replaces each invalid UTF-8 sequence with U+FFFD (NUL kept); kagent accepts the result; the original bytes cannot be recovered (SP-35). | (a) lossy as today; (b) lossless, e.g. `base64.encode(request.body)` when the body is not UTF-8 (a design addition). | `07` I-62; IT-IGW-05 |
| A-53 | What does a webhook sender receive when kagent answers with a **JSON-RPC error** (no task)? | kagent answers every JSON-RPC error with HTTP 200 (`-32600`, `-32700`, `-32004`, `-32602`); the guarded response expression passes status and body through (sender gets `200` + error body); the r7 expression turned it into `503 internal error` (SP-35, SP-32). | (a) pass through `200` + error body (current shape); (b) map to another status (e.g. a `5xx` or `4xx`) by an extra condition in the response transformation. | `06` §6.4; IT-IGW-06; `00` §19.6 Q-55 |
| Q-60 | Should a converted webhook's **`messageId` be derived from `webhook-id`** so that redeliveries are deduplicated? | kagent returns the existing task for a repeated `messageId` without a second run; today the policy uses `uuid()`, so a redelivery creates a new task (SP-32). A-21 / A-40 withdrew dedupe as not requested. | (a) keep `uuid()` (no dedupe, A-40 stands); (b) derive `messageId` from `webhook-id` (Standard Webhooks) / `X-GitHub-Delivery` (GitHub format). | `06` §6.4; A-40 |
| Q-61 | Should the proxy send an **SSE keep-alive comment** on idle streams? | Cloudflare resets an SSE stream silent for ~125 s (HTTP/2 stream reset, no clean end); streams with events more often pass; `adc-edge` alone cuts nothing; the proxy has `streaming.idleTimeout: 300s` (SP-30). | (a) no keep-alive (callers must expect resets of silent external streams); (b) a comment every ≤ 60 s (value to choose). | `04` §9.1, ASM-23, R-08; IT-PROXY-18 |
| Q-62 | How does the proxy treat **forwarding headers** (client address)? | The side Gateways add none and append no `X-Forwarded-For`; Cloudflare sets `CF-Connecting-IP` (a client-sent one → `403` error 1000), appends the real IP to `X-Forwarded-For`, overwrites `X-Forwarded-Proto`, drops `X-Real-IP`, passes `True-Client-IP` / `Forwarded` / `X-Forwarded-Host` unchanged (spoofable) (SP-30). | (a) pass everything as today; (b) strip / overwrite: trust only `CF-Connecting-IP` (or the last XFF hop) on the tunnel side and nothing on the internal side. | `04` §3.17 step 5; FR-191 |
| Q-63 | How are the generated side routes **admitted** by the side Gateways? | external-dns publishes only routes **Accepted** by the side Gateway; on the dev cluster `adc-edge` / `adc-internal` listeners allow `from: Same` (namespace `adc-system`), while the console namespace is the Helm release namespace (`06` I-06-34) (SP-29, SP-16). | (a) install the console in the Gateways' namespace (`adc-system`); (b) the platform's listeners admit the console namespace (`allowedRoutes` selector). | `06` §6.1–§6.2; `04` ASM-15; IT-EDGE-02 |
| Q-64 | Is an **orphan-TXT cleanup** (runbook or job) wanted, and should DNS state be shown after all? | After a provider refusal external-dns can leave an `extdns-<type>-<host>` ownership TXT that it never removes (reproduced; root cause on the dev cluster fixed); the console gets no DNS status from routes or the shared instances; external-dns `--events-emit` would put `RecordReady` / `RecordError` (type `Normal`) / `RecordDeleted` events on routes (SP-29). DNS display was withdrawn in r7 (A-28). | Cleanup: (a) none, (b) runbook step, (c) periodic job. DNS state: (d) stays withdrawn, (e) enable `--events-emit` on both shared instances and show events. | IT-FI-28; `06` §6.2 |


*Egress (2026-12-12 G1, bead adc-1g1; facts from `test/spikes/<sp-id>/RESULTS.md`).* No option is
pre-chosen (`00` §19.1.2).

| ID | Aliases | Question | Facts found | Options the spikes found |
|---|---|---|---|---|
| A-54 | `02` Q-65; SP-01, SP-19, SP-39 | What happens when an egress route exists without its access policy, or its credential Secret is missing? | A deleted / not yet created `<c>-<o>-access` policy **fails open**: the route answers requests without any gateway key (SP-01 C11). A missing `adc-gwkeys-<c>` Secret fails closed (401). A missing credential Secret or key **does not block** the request: it is forwarded with an empty credential — `Authorization: Bearer ` (header), `?<name>=` (query), `Basic base64("<username>:")` (Basic) — and the policy shows only `Accepted`, reason `PartiallyValid` (SP-01 row 13, SP-19 §5, SP-39 case E). The console does not read cluster status (A-28). | (a) accept and rely on the access policy, route and Secrets being applied together from git; (b) a Gateway-level default policy on `adc-egress` that denies requests without a valid key; (c) console withholds a route (or adds a deny policy) until its Secret exists. |
| A-55 | `02` Q-66; SP-03, SP-27; `04` T-05 | Is egress that bypasses `adc-egress` acceptable for the MVP threat model? | (1) Tool code in the agent can call the Model origin; Substrate injects the Worker's real `x-api-key` over any value sent (the key is never visible). (2) `https://api.anthropic.com:443` is always reachable for every Anthropic Model, even when `baseUrl` points elsewhere. (3) Default-template MCP origins (`RemoteMCPServer`) are reachable by any agent code, through Substrate's egress, not `adc-egress` (no per-Connection authorization or gateway logging). kagent v1.1.0-beta1 has no setting to turn (1) or (2) off. | (a) accept and record in `04` T-05; (b) require platform MCP servers to be reached through `adc-egress` routes with a gateway token (not tested); for (1)/(2) no option was found in kagent. |
| A-56 | `02` Q-67; SP-19; `06` GAP-13 | Is `in: query` offered for Connection credentials? | It can be expressed (`backend.auth.location.queryParameter`). No prefix exists for query, so only `format: "{{value}}"` maps. The value is form-urlencoded and trimmed; same-name client parameters are replaced, the credential is appended last. With a query location the gateway **re-serialises the whole client query** (`%20` → `+`, `d` → `d=`, `&&` dropped, invalid UTF-8 → U+FFFD); header bindings pass it byte for byte. Whether traces record the injected value: `06` V-41. | (a) offer it, with `format` limited to `{{value}}` and the re-encoding documented as a limitation; (b) do not offer `in: query` in the MVP. |
| A-57 | `02` Q-68; SP-27; `06` GAP-28 | What does the Helm chart do with git or S3 skill / plugin sources in `runtime.kagent.defaultTemplate.spec`? | OCI (digest-pinned) skills work; git and S3 sources never work in kagent v1.1.0-beta1 (fetched during golden preparation, which has no egress to them); the Agent stays not Ready (`ActorTemplateRetrying`) and the cause shows only in the runtime log. | (a) the chart rejects git/S3 sources at render time; (b) document "OCI only" and do not check. |
| A-58 | `02` Q-69; SP-13; `06` GAP-25 | Must egress telemetry name the calling Runtime Agent? | Gateway, route (`<c>-<o>`), route rule, path, status and error class are on spans and access logs by default; the agent is not: the `adc-gwkeys-<c>` entry name is dropped by agentgateway. Attribution needs each key value written as JSON `{"key": "<token>", "metadata": {"agent": "<a>"}}` (ESO template) plus a CEL attribute `apiKey.agent` in the Gateway's tracing / access-log policy (both worked in SP-13). Nothing in `07` / `08` is blocked on it. | (a) required — change the `06` §2.4 key value format and the tracing policy; (b) not required — Connection, origin and rule attribution only. |

*(2026-12-12 G1, SP-07, SP-15, SP-24 — secrets.)* The spikes answered "only partly" on how a
changed Credential value reaches Vault and its consumers. Open for the product owner; no
fallback is designed (`00` §19.1.2). Facts: `test/spikes/sp-07/RESULTS.md`,
`test/spikes/sp-15/RESULTS.md`, `test/spikes/sp-24/RESULTS.md` (ESO 2.15.0, Vault 2.2.2).

| ID | Aliases | Question | Facts found | Options the spikes found | Waiting on it |
|---|---|---|---|---|---|
| A-59 | `02` Q-70; SP-15, SP-24 | How does a changed Credential value reach a store outside Kubernetes (Vault)? | ESO does not watch the value Secret `adc-push-<cred-id>`: a changed value is pushed only when the PushSecret is created or its manifest (labels, annotations, spec) changes — then within 0.3–0.4 s — or at its `refreshInterval` (default 1 h). Today's design commits the PushSecret only on create, so Vault (and every consumer) keeps the old value for up to 1 h. A refresh with an unchanged value only reads (2 Vault reads per PushSecret per interval); a changed value is written as a new KV version. A finite refresh also restores values changed in Vault out of band (drift); with 1 h it does not. | (a) the `write-value` commit also changes the PushSecret manifest (e.g. annotation `force-sync: "<valueVersion>"`, like the ExternalSecrets) — this also clears a sticky `SourceDeleted` (A-62); (b) a short `refreshInterval` on every generated PushSecret (also repairs drift — is that wanted?); (c) both. | `02` UC-14 step 2, FR-044 (store outside Kubernetes); `04` §3.5, §5.9; `06` §3.1.1 "Write"; `07` IT-SW-04 / IT-ESO-02 (update part); `08` AC-CRED-07, -08, AC-PERM-24 |
| A-60 | `02` Q-71; SP-15 | In which order must the push to Vault and the consumers' re-read happen on a value change? | If a consumer ExternalSecret re-reads (its `force-sync` bump) before the PushSecret has pushed, it keeps the **old** value until its next bump or its 1 h refresh. PushSecret first gave the new value in every trial, but the two ESO controllers are independent and one ArgoCD sync does not order them. Applies only to a store outside Kubernetes, once A-59 is answered. | ArgoCD sync waves (PushSecret before the ExternalSecrets, relying on ArgoCD's health for the PushSecret); a short `refreshInterval` on the ExternalSecrets; accept up to 1 h of stale consumers. | as A-59 |
| A-61 | `02` Q-72; SP-07; R-09 | Is it acceptable that running conversations keep using the old value for up to about 5 minutes after a model key or gateway token changes? | Nothing restarts and no kagent object changes. agentgateway (`backend.auth`, `apiKeyAuthentication`) uses a changed Secret in about 1 s. kagent (Substrate egress gateway) resolves a credential once per A2A context (actor session) and caches it for about 5 min: new contexts use the new value about 4–10 s after the Secret changes, running contexts after up to about 5 min (kagent documents "up to five minutes"). If the old model key is revoked at once, running conversations fail for up to about 5 min. Whether the cache is configurable was not found. | accept; keep the old key valid for at least 5 min after a change (an operator practice, nothing in the console); for gateway tokens, rotation with overlap (gateway-token rotation is withdrawn r7, `06` §2.4 item 5; value overlap was rejected, A-15). | `02` FR-044; `04` R-09; `08` AC-CRED-08 |
| A-62 | `02` Q-73; SP-24 | Is it acceptable that deleting the value Secret alone deletes the Vault entry? | If `adc-push-<cred-id>` is deleted (by anyone allowed to delete Secrets in the console namespace) while its PushSecret stays, ESO deletes the Vault entry (data and metadata) at the next reconcile — the 1 h refresh or any PushSecret change — and sets `Ready=False`, reason `SourceDeleted`. Re-creating the Secret is not pushed until the PushSecret's manifest changes (sticky). | accept as is; not accept (then a design change is needed; none is designed). | `06` §3.1.1 "Delete"; `05` DM-INV-24 |

---

## B. Spike register

One row per spike. The canonical spike IDs are those of `07` §6; `04` §10.3 uses the same SP IDs
(checked in this pass: SP-01/02, SP-05, SP-15/24, SP-32, SP-35, SP-38 — SP-38 is post-MVP since
r9); `06` GAP-/V- items and the former register rows (B-nn) are aliases. No spike has a pre-chosen
fallback: the decisions listed wait for its result. Abbreviations in the last column: tests of
`07`, ACs of `08`. *(2026-12-12 r9, `00` §21.6, §21.10, §21.11:)* spikes run on T3 or, where
they need the real edge, DNS, TLS or Vault, on the **dev cluster** `agent-dev-console-dev` (kind
on the owner's host, Cloudflare tunnel, Vault, BIND9, MetalLB, Calico; `00` §21.6), with the
resources of `00` §21.11. Rows marked **post-MVP** are not run for the MVP.

| ID | Aliases | What must be found out | Questions / decisions waiting on it | Items blocked on it |
|---|---|---|---|---|
| SP-01 | GAP-07, V-4; B-06 | Whether agentgateway `apiKeyAuthentication` per HTTPRoute authenticates per-agent gateway keys, and which Secret layout it accepts. **Result 2026-12-12 (G1):** yes, as `06` §2.4 — one Secret per Connection, one entry per agent, header `X-ADC-Gateway-Token` without prefix; 401 for any other key; changes live in ≈ 0.3 s; missing Secret fails closed, missing policy fails open (A-54). [`test/spikes/sp-01/RESULTS.md`](../test/spikes/sp-01/RESULTS.md) | `04` D-Q-03; how Worker isolation on egress is achieved if it does not (R-01). | FR-106; IT-EGW-06, -07; AC-EGRESS-07 |
| SP-02 | GAP-07, V-3; B-07 | What kagent EgressPolicy does with the placeholder header `X-ADC-Gateway-Token` (with, without, wrong value). **Result 2026-12-12 (G1):** any value is replaced by the agent's token, a missing header is not added (→ 401); the agent cannot see, choose or bypass the token; non-granted hosts do not resolve, IP literals / other spellings → 403. [`test/spikes/sp-02/RESULTS.md`](../test/spikes/sp-02/RESULTS.md) | `04` D-Q-03; generated prompt-section text; R-01, R-02. | FR-106; IT-EGW-15; AC-EGRESS-07 |
| SP-03 | GAP-17, V-13; B-14 | Whether a Runtime Agent with `egressPolicyRefs` still reaches its Model's API endpoint. **Result 2026-12-12 (G1):** yes — the Model origin is in kagent's base set, EgressPolicy grants are a union on top; the console adds nothing. Raised A-55 (model origin usable by tool code; `api.anthropic.com` always reachable). [`test/spikes/sp-03/RESULTS.md`](../test/spikes/sp-03/RESULTS.md) | How inference egress is allowed for Workers with Connections (FR-053, FR-058, A-30). | FR-053; IT-EGW-17; AC-MODEL-07 |
| SP-05 | GAP-18, V-9, V-10; B-04 | Which header and JWT claims kagent `trusted-proxy` mode accepts through agentgateway's `a2a` backend; kagent A2A Service name/port. | **Result (2026-12-12 G1, done):** kagent accepts exactly one `Authorization: Bearer <JWT>` through the `a2a` backend (which strips nothing); signature not verified; `sub` required, `exp` enforced, `iss` part of the principal; tasks private per principal; R-03 confirmed; open: A-49, A-50. [`test/spikes/sp-05/RESULTS.md`](../test/spikes/sp-05/RESULTS.md). `inbound.proxy.identityHeader` and forwarded claims (`04` §10.3); R-03. | IT-IDF-02, IT-PROXY-23, IT-IGW-11 (identity part) — *unblocked 2026-12-12 G1* |
| SP-06 — **post-MVP** (deferred 2026-12-12 r9, `00` §21.9) | GAP-19; B-23 | Whether agentgateway `backend.auth.aws` signs with a per-Connection credential. | Whether SigV4 Connections are offered, and their binding fields (post-MVP). | IT-EGW-09 (SigV4 variant, post-MVP), IT-CC-12 (post-MVP) |
| SP-07 | GAP-20; B-10 | Whether kagent, agentgateway and the proxy use a changed Secret value without restart. **Result (2026-12-12 G1, [`test/spikes/sp-07/RESULTS.md`](../test/spikes/sp-07/RESULTS.md); kagent and agentgateway parts):** yes, no restart and nothing besides the ESO `force-sync` bump; ESO updates the Secret in under 1 s, agentgateway uses it in about 1 s, kagent in about 4–10 s for new A2A contexts and up to about 5 min for running ones (per-session credential cache of the Substrate egress gateway). The proxy part is still open (bead adc-6qj.29). Open for the owner: A-61. | FR-044 (anything needed after a value write); R-09. | FR-044; IT-EGW-10, IT-ESO-05, IT-PROXY-11 (value part), IT-PROXY-41, IT-CTRL-17; AC-CRED-07, -08, AC-PERM-24 *(2026-12-12 G1 consistency: IT-EGW-10, IT-ESO-05 written; IT-PROXY-11 (value part), IT-PROXY-41, IT-CTRL-17 still wait for the proxy part; AC-CRED-07, -08, AC-PERM-24 now wait for owner decisions A-59, A-60 (AC-CRED-08 also A-61), not for this spike)* |
| SP-11 | GAP-23; B-11 | Whether one trace id survives side ingress → proxy → `adc-ingress` → kagent → egress → origin. | How correlation across the egress hop is achieved (NFR-020, `00` §8). | IT-TEL-05, -06 |
| SP-12 | GAP-24; B-25 | Which attribute carries the agent name on kagent spans/logs. | Correlation attribute (GAP-24). | — |
| SP-13 | GAP-25; B-26 | agentgateway tracing / access-log attribute names (route, rule `sectionName`, status). **Result 2026-12-12 (G1, egress side):** `gateway`, `listener`, `route`, `route_rule`, `endpoint`, status, `error.type`/`reason`, `url.path` on spans and access log; no agent identity by default (A-58). Inbound side not run. [`test/spikes/sp-13/RESULTS.md`](../test/spikes/sp-13/RESULTS.md) | Attribution of egress telemetry to a Connection (GAP-25). | — |
| SP-15 | V-1, `06` I-06-8; B-15 | ESO fields used by the generated manifests and the key mapping for a Kubernetes-backed store. **Result (2026-12-12 G1, [`test/spikes/sp-15/RESULTS.md`](../test/spikes/sp-15/RESULTS.md)):** every generated ExternalSecret / PushSecret shape is valid ESO 2.15 (`v1`; PushSecret `v1alpha1`); `remoteRef.property` is required; `force-sync` re-reads in under 1 s (any metadata change does); Kubernetes-backed store: `remoteRef.key` = `adc-push-<cred-id>`, `property: value` (the `adc/credentials/<id>` key fails); not needed for the MVP (Vault keeps `adc/credentials/<id>`). A changed value Secret is not pushed until the PushSecret changes. Open for the owner: A-59, A-60. | PushSecret / ExternalSecret field shapes (D-Q-48 answered: value in a Kubernetes Secret, PushSecret manifest in git); `04` I-12; `06` I-06-8. | goldens with ExternalSecrets |
| SP-16 | V-2, V-10; B-20 | Service names/ports of the egress Gateway, `adc-ingress` and the kagent A2A Service; ReferenceGrant needs for inbound routes. | **Result (2026-12-12 G1, done):** Service = Gateway name in its namespace, port `listener-<port>`; default type LoadBalancer → chart renders a ClusterIP `AgentgatewayParameters`; `kagent-controller.kagent.svc.cluster.local:8083`; no ReferenceGrant on the inbound path (cross-namespace `backendRefs` would need kind-specific grants). [`test/spikes/sp-16/RESULTS.md`](../test/spikes/sp-16/RESULTS.md). Default `runtime.egressGateway.baseUrl`, proxy upstream URL, `runtime.kagent.a2aHost`. | goldens — *unblocked 2026-12-12 G1* |
| SP-17 | V-11; B-22 | Effect of Agent delete/recreate on Sessions and running tasks. | Delete-confirmation text (UI-15). | UC-13 (2a) |
| SP-18 | GAP-26, V-15; B-17 | Whether editing an included prompt-library ConfigMap reaches the running agent. | Whether the adapter must do anything on Prompt edits (FR-066). | FR-066; IT-RAG-26; AC-PROMPT-04 |
| SP-19 | GAP-13, V-7; B-27 | The query-parameter credential-injection field of agentgateway `backend.auth`. **Result 2026-12-12 (G1):** `backend.auth.location.queryParameter.name`; no prefix; value form-urlencoded; whole client query re-serialised; missing Secret → empty value forwarded. Raised A-56, A-54. [`test/spikes/sp-19/RESULTS.md`](../test/spikes/sp-19/RESULTS.md) | Whether `in: query` bindings are offered (GAP-13). | IT-RA-07 (query), IT-EGW-09 (query) |
| SP-21 | GAP-27 (resolved), V-28; B-08 | Whether this project's harness image runs as UID 65532 with the installed kagent and lets agents use `curl` / `git` as generated. | None (confirms the image, `00` §15.5); R-23. | IT-HIMG-01…04 |
| SP-23 | GAP-30, V-19; B-03 | Whether inbound A2A 1.0 through side ingress → proxy → `adc-ingress` → kagent streams SSE unbuffered and passes the identity header. | Whether sync-streaming works end to end per side (GAP-30). | IT-PROXY-18 (T3) |
| SP-24 | GAP-29, V-1, V-23 (r9: `deletionPolicy: Delete`; edge cases only); B-09 | PushSecret create/update of a console-managed value in a store outside Kubernetes, and how deletion behaves. *Revised 2026-12-12 r9 (`00` §21.2, §21.10):* run against Vault (KV v2) in the kind cluster (`07` T3 variant V) with one PushSecret and one Vault path per Credential; deletion is by `deletionPolicy: Delete` (documented by ESO); remaining checks: the value Secret deleted first, finalizers, removing one `spec.data` entry, KV v2 soft delete vs. metadata delete, status conditions. **Result (2026-12-12 G1, [`test/spikes/sp-24/RESULTS.md`](../test/spikes/sp-24/RESULTS.md)):** create works (`Ready=True`, reason `Synced`, about 2 s); deleting the PushSecret removes the whole KV v2 entry (data and metadata, all versions) in under 1 s in every deletion order, and is retried until Vault is reachable (finalizer); the status is one `Ready` condition (`Synced` / `Errored` / `SourceDeleted`, generic messages). A value **update** is not pushed until the PushSecret changes (up to 1 h with the default refresh). Open for the owner: A-59, A-62. | PushSecret field shapes for remote stores (D-Q-48 answered); FR-045 / FR-240 / DM-INV-24 for remote stores; `04` §3.5, §5.9; R-15. | IT-SW-04, -06, -13, IT-ESO-01 (variant V), IT-ESO-02, -08, IT-API-14, IT-FI-09; AC-DEL-05 *(2026-12-12 G1 consistency: all written / no longer pending; the value-update part of IT-SW-04 and IT-ESO-02 waits for owner decision A-59)* |
| SP-27 | GAP-28; B-18 | Whether default-template Skills / MCP tools that need egress reach their targets for Workers with Connections. **Result 2026-12-12 (G1):** MCP tools and OCI skills work with and without Connections; git/S3 sources never work; plugin `mcp.json` servers not allow-listed; MCP origins open to any agent code. Raised A-55, A-57. [`test/spikes/sp-27/RESULTS.md`](../test/spikes/sp-27/RESULTS.md) | GAP-28. | IT-RAG-34 (T3 part) |
| SP-29 | GAP-33, V-26, V-36 *(r9)*; B-12 | Whether external-dns (HTTPRoute source) publishes one record per side hostname and removes it with the last route. *Extended 2026-12-12 r9 (`00` §21.3, §21.4):* on the dev cluster, the external side's Cloudflare record is a CNAME to the tunnel (where the target annotation sits; proxied or not), and the internal side's record reaches BIND9 by TSIG-signed RFC 2136 update with the MetalLB address and resolves from a pod through the CoreDNS forward (V-36). | **Result (2026-12-12 G1, done):** one record + TXT per side hostname (~7 s BIND, ~9 s Cloudflare), kept while a route remains, removed ~7–9.5 s after the last; routes need only `spec.hostnames` — the CNAME target comes only from the Gateway annotation (platform); only Accepted routes are published; no DNS status for the console; orphan TXT after a provider refusal; open: Q-63, Q-64. [`test/spikes/sp-29/RESULTS.md`](../test/spikes/sp-29/RESULTS.md). FR-176 DNS mechanism; `inbound.<side>.dns` shape (`04` D-Q-34); R-22. | IT-RA-25, IT-RAG-42, IT-EDGE-02, -03, IT-FI-28 — *unblocked 2026-12-12 G1* |
| SP-30 | GAP-30, GAP-33, V-27; B-13 | Whether side Gateways and the Cloudflare tunnel (on the dev cluster) preserve path and query and do not buffer SSE, and whether a long `sync` call or an idle SSE stream is cut by the Cloudflare response timeout (`04` ASM-23). *Revised 2026-12-12 r9 (`00` §21.1, §21.10):* the AWS API Gateway part is dropped (post-MVP). | **Result (2026-12-12 G1, done):** path and query byte for byte, SSE unbuffered through `adc-edge`, `adc-internal` and the tunnel; limits: Cloudflare `400` on raw non-ASCII URL bytes, agentgateway HTTP/2 `431` above ~16 KiB; Cloudflare timeout **~125 s** (`524` sync, silent SSE reset); open: Q-61, Q-62. [`test/spikes/sp-30/RESULTS.md`](../test/spikes/sp-30/RESULTS.md). Usability of external sync-streaming (`04` D-Q-15; A-34 post-MVP note, now covering the whole AWS profile); R-08, R-22. | IT-EDGE-06 — *unblocked 2026-12-12 G1*; IT-PROXY-18 (T3) now waits for SP-23 only |
| SP-31 | V-24; B-02 | Whether the path remainder and query reach agentgateway byte for byte through side ingress and proxy, and what kagent receives. | Confirms FR-187 (`00` §18.3). | FR-187; IT-PROXY-17, -46 (T3), IT-EDGE-01; AC-ENDPOINT-15, -31 (kagent receipt) *(2026-12-12 G1 consistency: IT-IGW-01, IT-IPG-01, IT-RAG-47 are written from SP-36 and no longer blocked)* |
| SP-32 | GAP-35, V-25; B-01 | Whether kagent returns immediately for `SendMessage` + `returnImmediately: true`, returns the result for plain `SendMessage`, streams for `SendStreamingMessage`; what a webhook sender receives. | **Result (2026-12-12 G1, done):** kagent 1.1.0-beta1 honours all three forms; `returnImmediately` → `SUBMITTED` task (`result.task.id`) after the runtime's accept (≈1 s quiet, 2–3 s loaded); plain → terminal task; streaming → unbuffered SSE; every JSON-RPC outcome HTTP 200, never `202`; same `messageId` → same task; Q-41 confirmed, R-19 closed; open: Q-60; still unexercised: `06` V-37. [`test/spikes/sp-32/RESULTS.md`](../test/spikes/sp-32/RESULTS.md). All webhook-response decisions waiting since A-40 (status codes are design-owned, `00` §19.6 Q-55); confirmation of `00` §17 (Q-41); R-19. | FR-180, FR-186; IT-PROXY-19, IT-IGW-02…06, -08, -09, IT-IPG-02…04, IT-RAG-48; AC-ENDPOINT-13, -14, -34, AC-INVOKE-15…17, AC-NFR-10 — *unblocked 2026-12-12 G1* |
| SP-34 | V-31 (CRD side); B-33 | *(Narrowed 2026-12-12 r9, `00` §21.10: Anthropic provider fields and `models.commonFields` only.)* Whether every shipped `models.providers.<p>.fields[]` entry exists in the installed ModelConfig CRD with the same type and values. | FR-056 shipped field set incl. the common ModelConfig fields (`00` §19.6 Q-53). | IT-MCAT-06 |
| SP-35 | GAP-38, V-32; B-31 | Whether an agentgateway policy can wrap any webhook body (incl. A2A bodies, A-41) into a new A2A 1.0 `SendMessage`, how non-POST is answered, and what is returned to the sender. | **Result (2026-12-12 G1, done):** yes, in agentgateway (R-24 does not occur), with four corrections to the `06` §6.4 shape (one transformation per rule — the webhook policy sets `:path` and is not a rewrite target; transformation guarded by `request.method == 'POST'`; `directResponse` header values as CEL literals; `request.headers.join()`); `202 {"taskId": result.task.id}`; `405` with `Allow: POST`; non-UTF-8 lossy; whole body buffered (~2 MiB → `503` by default, `413` above `maxBytes`); open: A-51, A-52, A-53. [`test/spikes/sp-35/RESULTS.md`](../test/spikes/sp-35/RESULTS.md). Where the wrap runs (`06` I-06-26, `04` D-Q-30); the `202` body and task-id source (`07` I-59); non-UTF-8 bodies (`07` I-62); `405` (`06` I-06-29); whether agentgateway buffers bodies above 2 MiB now that no payload limit exists (`06` V-32, `00` §19.6); R-24. | FR-088; IT-IPG-02…04, -08, IT-IGW-03…06, -08, -09, IT-RAG-48, IT-RA-30 (webhook part), IT-FI-32 (stays withdrawn); AC-ENDPOINT-10, -36, -37 — *unblocked 2026-12-12 G1* |
| SP-36 | V-30; B-32 | Whether the `:path` transformation of `<a>-inbound-rewrite` replaces path **and** query on the `a2a` backend, and its order relative to `URLRewrite`. | **Result (2026-12-12 G1, done):** yes: the `:path` set replaces path and query, runs **before** the route's `URLRewrite` (agentgateway v1.8.1 behaviour, kept as a regression test), works with the `a2a` backend and with one policy carrying several `targetRefs` (removal effective in ~1 s); R-26 does not occur. [`test/spikes/sp-36/RESULTS.md`](../test/spikes/sp-36/RESULTS.md). How the query is kept from kagent if it does not (V-30); R-26. | FR-088, FR-187; IT-IPG-01, IT-IGW-01, IT-RAG-47, IT-RA-30 (rewrite part), IT-PROXY-17, -46 (T3); AC-ENDPOINT-15, -31, AC-INVOKE-15, -17 — *unblocked 2026-12-12 G1* (the kagent half of IT-PROXY-17/-46, IT-EDGE-01 and AC-ENDPOINT-15, -31 stays with SP-31) |
| SP-37 — **post-MVP** (deferred 2026-12-12 r9, `00` §21.8) | V-31; B-34 | Which `openAI.*` fields (incl. `reasoningEffort`, `apiFormat`) reach the provider and under which wire name. | FR-054 for OpenAI (post-MVP). | IT-RAG-51 (post-MVP) |
| SP-38 — **post-MVP** (deferred 2026-12-12 r9, `00` §21.7) | GAP-39, V-33 | How kagent authenticates to Bedrock (`apiKeySecret` vs AWS credentials) and whether a custom endpoint URL can be set for `BedrockConfig`. | The Bedrock mapping in ModelSync (`04` §10.3) — Bedrock fields are shown, provider-required fields get values-file defaults (`00` §19.6 Q-52). | IT-RA-05 (Bedrock part, post-MVP), IT-RAG-57 (post-MVP) |
| SP-39 | `02` Q-59; GAP-40, V-34 *(new 2026-12-12 r8, `00` §20.12)* | Whether agentgateway can build `Authorization: Basic base64(<username>:<token>)` from a stored token (Secret value) and the GitRepository's username. **Result 2026-12-12 (G1):** yes — `backend.auth` into a temporary header + backend-phase `transformation` with `base64.encode` (`06` §3.5); `02` Q-59 closed. Doc fix: one route rule per method (`ReplacePrefixMatch` needs exactly one match). Missing Secret → empty password (A-54); real git end to end: `06` V-40. [`test/spikes/sp-39/RESULTS.md`](../test/spikes/sp-39/RESULTS.md) | The `auth.scheme: basic` mapping of a GitRepository (`06` §3.5; `04` §10.3); what happens to the Basic scheme if it cannot (product owner; the console computes no encodings, `05` DM-Q-24). | FR-217; IT-EGW-18 (Basic part), IT-RAG-12 (Basic part); AC-GITREPO-09, -10, -13, -15 |

**28 spikes** (SP-39 added 2026-12-12 r8); **25 for the MVP** (*2026-12-12 r9, `00` §21.10*):
all rows except the **post-MVP** spikes SP-06 (`00` §21.9), SP-37 (§21.8) and SP-38 (§21.7),
which are deferred, not withdrawn. **MVP setup task without an SP number** (*r9*, `00` §21.5):
V-35 — obtaining the wildcard Let's Encrypt certificate for the internal zone by DNS-01 through
Cloudflare on the dev cluster (`06` V-35, `04` ASM-22); it blocks no test row. Not spikes (no investigation planned): GAP-01 (Anthropic thinking/effort fields —
external dependency on the product owner's upstream kagent PR; former B-36); GAP-31 (kro /
Crossplane backends — post-MVP; SP-25 withdrawn); known runtime limitations of `06` §10 (GAP-03,
GAP-04, GAP-06, GAP-09, GAP-10, GAP-11, GAP-12, GAP-14, GAP-32); platform assumptions of `04` §12
(ASM-07, ASM-08, ASM-14…ASM-17), `07` §9 and `08` §11 (former B-30).

---

## C. Risks

Canonical risk IDs are `04` §10.2 (mitigations there).

| ID | Aliases | Risk | Related |
|---|---|---|---|
| R-01 | C-05 | Per-agent gateway authorization cannot be expressed as designed (weaker isolation between Workers). *(2026-12-12 G1: did not materialise, SP-01/SP-02; residual A-54.)* | SP-01, SP-02 |
| R-02 | C-02 | Agents do not reliably send the placeholder header / path-prefixed URLs. *(2026-12-12 G1, SP-02: reduced to a missing header → 401; any value works.)* | SP-02 |
| R-03 | C-06 | kagent trusted-proxy trusts unverified JWTs; anything bypassing the proxy can impersonate. | SP-05 — *confirmed by test 2026-12-12 G1* (forged unsigned JWT accepted by kagent directly) |
| R-04 | C-16 | GitOps latency; the console shows no runtime status (A-28). | — |
| R-05 | C-04 | kagent API churn (alpha). | — |
| R-06 | C-03 | Prompt injection via webhook payloads or fetched content. | — |
| R-08 | C-15 | API Gateway timeouts break streaming / long sync calls on the external side. *(r9, `00` §21.1:* AWS API Gateway is post-MVP; for the MVP the risk is the Cloudflare tunnel's response timeout, `04` ASM-23.) | SP-30; A-34 — *2026-12-12 G1: Cloudflare timeout measured ~125 s; external sync calls > ~2 min get `524`, silent SSE streams are reset; Q-61* |
| R-09 | C-17 | Changed Secret values not picked up without restart. *(2026-12-12 G1, SP-07: restated — picked up without restart; running kagent conversations use the old value for up to about 5 min, A-61.)* | SP-07 (done); A-61 |
| R-10 | C-21 | Single-replica console (setup downtime only). | — |
| R-13 | C-14 | A malformed console object reaches git through a direct commit. | — |
| R-14 | C-07 | The Inbound Auth Proxy is on the path of every Endpoint call. | — |
| R-15 | C-13 | PushSecret write/delete semantics for a store outside Kubernetes unverified. *(2026-12-12 G1, SP-15, SP-24: create and delete verified on Vault; a value update is not pushed as designed — up to 1 h stale, A-59, A-60; deleting the value Secret alone deletes the entry, A-62.)* | SP-15, SP-24 (done); A-59, A-60, A-62 |
| R-17 | C-20 | A default-AgentTemplate change reaches every Worker once its manifests are regenerated. | `02` FR-139 (Q-56 design default) |
| R-19 | C-08 | kagent `returnImmediately` / request-form behaviour unknown. | SP-32 — **closed 2026-12-12 G1** |
| R-21 | C-10 | `open` Endpoints on the external side invite abuse. | — |
| R-22 | C-11 | Side ingress / DNS mechanics unverified. | SP-29, SP-30 — **retired 2026-12-12 G1** (residual orphan TXT: Q-64) |
| R-23 | C-12 | Own harness image must be rebuilt for every kagent release. | SP-21 |
| R-24 | C-22 | The webhook body wrap cannot be generated in agentgateway as assumed. | SP-35 — **does not occur (2026-12-12 G1)** |
| R-25 | C-23 | Helm `models.providers` lists a model id or field value a provider rejects. | SP-34 and the smoke test per listed model (MVP, Anthropic); SP-37 (post-MVP, deferred r9) |
| R-26 | C-24 | The `:path` transformation does not drop the query on the `a2a` backend. | SP-36 — **does not occur (2026-12-12 G1)** |
| R-27 | — | With one console namespace, the proxy's Secret read access covers every Secret in it (noted by the product owner as not an MVP concern, `00` §19.6). | — |

Former C-18 (prompt-edit propagation) is tracked as SP-18 (no `04` R-ID).

---

## Closed in r7

IDs only; reasons are in the source documents.

* **Register rows answered by `00` §19.3 / §19.5:** A-15, A-16, A-17, A-18, A-19, A-20, A-21,
  A-22, A-23, A-24, A-25, A-26, A-27, A-28, A-29, A-30, A-31, A-32, A-33, A-34 (post-MVP note),
  A-35, A-36, A-37, A-39, A-40, A-41, A-42, A-43, A-44, A-45 (superseded by §19.4), A-46, A-47.
  Earlier: A-01…A-13 (accepted r6), A-14 (moot r6).
* **Removed from the register (design-level, not product-owner questions; proposals stay in their
  documents):** A-38, A-48 (`04` D-Q-01, D-Q-02, D-Q-27, D-Q-41; `05` DM-Q-8).
* **`02`:** Q-1, Q-3, Q-5, Q-7, Q-8, Q-9, Q-10, Q-12, Q-13, Q-15, Q-16, Q-18, Q-19, Q-20, Q-21,
  Q-22, Q-23, Q-27, Q-30, Q-33, Q-36, Q-37, Q-42, Q-44, Q-45.
* **`05`:** DM-Q-1, DM-Q-2, DM-Q-3, DM-Q-4, DM-Q-5, DM-Q-6, DM-Q-10, DM-Q-11, DM-Q-13, DM-Q-15,
  DM-Q-16, DM-Q-20, DM-Q-22, DM-Q-23; DM-INV-03.
* **`04`:** D-Q-04, D-Q-05, D-Q-08, D-Q-11, D-Q-12, D-Q-13, D-Q-14, D-Q-15, D-Q-16, D-Q-19,
  D-Q-23, D-Q-24, D-Q-26, D-Q-28, D-Q-32, D-Q-36, D-Q-37, D-Q-38, D-Q-39, D-Q-40, D-Q-42; R-16;
  E15, E17, E18, E19, E28, E33; `04` I-35.
* **`06`:** GAP-15, GAP-21, GAP-37; V-5, V-6, V-12, V-20, V-21, V-22; I-06-24.
* **Spikes:** SP-08, SP-14, SP-20, SP-25, SP-26, SP-28 (r7); SP-33 (closed r6); SP-04, SP-09,
  SP-10, SP-22 (earlier). Former B-05 (SP-33), B-16 (SP-26), B-19 (SP-28), B-21 (SP-14), B-24
  (SP-08), B-28 (SP-20), B-29 (SP-25), B-35 (policy-acceptance condition; A-28).
* **Risks:** former C-01, C-09 (r6), C-19 (A-33).
* **Issues:** `07` I-42, I-64, I-68, I-70, I-71.
* **Answered by `00` §19.6 (r7 third set):** `02` Q-46 (alias `07` I-65), Q-47, Q-48 (`05`
  DM-Q-26), Q-49, Q-50 (`08` I-40; `07` I-74; `05` DM-Q-17 signature part), Q-51, Q-52 (`07`
  I-75), Q-53, Q-54, Q-55 (`08` I-39; `04` D-Q-30 open part); `05` DM-Q-25; `04` D-Q-43,
  D-Q-46, D-Q-48; `04` D-Q-44 (designer decision); `07` I-66 (all Endpoint payload limits
  removed; `05` DM-INV-40 withdrawn).
* **Answered by `00` §19.7 (r7 fourth answer):** `02` Q-58 (`07` I-78; `08` I-41).
* **Closed with a design default (r7, not a product-owner decision):** `05` DM-Q-24 (value
  injected exactly as stored; `basic` encoding and `basic-auth` withdrawn); `02` Q-56 (`04`
  D-Q-45; `07` I-72; regeneration in the change commit and on start-up; the pre-upgrade hook reads
  the cluster); `02` Q-57 (`07` I-77; `08` I-37; Credentials always console-created); `08` I-38
  (`04` D-Q-40; `05` DM-INV-41; "option" includes allowed values); `04` D-Q-47 (validation after a
  clean merge).
