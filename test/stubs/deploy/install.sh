#!/usr/bin/env bash
# Builds the test stub images (test/stubs/<name>/), loads them into the kind cluster of the given
# kube context and deploys them into namespace adc-stubs. Idempotent; re-running after a code
# change rebuilds the images and restarts only the Deployments whose image changed.
#   ./install.sh <context>                          the four MVP stubs (docs/10 §6.1 row C10)
#   STUBS="echo-origin agent-recorder" ./install.sh <context>
#                                                   another set; agent-recorder, stub-mcp and mock-oidc are
#                                                   deployed only when named here
#   CERT_WAIT=1500 ./install.sh <context>           wait up to N s for ClusterIssuer adc-private-ca
#                                                   (default 0: skip the echo-origin Certificate
#                                                   if the issuer is missing; HTTP only)
#   ADC_DOCKER_BUILD_ARGS="..." ./install.sh <context>
#                                                   extra "docker build" arguments, split at
#                                                   spaces (default none), for a host whose
#                                                   builds need them, e.g. --build-context
#                                                   to take the pinned base image from a mirror
DEPLOY_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=lib.sh
. "$DEPLOY_DIR/lib.sh"

SRC="$(cd "$DEPLOY_DIR/.." && pwd)"
STUBS="${STUBS:-echo-origin stub-llm a2a-caller hook-sender}"
CERT_WAIT="${CERT_WAIT:-0}"
read -r -a BUILD_ARGS <<<"${ADC_DOCKER_BUILD_ARGS:-}"

k get nodes >/dev/null || die "cluster $CLUSTER is not reachable (context $CTX)"

tmp="$(mktemp)"; trap 'rm -f "$tmp"' EXIT
for s in $STUBS; do
  [ -f "$SRC/$s/Dockerfile" ] && [ -f "$DEPLOY_DIR/manifests/$s.yaml" ] || die "unknown stub $s"
  log "build adc-stub-$s:dev"
  docker build -q "${BUILD_ARGS[@]}" -t "adc-stub-$s:dev" -f "$SRC/$s/Dockerfile" "$SRC" >/dev/null 2>"$tmp" \
    || { cat "$tmp" >&2; die "docker build of $s failed"; }
  log "kind load adc-stub-$s:dev"
  kind load docker-image "adc-stub-$s:dev" --name "$CLUSTER" >/dev/null 2>"$tmp" \
    || { cat "$tmp" >&2; die "kind load of $s failed"; }
done

k apply -f "$DEPLOY_DIR/manifests/00-namespace.yaml" >/dev/null

for s in $STUBS; do
  id="$(docker image inspect "adc-stub-$s:dev" --format '{{.Id}}')"
  sed "s|__IMAGE_ID__|${id}|" "$DEPLOY_DIR/manifests/$s.yaml" | k apply -f - >/dev/null
  log "applied $s (image ${id:7:12})"
done

case " $STUBS " in *" echo-origin "*)
  waited=0
  until k get clusterissuer adc-private-ca >/dev/null 2>&1; do
    if [ "$waited" -ge "$CERT_WAIT" ]; then break; fi
    log "waiting for ClusterIssuer adc-private-ca ..."; sleep 30; waited=$((waited + 30))
  done
  if k get clusterissuer adc-private-ca >/dev/null 2>&1; then
    k apply -f "$DEPLOY_DIR/manifests/echo-origin-certificate.yaml" >/dev/null
    if k -n "$NS" wait --for=condition=Ready certificate/echo-origin --timeout=120s >/dev/null; then
      log "Certificate echo-origin Ready (Secret echo-origin-tls)"
    else
      log "WARNING: Certificate echo-origin not Ready yet"
    fi
  else
    log "WARNING: ClusterIssuer adc-private-ca missing; echo-origin serves HTTP only until install.sh is re-run"
  fi
esac

for s in $STUBS; do
  k -n "$NS" rollout status "deploy/$s" --timeout=180s >/dev/null || die "deploy/$s not ready"
  log "deploy/$s ready"
done
# echo-origin starts its https listener only once kubelet has put the Secret into the pod (it may
# appear after the pod starts): wait for it, so smoke.sh right after install.sh finds it up.
if [ -n "$(k -n "$NS" get secret echo-origin-tls --ignore-not-found -o name 2>/dev/null)" ] \
   && [[ " $STUBS " == *" echo-origin "* ]]; then
  waited=0
  until k -n "$NS" logs deploy/echo-origin 2>/dev/null | grep -q '"listener": "https", "port"'; do
    [ "$waited" -lt 180 ] || die "echo-origin https listener not up after 180 s"
    sleep 3; waited=$((waited + 3))
  done
  log "echo-origin https listener up"
fi
log "stubs installed in namespace $NS (context $CTX)"
