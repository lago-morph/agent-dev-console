#!/usr/bin/env bash
# SP-01 (bead adc-6qj.4): agentgateway apiKeyAuthentication per HTTPRoute for per-agent gateway keys.
# Re-runnable: applies manifests/, (re)creates the key Secrets with fresh random tokens, runs the
# cases, prints PASS/FAIL/OBSERVED per case, then deletes namespace spike-sp01 (KEEP=1 keeps it).
# Tokens are random test values; they are never printed.
set -uo pipefail
cd "$(dirname "$0")"
CTX=kind-agent-dev-console-dev
K="kubectl --context $CTX"
NS=spike-sp01
GW=http://sp01-egress.$NS.svc.cluster.local:8080
HDR=X-ADC-Gateway-Token
CRED=sp01-canary-cred-value       # fake Connection credential injected by backend.auth (canary)
TROUTE=${TROUTE:-30}              # seconds to wait for a Secret/policy change (07 Tc_route = 15 s)
RUN=$(openssl rand -hex 4)
PASS=0; FAIL=0

say()  { printf '%s\n' "$*"; }
pass() { PASS=$((PASS+1)); say "PASS     $*"; }
fail() { FAIL=$((FAIL+1)); say "FAIL     $*"; }
obs()  { say "OBSERVED $*"; }
tok()  { openssl rand -hex 32; }

