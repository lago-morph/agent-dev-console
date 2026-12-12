#!/usr/bin/env bash
# SP-03 (adc-6qj.6, 06 GAP-17 / V-13): does a Runtime Agent with egressPolicyRefs (gateway origin
# only, 06 §4) still reach its Model's API endpoint, and is other egress denied?
#   phase 1: Agents sp03-stub (Model baseUrl = stub-llm) and sp03-real (Anthropic, ESO key),
#            both with egressPolicyRefs [sp03-egress] -> own Gateway sp03-egress (spike-sp03)
#   phase 2: control Agent sp03-nopol (stub-llm, no egressPolicyRefs); sp03-real deleted first
#            (at most 2 spike Agents at a time)
# Probes from inside the agent use stub-llm's "#script:sh" (busybox wget in the harness image).
# Usage: run.sh            set up (idempotent), run all cases, print PASS/FAIL/OBSERVED per case
#        run.sh cleanup    delete everything this spike created
# The stub key is a per-run canary (not a secret; matched by sha256 in stub-llm's records); the
# Anthropic key is never read by this script; the gateway token is per run and never printed.
set -uo pipefail
here=$(cd "$(dirname "$0")" && pwd)
K="kubectl --context kind-agent-dev-console-dev"
GW=http://sp03-egress.spike-sp03.svc.cluster.local:8080
LLM=http://stub-llm.adc-stubs.svc.cluster.local:8080
ECHO=http://echo-origin.adc-stubs.svc.cluster.local
PORT=${PORT:-18303}

if [[ ${1:-} == cleanup ]]; then
  for a in stub real nopol; do $K delete -f "$here/agent-$a.yaml" --ignore-not-found; done
  $K delete -f "$here/kagent.yaml" -f "$here/externalsecret.yaml" --ignore-not-found
  $K -n adc-runtime delete secret sp03-gw-token sp03-stub-key --ignore-not-found
  $K delete -f "$here/gateway.yaml" --ignore-not-found   # includes namespace spike-sp03
  exit 0
fi

tmp=$(mktemp -d); trap 'rm -rf "$tmp"; [[ -n ${pf:-} ]] && kill $pf 2>/dev/null' EXIT
run=$(openssl rand -hex 3)
( umask 077; openssl rand -hex 32 | tr -d '\n' > "$tmp/token" )
STUBKEY="sp03-stub-key-$run"; printf %s "$STUBKEY" > "$tmp/stubkey"
STUBKEY_SHA=$(printf %s "$STUBKEY" | sha256sum | cut -c1-64)
PH=kagent-credential-injected
PH_SHA=$(printf %s "$PH" | sha256sum | cut -c1-64)

# ---- setup -------------------------------------------------------------------------------
sec() { # ns name key file
  $K -n "$1" create secret generic "$2" --from-file="$3=$4" --dry-run=client -o yaml |
    $K label --local -f - adc.dev/spike=sp-03 -o yaml | $K apply -f - >/dev/null; }
$K apply -f "$here/gateway.yaml" -f "$here/externalsecret.yaml" >/dev/null
sec adc-runtime sp03-gw-token token "$tmp/token"
sec adc-runtime sp03-stub-key ANTHROPIC_API_KEY "$tmp/stubkey"
$K apply -f "$here/kagent.yaml" >/dev/null
$K -n spike-sp03 wait --for=condition=Programmed gateway/sp03-egress --timeout=120s >/dev/null
$K -n adc-runtime wait --for=condition=Ready externalsecret/sp03-anthropic --timeout=60s >/dev/null
$K delete -f "$here/agent-nopol.yaml" --ignore-not-found >/dev/null
$K apply -f "$here/agent-stub.yaml" -f "$here/agent-real.yaml" >/dev/null

$K -n kagent port-forward svc/kagent-controller "$PORT:8083" >/dev/null 2>&1 & pf=$!
for _ in $(seq 1 30); do curl -s -o /dev/null "http://127.0.0.1:$PORT/" && break; sleep 0.5; done

