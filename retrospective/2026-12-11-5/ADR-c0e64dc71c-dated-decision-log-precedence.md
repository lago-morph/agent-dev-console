# ADR: Dated product-owner decision log is the single precedence source for design docs

- **ID**: ADR-c0e64dc71c
- **Status**: Draft (not yet adopted to docs/adr/)
- **Date**: 2026-12-11
- **Source retrospective**: ../2026-12-11-5.md
- **PRs covered**: #1, #2, #3, #4, #5

## Context

The console design spans ten documents written and rewritten by many
subagents over seven rounds of owner decisions. Decisions often reversed
earlier ones:
- the connector catalog was dropped;
- the webhook moved from Connection to Endpoint;
- the status ConfigMaps were withdrawn;
- the 1 MiB payload limit was first added, then removed.

Agents also invented requirements that no decision supported. Without a
single authoritative record, nobody could tell an owner decision from an
agent's addition. The round-7 cleanup depended on checking each item
against `docs/00-inputs.md`.

## Decision

Record every product-owner answer verbatim-in-substance as a dated, numbered section of docs/00-inputs.md before any other document changes, and treat later sections as superseding earlier ones and every other document as derived from it.

Supporting rules:
- Nothing in 01–09 may state a requirement without a trace to a 00
  section, or a label saying it is a design default.
- 00 is edited only to record owner input. Where an earlier statement is
  superseded, the earlier text may be marked superseded; it is not
  silently rewritten.
- Pending items, meaning questions the owner sent back, are recorded as
  pending in 00 and nowhere else.

## Alternatives considered

- **Decisions live only in the spec (02).** Rejected: the spec mixes owner
  decisions with derived requirements, and that mixing is exactly how
  invented features passed as decided.
- **Decisions live in PR descriptions or chat.** Rejected: neither is
  versioned with the docs, and both are lost when the context is
  compacted.
- **Rewrite earlier sections in place when decisions change.** Rejected:
  this destroys the record of what was decided when. Dated, superseding
  sections keep that history.

## Consequences

- Each round starts with a small commit to 00, so the PR history shows
  decisions separately from propagation.
- 00 grows long: §0–§19.7 after seven rounds. Readers must apply the
  "later supersedes earlier" rule. The README states it.
- Agents need the relevant 00 sections in every brief, which makes briefs
  longer but keeps them accurate.
- A trace check becomes possible: every active FR cites a 00 section.

## References

- [`../2026-12-11-5.md`](../2026-12-11-5.md): the source retrospective.
- [`./SKILL-SPEC-78d26f24fb-decision-round-propagation.md`](./SKILL-SPEC-78d26f24fb-decision-round-propagation.md): the propagation loop that relies on this log.
- `docs/00-inputs.md` §13–§19.7 and `docs/README.md` (precedence section).
- PRs the decision was made in: #2, #3, #4, #5.
