#!/usr/bin/env bash
# SP-07 (adc-6qj.8, 06 GAP-20, 07 §6): is a changed Secret value used by kagent without restart?
#   Agent sp07-a (adc-runtime, ModelConfig sp07-stub -> stub-llm, EgressPolicy sp07-a-egress)
#     model call:  agent -> Substrate egress (injects x-api-key from Secret sp07-model-key) -> stub-llm
#                  (stub-llm records sha256 of x-api-key)
#     egress call: agent shell (#script:sh wget) -> Substrate egress (injects X-ADC-Gateway-Token from
#                  Secret sp07-a-gw-token) -> own Gateway sp07-egress (spike-sp07) -> echo-origin
#                  raw route: no check/strip, echo-origin records the injected token;
#                  full route: apiKeyAuthentication (Secret sp07-gwkeys) + strip, 06 §2.4 shape.
# Phase A: plain Secrets changed with kubectl. Phase B: ExternalSecrets from Vault, value written to
# Vault + force-sync bump (SP-15), end to end.
# Usage: run.sh          set up (idempotent), run all cases, print PASS/FAIL/OBSERVED per case
#        run.sh cleanup  delete everything this spike created (incl. Vault paths adc/spikes/sp07/*)
# Values are random per run and never printed; records are mapped to labels (v1/v2/t1/t2/...).
set -uo pipefail
here=$(cd "$(dirname "$0")" && pwd)
M=$here/manifests
K="kubectl --context kind-agent-dev-console-dev"
GW=http://sp07-egress.spike-sp07.svc.cluster.local:8080
PORT=${PORT:-18307}
POLL_MAX=${POLL_MAX:-180}   # seconds to wait for a new value to be used

vault() { jq -r .root_token ~/.secrets/agent-dev-console/vault |
  $K -n vault exec -i vault-0 -- sh -c 'export VAULT_TOKEN=$(cat); vault "$@"' sh "$@"; }

if [[ ${1:-} == cleanup ]]; then
  $K delete -f "$M/01-kagent.yaml" --ignore-not-found
  $K delete -f "$M/10-eso.yaml" --ignore-not-found
  $K -n adc-runtime delete secret sp07-model-key sp07-a-gw-token --ignore-not-found
  $K delete -f "$M/00-gateway.yaml" --ignore-not-found   # includes namespace spike-sp07
  for p in credentials/sp07-model-key gateway-tokens/sp07-a; do
    vault kv metadata delete -mount=adc "spikes/sp07/$p" >/dev/null 2>&1 || true; done
  exit 0
fi

tmp=$(mktemp -d); trap 'rm -rf "$tmp"; [[ -n ${pf:-} ]] && kill $pf 2>/dev/null' EXIT
rnd() { openssl rand -hex 24 | tr -d '\n'; }
declare -A VAL          # label -> secret value (never printed)
for l in v1 v2 v3 t1 t2 t3; do VAL[$l]="sp07-$l-$(rnd)"; done
sha() { printf %s "$1" | sha256sum | cut -d' ' -f1; }
label_of_hash() { local h=$1 l; for l in "${!VAL[@]}"; do [[ $(sha "${VAL[$l]}") == "$h" ]] && { echo "$l"; return; }; done
  [[ $(sha kagent-credential-injected) == "$h" ]] && { echo placeholder; return; }; echo "other"; }
label_of_value() { local v=$1 l; [[ -z $v ]] && { echo absent; return; }
  for l in "${!VAL[@]}"; do [[ ${VAL[$l]} == "$v" ]] && { echo "$l"; return; }; done
  [[ $v == kagent-credential-injected ]] && { echo placeholder; return; }; echo other; }

sec() { # ns name key label
  printf %s "${VAL[$4]}" > "$tmp/v"
  $K -n "$1" create secret generic "$2" --from-file="$3=$tmp/v" --dry-run=client -o yaml |
    $K label --local -f - adc.dev/spike=sp-07 -o yaml | $K apply -f - >/dev/null; rm -f "$tmp/v"; }
