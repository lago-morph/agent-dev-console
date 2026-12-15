#!/usr/bin/env bash
# Demo objects for the owner's manual acceptance session (docs/install/acceptance-owner-checklist.md
# §2; bead adc-cqp.5). Not a check. Creates what is missing, as alice (mock-oidc: run it while
# the release is on the S1 overlay), and leaves the objects in place:
#   Credential demo-anthropic-key (api-key, the Anthropic key from $DEMO_KEY_FILE, default
#     ~/.secrets/claude-api-key, never printed)
#   Model demo-haiku (Anthropic claude-haiku-5-5, https://api.anthropic.com, maxTokens 1024)
#   Credential demo-token (bearer-token, a generated value)
#   Endpoint demo-api (bearer-token on demo-token, internal and external)
#   Worker demo (one prompt line, Model demo-haiku, Endpoint demo-api): Runtime Agent demo-demo-haiku
# Then waits until ArgoCD synced and the Runtime Agent answers one A2A call (through kagent).
#   test/acceptance/demo.sh <context>
set -euo pipefail
CTX="${1:?usage: demo.sh <context>}"
case "$CTX" in kind-agent-dev-console-?*) ;; *) echo "refusing context $CTX (AGENTS.md host rules)" >&2; exit 2 ;; esac
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
export SMOKE_CONTEXT="$CTX" NAMESPACE="${NAMESPACE:-adc-system}"
export GITOPS_REPO="${GITOPS_REPO:-https://github.com/lago-morph/adc-gitops-mvp.git}"
KEY_FILE="${DEMO_KEY_FILE:-$HOME/.secrets/claude-api-key}"
[ -s "$KEY_FILE" ] || { echo "no Anthropic key file $KEY_FILE (DEMO_KEY_FILE)" >&2; exit 1; }
# shellcheck source=SCRIPTDIR/../smoke/lib.sh
. "$ROOT/test/smoke/lib.sh"
# shellcheck source=SCRIPTDIR/../smoke/console.bash
. "$ROOT/test/smoke/console.bash"
# shellcheck source=SCRIPTDIR/../smoke/agent.bash
. "$ROOT/test/smoke/agent.bash"
login alice

ensure() { # <plural> <name> <body>: creates the object unless it exists
  BASE='' api alice GET "/api/v1/$1/$2"
  if [ "$API_STATUS" = 200 ]; then echo "kept    $1/$2"; return 0; fi
  head_commit alice
  api alice POST "/api/v1/$1" "$3"
  expect_status 201 "create $1/$2" || { echo "$API_BODY" >&2; return 1; }
  LAST="$API_COMMIT"
  echo "created $1/$2"
}
LAST=''
ensure credentials demo-anthropic-key "$(jq -c -n --rawfile v "$KEY_FILE" \
  '{metadata:{name:"demo-anthropic-key"},spec:{type:"api-key",description:"Anthropic key of the demo Model"},value:{data:($v | rtrimstr("\n"))}}')"
ensure models demo-haiku '{"metadata":{"name":"demo-haiku"},"spec":{"description":"Demo Model for the acceptance session","provider":"anthropic","modelId":"claude-haiku-5-5","baseUrl":"https://api.anthropic.com","credentialRef":{"name":"demo-anthropic-key"},"fields":{"maxTokens":1024}}}'
ensure credentials demo-token "$(jq -c -n --arg v "whsec_$(head -c32 /dev/urandom | base64 -w0)" \
  '{metadata:{name:"demo-token"},spec:{type:"bearer-token",description:"Bearer token of Endpoint demo-api"},value:{data:$v}}')"
ensure endpoints demo-api '{"metadata":{"name":"demo-api"},"spec":{"description":"Demo Endpoint","type":"bearer-token","credentialRef":{"name":"demo-token"},"internal":true,"external":true}}'
ensure workers demo '{"metadata":{"name":"demo"},"spec":{"description":"Demo Worker for the acceptance session","systemPrompt":[{"text":"You are a helpful assistant. Answer briefly."}],"modelRefs":[{"name":"demo-haiku"}],"endpointRefs":[{"name":"demo-api"}]}}'
[ -z "$LAST" ] || wait_synced "$LAST"
wait_until 300 agent_ready demo-demo-haiku
agent_ask demo-demo-haiku 'Reply with the single word PONG.'
echo "demo-demo-haiku answered: $(cut -c1-80 <<<"$AGENT_TEXT")"
BASE='' api alice GET /api/v1/workers/demo/endpoints
jq -r '.runtimeAgents[] | .name as $a | .endpointUrls[] | "\($a) \(.endpoint): \(.internal // "-") \(.external // "-")"' <<<"$API_BODY"
