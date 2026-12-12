# Spec: `prototype-review-round`

- **ID**: SKILL-SPEC-26a80cad8b
- **Source retrospective**: ../2026-12-12-11.md

## Intent

Turn one round of owner feedback on a deployed prototype into decided, tracked, implemented and redeployed changes without losing any decision on the way to the real spec: ask only the questions that change the build, log every decision in the app's spec-changes.md, create one bead per change, implement with tests, deploy through a smoke-tested test stage to production, and close the beads with evidence. In this session three rounds (14 review points, then 8, then dark mode) ran through this loop, and the owner's explicit requirement was that no prototype decision be lost before the batch spec update.

## Trigger

**Direct triggers:**
- The owner gives feedback on a deployed prototype: "feedback on the prototype", "more feedback", a list of UI or behaviour complaints.
- The owner says "ask me questions about this input and create beads".

**Proactive trigger:** the owner reports a prototype behaviour as wrong, and fixing it changes the data model or a rule, not just styling.

**Do not trigger:**
- for spec-only discussions where no prototype exists;
- for one-line cosmetic fixes the owner wants done immediately; just do those, though the log entry still applies;
- for applying the decision log to `docs/`, which is a separate, owner-started batch (see the ADR in the source retro).

## Inputs

- The owner's feedback text. It is often dictated: long, unordered, with several points per sentence.
- The prototype app directory, e.g. `prototype/devconsole/`, and its decision log `spec-changes.md` (create it if missing).
- The design docs, to cite the requirement IDs a decision changes, e.g. `docs/02-spec.md` FR-017.
- The beads task graph (`bd`). See the repo's `beads` skill for how bd is reached.
- The deploy toolchain. For `@lago-morph/prototype-framework` apps that means `npm run verify`, `test:e2e:ui`, `deploy`, `smoke`, `remove` and `probe`.

## Outputs

- Numbered entries in `spec-changes.md`, plus updates to its "how the prototype stores these" section.
- One bead epic for the round, with one child task per change, each citing its log item numbers.
- Code and test changes; a commit for the change and a commit for the deploy evidence.
- A test-stage deploy, smoke run and removal; a production deploy and probe; evidence files under `validation/cloudflare/`.
- Beads closed with the commit, test counts and deploy evidence.
- A short chat summary: what changed, decisions made without the owner, how to see it, and the deploy warnings.

## Workflow

1. **Split the feedback into points.** Number them in your notes. Merge duplicates and keep the owner's wording for anything ambiguous.
2. **Diagnose before asking.** For each point that reports an error or confusion, read the code that produces it and find the exact cause. An example: "`https://a.com` fails because the URL pattern requires a repository path". Report causes in one line each. This often removes questions.
3. **Sort each point:**
   - **clear** — do it, and list it under "no questions";
   - **needs a decision** — ask, with options and a recommendation;
   - **research** — answer from protocol or docs knowledge, and say which.

   Any restriction or lock you want to add that the owner did not ask for is a question, never a silent decision.
4. **Ask once, numbered.** Each question stands alone, names the item it is about, gives options and marks the recommended one. Keep the options short enough for terse answers like "1 yes. 2 no. 3a. 4a."
5. **Record the answers in `spec-changes.md`** before writing code. Each item gives the decision and the spec items it affects. When a later round reverses an item, edit that item in place, so the log always states the current decision. Commit the log.
6. **Create beads:** an epic for the round, and one task per coherent change with the log item numbers and acceptance points. Add dependencies only for real blockers.
7. **Implement.**
   - Shared schema and rules first, then forms, then test data.
   - Keep stored data readable: prefer optional new fields, and rely on zod stripping unknown keys.
   - Update the unit, API e2e and UI e2e tests, and add a UI test for each new visible behaviour.
8. **Verify:**
   - `npm run verify`.
   - `npm run test:e2e:ui`. In a cloud sandbox set `APP_E2E_BROWSER` to the preinstalled Chromium.
   - Screenshot the changed screens and look at them before committing.
