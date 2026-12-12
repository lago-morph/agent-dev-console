# shellcheck shell=bash disable=SC2034
# Settings and helpers of area argocd (bead adc-njl.8), shared by its scripts. Sourced after
# ../lib.sh, not run. Nothing here prints a secret.
#
# The names are the owner's answers on bead adc-njl.1 (question 7) and the chart defaults of
# 04 §9.1 gitops.*; the console chart's MVP values (C9) use the same ones.
ARGOCD_NS="argocd"                                   # gitops.argocd.namespace
ARGOCD_RELEASE="argocd"
GITOPS_REPO="lago-morph/adc-gitops-mvp"              # private, on the owner's GitHub account
GITOPS_REPO_URL="https://github.com/${GITOPS_REPO}.git"   # gitops.repoUrl
GITOPS_BRANCH="main"                                 # gitops.branch
# The console's git token in Vault (KV v2 at adc/): gitops.credential.externalSecret.remoteKey
# adc/gitops-token; ESO's remote key is relative to the store path adc/. One property, named like
# the key of gitops.credential.secretRef (token).
GITOPS_TOKEN_KEY="gitops-token"
GITOPS_TOKEN_PROPERTY="token"
# The owner's fine-grained GitHub token (Contents read/write on GITOPS_REPO only), created in the
# GitHub UI and kept on the host with this cluster's other secrets (SECRETS_DIR of ../lib.sh;
# mode 600; never in git, beads or output). Another file: ADC_GITOPS_TOKEN_FILE, or the path
# argument of put-gitops-token.sh / gitops-repo.sh.
GITOPS_TOKEN_FILE="${ADC_GITOPS_TOKEN_FILE:-${SECRETS_DIR}/github-token}"

# The scripts of this area hold the token in a shell variable: a traced shell would print it.
case "$-" in *x*) die "refusing to run with shell tracing (set -x / bash -x): it would print the git token";; esac

# gitops_git <git args>: git with the token in $GITOPS_TOKEN as the HTTPS password. The token
# reaches git only in the environment of that one process and is answered by a credential helper:
# never an argument, a URL or a config value. The host's git configuration does not apply (no
# global or system file, no GIT_CONFIG_COUNT entries from the environment, no hooks), so no
# url.*.insteadOf can move the request to another URL or to SSH, no other credential helper (gh's,
# a keychain) can answer in the token's place and no extra header or hook can see it.
gitops_git() {
  # shellcheck disable=SC2016  # the helper is expanded by the shell git starts, not here
  GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 GIT_CONFIG_COUNT=0 GIT_TERMINAL_PROMPT=0 \
  GITOPS_TOKEN="$GITOPS_TOKEN" git -c core.hooksPath=/dev/null -c credential.helper= \
    -c credential.helper='!f() { [ "$1" = get ] && printf "username=x-access-token\npassword=%s\n" "$GITOPS_TOKEN"; }; f' \
    "$@"
}

# vault_gitops_token: the token as Vault holds it, on stdout (for a pipe or a variable; never print it).
vault_gitops_token() { vault_root kv get -field="$GITOPS_TOKEN_PROPERTY" "adc/$GITOPS_TOKEN_KEY" 2>/dev/null; }
