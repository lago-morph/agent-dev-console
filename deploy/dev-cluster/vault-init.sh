#!/usr/bin/env bash
# Initialises Vault once and keeps its master secrets (unseal keys, initial root token) in
# ~/.secrets/agent-dev-console/vault (dir 700, file 600). The init answer goes straight from
# vault-0 into the file: nothing is printed. Idempotent: does nothing if Vault is initialised.
. "$(dirname "$0")/lib.sh"

status="$(k -n vault exec vault-0 -- vault status -format=json 2>/dev/null || true)"
[ -n "$status" ] || die "cannot read vault status from vault-0"
if [ "$(jq -r '.initialized' <<<"$status")" = "true" ]; then
  [ -s "$VAULT_KEYS_FILE" ] || die "Vault is initialised but $VAULT_KEYS_FILE is missing"
  log "Vault is already initialised"
  exit 0
fi
[ ! -e "$VAULT_KEYS_FILE" ] || die "$VAULT_KEYS_FILE exists but Vault is not initialised; move it aside first"

umask 077
mkdir -p "$HOME/.secrets" "$SECRETS_DIR"
chmod 700 "$HOME/.secrets" "$SECRETS_DIR"
log "initialising Vault (5 key shares, threshold 3) into $VAULT_KEYS_FILE"
tmp="$(mktemp "$SECRETS_DIR/.vault-init.XXXXXX")"
if k -n vault exec vault-0 -- vault operator init -key-shares=5 -key-threshold=3 -format=json >"$tmp" \
   && jq -e '.root_token and (.unseal_keys_b64 | length) == 5' "$tmp" >/dev/null; then
  chmod 600 "$tmp"; mv "$tmp" "$VAULT_KEYS_FILE"
else
  # Keep whatever came back: if init did succeed, the file is the only copy of the keys.
  die "vault operator init failed or answered unexpectedly; its output (if any) is in $tmp"
fi
log "master secrets written to $VAULT_KEYS_FILE"
