#!/usr/bin/env bash
# SP-32 (bead adc-6qj.24): kagent SendMessage returnImmediately / plain / streaming behaviour,
# and what a webhook sender receives when it talks to kagent's A2A endpoint.
#
#   test/spikes/sp-32/run.sh          # apply manifests, run all cases, keep objects
#   SKIP_LLM=1 test/spikes/sp-32/run.sh   # without the 3 real Anthropic calls (sp32-real)
#   test/spikes/sp-32/run.sh down     # delete everything SP-32 created
#
# Talks to kagent directly (kagent-controller.kagent.svc:8083, trusted-proxy Bearer JWT, sub
# endpoint:sp32) from pod spike-sp32/sp32-caller (stub images a2a-caller + hook-sender).
# Raw JSON lines of every call go to test/spikes/sp-32/out/<case>.jsonl (auth headers hashed).
# Prints PASS / FAIL / OBSERVED per case; exit code = number of FAILs.
set -uo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
K=(kubectl --context kind-agent-dev-console-dev)
NS=spike-sp32
KAGENT=http://kagent-controller.kagent.svc:8083
STUB=$KAGENT/agents/adc-runtime/sp32-stub
REAL=$KAGENT/agents/adc-runtime/sp32-real
OUT="$here/out"
fails=0
pass() { echo "PASS     $*"; }
fail() { echo "FAIL     $*"; fails=$((fails + 1)); }
obs()  { echo "OBSERVED $*"; }

if [ "${1:-}" = down ]; then
  "${K[@]}" delete -f "$here/manifests/20-agent-real.yaml" -f "$here/manifests/10-agent-stub.yaml" --ignore-not-found --wait=true
  "${K[@]}" delete -f "$here/manifests/00-spike-ns.yaml" --ignore-not-found --wait=true
  exit 0
fi

# --- setup -------------------------------------------------------------------------------
"${K[@]}" apply -f "$here/manifests/00-spike-ns.yaml" -f "$here/manifests/10-agent-stub.yaml" >/dev/null
[ "${SKIP_LLM:-}" = 1 ] || "${K[@]}" apply -f "$here/manifests/20-agent-real.yaml" >/dev/null
"${K[@]}" -n $NS rollout status deploy/sp32-caller --timeout=120s >/dev/null || { echo "FAIL     sp32-caller not ready"; exit 1; }
"${K[@]}" -n adc-runtime wait --for=condition=Ready agents.api.kagent.dev/sp32-stub --timeout=180s >/dev/null || { echo "FAIL     Agent sp32-stub not Ready"; exit 1; }
[ "${SKIP_LLM:-}" = 1 ] || "${K[@]}" -n adc-runtime wait --for=condition=Ready agents.api.kagent.dev/sp32-real --timeout=180s >/dev/null || { echo "FAIL     Agent sp32-real not Ready"; exit 1; }
mkdir -p "$OUT"

# trusted-proxy JWT: kagent does not verify the signature; principal = sub (not a secret).
b64url() { openssl base64 -A | tr '+/' '-_' | tr -d '='; }
jh=$(printf '{"alg":"HS256","typ":"JWT"}' | b64url)
jp=$(printf '{"iss":"sp32","sub":"endpoint:sp32","exp":%s}' "$(( $(date +%s) + 3600 ))" | b64url)
JWT="$jh.$jp.$(printf '%s.%s' "$jh" "$jp" | openssl dgst -sha256 -hmac sp32 -binary | b64url)"
# webhook signing secret for hook-sender: random per run, kagent never checks it (not a secret).
WHSEC="whsec_$(openssl rand -base64 24)"

# caller <case> <a2a-caller args...>  -> out/<case>.jsonl
# URL = $U (default: the stub agent)
caller() { local c=$1; shift
  "${K[@]}" -n $NS exec deploy/sp32-caller -c a2a-caller -- env T="$JWT" a2a-caller --bearer-env T --timeout 150 "$@" "${U:-$STUB}" >"$OUT/$c.jsonl" 2>&1; }
# hook <case> <hook-sender args...>  -> out/<case>.jsonl
hook() { local c=$1; shift
  "${K[@]}" -n $NS exec deploy/sp32-caller -c hook-sender -- env HOOK_SECRET="$WHSEC" hook-sender "$@" >"$OUT/$c.jsonl" 2>&1; }
