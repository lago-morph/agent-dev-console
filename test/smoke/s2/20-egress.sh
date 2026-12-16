#!/usr/bin/env bash
# S2 egress (docs/10 §6.2 S2; bead adc-2zg.2; owner decision A6, 00 §25): a Connection on
# echo-origin with two origins (credential per origin, 00 §31; bead adc-2l2.9): `echo` with one
# rule (/items, GET and POST) and a bearer Credential (in, name and format left to the API's
# defaults: header Authorization, "Bearer {{value}}"), and `plain`, the same stub on an explicit
# :443, with no rules and its own bearer Credential (a second canary). Worker A has the
# Connection, Worker B has none.
# - AC-EGRESS-01: A's GET /items/<x> and POST /items/<x> pass; echo-origin records the injected
#   Authorization: Bearer <canary>; what stub-llm received holds no canary.
# - AC-EGRESS-02: A's GET /secret/<x> and GET /itemsX<x> are refused (no origin record).
# - AC-EGRESS-04: A's direct call to the origin and to https://example.com/ are refused.
# - AC-EGRESS-07: B's call to A's Connection address is refused (no origin record).
# - AC-EGRESS-08: an Authorization: Bearer fake sent by the agent is replaced by the injected one;
#   the agent's environment holds no canary; no stub-llm record holds it.
# - Each origin its own credential (AC-EGRESS-09, 00 §31; bead adc-0ob.8): A's GET on origin
#   `plain` (no rules: default allow) passes; echo-origin records it with plain's credential
#   only, and every call on origin echo with echo's credential only, never the other's.
# Every object has a per-run suffix and is deleted.
# shellcheck source=SCRIPTDIR/../lib.sh
. "$SMOKE_LIB"
# shellcheck source=SCRIPTDIR/../console.bash
. "$(dirname "$0")/../console.bash"
# shellcheck source=SCRIPTDIR/../agent.bash
. "$(dirname "$0")/../agent.bash"

S="$(smoke_suffix)"
LLM_URL=https://stub-llm.adc-stubs.svc.cluster.local:8443
ORIGIN=https://echo-origin.adc-stubs.svc.cluster.local
TOKEN="CANARY-s2tok-$(head -c16 /dev/urandom | od -An -tx1 | tr -d ' \n')"
TOKEN2="CANARY-s2tok2-$(head -c16 /dev/urandom | od -An -tx1 | tr -d ' \n')"
C="s2c-$S"
WA="s2wa-$S"
WB="s2wb-$S"
M="s2m-$S"
A_AGENT="$WA-$M"
B_AGENT="$WB-$M"
# The agent-facing base URL of origin "echo" of the Connection (06 §2.3, A6).
BASE_URL="http://adc-egress-$C.$NAMESPACE.svc.cluster.local:8080/echo"
PLAIN_URL="http://adc-egress-$C.$NAMESPACE.svc.cluster.local:8080/plain"
login alice
login bob

write() { # <who> <METHOD> <path> <want> [<body>]
  head_commit "$1"
  api "$1" "$2" "$3" "${5:-}"
  expect_status "$4" "$1 $2 $3" || { echo "$API_BODY" >&2; return 1; }
}

# cleanup [strict]: as in 10-worker (in-use order, 00 §20.3).
CLEANED=''
cleanup() {
  [ -z "$CLEANED" ] || return 0
  [ "${1:-}" = strict ] || set +e
  for w in "$WA" "$WB"; do
    write bob PUT "/api/v1/workers/$w" 200 "{\"metadata\":{\"name\":\"$w\"},\"spec\":{}}"
    write bob DELETE "/api/v1/workers/$w" 200
  done
  write alice PUT "/api/v1/connections/$C" 200 \
    "{\"metadata\":{\"name\":\"$C\"},\"spec\":{\"egress\":{\"origins\":[{\"name\":\"echo\",\"origin\":\"$ORIGIN\"}]}}}"
  write alice DELETE "/api/v1/connections/$C" 200
  write alice PUT "/api/v1/models/$M" 200 \
    "{\"metadata\":{\"name\":\"$M\"},\"spec\":{\"provider\":\"anthropic\",\"modelId\":\"claude-haiku-5-5\",\"baseUrl\":\"$LLM_URL\",\"secretRef\":{\"name\":\"none\",\"key\":\"value\"}}}"
  write alice DELETE "/api/v1/models/$M" 200
  write alice DELETE "/api/v1/credentials/s2tok-$S" 200
  write alice DELETE "/api/v1/credentials/s2tok2-$S" 200
  write alice DELETE "/api/v1/credentials/s2key-$S" 200
  CLEANED=1
}
# shellcheck disable=SC2064 # the earlier trap is expanded now, on purpose
trap "cleanup >/dev/null; $(trap -p EXIT | sed -e "s/^trap -- '//" -e "s/' EXIT\$//")" EXIT

