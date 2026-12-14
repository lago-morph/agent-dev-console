#!/usr/bin/env bash
# Deploys the Inbound Auth Proxy and its side ingress into the dev cluster
# kind-agent-dev-console-dev for the wave-2 spikes (bead adc-aek). Idempotent.
# Touches only: image adc-inbound-proxy:dev on the nodes; in adc-system the
# Helm release adc-inbound-proxy, ConfigMap adc-inbound-routes, Secrets
# adc-inbound-identity-key and adc-cred-ep-bearer-token (random values, created
# once, never printed) and the objects of ingress.yaml.
#   charts/adc-inbound-proxy/dev/deploy.sh          # build, load, install, smoke
#   SKIP_BUILD=1 charts/adc-inbound-proxy/dev/deploy.sh
set -euo pipefail
CLUSTER=agent-dev-console-dev
CTX=kind-$CLUSTER
NS=adc-system
DEV=$(cd "$(dirname "$0")" && pwd)
ROOT=$(cd "$DEV/../../.." && pwd)
K=(kubectl --context "$CTX")
GO_IMAGE=$(sed -n 's/^GO_IMAGE *:= *//p' "$ROOT/Makefile")

kind get clusters | grep -qx "$CLUSTER" || { echo "cluster $CLUSTER not found" >&2; exit 1; }

if [[ -z "${SKIP_BUILD:-}" ]]; then
  (cd "$ROOT" && tar -c go.mod go.sum pkg cmd/adc-inbound-proxy |
    docker build -q --cpuset-cpus 0-2 -f cmd/adc-inbound-proxy/Dockerfile -t adc-inbound-proxy:dev -) >/dev/null
  kind load docker-image adc-inbound-proxy:dev --name "$CLUSTER"
fi

# Random Secrets, created once (values never shown).
secret() { # name key
  if ! "${K[@]}" -n "$NS" get secret "$1" >/dev/null 2>&1; then
    head -c 32 /dev/urandom | base64 | tr -d '\n=+/' | "${K[@]}" -n "$NS" create secret generic "$1" --from-file="$2"=/dev/stdin >/dev/null
    echo "created Secret $NS/$1"
  fi
}
secret adc-inbound-identity-key key
secret adc-cred-ep-bearer-token value

# Routing table: fill in the hashes, apply as ConfigMap.
rehash() {
  if command -v go >/dev/null; then
    (cd "$ROOT" && GOMAXPROCS=3 go run ./charts/adc-inbound-proxy/dev/rehash)
  else
    docker run --rm -i -u "$(id -u):$(id -g)" -v "$ROOT":/src -w /src -e HOME=/src/.cache/home \
      -e GOCACHE=/src/.cache/go-build -e GOMODCACHE=/src/.cache/go-mod -e GOTOOLCHAIN=local \
      -e GOFLAGS=-buildvcs=false -e GOMAXPROCS=3 "$GO_IMAGE" go run ./charts/adc-inbound-proxy/dev/rehash
  fi
}
mkdir -p "$ROOT/.cache/home"
rehash <"$DEV/routes.in.yaml" >"$ROOT/.cache/adc-inbound-routes.yaml"
"${K[@]}" -n "$NS" create configmap adc-inbound-routes --from-file=routes.yaml="$ROOT/.cache/adc-inbound-routes.yaml" \
  --dry-run=client -o yaml | "${K[@]}" apply -f - >/dev/null

helm upgrade --install adc-inbound-proxy "$ROOT/charts/adc-inbound-proxy" --kube-context "$CTX" -n "$NS" \
  -f "$DEV/values-dev.yaml" --wait --timeout 3m >/dev/null
"${K[@]}" -n "$NS" rollout restart deploy/adc-inbound >/dev/null   # pick up a rebuilt :dev image
"${K[@]}" -n "$NS" rollout status deploy/adc-inbound --timeout 2m
"${K[@]}" apply -f "$DEV/ingress.yaml" >/dev/null

"$DEV/smoke.sh"
