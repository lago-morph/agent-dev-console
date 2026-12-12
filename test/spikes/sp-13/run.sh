#!/usr/bin/env bash
# SP-13 (06 GAP-25): which attribute names agentgateway v1.8.1 puts on its OTLP trace spans and
# its stdout access-log lines (route, rule sectionName, backend, status, error, agent identity),
# and what CEL-added attributes can supply for attributing egress telemetry to a Connection.
#
# Idempotent. Prints PASS/FAIL/OBSERVED per case. Three telemetry phases are applied in turn to
# the spike's own Gateway (manifests/telemetry-{plain,otel,attrs}.yaml); each sends the same
# requests with its own W3C traceparent and reads (a) the gateway pod's log and (b) the spans with
# that traceId from the shared collector file (never truncated). Raw evidence in out/ (gitignored).
# CLEANUP=1 deletes everything at the end; CLEANUP_ONLY=1 deletes and exits.
# Needs: dev cluster, adc-stubs (echo-origin, a2a-caller), otel collector, adc-system/adc-private-ca.
set -uo pipefail
cd "$(dirname "$0")"
K="kubectl --context kind-agent-dev-console-dev"
NS=spike-sp13
GW=http://sp13-egress.$NS.svc:8080
X="$K -n adc-stubs exec deploy/a2a-caller --"
OUT=out; mkdir -p $OUT
fails=0
pass() { echo "PASS     $*"; }
fail() { echo "FAIL     $*"; fails=$((fails+1)); }
obs()  { echo "OBSERVED $*"; }

cleanup() {
  $K delete -f manifests/telemetry-plain.yaml --ignore-not-found >/dev/null
  $K delete -f manifests/base.yaml --ignore-not-found --wait=true >/dev/null
  echo "cleaned up namespace $NS"
}
[ "${CLEANUP_ONLY:-0}" = 1 ] && { cleanup; exit 0; }

# --- setup ---------------------------------------------------------------------------------
$K apply -f manifests/base.yaml >/dev/null
$K -n adc-system get cm adc-private-ca -o json \
  | jq --arg ns $NS '{apiVersion,kind,data,metadata:{name:.metadata.name,namespace:$ns}}' \
  | $K apply -f - >/dev/null
$K -n $NS wait --for=condition=Programmed gateway/sp13-egress --timeout=120s >/dev/null
$K -n $NS rollout status deploy/sp13-egress --timeout=120s >/dev/null

TA=sp13TokenAgentA_4c1e   # raw Secret value (06 §2.4 layout)
TB=sp13TokenAgentB_8d2f   # JSON Secret value with metadata.agent
# case name | method | path | token | expected status
CASES="ok-raw-key|GET|/c/sp13-conn/echo/alpha/x|$TA|200
ok-json-key|GET|/c/sp13-conn/echo/alpha/x|$TB|200
ok-rule2|POST|/c/sp13-conn/echo/beta/y|$TB|200
bad-key|GET|/c/sp13-conn/echo/alpha/x|wrong|401
no-key|GET|/c/sp13-conn/echo/alpha/x||401
method-miss|POST|/c/sp13-conn/echo/alpha/x|$TA|404
path-miss|GET|/c/sp13-nothing/x|$TA|404
upstream-down|GET|/c/sp13-dead/down/z|$TA|503
unnamed-rule|GET|/c/sp13-unnamed/echo/q||200"

# span attribute map for one traceId: kind(2=server,3=client) name status attrs, one JSON per span
spans() { # $1 file $2 traceId
  jq -c --arg t "$2" '.resourceSpans[] | . as $rs | .scopeSpans[] | .spans[] | select(.traceId==$t)
    | {service: ([$rs.resource.attributes[]|select(.key=="service.name")|.value.stringValue][0]),
       kind, name, spanId, parentSpanId, status, attrs: ([.attributes[]|{(.key):(.value|to_entries[0].value)}]|add)}' "$1"
}

