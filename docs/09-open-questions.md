# 09 — Consolidated Open Questions, Spikes and Risks

Status: **Draft — proposed, pending product-owner review.** Rewritten from scratch in the
consistency pass after the product-owner decisions of `00-inputs.md` §18 (round 6, 2026-12-10).

This register is the single, de-duplicated list of everything still open across `01`–`08`. Rows
cite the **stable source IDs** of the other documents: Q-n, FR/UC/UI/NFR (`02`); DM-Q-n, DM-INV-nn
(`05`); D-Q-nn, R-nn, ASM-nn, T-nn (`04`); GAP-nn and V-n (`06`, canonical there only); SP-nn,
A7-n (`07`); A-n of `08` §11 (written `08` A-n); issues I-n of each document (`04` §11, `05` §12,
`06` §13 as I-06-n, `07` §8, `08` §9).

Row IDs of this file (A-nn, B-nn, C-nn) are **stable**: other documents cite them (e.g. A-02,
A-21, B-01). IDs from the previous register keep their meaning; new rows continue the numbering
(A-39…, B-31…, C-22…). Withdrawn or resolved rows are listed in the "Resolved / accepted" section
and are not reused.

A **proposed default** is what all documents currently implement, marked "(proposed)" there.
Nothing in groups A–C is decided until the product owner confirms it. Ordering inside each group:
most consequential first.

---

## Resolved / accepted in round 6 (`00` §18)

Items resolved in rounds 1–5 stay closed (previous registers; e.g. Q-2, Q-4, Q-6, Q-11, Q-14,
Q-17, Q-22, Q-25, Q-28…Q-35, Q-38…Q-41; D-Q-06, D-Q-07, D-Q-09, D-Q-17, D-Q-19…D-Q-21; GAP-02,
GAP-05, GAP-08, GAP-16, GAP-22, GAP-27; R-07, R-11, R-12).

### Decisions of `00` §18

| `00` | Decision (short) | Items closed or changed (source IDs) |
|---|---|---|
| §18.1 | Effort is a list per model from the Helm values (`models.available[].efforts[]`), reflecting kagent ModelConfig support per provider; `default` only for models without effort support; effort kept although Claude has none today. | Q-33 superseded; Q-19, Q-37 (r6 part); DM-Q-13; `05` I-25 → I-30; I-06-15 re-scoped; `06` §3.2 mapping (OpenAI `reasoningEffort`); new GAP-37, V-31 (B-33, B-34); new questions Q-42 / DM-Q-22 (A-42), GAP-37 scope (A-45). |
| §18.2 | Inference is not routed through agentgateway; the per-Model LLM route is withdrawn also as a future option. | D-Q-18, I-06-14, V-16…V-18 (not re-openable), R-11; FR-053, FR-055 (withdrawn). |
| §18.3 | Inbound path for every call: Inbound Auth Proxy (auth only) → agentgateway (full path/query; rewrite into a kagent A2A `POST`; Endpoint removed) → kagent controller; remainder and query go to agentgateway only; two proxies configurable, one deployed in the MVP. | Q-43 (RESOLVED); GAP-34 (resolved), V-24 (re-scoped), D-Q-31, R-18, I-06-18; `04` I-25, I-29 (resolved this pass); `07` I-63 (resolved this pass); new GAP-38, V-30, V-32 (B-31, B-32); open consequences Q-44 (A-39), Q-45 (A-40), I-06-27 (A-41). |
| §18.4 | Webhooks are input-only and asynchronous; no result retrieval. | D-Q-30, DM-Q-18, I-06-19, `04` I-28, A-03 (as accepted); non-POST → `405` (`06` I-06-29; `04` I-32 and `07` I-57 resolved this pass). |
| §18.5 | Open Endpoints sharing one identity is fine; differentiate callers with several Endpoints. | GAP-36 and V-29 closed, D-Q-33, R-20, I-06-21, FR-192, A-04; SP-33 no longer blocking. |
| §18.6 | Per-kind defaults (incl. permission flags) in the Helm values; adminEdit for Model, Connection, GitRepository, Credential, Endpoint is a shipped default, not hard-coded; admin-only creation follows the configured default; no Endpoint special cases. | FR-011, FR-012, FR-145; `05` I-29; A-11 (a) superseded; ADR-011 (new); `04` I-30, I-06-24 (resolved this pass); new question DM-Q-23 (A-43). |
| §18.7 | No inline Credential creation in the MVP. | Q-26 (withdrawn), A-14 (moot), D-Q-10, `04` I-31 (resolved this pass), `05` I-31; FR-047; open residue FR-043 "MAY generate" (A-44). |
| §18.8 | Prompt text ≤ 64 KiB; inbound payload ≤ 1 MiB. | Q-9 (size part), Q-12 (limit part), DM-INV-20, DM-INV-40, FR-060, FR-190; `05` I-32. |
| §18.9 | A2A 1.0 everywhere. | `04` I-26, I-06-28; FR-189; sweep in this pass: only A2A 1.0 names in `01`–`09` outside the deny-lists of tests (`07` IT-IGW-12, IT-IPG-07; `08` AC-ENDPOINT-35). |
| §18.10 | Proposed defaults A-01…A-13 accepted except where §18 changes them (table below). | See below. |
| §18.11 | Glossary contains definitions only. | `01` rewritten r6; trimmed again in this pass (agentgateway, Inbound Auth Proxy, Kind defaults). |

