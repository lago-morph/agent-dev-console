# Spec: `prototype-from-design-docs`

- **ID**: SKILL-SPEC-b910871056
- **Source retrospective**: ../2026-12-11-9.md

## Intent

Turn a large, authoritative design-document set into a throwaway, clickable simulation of the designed product, deployed on the owner's prototype framework, without editing the design documents. The session that motivated this skill built a simulated Agent Developer Console (seven object kinds, three permission flags, admin/user groups) from 1.5 MB of design docs in about four hours of wall-clock time, by splitting the work into doc-extraction agents, one lead-authored shared rules module, and parallel build/test agents. The skill captures the order of operations, the brief shapes that worked, and the checks that must run early so the build does not stall on late lint or environment failures.

## Trigger

Trigger the skill when the owner asks to:
- "prototype this app";
- "make a simulated version I can play with";
- "build a clickable mock of the console/spec";
- "throwaway prototype with a database".

Offer it proactively when a repository holds a design-doc set (spec, data model, permission matrix) and the owner wants to try the design before building it.

Do **not** trigger it:
- for production implementations of the design;
- when the owner wants the design docs changed;
- when the target has no data model (pure visual mock-ups).

## Inputs

- The design-doc directory (e.g. `docs/`) and its precedence rules (its README).
- The owner's constraints: hosting, domain, authentication, what to simulate vs omit, required UI chrome (e.g. a group toggle, data-reset buttons), and the naming themes for test data.
- Cloud credentials in the environment (e.g. `CLOUDFLARE_API_TOKEN`, `CLOUDFLARE_ACCOUNT_ID`).
- The task tracker (beads), if the repository uses one.

## Outputs

- `prototype/<app>/`: a framework app (source, migrations, configuration, unit, e2e, smoke and probe tests).
- `prototype/README.md`: states that the prototype does not change the design docs.
- `prototype/screenshots/`: a few screens at deviceScaleFactor 2.
- `validation/<target>/*.json`: smoke, check-login and probe evidence.
- A deployed production stage on the requested domain, with test stages removed.
- One PR, plus a closed task graph.

## Workflow

1. **Inventory the owner's existing cloud setup before choosing infrastructure.** List Workers and their bindings, databases, buckets and npm packages under the owner's scope.
   - If a Worker is bound to an auth database or OAuth client secrets, download its script (`/accounts/<id>/workers/scripts/<name>/content/v2`) and look for the framework it came from.
   - Install that package with `npm i --ignore-scripts` into `/tmp/fw` and read its bundled skill or README. That guide overrides your own plan.
2. **Extract digests in parallel** with two agents, writing to `/tmp/proto-spec/`:
   - (a) an object model: kinds, field tables, references, invariants, and minimal valid JSON examples;
   - (b) roles and UI: a kind × action × role matrix, field-lock behaviour, the UI requirement list, and what needs a runtime (simulate vs omit).

   Each brief says: cite section ids, record ambiguities in one line each, never guess, stay read-only, and give a line budget.
3. **Create the task graph.** Make an epic and about 12 tasks, each with acceptance criteria. Add a dependency only where the work physically needs the blocker's output. `bd close` refuses an issue with an open blocker.
4. **Scaffold.** Use the framework's official creator.
   - If it is blocked pending approval, build a staging harness: `/tmp/<app>-src` with `node_modules` symlinked to `/tmp/fw/node_modules`. Do not recreate the scaffold by hand.
   - Commit staged source to the branch early so it survives.
   - Repeat the blocked call once as the last action of the turn.
5. **Set up the framework's own checks before writing code.** Generate the staging tsconfig from the framework's exported compiler options, and write a runner for its portability lint that takes an absolute app path. Run both after every file wave.
6. **Lead writes the shared core itself.** This means the schemas per kind, the installation-config stand-ins, and one rules module with:
   - parsing (a `switch` per kind that returns a typed union member, with no casts);
   - validation that returns an error list;
   - permission denials that return `{reason, message}`;
   - referrers;
   - derived data.

   It also writes the API contract types. The server enforces with the rules module, and the browser reads the same module to grey out controls.
