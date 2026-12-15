#!/usr/bin/env bash
# S2 GitRepository (docs/10 §6.2 S2; bead adc-2zg.3): AC-GITREPO-15 (read-write part; Basic scheme
# per SP-39): a GitRepository on a real private GitHub repository (the install's GitOps repo,
# $GITOPS_REPO) with the Basic scheme and the install's GitOps token Secret as its secretRef.
# The agent clones it with the generated instructions (clone root /data/adc/repos, 00 §24.2) and
# HEAD is GitHub's; it pushes HEAD to a new branch s2-<run> (SP-21 g6) and the branch exists on
# GitHub with that commit; a request outside the repository's path is refused by the derived
# egress. The git identity of the clone is the Worker's (00 §26.3 item 5). The branch is deleted
# again with the caller's git credentials; every console object is deleted.
# shellcheck source=SCRIPTDIR/../lib.sh
. "$SMOKE_LIB"
# shellcheck source=SCRIPTDIR/../console.bash
. "$(dirname "$0")/../console.bash"
# shellcheck source=SCRIPTDIR/../agent.bash
. "$(dirname "$0")/../agent.bash"

S="$(smoke_suffix)"
LLM_URL=https://stub-llm.adc-stubs.svc.cluster.local:8443
case "$GITOPS_REPO" in
  https://github.com/*) URL="${GITOPS_REPO%.git}" ;;
  *) echo "GITOPS_REPO $GITOPS_REPO is not a https://github.com/ URL" >&2; exit 1 ;;
esac
# The install's GitOps token Secret (charts/adc gitops.credential; key token).
TOKEN_SECRET="${S2_GIT_SECRET:-adc-gitops-token}"
R="s2r-$S"
W="s2wg-$S"
M="s2m-$S"
AGENT="$W-$M"
BRANCH="s2-$S"
REPO_PATH="${URL#https://github.com}"
GIT_BASE="http://adc-egress-$R.$NAMESPACE.svc.cluster.local:8080/git"
login alice
login bob

write() { # <who> <METHOD> <path> <want> [<body>]
  head_commit "$1"
  api "$1" "$2" "$3" "${5:-}"
  expect_status "$4" "$1 $2 $3" || { echo "$API_BODY" >&2; return 1; }
}

CLEANED=''
cleanup() {
  [ -z "$CLEANED" ] || return 0
  [ "${1:-}" = strict ] || set +e
  if git ls-remote --exit-code --heads -- "$GITOPS_REPO" "$BRANCH" >/dev/null 2>&1; then
    git push --quiet -- "$GITOPS_REPO" ":refs/heads/$BRANCH" >&2
  fi
  write bob PUT "/api/v1/workers/$W" 200 "{\"metadata\":{\"name\":\"$W\"},\"spec\":{}}"
  write bob DELETE "/api/v1/workers/$W" 200
  write alice DELETE "/api/v1/gitrepositories/$R" 200
  write alice PUT "/api/v1/models/$M" 200 \
    "{\"metadata\":{\"name\":\"$M\"},\"spec\":{\"provider\":\"anthropic\",\"modelId\":\"claude-haiku-5-5\",\"baseUrl\":\"$LLM_URL\",\"secretRef\":{\"name\":\"none\",\"key\":\"value\"}}}"
  write alice DELETE "/api/v1/models/$M" 200
  write alice DELETE "/api/v1/credentials/s2key-$S" 200
  CLEANED=1
}
# shellcheck disable=SC2064 # the earlier trap is expanded now, on purpose
trap "cleanup >/dev/null; $(trap -p EXIT | sed -e "s/^trap -- '//" -e "s/' EXIT\$//")" EXIT

k -n "$NAMESPACE" get secret "$TOKEN_SECRET" -o jsonpath='{.data.token}' | grep -q . ||
  { echo "Secret $NAMESPACE/$TOKEN_SECRET has no key token" >&2; exit 1; }

write alice POST /api/v1/credentials 201 \
  "{\"metadata\":{\"name\":\"s2key-$S\"},\"spec\":{\"type\":\"api-key\"},\"value\":{\"data\":\"CANARY-s2key-$(head -c16 /dev/urandom | od -An -tx1 | tr -d ' \n')\"}}"
