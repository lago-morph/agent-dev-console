#!/usr/bin/env bash
# Smoke test of the telemetry backends (bead adc-njl.10). Prints PASS/FAIL per check; exit 1 on
# any FAIL. Checks: Loki, Tempo, Thanos Receive (router, ingestor) and Thanos Query ready; then,
# through kubectl port-forward to their Services, each with a fresh random id:
#   - a log line pushed to Loki (/loki/api/v1/push) is found by a LogQL query (query_range);
#   - a span sent OTLP/HTTP to Tempo (:4318/v1/traces) is found by trace id (:3200/api/traces);
#   - a sample remote-written to Thanos Receive (:19291/api/v1/receive, protobuf + snappy) is
#     returned by a Thanos Query instant query (:10902/api/v1/query).
# The test data stays in the backends (no delete API); it is tiny and expires with retention.
# shellcheck source-path=SCRIPTDIR source=../../lib.sh
. "$(dirname "$0")/../../lib.sh"
set +e
NS=observability
fails=0
check() { if [ "$2" = "$3" ]; then echo "PASS $1"; else echo "FAIL $1 (got '$2', want '$3')"; fails=$((fails+1)); fi; }
hex() { od -An -tx1 -N"$1" /dev/urandom | tr -d ' \n'; }
pids=()
cleanup() { [ "${#pids[@]}" -eq 0 ] || kill "${pids[@]}" 2>/dev/null; rm -rf "$tmp"; }
tmp="$(mktemp -d)"
trap cleanup EXIT

# pf <service> <port>: port-forwards the Service on a free local port and prints that port.
pf() {
  local log="$tmp/pf-$1-$2" port i
  k -n "$NS" port-forward "svc/$1" ":$2" >"$log" 2>&1 &
  pids+=("$!")
  for _ in $(seq 1 50); do
    port="$(sed -n 's/^Forwarding from 127.0.0.1:\([0-9]*\) .*/\1/p' "$log" | head -1)"
    [ -n "$port" ] && { echo "$port"; return; }
    sleep 0.2
  done
  echo 0
}
# retry <seconds> <cmd...>: reruns cmd every 2s until it succeeds or the time is up.
retry() { local end=$((SECONDS + $1)); shift; until "$@"; do [ "$SECONDS" -lt "$end" ] || return 1; sleep 2; done; }

ready() { k -n "$NS" get "$1" -o jsonpath='{.status.readyReplicas}/{.spec.replicas}' 2>/dev/null; }
for w in statefulset/loki statefulset/tempo statefulset/thanos-receive-ingestor \
         deployment/thanos-receive-router deployment/thanos-query; do
  r="$(ready "$w")"
  check "$w ready ($r)" "$([ -n "${r%/*}" ] && [ "${r%/*}" = "${r#*/}" ] && echo yes)" yes
done

# Loki: push one line, find it with LogQL.
id="$(hex 8)"
loki="$(pf loki 3100)"
now_ns="$(date +%s%N)"
code="$(curl -s -o /dev/null -w '%{http_code}' -H 'Content-Type: application/json' \
  --data "{\"streams\":[{\"stream\":{\"job\":\"adc-smoke\",\"smoke_id\":\"$id\"},\"values\":[[\"$now_ns\",\"adc smoke line $id\"]]}]}" \
  "http://127.0.0.1:$loki/loki/api/v1/push")"
check "Loki push accepted" "$code" 204
loki_find() {
  curl -s -G "http://127.0.0.1:$loki/loki/api/v1/query_range" --data-urlencode "query={smoke_id=\"$id\"}" \
    --data-urlencode "start=$((now_ns - 60000000000))" | grep -q "adc smoke line $id"
}
check "Loki LogQL finds the pushed line" "$(retry 60 loki_find && echo found)" found

# Tempo: send one span over OTLP/HTTP (JSON), get it back by trace id.
trace="$(hex 16)"
tempo_otlp="$(pf tempo 4318)"
tempo_api="$(pf tempo 3200)"
start_ns="$(date +%s%N)"
code="$(curl -s -o /dev/null -w '%{http_code}' -H 'Content-Type: application/json' --data \
  "{\"resourceSpans\":[{\"resource\":{\"attributes\":[{\"key\":\"service.name\",\"value\":{\"stringValue\":\"adc-smoke\"}}]},\"scopeSpans\":[{\"spans\":[{\"traceId\":\"$trace\",\"spanId\":\"$(hex 8)\",\"name\":\"adc-smoke-$trace\",\"kind\":1,\"startTimeUnixNano\":\"$start_ns\",\"endTimeUnixNano\":\"$((start_ns + 1000000))\"}]}]}]}" \
  "http://127.0.0.1:$tempo_otlp/v1/traces")"
check "Tempo OTLP span accepted" "$code" 200
tempo_find() { curl -s "http://127.0.0.1:$tempo_api/api/traces/$trace" | grep -q "adc-smoke-$trace"; }
check "Tempo finds the span by trace id" "$(retry 90 tempo_find && echo found)" found

# Thanos: remote-write one sample adc_smoke_test{smoke_id="<id>"} = 1 at now, then query it.
# The WriteRequest protobuf is built by hand (all lengths < 128, so one-byte varints) and framed
# as a snappy block of a single literal, which every snappy decoder accepts.
id="$(hex 8)"
ts_ms="$(( $(date +%s%N) / 1000000 ))"
varint() { local n="$1" out=""; while [ "$n" -ge 128 ]; do out+="$(printf '%02x' $(( (n & 127) | 128 )))"; n=$((n >> 7)); done; printf '%s%02x' "$out" "$n"; }
str() { printf '%s' "$1" | od -An -tx1 | tr -d ' \n'; }
field() { printf '%s%02x%s' "$1" $(( ${#2} / 2 )) "$2"; }   # tag, length (hex/2), payload hex
label() { field 0a "$(field 0a "$(str "$1")")$(field 12 "$(str "$2")")"; }
sample="09000000000000f03f10$(varint "$ts_ms")"                 # value 1.0 (double LE), timestamp
series="$(label __name__ adc_smoke_test)$(label smoke_id "$id")$(field 12 "$sample")"
req="$(field 0a "$series")"
len=$(( ${#req} / 2 ))
body="$(printf '%02x' "$len")$(if [ "$len" -le 60 ]; then printf '%02x' $(( (len - 1) << 2 )); else printf 'f0%02x' $((len - 1)); fi)$req"
esc=""; for ((i = 0; i < ${#body}; i += 2)); do esc+="\\x${body:i:2}"; done
printf '%b' "$esc" >"$tmp/write.bin"
recv="$(pf thanos-receive-router 19291)"
code="$(curl -s -o "$tmp/write.out" -w '%{http_code}' -H 'Content-Type: application/x-protobuf' \
  -H 'Content-Encoding: snappy' -H 'X-Prometheus-Remote-Write-Version: 0.1.0' \
  --data-binary "@$tmp/write.bin" "http://127.0.0.1:$recv/api/v1/receive")"
check "Thanos Receive remote write accepted" "$code" 200
query="$(pf thanos-query 10902)"
thanos_find() {
  curl -s -G "http://127.0.0.1:$query/api/v1/query" --data-urlencode "query=adc_smoke_test{smoke_id=\"$id\"}" \
    | grep -q "\"smoke_id\":\"$id\".*\"value\":\[[0-9.]*,\"1\"\]"
}
check "Thanos Query returns the remote-written sample" "$(retry 90 thanos_find && echo found)" found

if [ "$fails" -eq 0 ]; then echo "ALL PASS"; else echo "$fails FAILED"; exit 1; fi
