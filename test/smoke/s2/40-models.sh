#!/usr/bin/env bash
# S2 Models and Credential change (docs/10 §6.2 S2; bead adc-2zg.4):
# - AC-MODEL-08: a Worker with two real Anthropic Models (claude-haiku-5-5, claude-sonnet-5-5) on
#   https://api.anthropic.com, the key a console Credential typed in from the host file
#   $S2_ANTHROPIC_KEY_FILE (default ~/.secrets/claude-api-key; never printed): each Runtime Agent
#   answers "Reply with the word PONG" with PONG.
# - AC-CRED-07: a Worker with a Connection on echo-origin probes with the bearer Credential's
#   value; alice changes only the Credential's value; the Connection and the Worker are not
#   edited, the commit holds no value, and the probes then carry the new value, not the old one,
#   without a restart (SP-07; 00 §26.2 item 4).
# Every object has a per-run suffix and is deleted (a Model holding a Credential is switched to a
# secretRef first, 00 §20.3).
# shellcheck source=SCRIPTDIR/../lib.sh
. "$SMOKE_LIB"
# shellcheck source=SCRIPTDIR/../console.bash
. "$(dirname "$0")/../console.bash"
# shellcheck source=SCRIPTDIR/../agent.bash
. "$(dirname "$0")/../agent.bash"

KEY_FILE="${S2_ANTHROPIC_KEY_FILE:-$HOME/.secrets/claude-api-key}"
[ -s "$KEY_FILE" ] || { echo "no Anthropic key file $KEY_FILE (S2_ANTHROPIC_KEY_FILE)" >&2; exit 1; }
S="$(smoke_suffix)"
LLM_URL=https://stub-llm.adc-stubs.svc.cluster.local:8443
ORIGIN=https://echo-origin.adc-stubs.svc.cluster.local
canary() { printf 'CANARY-s2tok-%s' "$(head -c16 /dev/urandom | od -An -tx1 | tr -d ' \n')"; }
TOK1="$(canary)"
TOK2="$(canary)"
WR="s2wr-$S"   # real Models
WC="s2wc-$S"   # Connection
C="s2c-$S"
M="s2m-$S"
HAIKU="s2h-$S"
SONNET="s2s-$S"
BASE_URL="http://adc-egress-$C.$NAMESPACE.svc.cluster.local:8080/echo"
login alice
login bob

write() { # <who> <METHOD> <path> <want> [<body>]
  head_commit "$1"
  api "$1" "$2" "$3" "${5:-}"
  expect_status "$4" "$1 $2 $3" || { echo "$API_BODY" >&2; return 1; }
}

model_body() { # <name> <modelId> <baseUrl> <auth JSON>
  printf '{"metadata":{"name":"%s"},"spec":{"provider":"anthropic","modelId":"%s","baseUrl":"%s",%s}}' "$1" "$2" "$3" "$4"
}

CLEANED=''
cleanup() {
  [ -z "$CLEANED" ] || return 0
  [ "${1:-}" = strict ] || set +e
  for w in "$WR" "$WC"; do
    write bob PUT "/api/v1/workers/$w" 200 "{\"metadata\":{\"name\":\"$w\"},\"spec\":{}}"
    write bob DELETE "/api/v1/workers/$w" 200
  done
  write alice PUT "/api/v1/connections/$C" 200 \
    "{\"metadata\":{\"name\":\"$C\"},\"spec\":{\"egress\":{\"origins\":[{\"name\":\"echo\",\"origin\":\"$ORIGIN\"}]}}}"
  write alice DELETE "/api/v1/connections/$C" 200
  for m in "$HAIKU:claude-haiku-5-5:https://api.anthropic.com" "$SONNET:claude-sonnet-5-5:https://api.anthropic.com" "$M:claude-haiku-5-5:$LLM_URL"; do
    IFS=: read -r name id _ <<<"$m"; url="${m#*:*:}"
    write alice PUT "/api/v1/models/$name" 200 "$(model_body "$name" "$id" "$url" '"secretRef":{"name":"none","key":"value"}')"
    write alice DELETE "/api/v1/models/$name" 200
  done
  for c in s2real s2key s2tok; do write alice DELETE "/api/v1/credentials/$c-$S" 200; done
  CLEANED=1
}
# shellcheck disable=SC2064 # the earlier trap is expanded now, on purpose
trap "cleanup >/dev/null; $(trap -p EXIT | sed -e "s/^trap -- '//" -e "s/' EXIT\$//")" EXIT

# ---- objects through the console (the real key goes from the file into the request body) ------
head_commit alice
api alice POST /api/v1/credentials "$(jq -c -n --rawfile v "$KEY_FILE" --arg n "s2real-$S" \
  '{metadata:{name:$n},spec:{type:"api-key"},value:{data:($v | rtrimstr("\n"))}}')"
expect_status 201 "alice POST /api/v1/credentials (real key)" || { echo "$API_BODY" >&2; exit 1; }
write alice POST /api/v1/credentials 201 \
  "{\"metadata\":{\"name\":\"s2key-$S\"},\"spec\":{\"type\":\"api-key\"},\"value\":{\"data\":\"$(canary)\"}}"
write alice POST /api/v1/credentials 201 \
  "{\"metadata\":{\"name\":\"s2tok-$S\"},\"spec\":{\"type\":\"bearer-token\"},\"value\":{\"data\":\"$TOK1\"}}"
