# ADR: Partition shared lines before fanning out parallel agents onto one tree

- **ID**: ADR-c16b64eb03
- **Status**: Draft (not yet adopted to docs/adr/)
- **Date**: 2026-12-14
- **Source retrospective**: ../2026-12-14-33.md
- **PRs covered**: #24, #25, #26, #27, #28, #29, #30, #31, #32, #33

## Context

This session twice fanned out several agents onto sibling branches of one base.

**G1 docs.** Three agents wrote spike results into `docs/02`–`docs/09`, and each appended to the same shared registers: 02 §10 Q rows, 09 §A open-question blocks, the 06 V-list and the 06 §12 summary line. They had no agreed ID ranges. They avoided Q-ID collisions only by luck and late renumbering (inbound took Q-60..64, egress Q-65..69, secrets Q-70..73). The stack rebases still had 5–15 conflict hunks, and three of them needed hand fixes: a duplicated 09 §A intro, the 06 §12 summary paragraph, and the I-06-9 row.

**MVP platform.** The cluster bead (#28) established `platform/<area>/install.sh` + `smoke.sh`, with an `AREAS=()` list that "later beads append to". Four area agents (#29–#32) were about to start in parallel, and each would have appended to `AREAS` in `lib.sh`, edited `up.sh`, and possibly extended the shared `pin` reader. Before dispatching them, the lead committed to the base:
- the full `AREAS` order;
- an `up.sh`/`smoke.sh` change that skips any area whose scripts don't exist yet;
- flow-map support in `pin` (`pin vault.chart.version`).

The agents were told not to edit those files. All four sibling PRs then merged onto #28 with no conflicts except their own README sections.

## Decision

Before parallel agents start on sibling branches of one base, the lead commits every shared line they would otherwise each append to (area lists, ID ranges, install order) into the base, with consumers that skip entries not yet built, so each agent touches only its own files.

In practice:
- **Ordered lists** (install areas, steps): fix the whole list in the base, and make the consumer skip missing entries.
- **ID registers:** give each agent a disjoint ID range in its brief, e.g. "A-49..A-53, Q-60..Q-64".
- **Shared helpers:** extend them in the base first. Agents report a needed change; they don't make it.
- **Free-text shared files** (README): each agent adds only its own section under a heading named for its area.

## Alternatives considered

- **Let agents append, and resolve at merge.** This is what happened for G1 docs. It works, but it costs a resolver pass plus hand fixes per stack, and it risks silent duplication (one paragraph was duplicated and truncated).
- **Run the agents sequentially.** No conflicts, but it gives up the wall-clock gain the owner asked for. The four platform areas took about 9–14 minutes each in parallel.
- **Auto-discover areas from the directory tree.** This removes the shared list, but the install order (net before gateway, vault before eso) would then live implicitly in directory names.

## Consequences

- **Easier:** sibling PRs merge independently and in any order, and reviewers see only area-specific diffs.
- **Harder:** the lead must know the full shape (every area, every ID block) before fan-out. A late new area still needs a base change. The README now says so.
- **Accepted:** a fixed list names areas that don't exist yet, so `up.sh` prints "not built yet, skipped" until they land. And the order chosen up front can be wrong. Here `net` ran before the namespace `adc-system` existed, so `export-ca.sh` must run again later (noted on adc-njl.13).

## References

- [`../2026-12-14-33.md`](../2026-12-14-33.md): the source retrospective (Phases 6 and 8).
- [`./SKILL-SPEC-458afd21ba-id-keyed-table-conflict-resolver.md`](./SKILL-SPEC-458afd21ba-id-keyed-table-conflict-resolver.md): the tool needed when this ADR is not followed.
- PRs: #24–#27 (G1 docs, without partitioning), #28 (base with fixed `AREAS`), #29–#32 (parallel areas, with partitioning).
