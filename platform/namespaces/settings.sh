# shellcheck shell=bash disable=SC2034
# Settings of area namespaces (bead adc-njl.17). Sourced after ../lib.sh.
#   ADC_RELEASE, ADC_RELEASE_NS: release name and namespace of the later adc chart install
#     `helm install adc charts/adc -n adc-system --create-namespace -f charts/adc/ci/values-mvp.yaml`.
#     The release namespace is the console namespace (<console-ns>, docs/00 §19.6).
#   ADC_VALUES: values file of that install.
REPO_DIR="$(cd "$PLATFORM_DIR/.." && pwd)"
ADC_CHART="$REPO_DIR/charts/adc"
ADC_VALUES="${ADC_VALUES:-$ADC_CHART/ci/values-mvp.yaml}"
ADC_RELEASE="${ADC_RELEASE:-adc}"
ADC_RELEASE_NS="${ADC_RELEASE_NS:-adc-system}"
NS_TMP="$(mktemp)"; trap 'rm -f "$NS_TMP"' EXIT

# Prints the chart's runtime Namespace with the metadata Helm checks before adopting an object
# (label managed-by=Helm, which the chart sets, and the release annotations).
render_namespaces() {
  # helm from / so that no directory of the caller's cwd is taken for a chart.
  (cd / && helm template "$ADC_RELEASE" "$ADC_CHART" -n "$ADC_RELEASE_NS" -f "$ADC_VALUES" \
    --show-only templates/namespaces.yaml 2> >(grep -v 'found symbolic link in path' >&2)) \
    | awk -v rel="$ADC_RELEASE" -v relns="$ADC_RELEASE_NS" '
        { print }
        /^  annotations:$/ { print "    meta.helm.sh/release-name: " rel; print "    meta.helm.sh/release-namespace: " relns }'
}

# Names of the Namespaces in a rendered file.
ns_names() { awk '/^kind: Namespace/{f=1} f && /^  name:/{print $2; f=0}' "$1" | xargs; }
