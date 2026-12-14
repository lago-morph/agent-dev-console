#!/usr/bin/env bash
# Smoke test of the console login client (bead adc-njl.9). Prints PASS/FAIL per check; exit 1 on
# any FAIL. Reads Cloudflare (GET) and Vault; creates namespace adc-smoke-idp with an
# ExternalSecret from platform-store and removes it at the end (KEEP=1 keeps it). The client
# secret is compared by hash and sent only to the token endpoint, never printed. The owner's real sign-in is S1 (AC-AUTH-01).
IDP="$(cd "$(dirname "$0")" && pwd)"
# shellcheck source-path=SCRIPTDIR source=../lib.sh
. "$IDP/../lib.sh"
# shellcheck source-path=SCRIPTDIR source=../vault/vault-lib.sh
. "$IDP/../vault/vault-lib.sh"
# shellcheck source-path=SCRIPTDIR source=../tunnel/settings.sh
. "$IDP/../tunnel/settings.sh"
# shellcheck source-path=SCRIPTDIR source=idp-lib.sh
. "$IDP/idp-lib.sh"
set +e
NS="adc-smoke-idp"
STORE="platform-store"
fails=0
check() { if [ "$2" = "$3" ]; then echo "PASS $1"; else echo "FAIL $1 (got '$2', want '$3')"; fails=$((fails+1)); fi; }
hash() { sha256sum | cut -d' ' -f1; }
urlenc() { jq -rn --arg v "$1" '$v | @uri'; }

# (1) Issuer discovery.
disc="$(curl -sS -m 20 "$ISSUER/.well-known/openid-configuration")"
check "issuer discovery reachable, issuer $ISSUER" "$(jq -r .issuer <<<"$disc" 2>/dev/null)" "$ISSUER"
authz="$(jq -r .authorization_endpoint <<<"$disc" 2>/dev/null)"

# (2) The client in Cloudflare: exactly one of the name, the one Vault names, agreed settings.
ids="$(oauth_client_ids)"
check "Cloudflare: one OAuth client named $OAUTH_CLIENT_NAME" "$(grep -c . <<<"$ids")" 1
client_id="$(vault_oidc_field "$OIDC_ID_PROPERTY")"
check "Vault adc/$OIDC_KEY names that client" "$client_id" "$ids"
c="$(cf GET "/accounts/@ACCOUNT@/oauth_clients/${client_id}" | jq -c '.result // {}')"
check "client redirect URIs" "$(jq -c '.redirect_uris' <<<"$c")" "[\"$REDIRECT_URI\"]"
check "client scopes" "$(jq -c '.scopes | sort' <<<"$c")" "$WANT_SCOPES"
check "client is confidential (client_secret_basic)" "$(jq -r '.token_endpoint_auth_method' <<<"$c")" client_secret_basic
check "client grant types" "$(jq -c '.grant_types' <<<"$c")" '["authorization_code"]'
check "client visibility private" "$(jq -r '.visibility' <<<"$c")" private

# (3) ExternalSecret from platform-store materialises adc/oidc-client-secret.
want="$(vault_oidc_field "$OIDC_SECRET_PROPERTY" | hash)"
check "Vault adc/$OIDC_KEY holds a client secret" "$([ "$want" != "$(printf '' | hash)" ] && echo yes)" yes
k create namespace "$NS" --dry-run=client -o yaml | k apply -f - >/dev/null
k apply -f - >/dev/null <<YAML
apiVersion: external-secrets.io/v1
kind: ExternalSecret
metadata: {name: oidc-client-secret, namespace: $NS}
spec:
  refreshInterval: 1h
  secretStoreRef: {kind: ClusterSecretStore, name: $STORE}
  target: {name: oidc-client-secret}
  data:
  - secretKey: $OIDC_SECRET_PROPERTY
    remoteRef: {key: $OIDC_KEY, property: $OIDC_SECRET_PROPERTY}
YAML
k -n "$NS" wait --for=condition=Ready externalsecret/oidc-client-secret --timeout=60s >/dev/null 2>&1
check "ExternalSecret materialises adc/$OIDC_KEY (same value, by hash)" \
  "$(k -n "$NS" get secret oidc-client-secret -o jsonpath="{.data.$OIDC_SECRET_PROPERTY}" 2>/dev/null | base64 -d | hash)" "$want"

# (4) A code-flow start with the client id lands on Cloudflare's sign-in page (no login).
url="${authz}?response_type=code&client_id=$(urlenc "$client_id")&redirect_uri=$(urlenc "$REDIRECT_URI")&scope=$(urlenc "openid user-details.read")&state=adcsmoke$RANDOM$RANDOM&nonce=adcsmoke$RANDOM$RANDOM"
loc="$(curl -sS -m 20 -o /dev/null -w '%{http_code} %{redirect_url}' "$url")"
check "code-flow start redirects to the Cloudflare sign-in page" \
  "$(sed -E 's#^(302) (https://dash\.cloudflare\.com/login)\?login_challenge=.+#\1 \2#' <<<"$loc")" "302 https://dash.cloudflare.com/login"

# (5) Vault's secret is the client's: a token request with a made-up code is refused with
# invalid_grant (the client authenticated), not invalid_client. The secret goes to curl in a
# config read from stdin, never as an argument.
tokerr() {
  { printf 'user = "%s:' "$client_id"; vault_oidc_field "$OIDC_SECRET_PROPERTY"; printf '"\n'; } \
    | curl -s -m 20 -K - --data-urlencode grant_type=authorization_code --data-urlencode code=adc-smoke-bogus \
        --data-urlencode "redirect_uri=$REDIRECT_URI" "$(jq -r .token_endpoint <<<"$disc")" | jq -r '.error // empty'
}
check "token endpoint accepts the client id and Vault's secret (made-up code: invalid_grant, not invalid_client)" "$(tokerr)" invalid_grant

if [ "${KEEP:-0}" != 1 ]; then
  k delete namespace "$NS" --wait=true --timeout=120s >/dev/null
  check "cleanup: namespace $NS gone" "$(k get ns "$NS" -o name 2>/dev/null)" ""
fi
if [ "$fails" -eq 0 ]; then echo "ALL PASS"; else echo "$fails FAILED"; exit 1; fi
