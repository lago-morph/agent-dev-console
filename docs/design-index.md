# Agent Developer Console — Design documents

Index of the design documents (moved from `docs/README.md` on 2026-12-16; the documentation
overview is now [README.md](README.md)). Status: the build baseline of release 0.1. The MVP built
from them was accepted by the owner on 2026-12-16; the decisions since (`00` §23–§32) are written
into each document with dated change markers. The ADRs of `03` are still marked Proposed (bead
adc-75r, 2026-12-12).

Design documents for the Agent Developer Console: a **setup-only** web UI + API
for configuring AI agents (Workers, Models, Connections, Endpoints, GitRepositories, Prompts,
Credentials). The runtime is kagent on Kubernetes, the only runtime (`00` §32). Every call to a Worker goes through the
Inbound Auth Proxy (authentication only, built by this project) and agentgateway (path and query
processing, rewrite into a kagent A2A 1.0 request) to the kagent controller; agentgateway also
carries the Runtime Agents' egress through Connections. Inference goes directly from kagent to the
model provider.

## Index

| File | Description |
|---|---|
| [00-inputs.md](00-inputs.md) | Product-owner requirements and decisions, incl. §13–§22 (rounds 1–10); the authoritative source, never edited by design work. |
| [01-glossary.md](01-glossary.md) | Definitions only (`00` §18.11): canonical console terms and external terms. |
| [02-spec.md](02-spec.md) | Functional specification: use cases (UC), functional / non-functional / UI requirements (FR, NFR, UI), permission matrix, spec questions (Q). |
| [03-architecture-decisions.md](03-architecture-decisions.md) | ADR-001…ADR-012, ADR-014, ADR-015 (Proposed, with "Revised" notes per decision round); ADR-016 (console hides kagent) and ADR-017 (releases are beads epics), Accepted 2026-12-16. |
| [04-detailed-design.md](04-detailed-design.md) | Components, Go interfaces, REST API and error models (console API and proxy), consistency model, security, observability, Helm values schema, design questions (D-Q), risks (R), decisions waiting for spikes, assumptions (ASM). |
| [05-data-model.md](05-data-model.md) | Console object model stored as ConfigMaps: kinds, fields, credential slots, per-kind defaults and provider fields from Helm, invariants (DM-INV), GitOps layout and commit format, storage interfaces, DM-Q questions. |
| [06-runtime-mapping.md](06-runtime-mapping.md) | Generated kagent, agentgateway and ESO manifests: namespaces, names, egress routes, Model provider-field mapping, Endpoint ingress routes, proxy routing table, inbound rewrite and webhook policies; canonical GAP-01…GAP-40 and V-1…V-37, V-40…V-42 lists (V-38, V-39 unassigned). |
| [07-integration-tests.md](07-integration-tests.md) | Component integration test plan (IT-*), test tiers and install variants, golden fixtures, fault injection, spikes SP-01…SP-39 (SP-06, SP-37, SP-38 post-MVP since r9). |
| [08-acceptance-criteria.md](08-acceptance-criteria.md) | Full-system MVP acceptance criteria (AC-*), test environment and stubs, exit criteria. |
| [09-open-questions.md](09-open-questions.md) | Single register (rewritten round 7, updated r8, r9 and with the G1 spike results): open product-owner questions (A; 19 open since G1), spike register (B, incl. the 25 MVP spikes and the post-MVP ones), risks (C), items closed in r7. |
| [10-mvp-test-plan.md](10-mvp-test-plan.md) | MVP test plan (`00` §22): what is tested in the MVP, per epic, stages and budgets, MVP exit criteria (replace `08` §10); `07` and `08` are the catalogue it picks from. |
| [research/kagent.md](research/kagent.md) | Verified kagent behaviour (source of truth for kagent runtime facts, incl. the A2A 1.0 method names). |
| [research/kagent-harness.md](research/kagent-harness.md) | Verified behaviour of the default kagent harness (image contents, thinking/effort support). |
| [research/kagent-modelconfig.md](research/kagent-modelconfig.md) | Verified kagent ModelConfig fields per provider (source of the chart's shipped Model fields). |
| [research/agentgateway.md](research/agentgateway.md) | Verified agentgateway behaviour (source of truth for agentgateway runtime facts). |
| [roadmap.md](roadmap.md) | Releases and planned ideas, generated from the beads (`tools/roadmap.sh`). |

## Reading order

1. `00-inputs.md` (start with the newest section, §32, and read back to §19, then §13–§18), then `01-glossary.md`
2. `02-spec.md`
3. `03-architecture-decisions.md`
4. `05-data-model.md`, then `06-runtime-mapping.md` (with `research/`)
5. `04-detailed-design.md`
6. `07-integration-tests.md`, then `08-acceptance-criteria.md`
7. `09-open-questions.md` — what still needs a decision or a spike

Product owners can read `00` §32 back to §19, `02` §1 and §3, and `09` group A only.

## Precedence rules (when documents disagree)

1. `00-inputs.md` beats everything; within it, later sections supersede earlier ones (§32 > §31 > … > §22 > §21 > §20 > §19, incl.
   §19.5 and §19.6, > §18 > … > §13 > §1–§12). `research/` beats any other document on kagent /
   agentgateway runtime behaviour.
2. `02-spec.md` and `01-glossary.md`.
3. `03-architecture-decisions.md`.
4. `04`, `05`, `06`, each for the areas it owns (`05`: console object model; `06`: generated
   runtime objects and the canonical GAP / V lists; `04`: components, interfaces, REST API, Helm
   values schema).
5. `10` on what is tested for the MVP; `07` and `08` as the catalogue.

Where documents disagree and `00` does not settle it, the disagreement is an open question in
`09` group A; no document decides it.

## After round 10 (2026-12-14 to 2026-12-16, `00` §23–§31; release 0.1)

* **§23–§26 (2026-12-14):** admin role from a list of subjects (and an optional group) after
  SP-40; runtime scope and the agents' clone root; egress isolation by per-Connection hostnames
  (review A6); owner reviews A, B and C, and the provisional choices accepted without review.
* **§27–§29 (2026-12-15):** console UI changes (Add pickers on the Worker form, Connection
  description as agent instructions, Copy buttons, Generate confirmation, no Admin connect on
  Workers); the admin "Act as user" switch (FR-241, UI-55); the Worker session viewer (FR-242,
  FR-243, UI-56).
* **§30 (2026-12-16):** Credentials are adminConnect by default (FR-011).
* **§31 (2026-12-15/16):** each Connection origin has its own optional credential; this
  replaces "one credential per Connection" of round 8 (stored shape
  `spec.egress.origins[].credential`).
* The MVP was accepted on 2026-12-16 (`install/acceptance-report.md`); release 0.1 is the MVP
  plus §31 (epic adc-0ob).

## Release 0.2 (from 2026-12-16, `00` §32–)

* **§32 (2026-12-16):** kagent is the only runtime; the multi-runtime claims are withdrawn
  (`01` "Runtime neutrality", `02` G-7, the §1.4 non-goal, NFR-012, `06` §11) and NFR-011 and
  ADR-002 are reworded. NFR-010 was answered in §34.
* **§34 (2026-12-16):** the console hides kagent (console objects and the UI expose no kagent
  objects; a kagent Agent is a Worker in the UI; kagent's terms session and task are adopted;
  kagent-specific code confined to the reconciler): `02` NFR-010, NFR-011, `05` I-6, `07`
  IT-API-08, IT-UI-15, `08` AC-NEUT-02, AC-NEUT-03 restated. No published images (build files
  provided); API login undecided (adc-bqu.3); platform scripts are a worked example; credential
  destinations stay editable, documented for admins; the proxy's pull-request file lookup with
  the GitRepository credential accepted (`install/integration/README.md` §7,
  `install/README.md` §2, `charts/adc/values.yaml`).

## G1 spike results (2026-12-12)

* **Spikes reported:** SP-01, SP-02, SP-03, SP-05, SP-07 (kagent and agentgateway parts; the
  proxy part is still open), SP-13 (egress side), SP-15, SP-16, SP-19, SP-24, SP-27, SP-29,
  SP-30, SP-32, SP-35, SP-36, SP-39 (`test/spikes/<sp-id>/RESULTS.md`). Results are written into
  `02`–`09`; new `06` V-37, V-40…V-42.
* **Open owner questions:** `09` group A now holds 19 (A-49…A-62, Q-60…Q-64); `02` Q-65…Q-73
  are the `02` rows of A-54…A-62. Nothing is decided by the design documents.
* **Inventories (consistency pass):** `07` §0 Blocked 44 → 15, On hold 0 → 10 (parts waiting
  for `09` §A owner decisions); `08` §5.0 Pending spike 23 → 1 (AC-PROMPT-04), and AC-PERM-24,
  AC-CRED-07, -08 wait for owner decisions `09` A-59…A-61. ID totals unchanged.
* **G1 runtime objects and identity (2026-12-14, adc-az3):** SP-12, SP-17, SP-18, SP-34 and the
  new SP-40 are written into `02`, `04`, `06`–`10`; the owner's admin-role decision is `00`
  §23. `09` group A now holds 28 open questions (A-63…A-71 added). `07` §0 Blocked 15 → 13,
  On hold 10 → 13; `08` §5.0 Pending spike 1 → 0, pending owner decision 3 → 5.

## Round 9 (2026-12-12, `00` §21, MVP deployment, providers and spikes)

* **MVP deployment (§21.1, §21.3–§21.6).** The MVP runs on a local kind cluster behind a
  Cloudflare tunnel; the AWS profile (API Gateway → agentgateway on EC2) is post-MVP.
  external-dns publishes external hostnames into the Cloudflare zone (CNAME to the tunnel);
  BIND9, a second external-dns (RFC 2136), CoreDNS forwarding and MetalLB serve the internal
  zone; cert-manager provides a wildcard Let's Encrypt certificate (DNS-01) and a private CA for
  test origins; the dev cluster is `agent-dev-console-dev` (Calico, Vault with Cloudflare OIDC
  login). All are platform prerequisites (ADR-015; `04` ASM-18–ASM-23; `06` V-35, V-36).
* **Secrets (§21.2).** ESO is the console's only interface to the secret provider (Vault in
  the kind cluster for the MVP); one PushSecret and one store entry per Credential with
  `deletionPolicy: Delete` (`02` FR-240; ADR-005 amended; `07` T3 variant V).
