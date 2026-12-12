#!/usr/bin/env bash
# Network platform of the MVP cluster (00 §21.4, §21.5; 04 §9.3, §9.5 step 1). Idempotent,
# converges; can run alone. Sections:
#   1. MetalLB (L2), pool adc-mvp = 172.18.250.64/26 of kind's Docker network (bead adc-njl.4);
#   2. cert-manager, ClusterIssuers adc-selfsigned, adc-private-ca, letsencrypt-cloudflare and
#      letsencrypt-cloudflare-staging, and the private CA exported as ConfigMap adc-private-ca
#      into the consumer namespaces that exist (export-ca.sh) (bead adc-njl.4);
#   3. DNS: BIND, CoreDNS forward, external-dns, internal wildcard certificate (bead adc-njl.6,
#      not built yet; added as its own section at the end).
# Ported from deploy/dev-cluster/platform/net (branch claude/spikes). Versions from versions.yaml.
# Needs ~/.secrets/cloudflare (CLOUDFLARE_API_TOKEN with DNS Write on shareplay.com), read only
# in a subshell and piped into Secret cert-manager/cloudflare-api-token. Prints no secret.
NET="$(cd "$(dirname "$0")" && pwd)"
# shellcheck source-path=SCRIPTDIR source=../lib.sh
. "$NET/../lib.sh"

CF_SECRETS_FILE="${HOME}/.secrets/cloudflare"
POOL_CIDR="172.18.250.64/26"   # must match metallb-pool.yaml

# helm from / so that a directory in the caller's cwd named like a chart (metallb, cert-manager)
# is never taken as the chart. Every path given to helm here is absolute.
h() { (cd / && helm --kube-context "$CTX" "$@"); }
# retry CMD...: up to 30 tries 5 s apart (webhooks that are not serving yet); errors shown only
# from the last try.
retry() { local _; for _ in $(seq 1 29); do "$@" 2>/dev/null && return 0; sleep 5; done; "$@"; }
ns() { k create namespace "$1" --dry-run=client -o yaml | k apply -f - >/dev/null; }

# ---------------------------------------------------------------- preflight
[ -r "$CF_SECRETS_FILE" ] || die "$CF_SECRETS_FILE is missing"
# The optional ADC_POD_* / ADC_DNS01_NAMESERVERS settings (section 2), checked before any change.
if [ -z "${ADC_POD_HTTPS_PROXY:-}" ]; then
  [ -z "${ADC_POD_CA_FILE:-}" ] || die "ADC_POD_CA_FILE is set without ADC_POD_HTTPS_PROXY"
  [ -z "${ADC_DNS01_NAMESERVERS:-}" ] || die "ADC_DNS01_NAMESERVERS is set without ADC_POD_HTTPS_PROXY"
else
  # The URL becomes an environment variable of the cert-manager Deployment: no credentials in it.
  case "$ADC_POD_HTTPS_PROXY" in *@*) die "ADC_POD_HTTPS_PROXY must not contain user information (user:password@)";; esac
  [ -z "${ADC_POD_CA_FILE:-}" ] || [ -r "$ADC_POD_CA_FILE" ] || die "ADC_POD_CA_FILE $ADC_POD_CA_FILE is not readable"
fi
subnet="$(docker network inspect kind | jq -r '.[0].IPAM.Config[] | select(.Subnet | contains(":") | not) | .Subnet')"
[ "$subnet" = "172.18.0.0/16" ] || die "kind Docker network is $subnet, metallb-pool.yaml assumes 172.18.0.0/16"
# No container on the kind network may hold an address in the pool (.64-.127 of 172.18.250).
taken="$(docker network inspect kind | jq -r '.[0].Containers[].IPv4Address | split("/")[0]' \
  | awk -F. '$1==172 && $2==18 && $3==250 && $4>=64 && $4<=127' | tr '\n' ' ')"
[ -z "$taken" ] || die "container address(es) $taken on the kind network lie in the MetalLB pool $POOL_CIDR"

# ---------------------------------------------------------------- 1. MetalLB
metallb_version="$(pin metallb.chart.version)"
log "MetalLB chart $metallb_version, pool adc-mvp $POOL_CIDR"
ns metallb-system
k label namespace metallb-system --overwrite pod-security.kubernetes.io/enforce=privileged \
  pod-security.kubernetes.io/audit=privileged pod-security.kubernetes.io/warn=privileged >/dev/null
