#!/usr/bin/env bash
# S3 disable and re-enable (docs/10 §6.2 S3; AC-ENDPOINT-07, AC-ENDPOINT-06 per side, AC-INVOKE-13
# "disabled"; bead adc-80w.4), on s3-bearer (subscribed by s3-w):
#   both flags cleared: the Worker page data lists s3-bearer as disabled with no URLs; the
#     Endpoint, its Credential and the subscription still exist; its side routes are gone; a call
#     with the valid token to either former URL gets the same 404 as an unknown Endpoint;
#   internal set again: only the internal route exists, the internal URL is served with the
#     unchanged token, the external one is 404;
#   both set again (also on any failure, by a trap): both URLs are served.
# "Served" means the proxy forwarded the call and kagent answered with an A2A result; the run's
# answer is checked in 40-calls.
# shellcheck source=SCRIPTDIR/../lib.sh
. "$SMOKE_LIB"
# shellcheck source=SCRIPTDIR/../console.bash
. "$(dirname "$0")/../console.bash"
# shellcheck source=SCRIPTDIR/fixture.bash
. "$(dirname "$0")/fixture.bash"

login alice
login bob
s3_urls
wait_until 120 ext_resolve "$BASE_EXT" || { echo "no public address for $BASE_EXT" >&2; exit 1; }
E=s3-bearer
INT="$URL_INT_BEARER" EXT="$URL_EXT_BEARER"
restore() { set_sides "$E" true true >/dev/null || echo "could not restore $E (10-setup restores it on the next run)" >&2; }
trap 'restore; rm -rf "$SMOKE_JARS"' EXIT

unknown_int="$(problem_norm "$(in_call -t x "$BASE_INT/s3-unknown/$S3_AGENT")")"
unknown_ext="$(problem_norm "$(ext_call -t x "$BASE_EXT/s3-unknown/$S3_AGENT")")"
call_int() { in_call_tok s3-bearer-tok -t '#script:answer s3-disable' "$INT"; }
call_ext() { ext_call_tok s3-bearer-tok -t '#script:answer s3-disable' "$EXT"; }
served_int() { served "$(call_int)"; }
served_ext() { served "$(call_ext)"; }
gone_int() { [ "$(problem_norm "$(call_int)")" = "$unknown_int" ]; }
gone_ext() { [ "$(problem_norm "$(call_ext)")" = "$unknown_ext" ]; }
routes() { k -n "$NAMESPACE" get httproute -o name | sed -n "s|^httproute.gateway.networking.k8s.io/\(adc-ep-$E-.*\)|\1|p" | sort | tr '\n' ' '; }

served_int || { echo "before: the internal URL of $E is not served: $(call_int | tail -1)" >&2; exit 1; }

# ---- both flags cleared ----------------------------------------------------------------------
set_sides "$E" false false
s3_urls_disabled() {
  BASE='' api bob GET "/api/v1/workers/$S3_WORKER/endpoints"
  jq -e --arg a "$S3_AGENT" --arg e "$E" \
    '[.runtimeAgents[] | select(.name == $a) | .endpointUrls[] | select(.endpoint == $e)] | length == 1 and (.[0].disabled == true) and (.[0].internal == null) and (.[0].external == null)' \
    <<<"$API_BODY" >/dev/null
}
s3_urls_disabled || { echo "Worker page data for disabled $E: $API_BODY" >&2; exit 1; }
for p in "endpoints/$E" "credentials/s3-bearer-tok"; do
  BASE='' api bob GET "/api/v1/$p"; expect_status 200 "GET /api/v1/$p while $E is disabled"
done
BASE='' api bob GET "/api/v1/workers/$S3_WORKER"
jq -e --arg e "$E" '[.spec.endpointRefs[].name] | index($e) != null' <<<"$API_BODY" >/dev/null \
  || { echo "the subscription of $S3_WORKER to $E is gone" >&2; exit 1; }
[ "$(routes)" = "" ] || { echo "routes of disabled $E: $(routes)" >&2; exit 1; }
wait_until 60 gone_int || { echo "internal URL of disabled $E: got $(problem_norm "$(call_int)"), want $unknown_int" >&2; exit 1; }
wait_until 60 gone_ext || { echo "external URL of disabled $E: got $(problem_norm "$(call_ext)"), want $unknown_ext" >&2; exit 1; }

# ---- internal set again ----------------------------------------------------------------------
set_sides "$E" true false
[ "$(routes)" = "adc-ep-$E-internal " ] || { echo "routes of $E with internal only: $(routes)" >&2; exit 1; }
wait_until 60 served_int || { echo "internal URL after re-enabling: $(call_int | tail -1)" >&2; exit 1; }
gone_ext || { echo "external URL with internal only: got $(problem_norm "$(call_ext)"), want $unknown_ext" >&2; exit 1; }

# ---- both again ------------------------------------------------------------------------------
trap 'rm -rf "$SMOKE_JARS"' EXIT
set_sides "$E" true true
wait_until 60 served_int || { echo "internal URL after restoring both sides: $(call_int | tail -1)" >&2; exit 1; }
wait_until 120 served_ext || { echo "external URL after restoring both sides: $(call_ext | tail -1)" >&2; exit 1; }
