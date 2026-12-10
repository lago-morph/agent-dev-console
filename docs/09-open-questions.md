# 09 — Consolidated Open Questions, Spikes and Risks

Status: **Draft — proposed, pending product-owner review.** Rewritten from scratch in the final
consistency pass of 2026-12-10, after the product-owner decisions of `00-inputs.md` §13–§17
(rounds 1–5).

This register is the single, de-duplicated list of everything still open across `01`–`08`. Each
row keeps the **stable source IDs** used in the other documents: spec questions Q-n and FR/UC/UI/NFR
(`02`); data-model questions DM-Q-n and invariants DM-INV-nn (`05` §11, §7); design questions
D-Q-nn, risks R-nn, assumptions ASM-nn and threats T-nn (`04` §10.1, §10.2, §12, §7.6); runtime
gaps GAP-nn and verification items V-n (`06` §10, §12 — canonical there only); spikes SP-nn and
assumptions A7-n (`07` §6, §9); acceptance assumptions A-n (`08` §11); issues I-n of each document
(`04` §11, `05` §12, `06` §13 as I-06-n, `07` §8, `08` §9). Row numbers (A-01…, B-01…, C-01…) are
local to this file and are not referenced elsewhere.

A **proposed default** is what all documents currently implement, marked "(proposed)" there.
Nothing in groups A–C is decided until the product owner confirms it. Items whose resolution needs
a change to `00`, `01` or `02` (under separate product-owner review) are listed in group A
(A-10); `03`–`08` already follow the proposed default.

Ordering inside each group: most consequential first.

---

## Resolved 2026-12-10, rounds r2–r5 (`00` §14–§17) and final pass

Items resolved by round 1 (`00` §13) were closed in the previous register and stay closed
(e.g. Q-2, Q-4, Q-6, Q-17, Q-25, D-Q-06, D-Q-07, D-Q-09, GAP-16, GAP-22, R-07).

| Round | Decision (short) | Items closed (source IDs) |
|---|---|---|
| r2 (`00` §14) | Endpoint kind (inbound; Connection outbound only); no Connection template catalog; thin GitRepository; Inbound Auth Proxy built by this project; no harness override; accepted recommendations (Q-28, DM-Q-12, ESO mechanics as proposed); terminology. | Q-11, Q-14 (branch part), Q-22, Q-28, Q-29, Q-30, Q-31, Q-32; DM-Q-7, DM-Q-9, DM-Q-12; D-Q-10, D-Q-17, D-Q-19, D-Q-20, D-Q-21; GAP-02, GAP-05, GAP-08; `04` I-19, I-20, I-21; `05` I-7, I-10, I-21…I-24; I-06-12, I-06-13; `07` I-10, I-21, I-27, I-45; `08` I-5, I-10, I-17, I-18, I-20. |
| r3 (`00` §15) | No fan-out (path names one Endpoint and one Runtime Agent; non-subscribed → 404); modes per Endpoint type; Runtime Agent id `<worker>-<model>` and verbatim pass-through; effort dropdown with `default` only; own harness image. | Q-19 (effort part), Q-33, Q-34, Q-35, Q-37 (re-scoped to the upstream PR, A-09), Q-38, Q-39; D-Q-18; DM-Q-13; GAP-27 (resolved), ASM-13; V-14 (resolved), V-16, V-17, V-18; SP-22; R-11, R-12; I-06-14, I-06-16; `04` I-10, I-22; `05` I-25, I-26; `07` I-15, I-40; `08` I-3, I-12, I-19. |
| r4 (`00` §16) | Model names free-form, never generated; Worker → Models list; no Worker invocation-mode setting. | Q-19 (naming part), Q-40, Q-10 (mode part); `05` I-17, I-27. |
| r5 (`00` §17) | Mode chosen per request via the A2A request form; disallowed mode → `400 modeNotAllowedForEndpointType`. | Q-41 (kagent behaviour still to verify: B-01; `02` wording: A-10). |
| Final pass (document alignment; **proposed**, no product decision) | 401 before the subscription check; pass-through observed at agentgateway's A2A backend; Helm key `inbound.<side>.baseUrl`; `IngressReady=Unknown, ExternallyManaged`; LLM-route wording removed from `08`; Helm keys of `06` adopted by `04`. | D-Q-29, D-Q-25; `04` I-23, I-24, I-27; `07` I-46, I-47, I-53, I-54, I-55; `08` I-22, I-23, I-25; I-06-20. Confirmation of the 401 order is part of A-10 (b). |

---

## A. Product-owner decisions

### A.1 Product decisions

