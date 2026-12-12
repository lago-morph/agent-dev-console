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

## Merged after an independent review (this session)

| PR | Bead | Review outcome |
|---|---|---|
| #35 docs baseline | adc-75r, adc-1g1, adc-ca2, adc-7ri | merge; five minor findings (above) |
| #36 `pkg/telemetry` | adc-kc1 | first round: fix first (URL query strings reached exported spans; a malformed OTLP endpoint fell back to `localhost:4317`); fixed, second round: merge. The endpoint error no longer echoes the value |
| #37 `test/canary` | adc-tiy.2 | first round: fix first (two joined canaries printed one canary's hex; objects reachable only from a tag were missed); fixed, second round: merge |
| #38 F0 interfaces | adc-zrd | contract matches 04 §4.1/§4.2, 05 §3, 06 §6.5; open points recorded on adc-mee |
| #39 OpenAPI | adc-m56 | endpoint inventory and kinds match; open points recorded on adc-mee |
| #40 smoke harness | adc-tiy.3 | merge; three minors fixed first (checks run with `bash -euo pipefail`; a canary check that scanned nothing fails; any user part in `GITOPS_REPO` refused, which also refuses `ssh://git@host/...`) |
| #41 cloud sandbox cluster scripts | (no bead) | first round: fix first (the IPv6 patcher loop died on its first failure; `cluster.sh` no longer stopped when `ai-sandbox-kind-image` is missing; the Docker Hub mirror could resolve tags); fixed, second round: merge. With every `ADC_*` variable unset the scripts issue the same commands as before. Not run on the owner's host |
| #42 contract suites and fakes | adc-4jv (left open) | first round: fix first (the GenerateCredential case rejected any non-ExternalSecret manifest, deciding the open PushSecret point); fixed and merged. Bead not closed: its "Done when" needs a run in the PR gate, which does not exist yet |
| #43 stubs install | adc-tiy.1 | merge; smoke 13 of 13 on the cloud sandbox cluster, re-run by the reviewer. Not run on the owner's host cluster |
| #44 stubs checked against `08` §3.3 | adc-tiy.4 | merge; stubs smoke now 28 checks, 28 PASS on the cloud sandbox cluster (re-run by the reviewer). stub-llm fix: a `delay` followed by another directive was dropped. New bead adc-tiy.5 (stub-llm `git`) waits for owner answers |
| #45 Cloudflare tunnel | adc-njl.5 (left open) | merge as code not yet proven on a host; one fix before merge (a failed token read no longer applies a Secret with an empty token). cloudflared cannot connect from the cloud sandbox |
| #46 platform NetworkPolicies | adc-njl.12 (left open) | merge; fixes before merge (controller may reach its own Service; smoke tests the namespace half of the selectors; proxy port from a variable). Run against stand-in pods only |
| #47 ArgoCD and GitOps repo | adc-njl.8 (left open) | merge as partly unproven; token traced end to end, no leak; fixes before merge (token check, smoke cleanup, git ignores host config). The push to `adc-gitops-mvp` is refused by the sandbox git proxy |

There is no CI on the repository yet (see "Push the CI workflow"); each merge rests on local
`make build lint test` and the review. `main` built, tested and linted clean at `90c231f`; later merges were checked on their branches.

## Questions raised by the F0 contracts, not decided (all recorded on adc-mee for R0)

