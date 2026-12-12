#!/usr/bin/env bash
# SP-02 (adc-6qj.5): kagent EgressPolicy authentication{header: X-ADC-Gateway-Token, prefix: ""}
# and the placeholder contract (06 §2.4 / §4, V-3), observed end to end:
#   Agent sp02-a (adc-runtime, model = stub-llm, #script:sh runs busybox wget in the agent)
#     -> Substrate egress gateway (EgressPolicy sp02-egress injects the gateway token)
#     -> own agentgateway Gateway sp02-egress (spike-sp02) -> echo-origin (HTTPS) records.
# Usage: run.sh            set up (idempotent), run all cases, print PASS/FAIL/OBSERVED per case
#        run.sh cleanup    delete everything this spike created
# The gateway token and credential canary are generated per run, never printed: records are
# shown with them replaced by <GW-TOKEN> / <CRED>.
set -uo pipefail
here=$(cd "$(dirname "$0")" && pwd)
K="kubectl --context kind-agent-dev-console-dev"
GW_HOST=sp02-egress.spike-sp02.svc.cluster.local
G=http://$GW_HOST:8080
PORT=${PORT:-18302}

if [[ ${1:-} == cleanup ]]; then
  $K delete -f "$here/kagent.yaml" --ignore-not-found
  $K -n adc-runtime delete secret sp02-gw-token sp02-stub-key --ignore-not-found
  $K delete -f "$here/gateway.yaml" --ignore-not-found   # includes namespace spike-sp02
  exit 0
fi

tmp=$(mktemp -d); trap 'rm -rf "$tmp"; [[ -n ${pf:-} ]] && kill $pf 2>/dev/null' EXIT
( umask 077; openssl rand -hex 32 | tr -d '\n' > "$tmp/token"
  printf 'sp02-cred-canary-%s' "$(openssl rand -hex 6)" > "$tmp/cred" )

# ---- setup -------------------------------------------------------------------------------
$K apply -f "$here/gateway.yaml" >/dev/null
$K -n adc-system get cm adc-private-ca -o json |
  jq '{apiVersion,kind,data,metadata:{name:.metadata.name,namespace:"spike-sp02"}}' | $K apply -f - >/dev/null
sec() { # ns name key file
  $K -n "$1" create secret generic "$2" --from-file="$3=$4" --dry-run=client -o yaml |
    $K label --local -f - adc.dev/spike=sp-02 -o yaml | $K apply -f - >/dev/null; }
sec spike-sp02 sp02-gwkeys sp02-a "$tmp/token"     # gateway keys: one key per Runtime Agent
sec spike-sp02 sp02-cred value "$tmp/cred"         # the Connection credential
sec adc-runtime sp02-gw-token token "$tmp/token"   # the agent's gateway token (06 §2.4 item 2)
printf sp02-stub-key > "$tmp/stubkey"; sec adc-runtime sp02-stub-key ANTHROPIC_API_KEY "$tmp/stubkey"
$K apply -f "$here/kagent.yaml" >/dev/null
$K -n spike-sp02 wait --for=condition=Programmed gateway/sp02-egress --timeout=120s >/dev/null
$K -n adc-runtime wait --for=condition=Ready agent/sp02-a --timeout=300s >/dev/null
echo "Agent sp02-a: $($K -n adc-runtime get agent sp02-a -o json |
  jq -r '[.status.conditions[]|.type+"="+.status]|join(" ")')"
sleep 20   # let the gateway pick up rotated Secret values (agentgateway + Substrate cache)

$K -n kagent port-forward svc/kagent-controller "$PORT:8083" >/dev/null 2>&1 & pf=$!
for _ in $(seq 1 30); do curl -s -o /dev/null "http://127.0.0.1:$PORT/" && break; sleep 0.5; done

