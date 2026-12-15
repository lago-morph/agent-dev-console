#!/usr/bin/env bash
# S3 webhook deliveries to s3-hook (docs/10 §6.2 S3; bead adc-80w.3), from hook-sender, on the
# internal side and through the tunnel, in both signature formats:
#   Standard Webhooks (AC-ENDPOINT-10) and GitHub X-Hub-Signature-256 with the same secret
#   (AC-ENDPOINT-37 a): 202 with a taskId and no result; the run reaches stub-llm with the
#   delivery's marker in its input message; the proxy logs the delivery as forwarded for
#   Endpoint s3-hook;
#   none of the signature headers, the Cookie or a forged identity header reaches the agent's
#   input (AC-ENDPOINT-32, standard-install part).
# The body is text whose first line is a stub-llm script (#script:echo-input), so the run
# answers its own input. A real GitHub delivery: adc-80w.md (the MVP token cannot create
# webhooks; hook-sender's github-* modes stand in).
# shellcheck source=SCRIPTDIR/../lib.sh
. "$SMOKE_LIB"
# shellcheck source=SCRIPTDIR/../console.bash
. "$(dirname "$0")/../console.bash"
# shellcheck source=SCRIPTDIR/fixture.bash
. "$(dirname "$0")/fixture.bash"

login bob
s3_urls
wait_until 120 ext_resolve "$BASE_EXT" || { echo "no public address for $BASE_EXT" >&2; exit 1; }
M="s3h$(smoke_suffix)"
fail=0
FORGED=(-H "Cookie: s=$M-cookie" -H "X-Forwarded-User: $M-forged" -H "X-ADC-Identity: $M-forged")

deliver() { # <what> <caller> <mode> <url>
  local what="$1" caller="$2" mode="$3" url="$4" m="$M-$1" out rec
  out="$("$caller" s3-hook-sec "$mode" "$url" --content-type text/plain \
    --body "$(printf '#script:echo-input\ndelivery %s' "$m")" "${FORGED[@]}")"
  if [ "$(status "$out")" != 202 ] || ! body "$out" | jq -e '(keys == ["taskId"]) and (.taskId | length > 0)' >/dev/null 2>&1; then
    echo "$what: got $(status "$out") $(body "$out" | head -c 300), want 202 {\"taskId\"}" >&2; fail=1; return 0
  fi
  seen() { llm_saw "$m"; }
  wait_until 90 seen || { echo "$what: stub-llm has no request with $m" >&2; fail=1; return 0; }
  rec="$(k -n "$S3_STUBS" exec deploy/a2a-caller -- curl -sS --max-time 10 http://stub-llm.adc-stubs.svc:9090/_requests \
    | jq -r --arg m "$m" '[.requests[] | select((.body // "") | contains($m)) | .body | fromjson? | .messages[]?
        | .content | tostring | select(contains($m))] | last // ""')"
  # The user message holding the delivery: no stripped header name or value in it.
  for leak in "$M-cookie" "$M-forged" webhook-signature webhook-id x-hub-signature-256 "v1," "sha256="; do
    if grep -qiF -- "$leak" <<<"$rec"; then
      echo "$what: the agent's input contains '$leak'" >&2; fail=1
    fi
  done
}

deliver internal-std in_hook valid "$URL_INT_HOOK"
deliver internal-github in_hook github-valid "$URL_INT_HOOK"
deliver external-std ext_hook valid "$URL_EXT_HOOK"
deliver external-github ext_hook github-valid "$URL_EXT_HOOK"

n="$(k -n "$NAMESPACE" logs "$PROXY" --all-pods=true --since=10m \
  | grep -c '"outcome":"forwarded","endpoint":"s3-hook"' || true)"
[ "$n" -ge 4 ] || { echo "proxy log: $n forwarded deliveries for s3-hook in the last 10 minutes, want at least 4" >&2; fail=1; }
exit "$fail"
