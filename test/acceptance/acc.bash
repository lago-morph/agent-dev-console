# shellcheck shell=bash disable=SC2034
# Helpers of the acceptance checks (beads adc-cqp.2, adc-cqp.3). Sourced by a check after
# "$SMOKE_LIB": . "$(dirname "$0")/../acc.bash"
# Brings in the console client of the slice smoke checks (test/smoke/console.bash: mock-oidc
# logins alice, bob, carol, dave; the install must use the S1 overlay test/smoke/s1/values-smoke.yaml).
# shellcheck source=SCRIPTDIR/../smoke/console.bash
. "$ACC_ROOT/test/smoke/console.bash"

S="$(smoke_suffix)"

# acc_helm <extra values file>...: helm upgrade of release adc in $NAMESPACE with the install's
# values ($ACC_VALUES) and the extra files after them; --wait. Prints helm's output on standard
# error; the status is helm's.
acc_helm() {
  local args=() f
  for f in $ACC_VALUES; do args+=(-f "$ACC_ROOT/$f"); done
  for f in "$@"; do args+=(-f "$f"); done
  helm --kube-context "$SMOKE_CONTEXT" upgrade adc "$ACC_ROOT/charts/adc" -n "$NAMESPACE" \
    --wait --timeout 5m "${args[@]}" >&2
}

# mutate <who> <METHOD> <path> <want status> [<body>]: one write from the current head; checks
# the status and, for a success, that exactly one commit naming <who>'s sub was added; for a
# refusal, that no commit was added. (Same as test/smoke/s1/30-objects.sh.)
mutate() {
  local who="$1" method="$2" path="$3" want="$4" body="${5:-}" before refused
  head_commit "$who"; before="$BASE"
  api "$who" "$method" "$path" "$body"
  expect_status "$want" "$who $method $path" || { echo "$API_BODY" >&2; return 1; }
  case "$want" in
    2??) commit_check "$API_COMMIT" "$before" "sub-$who" ;;
    *)
      refused="$API_BODY"
      head_commit "$who"
      API_BODY="$refused"
      [ "$BASE" = "$before" ] || { echo "$who $method $path: refused, but the head moved to $BASE" >&2; return 1; }
      ;;
  esac
}

# canary_value <name>: a canary of docs/08 §2.3 (CANARY-<name>-<32 hex>).
canary_value() { printf 'CANARY-%s-%s' "$1" "$(od -An -tx1 -N16 /dev/urandom | tr -d ' \n')"; }

# del_quiet <who> <plural> <name>: deletes the object if it exists (cleanup; status ignored).
del_quiet() {
  BASE='' api "$1" GET "/api/v1/$2/$3"
  [ "$API_STATUS" = 200 ] || return 0
  head_commit "$1" && api "$1" DELETE "/api/v1/$2/$3"
  [ "$API_STATUS" = 200 ] || echo "cleanup: delete $2/$3 as $1 answered $API_STATUS" >&2
}

# del_model_quiet <who> <name>: deletes a Model if it exists; a Model holding a Credential is in
# use (00 §20.3), so its credential becomes a secretRef first (as test/smoke/cleanup-s3.sh does).
del_model_quiet() {
  BASE='' api "$1" GET "/api/v1/models/$2"
  [ "$API_STATUS" = 200 ] || return 0
  local cur="$API_BODY"
  head_commit "$1" && api "$1" PUT "/api/v1/models/$2" \
    "$(jq -c '{metadata: {name: .metadata.name}, spec: (.spec | del(.credentialRef) | .secretRef = {name: "acc-unused", key: "key"})}' <<<"$cur")"
  del_quiet "$1" models "$2"
}

# del_endpoint_quiet <who> <name>: the same for an Endpoint holding a Credential: it becomes open.
del_endpoint_quiet() {
  BASE='' api "$1" GET "/api/v1/endpoints/$2"
  [ "$API_STATUS" = 200 ] || return 0
  local cur="$API_BODY"
  head_commit "$1" && api "$1" PUT "/api/v1/endpoints/$2" \
    "$(jq -c '{metadata: {name: .metadata.name}, spec: (.spec | del(.credentialRef, .secretRef, .webhook) | .type = "open")}' <<<"$cur")"
  del_quiet "$1" endpoints "$2"
}

# git_spec <plural> <name>: the spec.yaml of the object's ConfigMap at the GitOps HEAD, as JSON.
git_spec() {
  local dir f
  dir="$(gitops_sync)"
  git -C "$dir" checkout --quiet --detach origin/HEAD
  f="$(grep -l -x "    console.adc.dev/name: $2" "$dir/console/$1/"*.yaml 2>/dev/null | sed -n 1p || true)"
  [ -n "$f" ] || { echo "no file for $1/$2 in console/$1/" >&2; return 1; }
  yq -o=json '.data["spec.yaml"]' "$f" | jq -r . | yq -o=json -I0 .
}