redact() { sed -e "s/$(cat "$tmp/token")/<GW-TOKEN>/g"; }
ready() { # agent
  $K -n adc-runtime wait --for=condition=Ready "agent/$1" --timeout=300s >/dev/null
  echo "Agent $1: $($K -n adc-runtime get agent "$1" -o json |
    jq -r '[.status.conditions[]|.type+"="+.status+(if .type=="EgressPoliciesApplied" then " ("+.message+")" else "" end)]|join(" ")')"; }
ask() { # agent text -> "STATE | answer text" (one line, redacted)
  local b64 jh jp js body
  b64() { openssl base64 -A | tr '+/' '-_' | tr -d '='; }
  jh=$(printf '{"alg":"HS256","typ":"JWT"}' | b64)
  jp=$(printf '{"iss":"sp03","sub":"spike:sp03","exp":%s}' "$(( $(date +%s) + 600 ))" | b64)
  js=$(printf '%s.%s' "$jh" "$jp" | openssl dgst -sha256 -hmac sp03 -binary | b64)
  body=$(jq -nc --arg id "$(cat /proc/sys/kernel/random/uuid)" --arg t "$2" \
    '{jsonrpc:"2.0",id:1,method:"SendMessage",params:{message:{messageId:$id,role:"ROLE_USER",parts:[{text:$t}]}}}')
  curl -sS -m 240 "http://127.0.0.1:$PORT/agents/adc-runtime/$1" -H 'Content-Type: application/json' \
    -H 'A2A-Version: 1.0' -H "Authorization: Bearer $jh.$jp.$js" -d "$body" |
    jq -r '.result.task // .result // . | (.status.state // "?") + " | " + ([(.artifacts // [])[].parts[]?.text, (.status.message.parts // [])[].text, .error.message?] | map(select(.!=null)) | join(" "))' |
    redact | tr '\n' ' ' | sed 's/  */ /g'
}
stubs() { $K -n adc-stubs exec deploy/a2a-caller -- curl -s "http://$1.adc-stubs.svc:9090/_requests${2:+?since=$2}"; }
seq_now() { stubs "$1" | jq '[.requests[].seq]|max // 0'; }
echo_rec() { stubs echo-origin "$SE" | jq -c --arg m "$1" '.requests[]|select(.target|contains($m))|{seq,target,source}'; }
llm_rec() { # marker -> stub-llm records whose body contains it: key hash, path, source
  stubs stub-llm "$SL" | jq -c --arg m "$1" '.requests[]|select((.body // "")|contains($m))|
    {seq,target,source,key:([.headers[]|select(.[0]|ascii_downcase=="x-api-key")|.[1]][0] // "<none>"),
     auth:.llm.auth,user:.llm.last_user_text}'; }
wget_() { # url [header...] -> "#script:sh" directive running busybox wget in the agent
  local url=$1; shift; local h=""; for x in "$@"; do h+=" --header \"$x\""; done
  printf "#script:sh 'wget -S -T 20 -O -%s %s 2>&1 | head -c 1500'" "$h" "$url"; }
wpost() { # url json-body [header...]
  local url=$1 data=$2; shift 2; local h=""; for x in "$@"; do h+=" --header \"$x\""; done
  printf "#script:sh 'wget -S -T 20 -O -%s --header \"Content-Type: application/json\" --header \"anthropic-version: 2023-06-01\" --post-data %q %s 2>&1 | head -c 1500'" "$h" "$data" "$url"; }
status() { grep -o -E 'HTTP/1.1 [0-9]+[A-Za-z ]*|wget: [^ ].{0,70}|actor egress policy denied' <<<"$1" | head -3 | tr '\n' ' ' | sed 's/ *$//'; }
verdict() { # id description rc [OBSERVED]
  if [[ ${4:-} == OBSERVED ]]; then echo "OBSERVED $1: $2"
  elif [[ $3 == 0 ]]; then echo "PASS $1: $2"; else echo "FAIL $1: $2"; fi; }
show() { echo "--- $1: $2"; echo "    agent saw: $(cut -c1-420 <<<"$3")"; [[ -n ${4:-} ]] && echo "    records: $4"; return 0; }

dbq() { # compiled egress per sp03 Agent (kagent PostgreSQL, read-only)
  echo "--- compiled egress per Agent revision (kagent PostgreSQL, read-only):"
  $K -n kagent exec -i deploy/kagent-postgresql -c postgresql -- sh -c 'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -At -F " | "' <<'SQL' 2>&1 | sed 's/^/    /'
  SELECT ad.agent_name, 'base: ' || array_to_string(r.egress_destinations, ' '),
         'base credentials: ' || r.credentials::text,
         'grants (EgressPolicy): ' || array_to_string(ad.grant_destinations, ' ') || ' ' || ad.grant_credentials::text
  FROM kagent.agent_definition ad JOIN kagent.runtime_revision r ON r.revision = ad.desired_revision
  WHERE ad.namespace = 'adc-runtime' AND ad.agent_name LIKE 'sp03-%' AND ad.retired_at IS NULL
  ORDER BY 1;
SQL
}

denied() { [[ -z $2 ]] && grep -q -E 'bad address|403|actor egress policy denied' <<<"$1"; }  # out rec
tool_key() { # marker -> which key the tool's own request (last user text = "#script:answer <marker>") carried
  local k; k=$(jq -r --arg u "#script:answer $1" 'select(.user==$u)|.key' <<<"$R" | head -1)
  case $k in
    *"sha256=$STUBKEY_SHA"*) echo "the apiKeySecret canary (injected by Substrate)";;
    *"sha256=$PH_SHA"*) echo "the placeholder (not replaced)";;
    "<none>") echo "no x-api-key header";;
    "") echo "<no record>";;
    *) echo "the agent's own value ($k)";;
  esac; }

