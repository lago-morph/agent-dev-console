#!/usr/bin/env bash
# SP-16 (adc-6qj.13): Service names/ports of adc-egress / adc-ingress / kagent A2A and
# ReferenceGrant needs for inbound routes. Idempotent; prints PASS/FAIL/OBSERVED per case.
#   test/spikes/sp-16/run.sh            # run, then delete everything it created
#   KEEP=1 test/spikes/sp-16/run.sh     # run and keep the objects
#   test/spikes/sp-16/run.sh cleanup    # only delete
# Creates objects only in namespaces spike-sp16 and spike-sp16-b. No LLM call.
set -uo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
M="$HERE/manifests"
K=(kubectl --context kind-agent-dev-console-dev)
NS=spike-sp16
NSB=spike-sp16-b
GW="http://sp16-gw.$NS.svc.cluster.local:8080"
FAILS=0

pass() { echo "PASS     $1: $2"; }
fail() { echo "FAIL     $1: $2"; FAILS=$((FAILS+1)); }
obs()  { echo "OBSERVED $1: $2"; }
check() { # id, description, actual, expected
  if [[ "$3" == "$4" ]]; then pass "$1" "$2 [$3]"; else fail "$1" "$2 [got '$3', want '$4']"; fi; }

cleanup() {
  "${K[@]}" delete ns "$NS" "$NSB" --ignore-not-found --wait=true >/dev/null
  echo "cleanup: namespaces $NS $NSB deleted"
}
[[ "${1:-}" == cleanup ]] && { cleanup; exit 0; }

curl_in() { "${K[@]}" -n "$NS" exec sp16-client -- curl -s -m 10 "$@"; }
code() { curl_in -o /dev/null -w '%{http_code}' "$@"; }
resolved() { # route -> "<status>/<reason>" of ResolvedRefs
  "${K[@]}" -n "$NS" get httproute "$1" \
    -o jsonpath='{range .status.parents[0].conditions[?(@.type=="ResolvedRefs")]}{.status}/{.reason}{end}'; }
wait_resolved() { # route, want; up to 30 s
  local i r; for i in $(seq 30); do r="$(resolved "$1")"; [[ "$r" == "$2" ]] && break; sleep 1; done; echo "$r"; }
b64() { printf '%s' "$1" | base64 -w0 | tr '+/' '-_' | tr -d '='; }
JWT="$(b64 '{"alg":"none","typ":"JWT"}').$(b64 '{"sub":"sp16-test"}')."   # kagent trusted-proxy: unverified

echo "== versions"
"${K[@]}" -n agentgateway-system get deploy -o jsonpath='{range .items[*]}{.metadata.name}={.spec.template.spec.containers[0].image}{"\n"}{end}'
"${K[@]}" -n kagent get deploy kagent-controller -o jsonpath='kagent-controller={.spec.template.spec.containers[0].image}{"\n"}'
"${K[@]}" -n adc-system get deploy adc-ingress -o jsonpath='adc-ingress proxy={.spec.template.spec.containers[0].image}{"\n"}'

echo "== setup"
"${K[@]}" apply -f "$M/00-namespaces.yaml" >/dev/null
# start every run from the no-grant state
"${K[@]}" delete -f "$M/41-refgrant-svc.yaml" -f "$M/42-refgrant-agb.yaml" --ignore-not-found >/dev/null
"${K[@]}" apply -f "$M/10-backend-b.yaml" -f "$M/20-gateway.yaml" -f "$M/30-client.yaml" \
  -f "$M/40-routes-xns.yaml" -f "$M/50-kagent-a2a.yaml" >/dev/null
"${K[@]}" -n "$NSB" rollout status deploy/sp16-echo --timeout=120s >/dev/null
"${K[@]}" -n "$NS" wait --for=condition=Programmed gateway/sp16-gw --timeout=120s >/dev/null
"${K[@]}" -n "$NS" rollout status deploy/sp16-gw --timeout=120s >/dev/null
"${K[@]}" -n "$NS" wait --for=condition=Ready pod/sp16-client --timeout=120s >/dev/null