### Accepted defaults A-01…A-13 (`00` §18.10) and how §18 changed them

| # | Topic | Accepted as | Changed by §18 |
|---|---|---|---|
| A-01 | Verbatim pass-through of path remainder and query | Pass-through kept; MVP serves only the bare Endpoint URL; async results via `GetTask` on the bare URL. | §18.3: the remainder and query go to **agentgateway only**, never to kagent; the MVP defines none. The agent-card sentence is reopened as Q-44 (A-39). |
| A-02 | `returnImmediately` / webhook acceptance | Request form enforced; `open`/`bearer-token` pass kagent's behaviour through. | §18.3: the webhook accept timeout with a proxy delivery ID is **not expressible** with the conversion in agentgateway (GAP-38) → Q-45 (A-40). |
| A-03 | Webhook result retrieval | Not offered on `webhook` Endpoints; task operations → `400`; non-POST → `405`. | §18.4 confirms (input-only). `405` now produced by agentgateway (`06` I-06-29). |
| A-04 | Shared principal `endpoint:<e>` | Accepted for the MVP. | §18.5 confirms. |
| A-05 | Header stripping on every type | Accepted (FR-191). | — (header list: A-46). |
| A-06 | Routing-table swap vs missing Endpoint Secret | Bounded wait; affected Endpoint `503`. | — |
| A-07 | Disabled Endpoint keeps its Credential materialisation | Keep. | — |
| A-08 | Helm validation strictness | Reject withdrawn keys naming the replacement; digest-less harness image is an error in the MVP profile; image adds `curl`, `jq`, CI build per kagent release. | — |
| A-09 | Upstream kagent effort PR (product owner) | Claude models offer `default` until the PR lands. | §18.1/§18.2: effort choices per model from Helm (OpenAI native); LLM route withdrawn also as a future option. |
| A-10 | Text changes in `01`/`02` (a)–(j) | Applied in r6 (`01`, `02`). | — |
| A-11 | Endpoint details (a)–(i) | As proposed. | §18.6 replaces (a): kind defaults configured in Helm, no Endpoint special case. |
| A-12 | DNS automation per side hostname | external-dns HTTPRoute source; otherwise `NotManaged`. | — (mechanics still verified by SP-29, B-12). |
| A-13 | Internal-side ingress default | Internal Gateway + DNS if available, else proxy Service URL. | — |
| A-14 | Generated Endpoint Credential flags | — | Moot (§18.7: no inline Credential creation). |

### Document alignment in this pass (no product decision)

| Item | Result |
|---|---|
| `04` I-29, `07` I-63 | `02` FR-088, FR-179, Q-43 already align with `00` §18.3 → RESOLVED. |
| `04` I-32, `07` I-57 | `06` I-06-29 adopted (`405` for non-POST on `webhook` Endpoints); `04` §3.17, §4.2.16, §4.3.5 and `07` IT-IGW-08 / SP-35 aligned (no `404` fallback wording in `07`) → RESOLVED (proposed). |
| `07` I-56 | `08` §2.4 aligned (check (5) and the `202` from agentgateway; delivery-ID clauses conditional on D-Q-39) → RESOLVED; product-owner part is A-40. |
| `04` I-31, I-06-24, I-06-25, `05` I-8 | Resolved by the r6 edits of `02`/`04`/`07`/`08` (I-8: proposed default kept, confirmation in A-47). |
| `04` I-33 / I-34, `08` I-32 / I-35, `07` I-61, I-06-23 / I-06-26 | Stay OPEN, now pointing to `02` Q-44 (A-39) and Q-45 (A-40). |
| A2A 1.0 sweep | No pre-1.0 method or field name outside test deny-lists; `06` §7 and `03` ADR-006 wording tightened; names match `research/kagent.md` §6 (`SendMessage`, `SendStreamingMessage`, `GetTask`, `ListTasks`, `CancelTask`, `SubscribeToTask`, `GetExtendedAgentCard`, `configuration.returnImmediately`, `taskPushNotificationConfig`, `A2A-Version: 1.0`). |
| Old-term sweep | Connector/catalog, Webhook ID, access modes, branch convention, harness override, reasoning flag, LLM route, `ReasoningDisabledByPlatform`, `generateCredential` occur only inside withdrawal markers or test absence checks; round summaries saying effort is "`default` only" now carry "superseded r6". |
| Cross-references | All FR, UC, NFR, UI, Q, DM-INV, DM-Q, D-Q, GAP, V, SP, AC, IT, ADR, R, ASM, T, C, E, P and I- references resolve (0 dangling). |

