#!/usr/bin/env bash
# S4 logs and attribution (docs/10 §6.2 S4; AC-OBS-01 log half, AC-AUDIT-09; FR-150, FR-192,
# NFR-050; bead adc-bvw.2). Two calls on Endpoint s3-bearer (S3 fixture), each with its own trace
# id: one accepted (T1), one with a wrong token (T2, rejected with 401).
#   Loki, T1: the Inbound Auth Proxy's line (adc-system, container proxy) with trace_id T1 names
#     endpoint s3-bearer and runtime_agent s3-w-s3-stub, outcome forwarded; the side Gateway
#     (adc-internal) and adc-ingress access lines carry T1; kagent's controller lines carry T1
#     (what the runtime logs by default: the agent sandbox's own stdout is not a pod log).
#   Tempo, T1: the runtime's spans carry user.id whose principal is endpoint:s3-bearer (the
#     identity the proxy minted; SP-05).
#   Loki, T2: the proxy's line with trace_id T2 names endpoint s3-bearer and is not forwarded.
#   The console recorded nothing for the calls: the GitOps repo's HEAD is unchanged.
# shellcheck source=SCRIPTDIR/../lib.sh
. "$SMOKE_LIB"
# shellcheck source=SCRIPTDIR/obs.bash
. "$(dirname "$0")/obs.bash"

s4_url
head0="$(git ls-remote -- "$GITOPS_REPO" HEAD | cut -f1)"

new_trace; T1="$TRACE"; TP1="$TP"
M="s4l$(hex 4)"
out="$(call_bearer "$TP1" "#script:answer $M")"
[ "$(status "$out")" = 200 ] || { echo "accepted call: $(tail -1 <<<"$out" | cut -c1-600)" >&2; exit 1; }
new_trace; T2="$TRACE"; TP2="$TP"
out="$(in_call --no-traceparent -H 'Authorization: Bearer not-the-token' -H "$TP2" -t "#script:answer $M-x" "$URL")"
[ "$(status "$out")" = 401 ] || { echo "call with a wrong token: got $(status "$out"), want 401" >&2; exit 1; }
echo "accepted trace $T1, rejected trace $T2"

fail=0
# found <what> <selector> <trace id> <jq condition on {stream, line}>: Loki has such a line.
found() {
  local what="$1" sel="$2" id="$3" cond="$4"
  one() { loki_lines "$sel" "$id" | jq -e -s "any(.[]; $cond)" >/dev/null; }
  wait_until 90 one || { echo "Loki has no line: $what ($sel |= $id)" >&2; fail=1; }
}
proxy='{k8s_namespace_name="adc-system", k8s_container_name="proxy"}'
# The proxy's line is JSON: {"msg":"inbound request","trace_id":...,"endpoint":...}.
found "proxy, accepted call on s3-bearer" "$proxy" "$T1" \
  '(.line | fromjson? // {}) as $l | $l.msg == "inbound request" and $l.trace_id == "'"$T1"'" and $l.endpoint == "s3-bearer" and $l.runtime_agent == "s3-w-s3-stub" and $l.outcome == "forwarded"'
found "proxy, rejected call on s3-bearer" "$proxy" "$T2" \
  '(.line | fromjson? // {}) as $l | $l.msg == "inbound request" and $l.trace_id == "'"$T2"'" and $l.endpoint == "s3-bearer" and $l.outcome != "forwarded"'
found "side Gateway adc-internal, route adc-ep-s3-bearer-internal" \
  '{k8s_namespace_name="adc-system", k8s_container_name="agentgateway"}' "$T1" \
  '(.line | contains("gateway=adc-system/adc-internal")) and (.line | contains("route=adc-system/adc-ep-s3-bearer-internal"))'
found "adc-ingress, route s3-w-s3-stub-inbound" \
  '{k8s_namespace_name="adc-system", k8s_container_name="agentgateway"}' "$T1" \
  '(.line | contains("gateway=adc-system/adc-ingress")) and (.line | contains("route=adc-system/s3-w-s3-stub-inbound"))'
found "kagent controller" '{k8s_namespace_name="kagent", k8s_container_name="controller"}' "$T1" \
  '(.line | fromjson? // {}) | .trace_id == "'"$T1"'"'

# user.id = b64url("trusted-proxy:<iss>").b64url("endpoint:<name>") (docs/07 IT-PROXY-23).
b64url_dec() { local s="${1//-/+}"; s="${s//_//}"; while [ $(( ${#s} % 4 )) -ne 0 ]; do s="$s="; done; base64 -d <<<"$s" 2>/dev/null; }
principal() {
  TR="$(tempo_trace "$T1")" || return 1
  U="$(spans "$TR" | jq -r -s 'map(select(.service == "s3-w-s3-stub") | .attrs["user.id"] // empty) | first // empty')"
  [ -n "$U" ]
}
if wait_until 120 principal; then
  got="$(b64url_dec "${U#*.}")"
  [ "$got" = "endpoint:s3-bearer" ] || { echo "runtime span user.id principal: got '$got', want 'endpoint:s3-bearer'" >&2; fail=1; }
else
  echo "trace $T1: no span of s3-w-s3-stub with user.id in Tempo" >&2; fail=1
fi

head1="$(git ls-remote -- "$GITOPS_REPO" HEAD | cut -f1)"
[ "$head0" = "$head1" ] || { echo "the GitOps repo's HEAD moved during the calls ($head0 -> $head1): want no commit" >&2; fail=1; }
exit "$fail"
