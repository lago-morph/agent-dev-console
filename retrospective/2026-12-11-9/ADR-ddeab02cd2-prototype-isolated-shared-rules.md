# ADR: Simulated console prototype isolated under prototype/ on the owner's prototype framework with one shared rules module

- **ID**: ADR-ddeab02cd2
- **Status**: Draft (not yet adopted to docs/adr/)
- **Date**: 2026-12-11
- **Source retrospective**: ../2026-12-11-9.md
- **PRs covered**: #9

## Context

The owner wanted a throwaway, simulated version of the Agent Developer Console to play with. Its stated constraints:
- a single-page HTML app with a database in Cloudflare;
- Cloudflare authentication;
- served at `dev-console.shareplay.com`;
- no cluster, GitOps, secret store or observability;
- fake secrets stored in the database;
- requirements that "must not affect the console design documents".

The design docs (`docs/00`–`09`) define 7 kinds, 3 permission flags (adminEdit, adminConnect, adminRelate), admin and user roles, roughly 30 invariants, and derived data such as Runtime Agent ids and Endpoint URLs.

Two facts surfaced during the session:
- Cloudflare Access was not enabled on the account.
- The account already ran the owner's `@lago-morph/prototype-framework`, through its `prototype-auth` Worker. The framework provides "Sign in with Cloudflare", D1 storage, test and production stages, smoke and probe tests, and custom domains.

The permission rules are subtle. The server has to enforce them and the UI has to reflect them (greyed pickers, read-only forms, lock markers). If they were written twice, the two copies would drift.

## Decision

Build the throwaway simulated console as a separate prototype-framework app under `prototype/devconsole`, never touching `docs/`, with all object validation and permission logic in one shared module (`src/shared/rules.ts`) used by both the server (enforcement) and the browser (UI state).

Details:
- Objects are stored as one row per object in the table `console_objects` (kind, name, spec as JSON text). Credential values sit in a separate `credential_values` table, and each signed-in person's simulated group in `simulated_groups`.
- The simulated group (admin or user) is independent of the real Cloudflare role. Any account member can switch.
- Values that stand in for the installation configuration (kind default flags, provider model lists, base URLs) are fixed constants in `src/shared/config.ts`.
- The production stage is `prod`, with canonical domain `dev-console.shareplay.com` declared in `config/cloudflare/prod.json`.

## Alternatives considered

- **Cloudflare Access in front of a plain Worker + D1.** Rejected: Access was not enabled on the account, and enabling it is an owner dashboard action. It would also have meant a second auth path beside the one the owner's other apps use.
- **Hand-rolled Worker using the existing `prototype-auth` service directly.** Rejected: that reimplements the framework's client side and writes into the auth app's registry by hand. It also loses the framework's deploy, smoke and probe tooling.
- **Validation in the server only, with a UI that reacts to 403/422.** Rejected: the spec requires pre-emptive UI states (greyed adminConnect items, read-only forms, locked lists), which would then need a second copy of the rules.
- **A real ConfigMap/CRD shape or GitOps simulation.** Rejected as out of scope: the owner said "all data stored in database".
- **Putting the prototype requirements into `docs/`.** Rejected by the owner's explicit instruction.

## Consequences

- One rules module keeps the server and UI consistent, and is unit-tested directly (14 tests in `tests/rules.test.ts`). The price is that browser-bundled shared code can import only `zod` and other shared code.
- The framework's portability lint bans every `as` assertion. Typed parsing per kind therefore needs a `switch` that returns union members, which is slightly verbose.
- Storing the spec as JSON text keeps the schema stable, with one migration, while the object model evolves. Queries by field are impossible, which is fine for a small data set: everything is loaded per request, capped at 500 objects.
- Prototype choices made where the docs were silent:
  - the group starts as admin;
  - anyone signed in may use Clear database and Load test data;
  - users may delete an adminRelate Worker that contains nothing (the DM-INV-23 reading);
  - Bedrock and OpenAI model ids are made up.

  These belong to the prototype only and are not design decisions for the console.
- The prototype depends on the owner's framework version pin (0.2.0-rc03). Upgrades go through the framework's `upgrade` command.

## References

- [`../2026-12-11-9.md`](../2026-12-11-9.md): the source retrospective.
- [`./SKILL-SPEC-b910871056-prototype-from-design-docs.md`](./SKILL-SPEC-b910871056-prototype-from-design-docs.md): the workflow skill that produced this layout.
- `prototype/devconsole/src/shared/rules.ts`, `src/shared/model.ts`, `src/server/routes/objects.ts`: the implementation.
- PR #9 (merged 2026-12-11).