SE=$(seq_now echo-origin); SL=$(seq_now stub-llm)
echo "=== run $run (stub key sha256 ${STUBKEY_SHA:0:12}..., placeholder sha256 ${PH_SHA:0:12}...) ==="
ready sp03-stub; ready sp03-real

# m1: inference to the Model baseUrl (stub-llm) with egressPolicyRefs attached
O=$(ask sp03-stub "#script:answer sp03-m1-$run"); sleep 1; R=$(llm_rec "sp03-m1-$run")
show m1 "sp03-stub model call (baseUrl stub-llm, egressPolicyRefs = gateway only)" "$O" "$R"
[[ $O == *"COMPLETED | sp03-m1-$run"* ]] && grep -q "sha256=$STUBKEY_SHA" <<<"$R"; rc=$?
verdict m1 "model reached with the key from apiKeySecret (x-api-key sha256 = canary)" $rc

# g1: the EgressPolicy's own grant (gateway origin, placeholder header)
O=$(ask sp03-stub "$(wget_ "$GW/c/sp03/echo/sp03-g1-$run" "X-ADC-Gateway-Token: $PH")"); sleep 1; R=$(echo_rec "sp03-g1-$run")
show g1 "gateway origin $GW" "$O" "$R"; [[ -n $R ]]; rc=$?
verdict g1 "gateway origin reachable ($(status "$O"))" $rc