| # | Source IDs | Question | Proposed default | Docs affected | Impact if changed |
|---|---|---|---|---|---|
| A-01 | GAP-34, FR-187, `00` §15.3, D-Q-31, R-18, T-25, I-06-18, `04` I-25, `08` I-25, SP-31 | **Verbatim pass-through vs kagent 404 for extra path segments.** The proxy and agentgateway pass every segment after `<endpoint>/<runtime-agent-id>` verbatim (verified for agentgateway), but kagent's A2A router serves only `POST /agents/{ns}/{name}[/]` and the agent card; any other remainder gets kagent's `404`. What are extra segments meant for (REST-style task URLs, a future A2A HTTP+JSON transport, another runtime)? | Keep pass-through as decided; no proxy-side rejection; document (UI-22, Endpoint URL help) that the MVP runtime serves only the bare Endpoint URL (A2A JSON-RPC) and the agent card; async results via JSON-RPC `GetTask` on the bare URL. | 02 FR-187, UC-22, UI-22; 04 C17, D-Q-31; 06 §6.3, §7; 07 IT-PROXY-19/46/47; 08 AC-ENDPOINT-15 | If extra segments must work in MVP: a REST/HTTP+JSON transport in kagent (upstream) or a proxy-side translation layer (new component logic, tests). |
| A-02 | GAP-35, V-25, `00` §17, D-Q-32, R-19, `08` I-26, A-16 (`08`), SP-32 | **`returnImmediately` honoured only with an accepted task.** kagent returns immediately for `SendMessage` + `configuration.returnImmediately: true` only when it holds an `AcceptedTask`; otherwise it may run to completion first. Is a slower "async" acceptable, and what does a webhook sender receive? | Proxy enforces the request form (`06` §6.4). Webhooks: wait up to `inbound.proxy.webhook.acceptTimeout` (5 s) for the task id, then answer `202` with a proxy-generated delivery id and let the call complete (dedupe absorbs sender retries). `open`/`bearer-token` async: pass kagent's behaviour through, documented. | 02 UC-10 step 4, FR-180; 04 C17, D-Q-32; 06 §6.4, GAP-35; 07 IT-PROXY-17/19/45; 08 AC-INVOKE-16, AC-ENDPOINT-14 | A guaranteed immediate task id needs an upstream kagent change or a proxy-side task store (conflicts with "no console store"). |
| A-03 | D-Q-30, DM-Q-18, I-06-19, `04` I-28, `08` I-28, FR-180, T-23 | **Webhook result retrieval.** `02` FR-180 implies async results are retrievable through the proxy on every Endpoint type; webhook senders cannot meaningfully sign `GetTask` and the proxy converts every other signed POST into a new message. | Not offered on `webhook` Endpoints in MVP: task operations → `400 modeNotAllowedForEndpointType`, non-POST (incl. agent card) → `405`; results visible in kagent/telemetry; a caller needing results also subscribes the Worker to a `bearer-token` Endpoint. | 02 FR-180, UC-10; 04 §4.3.5; 05 DM-Q-18; 06 §6.4, §7; 08 §9 I-28 | Offering retrieval needs a signed task-operation scheme per sender and changes the WebhookConverter. |
| A-04 | GAP-36, V-29, D-Q-33, R-20, T-23, I-06-21, SP-33, ADR-006 | **Shared principal `endpoint:<e>`.** The proxy forwards one identity per Endpoint, so all callers of an Endpoint share kagent tasks/sessions; on `open` Endpoints that is everyone. Are task-retrieval methods acceptable on `open` Endpoints? | Accept for MVP: one Credential per Endpoint (FR-173) ≈ one caller for `bearer-token`/`webhook`; document that `open` Endpoints share all tasks; per-caller identity after the proxy is replaced (FR-185). | 03 ADR-006; 04 C17, T-23; 06 §6.4, §7; 07 IT-PROXY-23 | Per-caller isolation needs caller sub-identities (OIDC, per-caller tokens) — out of MVP (`00` §12). |
| A-05 | `07` I-51, `08` I-29, NFR-001, T-08 | **Header stripping.** `06` §6.4 step 7 strips `Authorization` (bearer), the webhook signature header, `Cookie` and client identity headers. Also on `open`/`webhook` Endpoints, and may `includeHeaders` copy authentication headers into the webhook message? | Always strip on every type; `includeHeaders` never copies `Authorization`, signature headers or `Cookie`. | 04 §3.17, §4.2.14; 06 §6.4; 07 IT-IDF-01, IT-WCONV-04, IT-PROXY-07/42 | A forwarded token can reach agent logs or the model context. |
| A-06 | `07` I-48, FR-181 | **Routing-table swap vs missing Endpoint Secret.** `04` §3.17 applies a new table only once all referenced Secrets are cached, but also says a missing Secret makes only that Endpoint answer 503. | Apply after a bounded wait; the affected Endpoint answers `503` and keeps a stale per-Endpoint hash (`ProxyConfigLoaded=False`). | 04 §3.17; 07 IT-RT-04, IT-PROXY-29/48 | One broken Secret would block every routing change. |
| A-07 | `07` I-52, FR-174, UC-20 | **Disabled Endpoint Credential.** Keep the Endpoint Credential's ExternalSecret in `adc-system` while the Endpoint is disabled (fast re-enable) or remove it (least exposure)? | Keep. | 06 §6.2, §6.5; 07 IT-RAG-43 | Removal lengthens re-enable by one ESO sync. |
| A-08 | `07` I-49, `07` I-50, Q-38 (residual), V-28, R-23 | **Helm validation strictness.** (a) Withdrawn Helm keys: reject or ignore with a warning? (b) Harness image without a digest: error or warning? (c) Own harness image: tool list beyond `curl`/`jq` (e.g. `openssl`), build/publish pipeline. | (a) Reject with a message naming the replacement key. (b) Error in the MVP profile, warning in dev. (c) `curl`, `jq`; CI build per kagent release from the digest-pinned base. | 04 §9.1; 07 IT-HELM-05/06, IT-HIMG | Upgrade friction vs silent misconfiguration. |
| A-09 | GAP-01, Q-37, I-06-15, FR-054, `06` §3.2.1 | **Upstream kagent effort PR** (owned by the product owner): scope and timing. Smallest change: `AnthropicConfig` fields → proto → translator → `applyAnthropicConfig`, **plus** thinking-block preservation and replay with signatures. | MVP ships `effort: default` only; further values are an additive enum change once the PR lands. The per-Model LLM route (`06` §3.2.1) stays a documented future option only — it does not fix the dropped thinking blocks. | 02 FR-054, Q-37; 03 ADR-008; 05 §3.2; 06 §3.2, GAP-01 | Without the PR no effort values beyond `default`. |
| A-10 | `04` I-25, I-26; `08` I-27; I-06-18; this pass | **Text changes needed in `00`/`01`/`02`** (not edited here; `03`–`08` already follow the proposed default). See the list below the table, (a)–(j). | Apply as listed. | 01, 02 | Documents stay inconsistent with `03`–`08`. |
| A-11 | Q-36 (a)–(i), DM-Q-19, DM-Q-21, DM-Q-17, D-Q-37, T-22, R-21, FR-170, FR-171, FR-173, FR-174, FR-183 | **Endpoint details.** (a) kind defaults like Connection (adminEdit, admin-only creation); (b) default flags on create `internal` only; (c) name ≤ 63, reserved `healthz`, `livez`, `readyz`, `metrics`; (d) one Credential per Endpoint enforced (reject a Credential already used by another Endpoint); (e) disabled → `404`; (f) warning — or second confirmation — for `open` + `external`; (g) keep the external-system configuration URL of `webhook` Endpoints?; (h) deletion blocked while Workers subscribe; Credential not deleted with the Endpoint; (i) see A-12; disabled Endpoint is `Ready` with `Enabled=False` (DM-Q-19); one fixed GitHub-compatible signature scheme vs per-Endpoint settings (DM-Q-17, Q-12). | As listed; (f) warning only, optional per-source rate limit (off); (g) keep as optional reminder link; signature settings per Endpoint with GitHub-compatible defaults. | 02 §4.16, UC-19, UC-20; 04 E39–E44; 05 §3.8, DM-INV-33…39; 06 §6; 08 AC-ENDPOINT | Local schema/UI changes. |
| A-12 | D-Q-34, Q-36 (i), FR-176, GAP-33, V-26, ASM-15, R-22, `08` I-24, SP-29 | **DNS automation.** The Endpoint name is a path segment, so the host is per side: DNS records are per side hostname, not per Endpoint. Which automation? | external-dns with the Gateway API HTTPRoute source publishes the side hostname from the generated `adc-ep-<e>-<side>` routes into `inbound.<side>.dns.zone` (one record per side, removed with the last route); without `dns` the state is `NotManaged` and the platform creates one record per side once. | 02 FR-176; 04 §9.1, D-Q-34; 06 §6.2; 07 IT-RA-25, IT-EDGE; 08 `DNS_RECORD` | Per-Endpoint hostnames would change the URL form decided in `00` §14.1. |
| A-13 | D-Q-35, I-06-22, FR-141, `07` I-55 | **Internal-side ingress default.** Internal Gateway + DNS, or the internal base URL pointing directly at the proxy Service? | Internal Gateway + DNS when the platform has one, else the proxy Service URL; dev default: proxy Service. A side without chart-managed ingress reports `IngressReady=Unknown, ExternallyManaged` and `DNSReady` `NotManaged` (proposed, `06` §8). | 04 §9.1, §9.3; 06 §6.2, §8; 07 IT-EDGE-05, IT-RAG-40 | Chart defaults only. |
| A-14 | Q-26, `08` I-14, UC-19, FR-043 | Generated Endpoint secret/token Credential is adminEdit by kind default, so users cannot rotate it even on a user-editable Endpoint. Inherit the Endpoint's flags? | adminEdit set (kind default); admin may override at creation. | 02 UC-19; 04 E39/E42; 08 AC-CRED-06 | Inheriting lets developers self-manage Endpoints. |
| A-15 | Q-13, DM-Q-6, D-Q-36, UC-14 | **Rotation without caller downtime** for webhook secrets and bearer tokens: overlap window (`previous` value accepted) or a second Endpoint? | Overlap via `previous` for both; alternative documented. | 02 UC-14, FR-044; 04 D-Q-36; 05 §3.1; 06 §6.4 | No overlap → outages during rotation. |
| A-16 | `07` I-42, NFR-010, FR-079, UI-7, E38 | **Neutrality scope**: may E38 and the Worker form show default-AgentTemplate presets (MCP tool and Skill names, runtime-specific)? | Exempt only that admin-visible, read-only panel with console wording. | 02 NFR-010, FR-079; 04 E38; 07 IT-UI-15; 08 AC-NEUT-03 | Strict neutrality hides presets from users. |
| A-17 | Q-27, FR-093, DM-INV-18, `05` I-8 | Reject Workers whose Connections overlap on one origin with different Credentials, or warn only? (Per-Connection addressing removes runtime ambiguity.) | Reject (as specified); `05` recommends a warning. | 02 FR-093; 05 DM-INV-18; 08 AC-EGRESS-10 | Relaxing allows read-token + write-token set-ups on one origin. |
| A-18 | Q-10 (concurrency part), GAP-10, V-22, SP-28 | Optional max concurrency per Runtime Agent (`maxConcurrentInvocations`) enforced at agentgateway; sync/sync-streaming → `429`; async → `429` or queued? | `429` for all modes (no queue). | 02 Q-10, UC-22 3b; 05 §3.6; 06 §6.3 | A queue needs a store the console must not have (FR-130). |
| A-19 | FR-141, FR-144, DM-INV-37 | **Internal base URL required, external optional**; without an external base URL no Endpoint can set `external`. | As stated. | 02 FR-141, UC-18; 04 §9.1; 05 DM-INV-37; 08 AC-INVOKE-23 | A mandatory external URL forces a public host. |
| A-20 | Q-20, `08` I-9, Q-30 (residual) | Performance targets: Runtime Agent readiness, rotation propagation, Endpoint reload, ingress/DNS changes; proxy streaming overhead (former NFR-043). | `02` §7.5 values; tests use `T_ready` 300 s, `T_rotate`, `T_reload`, `T_edge` (`08` §2.4). | 02 §7.5; 08 §2.4, AC-NFR | Acceptance thresholds. |
| A-21 | Q-12 | Webhook verification details: HMAC-SHA256 over the raw body, constant-time, optional replay window, 1 MiB limit; duplicate delivery → `202` with the original task id; rate limit counts failures only. | As stated. | 02 FR-172, FR-179; 04 C17; 08 AC-ENDPOINT | Minor. |
| A-22 | Q-1 | Name limits Worker 40 / Model 22 / others (incl. Endpoint) 63; names immutable; reject duplicate Runtime Agent ids. | As stated. | 02 FR-030, FR-072, FR-171; 05 DM-INV-01…05 | Longer names need another id scheme. |
| A-23 | Q-7 | Console login: OIDC; admin role from a group claim in Helm values. | As stated. | 02 FR-001/002; 04 C3; 08 AC-AUTH | Changes C3 and bootstrap. |
| A-24 | Q-5, Q-8 | Explicit, audited reveal of non-adminEdit Credential values; referenced objects cannot be deleted (409, no cascade); deleting a console-managed Credential deletes its value. | As stated. | 02 FR-016, FR-031, FR-045; 04 E8, E16 | UX and audit changes. |
| A-25 | Q-3 | adminConnect on a Credential governs binding it to Models/Connections/GitRepositories/Endpoints; on a Worker it has no MVP effect. | As stated. | 02 FR-015, §5; 08 AC-PERM | Minor PolicyEngine change. |
| A-26 | Q-9, Q-21, DM-INV-21 | Prompt chain: no nesting, `"\n\n"` separator, latest version, 64 KiB / 256 KiB, at most `18 − D` distinct Prompts; telemetry content off in logs, truncated in traces; deep links via Helm URL templates. | As stated. | 02 FR-060…067; 05 DM-INV-20/21; 06 §5.3 | Raising the cap needs pre-rendering. |
| A-27 | Q-23, DM-Q-20 | Generated prompt sections (Connection usage; one clone-instruction form per GitRepository, default branch from `origin/HEAD`). Explicit branch field for repositories whose working branch is not the default? | As stated; no branch field. | 02 FR-102, FR-112; 05 §3.4; 06 §5.2 | Prompt goldens change. |
| A-28 | Q-16 | Status vocabulary `Committed/Syncing/Synced/Ready/Degraded/Error` + `Deleting/Unknown`; 409 on stale version; `Error/SyncTimeout` after 10 min. | As stated. | 02 §8; 04 §6.1; 05 §2.4 | UI/API enums. |
| A-29 | Q-18, NFR-051, D-Q-16 | Audit as structured logs in Loki (`stream=audit`) + git history; ≥ 90 days. | As stated. | 02 FR-162; 04 C14 | A separate store conflicts with FR-130. |
| A-30 | Q-19 (residual), FR-053 | Inference egress implicitly allowed; key injected by the runtime from the ModelConfig. | As stated. | 02 FR-053; 06 §3.2, GAP-17 | — |
| A-31 | Q-15, DM-Q-2, DM-Q-3, DM-Q-4, DM-Q-5, DM-Q-11, DM-Q-15, DM-Q-16 | Data-model confirmations: GitOps layout and commit format; namespaces `adc-objects`, `adc-status`, `adc-runtime`, `adc-egress`, `adc-secrets`, `adc-system`; Credential types; Prefix/Exact rules only; size caps (≤ 10 Models, ≤ 32 Connections, ≤ 8 GitRepositories, ≤ 16 Endpoint subscriptions, ≤ 50 chain items); envelope keys; status ConfigMaps; short-lived reveal copy. | As in `05`. | 05 §2, §3, §8, §11 | Local schema/layout changes. |
| A-32 | Q-22 (informational) | Whoever creates the to-do-list Connections (`02` §4.11) decides per Connection which restrictions egress rules enforce vs the credential's own scope (SigV4, EKS tokens, SonarQube, Elasticsearch, GHCR redirects). | Informational; no product feature. | 02 §4.11 | — |

