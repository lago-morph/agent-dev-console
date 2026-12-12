#!/usr/bin/env bash
# SP-24 (bead adc-6qj.19): ESO PushSecret -> Vault KV v2 (adc-store) create / update / status /
# delete semantics, incl. the undocumented edge cases. Idempotent: wipes its own namespace
# objects and Vault paths adc/spikes/sp24/* first. Prints PASS / FAIL / OBSERVED per case.
# Usage: ./run.sh [case ...]   (default: all cases; KEEP=1 keeps objects at the end)
#        . ./run.sh            (source: helpers only, for ad-hoc probes)
# Only test strings (sp24-*) are used as values; no real secret is read or printed.
HERE_SP="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
. "$HERE_SP/../../../deploy/dev-cluster/lib.sh"
set +e
NS=spike-sp24
VP=adc/spikes/sp24          # Vault path prefix (KV v2 mount adc)
fails=0
T0=$(date +%s)

now() { date +%s.%N; }
el()  { awk -v a="$1" -v b="$(now)" 'BEGIN{printf "%.1fs", b-a}'; }
pass() { echo "PASS     $*"; }
fail() { echo "FAIL     $*"; fails=$((fails+1)); }
obs()  { echo "OBSERVED $*"; }
info() { echo "         $*"; }
check() { if [ "$2" = "$3" ]; then pass "$1"; else fail "$1 (got '$2', want '$3')"; fi; }

# Vault helpers (root token via lib.sh, never printed). $1 = path below adc/spikes/sp24/.
vval()  { vault_root kv get -format=json "$VP/$1" 2>/dev/null | jq -r '.data.data.value // empty'; }
vdata() { vault_root kv get -format=json "$VP/$1" 2>/dev/null | jq -c '.data.data // empty'; }
vmeta() { vault_root kv metadata get -format=json "$VP/$1" 2>/dev/null; }
vsum()  { local m; m="$(vmeta "$1")"; [ -z "$m" ] && { echo "absent(no metadata)"; return; }
          jq -c '{cur:.data.current_version,cm:.data.custom_metadata,
                  v:(.data.versions|to_entries|map({(.key):(if .value.destroyed then "destroyed" elif .value.deletion_time!="" then "soft-deleted" else "live" end)})|add)}' <<<"$m"; }
vcur()  { vmeta "$1" | jq -r '.data.current_version // "none"'; }
vput()  { vault_root kv put "$VP/$1" "${@:2}" >/dev/null; }          # out-of-band write as root
vwipe() { vault_root kv metadata delete "$VP/$1" >/dev/null 2>&1; }

