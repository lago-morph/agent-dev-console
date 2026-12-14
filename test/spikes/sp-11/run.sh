#!/usr/bin/env bash
# SP-11 (bead adc-6qj.9): does one trace id survive side ingress → Inbound Auth Proxy →
# adc-ingress → kagent → (agent's egress call) adc-egress route → echo-origin?
#   ./run.sh            env up (../wave2/env.sh), cases, span dumps in out/
#   ./run.sh cleanup    env down
# The caller sends a W3C traceparent (a2a-caller does by default). Spans are read from the dev
# OTel collector's file exporter (all of agentgateway's Gateways have the tracing policy
# adc-gateways-tracing; the proxy exports with service.name adc-inbound-proxy; kagent controller
# and the agent runtime export their own spans). echo-origin and stub-llm record the headers they
# received (traceparent included).
set -uo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
source "$HERE/../wave2/env.sh"
[[ "${1:-}" == cleanup ]] && { down; exit 0; }
up || exit 1
mkdir -p "$HERE/out"
token_to_caller
EG=http://adc-egress.adc-system.svc.cluster.local:8080/c/w2-api/echo
HDR='X-ADC-Gateway-Token: kagent-credential-injected'

recs() { "${K[@]}" -n adc-stubs exec deploy/a2a-caller -- curl -s "http://$1.adc-stubs.svc:9090/_requests"; }
# trace ids of the last n records of a stub, from their traceparent header
tp_of() { recs "$1" | python3 -c '
import sys,json
r=json.load(sys.stdin)["requests"][-int(sys.argv[1]):]
for x in r:
  hs=x["headers"]; hs=hs if isinstance(hs,list) else list(hs.items())
  tp=[v for k,v in hs if k.lower()=="traceparent"]
  print(x["method"], x["path"], "traceparent=" + (tp[0] if tp else "absent"))' "$2"; }

call() { # name text  -> prints the trace id sent
  local out="$HERE/out/$1.jsonl"
  caller a2a-caller --bearer-file /tmp/tok --timeout 180 -t "$2" "$INT/ep-bearer/w2-stub" >"$out" 2>&1
  python3 -c '
import sys,json
tid=ans="-"
for l in open(sys.argv[1]):
  d=json.loads(l)
  if d.get("event")=="request": tid=dict((k.lower(),v) for k,v in d["headers"])["traceparent"].split("-")[1]
  if d.get("event")=="end":
    t=((d.get("json") or {}).get("result") or {}).get("task") or {}
    ans=" ".join(p.get("text","") for a in t.get("artifacts",[]) for p in a.get("parts",[]))
print(tid); print(ans.replace("\n"," ")[:400])' "$out"
}

# t1: the agent's tool makes one egress call (curl, as the console's instructions tell it to)
mapfile -t r < <(call t1 "#script:sh 'curl -s -H \"$HDR\" $EG/items/1'")
t1=${r[0]}; echo "OBSERVED t1 trace $t1: agent answer: ${r[1]}"
echo "  echo-origin got: $(tp_of echo-origin 1)"
echo "  stub-llm got (last 2 model calls): $(tp_of stub-llm 2 | tr '\n' ';')"
# t2: what the agent's shell sees of the trace context
mapfile -t r < <(call t2 "#script:sh 'env | grep -i -E \"trace|otel|span\" | sed s/=.*/=.../ ; echo n=\$(env | grep -ic traceparent)'")
echo "OBSERVED t2 trace ${r[0]}: trace-related env names in the agent shell: ${r[1]}"
mapfile -t r < <(call t2b "#script:sh 'echo traceparent-vars=\$(env | grep -ic -E \"^(traceparent|tracestate|baggage|otel_trace_id)\")'")
echo "OBSERVED t2b: env variables carrying the current trace context in the agent shell: ${r[1]}"
# t3: same as t1, but the caller's traceparent is fixed and the agent's curl sends a traceparent of
# the same trace (as if the harness gave the tool the current context): does the egress path
# (Substrate egress → adc-egress → echo-origin) continue it?
t3=$(python3 -c 'import secrets; print(secrets.token_hex(16))')
caller a2a-caller --bearer-file /tmp/tok --timeout 180 -H "traceparent: 00-$t3-$(python3 -c 'import secrets; print(secrets.token_hex(8))')-01" \
  -t "#script:sh 'curl -s -H \"$HDR\" -H \"traceparent: 00-$t3-00000000000000a1-01\" $EG/items/3'" "$INT/ep-bearer/w2-stub" >"$HERE/out/t3.jsonl" 2>&1
echo "OBSERVED t3 trace $t3 (agent curl sends traceparent 00-$t3-00000000000000a1-01):"
echo "  echo-origin got: $(tp_of echo-origin 1)"
sleep 10   # collector batch + file flush
for t in "$t1" "$t3"; do
  spans "$t" >"$HERE/out/spans-$t.txt"
  echo "OBSERVED spans of $t (out/spans-$t.txt):"; sed 's/^/  /' "$HERE/out/spans-$t.txt"
done
# Which trace did the egress call end up in? adc-egress's access log has trace.id per request.
egp=$("${K[@]}" -n "$NS" get pod -l gateway.networking.k8s.io/gateway-name=adc-egress -o name | head -1)
eline=$("${K[@]}" -n "$NS" logs "$egp" --since=5m | grep 'w2-api-echo' | grep 'http.path=/c/w2-api/echo/items/1 ' | tail -1)
echo "OBSERVED adc-egress access log (line of t1's call):"; echo "$eline" | sed 's/^/  /'
for etid in $(echo "$eline" | grep -o 'trace.id=[0-9a-f]*' | cut -d= -f2 | sort -u); do
  spans "$etid" >"$HERE/out/spans-egress-$etid.txt"
  echo "OBSERVED spans of the egress trace $etid:"; sed 's/^/  /' "$HERE/out/spans-egress-$etid.txt"
done