gwkeys() { # labels... -> Secret sp07-gwkeys with key sp07-a (first) and sp07-a-next (second)
  local args=() i=0 k; for l in "$@"; do k=sp07-a; ((i)) && k=sp07-a-next; printf %s "${VAL[$l]}" > "$tmp/g$i"
    args+=(--from-file="$k=$tmp/g$i"); i=$((i+1)); done
  $K -n spike-sp07 create secret generic sp07-gwkeys "${args[@]}" --dry-run=client -o yaml |
    $K label --local -f - adc.dev/spike=sp-07 -o yaml | $K apply -f - >/dev/null; rm -f "$tmp"/g*; }

# ---- A2A client -----------------------------------------------------------------------------
start_pf() { $K -n kagent port-forward svc/kagent-controller "$PORT:8083" >/dev/null 2>&1 & pf=$!
  for _ in $(seq 1 30); do curl -s -o /dev/null "http://127.0.0.1:$PORT/" && return; sleep 0.5; done; }
jwt() { local b64 jh jp js
  b64() { openssl base64 -A | tr '+/' '-_' | tr -d '='; }
  jh=$(printf '{"alg":"HS256","typ":"JWT"}' | b64)
  jp=$(printf '{"iss":"sp07","sub":"spike:sp07","exp":%s}' "$(( $(date +%s) + 600 ))" | b64)
  js=$(printf '%s.%s' "$jh" "$jp" | openssl dgst -sha256 -hmac sp07 -binary | b64); echo "$jh.$jp.$js"; }
