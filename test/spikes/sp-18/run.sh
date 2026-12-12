#!/usr/bin/env bash
# SP-18 (adc-6qj.15): does editing an included prompt-library ConfigMap reach the running agent?
# Re-runnable: creates the sp18-* objects in adc-runtime, runs the cases, prints
# PASS/FAIL/OBSERVED per case, deletes what it created (KEEP=1 keeps them).
# LLM calls: 5 (maxTokens 512, claude-haiku-5-5; answers are ~10 tokens). Session get/upgrade via kagent gRPC with grpcurl
# (docker image fullstorydev/grpcurl, --network host; the kagent CLI cannot send a Bearer JWT,
# which trusted-proxy mode requires). SKIP_UPGRADE=1 skips the session-upgrade case.
set -uo pipefail
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
CTX=kind-agent-dev-console-dev
NS=adc-runtime
AGENT=sp18-a
PORT=18318
OUT=${OUT:-/tmp/sp18-out}; mkdir -p "$OUT"
k() { kubectl --context "$CTX" "$@"; }
ts() { date +%s.%N; }
since() { awk -v a="$1" -v b="$(ts)" 'BEGIN{printf "%.1f", b-a}'; }
pass() { printf 'PASS      %s\n' "$*"; }
fail() { printf 'FAIL      %s\n' "$*"; }
obs() { printf 'OBSERVED  %s\n' "$*"; }
log() { printf '          %s\n' "$*"; }

run_id=$(date +%H%M%S)
W1="ORCHID-$run_id"
W2="PELICAN-$run_id"

set_prompt() { # $1 = code word, $2 = optional extra key/value JSON
  k -n "$NS" create configmap sp18-prompt \
    --from-literal=prompt="The code word is $1." ${2:+"--from-literal=$2"} \
    --dry-run=client -o json |
    jq '.metadata.labels={"kagent.dev/prompt-library":"true"}' | k apply -f - >/dev/null
}
status() { k -n "$NS" get agent "$AGENT" -o json | jq -r \
  '"gen=\(.metadata.generation) obsGen=\(.status.observedGeneration) desired=\(.status.desiredRevision[0:12]) latestOK=\(.status.latestSuccessfulRevision[0:12]) ready=\([.status.conditions[]?|select(.type=="Ready")|.status+"/"+.reason]|join(""))"'; }
desired() { k -n "$NS" get agent "$AGENT" -o jsonpath='{.status.desiredRevision}'; }
latest() { k -n "$NS" get agent "$AGENT" -o jsonpath='{.status.latestSuccessfulRevision}'; }
ready() { k -n "$NS" get agent "$AGENT" -o jsonpath='{.status.conditions[?(@.type=="Ready")].status}'; }
pods() { k -n "$NS" get pods -o json | jq -r '[.items[] | "\(.metadata.name) restarts=\([.status.containerStatuses[]?.restartCount]|add) started=\(.status.startTime)"] | join("; ")'; }

# Wait until latestSuccessfulRevision != $1 and == desired and Ready; prints seconds.
wait_new_revision() { local old="$1" t0="$2" n="${3:-600}" d l
  for _ in $(seq 1 "$n"); do
    d=$(desired); l=$(latest)
    if [ -n "$l" ] && [ "$l" != "$old" ] && [ "$l" = "$d" ] && [ "$(ready)" = True ]; then since "$t0"; return 0; fi
    sleep 0.5
  done; return 1; }

# A2A SendMessage (sync). $1 text, $2 optional contextId. Sets ANS_TEXT, ANS_CTX.
b64url() { openssl base64 -A | tr '+/' '-_' | tr -d '='; }
jwt() { local h p s
  h=$(printf '{"alg":"HS256","typ":"JWT"}' | b64url)
  p=$(printf '{"iss":"sp18","sub":"endpoint:sp18","exp":%s}' "$(( $(date +%s) + 600 ))" | b64url)
  s=$(printf '%s.%s' "$h" "$p" | openssl dgst -sha256 -hmac sp18 -binary | b64url)
  printf '%s.%s.%s' "$h" "$p" "$s"; }
