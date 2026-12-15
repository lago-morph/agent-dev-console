#!/usr/bin/env bash
# Area gateway of the MVP platform (bead adc-njl.3; 04 §9.5 step 1, §9.2, §9.3): Gateway API CRDs,
# agentgateway (controller, GatewayClass agentgateway), kagent via the pinned kagent CLI
# (--profile minimal: also Substrate and PostgreSQL) in trusted-proxy mode watching the runtime
# namespace, Substrate's credential-provider grant for the runtime namespace, the runtime
# namespace with its WorkerPool, and the in-cluster harness image registry (../registry).
# Not here: the Gateways adc-edge/adc-internal/adc-ingress/adc-egress, AgentgatewayParameters,
# routes, the Harness and any ModelConfig key: the console chart's (04 §9.5 step 2).
# Idempotent; every step can run alone:
#
#   install.sh                 every step, in order
#   install.sh <step>...       only the named steps (crds agentgateway kagent runtime registry)
# shellcheck source=lib.sh
. "$(dirname "$0")/../lib.sh"
# shellcheck source=gateway/settings.sh
. "$PLATFORM_DIR/gateway/settings.sh"

GATEWAY_API_URL="$(pin gatewayAPI.install)"
AGENTGATEWAY_VERSION="$(pin agentgateway.version)"
KAGENT_VERSION="$(pin kagent.version)"
KAGENT_CLI_URL="$(pin kagent.cli.url)"
KAGENT_CLI_SHA256="$(pin kagent.cli.sha256)"
WORKER_IMAGE="$(pin substrate.images.worker)"
# The CLI is a release binary checked against its pinned SHA-256, cached outside git (the same
# cache the spike environment used); it installs Substrate, PostgreSQL and their certificate
# pools, which the kagent chart alone does not.
KAGENT_CLI="${XDG_CACHE_HOME:-$HOME/.cache}/agent-dev-console/kagent-${KAGENT_VERSION}/kagent"

h() { helm --kube-context "$CTX" "$@"; }

# Waits up to $1 seconds for "$3..." to succeed, every 5 s. $2 names it in the log.
wait_for() {
  local secs="$1" what="$2"; shift 2
  local end=$((SECONDS + secs))
  until "$@" >/dev/null 2>&1; do
    (( SECONDS < end )) || die "timed out after ${secs}s waiting for $what"
    sleep 5
  done
}

# The runtime namespace is the adc chart's (owner decision B7), made by area namespaces.
need_runtime_ns() {
  k get namespace "$RUNTIME_NS" >/dev/null 2>&1 || die "namespace $RUNTIME_NS does not exist: run platform/namespaces/install.sh first"
}

# Substrate's egress proxy (atenet-egress) re-originates every HTTPS call of an agent and checks
# the upstream certificate against one bundle, by default the image's public roots. The test
# origins (stub-llm as a Model baseUrl, echo-origin) have certificates of adc-private-ca (area
# net), so the bundle is the public roots of the kind node plus that root: ConfigMap
# ate-system/adc-upstream-ca, set as atenetEgress.upstreamCABundle in substrate-values.yaml
# (bead adc-2zg.1). Written before the CLI runs, so the proxy starts with it.
upstream_ca() {
  local tmp; tmp="$(mktemp -d)"
  # shellcheck disable=SC2064
  trap "rm -rf '$tmp'" RETURN
  k -n cert-manager get secret adc-private-ca-root -o jsonpath='{.data.ca\.crt}' | base64 -d >"$tmp/private.pem"
  [ -s "$tmp/private.pem" ] || die "Secret cert-manager/adc-private-ca-root has no ca.crt: run platform/net/install.sh first"
  docker exec "$CLUSTER-control-plane" cat /etc/ssl/certs/ca-certificates.crt >"$tmp/bundle.pem"
  grep -q 'BEGIN CERTIFICATE' "$tmp/bundle.pem" || die "no public CA bundle on node $CLUSTER-control-plane"
  cat "$tmp/private.pem" >>"$tmp/bundle.pem"
  k get namespace ate-system >/dev/null 2>&1 || k create namespace ate-system >/dev/null
  k -n ate-system create configmap adc-upstream-ca --from-file=ca.crt="$tmp/bundle.pem" \
    --dry-run=client -o yaml | k apply --server-side --force-conflicts -f - >/dev/null
  log "ConfigMap ate-system/adc-upstream-ca written (public roots + adc-private-ca)"
}

