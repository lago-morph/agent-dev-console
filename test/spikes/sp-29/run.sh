#!/usr/bin/env bash
# SP-29 (adc-6qj.21): external-dns per side hostname on the dev cluster agent-dev-console-dev.
#   external side: external-dns-external (Cloudflare, zone shareplay.com, Gateway adc-system/adc-edge)
#   internal side: external-dns-internal (RFC 2136 -> BIND 10.96.0.53, zone int.shareplay.com,
#                  Gateway adc-system/adc-internal), resolved from a pod through CoreDNS (V-36)
# Prints PASS / FAIL / OBSERVED per case plus timings (seconds from kubectl apply/delete).
# Idempotent; removes everything it creates (routes sp29-*, Cloudflare/BIND names sp29-*), except
# the annotation external-dns.kubernetes.io/target=<tunnel-id>.cfargotunnel.com on Gateway
# adc-system/adc-edge, which it sets permanently (intended dev deployment config).
#
# SP29_FAILMODE=1 re-runs the failure case (F) even if adc-edge already carries the annotation:
# it removes the annotation for ~2 min and restores it. Without it, F runs only when the
# annotation is absent at start (the first run). Never prints a secret.
set -uo pipefail
SP29="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(cd "$SP29/../../.." && pwd)"
. "$ROOT/deploy/dev-cluster/lib.sh"
set +e +u

NS=spike-sp29
r="${SP29_RAND:-$(openssl rand -hex 3)}"
LBL="sp29-spike=true"
TA="external-dns.kubernetes.io/target"
INTERVAL_WAIT=75          # > external-dns --interval=1m: a full periodic reconcile has run
fails=0
pass() { printf 'PASS      %s\n' "$*"; }
fail() { printf 'FAIL      %s\n' "$*"; fails=$((fails+1)); }
obs()  { printf 'OBSERVED  %s\n' "$*"; }
info() { printf '          %s\n' "$*"; }
T0=$(date -u +%Y-%m-%dT%H:%M:%SZ)

# wait_for SECONDS CMD... -> prints elapsed seconds (since $ts) and returns 0 once CMD succeeds
ts=0
mark() { ts=$(date +%s.%N); }
since() { awk -v a="$ts" -v b="$(date +%s.%N)" 'BEGIN{printf "%.1f", b-a}'; }
wait_for() { local t="$1"; shift; local end=$((SECONDS+t)); until "$@" >/dev/null 2>&1; do [ $SECONDS -lt $end ] || { since; return 1; }; sleep 1; done; since; }

# ---------------------------------------------------------------- helpers
k apply -f "$SP29/namespace.yaml" >/dev/null
k -n $NS wait --for=condition=Ready pod/sp29-tools --timeout=120s >/dev/null || { echo "tools pod not ready"; exit 1; }
t() { k -n $NS exec sp29-tools -- "$@"; }
bind_a()   { t dig +short +time=2 +tries=1 @10.96.0.53 "$1" A 2>/dev/null; }
bind_txt() { t dig +short +time=2 +tries=1 @10.96.0.53 "$1" TXT 2>/dev/null; }
pod_a()    { t dig +short +time=2 +tries=1 "$1" A 2>/dev/null; }     # through CoreDNS
pod_rcode() { t dig +time=2 +tries=1 "$1" A 2>/dev/null | sed -n 's/.*status: \([A-Z]*\),.*/\1/p'; }
int_has()  { bind_a "$1" | grep -qx "$2"; }
int_gone() { [ -z "$(bind_a "$1")" ] && [ -z "$(bind_txt "extdns-a-$1")" ]; }
pod_has()  { pod_a "$1" | grep -qx "$2"; }
pod_nx()   { [ "$(pod_rcode "$1")" = NXDOMAIN ]; }

