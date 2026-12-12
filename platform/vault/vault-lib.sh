# shellcheck shell=bash disable=SC2034
# Vault helpers shared by platform/vault and platform/eso (bead adc-njl.7). Sourced after
# ../lib.sh, not run. Nothing here prints a secret.

# Master secrets of this cluster's Vault: the `vault operator init -format=json` answer (5 unseal
# keys, threshold 3, initial root token). Host only (dir 700, file 600), never in git, never
# printed. Not the dev cluster's ~/.secrets/agent-dev-console/vault.
VAULT_KEYS_FILE="${SECRETS_DIR}/vault"
VAULT_NS="vault"
VAULT_POD="vault-0"
VAULT_AUDIT_FILE="/vault/data/audit/vault-audit.log"   # on the vault-0 data PVC

# vault_status: `vault status -format=json` of vault-0 (no token needed), empty if unreachable.
vault_status() { k -n "$VAULT_NS" exec "$VAULT_POD" -- vault status -format=json 2>/dev/null || true; }

# vault_root <args>: runs "vault <args>" in vault-0 with the root token from VAULT_KEYS_FILE,
# passed on stdin so it never appears in a process list, an argument or output.
vault_root() {
  [ -s "$VAULT_KEYS_FILE" ] || die "$VAULT_KEYS_FILE is missing; run platform/vault/install.sh"
  jq -r '.root_token' "$VAULT_KEYS_FILE" \
    | k -n "$VAULT_NS" exec -i "$VAULT_POD" -- sh -c 'read -r VAULT_TOKEN; export VAULT_TOKEN; exec vault "$@"' vault "$@"
}
# Same, with this function's stdin passed on to vault after the token line (for "-" arguments).
vault_root_stdin() {
  [ -s "$VAULT_KEYS_FILE" ] || die "$VAULT_KEYS_FILE is missing; run platform/vault/install.sh"
  { jq -r '.root_token' "$VAULT_KEYS_FILE"; cat; } \
    | k -n "$VAULT_NS" exec -i "$VAULT_POD" -- sh -c 'read -r VAULT_TOKEN; export VAULT_TOKEN; exec vault "$@"' vault "$@"
}
