#!/usr/bin/env bash
# SP-30 (adc-6qj.22; 06 V-27, 04 ASM-23): do the side Gateways (adc-edge, adc-internal) and the
# Cloudflare tunnel in front of adc-edge pass path and query byte for byte and SSE unbuffered,
# and what does Cloudflare do with a long sync call / an idle SSE stream?
#
#   run.sh [all|setup|paths|headers|sse|timeout|cleanup]     (default: all = setup..cleanup)
#
# Creates (and cleanup deletes): ns spike-sp30 (+ pod sp30-client), ReferenceGrant
# adc-stubs/sp30-backends, HTTPRoutes adc-system/sp30-ext (adc-edge) and sp30-int (adc-internal),
# two tunnel ingress rules sp30-<sfx>[-tls].shareplay.com -> adc-edge :80 / :443 (the rest of the
# tunnel config is read and written back unchanged). external-dns publishes the CNAMEs from the
# route. Backends: agent-recorder (raw target, SSE '#script:stream'), stub-llm ('#script:delay').
# Prints PASS / FAIL / OBSERVED per case. No secret is printed (cf() from lib.sh).
# SP30_TIMEOUTS="90 130" (default) sets the seconds for the timeout cases (" " skips them; each
# value costs ~value s, run in parallel); SP30_KEEP=1 skips cleanup.
set -uo pipefail
SP="$(cd "$(dirname "$0")" && pwd)"
REPO="$(cd "$SP/../../.." && pwd)"
# shellcheck source=/dev/null
. "$REPO/deploy/dev-cluster/lib.sh"
set +e
SFX_FILE="$SP/.suffix"
[ -s "$SFX_FILE" ] || head -c 3 /dev/urandom | od -An -tx1 | tr -d ' \n' >"$SFX_FILE"
SFX="$(cat "$SFX_FILE")"
EXT="sp30-${SFX}.shareplay.com"          # tunnel -> http://adc-edge:80
EXTTLS="sp30-${SFX}-tls.shareplay.com"   # tunnel -> https://adc-edge:443 (noTLSVerify)
INT="sp30-${SFX}.int.shareplay.com"      # adc-internal, LE wildcard cert
EDGE_IP=172.18.250.2
INT_IP=172.18.250.1
REC_DIRECT="http://agent-recorder.adc-stubs.svc.cluster.local:8083"
RUN="r$(date +%s)"
PF_PORT=19090
fails=0

pass() { printf 'PASS     %s\n' "$*"; }
fail() { printf 'FAIL     %s\n' "$*"; fails=$((fails + 1)); }
obs() { printf 'OBSERVED %s\n' "$*"; }
cexec() { k -n spike-sp30 exec sp30-client -- "$@"; }
# hides the caller's public address (kept: 203.0.113.x documentation range, 10.x / 172.16-31.x / 192.168.x)
mask() { perl -pe 's/\b(?!203\.0\.113\.|10\.|172\.(?:1[6-9]|2\d|3[01])\.|192\.168\.|127\.)\d{1,3}\.\d{1,3}\.\d{1,3}\.\d{1,3}\b/<client-public-ip>/g; s/\b[0-9a-f]{1,4}(?::[0-9a-f]{0,4}){3,7}\b/<client-public-ip6>/gi'; }

tunnel_id() { k -n cloudflared get cm tunnel-info -o jsonpath='{.data.id}'; }
tunnel_cfg() { cf GET "/accounts/@ACCOUNT@/cfd_tunnel/$(tunnel_id)/configurations" | cf_ok "reading tunnel config" | jq -c '.result.config'; }
tunnel_put() { cf PUT "/accounts/@ACCOUNT@/cfd_tunnel/$(tunnel_id)/configurations" "$1" | cf_ok "writing tunnel config" \
  | jq -c '{version: .result.version, ingress: [.result.config.ingress[] | {hostname, service}]}'; }
