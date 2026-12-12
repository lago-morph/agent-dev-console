#!/usr/bin/env bash
# Smoke test of ESO + ClusterSecretStore platform-store (Vault KV v2 at adc/), bead adc-njl.7.
# Prints PASS/FAIL per check; exit 1 on any FAIL. Uses only non-secret test text; creates
# namespace adc-smoke-eso and Vault entries under adc/smoke/ and removes them at the end
# (KEEP=1 keeps them for inspection).
# shellcheck source=SCRIPTDIR/../lib.sh
. "$(dirname "$0")/../lib.sh"
# shellcheck source=SCRIPTDIR/../vault/vault-lib.sh
. "$(dirname "$0")/../vault/vault-lib.sh"
set +e
NS="adc-smoke-eso"
STORE="platform-store"
RAND="$(head -c4 /dev/urandom | od -An -tx1 | tr -d ' \n')"
PULL_KEY="smoke/pull-${RAND}"
PUSH_KEY="smoke/push-${RAND}"
TEXT_PULL="eso-smoke-pull-${RAND}"
TEXT_PUSH="eso-smoke-push-${RAND}"
fails=0
check() { if [ "$2" = "$3" ]; then echo "PASS $1"; else echo "FAIL $1 (got '$2', want '$3')"; fails=$((fails+1)); fi; }
audit() { k -n "$VAULT_NS" exec "$VAULT_POD" -- cat "$VAULT_AUDIT_FILE" 2>/dev/null; }
# eso_ops <path>: "<operation> <path>" of requests by role eso / SA external-secrets on <path>.
eso_ops() {
  audit | jq -r --arg p "$1" 'select(.type=="request" and .request.path==$p
    and .auth.metadata.role=="eso" and .auth.metadata.service_account_name=="external-secrets")
    | .request.operation' | sort -u | tr '\n' ' ' | sed 's/ $//'
}

check "Vault unsealed" "$(vault_status | jq -r .sealed)" false
for d in external-secrets external-secrets-webhook external-secrets-cert-controller; do
  check "ESO deployment $d available" \
    "$(k -n external-secrets get deploy "$d" -o jsonpath='{.status.conditions[?(@.type=="Available")].status}')" True
done
check "ESO version" \
  "$(k -n external-secrets get deploy external-secrets -o jsonpath='{.spec.template.spec.containers[0].image}')" \
  "$(pin externalSecrets.images.externalSecrets)"
check "ClusterSecretStore $STORE Ready" \
  "$(k get clustersecretstore "$STORE" -o jsonpath='{.status.conditions[?(@.type=="Ready")].status}')" True
check "PushSecret API version served" \
  "$(k get crd pushsecrets.external-secrets.io -o json | jq -r '[.spec.versions[]|select(.served).name]|join(",")')" v1alpha1

k create namespace "$NS" --dry-run=client -o yaml | k apply -f - >/dev/null

# (1) Vault -> ExternalSecret -> Secret (remote key relative to the store path adc/).
vault_root kv put "adc/$PULL_KEY" value="$TEXT_PULL" >/dev/null
k apply -f - >/dev/null <<YAML
apiVersion: external-secrets.io/v1
kind: ExternalSecret
metadata: {name: pull, namespace: $NS}
spec:
  refreshInterval: 1h
  secretStoreRef: {kind: ClusterSecretStore, name: $STORE}
  target: {name: pull}
  data:
  - secretKey: value
    remoteRef: {key: $PULL_KEY, property: value}
YAML
k -n "$NS" wait --for=condition=Ready externalsecret/pull --timeout=60s >/dev/null 2>&1
check "ExternalSecret materialises adc/smoke/pull-<rand>" \
  "$(k -n "$NS" get secret pull -o jsonpath='{.data.value}' 2>/dev/null | base64 -d)" "$TEXT_PULL"

# (2) Secret -> PushSecret (deletionPolicy Delete, 00 §21.2) -> Vault, then delete it.
k -n "$NS" create secret generic push-src --from-literal=value="$TEXT_PUSH" \
  --dry-run=client -o yaml | k apply -f - >/dev/null
k apply -f - >/dev/null <<YAML
apiVersion: external-secrets.io/v1alpha1
kind: PushSecret
metadata: {name: push, namespace: $NS}
spec:
  deletionPolicy: Delete
  updatePolicy: Replace
  refreshInterval: 10s
  secretStoreRefs: [{kind: ClusterSecretStore, name: $STORE}]
  selector: {secret: {name: push-src}}
  data:
  - match:
      secretKey: value
      remoteRef: {remoteKey: $PUSH_KEY, property: value}
YAML
k -n "$NS" wait --for=condition=Ready pushsecret/push --timeout=60s >/dev/null 2>&1
check "PushSecret Ready" "$(k -n "$NS" get pushsecret push -o jsonpath='{.status.conditions[?(@.type=="Ready")].status}')" True
check "PushSecret wrote adc/smoke/push-<rand>" "$(vault_root kv get -field=value "adc/$PUSH_KEY" 2>/dev/null)" "$TEXT_PUSH"
k -n "$NS" delete pushsecret push --wait=true --timeout=60s >/dev/null
for _ in $(seq 1 10); do
  vault_root kv metadata get "adc/$PUSH_KEY" >/dev/null 2>&1 || break
  sleep 1
done
check "PushSecret deletion removed adc/smoke/push-<rand> (data and metadata)" \
  "$(vault_root kv metadata get "adc/$PUSH_KEY" >/dev/null 2>&1 && echo present || echo gone)" gone

# (3) Audit device records ESO's role on those paths (basis of 07 IT-ESO-08).
check "audit log: role eso read adc/data/smoke/pull-<rand>" "$(eso_ops "adc/data/$PULL_KEY")" read
ops="$(eso_ops "adc/data/$PUSH_KEY")"
echo "INFO role eso operations on adc/data/smoke/push-<rand>: $ops"
check "audit log: role eso wrote and deleted adc/data/smoke/push-<rand>" \
  "$([[ " $ops " =~ \ (create|update)\  && " $ops " == *" delete "* ]] && echo yes)" yes
check "audit log: role eso deleted adc/metadata/smoke/push-<rand>" \
  "$(eso_ops "adc/metadata/$PUSH_KEY" | tr ' ' '\n' | grep -cx delete)" 1

if [ "${KEEP:-0}" != 1 ]; then
  k delete namespace "$NS" --wait=true --timeout=120s >/dev/null
  vault_root kv metadata delete "adc/$PULL_KEY" >/dev/null
  vault_root kv metadata delete "adc/$PUSH_KEY" >/dev/null 2>&1
  check "cleanup: no adc/smoke/*-<rand> entries left" \
    "$({ vault_root kv list -format=json adc/smoke 2>/dev/null || true; } | jq -s --arg r "$RAND" '[.[0][]? | select(endswith($r))] | length')" 0
  check "cleanup: namespace $NS gone" "$(k get ns "$NS" -o name 2>/dev/null)" ""
fi
if [ "$fails" -eq 0 ]; then echo "ALL PASS"; else echo "$fails FAILED"; exit 1; fi
