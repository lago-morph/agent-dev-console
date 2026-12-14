#!/usr/bin/env bash
# Smoke test of the net area. Prints PASS/FAIL per check (SKIP for checks that do not apply yet),
# exit 1 on any FAIL. Test objects live in namespace adc-smoke-net, deleted at the end unless
# KEEP=1.
#   MetalLB: a LoadBalancer Service gets an address from pool adc-mvp (172.18.250.64/26), not from
#     the dev cluster's 172.18.250.0/26, and answers HTTP from the host (L2 announcement works).
#   cert-manager: the four ClusterIssuers Ready; a certificate from adc-private-ca verifies
#     against the root; ConfigMap adc-private-ca holds the root in each consumer namespace that
#     exists; a Let's Encrypt staging certificate for the throwaway name
#     mvp-smoke-<random>.shareplay.com is issued by DNS-01 through Cloudflare, then deleted, and
#     its _acme-challenge TXT record is gone from Cloudflare. SMOKE_ACME=0 skips the staging
#     certificate (1-3 min).
#   DNS (bead adc-njl.6): BIND answers the SOA of mvp.int.shareplay.com, directly and through the
#     CoreDNS forward from a pod; an unsigned dynamic update is REFUSED, a TSIG-signed one is
#     accepted; the wildcard certificate adc-system/adc-internal-tls is Ready, issued by Let's
#     Encrypt (production) and verified in a TLS handshake from a pod; external-dns-internal
#     creates and removes an A record + ownership TXT in BIND for a throwaway HTTPRoute on Gateway
#     adc-internal; external-dns-external creates and removes a proxied CNAME to the tunnel +
#     ownership TXT in Cloudflare for a throwaway HTTPRoute on Gateway adc-edge, a request to that
#     name through Cloudflare reaches cloudflared in the cluster, and every other record of the
#     zone is the same before and after. Where the console chart's Gateways adc-internal /
#     adc-edge do not exist, throwaway stand-ins of that name are made in adc-system and
#     deleted. Throwaway names: mvp-smoke-<random>.mvp.int.shareplay.com and
#     mvp-smoke-<random>.shareplay.com. Objects in adc-system carry the label adc-net-smoke=true
#     and are always deleted at the end (KEEP=1 too), so no record stays behind.
# The Cloudflare token is read only in a subshell (~/.secrets/cloudflare). Prints no secret.
NET="$(cd "$(dirname "$0")" && pwd)"
# shellcheck source-path=SCRIPTDIR source=../lib.sh
. "$NET/../lib.sh"
set +e
NS="adc-smoke-net"
IMAGE="$(pin openTelemetryCollector.images.busybox)"
CF_SECRETS_FILE="${HOME}/.secrets/cloudflare"
CF_ZONE="shareplay.com"
fails=0
check() { if [ "$2" = "$3" ]; then echo "PASS $1"; else echo "FAIL $1 (got '$2', want '$3')"; fails=$((fails+1)); fi; }
skip() { echo "SKIP $*"; }
tmp="$(mktemp -d)"
cleanup() {
  rm -rf "$tmp"
  k -n adc-system delete httproute,gateway -l adc-net-smoke=true --ignore-not-found --wait=false >/dev/null 2>&1
  [ "${KEEP:-0}" = 1 ] || k delete namespace "$NS" --ignore-not-found --wait=true --timeout=120s >/dev/null
}
trap cleanup EXIT
# in_range <ip> <lo> <hi>: "yes" if ip is 172.18.250.<lo..hi>, else empty
in_range() { awk -F. -v lo="$2" -v hi="$3" '$1==172 && $2==18 && $3==250 && $4>=lo && $4<=hi {print "yes"}' <<<"$1"; }

# ---------------------------------------------------------------- MetalLB
ready() { k -n metallb-system get "$1" -o jsonpath='{.status.numberReady}{.status.readyReplicas}'; }
check "metallb: controller ready" "$(ready deploy/metallb-controller)" 1
check "metallb: speaker ready" "$(ready ds/metallb-speaker)" 1
check "metallb: pool adc-mvp is 172.18.250.64/26" \
  "$(k -n metallb-system get ipaddresspool adc-mvp -o jsonpath='{.spec.addresses[*]}')" 172.18.250.64/26