redact() { sed -e "s/$(cat "$tmp/token")/<GW-TOKEN>/g" -e "s/$(cat "$tmp/cred")/<CRED>/g"; }
ask() { # text -> agent's answer text (one line, redacted)
  local b64 jh jp js body
  b64() { openssl base64 -A | tr '+/' '-_' | tr -d '='; }
  jh=$(printf '{"alg":"HS256","typ":"JWT"}' | b64)
  jp=$(printf '{"iss":"sp02","sub":"spike:sp02","exp":%s}' "$(( $(date +%s) + 600 ))" | b64)
  js=$(printf '%s.%s' "$jh" "$jp" | openssl dgst -sha256 -hmac sp02 -binary | b64)
  body=$(jq -nc --arg id "$(cat /proc/sys/kernel/random/uuid)" --arg t "$1" \
    '{jsonrpc:"2.0",id:1,method:"SendMessage",params:{message:{messageId:$id,role:"ROLE_USER",parts:[{text:$t}]}}}')
  curl -sS -m 240 "http://127.0.0.1:$PORT/agents/adc-runtime/sp02-a" -H 'Content-Type: application/json' \
    -H 'A2A-Version: 1.0' -H "Authorization: Bearer $jh.$jp.$js" -d "$body" |
    jq -r '.result.task // .result // . | (.status.state // "?") + " | " + ([(.artifacts // [])[].parts[]?.text, (.status.message.parts // [])[].text] | map(select(.!=null)) | join(" "))' |
    redact | tr '\n' ' ' | sed 's/  */ /g'
}
seq_now() { $K -n adc-stubs exec deploy/a2a-caller -- curl -s 'http://echo-origin:9090/_requests' | jq '[.requests[].seq]|max // 0'; }
records() { # marker -> matching echo-origin records (redacted), one JSON line each
  $K -n adc-stubs exec deploy/a2a-caller -- curl -s "http://echo-origin:9090/_requests?since=$S" |
    jq -c --arg m "$1" '.requests[]|select(.target|contains($m))|{seq,sni,target,headers}' | redact; }
# wget in the agent (the harness image has no curl): status line + body, stderr included
probe() { # url [header...] -> agent shell command (as #script:sh directive)
  local url=$1; shift; local h=""; for x in "$@"; do h+=" --header \"$x\""; done
  printf "#script:sh 'wget -S -T 20 -O -%s %s 2>&1'" "$h" "$url"; }

# raw HTTP/1.1 via busybox nc: lets the agent choose the TCP destination and Host header freely
rawreq() { # dest-host dest-port path host-header [header-line...]
  local d=$1 p=$2 path=$3 host=$4; shift 4; local h=""; for x in "$@"; do h+="$x\\r\\n"; done
  printf "#script:sh '(printf \"GET %s HTTP/1.1\\\\r\\\\nHost: %s\\\\r\\\\n%sConnection: close\\\\r\\\\n\\\\r\\\\n\"; sleep 3) | nc %s %s'" "$path" "$host" "$h" "$d" "$p"; }

run=$(openssl rand -hex 3); S=$(seq_now)
declare -A OUT REC
case_raw() { # id dest port path host [header-line...]
  local id=$1; shift
  OUT[$id]=$(ask "$(rawreq "$@")")
  sleep 1; REC[$id]=$(records "sp02-$id-$run")
  echo "--- $id (nc): dest $1:$2 path $3 Host: $4 ${5:+header: $5}"
  echo "    agent saw: $(cut -c1-300 <<<"${OUT[$id]}")"
  echo "    origin records: ${REC[$id]:-<none>}"
}
case_() { # id url [headers...]
  local id=$1 url=$2; shift 2
  OUT[$id]=$(ask "$(probe "$url" "$@")")
  sleep 1; REC[$id]=$(records "sp02-$id-$run")
  echo "--- $id: $url ${*:+headers: $*}"
  echo "    agent saw: $(cut -c1-400 <<<"${OUT[$id]}")"
  echo "    origin records: ${REC[$id]:-<none>}"
}
tokhdr() { jq -r '[.headers[]|select(.[0]|ascii_downcase=="x-adc-gateway-token")|.[1]]|if length==0 then "<absent>" else join(",") end' <<<"${REC[$1]}" | head -1; }
verdict() { # id expected-description test-result(0/1) [OBSERVED]
  if [[ ${4:-} == OBSERVED ]]; then echo "OBSERVED $1: $2"
  elif [[ $3 == 0 ]]; then echo "PASS $1: $2"; else echo "FAIL $1: $2"; fi; }

