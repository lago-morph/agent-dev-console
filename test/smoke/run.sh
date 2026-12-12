#!/usr/bin/env bash
# Slice smoke runner (bead adc-tiy.3, docs/10 §3 and §4). See README.md.
#   run.sh smoke    the checks of test/smoke/s<SLICE>/, then the canary check
#   run.sh canary   the canary check only
# Inputs are environment variables (test/Makefile passes its variables on):
#   SLICE (smoke only), CONTEXT, GITOPS_REPO, NAMESPACE, CONSOLE, PROXY, LOGS
# Exit status: 0 every check and the canary check passed; 1 a check or the canary check failed;
# 2 an input is missing or wrong, or the slice has no checks (nothing was run).
set -uo pipefail
export LC_ALL=C

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$HERE/../.." && pwd)"
# For the self-test only: where the s<n>/ directories are, and a scanner to use instead of
# building test/canary.
SMOKE_DIR="${SMOKE_DIR:-$HERE}"
SMOKE_CANARY_BIN="${SMOKE_CANARY_BIN:-}"

usage_error() {
  printf 'error: %s\n' "$*" >&2
  exit 2
}

need() {
  local name
  for name in "$@"; do
    [ -n "${!name:-}" ] || usage_error "$name is required (see test/smoke/README.md)"
  done
}

check_inputs() {
  need CONTEXT GITOPS_REPO NAMESPACE CONSOLE PROXY LOGS
  case "$CONTEXT" in
    kind-agent-dev-console-?*) ;;
    *) usage_error "CONTEXT must be kind-agent-dev-console-<name>, a cluster of this repo (AGENTS.md host rules): refusing $CONTEXT" ;;
  esac
  [ "$LOGS" = kubectl ] || usage_error "LOGS must be kubectl (the only log source there is; see test/smoke/README.md)"
  # The value is not printed: it would hold the credential.
  # Any user part (user@, token@, user:password@) in the authority of a URL is refused.
  if [[ "$GITOPS_REPO" =~ ^[A-Za-z0-9+.-]+://[^/]*@ ]]; then
    usage_error "GITOPS_REPO must not hold a user or credential before the host (https://<host>/..., not https://<user>@<host>/...): use the caller's git credentials"
  fi
}

# canary_check: clones the GitOps repo, fetches the logs of the two workloads and hands both to
# the scanner. Prints the scanner's match lines and one PASS or FAIL line. Status 0 only if clean.
canary_check() {
  local scanner="$SMOKE_CANARY_BIN" rc
  if [ -z "$scanner" ]; then
    scanner="$TMP/canary"
    if ! (cd "$REPO_ROOT" && go build -o "$scanner" ./test/canary); then
      echo "FAIL canary check (could not build test/canary)"
      return 1
    fi
  fi
  if ! git clone --quiet --mirror -- "$GITOPS_REPO" "$TMP/gitops.git"; then
    echo "FAIL canary check (could not clone the GitOps repo)"
    return 1
  fi
  # A corpus with nothing in it is not a clean corpus: nothing scanned is a FAIL.
  if [ -z "$(git --git-dir="$TMP/gitops.git" rev-list --all --max-count=1)" ]; then
    echo "FAIL canary check (the GitOps repo has no commits: nothing to scan)"
    return 1
  fi
  if ! k -n "$NAMESPACE" logs "$CONSOLE" --all-pods=true --all-containers=true --tail=-1 >"$TMP/console.log"; then
    echo "FAIL canary check (could not get the logs of $CONSOLE in $NAMESPACE)"
    return 1
  fi
  if [ ! -s "$TMP/console.log" ]; then
    echo "FAIL canary check (the logs of $CONSOLE in $NAMESPACE are empty: nothing to scan)"
    return 1
  fi
  if ! k -n "$NAMESPACE" logs "$PROXY" --all-pods=true --all-containers=true --tail=-1 >"$TMP/proxy.log"; then
    echo "FAIL canary check (could not get the logs of $PROXY in $NAMESPACE)"
    return 1
  fi
  if [ ! -s "$TMP/proxy.log" ]; then
    echo "FAIL canary check (the logs of $PROXY in $NAMESPACE are empty: nothing to scan)"
    return 1
  fi
  "$scanner" -repo "$TMP/gitops.git" "$TMP/console.log" "$TMP/proxy.log"
  rc=$?
  case "$rc" in
    0) echo "PASS canary check" ;;
    1) echo "FAIL canary check (canary found, see the lines above)" ;;
    *) echo "FAIL canary check (scanner error, status $rc: the scan is not complete)" ;;
  esac
  [ "$rc" -eq 0 ]
}

mode="${1:-}"
case "$mode" in
  smoke)
    need SLICE
    case "$SLICE" in
      1 | 2 | 3 | 4) ;;
      *) usage_error "SLICE must be 1, 2, 3 or 4: got $SLICE" ;;
    esac
    ;;
  canary) ;;
  *) usage_error "usage: run.sh smoke|canary" ;;
esac
check_inputs

export SMOKE_CONTEXT="$CONTEXT"
export SMOKE_LIB="$HERE/lib.sh"
# shellcheck source=SCRIPTDIR/lib.sh
. "$SMOKE_LIB"

checks=()
if [ "$mode" = smoke ]; then
  shopt -s nullglob
  checks=("$SMOKE_DIR/s$SLICE"/*.sh)
  shopt -u nullglob
  [ "${#checks[@]}" -gt 0 ] || usage_error "slice $SLICE has no checks: no *.sh file in $SMOKE_DIR/s$SLICE"
fi

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

fails=0
for check in "${checks[@]}"; do
  name="$(basename "$check" .sh)"
  # -euo pipefail for every check: a command that fails anywhere in it fails the check.
  bash -euo pipefail "$check" </dev/null
  rc=$?
  if [ "$rc" -eq 0 ]; then
    echo "PASS $name"
  else
    echo "FAIL $name (exit $rc)"
    fails=$((fails + 1))
  fi
done

canary_check || fails=$((fails + 1))

if [ "$mode" = smoke ]; then
  if [ "$fails" -eq 0 ]; then result=PASS; else result=FAIL; fi
  echo "SLICE $SLICE $result (elapsed ${SECONDS}s)"
fi
[ "$fails" -eq 0 ] || exit 1
