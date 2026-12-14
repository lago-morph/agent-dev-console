# shellcheck shell=bash disable=SC2034
# Settings of area idp (bead adc-njl.9): the console's login client at Cloudflare ("Sign in with
# Cloudflare", 00 §22.1, §22.2). Sourced after ../lib.sh, ../vault/vault-lib.sh and
# ../tunnel/settings.sh (Cloudflare API helpers cf / cf_ok, CONSOLE_HOST), not run.
# Nothing here prints a secret.

ISSUER="https://dash.cloudflare.com"                 # 04 §9.1 auth.oidc.issuerURL (SP-40)
OAUTH_CLIENT_NAME="agent-dev-console-mvp-console"     # owner decision adc-njl.1 question 6
REDIRECT_URI="https://${CONSOLE_HOST}/auth/callback"  # 04 E36 /auth/callback on the console host
# Registered scopes. openid is added by Cloudflare when response_types holds id_token (as on the
# dev cluster's Vault client). No memberships.read: the admin role comes from a list of subjects
# on the cluster (00 §23), not from the Cloudflare account role (SP-40, adc-az3).
SCOPES=("user-details.read")
WANT_SCOPES='["openid","user-details.read"]'          # as the API lists them, sorted
# Vault KV v2 at adc/ (ESO store platform-store): 04 §9.1 auth.oidc.clientSecret.externalSecret
# remoteKey adc/oidc-client-secret. Property clientSecret holds the secret; property clientId the
# client it belongs to (not a secret), so a rerun can tell whether Vault's secret is still live.
OIDC_KEY="oidc-client-secret"
OIDC_SECRET_PROPERTY="clientSecret"
OIDC_ID_PROPERTY="clientId"

# The client secret passes through a shell variable in install.sh: a traced shell would print it.
case "$-" in *x*) die "refusing to run with shell tracing (set -x / bash -x): it would print the client secret";; esac

# vault_oidc_field <property>: a property of adc/oidc-client-secret, empty if none.
vault_oidc_field() { vault_root kv get -field="$1" "adc/$OIDC_KEY" 2>/dev/null || true; }
# oauth_client_ids: ids of the Cloudflare OAuth clients named OAUTH_CLIENT_NAME, one per line.
oauth_client_ids() {
  cf GET "/accounts/@ACCOUNT@/oauth_clients" | cf_ok "listing OAuth clients" \
    | jq -r --arg n "$OAUTH_CLIENT_NAME" '.result[] | select(.client_name == $n) | .client_id'
}
