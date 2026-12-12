#!/usr/bin/env bash
# Smoke checks of the net area; prints PASS/FAIL/PENDING per check, exits 1 on any FAIL.
# Creates only throwaway objects (namespace net-smoke-<random>, HTTPRoutes labelled adc-net-smoke in
# adc-system, random envtest-* names) and removes them. SMOKE_ACME=0 skips the Let's Encrypt
# staging certificate (DNS-01 through Cloudflare, takes 1-3 min). Prints no secret.
NET="$(cd "$(dirname "$0")" && pwd)"
. "$NET/../../lib.sh"
. "$NET/versions.sh"
set +e

fails=0
pass() { printf 'PASS     %s\n' "$*"; }
fail() { printf 'FAIL     %s\n' "$*"; fails=$((fails+1)); }
pend() { printf 'PENDING  %s\n' "$*"; }
check() { local what="$1"; shift; if "$@" >/dev/null 2>&1; then pass "$what"; else fail "$what"; fi; }
# poll SECONDS CMD...: true once CMD succeeds
poll() { local t="$1"; shift; local end=$((SECONDS+t)); until "$@" >/dev/null 2>&1; do [ $SECONDS -lt $end ] || return 1; sleep 5; done; }

r="$(openssl rand -hex 3)"
SN="net-smoke-$r"
cleanup() {
  [ -z "${restore_edge-}" ] || k -n adc-system annotate gateway adc-edge "external-dns.kubernetes.io/target-" >/dev/null 2>&1
  k -n adc-system delete httproute -l adc-net-smoke=true --ignore-not-found --wait=false >/dev/null 2>&1
  k delete namespace "$SN" --ignore-not-found --wait=false >/dev/null 2>&1
}
trap cleanup EXIT
k create namespace "$SN" --dry-run=client -o yaml | k apply -f - >/dev/null
k -n "$SN" run tools --image="$BIND_IMAGE" --restart=Never --command -- sleep 1800 >/dev/null 2>&1
k -n "$SN" wait --for=condition=Ready pod/tools --timeout=120s >/dev/null
t() { k -n "$SN" exec tools -- "$@"; }
digs() { t dig +short +time=2 +tries=1 "$@" 2>/dev/null; }   # through the pod's resolver (CoreDNS)
resolves() { digs "$1" A | grep -qx "$2"; }
int_gone() { ! t dig +short @10.96.0.53 "$1" A | grep -q . && ! t dig +short @10.96.0.53 "extdns-a-$1" TXT | grep -q .; }
in_pool() { case "$1" in 172.18.250.*) o="${1##*.}"; [ "$o" -ge 0 ] && [ "$o" -le 63 ];; *) false;; esac; }

# ---------------------------------------------------------------- MetalLB
check "metallb: controller and speaker ready" k -n metallb-system wait --for=condition=Ready pod -l app.kubernetes.io/name=metallb --timeout=60s
k -n "$SN" create service loadbalancer lbtest --tcp=80:80 >/dev/null
lb_ip() { ip="$(k -n "$SN" get svc lbtest -o jsonpath='{.status.loadBalancer.ingress[0].ip}')"; [ -n "$ip" ]; }
if poll 60 lb_ip; then lb_ip; in_pool "$ip" && pass "metallb: LoadBalancer Service got $ip from pool adc-dev" || fail "metallb: address $ip not in 172.18.250.0/26"
else fail "metallb: LoadBalancer Service got no address"; fi

# ---------------------------------------------------------------- BIND, TSIG, CoreDNS
bind_soa() { t dig +short @10.96.0.53 int.shareplay.com SOA | grep -q 'ns.int.shareplay.com'; }
fwd_soa() { digs int.shareplay.com SOA | grep -q 'ns.int.shareplay.com'; }
check "bind: SOA int.shareplay.com from 10.96.0.53" bind_soa
check "coredns: SOA int.shareplay.com through the forward" fwd_soa
up="server 10.96.0.53
zone int.shareplay.com
update add unsigned-$r.int.shareplay.com 60 A 192.0.2.9
send"
out="$(printf '%s\n' "$up" | k -n "$SN" exec -i tools -- nsupdate 2>&1)"
if grep -q REFUSED <<<"$out"; then pass "bind: unsigned update REFUSED"; else fail "bind: unsigned update not refused"; fi
bindpod="$(k -n bind get pod -l app=bind -o jsonpath='{.items[0].metadata.name}')"
nsu() { printf 'server 127.0.0.1\nzone int.shareplay.com\n%s\nsend\n' "$1" | k -n bind exec -i "$bindpod" -- nsupdate -k /etc/bind/keys/tsig.conf; }
if nsu "update add tsig-$r.int.shareplay.com 60 A 192.0.2.10" >/dev/null 2>&1 \
  && poll 60 resolves "tsig-$r.int.shareplay.com" 192.0.2.10; then
  pass "bind: TSIG-signed update accepted, record resolves from a pod via CoreDNS"