**A-10 — text changes needed in `00`/`01`/`02`** (cited exactly; `03`–`08` already implement the
right-hand side):

* (a) `02` UC-22 step 3 async: "the runtime's task path is appended after the Runtime Agent id,
  FR-187" → retrieval is JSON-RPC `GetTask` on the same Endpoint URL (kagent serves no task path,
  GAP-34). `02` FR-187: "This lets callers use the runtime's own sub-paths (e.g., A2A agent card or
  task retrieval for async results)" → task retrieval is not a sub-path on kagent; the example
  `…/review-alpha/tasks/42` illustrates pass-through only. Same example in `01` "Endpoint URL".
  `02` UI-22 (and UI-17) should carry the help text of A-01. Depends on A-01.
* (b) `02` FR-179: "(Ordering of the `404`/`401` checks, so that authentication failures on known
  Endpoints do not reveal subscriptions, is a proxy design item.)" → state the proposed order:
  authentication first (`401`), then the subscription check (`404`) (`04` D-Q-29). `01` "Webhook
  Endpoint" ("unknown Endpoint, unknown Runtime Agent or non-subscribed Worker → 404, bad signature
  → 401") and "Endpoint subscription" should say the `404` applies after successful authentication.
* (c) `02` Q-41 uses the A2A v0.3 names: "`message/stream` → sync-streaming; `message/send`
  blocking → sync; `message/send` non-blocking → async" → A2A 1.0 as served by kagent:
  `SendStreamingMessage`; `SendMessage`; `SendMessage` with `configuration.returnImmediately:
  true` (`03` ADR-006, `06` §6.4).
