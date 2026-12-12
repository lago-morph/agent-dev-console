#!/usr/bin/env bash
# SP-12 (bead adc-6qj.10, 06 GAP-24): which attribute carries the agent name (and namespace,
# session / task id) on kagent controller and agent runtime spans and logs.
#
#   test/spikes/sp-12/run.sh          # apply manifests, run all cases, keep objects
#   test/spikes/sp-12/run.sh down     # delete everything SP-12 created
#
# One A2A SendMessage per Agent through kagent-controller.kagent.svc:8083 (trusted-proxy Bearer
# JWT, not a secret) from the shared stub CLI adc-stubs/a2a-caller, with our own W3C traceparent.
# Spans are read from the collector's traces.jsonl (copied, never truncated) by that traceId;
# logs from `kubectl logs` of the controller and of the Substrate worker pod that runs the
# agent actors; OTLP logs from logs.jsonl. Raw evidence goes to test/spikes/sp-12/out/.
# Prints PASS / FAIL / OBSERVED per case; exit code = number of FAILs.
set -uo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
K=(kubectl --context kind-agent-dev-console-dev)
NS=adc-runtime
A=sp12-agent        # shared Harness adc-kagent (platform telemetry config as installed)
L=sp12-logs         # own Harness sp12-otlp-logs (OTEL_LOGS_EXPORTER env on)
KAGENT=http://kagent-controller.kagent.svc:8083
OUT="$here/out"
fails=0
pass() { echo "PASS     $*"; }
fail() { echo "FAIL     $*"; fails=$((fails + 1)); }
obs()  { echo "OBSERVED $*"; }
chk()  { if [ "$2" = "$3" ]; then pass "$1 ($2)"; else fail "$1: got '$2', want '$3'"; fi; }

if [ "${1:-}" = down ]; then
  "${K[@]}" delete -f "$here/manifests/20-agent-otlp-logs.yaml" -f "$here/manifests/10-agent.yaml" --ignore-not-found --wait=true
  exit 0
fi

# --- setup -------------------------------------------------------------------------------
"${K[@]}" apply -f "$here/manifests/10-agent.yaml" -f "$here/manifests/20-agent-otlp-logs.yaml" >/dev/null
for a in $A $L; do
  "${K[@]}" -n $NS wait --for=condition=Ready agents.api.kagent.dev/$a --timeout=240s >/dev/null || { echo "FAIL     Agent $a not Ready"; exit 1; }
done
mkdir -p "$OUT"
REV=$("${K[@]}" -n $NS get agent $A -o jsonpath='{.status.latestSuccessfulRevision}')

b64url() { openssl base64 -A | tr '+/' '-_' | tr -d '='; }
jh=$(printf '{"alg":"HS256","typ":"JWT"}' | b64url)
jp=$(printf '{"iss":"sp12","sub":"user:sp12-probe","exp":%s}' "$(( $(date +%s) + 3600 ))" | b64url)
JWT="$jh.$jp.$(printf '%s.%s' "$jh" "$jp" | openssl dgst -sha256 -hmac sp12 -binary | b64url)"

# call <agent> <traceId> <parentSpanId> -> out/call-<agent>.jsonl
call() {
  "${K[@]}" -n adc-stubs exec deploy/a2a-caller -- env T="$JWT" a2a-caller --bearer-env T \
    --no-traceparent -H "traceparent: 00-$2-$3-01" --timeout 120 -t "sp12 probe $2" \
    "$KAGENT/agents/$NS/$1" > "$OUT/call-$1.jsonl" 2>&1
}
since=$(date -u +%Y-%m-%dT%H:%M:%SZ)
TA=$(openssl rand -hex 16); SA=$(openssl rand -hex 8)
TL=$(openssl rand -hex 16); SL=$(openssl rand -hex 8)
call $A "$TA" "$SA"; call $L "$TL" "$SL"
st=$(jq -r 'select(.event=="end") | (.json.result.task // .json.result).status.state' "$OUT/call-$A.jsonl")
chk "C0 SendMessage to $A completed" "$st" TASK_STATE_COMPLETED
TASK=$(jq -r 'select(.event=="end") | (.json.result.task // .json.result).id' "$OUT/call-$A.jsonl")
CTX=$(jq -r 'select(.event=="end") | (.json.result.task // .json.result).contextId' "$OUT/call-$A.jsonl")
echo "         traceId=$TA taskId=$TASK contextId=$CTX revision=${REV:0:12}"
sleep 10   # file exporter flushes every 1 s; SDK batch exporters every ~5 s