else fail "bind: TSIG update / CoreDNS resolution"; fi
nsu "update delete tsig-$r.int.shareplay.com A" >/dev/null 2>&1

# ---------------------------------------------------------------- external-dns internal
route() {  # name gateway host [target-annotation]
  jq -n --arg n "$1" --arg g "$2" --arg h "$3" --arg tg "${4-}" '{apiVersion: "gateway.networking.k8s.io/v1", kind: "HTTPRoute",
    metadata: ({name: $n, namespace: "adc-system", labels: {"adc-net-smoke": "true"}}
      + (if $tg == "" then {} else {annotations: {"external-dns.alpha.kubernetes.io/target": $tg}} end)),
    spec: {parentRefs: [{name: $g}], hostnames: [$h], rules: [{matches: [{path: {type: "PathPrefix", value: "/"}}]}]}}' | k apply -f - >/dev/null
}
gw_addr() { k -n adc-system get gateway "$1" -o jsonpath='{.status.addresses[0].value}' 2>/dev/null; }
check "external-dns-internal: running" k -n external-dns rollout status deploy/external-dns-internal --timeout=30s
gi="$(gw_addr adc-internal)"
if [ -z "$gi" ]; then pend "external-dns-internal: Gateway adc-system/adc-internal missing or without address"
else
  in_pool "$gi" && pass "metallb: adc-internal address $gi in pool" || fail "metallb: adc-internal address $gi not in pool"
  h="envtest-$r.int.shareplay.com"
  route "envtest-int-$r" adc-internal "$h"
  if poll 150 resolves "$h" "$gi"; then
    pass "external-dns-internal: HTTPRoute $h on adc-internal -> A $gi in BIND, resolves via CoreDNS"
    if digs "extdns-a-$h" TXT | grep -q 'external-dns/owner=adc-dev-internal'; then pass "external-dns-internal: ownership TXT extdns-a-$h (owner adc-dev-internal)"
    else fail "external-dns-internal: ownership TXT extdns-a-$h"; fi
  else fail "external-dns-internal: $h did not resolve to $gi"; fi
  k -n adc-system delete httproute "envtest-int-$r" >/dev/null
  if poll 150 int_gone "$h"; then
    pass "external-dns-internal: route deleted -> A and TXT removed (policy sync)"
  else fail "external-dns-internal: records left after route deletion"; fi
fi

# ---------------------------------------------------------------- external-dns external (Cloudflare)
check "external-dns-external: running" k -n external-dns rollout status deploy/external-dns-external --timeout=30s
tokid="$(cf GET "/accounts/@ACCOUNT@/tokens/verify" | jq -r '.result.id // empty')"
dnsw="$(cf GET "/accounts/@ACCOUNT@/tokens/${tokid}" | jq -r '[.result.policies[]? | select(.effect=="allow") | .permission_groups[].name] | index("DNS Write") != null')"
[ "$dnsw" = true ] && pass "cloudflare: token active with DNS Write" || fail "cloudflare: token not active or lacks DNS Write"
zid="$(cf GET "/zones?name=${CF_ZONE}" | jq -r '.result[0].id // empty')"
tid="$(cf GET "/accounts/@ACCOUNT@/cfd_tunnel?is_deleted=false&name=${TUNNEL_NAME}" | jq -r '[.result[] | select(.name=="'"$TUNNEL_NAME"'")][0].id // empty')"
recs() { cf GET "/zones/${zid}/dns_records?name=$1" | jq -r '.result[] | "\(.type) \(.content) \(.proxied)"'; }
cf_cname() { recs "$1" | grep -qx "CNAME $2 true"; }
cf_gone() { [ -z "$(recs "$1")" ] && [ -z "$(recs "$2")" ]; }
if [ -z "$(gw_addr adc-edge)" ]; then pend "external-dns-external: Gateway adc-system/adc-edge missing"
elif [ -z "$zid" ] || [ -z "$tid" ]; then fail "external-dns-external: zone $CF_ZONE or tunnel $TUNNEL_NAME not found"
else
  h="envtest-$r.shareplay.com"; tx="extdns-cname-$h"
  # external-dns v0.24 reads the target annotation from the Gateway only (route-level target
  # annotations are ignored: the record would be an A to adc-edge's MetalLB address, which
  # Cloudflare refuses to proxy). If adc-edge lacks it, set it for the test and remove it after.
  ta="external-dns.kubernetes.io/target"
  cur_t="$(k -n adc-system get gateway adc-edge -o json | jq -r --arg a "$ta" '.metadata.annotations[$a] // empty')"
  if [ "$cur_t" = "${tid}.cfargotunnel.com" ]; then pass "external-dns-external: Gateway adc-edge carries $ta=<tunnel-id>.cfargotunnel.com"
  else
    pend "external-dns-external: Gateway adc-edge has no $ta=<tunnel-id>.cfargotunnel.com (set by smoke for the test only)"
    k -n adc-system annotate gateway adc-edge --overwrite "$ta=${tid}.cfargotunnel.com" >/dev/null
    restore_edge=1
  fi
  route "envtest-ext-$r" adc-edge "$h"
  if poll 150 cf_cname "$h" "${tid}.cfargotunnel.com"; then
    pass "external-dns-external: HTTPRoute $h on adc-edge (target annotation on the Gateway) -> proxied CNAME to <tunnel-id>.cfargotunnel.com"
    recs "$tx" | grep -q 'external-dns/owner=adc-dev-external' && pass "external-dns-external: ownership TXT $tx (owner adc-dev-external)" \
      || fail "external-dns-external: ownership TXT $tx"
  else fail "external-dns-external: CNAME for $h not created"; fi
  k -n adc-system delete httproute "envtest-ext-$r" >/dev/null
  if poll 150 cf_gone "$h" "$tx"; then
    pass "external-dns-external: route deleted -> CNAME and TXT removed (policy sync)"
  else fail "external-dns-external: records left in Cloudflare for $h / $tx (delete by hand)"; fi
  [ -z "${restore_edge-}" ] || { k -n adc-system annotate gateway adc-edge "$ta-" >/dev/null; unset restore_edge; }
  [ -n "$(recs "$VAULT_HOST")" ] && pass "external-dns-external: unowned $VAULT_HOST untouched" || fail "external-dns-external: $VAULT_HOST missing!"
