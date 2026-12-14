#!/usr/bin/env bash
# Smoke checks of the spike deployment (README.md). Calls go from a curl pod in
# adc-system through the side Gateways' Services. Prints PASS/FAIL per check.
set -uo pipefail
CTX=kind-agent-dev-console-dev
NS=adc-system
K=(kubectl --context "$CTX")
fail=0

"${K[@]}" -n "$NS" get pod adc-dev-curl >/dev/null 2>&1 || "${K[@]}" -n "$NS" run adc-dev-curl \
  --image=curlimages/curl:8.17.0 --restart=Never --labels=adc.dev/dev=adc-aek \
  --overrides='{"spec":{"securityContext":{"runAsNonRoot":true,"runAsUser":65532,"seccompProfile":{"type":"RuntimeDefault"}},"containers":[{"name":"adc-dev-curl","image":"curlimages/curl:8.17.0","command":["sleep","86400"],"securityContext":{"allowPrivilegeEscalation":false,"capabilities":{"drop":["ALL"]}}}]}}' >/dev/null
"${K[@]}" -n "$NS" wait --for=condition=Ready pod/adc-dev-curl --timeout=90s >/dev/null

# The bearer token is read into the pod's environment only, never printed.
TOKEN_CMD='TOKEN=$(cat /tmp/t); rm -f /tmp/t'

check() { # name expected-status curl-args...
  local name=$1 want=$2; shift 2
  local got
  got=$("${K[@]}" -n "$NS" exec adc-dev-curl -- sh -c "$*" 2>/dev/null | tail -c 3)
  if [[ "$got" == "$want" ]]; then echo "PASS $name ($got)"; else echo "FAIL $name (got $got, want $want)"; fail=1; fi
}
MSG='{"jsonrpc":"2.0","id":"1","method":"SendMessage","params":{"message":{"messageId":"m-'$RANDOM'","role":"ROLE_USER","parts":[{"text":"ping"}]}}}'
INT=http://adc-internal.$NS.svc
EXT=http://adc-edge.$NS.svc

check "open, internal side -> agent-recorder" 200 \
  "curl -s -o /dev/null -w %{http_code} -X POST -H 'A2A-Version: 1.0' -H 'Content-Type: application/json' -d '$MSG' '$INT/ep-open/recorder-stub/x/y?b=2&a=1'"
check "open, external side -> agent-recorder" 200 \
  "curl -s -o /dev/null -w %{http_code} -X POST -H 'A2A-Version: 1.0' -H 'Content-Type: application/json' -d '$MSG' '$EXT/ep-open/recorder-stub'"
"${K[@]}" -n "$NS" get secret adc-cred-ep-bearer-token -o jsonpath='{.data.value}' | base64 -d |
  "${K[@]}" -n "$NS" exec -i adc-dev-curl -- sh -c 'cat >/tmp/t'
check "bearer-token with the token -> kagent gw-smoke" 200 \
  "$TOKEN_CMD; curl -s -o /dev/null -w %{http_code} -m 120 -X POST -H \"Authorization: Bearer \$TOKEN\" -H 'A2A-Version: 1.0' -H 'Content-Type: application/json' -d '$MSG' '$INT/ep-bearer/gw-smoke'"
check "bearer-token without token" 401 \
  "curl -s -o /dev/null -w %{http_code} -X POST -d '{}' '$INT/ep-bearer/gw-smoke'"
check "unknown Runtime Agent" 404 \
  "curl -s -o /dev/null -w %{http_code} -X POST -d '{}' '$INT/ep-open/nope'"
"${K[@]}" -n "$NS" exec adc-dev-curl -- rm -f /tmp/t >/dev/null 2>&1
exit $fail
