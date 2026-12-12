#!/usr/bin/env bash
# Cloudflare tunnel for vault.shareplay.com. Idempotent:
#   1. the remotely-managed tunnel agent-dev-console-dev (created if missing);
#   2. its ingress config: vault.shareplay.com -> http://vault.vault.svc:8200, else 404;
#   3. the DNS record vault.shareplay.com: proxied CNAME to <tunnel-id>.cfargotunnel.com;
#   4. the Secret cloudflared/cloudflared-token (tunnel token, straight from the API answer);
#   5. the cloudflared Deployment (cloudflared.yaml).
# Needs CLOUDFLARE_API_TOKEN and CLOUDFLARE_ACCOUNT_ID in ~/.secrets/cloudflare, with
# Cloudflare Tunnel Edit (account) and DNS Edit (zone shareplay.com). Prints no secret.
. "$(dirname "$0")/lib.sh"

tid="$(cf GET "/accounts/@ACCOUNT@/cfd_tunnel?is_deleted=false&name=${TUNNEL_NAME}" | cf_ok "listing tunnels" \
  | jq -r '[.result[] | select(.name == "'"$TUNNEL_NAME"'")][0].id // empty')"
if [ -z "$tid" ]; then
  log "creating tunnel $TUNNEL_NAME"
  tid="$(cf POST "/accounts/@ACCOUNT@/cfd_tunnel" "$(jq -nc --arg n "$TUNNEL_NAME" '{name: $n, config_src: "cloudflare"}')" \
    | cf_ok "creating the tunnel" | jq -r '.result.id')"
else
  log "tunnel $TUNNEL_NAME exists"
fi
log "tunnel id $tid"
# The tunnel id is not secret; publish it for the external-dns target annotation on Gateway
# adc-system/adc-edge (platform/gateway/install.sh; SP-29: external-dns reads it from the Gateway only).
k create namespace cloudflared --dry-run=client -o yaml | k apply -f - >/dev/null
k -n cloudflared create configmap tunnel-info --from-literal=id="$tid" --dry-run=client -o yaml | k apply -f - >/dev/null

log "setting the tunnel's ingress rules"
cfg="$(jq -nc --arg h "$VAULT_HOST" '{config: {ingress: [
  {hostname: $h, service: "http://vault.vault.svc:8200", originRequest: {}},
  {service: "http_status:404"}]}}')"
cf PUT "/accounts/@ACCOUNT@/cfd_tunnel/${tid}/configurations" "$cfg" | cf_ok "setting the tunnel config" \
  | jq -c '{version: .result.version, ingress: [.result.config.ingress[] | {hostname, service}]}'

zid="$(cf GET "/zones?name=${CF_ZONE}" | cf_ok "finding zone $CF_ZONE" | jq -r '.result[0].id // empty')"
[ -n "$zid" ] || die "zone $CF_ZONE not found"
rec="$(jq -nc --arg n "$VAULT_HOST" --arg c "${tid}.cfargotunnel.com" \
  '{type: "CNAME", name: $n, content: $c, proxied: true, ttl: 1, comment: "agent-dev-console dev cluster tunnel (deploy/dev-cluster/tunnel.sh)"}')"
rid="$(cf GET "/zones/${zid}/dns_records?name=${VAULT_HOST}" | cf_ok "reading DNS records" | jq -r '.result[0].id // empty')"
if [ -z "$rid" ]; then
  log "creating DNS record $VAULT_HOST"
  cf POST "/zones/${zid}/dns_records" "$rec" | cf_ok "creating the DNS record" | jq -c '.result | {name, type, content, proxied}'
else
  log "updating DNS record $VAULT_HOST"
  cf PUT "/zones/${zid}/dns_records/${rid}" "$rec" | cf_ok "updating the DNS record" | jq -c '.result | {name, type, content, proxied}'
fi

log "writing Secret cloudflared/cloudflared-token"
k apply -f - <<<'{"apiVersion":"v1","kind":"Namespace","metadata":{"name":"cloudflared"}}' >/dev/null
# The token flows API answer -> jq -> kubectl (stdin) -> manifest (pipe) -> kubectl apply.
cf GET "/accounts/@ACCOUNT@/cfd_tunnel/${tid}/token" | cf_ok "reading the tunnel token" | jq -j '.result' \
  | k -n cloudflared create secret generic cloudflared-token --from-file=token=/dev/stdin --dry-run=client -o json \
  | k apply -f -

log "deploying cloudflared ($CLOUDFLARED_IMAGE)"
existed="$(k -n cloudflared get deploy cloudflared -o name 2>/dev/null || true)"
sed "s|image: CLOUDFLARED_IMAGE|image: ${CLOUDFLARED_IMAGE}|" "$HERE/cloudflared.yaml" | k apply -f -
# The token is only read at start: restart pods that were already running.
[ -z "$existed" ] || k -n cloudflared rollout restart deploy/cloudflared >/dev/null
k -n cloudflared rollout status deploy/cloudflared --timeout=180s
