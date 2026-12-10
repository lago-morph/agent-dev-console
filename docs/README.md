# Agent Developer Console — Documentation

Status: **Draft — proposed, pending product-owner review.**

Design documents for the Agent Developer Console: a runtime-neutral, setup-only web UI + API for
configuring AI agents (Workers, Models, Connections, GitRepositories, Prompts, Credentials). The
MVP runtime is kagent on Kubernetes, with agentgateway for egress and inbound routing.

## Index

| File | Description |
|---|---|
| [00-inputs.md](00-inputs.md) | Product-owner requirements and decisions (incl. §13 "Decisions of 2026-12-10"); the authoritative source, never edited by design work. |
| [01-glossary.md](01-glossary.md) | Canonical console terms, reserved runtime terms, historical name mapping. |
| [02-spec.md](02-spec.md) | Functional specification: use cases (UC), functional / non-functional / UI requirements (FR, NFR, UI), permission matrix, spec questions (Q). |
| [03-architecture-decisions.md](03-architecture-decisions.md) | ADR-001…ADR-010 (all Proposed, with "Revised:" notes after verification). |
| [04-detailed-design.md](04-detailed-design.md) | Components C1…C18 (incl. Inbound Auth Proxy C17, Endpoint URL Resolver C18), Go interfaces, REST API and error models, consistency model, security, observability, Helm values, design questions (D-Q), risks (R), assumptions (ASM). |
| [05-data-model.md](05-data-model.md) | Console object model stored as ConfigMaps (`console.adc.dev` envelope): fields, invariants (DM-INV), status, admission policies, GitOps layout and commit format, storage interfaces, DM-Q questions. |
| [06-runtime-mapping.md](06-runtime-mapping.md) | Generated kagent, agentgateway and ESO objects: namespaces, names, headers, egress/LLM/inbound routes, ConfigMap keys; canonical GAP-xx and V-n lists. |
| [07-integration-tests.md](07-integration-tests.md) | Component integration test plan (IT-*), test tiers, golden fixtures, fault injection, spikes SP-01…SP-28. |
| [08-acceptance-criteria.md](08-acceptance-criteria.md) | Full-system MVP acceptance criteria (AC-*), test environment and stubs, exit criteria. |
| [09-open-questions.md](09-open-questions.md) | Consolidated register: items resolved on 2026-12-10, product-owner decisions (A), spikes/verifications (B), risks (C). |
| [research/kagent.md](research/kagent.md) | Verified kagent behaviour (source of truth for kagent runtime facts). |
| [research/agentgateway.md](research/agentgateway.md) | Verified agentgateway behaviour (source of truth for agentgateway runtime facts). |

## Reading order

1. `00-inputs.md` (start with §13), then `01-glossary.md`
2. `02-spec.md`
3. `03-architecture-decisions.md`
4. `05-data-model.md`, then `06-runtime-mapping.md` (with `research/`)
5. `04-detailed-design.md`
6. `07-integration-tests.md`, then `08-acceptance-criteria.md`
7. `09-open-questions.md` — what still needs a decision

Product owners can read `00` §13, `02` §1 and §3, and `09` group A only.

## Precedence rules (when documents disagree)

1. `00-inputs.md` beats everything; within it, §13 (2026-12-10) supersedes earlier sections.
   `research/` beats any other document on kagent/agentgateway runtime behaviour.
2. `02` wins on functional behaviour, except where it explicitly defers to architecture
   (e.g. FR-136/Q-15: git holds console objects only, ADR-001).
3. `05` wins on console object fields, names, invariants, admission policies and GitOps layout.
4. `06` wins on generated runtime objects: namespaces, object names, header names, egress URL
   scheme, ConfigMap keys, gateway-token storage, Prompt include limits. GAP-xx and V-n IDs exist
   only in `06`.
5. `04` wins on components, Go interfaces, REST API, error models (console API and proxy), Helm
   values schema and consistency model (exception: a stale version returns 409, per `02`).
6. `03` ADRs follow verified facts; they stay "Proposed" with "Revised:" notes.
7. `07` and `08` test the resolved behaviour above; spikes reference canonical GAP/V IDs.

No product decision is taken in these documents: every default marked **(proposed)** stays open
until the product owner confirms it (`09-open-questions.md`, group A).

## What changed 2026-12-10

The product owner's decisions (`00` §13) were applied to all documents:

* **Setup only.** The console no longer invokes agents or keeps invocation history; agent calls and
  webhooks go through a new **Inbound Auth Proxy** (C17) → agentgateway → kagent. Invocation FRs,
  endpoints and test suites are withdrawn; agent endpoint URLs `<base-url>/<worker>-<model>` are
  displayed (C18; internal base URL required, external optional).
* **Storage.** Console objects are **ConfigMaps** (kind in an annotation) in a GitOps repo synced by
  ArgoCD, behind a modular storage interface (CRDs, kro, Crossplane later); status in `adc-status`.
* **Permissions.** Associations are "contains" relations: the containing object's adminRelate
  governs its lists (incl. adding/removing/moving inline prompt items; inline text content follows
  adminEdit).
* **Runtime.** Default multi-provider kagent harness (admin-only override); reasoning effort via
  adaptive thinking + `output_config.effort` on a per-Model agentgateway LLM route (behind a Helm
  flag until verified); MCP tools/Skills only as read-only presets of the default AgentTemplate;
  `curl`/`git` assumed in the harness image with fallbacks.
* **Credentials.** The **CredentialStore** (formerly "SecretWriter") reads and writes values,
  including existing provider entries, via ESO PushSecret/ExternalSecret; overwriting an existing
  entry needs explicit confirmation (UI-20).
* **Branch rules / webhooks.** No console enforcement of branch names (admin reminder only);
  webhook 404-vs-401 accepted.
* **Final pass.** Cross-references checked across all documents (no dangling IDs); remaining
  document issues closed; `09` rewritten as a fresh register.
