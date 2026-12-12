#!/usr/bin/env bash
# Smoke checks of area gateway. Prints PASS/FAIL (or PENDING for another area's part) per check;
# exits 1 if any check FAILs. One tiny Anthropic call (the smoke Agent answers "pong").
#   SKIP_LLM=1 smoke.sh     everything but the A2A call
set -uo pipefail
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/../../lib.sh"
set +e
fails=0
pass() { printf 'PASS  %s\n' "$*"; }
fail() { printf 'FAIL  %s\n' "$*"; fails=$((fails + 1)); }
pend() { printf 'PENDING  %s\n' "$*"; }
check() { local what="$1"; shift; if "$@" >/dev/null 2>&1; then pass "$what"; else fail "$what"; fi; }

# CRDs
for crd in gateways.gateway.networking.k8s.io httproutes.gateway.networking.k8s.io \
    gatewayclasses.gateway.networking.k8s.io referencegrants.gateway.networking.k8s.io \
    backendtlspolicies.gateway.networking.k8s.io \
    agentgatewaybackends.agentgateway.dev agentgatewaypolicies.agentgateway.dev agentgatewayparameters.agentgateway.dev \
    agents.api.kagent.dev agenttemplates.api.kagent.dev harnesses.api.kagent.dev modelconfigs.api.kagent.dev \
    egresspolicies.api.kagent.dev remotemcpservers.api.kagent.dev; do
  check "CRD $crd" k get crd "$crd"
done

# Controllers
check "GatewayClass agentgateway Accepted" k wait --for=condition=Accepted gatewayclass/agentgateway --timeout=5s
check "agentgateway controller Available" k -n agentgateway-system wait --for=condition=Available deployment/agentgateway --timeout=5s
check "kagent controller Available" k -n kagent wait --for=condition=Available deployment/kagent-controller --timeout=5s
check "kagent PostgreSQL Available" k -n kagent wait --for=condition=Available deployment/kagent-postgresql --timeout=5s
check "Substrate (ate-system) Deployments Available" k -n ate-system wait --for=condition=Available deployment --all --timeout=5s

# kagent settings
cm="$(k -n kagent get configmap -o json 2>/dev/null | jq -r '[.items[].data // {} | to_entries[] | .value] | join("\n")')"
if grep -q 'trusted-proxy' <<<"$cm"; then pass "kagent auth mode trusted-proxy"; else fail "kagent auth mode trusted-proxy"; fi
if k -n adc-runtime get role -o name 2>/dev/null | grep -q kagent; then pass "kagent RBAC in adc-runtime (watchNamespaces)"; else fail "kagent RBAC in adc-runtime (watchNamespaces)"; fi
mc_ok() { k -n "$1" get modelconfig "$2" -o json | jq -e '[.status.conditions[]? | select(.type=="Accepted" and .status=="True")] | length > 0'; }
check "ModelConfig kagent/default-model-config Accepted (Anthropic, Secret kagent-anthropic)" mc_ok kagent default-model-config
check "ModelConfig adc-runtime/gw-smoke-anthropic Accepted" mc_ok adc-runtime gw-smoke-anthropic

# Gateways
for gw in adc-edge adc-internal adc-ingress adc-egress; do
  check "Gateway adc-system/$gw Programmed" k -n adc-system wait --for=condition=Programmed "gateway/$gw" --timeout=5s
  check "Deployment/Service adc-system/$gw (V-2: named after the Gateway)" k -n adc-system get deployment/"$gw" service/"$gw"
done
for gw in adc-edge adc-internal; do
  addr="$(k -n adc-system get service "$gw" -o jsonpath='{.status.loadBalancer.ingress[0].ip}' 2>/dev/null)"
  if [ -n "$addr" ]; then pass "Gateway $gw LoadBalancer address $addr (MetalLB)"; else pend "Gateway $gw LoadBalancer address (MetalLB, area net)"; fi
