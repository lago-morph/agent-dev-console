#!/usr/bin/env bash
# One real GitHub webhook delivery (AC-ENDPOINT-37; docs/10 §7 item 6; bead adc-cqp.3), on the
# S3 fixture (Endpoint s3-hook, Runtime Agent s3-w-s3-stub; run slice 3 first). With the host's
# gh login (ACC_GITHUB_REPO, default lago-morph/adc-gitops-mvp, needs admin:repo_hook on it):
# creates a repository hook to the external URL of s3-w-s3-stub on s3-hook (through Cloudflare
# and the tunnel) with the Endpoint's shared secret (piped from Secret adc-smoke-s3/s3-values,
# never printed or on a command line), waits for GitHub's ping delivery, and deletes the hook.
# Passes if GitHub recorded the delivery with status 202 and a body {"taskId": ...} and the
# proxy logged a forwarded delivery for s3-hook.
# shellcheck source=SCRIPTDIR/../../smoke/lib.sh
. "$SMOKE_LIB"
# shellcheck source=SCRIPTDIR/../acc.bash
. "$(dirname "$0")/../acc.bash"
# shellcheck source=SCRIPTDIR/../../smoke/s3/fixture.bash
. "$ACC_ROOT/test/smoke/s3/fixture.bash"

REPO="${ACC_GITHUB_REPO:-lago-morph/adc-gitops-mvp}"
k -n "$S3_NS" get secret "$S3_VALUES" >/dev/null 2>&1 || { echo "the S3 fixture is missing: run slice 3 first" >&2; exit 1; }
login bob
s3_urls
HOOK=''
trap '[ -z "$HOOK" ] || gh api -X DELETE "repos/$REPO/hooks/$HOOK" >/dev/null || echo "could not delete hook $HOOK of $REPO" >&2; rm -rf "$SMOKE_JARS"' EXIT

since="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
HOOK="$(s3_value s3-hook-sec | jq -Rs --arg url "$URL_EXT_HOOK" \
  '{name: "web", active: true, events: ["push"], config: {url: $url, content_type: "json", insecure_ssl: "0", secret: .}}' \
  | gh api -X POST "repos/$REPO/hooks" --input - --jq .id)"
[ -n "$HOOK" ] || { echo "could not create a hook on $REPO" >&2; exit 1; }
echo "hook $HOOK on $REPO -> $URL_EXT_HOOK"

# The delivery id is a 64-bit integer: taken with gh's own --jq, which keeps it exact.
delivered() {
  id="$(gh api "repos/$REPO/hooks/$HOOK/deliveries" --jq '[.[] | select(.event == "ping")] | first | .id // empty')"
  [ -n "$id" ]
}
wait_until 120 delivered || { echo "GitHub made no ping delivery of hook $HOOK" >&2; exit 1; }
detail="$(gh api "repos/$REPO/hooks/$HOOK/deliveries/$id")"
code="$(jq -r .status_code <<<"$detail")"
payload="$(jq -r '.response.payload // ""' <<<"$detail")"
echo "GitHub delivery $id (ping, $(jq -r .delivered_at <<<"$detail")): status $code, response $(cut -c1-200 <<<"$payload")"
fail=0
[ "$code" = 202 ] || { echo "AC-ENDPOINT-37: GitHub's delivery got $code, want 202" >&2; fail=1; }
jq -e '(keys == ["taskId"]) and (.taskId | length > 0)' <<<"$payload" >/dev/null 2>&1 \
  || { echo "AC-ENDPOINT-37: response body is not {\"taskId\"}" >&2; fail=1; }
n="$(k -n "$NAMESPACE" logs "$PROXY" --all-pods=true --since-time="$since" \
  | grep -c '"outcome":"forwarded","endpoint":"s3-hook"' || true)"
[ "$n" -ge 1 ] || { echo "AC-ENDPOINT-37: the proxy logged no forwarded delivery for s3-hook since $since" >&2; fail=1; }
exit "$fail"
