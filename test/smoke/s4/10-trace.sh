#!/usr/bin/env bash
# S4 trace (docs/10 §6.2 S4; AC-OBS-01 as revised 2026-12-14, 00 §24.1; FR-150, FR-151; bead
# adc-bvw.2): one call through Endpoint s3-bearer to s3-w-s3-stub (S3 fixture), sent with a
# traceparent of trace id T. Tempo returns trace T with the spans of the console's own components
# and those the runtime emits by default:
#   side route   agentgateway span, gateway adc-system/adc-internal, route adc-ep-s3-bearer-internal
#   proxy        service adc-inbound-proxy, server span with adc.endpoint=s3-bearer and
#                adc.runtime_agent=s3-w-s3-stub, and its client span
#   adc-ingress  agentgateway span, gateway adc-system/adc-ingress (the inbound route)
#   kagent       service kagent-controller
#   runtime      service s3-w-s3-stub in service.namespace adc-runtime (the agent: 06 GAP-24):
#                invoke_agent and generate_content (the model call to stub-llm), with
#                gen_ai.conversation.id and a2a.task.id
# Not checked: an egress call in the same trace (removed, 00 §24.1).
# shellcheck source=SCRIPTDIR/../lib.sh
. "$SMOKE_LIB"
# shellcheck source=SCRIPTDIR/obs.bash
. "$(dirname "$0")/obs.bash"

s4_url
new_trace
M="s4t$(hex 4)"
out="$(call_bearer "$TP" "#script:answer $M")"
[ "$(status "$out")" = 200 ] && answered "$out" "$M" || { echo "call on $URL: $(tail -1 <<<"$out" | cut -c1-600)" >&2; exit 1; }
echo "trace $TRACE"

# Every service exports in batches, in no fixed order: wait until all the spans below are in.
WANT=(
  "side route adc-ep-$S4_ENDPOINT-internal on adc-internal"
  '.attrs.gateway == "adc-system/adc-internal" and .attrs.route == "adc-system/adc-ep-s3-bearer-internal"'
  "Inbound Auth Proxy server span for s3-bearer / s3-w-s3-stub"
  '.service == "adc-inbound-proxy" and .kind == "SPAN_KIND_SERVER" and .attrs["adc.endpoint"] == "s3-bearer" and .attrs["adc.runtime_agent"] == "s3-w-s3-stub"'
  "Inbound Auth Proxy client span"
  '.service == "adc-inbound-proxy" and .kind == "SPAN_KIND_CLIENT"'
  "adc-ingress (inbound route of s3-w-s3-stub)"
  '.attrs.gateway == "adc-system/adc-ingress" and .attrs.route == "adc-system/s3-w-s3-stub-inbound"'
  "kagent controller"
  '.service == "kagent-controller"'
  "runtime invoke_agent of s3-w-s3-stub in adc-runtime, with session and task"
  '.service == "s3-w-s3-stub" and .namespace == "adc-runtime" and (.name | startswith("invoke_agent")) and (.attrs["gen_ai.conversation.id"] // "") != "" and (.attrs["a2a.task.id"] // "") != ""'
  "runtime model call (generate_content)"
  '.service == "s3-w-s3-stub" and (.name | startswith("generate_content"))'
)
# missing: prints the description of every wanted span that is not in trace T (none: status 0).
missing() {
  local i miss=0
  TR="$(tempo_trace "$TRACE")" || TR='{"batches":[]}'
  SPANS="$(spans "$TR")"
  for ((i = 0; i < ${#WANT[@]}; i += 2)); do
    jq -e -s "any(.[]; ${WANT[i + 1]})" <<<"$SPANS" >/dev/null || { echo "${WANT[i]}"; miss=1; }
  done
  return "$miss"
}
complete() { missing >/dev/null; }
fail=0
if ! wait_until 120 complete; then
  missing | sed "s/^/trace $TRACE has no span: /" >&2 || true
  echo "spans found: $(jq -r -s 'map("\(.service) \(.name)") | unique | join(", ")' <<<"$SPANS")" >&2
  fail=1
fi
llm_saw "$M" || { echo "stub-llm has no request with $M" >&2; fail=1; }
exit "$fail"