---

## A. Product-owner decisions

### A.1 Open product decisions (most consequential first)

| # | Source IDs | Question | Proposed default | Docs affected | Impact if changed |
|---|---|---|---|---|---|
| A-40 | `02` Q-45, Q-12, FR-180, FR-142, UC-10 (5, 3f), NFR-044; `04` D-Q-39, I-34, R-19, R-24; `06` GAP-38, I-06-26; `07` I-58; `08` I-35 | **Webhook accept timeout and dedupe vs "proxy: auth only".** Accepted A-02 (accept timeout 5 s with a proxy delivery ID) and the proposed A-21 duplicate handling (`202` with the original task ID) cannot be implemented with the webhook conversion in agentgateway (stateless). Choose: **(a)** MVP with **no** accept timeout and **no** dedupe (redeliveries create new tasks; `202` only when kagent returns the task, V-25; NFR-044 then depends on kagent), or **(b)** proxy-side conversion, dedupe and accept timeout (r5 design), which makes the proxy more than auth-only (deviates from `00` §18.3). | **(a)**; (b) stays the documented fallback if V-32 (B-31) fails. If (b) is chosen, a Helm switch `inbound.proxy.webhook.fallback.enabled` is needed (`07` I-58). | 02 FR-180, UC-10, Q-12, NFR-044; 04 C17, §4.2.16, D-Q-39; 06 §6.4; 07 IT-IGW-07, IT-PROXY-52…54, IT-MODE, IT-WCONV; 08 §2.4, AC-ENDPOINT-10, -30 | (b): stateful proxy (per-replica dedupe, A-35), conditional tests become MVP tests. |
| A-39 | `02` Q-44, FR-189, UC-18, UI-17; `04` D-Q-42, I-33; `06` §6.6, I-06-23, V-19; `07` I-61; `08` I-32 | **Agent card through Endpoints.** agentgateway rewrites every call into the plain kagent A2A `POST` and drops any remainder, so `<Endpoint URL>/.well-known/agent-card.json` is not served (`404`; `405` on `webhook`). A2A clients must be configured with the Endpoint URL directly. | Not exposed in the MVP. Later option: an agentgateway `GET` rule for the card path on `open` / `bearer-token` Endpoints (with URL rewriting, V-19). | 02 FR-189; 04 C18 (`AgentCardRouted=false`); 06 §6.6; 07 IT-IGW-08, IT-EP-02/09/11; 08 AC-INVOKE-13/15, AC-ENDPOINT-15 (f), -19 | Exposing it adds a `GET` rule and card-URL rewriting; SP-23 regains its card part. |
| A-41 | `06` I-06-27, §6.4; `08` I-31; FR-186, UC-10 3e | **A2A-shaped bodies on `webhook` Endpoints (design change).** With the conversion in agentgateway, every signed JSON-RPC A2A body (incl. `SendMessage` + `returnImmediately`, which the r5 design forwarded) is refused with `400 modeNotAllowedForEndpointType`, so a webhook sender cannot choose a mode or register a push URL. | Refuse with `400` (input-only, `00` §18.4). Alternative: wrap such bodies as text like any other delivery. | 02 FR-186, UC-10; 04 §4.2.16; 06 §6.4; 07 IT-IPG-02, IT-IGW-03; 08 AC-ENDPOINT-14 | Wrapping: senders that post A2A bodies get them as plain input text. |
| A-42 | `02` Q-42, FR-056, UC-3 (2c, 4b); `05` DM-Q-22, DM-INV-41; `04` D-Q-40, R-25; `08` I-33 | **Helm model list changes** (model or effort removed while a Model uses it). | Model `Valid=False` (`ModelNotAvailable` / `EffortNotAvailable`), runtime objects kept last-known-good until an admin edits the Model; the form resets an effort no longer offered to `default`. Alternative: block the Helm upgrade (start-up check). Model ids only from the list (no free text). | 02 FR-056, UC-3; 04 C2, C6, §4.2.17; 05 §3.2.1; 08 AC-MODEL-13, -17 | Blocking upgrades vs silently degraded Models. |
| A-45 | `06` GAP-37, §3.2; `04` R-25; `03` ADR-008; SP-34 | **Effort only where kagent has a typed field.** Only OpenAI (`reasoningEffort`) maps natively; console providers are `anthropic` and `openai`. Claude via **Bedrock** could get thinking through raw `additionalModelRequestFields` (thinking blocks preserved there), but the mapping is model-specific and unverified, so Bedrock is not offered. | Not offered in the MVP; Claude effort waits for the upstream kagent PR (A-09). | 05 §3.2 (provider enum); 06 §3.2; 04 ModelCatalog | Offering Bedrock: new console provider, per-model JSON mapping, spike. |
| A-47 | `00` §18.10; `02` §10 (Q-1, Q-3, Q-5, Q-7…Q-10, Q-12, Q-13, Q-15, Q-16, Q-18…Q-21, Q-23, Q-27), FR/NFR marks "accepted 2026-12-10 r6, A-nn"; `08` §2.4 and "promoted" ACs; `05` I-8; `07` I-42; `08` I-9 | **Scope of the r6 acceptance.** `00` §18.10 accepts A-01…A-13, but `02`–`08` also mark the proposed defaults **A-15…A-32** (rotation overlap, neutrality exemption, overlap rejection, concurrency `429`, base URLs, performance targets, webhook verification and duplicate handling, name limits, login, reveal/deletion, adminConnect on Credentials, Prompt chain and telemetry, prompt sections, status vocabulary, audit, inference egress, data-model confirmations, informational Connection note) as "accepted r6", and `08` promoted some ACs to MVP-must on that basis. Rows below. | Confirm A-15…A-32 as implemented (no document change). Otherwise their marks revert to "proposed" and the promoted ACs return to MVP-should. A-21's duplicate clause is decided with A-40 in any case. | 02 §10 and FRs; 04; 05; 07; 08 §2.4, §5 | Labels and AC priorities only; behaviour unchanged. |
| A-43 | `05` DM-Q-23 | **Out-of-band manifests without permission flags.** | Read with the currently configured kind default and reported `Valid=True, PermissionsDefaulted` (informational); the console always writes flags explicitly. Alternative: `InvalidSpec`. | 05 §2.2.1; 04 C6; 07 IT-CODEC | A Helm default change silently changes such objects' effective flags. |
| A-44 | `02` FR-043, UC-2, UC-14, UI-12; `08` I-30, AC-CRED-09, -21 | **Console-generated Credential values** for `webhook-shared-secret` / `bearer-token` (in the Credential form, not inline): FR-043 says MAY. | Keep MAY (≥ 256 bits from a CSPRNG, shown once, also for Regenerate); AC-CRED-21 stays MVP-should. Alternative: MUST. | 02 FR-043; 04 E4, E15; 08 AC-CRED-09, -21 | MUST makes AC-CRED-21 MVP-must. |
| A-46 | `02` FR-191; `08` I-34; A-05 | **Client-supplied identity headers** stripped by the proxy are not enumerated. | Define as "every header the proxy itself sets for identity (`inbound.proxy.identityHeader`) plus `X-User-Id`, `X-Forwarded-User`"; tests use the latter two. | 02 FR-191; 04 §4.2.14; 08 §2.4 | Minor. |

