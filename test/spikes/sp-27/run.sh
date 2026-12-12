#!/usr/bin/env bash
# SP-27 (adc-6qj.20, GAP-28): do default-template Skills / plugins / MCP tools that need egress
# reach their targets for a Worker WITH Connections (egressPolicyRefs set), and without?
#   Agent sp27-a: egressPolicyRefs [sp27-egress] (06 §4: one destination = own egress Gateway)
#   Agent sp27-b: no egressPolicyRefs
# Both use AgentTemplates generated from a "default template" by the 06 §3.6.1 merge rule
# (tools/skills/plugins copied verbatim). Model = own stub-llm sp27-llm (scripted tool calls).
#   Phase 1 (git):  default template sp27-default-git: RemoteMCPServer sp27-mcp (stub-mcp) +
#                   standalone git skill + Agent Plugins package from git (in-namespace sp27-git).
#   Phase 2 (OCI):  default template sp27-default: RemoteMCPServer sp27-mcp + OCI skill
#                   (kagent-tools image, as in kagent's own Helm chart skill catalog).
# Usage: run.sh            set up (idempotent), run all cases, print PASS/FAIL/OBSERVED per case
#        run.sh cleanup    delete everything this spike created
# Env: PORT (local port-forward port, default 18327), SKIP_GIT=1 (skip phase 1, ~6 min).
set -uo pipefail
here=$(cd "$(dirname "$0")" && pwd)
K="kubectl --context kind-agent-dev-console-dev"
RT=adc-runtime
G=http://sp27-egress.spike-sp27.svc.cluster.local:8080
GIT=http://sp27-git.spike-sp27.svc.cluster.local:8080
PORT=${PORT:-18327}

if [[ ${1:-} == cleanup ]]; then
  $K delete -f "$here/agents.yaml" --ignore-not-found
  $K -n $RT delete agenttemplate sp27-a sp27-b --ignore-not-found
  $K delete -f "$here/kagent.yaml" --ignore-not-found
  $K -n $RT delete secret sp27-gw-token sp27-stub-key --ignore-not-found
  $K delete -f "$here/gateway.yaml" --ignore-not-found
  $K delete -f "$here/servers.yaml" --ignore-not-found   # includes namespace spike-sp27
  exit 0
fi

tmp=$(mktemp -d); trap 'rm -rf "$tmp"; [[ -n ${pf:-} ]] && kill $pf 2>/dev/null' EXIT
( umask 077; openssl rand -hex 32 | tr -d '\n' > "$tmp/token"
  printf 'sp27-cred-canary-%s' "$(openssl rand -hex 6)" > "$tmp/cred"; printf sp27-stub-key > "$tmp/stubkey" )
redact() { sed -e "s/$(cat "$tmp/token")/<GW-TOKEN>/g" -e "s/$(cat "$tmp/cred")/<CRED>/g"; }
verdict() { # id description result(0/1) [OBSERVED]
  if [[ ${4:-} == OBSERVED ]]; then echo "OBSERVED $1: $2"
  elif [[ $3 == 0 ]]; then echo "PASS $1: $2"; else echo "FAIL $1: $2"; fi; }

# ---- setup -------------------------------------------------------------------------------
$K apply -f "$here/servers.yaml" >/dev/null
$K apply -f "$here/gateway.yaml" >/dev/null
$K -n adc-system get cm adc-private-ca -o json |
  jq '{apiVersion,kind,data,metadata:{name:.metadata.name,namespace:"spike-sp27"}}' | $K apply -f - >/dev/null
sec() { $K -n "$1" create secret generic "$2" --from-file="$3=$4" --dry-run=client -o yaml |
    $K label --local -f - adc.dev/spike=sp-27 -o yaml | $K apply -f - >/dev/null; }