# ---- objects through the console ---------------------------------------------------------------
write alice POST /api/v1/credentials 201 \
  "{\"metadata\":{\"name\":\"s2key-$S\"},\"spec\":{\"type\":\"api-key\"},\"value\":{\"data\":\"CANARY-s2key-$(head -c16 /dev/urandom | od -An -tx1 | tr -d ' \n')\"}}"
write alice POST /api/v1/credentials 201 \
  "{\"metadata\":{\"name\":\"s2tok-$S\"},\"spec\":{\"type\":\"bearer-token\"},\"value\":{\"data\":\"$TOKEN\"}}"
write alice POST /api/v1/credentials 201 \
  "{\"metadata\":{\"name\":\"s2tok2-$S\"},\"spec\":{\"type\":\"bearer-token\"},\"value\":{\"data\":\"$TOKEN2\"}}"
write alice POST /api/v1/models 201 \
  "{\"metadata\":{\"name\":\"$M\"},\"spec\":{\"provider\":\"anthropic\",\"modelId\":\"claude-haiku-5-5\",\"baseUrl\":\"$LLM_URL\",\"credentialRef\":{\"name\":\"s2key-$S\"}}}"
write alice POST /api/v1/connections 201 \
  "{\"metadata\":{\"name\":\"$C\"},\"spec\":{\"egress\":{\"origins\":[{\"name\":\"echo\",\"origin\":\"$ORIGIN\",\"rules\":[{\"path\":\"/items\",\"methods\":[\"GET\",\"POST\"]}],\"credential\":{\"credentialRef\":{\"name\":\"s2tok-$S\"}}},{\"name\":\"plain\",\"origin\":\"$ORIGIN:443\",\"credential\":{\"credentialRef\":{\"name\":\"s2tok2-$S\"}}}]}}}"
write bob POST /api/v1/workers 201 \
  "{\"metadata\":{\"name\":\"$WA\"},\"spec\":{\"systemPrompt\":[{\"text\":\"S2 egress probe A.\"}],\"modelRefs\":[{\"name\":\"$M\"}],\"connectionRefs\":[{\"name\":\"$C\"}]}}"
write bob POST /api/v1/workers 201 \
  "{\"metadata\":{\"name\":\"$WB\"},\"spec\":{\"systemPrompt\":[{\"text\":\"S2 egress probe B.\"}],\"modelRefs\":[{\"name\":\"$M\"}]}}"
wait_synced "$API_COMMIT"
for a in "$A_AGENT" "$B_AGENT"; do
  wait_until 300 agent_ready "$a" || { k -n "$AGENT_NS" get agent "$a" -o yaml >&2 || true; exit 1; }
done

echo_since="$(stub_seq echo-origin)"
llm_since="$(stub_seq stub-llm)"
fail=0

# probe <agent> <want: allowed|refused> <METHOD> <base> <path> [<directive>]: one call through
# the agent's shell (stub-llm #script:http, or the directive given); the tool result is the HTTP
# status. "allowed" wants 200, "refused" anything else (the call fails inside the sandbox or at
# the gateway).
probe() {
  local agent="$1" want="$2" method="$3" base="$4" path="$5" code
  agent_ask "$agent" "${6:-#script:http $method $base $path}"
  code="$(grep -oE '[0-9]{3}' <<<"$AGENT_TEXT" | tail -1 || true)"
  case "$want:$code" in
    allowed:200) echo "ok   $agent $method $base$path -> $code" ;;
    allowed:*) echo "FAIL $agent $method $base$path -> '${code:-$AGENT_TEXT}', want 200" >&2; fail=1 ;;
    refused:200) echo "FAIL $agent $method $base$path -> 200, want refused" >&2; fail=1 ;;
    refused:*) echo "ok   $agent $method $base$path -> refused (${code:-no status})" ;;
  esac
}

# AC-EGRESS-01
probe "$A_AGENT" allowed GET "$BASE_URL" "/items/s2-$S-get"
probe "$A_AGENT" allowed POST "$BASE_URL" "/items/s2-$S-post"
# AC-EGRESS-08 (c)
probe "$A_AGENT" allowed GET "$BASE_URL" "/items/s2-$S-fake" \
  "#script:sh 'curl -s -o /dev/null -w %{http_code} -H \"Authorization: Bearer fake\" $BASE_URL/items/s2-$S-fake'"
