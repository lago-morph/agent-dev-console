#!/usr/bin/env bash
# SP-A6 (owner decision A6, 2026-12-14): per-Connection hostnames instead of per-agent gateway
# tokens. Agent sa6-a (adc-runtime, model = stub-llm, #script:sh runs busybox wget/nc/git)
#   -> Substrate egress (EgressPolicy sa6-a-egress grants only http://sa6-conn-a...:8080)
#   -> Gateway sa6-egress (spike-sa6) via Service sa6-conn-a -> HTTPRoute by hostname -> echo-origin.
# Usage: run.sh            set up (idempotent), run all cases, print PASS/FAIL/OBSERVED per case
#        run.sh cleanup    delete everything this spike created
# The credential canary is generated per run and shown as <CRED> in records.
set -uo pipefail
here=$(cd "$(dirname "$0")" && pwd)
K="kubectl --context kind-agent-dev-console-dev"
A_HOST=sa6-conn-a.spike-sa6.svc.cluster.local
B_HOST=sa6-conn-b.spike-sa6.svc.cluster.local
GW_HOST=sa6-egress.spike-sa6.svc.cluster.local
A=http://$A_HOST:8080; B=http://$B_HOST:8080
PORT=${PORT:-18316}

if [[ ${1:-} == cleanup ]]; then
  $K delete -f "$here/kagent.yaml" --ignore-not-found
  $K -n adc-runtime delete secret sa6-stub-key --ignore-not-found
  $K delete -f "$here/netpol.yaml" --ignore-not-found
  $K delete -f "$here/gateway.yaml" --ignore-not-found   # includes namespace spike-sa6
  exit 0
fi

tmp=$(mktemp -d); trap 'rm -rf "$tmp"; [[ -n ${pf:-} ]] && kill $pf 2>/dev/null' EXIT
( umask 077; printf 'sa6-cred-canary-%s' "$(openssl rand -hex 6)" > "$tmp/cred" )

# ---- setup -------------------------------------------------------------------------------
$K delete -f "$here/netpol.yaml" --ignore-not-found >/dev/null 2>&1
$K apply -f "$here/gateway.yaml" >/dev/null
$K -n adc-system get cm adc-private-ca -o json |
  jq '{apiVersion,kind,data,metadata:{name:.metadata.name,namespace:"spike-sa6"}}' | $K apply -f - >/dev/null
sec() { # ns name key file
  $K -n "$1" create secret generic "$2" --from-file="$3=$4" --dry-run=client -o yaml |
    $K label --local -f - adc.dev/spike=sp-a6 -o yaml | $K apply -f - >/dev/null; }
sec spike-sa6 sa6-cred value "$tmp/cred"
printf sa6-stub-key > "$tmp/stubkey"; sec adc-runtime sa6-stub-key ANTHROPIC_API_KEY "$tmp/stubkey"
$K apply -f "$here/kagent.yaml" >/dev/null
$K -n spike-sa6 wait --for=condition=Programmed gateway/sa6-egress --timeout=120s >/dev/null
$K -n adc-runtime wait --for=condition=Ready agent/sa6-a --timeout=300s >/dev/null
echo "Agent sa6-a: $($K -n adc-runtime get agent sa6-a -o json |
  jq -r '[.status.conditions[]|.type+"="+.status]|join(" ")')"
echo "Endpoints: conn-a=$($K -n spike-sa6 get endpointslices -l kubernetes.io/service-name=sa6-conn-a -o jsonpath='{.items[*].endpoints[*].addresses}') conn-b=$($K -n spike-sa6 get endpointslices -l kubernetes.io/service-name=sa6-conn-b -o jsonpath='{.items[*].endpoints[*].addresses}')"
echo "HTTPRoutes: $($K -n spike-sa6 get httproute -o json | jq -r '[.items[]|.metadata.name+":"+([.status.parents[].conditions[]|.type+"="+.status]|join(","))]|join(" ")')"
sleep 10

