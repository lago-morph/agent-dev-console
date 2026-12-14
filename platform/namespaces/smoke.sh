#!/usr/bin/env bash
# Smoke test of area namespaces (bead adc-njl.17): the release (console) namespace exists as a
# plain Namespace without Helm ownership (helm install --create-namespace reuses it); the
# chart's runtime Namespace exists as charts/adc renders it (labels, keep policy) and carries the
# ownership metadata that lets the adc release adopt it, or is already owned by that release
# once the chart is installed. Creates nothing.
# shellcheck source=lib.sh
. "$(dirname "$0")/../lib.sh"
# shellcheck source=namespaces/settings.sh
. "$PLATFORM_DIR/namespaces/settings.sh"
fails=0
check() { if [ "$2" = "$3" ]; then echo "PASS $1"; else echo "FAIL $1 (got '$2', want '$3')"; fails=$((fails+1)); fi; }

got="$(k get namespace "$ADC_RELEASE_NS" -o json 2>/dev/null)"
check "release namespace $ADC_RELEASE_NS exists, Active" "$(jq -r '.status.phase // empty' <<<"$got")" Active
check "release namespace $ADC_RELEASE_NS: no Helm ownership metadata" \
  "$(jq -r '[.metadata.labels["app.kubernetes.io/managed-by"], .metadata.annotations["meta.helm.sh/release-name"], .metadata.annotations["meta.helm.sh/release-namespace"]] | map(select(. != null)) | length' <<<"$got")" 0

render_namespaces >"$NS_TMP"
check "charts/adc renders one Namespace ($ADC_VALUES)" "$(grep -c '^kind: Namespace' "$NS_TMP")" 1
for n in $(ns_names "$NS_TMP"); do
  got="$(k get namespace "$n" -o json 2>/dev/null)"
  check "namespace $n exists, Active" "$(jq -r '.status.phase // empty' <<<"$got")" Active
  want_labels="$(k create --dry-run=client -o json -f "$NS_TMP" 2>/dev/null \
    | jq -c --arg n "$n" '(.items // [.])[] | select(.metadata.name==$n) | .metadata.labels')"
  check "namespace $n has the chart's labels" \
    "$(jq -c --argjson w "$want_labels" '.metadata.labels as $l | $w | with_entries(select($l[.key] != .value)) | length' <<<"$got")" 0
  check "namespace $n: helm.sh/resource-policy keep" "$(jq -r '.metadata.annotations["helm.sh/resource-policy"] // empty' <<<"$got")" keep
  check "namespace $n: owned by release $ADC_RELEASE in $ADC_RELEASE_NS (adoptable by helm install)" \
    "$(jq -r '[.metadata.labels["app.kubernetes.io/managed-by"], .metadata.annotations["meta.helm.sh/release-name"], .metadata.annotations["meta.helm.sh/release-namespace"]] | join(" ")' <<<"$got")" \
    "Helm $ADC_RELEASE $ADC_RELEASE_NS"
done
if [ "$fails" -eq 0 ]; then echo "ALL PASS"; else echo "$fails FAILED"; exit 1; fi
