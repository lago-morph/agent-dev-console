#!/usr/bin/env bash
# SP-36 (06 V-30): does AgentgatewayPolicy traffic.transformation.request.set ":path" (CEL string
# literal, targeted by sectionName) replace path AND query on the a2a backend, and in which order
# does it run relative to the route's URLRewrite? One policy with several targetRefs.
# Install variant R: the a2a AgentgatewayBackend points at agent-recorder (adc-stubs:8083).
# Idempotent. Prints PASS/FAIL/OBSERVED per case. KEEP=1 keeps namespace spike-sp36 afterwards.
set -uo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
K="kubectl --context kind-agent-dev-console-dev"
NS=spike-sp36
GW=http://sp36-ingress.$NS.svc:8080
EX="$K -n adc-stubs exec deploy/a2a-caller --"
REC=http://agent-recorder.adc-stubs.svc:9090/_requests
RUN=$(date +%s)-$RANDOM
fails=0
pass() { echo "PASS     $*"; }
fail() { echo "FAIL     $*"; fails=$((fails+1)); }
obs()  { echo "OBSERVED $*"; }

echo "# SP-36 run $RUN"
$K apply -f "$HERE/manifests.yaml" >/dev/null || { echo "FAIL apply"; exit 1; }
$K -n $NS wait --for=condition=Programmed gateway/sp36-ingress --timeout=180s >/dev/null || fail "gateway Programmed"
$K -n $NS rollout status deploy/sp36-ingress --timeout=180s >/dev/null || fail "gateway deployment"

# --- status of route and policies
for i in $(seq 1 30); do
  st=$($K -n $NS get httproute sp36a-inbound -o jsonpath='{range .status.parents[*].conditions[*]}{.type}={.status} {end}')
  [[ $st == *"Accepted=True"*"ResolvedRefs=True"* ]] && break; sleep 2
done
[[ $st == *"Accepted=True"*"ResolvedRefs=True"* ]] && pass "route sp36a-inbound: $st" || fail "route sp36a-inbound: $st"
for p in sp36a-inbound-rewrite sp36-polonly sp36-observe sp36-polquery; do
  for i in $(seq 1 30); do
    st=$($K -n $NS get agentgatewaypolicy $p -o jsonpath='{range .status.ancestors[*].conditions[*]}{.type}={.status}/{.message} {end}')
    [[ $st == *"Accepted=True"*"Attached=True"* ]] && break; sleep 2
  done
  [[ $st == *"Accepted=True"*"Attached=True"* ]] && pass "policy $p: $st" || fail "policy $p: $st"
done
sleep 3   # let the dataplane pick up config (xDS)

since=$($EX curl -s "$REC" | python3 -c 'import json,sys; print(max([x["seq"] for x in json.load(sys.stdin)["requests"]]+[0]))')

# send <case> <path> [method]  -> prints http status; body carries marker "sp36 <RUN> <case>"
send() {
  local c=$1 path=$2 m=${3:-SendMessage}
  local body='{"jsonrpc":"2.0","id":"'$c'","method":"'$m'","params":{"message":{"messageId":"'$RUN-$c'","role":"ROLE_USER","parts":[{"text":"sp36 '$RUN' '$c' #script:stream 3 100"}]}}}'
  $EX curl -s --path-as-is -N -o /tmp/sp36.out -w '%{http_code}' -X POST "$GW$path" \
    -H 'A2A-Version: 1.0' -H 'Content-Type: application/json' -d "$body"
}
# target of the recorded request whose body carries case <c>
recorded() {
  $EX curl -s "$REC?since=$since" | python3 -c '
import json,sys
c,run,field=sys.argv[1],sys.argv[2],sys.argv[3]
for x in json.load(sys.stdin)["requests"]:
  if ("sp36 %s %s " % (run,c)) in x.get("body",""):
    h={k.lower():v for k,v in x["headers"]}
    print(x["target"] if field=="target" else h.get(field,"<absent>")); break
else: print("<not recorded>")' "$1" "$RUN" "${2:-target}"
}
# case <c> <path> <expected upstream target> <comment>
check() {
  local c=$1 path=$2 want=$3 note=$4 code got
  code=$(send "$c" "$path"); sleep 0.3; got=$(recorded "$c")
  if [[ $code == 200 && $got == "$want" ]]; then pass "$c $note: POST $path -> recorder $got"
  else fail "$c $note: POST $path -> HTTP $code, recorder '$got' (want '$want')"; fi
}

