# Agent Developer Console — Documentation

Status: **Draft — proposed, pending product-owner review.**

## Index

| File | Description |
|---|---|
| [00-inputs.md](00-inputs.md) | Product-owner requirements and decisions; the authoritative source (not edited by design work). |
| [01-glossary.md](01-glossary.md) | Canonical terms, the reserved runtime terms, and the historical name table. |
| [02-spec.md](02-spec.md) | Functional specification: use cases, functional/non-functional requirements, permission model, spec questions (Q-n). |
| [03-architecture-decisions.md](03-architecture-decisions.md) | ADR-001…ADR-010 (all Proposed, with "Revised:" notes after verification). |
| [04-detailed-design.md](04-detailed-design.md) | Components C1…C16, Go interfaces, REST API, error model, consistency model, Helm values, design questions (D-Q), risks (R-n), assumptions (ASM-n). |
| [05-data-model.md](05-data-model.md) | Console CRDs (`console.adc.dev/v1alpha1`): fields, invariants (DM-INV), lifecycle, GitOps layout, DM-Q questions. |
| [06-runtime-mapping.md](06-runtime-mapping.md) | Generated kagent, agentgateway and ESO objects: namespaces, names, headers, egress URL scheme, ConfigMap keys; canonical GAP-xx and V-n lists. |
| [07-integration-tests.md](07-integration-tests.md) | Component integration test plan (IT-*), test tiers, spikes SP-01…SP-21. |
| [08-acceptance-criteria.md](08-acceptance-criteria.md) | Full-system MVP acceptance criteria (AC-*) and exit criteria. |
| [09-open-questions.md](09-open-questions.md) | Consolidated register: product decisions, spikes/verifications, risks. |
| [research/kagent.md](research/kagent.md) | Verified kagent behaviour (source of truth for kagent runtime facts). |
| [research/agentgateway.md](research/agentgateway.md) | Verified agentgateway behaviour (source of truth for agentgateway runtime facts). |

## Reading order

1. `00-inputs.md`, then `01-glossary.md`
2. `02-spec.md`
3. `03-architecture-decisions.md`
4. `05-data-model.md`, then `06-runtime-mapping.md` (read with `research/`)
5. `04-detailed-design.md`
6. `07-integration-tests.md`, then `08-acceptance-criteria.md`
7. `09-open-questions.md`

## Precedence rules (when documents disagree)

1. `00-inputs.md` beats everything; `research/` beats any other document on kagent/agentgateway
   runtime behaviour.
2. `02` wins on functional behaviour, except where it explicitly defers to architecture
   (e.g. FR-136/Q-15 is decided by ADR-001: git holds console kinds only).
3. `05` wins on CRD fields, names, invariants and GitOps layout.
4. `06` wins on generated runtime objects: namespaces, object names, header names, egress URL
   scheme, ConfigMap keys, gateway-token storage, Prompt include limits. GAP-xx IDs exist only in `06`.
5. `04` wins on components, Go interfaces, REST API, error model, Helm values schema and
   consistency model (exception: a stale version returns 409, per `02`).
6. `03` ADRs follow verified facts; they stay "Proposed" with "Revised:" notes.
7. `07` and `08` test the resolved behaviour above; `07` spikes reference canonical GAP/V IDs.

No product decision is taken in these documents: every default marked **(proposed)** remains open
until confirmed by the product owner (see `09-open-questions.md`, group A).
