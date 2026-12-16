# Test infrastructure

Where the test and demo environments of the project are, and how to recreate each one from the
repository without re-implementing anything. Written for future developers and agent sessions
on the owner's ai-sandbox host (release 0.1 check, bead adc-0ob.3; checked again in the release
0.2 check, bead adc-eye.5). Most parts have detailed
READMEs; this page is the map and records the few things that live only on the host or the
cluster.

No credential is in this repository. Secrets live on the host under `~/.secrets/` (paths below)
and in the clusters' Vaults. Scripts read them by path and pipe them; never print them.

Host rules apply to everything here (`AGENTS.md`, "Host rules"): read the `kind` skill first,
always pass `--context kind-<cluster>`, and use the host's kind, kubectl and Docker.

## Overview

| Piece | Where it runs | Recreate with | Details |
| --- | --- | --- | --- |
| MVP cluster `agent-dev-console-mvp` | kind on the host (context `kind-agent-dev-console-mvp`); the live demo at `https://adc.shareplay.com` | `platform/up.sh`, then `platform/smoke.sh` (`PLATFORM PASS`) | [`platform/README.md`](../platform/README.md), "Rebuild, restart and the values of the MVP install" |
| Console install on it | release `adc` in `adc-system` | build and kind-load the images, then `helm upgrade --install adc charts/adc -n adc-system -f charts/adc/ci/values-mvp.yaml` | [`test/smoke/README.md`](../test/smoke/README.md) "Slice 1"; [`docs/install/README.md`](install/README.md) |
| Dev (spike) cluster `agent-dev-console-dev` | kind on the host; **stopped** since 2026-12-15 | `docker start agent-dev-console-dev-control-plane` (then unseal its Vault); from nothing: `deploy/dev-cluster/up.sh` | [`deploy/dev-cluster/README.md`](../deploy/dev-cluster/README.md) |
| Vaults | `vault/vault-0` in each cluster | `platform/vault/install.sh` (MVP), `deploy/dev-cluster/vault*.sh` (dev) | platform README "vault"; master secrets in `~/.secrets/agent-dev-console-mvp/vault` and `~/.secrets/agent-dev-console/vault` |
| Vault auto-unseal | systemd user timer `adc-vault-unseal` on the host | `deploy/dev-cluster/systemd/` | below |
| Cloudflare tunnels | `agent-dev-console-mvp` (console and Endpoint hosts), `agent-dev-console-dev` (`vault.shareplay.com`) | `platform/tunnel/install.sh`; `deploy/dev-cluster/tunnel.sh` | platform README "tunnel"; `~/.secrets/cloudflare` |
| DNS, certificates | external-dns (Cloudflare and BIND), cert-manager (Let's Encrypt, private CA) | `platform/net/install.sh` | platform README "Net"; Let's Encrypt allows 5 certificates per week for the same names: rebuild rarely |
| Console login client | Cloudflare OAuth client `agent-dev-console-mvp-console` | `platform/idp/install.sh` (a rebuild with a new Vault replaces it: put the new id into `values-mvp.yaml`) | platform README "idp" |
| GitOps repo | `https://github.com/lago-morph/adc-gitops-mvp` (private), path `console` | exists on GitHub; `platform/argocd/gitops-repo.sh` creates it if missing; token `~/.secrets/agent-dev-console-mvp/github-token` | platform README "argocd" |
| ArgoCD | namespace `argocd` of the MVP cluster | `platform/argocd/install.sh` (the chart `adc` creates the AppProject and Application) | platform README "argocd" |
| Test stubs | namespace `adc-stubs` (echo-origin, stub-llm, a2a-caller, hook-sender, ...) | `test/stubs/deploy/install.sh kind-agent-dev-console-mvp` | [`test/stubs/README.md`](../test/stubs/README.md) |
| Test IdP `mock-oidc` and the smoke overlay | `adc-stubs/mock-oidc`; the console on `test/smoke/s1/values-smoke.yaml` | `STUBS=mock-oidc test/stubs/deploy/install.sh <ctx>`, `test/smoke/install-s1.sh <ctx> <repo>` | [`test/stubs/mock-oidc/README.md`](../test/stubs/mock-oidc/README.md), test/smoke README "Slice 1" |
| Slice smoke and acceptance checks | from the host against the MVP cluster | `make -C test smoke SLICE=<n> ...`, `test/acceptance/run.sh` | test/smoke README; [`test/acceptance/README.md`](../test/acceptance/README.md) ("The whole acceptance run") |
| Demo objects | Worker `demo`, Model `demo-haiku`, Endpoint `demo-api`, the first Connections | `test/acceptance/demo.sh <ctx>`, `test/acceptance/connections.sh <ctx> create` | test/acceptance README; tokens in `~/.secrets/agent-dev-console-mvp/` (see [acceptance-owner-checklist.md](install/acceptance-owner-checklist.md) §1), Anthropic key `~/.secrets/claude-api-key` |
| Debug log Worker | Cloudflare Worker `adc-debuglog` at `https://debug.shareplay.com` | `util/debuglog/deploy.sh` | [`util/debuglog/README.md`](../util/debuglog/README.md) |
| Roadmap board | `https://roadmap.shareplay.com`: a server on the host (systemd user unit `roadmap-board`, listening on `172.18.0.1:8790`), reached through the MVP cluster's tunnel; runs only on the owner's request | `util/roadmap-board/setup` once (tunnel route, DNS record, OAuth client `adc-roadmap-board`; id and secret in `~/.secrets/agent-dev-console-mvp/roadmap-board-oauth.json`), then `util/roadmap-board/up` / `down`; the tunnel route is also in `platform/tunnel/settings.sh`, so a platform rebuild keeps it | [`util/roadmap-board/README.md`](../util/roadmap-board/README.md) |
| Demo-only tweaks (kagent UI) | MVP cluster and a host port-forward; **not in git otherwise** | steps below | below |
| PR gate | GitHub Actions `.github/workflows/pr-gate.yml` | in git | `AGENTS.md` "Build, lint and test" |

## Back to the owner's login after a smoke run

The slice and acceptance checks install the console on the smoke overlay, which sends
`/auth/login` to `mock-oidc`. To give the console back to "Sign in with Cloudflare":

```sh
helm --kube-context kind-agent-dev-console-mvp upgrade adc charts/adc -n adc-system \
  -f charts/adc/ci/values-mvp.yaml
```

Each console restart signs everyone out (login sessions live in the console process). Agents
that share the MVP cluster serialise disruptive steps with `flock -o /home/claude/orch/mvp.lock`
(the orchestrator's lock file on the host, not part of the repository).

## Vault auto-unseal (host)

Both Vaults come back sealed after any restart of the host, Docker or the node. A systemd user
timer on the host unseals them every 2 minutes (owner-approved 2026-12-14; dev-only Vaults):
`adc-vault-unseal.service` runs `deploy/dev-cluster/vault-unseal.sh` and
`platform/vault/unseal.sh`. Both scripts are idempotent and give up quietly on an unsealed or
unreachable Vault. They run from the main checkout `~/src/agent-dev-console`, so keep it on
`main`. The unit files are in the repository. Recreate:

```sh
cp deploy/dev-cluster/systemd/adc-vault-unseal.* ~/.config/systemd/user/
systemctl --user daemon-reload && systemctl --user enable --now adc-vault-unseal.timer
```

After a rebuild of the MVP cluster, move the old master-secrets file aside first (platform
README, "Recreate from nothing", step 3). Otherwise the timer keeps trying the old keys.

## Demo-only tweaks: the kagent UI next to the console

> **Known vulnerability, testing and development only.** The kagent UI has no sign-in here and
> a static identity (the nginx injects Endpoint JWTs), so anyone who reaches it can read every
> session and call every agent as any Endpoint. It is not part of a console install, and
> `platform/up.sh` does not enable it. kagent is supplied to the console by the platform, not
> bundled with it; one goal of the console is to remove the need for the kagent UI.

During the owner's MVP demo (2026-12-15/16) the kagent UI was opened on the MVP cluster so the
owner could watch the agents' sessions. These changes are **not** made by any script in this
repository. A `platform/up.sh` run (which re-installs kagent) reverts the first and third, and a
host reboot removes the fourth. Tear them down when the demo is over. To recreate:

1. **kagent UI on.** Upgrade the kagent Helm release (made by `kagent install`; chart `kagent`
   at the version in `platform/versions.yaml`) with its UI enabled, keeping every other value:
   `helm --kube-context kind-agent-dev-console-mvp -n kagent upgrade kagent <that chart>
   --version <version> --reuse-values --set ui.enabled=true` (Deployment and Service
   `kagent/kagent-ui`, port 8080). The release's values hold the Anthropic key that the kagent
   CLI passes in, so never print them (`helm get values`).
2. **NetworkPolicy** `kagent/demo-kagent-ui-to-controller`. The platform's `adc-kagent-a2a`
   (`platform/netpol`) admits only named clients to the controller's port 8083, so the UI pods
   need their own policy:

   ```yaml
   apiVersion: networking.k8s.io/v1
   kind: NetworkPolicy
   metadata: {name: demo-kagent-ui-to-controller, namespace: kagent}
   spec:
     podSelector:
       matchLabels: {app.kubernetes.io/name: kagent, app.kubernetes.io/component: controller}
     policyTypes: [Ingress]
     ingress:
     - from:
       - podSelector:
           matchLabels: {app.kubernetes.io/name: kagent, app.kubernetes.io/component: ui}
       ports: [{protocol: TCP, port: 8083}]
   ```

3. **Principal for the UI (nginx JWT injection).** kagent runs in `trusted-proxy` mode and shows
   a caller only the sessions of its own principal. The principal comes from the identity JWT
   the Inbound Auth Proxy sends: `iss` `adc-inbound-proxy` and `sub` `endpoint:<endpoint>`
   (`pkg/inbound/identity.go`). To show the sessions started through an Endpoint, the UI's nginx
   (ConfigMap `kagent/kagent-ui-config`, key `nginx.conf`, owned by the kagent chart) was edited
   by hand:
   * a `map $cookie_adc_as $adc_jwt { default "Bearer <JWT>"; <endpoint> "Bearer <JWT>"; ... }`
     with one JWT per Endpoint (`sub` `endpoint:<endpoint>`, a long `exp`). Sign them HS256
     with the proxy's identity key (Vault `adc/inbound-identity-key`, property `value`), piped
     and never printed. kagent does not verify the signature (SP-05), but the JWT should look
     like the proxy's.
   * a `location ~ ^/_as/([a-z0-9-]+)$` that sets the cookie `adc_as=$1` and redirects to `/`.
     Opening `/_as/<endpoint>` switches the UI to that Endpoint's sessions.
   * `proxy_set_header Authorization $adc_jwt;` in the `/a2a/`, `/mcp` and `/api/` locations
     (next to the chart's blanking of the `x-auth-request-*` headers).

   Then `kubectl rollout restart deployment/kagent-ui -n kagent`. The edited ConfigMap holds
   bearer tokens of the demo principals, so delete it, or re-install kagent, when the demo ends.
4. **Port-forward** (systemd transient unit `kagent-ui-pf`, gone after a host reboot):

   ```sh
   systemd-run --user --unit kagent-ui-pf -p Restart=always -p RestartSec=3s \
     ~/.local/bin/kubectl --context kind-agent-dev-console-mvp -n kagent \
     port-forward --address 0.0.0.0 svc/kagent-ui 8082:8080
   ```

   The UI is then at `http://<host>:8082/`. Stop it with `systemctl --user stop kagent-ui-pf`.

Tear-down: `systemctl --user stop kagent-ui-pf`; `kubectl --context kind-agent-dev-console-mvp -n
kagent delete networkpolicy demo-kagent-ui-to-controller`; upgrade kagent with
`--set ui.enabled=false` (this also restores the chart's `kagent-ui-config`).

## Cloud sandbox

The platform also comes up in a cloud sandbox container, but agents cannot run there
(Substrate workers need cgroup v2). See platform README, "Cloud sandbox".
