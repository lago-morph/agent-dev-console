#!/usr/bin/env bash
# SP-07 proxy part (bead adc-6qj.29): does the Inbound Auth Proxy use a changed credential Secret
# value (bearer-token Endpoint ep-bearer, Secret adc-cred-ep-bearer-token key value) without a
# restart, and how fast? Runs on the dev deployment (charts/adc-inbound-proxy/dev) with the
# wave-2 client pod (../../wave2/env.sh). Token values are random, live only in files with mode
# 600 on the host and in the caller pod's /tmp, and are never printed.
#   ./run.sh            env up, cases R1..R3 (rotation), D1 (Secret deleted / re-created)
#   ./run.sh cleanup    env down (the last rotated value stays in the Secret; smoke.sh reads it)
set -uo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
source "$HERE/../../wave2/env.sh"
[[ "${1:-}" == cleanup ]] && { down; exit 0; }
up || exit 1
TMP=$(mktemp -d); chmod 700 "$TMP"; trap 'rm -rf "$TMP"' EXIT
SEC=adc-cred-ep-bearer-token
URL=$INT/ep-bearer/recorder-stub
pod=$("${K[@]}" -n "$NS" get pod -l app.kubernetes.io/instance=adc-inbound-proxy -o name | head -1)
[[ -n $pod ]] || pod=$("${K[@]}" -n "$NS" get pod -o name | grep adc-inbound | head -1)
rc() { "${K[@]}" -n "$NS" get "$pod" -o jsonpath='{.status.containerStatuses[0].restartCount}'; }
echo "proxy pod $pod restartCount before: $(rc)"

put_tok() { # local file -> pod file
  "${K[@]}" -n spike-w2 exec -i deploy/w2-caller -c a2a-caller -- sh -c "cat >/tmp/$2" <"$1"; }
"${K[@]}" -n "$NS" get secret $SEC -o jsonpath='{.data.value}' | base64 -d >"$TMP/old"

# Probe loop in the caller pod: every ~100 ms one request with the old and one with the new token;
# prints "<epoch ms> <old status> <new status>". Runs $1 seconds.
probe() {
  "${K[@]}" -n spike-w2 exec deploy/w2-caller -c a2a-caller -- sh -c '
    end=$(( $(date +%s) + '"$1"' ))
    B="{\"jsonrpc\":\"2.0\",\"id\":\"1\",\"method\":\"SendMessage\",\"params\":{\"message\":{\"messageId\":\"m\",\"role\":\"ROLE_USER\",\"parts\":[{\"text\":\"sp07\"}]}}}"
    while [ $(date +%s) -lt $end ]; do
      o=$(curl -s -o /dev/null -w %{http_code} -X POST -H "Authorization: Bearer $(cat /tmp/old)" -H "A2A-Version: 1.0" -H "Content-Type: application/json" -d "$B" '"$URL"')
      n=$(curl -s -o /dev/null -w %{http_code} -X POST -H "Authorization: Bearer $(cat /tmp/new)" -H "A2A-Version: 1.0" -H "Content-Type: application/json" -d "$B" '"$URL"')
      echo "$(( $(date +%s%N) / 1000000 )) $o $n"
      sleep 0.1
    done'
}
# summarise: last time old was accepted / first time new accepted, relative to the change time
summ() { python3 -c '
import sys
t0=int(sys.argv[1]); rows=[l.split() for l in open(sys.argv[2]) if l.strip()]
before=[r for r in rows if int(r[0])<t0]; after=[r for r in rows if int(r[0])>=t0]
lo=max([int(r[0]) for r in after if r[1]=="200"] or [t0]); fn=min([int(r[0]) for r in after if r[2]=="200"] or [0])
stray=[r for r in after if int(r[0])>(fn or 0) and (r[1]=="200" or r[2]!="200")] if fn else []
print("probes before=%d after=%d; before: old=%s new=%s; new first 200 at +%s ms; old last 200 at +%s ms; after switch: %s"%(
  len(before),len(after),sorted({r[1] for r in before}),sorted({r[2] for r in before}),
  (fn-t0) if fn else "never",lo-t0,"consistent (old 401, new 200)" if fn and not stray else "MIXED %s"%stray[:3]))' "$@"; }

rotate() { # case name
  head -c 32 /dev/urandom | base64 | tr -d '\n=+/' >"$TMP/new"
  put_tok "$TMP/old" old; put_tok "$TMP/new" new
  probe 12 >"$TMP/$1.txt" 2>&1 &
  local pp=$!
  sleep 4
  local t0; t0=$(( $(date +%s%N) / 1000000 ))
  "${K[@]}" -n "$NS" create secret generic $SEC --from-file=value="$TMP/new" --dry-run=client -o yaml |
    "${K[@]}" apply -f - >/dev/null
  local t1; t1=$(( $(date +%s%N) / 1000000 ))
  wait $pp
  cp "$TMP/$1.txt" "$HERE/out/$1-probes.txt"
  echo "OBSERVED $1: kubectl apply took $((t1-t0)) ms; $(summ "$t0" "$TMP/$1.txt")"
  mv "$TMP/new" "$TMP/old"
}
mkdir -p "$HERE/out"
rotate R1; rotate R2; rotate R3
echo "proxy pod restartCount after R1-R3: $(rc) (pod $( "${K[@]}" -n "$NS" get "$pod" -o name 2>/dev/null || echo gone))"

# D1: Secret deleted (the Endpoint's credential is missing), then re-created with the same value.
put_tok "$TMP/old" old; put_tok "$TMP/old" new
"${K[@]}" -n "$NS" delete secret $SEC >/dev/null; sleep 2
s=$(caller curl -s -o /dev/null -w %{http_code} -X POST -H "Authorization: Bearer $(cat "$TMP/old" | head -c0)x" -d '{}' "$URL")
s2=$("${K[@]}" -n spike-w2 exec deploy/w2-caller -c a2a-caller -- sh -c 'curl -s -o /dev/null -w %{http_code} -X POST -H "Authorization: Bearer $(cat /tmp/old)" -d "{}" '"$URL")
echo "OBSERVED D1 Secret deleted: wrong token -> $s, the last valid token -> $s2"
"${K[@]}" -n "$NS" create secret generic $SEC --from-file=value="$TMP/old" >/dev/null; sleep 2
s3=$("${K[@]}" -n spike-w2 exec deploy/w2-caller -c a2a-caller -- sh -c 'curl -s -o /dev/null -w %{http_code} -X POST -H "Authorization: Bearer $(cat /tmp/old)" -d "{}" '"$URL")
echo "OBSERVED D1 Secret re-created (same value): token -> $s3"
"${K[@]}" -n spike-w2 exec deploy/w2-caller -c a2a-caller -- rm -f /tmp/old /tmp/new
echo "proxy pod restartCount at the end: $(rc)"
echo "proxy log lines about Secrets / tables during the run:"
"${K[@]}" -n "$NS" logs "$pod" --since=3m | grep -i -E 'secret|table|credential' | cut -c1-300 | tail -8
