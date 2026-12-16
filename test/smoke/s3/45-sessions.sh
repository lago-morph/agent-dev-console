#!/usr/bin/env bash
# S3 Worker session viewer against the real kagent (docs/00 §29; FR-242, FR-243; bead
# adc-0ob.7): after a sync call with a fresh marker through s3-bearer (internal side),
#   - bob (user) lists the sessions of s3-w: the list holds sessions with Runtime Agent
#     s3-w-s3-stub, Model s3-stub and Endpoint s3-bearer (the console's reader is accepted by
#     kagent and NetworkPolicy adc-kagent-a2a admits the console);
#   - alice (admin) reads the transcript of the newest s3-bearer session: 200, it holds the
#     marker; its JSONL download: 200, application/jsonl, one JSON object per line;
#   - with s3-w set to adminEdit for the check (restored afterwards): bob's transcript -> 403,
#     alice with X-ADC-Act-As: user -> 403, alice herself -> 200.
# shellcheck source=SCRIPTDIR/../lib.sh
. "$SMOKE_LIB"
# shellcheck source=SCRIPTDIR/../console.bash
. "$(dirname "$0")/../console.bash"
# shellcheck source=SCRIPTDIR/fixture.bash
. "$(dirname "$0")/fixture.bash"

login alice
login bob
s3_urls
M="s3s$(smoke_suffix)"
P="/api/v1/workers/$S3_WORKER/sessions"

# ---- a session of this run ---------------------------------------------------------------------
ready() { answered "$(in_call_tok s3-bearer-tok -t "#script:answer $M" "$URL_INT_BEARER")" "$M"; }
wait_until 180 ready || { echo "$S3_AGENT does not answer $M on $URL_INT_BEARER" >&2; exit 1; }

# ---- FR-242: list as user ----------------------------------------------------------------------
BASE='' api bob GET "$P"
expect_status 200 "GET $P as bob" || { echo "$API_BODY" >&2; exit 1; }
ids="$(jq -r --arg a "$S3_AGENT" --arg m "$S3_MODEL" \
  '.items[] | select(.runtimeAgent == $a and .model == $m and .endpoint == "s3-bearer") | .id' <<<"$API_BODY")"
[ -n "$ids" ] || { echo "bob's list of $P has no session of $S3_AGENT, Model $S3_MODEL, Endpoint s3-bearer: $(cut -c1-600 <<<"$API_BODY")" >&2; exit 1; }
echo "ok   bob lists $(wc -l <<<"$ids") session(s) of $S3_AGENT on s3-bearer (Model $S3_MODEL)"

# ---- FR-243: transcript and JSONL as admin -----------------------------------------------------
# The session of this run: the newest s3-bearer session whose transcript holds the marker.
SID=''
while IFS= read -r id; do
  BASE='' api alice GET "$P/$id"
  expect_status 200 "GET $P/$id as alice" || { echo "$API_BODY" >&2; exit 1; }
  if jq -e --arg m "$M" '[.events[] | .text // empty] | any(contains($m))' <<<"$API_BODY" >/dev/null; then
    SID="$id"; break
  fi
done < <(sed -n 1,5p <<<"$ids")
[ -n "$SID" ] || { echo "no transcript of the 5 newest s3-bearer sessions holds $M" >&2; exit 1; }
[ "$(jq -r '[.runtimeAgent, .model, .endpoint] | join(" ")' <<<"$API_BODY")" = "$S3_AGENT $S3_MODEL s3-bearer" ] \
  || { echo "transcript $SID: want $S3_AGENT $S3_MODEL s3-bearer, got $(jq -c '{runtimeAgent, model, endpoint}' <<<"$API_BODY")" >&2; exit 1; }
echo "ok   alice reads the transcript of session $SID (200, holds $M)"

BASE='' api alice GET "$P/$SID?format=jsonl"
expect_status 200 "GET $P/$SID?format=jsonl as alice" || { echo "$API_BODY" >&2; exit 1; }
ctype="$(tr -d '\r' <"$SMOKE_JARS/.headers" | sed -n 's/^[Cc]ontent-[Tt]ype: *//p' | tail -1)"
[ "$ctype" = application/jsonl ] || { echo "JSONL of $SID: Content-Type '$ctype', want application/jsonl" >&2; exit 1; }
if [ -z "$API_BODY" ] || ! jq -e -s 'length > 0 and all(type == "object")' <<<"$API_BODY" >/dev/null \
  || grep -v '^[[:space:]]*{' <<<"$API_BODY" >/dev/null; then
  echo "JSONL of $SID is not one JSON object per line: $(cut -c1-600 <<<"$API_BODY")" >&2; exit 1
fi
grep -F -- "$M" <<<"$API_BODY" >/dev/null || { echo "JSONL of $SID does not hold $M" >&2; exit 1; }
echo "ok   alice downloads session $SID as JSONL ($(wc -l <<<"$API_BODY") records)"

# ---- adminEdit: user 403, admin acting as user 403 ---------------------------------------------
# flags_put <flags JSON>: alice sets the permission flags of s3-w (E11, both flags).
flags_put() {
  head_commit alice
  api alice PUT "/api/v1/workers/$S3_WORKER/flags" "$1"
  expect_status 200 "set the flags of $S3_WORKER to $1" || { echo "$API_BODY" >&2; return 1; }
}
BASE='' api alice GET "/api/v1/workers/$S3_WORKER"
expect_status 200 "GET /api/v1/workers/$S3_WORKER" || exit 1
was="$(jq -c '{adminEdit: (.flags.adminEdit // false), adminConnect: (.flags.adminConnect // false)}' <<<"$API_BODY")"
# shellcheck disable=SC2064 # the earlier trap is expanded now, on purpose
trap "flags_put '$was' >/dev/null || echo 'could not restore the flags of $S3_WORKER to $was' >&2; $(trap -p EXIT | sed -e "s/^trap -- '//" -e "s/' EXIT\$//")" EXIT
flags_put "$(jq -c '.adminEdit = true' <<<"$was")"

fail=0
BASE='' api bob GET "$P/$SID"
expect_status 403 "transcript of $SID as bob on adminEdit $S3_WORKER" || fail=1
BASE='' api bob GET "$P/$SID?format=jsonl"
expect_status 403 "JSONL of $SID as bob on adminEdit $S3_WORKER" || fail=1
BASE='' API_HEADER='X-ADC-Act-As: user' api alice GET "$P/$SID"
expect_status 403 "transcript of $SID as alice acting as user on adminEdit $S3_WORKER" || fail=1
BASE='' api alice GET "$P/$SID"
expect_status 200 "transcript of $SID as alice on adminEdit $S3_WORKER" || fail=1
BASE='' api bob GET "$P"
expect_status 200 "list $P as bob on adminEdit $S3_WORKER" || fail=1
[ "$fail" = 0 ] || exit 1
echo "ok   adminEdit $S3_WORKER: transcript as bob 403, as alice acting as user 403, as alice 200; list as bob 200"

flags_put "$was"
trap - EXIT
rm -rf "$SMOKE_JARS"
echo "flags of $S3_WORKER restored to $was"
