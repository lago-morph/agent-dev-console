# test/smoke: slice smoke harness

Runs the smoke set of one slice (`docs/10` §6.2) against a named kube context,
prints `PASS` or `FAIL` per check and ends with the canary check (`docs/10`
§4). The harness is epic C10 (bead adc-tiy.3); the checks are written by the
slices S1–S4 and live in `test/smoke/s<n>/`.

## Run a slice

From the repository root (needs `bash`, `kubectl`, `git` and `go` on `PATH`):

```sh
make -C test smoke SLICE=<n> CONTEXT=<ctx> \
  GITOPS_REPO=<url or path> NAMESPACE=<ns> CONSOLE=<workload> PROXY=<workload> LOGS=kubectl
```

Every variable is required and none has a default:

| Variable | Meaning |
|---|---|
| `SLICE` | 1, 2, 3 or 4: the checks of `test/smoke/s<n>/` |
| `CONTEXT` | the kube context. Must be `kind-agent-dev-console-<name>` (AGENTS.md host rules); any other context is refused |
| `GITOPS_REPO` | the GitOps repo of that install, a URL or a local path, as `git clone` takes it. The clone uses the git credentials of the caller; the harness stores and prints none, and refuses a URL with a user part before the host (`https://<user>@<host>/...`, `https://<token>@<host>/...`, `ssh://git@<host>/...`) |
| `NAMESPACE` | the namespace of the two workloads below |
| `CONSOLE` | the `adc-console` workload, as `kubectl logs` takes it: `<type>/<name>`, for example `deployment/<name>` |
| `PROXY` | the Inbound Auth Proxy workload, same form |
| `LOGS` | where the logs for the canary check come from. Only `kubectl` exists: the logs of the pods that run now, all containers (`kubectl logs <workload> --all-pods --all-containers`). Logs of pods that were replaced during the run are not in it. Logs of previous container instances (`kubectl logs --previous`, for example of a pod in CrashLoopBackOff) are not scanned either |

The values of the MVP install are not written here: the repo and the namespace
are in the owner decision adc-njl.1, the workload names come with the chart
(C9, adc-b82).

Output: what the checks print, one line `PASS <check>` or `FAIL <check> (exit
<status>)` per check, the canary check, then the result with the elapsed time:

```
PASS 10-login
FAIL 20-create-agent (exit 1)
PASS canary check
SLICE 1 FAIL (elapsed 212s)
```

All checks run, also after a failure, and the canary check always runs. There
is no time limit: `docs/10` §3 gives a budget (about 15 minutes per slice), so
the elapsed time is printed and nothing is aborted.

| Exit status of `run.sh` | Meaning |
|---|---|
| 0 | every check and the canary check passed |
| 1 | a check failed, a canary was found, or the canary check could not be done (clone, logs or scanner failed, or there was nothing to scan: a GitOps repo without commits, or empty logs of a workload) |
| 2 | a variable is missing or wrong, or the slice has no checks; nothing was run |

`make` itself exits 2 for both failures; the last lines say which it was.

The harness never changes the current kube context: every `kubectl` call
passes `--context`.

## The canary check on its own

```sh
make -C test canary CONTEXT=<ctx> \
  GITOPS_REPO=<url or path> NAMESPACE=<ns> CONSOLE=<workload> PROXY=<workload> LOGS=kubectl
```

Same variables (no `SLICE`), same exit status. It makes a full clone of the
GitOps repo (`git clone --mirror`: every ref), gets the logs of the two
workloads, builds the scanner `test/canary` and runs it over both. A match is
one line of the scanner (see `test/canary/README.md`; the value is never
printed), then `FAIL canary check (...)`. A check that scanned nothing does
not pass: a GitOps repo without commits, or empty logs of one of the two
workloads, is a FAIL. The clone and the logs are in a
temporary directory that is removed at the end.

## Add a check to a slice

A check is one file `test/smoke/s<n>/<name>.sh`:

- The runner runs every `*.sh` file of the directory with `bash -euo pipefail`
  (you cannot forget it: a command that fails anywhere in the file, also the
  first of a pipe, or an unset variable, fails the check; write `|| true` or
  an `if` where a failure is expected), in the order
  of the file names (byte order), so start the name with a number:
  `10-login.sh`, `20-create-agent.sh`. The name without `.sh` is the name in
  the `PASS` / `FAIL` line.
- The check passes if the file exits 0 and fails otherwise. Print what helps to
  understand a failure (got and want); the runner shows the output as it is.
  Never print a secret value.
- It gets the context as `SMOKE_CONTEXT` and the two helpers from
  `$SMOKE_LIB`. Use `k` for every kubectl call and do not call `kubectl`
  directly, so that the context is always named.