done
for gw in adc-edge adc-internal; do
  if k -n adc-system get gateway "$gw" -o json | jq -e '.spec.listeners[] | select(.name=="https")' >/dev/null 2>&1; then
    check "Gateway $gw https listener resolved" bash -c "kubectl --context $CTX -n adc-system get gateway $gw -o json | jq -e '.status.listeners[] | select(.name==\"https\") | .conditions[] | select(.type==\"ResolvedRefs\" and .status==\"True\")'"
  else
    pend "Gateway $gw https listener (certificates via area net's ClusterIssuers; install.sh https)"
  fi
done
pol_ok() { k -n adc-system get agentgatewaypolicy adc-gateways-tracing -o json | jq -e '[.status.ancestors[]?.conditions[]? | select(.type=="Accepted" and .status=="True")] | length == 4'; }
check "AgentgatewayPolicy adc-gateways-tracing Accepted on 4 Gateways" pol_ok
if k -n otel get service otel-collector >/dev/null 2>&1; then pass "OTel collector Service otel/otel-collector present"; else pend "OTel collector Service otel/otel-collector (area eso-otel)"; fi
if k get clusterissuer adc-private-ca >/dev/null 2>&1; then
  check "ConfigMap adc-system/adc-private-ca (private CA for HTTPS backends)" k -n adc-system get configmap adc-private-ca
else
  pend "ConfigMap adc-system/adc-private-ca (ClusterIssuer adc-private-ca, area net)"
fi

# Smoke Agent
check "Agent adc-runtime/gw-smoke Ready" k -n adc-runtime wait --for=condition=Ready agents.api.kagent.dev/gw-smoke --timeout=5s
if [ "${SKIP_LLM:-}" = 1 ]; then
  pend "A2A SendMessage to gw-smoke (SKIP_LLM=1)"
else
  port=18083
  k -n kagent port-forward svc/kagent-controller "$port:8083" >/dev/null 2>&1 &
  pf=$!
  trap 'kill $pf 2>/dev/null' EXIT
  for _ in $(seq 1 20); do curl -s -o /dev/null "http://127.0.0.1:$port/" && break; sleep 0.5; done
  # trusted-proxy: unsigned-in-practice JWT (kagent does not verify the signature), sub = the principal.
  b64url() { openssl base64 -A | tr '+/' '-_' | tr -d '='; }
  jh=$(printf '{"alg":"HS256","typ":"JWT"}' | b64url)
  jp=$(printf '{"iss":"adc-gateway-smoke","sub":"endpoint:gw-smoke","exp":%s}' "$(( $(date +%s) + 600 ))" | b64url)
  js=$(printf '%s.%s' "$jh" "$jp" | openssl dgst -sha256 -hmac smoke -binary | b64url)
  body=$(jq -nc --arg id "$(cat /proc/sys/kernel/random/uuid)" \
    '{jsonrpc:"2.0",id:1,method:"SendMessage",params:{message:{messageId:$id,role:"ROLE_USER",parts:[{text:"ping"}]}}}')
  ans=$(curl -sS -m 180 "http://127.0.0.1:$port/agents/adc-runtime/gw-smoke" \
    -H 'Content-Type: application/json' -H 'A2A-Version: 1.0' -H "Authorization: Bearer $jh.$jp.$js" -d "$body" 2>&1)
  # the agent's words only: artifacts and the final status message (not the echoed history)
  text=$(jq -r '.result.task // .result | [(.artifacts // [])[].parts[]?.text, (.status.message.parts // [])[].text, (.parts // [])[].text] | map(select(. != null)) | join(" ")' <<<"$ans" 2>/dev/null)
  if grep -qi pong <<<"$text"; then
    pass "A2A SendMessage to adc-runtime/gw-smoke answered: $(head -c 80 <<<"$text")"
  else
    fail "A2A SendMessage to adc-runtime/gw-smoke: $(head -c 300 <<<"$ans")"
  fi
  kill $pf 2>/dev/null
fi

echo "---"
if (( fails )); then echo "smoke: $fails FAIL"; exit 1; fi
echo "smoke: all PASS (PENDING = another area's part)"
