#!/usr/bin/env bash
# Acceptance-only checks of the MVP (docs/10 §7 item 4-6; epic ACC adc-cqp, beads adc-cqp.2,
# adc-cqp.3). See README.md.
#   run.sh [<check name>...]   the checks of test/acceptance/checks/ (all, or the named ones)
# Inputs are environment variables: CONTEXT, GITOPS_REPO, NAMESPACE, CONSOLE, PROXY as for the
# slice smoke harness (test/smoke/README.md), and ACC_VALUES: the values files of the current
# install, separated by spaces, relative to the repository root (the checks that run helm
# upgrade restore exactly these).
# Exit status: 0 every check passed; 1 a check failed; 2 an input is missing or wrong.
set -uo pipefail
export LC_ALL=C

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$HERE/../.." && pwd)"

usage_error() {
  printf 'error: %s\n' "$*" >&2
  exit 2
}
for v in CONTEXT GITOPS_REPO NAMESPACE CONSOLE PROXY ACC_VALUES; do
  [ -n "${!v:-}" ] || usage_error "$v is required (see test/acceptance/README.md)"
done
case "$CONTEXT" in
  kind-agent-dev-console-?*) ;;
  *) usage_error "CONTEXT must be kind-agent-dev-console-<name> (AGENTS.md host rules): refusing $CONTEXT" ;;
esac
if [[ "$GITOPS_REPO" =~ ^[A-Za-z0-9+.-]+://[^/]*@ ]]; then
  usage_error "GITOPS_REPO must not hold a user or credential before the host: use the caller's git credentials"
fi
for f in $ACC_VALUES; do
  [ -f "$ROOT/$f" ] || usage_error "ACC_VALUES: no file $f under the repository root"
done

export SMOKE_CONTEXT="$CONTEXT" SMOKE_LIB="$ROOT/test/smoke/lib.sh" ACC_ROOT="$ROOT"
export GITOPS_REPO NAMESPACE CONSOLE PROXY ACC_VALUES

checks=()
if [ "$#" -eq 0 ]; then
  checks=("$HERE"/checks/*.sh)
else
  for n in "$@"; do
    [ -f "$HERE/checks/$n.sh" ] || usage_error "no check $n in test/acceptance/checks"
    checks+=("$HERE/checks/$n.sh")
  done
fi

fails=0
for check in "${checks[@]}"; do
  name="$(basename "$check" .sh)"
  start=$SECONDS
  bash -euo pipefail "$check" </dev/null
  rc=$?
  if [ "$rc" -eq 0 ]; then
    echo "PASS $name ($((SECONDS - start))s)"
  else
    echo "FAIL $name (exit $rc, $((SECONDS - start))s)"
    fails=$((fails + 1))
  fi
done
if [ "$fails" -eq 0 ]; then result=PASS; else result=FAIL; fi
echo "ACCEPTANCE CHECKS $result (elapsed ${SECONDS}s)"
[ "$fails" -eq 0 ]
