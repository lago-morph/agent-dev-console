# OpenTelemetry Collector (`otel-collector`)

Bead adc-6qj.2; `07` §1.2 T3 ("OpenTelemetry Collector with a file exporter"), §1.3 (file
exporter JSON parsed by `test/telemetry`), `04` §8.6 (single dev collector).

| What | Value |
|---|---|
| Chart | `opentelemetry-collector` **0.184.3** (open-telemetry/opentelemetry-helm-charts, latest at install time), release `otel-collector`, `mode: deployment`, 1 replica |
| Image | `otel/opentelemetry-collector-contrib:0.166.0` (contrib: the file exporter is not in core; ASM-07) + sidecar `reader` (`busybox:1.37`) |
| Namespace / Service | `otel` / **`otel-collector.otel.svc`**: OTLP gRPC **4317**, OTLP HTTP **4318** (`/v1/traces`, `/v1/metrics`, `/v1/logs`). Jaeger, Zipkin and the self-scrape Prometheus receiver are removed |
| Pipelines | traces / metrics / logs: `otlp` -> file exporter (no processors) |
| Files | `/data/otel/traces.jsonl`, `metrics.jsonl`, `logs.jsonl` — OTLP JSON, one export request per line, flushed every 1 s, rotation 100 MB x 3 backups; on an `emptyDir` (1 Gi): **cleared when the pod is replaced** |
| Debug exporter | off; `DEBUG=1 ./install.sh` adds it (`values-debug.yaml`), `kubectl logs ... -c opentelemetry-collector` |

The collector image is distroless (no shell, no `cat`, no `tar`), so read the files through the
`reader` sidecar:

```sh
C="--context kind-agent-dev-console-dev"
kubectl $C -n otel exec deploy/otel-collector -c reader -- cat /data/otel/traces.jsonl \
  | jq -c '.resourceSpans[].scopeSpans[].spans[] | {traceId, name}'
kubectl $C -n otel cp -c reader "$(kubectl $C -n otel get pod -l app.kubernetes.io/name=opentelemetry-collector -o name | cut -d/ -f2)":/data/otel/traces.jsonl ./traces.jsonl
# start a test from an empty file (the collector keeps its handle; truncate, don't delete):
kubectl $C -n otel exec deploy/otel-collector -c reader -- sh -c ': > /data/otel/traces.jsonl'
```

Prefer filtering by a test-unique `traceId` / `service.name` over truncating, since spikes run
in parallel.

Deviation: `04` §9.1's Helm example has `telemetry.otlp.endpoint:
http://otel-collector.observability.svc:4317`; the dev cluster uses namespace **`otel`**
(shared name for this environment), so the endpoint is `http://otel-collector.otel.svc:4317`.

## Smoke results (2026-12-11, `smoke.sh`)

```
PASS OTLP/HTTP POST /v1/traces accepted          (curl pod in ns adc-smoke-otel, HTTP 200)
PASS OTLP gRPC port 4317 reachable               (TCP connect)
PASS span <traceId> in /data/otel/traces.jsonl
```
