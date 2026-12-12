#!/usr/bin/env bash
# Installs or upgrades Vault (official chart) in namespace vault. Idempotent. Does not
# initialise or unseal: vault-init.sh and vault-unseal.sh do.
. "$(dirname "$0")/lib.sh"

log "installing Vault chart $VAULT_CHART_VERSION"
helm --kube-context "$CTX" upgrade --install vault vault \
  --repo "$VAULT_CHART_REPO" --version "$VAULT_CHART_VERSION" \
  --namespace vault --create-namespace \
  -f "$HERE/vault-values.yaml" --wait=false >/dev/null

log "waiting for vault-0 to run (it is not Ready until unsealed)"
for _ in $(seq 1 60); do
  [ "$(k -n vault get pod vault-0 -o jsonpath='{.status.containerStatuses[0].started}' 2>/dev/null)" = "true" ] && break
  sleep 5
done
[ "$(k -n vault get pod vault-0 -o jsonpath='{.status.containerStatuses[0].started}')" = "true" ] || die "vault-0 did not start"