sec spike-sp27 sp27-gwkeys sp27-a "$tmp/token"
sec spike-sp27 sp27-cred value "$tmp/cred"
sec $RT sp27-gw-token token "$tmp/token"
sec $RT sp27-stub-key ANTHROPIC_API_KEY "$tmp/stubkey"
$K -n spike-sp27 rollout status deploy --timeout=180s >/dev/null
COMMIT=$($K -n spike-sp27 exec deploy/sp27-git -c git -- cat /www/commit.txt)
sed "s/__COMMIT__/$COMMIT/g" "$here/kagent.yaml" | $K apply -f - >/dev/null
$K -n spike-sp27 wait --for=condition=Programmed gateway/sp27-egress --timeout=120s >/dev/null
WORKER=$($K -n $RT get pods -o name | grep -m1 kagent-default)
setllm() { $K -n spike-sp27 exec deploy/sp27-llm -- sh -c "printf '%s' '$1' > /tmp/sp27-tool"; }  # '' = shell tool

gen_templates() { # default-template name: generated templates sp27-a / sp27-b (06 §3.6.1 merge)
  local a
  for a in sp27-a sp27-b; do
    $K -n $RT get agenttemplate "$1" -o json | jq --arg a $a '{apiVersion,kind,
      metadata:{name:$a,namespace:"adc-runtime",labels:{"adc.dev/spike":"sp-27"}},
      spec:(.spec|.modelConfig={name:"sp27-stub"}|.description=("SP-27 Runtime Agent "+$a)
            |.systemPrompt=("SP-27 probe agent "+$a+".")|del(.systemPromptFrom))}' | $K apply -f - >/dev/null
  done
}
ready_reason() { $K -n $RT get agent "$1" -o jsonpath='{.status.conditions[?(@.type=="Ready")].reason}'; }
runtime_log() { # template-name-prefix since-time -> "hh:mm:ss message" lines of the golden runtime
  $K -n $RT logs "$WORKER" --since-time="$2" 2>/dev/null | grep "\"ate.template.name\":\"$1-" |
    jq -r '[.time[11:19], .message]|join(" ")' 2>/dev/null; }
gitreqs() { $K -n spike-sp27 logs deploy/sp27-git -c git --since-time="$1" | grep -c 'sp27-git:'; }

reset_agents() {
  $K delete -f "$here/agents.yaml" --ignore-not-found --wait=true >/dev/null
  $K -n $RT delete agenttemplate sp27-a sp27-b --ignore-not-found >/dev/null
}

# ---- phase 1: git skill + git plugin -----------------------------------------------------
if [[ -z ${SKIP_GIT:-} ]]; then
  echo "=== phase 1: default template with git skill + git plugin (commit $COMMIT) ==="
  reset_agents
  sed "s/__COMMIT__/$COMMIT/g" "$here/kagent.yaml" | $K apply -f - >/dev/null   # resets EgressPolicy
  T1=$(date -u +%Y-%m-%dT%H:%M:%SZ)
  gen_templates sp27-default-git; $K apply -f "$here/agents.yaml" >/dev/null
  for a in sp27-a sp27-b; do
    for _ in $(seq 1 72); do   # up to 6 min for the first golden attempt's outcome
      r=$(ready_reason $a); [[ $r == Ready ]] && break
      runtime_log $a "$T1" | grep -q 'materialize' && break; sleep 5
    done
  done
  for a in sp27-a sp27-b; do
    L=$(runtime_log $a "$T1" | grep -E 'resolve|materialize' | head -2)
    echo "--- $a: Ready=$(ready_reason $a); runtime log:"; sed 's/^/    /' <<<"$L"
    [[ $(ready_reason $a) != Ready ]] && grep -q 'Could not resolve host' <<<"$L"
    verdict "G1-$a" "git skill source NOT reachable during golden preparation ($([[ $a == sp27-a ]] && echo with || echo without) Connections) -> materialize fails, Agent not Ready" $?
  done
  n=$(gitreqs "$T1"); [[ $n == 0 ]]; verdict G2 "sp27-git received $n request(s) from any agent" $?
  # G3: explicit EgressPolicy grant for the git origin (Helm-provided egress) on sp27-a
  $K -n $RT patch egresspolicy sp27-egress --type=json \
    -p "[{\"op\":\"add\",\"path\":\"/spec/destinations/-\",\"value\":{\"origin\":\"$GIT\"}}]" >/dev/null
  T3=$(date -u +%Y-%m-%dT%H:%M:%SZ)
  $K delete agent -n $RT sp27-b --wait=false >/dev/null   # free capacity
  for _ in $(seq 1 84); do runtime_log sp27-a "$T3" | grep -q 'materialize' && break; sleep 5; done
  L=$(runtime_log sp27-a "$T3" | grep -E 'resolve|materialize' | head -2)
  echo "--- sp27-a after adding $GIT to EgressPolicy sp27-egress (next golden retry):"; sed 's/^/    /' <<<"$L"
  grep -q 'Could not resolve host' <<<"$L"
  verdict G3 "explicit EgressPolicy destination for the git origin does not help: golden egress ignores EgressPolicy grants" $?
  [[ $(gitreqs "$T1") == 0 ]]; verdict G4 "still no request at sp27-git" $?
  reset_agents
  sed "s/__COMMIT__/$COMMIT/g" "$here/kagent.yaml" | $K apply -f - >/dev/null   # restore EgressPolicy
