#!/usr/bin/env bash
# External Secrets Operator and its Vault wiring on the MVP cluster (bead adc-njl.7; 00 §21.2):
#   1. ESO (Helm, namespace external-secrets)
#   2. Vault: Kubernetes auth at auth/kubernetes, policy eso, role eso
#   3. ClusterSecretStore platform-store -> Vault KV v2 at adc/
# Idempotent. Needs Vault installed, initialised and unsealed (../vault/install.sh, or
# ../vault/unseal.sh after a restart). Prints no secret: the root token goes into vault-0 on stdin.
# shellcheck source=SCRIPTDIR/../lib.sh
. "$(dirname "$0")/../lib.sh"
# shellcheck source=SCRIPTDIR/../vault/vault-lib.sh
. "$(dirname "$0")/../vault/vault-lib.sh"
DIR="$(cd "$(dirname "$0")" && pwd)"

ESO_NS="external-secrets"
ESO_SA="external-secrets"
STORE="platform-store"

image="$(pin externalSecrets.images.externalSecrets)"   # repository:tag@digest
repo="${image%%:*}" tag="${image#*:}"
chart_version="$(pin externalSecrets.chart.version)"
log "ESO chart $chart_version, image $image"
# Run helm from / so a chart name is never taken for a local directory.
(cd / && helm --kube-context "$CTX" upgrade --install external-secrets "$(pin externalSecrets.chart.name)" \
  --repo "$(pin externalSecrets.chart.repo)" --version "$chart_version" \
  --namespace "$ESO_NS" --create-namespace \
  -f "$DIR/values.yaml" \
  --set-string image.repository="$repo" --set-string image.tag="$tag" \
  --set-string webhook.image.repository="$repo" --set-string webhook.image.tag="$tag" \
  --set-string certController.image.repository="$repo" --set-string certController.image.tag="$tag" \
  --wait --timeout 5m >/dev/null)

[ "$(vault_status | jq -r .sealed)" = "false" ] \
  || die "Vault is sealed or not reachable; run ../vault/install.sh or ../vault/unseal.sh"

auths="$(vault_root auth list -format=json)"
if [ "$(jq -r '."kubernetes/".type // empty' <<<"$auths")" = "kubernetes" ]; then
  log "Vault auth method kubernetes/ exists"
else
  log "enabling Vault auth method kubernetes/"
  vault_root auth enable -path=kubernetes kubernetes >/dev/null
fi
# Vault runs in the cluster: it uses its own service account token and CA to call TokenReview
# (ClusterRoleBinding vault-server-binding -> system:auth-delegator, from the Vault chart).
vault_root write auth/kubernetes/config kubernetes_host=https://kubernetes.default.svc:443 >/dev/null
log "writing Vault policy eso"
vault_root_stdin policy write eso - <"$DIR/vault-policy-eso.hcl" >/dev/null
log "writing Vault role auth/kubernetes/role/eso"
vault_root write auth/kubernetes/role/eso \
  bound_service_account_names="$ESO_SA" bound_service_account_namespaces="$ESO_NS" \
  audience=vault policies=eso token_ttl=1h token_max_ttl=4h >/dev/null

log "ClusterSecretStore $STORE"
k apply -f "$DIR/cluster-secret-store.yaml" >/dev/null
k wait --for=condition=Ready "clustersecretstore/$STORE" --timeout=120s >/dev/null
log "ClusterSecretStore $STORE Ready"
