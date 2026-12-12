#!/usr/bin/env bash
# SP-15 (bead adc-6qj.12): ESO fields used by the generated manifests and the key mapping for a
# Kubernetes-backed store. Re-runnable: cleans up first, applies manifests/, prints
# PASS / FAIL / OBSERVED per case, cleans up at the end (KEEP=1 keeps the objects).
# Test values are fake (sp15-...); the Vault root token goes file -> stdin -> vault-0, never printed.
set -uo pipefail
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
M="$HERE/manifests"
CTX=kind-agent-dev-console-dev
NS=spike-sp15
SRC=spike-sp15-src
k() { kubectl --context "$CTX" "$@"; }
vault() { jq -r .root_token ~/.secrets/agent-dev-console/vault | k -n vault exec -i vault-0 -- sh -c 'export VAULT_TOKEN=$(cat); vault "$@"' sh "$@"; }
FAILS=0
pass() { printf 'PASS     %s\n' "$*"; }
fail() { printf 'FAIL     %s\n' "$*"; FAILS=$((FAILS+1)); }
obs()  { printf 'OBSERVED %s\n' "$*"; }
check() { local name=$1 got=$2 want=$3; if [ "$got" = "$want" ]; then pass "$name ($got)"; else fail "$name: got '$got' want '$want'"; fi; }
sval() { k -n "$1" get secret "$2" -o jsonpath="{.data.${3:-value}}" 2>/dev/null | base64 -d; }
sdata() { k -n "$NS" get secret "$1" -o json | jq -c '.data|map_values(@base64d)'; }
esready() { k -n "$NS" get es "$1" -o jsonpath='{.status.conditions[?(@.type=="Ready")].status}' 2>/dev/null; }
esreason() { k -n "$NS" get es "$1" -o jsonpath='{.status.conditions[?(@.type=="Ready")].reason}' 2>/dev/null; }
# wait_for <seconds> <command...>: poll every 0.5 s until the command succeeds; prints elapsed s.
wait_for() { local max=$1; shift; local t0; t0=$(date +%s.%N)
  while ! "$@" >/dev/null 2>&1; do
    if [ "$(echo "$(date +%s.%N) - $t0 > $max" | bc)" = 1 ]; then echo timeout; return 1; fi; sleep 0.5; done
  printf '%.1f\n' "$(echo "$(date +%s.%N) - $t0" | bc)"; }
is() { [ "$(sval "$1" "$2" "${4:-value}")" = "$3" ]; }
vis() { [ "$(vault kv get -mount=adc -field="$2" "$1" 2>/dev/null)" = "$3" ]; }
bump_es() { # GitOps-style: re-apply the generated manifest with force-sync "<valueVersion>"
  sed "s/force-sync: \"[0-9]*\"/force-sync: \"$2\"/" "$1" | k apply -f - >/dev/null; }

cleanup() {
  k delete ns "$NS" "$SRC" --ignore-not-found --wait=true >/dev/null 2>&1
  for p in credentials/c-sp15a credentials/c-sp15p gateway-tokens/sp15-alpha gateway-tokens/sp15-beta; do
    vault kv metadata delete -mount=adc "spikes/sp15/$p" >/dev/null 2>&1; done
}

echo "== SP-15 $(date -u +%FT%TZ)"
k -n external-secrets get deploy external-secrets -o jsonpath='ESO image: {.spec.template.spec.containers[0].image}{"\n"}'
cleanup

# ---- seed Vault (store outside Kubernetes) -------------------------------------------------
V1='whsec_sp15+test/value==1'
vault kv put -mount=adc spikes/sp15/credentials/c-sp15a "value=$V1" >/dev/null
vault kv put -mount=adc spikes/sp15/gateway-tokens/sp15-alpha token=tok-alpha-1 >/dev/null
vault kv put -mount=adc spikes/sp15/gateway-tokens/sp15-beta token=tok-beta-1 >/dev/null
k apply -f "$M/00-namespaces.yaml" >/dev/null

