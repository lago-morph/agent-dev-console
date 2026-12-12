#!/usr/bin/env bash
# Smoke test of the OTel collector. Prints PASS/FAIL per check; exit 1 on any FAIL.
# From a throw-away pod in namespace adc-smoke-otel: one OTLP/HTTP JSON span to
# otel-collector.otel.svc:4318, a TCP check of 4317, then the span is looked up in
# /data/otel/traces.jsonl through the reader sidecar.
. "$(dirname "$0")/../../lib.sh"
set +e
NS="adc-smoke-otel"
TRACE_ID="$(head -c16 /dev/urandom | od -An -tx1 | tr -d ' \n')"
SPAN_ID="$(head -c8 /dev/urandom | od -An -tx1 | tr -d ' \n')"
NOW="$(date +%s)000000000"
fails=0
check() { if [ "$2" = "$3" ]; then echo "PASS $1"; else echo "FAIL $1 (got '$2', want '$3')"; fails=$((fails+1)); fi; }

body="$(jq -cn --arg t "$TRACE_ID" --arg s "$SPAN_ID" --arg now "$NOW" '{resourceSpans:[{
  resource:{attributes:[{key:"service.name",value:{stringValue:"adc-otel-smoke"}}]},
  scopeSpans:[{scope:{name:"smoke"},spans:[{traceId:$t,spanId:$s,name:"otel-smoke",kind:1,
    startTimeUnixNano:$now,endTimeUnixNano:$now}]}]}]}')"

k create namespace "$NS" --dry-run=client -o yaml | k apply -f - >/dev/null
out="$(k -n "$NS" run otel-smoke --rm -i --restart=Never --quiet --image=curlimages/curl:8.17.0 \
  --command -- sh -c 'curl -sS -o /dev/null -w "%{http_code}" -H "Content-Type: application/json" \
     --data-binary @- http://otel-collector.otel.svc:4318/v1/traces; echo;
     nc -z -w3 otel-collector.otel.svc 4317 && echo grpc-open || echo grpc-closed' <<<"$body" 2>&1)"
check "OTLP/HTTP POST /v1/traces accepted" "$(sed -n 1p <<<"$out")" 200
check "OTLP gRPC port 4317 reachable" "$(sed -n 2p <<<"$out")" grpc-open

found=""
for _ in $(seq 1 15); do
  found="$(k -n otel exec deploy/otel-collector -c reader -- cat /data/otel/traces.jsonl 2>/dev/null \
    | jq -r --arg t "$TRACE_ID" '.resourceSpans[].scopeSpans[].spans[] | select(.traceId==$t) | .name' 2>/dev/null | head -n1)"
  [ -n "$found" ] && break; sleep 2
done
check "span $TRACE_ID in /data/otel/traces.jsonl" "$found" otel-smoke

[ "${KEEP:-0}" = 1 ] || k delete namespace "$NS" --wait=false >/dev/null
[ "$fails" -eq 0 ] && echo "ALL PASS" || { echo "$fails FAILED"; exit 1; }