* **Post-MVP (§21.7–§21.9).** Bedrock and OpenAI (Codex) Models — the MVP supports Anthropic
  only (`08` priority **Post-MVP**, AC-MODEL-19) — and AWS SigV4-signed Connections.
* **Spikes (§21.10, §21.11).** 25 spikes for the MVP: the 28 of `09` group B minus SP-06, SP-37,
  SP-38 (deferred); SP-24 runs against Vault, SP-29 / SP-30 on the dev cluster, SP-34 checks
  Anthropic fields only; the wildcard certificate (V-35) is an MVP setup task without an SP
  number. Applied to `01`–`09` on 2026-12-12 (new FR-240; ADR-015; ASM-18–ASM-23; V-35, V-36;
  inventories recounted: `07` §0 807 IDs / 434 active / 5 post-MVP, `08` §5.0 199 active =
  184 MVP-must + 14 MVP-should + 1 Post-MVP).

## Round 8 (2026-12-11/12, `00` §20, prototype review)

* **Prototype review decisions (§20).** §20.1–§20.20 are items 1–20 of
  `prototype/devconsole/spec-changes.md`; §20.21 is its storage-shape section. Admin relate
  moves from objects to individual references; an object with any relationship cannot be
  deleted; all egress is HTTPS; Connection rules are optional prefix + methods with one
  credential per Connection; a GitRepository has one remote, a credential scheme and a
  values-file clone root; form-input, Prompt, Endpoint, Model and dark-mode details. Applied
  to `01`–`09` on 2026-12-12 (new FR-193–195, FR-200, FR-205–206, FR-213–217, FR-226;
  UI-36–37, UI-40, UI-43, UI-50–54; ADR-012, ADR-014; DM-INV-45; Q-59 / SP-39).

