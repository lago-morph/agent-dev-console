# shellcheck shell=bash disable=SC2034
# Runtime Agent client of the slice smoke checks (bead adc-2zg.1; S2 and S3). Sourced by a check
# after "$SMOKE_LIB" (and after console.bash, if the check uses both):
#   . "$(dirname "$0")/../agent.bash"
# Needs curl, jq, openssl and base64.
#
# A call goes straight to kagent's A2A port (Service kagent-controller in namespace kagent, port
# 8083, path /agents/<runtime ns>/<agent>) through a kubectl port-forward that the first call
# starts and the check's exit stops: the platform's NetworkPolicy lets only the console's ingress
# reach that port, and a port-forward is not subject to it. kagent runs in trusted-proxy mode
# (platform/gateway/kagent-values.yaml): it takes the principal from the claim sub of a bearer
# JWT and does not check the signature, so the token is made here (sub adc-smoke).
# The stub-llm records are read through the a2a-caller pod (admin port 9090 is open only inside
# adc-stubs).

AGENT_NS="${AGENT_NS:-adc-runtime}"
_AGENT_PF_PID=''
_AGENT_PORT=''

_agent_stop() { [ -z "$_AGENT_PF_PID" ] || kill "$_AGENT_PF_PID" 2>/dev/null || true; }
# Keep the trap of console.bash (it removes the cookie jars) and add the port-forward's stop.
# shellcheck disable=SC2064 # the earlier trap is expanded now, on purpose
trap "_agent_stop; $(trap -p EXIT | sed -e "s/^trap -- '//" -e "s/' EXIT\$//")" EXIT

_agent_pf_up() { curl -s -o /dev/null -m 2 "http://127.0.0.1:$_AGENT_PORT/" 2>/dev/null; }

_agent_forward() {
  if [ -n "$_AGENT_PF_PID" ] && kill -0 "$_AGENT_PF_PID" 2>/dev/null; then return 0; fi
  _AGENT_PORT=$((20000 + RANDOM % 20000))
  # exec: the background job is kubectl itself, so the kill at exit stops it (a function in the
  # background would leave kubectl running, holding the caller's open files).
  (exec kubectl --context "$SMOKE_CONTEXT" -n kagent port-forward svc/kagent-controller "$_AGENT_PORT:8083" >/dev/null 2>&1) &
  _AGENT_PF_PID=$!
  wait_until 20 _agent_pf_up || { echo "port-forward to kagent-controller:8083 did not come up" >&2; return 1; }
}

_agent_b64url() { openssl base64 -A | tr '+/' '-_' | tr -d '='; }

# agent_call <agent> <text> [<context id>]: one A2A SendMessage to Runtime Agent <agent> in
# $AGENT_NS, waiting for the answer (up to 240 s). Sets AGENT_STATE (the task state, e.g.
# TASK_STATE_COMPLETED), AGENT_TEXT (the text of the artifacts, or of the status message when
# there is none), AGENT_CONTEXT (the context id, for a follow-up call in the same conversation)
# and AGENT_BODY (the whole response). Does not fail on a failed task; fails when there is no
# JSON-RPC result. Call it directly, not in $(...), or the variables are lost.
agent_call() {
  local agent="$1" text="$2" ctx="${3:-}" jh jp js body
  _agent_forward
  jh="$(printf '{"alg":"HS256","typ":"JWT"}' | _agent_b64url)"
  jp="$(printf '{"iss":"adc-smoke","sub":"adc-smoke","exp":%s}' "$(($(date +%s) + 600))" | _agent_b64url)"
  # Any well-formed signature: kagent does not check it (the key here is no secret).
  js="$(printf '%s.%s' "$jh" "$jp" | openssl dgst -sha256 -hmac adc-smoke -binary | _agent_b64url)"
  body="$(jq -nc --arg id "$(cat /proc/sys/kernel/random/uuid)" --arg t "$text" --arg c "$ctx" \
    '{jsonrpc:"2.0",id:1,method:"SendMessage",params:{message:({messageId:$id,role:"ROLE_USER",parts:[{text:$t}]}
      + (if $c == "" then {} else {contextId:$c} end))}}')"
  AGENT_BODY="$(curl -sS -m 240 "http://127.0.0.1:$_AGENT_PORT/agents/$AGENT_NS/$agent" \
    -H 'Content-Type: application/json' -H 'A2A-Version: 1.0' \
    -H "Authorization: Bearer $jh.$jp.$js" --data-binary "$body")" || {
    echo "agent_call $agent: request failed" >&2
    return 1
  }
  jq -e '.result.task' >/dev/null 2>&1 <<<"$AGENT_BODY" || {
    echo "agent_call $agent: no task in the answer: $(head -c 500 <<<"$AGENT_BODY")" >&2
    return 1
  }
  AGENT_STATE="$(jq -r '.result.task.status.state' <<<"$AGENT_BODY")"
  AGENT_CONTEXT="$(jq -r '.result.task.contextId' <<<"$AGENT_BODY")"
  AGENT_TEXT="$(jq -r '.result.task | ([(.artifacts // [])[].parts[]?.text | select(. != null)] | join("\n")) as $a
    | if $a != "" then $a else ([(.status.message.parts // [])[].text | select(. != null)] | join("\n")) end' <<<"$AGENT_BODY")"
}

# agent_ask <agent> <text>: agent_call, and fails (printing state and text) unless the task
# completed.
agent_ask() {
  agent_call "$@"
  [ "$AGENT_STATE" = TASK_STATE_COMPLETED ] || {
    echo "agent $1: state $AGENT_STATE, want TASK_STATE_COMPLETED: $(head -c 500 <<<"$AGENT_TEXT")" >&2
    return 1
  }
}

# agent_ready <agent>: the Runtime Agent exists in $AGENT_NS and is Ready.
agent_ready() {
  [ "$(k -n "$AGENT_NS" get agent "$1" -o jsonpath='{.status.conditions[?(@.type=="Ready")].status}' 2>/dev/null)" = True ]
}

# stub_records <stub> <since seq>: the records of test stub <stub> (stub-llm, echo-origin) with a
# sequence number above <since>, as one JSON array (record format: test/stubs/_lib/README.md).
stub_records() {
  k -n adc-stubs exec deploy/a2a-caller -- curl -s "http://$1.adc-stubs.svc:9090/_requests?since=$2" | jq -c '.requests'
}

# stub_seq <stub>: the highest sequence number recorded so far (0 when none).
stub_seq() {
  k -n adc-stubs exec deploy/a2a-caller -- curl -s "http://$1.adc-stubs.svc:9090/_requests" | jq '[.requests[].seq] | max // 0'
}
