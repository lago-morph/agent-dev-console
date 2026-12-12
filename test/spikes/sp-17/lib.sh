# SP-17 helpers. Sourced by run.sh (and usable interactively: `source lib.sh; pf_start`).
CTX=kind-agent-dev-console-dev
NS=adc-runtime
AGENT=sp17-agent
PORT=${SP17_PORT:-18317}
k() { kubectl --context "$CTX" "$@"; }
b64url() { openssl base64 -A | tr '+/' '-_' | tr -d '='; }
# trusted-proxy JWT; kagent does not verify the signature, the principal comes from sub.
jwt() {
  local sub=${1:-endpoint:sp17} jh jp js
  jh=$(printf '{"alg":"HS256","typ":"JWT"}' | b64url)
  jp=$(printf '{"iss":"sp17","sub":"%s","exp":%s}' "$sub" "$(( $(date +%s) + 3600 ))" | b64url)
  js=$(printf '%s.%s' "$jh" "$jp" | openssl dgst -sha256 -hmac sp17 -binary | b64url)
  printf '%s.%s.%s' "$jh" "$jp" "$js"
}
pf_start() {
  k -n kagent port-forward svc/kagent-controller "$PORT:8083" >/tmp/sp17-pf.log 2>&1 &
  PF=$!
  for _ in $(seq 1 40); do curl -s -o /dev/null "http://127.0.0.1:$PORT/" && return 0; sleep 0.5; done
  return 1
}
pf_stop() { [ -n "${PF:-}" ] && kill "$PF" 2>/dev/null; true; }
# a2a METHOD PARAMS_JSON [extra curl args]  -> JSON-RPC response on stdout
a2a() {
  local method=$1 params=$2; shift 2
  curl -sS -m "${A2A_TIMEOUT:-120}" "http://127.0.0.1:$PORT/agents/$NS/$AGENT" \
    -H 'Content-Type: application/json' -H 'A2A-Version: 1.0' -H "Authorization: Bearer $(jwt)" "$@" \
    -d "$(jq -nc --arg m "$method" --argjson p "$params" '{jsonrpc:"2.0",id:1,method:$m,params:$p}')"
}
msg() { # msg TEXT [CONTEXT_ID] -> params JSON for SendMessage
  jq -nc --arg t "$1" --arg c "${2:-}" --arg id "$(cat /proc/sys/kernel/random/uuid)" \
    '{message:({messageId:$id,role:"ROLE_USER",parts:[{text:$t}]} + (if $c=="" then {} else {contextId:$c} end))}'
}
# read-only SQL against kagent's PostgreSQL
sql() {
  k -n kagent exec -i deploy/kagent-postgresql -- sh -c 'psql -U "${POSTGRES_USER:-postgres}" -d "${POSTGRES_DB:-kagent}" -At -F "|" -v ON_ERROR_STOP=1 -c "$1"' sh "$1"
}
