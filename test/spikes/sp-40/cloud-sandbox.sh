#!/usr/bin/env bash
# SP-40 claim capture against the MVP cluster's Vault (kind-agent-dev-console-mvp) on a host that
# nothing outside can reach and that cloudflared cannot leave (a cloud sandbox: only an HTTPS
# proxy goes out, and it resets connections to the tunnel edge). So no tunnel and no public Vault:
#
#   the owner's browser only talks to dash.cloudflare.com. After "Authorize" Cloudflare sends it to
#   the redirect URI on a host name that does not exist (SP40_HOST); the page fails to load, but its
#   address holds ?code=...&state=... . The owner copies that address back, and `complete` hands
#   code and state to Vault's callback endpoint from inside the cluster, while capture-claims.sh
#   listens. Vault itself fetches the token and /userinfo from Cloudflare, as on the dev cluster.
#
# Everything is temporary and separate from the dev cluster's names:
#   OAuth client agent-dev-console-cs-sp40-vault, Vault auth mount oidc-cs-sp40/ (role sp40: the
#   account's Super Administrator only, policy default, token 5m), and, where the pods need a proxy
#   (ADC_POD_HTTPS_PROXY as for platform/net/install.sh), HTTPS_PROXY/NO_PROXY on the vault
#   StatefulSet (vault-0 is restarted and unsealed once). No CA is added: the cloud sandbox's
#   proxy passes dash.cloudflare.com through with its real certificate.
#
#   cloud-sandbox.sh setup            # idempotent
#   cloud-sandbox.sh link             # prints the URL for the owner; valid 10 minutes (Vault's limit)
#   cloud-sandbox.sh complete '<the address the owner copied>'
#   cloud-sandbox.sh status
#   cloud-sandbox.sh teardown
#
# Needs ~/.secrets/cloudflare (OAuth Client Write, Account Settings Read) and the MVP Vault keys
# file. Prints no secret and no claim value. The claims file (names and shape classes only) goes
# to $SP40_STATE_DIR (default ~/.secrets/agent-dev-console-mvp/sp40), not into the repo; next to it
# oidc-raw.jsonl keeps the raw log lines with values (mode 600) until teardown, because the
# owner's login cannot be replayed.
here="$(cd "$(dirname "$0")" && pwd)"
# cf / cf_ok come from the dev cluster's lib.sh; the cluster, context, keys file and vault_root are
# then replaced by the MVP platform's.
# shellcheck source=/dev/null
. "$here/../../../deploy/dev-cluster/lib.sh"
# shellcheck source=/dev/null
. "$here/../../../platform/lib.sh"
# shellcheck source=/dev/null
. "$here/../../../platform/vault/vault-lib.sh"

umask 077
SP40_HOST="${SP40_HOST:-vault-cs-sp40.shareplay.com}"
OAUTH_CLIENT_NAME="agent-dev-console-cs-sp40-vault"
MOUNT="oidc-cs-sp40"
ROLE="sp40"
ISSUER="https://dash.cloudflare.com"
REDIRECT="https://${SP40_HOST}/ui/vault/auth/${MOUNT}/oidc/callback"
STATE_DIR="${SP40_STATE_DIR:-$SECRETS_DIR/sp40}"
CLAIMS="$STATE_DIR/claims-cloudflare.txt"
RAW="$STATE_DIR/oidc-raw.jsonl"   # the raw lines WITH VALUES, mode 600; teardown deletes it
NO_PROXY_VALUE="10.96.0.0/12,10.244.0.0/16,.svc,.cluster.local,.vault-internal,localhost,127.0.0.1"

# The account's API sometimes answers 971 (throttled): cf with up to 5 tries.
cfr() {
  local ans
  for _ in 1 2 3 4 5; do
    ans="$(cf "$@")"
    [ "$(jq -r '.errors[0].code // empty' <<<"$ans" 2>/dev/null)" = "971" ] || break
    sleep 6
  done
  printf '%s' "$ans"
}
# Prints the ids of the OAuth clients of our name. Call as ids="$(client_ids)" so a failure stops the script.
client_ids() {
  cfr GET "/accounts/@ACCOUNT@/oauth_clients" | cf_ok "listing OAuth clients" \
    | jq -r --arg n "$OAUTH_CLIENT_NAME" '.result[] | select(.client_name == $n) | .client_id'
}
mount_exists() { vault_root auth list -format=json | jq -e --arg m "$MOUNT/" '.[$m]' >/dev/null; }
sts_proxy() { k -n "$VAULT_NS" get sts vault -o json | jq -r '.spec.template.spec.containers[0].env[]? | select(.name == "HTTPS_PROXY") | .value'; }
restart_vault() {
  k -n "$VAULT_NS" delete pod "$VAULT_POD" --wait=true >/dev/null
  for _ in $(seq 60); do [ -n "$(vault_status)" ] && break; sleep 2; done
  "$here/../../../platform/vault/unseal.sh"
  k -n "$VAULT_NS" wait --for=condition=Ready "pod/$VAULT_POD" --timeout=120s >/dev/null
}