- No fixed `sleep`: wait with `wait_until` (`docs/10` §2).
- Do not end a pipe with `grep -q`: it exits at the first match, the command in front gets
  SIGPIPE, and under `pipefail` the pipe fails although it matched (seen on `s3/40-calls`,
  2026-12-14). Write `grep -F ... >/dev/null`, which reads all of its input. The same holds
  for `head -1` (seen on `s1/10-install`, 2026-12-15): write `sed -n 1p`.
- Checks do not depend on the directory they are started from.
- A slice directory without a `*.sh` file is an error, not a pass.

```sh
#!/usr/bin/env bash
# S1: the console Deployment becomes available.
# shellcheck source=SCRIPTDIR/../lib.sh
. "$SMOKE_LIB"

available() {
  [ "$(k -n "$NS" get deploy "$NAME" -o jsonpath='{.status.conditions[?(@.type=="Available")].status}')" = True ]
}
wait_until 120 available
```

Helpers (`lib.sh`), only these two:

| Helper | What it does |
|---|---|
| `k <kubectl arguments>` | `kubectl --context "$SMOKE_CONTEXT" ...` |
| `wait_until <seconds> <command> [<argument>...]` | runs the command about once a second until it succeeds or `<seconds>` have passed; then it returns 1 with a line on standard error. The command can be a function of the check |

Anything more (the Synced / Ready wait of `08` §2.3, a console API client, a
telemetry query) is added under `test/smoke` by the slice that first needs it.

## Slice 1 (console to git)

The checks are `s1/10-install`, `s1/20-auth`, `s1/30-objects` and `s1/40-credentials`
(`docs/10` §6.2 row S1; each file names the AC rows it covers). They talk to the console's API
at its external URL (the hostname of HTTPRoute `adc-console`, through the tunnel) with the
client in `console.bash` (also needs `curl` and `jq`), read the GitOps repo with `git`, and
read Vault only through ESO (a probe ExternalSecret in namespace `adc-smoke-s1`). Every object
they create has a per-run suffix and is deleted again; the namespace `adc-smoke-s1` is removed.

Logins: the S1 install signs in against the test IdP `mock-oidc` (`test/stubs/mock-oidc`;
`docs/08` §3.1, identities `alice`, `bob`, `carol`, `dave` of §3.2), set by the overlay
`s1/values-smoke.yaml`. Sign in with Cloudflare is the owner's manual check (`docs/10` §7
item 6), on the install with `values-mvp.yaml` alone.

Fresh install and run on the MVP cluster (about 4 minutes for the install and the run):

```sh
C=kind-agent-dev-console-mvp
REPO=https://github.com/lago-morph/adc-gitops-mvp.git
# images (once per change): console and proxy kind-loaded; the harness is in the registry
tar -c --exclude web/node_modules --exclude web/dist go.mod go.sum pkg cmd/adc-console web |
  docker build -f cmd/adc-console/Dockerfile -t adc-console:dev -
tar -c go.mod go.sum pkg cmd/adc-inbound-proxy |
  docker build -f cmd/adc-inbound-proxy/Dockerfile -t adc-inbound-proxy:dev -
kind load docker-image adc-console:dev adc-inbound-proxy:dev --name agent-dev-console-mvp
STUBS=mock-oidc test/stubs/deploy/install.sh $C
# uninstall, ArgoCD cascade, console/ removed from the GitOps repo, install with the overlay
test/smoke/install-s1.sh $C $REPO
make -C test smoke SLICE=1 CONTEXT=$C GITOPS_REPO=$REPO NAMESPACE=adc-system \
  CONSOLE=deployment/adc-console PROXY=deployment/adc-inbound LOGS=kubectl
```

`install-s1.sh` pushes one commit that removes `console/` from the GitOps repo (the caller's
git credentials) and deletes the release's ArgoCD Application with ArgoCD's cascade finalizer
first, so the objects it synced go too. To give the console back to the owner's login, install
again with `values-mvp.yaml` only (`helm upgrade adc charts/adc -n adc-system -f
charts/adc/ci/values-mvp.yaml`).

On a host without `go` on `PATH`, build the scanner in the pinned Go image and pass it as
`SMOKE_CANARY_BIN=<path>` (the variable the self-test uses).

## Slice 2 (Workers run, egress)

