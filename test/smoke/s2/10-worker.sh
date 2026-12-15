#!/usr/bin/env bash
# S2 Worker runs (docs/10 §6.2 S2; bead adc-2zg.1): a Worker with two Models on stub-llm becomes
# exactly one running kagent agent per Model (AC-WORKER-01), each answering with its own Model
# and its own maxTokens (AC-WORKER-01, AC-MODEL-16 MVP part); the effective system prompt holds
# the chain in order, each item followed by a newline (AC-PROMPT-05); the inference requests come
# from the runtime with the Model's key, not through agentgateway, and no agentgateway object
# refers to stub-llm (AC-MODEL-18; IT-EGW-17 for a Worker without Connections); the agent runs
# curl, jq and git (IT-HIMG-03, tools part). Every object has a per-run suffix and is deleted.
# shellcheck source=SCRIPTDIR/../lib.sh
. "$SMOKE_LIB"
# shellcheck source=SCRIPTDIR/../console.bash
. "$(dirname "$0")/../console.bash"
# shellcheck source=SCRIPTDIR/../agent.bash
. "$(dirname "$0")/../agent.bash"

S="$(smoke_suffix)"
# The Model base URL: stub-llm's HTTPS listener (FR-205), certificate of adc-private-ca, which
# Substrate's egress proxy trusts (platform/gateway, atenetEgress.upstreamCABundle). The full
# name: the agent sandbox resolves only fully qualified Service names.
LLM_URL=https://stub-llm.adc-stubs.svc.cluster.local:8443
KEY="CANARY-s2key-$(head -c16 /dev/urandom | od -An -tx1 | tr -d ' \n')"
W="s2w-$S"
A_AGENT="$W-s2a-$S"
B_AGENT="$W-s2b-$S"
login alice
login bob

write() { # <who> <METHOD> <path> <want> [<body>]
  head_commit "$1"
  api "$1" "$2" "$3" "${5:-}"
  expect_status "$4" "$1 $2 $3" || { echo "$API_BODY" >&2; return 1; }
}

# cleanup [strict]: deletes the objects of this run. At exit (after a failure) it tries every
# step; "strict" (the last step of a passing run) fails the check on the first error.
CLEANED=''
cleanup() {
  [ -z "$CLEANED" ] || return 0
  [ "${1:-}" = strict ] || set +e
  # A Worker is deleted after its relations are removed (00 §20.3; same as s1/30-objects).
  write bob PUT "/api/v1/workers/$W" 200 "{\"metadata\":{\"name\":\"$W\"},\"spec\":{}}"
  write bob DELETE "/api/v1/workers/$W" 200
  write bob DELETE "/api/v1/prompts/s2p1-$S" 200
  write bob DELETE "/api/v1/prompts/s2p2-$S" 200
  # A Model that holds a console Credential is deleted only after switching it to a secretRef
  # (00 §20.3, in-use rule; same as s1/30-objects).
  for m in "s2a-$S" "s2b-$S"; do
    write alice PUT "/api/v1/models/$m" 200 \
      "{\"metadata\":{\"name\":\"$m\"},\"spec\":{\"provider\":\"anthropic\",\"modelId\":\"claude-haiku-5-5\",\"baseUrl\":\"$LLM_URL\",\"secretRef\":{\"name\":\"none\",\"key\":\"value\"}}}"
    write alice DELETE "/api/v1/models/$m" 200
  done
  write alice DELETE "/api/v1/credentials/s2key-$S" 200
  CLEANED=1
}
# shellcheck disable=SC2064 # the earlier trap is expanded now, on purpose
trap "cleanup >/dev/null; $(trap -p EXIT | sed -e "s/^trap -- '//" -e "s/' EXIT\$//")" EXIT

# ---- objects through the console ---------------------------------------------------------------
write alice POST /api/v1/credentials 201 \
  "{\"metadata\":{\"name\":\"s2key-$S\"},\"spec\":{\"type\":\"api-key\"},\"value\":{\"data\":\"$KEY\"}}"
write alice POST /api/v1/models 201 \
  "{\"metadata\":{\"name\":\"s2a-$S\"},\"spec\":{\"provider\":\"anthropic\",\"modelId\":\"claude-haiku-5-5\",\"baseUrl\":\"$LLM_URL\",\"credentialRef\":{\"name\":\"s2key-$S\"},\"fields\":{\"maxTokens\":512}}}"
write alice POST /api/v1/models 201 \
  "{\"metadata\":{\"name\":\"s2b-$S\"},\"spec\":{\"provider\":\"anthropic\",\"modelId\":\"claude-sonnet-5-5\",\"baseUrl\":\"$LLM_URL\",\"credentialRef\":{\"name\":\"s2key-$S\"},\"fields\":{\"maxTokens\":1024}}}"
P1="S2-BASE-$S: you are a smoke-test agent."
P2="S2-STYLE-$S: answer briefly."
INLINE="S2-INLINE-$S"
write bob POST /api/v1/prompts 201 "{\"metadata\":{\"name\":\"s2p1-$S\"},\"spec\":{\"text\":\"$P1\"}}"
write bob POST /api/v1/prompts 201 "{\"metadata\":{\"name\":\"s2p2-$S\"},\"spec\":{\"text\":\"$P2\"}}"
write bob POST /api/v1/workers 201 \
  "{\"metadata\":{\"name\":\"$W\"},\"spec\":{\"systemPrompt\":[{\"promptRef\":{\"name\":\"s2p1-$S\"}},{\"text\":\"$INLINE\"},{\"promptRef\":{\"name\":\"s2p2-$S\"}}],\"modelRefs\":[{\"name\":\"s2a-$S\"},{\"name\":\"s2b-$S\"}]}}"