7. **Fan out build wave 1** with disjoint file ownership:
   - **Themed test data:** dependency-ordered, ids from the framework id helper, every combination covered, with tests that each object validates.
   - **API tests:** a fixture per test, every denial reason and validation rule.
   - **UI:** framework browser rules (no raw HTML, only the API helper).

   Each brief says: report bugs in shared code; don't fix them.
8. **After scaffold approval**, scaffold into `/tmp/scaffold`. Copy in only the project files (package files, tsconfig, test configs, `config/`, the framework skill directory). Generate the migration, then write the smoke test (no global data resets) and the probe test (signed-out GET only).
9. **Run verify.** e2e-api is part of verify, so an empty e2e directory fails it.
10. **Fan out wave 2:**
    - an e2e-api agent: one test owns all global data resets and runs last;
    - a browser agent: real Chromium, a screenshot sweep of every screen as each role, and fixes for what it sees.

    Run their e2e suites one at a time, or give them separate worktrees: they share local dev state.
11. **Deploy a test stage early**, while wave 2 runs, to shake out the infrastructure. After the final commit, redeploy and run smoke, then commit the evidence.
12. **Production.** Declare the custom domain in the stage values file and deploy.
    - Relay the zone warnings to the owner.
    - Run check-login, then probe with `NODE_USE_ENV_PROXY=1` in a proxied sandbox.
    - Remove the test stage.
13. **Wrap up.** Close each task with its evidence, update the PR description, and report what only the owner can do: a real sign-in, and the zone settings.

## Concrete examples

**Example 1 (this session).**
- **Input:** "prototype this app as a single-page HTML app with a database in Cloudflare at dev-console.shareplay.com, admin/user toggle, clear/load buttons, themed data."
- **Step 1:** found `prototype-auth`, which was built from `@lago-morph/prototype-framework`.
- **Step 4:** the scaffold was blocked; the staging harness ran `vitest` with `createTestApp` in 3 s.
- **Step 5:** skipped at first, so 30 lint findings appeared later, mostly the "Do not use any type assertions" error from `@typescript-eslint/consistent-type-assertions`.
- **Step 7:** 32 themed objects (Models = Greek letters, Workers = mammals, …), and 79 tests.
- **Steps 9–12:** verify passed with 84 tests ×2 dialects plus 9 e2e; e2e-ui 10; smoke 4/4 on `test-dc1`; prod at `https://dev-console.shareplay.com`; check-login and probe passed.

**Example 2 (hypothetical reuse).** The owner says "make a playable mock of the billing-portal spec in docs/billing".
- **Step 1:** finds the same framework already used by the auth Worker.
- **Step 2:** the digests produce 4 kinds (Account, Plan, Invoice, PaymentMethod) and roles (finance-admin, viewer).
- **Step 6:** the rules module encodes "viewer cannot see card numbers" and "Plan in use cannot be deleted".
- **Step 7:** the test-data theme is planets for Accounts and metals for Plans.
- **Steps 11–12:** a test stage, then prod at the requested hostname.

## Anti-patterns

- Choosing an auth service before checking what the account has. Cloudflare Access was not even enabled.
- Writing a staging tsconfig by hand. The looser `exactOptionalPropertyTypes` hid errors until late.
- Generic helpers that need `as` casts. The framework lint rejects every assertion; use a `switch` per kind.
- An in-process probe test asserting `GET /` is 200. In-process apps don't serve `index.html`.
- Two agents running e2e against one local dev server. This caused shared-state 500s and build-resolution errors.
- Appending tests to an agent-owned file without reading its imports.
- Global data resets in smoke tests. The stage is shared.

## Acceptance criteria

1. `npm run verify` passes, including e2e-api, and `test:e2e:ui` passes in a real browser.
2. Smoke passes on a deployed test stage; the evidence is committed and the stage removed.
3. The production stage serves the requested domain; check-login and probe pass.
4. `git diff origin/main -- docs/` is empty.
5. Every task is closed with evidence, and the PR description lists what the owner must still do.

## Files this skill creates / modifies

- `prototype/README.md`: what the prototype is and that it does not change the docs.
- `prototype/<app>/**`: the app, its tests, migrations and configuration (incl. `config/cloudflare/prod.json` with the domain).
- `prototype/screenshots/*.png`: representative screens.
- `validation/cloudflare/*.json`: smoke, check-login and probe evidence.
- `/tmp/proto-spec/*.md`: scratch digests (not committed).