## Round 7 (2026-12-11, `00` §19)

* **Git-only console (§19.5).** The console reads and writes only the GitOps repo (console objects
  and generated runtime manifests); it monitors no sync, cluster or runtime status. Edit conflicts
  are git branch-and-merge conflicts (A-31). One runtime namespace (Helm value) and one console
  namespace for everything else.
* **Credential union (§19.2).** Wherever a credential is needed: a console Credential or a
  Kubernetes Secret name + key.
* **Helm-defined provider fields (§19.4).** Anthropic, Bedrock and OpenAI Models expose the
  kagent ModelConfig fields defined per provider in the Helm chart.
* **Spike register in `09` (§19.1).** Unrequested features are removed; unknowns are spikes in
  `09` group B, each listing the questions and decisions that wait for it.
* **Third answer set (§19.6).** Objects in use cannot be deleted; objects have a stable hidden id
  and can be renamed; Standard Webhooks v1 signatures; most specific egress rule wins; no Endpoint
  payload limits; the console namespace is the Helm release namespace. Remaining gaps are closed
  with design defaults marked "Design default (r7, not a product-owner decision)".
* **GitHub webhook signatures (§19.7).** `webhook` Endpoints also accept GitHub's
  `X-Hub-Signature-256`, verified with the same credential (Q-58 closed); `09` group A is empty (at r7; 19 open questions since the G1 spike results, below).

Earlier rounds (r1–r6) are summarised in `00` §13–§18 and in the "Revised" notes of each document.
