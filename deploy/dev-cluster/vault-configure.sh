#!/usr/bin/env bash
# Base Vault configuration with the root token: KV v2 engine at adc/ and the admin policy.
# Idempotent. (OIDC login: vault-oidc.sh. ESO wiring: a later bead.)
. "$(dirname "$0")/lib.sh"

mounts="$(vault_root secrets list -format=json)"
if [ "$(jq -r '."adc/".type // empty' <<<"$mounts")" = "kv" ]; then
  log "KV engine at adc/ exists"
else
  log "enabling KV v2 at adc/"
  vault_root secrets enable -path=adc -version=2 -description="agent-dev-console secrets (ESO)" kv
fi
[ "$(vault_root secrets list -format=json | jq -r '."adc/".options.version')" = "2" ] || die "adc/ is not KV v2"

log "writing policy admin"
vault_root_stdin policy write admin - <"$HERE/admin-policy.hcl"
