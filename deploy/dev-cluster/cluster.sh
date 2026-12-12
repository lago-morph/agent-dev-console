#!/usr/bin/env bash
# Creates the kind cluster agent-dev-console-dev (if missing) and installs Calico. Idempotent.
. "$(dirname "$0")/lib.sh"

if kind get clusters 2>/dev/null | grep -qx "$CLUSTER"; then
  log "kind cluster $CLUSTER exists"
  k get nodes >/dev/null 2>&1 || kind export kubeconfig --name "$CLUSTER"
else
  log "creating kind cluster $CLUSTER"
  # Note: kind create also makes kind-$CLUSTER the current context of ~/.kube/config. The
  # scripts never rely on the current context (always --context) and never switch it.
  kind create cluster --name "$CLUSTER" --image "$(ai-sandbox-kind-image)" --config "$HERE/kind-config.yaml"
fi

log "installing Calico $CALICO_VERSION (tigera operator)"
base="https://raw.githubusercontent.com/projectcalico/calico/${CALICO_VERSION}/manifests"
k apply --server-side --force-conflicts -f "$base/operator-crds.yaml" >/dev/null
k apply --server-side --force-conflicts -f "$base/tigera-operator.yaml" >/dev/null
k -n tigera-operator rollout status deploy/tigera-operator --timeout=180s
k wait --for condition=established --timeout=60s crd/installations.operator.tigera.io crd/apiservers.operator.tigera.io >/dev/null
k apply --server-side --force-conflicts -f "$HERE/calico-installation.yaml"

log "waiting for Calico and the node"
for _ in $(seq 1 60); do
  k get tigerastatus calico >/dev/null 2>&1 && break; sleep 5
done
k wait --for condition=Available --timeout=600s tigerastatus/calico
k wait --for condition=Ready --timeout=300s node --all
k -n kube-system rollout status deploy/coredns --timeout=180s
