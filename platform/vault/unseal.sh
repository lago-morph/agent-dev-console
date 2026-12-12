#!/usr/bin/env bash
# Unseals vault-0 with the keys in $SECRETS_DIR/vault. Run after every restart of the pod (or of
# the kind node, Docker or the host); install.sh runs it too. Idempotent. Prints no key.
# shellcheck source=SCRIPTDIR/../lib.sh
. "$(dirname "$0")/../lib.sh"
# shellcheck source=SCRIPTDIR/vault-lib.sh
. "$(dirname "$0")/vault-lib.sh"

[ -s "$VAULT_KEYS_FILE" ] || die "$VAULT_KEYS_FILE is missing"
sealed() { vault_status | jq -r '.sealed'; }
s="$(sealed)"
[ "$s" = "false" ] && { log "Vault is unsealed"; exit 0; }
[ "$s" = "true" ] || die "cannot read vault status from $VAULT_POD (is it running? install.sh)"

threshold="$(jq -r '.unseal_threshold' "$VAULT_KEYS_FILE")"
for i in $(seq 0 $((threshold - 1))); do
  # The key goes from the file into vault-0 on stdin ("vault write sys/unseal key=-" reads the
  # value there; sys/unseal needs no token); only progress fields of the answer are shown.
  jq -r ".unseal_keys_b64[$i]" "$VAULT_KEYS_FILE" \
    | k -n "$VAULT_NS" exec -i "$VAULT_POD" -- vault write -format=json sys/unseal key=- \
    | jq -c '{sealed: .data.sealed, progress: .data.progress, t: .data.t}' >&2
done
[ "$(sealed)" = "false" ] || die "Vault is still sealed"
log "Vault is unsealed"