ask() { # text [contextId] -> "<state>\t<contextId>\t<text>"
  local body; body=$(jq -nc --arg id "$(cat /proc/sys/kernel/random/uuid)" --arg t "$1" --arg c "${2:-}" \
    '{jsonrpc:"2.0",id:1,method:"SendMessage",params:{message:({messageId:$id,role:"ROLE_USER",parts:[{text:$t}]}
      + (if $c=="" then {} else {contextId:$c} end))}}')
  curl -sS -m 240 "http://127.0.0.1:$PORT/agents/adc-runtime/sp07-a" -H 'Content-Type: application/json' \
    -H 'A2A-Version: 1.0' -H "Authorization: Bearer $(jwt)" -d "$body" |
    jq -r '(.result.task // .result // .) as $t | [($t.status.state // ("ERR " + (.error|tostring))), ($t.contextId // ""),
      ([($t.artifacts // [])[].parts[]?.text, ($t.status.message.parts // [])[].text] | map(select(.!=null)) | join(" ") | gsub("\n";" "))] | @tsv'; }
# One probe = one A2A message whose model turn runs wget through the egress raw route and the
# full route; afterwards: which model key reached stub-llm, which token reached the gateway.
probe_msg() { # marker
  printf "#script:sh 'wget -q -T 10 -O /dev/null --header \"X-ADC-Gateway-Token: kagent-credential-injected\" %s/c/sp07-raw/echo/%s; echo raw=\$?; wget -S -T 10 -O /dev/null --header \"X-ADC-Gateway-Token: kagent-credential-injected\" %s/c/sp07-full/echo/%s 2>&1 | grep -o \"HTTP/1.1 [0-9]*\" | head -1'" \
    "$GW" "$1-raw" "$GW" "$1-full"; }
seq_of() { $K -n adc-stubs exec deploy/a2a-caller -- curl -s "http://$1:9090/_requests" | jq '[.requests[].seq]|max // 0'; }
model_keys() { # marker -> labels of the x-api-key hashes stub-llm saw for requests carrying marker
  $K -n adc-stubs exec deploy/a2a-caller -- curl -s "http://stub-llm:9090/_requests?since=$SL" |
    jq -r --arg m "$1" '.requests[]|select(.body|contains($m))|.headers[]|select(.[0]|ascii_downcase=="x-api-key")|.[1]|capture("sha256=(?<h>[0-9a-f]+)").h' |
    while read -r h; do label_of_hash "$h"; done | sort | uniq -c | awk '{printf "%s%sx%s", (NR>1?",":""), $2, $1}'; }
gw_token() { # marker -> label of the X-ADC-Gateway-Token value echo-origin saw on the raw route
  local v; v=$($K -n adc-stubs exec deploy/a2a-caller -- curl -s "http://echo-origin:9090/_requests?since=$SE" |
    jq -r --arg m "$1-raw" '[.requests[]|select(.target|contains($m))|.headers[]|select(.[0]|ascii_downcase=="x-adc-gateway-token")|.[1]]|first // ""')
  label_of_value "$v"; }
full_seen() { $K -n adc-stubs exec deploy/a2a-caller -- curl -s "http://echo-origin:9090/_requests?since=$SE" |
  jq --arg m "$1-full" '[.requests[]|select(.target|contains($m))]|length'; }
PROBE_N=0
probe() { # [contextId] -> sets P_STATE P_CTX P_TEXT P_KEY P_TOK P_FULL ; prints one line
  PROBE_N=$((PROBE_N+1)); local m="sp07-$run-p$PROBE_N" r
  r=$(ask "$(probe_msg "$m")" "${1:-}"); IFS=$'\t' read -r P_STATE P_CTX P_TEXT <<<"$r"
  P_KEY=$(model_keys "$m"); P_TOK=$(gw_token "$m"); P_FULL=$(grep -o 'HTTP/1.1 [0-9]*' <<<"$P_TEXT" | head -1 | cut -d' ' -f2)
  printf '  probe %-3s t=%5.1fs ctx=…%s state=%s model-key=%s gw-token(raw)=%s full-route=%s\n' \
    "$PROBE_N" "$(elapsed)" "${P_CTX: -6}" "${P_STATE#TASK_STATE_}" "${P_KEY:-none}" "$P_TOK" "${P_FULL:-?}"; }
T0=$(date +%s.%N); mark() { T0=$(date +%s.%N); }
elapsed() { echo "$(date +%s.%N) - $T0" | bc; }
agent_state() { $K -n adc-runtime get agent sp07-a -o json | jq -r \
  '"gen=\(.metadata.generation) desiredRev=\(.status.desiredRevision[0:12]) latestRev=\(.status.latestSuccessfulRevision[0:12]) ready=\(.status.conditions[]|select(.type=="Ready")|.status+"@"+.lastTransitionTime)"'; }
mc_hash() { $K -n adc-runtime get modelconfig sp07-stub -o jsonpath='{.status.secretHash}' | cut -c1-12; }
pods_state() { $K get pods -n adc-runtime -o json | jq -r '[.items[]|"\(.metadata.name) restarts=\([.status.containerStatuses[].restartCount]|add) start=\(.status.startTime)"]|join("; ")'; }
cred_resolves() { # since RFC3339 -> count of credential resolutions by the provider for our Secrets
  $K -n ate-system logs deploy/k8s-credential-provider --since-time="$1" 2>/dev/null | grep -c '"secret":"sp07-'; }

say() { echo "$*"; }
verdict() { if [[ $1 == OBSERVED ]]; then echo "OBSERVED $2: $3"; elif [[ $1 == 0 ]]; then echo "PASS $2: $3"; else echo "FAIL $2: $3"; fi; }

# ---- setup (phase A: plain Secrets) -----------------------------------------------------------
setup_a() {
  $K delete -f "$M/10-eso.yaml" --ignore-not-found >/dev/null 2>&1   # re-run: back to plain Secrets
  $K apply -f "$M/00-gateway.yaml" >/dev/null
  $K -n adc-system get cm adc-private-ca -o json |
    jq '{apiVersion,kind,data,metadata:{name:.metadata.name,namespace:"spike-sp07"}}' | $K apply -f - >/dev/null
  sec adc-runtime sp07-model-key value v1
  sec adc-runtime sp07-a-gw-token token t1
  gwkeys t1
  $K apply -f "$M/01-kagent.yaml" >/dev/null
  $K -n spike-sp07 wait --for=condition=Programmed gateway/sp07-egress --timeout=180s >/dev/null
  $K -n adc-runtime wait --for=condition=Ready agent/sp07-a --timeout=400s >/dev/null
}

# poll with fresh contexts (and optionally an existing context) until predicate holds
poll_until() { # description predicate-function [contextId]
  local desc=$1 pred=$2 ctx=${3:-}
  while :; do probe "$ctx"; $pred && { DELAY=$(elapsed); return 0; }
    (( $(echo "$(elapsed) > $POLL_MAX" | bc) )) && { DELAY=timeout; return 1; }; sleep 1; done; }

run=$(openssl rand -hex 3)
say "=== SP-07 run $run $(date -u +%FT%TZ) ==="
setup_a
start_pf
SL=$(seq_of stub-llm); SE=$(seq_of echo-origin)
say "Agent: $(agent_state) | ModelConfig secretHash=$(mc_hash)"
say "Pods adc-runtime: $(pods_state)"

# A0 baseline
say "--- A0 baseline (v1, t1)"; mark
probe; CTX_OLD=$P_CTX
[[ $P_KEY == v1x* && $P_TOK == t1 && $P_FULL == 200 ]]; A0=$?
verdict $A0 A0 "baseline: stub-llm got model key v1 ($P_KEY), gateway got token t1 ($P_TOK), full route $P_FULL"
probe "$CTX_OLD"
verdict OBSERVED A0b "second turn in the same context: model-key=$P_KEY token=$P_TOK full=$P_FULL"

# A1 model key change (plain Secret), new contexts and the old context
say "--- A1 change Secret sp07-model-key v1 -> v2 (kubectl apply)"
REV_BEFORE=$(agent_state); MC_BEFORE=$(mc_hash); PODS_BEFORE=$(pods_state); TS=$(date -u +%FT%TZ)
mark; sec adc-runtime sp07-model-key value v2
key_is_v2() { [[ $P_KEY == v2x* ]]; }
probe "$CTX_OLD"; A1_OLDCTX_FIRST=$P_KEY
poll_until "new context uses v2" key_is_v2; A1_DELAY=$DELAY; A1_N=$PROBE_N
probe "$CTX_OLD"; A1_OLDCTX=$P_KEY
sleep 5
REV_AFTER=$(agent_state); MC_AFTER=$(mc_hash); PODS_AFTER=$(pods_state)
[[ $A1_DELAY != timeout ]]; verdict $? A1 "new context uses the changed model key after ${A1_DELAY}s (first probe in old context right after the change: $A1_OLDCTX_FIRST; old context after: $A1_OLDCTX)"
verdict OBSERVED A1r "ModelConfig secretHash $MC_BEFORE -> $MC_AFTER; Agent before [$REV_BEFORE] after [$REV_AFTER]"
[[ $PODS_BEFORE == "$PODS_AFTER" ]]; verdict $? A1p "no pod in adc-runtime restarted/replaced ($PODS_AFTER)"
verdict OBSERVED A1c "credential-provider resolutions of sp07-* Secrets since the change: $(cred_resolves "$TS")"

# A2 gateway token change (plain Secrets). 06 §2.4 has one key per agent; first with overlap
# (gateway accepts t1 and t2, then agent side changes), then without overlap (both sides at once).
say "--- A2 gateway token, with overlap: sp07-gwkeys {t1,t2}, then sp07-a-gw-token t1 -> t2"
gwkeys t1 t2; sleep 3
REV_BEFORE=$(agent_state); TS=$(date -u +%FT%TZ)
mark; sec adc-runtime sp07-a-gw-token token t2
tok_is_t2() { [[ $P_TOK == t2 ]]; }
probe "$CTX_OLD"; A2_OLDCTX_FIRST=$P_TOK
poll_until "new context injects t2" tok_is_t2; A2_DELAY=$DELAY; A2_FULL=$P_FULL
probe "$CTX_OLD"; A2_OLDCTX=$P_TOK
[[ $A2_DELAY != timeout && $A2_FULL == 200 ]]; verdict $? A2 "new context injects the changed gateway token after ${A2_DELAY}s, full route $A2_FULL (old context right after: $A2_OLDCTX_FIRST; old context after: $A2_OLDCTX)"
verdict OBSERVED A2r "Agent after [$(agent_state)] (before [$REV_BEFORE]); provider resolutions since: $(cred_resolves "$TS")"

say "--- A3 gateway token, no overlap: sp07-gwkeys {t3} and sp07-a-gw-token t3 at the same time"
mark; gwkeys t3; sec adc-runtime sp07-a-gw-token token t3
ok_t3() { [[ $P_TOK == t3 && $P_FULL == 200 ]]; }
poll_until "full route 200 with t3" ok_t3; A3_DELAY=$DELAY
[[ $A3_DELAY != timeout ]]; verdict $? A3 "06 shape (one key per agent) rotated on both sides at once: full route 200 again after ${A3_DELAY}s (probes in between listed above)"

# ---- phase B: ESO end to end ------------------------------------------------------------------
say "--- B setup: Secrets taken over by ExternalSecrets (Vault adc/spikes/sp07/*), values v1/t1"
vault kv put -mount=adc spikes/sp07/credentials/sp07-model-key "value=${VAL[v1]}" >/dev/null
vault kv put -mount=adc spikes/sp07/gateway-tokens/sp07-a "token=${VAL[t1]}" >/dev/null
$K -n adc-runtime delete secret sp07-model-key sp07-a-gw-token >/dev/null
$K -n spike-sp07 delete secret sp07-gwkeys >/dev/null
$K apply -f "$M/10-eso.yaml" >/dev/null
for es in adc-runtime/sp07-model-key adc-runtime/sp07-a-gw-token spike-sp07/sp07-gwkeys; do
  $K -n "${es%/*}" wait --for=condition=Ready "externalsecret/${es#*/}" --timeout=60s >/dev/null; done
mark; ok_b0() { [[ $P_KEY == v1x* && $P_TOK == t1 && $P_FULL == 200 ]]; }
poll_until "baseline v1/t1 via ESO" ok_b0; B0=$DELAY
[[ $B0 != timeout ]]; verdict $? B0 "ESO-managed Secrets (recreated) in use: v1/t1, full route 200 after ${B0}s"
CTX_OLD=$P_CTX

say "--- B1 rotate in Vault (v2, t2) + bump force-sync to 2 on the three ExternalSecrets"
REV_BEFORE=$(agent_state); PODS_BEFORE=$(pods_state)
vault kv put -mount=adc spikes/sp07/credentials/sp07-model-key "value=${VAL[v2]}" >/dev/null
vault kv put -mount=adc spikes/sp07/gateway-tokens/sp07-a "token=${VAL[t2]}" >/dev/null
mark
sed 's/force-sync: "1"/force-sync: "2"/' "$M/10-eso.yaml" | $K apply -f - >/dev/null
secret_times() { # model-label token-label: wait for the three Secrets to hold them; print elapsed per Secret
  local mv=${VAL[$1]} tv=${VAL[$2]} done_m=0 done_t=0 done_g=0 out=""
  for _ in $(seq 1 100); do
    ((done_m)) || { [[ $($K -n adc-runtime get secret sp07-model-key -o jsonpath='{.data.value}' | base64 -d | sha256sum | cut -c1-64) == $(sha "$mv") ]] && { done_m=1; out+=" sp07-model-key@$(elapsed)s"; }; }
    ((done_t)) || { [[ $($K -n adc-runtime get secret sp07-a-gw-token -o jsonpath='{.data.token}' | base64 -d | sha256sum | cut -c1-64) == $(sha "$tv") ]] && { done_t=1; out+=" sp07-a-gw-token@$(elapsed)s"; }; }
    ((done_g)) || { [[ $($K -n spike-sp07 get secret sp07-gwkeys -o jsonpath='{.data.sp07-a}' | base64 -d | sha256sum | cut -c1-64) == $(sha "$tv") ]] && { done_g=1; out+=" sp07-gwkeys@$(elapsed)s"; }; }
    ((done_m && done_t && done_g)) && break; sleep 0.2; done; echo "$out"; }
B1_SECRETS=$(secret_times v2 t2)
say "  Secrets updated by ESO:$B1_SECRETS"
ok_b1() { [[ $P_KEY == v2x* && $P_TOK == t2 && $P_FULL == 200 ]]; }
poll_until "v2/t2 used, full route 200" ok_b1; B1_DELAY=$DELAY
probe "$CTX_OLD"; B1_OLD="model-key=$P_KEY token=$P_TOK full=$P_FULL"
[[ $B1_DELAY != timeout ]]; verdict $? B1 "Vault write + force-sync bump: Secrets changed at$B1_SECRETS; new context uses v2/t2 with full route 200 after ${B1_DELAY}s; old context: $B1_OLD"
sleep 3
[[ $PODS_BEFORE == "$(pods_state)" ]]; verdict $? B1p "no pod restarted; Agent before [$REV_BEFORE] after [$(agent_state)]"

say "--- B2 Vault write WITHOUT force-sync bump (control): value stays old (ESO refreshInterval default 1h)"
vault kv put -mount=adc spikes/sp07/credentials/sp07-model-key "value=${VAL[v3]}" >/dev/null
mark; sleep 20; probe
[[ $P_KEY == v2x* ]]; verdict $? B2 "20 s after a Vault write without bump the agent still uses v2 ($P_KEY)"

# ---- C: how fast do NEW contexts see the change? parallel new-context probes, 1 s apart ---------
say "--- C rotate (Vault t3 + bump force-sync 3; model key v3 already in Vault since B2), then a new context every 1 s"
vault kv put -mount=adc spikes/sp07/gateway-tokens/sp07-a "token=${VAL[t3]}" >/dev/null
mark; sed 's/force-sync: "1"/force-sync: "3"/' "$M/10-eso.yaml" | $K apply -f - >/dev/null
C_SECRETS=$(secret_times v3 t3)
say "  Secrets updated by ESO:$C_SECRETS"
cpids=()
for i in $(seq 1 ${C_N:-25}); do
  ( m="sp07-$run-c$i"; s=$(elapsed); r=$(ask "$(probe_msg "$m")"); sleep 2
    printf '%s\t%s\t%s\t%s\n' "$i" "$s" "$(model_keys "$m")" "$(gw_token "$m")" > "$tmp/c$i" ) & cpids+=($!)
  sleep 1; done; wait "${cpids[@]}"
C_TAB=$(cat "$tmp"/c[0-9]* | sort -n -k1)
awk -F'\t' '{printf "  c%-3s sent t=%5.1fs model-key=%s gw-token=%s\n",$1,$2,$3,$4}' <<<"$C_TAB"
C_LAST_OLD=$(awk -F'\t' '$3!~/^v3/ || $4!="t3"{t=$2} END{print t+0}' <<<"$C_TAB")
C_FIRST_NEW=$(awk -F'\t' '$3~/^v3/ && $4=="t3"{print $2; exit}' <<<"$C_TAB")
verdict OBSERVED C "Secrets changed at$C_SECRETS; new contexts: last one with an old value sent at t=${C_LAST_OLD}s, first with both new values at t=${C_FIRST_NEW:-never}s (t from the force-sync bump)"

# ---- E: are the values visible inside the agent runtime (env / files)? -------------------------
OUT=$(ask "#script:sh 'env; find /run /var/run/secrets /etc -maxdepth 3 -type f 2>/dev/null | head -200'")
hits=0; for l in "${!VAL[@]}"; do grep -qF -- "${VAL[$l]}" <<<"$OUT" && hits=$((hits+1)); done
ph=$(grep -o 'ANTHROPIC_API_KEY=[^ ]*' <<<"$OUT" | sed 's/=.*kagent-credential-injected.*/=kagent-credential-injected/' | head -1)
[[ $hits == 0 ]]; verdict $? E "no model key / gateway token value in the runtime env or files (env shows: ${ph:-no ANTHROPIC_API_KEY})"

# ---- D: how long does an EXISTING context keep its old value? -------------------------------
say "--- D probe the B0 context (resolved v1/t1) every ${D_EVERY:-60}s for up to ${LONG_S:-900}s"
mark; D_RES=timeout
while (( $(echo "$(elapsed) < ${LONG_S:-900}" | bc) )); do
  probe "$CTX_OLD"; [[ $P_KEY != v1x* || $P_TOK != t1 ]] && { D_RES="changed after $(elapsed)s: model-key=$P_KEY token=$P_TOK"; break; }
  sleep "${D_EVERY:-60}"; done
verdict OBSERVED D "context that resolved before the rotations (now v3/t3 in the Secrets): ${D_RES/timeout/still model-key=$P_KEY token=$P_TOK full-route=$P_FULL after ${LONG_S:-900}s}"

say "=== done; run.sh cleanup deletes everything ==="