ask() { local body ans
  body=$(jq -nc --arg id "$(cat /proc/sys/kernel/random/uuid)" --arg t "$1" --arg c "${2:-}" \
    '{jsonrpc:"2.0",id:1,method:"SendMessage",params:{message:({messageId:$id,role:"ROLE_USER",parts:[{text:$t}]} + (if $c=="" then {} else {contextId:$c} end))}}')
  ans=$(curl -sS -m 240 "http://127.0.0.1:$PORT/agents/$NS/$AGENT" -H 'Content-Type: application/json' \
    -H 'A2A-Version: 1.0' -H "Authorization: Bearer $(jwt)" -d "$body" 2>&1)
  ASKN=$(( ${ASKN:-0} + 1 )); printf '%s\n' "$ans" > "$OUT/ask-$ASKN.json"
  ANS_TEXT=$(jq -r '.result.task // .result | [(.artifacts // [])[].parts[]?.text, (.status.message.parts // [])[].text, (.parts // [])[].text] | map(select(. != null)) | join(" ")' <<<"$ans" 2>/dev/null)
  ANS_CTX=$(jq -r '.result.task // .result | .contextId // empty' <<<"$ans" 2>/dev/null)
  [ -n "$ANS_TEXT" ] || ANS_TEXT="(no text) $(head -c 300 <<<"$ans")"; }
Q="What is the code word?"
GRPCURL_IMAGE=fullstorydev/grpcurl:v1.9.3
grpc() { # $1 method, $2 JSON request
  docker run --rm --network host "$GRPCURL_IMAGE" -plaintext -H "authorization: Bearer $(jwt)" \
    -d "$2" "127.0.0.1:$PORT" "kagent.api.v1.SessionService/$1" 2>&1; }
sess() { grpc GetSession "{\"session_id\":\"$1\"}" | jq -c '.session | {preparedRevision: .preparedRevision[0:12], availableRevision: (.availableRevision // "")[0:12], state}' 2>/dev/null; }

cleanup() {
  kill "${PF:-}" 2>/dev/null
  if [ "${KEEP:-}" != 1 ]; then
    k delete -f "$HERE/manifests.yaml" --ignore-not-found --wait=true >/dev/null 2>&1
    k -n "$NS" delete configmap sp18-prompt --ignore-not-found >/dev/null 2>&1
    k -n "$NS" delete secret sp18-anthropic --ignore-not-found >/dev/null 2>&1
  fi; }
trap cleanup EXIT

echo "== versions"
k -n kagent get deploy kagent-controller -o jsonpath='{range .spec.template.spec.containers[*]}{.image}{"\n"}{end}' | sed 's/^/          /'
k -n "$NS" get workerpool kagent-default -o jsonpath='          workerImage {.spec.workerImage}{"\n"}'

echo "== setup (code word W1=$W1)"
set_prompt "$W1"
k apply -f "$HERE/manifests.yaml" >/dev/null
k -n "$NS" wait --for=condition=Ready externalsecret/sp18-anthropic --timeout=60s >/dev/null || { fail "ExternalSecret sp18-anthropic not Ready"; exit 1; }
t0=$(ts)
if ! secs=$(wait_new_revision "" "$t0"); then fail "Agent $AGENT never Ready: $(status)"; exit 1; fi
REV1=$(latest)
log "Agent Ready after ${secs}s: $(status)"
log "pods: $(pods)"
PODS1=$(pods)

k -n kagent port-forward svc/kagent-controller "$PORT:8083" >/dev/null 2>&1 & PF=$!
for _ in $(seq 1 30); do curl -s -o /dev/null "http://127.0.0.1:$PORT/" && break; sleep 0.5; done

echo "== C1 baseline: new conversation answers W1"
ask "$Q"; CTX1=$ANS_CTX
if grep -q "$W1" <<<"$ANS_TEXT"; then pass "C1 answered '$ANS_TEXT' (contextId $CTX1)"; else fail "C1 answered '$ANS_TEXT'"; fi

echo "== S0 open a second conversation before the edit, without mentioning the code word"
ask "Reply with the single word OK."; CTX0=$ANS_CTX
log "S0 answered '$ANS_TEXT' (contextId $CTX0)"

echo "== C2 edit sp18-prompt data.prompt to W2=$W2 (nothing else changed)"
GEN_BEFORE=$(k -n "$NS" get agent "$AGENT" -o jsonpath='{.metadata.generation}')
TGEN_BEFORE=$(k -n "$NS" get agenttemplate sp18-tpl -o jsonpath='{.metadata.generation}')
t0=$(ts); set_prompt "$W2"
# first moment desiredRevision changes
t_des=""; for _ in $(seq 1 600); do [ "$(desired)" != "$REV1" ] && { t_des=$(since "$t0"); break; }; sleep 0.25; done
if secs=$(wait_new_revision "$REV1" "$t0"); then
  REV2=$(latest)
  pass "C2 new revision without any other change: desiredRevision changed after ${t_des}s, latestSuccessfulRevision + Ready after ${secs}s (${REV1:0:12} -> ${REV2:0:12})"
