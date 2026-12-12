#!/usr/bin/env bash
# SP-05 (adc-6qj.7; 06 V-9, V-10, GAP-18; 09 B-04): kagent trusted-proxy identity through
# agentgateway's a2a backend. Which header / JWT claims kagent accepts, what principal it records,
# per-caller visibility of tasks and sessions, behaviour on missing / invalid JWTs and spoofed
# headers, header pass-through of the a2a backend, agent card behaviour.
#   test/spikes/sp-05/run.sh           # run, then delete everything it created
#   KEEP=1 test/spikes/sp-05/run.sh    # run and keep the objects
#   test/spikes/sp-05/run.sh cleanup   # only delete
# Objects: namespace spike-sp05 (own Gateway sp05-ingress = adc-ingress shape, routes, policies,
# backends, client Pod) and in adc-runtime: Agent sp05-a, ModelConfig sp05-stub-llm, Secret
# sp05-stub-llm-key (stub-llm only, no real LLM call). Prints PASS / FAIL / OBSERVED per case.
set -uo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
M="$HERE/manifests"
K=(kubectl --context kind-agent-dev-console-dev)
NS=spike-sp05
GW=http://sp05-ingress.spike-sp05.svc.cluster.local:8080
KD=http://kagent-controller.kagent.svc.cluster.local:8083
AG=/agents/adc-runtime/sp05-a
REC=http://agent-recorder.adc-stubs.svc.cluster.local:9090
FAILS=0

pass() { echo "PASS     $1: $2"; }
fail() { echo "FAIL     $1: $2"; FAILS=$((FAILS+1)); }
obs()  { echo "OBSERVED $1: $2"; }
check() { if [[ "$3" == "$4" ]]; then pass "$1" "$2 [$3]"; else fail "$1" "$2 [got '$3', want '$4']"; fi; }

cleanup() {
  "${K[@]}" delete -f "$M/30-agent.yaml" --ignore-not-found --wait=true >/dev/null
  "${K[@]}" delete ns "$NS" --ignore-not-found --wait=true >/dev/null
  echo "cleanup: Agent sp05-a, ModelConfig sp05-stub-llm, Secret sp05-stub-llm-key, namespace $NS deleted"
}
[[ "${1:-}" == cleanup ]] && { cleanup; exit 0; }

# ---- JWT helpers (kagent does not verify signatures; the HMAC key is a throwaway, not a secret)
b64url() { openssl base64 -A | tr '+/' '-_' | tr -d '='; }
jwt() { # jwt '<header json>' '<payload json>' [hmac|none|garbage|nonb64]
  local h p; h=$(printf '%s' "$1" | b64url); p=$(printf '%s' "$2" | b64url)
  case "${3:-hmac}" in
    hmac) printf '%s.%s.%s' "$h" "$p" "$(printf '%s.%s' "$h" "$p" | openssl dgst -sha256 -hmac sp05-throwaway -binary | b64url)";;
    none) printf '%s.%s.' "$h" "$p";;
    garbage) printf '%s.%s.%s' "$h" "$p" "$(openssl rand 32 | b64url)";;     # valid base64url, wrong bytes
    nonb64) printf '%s.%s.%s' "$h" "$p" "not*base64!";;
  esac; }
pid() { printf '%s' "trusted-proxy:$1" | b64url; printf '.'; printf '%s' "$2" | b64url; }  # kagent auth.PrincipalID
NOW=$(date +%s); EXP=$((NOW+600))
HS='{"alg":"HS256","typ":"JWT","kid":"sp05-k1"}'
ISS=adc-inbound-proxy
# the claim set the 04 §3.17 proxy would mint (sub endpoint:<e>, iss, aud, iat, exp, kid) + groups
J1=$(jwt "$HS" "{\"iss\":\"$ISS\",\"sub\":\"endpoint:e1\",\"aud\":\"kagent\",\"iat\":$NOW,\"exp\":$EXP,\"groups\":[\"sp05-g1\"],\"jti\":\"sp05-$RANDOM\"}")
J1b=$(jwt '{"alg":"HS256","typ":"JWT"}' "{\"iss\":\"$ISS\",\"sub\":\"endpoint:e1\",\"exp\":$((EXP+60))}")       # same iss+sub, other claims
J2=$(jwt "$HS" "{\"iss\":\"$ISS\",\"sub\":\"endpoint:e2\",\"aud\":\"kagent\",\"iat\":$NOW,\"exp\":$EXP}")
J1o=$(jwt "$HS" "{\"iss\":\"other-issuer\",\"sub\":\"endpoint:e1\",\"exp\":$EXP}")                        # same sub, other iss
P1=$(pid "$ISS" endpoint:e1)