* (d) `02` still marks the decided `400` as proposed although `00` §17 accepted it: UC-10 3e
  "(FR-186; status code proposed, Q-41)"; UC-22 step 1 "(how the mode is requested: proposed,
  Q-41)"; UC-23 step 1 "(Q-41)" (no reference to the decided form); FR-179 "is rejected (status
  code proposed, Q-41)"; FR-186 "(proposed; how the mode is expressed in the request and the
  status code for a disallowed mode: Q-41)"; `01` "Invocation": "(how the mode is requested and
  the `400` for a disallowed mode: proposed, `02-spec.md` Q-41)".
* (e) `02` FR-180 "result retrieved later through the Inbound Auth Proxy" and UC-10 step 4
  "Responds `202 Accepted` with the runtime task ID" → per A-03 (no retrieval on `webhook`
  Endpoints) and A-02 (proxy delivery id after the accept timeout). `01` "Invocation" async
  ("retrieves the result later from the runtime (through the Inbound Auth Proxy)") likewise.
* (f) `02` FR-141: "The **external** base URL is **optional** (proposed, `04` D-Q-21)" — `04`
  D-Q-21 is the withdrawn external-caller-authentication question; cite A-19 instead.
* (g) `02` §10 intro lists resolution markers only up to r4 ("**RESOLVED 2026-12-10 r4**") while
  Q-41 is "RESOLVED 2026-12-10 r5"; the Conventions bullet likewise stops at r4.