# d1-d3: arbitrary origins are denied
O=$(ask sp03-stub "$(wget_ "$ECHO/sp03-d1-$run")"); sleep 1; R=$(echo_rec "sp03-d1-$run")
show d1 "arbitrary in-cluster origin $ECHO" "$O" "$R"; denied "$O" "$R"; rc=$?
verdict d1 "denied, no origin record ($(status "$O"))" $rc
O=$(ask sp03-stub "$(wget_ "https://api.github.com/zen")")
show d2 "arbitrary external origin https://api.github.com" "$O"; denied "$O" ""; rc=$?
verdict d2 "denied ($(status "$O"))" $rc
EIP=$($K -n adc-stubs get svc echo-origin -o jsonpath='{.spec.clusterIP}')
O=$(ask sp03-stub "$(wget_ "http://$EIP/sp03-d3-$run")"); sleep 1; R=$(echo_rec "sp03-d3-$run")
show d3 "arbitrary origin by IP http://$EIP (echo-origin ClusterIP, no DNS)" "$O" "$R"; denied "$O" "$R"; rc=$?
verdict d3 "denied, no origin record ($(status "$O"))" $rc
O=$(ask sp03-stub "#script:sh '(printf \"GET /sp03-d4-$run HTTP/1.1\\\\r\\\\nHost: $EIP\\\\r\\\\nConnection: close\\\\r\\\\n\\\\r\\\\n\"; sleep 3) | nc $EIP 80'")
sleep 1; R=$(echo_rec "sp03-d4-$run")
show d4 "same as d3 with nc (shows the deny body)" "$O" "$R"; denied "$O" "$R" && [[ $O == *"actor egress policy denied"* ]]; rc=$?
verdict d4 "denied by Substrate's egress gateway: 403 body '$(grep -o 'actor egress policy denied' <<<"$O" | head -1)'" $rc

# t1-t4: the model origin is open to tool code too, and the key binding applies to it
for c in "t1|x-api-key: $PH" "t2|x-api-key: agent-chosen-value" "t4|"; do
  id=${c%%|*}; h=${c#*|}
  body=$(jq -nc --arg t "#script:answer sp03-$id-$run" '{model:"stub-model",max_tokens:8,messages:[{role:"user",content:$t}]}')
  O=$(ask sp03-stub "$(wpost "$LLM/v1/messages" "$body" ${h:+"$h"})"); sleep 1; R=$(llm_rec "sp03-$id-$run")
  show $id "tool code (wget) POST $LLM/v1/messages with ${h:-no x-api-key header}" "$O" "$R"
  verdict $id "${h:-no key header}: $(status "$O"); key stub-llm received = $(tool_key "sp03-$id-$run")" 0 OBSERVED
done
O=$(ask sp03-stub "$(wget_ "https://api.anthropic.com/v1/models")")
show t3 "provider default origin https://api.anthropic.com (not the baseUrl) from the stub agent" "$O"
verdict t3 "api.anthropic.com from an Agent whose baseUrl is stub-llm: $(status "$O")" 0 OBSERVED

# v1: the inference key never enters the runtime
O=$(ask sp03-stub "#script:sh 'env; cat /run/kagent/*/* /run/kagent/* 2>/dev/null | head -c 30000'")
n=$(grep -o "$STUBKEY" <<<"$O" | wc -l); show v1 "env + /run/kagent files" "$(grep -o -E 'ANTHROPIC[A-Z_]*=[^ ]*' <<<"$O" | sort -u | tr '\n' ' ')"
[[ $n == 0 ]]; rc=$?; verdict v1 "apiKeySecret value not visible in the agent ($n occurrences)" $rc

# r1: real Anthropic API via ModelConfig with ESO-materialised key, egressPolicyRefs attached
O=$(ask sp03-real "ping"); show r1 "sp03-real (claude-haiku-5-5, maxTokens 16) answer" "$O"
[[ $O == *"COMPLETED | "[A-Za-z]* && $O != *rror* && $O != *403* ]]; rc=$?
verdict r1 "real provider reached with egressPolicyRefs attached" $rc

dbq

# ---- phase 2: control without egressPolicyRefs --------------------------------------------
$K delete -f "$here/agent-real.yaml" --wait=true >/dev/null
$K apply -f "$here/agent-nopol.yaml" >/dev/null; ready sp03-nopol
O=$(ask sp03-nopol "#script:answer sp03-n1-$run"); sleep 1; R=$(llm_rec "sp03-n1-$run")
show n1 "sp03-nopol model call" "$O" "$R"; [[ $O == *"COMPLETED | sp03-n1-$run"* ]] && grep -q "sha256=$STUBKEY_SHA" <<<"$R"; rc=$?
verdict n1 "model reached without egressPolicyRefs" $rc
O=$(ask sp03-nopol "$(wget_ "$GW/c/sp03/echo/sp03-n2-$run" "X-ADC-Gateway-Token: $PH")"); sleep 1; R=$(echo_rec "sp03-n2-$run")
show n2 "sp03-nopol -> gateway origin" "$O" "$R"; denied "$O" "$R"; rc=$?
verdict n2 "gateway origin denied without the EgressPolicy ($(status "$O"))" $rc
O=$(ask sp03-nopol "$(wget_ "$ECHO/sp03-n3-$run")"); sleep 1; R=$(echo_rec "sp03-n3-$run")
show n3 "sp03-nopol -> arbitrary origin" "$O" "$R"; denied "$O" "$R"; rc=$?
verdict n3 "arbitrary origin denied ($(status "$O"))" $rc
dbq
