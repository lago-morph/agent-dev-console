#!/usr/bin/env bash
# Smoke test of the cluster made by cluster.sh. Prints PASS/FAIL per check; exit 1 on any FAIL.
# Checks: node Ready; tigerastatus calico Available at the pinned Calico version; CoreDNS ready;
# NetworkPolicy enforced (ASM-14): in namespace adc-smoke-cluster a client pod reaches a server
# pod through its Service (so DNS and pod networking work), then a deny-all-ingress policy on the
# server blocks it. The namespace is deleted at the end unless KEEP=1.
. "$(dirname "$0")/lib.sh"
set +e
NS="adc-smoke-cluster"
IMAGE="$(pin openTelemetryCollector.images.busybox)"
CALICO_VERSION="$(pin calico.version)"
fails=0
check() { if [ "$2" = "$3" ]; then echo "PASS $1"; else echo "FAIL $1 (got '$2', want '$3')"; fails=$((fails+1)); fi; }
cleanup() { [ "${KEEP:-0}" = 1 ] || k delete namespace "$NS" --ignore-not-found --wait=true --timeout=120s >/dev/null; }
trap cleanup EXIT

nodes="$(k get nodes -o jsonpath='{range .items[*]}{.status.conditions[?(@.type=="Ready")].status}{"\n"}{end}' | sort -u | tr -d '\n')"
check "node Ready" "$nodes" True
check "tigerastatus calico Available" \
  "$(k get tigerastatus calico -o jsonpath='{.status.conditions[?(@.type=="Available")].status}')" True
check "Calico version" "$(k get installation default -o jsonpath='{.status.calicoVersion}')" "$CALICO_VERSION"
dns="$(k -n kube-system get deploy coredns -o jsonpath='{.status.readyReplicas}/{.spec.replicas}')"
check "CoreDNS ready ($dns)" "$([ "${dns%/*}" = "${dns#*/}" ] && [ "${dns%/*}" -gt 0 ] 2>/dev/null && echo yes)" yes

k delete namespace "$NS" --ignore-not-found --wait=true --timeout=120s >/dev/null
k apply -f - >/dev/null <<YAML
apiVersion: v1
kind: Namespace
metadata: {name: $NS}
---
apiVersion: v1
kind: Pod
metadata: {name: server, namespace: $NS, labels: {app: server}}
spec:
  containers:
    - name: httpd
      image: $IMAGE
      command: [sh, -c, "mkdir -p /www && echo ok > /www/index.html && exec httpd -f -p 8080 -h /www"]
      ports: [{containerPort: 8080}]
      readinessProbe: {tcpSocket: {port: 8080}, periodSeconds: 2}
---
apiVersion: v1
kind: Service
metadata: {name: server, namespace: $NS}
spec:
  selector: {app: server}
  ports: [{port: 8080, targetPort: 8080}]
---
apiVersion: v1
kind: Pod
metadata: {name: client, namespace: $NS, labels: {app: client}}
spec:
  containers:
    - {name: client, image: $IMAGE, command: [sleep, "3600"]}
YAML
k -n "$NS" wait --for condition=Ready --timeout=180s pod/server pod/client >/dev/null
fetch() { k -n "$NS" exec client -- wget -q -T 3 -O - "$1" 2>/dev/null || echo blocked; }
server_ip="$(k -n "$NS" get pod server -o jsonpath='{.status.podIP}')"

out=""
for _ in $(seq 1 10); do out="$(fetch http://server.$NS.svc:8080/)"; [ "$out" = ok ] && break; sleep 2; done
check "client -> server Service by DNS name, no policy" "$out" ok
check "client -> server pod IP, no policy" "$(fetch "http://$server_ip:8080/")" ok

k apply -f - >/dev/null <<YAML
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata: {name: deny-ingress-server, namespace: $NS}
spec:
  podSelector: {matchLabels: {app: server}}
  policyTypes: [Ingress]
YAML
for _ in $(seq 1 10); do out="$(fetch http://server.$NS.svc:8080/)"; [ "$out" = blocked ] && break; sleep 2; done
check "NetworkPolicy deny: client -> server Service blocked" "$out" blocked
check "NetworkPolicy deny: client -> server pod IP blocked" "$(fetch "http://$server_ip:8080/")" blocked

if [ "$fails" -eq 0 ]; then echo "ALL PASS"; else echo "$fails FAILED"; exit 1; fi