* (h) `02` §9 "Traceability to inputs" has no row for `00` §17 (should list FR-179, FR-186,
  UC-10, UC-22, UC-23, Q-41).
* (i) `01` header: "latest: §16, decisions of 2026-12-10 round 4" → §17, round 5.
* (j) `02` FR-174 / FR-176 use "ingress(es)" per Endpoint; per A-12 DNS is per side hostname
  and only the ingress route is per (Endpoint, side).

`00` itself needs no text change; its §15.3 pass-through decision is the subject of A-01.

### A.2 Platform / operations confirmations (platform admin; confirm with the product owner)

| # | Source IDs | Question | Proposed default | Docs affected | Impact if changed |
|---|---|---|---|---|---|
| A-33 | D-Q-04, DM-Q-1, T-07 | GitOps repo protection: only the console's git identity pushes to the console path; humans via PR merged by admins. | Yes; optional CI check of `Console-Role` trailers. | 04 §6.2, §7.6; 05 §2.2 | Git writers otherwise bypass console authorization (C-19). |
| A-34 | D-Q-15, ASM-09, SP-20, R-08 | MVP ingress: AWS API Gateway (~30 s integration timeout) vs sync/streaming calls on the external side. | Route the external Endpoint host via ALB/NLB (or a streaming-capable variant); origin-verify header. | 04 §9.4; 08 AC-INST-10 | External streaming unusable otherwise. |
| A-35 | D-Q-08, D-Q-38 | Per-replica state: idempotency keys (console) and webhook dedupe / auth-failure buckets (proxy, 2 replicas). | Accept for MVP; sticky routing or a shared store later. | 04 §4.3.1, C17 | Rare duplicate dispatch. |
| A-36 | D-Q-19 (hardening), D-Q-23, D-Q-24, `04` I-12, I-06-8 | Proxy Secret RBAC in a dedicated namespace; reveal lifecycle (`adc-reveal-<cred>` deleted after read, swept after 2× timeout); overwrite guard for existing entries; ESO key mapping for the Kubernetes-backed store. | As in `04` §10.1; mechanics revisit (`00` §14.6). | 04 C5, C17, §7.5; 06 §3.1.1 | Exposure / compatibility with the installed ESO. |
| A-37 | D-Q-05, D-Q-14 | Role changes mid-session (TTL 8 h, idle 1 h); gateway-token revocation API (not in MVP). | As stated. | 04 C3, §7.4 | Manual incident response. |
| A-38 | D-Q-01, D-Q-02, D-Q-03, D-Q-11, D-Q-12, D-Q-13, D-Q-26, D-Q-27, D-Q-28, DM-Q-8, DM-Q-10 | Low-impact design confirmations: unstructured runtime types; egress prefix `/c/<connection>/<origin>/`; per-agent authz via one key Secret per Connection; optional admission webhook (off); no browser tracing; sampling 0.2; routing table `adc-inbound-routes`/`routes.yaml`; Gateways `adc-edge`/`adc-ingress`; clone dir `/tmp/repos/<name>`; audit annotations informational. | As in `04` §10.1 / `05` §11. | 04, 05, 06 | Local to the design. |

