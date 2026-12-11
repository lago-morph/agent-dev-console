# 09 — Open Questions, Spike Register and Risks (round 7)

Status: **Draft — pending product-owner review.** Rewritten in the round-7 consistency pass
(2026-12-11, after `00-inputs.md` §19 incl. §19.5).

This register is the single list of what is still open across `01`–`08`. It decides nothing and
proposes no design (`00` §19.1). Every row cites the **source IDs** of the other documents; the
first ID of a row is its **canonical ID**, further IDs that ask the same thing are **aliases**.
Groups: **A** open product-owner questions, **B** spike register, **C** risks. Former register
row IDs (A-nn, B-nn, C-nn of rounds 1–6) are listed as aliases or under "Closed in r7".

---

## A. Open product-owner questions

| Canonical ID | Aliases | Question | Waits on spike |
|---|---|---|---|
| `02` Q-46 | `07` I-65 | What happens when an object that other objects reference (a Model used by a Worker, an Endpoint with subscribers, a Credential bound by a Connection) is deleted? | — |
| `02` Q-47 | `07` I-64; `05` DM-INV-03 (withdrawn) | May an object's name be changed after creation? | — |
| `02` Q-48 | `05` DM-Q-26 | What, if anything, separates Prompt-chain items in the rendered system prompt? | — |
| `02` Q-49 | — | When several egress rules of a Worker's Connections match one request, whose credential is injected? | — |
| `02` Q-50 | `08` I-40; `07` I-74; `05` DM-Q-17 (signature part) | Which signature format (header, algorithm, encoding) does HMAC verification on `webhook` Endpoints use? | — |
| `02` Q-51 | — | What happens when an Endpoint has a side's flag set but that side's base URL is not configured in the Helm values? | — |
| `02` Q-52 | `07` I-75; `06` GAP-39 | How do the required Model API endpoint and credential (A-30) relate to the provider fields (`baseUrl` is listed as a provider field in `02` FR-056 but is a separate Model field in `05`/`06`; Bedrock `region`) and to Bedrock authentication? | SP-38 |
| `02` Q-53 | — | Are kagent's provider-independent ModelConfig fields (e.g. `stream`, `defaultHeaders`, `tls.disableVerify`) in scope of the Helm-defined Model fields? | SP-34 |
| `02` Q-54 | — | Does the one-Endpoint-per-secret rule (FR-173) also apply when the credential is a Kubernetes Secret name + key? | — |
| `02` Q-55 | `08` I-39; `04` D-Q-30 (open part) | With every `webhook` body encapsulated (A-41), is there any remaining case for `400 modeNotAllowedForEndpointType` on a `webhook` Endpoint (and with it the per-Endpoint mode display of FR-186)? | SP-35, SP-32 |
| `02` Q-56 | `04` D-Q-45; `07` I-72 | The console writes runtime manifests only when it saves a change: how are manifests already in git updated after a Helm values change (harness image, base URLs, default AgentTemplate, `models.providers`) or an out-of-band edit of a console object, and does the Helm pre-upgrade hook read Models from git or from the cluster (`05` §3.2.1 currently reads the cluster ConfigMaps)? | — |
| `02` Q-57 | `07` I-77; `08` I-37 | Does a console Credential still reference an entry that already exists in the secret provider (`00` §13.8; FR-040, FR-046, UC-2; `08` AC-CRED-02, -16, -17), or are pre-existing values only used as a Kubernetes Secret name + key (`00` §19.2)? If kept, does deleting the Credential delete that entry (FR-045)? | — |
| `05` DM-Q-24 | — | How does basic-encoded credential injection (`encoding: basic`) work when the credential is a Kubernetes Secret name + key? | — |
| `05` DM-Q-25 | — | Is a private CA needed for any MVP Connection (e.g. Nexus, SonarQube), now that origin TLS options are withdrawn? | — |
| `04` D-Q-43 | — | Where is the value of the Credential form's **Generate** button produced (browser or console API)? | — |
| `04` D-Q-44 | — | What is the file layout inside `console/generated/` in the GitOps repo? | — |
| `04` D-Q-46 | "Console namespace name" | What is the name of the one console namespace, and is it chosen by the installer (`00` §19.5 names only the runtime namespace as a Helm value)? | — |
| `04` D-Q-47 | — | A git merge without conflict (A-31) can still yield a tree whose generated manifests or invariants are inconsistent (e.g. two changes that together break a `05` DM-INV): is anything done after a clean merge? | — |
| `04` D-Q-48 | — | Is a Credential's PushSecret / value Secret applied by the console directly or committed to git (a value must never be committed)? | SP-15, SP-24 |
| `08` I-38 | `04` D-Q-40; `05` DM-INV-41 | Does "option" in A-42 ("a Helm upgrade fails if it would remove a model / option still used by a Model") include an allowed value of a field (`05`/`04` include enum values; `08` AC-MODEL-17 tests models and fields only)? | — |
| `07` I-66 | `05` DM-INV-40 | Is the per-Endpoint setting that lowers the 1 MiB inbound payload limit (`webhook.payload.maxBodyBytes`, accepted with A-11 in r6) kept, given `00` §19.1? | — |