The checks are in `s2/` (`docs/10` §6.2 row S2; each file names the AC rows it covers):
`s2/10-worker` (a Worker with two Models on stub-llm: one Ready agent per Model, the prompt
chain, each Model's `maxTokens`, inference not through agentgateway, `curl`/`jq`/`git` in the
harness), `s2/20-egress` (a Connection on echo-origin with two origins, each with its own credential
(`docs/00` §31): one origin with one rule and a bearer Credential, one with no rules and its own
bearer Credential (a second canary); each origin's calls carry its own credential and never the
other's, other paths,
origins and a second Worker are refused, the agent never sees the credential), `s2/30-gitrepo` (a GitRepository on the GitOps
repo with the install's token Secret: clone with GitHub's HEAD and the Worker's git identity,
push to a throwaway branch `s2-<run>`, deleted again; other paths refused) and `s2/40-models` (two real Anthropic Models answer PONG, the key a
console Credential read from `$S2_ANTHROPIC_KEY_FILE`, default `~/.secrets/claude-api-key`,
never printed; a changed Connection Credential value reaches the origin without editing or
restarting anything). They create their objects through the console API like S1 (`console.bash`, test IdP
logins) and call the agents with `agent.bash`:

| Helper (`agent.bash`) | What it does |
|---|---|
| `agent_call <agent> <text> [<context id>]` | one A2A `SendMessage` to Runtime Agent `<agent>` in `adc-runtime`, through a `kubectl port-forward` to `kagent-controller:8083` that the first call starts and the check's exit stops; sets `AGENT_STATE`, `AGENT_TEXT`, `AGENT_CONTEXT`, `AGENT_BODY` |
| `agent_ask <agent> <text>` | `agent_call`, failing unless the task completed |
| `agent_ready <agent>` | the Runtime Agent is Ready |
| `stub_records <stub> <seq>`, `stub_seq <stub>` | the records of a test stub after a sequence number, through the `a2a-caller` pod |

A Model of a check points at `https://stub-llm.adc-stubs.svc.cluster.local:8443` (the agent
sandbox resolves only full Service names). Agents reach it because Substrate's egress proxy
trusts `adc-private-ca` (`platform/gateway`, `atenetEgress.upstreamCABundle`); the console's
egress Gateway reaches echo-origin (`https://echo-origin.adc-stubs.svc.cluster.local`) because
the GatewayClass parameters `adc-platform` add the same root (`platform/gateway`).

Run on the MVP cluster (images as for slice 1; stubs `mock-oidc` and the defaults installed).
The checks need the test IdP, so the install is switched to the S1 overlay and given back
afterwards; no fresh install (it would remove other objects on the shared cluster). `flock -o`
keeps the lock's file descriptor out of the command, so a background child that outlives it
(e.g. a `kubectl port-forward`) cannot hold the lock:

```sh
C=kind-agent-dev-console-mvp
REPO=https://github.com/lago-morph/adc-gitops-mvp.git
flock -o /home/claude/orch/mvp.lock bash -c "
  helm --kube-context $C upgrade adc charts/adc -n adc-system --wait \
    -f charts/adc/ci/values-mvp.yaml -f test/smoke/s1/values-smoke.yaml
  make -C test smoke SLICE=2 CONTEXT=$C GITOPS_REPO=$REPO NAMESPACE=adc-system \
    CONSOLE=deployment/adc-console PROXY=deployment/adc-inbound LOGS=kubectl
  helm --kube-context $C upgrade adc charts/adc -n adc-system --wait -f charts/adc/ci/values-mvp.yaml"
```

## Slice 3 (calls through Endpoints)

The checks are in `s3/` (`docs/10` §6.2 row S3; each file names the AC rows it covers):
`10-setup` (the fixture, fresh Endpoint credentials, ArgoCD synced, the proxy's routing table,
the Endpoint URLs on the Worker), `20-reach` (side routes, internal DNS and certificate, the
public DNS record of the external side, both sides reach the proxy), `30-reject` (`401`
for bad credentials and identical `404`s, on both sides, with no run), `40-calls` (sync, async
and streaming calls on the open and bearer-token Endpoints, both sides), `45-sessions` (the
Worker session viewer against the real kagent: a call's session listed for a user with Endpoint
and Model, its transcript and JSONL download for an admin; with the Worker set to adminEdit for
the check, the transcript is 403 for a user and for an admin acting as user), `50-webhook` (Standard
Webhooks and GitHub signatures, both sides, the run gets the payload and no stripped header),
`60-disable` (both flags cleared, internal only, both again) and `70-console-down` (the console
scaled to zero, the proxy keeps serving). A full run takes about 10 minutes (589 s on
2026-12-14). They use the console
client of S1 (`console.bash`, logins through `mock-oidc`) and `s3/fixture.bash`.

