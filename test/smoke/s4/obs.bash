# shellcheck shell=bash disable=SC2034
# Helpers of the S4 smoke checks (bead adc-bvw.2). Sourced by a check after "$SMOKE_LIB":
#   . "$(dirname "$0")/obs.bash"
#
# S4 reuses the S3 fixture (s3/fixture.bash; Runtime Agent s3-w-s3-stub on Endpoint s3-bearer,
# the run's token in Secret adc-smoke-s3/s3-values). It needs no console login: the Endpoint
# URL is read from the side route, so the install keeps its own values (no overlay). Tempo and
# Loki are queried through the API server's service proxy (kubectl get --raw): no port-forward,
# no credential.
# shellcheck source=SCRIPTDIR/../s3/fixture.bash
. "$(dirname "${BASH_SOURCE[0]}")/../s3/fixture.bash"

OBS_NS=observability
S4_ENDPOINT=s3-bearer

# s4_url: sets URL to the internal URL of s3-w-s3-stub on s3-bearer (hostname and path prefix of
# the side route adc-ep-s3-bearer-internal). Fails, naming slice 3, if the fixture is missing.
s4_url() {
  local route="adc-ep-$S4_ENDPOINT-internal" host prefix
  host="$(k -n "$NAMESPACE" get httproute "$route" -o jsonpath='{.spec.hostnames[0]}' 2>/dev/null || true)"
  prefix="$(k -n "$NAMESPACE" get httproute "$route" -o jsonpath='{.spec.rules[?(@.name=="endpoint")].matches[0].path.value}' 2>/dev/null || true)"
  if [ -z "$host" ] || [ -z "$prefix" ] || ! k -n "$S3_NS" get secret "$S3_VALUES" >/dev/null 2>&1; then
    echo "the S3 fixture is missing (side route $route, Secret $S3_NS/$S3_VALUES): run slice 3 first" >&2
    return 1
  fi
  URL="https://$host$prefix/$S3_AGENT"
}

hex() { od -An -tx1 -N"$1" /dev/urandom | tr -d ' \n'; }

# new_trace: sets TRACE to a fresh trace id and TP to a traceparent header that starts it.
new_trace() {
  TRACE="$(hex 16)"
  TP="traceparent: 00-$TRACE-$(hex 8)-01"
}

# tempo_trace <trace id>: the trace from Tempo (/api/traces/<id>, OTLP JSON) on standard output;
# fails while Tempo does not have it.
tempo_trace() {
  k get --raw "/api/v1/namespaces/$OBS_NS/services/tempo:3200/proxy/api/traces/$1" 2>/dev/null
}

# loki_lines <LogQL stream selector> <text>: the log lines of the last hour in those streams
# that contain <text>, one JSON object per line: {"stream": {labels}, "line": "..."}.
loki_lines() {
  local q
  q="$(jq -rn --arg q "$1 |= \`$2\`" '$q | @uri')"
  k get --raw "/api/v1/namespaces/$OBS_NS/services/loki:3100/proxy/loki/api/v1/query_range?query=$q&since=1h&limit=200" \
    | jq -c '.data.result[] | .stream as $s | .values[] | {stream: $s, line: .[1]}'
}

# spans <trace JSON>: one JSON object per span: {service, namespace, name, kind, attrs}, with the
# resource's service.name and service.namespace and the span's string attributes.
spans() {
  jq -c '.batches[] | ([.resource.attributes[] | {(.key): (.value.stringValue // "")}] | add) as $r
    | .scopeSpans[].spans[]
    | {service: $r["service.name"], namespace: $r["service.namespace"], name, kind,
       attrs: ([.attributes[]? | {(.key): (.value.stringValue // (.value.intValue // "") | tostring)}] | add // {})}' <<<"$1"
}

# call_bearer <traceparent header> <text>: one A2A SendMessage to $URL with the run's s3-bearer
# token and that traceparent only, in the cluster (a2a-caller); prints the stub's JSON lines.
call_bearer() { in_call_tok s3-bearer-tok --no-traceparent -H "$1" -t "$2" "$URL"; }
