#!/usr/bin/env bash
# Network platform of the MVP cluster (00 §21.4, §21.5; 04 §9.3, §9.5 step 1). Idempotent,
# converges; can run alone. Sections:
#   1. MetalLB (L2), pool adc-mvp = 172.18.250.64/26 of kind's Docker network (bead adc-njl.4);
#   2. cert-manager, ClusterIssuers adc-selfsigned, adc-private-ca, letsencrypt-cloudflare and
#      letsencrypt-cloudflare-staging, and the private CA exported as ConfigMap adc-private-ca
#      into the consumer namespaces that exist (export-ca.sh) (bead adc-njl.4);
#   3. DNS (bead adc-njl.6; 00 §21.3, §21.4, §21.5): BIND9 authoritative for the internal zone
#      mvp.int.shareplay.com (namespace bind, Service 10.96.0.53; TSIG key generated here into
#      Secret bind/bind-tsig, never printed); CoreDNS forward of that zone to BIND (a marked
#      block in the coredns ConfigMap); external-dns-internal (HTTPRoutes on adc-internal ->
#      RFC 2136 -> BIND) and external-dns-external (HTTPRoutes on adc-edge -> Cloudflare zone
#      shareplay.com); the wildcard certificate *.mvp.int.shareplay.com (Let's Encrypt) as
#      Secret adc-system/adc-internal-tls.
# Ported from deploy/dev-cluster/platform/net (branch claude/spikes). Versions from versions.yaml.
# Needs ~/.secrets/cloudflare (CLOUDFLARE_API_TOKEN with DNS Write on shareplay.com), read only
# in a subshell and piped into Secret cert-manager/cloudflare-api-token. Prints no secret.
NET="$(cd "$(dirname "$0")" && pwd)"
# shellcheck source-path=SCRIPTDIR source=../lib.sh
. "$NET/../lib.sh"

# Section 3 handles the TSIG key in shell variables: a trace would print it.
case "$-" in *x*) die "refusing to run with shell tracing (set -x / bash -x): it would print the TSIG key";; esac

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
# export-ca.sh runs at the end, once section 3 has made the namespaces it writes into.

# ---------------------------------------------------------------- 3. DNS (bead adc-njl.6)
# Names are the owner decisions on bead adc-njl.1; they are also written out in bind.yaml,
# external-dns-*-values.yaml and certificates.yaml.
INT_ZONE="mvp.int.shareplay.com"
BIND_IP="10.96.0.53"
CONSOLE_NS="adc-system"
dns_tmp="$(mktemp -d)"; trap 'rm -rf "${tmp_values:-}" "$dns_tmp"' EXIT

# -------- 3a. BIND9 + TSIG key
bind_image="$(pin bind.images.bind)"
log "BIND $(pin bind.version): zone $INT_ZONE, Service $BIND_IP"
ns bind
if [ -z "$(k -n bind get secret bind-tsig --ignore-not-found -o name)" ]; then
  log "generating TSIG key adc-external-dns into Secret bind/bind-tsig"
  ( umask 077
    s="$(openssl rand -base64 32)"
    printf '%s' "$s" >"$dns_tmp/secret"
    printf 'key "adc-external-dns" {\n  algorithm hmac-sha256;\n  secret "%s";\n};\n' "$s" >"$dns_tmp/tsig.conf" )
  k -n bind create secret generic bind-tsig --from-file=secret="$dns_tmp/secret" --from-file=tsig.conf="$dns_tmp/tsig.conf" \
    --from-literal=keyname=adc-external-dns --from-literal=algorithm=hmac-sha256 --dry-run=client -o json | k apply -f - >/dev/null
  rm -f "$dns_tmp/secret" "$dns_tmp/tsig.conf"
fi
# secret_sum NAMESPACE NAME: SHA-256 of the Secret's data as stored. It goes into a pod template
# annotation, so pods that started with another key or token are replaced, also when an earlier
# run stopped between writing the Secret and restarting them (they read it only at start).
secret_sum() {
  local d; d="$(k -n "$1" get secret "$2" -o jsonpath='{.data}')"
  [ -n "$d" ] || die "Secret $1/$2 has no data"
  printf '%s' "$d" | sha256sum | cut -d' ' -f1
}
tsig_sum="$(secret_sum bind bind-tsig)"
sed -e "s|image: BIND_IMAGE|image: ${bind_image}|" -e "s|TSIG_CHECKSUM|${tsig_sum}|" "$NET/bind.yaml" | k apply -f - >/dev/null
k -n bind rollout status deploy/bind --timeout=180s >/dev/null

# -------- 3b. CoreDNS: forward the internal zone to BIND
# One server block for the zone only, between two marker lines at the end of the Corefile; the
# rest of the Corefile is left as it is. CoreDNS's reload plugin applies it within about a minute.
cur="$(k -n kube-system get configmap coredns -o jsonpath='{.data.Corefile}')"
[ -n "$cur" ] || die "ConfigMap kube-system/coredns has no Corefile"
block="# adc-net begin: $INT_ZONE -> BIND (platform/net/install.sh)
$INT_ZONE:53 {
    errors
    cache 10
    forward . $BIND_IP
}
# adc-net end"
want="$(printf '%s\n' "$cur" | awk '/^# adc-net begin/{skip=1} !skip{print} /^# adc-net end/{skip=0}')
$block"
if [ "$cur" != "$want" ]; then
  k -n kube-system patch configmap coredns --type merge -p "$(jq -nc --arg c "$want" '{data: {Corefile: $c}}')" >/dev/null
  log "CoreDNS: forward $INT_ZONE -> $BIND_IP written to ConfigMap kube-system/coredns"
