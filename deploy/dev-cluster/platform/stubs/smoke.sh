#!/usr/bin/env bash
# Smoke test of the stubs in adc-stubs: every Deployment Available, then one request per stub
# sent from the a2a-caller / hook-sender pods and checked against the stub's recording.
# Prints PASS/FAIL per check; exit code = number of failures.
STUBS_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../../lib.sh
. "$STUBS_DIR/../../lib.sh"
set +e
NS=adc-stubs
FAILS=0
pass() { printf 'PASS %s\n' "$*"; }
fail() { printf 'FAIL %s\n' "$*"; FAILS=$((FAILS + 1)); }
check() { local name="$1"; shift; if "$@"; then pass "$name"; else fail "$name"; fi; }
caller() { k -n "$NS" exec deploy/a2a-caller -- "$@"; }
hook() { k -n "$NS" exec deploy/hook-sender -- "$@"; }
# admin port, from inside adc-stubs; only records newer than this run's baseline (records are shared)
declare -A BASE
records() { caller curl -s "http://$1.$NS.svc:9090/_requests?since=${BASE[$1]:-0}"; }
nonce="$(od -An -N6 -tx1 /dev/urandom | tr -d ' \n')"

# 1. Deployments
available() { k -n "$NS" wait --for=condition=Available "deploy/$1" --timeout=120s >/dev/null; }
for d in echo-origin stub-llm agent-recorder a2a-caller hook-sender stub-mcp; do
  check "deploy/$d Available" available "$d"
done
# Records are shared with running spikes: never DELETE them; read only those after this baseline.
for s in echo-origin stub-llm agent-recorder stub-mcp; do
  BASE[$s]="$(caller curl -s "http://$s.$NS.svc:9090/_requests" | jq '[.requests[].seq] | max // 0')"
done

# 2. echo-origin over HTTP: raw target byte for byte, header recorded, nothing reflected
tgt="/smoke/x/%2F//y?b=2&a=1&c=%20&d"
out="$(caller a2a-caller --http-method GET --no-body -H "X-Smoke: $nonce" "http://echo-origin.$NS.svc$tgt")"
check "echo-origin http: 200 ok, request not reflected" \
  bash -c '[ "$(jq -r "select(.event==\"end\") | \"\(.status) \(.json.ok)\"" <<<"$1")" = "200 true" ] && ! grep -q "$2" <<<"$(jq -c "select(.event==\"end\")" <<<"$1")"' _ "$out" "$nonce"
rec="$(records echo-origin)"
check "echo-origin http: recorded raw target, query and header" \
  bash -c 'jq -e --arg t "$2" --arg n "$3" ".requests | map(select(.target==\$t and .path==\"/smoke/x/%2F//y\" and .query==\"b=2&a=1&c=%20&d\" and (.headers|any(.[0]==\"X-Smoke\" and .[1]==\$n)))) | length==1" <<<"$1" >/dev/null' _ "$rec" "$tgt" "$nonce"

# 3. echo-origin over HTTPS with SNI echo-b.test, verified against the private CA
if k -n "$NS" get secret echo-origin-tls >/dev/null 2>&1; then
  ip="$(k -n "$NS" get svc echo-origin -o jsonpath='{.spec.clusterIP}')"
  for _ in $(seq 1 30); do caller test -s /etc/adc-ca/ca.crt && break; sleep 5; done   # kubelet syncs the optional Secret
  out="$(caller a2a-caller --http-method GET --no-body --cacert /etc/adc-ca/ca.crt --resolve "echo-b.test:443:$ip" "https://echo-b.test/tls-smoke?n=$nonce")"
  check "echo-origin https: 200 with verified certificate (CA adc-private-ca)" \
    bash -c '[ "$(jq -r "select(.event==\"end\") | .status" <<<"$1")" = 200 ]' _ "$out"
  check "echo-origin https: recorded tls=true, sni=echo-b.test" \
    bash -c 'jq -e --arg q "n=$2" "[.requests[] | select(.query==\$q and .tls and .sni==\"echo-b.test\")] | length==1" <<<"$1" >/dev/null' _ "$(records echo-origin)" "$nonce"
else
  fail "echo-origin https: Secret echo-origin-tls missing (ClusterIssuer adc-private-ca, area net)"
fi

# 4. stub-llm: Anthropic Messages, non-streaming and streaming
body='{"model":"stub","max_tokens":16,"temperature":0.1,"system":"SMOKE-SYS","messages":[{"role":"user","content":"#script:answer smoke-'"$nonce"'"}]}'
out="$(caller a2a-caller --no-a2a-version -H 'x-api-key: smoke-key' -H 'anthropic-version: 2023-06-01' --data "$body" "http://stub-llm.$NS.svc:8080/v1/messages")"
check "stub-llm: scripted answer" \
  bash -c '[ "$(jq -r "select(.event==\"end\") | .json.content[0].text" <<<"$1")" = "smoke-$2" ]' _ "$out" "$nonce"
