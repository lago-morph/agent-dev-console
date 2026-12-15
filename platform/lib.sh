# shellcheck shell=bash disable=SC2034
# Shared settings and helpers of the MVP platform scripts (bead adc-njl.2). Sourced, not run.
# No secret is ever set here or printed by any script. Secrets of this cluster, when later beads
# need them, live on the host under SECRETS_DIR (never in git), which is not the dev cluster's
# ~/.secrets/agent-dev-console.
set -euo pipefail

PLATFORM_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
VERSIONS="${PLATFORM_DIR}/versions.yaml"
CLUSTER="agent-dev-console-mvp"
CTX="kind-${CLUSTER}"
SECRETS_DIR="${HOME}/.secrets/agent-dev-console-mvp"

# Platform areas, in install order. Each area is platform/<area>/ with install.sh (idempotent,
# converges) and smoke.sh (prints PASS/FAIL per check, exits 1 on any FAIL). up.sh runs the
# install.sh files after cluster.sh; smoke.sh runs cluster-smoke.sh and then each smoke.sh.
# The full order is fixed here up front so parallel beads don't all edit this line; an area
# whose install.sh / smoke.sh does not exist yet is skipped by up.sh and smoke.sh.
AREAS=(namespaces tunnel net gateway vault eso telemetry/backends telemetry/collector argocd idp netpol)

# Every kubectl call names the context; no script ever switches the current context.
k() { kubectl --context "$CTX" "$@"; }
log() { printf '==> %s\n' "$*" >&2; }
die() { printf 'error: %s\n' "$*" >&2; exit 1; }

# port_forward <log> <kubectl args...>: starts `kubectl --context $CTX <args>` (a port-forward) in
# the background, output to <log>, and appends its pid to the file $PF_PIDS. The background job is
# kubectl itself (exec), so a kill stops it; a function in the background (k ... &) would leave
# kubectl running. The pid goes to a file, not a variable, so a call inside $(...) is recorded too.
# stop_port_forwards (call it from the EXIT trap) kills every recorded port-forward.
port_forward() {
  local log="$1"; shift
  (exec kubectl --context "$CTX" "$@" >"$log" 2>&1) &
  echo "$!" >>"${PF_PIDS:?port_forward needs PF_PIDS}"
}
stop_port_forwards() {
  [ -s "${PF_PIDS:-}" ] || return 0
  # shellcheck disable=SC2046 # one pid per line
  kill $(cat "$PF_PIDS") 2>/dev/null || true
}

# pin <dotted.path>: prints a scalar from versions.yaml, e.g. "pin calico.version".
# A small reader for the block-mapping style of versions.yaml (no yq needed); list items are
# skipped; a flow map ({name: x, version: y}) can be read one level down (pin vault.chart.version); lists cannot.
# Fails if the path is missing or not a scalar.
pin() {
  local v
  v="$(awk -v path="$1" '
    BEGIN { n = split(path, want, ".") }
    /^[[:space:]]*(#|$)/ { next }
    {
      match($0, /^ */); ind = RLENGTH
      line = substr($0, ind + 1)
      if (line ~ /^- /) next
      key = line; sub(/:.*/, "", key)
      val = line; sub(/^[^:]*:[[:space:]]*/, "", val)
      while (depth > 0 && ind <= indent[depth]) depth--
      depth++; indent[depth] = ind; keys[depth] = key
      if (depth == n - 1 && val ~ /^\{/) {
        for (i = 1; i < n; i++) if (keys[i] != want[i]) next
        # flow map, e.g. chart: {name: x, version: y}
        m = val; gsub(/^\{[[:space:]]*|[[:space:]]*\}[[:space:]]*(#.*)?$/, "", m)
        c = split(m, kv, /,[[:space:]]*/)
        for (i = 1; i <= c; i++) {
          k = kv[i]; sub(/:.*/, "", k)
          if (k == want[n]) { v = kv[i]; sub(/^[^:]*:[[:space:]]*/, "", v); print v; exit }
        }
        exit
      }
      if (depth != n) next
      for (i = 1; i <= n; i++) if (keys[i] != want[i]) next
      sub(/[[:space:]]+#.*$/, "", val); gsub(/^["\047]|["\047]$/, "", val)
      if (val !~ /^[{[]/) print val
      exit
    }' "$VERSIONS")"
  [ -n "$v" ] || die "no scalar $1 in $VERSIONS"
  printf '%s\n' "$v"
}