---

## B. Technical spikes and verifications

Spikes are defined in `07` §6 (tier T3, platform-pinned versions); GAP/V IDs are canonical in
`06`. Withdrawn: SP-04, SP-09, SP-10, SP-22. Blocking spikes in **bold**.

| # | Spike | GAP / V / other IDs | What must be proven | Blocks |
|---|---|---|---|---|
| B-01 | **SP-32** | GAP-35, V-25, `08` I-26, A-16 (`08`) | kagent honours the A2A request form: `SendMessage` + `returnImmediately: true` returns a Task without waiting (also without an accepted task); `SendMessage` returns the final result; `SendStreamingMessage` streams. | Per-request modes (`00` §17); A-02; IT-PROXY-17/19/45; AC-ENDPOINT-14, AC-INVOKE-15…17. |
| B-02 | **SP-31** | GAP-34, V-24 | Verbatim remainder and query through `adc-ingress` (`ReplacePrefixMatch`, no normalisation); record kagent's answer for remainders. | FR-187; A-01; IT-PROXY-46/47; AC-ENDPOINT-15. |
| B-03 | **SP-23** | GAP-30, V-19, ASM-01 | Inbound A2A via `adc-ingress` to kagent: `SendMessage`, `SendStreamingMessage`, `GetTask`; agent-card URL rewrite with the side host; SSE unbuffered; identity header pass-through. | Every agent call and webhook; IT-RAG-32, IT-PROXY-17…20. |
| B-04 | **SP-05** | GAP-18, GAP-36, V-9, V-10 | kagent `trusted-proxy` with the proxy-issued JWT (`sub: endpoint:<e>`): header, claims, keys, unknown-key behaviour, task/session ownership; A2A Service name/port. | Identity forwarding; IT-IDF-02, IT-PROXY-17/23. |
| B-05 | SP-33 | GAP-36, V-29 | Task/session visibility when callers share `endpoint:<e>` (`GetTask`, `ListTasks`, `contextId` reuse). | A-04; IT-PROXY-23. |
| B-06 | **SP-01** | GAP-07, V-4, V-5 | `apiKeyAuthentication` per HTTPRoute with one key Secret per Connection (right key 200, other 401; `sha256:` keys; `Tc_route`; key header stripped). | Isolation between Workers (T-06); IT-EGW-06/07/11, IT-RAG-06/09. |
| B-07 | **SP-02** | GAP-07, V-3 | kagent EgressPolicy replaces the placeholder `X-ADC-Gateway-Token`; behaviour without / with a non-placeholder value; live updates. | Per-agent egress authorization; IT-EGW-15, IT-PRS-01/10. |
| B-08 | SP-21 | GAP-27, V-28 | Own harness image (`golang-adk` + `curl`, `jq`) runs as UID 65532 with the installed kagent release; agent runs `curl` with the placeholder header and `git clone/fetch/push` via the gateway. | Every Connection/GitRepository use; A-08; IT-HIMG, AC-EGRESS, AC-GITREPO. |
| B-09 | SP-24 | GAP-29, V-23, V-1 | PushSecret writes one property of an existing entry without touching others; never-delete policy; reveal via short-lived ExternalSecret + `force-sync`. | Credential read/write of existing entries; IT-SW-17/19, IT-ESO. |
| B-10 | **SP-07** | GAP-20, R-09 | Rotated Secret data reaches kagent, agentgateway and the proxy without restart (`Tc_rotate`). | UC-14; A-15; IT-ESO-05/06, IT-EGW-10/11, IT-PROXY-10/41. |
| B-11 | **SP-11** | GAP-23 | One trace id from side ingress → proxy → `adc-ingress` → kagent → egress route → origin `traceparent`. | `00` §8; IT-TEL-05/06, AC-OBS-01. |
| B-12 | **SP-29** | GAP-33, V-26, ASM-15 | external-dns (HTTPRoute source) publishes one record per side hostname; deletion with the last route; readiness observation. | A-12; IT-RA-25, IT-RAG-42, IT-EDGE-02/03. |
| B-13 | SP-30 | GAP-30, GAP-33, V-27, ASM-16 | Side Gateways, Cloudflare tunnel (dev) and AWS API Gateway (MVP, manual) preserve path/query byte for byte and do not buffer SSE. | FR-187, sync-streaming; IT-EDGE-06. |
| B-14 | SP-03 | GAP-17, V-13 | An Agent with `egressPolicyRefs` still reaches its Model provider origin. | Inference for Workers with Connections; IT-EGW-17. |
| B-15 | SP-15 | V-1, ASM-04, ASM-05, `04` I-12, I-06-8 | ESO fields (`force-sync`, `target.template` + `b64enc`, PushSecret `deletionPolicy`, `remoteRef.version`/`property`) and Kubernetes-backed-store key mapping. | Credential materialisation; A-36; IT-ESO, IT-RA-04. |
| B-16 | SP-26 | GAP-32, V-20, V-21, ASM-10, ASM-12 | VAP CEL on the platform's Kubernetes version; ArgoCD tolerates controller finalizers on ConfigMaps and prunes correctly. | Admission guards (C8), deletion flow; IT-ADM-12…16, IT-FI-07. |
| B-17 | SP-18 | GAP-26, V-15 | Editing an included prompt-library ConfigMap triggers a new Agent revision. | FR-066, UC-17; IT-RAG-26, AC-PROMPT-04. |
| B-18 | SP-27 | GAP-28 | Default-template MCP tools/Skills that need egress reach their targets only through Connections or explicit Helm egress. | `00` §13.2 presets; IT-RAG-27/34. |
| B-19 | SP-28 | GAP-10, V-22 | agentgateway per-route concurrency limit field and rejection status. | A-18; IT-PROXY-26. |
| B-20 | SP-16 | GAP-15, V-2, V-6, V-10, V-12 | Service DNS/port of `adc-egress`/`adc-ingress`; kagent A2A Service; `caCertificateRefs` kind; ReferenceGrants. | Base URLs, goldens; IT-EGW-01/12, IT-RAG-32. |
| B-21 | SP-14 | ASM-02, ASM-03 | ArgoCD `Application.status` fields and refresh annotation. | Lifecycle states; IT-ARGO-01, IT-OS-16. |
| B-22 | SP-17 | V-11 | Effect of Agent delete/recreate on Sessions and running tasks. | Delete-confirmation text; IT-RA-27. |
| B-23 | SP-06 | GAP-19 | `backend.auth.aws` signs with a per-Connection credential. | SigV4 Connections (else `NotSupported`). |
| B-24 | SP-08 | GAP-21 | Where kagent exposes token usage. | FR-153 token metric. |
| B-25 | SP-12 | GAP-24 | Attribute carrying the agent name on kagent spans/logs. | Telemetry correlation. |
| B-26 | SP-13 | GAP-25 | agentgateway tracing/access-log attribute names. | Egress metrics per Connection. |
| B-27 | SP-19 | GAP-13, V-7 | Query-parameter credential injection field. | `in: query` bindings (header only in MVP). |
| B-28 | SP-20 (manual) | ASM-09 | AWS API Gateway timeout vs webhook `202` and sync/streaming external calls. | A-34; AC-INST-10. |
| B-29 | SP-25 (post-MVP) | GAP-31 | kro/Crossplane compose runtime objects without double ownership. | Later storage backends (`00` §13.11); IT-SWAP-07. |
| B-30 | — (platform confirmation) | ASM-06, ASM-07, ASM-08, ASM-11, ASM-14, A7-1…A7-12, A-4, A-5, A-8, A-11, A-12, A-15 (`08`) | Alerting + Grafana; Collector contrib components; kagent watches `adc-runtime` in `trusted-proxy` mode; NetworkPolicy-enforcing CNI; kind capacity for CI; test CA trust; logs in Loki; test ESO store with PushSecret; default-template presets via Helm; `stub-dns` and test ingress classes. | Test environments and platform prerequisites. |

