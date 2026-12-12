#!/usr/bin/env bash
# Smoke test of area netpol (bead adc-njl.12). Prints PASS/FAIL per check; exit 1 on any FAIL.
# Stand-in pods (busybox) carry the labels the policies select by: in the console namespace an
# adc-ingress stand-in (serves :8080), an Inbound Auth Proxy stand-in (serves :8080 and :8081)
# and a pod without those labels; in the adc-edge namespace an adc-edge stand-in; in namespace
# adc-smoke-netpol a client. The kagent controller is the real one. Checks:
#   reached: adc-ingress stand-in -> kagent-controller:8083; proxy stand-in -> adc-ingress
#     stand-in :8080; adc-edge stand-in -> proxy stand-in :8081; other namespace -> proxy
#     stand-in :8080 (internal port stays open)
#   blocked: the other namespace's pod and the unlabelled console-namespace pod -> kagent :8083,
#     adc-ingress stand-in :8080, proxy stand-in :8081; proxy and adc-edge stand-ins -> kagent
#     :8083; adc-edge stand-in -> adc-ingress stand-in :8080; adc-ingress stand-in -> proxy :8081
# A stand-in never becomes Ready (a readiness gate nobody sets), so no Service of the console
# chart ever sends it traffic. The stand-ins and adc-smoke-netpol are deleted at the end unless
# KEEP=1. Not covered: Substrate's atenet-egress -> kagent (needs a running Agent; slice S3).
# shellcheck source=lib.sh
. "$(dirname "$0")/../lib.sh"
# shellcheck source=netpol/settings.sh
. "$PLATFORM_DIR/netpol/settings.sh"
set +e
NS="adc-smoke-netpol"
IMAGE="$(pin openTelemetryCollector.images.busybox)"
KAGENT="kagent-controller.${KAGENT_NS}.svc.cluster.local:8083"
MARK="app.kubernetes.io/part-of=adc-netpol-smoke"
fails=0
check() { if [ "$2" = "$3" ]; then echo "PASS $1"; else echo "FAIL $1 (got '$2', want '$3')"; fails=$((fails+1)); fi; }
cleanup() {
  [ "${KEEP:-0}" = 1 ] && return
  k -n "$CONSOLE_NS" delete pod -l "$MARK" --ignore-not-found --wait=true --timeout=120s >/dev/null
  [ "$EDGE_NS" = "$CONSOLE_NS" ] || k -n "$EDGE_NS" delete pod -l "$MARK" --ignore-not-found --wait=true --timeout=120s >/dev/null
  k delete namespace "$NS" --ignore-not-found --wait=true --timeout=120s >/dev/null
}
trap cleanup EXIT

for p in "$KAGENT_NS/adc-kagent-a2a" "$CONSOLE_NS/adc-ingress-from-proxy" "$CONSOLE_NS/adc-inbound-proxy-external-port"; do
  check "NetworkPolicy $p present" "$(k -n "${p%/*}" get networkpolicy "${p#*/}" -o name 2>/dev/null)" "networkpolicy.networking.k8s.io/${p#*/}"
done

# pod <namespace> <name> <labels, YAML flow map entries> <command>
pod() {
  k apply -f - >/dev/null <<YAML
apiVersion: v1
kind: Pod
metadata:
  name: $2
  namespace: $1
  labels: {app.kubernetes.io/part-of: adc-netpol-smoke$3}
spec:
  restartPolicy: Never
  terminationGracePeriodSeconds: 0
  readinessGates:
  - conditionType: adc.shareplay.com/netpol-smoke-stand-in
  containers:
  - name: main
    image: $IMAGE
    command: [sh, -c, "$4"]
    resources: {requests: {cpu: 5m, memory: 8Mi}}
YAML
}
SERVE='mkdir -p /www && echo ok >/www/index.html && httpd -p 8080 -h /www && exec httpd -f -p 8081 -h /www'
cleanup
k create namespace "$NS" >/dev/null
pod "$CONSOLE_NS" netpol-smoke-ingress ', gateway.networking.k8s.io/gateway-name: adc-ingress' "$SERVE"
pod "$CONSOLE_NS" netpol-smoke-proxy ', app.kubernetes.io/name: adc-inbound-proxy' "$SERVE"
pod "$CONSOLE_NS" netpol-smoke-other '' 'exec sleep 600'
pod "$EDGE_NS" netpol-smoke-edge ', gateway.networking.k8s.io/gateway-name: adc-edge' 'exec sleep 600'
pod "$NS" client '' 'exec sleep 600'
k -n "$CONSOLE_NS" wait --for=condition=ContainersReady --timeout=180s \
  pod/netpol-smoke-ingress pod/netpol-smoke-proxy pod/netpol-smoke-other >/dev/null
