#!/usr/bin/env bash
# Fresh install for the S1 smoke set (docs/10 §6.2 S1, AC-INST-01, AC-INST-06; bead adc-cy3.2):
# removes release adc and the objects its ArgoCD Application synced, empties the console path of
# the GitOps repo, installs the chart with the MVP values and the smoke overlay (test IdP
# mock-oidc), and waits for the workloads.
#   test/smoke/install-s1.sh <context> <gitops repo URL>
# Needs the images adc-console:dev and adc-inbound-proxy:dev loaded into the cluster, the
# harness image in its registry, and stub mock-oidc (test/smoke/README.md, "Slice 1").
# Uses the caller's git credentials for the push; prints none.
set -euo pipefail
CTX="${1:?usage: install-s1.sh <context> <gitops repo URL>}"
REPO="${2:?usage: install-s1.sh <context> <gitops repo URL>}"
case "$CTX" in kind-agent-dev-console-?*) ;; *) echo "refusing context $CTX (AGENTS.md host rules)" >&2; exit 2 ;; esac
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
NS=adc-system
APP=adc-objects
k() { kubectl --context "$CTX" "$@"; }
log() { printf '==> %s\n' "$*"; }

k -n adc-stubs rollout status deploy/mock-oidc --timeout=60s >/dev/null \
  || { echo "stub mock-oidc is not running: STUBS=mock-oidc test/stubs/deploy/install.sh $CTX" >&2; exit 1; }

if helm --kube-context "$CTX" status adc -n "$NS" >/dev/null 2>&1; then
  if k -n argocd get application "$APP" >/dev/null 2>&1; then
    # Delete the Application first, with ArgoCD's cascade finalizer, so ArgoCD deletes what it
    # synced; it needs the release's AppProject for that, which helm uninstall removes.
    log "deleting ArgoCD Application $APP and the objects it synced"
    k -n argocd patch application "$APP" --type merge \
      -p '{"metadata":{"finalizers":["resources-finalizer.argocd.argoproj.io"]}}' >/dev/null 2>&1
    k -n argocd delete application "$APP" --wait=false >/dev/null
    k -n argocd wait --for=delete "application/$APP" --timeout=300s >/dev/null
  fi
  log "helm uninstall adc"
  helm --kube-context "$CTX" uninstall adc -n "$NS" --wait --timeout 5m >/dev/null
fi

tmp="$(mktemp -d)"; trap 'rm -rf "$tmp"' EXIT
git clone --quiet -- "$REPO" "$tmp/gitops"
if [ -e "$tmp/gitops/console" ]; then
  log "removing console/ from the GitOps repo"
  git -C "$tmp/gitops" rm -r -q console
  git -C "$tmp/gitops" -c user.name=adc-s1-smoke -c user.email=adc-s1-smoke@noreply.invalid \
    commit -q -m "smoke: empty the console path for a fresh S1 install (test/smoke/install-s1.sh)"
  git -C "$tmp/gitops" push -q origin HEAD
fi

log "helm install adc (values-mvp.yaml + test/smoke/s1/values-smoke.yaml)"
helm --kube-context "$CTX" install adc "$ROOT/charts/adc" -n "$NS" --create-namespace \
  -f "$ROOT/charts/adc/ci/values-mvp.yaml" -f "$ROOT/test/smoke/s1/values-smoke.yaml" >/dev/null
for d in deploy/adc-console deploy/adc-inbound; do
  k -n "$NS" rollout status "$d" --timeout=300s >/dev/null
done
log "installed; run: make -C test smoke SLICE=1 CONTEXT=$CTX GITOPS_REPO=$REPO NAMESPACE=$NS CONSOLE=deployment/adc-console PROXY=deployment/adc-inbound LOGS=kubectl"
