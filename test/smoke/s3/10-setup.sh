#!/usr/bin/env bash
# S3 setup (docs/10 §6.2 S3; bead adc-80w.1): the fixture of fixture.bash exists in the console
# (created where missing, as alice), the four Endpoint Credentials get fresh canary values (kept
# in Secret adc-smoke-s3/s3-values), ArgoCD has synced the result, the Inbound Auth Proxy's
# routing table holds the routes of s3-w-s3-stub on s3-open, s3-bearer and s3-hook, and the
# Worker's page data lists an internal and an external URL per subscribed Endpoint
# (AC-INVOKE-13, URL part).
# shellcheck source=SCRIPTDIR/../lib.sh
. "$SMOKE_LIB"
# shellcheck source=SCRIPTDIR/../console.bash
. "$(dirname "$0")/../console.bash"
# shellcheck source=SCRIPTDIR/fixture.bash
. "$(dirname "$0")/fixture.bash"

login alice
login bob

# ensure <plural> <name> <create body>: POSTs <body> as alice if the object does not exist.
ensure() {
  BASE='' api alice GET "/api/v1/$1/$2"
  case "$API_STATUS" in
    200) return 0 ;;
    404) ;;
    *) echo "GET /api/v1/$1/$2: HTTP $API_STATUS" >&2; return 1 ;;
  esac
  head_commit alice
  api alice POST "/api/v1/$1" "$3"
  expect_status 201 "create $1/$2" || { sed 's/CANARY-[A-Za-z0-9_-]*/CANARY-.../g' <<<"$API_BODY" >&2; return 1; }
}

# ensure_spec <plural> <name> <jq filter on .spec>: if the filter is false for the object's spec
# (a fixture left changed by an earlier run, e.g. a disabled side), PUTs the spec merged with
# <patch JSON> (argument 4).
ensure_spec() {
  BASE='' api alice GET "/api/v1/$1/$2"
  expect_status 200 "GET /api/v1/$1/$2" || return 1
  jq -e ".spec | $3" <<<"$API_BODY" >/dev/null && return 0
  local spec="$API_BODY"
  head_commit alice
  api alice PUT "/api/v1/$1/$2" "$(jq -c --arg n "$2" --argjson p "$4" '{metadata: {name: $n}, spec: (.spec + $p)}' <<<"$spec")"
  expect_status 200 "restore $1/$2" || { echo "$API_BODY" >&2; return 1; }
}

hex() { head -c16 /dev/urandom | od -An -tx1 | tr -d ' \n'; }

VALS="$SMOKE_JARS/values"
mkdir -m 700 "$VALS"
# Fresh values: bearer tokens are canaries; a webhook secret is whsec_<base64 of a canary>
# (docs/08 §2.4, the format of the UI's Generate), so the canary scan finds it in base64 form.
for c in s3-bearer-tok s3-bearer2-tok; do printf 'CANARY-%s-%s' "$c" "$(hex)" >"$VALS/$c"; done
for c in s3-hook-sec s3-hook2-sec; do printf 'whsec_%s' "$(printf 'CANARY-%s-%s' "$c" "$(hex)" | base64 -w0)" >"$VALS/$c"; done

# value_body <credential>: {"data": <value>} for the API (built in a file, read by curl via jq).
value_body() { jq -Rsc '{data: .}' <"$VALS/$1"; }

ensure credentials s3-llm-key \
  "{\"metadata\":{\"name\":\"s3-llm-key\"},\"spec\":{\"type\":\"api-key\"},\"value\":{\"data\":\"CANARY-s3-llm-key-$(hex)\"}}"
for c in s3-bearer-tok s3-bearer2-tok s3-hook-sec s3-hook2-sec; do
  case "$c" in *-tok) t=bearer-token ;; *) t=webhook-shared-secret ;; esac
  ensure credentials "$c" \
    "$(jq -c --arg n "$c" --arg t "$t" --argjson v "$(value_body "$c")" '{metadata: {name: $n}, spec: {type: $t}, value: $v}' <<<'{}')"
  # Rotate on every run (also right after the create: one more value write, harmless): the
  # stored value is then the one of this run.
  head_commit alice
  api alice PUT "/api/v1/credentials/$c/value" "$(value_body "$c")"
  expect_status 200 "write the value of $c" || { echo "$API_BODY" | sed 's/CANARY-[A-Za-z0-9_-]*/CANARY-.../g' >&2; exit 1; }
