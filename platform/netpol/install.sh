#!/usr/bin/env bash
# Area netpol of the MVP platform (bead adc-njl.12; 04 §7, §9.5 step 1; 06 §6.1): the three
# NetworkPolicies of policies.yaml. kagent's A2A port admits only Gateway adc-ingress (and
# kagent's own runtimes through Substrate's egress gateway), adc-ingress admits only the Inbound
# Auth Proxy, the proxy's external port admits only Gateway adc-edge.
# The console namespace is created if it does not exist yet (the policies must be there before
# the chart's pods are); the private CA ConfigMap is then written into it (net/export-ca.sh).
# Idempotent.
# shellcheck source=lib.sh
. "$(dirname "$0")/../lib.sh"
# shellcheck source=netpol/settings.sh
. "$PLATFORM_DIR/netpol/settings.sh"

k get namespace "$KAGENT_NS" >/dev/null 2>&1 || die "namespace $KAGENT_NS does not exist: run gateway/install.sh first"
if ! k get namespace "$CONSOLE_NS" >/dev/null 2>&1; then
  log "console namespace $CONSOLE_NS created"
  k create namespace "$CONSOLE_NS" >/dev/null
  "$PLATFORM_DIR/net/export-ca.sh" "$CONSOLE_NS"
fi
log "NetworkPolicies: $KAGENT_NS/adc-kagent-a2a, $CONSOLE_NS/adc-ingress-from-proxy, $CONSOLE_NS/adc-inbound-proxy-external-port (adc-edge in $EDGE_NS)"
sed -e "s|@CONSOLE_NS@|${CONSOLE_NS}|g" -e "s|@EDGE_NS@|${EDGE_NS}|g" -e "s|@KAGENT_NS@|${KAGENT_NS}|g" \
  "$NETPOL_DIR/policies.yaml" | k apply -f - >&2
