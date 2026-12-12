# MVP platform (C11)

The platform the console is installed onto for the MVP (docs/00-inputs.md §21, §22.3; 04 §9.3,
§9.5): a fresh kind cluster **`agent-dev-console-mvp`** (context `kind-agent-dev-console-mvp`) on
the owner's ai-sandbox host, next to the spike cluster `agent-dev-console-dev`, which these
scripts never touch. Built from the spike environment's scripts (`deploy/dev-cluster/` on branch
`claude/spikes`) at the versions pinned in [versions.yaml](versions.yaml).

No secret is in this directory or printed by its scripts. Host secrets of this cluster, when a
later bead needs them, go under `~/.secrets/agent-dev-console-mvp/` (`SECRETS_DIR` in
`lib.sh`), never under the dev cluster's `~/.secrets/agent-dev-console/`.

## Layout

| Path | What |
| --- | --- |
| `versions.yaml` | Every platform version and image digest (bead adc-wrk). Scripts read it with `pin <dotted.path>` (`lib.sh`); no version is repeated in a script. |
| `lib.sh` | Shared settings (`CLUSTER`, `CTX`, `SECRETS_DIR`, `AREAS`) and helpers `k` (kubectl with `--context`), `pin`, `log`, `die`. Sourced, not run. |
| `cluster.sh`, `kind-config.yaml`, `calico-installation.yaml` | Creates (or converges) the kind cluster and installs Calico. |
| `cluster-smoke.sh` | Smoke test of the cluster (below). |
| `up.sh` | Builds or converges everything: `cluster.sh`, then each area's `install.sh` in `AREAS` order. |
| `smoke.sh` | Runs `cluster-smoke.sh`, then each area's `smoke.sh`; ends with `PLATFORM PASS` or `PLATFORM FAIL: <areas>`. |
| `<area>/install.sh` | One per platform area (later beads): idempotent, converges, can run alone. |
| `<area>/smoke.sh` | One per area: prints `PASS <check>` / `FAIL <check> (got ..., want ...)` per check, `ALL PASS` or `<n> FAILED`, exit 1 on any FAIL; cleans up its test objects unless `KEEP=1`. |

A new area adds `platform/<area>/{install.sh,smoke.sh}` (sourcing `../lib.sh`), and a section to
"Smoke results" below. The order of all planned areas is already fixed in `AREAS` (`lib.sh`);
`up.sh` and `smoke.sh` skip an area until its scripts exist. A new area outside that list
needs a change to `AREAS`.

## Prerequisites

The host's kind, kubectl and Docker as installed by ai-sandbox (never install your own), the
node image `ai-sandbox-kind-image` (`cluster.sh` stops if it differs from
`kubernetes.kindNodeImage` in `versions.yaml`: ask the owner), `awk`, and network access to
`raw.githubusercontent.com` and the image registries. Before creating the cluster check the
host: `nproc`, `free -h`, `df -h /`, `docker system df`.

Every script passes `--context kind-agent-dev-console-mvp` and never switches the current
context. `kind create cluster` itself makes the new context current once, at creation.

## Cluster (`cluster.sh`)

| Where | What |
| --- | --- |
| Docker | kind cluster `agent-dev-console-mvp`, one control-plane node, node image `kubernetes.kindNodeImage`, API server on 127.0.0.1, default CNI off, kube-proxy iptables, pod subnet 10.244.0.0/16, service subnet 10.96.0.0/12, no extraPortMappings (`kind-config.yaml`) |
| cluster | Calico `calico.version` via the tigera operator (`operator-crds.yaml` and `calico.install` from the Calico release); Installation with VXLAN, no BGP, IP pool 10.244.0.0/16; APIServer, Goldmane, Whisker (`calico-installation.yaml`) |

Create or converge (idempotent: an existing cluster is kept and Calico re-applied):

