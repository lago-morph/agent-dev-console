#!/usr/bin/env bash
# S3 calls through the open and bearer-token Endpoints reach the running agent s3-w-s3-stub
# (docs/10 §6.2 S3; bead adc-80w.2), each with a unique marker that stub-llm must record:
#   internal side, s3-bearer: sync (AC-INVOKE-15), async with GetTask on the same bare URL, a
#     GetTask without the token -> 401, a failing and a cancelled async task (AC-INVOKE-16),
#     sync-streaming with incremental events (AC-INVOKE-17);
#   internal side, s3-open: sync with an arbitrary Authorization header, async + GetTask,
#     streaming (AC-ENDPOINT-13); a path remainder and query after the agent address is served
#     (AC-ENDPOINT-15, standard install);
#   external side (Cloudflare and the tunnel; short calls, Cloudflare ends sync calls at about
#     125 s): sync and streaming on s3-bearer, sync on s3-open (AC-ENDPOINT-12 f).
# Not here: the traces of AC-INVOKE-15 (S4).
# shellcheck source=SCRIPTDIR/../lib.sh
. "$SMOKE_LIB"
# shellcheck source=SCRIPTDIR/../console.bash
. "$(dirname "$0")/../console.bash"
# shellcheck source=SCRIPTDIR/fixture.bash
. "$(dirname "$0")/fixture.bash"

login bob
s3_urls
wait_until 120 ext_resolve "$BASE_EXT" || { echo "no public address for $BASE_EXT" >&2; exit 1; }
M="s3c$(smoke_suffix)"
fail=0
# The agent answers at all (after a change of the fixture its pod may still be starting).
ready() { answered "$(in_call -t '#script:answer s3-ready' "$URL_INT_OPEN")" s3-ready; }
wait_until 180 ready || { echo "$S3_AGENT does not answer on $URL_INT_OPEN" >&2; exit 1; }
bad() { echo "$1: $(tail -1 <<<"$2" | cut -c1-600)" >&2; fail=1; }

# A <caller...> argument list ends with the URL; with_opts <opts...> -- <caller... URL> runs the
# caller with the options in front of the URL (the external callers read the URL last).
with_opts() {
  local o=()
  while [ "$1" != -- ]; do o+=("$1"); shift; done
  shift
  "${@:1:$#-1}" "${o[@]}" "${@: -1}"
}

# sync <what> <marker> <caller... URL>: the call answers <marker> and stub-llm saw it.
sync() {
  local what="$1" m="$2" out; shift 2
  out="$(with_opts -t "#script:answer $m" -- "$@")"
  [ "$(status "$out")" = 200 ] && answered "$out" "$m" || { bad "$what" "$out"; return 0; }
  llm_saw "$m" || bad "$what: stub-llm has no request with $m" ""
}

# stream <what> <n> <ms> <caller... URL>: at least n/2 SSE events spread over at least (n-1)*ms/2
# (not one burst at the end), the last carrying tok<n-1>.
stream() {
  local what="$1" n="$2" ms="$3" out first last cnt; shift 3
  out="$(with_opts -m SendStreamingMessage -t "#script:stream $n $ms" -- "$@")"
  cnt="$(jq -s '[.[] | select(.event == "sse")] | length' <<<"$out")"
  first="$(jq -s '[.[] | select(.event == "sse")] | first | .t_ms // 0' <<<"$out")"
  last="$(jq -s '[.[] | select(.event == "sse")] | last | .t_ms // 0' <<<"$out")"
  if [ "$(status "$out")" != 200 ] || [ "$cnt" -lt $((n / 2)) ] \
    || ! jq -e -n --argjson f "$first" --argjson l "$last" --argjson d $(((n - 1) * ms / 2)) '$l - $f >= $d' >/dev/null \
    || ! jq -s -e --arg t "tok$((n - 1))" '[.[] | select(.event == "sse")] | map(.data // "") | join("") | contains($t)' <<<"$out" >/dev/null; then
    bad "$what: $cnt events from ${first} ms to ${last} ms" "$out"
  fi
}

# async <what> <caller... URL>: returnImmediately gives a Task; GetTask with the same caller on
# the same URL ends completed with the answer.
async() {
  local what="$1" m="$M-async-$1" out id; shift
  out="$(with_opts --return-immediately -t "$(printf '#script:delay 5\n#script:answer %s' "$m")" -- "$@")"
  id="$(task_id "$out")"
  [ "$(status "$out")" = 200 ] && [ -n "$id" ] || { bad "$what: no Task" "$out"; return 0; }
  done_ok() { out="$(with_opts -m GetTask --task-id "$id" -- "$@")"; [ "$(task_state "$out")" = TASK_STATE_COMPLETED ]; }
  wait_until 90 done_ok "$@" && answered "$out" "$m" || bad "$what: GetTask $id state $(task_state "$out")" "$out"
}

TOK=(in_call_tok s3-bearer-tok)
# ---- internal, s3-bearer ----
sync "internal bearer sync" "$M-ib" "${TOK[@]}" "$URL_INT_BEARER"
async internal-bearer "${TOK[@]}" "$URL_INT_BEARER"
out="$(in_call_tok s3-bearer-tok --return-immediately -t "$(printf '#script:delay 2\n#script:answer x')" "$URL_INT_BEARER")"
id="$(task_id "$out")"
[ "$(status "$(in_call -m GetTask --task-id "$id" "$URL_INT_BEARER")")" = 401 ] || bad "GetTask without the token: want 401" ""
out="$(in_call_tok s3-bearer-tok --return-immediately -t '#script:fail' "$URL_INT_BEARER")"; id="$(task_id "$out")"
failed() { [ "$(task_state "$(in_call_tok s3-bearer-tok -m GetTask --task-id "$id" "$URL_INT_BEARER")")" = TASK_STATE_FAILED ]; }
wait_until 60 failed || bad "#script:fail task $id did not end failed" ""
out="$(in_call_tok s3-bearer-tok --return-immediately -t '#script:delay 60' "$URL_INT_BEARER")"; id="$(task_id "$out")"
out="$(in_call_tok s3-bearer-tok -m CancelTask --task-id "$id" "$URL_INT_BEARER")"
canceled() { [ "$(task_state "$(in_call_tok s3-bearer-tok -m GetTask --task-id "$id" "$URL_INT_BEARER")")" = TASK_STATE_CANCELED ]; }
wait_until 30 canceled || bad "cancelled task $id: CancelTask answered $(status "$out")" "$out"
stream "internal bearer streaming" 10 500 "${TOK[@]}" "$URL_INT_BEARER"

# ---- internal, s3-open ----
sync "internal open sync with an arbitrary Authorization" "$M-io" in_call -H 'Authorization: Bearer not-a-credential' "$URL_INT_OPEN"
async internal-open in_call "$URL_INT_OPEN"
stream "internal open streaming" 5 300 in_call "$URL_INT_OPEN"
sync "internal open with path remainder and query" "$M-rest" in_call "$URL_INT_OPEN/x/y?a=1"

# ---- external ----
sync "external bearer sync" "$M-xb" ext_call_tok s3-bearer-tok "$URL_EXT_BEARER"
stream "external bearer streaming" 5 300 ext_call_tok s3-bearer-tok "$URL_EXT_BEARER"
sync "external open sync" "$M-xo" ext_call "$URL_EXT_OPEN"
exit "$fail"
