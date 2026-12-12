# shellcheck shell=bash
# Shared by install.sh and smoke.sh. Sourced, not run. Sets CTX and CLUSTER from the first argument.
set -euo pipefail

log() { printf '==> %s\n' "$*" >&2; }
die() { printf 'error: %s\n' "$*" >&2; exit 1; }

CTX="${1:-}"
[ -n "$CTX" ] || die "usage: $(basename "$0") <kube context>   (kind-agent-dev-console-<name>)"
# AGENTS.md host rules: only this repo's kind clusters.
[[ "$CTX" =~ ^kind-agent-dev-console-[a-z0-9]([a-z0-9-]*[a-z0-9])?$ ]] \
  || die "context $CTX refused: it must be kind-agent-dev-console-<name>"
# shellcheck disable=SC2034  # CLUSTER and NS are used by the scripts that source this file
CLUSTER="${CTX#kind-}"
# shellcheck disable=SC2034
NS="adc-stubs"

# Every kubectl call names the context; nothing ever switches the current context.
k() { kubectl --context "$CTX" "$@"; }
