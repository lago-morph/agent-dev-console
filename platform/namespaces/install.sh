#!/usr/bin/env bash
# Area namespaces of the MVP platform (bead adc-njl.17; owner decision 2026-12-14, review B7).
# The adc chart is installed with
#   helm install adc charts/adc -n adc-system --create-namespace -f charts/adc/ci/values-mvp.yaml
# so the console namespace adc-system is the release namespace (made by --create-namespace,
# which accepts one that exists) and the chart templates only the runtime Namespace adc-runtime
# (charts/adc/templates/namespaces.yaml). The platform puts objects into both before the chart
# is installed (the internal wildcard certificate, the private CA ConfigMaps, kagent's Roles and
# WorkerPool, the NetworkPolicies), so this area runs first:
#   * ADC_RELEASE_NS (adc-system): a plain Namespace. Helm ownership metadata left by the
#     earlier version of this area (release adc in default) is removed.
#   * the chart's runtime Namespace, rendered from the chart with the MVP values and applied
#     with Helm's ownership metadata for release ADC_RELEASE in ADC_RELEASE_NS, so the later
#     helm install adopts it instead of failing with "exists and cannot be imported".
# Idempotent.
# shellcheck source=lib.sh
. "$(dirname "$0")/../lib.sh"
# shellcheck source=namespaces/settings.sh
. "$PLATFORM_DIR/namespaces/settings.sh"

render_namespaces >"$NS_TMP"
[ "$(grep -c '^kind: Namespace' "$NS_TMP")" = 1 ] || die "charts/adc did not render one Namespace"
runtime_ns="$(ns_names "$NS_TMP")"
[ "$runtime_ns" != "$ADC_RELEASE_NS" ] || die "runtime namespace equals the release namespace $ADC_RELEASE_NS"

log "release namespace $ADC_RELEASE_NS (plain; helm install --create-namespace reuses it)"
if ! k get namespace "$ADC_RELEASE_NS" >/dev/null 2>&1; then
  k create namespace "$ADC_RELEASE_NS" >&2
else
  k label namespace "$ADC_RELEASE_NS" app.kubernetes.io/managed-by- app.kubernetes.io/part-of- helm.sh/chart- >/dev/null
  k annotate namespace "$ADC_RELEASE_NS" meta.helm.sh/release-name- meta.helm.sh/release-namespace- \
    helm.sh/resource-policy- kubectl.kubernetes.io/last-applied-configuration- >/dev/null
fi

log "runtime namespace from charts/adc ($ADC_VALUES): $runtime_ns; Helm owner: release $ADC_RELEASE in $ADC_RELEASE_NS"
k apply -f "$NS_TMP" >&2
