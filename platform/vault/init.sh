#!/usr/bin/env bash
# Initialises Vault once and keeps its master secrets (unseal keys, initial root token) in
# $SECRETS_DIR/vault (dir 700, file 600). The init answer goes straight from vault-0 into the
# file: nothing is printed. Idempotent: does nothing if Vault is initialised, and never
# overwrites an existing master secrets file.
# shellcheck source=SCRIPTDIR/../lib.sh
. "$(dirname "$0")/../lib.sh"
# shellcheck source=SCRIPTDIR/vault-lib.sh
. "$(dirname "$0")/vault-lib.sh"

status="$(vault_status)"
[ -n "$status" ] || die "cannot read vault status from $VAULT_POD"
if [ "$(jq -r '.initialized' <<<"$status")" = "true" ]; then
  [ -s "$VAULT_KEYS_FILE" ] || die "Vault is initialised but $VAULT_KEYS_FILE is missing"
  log "Vault is already initialised; $VAULT_KEYS_FILE left as it is"
  exit 0
fi
[ ! -e "$VAULT_KEYS_FILE" ] || die "$VAULT_KEYS_FILE exists but Vault is not initialised; move it aside first"

umask 077
mkdir -p "$SECRETS_DIR"
chmod 700 "$SECRETS_DIR"
log "initialising Vault (5 key shares, threshold 3) into $VAULT_KEYS_FILE"
tmp="$(mktemp "$SECRETS_DIR/.vault-init.XXXXXX")"
if k -n "$VAULT_NS" exec "$VAULT_POD" -- vault operator init -key-shares=5 -key-threshold=3 -format=json >"$tmp" \
   && jq -e '.root_token and (.unseal_keys_b64 | length) == 5' "$tmp" >/dev/null; then
  chmod 600 "$tmp"
  # mv -n: never replace a file that appeared meanwhile.
  mv -n "$tmp" "$VAULT_KEYS_FILE"
  [ ! -e "$tmp" ] || die "$VAULT_KEYS_FILE appeared during init; the new answer is in $tmp"
else
  # Keep whatever came back: if init did succeed, the file is the only copy of the keys.
  die "vault operator init failed or answered unexpectedly; its output (if any) is in $tmp"
fi
log "master secrets written to $VAULT_KEYS_FILE"
