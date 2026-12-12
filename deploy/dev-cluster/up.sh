#!/usr/bin/env bash
# Builds (or converges) the whole dev cluster: kind + Calico, Vault, its master secrets and
# unseal, KV v2 at adc/, the Cloudflare tunnel and the owner's OIDC login, then the spike
# environment (platform/*: net, gateway, eso, otel, stubs). Idempotent.
# SKIP_PLATFORM=1 stops after the Vault/tunnel part.
set -euo pipefail
d="$(cd "$(dirname "$0")" && pwd)"
"$d/cluster.sh"
"$d/vault.sh"
"$d/vault-init.sh"
"$d/vault-unseal.sh"
"$d/vault-configure.sh"
"$d/tunnel.sh"
"$d/vault-oidc.sh"
[ "${SKIP_PLATFORM:-0}" = 1 ] && exit 0
p="$d/platform"
# net first without external-dns (MetalLB, BIND, CoreDNS forward, cert-manager, ClusterIssuers),
# then gateway (Gateway API CRDs, agentgateway, kagent; its https step needs the ClusterIssuers),
# then net again to install both external-dns instances now that the CRDs exist.
WAIT_GATEWAY_API_CRDS=0 "$p/net/install.sh"
"$p/gateway/install.sh"
"$p/net/install.sh"
"$p/eso/install.sh"
"$p/eso/put-anthropic-key.sh"
"$p/otel/install.sh"
"$p/stubs/install.sh"
"$p/net/export-ca.sh" agentgateway-system adc-system adc-stubs adc-runtime
