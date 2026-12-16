#!/usr/bin/env bash
# The first Connections of docs/00 §9 on the demo Worker (bead adc-cqp.6; owner checklist T1-T4,
# docs/install/acceptance-owner-checklist.md §1). Not a check of run.sh: the objects stay in place.
#   connections.sh <context> create   as alice (mock-oidc: run it while the release is on the S1
#                                     overlay, under the MVP cluster lock); creates what is missing
#   connections.sh <context> prove    one real call per Connection by the demo Runtime Agent
#                                     (kagent A2A, no console session needed) and the read-only
#                                     push refusal of AC-GITREPO-15
# Objects (tokens read by path from $TOKEN_DIR, default ~/.secrets/agent-dev-console-mvp, never
# printed; the trailing newline is stripped):
#   Credential github-ro-token (T1), github-issues-token (T2), github-actions-token (T3),
#     ghcr-read-token (T4, stored as base64("ghcr:<token>") for the Basic scheme of ghcr.io/token)
#   GitRepository adc-gitops-ro      Git provider, read-only git: lago-morph/adc-gitops-mvp, T1
#   Connection github-repo-ro        Git provider, read-only API: GET on both repositories, T1
#   Connection github-issues         Issues, read-only: GET .../agent-dev-console/issues, T2
#   Connection github-actions        CI/CD: GET and POST .../agent-dev-console/actions, T3
#   Connection ghcr                  Container registry, read-only: GET ghcr.io/token, T4
#   Worker demo                      gets the four Connections and the GitRepository
set -euo pipefail
CTX="${1:?usage: connections.sh <context> create|prove}"
MODE="${2:?usage: connections.sh <context> create|prove}"
case "$CTX" in kind-agent-dev-console-?*) ;; *) echo "refusing context $CTX (AGENTS.md host rules)" >&2; exit 2 ;; esac
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
export SMOKE_CONTEXT="$CTX" NAMESPACE="${NAMESPACE:-adc-system}"
export GITOPS_REPO="${GITOPS_REPO:-https://github.com/lago-morph/adc-gitops-mvp.git}"
TOKEN_DIR="${TOKEN_DIR:-$HOME/.secrets/agent-dev-console-mvp}"
OWNER=lago-morph
REPO="agent-dev-console"
GITOPS="${GITOPS_REPO%.git}"
GITOPS_PATH="${GITOPS#https://github.com}"
AGENT=demo-demo-haiku
BEARER="Bearer {{value}}"
# shellcheck source=SCRIPTDIR/../smoke/lib.sh
. "$ROOT/test/smoke/lib.sh"

egress() { printf 'http://adc-egress-%s.%s.svc.cluster.local:8080/%s' "$1" "$NAMESPACE" "$2"; }

