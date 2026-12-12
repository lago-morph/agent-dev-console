#!/usr/bin/env bash
# Smoke test of ArgoCD and the GitOps repo (bead adc-njl.8). Prints PASS/FAIL per check; exit 1
# on any FAIL. What it creates it removes at the end (KEEP=1 keeps the cluster objects):
#   - ExternalSecret and Secret adc-smoke-gitops-repo in namespace argocd (the git token as an
#     ArgoCD repository Secret; the console chart renders the real one, C9);
#   - in the GitOps repo, commits on main that add and remove the scratch path
#     smoke/argocd-<rand>/ (author adc-platform-smoke, pushed with the token Vault holds);
#   - Application adc-smoke-<rand> (project default) and namespace adc-smoke-argocd.
# The token is read from Vault into a shell variable and never printed; the last check greps
# this run's output and the ArgoCD, ESO and Vault audit logs for its value.
# shellcheck source=SCRIPTDIR/../lib.sh
. "$(dirname "$0")/../lib.sh"
# shellcheck source=SCRIPTDIR/../vault/vault-lib.sh
. "$(dirname "$0")/../vault/vault-lib.sh"
# shellcheck source=SCRIPTDIR/argocd-lib.sh
. "$(dirname "$0")/argocd-lib.sh"
set +e
NS="adc-smoke-argocd"
STORE="platform-store"
ES="adc-smoke-gitops-repo"
RAND="$(head -c4 /dev/urandom | od -An -tx1 | tr -d ' \n')"
APP="adc-smoke-${RAND}"
SCRATCH="smoke/argocd-${RAND}"
WORK="$(mktemp -d)"; trap 'rm -rf "$WORK"' EXIT
OUT="$WORK/scan/smoke-output.log"; mkdir -p "$WORK/scan"
fails=0
# Every line this script prints, and all output of git and kubectl it hides, also goes to $OUT,
# which the token check reads at the end.
say() { printf '%s\n' "$*" | tee -a "$OUT"; }
check() { if [ "$2" = "$3" ]; then say "PASS $1"; else say "FAIL $1 (got '$2', want '$3')"; fails=$((fails+1)); fi; }
hash() { sha256sum | cut -d' ' -f1; }
a() { k -n "$ARGOCD_NS" "$@"; }
repo_git() { gitops_git -C "$WORK/repo" -c user.name=adc-platform-smoke \
  -c user.email=adc-platform-smoke@noreply.invalid -c commit.gpgsign=false "$@" >>"$OUT" 2>&1; }
# wait_for <seconds> <command...>: until the command succeeds.
wait_for() { local n="$1"; shift; while [ "$n" -gt 0 ]; do "$@" >/dev/null 2>&1 && return 0; sleep 3; n=$((n-3)); done; return 1; }
cm_id() { k -n "$NS" get configmap "$1" -o jsonpath='{.data.id}' 2>/dev/null; }

# ---------------------------------------------------------------- 1. ArgoCD
for d in argocd-server argocd-repo-server argocd-redis; do
  check "ArgoCD deployment $d Available" \
    "$(a get deploy "$d" -o jsonpath='{.status.conditions[?(@.type=="Available")].status}')" True
done
check "ArgoCD statefulset argocd-application-controller ready" \
  "$(a get statefulset argocd-application-controller -o jsonpath='{.status.readyReplicas}/{.spec.replicas}')" 1/1
check "ArgoCD version" \
  "$(a get statefulset argocd-application-controller -o jsonpath='{.spec.template.spec.containers[0].image}')" \
  "$(pin argocd.images.argocd)"
check "ArgoCD Services are ClusterIP only, no Ingress (not exposed)" \
  "$(a get svc -o json | jq -r '[.items[].spec.type] | unique | join(",")') $(a get ingress -o name 2>/dev/null | wc -l)" "ClusterIP 0"
check "no Dex (no SSO)" "$(a get deploy -o name | grep -c dex)" 0

