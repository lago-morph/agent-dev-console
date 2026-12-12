#!/usr/bin/env bash
# Telemetry backends of the MVP (bead adc-njl.10; 00 §8, 04 §8.6, §9.2) in namespace
# observability: Loki (monolithic, filesystem on a PVC), Tempo (single binary, local storage on a
# PVC), Thanos Receive (remote-write endpoint) + Thanos Query (PromQL API) on local storage.
# One replica each, one tenant, no Grafana, dashboards, alerts or object storage (00 §19.1).
# Charts and versions from versions.yaml (loki, tempo, thanos). Idempotent: helm upgrade --install.
# shellcheck source-path=SCRIPTDIR source=../../lib.sh
. "$(dirname "$0")/../../lib.sh"
HERE="$(cd "$(dirname "$0")" && pwd)"
NS=observability

# release <name> <pin key> <values file>: installs or upgrades the chart pinned at <pin key>.chart.
release() {
  local name="$1" key="$2" values="$3" repo chart version
  repo="$(pin "$key.chart.repo")"
  chart="$(pin "$key.chart.name")"
  version="$(pin "$key.chart.version")"
  log "$name: chart $chart $version"
  if [[ "$repo" == oci://* ]]; then set -- "$repo"; else set -- "$chart" --repo "$repo"; fi
  # From /: helm would take a directory named like the chart in the working directory as the chart.
  (cd / && helm --kube-context "$CTX" upgrade --install "$name" "$@" --version "$version" \
    --namespace "$NS" -f "$HERE/$values" --wait --timeout 10m >/dev/null)
}

k create namespace "$NS" --dry-run=client -o yaml | k apply -f - >/dev/null
# Thanos objstore config, deliberately empty: no object storage (see thanos-values.yaml).
k -n "$NS" create secret generic thanos-objstore-empty --from-literal=config= \
  --dry-run=client -o yaml | k apply -f - >/dev/null
release loki loki loki-values.yaml
release tempo tempo tempo-values.yaml
release thanos thanos thanos-values.yaml

k -n "$NS" rollout status statefulset/loki --timeout=300s
k -n "$NS" rollout status statefulset/tempo --timeout=300s
k -n "$NS" rollout status statefulset/thanos-receive-ingestor --timeout=300s
k -n "$NS" rollout status deployment/thanos-receive-router --timeout=300s
k -n "$NS" rollout status deployment/thanos-query --timeout=300s
log "telemetry backends ready in namespace $NS"