create() {
  local f
  for f in github-ro-token github-issues-token github-actions-token ghcr-read-token; do
    [ -s "$TOKEN_DIR/$f" ] || { echo "no token file $TOKEN_DIR/$f" >&2; exit 1; }
  done
  # shellcheck source=SCRIPTDIR/../smoke/console.bash
  . "$ROOT/test/smoke/console.bash"
  login alice
  LAST=''
  ensure() { # <plural> <name> <body>: creates the object unless it exists
    BASE='' api alice GET "/api/v1/$1/$2"
    if [ "$API_STATUS" = 200 ]; then echo "kept    $1/$2"; return 0; fi
    head_commit alice
    api alice POST "/api/v1/$1" "$3"
    expect_status 201 "create $1/$2" || { echo "$API_BODY" >&2; return 1; }
    LAST="$API_COMMIT"
    echo "created $1/$2"
  }
  cred() { # <name> <type> <description> raw|basic: the value is the token (without its newline)
    # or base64("ghcr:<token>")
    ensure credentials "$1" "$(jq -c -n --rawfile v "$TOKEN_DIR/$1" --arg n "$1" --arg t "$2" --arg d "$3" --arg m "$4" \
      '($v | rtrimstr("\n")) as $v | {metadata:{name:$n},spec:{type:$t,description:$d},
        value:{data:(if $m == "basic" then "ghcr:\($v)" | @base64 else $v end)}}')"
  }
  cred github-ro-token generic "T1: GitHub fine-grained, Contents read-only ($REPO, adc-gitops-mvp)" raw
  cred github-issues-token bearer-token "T2: GitHub fine-grained, Issues read-only ($REPO)" raw
  cred github-actions-token bearer-token "T3: GitHub fine-grained, Actions read and write ($REPO)" raw
  # GHCR's token endpoint takes Basic only; the Connection's format is a prefix plus the value.
  cred ghcr-read-token generic "T4: GitHub classic, read:packages; value is base64(ghcr:<token>)" basic

  ensure gitrepositories adc-gitops-ro "$(jq -c -n --arg u "$GITOPS" '{metadata:{name:"adc-gitops-ro"},spec:{
    description:"Git provider, read-only git (00 §9): the GitOps repository, token T1",url:$u,
    auth:{scheme:"basic",username:"x-access-token",credentialRef:{name:"github-ro-token"}}}}')"
  conn() { # <name> <description> <origin> <rules JSON> <credential> [<format>]: the credential
    # on the one origin "api" (00 §31: a credential per origin)
    ensure connections "$1" "$(jq -c -n --arg n "$1" --arg d "$2" --arg o "$3" --argjson r "$4" --arg c "$5" --arg fmt "${6:-$BEARER}" \
      '{metadata:{name:$n},spec:{description:$d,egress:{origins:[{name:"api",origin:$o,rules:$r,
        credential:{credentialRef:{name:$c},in:"header",name:"Authorization",format:$fmt}}]}}}')"
  }
  conn github-repo-ro "Git provider, read-only API (00 §9): repository metadata and contents" https://api.github.com \
    "[{\"path\":\"/repos/$OWNER/$REPO\",\"methods\":[\"GET\"]},{\"path\":\"/repos$GITOPS_PATH\",\"methods\":[\"GET\"]}]" github-ro-token
  conn github-issues "Issues, read-only (00 §9): GitHub Issues of $OWNER/$REPO" https://api.github.com \
    "[{\"path\":\"/repos/$OWNER/$REPO/issues\",\"methods\":[\"GET\"]}]" github-issues-token
  conn github-actions "CI/CD (00 §9): GitHub Actions of $OWNER/$REPO, read and trigger" https://api.github.com \
    "[{\"path\":\"/repos/$OWNER/$REPO/actions\",\"methods\":[\"GET\",\"POST\"]}]" github-actions-token
  conn ghcr "Container registry, read-only (00 §9): GHCR token endpoint (registry login)" https://ghcr.io \
    '[{"path":"/token","methods":["GET"]}]' ghcr-read-token 'Basic {{value}}'

  BASE='' api alice GET /api/v1/workers/demo
  expect_status 200 "GET /api/v1/workers/demo (run test/acceptance/demo.sh first)" || exit 1
  local want body
  want='{"connectionRefs":[{"name":"github-repo-ro"},{"name":"github-issues"},{"name":"github-actions"},{"name":"ghcr"}],"gitRepositoryRefs":[{"name":"adc-gitops-ro"}]}'
  body="$(jq -c --argjson w "$want" '{metadata:{name:.metadata.name},spec:(.spec + $w)}' <<<"$API_BODY")"
  if [ "$(jq -c '.spec | {connectionRefs, gitRepositoryRefs}' <<<"$API_BODY")" = "$want" ]; then
    echo "kept    workers/demo"
  else
    head_commit alice
    api alice PUT /api/v1/workers/demo "$body"
    expect_status 200 "update workers/demo" || { echo "$API_BODY" >&2; exit 1; }
    LAST="$API_COMMIT"
    echo "updated workers/demo"
  fi
  [ -z "$LAST" ] || wait_synced "$LAST"
}