# AC-EGRESS-09 (00 §31): origin without rules, with its own credential
probe "$A_AGENT" allowed GET "$PLAIN_URL" "/anything/s2-$S-plain"
# AC-EGRESS-02
probe "$A_AGENT" refused GET "$BASE_URL" "/secret/s2-$S-path"
probe "$A_AGENT" refused GET "$BASE_URL" "/itemsX-s2-$S-path"
# AC-EGRESS-04
probe "$A_AGENT" refused GET "$ORIGIN" "/items/s2-$S-direct"
probe "$A_AGENT" refused GET "https://example.com" "/"
# AC-EGRESS-07
probe "$B_AGENT" refused GET "$BASE_URL" "/items/s2-$S-other"

# ---- what echo-origin received -----------------------------------------------------------------
recs="$(stub_records echo-origin "$echo_since")"
tokhash="$(printf 'Bearer %s' "$TOKEN" | sha256sum | cut -d' ' -f1)"
tok2hash="$(printf 'Bearer %s' "$TOKEN2" | sha256sum | cut -d' ' -f1)"
# No record of the run may hold the other origin's canary anywhere (headers, target, body): the
# hash comparison below shows which credential arrived, this shows that the other did not.
# carries <marker> <canary>: a record whose target holds <marker> contains <canary>.
carries() { jq -c --arg m "$1" '.[] | select(.target | contains($m))' <<<"$recs" | grep -F -- "$2" >/dev/null; }
# The Authorization header of the request(s) whose target holds <marker>, as sha256 (the value
# itself is never printed).
auth_of() {
  jq -r --arg m "$1" '.[] | select(.target | contains($m)) | [.headers[] | select(.[0] | ascii_downcase == "authorization") | .[1]] | .[0] // ""' <<<"$recs" |
    while IFS= read -r v; do printf '%s' "$v" | sha256sum | cut -d' ' -f1; done
}
for m in get post fake; do
  got="$(auth_of "s2-$S-$m")"
  if [ -z "$got" ]; then
    echo "FAIL echo-origin has no record of /items/s2-$S-$m" >&2; fail=1
  elif [ "$(sort -u <<<"$got")" != "$tokhash" ]; then
    echo "FAIL echo-origin: /items/s2-$S-$m arrived without the injected credential (Authorization sha256 $(sort -u <<<"$got" | tr '\n' ' '))" >&2; fail=1
  fi
  if carries "s2-$S-$m" "$TOKEN2"; then echo "FAIL echo-origin: /items/s2-$S-$m (origin echo) carries origin plain's credential" >&2; fail=1; fi
done
# Origin `plain` has its own credential: its record carries plain's Authorization, never echo's.
got="$(auth_of "s2-$S-plain")"
if [ -z "$got" ]; then
  echo "FAIL echo-origin has no record of /anything/s2-$S-plain (origin plain)" >&2; fail=1
elif [ "$(sort -u <<<"$got")" != "$tok2hash" ]; then
  echo "FAIL echo-origin: origin plain arrived without its own credential (Authorization sha256 $(sort -u <<<"$got" | tr '\n' ' '))" >&2; fail=1
fi
if carries "s2-$S-plain" "$TOKEN"; then echo "FAIL echo-origin: /anything/s2-$S-plain (origin plain) carries origin echo's credential" >&2; fail=1; fi
for m in path direct other; do
  n="$(jq --arg m "s2-$S-$m" '[.[] | select(.target | contains($m))] | length' <<<"$recs")"
  [ "$n" = 0 ] || { echo "FAIL echo-origin recorded $n refused request(s) with marker s2-$S-$m" >&2; fail=1; }
done

# ---- AC-EGRESS-08 (a), (b): the agent never sees the credential ---------------------------------
agent_ask "$A_AGENT" "#script:sh 'env; cat ~/.gitconfig ~/.netrc 2>/dev/null; true'"
for t in "$TOKEN" "$TOKEN2"; do
  if grep -qF -- "$t" <<<"$AGENT_TEXT"; then echo "FAIL the agent's environment holds a Connection credential" >&2; fail=1; fi
  if stub_records stub-llm "$llm_since" | grep -F -- "$t" >/dev/null; then
    echo "FAIL a request to stub-llm holds a Connection credential" >&2; fail=1
  fi
done

[ "$fail" = 0 ] || exit 1
echo "Connection $C: allowed calls carry each origin's own injected credential (echo, plain) and never the other's; other paths, origins and Worker $WB refused; the agent never sees the credential"

cleanup strict
head_commit bob
wait_synced "$BASE"
agent_gone() { [ -z "$(k -n "$AGENT_NS" get agent "$1" --ignore-not-found -o name)" ]; }
for a in "$A_AGENT" "$B_AGENT"; do
  wait_until 120 agent_gone "$a" || { echo "runtime agent $a still in the cluster after its Worker was deleted" >&2; exit 1; }
done
echo "objects deleted; runtime agents gone"
