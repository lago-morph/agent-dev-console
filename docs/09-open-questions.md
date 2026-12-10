# 09 — Consolidated Open Questions, Spikes and Risks

Status: **Draft — proposed, pending product-owner review.** Rewritten 2026-12-10 after the
product-owner decisions of `00-inputs.md` §13.

This register is the single, de-duplicated list of everything still open across `02`–`08`. It
replaces the previous register. Each row keeps the **stable source IDs** used in the other
documents (spec questions Q-n `02` §10; data-model questions DM-Q-n `05` §11; design questions
D-Q-nn `04` §10.1; runtime gaps GAP-nn `06` §10 and verification items V-n `06` §12; spikes SP-nn
`07` §6; risks R-nn `04` §10.2; assumptions ASM-nn `04` §12, A7-n `07` §9, A-n `08` §11; open
issues I-n of `04` §11, `05`, `06` §13 (numbered I-06-1…I-06-17), `07` §8, `08` §9). Row numbers (A-01…, B-01…,
C-01…) are local to this file and not referenced elsewhere.

A **proposed default** is what all documents currently implement, marked "(proposed)" there.
Nothing in groups A–C is decided until the product owner confirms it.

Ordering inside each group: most consequential first.

---

## Resolved 2026-12-10 (`00` §13) — removed from the register

| `00` | Decision | Items closed (source IDs) |
|---|---|---|
| §13.1 | Default = multi-provider kagent harness; Claude/Codex harness only for Workers needing their specific features. | D-Q-17; `04` I-11. (Override mechanics remain open: A-04.) |
| §13.2 | MCP tools and Skills may be preset in the admin/platform-configured default AgentTemplate; not editable in the console. | Former "may the MVP add a tool / MCP server" question (former A-1 part); FR-079. |
| §13.3 | Reasoning effort is applied: adaptive thinking + `output_config.effort`; Model `reasoning` maps to it. | Q-19 (reasoning part), D-Q-18 (inference via the per-Model LLM route adopted to implement it), `08` I-12; "stored but not applied" withdrawn. (Verification and flag default remain: A-05, B-02.) |
| §13.4 | Assume `curl` and `git` in the harness image; fallbacks (a) preparation step, (b) image layer. | Q-24, `08` I-3 (spec part). (Residual: A-06, B-01.) |
| §13.5 | Associations are "contains" relations; the containing object owns adminRelate; contained object's adminConnect governs adding. | Q-2, DM-Q-14, `08` I-21, `08` I-22; FR-017…FR-020 rewritten. (Residual: A-03, A-08.) |
| §13.6 | Console is purely for setup; no invocation, no invocation history; callers go through an auth proxy → agentgateway → runtime. | Q-4, Q-17, Q-10 (queueing part), D-Q-06, D-Q-07, D-Q-09, FR-080…FR-086 and UC-9 withdrawn, GAP-16, GAP-22, V-8, SP-04 (console part), SP-09, SP-10, R-07, `07` I-7/I-8/I-12, `04` I-08/I-09. (New open items: A-01, A-02.) |
| §13.7 | Separate internal and external base URLs; endpoint `<base-url>/<worker-name>-<model-name>`; console displays them. | FR-087 decided. (Optionality of the external URL: A-07.) |
| §13.8 | Console reads and writes credential values, incl. pre-existing entries, via ESO (PushSecret / ExternalSecret); mechanics to revisit. | Q-6. (Mechanics: A-10, B-06.) |
| §13.9 | Branch rules: console reminds admins to set branch protection / scope tokens; no console enforcement. | Q-14, GAP-08, `08` I-13, `04` I-07. (Convention detail: A-29.) |
| §13.10 | Webhook 404 (unknown ID) vs 401 (bad signature) accepted as proposed. | Q-25. |
| §13.11 | Storage starts with ConfigMaps (kind in an annotation) behind a modular storage interface (later CRDs, kro, Crossplane). | ADR-001 (storage choice), Q-15 (runtime-output part), `04` I-02. (Backend swap later: B-25.) |

Also closed in the final consistency pass (document alignment, no product decision):
`04` I-13, I-14, I-15, I-16, I-17, I-18, I-19, I-22; `07` I-32…I-41, I-43, I-44; D-Q-22 (CredentialStore
naming in all documents).

---

## A. Product-owner decisions

