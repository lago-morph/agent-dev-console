# test/acceptance: acceptance-only checks of the MVP

The checks of `docs/10` §7 item 4 (and the real GitHub delivery of item 6) that no slice smoke
set runs (epic ACC adc-cqp; beads adc-cqp.2, adc-cqp.3). Each file of `checks/` names the AC
rows it covers; UI-only parts stay with the C6 component tests and the owner's manual checklist
(`docs/install/acceptance-owner-checklist.md`).

| Check | AC rows |
| --- | --- |
| `10-models` | AC-MODEL-01; AC-MODEL-02 (API); AC-MODEL-14 (manifests) |
| `20-credentials` | AC-CRED-22 (API); AC-CRED-21 (API: values in the Generate format, stored and displayed) |
| `30-kind-defaults` | AC-PERM-32 (install variant K by `helm upgrade`, then back) |
| `40-models-check` | AC-MODEL-17 (variant M (m1)-(m4) against the pre-upgrade hook `adc-models-check`) |
| `50-gitops-history` | AC-GITOPS-15 (formerly AC-NEUT-01) over every commit since the fresh install (`gitops_history.py`); no Secret manifest (AC-CRED-13) |
| `60-calls` | AC-ENDPOINT-31 (standard install, both sides, bearer, open and webhook); AC-ENDPOINT-35; AC-MODEL-14 (requests) |
| `70-github-webhook` | AC-ENDPOINT-37: one real GitHub delivery (hook created with the host's `gh` login, deleted again) |

## Run

From the repository root, with the release on the S1 overlay (the checks log in through
`mock-oidc`, like the slice checks) and the S3 fixture in place (`60-calls` and
`70-github-webhook` use it; run them after slice 3 and before `test/smoke/cleanup-s3.sh`).
Two checks run `helm upgrade` and restore the values given in `ACC_VALUES`: hold the MVP
cluster lock.

```sh
C=kind-agent-dev-console-mvp
flock -o /home/claude/orch/mvp.lock env CONTEXT=$C \
  GITOPS_REPO=https://github.com/lago-morph/adc-gitops-mvp.git NAMESPACE=adc-system \
  CONSOLE=deployment/adc-console PROXY=deployment/adc-inbound \
  ACC_VALUES="charts/adc/ci/values-mvp.yaml test/smoke/s1/values-smoke.yaml" \
  test/acceptance/run.sh            # or: run.sh 10-models 50-gitops-history
```

Needs `bash`, `kubectl`, `helm`, `git`, `curl`, `jq`, `yq` (v4), `python3` with PyYAML, and the
host's `gh` login (for `70-github-webhook`; `ACC_GITHUB_REPO` overrides the repository). Output:
the checks' lines, `PASS <check> (<s>)` or `FAIL <check> (exit <n>, <s>)` per check, then
`ACCEPTANCE CHECKS PASS|FAIL`. Exit status 0 all passed, 1 a check failed, 2 an input is
missing. Objects get a per-run suffix and are deleted again. No value is printed: Credential
values are canaries or generated, compared by hash, and piped.

`demo.sh <context>` (not a check) creates the demo Worker `demo` with Model `demo-haiku` (the
real Anthropic key from `~/.secrets/claude-api-key`) and Endpoint `demo-api` for the owner's
manual session, and leaves them in place.

`connections.sh <context> create|prove` (not a check; bead adc-cqp.6) creates the first
Connections of `00` §9 from the owner's tokens T1-T4 (`~/.secrets/agent-dev-console-mvp/`, read by
path, never printed; `create` as alice, so on the S1 overlay) and adds them to the Worker `demo`;
`prove` needs no console session: one real call per Connection by the demo Runtime Agent and the
read-only push refusal of AC-GITREPO-15, then `CONNECTIONS PASS|FAIL`.

The canary check on the final state is the harness's: `make -C test canary ...`
(`test/smoke/README.md`).

## The whole acceptance run (docs/10 §6.3, §7; order of the R2 notes on adc-cqp)

1. Fresh platform (`platform/README.md`, "Rebuild"), the test stubs, the images.
2. `test/smoke/install-s1.sh` (empties `console/` in the GitOps repo, installs with the S1
   overlay), then `make -C test smoke SLICE=1`, `SLICE=2`, `SLICE=3`, `SLICE=4`.
3. `test/acceptance/run.sh` (all checks).
4. `test/acceptance/demo.sh`, `test/smoke/cleanup-s3.sh`, then `helm upgrade` with `values-mvp.yaml` alone.
5. `make -C test canary` on the final state.
6. The owner's manual checks (`docs/install/acceptance-owner-checklist.md` §2).
