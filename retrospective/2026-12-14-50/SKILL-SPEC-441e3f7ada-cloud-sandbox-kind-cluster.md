# Spec: `cloud-sandbox-kind-cluster`

- **ID**: SKILL-SPEC-441e3f7ada
- **Source retrospective**: ../2026-12-14-50.md

## Intent

Stand up this repository's kind cluster inside a cloud sandbox that has only an authenticating HTTPS proxy, cgroup v1 and no inbound path, by starting Docker by hand, relaying the proxy to the node, setting the repository's optional ADC_* environment hooks, and recording what the sandbox cannot show, so that platform work can continue when the owner's host is off without changing how the scripts behave on that host.

## Trigger

- Direct: "stand up a kind cluster here", "do what you can without my cluster", in a cloud session of this repository.
- Proactive: a bead's "Done when" needs a cluster, the ai-sandbox host is unreachable, and the owner has allowed a cluster in the sandbox.
- Negative: on the ai-sandbox host (use the host rules in `AGENTS.md`); when the owner has not allowed it; when the bead needs a running Agent (impossible, see step 6).

## Inputs

- A checkout of `main` with `platform/up.sh`, `platform/lib.sh`, `platform/kind-config-cloud-sandbox.yaml`, `platform/versions.yaml`.
- `HTTPS_PROXY` of the session and its CA bundle (`/root/.ccr/ca-bundle.crt`).
- Cloudflare credentials in the session environment, if DNS-01 or tunnel objects are needed.
- About 6 GiB of free memory and 20 GB of disk.

## Outputs

- A cluster `agent-dev-console-<name>` (context `kind-agent-dev-console-<name>`).
- Outside git: `/home/user/sandbox/env.sh` (the hooks), a proxy relay process, secrets under `~/.secrets/` (mode 600), and `/home/user/cluster-state.md` (what is installed, what is broken, how to restart).
- No change to the repository unless a script lacks a hook; then a PR that adds the hook.

## Workflow

1. `docker info`. If the daemon is not running, start `dockerd` detached with its log in `/tmp/dockerd.log` and wait until `docker info` succeeds. Do not install or reconfigure Docker.
2. `kind get clusters`. Touch only clusters named `agent-dev-console-*` that you created.
3. Start a TCP relay that listens on the Docker bridge address (`172.17.0.1:3128`) and forwards to the session proxy's port on localhost. The node's containerd and in-cluster pods cannot reach a proxy bound to localhost. Record the pid. If the session's proxy port changes, restart the relay.
4. Write `/home/user/sandbox/env.sh` exporting the hooks (all are unset on the host): `ADC_KIND_CONFIG_EXTRA`, `ADC_NODE_HTTPS_PROXY`, `ADC_NODE_CA_FILE`, `ADC_NODE_DOCKERHUB_MIRROR` (pull only), `ADC_POD_HTTPS_PROXY`, `ADC_POD_CA_FILE`, `ADC_DNS01_NAMESERVERS`, `ADC_NO_IPV6=1`, `ADC_SKIP_KIND_IMAGE_CHECK=1` if the kind image differs, `ADC_TUNNEL_REPLICAS=0`. Source it before every platform script.
5. Run `platform/up.sh`, then `platform/smoke.sh`. For every FAIL decide: defect (fix in a PR) or sandbox limit (name it in `cluster-state.md`).
6. Record the known limits without trying to fix them: Substrate worker pods need cgroup v2, so no Agent runs; cloudflared cannot connect out; pushes to repositories outside the session's set are refused by the git proxy; Docker Hub may answer 429.
7. If external-dns is installed with real credentials, scale `external-dns-external` to 0 whenever no smoke is running: it uses `policy=sync` and the same owner id as the owner's host cluster and would delete that cluster's records.
8. After a pause of the container: start `dockerd`, `docker start <node container>`, start the relay, wait for the node to be Ready and for `vault-0` to answer, then `platform/vault/unseal.sh`. Retry the unseal once if the pod was not answering yet.
9. In every result you report, say "cloud sandbox" and list what did not run on the host.

## Concrete examples

**Example 1 — first build.** `docker info` fails → `dockerd` started. `platform/up.sh` fails pulling `docker.io/calico/node` with 429 → set `ADC_NODE_DOCKERHUB_MIRROR=mirror.gcr.io`. cert-manager cannot reach Let's Encrypt → `ADC_POD_HTTPS_PROXY=http://172.17.0.1:3128` and `ADC_POD_CA_FILE`. Gateway pods fail to bind `[::]` → `ADC_NO_IPV6=1`. Result: 109 PASS, 1 FAIL (`WorkerPool adc-runtime/kagent-default`, cgroup v1), 1 SKIP; the FAIL is recorded as a limit.

**Example 2 — resume after two days.** `docker ps` cannot connect. Start `dockerd`; `docker start agent-dev-console-mvp-control-plane`; `/home/user/sandbox/start-relay.sh`; node Ready after about a minute, 31 pods "Unknown" for a further minute; first `unseal.sh` says "cannot read vault status" because `vault-0` is not answering; second run prints "Vault is unsealed".

## Anti-patterns

- Changing a script so that the sandbox path becomes the default (found twice in the review of PR #41).
- Closing a bead on a sandbox run when its "Done when" needs an Agent or a connected tunnel.
- Leaving external-dns running with `policy=sync` and real credentials.
- Pushing through the mirror, or working around a refused push or a refused outbound connection.
- Printing the proxy URL if it carries credentials, or any secret.

## Acceptance criteria

1. With no `ADC_*` variable set, `bash -n` and a dry read of each changed script show the same commands as `main` before the change.
2. `platform/smoke.sh` output lists every FAIL, and each is either fixed or named as a sandbox limit in `cluster-state.md`.
3. After a container pause, the restart steps bring the cluster back without reinstalling anything.
4. No secret appears in command output, logs, the repository or beads.

## Files this skill creates / modifies

- `/home/user/sandbox/env.sh`, `/home/user/sandbox/start-relay.sh`, `/home/user/sandbox/proxy-relay.py` — sandbox only, outside git.
- `/home/user/cluster-state.md` — state and restart notes, outside git.
- `platform/**` — only to add a missing optional hook, in its own PR.