# --- spans ---------------------------------------------------------------------------------
"${K[@]}" -n otel exec deploy/otel-collector -c reader -- cat /data/otel/traces.jsonl > "$OUT/.traces-all.jsonl"
jq -c --arg t "$TA" '.resourceSpans[] as $r | $r.scopeSpans[] as $s | $s.spans[] | select(.traceId==$t)
  | {res: ($r.resource.attributes | map({(.key): (.value|to_entries[0].value)}) | add), scope: $s.scope.name,
     name, kind, spanId, parentSpanId, attrs: ((.attributes // []) | map({(.key): (.value|to_entries[0].value)}) | add)}' \
  "$OUT/.traces-all.jsonl" > "$OUT/spans-$A.jsonl"
rm -f "$OUT/.traces-all.jsonl"
S="$OUT/spans-$A.jsonl"
n=$(wc -l < "$S"); [ "$n" -gt 0 ] && pass "S0 $n spans with our traceId (controller + runtime)" || fail "S0 no spans with traceId $TA"
q() { jq -r "$1" "$S" | head -1; }

# S1 runtime resource (every runtime span)
R='select(.res["service.name"]!="kagent-controller")'
chk "S1a runtime resource service.name = agent name"        "$(q "$R | .res[\"service.name\"]")" "$A"
chk "S1b runtime resource service.namespace = agent ns"     "$(q "$R | .res[\"service.namespace\"]")" "$NS"
chk "S1c runtime resource gen_ai.main_agent.name"           "$(q "$R | .res[\"gen_ai.main_agent.name\"]")" "$A"
chk "S1d runtime resource gen_ai.main_agent.id = ns/name"   "$(q "$R | .res[\"gen_ai.main_agent.id\"]")" "$NS/$A"
chk "S1e runtime resource service.version = revision[:12]"  "$(q "$R | .res[\"service.version\"]")" "${REV:0:12}"
d=$(jq -r "$R | .res | [.[\"service.name\"], .[\"service.namespace\"], .[\"service.version\"]] | @tsv" "$S" | sort -u | wc -l)
chk "S1f all runtime spans share one resource identity" "$d" 1

# S2 kagent's a2a.request span
P='select(.name=="a2a.request") | .attrs'
chk "S2a a2a.request gen_ai.agent.name = agent name"        "$(q "$P | .[\"gen_ai.agent.name\"]")" "$A"
chk "S2b a2a.request gen_ai.agent.id = ns/name"             "$(q "$P | .[\"gen_ai.agent.id\"]")" "$NS/$A"
chk "S2c a2a.request gen_ai.conversation.id = A2A contextId" "$(q "$P | .[\"gen_ai.conversation.id\"]")" "$CTX"
chk "S2d a2a.request a2a.task.id = A2A task id"             "$(q "$P | .[\"a2a.task.id\"]")" "$TASK"
U=$(q "$P | .[\"user.id\"]")
obs "S2e a2a.request user.id = '$U' = b64url('$(printf %s "${U%%.*}" | tr '_-' '/+' | base64 -d 2>/dev/null)').b64url('$(printf %s "${U#*.}" | tr '_-' '/+' | base64 -d 2>/dev/null)') (auth mode:iss . sub)"

# S3 ADK's own spans: agent name with '-' replaced by '_'
chk "S3a invoke_agent gen_ai.agent.name (ADK, sanitised)"   "$(q 'select(.attrs["gen_ai.operation.name"]=="invoke_agent") | .attrs["gen_ai.agent.name"]')" "${A//-/_}"
chk "S3b invoke_agent span name"                            "$(q 'select(.attrs["gen_ai.operation.name"]=="invoke_agent") | .name')" "invoke_agent ${A//-/_}"
obs "S3c invoke_agent has gen_ai.agent.id: '$(q 'select(.attrs["gen_ai.operation.name"]=="invoke_agent") | .attrs["gen_ai.agent.id"] // "absent"')'"
# S4 which spans carry which ids (span attributes only)
obs "S4 span-attribute coverage (svc | span | agent.name | agent.id | conversation.id | task.id | user.id):"
jq -r '[(.res["service.name"]), .name, (.attrs["gen_ai.agent.name"] // "-"), (.attrs["gen_ai.agent.id"] // "-"),
        (if .attrs["gen_ai.conversation.id"] then "y" else "-" end), (if .attrs["a2a.task.id"] then "y" else "-" end),
        (if .attrs["user.id"] then "y" else "-" end)] | join(" | ")' "$S" | sort | uniq -c | sed 's/^/           /'

# S5 controller spans
C='select(.res["service.name"]=="kagent-controller")'
chk "S5a controller resource service.name"                  "$(q "$C | .res[\"service.name\"]")" kagent-controller
k=$(jq -r "$C | .attrs | keys[] | select(test(\"gen_ai|a2a|agent|user.id\"))" "$S" | sort -u | tr '\n' ' ')
chk "S5b controller spans: no agent/task/conversation/user attribute" "${k:-none}" none
chk "S5c controller HTTP server span url.path carries ns/name" "$(q "$C | select(.kind==2 and .attrs[\"url.path\"]) | .attrs[\"url.path\"]")" "/agents/$NS/$A"
chk "S5d controller HTTP server span http.route (no name)"  "$(q "$C | select(.kind==2 and .attrs[\"url.path\"]) | .attrs[\"http.route\"]")" "/agents/"

# S6 trace propagation
chk "S6a controller root span parent = caller's traceparent span" "$(q "$C | select(.kind==2 and .attrs[\"url.path\"]) | .parentSpanId")" "$SA"
p=$(q 'select(.name=="lf.a2a.v1.A2AService/SendMessage" and .kind==2) | .parentSpanId')
inr=$(jq -r --arg p "$p" 'select(.spanId==$p) | .name' "$S")
obs "S6b runtime SendMessage server span parent $p exported: ${inr:-no (hop via ate-system/atenet-router, which exports no spans here)}"

# --- logs (stdout) -------------------------------------------------------------------------
"${K[@]}" -n kagent logs deploy/kagent-controller --since-time="$since" > "$OUT/controller.log" 2>&1
CL="$OUT/controller.log"
c=$(grep -c "$TA" "$CL"); [ "$c" -gt 0 ] && pass "L1a controller log lines with our trace_id: $c" || fail "L1a no controller log line with trace_id $TA"
ck=$(grep "$TA" "$CL" | jq -r 'keys[]' | sort -u | tr '\n' ' ')
obs "L1b controller log keys on those lines: $ck"
c=$(grep -c -E "$A|$TASK|$CTX" "$CL")
chk "L1c controller log lines naming the agent/task/context during the call" "$c" 0
obs "L1d controller reconcile logs (zap console) name agents only inside msg, e.g.: $(grep -v '^{' "$CL" | grep -m1 'adc-runtime/' | cut -c1-160 || echo none in window)"

W=$("${K[@]}" -n $NS get pods -o name | grep kagent-default | head -1)
"${K[@]}" -n $NS logs "$W" --since-time="$since" > "$OUT/.worker.log" 2>&1
grep -E "$TA|$CTX|$TASK" "$OUT/.worker.log" > "$OUT/worker-$A.log"
rm -f "$OUT/.worker.log"
E=$(grep '"msg":"execute"' "$OUT/worker-$A.log" | head -1)
[ -n "$E" ] && pass "L2a runtime 'execute' log line found (worker pod $W)" || fail "L2a no runtime execute line"
chk "L2b runtime log task_id"     "$(jq -r .task_id <<<"$E")" "$TASK"
chk "L2c runtime log context_id"  "$(jq -r .context_id <<<"$E")" "$CTX"
chk "L2d runtime log trace_id"    "$(jq -r .trace_id <<<"$E")" "$TA"
chk "L2e runtime log app_name"    "$(jq -r .app_name <<<"$E")" "${NS//-/_}__NS__${A//-/_}"
chk "L2f worker label ate.template.name = <agent>-<revision[:12]>" "$(jq -r '.labels["ate.template.name"]' <<<"$E")" "$A-${REV:0:12}"
chk "L2g worker label ate.atespace = agent ns"      "$(jq -r '.labels["ate.atespace"]' <<<"$E")" "$NS"
chk "L2h worker label ate.actor.name = session-<contextId>" "$(jq -r '.labels["ate.actor.name"]' <<<"$E")" "session-$CTX"
obs "L2i runtime execute line keys: $(jq -r 'keys|join(" ")' <<<"$E")"

# --- OTLP logs -----------------------------------------------------------------------------
"${K[@]}" -n otel exec deploy/otel-collector -c reader -- sh -c 'cat /data/otel/logs.jsonl 2>/dev/null' > "$OUT/.logs-all.jsonl"
na=$(jq -r '.resourceLogs[].resource.attributes[] | select(.key=="service.name") | .value.stringValue' "$OUT/.logs-all.jsonl" 2>/dev/null | grep -cx "$A")
chk "O1 OTLP log records from $A (shared config: traces+metrics only, no logs signal)" "$na" 0
jq -c --arg s "$L" '.resourceLogs[] | select(any(.resource.attributes[]; .key=="service.name" and .value.stringValue==$s))
  | {res: (.resource.attributes | map({(.key): (.value|to_entries[0].value)}) | add),
     recs: [.scopeLogs[] as $sl | $sl.logRecords[] | {scope: $sl.scope.name, eventName, traceId, body: (.body|tostring|.[0:120]),
            attrs: ((.attributes // []) | map({(.key): (.value|to_entries[0].value|tostring|.[0:80])}) | add)}]}' \
  "$OUT/.logs-all.jsonl" > "$OUT/otlp-logs-$L.jsonl" 2>/dev/null
rm -f "$OUT/.logs-all.jsonl"
nl=$(jq -s 'map(.recs | length) | add // 0' "$OUT/otlp-logs-$L.jsonl")
obs "O2 OTLP log records from $L (own Harness, OTEL_LOGS_EXPORTER=otlp, no bridge_logs): ${nl:-0}"
[ -s "$OUT/otlp-logs-$L.jsonl" ] && obs "O2 resource: $(jq -c '.res' "$OUT/otlp-logs-$L.jsonl" | head -1)" && \
  jq -c '.recs[] | select(.traceId|ascii_downcase==$t) // empty | {scope, eventName, attrs}' --arg t "$TL" "$OUT/otlp-logs-$L.jsonl" | head -5 | sed 's/^/           /'

echo "fails=$fails"
exit $fails
