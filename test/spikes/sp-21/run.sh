#!/usr/bin/env bash
# SP-21 (adc-6qj.17): this project's harness image (Harness adc-runtime/adc-harness,
# adc-harness@sha256:7582838a…) runs as UID 65532 and a stub-llm-driven Agent can use curl, jq and
# git as the 06 §5.2 generated instructions tell it to:
#   Agent sp21-a (adc-runtime, model = stub-llm; '#script:sh <cmd>' runs <cmd> via kagent's bash tool)
#     -> Substrate egress (EgressPolicy sp21-egress injects the gateway token into X-ADC-Gateway-Token)
#     -> own agentgateway Gateway sp21-egress (spike-sp21, 06 shape: api-key check, strip, credential)
#     -> echo-origin (HTTPS; records) | sp21-git (smart-HTTP git server; checks the credential, logs).
# Usage: run.sh            set up (idempotent), run all cases, print PASS/FAIL/OBSERVED per case
#        run.sh cleanup    delete everything this spike created
# The gateway token and credential canary are generated per run and never printed.
set -uo pipefail
here=$(cd "$(dirname "$0")" && pwd)
K="kubectl --context kind-agent-dev-console-dev"
G=http://sp21-egress.spike-sp21.svc.cluster.local:8080
PORT=${PORT:-18321}
PH=kagent-credential-injected

if [[ ${1:-} == cleanup ]]; then
  $K delete -f "$here/kagent.yaml" --ignore-not-found
  $K -n adc-runtime delete secret sp21-gw-token sp21-stub-key --ignore-not-found
  $K delete -f "$here/gateway.yaml" --ignore-not-found
  $K delete -f "$here/servers.yaml" --ignore-not-found   # includes namespace spike-sp21
  exit 0
fi

tmp=$(mktemp -d); trap 'rm -rf "$tmp"; [[ -n ${pf:-} ]] && kill $pf 2>/dev/null' EXIT
( umask 077; openssl rand -hex 32 | tr -d '\n' > "$tmp/token"
  printf 'sp21-cred-canary-%s' "$(openssl rand -hex 6)" > "$tmp/cred" )

# ---- setup -------------------------------------------------------------------------------
$K apply -f "$here/servers.yaml" >/dev/null
$K apply -f "$here/gateway.yaml" >/dev/null
$K -n adc-system get cm adc-private-ca -o json |
  jq '{apiVersion,kind,data,metadata:{name:.metadata.name,namespace:"spike-sp21"}}' | $K apply -f - >/dev/null
sec() { # ns name key file
  $K -n "$1" create secret generic "$2" --from-file="$3=$4" --dry-run=client -o yaml |
    $K label --local -f - adc.dev/spike=sp-21 -o yaml | $K apply -f - >/dev/null; }
sec spike-sp21 sp21-gwkeys sp21-a "$tmp/token"     # gateway keys: one key per Runtime Agent
sec spike-sp21 sp21-cred value "$tmp/cred"         # Connection / GitRepository credential
sec adc-runtime sp21-gw-token token "$tmp/token"   # the agent's gateway token (06 §2.4 item 2)
printf sp21-stub-key > "$tmp/stubkey"; sec adc-runtime sp21-stub-key ANTHROPIC_API_KEY "$tmp/stubkey"
# fresh repo + new credential for the git server on every run
$K -n spike-sp21 rollout restart deploy/sp21-git >/dev/null
$K apply -f "$here/kagent.yaml" >/dev/null
$K -n spike-sp21 rollout status deploy/sp21-git --timeout=180s >/dev/null
$K -n spike-sp21 wait --for=condition=Programmed gateway/sp21-egress --timeout=120s >/dev/null
$K -n adc-runtime wait --for=condition=Ready agent/sp21-a --timeout=300s >/dev/null
echo "Agent sp21-a: $($K -n adc-runtime get agent sp21-a -o json |
  jq -r '([.status.conditions[]|.type+"="+.status]|join(" ")) + " workloadImage=" + (.status.workloadImage // "?")')"