run_phase() { # $1 phase name
  local ph=$1 since
  $K apply -f manifests/telemetry-$ph.yaml >/dev/null
  sleep 8   # xDS push
  since=$(date -u +%Y-%m-%dT%H:%M:%SZ)
  : > $OUT/$ph-traceids
  while IFS='|' read -r name method path token want; do
    tid=$(openssl rand -hex 16)
    psid=$(openssl rand -hex 8)
    hdrs=(-H "traceparent: 00-$tid-$psid-01")
    [ -n "$token" ] && hdrs+=(-H "X-ADC-Gateway-Token: $token")
    code=$($X curl -s -o /dev/null -w '%{http_code}' -X "$method" "${hdrs[@]}" "$GW$path?m=sp13-$ph-$name")
    echo "$name $tid $code $want $psid" >> $OUT/$ph-traceids
  done <<< "$CASES"
  sleep 12  # batch export to the collector + file exporter flush
  $K -n $NS logs deploy/sp13-egress --since-time="$since" > $OUT/$ph-gateway.log
  $K -n otel exec deploy/otel-collector -c reader -- cat /data/otel/traces.jsonl > $OUT/collector-traces.jsonl
  : > $OUT/$ph-spans.jsonl
  while read -r name tid code want psid; do
    [ "$code" = "$want" ] && pass "[$ph] $name: status $code" || fail "[$ph] $name: status $code, expected $want"
    spans $OUT/collector-traces.jsonl "$tid" | jq -c --arg c "$name" '. + {case: $c}' >> $OUT/$ph-spans.jsonl
    line=$(grep -F "$tid" $OUT/$ph-gateway.log | head -1 || true)
    echo "$name $line" >> $OUT/$ph-log-lines
  done < $OUT/$ph-traceids
}

