# Spec: `review-gated-bead-loop`

- **ID**: SKILL-SPEC-8960e124c0
- **Source retrospective**: ../2026-12-14-50.md

## Intent

Run one bead from claim to merge with an implementer agent in its own worktree, an independent reviewer agent that is given the code and the bead but not the implementer's conclusions, fixes sent back to the implementer, and a merge and bead update by the lead, so that an orchestrator can merge without the owner and still catch the defects an author's own report does not show.

## Trigger

- Direct: "serve as orchestrator", "use subagents for the ready beads", "merge them yourself".
- Proactive: a bead is ready, fits one PR, and the owner has authorised self-merge after review.
- Negative: the owner has not authorised self-merge (then stop after the review and report); a change of a few lines the lead can make and check itself; work that only gathers facts.

## Inputs

- The bead id; its description with "Done when" and owned paths.
- `AGENTS.md` (epic rules, owned paths, host rules) and the beads skill.
- A merge helper that retargets a PR to `main`, waits until GitHub reports it mergeable (the value is stale for some seconds after a push) and merges with a merge commit.

## Outputs

- One merged PR per bead, or an open PR with a stated blocker.
- The bead closed with evidence, or commented with exactly what is missing and left open.
- One entry in the owner-review log per merge and per decision taken without the owner.

## Workflow

1. **Brief the implementer.** State: the bead id and that its description is the task; a new worktree and branch from `origin/main`; owned paths; what not to do (no merge, no bead close, no credentials in output, no scope beyond the bead); the checks to run; how to open the PR (`gh api`); what to report (PR number, real result lines, what was not verified, decisions it took). Run it in the background.
2. **Brief the reviewer when the implementer reports.** Give it the worktree, the base, the bead id and the list of things to check for this kind of change. Do not paste the implementer's report or verdict. Ask for: verdict MERGE or FIX FIRST; blocking findings with file and line and how it knows; non-blocking findings; what it ran; what it could not verify. Forbid edits, pushes and cluster changes other than a single read-only or self-cleaning smoke.
3. **Decide.** Blocking findings and cheap non-blocking ones go back to the implementer by message, numbered, each with the expected result. Items the lead decides not to fix are named, so the implementer does not fix them anyway. Findings that are owner decisions go to the owner-review log, not to the implementer.
4. **After the fix,** read the fix commit yourself when it is small; send it to the reviewer again when a blocking finding changed behaviour.
5. **Merge** with the helper. On a conflict, merge `main` into the PR head; never rebase or force-push another agent's branch.
6. **Update the bead.** Compare the result with "Done when" line by line. Met: close with the evidence. Not met (for example a run on the owner's host is missing): comment what is missing and leave it open. Never close on the author's summary alone.
7. **Log** the merge, the review findings fixed, and every decision for the owner.

## Concrete examples

**Example 1 — DNS (PR #48).** The implementer reported 45 of 46 checks and no permanent Cloudflare change. The reviewer, given only the diff and the bead, returned FIX FIRST: the CA export ran before two namespaces existed, so a fresh host would fail after one install; a "record removed" check passed when the API call failed; and the running sandbox instance would delete the host cluster's records. Twelve numbered items went back; three were excluded by name. The lead read the 76-line fix commit, merged, and left the bead open because the tunnel check needs the host.

**Example 2 — spike results into docs (PR #50).** Mid-task the owner made a decision; it was sent to the running implementer as the exact quote plus a list of what the quote does not decide. The reviewer returned MERGE with twelve wording findings, among them the quote's "can come from" restated as "come from" in eight places. All twelve were fixed before the merge.

## Anti-patterns

- Giving the reviewer the implementer's report: it returns the report confirmed.
- Merging on "all checks pass" from the author. In this session at least eight of seventeen PRs had a defect that only the review found.
- Closing a bead whose "Done when" names a run that did not happen.
- Letting two implementers edit the same file from different worktrees without telling the second to merge `main` first.
- Asking the reviewer to fix what it finds: the author keeps the context and the reviewer stays independent for a second pass.

## Acceptance criteria

1. Every merged PR has a reviewer report that predates the merge and was written without the author's conclusions.
2. Every blocking finding has a fix commit or a written reason in the owner-review log.
3. Each bead's final state matches its "Done when": closed with evidence, or open with the missing item named.
4. No branch of another agent was rebased or force-pushed.

## Files this skill creates / modifies

- `docs/owner-review/<date>-*.md` — merges, findings fixed, decisions for the owner.
- Worktrees `../wt-<topic>` and branches `claude/<topic>` — one per bead, created by the implementer.