k delete namespace "$NS" --ignore-not-found --wait=true --timeout=120s >/dev/null
k apply -f - >/dev/null <<YAML
apiVersion: v1
kind: Namespace
metadata: {name: $NS}
---
apiVersion: v1
kind: Pod
metadata: {name: server, namespace: $NS, labels: {app: server}}
spec:
  containers:
    - name: httpd
      image: $IMAGE
      command: [sh, -c, "mkdir -p /www && echo ok > /www/index.html && exec httpd -f -p 8080 -h /www"]
      ports: [{containerPort: 8080}]
      readinessProbe: {tcpSocket: {port: 8080}, periodSeconds: 2}
---
apiVersion: v1
kind: Service
metadata: {name: lbtest, namespace: $NS}
spec:
  type: LoadBalancer
  selector: {app: server}
  ports: [{port: 80, targetPort: 8080}]
YAML
k -n "$NS" wait --for condition=Ready --timeout=180s pod/server >/dev/null
ip=""
for _ in $(seq 1 30); do
  ip="$(k -n "$NS" get svc lbtest -o jsonpath='{.status.loadBalancer.ingress[0].ip}')"; [ -n "$ip" ] && break; sleep 2
done
check "metallb: LoadBalancer Service got an address ($ip) from 172.18.250.64/26" "$(in_range "$ip" 64 127)" yes
check "metallb: address not in the dev cluster's 172.18.250.0/26" "$(in_range "$ip" 0 63)" ""
out=""
for _ in $(seq 1 15); do out="$(curl -s -m 3 "http://$ip/" 2>/dev/null)"; [ "$out" = ok ] && break; sleep 2; done
check "metallb: host reaches http://$ip/ (L2 announcement)" "$out" ok

# ---------------------------------------------------------------- cert-manager
for i in adc-selfsigned adc-private-ca letsencrypt-cloudflare letsencrypt-cloudflare-staging; do
  check "cert-manager: ClusterIssuer $i Ready" \
    "$(k get clusterissuer "$i" -o jsonpath='{.status.conditions[?(@.type=="Ready")].status}')" True
done

cert() {  # name issuer dnsName
  k apply -f - >/dev/null <<YAML
apiVersion: cert-manager.io/v1
kind: Certificate
metadata: {name: $1, namespace: $NS}
spec:
  secretName: $1
  dnsNames: [$3]
  issuerRef: {kind: ClusterIssuer, name: $2, group: cert-manager.io}
YAML
}
cert private adc-private-ca "echo.$NS.svc.cluster.local"
k -n "$NS" wait --for=condition=Ready certificate/private --timeout=90s >/dev/null
k -n cert-manager get secret adc-private-ca-root -o jsonpath='{.data.tls\.crt}' | base64 -d >"$tmp/root.pem"
k -n "$NS" get secret private -o jsonpath='{.data.tls\.crt}' | base64 -d >"$tmp/leaf.pem"
check "cert-manager: adc-private-ca certificate verifies against the root" \
  "$(openssl verify -CAfile "$tmp/root.pem" "$tmp/leaf.pem" 2>&1)" "$tmp/leaf.pem: OK"

for n in agentgateway-system adc-system adc-runtime; do
  if ! k get namespace "$n" >/dev/null 2>&1; then skip "trust: namespace $n does not exist yet (rerun net/export-ca.sh after it does)"; continue; fi
  check "trust: ConfigMap $n/adc-private-ca holds the root" \
    "$(k -n "$n" get configmap adc-private-ca -o jsonpath='{.data.ca\.crt}' 2>/dev/null)" "$(cat "$tmp/root.pem")"
done

