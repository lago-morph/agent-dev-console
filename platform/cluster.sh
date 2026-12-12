#!/usr/bin/env bash
# Creates the kind cluster agent-dev-console-mvp (if missing) and installs Calico from the pins in
# versions.yaml. Idempotent: rerunning converges an existing cluster.
. "$(dirname "$0")/lib.sh"

NODE_IMAGE="$(pin kubernetes.kindNodeImage)"
CALICO_VERSION="$(pin calico.version)"
CALICO_OPERATOR_URL="$(pin calico.install)"
CALICO_CRDS_URL="${CALICO_OPERATOR_URL%/*}/operator-crds.yaml"

# The node image is the host's ai-sandbox pin; it must be the one versions.yaml records.
host_image="$(ai-sandbox-kind-image)"
[ "$host_image" = "$NODE_IMAGE" ] \
  || die "ai-sandbox-kind-image is $host_image, versions.yaml pins $NODE_IMAGE: ask the owner"

if kind get clusters 2>/dev/null | grep -qx "$CLUSTER"; then
  log "kind cluster $CLUSTER exists"
  k get nodes >/dev/null 2>&1 || kind export kubeconfig --name "$CLUSTER"
else
  log "creating kind cluster $CLUSTER"
  # kind create also makes $CTX the current context of ~/.kube/config. The scripts never rely
  # on the current context (always --context) and never switch it.
  kind create cluster --name "$CLUSTER" --image "$NODE_IMAGE" --config "$PLATFORM_DIR/kind-config.yaml"
fi

log "installing Calico $CALICO_VERSION (tigera operator)"
k apply --server-side --force-conflicts -f "$CALICO_CRDS_URL" >/dev/null
k apply --server-side --force-conflicts -f "$CALICO_OPERATOR_URL" >/dev/null
k -n tigera-operator rollout status deploy/tigera-operator --timeout=180s
k wait --for condition=established --timeout=60s \
  crd/installations.operator.tigera.io crd/apiservers.operator.tigera.io >/dev/null
k apply --server-side --force-conflicts -f "$PLATFORM_DIR/calico-installation.yaml"

log "waiting for Calico, the node and CoreDNS"
for _ in $(seq 1 60); do
  k get tigerastatus calico >/dev/null 2>&1 && break
  sleep 5
done
k wait --for condition=Available --timeout=600s tigerastatus/calico
k wait --for condition=Ready --timeout=300s node --all
k -n kube-system rollout status deploy/coredns --timeout=180s
