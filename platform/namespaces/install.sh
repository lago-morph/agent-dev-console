#!/usr/bin/env bash
# Area namespaces of the MVP platform (bead adc-njl.17; owner decision 2026-12-14, review B7):
# the console and runtime namespaces (adc-system, adc-runtime) belong to the adc Helm chart
# (charts/adc/templates/namespaces.yaml), not to the platform. The platform puts objects into
# them before the chart is installed (the internal wildcard certificate, the private CA
# ConfigMaps, kagent's Roles and WorkerPool, the NetworkPolicies), so this area runs first: it
# renders the two Namespaces from the chart itself with the MVP values and applies them with
# Helm's ownership metadata for release ADC_RELEASE in ADC_RELEASE_NS. The later
# `helm install adc charts/adc -n default -f charts/adc/ci/values-mvp.yaml` adopts them instead
# of failing with "exists and cannot be imported". Idempotent; also adopts namespaces made by
# the platform before this bead.
# shellcheck source=lib.sh
. "$(dirname "$0")/../lib.sh"
# shellcheck source=namespaces/settings.sh
. "$PLATFORM_DIR/namespaces/settings.sh"

render_namespaces >"$NS_TMP"
[ "$(grep -c '^kind: Namespace' "$NS_TMP")" = 2 ] || die "charts/adc did not render two Namespaces"
names="$(awk '/^kind: Namespace/{f=1} f && /^  name:/{print $2; f=0}' "$NS_TMP" | xargs)"
log "namespaces from charts/adc ($ADC_VALUES): $names; Helm owner: release $ADC_RELEASE in $ADC_RELEASE_NS"
k apply -f "$NS_TMP" >&2