# send <path> [header-line]: prints "<http_code> <body>" ; header line goes via stdin (not argv)
send() {
  local path=$1 hl=${2:-}
  printf '%s\n' "$hl" | $K -n adc-stubs exec -i deploy/a2a-caller -- sh -c \
    'h=$(cat); if [ -n "$h" ]; then set -- -H "$h"; fi; curl -s -m 10 -w "\n%{http_code}" "$@" "'"$GW"'$0"' "$path" \
    | awk '{a[NR]=$0} END{printf "%s ", a[NR]; for(i=1;i<NR;i++) printf "%s", a[i]; print ""}'
}
records_since() { $K -n adc-stubs exec deploy/a2a-caller -- curl -s "http://echo-origin.adc-stubs.svc:9090/_requests?since=$1"; }
last_seq() { $K -n adc-stubs exec deploy/a2a-caller -- curl -s http://echo-origin.adc-stubs.svc:9090/_requests | jq '[.requests[].seq] | max // 0'; }
# record_for <marker>: the echo record whose path contains marker (or null)
record_for() { records_since "$SEQ0" | jq -c --arg m "$1" '[.requests[] | select(.path | contains($m))] | last'; }
# wait_status <path> <header-line> <want-code>: polls until code matches; prints seconds or "timeout"
wait_status() {
  local t0=$(date +%s.%N) code
  while :; do
    code=$(send "$1" "$2" | cut -d' ' -f1)
    [ "$code" = "$3" ] && { echo "$(echo "$(date +%s.%N) - $t0" | bc | xargs printf '%.1f')"; return 0; }
    [ "$(echo "$(date +%s.%N) - $t0 > $TROUTE" | bc)" = 1 ] && { echo "timeout(last=$code)"; return 1; }
    sleep 0.5
  done
}
gwpod() { $K -n $NS get pod -l gateway.networking.k8s.io/gateway-name=sp01-egress -o jsonpath='{range .items[*]}{.metadata.name}:{.status.containerStatuses[0].restartCount}{" "}{end}'; }

say "== SP-01 run $RUN $(date -u +%FT%TZ)"
# ---------- setup ----------
$K apply -f manifests/00-gateway.yaml >/dev/null
$K -n adc-system get cm adc-private-ca -o json | jq '{apiVersion,kind,data,metadata:{name:"sp01-private-ca",namespace:"'$NS'"}}' | $K apply -f - >/dev/null
T_ALPHA=$(tok); T_BETA=$(tok); T_GAMMA=$(tok); T_DELTA=$(tok); T_ALPHA2=$(tok)
H_GAMMA="sha256:$(printf '%s' "$T_GAMMA" | sha256sum | cut -d' ' -f1)"
mk_secret() { $K -n $NS create secret generic "$@" --dry-run=client -o yaml | $K apply -f - >/dev/null; }
# layout A: one Secret per Connection, one key per Runtime Agent (06 §2.4 step 3)
mk_secret sp01-gwkeys-conn-a \
  --from-literal=agent-alpha="$T_ALPHA" \
  --from-literal=agent-beta="$T_BETA" \
  --from-literal=agent-gamma="{\"keyHash\":\"$H_GAMMA\"}" \
  --from-literal=agent-delta="{\"key\":\"$T_DELTA\",\"metadata\":{\"agent\":\"agent-delta\"}}"
mk_secret sp01-gwkeys-conn-c --from-literal=agent-alpha="$T_ALPHA"
mk_secret sp01-cred-conn-a --from-literal=value="$CRED"
# layout B: one Secret per Runtime Agent, attached to a Connection by label (secretSelector)
mk_secret sp01-gwkey-agent-alpha --from-literal=agent-alpha="$T_ALPHA"
mk_secret sp01-gwkey-agent-beta  --from-literal=agent-beta="$T_BETA"
$K -n $NS label secret sp01-gwkey-agent-alpha sp01.adc.dev/conn-b=allowed --overwrite >/dev/null
$K -n $NS label secret sp01-gwkey-agent-beta sp01.adc.dev/conn-b- >/dev/null 2>&1
$K apply -f manifests/10-backends.yaml -f manifests/20-routes.yaml -f manifests/30-policies.yaml >/dev/null
$K -n $NS wait --for=condition=Programmed gateway/sp01-egress --timeout=120s >/dev/null
$K -n $NS rollout status deploy/sp01-egress --timeout=120s >/dev/null
say "-- objects"
$K -n $NS get agentgatewaypolicy -o json | jq -r '.items[] | "\(.metadata.name): " + ([.status.ancestors[]?.conditions[]? | "\(.type)=\(.status)(\(.reason))"] | join(","))'
$K -n $NS get httproute -o json | jq -r '.items[] | "\(.metadata.name): " + ([.status.parents[]?.conditions[]? | "\(.type)=\(.status)"] | join(","))'
POD0=$(gwpod); say "gateway pod(s) name:restarts = $POD0"
SEQ0=$(last_seq)
# wait until the routes are live
wait_status "/c/conn-a/echo/warmup-$RUN" "$HDR: $T_ALPHA" 200 >/dev/null || say "warmup did not reach 200"

# ---------- C1-C4: Secret value formats in layout A ----------
for a in alpha:$T_ALPHA beta:$T_BETA gamma:$T_GAMMA delta:$T_DELTA; do
  n=${a%%:*}; t=${a#*:}; m="c1-$n-$RUN"
  r=$(send "/c/conn-a/echo/$m" "$HDR: $t")
  case $n in alpha|beta) f="plain string";; gamma) f='JSON {"keyHash":"sha256:<hex>"}';; delta) f='JSON {"key","metadata"}';; esac
  [ "${r%% *}" = 200 ] && pass "C1 layout A, key agent-$n ($f) -> 200" || fail "C1 layout A, key agent-$n ($f) -> ${r}"
done
# strip + credential injection seen by the origin
rec=$(record_for "c1-alpha-$RUN")
say "         origin saw: $(echo "$rec" | jq -c '{target,sni,headers:[.headers[]|select(.[0]|test("(?i)x-adc|authorization"))|[.[0], (if (.[1]|startswith("Bearer ")) then "Bearer <\(.[1]|length-7) chars>" else "<other>" end)]]}')"
if echo "$rec" | jq -e '[.headers[][0]|ascii_downcase]|index("x-adc-gateway-token")|not' >/dev/null; then pass "C2 conn-a (with RequestHeaderModifier remove): gateway token NOT at origin"; else fail "C2 gateway token reached origin on conn-a"; fi
if echo "$rec" | jq -e --arg v "Bearer $CRED" '[.headers[]|select((.[0]|ascii_downcase)=="authorization")|.[1]]==[$v]' >/dev/null; then pass "C3 backend.auth credential injected alongside apiKeyAuthentication (Authorization: Bearer <cred>)"; else fail "C3 credential not injected as expected"; fi
[ "$(echo "$rec" | jq -r .target)" = "/c1-alpha-$RUN" ] && pass "C3b URLRewrite ReplacePrefixMatch / -> target /c1-alpha-$RUN, sni $(echo "$rec" | jq -r .sni)" || obs "C3b target $(echo "$rec" | jq -r .target)"