---

## B. Spike register

One row per spike. The canonical spike IDs are those of `07` §6; `04` §10.3 uses the same SP IDs
(checked in this pass: SP-01/02, SP-05, SP-15/24, SP-32, SP-35, SP-38); `06` GAP-/V- items and
the former register rows (B-nn) are aliases. No spike has a pre-chosen fallback: the decisions
listed wait for its result. Abbreviations in the last column: tests of `07`, ACs of `08`.

| ID | Aliases | What must be found out | Questions / decisions waiting on it | Items blocked on it |
|---|---|---|---|---|
| SP-01 | GAP-07, V-4; B-06 | Whether agentgateway `apiKeyAuthentication` per HTTPRoute authenticates per-agent gateway keys, and which Secret layout it accepts. | `04` D-Q-03; how Worker isolation on egress is achieved if it does not (R-01). | FR-106; IT-EGW-06, -07; AC-EGRESS-07 |
| SP-02 | GAP-07, V-3; B-07 | What kagent EgressPolicy does with the placeholder header `X-ADC-Gateway-Token` (with, without, wrong value). | `04` D-Q-03; generated prompt-section text; R-01, R-02. | FR-106; IT-EGW-15; AC-EGRESS-07 |
| SP-03 | GAP-17, V-13; B-14 | Whether a Runtime Agent with `egressPolicyRefs` still reaches its Model's API endpoint. | How inference egress is allowed for Workers with Connections (FR-053, FR-058, A-30). | FR-053; IT-EGW-17; AC-MODEL-07 |
| SP-05 | GAP-18, V-9, V-10; B-04 | Which header and JWT claims kagent `trusted-proxy` mode accepts through agentgateway's `a2a` backend; kagent A2A Service name/port. | `inbound.proxy.identityHeader` and forwarded claims (`04` §10.3); R-03. | IT-IDF-02, IT-PROXY-23, IT-IGW-11 (identity part) |
| SP-06 | GAP-19; B-23 | Whether agentgateway `backend.auth.aws` signs with a per-Connection credential. | Whether SigV4 Connections are offered, and their binding fields. | IT-EGW-09 (SigV4) |
| SP-07 | GAP-20; B-10 | Whether kagent, agentgateway and the proxy use a changed Secret value without restart. | FR-044 (anything needed after a value write); R-09. | FR-044; IT-EGW-10, IT-ESO-05, IT-PROXY-11 (value part), IT-PROXY-41, IT-CTRL-17; AC-CRED-07, -08, -17, AC-PERM-24 |
| SP-11 | GAP-23; B-11 | Whether one trace id survives side ingress → proxy → `adc-ingress` → kagent → egress → origin. | How correlation across the egress hop is achieved (NFR-020, `00` §8). | IT-TEL-05, -06 |
| SP-12 | GAP-24; B-25 | Which attribute carries the agent name on kagent spans/logs. | Correlation attribute (GAP-24). | — |
| SP-13 | GAP-25; B-26 | agentgateway tracing / access-log attribute names (route, rule `sectionName`, status). | Attribution of egress telemetry to a Connection (GAP-25). | — |
| SP-15 | V-1, `06` I-06-8; B-15 | ESO fields used by the generated manifests and the key mapping for a Kubernetes-backed store. | D-Q-48; `04` I-12; `06` I-06-8. | IT-ESO-07; goldens with ExternalSecrets |
| SP-16 | V-2, V-10; B-20 | Service names/ports of the egress Gateway, `adc-ingress` and the kagent A2A Service; ReferenceGrant needs for inbound routes. | Default `runtime.egressGateway.baseUrl`, proxy upstream URL, `runtime.kagent.a2aHost`. | goldens |
| SP-17 | V-11; B-22 | Effect of Agent delete/recreate on Sessions and running tasks. | Delete-confirmation text (UI-15). | UC-13 (2a) |
| SP-18 | GAP-26, V-15; B-17 | Whether editing an included prompt-library ConfigMap reaches the running agent. | Whether the adapter must do anything on Prompt edits (FR-066). | FR-066; IT-RAG-26; AC-PROMPT-04 |
| SP-19 | GAP-13, V-7; B-27 | The query-parameter credential-injection field of agentgateway `backend.auth`. | Whether `in: query` bindings are offered (GAP-13). | IT-RA-07 (query), IT-EGW-09 (query) |
| SP-21 | GAP-27 (resolved), V-28; B-08 | Whether this project's harness image runs as UID 65532 with the installed kagent and lets agents use `curl` / `git` as generated. | None (confirms the image, `00` §15.5); R-23. | IT-HIMG-01…04 |
| SP-23 | GAP-30, V-19; B-03 | Whether inbound A2A 1.0 through side ingress → proxy → `adc-ingress` → kagent streams SSE unbuffered and passes the identity header. | Whether sync-streaming works end to end per side (GAP-30). | IT-PROXY-18 (T3) |
| SP-24 | GAP-29, V-1, V-23; B-09 | PushSecret create/update of a console-managed value in a store outside Kubernetes, and whether deletion removes the entry. | D-Q-48; FR-045 / DM-INV-24 for remote stores; `04` §3.5, §5.9; R-15. | IT-SW-04, -06, -13, IT-ESO-02, -08, IT-API-14, IT-FI-09 |
| SP-27 | GAP-28; B-18 | Whether default-template Skills / MCP tools that need egress reach their targets for Workers with Connections. | GAP-28. | IT-RAG-34 (T3 part) |
| SP-29 | GAP-33, V-26; B-12 | Whether external-dns (HTTPRoute source) publishes one record per side hostname and removes it with the last route. | FR-176 DNS mechanism; `inbound.<side>.dns` shape (`04` D-Q-34); R-22. | IT-RA-25, IT-RAG-42, IT-EDGE-02, -03, IT-FI-28 |
| SP-30 | GAP-30, GAP-33, V-27; B-13 | Whether side Gateways, the dev tunnel and the MVP API Gateway preserve path and query and do not buffer SSE. | Usability of external sync-streaming (post-MVP note A-34, `04` D-Q-15); R-08, R-22. | IT-EDGE-06, IT-PROXY-18 (T3) |
| SP-31 | V-24; B-02 | Whether the path remainder and query reach agentgateway byte for byte through side ingress and proxy, and what kagent receives. | Confirms FR-187 (`00` §18.3). | FR-187; IT-PROXY-17, -46 (T3), IT-IGW-01, IT-IPG-01, IT-RAG-47, IT-EDGE-01; AC-ENDPOINT-15, -31 |
| SP-32 | GAP-35, V-25; B-01 | Whether kagent returns immediately for `SendMessage` + `returnImmediately: true`, returns the result for plain `SendMessage`, streams for `SendStreamingMessage`; what a webhook sender receives. | All webhook-response decisions waiting since A-40; Q-55; confirmation of `00` §17 (Q-41); R-19. | FR-180, FR-186; IT-PROXY-19, IT-IGW-02…06, -08, -09, IT-IPG-02…04, IT-RAG-48; AC-ENDPOINT-13, -14, -34, AC-INVOKE-15…17, AC-NFR-10 |
| SP-34 | V-31 (CRD side); B-33 | Whether every shipped `models.providers.<p>.fields[]` entry exists in the installed ModelConfig CRD with the same type and values. | FR-056 shipped field set; Q-53. | IT-MCAT-06 |
| SP-35 | GAP-38, V-32; B-31 | Whether an agentgateway policy can wrap any webhook body (incl. A2A bodies, A-41) into a new A2A 1.0 `SendMessage`, how non-POST is answered, and what is returned to the sender. | Where the wrap runs (`06` I-06-26, `04` D-Q-30); the `202` body and task-id source (`07` I-59); non-UTF-8 bodies (`07` I-62); `405` (`06` I-06-29); Q-55; R-24. | FR-088; IT-IPG-02…04, -08, IT-IGW-03…06, -08, -09, IT-RAG-48, IT-RA-30 (webhook part), IT-FI-32; AC-ENDPOINT-10, -36 |
| SP-36 | V-30; B-32 | Whether the `:path` transformation of `<a>-inbound-rewrite` replaces path **and** query on the `a2a` backend, and its order relative to `URLRewrite`. | How the query is kept from kagent if it does not (V-30); R-26. | FR-088, FR-187; IT-IPG-01, IT-IGW-01, IT-RAG-47, IT-RA-30 (rewrite part), IT-PROXY-17, -46 (T3); AC-ENDPOINT-15, -31, AC-INVOKE-15, -17 |
| SP-37 | V-31; B-34 | Which `openAI.*` fields (incl. `reasoningEffort`, `apiFormat`) reach the provider and under which wire name. | FR-054 for OpenAI; R-25. | IT-RAG-51 |
| SP-38 | GAP-39, V-33 | How kagent authenticates to Bedrock (`apiKeySecret` vs AWS credentials) and whether a custom endpoint URL can be set for `BedrockConfig`. | Q-52; the Bedrock mapping in ModelSync (`04` §10.3). | IT-RA-05 (Bedrock), IT-RAG-57 |

