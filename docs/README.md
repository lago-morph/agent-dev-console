# Agent Developer Console — Documentation

Status: **Draft — proposed, pending product-owner review.**

Design documents for the Agent Developer Console: a runtime-neutral, **setup-only** web UI + API
for configuring AI agents (Workers, Models, Connections, Endpoints, GitRepositories, Prompts,
Credentials). The MVP runtime is kagent on Kubernetes. Every call to a Worker goes through the
Inbound Auth Proxy (authentication only, built by this project) and agentgateway (path and query
processing, rewrite into a kagent A2A 1.0 request) to the kagent controller; agentgateway also
carries the Runtime Agents' egress through Connections. Inference goes directly from kagent to the
model provider.

## Index

| File | Description |
|---|---|
| [00-inputs.md](00-inputs.md) | Product-owner requirements and decisions, incl. §13–§18 "Decisions of 2026-12-10" (rounds 1–6); the authoritative source, never edited by design work. |
| [01-glossary.md](01-glossary.md) | Definitions only (`00` §18.11): canonical console terms and external terms. |
| [02-spec.md](02-spec.md) | Functional specification: use cases (UC), functional / non-functional / UI requirements (FR, NFR, UI), permission matrix, spec questions (Q). |
| [03-architecture-decisions.md](03-architecture-decisions.md) | ADR-001…ADR-011 (all Proposed, with "Revised" notes per verification and decision round; ADR-011 per-kind defaults is new in r6). |
| [04-detailed-design.md](04-detailed-design.md) | Components C1…C18 (incl. Inbound Auth Proxy C17, Endpoint URL Resolver C18), Go interfaces (incl. InboundPolicyGenerator and ModelCatalog, new r6), REST API and error models (console API and proxy), consistency model, security, observability, Helm values schema, design questions (D-Q), risks (R), assumptions (ASM). |
| [05-data-model.md](05-data-model.md) | Console object model stored as ConfigMaps (`console.adc.dev` envelope): kinds incl. Endpoint, fields, per-kind defaults and model list from Helm, invariants (DM-INV), status, admission policies, GitOps layout and commit format, storage interfaces, DM-Q questions. |
| [06-runtime-mapping.md](06-runtime-mapping.md) | Generated kagent, agentgateway and ESO objects: namespaces, names, headers, egress routes, effort mapping per provider, Endpoint ingress routes, proxy routing table, inbound rewrite and webhook policies, status back-mapping; canonical GAP-01…GAP-38 and V-1…V-32 lists. |
| [07-integration-tests.md](07-integration-tests.md) | Component integration test plan (IT-*), test tiers and install variants, golden fixtures, fault injection, spikes SP-01…SP-37. |
| [08-acceptance-criteria.md](08-acceptance-criteria.md) | Full-system MVP acceptance criteria (AC-*), test environment and stubs, exit criteria. |
| [09-open-questions.md](09-open-questions.md) | Consolidated register: what round 6 resolved or accepted, product-owner decisions (A), spikes/verifications (B), risks (C). |
| [research/kagent.md](research/kagent.md) | Verified kagent behaviour (source of truth for kagent runtime facts, incl. the A2A 1.0 method names). |
| [research/kagent-harness.md](research/kagent-harness.md) | Verified behaviour of the default kagent harness (image contents, thinking/effort support). |
| [research/agentgateway.md](research/agentgateway.md) | Verified agentgateway behaviour (source of truth for agentgateway runtime facts). |

## Reading order

1. `00-inputs.md` (start with §18, then §13–§17), then `01-glossary.md`
2. `02-spec.md`
3. `03-architecture-decisions.md`
4. `05-data-model.md`, then `06-runtime-mapping.md` (with `research/`)
5. `04-detailed-design.md`
6. `07-integration-tests.md`, then `08-acceptance-criteria.md`
7. `09-open-questions.md` — what still needs a decision

Product owners can read `00` §18, `02` §1 and §3, and `09` (the "Resolved / accepted in round 6"
section and group A) only.

## Precedence rules (when documents disagree)

1. `00-inputs.md` beats everything; within it, later sections supersede earlier ones (§18 > §17 >
   §16 > §15 > §14 > §13 > §1–§12). `research/` beats any other document on kagent/agentgateway
   runtime behaviour.
2. `02` wins on functional behaviour, except where it explicitly defers to architecture
   (e.g. FR-136/Q-15: git holds console objects only, ADR-001).
