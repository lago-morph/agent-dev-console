# MVP acceptance report (epic ACC adc-cqp, bead adc-cqp.5)

Report against the MVP exit criteria of `docs/10` §7, for one release candidate, run on
2026-12-14/15 on the freshly rebuilt MVP cluster `agent-dev-console-mvp`. Each criterion is
**PASS**, **FAIL** or **OWNER** (waiting on the owner: a manual check, a token, or a waiver).
**Accepted by the owner on 2026-12-16** (see [Owner sign-off](#owner-sign-off)).

## Release candidate

| Item | Value |
| --- | --- |
| Commit | `main` at `3e54aae` (PR #189); the console and proxy images were built from `fe3f607`, whose code is the same (#188 and #189 changed only docs, `values-mvp.yaml` and `platform/README.md`) |
| Chart | `charts/adc` version `0.0.0` (appVersion `0.0.0`), release `adc` in `adc-system`, values `charts/adc/ci/values-mvp.yaml` (revision 16 at the end of the run) |
| Console image | `adc-console:dev`, image id `sha256:fb6a748d60ab725b9dc8c294eae6758d2b5b31f4c8d0ff951ab41fc9e8933a5e` (on the node after `kind load`: `sha256:6fb33f4dd7f196e7b17d70a21c4d1a73ddd9be0d05bafa32056da4969375700c`) |
| Proxy image | `adc-inbound-proxy:dev`, image id `sha256:9e2c7b985a3407f19f5316946b3626689c02ba5382add360caa556ebfae04d57` (on the node: `sha256:36a560e84eedbf65122f2821b1f1baa571a7c9f920829f7423511bbc165e3fec`) |
| Harness image | `10.96.200.10:5000/adc-harness@sha256:7582838a5ff5ac511e320844e9d66f40d7eb24658c98e4022c505454e7c27338` (the `status.workloadImage` of every Runtime Agent) |

Images are kind-loaded or in the in-cluster registry; publishing to GHCR is not required by §7
(R3 decision 5).

## Criteria

### 1. Fresh install: PASS

`platform/up.sh` from nothing (cluster deleted, Vault keys file moved aside): exit 0 in 26m15s;
`platform/smoke.sh` **PLATFORM PASS** on the first run (221 PASS, 0 FAIL, 2 SKIP: the console and
proxy log lines of the collector smoke, before the chart exists); `up.sh` again changed nothing.
This also proves the S2 seam fixes and the S4 collector paths (R2 note). New OAuth client
`8d935dfbadfbba48989b1a497cdc2657` in `values-mvp.yaml` (PR #189). Then
`test/smoke/install-s1.sh` emptied `console/` in the GitOps repo and installed the chart (161 s);
S1 `10-install` checks AC-INST-01 and AC-INST-06 on it.

### 2. One automated run passes: PASS

On that install, in the R2 order, one run each:

| Slice | Checks | Result |
| --- | --- | --- |
| S1 | 10-install, 20-auth, 30-objects, 40-credentials, canary | PASS (237 s) |
| S2 | 10-worker, 20-egress, 30-gitrepo, 40-models, canary | PASS (430 s) |
| S3 | 10-setup, 20-reach, 30-reject, 40-calls, 50-webhook, 60-disable, 70-console-down, canary | PASS (215 s) |
| S4 | 10-trace, 20-logs, canary | PASS (16 s) |

### 3. Spike-dependent checks: PASS

Folded into the slice checks with the results of their G1/G2 beads (R3 gap 3); all passed above.

### 4. Acceptance-only checks: PASS

`test/acceptance/run.sh` (PR #190) on the same install after S4: **ACCEPTANCE CHECKS PASS**
(279 s).

| AC | Result | Evidence |
| --- | --- | --- |
| AC-MODEL-01 | PASS | `10-models`: one commit by `sub-alice`, the ConfigMap holds exactly provider, model id, API endpoint, credential reference, `maxTokens` and the flags; bob sees it with Admin connect. Greyed picker: C6 component tests |
| AC-MODEL-02 | PASS | `10-models`: 13 invalid Models refused with field errors (409 for the taken name), no commit; the valid `cacheTTL: 1h` Model accepted |
| AC-MODEL-13 | PASS | the Model form: C6 component test `web/src/forms/model.test.tsx` (IT-UI-19), green in the PR gate on `3e54aae`; the catalog it reads, `/api/v1/models/providers`, is checked by `40-models-check` |
| AC-MODEL-14 | PASS | `10-models`: no empty key in any Model ConfigMap or generated ModelConfig; `60-calls`: the inference requests of a sync and a streaming call carry no `temperature`, `top_p`, `top_k` |
| AC-MODEL-17 | PASS | `40-models-check`: (m1), (m2), (m4) fail; the hook Job names the Model and the model id, field or value (e.g. `Model fable-… uses model id anthropic/claude-fable-5-2, which the new values remove`); `adc-config` and the GitOps HEAD unchanged; (m3) succeeds and `promptCaching` is no longer offered |
| AC-WORKER-22 | PASS (owner) | manual check 4 on the demo Worker, 2026-12-16; the URL column was off-screen on a narrow window, fixed by PR #209 (URL list) and PR #211 (phone layout) |
| AC-CRED-21 | PASS | API part in `20-credentials` (values in the Generate format stored, displayed equal, different); the Generate button: C6 `web/src/forms/credential.test.tsx` (IT-UI-10, IT-UI-31) |
| AC-CRED-22 | PASS | `20-credentials`: six inline-Credential creates (Endpoint and Model; nested object, `value`, `generate`) refused with 422 `validation` and a field error, no commit, no Credential (the AC says 400: decision 1 of `docs/owner-review/2026-12-14-orch/adc-cqp.md`); the two choices per field: C6 `web/src/components/credentialslot.test.tsx` (IT-UI-30) |
| AC-PERM-26 | PASS (owner accepted) | C6 `web/src/components/permissions.test.tsx` (IT-UI-02) green; the owner accepted the MVP on 2026-12-16 without the manual admin-list round trip (manual check 5) |
| AC-PERM-32 | PASS | `30-kind-defaults`: under variant K bob creates a Credential and an Endpoint (flags unset, both sides), Model / Connection / GitRepository get 403 `adminOnlyKind`; after the restore his Endpoint create gets 403 `adminOnlyKind`, the earlier objects keep their flags and he can still edit them |
| Permission matrix unit test | PASS | `pkg/authz/matrix_test.go` with `pkg/authz/testdata/policy/matrix.yaml`, in the PR gate's "Lint and unit tests" on PR #189 (`3e54aae`) |
| AC-GITOPS-15 (formerly AC-NEUT-01) | PASS | `50-gitops-history` (then named `50-neutrality`): 205 commits since the fresh install, 326 manifests, no problem |
| AC-ENDPOINT-31 | PASS (standard install) | `60-calls`: bearer, open and webhook calls on both sides (external through Cloudflare and the tunnel), each trace has proxy, then `adc-ingress`, then the Runtime Agent's span; exactly one proxy line and one `adc-ingress` line per call. Install variant R: not run (R2 note) |
| AC-ENDPOINT-35 | PASS | the four 1.0 methods in S3 `40-calls`; `60-calls`: a push-notification config accepted, the pre-1.0 method name gets `-32601` and starts no run, no pre-1.0 name in `web/src`, `api/openapi.yaml`, `docs/install` |

### 5. Secret hygiene: PASS

The canary check is clean on the final state (after `cleanup-s3.sh` and the install on
`values-mvp.yaml` alone) and at the end of each slice. AC-CRED-13: canary scans plus
`50-gitops-history` (no Secret manifest in any commit). AC-ENDPOINT-32: S3 `50-webhook`.

### 6. Manual checklist: PASS (owner sign-off 2026-12-16)

| Item | Result |
| --- | --- |
| Sign in with Cloudflare as admin | PASS: the owner worked in the console signed in through Cloudflare as admin, 2026-12-15/16 |
| Non-admin view with greyed controls (AC-PERM-26) | PASS (owner accepted without the manual round trip; unit test IT-UI-02 green) |
| Form rules and dark mode (AC-UI-07, AC-UI-08) | PASS: seen by the owner 2026-12-15/16 (URL-field label fixed during the session) |
| Endpoint URLs and the Model URL note (AC-WORKER-22) | PASS: owner on the demo Worker, after PRs #209 and #211 |
| One call from the internet through the tunnel | PASS: S3 external calls, `60-calls` external calls and the GitHub delivery |
| One real GitHub webhook delivery (AC-ENDPOINT-37) | PASS: `70-github-webhook`, hook on `lago-morph/adc-gitops-mvp` to `https://adc-api.shareplay.com/s3-hook/s3-w-s3-stub`, GitHub's ping delivery `3859705111324393472` answered 202 `{"taskId": …}`, hook deleted |

### 7. No open defects of severity 1 or 2: PASS

Open beads besides ACC's own: adc-6qj.30 (P3, spike scripts) and adc-njl.18 (P3, found here:
platform smoke scripts leave `kubectl port-forward` processes that hold the MVP cluster lock;
test tooling only).

## Parts the slices left out (all ACCEPTED in the slice logs), for the owner to waive

AC-EGRESS-04 Anthropic non-inference path; AC-EGRESS-08 (b) as the sandbox's own view;
AC-MODEL-18 with Substrate's `atenet-egress` as the source (Tempo part with S4); AC-ENDPOINT-08
(d); AC-ENDPOINT-15 / -32 / -31 in install variant R. (The read-only half of AC-GITREPO-15 now
passes: First Connections below.)

## First Connections (`00` §9; bead adc-cqp.6): PASS

With the owner's tokens T1-T4 (checklist §1), `test/acceptance/connections.sh <context> create`
(as alice, on the S1 overlay for about one minute, then `values-mvp.yaml` again) created these
objects and added them to the demo Worker `demo`. `connections.sh <context> prove` then made one
real call per Connection from the Runtime Agent `demo-demo-haiku` (the real Haiku model runs the
command in its shell; the script checks the answer against GitHub): **CONNECTIONS PASS** on
2026-12-15.

| `00` §9 Connection | Console objects | Real call by the agent | Result |
| --- | --- | --- | --- |
| Git provider, read-only git | GitRepository `adc-gitops-ro` (`lago-morph/adc-gitops-mvp`, basic, Credential `github-ro-token` = T1) | clone with the generated instructions | PASS: clone HEAD `6cb7c88` = GitHub's main |
| Git provider, read-only API | Connection `github-repo-ro` (`api.github.com`, GET on `/repos/lago-morph/agent-dev-console` and `/repos/lago-morph/adc-gitops-mvp`, T1) | `GET /repos/lago-morph/agent-dev-console` | PASS: 200, `full_name` matches |
| Issues, read-only | Connection `github-issues` (GET `/repos/lago-morph/agent-dev-console/issues`, Credential `github-issues-token` = T2) | list issues | PASS: 200, latest #192 as `gh` reports |
| CI/CD | Connection `github-actions` (GET and POST `/repos/lago-morph/agent-dev-console/actions`, Credential `github-actions-token` = T3) | list workflow runs | PASS: 200, 155 runs |
| Container registry, read-only | Connection `ghcr` (`ghcr.io`, GET `/token`, `Basic {{value}}`, Credential `ghcr-read-token` = base64 of `ghcr:<T4>`) | registry login: `GET /token?service=ghcr.io&scope=repository:lago-morph/agent-dev-console:pull` | PASS: 200 and a registry token (no `lago-morph` package exists to pull, so login only) |

**AC-GITREPO-15, read-only half: PASS.** In the same conversation the agent ran `git push origin
HEAD:refs/heads/acc-ro-095253` in its clone: refused by GitHub through the derived egress
(`remote: Write access to repository not granted.`, non-zero exit), and `git ls-remote` shows no
such branch.

The demo Worker can now, besides answering on `demo-api`: read both repositories' metadata and
contents through the GitHub API, clone and read the GitOps repository, list the issues and pull
requests of `agent-dev-console`, list (and trigger) its Actions workflow runs, and log in to GHCR.
Decisions: `docs/owner-review/2026-12-14-orch/adc-cqp.6.md`.

## Demo objects for the manual session

Created by `test/acceptance/demo.sh` and left in place: Worker `demo` with Model `demo-haiku`
(Anthropic `claude-haiku-5-5`, the real key as Credential `demo-anthropic-key`; it answered
`PONG`) and Endpoint `demo-api` (bearer-token on Credential `demo-token`, both sides):
`https://adc-api.mvp.int.shareplay.com/demo-api/demo-demo-haiku` and
`https://adc-api.shareplay.com/demo-api/demo-demo-haiku`. Since adc-cqp.6 the Worker also has the
Connections `github-repo-ro`, `github-issues`, `github-actions`, `ghcr` and the GitRepository
`adc-gitops-ro` (above). The install is on `values-mvp.yaml`.

## Owner sign-off

On 2026-12-16 the owner declared the MVP done ("I think we can call the mvp done."): this
report is accepted and every criterion above is PASS. Changes made during the owner's session
and deployed to the MVP cluster: Worker session viewer (epic adc-f2v.4, PRs #200, #201, #207,
#208), Endpoint URL list (PR #209), Credentials adminConnect by default (PR #210, `00` §30),
phone-width layout (PR #211).
