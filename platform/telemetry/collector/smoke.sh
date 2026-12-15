#!/usr/bin/env bash
# Smoke test of the OpenTelemetry Collector (bead adc-njl.11). Prints PASS/FAIL per check; exit 1
# on any FAIL. OTLP data is sent from a busybox pod in namespace adc-smoke-collector to
# otel-collector.observability.svc.cluster.local:4318; the backends are queried through kubectl
# port-forward. Checks, each with a fresh random id:
#   - DaemonSet otel-collector-agent ready; Service otel-collector serves 4317 and 4318;
#   - an OTLP/HTTP span sent to the collector is found in Tempo by trace id, without its
#     secret-like attributes (api_key on the span, client_secret on the resource) but with the
#     ordinary one next to them;
#   - an OTLP/HTTP log record sent to the collector is found in Loki by its id;
#   - an OTLP/HTTP gauge sent to the collector is returned by Thanos Query;
#   - the latest kagent controller log line and agentgateway controller log line (kubectl logs)
#     are found in Loki (filelog receiver); so are the latest lines of adc-console and the Inbound
#     Auth Proxy (namespace adc-system), when the console is installed;
#   - a throwaway Gateway (ClusterIP AgentgatewayParameters) in namespace adc-smoke-collector:
#     a log line of its proxy is found in Loki and its agentgateway_config_synchronized metric,
#     scraped from :15020, in Thanos. The namespace (Gateway, client pod) is deleted at the end unless KEEP=1.
# Needs curl, jq and od on the host. Test data stays in the backends and expires with retention.
# shellcheck source-path=SCRIPTDIR source=../../lib.sh
. "$(dirname "$0")/../../lib.sh"
set +e
NS=observability
GW_NS=adc-smoke-collector
fails=0
check() { if [ "$2" = "$3" ]; then echo "PASS $1"; else echo "FAIL $1 (got '$2', want '$3')"; fails=$((fails+1)); fi; }
hex() { od -An -tx1 -N"$1" /dev/urandom | tr -d ' \n'; }
pids=()
cleanup() {
  [ "${#pids[@]}" -eq 0 ] || kill "${pids[@]}" 2>/dev/null
  rm -rf "$tmp"
  [ "${KEEP:-0}" = 1 ] || k delete namespace "$GW_NS" --ignore-not-found --wait=true --timeout=120s >/dev/null
}
tmp="$(mktemp -d)"
trap cleanup EXIT

# pf <service> <port>: port-forwards the Service on a free local port and prints that port.
pf() {
  local log="$tmp/pf-$1-$2" port
  k -n "$NS" port-forward "svc/$1" ":$2" >"$log" 2>&1 &
  pids+=("$!")
  for _ in $(seq 1 50); do
    port="$(sed -n 's/^Forwarding from 127.0.0.1:\([0-9]*\) .*/\1/p' "$log" | head -1)"
    [ -n "$port" ] && { echo "$port"; return; }
    sleep 0.2
  done
  echo 0
}
# retry <seconds> <cmd...>: reruns cmd every 3s until it succeeds or the time is up.
retry() { local end=$((SECONDS + $1)); shift; until "$@"; do [ "$SECONDS" -lt "$end" ] || return 1; sleep 3; done; }
# post <path> <json>: OTLP/HTTP JSON to http://otel-collector.observability.svc.cluster.local:4318
# (the address kagent's runtimes use) from the client pod; prints the HTTP status. The collector
# listens on its pod IP only, so a port-forward can't reach it.
post() {
  k -n "$GW_NS" exec client -- wget -S -q -O /dev/null -T 10 --header 'Content-Type: application/json' \
    --post-data "$2" "http://otel-collector.$NS.svc.cluster.local:4318$1" 2>&1 \
    | sed -n 's/^ *HTTP\/[0-9.]* \([0-9]*\).*/\1/p' | tail -1
}

r="$(k -n "$NS" get daemonset otel-collector-agent -o jsonpath='{.status.numberReady}/{.status.desiredNumberScheduled}' 2>/dev/null)"
check "daemonset/otel-collector-agent ready ($r)" "$([ -n "${r%/*}" ] && [ "${r%/*}" != 0 ] && [ "${r%/*}" = "${r#*/}" ] && echo yes)" yes
check "Service otel-collector ports" "$(k -n "$NS" get svc otel-collector -o jsonpath='{.spec.ports[*].port}')" "4317 4318"

