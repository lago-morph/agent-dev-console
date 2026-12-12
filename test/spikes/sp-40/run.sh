#!/usr/bin/env bash
# SP-40 (adc-qly): which claims do Sign in with Cloudflare and Google OIDC supply, and can either
# supply "the group that grants admin"? Read-only: creates nothing in the cluster or at Cloudflare.
# Prints PASS/FAIL/OBSERVED/PENDING per case. Needs curl, jq; for C3/C4 ~/.secrets/cloudflare and
# the Vault keys file (deploy/dev-cluster); for C6 npm. Prints no secret and no claim value.
set -uo pipefail
cd "$(dirname "$0")"
K="kubectl --context kind-agent-dev-console-dev"
DEV=../../../deploy/dev-cluster
fails=0
pass() { echo "PASS     $*"; }
fail() { echo "FAIL     $*"; fails=$((fails+1)); }
obs()  { echo "OBSERVED $*"; }
pend() { echo "PENDING  $*"; }
tmp="$(mktemp -d)"; trap 'rm -rf "$tmp"' EXIT

# C1 Cloudflare discovery document
curl -fsS https://dash.cloudflare.com/.well-known/openid-configuration -o "$tmp/cf.json" || fail "C1 cloudflare discovery unreachable"
if [ -s "$tmp/cf.json" ]; then
  obs "C1 cloudflare claims_supported=$(jq -c .claims_supported "$tmp/cf.json") scopes_supported=$(jq -c .scopes_supported "$tmp/cf.json") userinfo_endpoint=$(jq -r .userinfo_endpoint "$tmp/cf.json") claims_parameter_supported=$(jq -c .claims_parameter_supported "$tmp/cf.json")"
  jq -e '.issuer == "https://dash.cloudflare.com"' "$tmp/cf.json" >/dev/null && pass "C1 issuer is https://dash.cloudflare.com" || fail "C1 issuer"
  jq -e '[.claims_supported[] | select(test("group|role"; "i"))] | length == 0' "$tmp/cf.json" >/dev/null \
    && pass "C1 cloudflare advertises no group/role claim" || fail "C1 cloudflare advertises a group/role claim"
fi

# C2 Google discovery document
curl -fsS https://accounts.google.com/.well-known/openid-configuration -o "$tmp/g.json" || fail "C2 google discovery unreachable"
if [ -s "$tmp/g.json" ]; then
  obs "C2 google claims_supported=$(jq -c .claims_supported "$tmp/g.json") scopes_supported=$(jq -c .scopes_supported "$tmp/g.json")"
  jq -e '[.claims_supported[] | select(test("group|role"; "i"))] | length == 0' "$tmp/g.json" >/dev/null \
    && pass "C2 google advertises no group/role claim" || fail "C2 google advertises a group/role claim"
fi

# C3 Cloudflare OAuth scope catalogue and the existing OAuth clients (names, scopes; no ids)
if [ -r "${CLOUDFLARE_SECRETS_FILE:-$HOME/.secrets/cloudflare}" ]; then
  # shellcheck source=/dev/null
  . "$DEV/lib.sh" >/dev/null 2>&1; set +e   # lib.sh sets -e
  cf GET /oauth/scopes > "$tmp/scopes.json"
  obs "C3 oauth scopes: $(jq '.result|length' "$tmp/scopes.json") total; identity-related: $(jq -c '[.result[].id | select(test("^(user-details|memberships|access-group|access-users|openid)"))]' "$tmp/scopes.json")"
  cf GET "/accounts/@ACCOUNT@/oauth_clients" \
    | jq -r '.result[] | "OBSERVED C3 oauth client \(.client_name): scopes=\(.scopes|join(",")) response_types=\(.response_types|join(",")) visibility=\(.visibility)"'
  cf GET "/accounts/@ACCOUNT@/iam/user_groups" | jq -r '"OBSERVED C3 account IAM user groups API: success=\(.success) count=\(.result|length)"'
  cf GET "/accounts/@ACCOUNT@/members?per_page=50" \
    | jq -r '"OBSERVED C3 member object keys=\(.result[0]|keys|join(",")); role names in use=\([.result[].roles[]?.name]|unique|join(" | "))"'
else
  pend "C3 no ~/.secrets/cloudflare: Cloudflare API cases skipped"
fi

# C4 Vault OIDC config and role owner (no client id/secret printed)
if declare -F vault_root >/dev/null && [ -s "${VAULT_KEYS_FILE:-$HOME/.secrets/agent-dev-console/vault}" ]; then
  vault_root read -format=json auth/oidc/role/owner \
    | jq -r '.data | "OBSERVED C4 vault role owner: user_claim=\(.user_claim) oidc_scopes=\(.oidc_scopes|join(",")) groups_claim=\(.groups_claim|tostring) claim_mappings=\(.claim_mappings|tostring) verbose_oidc_logging=\(.verbose_oidc_logging)"'
  vault_root read -format=json auth/oidc/role/owner | jq -e '.data.groups_claim == ""' >/dev/null \
    && pass "C4 role owner maps no groups claim" || obs "C4 role owner has a groups_claim set"
  dbg="$($K -n vault logs vault-0 2>/dev/null | grep -c '\[DEBUG\]')"
  obs "C4 vault-0 pod log DEBUG lines: $dbg (0 = server logs at INFO; verbose_oidc_logging lines are DEBUG, so capture them with capture-claims.sh, not kubectl logs)"
else
  pend "C4 Vault keys file or lib.sh missing: Vault cases skipped"
fi

# C5 claims captured at the owner's login (capture-claims.sh)
if [ -s claims-cloudflare.txt ]; then
  obs "C5 captured claim names/shapes (claims-cloudflare.txt):"; sed 's/^/           /' claims-cloudflare.txt
  grep -v '^#' claims-cloudflare.txt | cut -f1 | grep -qiE 'group|role' \
    && obs "C5 a group/role-like claim IS present" || pass "C5 no group/role claim in what Vault received"
else
  pend "C5 no claims-cloudflare.txt yet: run capture-claims.sh, then the owner signs in to Vault"
fi

# C6 scopes and admin rule of @lago-morph/prototype-framework (the version prototype/devconsole pins)
if command -v npm >/dev/null; then
  ver="$(jq -r '.dependencies["@lago-morph/prototype-framework"]' ../../../prototype/devconsole/package.json)"
  (cd "$tmp" && npm pack --silent "@lago-morph/prototype-framework@$ver" >/dev/null 2>&1 && mkdir p && tar xzf ./*.tgz -C p)
  pf="$tmp/p/package/dist/auth-app"
  if [ -r "$pf/params.js" ]; then
    obs "C6 prototype-framework $ver SIGN_IN_SCOPES=$(grep -o 'SIGN_IN_SCOPES = "[^"]*"' "$pf/params.js" | cut -d'"' -f2)"
    obs "C6 admin role names (PAR-413): $(grep -o 'ADMIN_ROLE_NAMES = Object.freeze(\[[^]]*\])' "$pf/params.js" | sed 's/.*(\[//;s/\])//')"
    grep -q 'fetchMemberships' "$pf/sign-in.js" && grep -q 'fetchUserEmail' "$pf/sign-in.js" \
      && pass "C6 framework takes the role from GET /memberships (not from a token claim) and falls back to GET /user for email" \
      || fail "C6 framework sign-in shape changed"
  else
    pend "C6 npm pack failed"
  fi
fi

echo "failures: $fails"
[ "$fails" -eq 0 ]