prove() {
  # shellcheck source=SCRIPTDIR/../smoke/agent.bash
  . "$ROOT/test/smoke/agent.bash"
  local fail=0 S branch out head main latest
  wait_until 300 agent_ready "$AGENT"
  # run <command>: the demo agent runs <command> in its shell and answers with the output.
  run() { agent_ask "$AGENT" "Run exactly this shell command and reply with its output only, verbatim, nothing else:
$1" ${2:+"$2"}; }
  check() { # <what> <extended regex> : the last answer matches
    if grep -Eq "$2" <<<"$AGENT_TEXT"; then echo "ok   $1: $(tr '\n' ' ' <<<"$AGENT_TEXT" | cut -c1-160)"
    else echo "FAIL $1: $(tr '\n' ' ' <<<"$AGENT_TEXT" | cut -c1-300)" >&2; fail=1; fi
  }
  local B
  B="$(egress github-repo-ro api)"
  run "curl -s -o /tmp/r.json -w 'status=%{http_code}\n' $B/repos/$OWNER/$REPO && jq -r '\"full_name=\(.full_name)\"' /tmp/r.json"
  check "github-repo-ro: read repository $OWNER/$REPO" "status=200" && check "github-repo-ro: repository name" "full_name=$OWNER/$REPO"

  latest="$(gh api "repos/$OWNER/$REPO/issues?state=all&per_page=1" --jq '.[0].number')"
  B="$(egress github-issues api)"
  run "curl -s -o /tmp/i.json -w 'status=%{http_code}\n' '$B/repos/$OWNER/$REPO/issues?state=all&per_page=1' && jq -r '\"latest=#\(.[0].number)\"' /tmp/i.json"
  check "github-issues: list issues" "status=200"
  out="$(sed -n 's/.*latest=#\([0-9]*\).*/\1/p' <<<"$AGENT_TEXT" | tail -1)"
  if [ -n "$out" ] && [ "$out" -ge "$latest" ]; then echo "ok   github-issues: latest #$out (gh: #$latest)"
  else echo "FAIL github-issues: latest '$out', gh says #$latest" >&2; fail=1; fi

  B="$(egress github-actions api)"
  run "curl -s -o /tmp/a.json -w 'status=%{http_code}\n' '$B/repos/$OWNER/$REPO/actions/runs?per_page=1' && jq -r '\"runs=\(.total_count) latest=\(.workflow_runs[0].name)\"' /tmp/a.json"
  check "github-actions: list workflow runs" "status=200" && check "github-actions: runs counted" "runs=[1-9]"

  B="$(egress ghcr api)"
  run "curl -s -o /tmp/g.json -w 'status=%{http_code}\n' '$B/token?service=ghcr.io&scope=repository:$OWNER/$REPO:pull' && jq -r 'if has(\"token\") then \"login=ok\" else \"login=no\" end' /tmp/g.json"
  check "ghcr: registry login (token endpoint)" "status=200" && check "ghcr: registry token issued" "login=ok"

  # AC-GITREPO-15, read-only half: clone with the generated instructions (HEAD is GitHub's), then
  # a push with the read-only token is refused by GitHub and no branch appears.
  S="$(date +%H%M%S)"
  branch="acc-ro-$S"
  main="$(git ls-remote -- "$GITOPS_REPO" refs/heads/main | cut -f1)"
  agent_ask "$AGENT" "Follow the system-generated instructions for Git repository adc-gitops-ro to make an up-to-date clone. Then run exactly: git -C /data/adc/repos/adc-gitops-ro rev-parse HEAD
Reply with the output of that last command only, verbatim."
  head="$(grep -oE '[0-9a-f]{40}' <<<"$AGENT_TEXT" | tail -1 || true)"
  if [ -n "$head" ] && { [ "$head" = "$main" ] || [ "$head" = "$(git ls-remote -- "$GITOPS_REPO" refs/heads/main | cut -f1)" ]; }; then
    echo "ok   adc-gitops-ro: clone HEAD $head = GitHub main"
  else echo "FAIL adc-gitops-ro: clone HEAD '$head', GitHub main $main: $(cut -c1-300 <<<"$AGENT_TEXT")" >&2; fail=1; fi
  run "git -C /data/adc/repos/adc-gitops-ro push origin HEAD:refs/heads/$branch 2>&1; echo exit=\$?" "$AGENT_CONTEXT"
  check "adc-gitops-ro: push refused" "exit=[1-9]" && check "adc-gitops-ro: refused by GitHub" "403|not granted|denied"
  if git ls-remote --exit-code --heads -- "$GITOPS_REPO" "$branch" >/dev/null 2>&1; then
    echo "FAIL adc-gitops-ro: branch $branch exists on GitHub" >&2; fail=1
    git push --quiet -- "$GITOPS_REPO" ":refs/heads/$branch" >&2 || true
  else echo "ok   adc-gitops-ro: no branch $branch on GitHub"; fi

  [ "$fail" = 0 ] || { echo "CONNECTIONS FAIL"; exit 1; }
  echo "CONNECTIONS PASS"
}

case "$MODE" in
  create) create ;;
  prove) prove ;;
  *) echo "usage: connections.sh <context> create|prove" >&2; exit 2 ;;
esac
