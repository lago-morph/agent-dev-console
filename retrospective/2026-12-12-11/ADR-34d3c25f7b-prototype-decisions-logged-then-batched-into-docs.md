# ADR: Prototype review decisions are logged beside the prototype and applied to docs in one batch

- **ID**: ADR-34d3c25f7b
- **Status**: Draft (not yet adopted to docs/adr/)
- **Date**: 2026-12-12
- **Source retrospective**: ../2026-12-12-11.md
- **PRs covered**: #11

## Context

The dev-console design lives in `docs/`: inputs, spec, ADRs, detailed design, data model, runtime mapping, tests and acceptance criteria. It is large and heavily cross-referenced. The prototype in `prototype/devconsole/` was built from it as a throwaway way to try the UI.

When the owner reviewed the prototype, their feedback changed the design itself:
- Admin relate moved from objects to relationships.
- GitRepository became a single-remote Connection.
- Connection rules became optional prefix rules with one credential per Connection.
- Objects with relationships can no longer be deleted.

The owner's instruction was explicit: "all changes are only to the prototype… record what the changes are for later inclusion in the rest of the spec", and "I do not want to get the prototype working how I want and then not have the changes we came up with reflect in the final one… do that all in a batch at the end."

Within three review rounds one decision was reversed: the round-1 lock on a GitRepository URL became editable in round 2. Updating `docs/` after each round would have meant editing many cross-referenced files and then editing them again.

## Decision

During prototype reviews, owner decisions change only the prototype and are recorded in `prototype/devconsole/spec-changes.md`. `docs/` is updated from that log in one batch, tracked by one bead per topic, after the owner ends the review.

**How it works:**
- **Item format.** Each log item gives the decision, in current form, and the spec items it affects.
- **Storage section.** A "How the prototype stores these" section records the data shapes the data-model update needs.
- **Same commit.** The log changes in the same commit as the prototype code.
- **Reversals.** A reversal edits the item in place, so the log always states the current decision rather than a history.
- **The batch.** It is epic `adc-tic`. Its first child records the decisions as an input revision in `00-inputs.md`, and each other child covers one topic across every affected doc.

## Alternatives considered

- **Update `docs/` after each round.** Rejected:
  - the owner asked for a batch;
  - one decision was reversed within the review, so per-round doc edits would have been churn across up to ten files;
  - spec edits mid-review would slow the prototype loop the owner was driving.
- **Rely on commit messages and beads as the record.** Rejected: commit messages describe code, not decisions, and do not say which spec items a decision changes. Beads close when the code is done, and searching closed beads for "what did we decide about X" is unreliable. A single log the spec work can read item by item is cheaper.
- **Write the decisions straight into `docs/00-inputs.md` as they arrive, and update the rest later.** Rejected: `00-inputs.md` is cited by the rest of the docs, so partial entries would make it disagree with the spec until the batch, and the owner said "only the prototype".

## Consequences

**Easier:**
- Prototype rounds stay fast.
- The batch update has a complete, current checklist; each `adc-tic` bead cites log item numbers.
- Reversals cost one edit.

**Harder / accepted trade-offs:**
- Until the batch runs, `docs/` and the prototype disagree. Anyone reading `docs/` alone gets the old design, for example object-level Admin relate.
- The log is only as complete as the discipline of updating it with every change, so the rule is "same commit".
- The batch is big: 7 beads touching most docs.

**Follow-ups:**
- Run the `adc-tic` epic when the owner ends the review, then mark the log as applied.
- If prototypes become a regular tool, make the log a standard file in the prototype template.

## References

- [`../2026-12-12-11.md`](../2026-12-12-11.md): the source retrospective.
- [`./SKILL-SPEC-26a80cad8b-prototype-review-round.md`](./SKILL-SPEC-26a80cad8b-prototype-review-round.md): the review-round workflow that maintains the log.
- `prototype/devconsole/spec-changes.md`: the decision log (20 items plus storage shapes at merge).
- PR #11: the three review rounds, merged as `8dfd656`.
- Beads epic `adc-tic` and children `adc-tic.1`–`adc-tic.7`: the batch spec update.
