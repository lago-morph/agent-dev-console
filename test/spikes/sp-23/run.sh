#!/usr/bin/env bash
# SP-23 (bead adc-6qj.18): inbound A2A 1.0 SendStreamingMessage through side ingress → Inbound
# Auth Proxy → adc-ingress → kagent: is SSE relayed unbuffered, and does the identity header pass?
#   ./run.sh            env up (../wave2/env.sh), all cases
#   ./run.sh cleanup    env down
# Timing: a2a-caller prints t_ms per SSE event since the request was written. stub-llm
# '#script:stream <n> <ms>' makes the model emit n deltas <ms> apart (SP-32 C4: kagent turns each
# delta into one SSE event, unbuffered, when called directly).
set -uo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
source "$HERE/../wave2/env.sh"
[[ "${1:-}" == cleanup ]] && { down; exit 0; }
up || exit 1
mkdir -p "$HERE/out"
token_to_caller

# summary of one a2a-caller JSON-lines output: status, content-type, event t_ms, gaps
summ() { python3 -c '
import sys, json
ev=[]; st=ct="-"; end=None; tp=""
for l in sys.stdin:
  try: d=json.loads(l)
  except Exception: continue
  e=d.get("event")
  if e=="request": tp=dict((k.lower(),v) for k,v in d.get("headers",[])).get("traceparent","")
  if e=="response":
    st=d["status"]; h={k.lower():v for k,v in d["headers"].items()} if isinstance(d["headers"],dict) else {k.lower():v for k,v in d["headers"]}
    ct=h.get("content-type","-"); cl=h.get("content-length","-"); te=h.get("transfer-encoding","-")
  if e=="sse":
    j=d.get("json") or {}; r=j.get("result",{}); k=next(iter(r),"?")
    ev.append((d["t_ms"],k))
  if e=="end": end=d["t_ms"]
t=[round(x[0]) for x in ev]; g=[b-a for a,b in zip(t,t[1:])]
print("status=%s ct=%s cl=%s te=%s events=%d t_ms=%s gaps=%s end=%s kinds=%s trace=%s"%(st,ct,cl,te,len(ev),t,g,round(end) if end else "-",[x[1] for x in ev],tp.split("-")[1] if tp else "-"))'; }

# s1-s3: real kagent (w2-stub, stub model streaming 5 deltas 1000 ms apart), both sides, both types
stream() { # name base endpoint
  local auth=(); [[ $3 == ep-bearer ]] && auth=(--bearer-file /tmp/tok)
  caller a2a-caller -m SendStreamingMessage "${auth[@]}" --timeout 120 -t '#script:stream 5 1000' "$2/$3/w2-stub" \
    >"$HERE/out/$1.jsonl" 2>&1
  echo "OBSERVED $1 ($3 via ${2#http://}): $(summ <"$HERE/out/$1.jsonl")"
}
stream s1-int-bearer "$INT" ep-bearer
stream s2-ext-bearer "$EXT" ep-bearer
stream s3-int-open "$INT" ep-open
stream s3-ext-open "$EXT" ep-open
# s4: proxy directly (no side Gateway) and kagent directly (no proxy, no adc-ingress) as baselines
caller a2a-caller -m SendStreamingMessage --bearer-file /tmp/tok --timeout 120 -t '#script:stream 5 1000' \
  "http://adc-inbound.$NS.svc.cluster.local:8080/ep-bearer/w2-stub" >"$HERE/out/s4-proxy-direct.jsonl" 2>&1
echo "OBSERVED s4-proxy-direct: $(summ <"$HERE/out/s4-proxy-direct.jsonl")"
# s5: agent-recorder (variant R) streams 8 events 300 ms apart; it records the headers it got.
seq0=$("${K[@]}" -n adc-stubs exec deploy/a2a-caller -- curl -s "http://agent-recorder.adc-stubs.svc:9090/_requests" |
  python3 -c 'import sys,json; r=json.load(sys.stdin)["requests"]; print(r[-1]["seq"] if r else 0)')
for c in int:$INT ext:$EXT; do
  caller a2a-caller -m SendStreamingMessage --bearer-file /tmp/tok -t '#script:stream 8 300' \
    -H 'X-User-Id: mallory' -H 'X-Forwarded-User: mallory' "${c#*:}/ep-bearer/recorder-stub" >"$HERE/out/s5-rec-${c%%:*}.jsonl" 2>&1
  echo "OBSERVED s5-rec-${c%%:*}: $(summ <"$HERE/out/s5-rec-${c%%:*}.jsonl")"
done
# ep-open with a client-supplied Authorization (must be replaced by the proxy's identity JWT)
caller a2a-caller -m SendStreamingMessage -H 'Authorization: Bearer client-supplied' -t '#script:stream 2 100' \
  "$INT/ep-open/recorder-stub" >"$HERE/out/s5-rec-open.jsonl" 2>&1
echo "OBSERVED s5-rec-open: $(summ <"$HERE/out/s5-rec-open.jsonl")"
"${K[@]}" -n adc-stubs exec deploy/a2a-caller -- curl -s "http://agent-recorder.adc-stubs.svc:9090/_requests?since=$seq0" |
  python3 -c '
import sys, json, base64
for r in json.load(sys.stdin)["requests"]:
  hs=r["headers"]; hs=hs if isinstance(hs,list) else list(hs.items())
  au=[v for k,v in hs if k.lower()=="authorization"]
  claims="-"
  if au and au[0].startswith("Bearer ") and au[0].count(".")==2:
    p=au[0].split(".")[1]; p+="="*(-len(p)%4); c=json.loads(base64.urlsafe_b64decode(p))
    claims={k:c[k] for k in sorted(c) if k not in ("iat","exp")}; claims["exp-iat"]=c.get("exp",0)-c.get("iat",0)
  hdr=base64.urlsafe_b64decode(au[0].split(".")[0][7:]+"==") if au and au[0].count(".")==2 else b"-"
  other=sorted({k.lower() for k,v in hs} & {"x-user-id","x-forwarded-user","cookie"})
  print("OBSERVED s5-hdr: %s %s authorization-headers=%d jwt-header=%s claims=%s identity-like-headers=%s accept=%s"%(
    r["method"], r["target"], len(au), hdr.decode(), json.dumps(claims), other,
    [v for k,v in hs if k.lower()=="accept"]))'
# s6: what kagent recorded as principal: user.id on the runtime spans of s1's trace
tid=$(python3 -c 'import sys,json
for l in open(sys.argv[1]):
  d=json.loads(l)
  if d.get("event")=="request": print(dict((k.lower(),v) for k,v in d["headers"]).get("traceparent").split("-")[1]); break' "$HERE/out/s1-int-bearer.jsonl")
sleep 8
echo "OBSERVED s6 trace $tid user.id: $(spans "$tid" | grep -o '"user.id": "[^"]*"' | sort | uniq -c | tr '\n' ' ')"
echo "  expected principal b64url('trusted-proxy:adc-inbound-proxy').b64url('endpoint:ep-bearer') = $(python3 -c 'import base64;f=lambda s:base64.urlsafe_b64encode(s.encode()).decode().rstrip("=");print(f("trusted-proxy:adc-inbound-proxy")+"."+f("endpoint:ep-bearer"))')"
# s7: visibility: GetTask of s1's task via ep-bearer (same principal) and via ep-open (other)
task=$(python3 -c 'import sys,json
for l in open(sys.argv[1]):
  d=json.loads(l)
  if d.get("event")=="sse":
    r=(d.get("json") or {}).get("result",{})
    t=r.get("task") or r.get("statusUpdate") or {}
    i=t.get("id") or t.get("taskId")
    if i: print(i); break' "$HERE/out/s1-int-bearer.jsonl")
for e in ep-bearer ep-open; do
  auth=(); [[ $e == ep-bearer ]] && auth=(--bearer-file /tmp/tok)
  r=$(caller a2a-caller -m GetTask --task-id "$task" "${auth[@]}" "$INT/$e/w2-stub" 2>&1 | python3 -c 'import sys,json
for l in sys.stdin:
  d=json.loads(l)
  if d.get("event")=="end":
    j=d.get("json") or {}; print(json.dumps(j.get("error")) if "error" in j else "task "+j["result"]["task"]["status"]["state"] if "task" in j.get("result",{}) else "state "+j.get("result",{}).get("status",{}).get("state","?"))')
  echo "OBSERVED s7 GetTask $task via $e: $r"
done
# s8: real model (gw-smoke, claude-haiku-5-5 streaming) through the whole path, external side
caller a2a-caller -m SendStreamingMessage --bearer-file /tmp/tok --timeout 120 -t 'Say pong.' "$EXT/ep-bearer/gw-smoke" \
  >"$HERE/out/s8-real-model.jsonl" 2>&1
echo "OBSERVED s8-real-model: $(summ <"$HERE/out/s8-real-model.jsonl")"
