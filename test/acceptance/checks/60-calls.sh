#!/usr/bin/env bash
# Calls through Endpoints (docs/10 §7 item 4; bead adc-cqp.3), on the S3 fixture
# (test/smoke/s3/fixture.bash; run slice 3 first, before cleanup-s3.sh):
#   AC-ENDPOINT-31 (standard install): one sync SendMessage each on s3-bearer and s3-open, and one
#     valid webhook delivery on s3-hook, on the internal side (a2a-caller / hook-sender in the
#     cluster) and on the external side (this host, through the tunnel), each with a fresh
#     traceparent. For every call Tempo shows the Inbound Auth Proxy's server span, then
#     adc-ingress's span on the agent's inbound route, then the Runtime Agent's invoke_agent
#     span (in this order of start time); Loki has exactly one proxy line (forwarded) and exactly
#     one adc-ingress access line with the call's trace id. (Direct calls that skip the hops are
#     refused by the NetworkPolicies, AC-INVOKE-21, platform/netpol smoke.)
#   AC-ENDPOINT-35: the four A2A 1.0 methods are served (s3/40-calls); here: SendMessage with
#     returnImmediately and a push-notification config (an https URL: kagent refuses http) is
#     accepted (a Task comes back; the callback itself is the MVP-should clause, not checked); the
#     pre-1.0 name message/send gets JSON-RPC "method not found" (-32601) and starts no run
#     (stub-llm sees no request with its marker); no pre-1.0 method name or "blocking" in the
#     console texts and documents (web/src without tests, api/openapi.yaml, docs/install).
#   AC-MODEL-14 (request part): the fixture's Model s3-stub sets only maxTokens; the inference
#     requests of a sync and a streaming call carry none of temperature, top_p, top_k.
# shellcheck source=SCRIPTDIR/../../smoke/lib.sh
. "$SMOKE_LIB"
# shellcheck source=SCRIPTDIR/../acc.bash
. "$(dirname "$0")/../acc.bash"
# shellcheck source=SCRIPTDIR/../../smoke/s3/fixture.bash
. "$ACC_ROOT/test/smoke/s3/fixture.bash"
# shellcheck source=SCRIPTDIR/../../smoke/s4/obs.bash
. "$ACC_ROOT/test/smoke/s4/obs.bash"

k -n "$S3_NS" get secret "$S3_VALUES" >/dev/null 2>&1 || { echo "the S3 fixture is missing: run slice 3 first" >&2; exit 1; }
login bob
s3_urls
wait_until 120 ext_resolve "$BASE_EXT" || { echo "no public address for $BASE_EXT" >&2; exit 1; }
M="acc$(smoke_suffix)"
fail=0
bad() { echo "$1" >&2; fail=1; }