write alice POST /api/v1/models 201 \
  "{\"metadata\":{\"name\":\"$M\"},\"spec\":{\"provider\":\"anthropic\",\"modelId\":\"claude-haiku-5-5\",\"baseUrl\":\"$LLM_URL\",\"credentialRef\":{\"name\":\"s2key-$S\"}}}"
write alice POST /api/v1/gitrepositories 201 \
  "{\"metadata\":{\"name\":\"$R\"},\"spec\":{\"url\":\"$URL\",\"auth\":{\"scheme\":\"basic\",\"username\":\"x-access-token\",\"secretRef\":{\"name\":\"$TOKEN_SECRET\",\"key\":\"token\"}}}}"
write bob POST /api/v1/workers 201 \
  "{\"metadata\":{\"name\":\"$W\"},\"spec\":{\"systemPrompt\":[{\"text\":\"S2 git probe.\"}],\"modelRefs\":[{\"name\":\"$M\"}],\"gitRepositoryRefs\":[{\"name\":\"$R\"}]}}"
wait_synced "$API_COMMIT"
wait_until 300 agent_ready "$AGENT" || { k -n "$AGENT_NS" get agent "$AGENT" -o yaml >&2 || true; exit 1; }

main_sha="$(git ls-remote -- "$GITOPS_REPO" refs/heads/main | cut -f1)"
[ -n "$main_sha" ] || { echo "no main on $GITOPS_REPO" >&2; exit 1; }

# Clone with the generated instructions; HEAD is GitHub's main (it can have moved by one console
# commit in between: then HEAD is an ancestor of main now).
agent_ask "$AGENT" "#script:git clone $R"
head="$(sed -n 's/.*exit=0 head=\([0-9a-f]\{40\}\).*/\1/p' <<<"$AGENT_TEXT" | tail -1)"
[ -n "$head" ] || { echo "clone of $R failed: $AGENT_TEXT" >&2; exit 1; }
if [ "$head" != "$main_sha" ]; then
  now="$(git ls-remote -- "$GITOPS_REPO" refs/heads/main | cut -f1)"
  [ "$head" = "$now" ] || { echo "clone HEAD $head, want GitHub main $main_sha (now $now)" >&2; exit 1; }
fi
# The clone has the Worker's git identity (00 §26.3 item 5). Same conversation: a new one starts
# with an empty /data (the clone lives only within one context, G1 C-6).
agent_ask "$AGENT" "#script:sh 'git -C /data/adc/repos/$R config user.name; git -C /data/adc/repos/$R config user.email'" "$AGENT_CONTEXT"
if ! grep -qx "$W" <<<"$AGENT_TEXT" || ! grep -qx "$W@noreply.invalid" <<<"$AGENT_TEXT"; then
  echo "git identity of the clone: $AGENT_TEXT, want $W / $W@noreply.invalid" >&2; exit 1
fi

# Push HEAD to a new branch: it exists on GitHub with that commit.
agent_ask "$AGENT" "#script:git push $R $BRANCH"
grep -q 'exit=0' <<<"$AGENT_TEXT" || { echo "push to $BRANCH failed: $AGENT_TEXT" >&2; exit 1; }
pushed="$(git ls-remote -- "$GITOPS_REPO" "refs/heads/$BRANCH" | cut -f1)"
[ "$pushed" = "$head" ] || { echo "branch $BRANCH on GitHub: '$pushed', want $head" >&2; exit 1; }

# A path outside the repository is refused by the derived egress (git-get / git-post only).
agent_ask "$AGENT" "#script:http GET $GIT_BASE /lago-morph/other-repo/info/refs?service=git-upload-pack"
code="$(grep -oE '[0-9]{3}' <<<"$AGENT_TEXT" | tail -1 || true)"
case "$code" in
  2??) echo "GET outside $REPO_PATH answered $code, want refused" >&2; exit 1 ;;
esac

echo "GitRepository $R: clone HEAD $head = GitHub, identity $W, push created $BRANCH, other paths refused (${code:-no status})"

cleanup strict
head_commit bob
wait_synced "$BASE"
agent_gone() { [ -z "$(k -n "$AGENT_NS" get agent "$1" --ignore-not-found -o name)" ]; }
wait_until 120 agent_gone "$AGENT" || { echo "runtime agent $AGENT still in the cluster after its Worker was deleted" >&2; exit 1; }
echo "objects and branch $BRANCH deleted; runtime agent gone"
