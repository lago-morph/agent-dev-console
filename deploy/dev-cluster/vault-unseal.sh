#!/usr/bin/env bash
# Unseals vault-0 with the keys in ~/.secrets/agent-dev-console/vault. Run after every restart
# of the pod (or of the kind node / Docker / the host). Idempotent. Prints no key.
. "$(dirname "$0")/lib.sh"

[ -s "$VAULT_KEYS_FILE" ] || die "$VAULT_KEYS_FILE is missing"
sealed() { { k -n vault exec vault-0 -- vault status -format=json 2>/dev/null || true; } | jq -r ".sealed"; }
s="$(sealed)"
[ "$s" = "false" ] && { log "Vault is unsealed"; exit 0; }
[ "$s" = "true" ] || die "cannot read vault status from vault-0 (is it running? vault.sh)"

threshold="$(jq -r '.unseal_threshold' "$VAULT_KEYS_FILE")"
for i in $(seq 0 $((threshold - 1))); do
  # The key goes from the file into vault-0 on stdin ("vault write sys/unseal key=-" reads
  # the value there; sys/unseal needs no token); only progress fields of the answer are shown.
  jq -r ".unseal_keys_b64[$i]" "$VAULT_KEYS_FILE" \
    | k -n vault exec -i vault-0 -- vault write -format=json sys/unseal key=- \
    | jq -c '{sealed: .data.sealed, progress: .data.progress, t: .data.t}'
done
[ "$(sealed)" = "false" ] || die "Vault is still sealed"
log "Vault is unsealed"
