# ADR: Releases are beads epics and the roadmap document is generated from them

- **ID**: ADR-31b2800c2e
- **Status**: Draft (not yet adopted to docs/adr/)
- **Date**: 2026-12-16
- **Source retrospective**: ../2026-12-16-247.md
- **PRs covered**: #221, #224, #228, #230, #232, #247

## Context

After the MVP was accepted the owner asked for a roadmap of releases (0.1 = MVP plus per-origin
credentials, then 0.2, 0.3, ...), said ideas would be spread over more releases than first
planned, and later inserted a new 0.2 between 0.1 and the old 0.2, renumbering the rest. Ideas
move between releases often, and the owner wanted to drag them around on a board. Two mistakes
showed the hazards: bd copies an epic's labels onto every child created under it, so idea beads
silently carried `release` and `v0.2` and would have been listed as releases (fixed in PR #224);
and a first design kept the release both as a label and as the parent, which can disagree.

## Decision

A release is a beads epic labelled release and v<version>, a bead belongs to a release only by
being its child, versions are positional, every release ends with a
consistency-and-completeness check bead before tagging, and docs/roadmap.md is generated from the
epics by docs/tools/roadmap.sh and never edited by hand.

- Moving an idea = `bd update <id> --parent <epic>`; nothing else to keep in sync.
- Unscheduled work: Backlog epic (label `backlog`, decided, after 0.3), Possible future
  development (label `future`, undecided), todo (label `todo`, utility work, no release).
- Idea stages are labels: `stage:idea` → `stage:pending-feature` → `stage:researched` →
  `stage:refined`; `tentative` marks a tentative placement.
- Inserting a release renumbers later epics (title and `v0.N` label) and their check beads;
  util/roadmap-board/apply does this from the owner's saved board.
- The generator counts only epics as releases; new children get inherited labels stripped.

## Alternatives considered

- **A release label on every bead** — rejected: two sources of truth (label and parent) and
  every move needs two edits; inherited labels make it worse.
- **A hand-written roadmap document** — rejected: drifts from the beads within hours.
- **Fixed version numbers per epic** — rejected: the owner splits releases and wants later
  content to keep its order, so numbers must follow position.

## Consequences

- Easier: re-planning is one re-parent per bead; the board and the generated doc always match
  the beads; each release has an explicit pre-tag check.
- Harder: renumbering renames epics, so text written before a renumbering may cite old version
  numbers (each renumbered epic carries a dated note); every bead creation under an epic must
  strip inherited labels.

## References

- [`../2026-12-16-247.md`](../2026-12-16-247.md) — the source retrospective.
- docs/tools/roadmap.sh, docs/roadmap.md, util/roadmap-board/README.md.
- Beads: adc-0ob.1 (release check checklist), adc-2w4.1 (roadmap board).
- PRs: #221, #224, #228, #230, #232, #247.
