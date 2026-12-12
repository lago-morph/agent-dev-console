#!/usr/bin/env bash
# SP-19 (adc-6qj.16): agentgateway v1.8.1 backend.auth query-parameter credential injection.
# Idempotent. Usage: run.sh            set up (if needed) + run all cases
#                    run.sh cleanup    delete everything this spike created (namespace spike-sp19)
# Needs: kind cluster agent-dev-console-dev with the gateway + stubs areas; jq.
set -uo pipefail
cd "$(dirname "$0")"
K="kubectl --context kind-agent-dev-console-dev"
NS=spike-sp19
GW=sp19-egress.$NS.svc.cluster.local

if [[ "${1:-}" == cleanup ]]; then
  $K delete ns $NS --ignore-not-found --wait=true
  exit 0
fi

# ---- setup -----------------------------------------------------------------------------------
$K apply -f manifests/00-base.yaml >/dev/null
$K -n adc-system get cm adc-private-ca -o json \
  | jq '{apiVersion,kind,data,metadata:{name:"sp19-private-ca",namespace:"spike-sp19"}}' \
  | $K apply -f - >/dev/null
# reset the mutable state left by a previous run (rotation, late-created Secret)
$K -n $NS delete secret sp19-absent --ignore-not-found >/dev/null
$K apply -f manifests/10-secrets.yaml -f manifests/20-routes.yaml >/dev/null
$K -n $NS patch secret sp19-rot --type merge -p '{"stringData":{"value":"sp19-rot-v1"}}' >/dev/null
$K -n $NS wait --for=condition=Programmed gateway/sp19-egress --timeout=120s >/dev/null
$K -n $NS rollout status deploy/sp19-egress --timeout=120s >/dev/null
sleep 3

P() { $K -n adc-stubs exec -i deploy/a2a-caller -- python3 -I - "$GW" "$@" < probe.py; }

pass=0; fail=0
check() { # name, json line, jq expression for the observed value, expected value
  local name=$1 line=$2 got
  got=$(jq -r "$3" <<<"$line")
  if [[ "$got" == "$4" ]]; then echo "PASS     $name: $got"; pass=$((pass+1))
  else echo "FAIL     $name: got '$got' want '$4'"; fail=$((fail+1)); fi
}
observed() { echo "OBSERVED $1: $2"; }
pstatus() { $K -n $NS get agentgatewaypolicy "$1" -o json \
  | jq -c '[.status.ancestors[]?.conditions[]? | .type+"="+.status+"/"+.reason+": "+.message]'; }

# ---- static facts ----------------------------------------------------------------------------
loc=$($K get crd agentgatewaypolicies.agentgateway.dev -o json \
  | jq -c '.spec.versions[0].schema.openAPIV3Schema.properties.spec.properties.backend.properties.auth.properties.location.properties.queryParameter')
check "CRD backend.auth.location.queryParameter" "$loc" '.properties|keys|join(",")' "name"

# ---- injection, client param, encoding --------------------------------------------------------
mapfile -t R < <(P \
  '/c/sp19/plain/v1/x' \
  '/c/sp19/plain/v1/x?q=1' \
  '/c/sp19/plain/x?api_key=CLIENT' \
  '/c/sp19/plain/x?api_key=C1&z=2&api_key=C2' \
  '/c/sp19/plain/x?API_KEY=c&api_key' \
  '/c/sp19/plain/x?api%5Fkey=enc' \
  '/c/sp19/plain/x?b=2&a=1&c=%20&d&e=a+b&f=%7E&g=%2F&h=;&i=%C3%A9&j=x=y&&k=' \
  '/c/sp19/hdr/x?b=2&a=1&c=%20&d&e=a+b&f=%7E&api_key=CLIENT' \
  '/c/sp19/nopol/x?b=2&a=1&c=%20&d&e=a+b&f=%7E&api_key=CLIENT' \
  '/c/sp19/plain/a%2Fb//c;d?x=1' \
  '/c/sp19/plain/x?q=%FF' \
  '/c/sp19/special/x' \
  '/c/sp19/preenc/x' \
  '/c/sp19/spaced/x' \
  '/c/sp19/creds/x?api_key=CLIENT&q=1' \
  '/c/sp19/missing/x?api_key=CLIENT&q=1' \
  '/c/sp19/nokey/x?api_key=CLIENT')