h upgrade --install metallb metallb --repo "$(pin metallb.chart.repo)" --version "$metallb_version" \
  -n metallb-system -f "$NET/metallb-values.yaml" --wait --timeout 5m >/dev/null
# The webhook may need a few seconds after the rollout before it accepts the pool.
retry k apply -f "$NET/metallb-pool.yaml" >/dev/null

# ---------------------------------------------------------------- 2. cert-manager + issuers
cm_version="$(pin certManager.chart.version)"
log "cert-manager $cm_version"
ns cert-manager
# Optional, for a host whose pods have no direct way out (README "Cloud sandbox"); unset, nothing
# changes. cert-manager then reaches Let's Encrypt and Cloudflare through the proxy:
#   ADC_POD_HTTPS_PROXY    proxy URL the pods can reach
#   ADC_POD_CA_FILE        PEM file of that proxy's CA (a TLS-terminating proxy), added to the
#                          controller's trust as ConfigMap cert-manager/adc-egress-ca
#   ADC_DNS01_NAMESERVERS  replaces the recursive nameservers of cert-manager-values.yaml, e.g. a
#                          DNS-over-HTTPS URL where port 53 is closed
cm_extra=()
if [ -n "${ADC_POD_HTTPS_PROXY:-}" ]; then
  tmp_values="$(mktemp)"; trap 'rm -f "$tmp_values"' EXIT
  {
    echo "extraEnv:"
    echo "  - {name: HTTPS_PROXY, value: \"$ADC_POD_HTTPS_PROXY\"}"
    echo "  - {name: NO_PROXY, value: \"10.96.0.0/12,10.244.0.0/16,.svc,.cluster.local,localhost,127.0.0.1\"}"
    if [ -n "${ADC_POD_CA_FILE:-}" ]; then
      k -n cert-manager create configmap adc-egress-ca --from-file=ca.crt="$ADC_POD_CA_FILE" \
        --dry-run=client -o yaml | k apply -f - >/dev/null
      echo "  - {name: SSL_CERT_DIR, value: \"/etc/ssl/certs:/etc/adc-egress-ca\"}"
      echo "volumes: [{name: adc-egress-ca, configMap: {name: adc-egress-ca}}]"
      echo "volumeMounts: [{name: adc-egress-ca, mountPath: /etc/adc-egress-ca, readOnly: true}]"
    fi
    if [ -n "${ADC_DNS01_NAMESERVERS:-}" ]; then
      echo "extraArgs:"
      echo "  - --dns01-recursive-nameservers-only"
      echo "  - --dns01-recursive-nameservers=$ADC_DNS01_NAMESERVERS"
    fi
  } >"$tmp_values"
  cm_extra=(-f "$tmp_values")
fi
h upgrade --install cert-manager cert-manager --repo "$(pin certManager.chart.repo)" --version "$cm_version" \
  -n cert-manager -f "$NET/cert-manager-values.yaml" ${cm_extra[@]+"${cm_extra[@]}"} --wait --timeout 5m >/dev/null

log "Secret cert-manager/cloudflare-api-token from $CF_SECRETS_FILE"
# shellcheck source=/dev/null
( set -a; . "$CF_SECRETS_FILE"; set +a; printf '%s' "${CLOUDFLARE_API_TOKEN:?not set in $CF_SECRETS_FILE}" ) \
  | k -n cert-manager create secret generic cloudflare-api-token --from-file=api-token=/dev/stdin \
      --dry-run=client -o json \
  | k apply -f - >/dev/null
retry k apply -f "$NET/issuers.yaml" >/dev/null
k wait --for=condition=Ready clusterissuer/adc-selfsigned clusterissuer/adc-private-ca \
  clusterissuer/letsencrypt-cloudflare clusterissuer/letsencrypt-cloudflare-staging --timeout=180s >/dev/null
"$NET/export-ca.sh"

# ---------------------------------------------------------------- 3. DNS (bead adc-njl.6)
# Not built yet: BIND, CoreDNS forward, external-dns x2 and the internal wildcard certificate
# wait for the MVP names (bead adc-njl.1). Add them here as their own section.

log "net: done"