zid="$(cf GET "/zones?name=${CF_ZONE}" | jq -r '.result[0].id // empty')"
tid="$(cf GET "/accounts/@ACCOUNT@/cfd_tunnel?is_deleted=false&name=${TUNNEL_NAME}" | jq -r '[.result[] | select(.name=="'"$TUNNEL_NAME"'")][0].id // empty')"
[ -n "$zid" ] && [ -n "$tid" ] || { echo "zone or tunnel not found"; exit 1; }
TUN="${tid}.cfargotunnel.com"
# Cloudflare records of NAME as "TYPE CONTENT proxied=.. ttl=.." (TXT content only for our names)
recs() { cf GET "/zones/${zid}/dns_records?name=$1" | jq -r '.result[] | "\(.type) \(.content) proxied=\(.proxied) ttl=\(.ttl)"'; }
cf_cname() { recs "$1" | grep -q "^CNAME $2 "; }
cf_gone()  { [ -z "$(recs "$1")" ] && [ -z "$(recs "extdns-cname-$1")" ] && [ -z "$(recs "extdns-a-$1")" ]; }
cf_count() { recs "$1" | grep -c .; }
cf_sp29()  { cf GET "/zones/${zid}/dns_records?per_page=500" | jq -r '.result[] | select(.name | test("(^|-)sp29-")) | "\(.type) \(.name)"'; }
cf_del_name() {  # delete every record with exactly this name (only ever called with sp29 names)
  case "$1" in *sp29-*) ;; *) return 1;; esac
  for id in $(cf GET "/zones/${zid}/dns_records?name=$1" | jq -r '.result[].id'); do cf DELETE "/zones/${zid}/dns_records/$id" | jq -r '.success' >/dev/null; done
}
edlog() { k -n external-dns logs "deploy/external-dns-$1" --since-time="$T0" 2>/dev/null; }
metric() { local ip; ip="$(k -n external-dns get pod -l "app.kubernetes.io/instance=external-dns-$1" -o jsonpath='{.items[0].status.podIP}')"; t wget -qO- "http://$ip:7979/metrics" 2>/dev/null | grep -E "^external_dns_($2)" ; }

route() {  # ns name gateway path host [annotations-json]
  local ann="${6-}"; [ -n "$ann" ] || ann='{}'
  jq -n --arg ns "$1" --arg n "$2" --arg g "$3" --arg p "$4" --arg h "$5" --argjson a "$ann" '{apiVersion: "gateway.networking.k8s.io/v1", kind: "HTTPRoute",
    metadata: {name: $n, namespace: $ns, labels: {"sp29-spike": "true"}, annotations: $a},
    spec: {parentRefs: [{name: $g, namespace: "adc-system", sectionName: "https"}], hostnames: [$h],
      rules: [{name: "endpoint", matches: [{path: {type: "PathPrefix", value: $p}}],
               backendRefs: [{name: "adc-ingress", port: 8080}]}]}}' | k apply -f - >/dev/null
}
del_route() { k -n "${2:-adc-system}" delete httproute "$1" --ignore-not-found >/dev/null; }
txt_resource() { recs "extdns-cname-$1" | grep -o 'external-dns/resource=[^" ]*' | head -1; }

cleanup() {
  k -n adc-system delete httproute -l "$LBL" --ignore-not-found >/dev/null 2>&1
  k -n $NS delete httproute -l "$LBL" --ignore-not-found >/dev/null 2>&1
  k delete -f "$SP29/events-probe.yaml" --ignore-not-found >/dev/null 2>&1
  [ -z "${restore_ta-}" ] || k -n adc-system annotate gateway adc-edge --overwrite "$TA=$TUN" >/dev/null 2>&1
}
trap cleanup EXIT

echo "SP-29 run r=$r  start=$T0"
echo "images: $(k -n external-dns get deploy -o jsonpath='{range .items[*]}{.metadata.name}={.spec.template.spec.containers[0].image} {end}')"
echo "        bind=$(k -n bind get deploy bind -o jsonpath='{.spec.template.spec.containers[0].image}' | cut -c1-40)…"

GI="$(k -n adc-system get gateway adc-internal -o jsonpath='{.status.addresses[0].value}')"
info "adc-internal status address: $GI; tunnel target: <tunnel-id>.cfargotunnel.com"
cur_ta="$(k -n adc-system get gateway adc-edge -o json | jq -r --arg a "$TA" '.metadata.annotations[$a] // empty')"

