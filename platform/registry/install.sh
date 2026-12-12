#!/usr/bin/env bash
# In-cluster OCI registry for the harness image (bead adc-njl.3; SP-21, 06 V-28): Substrate's
# atelet pulls Agent images itself from a registry, never from the node's containerd, so
# `kind load` is not enough. The manifest is the harness image epic's (C8):
# images/harness/registry.yaml (namespace adc-registry, Service registry with the pinned
# ClusterIP 10.96.200.10:5000). It is applied as it is, never copied or edited here:
#   - from the checkout when images/harness/registry.yaml exists in it (once C8 is merged);
#   - else from git ref HARNESS_REF (default origin/claude/harness-image), read with git show.
# The ClusterIP is per cluster: the same address on agent-dev-console-dev does not clash.
# No node containerd configuration is needed: atelet (go-containerregistry) speaks plain HTTP to
# private IPs such as the ClusterIP, and plain pods do not pull from this registry.
# Run by gateway/install.sh (step registry); can run alone. Idempotent. Pushes no image.
# shellcheck source=lib.sh
. "$(dirname "$0")/../lib.sh"

REL="images/harness/registry.yaml"
REPO="$(git -C "$PLATFORM_DIR" rev-parse --show-toplevel)"
REF="${HARNESS_REF:-origin/claude/harness-image}"

if [ -f "$REPO/$REL" ]; then
  log "registry: applying $REL from the checkout"
  k apply -f "$REPO/$REL" >/dev/null
else
  git -C "$REPO" cat-file -e "$REF:$REL" 2>/dev/null \
    || die "$REL is neither in the checkout nor at $REF (git fetch origin ${REF#origin/}, or set HARNESS_REF)"
  log "registry: applying $REL from $REF ($(git -C "$REPO" rev-parse --short "$REF"))"
  git -C "$REPO" show "$REF:$REL" | k apply -f - >/dev/null
fi
k -n adc-registry rollout status deployment/registry --timeout=180s >/dev/null
log "registry: adc-registry/registry at $(k -n adc-registry get service registry -o jsonpath='{.spec.clusterIP}'):5000"
