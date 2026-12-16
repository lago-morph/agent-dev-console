#!/usr/bin/env bash
# GitOps history (AC-GITOPS-15, formerly AC-NEUT-01; AC-CRED-13 manifest part; docs/10 §7
# items 4, 5; bead adc-cqp.3): every manifest of every commit since the fresh install (the last
# commit of test/smoke/install-s1.sh that emptied console/, or ACC_GITOPS_SINCE) is parsed by
# gitops_history.py: ConfigMaps outside generated/, adapter objects under generated/ whose owner
# is a console object of the commit, generated/ changed only together with a console object (or
# by the console's init / regenerate commits), and no Secret anywhere. The secret values themselves
# are the canary check's (test/smoke/run.sh canary).
# shellcheck source=SCRIPTDIR/../../smoke/lib.sh
. "$SMOKE_LIB"

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
git clone --quiet --bare -- "$GITOPS_REPO" "$TMP/gitops.git"
since="${ACC_GITOPS_SINCE:-$(git --git-dir="$TMP/gitops.git" log -1 --format=%H \
  --grep='^smoke: empty the console path for a fresh S1 install' HEAD)}"
[ -n "$since" ] || { echo "no install-s1 commit in the GitOps repo: set ACC_GITOPS_SINCE" >&2; exit 1; }
values="$(helm --kube-context "$SMOKE_CONTEXT" get values adc -n "$NAMESPACE" --all -o json)"
path="$(jq -r .gitops.path <<<"$values")"
author="$(jq -r .gitops.commitAuthor.name <<<"$values")"
echo "AC-GITOPS-15: commits after ${since:0:10} under $path/, console author $author"
python3 -I "$(dirname "$0")/../gitops_history.py" "$TMP/gitops.git" "$path" "$since" "$author"
