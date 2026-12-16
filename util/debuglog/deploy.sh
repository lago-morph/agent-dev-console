#!/usr/bin/env bash
# Debug log Worker at https://debug.shareplay.com (worker.js). Idempotent:
#   1. D1 database adc-debuglog with table entries;
#   2. private OAuth client adc-debuglog ("Sign in with Cloudflare", as platform/idp/install.sh),
#      kept while the Worker holds its secret, else recreated;
#   3. Worker adc-debuglog (bindings DB, CLIENT_ID), no workers.dev address;
#   4. Worker secrets: OAUTH_CLIENT_SECRET (from the create answer), WRITE_TOKEN and WEBHOOK_SECRET
#      (from ~/.secrets/agent-dev-console-mvp/debuglog-{token,webhook-secret}, generated once),
#      SESSION_KEY (generated once);
#   5. custom domain debug.shareplay.com.
# Needs curl, jq, openssl and ~/.secrets/cloudflare. Prints no secret.
set -euo pipefail
case "$-" in *x*) echo "refusing to run with set -x: it would print secrets" >&2; exit 1;; esac
HERE="$(cd "$(dirname "$0")" && pwd)"
log() { printf '==> %s\n' "$*" >&2; }
die() { printf 'error: %s\n' "$*" >&2; exit 1; }

NAME="adc-debuglog"
HOST="debug.shareplay.com"
ZONE="shareplay.com"
TOKEN_FILE="${HOME}/.secrets/agent-dev-console-mvp/debuglog-token"
HOOK_FILE="${HOME}/.secrets/agent-dev-console-mvp/debuglog-webhook-secret"
CF_SECRETS_FILE="${HOME}/.secrets/cloudflare"

# cf METHOD PATH [JSON-BODY], as platform/tunnel/settings.sh (credentials read in a subshell only).
cf() {
  local method="$1" path="$2" body="${3-}"
  (
    set -a; . "$CF_SECRETS_FILE"; set +a
    path="${path//@ACCOUNT@/$CLOUDFLARE_ACCOUNT_ID}"
    if [ -n "$body" ]; then
      curl -sS -m 60 -X "$method" -H @<(printf 'Authorization: Bearer %s\n' "$CLOUDFLARE_API_TOKEN") \
        -H 'Content-Type: application/json' --data-binary @- "https://api.cloudflare.com/client/v4${path}" <<<"$body"
    else
      curl -sS -m 60 -X "$method" -H @<(printf 'Authorization: Bearer %s\n' "$CLOUDFLARE_API_TOKEN") \
        "https://api.cloudflare.com/client/v4${path}"
    fi
  )
}
cf_ok() {
  local ans; ans="$(cat)"
  [ "$(jq -r '.success' <<<"$ans" 2>/dev/null)" = true ] \
    || { jq -c '[.errors[]? | {code, message}]' <<<"$ans" >&2 || true; die "Cloudflare API: $1 failed"; }
  printf '%s' "$ans"
}
put_secret() { # put_secret NAME (value on stdin)
  jq -Rsc --arg n "$1" '{name: $n, text: ., type: "secret_text"}' \
    | { body="$(cat)"; cf PUT "/accounts/@ACCOUNT@/workers/scripts/${NAME}/secrets" "$body"; } \
    | cf_ok "setting secret $1" >/dev/null
}

# 1. D1
db="$(cf GET "/accounts/@ACCOUNT@/d1/database?name=${NAME}" | cf_ok "listing D1" \
  | jq -r --arg n "$NAME" '[.result[] | select(.name == $n)][0].uuid // empty')"
if [ -z "$db" ]; then
  log "creating D1 database $NAME"
  db="$(cf POST "/accounts/@ACCOUNT@/d1/database" "$(jq -nc --arg n "$NAME" '{name: $n}')" | cf_ok "creating D1" | jq -r '.result.uuid')"
fi
cf POST "/accounts/@ACCOUNT@/d1/database/${db}/query" \
  '{"sql":"CREATE TABLE IF NOT EXISTS entries (id INTEGER PRIMARY KEY AUTOINCREMENT, entry TEXT NOT NULL)"}' \
  | cf_ok "creating table" >/dev/null