# Read-modify-write: drops our rules (and re-adds them if $1 = add) keeping everything else in order.
tunnel_rules() {
  local cur new
  cur="$(tunnel_cfg)" || return 1
  new="$(jq -c --arg op "$1" --arg h "$EXT" --arg t "$EXTTLS" '{config: (.ingress |= (
      [.[] | select(.hostname != null and .hostname != $h and .hostname != $t)]
      + (if $op == "add" then [
          {hostname: $h, service: "http://adc-edge.adc-system.svc.cluster.local:80", originRequest: {}},
          {hostname: $t, service: "https://adc-edge.adc-system.svc.cluster.local:443", originRequest: {noTLSVerify: true}}]
         else [] end)
      + [.[] | select(.hostname == null)]))}' <<<"$cur")"
  tunnel_put "$new"
}

setup() {
  log "setup (suffix $SFX)"
  k apply -f "$SP/manifests/00-namespace-client.yaml" -f "$SP/manifests/10-referencegrant.yaml" >/dev/null
  sed "s/SUFFIX/$SFX/g" "$SP/manifests/20-routes.yaml" | k apply -f - >/dev/null
  k -n spike-sp30 wait --for=condition=Ready pod/sp30-client --timeout=120s >/dev/null
  tunnel_rules add >&2
  local i
  for i in $(seq 1 40); do
    [ "$(curl -s -o /dev/null -m 10 -w '%{http_code}' "https://$EXT/sp30/ready")" = 200 ] \
      && [ "$(curl -s -o /dev/null -m 10 -w '%{http_code}' "https://$EXTTLS/sp30/ready")" = 200 ] \
      && [ "$(cexec curl -s -o /dev/null -m 10 -w '%{http_code}' "https://$INT/sp30/ready")" = 200 ] && break
    sleep 5
  done
  [ "$i" -lt 40 ] && log "all three hostnames answer" || { log "hostnames not ready"; return 1; }
}

pf_start() {
  curl -s -m 2 "localhost:$PF_PORT/healthz" >/dev/null 2>&1 && return 0
  k -n adc-stubs port-forward svc/agent-recorder "$PF_PORT:9090" >/dev/null 2>&1 &
  PF_PID=$!
  for _ in $(seq 1 20); do curl -s -m 2 "localhost:$PF_PORT/healthz" >/dev/null 2>&1 && return 0; sleep 0.5; done
  return 1
}
pf_stop() { [ -n "${PF_PID:-}" ] && kill "$PF_PID" 2>/dev/null; }
trap pf_stop EXIT
base_seq() { curl -s "localhost:$PF_PORT/_requests?since=999999999" >/dev/null; curl -s "localhost:$PF_PORT/_requests" | jq '[.requests[].seq] | max // 0'; }
# record whose raw target contains $1 (after seq $2)
rec_for() { curl -s "localhost:$PF_PORT/_requests?since=$2" | jq -c --arg m "$1" '[.requests[] | select(.target | contains($m))] | last'; }

# send <via> <target>; prints the HTTP status. --request-target sends the target bytes as given
# (a URL path would be normalised by curl itself: raw UTF-8 percent-encoded, a lone '?' dropped).
send() {
  local via="$1" t="$2"
  local o=(-s -o /dev/null -w '%{http_code}' --request-target "$t")
  case "$via" in
    direct) cexec curl "${o[@]}" -m 20 "$REC_DIRECT/" ;;
    int)    cexec curl "${o[@]}" -m 20 "https://$INT/" ;;
    edge)   curl "${o[@]}" -k -m 20 --resolve "$EXT:443:$EDGE_IP" "https://$EXT/" ;;
    edge80) curl "${o[@]}" -m 20 --resolve "$EXT:80:$EDGE_IP" "http://$EXT/" ;;
    cf)     curl "${o[@]}" -m 30 "https://$EXT/" ;;
    cf11)   curl "${o[@]}" -m 30 --http1.1 "https://$EXT/" ;;
    cftls)  curl "${o[@]}" -m 30 "https://$EXTTLS/" ;;
  esac
}

