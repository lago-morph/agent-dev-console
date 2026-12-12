#!/usr/bin/env bash
# Builds (or converges) the whole dev cluster: kind + Calico, Vault, its master secrets and
# unseal, KV v2 at adc/, the Cloudflare tunnel and the owner's OIDC login. Idempotent.
set -euo pipefail
d="$(cd "$(dirname "$0")" && pwd)"
"$d/cluster.sh"
"$d/vault.sh"
"$d/vault-init.sh"
"$d/vault-unseal.sh"
"$d/vault-configure.sh"
"$d/tunnel.sh"
"$d/vault-oidc.sh"
