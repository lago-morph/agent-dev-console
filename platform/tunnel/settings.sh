# shellcheck shell=bash disable=SC2034
# Settings and Cloudflare API helpers of area tunnel, shared by install.sh and smoke.sh. Sourced
# after ../lib.sh. Names are the owner decisions recorded on bead adc-njl.1 (2026-12-12).
TUNNEL_NAME="agent-dev-console-mvp"      # the dev cluster's agent-dev-console-dev is never touched
CONSOLE_HOST="adc.shareplay.com"         # 04 §9.3 endpoints.external.url
ENDPOINT_HOST="adc-api.shareplay.com"    # 04 §9.3 inbound.external.baseUrl
CONSOLE_NS="adc-system"                  # <console-ns>: the chart's Gateway adc-edge lives there
EDGE_ORIGIN="http://adc-edge.${CONSOLE_NS}.svc.cluster.local:80"
# The owner's roadmap board (util/roadmap-board, bead adc-2w4.1): a server on the host, run only on
# request, listening on the kind network's gateway address (the host as the cluster's pods see it).
# Behind its own "Sign in with Cloudflare"; cloudflared answers 502 while it is down.
ROADMAP_HOST="roadmap.shareplay.com"
ROADMAP_ORIGIN="http://172.18.0.1:8790"
TUNNEL_NS="cloudflared"
CF_SECRETS_FILE="${HOME}/.secrets/cloudflare"
# Read by smoke.sh only, to check they are unchanged.
DEV_TUNNEL_NAME="agent-dev-console-dev"
DEV_VAULT_HOST="vault.shareplay.com"
CF_ZONE="shareplay.com"
# cloudflared replicas (bead: 2). ADC_TUNNEL_REPLICAS=0 is for a host cloudflared cannot connect
# out of (README "Cloud sandbox"): everything is applied, no pod runs, smoke.sh fails.
REPLICAS="${ADC_TUNNEL_REPLICAS:-2}"

# cf METHOD PATH [JSON-BODY]: Cloudflare API call; @ACCOUNT@ in PATH is the account id. Prints the
# raw JSON answer: callers filter it through jq and never print a secret field. The credentials
# are read in this function only, in a subshell, and the token is sent as a header from a pipe.
# An answer with error 971 (request throttling, seen on this account) is retried up to 5 times.
cf() {
  local method="$1" path="$2" body="${3-}" ans="" _
  [ -r "$CF_SECRETS_FILE" ] || die "$CF_SECRETS_FILE is missing"
  for _ in 1 2 3 4 5 6; do
    ans="$(
      set -a
      # shellcheck source=/dev/null
      . "$CF_SECRETS_FILE"
      set +a
      : "${CLOUDFLARE_API_TOKEN:?not set in $CF_SECRETS_FILE}" "${CLOUDFLARE_ACCOUNT_ID:?not set in $CF_SECRETS_FILE}"
      path="${path//@ACCOUNT@/$CLOUDFLARE_ACCOUNT_ID}"
      if [ -n "$body" ]; then
        curl -sS -m 30 -X "$method" -H @<(printf 'Authorization: Bearer %s\n' "$CLOUDFLARE_API_TOKEN") \
          -H 'Content-Type: application/json' --data-binary @- "https://api.cloudflare.com/client/v4${path}" <<<"$body"
      else
        curl -sS -m 30 -X "$method" -H @<(printf 'Authorization: Bearer %s\n' "$CLOUDFLARE_API_TOKEN") \
          "https://api.cloudflare.com/client/v4${path}"
      fi
    )" || true
    [ "$(jq -r '[.errors[]?.code] | index(971) != null' <<<"$ans" 2>/dev/null)" = true ] || break
    sleep 10
  done
  printf '%s' "$ans"
}

# Fails with the API's error codes and messages (never values) unless the answer on stdin has
# success=true; else passes the answer on.
cf_ok() {
  local what="$1" ans; ans="$(cat)"
  if [ "$(jq -r '.success' <<<"$ans" 2>/dev/null)" != "true" ]; then
    jq -c '[.errors[]? | {code, message}]' <<<"$ans" >&2 || true
    die "Cloudflare API: $what failed"
  fi
  printf '%s' "$ans"
}

# The ingress rules the tunnel must have, as [{hostname, service}] (hostname null: catch-all).
want_ingress() {
  jq -nc --arg c "$CONSOLE_HOST" --arg e "$ENDPOINT_HOST" --arg s "$EDGE_ORIGIN" --arg r "$ROADMAP_HOST" --arg ro "$ROADMAP_ORIGIN" \
    '[{hostname: $c, service: $s}, {hostname: $e, service: $s}, {hostname: $r, service: $ro}, {hostname: null, service: "http_status:404"}]'
}
# Filters a "configurations" answer on stdin to the same shape.
have_ingress() { jq -c '[.result.config.ingress[]? | {hostname: (.hostname // null), service}]'; }
# tunnel_ids NAME: ids of the tunnels with exactly this name that are not deleted, one per line.
tunnel_ids() {
  cf GET "/accounts/@ACCOUNT@/cfd_tunnel?is_deleted=false&name=$1" | cf_ok "listing tunnels named $1" \
    | jq -r --arg n "$1" '.result[] | select(.name == $n) | .id'
}