# ---- C01 field acceptance ------------------------------------------------------------------
out=$(for f in "$M"/[123]*.yaml; do k apply --dry-run=server --validate=strict -f "$f" 2>&1; done)
if echo "$out" | grep -qiE 'error|warning|unknown field'; then fail "C01 strict server-side validation: $out"
else pass "C01 all manifests accepted with --validate=strict (no unknown/renamed fields)"; fi
v1b=$(sed 's#external-secrets.io/v1$#external-secrets.io/v1beta1#' "$M/10-es-vault-docshape.yaml" | k apply --dry-run=server -f - 2>&1)
echo "$v1b" | grep -q 'no matches for kind "ExternalSecret" in version "external-secrets.io/v1beta1"' \
  && pass "C01b ExternalSecret external-secrets.io/v1beta1 is not served" || fail "C01b v1beta1: $v1b"
obs "C01c PushSecret served versions: $(k get crd pushsecrets.external-secrets.io -o json | jq -c '[.spec.versions[]|select(.served)|.name]')"

for f in 10 11 12 13 20 21 30; do k apply -f "$M/$f"-*.yaml >/dev/null; done
wait_for 60 sh -c "[ \"\$(kubectl --context $CTX -n $NS get es -o json | jq '[.items[]|select(.status.conditions==null)]|length')\" = 0 ]" >/dev/null
sleep 3

# ---- C02 docs shape against the Vault-backed adc-store -------------------------------------
check "C02 06 §9.1 shape (key adc/<prefix>credentials/<id>, property value) Ready" "$(esready adc-cred-sp15-webhook)" True
check "C02 materialised Secret keys" "$(k -n $NS get secret adc-cred-sp15-webhook -o json | jq -c '.data|keys')" '["value"]'
check "C02 value verbatim (no encoding added)" "$(sval $NS adc-cred-sp15-webhook)" "$V1"
check "C02 type" "$(k -n $NS get secret adc-cred-sp15-webhook -o jsonpath='{.type}')" Opaque
check "C02 owner" "$(k -n $NS get secret adc-cred-sp15-webhook -o json | jq -c '[.metadata.ownerReferences[]|.kind+"/"+.name+"/controller="+(.controller|tostring)]')" '["ExternalSecret/adc-cred-sp15-webhook/controller=true"]'
obs "C02 Secret labels: $(k -n $NS get secret adc-cred-sp15-webhook -o json | jq -c '.metadata.labels')"
obs "C02 Secret annotation keys: $(k -n $NS get secret adc-cred-sp15-webhook -o json | jq -c '.metadata.annotations|keys')"
obs "C02 ES status: $(k -n $NS get es adc-cred-sp15-webhook -o json | jq -c '.status|del(.conditions)')"
obs "C02 ES defaults: $(k -n $NS get es adc-cred-sp15-webhook -o json | jq -c '{refreshInterval:.spec.refreshInterval, refreshPolicy:.spec.refreshPolicy, target:.spec.target, remoteRef:.spec.data[0].remoteRef}')"

# ---- C03 remoteRef.property ----------------------------------------------------------------
check "C03a property absent -> whole entry as JSON" "$(sval $NS sp15-noprop)" "{\"value\":\"$V1\"}"
check "C03b unknown property -> not Ready" "$(esreason sp15-badprop)" SecretSyncedError
obs "C03b controller error: $(k -n external-secrets logs deploy/external-secrets --since=5m | grep '"name":"sp15-badprop"' | tail -1 | jq -r .error)"

# ---- C04 target.template.data with b64enc --------------------------------------------------
check "C04a b64enc encodes once (decoded Secret value = base64(value))" "$(sval $NS sp15-tmpl b64)" "$(printf %s "$V1" | base64 -w0)"
check "C04b basic: printf + b64enc" "$(sval $NS sp15-tmpl basic)" "$(printf 'x-access-token:%s' "$V1" | base64 -w0)"
check "C04c raw template value" "$(sval $NS sp15-tmpl raw)" "$V1"
check "C04d default mergePolicy (Replace): only template keys" "$(k -n $NS get secret sp15-tmpl -o json | jq -c '.data|keys')" '["b64","basic","raw"]'
check "C04e mergePolicy Merge keeps data keys" "$(k -n $NS get secret sp15-tmpl-merge -o json | jq -c '.data|keys')" '["b64","value"]'

