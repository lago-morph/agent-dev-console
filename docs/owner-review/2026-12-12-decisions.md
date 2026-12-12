# Decisions taken without the owner, 2026-12-12 (for review)

The owner asked the orchestrating session to decide anything reversible and to
record it here. Each entry says what was decided, why, and how to undo it.
Nothing here is final: change an entry by telling the lead; the "Undo" column
says what that costs.

## Answered by the owner in this session

| Question | Answer |
|---|---|
| May the session merge its own PRs after checks and an independent review? | Yes. |
| Create the GitOps repo? | Yes, private, in `lago-morph`: `lago-morph/adc-gitops-mvp` (created). |
| SP-40 sign-in from the phone when a Vault is reachable from the cloud sandbox? | Yes, one push notification with the link. |
| Hostnames under `shareplay.com` | May be registered freely (the zone is used only for dev projects). |

## Merges

All 18 open PRs (#16–#33) were merged to `main` with merge commits, stacked PRs
retargeted to `main` in stack order. Five needed a conflict resolution, all
additive (both sides kept):

| PR | File | Resolution |
|---|---|---|
| #27 | `docs/README.md` | kept the G1 wording of the `09` row and added the `10` row from #21 |
| #30, #31, #32, #33 | `platform/README.md` | both sides' sections kept; section order tidied afterwards in a follow-up PR |

## Owner-decision bead adc-njl.1 (MVP cluster names)

Recorded as comments on `adc-njl.1` and `adc-njl`; bead closed.

| # | Decision | Why | Undo |
|---|---|---|---|
| 1 | Console host `adc.shareplay.com` | the bead's proposal; one label, covered by the universal edge certificate | change tunnel route, DNS record, OIDC redirect, Helm value |
| 2 | External Endpoint host `adc-api.shareplay.com` | the bead's proposal | as 1 |
| 3 | Internal zone `mvp.int.shareplay.com` (proposal B), wildcard `*.mvp.int.shareplay.com`, internal base URL host `adc-api.mvp.int.shareplay.com` | keeps the MVP cluster's names and ACME challenge record apart from the dev cluster's `int.shareplay.com`; a third cluster now exists in the cloud sandbox | re-run the DNS and certificate scripts with another zone |
| 4 | MVP Vault not exposed through the tunnel | the bead's proposal (00 §21.2, §19.1); a temporary tunnel host is allowed for the SP-40 capture only | add a tunnel host and the OIDC client |
| 5 | Namespaces `adc-system` and `adc-runtime` | the bead's proposal; the merged platform scripts already default to them | Helm values |
| 6 | New console login client `agent-dev-console-mvp-console`, redirect `https://adc.shareplay.com/auth/callback` | the "existing client" of 00 §22.2 could not be identified | delete the client, point the console at another |
| 7 | GitOps repo `lago-morph/adc-gitops-mvp` (private); commit author `adc-console-bot` / `adc-console-bot@noreply.invalid` | the bead's proposal; repo approved by the owner | rename or delete the repo; change the Helm value |
| 8 | Keep the current account-wide Cloudflare API token | a narrower token is an owner account action | issue a zone-limited token and replace the Secrets |

## Still owed by the owner

| Item | Needed for |
|---|---|
| Fine-grained GitHub token for `lago-morph/adc-gitops-mvp` (Contents read/write, that repo only) | adc-njl.8 on the owner's host; the console's git identity in Vault |
| **Push the CI workflow (adc-0qg).** GitHub refuses workflow files from this session's credential (no `workflow` scope). The finished file is `docs/owner-review/pending/pr-gate.yml`: copy it to `.github/workflows/pr-gate.yml`, push, open a PR, and check its first run (never run so far; locally actionlint, golangci-lint v2.16.0, web lint, helm lint, go test and vitest pass). Its choices: lint and test only (no `make build`), `DOCKER=1` so the Makefile keeps the pins, path filter in a `changes` job, docs-only PRs skip the gate, `pull_request` trigger only, no `-race` yet (needs a Makefile hook). | F0 PR gate; until then PRs are checked by running `make lint test` locally |
| One sign-in with Sign in with Cloudflare during the SP-40 capture | adc-qly, then adc-az3 and the Runtime Adapter core |
| The open items of `09` §A (A-49…A-62, Q-60…Q-64) and the spike items without a register id (SP-12, SP-17, SP-18, SP-21, SP-34, SP-40 admin role) | see the table "Provisional defaults" below once work reaches them |

## Further decisions

| Decision | Why | Undo |
|---|---|---|
| **MVP test cut list (adc-nrh) taken as the working test plan, provisionally.** The bead asked for the owner's OK before merge; the owner asked for the PRs to be merged, #21 among them. Bead closed with a comment that says the OK is provisional and not the owner's words. PR #21 questions b–d are defaulted to what `docs/10` says as merged: Playwright UI tests in their own path-triggered stage, spike suites never gate, traceability and MVP-should exit criteria dropped. | It blocked the docs baseline, and through it the F0 contracts and every component epic. | Edit `docs/10-mvp-test-plan.md`; add the tests to the owning epics. |
| **ADR status (adc-75r step 3): statuses unchanged;** `docs/README.md` records that the Proposed ADRs are the build baseline as they stand. | The smaller of the two options the bead names; no ADR text changes. | Mark the ADRs accepted, or revise them. |
| **A kind cluster `agent-dev-console-mvp` is being stood up inside the cloud sandbox** (tools installed there; AGENTS.md's host rules are for the ai-sandbox host). It is ephemeral and separate from the owner's clusters. | The owner allowed it; it lets the platform beads be exercised. | It disappears with the session; Cloudflare records it creates are named so they can be found and deleted. |