# Throwaway Gateway first, so that its proxy runs and is scraped while the OTLP checks run.
k delete namespace "$GW_NS" --ignore-not-found --wait=true --timeout=120s >/dev/null
k apply -f - >/dev/null <<YAML
apiVersion: v1
kind: Namespace
metadata: {name: $GW_NS}
---
apiVersion: agentgateway.dev/v1alpha1
kind: AgentgatewayParameters
metadata: {name: smoke-clusterip, namespace: $GW_NS}
spec:
  service:
    spec: {type: ClusterIP}
---
apiVersion: gateway.networking.k8s.io/v1
kind: Gateway
metadata: {name: smoke-gw, namespace: $GW_NS}
spec:
  gatewayClassName: agentgateway
  infrastructure:
    parametersRef: {group: agentgateway.dev, kind: AgentgatewayParameters, name: smoke-clusterip}
  listeners:
  - {name: http, protocol: HTTP, port: 8080, allowedRoutes: {namespaces: {from: Same}}}
---
apiVersion: v1
kind: Pod
metadata: {name: client, namespace: $GW_NS}
spec:
  restartPolicy: Never
  containers:
  - name: client
    image: $(pin openTelemetryCollector.images.busybox)
    command: [sleep, "600"]
    resources: {requests: {cpu: 5m, memory: 8Mi}, limits: {memory: 32Mi}}
YAML
k -n "$GW_NS" wait --for=condition=Ready pod/client --timeout=120s >/dev/null

loki="$(pf loki 3100)"
tempo="$(pf tempo 3200)"
query="$(pf thanos-query 10902)"
now_ns="$(date +%s%N)"
since_ns=$((now_ns - 3600 * 1000000000))
attr() { printf '{"key":"%s","value":{"stringValue":"%s"}}' "$1" "$2"; }

# Traces: one span with a secret-like attribute on the span and on the resource.
id="$(hex 8)"; trace="$(hex 16)"
code="$(post /v1/traces "{\"resourceSpans\":[{\"resource\":{\"attributes\":[$(attr service.name adc-collector-smoke),$(attr client_secret "cs-$id")]},\"scopeSpans\":[{\"spans\":[{\"traceId\":\"$trace\",\"spanId\":\"$(hex 8)\",\"name\":\"adc-collector-smoke-$id\",\"kind\":1,\"startTimeUnixNano\":\"$now_ns\",\"endTimeUnixNano\":\"$((now_ns + 1000000))\",\"attributes\":[$(attr smoke.id "$id"),$(attr api_key "ak-$id"),$(attr gen_ai.usage.input_tokens 12)]}]}]}]}")"
check "OTLP span accepted by the collector" "$code" 200
tempo_find() { curl -s "http://127.0.0.1:$tempo/api/traces/$trace" >"$tmp/trace.json" && grep -q "adc-collector-smoke-$id" "$tmp/trace.json"; }
check "span found in Tempo by trace id" "$(retry 90 tempo_find && echo found)" found
# absent <pattern...>: "absent" if the span was found and none of the patterns is in it.
absent() { grep -q "adc-collector-smoke-$id" "$tmp/trace.json" || { echo "span missing"; return; }; grep -q "$@" "$tmp/trace.json" && echo present || echo absent; }
check "span attribute api_key absent in Tempo" "$(absent -e api_key -e "ak-$id")" absent
check "resource attribute client_secret absent in Tempo" "$(absent -e client_secret -e "cs-$id")" absent
check "ordinary attributes kept (smoke.id, gen_ai.usage.input_tokens)" \
  "$(grep -q "\"$id\"" "$tmp/trace.json" && grep -q gen_ai.usage.input_tokens "$tmp/trace.json" && echo yes)" yes

# loki_has <LogQL selector> <text>: the text is in a line of the stream(s) within the last hour.
loki_has() {
  curl -s -G "http://127.0.0.1:$loki/loki/api/v1/query_range" --data-urlencode "query=$1 |= \`$2\`" \
    --data-urlencode "start=$since_ns" --data-urlencode limit=5 \
    | jq -e --arg t "$2" '[.data.result[].values[][1] | select(contains($t))] | length > 0' >/dev/null
}