9. **Deploy, every time:**
   1. `deploy --stage test-<x>`;
   2. `smoke --stage test-<x>`;
   3. `remove --stage test-<x>`;
   4. `deploy --stage prod`;
   5. `NODE_USE_ENV_PROXY=1 npm run probe -- --stage prod`;
   6. commit the evidence under `validation/cloudflare/` and push.
   
   Relay any zone warnings.
10. **Close the beads** with the commit hash, test counts and deploy results. Update the PR title and description if the scope grew.
11. **Summarise for the owner:**
    - what changed;
    - decisions you made that they did not specify;
    - stored data that may look different and how to reset it (e.g. Load test data);
    - warnings.

## Concrete examples

**Example 1 — round 2 of the dev console (8 points).**

*Input:* "Connection rules should be optional… the default rule is all methods on path /… rule names unnecessary… credentials one per connection… Git URL not editable for a user when the credential has admin relate… asterisk with no footnote… preamble?… 8192 max tokens unrealistic… remove format on prompt… locked prompt arrows greyed out."

*Clear items:* default allow, prefix rules, hidden rule ids, the "* required" note, preamble help text, removing the Prompt format, reorderable locked entries.

*Questions:*
1. One credential sent to every origin?
2. Hide origin names too?
3. Lock only the credential, or also the URL? (a/b, with the security trade-off stated)
4. `maxTokens`: no default, or a number?

*Answers:* "1 yes. 2 no. 3a. 4a."

*Log items 1 (amended) and 5, 15–19 written; epic `adc-c6m` with 3 tasks.* Implementation:
- schema `egressRule { id?, path, methods }` and `connection.credential`;
- `lockedRelations()` compares the credential only, and compares chain entries as a set.

*Results:* `verify` 97×2, 9 e2e-api, 13 e2e-ui; `test-dc3` smoke 4/4; prod probe 2/2; beads closed.

**Example 2 — dark mode (one point).**

*Input:* "Also add dark mode. Switch at top of screen."

*No questions:* the defaults were obvious (follow the system preference, remember per browser).

*Log item 20; bead `adc-c6m.4`.* Implementation:
- every hard-coded colour moved to CSS variables with a dark palette;
- a `theme.ts` with a `role="switch"` toggle in the header and on the sign-in screen;
- a UI test that toggles, reloads and checks `data-theme` and the body colour.

*Results:* `test-dc4` smoke 4/4, prod probe 2/2.

## Anti-patterns

- **Deciding an extra lock silently.** Round 1 locked the Git URL whenever its credential was locked, and reported it only afterwards. Round 2 reversed it as a bug.
- **Hard-coding data-set counts in e2e tests.** Adding one test object broke an unrelated API test.
- **`toEqual` on API error bodies.** The framework adds `requestId`.
- **Re-rendering a whole editor on every keystroke** through an `onChange` callback. Focus is lost mid-typing.
- **Running `probe` without `NODE_USE_ENV_PROXY=1`** in a proxied sandbox.
- **Updating `docs/` during the rounds** when the owner said "prototype only". The log exists so that update can be one batch.

## Acceptance criteria

1. Every owner point appears as a log item, a "no questions" item or an answered question; none is dropped.
2. Every decision is in `spec-changes.md` in the same commit as the code that implements it.
3. `verify` and `test:e2e:ui` pass, with a UI test for each new visible behaviour.
4. A test-stage smoke and a production probe passed for the commit that is live, and their evidence is committed.
5. The beads for the round are closed with evidence, and the summary lists any decision the owner did not make.

## Files this skill creates / modifies

- `prototype/<app>/spec-changes.md`: the numbered decision log and storage shapes.
- `prototype/<app>/src/**`: the implementation.
- `prototype/<app>/tests/**`: unit, e2e-api and e2e-ui tests.
- `validation/cloudflare/*.json`: smoke and probe evidence from the framework.
- The beads database (through `bd`): round epics and tasks.