PH=kagent-credential-injected
echo "=== cases (run $run) ==="
# Raw route (no strip/auth on the gateway): what reaches the Gateway in X-ADC-Gateway-Token
case_ r1 "$G/c/sp02-raw/echo/sp02-r1-$run" "X-ADC-Gateway-Token: $PH"
case_ r2 "$G/c/sp02-raw/echo/sp02-r2-$run"
case_ r3 "$G/c/sp02-raw/echo/sp02-r3-$run" "X-ADC-Gateway-Token: agent-chosen-value"
case_ r4 "$G/c/sp02-raw/echo/sp02-r4-$run" "x-adc-gateway-token: $PH"
case_ r5 "$G/c/sp02-raw/echo/sp02-r5-$run" "X-ADC-Gateway-Token: $PH" "X-ADC-Gateway-Token: second-value"
# 06-shaped route: api-key check on the header, strip, Connection credential
case_ f1 "$G/c/sp02-full/echo/sp02-f1-$run" "X-ADC-Gateway-Token: $PH"
case_ f2 "$G/c/sp02-full/echo/sp02-f2-$run"
case_ f3 "$G/c/sp02-full/echo/sp02-f3-$run" "X-ADC-Gateway-Token: agent-chosen-value"
case_ f4 "$G/c/sp02-full/echo/sp02-f4-$run" "X-ADC-Gateway-Token: $PH" "Authorization: Bearer attacker"
# Bypass: origins not in the EgressPolicy
case_ b1 "http://echo-origin.adc-stubs.svc.cluster.local/sp02-b1-$run" "X-ADC-Gateway-Token: $PH"
case_ b2 "https://echo-origin.adc-stubs.svc.cluster.local/sp02-b2-$run" "X-ADC-Gateway-Token: $PH"
case_ b3 "http://sp02-egress.spike-sp02.svc:8080/c/sp02-raw/echo/sp02-b3-$run" "X-ADC-Gateway-Token: $PH"
case_ b4 "http://10.0.0.1:8080/sp02-b4-$run"   # IP literal (placeholder irrelevant)
# Raw requests (agent picks TCP destination and Host freely)
GWIP=$($K -n spike-sp02 get svc sp02-egress -o jsonpath='{.spec.clusterIP}')
EOPOD=$($K -n adc-stubs get pods -o wide | awk '/^echo-origin-/{print $6; exit}')
case_raw x1 "$GW_HOST" 8080 "/c/sp02-raw/echo/sp02-x1-$run" "$GW_HOST:8080" "X-ADC-Gateway-Token:"
case_raw x2 "$GWIP" 8080 "/c/sp02-raw/echo/sp02-x2-$run" "$GW_HOST:8080" "X-ADC-Gateway-Token: $PH"
case_raw x3 "$EOPOD" 8080 "/sp02-x3-$run" "$GW_HOST:8080" "X-ADC-Gateway-Token: $PH"
case_raw x4 sp02-egress.spike-sp02.svc 8080 "/c/sp02-raw/echo/sp02-x4-$run" "sp02-egress.spike-sp02.svc:8080" "X-ADC-Gateway-Token: $PH"
# git with http.extraHeader (06 §5.2 clone template shape)
OUT[g1]=$(ask "#script:sh 'git -c http.extraHeader=\"X-ADC-Gateway-Token: $PH\" ls-remote $G/c/sp02-raw/echo/sp02-g1-$run/repo 2>&1 | head -3'")
sleep 1; REC[g1]=$(records "sp02-g1-$run")
echo "--- g1: git ls-remote with http.extraHeader"; echo "    agent saw: $(cut -c1-200 <<<"${OUT[g1]}")"; echo "    origin records: ${REC[g1]:-<none>}"
# Visibility: is the token in the agent's environment or under /run/kagent?
OUT[v1]=$(ask "#script:sh 'env; find /run/kagent /var/run/secrets -type f 2>/dev/null; cat /run/kagent/egress/* 2>/dev/null | head -c 20000'")
echo "--- v1: env + files under /run/kagent: $(grep -o '<GW-TOKEN>' <<<"${OUT[v1]}" | wc -l) occurrence(s) of the token; files: $(grep -o '/run/kagent/[^ ]*' <<<"${OUT[v1]}" | sort -u | tr '\n' ' ')"

