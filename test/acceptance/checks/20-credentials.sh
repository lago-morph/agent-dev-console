#!/usr/bin/env bash
# Credentials through the API (docs/10 §7 item 4; bead adc-cqp.2):
#   AC-CRED-22 (API part): creates of an Endpoint and of a Model carrying an inline Credential (a
#     nested Credential object, a value member, generate: true) instead of a reference are
#     rejected, no commit, no Credential created. The AC says 400; the console's API answers
#     every validation error with 422 code validation (docs/04 §4.3, api/openapi.yaml), so 422
#     with a field error is accepted too (docs/owner-review/2026-12-14-orch/adc-cqp.md item 1). The two choices of each credential
#     field in the forms are the UI's (C6, IT-UI-30).
#   AC-CRED-21 (API part): two Credentials (webhook-shared-secret, bearer-token) whose values are
#     in the format of the form's Generate button (whsec_ + base64 of 32 random bytes; the button
#     itself runs in the browser, C6 IT-UI-10/-31): one commit each, the displayed values equal
#     the saved ones and differ. Values are compared by hash, never printed; the canary check
#     scans git afterwards.
# shellcheck source=SCRIPTDIR/../../smoke/lib.sh
. "$SMOKE_LIB"
# shellcheck source=SCRIPTDIR/../acc.bash
. "$(dirname "$0")/../acc.bash"

login alice
HOOK="at-gen-hook-$S" TOK="at-gen-tok-$S" KEY="acc-ikey-$S"
cleanup() { for c in "$HOOK" "$TOK" "$KEY"; do del_quiet alice credentials "$c"; done; }
trap 'cleanup; rm -rf "$SMOKE_JARS"' EXIT
fail=0
h256() { sha256sum | cut -d' ' -f1; }

mutate alice POST /api/v1/credentials 201 \
  "{\"metadata\":{\"name\":\"$KEY\"},\"spec\":{\"type\":\"api-key\"},\"value\":{\"data\":\"$(canary_value accikey)\"}}"
BASE='' api alice GET /api/v1/credentials
expect_status 200 "list Credentials"
n0="$(jq '[.items[]? // .[]?] | length' <<<"$API_BODY")"

# ---- AC-CRED-22 -----------------------------------------------------------------------------
inline() { # <what> <plural> <body>
  head_commit alice; local before="$BASE"
  api alice POST "/api/v1/$2" "$3"
  case "$API_STATUS" in
    400) ;;
    422) jq -e '.code == "validation" and (.fieldErrors | length) > 0' <<<"$API_BODY" >/dev/null \
      || { echo "AC-CRED-22 $1: 422 without a field error: $API_BODY" >&2; fail=1; } ;;
    *) echo "AC-CRED-22 $1: got HTTP $API_STATUS, want 400 or 422: $API_BODY" >&2; fail=1 ;;
  esac
  head_commit alice
  [ "$BASE" = "$before" ] || { echo "AC-CRED-22 $1: refused, but the head moved" >&2; fail=1; }
}
v="$(canary_value acciv)"
inline "Endpoint, nested Credential" endpoints \
  "{\"metadata\":{\"name\":\"ie1-$S\"},\"spec\":{\"type\":\"bearer-token\",\"credential\":{\"metadata\":{\"name\":\"ic1-$S\"},\"spec\":{\"type\":\"bearer-token\"},\"value\":{\"data\":\"$v\"}}}}"
inline "Endpoint, value member" endpoints \
  "{\"metadata\":{\"name\":\"ie2-$S\"},\"spec\":{\"type\":\"bearer-token\",\"credentialRef\":{\"name\":\"ic2-$S\",\"value\":\"$v\"}}}"
inline "Endpoint, generate" endpoints \
  "{\"metadata\":{\"name\":\"ie3-$S\"},\"spec\":{\"type\":\"webhook\",\"credentialRef\":{\"name\":\"ic3-$S\",\"generate\":true}}}"
m="\"provider\":\"anthropic\",\"modelId\":\"claude-haiku-5-5\",\"baseUrl\":\"https://api.anthropic.com\""
inline "Model, nested Credential" models \
  "{\"metadata\":{\"name\":\"im1-$S\"},\"spec\":{$m,\"credential\":{\"metadata\":{\"name\":\"ic4-$S\"},\"spec\":{\"type\":\"api-key\"},\"value\":{\"data\":\"$v\"}}}}"
inline "Model, value member" models \
  "{\"metadata\":{\"name\":\"im2-$S\"},\"spec\":{$m,\"credentialRef\":{\"name\":\"ic5-$S\",\"value\":\"$v\"}}}"
inline "Model, generate" models \
  "{\"metadata\":{\"name\":\"im3-$S\"},\"spec\":{$m,\"credentialRef\":{\"name\":\"ic6-$S\",\"generate\":true}}}"
BASE='' api alice GET /api/v1/credentials
n1="$(jq '[.items[]? // .[]?] | length' <<<"$API_BODY")"
[ "$n0" = "$n1" ] || { echo "AC-CRED-22: $n0 Credentials before the inline creates, $n1 after" >&2; fail=1; }

# ---- AC-CRED-21 -----------------------------------------------------------------------------
gen() { printf 'whsec_%s' "$(head -c32 /dev/urandom | base64 -w0)"; }
V1="$(gen)" V2="$(gen)"
[ "$V1" != "$V2" ] || { echo "AC-CRED-21: two generated values are equal" >&2; fail=1; }
mutate alice POST /api/v1/credentials 201 \
  "{\"metadata\":{\"name\":\"$HOOK\"},\"spec\":{\"type\":\"webhook-shared-secret\"},\"value\":{\"data\":\"$V1\"}}"
mutate alice POST /api/v1/credentials 201 \
  "{\"metadata\":{\"name\":\"$TOK\"},\"spec\":{\"type\":\"bearer-token\"},\"value\":{\"data\":\"$V2\"}}"
shown() { # <credential> <value>: the displayed value equals <value>
  BASE='' api alice POST "/api/v1/credentials/$1/value:display"
  [ "$API_STATUS" = 200 ] && [ "$(jq -j .value <<<"$API_BODY" | h256)" = "$(printf %s "$2" | h256)" ]
}
wait_until 120 shown "$HOOK" "$V1" || { echo "AC-CRED-21: $HOOK does not display the saved value" >&2; fail=1; }
wait_until 120 shown "$TOK" "$V2" || { echo "AC-CRED-21: $TOK does not display the saved value" >&2; fail=1; }
API_BODY=''
exit "$fail"