paths() {
  pf_start || { fail "port-forward to agent-recorder admin"; return; }
  local base; base="$(base_seq)"
  local long4k long8k long16k long24k
  long4k="$(printf 'q%.0s' $(seq 1 4000))"; long8k="$(printf 'q%.0s' $(seq 1 8000))"
  long16k="$(printf 'q%.0s' $(seq 1 16000))"; long24k="$(printf 'q%.0s' $(seq 1 24000))"
  # name|target ("M" is replaced by a unique marker)
  local cases=(
    'pct2F|/sp30/M/a%2Fb/c%2fd'
    'dslash|/sp30/M//double//slash/'
    'semi|/sp30/M/seg;p=1;q/x;y'
    'unicode-enc|/sp30/M/%E2%9C%93/%C3%A9%F0%9F%98%80'
    'unicode-raw|/sp30/M/raw-✓-é'
    'dotseg|/sp30/M/a/../b/./c/%2E%2E/d'
    'specials|/sp30/M/%25%20+%3F%23%26%3D~!$'"'"'()*,:@'
    'query|/sp30/M?b=2&a=1&a=3&empty=&flag&x=%2F%20+y&=v&&z=%E2%9C%93&Q=%3d'
    'query-semi|/sp30/M?a=1;b=2&c'
    'query-q|/sp30/M?a=?b/c'
    'empty-query|/sp30/M?'
    "long4k|/sp30/M?l=$long4k"
    "long8k|/sp30/M?l=$long8k"
    "long16k|/sp30/M?l=$long16k"
    "long24k|/sp30/M?l=$long24k"
  )
  local via c name t m st rec got
  for via in direct int edge edge80 cf cf11 cftls; do
    for c in "${cases[@]}"; do
      name="${c%%|*}"; m="$RUN-$via-$name"; t="${c#*|}"; t="${t/M/$m}"
      st="$(send "$via" "$t")"
      rec="$(rec_for "$m" "$base")"
      if [ "$rec" = null ] || [ -z "$rec" ]; then
        obs "paths $via $name: status $st, not recorded (len ${#t})"
        continue
      fi
      got="$(jq -r .target <<<"$rec")"
      # the recorder decodes the request line as ISO-8859-1: compare raw bytes the same way
      if [ "$got" = "$(printf '%s' "$t" | iconv -f latin1 -t utf-8)" ]; then pass "paths $via $name (status $st, len ${#t})"
      else fail "paths $via $name: sent '${t:0:160}' recorded '${got:0:160}' (status $st)"; fi
    done
  done
}

headers() {
  pf_start || { fail "port-forward"; return; }
  local base via m rec st; base="$(base_seq)"
  # spoofed forwarding headers a client could send (CF-Connecting-IP only off Cloudflare: see below)
  local sp=(-H 'X-Forwarded-For: 203.0.113.7' -H 'X-Real-IP: 203.0.113.9' -H 'Forwarded: for=203.0.113.10'
    -H 'True-Client-IP: 203.0.113.11' -H 'X-Forwarded-Proto: gopher' -H 'X-Forwarded-Host: evil.example')
  local cfip=(-H 'CF-Connecting-IP: 203.0.113.8')
  for via in direct int edge cf cftls cf-plain; do
    m="$RUN-hdr-$via"
    case "$via" in
      direct) cexec curl -s -o /dev/null "${sp[@]}" "${cfip[@]}" "$REC_DIRECT/sp30/$m" ;;
      int) cexec curl -s -o /dev/null "${sp[@]}" "${cfip[@]}" "https://$INT/sp30/$m" ;;
      edge) curl -sk -o /dev/null "${sp[@]}" "${cfip[@]}" --resolve "$EXT:443:$EDGE_IP" "https://$EXT/sp30/$m" ;;
      cf) curl -s -o /dev/null "${sp[@]}" "https://$EXT/sp30/$m" ;;
      cftls) curl -s -o /dev/null "${sp[@]}" "https://$EXTTLS/sp30/$m" ;;
      cf-plain) curl -s -o /dev/null "https://$EXT/sp30/$m" ;;
    esac
    rec="$(rec_for "$m" "$base")"
    obs "headers $via: source $(jq -r .source <<<"$rec" | mask) $(jq -c '[.headers[] | select(.[0] | test("^(x-|cf-|cdn-|forwarded|true-client|via|host|traceparent)"; "i")) | "\(.[0]): \(.[1])"]' <<<"$rec" | mask)"
  done
  st="$(curl -s -o /dev/null -w '%{http_code}' "${cfip[@]}" "https://$EXT/sp30/$RUN-hdr-cfip")"
  obs "headers cf with client CF-Connecting-IP: status $st, recorded: $(rec_for "$RUN-hdr-cfip" "$base")"
}

