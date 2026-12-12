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

## telemetry/backends

Bead adc-njl.10 (00 §8, §19.1; 04 §8.6, §9.2). The smallest working install of the three
telemetry backends in namespace **`observability`**, one replica each, one tenant, no Grafana,
dashboards, alerts, multi-tenancy or object storage, retention left at the chart defaults:

| Backend | Chart (`versions.yaml`) | Storage | Resources |
| --- | --- | --- | --- |
| Loki 3.7.11, monolithic (`loki-values.yaml`) | `loki.chart`: grafana-community/loki 22.0.1 | filesystem on PVC `storage-loki-0` (2Gi) | req 50m/256Mi, limit 768Mi |
| Tempo 3.1.2, single binary (`tempo-values.yaml`) | `tempo.chart`: grafana-community/tempo 3.2.2 | local on PVC `storage-tempo-0` (2Gi) | req 50m/256Mi, limit 768Mi |
| Thanos v0.42.5 Receive router + ingestor, Query (`thanos-values.yaml`) | `thanos.chart`: oci://ghcr.io/stevehipwell/helm-charts/thanos 1.24.3 | ingestor TSDB on PVC `data-thanos-receive-ingestor-0` (2Gi) | router, query: req 25m/64Mi, limit 256Mi; ingestor: req 25m/128Mi, limit 512Mi |

`versions.yaml` says why each chart was chosen: Grafana moved the community Loki and Tempo
charts to grafana-community (the grafana repo's `tempo` chart is deprecated, its `loki` chart now
targets Enterprise Logs). Thanos publishes no chart, and `bitnami/thanos` no longer pulls (its
versioned images left docker.io/bitnami in 2025). Thanos Receive gets an empty objstore config
(Secret `thanos-objstore-empty`, made by `install.sh`), which it reads as "no bucket, uploads
disabled". Loki and Tempo usage reporting to Grafana is switched off. The Tempo chart still
renders its Jaeger receivers and ports; its Service template can't do without them.

```sh
platform/telemetry/backends/install.sh   # helm upgrade --install loki, tempo, thanos; idempotent
platform/telemetry/backends/smoke.sh
```

In-cluster endpoints (for the collector, adc-njl.11, and S4, adc-bvw). No tenant header is needed:

| What | Endpoint |
| --- | --- |
| Loki push (OTLP logs) | `http://loki.observability.svc:3100/otlp` (exporter `otlphttp`, the collector appends `/v1/logs`) |
| Loki push (Loki API) | `http://loki.observability.svc:3100/loki/api/v1/push` |
| Loki query (LogQL) | `http://loki.observability.svc:3100/loki/api/v1/query_range` |
| Tempo OTLP | gRPC `tempo.observability.svc:4317`, HTTP `http://tempo.observability.svc:4318` |
| Tempo query | `http://tempo.observability.svc:3200/api/traces/<trace id>`, search `/api/search` |
| Thanos Receive remote write | `http://thanos-receive-router.observability.svc:19291/api/v1/receive` |
| Thanos Query (PromQL, Prometheus HTTP API) | `http://thanos-query.observability.svc:10902/api/v1/query` (gRPC StoreAPI `:10901`) |

### Smoke results (`telemetry/backends/smoke.sh`, bead adc-njl.10)

Checks: the five workloads ready; then, through `kubectl port-forward` to the Services, each with
a fresh random id: a log line pushed to Loki is found by a LogQL query; a span sent OTLP/HTTP
(JSON) to Tempo is found by trace id; a sample `adc_smoke_test{smoke_id=<id>} 1` remote-written to
Thanos Receive (a protobuf WriteRequest in a snappy block, built in the script) is returned by a
Thanos Query instant query. Needs `curl` and `od` on the host. The test data stays in the
backends (none of them has a delete API) and expires with retention.

2026-12-12: namespace deleted, `install.sh` from nothing (1m46s), second run (18s) changed nothing
(every StatefulSet still at controller revision 1, no pod restarted), a third run from a directory
holding a `loki/` subdirectory changed nothing either; then `platform/smoke.sh` (58s):

```
PASS statefulset/loki ready (1/1)
PASS statefulset/tempo ready (1/1)
PASS statefulset/thanos-receive-ingestor ready (1/1)
PASS deployment/thanos-receive-router ready (1/1)
PASS deployment/thanos-query ready (1/1)
PASS Loki push accepted
PASS Loki LogQL finds the pushed line
PASS Tempo OTLP span accepted
PASS Tempo finds the span by trace id
PASS Thanos Receive remote write accepted
PASS Thanos Query returns the remote-written sample
ALL PASS
PLATFORM PASS
```

The five pods use about 115 MiB working set when idle.
