#!/usr/bin/env bash
# Smoke test of ArgoCD and the GitOps repo (bead adc-njl.8). Prints PASS/FAIL per check; exit 1
# on any FAIL. Everything it creates carries this run's random suffix and is removed at the end,
# also when the script is interrupted or stops early (KEEP=1 keeps the cluster objects):
#   - ExternalSecret and Secret adc-smoke-gitops-repo-<rand> in namespace argocd (the git token
#     as an ArgoCD repository Secret; the console chart renders the real one, C9);
#   - in the GitOps repo, commits on main that add and remove the scratch path
#     smoke/argocd-<rand>/ (author adc-platform-smoke, pushed with the token Vault holds);
#   - Application adc-smoke-<rand> (project default) and namespace adc-smoke-argocd-<rand>.
# Leftovers of an earlier run are reported as a FAIL, not removed.
# The token is read from Vault into a shell variable and never printed; the last check greps
# this run's output and the ArgoCD, ESO and Vault audit logs for its value.
# shellcheck source=SCRIPTDIR/../lib.sh
. "$(dirname "$0")/../lib.sh"
# shellcheck source=SCRIPTDIR/../vault/vault-lib.sh
. "$(dirname "$0")/../vault/vault-lib.sh"
# shellcheck source=SCRIPTDIR/argocd-lib.sh
. "$(dirname "$0")/argocd-lib.sh"
set +e
STORE="platform-store"
RAND="$(head -c4 /dev/urandom | od -An -tx1 | tr -d ' \n')"
NS="adc-smoke-argocd-${RAND}"
ES="adc-smoke-gitops-repo-${RAND}"
APP="adc-smoke-${RAND}"
SCRATCH="smoke/argocd-${RAND}"
WORK="$(mktemp -d)"
OUT="$WORK/scan/smoke-output.log"; mkdir -p "$WORK/scan"
fails=0
scratch_pushed=0   # 1 while the scratch path is in the repo
cleaned=0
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
# names <kubectl get args>: the names of the objects that exist, one per line; nothing if none
# exists; "kubectl error: ..." if kubectl could not tell (an error is never read as "gone").
names() {
  local o
  if o="$(k get "$@" --ignore-not-found -o name 2>&1)"; then printf '%s' "$o"; else printf 'kubectl error: %s' "${o##*$'\n'}"; fi
}
# This script's objects of any run, on one line (other areas' adc-smoke-* namespaces are not its).
smoke_objects() {
  {
    names -n "$ARGOCD_NS" application.argoproj.io,externalsecret.external-secrets.io,secret \
      | grep -E '/adc-smoke-|^kubectl error'
    names namespace | grep -E '/adc-smoke-argocd|^kubectl error'
  } | tr '\n' ' ' | sed 's/ $//'
}
smoke_cms() { names -n "$NS" configmap/adc-smoke-keep configmap/adc-smoke-throwaway | tr '\n' ' '; }

# cleanup: removes what this run created; best effort, safe to call twice. Runs at the end and
# from the EXIT trap (Ctrl-C and TERM included).
cleanup() {
  [ "$cleaned" -eq 0 ] || return 0
  cleaned=1
  if [ "${KEEP:-0}" != 1 ]; then
    {
      a delete application "$APP" --ignore-not-found --wait=true --timeout=120s
      a delete externalsecret "$ES" --ignore-not-found --wait=true --timeout=60s
      k delete namespace "$NS" --ignore-not-found --wait=true --timeout=120s
    } >>"$OUT" 2>&1
  fi
  if [ "$scratch_pushed" -eq 1 ]; then
    # From the branch as it is now, so that commits others pushed meanwhile do not block this one.
    repo_git fetch --quiet --depth 1 origin "$GITOPS_BRANCH" && repo_git reset --quiet --hard FETCH_HEAD \
      && repo_git rm --quiet -r "$SCRATCH" && repo_git commit --quiet -m "smoke: remove $SCRATCH" \
      && repo_git push --quiet origin "HEAD:$GITOPS_BRANCH" && scratch_pushed=0
    [ "$scratch_pushed" -eq 0 ] || say "INFO scratch path $SCRATCH is still in $GITOPS_REPO: remove it by hand"
  fi
}
trap 'cleanup; rm -rf "$WORK"' EXIT
trap 'exit 130' INT TERM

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
check "no cluster objects left by an earlier run (adc-smoke-*)" "$(smoke_objects)" ""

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
# The URL git really uses (after any url.*.insteadOf): the repo's own, so the next checks are
# about the token and not about an SSH key or another host.
effective="$(gitops_git ls-remote --get-url "$GITOPS_REPO_URL" 2>>"$OUT")"
check "git uses the repo URL as it is (transport ${effective%%:*})" "$effective" "$GITOPS_REPO_URL"
gitops_git clone --quiet --depth 1 --branch "$GITOPS_BRANCH" "$GITOPS_REPO_URL" "$WORK/repo" >>"$OUT" 2>&1
check "token from Vault reads $GITOPS_REPO (branch $GITOPS_BRANCH)" "$?" 0
check "no scratch path left in the repo by an earlier run (smoke/argocd-*)" \
  "$(git -C "$WORK/repo" ls-tree -d --name-only HEAD smoke/ 2>&1 | tr '\n' ' ')" ""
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
  && repo_git push --quiet origin "HEAD:$GITOPS_BRANCH" && scratch_pushed=1
