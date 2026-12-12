#!/usr/bin/env bash
# Network platform of the dev cluster (00 §21.3-§21.5, 04 §9.3). Idempotent:
#   1. MetalLB (L2), pool adc-dev = 172.18.250.0/26 of kind's Docker network;
#   2. BIND9 authoritative for int.shareplay.com (ns bind, Service 10.96.0.53), TSIG key
#      generated here into Secret bind/bind-tsig (never printed);
#   3. CoreDNS forward int.shareplay.com -> BIND (marked block in the coredns ConfigMap);
#   4. cert-manager, ClusterIssuers adc-private-ca, letsencrypt-cloudflare(-staging), and the CA
#      certificate exported as ConfigMap adc-private-ca into the consumer namespaces;
#   5. external-dns-internal (HTTPRoute on adc-internal -> RFC 2136 -> BIND) and
#      external-dns-external (HTTPRoute on adc-edge -> Cloudflare shareplay.com), once the
#      Gateway API CRDs exist (waits up to WAIT_GATEWAY_API_CRDS seconds, default 1500).
# Needs ~/.secrets/cloudflare (CLOUDFLARE_API_TOKEN with DNS Write on shareplay.com). Prints no secret.
NET="$(cd "$(dirname "$0")" && pwd)"
. "$NET/../../lib.sh"
. "$NET/versions.sh"

h() { helm --kube-context "$CTX" "$@"; }
retry() { local n=0; until "$@"; do n=$((n+1)); [ "$n" -lt 30 ] || return 1; sleep 5; done; }
ns() { k create namespace "$1" --dry-run=client -o yaml | k apply -f - >/dev/null; }

# ---------------------------------------------------------------- preflight
subnet="$(docker network inspect kind | jq -r '.[0].IPAM.Config[] | select(.Subnet | contains(":") | not) | .Subnet')"
[ "$subnet" = "172.18.0.0/16" ] || die "kind Docker network is $subnet, metallb-pool.yaml assumes 172.18.0.0/16"
taken="$(docker network inspect kind | jq -r '.[0].Containers[].IPv4Address' | grep -c '^172\.18\.250\.' || true)"
[ "$taken" = 0 ] || die "a container on the kind network uses an address in 172.18.250.0/24"

log "checking the Cloudflare token (DNS Write on the account's zones)"
tokid="$(cf GET "/accounts/@ACCOUNT@/tokens/verify" | cf_ok "verifying the token" | jq -r '.result.id')"
perm="$(cf GET "/accounts/@ACCOUNT@/tokens/${tokid}" | cf_ok "reading the token's policies" \
  | jq -r '[.result.policies[] | select(.effect == "allow") | .permission_groups[].name] | index("DNS Write") != null')"
[ "$perm" = true ] || die "the Cloudflare token lacks DNS Write"

# ---------------------------------------------------------------- 1. MetalLB
log "MetalLB chart $METALLB_CHART_VERSION"
ns metallb-system
k label namespace metallb-system --overwrite pod-security.kubernetes.io/enforce=privileged \
  pod-security.kubernetes.io/audit=privileged pod-security.kubernetes.io/warn=privileged >/dev/null
h upgrade --install metallb metallb --repo https://metallb.github.io/metallb --version "$METALLB_CHART_VERSION" \
  -n metallb-system -f "$NET/metallb-values.yaml" --wait --timeout 5m >/dev/null
retry k apply -f "$NET/metallb-pool.yaml"

# ---------------------------------------------------------------- 2. BIND9 + TSIG
log "BIND9 ($BIND_IMAGE)"
ns bind
new_key=false
if ! k -n bind get secret bind-tsig >/dev/null 2>&1; then
  log "generating TSIG key adc-external-dns into Secret bind/bind-tsig"
  tmp="$(mktemp -d)"; trap 'rm -rf "$tmp"' EXIT
  ( umask 077
    s="$(openssl rand -base64 32)"
    printf '%s' "$s" >"$tmp/secret"
    printf 'key "adc-external-dns" {\n  algorithm hmac-sha256;\n  secret "%s";\n};\n' "$s" >"$tmp/tsig.conf" )
  k -n bind create secret generic bind-tsig --from-file=secret="$tmp/secret" --from-file=tsig.conf="$tmp/tsig.conf" \
    --from-literal=keyname=adc-external-dns --from-literal=algorithm=hmac-sha256 --dry-run=client -o json | k apply -f - >/dev/null
  rm -rf "$tmp"
  new_key=true