end_of()  { jq -c 'select(.event=="end")' "$OUT/$1.jsonl"; }
resp_ms() { jq -r 'select(.event=="response") | .t_ms' "$OUT/$1.jsonl"; }
# state / task id / text of a SendMessage result (result.task) or GetTask result (result)
st_of()   { end_of "$1" | jq -r '.json.result | (.task // .) | .status.state // "none"'; }
id_of()   { end_of "$1" | jq -r '.json.result | (.task // .) | .id // ""'; }
text_of() { end_of "$1" | jq -r '.json.result | (.task // .) | [(.artifacts // [])[].parts[]?.text, (.status.message.parts // [])[]?.text] | map(select(. != null)) | join(" ")'; }
lt() { awk -v a="$1" -v b="$2" 'BEGIN{exit !(a+0 < b+0)}'; }
uuid() { cat /proc/sys/kernel/random/uuid; }
now_ms() { date +%s%3N; }

# poll GetTask until a quiescent state; prints "<state> <ms since start>"
poll_task() { local c=$1 id=$2 url=$3 t0=$4 st
  for i in $(seq 1 120); do
    U=$url caller "$c" -m GetTask --task-id "$id"
    st=$(st_of "$c")
    case "$st" in TASK_STATE_COMPLETED|TASK_STATE_FAILED|TASK_STATE_CANCELED|TASK_STATE_REJECTED|TASK_STATE_INPUT_REQUIRED)
      echo "$st $(( $(now_ms) - t0 ))"; return 0;; esac
    sleep 0.5
  done
  echo "$st timeout"
}

# warm-up (first call after Agent creation starts the actor image; not measured)
caller warmup -t '#script:answer warm'

# --- C1 plain SendMessage returns the final result ---------------------------------------
caller c1-send -t '#script:delay 6'
ms=$(resp_ms c1-send); st=$(st_of c1-send); tx=$(text_of c1-send)
if [ "$st" = TASK_STATE_COMPLETED ] && [ "$tx" = "delayed 6s" ] && ! lt "$ms" 6000; then
  pass "C1 plain SendMessage (stub delay 6 s) blocks: HTTP $(end_of c1-send | jq -r .status) after ${ms} ms, result.task $st, text '$tx'"
else fail "C1 plain SendMessage: ${ms} ms, state $st, text '$tx'"; fi

# --- C2 SendMessage + configuration.returnImmediately: true ------------------------------
t0=$(now_ms)
caller c2-send-async --return-immediately -t '#script:delay 6'
ms=$(resp_ms c2-send-async); st=$(st_of c2-send-async); id=$(id_of c2-send-async)
if lt "$ms" 6000 && [ -n "$id" ] && [ "$st" != TASK_STATE_COMPLETED ]; then
  pass "C2 returnImmediately (stub delay 6 s) returns before the work: HTTP $(end_of c2-send-async | jq -r .status) after ${ms} ms, result.task $st, id $id"
else fail "C2 returnImmediately: ${ms} ms, state $st, id '$id'"; fi
read -r fst fms < <(poll_task c2-gettask "$id" "$STUB" "$t0")
tx=$(text_of c2-gettask)
if [ "$fst" = TASK_STATE_COMPLETED ] && [ "$tx" = "delayed 6s" ]; then
  pass "C2b GetTask polling (0.5 s) sees $fst after ~${fms} ms, text '$tx'"
else fail "C2b GetTask polling: $fst after ${fms}, text '$tx'"; fi

# --- C3 returnImmediately latency distribution (webhook 202 budget, NFR-044 p95 <= 2 s) --
lat=()
for i in 1 2 3 4 5 6; do
  caller c3-async-$i --return-immediately -t '#script:delay 2'
  lat+=("$(resp_ms c3-async-$i)/$(st_of c3-async-$i | sed 's/TASK_STATE_//')")