k -n "$EDGE_NS" wait --for=condition=ContainersReady --timeout=180s pod/netpol-smoke-edge >/dev/null
k -n "$NS" wait --for=condition=ContainersReady --timeout=180s pod/client >/dev/null
INGRESS="$(k -n "$CONSOLE_NS" get pod netpol-smoke-ingress -o jsonpath='{.status.podIP}'):8080"
PROXY_IP="$(k -n "$CONSOLE_NS" get pod netpol-smoke-proxy -o jsonpath='{.status.podIP}')"

# probe <namespace> <pod> <host:port>: "reached" (any HTTP answer), "blocked" (no connection
# within 3 s) or the error.
probe() {
  local out
  out="$(k -n "$1" exec "$2" -- wget -q -S -O /dev/null -T 3 "http://$3/" 2>&1)"
  case "$out" in
    *HTTP/1.*) echo reached ;;
    *"timed out"*) echo blocked ;;
    *) echo "error: ${out%%$'\n'*}" ;;
  esac
}
# reached: retried for 30 s (the server starting, Calico learning a new pod's address).
reached() {
  local got
  for _ in $(seq 1 10); do got="$(probe "$2" "$3" "$4")"; [ "$got" = reached ] && break; sleep 3; done
  check "$1" "$got" reached
}
blocked() { check "$1" "$(probe "$2" "$3" "$4")" blocked; }

reached "adc-ingress stand-in reaches kagent-controller:8083" "$CONSOLE_NS" netpol-smoke-ingress "$KAGENT"
reached "proxy stand-in reaches the adc-ingress stand-in :8080" "$CONSOLE_NS" netpol-smoke-proxy "$INGRESS"
reached "adc-edge stand-in reaches the proxy stand-in's external port :8081" "$EDGE_NS" netpol-smoke-edge "$PROXY_IP:8081"
reached "pod in another namespace reaches the proxy stand-in's internal port :8080" "$NS" client "$PROXY_IP:8080"

blocked "pod in another namespace cannot reach kagent-controller:8083" "$NS" client "$KAGENT"
blocked "pod in another namespace cannot reach the adc-ingress stand-in :8080" "$NS" client "$INGRESS"
blocked "pod in another namespace cannot reach the proxy stand-in's external port :8081" "$NS" client "$PROXY_IP:8081"
blocked "unlabelled pod in $CONSOLE_NS cannot reach kagent-controller:8083" "$CONSOLE_NS" netpol-smoke-other "$KAGENT"
blocked "unlabelled pod in $CONSOLE_NS cannot reach the adc-ingress stand-in :8080" "$CONSOLE_NS" netpol-smoke-other "$INGRESS"
blocked "unlabelled pod in $CONSOLE_NS cannot reach the proxy stand-in's external port :8081" "$CONSOLE_NS" netpol-smoke-other "$PROXY_IP:8081"
blocked "proxy stand-in cannot reach kagent-controller:8083" "$CONSOLE_NS" netpol-smoke-proxy "$KAGENT"
blocked "adc-edge stand-in cannot reach kagent-controller:8083" "$EDGE_NS" netpol-smoke-edge "$KAGENT"
blocked "adc-edge stand-in cannot reach the adc-ingress stand-in :8080" "$EDGE_NS" netpol-smoke-edge "$INGRESS"
blocked "adc-ingress stand-in cannot reach the proxy stand-in's external port :8081" "$CONSOLE_NS" netpol-smoke-ingress "$PROXY_IP:8081"

if [ "$fails" -eq 0 ]; then echo "ALL PASS"; else echo "$fails FAILED"; exit 1; fi
