#!/usr/bin/env bash
# S1 install (docs/10 §6.2 S1; docs/08 AC-INST-01, AC-INST-06): the release's workloads are
# Ready, among them the Inbound Auth Proxy; the health endpoints answer 200 without a login; the
# UI loads at the external URL; the GitOps repo got the console layout in one init commit;
# ArgoCD reports the console Application Synced.
# Not checked here: the console's metrics in Thanos (no OTLP metrics backend query in the MVP
# smoke) and the internal 404 of the proxy (the internal hostname is published only once an
# Endpoint exists; S3 covers unknown-Endpoint 404s, AC-ENDPOINT-08).
# shellcheck source=SCRIPTDIR/../lib.sh
. "$SMOKE_LIB"
# shellcheck source=SCRIPTDIR/../console.bash
. "$(dirname "$0")/../console.bash"

fail=0
for d in $(k -n "$NAMESPACE" get deploy -o name) "$CONSOLE" "$PROXY"; do
  if ! k -n "$NAMESPACE" rollout status "$d" --timeout=120s >/dev/null; then
    echo "$d is not rolled out and available" >&2; fail=1
  fi
done
proxies="$(k -n "$NAMESPACE" get deploy -l app.kubernetes.io/name=adc-inbound-proxy -o name | wc -l)"
[ "$proxies" -ge 1 ] || { echo "no Inbound Auth Proxy workload in $NAMESPACE" >&2; fail=1; }

# Health endpoints, without credentials, on one pod of each workload (API server pod proxy).
health() { # <workload> <port> <path>
  local pod
  pod="$(k -n "$NAMESPACE" get pods -l "$1" -o jsonpath='{.items[0].metadata.name}')"
  k get --raw "/api/v1/namespaces/$NAMESPACE/pods/$pod:$2/proxy$3" >/dev/null \
    || { echo "GET $3 on $pod:$2 did not answer 200" >&2; return 1; }
}
health app.kubernetes.io/name=adc-console 8081 /healthz || fail=1
health app.kubernetes.io/name=adc-console 8081 /readyz || fail=1
health app.kubernetes.io/name=adc-inbound-proxy 9090 /healthz || fail=1
health app.kubernetes.io/name=adc-inbound-proxy 9090 /readyz || fail=1

# The UI at the external URL (through the tunnel).
api - GET /
if [ "$API_STATUS" != 200 ] || ! grep -qi '<html' <<<"$API_BODY"; then
  echo "GET $CONSOLE_URL/: got HTTP $API_STATUS, want 200 with the UI's HTML" >&2; fail=1
fi

# AC-INST-06: the commit that made the layout adds only the per-kind directories (and the
# console path's README), and it is the console's first commit.
dir="$(gitops_sync)"
path="$(k -n "$ARGO_NS" get application "$ARGO_APP" -o jsonpath='{.spec.source.path}')"
first="$(git -C "$dir" log --reverse --format=%H -- "$path" | sed -n 1p)"
if [ -z "$first" ]; then
  echo "no commit touches $path in the GitOps repo" >&2; fail=1
else
  files="$(git -C "$dir" show --name-only --format= "$first" | sort | tr '\n' ' ')"
  want="$path/README.md "
  for kind in connections credentials endpoints gitrepositories models prompts workers; do
    want+="$path/$kind/.gitkeep "
  done
  if [ "$files" != "$want" ]; then
    echo "first console commit $first: got files '$files', want '$want'" >&2; fail=1
  fi
fi

if ! wait_synced "$(git -C "$dir" rev-parse origin/HEAD)"; then fail=1; fi
exit "$fail"
