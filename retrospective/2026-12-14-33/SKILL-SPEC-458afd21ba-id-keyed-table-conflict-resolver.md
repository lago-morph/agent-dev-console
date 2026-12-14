# Spec: `id-keyed-table-conflict-resolver`

- **ID**: SKILL-SPEC-458afd21ba
- **Source retrospective**: ../2026-12-14-33.md

## Intent

Resolve git merge conflicts in Markdown documents whose conflicts sit in ID-keyed tables (requirement, question, gap and test registers) by pairing rows by their first-cell ID and taking, per row, the side that changed from the merge base, so parallel agents editing different rows of the same table merge without hand work and without silently dropping either side.

In this repo, three doc agents each wrote spike results into `docs/02`–`docs/09` from the same base. The resulting rebases had 5–15 conflict hunks per stack. Almost all of them were adjacent rows of one table: each side had edited a different row. A ~40-line script resolved them in seconds, but its first version had a blind spot: non-table lines in a hunk (paragraphs) were treated as distinct keys and both sides were appended. That produced a duplicated, half-truncated paragraph that had to be fixed by hand.

## Trigger

- **Direct:** "resolve the doc conflicts", "rebase the docs branches", "stack these doc PRs".
- **Proactive:** during a rebase or merge, `git diff --name-only --diff-filter=U` lists only `*.md` files, and most conflict lines start with `|`.
- **Negative:** code files; conflicts where both sides edited the same row (the tool reports these and never chooses); generated tables such as counts. Recount those instead.

## Inputs

- A repository in the middle of a rebase or merge, with conflicted Markdown files.
- The merge-base commit (`git merge-base <ours> <theirs>`; during a rebase, the original base of the replayed commit).

## Outputs

- Conflicted files rewritten without markers, where every hunk was resolvable.
- A report per file: rows taken from ours, rows taken from theirs, rows only one side added, and **BOTH CHANGED** rows (same ID edited on both sides; ours kept and the row flagged).
- A list of **non-table hunks** left with their markers in place, for the human or agent to resolve.

## Workflow

1. List the conflicted files. Copy them to a scratch directory before changing anything, so the raw hunks can be inspected again.
2. For each file, load the base version: `git show <base>:<path>`. Build `key → line`, where the key is the first cell of a table row (`line.split('|')[1].strip()`). Do this only for lines starting with `|`.
3. Walk the file. For each `<<<<<<<` … `=======` … `>>>>>>>` hunk:
   - If any line in the hunk does not start with `|`, leave the whole hunk untouched and add it to the non-table list.
   - Otherwise, for each ours-row: if theirs has the same key and differs, take theirs when ours equals the base, and keep ours when theirs equals the base. If both differ from the base, keep ours and record BOTH CHANGED.
   - Append the theirs-rows whose key ours lacks, in theirs' order, after ours' rows.
4. Write the file back. Grep for leftover markers.
5. Check for duplicate IDs in every table: `grep -o '^| [A-Z][A-Za-z0-9-]*-[0-9]\+ |' f | sort | uniq -d`.
6. Resolve each BOTH CHANGED row and each non-table hunk by hand. Combine both notes; never drop one.
7. `git add` and continue the rebase. Check that the ID ranges in summary lines ("V-1…V-37") still match the tables.

## Concrete examples

**Example 1: G1 secrets rebased onto G1 egress.** Hunks: 02 §10 (ours Q-59 resolved + Q-65..69; theirs Q-59 base + Q-70..73), 04 §10.3, 06 GAP-28/29, 06 I-06-8/9, 07 IT-EGW-09/10, and 09 SP-13/15/24/27. The tool took ours' Q-59 (ours changed it, theirs was the base) and appended Q-70..73. For 06 it took theirs' GAP-29 and ours' GAP-28. There were zero BOTH CHANGED rows. Result: `bad 0` on all 5 files, and the rebase continued without further edits.

**Example 2: G1 inbound rebased onto the two above.** Two failures were found by hand:
- **BOTH CHANGED I-06-9:** each side appended its own note. It was resolved by keeping egress's note and appending inbound's.
- **Non-table text in the hunk:** the 06 §12 summary paragraph and the 09 §A intro ("None open…") were in the hunk. The first version of the tool treated each paragraph line as a unique key, so it kept ours and appended theirs. The 09 intro ended up truncated mid-sentence, and a duplicate paragraph appeared after the table. Step 3's "non-table hunk → leave untouched" rule exists because of this.

## Anti-patterns

- Treating lines that are not table rows as keyed rows. This duplicates paragraphs.
- Choosing a side for BOTH CHANGED rows silently.
- Resolving count or summary rows by taking a side. Recount them from the rows instead; that was a separate consistency-pass PR here.
- Running without saving the raw conflicted files first. After the rewrite, the evidence is gone.

## Acceptance criteria

- No conflict markers remain, except in hunks reported as non-table.
- No table ID appears twice in any file.
- Every row that only one side changed shows that side's text.
- BOTH CHANGED rows and non-table hunks are listed in the report, not decided.
- Running it again on an already-resolved file is a no-op.

## Files this skill creates / modifies

- `.claude/skills/id-keyed-table-conflict-resolver/SKILL.md`: the workflow above.
- `.claude/skills/id-keyed-table-conflict-resolver/resolve.py`: the resolver. Arguments: `<base-ref> <file>...`. It prints per-file counts.
- The conflicted `docs/*.md` files in the working tree (rewritten in place).
