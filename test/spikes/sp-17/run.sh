#!/usr/bin/env bash
# SP-17: effect of deleting and re-creating a kagent Agent (same name) on its Sessions and on a
# task that is running at the moment of deletion. Re-runnable: starts from a clean slate of its own
# objects (Agent sp17-agent, ModelConfig sp17-stub, Secret sp17-stub-key in adc-runtime) and
# deletes them and the Sessions it created at the end.
#
# No real LLM cost: the model is stub-llm (#script: directives). Each kagent Session gets its own
# Substrate Actor; the run creates 4-5 Sessions, deleted at the end.
#
#   ./run.sh                      all cases (~17 min)
#   SP17_QUICK=1 ./run.sh         skip C12-C14 (the timed observations after the second delete)
#   SP17_KEEP=1 ./run.sh          keep objects and Sessions (for poking around)
set -uo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")"
source ./lib.sh

pass() { printf 'PASS      %s\n' "$*"; }
fail() { printf 'FAIL      %s\n' "$*"; FAILS=$((FAILS + 1)); }
obs()  { printf 'OBSERVED  %s\n' "$*"; }
FAILS=0
expect() { local what=$1 got=$2 want=$3; if [ "$got" = "$want" ]; then pass "$what: $got"; else fail "$what: got '$got', want '$want'"; fi; }
state() { jq -r '.result.task.status.state // .result.status.state // ("error " + (.error.code|tostring) + " " + .error.message)'; }
words() { jq -r '[(.result.task // .result) | (.artifacts // [])[].parts[]?.text] | join("")'; }
ctx()   { jq -r '(.result.task // .result).contextId'; }
tid()   { jq -r '(.result.task // .result).id'; }
apply_agent() { sed "s/@PROMPT@/$1/" agent.yaml | k apply -f - >/dev/null; k -n "$NS" wait --for=condition=Ready "agent/$AGENT" --timeout=180s >/dev/null; }
uid() { k -n "$NS" get agent "$AGENT" -o jsonpath='{.metadata.uid}'; }
getsession() { SP17_JWT=$(jwt) python3 -I grpcweb.py "http://127.0.0.1:$PORT" /kagent.api.v1.SessionService/GetSession "$1"; }
stream_bg() { # stream_bg OUTFILE TEXT [CONTEXT] : SendStreamingMessage in the background
  rm -f "$1"
  ( A2A_TIMEOUT=300 a2a SendStreamingMessage "$(msg "$2" "${3:-}")" -N >"$1" 2>&1; echo "curl-exit=$?" >>"$1" ) &
}
last_state() { grep 2>/dev/null '^data:' "$1" | sed 's/^data: //' | jq -r '.result | (.task.status.state // .statusUpdate.status.state // empty)' | tail -1; }
stream_task() { grep 2>/dev/null -m1 '^data:' "$1" | sed 's/^data: //' | jq -r '.result.task.id'; }
stream_text() { grep '^data:' "$1" | sed 's/^data: //' | jq -r '.result.artifactUpdate.artifact.parts[]?.text // empty' | tr -d '\n'; }

# --- clean slate (own objects only) ---
k -n "$NS" delete agent "$AGENT" --ignore-not-found >/dev/null
k apply -f manifests.yaml >/dev/null
apply_agent "SP-17 generation one." || { fail "Agent $AGENT (gen 1) Ready"; exit 1; }
pf_start || { fail "port-forward to kagent-controller"; exit 1; }
trap 'pf_stop' EXIT
UID1=$(uid); REV1=$(k -n "$NS" get agent "$AGENT" -o jsonpath='{.status.latestSuccessfulRevision}')
obs "gen 1: uid $UID1, revision ${REV1:0:12}"
SESSIONS=()

# C1: a completed Session of generation 1
r=$(a2a SendMessage "$(msg '#script:answer hello-gen1')"); S1=$(ctx <<<"$r"); T1=$(tid <<<"$r"); SESSIONS+=("$S1")
expect "C1 gen-1 Session S1 answers" "$(words <<<"$r")" "hello-gen1"

