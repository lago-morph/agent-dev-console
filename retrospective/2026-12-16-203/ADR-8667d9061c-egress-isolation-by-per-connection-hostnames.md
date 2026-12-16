# ADR: Egress isolation by per-Connection gateway hostnames granted through kagent EgressPolicy

- **ID**: ADR-8667d9061c
- **Status**: Draft (not yet adopted to docs/adr/)
- **Date**: 2026-12-16
- **Source retrospective**: ../2026-12-16-203.md
- **PRs covered**: #142, #146, #156, #162, #163

## Context

The owner's inputs (`docs/00-inputs.md` §1) put an agentgateway instance next to kagent for the
egress features kagent's EgressPolicy lacks: path-level filtering, several Connections to one
origin with different credentials, and credential injection. The design (docs/04 D-Q-02) then
chose one gateway hostname for all Connections, with a path prefix per Connection
(`/c/<connection>/<origin>/`). With one hostname, kagent's default-deny EgressPolicy could no
longer tell Connections apart, so the design added requirement FR-106 ("each Runtime Agent only
the Connections of its Worker") and enforced it with per-agent gateway keys: one
`adc-gwkeys-<c>` Secret per Connection, an `apiKeyAuthentication` access policy per route, a
placeholder header `X-ADC-Gateway-Token` injected by the EgressPolicy, and a token per agent
written through the CredentialStore. FR-106 was written on 2026-12-10 by a design agent; it is
not in the owner's inputs.

On 2026-12-14 the owner reviewed the resulting open question A-54 ("a route without its access
policy fails open") and rejected the whole layer as an unrequested requirement. The spike SP-A6
(PR #142) then showed that a Service per Connection pointing at the gateway pods gives each
Connection its own resolvable hostname. An agent whose EgressPolicy grants only Connection A
reaches A. B's hostname and the gateway's own Service do not resolve for it, and a forged Host
header gets a 403 from kagent's egress layer. Grant changes took about 8 s without an agent
restart. Later the owner added that kagent ~1.2 plans its own egress agentgateway instance
(bypassing the Substrate egress gateway) with path/method rules and richer credential injection.

## Decision

Each Connection and GitRepository gets its own Service hostname on the agentgateway egress
Gateway, each Runtime Agent's kagent EgressPolicy lists exactly the hostnames of its Worker's
Connections, and the gateway only filters paths and methods and injects credentials, with no
per-agent gateway keys, as an interim layer until kagent ships its own egress agentgateway.

Concretely (pkg/runtime/kagent/egress, docs/06 §2, docs/00 §25): Service
`adc-egress-<c>` per used Connection/GitRepository selecting the gateway pods; HTTPRoutes match
on that hostname with path prefix `/<origin>`; one `<c>-<o>-cred` policy per origin sets the
credential (header, Basic, custom header or query). The `<a>-egress` EgressPolicy carries only
destinations. The code stays self-contained in one package so it can be deleted.

## Alternatives considered

- **Keep per-agent gateway keys (FR-106 as designed).** Rejected by the owner: an added layer
  the owner did not ask for, with its own failure modes (A-54 fail-open, token rotation on every
  save that forced a create-only `WriteSystemValue`, PR #129, closed).
- **Gateway-wide deny-by-default policy on top of the keys.** Proposed by the orchestrator as a
  fix for A-54, withdrawn the same hour: it would have added a further layer.
- **One hostname, no isolation.** Every agent that may reach the gateway could use every
  Connection's credential. Rejected because it breaks the meaning of attaching a Connection to a
  Worker.
- **Cluster DNS changes (CoreDNS) per Connection.** CoreDNS is platform-owned; a Service per
  Connection gives the same hostname with no platform change.
- **NetworkPolicy so only kagent's egress pods reach the gateway (A-75).** Not adopted for the
  MVP: the owner asked for no extra layers on the interim egress. One policy, about 1 h, if wanted.

## Consequences

- Easier: isolation comes from kagent's own default-deny model; no tokens, Secrets or access
  policies per agent; the CredentialStore lost two methods (PR #162).
- Easier later: the model (origin → credential, granted per agent) maps onto kagent's planned
  egress objects, and credential-per-origin (post-MVP bead adc-2l2.1) fits it directly.
- Harder: one extra Service per Connection; changing a Worker's Connections changes its
  EgressPolicy; kagent caps an EgressPolicy at 64 destinations (not checked).
- Accepted risk (A-75): any pod in the cluster that can reach the gateway pods can use any
  Connection's credential. Agents are not affected.
- Agents call `http://adc-egress-<c>.<ns>.svc.cluster.local:8080/<origin>`; the prompt section and
  clone instructions changed accordingly.

## References

- [`../2026-12-16-203.md`](../2026-12-16-203.md): the source retrospective.
- `test/spikes/sp-a6/RESULTS.md`: the spike that proved the mechanism.
- `docs/00-inputs.md` §25 (owner decision A6), §26; `docs/09-open-questions.md` A-54, A-75.
- PRs #142 (spike), #146 (docs), #156 (egress rework), #162 (CredentialStore cleanup), #163 (A-75).
