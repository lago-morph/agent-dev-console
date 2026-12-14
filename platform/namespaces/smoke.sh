#!/usr/bin/env bash
# Smoke test of area namespaces (bead adc-njl.17): the console and runtime namespaces exist as
# charts/adc renders them (labels, keep policy) and carry the ownership metadata that lets the
# adc release adopt them, or are already owned by that release once the chart is installed.
# Creates nothing.
# shellcheck source=lib.sh
. "$(dirname "$0")/../lib.sh"
# shellcheck source=namespaces/settings.sh
. "$PLATFORM_DIR/namespaces/settings.sh"
fails=0
check() { if [ "$2" = "$3" ]; then echo "PASS $1"; else echo "FAIL $1 (got '$2', want '$3')"; fails=$((fails+1)); fi; }

render_namespaces >"$NS_TMP"
check "charts/adc renders two Namespaces ($ADC_VALUES)" "$(grep -c '^kind: Namespace' "$NS_TMP")" 2
for n in $(awk '/^kind: Namespace/{f=1} f && /^  name:/{print $2; f=0}' "$NS_TMP"); do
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