# ---------------------------------------------------------------- 2. token: Vault -> ExternalSecret -> repository Secret
check "Vault unsealed" "$(vault_status | jq -r .sealed)" false
GITOPS_TOKEN="$(vault_gitops_token)"
check "Vault adc/$GITOPS_TOKEN_KEY has property $GITOPS_TOKEN_PROPERTY" "$([ -n "$GITOPS_TOKEN" ] && echo yes)" yes
a apply -f - >>"$OUT" 2>&1 <<YAML
apiVersion: external-secrets.io/v1
kind: ExternalSecret
metadata: {name: $ES, namespace: $ARGOCD_NS}
spec:
  refreshInterval: 1h
  secretStoreRef: {kind: ClusterSecretStore, name: $STORE}
  target:
    name: $ES
    template:
      metadata:
        labels: {argocd.argoproj.io/secret-type: repository}
      data:
        type: git
        url: $GITOPS_REPO_URL
        username: x-access-token
        password: "{{ .token }}"
  data:
  - secretKey: token
    remoteRef: {key: $GITOPS_TOKEN_KEY, property: $GITOPS_TOKEN_PROPERTY}
YAML
a wait --for=condition=Ready "externalsecret/$ES" --timeout=60s >>"$OUT" 2>&1
check "ExternalSecret from $STORE Ready" \
  "$(a get externalsecret "$ES" -o jsonpath='{.status.conditions[?(@.type=="Ready")].status}')" True
check "Secret is an ArgoCD repository Secret for $GITOPS_REPO_URL" \
  "$(a get secret "$ES" -o json 2>/dev/null | jq -r '"\(.metadata.labels["argocd.argoproj.io/secret-type"]) \(.data.type|@base64d) \(.data.url|@base64d)"')" \
  "repository git $GITOPS_REPO_URL"
check "repository Secret password is the token in Vault (hashes compared)" \
  "$(a get secret "$ES" -o jsonpath='{.data.password}' 2>/dev/null | base64 -d | hash)" "$(printf '%s' "$GITOPS_TOKEN" | hash)"

# ---------------------------------------------------------------- 3. scratch path in the GitOps repo
gitops_git clone --quiet --depth 1 --branch "$GITOPS_BRANCH" "$GITOPS_REPO_URL" "$WORK/repo" >>"$OUT" 2>&1
check "token from Vault reads $GITOPS_REPO (branch $GITOPS_BRANCH)" "$?" 0
mkdir -p "$WORK/repo/$SCRATCH"
for name in keep throwaway; do
  cat >"$WORK/repo/$SCRATCH/$name.yaml" <<YAML
apiVersion: v1
kind: ConfigMap
metadata: {name: adc-smoke-$name}
data: {id: "$RAND"}
YAML
done
repo_git add "$SCRATCH" && repo_git commit --quiet -m "smoke: add $SCRATCH (platform/argocd/smoke.sh)" \
  && repo_git push --quiet origin "HEAD:$GITOPS_BRANCH"
pushed=$?
check "token from Vault pushes to $GITOPS_BRANCH (scratch path smoke/argocd-<rand>)" "$pushed" 0

# ---------------------------------------------------------------- 4. throwaway Application: sync, prune, delete
if [ "$pushed" -eq 0 ]; then
  k create namespace "$NS" --dry-run=client -o yaml | k apply -f - >>"$OUT" 2>&1
  # syncPolicy as the console chart's Application (04 §9.1, ASM-17).
  a apply -f - >>"$OUT" 2>&1 <<YAML
apiVersion: argoproj.io/v1alpha1
kind: Application
metadata:
  name: $APP
  namespace: $ARGOCD_NS
  finalizers: [resources-finalizer.argocd.argoproj.io]
