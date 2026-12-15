#!/usr/bin/env bash
# Smoke test of area gateway (bead adc-njl.3) and the harness image registry. Prints PASS/FAIL per
# check; exit 1 on any FAIL. Checks: CRDs present; GatewayClass agentgateway Accepted;
# agentgateway, kagent controller, PostgreSQL and Substrate Available; kagent in trusted-proxy
# mode (config, and an A2A call without Authorization gets 401); kagent Roles in the runtime
# namespace; Substrate credential-provider grant for the runtime namespace; runtime namespace
# label and WorkerPool; in namespace adc-smoke-gateway a throwaway Gateway with a ClusterIP
# AgentgatewayParameters gets a Deployment and a Service named after it (06 V-2); a pod there
# gets an answer from the registry's GET /v2/. The namespace is deleted at the end unless KEEP=1.
# No model call is made (no ModelConfig key on the platform).
# shellcheck source=lib.sh
. "$(dirname "$0")/../lib.sh"
# shellcheck source=gateway/settings.sh
. "$PLATFORM_DIR/gateway/settings.sh"
set +e
NS="adc-smoke-gateway"
IMAGE="$(pin openTelemetryCollector.images.busybox)"
REGISTRY="10.96.200.10:5000"   # images/harness/registry.yaml (C8)
fails=0
PF_PIDS="$(mktemp)"
check() { if [ "$2" = "$3" ]; then echo "PASS $1"; else echo "FAIL $1 (got '$2', want '$3')"; fails=$((fails+1)); fi; }
ok() { "$@" >/dev/null 2>&1 && echo yes || echo no; }
cleanup() {
  stop_port_forwards; rm -f "$PF_PIDS"
  [ "${KEEP:-0}" = 1 ] || k delete namespace "$NS" --ignore-not-found --wait=true --timeout=120s >/dev/null
}
trap cleanup EXIT

# CRDs
for crd in gateways.gateway.networking.k8s.io httproutes.gateway.networking.k8s.io \
    gatewayclasses.gateway.networking.k8s.io referencegrants.gateway.networking.k8s.io \
    backendtlspolicies.gateway.networking.k8s.io \
    agentgatewaybackends.agentgateway.dev agentgatewaypolicies.agentgateway.dev agentgatewayparameters.agentgateway.dev \
    agents.api.kagent.dev agenttemplates.api.kagent.dev harnesses.api.kagent.dev modelconfigs.api.kagent.dev \
    egresspolicies.api.kagent.dev remotemcpservers.api.kagent.dev workerpools.ate.dev; do
  check "CRD $crd" "$(ok k get crd "$crd")" yes
done

# Controllers
check "GatewayClass agentgateway Accepted" \
  "$(k get gatewayclass agentgateway -o jsonpath='{.status.conditions[?(@.type=="Accepted")].status}')" True
avail() { k -n "$1" get deployment "$2" -o jsonpath='{.status.conditions[?(@.type=="Available")].status}'; }
check "agentgateway controller Available" "$(avail agentgateway-system agentgateway)" True
check "kagent controller Available" "$(avail kagent kagent-controller)" True
check "kagent PostgreSQL Available" "$(avail kagent kagent-postgresql)" True
notavail="$(k -n ate-system get deployment -o json | jq -r '[.items[] | select([.status.conditions[]? | select(.type=="Available" and .status=="True")] | length == 0) | .metadata.name] | join(",")')"
ndeploy="$(k -n ate-system get deployment -o name | wc -l)"
check "Substrate (ate-system) $ndeploy Deployments Available" "${notavail:-none}" none

# kagent: trusted-proxy, runtime namespace
cm="$(k -n kagent get configmap -o json | jq -r '[.items[].data // {} | to_entries[] | .value] | join("\n")')"
check "kagent auth mode trusted-proxy (config)" "$(grep -q 'trusted-proxy' <<<"$cm" && echo yes)" yes
pflog="$(mktemp)"
port_forward "$pflog" -n kagent port-forward svc/kagent-controller :8083
port=""
for _ in $(seq 1 20); do
  port="$(sed -n 's/^Forwarding from 127.0.0.1:\([0-9]*\) .*/\1/p' "$pflog" | head -n1)"
  [ -n "$port" ] && break; sleep 0.5