3. `05` wins on the console object model: fields, names, invariants, admission policies and
   GitOps layout.
4. `06` wins on the generated runtime objects and on the Helm keys it introduced for them:
   namespaces, object names, header names, egress URL scheme, ConfigMap keys, gateway-token
   storage, Prompt include limits, proxy routing-table format, inbound rewrite and webhook
   policies, effort mapping per provider. GAP-xx and V-n IDs exist only in `06`.
5. `03` ADRs follow verified facts and the documents above; they stay "Proposed".
6. `04` owns components, Go interfaces, REST API, error models (console API and proxy), the Helm
   values schema and the consistency model, but adopts the names of `05` and `06` (e.g. Helm
   `inbound.<side>.baseUrl`, `models.available[]`, `defaults.<kind>`; exception: a stale version
   returns 409, per `02`).
7. `07` and `08` test the resolved behaviour above; spikes reference canonical GAP/V IDs.

So: `00` > `02` > `05` > `06` > `03`, with `04` owning its listed areas under `05`/`06` names and
`research/` deciding runtime facts.

No product decision is taken in these documents: every default marked **(proposed)** stays open
until the product owner confirms it (`09-open-questions.md`, group A). `00` §18.10 accepted the
proposed defaults A-01…A-13; the defaults A-15…A-32, which `02`–`08` already mark as "accepted
r6", await confirmation as `09` A-47.

## What changed in round 6 (`00` §18, 2026-12-10)

* **Effort list from Helm (§18.1).** `models.available[]` lists the models and, per model, the
  effort choices; the Model form's effort dropdown shows the choices of the selected model.
  Choices reflect kagent ModelConfig support per provider — today only OpenAI
  (`reasoningEffort`); Claude models offer `default` until kagent supports Claude effort upstream
  (`06` GAP-01, GAP-37). The r3 "`default` only" rule is superseded.
* **No inference through agentgateway (§18.2).** The per-Model LLM route is withdrawn, also as a
  future option.
* **Inbound path (§18.3).** Caller → Inbound Auth Proxy (authentication only: Endpoint/side,
  1 MiB limit, authentication by type, subscription check, header stripping) → agentgateway
  (modes and methods per Endpoint type, webhook → A2A 1.0 `SendMessage` conversion and `202`,
  rewrite to the kagent A2A `POST`; Endpoint removed) → kagent controller. Path remainder and
  query go verbatim to agentgateway, never to kagent. Two proxies (internal / external)
  configurable; one deployed in the MVP. Non-POST on `webhook` Endpoints → `405`
  (`06` I-06-29, proposed).
* **Webhooks input-only (§18.4); shared Endpoint identity accepted (§18.5).**
* **Per-kind defaults in Helm (§18.6).** `defaults.<kind>` incl. permission flags; admin-only
  creation follows the configured default; Endpoint has no special case (ADR-011).
* **No inline Credential creation (§18.7); limits (§18.8):** Prompt 64 KiB, inbound payload
  1 MiB.
* **A2A 1.0 only (§18.9):** `SendMessage`, `SendStreamingMessage`, `GetTask`, `CancelTask`,
  `configuration.returnImmediately`, push-notification config methods, header `A2A-Version: 1.0`.
* **A-01…A-13 accepted (§18.10)**, with A-01, A-02, A-09 and A-11 (a) changed by §18 (`09`).
* **Glossary definitions only (§18.11).**
* **Consistency pass.** Issues closed where other documents had already aligned (`04` I-29,
  I-31, I-32; `05` I-8; I-06-24, I-06-25; `07` I-56, I-57, I-63); A2A 1.0 and old-term sweeps;
  0 dangling cross-references; `09` rewritten for the current state. New product-owner questions:
  agent card through Endpoints (`02` Q-44), webhook accept timeout / dedupe vs a proxy fallback
  (`02` Q-45, `04` D-Q-39), Helm model-list changes (Q-42), A2A bodies on webhook Endpoints
  (I-06-27), manifests without flags (DM-Q-23), Bedrock effort (GAP-37).

Earlier rounds (r1–r5: setup-only console, ConfigMap storage, Endpoint kind, no Connection
template catalog, thin GitRepository, single harness with this project's image, no fan-out,
free-form Model names, per-request modes) are summarised in `00` §13–§17 and in the "Revised"
notes of each document.