```sh
platform/cluster.sh     # or platform/up.sh for everything
platform/smoke.sh       # or platform/cluster-smoke.sh for the cluster only
```

Recreate from nothing: `kind delete cluster --name agent-dev-console-mvp`, then `platform/up.sh`.

## Net (`net/`, bead adc-njl.4)

`net/install.sh` (idempotent; reads `~/.secrets/cloudflare` only in a subshell, prints no secret):

| Where | What |
| --- | --- |
| `metallb-system` | MetalLB `metallb.chart.version`, L2 only (`metallb-values.yaml`); IPAddressPool + L2Advertisement `adc-mvp` = **172.18.250.64/26** (.64-.127) of kind's Docker network 172.18.0.0/16 (`metallb-pool.yaml`), disjoint from the dev cluster's 172.18.250.0/26, kagent's 172.18.255.0-231 and node addresses (172.18.0.2 upwards). `install.sh` stops if the kind network is not 172.18.0.0/16 or a container on it holds an address in the pool. |
| `cert-manager` | cert-manager `certManager.chart.version`, one replica each, with `--dns01-recursive-nameservers-only` and public resolvers 1.1.1.1 / 8.8.8.8 (`cert-manager-values.yaml`; the internal zone served in the cluster would otherwise hide the public `_acme-challenge` records). Secret `cloudflare-api-token` (key `api-token`) piped from `~/.secrets/cloudflare`. |
| cluster | ClusterIssuers (`issuers.yaml`): `adc-selfsigned`; `adc-private-ca` (CA issuer, ECDSA root `cert-manager/adc-private-ca-root`, 10 years); `letsencrypt-cloudflare` and `letsencrypt-cloudflare-staging` (ACME DNS-01 through Cloudflare, zone shareplay.com). |
| consumer namespaces | `export-ca.sh [ns...]` writes ConfigMap `adc-private-ca` (key `ca.crt`, public root only) into each namespace that exists; default `agentgateway-system adc-system adc-runtime` (console/runtime names as proposed in adc-njl.1 question 5, unanswered). Rerun it after a consumer namespace is created. |

DNS (BIND, CoreDNS forward, external-dns, internal wildcard certificate) is bead adc-njl.6: it
adds its own section at the end of `install.sh` and its checks to `smoke.sh`.

## Smoke results

### Cluster (`cluster-smoke.sh`, bead adc-njl.2)

Checks: all nodes Ready; `tigerastatus calico` Available; Installation `status.calicoVersion`
equals `calico.version`; CoreDNS readyReplicas = replicas; in namespace `adc-smoke-cluster`
(deleted afterwards) a busybox client reaches a busybox httpd server through its Service by DNS
name and by pod IP, then a NetworkPolicy selecting the server with `policyTypes: [Ingress]` and no
rules blocks both (ASM-14).

2026-12-11, cluster created from nothing by `cluster.sh` (1m04s), converged by a second
`cluster.sh` run (4s) and by `up.sh`; then `smoke.sh` (54s):

```
PASS node Ready
PASS tigerastatus calico Available
PASS Calico version
PASS CoreDNS ready (2/2)
PASS client -> server Service by DNS name, no policy
PASS client -> server pod IP, no policy
PASS NetworkPolicy deny: client -> server Service blocked
PASS NetworkPolicy deny: client -> server pod IP blocked
ALL PASS
PLATFORM PASS
```

Host after creation (14 CPUs, 30 GiB RAM): the node container used about 1.8 GiB; 22 GiB
memory still available with `agent-dev-console-dev` running too; disk 43 GB used.

### Net (`net/smoke.sh`, bead adc-njl.4)