# SSE timing: '#script:stream 8 500' -> events at ~0, 0.5, 1.0, ... 5.0 s. A buffered hop would
# deliver them together at the end. Prints per-event arrival (ms from request start).
sse_body() { jq -nc --arg t "$1" '{jsonrpc:"2.0",id:1,method:"SendStreamingMessage",params:{message:{messageId:"m1",role:"ROLE_USER",parts:[{text:$t}]}}}'; }
sse_host() { # url [curl args...] -> arrival ms per data line (bash EPOCHREALTIME)
  local url="$1"; shift
  local t0; t0="$EPOCHREALTIME"
  curl -sN -m 60 "$@" -H 'Content-Type: application/json' -H 'A2A-Version: 1.0' --data-binary "$(sse_body '#script:stream 8 500')" "$url" \
    | while IFS= read -r l; do [[ "$l" == data:* ]] && printf '%d ' "$(( (${EPOCHREALTIME/./} - ${t0/./}) / 1000 ))"; done
}
sse_pod() { # a2a-caller in adc-stubs prints t_ms per sse line
  k -n adc-stubs exec deploy/a2a-caller -- a2a-caller -m SendStreamingMessage -t '#script:stream 8 500' --timeout 60 "$1" 2>/dev/null \
    | jq -r 'select(.event=="sse") | .t_ms | floor' | tr '\n' ' '
}
judge_sse() { # name "t1 t2 ...": PASS if 11 events and spread >= 4500 ms (unbuffered)
  local name="$1" ts=($2)
  local n=${#ts[@]}
  if [ "$n" -ge 11 ] && [ $(( ts[n-1] - ts[0] )) -ge 4500 ]; then pass "sse $name: $n events, arrival ms: ${ts[*]}"
  else fail "sse $name: $n events, arrival ms: ${ts[*]} (buffered or cut)"; fi
}
sse() {
  judge_sse direct-pod "$(sse_pod "$REC_DIRECT/sp30/$RUN-sse")"
  judge_sse int-pod "$(sse_pod "https://$INT/sp30/$RUN-sse")"
  judge_sse int-host-h2 "$(sse_host "https://$INT/sp30/$RUN-sse" --resolve "$INT:443:$INT_IP")"
  judge_sse edge-host-h2 "$(sse_host "https://$EXT/sp30/$RUN-sse" -k --resolve "$EXT:443:$EDGE_IP")"
  judge_sse edge-host-h1-80 "$(sse_host "http://$EXT/sp30/$RUN-sse" --resolve "$EXT:80:$EDGE_IP")"
  judge_sse cf-h2 "$(sse_host "https://$EXT/sp30/$RUN-sse")"
  judge_sse cf-h1 "$(sse_host "https://$EXT/sp30/$RUN-sse" --http1.1)"
  judge_sse cftls-h2 "$(sse_host "https://$EXTTLS/sp30/$RUN-sse")"
  judge_sse cf-h2-gzip "$(sse_host "https://$EXT/sp30/$RUN-sse" --compressed)"
}

# Long sync call (stub-llm '#script:delay S', non-streaming) and idle SSE stream (stub-llm
# stream:true '#script:stream 2 S*1000': 4 events at once, then S s of silence, then 4 more) through Cloudflare
# and, as control, straight to adc-edge. All run in parallel. SP30_TIMEOUTS=" " skips them.
timeout_cases() {
  local secs="${SP30_TIMEOUTS:-90 130}" s d tmp pids=() v
  tmp="$(mktemp -d)"
  llm() { jq -nc --arg t "$1" --argjson st "${2:-false}" '{model:"stub-model",max_tokens:16,stream:$st,messages:[{role:"user",content:$t}]}'; }
  # long <file> <directive> <stream> <curl args...>: status, time, curl exit code (18 = body cut short)
  long() {
    local f="$1" dir="$2" st="$3"; shift 3
    curl -sN -o "$f.body" -m "$d" -w '%{http_code} %{time_total}s' -H 'x-api-key: x' -H 'anthropic-version: 2023-06-01' \
      -H 'Content-Type: application/json' --data-binary "$(llm "$dir" "$st")" "$@" >"$f" 2>/dev/null
    echo " exit=$?" >>"$f"
  }
  for s in $secs; do
    d=$((s + 60))
    long "$tmp/sync-cf-$s" "#script:delay $s" false "https://$EXT/v1/messages" & pids+=($!)
    long "$tmp/sync-edge-$s" "#script:delay $s" false -k --resolve "$EXT:443:$EDGE_IP" "https://$EXT/v1/messages" & pids+=($!)
    long "$tmp/idle-cf-$s" "#script:stream 2 $((s * 1000))" true "https://$EXT/v1/messages" & pids+=($!)
    long "$tmp/idle-edge-$s" "#script:stream 2 $((s * 1000))" true -k --resolve "$EXT:443:$EDGE_IP" "https://$EXT/v1/messages" & pids+=($!)
  done
  log "waiting for ${#pids[@]} long calls (up to ~$(( $(tr ' ' '\n' <<<"$secs" | sort -n | tail -1) + 60 )) s)"
  [ "${#pids[@]}" -eq 0 ] || wait "${pids[@]}"  # bare wait would also wait for the port-forward
  for s in $secs; do
    for v in sync-cf sync-edge; do
      obs "timeout $v ${s}s delay: $(tr -d '\n' <"$tmp/$v-$s") body: $(head -c 90 "$tmp/$v-$s.body")"
    done
    for v in idle-cf idle-edge; do
      obs "timeout $v SSE with ${s}s gap: $(tr -d '\n' <"$tmp/$v-$s") data lines $(grep -c '^data:' "$tmp/$v-$s.body")/8, last event: $(grep '^event:' "$tmp/$v-$s.body" | tail -1)"
    done
  done
  rm -rf "$tmp"
}

cleanup() {
  log "cleanup"
  tunnel_rules remove >&2
  k -n adc-system delete httproute sp30-ext sp30-int --ignore-not-found >/dev/null
  k -n adc-stubs delete referencegrant sp30-backends --ignore-not-found >/dev/null
  k delete ns spike-sp30 --ignore-not-found --wait=false >/dev/null
  local v; v="$(curl -s -o /dev/null -m 20 -w '%{http_code}' https://vault.shareplay.com/v1/sys/health)"
  [ "$v" = 200 ] && pass "cleanup: vault.shareplay.com/v1/sys/health 200" || fail "cleanup: vault health $v"
  tunnel_cfg | jq -c '[.ingress[] | {hostname, service}]' >&2
  rm -f "$SFX_FILE"
}

case "${1:-all}" in
  setup) setup ;;
  paths) paths ;;
  headers) headers ;;
  sse) sse ;;
  timeout) timeout_cases ;;
  cleanup) cleanup ;;
  all) setup && { paths; headers; sse; timeout_cases; }; [ -n "${SP30_KEEP:-}" ] || cleanup ;;
  *) die "usage: $0 [all|setup|paths|headers|sse|timeout|cleanup]" ;;
esac
log "failures: $fails"
exit $(( fails > 0 ))