# 2. OAuth client
secrets="$(cf GET "/accounts/@ACCOUNT@/workers/scripts/${NAME}/secrets" | jq -r '.result[]?.name' 2>/dev/null || true)"
client_id="$(cf GET "/accounts/@ACCOUNT@/oauth_clients" | cf_ok "listing OAuth clients" \
  | jq -r --arg n "$NAME" '.result[] | select(.client_name == $n) | .client_id')"
new_client=""
if [ "$(grep -c . <<<"$client_id")" != 1 ] || ! grep -qx OAUTH_CLIENT_SECRET <<<"$secrets"; then
  for old in $client_id; do
    cf DELETE "/accounts/@ACCOUNT@/oauth_clients/${old}" | cf_ok "deleting OAuth client $old" >/dev/null
  done
  log "creating OAuth client $NAME"
  new_client="$(cf POST "/accounts/@ACCOUNT@/oauth_clients" "$(jq -nc --arg n "$NAME" --arg r "https://${HOST}/auth/callback" '{
    client_name: $n, redirect_uris: [$r], response_types: ["code", "id_token"],
    grant_types: ["authorization_code"], token_endpoint_auth_method: "client_secret_basic",
    scopes: ["user-details.read"], optional_scopes: []}')" | cf_ok "creating the OAuth client")"
  client_id="$(jq -r '.result.client_id' <<<"$new_client")"
fi
log "OAuth client $client_id"

# 3. Worker
log "uploading Worker $NAME"
meta="$(jq -nc --arg db "$db" --arg c "$client_id" '{main_module: "worker.js", compatibility_date: "2026-12-01",
  bindings: [{type: "d1", name: "DB", id: $db}, {type: "plain_text", name: "CLIENT_ID", text: $c}],
  keep_bindings: ["secret_text"]}')"
(
  set -a; . "$CF_SECRETS_FILE"; set +a
  curl -sS -m 60 -X PUT -H @<(printf 'Authorization: Bearer %s\n' "$CLOUDFLARE_API_TOKEN") \
    -F "metadata=${meta};type=application/json" \
    -F "worker.js=@${HERE}/worker.js;type=application/javascript+module" \
    "https://api.cloudflare.com/client/v4/accounts/${CLOUDFLARE_ACCOUNT_ID}/workers/scripts/${NAME}"
) | cf_ok "uploading the Worker" >/dev/null
cf POST "/accounts/@ACCOUNT@/workers/scripts/${NAME}/subdomain" '{"enabled":false}' | cf_ok "turning workers.dev off" >/dev/null

# 4. secrets
[ -z "$new_client" ] || jq -j '.result.client_secret' <<<"$new_client" | put_secret OAUTH_CLIENT_SECRET
unset new_client
if [ ! -s "$TOKEN_FILE" ]; then
  mkdir -p "$(dirname "$TOKEN_FILE")"
  (umask 077; openssl rand -hex 32 | tr -d '\n' >"$TOKEN_FILE")
fi
put_secret WRITE_TOKEN <"$TOKEN_FILE"
[ -s "$HOOK_FILE" ] || (umask 077; printf 'whsec_%s' "$(openssl rand -base64 32)" >"$HOOK_FILE")
put_secret WEBHOOK_SECRET <"$HOOK_FILE"
grep -qx SESSION_KEY <<<"$secrets" || openssl rand -hex 32 | tr -d '\n' | put_secret SESSION_KEY

# 5. custom domain
zid="$(cf GET "/zones?name=${ZONE}" | cf_ok "finding zone" | jq -r '.result[0].id')"
cf PUT "/accounts/@ACCOUNT@/workers/domains" "$(jq -nc --arg h "$HOST" --arg s "$NAME" --arg z "$zid" \
  '{hostname: $h, service: $s, zone_id: $z, environment: "production"}')" | cf_ok "attaching $HOST" >/dev/null
log "done: https://${HOST}/read (token and webhook secret: https://${HOST}/token, $TOKEN_FILE, $HOOK_FILE)"
