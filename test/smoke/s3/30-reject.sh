#!/usr/bin/env bash
# S3 rejections (docs/10 §6.2 S3; bead adc-80w.1), on the internal and the external side, none of
# which reaches the agent (stub-llm records no request with the call's marker):
#   401 on bearer-token s3-bearer (AC-ENDPOINT-12 a-e): no Authorization, a wrong token, the token
#     of s3-bearer2, the right token in a query parameter or in another header, the right token
#     with scheme Basic;
#   401 on webhook s3-hook (AC-ENDPOINT-11 a-e, AC-ENDPOINT-37 b-c): no signature, a wrong secret,
#     a body changed after signing, the secret of s3-hook2, a valid bearer token instead of a
#     signature; GitHub format with a wrong secret and with a changed body;
#   404, all with the same body apart from the trace id (AC-ENDPOINT-08, AC-ENDPOINT-09 last
#     part): a non-subscribed Runtime Agent on s3-bearer2 and on webhook s3-hook2 (valid
#     credentials), an unknown Runtime Agent on s3-bearer (valid token), an unknown Endpoint, an
#     Endpoint without a Runtime Agent segment.
# Not here: (d) of AC-ENDPOINT-08 (open Endpoint, not subscribed; the fixture has one open
# Endpoint, subscribed) and the log lines of the proxy (the canary check scans its logs).
# shellcheck source=SCRIPTDIR/../lib.sh
. "$SMOKE_LIB"
# shellcheck source=SCRIPTDIR/../console.bash
. "$(dirname "$0")/../console.bash"
# shellcheck source=SCRIPTDIR/fixture.bash
. "$(dirname "$0")/fixture.bash"

login bob
s3_urls
wait_until 120 ext_resolve "$BASE_EXT" || { echo "external hostname of $BASE_EXT has no public address" >&2; exit 1; }
fail=0
M="s3-reject-$(smoke_suffix)"
want401='401 {"type":"https://adc.dev/problems/proxy/unauthenticated","title":"Unauthenticated","status":401,}'
want404='404 {"type":"https://adc.dev/problems/proxy/notFound","title":"Not Found","status":404,}'

# expect <want> <what> <stub output>
expect() {
  local got
  got="$(problem_norm "$3")"
  [ "$got" = "$1" ] || { echo "$2: got $got, want $1" >&2; fail=1; }
}
# RAWTOK <form> <text> <url>, the token on standard input: sends the token as query parameter
# token=, as header X-Api-Key, or as Authorization: Basic <token>. Runs in the a2a-caller pod or
# on this host ($A2A_CALLER: the caller command there).
RAWTOK='T="$(cat)"; c="${A2A_CALLER:-a2a-caller}"
case "$1" in
  query) $c --timeout 60 -t "$2" "$3?token=$T" </dev/null ;;
  header) $c --timeout 60 -H "X-Api-Key: $T" -t "$2" "$3" </dev/null ;;
  basic) $c --timeout 60 -H "Authorization: Basic $T" -t "$2" "$3" </dev/null ;;
esac'
export -f _host_stub
export S3_ROOT

# Wrong values never come from s3-values: a random token, sent through standard input like the
# right one.
rand_tok() { printf 'wrong-%s' "$(head -c12 /dev/urandom | od -An -tx1 | tr -d ' \n')"; }

for side in int ext; do
  if [ "$side" = int ]; then
    call=in_call; call_tok=in_call_tok; hook=in_hook; bearer="$URL_INT_BEARER"; whook="$URL_INT_HOOK"; base="$BASE_INT"
    exec_tok() { k -n "$S3_STUBS" exec -i deploy/a2a-caller -- a2a-caller --timeout 60 --bearer-file /dev/stdin "$@"; }
    rawtok() { k -n "$S3_STUBS" exec -i deploy/a2a-caller -- sh -c "$RAWTOK" rawtok "$@"; }
  else
    call=ext_call; call_tok=ext_call_tok; hook=ext_hook; bearer="$URL_EXT_BEARER"; whook="$URL_EXT_HOOK"; base="$BASE_EXT"
    exec_tok() { local u="${*: -1}"; mapfile -t r < <(_ext_resolve_args "$u"); _host_stub a2a-caller --timeout 60 --bearer-file /dev/stdin "${r[@]}" "$@"; }
    rawtok() { local u="${*: -1}"; mapfile -t r < <(_ext_resolve_args "$u"); A2A_CALLER="_host_stub a2a-caller ${r[*]}" bash -c "$RAWTOK" rawtok "$@"; }
  fi
  t="#script:answer $M-$side"

  # ---- 401 on s3-bearer (AC-ENDPOINT-12 a-e) ----
  expect "$want401" "$side bearer (a) no Authorization" "$($call -t "$t" "$bearer")"
  expect "$want401" "$side bearer (b) wrong token" "$(rand_tok | exec_tok -t "$t" "$bearer")"
  expect "$want401" "$side bearer (c) token of s3-bearer2" "$($call_tok s3-bearer2-tok -t "$t" "$bearer")"
  # (d) and (e): the right token elsewhere (from standard input; see RAWTOK).
  for form in query header basic; do
    expect "$want401" "$side bearer (d/e) right token as $form" "$(s3_value s3-bearer-tok | rawtok "$form" "$t" "$bearer")"
  done

  # ---- 401 on s3-hook (AC-ENDPOINT-11 a-e, AC-ENDPOINT-37 b-c) ----
  body="{\"event\":\"s3.reject\",\"marker\":\"$M-$side-hook\"}"
  for mode in missing-signature wrong-secret tampered-body github-wrong-secret github-tampered-body; do
    expect "$want401" "$side webhook $mode" "$($hook s3-hook-sec "$mode" "$whook" --body "$body")"
  done
  expect "$want401" "$side webhook signed with the secret of s3-hook2" "$($hook s3-hook2-sec valid "$whook" --body "$body")"
  expect "$want401" "$side webhook with the bearer token of s3-bearer" "$($call_tok s3-bearer-tok -t "$t" "$whook")"

  # ---- 404 (AC-ENDPOINT-08, -09) ----
  expect "$want404" "$side not subscribed (s3-bearer2, valid token)" "$($call_tok s3-bearer2-tok -t "$t" "$base/s3-bearer2/$S3_AGENT")"
  expect "$want404" "$side not subscribed (webhook s3-hook2, valid signature)" "$($hook s3-hook2-sec valid "$base/s3-hook2/$S3_AGENT" --body "$body")"
  expect "$want404" "$side unknown Runtime Agent (s3-bearer, valid token)" "$($call_tok s3-bearer-tok -t "$t" "$base/s3-bearer/s3-nothere-$S3_MODEL")"
  expect "$want404" "$side unknown Endpoint" "$($call -t "$t" "$base/s3-unknown/$S3_AGENT")"
  expect "$want404" "$side no Runtime Agent segment" "$($call_tok s3-bearer-tok -t "$t" "$base/s3-bearer")"
done

# No run: stub-llm saw none of the markers.
if llm_saw "$M"; then echo "stub-llm recorded a request with marker $M: a rejected call ran" >&2; fail=1; fi
exit "$fail"
