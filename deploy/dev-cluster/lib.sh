# Shared settings of the dev-cluster scripts. Sourced, not run.
# No secret is ever set here or printed by any script: secrets are read from files under
# ~/.secrets inside subshells and passed on through pipes or Kubernetes Secrets.
set -euo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
CLUSTER="agent-dev-console-dev"
CTX="kind-${CLUSTER}"

# Pinned versions (README.md "Versions").
CALICO_VERSION="v3.33.1"
VAULT_CHART_VERSION="0.35.0"         # app version 2.2.2
VAULT_CHART_REPO="https://helm.releases.hashicorp.com"
CLOUDFLARED_IMAGE="cloudflare/cloudflared:2026.12.0"

# Public names.
VAULT_HOST="vault.shareplay.com"
CF_ZONE="shareplay.com"
TUNNEL_NAME="agent-dev-console-dev"
OAUTH_CLIENT_NAME="agent-dev-console-dev-vault"

# Host files (never in git).
SECRETS_DIR="${HOME}/.secrets/agent-dev-console"
VAULT_KEYS_FILE="${SECRETS_DIR}/vault"           # vault operator init -format=json output
CF_SECRETS_FILE="${CLOUDFLARE_SECRETS_FILE:-${HOME}/.secrets/cloudflare}"

k() { kubectl --context "$CTX" "$@"; }
log() { printf '==> %s\n' "$*" >&2; }
die() { printf 'error: %s\n' "$*" >&2; exit 1; }

# Runs "vault <args>" in vault-0 with the root token from VAULT_KEYS_FILE, passed on stdin
# so it never appears in a process list or in output. Output is the command's own.
vault_root() {
  [ -s "$VAULT_KEYS_FILE" ] || die "$VAULT_KEYS_FILE is missing; run vault-init.sh"
  jq -r '.root_token' "$VAULT_KEYS_FILE" \
    | k -n vault exec -i vault-0 -- sh -c 'read -r VAULT_TOKEN; export VAULT_TOKEN; exec vault "$@"' vault "$@"
}
# Same, with this function's stdin passed on to vault after the token line (for "-" arguments).
vault_root_stdin() {
  [ -s "$VAULT_KEYS_FILE" ] || die "$VAULT_KEYS_FILE is missing; run vault-init.sh"
  { jq -r '.root_token' "$VAULT_KEYS_FILE"; cat; } \
    | k -n vault exec -i vault-0 -- sh -c 'read -r VAULT_TOKEN; export VAULT_TOKEN; exec vault "$@"' vault "$@"
}

# Cloudflare API call: cf METHOD PATH [JSON-BODY]. Prints the raw JSON answer; callers must
# filter it through jq and never print a secret field. Credentials are read in this function only.
cf() {
  local method="$1" path="$2" body="${3-}"
  [ -r "$CF_SECRETS_FILE" ] || die "$CF_SECRETS_FILE is missing"
  (
    set -a; . "$CF_SECRETS_FILE"; set +a
    : "${CLOUDFLARE_API_TOKEN:?not set in $CF_SECRETS_FILE}" "${CLOUDFLARE_ACCOUNT_ID:?not set in $CF_SECRETS_FILE}"
    path="${path//@ACCOUNT@/$CLOUDFLARE_ACCOUNT_ID}"
    if [ -n "$body" ]; then
      curl -sS -X "$method" -H @<(printf 'Authorization: Bearer %s\n' "$CLOUDFLARE_API_TOKEN") \
        -H 'Content-Type: application/json' --data-binary @- "https://api.cloudflare.com/client/v4${path}" <<<"$body"
    else
      curl -sS -X "$method" -H @<(printf 'Authorization: Bearer %s\n' "$CLOUDFLARE_API_TOKEN") \
        "https://api.cloudflare.com/client/v4${path}"
    fi
  )
}

# Fails with the API's error messages (never values) unless the answer on stdin has success=true.
cf_ok() {
  local what="$1" ans; ans="$(cat)"
  if [ "$(jq -r '.success' <<<"$ans")" != "true" ]; then
    jq -c '[.errors[]? | {code, message}]' <<<"$ans" >&2 || true
    die "Cloudflare API: $what failed"
  fi
  printf '%s' "$ans"
}