# ---- C05 gateway token / gateway keys (06 §2.4) --------------------------------------------
check "C05a <a>-gw-token" "$(sdata sp15-alpha-gw-token)" '{"token":"tok-alpha-1"}'
check "C05b adc-gwkeys-<c>: one key per Runtime Agent" "$(sdata adc-gwkeys-sp15-conn)" '{"sp15-alpha":"tok-alpha-1","sp15-beta":"tok-beta-1"}'

# ---- C06 refreshInterval default and force-sync (Vault) ------------------------------------
V2='whsec_sp15+test/value==2'; V3='whsec_sp15+test/value==3'; V4='whsec_sp15+test/value==4'
vault kv put -mount=adc spikes/sp15/credentials/c-sp15a "value=$V2" >/dev/null
sleep 30
check "C06a value changed in Vault, no bump, 30 s: Secret unchanged (refreshInterval 1h)" "$(sval $NS adc-cred-sp15-webhook)" "$V1"
bump_es "$M/10-es-vault-docshape.yaml" 1; sleep 8
check "C06b re-apply with the same force-sync value: no re-read" "$(sval $NS adc-cred-sp15-webhook)" "$V1"
bump_es "$M/10-es-vault-docshape.yaml" 2
t=$(wait_for 20 is $NS adc-cred-sp15-webhook "$V2")
[ "$t" != timeout ] && pass "C06c kubectl apply with force-sync \"2\": re-read after ${t}s" || fail "C06c force-sync bump not picked up in 20 s"
vault kv put -mount=adc spikes/sp15/credentials/c-sp15a "value=$V3" >/dev/null
k -n $NS annotate es adc-cred-sp15-webhook sp15.example/unrelated=x --overwrite >/dev/null
t=$(wait_for 20 is $NS adc-cred-sp15-webhook "$V3")
[ "$t" != timeout ] && obs "C06d an unrelated annotation change also triggers a re-read (${t}s): any ES metadata change does" || obs "C06d unrelated annotation: no re-read"
vault kv put -mount=adc spikes/sp15/credentials/c-sp15a "value=$V4" >/dev/null
k -n $NS label es adc-cred-sp15-webhook sp15.example/l=y --overwrite >/dev/null
t=$(wait_for 20 is $NS adc-cred-sp15-webhook "$V4")
[ "$t" != timeout ] && obs "C06e a label change also triggers a re-read (${t}s)" || obs "C06e label change: no re-read"
obs "C06f ES generation after annotation changes: $(k -n $NS get es adc-cred-sp15-webhook -o jsonpath='{.metadata.generation} syncedResourceVersion={.status.syncedResourceVersion}')"

# ---- C07 Kubernetes-backed store -----------------------------------------------------------
check "C07a SecretStore (kubernetes provider) Ready" "$(k -n $NS get secretstore sp15-k8s-store -o jsonpath='{.status.conditions[?(@.type=="Ready")].status}')" True
check "C07b docs key adc/credentials/<id> -> not Ready" "$(esreason adc-cred-sp15-k8s-docshape)" SecretSyncedError
obs "C07b controller error: $(k -n external-secrets logs deploy/external-secrets --since=5m | grep '"name":"adc-cred-sp15-k8s-docshape"' | tail -1 | jq -r .error)"
check "C07c key = value Secret name adc-push-<id>, property = data key" "$(sdata adc-cred-sp15-k8s)" '{"value":"sp15-k8s-value-1"}'
check "C07d mapped key without property -> whole Secret as JSON" "$(sval $NS sp15-k8s-noprop)" '{"value":"sp15-k8s-value-1"}'
k -n $SRC patch secret adc-push-c-sp15k --type merge -p '{"stringData":{"value":"sp15-k8s-value-2"}}' >/dev/null
sleep 20
check "C07e source Secret changed, no bump, 20 s: consumer unchanged" "$(sval $NS adc-cred-sp15-k8s)" sp15-k8s-value-1
k -n $NS annotate es adc-cred-sp15-k8s force-sync=2 --overwrite >/dev/null
t=$(wait_for 20 is $NS adc-cred-sp15-k8s sp15-k8s-value-2)
[ "$t" != timeout ] && pass "C07f force-sync bump: consumer updated after ${t}s" || fail "C07f force-sync (k8s store) not picked up"