# Prints file $1 with @RUNTIME_NS@, @OTEL_HOST@ and @WORKER_IMAGE@ filled in.
render() {
  sed -e "s|@RUNTIME_NS@|${RUNTIME_NS}|g" -e "s|@OTEL_HOST@|${OTEL_HOST}|g" \
    -e "s|@WORKER_IMAGE@|${WORKER_IMAGE}|g" "$1"
}

step_crds() {
  log "Gateway API CRDs ($GATEWAY_API_URL) and agentgateway-crds $AGENTGATEWAY_VERSION"
  k apply --server-side -f "$GATEWAY_API_URL" >/dev/null
  h upgrade -i --create-namespace -n agentgateway-system --version "$AGENTGATEWAY_VERSION" \
    agentgateway-crds oci://cr.agentgateway.dev/charts/agentgateway-crds >/dev/null
}

# Every Gateway of class agentgateway gets the parameters agentgateway-system/adc-platform (a
# Gateway's own parameters are merged over them):
# - trust of adc-private-ca for TLS origination (bead adc-2zg.2): the console's egress Gateway
#   reaches a Connection's origin with the proxy's trusted roots (06 §3.4), and the test origins
#   (echo-origin, area net) have private certificates. ConfigMap adc-private-ca (area net,
#   export-ca.sh; optional, so a namespace without it keeps the public roots only) is mounted at
#   /etc/adc-ca and added to the roots with SSL_CERT_DIR, next to the image's /etc/ssl/certs.
# - ADC_NO_IPV6=1 (optional; README "Cloud sandbox"): for a host whose kernel has no IPv6
#   (ipv6.disable=1), where every agentgateway proxy stops at start with "Address family not
#   supported by protocol": the environment variable IPV6_ENABLED=false. Substrate's
#   atenet-egress and atenet-router, whose chart has no value for it, get it by patching the
#   Deployments.
NO_IPV6="${ADC_NO_IPV6:-0}"

step_agentgateway() {
  log "agentgateway $AGENTGATEWAY_VERSION (controller, GatewayClass agentgateway, parameters adc-platform)"
  local ipv6=''
  if [ "$NO_IPV6" = 1 ]; then
    log "ADC_NO_IPV6=1: IPV6_ENABLED=false in GatewayClass agentgateway parameters adc-platform"
    ipv6='
  - {name: IPV6_ENABLED, value: "false"}'
  fi
  k apply -f - >/dev/null <<YAML
apiVersion: agentgateway.dev/v1alpha1
kind: AgentgatewayParameters
metadata: {name: adc-platform, namespace: agentgateway-system}
spec:
  env:
  - {name: SSL_CERT_DIR, value: "/etc/ssl/certs:/etc/adc-ca"}${ipv6}
  deployment:
    spec:
      template:
        spec:
          volumes:
          - name: adc-private-ca
            configMap: {name: adc-private-ca, optional: true}
          containers:
          - name: agentgateway
            volumeMounts:
            - {name: adc-private-ca, mountPath: /etc/adc-ca, readOnly: true}
YAML
  h upgrade -i -n agentgateway-system --version "$AGENTGATEWAY_VERSION" --wait --timeout 5m \
    -f "$GW_DIR/agentgateway-values.yaml" \
    --set gatewayClassParametersRefs.agentgateway.name=adc-platform \
    --set gatewayClassParametersRefs.agentgateway.namespace=agentgateway-system \
    agentgateway oci://cr.agentgateway.dev/charts/agentgateway >/dev/null
  wait_for 120 "GatewayClass agentgateway Accepted" \
    k wait --for=condition=Accepted gatewayclass/agentgateway --timeout=5s
}

kagent_cli() {
  if [ -x "$KAGENT_CLI" ] && [ "$(sha256sum "$KAGENT_CLI" | cut -d' ' -f1)" = "$KAGENT_CLI_SHA256" ]; then
    return 0
  fi
  log "downloading kagent CLI $KAGENT_VERSION into ${KAGENT_CLI%/*}"
  mkdir -p "${KAGENT_CLI%/*}"
  local tmp="$KAGENT_CLI.download"
  curl -fsSL -o "$tmp" "$KAGENT_CLI_URL"
  [ "$(sha256sum "$tmp" | cut -d' ' -f1)" = "$KAGENT_CLI_SHA256" ] || { rm -f "$tmp"; die "kagent CLI checksum mismatch"; }
  chmod 755 "$tmp" && mv "$tmp" "$KAGENT_CLI"
}

