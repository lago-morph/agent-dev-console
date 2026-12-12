#!/usr/bin/env bash
# Smoke test of ESO + adc-store (Vault KV v2). Prints PASS/FAIL per check; exit 1 on any FAIL.
# Uses only non-secret test text; creates namespace adc-smoke-eso and Vault entries under
# adc/smoke/ and removes them at the end. KEEP=1 keeps them for inspection.
. "$(dirname "$0")/../../lib.sh"
set +e
NS="adc-smoke-eso"
RAND="$(head -c4 /dev/urandom | od -An -tx1 | tr -d ' \n')"
PUSH_KEY="smoke/push-${RAND}"
TEXT_PULL="eso-smoke-pull-${RAND}"
TEXT_PUSH="eso-smoke-push-${RAND}"
fails=0
check() { if [ "$2" = "$3" ]; then echo "PASS $1"; else echo "FAIL $1 (got '$2', want '$3')"; fails=$((fails+1)); fi; }
audit() { k -n vault exec vault-0 -- sh -c "cat /vault/data/audit/vault-audit.log" 2>/dev/null; }

check "ClusterSecretStore adc-store Ready" \
  "$(k get clustersecretstore adc-store -o jsonpath='{.status.conditions[?(@.type=="Ready")].status}')" True
check "PushSecret API version served" \
  "$(k get crd pushsecrets.external-secrets.io -o json | jq -r '[.spec.versions[]|select(.served).name]|join(",")')" v1alpha1

k create namespace "$NS" --dry-run=client -o yaml | k apply -f - >/dev/null

# (1) Vault -> ExternalSecret -> Secret, with the key relative to the store path and with the
# store path as prefix (06 §3.1.1 writes remote keys as adc/credentials/<id>).
vault_root kv put adc/smoke/x value="$TEXT_PULL" >/dev/null
for name in pull-rel pull-abs; do
  key=smoke/x; [ "$name" = pull-abs ] && key=adc/smoke/x
  k apply -f - >/dev/null <<YAML
apiVersion: external-secrets.io/v1
kind: ExternalSecret
metadata: {name: $name, namespace: $NS}
spec:
  secretStoreRef: {kind: ClusterSecretStore, name: adc-store}
  target: {name: $name}
  data:
  - secretKey: value
    remoteRef: {key: $key, property: value}
YAML
done
for name in pull-rel pull-abs; do
  k -n "$NS" wait --for=condition=Ready "externalsecret/$name" --timeout=60s >/dev/null 2>&1
  check "ExternalSecret $name materialises adc/smoke/x" \
    "$(k -n "$NS" get secret "$name" -o jsonpath='{.data.value}' 2>/dev/null | base64 -d)" "$TEXT_PULL"
done

# (2) Secret -> PushSecret (deletionPolicy Delete, one entry, property value) -> Vault.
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
  secretStoreRefs: [{kind: ClusterSecretStore, name: adc-store}]
  selector: {secret: {name: push-src}}
  data:
  - match:
      secretKey: value
      remoteRef: {remoteKey: $PUSH_KEY, property: value}
YAML
k -n "$NS" wait --for=condition=Ready pushsecret/push --timeout=60s >/dev/null 2>&1
check "PushSecret Ready" "$(k -n "$NS" get pushsecret push -o jsonpath='{.status.conditions[?(@.type=="Ready")].status}')" True
check "PushSecret wrote adc/$PUSH_KEY" "$(vault_root kv get -field=value "adc/$PUSH_KEY" 2>/dev/null)" "$TEXT_PUSH"
meta="$(vault_root kv metadata get -format=json "adc/$PUSH_KEY" 2>/dev/null)"
echo "INFO  custom_metadata on the pushed entry: $(jq -c '.data.custom_metadata' <<<"$meta")"
echo "INFO  finalizers on the PushSecret: $(k -n "$NS" get pushsecret push -o jsonpath='{.metadata.finalizers}')"

# Deleting the PushSecret: does ESO remove the entry, and how (KV v2 soft delete or metadata)?
k -n "$NS" delete pushsecret push --wait=true --timeout=60s >/dev/null
sleep 3
meta="$(vault_root kv metadata get -format=json "adc/$PUSH_KEY" 2>/dev/null)"
if [ -z "$meta" ]; then
  check "PushSecret delete removed adc/$PUSH_KEY (metadata gone: all versions)" gone gone
else
  echo "INFO  after delete, metadata: $(jq -c '{current: .data.current_version, versions: (.data.versions|map_values({deletion_time,destroyed}))}' <<<"$meta")"
  check "PushSecret delete removed adc/$PUSH_KEY" present gone
fi
echo "INFO  Vault ops by role eso on adc/$PUSH_KEY (audit log): $(audit | jq -c --arg p "$PUSH_KEY" \
  'select(.type=="request" and (.request.path|endswith($p)) and .auth.metadata.role=="eso") | "\(.request.operation) \(.request.path)"' \
  | sort | uniq -c | tr -s ' \n' ' ')"

# (3) Audit device records ESO's reads with its identity (basis for 07 IT-ESO-08).
n="$(audit | jq -c 'select(.type=="request" and .request.path=="adc/data/smoke/x" and .auth.metadata.service_account_name=="external-secrets")' | wc -l)"
check "audit log has ESO (SA external-secrets) reads of adc/data/smoke/x" "$([ "$n" -gt 0 ] && echo yes)" yes

if [ "${KEEP:-0}" != 1 ]; then
  k delete namespace "$NS" --wait=false >/dev/null
  vault_root kv metadata delete adc/smoke/x >/dev/null
  vault_root kv metadata delete "adc/$PUSH_KEY" >/dev/null 2>&1
fi
[ "$fails" -eq 0 ] && echo "ALL PASS" || { echo "$fails FAILED"; exit 1; }