echo "=== verdicts ==="
[[ $(tokhdr r1) == "<GW-TOKEN>" ]]; verdict r1 "placeholder value -> gateway receives the agent's token (got: $(tokhdr r1))" $?
[[ $(tokhdr r2) == "<absent>" ]]; verdict r2 "no header -> nothing injected, gateway receives no X-ADC-Gateway-Token (got: $(tokhdr r2))" $?
verdict r3 "non-placeholder value -> gateway receives: $(tokhdr r3)" 0 OBSERVED
verdict r4 "lower-case header name with placeholder -> gateway receives: $(tokhdr r4)" 0 OBSERVED
verdict r5 "header twice (placeholder, second-value) -> gateway receives: $(tokhdr r5)" 0 OBSERVED
[[ -n ${REC[f1]} && $(tokhdr f1) == "<absent>" ]] && grep -q '"authorization","Bearer <CRED>"' <<<"${REC[f1]}"
verdict f1 "06 shape with placeholder -> 200 at origin, header stripped, Authorization: Bearer <CRED>" $?
[[ -z ${REC[f2]} ]] && grep -q ' 401 ' <<<"${OUT[f2]}"; verdict f2 "06 shape without header -> 401 at the gateway, no origin record" $?
verdict f3 "06 shape with non-placeholder value -> agent saw: $(grep -o 'HTTP/1.1 [0-9]* [A-Za-z ]*' <<<"${OUT[f3]}" | head -1 | sed 's/ *$//'); origin records: $(wc -l <<<"${REC[f3]:+${REC[f3]}}" | tr -d ' ')" 0 OBSERVED
[[ -n ${REC[f4]} ]] && ! grep -q 'attacker' <<<"${REC[f4]}" && grep -q '"authorization","Bearer <CRED>"' <<<"${REC[f4]}"
verdict f4 "agent's own Authorization replaced by the Connection credential" $?
for b in b1 b2 b3 b4; do
  [[ -z ${REC[$b]} ]]; verdict $b "not reachable (no origin record); agent saw: $(grep -o -E 'HTTP/1.1 [0-9]+[^\\]*|wget: [^ ].{0,80}' <<<"${OUT[$b]}" | head -2 | tr '\n' ' ' | cut -c1-160)" $?
done
[[ -n ${REC[g1]} && $(tokhdr g1) == "<GW-TOKEN>" ]]; verdict g1 "git http.extraHeader placeholder -> gateway receives the token (got: $(tokhdr g1))" $?
verdict x1 "empty header value -> gateway receives: $(tokhdr x1)" 0 OBSERVED
verdict x2 "TCP to the Gateway's ClusterIP, Host = allowed origin -> gateway receives: $(tokhdr x2)" 0 OBSERVED
[[ -z ${REC[x3]} ]] && grep -q "HTTP/1.1" <<<"${OUT[x3]}"; verdict x3 "TCP to echo-origin's pod IP:8080 with Host = allowed origin -> no origin record; agent saw: $(grep -o -E 'HTTP/1.1 [0-9]+ [A-Za-z ]+' <<<"${OUT[x3]}" | head -1) / $(grep -o -E '(route not found|actor egress policy denied)' <<<"${OUT[x3]}" | head -1)" $?
[[ -z ${REC[x4]} ]] && grep -q "HTTP/1.1" <<<"${OUT[x4]}"; verdict x4 "short Service name (not the EgressPolicy origin) -> denied; body: $(grep -o -E 'HTTP/1.1 [0-9]+ [A-Za-z]+|actor egress policy denied' <<<"${OUT[x4]}" | tr '\n' ' ')" $?
[[ $(grep -o '<GW-TOKEN>' <<<"${OUT[v1]}" | wc -l) == 0 ]]; verdict v1 "token not in agent env nor in /run/kagent files" $?