# C2: a long task (stream of 60 tokens, 500 ms apart = 30 s) in a second Session, running when the Agent is deleted
stream_bg /tmp/sp17-tr.sse '#script:stream 60 500'
for _ in $(seq 1 40); do [ "$(last_state /tmp/sp17-tr.sse)" = TASK_STATE_WORKING ] && grep -qs artifactUpdate /tmp/sp17-tr.sse && break; sleep 0.5; done
TR=$(stream_task /tmp/sp17-tr.sse); SR=$(grep -m1 '^data:' /tmp/sp17-tr.sse | sed 's/^data: //' | jq -r '.result.task.contextId'); SESSIONS+=("$SR")
expect "C2 long task TR running before delete" "$(last_state /tmp/sp17-tr.sse)" "TASK_STATE_WORKING"

# C3: delete the Agent while TR runs
t0=$(date +%s%N)
k -n "$NS" delete agent "$AGENT" --wait=true >/dev/null
obs "C3 Agent delete returned after $(( ($(date +%s%N) - t0) / 1000000 )) ms (no finalizer; kagent retires the identity, it does not touch Sessions)"
sleep 2
expect "C3 agent_definition row retired (uid ${UID1:0:8})" "$(sql "select (retired_at is not null) from kagent.agent_definition where agent_uid='$UID1'" 2>/dev/null)" "t"
expect "C3 Sessions of the deleted Agent unchanged" "$(sql "select string_agg(distinct state, ',') from kagent.session_record r join kagent.agent_runtime_revision ar on ar.revision=r.prepared_revision where ar.agent_uid='$UID1'" 2>/dev/null)" "RUNTIME_STATE_READY"

# C4: the Agent's URL while the Agent does not exist
expect "C4a GetTask TR (running) after delete" "$(a2a GetTask "{\"id\":\"$TR\",\"historyLength\":0}" | state)" "TASK_STATE_WORKING"
expect "C4b GetTask T1 (completed) after delete" "$(a2a GetTask "{\"id\":\"$T1\",\"historyLength\":0}" | state)" "TASK_STATE_COMPLETED"
r=$(a2a SendMessage "$(msg '#script:answer after-delete' "$S1")")
expect "C4c SendMessage into old Session S1 after delete" "$(state <<<"$r") $(words <<<"$r")" "TASK_STATE_COMPLETED after-delete"
r=$(a2a SendMessage "$(msg '#script:answer new-after-delete')")
expect "C4d SendMessage without contextId after delete" "$(state <<<"$r")" "error -32001 task not found"
expect "C4e agent card after delete" "$(curl -s -o /dev/null -w '%{http_code}' "http://127.0.0.1:$PORT/agents/$NS/$AGENT/.well-known/agent-card.json" -H "Authorization: Bearer $(jwt)")" "404"
obs "C4f ListTasks after delete: $(a2a ListTasks '{"historyLength":0}' | jq -c '[.result.tasks[]? | .status.state] | group_by(.) | map({(.[0]): length}) | add')"

# C5: re-create the Agent with the same name (different prompt) while TR still runs
apply_agent "SP-17 generation two." || fail "Agent $AGENT (gen 2) Ready"
UID2=$(uid); REV2=$(k -n "$NS" get agent "$AGENT" -o jsonpath='{.status.latestSuccessfulRevision}')
obs "C5 gen 2: uid $UID2, revision ${REV2:0:12}; TR state now $(a2a GetTask "{\"id\":\"$TR\",\"historyLength\":0}" | state)"
[ "$UID1" != "$UID2" ] && pass "C5 re-created Agent has a new uid" || fail "C5 uid unchanged"

# C6: the old Session's record
gs=$(getsession "$S1")
grep -q "$UID1" <<<"$gs" && grep -q "$REV1" <<<"$gs" && pass "C6 GetSession S1: still pinned to gen-1 uid and revision" || fail "C6 GetSession S1: $gs"
grep -q "(16," <<<"$gs" && fail "C6 S1 has available_revision (upgrade target)" || pass "C6 S1 has no available_revision (cannot UpgradeSession to gen 2)"