# Cloudflare API GET, token from the secrets file in a subshell, sent as a header from a pipe.
cf_get() {
  # shellcheck source=/dev/null
  ( set -a; . "$CF_SECRETS_FILE"; set +a
    curl -sS -m 20 -H @<(printf 'Authorization: Bearer %s\n' "${CLOUDFLARE_API_TOKEN:?}") \
      "https://api.cloudflare.com/client/v4$1" )
}
# cfq PATH: cf_get, tried again (5 times, 10 s apart) while the API does not answer success=true
# (error 971, request throttling, is seen on this account); {} if it never does.
cfq() {
  local a _
  for _ in 1 2 3 4 5; do
    a="$(cf_get "$1" 2>/dev/null)"
    [ "$(jq -r '.success' <<<"$a" 2>/dev/null)" = true ] && { printf '%s' "$a"; return 0; }
    sleep 10
  done
  echo '{}'
}
if [ "${SMOKE_ACME:-1}" = 0 ]; then skip "cert-manager: Let's Encrypt staging DNS-01 (SMOKE_ACME=0)"
else
  d="mvp-smoke-$(openssl rand -hex 3).$CF_ZONE"
  cert acme letsencrypt-cloudflare-staging "$d"
  st="$(k -n "$NS" wait --for=condition=Ready certificate/acme --timeout=360s >/dev/null 2>&1 && echo Ready)"
  [ -n "$st" ] || st="$(k -n "$NS" get certificate acme -o jsonpath='{.status.conditions[?(@.type=="Ready")].message}')"
  check "cert-manager: staging certificate for $d issued by DNS-01" "$st" Ready
  iss="$(k -n "$NS" get secret acme -o jsonpath='{.data.tls\.crt}' 2>/dev/null | base64 -d | openssl x509 -noout -issuer 2>/dev/null)"
  check "cert-manager: issuer is Let's Encrypt staging ($iss)" "$(case "$iss" in *STAGING*) echo yes;; esac)" yes
  k -n "$NS" delete certificate acme --wait=true >/dev/null 2>&1
  k -n "$NS" delete secret acme --ignore-not-found >/dev/null 2>&1
  check "cert-manager: staging certificate and its Secret deleted" \
    "$(k -n "$NS" get certificate,secret -o name 2>/dev/null | grep -c '/acme$')" 0
  zid="$(cfq "/zones?name=$CF_ZONE" | jq -r '.result[0].id // empty')"
  left="unknown"
  if [ -n "$zid" ]; then
    for _ in $(seq 1 12); do
      left="$(cfq "/zones/$zid/dns_records?name=_acme-challenge.$d" | jq -r 'if .success then (.result | length) else "error" end')"
      [ "$left" = 0 ] && break; sleep 5
    done
  fi
  check "cloudflare: no _acme-challenge.$d record left" "$left" 0
fi

# ---------------------------------------------------------------- DNS (bead adc-njl.6)
INT_ZONE="mvp.int.shareplay.com"
BIND_IP="10.96.0.53"
CONSOLE_NS="adc-system"
r="$(openssl rand -hex 3)"
# poll SECONDS CMD...: true once CMD succeeds
poll() { local t="$1"; shift; local end=$((SECONDS+t)); until "$@" >/dev/null 2>&1; do [ "$SECONDS" -lt "$end" ] || return 1; sleep 3; done; }
k -n "$NS" run tools --image="$(pin bind.images.bind)" --restart=Never --command -- sleep 1800 >/dev/null 2>&1
k -n "$NS" wait --for=condition=Ready pod/tools --timeout=180s >/dev/null
t() { k -n "$NS" exec tools -- "$@"; }
# Both print "<query failed>" when kubectl exec or dig itself fails (no answer from the server
# included), so a check that expects no record never passes on a failed query.
dig_bind() { t dig +short +time=2 +tries=1 "@$BIND_IP" "$@" 2>/dev/null || echo "<query failed>"; }   # BIND directly
dig_pod() { t dig +short +time=2 +tries=1 "$@" 2>/dev/null || echo "<query failed>"; }                # the pod's resolver: CoreDNS

# -------- BIND, CoreDNS forward, TSIG
check "bind: deployment ready" "$(k -n bind get deploy bind -o jsonpath='{.status.readyReplicas}' 2>/dev/null)" 1
check "bind: SOA $INT_ZONE from $BIND_IP (from a pod)" "$(dig_bind "$INT_ZONE" SOA | awk '{print $1}')" "ns.$INT_ZONE."
fwd_soa() { [ "$(dig_pod "$INT_ZONE" SOA | awk '{print $1}')" = "ns.$INT_ZONE." ]; }
poll 90 fwd_soa
check "coredns: SOA $INT_ZONE through the forward (from a pod)" "$(dig_pod "$INT_ZONE" SOA | awk '{print $1}')" "ns.$INT_ZONE."
check "coredns: other names still resolve (kubernetes.default.svc.cluster.local)" \
  "$(dig_pod kubernetes.default.svc.cluster.local A)" "$(k -n default get svc kubernetes -o jsonpath='{.spec.clusterIP}')"