# ---- request helpers: run curl in the client Pod; R_CODE / R_BODY hold the result
call() { local out; out="$("${K[@]}" -n $NS exec sp05-client -- curl -sS -m 60 -w '\n%{http_code}' "$@" 2>&1)"
  R_CODE="${out##*$'\n'}"; R_BODY="${out%$'\n'*}"; }
rpc() { # rpc <url> <method> <params-json> [curl args...]
  local url=$1 m=$2 p=$3; shift 3
  call -X POST "$url" -H 'Content-Type: application/json' -H 'A2A-Version: 1.0' "$@" \
    --data "{\"jsonrpc\":\"2.0\",\"id\":\"sp05-$RANDOM\",\"method\":\"$m\",\"params\":$p}"; }
msg() { printf '{"message":{"role":"ROLE_USER","messageId":"%s","parts":[{"text":"%s"}]%s}}' \
  "$(cat /proc/sys/kernel/random/uuid)" "$1" "${2:+,\"contextId\":\"$2\"}"; }
jbody() { jq -r "$1" <<<"$R_BODY" 2>/dev/null; }
outcome() { # "<http> <state|error code|text>"
  local s; s="$(jbody '(.result.task // .result // {}) | .status.state // empty')"
  [[ -z "$s" ]] && s="$(jbody '.error.code // empty')"
  [[ -z "$s" ]] && s="$(jbody 'if (.result.tasks? != null) then "tasks=\(.result.tasks|length)" else empty end')"
  [[ -z "$s" ]] && s="$(head -c 60 <<<"$R_BODY" | tr '\n' ' ' | sed 's/ *$//')"
  echo "$R_CODE $s"; }
gettask() { rpc "$1" GetTask "{\"id\":\"$2\"}" -H "Authorization: Bearer $3" "${@:4}"; outcome; }

echo "== versions"
"${K[@]}" -n agentgateway-system get deploy -o jsonpath='{range .items[*]}{.metadata.name}={.spec.template.spec.containers[0].image}{"\n"}{end}'
"${K[@]}" -n kagent get deploy kagent-controller -o jsonpath='kagent-controller={.spec.template.spec.containers[0].image}{"\n"}'
echo "kagent config server.auth: $("${K[@]}" -n kagent get cm kagent-controller -o jsonpath='{.data.controller\.yaml}' | awk '/^server:/{f=1;next} f&&/^[^ ]/{f=0} f' | tr -s ' \n' ' ')"

echo "== setup"
"${K[@]}" apply -f "$M/00-namespace.yaml" -f "$M/10-gateway.yaml" -f "$M/20-routes.yaml" -f "$M/30-agent.yaml" >/dev/null
"${K[@]}" -n $NS wait --for=condition=Programmed gateway/sp05-ingress --timeout=120s >/dev/null
"${K[@]}" -n $NS rollout status deploy/sp05-ingress --timeout=120s >/dev/null
"${K[@]}" -n $NS wait --for=condition=Ready pod/sp05-client --timeout=120s >/dev/null
"${K[@]}" -n adc-runtime wait --for=condition=Ready agents.api.kagent.dev/sp05-a --timeout=240s >/dev/null \
  || { echo "FAIL     setup: Agent sp05-a not Ready"; exit 1; }
for i in $(seq 30); do rpc "$GW/e1/sp05-a" GetTask '{"id":"warmup"}' -H "Authorization: Bearer $J1"; [[ "$R_CODE" == 200 ]] && break; sleep 2; done
echo "gateway sp05-ingress + route sp05-a-inbound ready (HTTP $R_CODE)"