step_kagent() {
  kagent_cli
  log "kagent $KAGENT_VERSION via 'kagent install --profile minimal' (Substrate, PostgreSQL; trusted-proxy; watch $RUNTIME_NS; grant $RUNTIME_NS)"
  # The runtime namespace must exist for kagent's namespaced Roles: area namespaces makes it
  # from charts/adc (bead adc-njl.17).
  need_runtime_ns
  upstream_ca
  local tmp; tmp="$(mktemp -d)"
  # shellcheck disable=SC2064
  trap "rm -rf '$tmp'" RETURN
  local f
  for f in kagent-cli.yaml kagent-values.yaml substrate-values.yaml; do render "$GW_DIR/$f" >"$tmp/$f"; done
  # The CLI runs helm and kubectl itself: give it a kubeconfig holding only this cluster, so it
  # can never act on another cluster or change the shared current context.
  (umask 077; kind get kubeconfig --name "$CLUSTER" >"$tmp/kubeconfig")
  # The CLI insists on ANTHROPIC_API_KEY and passes it to Helm as providers.anthropic.apiKey;
  # kagent-values.yaml leaves apiKeySecretRef empty, so the chart renders nothing from it.
  # The CLI runs helm itself, from / so no local directory can be taken for a chart of the same
  # name (the agentgateway helm calls above use oci:// refs, which are not affected).
  # On a fresh cluster the CLI's first run failed once preparing the kagent database while the
  # bundled PostgreSQL restarted after initdb ("the database system is shutting down"); the
  # second run passed. So: one retry.
  local try patcher=""
  if [ "$NO_IPV6" = 1 ]; then
    # The CLI waits for Substrate's Deployments, so they are patched while it runs: every 5 s,
    # whether or not they exist yet (first install) and again if the CLI's helm upgrade reset
    # them. set +e: a failing kubectl must not end the loop. The loop ends when this function
    # stops it (CLI done or failed), when the script is gone, or after 30 min at the latest.
    log "ADC_NO_IPV6=1: IPV6_ENABLED=false on ate-system atenet-egress and atenet-router"
    ( set +e
      for _ in $(seq 1 360); do
        kill -0 $$ 2>/dev/null || exit 0
        k -n ate-system set env deployment/atenet-egress deployment/atenet-router IPV6_ENABLED=false >/dev/null 2>&1
        sleep 5
      done ) &
    patcher=$!
    # shellcheck disable=SC2064
    trap "kill $patcher 2>/dev/null || true" EXIT
    # shellcheck disable=SC2064
    trap "kill $patcher 2>/dev/null || true; rm -rf '$tmp'" RETURN
  fi
  for try in 1 2; do
    (cd / && KUBECONFIG="$tmp/kubeconfig" ANTHROPIC_API_KEY="placeholder-not-a-key" \
      "$KAGENT_CLI" --config "$tmp/kagent-cli.yaml" install --profile minimal </dev/null >&2) && break
    (( try < 2 )) || { [ -z "$patcher" ] || kill "$patcher" 2>/dev/null; die "kagent install failed twice"; }
    log "kagent install failed; retrying in 20 s"
    sleep 20
  done
  if [ -n "$patcher" ]; then
    kill "$patcher" 2>/dev/null || true
    k -n ate-system set env deployment/atenet-egress deployment/atenet-router IPV6_ENABLED=false >/dev/null
    k -n ate-system rollout status deployment/atenet-egress --timeout=180s >/dev/null
    k -n ate-system rollout status deployment/atenet-router --timeout=180s >/dev/null
  fi
  k -n kagent rollout status deployment/kagent-controller --timeout=300s >/dev/null
  wait_for 120 "Harness kagent/kagent-default" k -n kagent get harness kagent-default
}

step_runtime() {
  log "runtime namespace $RUNTIME_NS (from charts/adc): ServiceAccount and WorkerPool kagent-default"
  need_runtime_ns
  render "$GW_DIR/manifests/runtime.yaml" | k apply -f - >/dev/null
}

step_registry() {
  "$PLATFORM_DIR/registry/install.sh"
}

ALL_STEPS=(crds agentgateway kagent runtime registry)
steps=("$@")
(( ${#steps[@]} )) || steps=("${ALL_STEPS[@]}")
for s in "${steps[@]}"; do
  declare -F "step_$s" >/dev/null || die "unknown step '$s' (have: ${ALL_STEPS[*]})"
done
for s in "${steps[@]}"; do
  t=$SECONDS
  "step_$s"
  log "step $s done in $((SECONDS - t)) s"
done
