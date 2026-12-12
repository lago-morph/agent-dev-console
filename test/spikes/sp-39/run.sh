#!/usr/bin/env bash
# SP-39 (V-34): can agentgateway send Authorization: Basic base64(<username>:<token>) built from a
# stored token (Secret value, as stored) and a configured username?
# Idempotent. Prints PASS/FAIL/OBSERVED per case. CLEANUP=1 deletes everything at the end
# (CLEANUP_ONLY=1 deletes and exits). Needs the dev cluster, adc-stubs (echo-origin, a2a-caller)
# and the adc-system/adc-private-ca ConfigMap.
set -uo pipefail
cd "$(dirname "$0")"
K="kubectl --context kind-agent-dev-console-dev"
NS=spike-sp39
GW=http://sp39-egress.$NS.svc:8080
X="$K -n adc-stubs exec deploy/a2a-caller --"
REC=http://echo-origin.adc-stubs.svc:9090/_requests
fails=0

cleanup() {
  $K delete -f manifests/case-a.yaml -f manifests/case-b.yaml -f manifests/case-c.yaml \
    -f manifests/case-d.yaml -f manifests/case-e.yaml --ignore-not-found >/dev/null
  $K delete ns $NS --ignore-not-found --wait=true >/dev/null
  echo "cleaned up namespace $NS"
}
[ "${CLEANUP_ONLY:-0}" = 1 ] && { cleanup; exit 0; }

pass() { echo "PASS     $*"; }
fail() { echo "FAIL     $*"; fails=$((fails+1)); }
obs()  { echo "OBSERVED $*"; }

TOKEN=sp39CanaryToken_9f3c2a      # fake canary, not a real credential
USERNAME=x-access-token

# --- setup -------------------------------------------------------------------------------
$K apply -f manifests/base.yaml >/dev/null
$K -n $NS create secret generic sp39-cred-widgets-token --from-literal=value="$TOKEN" \
  --dry-run=client -o yaml | $K apply -f - >/dev/null          # reset the token (case 6 rotates it)
$K -n adc-system get cm adc-private-ca -o json \
  | jq --arg ns $NS '{apiVersion,kind,data,metadata:{name:.metadata.name,namespace:$ns}}' \
  | $K apply -f - >/dev/null
$K apply -f manifests/case-a.yaml -f manifests/case-b.yaml -f manifests/case-c.yaml \
  -f manifests/case-d.yaml -f manifests/case-e.yaml >/dev/null
$K -n $NS wait --for=condition=Programmed gateway/sp39-egress --timeout=120s >/dev/null
$K -n $NS rollout status deploy/sp39-egress --timeout=120s >/dev/null
sleep 10   # let xDS settle (Secret reset)

RUN=$(date +%s)
get() { # $1 case, $2 marker, rest = extra curl args; prints http code
  local c=$1 m=$2; shift 2
  $X curl -s -o /dev/null -w '%{http_code}' "$@" \
    "$GW/c/sp39-$c/git/acme/widgets/info/refs?service=git-upload-pack&m=sp39-$RUN-$m"
}
hdr() { # $1 marker, $2 header name -> value recorded by echo-origin ("" if absent)
  $X curl -s "$REC" | jq -r --arg m "m=sp39-$RUN-$1" --arg h "$2" \
    '[.requests[]|select(.target|endswith($m))][-1].headers // [] | map(select(.[0]==$h))[0][1] // ""'
}
b64() { printf '%s' "$1" | base64 -w0; }
EXPECT="Basic $(b64 "$USERNAME:$TOKEN")"

# --- 1. case A: secretRef -> temp header, backend.transformation builds Basic ---------------
code=$(get a a1)
got=$(hdr a1 authorization); tmp=$(hdr a1 x-adc-git-token)
[ "$code" = 200 ] && [ "$got" = "$EXPECT" ] && [ -z "$tmp" ] \
  && pass "1 case A (temp header + backend transformation): authorization='$got', temp header removed" \
  || fail "1 case A: code=$code authorization='$got' (want '$EXPECT') x-adc-git-token='$tmp'"

# --- 2. case B: secretRef -> Authorization (no prefix), rewritten in place ------------------
code=$(get b b1); got=$(hdr b1 authorization)
[ "$code" = 200 ] && [ "$got" = "$EXPECT" ] \
  && pass "2 case B (Authorization in place): authorization='$got'" \
  || fail "2 case B: code=$code authorization='$got'"

