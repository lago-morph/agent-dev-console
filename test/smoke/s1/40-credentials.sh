#!/usr/bin/env bash
# S1 Credential values (docs/10 §6.2 S1; docs/08 AC-CRED-01, AC-PERM-23, AC-DEL-05; docs/07
# IT-ESO-01, -02): a value typed into the console reaches Vault through the PushSecret of the
# commit and a consumer's Secret through its ExternalSecret; no list or get response holds a
# value; display follows adminEdit; a changed value reaches Vault and the consumer through the
# force-sync bump (09 A-59, 00 §26.2 item 4); deleting the Credential deletes its Vault path.
# Vault is read through ESO only: a probe ExternalSecret in namespace adc-smoke-s1 (the smoke
# holds no Vault token). Values are compared by hash and never printed.
# shellcheck source=SCRIPTDIR/../lib.sh
. "$SMOKE_LIB"
# shellcheck source=SCRIPTDIR/../console.bash
. "$(dirname "$0")/../console.bash"

S="$(smoke_suffix)"
PROBE_NS=adc-smoke-s1
canary() { printf 'CANARY-%s-%s' "$1" "$(head -c16 /dev/urandom | od -An -tx1 | tr -d ' \n')"; }
h256() { sha256sum | cut -d' ' -f1; }
login alice
login bob

k get namespace "$PROBE_NS" >/dev/null 2>&1 || k create namespace "$PROBE_NS" >/dev/null
trap 'k delete namespace "$PROBE_NS" --ignore-not-found --wait=false >/dev/null; rm -rf "$SMOKE_JARS"' EXIT

write() { # <who> <METHOD> <path> <want> [<body>]
  head_commit "$1"
  api "$1" "$2" "$3" "${5:-}"
  expect_status "$4" "$1 $2 $3" || { echo "$API_BODY" | sed 's/CANARY-[A-Za-z0-9-]*/CANARY-.../g' >&2; return 1; }
}

# probe <name> <remote key>: a probe ExternalSecret <name> that reads <remote key>, property value.
probe() {
  k apply -f - >/dev/null <<EOF
apiVersion: external-secrets.io/v1
kind: ExternalSecret
metadata: {name: $1, namespace: $PROBE_NS}
spec:
  refreshInterval: 5s
  secretStoreRef: {kind: ClusterSecretStore, name: platform-store}
  target: {name: $1}
  data:
    - secretKey: value
      remoteRef: {key: $2, property: value}
EOF
}
secret_hash() { # <namespace> <secret>: hash of its key "value", empty if missing
  k -n "$1" get secret "$2" -o jsonpath='{.data.value}' 2>/dev/null | base64 -d | h256
}
has_hash() { [ "$(secret_hash "$1" "$2")" = "$3" ]; }

# ---- AC-CRED-01: at-cred (adminEdit, the kind's default) and dev (adminEdit unset) -------------
v_at="$(canary s1at)"; v_dev="$(canary s1dev)"; v_dev2="$(canary s1dev2)"
write alice POST /api/v1/credentials 201 \
  "{\"metadata\":{\"name\":\"at-$S\"},\"spec\":{\"type\":\"bearer-token\"},\"value\":{\"data\":\"$v_at\"}}"
write alice POST /api/v1/credentials 201 \
  "{\"metadata\":{\"name\":\"dev-$S\"},\"flags\":{\"adminEdit\":false},\"spec\":{\"type\":\"bearer-token\"},\"value\":{\"data\":\"$v_dev\"}}"
# A consumer of dev: an Endpoint whose ExternalSecret materialises the value (IT-ESO-02).
write alice POST /api/v1/endpoints 201 \
  "{\"metadata\":{\"name\":\"ep-$S\"},\"spec\":{\"type\":\"bearer-token\",\"credentialRef\":{\"name\":\"dev-$S\"}}}"
head="$API_COMMIT"

dir="$(gitops_sync)"
git -C "$dir" checkout --quiet --detach "$head"
ids=()
for n in "at-$S" "dev-$S"; do
  f="$(grep -l -x "    console.adc.dev/name: $n" "$dir"/console/credentials/*.yaml | head -1)"
  id="$(basename "$f" .yaml)"; ids+=("$id")
  # The Credential's ConfigMap holds a reference, not the value; one PushSecret with Delete.
  if grep -q 'CANARY-' "$f"; then echo "the ConfigMap of $n holds a value" >&2; exit 1; fi
  ps="$dir/console/generated/$NAMESPACE/pushsecret/adc-push-$id.yaml"
  got="$(yaml_json <"$ps" | jq -c '[.spec.deletionPolicy, (.spec.data | length), .spec.data[0].match.remoteRef.property]')"
  [ "$got" = '["Delete",1,"value"]' ] || { echo "$ps: got $got, want [\"Delete\",1,\"value\"]" >&2; exit 1; }