else
  log "CoreDNS: forward $INT_ZONE -> $BIND_IP already set"
fi

# -------- 3c. external-dns, one instance per side
edns_version="$(pin externalDNS.chart.version)"
log "external-dns chart $edns_version: external-dns-internal, external-dns-external"
# The HTTPRoute source needs the Gateway API CRDs, which area gateway installs after this area.
if ! k get crd httproutes.gateway.networking.k8s.io gateways.gateway.networking.k8s.io >/dev/null 2>&1; then
  log "Gateway API CRDs missing: running gateway/install.sh crds"
  "$NET/../gateway/install.sh" crds
fi
ns external-dns
k -n bind get secret bind-tsig -o json \
  | jq '{apiVersion: "v1", kind: "Secret", type: "Opaque", metadata: {name: "rfc2136-tsig", namespace: "external-dns"}, data: {secret: .data.secret}}' \
  | k apply -f - >/dev/null
# shellcheck source=/dev/null
( set -a; . "$CF_SECRETS_FILE"; set +a; printf '%s' "${CLOUDFLARE_API_TOKEN:?not set in $CF_SECRETS_FILE}" ) \
  | k -n external-dns create secret generic cloudflare-api-token --from-file=api-token=/dev/stdin \
      --dry-run=client -o json \
  | k apply -f - >/dev/null
# Optional, as for cert-manager above (README "Cloud sandbox"): external-dns-external reaches the
# Cloudflare API through ADC_POD_HTTPS_PROXY, trusting ADC_POD_CA_FILE. Unset, nothing is added.
ext_extra=()
if [ -n "${ADC_POD_HTTPS_PROXY:-}" ]; then
  {
    echo "env:"
    echo "  - {name: CF_API_TOKEN, valueFrom: {secretKeyRef: {name: cloudflare-api-token, key: api-token}}}"
    echo "  - {name: HTTPS_PROXY, value: \"$ADC_POD_HTTPS_PROXY\"}"
    echo "  - {name: NO_PROXY, value: \"10.96.0.0/12,10.244.0.0/16,.svc,.cluster.local,localhost,127.0.0.1\"}"
    if [ -n "${ADC_POD_CA_FILE:-}" ]; then
      k -n external-dns create configmap adc-egress-ca --from-file=ca.crt="$ADC_POD_CA_FILE" \
        --dry-run=client -o yaml | k apply -f - >/dev/null
      echo "  - {name: SSL_CERT_DIR, value: \"/etc/ssl/certs:/etc/adc-egress-ca\"}"
      echo "extraVolumes: [{name: adc-egress-ca, configMap: {name: adc-egress-ca}}]"
      echo "extraVolumeMounts: [{name: adc-egress-ca, mountPath: /etc/adc-egress-ca, readOnly: true}]"
    fi
  } >"$dns_tmp/external-extra.yaml"
  ext_extra=(-f "$dns_tmp/external-extra.yaml")
fi
# edns SIDE SECRET [helm args...]: the release, its pods annotated with the Secret's checksum
edns() {
  local side="$1" secret="$2"; shift 2
  printf 'podAnnotations: {adc.shareplay.com/secret-checksum: "%s"}\n' "$(secret_sum external-dns "$secret")" >"$dns_tmp/$side-sum.yaml"
  h upgrade --install "external-dns-$side" external-dns --repo "$(pin externalDNS.chart.repo)" --version "$edns_version" \
    -n external-dns -f "$NET/external-dns-$side-values.yaml" -f "$dns_tmp/$side-sum.yaml" "$@" --wait --timeout 5m >/dev/null
  k -n external-dns rollout status "deploy/external-dns-$side" --timeout=180s >/dev/null
}
edns internal rfc2136-tsig
edns external cloudflare-api-token ${ext_extra[@]+"${ext_extra[@]}"}

# -------- 3d. wildcard certificate of the internal zone
log "Certificate $CONSOLE_NS/adc-internal-tls: *.$INT_ZONE from letsencrypt-cloudflare"
k get namespace "$CONSOLE_NS" >/dev/null 2>&1 || die "namespace $CONSOLE_NS does not exist: run platform/namespaces/install.sh first (the adc release namespace)"
retry k apply -f "$NET/certificates.yaml" >/dev/null
# The first issue takes 1-3 min (DNS-01 through Cloudflare); later runs find it Ready.
k -n "$CONSOLE_NS" wait --for=condition=Ready certificate/adc-internal-tls --timeout=600s >/dev/null \
  || die "Certificate $CONSOLE_NS/adc-internal-tls is not Ready: kubectl --context $CTX -n $CONSOLE_NS describe certificate adc-internal-tls"

# ---------------------------------------------------------------- private CA into the consumers
# Last, because section 3c creates agentgateway-system on a fresh cluster (gateway/install.sh
# crds); adc-system and adc-runtime come from area namespaces, which runs first.
"$NET/export-ca.sh"

log "net: done"