echo "== A: accepted identity through agentgateway's a2a backend (header Authorization: Bearer <JWT>)"
rpc "$GW/e1/sp05-a" SendMessage "$(msg 'sp05 hello')" -H "Authorization: Bearer $J1"
T1="$(jbody '.result.task.id')"; C1="$(jbody '.result.task.contextId')"
check A1 "SendMessage via Gateway, JWT {iss,sub=endpoint:e1,aud,iat,exp,jti,groups} kid, HS256 (unverifiable sig)" "$(outcome)" "200 TASK_STATE_COMPLETED"
obs A1-ids "task $T1 context/session $C1"
check A2 "same JWT, GetTask directly on kagent :8083 (gateway did not alter identity)" "$(gettask "$KD$AG" "$T1" "$J1")" "200 TASK_STATE_COMPLETED"
check A3 "same iss+sub, other claims (no aud/iat/groups/kid, other exp): GetTask via Gateway" "$(gettask "$GW/e1/sp05-a" "$T1" "$J1b")" "200 TASK_STATE_COMPLETED"
check A4 "same JWT via the other Endpoint rule ep-e2 (route path is not part of the principal)" "$(gettask "$GW/e2/sp05-a" "$T1" "$J1")" "200 TASK_STATE_COMPLETED"
r="$(gettask "$KD/agents/adc-runtime/gw-smoke" "$T1" "$J1")"; obs A5 "same principal, GetTask of sp05-a's task on another Agent URL (gw-smoke, direct): $r"

echo "== P: principal kagent records"
uid=""; for i in $(seq 20); do
  uid="$("${K[@]}" -n otel exec deploy/otel-collector -c reader -- cat /data/otel/traces.jsonl 2>/dev/null | grep -F "$C1" \
    | jq -r '.resourceSpans[].scopeSpans[].spans[].attributes[]? | select(.key=="user.id") | .value.stringValue' 2>/dev/null | sort -u | head -1)"
  [[ -n "$uid" ]] && break; sleep 3; done
check P1 "OTel span attribute user.id of the task = base64url('trusted-proxy:'+iss).base64url(sub)" "$uid" "$P1"
obs P1-decoded "$(cut -d. -f1 <<<"$uid" | tr '_-' '/+' | base64 -d 2>/dev/null) | $(cut -d. -f2 <<<"$uid" | tr '_-' '/+' | { s=$(cat); while (( ${#s} % 4 )); do s+='='; done; base64 -d <<<"$s"; })"
sq() { "${K[@]}" -n kagent exec deploy/kagent-postgresql -c postgresql -- psql -U postgres -d kagent -At -c "$1" 2>/dev/null; }
check P2 "kagent DB session row $C1 contains the principal id (creator), not raw sub / groups (read-only query)" \
  "$(sq "select position(convert_to('$P1','UTF8') in data)>0, position(convert_to('endpoint:e1','UTF8') in data)>0, position(convert_to('sp05-g1','UTF8') in data)>0 from kagent.session where id='$C1'")" "t|f|f"

echo "== V: visibility per caller (principal = iss + sub)"
check V1 "GetTask by other sub (endpoint:e2)" "$(gettask "$GW/e1/sp05-a" "$T1" "$J2")" "200 -32001"
check V2 "GetTask by same sub, other iss" "$(gettask "$GW/e1/sp05-a" "$T1" "$J1o")" "200 -32001"
rpc "$GW/e1/sp05-a" ListTasks '{}' -H "Authorization: Bearer $J1"
check V3 "ListTasks endpoint:e1 contains its task" "$(jbody "[.result.tasks[].id] | index(\"$T1\") != null")" "true"
rpc "$GW/e1/sp05-a" ListTasks '{}' -H "Authorization: Bearer $J2"
check V4 "ListTasks endpoint:e2 does not contain e1's task" "$(jbody "[.result.tasks[].id] | index(\"$T1\") != null")" "false"
rpc "$GW/e1/sp05-a" SendMessage "$(msg 'sp05 hijack' "$C1")" -H "Authorization: Bearer $J2"
check V5 "SendMessage by endpoint:e2 into e1's contextId" "$(outcome)" "200 -32001"
obs V5-body "$(jbody '.error.message')"
rpc "$GW/e1/sp05-a" CancelTask "{\"id\":\"$T1\"}" -H "Authorization: Bearer $J2"
check V6 "CancelTask by endpoint:e2 on e1's task" "$(outcome)" "200 -32001"
rpc "$GW/e1/sp05-a" SendMessage "$(msg 'sp05 follow-up' "$C1")" -H "Authorization: Bearer $J1b"
check V7 "SendMessage by e1 (other claims) into its own contextId continues the session" "$(outcome) $(jbody '.result.task.contextId')" "200 TASK_STATE_COMPLETED $C1"

