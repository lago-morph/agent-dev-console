#!/usr/bin/env bash
# SP-35 (V-32, GAP-38): agentgateway webhook policy wraps any webhook body into an A2A 1.0
# SendMessage. Re-runnable: applies the manifests of this directory to namespace spike-sp35 (+ an
# Agent/ModelConfig/Secret prefixed sp35- in adc-runtime), runs the cases, deletes everything
# at the end (KEEP=1 keeps it; KAGENT=0 skips the real-kagent phase). Prints PASS/FAIL/OBSERVED.
set -uo pipefail
cd "$(dirname "$0")"
K="kubectl --context kind-agent-dev-console-dev"
export KCTX=kind-agent-dev-console-dev
fails=0
phase() { echo "== $1"; python3 -I cases.py "$1"; fails=$((fails + $?)); }
pol() { $K -n spike-sp35 delete agentgatewaypolicy "$@" --ignore-not-found >/dev/null; }
settle() { sleep "${SETTLE:-6}"; }
doc() { awk -v n="$2" 'BEGIN{RS="\n---\n"} /kind: AgentgatewayPolicy/ && index($0, "name: " n ",") {print; exit}' "$1"; }

echo "versions:"; $K -n agentgateway-system get deploy agentgateway -o jsonpath='  agentgateway {.spec.template.spec.containers[0].image}{"\n"}'
$K -n kagent get deploy kagent-controller -o jsonpath='  kagent {.spec.template.spec.containers[0].image}{"\n"}'

# a previous run's cleanup may still be terminating the namespace
$K wait --for=delete namespace/spike-sp35 --timeout=300s >/dev/null 2>&1
$K apply -f 00-gateway.yaml >/dev/null && $K apply -f 10-route.yaml >/dev/null || { echo "FAIL setup: apply"; exit 1; }
$K -n spike-sp35 wait gateway/sp35-ingress --for=condition=Programmed --timeout=120s >/dev/null &&
  for _ in $(seq 60); do $K -n spike-sp35 get deploy sp35-ingress >/dev/null 2>&1 && break; sleep 2; done &&
  $K -n spike-sp35 rollout status deploy/sp35-ingress --timeout=180s >/dev/null || { echo "FAIL setup: gateway not ready"; exit 1; }

# Conflict (06 doc shape): which of two transformations on the same rule applies.
pol sp35-agent-inbound-rewrite sp35-agent-ep-ep-hook-webhook; settle
doc 11-policies-doc-shape.yaml sp35-agent-inbound-rewrite | $K apply -f - >/dev/null; sleep 2
doc 11-policies-doc-shape.yaml sp35-agent-ep-ep-hook-webhook | $K apply -f - >/dev/null; settle
phase conflict-a
pol sp35-agent-inbound-rewrite sp35-agent-ep-ep-hook-webhook; settle
doc 11-policies-doc-shape.yaml sp35-agent-ep-ep-hook-webhook | $K apply -f - >/dev/null; sleep 2
doc 11-policies-doc-shape.yaml sp35-agent-inbound-rewrite | $K apply -f - >/dev/null; settle
phase conflict-b

pol sp35-agent-inbound-rewrite sp35-agent-ep-ep-hook-webhook
$K apply -f 12-policies-merged.yaml >/dev/null; settle
phase merged

$K apply -f 13-policies-guarded.yaml >/dev/null; settle
phase guarded

$K apply -f 20-probes.yaml >/dev/null; settle
phase probes

if [[ "${KAGENT:-1}" == 1 ]]; then
  $K -n adc-runtime create secret generic sp35-stub-llm-key --from-literal=ANTHROPIC_API_KEY=sp35-dummy-not-a-key \
    --dry-run=client -o yaml | $K apply -f - >/dev/null
  $K apply -f 30-kagent.yaml >/dev/null
  $K -n adc-runtime wait agent/sp35-agent --for=condition=Ready --timeout=300s >/dev/null && settle && phase kagent
fi

if [[ "${KEEP:-0}" != 1 ]]; then
  echo "== cleanup"
  $K delete -f 30-kagent.yaml --ignore-not-found >/dev/null 2>&1
  $K -n adc-runtime delete secret sp35-stub-llm-key --ignore-not-found >/dev/null
  $K delete namespace spike-sp35 --ignore-not-found --wait=false >/dev/null
fi
echo "---"; echo "SP-35: $fails FAIL"
exit $(( fails > 0 ))