done
ensure models "$S3_MODEL" \
  "{\"metadata\":{\"name\":\"$S3_MODEL\"},\"spec\":{\"provider\":\"anthropic\",\"modelId\":\"claude-haiku-5-5\",\"baseUrl\":\"https://stub-llm.adc-stubs.svc.cluster.local:8443\",\"credentialRef\":{\"name\":\"s3-llm-key\"},\"fields\":{\"maxTokens\":1024}}}"
# The agent sandbox's resolver has no cluster search path: the full name (as S2, adc-2zg.1).
ensure_spec models "$S3_MODEL" '.baseUrl == "https://stub-llm.adc-stubs.svc.cluster.local:8443"' \
  '{"baseUrl":"https://stub-llm.adc-stubs.svc.cluster.local:8443"}'
ensure endpoints s3-open '{"metadata":{"name":"s3-open"},"spec":{"type":"open","internal":true,"external":true}}'
for e in bearer bearer2 hook hook2; do
  case "$e" in bearer*) t=bearer-token c="s3-$e-tok" ;; *) t=webhook c="s3-$e-sec" ;; esac
  ensure endpoints "s3-$e" "{\"metadata\":{\"name\":\"s3-$e\"},\"spec\":{\"type\":\"$t\",\"credentialRef\":{\"name\":\"$c\"},\"internal\":true,\"external\":true}}"
done
for e in open bearer bearer2 hook hook2; do
  ensure_spec endpoints "s3-$e" '.internal == true and .external == true' '{"internal":true,"external":true}'
done
ensure workers "$S3_WORKER" \
  "{\"metadata\":{\"name\":\"$S3_WORKER\"},\"spec\":{\"systemPrompt\":[{\"text\":\"You are the S3 smoke agent.\"}],\"modelRefs\":[{\"name\":\"$S3_MODEL\"}],\"endpointRefs\":[{\"name\":\"s3-open\"},{\"name\":\"s3-bearer\"},{\"name\":\"s3-hook\"}]}}"
ensure_spec workers "$S3_WORKER" '[.endpointRefs[].name] | sort == ["s3-bearer","s3-hook","s3-open"]' \
  '{"endpointRefs":[{"name":"s3-open"},{"name":"s3-bearer"},{"name":"s3-hook"}]}'

# The values of this run, for the later checks.
k get namespace "$S3_NS" >/dev/null 2>&1 || k create namespace "$S3_NS" >/dev/null
k -n "$S3_NS" create secret generic "$S3_VALUES" --from-file="$VALS" --dry-run=client -o yaml | k apply -f - >/dev/null

head_commit alice
wait_synced "$BASE"

# The proxy's routing table (ConfigMap adc-inbound-routes, mounted in the proxy) has the three
# routes of s3-w-s3-stub and the five Endpoints on both sides.
routes_ok() {
  local t e
  t="$(k -n "$NAMESPACE" get configmap adc-inbound-routes -o jsonpath='{.data.routes\.yaml}')" || return 1
  for e in s3-open s3-bearer s3-hook; do
    grep -q "$e" <<<"$t" || return 1
  done
  grep -q "$S3_AGENT" <<<"$t"
}
wait_until 120 routes_ok || { echo "routing table: $(k -n "$NAMESPACE" get configmap adc-inbound-routes -o jsonpath='{.data.routes\.yaml}')" >&2; exit 1; }

s3_urls
echo "internal base $BASE_INT, external base $BASE_EXT"
want_int="$BASE_INT/s3-bearer/$S3_AGENT"
[ "$URL_INT_BEARER" = "$want_int" ] || { echo "internal URL on s3-bearer: got $URL_INT_BEARER, want $want_int" >&2; exit 1; }
modes="$(jq -c --arg a "$S3_AGENT" '[.runtimeAgents[] | select(.name == $a) | .endpointUrls[] | {(.endpoint): (.modes | sort)}] | add' <<<"$S3_URLS_JSON")"
want_modes='{"s3-open":["async","sync","sync-streaming"],"s3-bearer":["async","sync","sync-streaming"],"s3-hook":["async"]}'
[ "$(jq -S . <<<"$modes")" = "$(jq -S . <<<"$want_modes")" ] || { echo "modes: got $modes, want $want_modes" >&2; exit 1; }