# ---- AC-ENDPOINT-31 -------------------------------------------------------------------------
# ordered_spans <trace id>: one JSON object per span with its start time.
ordered_spans() {
  jq -c '.batches[] | ([.resource.attributes[] | {(.key): (.value.stringValue // "")}] | add) as $r
    | .scopeSpans[].spans[]
    | {service: $r["service.name"], name, kind, start: (.startTimeUnixNano | tonumber),
       attrs: ([.attributes[]? | {(.key): (.value.stringValue // (.value.intValue // "") | tostring)}] | add // {})}' <<<"$1"
}
hops() { # <trace id> <endpoint>: proxy server span < adc-ingress span < runtime span
  local tr
  tr="$(tempo_trace "$1")" || return 1
  ordered_spans "$tr" | jq -e -s --arg e "$2" --arg a "$S3_AGENT" '
    (map(select(.service == "adc-inbound-proxy" and .kind == "SPAN_KIND_SERVER" and .attrs["adc.endpoint"] == $e)) | map(.start) | min) as $p
    | (map(select(.attrs.gateway == "adc-system/adc-ingress" and .attrs.route == "adc-system/\($a)-inbound")) | map(.start) | min) as $i
    | (map(select(.service == $a and (.name | startswith("invoke_agent")))) | map(.start) | min) as $r
    | $p != null and $i != null and $r != null and $p < $i and $i < $r' >/dev/null
}
one_line() { # <selector> <trace id> <jq condition>: Loki has exactly one such line
  local n
  n="$(loki_lines "$1" "$2" | jq -s "map(select($3)) | length")"
  [ "$n" = 1 ]
}
proxy_sel='{k8s_namespace_name="adc-system", k8s_container_name="proxy"}'
agw_sel='{k8s_namespace_name="adc-system", k8s_container_name="agentgateway"}'
path31() { # <what> <endpoint> <want status> <caller...>: the call, then its two hops
  local what="$1" e="$2" want="$3" out t; shift 3
  new_trace; t="$TRACE"
  out="$("$@")"
  [ "$(status "$out")" = "$want" ] || { bad "AC-ENDPOINT-31 $what: got $(status "$out"), want $want: $(tail -1 <<<"$out" | cut -c1-300)"; return 0; }
  wait_until 120 hops "$t" "$e" || bad "AC-ENDPOINT-31 $what: trace $t has not proxy -> adc-ingress -> $S3_AGENT in this order"
  p() { one_line "$proxy_sel" "$t" '(.line | fromjson? // {}) | .msg == "inbound request" and .trace_id == "'"$t"'" and .outcome == "forwarded"'; }
  i() { one_line "$agw_sel" "$t" '.line | contains("gateway=adc-system/adc-ingress")'; }
  wait_until 90 p || bad "AC-ENDPOINT-31 $what: Loki has not exactly one forwarded proxy line for trace $t"
  wait_until 90 i || bad "AC-ENDPOINT-31 $what: Loki has not exactly one adc-ingress line for trace $t"
  echo "AC-ENDPOINT-31 $what: trace $t"
}
T() { printf 'traceparent: 00-%s-%s-01' "$TRACE" "$(hex 8)"; }
hookbody() { printf '#script:answer %s' "$1"; }
path31 "internal bearer" s3-bearer 200 eval 'in_call_tok s3-bearer-tok --no-traceparent -H "$(T)" -t "#script:answer $M-ib" "$URL_INT_BEARER"'
path31 "internal open" s3-open 200 eval 'in_call --no-traceparent -H "$(T)" -t "#script:answer $M-io" "$URL_INT_OPEN"'
path31 "internal webhook" s3-hook 202 eval 'in_hook s3-hook-sec valid "$URL_INT_HOOK" --no-traceparent -H "$(T)" --content-type text/plain --body "$(hookbody "$M-ih")"'
path31 "external bearer" s3-bearer 200 eval 'ext_call_tok s3-bearer-tok --no-traceparent -H "$(T)" -t "#script:answer $M-xb" "$URL_EXT_BEARER"'
path31 "external open" s3-open 200 eval 'ext_call --no-traceparent -H "$(T)" -t "#script:answer $M-xo" "$URL_EXT_OPEN"'
path31 "external webhook" s3-hook 202 eval 'ext_hook s3-hook-sec valid "$URL_EXT_HOOK" --no-traceparent -H "$(T)" --content-type text/plain --body "$(hookbody "$M-xh")"'

# ---- AC-ENDPOINT-35 -------------------------------------------------------------------------
out="$(in_call_tok s3-bearer-tok --return-immediately --push-url "https://echo-origin.$S3_STUBS.svc.cluster.local/cb-$M" \
  -t "#script:answer $M-push" "$URL_INT_BEARER")"
[ "$(status "$out")" = 200 ] && [ -n "$(task_id "$out")" ] \
  || bad "AC-ENDPOINT-35: SendMessage with a push-notification config: $(tail -1 <<<"$out" | cut -c1-300)"
out="$(in_call_tok s3-bearer-tok -m message/send -t "#script:answer $M-pre" "$URL_INT_BEARER")"
code="$(body "$out" | jq -r '.error.code // empty' 2>/dev/null || true)"
[ "$code" = -32601 ] || bad "AC-ENDPOINT-35: message/send answered $(status "$out") $(body "$out" | cut -c1-300), want JSON-RPC error -32601"
seen() { llm_saw "$M-push"; }
wait_until 90 seen || bad "AC-ENDPOINT-35: the returnImmediately task never reached stub-llm"
! llm_saw "$M-pre" || bad "AC-ENDPOINT-35: message/send started a run"
hits="$(cd "$ACC_ROOT" && grep -rn -i -E 'message/send|message/stream|tasks/get|tasks/cancel|blocking' \
  web/src api/openapi.yaml docs/install --exclude='*.test.ts' --exclude='*.test.tsx' || true)"
[ -z "$hits" ] || bad "AC-ENDPOINT-35: pre-1.0 names in the console texts: $hits"

# ---- AC-MODEL-14 (requests) -----------------------------------------------------------------
in_call_tok s3-bearer-tok -t "#script:answer $M-m14" "$URL_INT_BEARER" >/dev/null
in_call_tok s3-bearer-tok -m SendStreamingMessage -t "$(printf '#script:stream 3 100\n%s-m14s' "$M")" "$URL_INT_BEARER" >/dev/null
reqs() {
  k -n "$S3_STUBS" exec deploy/a2a-caller -- curl -sS --max-time 10 http://stub-llm.adc-stubs.svc:9090/_requests \
    | jq -c --arg m "$M-m14" '[.requests[] | select((.body // "") | contains($m)) | .body | fromjson?]'
}
two() { [ "$(reqs | jq length)" -ge 2 ]; }
if wait_until 90 two; then
  set_keys="$(reqs | jq -c '[.[] | keys[] | select(. == "temperature" or . == "top_p" or . == "top_k")] | unique')"
  [ "$set_keys" = '[]' ] || bad "AC-MODEL-14: inference requests of s3-stub carry $set_keys"
else
  bad "AC-MODEL-14: stub-llm has not two requests with $M-m14"
fi
exit "$fail"
