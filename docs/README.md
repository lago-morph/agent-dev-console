# Agent Developer Console — Documentation

Status: **Draft — proposed, pending product-owner review.**

Design documents for the Agent Developer Console: a runtime-neutral, **setup-only** web UI + API
for configuring AI agents (Workers, Models, Connections, Endpoints, GitRepositories, Prompts,
Credentials). The MVP runtime is kagent on Kubernetes, with agentgateway for egress and inbound
routing and an Inbound Auth Proxy built by this project in front of every Endpoint.

## Index

| File | Description |
|---|---|
| [00-inputs.md](00-inputs.md) | Product-owner requirements and decisions, incl. §13–§17 "Decisions of 2026-12-10" (rounds 1–5); the authoritative source, never edited by design work. |
| [01-glossary.md](01-glossary.md) | Canonical console terms, reserved runtime terms. |
| [02-spec.md](02-spec.md) | Functional specification: use cases (UC), functional / non-functional / UI requirements (FR, NFR, UI), permission matrix, spec questions (Q). |
| [03-architecture-decisions.md](03-architecture-decisions.md) | ADR-001…ADR-010 (all Proposed, with "Revised" notes after verification and after each decision round). |
| [04-detailed-design.md](04-detailed-design.md) | Components C1…C18 (incl. Inbound Auth Proxy C17, Endpoint URL Resolver C18), Go interfaces, REST API and error models (console API and proxy), consistency model, security, observability, Helm values schema, design questions (D-Q), risks (R), assumptions (ASM). |
| [05-data-model.md](05-data-model.md) | Console object model stored as ConfigMaps (`console.adc.dev` envelope): kinds incl. Endpoint, fields, invariants (DM-INV), status, admission policies, GitOps layout and commit format, storage interfaces, DM-Q questions. |
| [06-runtime-mapping.md](06-runtime-mapping.md) | Generated kagent, agentgateway and ESO objects: namespaces, names, headers, egress routes, Endpoint ingress routes, proxy routing table, inbound routes, status back-mapping; canonical GAP-01…GAP-36 and V-1…V-29 lists. |
| [07-integration-tests.md](07-integration-tests.md) | Component integration test plan (IT-*), test tiers and install variants, golden fixtures, fault injection, spikes SP-01…SP-33. |
| [08-acceptance-criteria.md](08-acceptance-criteria.md) | Full-system MVP acceptance criteria (AC-*), test environment and stubs, exit criteria. |
| [09-open-questions.md](09-open-questions.md) | Consolidated register: items resolved in rounds r2–r5 and the final pass, product-owner decisions (A, incl. text changes needed in `01`/`02`), spikes/verifications (B), risks (C). |
| [research/kagent.md](research/kagent.md) | Verified kagent behaviour (source of truth for kagent runtime facts). |
| [research/kagent-harness.md](research/kagent-harness.md) | Verified behaviour of the default kagent harness (image contents, thinking/effort support). |
| [research/agentgateway.md](research/agentgateway.md) | Verified agentgateway behaviour (source of truth for agentgateway runtime facts). |

## Reading order

1. `00-inputs.md` (start with §13–§17), then `01-glossary.md`
2. `02-spec.md`
3. `03-architecture-decisions.md`
4. `05-data-model.md`, then `06-runtime-mapping.md` (with `research/`)
5. `04-detailed-design.md`
6. `07-integration-tests.md`, then `08-acceptance-criteria.md`
7. `09-open-questions.md` — what still needs a decision

Product owners can read `00` §13–§17, `02` §1 and §3, and `09` group A only.

## Precedence rules (when documents disagree)

1. `00-inputs.md` beats everything; within it, later sections supersede earlier ones (§17 > §16 >
   §15 > §14 > §13 > §1–§12). `research/` beats any other document on kagent/agentgateway runtime
   behaviour.
2. `02` wins on functional behaviour, except where it explicitly defers to architecture
   (e.g. FR-136/Q-15: git holds console objects only, ADR-001).
3. `05` wins on the console object model: fields, names, invariants, admission policies and
   GitOps layout.
4. `06` wins on the generated runtime objects and on the Helm keys it introduced for them:
   namespaces, object names, header names, egress URL scheme, ConfigMap keys, gateway-token
   storage, Prompt include limits, proxy routing-table format. GAP-xx and V-n IDs exist only in
   `06`.
5. `03` ADRs follow verified facts and the documents above; they stay "Proposed".
6. `04` owns components, Go interfaces, REST API, error models (console API and proxy), the Helm
   values schema and the consistency model, but adopts the names of `05` and `06` (e.g. Helm
   `inbound.<side>.baseUrl`; exception: a stale version returns 409, per `02`).
7. `07` and `08` test the resolved behaviour above; spikes reference canonical GAP/V IDs.

Where a fix would need a change to `00`, `01` or `02` (under separate product-owner review), the
other documents follow the proposed default and the change is listed in `09` A-10.

No product decision is taken in these documents: every default marked **(proposed)** stays open
until the product owner confirms it (`09-open-questions.md`, group A).

## What changed (2026-12-10, rounds r2–r5)

* **Endpoint (r2, `00` §14.1).** New console kind for **inbound** calls; Connection is outbound
  only. Types `open`, `webhook` (HMAC), `bearer-token`; flags `internal` / `external` (neither =
  disabled); Workers subscribe to 0..n Endpoints. URL
  `<base-url>/<endpoint-name>/<worker-name>-<model-name>`; per-side ingress route and DNS from
  Helm `inbound.<side>.*`. Webhook IDs and webhooks on Connections are withdrawn.
* **No catalog, thin GitRepository, single harness (r2, `00` §14.2–§14.5).** Connection templates
  withdrawn (the §9 table is a to-do list); GitRepository only adds clone instructions (no access
  modes, no branch convention); one harness for all Workers set in Helm (no override); the
  Inbound Auth Proxy is built by this project.
* **No fan-out; modes per type; pass-through (r3, `00` §15).** A path names exactly one Endpoint
  and one Runtime Agent; non-subscribed → 404. `open`/`bearer-token` serve async, sync and
  sync-streaming, `webhook` async only. Path segments after the Runtime Agent id and the query
  string pass verbatim (kagent itself serves only the bare URL and the agent card, `06` GAP-34).
  Model effort is a dropdown with only `default` (the per-Model LLM route and the Helm reasoning
  flag are withdrawn; further values need an upstream kagent PR). Own harness image with `curl`,
  `jq`.
* **Free-form Model names; no Worker mode (r4, `00` §16).** e.g. Worker `review` + Models `alpha`,
  `beta` → `review-alpha`, `review-beta`.
* **Per-request mode (r5, `00` §17).** The A2A request form selects the mode (A2A 1.0
  `SendMessage`, `SendMessage` with `returnImmediately`, `SendStreamingMessage`); a mode the type
  does not serve → `400 modeNotAllowedForEndpointType`.
* **Final consistency pass.** Proposed by design: authentication before the subscription check
  (`401`), pass-through observed at agentgateway's A2A backend in acceptance tests (install
  variant R), Helm key `inbound.<side>.baseUrl` everywhere, `IngressReady=Unknown,
  ExternallyManaged` for sides without chart-managed ingress, LLM-route wording removed;
  cross-references checked (no dangling IDs); `09` rewritten as a fresh register.
