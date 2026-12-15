#!/usr/bin/env bash
# S3 calls while the console is down (docs/10 §6.2 S3; AC-ENDPOINT-25; bead adc-80w.4): with the
# console Deployment scaled to zero (the proxy untouched) the proxy answers a valid webhook
# delivery 202, a wrongly signed one 401, a bearer-token call 200 and an open call 200; the same
# signed delivery to the console's own URL is not an agent call (no answer or an error while the
# console is down, 404 after it is back). The console is scaled back by a trap.
# Not here: the console's logs and traces (the scaled-down console has none; its new pod starts
# after the calls).
# shellcheck source=SCRIPTDIR/../lib.sh
. "$SMOKE_LIB"
# shellcheck source=SCRIPTDIR/../console.bash
. "$(dirname "$0")/../console.bash"
# shellcheck source=SCRIPTDIR/fixture.bash
. "$(dirname "$0")/fixture.bash"

login bob
s3_urls
wait_until 120 ext_resolve "$BASE_EXT" || { echo "no public address for $BASE_EXT" >&2; exit 1; }
DEPLOY="${CONSOLE#*/}"
replicas="$(k -n "$NAMESPACE" get deploy "$DEPLOY" -o jsonpath='{.spec.replicas}')"
up() {
  k -n "$NAMESPACE" scale deploy "$DEPLOY" --replicas="$replicas" >/dev/null
  k -n "$NAMESPACE" rollout status deploy "$DEPLOY" --timeout=180s >/dev/null
}
trap 'up; rm -rf "$SMOKE_JARS"' EXIT
CONSOLE_HOOK="$CONSOLE_URL/s3-hook/$S3_AGENT"

k -n "$NAMESPACE" scale deploy "$DEPLOY" --replicas=0 >/dev/null
no_pods() { [ -z "$(k -n "$NAMESPACE" get pods -l app.kubernetes.io/name=adc-console -o name)" ]; }
wait_until 120 no_pods || { echo "console pods still running" >&2; exit 1; }

fail=0
check() { # <want status> <what> <stub output>
  local got; got="$(status "$3")"
  if [ "$got" != "$1" ] || { [ "$1" != 401 ] && ! served "$3"; }; then
    echo "console down, $2: got $got $(body "$3" | head -c 300), want $1" >&2; fail=1
  fi
}
check 202 "valid webhook delivery" "$(in_hook s3-hook-sec valid "$URL_INT_HOOK")"
check 401 "wrongly signed delivery" "$(in_hook s3-hook-sec wrong-secret "$URL_INT_HOOK")"
check 200 "bearer-token call" "$(in_call_tok s3-bearer-tok -t '#script:answer s3-down' "$URL_INT_BEARER")"
check 200 "open call" "$(in_call -t '#script:answer s3-down' "$URL_INT_OPEN")"
check 202 "valid webhook delivery, external" "$(ext_hook s3-hook-sec valid "$URL_EXT_HOOK")"
down="$(curl -sS -o /dev/null -w '%{http_code}' --max-time 20 -X POST "$CONSOLE_HOOK" || true)"
case "$down" in 2??) echo "console URL $CONSOLE_HOOK answered $down while the console is down" >&2; fail=1 ;; esac

up
console_404() { [ "$(curl -sS -o /dev/null -w '%{http_code}' --max-time 20 -X POST "$CONSOLE_HOOK")" = 404 ]; }
wait_until 60 console_404 || { echo "console URL $CONSOLE_HOOK after restore: want 404" >&2; fail=1; }
exit "$fail"
