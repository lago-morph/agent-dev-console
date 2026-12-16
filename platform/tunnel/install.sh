#!/usr/bin/env bash
# Cloudflare tunnel of the MVP cluster (bead adc-njl.5; 00 §21.1, §21.5; 04 §9.3). Idempotent,
# converges; can run alone. Ported from deploy/dev-cluster/tunnel.sh (branch claude/spikes).
#   1. the remotely-managed tunnel agent-dev-console-mvp (found by name, created if missing);
#   2. its ingress rules in Cloudflare: adc.shareplay.com and adc-api.shareplay.com ->
#      http://adc-edge.adc-system.svc.cluster.local:80 (the console chart's Gateway),
#      roadmap.shareplay.com -> the owner's roadmap board on the host (util/roadmap-board), else 404;
#      written only when they differ;
#   3. ConfigMap cloudflared/tunnel-info (key id: the tunnel id, not a secret) for the
#      external-dns target annotation <id>.cfargotunnel.com on adc-edge (SP-29, ASM-19);
#   4. Secret cloudflared/cloudflared-token (the tunnel token, straight from the API answer);
#   5. Deployment cloudflared/cloudflared (cloudflared.yaml, 2 replicas).
# No DNS record is made here: external-dns publishes the two hosts (bead adc-njl.6). The dev
# cluster's tunnel agent-dev-console-dev and its records are never read or written.
# Needs curl, jq, and CLOUDFLARE_API_TOKEN (Cloudflare Tunnel Edit on the account) and
# CLOUDFLARE_ACCOUNT_ID in ~/.secrets/cloudflare. Prints no secret.
TUNNEL="$(cd "$(dirname "$0")" && pwd)"
# shellcheck source-path=SCRIPTDIR source=../lib.sh
. "$TUNNEL/../lib.sh"
# shellcheck source-path=SCRIPTDIR source=settings.sh
. "$TUNNEL/settings.sh"

[ -r "$CF_SECRETS_FILE" ] || die "$CF_SECRETS_FILE is missing"
case "$REPLICAS" in ''|*[!0-9]*) die "ADC_TUNNEL_REPLICAS must be a number, got '$REPLICAS'";; esac
image="$(pin cloudflared.images.cloudflared)"

# ---------------------------------------------------------------- 1. tunnel
ids="$(tunnel_ids "$TUNNEL_NAME")"
case "$(grep -c . <<<"$ids")" in
  0)
    log "creating tunnel $TUNNEL_NAME"
    tid="$(cf POST "/accounts/@ACCOUNT@/cfd_tunnel" "$(jq -nc --arg n "$TUNNEL_NAME" '{name: $n, config_src: "cloudflare"}')" \
      | cf_ok "creating the tunnel" | jq -r '.result.id')"
    ;;
  1) tid="$ids"; log "tunnel $TUNNEL_NAME exists" ;;
  *) die "more than one tunnel named $TUNNEL_NAME" ;;
esac
[ -n "$tid" ] || die "no tunnel id"
log "tunnel id $tid"

# ---------------------------------------------------------------- 2. ingress rules
want="$(want_ingress)"
have="$(cf GET "/accounts/@ACCOUNT@/cfd_tunnel/${tid}/configurations" | cf_ok "reading the tunnel config" | have_ingress)"
if [ "$have" = "$want" ]; then
  log "ingress rules already set"
else
  log "setting the tunnel's ingress rules"
  cfg="$(jq -c '{config: {ingress: map(if .hostname then . + {originRequest: {}} else {service} end)}}' <<<"$want")"
  cf PUT "/accounts/@ACCOUNT@/cfd_tunnel/${tid}/configurations" "$cfg" | cf_ok "setting the tunnel config" \
    | jq -c '{version: .result.version, ingress: [.result.config.ingress[] | {hostname, service}]}'
fi

# ---------------------------------------------------------------- 3. tunnel id for external-dns
k create namespace "$TUNNEL_NS" --dry-run=client -o yaml | k apply -f - >/dev/null
k -n "$TUNNEL_NS" create configmap tunnel-info --from-literal=id="$tid" --dry-run=client -o yaml | k apply -f - >/dev/null

# ---------------------------------------------------------------- 4. tunnel token
log "Secret $TUNNEL_NS/cloudflared-token"
# The token flows API answer -> jq -> shell variable -> kubectl (stdin, printf is a builtin: not
# in any argument list) -> manifest (pipe) -> kubectl apply. It is read first and checked, so a
# failed read never applies a Secret with an empty token.
token="$(cf GET "/accounts/@ACCOUNT@/cfd_tunnel/${tid}/token" | cf_ok "reading the tunnel token" | jq -j '.result // empty')"
[ -n "$token" ] || die "the Cloudflare API returned no token for tunnel $TUNNEL_NAME"
secret_out="$(printf '%s' "$token" \
  | k -n "$TUNNEL_NS" create secret generic cloudflared-token --from-file=token=/dev/stdin --dry-run=client -o json \
  | k apply -f -)"
unset token

# ---------------------------------------------------------------- 5. cloudflared
log "cloudflared $image, $REPLICAS replicas"
existed="$(k -n "$TUNNEL_NS" get deploy cloudflared -o name 2>/dev/null || true)"
sed -e "s|image: CLOUDFLARED_IMAGE|image: ${image}|" -e "s|^  replicas: 2\$|  replicas: ${REPLICAS}|" \
  "$TUNNEL/cloudflared.yaml" | k apply -f - >/dev/null
# The token is only read at start: restart pods that ran with another one.
case "$secret_out" in *unchanged*) ;; *) [ -z "$existed" ] || k -n "$TUNNEL_NS" rollout restart deploy/cloudflared >/dev/null ;; esac
if [ "$REPLICAS" = 0 ]; then
  log "ADC_TUNNEL_REPLICAS=0: no cloudflared pod runs, the tunnel has no connector"
else
  k -n "$TUNNEL_NS" rollout status deploy/cloudflared --timeout=180s >/dev/null \
    || die "cloudflared is not Ready (it is Ready only once connected to Cloudflare): kubectl --context $CTX -n $TUNNEL_NS logs deploy/cloudflared"
fi
log "tunnel: done"