fi
existed="$(k -n bind get deploy bind -o name 2>/dev/null || true)"
sed "s|image: BIND_IMAGE|image: ${BIND_IMAGE}|" "$NET/bind.yaml" | k apply -f -
# A new key is only read at start.
[ "$new_key" = false ] || [ -z "$existed" ] || k -n bind rollout restart deploy/bind >/dev/null
k -n bind rollout status deploy/bind --timeout=180s

# ---------------------------------------------------------------- 3. CoreDNS forward
log "CoreDNS: forward int.shareplay.com to BIND 10.96.0.53"
cur="$(k -n kube-system get configmap coredns -o jsonpath='{.data.Corefile}')"
block='# adc-net begin: int.shareplay.com -> BIND (deploy/dev-cluster/platform/net)
int.shareplay.com:53 {
    errors
    cache 10
    forward . 10.96.0.53
}
# adc-net end'
want="$(printf '%s\n' "$cur" | awk '/^# adc-net begin/{skip=1} !skip{print} /^# adc-net end/{skip=0}')
$block"
if [ "$cur" != "$want" ]; then
  k -n kube-system patch configmap coredns --type merge -p "$(jq -nc --arg c "$want" '{data: {Corefile: $c}}')" >/dev/null
  log "coredns ConfigMap patched (the reload plugin applies it within about a minute)"
else
  log "coredns ConfigMap already has the forward"
fi

# ---------------------------------------------------------------- 4. cert-manager + issuers
log "cert-manager $CERT_MANAGER_VERSION"
ns cert-manager
h upgrade --install cert-manager cert-manager --repo https://charts.jetstack.io --version "$CERT_MANAGER_VERSION" \
  -n cert-manager -f "$NET/cert-manager-values.yaml" --wait --timeout 5m >/dev/null

cf_token_secret() {  # namespace: Secret <ns>/cloudflare-api-token, key api-token, from ~/.secrets/cloudflare
  ( set -a; . "$CF_SECRETS_FILE"; set +a; printf '%s' "${CLOUDFLARE_API_TOKEN:?}" ) \
    | k -n "$1" create secret generic cloudflare-api-token --from-file=api-token=/dev/stdin --dry-run=client -o json \
    | k apply -f - >/dev/null
}
cf_token_secret cert-manager
retry k apply -f "$NET/issuers.yaml"
k wait --for=condition=Ready clusterissuer/adc-private-ca clusterissuer/letsencrypt-cloudflare \
  clusterissuer/letsencrypt-cloudflare-staging --timeout=180s
"$NET/export-ca.sh"

# ---------------------------------------------------------------- 5. external-dns x2
log "external-dns chart $EXTERNAL_DNS_CHART_VERSION"
ns external-dns
k -n bind get secret bind-tsig -o json \
  | jq '{apiVersion: "v1", kind: "Secret", type: "Opaque", metadata: {name: "rfc2136-tsig", namespace: "external-dns"}, data: {secret: .data.secret}}' \
  | k apply -f - >/dev/null
cf_token_secret external-dns

wait_s="${WAIT_GATEWAY_API_CRDS:-1500}"
until k get crd httproutes.gateway.networking.k8s.io gateways.gateway.networking.k8s.io >/dev/null 2>&1; do
  [ "$wait_s" -gt 0 ] || { log "Gateway API CRDs missing: external-dns NOT installed (rerun install.sh after area gateway)"; exit 0; }
  log "waiting for the Gateway API CRDs (area gateway), ${wait_s}s left"
  sleep 30; wait_s=$((wait_s-30))
done
for side in internal external; do
  h upgrade --install "external-dns-$side" external-dns --repo https://kubernetes-sigs.github.io/external-dns/ \
    --version "$EXTERNAL_DNS_CHART_VERSION" -n external-dns -f "$NET/external-dns-$side-values.yaml" \
    --wait --timeout 5m >/dev/null
  # Secrets are read at start only: pick up a new TSIG key / token.
  [ "$new_key" = false ] || k -n external-dns rollout restart "deploy/external-dns-$side" >/dev/null
  k -n external-dns rollout status "deploy/external-dns-$side" --timeout=180s
done
log "done"