echo "== N: missing / invalid identity (via Gateway; direct for comparison)"
nocase() { # id desc want [curl args...]: POST GetTask via Gateway
  local id=$1 d=$2 w=$3; shift 3; rpc "$GW/e1/sp05-a" GetTask "{\"id\":\"$T1\"}" "$@"; check "$id" "$d" "$(outcome)" "$w"; }
nocase N1 "no Authorization" "401 Unauthorized"
rpc "$KD$AG" GetTask "{\"id\":\"$T1\"}"; check N1-direct "no Authorization, direct" "$(outcome)" "401 Unauthorized"
nocase N2 "Authorization: Bearer not-a-jwt" "401 Unauthorized" -H 'Authorization: Bearer not-a-jwt'
nocase N3 "expired exp" "401 Unauthorized" -H "Authorization: Bearer $(jwt "$HS" "{\"iss\":\"$ISS\",\"sub\":\"endpoint:e1\",\"exp\":$((NOW-60))}")"
nocase N4 "exp as string" "401 Unauthorized" -H "Authorization: Bearer $(jwt "$HS" "{\"iss\":\"$ISS\",\"sub\":\"endpoint:e1\",\"exp\":\"$EXP\"}")"
nocase N5 "no sub" "401 Unauthorized" -H "Authorization: Bearer $(jwt "$HS" "{\"iss\":\"$ISS\",\"exp\":$EXP,\"email\":\"x@y\"}")"
nocase N6 "sub empty string" "401 Unauthorized" -H "Authorization: Bearer $(jwt "$HS" "{\"iss\":\"$ISS\",\"sub\":\"\",\"exp\":$EXP}")"
nocase N7 "sub numeric" "401 Unauthorized" -H "Authorization: Bearer $(jwt "$HS" "{\"iss\":\"$ISS\",\"sub\":42,\"exp\":$EXP}")"
nocase N8 "scheme lower-case 'bearer '" "401 Unauthorized" -H "Authorization: bearer $J1"
nocase N9 "scheme Basic" "401 Unauthorized" -H 'Authorization: Basic c3AwNTpzcDA1'
nocase N10 "two Authorization headers (both valid e1 JWTs)" "401 Unauthorized" -H "Authorization: Bearer $J1" -H "Authorization: Bearer $J1b"
nocase N11 "iss = Substrate actor issuer https://idp.ate-system.svc (routed to actor verifier)" "401 Unauthorized" \
  -H "Authorization: Bearer $(jwt "$HS" "{\"iss\":\"https://idp.ate-system.svc\",\"sub\":\"endpoint:e1\",\"exp\":$EXP}")"
nocase N12b "signature segment not base64url (go-jwt ParseUnverified still decodes it)" "401 Unauthorized" \
  -H "Authorization: Bearer $(jwt "$HS" "{\"iss\":\"$ISS\",\"sub\":\"endpoint:e1\",\"exp\":$EXP}" nonb64)"
nocase N12 "JWT with kubernetes.io claim (SA-token shape; SA auth not enabled)" "200 TASK_STATE_COMPLETED" \
  -H "Authorization: Bearer $(jwt "$HS" "{\"iss\":\"$ISS\",\"sub\":\"endpoint:e1\",\"exp\":$EXP,\"kubernetes.io\":{\"namespace\":\"x\"}}")"