rm -f $OUT/*-log-lines
for ph in plain otel attrs; do run_phase $ph; done

# --- checks ------------------------------------------------------------------------------
srv() { jq -c --arg c "$2" 'select(.case==$c and .kind==2)' $OUT/$1-spans.jsonl | head -1; }
cli() { jq -c --arg c "$2" 'select(.case==$c and .kind==3)' $OUT/$1-spans.jsonl | head -1; }
logl() { grep "^$2 " $OUT/$1-log-lines | cut -d' ' -f2-; }
tid_of() { awk -v c="$2" '$1==c{print $2}' $OUT/$1-traceids; }

# 1. caller traceparent is continued (span traceId = ours) and the server span has a parent
s=$(srv plain ok-raw-key)
[ -n "$s" ] && pass "trace: server span found under the caller's traceId (traceparent honoured)" \
  || fail "trace: no span with the caller's traceId"
psid=$(awk '$1=="ok-raw-key"{print $5}' $OUT/plain-traceids)
[ "$(jq -r .parentSpanId <<<"$s")" = "$psid" ] && pass "trace: server span parentSpanId = caller's span id $psid" \
  || fail "trace: server span parent $(jq -r .parentSpanId <<<"$s") != caller's $psid"
c=$(cli plain ok-raw-key)
[ "$(jq -r .parentSpanId <<<"$c")" = "$(jq -r .spanId <<<"$s")" ] && pass "trace: client (upstream) span is a child of the server span" \
  || fail "trace: client span parent mismatch"
# traceparent sent upstream (echo-origin record of this request; records are shared, read only)
up=$($X curl -s http://echo-origin.adc-stubs.svc:9090/_requests | jq -r --arg m "m=sp13-plain-ok-raw-key" \
  '[.requests[]|select(.target|endswith($m))][-1].headers // [] | map(select(.[0]|ascii_downcase=="traceparent"))[0][1] // "ABSENT"')
obs "traceparent received by echo-origin: $up (trace $(tid_of plain ok-raw-key), client span $(jq -r .spanId <<<"$c"))"
obs "server span name (plain/ok-raw-key): $(jq -r .name <<<"$s")"
obs "server span attribute keys (plain): $(jq -r '.attrs|keys|join(",")' <<<"$s")"
obs "client span (plain/ok-raw-key): $(cli plain ok-raw-key | jq -c '{name, attrs}')"

# 2. route / rule / gateway / listener / endpoint / status names on span and log
for k in gateway listener route route_rule endpoint http.response.status_code; do
  v=$(jq -r --arg k "$k" '.attrs[$k] // "ABSENT"' <<<"$s")
  [ "$v" != ABSENT ] && pass "span attr $k = $v" || fail "span attr $k absent"
done
l=$(logl plain ok-raw-key)
for k in gateway listener route route_rule endpoint http.status trace.id; do
  grep -qE "(^| )$k=" <<<"$l" && pass "log field $k present: $(grep -oE "(^| )$k=[^ ]+" <<<"$l" | tr -d ' ')" \
    || fail "log field $k absent"
done
obs "plain log line ok-raw-key: $l"

# 3. rule name per rule; unnamed rule
obs "route_rule ok-rule2 span=$(srv plain ok-rule2 | jq -r '.attrs.route_rule // "ABSENT"') log=$(logl plain ok-rule2 | grep -oE 'route_rule=[^ ]+' || echo ABSENT)"
obs "route_rule unnamed-rule span=$(srv plain unnamed-rule | jq -r '.attrs.route_rule // "ABSENT"') log=$(logl plain unnamed-rule | grep -oE 'route_rule=[^ ]+' || echo ABSENT)"

# 4. failures: status, error.type/reason, span status
for c in bad-key no-key method-miss path-miss upstream-down; do
  obs "[$c] span: $(srv plain $c | jq -c '{name, status, route: .attrs.route, rule: .attrs.route_rule, code: .attrs["http.response.status_code"], err: .attrs["error.type"], reason: .attrs.reason}')"
  obs "[$c] log: $(logl plain $c | sed -E 's/^[^ ]+\t[a-z]+\t//')"
done

# 5. agent identity without CEL: is anything identifying the key/agent emitted?
for c in ok-raw-key ok-json-key; do
  grep -qiE 'sp13-agent-[ab]|apikey|api_key|api\.key' <<<"$(logl plain $c) $(srv plain $c)" \
    && fail "[$c] unexpected agent/api-key field present without added attributes" \
    || pass "[$c] no agent / API-key identity in built-in span or log fields (needs CEL + key metadata)"
done

# 6. preset Otel access log
obs "otel-preset log line ok-raw-key: $(logl otel ok-raw-key)"
obs "otel-preset log line bad-key: $(logl otel bad-key)"

# 7. CEL-added attributes
for c in ok-raw-key ok-json-key bad-key path-miss upstream-down unnamed-rule; do
  obs "[attrs/$c] span adc.*: $(srv attrs $c | jq -c '.attrs|with_entries(select(.key|startswith("adc.")))')"
  obs "[attrs/$c] log adc.*: $(logl attrs $c | grep -oE 'adc\.[a-z.]+=("[^"]*"|\{[^}]*\}|[^ ]+)' | tr '\n' ' ')"
done
a=$(srv attrs ok-json-key | jq -r '.attrs["adc.agent"] // "ABSENT"')
[ "$a" = sp13-agent-b ] && pass "agent identity via API-key metadata on span: adc.agent=$a" || fail "adc.agent on span = $a"
a=$(srv attrs ok-raw-key | jq -r '.attrs["adc.agent"] // "ABSENT"')
obs "raw Secret value (no metadata): span adc.agent=$a"
r=$(srv attrs ok-raw-key | jq -r '.attrs["adc.rule"] // "ABSENT"')
[ "$r" = r-aaa111 ] && pass "CEL proxy.route.rule = $r" || fail "CEL proxy.route.rule = $r"
b=$(srv attrs ok-raw-key | jq -r '.attrs["adc.backend"] // "ABSENT"')
obs "CEL backend.name = $b"

echo "failures: $fails"
[ "${CLEANUP:-0}" = 1 ] && cleanup
exit $fails