# C7: old Session keeps gen-1 configuration; new Session gets gen 2
r=$(a2a SendMessage "$(msg '#script:echo-system' "$S1")")
expect "C7a old Session S1 after re-create runs gen-1 prompt" "$(words <<<"$r" | head -1)" "SP-17 generation one."
r=$(a2a SendMessage "$(msg '#script:echo-system')"); S2=$(ctx <<<"$r"); SESSIONS+=("$S2")
expect "C7b new Session S2 runs gen-2 prompt" "$(words <<<"$r" | head -1)" "SP-17 generation two."

# C8: ListTasks through the re-created Agent's URL shows the old generation's tasks too
lt=$(a2a ListTasks '{"historyLength":0}')
jq -e --arg a "$S1" --arg b "$S2" '[.result.tasks[].contextId] | index($a) and index($b)' <<<"$lt" >/dev/null \
  && pass "C8 ListTasks after re-create lists gen-1 (S1) and gen-2 (S2) tasks together" || fail "C8 ListTasks: $(head -c 300 <<<"$lt")"

# C9: a gen-1 task started after re-create can be cancelled through the same URL
stream_bg /tmp/sp17-tc.sse '#script:stream 60 500' "$S1"
for _ in $(seq 1 40); do grep -qs artifactUpdate /tmp/sp17-tc.sse && break; sleep 0.5; done
TC=$(stream_task /tmp/sp17-tc.sse)
expect "C9 CancelTask on a running gen-1 task after re-create" "$(a2a CancelTask "{\"id\":\"$TC\"}" | state)" "TASK_STATE_CANCELED"

# C10: TR, running across delete and re-create, finishes normally; its stream stayed open
for _ in $(seq 1 90); do grep -q curl-exit /tmp/sp17-tr.sse && break; sleep 1; done
expect "C10a TR final state (stream)" "$(last_state /tmp/sp17-tr.sse)" "TASK_STATE_COMPLETED"
expect "C10b TR got all 60 distinct tokens" "$(stream_text /tmp/sp17-tr.sse | grep -o "tok[0-9]*" | sort -u | wc -l)" "60"
expect "C10c TR stream client exit" "$(grep -o 'curl-exit=[0-9]*' /tmp/sp17-tr.sse)" "curl-exit=0"
expect "C10d GetTask TR" "$(a2a GetTask "{\"id\":\"$TR\",\"historyLength\":0}" | state)" "TASK_STATE_COMPLETED"

# C11: delete the Agent again (what removing the Model from the Worker does); ModelConfig and key
# Secret stay. An awake old Session answers at once.
k -n "$NS" delete agent "$AGENT" >/dev/null; t_del=$(date +%s); sleep 3
r=$(a2a SendMessage "$(msg '#script:answer after-delete-2' "$S1")")
expect "C11 awake old Session S1 right after the second delete" "$(state <<<"$r") $(words <<<"$r")" "TASK_STATE_COMPLETED after-delete-2"