# Logs: one OTLP log record.
id="$(hex 8)"
code="$(post /v1/logs "{\"resourceLogs\":[{\"resource\":{\"attributes\":[$(attr service.name adc-collector-smoke)]},\"scopeLogs\":[{\"logRecords\":[{\"timeUnixNano\":\"$now_ns\",\"severityText\":\"INFO\",\"body\":{\"stringValue\":\"adc collector smoke $id\"},\"attributes\":[$(attr smoke.id "$id")]}]}]}]}")"
check "OTLP log record accepted by the collector" "$code" 200
check "log record found in Loki by id" "$(retry 90 loki_has '{service_name="adc-collector-smoke"}' "adc collector smoke $id" && echo found)" found

# thanos_has <PromQL>: the query returns at least one series.
thanos_has() {
  curl -s -G "http://127.0.0.1:$query/api/v1/query" --data-urlencode "query=$1" \
    | jq -e '.data.result | length > 0' >/dev/null
}

# Metrics: one OTLP gauge.
id="$(hex 8)"
code="$(post /v1/metrics "{\"resourceMetrics\":[{\"resource\":{\"attributes\":[$(attr service.name adc-collector-smoke)]},\"scopeMetrics\":[{\"metrics\":[{\"name\":\"adc_collector_smoke\",\"gauge\":{\"dataPoints\":[{\"timeUnixNano\":\"$(date +%s%N)\",\"asDouble\":1,\"attributes\":[$(attr smoke_id "$id")]}]}}]}]}]}")"
check "OTLP metric accepted by the collector" "$code" 200
check "metric found in Thanos Query" "$(retry 90 thanos_has "adc_collector_smoke{smoke_id=\"$id\"}" && echo found)" found

# filelog: the latest controller log lines, as kubectl shows them, are in Loki. The first 40
# characters of a line hold its nanosecond timestamp.
latest() { k -n "$1" logs "deployment/$2" --tail=1 2>/dev/null | head -c 40; }
line="$(latest kagent kagent-controller)"
check "kagent controller log line found in Loki" \
  "$([ -n "$line" ] && retry 90 loki_has '{k8s_namespace_name="kagent", k8s_container_name="controller"}' "$line" && echo found)" found
line="$(latest agentgateway-system agentgateway)"
check "agentgateway controller log line found in Loki" \
  "$([ -n "$line" ] && retry 90 loki_has '{k8s_namespace_name="agentgateway-system", k8s_container_name="controller"}' "$line" && echo found)" found
# The console's own components (adc-system; S4, bead adc-bvw.1), when the console is installed.
for w in adc-console:console adc-inbound:proxy; do
  if k -n adc-system get "deployment/${w%%:*}" >/dev/null 2>&1; then
    line="$(latest adc-system "${w%%:*}")"
    check "${w%%:*} log line found in Loki" \
      "$([ -n "$line" ] && retry 90 loki_has "{k8s_namespace_name=\"adc-system\", k8s_container_name=\"${w#*:}\"}" "$line" && echo found)" found
  else
    echo "SKIP ${w%%:*} log line (no deployment/${w%%:*} in adc-system)"
  fi
done

# The throwaway Gateway's proxy: logs and :15020 metrics.
k -n "$GW_NS" wait --for=condition=Available deployment/smoke-gw --timeout=120s >/dev/null
check "throwaway Gateway proxy Available" \
  "$(k -n "$GW_NS" get deployment smoke-gw -o jsonpath='{.status.conditions[?(@.type=="Available")].status}')" True
gw_line() { line="$(latest "$GW_NS" smoke-gw)"; [ -n "$line" ]; }
retry 30 gw_line
check "agentgateway proxy log line found in Loki" \
  "$([ -n "$line" ] && retry 90 loki_has "{k8s_namespace_name=\"$GW_NS\", k8s_container_name=\"agentgateway\"}" "$line" && echo found)" found
check "agentgateway proxy metric (:15020) found in Thanos" \
  "$(retry 120 thanos_has "agentgateway_config_synchronized{namespace=\"$GW_NS\", gateway=\"smoke-gw\"}" && echo found)" found

if [ "$fails" -eq 0 ]; then echo "ALL PASS"; else echo "$fails FAILED"; exit 1; fi