$K -n kagent port-forward svc/kagent-controller "$PORT:8083" >/dev/null 2>&1 & pf=$!
for _ in $(seq 1 30); do curl -s -o /dev/null "http://127.0.0.1:$PORT/" && break; sleep 0.5; done

redact() { sed -e "s/$(cat "$tmp/cred")/<CRED>/g"; }
ask() { # text -> agent's answer text (one line, redacted)
  local jh jp js body
  b64() { openssl base64 -A | tr '+/' '-_' | tr -d '='; }
  jh=$(printf '{"alg":"HS256","typ":"JWT"}' | b64)
  jp=$(printf '{"iss":"sa6","sub":"spike:sa6","exp":%s}' "$(( $(date +%s) + 600 ))" | b64)
  js=$(printf '%s.%s' "$jh" "$jp" | openssl dgst -sha256 -hmac sa6 -binary | b64)
  body=$(jq -nc --arg id "$(cat /proc/sys/kernel/random/uuid)" --arg t "$1" \
    '{jsonrpc:"2.0",id:1,method:"SendMessage",params:{message:{messageId:$id,role:"ROLE_USER",parts:[{text:$t}]}}}')
  curl -sS -m 240 "http://127.0.0.1:$PORT/agents/adc-runtime/sa6-a" -H 'Content-Type: application/json' \
    -H 'A2A-Version: 1.0' -H "Authorization: Bearer $jh.$jp.$js" -d "$body" |
    jq -r '.result.task // .result // . | (.status.state // "?") + " | " + ([(.artifacts // [])[].parts[]?.text, (.status.message.parts // [])[].text] | map(select(.!=null)) | join(" "))' |
    redact | tr '\n' ' ' | sed 's/  */ /g'
}
seq_now() { $K -n adc-stubs exec deploy/a2a-caller -- curl -s 'http://echo-origin:9090/_requests' | jq '[.requests[].seq]|max // 0'; }
records() { # marker -> matching echo-origin records (redacted), one JSON line each
  $K -n adc-stubs exec deploy/a2a-caller -- curl -s "http://echo-origin:9090/_requests?since=$S" |
    jq -c --arg m "$1" '.requests[]|select(.target|contains($m))|{target,method,headers}' | redact; }
probe() { # url [wget-arg...] -> agent shell command (as #script:sh directive)
  local url=$1; shift; local h=""; for x in "$@"; do h+=" $x"; done
  printf "#script:sh 'wget -S -T 20 -O -%s %s 2>&1'" "$h" "$url"; }
rawreq() { # dest-host dest-port request-target host-header -> raw HTTP/1.1 via busybox nc
  printf "#script:sh '(printf \"GET %s HTTP/1.1\\\\r\\\\nHost: %s\\\\r\\\\nConnection: close\\\\r\\\\n\\\\r\\\\n\"; sleep 3) | nc %s %s'" "$3" "$4" "$1" "$2"; }

run=$(openssl rand -hex 3); S=$(seq_now)
declare -A OUT REC
show() { echo "--- $1: $2"; echo "    agent saw: $(cut -c1-300 <<<"${OUT[$1]}")"; echo "    origin records: ${REC[$1]:-<none>}"; }
case_() { local id=$1 url=$2; shift 2; OUT[$id]=$(ask "$(probe "$url" "$@")"); sleep 1; REC[$id]=$(records "sa6-$id-$run"); show $id "$url $*"; }
case_raw() { local id=$1; OUT[$id]=$(ask "$(rawreq "$2" "$3" "$4" "$5")"); sleep 1; REC[$id]=$(records "sa6-$id-$run"); show $id "nc $2:$3 '$4' Host: $5"; }
verdict() { # id text rc [OBSERVED]
  if [[ ${4:-} == OBSERVED ]]; then echo "OBSERVED $1: $2"; elif [[ $3 == 0 ]]; then echo "PASS $1: $2"; else echo "FAIL $1: $2"; fi; }
