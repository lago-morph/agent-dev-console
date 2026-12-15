#!/usr/bin/env bash
# Vault on the MVP cluster (bead adc-njl.7; 00 §21.2, §21.6): one server with raft storage on a
# PVC in namespace vault, initialised once (master secrets to $SECRETS_DIR/vault, init.sh),
# unsealed (unseal.sh), then configured with the root token: KV v2 engine at adc/, policy admin,
# file audit device. ESO's auth method, policy and role: ../eso/install.sh. Idempotent.
# Not exposed outside the cluster (owner question 4 of adc-njl.1 is unanswered).
# shellcheck source=SCRIPTDIR/../lib.sh
. "$(dirname "$0")/../lib.sh"
# shellcheck source=SCRIPTDIR/vault-lib.sh
. "$(dirname "$0")/vault-lib.sh"
DIR="$(cd "$(dirname "$0")" && pwd)"

image="$(pin vault.images.vault)"   # repository:tag@digest
chart_version="$(pin vault.chart.version)"
log "Vault chart $chart_version, image $image"
# Run helm from / so the chart name "vault" is not taken for a local directory (platform/vault).
(cd / && helm --kube-context "$CTX" upgrade --install vault "$(pin vault.chart.name)" \
  --repo "$(pin vault.chart.repo)" --version "$chart_version" \
  --namespace "$VAULT_NS" --create-namespace \
  -f "$DIR/values.yaml" \
  --set-string server.image.repository="${image%%:*}" --set-string server.image.tag="${image#*:}" \
  --wait=false >/dev/null)

log "waiting for $VAULT_POD to run (it is not Ready until unsealed)"
started() { k -n "$VAULT_NS" get pod "$VAULT_POD" -o jsonpath='{.status.containerStatuses[0].started}' 2>/dev/null; }
for _ in $(seq 1 60); do
  [ "$(started)" = "true" ] && [ -n "$(vault_status)" ] && break
  sleep 5
done
[ "$(started)" = "true" ] || die "$VAULT_POD did not start"

"$DIR/init.sh"
"$DIR/unseal.sh"
k -n "$VAULT_NS" wait --for=condition=Ready "pod/$VAULT_POD" --timeout=120s >/dev/null

mounts="$(vault_root secrets list -format=json)"
if [ "$(jq -r '."adc/".type // empty' <<<"$mounts")" = "kv" ]; then
  log "KV engine at adc/ exists"
else
  log "enabling KV v2 at adc/"
  vault_root secrets enable -path=adc -version=2 -description="agent-dev-console secrets (ESO)" kv >/dev/null
fi
[ "$(vault_root secrets list -format=json | jq -r '."adc/".options.version')" = "2" ] || die "adc/ is not KV v2"

log "writing policy admin"
vault_root_stdin policy write admin - <"$DIR/admin-policy.hcl" >/dev/null

# File audit device on the data PVC: every request with its client (entity, role, SA) and path,
# values HMAC'd (basis of 07 IT-ESO-08). Read it with
#   kubectl --context kind-agent-dev-console-mvp -n vault exec vault-0 -- cat /vault/data/audit/vault-audit.log
if [ -n "$(vault_root audit list -format=json 2>/dev/null | jq -r '."file/" // empty | .type')" ]; then
  log "Vault audit device file/ exists"
else
  log "enabling Vault file audit device -> $VAULT_AUDIT_FILE"
  k -n "$VAULT_NS" exec "$VAULT_POD" -- mkdir -p "$(dirname "$VAULT_AUDIT_FILE")"
  vault_root audit enable -path=file file file_path="$VAULT_AUDIT_FILE" mode=0600 >/dev/null
fi
# Signing key of the Inbound Auth Proxy's identity JWT (charts/adc-inbound-proxy values
# identityJwt.signingKey: remote key adc/inbound-identity-key, property value; docs/04 §3.17,
# 00 §26.1 item 1). Random, made once and piped into vault-0, never printed; a rerun keeps it.
if vault_root kv get -field=value adc/inbound-identity-key >/dev/null 2>&1; then
  log "Vault adc/inbound-identity-key exists"
else
  log "writing a random signing key to Vault adc/inbound-identity-key (property value)"
  head -c 32 /dev/urandom | od -An -tx1 | tr -d ' \n' \
    | vault_root_stdin kv put adc/inbound-identity-key value=- >/dev/null
fi
log "Vault ready: http://vault.vault.svc:8200 (in-cluster only), KV v2 at adc/"