audit_mark() { k -n vault exec vault-0 -- sh -c 'wc -l < /vault/data/audit/vault-audit.log' | tr -d ' '; }
# ESO (role eso) requests on $2 since audit line $1, as "op path" counts.
audit_ops() { k -n vault exec vault-0 -- sh -c "tail -n +$(( $1 + 1 )) /vault/data/audit/vault-audit.log" \
  | jq -r --arg p "spikes/sp24/$2" 'select(.type=="request" and .auth.metadata.role=="eso" and (.request.path|endswith($p)))
      | "\(.request.operation) \(.request.path|sub("/spikes/sp24/.*";""))"' | sort | uniq -c | awk '{printf "%s %s x%s; ", $2, $3, $1}'; }

secret() { # secret NAME VALUE
  k -n $NS create secret generic "$1" --from-literal=value="$2" --dry-run=client -o yaml | k apply -f - >/dev/null; }
ps() { # ps NAME KEY [STORE] [extra spec yaml lines...]  -> generated shape (06 §3.1.1)
  local name=$1 key=$2 store=${3:-adc-store}; shift 3 2>/dev/null || shift $#
  { cat <<YAML
apiVersion: external-secrets.io/v1alpha1
kind: PushSecret
metadata: {name: $name, namespace: $NS}
spec:
  deletionPolicy: ${DP:-Delete}
  updatePolicy: ${UP:-Replace}
  secretStoreRefs: [{kind: ClusterSecretStore, name: $store}]
  selector: {secret: {name: $name}}
  data:
  - match:
      secretKey: value
      remoteRef: {remoteKey: adc/spikes/sp24/$key, property: value}
YAML
    for l in "$@"; do echo "  $l"; done; } | k apply -f - >/dev/null; }
psget()  { k -n $NS get pushsecret "$1" -o json 2>/dev/null; }
pscond() { psget "$1" | jq -c '[.status.conditions[]?|{type,status,reason,message}]'; }
psready(){ psget "$1" | jq -r '.status.conditions[]?|select(.type=="Ready")|.status'; }
psstat() { psget "$1" | jq -c '{fin:.metadata.finalizers,gen:.metadata.generation,status:(.status|del(.conditions[]?.lastTransitionTime))}'; }
psev()   { k -n $NS get events --field-selector involvedObject.kind=PushSecret,involvedObject.name="$1" \
             -o json | jq -r '.items|sort_by(.lastTimestamp)[]|"\(.type) \(.reason) x\(.count): \(.message|.[0:160])"'; }
# wait_for TIMEOUT_S CMD... : until CMD's output is non-empty and CMD returns 0
wait_val() { local t=$1 want=$2; shift 2; local i=0; while [ $i -lt $((t*2)) ]; do
  [ "$("$@")" = "$want" ] && return 0; sleep 0.5; i=$((i+1)); done; return 1; }
psgone() { ! k -n $NS get pushsecret "$1" >/dev/null 2>&1; }
wait_gone() { local t=$1; shift; local i=0; while [ $i -lt $((t*2)) ]; do psgone "$1" && return 0; sleep 0.5; i=$((i+1)); done; return 1; }
bump() { k -n $NS annotate pushsecret "$1" adc.dev/value-version="$(date +%s%N)" --overwrite >/dev/null; }  # what a value-version annotation in the manifest would do
rmps() { k -n $NS delete pushsecret "$1" --ignore-not-found --wait=false >/dev/null 2>&1; }

setup() {
  [ "$(k get ns $NS -o jsonpath='{.status.phase}' 2>/dev/null)" = Terminating ] && k wait --for=delete ns/$NS --timeout=180s >/dev/null
  k apply -f "$HERE_SP/manifests/00-namespace.yaml" >/dev/null
  # clean leftovers from an earlier run (our objects only)
  for p in $(k -n $NS get pushsecret -o name 2>/dev/null); do
    k -n $NS patch "$p" --type=merge -p '{"metadata":{"finalizers":null}}' >/dev/null 2>&1; k -n $NS delete "$p" --wait=false >/dev/null 2>&1; done
  k -n $NS delete secret -l spike!=keep --ignore-not-found >/dev/null 2>&1
  k apply -f "$HERE_SP/manifests/10-flaky-store.yaml" >/dev/null
  k -n $NS patch svc sp24-vault --type=merge -p '{"spec":{"externalName":"vault.vault.svc.cluster.local"}}' >/dev/null
  for p in $(vault_root kv list -format=json $VP 2>/dev/null | jq -r '.[]'); do vwipe "$p"; done
  k wait --for=condition=Ready clustersecretstore/sp24-flaky --timeout=60s >/dev/null 2>&1
}
cleanup() {
  for p in $(k -n $NS get pushsecret -o name 2>/dev/null); do
    k -n $NS patch "$p" --type=merge -p '{"metadata":{"finalizers":null}}' >/dev/null 2>&1; done
  k delete clustersecretstore sp24-flaky --ignore-not-found >/dev/null
  k delete namespace $NS --ignore-not-found --wait=false >/dev/null
  for p in $(vault_root kv list -format=json $VP 2>/dev/null | jq -r '.[]'); do vwipe "$p"; done
}

# ---------------------------------------------------------------- cases
c01_create() { echo "== c01 create (generated shape, default refreshInterval 1h)"
  local m t; m=$(audit_mark); secret c01 sp24-c01-v1; t=$(now); ps c01 c01
  wait_val 90 sp24-c01-v1 vval c01 && pass "c01 Vault $VP/c01 property value written ($(el $t) after apply)" || fail "c01 value not in Vault"
  wait_val 60 True psready c01 && obs "c01 Ready=True $(el $t) after apply" || fail "c01 not Ready"
  check "c01 KV v2 current_version" "$(vcur c01)" 1
  check "c01 entry holds only property value" "$(vdata c01 | jq -r 'keys|join(",")')" value
  obs "c01 vault: $(vsum c01)"
  obs "c01 pushsecret: $(psstat c01)"
  obs "c01 events: $(psev c01 | tr '\n' '|')"
  obs "c01 ESO Vault ops: $(audit_ops $m c01)"; }

c02_update() { echo "== c02 update the source Secret (c01, default refreshInterval 1h)"
  local m t rv; m=$(audit_mark); rv=$(psget c01 | jq -r .status.syncedResourceVersion)
  secret c01 sp24-c01-v2; k -n $NS label secret c01 sp24-touch=1 --overwrite >/dev/null; t=$(now)
  if wait_val 45 sp24-c01-v2 vval c01; then obs "c02 Secret change pushed $(el $t) after the Secret update"
  else obs "c02 Secret change (value + Secret label) NOT pushed within 45s: ESO does not watch the source Secret; value=$(vval c01) version=$(vcur c01) syncedResourceVersion unchanged=$([ "$(psget c01 | jq -r .status.syncedResourceVersion)" = "$rv" ] && echo yes || echo no); ESO ops: $(audit_ops $m c01)"; fi
  k -n $NS annotate pushsecret c01 adc.dev/value-version=2 --overwrite >/dev/null; t=$(now)
  wait_val 30 sp24-c01-v2 vval c01 && pass "c02 annotation change on the PushSecret pushes the new value ($(el $t))" || fail "c02 annotation bump did not push"
  check "c02 new KV version" "$(vcur c01)" 2
  check "c02 version 1 still readable" "$(vault_root kv get -version=1 -field=value $VP/c01 2>/dev/null)" sp24-c01-v1
  obs "c02 vault: $(vsum c01)"
  obs "c02 syncedResourceVersion $rv -> $(psget c01 | jq -r .status.syncedResourceVersion) (generation-hash of PushSecret labels+annotations)"
  obs "c02 ESO Vault ops (whole case): $(audit_ops $m c01)"
  m=$(audit_mark); k -n $NS annotate pushsecret c01 adc.dev/value-version=3 --overwrite >/dev/null; sleep 5
  obs "c02 re-push with unchanged value: version $(vcur c01); ESO ops: $(audit_ops $m c01)"; }

c03_refresh() { echo "== c03 refreshInterval 5s, value unchanged: does every refresh write a version?"
  local m; secret c03 sp24-c03; ps c03 c03 adc-store "refreshInterval: 5s"
  wait_val 90 sp24-c03 vval c03 || fail "c03 not pushed"; m=$(audit_mark); sleep 30
  obs "c03 after 30s at 5s refresh: current_version=$(vcur c03); ESO ops: $(audit_ops $m c03)"; }

c04_drift() { echo "== c04 drift: value changed / deleted in Vault out of band"
  local t
  vput c03 value=sp24-oob; t=$(now)   # kv put keeps custom_metadata (managed-by)
  if wait_val 40 sp24-c03 vval c03; then obs "c04 refresh 5s: out-of-band value overwritten back $(el $t) later; $(vsum c03)"
  else obs "c04 refresh 5s: out-of-band value NOT restored within 40s (value=$(vval c03)); $(vsum c03)"; fi
  vault_root kv delete $VP/c03 >/dev/null; t=$(now)       # KV v2 soft delete of latest version
  if wait_val 40 sp24-c03 vval c03; then obs "c04 refresh 5s: after out-of-band soft delete re-pushed $(el $t) later; $(vsum c03)"
  else obs "c04 refresh 5s: soft-deleted entry NOT re-pushed within 40s; $(vsum c03)"; fi
  vwipe c03; t=$(now)                                       # metadata delete (all versions)
  if wait_val 40 sp24-c03 vval c03; then obs "c04 refresh 5s: after out-of-band metadata delete re-created $(el $t) later; $(vsum c03)"
  else obs "c04 refresh 5s: metadata-deleted entry NOT re-created within 40s; $(vsum c03)"; fi
  vput c01 value=sp24-oob; t=$(now)
  if wait_val 40 sp24-c01-v2 vval c01; then obs "c04 default refresh 1h: out-of-band value overwritten back $(el $t) later"
  else obs "c04 default refresh 1h: out-of-band value stays for >=40s (value=$(vval c01)) until next refresh/Secret change; Ready=$(psready c01)"; fi
  vput c01 value=sp24-oob other=sp24-x; sleep 1   # foreign property added to the managed entry
  secret c01 sp24-c01-v3; bump c01
  wait_val 60 sp24-c01-v3 vval c01; obs "c04 property added out of band, then Secret change: entry data keys=$(vdata c01 | jq -c 'keys')"
  rmps c03; }

c05_foreign() { echo "== c05 pre-existing entry not written by ESO (no managed-by marker)"
  vput c05 value=sp24-foreign; secret c05 sp24-c05; ps c05 c05; sleep 20
  obs "c05 Replace onto foreign entry: value=$(vval c05) $(vsum c05); Ready=$(psready c05); cond=$(pscond c05)"
  obs "c05 events: $(psev c05 | tr '\n' '|')"
  rmps c05; wait_gone 30 c05; obs "c05 after deleting that PushSecret (Delete policy): $(vsum c05)"
  echo "== c05b updatePolicy IfNotExists"
  vwipe c05b; secret c05b sp24-c05b-v1; UP=IfNotExists ps c05b c05b
  wait_val 60 sp24-c05b-v1 vval c05b && pass "c05b IfNotExists creates a missing entry" || fail "c05b IfNotExists did not create"
  secret c05b sp24-c05b-v2; bump c05b; sleep 20
  obs "c05b IfNotExists + Secret change: value=$(vval c05b) $(vsum c05b); Ready=$(psready c05b); cond=$(pscond c05b)"
  vput c05c value=sp24-foreign; secret c05c sp24-c05c; UP=IfNotExists ps c05c c05c; sleep 20
  obs "c05c IfNotExists onto foreign entry: value=$(vval c05c) $(vsum c05c); Ready=$(psready c05c); cond=$(pscond c05c)"
  rmps c05b; rmps c05c; wait_gone 30 c05b; wait_gone 30 c05c
  obs "c05b/c05c after delete: c05b $(vsum c05b); c05c $(vsum c05c)"; }

c06_delete_secret_present() { echo "== c06 delete PushSecret, source Secret present"
  local m t; secret c06 sp24-c06; ps c06 c06; wait_val 90 sp24-c06 vval c06 || fail "c06 not pushed"
  check "c06 finalizer" "$(psget c06 | jq -r '.metadata.finalizers|join(",")')" pushsecret.externalsecrets.io/finalizer
  m=$(audit_mark); t=$(now); rmps c06
  wait_gone 60 c06 && obs "c06 PushSecret gone $(el $t) after delete" || fail "c06 PushSecret not gone"
  wait_val 30 "absent(no metadata)" vsum c06; check "c06 Vault entry fully deleted (metadata + all versions)" "$(vsum c06)" "absent(no metadata)"
  obs "c06 ESO Vault ops: $(audit_ops $m c06)"; }

c07_recreate() { echo "== c07 recreate PushSecret with the same key after delete"
  secret c06 sp24-c06-again; ps c06 c06; wait_val 90 sp24-c06-again vval c06 && pass "c07 recreated entry written" || fail "c07 not re-written"
  obs "c07 vault: $(vsum c06)  (new entry starts at version 1, old versions not kept)"
  rmps c06; wait_gone 60 c06; }

c08_secret_first() { echo "== c08 delete the source Secret first, then the PushSecret"
  local m t r
  for r in "" 5s; do local n=c08${r:+r}
    secret $n sp24-$n; if [ -n "$r" ]; then ps $n $n adc-store "refreshInterval: $r"; else ps $n $n; fi
    wait_val 90 sp24-$n vval $n || fail "$n not pushed"
    m=$(audit_mark); k -n $NS delete secret $n >/dev/null; sleep 20
    obs "$n (refresh ${r:-1h}) 20s after Secret delete: Ready=$(psready $n) cond=$(pscond $n); vault $(vsum $n); ESO ops: $(audit_ops $m $n)"
    obs "$n events: $(psev $n | tr '\n' '|')"
    if [ -n "$r" ]; then secret $n sp24-$n-back; t=$(now)
      if wait_val 30 sp24-$n-back vval $n; then obs "$n Secret re-created after SourceDeleted: re-pushed $(el $t) later; Ready=$(psready $n); $(vsum $n)"
      else obs "$n Secret re-created after SourceDeleted: NOT re-pushed within 30s; cond=$(pscond $n); $(vsum $n)"
        bump $n; t=$(now)
        if wait_val 30 sp24-$n-back vval $n; then obs "$n ... then PushSecret annotation change: re-pushed $(el $t) later; Ready=$(psready $n)"
        else obs "$n ... PushSecret annotation change does not re-push either (30s); cond=$(pscond $n)"; fi; fi
      k -n $NS delete secret $n >/dev/null; sleep 12; fi
    m=$(audit_mark); t=$(now); rmps $n
    wait_gone 60 $n && obs "$n PushSecret gone $(el $t) after delete" || obs "$n PushSecret STILL present 60s after delete: $(psstat $n)"
    wait_val 20 "absent(no metadata)" vsum $n
    check "$n Vault entry deleted although the Secret was deleted first" "$(vsum $n)" "absent(no metadata)"
    obs "$n ESO Vault ops: $(audit_ops $m $n)"
  done; }

c09_simultaneous() { echo "== c09 Secret and PushSecret deleted in one request (prune-like), both orders"
  local t n
  for n in c09a c09b; do secret $n sp24-$n; ps $n $n; done
  wait_val 90 sp24-c09a vval c09a; wait_val 90 sp24-c09b vval c09b
  t=$(now)
  k -n $NS delete secret/c09a pushsecret/c09a --wait=false >/dev/null &
  k -n $NS delete pushsecret/c09b secret/c09b --wait=false >/dev/null &
  wait
  for n in c09a c09b; do
    wait_gone 60 $n || obs "$n PushSecret still present: $(psstat $n)"
    wait_val 20 "absent(no metadata)" vsum $n
    check "$n Vault entry deleted (simultaneous delete, order $([ $n = c09a ] && echo Secret,PushSecret || echo PushSecret,Secret))" "$(vsum $n)" "absent(no metadata)"
  done; obs "c09 both done $(el $t) after the delete requests"; }

c10_remove_entry() { echo "== c10 remove one spec.data entry (design avoids it; observe)"
  secret c10 sp24-c10
  ps c10 c10a adc-store "- match: {secretKey: value, remoteRef: {remoteKey: adc/spikes/sp24/c10b, property: value}}" \
                        "- match: {secretKey: value, remoteRef: {remoteKey: adc/spikes/sp24/c10a, property: other}}"
  wait_val 90 sp24-c10 vval c10b; sleep 3
  obs "c10 three entries: c10a data=$(vdata c10a) c10b data=$(vdata c10b); status: $(psget c10 | jq -c .status.syncedPushSecrets)"
  local m; m=$(audit_mark)
  k -n $NS get pushsecret c10 -o json | jq '.spec.data=[.spec.data[0]]' | k apply -f - >/dev/null; sleep 25
  obs "c10 after removing entries 2,3: c10a data=$(vdata c10a) $(vsum c10a); c10b $(vsum c10b); status: $(psget c10 | jq -c .status.syncedPushSecrets)"
  obs "c10 ESO ops c10a: $(audit_ops $m c10a) c10b: $(audit_ops $m c10b)"
  rmps c10; wait_gone 60 c10; obs "c10 after deleting the PushSecret: c10a $(vsum c10a); c10b $(vsum c10b)"; }

c11_policy_none() { echo "== c11 baseline deletionPolicy None"
  secret c11 sp24-c11; DP=None ps c11 c11; wait_val 90 sp24-c11 vval c11
  obs "c11 finalizers with None: $(psget c11 | jq -c .metadata.finalizers)"
  rmps c11; wait_gone 60 c11; sleep 5; obs "c11 after delete with None: $(vsum c11)"; }

c12_two_same_path() { echo "== c12 two PushSecrets target the same path/property (observe)"
  local m; secret c12a sp24-c12-A; secret c12b sp24-c12-B
  ps c12a c12 adc-store "refreshInterval: 5s"; ps c12b c12 adc-store "refreshInterval: 5s"
  sleep 10; m=$(audit_mark); sleep 30
  obs "c12 after 40s: value=$(vval c12) $(vsum c12); Ready a=$(psready c12a) b=$(psready c12b); ESO ops: $(audit_ops $m c12)"
  rmps c12a; wait_gone 60 c12a; obs "c12 right after deleting c12a: $(vsum c12)"; sleep 20
  obs "c12 20s later (c12b still exists, refresh 5s): value=$(vval c12) $(vsum c12); c12b cond=$(pscond c12b)"
  rmps c12b; wait_gone 60 c12b; obs "c12 after deleting c12b: $(vsum c12)"; }

c13_unreachable() { echo "== c13 Vault unreachable (own store sp24-flaky; Service sp24-vault repointed)"
  local t
  secret c13 sp24-c13-v1; ps c13 c13 sp24-flaky "refreshInterval: 10s"
  wait_val 90 sp24-c13-v1 vval c13 && pass "c13 pushed via sp24-flaky" || fail "c13 not pushed via sp24-flaky"
  k -n $NS patch svc sp24-vault --type=merge -p '{"spec":{"externalName":"sp24-nowhere.invalid"}}' >/dev/null
  secret c13 sp24-c13-v2; t=$(now)
  wait_val 90 False psready c13 && obs "c13 Ready=False $(el $t) after Secret change with Vault cut" || obs "c13 Ready stayed $(psready c13) for 90s with Vault cut"
  obs "c13 cond: $(pscond c13); vault value still $(vval c13)"
  obs "c13 events: $(psev c13 | tail -3 | tr '\n' '|')"
  obs "c13 store sp24-flaky: $(k get clustersecretstore sp24-flaky -o json | jq -c '[.status.conditions[]?|{type,status,reason}]')"
  secret c13b sp24-c13b; ps c13b c13b sp24-flaky; t=$(now); sleep 20
  obs "c13b created while cut (default refresh): Ready=$(psready c13b) cond=$(pscond c13b)"
  t=$(now); rmps c13; sleep 30
  if psgone c13; then obs "c13 delete while Vault cut: PushSecret GONE within 30s; vault $(vsum c13)"
  else obs "c13 delete while Vault cut: PushSecret stuck (deletionTimestamp set, finalizer kept): $(psstat c13)"; fi
  obs "c13 events: $(psev c13 | tail -2 | tr '\n' '|')"
  k -n $NS patch svc sp24-vault --type=merge -p '{"spec":{"externalName":"vault.vault.svc.cluster.local"}}' >/dev/null; t=$(now)
  wait_gone 180 c13 && obs "c13 after restoring Vault: PushSecret finalised $(el $t) later" || obs "c13 still stuck 180s after restore"
  wait_val 30 "absent(no metadata)" vsum c13; obs "c13 vault after restore: $(vsum c13)"
  if wait_val 180 sp24-c13b vval c13b; then obs "c13b (created while cut, default refresh 1h) pushed $(el $t) after restore; Ready=$(psready c13b)"
  else obs "c13b not pushed within 180s after restore; cond=$(pscond c13b)"; fi
  rmps c13b; wait_gone 60 c13b; }

c14_missing_secret() { echo "== c14 PushSecret created before its Secret"
  local t; ps c14 c14; sleep 10
  obs "c14 no Secret: Ready=$(psready c14) cond=$(pscond c14)"
  obs "c14 events: $(psev c14 | tr '\n' '|')"
  secret c14 sp24-c14; t=$(now)
  if wait_val 120 sp24-c14 vval c14; then obs "c14 pushed $(el $t) after the Secret was created"; else obs "c14 not pushed within 120s of Secret creation; cond=$(pscond c14)"; fi
  rmps c14; wait_gone 60 c14; }

ALL="c01_create c02_update c03_refresh c04_drift c05_foreign c06_delete_secret_present c07_recreate c08_secret_first c09_simultaneous c10_remove_entry c11_policy_none c12_two_same_path c13_unreachable c14_missing_secret"
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
echo "SP-24 run $(date -u +%FT%TZ); ESO $(k -n external-secrets get deploy external-secrets -o jsonpath='{.spec.template.spec.containers[0].image}')"
setup
for c in ${*:-$ALL}; do $c; done
rmps c01; wait_gone 60 c01
[ "${KEEP:-0}" = 1 ] || cleanup
echo "== done in $(( $(date +%s) - T0 ))s; $fails FAIL"
[ "$fails" -eq 0 ]
