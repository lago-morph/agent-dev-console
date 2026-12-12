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

A new area adds `platform/<area>/{install.sh,smoke.sh}` (sourcing `../lib.sh`), appends its name
to `AREAS` in `lib.sh` and a section to "Smoke results" below.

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

## telemetry/collector

Bead adc-njl.11 (00 §8; 04 §8.6, §9.1, §9.3; ASM-07). The MVP's one OpenTelemetry Collector:
chart `openTelemetryCollector.chart` (opentelemetry-collector 0.184.3), image
`openTelemetryCollector.images.collector` (otel/opentelemetry-collector-contrib 0.166.0, pulled by
digest), release `otel-collector` in namespace **`observability`**, configuration in
`telemetry/collector/values.yaml`. It runs as a DaemonSet (`otel-collector-agent`; one pod on the
single node, as 04 §9.3 draws) because the `filelog` receiver reads the node's `/var/log/pods`.
The pod runs as root (reading `/var/log/pods`, filelog checkpoints in hostPath `/var/lib/otelcol`,
so a restarted collector resumes where it stopped). Resources: request 50m/128Mi, limit 384Mi
(`memory_limiter` at 80%); about 100 MB in use after the smoke.

| Pipeline | Receivers | Exporter |
| --- | --- | --- |
| traces | `otlp` | Tempo, OTLP gRPC `tempo.observability.svc:4317` |
| metrics | `otlp`; `prometheus`: agentgateway proxies' `:15020/metrics` | Thanos Receive, remote write `http://thanos-receive-router.observability.svc:19291/api/v1/receive` |
| logs | `otlp`; `filelog`: kagent and agentgateway container stdout | Loki, OTLP HTTP `http://loki.observability.svc:3100/otlp` |

Every pipeline runs `memory_limiter`, `k8sattributes` (pod metadata: namespace, pod, container,
deployment, ...), `transform/redact` and `batch`. `transform/redact` (FR-155) deletes resource,
span, span event, log record and data point attributes whose key ends in a secret-like word:
`api_key`, `apikey`, `secret`, `client_secret`, `password`, `passwd`, `pwd`, `token`,
`access_token`, `refresh_token`, `id_token`, `bearer`, `authorization`, `cookie`, `set_cookie`,
`credential(s)`, `private_key`, `x_api_key` (separators `.`, `_` or `-`, any case; e.g.
`http.request.header.authorization` goes, `gen_ai.usage.input_tokens` stays). Log bodies are not
rewritten.

- `filelog` reads `/var/log/pods/kagent_*/*/*.log` (but not `postgresql`),
  `/var/log/pods/agentgateway-system_*/*/*.log` (the controller) and `/var/log/pods/*/agentgateway/*.log`
  (every Gateway proxy, wherever the console chart puts its Gateways), but not `ate-system`
  (Substrate's own atenet proxies). The collector's own logs are not collected. In Loki the
  streams carry `k8s_namespace_name`, `k8s_pod_name`, `k8s_container_name`, `k8s_deployment_name`,
  `service_name`, e.g. `{k8s_namespace_name="kagent", k8s_container_name="controller"}`.
- `prometheus` discovers pods on its node labelled
  `gateway.networking.k8s.io/gateway-class-name=agentgateway` with container port 15020 (by pod
  labels, not Gateway names, so the chart's Gateways are covered) every 15s, and adds the labels
  `namespace`, `pod`, `gateway`; job `agentgateway-proxy`. Example:
  `agentgateway_config_synchronized{namespace="...", gateway="..."}`.
- kagent's own OTLP (controller, gRPC `otel-collector.observability.svc:4317`) arrives too: its
  metrics are in Thanos under job `kagent/kagent-controller`.

```sh
platform/telemetry/collector/install.sh   # helm upgrade --install otel-collector; idempotent
platform/telemetry/collector/smoke.sh
```

Endpoints for producers (console, agentgateway, kagent runtimes; 04 §9.1
`telemetry.otlp.endpoint`): **`otel-collector.observability.svc:4317`** (OTLP gRPC),
**`http://otel-collector.observability.svc.cluster.local:4318`** (OTLP HTTP, `/v1/traces`,
`/v1/metrics`, `/v1/logs`). The Service has `internalTrafficPolicy: Local` (chart default for a
DaemonSet): each pod reaches the collector on its own node. The collector listens on its pod IP
only, so `kubectl port-forward` to it does not work; send from a pod.

### Smoke results (`telemetry/collector/smoke.sh`, bead adc-njl.11)

Checks: DaemonSet ready and Service ports; then from a busybox pod in namespace
`adc-smoke-collector` (deleted afterwards), each with a fresh random id, OTLP/HTTP JSON to
`otel-collector.observability.svc.cluster.local:4318`: a span is found in Tempo by trace id, its
`api_key` (span) and `client_secret` (resource) attributes are absent there while `smoke.id` and
`gen_ai.usage.input_tokens` are kept; a log record is found in Loki; a gauge is returned by Thanos
Query. The latest kagent controller and agentgateway controller log lines (as `kubectl logs`
shows them) are found in Loki. A throwaway Gateway with a ClusterIP AgentgatewayParameters: a log
line of its proxy is found in Loki and its `agentgateway_config_synchronized` metric, scraped from
`:15020`, in Thanos Query. Needs `curl`, `jq` and `od` on the host.

2026-12-12: `helm uninstall`, `install.sh` from nothing (10s), second run (8s) changed nothing
(DaemonSet generation 1, same pod, no restart); then `platform/smoke.sh` (1m59s for all areas):

```
PASS daemonset/otel-collector-agent ready (1/1)
PASS Service otel-collector ports
PASS OTLP span accepted by the collector
PASS span found in Tempo by trace id
PASS span attribute api_key absent in Tempo
PASS resource attribute client_secret absent in Tempo
PASS ordinary attributes kept (smoke.id, gen_ai.usage.input_tokens)
PASS OTLP log record accepted by the collector
PASS log record found in Loki by id
PASS OTLP metric accepted by the collector
PASS metric found in Thanos Query
PASS kagent controller log line found in Loki
PASS agentgateway controller log line found in Loki
PASS throwaway Gateway proxy Available
PASS agentgateway proxy log line found in Loki
PASS agentgateway proxy metric (:15020) found in Thanos
ALL PASS
PLATFORM PASS
```