done
obs "C3 returnImmediately response times, 6 new contexts (ms/state): ${lat[*]} (host load average: $(cut -d' ' -f1-3 /proc/loadavg), $(nproc) CPUs)"
# where the time goes: contextId and task id are UUIDv7 (ms timestamps); the user message carries
# kagent.dev/a2a/timeline-position (when kagent reserved the dispatch).
split=$(for i in 1 2 3 4 5 6; do end_of c3-async-$i | jq -r '[.t_ms, .json.result.task.contextId, .json.result.task.history[0].metadata["kagent.dev/a2a/timeline-position"], .json.result.task.id] | @tsv'; done | python3 -c '
import sys, datetime
u = lambda x: int(x.replace("-", "")[:12], 16)
for l in sys.stdin:
    t, c, r, i = l.rstrip("\n").split("\t")
    rt = datetime.datetime.fromisoformat(r[:26].rstrip("Z")).replace(tzinfo=datetime.timezone.utc).timestamp() * 1000
    print("%s:session->dispatch=%d,dispatch->taskId=%d" % (t.split(".")[0], rt - u(c), u(i) - rt), end=" ")')
obs "C3a split of each returnImmediately response (ms): $split"
caller c3-plain-quick -t '#script:answer quick'
obs "C3b plain SendMessage with an instant stub answer: $(resp_ms c3-plain-quick) ms (= kagent's per-call overhead floor)"

ctx=$(end_of c3-plain-quick | jq -r .json.result.task.contextId); lat=()
for i in 1 2 3; do caller c3c-ctx-$i --context-id "$ctx" --return-immediately -t '#script:answer again'; lat+=("$(resp_ms c3c-ctx-$i)/$(st_of c3c-ctx-$i | sed 's/TASK_STATE_//')"); sleep 4; done
obs "C3c returnImmediately on an existing context (3 calls, 4 s apart): ${lat[*]} ms"

# --- C4 SendStreamingMessage streams ------------------------------------------------------
caller c4-stream -m SendStreamingMessage -t '#script:stream 5 1000'
kinds=$(jq -r 'select(.event=="sse") | .json.result | (keys[0]) + ":" + ((.task.status.state // .statusUpdate.status.state // "") | sub("TASK_STATE_";""))' "$OUT/c4-stream.jsonl" | paste -sd' ')
times=$(jq -r 'select(.event=="sse") | .t_ms | floor' "$OUT/c4-stream.jsonl" | paste -sd' ')
deltas=$(jq -r 'select(.event=="sse" and .json.result.artifactUpdate != null and .json.result.artifactUpdate.lastChunk != true) | .t_ms' "$OUT/c4-stream.jsonl")
gaps=$(awk 'NR>1{printf "%d ", $1-p} {p=$1}' <<<"$deltas")
ct=$(jq -r 'select(.event=="response") | .headers[] | select(.[0]=="Content-Type") | .[1]' "$OUT/c4-stream.jsonl")
ngap=$(wc -w <<<"$gaps"); okgap=$(awk '{for(i=1;i<=NF;i++) if($i>=700 && $i<=1400) n++} END{print n+0}' <<<"$gaps")
if [ "$ct" = text/event-stream ] && [ "$ngap" -ge 3 ] && [ "$okgap" -eq "$ngap" ]; then
  pass "C4 SendStreamingMessage streams (stub: 5 deltas 1000 ms apart): $ct; events [$kinds]; arrival ms [$times]; gaps between delta events [$gaps]"
else fail "C4 streaming: ct $ct; events [$kinds]; arrival ms [$times]; gaps [$gaps]"; fi

# --- C5 SendStreamingMessage + returnImmediately -----------------------------------------
caller c5-stream-ri -m SendStreamingMessage --return-immediately -t '#script:stream 3 1000'
kinds=$(jq -r 'select(.event=="sse") | .json.result | (keys[0]) + ":" + ((.task.status.state // .statusUpdate.status.state // "") | sub("TASK_STATE_";""))' "$OUT/c5-stream-ri.jsonl" | paste -sd' ')
times=$(jq -r 'select(.event=="sse") | .t_ms | floor' "$OUT/c5-stream-ri.jsonl" | paste -sd' ')
obs "C5 SendStreamingMessage + returnImmediately: HTTP $(end_of c5-stream-ri | jq -r .status); events [$kinds]; arrival ms [$times]"

# --- C6 repeated messageId (kagent's accepted-message path) ------------------------------
mid=$(uuid)
body() { jq -nc --arg m "$mid" --argjson ri "$1" '{jsonrpc:"2.0",id:1,method:"SendMessage",params:({message:{messageId:$m,role:"ROLE_USER",parts:[{text:"#script:delay 6"}]}} + (if $ri then {configuration:{returnImmediately:true}} else {} end))}'; }
caller c6-first --return-immediately --data "$(body true)"
caller c6-repeat-async --data "$(body true)"
caller c6-repeat-plain --data "$(body false)"
obs "C6 same messageId: first (returnImmediately) $(resp_ms c6-first) ms $(st_of c6-first) id $(id_of c6-first); repeat+returnImmediately $(resp_ms c6-repeat-async) ms $(st_of c6-repeat-async) id $(id_of c6-repeat-async) err $(end_of c6-repeat-async | jq -c '.json.error // null'); repeat plain $(resp_ms c6-repeat-plain) ms $(st_of c6-repeat-plain) id $(id_of c6-repeat-plain) err $(end_of c6-repeat-plain | jq -c '.json.error // null')"

caller c6b-busy-1 --context-id "$ctx" --return-immediately -t '#script:delay 6'
caller c6b-busy-2 --context-id "$ctx" --return-immediately -t '#script:answer second'
caller c6b-busy-3 --context-id "$ctx" -t '#script:answer second'
obs "C6b second send on a context whose turn is still running: returnImmediately -> HTTP $(end_of c6b-busy-2 | jq -r .status) after $(resp_ms c6b-busy-2) ms, $(end_of c6b-busy-2 | jq -c '.json.error // .json.result.task.status.state' | head -c 200); plain -> HTTP $(end_of c6b-busy-3 | jq -r .status) after $(resp_ms c6b-busy-3) ms, $(end_of c6b-busy-3 | jq -c '.json.error // .json.result.task.status.state' | head -c 200)"
sleep 8

# --- C7 push notification config on an async send ----------------------------------------
caller c7-push-token --return-immediately --push-url "http://sp32-caller.$NS.svc:8080/cb" --push-token sp32-push -t '#script:answer x'
obs "C7a push config with a token: HTTP $(end_of c7-push-token | jq -r .status) $(end_of c7-push-token | jq -c '.json.error.message // .json.result.task.status.state')"
caller c7-push --return-immediately --listen 8080 --wait 15 --push-url "http://sp32-caller.$NS.svc:8080/cb" -t '#script:delay 3'
ncb=$(jq -s '[.[] | select(.event=="callback")] | length' "$OUT/c7-push.jsonl")
obs "C7 returnImmediately + taskPushNotificationConfig: send $(resp_ms c7-push) ms $(st_of c7-push), error $(end_of c7-push | jq -c '.json.error // null'); $ncb push callbacks in 15 s$( [ "$ncb" -gt 0 ] && jq -sc '[.[] | select(.event=="callback")] | (.[0].time) as $t0 | map({dt_ms: (((.time - $t0)*1000)|floor), m: .method, target, auth: ([.headers[] | select(.[0]|ascii_downcase|test("authorization|token")) | .[0]]), b: ((.body | fromjson? // .body) | if type=="object" then (keys + [(.statusUpdate.status.state // .task.status.state // .status.state // null)]) else . end)})' "$OUT/c7-push.jsonl" | sed 's/^/: /')"

# --- C8 what a webhook sender receives when its delivery reaches kagent unchanged --------
H=(-H "Authorization: Bearer $JWT")
hook c8-hook-event valid "$STUB" "${H[@]}"
obs "C8a Standard-Webhooks delivery with a plain JSON event body: HTTP $(end_of c8-hook-event | jq -r .status), body $(end_of c8-hook-event | jq -r .body | head -c 300)"
hook c8-hook-notjson valid "$STUB" "${H[@]}" --body 'action=opened&number=1' --content-type application/x-www-form-urlencoded
obs "C8b delivery with a non-JSON body: HTTP $(end_of c8-hook-notjson | jq -r .status), body $(end_of c8-hook-notjson | jq -r .body | head -c 300)"
hook c8-hook-noauth valid "$STUB"
obs "C8c delivery without the trusted-proxy Authorization: HTTP $(end_of c8-hook-noauth | jq -r .status), body $(end_of c8-hook-noauth | jq -r .body | head -c 200)"
hook c8-hook-a2a-sync a2a-sync "$STUB" "${H[@]}" --text '#script:delay 6'
obs "C8d signed A2A SendMessage (no returnImmediately), stub delay 6 s: HTTP $(end_of c8-hook-a2a-sync | jq -r .status) after $(resp_ms c8-hook-a2a-sync) ms, $(st_of c8-hook-a2a-sync), text '$(text_of c8-hook-a2a-sync)'"
abody=$(jq -nc --arg m "$(uuid)" '{jsonrpc:"2.0",id:1,method:"SendMessage",params:{message:{messageId:$m,role:"ROLE_USER",parts:[{text:"#script:delay 6"}]},configuration:{returnImmediately:true}}}')
hook c8-hook-a2a-async valid "$STUB" "${H[@]}" -H 'A2A-Version: 1.0' --body "$abody"
obs "C8e signed A2A SendMessage + returnImmediately (the shape a converted webhook would have), stub delay 6 s: HTTP $(end_of c8-hook-a2a-async | jq -r .status) after $(resp_ms c8-hook-a2a-async) ms, $(st_of c8-hook-a2a-async), result keys $(end_of c8-hook-a2a-async | jq -c '.json.result|keys')"

hook c8-hook-get get "$STUB" "${H[@]}"
obs "C8f GET on the agent URL: HTTP $(end_of c8-hook-get | jq -r .status), body $(end_of c8-hook-get | jq -r .body | head -c 200)"

# --- C10 model failure in each mode (stub #script:fail = HTTP 500 from the LLM) ----------
caller c10-fail-send -t '#script:fail'
t0=$(now_ms); caller c10-fail-async --return-immediately -t '#script:fail'
read -r fst fms < <(poll_task c10-fail-gettask "$(id_of c10-fail-async)" "$STUB" "$t0")
caller c10-fail-stream -m SendStreamingMessage -t '#script:fail'
obs "C10 LLM failure: plain -> HTTP $(end_of c10-fail-send | jq -r .status), JSON-RPC error $(end_of c10-fail-send | jq -c '.json.error.code // null'), $(st_of c10-fail-send); returnImmediately -> $(st_of c10-fail-async) after $(resp_ms c10-fail-async) ms, GetTask $fst; streaming -> HTTP $(end_of c10-fail-stream | jq -r .status), last event $(jq -r 'select(.event=="sse") | .json.result | (.task.status.state // .statusUpdate.status.state // keys[0])' "$OUT/c10-fail-stream.jsonl" | tail -1)"

# --- C9 real Anthropic model (claude-haiku-5-5, maxTokens 24) ----------------------------
if [ "${SKIP_LLM:-}" = 1 ]; then
  obs "C9 real model: skipped (SKIP_LLM=1)"
else
  U=$REAL caller c9-real-warmup -t 'Say hi.'
  U=$REAL caller c9-real-send -t 'Name one colour.'
  st=$(st_of c9-real-send)
  [ "$st" = TASK_STATE_COMPLETED ] && pass "C9a real plain SendMessage: $(resp_ms c9-real-send) ms, $st, text '$(text_of c9-real-send)'" \
    || fail "C9a real plain SendMessage: $(resp_ms c9-real-send) ms, $st, text '$(text_of c9-real-send)'"
  t0=$(now_ms)
  U=$REAL caller c9-real-async --return-immediately -t 'Name one fruit.'
  id=$(id_of c9-real-async)
  read -r fst fms < <(poll_task c9-real-gettask "$id" "$REAL" "$t0")
  [ "$fst" = TASK_STATE_COMPLETED ] && pass "C9b real returnImmediately: $(resp_ms c9-real-async) ms $(st_of c9-real-async); GetTask $fst after ~${fms} ms, text '$(text_of c9-real-gettask)'" \
    || fail "C9b real returnImmediately: $(resp_ms c9-real-async) ms $(st_of c9-real-async); GetTask $fst ${fms}"
  U=$REAL caller c9-real-stream -m SendStreamingMessage -t 'Count from one to eight in words.'
  times=$(jq -r 'select(.event=="sse") | .t_ms | floor' "$OUT/c9-real-stream.jsonl" | paste -sd' ')
  nd=$(jq -s '[.[] | select(.event=="sse" and .json.result.artifactUpdate.append == true)] | length' "$OUT/c9-real-stream.jsonl")
  last=$(jq -r 'select(.event=="sse") | .json.result.task.status.state // empty' "$OUT/c9-real-stream.jsonl" | tail -1)
  [ "$last" = TASK_STATE_COMPLETED ] && pass "C9c real SendStreamingMessage: $nd appended deltas; SSE arrival ms [$times]; last task $last" \
    || fail "C9c real SendStreamingMessage: $nd deltas; [$times]; last '$last'"
fi

echo "---"
echo "sp-32: $fails FAIL (raw calls in $OUT)"
exit "$fails"