echo "== V-2: Services agentgateway creates for Gateways"
for g in adc-egress adc-ingress; do
  s="$("${K[@]}" -n adc-system get svc "$g" -o jsonpath='{.metadata.name} {.spec.type} {.spec.ports[*].name}:{.spec.ports[*].port}')"
  check "V2-$g-svc" "Service for Gateway adc-system/$g (name type portName:port)" "$s" "$g ClusterIP listener-8080:8080"
  a="$("${K[@]}" -n adc-system get gateway "$g" -o jsonpath='{.status.addresses[0].type}')"
  check "V2-$g-addr" "Gateway $g status.addresses[0].type (ClusterIP, no hostname)" "$a" "IPAddress"
  check "V2-$g-dns" "http://$g.adc-system.svc.cluster.local:8080 answers (404 = no route)" \
    "$(code "http://$g.adc-system.svc.cluster.local:8080/sp16-probe")" "404"
done
s="$("${K[@]}" -n "$NS" get svc sp16-gw -o jsonpath='{.spec.type} {.spec.ports[*].name} {.spec.ports[*].port}')"
check V2-own-svc "own Gateway sp16-gw (listeners 8080, 9091): Service sp16-gw ports" "$s" "ClusterIP listener-8080 listener-9091 8080 9091"
check V2-own-deploy "Deployment named after the Gateway" \
  "$("${K[@]}" -n "$NS" get deploy sp16-gw -o jsonpath='{.metadata.name}')" "sp16-gw"
obs V2-default-type "adc-edge has no infrastructure.parametersRef and got Service type $("${K[@]}" -n adc-system get svc adc-edge -o jsonpath='{.spec.type}') (default); ClusterIP needs AgentgatewayParameters"

echo "== V-10: kagent A2A Service"
s="$("${K[@]}" -n kagent get svc kagent-controller -o jsonpath='{.metadata.name}.{.metadata.namespace} {.spec.type} {.spec.ports[*].name}:{.spec.ports[*].port} appProtocol={.spec.ports[*].appProtocol}')"
check V10-svc "kagent A2A Service" "$s" "kagent-controller.kagent ClusterIP controller:8083 appProtocol="
check V10-direct-noauth "direct POST without Authorization (trusted-proxy)" \
  "$(code -X POST -H 'Content-Type: application/json' -d '{}' http://kagent-controller.kagent.svc.cluster.local:8083/agents/adc-runtime/gw-smoke)" "401"

echo "== X: HTTPRoute (spike-sp16) -> backend in spike-sp16-b, no ReferenceGrant"
check X1-status "route -> core Service in other ns: ResolvedRefs" "$(wait_resolved sp16-xns-svc False/RefNotPermitted)" "False/RefNotPermitted"
check X1-traffic "route -> core Service in other ns: HTTP" "$(code "$GW/xns-svc/x")" "500"
check X3-status "route -> AgentgatewayBackend in other ns: ResolvedRefs" "$(wait_resolved sp16-xns-agb False/RefNotPermitted)" "False/RefNotPermitted"
check X3-traffic "route -> AgentgatewayBackend in other ns: HTTP" "$(code "$GW/xns-agb/x")" "500"
obs X-body "body without grant: '$(curl_in "$GW/xns-svc/x")'"

echo "== X: with ReferenceGrants in spike-sp16-b"
"${K[@]}" apply -f "$M/41-refgrant-svc.yaml" >/dev/null
check X2-status "Service grant: ResolvedRefs" "$(wait_resolved sp16-xns-svc True/ResolvedRefs)" "True/ResolvedRefs"
sleep 2
check X2-traffic "Service grant: HTTP" "$(code "$GW/xns-svc/x")" "200"
check X2-scoped "Service grant does not cover kind AgentgatewayBackend" "$(resolved sp16-xns-agb)" "False/RefNotPermitted"
"${K[@]}" apply -f "$M/42-refgrant-agb.yaml" >/dev/null
check X4-status "AgentgatewayBackend grant: ResolvedRefs" "$(wait_resolved sp16-xns-agb True/ResolvedRefs)" "True/ResolvedRefs"
sleep 2
check X4-traffic "AgentgatewayBackend grant: HTTP" "$(code "$GW/xns-agb/x")" "200"