Checks: MetalLB controller and speaker ready; pool `adc-mvp` is 172.18.250.64/26; a LoadBalancer
Service in namespace `adc-smoke-net` (deleted afterwards unless `KEEP=1`) gets an address in
172.18.250.64/26 and not in 172.18.250.0/26, and the host fetches HTTP from it (L2); the four
ClusterIssuers Ready; a certificate from `adc-private-ca` verifies against the root
(`openssl verify`); ConfigMap `adc-private-ca` equals the root in each consumer namespace that
exists (SKIP otherwise); a Let's Encrypt staging certificate for the throwaway name
`mvp-smoke-<random>.shareplay.com` is issued by DNS-01, deleted with its Secret, and no
`_acme-challenge.mvp-smoke-<random>.shareplay.com` record is left in Cloudflare.
`SMOKE_ACME=0` skips the staging certificate.

2026-12-12, `net/install.sh` first run 1m49s, second and third runs (converged, 33s each);
then `net/smoke.sh` (2m09s):

```
PASS metallb: controller ready
PASS metallb: speaker ready
PASS metallb: pool adc-mvp is 172.18.250.64/26
PASS metallb: LoadBalancer Service got an address (172.18.250.64) from 172.18.250.64/26
PASS metallb: address not in the dev cluster's 172.18.250.0/26
PASS metallb: host reaches http://172.18.250.64/ (L2 announcement)
PASS cert-manager: ClusterIssuer adc-selfsigned Ready
PASS cert-manager: ClusterIssuer adc-private-ca Ready
PASS cert-manager: ClusterIssuer letsencrypt-cloudflare Ready
PASS cert-manager: ClusterIssuer letsencrypt-cloudflare-staging Ready
PASS cert-manager: adc-private-ca certificate verifies against the root
PASS trust: ConfigMap agentgateway-system/adc-private-ca holds the root
SKIP trust: namespace adc-system does not exist yet (rerun net/export-ca.sh after it does)
PASS trust: ConfigMap adc-runtime/adc-private-ca holds the root
PASS cert-manager: staging certificate for mvp-smoke-62d049.shareplay.com issued by DNS-01
PASS cert-manager: issuer is Let's Encrypt staging (issuer=C=US, O=Let's Encrypt, CN=(STAGING) Ersatz Emmer YR2)
PASS cert-manager: staging certificate and its Secret deleted
PASS cloudflare: no _acme-challenge.mvp-smoke-62d049.shareplay.com record left
ALL PASS
```
## vault

Bead adc-njl.7; 00 §21.2, §21.6. Ported from the spike's `deploy/dev-cluster/vault*.sh`,
`vault-values.yaml` and `admin-policy.hcl` (branch `claude/spikes`).