done
key_at="$(yaml_json <"$dir/console/generated/$NAMESPACE/pushsecret/adc-push-${ids[0]}.yaml" | jq -r .spec.data[0].match.remoteRef.remoteKey)"
key_dev="$(yaml_json <"$dir/console/generated/$NAMESPACE/pushsecret/adc-push-${ids[1]}.yaml" | jq -r .spec.data[0].match.remoteRef.remoteKey)"
[ "$key_at" != "$key_dev" ] || { echo "two Credentials share the Vault path $key_at" >&2; exit 1; }

# No list or get response holds a value.
for who in alice bob; do
  for p in /api/v1/credentials "/api/v1/credentials/at-$S" "/api/v1/credentials/dev-$S" "/api/v1/credentials/dev-$S/value"; do
    BASE='' api "$who" GET "$p"
    expect_status 200 "$who GET $p"
    if grep -q 'CANARY-' <<<"$API_BODY"; then echo "$who GET $p returned a value" >&2; exit 1; fi
  done
done

# After the sync: the value is in Vault at the Credential's own path, and in the consumer's Secret.
wait_synced "$head"
probe "at-$S" "$key_at"; probe "dev-$S" "$key_dev"
wait_until 120 has_hash "$PROBE_NS" "at-$S" "$(printf %s "$v_at" | h256)" \
  || { echo "Vault $key_at does not hold at-$S's value (probe ExternalSecret)" >&2; exit 1; }
wait_until 120 has_hash "$PROBE_NS" "dev-$S" "$(printf %s "$v_dev" | h256)" \
  || { echo "Vault $key_dev does not hold dev-$S's value (probe ExternalSecret)" >&2; exit 1; }
wait_until 120 has_hash "$NAMESPACE" "adc-cred-dev-$S" "$(printf %s "$v_dev" | h256)" \
  || { echo "the consumer Secret $NAMESPACE/adc-cred-dev-$S does not hold dev-$S's value" >&2; exit 1; }

# ---- AC-PERM-23: display follows adminEdit ---------------------------------------------------
display() { # <who> <credential> <want status> [<want value>]
  BASE='' api "$1" POST "/api/v1/credentials/$2/value:display"
  expect_status "$3" "$1 displays $2"
  if [ -n "${4:-}" ] && [ "$(jq -j .value <<<"$API_BODY" | h256)" != "$(printf %s "$4" | h256)" ]; then
    echo "$1 displays $2: not the current value" >&2; return 1
  fi
}
display alice "at-$S" 200 "$v_at"
display alice "dev-$S" 200 "$v_dev"
display bob "dev-$S" 200 "$v_dev"
display bob "at-$S" 403
[ "$(jq -r '.violations[0].reason // empty' <<<"$API_BODY")" = credentialValue ] \
  || { echo "bob displays at-$S: want reason credentialValue" >&2; exit 1; }

# ---- a changed value reaches Vault and the consumer (force-sync bump) --------------------------
write alice PUT "/api/v1/credentials/dev-$S/value" 200 "{\"data\":\"$v_dev2\"}"
wait_synced "$API_COMMIT"
wait_until 120 has_hash "$PROBE_NS" "dev-$S" "$(printf %s "$v_dev2" | h256)" \
  || { echo "Vault $key_dev does not hold dev-$S's new value" >&2; exit 1; }
wait_until 120 has_hash "$NAMESPACE" "adc-cred-dev-$S" "$(printf %s "$v_dev2" | h256)" \
  || { echo "the consumer Secret adc-cred-dev-$S does not hold dev-$S's new value" >&2; exit 1; }
display bob "dev-$S" 200 "$v_dev2"

# ---- AC-DEL-05: deleting a Credential deletes its Vault path -----------------------------------
write alice PUT "/api/v1/endpoints/ep-$S" 200 "{\"metadata\":{\"name\":\"ep-$S\"},\"spec\":{\"type\":\"open\"}}"
write alice DELETE "/api/v1/endpoints/ep-$S" 200
write alice DELETE "/api/v1/credentials/at-$S" 200
write alice DELETE "/api/v1/credentials/dev-$S" 200
wait_synced "$API_COMMIT"
for id in "${ids[@]}"; do
  gone_ps() { [ -z "$(k -n "$NAMESPACE" get pushsecret "adc-push-$1" secret "adc-push-$1" --ignore-not-found -o name)" ]; }
  wait_until 120 gone_ps "$id" || { echo "PushSecret or Secret adc-push-$id still exists" >&2; exit 1; }
done
# A new probe of each path: ESO reports that the Vault path does not exist.
k -n "$PROBE_NS" delete externalsecret --all >/dev/null
since="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
probe "gone-at-$S" "$key_at"; probe "gone-dev-$S" "$key_dev"
missing() { # <probe>: ESO logged "Secret does not exist" for it
  k -n external-secrets logs deploy/external-secrets --since-time="$since" 2>/dev/null \
    | grep -F "\"name\":\"$1\"" | grep -F 'Secret does not exist' >/dev/null
}
for p in "gone-at-$S" "gone-dev-$S"; do
  wait_until 60 missing "$p" || { echo "ESO did not report the Vault path of probe $p as missing" >&2; exit 1; }
done