echo "-- not checked by kagent (accepted):"
nocase N13 "signature = 32 random bytes (base64url-valid, wrong)" "200 TASK_STATE_COMPLETED" -H "Authorization: Bearer $(jwt "$HS" "{\"iss\":\"$ISS\",\"sub\":\"endpoint:e1\",\"exp\":$EXP}" garbage)"
nocase N14 "alg none, empty signature" "200 TASK_STATE_COMPLETED" -H "Authorization: Bearer $(jwt '{"alg":"none","typ":"JWT"}' "{\"iss\":\"$ISS\",\"sub\":\"endpoint:e1\",\"exp\":$EXP}" none)"
nocase N15 "no exp at all" "200 TASK_STATE_COMPLETED" -H "Authorization: Bearer $(jwt "$HS" "{\"iss\":\"$ISS\",\"sub\":\"endpoint:e1\"}")"
nocase N16 "aud = someone-else" "200 TASK_STATE_COMPLETED" -H "Authorization: Bearer $(jwt "$HS" "{\"iss\":\"$ISS\",\"sub\":\"endpoint:e1\",\"aud\":\"someone-else\",\"exp\":$EXP}")"
nocase N17 "nbf one hour in the future" "200 TASK_STATE_COMPLETED" -H "Authorization: Bearer $(jwt "$HS" "{\"iss\":\"$ISS\",\"sub\":\"endpoint:e1\",\"nbf\":$((NOW+3600)),\"exp\":$EXP}")"
nocase N18 "iat one hour in the future" "200 TASK_STATE_COMPLETED" -H "Authorization: Bearer $(jwt "$HS" "{\"iss\":\"$ISS\",\"sub\":\"endpoint:e1\",\"iat\":$((NOW+3600)),\"exp\":$EXP}")"
nocase N19 "kid unknown, alg RS256 with HMAC bytes" "200 TASK_STATE_COMPLETED" -H "Authorization: Bearer $(jwt '{"alg":"RS256","typ":"JWT","kid":"nope"}' "{\"iss\":\"$ISS\",\"sub\":\"endpoint:e1\",\"exp\":$EXP}")"

echo "== S: spoofed identity headers from the caller"
nocase S1 "X-User-Id: <e1 principal id>, no Authorization" "401 Unauthorized" -H "X-User-Id: $P1"
nocase S2 "X-User-Id: <e1 principal id> + JWT of endpoint:e2" "200 -32001" -H "X-User-Id: $P1" -H "Authorization: Bearer $J2"
rpc "$KD$AG?user_id=$P1" GetTask "{\"id\":\"$T1\"}" -H "Authorization: Bearer $J2"
check S3 "direct: ?user_id=<e1 principal id> + JWT of endpoint:e2" "$(outcome)" "200 -32001"
nocase S4 "X-Share-Token: random + JWT of endpoint:e2" "403 Forbidden" -H "X-Share-Token: sp05-$RANDOM$RANDOM" -H "Authorization: Bearer $J2"
nocase S5 "X-Agent-Name / X-Forwarded-User / X-Remote-User spoof + JWT of endpoint:e2" "200 -32001" \
  -H "X-Agent-Name: adc-runtime/sp05-a" -H "X-Forwarded-User: endpoint:e1" -H "X-Remote-User: endpoint:e1" -H "Authorization: Bearer $J2"
nocase S6 "JWT with sub endpoint:e1 forged by the caller (no proxy in front) is accepted as e1" "200 TASK_STATE_COMPLETED" \
  -H "Authorization: Bearer $(jwt '{"alg":"none"}' "{\"iss\":\"$ISS\",\"sub\":\"endpoint:e1\"}" none)"

echo "== H: what the a2a backend forwards (route sp05-rec-inbound -> agent-recorder, same a2a backend type)"
MK="sp05-$(cat /proc/sys/kernel/random/uuid)"
rec_req() { "${K[@]}" -n adc-stubs exec deploy/a2a-caller -- curl -s "$REC/_requests" \
  | jq -c --arg mk "$1" '[.requests[] | select(any(.headers[]; (.[0]|ascii_downcase) == "x-sp05-marker" and .[1] == $mk))] | last'; }
hdr() { jq -r --arg n "$2" '[.headers[] | select(.[0]|ascii_downcase == ($n|ascii_downcase)) | .[1]] | join(" || ")' <<<"$1"; }
rpc "$GW/rec/sp05-a/x?user_id=spoof" SendMessage "$(msg 'sp05 rec')" -H "X-SP05-Marker: $MK" -H "Authorization: Bearer $J1" \
  -H "X-User-Id: spoof-user" -H "X-Share-Token: spoof-share" -H "X-Agent-Name: spoof/agent" -H "X-Forwarded-User: spoof-fwd" \
  -H 'traceparent: 00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-01'
