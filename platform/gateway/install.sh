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

step_agentgateway() {
  log "agentgateway $AGENTGATEWAY_VERSION (controller, GatewayClass agentgateway)"
  h upgrade -i -n agentgateway-system --version "$AGENTGATEWAY_VERSION" --wait --timeout 5m \
    -f "$GW_DIR/agentgateway-values.yaml" agentgateway oci://cr.agentgateway.dev/charts/agentgateway >/dev/null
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
  # The runtime namespace must exist for kagent's namespaced Roles.
  render "$GW_DIR/manifests/runtime-namespace.yaml" | k apply -f - >/dev/null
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
  local try
  for try in 1 2; do
    (cd / && KUBECONFIG="$tmp/kubeconfig" ANTHROPIC_API_KEY="placeholder-not-a-key" \
      "$KAGENT_CLI" --config "$tmp/kagent-cli.yaml" install --profile minimal </dev/null >&2) && break
    (( try < 2 )) || die "kagent install failed twice"
    log "kagent install failed; retrying in 20 s"
    sleep 20
  done
  k -n kagent rollout status deployment/kagent-controller --timeout=300s >/dev/null
  wait_for 120 "Harness kagent/kagent-default" k -n kagent get harness kagent-default
}

step_runtime() {
  log "runtime namespace $RUNTIME_NS: label ate.dev/api-access=true, ServiceAccount and WorkerPool kagent-default"
  render "$GW_DIR/manifests/runtime-namespace.yaml" | k apply -f - >/dev/null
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