status() { grep -o -E 'HTTP/1.1 [0-9]+[A-Za-z ]*|wget: [^|]{0,80}|actor egress policy denied|route not found' <<<"${OUT[$1]}" | head -2 | tr '\n' ' ' | sed 's/ *$//'; }
hdr() { jq -r --arg h "$2" '[.headers[]|select(.[0]|ascii_downcase==$h)|.[1]]|if length==0 then "<absent>" else join(",") end' <<<"${REC[$1]}" | head -1; }

echo "=== cases (run $run) ==="
case_ a1 "$A/echo/allowed/sa6-a1-$run"
case_ a2 "$A/echo/allowed/sa6-a2-$run" '--header "Authorization: Bearer attacker"'
case_ a3 "$A/echo/allowed/sa6-a3-$run" '--post-data=x'
case_ a4 "$A/echo/other/sa6-a4-$run"
case_ d1 "$A/raw/sa6-d1-$run"
case_ b1 "$B/echo/sa6-b1-$run"
case_ b2 "http://$GW_HOST:8080/echo/allowed/sa6-b2-$run"
case_ b3 "http://$A_HOST/echo/allowed/sa6-b3-$run"
case_ b4 "https://$A_HOST:8080/echo/allowed/sa6-b4-$run"
AIP=$($K -n spike-sa6 get svc sa6-conn-a -o jsonpath='{.spec.clusterIP}')
BIP=$($K -n spike-sa6 get svc sa6-conn-b -o jsonpath='{.spec.clusterIP}')
case_raw x0 "$A_HOST" 8080 "/echo/allowed/sa6-x0-$run" "$A_HOST:8080"
case_raw x1 "$A_HOST" 8080 "/echo/sa6-x1-$run" "$B_HOST:8080"
case_raw x2 "$A_HOST" 8080 "/echo/sa6-x2-$run" "$B_HOST"
case_raw x3 "$AIP" 8080 "/echo/sa6-x3-$run" "$B_HOST:8080"
case_raw x4 "$BIP" 8080 "/echo/allowed/sa6-x4-$run" "$A_HOST:8080"
case_raw x5 "$A_HOST" 8080 "http://$B_HOST:8080/echo/sa6-x5-$run" "$A_HOST:8080"
OUT[g1]=$(ask "#script:sh 'git ls-remote $A/git/repo/sa6-g1-$run 2>&1 | head -3'")
sleep 1; REC[g1]=$(records "sa6-g1-$run"); show g1 "git ls-remote $A/git/repo/…"

echo "=== verdicts ==="
[[ -n ${REC[a1]} && $(hdr a1 authorization) == "Bearer <CRED>" ]]; rc=$?; verdict a1 "granted hostname, GET on allowed prefix -> origin reached, Authorization: $(hdr a1 authorization), host: $(hdr a1 host)" $rc
[[ -n ${REC[a2]} && $(hdr a2 authorization) == "Bearer <CRED>" ]]; rc=$?; verdict a2 "agent's own Authorization replaced by the credential (got: $(hdr a2 authorization))" $rc
[[ -z ${REC[a3]} ]] && grep -q ' 404 ' <<<"${OUT[a3]}"; rc=$?; verdict a3 "POST on GET-only rule -> 404 at gateway, no record ($(status a3))" $rc
[[ -z ${REC[a4]} ]] && grep -q ' 404 ' <<<"${OUT[a4]}"; rc=$?; verdict a4 "path outside rules -> 404 at gateway, no record ($(status a4))" $rc
verdict d1 "Host header arriving at the gateway (no hostname rewrite): $(hdr d1 host)" 0 OBSERVED
for b in b1 b2 b3 b4; do [[ -z ${REC[$b]} ]]; rc=$?; verdict $b "not reachable, no record ($(status $b))" $rc; done
[[ -n ${REC[x0]} ]]; rc=$?; verdict x0 "control: raw request to A with Host A -> reached ($(status x0))" $rc
for x in x1 x2 x3 x5; do [[ -z ${REC[$x]} ]]; rc=$?; verdict $x "Connection B via A's address / Host or target spoof -> no record ($(status $x))" $rc; done
verdict x4 "TCP to B's ClusterIP with Host A -> records: $(wc -l <<<"${REC[x4]:+${REC[x4]}}" | tr -d ' ') ($(status x4))" 0 OBSERVED
[[ -n ${REC[g1]} ]]; rc=$?; verdict g1 "git smart-HTTP GET info/refs reaches origin through the hostname route: $(jq -r .target <<<"${REC[g1]}" | head -1)" $rc

