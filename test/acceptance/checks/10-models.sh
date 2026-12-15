#!/usr/bin/env bash
# Models through the API (docs/10 §7 item 4; bead adc-cqp.2):
#   AC-MODEL-01: alice creates Model fable-<run> (Anthropic claude-fable-5-2, API endpoint, a
#     Credential, maxTokens 8192, Admin connect): one commit naming her; the ConfigMap holds the
#     provider, model id, API endpoint, credential reference, maxTokens and the flags only; bob
#     sees it in the Model list with Admin connect set (the greyed picker is the UI's, C6).
#   AC-MODEL-02 (API part, MVP clauses): every invalid Model is rejected with a field-specific
#     error (fieldErrors with a path, or 409 for the taken name) and no commit; claude-haiku-5-5
#     with cacheTTL 1h, an API endpoint and a Credential is accepted.
#   AC-MODEL-14 (manifest part): no ConfigMap of a Model and no generated ModelConfig carries a
#     key for an empty field (null, empty string); the generated ModelConfig sets no
#     provider-specific field but those set on the Model. The request part is 60-calls.
# Objects get the suffix of the run and are deleted at the end.
# shellcheck source=SCRIPTDIR/../../smoke/lib.sh
. "$SMOKE_LIB"
# shellcheck source=SCRIPTDIR/../acc.bash
. "$(dirname "$0")/../acc.bash"

login alice
login bob
KEY="acc-key-$S" FABLE="fable-$S" TTL="ttl-$S"
cleanup() {
  for m in "$FABLE" "$TTL"; do del_model_quiet alice "$m"; done
  del_quiet alice credentials "$KEY"
}
trap 'cleanup; rm -rf "$SMOKE_JARS"' EXIT
fail=0

mutate alice POST /api/v1/credentials 201 \
  "{\"metadata\":{\"name\":\"$KEY\"},\"spec\":{\"type\":\"api-key\"},\"value\":{\"data\":\"$(canary_value acckey)\"}}"

# ---- AC-MODEL-01 ----------------------------------------------------------------------------
mutate alice POST /api/v1/models 201 \
  "{\"metadata\":{\"name\":\"$FABLE\"},\"spec\":{\"permissions\":{\"adminEdit\":true,\"adminConnect\":true},\"provider\":\"anthropic\",\"modelId\":\"claude-fable-5-2\",\"baseUrl\":\"https://api.anthropic.com\",\"credentialRef\":{\"name\":\"$KEY\"},\"fields\":{\"maxTokens\":8192}}}"
spec="$(git_spec models "$FABLE")"
keys="$(jq -c 'keys' <<<"$spec")"
want='["baseUrl","credentialRef","fields","modelId","permissions","provider"]'
[ "$keys" = "$want" ] || { echo "AC-MODEL-01: ConfigMap spec keys $keys, want $want" >&2; fail=1; }
jq -e '.provider == "anthropic" and .modelId == "claude-fable-5-2" and .baseUrl == "https://api.anthropic.com"
  and (.credentialRef | has("id")) and .fields == {"maxTokens": 8192}
  and .permissions == {"adminEdit": true, "adminConnect": true}' <<<"$spec" >/dev/null \
  || { echo "AC-MODEL-01: ConfigMap spec $spec" >&2; fail=1; }
BASE='' api bob GET /api/v1/models
expect_status 200 "bob lists Models"
jq -e --arg n "$FABLE" '[.items[]? // .[]? | select(.metadata.name == $n) | .spec.permissions.adminConnect] == [true]' \
  <<<"$API_BODY" >/dev/null || { echo "AC-MODEL-01: bob's Model list has no $FABLE with Admin connect: $(cut -c1-400 <<<"$API_BODY")" >&2; fail=1; }