write alice POST /api/v1/models 201 "$(model_body "$HAIKU" claude-haiku-5-5 https://api.anthropic.com "\"credentialRef\":{\"name\":\"s2real-$S\"},\"fields\":{\"maxTokens\":64}")"
write alice POST /api/v1/models 201 "$(model_body "$SONNET" claude-sonnet-5-5 https://api.anthropic.com "\"credentialRef\":{\"name\":\"s2real-$S\"},\"fields\":{\"maxTokens\":64}")"
write alice POST /api/v1/models 201 "$(model_body "$M" claude-haiku-5-5 "$LLM_URL" "\"credentialRef\":{\"name\":\"s2key-$S\"}")"
write alice POST /api/v1/connections 201 \
  "{\"metadata\":{\"name\":\"$C\"},\"spec\":{\"egress\":{\"origins\":[{\"name\":\"echo\",\"origin\":\"$ORIGIN\",\"rules\":[{\"path\":\"/items\",\"methods\":[\"GET\"]}],\"credential\":{\"credentialRef\":{\"name\":\"s2tok-$S\"},\"in\":\"header\",\"name\":\"Authorization\",\"format\":\"Bearer {{value}}\"}}]}}}"
write bob POST /api/v1/workers 201 \
  "{\"metadata\":{\"name\":\"$WR\"},\"spec\":{\"systemPrompt\":[{\"text\":\"You are a test agent. Follow the user's instruction exactly.\"}],\"modelRefs\":[{\"name\":\"$HAIKU\"},{\"name\":\"$SONNET\"}]}}"
write bob POST /api/v1/workers 201 \
  "{\"metadata\":{\"name\":\"$WC\"},\"spec\":{\"systemPrompt\":[{\"text\":\"S2 credential probe.\"}],\"modelRefs\":[{\"name\":\"$M\"}],\"connectionRefs\":[{\"name\":\"$C\"}]}}"
wait_synced "$API_COMMIT"
for a in "$WR-$HAIKU" "$WR-$SONNET" "$WC-$M"; do
  wait_until 300 agent_ready "$a" || { k -n "$AGENT_NS" get agent "$a" -o yaml >&2 || true; exit 1; }
done

# ---- AC-MODEL-08 -------------------------------------------------------------------------------
for a in "$WR-$HAIKU" "$WR-$SONNET"; do
  agent_ask "$a" "Reply with the word PONG"
  grep -q PONG <<<"$AGENT_TEXT" || { echo "agent $a: answer without PONG: $(head -c 300 <<<"$AGENT_TEXT")" >&2; exit 1; }
  echo "ok   $a answered PONG"
done

# ---- AC-CRED-07 --------------------------------------------------------------------------------
h1="$(printf 'Bearer %s' "$TOK1" | sha256sum | cut -d' ' -f1)"
h2="$(printf 'Bearer %s' "$TOK2" | sha256sum | cut -d' ' -f1)"
# probe_hash: one allowed probe of the Connection agent; prints the sha256 of the Authorization
# echo-origin received for it (the value itself is never printed).
probe_hash() {
  local mark="s2-$S-cred-$SECONDS-$RANDOM" since
  since="$(stub_seq echo-origin)"
  agent_ask "$WC-$M" "#script:http GET $BASE_URL /items/$mark" >/dev/null
  stub_records echo-origin "$since" | jq -r --arg m "$mark" \
    '.[] | select(.target | contains($m)) | [.headers[] | select(.[0] | ascii_downcase == "authorization") | .[1]] | .[0] // ""' |
    sed -n 1p | tr -d '\n' | sha256sum | cut -d' ' -f1
}
[ "$(probe_hash)" = "$h1" ] || { echo "probe before the change: echo-origin did not get the current value" >&2; exit 1; }

head_commit alice; before="$BASE"
api alice PUT "/api/v1/credentials/s2tok-$S/value" "{\"data\":\"$TOK2\"}"
expect_status 200 "alice PUT /api/v1/credentials/s2tok-$S/value" || { echo "$API_BODY" >&2; exit 1; }
dir="$(gitops_sync)"
if [ -n "$API_COMMIT" ] && [ "$API_COMMIT" != "$before" ]; then
  changed="$(git -C "$dir" diff --name-only "$before" "$API_COMMIT")"
  if git -C "$dir" diff "$before" "$API_COMMIT" | grep -F -e "$TOK1" -e "$TOK2" >/dev/null; then
    echo "the credential change commit holds a value" >&2; exit 1
  fi
  if grep -qE 'connections/|workers/' <<<"$changed"; then
    echo "the credential change edited a dependant: $changed" >&2; exit 1
  fi
  wait_synced "$API_COMMIT"
fi
new_value() { [ "$(probe_hash)" = "$h2" ]; }
wait_until 420 new_value || { echo "probes did not carry the new value within 420 s" >&2; exit 1; }
[ "$(probe_hash)" = "$h2" ] || { echo "a later probe carried another value than the new one" >&2; exit 1; }
echo "ok   Credential s2tok-$S: new value used, dependants not edited, no value in git"

cleanup strict
head_commit bob
wait_synced "$BASE"
agent_gone() { [ -z "$(k -n "$AGENT_NS" get agent "$1" --ignore-not-found -o name)" ]; }
for a in "$WR-$HAIKU" "$WR-$SONNET" "$WC-$M"; do
  wait_until 120 agent_gone "$a" || { echo "runtime agent $a still in the cluster after its Worker was deleted" >&2; exit 1; }
done
echo "objects deleted; runtime agents gone"
