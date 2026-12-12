#!/usr/bin/env bash
# The MVP's one OpenTelemetry Collector (bead adc-njl.11; 00 §8, 04 §8.6, §9.3): a DaemonSet in
# namespace observability, Service otel-collector (OTLP gRPC 4317, HTTP 4318), exporting traces to
# Tempo, metrics to Thanos Receive and logs to Loki (telemetry/backends). Chart and contrib image
# from versions.yaml (openTelemetryCollector), configuration in values.yaml.
# Idempotent: helm upgrade --install.
# shellcheck source-path=SCRIPTDIR source=../../lib.sh
. "$(dirname "$0")/../../lib.sh"
HERE="$(cd "$(dirname "$0")" && pwd)"
NS=observability

repo="$(pin openTelemetryCollector.chart.repo)"
chart="$(pin openTelemetryCollector.chart.name)"
version="$(pin openTelemetryCollector.chart.version)"
image="$(pin openTelemetryCollector.images.collector)"   # <repository>:<tag>@<digest>
tag="${image#*:}"; tag="${tag%@*}"
digest="${image#*@}"
[ "${image%%:*}" = otel/opentelemetry-collector-contrib ] || die "unexpected collector image $image"

k create namespace "$NS" --dry-run=client -o yaml | k apply -f - >/dev/null
log "otel-collector: chart $chart $version, image $tag"
# From /: helm would take a directory named like the chart in the working directory as the chart.
(cd / && helm --kube-context "$CTX" upgrade --install otel-collector "$chart" --repo "$repo" \
  --version "$version" --namespace "$NS" -f "$HERE/values.yaml" \
  --set-string image.tag="$tag" --set-string image.digest="$digest" \
  --wait --timeout 5m >/dev/null)
k -n "$NS" rollout status daemonset/otel-collector-agent --timeout=180s
log "otel-collector ready: otel-collector.$NS.svc:4317 (OTLP gRPC), :4318 (OTLP HTTP)"