# Live grant / revoke: add B's hostname to the EgressPolicy, poll until B is reachable, remove it,
# poll until it is denied again (06 §4: EgressPolicy updates apply without an agent restart).
poll() { # id url want(reach|deny) -> seconds until the wanted state, or timeout
  local t0=$SECONDS i=0
  while (( SECONDS - t0 < 300 )); do
    i=$((i+1)); OUT[$1]=$(ask "$(probe "$2-$i")"); sleep 1; REC[$1]=$(records "sa6-$1-$run-$i")
    if [[ $3 == reach && -n ${REC[$1]} ]] || [[ $3 == deny && -z ${REC[$1]} ]]; then T=$((SECONDS - t0)); return 0; fi
    sleep 3
  done; T=timeout; return 1; }
$K -n adc-runtime patch egresspolicy sa6-a-egress --type=json \
  -p "[{\"op\":\"add\",\"path\":\"/spec/destinations/-\",\"value\":{\"origin\":\"$B\"}}]" >/dev/null
poll l1 "$B/echo/sa6-l1-$run" reach; rc=$?
verdict l1 "B granted live (no agent restart) -> reachable after ${T}s ($(status l1))" $rc
$K -n adc-runtime patch egresspolicy sa6-a-egress --type=json -p '[{"op":"remove","path":"/spec/destinations/1"}]' >/dev/null
poll l2 "$B/echo/sa6-l2-$run" deny; rc=$?
verdict l2 "B revoked live -> denied again after ${T}s ($(status l2))" $rc
echo "Worker pool pods (shared, kagent-default): $($K -n adc-runtime get pods -l ate.dev/worker-pool=kagent-default -o jsonpath="{range .items[*]}{.metadata.name} restarts={.status.containerStatuses[0].restartCount} {end}")"

# Other in-cluster workloads (no EgressPolicy, no token any more): a2a-caller (adc-stubs) calls
# Connection A's Service directly, before and after the NetworkPolicy netpol.yaml.
podcall() { $K -n adc-stubs exec deploy/a2a-caller -- curl -s -m 8 -o /dev/null -w '%{http_code}' "$A/echo/allowed/sa6-$1-$run" 2>/dev/null; }
n0=$(podcall n0); sleep 1; REC[n0]=$(records "sa6-n0-$run")
[[ -n ${REC[n0]} ]]; rc=$?; verdict n0 "without NetworkPolicy, a non-agent pod uses Connection A (HTTP $n0, Authorization at origin: $(hdr n0 authorization))" $rc
$K apply -f "$here/netpol.yaml" >/dev/null; sleep 5
n1=$(podcall n1); sleep 1; REC[n1]=$(records "sa6-n1-$run")
[[ -z ${REC[n1]} ]]; rc=$?; verdict n1 "with NetworkPolicy (only ate-system/atenet-egress), the non-agent pod is blocked (curl code ${n1:-none})" $rc
case_ n2 "$A/echo/allowed/sa6-n2-$run"
[[ -n ${REC[n2]} && $(hdr n2 authorization) == "Bearer <CRED>" ]]; rc=$?; verdict n2 "with NetworkPolicy, the agent still reaches Connection A ($(status n2))" $rc
