# ADR: Console hides kagent; kagent-specific code is confined to the reconciler

- **ID**: ADR-475283c46e
- **Status**: Draft (not yet adopted to docs/adr/)
- **Date**: 2026-12-16
- **Source retrospective**: ../2026-12-16-247.md
- **PRs covered**: #234, #236, #237, #238 (and the open bead adc-eye.19)

## Context

Until 2026-12-16 the design required runtime neutrality: the console API, UI and stored objects
had to contain no runtime-specific names (NFR-010, AC-NEUT-02/03) so another agent runtime
could be added. On 2026-12-16 the owner dropped that pretence: kagent is the only runtime for
the foreseeable future (docs/00 §32, PR #234). Research on adc-dqr.6 then asked whether the API
and UI may now name kagent objects directly, and found that the package called the "kagent
adapter" (`pkg/runtime/kagent`) also generates the secret-store objects (ESO), the Gateway API
side routes with their hostnames, and the inbound agentgateway objects — far more than the runtime.

The owner answered with the product's prime goal: expose only the absolutely necessary
abstractions to developers and hide kagent's complexity. Developers do not care about Agents,
Harnesses, AgentTemplates, ModelConfigs or EgressPolicies; those suit kagent experts. kagent also
changes extremely fast, so code that depends on its exact objects must stay small. The owner drew
the analogy to kagent itself, which hides agent-substrate (a kagent session maps to a substrate
Actor) from its users.

## Decision

Console objects, the API and the UI expose only console abstractions (a kagent Agent is a
Worker; only kagent's session and task terms are adopted), and code that depends on kagent's
exact objects and interfaces lives only in the component that reconciles console objects with
runtime objects, never in the secret-store, ingress or DNS points.

- Kept: Worker, Model, Connection, GitRepository, Endpoint, Credential, Prompt, Runtime Agent.
- Adopted from kagent: "session" and "task" (the console has no abstraction for them).
- Secret store, ingress and DNS follow the docs/04 §4.4 "Backend contract points" shape (one
  package per point, wired in `cmd/adc-console/compose.go`) and move out of `pkg/runtime/kagent`
  (bead adc-eye.19; package layout still to be agreed with the owner).
- Production platform pieces (kagent, agentgateway, ArgoCD, ESO, ingress, DNS) are supplied by
  the platform, never built or bundled by the console.

## Alternatives considered

- **Keep full runtime neutrality (option a on adc-dqr.6)** — rejected: it forces a made-up
  neutral equivalent before any feature touching sessions or kagent details, for a second
  runtime nobody plans.
- **Let the API/UI name kagent objects where convenient, rename console objects to kagent
  terms (option c)** — rejected: a breaking change of the API and the GitOps repo with no user
  benefit, and it exposes exactly the complexity the console exists to hide.
- **Leave secret store, ingress and DNS inside the kagent adapter** — rejected by the owner:
  a component called an adapter must not own other backends; it also couples fast-changing
  kagent code to stable infrastructure code.

## Consequences

- Easier: features can use kagent's session/task vocabulary without inventing abstractions;
  kagent upgrades touch one small area; backend points can be documented and swapped alone.
- Harder: every new kagent capability needs a deliberate console-side abstraction (or a
  decision that none is needed); the adc-eye.19 refactor must keep generated manifests
  byte-identical.
- NFR-010, AC-NEUT-02/03, IT-API-08, IT-UI-15 and docs/05 I-6 must be restated (bead adc-eye.18).

## References

- [`../2026-12-16-247.md`](../2026-12-16-247.md) — the source retrospective.
- docs/00-inputs.md §32 (kagent only, supplied by the platform), docs/04 §4.4 (Backend contract points).
- Beads: adc-dqr.6 (owner answer to Q1), adc-eye.18, adc-eye.19.
- PRs: #234, #236, #237, #238.
