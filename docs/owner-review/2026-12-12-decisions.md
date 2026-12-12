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
| **Docs baseline is `00e3e90`** (PR #35, merged after an independent review; adc-75r closed). Drift edits: `04` §2 (C6/C7 are generator libraries, no controller-runtime; 00 §19.5), notes in `04` §9.3 / `07` / `08` that the MVP goes on a fresh cluster (00 §22.3), `10` §7 reason for dropping `08` criterion 12. | adc-75r | Change the line in AGENTS.md; revert the edits. |
| **G1 beads adc-1g1, adc-ca2, adc-7ri closed** after PR #35 replaced the "blocked" rows of `docs/10` with the spike results; parts that wait for an owner item name it (A-49…A-62, Q-60…Q-64). | Their "Done when" | Reopen the beads. |
| **C10 decomposed** (adc-r5c closed): adc-tiy.1 stubs on a named context, adc-tiy.2 canary scanner, adc-tiy.3 smoke harness `make -C test smoke`, adc-tiy.4 stubs checked against `08` §3.3. | The epic became ready | Edit or close the beads. |

## Review findings left as they are (minor, from the independent review of PR #35)

- `docs/README.md` says the Proposed ADRs are the build baseline "pending the owner's review"; it is this session's decision, not the owner's.
- `docs/10` §7: AC-INST-10 stays dropped although the old reason (AWS profile) was wrong; its certificate checks are in none of items 1, 2, 6. Owner to say whether AC-INST-10 comes back.
- `docs/10` §6.2 S3 names A-51 and A-52 as waiting parts although the S3 smoke set has no such checks; §6.1 C7 does not name A-50 and Q-62.
- `docs/04` §2 says envtest is only for the golden dry-run; `10` §2 also uses it for CredentialStore and RBAC.
- `04` §2 says Go 1.24+ and module `github.com/<org>/adc`; AGENTS.md and go.mod say Go 1.27 and `github.com/lago-morph/agent-dev-console`. Not changed.

## Questions raised by the work, not decided

C10 (recorded on adc-tiy):

1. Who makes `echo-{a,b,c}.test` and `stub-llm.test` resolve on the MVP cluster, or do slices use the Service names in `adc-stubs`?
2. Must `stub-llm` serve HTTPS behind the private CA (06 V-42 open)? Today plain HTTP.
3. Does the canary check cover only the `CANARY-` form (`docs/10` §4) or also the real Anthropic key, GitHub tokens and Generate values (`08` §2.3)?
4. Canary logs from `kubectl logs` or from Loki?
5. Which credential clones the private GitOps repo for the canary check?
6. May adc-tiy close on self-tests plus the stubs smoke alone (no console on the cluster until S1)?

Left from the bead close-out:

- adc-6qj.1 (dev cluster): the owner's first Vault OIDC login, the `sub` check, turning verbose logging off and the root-token decision are missing. Blocks nothing open.
