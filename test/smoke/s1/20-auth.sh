#!/usr/bin/env bash
# S1 login and roles (docs/10 §6.2 S1; docs/08 AC-AUTH-01, AC-AUTH-03, AC-AUTH-04), against the
# test IdP of the smoke install (test/smoke/s1/values-smoke.yaml): without a login every API call
# is 401 and the login redirects to the IdP; alice (group adc-admins) and dave (listed in
# auth.adminSubjects, ConfigMap adc-admins) are admin; bob (no group) and carol (group adc-ops
# only) are user. The helm upgrades of AC-AUTH-03 (admin group changed, subject added later)
# are not run: the smoke does not change the install.
# shellcheck source=SCRIPTDIR/../lib.sh
. "$SMOKE_LIB"
# shellcheck source=SCRIPTDIR/../console.bash
. "$(dirname "$0")/../console.bash"

fail=0
# AC-AUTH-01: anonymous list, get, create and display value are 401 with no object data.
for req in "GET /api/v1/me" "GET /api/v1/workers" "GET /api/v1/prompts/any" \
  "POST /api/v1/prompts" "POST /api/v1/credentials/any/value:display"; do
  # shellcheck disable=SC2086
  BASE=0000000000000000000000000000000000000000 api - $req '{"metadata":{"name":"x"},"spec":{"text":"x"}}'
  if [ "$API_STATUS" != 401 ] || [ "$(jq -r '.code // empty' <<<"$API_BODY")" != unauthenticated ]; then
    echo "anonymous $req: got HTTP $API_STATUS $API_BODY, want 401 unauthenticated" >&2; fail=1
  fi
done
loc="$(curl -sS -o /dev/null -w '%{redirect_url}' "$CONSOLE_URL/auth/login?returnTo=/")"
issuer="$(k -n "$NAMESPACE" get configmap adc-config -o jsonpath='{.data.values\.yaml}' | sed -n 's/^ *issuerURL: *//p' | sed -n 1p | tr -d '"')"
case "$loc" in
  "$issuer"/*) ;;
  *) echo "GET /auth/login: redirect to '$loc', want the IdP $issuer" >&2; fail=1 ;;
esac

# AC-AUTH-03, AC-AUTH-04: roles.
for who in alice:sub-alice:admin dave:sub-dave:admin bob:sub-bob:user carol:sub-carol:user; do
  IFS=: read -r name sub role <<<"$who"
  login "$name"
  api "$name" GET /api/v1/me
  got="$(jq -r '"\(.subject) \(.role)"' <<<"$API_BODY")"
  if [ "$API_STATUS" != 200 ] || [ "$got" != "$sub $role" ]; then
    echo "$name: GET /api/v1/me got HTTP $API_STATUS '$got', want '$sub $role'" >&2; fail=1
  fi
done
exit "$fail"