R1="$(rec_req "$MK")"
check H1 "recorder got the request (target after rewrite, query dropped)" "$(jq -r .target <<<"$R1")" "/agents/sp05/rec"
check H2 "Authorization forwarded byte for byte (header names arrive lower-case)" "$(hdr "$R1" Authorization)" "Bearer $J1"
check H3 "X-User-Id / X-Share-Token / X-Agent-Name / X-Forwarded-User forwarded unchanged (agentgateway strips nothing)" \
  "$(hdr "$R1" X-User-Id)|$(hdr "$R1" X-Share-Token)|$(hdr "$R1" X-Agent-Name)|$(hdr "$R1" X-Forwarded-User)" "spoof-user|spoof-share|spoof/agent|spoof-fwd"
check H4 "traceparent trace id kept (parent span id replaced by agentgateway's span)" "$(hdr "$R1" traceparent | cut -d- -f2)" "0af7651916cd43dd8448eb211c80319c"
obs H5 "all headers at upstream: $(jq -r '[.headers[][0]] | join(",")' <<<"$R1")"
MK2="sp05-$(cat /proc/sys/kernel/random/uuid)"
rpc "$GW/rec/sp05-a" SendMessage "$(msg 'sp05 rec2')" -H "X-SP05-Marker: $MK2" -H "Authorization: Bearer $J1" -H "Authorization: Bearer $J2"
R2="$(rec_req "$MK2")"
check H6 "two Authorization headers arrive as two separate headers (kagent then answers 401, N10)" \
  "$(jq -r '[.headers[] | select(.[0]|ascii_downcase=="authorization")] | length' <<<"$R2")" "2"

echo "== C: agent card through the a2a backend (GET rule sp05-a-card; not part of the 06 design, A-39)"
CARD=/.well-known/agent-card.json
call "$GW/card/sp05-a$CARD" -H "Authorization: Bearer $J1"
check C1 "GET card via Gateway with JWT" "$R_CODE" "200"
obs C1-url "card url(s) via Gateway: $(jbody '[.supportedInterfaces[]?.url, .url] | map(select(.!=null)) | unique | join(" ")')"
call "$KD$AG$CARD" -H "Authorization: Bearer $J1"
obs C2 "card url(s) direct: HTTP $R_CODE $(jbody '[.supportedInterfaces[]?.url, .url] | map(select(.!=null)) | unique | join(" ")')"
call "$GW/card/sp05-a$CARD" -H "Authorization: Bearer $J1" -H 'Host: agents.example.test' -H 'X-Forwarded-Proto: https'
obs C3 "card via Gateway with Host agents.example.test + X-Forwarded-Proto https: HTTP $R_CODE $(jbody '[.supportedInterfaces[]?.url] | unique | join(" ")')"
call "$GW/card/sp05-a$CARD"
check C4 "GET card via Gateway without JWT (kagent 401 text/plain -> a2a backend)" "$R_CODE $(head -c 40 <<<"$R_BODY")" "503 internal error"
call "$KD$AG$CARD"
check C4-direct "GET card direct without JWT" "$R_CODE" "401"
call "$GW/card/sp05-a$CARD" -H "Authorization: Bearer $(jwt "$HS" "{\"iss\":\"$ISS\",\"sub\":\"endpoint:e1\",\"exp\":$((NOW-60))}")"
check C5 "GET card via Gateway with expired JWT" "$R_CODE" "503"
call "$GW/card/sp05-a$CARD" -H "Authorization: Bearer $J1" -H "X-Share-Token: bogus"
check C6 "GET card via Gateway, valid JWT + bogus X-Share-Token (kagent 403 text/plain)" "$R_CODE" "503"
call "$GW/e1/sp05-a$CARD" -H "Authorization: Bearer $J1"
check C7 "GET card on the 06 §6.3 POST-only rule" "$R_CODE" "404"
call -X POST "$GW/card/sp05-a" -H "Authorization: Bearer $J1" -H 'Content-Type: application/json' --data '{}'
obs C8 "POST on the GET-only card rule: HTTP $R_CODE"

echo "== L: gateway access log (identity is not logged by agentgateway)"
obs L1 "$("${K[@]}" -n $NS logs deploy/sp05-ingress --since=10m 2>/dev/null | grep -F 'route=spike-sp05/sp05-a-inbound' | tail -1 | tr -s ' ' | cut -c1-400)"

echo "== result: $FAILS FAIL"
[[ -n "${KEEP:-}" ]] || cleanup
exit $(( FAILS > 0 ))
