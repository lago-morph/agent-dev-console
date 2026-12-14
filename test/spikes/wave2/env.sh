#!/usr/bin/env bash
# Shared environment of the wave-2 spikes (README of charts/adc-inbound-proxy/dev for the base).
#   env.sh up     apply manifests.yaml, add the w2-stub routes to the proxy's routing table
#   env.sh down   delete them and restore the dev routing table (routes.in.yaml)
# Sourced by the spikes' run.sh for the helpers (K, caller, token_to_caller, rehash_apply).
set -uo pipefail
CTX=kind-agent-dev-console-dev
NS=adc-system
K=(kubectl --context "$CTX")
W2=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
ROOT=$(cd "$W2/../../.." && pwd)
DEV=$ROOT/charts/adc-inbound-proxy/dev
GO_IMAGE=$(sed -n 's/^GO_IMAGE *:= *//p' "$ROOT/Makefile")
INT=http://adc-internal.$NS.svc.cluster.local
EXT=http://adc-edge.$NS.svc.cluster.local

caller() { "${K[@]}" -n spike-w2 exec deploy/w2-caller -c a2a-caller -- "$@"; }

# The ep-bearer token goes from the Secret into a file in the caller pod; never printed.
token_to_caller() {
  "${K[@]}" -n "$NS" get secret adc-cred-ep-bearer-token -o jsonpath='{.data.value}' | base64 -d |
    "${K[@]}" -n spike-w2 exec -i deploy/w2-caller -c a2a-caller -- sh -c 'cat >/tmp/tok'
}

# rehash_apply <routes yaml on stdin>: fill in the hashes (dev/rehash) and apply as ConfigMap.
rehash_apply() {
  mkdir -p "$ROOT/.cache/home"
  docker run --rm -i -u "$(id -u):$(id -g)" -v "$ROOT":/src -w /src -e HOME=/src/.cache/home \
    -e GOCACHE=/src/.cache/go-build -e GOMODCACHE=/src/.cache/go-mod -e GOTOOLCHAIN=local \
    -e GOFLAGS=-buildvcs=false -e GOMAXPROCS=3 "$GO_IMAGE" go run ./charts/adc-inbound-proxy/dev/rehash \
    >"$ROOT/.cache/w2-routes.yaml" || return 1
  "${K[@]}" -n "$NS" create configmap adc-inbound-routes --from-file=routes.yaml="$ROOT/.cache/w2-routes.yaml" \
    --dry-run=client -o yaml | "${K[@]}" apply -f - >/dev/null
}

# The dev table plus w2-stub on both Endpoints (routes sorted by Endpoint, then Runtime Agent).
w2_routes() {
  awk '{print}
    /runtimeAgent: recorder-stub, worker: recorder, upstreamPath: \/ep-bearer\/recorder-stub/ {
      print "- {endpoint: ep-bearer, runtimeAgent: w2-stub, worker: w2, upstreamPath: /ep-bearer/w2-stub}"}
    /runtimeAgent: recorder-stub, worker: recorder, upstreamPath: \/ep-open\/recorder-stub/ {
      print "- {endpoint: ep-open, runtimeAgent: w2-stub, worker: w2, upstreamPath: /ep-open/w2-stub}"}' "$DEV/routes.in.yaml"
}

up() {
  "${K[@]}" apply -f "$W2/manifests.yaml" >/dev/null || return 1
  "${K[@]}" -n spike-w2 rollout status deploy/w2-caller --timeout 120s >/dev/null || return 1
  "${K[@]}" -n adc-runtime wait --for=condition=Ready agent/w2-stub --timeout 180s >/dev/null || return 1
  w2_routes | rehash_apply || return 1
  # Wait until the proxy serves the new route (it reloads the ConfigMap without restart).
  for _ in $(seq 1 60); do
    code=$(caller curl -s -o /dev/null -w '%{http_code}' -X POST -H 'Content-Type: application/json' \
      -d '{}' "$INT/ep-open/w2-stub") && [[ "$code" != 404 ]] && { echo "env up (route served, $code)"; return 0; }
    sleep 1
  done
  echo "w2-stub route not served" >&2; return 1
}

down() {
  rehash_apply <"$DEV/routes.in.yaml"
  "${K[@]}" delete -f "$W2/manifests.yaml" --ignore-not-found --wait=false >/dev/null
  echo "env down"
}

if [[ "${BASH_SOURCE[0]}" == "$0" ]]; then
  case "${1:-up}" in up) up ;; down) down ;; *) echo "usage: $0 up|down" >&2; exit 2 ;; esac
fi

# spans <trace-id-hex>: every span of that trace in the dev collector's file exporter, one line
# each: service, span name, kind, span id, parent span id, selected attributes.
spans() {
  "${K[@]}" -n otel exec deploy/otel-collector -c reader -- grep -h "$1" /data/otel/traces.jsonl 2>/dev/null |
    python3 "$W2/spans.py" "$1"
}
