#!/usr/bin/env bash
# Owner login to Vault: OIDC auth method at auth/oidc with Cloudflare ("Sign in with Cloudflare",
# issuer https://dash.cloudflare.com) as the OIDC provider. Not Cloudflare Zero Trust / Access.
#   1. enables auth/oidc (listed on the UI's login page);
#   2. registers the OAuth client agent-dev-console-dev-vault in the Cloudflare account the way
#      @lago-morph/prototype-framework's cloudflare-setup registers its sign-in clients
#      (POST /accounts/<a>/oauth_clients), unless Vault's config already names a live client of
#      that name; the client secret goes from the API answer straight into auth/oidc/config;
#   3. writes role "owner" (default role): only the account's Super Administrator, by user id.
# Idempotent. Needs the root token file (vault-init.sh) and ~/.secrets/cloudflare with
# OAuth Client Write and Account Settings Read (members). Prints no secret.
. "$(dirname "$0")/lib.sh"

ISSUER="https://dash.cloudflare.com"
REDIRECTS=("https://${VAULT_HOST}/ui/vault/auth/oidc/oidc/callback" "http://localhost:8250/oidc/callback")

if vault_root auth list -format=json | jq -e '."oidc/"' >/dev/null; then
  log "auth method oidc/ exists"
else
  log "enabling auth method oidc at oidc/"
  vault_root auth enable -path=oidc -description="Owner login: Sign in with Cloudflare" oidc
fi
# Shows the OIDC method on the UI login page (OSS has no default-auth setting; README.md).
vault_root auth tune -listing-visibility=unauth oidc/

# --- the OAuth client ---------------------------------------------------------------------
current_id="$(vault_root read -format=json auth/oidc/config 2>/dev/null | jq -r '.data.oidc_client_id // empty' || true)"
keep=""
if [ -n "$current_id" ]; then
  name="$(cf GET "/accounts/@ACCOUNT@/oauth_clients/${current_id}" | jq -r 'if .success then .result.client_name else empty end')"
  [ "$name" = "$OAUTH_CLIENT_NAME" ] && keep=1
fi
if [ -n "$keep" ]; then
  log "OAuth client $OAUTH_CLIENT_NAME ($current_id) is configured in Vault; kept"
  client_id="$current_id"
else
  # A client's secret is only in its create answer: any other client of this name is useless.
  for old in $(cf GET "/accounts/@ACCOUNT@/oauth_clients" | cf_ok "listing OAuth clients" \
                 | jq -r --arg n "$OAUTH_CLIENT_NAME" '.result[] | select(.client_name == $n) | .client_id'); do
    log "deleting OAuth client $old (its secret is not in Vault)"
    cf DELETE "/accounts/@ACCOUNT@/oauth_clients/${old}" | cf_ok "deleting OAuth client $old" >/dev/null
  done
  # response_types must include id_token or the API drops openid (prototype-framework, plan §2.1).
  body="$(jq -nc --arg n "$OAUTH_CLIENT_NAME" --arg r1 "${REDIRECTS[0]}" --arg r2 "${REDIRECTS[1]}" '{
    client_name: $n, redirect_uris: [$r1, $r2],
    response_types: ["code", "id_token"], grant_types: ["authorization_code"],
    token_endpoint_auth_method: "client_secret_basic",
    scopes: ["user-details.read"], optional_scopes: []}')"
  log "creating OAuth client $OAUTH_CLIENT_NAME"
  ans="$(cf POST "/accounts/@ACCOUNT@/oauth_clients" "$body" | cf_ok "creating the OAuth client")"
  client_id="$(jq -r '.result.client_id' <<<"$ans")"
  [ -n "$client_id" ] && [ "$client_id" != null ] || die "the create answer held no client_id"
  log "writing auth/oidc/config (client $client_id)"
  jq -j '.result.client_secret' <<<"$ans" | vault_root_stdin write auth/oidc/config \
    oidc_discovery_url="$ISSUER" oidc_client_id="$client_id" oidc_client_secret=- default_role=owner
  unset ans
fi
# Non-secret settings, written every run (a write replaces the whole config, so the secret is
# only ever written together with the client above; here only default_role is checked).
[ "$(vault_root read -format=json auth/oidc/config | jq -r '.data.default_role')" = "owner" ] || die "default_role is not owner"

# --- the owner role -----------------------------------------------------------------------
owner_ids="$(cf GET "/accounts/@ACCOUNT@/members?per_page=50" | cf_ok "listing account members" \
  | jq -r '[.result[] | select(.status == "accepted") | select([.roles[]?.name] | index("Super Administrator - All Privileges")) | .user.id] | unique | .[]')"
[ "$(wc -w <<<"$owner_ids")" -eq 1 ] || die "expected exactly one Super Administrator member, found: $(wc -w <<<"$owner_ids")"
log "writing role owner (bound_subject $owner_ids)"
vault_root write auth/oidc/role/owner \
  role_type=oidc user_claim=sub bound_subject="$owner_ids" bound_audiences="$client_id" \
  allowed_redirect_uris="${REDIRECTS[0]}" allowed_redirect_uris="${REDIRECTS[1]}" \
  oidc_scopes="user-details.read" \
  token_policies=admin token_ttl=8h token_max_ttl=24h \
  verbose_oidc_logging="${VERBOSE_OIDC_LOGGING:-true}"