# ================================================================ F: failure mode (IT-FI-28)
# Without the target annotation on adc-edge external-dns-external plans a proxied A record to the
# Gateway's MetalLB address; Cloudflare refuses it. What is left behind?
if [ -z "$cur_ta" ] || [ "${SP29_FAILMODE:-0}" = 1 ]; then
  if [ -n "$cur_ta" ]; then k -n adc-system annotate gateway adc-edge "$TA-" >/dev/null; restore_ta=1; fi
  hF="sp29-${r}f.shareplay.com"
  mark; route adc-system "sp29-fail-$r" adc-edge / "$hF"
  el=$(wait_for 120 sh -c "kubectl --context $CTX -n external-dns logs deploy/external-dns-external --since-time=$T0 | grep -q 'record=$hF '")
  sleep 3
  obs "F1 route $hF on adc-edge without target annotation: first CREATE attempt after ${el}s; log: $(edlog external | grep "$hF" | grep -o 'Target [0-9.]* is not allowed for a proxied record' | head -1)"
  obs "F1 Cloudflare after the failed create: [$(recs "$hF" | tr '\n' ';')] TXT extdns-a-$hF: [$(recs "extdns-a-$hF" | cut -d' ' -f1,3- | tr '\n' ';')]"
  obs "F1 metric: $(metric external controller_consecutive_soft_errors)"
  [ -n "$(recs "extdns-a-$hF")" ] && obs "F1 orphan-candidate ownership TXT extdns-a-$hF WAS written although its A record was refused (reproduced)" \
    || obs "F1 no ownership TXT written for the refused A record"
  # F2: fix the config while the route exists
  mark; k -n adc-system annotate gateway adc-edge --overwrite "$TA=$TUN" >/dev/null; unset restore_ta
  el=$(wait_for 180 cf_cname "$hF" "$TUN") && pass "F2 annotation set on adc-edge -> CNAME $hF created after ${el}s (recovers without touching the route)" \
    || fail "F2 CNAME for $hF not created within 180s"
  obs "F2 records now: [$(recs "$hF" | sed "s/$tid/<tunnel-id>/" | tr '\n' ';')] extdns-a TXT: [$(recs "extdns-a-$hF" | cut -d' ' -f1 | tr '\n' ' ')] extdns-cname TXT: [$(recs "extdns-cname-$hF" | cut -d' ' -f1 | tr '\n' ' ')]"
  mark; del_route "sp29-fail-$r"
  gone() { [ -z "$(recs "$hF")" ] && [ -z "$(recs "extdns-cname-$hF")" ]; }
  el=$(wait_for 120 gone) && obs "F3 route deleted -> CNAME + extdns-cname TXT removed after ${el}s" || fail "F3 CNAME/TXT for $hF not removed"
  sleep $INTERVAL_WAIT
  left="$(recs "extdns-a-$hF" | cut -d' ' -f1)"
  if [ -n "$left" ]; then obs "F3 ORPHAN: TXT extdns-a-$hF still present ${INTERVAL_WAIT}s after the route was deleted (external-dns never removes it) -> deleted by hand"; cf_del_name "extdns-a-$hF"
  else obs "F3 no orphan TXT extdns-a-$hF left"; fi
  cur_ta="$TUN"
fi
if [ "$cur_ta" != "$TUN" ]; then
  k -n adc-system annotate gateway adc-edge --overwrite "$TA=$TUN" >/dev/null
  obs "Gateway adc-system/adc-edge annotation $TA set to <tunnel-id>.cfargotunnel.com (permanent)"
else pass "Gateway adc-system/adc-edge carries $TA=<tunnel-id>.cfargotunnel.com"; fi

