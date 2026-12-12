#!/usr/bin/env bash
# OpenTelemetry Collector for the dev cluster (bead adc-6qj.2; 07 §1.2 T3 "collector with a file
# exporter"): namespace otel, Service otel-collector (OTLP gRPC 4317 / HTTP 4318), file exporter
# to /data/otel/*.jsonl. Idempotent. DEBUG=1 also enables the debug exporter (values-debug.yaml).
. "$(dirname "$0")/../../lib.sh"
DIR="$(cd "$(dirname "$0")" && pwd)"

OTEL_CHART_VERSION="0.184.3"          # app (otelcol-contrib) 0.166.0, latest release 2026-12
OTEL_CHART_REPO="https://open-telemetry.github.io/opentelemetry-helm-charts"
OTEL_NS="otel"

extra=()
[ "${DEBUG:-0}" = 1 ] && extra=(-f "$DIR/values-debug.yaml")
log "opentelemetry-collector chart ${OTEL_CHART_VERSION}${extra:+ (+debug exporter)}"
helm upgrade --install otel-collector opentelemetry-collector \
  --repo "$OTEL_CHART_REPO" --version "$OTEL_CHART_VERSION" \
  --kube-context "$CTX" --namespace "$OTEL_NS" --create-namespace \
  -f "$DIR/values.yaml" "${extra[@]}" --wait --timeout 5m
k -n "$OTEL_NS" get svc otel-collector
