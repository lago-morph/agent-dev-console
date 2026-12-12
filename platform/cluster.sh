#!/usr/bin/env bash
# Creates the kind cluster agent-dev-console-mvp (if missing) and installs Calico from the pins in
# versions.yaml. Idempotent: rerunning converges an existing cluster.
. "$(dirname "$0")/lib.sh"

NODE_IMAGE="$(pin kubernetes.kindNodeImage)"
CALICO_VERSION="$(pin calico.version)"
CALICO_OPERATOR_URL="$(pin calico.install)"
CALICO_CRDS_URL="${CALICO_OPERATOR_URL%/*}/operator-crds.yaml"

# The node image is the host's ai-sandbox pin; it must be the one versions.yaml records.
# ADC_SKIP_KIND_IMAGE_CHECK=1 (optional; README "Cloud sandbox") skips this check on a host that
# is not an ai-sandbox host and has no ai-sandbox-kind-image; the versions.yaml pin is then used.
if [ "${ADC_SKIP_KIND_IMAGE_CHECK:-0}" != 1 ]; then
  host_image="$(ai-sandbox-kind-image)"
  [ "$host_image" = "$NODE_IMAGE" ] \
    || die "ai-sandbox-kind-image is $host_image, versions.yaml pins $NODE_IMAGE: ask the owner"
fi

# Optional settings for hosts whose containers have no direct way out (README "Cloud sandbox").
# Unset, nothing here changes anything.
#   ADC_KIND_CONFIG_EXTRA     file of extra top-level kind config keys appended to
#                             kind-config.yaml at creation (kind-config-cloud-sandbox.yaml)
#   ADC_NODE_HTTPS_PROXY      proxy URL the node can reach; given to kind at creation as
#                             HTTPS_PROXY (kind hands it to the node's containerd, with NO_PROXY)
#   ADC_NODE_CA_FILE          PEM file of a CA the node's containerd must trust (a TLS-terminating
#                             proxy); added to the node's trust store
#   ADC_NODE_DOCKERHUB_MIRROR registry mirror the node's containerd fetches docker.io content
#                             from first, e.g. https://mirror.gcr.io. Capability "pull" only:
#                             every reference (tag or digest) is still resolved at Docker Hub, so
#                             the mirror serves content by digest and cannot substitute an image.
#                             Needs containerd's registry config_path
#                             (kind-config-cloud-sandbox.yaml)
NODE="${CLUSTER}-control-plane"

node_settings() {
  local changed=0 want
  if [ -n "${ADC_NODE_CA_FILE:-}" ]; then
    [ -r "$ADC_NODE_CA_FILE" ] || die "ADC_NODE_CA_FILE $ADC_NODE_CA_FILE is not readable"
    if ! docker exec "$NODE" cat /usr/local/share/ca-certificates/adc-node-ca.crt 2>/dev/null \
         | cmp -s - "$ADC_NODE_CA_FILE"; then
      log "node: trusting the CA in $ADC_NODE_CA_FILE"
      docker exec -i "$NODE" sh -c 'cat >/usr/local/share/ca-certificates/adc-node-ca.crt && update-ca-certificates >/dev/null' \
        <"$ADC_NODE_CA_FILE"
      changed=1
    fi
  fi
  if [ -n "${ADC_NODE_DOCKERHUB_MIRROR:-}" ]; then
    want="$(printf 'server = "https://registry-1.docker.io"\n\n[host."%s"]\n  capabilities = ["pull"]\n' "$ADC_NODE_DOCKERHUB_MIRROR")"
    if [ "$(docker exec "$NODE" cat /etc/containerd/certs.d/docker.io/hosts.toml 2>/dev/null)" != "$want" ]; then
      log "node: docker.io mirror $ADC_NODE_DOCKERHUB_MIRROR"
      printf '%s\n' "$want" | docker exec -i "$NODE" sh -c 'mkdir -p /etc/containerd/certs.d/docker.io && cat >/etc/containerd/certs.d/docker.io/hosts.toml'
    fi
  fi
  # containerd reads the trust store at start (hosts.toml it reads per pull).
  if [ "$changed" = 1 ]; then docker exec "$NODE" systemctl restart containerd; fi
}

if kind get clusters 2>/dev/null | grep -qx "$CLUSTER"; then
  log "kind cluster $CLUSTER exists"
  k get nodes >/dev/null 2>&1 || kind export kubeconfig --name "$CLUSTER"
else
  log "creating kind cluster $CLUSTER"
  # kind create also makes $CTX the current context of ~/.kube/config. The scripts never rely
  # on the current context (always --context) and never switch it.
  kind_config="$PLATFORM_DIR/kind-config.yaml"
  if [ -n "${ADC_KIND_CONFIG_EXTRA:-}" ]; then
    # kind-config.yaml plus the extra top-level keys, as one file; stop if either cannot be read.
    [ -r "$ADC_KIND_CONFIG_EXTRA" ] || die "ADC_KIND_CONFIG_EXTRA $ADC_KIND_CONFIG_EXTRA is not readable"
    kind_config="$(mktemp)"
    trap 'rm -f "$kind_config"' EXIT
    cat "$PLATFORM_DIR/kind-config.yaml" "$ADC_KIND_CONFIG_EXTRA" >"$kind_config" \
      || die "cannot write the merged kind config $kind_config"
  fi
  (
    if [ -n "${ADC_NODE_HTTPS_PROXY:-}" ]; then
      unset http_proxy https_proxy HTTP_PROXY
      export HTTPS_PROXY="$ADC_NODE_HTTPS_PROXY"
    fi
    kind create cluster --name "$CLUSTER" --image "$NODE_IMAGE" --config "$kind_config"
  )
fi
node_settings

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