| # | Source IDs | Question | Proposed default | Docs affected | Impact if changed |
|---|---|---|---|---|---|
| A-01 | Q-30, D-Q-19, `04` I-21, `06` I-06-12, `08` I-18, A7-9 | Who builds and operates the **inbound auth proxy** that sits in front of every agent call and webhook (`00` §13.6)? Its performance targets (streaming overhead, formerly NFR-043)? | Built and shipped by this project as a separate Go deployable `adc-inbound-proxy` (own image, Deployment, ServiceAccount, Helm sub-chart of the console chart), configured from console objects (routing table ConfigMap) and secret/ESO; 2 replicas + PDB (R-14). | 02 Q-30; 03 ADR-004; 04 C17, §4.2.14, §9.1; 06 §6; 07 IT-RT/IT-CAUTH/IT-IDF/IT-PROXY; 08 §3.1, AC-INST-01 | Determines the SUT boundary, who fixes proxy defects, release coupling, and whether ~40 component tests are code tests or configuration tests. Adopting a platform proxy needs a webhook-HMAC plug-in. |
| A-02 | Q-31, D-Q-20, D-Q-21, `04` I-20, `06` I-06-13, `07` I-45, `08` I-17 | How does the proxy authenticate **internal** and **external** callers, and which identity is forwarded/logged? (Only webhook shared-secret auth is decided, `00` §5; Keycloak/OIDC JWT is "not yet", `00` §12.) | Webhooks: shared secret/HMAC on the external listener. Internal base URL: always through the proxy; caller identity from an asserted `X-ADC-Caller` header + NetworkPolicy (`internal:<caller>`, unverified, documented). External direct agent calls **disabled** (`inboundProxy.external.agentCalls.enabled: false` → 401 `externalAgentAuthNotConfigured`). | 02 Q-31, FR-088; 04 C17, §4.3.5 proxy error model, §7.2; 06 §6.3; 07 IT-CAUTH, IT-PROXY-21/36; 08 AC-INVOKE-15…18/22, AC-INST-10 | Without a decision the MVP-must agent-call criteria can be verified only from inside the cluster. An external scheme (OIDC bearer, API keys) adds a CallerAuthenticator plug-in, secrets and tests. |
| A-03 | Q-28, FR-021, DM-INV-23 | Deleting a **containing** object (e.g. a Worker) that has adminRelate set removes its contained lists: admin-only? | Yes — admin-only when it contains ≥ 1 entry (`403 adminRelate`). | 02 FR-021, §5; 04 §4.2.2 step 6, E8; 05 DM-INV-23; 08 AC-PERM | If not, a user could remove protected associations by deleting and recreating the Worker; PolicyEngine and matrix rows change. |
| A-04 | Q-32, DM-Q-9, DM-INV-27, GAP-05, SP-17 | **Harness override** mechanics (`00` §13.1): who may select the Claude/Codex harness, interaction with Models, mixing per Model? | Admin-only per-Worker profile override from the allow-list `runtime.kagent.harnessOverride.allowedProfiles` (`default` = kagent harness, `claude`, `codex`); one profile per Worker (no per-Model mix); profile change recreates Runtime Agents after confirmation; settings a harness cannot apply are reported in `unappliedSettings` (e.g. Claude harness ignores `maxTokens`, GAP-02). Compatibility of the Claude/Codex harness with Models of other providers is not yet specified (suggested: reject at save). | 02 FR-023, FR-077, UI-7; 04 §4.2.2, E38; 05 DM-INV-27; 06 §3.2; 08 AC-WORKER | User-selectable harnesses or per-Model mixing change the permission model, the Worker schema and fan-out. |
| A-05 | GAP-01, V-18, R-11, SP-22, `06` I-06-15, `08` I-19, A-13 (`08`) | **Reasoning Helm flag default and thinking-block risk.** `00` §13.3 requires reasoning effort, but the kagent harness drops thinking blocks in tool loops, which the provider may reject. Ship with `runtime.kagent.reasoning.enabled` off until verified? Fallback if the spike fails? | Default `false` until SP-22 passes, then `true`; while off, Models stay usable and report the informational condition `ReasoningDisabledByPlatform` (Model detail page, UI-19). If SP-22 fails for the kagent harness: reasoning only via the Claude harness profile (A-04) or after an upstream kagent fix. | 02 FR-054, UI-19; 03 ADR-008; 04 R-11, §9.1; 05 §3.2; 06 §3.2; 07 IT-LLM-03/04/07; 08 AC-MODEL-10…13 | A failing spike means `haiku-low` and `haiku-high` behave identically on the default harness, i.e. §13.3 is not delivered for the default harness in MVP. |
| A-06 | GAP-27, V-14, R-12, ASM-13, SP-21, `06` I-06-16, `08` I-3, A-2 (`08`) | **`curl` is not in the stock kagent harness images** (`git` is); fallback (a) needs a preparation hook that was not found. Accept fallback (b) — a console-provided image layer — as the MVP default? | Yes: chart value `runtime.kagent.harnesses.<h>.image` points at a harness image with a `curl` layer built by this project; switch to (a) if kagent adds a preparation hook. | 02 FR-103; 04 R-12, §9.1; 06 §5.2.1; 07 SP-21; 08 AC-GITREPO-13, AC-EGRESS | Without `curl` agents cannot call Connections (core MVP value). Owning an image layer adds a build/patch obligation per kagent release. |
| A-07 | FR-141, UC-18 (1b), D-Q-25, `08` I-16 | **External base URL optional.** Docs now make the internal agent base URL required (Helm validation fails without it) and the external one optional (empty = external agent access disabled; then an explicit webhook external URL is required). Both base URLs must share the same path. Confirm. | As stated. | 02 FR-087, FR-141, UC-18, UI-17; 04 C18, §4.2.15, §9.1; 06 §6.3; 08 AC-INVOKE-23 | Making external mandatory forces a public agent host even when external calls are disabled (A-02); different paths need per-listener routing tables. |
| A-08 | DM-Q-12, FR-018, UI-6 | **adminRelate on kinds that contain nothing** (Prompt, Credential) has no effect after `00` §13.5. Keep the field (checkbox shown disabled with a hint) or drop it from those kinds? | Keep for schema uniformity; checkbox disabled with hint. | 02 FR-018, UI-3, UI-6; 05 §1.3, §3; 08 AC-PERM | Dropping it conflicts with `00` §3 UI text ("three checkboxes next to Save") for those kinds; schema change only. |
| A-09 | Q-19 (remaining part), `00` §10 | **Model naming for the notes' `terra-medium` / `sol-medium`.** Docs assume `sonnet-medium` → Claude Sonnet (`claude-sonnet-5-5`) and `opus-medium` → Claude Opus (`claude-opus-5-5`) (assumption in `00` §10). | As stated (examples only; admins create Models freely). | 02 §4.5, Q-19; 05 examples; 08 fixtures | Fixture and example renames only. |
| A-10 | Q-29, DM-Q-16, D-Q-23, D-Q-24, GAP-29, V-23, R-15, R-16, `04` I-12, `06` I-06-8 | **ESO mechanics for credential read/write** (`00` §13.8 "to be revisited"): reading existing entries, writing (new and existing), ownership/deletion, provider permissions, refresh latency. | Writes: Secret `adc-push-<cred>` + PushSecret (existing entries: only named properties, never deleted; create-time overwrite needs `overwriteExisting: true` + UI-20 confirmation, else 409 `existingEntryOverwriteRequired`). Reads/reveal: short-lived ExternalSecret/Secret `adc-reveal-<cred>` in `adc-secrets`, deleted after read, swept after 2× timeout. Managed entries deleted with the Credential. `secrets.existingEntries.allowWrite` can disable writes to existing entries. | 02 FR-040…046, UI-12, UI-20; 03 ADR-005; 04 C5, §4.2.6, E4/E13–E16; 05 §3.1; 06 §3.1.1; 07 IT-SW, IT-ESO; 08 AC-CRED | Direct provider access instead of ESO needs provider-specific code (forbidden by "never refer to a specific provider"); a permanent reveal copy increases exposure. |
| A-11 | `07` I-42, NFR-010, E38, FR-079, UI-7 | **Runtime neutrality scope for harness/default-template details.** E38 and the Worker form show harness profiles and default-AgentTemplate presets (MCP tool and Skill names) that may be runtime-specific. Are they exempt from NFR-010 ("no runtime terms in UI")? | Exempt only the admin-visible, read-only harness/template detail (E38 and the Worker form's preset panel), shown with console wording ("harness profile", "preset tools"); everything else stays neutral (IT-UI-15). | 02 NFR-010, FR-079, UI-7; 04 E38; 07 IT-UI-15; 08 AC-NEUT-03 | Strict neutrality would hide presets from users, contradicting the read-only display proposed in FR-079. |
| A-12 | Q-33, DM-Q-13 | **Reasoning enumeration.** `02` proposes `none/low/medium/high` (`none` = thinking off); `05` proposes `low/medium/high` with absent = off. Add `max`? How do non-Claude providers interpret the level? | `none`, `low`, `medium`, `high` (absent ≡ `none`); `max` not exposed until verified against the current API; non-Anthropic Models report `ReasoningNotSupported`. | 02 FR-050, FR-054, UI-19; 05 §3.2; 06 §3.2; 07 IT-LLM-05 | Enum and schema change; small. |
| A-13 | Q-26, `08` I-14 | Generated webhook-secret Credential is always adminEdit, so users cannot rotate it even on a user-managed Connection. Inherit the Connection's flags? | adminEdit set; admin may override at creation via `generateWebhookSecret.flags`. | 02 UC-4; 04 §4.3.2; 08 AC-CRED-06/09 | Inheriting lets developers self-manage webhook Connections. |
| A-14 | Q-27, FR-093, DM-INV-18, `05` I-8 | Reject Workers whose Connections overlap on one origin with different Credentials, or only warn? Per-Connection addressing removes runtime ambiguity. | Reject (as specified); `05` recommends relaxing to a warning. | 02 FR-093, UI-8; 05 DM-INV-18; 07 IT-API-17; 08 AC-EGRESS-10 | Relaxing allows read-token + write-token set-ups on one origin without extra Connections. |
| A-15 | Q-11, FR-096…FR-099 | Webhook routing: URL `<webhook-base>/<connection>/<webhook-id>` served by the proxy; ID = Worker name by default or the Helm default ID (then one Worker per Connection); target = `inbound.targetModel` or first Model. Same host/base as the agent endpoints? | As stated; webhook base defaults to `<origin of external agent base URL>/webhooks`. | 02 UC-10, FR-096…099; 04 C17, C18; 05 §3.3; 06 §6.4; 08 AC-HOOK | Fan-out to all Runtime Agents or several Workers per default ID changes the routing table and DM-INV-16. |
| A-16 | Q-10, FR-089, GAP-10, SP-28 | Invocation mode is runtime configuration: may callers use async for any mode? Optional max concurrency per Runtime Agent enforced at the gateway/proxy (sync → 429; async → 429 or queue)? | Async allowed for any mode; optional `maxConcurrentInvocations` enforced by an agentgateway per-route limit (`06` §6.2); sync → 429; async → 429 (`02` Q-10 also allows a queue in the runtime/proxy). | 02 FR-089; 04 C17; 06 §6.2; 07 IT-PROXY-26 | Queueing would need a store the console must not have (FR-130). |
| A-17 | Q-22, `08` I-10, GAP-19, SP-06 | Connector catalog details, and per Connector which restrictions are enforced by egress rules vs the credential's own scope (AWS SigV4, EKS short-lived tokens, SonarQube query scoping, Elasticsearch multi-index endpoints, GHCR redirects). | As in `02` §4.11; AWS connector manual/unsupported until SP-06 passes. | 02 §4.11; 04 C12; 05 §3.7; 08 AC-CAT-* | Decides which MVP connectors can be called "restricted". |
| A-18 | Q-13, DM-Q-6 | Credential rotation: ESO refresh (+ restart where needed), proxy reloads webhook secrets; optional overlap window accepting old and new webhook secrets. | As stated (`rotation.overlapSeconds`). | 02 UC-14, FR-044; 04 §5.9; 05 §3.1; 08 AC-CRED-07…10 | No overlap → webhook outages during rotation. |
| A-19 | Q-20, `08` I-9, NFR-040…045 | Performance/availability targets; missing targets for Runtime Agent readiness, rotation propagation, webhook reload. | `02` §7.5 values; tests use `T_ready` 300 s, `T_rotate`, `T_reload` (`08` §2.4). | 02 §7.4–7.5; 08 §2.4, AC-NFR | Acceptance thresholds. |
| A-20 | Q-1 | Name limits Worker 40 / Model 22 / others 63 (so `<worker>-<model>` ≤ 63); names immutable; reject duplicate Runtime Agent names. | As stated. | 02 FR-030/072; 05 DM-INV-01…05; 08 AC-WORKER | Longer names need another naming scheme (`00` §4 fixes `<worker>-<model>`). |
| A-21 | Q-7 | Console login: OIDC, admin role from a group claim in Helm values (`00` §12 "internal inbound auth" read as agent-inbound auth). | As stated. | 02 FR-001/002; 04 C3, §7.1; 08 AC-AUTH | Changes C3 and bootstrap. |
| A-22 | Q-5, Q-8 | Users may reveal non-adminEdit Credential values via an explicit, audited action (never in list/get); referenced objects cannot be deleted (409, no cascade); deleting a console-managed Credential deletes its value. | As stated. | 02 FR-016, FR-031, FR-045; 04 E8, E16 | Cascade delete or no reveal changes UX and audit. |
| A-23 | Q-3 | adminConnect on a Credential governs binding it to Models/Connections/GitRepositories; on a Worker it has no MVP effect. | As stated. | 02 FR-015, §5; 08 AC-PERM | Minor PolicyEngine change. |
| A-24 | Q-9, Q-21, DM-INV-21 | Prompt chain: no nesting, `"\n\n"` separator, latest version, 64 KiB / 256 KiB limits, at most `18 − D` distinct Prompts (kagent limit). Telemetry content off in logs, truncated (4 KiB) in traces; deep links via Helm URL templates. | As stated. | 02 FR-060…067, FR-155; 04 C13, C15; 05 DM-INV-20/21; 06 §5.3 | Raising the Prompt cap needs pre-rendering (loses shared-prompt updates). |
| A-25 | Q-23, FR-102, FR-112 | System-generated prompt sections tell agents Connection addresses and git instructions (clone only for `ro-git`/`rw-branch`; API usage for `ro-api`). | As stated; read-only, appended after the chain. | 02 FR-063, FR-102, FR-112; 06 §5.2; 07 IT-PRS; 08 AC-GITREPO-03 | Changes rendered prompts and goldens. |
| A-26 | Q-12 | Webhook verification by the proxy: HMAC-SHA256 or secret header, constant-time, optional replay window, 1 MiB limit; duplicate delivery → 202 with original task id; rate limit counts failures only. | As stated. | 02 FR-098; 04 C17, §4.3.5; 08 AC-HOOK | Minor. |
| A-27 | Q-16, FR-034, FR-134 | Status vocabulary `Committed/Syncing/Synced/Ready/Degraded/Error` + `Deleting/Unknown`; 409 on stale version; `Error/SyncTimeout` after 10 min. | As stated. | 02 §8; 04 §6.1; 05 §2.4; 08 AC-GITOPS-02 | UI/API enums. |
| A-28 | Q-18, NFR-051, D-Q-16 | Audit as structured logs in Loki (stream label `stream=audit`) + git history; ≥ 90 days retention. | As stated. | 02 FR-162; 04 C14 | A separate audit store would conflict with FR-130. |
| A-29 | DM-Q-7, FR-113 | rw-branch convention: generated instructions use `kagent/<worker>/<model>/` (the `<model>` segment is beyond `00`'s `kagent/<agent-name>/...`). | As stated; configurable `runtime.kagent.gitBranchTemplate`. | 02 FR-113; 05 §3.4; 06 §5.2 | Text only. |
| A-30 | Q-15 (remaining), DM-Q-2, DM-Q-3, DM-Q-4, DM-Q-5, DM-Q-11, DM-Q-15 | Data-model confirmations: GitOps layout and commit format (`05` §8); single cluster with namespaces `adc-objects`, `adc-status`, `adc-runtime`, `adc-egress`, `adc-secrets`; Credential types; Prefix/Exact path rules only; size caps (Worker ≤ 10 Models, ≤ 32 Connections, ≤ 8 GitRepositories, ≤ 50 chain items; Connection ≤ 8 origins × 32 rules); ConfigMap envelope keys; status ConfigMaps in `adc-status`. | As in `05`. | 05 §2, §3, §8; 06 §1.1 | Local schema/layout changes. |

### A.2 Platform / operations confirmations (platform admin; confirm with the product owner)

| # | Source IDs | Question | Proposed default | Docs affected | Impact if changed |
|---|---|---|---|---|---|
| A-31 | D-Q-04, DM-Q-1, T-07 | GitOps repo protection: only the console's git identity pushes to the console path; humans via PR merged by admins. Can the git server enforce it? | Yes; optional CI check of `Console-Role` trailers for flag changes. | 04 §6.2, §7.6; 05 §2.2 | Otherwise git writers bypass console authorization (C-17). |
| A-32 | D-Q-15, ASM-09, SP-20, R-08 | MVP ingress: AWS API Gateway (~30 s integration timeout) vs streaming/long sync agent calls on the external agent host. | Route the agent host via ALB/NLB (or a streaming-capable variant); origin-verify header on all paths. | 04 §9.4; 08 AC-INST-10 | External streaming unusable through the public MVP path otherwise. |
| A-33 | D-Q-05 | Role changes mid-session. | Role fixed per session; TTL 8 h, idle 1 h. | 04 C3 | Longer exposure for revoked admins. |
| A-34 | D-Q-14 | API for gateway-token revocation / Runtime Agent restart. | `POST /api/v1/workers/{name}:revoke-gateway-tokens` (admin), not in MVP. | 04 §7.4 | Manual incident response until added. |
| A-35 | D-Q-08 | Idempotency keys remembered per replica (no DB). | Acceptable for the single-replica MVP. | 04 §4.3.1 | HA needs sticky routing or accepts rare duplicates. |
| A-36 | D-Q-01, D-Q-02, D-Q-03, D-Q-10, D-Q-11, D-Q-12, D-Q-13, D-Q-26, D-Q-27, D-Q-28, DM-Q-8, DM-Q-10 | Design confirmations with low product impact: unstructured runtime types; egress path prefix `/c/<connection>/<origin>/`; per-agent authz via one key Secret per Connection; `generateWebhookSecret` on edit; optional admission webhook (off, self-signed when on); no browser tracing; sampling 0.2; routing table `adc-inbound-routes`/`routes.yaml` (proposed format); Gateway names `adc-edge`/`adc-ingress`; clone dir `/tmp/repos/<name>`; audit annotations informational. | As in `04` §10.1 / `05` §11. | 04, 05, 06 | Local to the design. |

---

## B. Technical spikes and verifications

Spikes are defined in `07` §6 (tier T3, platform-pinned versions); GAP/V IDs are canonical in `06`.
Withdrawn: SP-04 (console part), SP-09, SP-10.

| # | Spike | GAP / V / other IDs | What must be proven | Blocks |
|---|---|---|---|---|
| B-01 | **SP-21** | GAP-27, V-14, ASM-13 | Harness image has (or, with the fallback layer, gets) `curl` and `git`; a `stub-llm`-driven agent sends an HTTP request with the placeholder header to the egress base URL and runs `git clone/fetch/push` with `http.extraHeader`. | Every Connection/GitRepository use; IT-EGW-15, IT-PRS-01/10, AC-EGRESS-*, AC-GITREPO-*; decision A-06. |
| B-02 | **SP-22** (blocking) | GAP-01, V-16, V-17, V-18, `06` I-06-15 | Against the real Anthropic API: LLM-route `thinking: adaptive` override and `output_config.effort` CEL merge reach the provider; kagent harness tool loops survive thinking blocks (signatures). | Reasoning effort (FR-054); Helm flag default (A-05); IT-LLM-03/07, AC-MODEL-10/12. |
| B-03 | **SP-01** (blocking) | GAP-07, V-4, V-5 | `apiKeyAuthentication` per HTTPRoute with one key Secret per Connection (one key per Runtime Agent): right key 200, other 401; `sha256:` keys; key add/remove latency (`Tc_route`); key header stripped before upstream. | Isolation between Workers (T-06); IT-EGW-06/07/11, IT-RAG-06/09, IT-CC. |
| B-04 | **SP-02** (blocking) | GAP-07, V-3 | kagent EgressPolicy replaces the placeholder `X-ADC-Gateway-Token` (empty prefix); behaviour without / with a non-placeholder value; live Secret updates. | Per-agent egress authorization; generated prompt text; IT-EGW-15. |
| B-05 | **SP-23** (blocking) | GAP-30, V-19, ASM-01 | Inbound A2A via `adc-ingress` to kagent: `message/send`, `message/stream`, `tasks/get`; agent-card URL rewrite with the external host; SSE unbuffered; identity header pass-through. | Every agent call and webhook dispatch; IT-RAG-32, IT-PROXY-17…20. |
| B-06 | **SP-05** (blocking) | GAP-18, V-9, V-10 | kagent `trusted-proxy` with the proxy-minted JWT: header, claims, key distribution, unknown-key behaviour, session ownership by `sub`; A2A Service name/port. | Caller identity forwarding (A-02); IT-IDF-02, IT-PROXY. |
| B-07 | **SP-24** | GAP-29, V-23, V-1, `07` I-41 | PushSecret writes one property of an existing entry without touching others; never-delete policy; reveal via short-lived ExternalSecret + `force-sync`; property → key mapping for the Kubernetes-backed store. | Credential read/write of existing entries (A-10); IT-SW-17/19, IT-ESO-03/11/12/13. |
| B-08 | **SP-07** (blocking) | GAP-20, R-09 | Rotated Secret data reaches kagent (ModelConfig key, EgressPolicy token), agentgateway (`backend.auth`, `apiKeyAuthentication`) and the proxy without restart; bounds (`Tc_rotate`). | UC-14; IT-ESO-05, IT-EGW-10/11. |
| B-09 | SP-03 | GAP-17, V-13 | An Agent with `egressPolicyRefs` still reaches its per-Model LLM route; fallback adds the route origin as an EgressPolicy destination. | Inference for Workers with Connections; IT-EGW-17, IT-LLM-01/11. |
| B-10 | **SP-11** (blocking) | GAP-23 | One trace id from proxy span → `adc-ingress` → kagent → LLM route → egress route → origin `traceparent`. | End-to-end correlation (`00` §8); IT-TEL-05/06, AC-OBS-01. |
| B-11 | SP-15 | V-1, ASM-04, ASM-05, `04` I-12, `06` I-06-8 | ESO fields (`force-sync`, `target.template` + `b64enc`, PushSecret `deletionPolicy`, `remoteRef.version`/`property`) and the Kubernetes-backed-store key mapping. | Credential materialisation/deletion; IT-ESO-02/05/07/08/11, IT-RA-04. |
| B-12 | SP-26 | GAP-32, V-20, V-21, ASM-10, ASM-12, A7-10 | VAP CEL (envelope rules and the `05` §2.5 guard policies) on the platform's Kubernetes version; ArgoCD tolerates controller finalizers on ConfigMaps and prunes correctly. | Admission guards (C8), deletion flow; IT-ADM-12…16, IT-FI-07. |
| B-13 | SP-18 | GAP-26, V-15 | Editing an included prompt-library ConfigMap triggers a new Agent revision (or is read per request). | FR-066/UC-17; IT-RAG-26, AC-PROMPT-04. |
| B-14 | SP-27 | GAP-28 | Default-template MCP tools/Skills that need egress reach their targets only through Connections or explicit Helm egress. | `00` §13.2 presets; IT-RAG-27/34. |
| B-15 | SP-28 | GAP-10, V-22 | agentgateway per-route concurrency limit field and rejection status on inbound routes. | Concurrency limit (A-16); IT-PROXY-26. |
| B-16 | SP-16 | V-2, V-6, V-12, GAP-15 | Service DNS/port of Gateways `adc-egress`/`adc-ingress`; kind for `policies.tls.caCertificateRefs`; ReferenceGrants; status fields of `AgentgatewayPolicy`/`AgentgatewayBackend`. | Base URLs, goldens, Connection status; IT-EGW-01/12, IT-RAG-32. |
| B-17 | SP-14 | ASM-02, ASM-03 | ArgoCD `Application.status` fields and refresh annotation. | Lifecycle states; IT-ARGO-01, IT-OS-16, IT-GIT-14. |
| B-18 | SP-17 | GAP-05, V-11 | Effect of Agent delete/recreate (harness profile change) on Sessions/running tasks. | Harness change UX (A-04); IT-RAG-21. |
| B-19 | SP-06 | GAP-19 | agentgateway `backend.auth.aws` signs with a per-Connection credential. | AWS Connector (A-17); IT-CC-12, AC-CAT-13. |
| B-20 | SP-08 | GAP-21 | Where token usage is exposed (A2A metadata, GenAI metrics, LLM-route telemetry). | Token metrics FR-153; IT-LLM-12, IT-TEL-08/15. |
| B-21 | SP-12 | GAP-24 | Attribute carrying the agent name on kagent spans/logs. | Telemetry correlation; IT-TEL-05. |
| B-22 | SP-13 | GAP-25 | agentgateway tracing/access-log attribute names (route, `sectionName`, status). | Egress metrics per Connection; IT-EGW-16, IT-TEL-08. |
| B-23 | SP-19 | GAP-13, V-7 | Query-parameter credential injection field in `backend.auth`. | `in: query` bindings (header only in MVP); IT-EGW-09. |
| B-24 | SP-20 (manual) | ASM-09, D-Q-15 | AWS API Gateway timeout vs webhook dispatch and external agent calls. | MVP ingress profile (A-32); AC-INST-10. |
| B-25 | SP-25 (post-MVP) | GAP-31 | kro/Crossplane compose the runtime objects from a console object without double ownership. | Later storage backends (`00` §13.11); IT-SWAP-07. |
| B-26 | — (platform confirmation) | ASM-06, ASM-07, ASM-08, ASM-11, ASM-14, A7-1…A7-8, A-4/A-5/A-7/A-10/A-11/A-12 (`08`) | Platform alerting + Grafana; Collector contrib components; kagent watches `adc-runtime` in `trusted-proxy` mode; NetworkPolicy-enforcing CNI (kind default does not); kind capacity for CI; test CA trust on egress; runtime/proxy logs in Loki; test caller position; test ESO store with PushSecret and pre-created entries; default-template presets via Helm. | Test environments and platform prerequisites. |

Known runtime limitations that need no spike (accepted in `06` §10): GAP-02 (Claude harness ignores
`maxTokens`), GAP-04 (workspaces single-repo → clone instructions), GAP-09 (Prompt cap), GAP-12
(absolute URLs/redirects, see C-03), GAP-14 (no glob rules).

---

## C. Risks

Canonical risk IDs are `04` §10.2 (R-nn); R-07 is withdrawn.

| # | IDs | Risk | Impact | Likelihood | Mitigation |
|---|---|---|---|---|---|
| C-01 | R-12, GAP-27 | No `curl` in harness images; agents cannot call Connections. | Core MVP value lost. | High | Fallback image layer (A-06); SP-21 week 1. |
| C-02 | R-11, GAP-01, `06` I-06-15 | Reasoning injection ineffective or kagent drops thinking blocks in tool loops. | §13.3 undelivered on the default harness; agent errors. | Medium | Flag off by default until SP-22; Claude harness fallback (A-05). |
| C-03 | R-02, GAP-12 | Agents do not reliably follow prompt instructions (placeholder header, path-prefixed URLs, redirects). | Egress calls fail closed; poor UX. | High | Generated usage section with examples; per-Connection MCP tools later (`00` §12). |
| C-04 | R-06, T-09 | Prompt injection via webhook payloads or fetched content. | Misuse of allowed Connections (writes). | High (inherent) | Least-privilege Connections; branch protection by admins (UI-18); audit; human review. |
| C-05 | R-05 | kagent API churn (alpha `v1alpha3`). | Adapter breakage. | High | Adapter isolation (NFR-011); contract tests per version; pinned platform. |
| C-06 | R-01, GAP-07 | Per-agent gateway authorization cannot be expressed as designed. | Weaker isolation between Workers (T-06). | Medium | SP-01/SP-02 first; CEL on API-key metadata, per-Worker listener, Istio ambient. |
| C-07 | R-14 | Inbound auth proxy on the path of every agent call and webhook. | Proxy outage = no agent calls/webhooks. | Medium | 2 replicas, PDB, stateless, last-good routing table. |
| C-08 | R-03, GAP-18 | kagent trusted-proxy trusts unverified JWTs; anything bypassing the proxy can impersonate. | Identity spoofing; proxy bypass. | Medium | NetworkPolicies (needs enforcing CNI, ASM-14); kagent never public; TokenReview later. |
| C-09 | R-15, R-16, GAP-29 | Reveal creates a plaintext Secret copy; PushSecret partial updates of shared existing entries unverified. | Exposure window; breaking other consumers of an entry. | Medium | Short-lived reveal copy in `adc-secrets`; never-delete policy; overwrite guard (UI-20); `allowWrite` switch (A-10). |
| C-10 | R-13, GAP-32 | No server-side schema validation for ConfigMap storage; malformed objects via direct git commits. | Invalid objects reach the controller. | Medium | VAP (writer, envelope), console validation, controller `InvalidSpec`; optional webhook. |
| C-11 | R-08, ASM-09 | API Gateway timeouts break streaming / long sync external agent calls. | External streaming unusable. | Medium | ALB/NLB path (A-32). |
| C-12 | R-04 | GitOps latency exceeds NFR-042. | Slow feedback. | Medium | ArgoCD refresh annotation, push webhook, progress states, `SyncTimeout`. |
| C-13 | R-09, GAP-20 | Rotated secrets not picked up without restart. | Stale credentials until restart. | Medium | SP-07; adapter bumps an annotation to force a revision. |
| C-14 | `04` I-12, `06` I-06-8 | ESO key mapping for the Kubernetes-backed store does not work as designed. | Credentials not materialised. | Low–Medium | SP-15; store-specific mapping in the CredentialStore. |
| C-15 | GAP-26 | Prompt edits do not reach running agents until another change. | FR-066 silently unmet. | Low–Medium | SP-18; content-hash annotation on AgentTemplates. |
| C-16 | R-17 | Helm changes to default AgentTemplates change every Worker on the next reconcile. | Unexpected behaviour change across Workers. | Low | Template hash annotation; `RuntimeTemplateChanged` events; reviewed Helm releases. |
| C-17 | T-07, A-31 | Out-of-band commits to the GitOps repo bypass console authorization. | Git admins are de facto console admins. | Medium | Branch protection, VAP writer restriction, trailer checks. |
| C-18 | R-10 | Single-replica console is a SPOF for setup. | UI/API downtime only; agents and webhooks unaffected. | Low | Stateless design permits 2 replicas once D-Q-08 is accepted. |

---

## Counts

* **Resolved 2026-12-10:** 11 decision rows (`00` §13.1–§13.11).
* **A. Product-owner decisions:** 36 rows — 30 product decisions (A-01…A-30) and 6 platform /
  design confirmations (A-31…A-36).
* **B. Technical spikes / verifications:** 26 rows — 25 spikes (SP-01…SP-03, SP-05…SP-08,
  SP-11…SP-28; B-25 is post-MVP) and 1 platform-confirmation group (B-26).
* **C. Risks:** 18 rows.