setup() {
  mkdir -p "$STATE_DIR"; chmod 700 "$STATE_DIR"
  if [ -n "${ADC_POD_HTTPS_PROXY:-}" ] && [ "$(sts_proxy)" != "$ADC_POD_HTTPS_PROXY" ]; then
    log "vault StatefulSet: HTTPS_PROXY/NO_PROXY, restart and unseal vault-0"
    k -n "$VAULT_NS" set env sts/vault HTTPS_PROXY="$ADC_POD_HTTPS_PROXY" NO_PROXY="$NO_PROXY_VALUE" >/dev/null
    restart_vault
  fi
  if mount_exists; then log "auth method $MOUNT/ exists"; else
    log "enabling auth method oidc at $MOUNT/"
    vault_root auth enable -path="$MOUNT" -description="SP-40 claim capture (temporary)" oidc
  fi

  current_id="$(vault_root read -format=json "auth/$MOUNT/config" 2>/dev/null | jq -r '.data.oidc_client_id // empty' || true)"
  ids="$(client_ids)"
  if [ -n "$current_id" ] && grep -qx "$current_id" <<<"$ids"; then
    log "OAuth client $OAUTH_CLIENT_NAME ($current_id) is configured in Vault; kept"
    client_id="$current_id"
  else
    for old in $ids; do   # a client's secret is only in its create answer
      log "deleting OAuth client $old (its secret is not in Vault)"
      cfr DELETE "/accounts/@ACCOUNT@/oauth_clients/${old}" | cf_ok "deleting OAuth client $old" >/dev/null
    done
    # As deploy/dev-cluster/vault-oidc.sh: response_types must include id_token or openid is dropped.
    body="$(jq -nc --arg n "$OAUTH_CLIENT_NAME" --arg r "$REDIRECT" '{
      client_name: $n, redirect_uris: [$r],
      response_types: ["code", "id_token"], grant_types: ["authorization_code"],
      token_endpoint_auth_method: "client_secret_basic",
      scopes: ["user-details.read"], optional_scopes: []}')"
    log "creating OAuth client $OAUTH_CLIENT_NAME"
    ans="$(cfr POST "/accounts/@ACCOUNT@/oauth_clients" "$body" | cf_ok "creating the OAuth client")"
    client_id="$(jq -r '.result.client_id' <<<"$ans")"
    [ -n "$client_id" ] && [ "$client_id" != null ] || die "the create answer held no client_id"
    log "writing auth/$MOUNT/config (client $client_id)"
    jq -j '.result.client_secret' <<<"$ans" | vault_root_stdin write "auth/$MOUNT/config" \
      oidc_discovery_url="$ISSUER" oidc_client_id="$client_id" oidc_client_secret=- default_role="$ROLE"
    unset ans
  fi

  owner_ids="$(cfr GET "/accounts/@ACCOUNT@/members?per_page=50" | cf_ok "listing account members" \
    | jq -r '[.result[] | select(.status == "accepted") | select([.roles[]?.name] | index("Super Administrator - All Privileges")) | .user.id] | unique | .[]')"
  [ "$(wc -w <<<"$owner_ids")" -eq 1 ] || die "expected exactly one Super Administrator member, found: $(wc -w <<<"$owner_ids")"
  log "writing role $ROLE (bound to the Super Administrator's user id)"
  vault_root write "auth/$MOUNT/role/$ROLE" \
    role_type=oidc user_claim=sub bound_subject="$owner_ids" bound_audiences="$client_id" \
    allowed_redirect_uris="$REDIRECT" oidc_scopes="user-details.read" \
    token_policies=default token_ttl=5m token_max_ttl=5m verbose_oidc_logging=true
}

link() {
  mkdir -p "$STATE_DIR"; chmod 700 "$STATE_DIR"
  nonce="$(head -c 24 /dev/urandom | od -An -tx1 | tr -d ' \n')"
  url="$(vault_root write -format=json "auth/$MOUNT/oidc/auth_url" role="$ROLE" redirect_uri="$REDIRECT" client_nonce="$nonce" \
    | jq -r '.data.auth_url')"
  [ -n "$url" ] && [ "$url" != null ] || die "Vault returned no auth_url (setup done? can vault-0 reach $ISSUER?)"
  ( umask 077; printf '%s\n' "$nonce" >"$STATE_DIR/client-nonce"; date -u +%s >"$STATE_DIR/link-time" )
  log "valid until $(date -u -d '+10 minutes' +%H:%M:%S) UTC; the owner opens:"
  printf '%s\n' "$url"
}