fi

# ---- phase 2: OCI skill + RemoteMCPServer ------------------------------------------------
echo "=== phase 2: default template with RemoteMCPServer (stub-mcp) + OCI skill ==="
reset_agents
gen_templates sp27-default; $K apply -f "$here/agents.yaml" >/dev/null
for a in sp27-a sp27-b; do $K -n $RT wait --for=condition=Ready agent/$a --timeout=600s >/dev/null; done
for a in sp27-a sp27-b; do
  echo "Agent $a: $($K -n $RT get agent $a -o json | jq -r '[.status.conditions[]|.type+"="+.status]|join(" ")')"
done
sleep 20   # gateway token / key propagation (SP-02: ~25 s)

$K -n kagent port-forward svc/kagent-controller "$PORT:8083" >/dev/null 2>&1 & pf=$!
for _ in $(seq 1 30); do curl -s -o /dev/null "http://127.0.0.1:$PORT/" && break; sleep 0.5; done
ask() { # agent text -> answer text (one line, redacted)
  local b64 jh jp js body
  b64() { openssl base64 -A | tr '+/' '-_' | tr -d '='; }
  jh=$(printf '{"alg":"HS256","typ":"JWT"}' | b64)
  jp=$(printf '{"iss":"sp27","sub":"spike:sp27","exp":%s}' "$(( $(date +%s) + 600 ))" | b64)
  js=$(printf '%s.%s' "$jh" "$jp" | openssl dgst -sha256 -hmac sp27 -binary | b64)
  body=$(jq -nc --arg id "$(cat /proc/sys/kernel/random/uuid)" --arg t "$2" \
    '{jsonrpc:"2.0",id:1,method:"SendMessage",params:{message:{messageId:$id,role:"ROLE_USER",parts:[{text:$t}]}}}')
  curl -sS -m 240 "http://127.0.0.1:$PORT/agents/$RT/$1" -H 'Content-Type: application/json' \
    -H 'A2A-Version: 1.0' -H "Authorization: Bearer $jh.$jp.$js" -d "$body" |
    jq -r '.result.task // .result // . | (.status.state // "?") + " | " + ([(.artifacts // [])[].parts[]?.text, (.status.message.parts // [])[].text] | map(select(.!=null)) | join(" "))' |
    redact | tr '\n' ' ' | sed 's/  */ /g'
}
adm() { $K -n adc-stubs exec deploy/a2a-caller -- curl -s "$1"; }
mcp_seq() { adm 'http://stub-mcp:9090/_requests' | jq '[.requests[].seq]|max // 0'; }
eo_seq() { adm 'http://echo-origin:9090/_requests' | jq '[.requests[].seq]|max // 0'; }
wget_sh() { printf "#script:sh 'wget -S -T 15 -O - %s 2>&1 | head -c 600'" "$*"; }
EGRESS_IP=$($K -n ate-system get pods -l app.kubernetes.io/name=atenet-egress -o jsonpath='{.items[0].status.podIP}' 2>/dev/null)
[[ -z $EGRESS_IP ]] && EGRESS_IP=$($K -n ate-system get pods -o wide | awk '/^atenet-egress-/{print $6; exit}')