The fixture (`s3/fixture.bash`) is a set of console objects with the prefix `s3-` that stays
between runs: five Endpoints (open, two bearer-token, two webhook; both sides), a Model on
`stub-llm` and the Worker `s3-w` subscribed to `s3-open`, `s3-bearer` and `s3-hook` (Runtime
Agent `s3-w-s3-stub`). `10-setup` creates what is missing and writes new canary values to the
four Endpoint Credentials on every run; the values of the run are kept in Secret
`adc-smoke-s3/s3-values` and are only ever piped into the stubs. Calls on the internal side run
in the pods `a2a-caller` and `hook-sender` of `adc-stubs`; calls on the external side run the
same stubs on this host (`python3`), through Cloudflare and the tunnel, with the address taken
from Cloudflare's DNS-over-HTTPS resolver (so the host's resolver cache does not matter).
`test/smoke/cleanup-s3.sh <context>` removes the fixture and the namespace.

The run needs the release with the S1 overlay (`mock-oidc` login), not a fresh install; on the
MVP cluster other slices share the release, so take the lock and give the console back to the
owner's login afterwards:

```sh
C=kind-agent-dev-console-mvp
REPO=https://github.com/lago-morph/adc-gitops-mvp.git
flock -o /home/claude/orch/mvp.lock bash -c "
  helm --kube-context $C upgrade adc charts/adc -n adc-system --wait \
    -f charts/adc/ci/values-mvp.yaml -f test/smoke/s1/values-smoke.yaml
  make -C test smoke SLICE=3 CONTEXT=$C GITOPS_REPO=$REPO NAMESPACE=adc-system \
    CONSOLE=deployment/adc-console PROXY=deployment/adc-inbound LOGS=kubectl
  helm --kube-context $C upgrade adc charts/adc -n adc-system --wait -f charts/adc/ci/values-mvp.yaml"
```

## Slice 4 (observability)

The checks are in `s4/` (`docs/10` §6.2 row S4; each file names the AC rows it covers):
`10-trace` (AC-OBS-01: one call on `s3-bearer` with a `traceparent` of a fresh trace id; Tempo
has in that trace the side route's span on `adc-internal`, the Inbound Auth Proxy's server span
with `adc.endpoint` and `adc.runtime_agent` and its client span, `adc-ingress`'s span on the
agent's inbound route, kagent's controller and the runtime's default spans: `invoke_agent` of
service `s3-w-s3-stub` in `service.namespace` `adc-runtime` with `gen_ai.conversation.id` and
`a2a.task.id`, and the model call `generate_content`) and `20-logs` (AC-OBS-01 log half,
AC-AUDIT-09: an accepted and a rejected call; Loki has the proxy's line of each, with the trace
id, naming `endpoint` `s3-bearer`; the access lines of `adc-internal` and `adc-ingress` and
kagent's controller lines carry the accepted call's trace id; the runtime's spans carry
`user.id` with principal `endpoint:s3-bearer`; the GitOps repo's HEAD does not move). No egress
call is checked (`00` §24.1). A run takes under a minute (38 s on 2026-12-14).

They reuse the S3 fixture (`s3/fixture.bash`: Runtime Agent `s3-w-s3-stub`, the run's token in
Secret `adc-smoke-s3/s3-values`), so slice 3 must have run once on the install; they fail with
"run slice 3 first" otherwise. They need no console login (the Endpoint URL is read from the
side route `adc-ep-s3-bearer-internal`), so the install keeps `values-mvp.yaml` and no overlay
is switched. Tempo and Loki are queried through the API server's service proxy (`kubectl get
--raw /api/v1/namespaces/observability/services/{tempo:3200,loki:3100}/proxy/...`, helpers in
`s4/obs.bash`): no port-forward, no credential. The proxy's and the console's logs reach Loki
through the platform collector's `filelog` receiver (`platform/telemetry/collector`, containers
`proxy` and `console` of `adc-system`).

```sh
C=kind-agent-dev-console-mvp
REPO=https://github.com/lago-morph/adc-gitops-mvp.git
flock -o /home/claude/orch/mvp.lock make -C test smoke SLICE=4 CONTEXT=$C GITOPS_REPO=$REPO \
  NAMESPACE=adc-system CONSOLE=deployment/adc-console PROXY=deployment/adc-inbound LOGS=kubectl
```

## Self-test

`smoke_test.go` runs `run.sh` and the two make targets without a cluster: the
checks are the fixtures in `testdata/` (a passing slice, a failing check, checks
with a failing command in the middle and in a pipe, a check whose `wait_until`
runs out, a directory without checks), `kubectl` is a
stand-in that records its arguments, the scanner is a stand-in except in
`TestRealScanner`, which builds `test/canary`. It checks the `PASS` / `FAIL`
lines, that the canary step runs in every case, the exit statuses, the
refusals (missing variable, foreign context, no checks) and `--context` on
every kubectl call. It runs with `make test`:

```sh
go test ./test/smoke
```
