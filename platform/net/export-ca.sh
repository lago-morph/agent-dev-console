#!/usr/bin/env bash
# Writes the private CA certificate (ClusterIssuer adc-private-ca, root in Secret
# cert-manager/adc-private-ca-root) as ConfigMap adc-private-ca (key ca.crt) into each given
# namespace that exists. Default namespaces: agentgateway-system and the console / runtime
# namespaces proposed in bead adc-njl.1 (question 5, unanswered), adc-system and adc-runtime.
# Idempotent; rerun after a consumer namespace is created. Only the public certificate is copied.
NET="$(cd "$(dirname "$0")" && pwd)"
# shellcheck source-path=SCRIPTDIR source=../lib.sh
. "$NET/../lib.sh"
[ $# -gt 0 ] || set -- agentgateway-system adc-system adc-runtime
k -n cert-manager wait --for=condition=Ready certificate/adc-private-ca-root --timeout=120s >/dev/null
tmp="$(mktemp)"; trap 'rm -f "$tmp"' EXIT
k -n cert-manager get secret adc-private-ca-root -o jsonpath='{.data.ca\.crt}' | base64 -d >"$tmp"
[ -s "$tmp" ] || die "Secret cert-manager/adc-private-ca-root has no ca.crt"
for n in "$@"; do
  if k get namespace "$n" >/dev/null 2>&1; then
    k -n "$n" create configmap adc-private-ca --from-file=ca.crt="$tmp" --dry-run=client -o json \
      | jq '.metadata.labels = {"app.kubernetes.io/part-of": "adc-net", "adc.shareplay.com/trust": "adc-private-ca"}' \
      | k apply -f - >/dev/null
    log "ConfigMap $n/adc-private-ca written"
  else
    log "namespace $n does not exist yet: skipped (rerun export-ca.sh later)"
  fi
done