out="$(printf 'server %s\nzone %s\nupdate add unsigned-%s.%s 60 A 192.0.2.9\nsend\n' "$BIND_IP" "$INT_ZONE" "$r" "$INT_ZONE" \
  | k -n "$NS" exec -i tools -- nsupdate 2>&1)"
check "bind: unsigned update REFUSED" "$(grep -o REFUSED <<<"$out" | head -1)" REFUSED
check "bind: unsigned update left no record" "$(dig_bind "unsigned-$r.$INT_ZONE" A)" ""
# The signed update is sent from the BIND pod with the key file mounted there: the key never
# leaves the pod.
nsu() {
  printf 'server 127.0.0.1\nzone %s\n%s\nsend\n' "$INT_ZONE" "$1" \
    | k -n bind exec -i deploy/bind -c bind -- nsupdate -k /etc/bind/keys/tsig.conf >/dev/null 2>&1
}
resolves() { [ "$(dig_pod "$1" A)" = "$2" ]; }
nsu "update add tsig-$r.$INT_ZONE 60 A 192.0.2.10"
poll 60 resolves "tsig-$r.$INT_ZONE" 192.0.2.10
check "bind: TSIG-signed update accepted, record resolves from a pod through CoreDNS" "$(dig_pod "tsig-$r.$INT_ZONE" A)" 192.0.2.10
nsu "update delete tsig-$r.$INT_ZONE A"
check "bind: TSIG-signed delete removed the record" "$(dig_bind "tsig-$r.$INT_ZONE" A)" ""

# -------- wildcard certificate of the internal zone
check "certificate: $CONSOLE_NS/adc-internal-tls Ready" \
  "$(k -n "$CONSOLE_NS" get certificate adc-internal-tls -o jsonpath='{.status.conditions[?(@.type=="Ready")].status}' 2>/dev/null)" True
k -n "$CONSOLE_NS" get secret adc-internal-tls -o jsonpath='{.data.tls\.crt}' 2>/dev/null | base64 -d >"$tmp/wild.pem" 2>/dev/null
check "certificate: subject alternative name is *.$INT_ZONE" \
  "$(openssl x509 -in "$tmp/wild.pem" -noout -ext subjectAltName 2>/dev/null | tr -d ' ' | grep -o 'DNS:.*')" "DNS:*.$INT_ZONE"
iss="$(openssl x509 -in "$tmp/wild.pem" -noout -issuer 2>/dev/null)"
check "certificate: issuer is Let's Encrypt, not staging ($iss)" \
  "$(case "$iss" in *STAGING*) echo staging;; *"Let's Encrypt"*) echo yes;; esac)" yes

# -------- the side Gateways: the console chart's, or throwaway stand-ins of the same name
tid="$(k -n cloudflared get configmap tunnel-info -o jsonpath='{.data.id}' 2>/dev/null)"
# gw NAME: the Gateway is used as it is when it exists; else a stand-in is made from stdin.
gw() {
  if k -n "$CONSOLE_NS" get gateway "$1" >/dev/null 2>&1; then cat >/dev/null; echo "INFO Gateway $CONSOLE_NS/$1 exists: used as it is"
  else k apply -f - >/dev/null; echo "INFO Gateway $CONSOLE_NS/$1 does not exist: throwaway stand-in made"; fi
  k -n "$CONSOLE_NS" wait --for=condition=Programmed "gateway/$1" --timeout=180s >/dev/null 2>&1
}
gw adc-internal <<YAML
apiVersion: gateway.networking.k8s.io/v1
kind: Gateway
metadata: {name: adc-internal, namespace: $CONSOLE_NS, labels: {adc-net-smoke: "true"}}
spec:
  gatewayClassName: agentgateway
  listeners:
  - {name: http, protocol: HTTP, port: 80, allowedRoutes: {namespaces: {from: Same}}}
  - name: https
    protocol: HTTPS
    port: 443
    tls: {mode: Terminate, certificateRefs: [{name: adc-internal-tls}]}
    allowedRoutes: {namespaces: {from: Same}}