# ================================================================ M: one record per side hostname
side_case() {  # side gateway host
  local side="$1" gw="$2" h="$3" el
  # M1 first route
  mark; route adc-system "sp29-ep-a-$side-$r" "$gw" /a "$h"
  if [ "$side" = ext ]; then
    el=$(wait_for 180 cf_cname "$h" "$TUN") && pass "M1-$side route sp29-ep-a -> CNAME $h -> <tunnel-id>.cfargotunnel.com after ${el}s" || fail "M1-$side no CNAME for $h"
    info "record: $(recs "$h" | sed "s/$tid/<tunnel-id>/")"
    info "txt:    extdns-cname-$h $(txt_resource "$h"), owner: $(recs "extdns-cname-$h" | grep -o 'owner=[a-z-]*')"
    el=$(wait_for 120 sh -c "kubectl --context $CTX -n $NS exec sp29-tools -- dig +short @1.1.1.1 $h A | grep -q ." ) \
      && obs "M1-$side public resolution of $h via 1.1.1.1 (Cloudflare anycast A) after ${el}s" || obs "M1-$side $h not resolvable via 1.1.1.1 within 120s"
  else
    el=$(wait_for 180 int_has "$h" "$GI") && pass "M1-$side route sp29-ep-a -> A $h $GI in BIND after ${el}s" || fail "M1-$side no A for $h in BIND"
    el=$(wait_for 60 pod_has "$h" "$GI") && pass "M1-$side $h resolves from a pod in $NS through CoreDNS after ${el}s (V-36)" || fail "M1-$side $h not resolvable from pod"
    info "txt: $(bind_txt "extdns-a-$h")"
  fi
  # M2 second route, same hostname, other path (second Endpoint on the same side)
  mark; route adc-system "sp29-ep-b-$side-$r" "$gw" /b "$h"; sleep 20
  if [ "$side" = ext ]; then
    n=$(cf_count "$h"); nt=$(cf_count "extdns-cname-$h")
    [ "$n" = 1 ] && [ "$nt" = 1 ] && pass "M2-$side two routes, one hostname -> exactly 1 CNAME + 1 TXT ($(txt_resource "$h"))" || fail "M2-$side records=$n txt=$nt"
  else
    n=$(bind_a "$h" | grep -c .); nt=$(bind_txt "extdns-a-$h" | grep -c .)
    [ "$n" = 1 ] && [ "$nt" = 1 ] && pass "M2-$side two routes, one hostname -> exactly 1 A + 1 TXT" || fail "M2-$side A=$n txt=$nt"
  fi
  # M3 delete the first route (the one the TXT names); the record must stay
  del_route "sp29-ep-a-$side-$r"; sleep $INTERVAL_WAIT
  if [ "$side" = ext ]; then
    cf_cname "$h" "$TUN" && pass "M3-$side first route deleted, ${INTERVAL_WAIT}s later CNAME still present" || fail "M3-$side CNAME gone with a route left"
    obs "M3-$side ownership TXT now: $(txt_resource "$h")"
  else
    int_has "$h" "$GI" && pass "M3-$side first route deleted, ${INTERVAL_WAIT}s later A still present" || fail "M3-$side A gone with a route left"
    obs "M3-$side ownership TXT now: $(bind_txt "extdns-a-$h" | grep -o 'external-dns/resource=[^" ]*')"
  fi
  # M4 delete the last route
  mark; del_route "sp29-ep-b-$side-$r"
  if [ "$side" = ext ]; then
    el=$(wait_for 180 cf_gone "$h") && pass "M4-$side last route deleted -> CNAME + TXT removed after ${el}s" || fail "M4-$side records left for $h"
  else
    el=$(wait_for 180 int_gone "$h") && pass "M4-$side last route deleted -> A + TXT removed from BIND after ${el}s" || fail "M4-$side records left for $h"
    el=$(wait_for 120 pod_nx "$h") && pass "M4-$side NXDOMAIN from a pod through CoreDNS after ${el}s (since route deletion)" || fail "M4-$side still resolvable from pod"
  fi
}
side_case int adc-internal "sp29-$r.int.shareplay.com"
side_case ext adc-edge "sp29-$r.shareplay.com"

# ================================================================ A: annotations on the route (external)
hA="sp29-${r}a.shareplay.com"
mark; route adc-system "sp29-ann-$r" adc-edge / "$hA" \
  '{"external-dns.kubernetes.io/target":"example.com","external-dns.kubernetes.io/ttl":"300","external-dns.kubernetes.io/cloudflare-proxied":"false"}'