else
  fail "C2 no new successful revision within 300s: $(status)"; REV2=""
fi
GEN_AFTER=$(k -n "$NS" get agent "$AGENT" -o jsonpath='{.metadata.generation}')
TGEN_AFTER=$(k -n "$NS" get agenttemplate sp18-tpl -o jsonpath='{.metadata.generation}')
obs "C2 Agent generation $GEN_BEFORE -> $GEN_AFTER, AgentTemplate generation $TGEN_BEFORE -> $TGEN_AFTER; $(status)"
PODS2=$(pods)
if [ "$PODS1" = "$PODS2" ]; then obs "C2 pods in $NS unchanged (no pod restart/rollout): $PODS2"; else obs "C2 pods changed: before [$PODS1] after [$PODS2]"; fi

echo "== C3 new conversation after the edit answers W2"
ask "$Q"; CTX3=$ANS_CTX
if grep -q "$W2" <<<"$ANS_TEXT"; then pass "C3 answered '$ANS_TEXT' (new contextId $CTX3)"
else fail "C3 answered '$ANS_TEXT'"; fi

echo "== C4 follow-up in conversation S0 opened before the edit (code word never in its history; $CTX0)"
log "S0 session: $(sess "$CTX0")"
ask "$Q" "$CTX0"
if grep -q "$W1" <<<"$ANS_TEXT"; then obs "C4 existing session still pinned to the old revision: answered '$ANS_TEXT'"
elif grep -q "$W2" <<<"$ANS_TEXT"; then obs "C4 existing session sees the new prompt: answered '$ANS_TEXT'"
else obs "C4 answered '$ANS_TEXT'"; fi

if [ "${SKIP_UPGRADE:-}" != 1 ]; then
  echo "== C5 UpgradeSession (gRPC) on S0, then ask again in S0"
  # FailedPrecondition "runtime suspension has not settled" while the Actor is being suspended
  # after the last turn is transient: retry every 3 s for up to 120 s.
  t0=$(ts); for i in $(seq 1 40); do
    up=$(grpc UpgradeSession "{\"session_id\":\"$CTX0\"}"); printf '%s\n' "$up" >> "$OUT/upgrade.txt"
    jq -e .session >/dev/null 2>&1 <<<"$up" && break
    log "UpgradeSession attempt $i: $(grep -o 'Message: .*' <<<"$up" | head -1)"; sleep 3
  done
  log "UpgradeSession took $(since "$t0")s"
  log "UpgradeSession $CTX0 -> $(jq -c '.session | {preparedRevision: .preparedRevision[0:12], availableRevision: (.availableRevision // "")[0:12], state}' <<<"$up" 2>/dev/null || head -c 300 <<<"$up")"
  log "S0 session after upgrade: $(sess "$CTX0")"
  ask "$Q" "$CTX0"
  if grep -q "$W2" <<<"$ANS_TEXT"; then obs "C5 after upgrade the old conversation answers '$ANS_TEXT' (new prompt)"
  else obs "C5 after upgrade the old conversation answers '$ANS_TEXT'"; fi
fi

echo "== C6 add an unrelated key to sp18-prompt (not included): new revision?"
REVB=$(latest); t0=$(ts); set_prompt "$W2" "unused=not-referenced"
log "sp18-prompt keys now: $(k -n "$NS" get configmap sp18-prompt -o jsonpath='{.data}')"
if secs=$(wait_new_revision "$REVB" "$t0" 120); then obs "C6 unrelated key DOES produce a new revision after ${secs}s (${REVB:0:12} -> $(latest | cut -c1-12))"
else obs "C6 unrelated key: no new revision within 60s (still ${REVB:0:12}; desired $(desired | cut -c1-12))"; fi

echo "== C7 revert data.prompt to W1: revision id content-addressed?"
REVB=$(latest); t0=$(ts); set_prompt "$W1"
if secs=$(wait_new_revision "$REVB" "$t0"); then
  if [ "$(latest)" = "$REV1" ]; then obs "C7 revert returns to the original revision id ${REV1:0:12} after ${secs}s (content hash of the resolved revision)"
  else obs "C7 revert gives a different revision id $(latest | cut -c1-12) after ${secs}s (original ${REV1:0:12})"; fi
else obs "C7 no new revision after revert within 300s: $(status)"; fi