YAML
gw adc-edge <<YAML
apiVersion: gateway.networking.k8s.io/v1
kind: Gateway
metadata:
  name: adc-edge
  namespace: $CONSOLE_NS
  labels: {adc-net-smoke: "true"}
  annotations: {external-dns.kubernetes.io/target: "${tid:-missing}.cfargotunnel.com"}
spec:
  gatewayClassName: agentgateway
  listeners:
  - {name: http, protocol: HTTP, port: 80, allowedRoutes: {namespaces: {from: Same}}}
YAML
# route NAME GATEWAY HOST: a throwaway HTTPRoute without a backend
route() {
  k apply -f - >/dev/null <<YAML
apiVersion: gateway.networking.k8s.io/v1
kind: HTTPRoute
metadata: {name: $1, namespace: $CONSOLE_NS, labels: {adc-net-smoke: "true"}}
spec:
  parentRefs: [{name: $2}]
  hostnames: [$3]
  rules: [{matches: [{path: {type: PathPrefix, value: /}}]}]
YAML
}

# -------- external-dns-internal -> BIND
check "external-dns-internal: deployment ready" \
  "$(k -n external-dns get deploy external-dns-internal -o jsonpath='{.status.readyReplicas}' 2>/dev/null)" 1
gi="$(k -n "$CONSOLE_NS" get gateway adc-internal -o jsonpath='{.status.addresses[0].value}' 2>/dev/null)"
check "metallb: Gateway adc-internal has an address ($gi) from 172.18.250.64/26" "$(in_range "$gi" 64 127)" yes
h="mvp-smoke-$r.$INT_ZONE"
route "mvp-smoke-int-$r" adc-internal "$h"
in_bind() { [ "$(dig_bind "$h" A)" = "$gi" ]; }
poll 150 in_bind
check "external-dns-internal: HTTPRoute $h on adc-internal -> A record in BIND = the Gateway's address" "$(dig_bind "$h" A)" "${gi:-<no address>}"
poll 30 resolves "$h" "$gi"
check "external-dns-internal: $h resolves from a pod through CoreDNS" "$(dig_pod "$h" A)" "${gi:-<no address>}"
check "external-dns-internal: ownership TXT extdns-a-$h (owner adc-mvp-internal)" \
  "$(dig_bind "extdns-a-$h" TXT | grep -o 'external-dns/owner=[a-z-]*')" "external-dns/owner=adc-mvp-internal"
