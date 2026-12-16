#!/usr/bin/env bash
# Smoke test of the tunnel area (bead adc-njl.5). Prints PASS/FAIL per check, exit 1 on any FAIL.
# Creates and changes nothing, in the cluster or in Cloudflare (GET requests only).
#   Tunnel agent-dev-console-mvp: exists once, remotely managed; ConfigMap cloudflared/tunnel-info
#     holds its id; the Secret's token is this tunnel's; the Deployment runs the pinned image with
#     2 of 2 pods Ready; the Cloudflare API reports the tunnel healthy with connections registered.
#   Remote configuration: exactly adc.shareplay.com and adc-api.shareplay.com -> adc-edge,
#     roadmap.shareplay.com -> the roadmap board on the host (util/roadmap-board), then the 404
#     catch-all.
#   Dev cluster: tunnel agent-dev-console-dev still exists, is another tunnel, still forwards
#     vault.shareplay.com and none of the MVP hosts; the record vault.shareplay.com is still the
#     proxied CNAME to the dev tunnel.
# The end-to-end request through the tunnel needs the external-dns records and adc-edge: it is
# the DNS bead's smoke (adc-njl.6). Prints no secret.
TUNNEL="$(cd "$(dirname "$0")" && pwd)"
# shellcheck source-path=SCRIPTDIR source=../lib.sh
. "$TUNNEL/../lib.sh"
# shellcheck source-path=SCRIPTDIR source=settings.sh
. "$TUNNEL/settings.sh"
set +e
fails=0
check() { if [ "$2" = "$3" ]; then echo "PASS $1"; else echo "FAIL $1 (got '$2', want '$3')"; fails=$((fails+1)); fi; }
# cfq PATH: the API answer, or {} if the call failed (the check on it then fails).
cfq() { local a; a="$(cf GET "$1")"; if [ "$(jq -r '.success' <<<"$a" 2>/dev/null)" = true ]; then printf '%s' "$a"; else echo '{}'; fi; }

# ---------------------------------------------------------------- the MVP tunnel
tid="$(tunnel_ids "$TUNNEL_NAME")"
check "tunnel $TUNNEL_NAME exists once" "$(grep -c . <<<"$tid")" 1
tun="$(cfq "/accounts/@ACCOUNT@/cfd_tunnel/${tid:-none}")"
check "tunnel is remotely managed" "$(jq -r '.result.config_src' <<<"$tun")" cloudflare
check "ConfigMap $TUNNEL_NS/tunnel-info holds the tunnel id" \
  "$(k -n "$TUNNEL_NS" get configmap tunnel-info -o jsonpath='{.data.id}' 2>/dev/null)" "${tid:-<no tunnel>}"
# The token is base64 JSON whose field t is the tunnel id; only that field is read.
check "Secret $TUNNEL_NS/cloudflared-token is this tunnel's token" \
  "$(k -n "$TUNNEL_NS" get secret cloudflared-token -o jsonpath='{.data.token}' 2>/dev/null | base64 -d 2>/dev/null \
     | base64 -d 2>/dev/null | jq -r '.t' 2>/dev/null)" "${tid:-<no tunnel>}"
check "cloudflared image is the pin" \
  "$(k -n "$TUNNEL_NS" get deploy cloudflared -o jsonpath='{.spec.template.spec.containers[0].image}' 2>/dev/null)" \
  "$(pin cloudflared.images.cloudflared)"
check "cloudflared pods Ready" \
  "$(k -n "$TUNNEL_NS" get deploy cloudflared -o jsonpath='{.status.readyReplicas}/{.spec.replicas}' 2>/dev/null)" 2/2
check "Cloudflare API: tunnel status" "$(jq -r '.result.status' <<<"$tun")" healthy
conns="$(jq -r '.result.connections | length' <<<"$tun" 2>/dev/null)"
check "Cloudflare API: connections registered (${conns:-0})" "$([ "${conns:-0}" -gt 0 ] 2>/dev/null && echo yes)" yes

# ---------------------------------------------------------------- its remote configuration
check "remote configuration: $CONSOLE_HOST, $ENDPOINT_HOST -> $EDGE_ORIGIN, $ROADMAP_HOST -> $ROADMAP_ORIGIN, then 404" \
  "$(cfq "/accounts/@ACCOUNT@/cfd_tunnel/${tid:-none}/configurations" | have_ingress)" "$(want_ingress)"

# ---------------------------------------------------------------- the dev cluster's tunnel
dev="$(tunnel_ids "$DEV_TUNNEL_NAME")"
check "dev: tunnel $DEV_TUNNEL_NAME exists once" "$(grep -c . <<<"$dev")" 1
check "dev: it is another tunnel" "$([ -n "$dev" ] && [ "$dev" != "$tid" ] && echo yes)" yes
devcfg="$(cfq "/accounts/@ACCOUNT@/cfd_tunnel/${dev:-none}/configurations")"
check "dev: its configuration still forwards $DEV_VAULT_HOST" \
  "$(jq -r --arg h "$DEV_VAULT_HOST" '[.result.config.ingress[]? | select(.hostname == $h)] | length' <<<"$devcfg")" 1
check "dev: its configuration has no MVP host" \
  "$(jq -r --arg c "$CONSOLE_HOST" --arg e "$ENDPOINT_HOST" \
     'if .result then [.result.config.ingress[]? | select(.hostname == $c or .hostname == $e)] | length else "unknown" end' <<<"$devcfg")" 0
zid="$(cfq "/zones?name=$CF_ZONE" | jq -r '.result[0].id // empty')"
check "dev: $DEV_VAULT_HOST is the proxied CNAME to the dev tunnel" \
  "$(cfq "/zones/${zid:-none}/dns_records?name=$DEV_VAULT_HOST" | jq -c '[.result[]? | {type, content, proxied}]')" \
  "[{\"type\":\"CNAME\",\"content\":\"${dev:-<no tunnel>}.cfargotunnel.com\",\"proxied\":true}]"

if [ "$fails" -eq 0 ]; then echo "ALL PASS"; else echo "$fails FAILED"; exit 1; fi