# ---- AC-MODEL-02 ----------------------------------------------------------------------------
# reject <what> <name> <spec JSON>: alice's create is refused field-specifically, without a commit.
reject() {
  local what="$1" name="$2" spec="$3"
  mutate alice POST /api/v1/models "$4" "{\"metadata\":{\"name\":\"$name\"},\"spec\":$spec}" \
    || { echo "AC-MODEL-02 $what: not refused as wanted" >&2; fail=1; return 0; }
  case "$4" in
    409) jq -e '.code == "alreadyExists"' <<<"$API_BODY" >/dev/null \
      || { echo "AC-MODEL-02 $what: $API_BODY" >&2; fail=1; } ;;
    *) jq -e '(.fieldErrors | length) > 0 and all(.fieldErrors[]; (.path // "") != "")' <<<"$API_BODY" >/dev/null \
      || { echo "AC-MODEL-02 $what: no field-specific error: $API_BODY" >&2; fail=1; } ;;
  esac
}
ok="\"provider\":\"anthropic\",\"modelId\":\"claude-haiku-5-5\""
url='"baseUrl":"https://api.anthropic.com"'
cred="\"credentialRef\":{\"name\":\"$KEY\"}"
# want status: what the console's API answers for each case (schema rules 400, model rules 422).
reject "invalid name" Bad_Name "{$ok,$url,$cred}" 422
reject "taken name" "$FABLE" "{$ok,$url,$cred}" 409
reject "no API endpoint" "m1-$S" "{$ok,$cred}" 422
reject "invalid API endpoint" "m2-$S" "{$ok,\"baseUrl\":\"https://\",$cred}" 422
reject "http API endpoint" "m3-$S" "{$ok,\"baseUrl\":\"http://api.anthropic.com\",$cred}" 422
reject "no credential" "m4-$S" "{$ok,$url}" 422
reject "unknown credential" "m5-$S" "{$ok,$url,\"credentialRef\":{\"name\":\"none-$S\"}}" 422
reject "model id not in the list" "m6-$S" "{\"provider\":\"anthropic\",\"modelId\":\"claude-unknown\",$url,$cred}" 422
reject "provider openai" "m7-$S" "{\"provider\":\"openai\",\"modelId\":\"stub-o1\",$url,$cred}" 422
reject "provider bedrock" "m8-$S" "{\"provider\":\"bedrock\",\"modelId\":\"stub-b1\",$url,$cred}" 422
reject "field not defined" "m9-$S" "{$ok,$url,$cred,\"fields\":{\"reasoningEffort\":\"low\"}}" 422
reject "value not allowed" "m10-$S" "{$ok,$url,$cred,\"fields\":{\"cacheTTL\":\"2h\"}}" 422
reject "wrong type" "m11-$S" "{$ok,$url,$cred,\"fields\":{\"maxTokens\":1.5}}" 422
mutate alice POST /api/v1/models 201 "{\"metadata\":{\"name\":\"$TTL\"},\"spec\":{$ok,$url,$cred,\"fields\":{\"cacheTTL\":\"1h\"}}}" \
  || { echo "AC-MODEL-02: the valid Model with cacheTTL 1h was not accepted" >&2; fail=1; }

# ---- AC-MODEL-14 (manifests) ----------------------------------------------------------------
dir="$(gitops_sync)"
git -C "$dir" checkout --quiet --detach origin/HEAD
empty='[paths(. == null or . == "" or . == {} or . == [])] | map(map(tostring) | join("."))'
for f in "$dir"/console/models/*.yaml; do
  name="$(yq '.metadata.labels["console.adc.dev/name"]' "$f")"
  s="$(yq '.data["spec.yaml"]' "$f" | yq -o=json -I0 .)"
  e="$(jq -c "$empty" <<<"$s")"
  [ "$e" = '[]' ] || { echo "AC-MODEL-14: Model $name stores empty keys $e" >&2; fail=1; }
  mc="$dir/console/generated/adc-runtime/modelconfig/adc-model-$name.yaml"
  [ -f "$mc" ] || continue
  m="$(yq -o=json -I0 . "$mc")"
  e="$(jq -c ".spec | $empty" <<<"$m")"
  [ "$e" = '[]' ] || { echo "AC-MODEL-14: ModelConfig adc-model-$name has empty keys $e" >&2; fail=1; }
  # Provider-specific keys of the ModelConfig: baseUrl plus one per field set on the Model.
  got="$(jq -c '.spec.anthropic // {} | keys - ["baseUrl"] | sort' <<<"$m")"
  want="$(jq -c '.fields // {} | keys | sort' <<<"$s")"
  [ "$got" = "$want" ] || { echo "AC-MODEL-14: ModelConfig adc-model-$name sets $got, the Model sets $want" >&2; fail=1; }
done
exit "$fail"
