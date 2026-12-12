#!/usr/bin/env bash
# Smoke test of Vault (bead adc-njl.7). Prints PASS/FAIL per check; exit 1 on any FAIL.
# Reads no secret value and prints none. Creates nothing.
# shellcheck source=SCRIPTDIR/../lib.sh
. "$(dirname "$0")/../lib.sh"
# shellcheck source=SCRIPTDIR/vault-lib.sh
. "$(dirname "$0")/vault-lib.sh"
DIR="$(cd "$(dirname "$0")" && pwd)"
set +e
fails=0
check() { if [ "$2" = "$3" ]; then echo "PASS $1"; else echo "FAIL $1 (got '$2', want '$3')"; fails=$((fails+1)); fi; }

status="$(vault_status)"
check "Vault initialised" "$(jq -r .initialized <<<"$status")" true
check "Vault unsealed" "$(jq -r .sealed <<<"$status")" false
check "Vault version" "$(jq -r .version <<<"$status")" "$(pin vault.version)"
check "pod $VAULT_POD Ready" \
  "$(k -n "$VAULT_NS" get pod "$VAULT_POD" -o jsonpath='{.status.conditions[?(@.type=="Ready")].status}')" True
check "storage raft on a bound PVC" \
  "$(jq -r .storage_type <<<"$status") $(k -n "$VAULT_NS" get pvc "data-$VAULT_POD" -o jsonpath='{.status.phase}')" "raft Bound"
check "Service vault is ClusterIP only (not exposed)" \
  "$(k -n "$VAULT_NS" get svc -o json | jq -r '[.items[].spec.type] | unique | join(",")')" ClusterIP
check "KV v2 engine at adc/" \
  "$(vault_root secrets list -format=json | jq -r '."adc/" | "\(.type) v\(.options.version)"')" "kv v2"
check "audit device file/ enabled" \
  "$(vault_root audit list -format=json | jq -r '."file/" | "\(.type) \(.options.file_path)"')" "file $VAULT_AUDIT_FILE"
check "audit log written" \
  "$(k -n "$VAULT_NS" exec "$VAULT_POD" -- sh -c "test -s $VAULT_AUDIT_FILE && echo yes")" yes
check "master secrets file mode (dir 700, file 600)" \
  "$(stat -c %a "$SECRETS_DIR") $(stat -c %a "$VAULT_KEYS_FILE")" "700 600"

# Re-running init.sh must leave the master secrets file alone (compared by hash, not printed).
before="$(sha256sum "$VAULT_KEYS_FILE" | cut -d' ' -f1)"
"$DIR/init.sh" 2>/dev/null; rc=$?
after="$(sha256sum "$VAULT_KEYS_FILE" | cut -d' ' -f1)"
check "init.sh re-run does not overwrite the master secrets file" \
  "$rc $([ "$before" = "$after" ] && echo unchanged || echo changed)" "0 unchanged"

if [ "$fails" -eq 0 ]; then echo "ALL PASS"; else echo "$fails FAILED"; exit 1; fi