echo "== K: kagent A2A as backend"
check K1-status "AgentgatewayBackend a2a{host: kagent-controller.kagent.svc.cluster.local, port: 8083} in same ns, no grant: ResolvedRefs" \
  "$(wait_resolved sp16-a2a True/ResolvedRefs)" "True/ResolvedRefs"
card="$(curl_in -H "Authorization: Bearer $JWT" "$GW/a2a/gw-smoke/.well-known/agent-card.json")"
u="$(printf '%s' "$card" | sed -n 's/.*"supportedInterfaces":\[{"url":"\([^"]*\)".*/\1/p')"
check K1-card "agent card via a2a backend, JSONRPC url rewritten to the gateway URL" "$u" "$GW/a2a/gw-smoke"
u2="$(curl_in -H 'Host: public.example.test' -H 'X-Forwarded-Proto: https' -H "Authorization: Bearer $JWT" "$GW/a2a/gw-smoke/.well-known/agent-card.json" \
  | sed -n 's/.*"supportedInterfaces":\[{"url":"\([^"]*\)".*/\1/p')"
obs K1-card-host "card url with Host: public.example.test + X-Forwarded-Proto: https -> $u2 (scheme/host from the request, path = request path before URLRewrite)"
body='{"jsonrpc":"2.0","id":1,"method":"GetTask","params":{"id":"sp16-nonexistent"}}'
r="$(curl_in -H "Authorization: Bearer $JWT" -H 'A2A-Version: 1.0' -H 'Content-Type: application/json' -d "$body" -w ' %{http_code}' "$GW/a2a/gw-smoke")"
check K1-rpc "JSON-RPC GetTask(bogus) passes through (kagent error, HTTP 200)" "$(grep -o 'TASK_NOT_FOUND' <<<"$r") ${r##* }" "TASK_NOT_FOUND 200"
check K1-noauth-post "POST without Authorization: kagent 401 passed through" \
  "$(code -X POST -H 'A2A-Version: 1.0' -H 'Content-Type: application/json' -d "$body" "$GW/a2a/gw-smoke")" "401"
check K1-noauth-card "GET agent card without Authorization: a2a backend answers 503 (not kagent's 401)" \
  "$(code "$GW/a2a/gw-smoke/.well-known/agent-card.json")" "503"
obs K1-card-404 "GET .well-known/agent.json (kagent 404) via a2a backend: HTTP $(code -H "Authorization: Bearer $JWT" "$GW/a2a/gw-smoke/.well-known/agent.json"); proxy log: $("${K[@]}" -n "$NS" logs deploy/sp16-gw --tail=200 | grep -o 'error="processing failed: agent card invalid JSON"' | tail -1)"
check K2-status "route -> core Service kagent/kagent-controller:8083 (no grant in kagent): ResolvedRefs" \
  "$(wait_resolved sp16-kagent-svc False/RefNotPermitted)" "False/RefNotPermitted"
check K2-traffic "route -> core Service kagent/kagent-controller:8083: HTTP" "$(code "$GW/kagent-svc/gw-smoke/.well-known/agent-card.json")" "500"
obs K2-grant "the grant K2 would need is manifests/kagent-referencegrant.NOT-APPLIED.yaml (not applied: kagent ns is not ours); X2 shows the identical mechanism works"

echo "== result: $FAILS failure(s)"
[[ "${KEEP:-0}" == 1 ]] || cleanup
exit $(( FAILS > 0 ))