pushed="$scratch_pushed"
check "token from Vault pushes to $GITOPS_BRANCH (scratch path smoke/argocd-<rand>)" "$pushed" 1

# ---------------------------------------------------------------- 4. throwaway Application: sync, prune, delete
if [ "$pushed" -eq 1 ]; then
  k create namespace "$NS" >>"$OUT" 2>&1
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
  pruned() { [ "$(smoke_cms)" = "configmap/adc-smoke-keep" ]; }
  wait_for 180 pruned
  check "ConfigMap pruned after its file was removed (the other one kept)" "$(smoke_cms)" "configmap/adc-smoke-keep"

  a delete application "$APP" --wait=true --timeout=120s >>"$OUT" 2>&1
  check "Application deleted, its resources removed" \
    "$(names -n "$ARGOCD_NS" "application.argoproj.io/$APP")$(smoke_cms)" ""
  repo_git rm --quiet -r "$SCRATCH" && repo_git commit --quiet -m "smoke: remove $SCRATCH" \
    && repo_git push --quiet origin "HEAD:$GITOPS_BRANCH" && scratch_pushed=0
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
cleanup
if [ "${KEEP:-0}" != 1 ]; then
  gone() { [ -z "$(smoke_objects)" ]; }
  wait_for 30 gone
  check "cleanup: no adc-smoke-* Application, ExternalSecret, Secret or namespace left" "$(smoke_objects)" ""
fi

# ---------------------------------------------------------------- 6. the token value is in no log or output
# Every source must be read and hold something: one that cannot be read, or is empty, fails the
# check by name instead of dropping out of it.
unread=()
# source_of <name> <command...>: the command's output as scan/<name>.
source_of() {
  local name="$1"; shift
  if ! "$@" >"$WORK/scan/$name" 2>&1 || [ ! -s "$WORK/scan/$name" ]; then unread+=("$name"); fi
}
for p in $(a get pods -o name); do source_of "argocd-${p#pod/}.log" a logs "$p" --all-containers --timestamps; done
for p in $(k -n external-secrets get pods -o name); do
  source_of "eso-${p#pod/}.log" k -n external-secrets logs "$p" --all-containers
done
source_of events.json k get events -A -o json
source_of vault-audit.log k -n "$VAULT_NS" exec "$VAULT_POD" -- cat "$VAULT_AUDIT_FILE"
[ -s "$OUT" ] || unread+=("smoke-output.log")
for want in argocd-argocd-application-controller argocd-argocd-repo-server argocd-argocd-server eso-external-secrets; do
  compgen -G "$WORK/scan/$want*" >/dev/null || unread+=("$want (no pod)")
done
files="$(find "$WORK/scan" -type f | wc -l)"
if [ -z "$GITOPS_TOKEN" ]; then
  hits="no token to look for"
elif [ "${#unread[@]}" -gt 0 ]; then
  hits="not read or empty: ${unread[*]}"
else
  # The value as it is, URL-encoded, in base64, and in base64 as the HTTP Basic credentials git
  # sends. The patterns go to grep on stdin; only the number of files that hold one is kept.
  hits="$({
    printf '%s\n' "$GITOPS_TOKEN"
    printf '%s' "$GITOPS_TOKEN" | jq -sRr @uri
    printf '%s' "$GITOPS_TOKEN" | base64 -w0; echo
    printf 'x-access-token:%s' "$GITOPS_TOKEN" | base64 -w0; echo
  } | grep -rlF -f /dev/stdin "$WORK/scan" | wc -l)"
fi
check "token value (plain, URL-encoded, base64) in none of $files logs and outputs (this run, ArgoCD, ESO, events, Vault audit)" "$hits" 0

if [ "$fails" -eq 0 ]; then echo "ALL PASS"; else echo "$fails FAILED"; exit 1; fi