# ---------- C4: missing / wrong / malformed keys ----------
chk_reject() { # name path header-line
  local r; r=$(send "$2" "$3")
  local hit; hit=$(record_for "${2##*/}")
  if [ "${r%% *}" = 401 ] && [ "$hit" = null ]; then pass "$1 -> 401, not forwarded; body: ${r#* }"
  else fail "$1 -> ${r}; forwarded=$([ "$hit" = null ] && echo no || echo yes)"; fi
}
chk_reject "C4a no header"                      "/c/conn-a/echo/c4a-$RUN" ""
chk_reject "C4b wrong (random) key"             "/c/conn-a/echo/c4b-$RUN" "$HDR: $(tok)"
chk_reject "C4c empty header value"             "/c/conn-a/echo/c4c-$RUN" "$HDR;"
chk_reject "C4d valid key with 'Bearer ' prefix" "/c/conn-a/echo/c4d-$RUN" "$HDR: Bearer $T_ALPHA"
chk_reject "C4e valid key in Authorization: Bearer (wrong location)" "/c/conn-a/echo/c4e-$RUN" "Authorization: Bearer $T_ALPHA"
chk_reject "C4f keyHash entry: sending the hash itself" "/c/conn-a/echo/c4f-$RUN" "$HDR: $H_GAMMA"
chk_reject "C4g secret KEY NAME as token (agent-alpha)" "/c/conn-a/echo/c4g-$RUN" "$HDR: agent-alpha"
r=$(send "/c/none/x-$RUN" "$HDR: $T_ALPHA"); [ "${r%% *}" = 404 ] && pass "C4h unmatched path -> 404 (deny by default)" || fail "C4h unmatched path -> $r"
r=$(send "/c/conn-a/echo/c4i-$RUN" "x-adc-gateway-token: $T_ALPHA"); [ "${r%% *}" = 200 ] && pass "C4i header name case-insensitive (lower-case) -> 200" || obs "C4i lower-case header name -> ${r%% *}"

# ---------- C5: layout B (one Secret per agent, secretSelector by Connection label) ----------
r=$(send "/c/conn-b/echo/c5a-$RUN" "$HDR: $T_ALPHA"); [ "${r%% *}" = 200 ] && pass "C5a layout B: agent-alpha (Secret labelled for conn-b) -> 200" || fail "C5a layout B alpha -> $r"
chk_reject "C5b layout B: agent-beta (Secret NOT labelled for conn-b)" "/c/conn-b/echo/c5b-$RUN" "$HDR: $T_BETA"
chk_reject "C5c cross-Connection: conn-c key set has only alpha; beta" "/c/conn-c/echo/c5c-$RUN" "$HDR: $T_BETA"

# ---------- C6: does apiKeyAuthentication itself strip the header? (conn-c has no remove filter) ----------
send "/c/conn-c/echo/c6-$RUN" "$HDR: $T_ALPHA" >/dev/null
rec=$(record_for "c6-$RUN")
if echo "$rec" | jq -e '[.headers[][0]|ascii_downcase]|index("x-adc-gateway-token")' >/dev/null; then
  obs "C6 without RequestHeaderModifier the gateway token IS forwarded to the origin (apiKeyAuthentication does not strip it) -> the remove filter is required"
else obs "C6 without RequestHeaderModifier the token is NOT forwarded (apiKeyAuthentication strips it)"; fi

