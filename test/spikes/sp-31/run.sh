#!/usr/bin/env bash
# SP-31 (bead adc-6qj.23): do the path remainder and the query reach agentgateway (adc-ingress)
# byte for byte through side ingress and the Inbound Auth Proxy, and what does kagent receive?
#   ./run.sh            env up (../wave2/env.sh), all cases, PASS/FAIL/OBSERVED lines
#   ./run.sh cleanup    env down
# Client: a2a-caller (sends the target byte for byte). Observer for "what agentgateway forwards
# without a rewrite": agent-recorder behind adc-ingress (route recorder-stub-inbound of the dev
# deployment, no rewrite, any method = variant R). Observer for "what adc-ingress received":
# its access log (http.path). kagent hop: Runtime Agent w2-stub behind the 06 §6.3 rewrite.
set -uo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
source "$HERE/../wave2/env.sh"
[[ "${1:-}" == cleanup ]] && { down; exit 0; }
up || exit 1
mkdir -p "$HERE/out"; : >"$HERE/out/kagent-cases.jsonl"
token_to_caller

rec() { "${K[@]}" -n adc-stubs exec deploy/a2a-caller -- curl -s "http://agent-recorder.adc-stubs.svc:9090/_requests?since=$1"; }
last_seq() { rec 0 | python3 -c 'import sys,json; r=json.load(sys.stdin)["requests"]; print(r[-1]["seq"] if r else 0)'; }
ingress_pod=$("${K[@]}" -n "$NS" get pod -l gateway.networking.k8s.io/gateway-name=adc-ingress -o name | head -1)