# C12: keep S1 busy (one tiny call every 30 s) and leave S2 idle past the 300 s idleTimeout.
# Records when old Sessions lose model egress after their Agent is gone.
if [ "${SP17_QUICK:-}" != 1 ]; then
  first403=""
  for i in $(seq 1 12); do
    sleep 30
    r=$(a2a SendMessage "$(msg "#script:answer poll-$i" "$S1")"); st=$(state <<<"$r")
    if [ "$st" != TASK_STATE_COMPLETED ] && [ -z "$first403" ]; then
      first403=$(( $(date +%s) - t_del )); obs "C12a S1 (kept awake) first failure ${first403}s after delete: $(jq -r '.result.task.status.message.parts[0].text // .error.message' <<<"$r" | head -c 160)"
    fi
  done
  [ -z "$first403" ] && obs "C12a S1 (kept awake) still answered $(( $(date +%s) - t_del ))s after delete"
  r=$(a2a SendMessage "$(msg '#script:answer idle-resume' "$S2")")
  obs "C12b S2 (idle > 300 s, Agent deleted) at $(( $(date +%s) - t_del ))s: $(state <<<"$r") $(words <<<"$r") $(jq -r '.result.task.status.message.parts[0].text // empty' <<<"$r" | head -c 160)"
  # C13: re-create the Agent (gen 3, same ModelConfig): does that give old Sessions their egress back?
  apply_agent "SP-17 generation three." || fail "Agent $AGENT (gen 3) Ready"
  for s in "$S1" "$S2"; do
    r=$(a2a SendMessage "$(msg '#script:answer after-recreate-3' "$s")")
    obs "C13 old Session ${s:(-6)} after gen-3 re-create: $(state <<<"$r") $(words <<<"$r") $(jq -r '.result.task.status.message.parts[0].text // empty' <<<"$r" | head -c 120)"
  done
  r=$(a2a SendMessage "$(msg '#script:answer gen3-new')"); SESSIONS+=("$(ctx <<<"$r")")
  expect "C13 new Session on gen 3" "$(state <<<"$r") $(words <<<"$r")" "TASK_STATE_COMPLETED gen3-new"

  # C14: delete Agent, ModelConfig and the key Secret (the console removes the Runtime Agent's
  # generated objects; the ModelConfig too when no other Runtime Agent uses the Model). S1 is kept
  # busy (every 30 s), S2 stays idle; when do old Sessions lose the model?
  k -n "$NS" delete agent "$AGENT" >/dev/null; k delete -f manifests.yaml >/dev/null; t_del=$(date +%s); sleep 3
  r=$(a2a SendMessage "$(msg '#script:answer after-all-deleted' "$S1")")
  obs "C14a S1 3s after Agent+ModelConfig+Secret delete: $(state <<<"$r") $(words <<<"$r")"
  want=$(printf sp17-placeholder-not-a-secret | sha256sum | cut -c1-16)
  got=$(k get --raw "/api/v1/namespaces/adc-stubs/services/http:stub-llm:9090/proxy/_requests" \
    | jq -r '[.requests[] | select(.llm.answer == "after-all-deleted")][-1].headers[] | select(.[0]=="x-api-key") | .[1]' | sed 's/.*sha256=\([0-9a-f]\{16\}\).*/\1/')
  obs "C14a that model call carried the deleted Secret's key: $([ "$got" = "$want" ] && echo yes || echo "no ($got)")"
  first403=""
  for i in $(seq 1 14); do
    sleep 30
    r=$(a2a SendMessage "$(msg "#script:answer poll2-$i" "$S1")"); st=$(state <<<"$r")
    if [ "$st" != TASK_STATE_COMPLETED ]; then
      [ -z "$first403" ] && { first403=$(( $(date +%s) - t_del )); obs "C14b S1 (kept busy) first failure ${first403}s after delete: $st $(jq -r '.result.task.status.message.parts[0].text // .error.message' <<<"$r" | head -c 160)"; }
    elif [ -n "$first403" ]; then obs "C14b S1 answered again at $(( $(date +%s) - t_del ))s"
    fi
  done
  [ -z "$first403" ] && obs "C14b S1 (kept busy) still answered $(( $(date +%s) - t_del ))s after delete"
  [ -n "$first403" ] && obs "C14b S1 at $(( $(date +%s) - t_del ))s (end of polling): $st"
  r=$(a2a SendMessage "$(msg '#script:answer idle-after-all-deleted' "$S2")")
  obs "C14c S2 (idle) $(( $(date +%s) - t_del ))s after delete: $(state <<<"$r") $(words <<<"$r") $(jq -r '.result.task.status.message.parts[0].text // empty' <<<"$r" | head -c 160)"
fi

# --- cleanup: Sessions (force) and objects ---
if [ "${SP17_KEEP:-}" != 1 ]; then
  for s in "${SESSIONS[@]}"; do getsession "$s" >/dev/null 2>&1 && SP17_JWT=$(jwt) python3 -I grpcweb.py "http://127.0.0.1:$PORT" /kagent.api.v1.SessionService/DeleteSession "$s" force | grep -o 'grpc-status: [0-9]*' | sed "s/^/cleanup session ${s:(-6)} /"; done
  k delete -f manifests.yaml --ignore-not-found >/dev/null; k -n "$NS" delete agent "$AGENT" --ignore-not-found >/dev/null
fi
echo "---"; if (( FAILS )); then echo "sp-17: $FAILS FAIL"; exit 1; fi; echo "sp-17: all PASS"