complete() {
  pasted="${1:?usage: cloud-sandbox.sh complete '<address copied from the browser>'}"
  q="${pasted#*\?}"; q="${q%%#*}"; q="${q//[[:space:]]/}"; code=""; state=""
  IFS='&' read -r -a parts <<<"$q"
  for p in "${parts[@]}"; do
    case "$p" in code=*) code="${p#code=}" ;; state=*) state="${p#state=}" ;; error=*) die "Cloudflare answered ${p}" ;; esac
  done
  [ -n "$code" ] && [ -n "$state" ] || die "the address holds no code= and state="
  code="$(printf '%b' "${code//%/\\x}")"; state="$(printf '%b' "${state//%/\\x}")"   # undo %xx
  [ -s "$STATE_DIR/client-nonce" ] || die "no $STATE_DIR/client-nonce: run link first"
  log "starting capture-claims.sh"
  ( umask 077; SP40_KUBE_CONTEXT="$CTX" VAULT_KEYS_FILE="$VAULT_KEYS_FILE" SP40_ROLE="$ROLE" SP40_OUT="$CLAIMS" SP40_RAW_FILE="$RAW" \
      SP40_WAIT="${SP40_WAIT:-60}" "$here/capture-claims.sh" >/dev/null 2>"$STATE_DIR/capture.log" ) &
  cap=$!
  sleep 8   # vault monitor has to be attached before the callback
  log "handing code and state to Vault"
  if k -n "$VAULT_NS" exec "$VAULT_POD" -- vault read -format=json "auth/$MOUNT/oidc/callback" \
       state="$state" code="$code" client_nonce="$(cat "$STATE_DIR/client-nonce")" 2>"$STATE_DIR/callback.err" \
     | jq -r '"Vault login ok: policies=\(.auth.policies | join(",")) ttl=\(.auth.lease_duration)s"'; then :
  else
    log "Vault refused the callback: $(grep '^\*' "$STATE_DIR/callback.err" | tr '\n' ' ')"
  fi
  if wait "$cap"; then log "claims written: $CLAIMS (names and shapes only)"; cat "$CLAIMS"
  else die "no claims captured ($(tail -1 "$STATE_DIR/capture.log")); raw lines kept: $(if [ -f "$RAW" ]; then wc -l <"$RAW"; else echo 0; fi) in $RAW"; fi
}

status() {
  echo "vault-0 HTTPS_PROXY: $(sts_proxy || true)"
  ids="$(client_ids)"
  echo "OAuth client $OAUTH_CLIENT_NAME: $(wc -w <<<"$ids") in the account"
  if mount_exists; then
    vault_root read -format=json "auth/$MOUNT/role/$ROLE" \
      | jq -r '.data | "role '"$ROLE"': user_claim=\(.user_claim) oidc_scopes=\(.oidc_scopes|join(",")) redirect=\(.allowed_redirect_uris|join(",")) verbose_oidc_logging=\(.verbose_oidc_logging) policies=\(.token_policies|join(","))"'
  else echo "auth mount $MOUNT/: absent"; fi
  if [ -s "$CLAIMS" ]; then echo "claims captured: $CLAIMS ($(grep -vc '^#' "$CLAIMS") claims)"; else echo "claims captured: no"; fi
}

teardown() {
  if mount_exists; then log "disabling auth method $MOUNT/"; vault_root auth disable "$MOUNT"; fi
  ids="$(client_ids)"
  for old in $ids; do
    log "deleting OAuth client $old"
    cfr DELETE "/accounts/@ACCOUNT@/oauth_clients/${old}" | cf_ok "deleting OAuth client $old" >/dev/null
  done
  if [ -n "$(sts_proxy)" ]; then
    log "vault StatefulSet: removing HTTPS_PROXY/NO_PROXY, restart and unseal vault-0"
    k -n "$VAULT_NS" set env sts/vault HTTPS_PROXY- NO_PROXY- >/dev/null
    restart_vault
  fi
  rm -f "$STATE_DIR/client-nonce" "$STATE_DIR/link-time" "$STATE_DIR/capture.log" "$STATE_DIR/callback.err" "$RAW"
  log "done; kept: $CLAIMS (if captured)"
}

case "${1:-}" in
  setup) setup ;;
  link) link ;;
  complete) complete "${2:-}" ;;
  status) status ;;
  teardown) teardown ;;
  *) sed -n '2,27p' "$0" >&2; exit 2 ;;
esac