**Rows of A-47** (proposed defaults carried over unchanged from the previous register; all are
implemented and marked "accepted r6, A-nn" in `02`–`08`):

| # | Source IDs | Proposed default |
|---|---|---|
| A-15 | Q-13, DM-Q-6, D-Q-36, UC-14 | Rotation overlap via the `previous` value for webhook secrets and bearer tokens; a second Endpoint is the documented alternative. |
| A-16 | `07` I-42, NFR-010, FR-079, E38 | Neutrality exemption for the admin-visible, read-only default-AgentTemplate presets panel. |
| A-17 | Q-27, FR-093, DM-INV-18, `05` I-8 | Reject Workers whose Connections overlap on one origin with different Credentials. |
| A-18 | Q-10, GAP-10, V-22 | Optional per-Runtime-Agent concurrency limit at agentgateway; `429` for all modes, no queue. |
| A-19 | FR-141, FR-144, DM-INV-37 | Internal base URL required, external optional. |
| A-20 | Q-20, `08` I-9 | `02` §7.5 targets; `T_ready`, `T_rotate`, `T_reload`, `T_edge` stay test parameters (`08` §2.4). |
| A-21 | Q-12 | HMAC-SHA256 over the raw body, GitHub-compatible defaults, constant-time compare, optional replay window, failure-only rate limit; duplicate-delivery clause → A-40. |
| A-22 | Q-1 | Name limits Worker 40 / Model 22 / others 63; immutable names; duplicate Runtime Agent ids rejected. |
| A-23 | Q-7 | Console login via OIDC; admin role from a group claim in Helm. |
| A-24 | Q-5, Q-8 | Audited reveal of non-adminEdit Credential values; no cascade delete (`409`); deleting a managed Credential deletes its value. |
| A-25 | Q-3 | adminConnect on a Credential governs binding it; no MVP effect on Workers. |
| A-26 | Q-9, Q-21, DM-INV-21 | No nested Prompts, `"\n\n"` separator, latest version, 256 KiB rendered, `18 − D` distinct Prompts; telemetry content off in logs, truncated in traces; deep links via Helm templates. |
| A-27 | Q-23, DM-Q-20 | Generated prompt sections; one clone form per GitRepository, default branch from `origin/HEAD`, no branch field. |
| A-28 | Q-16 | Status vocabulary incl. `Deleting`/`Unknown`; `409` on stale version; `Error/SyncTimeout` after 10 min. |
| A-29 | Q-18, NFR-051, D-Q-16 | Audit in Loki (`stream=audit`) + git history; ≥ 90 days. |
| A-30 | Q-19, FR-053 | Inference egress implicitly allowed; key injected by the runtime. |
| A-31 | Q-15, DM-Q-2…DM-Q-5, DM-Q-11, DM-Q-15, DM-Q-16 | GitOps layout and commit format; namespaces; Credential types; Prefix/Exact rules; size caps; envelope keys; status ConfigMaps; short-lived reveal copy. |
| A-32 | Q-22 | Informational: per to-do-list Connection, egress rules vs credential scope. |

