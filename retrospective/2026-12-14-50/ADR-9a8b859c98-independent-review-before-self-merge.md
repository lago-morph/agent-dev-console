# ADR: Pull requests merged without the owner need an independent agent review first

- **ID**: ADR-9a8b859c98
- **Status**: Draft (not yet adopted to docs/adr/)
- **Date**: 2026-12-14
- **Source retrospective**: ../2026-12-14-50.md
- **PRs covered**: #35–#50

## Context

The repository had no CI during this session (the workflow file could not be pushed) and `main` is unprotected. The owner was unreachable for hours at a time and authorised the lead to merge its own PRs, choosing the option "merge each PR after its own checks and an independent subagent review; list every merge in the decisions log". Seventeen PRs were merged this way.

The record of those reviews is the evidence for making the practice binding. Every review whose report is still on record returned findings. At least eight PRs had a defect that the author's own report, with green checks, did not show: secrets-adjacent data exported in telemetry spans, checks that passed when nothing was checked, a script path that would fail on a fresh host, and one operational hazard (a running external-dns instance that would have deleted another cluster's DNS records).

## Decision

When the owner has authorised self-merge, the lead merges a pull request only after an agent that did not write it has reviewed the diff against the bead and every blocking finding is fixed.

The reviewer receives the code, the base and the bead, not the author's report. Fixes go back to the author. Each merge and its findings are listed in `docs/owner-review/`. Without the owner's authorisation the lead does not merge at all; this ADR does not grant it.

## Alternatives considered

- **Merge on the author's checks alone** — rejected: the defects above would have reached `main`.
- **Leave every PR open for the owner** — rejected by the owner for this session; PRs were stacked, and each later bead builds on the earlier ones.
- **The lead reviews every diff itself** — rejected as the only gate: the lead wrote the brief and shares the author's assumptions; it also fills the lead's context with diffs. The lead still reads small fix commits.
- **Wait for CI** — not available in this session; when the PR gate exists it adds to this rule and does not replace it, since most findings were not of a kind a test run shows.

## Consequences

- Easier: an orchestrating session can keep `main` moving for days; the owner reviews a log, not 17 diffs.
- Harder: about one extra agent run per PR, sometimes two; a review of a platform change may need a smoke run on a shared cluster, so reviews of the same area cannot overlap.
- Accepted: the reviewer is the same kind of agent as the author and can share its blind spots; the owner-review log exists so that the owner can still reverse any merge.
- Bead closure follows the same evidence: a bead whose "Done when" needs a run the session could not do stays open after the merge.

## References

- [`../2026-12-14-50.md`](../2026-12-14-50.md) — the source retrospective (phases 3, 5, 6, 8; metrics).
- [`./SKILL-SPEC-8960e124c0-review-gated-bead-loop.md`](./SKILL-SPEC-8960e124c0-review-gated-bead-loop.md) — the working procedure.
- `docs/owner-review/2026-12-12-decisions.md`, table "Merged after an independent review"; `docs/owner-review/2026-12-14-sp40.md`.
- PRs #35–#50.
