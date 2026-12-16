#!/usr/bin/env bash
# Per-kind defaults from the Helm values (AC-PERM-32; docs/10 §7 item 4; bead adc-cqp.2).
# Install variant K (docs/08 §4.1) by helm upgrade: only the Endpoint and Credential defaults
# change, to adminEdit unset, and the Endpoint create flags to internal and external.
#   Under K: /api/v1/config shows these defaults to bob; bob creates Credential
#   at-tok-userk-<run> with a value and Endpoint at-ep-userk-<run> (bearer-token) on it, one
#   commit each naming sub-bob, both with adminEdit, adminConnect and adminRelate unset and the
#   Endpoint on both sides; bob's creates of a Model, a Connection and a GitRepository get 403
#   adminOnlyKind.
#   After restoring the install's values: bob's Endpoint create gets 403 adminOnlyKind; the two
#   objects keep their flags and bob can still edit the Endpoint.
# The permission checkboxes (greyed for bob, unticked Admin edit for alice) are the UI's: C6
# IT-UI-02 and the owner's manual check of AC-PERM-26.
# Runs helm upgrade twice: hold the MVP cluster lock (test/acceptance/README.md).
# shellcheck source=SCRIPTDIR/../../smoke/lib.sh
. "$SMOKE_LIB"
# shellcheck source=SCRIPTDIR/../acc.bash
. "$(dirname "$0")/../acc.bash"

TOK="at-tok-userk-$S" EP="at-ep-userk-$S"
K="$SMOKE_JARS/values-k.yaml"
cat >"$K" <<'EOF'
defaults:
  credential:
    permissions: {adminEdit: false, adminConnect: false}
  endpoint:
    permissions: {adminEdit: false, adminConnect: false}
    internal: true
    external: true
EOF
restored=0
restore() { [ "$restored" = 1 ] || { acc_helm && restored=1; }; }
cleanup() {
  restore || echo "could not restore the install's values: run helm upgrade by hand" >&2
  login alice 2>/dev/null || return 0
  del_endpoint_quiet alice "$EP"
  del_quiet alice credentials "$TOK"
}
trap 'cleanup; rm -rf "$SMOKE_JARS"' EXIT
fail=0

config_is() { # <who> <jq condition on /api/v1/config>
  BASE='' api "$1" GET /api/v1/config
  [ "$API_STATUS" = 200 ] && jq -e "$2" <<<"$API_BODY" >/dev/null
}
kdef='.kindDefaults.endpoint.permissions == {"adminEdit": false, "adminConnect": false}
  and .kindDefaults.endpoint.adminOnlyCreate == false
  and .kindDefaults.endpoint.other == {"internal": true, "external": true}
  and .kindDefaults.credential.permissions == {"adminEdit": false, "adminConnect": false}
  and .kindDefaults.credential.adminOnlyCreate == false
  and .kindDefaults.model.adminOnlyCreate and .kindDefaults.connection.adminOnlyCreate
  and .kindDefaults.gitrepository.adminOnlyCreate'

echo "helm upgrade: install variant K"
restored=0
acc_helm "$K"
relogin_bob() { login bob 2>/dev/null; }
wait_until 120 relogin_bob
wait_until 120 config_is bob "$kdef" || { echo "AC-PERM-32: /api/v1/config under K: $API_BODY" >&2; exit 1; }

none='{"adminEdit": false, "adminConnect": false}'
mutate bob POST /api/v1/credentials 201 \
  "{\"metadata\":{\"name\":\"$TOK\"},\"spec\":{\"type\":\"bearer-token\",\"permissions\":$none},\"value\":{\"data\":\"$(canary_value userk)\"}}" \
  || fail=1
mutate bob POST /api/v1/endpoints 201 \
  "{\"metadata\":{\"name\":\"$EP\"},\"spec\":{\"type\":\"bearer-token\",\"permissions\":$none,\"credentialRef\":{\"name\":\"$TOK\"}}}" \
  || fail=1
BASE='' api bob GET "/api/v1/endpoints/$EP"
jq -e ".spec.permissions == $none and (.spec.credentialAdminRelate // false) == false
  and .spec.internal == true and .spec.external == true" <<<"$API_BODY" >/dev/null \
  || { echo "AC-PERM-32: Endpoint $EP under K: $API_BODY" >&2; fail=1; }
BASE='' api bob GET "/api/v1/credentials/$TOK"
jq -e ".spec.permissions == $none" <<<"$API_BODY" >/dev/null \
  || { echo "AC-PERM-32: Credential $TOK under K: $API_BODY" >&2; fail=1; }

admin_only() { # <plural> <body>: bob's create gets 403 adminOnlyKind, no commit
  mutate bob POST "/api/v1/$1" 403 "$2" || { fail=1; return 0; }
  jq -e '.code == "forbidden" and any(.violations[]?; .reason == "adminOnlyKind")' <<<"$API_BODY" >/dev/null \
    || { echo "AC-PERM-32: bob creates $1: $API_BODY" >&2; fail=1; }
}
admin_only models "{\"metadata\":{\"name\":\"km-$S\"},\"spec\":{\"provider\":\"anthropic\",\"modelId\":\"claude-haiku-5-5\",\"baseUrl\":\"https://api.anthropic.com\",\"secretRef\":{\"name\":\"k\",\"key\":\"k\"}}}"
admin_only connections "{\"metadata\":{\"name\":\"kc-$S\"},\"spec\":{\"egress\":{\"origins\":[{\"name\":\"o\",\"origin\":\"https://echo-a.test\",\"rules\":[{\"path\":\"/x\",\"methods\":[\"GET\"]}]}]}}}"
admin_only gitrepositories "{\"metadata\":{\"name\":\"kg-$S\"},\"spec\":{\"url\":\"https://github.com/example/repo\",\"auth\":{\"scheme\":\"bearer\",\"secretRef\":{\"name\":\"t\",\"key\":\"token\"}}}}"

echo "helm upgrade: the install's values again"
acc_helm && restored=1
wait_until 120 relogin_bob
# The shipped Credential default is adminEdit and adminConnect (docs/00 §30).
wait_until 120 config_is bob '.kindDefaults.endpoint.adminOnlyCreate and .kindDefaults.credential.adminOnlyCreate
  and .kindDefaults.credential.permissions == {"adminEdit": true, "adminConnect": true}' \
  || { echo "AC-PERM-32: /api/v1/config after the restore: $API_BODY" >&2; exit 1; }
admin_only endpoints "{\"metadata\":{\"name\":\"$EP-2\"},\"spec\":{\"type\":\"open\"}}"
BASE='' api bob GET "/api/v1/endpoints/$EP"
cur="$API_BODY"
jq -e ".spec.permissions == $none" <<<"$cur" >/dev/null || { echo "AC-PERM-32: $EP lost its flags: $cur" >&2; fail=1; }
mutate bob PUT "/api/v1/endpoints/$EP" 200 \
  "$(jq -c '{metadata: {name: .metadata.name}, spec: (.spec | .description = "edited by bob after the restore")}' <<<"$cur")" \
  || { echo "AC-PERM-32: bob cannot edit $EP after the restore" >&2; fail=1; }
exit "$fail"