Interfaces (PR #38):

1. `ObjectCodec.Schema` (05 §10.1) is not declared: its return type would fix a JSON Schema library the docs leave open. Adding it later breaks every codec and fake.
2. `runtime.ConnectionDesired` has no fields: 04 §4.2.8 gives none. C4 and C14 cannot build against it.
3. `pkg/objectstore` imports `pkg/runtime` for `runtime.Manifest` (as 04 §4.2.3 has it), so the generator core that AGENTS.md puts in `pkg/runtime` can never import `objectstore.Snapshot`. Where does `Manifest`, or the generator core, live?
4. Routing table: the pinned file has alphabetical key order; 06 §6.5 defines `hash` as "of everything below". With `endpoints` above `hash`, the hash input is undefined.
5. depguard shuts `pkg/contracttest` out of `pkg/runtime/kagent/inboundpolicy`.
6. `pkg/models` has no owning epic in AGENTS.md.

OpenAPI (PR #39):

7. Credential `spec.source` is omitted: 04 §4.3.1 "spec is exactly CredentialSpec" against 05 §2.0 "the id is never shown in the API".
8. Connection credential `in: query` omitted (09 A-56 open).
9. No 504: `Problem.code` has no value for a timeout.
10. A Model named `providers` is shadowed by the providers endpoint (E45).
11. Delete returns 200 with `X-ADC-Commit` (04 E8); `07` IT-API-35 says 204.
12. `Config` (E2) field names: 04 against `07` IT-API-25.
13. Provider enum is `anthropic` only (the bead); 04 §4.3.2 and 05 §3.2 keep all three in the schema.

Telemetry (PR #36):

14. Prometheus `/metrics` on :9090: 04 §3.15, E35 and §8.3 require it, the withdrawal of `telemetry.metrics.mode` in §9 points the other way. None was added.
15. Log redaction works on attribute keys only (the wording of 04 §3.15); a secret inside a logged map or header value under another key is not caught (FR-155).

Canary scanner (PR #37):

16. Line-wrapped base64 or hex is not detected (documented in its README); ref names are not scanned.

## Credentials handled

The owner supplied a short-lived GitHub token for `lago-morph/adc-gitops-mvp` in the chat. It is
stored only in the cloud sandbox at `~/.secrets/agent-dev-console/github-token` (mode 600). Read
access was checked with `git ls-remote`; write access has not been exercised.

## The cloud sandbox cluster (what it can and cannot show)

`agent-dev-console-mvp` runs as a kind cluster inside the session's cloud sandbox, installed with
the repo's own `platform/` scripts (PR #41). `platform/smoke.sh`: 109 PASS, 1 FAIL, 1 SKIP.

- **No Agent can run there.** kagent's Substrate workers need cgroup v2; the sandbox is cgroup v1
  (`FAIL WorkerPool adc-runtime/kagent-default ready`). Slices S2 and S3 need the owner's host.
- **No Cloudflare tunnel can leave it.** cloudflared's connection is refused or reset by the
  sandbox proxy. adc-njl.5 is written there but must be run on the owner's host.
- It is ephemeral: nothing on it survives the session. Evidence recorded from it says so.

## SP-40 (adc-qly)

Prepared on the sandbox Vault without a tunnel: the owner opens a Cloudflare authorize link (valid
10 minutes), authorizes the client `agent-dev-console-cs-sp40-vault`, and pastes back the address
the browser lands on. Created for it: that OAuth client in Cloudflare and the Vault auth mount
`oidc-cs-sp40/` (role `sp40`); the `vault` StatefulSet got `HTTPS_PROXY`/`NO_PROXY` env. Teardown:
`test/spikes/sp-40/cloud-sandbox.sh teardown` on branch `claude/sp40-cloud-sandbox` (not run).

## Questions raised by the contract suites (PR #42), not decided (on adc-4jv)

17. Where does the PushSecret `adc-push-<cred-id>` come from? 04 §3.5, §4.2.6 and 06 §3.1.1 say it is generated with the Credential; 04 §4.2.8 gives `GenerateCredential` only the ExternalSecrets and no other method can return it.
18. `Authenticator` has no way to set a cookie or session (no `ResponseWriter`), and `returnTo` is never returned.
19. The suite tests admin resolution through a groups claim (IT-AUTHN-05); SP-40's preparation found the owner's IdP sends no groups claim.
20. Left out for lack of a doc sentence: how often `Build` runs and what is validated on the merged tree (04 §4.2.3 vs IT-OS-09 vs IT-OS-11); create of a name that exists in the merged-into tree (IT-OS-08 names the withdrawn `ConflictError`); the error for an unknown `BaseCommit`; order of `Decision.Reasons`; `Authenticate` after login and `Logout`; all Unavailable / Timeout / Unsupported cases.

## What the owner needs to do for the plan to move

1. Push `docs/owner-review/pending/pr-gate.yml` to `.github/workflows/pr-gate.yml` (adc-0qg). F0 cannot close without the gate (adc-4jv, adc-mee wait for it), and every component epic waits for F0.
2. Answer the contract questions 1–4 and 7 above before R0 (adc-mee): they change interfaces that C1–C15 build on.
3. SP-40 sign-in (3 minutes, live).
4. On the host: run `platform/up.sh` after PR #41, the stubs install, and the tunnel (adc-njl.5).

## Owner decisions raised by the platform work (C11), not decided

A. **A Runtime Agent can reach kagent's A2A port through Substrate's egress gateway** (adc-njl.12). The policy `kagent/adc-kagent-a2a` admits `atenet-egress` (`ate-system`) to `kagent-controller:8083`, because runtimes reach the controller only through it (SP-03) and 8083 is the controller's only port (A2A, control plane, MCP). So a Runtime Agent can POST to another Agent's A2A path with a forged identity JWT (kagent accepts unsigned ones, SP-05). `04` T-10 / T-17 / R-03 do not anticipate it. It cannot be narrowed with a NetworkPolicy; it needs a layer-7 rule on Substrate's gateway or a kagent change. Accept for the MVP, or mitigate?
B. **Who creates the namespace `adc-system`**: `platform/netpol/install.sh` creates it when missing; `04` §9.5 step 2 says `helm install adc` does (recorded on adc-b82).
C. **Tunnel origin port**: the bead says the tunnel forwards to `adc-edge` on port 80 (as the spike did); `04` §9.1 shows `adc-edge` with `listenerPort: 8443` (recorded on adc-b82). The tunnel `agent-dev-console-mvp` exists in Cloudflare with port 80.
D. **cloudflared belongs to the platform** (bead, `04` §9.5 step 1), so the chart must set `ingress.cloudflareTunnel.enabled=false` (`04` §9.1/§9.2 have the chart own it).
E. **ArgoCD API server kept** (ClusterIP only, with `argocd-initial-admin-secret`); declarative sync does not need it.
F. **Proxy pod label** `app.kubernetes.io/name=adc-inbound-proxy`, proposed to C7 on adc-vg1; the NetworkPolicies depend on it.
G. **stub-llm `#script:http`**: `08` §3.3 names a Connection; the stub takes a base URL and adds no gateway header. And the questions of adc-tiy.5 (`#script:git`).

## Session decision: adc-njl.6 started although adc-njl.5 is open

adc-njl.6 (DNS) depends on adc-njl.5 (tunnel) in the bead graph. The tunnel's code is merged and the
tunnel exists in Cloudflare; only its connected run on the owner's host is outstanding. adc-njl.6 was
started on the cloud sandbox cluster on that basis. Undo: nothing to undo; its PR says what was not
verified.

## To re-run on the owner's host (nothing below has run there)

| What | Command | Want |
|---|---|---|
| Platform with the PR #41 script changes | `platform/up.sh`, `platform/smoke.sh` | as before PR #41 (no `ADC_*` variable set) |
| Tunnel (adc-njl.5) | `platform/tunnel/install.sh`, `platform/tunnel/smoke.sh` | 14 PASS; expect "tunnel exists", "ingress rules already set" |
| ArgoCD (adc-njl.8) | token in `~/.secrets/agent-dev-console-mvp/github-token`; `platform/argocd/install.sh`, `smoke.sh` twice | ALL PASS, incl. push, sync, prune, delete |
| NetworkPolicies (adc-njl.12) | `platform/netpol/install.sh`, `netpol/smoke.sh`, then a real Agent call | 24 PASS; the Agent still works |
| Stubs (adc-tiy.1, .4) | `test/stubs/deploy/install.sh <context>`, `smoke.sh <context>` | 28 of 28 |
| DNS and wildcard certificate (adc-njl.6) | tunnel first, then `platform/net/install.sh`, `platform/net/smoke.sh` | 46 PASS, ALL PASS (the tunnel check has never passed anywhere) |

## DNS (adc-njl.6, PR #48, merged `505db1c` after an independent review)

Sandbox result: `net/smoke.sh` 45 PASS, 1 FAIL (request through Cloudflare and the tunnel answers 530:
cloudflared cannot connect from the sandbox). One earlier run also failed the older staging-certificate
check twice (certificate not Ready in time); no cause found, the rerun passed. Bead left open: its
"Done when" needs the host run. The full platform smoke and the stubs smoke were not re-run after the
review fixes (before them: 190 PASS / 11 FAIL / 0 SKIP, all sandbox limits; stubs 28 of 28).

Review findings fixed before merge: CA export ran before two consumer namespaces existed (fresh cluster
would fail the smoke); "record removed from Cloudflare" passed on a failed API call; restart after a
key change was not crash-safe; install now refuses `set -x`.

Cloudflare: no permanent record created or changed; zone listing identical (17 records) before and
after. `adc.shareplay.com` / `adc-api.shareplay.com` do not exist yet (they appear when C9's routes are
accepted on `adc-edge`).

**Hazard, acted on:** external-dns runs with `policy=sync` and owner ids `adc-mvp-external` /
`adc-mvp-internal`. Two live clusters with the same ids delete each other's records. The sandbox
cluster's `external-dns-external` is therefore scaled to 0 (a rerun of `net/install.sh` there starts it
again). Only one cluster at a time may run it; the README says so.

Decisions to review (none decided by the owner):

H. External exclude filter is `int.shareplay.com`, wider than the bead's "internal zone".
I. `net/install.sh` runs `gateway/install.sh crds` when the Gateway API CRDs are missing (net precedes
   gateway in `AREAS`); the alternative is reordering `AREAS`.
J. `net/install.sh` creates `adc-system` if missing (see B) and waits up to 10 minutes for the
   Let's Encrypt production certificate; the limit is 5 per week for the same names, one per rebuild.
K. external-dns (and MetalLB, cert-manager) images run by chart tag, not by the digest in
   `platform/versions.yaml`; BIND is by digest.
L. The tunnel check uses a throwaway name and expects cloudflared's catch-all 404: it proves the path
   to cloudflared, not on to `adc-edge`.
M. Names and the BIND Service IP (10.96.0.53) are hardcoded; no settings file.
N. The foreign-owner skip (`adc-dev-*` records) was not exercised: the zone holds no such record.