fi

# ---------------------------------------------------------------- cert-manager
for i in adc-private-ca letsencrypt-cloudflare letsencrypt-cloudflare-staging; do
  check "cert-manager: ClusterIssuer $i Ready" k wait --for=condition=Ready "clusterissuer/$i" --timeout=30s
done
cert() {  # name issuer dns
  jq -n --arg ns "$SN" --arg n "$1" --arg i "$2" --arg d "$3" '{apiVersion: "cert-manager.io/v1", kind: "Certificate",
    metadata: {name: $n, namespace: $ns}, spec: {secretName: $n, dnsNames: [$d],
    issuerRef: {kind: "ClusterIssuer", name: $i, group: "cert-manager.io"}}}' | k apply -f - >/dev/null
}
cert private adc-private-ca "echo.$SN.svc.cluster.local"
if k -n "$SN" wait --for=condition=Ready certificate/private --timeout=90s >/dev/null 2>&1; then
  root="$(k -n cert-manager get secret adc-private-ca-root -o jsonpath='{.data.tls\.crt}')"
  ca="$(k -n "$SN" get secret private -o jsonpath='{.data.ca\.crt}')"
  [ "$root" = "$ca" ] && pass "cert-manager: adc-private-ca issued a certificate chained to the root" \
    || fail "cert-manager: adc-private-ca certificate's ca.crt is not the root"
else fail "cert-manager: adc-private-ca certificate not Ready"; fi
for n in agentgateway-system adc-system adc-stubs adc-runtime; do
  if ! k get ns "$n" >/dev/null 2>&1; then pend "trust: namespace $n does not exist (run export-ca.sh after it does)"
  elif [ "$(k -n "$n" get configmap adc-private-ca -o jsonpath='{.data.ca\.crt}' 2>/dev/null)" = "$(k -n cert-manager get secret adc-private-ca-root -o jsonpath='{.data.tls\.crt}' | base64 -d)" ]; then
    pass "trust: ConfigMap $n/adc-private-ca holds the CA"
  else fail "trust: ConfigMap $n/adc-private-ca missing or stale (run export-ca.sh)"; fi
done
if [ "${SMOKE_ACME:-1}" = 0 ]; then pend "cert-manager: Let's Encrypt staging DNS-01 skipped (SMOKE_ACME=0)"
else
  d="envtest-$r.int.shareplay.com"
  cert acme letsencrypt-cloudflare-staging "$d"
  if k -n "$SN" wait --for=condition=Ready certificate/acme --timeout=360s >/dev/null 2>&1; then
    iss="$(k -n "$SN" get secret acme -o jsonpath='{.data.tls\.crt}' | base64 -d | openssl x509 -noout -issuer 2>/dev/null)"
    case "$iss" in *STAGING*|*"(STAGING)"*|*Fake*) pass "cert-manager: letsencrypt-cloudflare-staging issued $d by DNS-01 ($iss)";;
      *) fail "cert-manager: unexpected issuer for $d: $iss";; esac
  else
    fail "cert-manager: staging certificate for $d not Ready: $(k -n "$SN" get certificate acme -o jsonpath='{.status.conditions[0].message}')"
  fi
  k -n "$SN" delete certificate acme --wait=true >/dev/null 2>&1; k -n "$SN" delete secret acme --ignore-not-found >/dev/null 2>&1
fi

echo; [ "$fails" = 0 ] && { echo "smoke: all checks passed"; exit 0; } || { echo "smoke: $fails check(s) FAILED"; exit 1; }
