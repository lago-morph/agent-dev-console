#!/usr/bin/env bash
# External Secrets Operator + Vault wiring for the dev cluster (bead adc-6qj.2; 00 §21.2):
#   1. ESO (Helm, namespace external-secrets)
#   2. Vault: Kubernetes auth at auth/kubernetes, policy "eso", role "eso", file audit device
#   3. ClusterSecretStore adc-store -> Vault KV v2 at adc/
# Idempotent. Needs Vault installed, initialised and unsealed (../../up.sh, ../../vault-unseal.sh).
# Prints no secret: the root token goes into vault-0 on stdin (lib.sh vault_root).
. "$(dirname "$0")/../../lib.sh"
DIR="$(cd "$(dirname "$0")" && pwd)"

ESO_CHART_VERSION="2.15.0"            # app v2.15.0 (latest release, 2026-12)
ESO_CHART_REPO="https://charts.external-secrets.io"
ESO_NS="external-secrets"
ESO_SA="external-secrets"
VAULT_AUDIT_FILE="/vault/data/audit/vault-audit.log"   # on the vault-0 data PVC

log "ESO chart ${ESO_CHART_VERSION}"
helm upgrade --install external-secrets external-secrets \
  --repo "$ESO_CHART_REPO" --version "$ESO_CHART_VERSION" \
  --kube-context "$CTX" --namespace "$ESO_NS" --create-namespace \
  -f "$DIR/values.yaml" --wait --timeout 5m

[ "$( { k -n vault exec vault-0 -- vault status -format=json 2>/dev/null || true; } | jq -r .sealed)" = "false" ] \
  || die "Vault is sealed or not reachable; run ../../vault-unseal.sh"

auths="$(vault_root auth list -format=json)"
if [ "$(jq -r '."kubernetes/".type // empty' <<<"$auths")" = "kubernetes" ]; then
  log "Vault auth method kubernetes/ exists"
else
  log "enabling Vault auth method kubernetes/"
  vault_root auth enable -path=kubernetes kubernetes
fi
# Vault runs in the cluster: it uses its own service account token and CA to call TokenReview
# (ClusterRoleBinding vault-server-binding -> system:auth-delegator, from the Vault chart).
vault_root write auth/kubernetes/config kubernetes_host=https://kubernetes.default.svc:443 >/dev/null
log "writing Vault policy eso"
vault_root_stdin policy write eso - <"$DIR/vault-policy-eso.hcl"
log "writing Vault role auth/kubernetes/role/eso"
vault_root write auth/kubernetes/role/eso \
  bound_service_account_names="$ESO_SA" bound_service_account_namespaces="$ESO_NS" \
  audience=vault policies=eso token_ttl=1h token_max_ttl=4h >/dev/null

# File audit device on the data PVC: every request with its client (entity, role, SA) and path,
# values HMAC'd. Used to show who calls Vault (07 IT-ESO-08). Read it with:
#   kubectl -n vault exec vault-0 -- cat /vault/data/audit/vault-audit.log
if [ -n "$(vault_root audit list -format=json 2>/dev/null | jq -r '."file/" // empty | .type')" ]; then
  log "Vault audit device file/ exists"
else
  log "enabling Vault file audit device -> $VAULT_AUDIT_FILE"
  k -n vault exec vault-0 -- mkdir -p "$(dirname "$VAULT_AUDIT_FILE")"
  vault_root audit enable -path=file file file_path="$VAULT_AUDIT_FILE" mode=0600
fi

log "ClusterSecretStore adc-store"
k apply -f "$DIR/cluster-secret-store.yaml"
k wait --for=condition=Ready clustersecretstore/adc-store --timeout=120s
k get clustersecretstore adc-store
