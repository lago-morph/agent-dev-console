# Spec: `parallel-doc-batch`

- **ID**: SKILL-SPEC-c9cf6a3205
- **Source retrospective**: ../2026-12-12-14.md

## Intent

Apply a batch of owner decisions across a large, cross-referenced document set (spec, design, data model, tests, acceptance criteria) with several subagents working concurrently in one worktree, without ID collisions, lost edits or stale inventories. The session applied 21 prototype-review decisions to ten docs (16,800 lines) with six concurrent agents in about 15 minutes, and hit exactly the failure modes this skill guards against: a miscounted ID range handed out to three agents, one agent rewriting a shared file wholesale, and inventory totals that every agent edited arithmetically.

## Trigger

- Direct: "spawn subagents for the outstanding beads" when the beads are doc-update tasks that touch the same files; "apply decisions X to the spec/design".
- Proactive: an epic whose children each say "update 01, 02, …, 08" for different topics.
- Negative: one topic, or topics that touch disjoint files (plain parallel agents suffice); code changes (use worktree isolation and merge instead).

## Inputs

- The decision record the changes come from (here `docs/00-inputs.md` §N with numbered items), already written and citable.
- The list of topics (one per agent), each with the affected requirement IDs if known.
- The docs directory and its ID schemes (FR-, UI-, UC-, NFR-, ADR-, DM-INV-, Q-, IT-<SUITE>-n, AC-<AREA>-n, SP-).

## Outputs

- Targeted edits in every affected doc, each citing the decision item; superseded text marked in the docs' own style.
- New IDs from disjoint pre-allocated blocks; inventory tables recomputed once at the end.
- One commit and PR for the whole batch; beads closed with evidence.

## Workflow

1. **Record first.** If the decisions are not yet in the decision record, run one agent (foreground) to write them with a stable item→§ mapping. Every later agent cites those §s.
2. **Find the true maximum of every top-level ID scheme.** Extract the number only, then sort numerically:
   `grep -ohE 'DM-INV-[0-9]+' docs/*.md | sed 's/.*-//' | sort -n | tail -1` — repeat per prefix (FR, UI, UC, NFR, ADR, DM-INV, Q). Never `sort -t- -kN` on multi-hyphen IDs: for `DM-INV-44` field 2 is `INV`, and the sort silently returns a wrong maximum.
3. **Allocate disjoint blocks** above the true maximum, one per agent and scheme, with slack (e.g. 7 FR, 4 UI, 3 DM-INV, 1 ADR). For sub-IDs inside test/AC suites, tell agents to re-read the section right before adding and take the next free number, and to prefer extending existing rows.
4. **Write one shared brief** and append each agent's topic, owned items, explicit boundaries ("the delete rule is .3's; egress rule shape is .4's"), and ID block. The shared brief says: same worktree; no commit, stash, checkout or reset; targeted Edit-tool replacements only; no Write on existing docs, no scripted read-modify-write of whole files, no formatters; on "file changed" re-read the region and retry; cite §N.x; match each file's existing revision-marker style; report files/sections changed, new IDs, decisions made where the record was silent, and items left for siblings.
5. **Launch all agents in one message**, in the background.
6. **While they run, react to reports.** If one reports a collision or a rule break (e.g. a whole-file rewrite), message the still-running agents immediately: new ID block, or "verify all your edits in file X are still present". Forward items one agent left for another ("left for .2: FR-017 bullet …") to the owner of that topic.
7. **After all finish, integrate yourself:** duplicate-definition check per scheme (`grep -oE '^\* \*\*FR-[0-9]+' … | sort | uniq -d`); recompute inventory tables by summing rows and comparing with the Total row; update the README/round summary; then one commit, one PR listing the decisions agents made where the record was silent.
8. Close the epic with the PR as evidence.

## Concrete examples

**Round 8 (this session).** Epic `adc-tic`: `.1` recorded `spec-changes.md` items 1–20 as `00 §20.1–§20.21` (foreground, 68 s). Six agents (.2–.7) ran together: per-relationship Admin relate, no delete while related, Connection egress, GitRepository, form rules + dark mode, Prompt/preamble/maxTokens. Blocks: FR-193..199 / 200..204 / 205..212 / 213..220 / 221..225 / 226..228, UI-36.. etc. DM-INV blocks 22–24, 28–30, 31–33 were wrong (true max 44, the sort used `-k2` on `DM-INV-NN`); the .3 agent reported it, the lead re-issued 46–48, 49–51, 52–54 to the running agents before any collision landed. The .5 agent did one Python whole-file rewrite of `02-spec.md`; the lead asked the still-running .2 agent to verify its 02 edits (all present). Final check: 07 inventory rows summed to 805/373/432 matching the Total row; 08 to 320/121/199/184/22; no duplicate definitions. Diff: 11 files, +1965/−698, PR #13.

**Small batch.** Two topics (Anthropic-only providers; SigV4 post-MVP) touching 02, 06, 07, 08: step 2 finds FR max 228; blocks FR-229..231 and FR-232..233; both agents extend rows rather than add; the lead recounts the AC inventory once at the end.

## Anti-patterns

- Field-based sort of multi-hyphen IDs to find the maximum (the DM-INV miscount).
- Letting every agent edit inventory totals "arithmetically" and trusting the result without a final recount.
- Telling agents "don't commit" but committing per bead yourself while others still edit — interleaved edits make per-bead commits impossible; commit once.
- Delegating the integration check to one of the topic agents.

## Acceptance criteria

- No ID is defined twice; every new ID lies in its agent's block or is reported as an exception.
- Inventory Total rows equal the sum of their rows.
- Every changed passage cites a decision item.
- Each agent's report lists decisions made where the record was silent, and those appear in the PR description.
- One commit for the batch; all beads closed with evidence.

## Files this skill creates / modifies

- `docs/*.md` — targeted edits.
- `docs/README.md` — round summary, index, precedence.
- Beads: claims and closes for the epic and its children.