# --- 3. case C: username from a route RequestHeaderModifier, no CEL literal ----------------
code=$(get c c1 -H 'X-ADC-Git-User: evil'); got=$(hdr c1 authorization); u=$(hdr c1 x-adc-git-user)
[ "$code" = 200 ] && [ "$got" = "$EXPECT" ] && [ -z "$u" ] \
  && pass "3 case C (username via route header, client value overridden): authorization='$got'" \
  || fail "3 case C: code=$code authorization='$got' x-adc-git-user='$u'"

# --- 4. client-supplied Authorization / temp header are overwritten -----------------------
code=$(get a spoof -H 'Authorization: Basic Zm9vOmJhcg==' -H 'X-ADC-Git-Token: evil')
got=$(hdr spoof authorization)
[ "$got" = "$EXPECT" ] && pass "4 client Authorization + X-ADC-Git-Token overwritten by the stored token" \
  || fail "4 spoof: authorization='$got'"

# --- 5. POST git-receive-pack carries it too -----------------------------------------------
$X curl -s -o /dev/null -X POST -H 'Content-Type: application/x-git-receive-pack-request' \
  --data-binary 0000 "$GW/c/sp39-a/git/acme/widgets/git-receive-pack?m=sp39-$RUN-post" >/dev/null
got=$(hdr post authorization)
[ "$got" = "$EXPECT" ] && pass "5 POST git-receive-pack: authorization='$got'" || fail "5 POST: '$got'"

# --- 6. rotation: Secret change (with trailing newline) picked up without restart -----------
ROT=sp39RotatedToken_77e1
$K -n $NS create secret generic sp39-cred-widgets-token --from-literal=value="$ROT"$'\n' \
  --dry-run=client -o yaml | $K apply -f - >/dev/null
want="Basic $(b64 "$USERNAME:$ROT")"; got=""; t0=$(date +%s)
for i in $(seq 1 24); do
  get a rot$i >/dev/null; got=$(hdr rot$i authorization)
  [ "$got" = "$want" ] && break; sleep 5
done
[ "$got" = "$want" ] && pass "6 rotation picked up in ~$(( $(date +%s)-t0 ))s, trailing newline trimmed: '$got'" \
  || fail "6 rotation: '$got' (want '$want')"

# --- 7. real git client (dumb fallback against echo-origin; smart protocol needs a git server)
$K -n $NS run sp39-git --image=alpine/git:latest --restart=Never --command -- sleep 600 \
  >/dev/null 2>&1 || true
$K -n $NS wait --for=condition=Ready pod/sp39-git --timeout=180s >/dev/null
SINCE=$($X curl -s "$REC" | jq '[.requests[].seq]|max')
$K -n $NS exec sp39-git -- git ls-remote "$GW/c/sp39-a/git/acme/widgets" >/dev/null 2>&1
got=$($X curl -s "$REC?since=$SINCE" | jq -r '[.requests[]|select(.target=="/acme/widgets/info/refs?service=git-upload-pack")
  |select((.headers|map(select(.[0]=="user-agent"))[0][1]//"")|startswith("git/"))][-1].headers
  |map(select(.[0]=="authorization"))[0][1] // ""')
[ "$got" = "$want" ] && pass "7 git ls-remote (git client) request carried '$got'" \
  || fail "7 git client: '$got'"
$K -n $NS delete pod sp39-git --ignore-not-found --wait=false >/dev/null

# --- 8. ordering control: traffic-phase transformation runs before backend.auth ------------
get d d1 >/dev/null; got=$(hdr d1 authorization); tmp=$(hdr d1 x-adc-git-token)
obs "8 case D (traffic.transformation): authorization='$got', x-adc-git-token='${tmp:+<token as stored>}' (Basic not built; temp header leaks)"

# --- 9. failure mode: referenced Secret missing ---------------------------------------------
get e e1 -H 'Authorization: Basic Zm9vOmJhcg==' >/dev/null; got=$(hdr e1 authorization)
st=$($K -n $NS get agentgatewaypolicy sp39-e-git-cred -o jsonpath='{.status.ancestors[0].conditions[0].message}')
obs "9 case E (Secret missing): policy status '$st'; request forwarded with authorization='$got' (= base64('$USERNAME:'))"

# --- 10. token not in gateway logs -----------------------------------------------------------
n=$($K -n $NS logs deploy/sp39-egress --tail=2000 | grep -c -e "$TOKEN" -e "$ROT" -e "$(b64 "$USERNAME:")" || true)
[ "$n" = 0 ] && pass "10 token / Basic value not in gateway logs" || fail "10 token in logs ($n lines)"

[ "${CLEANUP:-0}" = 1 ] && cleanup
echo "failures: $fails"
exit $fails