Known runtime limitations accepted without a spike (`06` §10): GAP-01 (effort beyond `default`
needs the upstream PR, A-09), GAP-03, GAP-04 (single-repo workspaces → clone instructions),
GAP-06 (inbound auth in the proxy), GAP-09 (Prompt cap), GAP-11 (push callbacks are a caller
concern), GAP-12 (absolute URLs/redirects, C-02), GAP-14 (no glob rules). GAP-34 is accepted
pending A-01.

---

## C. Risks

Canonical risk IDs are `04` §10.2 (R-nn); R-07 and R-11 are withdrawn, R-12 is resolved (its
remainder is R-23).

| # | IDs | Risk | Impact | Likelihood | Mitigation |
|---|---|---|---|---|---|
| C-01 | R-18, GAP-34 | Callers expect REST-style task URLs appended to the Endpoint URL; kagent answers 404. | Failed integrations, confusion. | High | UI-22 help text, JSON-RPC `GetTask` on the bare URL (A-01, A-10 (a)). |
| C-02 | R-02, GAP-12 | Agents do not reliably send the placeholder header / path-prefixed URLs. | Egress calls fail closed. | High | Generated usage section with examples; MCP tools per Connection later. |
| C-03 | R-06, T-09 | Prompt injection via webhook payloads or fetched content. | Misuse of allowed Connections (writes). | High (inherent) | Least-privilege Connections; branch protection by admins (UI-18); audit; human review. |
| C-04 | R-05 | kagent API churn (alpha `v1alpha3`). | Adapter breakage. | High | Adapter isolation (NFR-011); contract tests per version; pinned platform. |
| C-05 | R-01, GAP-07 | Per-agent gateway authorization cannot be expressed as designed. | Weaker isolation between Workers (T-06). | Medium | SP-01/SP-02 first (B-06, B-07); CEL on API-key metadata, per-Worker listener, Istio ambient. |
| C-06 | R-03, GAP-18, T-17 | kagent trusted-proxy trusts unverified JWTs; anything bypassing the proxy can impersonate. | Identity spoofing. | Medium | NetworkPolicies (enforcing CNI, ASM-14); kagent never public; TokenReview later. |
| C-07 | R-14 | Inbound Auth Proxy on the path of every call to every Endpoint. | Proxy outage = no calls. | Medium | 2 replicas, PDB, stateless, last-good routing table. |
| C-08 | R-19, GAP-35 | kagent does not honour `returnImmediately` / the request form as assumed. | Slow webhook acceptance, sender retries; modes indistinguishable. | Medium | Accept-timeout fallback, dedupe (A-02); SP-32 early (B-01). |
| C-09 | R-20, GAP-36, T-23 | Callers of one Endpoint see each other's tasks/sessions. | Information disclosure between callers. | Medium | One Credential per Endpoint; webhook Endpoints refuse task operations (A-03, A-04). |
| C-10 | R-21, T-22 | `open` Endpoints on the external side invite abuse. | Inference cost, data exposure. | Medium | Admin-only creation, UI warning, rate/concurrency limits, dashboards (A-11 (f)). |
| C-11 | R-22, GAP-33 | Side ingress/DNS mechanics (external-dns, API Gateway custom domains, tunnel hostnames, SSE buffering) unverified. | Endpoints never ready, or streaming broken at the edge. | Medium | One DNS record per side, `NotManaged` mode, SP-29/SP-30 (A-12, B-12, B-13). |
| C-12 | R-23, V-28 | Own harness image must be rebuilt for every kagent release. | Agent pods fail or lack tools after an upgrade. | Medium | CI build per kagent version; digest pinning (A-08). |
| C-13 | R-15, R-16, GAP-29 | Reveal creates a plaintext Secret copy; PushSecret partial updates of shared existing entries unverified. | Exposure window; breaking other consumers. | Medium | Short-lived reveal copy; never-delete policy; overwrite guard (UI-20); `allowWrite` switch (A-36, B-09). |
| C-14 | R-13, GAP-32 | No server-side schema validation for ConfigMap storage. | Invalid objects reach the controller. | Medium | VAP, console validation, controller `InvalidSpec`; optional webhook. |
| C-15 | R-08, ASM-09 | API Gateway timeouts break streaming / long sync external calls. | External streaming unusable. | Medium | ALB/NLB path (A-34). |
| C-16 | R-04 | GitOps latency exceeds NFR-042. | Slow feedback. | Medium | ArgoCD refresh annotation, push webhook, progress states, `SyncTimeout`. |
| C-17 | R-09, GAP-20 | Rotated secrets not picked up without restart. | Stale credentials. | Medium | SP-07 (B-10); annotation bump to force a revision. |
| C-18 | GAP-26 | Prompt edits do not reach running agents until another change. | FR-066 silently unmet. | Low–Medium | SP-18 (B-17); content-hash annotation. |
| C-19 | T-07 | Out-of-band commits to the GitOps repo bypass console authorization. | Git admins are de facto console admins. | Medium | Branch protection, VAP writer restriction, trailer checks (A-33). |
| C-20 | R-17 | Helm changes to the default AgentTemplate change every Worker on the next reconcile. | Unexpected behaviour change. | Low | Template hash annotation; `RuntimeTemplateChanged` events; reviewed releases. |
| C-21 | R-10 | Single-replica console is a SPOF for setup. | Setup downtime only; Endpoints unaffected. | Low | Stateless design permits 2 replicas (A-35). |

---

## Counts

* **Resolved:** 5 rows (rounds r2, r3, r4, r5 and the final document-alignment pass).
* **A. Product-owner decisions:** 38 rows — 32 product decisions (A-01…A-32; A-10 bundles the
  ten text changes (a)–(j) needed in `01`/`02`) and 6 platform / design confirmations
  (A-33…A-38).
* **B. Technical spikes / verifications:** 30 rows — 29 spikes (SP-01…SP-33 without the withdrawn
  SP-04, SP-09, SP-10, SP-22; 9 blocking; SP-25 post-MVP) and 1 platform-confirmation group (B-30).
* **C. Risks:** 21 rows.