# case <name> <base> <endpoint> <target after /<e>/recorder-stub> <http method>
case_r() {
  local name=$1 base=$2 ep=$3 rest=$4 meth=$5 seq auth=() body=()
  [[ $ep == ep-bearer ]] && auth=(--bearer-file /tmp/tok)
  [[ $meth == GET ]] && body=(--http-method GET --no-body)
  local sent="/$ep/recorder-stub$rest"
  seq=$(last_seq)
  local since; since=$(date -u +%Y-%m-%dT%H:%M:%SZ)
  local resp; resp=$(caller a2a-caller "${auth[@]}" "${body[@]}" -t sp31 "$base$sent" 2>&1)
  local status; status=$(echo "$resp" | python3 -c 'import sys,json
for l in sys.stdin:
  try: d=json.loads(l)
  except Exception: continue
  if d.get("event")=="response": print(d["status"]); break' )
  sleep 1
  local got; got=$(rec "$seq" | python3 -c 'import sys,json; r=json.load(sys.stdin)["requests"]; print(" | ".join(x["method"]+" "+x["target"] for x in r) or "-")')
  local alog; alog=$("${K[@]}" -n "$NS" logs "$ingress_pod" --since-time="$since" 2>/dev/null | grep -o 'http.path=[^ ]*' | tr '\n' ' ')
  echo "$name|$meth $sent|$status|$got|$alog" >>"$HERE/out/cases.txt"
  if [[ "$got" == "$meth $sent" ]]; then echo "PASS $name: sent $meth $sent -> status $status; recorder got $got; adc-ingress log $alog"
  else echo "FAIL $name: sent $meth $sent -> status $status; recorder got $got; adc-ingress log $alog"; fi
}
: >"$HERE/out/cases.txt"
for side in internal:$INT external:$EXT; do
  s=${side%%:*}; b=${side#*:}
  case_r "r1-$s" "$b" ep-open '/x/%2F?b=2&a=1' POST
  case_r "r2-$s" "$b" ep-bearer '/a%2Fb/%7Euser/x;y?q=a%20b&q=c&empty=&Z=1' POST
  case_r "r3-$s" "$b" ep-open '/deep/path/' POST
  case_r "r4-$s" "$b" ep-open '/.well-known/agent-card.json?v=1' GET
  case_r "r5-$s" "$b" ep-open '/tasks/42?x=1&y=2' POST
  case_r "r6-$s" "$b" ep-open '' POST
  case_r "r7-$s" "$b" ep-open '?' POST
  case_r "r8-$s" "$b" ep-open '/a/../b/./c//d?%41=%zz&a+b' POST
  case_r "r9-$s" "$b" ep-open '/%E2%82%AC/%c3%a9?k=%e2%82%ac' POST
done
# Same over the side Gateways' https listeners (private CA; -k: no hostname on the dev listeners).
"${K[@]}" -n spike-w2 exec deploy/w2-caller -c a2a-caller -- true
case_https() { local name=$1 base=$2; local seq; seq=$(last_seq)
  caller a2a-caller -k -t sp31 "$base/ep-open/recorder-stub/x/%2F?b=2&a=1" >/dev/null 2>&1; sleep 1
  local got; got=$(rec "$seq" | python3 -c 'import sys,json; r=json.load(sys.stdin)["requests"]; print(" | ".join(x["method"]+" "+x["target"] for x in r) or "-")')
  [[ "$got" == "POST /ep-open/recorder-stub/x/%2F?b=2&a=1" ]] && echo "PASS $name: https -> $got" || echo "FAIL $name: https -> $got"; }
case_https r1-internal-https "https://adc-internal.$NS.svc.cluster.local"
case_https r1-external-https "https://adc-edge.$NS.svc.cluster.local"

# kagent hop (06 §6.3 rewrite): w2-stub, real kagent. What kagent receives: the target that
# agentgateway sends after the rewrite (not observable at kagent itself; kagent-controller spans
# record url.path, checked by the caller of this script in out/kagent-*.jsonl).
tids=()
for t in '/tasks/42?x=1&y=2' '/a%2Fb/x;y?q=a%20b&q=c' '/' ''; do
  since=$(date -u +%Y-%m-%dT%H:%M:%SZ)
  r=$(caller a2a-caller -t '#script:answer sp31-ok' --timeout 120 "$INT/ep-open/w2-stub$t" 2>&1)
  echo "$r" >>"$HERE/out/kagent-cases.jsonl"
  st=$(echo "$r" | python3 -c 'import sys,json
s=a="-"
for l in sys.stdin:
  try: d=json.loads(l)
  except Exception: continue
  if d.get("event")=="response": s=d["status"]
  if d.get("event")=="end":
    j=d.get("json") or {}; t=(j.get("result") or {}).get("task") or {}
    a=(t.get("status") or {}).get("state","-")+" "+json.dumps([p.get("text") for x in t.get("artifacts",[]) for p in x.get("parts",[])])
print(s,a)')
  alog=$("${K[@]}" -n "$NS" logs "$ingress_pod" --since-time="$since" 2>/dev/null | grep 'w2-stub' | grep -o 'http.path=[^ ]*\|http.status=[^ ]*' | tr '\n' ' ')
  echo "OBSERVED k-$t: POST /ep-open/w2-stub$t -> $st; adc-ingress log $alog"
  tids+=("$(echo "$r" | python3 -c 'import sys,json; d=json.loads(sys.stdin.readline()); print(dict((k.lower(),v) for k,v in d["headers"])["traceparent"].split("-")[1])')|$t")
done
sleep 8   # collector batch + file flush
for x in "${tids[@]}"; do
  sp=$(spans "${x%%|*}")
  echo "OBSERVED k-trace ${x#*|}: agentgateway->kagent client span $(echo "$sp" | grep '^agentgateway | POST kagent-controller' | grep -o '"http.path": "[^"]*"'); kagent-controller server span $(echo "$sp" | grep '^kagent-controller | POST /agents/' | grep -o '"url.path": "[^"]*"')"
done
# GET on the kagent route (06 §6.3 matches POST only).
r=$(caller a2a-caller --http-method GET --no-body "$INT/ep-open/w2-stub/.well-known/agent-card.json" 2>&1 | grep '"event": "response"' | python3 -c 'import sys,json; print(json.loads(sys.stdin.read())["status"])')
echo "OBSERVED k-get: GET /ep-open/w2-stub/.well-known/agent-card.json -> $r"