### A.2 Platform / design confirmations (platform admin; confirm with the product owner)

| # | Source IDs | Question | Proposed default | Impact if changed |
|---|---|---|---|---|
| A-34 | D-Q-15, ASM-09, SP-20, R-08 | AWS API Gateway (~30 s integration timeout) vs sync / streaming calls on the external side. | Route the external Endpoint host via ALB/NLB (or a streaming-capable variant); origin-verify header. | External streaming unusable otherwise. |
| A-33 | D-Q-04, DM-Q-1, T-07 | GitOps repo protection: only the console's git identity pushes; humans via admin-merged PRs. | Yes; optional CI check of `Console-Role` trailers. | Git writers bypass console authorization (C-19). |
| A-36 | D-Q-19, D-Q-23, D-Q-24, `04` I-12, I-06-8 | Proxy Secret RBAC in a dedicated namespace; reveal lifecycle; overwrite guard; ESO key mapping for the Kubernetes-backed store. | As in `04` §10.1; mechanics revisited (`00` §14.6). | Exposure / ESO compatibility. |
| A-48 | D-Q-41 | Delivery of `models.available[]` and `defaults.<kind>` to console and controller. | Rendered into `adc-config`, read at start-up; a Helm upgrade restarts the pods (checksum annotation); no live reload. | Live reload needs a watch. |
| A-35 | D-Q-08, D-Q-38 | Per-replica state: idempotency keys (console) and authentication-failure buckets (proxy; dedupe only with the A-40 fallback). | Accept for the MVP. | Rare duplicates / uneven limits. |
| A-37 | D-Q-05, D-Q-14 | Role changes mid-session (TTL 8 h, idle 1 h); gateway-token revocation API not in the MVP. | As stated. | Manual incident response. |
| A-38 | D-Q-01…D-Q-03, D-Q-11…D-Q-13, D-Q-27, D-Q-28, DM-Q-8, DM-Q-10 | Low-impact design confirmations (unstructured runtime types; egress prefix `/c/<connection>/<origin>/`; one key Secret per Connection; optional admission webhook off; no browser tracing; sampling 0.2; Gateways `adc-edge`/`adc-ingress`; clone dir; audit annotations). | As in `04` §10.1 / `05` §11. | Local to the design. |

---

## B. Technical spikes and verifications

Spikes are defined in `07` §6 (T3, platform-pinned versions); GAP/V IDs are canonical in `06`.
Withdrawn: SP-04, SP-09, SP-10, SP-22. **Blocking** spikes in bold (11).