body='{"model":"stub","max_tokens":16,"stream":true,"messages":[{"role":"user","content":"#script:stream 3 400"}]}'
out="$(caller a2a-caller --no-a2a-version -H 'x-api-key: smoke-key' --data "$body" "http://stub-llm.$NS.svc:8080/v1/messages")"
check "stub-llm: SSE stream, 3 text deltas >= 300 ms apart" \
  bash -c 'jq -s -e "[.[] | select(.event==\"sse\" and .json.type==\"content_block_delta\") | .t_ms] | length==3 and (.[1]-.[0])>=300 and (.[2]-.[1])>=300" <<<"$1" >/dev/null' _ "$out"
check "stub-llm: recorded body members, system prompt, x-api-key only as hash" \
  bash -c 'jq -e "[.requests[] | select(.llm.system==\"SMOKE-SYS\")] | length==1 and (.[0] | .llm.members==[\"max_tokens\",\"messages\",\"model\",\"system\",\"temperature\"] and .llm.system==\"SMOKE-SYS\" and (.headers|any(.[0]==\"x-api-key\" and (.[1]|startswith(\"redacted:sha256=\")))))" <<<"$1" >/dev/null' _ "$(records stub-llm)"

# 5. agent-recorder: SendMessage with path remainder + query, SendStreamingMessage
tgt="/agents/adc-runtime/smoke/x/%2F?b=2&a=1"
out="$(caller a2a-caller -t "smoke $nonce" "http://agent-recorder.$NS.svc:8083$tgt")"
check "agent-recorder: SendMessage -> task TASK_STATE_COMPLETED" \
  bash -c '[ "$(jq -r "select(.event==\"end\") | .json.result.task.status.state" <<<"$1")" = TASK_STATE_COMPLETED ]' _ "$out"
out="$(caller a2a-caller -m SendStreamingMessage -t '#script:stream 2 400' "http://agent-recorder.$NS.svc:8083/agents/adc-runtime/smoke")"
check "agent-recorder: SendStreamingMessage -> 5 SSE events, not buffered" \
  bash -c 'jq -s -e "[.[] | select(.event==\"sse\") | .t_ms] | length==5 and (.[4]-.[0])>=1200" <<<"$1" >/dev/null' _ "$out"
check "agent-recorder: recorded raw target, A2A-Version, traceparent, method" \
  bash -c 'jq -e --arg t "$2" "[.requests[] | select(.target==\$t and .a2a_method==\"SendMessage\" and (.headers|any(.[0]==\"A2A-Version\" and .[1]==\"1.0\")) and (.headers|any(.[0]==\"traceparent\")))] | length==1" <<<"$1" >/dev/null' _ "$(records agent-recorder)" "$tgt"

# 6. hook-sender: Standard Webhooks signed POST and GitHub-format POST, recorded by agent-recorder
secret="whsec_$(head -c 24 /dev/urandom | base64)"   # throwaway test secret, passed via env, not printed
out="$(k -n "$NS" exec deploy/hook-sender -- env HOOK_SECRET="$secret" hook-sender valid "http://agent-recorder.$NS.svc:8083/hook/$nonce" 2>&1)"
out2="$(k -n "$NS" exec deploy/hook-sender -- env HOOK_SECRET="$secret" hook-sender github-valid "http://agent-recorder.$NS.svc:8083/gh/$nonce" 2>&1)"
check "hook-sender: valid + github-valid delivered (200)" \
  bash -c '[ "$(jq -r "select(.event==\"end\") | .status" <<<"$1$2" | tr -d "\n")" = 200200 ]' _ "$out" "$out2"
check "hook-sender: signature headers recorded" \
  bash -c 'jq -e --arg a "/hook/$2" --arg b "/gh/$2" "([.requests[] | select(.target==\$a and (.headers|any(.[0]==\"webhook-signature\" and (.[1]|startswith(\"v1,\")))))] | length==1) and ([.requests[] | select(.target==\$b and (.headers|any(.[0]==\"X-Hub-Signature-256\")))] | length==1)" <<<"$1" >/dev/null' _ "$(records agent-recorder)" "$nonce"

# 7. stub-mcp: initialize + tools/call adc_probe_tool
out="$(caller a2a-caller --no-a2a-version -H 'Accept: application/json, text/event-stream' --data '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"smoke","version":"1"}}}' "http://stub-mcp.$NS.svc:8080/mcp")"
out2="$(caller a2a-caller --no-a2a-version -H 'Accept: application/json, text/event-stream' --data '{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"adc_probe_tool","arguments":{}}}' "http://stub-mcp.$NS.svc:8080/mcp")"
check "stub-mcp: initialize + tools/call adc_probe_tool" \
  bash -c '[ "$(jq -r "select(.event==\"end\") | .json.result.serverInfo.name // .json.result.content[0].text" <<<"$1$2" | tr "\n" "|")" = "stub-mcp|adc_probe_tool: ok|" ]' _ "$out" "$out2"
check "stub-mcp: tools/call recorded" \
  bash -c 'jq -e "[.requests[] | select(.tool==\"adc_probe_tool\")] | length==1" <<<"$1" >/dev/null' _ "$(records stub-mcp)"

echo "failures: $FAILS"
exit "$FAILS"