# ---------- C7: attach (IT-EGW-07) layout B: label beta's Secret ----------
$K -n $NS label secret sp01-gwkey-agent-beta sp01.adc.dev/conn-b=allowed --overwrite >/dev/null
s=$(wait_status "/c/conn-b/echo/c7-$RUN" "$HDR: $T_BETA" 200) && pass "C7 attach (label Secret for conn-b): beta accepted after ${s}s, no restart" || fail "C7 attach via label: $s"
# ---------- C8: attach / detach layout A: add / remove a key in the Connection Secret ----------
T_EPS=$(tok)
$K -n $NS patch secret sp01-gwkeys-conn-a --type=merge -p "{\"stringData\":{\"agent-eps\":\"$T_EPS\"}}" >/dev/null
s=$(wait_status "/c/conn-a/echo/c8a-$RUN" "$HDR: $T_EPS" 200) && pass "C8a attach (add key agent-eps to sp01-gwkeys-conn-a): accepted after ${s}s" || fail "C8a attach: $s"
$K -n $NS patch secret sp01-gwkeys-conn-a --type=json -p '[{"op":"remove","path":"/data/agent-beta"}]' >/dev/null
s=$(wait_status "/c/conn-a/echo/c8b-$RUN" "$HDR: $T_BETA" 401) && pass "C8b detach (remove key agent-beta): rejected after ${s}s" || fail "C8b detach: $s"
# ---------- C9: rotation (overlaps SP-07): change agent-alpha's value ----------
$K -n $NS patch secret sp01-gwkeys-conn-a --type=merge -p "{\"stringData\":{\"agent-alpha\":\"$T_ALPHA2\"}}" >/dev/null
s=$(wait_status "/c/conn-a/echo/c9a-$RUN" "$HDR: $T_ALPHA2" 200) && pass "C9a rotate: new value accepted after ${s}s" || fail "C9a rotate new: $s"
r=$(send "/c/conn-a/echo/c9b-$RUN" "$HDR: $T_ALPHA"); [ "${r%% *}" = 401 ] && pass "C9b rotate: old value rejected (401) immediately after" || fail "C9b rotate old -> ${r%% *}"
# ---------- C10: whole Secret deleted / recreated ----------
$K -n $NS delete secret sp01-gwkeys-conn-c >/dev/null
s=$(wait_status "/c/conn-c/echo/c10a-$RUN" "$HDR: $T_ALPHA" 401); rc=$?
r=$(send "/c/conn-c/echo/c10a2-$RUN" "$HDR: $T_ALPHA")
[ $rc = 0 ] && obs "C10a Secret deleted: formerly valid key -> ${r%% *} after ${s}s (fail closed); body: ${r#* }" || obs "C10a Secret deleted: still ${r} after ${TROUTE}s"
say "         policy status: $($K -n $NS get agentgatewaypolicy sp01-conn-c-echo-access -o json | jq -c '[.status.ancestors[]?.conditions[]?|{type,status,reason,message}]')"
mk_secret sp01-gwkeys-conn-c --from-literal=agent-alpha="$T_ALPHA"
s=$(wait_status "/c/conn-c/echo/c10b-$RUN" "$HDR: $T_ALPHA" 200) && obs "C10b Secret recreated: accepted again after ${s}s" || fail "C10b recreate: $s"

# ---------- C11: policy missing -> route is open ----------
$K -n $NS delete agentgatewaypolicy sp01-conn-c-echo-access >/dev/null
s=$(wait_status "/c/conn-c/echo/c11-$RUN" "" 200) && obs "C11 access policy deleted: request WITHOUT key -> 200 after ${s}s (the route is open without its policy: ordering matters for the adapter)" || obs "C11 access policy deleted: no-key request still rejected ($s)"
$K apply -f manifests/30-policies.yaml >/dev/null

POD1=$(gwpod)
[ "$POD0" = "$POD1" ] && pass "C12 no gateway restart during C7-C11 ($POD1)" || fail "C12 gateway pods changed: $POD0 -> $POD1"

say "-- gateway log lines for this run (apiKey related)"
$K -n $NS logs deploy/sp01-egress --since=10m 2>/dev/null | grep -E "c4a-$RUN|c1-delta-$RUN" | head -3 | cut -c1-600
say "== result: $PASS pass, $FAIL fail"
if [ "${KEEP:-0}" != 1 ]; then $K delete ns $NS --wait=true >/dev/null && say "namespace $NS deleted"; fi
exit $FAIL