run=$(openssl rand -hex 3)
for a in sp27-a sp27-b; do
  echo "--- $a"
  setllm ''
  out=$(ask $a "#script:echo-tools"); echo "    T1 tools offered: $out"
  grep -q 'adc_probe_tool' <<<"$out"; verdict "T1-$a" "default-template MCP tool adc_probe_tool offered to the model" $?

  S=$(mcp_seq); setllm adc_probe_tool
  out=$(ask $a "#script:sh sp27-T2-$a-$run"); setllm ''
  sleep 1
  rec=$(adm "http://stub-mcp:9090/_requests?since=$S" | jq -c --arg m "sp27-T2-$a-$run" '.requests[]|select(.tool!=null and ((.arguments.text // "")|contains($m)))|{seq,source,mcp_method,tool,arguments}')
  echo "    T2 agent saw: $out"; echo "    T2 stub-mcp record: ${rec:-<none>}"
  [[ -n $rec ]] && grep -q 'adc_probe_tool: ok' <<<"$out"
  verdict "T2-$a" "MCP tools/call reaches stub-mcp (source $(jq -r .source <<<"$rec" 2>/dev/null | cut -d: -f1); atenet-egress = $EGRESS_IP)" $?

  out=$(ask $a "#script:sh 'ls /skills; head -3 /skills/helm-release-management/SKILL.md'")
  echo "    K1 agent saw: $(cut -c1-200 <<<"$out")"
  grep -q 'name: helm-release-management' <<<"$out"; verdict "K1-$a" "OCI skill materialized in /skills (no agent egress needed)" $?

  # Direct access from agent code (bash) to the origins the template added
  S=$(mcp_seq)
  out=$(ask $a "$(wget_sh "http://stub-mcp.adc-stubs.svc.cluster.local:8080/mcp?sp27-D1-$a-$run")")
  sleep 1; rec=$(adm "http://stub-mcp:9090/_requests?since=$S" | jq -c --arg m "sp27-D1-$a-$run" '.requests[]|select(.target|contains($m))|{seq,source,method,target}')
  echo "    D1 agent saw: $(cut -c1-200 <<<"$out")"; echo "    D1 stub-mcp record: ${rec:-<none>}"
  verdict "D1-$a" "agent's own code (bash wget) reaches the MCP origin directly: $([[ -n $rec ]] && echo yes || echo no)" 0 OBSERVED

  out=$(ask $a "$(wget_sh "https://ghcr.io/v2/")")
  echo "    D2 agent saw: $(cut -c1-160 <<<"$out")"
  verdict "D2-$a" "OCI registry origin (ghcr.io) from agent code: $(grep -o -E "bad address|HTTP/1.1 [0-9]+[^\\]*|403 Forbidden" <<<"$out" | head -1)" 0 OBSERVED

  S=$(eo_seq)
  out=$(ask $a "$(wget_sh "--header \"X-ADC-Gateway-Token: kagent-credential-injected\" $G/c/sp27-conn/echo/sp27-C1-$a-$run")")
  sleep 1; rec=$(adm "http://echo-origin:9090/_requests?since=$S" | jq -c --arg m "sp27-C1-$a-$run" '.requests[]|select(.target|contains($m))|{seq,target,auth:([.headers[]|select(.[0]=="authorization")|.[1]]|first)}' | redact)
  echo "    C1 agent saw: $(grep -o -E 'HTTP/1.1 [0-9]+ [A-Za-z ]+|wget: [^ ].{0,70}' <<<"$out" | head -1)"; echo "    C1 echo-origin record: ${rec:-<none>}"
  if [[ $a == sp27-a ]]; then
    [[ -n $rec ]] && grep -q 'Bearer <CRED>' <<<"$rec"; verdict "C1-$a" "Connection via egress Gateway still works alongside the template's MCP/skill egress" $?
  else
    [[ -z $rec ]]; verdict "C1-$a" "no Connections -> egress Gateway not reachable" $?
  fi
done
# Plugins / git skill origins in the runtime allowlist (phase 2 has none; shown for completeness)
out=$(ask sp27-a "$(wget_sh "$GIT/commit.txt")")
verdict X1 "sp27-a (phase 2 template has no git source) -> git origin: $(grep -o -E 'bad address|HTTP/1.1 [0-9]+' <<<"$out" | head -1)" 0 OBSERVED
setllm ''
echo "=== done (cleanup: $0 cleanup) ==="
