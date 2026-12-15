# shellcheck shell=bash disable=SC2034
# Fixture of the S3 smoke checks (bead adc-80w.1). Sourced by a check after "$SMOKE_LIB" and
# ../console.bash: . "$(dirname "$0")/fixture.bash"
#
# The fixture objects are console objects with the prefix s3- that stay between runs (10-setup
# creates what is missing, cleanup.sh removes them all):
#   Credential s3-llm-key (api-key)  Model s3-stub (stub-llm, Anthropic API)
#   Endpoints s3-open (open), s3-bearer (bearer-token, s3-bearer-tok), s3-hook (webhook,
#     s3-hook-sec): both sides, Worker s3-w subscribes to all three
#   Endpoints s3-bearer2 (s3-bearer2-tok), s3-hook2 (s3-hook2-sec): both sides, no subscriber
#   Worker s3-w (Model s3-stub, no Connections): Runtime Agent s3-w-s3-stub
# 10-setup writes fresh canary values to the four Endpoint Credentials on every run and keeps
# them in Secret s3-values of the harness namespace adc-smoke-s3 (one key per Credential), the
# only place the later checks read them from. No value is printed or put on a command line.

S3_NS=adc-smoke-s3
S3_VALUES=s3-values
S3_WORKER=s3-w
S3_MODEL=s3-stub
S3_AGENT="$S3_WORKER-$S3_MODEL"
S3_STUBS=adc-stubs
S3_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../.." && pwd)"

# s3_value <credential>: the value of <credential> from Secret s3-values, on standard output
# (pipe it into the stub; never into a variable that is printed).
s3_value() {
  k -n "$S3_NS" get secret "$S3_VALUES" -o "jsonpath={.data.$1}" | base64 -d
}

# s3_urls: sets URL_INT_<E> and URL_EXT_<E> (E: OPEN, BEARER, HOOK) to the Endpoint URLs of
# s3-w-s3-stub that the console shows on the Worker (GET /api/v1/workers/s3-w/endpoints,
# AC-INVOKE-13), and BASE_INT / BASE_EXT to the two base URLs. Needs a login of bob.
s3_urls() {
  local e var
  BASE='' api bob GET "/api/v1/workers/$S3_WORKER/endpoints"
  expect_status 200 "GET /api/v1/workers/$S3_WORKER/endpoints" || { echo "$API_BODY" >&2; return 1; }
  S3_URLS_JSON="$API_BODY"
  for e in open bearer hook; do
    var="$(tr a-z A-Z <<<"$e")"
    printf -v "URL_INT_$var" '%s' "$(_s3_url "s3-$e" internal)"
    printf -v "URL_EXT_$var" '%s' "$(_s3_url "s3-$e" external)"
    [ -n "$(eval echo "\$URL_INT_$var")" ] && [ -n "$(eval echo "\$URL_EXT_$var")" ] || {
      echo "the console shows no internal and external URL of $S3_AGENT on s3-$e: $API_BODY" >&2
      return 1
    }
  done
  BASE_INT="${URL_INT_OPEN%/s3-open/*}"
  BASE_EXT="${URL_EXT_OPEN%/s3-open/*}"
}

_s3_url() { # <endpoint> <side>
  jq -r --arg a "$S3_AGENT" --arg e "$1" --arg s "$2" \
    '.runtimeAgents[] | select(.name == $a) | .endpointUrls[] | select(.endpoint == $e) | .[$s] // empty' \
    <<<"$S3_URLS_JSON"
}

# ---- callers ----------------------------------------------------------------------------------
# Every caller prints the stub's JSON lines; status <lines> takes the HTTP status of the "end"
# (or "response") line.

# in_call <a2a-caller arguments...> URL: a2a-caller in the cluster (pod adc-stubs/a2a-caller).
in_call() { k -n "$S3_STUBS" exec -i deploy/a2a-caller -- a2a-caller --timeout 60 "$@" </dev/null; }
# in_call_tok <credential> <a2a-caller arguments...> URL: as in_call, with
# Authorization: Bearer <value of credential> (the value goes through standard input).
in_call_tok() {
  local cred="$1"; shift
  s3_value "$cred" | k -n "$S3_STUBS" exec -i deploy/a2a-caller -- a2a-caller --timeout 60 --bearer-file /dev/stdin "$@"
}
# in_hook <credential> <mode> URL [args]: hook-sender in the cluster, signing with <credential>.
in_hook() {
  local cred="$1"; shift
  s3_value "$cred" | k -n "$S3_STUBS" exec -i deploy/hook-sender -- hook-sender --secret-file /dev/stdin --timeout 60 "$@"
}

