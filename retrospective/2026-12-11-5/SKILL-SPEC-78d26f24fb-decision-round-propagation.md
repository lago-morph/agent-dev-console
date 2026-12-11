# Spec: `decision-round-propagation`

- **ID**: SKILL-SPEC-78d26f24fb
- **Source retrospective**: ../2026-12-11-5.md

## Intent

Propagate one round of product-owner decisions through a multi-document design set (inputs log, spec, glossary, ADRs, data model, runtime mapping, detailed design, integration tests, acceptance criteria, open-questions register) without adding anything the owner did not ask for, without deciding anything that waits on a spike, and with stable IDs and zero dangling cross-references at the end.

The loop was run seven times in the source session, refined by hand each
time. Rounds 1–6 let unrequested features through, and round 7 had to
withdraw hundreds of items. This skill fixes the refined loop in place.

## Trigger

- **Direct:** the owner answers a batch of questions or gives decisions
  and expects the docs updated ("incorporate all the feedback", "apply
  these decisions", "update the docs").
- **Proactive:** after any owner message that answers an item from the
  open-questions register.
- **Negative:** don't trigger when the owner only asks for an
  explanation, or explicitly says not to change the docs yet.

## Inputs

- The owner's message, quoted.
- `docs/00-inputs.md`, the dated decision log. Later sections supersede
  earlier ones.
- The doc set `docs/01`–`09` plus `README.md`.
- An ID cross-reference script (create it if missing; see Workflow step 6).

## Outputs

- A new dated section `## N` or `### N.M` in `docs/00-inputs.md`. It
  records only what the owner said, plus a "Pending" line for items the
  owner asked to have explained.
- Updated docs, where:
  - removed items keep their IDs, each with a one-line
    `Withdrawn (<date> rN: <reason>)` marker;
  - unknowns point to a spike ID.
- A rewritten `09-open-questions.md` with three sections:
  - (A) open owner questions, blockers only;
  - (B) the spike register, with each spike listing the questions and
    items waiting on it;
  - (C) risks.
- Commits pushed to the round's branch, and a PR if none is open.

## Workflow

1. **Record first.** Append the decisions to `00-inputs.md` before
   touching any other doc. Record only what the owner said:
   - Never mark an item accepted unless the owner saw that exact item.
   - A general "fine" covers only the items that were on screen.
   - If an answer is a question back to you, record it as
     "pending (explanation requested)".
2. **Commit and push the inputs section on its own.**
3. **Fan out writer agents by doc group, in dependency order:**
   1. 01 + 02;
   2. 03 + 05 + 06;
   3. 08;
   4. 04;
   5. 07.

   Groups that touch different files may run concurrently. Every brief
   contains:
   - the precedence order: 00 > 02/01 > 03 > 04/05/06 > 07/08;
   - "add nothing not traceable to 00; report gaps as questions";
   - "no fallback behaviour for unknowns; name the spike and the
     decisions waiting on it";
   - "do not touch auth design beyond what 00 states";
   - the withdrawn-marker convention;
   - an exact list of files the agent may edit;
   - a request for a short report (under 300 words) that lists
     inventions it had to avoid and questions it found.
4. **Relay new decisions to running agents.** If the owner answers more
   while agents are running, append to 00 first, then SendMessage the
   new decisions to each running agent. Don't restart agents.
5. **Final pass with one agent:**
   - Rewrite 09.
   - Reconcile spike numbering into one register owned by 09.
   - Sweep active text for withdrawn concepts, using a grep list built
     from this round's withdrawals.
   - Fix residual contradictions mechanically. Anything that needs a
     decision is routed to 09 (A).
   - Update the README.
6. **ID check.** Run a script that:
   - collects every defined ID (FR, UC, AC, ADR, DM-INV, DM-Q, D-Q, Q,
     GAP, V, SP, I, R, ASM, A, test IDs);
   - collects every reference;
   - fails on references to undefined IDs;
   - fails on active items whose only references are withdrawn items.

   Also run the trace check: every active FR cites a 00 section, and
   every active AC or test cites an active FR.
7. **Triage questions before asking.** Classify each open item as a
   blocker or a non-blocker:
   - Resolve non-blockers with "Design default (rN, not an owner
     decision)" and say so in one line each.
   - Ask only blockers. Each question quotes where the term appears and
     what each answer changes.
8. **Commit, push and open the PR.** Don't subscribe to periodic PR
   wakeups unless the owner asks.

## Concrete examples

**Example 1: round 7, A-28.**
- **Owner's answer:** "Console manipulates console objects and the
  manifests for the other objects in git repo. Console absolutely does
  not monitor sync or cluster itself… no status configmaps."
- **Step 1:** append `00-inputs.md` §19.5.
- **Step 4:** two agents were mid-run on 04 and 07, so each was sent the
  decision.
- **Step 3:** a third agent handled 01/02/03/05/06/08. It withdrew
  `adc-status` and StatusStore, rewrote FR-034 as git branch-and-merge,
  and added Q-56 (regenerating manifests after a Helm change).
- **Step 6:** 0 undefined IDs.

**Example 2: round 7, answer set 3.**
- **Owner's answers:** Q-46 through Q-55 plus several explanation
  requests. Then: "I have severe decision fatigue. Only ask questions
  that are blockers."
- **Step 7:** DM-Q-24, Q-57, FR-056 "option", Q-56 and D-Q-47 were all
  resolved as labelled design defaults.
- **Result:** one blocker remained, Q-58 (GitHub's `X-Hub-Signature-256`
  is not Standard Webhooks). One question was asked, and the answer was
  applied by one small agent.

## Anti-patterns

- Treating "Defaults are fine" as acceptance of items the owner never saw
  (the A-15…A-32 incident).
- Letting writer agents fill gaps with plausible features: rate limits,
  dedupe, reveal copies, audit annotations, admission policies.
- Writing fallback behaviour for unverified runtime facts.
- Turning a sentence about one thing into a rule about another (FR-173
  came from §14.1's "one Endpoint per token").
- Asking 20+ questions in one message, or a question without saying where
  its term comes from.
- Keeping spike IDs in several docs with different numbering.
- Proposing authorization design.

## Acceptance criteria

1. Every change in docs 01–09 traces to a section of `00-inputs.md` or a
   labelled design default.
2. The ID check reports 0 undefined references, and the trace check
   reports 0 untraced active items.
3. Every unknown names a spike in 09 (B) and has no fallback text.
4. Every question asked of the owner is a blocker and quotes its context.
5. Withdrawn items keep their IDs with a dated marker.

## Files this skill creates / modifies

- `docs/00-inputs.md`: the new dated decision section.
- `docs/01`–`08`: propagated changes.
- `docs/09-open-questions.md`: questions, spike register, risks.
- `docs/README.md`: the round note.
- `scripts/idcheck.py` (proposed location): the ID and trace check.