COMMIT=$($K -n spike-sp21 exec deploy/sp21-git -c git -- cat /www/commit.txt)
sleep 20   # let gateway + Substrate pick up the rotated Secret values

$K -n kagent port-forward svc/kagent-controller "$PORT:8083" >/dev/null 2>&1 & pf=$!
for _ in $(seq 1 30); do curl -s -o /dev/null "http://127.0.0.1:$PORT/" && break; sleep 0.5; done

redact() { sed -e "s/$(cat "$tmp/token")/<GW-TOKEN>/g" -e "s/$(cat "$tmp/cred")/<CRED>/g"; }
CTX=""
ask() { # text [contextId] -> agent's answer (redacted); the task's contextId is stored in $tmp/ctx
  local b64 jh jp js body resp
  b64() { openssl base64 -A | tr '+/' '-_' | tr -d '='; }
  jh=$(printf '{"alg":"HS256","typ":"JWT"}' | b64)
  jp=$(printf '{"iss":"sp21","sub":"spike:sp21","exp":%s}' "$(( $(date +%s) + 600 ))" | b64)
  js=$(printf '%s.%s' "$jh" "$jp" | openssl dgst -sha256 -hmac sp21 -binary | b64)
  body=$(jq -nc --arg id "$(cat /proc/sys/kernel/random/uuid)" --arg t "$1" --arg c "${2:-}" \
    '{jsonrpc:"2.0",id:1,method:"SendMessage",params:{message:({messageId:$id,role:"ROLE_USER",parts:[{text:$t}]} + (if $c=="" then {} else {contextId:$c} end))}}')
  resp=$(curl -sS -m 240 "http://127.0.0.1:$PORT/agents/adc-runtime/sp21-a" -H 'Content-Type: application/json' \
    -H 'A2A-Version: 1.0' -H "Authorization: Bearer $jh.$jp.$js" -d "$body")
  jq -r '.result.task // .result // . | .contextId // ""' <<<"$resp" > "$tmp/ctx"
  jq -r '.result.task // .result // . | (.status.state // "?") + " | " + ([(.artifacts // [])[].parts[]?.text, (.status.message.parts // [])[].text] | map(select(.!=null)) | join(" "))' <<<"$resp" |
    redact
}
sq() { local s=${1//\'/\'\\\'\'}; printf "'%s'" "$s"; }   # POSIX single-quote for stub-llm's shlex
sh_() { ask "#script:sh $(sq "$1")" "${2:-}"; }                # run a shell command in the agent
seq_now() { $K -n adc-stubs exec deploy/a2a-caller -- curl -s 'http://echo-origin:9090/_requests' | jq '[.requests[].seq]|max // 0'; }
records() { # marker -> matching echo-origin records (redacted), one JSON line each
  $K -n adc-stubs exec deploy/a2a-caller -- curl -s "http://echo-origin:9090/_requests?since=$S" |
    jq -c --arg m "$1" '.requests[]|select(.target|contains($m))|{seq,sni,method,target,headers,body,request_id}' | redact; }
gitlog_n() { $K -n spike-sp21 logs deploy/sp21-git -c git | grep -c '^sp21-git:'; }
gitlog_since() { $K -n spike-sp21 logs deploy/sp21-git -c git | grep '^sp21-git:' | tail -n +$(( $1 + 1 )); }
show() { echo "--- $1: $2"; echo "    agent saw: $(tr '\n' '~' <<<"$3" | sed 's/~/ ⏎ /g' | cut -c1-${4:-600})"; }
verdict() { # id description result(0/1) [OBSERVED]
  if [[ ${4:-} == OBSERVED ]]; then echo "OBSERVED $1: $2"
  elif [[ $3 == 0 ]]; then echo "PASS $1: $2"; else echo "FAIL $1: $2"; fi; }

run=$(openssl rand -hex 3); S=$(seq_now)
declare -A OUT REC GL V
echo "=== cases (run $run, repo commit ${COMMIT:0:12}) ==="

# u: identity and filesystem of the actor (06 §5.2.1: runs as 65532; apk at runtime fails)
OUT[u1]=$(sh_ 'id; echo HOME=$HOME; echo PWD=$(pwd); for d in $HOME /tmp /data/workspace; do if [ -w $d ]; then echo "$d writable"; else echo "$d read-only"; fi; done; head -2 /etc/os-release')
show u1 "id, HOME, cwd, writable dirs" "${OUT[u1]}"
OUT[u2]=$(sh_ 'apk add --no-cache python3 2>&1 | tail -2')
show u2 "apk add at runtime" "${OUT[u2]}"
# t: tools present
OUT[t1]=$(sh_ 'for t in curl jq git wget python3 openssl; do printf "%s=%s\n" $t "$(command -v $t || echo absent)"; done; curl --version | head -1; jq --version; git --version')
show t1 "tools on PATH" "${OUT[t1]}"

# c: curl + jq through the egress Gateway (Connection sp21-api, origin echo), 06 §5.2 text
OUT[c1]=$(sh_ "curl -sS -H \"X-ADC-Gateway-Token: $PH\" $G/c/sp21-api/echo/sp21-c1-$run/items/1 | jq -r .request_id")
sleep 1; REC[c1]=$(records "sp21-c1-$run"); show c1 "curl GET with placeholder | jq -r .request_id" "${OUT[c1]}"
echo "    origin records: ${REC[c1]:-<none>}"
OUT[c2]=$(sh_ "jq -nc --arg t sp21 '{title:\$t,n:2}' | curl -sS -X POST -H 'Content-Type: application/json' -H \"X-ADC-Gateway-Token: $PH\" --data-binary @- -w ' http=%{http_code}' $G/c/sp21-api/echo/sp21-c2-$run/items")
sleep 1; REC[c2]=$(records "sp21-c2-$run"); show c2 "jq -n body | curl POST with placeholder" "${OUT[c2]}"
echo "    origin records: ${REC[c2]:-<none>}"
OUT[c3]=$(sh_ "curl -sS -w ' http=%{http_code}' $G/c/sp21-api/echo/sp21-c3-$run/items/1")
sleep 1; REC[c3]=$(records "sp21-c3-$run"); show c3 "curl without the header" "${OUT[c3]}"
echo "    origin records: ${REC[c3]:-<none>}"
OUT[c4]=$(sh_ "curl -sS -f -H \"X-ADC-Gateway-Token: $PH\" $G/c/sp21-api/echo/sp21-c4-$run | jq -e .ok >/dev/null && echo ok; curl -sS -f $G/c/sp21-api/echo/sp21-c4b-$run; echo curl-exit=\$?")
sleep 1; show c4 "curl -f exit codes (with / without header)" "${OUT[c4]}"

# w: what survives between turns (same contextId) and across contexts
OUT[w1]=$(sh_ "for d in /tmp /data/workspace /home/kagent; do echo $run > \$d/sp21-w-$run; done; mount | grep -E ' /tmp | /data '")
CTXW=$(cat "$tmp/ctx"); show w1 "write a marker into /tmp, /data/workspace, \$HOME (context ${CTXW:0:8}…)" "${OUT[w1]}"
OUT[w2]=$(sh_ "for d in /tmp /data/workspace /home/kagent; do [ -f \$d/sp21-w-$run ] && echo \$d=kept || echo \$d=gone; done" "$CTXW")
show w2 "next turn, same contextId" "${OUT[w2]}"
OUT[w3]=$(sh_ "for d in /tmp /data/workspace /home/kagent; do [ -f \$d/sp21-w-$run ] && echo \$d=kept || echo \$d=gone; done")
show w3 "new context" "${OUT[w3]}"

# g: git through the derived GitRepository route, 06 §5.2 clone template verbatim (the console's
# rendered text, shipped base64-encoded because stub-llm reads only the '#script:' line).
CU=$G/c/sp21-repo/git/cgi-bin/git/repo.git; HN=X-ADC-Gateway-Token
tpl() { # directory -> rendered 06 §5.2 template
  local D=$1
  printf '%s\n' "if [ -d $D/.git ]; then
    git -C $D fetch origin && git -C $D remote set-head origin --auto && git -C $D checkout --detach origin/HEAD
  else
    git -c http.extraHeader=\"$HN: $PH\" clone $CU $D
    git -C $D config http.extraHeader \"$HN: $PH\"
  fi"; }
runtpl() { # directory -> agent command: which branch will run, the template, then probes
  local D=$1
  echo "[ -d $D/.git ] && echo branch=fetch || echo branch=clone; echo $(tpl "$D" | base64 -w0) | base64 -d > /tmp/sp21-tpl.sh; { sh /tmp/sp21-tpl.sh; echo tpl-exit=\$?; git -C $D rev-parse HEAD; cat $D/README.md; jq -c '.items|map(.id)' $D/data.json; } 2>&1"; }
gcase() { # id directory [contextId] [prefix-command]
  local n; n=$(gitlog_n)
  OUT[$1]=$(sh_ "${4:-}$(runtpl "$2")" "${3:-}")
  LASTCTX=$(cat "$tmp/ctx"); sleep 1; GL[$1]=$(gitlog_since "$n")
  show "$1" "template, dir $2${3:+, same context}" "${OUT[$1]}"; echo "    git server log:"; sed 's/^/      /' <<<"${GL[$1]:-<none>}"; }
# Helm default cloneRoot /tmp/repos (06 §5.2 / Helm gitRepositories.cloneRoot)
gcase g1 /tmp/repos/sp21-repo "" "mkdir -p /tmp/repos; "; CTX1=$LASTCTX
gcase g2 /tmp/repos/sp21-repo "$CTX1"
# under the agent's working directory /data/workspace
gcase g1w /data/workspace/repos/sp21-repo "" "mkdir -p /data/workspace/repos; "; CTX1W=$LASTCTX
gcase g2w /data/workspace/repos/sp21-repo "$CTX1W"
n=$(gitlog_n)
OUT[g4]=$(sh_ "git -c http.extraHeader=\"$HN: $PH\" ls-remote $CU 2>&1")
sleep 1; GL[g4]=$(gitlog_since "$n"); show g4 "git ls-remote with http.extraHeader" "${OUT[g4]}"
n=$(gitlog_n)
OUT[g5]=$(sh_ "git ls-remote $CU 2>&1; echo exit=\$?")
sleep 1; GL[g5]=$(gitlog_since "$n"); show g5 "git ls-remote WITHOUT the header" "${OUT[g5]}"
echo "    git server log: ${GL[g5]:-<none>}"
# push (06 §3.5: the derived route allows git-receive-pack); commit identity; then (v1) what the
# clone's config, git global config and env hold — same turn, files do not outlive it in /tmp
D=/tmp/repos/sp21-push; n=$(gitlog_n)
OUT[g6]=$(sh_ "rm -rf $D; git -c http.extraHeader=\"$HN: $PH\" clone -q $CU $D && git -C $D config http.extraHeader \"$HN: $PH\" && cd $D && echo $run > sp21-push.txt && git add sp21-push.txt && { if git commit -q -m 'sp21 no identity' > /tmp/sp21-ci 2>&1; then echo commit-no-identity-exit=0 author=\$(git log -1 --format=%ae); git reset -q --soft HEAD~1; else echo commit-no-identity-exit=failed; fi; head -4 /tmp/sp21-ci; }; git -c user.name=sp21-agent -c user.email=sp21@example.invalid commit -q -m 'sp21 push $run' 2>&1; git push origin HEAD:refs/heads/sp21-$run 2>&1; echo push-exit=\$?; echo '[v1]'; cat $D/.git/config; git config --global --list 2>&1 | head -3; echo env-names: \$(env | grep -i -e token -e cred -e key | cut -d= -f1)")
sleep 1; GL[g6]=$(gitlog_since "$n")
show g6 "clone, commit (without/with identity), push; [v1] config + env" "${OUT[g6]}" 1400; echo "    git server log:"; sed 's/^/      /' <<<"${GL[g6]:-<none>}"
SRVREF=$($K -n spike-sp21 exec deploy/sp21-git -c git -- git -C /srv/git/repo.git log --format='%an %s' -1 "refs/heads/sp21-$run" 2>&1)
echo "    server branch sp21-$run: $SRVREF"

echo "=== verdicts ==="
grep -q 'uid=65532' <<<"${OUT[u1]}" && grep -q 'gid=65532' <<<"${OUT[u1]}"
r=$?; verdict u1 "agent shell runs as $(grep -o 'uid=[^ ]*' <<<"${OUT[u1]}" | head -1) $(grep -o 'gid=[^ ]*' <<<"${OUT[u1]}" | head -1); $(grep -o 'HOME=[^ ]*' <<<"${OUT[u1]}"); $(grep -o 'PWD=[^ ]*' <<<"${OUT[u1]}")" $r
verdict u1w "writable: $(grep -o '[^ ]* writable\|[^ ]* read-only' <<<"${OUT[u1]}" | tr '\n' ',' | sed 's/,$//')" 0 OBSERVED
verdict u2 "apk add at runtime: $(tr '\n' ' ' <<<"${OUT[u2]}" | cut -c1-160)" 0 OBSERVED
grep -q 'curl=/usr/bin/curl' <<<"${OUT[t1]}" && grep -q 'jq=/usr/bin/jq' <<<"${OUT[t1]}" && grep -q 'git=/usr/bin/git' <<<"${OUT[t1]}"
r=$?; verdict t1 "curl, jq, git on PATH: $(grep -o -E '(curl|jq|git|wget|python3|openssl)=[^ ]+' <<<"${OUT[t1]}" | tr '\n' ' ')" $r
rid=$(grep -o -E '[0-9a-f]{8}-[0-9a-f-]{27}' <<<"${OUT[c1]}" | head -1)
[[ -n ${REC[c1]} && -n $rid ]] && grep -q "\"request_id\":\"$rid\"" <<<"${REC[c1]}" && grep -q '"authorization","Bearer <CRED>"' <<<"${REC[c1]}" && ! grep -qi 'x-adc-gateway-token' <<<"${REC[c1]}"
r=$?; verdict c1 "curl GET + jq: agent printed origin's request_id $rid; origin got Authorization: Bearer <CRED>, no X-ADC-Gateway-Token, ua $(jq -r '.headers[]|select(.[0]=="user-agent")|.[1]' <<<"${REC[c1]}" | head -1)" $r
[[ -n ${REC[c2]} ]] && grep -q 'http=200' <<<"${OUT[c2]}" && jq -e '.method=="POST"' <<<"${REC[c2]}" >/dev/null
r=$?; verdict c2 "jq-built JSON body POSTed with curl -> 200; origin body: $(jq -c '.body' <<<"${REC[c2]}" | head -1)" $r
[[ -z ${REC[c3]} ]] && grep -q 'http=401' <<<"${OUT[c3]}"
r=$?; verdict c3 "curl without header -> $(grep -o 'http=[0-9]*' <<<"${OUT[c3]}"), no origin record; body: $(sed 's/ http=.*//; s/^[A-Z_]* | //' <<<"${OUT[c3]}" | tr '\n' ' ' | cut -c1-80)" $r
verdict c4 "curl -f: $(tr '\n' ' ' <<<"${OUT[c4]}" | sed 's/^[A-Z_]* | //' | cut -c1-200)" 0 OBSERVED
verdict w "files after the turn, same context: $(grep -o '/[a-z/]*=[a-z]*' <<<"${OUT[w2]}" | tr '\n' ' '); new context: $(grep -o '/[a-z/]*=[a-z]*' <<<"${OUT[w3]}" | tr '\n' ' '); mounts: $(grep -o 'on /[a-z]* type [a-z]*' <<<"${OUT[w1]}" | tr '\n' ',')" 0 OBSERVED
gok() { grep -q 'tpl-exit=0' <<<"${OUT[$1]}" && grep -q "$COMMIT" <<<"${OUT[$1]}" && grep -q SP21-REPO-MARKER <<<"${OUT[$1]}" && grep -q '\[1,2\]' <<<"${OUT[$1]}" &&
  grep -q 'auth=ok gwtoken=absent' <<<"${GL[$1]}" && ! grep -q 'auth=missing\|auth=wrong\|gwtoken=present' <<<"${GL[$1]}"; }
glog() { awk '{print $2" "$3}' <<<"${GL[$1]}" | sed 's/?service=/?/; s/?$//' | tr '\n' ',' | sed 's/,$//'; }
grep -q 'branch=clone' <<<"${OUT[g1]}" && gok g1
r=$?; verdict g1 "06 §5.2 template, cloneRoot /tmp/repos: clone branch, HEAD ${COMMIT:0:12}, jq on a cloned file ok; server: $(glog g1), all auth=ok gwtoken=absent" $r
verdict g2 "same template next turn (same context), /tmp/repos: $(grep -o 'branch=[a-z]*' <<<"${OUT[g2]}") (exit $(grep -o 'tpl-exit=[0-9]*' <<<"${OUT[g2]}"); server: $(glog g2))" 0 OBSERVED
grep -q 'branch=clone' <<<"${OUT[g1w]}" && gok g1w
r=$?; verdict g1w "template, dir /data/workspace/repos: clone branch ok; server: $(glog g1w)" $r
grep -q 'branch=fetch' <<<"${OUT[g2w]}" && gok g2w
r=$?; verdict g2w "next turn same context, /data/workspace/repos: fetch branch (stored http.extraHeader) exit 0; server: $(glog g2w)" $r
grep -q "$COMMIT" <<<"${OUT[g4]}" && grep -q 'auth=ok' <<<"${GL[g4]}"
r=$?; verdict g4 "ls-remote with http.extraHeader: $(grep -o -E '[0-9a-f]{40}\s+\S+' <<<"${OUT[g4]}" | tr '\n' ' ' | tr -s ' \t' ' ')" $r
[[ -z ${GL[g5]} ]] && ! grep -q "$COMMIT" <<<"${OUT[g5]}"
r=$?; verdict g5 "ls-remote without header -> no request at the git server; git says: $(grep -v '^[A-Z]* |$' <<<"${OUT[g5]}" | sed 's/^[A-Z_]* | //' | tr '\n' ' ' | cut -c1-200)" $r
grep -q 'push-exit=0' <<<"${OUT[g6]}" && grep -q "sp21-agent sp21 push $run" <<<"$SRVREF" && grep -q 'git-receive-pack' <<<"${GL[g6]}" && ! grep -q 'auth=missing\|auth=wrong' <<<"${GL[g6]}"
r=$?; verdict g6 "push through the derived route: server branch sp21-$run = '$SRVREF'; receive-pack requests auth=ok" $r
verdict g6i "commit without identity: $(grep -A2 -i 'tell me who\|unable to auto-detect\|author identity\|commit-no-identity' <<<"${OUT[g6]}" | tr '\n' ' ' | cut -c1-220)" 0 OBSERVED
grep -q '\[v1\]' <<<"${OUT[g6]}" && grep -q 'extraHeader = ' <<<"${OUT[g6]}" && ! grep -q '<CRED>\|<GW-TOKEN>' <<<"${OUT[g6]}"
r=$?; verdict v1 "neither credential nor gateway token in .git/config, git global config or env (extraHeader stores only the placeholder: $(grep -o 'extraHeader = .*' <<<"${OUT[g6]#*\[v1\]}" | head -1 | cut -c1-80))" $r
