#!/usr/bin/env bash
# Console login client at Cloudflare (bead adc-njl.9; 00 §22.1, §22.2; 04 §9.1 auth.oidc, E36,
# §9.5 steps 3-4). Idempotent, converges; can run alone. Registered the way the dev cluster's
# deploy/dev-cluster/vault-oidc.sh registers Vault's client (branch claude/spikes, bd601dd):
#   1. keeps the OAuth client OAUTH_CLIENT_NAME when Vault adc/oidc-client-secret holds the secret
#      of a live client of that name; otherwise deletes every client of that name (a secret is
#      only in the create answer, so they are useless) and creates a new one: confidential
#      (client_secret_basic), code flow, redirect https://adc.shareplay.com/auth/callback, scopes
#      user-details.read (+ openid); Cloudflare makes it private (members of the account only);
#   2. writes the client secret straight from the create answer into Vault (pipe, never printed),
#      with the client id next to it;
#   3. converges the redirect URI and scopes of a kept client (PUT) when they differ.
# Needs curl, jq, ~/.secrets/cloudflare (OAuth Client Write on the account) and an unsealed Vault.
# The client id and issuer are not secrets; they go into the MVP Helm values (README).
IDP="$(cd "$(dirname "$0")" && pwd)"
# shellcheck source-path=SCRIPTDIR source=../lib.sh
. "$IDP/../lib.sh"
# shellcheck source-path=SCRIPTDIR source=../vault/vault-lib.sh
. "$IDP/../vault/vault-lib.sh"
# shellcheck source-path=SCRIPTDIR source=../tunnel/settings.sh
. "$IDP/../tunnel/settings.sh"
# shellcheck source-path=SCRIPTDIR source=idp-lib.sh
. "$IDP/idp-lib.sh"

[ "$(vault_status | jq -r .sealed)" = "false" ] \
  || die "Vault is sealed or not reachable; run ../vault/install.sh or ../vault/unseal.sh"

body() {
  jq -nc --arg n "$OAUTH_CLIENT_NAME" --arg r "$REDIRECT_URI" --args '{
    client_name: $n, redirect_uris: [$r],
    response_types: ["code", "id_token"], grant_types: ["authorization_code"],
    token_endpoint_auth_method: "client_secret_basic",
    scopes: $ARGS.positional, optional_scopes: []}' "${SCOPES[@]}"
}
# The registered settings that matter, in a comparable shape (openid left out: Cloudflare adds it).
shape() { jq -c '{redirect_uris: (.redirect_uris | sort), scopes: (.scopes - ["openid"] | sort), token_endpoint_auth_method}'; }

vault_id="$(vault_oidc_field "$OIDC_ID_PROPERTY")"
have_secret="$([ -n "$(vault_oidc_field "$OIDC_SECRET_PROPERTY" | head -c1)" ] && echo yes || true)"
client_id=""
if [ -n "$vault_id" ] && [ -n "$have_secret" ]; then
  ans="$(cf GET "/accounts/@ACCOUNT@/oauth_clients/${vault_id}")"
  if [ "$(jq -r 'if .success then .result.client_name else empty end' <<<"$ans")" = "$OAUTH_CLIENT_NAME" ]; then
    client_id="$vault_id"
    log "OAuth client $OAUTH_CLIENT_NAME ($client_id) has its secret in Vault adc/$OIDC_KEY; kept"
    want="$(body | shape)"
    if [ "$(jq '.result' <<<"$ans" | shape)" != "$want" ]; then
      log "updating the redirect URI and scopes of $client_id"
      cf PUT "/accounts/@ACCOUNT@/oauth_clients/${client_id}" "$(body)" | cf_ok "updating the OAuth client" >/dev/null
    fi
  fi
fi

if [ -z "$client_id" ]; then
  for old in $(oauth_client_ids); do
    log "deleting OAuth client $old (its secret is not in Vault)"
    cf DELETE "/accounts/@ACCOUNT@/oauth_clients/${old}" | cf_ok "deleting OAuth client $old" >/dev/null
  done
  log "creating OAuth client $OAUTH_CLIENT_NAME"
  ans="$(cf POST "/accounts/@ACCOUNT@/oauth_clients" "$(body)" | cf_ok "creating the OAuth client")"
  client_id="$(jq -r '.result.client_id' <<<"$ans")"
  [ -n "$client_id" ] && [ "$client_id" != null ] || die "the create answer held no client_id"
  [ "$(jq -r '.result.client_secret | length' <<<"$ans")" -gt 0 ] || die "the create answer held no client_secret"
  log "writing the client secret to Vault adc/$OIDC_KEY (client $client_id)"
  # Two lines on stdin: the token line is consumed by vault_root_stdin, then the secret for "-".
  jq -j '.result.client_secret' <<<"$ans" \
    | vault_root_stdin kv put "adc/$OIDC_KEY" "$OIDC_SECRET_PROPERTY=-" "$OIDC_ID_PROPERTY=$client_id" >/dev/null
  unset ans
  [ "$(vault_oidc_field "$OIDC_ID_PROPERTY")" = "$client_id" ] || die "Vault adc/$OIDC_KEY does not name client $client_id after the write"
fi
log "idp: issuer $ISSUER, client id $client_id, redirect $REDIRECT_URI"
log "idp: done"
