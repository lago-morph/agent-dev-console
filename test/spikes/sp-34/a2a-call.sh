#!/usr/bin/env bash
# a2a-call.sh <agent-name> <text>: one A2A SendMessage to adc-runtime/<agent> via kagent-controller
# (trusted-proxy JWT, same as deploy/dev-cluster/platform/gateway/smoke.sh). Prints the JSON-RPC answer.
set -euo pipefail
agent=$1 text=$2 port=${PORT:-18334}
K="kubectl --context kind-agent-dev-console-dev"
$K -n kagent port-forward svc/kagent-controller "$port:8083" >/dev/null 2>&1 &
pf=$!; trap 'kill $pf 2>/dev/null' EXIT
for _ in $(seq 1 30); do curl -s -o /dev/null "http://127.0.0.1:$port/" && break; sleep 0.5; done
b64url() { openssl base64 -A | tr '+/' '-_' | tr -d '='; }
jh=$(printf '{"alg":"HS256","typ":"JWT"}' | b64url)
jp=$(printf '{"iss":"sp34","sub":"endpoint:sp34","exp":%s}' "$(( $(date +%s) + 600 ))" | b64url)
js=$(printf '%s.%s' "$jh" "$jp" | openssl dgst -sha256 -hmac sp34 -binary | b64url)
body=$(jq -nc --arg id "$(cat /proc/sys/kernel/random/uuid)" --arg t "$text" \
  '{jsonrpc:"2.0",id:1,method:"SendMessage",params:{message:{messageId:$id,role:"ROLE_USER",parts:[{text:$t}]}}}')
curl -sS -m 180 "http://127.0.0.1:$port/agents/adc-runtime/$agent" -H 'Content-Type: application/json' \
  -H 'A2A-Version: 1.0' -H "Authorization: Bearer $jh.$jp.$js" -d "$body"