echo "## 06 shape (URLRewrite /agents/sp36/urlrw-eN + policy :path '/agents/sp36/pol'), a2a backend"
check c01 '/e1/sp36a/x/%2F?b=2&a=1'                           /agents/sp36/urlrw-e1 "rest+query"
check c02 '/e1/sp36a'                                          /agents/sp36/urlrw-e1 "bare URL"
check c03 '/e1/sp36a/'                                         /agents/sp36/urlrw-e1 "trailing slash"
check c04 '/e1/sp36a/a%2Fb/%7Euser/x;y?q=a%20b&q=c&empty=&Z=1' /agents/sp36/urlrw-e1 "encoded rest, repeated/empty params"
check c05 '/e1/sp36a?'                                         /agents/sp36/urlrw-e1 "empty query"
check c06 '/e1/sp36a/tasks/42?x=1&y=2'                         /agents/sp36/urlrw-e1 "06 example"
echo "## one policy, several targetRefs (ep-e1, ep-e2, ep-e6)"
check c07 '/e2/sp36a/x/%2F?b=2&a=1'                           /agents/sp36/urlrw-e2 "second targetRef"
check c08 '/e6/sp36a/x/%2F?b=2&a=1'                           /agents/sp36/urlrw-e6 "third targetRef, static backend"
echo "## controls"
check c09 '/e3/sp36a/x/%2F?b=2&a=1'                           '/agents/sp36/urlrw-e3?b=2&a=1' "URLRewrite only (keeps query)"
check c10 '/e4/sp36a/x/%2F?b=2&a=1'                           /agents/sp36/pol-e4   "policy only (path+query replaced)"
echo "## order"
check c11 '/e5/sp36a/x/%2F?b=2&a=1'                           /agents/sp36/urlrw-e5 "URLRewrite + observing policy"
sp=$(recorded c11 x-sp36-seen-path); su=$(recorded c11 x-sp36-seen-uri)
[[ $sp == /e5/sp36a/x/%2F ]] && pass "c11 policy CEL request.path = '$sp' (pre-URLRewrite)" || fail "c11 policy CEL request.path = '$sp'"
obs "c11 policy CEL request.uri = '$su'"
check c12 '/e7/sp36a/x/%2F?b=2&a=1'                           '/agents/sp36/urlrw-e7?k=v' "policy :path with query, then URLRewrite keeps it"

echo "## streaming through the rewrite (a2a backend)"
code=$(send c13 '/e1/sp36a/s?z=1' SendStreamingMessage); n=$($EX grep -c '^data:' /tmp/sp36.out); got=$(recorded c13)
[[ $code == 200 && $n -ge 3 && $got == /agents/sp36/urlrw-e1 ]] && pass "c13 SendStreamingMessage: HTTP $code, $n SSE events, recorder $got" \
  || fail "c13 SendStreamingMessage: HTTP $code, $n events, recorder $got"

echo "## method match"
code=$($EX curl -s --path-as-is -o /dev/null -w '%{http_code}' "$GW/e1/sp36a/.well-known/agent-card.json?v=1")
[[ $code == 404 ]] && pass "c14 GET on POST-only rule -> $code" || fail "c14 GET -> $code"

echo "## headers a2a vs static backend (c01 vs c08)"
obs "c01 Host=$(recorded c01 host)  c08 Host=$(recorded c08 host)"

echo "## access log of the Gateway (raw target received)"
obs "$($K -n $NS logs deploy/sp36-ingress --since=5m | grep -F 'http.path=/e1/sp36a/a%2Fb' | tail -1 | grep -o 'route_rule=[^ ]*\|http.path=[^ ]*\|protocol=[^ ]*' | tr '\n' ' ')"

echo "## removing a targetRef takes effect (IT-RA-30 second call)"
$K -n $NS patch agentgatewaypolicy sp36a-inbound-rewrite --type=json \
  -p '[{"op":"remove","path":"/spec/targetRefs/1"}]' >/dev/null
t0=$(date +%s); got=""
for i in $(seq 1 30); do
  send "c15-$i" '/e2/sp36a/x?r=1' >/dev/null; sleep 0.3; got=$(recorded "c15-$i")
  [[ $got == '/agents/sp36/urlrw-e2?r=1' ]] && break; sleep 1
done
dt=$(( $(date +%s) - t0 ))
[[ $got == '/agents/sp36/urlrw-e2?r=1' ]] && pass "c15 ep-e2 untargeted -> query kept again after ${dt}s ($got)" || fail "c15 after ${dt}s: $got"
code=$(send c16 '/e1/sp36a/x?r=1'); got=$(recorded c16)
[[ $got == /agents/sp36/urlrw-e1 ]] && pass "c16 ep-e1 still rewritten ($got)" || fail "c16 ep-e1: $got"
$K apply -f "$HERE/manifests.yaml" >/dev/null   # restore 3 targetRefs

echo "## versions"
obs "$($K -n agentgateway-system get deploy -o jsonpath='{range .items[*]}{.metadata.name}={.spec.template.spec.containers[*].image} {end}') dataplane=$($K -n $NS get deploy sp36-ingress -o jsonpath='{.spec.template.spec.containers[*].image}')"

if [[ ${KEEP:-0} != 1 ]]; then $K delete ns $NS --wait=false >/dev/null && echo "# deleted namespace $NS"; fi
echo "# failures: $fails"
exit $(( fails > 0 ))