done
code="$(curl -s -o /dev/null -w '%{http_code}' -m 10 "http://127.0.0.1:${port:-0}/agents/${RUNTIME_NS}/smoke" \
  -H 'Content-Type: application/json' -H 'A2A-Version: 1.0' \
  -d '{"jsonrpc":"2.0","id":1,"method":"SendMessage","params":{"message":{"messageId":"smoke","role":"ROLE_USER","parts":[{"text":"ping"}]}}}')"
check "kagent A2A without Authorization -> 401 (trusted-proxy)" "$code" 401
stop_port_forwards; : >"$PF_PIDS"; rm -f "$pflog"
roles="$(k -n "$RUNTIME_NS" get role -o name | grep -c kagent)"
check "kagent Roles in $RUNTIME_NS (watchNamespaces)" "$([ "$roles" -gt 0 ] && echo yes)" yes
grant="$(k -n ate-system get configmap k8s-credential-provider-namespace-policy -o jsonpath='{.data.namespace-policy\.yaml}' \
  | sed 's/^policies: //' | jq -r --arg ns "$RUNTIME_NS" '[.[] | select(.atespace == $ns and (.allowedNamespaces | index($ns)))] | length')"
check "Substrate grant: atespace $RUNTIME_NS -> Secrets in $RUNTIME_NS" "$grant" 1
check "namespace $RUNTIME_NS label ate.dev/api-access=true" \
  "$(k get namespace "$RUNTIME_NS" -o jsonpath='{.metadata.labels.ate\.dev/api-access}')" true
check "WorkerPool $RUNTIME_NS/kagent-default ready (1)" \
  "$(k -n "$RUNTIME_NS" get workerpool kagent-default -o jsonpath='{.status.readyReplicas}')" 1

# Throwaway Gateway; registry answer from a pod
k delete namespace "$NS" --ignore-not-found --wait=true --timeout=120s >/dev/null
k apply -f - >/dev/null <<YAML
apiVersion: v1
kind: Namespace
metadata: {name: $NS}
---
apiVersion: agentgateway.dev/v1alpha1
kind: AgentgatewayParameters
metadata: {name: smoke-clusterip, namespace: $NS}
spec:
  service:
    spec: {type: ClusterIP}
---
apiVersion: gateway.networking.k8s.io/v1
kind: Gateway
metadata: {name: smoke-gw, namespace: $NS}
spec:
  gatewayClassName: agentgateway
  infrastructure:
    parametersRef: {group: agentgateway.dev, kind: AgentgatewayParameters, name: smoke-clusterip}
  listeners:
  - {name: http, protocol: HTTP, port: 8080, allowedRoutes: {namespaces: {from: Same}}}
---
apiVersion: v1
kind: Pod
metadata: {name: client, namespace: $NS}
spec:
  restartPolicy: Never
  containers:
  - name: client
    image: $IMAGE
    command: [sleep, "300"]
    resources: {requests: {cpu: 5m, memory: 8Mi}}
YAML
k -n "$NS" wait --for=condition=Programmed gateway/smoke-gw --timeout=120s >/dev/null
check "throwaway Gateway Programmed" \
  "$(k -n "$NS" get gateway smoke-gw -o jsonpath='{.status.conditions[?(@.type=="Programmed")].status}')" True
k -n "$NS" wait --for=condition=Available deployment/smoke-gw --timeout=120s >/dev/null
check "Deployment named after the Gateway Available" "$(avail "$NS" smoke-gw)" True
check "Service named after the Gateway, type ClusterIP" \
  "$(k -n "$NS" get service smoke-gw -o jsonpath='{.spec.type}')" ClusterIP
k -n "$NS" wait --for=condition=Ready pod/client --timeout=120s >/dev/null
check "registry GET http://$REGISTRY/v2/ from a pod" \
  "$(k -n "$NS" exec client -- wget -q -O- -T 10 "http://$REGISTRY/v2/" 2>/dev/null)" "{}"
k -n "$NS" delete gateway smoke-gw --wait=true --timeout=60s >/dev/null
k -n "$NS" wait --for=delete deployment/smoke-gw --timeout=60s >/dev/null 2>&1
check "throwaway Gateway deleted, its Deployment removed" "$(ok k -n "$NS" get deployment smoke-gw)" no

if [ "$fails" -eq 0 ]; then echo "ALL PASS"; else echo "$fails FAILED"; exit 1; fi