**27 spikes.** Not spikes (no investigation planned): GAP-01 (Anthropic thinking/effort fields —
external dependency on the product owner's upstream kagent PR; former B-36); GAP-31 (kro /
Crossplane backends — post-MVP; SP-25 withdrawn); known runtime limitations of `06` §10 (GAP-03,
GAP-04, GAP-06, GAP-09, GAP-10, GAP-11, GAP-12, GAP-14, GAP-32); platform assumptions of `04` §12
(ASM-07, ASM-08, ASM-14…ASM-17), `07` §9 and `08` §11 (former B-30).

---

## C. Risks

Canonical risk IDs are `04` §10.2 (mitigations there).

| ID | Aliases | Risk | Related |
|---|---|---|---|
| R-01 | C-05 | Per-agent gateway authorization cannot be expressed as designed (weaker isolation between Workers). | SP-01, SP-02 |
| R-02 | C-02 | Agents do not reliably send the placeholder header / path-prefixed URLs. | SP-02 |
| R-03 | C-06 | kagent trusted-proxy trusts unverified JWTs; anything bypassing the proxy can impersonate. | SP-05 |
| R-04 | C-16 | GitOps latency; the console shows no runtime status (A-28). | — |
| R-05 | C-04 | kagent API churn (alpha). | — |
| R-06 | C-03 | Prompt injection via webhook payloads or fetched content. | — |
| R-08 | C-15 | API Gateway timeouts break streaming / long sync calls on the external side. | SP-30; A-34 |
| R-09 | C-17 | Changed Secret values not picked up without restart. | SP-07 |
| R-10 | C-21 | Single-replica console (setup downtime only). | — |
| R-13 | C-14 | A malformed console object reaches git through a direct commit. | — |
| R-14 | C-07 | The Inbound Auth Proxy is on the path of every Endpoint call. | — |
| R-15 | C-13 | PushSecret write/delete semantics for a store outside Kubernetes unverified. | SP-15, SP-24 |
| R-17 | C-20 | A default-AgentTemplate change reaches every Worker once its manifests are regenerated. | Q-56 |
| R-19 | C-08 | kagent `returnImmediately` / request-form behaviour unknown. | SP-32 |
| R-21 | C-10 | `open` Endpoints on the external side invite abuse. | — |
| R-22 | C-11 | Side ingress / DNS mechanics unverified. | SP-29, SP-30 |
| R-23 | C-12 | Own harness image must be rebuilt for every kagent release. | SP-21 |
| R-24 | C-22 | The webhook body wrap cannot be generated in agentgateway as assumed. | SP-35 |
| R-25 | C-23 | Helm `models.providers` lists a model id or field value a provider rejects. | SP-37 |
| R-26 | C-24 | The `:path` transformation does not drop the query on the `a2a` backend. | SP-36 |
| R-27 | — | With one console namespace, the proxy's Secret read access covers every Secret in it. | D-Q-46 |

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