T='.received'
check "inject, no query"                    "${R[0]}"  $T '/v1/x?api_key=sp19-plain-token-AAA'
check "inject, appended after client query" "${R[1]}"  $T '/v1/x?q=1&api_key=sp19-plain-token-AAA'
check "client api_key overwritten"          "${R[2]}"  $T '/x?api_key=sp19-plain-token-AAA'
check "client api_key x2 -> all removed, one injected at end" "${R[3]}" $T '/x?z=2&api_key=sp19-plain-token-AAA'
check "name match case-sensitive"           "${R[4]}"  $T '/x?API_KEY=c&api_key=sp19-plain-token-AAA'
check "name match after percent-decoding"   "${R[5]}"  $T '/x?api_key=sp19-plain-token-AAA'
check "other params re-serialized (form-urlencoded)" "${R[6]}" $T \
  '/x?b=2&a=1&c=+&d=&e=a+b&f=%7E&g=%2F&h=%3B&i=%C3%A9&j=x%3Dy&k=&api_key=sp19-plain-token-AAA'
check "header location: query untouched"    "${R[7]}"  $T '/x?b=2&a=1&c=%20&d&e=a+b&f=%7E&api_key=CLIENT'
check "header location: X-Api-Key"          "${R[7]}"  '.hdrs["X-Api-Key"] // .hdrs["x-api-key"]' 'sp19-plain-token-AAA'
check "no policy: query untouched"          "${R[8]}"  $T '/x?b=2&a=1&c=%20&d&e=a+b&f=%7E&api_key=CLIENT'
check "path bytes untouched"                "${R[9]}"  $T '/a%2Fb//c;d?x=1&api_key=sp19-plain-token-AAA'
check "invalid UTF-8 in client query -> U+FFFD" "${R[10]}" $T '/x?q=%EF%BF%BD&api_key=sp19-plain-token-AAA'
check "special-char token form-encoded"     "${R[11]}" $T \
  '/x?api_key=a+b%2Bc%26d%3De%2Ff%3Fg%23h%25i%7Ej%3Bk%2Cl%3Am%40n%24o%21p%27q%28r%29s*t%22u%3Cv%3Ew%5Bx%5Dy%7Bz%7D%7C%5E%60%5C-%C3%A9'
check "pre-encoded token encoded again"     "${R[12]}" $T '/x?api_key=abc%252Fdef%2520ghi'
check "token whitespace trimmed"            "${R[13]}" $T '/x?api_key=sp19-spaced'
check "credentials[] queryParameter form"   "${R[14]}" $T '/x?q=1&api_key=sp19-cred2-token'
check "missing Secret: request forwarded"   "${R[15]}" '.status' '200'
check "missing Secret: empty value, client value removed" "${R[15]}" $T '/x?q=1&api_key='
check "missing key: empty value"            "${R[16]}" $T '/x?api_key='
observed "status sp19-missing-cred" "$(pstatus sp19-missing-cred)"
observed "status sp19-nokey-cred"   "$(pstatus sp19-nokey-cred)"
observed "status sp19-plain-cred"   "$(pstatus sp19-plain-cred)"

# ---- rotation / late Secret / Secret deleted ---------------------------------------------------
line=$(P /c/sp19/rot/x); check "rotation: v1 before" "$line" $T '/x?api_key=sp19-rot-v1'
$K -n $NS patch secret sp19-rot --type merge -p '{"stringData":{"value":"sp19-rot-v2"}}' >/dev/null
line=$(P --poll api_key=sp19-rot-v2 /c/sp19/rot/x)
check "rotation: v2 picked up without restart" "$line" '.seen' '/x?api_key=sp19-rot-v2'
observed "rotation: seconds from first poll (exec started after patch)" "$(jq -r .elapsed_s <<<"$line")"
$K -n $NS create secret generic sp19-absent --from-literal=value=sp19-late-created >/dev/null
line=$(P --poll api_key=sp19-late-created '/c/sp19/missing/x?api_key=CLIENT')
check "late-created Secret picked up" "$line" '.seen' '/x?api_key=sp19-late-created'
observed "late-created: seconds" "$(jq -r .elapsed_s <<<"$line")"
sleep 2; observed "status sp19-missing-cred after create" "$(pstatus sp19-missing-cred)"
$K -n $NS delete secret sp19-rot >/dev/null
line=$(P --poll 'api_key=' '/c/sp19/rot/x?api_key=CLIENT')
check "Secret deleted: empty value injected, request still forwarded" "$line" '.seen' '/x?api_key='
sleep 2; observed "status sp19-rot-cred after delete" "$(pstatus sp19-rot-cred)"
$K apply -f manifests/10-secrets.yaml >/dev/null   # restore

# ---- token not in the gateway access log ---------------------------------------------------------
n=$($K -n $NS logs deploy/sp19-egress --tail=2000 | grep -c 'sp19-plain-token\|sp19-rot-v\|sp19-cred2' || true)
check "injected token absent from access log" "{\"n\":$n}" '.n' '0'

echo "---- $pass PASS, $fail FAIL"
[[ $fail -eq 0 ]]