spec:
  project: default
  source: {repoURL: $GITOPS_REPO_URL, targetRevision: $GITOPS_BRANCH, path: $SCRATCH}
  destination: {server: https://kubernetes.default.svc, namespace: $NS}
  syncPolicy: {automated: {prune: true, selfHeal: true}}
YAML
  synced() { [ "$(cm_id adc-smoke-throwaway)" = "$RAND" ] && [ "$(cm_id adc-smoke-keep)" = "$RAND" ]; }
  wait_for 180 synced
  check "Application synced the throwaway ConfigMap from the scratch path" "$(cm_id adc-smoke-throwaway)" "$RAND"
  check "Application at the pushed commit, Synced" \
    "$(a get application "$APP" -o jsonpath='{.status.sync.status} {.status.sync.revision}')" \
    "Synced $(git -C "$WORK/repo" rev-parse HEAD)"

  repo_git rm --quiet "$SCRATCH/throwaway.yaml" && repo_git commit --quiet -m "smoke: remove $SCRATCH/throwaway.yaml" \
    && repo_git push --quiet origin "HEAD:$GITOPS_BRANCH"
  # Ask for a refresh instead of waiting for ArgoCD's next poll of the repo (3 minutes).
  a annotate application "$APP" argocd.argoproj.io/refresh=hard --overwrite >>"$OUT" 2>&1
  pruned() { ! k -n "$NS" get configmap adc-smoke-throwaway; }
  wait_for 180 pruned
  check "ConfigMap pruned after its file was removed (the other one kept)" \
    "$(k -n "$NS" get configmap -o name | grep adc-smoke- | tr '\n' ' ')" "configmap/adc-smoke-keep "

  a delete application "$APP" --wait=true --timeout=120s >>"$OUT" 2>&1
  check "Application deleted, its resources removed" \
    "$(a get application "$APP" -o name 2>/dev/null)$(k -n "$NS" get configmap -o name | grep adc-smoke-)" ""
  repo_git rm --quiet -r "$SCRATCH" && repo_git commit --quiet -m "smoke: remove $SCRATCH" \
    && repo_git push --quiet origin "HEAD:$GITOPS_BRANCH"
  repo_git fetch --quiet --depth 1 origin "$GITOPS_BRANCH"
  check "scratch path removed from the repo" \
    "$(git -C "$WORK/repo" rev-parse FETCH_HEAD)/$(git -C "$WORK/repo" ls-tree --name-only FETCH_HEAD "$SCRATCH")" \
    "$(git -C "$WORK/repo" rev-parse HEAD)/"
else
  grep -E '^(remote|fatal|error):' "$OUT" | tail -n 3 | while IFS= read -r line; do say "INFO git: $line"; done
  for c in "Application synced the throwaway ConfigMap from the scratch path" "Application at the pushed commit, Synced" \
           "ConfigMap pruned after its file was removed (the other one kept)" "Application deleted, its resources removed" \
           "scratch path removed from the repo"; do
    check "$c" "not run: the scratch path was not pushed" ""
  done
fi

# ---------------------------------------------------------------- 5. cleanup
if [ "${KEEP:-0}" != 1 ]; then
  {
    a delete application "$APP" --ignore-not-found --wait=true --timeout=120s
    a delete externalsecret "$ES" --ignore-not-found --wait=true --timeout=60s
    k delete namespace "$NS" --ignore-not-found --wait=true --timeout=120s
  } >>"$OUT" 2>&1
  gone() { [ -z "$(a get "externalsecret/$ES" "secret/$ES" -o name --ignore-not-found 2>/dev/null)" ]; }
  wait_for 30 gone
  check "cleanup: ExternalSecret, repository Secret and namespace $NS gone" \
    "$(a get "externalsecret/$ES" "secret/$ES" -o name --ignore-not-found 2>/dev/null)$(k get ns "$NS" -o name 2>/dev/null)" ""
fi

# ---------------------------------------------------------------- 6. the token value is in no log or output
for p in $(a get pods -o name); do a logs "$p" --all-containers --timestamps >"$WORK/scan/argocd-${p#pod/}.log" 2>&1; done
for p in $(k -n external-secrets get pods -o name); do
  k -n external-secrets logs "$p" --all-containers >"$WORK/scan/eso-${p#pod/}.log" 2>&1
done
k get events -A -o json >"$WORK/scan/events.json" 2>&1
k -n "$VAULT_NS" exec "$VAULT_POD" -- cat "$VAULT_AUDIT_FILE" >"$WORK/scan/vault-audit.log" 2>/dev/null
files="$(find "$WORK/scan" -type f -size +0 | wc -l)"
if [ -n "$GITOPS_TOKEN" ]; then
  hits="$(printf '%s\n' "$GITOPS_TOKEN" | grep -rlF -f /dev/stdin "$WORK/scan" | wc -l)"
else
  hits="no token to look for"
fi
check "token value in none of $files logs and outputs (this run, ArgoCD, ESO, events, Vault audit)" "$hits" 0

if [ "$fails" -eq 0 ]; then echo "ALL PASS"; else echo "$fails FAILED"; exit 1; fi