| # | Spike | GAP / V / other IDs | What must be proven | Blocks |
|---|---|---|---|---|
| B-31 | **SP-35** (new r6) | GAP-38, V-32, R-24, D-Q-39, `06` I-06-29, `07` I-59, I-62 | agentgateway webhook policy end to end: conditional `directResponse` (`405` non-POST, `400` JSON-RPC) before the CEL body transformation; A2A 1.0 `SendMessage` built with literal-escaped preamble/headers; non-UTF-8 bodies; `202 {taskId}` from `result.task.id`; ≥ 1 MiB buffering. | Every webhook delivery; A-40, A-41; IT-IPG-02, IT-IGW-03…08. Failure → A-40 option (b). |
| B-01 | **SP-32** | GAP-35, V-25, R-19, `08` I-26 | kagent honours the A2A 1.0 request form: `SendMessage` + `returnImmediately: true` returns a Task without waiting (also without an accepted task); `SendMessage` returns the result; `SendStreamingMessage` streams. | Per-request modes (`00` §17); webhook `202` latency (A-40, NFR-044); AC-ENDPOINT-14, AC-INVOKE-15…17. |
| B-32 | **SP-36** (new r6) | V-30, R-26 | `:path` transformation to a literal replaces path **and** query on the `a2a` backend; order with `URLRewrite`. | `00` §18.3 (no query to kagent); IT-IGW-01. |
| B-02 | **SP-31** | V-24 (re-scoped r6) | Remainder and query reach **agentgateway** byte for byte through side ingress and proxy; kagent receives exactly `POST /agents/adc-runtime/<a>`. | FR-187; AC-ENDPOINT-15. |
| B-03 | **SP-23** | GAP-30, V-19, ASM-01 | Inbound A2A through `adc-ingress` to kagent: `SendMessage`, `SendStreamingMessage`, `GetTask`; SSE unbuffered; identity header pass-through (card part only if A-39 changes). | Every agent call; IT-RAG-32. |
| B-04 | **SP-05** | GAP-18, V-9, V-10 | kagent `trusted-proxy` with the proxy-issued JWT (`sub: endpoint:<e>`): header, claims, keys; A2A Service name/port. | Identity forwarding; IT-IDF-02. |
| B-06 | **SP-01** | GAP-07, V-4, V-5 | `apiKeyAuthentication` per HTTPRoute with one key Secret per Connection. | Isolation between Workers (T-06). |
| B-07 | **SP-02** | GAP-07, V-3 | kagent EgressPolicy replaces the placeholder `X-ADC-Gateway-Token`. | Per-agent egress authorization. |
| B-10 | **SP-07** | GAP-20, R-09 | Rotated Secret data reaches kagent, agentgateway and the proxy without restart. | UC-14; A-15. |
| B-11 | **SP-11** | GAP-23 | One trace id from side ingress → proxy → `adc-ingress` → kagent → egress → origin. | `00` §8; AC-OBS-01. |
| B-12 | **SP-29** | GAP-33, V-26, ASM-15 | external-dns publishes one record per side hostname; deletion with the last route. | A-12; IT-RA-25, IT-EDGE. |
| B-33 | SP-34 (new r6) | GAP-37, V-31 | The installed ModelConfig CRD has only `spec.openAI.reasoningEffort` as typed effort field; its enum equals the adapter's `EffortValues["openai"]`. | Helm list validation (DM-INV-41); A-45. |
| B-34 | SP-37 (new r6) | V-31, R-25 | Each listed OpenAI model accepts each listed effort (`reasoning_effort` / `reasoning.effort` on the wire). | `models.available[]` content. |
| B-08 | SP-21 | GAP-27, V-28, R-23 | Own harness image (`golang-adk` + `curl`, `jq`) runs as UID 65532 with the installed kagent release. | Every Connection/GitRepository use; A-08. |
| B-09 | SP-24 | GAP-29, V-23, V-1 | PushSecret writes one property of an existing entry; never-delete policy; reveal via short-lived ExternalSecret. | Credential read/write of existing entries (A-36). |
| B-15 | SP-15 | V-1, ASM-04, ASM-05, `04` I-12, I-06-8 | ESO fields and Kubernetes-backed-store key mapping. | Credential materialisation. |
| B-13 | SP-30 | GAP-30, GAP-33, V-27, ASM-16 | Side Gateways, Cloudflare tunnel, AWS API Gateway preserve path/query and do not buffer SSE. | FR-187, sync-streaming. |
| B-14 | SP-03 | GAP-17, V-13, I-06-9 | An Agent with `egressPolicyRefs` still reaches its Model provider origin. | Inference for Workers with Connections. |
| B-16 | SP-26 | GAP-32, V-20, V-21, ASM-10, ASM-12 | VAP CEL on the platform's Kubernetes version; ArgoCD tolerates controller finalizers on ConfigMaps. | Admission guards, deletion flow. |
| B-17 | SP-18 | GAP-26, V-15 | Editing an included prompt-library ConfigMap triggers a new Agent revision. | FR-066. |
| B-18 | SP-27 | GAP-28 | Default-template MCP tools / Skills reach their targets with `egressPolicyRefs` set. | `00` §13.2 presets. |
| B-19 | SP-28 | GAP-10, V-22 | agentgateway per-route concurrency limit field and rejection status. | A-18. |
| B-20 | SP-16 | GAP-15, V-2, V-6, V-10, V-12 | Service names/ports, `caCertificateRefs` kind, policy status fields. | Base URLs, goldens. |
| B-35 | — (design follow-up) | `07` I-60, `04` T-28, GAP-15 | Map acceptance of the generated `AgentgatewayPolicy` objects (`<a>-inbound-rewrite`, `<a>-ep-<e>-webhook`) to a console condition (`06` §8), so a rejected webhook policy cannot let signed bodies reach kagent unconverted. | Webhook safety; IT-FI-32. |
| B-21 | SP-14 | ASM-02, ASM-03 | ArgoCD `Application.status` fields and refresh annotation. | Lifecycle states. |
| B-22 | SP-17 | V-11 | Agent delete/recreate vs Sessions and running tasks. | Delete-confirmation text. |
| B-05 | SP-33 (not blocking since r6) | V-29 (closed), GAP-36 (closed) | Document task/session visibility for callers sharing `endpoint:<e>`. | Caller documentation only (A-04). |
| B-23 | SP-06 | GAP-19 | `backend.auth.aws` signs with a per-Connection credential. | SigV4 Connections (else `NotSupported`). |
| B-24 | SP-08 | GAP-21 | Where kagent exposes token usage. | FR-153 token metric. |
| B-25 | SP-12 | GAP-24 | Agent-name attribute on kagent spans/logs. | Telemetry correlation. |
| B-26 | SP-13 | GAP-25 | agentgateway tracing/access-log attribute names. | Egress metrics per Connection. |
| B-27 | SP-19 | GAP-13, V-7 | Query-parameter credential injection field. | `in: query` bindings. |
| B-28 | SP-20 (manual) | ASM-09 | AWS API Gateway timeout vs sync/streaming external calls. | A-34; AC-INST-10. |
| B-36 | — (external dependency, product owner) | GAP-01, I-06-15, A-09 | Upstream kagent PR: Anthropic `thinking` / `effort` fields and thinking-block replay with signatures. | Claude effort choices beyond `default`. |
| B-29 | SP-25 (post-MVP) | GAP-31 | kro/Crossplane compose runtime objects without double ownership. | Later storage backends. |
| B-30 | — (platform confirmation) | ASM-06…ASM-08, ASM-11, ASM-14, A7-1…A7-14, `08` A-4, A-5, A-8, A-11, A-12, A-15 | Alerting + Grafana; Collector contrib components; kagent watches `adc-runtime` in `trusted-proxy` mode; NetworkPolicy-enforcing CNI; CI capacity; test stores and stubs. | Test environments and platform prerequisites. |

