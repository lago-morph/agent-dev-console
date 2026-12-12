#!/usr/bin/env bash
# ArgoCD on the MVP cluster and the console's git identity (bead adc-njl.8; 00 §6, §22.3;
# 04 §9.1 gitops.*, §9.5 step 1, X3):
#   1. ArgoCD (Helm, namespace argocd): application controller, repo server, API server, Redis;
#      not exposed, no SSO (values.yaml);
#   2. the GitOps repo exists with branch main (gitops-repo.sh);
#   3. the console's git token copied from the host file to Vault at adc/gitops-token
#      (put-gitops-token.sh).
# Idempotent. Needs Vault unsealed (../vault). Prints no secret.
# Not here (console chart, C9): the Application, the AppProject and the ArgoCD repository Secret.
# shellcheck source=SCRIPTDIR/../lib.sh
. "$(dirname "$0")/../lib.sh"
# shellcheck source=SCRIPTDIR/argocd-lib.sh
. "$(dirname "$0")/argocd-lib.sh"
DIR="$(cd "$(dirname "$0")" && pwd)"

# Optional, for a host whose pods have no direct way out (README "Cloud sandbox"); unset, nothing
# changes. The repo server then reaches the GitOps repo through the proxy:
#   ADC_POD_HTTPS_PROXY  proxy URL the pods can reach
#   ADC_POD_CA_FILE      PEM file of that proxy's CA (a TLS-terminating proxy), given to ArgoCD as
#                        the TLS certificate of the repo's host (ConfigMap argocd-tls-certs-cm)
extra=()
if [ -z "${ADC_POD_HTTPS_PROXY:-}" ]; then
  [ -z "${ADC_POD_CA_FILE:-}" ] || die "ADC_POD_CA_FILE is set without ADC_POD_HTTPS_PROXY"
else
  # The URL becomes an environment variable of the repo server Deployment: no credentials in it.
  case "$ADC_POD_HTTPS_PROXY" in *@*) die "ADC_POD_HTTPS_PROXY must not contain user information (user:password@)";; esac
  extra+=(--set-string "repoServer.env[0].name=HTTPS_PROXY" --set-string "repoServer.env[0].value=$ADC_POD_HTTPS_PROXY"
          --set-string "repoServer.env[1].name=NO_PROXY"
          --set-string "repoServer.env[1].value=10.96.0.0/12\,10.244.0.0/16\,.svc\,.cluster.local\,localhost\,127.0.0.1")
  if [ -n "${ADC_POD_CA_FILE:-}" ]; then
    [ -r "$ADC_POD_CA_FILE" ] || die "ADC_POD_CA_FILE $ADC_POD_CA_FILE is not readable"
    host="${GITOPS_REPO_URL#https://}"; host="${host%%/*}"
    extra+=(--set-file "configs.tls.certificates.${host//./\\.}=$ADC_POD_CA_FILE")
  fi
fi

image="$(pin argocd.images.argocd)"   # repository:tag@digest
redis="$(pin argocd.images.redis)"
chart_version="$(pin argocd.chart.version)"
log "ArgoCD chart $chart_version, image $image"
# Run helm from / so a chart name is never taken for a local directory.
(cd / && helm --kube-context "$CTX" upgrade --install "$ARGOCD_RELEASE" "$(pin argocd.chart.name)" \
  --repo "$(pin argocd.chart.repo)" --version "$chart_version" \
  --namespace "$ARGOCD_NS" --create-namespace \
  -f "$DIR/values.yaml" \
  --set-string global.image.repository="${image%%:*}" --set-string global.image.tag="${image#*:}" \
  --set-string redis.image.repository="${redis%%:*}" --set-string redis.image.tag="${redis#*:}" \
  ${extra[@]+"${extra[@]}"} \
  --wait --timeout 10m >/dev/null)
log "ArgoCD ready in namespace $ARGOCD_NS (ClusterIP only)"

"$DIR/gitops-repo.sh"
"$DIR/put-gitops-token.sh"
log "argocd: done"
