#!/usr/bin/env bash
# Builds the test stub images (test/stubs/<name>/), loads them into the dev kind cluster and
# deploys them into namespace adc-stubs. Idempotent; re-running after a code change rebuilds the
# images and restarts only the Deployments whose image changed.
#   ./install.sh                 all stubs
#   STUBS="echo-origin stub-llm" ./install.sh
#   CERT_WAIT=1500 ./install.sh  wait up to N s for ClusterIssuer adc-private-ca (default 0: skip
#                                the echo-origin Certificate if the issuer is missing; HTTP only)
STUBS_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../../lib.sh
. "$STUBS_DIR/../../lib.sh"

REPO_ROOT="$(cd "$STUBS_DIR/../../../.." && pwd)"
SRC="$REPO_ROOT/test/stubs"
NS="adc-stubs"
ALL_STUBS="echo-origin stub-llm agent-recorder a2a-caller hook-sender stub-mcp"
STUBS="${STUBS:-$ALL_STUBS}"
CERT_WAIT="${CERT_WAIT:-0}"

k get nodes >/dev/null || die "cluster $CLUSTER is not reachable (context $CTX)"

tmp="$(mktemp)"; trap 'rm -f "$tmp"' EXIT
for s in $STUBS; do
  [ -f "$SRC/$s/Dockerfile" ] || die "unknown stub $s"
  log "build adc-stub-$s:dev"
  docker build -q -t "adc-stub-$s:dev" -f "$SRC/$s/Dockerfile" "$SRC" >/dev/null 2>"$tmp" \
    || { cat "$tmp" >&2; die "docker build of $s failed"; }
  log "kind load adc-stub-$s:dev"
  kind load docker-image "adc-stub-$s:dev" --name "$CLUSTER" >/dev/null 2>"$tmp" \
    || { cat "$tmp" >&2; die "kind load of $s failed"; }
done

k apply -f "$STUBS_DIR/manifests/00-namespace.yaml" >/dev/null

for s in $STUBS; do
  id="$(docker image inspect "adc-stub-$s:dev" --format '{{.Id}}')"
  sed "s|__IMAGE_ID__|${id}|" "$STUBS_DIR/manifests/$s.yaml" | k apply -f - >/dev/null
  log "applied $s (image ${id:7:12})"
done

case " $STUBS " in *" echo-origin "*)
  waited=0
  until k get clusterissuer adc-private-ca >/dev/null 2>&1; do
    if [ "$waited" -ge "$CERT_WAIT" ]; then break; fi
    log "waiting for ClusterIssuer adc-private-ca (area net) ..."; sleep 30; waited=$((waited + 30))
  done
  if k get clusterissuer adc-private-ca >/dev/null 2>&1; then
    k apply -f "$STUBS_DIR/manifests/echo-origin-certificate.yaml" >/dev/null
    k -n "$NS" wait --for=condition=Ready certificate/echo-origin --timeout=120s >/dev/null \
      && log "Certificate echo-origin Ready (Secret echo-origin-tls)" \
      || log "WARNING: Certificate echo-origin not Ready yet"
  else
    log "WARNING: ClusterIssuer adc-private-ca missing; echo-origin serves HTTP only until install.sh is re-run"
  fi
esac

for s in $STUBS; do
  k -n "$NS" rollout status "deploy/$s" --timeout=180s >/dev/null || die "deploy/$s not ready"
  log "deploy/$s ready"
done
log "stubs installed in namespace $NS"
