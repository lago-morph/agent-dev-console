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

## gateway (`gateway/`, `registry/`, bead adc-njl.3)

`gateway/install.sh [step...]` (steps `crds agentgateway kagent runtime registry`, idempotent;
about 4 min from nothing, 30 s to converge) installs what 04 §9.5 step 1 asks of the platform:

| Where | What |
| --- | --- |
| cluster | Gateway API CRDs `gatewayAPI.install` (standard, server-side apply); `agentgateway-crds`; GatewayClass `agentgateway`; kagent and Substrate CRDs |
| `agentgateway-system` | agentgateway controller `agentgateway.version`, 1 replica (`agentgateway-values.yaml`, oci charts) |
| `kagent`, `ate-system`, `podcertificate-controller-system` | `kagent --config kagent-cli.yaml install --profile minimal` with the CLI `kagent.cli` (SHA-256 checked, cached in `~/.cache/agent-dev-console/kagent-<version>/`): kagent controller, bundled PostgreSQL, Substrate, pod-certificate controller. `kagent-values.yaml`: `config.server.auth.mode: trusted-proxy`, `global.watchNamespaces: [kagent, <runtime-ns>]`, controller OTLP gRPC to `<otel>:4317`, agent runtimes OTLP HTTP to `<otel>.cluster.local:4318`, no ModelConfig key, no UI, examples, tools or codex/claude Harnesses. `substrate-values.yaml`: `credentialProvider.namespacePolicies` grants atespace `<runtime-ns>` the Secrets in `<runtime-ns>` (without it every model call fails with `403 actor egress policy denied`) and keeps the CLI's `kagent` grant |
| `<runtime-ns>` | Namespace with `ate.dev/api-access=true`, ServiceAccount and WorkerPool `kagent-default` (worker `substrate.images.worker`) (`manifests/runtime-namespace.yaml`, `manifests/runtime.yaml`) |
| `adc-registry` | The harness image registry: `registry/install.sh` applies C8's `images/harness/registry.yaml` unchanged, from the checkout once it is merged, else from git ref `HARNESS_REF` (default `origin/claude/harness-image`). Service ClusterIP `10.96.200.10:5000`. No image is pushed here |

Settings (`gateway/settings.sh`): `<runtime-ns>` = `ADC_RUNTIME_NS`, default `adc-runtime` until
the owner answers adc-njl.1 question 5; `<otel>` = `ADC_OTEL_HOST`, default
`otel-collector.observability.svc` (04 §9.1). The kagent CLI gets a kubeconfig holding only this
cluster and runs from `/`; it is retried once (its first run on a fresh cluster once failed while
PostgreSQL restarted after initdb).

Not here: the Gateways `adc-edge`, `adc-internal`, `adc-ingress`, `adc-egress`, their
AgentgatewayParameters and routes, the Harness and any ModelConfig key: the console chart's
(04 §9.5 step 2). No node containerd setting is needed for the registry: Substrate's atelet pulls
agent images itself (go-containerregistry, plain HTTP to private IPs), not through containerd.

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

### gateway (`gateway/smoke.sh`, bead adc-njl.3)

Checks: 15 CRDs (Gateway API, agentgateway, kagent, `workerpools.ate.dev`); GatewayClass
`agentgateway` Accepted; agentgateway controller, kagent controller, kagent PostgreSQL and every
`ate-system` Deployment Available; kagent config `trusted-proxy` and an A2A `SendMessage` without
`Authorization` answered 401; kagent Roles in `<runtime-ns>`; Substrate grant for `<runtime-ns>`
in ConfigMap `ate-system/k8s-credential-provider-namespace-policy`; `<runtime-ns>` labelled and
its WorkerPool ready; in namespace `adc-smoke-gateway` (deleted afterwards unless `KEEP=1`) a
throwaway Gateway with a ClusterIP AgentgatewayParameters is Programmed and gets an Available
Deployment and a ClusterIP Service named after it, which go away when it is deleted; a pod there
gets `{}` from `GET http://10.96.200.10:5000/v2/`. No model call.

2026-12-12: `gateway/install.sh` from nothing (the kagent CLI failed once on PostgreSQL, rerun
passed; the retry was added after), then two full converging runs (30 s, 28 s); `gateway/smoke.sh`
(about 1 min):

```
PASS CRD ... (15 of 15)
PASS GatewayClass agentgateway Accepted
PASS agentgateway controller Available
PASS kagent controller Available
PASS kagent PostgreSQL Available
PASS Substrate (ate-system) 7 Deployments Available
PASS kagent auth mode trusted-proxy (config)
PASS kagent A2A without Authorization -> 401 (trusted-proxy)
PASS kagent Roles in adc-runtime (watchNamespaces)
PASS Substrate grant: atespace adc-runtime -> Secrets in adc-runtime
PASS namespace adc-runtime label ate.dev/api-access=true
PASS WorkerPool adc-runtime/kagent-default ready (1)
PASS throwaway Gateway Programmed
PASS Deployment named after the Gateway Available
PASS Service named after the Gateway, type ClusterIP
PASS registry GET http://10.96.200.10:5000/v2/ from a pod
PASS throwaway Gateway deleted, its Deployment removed
ALL PASS
```

Host afterwards (other areas installing in parallel): node container 5.4 GiB, 19 GiB available.
