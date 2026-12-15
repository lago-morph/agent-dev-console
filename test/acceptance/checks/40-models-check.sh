#!/usr/bin/env bash
# The Helm upgrade fails while a model, field or allowed value is in use (AC-MODEL-17, MVP text;
# docs/10 §7 item 4; bead adc-cqp.2). Given Models fable-<run> (claude-fable-5-2) and ttl-<run>
# (claude-haiku-5-5, cacheTTL 1h), synced to the cluster, and no Model with a value for
# promptCaching; install variant M (docs/08 §4.1, Anthropic):
#   (m1) the model list without claude-fable-5-2, (m2) the fields without cacheTTL,
#   (m4) the cacheTTL values without 1h: helm upgrade fails, the hook Job adc-models-check names
#     the Model and what it uses, the console's configuration (ConfigMap adc-config) and the
#     GitOps HEAD are unchanged;
#   (m3) the fields without promptCaching: helm upgrade succeeds and the Model form's catalog
#     (/api/v1/models/providers) no longer offers promptCaching.
# Then the install's values are restored. Runs helm upgrade: hold the MVP cluster lock.
# shellcheck source=SCRIPTDIR/../../smoke/lib.sh
. "$SMOKE_LIB"
# shellcheck source=SCRIPTDIR/../acc.bash
. "$(dirname "$0")/../acc.bash"

login alice
KEY="acc-mkey-$S" FABLE="fable-$S" TTL="ttl-$S"
dirty=0
cleanup() {
  if [ "$dirty" = 1 ]; then acc_helm || echo "could not restore the install's values: run helm upgrade by hand" >&2; fi
  login alice 2>/dev/null || return 0
  for m in "$FABLE" "$TTL"; do del_model_quiet alice "$m"; done
  del_quiet alice credentials "$KEY"
}
trap 'cleanup; rm -rf "$SMOKE_JARS"' EXIT
fail=0

mutate alice POST /api/v1/credentials 201 \
  "{\"metadata\":{\"name\":\"$KEY\"},\"spec\":{\"type\":\"api-key\"},\"value\":{\"data\":\"$(canary_value accmkey)\"}}"
m="\"baseUrl\":\"https://api.anthropic.com\",\"credentialRef\":{\"name\":\"$KEY\"}"
mutate alice POST /api/v1/models 201 \
  "{\"metadata\":{\"name\":\"$FABLE\"},\"spec\":{\"provider\":\"anthropic\",\"modelId\":\"claude-fable-5-2\",$m,\"fields\":{\"maxTokens\":8192}}}"
mutate alice POST /api/v1/models 201 \
  "{\"metadata\":{\"name\":\"$TTL\"},\"spec\":{\"provider\":\"anthropic\",\"modelId\":\"claude-haiku-5-5\",$m,\"fields\":{\"cacheTTL\":\"1h\"}}}"
wait_synced "$API_COMMIT"

BASE='' api alice GET /api/v1/models
users="$(jq -r '[.items[]? // .[]? | select(.spec.fields.promptCaching != null) | .metadata.name] | join(" ")' <<<"$API_BODY")"
[ -z "$users" ] || { echo "AC-MODEL-17 Given: Models with a promptCaching value exist ($users); (m3) cannot succeed" >&2; exit 1; }

# The models value of the current release (all computed values), the base of each variant.
helm --kube-context "$SMOKE_CONTEXT" get values adc -n "$NAMESPACE" --all -o json | jq .models >"$SMOKE_JARS/models.json"
models_json() { cat "$SMOKE_JARS/models.json"; }
variant() { # <name> <jq filter on the models value>: writes the overlay, prints its path
  local f="$SMOKE_JARS/values-$1.yaml"
  models_json | jq "{models: ($2)}" | yq -P . >"$f"
  printf '%s\n' "$f"
}
config_sum() { k -n "$NAMESPACE" get configmap adc-config -o json | jq -S .data | sha256sum | cut -d' ' -f1; }
head_now() { git ls-remote -- "$GITOPS_REPO" HEAD | cut -f1; }

blocked() { # <case> <overlay> <text the Job must print>...
  local what="$1" overlay="$2" sum0 head0 log; shift 2
  sum0="$(config_sum)"; head0="$(head_now)"
  dirty=1
  if acc_helm "$overlay" 2>"$SMOKE_JARS/helm.err"; then
    echo "AC-MODEL-17 $what: helm upgrade succeeded, want a failure" >&2; fail=1; return 0
  fi
  log="$(k -n "$NAMESPACE" logs job/adc-models-check --tail=-1 2>&1 || true)"
  for t in "$@"; do
    grep -F -- "$t" <<<"$log" >/dev/null || { echo "AC-MODEL-17 $what: the models check does not name '$t': $log" >&2; fail=1; }
  done
  [ "$(config_sum)" = "$sum0" ] || { echo "AC-MODEL-17 $what: ConfigMap adc-config changed" >&2; fail=1; }
  [ "$(head_now)" = "$head0" ] || { echo "AC-MODEL-17 $what: the GitOps HEAD moved" >&2; fail=1; }
  echo "AC-MODEL-17 $what: helm upgrade failed; models check: $(tr '\n' ' ' <<<"$log" | cut -c1-300)"
}
blocked "(m1)" "$(variant m1 '.providers.anthropic.models -= ["claude-fable-5-2"]')" "$FABLE" claude-fable-5-2
blocked "(m2)" "$(variant m2 '.providers.anthropic.fields |= map(select(.name != "cacheTTL"))')" "$TTL" cacheTTL
blocked "(m4)" "$(variant m4 '.providers.anthropic.fields |= map(if .name == "cacheTTL" then .values -= ["1h"] | .default = "5m" else . end)')" "$TTL" 1h

dirty=1
if acc_helm "$(variant m3 '.providers.anthropic.fields |= map(select(.name != "promptCaching"))')"; then
  offered() {
    BASE='' api alice GET /api/v1/models/providers
    [ "$API_STATUS" = 200 ] && jq -e '[.[] | select(.name == "anthropic") | .fields[].name] | (index("promptCaching") == null) and (index("cacheTTL") != null)' <<<"$API_BODY" >/dev/null
  }
  relogin() { login alice 2>/dev/null; }
  wait_until 120 relogin
  wait_until 120 offered || { echo "AC-MODEL-17 (m3): the catalog still offers promptCaching: $API_BODY" >&2; fail=1; }
  echo "AC-MODEL-17 (m3): helm upgrade succeeded; promptCaching no longer offered"
else
  echo "AC-MODEL-17 (m3): helm upgrade failed, want success" >&2; fail=1
fi
echo "helm upgrade: the install's values again"
acc_helm && dirty=0
exit "$fail"
