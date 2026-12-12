#!/usr/bin/env bash
# The GitOps repo of the MVP (owner's answer on bead adc-njl.1, question 7): private, on the
# owner's GitHub account, default branch main. Verifies that it exists with branch main and
# creates it only if it is missing. Idempotent; changes nothing in an existing repo.
#   1. With the console's token file (argocd-lib.sh), if it is there: git ls-remote. An answer
#      settles it (the token is for this repo only).
#   2. Otherwise with gh (the owner's login on the host): looks the repo up, and creates it,
#      private with a first commit on main (GitHub's README), only when GitHub says it is not there.
# Usage: gitops-repo.sh [token file]
# shellcheck source=SCRIPTDIR/../lib.sh
. "$(dirname "$0")/../lib.sh"
# shellcheck source=SCRIPTDIR/argocd-lib.sh
. "$(dirname "$0")/argocd-lib.sh"

file="${1:-$GITOPS_TOKEN_FILE}"
if [ -s "$file" ]; then
  GITOPS_TOKEN="$(tr -d '\r\n' <"$file")"
  if heads="$(gitops_git ls-remote --heads "$GITOPS_REPO_URL" 2>/dev/null)"; then
    sha="$(awk -v ref="refs/heads/$GITOPS_BRANCH" '$2 == ref {print $1}' <<<"$heads")"
    [ -n "$sha" ] || die "GitOps repo $GITOPS_REPO exists but has no branch $GITOPS_BRANCH"
    log "GitOps repo $GITOPS_REPO exists, branch $GITOPS_BRANCH at ${sha:0:7} (read with the token of $file)"
    exit 0
  fi
  log "the token of $file cannot read $GITOPS_REPO; asking gh"
fi

if info="$(gh api "repos/$GITOPS_REPO" 2>&1)"; then
  log "GitOps repo $GITOPS_REPO exists ($(jq -r '"\(.visibility), default branch \(.default_branch)"' <<<"$info"))"
elif grep -q 'HTTP 404' <<<"$info"; then
  log "GitOps repo $GITOPS_REPO not found: creating it (private, first commit on $GITOPS_BRANCH)"
  gh repo create "$GITOPS_REPO" --private --add-readme \
    --description "GitOps repo of the agent-dev-console MVP (written by the console, synced by ArgoCD)" >/dev/null
else
  die "cannot look up $GITOPS_REPO with gh: $(tail -n1 <<<"$info")"
fi
gh api "repos/$GITOPS_REPO/branches/$GITOPS_BRANCH" >/dev/null 2>&1 \
  || die "GitOps repo $GITOPS_REPO has no branch $GITOPS_BRANCH"
log "GitOps repo $GITOPS_REPO has branch $GITOPS_BRANCH"