# ---- C08 PushSecret (store outside Kubernetes) ---------------------------------------------
P=spikes/sp15/credentials/c-sp15p
check "C08a PushSecret v1alpha1 Ready" "$(k -n $NS get pushsecret adc-push-c-sp15p -o jsonpath='{.status.conditions[?(@.type=="Ready")].status}')" True
check "C08b Vault entry (remoteKey adc/... -> mount adc), property value" "$(vault kv get -mount=adc -format=json $P | jq -c .data.data)" '{"value":"sp15-pushed-value-1"}'
obs "C08b Vault custom_metadata: $(vault kv metadata get -mount=adc -format=json $P | jq -c .data.custom_metadata)"
check "C08c consumer ExternalSecret reads the pushed value" "$(sval $NS adc-cred-sp15-pushed)" sp15-pushed-value-1
obs "C08d PushSecret status.syncedPushSecrets: $(k -n $NS get pushsecret adc-push-c-sp15p -o json | jq -c .status.syncedPushSecrets)"
k -n $NS patch secret adc-push-c-sp15p --type merge -p '{"stringData":{"value":"sp15-pushed-value-2"}}' >/dev/null
t=$(wait_for 60 vis $P value sp15-pushed-value-2)
[ "$t" = timeout ] && obs "C08e source Secret changed: NOT pushed within 60 s (PushSecret refreshInterval default 1h; no Secret watch)" || obs "C08e source Secret change pushed after ${t}s"
k -n $NS annotate pushsecret adc-push-c-sp15p force-sync=2 --overwrite >/dev/null
t=$(wait_for 20 vis $P value sp15-pushed-value-2)
[ "$t" != timeout ] && pass "C08f PushSecret annotation bump pushes the new value after ${t}s" || fail "C08f PushSecret bump not pushed"
# value write with both manifests bumped, ExternalSecret first then PushSecret
k -n $NS patch secret adc-push-c-sp15p --type merge -p '{"stringData":{"value":"sp15-pushed-value-3"}}' >/dev/null
k -n $NS annotate es adc-cred-sp15-pushed force-sync=3 --overwrite >/dev/null
k -n $NS annotate pushsecret adc-push-c-sp15p force-sync=3 --overwrite >/dev/null
sleep 8
obs "C08g bump ExternalSecret then PushSecret: Vault=$(vault kv get -mount=adc -field=value $P) consumer=$(sval $NS adc-cred-sp15-pushed) (stale if != 3)"
k -n $NS patch secret adc-push-c-sp15p --type merge -p '{"stringData":{"value":"sp15-pushed-value-4"}}' >/dev/null
k -n $NS annotate pushsecret adc-push-c-sp15p force-sync=4 --overwrite >/dev/null
k -n $NS annotate es adc-cred-sp15-pushed force-sync=4 --overwrite >/dev/null
sleep 8
obs "C08h bump PushSecret then ExternalSecret: Vault=$(vault kv get -mount=adc -field=value $P) consumer=$(sval $NS adc-cred-sp15-pushed)"

if [ "${KEEP:-0}" = 1 ]; then echo "KEEP=1: objects kept"; else
  k -n $NS delete pushsecret adc-push-c-sp15p --wait=true >/dev/null
  vis $P value sp15-pushed-value-4 && obs "C09 PushSecret (deletionPolicy Delete) deleted: Vault entry still there" || obs "C09 PushSecret (deletionPolicy Delete) deleted: Vault entry gone"
  cleanup; echo "cleaned up"; fi
echo "== failures: $FAILS"; exit $FAILS
