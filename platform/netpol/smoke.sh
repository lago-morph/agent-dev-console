#!/usr/bin/env bash
# Smoke test of area netpol (bead adc-njl.12). Prints PASS/FAIL per check; exit 1 on any FAIL.
# Stand-in pods (busybox) carry the labels the policies select by: in the console namespace an
# adc-ingress stand-in (serves :8080 and :15020), an Inbound Auth Proxy stand-in (serves :8080
# and the external port), a console stand-in (app.kubernetes.io/name=adc-console: the session
# viewer's reader, bead adc-0ob.7) and a pod without those labels; in the adc-edge namespace an adc-edge
# stand-in; in namespace observability a collector stand-in; in namespace adc-smoke-netpol a
# client and "lookalikes" carrying the adc-ingress, proxy, adc-edge, collector and console labels
# in the wrong namespace. The kagent controller is the real one. Checks:
#   reached: adc-ingress stand-in and console stand-in -> kagent-controller:8083; the kagent controller -> its own
#     Service :8083 (RemoteMCPServer kagent-api); proxy stand-in -> adc-ingress stand-in :8080;
#     collector stand-in -> adc-ingress stand-in :15020; adc-edge stand-in -> proxy stand-in's
#     external port; other namespace -> proxy stand-in :8080 (internal port stays open)
#   blocked: the other namespace's client, the lookalike and the unlabelled console-namespace
#     pod -> kagent :8083, adc-ingress stand-in :8080, proxy stand-in's external port; the
#     console lookalike -> kagent :8083; the lookalike -> adc-ingress stand-in :15020; collector stand-in -> adc-ingress stand-in :8080;
#     proxy and adc-edge stand-ins -> kagent :8083; adc-edge stand-in -> adc-ingress stand-in
#     :8080; adc-ingress stand-in -> proxy stand-in's external port
# A stand-in never becomes Ready (a readiness gate nobody sets), so no Service ever sends it
# traffic. The stand-ins and adc-smoke-netpol are deleted at the end unless KEEP=1. Not covered:
# Substrate's atenet-egress -> kagent (needs a running Agent; slice S3).
# shellcheck source=lib.sh
. "$(dirname "$0")/../lib.sh"
# shellcheck source=netpol/settings.sh
. "$PLATFORM_DIR/netpol/settings.sh"
set +e
NS="adc-smoke-netpol"
OTEL_NS="observability"   # area telemetry/collector
XP="$PROXY_EXTERNAL_PORT"
IMAGE="$(pin openTelemetryCollector.images.busybox)"
KAGENT="kagent-controller.${KAGENT_NS}.svc.cluster.local:8083"
MARK="app.kubernetes.io/part-of=adc-netpol-smoke"
fails=0
check() { if [ "$2" = "$3" ]; then echo "PASS $1"; else echo "FAIL $1 (got '$2', want '$3')"; fails=$((fails+1)); fi; }
cleanup() {
  [ "${KEEP:-0}" = 1 ] && return
  k -n "$CONSOLE_NS" delete pod -l "$MARK" --ignore-not-found --wait=true --timeout=120s >/dev/null
  [ "$EDGE_NS" = "$CONSOLE_NS" ] || k -n "$EDGE_NS" delete pod -l "$MARK" --ignore-not-found --wait=true --timeout=120s >/dev/null
  k -n "$OTEL_NS" delete pod -l "$MARK" --ignore-not-found --wait=true --timeout=120s >/dev/null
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
SERVE="mkdir -p /www && echo ok >/www/index.html && httpd -p 8080 -h /www && httpd -p 15020 -h /www && exec httpd -f -p $XP -h /www"
L_INGRESS=', gateway.networking.k8s.io/gateway-name: adc-ingress'
L_PROXY=', app.kubernetes.io/name: adc-inbound-proxy'
L_EDGE=', gateway.networking.k8s.io/gateway-name: adc-edge'
L_OTEL=', app.kubernetes.io/name: opentelemetry-collector'
L_CONSOLE=', app.kubernetes.io/name: adc-console'
cleanup
k create namespace "$NS" >/dev/null
pod "$CONSOLE_NS" netpol-smoke-ingress "$L_INGRESS" "$SERVE"
pod "$CONSOLE_NS" netpol-smoke-proxy "$L_PROXY" "$SERVE"
pod "$CONSOLE_NS" netpol-smoke-other '' 'exec sleep 600'
pod "$CONSOLE_NS" netpol-smoke-console "$L_CONSOLE" 'exec sleep 600'
pod "$EDGE_NS" netpol-smoke-edge "$L_EDGE" 'exec sleep 600'
pod "$OTEL_NS" netpol-smoke-collector "$L_OTEL" 'exec sleep 600'
pod "$NS" client '' 'exec sleep 600'
# The proxy and collector labels share the key app.kubernetes.io/name: two lookalikes.
pod "$NS" lookalike "$L_INGRESS$L_OTEL" 'exec sleep 600'
pod "$NS" lookalike-proxy "$L_EDGE$L_PROXY" 'exec sleep 600'
pod "$NS" lookalike-console "$L_CONSOLE" 'exec sleep 600'
k -n "$CONSOLE_NS" wait --for=condition=ContainersReady --timeout=180s \
  pod/netpol-smoke-ingress pod/netpol-smoke-proxy pod/netpol-smoke-other pod/netpol-smoke-console >/dev/null
k -n "$EDGE_NS" wait --for=condition=ContainersReady --timeout=180s pod/netpol-smoke-edge >/dev/null
k -n "$OTEL_NS" wait --for=condition=ContainersReady --timeout=180s pod/netpol-smoke-collector >/dev/null
k -n "$NS" wait --for=condition=ContainersReady --timeout=180s pod/client pod/lookalike pod/lookalike-proxy pod/lookalike-console >/dev/null
INGRESS_IP="$(k -n "$CONSOLE_NS" get pod netpol-smoke-ingress -o jsonpath='{.status.podIP}')"
INGRESS="$INGRESS_IP:8080"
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

CTRL="$(k -n "$KAGENT_NS" get pod -l app.kubernetes.io/name=kagent,app.kubernetes.io/component=controller -o jsonpath='{.items[0].metadata.name}')"
reached "adc-ingress stand-in reaches kagent-controller:8083" "$CONSOLE_NS" netpol-smoke-ingress "$KAGENT"
reached "console stand-in reaches kagent-controller:8083 (session viewer)" "$CONSOLE_NS" netpol-smoke-console "$KAGENT"
reached "kagent controller reaches its own Service :8083 (RemoteMCPServer kagent-api)" "$KAGENT_NS" "$CTRL" "$KAGENT"
reached "proxy stand-in reaches the adc-ingress stand-in :8080" "$CONSOLE_NS" netpol-smoke-proxy "$INGRESS"
reached "collector stand-in ($OTEL_NS) reaches the adc-ingress stand-in :15020" "$OTEL_NS" netpol-smoke-collector "$INGRESS_IP:15020"
reached "adc-edge stand-in reaches the proxy stand-in's external port :$XP" "$EDGE_NS" netpol-smoke-edge "$PROXY_IP:$XP"
reached "pod in another namespace reaches the proxy stand-in's internal port :8080" "$NS" client "$PROXY_IP:8080"

blocked "pod in another namespace cannot reach kagent-controller:8083" "$NS" client "$KAGENT"
blocked "pod in another namespace cannot reach the adc-ingress stand-in :8080" "$NS" client "$INGRESS"
blocked "pod in another namespace cannot reach the proxy stand-in's external port :$XP" "$NS" client "$PROXY_IP:$XP"
blocked "pod labelled like adc-ingress in another namespace cannot reach kagent-controller:8083" "$NS" lookalike "$KAGENT"
blocked "pod labelled like the console in another namespace cannot reach kagent-controller:8083" "$NS" lookalike-console "$KAGENT"
blocked "pod labelled like the proxy in another namespace cannot reach the adc-ingress stand-in :8080" "$NS" lookalike-proxy "$INGRESS"
blocked "pod labelled like the collector in another namespace cannot reach the adc-ingress stand-in :15020" "$NS" lookalike "$INGRESS_IP:15020"
blocked "pod labelled like adc-edge in another namespace cannot reach the proxy stand-in's external port :$XP" "$NS" lookalike-proxy "$PROXY_IP:$XP"
blocked "collector stand-in cannot reach the adc-ingress stand-in :8080" "$OTEL_NS" netpol-smoke-collector "$INGRESS"
blocked "unlabelled pod in $CONSOLE_NS cannot reach kagent-controller:8083" "$CONSOLE_NS" netpol-smoke-other "$KAGENT"
blocked "unlabelled pod in $CONSOLE_NS cannot reach the adc-ingress stand-in :8080" "$CONSOLE_NS" netpol-smoke-other "$INGRESS"
blocked "unlabelled pod in $CONSOLE_NS cannot reach the proxy stand-in's external port :$XP" "$CONSOLE_NS" netpol-smoke-other "$PROXY_IP:$XP"
blocked "proxy stand-in cannot reach kagent-controller:8083" "$CONSOLE_NS" netpol-smoke-proxy "$KAGENT"
blocked "adc-edge stand-in cannot reach kagent-controller:8083" "$EDGE_NS" netpol-smoke-edge "$KAGENT"
blocked "adc-edge stand-in cannot reach the adc-ingress stand-in :8080" "$EDGE_NS" netpol-smoke-edge "$INGRESS"
blocked "adc-ingress stand-in cannot reach the proxy stand-in's external port :$XP" "$CONSOLE_NS" netpol-smoke-ingress "$PROXY_IP:$XP"

if [ "$fails" -eq 0 ]; then echo "ALL PASS"; else echo "$fails FAILED"; exit 1; fi