| What | Value |
| --- | --- |
| Server | Helm chart `vault.chart` / image `vault.images.vault` (versions.yaml), release `vault`, namespace `vault`, one server `vault-0`, raft storage on a 1Gi PVC `data-vault-0`, agent injector off (`vault/values.yaml`) |
| Address | `http://vault.vault.svc:8200`, in the cluster only (Service type ClusterIP). Not exposed through the tunnel: owner question 4 of adc-njl.1 is unanswered |
| Master secrets | `vault operator init` (5 key shares, threshold 3) goes straight from vault-0 into `~/.secrets/agent-dev-console-mvp/vault` (dir 700, file 600; never printed, never in git). The initial root token stays in that file, as on the spike cluster: the install scripts pass it into vault-0 on stdin (`vault/vault-lib.sh`), never as an argument |
| Engine | KV v2 at `adc/` |
| Policies | `admin` (`vault/admin-policy.hcl`, attached to nothing yet: owner login depends on question 4), `eso` (see eso) |
| Audit | file audit device `file/` -> `/vault/data/audit/vault-audit.log` on the data PVC (JSON lines, values HMAC'd). Read: `kubectl --context kind-agent-dev-console-mvp -n vault exec vault-0 -- cat /vault/data/audit/vault-audit.log` |

Scripts (idempotent):

* `vault/install.sh` — chart, waits for vault-0, runs `init.sh` and `unseal.sh`, then KV v2
  `adc/`, policy `admin`, audit device.
* `vault/init.sh` — initialises once; does nothing if Vault is initialised and never overwrites
  the master secrets file (stops if the file exists but Vault is not initialised).
* `vault/unseal.sh` — run after every restart of vault-0 (or the node, Docker, the host).
* `vault/smoke.sh` — checks below; creates nothing.

## eso

Bead adc-njl.7; 00 §21.2, 04 §9.1. Ported from the spike's `deploy/dev-cluster/platform/eso`.

| What | Value |
| --- | --- |
| ESO | Helm chart `externalSecrets.chart` / image `externalSecrets.images.externalSecrets` (versions.yaml), release and namespace `external-secrets`, one replica each of controller, webhook, cert-controller (`eso/values.yaml`). API: ExternalSecret / ClusterSecretStore `external-secrets.io/v1`, PushSecret `v1alpha1` only |
| Store | `ClusterSecretStore platform-store` (04 §9.1 default storeRef) -> `http://vault.vault.svc:8200`, KV v2 `path: adc` (`eso/cluster-secret-store.yaml`). Remote keys are relative to `adc/` (`gitops-token`) or carry the prefix (`adc/gitops-token`): ESO strips a leading `adc/` |
| Vault auth | method `kubernetes` at `auth/kubernetes` (`kubernetes_host=https://kubernetes.default.svc:443`, Vault's own SA reviews tokens); role `eso` bound to SA `external-secrets/external-secrets`, audience `vault`, policy `eso`, token TTL 1h / max 4h |
| Vault policy | `eso` = `eso/vault-policy-eso.hcl`: create/read/update/delete/list on `adc/data/*` and `adc/metadata/*`, not `adc/delete/*` / `adc/destroy/*` |

Scripts (idempotent): `eso/install.sh` (needs Vault unsealed), `eso/smoke.sh` (creates namespace
`adc-smoke-eso` and Vault entries `adc/smoke/pull-<rand>` / `adc/smoke/push-<rand>`, removes them
at the end and checks they are gone; `KEEP=1` keeps them).

### Smoke results (vault, eso)

2026-12-11: `vault/install.sh` from nothing (44s; init, unseal, configure), again (11s, no
change); `eso/install.sh` from nothing (1m54s), again (15s); vault-0 deleted and `vault/unseal.sh`
unsealed the new pod; then `smoke.sh` (PLATFORM PASS):

```
PASS Vault initialised
PASS Vault unsealed
PASS Vault version
PASS pod vault-0 Ready
PASS storage raft on a bound PVC
PASS Service vault is ClusterIP only (not exposed)
PASS KV v2 engine at adc/
PASS audit device file/ enabled
PASS audit log written
PASS master secrets file mode (dir 700, file 600)
PASS init.sh re-run does not overwrite the master secrets file
ALL PASS
PASS Vault unsealed
PASS ESO deployment external-secrets available
PASS ESO deployment external-secrets-webhook available
PASS ESO deployment external-secrets-cert-controller available
PASS ESO version
PASS ClusterSecretStore platform-store Ready
PASS PushSecret API version served
PASS ExternalSecret materialises adc/smoke/pull-<rand>
PASS PushSecret Ready
PASS PushSecret wrote adc/smoke/push-<rand>
PASS PushSecret deletion removed adc/smoke/push-<rand> (data and metadata)
PASS audit log: role eso read adc/data/smoke/pull-<rand>
INFO role eso operations on adc/data/smoke/push-<rand>: delete read update
PASS audit log: role eso wrote and deleted adc/data/smoke/push-<rand>
PASS audit log: role eso deleted adc/metadata/smoke/push-<rand>
PASS cleanup: no adc/smoke/*-<rand> entries left
PASS cleanup: namespace adc-smoke-eso gone
ALL PASS
```

Node container after both areas: about 5.3 GiB (shared with the sibling areas being installed at
the same time); host 19 GiB available.
