# 07 — Component Integration Test Plan

**MVP test scope (2026-12-12, `00` §22 item 4):** this document is now a catalogue to pick tests
from, not the MVP test plan. The MVP test plan is [`10-mvp-test-plan.md`](10-mvp-test-plan.md);
tests not listed there are out of the MVP (no fault injection, fuzz or property tests, install
variants, nightly stages).

Status: draft for review; revised 2026-12-10 for the product-owner decisions of `00-inputs.md`
§13 (round 1), §14–§17 (rounds 2–5) and §18 (round 6), and **revised 2026-12-11 for §19 (round 7,
incl. §19.5)**, which supersedes anything that conflicts. Authoritative
inputs: `00-inputs.md`. Terminology: `01-glossary.md` (used exactly). Requirement IDs (UC, FR,
NFR, UI, Q): `02-spec.md`. ADRs: `03-architecture-decisions.md`. Components (C1…C18; C9, C10,
C11, C12 withdrawn), Go interfaces (§4.2, incl. **§4.2.16 InboundPolicyGenerator** and **§4.2.17
ModelCatalog**, new r6), console REST endpoints (**E1…E45**; E20–E27, E31, E32 withdrawn; E45
new r6), Inbound Auth Proxy surface (**P1…P5**), Helm values (§9.1, incl. the withdrawn-key
lists), D-Q/R/I/ASM IDs: `04-detailed-design.md` (**primary input**). Logical object model incl.
the **Endpoint** kind (§3.8), ConfigMap storage envelope,
`StorageBackend`/`ObjectCodec` and invariants (**DM-INV-01…42**), per-kind defaults (§2.2.1) and the
models list (§3.2.1): `05-data-model.md`. Runtime
mapping incl. the inbound path (§6), generated object names, the canonical runtime gap list
(**GAP-01…GAP-40**, 06 §10; GAP-02, GAP-05, GAP-08, GAP-16, GAP-22 withdrawn, GAP-27 and GAP-34
resolved, GAP-36 closed) and verification items (**V-1…V-37, V-40…V-42**, 06 §12; V-38, V-39 unassigned (2026-12-12 G1 consistency); V-8, V-16, V-17, V-18
withdrawn, V-14 resolved, V-29 closed):
`06-runtime-mapping.md`. System-level acceptance criteria (AC-…), stubs (08 §3.3, incl.
`stub-dns` and `agent-recorder`) and fixtures (08 §4): `08-acceptance-criteria.md`. Harness facts:
`research/kagent-harness.md`. Secret providers are never named; the generic term is
**secret/ESO**. kagent, agentgateway, ArgoCD, ESO, DNS automation and the cluster are provided by
the platform; they are exercised here only as neighbours of console components.

This plan **does not repeat** system ACs. Where a component test checks a lower-level cause of a
system behaviour it cites the AC in "Traces-to"; the AC remains the acceptance evidence.

**2026-12-12 G1 spike results (SP-01, -02, -03, -05, -07 kagent / agentgateway parts, -13
egress side, -15, -16, -19, -24, -27, -29, -30, -32, -35, -36, -39).** Rows that waited for these
spikes are written from the results and marked "2026-12-12 G1"; parts that wait for an owner
decision name the `09` §A item. No new IDs; §0 "Blocked" and "On hold" recounted in the G1
consistency pass (44 → 15, 0 → 10); §6 rows marked done.

**Revision 2026-12-16 — Connection credentials per origin (`00` §31; supersedes the "one
credential per Connection" of the round-8 Connection egress revision below).** Each origin has
its own optional credential `spec.egress.origins[].credential`; no Connection-level credential;
Admin relate per origin credential. No new IDs; rows revised: IT-PE-18, IT-PE-32, IT-API-17
(transition: a Connection with both the legacy `spec.credential` and per-origin credentials),
IT-API-46, IT-CODEC-12 (legacy `spec.credential` after the cleanup), IT-RAG-10, IT-RAG-55,
IT-EGW-04, IT-EGW-08, IT-UI-30, IT-UI-40. Inventory counts unchanged.

**Revision 2026-12-12 round 9 — MVP deployment, DNS and TLS (`00` §21.1, §21.3–§21.6,
§21.10).** The MVP profile is the local kind dev cluster (`agent-dev-console-dev`) behind a
Cloudflare tunnel; AWS API Gateway is post-MVP and in no tier. *(2026-12-12, docs baseline, `00`
§22.3:* the MVP itself is installed on a fresh cluster; `agent-dev-console-dev` is the spike
cluster.)* T3 keeps `stub-dns` and a
cert-manager test CA; BIND9, MetalLB-backed internal DNS, the Cloudflare zone and the Let's
Encrypt certificate run only on the dev cluster (§1.2, A7-11). No new IDs; SP-29 extended
(V-36), SP-30 revised (Cloudflare timeout, `04` ASM-23). Inventory counts unchanged.

**Revision 2026-12-12 round 9 — secrets via ESO only (`00` §21.2).** The MVP secret provider is
Vault in the same kind cluster; T3 gains install variant **V** (Vault) for SP-24 and, after it
reports, the remote-store parts of IT-SW-04, -06, -13, IT-ESO-01, -02, -08, IT-API-14,
IT-FI-09; one PushSecret per Credential with `deletionPolicy: Delete` (`02` FR-240). No new IDs;
rows revised: IT-SW-04, IT-SW-13, IT-ESO-02, IT-ESO-08, IT-ESO-10; SP-24. Inventory counts
unchanged.

**Revision 2026-12-12 round 9 — Anthropic only for the MVP (`00` §21.7, §21.8).** The MVP
Models fixture is `anthropic` only (§1.5); IT-RAG-49, -50, -51, -57 and IT-UI-32 are
**Post-MVP**; post-MVP parts in IT-RA-01, IT-RA-05, IT-RAG-54, IT-EGW-17, IT-MCAT-02,
IT-HELM-16; rows revised also IT-MCAT-04, IT-UI-19, IT-HELM-19; SP-34 narrowed, SP-37 and SP-38
deferred. No new IDs; inventory §0 (Post-MVP column).

**Revision 2026-12-12 round 9 — SigV4 post-MVP (`00` §21.9).** The SigV4 variant of IT-EGW-09
and IT-CC-12 are post-MVP; SP-06 deferred. No new IDs; inventory counts unchanged.

**Revision 2026-12-12 round 8 — form and field rules (`00` §20.4, §20.13–§20.15, §20.20).** URL
fields behind a fixed `https://` label (IT-UI-36) and `http://` rejected for the Model API
endpoint and the Endpoint configuration URL (IT-API-48 revised); DNS-label inputs (IT-UI-37);
greyed labels of disabled checkboxes and `*` / "* required" marks (IT-UI-38); dark-mode switch
(IT-UI-39). Inventory §0.

**Revision 2026-12-12 round 8 — Connection egress (`00` §20.4, §20.5, §20.21).** Origins
`https://` only; rules optional (none = default allow, any = default deny), prefix + methods with
a hidden id; one credential per Connection (*per origin since 2026-12-16, `00` §31*). New IT-UI-40 (Connection form); IT-EGW-04 rewritten
(default allow / deny and one credential on every origin; most-specific precedence withdrawn);
rows revised: IT-API-17 (origin and rule validation, id assignment), IT-CODEC-12 (rule `name`,
`pathMatch`, `credentialBinding` rejected), IT-API-46, IT-RAG-09/10/55, IT-UI-30. Inventory §0.

**Revision 2026-12-12 round 8 — Prompt, Endpoint preamble, Model fields (`00` §20.16, §20.18,
§20.19).** No new IDs; rows revised: IT-CODEC-12 (Prompt `format` rejected as a withdrawn
field), IT-UI-22 (preamble helper text, FR-226), IT-UI-19 and IT-HELM-16 (Anthropic `maxTokens`
has no chart default; blank is not sent). Inventory counts unchanged.

**Revision 2026-12-12 round 8 — Admin relate per relationship (`00` §20.1, §20.2, §20.17,
§20.21).** adminRelate is a flag on each relationship (Worker chain entries and Model /
Connection / GitRepository / Endpoint references; the credential relationship of a Model,
Connection, GitRepository or Endpoint), not on an object; locked chain entries can be moved; a
credential lock covers only the credential and how it is sent. No new IDs; IT-PE-19 withdrawn;
rows revised: IT-PE-02/03/06/07/09/11/16/18/20/21/22/24/25/28/32, IT-OS-11, IT-PM-02/06/13/14,
IT-CODEC-12, IT-UI-01/04/07/24, IT-HELM-17. Inventory §0.

**Revision 2026-12-12 round 8 — no delete while any relationship exists (`00` §20.3).** No new
IDs; rows revised: IT-API-54 (objects that hold a relationship, admin as well as user, 409
`inUse` with `contains` and `referrers`, adminEdit 403 first), IT-API-35, IT-ESO-08, IT-PE-10
and IT-PE-26 (adminRelate no longer decides a delete; FR-021 withdrawn), IT-RAG-18, IT-RA-28,
IT-UI-34 (Delete disabled with the list of relationships, UI-40), the §3.1.1 "delete" matrix
row and SP-17. Inventory counts unchanged.

**Revision 2026-12-11 r7, third set (`00` §19.6 answers and design defaults; supersedes the r7
summary below where they conflict).**

* **Held rows released.** Deleting an object in use is rejected with `409 inUse` naming the
  referencing objects (Q-46; IT-API-35, IT-API-54, IT-ESO-08); renaming is allowed and relations
  use a stable hidden id (Q-47; IT-API-04 stays withdrawn, new IT-API-55, IT-CODEC-01/05/08);
  chain items are joined with a newline (Q-48); the most specific egress rule wins (Q-49,
  IT-EGW-04); Standard Webhooks v1 signatures (Q-50; IT-WV-01/02/08); a side's flag is greyed out
  when its base URL is unset and a Helm upgrade fails if it removes a used base URL (Q-51; IT-EP-04,
  IT-EDGE-04, IT-HELM-19); regeneration of generated manifests (Q-56 design default; IT-RAG-35).
* **Withdrawn:** every Endpoint payload limit (1 MiB, `413`, size before authentication,
  per-Endpoint lowering, `maxBodyBytes`; IT-PROXY-08/58, IT-EDGE-07, IT-HELM-04); `basic`
  encoding and the `basic-auth` Credential type (DM-Q-24 design default; IT-SW-05, IT-ESO-07);
  `400 modeNotAllowedForEndpointType` (Q-55); the rejection of a Credential shared with an Endpoint
  (Q-54; IT-API-38 rewritten).
* The console namespace is the Helm release namespace. New issue I-78 (GitHub webhook vectors vs
  Standard Webhooks, `02` Q-58).
* **`00` §19.7 Q-58:** `webhook` Endpoints also accept GitHub's `X-Hub-Signature-256`, keyed with
  the stored secret string; either valid signature authenticates (new IT-WV-09/10; GitHub
  fixtures signed in GitHub format again; I-78 resolved).

**Revision 2026-12-11 r7 (summary; `00` §19; supersedes every summary below where they conflict).**

* **Only what was asked (`00` §19.1).** Every test of an unrequested or withdrawn feature is kept
  as an ID with the marker "Withdrawn (2026-12-11 r7: not requested — …)": rate, concurrency and
  authentication-failure limits; dedupe, accept timeouts and the proxy-side fallback (IT-MODE,
  IT-WCONV, IT-PROXY-52…54; A-40); reveal copies, existing entries, pinned versions, rotation
  overlap, overwrite protection; the audit log (IT-AUD); count/length limits other than the 64 KiB
  Prompt (*r7 third set:* the 1 MiB payload limit is withdrawn too, `00` §19.6); admission (IT-ADM, C8); TLS options; gateway-token and key
  rotation; agent card; preview; latency/performance bounds; authentication details beyond A-23
  (IT-AUTHN reduced to the OIDC round trip and the Helm admin group). No replacement features.
* **Git-only console, no status (`00` §19.5, A-28 rejected).** StatusStore (IT-SS), ArgoStatusReader
  (IT-ARGO), StorageBackend live reads, status/condition assertions, sync timeouts, sweeps and
  drift repair are withdrawn. The console commits console objects **and** the generated runtime
  manifests to the GitOps repo (IT-GIT-19); runtime state is observed only by the tests.
* **Edit conflicts via git (A-31).** Page load remembers the commit; save branches, commits,
  merges; a merge conflict fails with an error naming the conflict, the change commit and the
  commit merged into (IT-OS-25, IT-GIT-18, IT-API-53, IT-UI-35). If-Match/ETag, retry and
  serialisation tests withdrawn.
* **Two namespaces (`00` §19.5).** The runtime namespace from the Helm values and `<console-ns>` for
  everything else (§1.2, IT-HELM-08/22).
* **Credentials (`00` §19.2).** Credential slot = console Credential XOR Secret `{name, key}`; `open`
  Endpoints take neither (IT-API-46/47, IT-PE-32, IT-UI-30, IT-RAG-53/55/56, IT-ESO-16); deleting a
  Credential deletes its value (IT-API-51); text field + Generate, display any time by whoever may
  set the value (IT-PE-33, IT-API-52, IT-SW-24, IT-ESO-17, IT-UI-10/31/34).
* **Models (`00` §19.3 A-30, A-42, §19.4).** Model requires `baseUrl` and a credential (IT-API-48);
  provider fields come from Helm `models.providers` (IT-MCAT, IT-HELM-16); unset fields are not
  stored or sent (IT-API-49, IT-RAG-02/50/54); provider change confirmation (IT-UI-32, FR-057);
  Worker info message (IT-UI-33, FR-058); Helm upgrade fails when it would invalidate a Model
  (IT-HELM-19). Bedrock is blocked on the new spike SP-38 (V-33).
* **Webhooks (A-41).** A2A bodies on `webhook` Endpoints are wrapped as the message of a new A2A
  message (IT-IGW-03) — *(2026-12-12 G1:* unblocked by SP-35 / SP-32; the rows behind
  agentgateway carry expected results from the spike facts, open owner decisions are named in
  the rows, `09` §A).
* **No speculative expectations (`00` §19.1 item 2).** Rows depending on a spike are marked
  "Blocked on SP-nn" with no expected result; §6 lists, per spike, the open questions and decisions
  waiting for it (the fallback column is removed). Rows depending on `02` Q-46…Q-56 were "On hold" (*released in the r7 third set, `00` §19.6*).
* **Duplicate names** and duplicate Runtime Agent ids are rejected (IT-API-50, A-22).
* Inventory §0; new issues I-64…I-77 (§8).

**Revision 2026-12-10 r6 (summary; `00` §18, 04 r6 revision; supersedes the r2–r5 summary below
where they conflict).**

* **Proxy = authentication only (`00` §18.3).** IT-PROXY is reduced to Endpoint/side lookup,
  the 1 MiB limit for every Endpoint type (*withdrawn r7 third set*), per-type authentication, the subscription check,
  header stripping, the identity JWT and **verbatim** forwarding of the rest of the path and the
  query to agentgateway; caller-visible order of the proxy 404 → 413 → 401 → 404 (*r7 third set:* 404 → 401 → 404); the proxy
  parses no body (asserted by a parser spy and a static import check). Rows on mode
  enforcement, webhook conversion, dedupe, accept timeout and the proxy `202`/`400`/`405` are
  withdrawn from IT-PROXY and **re-homed** to the new contract suite **IT-IPG**
  (InboundPolicyGenerator, 04 §4.2.16: agentgateway policy goldens) and the new T3 suite
  **IT-IGW** (agentgateway inbound processing with real traffic: rewrite drops path and query
  to kagent `POST /agents/<ns>/<a>` (V-30), webhook mode enforcement and conversion (V-32)).
  **IT-MODE** and **IT-WCONV** are withdrawn from the MVP; their rows are kept as
  **conditional fallback tests** that run only if D-Q-39 selects the proxy-side fallback
  (`06` I-06-26). *(Conditional rows: Withdrawn (2026-12-11 r7: no fallback design, A-40).)*
* **Proxy instances (`00` §18.3, FR-188).** Helm `inbound.proxy.instances[]`: one instance
  serving both sides (MVP) or two (internal / external); IT-HELM, IT-RT, IT-RAG and IT-PROXY
  rows; T3 install variant **I2** (two instances).
* **Models and effort (`00` §18.1, §18.2).** New contract suite **IT-MCAT** (ModelCatalog,
  04 §4.2.17); E45 `GET /api/v1/models/available`; Model validation `422 ModelNotAvailable` /
  `EffortNotAvailable` (DM-INV-41); ModelSync goldens for OpenAI `reasoningEffort` and the
  omitted field for `default` (V-31) with `stub-llm` in OpenAI mode. Inference never passes
  agentgateway: every remaining LLM-route reference is a withdrawal marker.
* **Per-kind defaults (`00` §18.6, ADR-011).** PolicyEngine `KindDefaults` table tests incl.
  modified defaults that let users create Endpoints and Credentials; `AdminOnlyKinds` withdrawn;
  E2 `kindDefaults`; T2/T3 variants **K** / **K2** as in 08 §4.1.
* **No inline Credential creation (`00` §18.7).** Every `generateCredential` test (E39/E42) is
  withdrawn; Credential generation is tested only on the Credential form / E14 (*r7 third set:* E14 withdrawn; Generate runs in the browser, IT-SW-09, IT-UI-31).
* **Limits (`00` §18.8).** Prompt ≤ 64 KiB (`422 PromptTooLarge`), inbound payload ≤ 1 MiB for
  every Endpoint type (`413`; `422 PayloadLimitTooHigh`; Helm schema). *Payload limit withdrawn
  (2026-12-11 r7 third set, `00` §19.6).*
* **A2A 1.0 only (`00` §18.9).** Sweep: tests use only `SendMessage`, `SendStreamingMessage`,
  `GetTask`, `CancelTask`, `configuration.returnImmediately`, the push-notification-config
  methods and `A2A-Version: 1.0`; v0.3 names appear nowhere (static check IT-IGW-12).
* **Spikes** SP-34…SP-37 added for GAP-37, GAP-38 / V-32, V-30 and V-31; SP-31 re-scoped
  (V-24 re-scoped, GAP-34 resolved); SP-33 non-blocking (V-29 closed, GAP-36 closed).

**Revision 2026-12-10 r2–r5 (summary; `00` §14–§17, 04 rewrite).** Inbound configuration is the
new console kind **Endpoint** (`open` / `webhook` / `bearer-token`; `internal` / `external` side
flags; Workers subscribe through `endpointRefs`); Connection is egress only. Consequences here:

* **Withdrawn:** the Connection template suites IT-CAT and IT-CC (C12, E25–E27); GitRepository
  access-mode and branch-convention tests; harness override / profile tests; the per-Model LLM
  route and reasoning-flag tests (suite IT-LLM and the related IT-RA/IT-RAG/IT-UI/IT-TEL rows —
  **IT-RAG-02** is kept, revised, as the single golden asserting that effort `default` sends no
  thinking/effort fields); Worker invocation-mode tests; the listener-based CallerAuthenticator
  suite IT-CAUTH; Connection inbound/webhook tests (re-homed to the Endpoint and proxy suites).
* **Rewritten / revised:** IT-PROXY (Endpoint path `<base>/<e>/<w>-<m>`, status-code order
  404 → 413 → 401 → 404 → 400/405 — *r7 third set:* 404 → 401 → 404 → 405, subscription 404, no fan-out, mode enforcement, verbatim
  path/query pass-through incl. kagent's 404 for extra segments (GAP-34), webhook → async
  `202 {taskId, traceId}`, bearer rotation, rate limits — *rotation and rate limits withdrawn r7*); IT-RT (routing table of 06 §6.5);
  IT-EP (Endpoint URL resolver per side); IT-IDF (identity `endpoint:<e>`); IT-RA and IT-RAG
  (`ApplyEndpoint`, `EndpointDesired`, `WorkerDesired.Subscriptions`, `ApplyInbound`,
  `PlatformTemplate`; ModelSync direct inference).
* **New:** contract suites **IT-EAUTH** (EndpointAuthenticator per type), **IT-MODE**
  (ModeClassifier), **IT-WCONV** (WebhookConverter); component suites **IT-EDGE** (Endpoint
  ingress and DNS with `stub-dns`), **IT-HELM** (values validation for new and withdrawn keys),
  **IT-HIMG** (this project's harness image: `curl`, `jq`, `git`); REST tests for E39–E44 and
  Worker `endpointRefs`; EndpointSync goldens; fault injection for DNS provider down, side ingress
  Gateway missing and a stale proxy routing table; spikes SP-29…SP-33 (SP-22 withdrawn).

**Revision 2026-12-10 r1 (summary; still valid where not superseded).** The console is
setup-only (`00` §13.6): C9, C10, C11 withdrawn, so IT-RC, IT-INV, IT-A2A and IT-WR are withdrawn
row by row and their still-valid behaviour is re-homed to IT-PROXY (C17). `ClusterReader` (IT-CR)
is replaced by `StorageBackend`, `ObjectCodec`, `StatusStore` and `ArgoStatusReader` (IT-SB,
IT-CODEC, IT-SS, IT-ARGO; *StatusStore / ArgoStatusReader withdrawn r7, A-28*) with a backend-swap suite IT-SWAP. The CredentialStore suite keeps the
ID IT-SW (component formerly named "SecretWriter"). The public edge Gateway is **`adc-edge`**;
`adc-ingress` denotes the Gateway behind the proxy.

**IT IDs are stable:** removed tests stay as "Withdrawn (2026-12-10: reason)", "Withdrawn
(2026-12-10 r2–r5: reason)" or "Withdrawn (2026-12-10 r6: reason)"; revised tests keep their ID
and are marked *Revised 2026-12-10*, *Revised 2026-12-10 r2–r5* or *Revised 2026-12-10 r6*; new
tests are appended at the end of their suite ("new r6"). *r7:* removed tests are marked
"Withdrawn (2026-12-11 r7: not requested — reason)", revised tests *Revised 2026-12-11 r7*, new
tests "new r7"; rows waiting for a spike are "**Blocked on SP-nn**", rows waiting for an open
question "**On hold (… Q-nn …)**". The former **Conditional (D-Q-39)** rows are withdrawn (A-40);
where older text in this document still mentions them or the D-Q-39 fallback, it is historical.

---

## Table of contents

0. IT inventory (counts)
1. Test strategy, pyramid, harness tiers, tooling, CI
2. Contract tests per interface (04 §4.2)
3. Component integration suites
4. Golden fixtures catalogue
5. Fault-injection tests
6. Spikes required before tests can be finalised
7. Traceability
8. Issues found
9. Assumptions

---

## 0. IT inventory (after the 2026-12-11 r7 revision; recounted 2026-12-12 r9)

"Total IDs" includes withdrawn IDs (kept for traceability). "Withdrawn" is cumulative; "Withdrawn
r7", "Added r7" and "Revised r7" count only this revision. "Blocked" = active rows whose expected
result (or part of it) waits for a spike (§6); "On hold" = active rows waiting for an open
question of `02` (none after the r7 third set) *(2026-12-12 G1 consistency: or, for a part of
their expected result, an open owner decision of `09` §A)*. Both are included in "Active" but are not CI gates until un-blocked.
"Post-MVP" (*new 2026-12-12 r9*) = active rows that test only a post-MVP item (`00` §21.7–§21.9);
they are included in "Active", kept for later and not run for the MVP.
Counts are computed from the rows of this document (*recomputed for the r7 third set; "Revised r7" not recounted*).

| Suite | Section | Component / interface | Total IDs | Withdrawn | Withdrawn r7 | Added r7 | Revised r7 | Blocked | On hold | Active | Post-MVP |
|---|---|---|---|---|---|---|---|---|---|---|---|
| IT-AUTHN | §2.1 | Authenticator (C3) | 12 | 10 | 10 | 0 | 2 | 0 | 0 | 2 | 0 |
| IT-PE | §2.2 | PolicyEngine (C3) | 33 | 5 | 3 | 2 | 3 | 0 | 0 | 28 | 0 |
| IT-OS | §2.3 | ObjectStore (C4) | 25 | 14 | 14 | 1 | 5 | 0 | 0 | 11 | 0 |
| IT-GOW | §2.4 | GitOpsWriter (C4) | 13 | 4 | 4 | 0 | 4 | 0 | 0 | 9 | 0 |
| IT-CR | §2.5.1 | ClusterReader | 5 | 5 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| IT-CODEC | §2.5.2 | ObjectCodec (configmap) | 12 | 0 | 0 | 0 | 6 | 0 | 0 | 12 | 0 |
| IT-SB | §2.5.3 | StorageBackend (selection only) | 8 | 7 | 7 | 0 | 1 | 0 | 0 | 1 | 0 |
| IT-SS | §2.5.4 | StatusStore (configmap) — withdrawn r7 | 11 | 11 | 11 | 0 | 0 | 0 | 0 | 0 | 0 |
| IT-ARGO | §2.5.5 | ArgoStatusReader — withdrawn r7 | 5 | 5 | 5 | 0 | 0 | 0 | 0 | 0 | 0 |
| IT-SW | §2.6 | CredentialStore (C5) | 24 | 14 | 13 | 1 | 7 | 0 | 0 | 10 | 0 |
| IT-PR | §2.7 | PromptRenderer (C13) | 7 | 2 | 2 | 0 | 1 | 0 | 0 | 5 | 0 |
| IT-RA | §2.8 | RuntimeAdapter (C7) | 31 | 12 | 8 | 1 | 16 | 1 | 0 | 19 | 0 |
| IT-RC | §2.9 | RuntimeClient (C10) | 16 | 16 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| IT-CAT | §2.10 | ConnectorCatalog (C12) — withdrawn | 8 | 8 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| IT-WV | §2.11 | WebhookVerifier (C17) | 11 | 4 | 3 | 2 | 3 | 0 | 0 | 7 | 0 |
| IT-AUD | §2.12 | AuditLogger (C14) — withdrawn r7 | 6 | 6 | 6 | 0 | 0 | 0 | 0 | 0 | 0 |
| IT-INV | §2.13 | InvocationService (C9) | 14 | 14 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| IT-RT | §2.14.1 | RouteTable (C17) | 14 | 1 | 1 | 0 | 1 | 0 | 0 | 13 | 0 |
| IT-CAUTH | §2.14.2 | CallerAuthenticator (C17) | 6 | 6 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| IT-IDF | §2.14.3 | IdentityForwarder (C17) | 6 | 1 | 1 | 0 | 1 | 0 | 0 | 5 | 0 |
| IT-EAUTH | §2.14.4 | EndpointAuthenticator (C17) | 8 | 2 | 2 | 0 | 0 | 0 | 0 | 6 | 0 |
| IT-MODE | §2.14.5 | ModeClassifier (C17) — withdrawn | 7 | 7 | 7 | 0 | 0 | 0 | 0 | 0 | 0 |
| IT-WCONV | §2.14.6 | WebhookConverter (C17) — withdrawn | 5 | 5 | 5 | 0 | 0 | 0 | 0 | 0 | 0 |
| IT-EP | §2.15 | EndpointResolver (C18) | 12 | 2 | 1 | 0 | 3 | 0 | 0 | 10 | 0 |
| IT-IPG | §2.16 | InboundPolicyGenerator (C18) | 8 | 0 | 0 | 0 | 5 | 0 | 0 | 8 | 0 |
| IT-MCAT | §2.17 | ModelCatalog (models.providers) | 7 | 1 | 1 | 1 | 5 | 0 | 0 | 6 | 0 |
| IT-PM | §3.1.1 | API ↔ PolicyEngine matrix | 16 | 1 | 0 | 0 | 6 | 0 | 0 | 15 | 0 |
| IT-API | §3.1.2 | Mutation pipeline / REST | 57 | 17 | 15 | 11 | 19 | 0 | 0 | 40 | 0 |
| IT-GIT | §3.2 | API ↔ GitOpsWriter ↔ git | 19 | 5 | 5 | 2 | 7 | 0 | 0 | 14 | 0 |
| IT-ESO | §3.3 | CredentialStore ↔ ESO | 17 | 9 | 8 | 2 | 6 | 0 | 0 | 8 | 0 |
| IT-RAG | §3.4 | Adapter goldens | 57 | 15 | 8 | 5 | 22 | 2 | 0 | 42 | 4 |
| IT-CTRL | §3.5 | Change propagation (former C6) | 20 | 15 | 15 | 0 | 5 | 0 | 0 | 5 | 0 |
| IT-SWAP | §3.5.1 | Storage-backend swap | 7 | 2 | 2 | 0 | 2 | 0 | 0 | 5 | 0 |
| IT-ADM | §3.6 | Admission (C8) — withdrawn r7 | 18 | 18 | 17 | 0 | 0 | 0 | 0 | 0 | 0 |
| IT-EGW | §3.7 | agentgateway egress traffic | 18 | 3 | 3 | 0 | 7 | 1 | 0 | 15 | 0 |
| IT-LLM | §3.7.1 | Per-Model LLM route traffic — withdrawn | 12 | 12 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| IT-A2A | §3.8 | InvocationService ↔ kagent | 15 | 15 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| IT-WR | §3.9 | Webhook Receiver (C11) | 16 | 16 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| IT-PROXY | §3.9.1 | Inbound Auth Proxy (C17) — auth only | 61 | 26 | 13 | 0 | 13 | 0 | 0 | 35 | 0 |
| IT-EDGE | §3.9.2 | Side ingress, DNS, edge | 8 | 1 | 1 | 0 | 6 | 0 | 0 | 7 | 0 |
| IT-IGW | §3.9.3 | agentgateway inbound rewrite / webhook policy traffic | 12 | 1 | 1 | 0 | 10 | 0 | 0 | 11 | 0 |
| IT-CC | §3.10 | Connector catalog — withdrawn | 13 | 13 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| IT-PRS | §3.11 | Prompt rendering integration | 12 | 6 | 4 | 0 | 2 | 0 | 0 | 6 | 0 |
| IT-TEL | §3.12 | Telemetry (C15) | 17 | 13 | 10 | 0 | 3 | 0 | 0 | 4 | 0 |
| IT-UI | §3.13 | UI components (C1) | 40 | 3 | 2 | 6 | 9 | 0 | 0 | 37 | 1 |
| IT-HELM | §3.14 | Helm values validation | 22 | 2 | 2 | 4 | 7 | 0 | 0 | 20 | 0 |
| IT-HIMG | §3.15 | Harness image | 5 | 1 | 1 | 0 | 1 | 0 | 0 | 4 | 0 |
| IT-FI | §5 | Fault injection | 33 | 17 | 16 | 0 | 13 | 0 | 0 | 16 | 0 |
| **Total** | | | **809** | **373** | **227** | **38** | **201** | **4** | **0** | **436** | **5** |

Before the r7 revision the plan had 762 IDs (145 withdrawn, 602 active incl. 15 Conditional).
*Round 8 (2026-12-12, `00` §20):* the r7 columns are not re-based; Total IDs and Active include
the round-8 additions — form and field rules (§20.4, §20.13–§20.15, §20.20): IT-UI-36…39 added
(+4), IT-API-48 revised; Connection egress (§20.4, §20.5): IT-UI-40 added (+1), IT-EGW-04
rewritten, IT-API-17, IT-API-46, IT-CODEC-12, IT-RAG-09/10/55, IT-UI-30 revised;
GitRepository (§20.6–§20.12, §20.21): IT-API-57 and IT-EGW-18 added (+2; IT-EGW-18 partly
blocked on SP-39), IT-RAG-12 rewritten (Basic part blocked on SP-39), IT-GIT-17, IT-PRS-12,
IT-UI-18, IT-API-45, IT-CODEC-12, IT-HELM-06 revised; SP-39 added. Admin relate per
relationship (§20.1, §20.2, §20.17): IT-PE-19 withdrawn (−1 active; Withdrawn and Active above
include it); IT-PE-02/03/06/07/09/11/16/18/20/21/22/24/25/28/32, IT-OS-11, IT-PM-02/06/13/14 and
the §3.1.1 "change contained lists" row, IT-CODEC-12, IT-UI-01/04/07/24, IT-HELM-17 revised.
*Round 9 (2026-12-12, `00` §21; recounted from the rows):* no IT ID added or withdrawn, no
"Blocked" count changed. Post-MVP rows (§21.7, §21.8): IT-RAG-49, IT-RAG-50, IT-RAG-51,
IT-RAG-57, IT-UI-32 (5, still counted in "Active"); post-MVP parts in IT-RA-01, IT-RA-05,
IT-RAG-54, IT-EGW-17, IT-MCAT-02, IT-HELM-16; the MVP Models fixture is Anthropic only (§1.5).
SigV4 (§21.9): the SigV4 variant of IT-EGW-09 and IT-CC-12 are post-MVP. Secrets (§21.2): T3
install variant V (Vault) for SP-24 and the remote-store parts of IT-SW-04, -06, -13,
IT-ESO-01, -02, -08, IT-API-14, IT-FI-09; IT-SW-13, IT-ESO-02, -08, -10 revised. MVP deployment
(§21.1, §21.3–§21.6): T3 keeps `stub-dns` and a test CA; BIND9, Cloudflare and Let's Encrypt
only on the dev cluster (§1.2, A7-11); SP-29 and SP-30 revised. Correction (r9 recount): IT-WV
counted 8 IDs, but IT-WV-09 and IT-WV-10 (`00` §19.7, r7) exist — IT-WV is 10 IDs, 2 added r7,
6 active, and the totals rise by 2 (was 805 / 36 / 432).
*(2026-12-17, release 0.2 check adc-eye.5.2; Total IDs recounted from the rows.)* IT-PROXY-61
(pull-request path filter) and IT-WV-11 (Bitbucket Cloud signature, first added as a second
IT-WV-10) of adc-eye.1 / adc-eye.5 added (+2 total, +2 active; was 807 / 434).
*(2026-12-12 G1 consistency; "Blocked" and "On hold" recounted from the rows after the G1 spike
results; no ID added or withdrawn.)* **Blocked 44 → 15** — rows with a part still waiting for a
spike: IT-RA-05 (Bedrock, SP-38, post-MVP), IT-MCAT-06 (SP-34), IT-RAG-26 (SP-18), IT-RAG-51
(SP-37, post-MVP), IT-RAG-57 (SP-38, post-MVP), IT-CTRL-17, IT-PROXY-11 (value part), IT-PROXY-41
(SP-07 proxy part, bead adc-6qj.29), IT-PROXY-17, IT-PROXY-46, IT-EDGE-01 (SP-31), IT-PROXY-18
(SP-23), IT-EGW-09 (SigV4 variant, SP-06, post-MVP), IT-TEL-05, IT-TEL-06 (SP-11); the earlier
count was also stale for IT-PROXY (IT-PROXY-11 and -41 were blocked before G1). **On hold 0 →
10** — rows with a part waiting for an owner decision of `09` §A: IT-SW-04, IT-ESO-02 (value
update, A-59), IT-RA-07, IT-EGW-09 (query part runs only if offered, A-56), IT-IDF-02 (signature,
A-49), IT-IPG-02, IT-RAG-48 (`maxBytes` value, A-51), IT-IGW-05 (A-51, A-52), IT-IGW-06 (A-53),
IT-FI-28 (orphan TXT, Q-64).
*(2026-12-14 G1 runtime and identity, adc-az3; recounted from the rows; no ID added or
withdrawn.)* **Blocked 15 → 13** — IT-MCAT-06 (SP-34) and IT-RAG-26 (SP-18) are written. **On
hold 10 → 13** — added: IT-RAG-26 (conversations already open, A-67), IT-AUTHN-05 and
IT-HELM-21 (admin role, A-70; `00` §23).
*(2026-12-14 G2 wave-2 spikes, adc-knf; recounted; no ID added or withdrawn.)* **Blocked 13 → 4**
— IT-CTRL-17, IT-PROXY-11 (value part), IT-PROXY-41 (SP-07 proxy part), IT-PROXY-17, IT-PROXY-46,
IT-EDGE-01 (SP-31), IT-PROXY-18 (SP-23), IT-TEL-06 (SP-11) are written; IT-TEL-05 moves to On hold;
the 4 left wait for post-MVP spikes only (IT-RA-05, IT-RAG-51, IT-RAG-57, IT-EGW-09 SigV4 variant).
**On hold 13 → 14** — added: IT-TEL-05 (egress half, A-72).
*(2026-12-14 owner decision, `00` §24.1; `09` A-72 withdrawn.)* **On hold 14 → 13** — IT-TEL-05
loses its egress half (one trace across the agent's egress call is runtime configuration, not
console scope) and is written.
*(2026-12-14 owner reviews A, B, C, `00` §25, §26; every `09` §A item answered or accepted;
recounted; no ID added or withdrawn.)* **On hold 13 → 0** — written: IT-SW-04, IT-ESO-02
(force-sync bump on the PushSecret, A-59), IT-RA-07, IT-EGW-09 (`in: query` offered, A-56),
IT-IDF-02 (HS256, A-49), IT-IPG-02, IT-RAG-48 (`maxBytes: 16Mi`, A-51), IT-IGW-05 (A-51, A-52
lossy), IT-IGW-06 (A-53, `200` + error body), IT-FI-28 (orphan TXT tolerated, Q-64), IT-RAG-26
(open conversations keep the old prompt, A-67), IT-AUTHN-05 and IT-HELM-21 (`adc-admins`
whitelist and `auth.adminGroup`, A-70). The §0 table had 14 (IT-TEL still counted); now 0.
Spikes: SP-01…SP-39 (§6; SP-38 added r7; SP-39 added r8; SP-04, SP-08, SP-09, SP-10, SP-14, SP-20, SP-22, SP-25,
SP-28 withdrawn; SP-33 closed; *r9:* SP-06, SP-37, SP-38 deferred to post-MVP — 25 spikes for
the MVP, `00` §21.10) and SP-40 (*added in the MVP planning session, `00` §22 item 5; row added
2026-12-14 G1*).

---

## 1. Test strategy

### 1.1 Pyramid and what belongs where

| Level | Scope | Neighbours | Examples | Owner / gate |
|---|---|---|---|---|
| **Unit (T0)** | One pure function or type; no I/O, no goroutines across packages | none (table data only) | PolicyEngine decision table and property tests (contains rules incl. the Endpoint and subscription rows); PromptRenderer pure rendering; `ObjectCodec` encode/decode of the ConfigMap envelope; name/size/rule validators (DM-INV-01/02/04/17/19/20/30/33/34/39/41); `WebhookVerifier` HMAC; `EndpointAuthenticator`; `InboundPolicyGenerator` (policy rendering, CEL literal escaping, *r6*); `ModelCatalog` and `KindDefaults` (*r6*); `EndpointResolver`; routing-table serialisation and request-path splitting; Runtime Adapter rendering; association diff (04 §4.2.2 step 3); Problem mapping of typed errors | Every push; ≥ 90 % line coverage on `pkg/authz`, `pkg/prompt`, `pkg/inbound`, `pkg/endpoints`, `pkg/models`, `pkg/runtime/kagent/inbound` (policy rendering; was `inboundpolicy`, 2026-12-16 adc-eye.19), `pkg/storage/configmap` (codec) |
| **Component integration (T1–T3, this document)** | One console component (or a small group behind one interface) against **real or emulated** neighbours | real git server, envtest API server, real kagent/agentgateway/ESO/ArgoCD/external-dns in kind, stubs | GitOpsWriter against a real git smart-HTTP server; CredentialStore against envtest + ESO CRDs; Runtime Adapter golden output (incl. Endpoint ingress routes per side, per-Runtime-Agent inbound rules, routing table) in envtest and accepted by real kagent/agentgateway; agentgateway egress traffic with `echo-origin`; Inbound Auth Proxy behind real side ingress Gateways and `adc-ingress` → kagent A2A (or `agent-recorder` as the A2A backend); generated agentgateway inbound policies with real traffic (blocked on SP-35/SP-36, r7; *unblocked 2026-12-12 G1*); external-dns → `stub-dns`; this project's harness image | Per PR (T1/T2), merge queue + nightly (T3) |
| **System (08)** | Whole Helm release, black-box via UI/API/git/cluster/telemetry/Endpoint URLs | full platform + real IdP/GitHub/Anthropic | AC-… | Release candidate |

Rules:

* A behaviour is tested at the **lowest** level that can observe it. A component test exists only
  if (a) the neighbour's real behaviour matters (protocol, schema, timing, concurrency), or (b) the
  interface contract (pre/postconditions, typed errors, idempotency, concurrency) must be
  pinned before neighbours are built.
* Contract tests (§2) run against the **real implementation** of the interface. Where the same
  interface is also used by callers through a fake (e.g. `fake.CredentialStore`,
  `fakeadapter.RuntimeAdapter` in API and
  controller tests), the fake must pass the same contract suite (shared `contracttest` package,
  run with both implementations) so fakes cannot drift. The `StorageBackend`/`ObjectCodec`/
  contract suite additionally runs against the test-only `crdfake` backend (§3.5.1)
  to prove that the console core does not depend on ConfigMap storage (`00` §13.11).
* Every typed error of 04 §4.1 is asserted with `errors.As` **and** at the HTTP boundary as the
  RFC 7807 `code`/status of 04 §4.3.3 (one mapping table test, IT-API-01); proxy problems are
  asserted against the proxy error model of 04 §4.3.5 (members `type`, `title`, `status`,
  `traceId` only; *r6:* the proxy produces no 400, statuses produced by agentgateway are passed
  through unchanged, IT-PROXY-60). Withdrawn error types (`*NotReadyError`,
  `*ExternallyManagedError`) must no longer be returned by any method (static check + IT-API-01).
* *Revised 2026-12-11 r7 (`00` §19.1, §19.5):* no test asserts a performance target, rate limit, audit event, console status or sync state; a test whose expected result depends on a spike is marked **Blocked on SP-nn** and has none until the spike reports; a test whose expected result depends on an open question is marked **On hold (Q-nn)**.
* No test depends on wall-clock sleeps: fake clocks (`k8s.io/utils/clock/testing`) at T0/T1;
  `Eventually` with explicit bounds at T2/T3 (bounds in §1.5).
* Withdrawn console behaviour is tested **by absence** where it could regress silently: no
  invocation, template or `/webhooks/**` routes on the console (IT-API-24), no invocation UI,
  template gallery, invocation-mode or harness selector (IT-UI-21, IT-UI-26), withdrawn spec fields
  rejected on decode (IT-CODEC-12), withdrawn Helm keys rejected (IT-HELM-06, IT-HELM-14);
  *r6:* no `generateCredential` and no inline Credential creation (IT-API-44, IT-UI-29), no
  request-body parsing in the proxy (IT-PROXY-55; *2026-12-16, adc-eye.1:* except the verified
  webhook body on a route with GitRepository filters, IT-PROXY-61), no A2A v0.3 names anywhere (IT-IGW-12), no
  agentgateway object for inference (IT-RAG-01, IT-EGW-17).

### 1.2 Harness tiers

| Tier | Contents | Start-up | Used for |
|---|---|---|---|
| **T1 in-process with fakes** | Go test process hosting the component(s) under test; neighbours as fakes: **`git-http`** (bare repo served by `git http-backend` via `httptest`, with fault hooks: reject push, stall, drop connection, inject a concurrent — conflicting or non-conflicting — commit for A-31 merge tests), **`mock-oidc`** (in-process OIDC provider: discovery, JWKS, configurable claims/groups), **`fake-a2a`** (A2A 1.0 JSON-RPC + SSE server standing in for `adc-ingress` behind the proxy: records method, the raw request target, headers incl. the identity JWT, body; scripted responses incl. arbitrary statuses to prove pass-through), **`fake-informers`** for the proxy (routing-table ConfigMap and Endpoint credential Secrets fed from fixtures), `tracetest.SpanRecorder` + slog capture handler, fake clock. *(Withdrawn r7: `memstore` StatusStore, `fake-argo`, `fake-proxy-status`, `fake-dns-check` — `00` §19.5.)* | < 1 s per package | Contract tests of C3, C4 (ObjectStore, GitOpsWriter, ObjectCodec), C13, C17 (WebhookVerifier, RouteTable, EndpointAuthenticator, HeaderFilter, IdentityForwarder), C18, C7 rendering incl. `InboundPolicyGenerator`, `ModelCatalog`; API pipeline with PolicyEngine and configured `KindDefaults`; change propagation in the commit; proxy request handling |
| **T2 envtest** | `sigs.k8s.io/controller-runtime/pkg/envtest` kube-apiserver + etcd (version pinned to the platform's). **Two namespaces** (`00` §19.5): the runtime namespace from the Helm values (fixture value `adc-runtime`) and the console namespace `<console-ns>` (everything else: console-object ConfigMaps, Credential Secrets `adc-push-*`, Endpoint credential ExternalSecrets, routing table, egress objects). Installed foreign CRDs: kagent `api.kagent.dev/v1alpha3`, agentgateway `agentgateway.dev/v1alpha1` + Gateway API v1, ESO `external-secrets.io/v1`. **No foreign controllers.** Rendered runtime manifests are checked by server-side dry-run against the CRDs. Helm-rendered static objects applied from `helm template`. Impersonation SAs for RBAC tests. *(Withdrawn r7: `adc-objects`, `adc-status`, `adc-secrets`, `adc-egress` namespaces; ValidatingAdmissionPolicy and the `webhook-on` variant; ArgoCD CRDs; foreign-status fixtures.)* **Variant `crdfake`:** test-only console CRDs for IT-SWAP | ~ 8 s per suite | C5 CredentialStore, C7 Runtime Adapter goldens (dry-run), RBAC (SubjectAccessReview), storage swap, Helm render checks |
| **T3 kind** | kind (Kubernetes version pinned to the platform's) with a NetworkPolicy-enforcing CNI (Calico; ASM-14) and **real**: kagent (`trusted-proxy` mode, watching the runtime namespace), agentgateway with Gateways `adc-edge`, `adc-internal`, `adc-ingress` and `adc-egress`, external-dns → `stub-dns`, ESO with **one** Kubernetes-backed ClusterSecretStore `adc-store`, **Gitea** as the GitOps repo and **ArgoCD** as the platform's sync of that repo into the cluster (the console never reads ArgoCD or cluster status, `00` §19.5), OpenTelemetry Collector with a file exporter, **Dex** (or `mock-oidc` as a Pod) as IdP with `alice` (group `adc-admins`), `bob`, `carol`; toxiproxy in front of git, the Kubernetes API (console side), `adc-ingress` (proxy side) and `stub-llm`. Stubs from 08 §3.3: `echo-origin`, `stub-llm`, `hook-sender`, `a2a-caller`, `stub-mcp`, `adc-test-skill`, `stub-dns`, `agent-recorder`. Harness image: this project's `adc-harness` (IT-HIMG). Console chart installed with `test/fixtures/helm/values-kind.yaml`. **Install variants:** standard; **R** (`agent-recorder` behind `adc-ingress`; used by spikes SP-31/SP-35/SP-36 and the rows blocked on them); **N** (internal side without ingress); **I2** (two proxy instances); **K** / **K2** (per-kind defaults, 08 §4.1); **M** (reduced `models.providers` for the upgrade test IT-HELM-19). *(Withdrawn r7: the `ext-fake` store, variant X, Gitea branch protection and push webhooks, IdP toxiproxy.)* | ~ 8 min cluster + platform; console install ~ 60 s | Real traffic: egress, the inbound path, ingress per side, ESO materialisation, harness image, fault injection, spikes |

Differences from the 08 system environment: Gitea instead of GitHub; Dex/mock-oidc instead of
the real IdP; `stub-llm` only; no tunnel in front of the side ingress
Gateways (SP-30); one Kubernetes-backed ESO store (a store outside Kubernetes only in SP-24
and variant V (Vault));
DNS through external-dns into `stub-dns` (mechanism: SP-29).
*Revised 2026-12-12 r9 (`00` §21.1, §21.3–§21.6):* the 08 MVP-profile environment is the local
kind dev cluster behind a Cloudflare tunnel (AWS API Gateway is post-MVP and in no tier). **T3
(CI) keeps `stub-dns`** (external-dns, RFC 2136 provider) for both sides and a cert-manager test
CA; it has no BIND9, MetalLB-backed internal DNS, Cloudflare zone or Let's Encrypt certificate.
Those run only on the **dev cluster** (`agent-dev-console-dev`): BIND9 for `int.shareplay.com`
behind a second external-dns instance (RFC 2136, the same provider as T3's `stub-dns`), the
CoreDNS forward, MetalLB, the `*.int.shareplay.com` wildcard certificate, and external-dns with
the Cloudflare provider for `shareplay.com`. SP-29 and SP-30 run their Cloudflare and BIND9
parts there (§6).

*Secret store, revised 2026-12-12 r9 (`00` §21.2):* the MVP deployment's secret provider is
**HashiCorp Vault** (KV v2) installed in the same kind cluster, as the backend of
ClusterSecretStore `adc-store`. T3 gains install variant **V**: Vault in the kind cluster
(test-owned root token, never logged) and `adc-store` backed by it, so `adc-store` is a store
outside Kubernetes and every Credential gets its own PushSecret (`06` §3.1.1). Run against
Vault (variant V): **SP-24**, and — after SP-24 reports — the remote-store parts of IT-SW-04,
IT-SW-06, IT-SW-13, IT-ESO-01, IT-ESO-02, IT-ESO-08, IT-API-14 and IT-FI-09. The other T3 rows
keep the Kubernetes-backed `adc-store`; T2 has no ESO controller and never talks to Vault. The
console never talks to Vault in any tier (`02` FR-240; IT-ESO-08, IT-ESO-10). Vault is named
only in test and deployment material (`00` §6).

### 1.3 Tooling

| Concern | Tool |
|---|---|
| Go tests | `go test` + **testify** (`require`/`assert`) for T0–T2; **Ginkgo v2/Gomega** for T3 suites (`Eventually`, ordered containers, labels `tier:t3`, `suite:egress`, `suite:proxy`, `suite:edge`, …); `go test -race` on T1/T2; `go.uber.org/goleak` in T1 packages with goroutines (proxy streams, informers) |
| Property / fuzz | `pgregory.net/rapid` (PolicyEngine, codec round trip, renderer, verifier, resolver, routing table ↔ subscriptions); native Go fuzzing (`FuzzAuthorizeChange`, `FuzzVerify`, `FuzzRender`, `FuzzDecodeEnvelope`, `FuzzRouteTable`, `FuzzSplitPath`, `FuzzBearerAuth`, `FuzzGeneratePolicy`; *r7:* `FuzzClassify`, `FuzzConvert` withdrawn) with corpus in `test/fixtures/fuzz/**` (`FuzzCallerHeader`: Withdrawn (2026-12-10 r2–r5: with IT-CAUTH)); `cel-go` parser for the generated CEL (IT-IPG-04) |
| Kubernetes | `controller-runtime/pkg/envtest` + `setup-envtest` (pinned binaries); `sigs.k8s.io/e2e-framework` or plain client-go for T3; `kind` CLI + `test/kind/cluster.yaml` |
| Helm | `helm template` with `test/fixtures/helm/values-*.yaml` feeding T2 (static objects, RBAC); **`helm-unittest`** for rendered names (`adc-edge`, `adc-internal`, `adc-ingress`, `adc-egress`, `adc-inbound`, `adc-kagent`, `adc-default-kagent`); **values-schema tests** (`helm lint --strict` and `helm template` with `test/fixtures/helm/invalid/*.yaml`, expecting an error that names the key) for IT-HELM |
| Containers | **testcontainers-go** for Gitea and Dex when the in-process fakes are insufficient (e.g. real merge conflicts, IT-GIT-18); **container-structure-test** for the harness image (IT-HIMG) |
| Golden files | `-update` flag (`go test ./pkg/runtime/kagent/... -update`, `./pkg/storage/... -update`, `./pkg/inbound/... -update`; `pkg/runtime/kagent/inbound` falls under `./pkg/runtime/kagent/...`), canonical YAML (sorted keys for runtime objects; envelope order of 05 §2.0 for console ConfigMaps; routing table sorted by Endpoint, then Runtime Agent; normalised `change-id`, timestamps, UIDs, table and per-Endpoint hashes, generated tokens replaced by `<redacted:token>`), `github.com/google/go-cmp` diffs |
| HTTP fault injection | toxiproxy (latency, timeout, reset_peer, bandwidth); `git-http` fault hooks; Kubernetes `NetworkPolicy`, RBAC removal and `kubectl scale`; `stub-dns` write rejection (08 A-8) |
| DNS assertions | `stub-dns` record listing (`GET /_zones/<zone>/records`) and `dig @stub-dns <host>` from the test pod |
| Telemetry assertions | OTel `tracetest`/`metricdata` (T1); collector file exporter JSON parsed by `test/telemetry` helpers (T3) |
| Secret hygiene | `test/canary` scanner: canaries `CANARY-<name>-<32 hex>` (08 §2.3), incl. Endpoint bearer tokens and webhook shared secrets, in raw, base64, base64url, hex, URL-encoded; scans git (all blobs + commit messages), logs (console, controller, proxy), telemetry export, events, API responses, ConfigMaps in `<console-ns>` (console objects, routing table), requests recorded by `fake-a2a`/`agent-recorder` (forwarded headers) |
| UI component tests | **Playwright Component Testing** (`@playwright/experimental-ct-react`) with **MSW** handlers generated from `api/openapi.yaml` examples; **Vitest** + Testing Library for hooks/reducers; `@axe-core/playwright` |
| API contract | OpenAPI 3.1 validation of every T1 API response with `kin-openapi` (response validator middleware in tests); proxy problem bodies validated against the proxy error model of 04 §4.3.5 (P1–P5) |
| Import rules | `depguard`: kagent and agentgateway Go modules only in `pkg/runtime/kagent`, and the console core reaches `pkg/runtime/kagent` only through the `RuntimeAdapter` / `SessionReader` interfaces so it is tested with fakes (*revised 2026-12-16, `00` §32*); ConfigMap storage specifics (`spec.yaml`, envelope keys) only in `pkg/storage/configmap` (IT-SWAP-06); the backend-point implementations `pkg/secretstore/eso` and `pkg/ingress/gatewayapi` imported only by `cmd/**` (04 §4.4.1 item 3; *2026-12-16, adc-eye.19*); `pkg/inbound` imports neither `pkg/authz` nor console API packages (calls to Endpoints are never authorised by the PolicyEngine, 04 §4.2.2); *r6:* the proxy binary imports no A2A package and does not decode request bodies (IT-PROXY-55; *2026-12-16, adc-eye.1:* except the pull-request filter, IT-PROXY-61); the inbound policy rendering is an unexported part of `pkg/runtime/kagent/inbound` (2026-12-16, adc-eye.19); a static A2A-name check (IT-IGW-12) |

### 1.4 CI stages and runtime budgets

| Stage | Contents | Trigger | Budget (wall clock, p95) | Parallelism |
|---|---|---|---|---|
| S0 lint + unit | `golangci-lint` (+ depguard), `go vet`, T0 (+ `-race`) incl. IT-MCAT, IT-PE, IT-IPG (active rows), short fuzz, UI Vitest, `helm-unittest`, IT-HELM values-schema rows, static checks IT-PROXY-55 and IT-IGW-12 | every push | ≤ 6 min | 4 shards |
| S0b harness image | build `adc-harness` from the pinned `golang-adk` digest; container-structure-test (IT-HIMG-01/02/04) | every PR touching `images/harness/**`; on kagent version bump | ≤ 10 min | 1 |
| S1 T1 integration | all T1 contract and suite tests incl. IT-PROXY T1 rows, IT-EAUTH, IT-RT, IT-OS-25 / IT-API-53 (A-31 merge), IT-PM with the shipped / K / K2 defaults | every push | ≤ 8 min | 4 shards |
| S2 T2 envtest | RBAC, CredentialStore, Runtime Adapter goldens (dry-run against the CRDs; Model fields, credential slots, Endpoint ingress routes, routing table incl. two instances), IT-SWAP on `crdfake` | every PR | ≤ 15 min | 4 shards |
| S3 UI component | Playwright CT (Chromium; Firefox nightly) + axe | every PR touching `web/` or `api/` | ≤ 8 min | 2 shards |
| S4a T3 smoke | IT-EGW-01, IT-PROXY-01/40, IT-EDGE-01 (proxy part), IT-RAG-27/28 (accepted parts), IT-ESO-01, IT-HIMG-03 | every PR touching `pkg/runtime`, `pkg/inbound`, `pkg/endpoints`, `cmd/adc-inbound-proxy`, `pkg/credentials`, `charts/`, `images/harness/` | ≤ 20 min | 1 cluster |
| S4b T3 full | all active T3 suites of §3, incl. install variants R, N, I2, K, K2, M | merge queue + nightly | ≤ 65 min | 2 clusters |
| S5 fault injection | §5 | nightly | ≤ 60 min | 1 cluster (destructive) |
| S6 spikes / compatibility | §6 spike suites against the platform's versions (+ next candidates); a spike result un-blocks rows only after the dependent decisions are recorded | on platform version bump; weekly | ≤ 45 min | 1 cluster per version |
| S7 long fuzz | 30 min per fuzz target | nightly | ≤ 60 min | 8 shards |
| S8 fallback | **Withdrawn (2026-12-11 r7: no fallback design, A-40)** | — | — | — |

Gate: S0–S3 required for PR merge (S0b when triggered); S4b required in the merge queue; S5–S7
failures open severity-ranked tickets and block the next release candidate. Flaky tests are
quarantined only with a ticket and an owner; quarantine > 14 days fails S4b.

### 1.5 Common parameters

| Parameter | Value (component tests) | Note |
|---|---|---|
| `Tc_sync` (commit → manifests present in the cluster, T3; observed by the test only) | 120 s | test bound only; the console does not monitor sync (`00` §19.5) |
| `Tc_ready` (Synced → Runtime Agent Ready with `stub-llm`) | 120 s | 08 `T_ready` 300 s |
| `Tc_route` (route/policy change effective in agentgateway) | 15 s | test bound only; SP-01 / SP-36 (SP-36 measured ~1 s for a `targetRefs` removal) |
| `Tc_rotate` (value change → consumer uses it) | ~~**blocked on SP-07**~~ *(2026-12-12 G1, SP-07; counted from the update of the consumer's Secret, which ESO makes within 1 s of the synced `force-sync` change:)* **10 s** for agentgateway-side consumers (`backend.auth`, `apiKeyAuthentication`; observed about 1 s); **15 s** for a kagent-injected value (Model key, gateway token) in a **new** A2A context (observed 4–10 s); **330 s** for a kagent context that existed before the change (per-session cache, about 300 s). ~~Inbound Auth Proxy: still blocked on SP-07 proxy part~~ *(2026-12-14 G2, SP-07 proxy part:)* **5 s** for the Inbound Auth Proxy, counted from the update of its credential Secret (observed ≤ 0.5 s, no overlap) | FR-044; test bound only |
| `Tc_reload` (routing-table change effective at the proxy) | 10 s after the synced ConfigMap is visible | test bound only |
| `Tc_edge` (side flag change → ingress route present; DNS record present / removed) | `Tc_sync` + 60 s; DNS record ≤ 15 s typical after the route, bound external-dns interval (60 s) + 15 s *(2026-12-12 G1, SP-29: measured ~7 s BIND, ~9–12 s Cloudflare)* | test bound only |
| Reveal timeout | — | **Withdrawn (2026-12-11 r7: not requested)** |
| Proxy streaming idle timeout (override) | — | **Withdrawn (2026-12-11 r7: not requested)** |
| Authentication-failure rate limit | — | **Withdrawn (2026-12-11 r7: not requested)** |
| `open`-Endpoint request limit | — | **Withdrawn (2026-12-11 r7: not requested)** |
| Webhook dedupe window / accept timeout | — | **Withdrawn (2026-12-11 r7: not requested)** |
| Body limit | Withdrawn (2026-12-11 r7 third set: all Endpoint payload limits removed, `00` §19.6) | — |
| Prompt limit | 64 KiB = 65 536 B per Prompt text | `00` §18.8; DM-INV-20 |
| Namespaces (*r7*) | runtime namespace from Helm `namespaces.runtime` (fixture `adc-runtime`; variant value `team-agents` in IT-HELM-08/22) and the console namespace `<console-ns>` for everything else (the Helm release namespace, `00` §19.6; fixture `adc-system`) | `00` §19.5 |
| Proxy instances (*r6*) | standard: one `adc-inbound` (ports 8080 internal, 8081 external, 9090 ops); variant I2: `adc-inbound-internal` (8080) and `adc-inbound-external` (8081) | `00` §18.3; FR-188 |
| Models configuration (*r7*) | 08 §4.1 `models.providers`: `anthropic` and `openai` with fixture model ids and the shipped field definitions (incl. OpenAI `reasoningEffort` enum, `promptCaching`); `bedrock` listed but every Bedrock row blocked on SP-38; variant M removes one model id, one enum value and one field (IT-HELM-19). *Revised 2026-12-12 r9 (`00` §21.7, §21.8):* the MVP fixture is `anthropic` only (variant M: `claude-fable-5-2`, `cacheTTL` value `1h`, field `promptCaching`); the `openai` and `bedrock` entries are a **post-MVP** fixture used only by rows or parts marked post-MVP *(2026-12-14, owner B2, `00` §26.2 item 2: `topK` / `temperature` are no longer shipped; the example field is `promptCaching` / `maxTokens`.)* | `00` §19.4; FR-056 |
| Per-kind defaults (*r6*) | shipped chart defaults; variant K (Endpoint, Credential adminEdit unset; Endpoint sides internal + external); variant K2 (Model, Connection, GitRepository unset; Worker, Prompt set) | `00` §18.6; 08 §4.1 |
| Endpoint base URLs (T3, as 08 §2.4) | internal `https://agents.int.adc.test` (via `adc-internal`), external `https://agents.adc.test` (via `adc-edge`); variant N: internal `http://adc-inbound.<console-ns>.svc.cluster.local:8080` *(variant X withdrawn r7: unset base URL is Q-51)* | FR-141, FR-175 |
| Base paths (T1/T2 variant `values-golden-basepath.yaml`) | internal `/int`, external `/ext/v1` (different per side) | 04 §3.18; D-Q-25 withdrawn |
| Endpoint URL | `<base-url>/<endpoint>/<worker>-<model>[<rest>][?<query>]` | `00` §14.1, §15.1, §15.3; FR-175, FR-187 |
| Endpoint fixtures (08 §4.6) | `ep-open` (open, internal), `ep-hook` (webhook, both), `ep-bearer` (bearer-token, both), `ep-bearer-2` (bearer-token, internal), `ep-off` (disabled), `ep-locked` (adminConnect), `ep-user` (adminEdit cleared), `ep-user-rel` (adminRelate), `ep-ext-secret` (bearer-token with `secretRef`, *r7*) | 08 §4.6 |
| Identity forwarded to kagent | JWT `sub: endpoint:<e>` in `inbound.proxy.identityHeader` (default `Authorization`, V-9) | 04 §3.17 step 5 |
| Canary format | `CANARY-<credential>-<32 hex>` fresh per run | 08 §2.3 |
| Test identities | `alice` (admin via the Helm admin group `adc-admins`), `bob`, `carol` (users); Endpoint callers are not console principals (`hook-sender`, `a2a-caller`) | 08 §3.2; `00` §19.3 A-23 |

Parameters withdrawn: the reasoning flag (Withdrawn (2026-12-10 r3: `runtime.kagent.reasoning.enabled`
withdrawn)); the webhook base URL, the agent path prefix `/agent` and the internal caller header
(Withdrawn (2026-12-10 r2: Endpoint URL `<base>/<e>/<a>`; callers authenticate by Endpoint type)).

---

## 2. Contract tests per interface (04 §4.2)

Format: **ID — purpose — tier — setup/steps — expected — traces-to.** "Pre-x" / "Post-x" refer to
the precondition/postcondition column of the method table in 04. Expected typed errors are
asserted with `errors.As`; where 04 lists no error type for a precondition violation, the
expected behaviour is stated and the gap is listed in §8.

### 2.1 Authenticator (C3, 04 §4.2.1) — IT-AUTHN

*Revised 2026-12-11 r7 (`00` §19.1 item 3, §19.3 A-23):* authentication design is outside this effort. Only the OIDC login round trip (IT-AUTHN-04) and the admin group taken from the Helm values (IT-AUTHN-05, IT-HELM-21) are tested; all other rows are withdrawn.

Unchanged by the 2026-12-10 decisions (console principals only; agent callers and webhook senders
are never console principals, 04 §4.1).

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-AUTHN-01 | BeginLogin rejects open redirects (Pre) | — | — | **Withdrawn (2026-12-11 r7: not requested — authentication design beyond `00` §19.3 A-23 is outside this effort, §19.1 item 3)** | — |
| IT-AUTHN-02 | BeginLogin postconditions | — | — | **Withdrawn (2026-12-11 r7: not requested — authentication design beyond `00` §19.3 A-23 is outside this effort, §19.1 item 3)** | — |
| IT-AUTHN-03 | BeginLogin with IdP discovery down | — | — | **Withdrawn (2026-12-11 r7: not requested — authentication design beyond `00` §19.3 A-23 is outside this effort, §19.1 item 3)** | — |
| IT-AUTHN-04 | OIDC login round trip (*Revised 2026-12-11 r7*) | T1 | `mock-oidc`: valid login; ID token with wrong `aud`, wrong `iss`, expired, bad signature | valid → session established; each invalid case → 401, no session | CompleteLogin; FR-001; `00` §19.3 A-23 |
| IT-AUTHN-05 | Admin group from the Helm values (*Revised 2026-12-11 r7*) | T1 | Helm admin group `adc-admins` (IT-HELM-21); `mock-oidc` tokens with groups `[adc-admins]`, `[other]`, no groups claim; then the Helm value changed to `other` | admin / user / user; after the change `[other]` is admin and `[adc-admins]` is user. *(2026-12-14, `00` §23, §26.1 item 3; `09` A-70 answered — the group part stays, beside the subject whitelist:)* with `auth.oidc.groupsClaim` set and `auth.adminSubjects: [sub-alice]` (ConfigMap `adc-admins`, key `subjects`): `sub-alice` without groups → admin; `sub-bob` with `[adc-admins]` → admin; `sub-carol` with `[other]` → user; with `groupsClaim` unset, `sub-bob` → user and `sub-alice` → admin; after `sub-carol` is added to the mounted `adc-admins` file, her next request is admin without a restart. | CompleteLogin; FR-002, FR-003; `00` §19.3 A-23 |
| IT-AUTHN-06 | CompleteLogin is single-use | — | — | **Withdrawn (2026-12-11 r7: not requested — authentication design beyond `00` §19.3 A-23 is outside this effort, §19.1 item 3)** | — |
| IT-AUTHN-07 | Authenticate cookie failures | — | — | **Withdrawn (2026-12-11 r7: not requested — authentication design beyond `00` §19.3 A-23 is outside this effort, §19.1 item 3)** | — |
| IT-AUTHN-08 | Key rotation and sliding renewal | — | — | **Withdrawn (2026-12-11 r7: not requested — authentication design beyond `00` §19.3 A-23 is outside this effort, §19.1 item 3)** | — |
| IT-AUTHN-09 | Bearer tokens | — | — | **Withdrawn (2026-12-11 r7: not requested — authentication design beyond `00` §19.3 A-23 is outside this effort, §19.1 item 3)** | — |
| IT-AUTHN-10 | CSRF on unsafe methods | — | — | **Withdrawn (2026-12-11 r7: not requested — authentication design beyond `00` §19.3 A-23 is outside this effort, §19.1 item 3)** | — |
| IT-AUTHN-11 | Logout idempotent | — | — | **Withdrawn (2026-12-11 r7: not requested — authentication design beyond `00` §19.3 A-23 is outside this effort, §19.1 item 3)** | — |
| IT-AUTHN-12 | Concurrency | — | — | **Withdrawn (2026-12-11 r7: not requested — authentication design beyond `00` §19.3 A-23 is outside this effort, §19.1 item 3)** | — |

### 2.2 PolicyEngine (C3, 04 §4.2.2) — IT-PE

*Revised 2026-12-11 r7 (`00` §19.2, §19.3 A-25):* FR-042 is withdrawn; whoever may set a Credential value may display it (FR-016, IT-PE-33); setting a `secretRef` is governed only by the container's adminEdit (IT-PE-32); adminConnect works the same for every kind. Fuzz and latency rows withdrawn.

*Revised 2026-12-10 (`00` §13.5):* associations are **contains** relations. The **containing**
object's adminRelate governs every change to its contained lists; the contained object's
adminConnect governs *adding* it; the contained object's adminRelate plays no role. The earlier
"either endpoint" and "relative order of protected items" expectations are removed from IT-PE-02,
-03, -07, -10 and -11. The full permission matrix through the API is suite IT-PM (§3.1). The
contract tests below run the PolicyEngine in-process (T0/T1) and pin the algorithm of 04 §4.2.2.
*Revised 2026-12-10 r2–r5 (04 §4.2.2):* Endpoint is an admin-only kind with adminEdit set by
default; a Worker's Endpoint subscription list (AS-11) and an Endpoint's Credential reference
(AS-12) are contained lists like any other; the harness-selection rule, its reason code and
`HarnessDefaults` and the template-instantiation action are withdrawn (IT-PE-17 withdrawn;
IT-PE-06/09/11/12/18/21 revised; IT-PE-22…26 added). *Revised 2026-12-10 r6 (`00` §18.6,
ADR-011; 04 §4.2.2; 05 §2.2.1):* the hard-coded `AdminOnlyKinds` list is withdrawn; the engine
is constructed with the configured `KindDefaults` (Helm `defaults.<kind>.permissions`) and
derives admin-only creation from each kind's configured `adminEdit` default — no kind, Endpoint
included, is special-cased. Every table test runs with the shipped defaults **and** with the
flipped variant (all `adminEdit` defaults inverted); IT-PE-09/22 revised, IT-PE-27…31 added.
*Rewritten 2026-12-12 r8 (`00` §20.1, §20.2, §20.17, §20.21; 04 §4.2.2 step 4; ADR-012;
supersedes the 2026-12-10 container rule above):* adminRelate is a flag on **each
relationship** (`core.Association.AdminRelate`), not on an object. A user may not remove,
retarget or change the Attrs (inline text, credential and how it is sent) of a locked
relationship, may move a locked chain item, and may freely add or remove unlocked relationships
of the same object; a credential lock never covers origins, rules or a GitRepository URL. In the
rows below "Worker with adminRelate" now means fixture `at-rel-src`, whose **every**
relationship is locked (08 §4.3), and `ep-user-rel` is an Endpoint whose credential relationship
is locked. IT-PE-02/03/06/07/09/11/16/18–22/24/25/28/32 revised.


| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-PE-01 | Precondition violations are fail-safe | T0 | `AuthorizeChange(p, nil, nil, …)`; `before`/`after` with different `Ref`; `after` of a different kind | `Decision{Allowed:false}` (no panic) for user and admin; logged as programming error | AuthorizeChange Pre; I-18 |
| IT-PE-02 | Unresolvable contained-object flags (*Revised 2026-12-10*) | T0 | user adds Model `ghost` for which `TargetFlags` returns `ok=false` to an open Worker; user removes `ghost` from an open Worker; same removal when the Worker's `ghost` reference has adminRelate (*r8*) | add → `adminConnect` (flags treated as all set, fail-safe); removal from the open Worker → **allowed** (contained flags not consulted for removal); removal of the locked reference → `adminRelate` with `Resource` = the Worker and `Association` = the `ghost` reference | AuthorizeChange; FR-015, FR-017; 04 §4.2.2 steps 4–5 |
| IT-PE-03 | Determinism and ordering (*Revised 2026-12-10*) | T0 | crafted request of 04 §5.8 (*r8:* Worker `w` whose chain entry `p` and Model `alpha` reference have adminRelate: add Model `fable` (adminConnect), remove Prompt `p`, set `adminEdit`) evaluated 1 000× and with shuffled association order | identical `Decision`; 3 reasons sorted by (code, resource): `adminConnect Model/fable`, `adminRelate Worker/w (chain p)`, `flagsAdminOnly Worker/w`; the `adminRelate` reason carries `Resource` = `Worker/w` and the locked `Association`. *(r7 expectation, superseded r8: also `adminRelate Worker/w (model +fable)` — adding is no longer locked.)* | AuthorizeChange Post; FR-023; AC-PERM-27 (cause) |
| IT-PE-04 | admin short-circuit (property) (*Revised 2026-12-10 r2–r5*) | T0 | `rapid`: random kinds (all seven incl. Endpoint), flags, before/after diffs incl. `endpointRefs` and Endpoint `credentialRef`, principal admin | always `Allowed` for `AuthorizeChange`, `AuthorizeAction` (except withdrawn `invoke`, IT-PE-12) | FR-003, FR-010 |
| IT-PE-05 | Monotonicity in flags (property) | T0 | random user change; set one more flag on any involved object | a denied decision never becomes allowed | 04 §4.2.2 test obligation |
| IT-PE-06 | AllowedActions consistent with decisions (property, *Revised 2026-12-11 r7*) | T0 | random object (all seven kinds) + principal | `Update` == `AuthorizeChange(before, before+descriptionEdit)`; `Delete` == delete decision; `ChangeFlags` == flag-change decision; `DisplayValue` == `WriteValue` == `AuthorizeAction(setValue)` (FR-016); `ChangeContainedLists` == decision for adding an unlocked entry to `obj`; *(r8)* `ProtectedAssociations` == exactly the associations whose removal by the principal is denied with `adminRelate` (for a user: those with `AdminRelate` set; for admin: empty); `EditRelateFlags` == principal is admin | AllowedActions Post; UI-3…UI-7; FR-016 |
| IT-PE-07 | Prompt-chain locks per entry (*Revised 2026-12-10*) (*Rewritten 2026-12-12 r8, `00` §20.1, §20.17*) | T0 | open Worker (adminEdit unset), chain `[p-safety🔒, A(inline)🔒, B(inline), p-base, p-safety]` where 🔒 = the **entry** has adminRelate (the second `p-safety` entry is unlocked). User: (a) insert `p-style`; (b) move `p-base` to front; (c) remove the unlocked `p-safety`; (d) remove `B`; (e) edit text of `B`; (f) swap `p-safety🔒` and `p-base`; (g) move `A🔒` to the end; (h) remove `p-safety🔒`; (i) edit text of `A🔒`; (j) replace `p-safety🔒` by `p-style`; (k) clear the flag on `A🔒`; (l) set the flag on `B` | (a)–(g) allowed (unlocked entries free; locked entries may be moved, FR-195); (h), (i), (j) one `adminRelate` reason each with `Resource` = Worker and `Association` = the locked entry; (k), (l) `flagsAdminOnly`. Duplicated Prompts are matched as a multiset: (c) does not count as removing the locked `p-safety`. Admin: all allowed. *(Superseded: container-level adminRelate cases (d)–(h) of 2026-12-10.)* | FR-017, FR-018, FR-020, FR-194, FR-195; DM-INV-12; AC-PERM-15/30 (cause) |
| IT-PE-08 | Re-save is not an add | T0 | Worker already contains adminConnect Model `fable`; user edits description and re-saves | allowed (DM-INV-11 "re-saving … is not an add") | FR-015 |
| IT-PE-09 | Create rules (*Revised 2026-12-10 r6*) | T0 | shipped `KindDefaults`: user creates Worker with the configured default flags; with `adminConnect:true`; *(r8)* with a `modelRefs` entry carrying `adminRelate:true`; user creates Model, Endpoint with the configured default flags; admin creates Model with `adminEdit:false`; admin creates Endpoint with `adminConnect:true`; *(r8)* admin creates Worker with locked chain entries | allowed; `flagsAdminOnly`; `flagsAdminOnly` (FR-194); `adminOnlyKind` each (+ no `flagsAdminOnly`) — because their configured `adminEdit` default is set; allowed; allowed; allowed. *(r8: `permissions.adminRelate` is no longer a field; a manifest carrying it is `InvalidSpec`, IT-CODEC-12.)* | FR-010…FR-012; DM-INV-07/10; `00` §18.6 |
| IT-PE-10 | Delete of a containing object (*Revised 2026-12-10*) (*Rewritten 2026-12-12 round 8, `00` §20.3*) | T0 | user deletes (a) Worker with adminRelate set containing ≥ 1 object; (b) Worker with adminRelate set and empty lists; (c) open Worker containing `p-safety`; (d) Worker with adminEdit set | (a), (b), (c) allowed by the PolicyEngine — adminRelate plays no role in deletion (the relationships of (a) and (c) are refused by the API with 409 `inUse`, IT-API-54, not by policy); (d) `adminEdit`. *(r7 expectation, superseded: (a) `adminRelate`, FR-021.)* | FR-014, FR-037 (FR-021 withdrawn r8); DM-INV-23; 04 §4.2.2 step 6; AC-PERM-20 (cause) |
| IT-PE-11 | Association attribute changes (*Revised 2026-12-10 r2–r5*) (*Rewritten 2026-12-12 r8, `00` §20.1, §20.5, §20.12; FR-193*) | T0 | adminEdit cleared on every container; (a) Connection whose `credential.adminRelate` is set: user changes `credential.format`, `credential.name`, `credential.in`, the `credentialRef`, a `secretRef`, removes the credential; (b) same Connection: user adds an origin, edits an origin URL, adds / removes a rule, changes rule methods; (c) Connection with `credential.adminRelate` unset: user changes `format` and the `credentialRef`; (d) GitRepository whose `auth.adminRelate` is set: user changes `auth.scheme`, `auth.username`, the `credentialRef`, removes `auth`; (e) same GitRepository: user changes `url`; (f) Model with `credentialAdminRelate` set: user changes `credentialRef`, then only `baseUrl` and `fields` | (a) one `adminRelate` per change, `Resource` = the Connection; (b) allowed (origins and rules are never locked); (c) allowed (subject to adminConnect of the new Credential); (d) `adminRelate`, `Resource` = the GitRepository; (e) allowed; (f) `adminRelate`, then allowed. *(Superseded r2–r7: object-level adminRelate on the Connection / GitRepository; per-rule bindings.)* *(Connection `inbound` attributes, `connectionRefs[].outbound` and `inbound.targetModel`: Withdrawn (2026-12-10 r2–r3: Connection is egress only; no inbound target).)* | FR-020, DM-INV-12; AC-PERM-16 (cause) |
| IT-PE-12 | AuthorizeAction table (*Revised 2026-12-11 r7*) | T0 | actions {`setValue`, `displayValue`, `generateValue`} × {admin, user} × Credential adminEdit {set, unset} × consumer {Model, Connection, Endpoint} | user + adminEdit set → denied `adminEdit` for all three; otherwise allowed; the consumer never changes the decision; display allowed ⇔ set allowed (IT-PE-33) | AuthorizeAction; FR-016, FR-043, FR-044; DM-INV-08, DM-INV-09 |
| IT-PE-13 | FR-042 implication (property) | — | — | **Withdrawn (2026-12-11 r7: not requested — FR-042 withdrawn; display = set permission is IT-PE-33)** | — |
| IT-PE-14 | Fuzz robustness | — | — | **Withdrawn (2026-12-11 r7: not requested — fuzz robustness target NFR-007 withdrawn)** | — |
| IT-PE-15 | Goroutine safety and latency | — | — | **Withdrawn (2026-12-11 r7: not requested — latency target)** | — |
| IT-PE-16 | Locks are per relationship (property, new) (*Rewritten 2026-12-12 r8, `00` §20.1*) | T0 | `rapid`: random user change of a container; toggle `AdminRelate` on one association that the change neither removes, retargets nor alters (moves allowed) | decision identical before/after the toggle — a lock affects only its own relationship. *(Superseded r7 property: "toggle adminRelate on any contained object" — objects no longer carry it.)* | 04 §4.2.2 step 4; FR-017, FR-018; AC-PERM-30 (cause) |
| IT-PE-17 | Harness override is admin-only | — | — | **Withdrawn (2026-12-10 r2–r5: one harness for all Workers set in the Helm values, `00` §14.5; DM-INV-27 and the harness-selection reason withdrawn)** | — |
| IT-PE-18 | Credential-containing kinds as containers (new; *Revised 2026-12-10 r2–r5*) | T0 | user (adminEdit cleared on the container) changes: Model `credentialRef` (AS-6); Connection `egress.origins[].credential.credentialRef` (AS-7; *changed 2026-12-16, `00` §31:* per origin, was `credential.credentialRef`; *r8, `00` §20.5:* was rule binding); GitRepository `auth.credentialRef` (AS-9; *r8, `00` §20.12:* was rule binding); Endpoint `credentialRef` (AS-12) — each with the **credential relationship's** adminRelate set / unset (*r8, `00` §20.1*: `credentialAdminRelate`, `origins[].credential.adminRelate` (*per origin, 2026-12-16*), `auth.adminRelate`), and new Credential with adminConnect set / unset; *(2026-12-16, `00` §31:)* a Connection whose origin `api` has a locked credential: the user renames `api`, changes its URL and rules; removes origin `api`; changes the credential of an unlocked second origin | relationship adminRelate set → `adminRelate` (`Resource` = container); unset + adding adminConnect Credential → `adminConnect` (`Resource` = Credential); unset + Credential without adminConnect → allowed. *(2026-12-16:)* rename / URL / rules → allowed; removing `api` → `adminRelate`; the unlocked origin's credential → as unlocked above. *(Connection `inbound.sharedSecretRef` (AS-8) and the GitRepository top-level `credentialRef`: Withdrawn (2026-12-10 r2).)* | FR-015, FR-017, FR-184; DM-INV-11/12; AC-PERM-11/16, AC-ENDPOINT-22 (cause) |
| IT-PE-19 | adminRelate on objects that contain nothing (new) | — | — | **Withdrawn (2026-12-12 r8: `00` §20.1 — no object carries adminRelate; a `permissions.adminRelate` key is rejected as a withdrawn field, IT-CODEC-12)** | — |
| IT-PE-20 | Composite FR-019 (new) | T0 | *(r8)* user adds open Model and removes a locked Model reference on (a) Worker with adminEdit set; (b) `at-rel-src` (every relationship locked, adminEdit unset); (c) a Worker with adminEdit set and locked relationships; (d) open Worker adding `stub-locked`; (e) `at-rel-src` adding an open Model only | (a) `adminEdit`; (b) `adminRelate` (the removal only); (c) `adminEdit` + `adminRelate`; (d) `adminConnect`; (e) allowed (locks never block adds, `00` §20.2) | FR-019, DM-INV-13; AC-PERM-19 (cause) |
| IT-PE-21 | ProtectedAssociations shape (new; *Revised 2026-12-10 r2–r5*) | T0 | `AllowedActions` for `bob` on Worker `at-rel-src` (adminRelate) and on `at-beta`; on Endpoint `ep-user-rel` (adminRelate, adminEdit cleared) | *(r8)* `at-rel-src`: `ChangeContainedLists=true` (unlocked entries may be added), `ProtectedAssociations` = every chain item, Model, Connection, GitRepository and **Endpoint subscription** entry (all locked in the fixture) with `container` = the Worker; `at-beta` (no locks): `ChangeContainedLists=true`, empty list; `ep-user-rel`: its credential relationship protected, nothing else; admin: empty lists, `EditRelateFlags=true` | AllowedActions; UI-6; AC-PERM-15 (cause) |
| IT-PE-22 | Endpoint is admin-only under the shipped defaults (new r2–r5; *Revised 2026-12-10 r6*) | T0 | shipped `KindDefaults`: user creates Endpoint (any type, configured default flags); admin creates; `AdminOnlyCreate(Endpoint)` | user → `adminOnlyKind`; admin allowed; `AdminOnlyCreate(Endpoint)` = true **because** `defaults.endpoint.permissions.adminEdit` is true (shipped `{adminEdit: true, adminConnect: false}`; r8: no `adminRelate`) — with the default unset the user is allowed (IT-PE-28) | FR-011, FR-012; DM-INV-07; 04 §4.2.2 step 1; AC-ENDPOINT-05 (cause) |
| IT-PE-23 | Endpoint update, enable / disable (new r2–r5) | T0 | user changes `description`, `type`, webhook settings, `internal`/`external` side flags (enable, disable) on (a) `ep-bearer` (adminEdit set); (b) `ep-user` (adminEdit cleared) | (a) `adminEdit` for every change incl. side flags (enable/disable is an update, not a separate action); (b) allowed | FR-174; 04 §4.2.2 step 2; spec §5 Endpoint rows; AC-ENDPOINT-07 (cause) |
| IT-PE-24 | Subscribe / unsubscribe (AS-11) (new r2–r5) | T0 | user adds to a Worker's `endpointRefs` (a) `ep-open` (flags unset) on an open Worker; (b) `ep-locked` (adminConnect) on an open Worker; (c) `ep-open` on `at-rel-src` (every relationship locked); user removes (d) `ep-locked` from an open Worker; (e) any Endpoint from `at-rel-src`; (f) re-saves an existing `ep-locked` subscription unchanged | (a) allowed; (b) `adminConnect`, `Resource` = Endpoint; (c) *(r8, `00` §20.1, §20.2)* allowed — the new subscription is unlocked; (d) allowed (Endpoint flags never block removal); (e) `adminRelate`; (f) allowed (re-save is not an add) | FR-177, FR-015, FR-017; DM-INV-11/12; AC-ENDPOINT-20/21 (cause) |
| IT-PE-25 | Endpoint Credential reference (AS-12) (new r2–r5) | T0 | user changes `credentialRef` of (a) `ep-user` (adminEdit cleared, credential relationship unlocked) to an open Credential; (b) to `restricted-token` (adminConnect); (c) of `ep-user-rel` (`credentialAdminRelate` set, *r8*); (d) of `ep-bearer` (adminEdit set); (e) *(r8)* description and `internal` of `ep-user-rel` | (a) allowed; (b) `adminConnect`, `Resource` = Credential; (c) `adminRelate`, `Resource` = Endpoint; (d) `adminEdit` (+ `adminRelate` only if the relationship is locked); (e) allowed (FR-193) | FR-184; 04 §4.2.2 steps 2, 4, 5; AC-ENDPOINT-22 (cause) |
| IT-PE-26 | Deleting containers with adminRelate (Endpoint and subscriptions) (new r2–r5) | T0 | user deletes (a) `ep-user-rel` (adminRelate, has a Credential); (b) an `open` Endpoint with adminRelate and no Credential, adminEdit cleared; (c) Worker with adminRelate and ≥ 1 subscription only; (d) Worker with adminRelate and no contained entries | *Rewritten 2026-12-12 round 8 (`00` §20.3):* (a)–(d) allowed by the PolicyEngine; blocking by held relationships (a Credential, subscriptions) and by subscribers is the API's 409 `inUse` (`*InUseError`, IT-API-35, IT-API-54), not a policy decision. *(r7 expectation, superseded: (a) `adminRelate`; (c) `adminRelate`.)* | FR-037, FR-183 (FR-021 withdrawn r8); DM-INV-23; 04 §4.2.2 step 6 |
| IT-PE-27 | `KindDefaults.AdminOnlyCreate` table (new r6) | T0 | `AdminOnlyCreate(k)` for all seven kinds with `shipped.yaml`, `k.yaml`, `k2.yaml`, `flipped.yaml` (§4); an unknown kind | shipped: true for Model, Connection, GitRepository, Credential, Endpoint, false for Worker, Prompt; K: Endpoint and Credential false; K2: Model, Connection, GitRepository false, Worker and Prompt true; flipped: exact inverse of shipped; unknown kind → true (fail-safe) | KindDefaults.AdminOnlyCreate; FR-012; DM-INV-07; `00` §18.6 |
| IT-PE-28 | Modified defaults let users create Endpoints and Credentials (new r6) | T0 | variant K: user creates (a) an Endpoint of each type and (b) a Credential, with flags equal to the configured defaults; (c) the same with `adminEdit:true`; (d) a Model; then (e) user subscribes an open Worker to the user-created Endpoint, (f) changes its `credentialRef` after an admin locked that credential relationship (`credentialAdminRelate`, r8) | (a), (b) allowed; (c) `flagsAdminOnly` (DM-INV-10: users create with the configured defaults); (d) `adminOnlyKind`; (e) allowed; (f) `adminRelate` — the rest of the algorithm is unchanged for user-created objects | FR-011, FR-012, FR-145; DM-INV-07, DM-INV-10; `00` §18.6; AC-PERM-32 (cause) |
| IT-PE-29 | Generated table test with flipped defaults (new r6) (*Revised 2026-12-11 r7*) | T0 | the IT-PM matrix expanded in-process (no API) with `shipped.yaml` and `flipped.yaml` | every create cell follows the configured `adminEdit` default (flipped: Worker and Prompt admin-only, the other five user-creatable); all non-create cells identical between the two runs *r7:* NFR-007 reference dropped. | 04 §4.2.2 test obligation (r6) |
| IT-PE-30 | No Endpoint special case (property, new r6) | T0 | `rapid`: random `KindDefaults`, random create/update/delete/contained-list changes; compare an Endpoint and a Connection with identical flags, defaults and container shape (association role mapped) | identical decisions and reason codes; `create admin-only ⇔ configured adminEdit default` holds for every kind | 04 §4.2.2 property "create admin-only ⇔ configured adminEdit default"; `00` §18.6 |
| IT-PE-31 | Construction and withdrawn symbols (new r6) | T0 (+ static) | `NewPolicyEngine` with a `KindDefaults` lacking `endpoint`; with all kinds; static check of `pkg/authz` | missing kind → error naming `defaults.endpoint` (start-up refuses, FR-144); full map → engine; no exported `AdminOnlyKinds` and no comparison of a kind with `Endpoint` (or any kind constant) in the decision code (AST check) | NewPolicyEngine; 04 §4.2.2; ADR-011 |
| IT-PE-32 | `secretRef` changes are admin only (new r7; *revised 2026-12-16, `00` §33*) | T0 | Model / Endpoint / GitRepository / Connection origin credential (*per origin, 2026-12-16, `00` §31*) with adminEdit unset; user creates with, sets, changes or clears a `secretRef` (a) with the credential relationship unlocked; (b) *(r8, `00` §20.1)* with it locked; (c) user edits another field and keeps the `secretRef` (also renaming the origin carrying it); admin does (a) | (a) `secretRefAdminOnly` naming the object and the slot (no adminConnect check applies, the Secret is not a console object); (b) `adminRelate` and `secretRefAdminOnly`; (c) allowed; admin allowed; with adminEdit set the user also gets `adminEdit`. *(Superseded 2026-12-16: (a) allowed.)* | FR-048; `05` §6 note (secretRef row); DM-INV-08 |
| IT-PE-33 | Display ⇔ set permission (property, new r7) | T0 | all Credentials × principals × flag combinations | `AuthorizeAction(displayValue)` allowed ⇔ `AuthorizeAction(setValue)` allowed; with adminEdit set only admin | FR-016; DM-INV-08, DM-INV-09 |

### 2.3 ObjectStore facade (C4, 04 §4.2.3) — IT-OS

Setup unless stated: T1, `git-http` remote with seeded fixture tree
`test/fixtures/console/baseline/` (ConfigMap envelopes, 05 §2.0), fake clock. *Revised 2026-12-11
r7 (`00` §19.5, A-28 rejected, A-31):* the console reads console objects from the GitOps repo and
monitors no sync, cluster or runtime status — the `memstore` StatusStore and `fake-argo` fakes are
removed. A page load remembers the commit it read; a save branches from that commit, commits and
merges; a merge conflict fails the save with an error naming the conflict, the change commit and
the commit merged into (IT-OS-25). No other conflict detection (no If-Match/ETag, retries,
serialisation or read-your-writes tests).

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-OS-01 | Store not started | T1 | call `Snapshot`/`Mutate` before initial clone completes | `*UnavailableError{git}`; API `/readyz` 503 | Snapshot Pre; E34 |
| IT-OS-02 | Read-your-writes across replicas | — | — | **Withdrawn (2026-12-11 r7: not requested — read-your-writes / minCommit mechanism; A-31: a page load reads a commit, a save merges (IT-OS-25))** | — |
| IT-OS-03 | minCommit failures | — | — | **Withdrawn (2026-12-11 r7: not requested — read-your-writes / minCommit mechanism; A-31: a page load reads a commit, a save merges (IT-OS-25))** | — |
| IT-OS-04 | Snapshot immutability and indexes (*Revised 2026-12-10*) (*Revised 2026-12-11 r7*) | T1 | take S1; Mutate; compare | S1 unchanged; `List` sorted by name; `Referrers(Model/stub-a)` = containing Workers; `RuntimeAgentOwner("at-alpha-stub-a")` = (at-alpha, stub-a); `Flags` equals `spec.permissions` of the decoded `spec.yaml` after defaulting *r7:* the FR-035 in-use index is not asserted. | Snapshot Post; FR-035 |
| IT-OS-05 | Mutate postconditions (*Revised 2026-12-11 r7*) | T1 | load at commit H; create Prompt `x` | a branch from H with one commit C containing `console/prompts/x.yaml` (= `Codec().Encode`, ConfigMap `prompt.x`) is merged into `gitops.branch`; `Mutate` returns C and the merge commit; nothing else is written | Mutate Post; FR-131; `00` §19.5 A-31 |
| IT-OS-06 | Build errors abort | T1 | `Build` returns each of `*ValidationError`, `*ForbiddenError`, `*ReferencedError`, `*AlreadyExistsError` | same error type returned; remote head unchanged; no push attempted (`git-http` push counter 0) | Mutate errors |
| IT-OS-07 | IfMatch against latest tree | — | — | **Withdrawn (2026-12-11 r7: not requested — version precondition (If-Match); A-31: edit conflicts are detected by the git merge only, `00` §19.5)** | — |
| IT-OS-08 | Create of an existing name (*Revised 2026-12-11 r7*) | T1 | create an object whose `<kind>.<name>` file already exists in the tree being merged into | `*ConflictError` → 409 `alreadyExists` (IT-API-50); nothing merged | Mutate; FR-030; DM-INV-04; `00` §19.3 A-22 |
| IT-OS-09 | Non-fast-forward retry re-runs Build (*Revised 2026-12-11 r7*) | T1 | `git-http` hook pushes one foreign commit between fetch and push | success; `Retries=1`; `Build` invoked twice; second invocation saw the foreign commit's tree *r7 (A-31):* a non-conflicting concurrent commit is merged; Build is not re-run against a newer tree; conflict case: IT-OS-25. | Mutate concurrency; §6.2 |
| IT-OS-10 | Retries exhausted | — | — | **Withdrawn (2026-12-11 r7: not requested — retry / serialisation logic beyond the git merge, A-31, `00` §19.5)** | — |
| IT-OS-11 | TOCTOU re-validation (*Revised 2026-12-10*) (*Revised 2026-12-11 r7*) | T1 | user saves Worker adding `stub-a`; hook makes an admin commit before our push that (a) sets `stub-a` adminConnect; (b) deletes Prompt `p-style` used by the save; (c) sets adminRelate on the Worker's reference to `p-base`, which the save removes (*r8, `00` §20.1*) | (a) `*ForbiddenError{adminConnect}`; (b) `*ValidationError` (reference); (c) `*ForbiddenError{adminRelate}`; nothing committed *r7:* permission re-check against the tree being merged into; a git conflict is IT-OS-25. | UC-7 7a/7b; AC-PERM-13 (cause) |
| IT-OS-12 | In-process serialisation | — | — | **Withdrawn (2026-12-11 r7: not requested — retry / serialisation logic beyond the git merge, A-31, `00` §19.5)** | — |
| IT-OS-13 | Cross-replica serialisability | — | — | **Withdrawn (2026-12-11 r7: not requested — retry / serialisation logic beyond the git merge, A-31, `00` §19.5)** | — |
| IT-OS-14 | Secret leak propagates | — | — | **Withdrawn (2026-12-11 r7: not requested — commit secret scan, FR-132 withdrawn)** | — |
| IT-OS-15 | Mutate deadline | — | — | **Withdrawn (2026-12-11 r7: not requested — deadline)** | — |
| IT-OS-16 | Lifecycle algorithm (*Revised 2026-12-10 r2–r5*) | — | — | **Withdrawn (2026-12-11 r7: not requested — object status; A-28 rejected: the console does not monitor sync, cluster or runtime status, `00` §19.5)** | — |
| IT-OS-17 | Status when cluster cache stale (*Revised 2026-12-10*) | — | — | **Withdrawn (2026-12-11 r7: not requested — object status; A-28 rejected: the console does not monitor sync, cluster or runtime status, `00` §19.5)** | — |
| IT-OS-18 | Watch ordering and resume | — | — | **Withdrawn (2026-12-11 r7: not requested — cluster watch; the console reads the GitOps repo, `00` §19.5)** | — |
| IT-OS-19 | Out-of-band invalid manifest (*Revised 2026-12-10*) | — | — | **Withdrawn (2026-12-11 r7: not requested — object status; A-28 rejected: the console does not monitor sync, cluster or runtime status, `00` §19.5)** | — |
| IT-OS-20 | Snapshot age when fetch fails | — | — | **Withdrawn (2026-12-11 r7: not requested — snapshot age reporting)** | — |
| IT-OS-21 | Status carries Worker Endpoint URLs (new; *Revised 2026-12-10 r2–r5*) | — | — | **Withdrawn (2026-12-11 r7: not requested — object status; A-28 rejected: the console does not monitor sync, cluster or runtime status, `00` §19.5)** | — |
| IT-OS-22 | Codec-independent snapshot (new) | T1 | same baseline tree encoded with the `crdfake` codec; build a snapshot with that backend's `Codec()` | `Snapshot` content (refs, flags, associations, versions as blob SHAs of the respective files) is equal modulo `Version`; no code path outside the codec inspects envelope keys | 04 §1.3 item 4; IT-SWAP |
| IT-OS-23 | Snapshot Endpoint indexes (new r2–r5) | T1 | baseline with `ep-bearer` (Credential `ep-bearer-token`) subscribed by `at-alpha`, `at-beta`, `at-locked`, `at-rel-src`; `ep-open` subscribed by `at-beta` | `EndpointUsingCredential("ep-bearer-token")` = `ep-bearer`; unused Credential → `ok=false`; `Subscribers("ep-bearer")` = the four Workers sorted; `Referrers(Endpoint/ep-open)` = `[Worker/at-beta]`; `Referrers(Credential/ep-bearer-token)` = `[Endpoint/ep-bearer]` | Snapshot; DM-INV-35, FR-183 |
| IT-OS-24 | TOCTOU re-validation for Endpoints (new r2–r5) | T1 | (a) `bob` saves Worker subscribing `ep-open`; hook makes an admin commit before our push that sets `ep-open` adminConnect; (b) admin creates Endpoint `e2` referencing Credential `c`; concurrent commit makes `ep-bearer` reference `c`; (c) admin deletes Endpoint `ep-open` while `bob` subscribes a Worker to it | (a) `*ForbiddenError{adminConnect}`; (b) `*ValidationError` `CredentialAlreadyUsedByEndpoint` (DM-INV-35); (c) exactly one of: delete succeeds and the save fails with `*ValidationError` (reference), or the save succeeds and the delete fails with `*ReferencedError`; nothing dangling in the final tree | UC-7 7a; FR-177, FR-183; DM-INV-35/38 |
| IT-OS-25 | Edit conflict via git merge (new r7, A-31) | T1 | `bob` loads Worker `w` at commit H; another change modifies the same lines of `w` and is committed (H'); `bob` saves | the save creates a branch from H, commits change C and merges into H'; the merge conflicts → typed error carrying the conflicting path(s), the SHA of C and the SHA of H'; nothing is merged into the target branch. Variant: the concurrent change touches another file (or non-overlapping lines) → merged, save succeeds. No version / ETag check is made | Mutate; `00` §19.5 A-31; FR-034 |

### 2.4 GitOpsWriter (C4 internal, 04 §4.2.4) — IT-GOW

*Revised 2026-12-11 r7 (A-31, `05` §8.3):* commits are made on a branch from the loaded commit and merged; commit verbs `create`, `update`, `delete`, `write-value`, `set-flags`; trailers `Console-Actor`, `Console-Change-Id`, `Console-Action`, `Console-Trace-Id`. Secret scan, ambiguous-push and timeout rows withdrawn.

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-GOW-01 | Head with invalid credentials | T1 | `git-http` returns 401/403 | `*UnavailableError{git}`; metric `adc_gitops_commits_total{outcome="unavailable"}` unchanged (Head is not a commit) | Head |
| IT-GOW-02 | Stale base SHA (*Revised 2026-12-11 r7*) | T1 | `Commit{Parent: H0}` after remote moved to H1 | `*ConflictError`; remote head H1 *r7 (A-31):* the commit is made on a branch from the given parent and merged; only a merge conflict fails (IT-OS-25). | Commit Pre; §6.2 |
| IT-GOW-03 | Concurrent commits from the same parent (*Revised 2026-12-11 r7*) | T1 | two writers (separate clones) `Commit{Parent: H0}` released simultaneously by a barrier, 200 iterations | exactly one succeeds per iteration; loser `*ConflictError`; no merge commits ever created *r7 (A-31):* both commits merged when they do not conflict; otherwise the second fails with the A-31 error. | Commit concurrency |
| IT-GOW-04 | Paths outside `console/` | T1 | `Writes["argocd/app.yaml"]`, `Deletes["../x"]` | rejected before any network I/O (`*ValidationError`, 04 §4.1) | Commit Pre |
| IT-GOW-05 | Canonical serialisation (*Revised 2026-12-10*) (*Revised 2026-12-11 r7*) | T1 | commit the same object built from differently ordered maps; commit an object carrying `status`, `managedFields`, `uid`, `resourceVersion`, `finalizers` | byte-identical files equal to `Codec().Encode` (envelope order of 05 §2.0, `spec.yaml` block scalar with keys in Go struct order); forbidden fields absent | Commit Pre; 05 §8.1; `00` §19.5 |
| IT-GOW-06 | Commit message and identity (*Revised 2026-12-11 r7*) | T1 | commit with actor `sub-bob` role user, verb update, change-id U, trace id T | subject `update <kind>/<name> by sub-bob`; trailers `Console-Actor: sub-bob`, `Console-Role: user`, `Console-Change-Id: U`, `Console-Action: update`, `Console-Trace-Id: T`; author = committer = `gitops.commitAuthor`; no user e-mail anywhere in the commit object; every written ConfigMap has annotation `console.adc.dev/change-id: U` *r7:* verbs `create`, `update`, `delete`, `write-value`, `set-flags`; trailers `Console-Actor`, `Console-Change-Id`, `Console-Action`, `Console-Trace-Id` only (`05` §8.3). | Commit Post; FR-004, FR-131 |
| IT-GOW-07 | Secret scan encodings | — | — | **Withdrawn (2026-12-11 r7: not requested — commit secret scan, FR-132 withdrawn)** | — |
| IT-GOW-08 | Ambiguous push, server accepted | — | — | **Withdrawn (2026-12-11 r7: not requested — ambiguous-push idempotency)** | — |
| IT-GOW-09 | Ambiguous push, server rejected | — | — | **Withdrawn (2026-12-11 r7: not requested — ambiguous-push idempotency)** | — |
| IT-GOW-10 | ReadTree | T1 | unknown SHA; known SHA with non-console files in the repo | `*NotFoundError`; map contains only `console/**` manifests | ReadTree |
| IT-GOW-11 | Atomic writes + deletes | T1 | one commit with 2 writes and 1 delete | single commit containing all three changes | Commit Post; FR-131 |
| IT-GOW-12 | Timeout | — | — | **Withdrawn (2026-12-11 r7: not requested — timeout)** | — |
| IT-GOW-13 | Real git server parity | T3 (Gitea) | re-run IT-GOW-02/03/06/08 against Gitea over HTTPS with token auth | identical results *(r7: branch-protection clause withdrawn — not requested, A-33, D-Q-04)* | Commit |

### 2.5 Storage: StorageBackend, ObjectCodec (StatusStore, ArgoStatusReader withdrawn r7) (C4/C6, 04 §4.2.5, 05 §10.1)

*Revised 2026-12-11 r7 (`00` §19.5):* StatusStore (IT-SS) and ArgoStatusReader (IT-ARGO) are withdrawn — there are no status ConfigMaps and no sync monitoring; StorageBackend live reads are withdrawn (the console reads git). ObjectCodec remains; console-object ConfigMaps live in the console namespace `<console-ns>`.

*New 2026-12-10 (ADR-001, `00` §13.11).* These suites replace IT-CR. Unless stated, the
implementation under test is the MVP **`configmap`** backend; every IT-CODEC/IT-SB/IT-SS row is
part of the shared `contracttest` package and is also run against `memstore` (T1) and the
test-only `crdfake` backend (T2 variant `crdfake`, §3.5.1). Rows marked *(configmap)* assert
ConfigMap-specific representation and are replaced by the backend's own representation goldens
for `crdfake`.

#### 2.5.1 ClusterReader (former 04 §4.2.5) — IT-CR — Withdrawn

| ID | Former purpose | Status |
|---|---|---|
| IT-CR-01 | Not synced | Withdrawn (2026-12-10: ClusterReader replaced by StorageBackend, 04 §4.2.5); re-homed as IT-SB-01 |
| IT-CR-02 | Observed object fields | Withdrawn (2026-12-10: console CRDs replaced by ConfigMaps + status ConfigMaps); re-homed as IT-SB-02 and IT-SS-01 |
| IT-CR-03 | ArgoCD Application mapping | Withdrawn (2026-12-10: moved to ArgoStatusReader); re-homed as IT-ARGO-01 |
| IT-CR-04 | RequestRefresh | Withdrawn (2026-12-10: moved to ArgoStatusReader); re-homed as IT-ARGO-02 |
| IT-CR-05 | RequestRefresh without RBAC | Withdrawn (2026-12-10: moved to ArgoStatusReader); re-homed as IT-ARGO-03 |

#### 2.5.2 ObjectCodec — IT-CODEC (golden: ConfigMap envelope encode/decode)

Golden files: `test/fixtures/storage/configmap/<kind>-<case>.yaml` (expected `Encode` output) and
`test/fixtures/storage/configmap/invalid/<case>.yaml` (decode error cases).

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-CODEC-01 | Encode golden per kind *(configmap)* (*Revised 2026-12-11 r7*) | T0 | encode one fixture object per kind — Worker with chain/inline/Models/Connections/`endpointRefs`; Model with `baseUrl`, `credentialRef` and `fields`; Model with `secretRef`; Connection (egress only) with one `credentialRef` and one `secretRef` binding; GitRepository; Prompt with multi-line text; Credential; Endpoint `webhook` and `bearer-token` with both side flags — also from differently ordered input maps | byte-identical to golden: `apiVersion: v1`, `kind: ConfigMap`, `metadata.name: <kind-lowercase>.<id>` (*r7 third set:* stable id, label `console.adc.dev/id`; label `console.adc.dev/name` carries the name; relations carry ids, `05` §2.0, §2.3), `namespace: <console-ns>`, labels `console.adc.dev/managed: "true"`, `console.adc.dev/kind`, `console.adc.dev/name`, annotations `console.adc.dev/kind`, `console.adc.dev/schema-version: v1alpha1`, sync-wave annotation as `05` §2.0, `change-id`; `data` has exactly the key `spec.yaml` (block scalar, Go struct order, 2-space indent) | Encode Post; 05 §2.0, §8.1; DM-INV-30 |
| IT-CODEC-02 | Encode strips server and status fields (*Revised 2026-12-11 r7*) | T0 | object with `status`, `uid`, `resourceVersion`, `managedFields`, `finalizers`, `generation` | none present in the output; `status` never in `spec.yaml`; no `status.yaml` key | Encode Post; `00` §19.5 |
| IT-CODEC-03 | Round trip (property) (*Revised 2026-12-10 r2–r5*) | T0 | `rapid` generator over all seven `<Kind>Spec` types (incl. `EndpointSpec`, optional fields, Unicode text, empty lists) | `Decode(Encode(x))` deep-equals `x` after defaulting; `Encode(Decode(b)) == b` for every golden | Encode/Decode; 05 §10.1 |
| IT-CODEC-04 | Defaults applied on decode (*Revised 2026-12-11 r7*) | T0 | manifests without `permissions` per kind, decoded with the shipped `KindDefaults` and with variant K; Endpoint without `internal`/`external`; Model without `fields` | flags = the **configured** kind defaults (A-43); other per-kind defaults (Endpoint sides) are not filled by the codec — they are written explicitly at create (IT-API-45); Model `fields` stays absent (no field default is filled in) | Decode Post; FR-011, FR-145; 05 §2.2, §2.2.1; `00` §19.3 A-43 |
| IT-CODEC-05 | Envelope errors *(configmap)* | T0 | not a ConfigMap; missing `console.adc.dev/kind` annotation; label/annotation kind mismatch; name ≠ `<kind>.<id-label>` (*r7 third set*); two data keys; `binaryData`; `status.yaml` key; missing `managed` label | `*ValidationError{code: EnvelopeInvalid}` with the offending path | Decode errors; DM-INV-30/31 |
| IT-CODEC-06 | Schema-version and spec errors (*Revised 2026-12-10 r2–r5*) (*Revised 2026-12-11 r7*) | T0 | `schema-version: v9`; unknown field in `spec.yaml`; CEL rule violations (`open` Endpoint with `credentialRef`; `webhook` Endpoint without `credentialRef`; `webhook` settings on a `bearer-token` Endpoint; reserved Endpoint name `healthz`; Endpoint name 64 chars); type error (`adminEdit: "ture"`) | `UnsupportedSchemaVersion`; `InvalidSpec` with field path `spec.<…>` (or `metadata.name`) for each *r7:* credential slots: exactly one of `credentialRef` / `secretRef{name,key}`; `open` Endpoint neither (DM-INV-33, DM-INV-41). | Decode errors; 05 §2.2 point 1, §3.8; DM-INV-33/39 |
| IT-CODEC-07 | DecodeLive equals Decode | T0 | `unstructured` live ConfigMap (with `uid`, `resourceVersion`, `managedFields`, `finalizers`, `deletionTimestamp`) vs git bytes of the same object | equal logical object; server fields ignored by the logical object and exposed only via `StorageBackend.Get` metadata | DecodeLive; 05 §10.1 |
| IT-CODEC-08 | Path is backend-independent (*Revised 2026-12-10 r2–r5*) (*Revised 2026-12-11 r7 third set*) | T0 | `Path(kind, id)` for all seven kinds with the `configmap` and `crdfake` codecs | `console/<kind-plural>/<id>.yaml` for both (`gitops.path` honoured; Endpoint → `console/endpoints/<id>.yaml`); a rename does not change the path (`00` §19.6 Q-47) | Path; 05 §8.1, §10.3 |
| IT-CODEC-09 | Schema lookup | T0 | `Schema(Worker, v1alpha1)`; `Schema(Worker, v9)`; `SupportedSchemaVersions(Worker)` | embedded schema incl. CEL rules (same bytes as published `/api/schemas/worker/v1alpha1.json`, proposed); error for `v9`; `[v1alpha1]` | Schema; 05 §10.2 |
| IT-CODEC-10 | Spec hash stability | T0 | `sha256(data["spec.yaml"])` from git bytes vs from the live ConfigMap after an ArgoCD-style apply (YAML re-serialisation of `metadata` only) | identical (`observedSpecHash` input, 05 §2.4) | 05 §2.4; 04 §6.1 rule 5 |
| IT-CODEC-11 | Fuzz (*Revised 2026-12-11 r7*) | T0 (fuzz) | `FuzzDecodeEnvelope` over random YAML/ConfigMaps | no panic; every failure is a `*ValidationError` with one of the three codes | Decode |
| IT-CODEC-12 | Withdrawn fields are rejected (*Revised 2026-12-11 r7*) | T0 | manifests carrying Worker `invocationMode`, `spec.runtime.harnessProfile`, `connectionRefs[].inbound`/`outbound`; Connection `inbound`; GitRepository access-mode, branch-prefix, `defaultBranch`, top-level `credentialRef`; template references; Model `reasoning`, `effort`, `endpoint`; Endpoint `generateCredential`, `maxConcurrentInvocations`; Credential `source.type: existing`, `remoteRef.version`, `remoteRef.properties`, `rotation`, `generation`; `tls.caBundleRef`; *(Revised 2026-12-12 r8, `00` §20.16)* Prompt `format`; *(Revised 2026-12-12 round 8, `00` §20.5)* Connection rule `name`, rule `pathMatch` (incl. `Exact`), rule `credentialBinding`; *(Revised 2026-12-12 r8, `00` §20.6, §20.9)* GitRepository `egress`, `cloneInstructions`; *(Revised 2026-12-12 r8, `00` §20.1)* `spec.permissions.adminRelate` on any kind; *(2026-12-16, `00` §31, once the cleanup bead has removed the legacy field)* Connection `spec.credential` | `InvalidSpec` naming the field for each (unknown field) | Decode errors; 05 §3.1–§3.8; `00` §19.2, §19.4, §20.16 |

#### 2.5.3 StorageBackend (configmap) — IT-SB

*Revised 2026-12-11 r7 (`00` §19.5):* the console does not read console objects from the cluster;
IT-SB-01…07 are withdrawn and only the backend selection (IT-SB-08) remains.

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-SB-01 | Not synced (← IT-CR-01) | — | — | **Withdrawn (2026-12-11 r7: not requested — live reads of console objects from the cluster; the console reads the GitOps repo, `00` §19.5)** | — |
| IT-SB-02 | Live object fields (← IT-CR-02) | — | — | **Withdrawn (2026-12-11 r7: not requested — live reads of console objects from the cluster; the console reads the GitOps repo, `00` §19.5)** | — |
| IT-SB-03 | Selection | — | — | **Withdrawn (2026-12-11 r7: not requested — cluster-side backend reads and capabilities, `00` §19.5)** | — |
| IT-SB-04 | Watch | — | — | **Withdrawn (2026-12-11 r7: not requested — live reads of console objects from the cluster; the console reads the GitOps repo, `00` §19.5)** | — |
| IT-SB-05 | Capabilities *(configmap)* | — | — | **Withdrawn (2026-12-11 r7: not requested — cluster-side backend reads and capabilities, `00` §19.5)** | — |
| IT-SB-06 | RequiredClusterObjects match the chart | — | — | **Withdrawn (2026-12-11 r7: not requested — cluster-side backend reads and capabilities, `00` §19.5)** | — |
| IT-SB-07 | Stale cache | — | — | **Withdrawn (2026-12-11 r7: not requested — live reads of console objects from the cluster; the console reads the GitOps repo, `00` §19.5)** | — |
| IT-SB-08 | Backend selection (*Revised 2026-12-11 r7*) | T1 | `storage.backend` ∈ {`configmap`, `crd`, `kro`, `bogus`} in the MVP build | `configmap` → `Name()=="configmap"`; `crd` → available only in builds with the crd backend (test build: `crdfake`); `kro`/`bogus` → startup error naming `storage.backend` (FR-144) *r7:* only the codec selection (`storage.backend`) remains. | 04 §9.1; FR-137 |

#### 2.5.4 StatusStore (configmap) — IT-SS — Withdrawn r7 (`00` §19.5)

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-SS-01 | PutStatus creates the status ConfigMap *(configmap)* | — | — | **Withdrawn (2026-12-11 r7: not requested — status ConfigMaps (`adc-status`); A-28 rejected, `00` §19.5)** | — |
| IT-SS-02 | UID mismatch replaces | — | — | **Withdrawn (2026-12-11 r7: not requested — status ConfigMaps (`adc-status`); A-28 rejected, `00` §19.5)** | — |
| IT-SS-03 | Idempotent SSA | — | — | **Withdrawn (2026-12-11 r7: not requested — status ConfigMaps (`adc-status`); A-28 rejected, `00` §19.5)** | — |
| IT-SS-04 | Conflict | — | — | **Withdrawn (2026-12-11 r7: not requested — status ConfigMaps (`adc-status`); A-28 rejected, `00` §19.5)** | — |
| IT-SS-05 | GetStatus | — | — | **Withdrawn (2026-12-11 r7: not requested — status ConfigMaps (`adc-status`); A-28 rejected, `00` §19.5)** | — |
| IT-SS-06 | DeleteStatus | — | — | **Withdrawn (2026-12-11 r7: not requested — status ConfigMaps (`adc-status`); A-28 rejected, `00` §19.5)** | — |
| IT-SS-07 | Writer isolation | — | — | **Withdrawn (2026-12-11 r7: not requested — status ConfigMaps (`adc-status`); A-28 rejected, `00` §19.5)** | — |
| IT-SS-08 | Orphan sweep | — | — | **Withdrawn (2026-12-11 r7: not requested — status ConfigMaps (`adc-status`); A-28 rejected, `00` §19.5)** | — |
| IT-SS-09 | Object ConfigMap untouched | — | — | **Withdrawn (2026-12-11 r7: not requested — status ConfigMaps (`adc-status`); A-28 rejected, `00` §19.5)** | — |
| IT-SS-10 | Size bound | — | — | **Withdrawn (2026-12-11 r7: not requested — status ConfigMaps (`adc-status`); A-28 rejected, `00` §19.5)** | — |
| IT-SS-11 | Endpoint status size and shape (new r2–r5) | — | — | **Withdrawn (2026-12-11 r7: not requested — status ConfigMaps (`adc-status`); A-28 rejected, `00` §19.5)** | — |

#### 2.5.5 ArgoStatusReader — IT-ARGO — Withdrawn r7 (`00` §19.5)

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-ARGO-01 | Application mapping (← IT-CR-03) | — | — | **Withdrawn (2026-12-11 r7: not requested — ArgoCD sync monitoring and refresh; A-28 rejected, `00` §19.5)** | — |
| IT-ARGO-02 | RequestRefresh (← IT-CR-04) | — | — | **Withdrawn (2026-12-11 r7: not requested — ArgoCD sync monitoring and refresh; A-28 rejected, `00` §19.5)** | — |
| IT-ARGO-03 | RequestRefresh without RBAC (← IT-CR-05) | — | — | **Withdrawn (2026-12-11 r7: not requested — ArgoCD sync monitoring and refresh; A-28 rejected, `00` §19.5)** | — |
| IT-ARGO-04 | Not synced | — | — | **Withdrawn (2026-12-11 r7: not requested — ArgoCD sync monitoring and refresh; A-28 rejected, `00` §19.5)** | — |
| IT-ARGO-05 | Foreign resources ignored | — | — | **Withdrawn (2026-12-11 r7: not requested — ArgoCD sync monitoring and refresh; A-28 rejected, `00` §19.5)** | — |

### 2.6 CredentialStore (C5, 04 §4.2.6) — IT-SW

*Revised 2026-12-10 (`00` §13.8):* the store reads **and** writes values of `managed` and
`existing` entries via ESO (PushSecret for writes, short-lived ExternalSecret for reveal); the
"external mode → `*ExternallyManagedError`" contract is withdrawn. Suite ID kept (`IT-SW`, from the
component's former name "SecretWriter"; renamed CredentialStore, 04 D-Q-22).
*Revised 2026-12-11 r7 (`00` §19.2, §19.5):* only console-managed values exist; a value is typed
or produced by **Generate**; anyone permitted to set it may display it at any time; deleting the
Credential deletes the value. Withdrawn: `existing` entries, pinned versions, rotation overlap
(`previous`), reveal copies, overwrite protection, version preconditions. Pre-existing values
are used through a `secretRef` slot, which the CredentialStore never touches.
Setup: T2 envtest, console namespace `<console-ns>` (the only non-runtime namespace, `00` §19.5),
Credential fixtures `test/fixtures/console/credentials/*.yaml`, chart's Kubernetes-backed store
(Secret `adc-push-<cred>` written directly). A store outside Kubernetes (PushSecret) is only
exercised by SP-24; rows depending on it are blocked on SP-24. *(2026-12-12 G1: SP-24 reported
(`test/spikes/sp-24/RESULTS.md`); those rows are written, except how a value **update** reaches
the store, which waited for owner decision `09` A-59 — *answered 2026-12-14, `00` §26.2 item
4: the `write-value` commit bumps a force-sync annotation on the PushSecret*.)* *(Revised 2026-12-12 r9, `00`
§21.2:)* the generated PushSecret manifest is under the console's control and is checked here
without ESO (one per Credential, one `spec.data` entry, `deletionPolicy: Delete`; IT-SW-04,
IT-SW-13); ESO's behaviour with it is checked against Vault in T3 variant V (§1.2) after
SP-24. All tests capture logs/spans and
run the canary scanner at the end (IT-SW-15).

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-SW-01 | External-mode Credential rejects writes | — | — | **Withdrawn (2026-12-10: `*ExternallyManagedError` withdrawn — existing entries are writable, `00` §13.8; read-only behaviour now applies only to pinned versions, IT-SW-16)** | — |
| IT-SW-02 | Value size/type validation (*Revised 2026-12-11 r7*) | T2 | 0 B; 65 537 B; `api-key` with `username` key | `*ValidationError` each; nothing written *r7:* type checks only; no size bound. *(r7 third set: `basic-auth` case withdrawn, DM-Q-24 design default.)* | Put Pre |
| IT-SW-03 | Version preconditions | — | — | **Withdrawn (2026-12-11 r7: not requested — value version preconditions, replay idempotency and concurrent-write handling (overwrite protection, A-36))** | — |
| IT-SW-04 | Put postconditions (*Revised 2026-12-11 r7*) | T2 | Credential, Put `CANARY-echo-a-token-…`, Kubernetes-backed store | Secret `adc-push-<cred-id>` (id of `echo-a-token`) in `<console-ns>` (key `value`), label `console.adc.dev/credential=<cred-id>`; `valueVersion` bumped in the same `write-value` commit; no value in labels, annotations or events. Store outside Kubernetes (PushSecret): ~~blocked on SP-24 (V-1, V-23)~~ written 2026-12-12 G1 (end of cell). *(Revised 2026-12-12 r9, `00` §21.2:)* the manifest part is not blocked — with `secrets.storeRef` naming a store outside Kubernetes, the create commit holds exactly one PushSecret `adc-push-<cred-id>` for the Credential, with `spec.deletionPolicy: Delete`, `selector.secret.name: adc-push-<cred-id>` and exactly one `spec.data` entry (`secretKey: value` → `remoteKey` = `source.remoteRef.key`, `property: value`); two Credentials never share a PushSecret or a `remoteKey`; server-side dry-run against the ESO CRD passes. The entry ESO writes in Vault (one property `value`): T3 variant V after SP-24. *(2026-12-12 G1, SP-24:)* in variant V, after the create commit is synced, PushSecret `adc-push-<cred-id>` is `Ready=True` reason `Synced` and Vault entry `source.remoteRef.key` holds only property `value` (hash = canary hash), `current_version` 1, `custom_metadata` `managed-by=external-secrets`. A later Put: *(2026-12-14, `00` §26.2 item 4, `09` A-59:)* the same commit changes the PushSecret's force-sync annotation (ESO does not push a changed value Secret by itself); on variant V the Vault entry then holds the new value hash at `current_version` 2 | Put Post; FR-041, FR-046, FR-240; `06` §3.1.1 |
| IT-SW-05 | basic-auth layout | — | — | **Withdrawn (2026-12-11 r7 third set: the `basic-auth` Credential type is withdrawn; a Secret holds the value exactly as injected, DM-Q-24 design default)** | — |
| IT-SW-06 | PushSecret readiness (*Revised 2026-12-10*) (*Revised 2026-12-11 r7*) | T2 | variant `remote`; Put; test sets PushSecret `Ready=True` after 5 s; second case never Ready | ~~Blocked on SP-24 (GAP-29, V-1, V-23)~~ *(written 2026-12-12 G1, SP-24:)* in both cases Put returns as soon as `adc-push-<cred-id>` is written; the CredentialStore neither waits for nor reads the PushSecret status (A-28; `04` C5 failure modes). The ESO status the test sets mirrors SP-24: success `Ready=True` reason `Synced`; never Ready = `Ready=False` reason `Errored` (generic message, e.g. `could not get source secret`, `set secret failed`) | Put Post; ADR-005 |
| IT-SW-07 | Idempotent replay | — | — | **Withdrawn (2026-12-11 r7: not requested — value version preconditions, replay idempotency and concurrent-write handling (overwrite protection, A-36))** | — |
| IT-SW-08 | Concurrent rotate | — | — | **Withdrawn (2026-12-11 r7: not requested — value version preconditions, replay idempotency and concurrent-write handling (overwrite protection, A-36))** | — |
| IT-SW-09 | Generate (*Revised 2026-12-11 r7 third set*) | T0 (UI unit) | the Credential form's Generate action, 1 000 calls | each value is `whsec_` + base64 of 32 random bytes (Standard Webhooks, `00` §19.6 Q-50; `05` §3.1); no duplicates; generated in the browser (Web Crypto) — no server call is made (`00` §19.6 D-Q-43); the value is then set like a typed value (IT-API-52) | FR-043 |
| IT-SW-10 | Generate with overlap | — | — | **Withdrawn (2026-12-11 r7: not requested — rotation overlap (`previous`), A-15)** | — |
| IT-SW-11 | Generate precondition (*Revised 2026-12-10 r2–r5*) | — | — | **Withdrawn (2026-12-11 r7: not requested — generation preconditions for existing entries / generation policy, `00` §19.2)** | — |
| IT-SW-12 | Display and Meta (*Revised 2026-12-11 r7*; was "Reveal and Meta") | T2 | Display before any value; after Put; Meta | `*NotFoundError` before a value; after Put the value read from Secret `adc-push-<cred-id>` (`06` §3.1.1) — no reveal ExternalSecret or copy, no time limit, no audit; Meta reads no value and `ValueMeta` has no value-bearing field | Display, Meta; FR-016, FR-046; DM-INV-09; `00` §19.2 |
| IT-SW-13 | Delete semantics (*Revised 2026-12-11 r7*) | T2 | Delete a Credential with a value twice; Delete a never-written one | Secret `adc-push-<cred-id>` absent; `nil` each time. Store outside Kubernetes (remote entry removal): ~~blocked on SP-24 (V-23)~~ written 2026-12-12 G1 in IT-ESO-08. *(Revised 2026-12-12 r9, `00` §21.2:)* the delete commit removes the Credential's PushSecret manifest (and no other PushSecret); removal of the Vault entry by ESO (`deletionPolicy: Delete`) is IT-ESO-08 in T3 variant V after SP-24 | Delete; FR-045, FR-240; DM-INV-24 |
| IT-SW-14 | Kubernetes API unavailable | T2 | stop envtest API server (or toxiproxy reset) | `*UnavailableError{kubernetes}` for every method within the 5 s/3 s deadlines | errors; §6.4 |
| IT-SW-15 | No value leakage | T2 | run IT-SW-02…22 with canaries | canary scan of captured logs, span attributes/events, error strings, Kubernetes Events, ConfigMaps: zero matches; spans `adc.credential.<op>` carry name, source type and value version only | NFR-001, FR-041 |
| IT-SW-16 | Pinned version is read-only (new) | — | — | **Withdrawn (2026-12-11 r7: not requested — existing entries and pinned versions, `00` §19.2)** | — |
| IT-SW-17 | Existing entry: named properties only (new) | — | — | **Withdrawn (2026-12-11 r7: not requested — existing entries and pinned versions, `00` §19.2)** | — |
| IT-SW-18 | Existing entry never written by the console (new) | — | — | **Withdrawn (2026-12-11 r7: not requested — existing entries and pinned versions, `00` §19.2)** | — |
| IT-SW-19 | Reveal of an existing entry (new) | — | — | **Withdrawn (2026-12-11 r7: not requested — existing entries and pinned versions, `00` §19.2)** | — |
| IT-SW-20 | Concurrent reveals share one ExternalSecret (new) | — | — | **Withdrawn (2026-12-11 r7: not requested — reveal copy, A-36)** | — |
| IT-SW-21 | System values (*Revised 2026-12-11 r7*) | T2 | write and delete a system value (e.g. the proxy identity signing key) twice | written with a system label; delete idempotent; never displayable through E16 (no Credential object, 404) | WriteSystemValue/DeleteSystemValue; 04 §7.4 |
| IT-SW-22 | Reveal leftovers swept (new) | — | — | **Withdrawn (2026-12-11 r7: not requested — reveal copy, A-36)** | — |
| IT-SW-23 | Endpoint Credential generation (new r2–r5; *Revised 2026-12-10 r6*) | — | — | **Withdrawn (2026-12-11 r7: not requested — Endpoint-specific generation; Generate is on the Credential form only (IT-SW-09, IT-UI-31))** | — |
| IT-SW-24 | Typed and generated values are stored the same way (new r7) | T2 | Put a typed value; Put a value from Generate | both stored in `adc-push-<cred-id>` with the same layout; Display returns exactly the stored value | Put, Generate, Display; FR-043; `00` §19.2 |

### 2.7 PromptRenderer (C13, 04 §4.2.7) — IT-PR

*Revised 2026-12-11 r7:* only the 64 KiB Prompt text limit remains (A-26); duplicate warning and latency rows withdrawn; *r7 third set:* each item is followed by a newline (`00` §19.6 Q-48).

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-PR-01 | Unknown Prompt | T0 | chain `[promptRef: ghost]` | `*ValidationError` path `chain[0].promptRef` | Render Pre |
| IT-PR-02 | Malformed item | T0 | item with both `PromptRef` and `Inline`; with neither | `*ValidationError` per item index | Render errors |
| IT-PR-03 | Size limits at boundaries (*Revised 2026-12-11 r7*) | T0 | Prompt 65 536 B / 65 537 B; rendered 262 144 B / 262 145 B (multi-byte UTF-8 at the boundary) | accept / reject; limits counted in bytes *r7:* only Prompt text 64 KiB (65 536 B accepted, 65 537 B rejected); inline and rendered caps withdrawn (A-26). | FR-060; DM-INV-20 |
| IT-PR-04 | Output invariants | T0 | fixture chains | `Text == strings.Join(segments, "\n\n")`; `Bytes == len(Text)`; `EstimatedTokens == ceil(Bytes/4)` | Render Post |
| IT-PR-05 | Determinism | T0/T1 | render each `test/fixtures/prompts/*.input.yaml` 1 000× and in two processes | byte-identical to `*.golden.txt` | Render Post; 04 C13 |
| IT-PR-06 | Duplicate warning | — | — | **Withdrawn (2026-12-11 r7: not requested — duplicate warning, FR-064)** | — |
| IT-PR-07 | Concurrency and latency | — | — | **Withdrawn (2026-12-11 r7: not requested — latency target)** | — |

### 2.8 RuntimeAdapter (C7, 04 §4.2.8) — IT-RA

*Revised 2026-12-11 r7 (`00` §19.4, §19.5):* the adapter renders manifests that the console commits to the GitOps repo; it applies nothing and reads no runtime status, so reconcile, watch, retry, leader and status rows are withdrawn. Models map provider, `modelId`, `baseUrl`, the credential slot and the non-empty `fields` (`06` §3.2). Bedrock: blocked on SP-38.

Setup: T2 envtest with runtime CRDs and Helm-rendered static objects; adapter under test called
directly (no C6) with fixture inputs; golden comparison per §3.4 conventions.
*Revised 2026-12-10 r2–r5 (04 §4.2.8):* per-Worker harness selection, reasoning support,
invocation modes and webhook bindings are removed from the contract; `ApplyEndpoint`,
`EndpointDesired`, `WorkerDesired.Subscriptions`, the 06 §6.5 routing table in `ApplyInbound` and
`PlatformTemplate` (replacing `DefaultTemplates`) are added. Inputs are built by the shared
`desiredtest` helper from 08 §4 fixtures so that IT-RA and IT-RAG use identical `WorkerDesired` /
`EndpointDesired` values.


| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-RA-01 | Capabilities constant and consumed (*Revised 2026-12-11 r7*) | T1 | call twice | identical values per process; `Providers = [anthropic, bedrock, openai]` (*revised 2026-12-12 r9, `00` §21.7, §21.8:* MVP `[anthropic]`; bedrock, openai post-MVP); `CallerProtocol="a2a"`; `RequestForms` with A2A 1.0 names only; reflection: no `MaxDistinctPromptRefs`, `EffortValues`, `AgentCardRouted`, `SubPaths`, `HarnessProfiles`, `InvocationModes`, `Reasoning` fields | Capabilities; FR-186; 06 §7 |
| IT-RA-02 | ApplyCredential per consuming namespace (*Revised 2026-12-11 r7*) | T2 | Credential used via `credentialRef` by a Model, a Connection binding and a `webhook` Endpoint; a second consumer set using `secretRef` only; then remove the Model | ExternalSecrets `adc-cred-<cred>` only in the namespaces that need one: the runtime namespace (Model) and `<console-ns>` (bindings, Endpoints; `00` §19.5); keys `value` (no `previous`); `secretRef` consumers produce **no** ExternalSecret; `open` Endpoints none; after removal the runtime-namespace copy is removed from the generated manifests | ApplyCredential Post; 06 §3.1; FR-048 |
| IT-RA-03 | Apply idempotency (all Apply*) (*Revised 2026-12-10 r2–r5*) | — | — | **Withdrawn (2026-12-11 r7: not requested — server-side-apply idempotency; the console does not apply runtime objects, `00` §19.5 (rendering determinism: IT-RA-31))** | — |
| IT-RA-04 | RefreshCredential precondition | — | — | **Withdrawn (2026-12-11 r7: not requested — refresh action (E17), A-15)** | — |
| IT-RA-05 | ApplyModel (*Revised 2026-12-11 r7*) | T2 | goldens G-MODEL-ANTHROPIC, G-MODEL-OPENAI, G-MODEL-SECRETREF (§4); a Model with `fields` empty; provider not mappable | `ModelConfig adc-model-<m>`: `provider`, `model` = `modelId`, provider-block `baseUrl` = `spec.baseUrl`, `apiKeySecret`/`apiKeySecretKey` (`adc-cred-<cred>`/`value` or the `secretRef` as given), `stream: true`, and **only** the provider-block fields present in `spec.fields` (`06` §3.2); empty `fields` → no provider-block field except `baseUrl`; unmappable provider → `*UnsupportedError`. Bedrock: **blocked on SP-38 (V-33, GAP-39)**. *Post-MVP (2026-12-12 r9, `00` §21.7, §21.8):* G-MODEL-OPENAI and the Bedrock case (SP-38, SP-37 deferred); the MVP runs G-MODEL-ANTHROPIC, G-MODEL-SECRETREF, empty `fields` and an unmappable provider | ApplyModel; 06 §3.2; FR-053, FR-054; `00` §19.4 |
| IT-RA-06 | ApplyPrompt | T2 | G-PROMPT-* | ConfigMap matches golden (label `kagent.dev/prompt-library: "true"`, key `prompt`, trailing newline trimmed); removed when no Worker with Runtime Agents contains the Prompt | ApplyPrompt |
| IT-RA-07 | ApplyConnection (*Revised 2026-12-11 r7*) | T0 | G-CONN-* (header injection, `credentialRef` and `secretRef` bindings) | goldens. Binding `in: query`: *was blocked on SP-19 (GAP-13, V-7)* *(2026-12-12 G1, SP-19 — unblocked; `in: query` is offered, `09` A-56, `00` §26.2 item 3: golden `<c>-<o>-cred` with `backend.auth.secretRef {name, key: value}` + `backend.auth.location.queryParameter {name: <binding name>}`, no `prefix`)* | ApplyConnection; FR-048 |
| IT-RA-08 | ApplyConnection with unresolved Credential (*Revised 2026-12-11 r7*) | T0 | binding whose `credentialRef` names a missing Credential | rejected on save (DM-INV-06); the renderer never produces a rule without its credential policy; a `secretRef` is not checked (`00` §19.2) | ApplyConnection Pre; DM-INV-06 |
| IT-RA-09 | ApplyWorker fan-out and pruning (*Revised 2026-12-10 r2–r5*) (*Revised 2026-12-11 r7*) | T2 | Worker with Models [stub-a, stub-b] subscribed to [`ep-bearer`, `ep-open`] → remove stub-b in the next call | first: per Runtime Agent the merged AgentTemplate, Agent (`harnessRef` = the single Harness), EgressPolicy (if egress), gateway token, inbound `HTTPRoute <a>-inbound` with rules `ep-ep-bearer` and `ep-ep-open`; second: all `at-alpha-stub-b` objects (incl. its inbound route) deleted **in the same call**; `PerAgent` has only stub-a *r7:* pruning = the manifests are removed from the GitOps repo (`00` §19.5). | ApplyWorker Post; FR-074 |
| IT-RA-10 | ApplyWorker preconditions (*Revised 2026-12-11 r7*) | T0 | invalid name; Runtime Agent id not a valid DNS label | `*ValidationError`; nothing rendered. *(Distinct-Prompt cap: withdrawn r7, A-26.)* | ApplyWorker Pre; DM-INV-02 |
| IT-RA-11 | Harness change recreates Agent | — | — | **Withdrawn (2026-12-10 r2–r5: one Harness `runtime.kagent.harness.name` for all Workers; `harnessRef` never changes, GAP-05 withdrawn; re-homed: image change without Agent recreation → IT-RA-27)** | — |
| IT-RA-12 | Delete progress | — | — | **Withdrawn (2026-12-11 r7: not requested — reconcile progress, watches, retries, leader election and runtime status; A-28 rejected, `00` §19.5)** | — |
| IT-RA-13 | RuntimeRef | — | — | **Withdrawn (2026-12-10: `RuntimeRef` removed with C10; endpoint URLs are computed by C18 — IT-EP)** | — |
| IT-RA-14 | SetupWatches re-enqueue (*Revised 2026-12-10 r2–r5*) | — | — | **Withdrawn (2026-12-11 r7: not requested — reconcile progress, watches, retries, leader election and runtime status; A-28 rejected, `00` §19.5)** | — |
| IT-RA-15 | Retriable errors | — | — | **Withdrawn (2026-12-11 r7: not requested — reconcile progress, watches, retries, leader election and runtime status; A-28 rejected, `00` §19.5)** | — |
| IT-RA-16 | Leader-only | — | — | **Withdrawn (2026-12-11 r7: not requested — reconcile progress, watches, retries, leader election and runtime status; A-28 rejected, `00` §19.5)** | — |
| IT-RA-17 | ApplyInbound — routing table (*Revised 2026-12-11 r7*) | T0 | table rendered from G-ENDPOINT (Endpoints `ep-open`, `ep-hook`, `ep-bearer`, disabled `ep-off`; Workers `at-alpha` (2 Models; `ep-bearer`, `ep-off`), `at-beta` (`ep-open`, `ep-bearer`), `at-hook` (`ep-hook`), zero-Model Worker subscribed to `ep-bearer`); permuted input order | ConfigMap `adc-inbound-routes` in `<console-ns>`, committed to the GitOps repo with the change (`00` §19.5), equals golden (06 §6.5): sides, upstream, identity prefix, enabled Endpoints only with `type`, `sides`, credential Secret reference (`adc-cred-<cred>` or the `secretRef` as given; none for `open`); `routes[]` = exactly the (enabled Endpoint, Runtime Agent) pairs; permutation → byte-identical; no secret value (canary scan) | ApplyInbound; 04 §4.2.14; FR-178; DM-INV-38 |
| IT-RA-18 | ProxyConfigLoaded from the proxy hash (new; *Revised 2026-12-10 r2–r5*) | — | — | **Withdrawn (2026-12-11 r7: not requested — reconcile progress, watches, retries, leader election and runtime status; A-28 rejected, `00` §19.5)** | — |
| IT-RA-19 | PlatformTemplate | — | — | **Withdrawn (2026-12-16, `00` §34 item 1, adc-dqr.6.2: `RuntimeAdapter.PlatformTemplate` and E38 withdrawn; the console does not expose the harness)** | — |
| IT-RA-20 | Composing backend skips † sub-reconcilers (new; *Revised 2026-12-10 r2–r5*) | — | — | **Withdrawn (2026-12-11 r7: not requested — composing storage backends (post-MVP, SP-25))** | — |
| IT-RA-21 | Per-Model gateway key lifecycle | — | — | **Withdrawn (2026-12-10 r2–r5: per-Model LLM route and gateway key withdrawn, inference direct via the kagent ModelConfig, `00` §15.4, 06 §3.2)** | — |
| IT-RA-22 | Reasoning effort mapping | — | — | **Withdrawn (2026-12-10 r2–r5: effort had the single value `default`, Helm reasoning flag withdrawn, `00` §15.4; re-homed r6: effort per model from `models.available[]` — IT-RA-05, IT-RAG-02, IT-RAG-49/50)** | — |
| IT-RA-23 | ApplyEndpoint: ingress route per enabled side (*Revised 2026-12-11 r7*) | T0 | `ep-bearer` (both sides), `ep-bearer-2` (internal only), `ep-open` with variant N (internal side without `Ingress`); then clear `external` on `ep-bearer`; then disable it | `HTTPRoute adc-ep-ep-bearer-internal` (parentRef `adc-internal`) and `adc-ep-ep-bearer-external` (parentRef `adc-edge`), side hostname, `PathPrefix <basePath>/ep-bearer`, backend `adc-inbound`, no URL rewrite, owner labels; variant N: no internal route; clearing `external` removes only the external route manifest; disabling removes both | ApplyEndpoint Post; 06 §6.2; FR-174, FR-176 |
| IT-RA-24 | ApplyEndpoint preconditions (*Revised 2026-12-11 r7*) | T0 | Endpoint whose `credentialRef` names a missing Credential | rejected on save (IT-API-46 / DM-INV-06); the renderer is not called with it | ApplyEndpoint Pre; DM-INV-06 |
| IT-RA-25 | ApplyEndpoint DNS hand-off and state (new r2–r5) (*Revised 2026-12-11 r7*) *(2026-12-12 G1, SP-29)* | T2 | side config with `dns: {provider: external-dns, zone}`; without `dns` *(`fake-dns-check` withdrawn: no DNS state in the console, A-28)* | Expected *(from SP-29)*: with `dns`, the rendered `adc-ep-<e>-<side>` routes carry the side hostname in `spec.hostnames` and **no** external-dns annotation (no target — it is a Gateway annotation of the platform, `04` ASM-19 — and no ttl / proxied unless the values set them); without `dns` the same routes; the console records no DNS state and exposes none. | ApplyEndpoint Post; 06 §6.2; GAP-33, V-26; D-Q-34 |
| IT-RA-26 | WorkerDesired.Subscriptions → inbound rules (new r2–r5) | T2 | Worker with `Subscriptions` [`ep-bearer` enabled both sides, `ep-bearer-2` enabled internal only, `ep-off` `Enabled=false`]; then unsubscribe `ep-bearer`; then subscribe nothing | one rule per subscribed **enabled** Endpoint (`ep-ep-bearer`, `ep-ep-bearer-2`; side-independent upstream path `/<e>/<a>`), none for `ep-off`; after unsubscribe only `ep-ep-bearer-2` remains; with no enabled subscription `<a>-inbound` (and `<a>-inbound-limits`) is deleted; `PerAgent` reports per-(Endpoint, agent) rule acceptance | ApplyWorker Post; 06 §6.3; FR-177, FR-178; DM-INV-38 |
| IT-RA-27 | Harness image change without Agent recreation (*Revised 2026-12-11 r7*) | T2 | Helm upgrade changes `runtime.kagent.harness.image` digest | only the Harness `adc-kagent` manifest changes; Agent manifests unchanged (same names, same `harnessRef`) | 04 §3.7 Harness; 06 §5.2.1; V-28 |
| IT-RA-28 | Delete of an Endpoint (new r2–r5) (*Revised 2026-12-11 r7*) | T2 | `Delete(Endpoint/ep-open)` with routes on both sides and table entries | ingress routes `adc-ep-ep-open-*` removed (`done=false` until gone); table entries disappear with the next `ApplyInbound` (not by `Delete`); `<a>-inbound` rules of former subscribers are removed by their Worker reconcile; the Credential ExternalSecret is removed by CredentialSync when no other consumer exists *r7:* manifests removed from the GitOps repo; no status. *Revised 2026-12-12 round 8 (`00` §20.3):* a deletable Endpoint has no subscribers and no console Credential (FR-037), so the fixture has none; the "former subscribers" and Credential ExternalSecret parts are checked on unsubscribe / credential change instead (IT-RA-26). | Delete; 06 §1.4; FR-183, FR-037 |
| IT-RA-29 | Endpoint objects and routing table from one tree (*Revised 2026-12-11 r7*) | T0 | one change that subscribes `at-beta` to `ep-bearer-2` and disables `ep-open` | the single commit contains consistent ingress routes and routing table: no route to a disabled Endpoint, no route without its Endpoint entry | ApplyInbound Pre; DM-INV-38 |
| IT-RA-30 | ApplyWorker renders the inbound policies (new r6) (*Revised 2026-12-11 r7*) *(2026-12-12 G1, SP-35, SP-36)* | T2 | Worker `at-hook` subscribed to `ep-hook` (webhook) and `ep-bearer`; then unsubscribe `ep-hook`; then delete the Worker's last Model | first call: `<a>-inbound` rules `ep-ep-hook` (no method match) and `ep-ep-bearer` (`POST`), `<a>-inbound-rewrite` with **one** `targetRefs` entry (`ep-ep-bearer`; webhook rules are not targeted — *2026-12-12 G1, SP-35*), `<a>-ep-ep-hook-webhook` — exactly the `InboundPolicyGenerator` output (IT-IPG) applied by SSA; second: rule `ep-ep-hook` and the webhook policy deleted **in the same call**, the rewrite policy unchanged; third: route and both policies deleted; `PerAgent` reports per-(Endpoint, agent) acceptance including policy acceptance *(2026-12-12 G1:)* webhook policy content per SP-35 (`06` §6.4 shape), rewrite policy per SP-36; on a cluster a removed `targetRefs` entry is effective in ~1 s (SP-36). | ApplyWorker Post (r6); 04 §4.2.8, §4.2.16; 06 §6.3–§6.4 |
| IT-RA-31 | Rendering is deterministic (new r7; ← IT-RA-03) | T0 | render the same snapshot twice and in two processes | byte-identical manifests | 04 §4.2.8; `00` §19.5 |

### 2.9 RuntimeClient (C10, former 04 §4.2.9) — IT-RC — Withdrawn

All rows **Withdrawn (2026-12-10: C10 withdrawn — the console contains no runtime invocation
client, `00` §13.6, ADR-006)**. Behaviour that still exists on the call path is now owned by the
Inbound Auth Proxy (pass-through) and kagent, and is tested by IT-PROXY:

| ID | Former purpose | Now covered by |
|---|---|---|
| IT-RC-01 | Message size precondition | — (proxy enforces only the webhook body limit, IT-PROXY-08) |
| IT-RC-02 | Invoke request shape (headers, identity JWT) | IT-IDF-01/02, IT-PROXY-23 |
| IT-RC-03 | insecure mode | — (dev-only kagent `insecure` mode; `runtime.kagent.authMode` is checked by IT-HELM-08) |
| IT-RC-04 | Invoke terminal result | IT-PROXY-17 |
| IT-RC-05 | Unavailable, never retried | IT-PROXY-12 |
| IT-RC-06 | JSON-RPC error sanitised | — (errors are passed through unchanged to callers) |
| IT-RC-07 | Session busy | IT-PROXY-27 |
| IT-RC-08 | Timeout cancels | — (caller concern) |
| IT-RC-09 | Stream ordering and closure | IT-PROXY-18 |
| IT-RC-10 | Stream stall and idle | IT-PROXY-18 (idle timeout) |
| IT-RC-11 | Stream ctx cancel | — (caller concern) |
| IT-RC-12 | Submit | IT-PROXY-19 |
| IT-RC-13 | Get / List retry once | IT-PROXY-19 (GetTask pass-through) |
| IT-RC-14 | Cancel semantics | — (caller concern) |
| IT-RC-15 | Real kagent parity | IT-PROXY-17…20 (T3) |
| IT-RC-16 | Pool and leaks | IT-PROXY-18 (goleak on the proxy) |

### 2.10 Connection template interface (C12, former 04 §4.2.10) — IT-CAT — Withdrawn

All rows **Withdrawn (2026-12-10 r2–r5: no Connection templates — only the Connection object;
C12, E25–E27 and the `catalog.*` Helm keys withdrawn, `00` §14.2)**. Connections and
GitRepositories are created through E4 with their full spec; that path is covered by IT-API and
IT-PM. Absence of the former routes: IT-API-24; absence of the Helm keys: IT-HELM-07.

| ID | Former purpose | Now covered by |
|---|---|---|
| IT-CAT-01 | List | — |
| IT-CAT-02 | Get unknown | — |
| IT-CAT-03 | Instantiate parameter validation | — (Connection validation on E4: IT-API-17) |
| IT-CAT-04 | Instantiate is pure | — |
| IT-CAT-05 | Provenance and unbound slots | — (template reference field rejected: IT-CODEC-12) |
| IT-CAT-06 | Invalid template at startup | — |
| IT-CAT-07 | Authorisation | — (Connection create is admin-only: IT-PE-09, IT-PM-01) |
| IT-CAT-08 | Data-driven extension | — |

### 2.11 WebhookVerifier (C17 Inbound Auth Proxy, 04 §4.2.11; formerly C11) — IT-WV

*Revised 2026-12-11 r7 (A-15, A-21):* only the current secret is verified (no `previous`); replay window and constant-time target withdrawn; *r7 third set:* the format is Standard Webhooks v1 (`00` §19.6 Q-50): headers `webhook-id`, `webhook-timestamp`, `webhook-signature`; HMAC-SHA256 over `<id>.<timestamp>.<body>` keyed with the base64-decoded secret after `whsec_`; `v1,<base64>` entries, space-separated. No timestamp tolerance and no `webhook-id` dedupe (A-15…A-21, A-40). Per-Endpoint signature settings are withdrawn. *r7 fourth answer (`00` §19.7 Q-58):* GitHub's `X-Hub-Signature-256: sha256=<hex HMAC-SHA256 of the raw body>`, keyed with the secret string exactly as stored, is accepted as well; a valid signature in either format authenticates (IT-WV-09/10).

*Revised 2026-12-10:* the interface moved unchanged in substance into the Inbound Auth Proxy
(package `pkg/inbound/webhook`). *Revised r2–r5:* `VerifyConfig` is built from a `webhook`
**Endpoint** as carried in the routing table (`endpoints[].webhook.signature`,
`deliveryIdHeader`); the secrets are `value`/`previous` of the Endpoint Credential's Secret
`adc-cred-<cred>`; the verifier is the `webhook` implementation of `EndpointAuthenticator`
(IT-EAUTH-03). The `header-token` method is withdrawn (a static token is the `bearer-token`
Endpoint type). *Revised r6:* `deliveryIdHeader` is no longer in the routing table (dedupe
withdrawn, `06` GAP-38; fallback only, D-Q-39); verification is the proxy's only
webhook-specific task.

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-WV-01 | Valid signature (*Revised 2026-12-11 r7 third set*) | T0 | Standard Webhooks vectors `test/fixtures/webhooks/standard/*` (body, `webhook-id`, `webhook-timestamp`, `webhook-signature`, secret `whsec_…`); a `webhook-signature` with two space-separated `v1,` entries of which one matches; a timestamp far in the past | OK for each (no timestamp tolerance, `00` §19.6 Q-50) | Verify Post; FR-172 |
| IT-WV-02 | Failure reasons (*Revised 2026-12-11 r7 third set*) | T0 | missing `webhook-signature`; missing `webhook-id` or `webhook-timestamp`; entry without `v1,` prefix; non-base64 signature; body mutated by 1 byte; `webhook-id` changed; secret without `whsec_` prefix in the table | `missing_signature` ×2; `bad_signature` for the rest; the table entry without `whsec_` is rejected at load (IT-RT-12) | Verify; FR-172 |
| IT-WV-03 | header-token | — | — | **Withdrawn (2026-12-10 r2–r5: `header-token` scheme withdrawn; a static token is a `bearer-token` Endpoint; re-homed to IT-EAUTH-02)** | — |
| IT-WV-04 | Replay window | — | — | **Withdrawn (2026-12-11 r7: not requested — replay window, A-21)** | — |
| IT-WV-05 | Constant-time, no early exit | — | — | **Withdrawn (2026-12-11 r7: not requested — constant-time target NFR-005 and rotation candidates, A-15)** | — |
| IT-WV-06 | Raw-body precondition (*Revised 2026-12-10 r6*) | T1 | proxy P1 path on a `webhook` Endpoint: JSON body with whitespace/unicode escapes, chunked transfer encoding | verification uses the exact received bytes (not re-encoded), read before anything else touches the body; the same bytes are forwarded (IT-PROXY-55). *("incl. the ModeClassifier peek": Withdrawn (2026-12-10 r6: no classification in the proxy).)* | Verify Pre; 04 §3.17 steps 3–5 |
| IT-WV-07 | Fuzz + goroutine safety | T0 (fuzz, `-race`) | random headers/bodies | no panic, no race; never OK without a valid MAC | Verify concurrency |
| IT-WV-08 | VerifyConfig from the Endpoint (new r2–r5) | — | — | **Withdrawn (2026-12-11 r7 third set: per-Endpoint signature settings removed; one fixed format, Standard Webhooks v1, `00` §19.6 Q-50 — covered by IT-WV-01/02)** | — |
| IT-WV-09 | GitHub-format signature accepted (new r7, `00` §19.7 Q-58) | T0 + T1 | T0: GitHub vectors `test/fixtures/webhooks/github/*` (body, `X-Hub-Signature-256: sha256=<hex>` computed with the whole `whsec_…` test secret string as key, no Standard Webhooks headers); the same delivery additionally carrying an invalid `webhook-signature`. T1: `hook-sender github-valid` to `ep-hook` (P1) | T0: OK for each. T1: exactly one upstream request with the raw body unchanged, `X-Hub-Signature-256` and `webhook-signature` stripped | Verify Post; FR-172, FR-191; AC-ENDPOINT-37 |
| IT-WV-10 | GitHub-format signature rejected (new r7, `00` §19.7 Q-58) | T0 + T1 | T0: `X-Hub-Signature-256` with the HMAC keyed with a different secret; keyed with the base64-decoded part after `whsec_` instead of the stored string; body mutated by 1 byte; value without the `sha256=` prefix; non-hex value; header absent and no Standard Webhooks headers. T1: `hook-sender github-invalid` to `ep-hook` | T0: `missing_signature` for the absent header, `bad_signature` for the rest. T1: `401` with the same response as a failed Standard Webhooks delivery (IT-PROXY-01 family); nothing reaches `fake-a2a` | Verify; FR-172; AC-ENDPOINT-37 |
| IT-WV-11 | Bitbucket Cloud signature accepted (new 2026-12-16, adc-eye.1; *renumbered 2026-12-17, adc-eye.5.2: was added as a second IT-WV-10*) | T0 | `X-Hub-Signature: sha256=<hex HMAC-SHA256(secret, body)>` valid / other secret / body changed / not hex; a `sha1=` value alone; GitHub's `-256` header with a legacy `sha1=` `X-Hub-Signature` | valid → OK; changed → `bad_signature`; `sha1=` alone → `missing_signature` (ignored); GitHub with the legacy header → OK. Bitbucket not tested live. Test: `pkg/inbound/webhook/hmac_test.go` `TestVerifyBitbucket` | FR-172; `docs/owner-review/2026-12-14-orch/adc-eye.1.md` item 8 |

### 2.12 AuditLogger (C14, 04 §4.2.12) — IT-AUD — Withdrawn r7

**All rows withdrawn (2026-12-11 r7: not requested — separate audit log, FR-160/FR-161).**

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-AUD-01 | Redaction precondition enforced | — | — | **Withdrawn (2026-12-11 r7: not requested — separate audit log, FR-160/FR-161)** | — |
| IT-AUD-02 | Schema (*Revised 2026-12-10*) | — | — | **Withdrawn (2026-12-11 r7: not requested — separate audit log, FR-160/FR-161)** | — |
| IT-AUD-03 | Write failure | — | — | **Withdrawn (2026-12-11 r7: not requested — separate audit log, FR-160/FR-161)** | — |
| IT-AUD-04 | Concurrency | — | — | **Withdrawn (2026-12-11 r7: not requested — separate audit log, FR-160/FR-161)** | — |
| IT-AUD-05 | Deadline | — | — | **Withdrawn (2026-12-11 r7: not requested — separate audit log, FR-160/FR-161)** | — |
| IT-AUD-06 | Credential and Endpoint details (new; *Revised 2026-12-10 r6*) | — | — | **Withdrawn (2026-12-11 r7: not requested — separate audit log, FR-160/FR-161)** | — |

### 2.13 InvocationService (C9, former 04 §4.2.13) — IT-INV — Withdrawn

All rows **Withdrawn (2026-12-10: C9 withdrawn — the console does not invoke agents and keeps no
invocation history or invocation ids, `00` §13.6; E20–E24 and E32 withdrawn)**.

| ID | Former purpose | Now covered by |
|---|---|---|
| IT-INV-01 | Not-ready precondition | — (no console invocation; readiness shown via E37, IT-API-22) |
| IT-INV-02 | Unknown target | IT-PROXY-24 (unknown Runtime Agent → 404 at the proxy) |
| IT-INV-03 | Sync postconditions | IT-PROXY-17 |
| IT-INV-04 | Concurrency limit | IT-PROXY-26 (agentgateway limit on the inbound route) |
| IT-INV-05 | ID integrity and visibility | — (no invocation ids) |
| IT-INV-06 | HandlePush authentication | — (no push callbacks to the console; GAP-11 is a caller concern) |
| IT-INV-07 | Push payload not trusted | — |
| IT-INV-08 | Polling fallback | IT-PROXY-19 (caller polls `GetTask` through the proxy) |
| IT-INV-09 | Cancel | — (caller concern) |
| IT-INV-10 | Stream relay cancel semantics | — (no relay) |
| IT-INV-11 | Sync timeout | — (caller concern) |
| IT-INV-12 | Idempotent async submit | — |
| IT-INV-13 | List visibility | — (no history) |
| IT-INV-14 | Stateless across replicas | — |

### 2.14 Inbound Auth Proxy configuration and plug-ins (C17, 04 §4.2.14; new 2026-12-10; *revised r2–r5, r6*)

*Revised 2026-12-11 r7 (A-40):* the proxy-side fallback (D-Q-39) is withdrawn — IT-MODE, IT-WCONV and IT-PROXY-52…54 are withdrawn, not conditional. The routing table and the proxy configuration reach the cluster through the GitOps repo (`00` §19.5).

Package `pkg/inbound`. The routing table (06 §6.5) is the only contract between the console (C7
writes) and the proxy (C17 loads); both sides use the same Go types, so a shared golden
(`test/fixtures/inbound/routes-*.yaml`, written by IT-RA-17) is decoded here. Request processing
order (04 §3.17): 1 split path → 2 Endpoint enabled on side → 3 body limit → 4a authenticate per
type → 4b subscription route → 5 mode enforcement → 6 webhook dedupe/convert → 7 forward → 8
webhook `202`. *Revised 2026-12-10 r6 (`00` §18.3; 04 §3.17, §4.2.14):* the proxy authenticates
only — steps 1 → 2 → 3 (≤ 1 MiB, every type; *withdrawn r7 third set*) → 4a → 4b → 5 forward verbatim (header stripping,
identity JWT). Steps "mode enforcement", "dedupe/convert" and "`202`" moved to agentgateway
(IT-IPG, IT-IGW); `ModeClassifier` and `WebhookConverter` are withdrawn from the proxy and
tested only as **Conditional (D-Q-39)** fallback (§2.14.5, §2.14.6; *withdrawn r7, A-40*). The routing table carries
`sides.<side>.instance` and `maxBodyBytes`, no `modes`, and per webhook Endpoint only
`signature`, `maxBodyBytes`, `forwardHeaders`. *r7 third set (`00` §19.6):* `maxBodyBytes` and
per-Endpoint `signature` settings are withdrawn; a webhook entry carries only `forwardHeaders`.

#### 2.14.1 RouteTable load and lookup — IT-RT

*Revised 2026-12-10 r2–r5:* format of 06 §6.5 (`version`, `hash`, `sides`, `upstream`,
`identity`, `endpoints[]`, `routes[]`); `schemaVersion`, `generation`, `agents[]`, `webhooks[]`
and the agent/webhook path prefixes are withdrawn. *Revised r6 (06 §6.5, 04 §4.2.14):*
`sides.<side>.{basePath, port, instance}`, top-level `maxBodyBytes` (≤ 1 MiB); `endpoints[].modes`
and `webhook.{deliveryIdHeader, payload}` withdrawn; `webhook.forwardHeaders` added
(IT-RT-12…14).

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-RT-01 | Round trip with the adapter's output (*Revised 2026-12-10 r2–r5*) | T1 | decode the IT-RA-17 golden with the proxy loader | identical `RouteTable` value; every `EndpointEntry.Webhook` builds the `VerifyConfig` of IT-WV-08; `hash` recomputed by the loader equals the stored `hash` | RouteTable; 04 §4.2.14; 06 §6.5 |
| IT-RT-02 | Unsupported or broken table (*Revised 2026-12-10 r2–r5*) | T1 | `version: 2`; invalid YAML; duplicate Endpoint name; duplicate (endpoint, runtimeAgent) route; route naming an Endpoint absent from `endpoints[]`; `hash` mismatch | previous table keeps serving; error log + metric `adc_inbound_routes_load_errors_total`; proxy becomes not-ready **only** if no table was ever loaded | RouteTable load errors; D-Q-26 |
| IT-RT-03 | Atomic swap | T1 (`-race`) | 200 concurrent lookups while tables h1 → h2 → h3 are applied | every lookup sees exactly one table (never a mix of Endpoint entries and routes); no race | RouteTable load concurrency |
| IT-RT-04 | Secrets before swap (*Revised 2026-12-10 r2–r5*) | T1 | table h2 references Secret `adc-cred-new` (new `bearer-token` Endpoint) not yet cached; Secret arrives 3 s later | h1 serves until the Secret is cached, then h2 is applied; P5 `/status` reports `hash` and per-Endpoint hashes of the applied table; behaviour when the Secret never arrives: parameterised by I-48 (proposed: apply after a bounded wait; that Endpoint answers 503, IT-PROXY-48) | RouteTable load Pre/Post; P4, P5 |
| IT-RT-05 | Hash reporting (*Revised 2026-12-10 r2–r5*; was "Monotonic generation") | — | — | **Withdrawn (2026-12-11 r7: not requested — proxy hash reporting for console status; A-28 rejected, `00` §19.5)** | — |
| IT-RT-06 | No secret material | T0 | canary scan of every table produced in IT-RA-17/IT-PROXY runs | only Secret names, never values | 04 §4.2.14; NFR-001 |
| IT-RT-07 | Path splitting and lookup semantics (*Revised 2026-12-10 r2–r5*) | T0 | targets on each side listener: `<basePath>/<e>/<a>`, `…/<a>/`, `…/<a>/x/%2F?b=2&a=1`, `<basePath>/<e>` (one segment), `<basePath>/`, case variants of `<e>` and `<a>`, URL-encoded `/` inside `<e>` or `<a>`, `<a>` prefix of another Runtime Agent (`a-b` vs `a-b-2`), `<e>` prefix of another Endpoint (`ep-bearer` vs `ep-bearer-2`), base path of the other side | exact segment match only; case-sensitive; an encoded `/` is not decoded into a separator; fewer than two segments → not an agent address (404); `<rest>` and raw query returned byte for byte; a request on side S with the other side's base path → no match (404) | 04 §3.17 step 1; 06 §6.4; FR-187 |
| IT-RT-08 | Fuzz (*Revised 2026-12-10 r2–r5*) | T0 (fuzz) | `FuzzRouteTable`, `FuzzSplitPath` | no panic; invalid input never replaces a valid table; split never changes the bytes of `<rest>`/query | RouteTable load |
| IT-RT-09 | Different base paths per side (new r2–r5) | T0 | `sides: {internal: {basePath: /int}, external: {basePath: /ext/v1}}`; requests `/int/ep-bearer/<a>` on the internal and external listener; `/ext/v1/ep-bearer/<a>` on both | each base path matches only on its own side's listener; upstream path `/ep-bearer/<a>` (base path stripped) in both cases | 06 §6.1, §6.5; D-Q-25 withdrawn |
| IT-RT-10 | Disabled and side-restricted Endpoints (new r2–r5) | T0 | table without `ep-off` (disabled); `ep-bearer-2` with `sides: [internal]` | lookups for `ep-off` on any side and for `ep-bearer-2` on the external side → "not an Endpoint" (same result as unknown) | 04 §3.17 step 2; FR-174, FR-179 |
| IT-RT-11 | Routes equal subscriptions (property, new r2–r5) | T0 | `rapid`: random Endpoints (enabled/disabled, sides), Workers with `endpointRefs` and Models; build the table with the C6 builder | `routes` = {(e, w-m) : e ∈ endpointRefs(w), e enabled, m ∈ modelRefs(w), Agent exists}; no other pair (no fan-out); sorted; deterministic hash | DM-INV-38; FR-178; `00` §15.1 |
| IT-RT-12 | Table fields (new r6) (*Revised 2026-12-11 r7 third set*) | T1 | decode the golden (`routes-r7.yaml`); variants: an entry carrying `maxBodyBytes`, `signature`, `modes` or `webhook.payload` / `deliveryIdHeader`; `forwardHeaders` containing `Authorization`, `webhook-signature` or `X-Hub-Signature-256`; a webhook secret without `whsec_` | golden decodes (`sides.<side>.instance`, webhook entries with `forwardHeaders` only); every variant rejected as a broken table (IT-RT-02 behaviour: previous table keeps serving, metric +1) | RouteTable; 04 §4.2.14; 06 §6.5; DM-INV-42 |
| IT-RT-13 | Instance loads only its sides (new r6) | T1 | the same table loaded by an instance configured as `adc-inbound` (both sides), `adc-inbound-internal` (internal) and `adc-inbound-external` (external); `sides.internal.instance` naming a different instance than the loader | `adc-inbound`: all entries; `-internal`: only Endpoints with `internal` in `sides` and only the internal listener; `-external`: likewise for external; a side not assigned to the loading instance is ignored (no listener); P5 per-Endpoint hashes only for loaded Endpoints | 04 §3.17 instances; 06 §6.1, §6.5; FR-188 |
| IT-RT-14 | Table contains only what authentication needs (new r6) | T0 | reflection / schema over `RouteTable` and the IT-RA-17 golden | fields limited to 04 §4.2.14 (no A2A method names, no mode, no preamble, no `includeHeaders` message lines, no upstream rewrite path); static check that the proxy has no code path reading withdrawn fields | 04 §4.2.14; `00` §18.3 |

#### 2.14.2 CallerAuthenticator — IT-CAUTH — Withdrawn

All rows **Withdrawn (2026-12-10 r2–r5: the listener-based `CallerAuthenticator` (internal
caller header, external deny-all) is replaced by `EndpointAuthenticator` — callers are
authenticated by Endpoint type on both sides, `00` §14.1, §14.6; D-Q-20/D-Q-21 withdrawn)**.

| ID | Former purpose | Now covered by |
|---|---|---|
| IT-CAUTH-01 | internalHeader | — (caller header withdrawn) |
| IT-CAUTH-02 | Header value hygiene | IT-EAUTH-04 (Authorization header hygiene) |
| IT-CAUTH-03 | denyAll on the external listener | — (external calls served per Endpoint type: IT-PROXY-37/40/42) |
| IT-CAUTH-04 | Unknown listener | IT-PROXY-37 (side listeners) |
| IT-CAUTH-05 | Goroutine safety and latency | IT-EAUTH-06 |
| IT-CAUTH-06 | Plug-in seam | IT-EAUTH-07 |

#### 2.14.3 IdentityForwarder — IT-IDF

*Revised 2026-12-10 r2–r5:* principal `endpoint:<e>` for every caller of an Endpoint (GAP-36);
header `inbound.proxy.identityHeader`, key `inbound.proxy.identityJwt.signingKey`.

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-IDF-01 | Strip client identity (*Revised 2026-12-10 r2–r5*) | T1 | outgoing request for each Endpoint type with `Authorization` (bearer token, mixed case, duplicates), the webhook signature header, `X-User-Id`, `Cookie`, a forged JWT in the identity header and the former `X-ADC-Caller` header | all removed (for every type — `open` and `webhook` included, proposed, I-51); exactly one identity header carrying the proxy JWT; the bearer token and the signature never reach upstream (canary in `fake-a2a` records) | Forward Post; 04 §3.17 step 7; 06 §6.4; T-10; 08 I-29 |
| IT-IDF-02 | JWT claims and signature (*Revised 2026-12-10 r2–r5*) (*Revised 2026-12-11 r7*) *(2026-12-12 G1, SP-05)* | T1 | `Forward(out, "ep-bearer")`, `Forward(out, "ep-hook")` | Expected *(from SP-05)*: exactly one header `Authorization: Bearer <jwt>`; payload `sub == "endpoint:ep-bearer"` / `"endpoint:ep-hook"` (non-empty string), `iss ==` the proxy's constant issuer, numeric `exp` within `identityJwt.ttl`; `iss` is not `https://idp.ate-system.svc` and there is no `actor.ate.dev` claim. Signature: HS256 with `identityJwt.signingKey` and `iss == "adc-inbound-proxy"` (`09` A-49, `00` §26.1 item 1; kagent does not check the signature). | Forward; GAP-18; SP-05 |
| IT-IDF-03 | Missing signing key | T1 | key Secret absent | `Forward` error → request answered 503, nothing forwarded | Forward errors |
| IT-IDF-04 | Key rotation | — | — | **Withdrawn (2026-12-11 r7: not requested — signing-key rotation)** | — |
| IT-IDF-05 | Other headers preserved and set (*Revised 2026-12-10 r6*) | T1 | `traceparent`, `baggage`, `A2A-Version`, `Content-Type`, `Accept`; original `Host` and scheme | preserved; `Host` = the `adc-ingress` upstream; baggage gains only `adc.*` keys (`adc.endpoint`, `adc.worker`, `adc.model`, `adc.runtime_agent`); `X-ADC-Endpoint-Type` set. *(`X-Forwarded-Host` / `X-Forwarded-Proto` for agent-card URLs: Withdrawn (2026-12-10 r6: card not routed in the MVP, D-Q-42; `inbound.proxy.trustForwardedHeaders` withdrawn).)* | 04 §3.17 step 5, §8.1 |
| IT-IDF-06 | Goroutine safety | T1 (`-race`) | 10 000 parallel forwards for different Endpoints | no race; no identity cross-over (each JWT `sub` matches its request's Endpoint) | Forward concurrency |

#### 2.14.4 EndpointAuthenticator — IT-EAUTH (new 2026-12-10 r2–r5)

Implementations under test: `open`, `bearer-token`, `webhook` (delegating to `WebhookVerifier`),
registered by `Type()`. Preconditions per 04 §4.2.14 (Endpoint known and enabled on the side,
body read within the limit).

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-EAUTH-01 | `open` | T1 | any request with and without `Authorization` | `OK=true`; no Secret read | Authenticate; FR-172 |
| IT-EAUTH-02 | `bearer-token` (← IT-WV-03) | T1 | Secret `value=T1`; `Authorization: Bearer T1`; `bearer T1` (scheme case); `Bearer  T1` (double space); `Bearer T1x`; `Basic …`; missing header; empty token | OK; OK (scheme case-insensitive, RFC 6750); `bad_token`; `bad_token`; `missing_credentials`; `missing_credentials`; `missing_credentials` (no detail leaves the proxy: 401 problem only) | Authenticate; FR-172 |
| IT-EAUTH-03 | `webhook` delegates to WebhookVerifier | T1 | valid / tampered / missing signature, previous secret during and after overlap | `OK` mirrors `Verify` (`bad_signature`, `missing_credentials`); `UsedPrevious` surfaced to metrics | Authenticate; §4.2.11 |
| IT-EAUTH-04 | Header hygiene (← IT-CAUTH-02) | T1 | two `Authorization` headers; token with CR/LF, NUL, 8 KiB length, non-ASCII | `missing_credentials` / `bad_token`; no panic; nothing logged except the reason | Authenticate Pre; T-18 |
| IT-EAUTH-05 | Constant time and both candidates | — | — | **Withdrawn (2026-12-11 r7: not requested — constant-time target and two rotation candidates, A-15)** | — |
| IT-EAUTH-06 | Secret unavailable, concurrency (← IT-CAUTH-05) | T1 (`-race`) | Secret `adc-cred-<cred>` missing from the cache; 10 000 parallel calls on mixed types | `secret_unavailable` → 503 (not 401); no race; p99 < 1 ms | Authenticate errors/concurrency |
| IT-EAUTH-07 | Plug-in seam (← IT-CAUTH-06) | — | — | **Withdrawn (2026-12-11 r7: not requested — authenticator plug-in seam)** | — |
| IT-EAUTH-08 | Fuzz | T0 (fuzz) | `FuzzBearerAuth` over random headers and Secrets | no panic; never OK unless the token equals `value` or `previous` | Authenticate |

#### 2.14.5 ModeClassifier — IT-MODE — Withdrawn (r6 from the MVP; r7 also as fallback, A-40)

All rows **Withdrawn (2026-12-10 r6: the Inbound Auth Proxy does authentication only, `00`
§18.3; `ModeClassifier` is withdrawn from the proxy, 04 §4.2.14; mode enforcement is the
generated agentgateway policy `<a>-ep-<e>-webhook` — re-homed to IT-IPG-02/03 (goldens) and
IT-IGW-02/03/08 (T3 traffic))**. The rows are kept, revised to A2A 1.0 names only (`00` §18.9;
the v0.3 equivalence of 04 I-26 is withdrawn), as **Conditional (D-Q-39)** tests of the
proxy-side fallback (`06` I-06-26): they run only if D-Q-39 selects the fallback, and their
expected results must then equal the agentgateway behaviour of IT-IGW-03 (an A2A 1.0 JSON-RPC
body on a `webhook` Endpoint — including `SendMessage` with `returnImmediately` — is refused,
`06` I-06-27).

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-MODE-01 | `open` / `bearer-token`: no parsing — **Conditional (D-Q-39)** | — | — | **Withdrawn (2026-12-11 r7: not requested — proxy-side fallback D-Q-39; A-40: no fallback design)** | — |
| IT-MODE-02 | `webhook`: A2A async form refused — **Conditional (D-Q-39)** (*Revised 2026-12-10 r6*) | — | — | **Withdrawn (2026-12-11 r7: not requested — proxy-side fallback D-Q-39; A-40: no fallback design)** | — |
| IT-MODE-03 | `webhook`: sync, streaming and task operations refused — **Conditional (D-Q-39)** (*Revised 2026-12-10 r6*) | — | — | **Withdrawn (2026-12-11 r7: not requested — proxy-side fallback D-Q-39; A-40: no fallback design)** | — |
| IT-MODE-04 | `webhook`: other bodies are deliveries — **Conditional (D-Q-39)** | — | — | **Withdrawn (2026-12-11 r7: not requested — proxy-side fallback D-Q-39; A-40: no fallback design)** | — |
| IT-MODE-05 | `webhook`: non-POST — **Conditional (D-Q-39)** | — | — | **Withdrawn (2026-12-11 r7: not requested — proxy-side fallback D-Q-39; A-40: no fallback design)** | — |
| IT-MODE-06 | Peek only, bounded cost — **Conditional (D-Q-39)** | — | — | **Withdrawn (2026-12-11 r7: not requested — proxy-side fallback D-Q-39; A-40: no fallback design)** | — |
| IT-MODE-07 | Fuzz — **Conditional (D-Q-39)** | — | — | **Withdrawn (2026-12-11 r7: not requested — proxy-side fallback D-Q-39; A-40: no fallback design)** | — |

#### 2.14.6 WebhookConverter — IT-WCONV — Withdrawn (r6 from the MVP; r7 also as fallback, A-40)

All rows **Withdrawn (2026-12-10 r6: the webhook → A2A 1.0 `SendMessage` conversion is the
generated agentgateway policy, `00` §18.3, 04 §4.2.16 — re-homed to IT-IPG-02/04 (goldens, CEL
literal escaping) and IT-IGW-04/05 (T3 traffic))**. Kept as **Conditional (D-Q-39)** tests of
the proxy-side fallback; when they run, their message shape must equal the agentgateway output
of IT-IPG-02 (same preamble / header-line / raw-body layout, `ROLE_USER`,
`configuration.returnImmediately: true`, `A2A-Version: 1.0`).

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-WCONV-01 | Request shape — **Conditional (D-Q-39)** | — | — | **Withdrawn (2026-12-11 r7: not requested — proxy-side fallback D-Q-39; A-40: no fallback design)** | — |
| IT-WCONV-02 | Missing and repeated headers — **Conditional (D-Q-39)** | — | — | **Withdrawn (2026-12-11 r7: not requested — proxy-side fallback D-Q-39; A-40: no fallback design)** | — |
| IT-WCONV-03 | Non-text bodies — **Conditional (D-Q-39)** | — | — | **Withdrawn (2026-12-11 r7: not requested — proxy-side fallback D-Q-39; A-40: no fallback design)** | — |
| IT-WCONV-04 | No authentication material in the message — **Conditional (D-Q-39)** | — | — | **Withdrawn (2026-12-11 r7: not requested — proxy-side fallback D-Q-39; A-40: no fallback design)** | — |
| IT-WCONV-05 | Determinism and fuzz — **Conditional (D-Q-39)** | — | — | **Withdrawn (2026-12-11 r7: not requested — proxy-side fallback D-Q-39; A-40: no fallback design)** | — |

### 2.15 EndpointResolver (C18, 04 §4.2.15; new 2026-12-10; *rewritten r2–r5*) — IT-EP

*Revised 2026-12-11 r7:* card URLs withdrawn (A-39); unset base URL: `00` §19.6 Q-51 (IT-EP-04).

*Revised 2026-12-10 r2–r5:* URL `<inbound.<side>.baseUrl>/<endpoint>/<worker>-<model>` per enabled
side; the agent URL `<base>/<worker>-<model>`, `AgentPathPrefix` and `WebhookURL` are withdrawn.

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-EP-01 | Constructor validation (*Revised 2026-12-10 r2–r5*) | T0 | internal base empty; relative URL; `ftp://`; query; fragment; trailing `/`; external empty | empty internal → startup error naming `inbound.internal.baseUrl`; invalid values → error naming the side key; trailing `/` normalised; external empty accepted (`SideConfigured(external)=false`) | New; FR-141, FR-144 |
| IT-EP-02 | Decided examples (*Revised 2026-12-10 r6*) | T0 | base `https://api.example.com`, Endpoint `github`, Worker `review`, Models `alpha` and `beta` | `https://api.example.com/github/review-alpha` and `https://api.example.com/github/review-beta`; `CardURL == ""` while `Capabilities.AgentCardRouted=false` (kagent MVP). *(Card URL `…/review-alpha/.well-known/agent-card.json`: Withdrawn (2026-12-10 r6: card not routed in the MVP, D-Q-42; produced again only when `AgentCardRouted=true`, IT-EP-11).)* | URLs; `00` §14.1, §15.3; FR-175; AC-INVOKE-14 (cause) |
| IT-EP-03 | Separator and base-path handling (*Revised 2026-12-10 r2–r5*) | T0 | bases with trailing slash, with port, with nested path `/adc/agents` | exactly one `/` between base, Endpoint and Runtime Agent id; port and path preserved | URLs Post |
| IT-EP-04 | Unset external base (*Revised 2026-12-10 r2–r5*) (*Revised 2026-12-11 r7 third set*) | T0 | external `""`; resolver input: Endpoint with `internal` only | `URLs` returns internal URLs only; E2 reports the external side as not configured so the form greys out the `external` checkbox (IT-UI-16; `00` §19.6 Q-51) | URLs; UC-18; FR-174; AC-INVOKE-23 (cause) |
| IT-EP-05 | Webhook URL | — | — | **Withdrawn (2026-12-10 r2–r5: no separate webhook URL form; a `webhook` Endpoint uses the Endpoint URL — re-homed to IT-EP-09)** | — |
| IT-EP-06 | Base path per side (*Revised 2026-12-10 r2–r5*; was "AgentPathPrefix") | T0 | bases `https://a.test/int` (internal), `https://b.test/ext/v1` (external), `https://c.test` | `BasePath` = `/int`, `/ext/v1`, `""` — equal to `routes.yaml` `sides.<side>.basePath` and to the ingress match prefix of IT-RAG-39 | BasePath; 06 §6.1, §6.2 |
| IT-EP-07 | Property (*Revised 2026-12-10 r2–r5*) | T0 | `rapid` over valid names, types, side sets and bases | every URL parses; path ends with `/<e>/<w>-<m>`; one URL per enabled configured side; pure | URLs |
| IT-EP-08 | API parity (*Revised 2026-12-11 r7*) | T1 | compute URLs for the baseline through E37 and E44 | identical strings (shared library; golden `test/fixtures/endpoints/baseline.json`) | FR-078, FR-175 |
| IT-EP-09 | `webhook` Endpoint URLs (new r2–r5; ← IT-EP-05; *Revised 2026-12-10 r6*) | T0 | `URLs("ep-hook", "webhook", [internal, external], "at-hook", "stub-a")` | two URLs, `CardURL == ""` (card and other non-POST requests are answered `405` by the agentgateway webhook policy, 06 I-06-29, IT-IGW-08) | URLs; 06 §6.6 |
| IT-EP-10 | Disabled Endpoint and side bases (*Revised 2026-12-11 r7*) | T0 | sides `[]`; `EndpointBaseURL(internal, "github")` | `URLs` empty; `https://agents.int.adc.test/github` | URLs; EndpointBaseURL; FR-174 |
| IT-EP-11 | Card URLs follow `AgentCardRouted` (new r6) | — | — | **Withdrawn (2026-12-11 r7: not requested — agent card, A-39)** | — |
| IT-EP-12 | Serving proxy instance per side (new r6) | T0 | `inbound.proxy.instances` = one `adc-inbound` (both sides) / two (`adc-inbound-internal`, `adc-inbound-external`) | resolver reports per side the serving instance, its Service and port (`adc-inbound:8080`/`:8081`; `adc-inbound-internal:8080`, `adc-inbound-external:8081`) — the values used by EndpointSync (IT-RAG-52) and the routing table `sides.<side>.instance` | 04 §3.18 (r6), §3.17 instances; FR-188 |

### 2.16 InboundPolicyGenerator (C7, 04 §4.2.16; new 2026-12-10 r6) — IT-IPG

*Revised 2026-12-11 r7 (`00` §19.1 item 2):* the rewrite policy depends on V-30 (SP-36) and the webhook policy on V-32 (SP-35); those goldens are blocked until the spikes report. Determinism, preconditions and the A2A 1.0 rule stay active. *(2026-12-12 G1: SP-35 and SP-36 reported; the goldens are unblocked with the corrected shapes of `06` §6.3–§6.4.)*

Package `pkg/runtime/kagent/inbound`, file `policy.go` (pure; was package `inboundpolicy` until 2026-12-16, adc-eye.19). Re-homes the agentgateway side of the
former IT-MODE / IT-WCONV / IT-PROXY-07/44/45 rows: the generator renders, per Runtime Agent,
`AgentgatewayPolicy <a>-inbound-rewrite` (`open` / `bearer-token` rules; *2026-12-12 G1, SP-35:* not webhook rules) and `<a>-ep-<e>-webhook` (webhook rules)
with the shapes of 06 §6.3–§6.4. Goldens: `test/fixtures/runtime/kagent/inbound-policy/*.yaml`
(G-INB-REWRITE, G-INB-WEBHOOK, §4), shared with IT-RAG-47/48. Real agentgateway behaviour of
the generated objects: IT-IGW (T3) and spikes SP-35 / SP-36.

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-IPG-01 | Rewrite policy golden (*Revised 2026-12-11 r7*) *(2026-12-12 G1, SP-36)* | T0 | `RuleInput`s of `at-beta-stub-a` for `ep-open` and `ep-bearer` (`RewritePath` `/agents/adc-runtime/at-beta-stub-a`) | Expected *(from SP-36)*: one `<a>-inbound-rewrite` with `targetRefs` `ep-ep-bearer`, `ep-ep-open` (sorted) and `set: [{name: ":path", value: "'/agents/adc-runtime/at-beta-stub-a'"}]`, the value equal to each rule's `replaceFullPath`. (What kagent receives: SP-31 / V-24, IT-IGW-02.) | Generate; 04 §4.2.16; 06 §6.3; V-30 |
| IT-IPG-02 | Webhook policy golden (*Revised 2026-12-11 r7*) *(2026-12-12 G1, SP-35)* | T0 | `RuleInput` for `ep-hook` with `Webhook{Preamble: "PR event", IncludeHeaders: [X-GitHub-Event, X-GitHub-Delivery]}` | Expected *(from SP-35; golden = `06` §6.4 shape, spike file `13-policies-guarded.yaml`)*: one `<a>-ep-ep-hook-webhook` targeting `ep-ep-hook` with `buffer.request.maxBytes: 16Mi` (`09` A-51, `00` §26.4); conditional `directResponse` `405` (`Allow: "'POST'"`, `Content-Type: "'application/json'"`, body `{"error":"methodNotAllowed"}`); transformation under `request.method == 'POST'` setting `:path` `'/agents/adc-runtime/<a>'`, `Content-Type`, `A2A-Version: '1.0'` and the body `toJson({... "method": "SendMessage", "params": {"configuration": {"returnImmediately": true}, "message": {"messageId": uuid(), "role": "ROLE_USER", "parts": [{"text": "PR event" + "\n\n" + "X-GitHub-Event: " + default(request.headers.join()["x-github-event"], "") + ...}]}}})`; response `:status` / body via `coalesce(json(response.body).result.task.id, '')` → `202 {"taskId"}` else pass-through. | Generate; 04 §4.2.16; 06 §6.4; GAP-38, V-32; FR-180, FR-186 |
| IT-IPG-03 | Policy set per Endpoint type (*Revised 2026-12-11 r7*) *(2026-12-12 G1, SP-35)* | T0 | rules of one Runtime Agent: `open`, `bearer-token`, two `webhook` Endpoints; then the same agent with only `open` | Expected *(from SP-35)*: `open` and `bearer-token` rules are `targetRefs` of `<a>-inbound-rewrite`; each `webhook` rule has exactly one `<a>-ep-<e>-webhook` and is **not** a target of the rewrite policy (one transformation per rule); with only `open`: one rewrite policy with one entry, no webhook policy. | Generate Post; 06 §6.4 table |
| IT-IPG-04 | CEL literal escaping — no injection (property + fuzz) (*Revised 2026-12-11 r7*) *(2026-12-12 G1, SP-35)* | T0 (`rapid`, fuzz) | preambles and header names/values containing `'`, `"`, `\`, `\n`, `}`, `' + request.headers['authorization'] + '`, `${…}`, Unicode, 4 KiB text; `FuzzGeneratePolicy` | Expected *(from SP-35)*: preamble and header **names** appear only inside CEL string literals (escaped), never as expression text; header **values** are never in the expression (read at run time via `request.headers.join()`); evaluating the rendered expression with a CEL evaluator yields the preamble text byte for byte (e.g. `PR "event" \ 'x'` + newline + `line2`); no input changes the expression's structure; invalid inputs → `*ValidationError`. | Generate ("escaped CEL string literals"); 04 §4.2.16; T-28 |
| IT-IPG-05 | Determinism, purity, concurrency | T0/T1 (`-race`) | same rules permuted; 1 000 calls; 64 goroutines | byte-identical output (sorted `targetRefs`, stable key order); no I/O; no race; p99 < 1 ms | Generate idempotency/concurrency/timeout |
| IT-IPG-06 | Preconditions and errors | T0 | empty `RewritePath`; `webhook` rule without `Webhook`; preamble with invalid UTF-8; `IncludeHeaders` with an invalid header token; adapter test double without the capability | `*ValidationError` (first three, naming the field); `*ValidationError` (header); `*UnsupportedError`; nothing generated | Generate Pre/errors |
| IT-IPG-07 | A2A 1.0 only in generated content | T0 | grep and decode of every generated object and golden | method `SendMessage`, `configuration.returnImmediately`, `ROLE_USER`, header `A2A-Version: 1.0`; none of `message/send`, `message/stream`, `tasks/get`, `tasks/cancel`, `blocking`, `role: "user"`, `kind: "text"` | `00` §18.9; 06 I-06-28 |
| IT-IPG-08 | Generated objects pass the agentgateway schema (*Revised 2026-12-11 r7*) *(2026-12-12 G1, SP-35)* | T2 | apply the goldens of IT-IPG-01…03 to envtest with the agentgateway CRDs (pinned version) | Expected *(from SP-35 / SP-36, agentgateway v1.8.1 CRDs)*: all goldens admitted by the CRD schema (incl. `transformation.conditional`, `directResponse.conditional`, `buffer.request.maxBytes`, `:path` in `set`). | 06 §6.3–§6.4; SP-35 |

### 2.17 ModelCatalog (C2, C6, 04 §4.2.17; new 2026-12-10 r6) — IT-MCAT

*Revised 2026-12-11 r7 (`00` §19.4):* the catalog is Helm `models.providers.<provider>` with `models` and `fields[]` (`name`, `type`, `values`, `default`); effort lists and `EffortValues` are withdrawn. The inputs paragraph below is superseded by the fixture `models.providers` of 08 §4.1.

Package `pkg/models`. Inputs: the fixture models list of 08 §4.1 (`anthropic stub-1` — no
effort choices; `openai stub-o1` — `none`, `minimal`, `low`, `medium`, `high`, `xhigh`;
`openai stub-o2` — none; `anthropic claude-haiku-5-5`, `claude-sonnet-5-5`, `claude-fable-5-2`)
and the kagent adapter's `Capabilities` (`EffortValues`: `anthropic` → `default`; `openai` →
`default`, `none`, `minimal`, `low`, `medium`, `high`, `xhigh`; `Providers`: `anthropic`,
`openai`). The same contract suite runs against the fake catalog used by API tests.
*Revised 2026-12-12 r9 (`00` §21.7, §21.8):* the MVP catalog configures `anthropic` only; every
`openai` case below is **post-MVP** and the MVP replaces it as stated in the row.

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-MCAT-01 | List of models and field definitions (*Revised 2026-12-11 r7*) | T0 | fixture `models.providers` (08 §4.1) | `List()` returns per provider the configured `models` in Helm order and the `fields[]` definitions (`name`, `type`, `values`, `default`) exactly as configured; a field removed from the values is not listed | List; 05 §3.2.1; FR-056; `00` §19.4 |
| IT-MCAT-02 | Check table (*Revised 2026-12-11 r7*; *revised 2026-12-12 r9, `00` §21.8:* MVP replaces the two `openai` cases with (`anthropic`, listed model, `{cacheTTL: "1h"}`) → nil and (`anthropic`, listed model, `{cacheTTL: "2h"}`) → `FieldNotAvailable`, and adds (`openai`, `stub-o1`, `{}`) → `ModelNotAvailable` (provider not configured); the `openai` cases as written are post-MVP) | T0 | (`anthropic`, listed model, `{maxTokens: 1024}`); (`openai`, listed model, `{reasoningEffort: high}`); (`anthropic`, unlisted model); (`openai`, listed model, `{reasoningEffort: turbo}`); (`anthropic`, listed model, `{reasoningEffort: high}`) (field of another provider); (`anthropic`, listed model, `{maxTokens: "x"}`); a field removed from the configuration | nil; nil; `ModelNotAvailable` (`spec.modelId`); `FieldNotAvailable` (`spec.fields.reasoningEffort`); `FieldNotAvailable`; `FieldNotAvailable` (type); `FieldNotAvailable` | Check; DM-INV-41 |
| IT-MCAT-03 | DefaultEffort | — | — | **Withdrawn (2026-12-11 r7: not requested — default effort; effort is no console concept, `00` §19.4)** | — |
| IT-MCAT-04 | Start-up validation (*Revised 2026-12-11 r7*) | T0 | `models.providers` with: a provider other than the three (*r9, `00` §21.7, §21.8:* in the MVP also `bedrock` or `openai`); a field without `type`; an enum field without `values`; a `default` not matching the type | each fails naming the Helm key; the console does not start | NewModelCatalog; DM-INV-41; FR-056 |
| IT-MCAT-05 | Purity and concurrency (*Revised 2026-12-11 r7*) | T1 (`-race`) | 64 goroutines × 10 000 `Check`/`List` | no race; `List` returns copies (mutating the result does not change later results) *r7:* the catalog lists models and field definitions. | List / Check concurrency |
| IT-MCAT-06 | Capabilities match the kagent CRD (*Revised 2026-12-11 r7*) | T2 | read the `ModelConfig` CRD schema (envtest, pinned kagent) | *(Written 2026-12-14 G1, SP-34; was "Blocked on SP-34".)* for each entry of `models.providers.anthropic.fields[]` and `models.commonFields` the CRD (`v1alpha3`) has `spec.anthropic.<name>` / `spec.<name>` (`.` = nesting) with the mapped type — `integer` → integer, `decimal` → string, `boolean` → boolean, `enum` → string with the same `enum` values, `json` → object of strings; chart defaults equal CRD defaults (`promptCaching` false, `cacheTTL` `5m`, `stream` true, `tls.disableVerify` false); the CRD's `spec.anthropic` has no property besides `baseUrl` that the chart lacks. Which fields the chart ships was open for `temperature` / `topP` / `topK` and `tls.disableVerify` (`09` A-68, A-69); the check runs over whatever is shipped. *(2026-12-14, owner B2, `00` §26.2 item 2: those four are not shipped; the "no property the chart lacks" check excludes `baseUrl`, `temperature`, `topP`, `topK` and `tls.disableVerify`.)* | 06 §3.2; FR-056; SP-34 |
| IT-MCAT-07 | Field types and enum values (new r7) | T0 | each field type of `05` §3.2.1 (`integer`, `decimal`, `boolean`, `string`, enum, `json`) with valid and invalid values | valid values accepted; invalid → `FieldNotAvailable`; `decimal` rendered as string, `json` as object (IT-RAG-54) | Check; DM-INV-41; 06 §3.2 |

---

## 3. Component integration suites

### 3.1 Console API ↔ PolicyEngine (and the mutation pipeline)

#### 3.1.1 Permission matrix, table-driven — IT-PM

**Harness (T1):** real `adc-console` HTTP handler (C2 + C3 + C4 + C5 + C13 + C14 + C18; C12 withdrawn) with
`mock-oidc` sessions for `alice`/`bob`, `git-http` remote seeded with
`test/fixtures/console/baseline/` (the 08 §4 fixture set as ConfigMap envelopes, incl. the
Endpoints `ep-open`, `ep-hook`, `ep-bearer`, `ep-bearer-2`, `ep-off`, `ep-locked`, `ep-user`,
`ep-user-rel`, `ep-pinned`), fake CredentialStore that passes the IT-SW contract suite (*r7:* no
status fakes, `00` §19.5).

**Generator:** `test/fixtures/policy/matrix.yaml` is a machine-readable copy of spec §5
(*Revised 2026-12-10 r2–r5:* 57 rows, 55 active — the Worker rows "invoke" and "set harness
override" are withdrawn; the Endpoint kind rows (create, read, update, enable/disable, delete,
connect, relate-edit, change flags) and the Worker rows "subscribe to an Endpoint" and
"unsubscribe from an Endpoint" are added; Credential "connect" includes Endpoints). The generator
expands every row × {admin, user} × {flag unset, flag set} (skipping "—" cells) into an HTTP
scenario using the action → request mapping below; additional dimensions are added where FR-019
needs them (container editable vs not). Expected outcome: `Y` → 2xx and exactly one commit (none
for reads); `N` → 403 with the reason code of the governing flag (`adminOnlyKind` for admin-only
kinds, `flagsAdminOnly` for "change flags", `adminEdit` for setting or displaying a value), **no
commit** (*r7:* no audit event, no denial metric). A coverage assertion fails the suite if any
active matrix row produces no scenario (AC-PERM-29 relies on this at system level).

*Revised 2026-12-10 r6 (`00` §18.6, ADR-011; 04 §4.2.2):* the expected outcome of every
"create" row and the flags a user must create with are derived from the **configured** per-kind
defaults (`KindDefaults`, Helm `defaults.<kind>`), not from a fixed kind list. The generator runs
three times: with the shipped chart defaults (`values-t1.yaml`), with variant **K**
(`values-t1-k.yaml`: Endpoint and Credential default adminEdit unset, Endpoint sides on create
`internal` and `external`) and with variant **K2** (`values-t1-k2.yaml`: Model, Connection,
GitRepository default adminEdit unset; Worker and Prompt default adminEdit set) — 08 §4.1. A
matrix cell "admin-only kind" is evaluated as "configured `adminEdit` default set". No Endpoint
special case exists (IT-PE-30).

| Matrix action | Request used | Fixture objects (flag variant) |
|---|---|---|
| create (*Revised 2026-12-10 r6*) | E4 `POST /api/v1/{kind}` (E39 for Endpoints) with the **configured** per-kind default flags (`defaults.<kind>.permissions`) | new `it-<kind>-<n>` |
| read | E3 list + E5 get (E40/E41 for Endpoints) | every baseline object |
| update | E6 `PUT` changing `description` (E42 for Endpoints) | `<kind>-open` (flag unset) / `<kind>-locked` (adminEdit); Endpoints `ep-user` / `ep-bearer` |
| enable / disable (Endpoint, new r2–r5) | E42 setting `internal: false` / `true` | `ep-user` / `ep-bearer` |
| delete (*revised 2026-12-12 round 8, `00` §20.3*) | E8 (E43 for Endpoints) on an object contained nowhere that itself holds no relationship (credential slots as `secretRef` or empty; no Worker list entries), so only the matrix flag decides (FR-037) | `<kind>-open-unref` / `<kind>-locked-unref`; Endpoints `it-ep-unref-user` / `it-ep-unref-locked` |
| connect (add as contained) | E6 on an editable container (Worker; Model/Connection/GitRepository/Endpoint for Credential) adding the target | `stub-open`/`stub-locked`, `p-base`/`p-restricted`, `echo-userconn`/`echo-b-ro`, `gh-test-open`/`gh-test-restricted`, `dev-managed`/`restricted-token`; Endpoints `ep-open`/`ep-locked` |
| change contained lists (*Revised 2026-12-10 r2–r5*) | E6/E42 on the **container** removing or changing attributes of a contained entry; *(rewritten 2026-12-12 r8, `00` §20.1, §20.17)* flag = that entry's adminRelate (adding and re-ordering are governed by adminEdit / adminConnect only) | Worker `at-beta` / `at-rel-src` (incl. `endpointRefs`); Model `stub-open` / `stub-open-rel`; Connection `echo-userconn` / `echo-userconn-rel`; GitRepository `gh-test-open` / `gh-test-rel`; Endpoint `ep-user` / `ep-user-rel` (`credentialRef`) |
| subscribe / unsubscribe (Worker, new r2–r5) | E6 Worker adding / removing an `endpointRefs` entry | add: Worker `at-beta`/`at-rel-src` × Endpoint `ep-open`/`ep-locked` (FR-019: both must allow); remove: `at-beta`/`at-rel-src` removing `ep-locked` (Endpoint flags never block removal) |
| invoke | — | **Withdrawn (2026-12-10: console does not invoke, `00` §13.6)** — no scenario generated; IT-PM-04 asserts `allowedActions` has no `invoke` |
| view endpoint URLs | E37 `GET /api/v1/workers/{name}/endpoints`, E44 `GET /api/v1/endpoints/{name}/urls` | `at-beta` / `at-locked`; `ep-bearer` / `ep-locked` (always `Y` for both roles) |
| set harness override | — | **Withdrawn (2026-12-10 r2–r5: no harness override in the MVP, `00` §14.5; FR-077)** — no scenario generated; IT-PM-10 withdrawn |
| change flags | E11 and E6 with changed `flags` | any (incl. Endpoints) |
| view secret value | E16 | `dev-managed` / `echo-a-token` (managed and existing variants); `ep-dev-token` / `ep-bearer-token` |
| update / rotate value | E13, E15 | `dev-managed` / `echo-a-token` (managed and existing variants); `ep-dev-token` / `ep-bearer-token` |

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-PM-01 | Full matrix through the API (*Revised 2026-12-10 r6*) (*Revised 2026-12-11 r7*) | T1 | generator above (≈ 290 scenarios per defaults variant, parallel subtests) with the shipped defaults, variant K and variant K2 | every cell as in spec §5 (55 active rows) with "admin-only kind" = configured adminEdit default; contained object's adminRelate never consulted; coverage assertion passes for each variant | PolicyEngine.AuthorizeChange/AuthorizeAction; FR-010…FR-023, FR-177; spec §5; `00` §18.6 |
| IT-PM-02 | Composite checks (FR-019) (*Revised 2026-12-10 r2–r5*) | T1 | user edits Worker that is adminEdit (adds open Model); user edits `at-rel-src` (every relationship locked) adding `stub-locked` and removing `p-base`; user binds `dev-managed` into an adminEdit Connection; user subscribes `at-rel-src` to `ep-locked` | 403 `adminEdit`; 403 with `adminConnect` (Model/stub-locked) and `adminRelate` (Worker/at-rel-src, chain `p-base`) — *r8:* adding is not an `adminRelate` violation; 403 `adminEdit`; 403 `adminConnect` (Endpoint/ep-locked) only (*r8, `00` §20.1, §20.2*) | FR-019, FR-177; AC-PERM-19; AC-ENDPOINT-20 (cause) |
| IT-PM-03 | All violations returned (*Revised 2026-12-10*) | T1 | crafted request of 04 §5.8 | 403 with 4 `violations` (reason, resource, association, `flagOn`) sorted as IT-PE-03; problem `traceId` present | FR-023; 04 §4.3.3 |
| IT-PM-04 | `allowedActions` matches outcomes (*Revised 2026-12-11 r7*) | T1 | for every matrix scenario, GET the resource as the same principal before acting | `allowedActions.update/delete/changeFlags/changeContainedLists/displayValue/writeValue` (and for Endpoints `enableDisable`) and `protectedAssociations` predict the API outcome exactly | AllowedActions; FR-005, FR-016, UI-3…UI-6 |
| IT-PM-05 | Flag change effective immediately | T1 | `alice` E11 sets `adminConnect` on `stub-open`; `bob` immediately adds it to a Worker (same replica, no `X-ADC-Min-Commit`) | 403 `adminConnect`; E11 response `affectedWorkers` = count of current containers; existing containment unchanged | E11; FR-015, UC-11 |
| IT-PM-06 | Race: flag set between load and save (*Revised 2026-12-11 r7*) | T1 | `bob` loads the Worker form at commit H; `alice` sets (a) `adminConnect` on `stub-open`, (b) `adminRelate` on the Worker's reference to `stub-b` (*r8, `00` §20.1*); `bob` saves adding `stub-open` and removing `stub-b` | (a) 403 `adminConnect`; (b) 403 `adminRelate` — permissions are evaluated against the tree being merged into; nothing merged | UC-7 7a/7b; AC-PERM-13; `00` §19.5 A-31 |
| IT-PM-07 | adminConnect on Worker has no effect | T1 | set adminConnect on a Worker; user edits it | allowed | FR-015, Q-3 |
| IT-PM-08 | Precedence of 401/CSRF/403/422 (*Revised 2026-12-11 r7*) | T1 | unauthenticated; cookie without CSRF; user with invalid body attaching a locked Model | 401; 403 `csrf`; validation and authorisation both evaluated: response 422 if invalid regardless of authz (no information about flags leaked to invalid requests) — order fixed in OpenAPI and asserted *r7:* CSRF part dropped (authentication design outside this effort). | 04 C2 pipeline steps 1–6 |
| IT-PM-09 | Credential value endpoints (*Revised 2026-12-11 r7*) | T1 | E12, E13, E16 × {alice, bob} × {`dev-managed` (adminEdit cleared), `echo-a-token` (adminEdit), `ep-dev-token` (bearer-token, adminEdit cleared), `ep-bearer-token` (adminEdit)} | per spec §5: set (also of a value from Generate, which runs in the browser) and display allowed exactly when the principal may set the value (FR-016); `bob` on adminEdit Credentials → 403 `adminEdit` for all | FR-016, FR-043, FR-044; DM-INV-08, DM-INV-09 |
| IT-PM-10 | Harness override through the API | — | — | **Withdrawn (2026-12-10 r2–r5: no harness override in the MVP, `00` §14.5; FR-077, DM-INV-27 and AC-WORKER-16 withdrawn; a `harnessProfile` field is rejected as unknown — IT-CODEC-12, IT-API-02)** | — |
| IT-PM-11 | Endpoint URLs visible to everyone (*Revised 2026-12-11 r7*) | T1 | E37 as `bob` and `alice` on `at-locked` (adminEdit), `at-rel-src`, a Worker with zero Models and a Worker without subscriptions; E44 on `ep-locked` and `ep-off` | 200 for both roles; same body; zero-Model Worker → empty `runtimeAgents`; no subscriptions → no URLs; `ep-off` → no URLs (disabled) | E37, E44; FR-078, FR-175; spec §5 |
| IT-PM-12 | Endpoint is admin-only under the shipped defaults (new r2–r5; *Revised 2026-12-10 r6*) | T1 | shipped defaults: `bob` E39 (open, webhook, bearer-token — Credentials pre-created with E4); `alice` E39 each type; `bob` E11 on `ep-user` | 403 `adminOnlyKind` (no commit) because `defaults.endpoint.permissions.adminEdit` is set — not because the kind is Endpoint (variant K: IT-PM-15); 201 ×3; 403 `flagsAdminOnly`. *("no generated value": Withdrawn (2026-12-10 r6: no inline Credential creation, `00` §18.7).)* | E39, E11; FR-012; DM-INV-07, DM-INV-33; AC-ENDPOINT-05 (cause) |
| IT-PM-13 | Endpoint updates by users (new r2–r5) | T1 | `bob` on `ep-user` (adminEdit cleared): change description, disable (`internal: false`), re-enable, change `credentialRef` to `ep-dev-token`; same on `ep-user-rel` (credential relationship locked, *r8*); same on `ep-bearer` (adminEdit) | `ep-user`: all 200; `ep-user-rel`: description/enable 200, `credentialRef` 403 `adminRelate`; `ep-bearer`: all 403 `adminEdit` | E42; FR-011, FR-017, FR-174; AC-ENDPOINT-05/07/22 (cause) |
| IT-PM-14 | Subscription governed by Worker + Endpoint flags (new r2–r5) | T1 | `bob`: `at-beta` += `ep-open` (200); `at-beta` += `ep-locked` (403 `adminConnect`); `alice` adds `ep-locked` to `at-beta`; `bob` removes it (200); `bob` on `at-rel-src` removes `ep-bearer` (403 `adminRelate`, the subscription is locked); *(r8)* `bob` on `at-rel-src` adds `ep-open` (200); `ep-pinned` (adminEdit set, credential relationship locked) subscribed by `bob` | as listed; the Endpoint's adminEdit and its credential lock are never consulted for subscribing or unsubscribing (`ep-pinned` subscribe 200); E37 reflects the new list after commit | FR-177, FR-019; `00` §14.6; AS-11; AC-ENDPOINT-20/21 (cause) |
| IT-PM-15 | Modified defaults let users create Endpoints and Credentials (new r6) | T1 (variant K) | `bob` E4 Credential `it-k-token` (`bearer-token`, flags omitted); `bob` E39 `bearer-token` Endpoint `it-k-ep` referencing it, flags and sides omitted; `bob` E39 with `adminEdit: true`; `bob` E4 Model; `bob` subscribes `at-beta` to `it-k-ep`; E2 as `bob` | 201 with flags = configured defaults (adminEdit unset) written explicitly into `spec.yaml`; 201 with `internal: true`, `external: true` written explicitly; 403 `flagsAdminOnly` (DM-INV-10); 403 `adminOnlyKind` (Model default unchanged); 200; E2 `kindDefaults.endpoint.permissions.adminEdit=false`; every other rule (adminRelate on `it-k-ep`'s Credential reference, adminConnect on subscribing) applies unchanged | FR-011, FR-012, FR-145; `00` §18.6; DM-INV-07, DM-INV-10; AC-PERM-32 (cause) |
| IT-PM-16 | Inverted defaults for the other kinds (new r6) | T1 (variant K2) | `bob` creates Worker, Prompt, Model, Connection, GitRepository with flags omitted | Worker, Prompt → 403 `adminOnlyKind`; Model, Connection, GitRepository → 201 with the configured flags; `alice` creates a Worker with `adminEdit: false` → 201 (admin may choose other values) | FR-011, FR-012; `00` §18.6; AC-PERM-32 (cause) |

#### 3.1.2 Mutation pipeline and REST conventions — IT-API

*Revised 2026-12-11 r7:* conflict handling is the A-31 git merge only (IT-API-53); duplicate names rejected (IT-API-50); credential slots (IT-API-46/47); Model rules (IT-API-48/49, IT-API-40); value set/Generate/display and delete (IT-API-51/52). Idempotency-Key, rate limit, read-your-writes, pagination, audit, existing-entry, pinned-version, overwrite-guard and rotation rows withdrawn. *r7 third set (`00` §19.6):* an object in use cannot be deleted (IT-API-35, IT-API-54); renaming (IT-API-55); clean-merge re-validation (IT-API-56).

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-API-01 | Typed error → problem mapping (*Revised 2026-12-11 r7*) | T1 | handler test injecting each typed error of 04 §4.1 | HTTP status and `code` exactly per table, incl. the A-31 merge-conflict error (conflict, change commit, target commit), `ModelNotAvailable` / `FieldNotAvailable` (422) and `*UnavailableError{secretStore}` → 503; withdrawn error types (`*NotReadyError`, `*ExternallyManagedError`, `*RuntimeRejectedError`, `*ValueReadOnlyError`, `*AuditWriteError`, `*CSRFError`) have no mapping; body valid `application/problem+json`; `detail` sanitised | 04 §4.1, §4.3.3 |
| IT-API-02 | Strict decoding | T1 | unknown field; `flags` and `spec.permissions` both present and different | 422; conflicting flags → 422 (04 §4.3.1) | 04 §4.3.1 |
| IT-API-03 | Preconditions | — | — | **Withdrawn (2026-12-11 r7: not requested — If-Match / ETag preconditions; A-31: git merge only (IT-API-53), `00` §19.5)** | — |
| IT-API-04 | Name immutability | — | — | **Withdrawn (2026-12-11 r7: not requested — name immutability, FR-032; renaming allowed, `00` §19.6 Q-47: IT-API-55)** | — |
| IT-API-05 | Idempotency-Key | — | — | **Withdrawn (2026-12-11 r7: not requested — Idempotency-Key)** | — |
| IT-API-06 | Read-your-writes header | — | — | **Withdrawn (2026-12-11 r7: not requested — read-your-writes header)** | — |
| IT-API-07 | Mutation rate limit | — | — | **Withdrawn (2026-12-11 r7: not requested — mutation rate limit)** | — |
| IT-API-08 | OpenAPI conformance (*restated 2026-12-16, `00` §34 item 1*) | T1 | every T1 test response validated by middleware | zero schema violations; no schema exposes a kagent object (field names naming `kagent`, `agentgateway`, `ModelConfig`, `EgressPolicy`, `AgentTemplate`, …); kagent's terms session and task are allowed (adopted, NFR-010) | NFR-010; AC-NEUT-02 (component cause) |
| IT-API-09 | Pagination across snapshot change | — | — | **Withdrawn (2026-12-11 r7: not requested — pagination consistency across snapshots)** | — |
| IT-API-10 | Display hygiene (*Revised 2026-12-11 r7*) | T1 | E16 display as a permitted principal | value only in that response body (`Cache-Control: no-store`); never in list/get responses, logs or traces (canary scan) | FR-016, FR-041; DM-INV-09 |
| IT-API-11 | Value ETag independence | — | — | **Withdrawn (2026-12-11 r7: not requested — value ETag / overwrite protection, A-36)** | — |
| IT-API-12 | Delete referenced | — | — | **Withdrawn (2026-12-11 r7: not requested — delete blocking on references, FR-031 (deleting an object in use: `00` §19.6 Q-46, IT-API-35/54))** | — |
| IT-API-13 | Credential create with value — ordering and compensation (*Revised 2026-12-11 r7*) | T1 | (a) normal; (b) `git-http` rejects the push | (a) `CredentialStore.Put` before the commit, manifest `valueVersion: 1`; (b) 503 `gitUnavailable`, `CredentialStore.Delete` called, no `adc-push-<cred>` left | E4 credentials; UC-2 5a |
| IT-API-14 | PushSecret slow (*Revised 2026-12-11 r7*) | T1 | remote store; fake CredentialStore reports `StoreSynced=false` after 30 s | ~~Blocked on SP-24 (GAP-29, V-1, V-23)~~ *(written 2026-12-12 G1, SP-24:)* E4 / E13 answer as soon as the value Secret is written and the commit merged; no wait, nothing about the push in the response (`StoreSynced` is withdrawn r7; the console does not observe the PushSecret, A-28). A push that fails surfaces only on the PushSecret (`Ready=False`, `Errored`) and ESO retries by itself (IT-FI-09) | 04 C5 failure modes |
| IT-API-15 | Connection with generated webhook secret | — | — | **Withdrawn (2026-12-10 r2–r5: webhooks belong to Endpoints, not Connections; no Webhook IDs — re-homed to IT-API-30, itself withdrawn r6: Endpoint Credentials are created as Credentials, E4/E14)** | — |
| IT-API-16 | Zero Models and zero subscriptions (*Revised 2026-12-11 r7*) | T1 | create Worker with `modelRefs: []`; create Worker with Models and `endpointRefs: []` | both 201; no confirmation flag required; E37 returns no URLs in both cases (the zero-Model warning is UI-only, IT-UI-05) | FR-073, FR-177; E4, E37 |
| IT-API-17 | Validation rules on save (*Revised 2026-12-11 r7*; *revised 2026-12-12 round 8*) | T1 | FR-093 overlapping rules with different Credentials on one Worker; duplicate `endpointRefs` entry; `endpointRefs` naming a missing Endpoint; Runtime Agent id not a valid DNS label. *r8 (`00` §20.4, §20.5), E6/E7 Connection:* origin `http://echo-a.test`; two origins with the same name / the same URL; a rule path `/items/`; a rule with no methods or a duplicate method; two rules with the same `id`; an origin with `rules: []`; a rule submitted **without** `id`, then the stored object updated (rule path changed) with the id echoed back; *(2026-12-16, `00` §31, during the expand/contract transition)* a Connection with both the legacy `spec.credential` and an `origins[].credential`; a Connection with credentials on some origins only | 422 with the matching `fieldErrors` code each (name duplicates: IT-API-50). *(2026-12-16:)* both shapes → 422 naming `spec.credential`; credentials on some origins → 201. *r8:* 422 for the `http://` origin, duplicate origin name / URL, trailing `/`, empty or duplicate methods, duplicate rule ids, each message naming the origin and the rule position (not an id); `rules: []` → 201; the rule without `id` → 201 with a console-assigned id (DNS label) in the committed spec, unchanged by the later update; the id never appears in any `fieldErrors` message | FR-030, FR-093, FR-177, FR-090, FR-092, FR-205, FR-206; DM-INV-02, DM-INV-17, DM-INV-38 |
| IT-API-18 | Error hygiene | T1 | runtime error message with canary; Kubernetes error with Secret data in message | problem `detail` truncated, scrubbed, no canary | NFR-001; 04 §4.3.3 |
| IT-API-19 | Audit for every mutation | — | — | **Withdrawn (2026-12-11 r7: not requested — audit, FR-160/FR-161)** | — |
| IT-API-20 | Write value of an existing entry (new) | — | — | **Withdrawn (2026-12-11 r7: not requested — existing entries, pinned versions and overwrite guard, `00` §19.2, A-36)** | — |
| IT-API-21 | Display through the CredentialStore (*Revised 2026-12-11 r7*) | T1 | E16 on a Credential with a stored value; on one without; Kubernetes API unavailable | 200 with the value; 404; 503 `secretStoreUnavailable` (no partial value) | E16; FR-016, FR-046 |
| IT-API-22 | E37 Endpoint URLs of a Worker (*Revised 2026-12-11 r7*) | T1 | Helm internal + external bases set; Worker `review` with Models `alpha`, `beta`, subscribed to `ep-bearer` (both sides), `ep-hook` (both sides), `ep-off` (disabled) | one entry per (Runtime Agent, subscribed Endpoint): `endpoint`, `type`, per enabled side `url`, served modes with the A2A 1.0 request form per mode; `ep-off` listed as disabled without URL; URLs equal C18 output; no readiness, status or card URL | E37; FR-078, FR-175, FR-186; UC-18 |
| IT-API-23 | E38 platform harness absent (*was "read-only"*) | T1 | GET `/api/v1/runtime/platform` | *Revised 2026-12-16 (`00` §34 item 1, adc-dqr.6.2: E38 withdrawn):* 404; E2 `/api/v1/config` has no harness field | NFR-010; AC-NEUT-02 |
| IT-API-24 | Withdrawn routes absent (*Revised 2026-12-10 r2–r5*) | T1 | requests to E20–E27, E31, E32 paths (`/api/v1/workers/{w}/invocations…`, `/webhooks/{c}/{id}`, `/api/v1/connectors…`, `/internal/a2a/push/{t}`) on the console listener; fetch `/api/openapi.json` | 404 for every path (no 405, no redirect); none of these paths, the `Invocation*` or `Connector*` schemas appear in OpenAPI; no invocation, A2A, receiver or catalog package linked into the console binary (`go list -deps` check) | `00` §13.6, §14.4; ADR-006; AC-INVOKE-12 (cause) |
| IT-API-25 | E2 config (*Revised 2026-12-11 r7*) (*revised 2026-12-16, adc-dqr.6.2: no `harness.name`*) | T1 | GET `/api/v1/config`; shipped defaults and variant K | body has `inbound.{internalBaseUrl, externalBaseUrl}`, `limits` (Prompt 65 536 B, inbound payload 1 048 576 B), `providers`, `requestForms` (A2A 1.0 names), `kindDefaults` (= Helm `defaults.<kind>`; variant K reflected); no secret, no runtime kind name, no harness | E2; FR-078, FR-141, FR-145; `00` §18.6, §18.8 |
| IT-API-26 | Overwrite guard for existing entries (new) | — | — | **Withdrawn (2026-12-11 r7: not requested — existing entries, pinned versions and overwrite guard, `00` §19.2, A-36)** | — |
| IT-API-27 | Pinned version read-only (new) | — | — | **Withdrawn (2026-12-11 r7: not requested — existing entries, pinned versions and overwrite guard, `00` §19.2, A-36)** | — |
| IT-API-28 | Existing entries cannot be generated (new) | — | — | **Withdrawn (2026-12-11 r7: not requested — existing entries, pinned versions and overwrite guard, `00` §19.2, A-36)** | — |
| IT-API-29 | Credential source change (new) | — | — | **Withdrawn (2026-12-11 r7: not requested — Credential source change (`managed` / `existing`), `00` §19.2)** | — |
| IT-API-30 | E39 create with `generateCredential` (new r2–r5; ← IT-API-15) | — | — | **Withdrawn (2026-12-10 r6: no inline Credential creation in the MVP, `00` §18.7, FR-047; 04 I-31 — E39/E42 `generateCredential`, its DTO and the two-file commit withdrawn; Credential generation is tested on the Credential: IT-API-28, IT-SW-09/23; absence of the field: IT-API-44)** | — |
| IT-API-31 | E39 validation (new r2–r5) (*Revised 2026-12-11 r7*) | T1 | names `GitHub`, `git_hub`, `-gh`, 64 chars, existing name, `healthz`, `metrics`; `webhook`/`bearer-token` without Credential; `open` with Credential; unknown type; missing Credential; Credential of the wrong type; `invocationMode` field | 422 with field codes (`DM-INV-33`, `CredentialTypeMismatch` DM-INV-34, reserved name DM-INV-39, unknown field DM-INV-36); 409 `alreadyExists` for the existing name; nothing committed; a 63-character name accepted. *(r7 third set)* `external: true` with the external base unset → 422 (`00` §19.6 Q-51, IT-EDGE-04); a Credential shared with another Endpoint or a Model is accepted (Q-54). | E39; FR-030, FR-171, FR-173; AC-ENDPOINT-04 (cause) |
| IT-API-32 | E39 defaults (new r2–r5; *Revised 2026-12-10 r6*) | T1 | create with flags and sides omitted under the shipped defaults and under variant K; `open` + `external: true` without and with `confirmExternalOpen` | shipped: `internal: true`, `external: false`, `adminEdit` set; variant K: `internal: true`, `external: true`, `adminEdit` unset — in both cases taken from `defaults.endpoint` and written **explicitly** into `spec.yaml` (accepted 2026-12-10 r6, A-11); `open` + external without confirmation → 422 `confirmationRequired` (A-11 (f)); with confirmation 201 + warning | E39; FR-145, FR-174; `00` §18.6; AC-ENDPOINT-29 (cause) |
| IT-API-33 | E40 list and E41 read (*Revised 2026-12-11 r7*) | T1 | baseline Endpoints | E40: type, served modes, sides, enabled flag, subscriber count (from the repo), sorted; E41: spec, URLs per enabled side, subscribers; no status fields; no secret value; 404 for unknown | E40, E41; UI-2, UI-22; `00` §19.5 |
| IT-API-34 | E42 update, disable and re-enable (new r2–r5; *Revised 2026-12-10 r6*) | T1 | `alice` on `ep-bearer` (subscribed by `at-beta`): description; `internal: false, external: false`; back to `internal: true`; type `bearer-token` → `webhook` without and with a matching `credentialRef` | one commit each; disabled Endpoint keeps its subscriptions and URLs are reported disabled (E37/E44); type change without matching Credential → 422 (DM-INV-34); with it → 200. *(Update with `generateCredential: true`: Withdrawn (2026-12-10 r6: `00` §18.7; the field is rejected, IT-API-44).)* | E42; FR-174, FR-176; UC-20; AC-ENDPOINT-07 (cause) |
| IT-API-35 | E43 delete (new r2–r5) (*Revised 2026-12-11 r7 third set*) (*Revised 2026-12-12 round 8, `00` §20.3*) | T1 | as admin: delete `ep-bearer` (subscribers, references Credential `ep-bearer-token`); unsubscribe all, delete again; switch its credential slot to a `secretRef`, delete again; delete a `webhook` Endpoint that uses a `secretRef` and has no subscribers | first: 409 `inUse` with `referrers` `at-alpha`, `at-beta`, `at-locked`, `at-rel-src` and `contains` `ep-bearer-token`, nothing committed; second: 409 `inUse` with `referrers` empty and `contains` `ep-bearer-token`; third: 204 with one commit; the `webhook` Endpoint is deleted and its Secret is untouched | E43; FR-037, FR-183, FR-200; DM-INV-44; AC-ENDPOINT-23 (cause) |
| IT-API-36 | E44 Endpoint URLs (*Revised 2026-12-11 r7*) | T1 | `ep-bearer` (both sides; subscribers `at-alpha`, `at-beta`); `ep-bearer-2` (internal only); `ep-off` | one entry per subscribed Runtime Agent × enabled side with `url`; `ep-bearer-2` → internal URLs only; `ep-off` → empty list + disabled marker; URLs equal E37 (IT-EP-08); no readiness or `routed` field | E44; FR-175; UI-22 |
| IT-API-37 | Worker `endpointRefs` (new r2–r5) | T1 | create/update Workers with `endpointRefs: [ep-bearer, ep-off]`; order change; duplicate; missing Endpoint; Endpoint being deleted (two concurrent requests) | stored order preserved; subscribing to a disabled Endpoint allowed (UC-21 2c); duplicate → 422; missing → 422 `referenceNotFound`; concurrent delete vs subscribe → exactly one succeeds (IT-OS-24) | E4, E6; FR-177; DM-INV-38; AS-11 |
| IT-API-38 | Credential referenced by an Endpoint (*Revised 2026-12-11 r7 third set*) | T1 | E6 bind `ep-bearer-token` into a Model; E42 point a second Endpoint at `ep-bearer-token`; E16 display `ep-bearer-token` as `alice`; E8 delete `ep-bearer-token` | 200 and 200 (no rejection, `00` §19.6 Q-54; DM-INV-35 withdrawn); 200 with the value; 409 `inUse` naming the referencing objects | E6, E8, E16, E42; FR-037, FR-173; DM-INV-44; FR-016 |
| IT-API-39 | Endpoint Credential rotation (new r2–r5) | — | — | **Withdrawn (2026-12-11 r7: not requested — Endpoint Credential rotation overlap, A-15)** | — |
| IT-API-40 | Model validated against the configured providers (*Revised 2026-12-11 r7*) | T1 | fixture `models.providers` (08 §4.1); E4/E6 on `models` with the IT-MCAT-02 cases | 201 for valid cases; 422 `ModelNotAvailable` / `FieldNotAvailable` with field paths; nothing committed for 422s; same on E6 | E4, E6; DM-INV-41; FR-050, FR-056; `00` §19.4 |
| IT-API-41 | E45 available models and fields (*Revised 2026-12-11 r7*) | T1 | GET E45 as `bob` and `alice`; write verbs on the path | 200 for both roles with, per provider, the models and field definitions equal to `ModelCatalog.List` (IT-MCAT-01); write verbs 405; no commit | E45; FR-056, UI-19; `00` §19.4 |
| IT-API-42 | Webhook forwarded headers (*Revised 2026-12-11 r7*) | T1 | E39/E42 `webhook` Endpoint with `includeHeaders` containing `Authorization`, `Proxy-Authorization`, `Cookie`; separately `X-GitHub-Event` | 422 `AuthHeaderNotForwardable` for each authentication header (case-insensitive); `X-GitHub-Event` accepted; nothing committed for 422s. `webhook-signature` or `X-Hub-Signature-256` in `includeHeaders` → 422 as well (Q-50, Q-58). | E39, E42; DM-INV-42; A-05 |
| IT-API-43 | Prompt text limit 64 KiB (new r6) (*Revised 2026-12-11 r7*) | T1 | E4/E6 Prompt with text of 65 536 B and 65 537 B (multi-byte UTF-8 at the boundary); Worker inline chain item of 65 537 B; E9 preview of a chain whose rendered prompt is 262 145 B | 201 / 422 `PromptTooLarge` (`spec.text`); inline item 422 `PromptTooLarge` (`spec.chain[i].text`); preview 422 `RenderedPromptTooLarge`; limits counted in bytes and equal to E2 `limits` *r7:* inline-text and rendered caps dropped (A-26). | E4, E6, E9; DM-INV-20; FR-060; `00` §18.8 |
| IT-API-44 | `generateCredential` absent (new r6) | T1 | E39 and E42 bodies carrying `generateCredential: true`; OpenAPI document | 422 unknown field (strict decoding, IT-API-02), no commit, no `CredentialStore.Generate` or `Put` call; no `generateCredential` / `generatedCredential` in the OpenAPI schemas | E39, E42; `00` §18.7; FR-047; 04 I-31 |
| IT-API-45 | Other per-kind create defaults applied explicitly (*Revised 2026-12-11 r7*) (*Revised 2026-12-12 r8, `00` §20.9: the `gitrepository.cloneInstructions.directory` default is withdrawn; a values file containing it fails validation, IT-HELM-06*) | T1 | Helm `defaults` with Endpoint side flags; create objects with those fields omitted | each created `spec.yaml` contains the configured value explicitly; a later Helm change of `defaults` does not change existing objects | E4, E39; 05 §2.2.1; FR-145 |
| IT-API-46 | Credential slot: Credential XOR Secret (new r7) | T1 | Model, Connection origin credential (*2026-12-16, `00` §31:* `origins[].credential`, per origin; *r8, `00` §20.5:* was the one `spec.credential`), GitRepository binding, `webhook` and `bearer-token` Endpoint with: only `credentialRef`; only `secretRef{name,key}`; both; neither; `secretRef` without `key`; `open` Endpoint with either | first two 201; both / neither / missing key → 422 naming the slot; `open` with a credential → 422; nothing committed for 422s | E4, E6, E39, E42; FR-048; DM-INV-33, DM-INV-41; AC-CRED (cause) |
| IT-API-47 | `secretRef` is not checked (new r7) | T1 | `secretRef` naming a Secret that does not exist; one naming `adc-push-<cred>` of a console Credential | both saved (201); the console neither reads nor creates the Secret | FR-048; DM-INV-06; `00` §19.2 |
| IT-API-48 | Model requires API endpoint and credential (new r7) (*Revised 2026-12-12 round 8*) | T1 | E4 Model without `baseUrl`; without any credential; with both. *r8 (`00` §20.4):* E4/E6 Model with `baseUrl: http://api.example.com`; E39/E42 `webhook` Endpoint with `externalConfigUrl: http://hooks.example.com` | 422 for the first two (field paths `spec.baseUrl` / credential slot); 201 for the third. *r8:* both `http://` cases 422 `validation` with field paths `spec.baseUrl` / `spec.webhook.externalConfigUrl`; nothing committed; the same objects with `https://` are accepted | E4, E6, E39, E42; FR-050, FR-170; DM-INV-41; `00` §19.3 A-30, §20.4 |
| IT-API-49 | Empty Model fields are not stored (new r7) | T1 | E4 Model with `fields: {maxTokens: null, cacheTTL: "", promptCaching: true}` | committed manifest contains only `fields.promptCaching`; GET returns the same *(2026-12-14, owner B2, `00` §26.2 item 2: `topK` / `temperature` are no longer shipped; the example field is `promptCaching` / `maxTokens`.)* | E4; FR-050; DM-INV-41; `00` §19.4 |
| IT-API-50 | Duplicate names and Runtime Agent ids rejected (new r7) | T1 | create an object with an existing name per kind; Connection and GitRepository with the same name; Workers `a-b`+Model `c` and `a`+Model `b-c` | 409 / 422 as `04` §4.3.3 maps `alreadyExists` / `RuntimeAgentNameCollision`; nothing committed | E4, E6; FR-030, FR-072; DM-INV-04, DM-INV-05; `00` §19.3 A-22 |
| IT-API-51 | Deleting a Credential deletes its value (new r7) | T1 + T2 | delete a Credential with a stored value; a Model using a `secretRef` to Secret `ext-key` exists | commit deletes the Credential manifest; Secret `adc-push-<cred>` deleted; generated `adc-cred-<cred>` ExternalSecrets removed from the manifests; Secret `ext-key` untouched | E8; FR-045; DM-INV-24; `00` §19.2 |
| IT-API-52 | Set, Generate and display a value (new r7) | T1 | as a user permitted to set the value: E13 set typed value; E13 set a value produced by the browser-side Generate (*r7 third set:* E14 withdrawn, D-Q-43); E16 display; repeat as a user not permitted (adminEdit set, `bob`) | both sets succeed (one `write-value` commit each, no value in git); display returns the current value at any time; `bob` gets 403 for all; list/get never contain the value | E13, E16; FR-016, FR-043, FR-044; DM-INV-09 |
| IT-API-53 | Edit conflict error at the HTTP boundary (new r7, A-31) | T1 | IT-OS-25 conflict through E6 with the loaded commit hash | an error response naming the conflicting path(s), the change commit and the commit merged into (`04` §4.3.3 mapping); no other conflict check (no If-Match, no ETag) | E6; `00` §19.5 A-31; FR-034 |
| IT-API-54 | Objects in use cannot be deleted (new r7 third set) (*Revised 2026-12-12 round 8, `00` §20.3, §20.21*) | T1 | as `bob` (user) and again as `alice` (admin), on user-editable objects: delete, while referenced: a Prompt, Model, Connection, GitRepository (each used by a Worker); a Credential used by a Model, by a Connection and by an Endpoint. Delete, while **holding** a relationship: a Worker with one Prompt chain reference and no other entries; a Worker with only a Model; a Worker with only an Endpoint subscription; a Model, Connection and GitRepository each with a `credentialRef` and no referrer. A Worker with only inline prompt text and a Model with a `secretRef`. A user delete of an adminEdit object that also has relationships. Then remove the relationships and delete again | every relationship case: 409 `{code: inUse, contains, referrers}` with `referrers` = the referencing objects and `contains` = the held objects, by kind and name, for admin and user alike, nothing committed; inline-text Worker and `secretRef` Model: 204; adminEdit case as `bob`: 403 `adminEdit` (checked before the relationships); after removal: 204 | E8 and kind deletes; FR-037, FR-200; DM-INV-44; `00` §19.6 Q-46, §20.3 |
| IT-API-55 | Rename keeps relations (new r7 third set) | T1 + T2 | rename Model `stub-a` (used by `at-alpha`) to `stub-z` via E6; rename to an existing Model name; rename Endpoint `ep-open` | 200, one commit; the Model's ConfigMap name, label `console.adc.dev/id` and file path unchanged, label `console.adc.dev/name` changed; `at-alpha` still references it (same id); the regenerated Runtime Agent id is `at-alpha-stub-z` (old Runtime Agent removed from the generated manifests); duplicate name → 409/422 as IT-API-50; Endpoint URLs use the new name, the old URL → 404 (IT-PROXY) | E6; FR-036, FR-175; DM-INV-43; `00` §19.6 Q-47 |
| IT-API-56 | Validation after a clean merge (new r7 third set; Design default (r7, not a product-owner decision), D-Q-47) | T1 | IT-OS-25 setup where the change merges cleanly but the merged state violates a rule (another commit removed the Prompt the change references; another commit created an object with the same name) | 422 `mergeValidationFailed` naming the violated rule, the change commit and the target commit; nothing pushed; the clean case without violation is pushed | E6; FR-034; `04` §3.2 step 8 |
| IT-API-57 | GitRepository remote URL and credential scheme validation (new 2026-12-12 r8, `00` §20.4, §20.6, §20.8, §20.10, §20.12) | T1 | E4 create GitRepository with `url`: `https://github.com/acme/widgets` and `…/widgets.git` (valid); `http://github.com/acme/widgets`, `https://github.com`, `https://u:p@github.com/a/b`, `https://github.com/a/b?x=1`, `…/a/b#f`, `…/a/b/` (invalid); with `egress` or `cloneInstructions`; `auth` with `scheme: basic` without / with `username` (and `username: a:b`), `scheme: header` without `headerName`, `scheme: bearer` with `username`, `format` on `basic`, both `credentialRef` and `secretRef`; two GitRepositories `widgets-a`, `widgets-b` whose URLs both end in `/widgets` | valid → 201; each invalid case → 422 naming the field (`url`, `egress`, `cloneInstructions`, `auth.username`, `auth.headerName`, `auth.format`, `auth`); both `widgets-*` → 201 (names independent of the remote) | E4; FR-213, FR-216, FR-217; 05 DM-INV-19, DM-INV-45 |

### 3.2 API ↔ GitOpsWriter ↔ git server — IT-GIT

*Revised 2026-12-11 r7 (`00` §19.5):* the console commits console objects **and** the generated runtime manifests (IT-GIT-19); conflicts via git merge (IT-GIT-18); push hook, ArgoCD round trip, secret scan and branch-protection rows withdrawn.

Harness: T1 (`git-http`) for content assertions; T3 (Gitea + ArgoCD) where marked.

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-GIT-01 | One commit per change, path layout (*Revised 2026-12-10 r2–r5*) | T1 | create one object of each kind (seven kinds, incl. Endpoint) through the API | 7 commits; each touches exactly `console/<kind-plural>/<name>.yaml` (`console/endpoints/<name>.yaml` for Endpoints); each file is a ConfigMap envelope (IT-CODEC-01 golden shape: `metadata` name `<kind>.<name>`, labels, annotations, single `data.spec.yaml`) | FR-131; 05 §2.0, §8.1; AC-GITOPS-10 (cause) |
| IT-GIT-02 | Worker fan-out is one file (*Revised 2026-12-10*) | T1 | create Worker with 3 Models | one commit, one file; tree scan: every file under `console/` is `kind: ConfigMap` with label `console.adc.dev/managed: "true"`; no runtime kind and no `console.adc.dev/*` CRD kind anywhere | FR-071, FR-131; ADR-001; AC-GITOPS-15 (component cause) |
| IT-GIT-03 | Multi-object mutation (*Revised 2026-12-10 r6*) | T1 | E11 bulk flag change touching several objects (if offered), otherwise a test-only multi-object mutation through `ObjectStore.Mutate` (two Prompts) | one commit with 2 files; subject lists both refs (05 §8.3). *(E39 Endpoint + generated Credential: Withdrawn (2026-12-10 r6: no inline Credential creation, `00` §18.7).)* | 05 §8.3; Mutate |
| IT-GIT-04 | Value change commit (*Revised 2026-12-11 r7*) | T1 | E13 set value; Generate (browser) + save via E13 | one commit each (verb `write-value`, `Console-Action: write-value`); diff limited to `valueVersion` in `spec.yaml` and `change-id`; no value in git | UC-14 step 2; E13; 05 §8.3 |
| IT-GIT-05 | Flag commit | T1 | E11 | verb `set-flags`; body `flags: adminConnect false -> true`; `Console-Action: set-flags` (05 §8.3) | UC-11 step 3 |
| IT-GIT-06 | User identity trailer (*Revised 2026-12-11 r7*) | T1 | same change by `bob` and `alice` | subject `… by sub-bob`; trailers `Console-Actor`, `Console-Role`, `Console-Change-Id` (= manifest annotation), `Console-Trace-Id` (= response `X-Trace-Id`); author/committer bot *r7:* trailers per `05` §8.3 only (no `Console-Role`). | FR-004, FR-131; NFR-050 |
| IT-GIT-07 | No secret material — full-history scan (*Revised 2026-12-11 r7*) | T1 + T3 | run all IT-API, IT-PM, IT-ESO flows with canaries | canary scan of every blob in every commit and every commit message (raw, base64, base64url, hex, URL-encoded): zero matches *r7:* FR-132 reference dropped (FR-041 holds). | FR-041; NFR-001 |
| IT-GIT-08 | Secret scan blocks commit (*Revised 2026-12-10 r6*) | — | — | **Withdrawn (2026-12-11 r7: not requested — commit secret scan, FR-132)** | — |
| IT-GIT-09 | Out-of-band commit, other object (*Revised 2026-12-11 r7*) | T1 | load at H; foreign commit to `console/prompts/x.yaml`; save `console/workers/w.yaml` | merged; both changes present on the target branch | `00` §19.5 A-31 |
| IT-GIT-10 | Out-of-band commit, same object (*Revised 2026-12-11 r7*) | T1 | load at H; foreign commit changes the same lines of `console/workers/w.yaml`; save | the A-31 conflict error (IT-OS-25); foreign change preserved; non-overlapping lines variant → merged | `00` §19.5 A-31 |
| IT-GIT-11 | Bootstrap empty repository | T1 | empty `gitops.path` | one commit `init console repository by <subject>` with `README.md` and `.gitkeep` per kind directory; second start makes no commit | UC-1 step 3; 05 §8.2 |
| IT-GIT-12 | Push hook | — | — | **Withdrawn (2026-12-11 r7: not requested — push hook E33 (sync monitoring), `00` §19.5)** | — |
| IT-GIT-13 | Shallow clone ancestry | — | — | **Withdrawn (2026-12-11 r7: not requested — shallow-clone ancestry mechanism (read-your-writes))** | — |
| IT-GIT-14 | ArgoCD round trip (*Revised 2026-12-10*) | — | — | **Withdrawn (2026-12-11 r7: not requested — ArgoCD refresh and sync status, FR-133/FR-134; A-28 rejected, `00` §19.5)** | — |
| IT-GIT-15 | Branch protection compatibility | — | — | **Withdrawn (2026-12-11 r7: not requested — branch protection compatibility (A-33: what is done to the repo outside the console is not our concern))** | — |
| IT-GIT-16 | No status or derived data in git (*Revised 2026-12-11 r7*) | T1 + T3 | after the full IT-API/IT-GIT/T3 run: scan every blob | no `status.yaml` key, no `status:` stanza in console objects, no gateway tokens, no Credential value; only console envelopes, the generated runtime manifests (IT-GIT-19) and the bootstrap README/`.gitkeep` | FR-041, FR-131; `00` §19.5 |
| IT-GIT-17 | GitRepository manifests carry no access mode or branch convention (*Revised 2026-12-11 r7*) (*Revised 2026-12-12 r8, `00` §20.6, §20.9, §20.21*) | T1 | create GitRepositories via the API with bindings only (*r8:* with `url` and an optional `auth`); scan the committed files | committed spec contains URL, description, credential bindings (`credentialRef` or `secretRef`) and flags only. *r8:* `url`, `description`, `auth` (`credentialRef` or `secretRef`, `scheme`, and `username` / `headerName` / `format` as the scheme requires) and flags only — no `egress`, no `cloneInstructions` | `00` §14.3, §20.21; 05 §3.4; FR-090, FR-110 |
| IT-GIT-18 | Edit conflict against a real git server (new r7, A-31) | T1 (Gitea) | IT-OS-25 against Gitea with two console replicas | conflict error names the conflict, change commit and target commit; the target branch is unchanged; a non-conflicting concurrent save merges | `00` §19.5 A-31; FR-034 |
| IT-GIT-19 | Runtime manifests committed with the change (new r7) | T1 | save a Worker with one Model and one subscribed Endpoint | the same commit contains the console object and the generated runtime manifests (`06` §9) at the repo paths of `05` §8.1; nothing is applied to the cluster by the console | `00` §19.5; FR-131 |

### 3.3 CredentialStore ↔ ESO materialisation — IT-ESO

*Revised 2026-12-11 r7 (`00` §19.2, §19.5):* the component under test is the CredentialStore (04
C5) with console-managed values only; consumers get them through ESO ExternalSecrets generated
for `credentialRef` slots (runtime namespace for Models, `<console-ns>` for everything else);
`secretRef` slots generate nothing. Harness: T3 (real ESO with the chart's Kubernetes-backed
ClusterSecretStore `adc-store`). The `ext-fake` store and the per-property / never-delete store
requirements are withdrawn with existing entries; PushSecret behaviour for a store outside
Kubernetes is SP-24. Observations of ESO/consumer state are made by the test, never by the
console. *(Revised 2026-12-12 r9, `00` §21.2:)* the rows listed in §1.2 also run in T3 variant V
(`adc-store` backed by Vault in the kind cluster, the MVP's provider) once SP-24 reports; in
that variant the test reads Vault directly (test token) to check entries, the console never
does (FR-240).

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-ESO-01 | Console-managed value reaches consumers (*Revised 2026-12-11 r7*) | T3 | create Credential `stub-inference` (value canary) and Model `stub-a` with `credentialRef: stub-inference`; a Worker using `stub-a`; manifests synced from the GitOps repo by the platform | ExternalSecret `adc-cred-stub-inference` in the runtime namespace materialises a Secret whose value hash equals the canary hash (compared via hash only; observed by the test, not by the console) | ApplyCredential; ADR-005; FR-041, FR-053 |
| IT-ESO-02 | PushSecret to the external store (*Revised 2026-12-10*) (*Revised 2026-12-11 r7*) | T3 | `secrets.pushToRemote=true`; Put on a managed Credential. *(Revised 2026-12-12 r9, `00` §21.2:)* T3 variant V (`adc-store` backed by Vault); Put on two Credentials | ~~Blocked on SP-24 (GAP-29, V-1, V-23)~~ *(r9, `00` §21.2: whatever SP-24 reports, the expected result will include:)* each Credential's value is in its own Vault path `source.remoteRef.key` under the single property `value`; no path holds a property of another Credential. *(2026-12-12 G1, SP-24:)* after sync each PushSecret is `Ready=True` reason `Synced` (about 2 s after apply); each path is at `current_version` 1 with `custom_metadata` `managed-by=external-secrets`. A value change creates the next version once pushed and leaves the previous one readable; the push is triggered by the force-sync annotation the `write-value` commit bumps on the PushSecret (`09` A-59, `00` §26.2 item 4); ArgoCD sync waves apply the PushSecret before the consumers' ExternalSecrets (A-60). | Put; ADR-005; FR-240 |
| IT-ESO-03 | Existing entry read, written and refreshed (*Revised 2026-12-10*) | — | — | **Withdrawn (2026-12-11 r7: not requested — existing entries, `00` §19.2)** | — |
| IT-ESO-04 | Unresolvable reference | — | — | **Withdrawn (2026-12-11 r7: not requested — unresolved-reference status; A-28 rejected, `00` §19.5)** | — |
| IT-ESO-05 | Rotation propagation (*Revised 2026-12-11 r7*) | T3 | E15 rotate `echo-a-token` | ~~Blocked on SP-07 (GAP-20)~~ *(written 2026-12-12 G1, SP-07; Kubernetes-backed `adc-store`:)* after the `write-value` commit is synced (bound `Tc_sync`), the `force-sync` annotation of `adc-cred-echo-a-token` carries the new `valueVersion` and ESO updates the Secret within 1 s; the origin then receives the new value within `Tc_rotate` (agentgateway `backend.auth`) and never the old one after that; no Pod restarts (restartCount of agentgateway and kagent unchanged); no other generated object changes | RefreshCredential; UC-14; ASM-05 |
| IT-ESO-06 | Endpoint Credential overlap window (*Revised 2026-12-10 r2–r5*) | — | — | **Withdrawn (2026-12-11 r7: not requested — rotation overlap, A-15)** | — |
| IT-ESO-07 | basic encoding via ESO template | — | — | **Withdrawn (2026-12-11 r7 third set: `encoding: basic`, `basicUsername` and the `basic-auth` type removed; the Secret holds the value exactly as injected, DM-Q-24 design default)** | — |
| IT-ESO-08 | Delete Credential (*Revised 2026-12-11 r7 third set*) | T3 (Kubernetes-backed store; *r9:* remote part in variant V, Vault) | delete a Credential used by a Model via `credentialRef`; switch the Model to a `secretRef` (*revised 2026-12-12 round 8, `00` §20.3:* was "delete the Model" — the Model holds the relationship and cannot be deleted while it does), then delete the Credential | first delete 409 `inUse` (IT-API-54); then Secret `adc-push-<cred-id>` deleted at once; the generated `adc-cred-<cred>` ExternalSecrets and the `adc-push-<cred-id>` PushSecret manifest are removed from the repo in the delete commit (after sync they are gone — observed by the test). Remote entry removal: ~~blocked on SP-24 (V-23)~~ written 2026-12-12 G1 (end of cell). *(Revised 2026-12-12 r9, `00` §21.2 — variant V, after SP-24:)* once the PushSecret is pruned, ESO deletes the Vault entry `source.remoteRef.key` (`deletionPolicy: Delete`; read by the test — whether only the latest version is soft-deleted or the whole entry is removed is fixed by SP-24); the entries of other Credentials are unchanged; Vault's audit log shows no request authenticated as the console (only ESO's role). *(2026-12-12 G1, SP-24:)* the whole entry is removed: `vault kv metadata get <key>` finds nothing (no version readable); the audit log shows role `eso` DELETE on `adc/data/<key>` and `adc/metadata/<key>`; the same holds when the value Secret is deleted before the PushSecret is pruned | FR-045, FR-240; DM-INV-24 |
| IT-ESO-09 | Orphan sweep (*Revised 2026-12-10*) | — | — | **Withdrawn (2026-12-11 r7: not requested — orphan sweep of cluster objects, `00` §19.5)** | — |
| IT-ESO-10 | Least privilege (*Revised 2026-12-11 r7*) | T2 | SubjectAccessReview for the console and `adc-inbound-proxy` SAs against Helm-rendered RBAC | console: Secrets only in `<console-ns>` (`adc-push-*`); no write to the runtime namespace; proxy: read only label-selected Endpoint Credential Secrets, the identity signing key and ConfigMap `adc-inbound-routes` in `<console-ns>`; neither may read Secrets cluster-wide. *(Revised 2026-12-12 r9, `00` §21.2:)* the Helm values and the rendered console Deployment carry no secret-provider address or credential (no provider token, no provider auth role for the console SA) | NFR-006; FR-240; §7.5; `00` §19.5 |
| IT-ESO-11 | Existing entries are never deleted (new) | — | — | **Withdrawn (2026-12-11 r7: not requested — existing entries, `00` §19.2)** | — |
| IT-ESO-12 | Reveal end to end (new) | — | — | **Withdrawn (2026-12-11 r7: not requested — reveal copy, A-36 (display: IT-ESO-17))** | — |
| IT-ESO-13 | Partial write preserves other properties (new) | — | — | **Withdrawn (2026-12-11 r7: not requested — existing entries, `00` §19.2)** | — |
| IT-ESO-14 | Per-Model gateway key materialisation | — | — | **Withdrawn (2026-12-10 r2–r5: per-Model LLM routes and gateway keys withdrawn — ModelConfig references the provider key directly, `00` §14.2; re-homed to IT-ESO-01 and IT-RAG-02)** | — |
| IT-ESO-15 | Endpoint Credentials reach only the proxy (*Revised 2026-12-11 r7*) | T3 | `ep-hook` and `ep-bearer` with `credentialRef` to `ep-hook-secret` / `ep-bearer-token`; subscribe `at-hook`; scan namespaces | ExternalSecrets `adc-cred-ep-hook-secret`, `adc-cred-ep-bearer-token` only in `<console-ns>`; none in the runtime namespace; the proxy authenticates with both values (IT-PROXY-01, IT-PROXY-40); with `secretRef` nothing is generated (IT-RAG-56) | ApplyEndpoint; 06 §3.1, §6.5; FR-173 |
| IT-ESO-16 | `secretRef` Secrets are never touched (new r7) | T3 | Model and `bearer-token` Endpoint with `secretRef` to Secrets created by the test; update, then delete both consumers | the console creates, reads, changes and deletes nothing for those Secrets (API server audit of the test cluster); no ExternalSecret for them | FR-048; DM-INV-24; `06` §3.1 |
| IT-ESO-17 | Display end to end (new r7) | T3 (Kubernetes-backed store) | set a value via E13; display via E16; set a new value; display again | each display returns the latest stored value; no extra objects created | E16; FR-016; `06` §3.1.1 |

### 3.4 Runtime Adapter ↔ kagent / agentgateway / ESO CRDs (golden) — IT-RAG

*Revised 2026-12-11 r7:* new goldens for `secretRef` slots (IT-RAG-53, -55, -56), non-empty Model fields only (IT-RAG-02, -54) and Bedrock (IT-RAG-57, blocked on SP-38). Status back-mapping, sweep, drift and last-known-good rows withdrawn (`00` §19.5).

**Conventions.** Input: console manifests (ConfigMap envelopes) in
`test/fixtures/golden/<case>/input/*.yaml` plus Helm values
`test/fixtures/helm/values-golden.yaml` (*Revised 2026-12-10 r2–r5:* variants
`values-golden-internal-noingress.yaml` (internal side without `ingress.create`),
`values-golden-no-external.yaml` (external base unset), `values-golden-dns-none.yaml` (no `dns`
on either side) and `values-golden-basepath.yaml` (bases `https://agents.int.adc.test/int`,
`https://agents.adc.test/ext/v1`); the variants `values-golden-reasoning-off.yaml` and
`values-golden-claude.yaml` are **Withdrawn (2026-12-10 r2–r5: reasoning flag and harness
profiles withdrawn)**; *new r6:* `values-golden-proxy-2inst.yaml` (two proxy instances
`adc-inbound-internal` / `adc-inbound-external`) and the models list of 08 §4.1 in every values
file (`anthropic stub-1`, `openai stub-o1` with effort choices, `openai stub-o2`)). *Revised 2026-12-11 r7 (`00` §19.4, §19.5):* the models
configuration is `models.providers` (08 §4.1); the rendered runtime manifests are what the console
commits to the GitOps repo (no status ConfigMaps exist; the console applies nothing). The test
renders the manifests (C7), server-side dry-runs them against the T2 envtest CRDs and dumps every
object labelled `app.kubernetes.io/managed-by=adc-runtime-adapter` to canonical YAML; compared to
`test/fixtures/golden/<case>/expected/<namespace>/<kind>-<name>.yaml`. Normalisation: generated
tokens/keys → `<redacted:token>`, change-id/timestamps/UIDs/table hash → placeholders. Expected
files follow **06 §1–§9** (field-level mapping authority per 04 §3.7); where 04 and 06 disagree
the golden follows 06 and the disagreement is listed in §8. Every expected file is additionally
applied to a T3 cluster in IT-RAG-27/28 so goldens cannot encode objects the real controllers
reject.

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-RAG-01 | Model golden — Anthropic (*Revised 2026-12-11 r7*) | T2 | G-MODEL-ANTHROPIC: `provider: anthropic`, listed `modelId`, `baseUrl: https://stub-llm.test/anthropic`, `credentialRef: stub-inference`, `fields: {maxTokens: 1024}` | `ModelConfig adc-model-<m>` in the runtime namespace: `provider: Anthropic`, `model`, `anthropic.baseUrl` = `spec.baseUrl`, `anthropic.maxTokens: 1024`, `apiKeySecret: adc-cred-stub-inference`, `apiKeySecretKey: value`, `stream: true`; ExternalSecret `adc-cred-stub-inference` in the runtime namespace; no agentgateway object references the Model | ApplyModel; 06 §3.2; FR-053, FR-054; DM-INV-41 |
| IT-RAG-02 | Unset fields are absent — Anthropic (*Revised 2026-12-11 r7*; was "Effort `default` sends nothing") | T2 | G-MODEL-ANTHROPIC with `fields` empty; then only `maxTokens` set | provider block contains only `baseUrl` (and then only `baseUrl` + `maxTokens`); no other provider field, no thinking/effort field and no kagent default written explicitly *(2026-12-14, owner B2, `00` §26.2 item 2: `topK` / `temperature` are no longer shipped; the example field is `promptCaching` / `maxTokens`.)* | ApplyModel; FR-050, FR-054; `00` §19.4 |
| IT-RAG-03 | Claude-family harness variant | — | — | **Withdrawn (2026-12-10 r2–r5: single kagent harness, no Claude profile, `00` §14.5; GAP-02 withdrawn)** | — |
| IT-RAG-04 | Prompt library ConfigMap | T2 | G-PROMPT (text incl. `p-template-literal`) | `adc-prompt-<p>` labelled `kagent.dev/prompt-library: "true"`, text verbatim (trailing newlines trimmed); generated only when referenced by a Worker with ≥ 1 Runtime Agent | 06 §3.3; ADR-007 |
| IT-RAG-05 | Chain mapping and default template merge (*Revised 2026-12-10 r2–r5*) | T2 | G-WORKER-CHAIN: `[p-base, inline "INLINE-1", p-style, p-base]`; the default template `adc-default-kagent` contributes 1 data source | merged AgentTemplate `dataSources` = default-template data sources first, then distinct Prompts in first-use order, then `adc-worker-<w>`; `systemPrompt` = include lines only (regex check), blank-line separated, `p-base` included twice; inline text only in `adc-worker-<w>` key `inline-2` | 06 §3.6.1, §5.1; FR-062/063 |
| IT-RAG-06 | Fan-out two Models (*Revised 2026-12-10 r2–r5*) | T2 | G-WORKER-FANOUT (subscribed to `ep-bearer`) | per Runtime Agent: Agent (`harnessRef: adc-kagent`), merged AgentTemplate, EgressPolicy `<a>-egress`, ExternalSecret `<a>-gw-token`, inbound `HTTPRoute <a>-inbound` in `<console-ns>` with rule `ep-ep-bearer`; key `<a>` in `adc-gwkeys-<c>` for each attached Connection | FR-071; 06 §1.2, §2.4, §6.3 *(Revised 2026-12-14, owner decision A6, `00` §25: no ExternalSecret `<a>-gw-token`; EgressPolicy `<a>-egress` has one destination per Connection/GitRepository hostname.)* |
| IT-RAG-07 | No outbound Connections | T2 | G-WORKER-NO-EGRESS | no EgressPolicy and no `egressPolicyRefs` (06 §3.6) *(2026-12-12 G1: the GAP-17 question is resolved by SP-03 — the Model origin is in kagent's base set)* | 06 §3.6; GAP-17 |
| IT-RAG-08 | Zero Models (*Revised 2026-12-11 r7*) | T0 | G-WORKER-ZERO-MODELS (subscribed to `ep-bearer`) | no runtime manifests, no inbound route and no routing-table route for the Worker (`ep-bearer`'s Endpoint entry unaffected) | FR-073; 05 §3.6; DM-INV-38 |
| IT-RAG-09 | Single-origin Connection | T2 | G-CONN-ECHO-A-ITEMS | `AgentgatewayBackend echo-a-items-main` (static host/port 443, TLS + caBundle); `HTTPRoute echo-a-items-main` (one `matches[]` per method, `PathPrefix /c/echo-a-items/main/items`, *corrected 2026-12-12 G1 (SP-39, 06 §3.4): one route rule `<r-id>-<method>` per method, each with one match —* `URLRewrite` hostname + `ReplacePrefixMatch`, `RequestHeaderModifier remove X-ADC-Gateway-Token`); access policy `…-access` with `apiKeyAuthentication`; credential policy per rule with `sectionName` *(revised 2026-12-12 round 8, `00` §20.5: route rule `name` = the hidden rule id; only `PathPrefix` matches, no `Exact` / `ReplaceFullPath`; **one** credential policy `echo-a-items-main-cred` targeting the whole HTTPRoute, no `sectionName`; no policy named after a rule)* | 06 §3.4; FR-090/092/094, FR-206 *(Revised 2026-12-14, owner decision A6, `00` §25: plus `Service adc-egress-echo-a-items`; the HTTPRoute has `hostnames: [adc-egress-echo-a-items.<console-ns>.svc.cluster.local]` and matches `PathPrefix /main/items`; no access policy, no `adc-gwkeys-*`, no header strip.)* |
| IT-RAG-10 | Multi-origin Connection | T2 | G-CONN-OBSERVABILITY (Loki/Tempo/Thanos/Alertmanager) | one Backend/HTTPRoute/access policy per origin; distinct path prefixes. *Revised 2026-12-12 round 8 (`00` §20.5):* the fixture gives one origin (`alertmanager`) **no rules** → its HTTPRoute has exactly one rule `all` matching `PathPrefix /c/<c>/alertmanager` with no `method`; every origin gets a credential policy `<c>-<o>-cred` referencing the **same** Secret and key (the Connection's one credential); a variant without `credential` renders no credential policy. *Revised 2026-12-16 (`00` §31):* the fixture gives `loki` and `tempo` different credentials and `alertmanager` none → `<c>-loki-cred` and `<c>-tempo-cred` each reference their own origin's Secret and key, and `alertmanager` gets no credential policy; a variant with the same Credential on two origins renders two policies on the same `adc-cred-<cred>` and one ExternalSecret | Q-22; 06 §2.3, §3.4; FR-092, FR-094 *(Revised 2026-12-14, owner decision A6, `00` §25: plus one `Service adc-egress-<c>`; HTTPRoutes with `hostnames`, paths without `/c/<c>`; no access policy, no `adc-gwkeys-*`.)* |
| IT-RAG-11 | Same origin, different Credentials | T2 | G-CONN-SAME-ORIGIN (`echo-a-items`, `echo-a-admin`) | separate routes/policies; each credential policy references its own `adc-cred-*` | inputs §1; FR-093 |
| IT-RAG-12 | GitRepository with bindings (*Revised 2026-12-10 r2–r5*; was "GitRepository rw-branch") (*Rewritten 2026-12-12 r8, `00` §20.6–§20.12*) | T2 | G-GITREPO, r8 shape: `url: https://github.com/acme/widgets` (no `.git`), `auth` per scheme `bearer` / `header` (`PRIVATE-TOKEN`, `{{value}}`) / `basic` (`x-access-token`); a second GitRepository `widgets-fork` with `url: https://git.example.com/other/widgets` (same repository name); Helm `gitRepositories.cloneRoot: /data/adc/repos` | per GitRepository exactly: `AgentgatewayBackend <c>-git`, `HTTPRoute <c>-git` with one rule `git` (PathPrefix `/c/<c>/git<url path>`, methods GET and POST, `ReplacePrefixMatch <url path>`) *(corrected 2026-12-12 G1, SP-39: two rules `git-get` / `git-post`, one method match each)*, `<c>-git-access`; `<c>-git-cred` with `Authorization: Bearer ` / `PRIVATE-TOKEN:` for `bearer` / `header`; `basic` *was blocked on SP-39 (V-34)* *(unblocked 2026-12-12 G1, SP-39: `<c>-git-cred` with `backend.auth {secretRef {name, key: value}, location.header {name: X-ADC-Git-Token}}` and `backend.transformation.request` setting `Authorization` to `"Basic " + base64.encode(bytes("x-access-token:" + request.headers["x-adc-git-token"]))` and removing `X-ADC-Git-Token`, as `06` §9.2; the username form follows the open design choice of `06` §3.5)*; no other route rules; `git.<c>` clone sections use directories `/data/adc/repos/widgets-repo` and `/data/adc/repos/widgets-fork` (no clash). *(Superseded r2–r7 expectation:)* effective rules for the `git` origin (info-refs, upload-pack, receive-pack) and the `api` origin, identical in shape to a Connection; git rules `Basic` (`basic.x-access-token`); `adc-worker-<w>` key `git.<c>` with clone instructions through the gateway (one per GitRepository, not per Runtime Agent); no branch convention text, no access-mode-dependent rule set, no branch-restriction policy objects. *(Access modes `rw-branch`/`ro-git`/`ro-api` and the `kagent/<w>/<m>/` branch convention: Withdrawn (2026-12-10 r2: `00` §14.3).)* | FR-110…FR-113; 06 §3.5, §5.2 *(Revised 2026-12-14, owner decision A6, `00` §25: plus one `Service adc-egress-<c>`; HTTPRoutes with `hostnames`, paths without `/c/<c>`; no access policy, no `adc-gwkeys-*`.)* |
| IT-RAG-13 | GitRepository ro-api | — | — | **Withdrawn (2026-12-10 r2–r5: GitRepository access modes withdrawn, `00` §14.3; bindings decide the rules — re-homed to IT-RAG-12)** | — |
| IT-RAG-14 | Inbound-only Connection | — | — | **Withdrawn (2026-12-10 r2–r5: Connections have no inbound role; webhook Credentials belong to Endpoints — re-homed to IT-RAG-41 and IT-RAG-33)** | — |
| IT-RAG-15 | Worked example parity (*Revised 2026-12-11 r7*) | T2 | G-WORKED-EXAMPLE (06 §9 inputs) | object set and counts equal 06 §9 for the two namespaces of `00` §19.5 (runtime namespace and `<console-ns>`); no agentgateway object for inference; no status ConfigMaps | 06 §9 |
| IT-RAG-16 | Status back-mapping table (*Revised 2026-12-10 r2–r5*) | — | — | **Withdrawn (2026-12-11 r7: not requested — status back-mapping; A-28 rejected, `00` §19.5)** | — |
| IT-RAG-17 | Aggregation | — | — | **Withdrawn (2026-12-11 r7: not requested — status back-mapping; A-28 rejected, `00` §19.5)** | — |
| IT-RAG-18 | Removal on delete (*Revised 2026-12-11 r7*) (*Revised 2026-12-12 round 8, `00` §20.3*) | T1 | *r8:* first remove all Models and subscriptions from Worker `w` (one commit), then delete `w`; delete Endpoint `e` (no subscribers, no Credential); delete Model, Prompt, Connection, Credential owners, each with no relationships | the removal commit removes `w`'s Runtime Agent manifests and inbound routes; the delete commit of `w` removes only its manifest (no generated manifest is left owned by it); each other delete commit removes every generated manifest owned by the object (owner labels) from the GitOps repo and updates the routing table; nothing is deleted in the cluster by the console | FR-074, FR-076, FR-183, FR-037; 06 §1.4; `00` §19.5, §20.3 |
| IT-RAG-19 | GC on Model removal (*Revised 2026-12-10 r2–r5*) (*Revised 2026-12-11 r7*) | T2 | remove one Model from Worker | only that agent's Agent, AgentTemplate, EgressPolicy, token ExternalSecret, inbound HTTPRoute/limits policy, routing-table routes and `adc-gwkeys-*` key removed; the ModelConfig is kept while another Runtime Agent uses the Model *r7:* = manifests removed from the GitOps repo. | FR-074; 06 §1.4 step 2 *(Revised 2026-12-14, owner decision A6, `00` §25: no token ExternalSecret.)* |
| IT-RAG-20 | Orphan sweep | — | — | **Withdrawn (2026-12-11 r7: not requested — orphan sweep / drift repair in the cluster, `00` §19.5)** | — |
| IT-RAG-21 | Harness immutability → recreate | — | — | **Withdrawn (2026-12-10 r2–r5: no per-Worker harness, `harnessRef` never changes; GAP-05 withdrawn — re-homed to IT-RA-27 (image change without recreation))** | — |
| IT-RAG-22 | Drift repair (*Revised 2026-12-10 r2–r5*) | — | — | **Withdrawn (2026-12-11 r7: not requested — orphan sweep / drift repair in the cluster, `00` §19.5)** | — |
| IT-RAG-23 | No-op reconcile (*Revised 2026-12-10*) | — | — | **Withdrawn (2026-12-11 r7: not requested — no-op reconcile)** | — |
| IT-RAG-24 | Ownership metadata (*Revised 2026-12-10*) | T2 | all goldens | every generated object has the 06 §1.3 labels/annotations incl. `console.adc.dev/owner-spec-hash`; none has ArgoCD tracking labels | 06 §1.3 |
| IT-RAG-25 | Last-known-good on invalid input (*Revised 2026-12-10 r2–r5*) | — | — | **Withdrawn (2026-12-11 r7: not requested — last-known-good reconcile with status, `00` §19.5)** | — |
| IT-RAG-26 | Prompt change propagation (*Revised 2026-12-11 r7*) | T2 | edit Prompt text | *(Written 2026-12-14 G1, SP-18; was "Blocked on SP-18".)* after the edit the kagent Agent reaches `latestSuccessfulRevision == desiredRevision` with `Ready=True` (the spike saw 12.9–18.2 s); a **new** conversation then answers with the new text; the Agent's generation is unchanged and no runtime pod restarted. Fixtures that call a real model need `maxTokens` of a few hundred (with 16 or 64 the spike sometimes got completed tasks without text). *(2026-12-14, `09` A-67 answered, `00` §26.3 item 2: a Prompt edit reaches new conversations only:)* a conversation opened before the edit still answers with the old text; the console does not upgrade it. | FR-066; SP-18 |
| IT-RAG-27 | Goldens accepted by real kagent (*Revised 2026-12-11 r7*) | T3 | sync each kagent golden from the GitOps repo (ModelConfig `anthropic.baseUrl` → `stub-llm`) | the test observes every Agent `Accepted=True` and `Ready=True` within `Tc_ready`, ModelConfig `Accepted`, merged AgentTemplate and Harness accepted (observed by the test only; the console reads no status) | goldens validity; R-05 |
| IT-RAG-28 | Goldens accepted by real agentgateway and ingress (*Revised 2026-12-10 r6*) (*Revised 2026-12-11 r7*) | T3 | apply agentgateway goldens (egress on `adc-egress`, inbound routes and the generated `<a>-inbound-rewrite` / `<a>-ep-<e>-webhook` policies on `adc-ingress`) and ingress goldens (`adc-ep-*` on `adc-internal`/`adc-edge`) | every HTTPRoute parent `Accepted=True`, `ResolvedRefs=True`; AgentgatewayPolicies (incl. rewrite and webhook policies) `Accepted`; gateway config dump contains the routes and the transformations; the side Gateways route `<basePath>/<e>` to the serving proxy instance *(2026-12-12 G1, SP-36 / SP-35:)* rewrite and webhook policies `Accepted=True` and `Attached=True` ("Attached to all targets") on ancestor `adc-ingress`; routes `ResolvedRefs=True` without any ReferenceGrant (SP-16). | goldens validity; V-26, V-30, V-32 |
| IT-RAG-29 | Runtime-neutral console status (*Revised 2026-12-10 r2–r5*) | — | — | **Withdrawn (2026-12-11 r7: not requested — status back-mapping; A-28 rejected, `00` §19.5)** | — |
| IT-RAG-30 | Per-Model LLM route golden | — | — | **Withdrawn (2026-12-10 r2–r5: per-Model LLM route withdrawn, inference goes from kagent to the provider directly, `00` §14.2; reasoning effort only `default` (nothing sent), `00` §15.4 — re-homed to IT-RAG-01/02)** | — |
| IT-RAG-31 | LLM endpoint override | — | — | **Withdrawn (2026-12-10 r2–r5: no LLM route; Model endpoint maps to `anthropic.baseUrl` — re-homed to IT-RAG-01 (G-MODEL-ENDPOINT))** | — |
| IT-RAG-32 | Inbound A2A route golden (*Revised 2026-12-10 r6*) (*Revised 2026-12-11 r7*) | T2 | G-ENDPOINT (`at-alpha` 2 Models subscribed to `ep-bearer`, `ep-off`; `at-beta` to `ep-open`, `ep-bearer`; `at-hook` to `ep-hook`); variant `values-golden-basepath` | per Runtime Agent `HTTPRoute <a>-inbound` in `<console-ns>`: parentRef `adc-ingress`; one rule `ep-<e>` per subscribed enabled Endpoint, match `PathPrefix /<e>/<a>` with `method: POST` for `open`/`bearer-token` rules and **no** method match for `webhook` rules (06 I-06-29), filter `URLRewrite ReplaceFullPath /agents/adc-runtime/<a>` (drops `<rest>`), backendRef `AgentgatewayBackend adc-kagent-a2a`; plus the policies of IT-RAG-47/48; no rule for `ep-off`; identical in the base-path variant (the proxy strips the base path). *(r7: `<a>-inbound-limits` withdrawn, A-18; namespace `<console-ns>` = the console namespace.)* *(`ReplacePrefixMatch` keeping the remainder: Withdrawn (2026-12-10 r6: `00` §18.3, GAP-34 resolved).)* | 06 §6.3; FR-178, FR-187; GAP-30; AC-ENDPOINT-08/09 (cause) |
| IT-RAG-33 | Routing table golden (*Revised 2026-12-10 r6*) | T2 | G-ENDPOINT; variants `values-golden-basepath`, `values-golden-no-external`, `values-golden-proxy-2inst` | ConfigMap `<console-ns>/adc-inbound-routes` key `routes.yaml` equals golden (shared with IT-RT-01/12): 06 §6.5 format (`version: 1`, `hash`, `sides.<side>.{basePath, port, instance}`, `upstream`, `identity`, `endpoints[]` without `modes`, webhook entries with `forwardHeaders` only (*r7 third set:* `maxBodyBytes` and `signature` withdrawn), `routes[]`); base-path variant changes only `sides.*.basePath`; no-external variant has no `sides.external` and Endpoint `sides` without `external`; two-instance variant changes only `sides.<side>.{instance, port}` | 04 §4.2.14; 06 §6.5; FR-178, FR-181, FR-188 |
| IT-RAG-34 | Default template merge golden (*Revised 2026-12-11 r7*) | T2 | G-TEMPLATE-MERGE: Helm default template with `modelConfig`, `description`, `systemPrompt`, `dataSources`, MCP `tools`, `skills`, plugins, `outputSchema`, an unknown field | merged template: console-owned `modelConfig`, `description`, `systemPrompt` (default's values ignored); `dataSources` = default first then console; `tools`, `skills`, plugins, `outputSchema`, unknown field copied verbatim. *T3 part (2026-12-12 G1, SP-27):* with a default template holding a `RemoteMCPServer` tool (`stub-mcp`) and an OCI skill, a Worker with Connections and one without both get the tool offered and called (`stub-mcp` records `tools/call` from Substrate's egress) and have the skill under `/skills`; the Worker with Connections still reaches its Connection through `adc-egress`. A git-skill variant (if kept) → Agent not Ready (`ActorTemplateRetrying`), runtime log `Could not resolve host`. | 06 §3.6.1; FR-079; AC-WORKER-17 (cause) |
| IT-RAG-35 | Regeneration of generated manifests (*Revised 2026-12-11 r7 third set*; Design default (r7, not a product-owner decision), Q-56) | T2 | (a) admin edits the Helm default template `adc-default-kagent` (add one MCP tool), console restarts; (b) out-of-band git edit of a Model's `spec.yaml`, console restarts; (c) console change to a Model used by two Workers; (d) restart with nothing changed | (a), (b): one commit regenerating exactly the affected generated manifests; (c): the change commit also contains the regenerated manifests of both Workers' Runtime Agents; (d): no commit | 06 §3.6.1; FR-139 |
| IT-RAG-36 | Missing default template or Harness | — | — | **Withdrawn (2026-12-11 r7: not requested — runtime status for missing platform objects, `00` §19.5)** | — |
| IT-RAG-37 | Per-Model gateway key lifecycle | — | — | **Withdrawn (2026-12-10 r2–r5: per-Model gateway keys withdrawn with the LLM route, `00` §14.2)** | — |
| IT-RAG-38 | Single harness render (*Revised 2026-12-10 r2–r5*; was "Harness image / profile override render") (*Revised 2026-12-11 r7*) | T2 | any Worker; Helm `runtime.kagent.harness.{name: adc-kagent, image}` | Agent `harnessRef` = `adc-kagent` for every Worker; Harness object rendered by Helm with the digest-pinned image; merged template from `adc-default-kagent` | FR-077; 06 §5.2.1 |
| IT-RAG-39 | Ingress route per Endpoint side golden (new r2–r5; *Revised 2026-12-10 r6*) | T2 | G-ENDPOINT-SIDES: `ep-bearer` (both), `ep-bearer-2` (internal), `ep-hook` (both), `ep-off` (none); variants default and `values-golden-basepath` | `HTTPRoute adc-ep-<e>-<side>` in `<console-ns>` per enabled side: parentRef `inbound.<side>.ingress.gateway`, `hostnames: [<side hostname>]`, match `PathPrefix <basePath>/<e>`, backendRef = Service of the proxy instance serving the side (default `adc-inbound`, port 8080 internal / 8081 external; two-instance variant: IT-RAG-52), no filters; none for `ep-off` or for `ep-bearer-2`'s external side; base-path variant: `/int/<e>`, `/ext/v1/<e>` (equal to C18 `BasePath`, IT-EP-06) | ApplyEndpoint; 06 §6.2; FR-176; AC-ENDPOINT-06 (cause) |
| IT-RAG-40 | Side without chart-managed ingress (*Revised 2026-12-11 r7*) | T0 | `values-golden-internal-noingress` | no `adc-ep-*-internal` routes; URLs still reported by E37/E44 | 06 §6.2; 04 §9.1 `inbound.<side>.ingress.create`; FR-176 |
| IT-RAG-41 | Endpoint Credential ExternalSecret (*Revised 2026-12-11 r7*) | T0 | G-ENDPOINT (`ep-hook`, `ep-bearer` with `credentialRef`, `ep-open`) | ExternalSecret `adc-cred-ep-hook-secret` / `adc-cred-ep-bearer-token` in `<console-ns>` with key `value` and a label selecting it for the proxy; none for `ep-open`; none in the runtime namespace; none for `secretRef` (IT-RAG-56) | ApplyCredential; 06 §3.1, §6.5; FR-173 |
| IT-RAG-42 | DNS hostnames and annotations (new r2–r5) (*Revised 2026-12-11 r7*) *(2026-12-12 G1, SP-29)* | T2 | G-ENDPOINT-SIDES with `values-golden.yaml` (`dns.provider: external-dns`) and `values-golden-dns-none.yaml` | Expected *(from SP-29)*: routes of both values files carry only the side hostname in `spec.hostnames`; no `external-dns.kubernetes.io/*` annotation (in particular no `target`); the two goldens differ in nothing DNS-related the console renders; no DNS status object or field. | 06 §6.2; GAP-33; V-26; D-Q-34 |
| IT-RAG-43 | Disabled Endpoint (*Revised 2026-12-11 r7*) | T0 | G-ENDPOINT-OFF: `ep-off` subscribed by `at-alpha`; then enable it (internal), then disable again | disabled: no ingress route, no table entry, no inbound rule; subscription kept in the Worker; enable → route, table entry and rule appear; disable → removed again | 06 §6.2, §6.5; FR-174; UC-20 |
| IT-RAG-44 | Side flag toggles (new r2–r5) | T2 | `ep-bearer` both sides → internal only → external only → both | only the affected side's ingress route is created/deleted each step; table `endpoints[].sides` updated; routes and inbound rules unchanged (side-independent) | 06 §6.2, §6.5; FR-174 |
| IT-RAG-45 | Subscription changes (new r2–r5) | T2 | subscribe `at-beta` to `ep-hook`; unsubscribe `at-alpha` from `ep-bearer`; add a Model to `at-beta` | each step: exactly the affected `ep-<e>` rules and table routes added/removed; other Workers' objects byte-identical | 06 §6.3; FR-177, FR-178 |
| IT-RAG-46 | No fan-out (property, new r2–r5) | T2 | `rapid` over random Endpoints/Workers/Models/subscriptions (100 cases, envtest) | the set of (Endpoint, Runtime Agent) pairs in table routes = set in inbound rules = subscriptions × Runtime Agents of enabled Endpoints; every path `/<e>/<a>` maps to exactly one Runtime Agent | DM-INV-38; `00` §15.1; AC-ENDPOINT-09 (cause) |
| IT-RAG-47 | Inbound rewrite policy golden (new r6) (*Revised 2026-12-11 r7*) *(2026-12-12 G1, SP-36, SP-35)* | T2 | G-ENDPOINT (all Runtime Agents with subscriptions) | Expected *(from SP-36, SP-35)*: per Runtime Agent one `<a>-inbound-rewrite` with one `targetRefs` entry (`sectionName: ep-<e>`) per `open` / `bearer-token` rule and **none** for `webhook` rules, `set: [{name: ":path", value: "'/agents/adc-runtime/<a>'"}]` equal to the rule's `replaceFullPath`; no rewrite policy for an agent with only webhook rules. What kagent does with the request stays with SP-31 (V-24, IT-IGW-02). | ApplyWorker; 04 §4.2.16; 06 §6.3; V-30 |
| IT-RAG-48 | Webhook policy golden (new r6) (*Revised 2026-12-11 r7*) *(2026-12-12 G1, SP-35)* | T2 | G-ENDPOINT (`at-hook` subscribed to `ep-hook` with `payload {preamble, includeHeaders}`); then change `ep-hook`'s preamble; then change its type to `bearer-token` | Expected *(from SP-35)*: `<a>-ep-ep-hook-webhook` in the `06` §6.4 shape (G-INB-WEBHOOK): `buffer.request.maxBytes: 16Mi` (`09` A-51, `00` §26.4), conditional `directResponse` 405 with CEL-literal `Allow` / `Content-Type`, transformation under `request.method == 'POST'` with `:path`, `Content-Type`, `A2A-Version` sets, the `toJson(...)` body with the preamble literal and `request.headers.join()["x-github-event"]`-style header reads, and the guarded response expression; the preamble change alters only the body literal; after the type change to `bearer-token` the webhook policy is gone and the rule is a `targetRefs` entry of `<a>-inbound-rewrite` with `method: POST`. | ApplyWorker; 04 §4.2.16; 06 §6.4; GAP-38, V-32 |
| IT-RAG-49 | OpenAI fields golden (*Revised 2026-12-11 r7*) — **Post-MVP** (2026-12-12 r9, `00` §21.8) | T2 | G-MODEL-OPENAI: `provider: openai`, listed `modelId`, `baseUrl: https://stub-llm.test/openai`, `fields: {reasoningEffort: high, maxCompletionTokens: 1024, apiFormat: responses}`; variants with each enum value of `reasoningEffort` | `ModelConfig`: `provider: OpenAI`, `openAI.baseUrl`, `openAI.reasoningEffort` (value copied verbatim), `openAI.maxCompletionTokens: 1024`, `openAI.apiFormat: responses`; nothing else in `openAI` | ApplyModel; 06 §3.2; FR-054, FR-056; `00` §19.4 |
| IT-RAG-50 | OpenAI unset `reasoningEffort` is absent (*Revised 2026-12-11 r7*) — **Post-MVP** (2026-12-12 r9, `00` §21.8) | T2 | G-MODEL-OPENAI without `reasoningEffort` | the `openAI` block has **no** `reasoningEffort` key (omitted, not empty) | ApplyModel; 06 §3.2; FR-050; `00` §19.4 |
| IT-RAG-51 | OpenAI effort reaches the model endpoint (new r6) (*Revised 2026-12-11 r7*) — **Post-MVP** (2026-12-12 r9, `00` §21.8; SP-37 deferred) | T3 | Workers using `oai-high` and `oai-default`; `stub-llm` in OpenAI mode records each inference request (`#script:answer ok`) | **Blocked on SP-37 (V-31)** — the spike establishes whether the `openAI.*` fields reach the provider; no expected result is fixed before it reports (no fallback). | 06 §3.2; V-31 (SP-37); `00` §18.1, §18.2; AC-MODEL (cause) |
| IT-RAG-52 | Ingress routes follow the serving proxy instance (new r6) | T2 | G-ENDPOINT-SIDES with `values-golden-proxy-2inst` | `adc-ep-<e>-internal` → Service `adc-inbound-internal` port 8080; `adc-ep-<e>-external` → Service `adc-inbound-external` port 8081; routing table `sides.internal.instance: adc-inbound-internal`, `sides.external.instance: adc-inbound-external`; all other generated objects byte-identical to the one-instance goldens | EndpointSync; 04 §3.7 (r6); 06 §6.1, §6.2; FR-188 |
| IT-RAG-53 | Model with `secretRef` (new r7) | T2 | G-MODEL-SECRETREF: `secretRef: {name: platform-anthropic, key: api_key}` | `apiKeySecret: platform-anthropic`, `apiKeySecretKey: api_key`; no ExternalSecret generated | ApplyModel; 06 §3.2; FR-048 |
| IT-RAG-54 | Only non-empty fields in the provider block, per field type (new r7) | T2 | one Model per provider (Anthropic, OpenAI; *r9, `00` §21.8:* the OpenAI Model is post-MVP, the MVP covers the types of the Anthropic and common fields) with one field of each type set, others unset | each set field appears once at its path (`.` = nesting), `decimal` as string, `json` as object; unset fields absent | ApplyModel; 06 §3.2; FR-054; DM-INV-41 |
| IT-RAG-55 | Connection binding with `secretRef` (new r7) | T2 | Connection origin credential `secretRef: {name: ext-token, key: token}` (*2026-12-16, `00` §31:* on one origin; *revised 2026-12-12 round 8, `00` §20.5:* was a rule binding) | the generated `backend.auth` references `ext-token` / `token` in `<console-ns>`; no ExternalSecret; the Secret value is injected as stored (DM-Q-24 design default) | ApplyConnection; 06 §3.1; FR-048 |
| IT-RAG-56 | Endpoint with `secretRef` (new r7) | T2 | `bearer-token` Endpoint with `secretRef: {name: ext-bearer, key: token}` | the routing table refers to `ext-bearer` / `token` in `<console-ns>`; no ExternalSecret | ApplyEndpoint; 06 §3.1, §6.5; FR-048 |
| IT-RAG-57 | Bedrock Model (new r7) — **Post-MVP** (2026-12-12 r9, `00` §21.7; SP-38 deferred) | T2 | G-MODEL-BEDROCK | **Blocked on SP-38 (V-33, GAP-39)** — how `baseUrl` and the credential map for Bedrock is unknown; no expected result before the spike reports | ApplyModel; 06 §3.2; GAP-39 |

### 3.5 Change propagation (former controller core C6) — IT-CTRL

*Revised 2026-12-11 r7 (`00` §19.5, A-28 rejected):* the console does not monitor sync, cluster
or runtime status and applies nothing; there is no reconcile loop to test. What remains is that a
saved change re-renders every affected generated manifest in the same commit (IT-CTRL-01, -11)
and the configured defaults (IT-CTRL-19, -20). Every row about status, conditions, finalizers,
sweeps, out-of-band re-validation or retries is withdrawn. Harness: T1 (`git-http`).

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-CTRL-01 | Dependants re-rendered on dependency change (*Revised 2026-12-11 r7*) | T1 | change Prompt, Model, Connection, GitRepository, Credential (slot target), Endpoint used by Workers W1, W2 | the commit also updates the generated manifests of W1 and W2 (and the routing table for Endpoint changes); manifests of unrelated Workers untouched | FR-052, FR-066, FR-101, FR-178; `00` §19.5 |
| IT-CTRL-02 | In-use finalizer (*Revised 2026-12-10*) | — | — | **Withdrawn (2026-12-11 r7: not requested — in-use finalizer, FR-031 / DM-INV-22)** | — |
| IT-CTRL-03 | Out-of-band missing reference | — | — | **Withdrawn (2026-12-11 r7: not requested — controller status, sweeps and out-of-band re-validation; A-28 rejected, `00` §19.5)** | — |
| IT-CTRL-04 | Status fields (*Revised 2026-12-10 r2–r5*) | — | — | **Withdrawn (2026-12-11 r7: not requested — controller status, sweeps and out-of-band re-validation; A-28 rejected, `00` §19.5)** | — |
| IT-CTRL-05 | Writer limits (*Revised 2026-12-10*) | — | — | **Withdrawn (2026-12-11 r7: not requested — admission writer limits (`05` §2.5 withdrawn))** | — |
| IT-CTRL-06 | Non-retriable vs retriable | — | — | **Withdrawn (2026-12-11 r7: not requested — controller status, sweeps and out-of-band re-validation; A-28 rejected, `00` §19.5)** | — |
| IT-CTRL-07 | Collision re-check (*Revised 2026-12-10*) | — | — | **Withdrawn (2026-12-11 r7: not requested — in-cluster collision re-check; duplicate Runtime Agent ids are rejected on save (IT-API-50))** | — |
| IT-CTRL-08 | Invalid envelope applied out of band (new) | — | — | **Withdrawn (2026-12-11 r7: not requested — controller status, sweeps and out-of-band re-validation; A-28 rejected, `00` §19.5)** | — |
| IT-CTRL-09 | Object replaced (UID change) (new) | — | — | **Withdrawn (2026-12-11 r7: not requested — controller status, sweeps and out-of-band re-validation; A-28 rejected, `00` §19.5)** | — |
| IT-CTRL-10 | Status drift repair (new) | — | — | **Withdrawn (2026-12-11 r7: not requested — controller status, sweeps and out-of-band re-validation; A-28 rejected, `00` §19.5)** | — |
| IT-CTRL-11 | Routing table regenerated with the change (*Revised 2026-12-11 r7*) | T1 | subscribe a Worker to `ep-hook`; add a Model; change an Endpoint's credential slot; disable `ep-hook`; delete an Endpoint | each commit contains the regenerated routing table; a value-only change of a Credential does not change it | FR-178; 06 §6.5; `00` §19.5 |
| IT-CTRL-12 | Periodic sweeps (*Revised 2026-12-10 r2–r5*) | — | — | **Withdrawn (2026-12-11 r7: not requested — controller status, sweeps and out-of-band re-validation; A-28 rejected, `00` §19.5)** | — |
| IT-CTRL-13 | Endpoint URLs in Worker status (*Revised 2026-12-10 r2–r5*) | — | — | **Withdrawn (2026-12-11 r7: not requested — controller status, sweeps and out-of-band re-validation; A-28 rejected, `00` §19.5)** | — |
| IT-CTRL-14 | EndpointSync conditions (new r2–r5) | — | — | **Withdrawn (2026-12-11 r7: not requested — controller status, sweeps and out-of-band re-validation; A-28 rejected, `00` §19.5)** | — |
| IT-CTRL-15 | Endpoint subscribers and in-use (new r2–r5) | — | — | **Withdrawn (2026-12-11 r7: not requested — controller status, sweeps and out-of-band re-validation; A-28 rejected, `00` §19.5)** | — |
| IT-CTRL-16 | Out-of-band Endpoint edits (new r2–r5) | — | — | **Withdrawn (2026-12-11 r7: not requested — controller status, sweeps and out-of-band re-validation; A-28 rejected, `00` §19.5)** | — |
| IT-CTRL-17 | Credential rotation reaches the proxy (new r2–r5) (*Revised 2026-12-11 r7*) | T3 | rotate `ep-bearer-token` via E15 | ~~Blocked on SP-07 (GAP-20)~~ *(written 2026-12-14 G2, SP-07 proxy part:)* after sync and the ESO update of `adc-cred-ep-bearer-token`, the proxy accepts the new token and answers `401` to the old one within `Tc_rotate` (proxy), with no request accepted with the old token after the first success with the new one; proxy Pod restartCount 0; no routing-table change | 04 §6.3; FR-176; AC-ENDPOINT-24 (cause) |
| IT-CTRL-18 | Models re-validated after a Helm upgrade (new r6) | — | — | **Withdrawn (2026-12-11 r7: not requested — post-upgrade re-validation with `Valid=False`; replaced by the pre-upgrade hook (IT-HELM-19), `00` §19.5)** | — |
| IT-CTRL-19 | Missing flags read with the configured defaults (*Revised 2026-12-11 r7*) | T1 | out-of-band manifests without `permissions` for a Model and an Endpoint, under the shipped defaults and under variant K | the API treats the flags as the configured `defaults.<kind>.permissions` (A-43); the next update writes them explicitly | 05 §2.2; ADR-011; `00` §19.3 A-43 |
| IT-CTRL-20 | Configuration delivered at start-up only (*Revised 2026-12-11 r7*) | T2 | render `adc-config` with `models.providers` and `defaults`; change both via `helm upgrade` | the console reads both at start-up; the pod restarts on change (checksum annotation) | 04 D-Q-41; 05 §2.2.1 |

#### 3.5.1 Storage-backend swap — IT-SWAP (new 2026-12-10)

*Revised 2026-12-11 r7:* status-related rows withdrawn (`00` §19.5); composing backends post-MVP.

Proves `00` §13.11 / ADR-001 modularity. The test-only backend `crdfake` (package
`test/storage/crdfake`, never shipped) stores each console object as a custom resource
`<Kind>.test.adc.dev/v1` with `spec` = the logical spec, status in a `status` subresource, and its
own `ObjectCodec` (manifest = CR). It is registered under the name `crd` in the test build only.

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-SWAP-01 | Shared contract suites pass on `crdfake` (*Revised 2026-12-11 r7*) | T1 (variant `crdfake`) | run IT-CODEC-03/04/06/07/08/09/11 with `crdfake` goldens | all pass | 05 §10.1; FR-137 |
| IT-SWAP-02 | Same logical object model | T1 | decode the baseline fixture set through both codecs (configmap envelopes vs `crdfake` CRs generated from the same logical objects) | logical objects deep-equal; `Path(kind,name)` identical; PolicyEngine decisions over both snapshots identical (IT-PE property suite run on both) | 04 §1.3 item 4; 05 §10.3 |
| IT-SWAP-03 | Console unchanged | T1 | run IT-PM-01, IT-API-01…39 and IT-OS-01…24 with `storage.backend=crd` (test build) | identical HTTP results; files written to git are `crdfake` manifests at the same paths; no code outside `pkg/storage/*` was swapped (build graph check) | FR-137; ADR-001; AC-GITOPS-17 (cause) |
| IT-SWAP-04 | Runtime goldens unchanged (*Revised 2026-12-11 r7*) | T1 | run the active IT-RAG golden inputs through the `crdfake` codec | rendered runtime manifests byte-identical | 05 §10.3; ADR-001 |
| IT-SWAP-05 | Lifecycle with native status | — | — | **Withdrawn (2026-12-11 r7: not requested — native status, `00` §19.5)** | — |
| IT-SWAP-06 | Dependency rule | T0 (lint) | `depguard`: packages outside `pkg/storage/<backend>` import no backend package; no code outside the codec reads `console.adc.dev/kind`, `spec.yaml` or CR `apiVersion` strings | lint passes; a seeded violation fails the stage | 04 §1.3 item 4 |
| IT-SWAP-07 | Composing backend switch | — | — | **Withdrawn (2026-12-11 r7: not requested — composing backends (post-MVP, SP-25))** | — |

### 3.6 Admission policies and optional webhook (C8) — IT-ADM — Withdrawn r7

**All rows withdrawn (2026-12-11 r7: not requested — C8 admission policy and webhook, `05` §2.5).** The paragraph below is kept for history only.

*Revised 2026-12-10:* C8 is a ValidatingAdmissionPolicy `adc-console-objects` (+ binding) on
ConfigMaps in `adc-objects`, plus an optional validating webhook
(`storage.configmap.validatingWebhook.enabled`, default `false`) that adds JSON-Schema/CEL spec
validation and the DM-INV-05 collision check. Harness: T2 envtest with the Helm-rendered
policies; rows marked "webhook" run in both chart variants and state the variant-specific
outcome. Requests are made by impersonating: `argocd-application-controller` SA,
`adc-controller` SA, `adc-console` SA, user `mallory` (no special group), user `breakglass`
(group `adc:break-glass`).

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-ADM-01 | Writer restriction (*Revised 2026-12-10*) | — | — | **Withdrawn (2026-12-11 r7: not requested — admission policy and webhook (C8, `05` §2.5))** | — |
| IT-ADM-02 | Flag change by non-admin rejected (cluster path) (*Revised 2026-12-10*) | — | — | **Withdrawn (2026-12-11 r7: not requested — admission policy and webhook (C8, `05` §2.5))** | — |
| IT-ADM-03 | Flag change via git cannot be role-checked at admission | — | — | **Withdrawn (2026-12-11 r7: not requested — admission policy and webhook (C8, `05` §2.5))** | — |
| IT-ADM-04 | Controller limited to finalizers (*Revised 2026-12-10*) | — | — | **Withdrawn (2026-12-11 r7: not requested — admission policy and webhook (C8, `05` §2.5))** | — |
| IT-ADM-05 | Name and length (*Revised 2026-12-10*) | — | — | **Withdrawn (2026-12-11 r7: not requested — admission policy and webhook (C8, `05` §2.5))** | — |
| IT-ADM-06 | Intra-object invariants (*Revised 2026-12-10 r2–r5*) | — | — | **Withdrawn (2026-12-11 r7: not requested — admission policy and webhook (C8, `05` §2.5))** | — |
| IT-ADM-07 | No inline secret value (*Revised 2026-12-10*) | — | — | **Withdrawn (2026-12-11 r7: not requested — admission policy and webhook (C8, `05` §2.5))** | — |
| IT-ADM-08 | Runtime Agent name collision (*Revised 2026-12-10*) | — | — | **Withdrawn (2026-12-11 r7: not requested — admission policy and webhook (C8, `05` §2.5))** | — |
| IT-ADM-09 | Helm-default Webhook ID uniqueness at admission | — | — | **Withdrawn (2026-12-10 r2–r5: Webhook IDs and Helm-default webhooks withdrawn — inbound calls use Endpoints, `00` §14.1; DM-INV-16 withdrawn)** | — |
| IT-ADM-10 | Webhook down / slow (*Revised 2026-12-10*) | — | — | **Withdrawn (2026-12-11 r7: not requested — admission policy and webhook (C8, `05` §2.5))** | — |
| IT-ADM-11 | References not checked at admission | — | — | **Withdrawn (2026-12-11 r7: not requested — admission policy and webhook (C8, `05` §2.5))** | — |
| IT-ADM-12 | Envelope rules in the VAP (*Revised 2026-12-10 r2–r5*) | — | — | **Withdrawn (2026-12-11 r7: not requested — admission policy and webhook (C8, `05` §2.5))** | — |
| IT-ADM-13 | Kind immutability (new) | — | — | **Withdrawn (2026-12-11 r7: not requested — admission policy and webhook (C8, `05` §2.5))** | — |
| IT-ADM-14 | Unlabelled ConfigMaps in `adc-objects` (new) | — | — | **Withdrawn (2026-12-11 r7: not requested — admission policy and webhook (C8, `05` §2.5))** | — |
| IT-ADM-15 | `adc-status` and `adc-secrets` protection (new) | — | — | **Withdrawn (2026-12-11 r7: not requested — admission policy and webhook (C8, `05` §2.5))** | — |
| IT-ADM-16 | ArgoCD and finalizers (new) | — | — | **Withdrawn (2026-12-11 r7: not requested — admission policy and webhook (C8, `05` §2.5))** | — |
| IT-ADM-17 | Endpoint envelopes (new r2–r5) | — | — | **Withdrawn (2026-12-11 r7: not requested — admission policy and webhook (C8, `05` §2.5))** | — |
| IT-ADM-18 | r6 invariants at admission (new r6) | — | — | **Withdrawn (2026-12-11 r7: not requested — admission policy and webhook (C8, `05` §2.5))** | — |

### 3.7 Runtime Adapter ↔ agentgateway egress with real traffic — IT-EGW

*Revised 2026-12-11 r7:* rows depending on SP-01, SP-02, SP-03, SP-07 and SP-19 are blocked; rule precedence (IT-EGW-04): most specific wins (`00` §19.6 Q-49); gateway-token rotation, TLS options and access-log rows withdrawn.
*Revised 2026-12-12 round 8 (`00` §20.5):* rule precedence is moot — IT-EGW-04 now tests default allow (no rules) vs default deny (rules) per origin and the Connection's one credential on every origin. *(Revised 2026-12-16, `00` §31:)* and each origin's own credential on that origin only.
*(2026-12-12 G1 egress, SP-01, SP-02, SP-03, SP-19, SP-39:)* IT-EGW-06, -07, -15, -17, the query variant of IT-EGW-09 and the Basic part of IT-EGW-18 are unblocked; their expected results below come from the spike results (`test/spikes/<sp-id>/RESULTS.md`). IT-EGW-10 stays with SP-07.
*(Revised 2026-12-14, owner decision A6, `00` §25; SP-A6:)* no gateway token: every Connection is reached at `http://adc-egress-<c>.<console-ns>.svc.cluster.local:8080/<o>/…` (one Service per Connection, `06` §2.3) and isolation is the agent's EgressPolicy grant; IT-EGW-06, -07, -15 rewritten; in the other rows read `/c/<c>/<o>/…` as that URL. Direct probes no longer copy a token: the `probe` Pod calls the Connection Service directly (possible because no NetworkPolicy restricts the Gateway's pods, `09` A-75).

Harness: T3. `echo-origin` (`echo-a.test`, `echo-b.test`, `echo-c.test`, served with a test CA
trusted by the test platform — *r7:* `tls.caBundleRef` withdrawn) and the 08 §4.5 Connections. **Direct probes** use a `probe` Pod in
`adc-runtime` that copies a Runtime Agent's gateway token from its materialised Secret (test RBAC
only) and calls the gateway directly — this isolates agentgateway behaviour from kagent
injection. **Agent probes** use a Runtime Agent backed by `stub-llm` `#script:http` and exercise
the kagent EgressPolicy injection (*was blocked by SP-02; unblocked 2026-12-12 G1*). Primary assertion for "denied" is the
absence of an `echo-origin` record (08 §2.3).

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-EGW-01 | Allowed path and method | T3 | direct probe as `at-beta-stub-a`: `GET /c/echo-a-items/<o>/items/1` | 200; `echo-origin` record: Host `echo-a.test`, path `/items/1`, `Authorization: Bearer <echo-a-token canary>`; **no** `X-ADC-Gateway-Token` header; `traceparent` present | FR-092, FR-094; 06 §2.3/§2.4 *(Revised 2026-12-14, owner decision A6, `00` §25: URL `http://adc-egress-echo-a-items.<console-ns>.svc.cluster.local:8080/<o>/items/1`; no token, so a direct probe needs no copied token.)* |
| IT-EGW-02 | Path deny | T3 | `GET /c/echo-a-items/<o>/admin` ; `GET …/itemsX` (segment-wise prefix) | 404; no record | FR-091, FR-092; DM-Q-4 |
| IT-EGW-03 | Method deny | T3 | `DELETE …/items/1`; `PUT /items` | 404/405; no record | FR-092 |
| IT-EGW-04 | Default allow / default deny per origin, a credential per origin (*Rewritten 2026-12-12 round 8, `00` §20.5*; was "Most specific rule wins", r7 third set; *revised 2026-12-16, `00` §31:* was "one credential per Connection") | T3 | Connection `echo-a-mixed` with two origins: `open` → `echo-a.test` with **no rules** and credential token A, `ruled` → `echo-c.test` with one rule `GET /items` and credential token C (*2026-12-16; r8: token A on the Connection*); direct probe as an attached agent: `DELETE /c/echo-a-mixed/open/anything/x`, `GET …/ruled/items/1`, `GET …/ruled/admin`, `POST …/ruled/items`; then remove the last rule of `ruled` (new commit synced) and repeat `GET …/ruled/admin` | `open`: 200, record on `echo-a.test` with `Authorization: Bearer <token A>` (every method and path allowed); `ruled`: `/items/1` 200 with token C, `/admin` and `POST /items` 404 / no record (default deny); after removing the last rule `GET …/ruled/admin` 200 with token C (default allow again). Each origin sees only its own token: A only on `echo-a.test`, C only on `echo-c.test` (*2026-12-16, `00` §31; r8: token A on both origins*). *(Former expectation — tokens A/C/D chosen by the most specific of `/items`, `/items/special`, Exact `/items/x` (`00` §19.6 Q-49): Withdrawn (2026-12-12 round 8, `00` §20.5: no per-rule credentials, no exact match).)* | FR-092, FR-094; `00` §20.5, §31 |
| IT-EGW-05 | Same origin, different Connections and credentials | T3 | `at-alpha` agent: `/c/echo-a-items/…/items` and `/c/echo-a-admin/…/admin/x` | records show token A and token B respectively | inputs §1; FR-093; AC-EGRESS-06 (cause) |
| IT-EGW-06 | Per-agent Connection isolation by hostname (*Rewritten 2026-12-14, owner decision A6, `00` §25*; was: per-agent gateway token authorisation) | T3 | agent probe as `at-beta-stub-a`: `GET http://adc-egress-echo-a-admin.<console-ns>.svc.cluster.local:8080/<o>/…` (`echo-a-admin` not attached to `at-beta`); raw request to its granted `adc-egress-echo-a-items…` address with `Host:` / absolute target naming `adc-egress-echo-a-admin…`; control: `at-alpha-stub-a` (attached) on the same URL | non-attached hostname: `bad address` (does not resolve), no `echo-origin` record; spoofed `Host` / target: `403 actor egress policy denied`, no record; control: 2xx with the Connection credential (SP-A6 b1, x1–x5, a1). | ADR-003; T-06; FR-091, FR-106 |
| IT-EGW-07 | Attach / detach without restart (*Rewritten 2026-12-14, owner decision A6*) | T3 | add `echo-a-admin` to `at-beta`; remove it | After the attach is synced (destination `http://adc-egress-echo-a-admin.<console-ns>.svc.cluster.local:8080` added to `at-beta-stub-a-egress`), the agent reaches it (2xx, origin record) within `Tc_route`; after the detach the hostname no longer resolves and there is no record (SP-A6 l1/l2: ≈ 8 s); no agent or Gateway pod restart (`restartCount` unchanged). | FR-101, FR-074; 06 §4 |
| IT-EGW-08 | Agent cannot override injected credential | T3 | probe sends its own `Authorization: Bearer attacker` and `X-Forwarded-Host` | origin receives its own origin's credential only (*per origin, 2026-12-16, `00` §31*); spoofed host ignored | FR-094; NFR-003 |
| IT-EGW-09 | Injection methods (*Revised 2026-12-11 r7*) | T3 | bindings: `Bearer {{value}}`; custom header `X-Api-Key: {{value}}`; `token {{value}}`; `Basic {{value}}` with a Credential holding the already-encoded value; `in: query` | headers as configured; the value is injected exactly as stored (*r7 third set:* basic-auth and `basicUsername` cases withdrawn, DM-Q-24 design default); query → route not generated + `NotSupported` condition until V-7 (SP-19) *r7:* query-parameter variant *was blocked on SP-19 (V-7)*; *(2026-12-12 G1, SP-19 — unblocked; `in: query` is offered, `09` A-56, `00` §26.2 item 3:)* binding `in: query`, name `api_key`, format `{{value}}`: the origin receives `?…&api_key=<form-urlencoded stored value>` appended last, a client-sent `api_key` removed (never duplicated), no `Authorization` added; the "route not generated + `NotSupported`" expectation is dropped; SigV4 variant blocked on SP-06 (GAP-19) — *post-MVP (2026-12-12 r9, `00` §21.9: SigV4-signed Connections and SP-06 deferred); not run for the MVP*. | FR-090; DM-INV-14; GAP-13 |
| IT-EGW-10 | Credential rotation picked up (*Revised 2026-12-11 r7*) | T3 | rotate `echo-a-token` | ~~Blocked on SP-07 (GAP-20)~~ *(written 2026-12-12 G1, SP-07:)* after sync and the ESO update of `adc-cred-echo-a-token`, `echo-origin` records the new value within `Tc_rotate` (agentgateway-side) on requests of a running and of a new A2A context alike (the Connection credential is injected by agentgateway, not by kagent) and not the old value after that; the `adc-egress` proxy Pod and `kagent-default` are not restarted | UC-14; GAP-20 (SP-07) |
| IT-EGW-11 | Gateway token rotation with grace | — | — | **Withdrawn (2026-12-11 r7: not requested — gateway-token rotation)** | — |
| IT-EGW-12 | TLS origination | — | — | **Withdrawn (2026-12-11 r7: not requested — TLS origination options (`tls.caBundleRef`))** | — |
| IT-EGW-13 | Path normalisation / traversal | T3 | `/c/echo-a-items/<o>/items/../admin`, `%2e%2e`, `//admin`, `/c/echo-a-items/../echo-a-admin/…`, encoded slash `%2F` | either normalised to an allowed path within the same Connection or denied; never reaches `/admin` with Connection A's credential and never reaches another Connection's route with the caller's token | FR-091; NFR-003 |
| IT-EGW-14 | No cross-host redirect following | T3 | origin returns `302 Location: https://echo-b.test/x` | 302 relayed to agent; gateway does not follow; no record on `echo-b.test` | GAP-12 |
| IT-EGW-15 | kagent EgressPolicy blocks bypass (agent probe) (*Rewritten 2026-12-14, owner decision A6*) | T3 | `stub-llm` script: agent calls `https://echo-b.test/` directly, the Gateway's own Service `http://adc-egress.<console-ns>…:8080`, and its granted Connection URL `http://adc-egress-echo-a-items.<console-ns>.svc.cluster.local:8080/<o>/items/1` | Direct call and the Gateway's own Service: `bad address` or `403 actor egress policy denied`, no `echo-origin` record; the granted URL: 200, origin record with the Connection credential; an `Authorization` set by the agent is replaced by the Connection credential (SP-A6 a1, a2, b1–b4). *(Former header/token expectations withdrawn 2026-12-14, A6.)* | ADR-003; FR-091 |
| IT-EGW-16 | Access log for denials | — | — | **Withdrawn (2026-12-11 r7: not requested — egress access-log metrics, FR-153)** | — |
| IT-EGW-17 | Inference path independent of Connections and of agentgateway (*Revised 2026-12-10 r6*) (*Revised 2026-12-11 r7*) | T3 | Worker with zero Connections calls `stub-llm` (Model endpoint = `stub-llm`, Anthropic and OpenAI mode; OpenAI mode post-MVP, `00` §21.8) *(2026-12-12 G1, SP-03: also a Worker with ≥ 1 Connection, i.e. a Runtime Agent with `egressPolicyRefs`; each agent also probes an arbitrary origin)* | *(Unblocked 2026-12-12 G1, SP-03; was: blocked on SP-03 (GAP-17, V-13).)* Both tasks COMPLETED with `stub-llm`'s scripted answer; `stub-llm` records `POST /v1/messages` with `x-api-key` equal to the Model credential's value (matched by hash), arriving from Substrate's egress, not from `adc-egress`; the arbitrary origin is denied (no record). `stub-llm` over HTTPS with the test CA: `06` V-42. | FR-053; `00` §14.2, §18.2; GAP-17 (SP-03) |
| IT-EGW-18 | GitRepository derived route and credential schemes (new 2026-12-12 r8, `00` §20.6, §20.7, §20.11, §20.12) | T3 (Gitea over HTTPS) | GitRepository `gt-repo` with `url: https://gitea.test/org/repo` (no `.git`) attached to `at-beta`; Gitea tokens: read-only and read-write. As `at-beta-stub-a`: `git ls-remote`, `git clone`, `git push` through `$GW/c/gt-repo/git/org/repo`; `GET …/git/org/other/info/refs`; `PUT …/org/repo/x`; schemes (a) `bearer`, (b) `header` with a custom header accepted by Gitea, (c) `basic` + username | (a)/(b): ls-remote and clone succeed with either token; push succeeds with the read-write token and is refused **by Gitea** (not by the gateway) with the read-only token; `org/other` and `PUT` → 404 at the gateway with no Gitea record; the injected header seen by Gitea matches the scheme. (c) *(Unblocked 2026-12-12 G1, SP-39; was: blocked on SP-39 (V-34).)* Gitea receives `Authorization: Basic base64(<username>:<stored token>)` on `GET …/info/refs` and `POST …/git-upload-pack` / `git-receive-pack`, no `X-ADC-Git-Token`; an `Authorization` sent by the agent is overwritten; ls-remote, clone and push behave as in (a)/(b) (end to end with a real git server is `06` V-40). | FR-213, FR-214, FR-217; 06 §3.5; AC-GITREPO-11 (cause) |

#### 3.7.1 Per-Model LLM route with real traffic — IT-LLM — Withdrawn

All rows **Withdrawn (2026-12-10 r2–r5: the per-Model LLM route, per-Model gateway keys and the
Helm reasoning flag are withdrawn — kagent calls the provider directly and the only effort
value is `default`, which sends nothing, `00` §14.2, §15.4; GAP-01)**. `stub-llm` strict
thinking mode (I-40) is no longer needed. *Revised 2026-12-10 r6:* the withdrawal is final —
inference is not routed through agentgateway, **not even as a future option** (`00` §18.2);
effort choices now come per model from Helm `models.available[]` and map to kagent ModelConfig
fields (OpenAI `reasoningEffort`, IT-RAG-49…51; Anthropic only `default`, GAP-01).

| ID | Former purpose | Now covered by |
|---|---|---|
| IT-LLM-01 | Gateway key authentication | — (no gateway key) |
| IT-LLM-02 | Provider key replacement | IT-EGW-17, IT-RAG-01 (provider key in ModelConfig) |
| IT-LLM-03 | Flag on: adaptive thinking + effort injected | — (r6: OpenAI effort via ModelConfig `reasoningEffort`: IT-RAG-49/51; Anthropic effort values deferred to the upstream kagent PR, GAP-01) |
| IT-LLM-04 | Flag off: nothing injected | IT-RAG-02 (effort `default` sends nothing — single golden) |
| IT-LLM-05 | Effort `none` | IT-RAG-02; r6: OpenAI `none` as a listed choice: IT-RAG-49 (variant) |
| IT-LLM-06 | Path handling | — |
| IT-LLM-07 | Thinking-block round trip | — (SP-22 withdrawn) |
| IT-LLM-08 | Effort change propagates | — (r6: ModelConfig field change, IT-RAG-49/50, IT-CTRL-18) |
| IT-LLM-09 | Claude-family harness through the route | — (no Claude profile) |
| IT-LLM-10 | Gateway key rotation | — |
| IT-LLM-11 | Direct provider access denied | — (direct provider access is the design) |
| IT-LLM-12 | Token usage and spans | IT-TEL-09 (kagent spans, GAP-21) |
### 3.8 InvocationService ↔ kagent A2A — IT-A2A — Withdrawn

All rows **Withdrawn (2026-12-10: C9/C10 withdrawn — the console does not invoke agents; callers
use A2A directly through the Inbound Auth Proxy, `00` §13.6)**. Re-homing:

| ID | Former purpose | Now covered by |
|---|---|---|
| IT-A2A-01 | Sync | IT-PROXY-17 |
| IT-A2A-02 | SSE relay | IT-PROXY-18 |
| IT-A2A-03 | Streaming overhead (NFR-043) | — (NFR-043 withdrawn with the console invocation path; proxy overhead measured in IT-PROXY-18) |
| IT-A2A-04 | Async with push | IT-PROXY-19 (push config is a caller concern, GAP-11) |
| IT-A2A-05 | Async polling fallback | IT-PROXY-19 |
| IT-A2A-06 | Sync timeout | — (caller concern) |
| IT-A2A-07 | Stream cancel | — (caller sends `CancelTask` through the proxy; covered by pass-through in IT-PROXY-17) |
| IT-A2A-08 | Client disconnect continues task | — (kagent behaviour; not a console contract) |
| IT-A2A-09 | Session busy | IT-PROXY-27 |
| IT-A2A-10 | Identity forwarding | IT-PROXY-23 |
| IT-A2A-11 | Webhook principal | IT-PROXY-23 |
| IT-A2A-12 | Runtime failure | — (passed through unchanged) |
| IT-A2A-13 | Not-ready agent | IT-PROXY-24 (route absent → 404 / upstream 503) |
| IT-A2A-14 | A2A port isolation | IT-PROXY-25 |
| IT-A2A-15 | Recent invocations | — (no history; GAP-22 withdrawn) |

### 3.9 Webhook Receiver (C11) — IT-WR — Withdrawn

All rows **Withdrawn (2026-12-10: C11 withdrawn — webhook verification and dispatch moved to
the Inbound Auth Proxy C17, `00` §13.6)**. Every row is still valid in substance and is
re-homed: IT-WR-NN → **IT-PROXY-NN** (NN = 01…16) with the revisions noted there; *revised 2026-12-10 r2–r5:* IT-PROXY-06, -14 and -15 are withdrawn and their content moved as listed.

| ID | Former purpose | Now covered by |
|---|---|---|
| IT-WR-01 | Valid HMAC dispatch | IT-PROXY-01 |
| IT-WR-02 | Invalid / missing / tampered signature | IT-PROXY-02 |
| IT-WR-03 | Delivery-ID replay | IT-PROXY-03 (withdrawn r6: redelivery → IT-IGW-07; fallback Conditional IT-PROXY-52) |
| IT-WR-04 | Timestamp replay window | IT-PROXY-04 |
| IT-WR-05 | Unknown targets, no leakage | IT-PROXY-05 |
| IT-WR-06 | Helm-default Webhook ID | — (withdrawn: IT-PROXY-06) |
| IT-WR-07 | Payload mapping | IT-PROXY-07 (withdrawn r6: IT-IPG-02, IT-IGW-04/05) |
| IT-WR-08 | Body size | IT-PROXY-08 |
| IT-WR-09 | Failure rate limit | IT-PROXY-09 |
| IT-WR-10 | Secret rotation overlap | IT-PROXY-10 |
| IT-WR-11 | Config reload without restart | IT-PROXY-11 |
| IT-WR-12 | Runtime unavailable | IT-PROXY-12 |
| IT-WR-13 | Readiness | IT-PROXY-13 |
| IT-WR-14 | Target Runtime Agent | IT-PROXY-38 (one Runtime Agent per path, no fan-out) |
| IT-WR-15 | header-token mode | IT-PROXY-40 (`bearer-token` Endpoints) |
| IT-WR-16 | Independence from console | IT-PROXY-16 |

### 3.9.1 Inbound Auth Proxy (C17) — IT-PROXY (new 2026-12-10; *rewritten r2–r5; revised r6: authentication only*)

*Revised 2026-12-11 r7:* rate limits, concurrency limit, replay window, rotation overlap, proxy spans/metrics, P5 status for console conditions and the D-Q-39 fallback rows are withdrawn; T3 parts behind agentgateway/kagent are blocked on SP-31/SP-32/SP-35/SP-36 *(2026-12-12 G1: SP-32/SP-35/SP-36 done; SP-31 remains)* *(2026-12-14 G2: SP-31, SP-23 and the SP-07 proxy part done; no IT-PROXY row is blocked)*.

Harness: T1 = proxy in-process with fake informers (routing table + label-selected Secrets),
`fake-a2a` as the `adc-ingress` upstream (records the raw request target), fake clock; T3 = Helm
release with the side ingress Gateways `adc-internal` / `adc-edge` → `adc-inbound` (proxy
Service; ports 8080 internal, 8081 external, 9090 ops) → `adc-ingress` (agentgateway) → kagent
A2A; `hook-sender`, `a2a-caller`, `stub-dns` and `agent-recorder` stubs (08 §3.3); install
variant R puts `agent-recorder` behind `adc-ingress` in place of the kagent A2A backend (§1.2).
Fixture Endpoints of 08 §4: `ep-open` (internal), `ep-hook` and `ep-bearer` (both sides),
`ep-bearer-2` (internal), `ep-off` (disabled); Workers `at-alpha`, `at-beta`, `at-hook`. Base
URLs `https://agents.int.adc.test` (internal) and `https://agents.adc.test` (external).

*Revised 2026-12-10 r2–r5:* the URL is `<base>/<endpoint>/<worker>-<model>[<rest>][?query]` on
both sides; callers are authenticated per Endpoint type on both sides (`open`, `webhook`,
`bearer-token`); one Runtime Agent per request (no fan-out); the mode is chosen per request
within what the type allows. Webhook paths `/webhooks/<connection>/<id>`, the agent prefix, the
internal caller header and the external deny-all are withdrawn. Status order (04 §3.17):
404 (path / Endpoint / side) → 413 → 401 → 404 (subscription) → 400/405 (mode) (*r7 third set:* 413 and 400 withdrawn). Problem bodies
from the proxy carry only `type`, `title`, `status`, `traceId` (400 also `reason`).
IT-PROXY-01…16 are the re-homed IT-WR rows.

*Revised 2026-12-10 r6 (`00` §18.3, §18.8; 04 §3.17, §4.3.5; 06 §6.4):* the proxy does
**authentication only**: path split, Endpoint enabled on the side, 1 MiB limit for **every**
Endpoint type (*withdrawn r7 third set, `00` §19.6*), per-type authentication, subscription check, header stripping (FR-191),
identity JWT and **verbatim** forwarding of `/<e>/<a><rest>?<query>` and the unchanged body to
`adc-ingress`. The proxy's own order is **404 → 413 → 401 → 404** (*r7 third set:* **404 → 401 → 404**); it parses no body and
produces no `400`, `405` or `202` (problem bodies: `type`, `title`, `status`, `traceId` only).
Mode enforcement, webhook conversion, the `202 {taskId}` answer and the rewrite to kagent are
agentgateway policies generated by C7 — tested by IT-IPG (goldens) and IT-IGW (T3 traffic).
In T1 `fake-a2a` stands in for `adc-ingress` only as a **recording upstream** (raw target,
headers, body; scripted statuses incl. agentgateway-like `400`/`202`/`404`/`429` to prove
pass-through). Withdrawn r6: IT-PROXY-03, -07, -20, -34, -44, -45, -47; proxy-side fallback
behaviour is kept as **Conditional (D-Q-39)** rows IT-PROXY-52…54 (*withdrawn r7, A-40*); new auth-only rows
IT-PROXY-55…60. T3 install variant **I2** (two proxy instances, internal / external) runs
IT-PROXY-37, -59 and IT-EDGE-01.

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-PROXY-01 | Valid HMAC delivery (← IT-WR-01; *Revised 2026-12-10 r6*) (*Revised 2026-12-11 r7*) | T1 + T3 | `hook-sender valid` to `https://agents.adc.test/ep-hook/at-hook-stub-a` (P1, external) and to the internal URL | T1: exactly one upstream request `POST /ep-hook/at-hook-stub-a` to `fake-a2a` with the **raw body unchanged** (byte-identical), signature header stripped, identity JWT `sub=endpoint:ep-hook`; the upstream's scripted `202 {"taskId":"t1"}` passed through unchanged; T3: caller receives agentgateway's `202 {taskId}` (conversion: IT-IGW-04); `at-hook-stub-b` receives nothing. *(Proxy-built `202 {taskId, traceId}` and proxy-side `SendMessage` construction: Withdrawn (2026-12-10 r6: proxy is authentication only, `00` §18.3).)* *r7:* proxy part only; the response produced behind agentgateway is **blocked on SP-35 / SP-32** *(2026-12-12 G1: unblocked — `202 {"taskId"}` from agentgateway, IT-IGW-04)*; signature: Standard Webhooks v1 (Q-50), `webhook-signature` stripped; GitHub format: IT-WV-09. | FR-172, FR-180; P1; UC-10; AC-ENDPOINT-10 (cause) |
| IT-PROXY-02 | Invalid / missing / tampered signature (*Revised 2026-12-11 r7*) | T1 | modes `wrong-secret`, `missing-signature`, `tampered-body`, signature of `ep-hook-secret` sent to another webhook Endpoint | 401 `unauthenticated` problem with only `type,title,status,traceId`; no upstream call | FR-172, FR-173 |
| IT-PROXY-03 | Delivery-ID dedupe (← IT-WR-03) | — | — | **Withdrawn (2026-12-10 r6: no delivery-id dedupe in the MVP — not expressible in agentgateway, `06` GAP-38; redelivery creates a new task: IT-IGW-07; proxy-side dedupe: Conditional (D-Q-39) IT-PROXY-52)** | — |
| IT-PROXY-04 | Timestamp replay window (← IT-WR-04; *Revised 2026-12-10 r2–r5*) | — | — | **Withdrawn (2026-12-11 r7: not requested — timestamp replay window, A-21)** | — |
| IT-PROXY-05 | Unknown targets, no leakage (← IT-WR-05; *Revised 2026-12-10 r2–r5*) | T1 | unknown Endpoint; disabled `ep-off`; `ep-bearer-2` on the external listener; one path segment only; known `ep-open` + unknown Runtime Agent; `ep-open` + Worker not subscribed (`at-hook-stub-a`) | 404 `notFound` with byte-identical bodies (except `traceId`); median latency difference between unknown-Endpoint and known-Endpoint-unknown-agent cases < 1 ms over 2 000 requests; 404-vs-401 distinguishability for known Endpoints accepted (`00` §13.10) | FR-179; UC-10 3a; `00` §13.10; AC-ENDPOINT-08/17 (cause) |
| IT-PROXY-06 | Helm-default Webhook ID (← IT-WR-06) | — | — | **Withdrawn (2026-12-10 r2–r5: Webhook IDs and Helm-default webhooks withdrawn, `00` §14.1; every Runtime Agent is addressed by its id under an Endpoint)** | — |
| IT-PROXY-07 | Delivery conversion end to end (← IT-WR-07) | — | — | **Withdrawn (2026-12-10 r6: the webhook → A2A 1.0 `SendMessage` conversion is the generated agentgateway policy `<a>-ep-<e>-webhook`, `00` §18.3, 04 §4.2.16; re-homed: IT-IPG-02 (golden), IT-IGW-04/05 (T3 traffic, incl. `stub-llm` receiving the message text); proxy forwards the body unchanged: IT-PROXY-55; header stripping: IT-PROXY-56; fallback: Conditional (D-Q-39) IT-PROXY-54)** | — |
| IT-PROXY-08 | Body size (← IT-WR-08; *Revised 2026-12-10 r6*) | — | — | **Withdrawn (2026-12-11 r7 third set: all Endpoint payload limits removed, `00` §19.6)** | — |
| IT-PROXY-09 | Authentication failure rate limit (← IT-WR-09; *Revised 2026-12-10 r2–r5*) | — | — | **Withdrawn (2026-12-11 r7: not requested — authentication-failure rate limit)** | — |
| IT-PROXY-10 | Webhook secret rotation overlap (← IT-WR-10; *Revised 2026-12-10 r2–r5*) | — | — | **Withdrawn (2026-12-11 r7: not requested — webhook secret rotation overlap, A-15)** | — |
| IT-PROXY-11 | Config change without restart (*Revised 2026-12-11 r7*) | T3 | via the GitOps repo: subscribe a new Worker to `ep-hook`; create a new Endpoint; disable `ep-hook` | new routes served once the synced routing table is loaded (bound `Tc_sync + Tc_reload`); disabled → 404; proxy Pod restartCount 0. Changed Secret value: ~~blocked on SP-07 (GAP-20)~~ *(written 2026-12-14 G2, SP-07 proxy part:)* a changed `ep-bearer` token is used within `Tc_rotate` (proxy), old token `401`, restartCount 0; the value Secret deleted → `503` (`unavailable`) for that Endpoint only, re-created → served again without restart | FR-181 |
| IT-PROXY-12 | Runtime unavailable (← IT-WR-12; *Revised 2026-12-10 r2–r5*) | T1 | `fake-a2a` refuses connections; per Endpoint type | 503 `unavailable` with `Retry-After: 30`; outcome `unavailable`; never retried by the proxy | 04 §3.17 failure modes; UC-10 3d; AC-ENDPOINT-27 (cause) |
| IT-PROXY-13 | Readiness (← IT-WR-13; *Revised 2026-12-10 r2–r5*) | T1 | no routing table ever loaded / Secret cache not synced | P4 `/readyz` 503 on the ops port; P1–P3 requests 503; P5 `/status` 503 | P4, P5 |
| IT-PROXY-14 | Target Runtime Agent (← IT-WR-14) | — | — | **Withdrawn (2026-12-10 r2–r5: no target-Model selection — the caller addresses one Runtime Agent in the path, `00` §15.1; re-homed to IT-PROXY-38)** | — |
| IT-PROXY-15 | header-token mode (← IT-WR-15) | — | — | **Withdrawn (2026-12-10 r2–r5: token callers use `bearer-token` Endpoints — re-homed to IT-PROXY-40)** | — |
| IT-PROXY-16 | Independence from console (← IT-WR-16; *Revised 2026-12-10 r2–r5*) | T3 | scale `adc-console` to 0 (*r7:* no `adc-controller`, A-28); send a valid webhook to `ep-hook` and a bearer call to `ep-bearer` | 202 / 200; task runs (last loaded table keeps serving) | NFR-031; ADR-004; AC-ENDPOINT-25 (cause) |
| IT-PROXY-17 | Sync pass-through (*Revised 2026-12-10 r6*) (*Revised 2026-12-11 r7*) *(2026-12-12 G1, SP-36)* | T1 + T3 | `a2a-caller` `SendMessage` (no `returnImmediately`, header `A2A-Version: 1.0`) to `https://agents.int.adc.test/ep-bearer/at-beta-stub-a` with the token; also `GetTask`, `CancelTask` on the bare URL | response passed through unchanged (body bytes, status, JSON-RPC errors); T1: upstream target `/ep-bearer/at-beta-stub-a`, body byte-identical; T3: kagent received `POST /agents/adc-runtime/at-beta-stub-a` after agentgateway's rewrite (IT-IGW-01/02) *r7:* T1 part only; T3 kagent hop **blocked on SP-31 (V-24)** *(2026-12-12 G1: the SP-36 part is done — in variant R the recorder sees `POST /agents/adc-runtime/at-beta-stub-a`, no rest, no query)*. *(2026-12-14 G2, SP-31: T3 kagent hop unblocked — agentgateway's client span and kagent controller's server span show `POST /agents/adc-runtime/<a>` without the query, and kagent's answer reaches the caller unchanged.)* | P2; FR-180, FR-186; UC-23; AC-ENDPOINT-14, AC-INVOKE-15 (cause) |
| IT-PROXY-18 | SSE streaming pass-through (*Revised 2026-12-10 r2–r5*) (*Revised 2026-12-11 r7*) *(2026-12-12 G1, SP-30)* | T1 + T3 | `SendStreamingMessage` on `ep-bearer` and `ep-open` with `stub-llm #script:stream 50 200`; T3 on both sides (internal Gateway, `adc-edge`) | events relayed in order without buffering (first byte < 200 ms after upstream); stream closes when upstream closes; idle `inbound.proxy.streaming.idleTimeout` → closed; added p95 latency ≤ 50 ms; goleak clean; `adc_inbound_stream_ttfb_seconds` recorded *r7:* T1 part only; T3 through the ingress **blocked on SP-23 (V-19)** *(2026-12-12 G1: the SP-30 side is done — side Gateways and tunnel pass SSE unbuffered, `06` V-27)*. *(2026-12-14 G2, SP-23: T3 unblocked — through side Gateway, proxy and `adc-ingress` the events keep kagent's spacing on both sides and both Endpoint types (model deltas 1 s apart arrive 1 s ± 0.2 s apart), `Content-Type: text/event-stream`, chunked; the upstream receives exactly one `Authorization: Bearer <JWT>` with `sub: endpoint:<e>`.)* | P2; FR-186; GAP-30; V-27 (SP-30); AC-ENDPOINT-14, AC-INVOKE-17 (cause) |
| IT-PROXY-19 | Async and GetTask (*Revised 2026-12-10 r6*) (*Revised 2026-12-11 r7*) *(2026-12-12 G1, SP-32, SP-36)* | T3 | `SendMessage` with `configuration.returnImmediately: true` on `ep-bearer`; caller polls `GetTask` (JSON-RPC on the bare URL); variant: the same `GetTask` body sent to a `/tasks/<id>` remainder | Expected *(from SP-32)*: `SendMessage` + `returnImmediately` → HTTP 200, `result.task` with `id` and `TASK_STATE_SUBMITTED` (after the runtime's accept, ≈1 s); `GetTask {id}` on the bare URL → `WORKING`, then `TASK_STATE_COMPLETED` with `artifacts`. Variant `/tasks/<id>` remainder: agentgateway drops the remainder (SP-36), so kagent answers the `GetTask` body exactly as on the bare URL. | P2; GAP-11, GAP-35; UC-22; I-28; AC-INVOKE-16 (cause) |
| IT-PROXY-20 | Agent card rewrite | — | — | **Withdrawn (2026-12-10 r6: the agent card is not routed through Endpoints in the MVP — agentgateway rules are `POST`-only, 04 D-Q-42, `06` §6.6, I-06-23; card requests → agentgateway 404: IT-IGW-08; open question 04 I-33 / §8 I-61)** | — |
| IT-PROXY-21 | External agent calls rejected | — | — | **Withdrawn (2026-12-10 r2–r5: the external side serves Endpoints by type like the internal side, `00` §14.1; D-Q-21 withdrawn — re-homed to IT-PROXY-37/40/42)** | — |
| IT-PROXY-22 | Webhooks only on the external listener | — | — | **Withdrawn (2026-12-10 r2–r5: a `webhook` Endpoint is served on each enabled side, `00` §14.1; D-Q-20 withdrawn — re-homed to IT-PROXY-37)** | — |
| IT-PROXY-23 | Identity strip and forward (*Revised 2026-12-10 r2–r5*) (*Revised 2026-12-11 r7*) *(2026-12-12 G1, SP-05)* | T1 + T3 | bearer call with a forged identity JWT and `X-User-Id`; webhook call; open call | Expected *(from SP-05)*: the forged `Authorization` JWT (`sub: endpoint:other`) and `X-User-Id` are removed; kagent creates the task under the principal of `endpoint:ep-bearer` (span attribute `user.id` = `b64url("trusted-proxy:<iss>").b64url("endpoint:ep-bearer")`, or `GetTask` with another Endpoint's identity → `-32001`); webhook and open calls get their own Endpoint's principal likewise; a second Endpoint's identity sees an empty `ListTasks`. | IT-IDF-01/02; GAP-18, GAP-36; SP-05; AC-AUDIT-09 (cause) |
| IT-PROXY-24 | Unknown agent and segment prefix (*Revised 2026-12-10 r2–r5*) | T1 | on `ep-bearer` with a valid token: `/<e>/nope`; `/<e>/at-beta` (Worker name only); `/<e>/at-beta-stub-a-x`; Worker deleted after `Tc_reload` | 404 for each (byte-identical body); never routed to a different Runtime Agent | P2; IT-RT-07; FR-179 |
| IT-PROXY-25 | Bypass prevention (*Revised 2026-12-10 r2–r5*) | T3 | Pod in `default` calls kagent A2A port and `adc-ingress` directly; calls `adc-inbound:8081` (external listener) from inside the cluster; `adc-inbound-proxy` Pod calls `adc-ingress` | denied/timeout (NetworkPolicy, Calico); external listener only reachable from the external ingress Gateway; proxy succeeds | GAP-18; R-03; §7.2; AC-INVOKE-21 (cause) |
| IT-PROXY-26 | Concurrency limit (*Revised 2026-12-10 r2–r5*) | — | — | **Withdrawn (2026-12-11 r7: not requested — concurrency limit, A-18)** | — |
| IT-PROXY-27 | Session busy pass-through | — | — | **Withdrawn (2026-12-11 r7: not requested — session-busy pass-through characterisation)** | — |
| IT-PROXY-28 | Broken table keeps old routes (*Revised 2026-12-11 r7*) | T1 | load a routing table with invalid YAML | old routes keep serving; load error logged | IT-RT-02; FR-181 |
| IT-PROXY-29 | Missing Secret delays swap (*Revised 2026-12-10 r2–r5*) | T1 | new `bearer-token` Endpoint whose Secret is not yet materialised | new Endpoint answers 404 (table not applied) or 503 (applied, I-48) until the Secret is cached; existing Endpoints unaffected | IT-RT-04; I-48 |
| IT-PROXY-30 | Ingress routes (*Revised 2026-12-10 r2–r5*) | T3 | inspect `adc-ep-*` HTTPRoutes on `adc-internal` and `adc-edge`; console UI/API host | only `<basePath>/<e>` prefixes of enabled sides routed to `adc-inbound:8080` / `:8081`; console UI/API routed separately; no route to `adc-inbound:9090` | 06 §6.2; 04 §7.2 |
| IT-PROXY-31 | Forwarded headers and client IP (*Revised 2026-12-10 r6*) | — | — | **Withdrawn (2026-12-11 r7: not requested — forwarded-header / client-IP handling for rate limits)** | — |
| IT-PROXY-32 | No secrets in logs (*Revised 2026-12-10 r2–r5*) | T1 + T3 | run the IT-PROXY suite with canaries (bearer tokens, webhook secrets, signing key, body canary) | proxy logs/spans contain no secret, no body, no token, no signing key; JWTs never logged; source IP only as `source_ip_hash` | NFR-001 |
| IT-PROXY-33 | Spans and metrics (*Revised 2026-12-10 r6*) | — | — | **Withdrawn (2026-12-11 r7: not requested — proxy spans and metrics, FR-153)** | — |
| IT-PROXY-34 | Replica dedupe | — | — | **Withdrawn (2026-12-10 r6: no dedupe in the MVP, `06` GAP-38; per-replica behaviour of the fallback dedupe: Conditional (D-Q-39) IT-PROXY-52)** | — |
| IT-PROXY-35 | Zero-Model Worker (*Revised 2026-12-10 r2–r5*) | T1 | Worker with zero Models subscribed to `ep-bearer` | every `<e>/<w>-*` path → 404 (no route) | FR-073; DM-INV-38 |
| IT-PROXY-36 | requireCallerHeader | — | — | **Withdrawn (2026-12-10 r2–r5: internal caller header withdrawn with `CallerAuthenticator`, `00` §14.1)** | — |
| IT-PROXY-37 | Side enforcement (new r2–r5) (*Revised 2026-12-11 r7*) | T1 + T3 | `ep-bearer-2` (internal only) on the external listener; `ep-bearer` on both; a request carrying the internal base path on the external listener | 404 / served on both / 404; T3: the external hostname has no route for `ep-bearer-2` (ingress 404) and a direct call to `adc-inbound:8081` is also 404 *r7:* DM-INV-37 dropped. | 04 §3.17 step 2; FR-174 |
| IT-PROXY-38 | One Runtime Agent per request, no fan-out (new r2–r5; ← IT-PROXY-14) | T1 + T3 | `at-alpha` (Models `stub-a`, `stub-b`) and `at-beta` subscribed to `ep-bearer`; 100 calls to `/ep-bearer/at-alpha-stub-a`, 100 webhook deliveries to `/ep-hook/at-hook-stub-b` | `fake-a2a`/kagent sees exactly one upstream request per call, all for the addressed Runtime Agent; no request for `at-alpha-stub-b`, `at-beta-*` or `at-hook-stub-a` (`stub-llm` records per agent) | FR-178; DM-INV-38; `00` §15.1; AC-ENDPOINT-09 (cause) |
| IT-PROXY-39 | Subscription 404 after authentication (new r2–r5) | T1 | `ep-bearer` + `at-hook-stub-a` (not subscribed): (a) valid token; (b) wrong token; (c) no token | (a) 404 (identical body to unknown Endpoint); (b), (c): 401 — authentication (4a) precedes the subscription check (4b) (proposed by design; 08 `ORDER_404_401` = `401`; I-46 resolved) | 04 §3.17 steps 4a/4b; FR-179; 08 I-23; AC-ENDPOINT-17 (cause) |
| IT-PROXY-40 | Bearer-token authentication (new r2–r5; ← IT-PROXY-15) | T1 + T3 | `ep-bearer` with `Authorization: Bearer <ep-bearer-token>`; the token of `ep-bearer-2`; no header; `Basic`; token in a query parameter | 200; 401; 401; 401; 401 (query never accepted); no upstream call for 401s; `Authorization` stripped before forwarding | FR-172, FR-173; P2; AC-ENDPOINT-12/16 (cause) |
| IT-PROXY-41 | Bearer token rotation (new r2–r5) (*Revised 2026-12-11 r7*) | T3 | E15 rotate `ep-bearer-token` (a) with overlap 60 s, (b) without | ~~Blocked on SP-07 (GAP-20)~~ *(written 2026-12-14 G2, SP-07 proxy part; variant (a) "with overlap 60 s" is stale — rotation overlap withdrawn, A-15 — only (b) runs:)* the new token is accepted and the old one gets `401` within `Tc_rotate` (proxy); no window in which both or neither are accepted beyond one in-flight request; proxy Pod restartCount 0 | FR-176; UC-14; AC-ENDPOINT-24 (cause) |
| IT-PROXY-42 | Open Endpoint (*Revised 2026-12-11 r7*) | T1 + T3 | `ep-open` without any credential; with a random `Authorization` | forwarded for both (no authentication; the header is stripped) | FR-172; DM-INV-33 |
| IT-PROXY-43 | Full status-order matrix (new r2–r5; *Revised 2026-12-10 r6*) (*Revised 2026-12-11 r7 third set*) | T1 | table-driven over every combination of {path: <2 segments / unknown Endpoint / disabled / wrong side / ok} × {auth: ok / bad} × {route: subscribed / not} × {body form: JSON-RPC A2A / other / invalid JSON} × {method: POST / GET}, for each type | first failing check wins in the order **404 (step 1/2) → 401 → 404 (4b)** (*r7 third set:* 413 withdrawn); `open` never yields 401; problem bodies minimal; zero upstream calls for every proxy non-2xx; every request passing all four checks is forwarded regardless of body form and method (the proxy produces no 400/405). *(Mode dimension and proxy 400 `modeNotAllowedForEndpointType` / 405 `methodNotAllowed`: Withdrawn (2026-12-10 r6: agentgateway policy — caller-visible order incl. the 400: IT-IGW-10).)* | 04 §3.17 steps 1–5, §4.3.5; 06 §6.4; FR-179 |
| IT-PROXY-44 | Webhook mode enforcement (new r2–r5) | — | — | **Withdrawn (2026-12-10 r6: mode enforcement is the generated agentgateway webhook policy, `00` §18.3, 04 §4.2.16; re-homed: IT-IPG-02 (golden), IT-IGW-03 (400 for every A2A 1.0 method, incl. `SendMessage` with `returnImmediately`, `06` I-06-27), IT-IGW-08 (non-POST); fallback: Conditional (D-Q-39) IT-PROXY-54, IT-MODE)** | — |
| IT-PROXY-45 | Webhook → 202 with task id; accept-timeout fallback (new r2–r5) | — | — | **Withdrawn (2026-12-10 r6: the `202 {taskId}` is shaped by the agentgateway webhook policy — re-homed to IT-IGW-04 (incl. the p95 ≤ 2 s bound of NFR-044 and the record of kagent's path, SP-32 / V-25); the accept timeout with a proxy-generated delivery id is not expressible in agentgateway (GAP-38): Conditional (D-Q-39) IT-PROXY-53)** | — |
| IT-PROXY-46 | Verbatim path and query pass-through (new r2–r5; *Revised 2026-12-10 r6*) (*Revised 2026-12-11 r7*) *(2026-12-12 G1, SP-36)* | T1 + T3 | targets of AC-ENDPOINT-15: `/ep-open/review-alpha/tasks/42?x=1&y=2`; `/ep-bearer/review-alpha/a%2Fb/%7Euser/x;y?q=a%20b&q=c&empty=&Z=1`; `POST /ep-open/review-beta/deep/path/`; `/ep-open/review-alpha/.well-known/agent-card.json?v=1`; base-path variant; same on `ep-hook` | T1: `fake-a2a` raw request target = `/<e>/<a><rest>?<query>` byte for byte (no decoding, re-encoding, reordering, de-duplication or trailing-slash change) for every type; T3: the access log of `adc-ingress` (agentgateway) shows the same raw target — the rest of the path and the query **reach agentgateway** (`00` §18.3); what agentgateway forwards to kagent (no rest, no query): IT-IGW-01. *(Expectation "`agent-recorder` records `/agents/adc-runtime/<a><rest>` and the query": Withdrawn (2026-12-10 r6: agentgateway drops them, `06` §6.3, V-30).)* *r7:* T3 part **blocked on SP-31 (V-24)** for the proxy leg *(2026-12-12 G1, SP-36: agentgateway's `request` access-log line shows the raw target byte for byte in `http.path` and matches the rule on it; that half is verified)*. *(2026-12-14 G2, SP-31: the proxy leg is verified too — the raw target reaches `adc-ingress` byte for byte through side Gateway and proxy on both sides, over http and https, also for `%2F`, `;`, dot segments, `//`, invalid and mixed-case escapes and an empty query; T3 unblocked.)* | FR-187; 06 §6.3; V-24 (SP-31); AC-ENDPOINT-15 (cause) |
| IT-PROXY-47 | kagent behaviour for remainders (characterisation) | — | — | **Withdrawn (2026-12-10 r6: remainders and queries never reach kagent — GAP-34 resolved, `00` §18.3; re-homed to IT-IGW-01 (kagent receives the bare path))** | — |
| IT-PROXY-48 | Endpoint Credential missing (new r2–r5) | T1 | Secret `adc-cred-ep-bearer-token` deleted after the table was loaded | `ep-bearer` → 503 `unavailable`; other Endpoints unaffected; P5 reports a stale per-Endpoint hash for `ep-bearer` (Endpoint `ProxyConfigLoaded=False`) | 04 §3.17 failure modes; I-48 |
| IT-PROXY-49 | Disabled Endpoint (new r2–r5) | T1 + T3 | subscribe `at-beta` to `ep-off`; call it on both sides; then enable `ep-off` (internal) and call; disable again | 404 while disabled (identical to unknown); after enable: served within `Tc_sync + Tc_reload`; after disable: 404 again; subscriptions kept throughout | FR-174; UC-20; AC-ENDPOINT-07 (cause) |
| IT-PROXY-50 | P5 status (new r2–r5) | — | — | **Withdrawn (2026-12-11 r7: not requested — P5 status for console conditions; A-28 rejected, `00` §19.5)** | — |
| IT-PROXY-51 | Ops paths not on side listeners (new r2–r5) | T1 | `/healthz`, `/readyz`, `/metrics`, `/status` on ports 8080 and 8081 (with and without base path) | 404 (treated as Endpoint names, which are reserved, DM-INV-39); served only on 9090 | DM-INV-39; P4 |
| IT-PROXY-52 | **Conditional (D-Q-39)** — proxy-side delivery-id dedupe (new r6; ← IT-PROXY-03, -34) | — | — | **Withdrawn (2026-12-11 r7: not requested — proxy-side dedupe / accept timeout / conversion fallback; A-40)** | — |
| IT-PROXY-53 | **Conditional (D-Q-39)** — accept timeout (new r6; ← IT-PROXY-45) | — | — | **Withdrawn (2026-12-11 r7: not requested — proxy-side dedupe / accept timeout / conversion fallback; A-40)** | — |
| IT-PROXY-54 | **Conditional (D-Q-39)** — proxy-side mode enforcement and conversion end to end (new r6; ← IT-PROXY-07, -44) | — | — | **Withdrawn (2026-12-11 r7: not requested — proxy-side dedupe / accept timeout / conversion fallback; A-40)** | — |
| IT-PROXY-55 | No body parsing, body forwarded unchanged (new r6; *revised 2026-12-16, adc-eye.1*) | T0 (static) + T1 | (a) static: the proxy binary's packages import no A2A package and decode no request body (`go/analysis` check: no `json.Unmarshal`/`json.NewDecoder` on `http.Request.Body`; JSON only in the table loader, the problem writer and *(2026-12-16, adc-eye.1)* the pull-request filter `prfilter.go`, which decodes the verified webhook body of a filtered route and the provider API responses, IT-PROXY-61); (b) T1 with a parser spy: per type, bodies = A2A 1.0 JSON-RPC (`SendMessage`, `SendStreamingMessage`, `GetTask`, `CancelTask`, push-notification-config methods), invalid JSON, binary, empty, 2 MiB | (a) check passes; (b) spy never called; every authenticated, subscribed request is forwarded with a byte-identical body — on `ep-hook` also signed JSON-RPC bodies (the `400` comes from agentgateway, IT-IGW-03) | 04 §3.17 ("parses no JSON"), §2 (C17 libraries); `00` §18.3; ASM-01 |
| IT-PROXY-56 | Header stripping and keep list per type (new r6) (*Revised 2026-12-11 r7*) | T1 | per type, request with `Authorization` (bearer, duplicate, mixed case), `Proxy-Authorization`, `Cookie`, the signature headers `webhook-signature` and `X-Hub-Signature-256`, `X-User-Id`, `X-Forwarded-User`, a forged JWT in `inbound.proxy.identityHeader`, plus `traceparent`, `baggage`, `A2A-Version: 1.0`, `Content-Type`, `Accept`, `X-GitHub-Event`, `X-GitHub-Delivery`, `X-Other` | upstream request: all authentication and client identity headers absent; exactly one identity header with the proxy JWT; `X-ADC-Endpoint-Type: <type>` added; `traceparent`, `baggage`, `A2A-Version`, `Content-Type`, `Accept` kept; for `ep-hook` the headers of `forwardHeaders` (= `payload.includeHeaders`) kept for the agentgateway webhook policy; canaries of token and secret absent from the `fake-a2a` record *r7:* forwarded-header list is the Endpoint's `includeHeaders` (DM-INV-42). | FR-191 (A-05 accepted); 04 §3.17 step 5, §4.2.14 HeaderFilter; DM-INV-42; T-10 |
| IT-PROXY-57 | Rest-of-path and query verbatim (property, new r6) | T1 (`rapid`) | random `<rest>` and query strings (percent-encoded bytes incl. `%2F`, `%00`, non-ASCII, `;`, `+`, repeated and empty keys, trailing `/`, `?` with empty query, very long query up to the header limit) on each type and side, with and without base path | upstream raw target = `/<e>/<a>` + `<rest>` + (`?` + query when present) byte for byte; authentication and subscription decisions independent of `<rest>` and query | FR-187; `00` §18.3; IT-RT-07 |
| IT-PROXY-58 | 1 MiB limit precedes authentication on every type (new r6) | — | — | **Withdrawn (2026-12-11 r7 third set: all Endpoint payload limits removed, `00` §19.6)** | — |
| IT-PROXY-59 | One vs two proxy instances (new r6) | T1 (two in-process instances) + T3 (standard; variant I2) | standard: one instance `adc-inbound` (ports 8080/8081/9090) serving both sides; variant I2: `adc-inbound-internal` (internal, 8080) and `adc-inbound-external` (external, 8081) with the shared table; call `ep-bearer` on each side; call an internal-only Endpoint on the external instance; scale the external instance to 0 | standard: both sides served by one Deployment; I2: each instance loads only its side's entries (`sides.<side>.instance`), the other side's paths → 404 (no such port); P5 of each instance reports the per-Endpoint hashes of its sides and `ep-bearer` is `ProxyConfigLoaded=True` only when **both** instances report its hash; scaling the external instance to 0 affects only the external side (internal calls 200, external 503 at the ingress); `adc_inbound_config_info{instance}` per instance | `00` §18.3; FR-188; 04 §3.17 instances, §4.2.14 `SideConf.Instance`; 06 §6.1 |
| IT-PROXY-60 | Statuses behind the proxy passed through unchanged (new r6) | T1 | `fake-a2a` scripted as agentgateway: `400` with a JSON body, `202 {"taskId":"t"}`, `404` empty, `405`, `429` with `Retry-After`, JSON-RPC error with 200, SSE | caller receives status, headers (except hop-by-hop) and body byte for byte; the proxy never rewrites them into `application/problem+json` and never adds `reason`; outcome `forwarded` with the upstream status recorded | 04 §4.3.5 (origin column); 04 §3.17 step 5 |
| IT-PROXY-61 | Pull-request path filter of a Worker's GitRepositories (new 2026-12-16, adc-eye.1) | T0 + T1 | routes with `filters` (a Worker with `filterTo` on a `gitRepositoryRefs` entry); provider API stub built from the GitHub and Bitbucket Cloud documentation (Bitbucket not tested live); deliveries: GitHub `pull_request` `opened` / other actions / other events, Bitbucket Cloud `pullrequest:created`, a repository not on the Worker, changed files under / beside the path, more than one page; API errors, missing credential; a redirect off the API host | a verified delivery is forwarded only for a newly opened pull request of a listed repository with a changed file at or below its `filterTo` (no `filterTo` = any file); otherwise `202 {"forwarded":false,"reason":…}` and nothing forwarded; file listing fails → `502` problem `filterLookup`, nothing forwarded (no fail-open); the credential is sent only to the API host (a redirect elsewhere is not followed); non-webhook routes are not filtered. Tests: `pkg/inbound/prfilter_test.go` (`TestPRFilterDecide`, `TestPRFilterErrors`, `TestPRFilterRedirectOffAPIHost`, `TestHandlerPRFilter`), `pkg/runtime/generator/plan_test.go` `TestRouteTable_RepoFilters`, `web/src/forms/worker.test.tsx` ("filter to") | `docs/owner-review/2026-12-14-orch/adc-eye.1.md`; `00` §34 item 6 |

### 3.9.2 Side ingress, DNS and edge — IT-EDGE (new 2026-12-10 r2–r5)

Harness: T3 with the side Gateways `adc-internal` (internal) and `adc-edge` (external), external-dns
(RFC2136 provider) pointed at `stub-dns` (08 §3.3), cert-manager test CA; Endpoints per 08 §4.

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-EDGE-01 | End to end per side (*Revised 2026-12-11 r7*) *(2026-12-12 G1, SP-36)* | T3 (standard; variant I2) | `ep-bearer` (both sides): bearer request to `https://agents.int.adc.test/ep-bearer/at-beta-stub-a` and `https://agents.adc.test/ep-bearer/at-beta-stub-a` | the proxy (or in I2 the instance of that side) receives the request on side `internal` and `external` respectively and forwards it. kagent's answer: **blocked on SP-31** *(2026-12-12 G1: the SP-36 part — agentgateway sends `POST /agents/adc-runtime/at-beta-stub-a` — is done)* *(2026-12-14 G2, SP-31: unblocked — kagent receives `POST /agents/adc-runtime/at-beta-stub-a` and its answer reaches the caller on both sides)* | FR-174, FR-176, FR-188 |
| IT-EDGE-02 | DNS records via external-dns (*Revised 2026-12-11 r7*) *(2026-12-12 G1, SP-29)* | T3 | create `ep-bearer` and `ep-hook` (both sides); query `stub-dns` | Expected *(from SP-29)*: per side hostname one record in `stub-dns` (A = the side Gateway's status address) plus one ownership TXT (`extdns-a-<host>`), however many Endpoints share it; present within `Tc_edge` (~10 s typical, bound interval + 15 s). | GAP-33; V-26 (SP-29); D-Q-34 |
| IT-EDGE-03 | Disable and delete keep shared DNS (*Revised 2026-12-11 r7*) *(2026-12-12 G1, SP-29)* | T3 | disable `ep-hook`; delete `ep-bearer-2` | Expected *(from SP-29)*: after disabling `ep-hook` / deleting `ep-bearer-2` the record stays while any route with the hostname remains (checked over ≥ 1 external-dns interval); deleting the last route removes record and TXT within ~10 s. | GAP-33; FR-174, FR-183 |
| IT-EDGE-04 | Side not configured (*Revised 2026-12-11 r7 third set*) | T3 (variant X: external base unset) | E39 with `external: true`; Endpoint with `external: true` via git; then `helm upgrade` unsetting the internal base URL while Endpoints use the internal side | E39 422 naming `spec.external` (the UI greys the checkbox, IT-UI-16); the git Endpoint fails console validation like any invalid object; the upgrade fails and its message names the Endpoints using the internal side (`00` §19.6 Q-51) | FR-141, FR-174 |
| IT-EDGE-05 | Internal side without chart ingress (*Revised 2026-12-11 r7*) | T3 (variant N) | `inbound.internal.ingress.create=false`; internal base URL = `http://adc-inbound.<console-ns>.svc:8080` | calls to the internal base reach the proxy directly; no `adc-ep-*-internal` route rendered | D-Q-35; 06 I-06-22 |
| IT-EDGE-06 | SSE through each side ingress (*Revised 2026-12-11 r7*) *(2026-12-12 G1, SP-30)* | T3 | `SendStreamingMessage` via both side Gateways (and the variant with an HTTP/1.1-only edge) | Expected *(from SP-30)*: events arrive individually with the upstream spacing (no buffering) through each side Gateway and the HTTP/1.1 variant; no gzip of `text/event-stream`; the stream closes when upstream closes. On the dev cluster through the tunnel: + ~150–220 ms fixed offset; a stream silent > ~125 s is reset (`04` ASM-23). | GAP-30; V-27 (SP-30) |
| IT-EDGE-07 | Body limit at the edge | — | — | **Withdrawn (2026-12-11 r7 third set: all Endpoint payload limits removed, `00` §19.6)** | — |
| IT-EDGE-08 | TLS and host routing | T3 | wrong `Host` for a side; plain HTTP on the external side | 404 at the ingress; redirect/deny per Gateway config; the proxy never sees the request | 06 §6.2; NFR-003 |

### 3.9.3 agentgateway inbound processing with real traffic — IT-IGW (new 2026-12-10 r6)

*Revised 2026-12-11 r7:* see the last paragraph below; IT-IGW-07 (dedupe) withdrawn.

Harness: T3 as IT-PROXY (side ingress → proxy → `adc-ingress` → kagent A2A), standard install
and install variant **R** (`agent-recorder` as the A2A backend of `adc-kagent-a2a`, recording
the request **after** agentgateway's rewrite and policies); the `adc-ingress` access log
(raw request target) is read from the collector file export. The objects under test are the
ones C7 generates through the `InboundPolicyGenerator` (IT-IPG, IT-RAG-47/48): the rule rewrite
(`ReplaceFullPath`) plus `<a>-inbound-rewrite` on every `open` / `bearer-token` rule, and
`<a>-ep-<e>-webhook` (alone) on `webhook` rules. Re-homes the agentgateway side of the withdrawn IT-PROXY-07/19 (remainder
part)/20/44/45/47 and IT-MODE / IT-WCONV. *Revised 2026-12-11 r7 (`00` §19.1 item 2,
§19.3 A-40, A-41):* rows that depend on V-24, V-25, V-30 or V-32 are **blocked** on SP-31, SP-32,
SP-36 or SP-35 and carry no expected result; no fallback is designed. Per A-41, A2A bodies on
`webhook` Endpoints are not refused but wrapped as the message body of a new A2A message
(IT-IGW-03); whether the policy can do this is SP-35. *(2026-12-12 G1: SP-32, SP-35, SP-36 and
SP-05 reported; the rows carry expected results; only the kagent half of V-24 (SP-31) stays
blocked. *(2026-12-14 G2: SP-31 done — kagent receives `POST /agents/<runtime-ns>/<a>`.)* `<a>-inbound-rewrite` targets only `open` / `bearer-token` rules; the webhook policy
sets `:path` itself, SP-35.)* Requests carry `A2A-Version: 1.0` unless stated.

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-IGW-01 | Rewrite drops extra path and query (V-30) (*Revised 2026-12-11 r7*) *(2026-12-12 G1, SP-36, SP-35)* | T3 (variant R) | through the proxy: `POST /ep-bearer/at-beta-stub-a/tasks/42?x=1&y=2`, `/ep-open/at-beta-stub-a/a%2Fb/x;y?q=a%20b&q=c`, `/ep-open/at-beta-stub-a/` and the bare URL; same on `ep-hook` with a signed delivery | Expected *(from SP-36; SP-35 for `ep-hook`)*: `agent-recorder` records `POST /agents/adc-runtime/at-beta-stub-a` with no rest and no query for every input (`/tasks/42?x=1&y=2`, `/a%2Fb/x;y?q=a%20b&q=c`, trailing `/`, bare URL), on `ep-hook` as well (its webhook policy sets `:path`). Kept as regression guard for the policy → `URLRewrite` order (agentgateway v1.8.1 behaviour). What real kagent does: SP-31 (V-24) *(2026-12-14 G2: kagent receives the same target, `POST /agents/adc-runtime/<a>` without rest or query)*. | `00` §18.3; 06 §6.3; V-24, V-30 (SP-31, SP-36); FR-187; AC-ENDPOINT-15 (cause) |
| IT-IGW-02 | `open` / `bearer-token`: A2A 1.0 forms pass unchanged (*Revised 2026-12-11 r7*) *(2026-12-12 G1, SP-32)* | T3 (variant R; standard for the kagent answer) | on `ep-bearer` and `ep-open`: `SendMessage`; `SendMessage` with `configuration.returnImmediately: true`; `SendStreamingMessage`; `GetTask`; `CancelTask`; `CreateTaskPushNotificationConfig`, `GetTaskPushNotificationConfig`, `ListTaskPushNotificationConfigs`, `DeleteTaskPushNotificationConfig`; a non-JSON body | Expected *(from SP-32 for the kagent answer; SP-16 / SP-36: the `a2a` backend passes JSON-RPC bodies, statuses and errors unchanged)*: recorder receives each body unchanged at `POST /agents/adc-runtime/at-beta-stub-a`; kagent answers `SendMessage` with the terminal task (artifacts; model failure = `FAILED` task, HTTP 200), `returnImmediately` with a `SUBMITTED` task (`result.task.id`), `SendStreamingMessage` with unbuffered SSE (task, task, status update, artifact updates, last chunk, final task `COMPLETED`), `GetTask` with the task, a non-JSON body with HTTP 200 `-32700`; a send on an active turn → `-32004`. `CancelTask` and the push-notification-config methods: kagent's answer not yet established (`06` V-37). | 06 §6.4 table; FR-180, FR-186, FR-189; `00` §17, §18.9; V-25 (SP-32) |
| IT-IGW-03 | `webhook`: A2A bodies are wrapped like any other body (*Revised 2026-12-11 r7*, A-41) *(2026-12-12 G1, SP-35)* | T3 | signed delivery to `ep-hook` whose body is an A2A 1.0 `SendMessage` JSON-RPC request | Expected *(from SP-35)*: the delivery is not refused; the recorder / kagent receives a new `SendMessage` (`returnImmediately`) whose text contains the original JSON-RPC body verbatim after the preamble and header lines (the outer method is `SendMessage` whatever the inner one: `SendMessage`, `SendStreamingMessage`, `GetTask`, `CancelTask`); the sender gets `202 {"taskId"}` | `00` §19.3 A-41; FR-180, FR-186 |
| IT-IGW-04 | `webhook`: conversion and `202 {taskId}` (*Revised 2026-12-11 r7*) *(2026-12-12 G1, SP-35, SP-32)* | T3 (variant R; standard) | `ep-hook` `payload {preamble: "PR event", includeHeaders: [X-GitHub-Event, X-GitHub-Delivery]}`; `hook-sender valid` with a GitHub push body; variant R: recorder answers a Task `t-123`; standard: real kagent with `stub-llm #script:echo-input` | Expected *(from SP-35, SP-32)*: recorder receives `POST /agents/adc-runtime/<a>`, `A2A-Version: 1.0`, `Content-Type: application/json`, recomputed `Content-Length`, body = `SendMessage` with `returnImmediately: true`, string `id` / `messageId` (UUIDv4), `role: ROLE_USER`, one text part `PR event\n\nX-GitHub-Event: push\nX-GitHub-Delivery: <id>\n\n<raw body>`; sender gets `202 {"taskId": "t-123"}` (variant R). Standard: `taskId` = kagent's task id; `GetTask` on it shows `history[0]` text = the wrapped text and reaches `TASK_STATE_COMPLETED`. | 04 §4.2.16; 06 §6.4; FR-172, FR-180; GAP-35, GAP-38; V-32 (SP-35); AC-ENDPOINT-10 (cause) |
| IT-IGW-05 | Conversion edge cases (*Revised 2026-12-11 r7*) *(2026-12-12 G1, SP-35)* | T3 (variant R) | signed deliveries with: body containing `"`, `\`, newlines and `{{`; form-encoded body; empty body; non-UTF-8 bytes; a 2 MiB body (no payload limit, `00` §19.6; agentgateway buffering, V-32); a listed header absent from the request; a header sent twice | Expected *(from SP-35)*: text bodies (quotes, `\`, newlines, `{{`, form-encoded) appear byte-identical in the message text; empty body → empty trailing text, `202`; non-UTF-8 bytes → each invalid sequence U+FFFD, `202` (lossy; `09` A-52 accepted, `00` §26.4); 2 MiB body → wrapped in full, `202`, with `buffer.request.maxBytes` above it, a body above `maxBytes` (16Mi, `09` A-51) → `413` (without the key the limit is ~2 MiB and the answer `503`); absent listed header → `<Name>: ` with an empty value; header sent twice → values joined `a,b`. | 06 §6.4 "not verified"; V-32 (SP-35) |
| IT-IGW-06 | JSON-RPC errors are not turned into 202 (*Revised 2026-12-11 r7*) *(2026-12-12 G1, SP-35)* | T3 (variant R) | recorder scripted to answer the converted `SendMessage` with a JSON-RPC error (`-32603`) and with HTTP 503 | Expected *(from SP-35, guarded response expression)*: no `202`; the recorder's JSON-RPC error passes to the sender unchanged (HTTP 200 + error body) and its HTTP 503 passes as 503 — `200` + error body for a JSON-RPC error is accepted (`09` A-53, `00` §26.4); backend unreachable → agentgateway's `503`. | 04 §4.2.16 (response guarded by `has(result)`); 06 §6.4 |
| IT-IGW-07 | Redelivery creates a new task (no dedupe in the MVP) | — | — | **Withdrawn (2026-12-11 r7: not requested — dedupe behaviour, A-40)** | — |
| IT-IGW-08 | Non-POST (*Revised 2026-12-11 r7*; agent-card path cases withdrawn — not requested, A-39) *(2026-12-12 G1, SP-35)* | T3 (standard) | `GET`, `PUT`, `DELETE` on `ep-hook`, `ep-bearer`, `ep-open` URLs, each authenticated so the proxy forwards | Expected *(from SP-35, SP-36)*: on `ep-hook` every non-POST → `405`, `Allow: POST`, `Content-Type: application/json`, body `{"error":"methodNotAllowed"}` (empty for `HEAD`), nothing forwarded; on `ep-bearer` / `ep-open` → `404` from agentgateway (method match), nothing forwarded. | 06 §6.3, §6.6, I-06-23, I-06-29; FR-179, FR-189; 04 I-32, I-33 |
| IT-IGW-09 | Policies follow subscriptions, type and enablement (*Revised 2026-12-11 r7*) *(2026-12-12 G1, SP-35, SP-36)* | T3 | subscribe `at-beta` to `ep-hook`; change `ep-hook`'s preamble; change `ep-hook2` (test Endpoint) from `webhook` to `bearer-token`; unsubscribe; disable `ep-hook` | Expected *(from SP-35, SP-36)*: after subscribe — rule `ep-ep-hook` (no method match) and `at-beta-…-ep-ep-hook-webhook`, no rewrite `targetRefs` entry for it; after the preamble change — only the body literal of the webhook policy changes; after the type change of `ep-hook2` — its webhook policy is gone, its rule gets `method: POST` and a rewrite `targetRefs` entry; after unsubscribe / disable — rule and policy gone; each change effective within `Tc_route` (SP-36: ~1 s). | 06 §6.3; FR-177, FR-178, FR-181 |
| IT-IGW-10 | Caller-visible order across proxy and agentgateway (*Revised 2026-12-11 r7 third set*) *(2026-12-12 G1, SP-35)* | T3 | on `ep-hook`: body unsigned; signed, not subscribed (`at-beta-stub-a`); signed and subscribed; `GET` signed and subscribed | `401` (proxy); `404` (proxy); agentgateway answer; `405` (agentgateway) — overall order 404 → 401 → 404 → 405 (FR-179; `413` and `400 modeNotAllowedForEndpointType` withdrawn, `00` §19.6 Q-55) *(2026-12-12 G1, SP-35:)* agentgateway part: signed and subscribed POST → `202 {"taskId"}`; signed `GET` → `405` with `Allow: POST`, backend not reached. | 04 §3.17, §4.3.5; 06 §6.4; FR-179; I-29 |
| IT-IGW-11 | What reaches kagent: headers and identity (*Revised 2026-12-11 r7*) *(2026-12-12 G1, SP-05)* | T3 (variant R) | calls on each type with `traceparent`, `baggage`, forged identity headers, `Authorization`, the signature header and `X-GitHub-Event` | recorder sees the identity JWT (`sub: endpoint:<e>`), `traceparent` (same trace id as the caller), `A2A-Version: 1.0`; no `Authorization` (other than the identity header if `inbound.proxy.identityHeader` is `Authorization`), no signature header, no `Cookie`, no forged identity; for webhooks the `includeHeaders` values appear only as message lines *(2026-12-12 G1, SP-05:)* identity part: the recorder sees exactly one `authorization: Bearer <proxy JWT>` (the `a2a` backend forwards it byte for byte), no `x-user-id`, no `x-share-token`, and the caller's trace id in `traceparent` (parent span id differs). | FR-191; DM-INV-42; 06 §6.4 identity; GAP-18 |
| IT-IGW-12 | A2A 1.0 sweep (static) | T0 (static check in S0) | scan `test/fixtures/**`, goldens, stubs' scripts (`a2a-caller`, `hook-sender`, `agent-recorder`), the generator, `api/openapi.yaml` examples, UI request-form hints and this repository's docs examples | only A2A 1.0 names occur (`SendMessage`, `SendStreamingMessage`, `GetTask`, `ListTasks`, `CancelTask`, `SubscribeToTask`, `GetExtendedAgentCard`, `Create/Get/List/DeleteTaskPushNotificationConfig(s)`, `configuration.returnImmediately`, `configuration.taskPushNotificationConfig`, `ROLE_USER`/`ROLE_AGENT`); every request fixture sets `A2A-Version: 1.0`; any v0.3 name (`message/send`, `message/stream`, `tasks/get`, `tasks/cancel`, `tasks/pushNotificationConfig/*`, `tasks/resubscribe`, `blocking`) fails the build | `00` §18.9; 06 I-06-28; 04 I-26 |

### 3.10 Connector Catalog (each MVP connector) — IT-CC — Withdrawn

All rows **Withdrawn (2026-12-10 r2–r5: the Connector catalog is withdrawn — admins create
Connections and GitRepositories directly, `00` §14.2; E25–E27 and AC-CAT withdrawn)**. Egress
behaviour of concrete origins is covered generically by IT-EGW and IT-RAG-09…12.

| ID | Former purpose | Now covered by |
|---|---|---|
| IT-CC-01 | GitHub `ro-api` | — (access modes withdrawn; GitRepository bindings: IT-RAG-12) |
| IT-CC-02 | GitHub `ro-git` | — (IT-RAG-12) |
| IT-CC-03 | GitHub `rw-branch` | — (branch convention withdrawn; IT-PRS-12) |
| IT-CC-04 | GitHub Actions | — |
| IT-CC-05 | EKS read-only | — |
| IT-CC-06 | GitHub Issues | — |
| IT-CC-07 | Observability multi-origin | IT-RAG-10 |
| IT-CC-08 | Elasticsearch per index | — |
| IT-CC-09 | SonarQube | — |
| IT-CC-10 | Nexus | IT-EGW-09 (`Basic {{value}}` injection) |
| IT-CC-11 | GHCR read-only | — |
| IT-CC-12 | AWS SigV4 | — (SP-06 / GAP-19 still apply to any SigV4 Connection; *post-MVP, 2026-12-12 r9, `00` §21.9*) |
| IT-CC-13 | Template upgrade | — |
### 3.11 PromptRenderer (C13) integration — IT-PRS

*Revised 2026-12-11 r7:* preview (FR-065) and include-limit rows withdrawn; each item is followed by a newline (`00` §19.6 Q-48).

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-PRS-01 | Ordering (*Revised 2026-12-11 r7*) | T1 | render chain `[p-style, inline A, p-base, inline B]` | segments in exactly that order, then generated sections (connections, then one per GitRepository in Worker order). *(r7 third set)* each item, including the last, is followed by one newline (`00` §19.6 Q-48) | FR-062, FR-063 |
| IT-PRS-02 | Inline text annotation | — | — | **Withdrawn (2026-12-11 r7: not requested — inline-text annotation for the preview, FR-065)** | — |
| IT-PRS-03 | Template escaping end-to-end (*Revised 2026-12-11 r7*) | T2 + T3 | Worker with `p-template-literal` and inline `{{ .Values }} {{include "x/y"}}` | rendered text contains the literal bytes; generated `systemPrompt` contains include lines only (regex `^(\{\{include "[a-z0-9-]+/[a-z0-9.-]+"\}\})?$` per line); T3: `stub-llm #script:echo-system` returns the literal bytes unchanged | FR-063; AC-PROMPT-10 (cause) |
| IT-PRS-04 | Generated-section injection safety (*Revised 2026-12-10 r2–r5*) | T1 | GitRepository or Connection description containing `{{`, backticks, newline + `## Fake section` | rendered as inert text inside its section (description); URLs validated by pattern | 06 §5.2 |
| IT-PRS-05 | Include limit (*Revised 2026-12-10 r2–r5*) | — | — | **Withdrawn (2026-12-11 r7: not requested — include limit (DM-INV-21), A-26)** | — |
| IT-PRS-06 | Preview equals deployed | — | — | **Withdrawn (2026-12-11 r7: not requested — preview, FR-065)** | — |
| IT-PRS-07 | Whitespace normalisation | T1 + T2 | Prompt text with trailing newlines, CRLF, leading BOM, NUL | identical normalisation in preview and ConfigMap (trailing newlines trimmed; CRLF preserved; NUL rejected) | 06 §3.3 |
| IT-PRS-08 | Per-model branch prefix | — | — | **Withdrawn (2026-12-10 r2–r5: the `kagent/<worker>/<model>/` branch convention is withdrawn, `00` §14.2; FR-113 revised — re-homed to IT-PRS-12)** | — |
| IT-PRS-09 | Preview latency | — | — | **Withdrawn (2026-12-11 r7: not requested — preview latency)** | — |
| IT-PRS-10 | Tool-neutral generated sections (*Revised 2026-12-10 r2–r5*) | T1 | Worker with a GitRepository and an API Connection | connections section describes base URL, allowed paths and `curl`/`jq`/`git` usage generically; no harness-specific tool names; mentions that `curl`, `jq` and `git` are available in the harness image (`00` §15.5) | FR-112; GAP-27; SP-21; AC-GITREPO-13 (cause) |
| IT-PRS-11 | rw-branch convention text | — | — | **Withdrawn (2026-12-10 r2–r5: access modes and branch convention withdrawn, `00` §14.3; AC-GITREPO-12 withdrawn — re-homed to IT-PRS-12)** | — |
| IT-PRS-12 | No branch convention or access-mode text (new r2–r5; ← IT-PRS-08/11) | T1 | Worker with two GitRepositories (one with a write-capable token) | each GitRepository section: clone URL through the gateway and Credential-independent usage text; no branch prefix, no `kagent/` path, no mode wording; same text in preview and deployed `adc-worker-<w>` (IT-PRS-06). *(Revised 2026-12-12 r8, `00` §20.9, §20.10:)* the two GitRepositories' remotes have the same repository name; each section's directory is `<gitRepositories.cloneRoot>/<GitRepository name>` (distinct); after renaming one GitRepository its section uses the new directory | FR-112, FR-113, FR-215, FR-216; `00` §14.3 |

### 3.12 Telemetry (C15) — IT-TEL

*Revised 2026-12-11 r7:* only that the NFR-020 signals are collected without secrets is tested (IT-TEL-08, -11); trace continuity is blocked on SP-11 *(2026-12-14 G2: SP-11 done — IT-TEL-06 and the inbound half of IT-TEL-05 written; its egress half on hold, `09` A-72)* *(2026-12-14 owner decision, `00` §24.1: egress half removed, A-72 withdrawn — the console's tests cover the telemetry the console and its own components emit, plus what the runtime emits by default)*; span-tree, metric-name, log-schema, sampling and token-usage rows withdrawn.

Harness: T1 with in-memory exporters; T3 with the collector file exporter (all signals).

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-TEL-01 | Mutation span tree | — | — | **Withdrawn (2026-12-11 r7: not requested — console span trees beyond the collected signals)** | — |
| IT-TEL-02 | Invocation spans | — | — | **Withdrawn (2026-12-10: no console invocation; call-path spans are tested in IT-TEL-14 and IT-PROXY-33)** | — |
| IT-TEL-03 | Inbound spans (*Revised 2026-12-10 r6*) | — | — | **Withdrawn (2026-12-11 r7: not requested — console span trees beyond the collected signals)** | — |
| IT-TEL-04 | Controller spans (*Revised 2026-12-10 r2–r5*) | — | — | **Withdrawn (2026-12-11 r7: not requested — console span trees beyond the collected signals)** | — |
| IT-TEL-05 | Trace continuity caller → proxy → kagent (*Revised 2026-12-10 r6*) (*Revised 2026-12-11 r7*) (*Revised 2026-12-14, owner decision `00` §24.1: egress half removed*) | T3 | `a2a-caller` with `traceparent` calls `at-beta-stub-a` via `https://agents.int.adc.test/ep-bearer/…` | ~~Blocked on SP-11 (GAP-23)~~ *(2026-12-14 G2, SP-11:)* the spans of the side Gateway, the proxy (server and client) and `adc-ingress` carry the caller's trace id; the spans the runtime emits by default for the call (SP-11: kagent controller and the runtime's `a2a.request`, `invoke_agent`, `generate_content`) are in the same trace (parent gaps at the Substrate hops, `09` A-65). Not required: an egress call made by the agent in the same trace (SP-11: it is a separate trace; runtime configuration, not console scope; `09` A-72 withdrawn). | FR-151; G-6; AC-OBS-01 (cause) |
| IT-TEL-06 | Webhook → kagent continuity (*Revised 2026-12-10 r6*) (*Revised 2026-12-11 r7*) | T3 | `hook-sender valid` with `traceparent` to `ep-hook` via `adc-edge` | ~~Blocked on SP-11 (GAP-23)~~ *(written 2026-12-14 G2 from SP-11 and SP-05 H4; the webhook route itself was not traced in SP-11, the first run confirms:)* the `traceparent` of `hook-sender` is continued by `adc-edge`, the proxy and `adc-ingress` (webhook policy route) and kagent's runtime spans carry the same trace id | FR-151; FR-180; V-32 |
| IT-TEL-07 | Async push link | — | — | **Withdrawn (2026-12-10: no console push callbacks)** | — |
| IT-TEL-08 | Metrics exported (*Revised 2026-12-10*) (*Revised 2026-12-11 r7*) | T1 + T3 | exercise all flows | every metric of 04 §8.3 present with documented labels (console, controller, proxy) in Prometheus remote-write capture; `/metrics` reachable on :9090 in-cluster only (not via `adc-edge`) *r7:* only that the signals of NFR-020 are collected; no metric names or bounds. | NFR-020 |
| IT-TEL-09 | Cardinality rule and token usage (*Revised 2026-12-10 r2–r5*) | — | — | **Withdrawn (2026-12-11 r7: not requested — token-usage metric, FR-153)** | — |
| IT-TEL-10 | Log schema and correlation | — | — | **Withdrawn (2026-12-11 r7: not requested — log schema, FR-152/FR-162)** | — |
| IT-TEL-11 | No secrets in telemetry (*Revised 2026-12-10 r2–r5*) | T3 | after the full T3 run: canary scan of the collector file export (traces, metrics, logs), Pod logs, Kubernetes Events | zero matches; redaction hook drops attributes matching the secret key regex; HTTP access logs contain no bodies for `/credentials/*/value*` and Endpoint paths; bearer tokens, webhook signatures and identity JWTs never logged | FR-155; NFR-001; T-04 |
| IT-TEL-12 | Content capture policy | — | — | **Withdrawn (2026-12-11 r7: not requested — content-capture policy)** | — |
| IT-TEL-13 | Parent-based sampling | — | — | **Withdrawn (2026-12-11 r7: not requested — sampling policy)** | — |
| IT-TEL-14 | Proxy spans and metrics (*Revised 2026-12-10 r6*) | — | — | **Withdrawn (2026-12-11 r7: not requested — proxy metrics, FR-153)** | — |
| IT-TEL-15 | LLM route telemetry | — | — | **Withdrawn (2026-12-10 r2–r5: per-Model LLM route withdrawn, `00` §14.2; token usage best effort via IT-TEL-09)** | — |
| IT-TEL-16 | Change-id correlation (new) | — | — | **Withdrawn (2026-12-11 r7: not requested — change-id correlation with status, FR-134; `00` §19.5)** | — |
| IT-TEL-17 | Status, credential and Endpoint metrics (*Revised 2026-12-10 r2–r5*) | — | — | **Withdrawn (2026-12-11 r7: not requested — status metrics; A-28 rejected, `00` §19.5)** | — |

### 3.13 UI component tests (C1) — IT-UI

*Revised 2026-12-11 r7:* new rows for the credential choice (IT-UI-30), Generate (IT-UI-31), provider change confirmation (IT-UI-32), the Model API note on the Worker (IT-UI-33), the Credential delete confirmation (IT-UI-34) and the A-31 conflict message (IT-UI-35). No status/sync indicators exist (`00` §19.5).

*Revised 2026-12-12 round 8 (`00` §20.4, §20.13–§20.15, §20.20):* new rows for URL fields behind a fixed `https://` label (IT-UI-36), DNS-label inputs (IT-UI-37), disabled checkbox labels and required marks (IT-UI-38) and the dark-mode switch (IT-UI-39).

Harness: Playwright Component Testing (React) with MSW handlers built from OpenAPI examples;
each test mounts one screen/component with fixture resources whose `allowedActions` are
produced by running the real PolicyEngine over 08 fixtures at build time
(`test/fixtures/ui/resources/*.json`), so UI and server cannot disagree silently.

| ID | Purpose | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|
| IT-UI-01 | Flag checkboxes next to Save — user (*Revised 2026-12-11 r7*) | mount each kind's form as `bob` for all 4 flag combinations (*r8*) | two checkboxes "Admin edit", "Admin connect" adjacent to Save (DOM order and bounding boxes), no "Admin relate" next to Save (*rewritten 2026-12-12 r8, `00` §20.1*; per-relationship checkboxes: IT-UI-07); `disabled` + `aria-disabled="true"` + visible text reason; checked state equals resource flags *r7:* UI-16 reference dropped. | inputs §3; UI-3 |
| IT-UI-02 | Flag checkboxes — admin (*Revised 2026-12-10 r6*) | as `alice`: create form per kind; edit form; E2 `kindDefaults` of the shipped chart and of variant K | enabled; create pre-set to the **configured** per-kind defaults from E2 (shipped: Model/Connection/GitRepository/Credential/Endpoint adminEdit checked, Worker/Prompt none; variant K: Endpoint and Credential unchecked); toggling sends `flags` (create) or E11 | FR-011, FR-145; UI-3; `00` §18.6 |
| IT-UI-03 | adminConnect items greyed in pickers | Worker form as `bob`: Models picker with `stub-open`, `stub-locked`, `fable`; same for Connections, GitRepositories, Prompts, Credential pickers on an editable Connection | adminConnect items rendered greyed, `aria-disabled`, not selectable by click, keyboard (Space/Enter) or drag; tooltip "Only an admin can attach …"; as `alice` selectable | UI-5; FR-015 |
| IT-UI-04 | Already-attached adminConnect item stays | Worker already containing `fable` as `bob` | `fable` shown selected; removal control enabled only if that reference has no adminRelate (*r8*); saving unchanged list sends it back | UI-5; DM-INV-11 |
| IT-UI-05 | Zero-Model warning (*Revised 2026-12-10*) | Save with empty Models list | dialog text "No Models selected — this Worker will have no runnable agents." with "Save anyway" / "Cancel"; Cancel → no request; Save anyway → POST without extra flag; after save the endpoints panel shows no agents with the same explanation | inputs §4; UC-8; UI-8 |
| IT-UI-06 | UI follows `allowedActions`, not flags | MSW returns a resource whose flags say editable but `allowedActions.update=false` (and vice versa) | UI follows `allowedActions` in both cases | FR-005; 04 C1 |
| IT-UI-07 | Protected associations (*Revised 2026-12-10*) (*Rewritten 2026-12-12 r8, `00` §20.1, §20.17*) | as `bob` and as `alice`: `at-rel-src` (every relationship locked); a disposable Worker `it-rel-mix` created by `alice` (chain `[p-safety🔒, inline🔒, p-base]`, Model `stub-b` locked, Model `stub-a` and the rest unlocked); Connection `echo-userconn-rel` and GitRepository `gh-test-open-rel` (adminEdit cleared, credential relationship locked); Model `at-model-rel`; Endpoint `ep-user-rel` | `bob`: lock icon and greyed "Admin relate" checkbox on exactly the locked entries; their remove / edit controls disabled and locked inline text read-only; **move up / down stays enabled on locked chain entries** (UI-36) and moving one then saving returns 200; unlocked entries removable and "add" enabled; on the Connection / GitRepository / Model / Endpoint only the credential block is locked — origins, rules, remote URL, base URL stay editable (UI-37); no "Admin relate" checkbox on Prompt or Credential forms. `alice`: every "Admin relate" checkbox enabled; ticking one on a new entry and saving stores `adminRelate: true` on that entry only | UI-6, UI-36, UI-37; FR-017, FR-018, FR-193–FR-195; AC-PERM-30 (cause) |
| IT-UI-08 | Denial and conflict rendering (*Revised 2026-12-11 r7*) | MSW 403 with 3 violations; 409 conflict | all violations listed in human-readable form naming flag and resource; conflict dialog offers reload/diff *r7:* conflict = the A-31 error naming the conflict, the change commit and the commit merged into (IT-UI-35); no reload offer. | UI-14; FR-023 |
| IT-UI-09 | Read-only rendering | `update=false` resource | form read-only with "Only an admin can edit this resource"; Save/Delete hidden or disabled | UI-4 |
| IT-UI-10 | Credential value field (*Revised 2026-12-11 r7*) | Credential form as `alice` and as `bob` (permitted / not permitted to set the value) | value is a text field; **Generate** fills it with a random value generated in the browser (no server call, D-Q-43); a permitted user can display the stored value at any time (E16 stub) without a timer; for a user not permitted to set it the value is masked and no display control is shown; the value never appears in the DOM of list pages | UI-12; FR-016, FR-043; `00` §19.2 |
| IT-UI-11 | Derived Runtime Agent names | type Worker name and select Models | live list `<worker>-<model>`; > 63 or collision warning from server validation shown inline | UI-7; FR-071/072 |
| IT-UI-12 | Prompt chain editor (*Revised 2026-12-11 r7*) | add/reorder/remove Prompts and inline text | the chain order in the request equals the on-screen order; no preview, no duplicate warning | UI-7; FR-062 |
| IT-UI-13 | Invocation panel streaming | — | **Withdrawn (2026-12-10: console has no invocation UI, `00` §13.6; absence tested by IT-UI-21)** | — |
| IT-UI-14 | Accessibility | — | **Withdrawn (2026-12-11 r7: not requested — accessibility targets, UI-16)** | — |
| IT-UI-15 | No kagent objects in the UI (*Revised 2026-12-10 r2–r5*) (*restated 2026-12-16, `00` §34 item 1*) | render all screens with fixture data | no text matching `kagent|agentgateway|ModelConfig|EgressPolicy|HTTPRoute|AgentTemplate|Harness` (case-insensitive) outside sanitised status messages (*2026-12-16, `00` §34 item 1:* the exemption for the read-only platform harness panel of E38 is dropped; the UI no longer shows the harness); what kagent runs is called a Worker (and its Runtime Agents); kagent's terms session and task are allowed (adopted, NFR-010) | NFR-010; AC-NEUT-03 (cause) |
| IT-UI-16 | Endpoint URLs panel on the Worker (*Revised 2026-12-10 r6*) (*Revised 2026-12-11 r7*) | Worker detail with E37 fixture: 2 agents subscribed to `ep-bearer` (both sides), `ep-hook`, `ep-off`; external base unset variant; one rule not routed | per Runtime Agent and subscribed Endpoint: type, internal URL, external URL or "not exposed", served modes with the A2A 1.0 request form per mode, copy buttons, state badge; `webhook`: "input only — no result retrieval" (`00` §18.4); no card link (card not routed in the MVP, D-Q-42); `ep-off` "disabled"; not-routed shown as warning; note that async results are fetched with `GetTask` on the bare URL (extra path and query are not passed to the agent, `00` §18.3) *r7:* no readiness indicators (`00` §19.5). | UI-17; FR-078, FR-175, FR-186; AC-INVOKE-13/14 (cause) |
| IT-UI-17 | Platform harness and default template not shown (*Revised 2026-12-10 r2–r5*) (*restated 2026-12-16, `00` §34 item 1*) | Worker form as `bob` and `alice` | no harness selector for either role; *2026-12-16:* the harness name/image is not shown (the console hides kagent's objects; *2026-12-16, adc-dqr.6.2:* E38 is withdrawn from the API as well, IT-API-23) | FR-077, FR-079; UI-7; AC-WORKER-18 (cause) |
| IT-UI-18 | Write-capable GitRepository reminder (*Revised 2026-12-10 r2–r5*) (*Revised 2026-12-12 r8, `00` §20.6–§20.12*) | GitRepository form (admin) | non-blocking reminder that what agents may do is decided by the Credential's token permissions and provider branch rules (not by the console); no access-mode selector, no branch template. *r8:* the reminder is always shown; one remote URL field and no origins / rules / methods / clone-directory inputs; the scheme selector offers Bearer, Basic, Custom header; choosing Basic shows Username, Custom header shows header name and format, Bearer shows neither; the GitHub / GitLab / Bitbucket Cloud hint is shown next to the selector; entering a `github.com` URL auto-fills nothing | FR-113, FR-213, FR-214, FR-215, FR-217, UI-18; `00` §14.3; AC-GITREPO-11 (cause) |
| IT-UI-19 | Model form: provider, model and fields (*Revised 2026-12-11 r7*) | Model form with MSW E45 fixture | provider selector (Anthropic, Bedrock, OpenAI; *revised 2026-12-12 r9, `00` §21.7, §21.8:* the MVP E45 fixture returns `anthropic` only and the selector offers exactly Anthropic; the three-provider fixture and the OpenAI `reasoningEffort` check are post-MVP); model selector lists only that provider's models; API endpoint and credential required (save disabled / 422 rendered otherwise); one input per field definition of the provider (type-appropriate control, enum → select with `values`); empty inputs are not sent in the request body; no effort selector except OpenAI `reasoningEffort` as one of the fields; *(Revised 2026-12-12 r8, `00` §20.19)* with the shipped chart values the Anthropic `maxTokens` input starts blank (no placeholder default) and saving it blank sends no `maxTokens` | UI-19; FR-050, FR-056; DM-INV-41; `00` §20.19 |
| IT-UI-20 | Credential source and overwrite guard (new) | — | **Withdrawn (2026-12-11 r7: not requested — Credential source and overwrite guard, UI-20)** | — |
| IT-UI-21 | No invocation UI (new) | crawl every route and menu as admin and user | no invocation panel, chat box, run button or invocation history; no request to withdrawn endpoints (MSW unhandled-request assertion) | `00` §13.6; AC-INVOKE-12 (cause) |
| IT-UI-22 | Endpoint form (*Revised 2026-12-11 r7*) | Endpoint form | type selector; credential field shown only for `webhook` / `bearer-token` and offers the IT-UI-30 choice (Credential or Secret name + key); `open` sends neither; Internal/External pre-set from the configured defaults; no inline Credential creation, no signature, limit or rate settings; *(r7 third set)* a side's checkbox is greyed out with a reason when E2 reports that side's base URL as not configured (Q-51); *(Revised 2026-12-12 r8, `00` §20.18)* for `webhook` the preamble field shows the helper text "Text placed before the webhook payload in the message the agent receives." | UI-21; FR-048, FR-170…FR-174, FR-226; DM-INV-33 |
| IT-UI-23 | Endpoint detail page (new r2–r5) (*Revised 2026-12-11 r7*) | E41/E44 fixtures with sides, DNS states, subscribers, stale proxy hash | per side: base URL, ingress and DNS state; subscribers with URLs and `routed`; `ProxyConfigLoaded` badge; disable/enable action follows `allowedActions.enableDisable`; Delete disabled with "disable instead" hint while subscribers exist *r7:* no status or proxy-loaded indicators (`00` §19.5). | UI-22; FR-175, FR-181, FR-183; AC-ENDPOINT-19/23 (cause) |
| IT-UI-24 | Worker subscription picker (new r2–r5) | Worker form as `bob`: Endpoints `ep-open`, `ep-locked` (adminConnect), `ep-off` (disabled); `at-rel-src` (adminRelate) | `ep-locked` greyed with reason; `ep-off` selectable with "disabled" badge; on `at-rel-src` each existing subscription is locked (its own adminRelate) while adding `ep-open` stays possible (*r8, `00` §20.1*); removal of `ep-locked` allowed where the Worker is editable and the subscription unlocked | UI-7; FR-177; AC-ENDPOINT-20/21 (cause) |
| IT-UI-25 | Endpoint permissions in the UI (new r2–r5; *Revised 2026-12-10 r6*) | Endpoints list/detail as `bob` with the shipped defaults and with variant K | shipped: no "New Endpoint" button (configured adminEdit default set); variant K: "New Endpoint" offered; `ep-user` editable (description, sides), `credentialRef` locked on `ep-user-rel`; `ep-bearer` read-only; flags read-only | FR-012, FR-017; UI-3…UI-6; `00` §18.6; AC-ENDPOINT-05/22 (cause) |
| IT-UI-26 | Withdrawn screens absent (new r2–r5) | crawl every route and menu as admin and user | no Connector catalog, no Connection webhook/inbound tab, no Webhook ID field, no GitRepository access-mode selector, no harness profile selector, no reasoning flag hint; no request to E25–E27 (MSW unhandled-request assertion) | `00` §14.1–§14.5 |
| IT-UI-27 | "New" and create defaults follow the configured defaults (new r6) | crawl the list page of every kind as `bob` with E2 `kindDefaults` of the shipped chart, variant K and variant K2 | "New" offered to users exactly for kinds whose configured adminEdit default is unset (shipped: Worker, Prompt; K: Worker, Prompt, Endpoint, Credential; K2: Model, Connection, GitRepository) and the create form preselects every other configured default; no kind-specific UI rule (the same component renders every kind) | UI-3; FR-012, FR-145; `00` §18.6 |
| IT-UI-28 | Prompt size limit (new r6) | Prompt editor and inline chain item with texts of 65 536 B and 65 537 B (multi-byte characters near the end) | byte counter shows `/ 64 KiB` from E2 `limits`; at 65 537 B Save is disabled with the reason; the server 422 `PromptTooLarge` is rendered on the field when forced through MSW | FR-060; UI-7; `00` §18.8; DM-INV-20 |
| IT-UI-29 | No inline Credential creation (*Revised 2026-12-11 r7*) | crawl the Endpoint, Model, Connection and GitRepository forms as `alice` | no "Generate", "New Credential" or value input inside these forms — only the IT-UI-30 choice (existing Credential or Secret name + key) | FR-047, FR-048; `00` §18.7 |
| IT-UI-30 | Credential choice in every credential slot (new r7) | Model form, Connection origin credential (*2026-12-16, `00` §31:* one per origin card; *r8, `00` §20.5:* one per Connection, was per rule), GitRepository binding, Endpoint form | a two-way choice: pick a console Credential (picker as UI-5) **or** enter Secret name + key; exactly one can be submitted; switching clears the other; no "create Credential" action | UI-5, UI-19, UI-21; FR-047, FR-048 |
| IT-UI-31 | Generate button (new r7) | Credential create and edit form | Generate fills the text field with `whsec_` + base64 of 32 random bytes generated in the browser — no request is sent (MSW unhandled-request assertion; D-Q-43, Q-50); the user can edit the generated text before save; typed values are allowed | UI-12; FR-043; `00` §19.2 |
| IT-UI-32 | Provider change confirmation (new r7) — **Post-MVP** (2026-12-12 r9, `00` §21.7, §21.8: no second provider in the MVP; FR-057) | Model edit form with entered field values; change provider; cancel; change again and confirm; change provider with no entered values | confirmation shown only when entered values would be erased; cancel keeps provider and values; confirm switches and clears the erased values; no confirmation when nothing would be erased | UI-19; FR-057; `00` §19.4 |
| IT-UI-33 | Model API note on the Worker (new r7) | Worker page with two Models (MSW) | for each Model shown, an informational message with that Model's API URL and path (`baseUrl`) and a general note that these APIs are permitted for the Worker's agents | UI-7; FR-058; `00` §19.3 A-30 |
| IT-UI-34 | Credential delete confirmation (new r7); blocked Delete (*revised 2026-12-12 round 8, `00` §20.3*) | delete a Credential; *r8:* as `bob` and as `alice`, open (a) a Credential used by a Model, (b) a Worker holding a Model and a Prompt, (c) an unrelated Prompt; then MSW answers a Delete of (c) with 409 `{code: inUse, contains: ["Model 'alpha'"], referrers: ["Worker 'review'"]}` | the confirmation states that the value is deleted and lists nothing else to be removed; *r8:* (a), (b) for both roles: Delete disabled with the tooltip "Remove this object's relationships before deleting it." and the page lists the objects it holds and the objects that use it, by kind and name; (c) Delete enabled; on the 409 the error box shows "It holds:" `Model 'alpha'` and "It is used by:" `Worker 'review'` | UI-15, UI-40; FR-037, FR-045, FR-200 |
| IT-UI-35 | Edit conflict message (new r7, A-31) | MSW returns the IT-API-53 error on save | message shows the conflict, the change commit and the commit merged into; no automatic reload, no merge UI | UI-14; `00` §19.5 A-31; FR-034 |
| IT-UI-36 | URL fields behind a fixed `https://` label (new 2026-12-12 round 8) | Connection form (origin URL), GitRepository form (remote URL), Model form (API endpoint), `webhook` Endpoint form (external-system configuration URL); in each: type `api.example.com/v1`; paste `https://api.example.com/v1`; clear the input; open an existing object whose stored URL is `https://h.example/p` | each field shows a non-editable `https://` label before the input; the request body carries `https://api.example.com/v1` for both the typed and the pasted value (the pasted `https://` is not doubled); a cleared optional field is not sent; the stored URL is shown as `h.example/p` behind the label; no control offers another scheme | UI-50; FR-050, FR-170; `00` §20.4 |
| IT-UI-37 | DNS-label inputs (new 2026-12-12 round 8) | name field of every kind's create form and a Connection origin name; type `My_API.Name-1`; paste `ABC def` | the FR-030 rule is shown next to each field; the input has `autocapitalize="off"`, `autocorrect="off"`; the value becomes `myapiname-1` while typing and `abcdef` after the paste (uppercase lowercased, other characters dropped); the request body carries the filtered value | UI-51; FR-030, FR-171; `00` §20.13 |
| IT-UI-38 | Disabled checkbox labels and required marks (new 2026-12-12 round 8) | crawl every create and edit form as `bob` and `alice`, incl. the Endpoint form with the external base URL unset (variant X) | every disabled checkbox (permission flags for `bob`, "Admin relate" on Prompt / Credential, the unconfigured Endpoint side) has its label text in the disabled style (computed colour equals the disabled-text token), enabled ones do not; every required field's label ends with `*` and every form with a required field shows "* required"; no optional field is marked | UI-52, UI-53; UI-3, UI-6, UI-21; `00` §20.14, §20.15 |
| IT-UI-39 | Dark mode switch (new 2026-12-12 round 8) | crawl every route (incl. any console screen shown before sign-in) with the browser colour scheme emulated as `light` and as `dark` and empty storage; toggle the switch; reload; open a second browser context | a "Dark mode" switch at the top of every screen; with nothing stored the theme follows the emulated preference; after toggling, the theme changes and stays changed across reload and route changes in that browser context; a new context starts again from its own preference; no request carries the choice (MSW assertion) and no secret value is in browser storage | UI-54; NFR-001; `00` §20.20 |
| IT-UI-40 | Connection form: origins, optional rules, a credential per origin (new 2026-12-12 round 8; *revised 2026-12-16, `00` §31:* was "one credential") | as `alice`: new Connection; add origins `api` and `hooks`; on `api` add two rules (path `/repos/acme`, GET + HEAD; path `/rate_limit`, GET) and remove the second; on `hooks` add one rule and remove it again; pick one Credential on `api` only (*2026-12-16; r8: one Credential for the Connection*); save (MSW records the body); open the MSW fixture Connection whose rules carry ids `r-1`, `r-2` and edit one rule's path | each origin shows its own rule list; a rule row has a path-prefix input and method checkboxes only — no name field, no match-type selector, no per-rule credential control; no rule id is rendered anywhere (DOM text and attributes visible to the user); an origin without rules shows the "every method on every path is allowed" hint, one with rules the "only matching requests" hint, and removing the last rule brings the first hint back; *(2026-12-16, `00` §31; was "exactly one credential section for the Connection, stating it is sent to every origin; the request body has `spec.credential` once")* each origin card has its own credential section stating it is sent only to that origin; the request body has `origins[api].credential`, no credential on `hooks` and no `spec.credential`; `rules: []` for `hooks`, and every rule as `{id, path, methods}`; on edit the ids `r-1`, `r-2` are sent back unchanged | UI-43; FR-090, FR-092, FR-094, FR-206; `00` §20.5, §31 |

### 3.14 Helm values validation — IT-HELM (new 2026-12-10 r2–r5)

*Revised 2026-12-11 r7:* `models.providers` (IT-HELM-16), upgrade refused when it would invalidate a Model (IT-HELM-19), r7 withdrawn keys (IT-HELM-20), OIDC admin group (IT-HELM-21), runtime namespace (IT-HELM-22) and two namespaces only (IT-HELM-08).

Harness: T0 `helm template` + `helm lint --strict` against `values.schema.json`, plus T1
console start-up checks (FR-144) with rendered values. Values files under
`test/fixtures/helm/values-*.yaml`.

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-HELM-01 | Required keys | T0 | omit `inbound.internal.baseUrl`; omit `runtime.kagent.harness.image` | schema error naming the key; `adc-console` start-up check fails with the same name (FR-144) | 04 §9.1; FR-141, FR-144 |
| IT-HELM-02 | Side ingress consistency | T0 | `inbound.external.ingress.create: true` without `gateway.name` / `hostname`; `hostname` ≠ host of `inbound.external.baseUrl`; side without `ingress` | schema errors for the first two; third renders no side route objects | 04 §9.1; 06 §6.2 |
| IT-HELM-03 | Base URL forms | T0 + T1 | `baseUrl` with path (`/int`), trailing `/`, query, `ftp://` | path accepted and rendered into `routes.yaml` `sides.<side>.basePath`; trailing slash normalised; query/scheme rejected (schema or start-up, consistent with IT-EP-01) | 04 §9.1; IT-EP-01 |
| IT-HELM-04 | Proxy settings (*Revised 2026-12-11 r7 third set*) | — | — | **Withdrawn (2026-12-11 r7 third set: `inbound.proxy.maxBodyBytes` removed with all Endpoint payload limits, `00` §19.6; the key is rejected, IT-HELM-20)** | — |
| IT-HELM-05 | Harness image digest | T0 | `runtime.kagent.harness.image` with tag only; with `@sha256:` | tag only: lint warning (not error, 04 §9.1; I-50); digest: clean; Harness `adc-kagent` rendered with the image in `namespaces.runtime` | 04 §9.1; 06 §5.2.1; V-28 |
| IT-HELM-06 | Withdrawn keys (*Revised 2026-12-11 r7*) | T0 | one values file per withdrawn key of 04 §9.1 (r2–r5 table and the 2026-12-10 list): `runtime.kagent.harnessProfiles`, `runtime.kagent.reasoning.enabled`, `runtime.kagent.gitBranchTemplate`, `runtime.egressGateway.llmListenerPort`, `webhooks.defaultId`, `endpoints.agents.internalBaseUrl`, `endpoints.webhookExternalURL`, `inboundProxy.*`, `workers.defaults.invocationMode`, `gitRepositories.rwBranchReminder`, `catalog.enabled`, *(r8, `00` §20.9)* `defaults.gitrepository.cloneInstructions` (replacement `gitRepositories.cloneRoot`), … | each rejected by the schema (`additionalProperties: false`) with a message naming the replacement key — or, if I-49 decides "ignore", accepted with a deprecation warning and no effect (parameterised) *r7:* r7 withdrawn keys: IT-HELM-20. | 04 §9.1; I-49 |
| IT-HELM-07 | Default template | T0 + T2 | `runtime.kagent.defaultTemplate.{name, spec}` set; unset | rendered AgentTemplate `adc-default-kagent` in `namespaces.runtime`; unset → chart default; adapter merge uses it (IT-RAG-05) | 04 §9.1; 06 §3.6.1 |
| IT-HELM-08 | Two namespaces (*Revised 2026-12-11 r7*) | T0 | default values; values with `namespaces.runtime: team-agents` | every runtime object (kagent Agents/AgentTemplates/ModelConfigs, Harness, their ExternalSecrets) in the runtime namespace taken from the Helm values; **everything else** (console, proxy, routing table, Gateways rendered by the chart, Credential Secrets, console-object ConfigMaps, egress objects) in the one console namespace `<console-ns>`; no other namespace is rendered; no `ClusterRole` granting Secrets cluster-wide | 04 §9.2; `00` §19.5 |
| IT-HELM-09 | NetworkPolicies (*Revised 2026-12-10 r6*) | T0 | default values; two-instance values | policies: kagent A2A port only from `adc-ingress`; `adc-ingress` only from the proxy instances (all instance pod labels); each instance's external port only from the external ingress Gateway; ops port 9090 only from Prometheus (*r7:* `adc-controller` withdrawn, A-28) — rendered per instance | 04 §3.17, §7.2; IT-PROXY-25/50/59 |
| IT-HELM-10 | DNS settings | T0 | `inbound.<side>.dns: {provider: external-dns, zone}`; `provider: none`; absent | external-dns annotations on generated routes only when a provider is set (adapter config rendered from the values); no DNS objects otherwise | 04 §9.1; D-Q-34; GAP-33 |
| IT-HELM-11 | One proxy instance by default (new r6) | T0 | default values | `inbound.proxy.instances` = `[{name: adc-inbound, sides: [internal, external], replicas: 2, ports: {internal: 8080, external: 8081, ops: 9090}}]`; one Deployment + Service `adc-inbound` with three ports, PDB `minAvailable: 1`, ServiceAccount `adc-inbound-proxy`; routing-table `sides.*.instance: adc-inbound` (via the controller config) | 04 §3.17, §9.1; FR-188; `00` §18.3 |
| IT-HELM-12 | Two proxy instances (new r6) | T0 + T3 (variant I2) | `values-i2.yaml`: `adc-inbound-internal` (`sides: [internal]`, port 8080) and `adc-inbound-external` (`sides: [external]`, port 8081) | two Deployments + Services, each with only its side port and ops; shared ServiceAccount; side ingress routes reference the serving instance (IT-RAG-52); T3: both sides served (IT-PROXY-59) | 04 §9.1 (two-instance alternative); FR-188; `00` §18.3 |
| IT-HELM-13 | Instance validation (new r6) | T0 + T1 | `instances: []`; three entries; a configured side served by two instances; a configured side served by none; an instance without the port of a side it serves; duplicate or non-DNS-label names; `sides: []` | schema error (1–2 entries, unique DNS-label names, non-empty `sides`) or start-up error naming `inbound.proxy.instances[<i>]` for each | 04 §9.1 schema; 06 §6.1 |
| IT-HELM-14 | r6 withdrawn keys (*Revised 2026-12-11 r7*) | T0 | one values file each: `inbound.proxy.service`, `inbound.proxy.ports`, `inbound.proxy.replicas`, `inbound.proxy.trustForwardedHeaders`, `runtime.kagent.reasoning.enabled`, `runtime.egressGateway.llmBaseUrl`, `runtime.egressGateway.llmListenerPort` | each rejected naming the key | 04 §9.1 withdrawn keys |
| IT-HELM-15 | Limits (new r6) | — | — | **Withdrawn (2026-12-11 r7: not requested — configurable limits; only the decided 64 KiB Prompt limit applies (IT-API-43); the 1 MiB payload limit is withdrawn too, `00` §19.6)** | — |
| IT-HELM-16 | `models.providers` schema (*Revised 2026-12-11 r7*) | T0 | shipped values; 08 fixture; invalid: unknown provider key, field without `type`, enum without `values`, duplicate model id | shipped and fixture values pass; *(r7 third set)* the common ModelConfig fields are listed once under `models.commonFields`, provider-required fields carry `required` with a default (Bedrock region `us-east-1`; `00` §19.6 Q-52, Q-53; post-MVP, `00` §21.7); the shipped field set per provider equals `02` FR-056 / `06` §3.2 (names, types, enum values, defaults from research `kagent-modelconfig.md`); *(Revised 2026-12-12 r8, `00` §20.19)* Anthropic `maxTokens` has no `default`; invalid cases fail naming the key | 04 §9.1; 05 §3.2.1; FR-056; `00` §19.4, §20.19 |
| IT-HELM-17 | Per-kind defaults (*Revised 2026-12-11 r7*) | T0 + T1 | shipped values; `defaults.widget`; `defaults.model.permissions.adminEdit: "yes"`; `defaults.endpoint` omitted; variants K and K2 | shipped: `adminEdit` true for Model, Connection, GitRepository, Credential, Endpoint, false for Worker, Prompt; adminConnect false; Endpoint `internal: true`, `external: false`; unknown kind and non-boolean flag → errors naming the key; *(r8, `00` §20.1)* a `defaults.<kind>.permissions.adminRelate` key → error naming the key (withdrawn); omitted kind → chart default; K/K2 as 08 §4.1 | 04 §9.1; 05 §2.2.1; ADR-011; FR-145 |
| IT-HELM-18 | Configuration delivery (*Revised 2026-12-11 r7*) | T0 | default values; change `models.providers` or `defaults` | `adc-config` ConfigMap contains both (mounted in the console); the pod template carries a checksum annotation that changes with either (IT-CTRL-20) | 04 D-Q-41 |
| IT-HELM-19 | Upgrade fails when it would invalidate a Model (new r7; *revised 2026-12-12 r9, `00` §21.8:* the MVP uses model `claude-fable-5-2` for `stub-o1` and field `cacheTTL: 1h` / value `1h` for `reasoningEffort: high` / `high`; the OpenAI variant is post-MVP) | T3 (variant M) | install with the fixture `models.providers`; create Models using model `stub-o1`, field `reasoningEffort: high`, field `promptCaching`; `helm upgrade` with values that (a) remove `stub-o1`, (b) remove `high` from `reasoningEffort.values`, (c) remove field `promptCaching`, (d) remove an unused model / field; *(r7 third set)* (e) unset the external base URL while an Endpoint has `external: true` | (a)–(c), (e): the upgrade fails (pre-upgrade hook `adc-models-check`, which reads the console-object ConfigMaps from the cluster), the error names the blocking Model / Endpoint and the model id / value / field / base URL; the release stays on the previous revision; (d) succeeds | 05 §3.2.1; FR-056, FR-174; DM-INV-41; `00` §19.3 A-42, §19.4 |
| IT-HELM-20 | r7 withdrawn keys rejected (new r7) | T0 | values setting any of: rate-limit, dedupe, accept-timeout, reveal, idle-timeout, `tls.caBundleRef`, gateway-token rotation, audit, `limits.*`, `models.available`, effort defaults, a second console namespace; *(r7 third set)* `inbound.proxy.maxBodyBytes`, `defaults.endpoint.webhook.*`, a console namespace other than the release namespace | schema error naming the key | 04 §9.1; `00` §19.1, §19.5 |
| IT-HELM-21 | OIDC and admin group (new r7) | T0 | values without the OIDC issuer / client; without the admin group; with both | the first two fail naming the key; the admin group value is rendered into the console configuration. *(2026-12-14, `00` §26.1 item 3; `09` A-70 answered:)* `auth.adminSubjects: [s1, s2]` renders ConfigMap `adc-admins` in the console namespace with data key `subjects` = `s1\ns2\n` (one `sub` per line), mounted into the console; `auth.adminGroup` is kept and rendered as before. | 04 §9.1; FR-002, FR-003; `00` §19.3 A-23 |
| IT-HELM-22 | Runtime namespace from values (new r7) | T0 | `namespaces.runtime` unset; set to `team-agents` | unset fails naming the key (or uses the documented chart default, `04` §9.1); set → see IT-HELM-08 | 04 §9.1; `00` §19.5 |

### 3.15 Harness image — IT-HIMG (new 2026-12-10 r2–r5)

This project builds the kagent harness image (`FROM golang-adk` + `curl`, `jq`; `git` from the base)
per kagent release (06 §5.2.1, V-28; GAP-27 resolved). CI stage S0b (§1.4) runs
`container-structure-test` and a T3 smoke.

| ID | Purpose | Tier | Setup / steps | Expected | Traces-to |
|---|---|---|---|---|---|
| IT-HIMG-01 | Tools present | T0 (structure test) | run `curl --version`, `jq --version`, `git --version` as UID 65532 in the image | all exit 0; binaries on `PATH`; no package manager needed at runtime *(2026-12-14 G2, SP-21: confirmed for kagent 1.1.0-beta1 — curl 8.23.0, jq 1.8.2, git 2.54.1 in `/usr/bin`; `git` comes with the base)* | GAP-27; `00` §15.5; AC-GITREPO-13 (cause) |
| IT-HIMG-02 | Base and user unchanged | T0 | inspect image config vs the pinned `golang-adk` base for the kagent version | same entrypoint, user 65532, workdir, env; only added files are the tools and their libraries; base digest recorded in a label *(2026-12-14 G2, SP-21: user `65532:65532`, `HOME=/home/kagent`, cwd `/data/workspace` as in the base)* | 06 §5.2.1; V-28 |
| IT-HIMG-03 | Agent uses the tools through the gateway | T3 | Runtime Agent with `stub-llm #script:sh` (one line; *2026-12-14 G2, SP-21:* the directive is `#script:sh`, not `#script:shell`) running `curl -s -H "X-ADC-Gateway-Token: kagent-credential-injected" $GW/c/echo-a-items/<o>/items/1 | jq .id` and `git -c http.extraHeader="X-ADC-Gateway-Token: kagent-credential-injected" ls-remote $GW/c/<repo>/git<path>` | `echo-origin` / git server records with injected Credentials; outputs returned to `stub-llm` *(SP-21 c1, g4:)* echo-origin gets the Credential and no `X-ADC-Gateway-Token`; the git server gets `GET info/refs?service=git-upload-pack` with the Credential; without the header: curl `401` `authentication failed`, git `could not read Username` (exit 128) | FR-103, FR-112; AC-GITREPO-13 (cause) *(Revised 2026-12-14, owner decision A6, `00` §25: no `X-ADC-Gateway-Token` header and no `http.extraHeader`; `$GW/c/<c>` becomes the per-Connection URL `http://adc-egress-<c>.<console-ns>.svc.cluster.local:8080`; the 'without the header → 401' expectation is withdrawn.)* |
| IT-HIMG-04 | Image matches the kagent release (*Revised 2026-12-11 r7*) | T2 | Helm values pin kagent version K and the image built for K | Harness accepted and Agents become ready with `stub-llm` (observed by the test) *(2026-12-14 G2, SP-21: observed for the matching release — Agent `Ready`, `status.workloadImage` = the pinned digest; the mismatched-version case was not run)* | 04 R-23; V-28 |
| IT-HIMG-05 | Vulnerability and SBOM gate | — | — | **Withdrawn (2026-12-11 r7: not requested — vulnerability / SBOM gate)** | — |


---

## 4. Golden fixtures catalogue

All paths are relative to the repository root. Fixtures contain **no secret values**: secret
inputs are canary placeholders (`${CANARY:<credential>}`) substituted at run time by the harness
from a per-run generator (`test/canary/gen.go`); generated canaries are never committed.
*Revised 2026-12-10:* console manifests are ConfigMap envelopes; storage, status, LLM-route,
inbound-route, routing-table, default-template and endpoint goldens added; A2A invocation
fixtures withdrawn (recordings now only feed `fake-a2a` as the `adc-ingress` upstream). *Revised 2026-12-10 r2–r5:* Endpoint fixtures, ingress/DNS goldens, the 06 §6.5 routing table, Helm-validation and harness-image fixtures added; catalog, LLM-route, reasoning-flag, harness-profile and Connection-webhook fixtures withdrawn. *Revised 2026-12-10 r6:* models list (08 §4.1) and per-kind defaults variants (shipped, K, K2, M), OpenAI ModelConfig goldens, agentgateway inbound policy goldens (G-INB-REWRITE, G-INB-WEBHOOK), the r6 routing table (instances, `maxBodyBytes`, no `modes`), two-instance values (variant I2) added; A2A request vectors reduced to A2A 1.0 names; `generateCredential`, kagent-remainder and agent-card recordings withdrawn; `stub-llm` OpenAI mode and the post-rewrite `agent-recorder` expectations of 08 §3.3 adopted.

| Path | Purpose | Used by |
|---|---|---|
| `test/fixtures/console/baseline/{credentials,models,prompts,connections,gitrepositories,endpoints,workers}/*.yaml` | Console objects of the 08 §4 fixture set (`stub-a`, `stub-open-rel`, `p-safety`, `echo-a-items`, `gh-test-*`, `at-alpha`, `at-rel-src`, `at-hook`, `anthropic-inference` (existing), `pinned-token`, Endpoints `ep-open`, `ep-hook`, `ep-bearer`, `ep-bearer-2`, `ep-off`, `ep-locked`, `ep-user`, `ep-user-rel`, `ep-pinned` with Credentials `ep-hook-secret`, `ep-bearer-token`, `ep-bearer-2-token`, `ep-dev-token`, `ep-dev-token-2`, …; Models `oai-default`, `oai-high`, `oai-plain` (r6)) as **ConfigMap envelopes** in canonical serialisation (05 §2.0, §8.1); flags exactly as 08 tables (*Revised 2026-12-10 r2–r5:* `hook-main`, `at-reason`, `haiku-none` and access-mode GitRepositories removed; *r6:* Endpoint Credentials are separate objects created before their Endpoints — no generated-with-Endpoint Credentials) *r7:* no `existing` or pinned Credentials (`anthropic-inference`, `pinned-token` removed); every Model has `baseUrl`, one credential slot and `fields`; fixtures include `secretRef` slots (`platform-anthropic`, `ext-token`, `ext-bearer`, Secrets created by the test). | IT-OS, IT-PM, IT-API, IT-GIT, IT-RAG, IT-SWAP, IT-UI resource generation |
| `test/fixtures/console/invalid/*.yaml` | One manifest per invariant violation (DM-INV-01…42, withdrawn invariants removed), named `<inv-id>-<case>.yaml`, incl. envelope violations (DM-INV-30/31), Endpoint rules (DM-INV-33…39), r6 limits and lists (DM-INV-20 64 KiB, DM-INV-41 models list, DM-INV-42 auth headers) and withdrawn fields (`harnessProfile`, `invocationMode`, `accessMode`, `inbound`, `generateCredential`) *r7:* withdrawn invariants (DM-INV-18/21/22/29/32/37) removed; added: credential slot XOR (DM-INV-33/41), Model without `baseUrl`/credential, `FieldNotAvailable` cases. *r7 third set:* DM-INV-35/40 removed; added DM-INV-43 (id label missing / ConfigMap name ≠ `<kind>.<id>`). | IT-ADM-05/06/12/17/18, IT-API-17/31/40/42/43/44, IT-CTRL-07/08/16/18, IT-CODEC-05/06/12 |
| `test/fixtures/storage/configmap/<kind>-<case>.yaml`, `…/invalid/<case>.yaml` | `ObjectCodec.Encode` goldens per kind and decode-error cases (new) | IT-CODEC-01…11, IT-GOW-05, IT-GIT-01 |
| `test/fixtures/storage/crdfake/<kind>-<case>.yaml` + `test/crds/crdfake/*.yaml` | Same logical objects through the test-only `crdfake` codec; its CRDs for envtest (new) | IT-SWAP-01…07 |
| `test/fixtures/status/<kind>-<case>.yaml` | **Withdrawn (2026-12-11 r7: not requested — status ConfigMaps, `00` §19.5)** | — |
| `test/fixtures/policy/matrix.yaml` | Machine-readable spec §5 (57 rows; invoke and harness-override rows marked withdrawn; Endpoint and subscription rows) + composite cases; schema-checked against the spec table by a doc-lint job | IT-PM-01, IT-PE |
| `test/fixtures/policy/kinddefaults/{shipped,k,k2,flipped}.yaml` | `KindDefaults` inputs (new r6): chart-shipped defaults, 08 variants K and K2, and the all-`adminEdit`-flipped variant of the 04 §4.2.2 test obligation; the same data renders `values-t1{,-k,-k2}.yaml` | IT-PE-27…31, IT-PM-01/15/16, IT-UI-02/27, IT-HELM-17 |
| `test/fixtures/models/providers-{fixture,m,invalid-*}.yaml` | `models.providers` (*Revised 2026-12-11 r7*; *r9, `00` §21.7, §21.8:* MVP fixture `anthropic` only, `openai`/`bedrock` in a separate post-MVP fixture): the 08 §4.1 fixture providers with models and field definitions (`reasoningEffort` enum, `promptCaching`, …), variant M (a model id, an enum value and a field removed — for IT-HELM-19) and invalid definitions | IT-MCAT, IT-API-40/41, IT-UI-19/32, IT-HELM-16/19 |
| `test/fixtures/policy/scenarios/*.yaml` | Hand-written before/after pairs for chain diff, attribute changes, contains rules, subscriptions, Endpoint updates/enable/disable, Endpoint `credentialRef`, delete of containers (*harness override: Withdrawn r2–r5*) | IT-PE-07…11/16…26 |
| `test/fixtures/lifecycle/*.yaml` | **Withdrawn (2026-12-11 r7: not requested — lifecycle states from ArgoCD/status, `00` §19.5)** | — |
| `test/fixtures/argocd/app-{synced,outofsync,running,failed,degraded,unknown}.yaml` | **Withdrawn (2026-12-11 r7: not requested — ArgoCD sync monitoring, `00` §19.5)** | — |
| `test/fixtures/commits/<case>.txt` | Expected commit subject/body/trailers for create, update, delete, value write, set-flags, multi-object, init | IT-GOW-06, IT-GIT-03…06/11 |
| `test/fixtures/prompts/<case>.input.yaml` + `<case>.golden.txt` + `<case>.segments.json` | Renderer inputs and expected rendered text/segments; cases: order, inline, duplicates, template-literal, generated-sections (tool-neutral, no branch convention), size boundaries, CRLF/BOM (*rw-branch per model: Withdrawn r2–r5*) | IT-PR, IT-PRS |
| `test/fixtures/golden/<case>/input/*.yaml` | Console objects per adapter golden case: `MODEL-BASIC`, `MODEL-ENDPOINT`, `MODEL-EFFORT-DEFAULT` (new r2–r5), `PROMPT`, `WORKER-CHAIN`, `WORKER-FANOUT`, `WORKER-NO-EGRESS`, `WORKER-ZERO-MODELS`, `TEMPLATE-MERGE`, `ENDPOINT`, `ENDPOINT-SIDES`, `ENDPOINT-OFF` (new r2–r5), `CONN-ECHO-A-ITEMS`, `CONN-OBSERVABILITY`, `CONN-SAME-ORIGIN`, `GITREPO`, `WORKED-EXAMPLE` (= 06 §9), `MODEL-OPENAI-EFFORT`, `MODEL-OPENAI-DEFAULT` (new r6). *Withdrawn (2026-12-10 r2–r5):* `MODEL-REASONING`, `MODEL-CLAUDE-HARNESS`, `LLM-*`, `INBOUND` (→ `ENDPOINT`), `GITREPO-RW/RO-API/RO-GIT` (→ `GITREPO`), `CONN-WEBHOOK`, `HARNESS-CHANGE` *r7:* Model cases replaced by `MODEL-ANTHROPIC`, `MODEL-OPENAI`, `MODEL-SECRETREF` and `MODEL-BEDROCK` (blocked on SP-38); `MODEL-BASIC`, `MODEL-ENDPOINT`, `MODEL-EFFORT-DEFAULT`, `MODEL-OPENAI-EFFORT`, `MODEL-OPENAI-DEFAULT` withdrawn. | IT-RAG-01…52, IT-RA |
| `test/fixtures/golden/<case>/expected/<namespace>/<Kind>-<name>.yaml` | Expected kagent (`Agent`, merged `AgentTemplate`, `ModelConfig`, `EgressPolicy`, prompt/worker `ConfigMap`), agentgateway (`AgentgatewayBackend`, `HTTPRoute` — egress, inbound `<a>-inbound` — `AgentgatewayPolicy` incl. `<a>-inbound-limits` and, *r6*, `<a>-inbound-rewrite` and `<a>-ep-<e>-webhook`), ingress (`HTTPRoute adc-ep-<e>-<side>` with DNS annotations per values variant), ESO (`ExternalSecret`, `PushSecret`) and `<console-ns>/adc-inbound-routes` objects, normalised *r7:* namespaces are the runtime namespace and `<console-ns>` only (`00` §19.5); no `<a>-inbound-limits`; rewrite/webhook policy goldens blocked on SP-36/SP-35 *(2026-12-12 G1: unblocked, shapes `06` §6.3–§6.4)*. | IT-RAG, IT-RA-17/23, IT-RAG-27/28 (T3 apply) |
| `test/fixtures/golden/<case>/expected/adc-status/*.yaml` | **Withdrawn (2026-12-11 r7: not requested — status ConfigMaps, `00` §19.5)** | — |
| `test/fixtures/inbound/routes-<case>.yaml` | Routing-table goldens (06 §6.5) shared between C7 (writer) and C17 (loader): baseline, base-path per side, no-external, disabled-Endpoint, zero-model, broken, hash-mismatch, unknown type (plug-in), `version: 2` (*Revised 2026-12-10 r2–r5*); *r6:* `r6` (`sides.<side>.instance`, `maxBodyBytes`, no `modes`, webhook `forwardHeaders`), `two-instances`, and invalid r6 variants (`maxBodyBytes` > 1 MiB, withdrawn fields, auth header in `forwardHeaders`) *r7:* no per-Endpoint `maxBodyBytes`; `secretRef` case added. | IT-RA-17, IT-RT-01…14, IT-PROXY-28/58, IT-EAUTH-07 |
| `test/fixtures/runtime/kagent/inbound-policy/{rewrite,webhook}-<case>.yaml` | G-INB-REWRITE and G-INB-WEBHOOK (new r6): generated `AgentgatewayPolicy` objects of the `InboundPolicyGenerator` (06 §6.3–§6.4) per case (one / several rules, preamble and header lists with characters needing CEL escaping, no `includeHeaders`) | IT-IPG-01…08, IT-RAG-47/48 |
| `test/fixtures/helm/default-templates/{adc-default-kagent,d2}.yaml` | Helm default AgentTemplate (MCP tools, Skills, plugins, data sources, owned fields to be ignored) and a D = 2 variant (*Revised 2026-12-10 r2–r5:* one template, no per-profile files) | IT-RA-19, IT-RAG-34…36, IT-API-23, IT-PRS-05 |
| `test/fixtures/endpoints/baseline.json` | Expected Endpoint URLs (`<base>/<e>/<w>-<m>` per enabled side; *r6:* no card URLs while `AgentCardRouted=false`) for the baseline Workers and Endpoints (*Revised 2026-12-10 r6*) | IT-EP-08, IT-API-22/36, IT-UI-16/23 |
| `test/fixtures/runtime-status/{agent,modelconfig,httproute,externalsecret,pushsecret}-<condition>.yaml`, `…/dns-<state>.json`, `…/proxy-status-<case>.json` | **Withdrawn (2026-12-11 r7: not requested — runtime status read by the console, `00` §19.5)** | — |
| `test/fixtures/eso/reveal/<case>.yaml` | **Withdrawn (2026-12-11 r7: not requested — reveal copies, A-36)** | — |
| `test/fixtures/helm/values-{golden,golden-internal-noingress,golden-no-external,golden-dns-none,golden-basepath,golden-proxy-2inst,t1,t1-k,t1-k2,t1-openlimit,kind,kind-i2,kind-k,kind-k2,kind-m,faults,webhook-on,crdfake}.yaml` | Helm values per tier/variant (namespaces, `inbound.<side>.{baseUrl, ingress, dns}`, `inbound.proxy.*` incl. `instances[]` and identity key, `models.available[]` (08 §4.1 list), `defaults.<kind>`, harness and default template, short timeouts, telemetry to collector file exporter, storage backend) (*Revised 2026-12-10 r2–r5:* `golden-reasoning-off`, `golden-claude`, LLM base URL, harness profiles and `webhooks.defaultId` withdrawn; *r6:* two-instance (I2), K, K2, M variants added; `inbound.proxy.{service, ports, replicas}` replaced by `instances[]`) *r7:* `t1-openlimit`, `golden-no-external` and `webhook-on` withdrawn; `models.providers` replaces `models.available[]`; two namespaces (`namespaces.runtime` + `<console-ns>`). | all tiers |
| `test/fixtures/helm/schema/{valid,invalid,withdrawn}/*.yaml` | One values file per schema rule and per withdrawn key of 04 §9.1 (new r2–r5; *r6:* instances, models list, `defaults`, limits, r6 withdrawn keys) *r7:* `models.providers`, OIDC admin group, runtime namespace and r7 withdrawn keys (IT-HELM-16, -19…22). | IT-HELM-01…18 |
| `test/fixtures/catalog/**` | **Withdrawn (2026-12-10 r2–r5: Connector catalog withdrawn)** | — |
| `test/fixtures/catalog/extra/*.yaml` | **Withdrawn (2026-12-10 r2–r5: Connector catalog withdrawn)** | — |
| `test/fixtures/webhooks/github/<event>.json` + `.headers` + `.sig` | GitHub-format payloads (push, issues, workflow_run), headers incl. `X-GitHub-Delivery`, precomputed signatures for a fixed test secret (*r7 fourth answer, `00` §19.7 Q-58:* signed in GitHub format, `X-Hub-Signature-256: sha256=<hex>` keyed with the whole `whsec_…` test secret string; I-78 resolved) (non-canary, test-only), plus the expected converted A2A 1.0 `SendMessage` per event (*r6:* produced by the agentgateway webhook policy; the same expectation applies to the Conditional proxy fallback) *r7:* the expected converted message is **blocked on SP-35**; no fallback. *(2026-12-12 G1, SP-35:* unblocked — the expected message is the `06` §6.4 `SendMessage` with the text `<preamble>\n\n<Header>: <value>…\n\n<raw body>`.) | IT-WV-09/10, IT-IGW-04, IT-WCONV (Conditional), IT-PROXY-01…10 |
| `test/fixtures/webhooks/standard/*` (new r7 third set) | Standard Webhooks v1 vectors: body, `webhook-id`, `webhook-timestamp`, `webhook-signature`, secret `whsec_…` (test-only, non-canary) | IT-WV-01/02, IT-PROXY-01 |
| `test/fixtures/webhooks/vectors.yaml` | Edge vectors (*Revised 2026-12-11 r7 third set*): empty body, a 2 MiB body, non-JSON, unicode-escaped JSON, non-UTF-8, entry without `v1,`, non-base64 signature | IT-WV-02, IT-IGW-05 |
| `test/fixtures/inbound/requests/<case>.http` | Raw HTTP request vectors for the proxy (new r2–r5): status-order matrix inputs, A2A 1.0 request forms (`SendMessage` with and without `configuration.returnImmediately`, `SendStreamingMessage`, `GetTask`, `CancelTask`, push-notification-config methods; header `A2A-Version: 1.0`), AC-ENDPOINT-15 pass-through targets, oversize bodies, header-hygiene cases (*Revised 2026-12-10 r6:* v0.3 names removed, checked by IT-IGW-12) | IT-PROXY-43/46/55…58, IT-IGW, IT-EAUTH, IT-MODE (Conditional) |
| `test/fixtures/a2a/fake-scripts/*.yaml` | `fake-a2a` scripts as the `adc-ingress` upstream: complete, stream-n, delay, fail, busy, refuse, and (*r6*) agentgateway-like answers (`400` mode error, `202 {taskId}`, `404`, `405`, `429`) for pass-through checks; slow-accept only for Conditional IT-PROXY-53. *(kagent-router mode answering 404 for remainders: Withdrawn (2026-12-10 r6: remainders never reach kagent).)* *r7:* slow-accept script withdrawn (A-40). | IT-PROXY (T1) |
| `test/fixtures/a2a/kagent-<version>-{send,send-async,stream,gettask,canceltask,webhook-converted}.jsonl` | Recorded real kagent A2A 1.0 exchanges captured **through the proxy and agentgateway** (SP-05, SP-23, SP-32, SP-35); replayed by `fake-a2a` / `agent-recorder` to keep the fakes faithful (*r6:* `card` and `remainder-404` withdrawn — card not routed, remainders dropped by agentgateway) *r7:* `webhook-converted` recorded only once SP-35 reports. *(2026-12-12 G1:* SP-35 reported — `webhook-converted` can be recorded in the SP-35 K1 shape; SP-32 captured `send`, `send-async`, `stream`, `gettask` for kagent 1.1.0-beta1 **directly**, not yet through the proxy and agentgateway as this row requires; `canceltask`: `06` V-37.) *(2026-12-14 G2: SP-31 / SP-23 captured `send` and `stream` through the proxy and agentgateway, `test/spikes/sp-31/out/kagent-cases.jsonl`, `test/spikes/sp-23/out/s1-int-bearer.jsonl` — client side only.)* | IT-PROXY-17…19, IT-IGW-02/04 |
| `test/fixtures/llm/<case>.jsonl` | **Withdrawn (2026-12-10 r2–r5: strict thinking mode no longer needed, IT-LLM withdrawn)** | — |
| `test/fixtures/oidc/{claims-admin,claims-user,claims-nogroups,jwks-rotated}.json` | `mock-oidc` configurations *r7:* `jwks-rotated` withdrawn. | IT-AUTHN |
| `test/fixtures/telemetry/expected-spans.yaml` | **Withdrawn (2026-12-11 r7: not requested — span-tree assertions)** | — |
| `test/fixtures/telemetry/expected-metrics.yaml` | **Withdrawn (2026-12-11 r7: not requested — metric-name assertions)** | — |
| `test/fixtures/ui/resources/*.json` | API resources incl. `allowedActions` (with `changeContainedLists`, `enableDisable`) computed by the real PolicyEngine at build time; E37/E40/E41/E44 fixtures (*E38: withdrawn 2026-12-16, adc-dqr.6.2*) | IT-UI |
| `test/fixtures/ui/msw/*.ts` | MSW handlers (problem responses) generated from OpenAPI examples; unhandled-request assertion | IT-UI |
| `test/fixtures/fuzz/<target>/*` | Seed corpora for fuzz targets (`FuzzAuthorizeChange`, `FuzzVerify`, `FuzzDecodeEnvelope`, `FuzzRouteTable`, `FuzzSplitPath`, `FuzzBearerAuth`, `FuzzGeneratePolicy` (new r6); `FuzzClassify`, `FuzzConvert` Conditional (D-Q-39); `FuzzCallerHeader` withdrawn) *r7:* `FuzzClassify`, `FuzzConvert` withdrawn (A-40). | IT-PE-14, IT-WV-07, IT-CODEC-11, IT-RT-08, IT-EAUTH-08, IT-IPG-04, IT-MODE-07, IT-WCONV-05 |
| `test/kind/{cluster.yaml,platform/*.yaml}` | kind config (Calico CNI) and platform manifests (kagent, agentgateway with `adc-egress`/`adc-ingress`, side Gateways `adc-internal`/`adc-edge`, external-dns → `stub-dns`, cert-manager test CA, ESO stores incl. PushSecret-capable `ext-fake`, ArgoCD, Gitea, Dex, collector, toxiproxy, stubs) pinned by version *r7:* no `ext-fake` store; ArgoCD only as the platform's sync of the GitOps repo (never read by the console). *r9 (`00` §21.2, §21.4):* Vault (KV v2) manifests backing `adc-store` for install variant V (§1.2); BIND9, MetalLB and the Cloudflare external-dns instance are dev-cluster only, not in these manifests (§1.2). | T3 |
| `test/stubs/{echo-origin,stub-llm,hook-sender,a2a-caller,agent-recorder,stub-dns,stub-mcp,adc-test-skill}/` | Stub images of 08 §3.3 (shared with system tests); `stub-llm` with **Anthropic and OpenAI modes** (OpenAI mode post-MVP, `00` §21.8; records `reasoning_effort` / `reasoning.effort` and `max_completion_tokens`, *r6*); `agent-recorder` as the A2A backend behind `adc-ingress` (variant R) recording the request **after** agentgateway's rewrite and policies (expected `POST /agents/adc-runtime/<a>`, no remainder, no query, *r6*) and formerly as harness image (08 variant P, withdrawn in the final pass); *`stub-llm #mode:thinking-strict`: Withdrawn r2–r5* | T3 |
| `test/stubs/{fake-a2a,fake-proxy-status,fake-dns-check,git-http,mock-oidc}/`, `test/storage/{memstore,crdfake}/`, `test/argo/fake/` | T1 fakes (Go packages, also runnable as Pods where applicable); storage fakes pass the shared contract suites *r7:* `fake-proxy-status`, `fake-dns-check`, the `memstore` status part and `test/argo/fake/` withdrawn (`00` §19.5). | T1, T2, T3 |
| `build/harness/{Dockerfile,structure-test.yaml}` | Harness image definition and container-structure-test (new r2–r5) | IT-HIMG-01…05 |
| `test/static/a2a-names.yaml` | Allow-list of A2A 1.0 method/field names and deny-list of v0.3 names for the sweep (new r6) | IT-IGW-12, IT-IPG-07 |

Golden maintenance: `make golden-update` regenerates expected files; a CI check fails if
goldens change without the PR label `golden-change`; every regenerated kagent/agentgateway golden
must pass IT-RAG-27/28 before merge; routing-table goldens are regenerated only together with
both C7 and C17 tests (IT-RA-17 and IT-RT-01 must pass on the same commit).

---

## 5. Fault-injection tests (degraded mode, 04 §6.4)

Harness: T3 with toxiproxy on console→git, proxy→`adc-ingress`, console→Kubernetes API and
kagent→`stub-llm`; `kubectl scale` for platform components and the proxy. Each test asserts the
console's or the proxy's own behaviour and recovery (no lost or duplicated commits). *Revised
2026-12-11 r7 (`00` §19.5, §19.1):* no test asserts a console status, condition or sync state;
IdP, collector, ArgoCD, status-namespace, reveal and crash-consistency rows are withdrawn; store
failures outside Kubernetes are blocked on SP-24 and DNS faults on SP-29. *(2026-12-12 G1: SP-24
reported; IT-FI-09 written.)*

| ID | Fault | Steps | Expected degraded behaviour | Recovery assertion | Traces-to |
|---|---|---|---|---|---|
| IT-FI-01 | Git server down (*Revised 2026-12-11 r7*) | toxiproxy `reset_peer` on git; load a page; save a Worker; set a Credential value | page loads and saves fail with 503 `gitUnavailable` (no queueing); Endpoint calls (all types) unaffected | after restore, the next save succeeds; git history has no commit for the failed requests | §6.4 git row |
| IT-FI-02 | Git slow | — | **Withdrawn (2026-12-11 r7: not requested — git latency bound)** | — | — |
| IT-FI-03 | Git credential revoked (*Revised 2026-12-11 r7*) | revoke the Gitea token out of band | saves fail with 503 `gitUnavailable` | after the token Secret is updated, saves succeed (restart allowed) | 04 C4 failure modes |
| IT-FI-04 | Git down during Credential create with value (*Revised 2026-12-11 r7*) | create a Credential with value | 503; `CredentialStore.Delete` compensation; no `adc-push-<cred>` remains | — | UC-2 5a |
| IT-FI-05 | ArgoCD down | — | **Withdrawn (2026-12-11 r7: not requested — ArgoCD availability handling; the console does not monitor sync, `00` §19.5)** | — | — |
| IT-FI-06 | ArgoCD lag | — | **Withdrawn (2026-12-11 r7: not requested — ArgoCD lag / sync failure reporting; A-28 rejected, `00` §19.5)** | — | — |
| IT-FI-07 | ArgoCD sync failure (*Revised 2026-12-10*) | — | **Withdrawn (2026-12-11 r7: not requested — ArgoCD lag / sync failure reporting; A-28 rejected, `00` §19.5)** | — | — |
| IT-FI-08 | ESO controller down (*Revised 2026-12-11 r7*) | scale ESO to 0; set a new value on `echo-a-token`; create a Credential with value; E16 display | value writes and display succeed (they use `adc-push-<cred>` directly); the console reports nothing about consumers (`00` §19.5) | — | §6.4 secret/ESO row |
| IT-FI-09 | Store outside Kubernetes failing (*Revised 2026-12-11 r7*) (*written 2026-12-12 G1, SP-24*) | T3 variant V: make Vault unreachable for ESO (store server repointed or blocked); create a Credential with value; delete another Credential; restore Vault | ~~Blocked on SP-24 (GAP-29, V-23)~~ the console's writes and the delete succeed (Secret and commit; it does not observe the push, A-28); the new PushSecret is `Ready=False` reason `Errored` (message `set secret failed`), Vault keeps its previous state; the deleted Credential's PushSecret stays terminating (finalizer kept, `Ready=False`, `failed to delete secrets from provider`) | after restore, without console action, ESO pushes the new entry (observed 15–63 s, back-off) and completes the delete (entry gone, nothing orphaned) | §6.4 |
| IT-FI-10 | Kubernetes API unreachable from console (*Revised 2026-12-11 r7*) | toxiproxy between console and API server | page loads and saves (git) still work; Credential value set / display 503 `kubernetesUnavailable` | — | §6.4 Kubernetes row |
| IT-FI-11 | kagent controller down (*Revised 2026-12-10*) | — | **Withdrawn (2026-12-11 r7: not requested — runtime / controller status reporting; A-28 rejected, `00` §19.5)** | — | — |
| IT-FI-12 | kagent agent down mid-stream (*Revised 2026-12-10*) | kill the agent Pod during `SendStreamingMessage` through the proxy | stream closed by upstream; proxy closes the client stream without fabricating events; no proxy error state retained | next call succeeds after Pod restart | IT-PROXY-18 |
| IT-FI-13 | agentgateway egress down (*Revised 2026-12-10 r2–r5*) | scale egress data plane to 0 | agent egress fails closed (connection error to gateway); `echo-origin` records nothing; no direct egress (kagent policy); inference unaffected (direct to the Model endpoint, `00` §14.2); console unaffected | scale up → probes succeed without agent restart | ADR-003; AC-NFR-12 (cause) |
| IT-FI-14 | External side Gateway `adc-edge` down (*Revised 2026-12-11 r7*) | scale the `adc-edge` data plane to 0 | external Endpoint URLs unreachable; internal Endpoint URLs and the in-cluster console API healthy | scale up → external traffic resumes without restarts | 04 §9.3; FR-174 |
| IT-FI-15 | IdP down | — | **Withdrawn (2026-12-11 r7: not requested — IdP outage behaviour (authentication design outside this effort))** | — | — |
| IT-FI-16 | adc-controller down (*Revised 2026-12-10 r2–r5*) | — | **Withdrawn (2026-12-11 r7: not requested — runtime / controller status reporting; A-28 rejected, `00` §19.5)** | — | — |
| IT-FI-17 | adc-console down (*Revised 2026-12-10*) | scale to 0 during agent-call and webhook traffic | webhooks 202 and agent calls succeed (proxy independent); Runtime Agents keep serving; only UI/API unavailable | console back → no recovery action needed | NFR-031; §6.4 adc-console row |
| IT-FI-18 | OTel collector down | — | **Withdrawn (2026-12-11 r7: not requested — collector-outage behaviour)** | — | — |
| IT-FI-19 | Console crash during save | — | **Withdrawn (2026-12-11 r7: not requested — crash-consistency mechanism beyond the git merge, A-31)** | — | — |
| IT-FI-20 | Proxy replica loss (*Revised 2026-12-10 r6*; was "Receiver replica loss") | — | **Withdrawn (2026-12-11 r7: not requested — proxy replica-loss guarantees)** | — | — |
| IT-FI-21 | Inbound Auth Proxy down (*Revised 2026-12-11 r7*) | scale `adc-inbound-proxy` to 0 | calls on every Endpoint fail; **no bypass**: direct calls to `adc-ingress`/kagent still denied (IT-PROXY-25); console and egress unaffected | scale up → serving within `Tc_reload` | 04 §6.4 proxy row |
| IT-FI-22 | Stale routing table on one replica (*Revised 2026-12-11 r7*) | block the informer of one of two proxy replicas; subscribe a Worker to `ep-bearer` via the GitOps repo | the stale replica 404s the new route while the other serves it | unblock → both replicas serve the same table within `Tc_reload` | IT-RT-04 |
| IT-FI-23 | Status namespace unavailable (new) | — | **Withdrawn (2026-12-11 r7: not requested — status ConfigMaps, `00` §19.5)** | — | — |
| IT-FI-24 | Status ConfigMaps mass-deleted (new) | — | **Withdrawn (2026-12-11 r7: not requested — status ConfigMaps, `00` §19.5)** | — | — |
| IT-FI-25 | Reveal ExternalSecret never Ready (new) | — | **Withdrawn (2026-12-11 r7: not requested — reveal copy, A-36)** | — | — |
| IT-FI-26 | LLM provider down | — | — | **Withdrawn (2026-12-10 r2–r5: no LLM route; provider failure is a kagent concern passed through the proxy unchanged — covered by IT-FI-27-style pass-through, `00` §14.2, §18.2)** | — |
| IT-FI-27 | Slow agent behind `adc-ingress` (new) | — | **Withdrawn (2026-12-11 r7: not requested — slow-agent / accept-timeout handling, A-40)** | — | — |
| IT-FI-28 | DNS provider down (new r2–r5) (*Revised 2026-12-11 r7*) *(2026-12-12 G1, SP-29)* | toxiproxy reset between external-dns and `stub-dns`; create Endpoint `ep-new` (both sides, new hostname variant) | Expected *(from SP-29)*: records appear after the provider recovers without route changes (SP-29: 8.5 s after the fix; external-dns retries every interval); checked by a DNS query, not `DNSReady` (no such status, A-28). After a provider **refusal** an `extdns-<type>-<host>` TXT may remain that external-dns never removes — tolerated, not asserted (no orphan-TXT cleanup, `09` Q-64, `00` §26.4). | provider back → records created within `Tc_edge` (DNS query; no `DNSReady`, A-28) | GAP-33; V-26; 06 §8 |
| IT-FI-29 | Side ingress Gateway missing (new r2–r5) | — | **Withdrawn (2026-12-11 r7: not requested — status for a missing side ingress Gateway, `00` §19.5)** | — | — |
| IT-FI-30 | Proxy route table stale (*Revised 2026-12-11 r7*) | NetworkPolicy blocks both proxy replicas from the API server; disable `ep-bearer` and subscribe a Worker to `ep-open` via the GitOps repo | proxies keep serving the old table; `/readyz` stays 200 | unblock → new table applied atomically | FR-181; 04 §3.17 |
| IT-FI-31 | Endpoint Credential provider failure (new r2–r5) (*Revised 2026-12-11 r7*) | make the store of `ep-bearer-token` fail and delete the materialised Secret | `ep-bearer` answers 503 (IT-PROXY-48), other Endpoints unaffected; no console status or condition is asserted (A-28 rejected, `00` §19.5) | store back → Secret re-materialised, `ep-bearer` serves again without proxy restart | 04 §3.17 failure modes; I-48 |
| IT-FI-32 | Generated inbound policy not accepted | — | **Withdrawn (2026-12-11 r7: not requested — policy acceptance status, `06` V-12 / GAP-15 withdrawn, A-28; whether the policy is accepted at all is SP-35)** | — | — |
| IT-FI-33 | One of two proxy instances down (*Revised 2026-12-11 r7*) | T3 variant I2: scale `adc-inbound-external` to 0 | external Endpoint URLs fail at the side ingress; internal side fully served by `adc-inbound-internal` | scale up → external served within `Tc_reload` | `00` §18.3; FR-188 |

---

## 6. Spikes required before tests can be finalised

Each spike is a small, recorded test suite in `test/spikes/<id>/` run on T3 against the
platform's versions (S6). *Rewritten 2026-12-11 r7 (`00` §19.1 item 2):* a spike only
establishes facts. **No fallback is designed in advance**: the column "Fallback if disproved" is
removed; instead each spike lists the open questions and decisions that wait for its result.
Every test that depends on a spike is marked **Blocked on SP-nn** in its row and has no expected
result until the spike reports; the spike result is then taken to the product owner / 04 / 06
and the blocked rows are written. Withdrawn r7: SP-08 (token usage, FR-153), SP-14 (ArgoCD
status, `00` §19.5), SP-20 (accept timeout via the API Gateway, A-40), SP-25 (post-MVP composing
backends), SP-28 (concurrency limit, A-18), SP-33 (closed, documentation only), SP-26 (V-20, V-21 withdrawn); SP-34 re-scoped; **SP-38 added** for V-33 / GAP-39 (Bedrock). **SP-39 added 2026-12-12 r8** for V-34 / GAP-40 (GitRepository Basic scheme, `00` §20.12). **SP-06 deferred to post-MVP 2026-12-12 r9 (`00` §21.9)**, and SP-37, SP-38 likewise (`00` §21.8, §21.7): not run for the MVP, which runs the other 25 spikes (`00` §21.10); SP-24, SP-29, SP-30 and SP-34 revised r9.

| Spike | Source item | Must prove (as test cases) | Blocked tests | Open questions / decisions waiting on the result |
|---|---|---|---|---|
| **SP-01** | 06 GAP-07; V-4 | `apiKeyAuthentication` per HTTPRoute authenticates a key from the referenced Secret(s); which Secret layout is accepted (one Secret per Connection with one key per agent, or one Secret per agent) | IT-EGW-06, IT-EGW-07 | 06 §2.4 gateway-key layout (V-4). **Done 2026-12-12 (G1):** layout as designed; rows unblocked; owner question `09` A-54 (missing access policy fails open; moot 2026-12-14 — access policies removed, `00` §25, §26.1 item 6). [`test/spikes/sp-01/RESULTS.md`](../test/spikes/sp-01/RESULTS.md) |
| **SP-02** | 06 GAP-07; V-3 | kagent EgressPolicy `authentication{header: X-ADC-Gateway-Token, prefix: ""}`: request with the placeholder value; without the header; with a non-placeholder value — record what kagent does in each case | IT-EGW-15 | 06 §2.4 placeholder contract (V-3); generated prompt section text. **Done 2026-12-12 (G1):** any value replaced, missing header not added (401); prompt text unchanged; row unblocked. [`test/spikes/sp-02/RESULTS.md`](../test/spikes/sp-02/RESULTS.md) |
| **SP-03** | 06 GAP-17; V-13 | a Runtime Agent with `egressPolicyRefs` (gateway origin only) still reaches its Model `baseUrl` with the key from `apiKeySecret`; an arbitrary origin is denied | IT-EGW-17 | FR-053 / FR-058 ("these APIs are permitted"): whether the console must add anything for the Model URL (06 GAP-17). **Done 2026-12-12 (G1):** nothing to add; row unblocked; `09` A-55 accepted for the MVP 2026-12-14 (`00` §26.1 item 2). [`test/spikes/sp-03/RESULTS.md`](../test/spikes/sp-03/RESULTS.md) |
| SP-04 | 06 GAP-11 | — | — | **Withdrawn (2026-12-10)** |
| **SP-05** | 06 GAP-18; V-9, V-10 | header and JWT claims kagent `trusted-proxy` mode accepts through agentgateway's `a2a` backend (`sub = endpoint:<e>`, `exp`, `iss`, `aud`, `kid`); kagent A2A Service name/port | IT-IDF-02, IT-PROXY-23, IT-IGW-11 (identity part) | 06 V-9 (`inbound.proxy.identityHeader` default), V-10. **Done 2026-12-12 G1** (`test/spikes/sp-05/RESULTS.md`): `Authorization: Bearer <JWT>` only; claims `sub`, constant `iss`, `exp`; signature not checked (R-03 confirmed); rows written. Open: `09` A-49, A-50. |
| SP-06 | 06 GAP-19 | agentgateway `backend.auth.aws` signs with a per-Connection credential for one read-only API | IT-EGW-09 (SigV4 variant) | whether SigV4 Connections are offered (06 GAP-19). **Deferred to post-MVP (2026-12-12 r9, `00` §21.9)** — not run for the MVP |
| **SP-07** | 06 GAP-20 | after a changed Credential value (new `valueVersion`): whether kagent (ModelConfig key, EgressPolicy-injected token), agentgateway (`backend.auth`, `apiKeyAuthentication`) and the proxy use the new value without restart; observed delay | IT-EGW-10, IT-ESO-05, IT-PROXY-41, IT-CTRL-17, IT-PROXY-11 (value part) | FR-044 ("whether dependants pick up a changed value without restart"); 06 GAP-20. *(2026-12-12 G1: kagent and agentgateway parts reported, [`test/spikes/sp-07/RESULTS.md`](../test/spikes/sp-07/RESULTS.md) — no restart, `Tc_rotate` §1.5; IT-EGW-10, IT-ESO-05 written; IT-PROXY-41, IT-CTRL-17, IT-PROXY-11 (value part) wait for the proxy part, bead adc-6qj.29; `09` A-61 accepted 2026-12-14, `00` §26.2 item 4.)* **Proxy part done 2026-12-14 G2** ([`test/spikes/sp-07/proxy/RESULTS.md`](../test/spikes/sp-07/proxy/RESULTS.md)): new value used within about 0.5 s, no restart, no overlap; IT-PROXY-41, IT-CTRL-17, IT-PROXY-11 (value part) written. |
| SP-08 | 06 GAP-21 | — | — | **Withdrawn (2026-12-11 r7: not requested — token-usage metric, FR-153)** |
| SP-09, SP-10 | 06 GAP-16, GAP-22 | — | — | **Withdrawn (2026-12-10)** |
| **SP-11** | 06 GAP-23 | one call with an egress call yields one trace id across side ingress → proxy → `adc-ingress` → kagent → egress route → `echo-origin` | IT-TEL-05, IT-TEL-06 | NFR-020 trace continuity (06 GAP-23). **Done 2026-12-14 G2** (`test/spikes/sp-11/RESULTS.md`): one trace id up to the runtime and its model call; an egress call made by a tool is a new trace (no context in the tool process); the Substrate egress keeps a `traceparent` it receives. IT-TEL-06 and the inbound half of IT-TEL-05 written; egress half on hold (`09` A-72). *(2026-12-14 owner decision, `00` §24.1: egress half removed, A-72 withdrawn.)* |
| SP-12 | 06 GAP-24 | attribute carrying the agent name on kagent spans/logs | — (dashboards) | 06 GAP-24. **Done 2026-12-12 (G1; written in 2026-12-14):** resource `service.namespace` + `service.name` on runtime spans; `gen_ai.conversation.id`, `a2a.task.id` on `a2a.request` (run.sh S1 / S2); no blocked rows; `09` A-63…A-65 accepted 2026-12-14 (`00` §26.3 item 1, §26.4). [`test/spikes/sp-12/RESULTS.md`](../test/spikes/sp-12/RESULTS.md) |
| SP-13 | 06 GAP-25 | agentgateway tracing/access-log attribute names (route, rule `sectionName`, status) | — | 06 GAP-25. **Done 2026-12-12 (G1, egress side):** names in 06 GAP-25; no blocked rows; `09` A-58 accepted 2026-12-14 (not required, `00` §26.4). [`test/spikes/sp-13/RESULTS.md`](../test/spikes/sp-13/RESULTS.md) |
| SP-14 | 04 ASM-02, ASM-03 | — | — | **Withdrawn (2026-12-11 r7: not requested — ArgoCD status and refresh, `00` §19.5)** |
| SP-15 | 06 V-1 | ESO fields used by the generated manifests: `force-sync` annotation, `target.template.data` with `b64enc`, `remoteRef.property`; Kubernetes-backed store key mapping | IT-ESO-07, goldens with ExternalSecrets | 06 V-1, I-06-8. *(2026-12-12 G1: reported, [`test/spikes/sp-15/RESULTS.md`](../test/spikes/sp-15/RESULTS.md) — V-1 and I-06-8 resolved; goldens with ExternalSecrets / PushSecrets can use the `06` §3.1, §3.1.1, §9 shapes as written (`property: value` required); IT-ESO-07 stays withdrawn; owner decisions `09` A-59, A-60.)* |
| SP-16 | 06 V-2, V-10 | Service names/ports for Gateways `adc-egress` and `adc-ingress`; kagent A2A Service; ReferenceGrant needs for inbound routes *(r7: policy/backend status part withdrawn with V-12 / GAP-15, A-28)* | goldens | 06 V-2 (default egress base URL, proxy upstream). **Done 2026-12-12 G1** (`test/spikes/sp-16/RESULTS.md`): Service = Gateway name, port `listener-8080`, ClusterIP needs `AgentgatewayParameters`; `kagent-controller.kagent.svc.cluster.local:8083`; no ReferenceGrant on the inbound path — goldens use these values. |
| SP-17 | 06 V-11 | effect of Agent delete/recreate (Worker delete + re-create) on Sessions and running tasks (*r8, `00` §20.3:* an Agent is deleted when its Model is removed from the Worker; a Worker with Models cannot be deleted) | — | UI-15 delete-confirmation text. **Done 2026-12-12 (G1; written in 2026-12-14):** test cases = run.sh C1–C14; facts in 06 V-11; no blocked rows; conversations are left to kagent and the UI says so (`09` A-66, answered 2026-12-14, `00` §26.3 item 2; `02` UI-40). [`test/spikes/sp-17/RESULTS.md`](../test/spikes/sp-17/RESULTS.md) |
| **SP-18** | 06 GAP-26; V-15 | editing an included prompt-library ConfigMap reaches the running agent (new revision or read per request) | IT-RAG-26 | FR-066; 06 GAP-26. **Done 2026-12-12 (G1; written in 2026-12-14):** new revision, new conversations only; IT-RAG-26 written; open conversations keep the old prompt (`09` A-67 answered 2026-12-14, `00` §26.3 item 2). [`test/spikes/sp-18/RESULTS.md`](../test/spikes/sp-18/RESULTS.md) |
| SP-19 | 06 GAP-13; V-7 | query-parameter credential injection field in `backend.auth` | IT-RA-07 (query), IT-EGW-09 (query) | whether `in: query` is offered (06 GAP-13). **Done 2026-12-12 (G1):** expressible (`location.queryParameter`); rows unblocked; `in: query` is offered (`09` A-56, `00` §26.2 item 3). [`test/spikes/sp-19/RESULTS.md`](../test/spikes/sp-19/RESULTS.md) |
| SP-20 | 04 ASM-09 | — | — | **Withdrawn (2026-12-11 r7: not requested — accept timeout, A-40)** |
| SP-21 | 06 GAP-27; V-28 | this project's harness image runs as UID 65532; a `stub-llm`-driven agent can use `curl` with the placeholder header and `git` with `http.extraHeader` | IT-HIMG-01…04 | 06 V-28. **Done 2026-12-12, recorded 2026-12-14 G2** (`test/spikes/sp-21/RESULTS.md`): UID/GID 65532, `curl`/`jq`/`git`, §5.2 text and template work verbatim; only `/data/workspace` survives a turn; no git identity (`09` A-73, A-74). *(2026-12-14 owner decision, `00` §24.2: all of `/data` persists between turns; the clone root is the console's own `/data/adc/repos`; A-74 withdrawn.)* |
| SP-22 | — | — | — | **Withdrawn (2026-12-10 r2–r5)** |
| **SP-23** | 06 GAP-30; V-19 | inbound A2A 1.0 via side ingress → proxy → `adc-ingress` → kagent: SSE not buffered; identity header passes (card part withdrawn r7, A-39) | IT-PROXY-18 (T3) | 06 V-19. **Done 2026-12-14 G2** (`test/spikes/sp-23/RESULTS.md`): SSE unbuffered on both sides and both types; one proxy JWT upstream; IT-PROXY-18 (T3) written. |
| **SP-24** | 06 GAP-29; V-1, V-23 | PushSecret for a console-managed value in a store outside Kubernetes: create/update of the entry; status; whether deleting the PushSecret (or another mechanism) deletes the entry. *Revised 2026-12-12 r9 (`00` §21.2, §21.10):* run against Vault (KV v2) in the kind cluster (T3 variant V) with the generated shape (one PushSecret and one Vault path per Credential, property `value`, `deletionPolicy: Delete`): create/update writes the path; a value change updates it; deleting the PushSecret deletes the path — also when the value Secret was deleted first; finalizer behaviour (PushSecret stuck or not when Vault is unreachable); removing one `spec.data` entry (documented as observed only; the design avoids it); KV v2 soft delete of the latest version vs. metadata delete (which versions remain readable); status conditions on success and failure | IT-SW-04 (remote), IT-SW-06, IT-SW-13 (remote), IT-ESO-01 (variant V), IT-ESO-02, IT-ESO-08 (remote), IT-API-14, IT-FI-09 | FR-045 / DM-INV-24 for remote stores (06 V-23). *(2026-12-12 G1: reported, [`test/spikes/sp-24/RESULTS.md`](../test/spikes/sp-24/RESULTS.md) — the blocked rows are written; the value-update part of IT-SW-04 / IT-ESO-02 waited for owner decision `09` A-59 (also A-60, A-62), answered 2026-12-14, `00` §26.2 item 4; written.)* |
| SP-25 | 06 GAP-31 | — | — | **Withdrawn (2026-12-11 r7: post-MVP composing backends)** |
| SP-26 | 06 GAP-32; V-20, V-21 | — | — | **Withdrawn (2026-12-11 r7: VAP withdrawn with C8 (V-20); no controller finalizers (V-21 withdrawn, A-28))** |
| SP-27 | 06 GAP-28 | default-template Skills/MCP tools that need egress reach their targets only through Connections or explicit Helm-provided egress *(2026-12-12 G1: not what kagent does — template MCP origins are reachable without either; git/S3 skill sources never work)* | IT-RAG-34 (T3 part) | 06 GAP-28. **Done 2026-12-12 (G1):** IT-RAG-34 T3 expectations written; `09` A-55, A-57 answered 2026-12-14 (`00` §26.1 item 2, §26.3 item 4). [`test/spikes/sp-27/RESULTS.md`](../test/spikes/sp-27/RESULTS.md) |
| SP-28 | 06 V-22 | — | — | **Withdrawn (2026-12-11 r7: not requested — concurrency limit, A-18)** |
| **SP-29** | 06 GAP-33; V-26; *V-36 (r9)* | external-dns with the Gateway API HTTPRoute source publishes one record per side hostname from `adc-ep-*` routes; required annotations; behaviour when the last route of a hostname disappears. *Extended 2026-12-12 r9 (`00` §21.3, §21.4):* on T3 against `stub-dns`; on the dev cluster (a) the external side's record in the Cloudflare zone is a CNAME to `<tunnel-id>.cfargotunnel.com` set by the target annotation (where it sits; proxied or not), (b) the internal side's record reaches BIND9 by TSIG-signed RFC 2136 update with the MetalLB address as target and resolves from a pod through the CoreDNS forward | IT-RA-25, IT-RAG-42, IT-EDGE-02, IT-EDGE-03, IT-FI-28 | FR-176 DNS mechanism (06 GAP-33, V-26). **Done 2026-12-12 G1** (`test/spikes/sp-29/RESULTS.md`): one record + TXT per side hostname, routes need only `spec.hostnames`, target from the Gateway annotation; no DNS status; rows written. Open: `09` Q-63, Q-64. |
| SP-30 | 06 V-27 | the side ingress layers (side Gateways on T3; the Cloudflare tunnel on the dev cluster, manual) preserve path and query and do not buffer SSE; *(r9)* whether a long `sync` call or an idle SSE stream is cut by the Cloudflare response timeout (`04` ASM-23). *Revised 2026-12-12 r9 (`00` §21.1, §21.10): the AWS API Gateway part is dropped (post-MVP); was "side Gateways; dev tunnel; MVP API Gateway, manual".* | IT-EDGE-06, IT-PROXY-18 (T3) | 06 V-27; `04` D-Q-15, R-08. **Done 2026-12-12 G1** (`test/spikes/sp-30/RESULTS.md`): path/query byte for byte, SSE unbuffered; Cloudflare timeout ~125 s (`524`, silent SSE reset); IT-EDGE-06 written, IT-PROXY-18 (T3) waits for SP-23 only. `09` Q-61 answered 2026-12-14 (`00` §26.3 item 3: SSE keep-alive every 30 s), Q-62 accepted (`00` §26.4: forwarding headers passed, none trusted). |
| **SP-31** | 06 V-24 | `/<e>/<a>/x/%2F?b=2&a=1` passes side ingress and proxy and reaches agentgateway byte for byte; what the A2A backend (`agent-recorder`, variant R) receives | IT-PROXY-17 (T3), IT-PROXY-46 (T3), IT-EDGE-01 (kagent part) *(2026-12-12 G1 consistency: IT-IGW-01 is written from SP-36 and keeps only a pointer to SP-31 for what real kagent does)* | FR-187; 06 V-24. **Done 2026-12-14 G2** (`test/spikes/sp-31/RESULTS.md`): byte for byte to `adc-ingress`; kagent gets `POST /agents/<runtime-ns>/<a>`; the rows written. |
| **SP-32** | 06 V-25; GAP-35 | whether kagent returns immediately for `SendMessage` + `configuration.returnImmediately: true`; plain `SendMessage` returns the final result; `SendStreamingMessage` streams; what a webhook sender receives | IT-PROXY-19, IT-IGW-02, IT-IGW-03…06/08/09 (with SP-35) | A-40 (whether kagent returns immediately; all webhook response decisions wait); the webhook response status is design-owned (`00` §19.6 Q-55). **Done 2026-12-12 G1** (`test/spikes/sp-32/RESULTS.md`): all three forms honoured; `returnImmediately` → `SUBMITTED` after ≈1 s accept; kagent never answers `202`; rows written (CancelTask / push: `06` V-37). Open: `09` Q-60 (NFR-044 needs no decision: withdrawn r7). |
| SP-33 | 06 V-29 | — | — | **Closed r6 (documentation only); not run** |
| SP-34 | 06 §3.2; V-31 (CRD side) | *(Re-scoped r7.)* *(Narrowed 2026-12-12 r9, `00` §21.10: Anthropic fields and `models.commonFields` only.)* every field of the shipped `models.providers.<p>.fields[]` exists in the installed kagent `ModelConfig` CRD with the same type and enum values | IT-MCAT-06 | FR-056 shipped field set incl. `models.commonFields` (`00` §19.6 Q-53). **Done 2026-12-12 (G1; written in 2026-12-14):** all shipped fields exist with the same type, enum values and defaults; IT-MCAT-06 written; `09` A-68, A-69 answered (not shipped, `00` §26.2 item 2), A-71 accepted (runtime default 8192, `00` §26.4). [`test/spikes/sp-34/RESULTS.md`](../test/spikes/sp-34/RESULTS.md) |
| **SP-35** | 06 GAP-38; V-32 | whether an agentgateway policy can wrap **any** webhook body (incl. an A2A JSON-RPC body, A-41) as the message body of a new A2A 1.0 `SendMessage` with the correct fields; how non-POST requests are answered; what is returned to the sender | IT-IPG-02…04, IT-IPG-08, IT-IGW-03…06/08/09, IT-RAG-48, IT-RA-30 (webhook part), IT-FI-32 | A-41 implementation location (Q-43 resolved r6: agentgateway; feasibility open); Q-55. **Done 2026-12-12 G1** (`test/spikes/sp-35/RESULTS.md`): feasible in agentgateway with four shape corrections (`06` §6.4); `202 {taskId}`, `405`, non-UTF-8 lossy, whole body buffered; rows written; IT-FI-32 stays withdrawn. Open: `09` A-51, A-52, A-53. |
| **SP-36** | 06 V-30 | whether `AgentgatewayPolicy <a>-inbound-rewrite` (`:path` set by `sectionName`) replaces path **and** query; order relative to `URLRewrite`; one policy with several `targetRefs` | IT-IPG-01, IT-IGW-01, IT-RAG-47, IT-RA-30 (rewrite part), IT-PROXY-17/46 (T3) | FR-187; 06 V-30. **Done 2026-12-12 G1** (`test/spikes/sp-36/RESULTS.md`): `:path` replaces path and query and runs before the `URLRewrite`; works with the `a2a` backend and one policy with several `targetRefs`; R-26 does not occur; rows written (kagent half stays with SP-31). |
| SP-37 — **post-MVP** (deferred 2026-12-12 r9, `00` §21.8) | 06 V-31 | which `openAI.*` fields (incl. `reasoningEffort`, `apiFormat`) reach the provider and under which name (`reasoning_effort` / `reasoning.effort`) | IT-RAG-51 | FR-054 for OpenAI; 06 V-31 |
| **SP-38** (new r7) — **post-MVP** (deferred 2026-12-12 r9, `00` §21.7) | 06 V-33; GAP-39 | how kagent authenticates to Bedrock (`apiKeySecret` vs AWS credentials) and whether / how a custom endpoint URL can be set for `BedrockConfig` | IT-RA-05 (Bedrock), IT-RAG-57 | Bedrock field mapping (fields shown, provider-required defaults in the values file, `00` §19.6 Q-52); 06 GAP-39 |
| **SP-39** (new 2026-12-12 r8) | 06 V-34; GAP-40 | whether agentgateway can send `Authorization: Basic base64(<username>:<token>)` built from a stored token (Secret value) and a configured username — e.g. a request transformation with base64 over the Secret value, or a native basic-auth backend option — verified with `git ls-remote` / `git push` against Gitea over the egress route | IT-EGW-18 (Basic part), IT-RAG-12 (Basic credential policy) | GitRepository `auth.scheme: basic` mapping (06 §3.5); 02 Q-59; `00` §20.12. **Done 2026-12-12 (G1):** feasible (header bytes proven; real git end to end is 06 V-40); rows unblocked; 06 §3.4/§3.5 route shape corrected (one rule per method). [`test/spikes/sp-39/RESULTS.md`](../test/spikes/sp-39/RESULTS.md) |
| SP-40 (new 2026-12-12, MVP planning session, `00` §22 item 5; row added 2026-12-14 G1) | `00` §19.3 A-23; FR-002 | claims of the ID token and userinfo of Sign in with Cloudflare (names and shapes, never values); the same for Google OIDC from its documentation; whether either supplies a claim usable as "the group that grants admin" | — (IT-AUTHN-05, IT-HELM-21; `09` A-70 answered 2026-12-14) | how the admin role is resolved without a group claim. **Done 2026-12-14:** neither provider sends a group or role claim; Cloudflare's ID token carried `sub`, `email`, `email_verified` in the one captured login; Google from documentation only; owner decision `00` §23 (whitelist of subjects in a ConfigMap), details `00` §26.1 item 3 (`09` A-70: `adc-admins` plus `auth.adminGroup`). [`test/spikes/sp-40/RESULTS.md`](../test/spikes/sp-40/RESULTS.md) |

**GAP / V coverage** (*rebuilt 2026-12-11 r7*). Every open 06 item maps to a spike or a test:

| 06 item | Covered by |
|---|---|
| GAP-01 (Anthropic thinking/effort) | no console field (`00` §19.4; upstream kagent PR); IT-RAG-02 (nothing sent beyond the configured fields) |
| GAP-02, GAP-05, GAP-08, GAP-16, GAP-22 | withdrawn |
| GAP-03, GAP-04, GAP-09, GAP-14 (design decisions) | goldens IT-RAG-* |
| GAP-06 (inbound auth outside kagent) | IT-WV, IT-EAUTH, IT-PROXY |
| GAP-07 | SP-01, SP-02 |
| GAP-10 (concurrency part withdrawn r7) | — |
| GAP-11 (push notifications) | caller concern |
| GAP-12 (redirects) | IT-EGW-14 |
| GAP-13 | SP-19 |
| GAP-15 | withdrawn r7 (A-28) |
| GAP-17 | SP-03 |
| GAP-18 | SP-05 |
| GAP-19 | SP-06 (deferred to post-MVP, `00` §21.9) |
| GAP-20 | SP-07 |
| GAP-21 | SP-08 withdrawn (FR-153 withdrawn; I-68) |
| GAP-23, GAP-24, GAP-25 | SP-11, SP-12, SP-13 |
| GAP-26 | SP-18 |
| GAP-27 (resolved) | SP-21; IT-HIMG |
| GAP-28 | SP-27 |
| GAP-29 | SP-24 |
| GAP-30 | SP-23, SP-30 |
| GAP-31 | post-MVP (SP-25 withdrawn) |
| GAP-32 | known limitation; IT-CODEC (API-side validation) |
| GAP-33 | SP-29, SP-30 |
| GAP-34 (resolved), GAP-36 (closed), GAP-37 (withdrawn r7) | — |
| GAP-35 | SP-32 |
| GAP-38 | SP-35 |
| GAP-39 (new r7) | SP-38 |
| GAP-40 (new r8) | SP-39 |
| V-1 | SP-15, SP-24 |
| V-2, V-10 | SP-16 (V-10 also SP-05) |
| V-3 | SP-02 |
| V-4 | SP-01 |
| V-5, V-6, V-8, V-12, V-16, V-17, V-18, V-20, V-21, V-22 | withdrawn |
| V-7 | SP-19 |
| V-9 | SP-05 |
| V-11 | SP-17 |
| V-13 | SP-03 |
| V-14 (resolved), V-29 (closed) | — |
| V-15 | SP-18 |
| V-19 | SP-23 |
| V-23 | SP-24 |
| V-24 | SP-31 |
| V-25 | SP-32 |
| V-26 | SP-29 |
| V-27 | SP-30 |
| V-28 | SP-21 |
| V-30 | SP-36 |
| V-31 | SP-37, SP-34 |
| V-32 | SP-35 |
| V-33 (new r7) | SP-38 |
| V-34 (new r8) | SP-39 |
| V-35 (new r9) | MVP setup task on the dev cluster, no SP number (`09` group B) *(row added 2026-12-12 G1 consistency)* |
| V-36 (new r9) | SP-29 (resolved 2026-12-12 G1) *(row added 2026-12-12 G1 consistency)* |
| V-37 (new 2026-12-12 G1) | IT-IGW-02 (T3), AC-NFR-10 (`06` §12) *(row added 2026-12-12 G1 consistency)* |
| V-40 (new 2026-12-12 G1) | IT-EGW-18 (c) (Gitea); AC-GITREPO-15 (GitHub, dev cluster) |
| V-41 (new 2026-12-12 G1) | egress tracing check with a query binding (`in: query` offered, `09` A-56; the value may show in traces, a documented limitation) |
| V-42 (new 2026-12-12 G1) | IT-EGW-17 setup (HTTPS `stub-llm` behind the test CA) |


---

## 7. Traceability

### 7.1 Interface method → IT IDs

*Rebuilt 2026-12-11 r7.* Active rows only; interfaces withdrawn in r7 are listed at the end.
"(blocked)" = row blocked on a spike (§6); "(hold)" = on hold for an open question.

| Interface.method (04 §4.2) | IT IDs |
|---|---|
| Authenticator.CompleteLogin (OIDC, admin group from Helm, A-23) | IT-AUTHN-04/05; IT-HELM-21 |
| PolicyEngine.AuthorizeChange (contains rules, Endpoint rules, `secretRef` slots) | IT-PE-01…11/16/18…26/32; IT-PM-01…08/12…14; IT-OS-11/24; IT-SWAP-02 |
| KindDefaults / NewPolicyEngine | IT-PE-09/22/27…31; IT-PM-01/12/15/16; IT-CODEC-04; IT-CTRL-19; IT-HELM-17; IT-UI-02/27 |
| PolicyEngine.AuthorizeAction (set / Generate / display value) | IT-PE-12/33; IT-PM-09; IT-API-10/21/38/52 |
| PolicyEngine.AllowedActions | IT-PE-06/21; IT-PM-04; IT-UI-01…09/23/25 |
| ObjectStore.Snapshot | IT-OS-01/04/22/23 |
| ObjectStore.Mutate (branch from the loaded commit, commit, merge; A-31) | IT-OS-05/06/08/09/11/24/25; IT-GIT-01…07/09…11/16…19; IT-API-13/34/37/40/43/45/50/53; IT-FI-01 |
| GitOpsWriter.Head / Commit / ReadTree | IT-GOW-01…06/10/11/13; IT-GIT-03…06/18; IT-FI-03 |
| ObjectCodec.Encode / Decode / Path / Schema | IT-CODEC-01…12; IT-GOW-05; IT-GIT-01/02; IT-SWAP-01…04/06 |
| StorageBackend selection | IT-SB-08; IT-SWAP-03 |
| CredentialStore.Put / Generate / Display / Meta / Delete | IT-SW-02/04/05/09/12/13/14/15/24; IT-SW-06 (*G1:* unblocked, SP-24); IT-ESO-01/07/08/10/15…17; IT-API-13/21/51/52; IT-FI-04/08/10 |
| CredentialStore.WriteSystemValue / DeleteSystemValue | IT-SW-21 |
| PromptRenderer.Render | IT-PR-01…05; IT-PRS-01/03/04/07/10/12 |
| RuntimeAdapter.Capabilities | IT-RA-01 |
| RuntimeAdapter.ApplyCredential (`credentialRef` → ExternalSecret; `secretRef` → nothing) | IT-RA-02; IT-ESO-01/15/16; IT-RAG-41/53/55/56 |
| RuntimeAdapter.ApplyModel (provider, `modelId`, `baseUrl`, slot, non-empty fields) | IT-RA-05; IT-RAG-01/02/49/50/53/54; IT-RAG-51 (blocked SP-37); IT-RAG-57 (blocked SP-38); IT-EGW-17 (*unblocked 2026-12-12 G1, SP-03*); post-MVP (`00` §21.7, §21.8): IT-RAG-49/50/51/57 |
| RuntimeAdapter.ApplyPrompt | IT-RA-06; IT-RAG-04; IT-RAG-26 (SP-18 done 2026-12-14 G1; open conversations keep the old prompt, `09` A-67 answered) |
| RuntimeAdapter.ApplyConnection | IT-RA-07/08; IT-RAG-09…12/55; IT-EGW-01…03/05/08/09/13/14 |
| RuntimeAdapter.ApplyWorker | IT-RA-09/10/26/30/31; IT-RAG-05…08/15/19/32/34/38/43/45; IT-RAG-35; IT-RAG-47/48 (unblocked 2026-12-12 G1) |
| RuntimeAdapter.ApplyEndpoint | IT-RA-23/24/29; IT-RAG-39/40/43/44/52/56; IT-RA-25, IT-RAG-42 (SP-29 done 2026-12-12 G1); IT-EDGE-01/05/07/08 |
| RuntimeAdapter.ApplyInbound (routing table) | IT-RA-17/29; IT-RAG-33/46; IT-CTRL-11; IT-RT-01…04/06…14 |
| RuntimeAdapter.PlatformTemplate | **withdrawn 2026-12-16 (adc-dqr.6.2)**; IT-RAG-34 (default template merge) stays under ApplyWorker |
| RuntimeAdapter.Delete (manifests removed from the repo) | IT-RA-28; IT-RAG-18 |
| WebhookVerifier.Verify | IT-WV-01/02/06/07/09/10; IT-EAUTH-03; IT-PROXY-01/02 |
| RouteTable load / lookup | IT-RT-01…04/06…14; IT-PROXY-05/11/24/28/29/37/49/58/59; IT-FI-22/30/33 |
| EndpointAuthenticator (`open`, `bearer-token`, `webhook`) | IT-EAUTH-01…04/06/08; IT-PROXY-01/02/40/42 |
| HeaderFilter.Filter | IT-PROXY-56; IT-IDF-01/05; IT-IGW-11 |
| InboundPolicyGenerator.Generate | IT-IPG-05…07; IT-IPG-01…04/08 (SP-35/SP-36 done 2026-12-12 G1) |
| ModelCatalog.List / Check / start-up | IT-MCAT-01/02/04/05/07; IT-MCAT-06 (SP-34 done 2026-12-14 G1); IT-API-40/41; IT-UI-19; IT-HELM-16 |
| IdentityForwarder.Forward | IT-IDF-01/03/05/06; IT-IDF-02 (SP-05 done 2026-12-12 G1) |
| EndpointResolver | IT-EP-01…04/06…10/12; IT-API-22/36; IT-UI-16 |
| (non-interface) change propagation in the commit | IT-CTRL-01/11/19/20; IT-GIT-19 |
| (non-interface) Inbound Auth Proxy C17 | IT-PROXY-01/02/05/08/11…13/16…19/23…25/28…30/32/35/37…43/46/48/49/51/55…61; IT-FI-21/22/30/31/33 |
| (non-interface) agentgateway inbound processing | IT-IGW-10/12; IT-IGW-01…06/08/09/11 (blocked) |
| (non-interface) Helm values schema and upgrade hook | IT-HELM-01…14/16…22 |
| (non-interface) Harness image | IT-HIMG-01…04 |
| (non-interface) Telemetry C15 | IT-TEL-08/11; IT-TEL-05/06 (blocked SP-11) |
| (non-interface) UI C1 | IT-UI-01…12, 15…19, 21…35 |
| *Withdrawn r7:* Authenticator.BeginLogin / Authenticate / Logout details; ObjectStore.Status / Watch; StorageBackend live reads; StatusStore.*; ArgoStatusReader.*; AuditLogger.*; RuntimeAdapter.RefreshCredential / SetupWatches; ModelCatalog.DefaultEffort; ModeClassifier / WebhookConverter (fallback); EndpointAuthenticator plug-in seam; Admission C8 | see the Withdrawn markers in §2–§5 |
| *Withdrawn before r7:* ClusterReader, RuntimeClient, InvocationService, Webhook Receiver C11, ConnectorCatalog, CallerAuthenticator, RuntimeAdapter.RuntimeRef, harness override, per-Model LLM route | IT-CR, IT-RC, IT-INV, IT-A2A, IT-WR, IT-CAT, IT-CC, IT-CAUTH, IT-LLM; IT-RA-11/13/21/22 |

### 7.2 FR / NFR not (fully) covered at system level (08) → IT IDs

| Spec ID | Why 08 does not cover it | IT IDs |
|---|---|---|
| FR-016 / DM-INV-09 display ⇔ set (property over all flag combinations) | 08 samples fixtures | IT-PE-33, IT-PE-06 |
| FR-048 credential slot XOR in every kind (new r7) | 08 samples one slot per kind | IT-API-46/47, IT-CODEC-06, IT-UI-30, IT-PE-32 |
| FR-056 / A-42 upgrade refused when a Model would become invalid | needs a Helm upgrade with altered values | IT-HELM-19 (variant M) |
| FR-057 provider change confirmation (new r7) | UI interaction detail | IT-UI-32 |
| FR-058 Model API note on the Worker (new r7) | UI text | IT-UI-33 |
| FR-113 (write access decided by token permissions) | reminder only | IT-PRS-12, IT-RAG-12, IT-UI-18 |
| FR-137 (modular storage backend) | system level covers only ConfigMap storage | IT-SWAP-01…04/06, IT-SB-08 |
| FR-178 (no fan-out) — property | system level samples fixtures only | IT-RT-11, IT-RAG-46, IT-PROXY-38 |
| FR-187 (verbatim pass-through to agentgateway) | the kagent hop is blocked | IT-PROXY-57; T3 parts blocked on SP-31 (SP-36 done 2026-12-12 G1) |
| FR-188 (one or two proxies) | 08 deploys one proxy | IT-PROXY-59, IT-RT-13, IT-RAG-52, IT-HELM-11…13, IT-EP-12, IT-FI-33 |
| FR-191 (header stripping on every type) | 08 checks a sample | IT-PROXY-56, IT-IDF-01, IT-IGW-11 |
| FR-145 per-kind defaults beyond K / K2 | 08 runs K and K2 only | IT-PE-27…31, IT-PM-15/16 |
| `00` §19.5 A-31 edit conflicts | needs controlled concurrent commits | IT-OS-25, IT-GIT-18, IT-API-53, IT-UI-35 |
| *Withdrawn r7:* FR-042, FR-172 replay window, FR-185 replaceability seam, NFR-007, NFR-044 and the other NFRs withdrawn in `02` | not requested | IT-PE-13, IT-WV-04, IT-PROXY-04, IT-EAUTH-07 withdrawn |

Note: FR/NFR fully covered by 08 are traced there; this document adds lower-level cause tests.

### 7.3 Endpoints → IT IDs

*Rebuilt 2026-12-11 r7* against the 04 endpoint list as read on 2026-12-11 (04 is being revised in
parallel; endpoints withdrawn there must be dropped here — see I-70).

| Endpoint (04 §4.3 / §4.4) | IT IDs |
|---|---|
| E1 login/callback | IT-AUTHN-04/05 |
| E2 `/api/v1/config` | IT-API-25; IT-PM-15; IT-UI-02/27/28 |
| E3–E8 object CRUD | IT-PM-01; IT-API-02/16/17/37/40/43/45…51/53; IT-GIT-01…07/09/10/17…19 |
| E4 Credential create with value | IT-API-13; IT-API-14 (*G1:* unblocked, SP-24); IT-FI-04 |
| E8 delete Credential (value deleted) | IT-API-51; IT-ESO-08; IT-UI-34. Delete of objects in use: 409 `inUse` (IT-API-35, IT-API-38, IT-API-54); *r8:* also objects holding a relationship, for admins too, with `contains` / `referrers` (IT-API-35, IT-API-54, IT-UI-34) |
| E11 flags | IT-PM-05/12; IT-GIT-05 |
| E12 value meta, E13 set value, E16 display (E14 withdrawn r7 third set; Generate in the browser) | IT-PM-09; IT-API-10/21/38/52; IT-SW-09/12/24; IT-ESO-17; IT-UI-10/31 |
| E15 rotate, E17 refresh, E18/E19 preview, E28 sync status, E33 push hook | **withdrawn r7** (no IT) |
| E34 health/readiness | IT-OS-01 |
| E37 Worker Endpoint URLs | IT-API-16/22; IT-PM-11/14; IT-EP-08; IT-UI-16 |
| E38 runtime platform | **withdrawn 2026-12-16 (adc-dqr.6.2)**; IT-API-23 checks the 404 |
| E39–E44 Endpoints | IT-API-31…34/36/42/44/46; IT-PM-01/11…13/15; IT-RAG-43/44; IT-PROXY-49; IT-UI-22/23 |
| E45 models and fields | IT-API-41; IT-MCAT-01; IT-UI-19 |
| P1 webhook delivery | proxy: IT-PROXY-01/02/05/08/11…13/16/43/55…58/60; IT-WV; IT-EAUTH-03; behind the proxy: IT-IGW-03…06/08/09 (SP-35/SP-32 done 2026-12-12 G1) |
| P2 A2A on `open` / `bearer-token` | IT-PROXY-17…19/23…25/35/37…43/46/48/49/55…60; IT-IGW-01/02 (blocked); IT-EAUTH-01/02; IT-IDF; IT-EDGE-01 |
| P4 proxy health/readiness | IT-PROXY-13/51/59; IT-FI-21/33 |
| P5 proxy `/status` | test observation only (IT-RT-04, IT-PROXY-13); no console consumer (`00` §19.5) |

### 7.4 Decisions of 2026-12-10 (`00` §13–§18) → IT IDs

*Historical (2026-12-11 r7):* the table below is kept as it was after r6; IDs it lists that are
withdrawn in r7 carry their withdrawal marker in §2–§5. Current coverage of the r7 decisions is
§7.5.

| Decision | IT IDs |
|---|---|
| §13.1 kagent harness default; override admin-only | *superseded by §14.5* — IT-PE-17, IT-PM-10, IT-RA-11, IT-RAG-21 withdrawn |
| §13.2 MCP/Skills via default AgentTemplate, read-only in the console | IT-RA-19; IT-RAG-34…36; IT-API-23; IT-UI-17; SP-27 |
| §13.3 reasoning behind a Helm flag | *superseded by §15.4* — IT-LLM, IT-RAG-30, SP-22 withdrawn |
| §13.4 `curl` and `git` in the harness | *refined by §15.5* — IT-PRS-10; IT-HIMG; SP-21 |
| §13.5 contains relations | IT-PE-02/03/07/10/11/16/18…21/24/25; IT-PM-02/06/14; IT-UI-07/24 |
| §13.6 console setup-only; proxy → agentgateway → agent | IT-API-24; IT-UI-21; IT-PROXY-*; IT-RT; IT-IDF; withdrawn IT-RC/IT-INV/IT-A2A/IT-WR |
| §13.7 endpoint URLs per side | *URL form superseded by §14.1* — IT-EP-01…10; IT-API-22/36; IT-UI-16 |
| §13.8 Credentials read/write incl. existing entries via ESO | IT-SW-12/16…22; IT-ESO-03/11…13; IT-API-20/21/26…29; SP-24 |
| §13.9 branch rules not enforced | *convention withdrawn by §14.3* — IT-PRS-12; IT-UI-18 |
| §13.10 404 vs 401 accepted | IT-PROXY-05/39/43 |
| §13.11 ConfigMap storage behind a modular backend | IT-CODEC; IT-SB; IT-SS; IT-ARGO; IT-SWAP; IT-ADM-12…17; IT-GIT-01/02/16 |
| §14.1 Endpoint object (types `open`/`webhook`/`bearer-token`, sides, one Credential, subscriptions, URL `<base>/<e>/<w>-<m>`) | IT-PE-22…26; IT-PM-12…14; IT-API-31…37 (IT-API-30 withdrawn r6); IT-CODEC-12; IT-OS-23/24; IT-RA-23…30; IT-RAG-32/33/39…48; IT-CTRL-14…16; IT-EP; IT-EAUTH; IT-PROXY-37…43/46/48…51/55…60; IT-IGW; IT-EDGE; IT-UI-22…25 |
| §14.2 no Connection template catalog | IT-CAT and IT-CC withdrawn; absence IT-API-24, IT-UI-26 |
| §14.3 GitRepository thin shell (no access modes, no branch convention) | IT-RAG-12; IT-GIT-17; IT-PRS-12; IT-UI-18 |
| §14.4 Inbound Auth Proxy built by this project, replaceable | IT-RT-01; IT-EAUTH-07; IT-PROXY-16; IT-HELM-04/09 |
| §14.5 no harness override; one harness in Helm | IT-RAG-38; IT-RA-27; IT-API-23; IT-UI-17/26; IT-HELM-05/06 |
| §14.6 remaining open questions accepted (incl. adminRelate on delete — superseded r8 by §20.3, Endpoint kind defaults) | IT-PE-26; IT-API-32; IT-PM-13 |
| §14.7 terminology (invocation = invocation mode entry) | doc-lint only (no IT) |
| §15.1 no fan-out; one Endpoint + one Runtime Agent per path; 404 for non-subscribed | IT-RT-07/11; IT-RAG-46; IT-PROXY-05/24/38/39 |
| §15.2 modes per Endpoint type | IT-IGW-02/03 (r6: enforced by agentgateway); IT-PROXY-17…19; DM-INV-36 via IT-API-31, IT-CTRL-16 *(Conditional IT-MODE: withdrawn r7, A-40)* |
| §15.3 Runtime Agent id unchanged; effort not part of the id | IT-EP-02; IT-API-17 |
| §15.4 effort dropdown; only `default` (nothing sent) | *superseded by §18.1* — IT-RAG-02 (Anthropic `default` sends nothing) |
| §15.5 own harness image (`curl`, `jq`) | IT-HIMG-01…05; IT-RA-27; IT-HELM-05; SP-21 |
| §16.1–§16.2 Model names free-form; Worker → Models list | IT-EP-02; IT-RAG-06 |
| §16.3 no Worker invocation-mode setting | IT-CODEC-12; IT-API-31; IT-CTRL-16 |
| §17 per-request mode selection by A2A request form | IT-IGW-02/03; IT-PROXY-17/19; SP-32 (IT-MODE-01…05: Conditional; IT-PROXY-44/45 withdrawn r6) |
| Side ingress per Endpoint and DNS (06 §6.2, GAP-33) | IT-RA-23…25; IT-RAG-39…42; IT-EDGE; IT-FI-28/29; SP-29/30 |
| §18.1 effort choices per model from the Helm models list | IT-MCAT-01…06; IT-API-40/41; IT-RA-01/05; IT-RAG-49…51; IT-CTRL-18; IT-UI-19; IT-HELM-16; SP-34, SP-37 |
| §18.2 inference not routed through agentgateway (not even as a future option) | IT-RAG-01/15; IT-EGW-17; IT-TEL-05; IT-HELM-14; IT-LLM withdrawn |
| §18.3 inbound path caller → proxy (auth only) → agentgateway → kagent; verbatim rest/query to agentgateway; one or two proxies | IT-PROXY-43/46/55…60; IT-RT-12…14; IT-IPG; IT-IGW-01…11; IT-RA-30; IT-RAG-32/47/48/52; IT-HELM-11…13; IT-FI-32/33; SP-31, SP-35, SP-36 |
| §18.4 webhooks input-only and asynchronous | IT-IGW-03/04/08; IT-API-22; IT-UI-16 |
| §18.5 shared identity per open Endpoint accepted | IT-IDF-02; IT-PROXY-23 (SP-33 documentation only) |
| §18.6 per-kind defaults in Helm values; no Endpoint special case | IT-PE-09/22/27…31; IT-PM-01/12/15/16; IT-API-25/32/45; IT-CODEC-04; IT-CTRL-19; IT-HELM-17/18; IT-UI-02/25/27 |
| §18.7 no inline Credential creation | IT-API-30 withdrawn, IT-API-44; IT-UI-22/29; IT-GIT-03/08, IT-SW-23, IT-AUD-06 revised |
| §18.8 limits: Prompt 64 KiB (inbound payload 1 MiB withdrawn, §19.6) | IT-PR-03; IT-API-43; IT-UI-28 |
| §18.9 A2A 1.0 everywhere | IT-IGW-12; IT-IPG-07; IT-MODE-03 (Conditional, v0.3 equivalence withdrawn); IT-API-22 |
| §18.10 accepted defaults A-01…A-13 | IT-PROXY-56 (A-05), IT-RT-04 / IT-PROXY-29/48 (A-06), IT-RAG-43 (A-07), IT-HELM-05/06/14 (A-08), IT-API-32 (A-11), IT-RAG-42 (A-12), IT-EDGE-05 (A-13); §8 I-48…I-52 resolved |
| §18.11 glossary contains definitions only | doc-lint only (no IT) |


### 7.5 Decisions of 2026-12-11 (`00` §19) → IT IDs (new r7)

| Decision | IT IDs |
|---|---|
| §19.1.1 MVP = only what was asked | withdrawn rows across §2–§5 (marker "Withdrawn (2026-12-11 r7: not requested …)"); IT-HELM-20 |
| §19.1.2 no speculative design ahead of a spike | §6 (no fallbacks); rows "Blocked on SP-nn" |
| §19.1.3 authentication / authorization outside this effort | IT-AUTHN reduced to IT-AUTHN-04/05 |
| §19.2 credential = console Credential **or** Secret name + key | IT-API-46/47; IT-CODEC-06; IT-PE-32; IT-RA-02; IT-RAG-53/55/56; IT-ESO-16; IT-UI-22/29/30 |
| §19.2 deleting a Credential deletes its value | IT-API-51; IT-SW-13; IT-ESO-08; IT-UI-34 |
| §19.2 display any time by whoever may set; text field + Generate | IT-PE-12/33; IT-PM-09; IT-API-10/21/52; IT-SW-09/12/24; IT-ESO-17; IT-UI-10/31 |
| §19.3 A-22 duplicate names / Runtime Agent ids rejected | IT-API-50; IT-OS-08 |
| §19.3 A-23 OIDC; admin group in Helm values | IT-AUTHN-04/05; IT-HELM-21 |
| §19.3 A-30 Model requires credential and API endpoint; Worker info message | IT-API-48; IT-RAG-01; IT-UI-19/33 |
| §19.3 A-40 no dedupe / accept timeout / fallback; kagent return = spike | IT-MODE, IT-WCONV, IT-PROXY-52…54, IT-IGW-07 withdrawn; SP-32 |
| §19.3 A-41 A2A bodies on webhook Endpoints wrapped in a new A2A message | IT-IGW-03 (SP-35/SP-32 done 2026-12-12 G1) |
| §19.3 A-42 / §19.4 Helm upgrade fails when a used model / option / field would be removed | IT-HELM-19 |
| §19.3 A-43 missing flags get the configured kind defaults | IT-CTRL-19; IT-CODEC-04 |
| §19.4 provider fields from Helm; unset fields not stored / not sent | IT-MCAT-01/02/04/07; IT-HELM-16; IT-API-40/41/49; IT-RAG-02/49/50/54; IT-UI-19 |
| §19.4 provider change confirmation | IT-UI-32 |
| §19.4 Bedrock | IT-RAG-57, IT-RA-05 (blocked SP-38) |
| §21.7, §21.8 Anthropic only for the MVP; Bedrock, OpenAI post-MVP | IT-RA-01, IT-RA-05, IT-MCAT-02/04, IT-UI-19, IT-HELM-16/19 (MVP: Anthropic); post-MVP: IT-RAG-49/50/51/57, IT-UI-32, OpenAI/Bedrock parts of IT-RA-05, IT-RAG-54, IT-EGW-17 |
| §19.5 A-28 rejected: no status, no sync monitoring | IT-SS, IT-ARGO, status rows of IT-OS/IT-RA/IT-RAG/IT-CTRL/IT-FI withdrawn; IT-GIT-16/19 |
| §19.5 A-31 edit conflicts via git merge only | IT-OS-25; IT-GOW-02/03; IT-GIT-09/10/18; IT-API-53; IT-PM-06; IT-UI-08/35 |
| §19.5 one runtime namespace (Helm) + one other namespace | IT-HELM-08/22; IT-RA-02; IT-ESO-10; §1.2 |
| §19.6 Q-46 objects in use cannot be deleted | IT-API-35/38/54; IT-ESO-08 |
| §19.6 Q-47 stable hidden id; renaming | IT-API-55; IT-CODEC-01/05/08 |
| §19.6 Q-48 newline after each chain item | IT-PRS-01 |
| §19.6 Q-49 most specific egress rule wins | IT-EGW-04 (*superseded 2026-12-12 round 8 by §20.5; IT-EGW-04 rewritten*) |
| §19.6 Q-50 Standard Webhooks v1; Generate `whsec_` | IT-WV-01/02; IT-RT-12; IT-SW-09; IT-UI-31; IT-API-42 |
| §19.7 Q-58 GitHub `X-Hub-Signature-256` accepted on `webhook` Endpoints | IT-WV-09/10; IT-PROXY-56; IT-API-42; IT-RT-12 |
| §19.6 Q-51 greyed side checkbox; upgrade fails on a used base URL | IT-EP-04; IT-EDGE-04; IT-UI-22; IT-HELM-19 |
| §19.6 Q-52 / Q-53 Bedrock fields, required defaults, common ModelConfig fields | IT-HELM-16; IT-RAG-57 (blocked SP-38); SP-34 |
| §19.6 Q-54 one credential per Endpoint, sharing not rejected | IT-API-31/38 |
| §19.6 Q-55 no `400 modeNotAllowed…`; non-POST webhook → 405 | IT-IGW-10; IT-PROXY-43 |
| §19.6 payload limits removed | IT-PROXY-08/58, IT-EDGE-07, IT-HELM-04 withdrawn; IT-HELM-20 |
| §19.6 design defaults (DM-Q-24, Q-56, D-Q-47, Q-57) | IT-SW-05, IT-ESO-07 withdrawn; IT-EGW-09; IT-RAG-35; IT-API-56 |
| §20.4 fixed `https://` label on URL fields; Model API endpoint and Endpoint configuration URL `https://` only | IT-UI-36; IT-API-48 |
| §20.4 Connection origins `https://` only; §20.5, §20.21 optional prefix rules (default allow / default deny), hidden rule ids, one credential per Connection (*credential part superseded by §31*) | IT-API-17; IT-CODEC-12; IT-API-46; IT-RAG-09/10/55; IT-EGW-04; IT-UI-30, IT-UI-40 |
| §31 Connection credentials per origin (optional per origin, no Connection-level credential, Admin relate per origin credential) | IT-PE-18, IT-PE-32; IT-API-17; IT-API-46; IT-CODEC-12; IT-RAG-10/55; IT-EGW-04, IT-EGW-08; IT-UI-30, IT-UI-40 |
| §20.3 no delete while any relationship exists (held or pointing at it), any actor; 409 `inUse` with `contains` / `referrers`; Delete disabled with the list | IT-API-54, IT-API-35, IT-ESO-08, IT-PE-10, IT-PE-26, IT-RAG-18, IT-RA-28, IT-UI-34 |
| §20.13 DNS-label fields | IT-UI-37 |
| §20.14 disabled checkbox labels; §20.15 required marks | IT-UI-38 |
| §20.20 dark mode switch | IT-UI-39 |
| §20.6–§20.12, §20.21 GitRepository: one remote URL, derived GET/POST egress, `.git` optional, clone root + console name, name independent of the remote, push by token scopes, credential scheme | IT-API-57; IT-EGW-18; IT-RAG-12; IT-GIT-17; IT-PRS-12; IT-UI-18; IT-API-45; IT-CODEC-12; IT-HELM-06; SP-39 |

---
## 8. Issues found

Issues I-1…I-31 were resolved in the earlier consistency pass; their resolutions stand except
where marked *Withdrawn* or *Moved* below. Issues I-32…I-45 were raised against the 2026-12-10
documents; I-32…I-41, I-43 and I-44 were resolved by document edits in the final pass
(2026-12-10). *Revised 2026-12-10 r2–r5:* I-10, I-15, I-21, I-27, I-40 withdrawn with the
features they concerned; I-11 and I-22 moved to Endpoints; I-45 resolved by `00` §14.1; I-42
remains open; I-46…I-55 are new; I-46, I-47, I-53, I-54, I-55 were resolved in the final pass,
I-48…I-52 are proposals awaiting product-owner confirmation (`09` group A). *Revised 2026-12-10 r6
(`00` §18):* I-48…I-52 resolved by the accepted defaults (`00` §18.10); I-11, I-22, I-34, I-47
revised; I-56…I-63 are new; I-56, I-57 and I-63 were resolved in the r6 consistency pass.
*Revised 2026-12-11 r7 (`00` §19):* issues tied to withdrawn features are marked Withdrawn; I-64…I-77
are new. *Revised 2026-12-11 r7 third set (`00` §19.6):* I-64, I-65, I-72, I-74, I-75, I-77 resolved,
I-66 withdrawn; I-78 is new. Tests that depend on open items are parameterised or assert
the proposed behaviour stated here. Remaining runtime uncertainties are spikes (§6);
product-owner decisions are in `09-open-questions.md`.

| ID | Resolution (where changed) | Status |
|---|---|---|
| I-1 | Runtime namespace is `adc-runtime` in all documents (04 renamed). | RESOLVED |
| I-2 | Per-agent gateway authorisation follows 06 §2.4 in 04 §3.7/§7.4 (header `X-ADC-Gateway-Token`, `<a>-gw-token`, `adc-gwkeys-<c>`, `<a>-egress`, port 8080, `/c/<connection>/<origin>/<path>`); SP-01 still records the fallback layout. *(2026-12-12 G1: SP-01 confirmed the 06 §2.4 layout.)* | RESOLVED |
| I-3 | 04 now uses a separate AgentTemplate `<a>`, ConfigMap key `prompt`, alias = ConfigMap name, per-origin access policy. | RESOLVED |
| I-4 | Max distinct Prompts per Worker = 18 − D (D = data sources of the profile's default template; `MaxDistinctPromptRefs(profile)`). | Withdrawn (2026-12-11 r7: distinct-Prompt cap withdrawn, A-26) |
| I-5 | EgressPolicy only for Runtime Agents with outbound Connections/GitRepositories (04 aligned to 06); inference reachability without it is 06 GAP-17 / SP-03. *(2026-12-12 G1: SP-03 — reachable with and without it.)* | RESOLVED |
| I-6 | Stale `If-Match` → 409 `conflict` (04 §4.1/§4.3/§6.2 changed; FR-034). | Superseded (2026-12-11 r7: A-31 — git merge conflicts only, no If-Match) |
| I-7 | `*NotReadyError` → 409 `runtimeAgentNotReady`. | Withdrawn (2026-12-10: error type withdrawn with C9) |
| I-8 | In-memory invocation queue (FR-086, Q-10). | Withdrawn (2026-12-10: no console invocation) |
| I-9 | Canonical YAML = 05 §8.1 (Go struct order); 04 §4.2.4 changed. | RESOLVED |
| I-10 | Connector IDs and catalog Helm keys. | Withdrawn (2026-12-10 r2–r5: Connector catalog withdrawn, `00` §14.2) |
| I-11 | Webhook message built from the Endpoint `spec.webhook.payload` (`preamble`, `includeHeaders`, raw body; 05 §3.8, 06 §6.4). | RESOLVED (*moved r2–r5:* from `Connection.spec.inbound.payload` to Endpoints; *moved r6:* built by the generated agentgateway webhook policy, IT-IPG-02 / IT-IGW-04, not by the proxy's `WebhookConverter`, which is Conditional, D-Q-39) |
| I-12 | `inv_…` id and state `InputRequired` in 06 §7. | Withdrawn (2026-12-10: no invocation ids) |
| I-13 | Admission: VAP for envelope/writer rules; optional webhook for spec validation and DM-INV-05. | Withdrawn (2026-12-11 r7: C8 admission withdrawn) |
| I-14 | `flags` mirrors `spec.permissions`; conflicting write → 422 (04 §4.3.1). | RESOLVED |
| I-15 | Reasoning status `ReasoningDisabledByPlatform`. | Withdrawn (2026-12-10 r2–r5: Helm reasoning flag withdrawn, `00` §15.4) |
| I-16 | Commit subjects use lowercase kind (04 §5 changed to 05 §8.3). | RESOLVED |
| I-17 | 04 §4.1 adds `*CSRFError`, `*AuditWriteError`; `CompleteLogin` → `*UnauthenticatedError{loginFailed}`; caller-input precondition violations → `*ValidationError`. | REVISED (2026-12-11 r7) — `*CSRFError`, `*AuditWriteError` withdrawn with the authentication-design and audit scope (IT-API-01) |
| I-18 | PolicyEngine precondition violation → `Allowed=false` (04 §4.2.2). | RESOLVED |
| I-19 | `CredentialStore.Put` replay semantics defined (read-back compare) (04 §4.2.6). | Withdrawn (2026-12-11 r7: replay idempotency not requested) |
| I-20 | Commit scan covers raw, base64, base64url, hex, URL-encoded (04 §4.2.4). | Withdrawn (2026-12-11 r7: commit secret scan, FR-132, withdrawn) |
| I-21 | Webhook path `<webhookExternalURL>/<connection>/<webhookId>`. | Withdrawn (2026-12-10 r2–r5: webhooks are `webhook` Endpoints at `<side base>/<e>/<w>-<m>`, `00` §14.1) |
| I-22 | Duplicate delivery → 202 with original task id; rate limit counts failures only, per (Endpoint, source) (C17; D-Q-38). | Withdrawn (2026-12-11 r7: dedupe and rate limits not requested) |
| I-23 | One Helm schema: 04 keys, 06 values. *Revised r2–r5:* keys of 04 §9.1 (`inbound.*`, `runtime.kagent.harness`, `defaultTemplate`); withdrawn keys tested by IT-HELM-06. | RESOLVED |
| I-24 | Prompt ConfigMaps only while referenced (04 PromptSync aligned to 06). | RESOLVED |
| I-25 | Added as 06 GAP-26 / V-15; spike SP-18 remains. *(2026-12-14 G1: SP-18 reported, 06 GAP-26 resolved; open conversations keep the old prompt, `09` A-67 answered 2026-12-14.)* | RESOLVED (*spike done 2026-12-14 G1*) |
| I-26 | GAP IDs are canonical in 06 (`GAP-01`…`GAP-32`); this plan uses the 06 IDs. | RESOLVED |
| I-27 | `ro-api` API-usage instructions (FR-112). | Withdrawn (2026-12-10 r2–r5: GitRepository access modes withdrawn, `00` §14.3) |
| I-28 | FR-072 and DM-INV-05 check collisions on Worker save only. | RESOLVED |
| I-29 | `Deleting`/`Unknown` added to FR-134, 02 §8, 05 §2.4 (proposed, Q-16). | Withdrawn (2026-12-11 r7: status vocabulary withdrawn, A-28) |
| I-30 | Gateway tokens written by the CredentialStore library linked into `adc-controller` (`WriteSystemValue`); RBAC in 04 §7.5. *(Per-Model gateway keys: withdrawn r2–r5.)* | RESOLVED (revised 2026-12-10 r2–r5) |
| I-31 | `adc-controller` may manage adapter-labelled ExternalSecrets in `adc-system` (04 §7.5). | RESOLVED |
| I-32 | 04 D-Q-24 cited UI requirement "UI-20", which 02 lacked. | Withdrawn (2026-12-11 r7: UI-20 withdrawn) |
| I-33 | E4 for an `existing` Credential with a value but without `overwriteExisting` has no specified status/code in 04 §4.3.5. | Withdrawn (2026-12-11 r7: existing entries withdrawn, `00` §19.2) |
| I-34 | Proxy problem body and 202 body. | REVISED (2026-12-10 r6) — 04 §4.3.5: proxy problems carry `type`, `title`, `status`, `traceId` only (the proxy produces no 400 any more, so no `reason`); `202 {taskId}` and `400 {"error":"modeNotAllowedForEndpointType"}` are produced by agentgateway (IT-PROXY-60, IT-IGW-03/04); *r2–r5:* `externalAgentAuthNotConfigured` withdrawn with D-Q-21. |
| I-35 | Behaviour when status writes fail (status namespace unavailable) is not specified. | Withdrawn (2026-12-11 r7: no status namespace, `00` §19.5) |
| I-36 | `StatusStore.GetStatus` representation of "absent" is not defined (05 §10.1). | Withdrawn (2026-12-11 r7: StatusStore withdrawn) |
| I-37 | Namespace of reveal ExternalSecrets (`adc-secrets` assumed) is listed as open in 04 I-13. | Withdrawn (2026-12-11 r7: reveal copies withdrawn, A-36) |
| I-38 | Component C5 was named "Credential Store" in 04 but by its former name in parts of 03/05 (04 I-16). | RESOLVED — `CredentialStore` in all documents (this plan included); suite ID IT-SW kept for ID stability. |
| I-39 | Routing-table ConfigMap key and format. | RESOLVED — 06 §6.5 defines `adc-inbound-routes` key `routes.yaml` (`version: 1`); IT-RT/IT-RA-17 follow it. |
| I-40 | 08 `stub-llm` thinking-block mode. | Withdrawn (2026-12-10 r2–r5: IT-LLM withdrawn; mode no longer needed) |
| I-41 | T3 needs an ESO store that supports PushSecret and per-property writes to emulate an external provider (`ext-fake`); ESO's fake provider does not support PushSecret property semantics fully. | Withdrawn (2026-12-11 r7: `ext-fake` no longer needed — existing entries withdrawn) |
| I-42 | E38 and the Worker form expose harness/default-template details (MCP tools, Skills) whose names may be runtime-specific; NFR-010 neutrality scope for E38 is not stated. IT-UI-15 exempts the E38 panel. | RESOLVED (2026-12-11 r7: A-16 rejected — the presets panel and its neutrality exemption are withdrawn, `02` FR-079 / UI-7, 04 E38) |
| I-43 | `Mutation.Verb` has no `rotate`/`writeValue`; commit verb for value writes is ambiguous between 04 §4.2.4 and 05 §8.3. | REVISED (2026-12-11 r7) — verb `write-value` only; `rotate` withdrawn (`05` §8.3) |
| I-44 | 04 §7.5 relies on admission policies (annotation-only patch of the ArgoCD Application by `adc-console`; name restrictions for `adc-console` Secrets in `adc-secrets`) that 05 §2.5 does not specify. | Withdrawn (2026-12-11 r7: C8 admission withdrawn) |
| I-45 | Q-31 caller authentication. | RESOLVED (r2–r5) — `00` §14.1: authentication by Endpoint type on both sides; IT-CAUTH and IT-PROXY-21/36 withdrawn. |
| I-46 | 08 `ORDER_404_401` (08 I-23) proposes 404 for a failed authentication on a known Endpoint naming a non-subscribed Runtime Agent; 04 §3.17 / 06 §6.4 authenticate first (401; 04 I-24, D-Q-29). IT-PROXY-39/43 are parameterised and pinned to 04. | RESOLVED by design (proposed; final pass) — 08 `ORDER_404_401` = `401` (08 I-23); 04 D-Q-29 and I-24 closed; confirmation in `09` group A. |
| I-47 | 08 AC-ENDPOINT-15 expected `agent-recorder` (as harness image, variant P) to record remainders such as `/tasks/42`. | RESOLVED (final pass; *revised r6*) — 08 AC-ENDPOINT-15 uses install variant R; *r6 (`00` §18.3):* the remainder and query are observed in agentgateway's inbound access log and the recorder (agentgateway's A2A backend) receives the bare `POST /agents/adc-runtime/<a>` (IT-PROXY-46, IT-IGW-01); kagent never sees remainders (GAP-34 resolved; IT-PROXY-47 withdrawn). |
| I-48 | 04 §3.17: table swap waiting for Secrets vs a missing Endpoint Secret answering 503. | RESOLVED (2026-12-10 r6, A-06 accepted) — apply after a bounded wait (`inbound.proxy.configSecretWait`); the affected Endpoint answers 503 with a stale per-Endpoint hash (IT-RT-04, IT-PROXY-29/48). |
| I-49 | Withdrawn Helm keys: reject or ignore. | RESOLVED (2026-12-10 r6, A-08 (a) accepted) — rejected with a message naming the replacement (IT-HELM-06/14; parameterisation removed). |
| I-50 | Harness image without digest: warning vs error. | RESOLVED (2026-12-10 r6, A-08 (b) accepted) — error in the `mvp` profile, warning in dev (IT-HELM-05 asserts both). |
| I-51 | Header stripping on `open` and `webhook` Endpoints; authentication headers in `includeHeaders`. | RESOLVED (2026-12-10 r6, A-05 accepted; DM-INV-42) — strip on every type (FR-191, IT-PROXY-56, IT-IDF-01); `includeHeaders` may not list authentication headers (422 `AuthHeaderNotForwardable`, IT-API-42). |
| I-52 | Endpoint Credential ExternalSecret while the Endpoint is disabled. | RESOLVED (2026-12-10 r6, A-07 accepted) — kept (IT-RAG-43). |
| I-53 | 08 §3.1/§3.3 (stub description "through the Model's LLM route") and the inference definition still mention the per-Model LLM route, withdrawn by `00` §14.2 / 06 §3.2. | RESOLVED (final pass) — 08 §2.3, §3.1, §3.3, AC-CRED-08, AC-MODEL-06, AC-OBS-01, §10, A-7 describe direct inference (LLM route marked withdrawn). |
| I-54 | 05 DM-INV-37 names the Helm key `endpoints.external.baseUrl`; 04 §9.1 and 06 use `inbound.external.baseUrl` (04 I-23). IT-HELM and IT-API-31 use the 04 key. | RESOLVED (final pass) — 05 DM-INV-37, §3.8 and §5 use `inbound.<side>.baseUrl` (04 I-23 closed). |
| I-55 | 06 §8 does not state the `IngressReady` condition for a side without chart-managed ingress (`inbound.<side>.ingress.create: false`, D-Q-35). IT-RAG-40 asserts the proposal. | RESOLVED (final pass) — 06 §8 row added (proposed): the side does not count towards `IngressReady`; no enabled side with chart ingress → `IngressReady=Unknown, ExternallyManaged`; 04 C7 failure modes and 05 §3.8 aligned. |
| I-56 | 08 §2.4 still lists the proxy as producing (5) `400 modeNotAllowedForEndpointType` / `405`, and the "Webhook accepted response" with an accept timeout (proxy delivery id) and duplicate-delivery `202` with the original id (A-02, A-21); with `00` §18.3 these come from agentgateway, and dedupe / accept timeout are not expressible there (04 I-34, D-Q-39, `06` GAP-38). This plan tests the r6 design (IT-IGW-03/04/07/08) and keeps the r5 behaviour only as Conditional rows (IT-PROXY-52…54). | RESOLVED (2026-12-10 r6) — 08 §2.4 aligned: check (5) `400` / `405` from agentgateway; "Webhook accepted response" = `202` from agentgateway, delivery-ID / duplicate clauses only with the D-Q-39 fallback. The product-owner choice (MVP without dedupe / accept timeout) is `02` Q-45 (`09` A-40). |
| I-57 | Non-POST on `webhook` Endpoints: `06` I-06-29 (proposed r6) answers `405` from the webhook policy; 04 I-32 / §4.3.5 said `404`. | RESOLVED (2026-12-10 r6) — 04 adopted `06` I-06-29 (§3.17, §4.2.16, §4.3.5; I-32 resolved); IT-IPG-02, IT-IGW-08/10 assert `405` (`Allow: POST`); SP-35 (4) verifies it. |
| I-58 | The D-Q-39 fallback has no enabling switch: 04 §9.1 says `inbound.proxy.webhook.*` is "ignored unless the fallback is enabled" but names no key, and C7 must then stop generating `<a>-ep-<e>-webhook` (IT-PROXY-54). Conditional rows assume a key `inbound.proxy.webhook.fallback.enabled` (proposed). | Withdrawn (2026-12-11 r7: no fallback design, A-40) |
| I-59 | The webhook policy takes the task id from `result.task.id` of kagent's A2A 1.0 `SendMessage` response (assumed, `06` V-32). IT-IPG-02 (golden) and IT-IGW-04 depend on it. | **RESOLVED 2026-12-12 G1 (SP-35, SP-32):** kagent's `returnImmediately` answer carries the task at `result.task.id` (`SUBMITTED`); the sender gets `202 {"taskId": <kagent task id>}`; an answer without a task passes through unchanged (status for a JSON-RPC error: `09` A-53). |
| I-60 | Acceptance of the generated `AgentgatewayPolicy` objects (`<a>-inbound-rewrite`, `<a>-ep-<e>-webhook`) is not mapped to a console condition in `06` §8 (only HTTPRoute parent conditions feed `routed`); a rejected webhook policy would let signed bodies reach kagent unconverted (04 T-28). IT-FI-32 asserts `routed=false` for the pair (proposed). | Withdrawn (2026-12-11 r7: no console conditions, `00` §19.5) |
| I-61 | Agent card through Endpoints: `02` FR-189 (aligned r6) says it is not exposed through Endpoints in the MVP (proposed), as 04 D-Q-42 / I-33 and `06` §6.6. IT-IGW-08, IT-EP-02/09/11 assert "not routed"; IT-PROXY-20 withdrawn. | RESOLVED (2026-12-11 r7: A-39 — agent card does not matter; card tests withdrawn) |
| I-62 | Conversion of non-UTF-8 webhook bodies is unspecified for the agentgateway policy (`string(request.body)`, `06` §6.4 "not verified"); the former proxy proposal was base64 with a note line (IT-WCONV-03). IT-IGW-05 records the behaviour. | **Facts known 2026-12-12 G1 (SP-35):** `string(request.body)` converts lossily (U+FFFD per invalid sequence, NUL kept) and kagent accepts the result; lossless delivery (e.g. base64 when not UTF-8) was `09` A-52 — lossy accepted 2026-12-14 (`00` §26.4). |
| I-63 | `02` FR-088 step 1, FR-179 check (5) and Q-43 assigned mode enforcement to the proxy (04 I-29); `00` §18.3 wins. Tests follow `00` / 04 / 06: the proxy produces no `400`/`405` (IT-PROXY-43/55/60), agentgateway does (IT-IGW-03/08/10). | RESOLVED (2026-12-10 r6) — `02` FR-088, FR-179 and Q-43 aligned (04 I-29 resolved). |
| I-64 | `05` DM-INV-03 still states that names are immutable (FR-032), but FR-032 is withdrawn and renaming is open question Q-47. IT-API-04 is withdrawn; no test asserts immutability or renaming. | RESOLVED (2026-12-11 r7 consistency pass) — `05` DM-INV-03 withdrawn; *r7 third set:* renaming allowed with a stable hidden id (`00` §19.6 Q-47; `05` DM-INV-43; IT-API-55) |
| I-65 | Deleting a referenced object: `05` DM-INV-22 (withdrawn) says deletion is allowed and containers report `ReferencesResolved=False`, but `02` Q-46 is open and `00` §19.5 removes status. IT-API-12/35/38 (delete part) and IT-ESO-08 (consumer part) are on hold for Q-46. | RESOLVED (2026-12-11 r7 third set) — objects in use cannot be deleted (`00` §19.6 Q-46; `05` DM-INV-44; IT-API-35/38/54, IT-ESO-08) |
| I-66 | `05` DM-INV-40 lets an Endpoint lower the payload limit (`webhook.payload.maxBodyBytes`) and sets Helm keys for it; only the 1 MiB limit was requested (`00` §18.8, §19.1). Tests assert only 1 MiB for every type (IT-PROXY-08/58, IT-HELM-04); per-Endpoint lowering is not tested. | WITHDRAWN (2026-12-11 r7 third set) — all Endpoint payload limits removed (`00` §19.6); DM-INV-40 withdrawn |
| I-67 | `05` / `06` (as read on 2026-12-11) still describe status: `Valid=False` (DM-INV-14/41, `06` §8), `ReferencesResolved`, `ProxyConfigLoaded`, `Worker.status.runtimeAgents[].modelBaseUrl` (FR-058), `adc-status` (DM-INV-31), and the namespaces `adc-objects`, `adc-status`, `adc-secrets`, `adc-egress`. `00` §19.5 removes status monitoring and the namespace split. 07 follows §19.5: FR-058 is tested from the Model spec (IT-UI-33); generated objects live in the runtime namespace or `adc-system`. | RESOLVED during this revision — `05` / `06` were updated for `00` §19.5 in parallel (status, `Valid=False`, `ProxyConfigLoaded`, namespaces); 07 follows them |
| I-68 | `06` GAP-21 / SP-08 still refer to FR-153 (token usage), which is withdrawn. SP-08 is withdrawn here. | RESOLVED (2026-12-11 r7 consistency pass) — `06` GAP-21 withdrawn |
| I-69 | `06` V-21 (ArgoCD with controller-added finalizers) presumed a controller that `00` §19.5 removes. | RESOLVED — 06 withdrew V-21 (A-28); SP-26 withdrawn |
| I-70 | `04` endpoint list (as read on 2026-12-11, being revised in parallel) still contains E15 rotate, E16 as "reveal", E17 refresh, E18/E19 preview, E28 sync status, E33 push hook, effort in E45. 07 treats E15/E17/E18/E19/E28/E33 as withdrawn and E16 as display (§7.3). | RESOLVED (2026-12-11 r7 consistency pass) — `04` E15, E17, E18, E19, E28, E33 withdrawn; E16 is display; E45 has no effort |
| I-71 | `06` V-33 / GAP-39 (Bedrock `baseUrl` and authentication) had no spike; SP-38 is added here. 06 should reference SP-38. | RESOLVED (2026-12-11 r7 consistency pass) — `06` GAP-39 / V-33 reference SP-38 |
| I-72 | After `00` §19.5 the console writes runtime manifests only when it saves a change. How generated manifests are updated after an out-of-band edit of a console object in git, or after a Helm values change (`02` Q-56), is not defined. IT-RAG-35 is on hold (Q-56); out-of-band edits are not tested. | RESOLVED (2026-12-11 r7 third set; Design default (r7, not a product-owner decision), Q-56) — `02` FR-139: regenerate in the change commit and on start-up; IT-RAG-35 |
| I-73 | The Helm pre-upgrade hook (`05` §3.2.1, A-42) must read the existing Models; `05` says it compares with Models in `adc-objects` (cluster), while `00` §19.5 has the console read git. IT-HELM-19 asserts only the outcome (upgrade fails / succeeds). | RESOLVED — `05` §3.2.1: the hook Job reads the console-object ConfigMaps in the console namespace; the console itself reads git |
| I-74 | `05` defines webhook signature defaults (header, algorithm, prefix) while `02` Q-50 (signature format) is open. IT-WV-08 is on hold; IT-WV-01/02 and IT-PROXY-01/02 use the fixture format only. | RESOLVED (2026-12-11 r7 third set) — Standard Webhooks v1 (`00` §19.6 Q-50); per-Endpoint settings withdrawn (IT-WV-08); IT-WV-01/02 rewritten |
| I-75 | `02` FR-056 lists `baseUrl` among the provider fields for Anthropic and OpenAI, while `05` §3.2 / `06` §3.2 make `baseUrl` a separate required Model field (A-30) excluded from `fields[]`. IT-HELM-16 and IT-RAG-01 follow 05/06. | RESOLVED (2026-12-11 r7 third set) — `02` FR-056: `baseUrl` is the Model's API endpoint field, not a provider field (`00` §19.6 Q-52) |
| I-76 | `02` UI-17 still lists "readiness" in the Worker's Endpoint URL panel; `00` §19.5 removes status. IT-UI-16 / IT-API-22 assert no readiness. | RESOLVED — `02` UI-17 no longer lists readiness |
| I-77 | `02` FR-040 ("reference to an existing secret/ESO entry") and FR-046 ("including entries that already exist") conflict with `00` §19.2 (pre-existing values via `secretRef`; no existing entries). Tests follow §19.2. | RESOLVED (2026-12-11 r7 third set; Design default (r7, not a product-owner decision), Q-57) — a Credential is always console-created and owned; attaching an existing entry is withdrawn (`02` FR-040, FR-046) |
| I-78 | *(New 2026-12-11 r7 third set.)* The GitHub fixtures (`test/fixtures/webhooks/github/*`, IT-IGW-04, `08` examples with Endpoint `github`) assume GitHub as a webhook sender, but GitHub signs with `X-Hub-Signature-256` (hex HMAC over the body) and cannot produce Standard Webhooks v1 signatures (`00` §19.6 Q-50). The fixtures are re-signed in Standard Webhooks format; a real GitHub delivery would fail with `401`. | RESOLVED (2026-12-11 r7, `00` §19.7 Q-58) — GitHub's `X-Hub-Signature-256` is accepted; the GitHub fixtures are signed in GitHub format (IT-WV-09/10) |

---

## 9. Assumptions

| ID | Assumption |
|---|---|
| A7-1 | kind can run the platform's pinned kagent, agentgateway (Gateways `adc-egress`, `adc-ingress` and the side Gateways `adc-internal`/`adc-edge`), external-dns, ESO and ArgoCD versions on a CI runner (8 vCPU, 16 GiB); otherwise S4/S5 move to a long-lived test cluster with per-run namespaces. |
| A7-2 | **Withdrawn (2026-12-11 r7: existing entries and `ext-fake` withdrawn, `00` §19.2.)** |
| A7-3 | `stub-llm` (08 §3.3) serves as the Model endpoint directly in Anthropic mode (ModelConfig `anthropic.baseUrl`) and in OpenAI mode (`openAI.baseUrl`, *r6*; post-MVP, `00` §21.8); inference never passes agentgateway (`00` §18.2); the real Anthropic API is not used at component level (*revised r2–r5:* SP-22 withdrawn). |
| A7-4 | Test-only RBAC may let the `probe` Pod read gateway-token Secrets in T3 (never shipped in the chart). |
| A7-5 | kagent and agentgateway CRD manifests for envtest are vendored from the pinned platform versions (`test/crds/<component>/<version>/`); a version bump re-runs S2 and S6. |
| A7-6 | *Revised 2026-12-11 r7:* Gitea branch-and-merge semantics (merge conflicts, A-31) are close enough to GitHub for component tests; branch protection is not tested (A-33). |
| A7-7 | The T3 kind cluster uses Calico (NetworkPolicy enforcement) so proxy-bypass tests (IT-PROXY-25, IT-FI-21) are meaningful. |
| A7-8 | The test-only `crdfake` storage backend is never shipped and exists only to prove modularity (IT-SWAP); a production `crd` backend will reuse the same contract suites. |
| A7-9 | The Inbound Auth Proxy is built by this project (`00` §14.4) as a separate binary `adc-inbound-proxy`; when it is replaced by another gateway after the MVP (FR-185), IT-RT/IT-EAUTH/IT-IDF become configuration tests and IT-PROXY keeps its black-box rows (*r6:* IT-MODE/IT-WCONV are Conditional fallback tests only; IT-IPG/IT-IGW are unaffected by the replacement). |
| A7-10 | **Withdrawn (2026-12-11 r7: C8 admission withdrawn.)** |
| A7-11 | external-dns with the RFC2136 provider against `stub-dns` is a faithful stand-in for the platform DNS automation for component tests; provider-specific behaviour (AWS API Gateway custom domains, Cloudflare tunnel hostnames) is checked by SP-29/SP-30 and 08. *Revised 2026-12-12 r9 (`00` §21.1, §21.3, §21.4):* AWS API Gateway is post-MVP and not checked; the MVP deployment's internal side uses the same RFC 2136 provider against BIND9, and its external side (Cloudflare provider, CNAME to the tunnel) is checked on the dev cluster by SP-29 and 08 AC-INST-10. |
| A7-12 | The harness image can be built in CI (S0b) from the pinned `golang-adk` base for each supported kagent version without network access beyond the registry mirror. |
| A7-13 | `cel-go` with declared stand-ins for agentgateway's CEL functions (`json`, `toJson`, `default`, `uuid`, `string`) is precise enough to check that Endpoint data appears only as string literals (IT-IPG-04); the real evaluation is covered by IT-IGW on the pinned agentgateway (new r6). |
| A7-14 | *Revised 2026-12-11 r7:* whether `agent-recorder` must mimic kagent's answer to the wrapped webhook message is decided after SP-35 / SP-32; until then no row depends on it. *(2026-12-12 G1:* it must answer a `SendMessage` + `returnImmediately` with `result.task` (`id`, `TASK_STATE_SUBMITTED`) as kagent does (SP-32), which SP-35's recorder already did.) |
| A7-15 | *(New 2026-12-11 r7.)* In T3 the generated manifests reach the cluster only through the platform's sync of the GitOps repo (ArgoCD from Gitea); tests observe runtime and ESO state themselves — the console never reads it (`00` §19.5). |
