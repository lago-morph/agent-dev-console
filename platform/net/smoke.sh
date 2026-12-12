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
  zid="$(cf_get "/zones?name=$CF_ZONE" | jq -r '.result[0].id // empty')"
  left="unknown"
  if [ -n "$zid" ]; then
    for _ in $(seq 1 12); do
      left="$(cf_get "/zones/$zid/dns_records?name=_acme-challenge.$d" | jq -r 'if .success then (.result | length) else "error" end')"
      [ "$left" = 0 ] && break; sleep 5
    done
  fi
  check "cloudflare: no _acme-challenge.$d record left" "$left" 0
fi

if [ "$fails" -eq 0 ]; then echo "ALL PASS"; else echo "$fails FAILED"; exit 1; fi