Known runtime limitations accepted without a spike (`06` §10): GAP-01 (Claude effort, B-36),
GAP-03, GAP-04 (single-repo workspaces → clone instructions), GAP-06 (inbound authentication in
the proxy), GAP-09 (Prompt cap), GAP-11 (push callbacks are a caller concern), GAP-12 (absolute
URLs / redirects, C-02), GAP-14 (no glob rules), GAP-37 (effort only for OpenAI, A-45).

---

## C. Risks

Canonical risk IDs are `04` §10.2 (R-nn). Withdrawn since the previous register: C-01 (R-18,
GAP-34 resolved by `00` §18.3) and C-09 (R-20, accepted by `00` §18.5).

| # | IDs | Risk | Impact | Likelihood | Mitigation |
|---|---|---|---|---|---|
| C-22 | R-24, GAP-38, V-32 | The generated agentgateway webhook policy does not behave as designed. | Webhook deliveries refused, forwarded unconverted (kagent error) or answered without `taskId`. | Medium | SP-35 before go-live (B-31); policy-acceptance condition (B-35); fallback A-40 (b). |
| C-08 | R-19, GAP-35, V-25 | kagent does not honour `returnImmediately` / the request form as assumed. | Slow webhook acceptance, sender retries create duplicate tasks (no dedupe in the MVP); modes indistinguishable. | Medium | SP-32 early (B-01); A-40 (b) if needed. |
| C-02 | R-02, GAP-12 | Agents do not reliably send the placeholder header / path-prefixed URLs. | Egress calls fail closed. | High | Generated usage section with examples; MCP tools per Connection later. |
| C-03 | R-06, T-09 | Prompt injection via webhook payloads or fetched content. | Misuse of allowed Connections. | High (inherent) | Least-privilege Connections; branch protection by admins (UI-18); audit; human review. |
| C-04 | R-05 | kagent API churn (alpha `v1alpha3`). | Adapter breakage. | High | Adapter isolation (NFR-011); contract tests per version; pinned platform. |
| C-05 | R-01, GAP-07 | Per-agent gateway authorization cannot be expressed as designed. | Weaker isolation between Workers (T-06). | Medium | SP-01/SP-02 first (B-06, B-07); fallbacks in `04` R-01. |
| C-06 | R-03, GAP-18, T-17 | kagent trusted-proxy trusts unverified JWTs; anything bypassing the proxy can impersonate. | Identity spoofing. | Medium | NetworkPolicies (ASM-14); kagent never public; TokenReview later. |
| C-07 | R-14 | The Inbound Auth Proxy is on the path of every call, internal and external (`00` §18.3). | Proxy outage = no calls (MVP: one instance for both sides). | Medium | 2 replicas, PDB, stateless, last-good table; optional separate instances per side. |
| C-10 | R-21, T-22 | `open` Endpoints on the external side invite abuse; an installer may let users create Endpoints (`00` §18.6). | Inference cost, data exposure. | Medium | Shipped default keeps Endpoint creation admin-only; UI warning; rate/concurrency limits; dashboards. |
| C-11 | R-22, GAP-33 | Side ingress/DNS mechanics unverified. | Endpoints never ready, or streaming broken at the edge. | Medium | One DNS record per side, `NotManaged` mode, SP-29/SP-30 (B-12, B-13). |
| C-12 | R-23, V-28 | Own harness image must be rebuilt for every kagent release. | Agent pods fail or lack tools after an upgrade. | Medium | CI build per kagent version; digest pinning (A-08). |
| C-13 | R-15, R-16, GAP-29 | Reveal creates a plaintext Secret copy; PushSecret partial updates of shared entries unverified. | Exposure window; breaking other consumers. | Medium | Short-lived reveal copy; never-delete policy; overwrite guard (UI-20); B-09. |
| C-14 | R-13, GAP-32 | No server-side schema validation for ConfigMap storage. | Invalid objects reach the controller. | Medium | VAP, console validation, controller `InvalidSpec`; optional webhook. |
| C-15 | R-08, ASM-09 | API Gateway timeouts break streaming / long sync external calls. | External streaming unusable. | Medium | ALB/NLB path (A-34). |
| C-16 | R-04 | GitOps latency exceeds NFR-042. | Slow feedback. | Medium | ArgoCD refresh annotation, push webhook, progress states, `SyncTimeout`. |
| C-17 | R-09, GAP-20 | Rotated secrets not picked up without restart. | Stale credentials. | Medium | SP-07 (B-10); annotation bump. |
| C-19 | T-07 | Out-of-band commits to the GitOps repo bypass console authorization. | Git admins are de facto console admins. | Medium | Branch protection, VAP writer restriction, trailer checks (A-33). |
| C-23 | R-25, V-31, GAP-37 | The Helm model list offers an effort a given OpenAI model rejects, or an upgrade removes a model/effort in use. | Inference errors; Models `Valid=False`. | Low | SP-37 smoke test per model (B-34); start-up check; A-42. |
| C-24 | R-26, V-30 | The `:path` transformation does not drop the query on the `a2a` backend. | Query strings reach kagent (ignored, but contradicts `00` §18.3). | Low | SP-36 (B-32); documented deviation. |
| C-18 | GAP-26 | Prompt edits do not reach running agents until another change. | FR-066 silently unmet. | Low–Medium | SP-18 (B-17); content-hash annotation. |
| C-20 | R-17 | Helm changes to the default AgentTemplate change every Worker on the next reconcile. | Unexpected behaviour change. | Low | Template hash annotation; `RuntimeTemplateChanged` events. |
| C-21 | R-10 | Single-replica console is a SPOF for setup. | Setup downtime only; Endpoints unaffected. | Low | Stateless design permits 2 replicas (A-35). |

---

## Counts

* **Resolved / accepted in r6:** 11 decision rows (`00` §18.1–§18.11), 14 accepted-default rows
  (A-01…A-13 accepted, A-14 moot) and 8 document-alignment rows.
* **A. Product-owner decisions:** 9 open product decisions (A-39…A-47, of which A-47 bundles the
  18 carried-over defaults A-15…A-32) and 7 platform / design confirmations (A-33…A-38, A-48).
* **B. Spikes / verifications:** 36 rows — 33 spikes (SP-01…SP-37 without the withdrawn SP-04,
  SP-09, SP-10, SP-22; 11 blocking; SP-25 post-MVP; SP-33 non-blocking), 1 design follow-up
  (B-35), 1 external dependency (B-36) and 1 platform-confirmation group (B-30). B-01…B-36 with
  no gaps.
* **C. Risks:** 22 rows (C-01 and C-09 withdrawn; C-22…C-24 new).