have() { [ -n "$(recs "$hA")" ]; }
el=$(wait_for 180 have)
obs "A1 route with annotations target=example.com, ttl=300, cloudflare-proxied=false -> after ${el}s: $(recs "$hA" | sed "s/$tid/<tunnel-id>/")"
mark; del_route "sp29-ann-$r"
el=$(wait_for 180 cf_gone "$hA") && pass "A1 route deleted -> records removed after ${el}s" || fail "A1 records left for $hA"

# ================================================================ H: hostname change (internal)
h1="sp29-${r}h1.int.shareplay.com"; h2="sp29-${r}h2.int.shareplay.com"
route adc-system "sp29-mv-$r" adc-internal / "$h1"
wait_for 180 int_has "$h1" "$GI" >/dev/null || fail "H1 $h1 not created"
mark; route adc-system "sp29-mv-$r" adc-internal / "$h2"
el=$(wait_for 180 int_has "$h2" "$GI") && el1=$(wait_for 180 int_gone "$h1") \
  && pass "H1 route hostname changed $h1 -> $h2: new A after ${el}s, old A+TXT removed by ${el1}s" || fail "H1 hostname change not reflected"
del_route "sp29-mv-$r"; wait_for 180 int_gone "$h2" >/dev/null || fail "H1 $h2 left"

# ================================================================ X: routes external-dns must ignore
hX="sp29-${r}x.int.shareplay.com"     # route in the spike namespace -> listener allows Same only
hC="sp29-${r}c.shareplay.com"         # external-zone hostname on the internal Gateway
route $NS "sp29-xns-$r" adc-internal / "$hX"
route adc-system "sp29-cross-$r" adc-internal / "$hC"
sleep $INTERVAL_WAIT
acc="$(k -n $NS get httproute "sp29-xns-$r" -o json | jq -r '[.status.parents[]?.conditions[]? | select(.type=="Accepted") | "\(.status)/\(.reason)"] | join(",")')"
[ -z "$(bind_a "$hX")" ] && pass "X1 route in $NS -> adc-system/adc-internal (Accepted=${acc:-none}) -> no record" || fail "X1 record created for not-accepted route"
[ -z "$(bind_a "$hC")" ] && [ -z "$(recs "$hC")" ] && pass "X2 shareplay.com hostname on adc-internal -> no record in BIND nor Cloudflare (sides isolated)" || fail "X2 cross-side record"
del_route "sp29-xns-$r" $NS; del_route "sp29-cross-$r"

# ================================================================ U: hostname already taken by an unowned record (external)
hU="sp29-${r}u.shareplay.com"
cf POST "/zones/${zid}/dns_records" "$(jq -nc --arg n "$hU" '{type:"A",name:$n,content:"192.0.2.1",proxied:false,ttl:60,comment:"sp29 unowned fixture"}')" | jq -r '.success' | grep -q true \
  || fail "U1 could not create unowned fixture"
route adc-system "sp29-unowned-$r" adc-edge / "$hU"
sleep $INTERVAL_WAIT
obs "U1 route on a hostname held by an unowned A record, ${INTERVAL_WAIT}s later: [$(recs "$hU" | tr '\n' ';')] TXT: [$(recs "extdns-cname-$hU" | cut -d' ' -f1)] log: $(edlog external | grep "$hU" | tail -1 | cut -c1-220)"
del_route "sp29-unowned-$r"; sleep 30
recs "$hU" | grep -q '^A 192.0.2.1 ' && pass "U1 unowned record untouched after the route is deleted" || fail "U1 unowned record changed/removed"
cf_del_name "$hU"; cf_del_name "extdns-cname-$hU"