# The same stubs on this host, for the external URLs (through Cloudflare and the tunnel). The
# host's resolver is bypassed: the address comes from Cloudflare's DNS-over-HTTPS (S3_EXT_ADDR,
# set by ext_resolve), so a cached "no such name" of an earlier run does not matter.
_host_stub() { PYTHONPATH="$S3_ROOT/test/stubs/_lib" python3 "$S3_ROOT/test/stubs/$1/${1//-/_}.py" "${@:2}"; }
_ext_resolve_args() { local h="${1#https://}"; h="${h%%/*}"; printf -- '--resolve\n%s:443:%s\n' "$h" "$S3_EXT_ADDR"; }
ext_call() { local u="${*: -1}"; mapfile -t r < <(_ext_resolve_args "$u"); _host_stub a2a-caller --timeout 60 "${r[@]}" "$@" </dev/null; }
ext_call_tok() {
  local cred="$1" u="${*: -1}"; shift
  mapfile -t r < <(_ext_resolve_args "$u")
  s3_value "$cred" | _host_stub a2a-caller --timeout 60 --bearer-file /dev/stdin "${r[@]}" "$@"
}
ext_hook() {
  local cred="$1" u; shift; u="$2"
  mapfile -t r < <(_ext_resolve_args "$u")
  s3_value "$cred" | _host_stub hook-sender --secret-file /dev/stdin --timeout 60 "${r[@]}" "$@"
}

# doh <name> <type>: the answers of Cloudflare's DNS-over-HTTPS resolver, one per line.
doh() {
  curl -sS --max-time 10 -H 'accept: application/dns-json' \
    "https://cloudflare-dns.com/dns-query?name=$1&type=$2" | jq -r '.Answer[]?.data'
}
# ext_resolve <URL>: sets S3_EXT_ADDR to one public address of the URL's host (fails if none).
ext_resolve() {
  local h="${1#https://}"; h="${h%%/*}"
  S3_EXT_ADDR="$(doh "$h" A | grep -E '^[0-9.]+$' | head -1)"
  [ -n "$S3_EXT_ADDR" ]
}

# status <stub output>: the HTTP status of the call (the "end" line, else "response"), or "error".
status() {
  local s
  s="$(jq -r 'select(.event == "end") | .status // empty' <<<"$1" 2>/dev/null | tail -1)"
  [ -n "$s" ] || s="$(jq -r 'select(.event == "response") | .status // empty' <<<"$1" 2>/dev/null | tail -1)"
  printf '%s\n' "${s:-error}"
}
# body <stub output>: the response body of the call (the "end" line).
body() { jq -rsj 'map(select(.event == "end")) | last | .body // empty' <<<"$1" 2>/dev/null; }

# llm_saw <marker>: stub-llm recorded a request whose body contains <marker> (its admin port,
# reachable only from adc-stubs, read with curl in the a2a-caller pod). Markers keep the
# checks apart from other users of the shared stub.
llm_saw() {
  k -n "$S3_STUBS" exec deploy/a2a-caller -- curl -sS --max-time 10 http://stub-llm.adc-stubs.svc:9090/_requests \
    | grep -F -- "$1" >/dev/null
}

# problem_norm <stub output>: "<status> <body without traceId>", the form in which two 404s of
# the proxy must be identical (AC-ENDPOINT-08: byte-identical apart from request ids).
problem_norm() { printf '%s %s\n' "$(status "$1")" "$(body "$1" | sed 's/"traceId":"[0-9a-f]*"//')"; }

# set_sides <endpoint> <internal true|false> <external true|false>: alice saves the Endpoint
# with these flags (everything else unchanged) and waits until ArgoCD has synced the commit.
set_sides() {
  BASE='' api alice GET "/api/v1/endpoints/$1"
  expect_status 200 "GET /api/v1/endpoints/$1" || return 1
  local cur="$API_BODY"
  head_commit alice
  api alice PUT "/api/v1/endpoints/$1" \
    "$(jq -c --arg n "$1" --argjson i "$2" --argjson x "$3" '{metadata: {name: $n}, spec: (.spec + {internal: $i, external: $x})}' <<<"$cur")"
  expect_status 200 "save $1 with internal=$2 external=$3" || { echo "$API_BODY" >&2; return 1; }
  wait_synced "$API_COMMIT"
}

# served <stub output>: the proxy forwarded the call and kagent answered with an A2A result (a
# JSON-RPC 200 with .result, or a webhook 202 with a taskId), whatever the run's outcome.
served() {
  case "$(status "$1")" in
    200) body "$1" | jq -e '.result' >/dev/null 2>&1 ;;
    202) body "$1" | jq -e '.taskId' >/dev/null 2>&1 ;;
    *) return 1 ;;
  esac
}

# answered <stub output> <text>: the agent's part of the A2A result (the task without its
# history, or the message) contains <text>. The history echoes the caller's own message, so it
# is left out.
answered() {
  body "$1" | jq -e --arg x "$2" '(.result.task // .result) | del(.history?) | tostring | contains($x)' >/dev/null 2>&1
}
# task_state <stub output>: the state of the A2A Task in the result (TASK_STATE_...).
task_state() { body "$1" | jq -r '(.result.task // .result) | .status.state // empty' 2>/dev/null; }
task_id() { body "$1" | jq -r '(.result.task // .result) | .id // empty' 2>/dev/null; }
