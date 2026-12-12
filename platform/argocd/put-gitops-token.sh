#!/usr/bin/env bash
# Copies the console's GitHub token from a host file to Vault at adc/gitops-token (property
# token), where the console chart's ExternalSecret reads it (04 §9.1 gitops.credential).
# Usage: put-gitops-token.sh [file]     default: ~/.secrets/agent-dev-console/github-token
# The value goes from the file into vault-0 through a pipe: never an argument, never printed.
# Idempotent: writes no new version when Vault already holds the same value (compared by hash).
# shellcheck source=SCRIPTDIR/../lib.sh
. "$(dirname "$0")/../lib.sh"
# shellcheck source=SCRIPTDIR/../vault/vault-lib.sh
. "$(dirname "$0")/../vault/vault-lib.sh"
# shellcheck source=SCRIPTDIR/argocd-lib.sh
. "$(dirname "$0")/argocd-lib.sh"

file="${1:-$GITOPS_TOKEN_FILE}"
[ -s "$file" ] || die "$file is missing or empty: the owner creates the fine-grained token (Contents read/write on $GITOPS_REPO only) in the GitHub UI and saves it there"
[ "$(stat -c %a "$file")" = "600" ] || die "$file must have mode 600"
[ "$(vault_status | jq -r .sealed)" = "false" ] \
  || die "Vault is sealed or not reachable; run ../vault/install.sh or ../vault/unseal.sh"

# The file's value without line ends; hashes are compared, never shown.
value() { tr -d '\r\n' <"$file"; }
hash() { sha256sum | cut -d' ' -f1; }
want="$(value | hash)"
if [ "$(vault_gitops_token | hash)" = "$want" ]; then
  log "Vault adc/$GITOPS_TOKEN_KEY already holds the token of $file"
  exit 0
fi
log "writing the token of $file to Vault adc/$GITOPS_TOKEN_KEY (property $GITOPS_TOKEN_PROPERTY)"
value | vault_root_stdin kv put "adc/$GITOPS_TOKEN_KEY" "$GITOPS_TOKEN_PROPERTY=-" >/dev/null
[ "$(vault_gitops_token | hash)" = "$want" ] || die "Vault adc/$GITOPS_TOKEN_KEY does not hold the value of $file after the write"