wait_synced "$API_COMMIT"

# ---- AC-WORKER-01: exactly one Ready runtime agent per Model ------------------------------------
wait_until 300 agent_ready "$A_AGENT" || { k -n "$AGENT_NS" get agent "$A_AGENT" -o yaml >&2 || true; exit 1; }
wait_until 120 agent_ready "$B_AGENT" || { k -n "$AGENT_NS" get agent "$B_AGENT" -o yaml >&2 || true; exit 1; }
got="$(k -n "$AGENT_NS" get agents -l "console.adc.dev/owner-name=$W" -o jsonpath='{.items[*].metadata.name}' | tr ' ' '\n' | sort | tr '\n' ' ')"
want="$(printf '%s\n' "$A_AGENT" "$B_AGENT" | sort | tr '\n' ' ')"
[ "$got" = "$want" ] || { echo "runtime agents of $W: got '$got', want '$want'" >&2; exit 1; }

# ---- AC-PROMPT-05: the chain in order, each item followed by a newline --------------------------
since="$(stub_seq stub-llm)"
for a in "$A_AGENT" "$B_AGENT"; do
  agent_ask "$a" '#script:echo-system'
  chain="$P1"$'\n'"$INLINE"$'\n'"$P2"$'\n'
  case "$AGENT_TEXT" in
    "$chain"*) ;;
    *) printf 'agent %s: effective system prompt does not start with the chain\ngot:  %q\nwant: %q...\n' \
         "$a" "$(head -c 400 <<<"$AGENT_TEXT")" "$chain" >&2; exit 1 ;;
  esac
done

# ---- AC-WORKER-01 / AC-MODEL-16: each agent uses its own Model and maxTokens --------------------
# ---- AC-MODEL-18: the key is the Model's, the sender is the runtime, never agentgateway ----------
# Only this run's requests (other slices use stub-llm at the same time): those whose system
# prompt holds this run's chain.
recs="$(stub_records stub-llm "$since" | jq -c --arg mark "S2-BASE-$S" '[.[] | select(.llm.system | tostring | contains($mark))]')"
keyhash="$(printf '%s' "$KEY" | sha256sum | cut -d' ' -f1)"
gw_ips="$(k get pods -A -o json | jq -c '[.items[] | select(.metadata.namespace == "adc-system" or .metadata.namespace == "agentgateway-system") | .status.podIP | select(. != null)]')"
rt_ips="$(k -n ate-system get pods -l app=atenet-egress -o json | jq -c '[.items[].status.podIP]')"
for pair in "claude-haiku-5-5:512" "claude-sonnet-5-5:1024"; do
  model="${pair%:*}"; mt="${pair#*:}"
  jq -e --arg m "$model" --argjson mt "$mt" --arg h "$keyhash" --argjson gw "$gw_ips" --argjson rt "$rt_ips" '
    [.[] | select(.llm.model == $m)] as $r
    | ($r | length) > 0
      and all($r[]; (.body | fromjson | .max_tokens) == $mt)
      and all($r[]; [.headers[] | select(.[0] | ascii_downcase == "x-api-key") | .[1]] | any(contains("sha256=" + $h)))
      and all($r[]; (.source | sub(":[0-9]+$"; "")) as $ip | ($gw | index($ip)) == null and ($rt | index($ip)) != null)
  ' >/dev/null <<<"$recs" || {
    echo "stub-llm records for $model: want max_tokens $mt, the Model's key and a sender in Substrate's egress ($rt_ips), not agentgateway ($gw_ips); got:" >&2
    jq -c --arg m "$model" '[.[] | select(.llm.model == $m) | {source, max_tokens: (.body | fromjson | .max_tokens), key: [.headers[] | select(.[0] | ascii_downcase == "x-api-key") | .[1] | sub(";len=.*"; "")]}]' <<<"$recs" >&2
    exit 1
  }
done
refs="$(k get agentgatewaybackends,agentgatewaypolicies,httproutes -A -o json | jq '[.items[] | select(tostring | contains("stub-llm"))] | length')"
[ "$refs" = 0 ] || { echo "$refs agentgateway / route objects refer to stub-llm, want 0" >&2; exit 1; }

# ---- IT-HIMG-03 (tools part): the agent runs curl, jq and git -----------------------------------
agent_ask "$A_AGENT" "#script:sh 'curl --version >/dev/null && echo {} | jq -c . && git --version >/dev/null && echo tools-ok'"
if ! grep -q 'tools-ok' <<<"$AGENT_TEXT" || ! grep -q 'exit=0' <<<"$AGENT_TEXT"; then
  echo "agent $A_AGENT: curl / jq / git: $AGENT_TEXT" >&2; exit 1
fi

echo "runtime agents $A_AGENT, $B_AGENT: Ready, chain rendered, own Model and maxTokens, key from the Model, not through agentgateway, tools present"

# ---- the objects go again, and with them the runtime agents --------------------------------------
cleanup strict
head_commit bob
wait_synced "$BASE"
agent_gone() { [ -z "$(k -n "$AGENT_NS" get agent "$1" --ignore-not-found -o name)" ]; }
for a in "$A_AGENT" "$B_AGENT"; do
  wait_until 120 agent_gone "$a" || { echo "runtime agent $a still in the cluster after its Worker was deleted" >&2; exit 1; }
done
echo "objects deleted; runtime agents gone"