# ================================================================ S: what a console could observe
obs "S1 HTTPRoute status: only the Gateway controller writes .status.parents; external-dns writes nothing to routes"
sh_ev="$(k get events.events.k8s.io -A -o json | jq '[.items[] | select((.reportingController//"")=="external-dns" and ((.note//"") | test("owner:adc-dev-")))] | length')"
obs "S2 Kubernetes events from the shared instances (owner adc-dev-*): $sh_ev (they run without --events-emit; --events is only the event-triggered sync)"
obs "S3 metrics external (aggregate only): $(metric external 'controller_consecutive_soft_errors|registry_errors_total|source_endpoints_total' | tr '\n' ' ')"
obs "S3 metrics internal (aggregate only): $(metric internal 'controller_consecutive_soft_errors|registry_errors_total|source_endpoints_total' | tr '\n' ' ')"

# ================================================================ E: --events-emit (own throwaway instances, events-probe.yaml)
# sp29-edns-ok: inmemory provider -> RecordReady/RecordDeleted; sp29-edns-err: rfc2136 to a closed
# port -> RecordError. Both only see routes labelled sp29-spike=true on adc-internal.
k apply -f "$SP29/events-probe.yaml" >/dev/null
k -n $NS rollout status deploy/sp29-edns-ok --timeout=120s >/dev/null && k -n $NS rollout status deploy/sp29-edns-err --timeout=120s >/dev/null
sleep 10
hE="sp29-${r}e.int.shareplay.com"
ev() { k get events.events.k8s.io -n adc-system -o json | jq -r --arg n "$1" '.items[] | select(.reportingController=="external-dns" and .regarding.name==$n) | "\(.reason) type=\(.type) action=\(.action) note=\(.note)"' | sort | uniq -c; }
has_ev() { ev "$1" | grep -q "$2"; }
mark; route adc-system "sp29-ev-a-$r" adc-internal /a "$hE"
el=$(wait_for 120 has_ev "sp29-ev-a-$r" "RecordReady.*owner:sp29-probe,") && pass "E1 RecordReady event on HTTPRoute sp29-ev-a after ${el}s" || fail "E1 no RecordReady event"
el=$(wait_for 120 has_ev "sp29-ev-a-$r" "RecordError") && pass "E1 RecordError event (provider unreachable) on the same route after ${el}s" || fail "E1 no RecordError event"
route adc-system "sp29-ev-b-$r" adc-internal /b "$hE"; sleep 20
mark; del_route "sp29-ev-a-$r"; sleep 20
mark; del_route "sp29-ev-b-$r"
el=$(wait_for 120 sh -c "kubectl --context $CTX get events.events.k8s.io -n adc-system -o json | jq -e '[.items[] | select(.reason==\"RecordDeleted\" and (.note|contains(\"$hE\")))] | length > 0'") \
  && obs "E2 RecordDeleted after the last route was deleted (${el}s)" || fail "E2 no RecordDeleted"
for n in "sp29-ev-a-$r" "sp29-ev-b-$r"; do ev "$n" | while read -r l; do info "events on $n: $l"; done; done
k delete -f "$SP29/events-probe.yaml" --ignore-not-found >/dev/null

# ================================================================ cleanup verification
cleanup; sleep 30
left_cf="$(cf_sp29 | tr '\n' ';')"
[ -z "$left_cf" ] && pass "Z1 Cloudflare zone holds no sp29 record or TXT" || fail "Z1 left in Cloudflare: $left_cf"
left_bind=0
for h in "sp29-$r" "sp29-${r}h1" "sp29-${r}h2" "sp29-${r}x" "sp29-${r}e"; do [ -z "$(bind_a "$h.int.shareplay.com")$(bind_txt "extdns-a-$h.int.shareplay.com")" ] || left_bind="$left_bind $h"; done
[ "$left_bind" = 0 ] && pass "Z2 BIND holds none of this run's sp29 names" || fail "Z2 left in BIND: $left_bind"
[ -n "$(recs "$VAULT_HOST")" ] && [ -n "$(recs dev-console.shareplay.com)" ] && pass "Z3 vault.shareplay.com and dev-console.shareplay.com untouched" || fail "Z3 unowned records missing"
echo; [ "$fails" = 0 ] && echo "sp-29: no FAIL" || echo "sp-29: $fails FAIL"