# busybox wget hands TLS to ssl_client, which verifies the chain against the image's public CA
# bundle and the name; any HTTP answer (here 404: the route has no backend) means it verified.
# On a fresh cluster the stand-in's https listener can take a while after the A record exists
# (first run of adc-njl.13's rebuild), so the handshake is retried for up to 90 s.
tls_ok() { tls="$(t wget -q -T 10 -O /dev/null "https://$h/" 2>&1 && echo 'HTTP/ 200')"; grep -q 'HTTP/' <<<"$tls"; }
tls=""; poll 90 tls_ok
check "certificate: TLS handshake with https://$h/ on adc-internal verified from a pod (public CAs)" \
  "$(grep -q 'HTTP/' <<<"$tls" && echo verified)" verified
k -n "$CONSOLE_NS" delete httproute "mvp-smoke-int-$r" >/dev/null 2>&1
int_gone() { [ -z "$(dig_bind "$h" A)" ] && [ -z "$(dig_bind "extdns-a-$h" TXT)" ]; }
poll 150 int_gone
check "external-dns-internal: route deleted -> A and TXT removed from BIND" "$(dig_bind "$h" A)$(dig_bind "extdns-a-$h" TXT)" ""

# -------- external-dns-external -> Cloudflare
check "external-dns-external: deployment ready" \
  "$(k -n external-dns get deploy external-dns-external -o jsonpath='{.status.readyReplicas}' 2>/dev/null)" 1
check "tunnel: ConfigMap cloudflared/tunnel-info has the tunnel id" "$([ -n "$tid" ] && echo yes)" yes
target="${tid:-missing}.cfargotunnel.com"
check "external-dns-external: Gateway adc-edge carries external-dns.kubernetes.io/target=<tunnel-id>.cfargotunnel.com" \
  "$(k -n "$CONSOLE_NS" get gateway adc-edge -o json 2>/dev/null | jq -r '.metadata.annotations["external-dns.kubernetes.io/target"] // empty')" "$target"
zid="$(cfq "/zones?name=$CF_ZONE" | jq -r '.result[0].id // empty')"
h="mvp-smoke-$r.$CF_ZONE"; tx="extdns-cname-$h"
# recs NAME: the records of that name as "TYPE CONTENT PROXIED" lines; "error" if the API call
# failed, so a failed call is never read as "no record".
recs() {
  cfq "/zones/${zid:-none}/dns_records?name=$1" \
    | jq -r 'if .success then (.result[] | "\(.type) \(.content) \(.proxied)") else "error" end' 2>/dev/null || echo error
}
# others: every record of the zone but this run's two, as sorted
# "TYPE NAME CONTENT PROXIED ID MODIFIED_ON" lines ("error" if the zone cannot be listed)
others() {
  { cfq "/zones/${zid:-none}/dns_records?per_page=1000" | jq -r --arg h "$h" --arg tx "$tx" \
    'if .success then (.result[] | select(.name != $h and .name != $tx) | "\(.type) \(.name) \(.content) \(.proxied) \(.id) \(.modified_on)") else "error" end' 2>/dev/null \
    || echo error; } | sort
}
others >"$tmp/zone-before"
route "mvp-smoke-ext-$r" adc-edge "$h"
cf_cname() { [ "$(recs "$h")" = "CNAME $target true" ]; }
poll 150 cf_cname
check "external-dns-external: HTTPRoute $h on adc-edge -> proxied CNAME to the tunnel in Cloudflare" "$(recs "$h")" "CNAME $target true"
check "external-dns-external: ownership TXT $tx (owner adc-mvp-external)" \
  "$(recs "$tx" | grep -o 'external-dns/owner=[a-z-]*')" "external-dns/owner=adc-mvp-external"
# The tunnel forwards only the console and Endpoint hosts to adc-edge (area tunnel); for any
# other name cloudflared itself answers 404 (its catch-all). So 404 means the request went
# through Cloudflare and the tunnel to cloudflared in the cluster; without a connected
# cloudflared Cloudflare answers 530. The name is resolved through Cloudflare's DNS-over-HTTPS
# resolver, not the host's: a host resolver that was asked before the record existed caches the
# "no such name" answer (got 000 on the ai-sandbox host, 2026-12-14).
code=""
for _ in $(seq 1 30); do code="$(curl -s -o /dev/null -m 15 -w '%{http_code}' --doh-url https://1.1.1.1/dns-query "https://$h/" 2>/dev/null)"; [ "$code" = 404 ] && break; sleep 3; done
check "tunnel: https://$h/ through Cloudflare reaches cloudflared in the cluster (its catch-all 404)" "$code" 404
k -n "$CONSOLE_NS" delete httproute "mvp-smoke-ext-$r" >/dev/null 2>&1
cf_gone() { [ -z "$(recs "$h")$(recs "$tx")" ]; }
poll 150 cf_gone
check "external-dns-external: route deleted -> CNAME and TXT removed from Cloudflare" "$(recs "$h")$(recs "$tx")" ""
others >"$tmp/zone-after"
check "cloudflare: zone $CF_ZONE listed ($(grep -c . "$tmp/zone-before") other records)" \
  "$([ -s "$tmp/zone-before" ] && ! grep -qx error "$tmp/zone-before" "$tmp/zone-after" && echo yes)" yes
check "cloudflare: every other record of $CF_ZONE unchanged: content, id, modified_on (dev cluster's included)" \
  "$(diff "$tmp/zone-before" "$tmp/zone-after" >/dev/null 2>&1 && echo same)" same
k -n "$CONSOLE_NS" delete httproute,gateway -l adc-net-smoke=true --ignore-not-found --wait=true --timeout=120s >/dev/null 2>&1
check "cleanup: no adc-net-smoke object left in $CONSOLE_NS" \
  "$({ k -n "$CONSOLE_NS" get httproute,gateway -l adc-net-smoke=true -o name 2>/dev/null || echo "<kubectl failed>"; } | grep -c .)" 0

if [ "$fails" -eq 0 ]; then echo "ALL PASS"; else echo "$fails FAILED"; exit 1; fi
