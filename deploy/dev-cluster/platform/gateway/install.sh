#!/usr/bin/env bash
# Area gateway of the spike environment (bead adc-6qj.2; 07 §1.2 T3, 06 §2.2/§6.1, 04 §9.2-§9.3):
# Gateway API CRDs, agentgateway with GatewayClass agentgateway and the Gateways adc-edge,
# adc-internal, adc-ingress, adc-egress in adc-system, kagent (trusted-proxy, watching
# adc-runtime) with its default Anthropic ModelConfig, and the smoke Agent's objects in
# adc-runtime. Idempotent; every step can be run alone:
#
#   install.sh                 every step, in order
#   install.sh <step>...       only the named steps (crds agentgateway gateways kagent
#                              modelconfig runtime https privateca)
#
# No secret is printed. The Anthropic key goes from ~/.secrets/claude-api-key into Secrets by
# --from-file on a process substitution; kagent's installer only ever sees a placeholder.
set -euo pipefail
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/../../lib.sh"
G="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

# Pins (README.md "Versions"). The lead may move them into lib.sh.
GATEWAY_API_VERSION="v1.7.0"            # standard channel; agentgateway 1.8.x supports GW API 1.5-1.7
AGENTGATEWAY_VERSION="v1.8.1"           # the version docs/research/agentgateway.md was researched against
KAGENT_VERSION="v1.1.0-beta1"           # first release containing research commits 573be104 and f5926c88
KAGENT_CLI_SHA256="74132dcfb4dc44760d79a98448df983f33d567ff3c68caf39c039b8955af8b0b"   # kagent-linux-amd64
KAGENT_CLI_DIR="${XDG_CACHE_HOME:-$HOME/.cache}/agent-dev-console/kagent-${KAGENT_VERSION}"
KAGENT_CLI="${KAGENT_CLI_DIR}/kagent"
ANTHROPIC_KEY_FILE="${ANTHROPIC_KEY_FILE:-$HOME/.secrets/claude-api-key}"
SUBSTRATE_WORKER_IMAGE="ghcr.io/kagent-dev/substrate/ateworker-gvisor:v1.1.0-rc.1"   # = kagent install's choice for v1.1.0-beta1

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

# Prints the Anthropic key on stdout (for --from-file=/dev/stdin style use only): the file is
# either the bare key or KEY=value; whitespace is dropped. Never call this where stdout is shown.
anthropic_key() {
  [ -s "$ANTHROPIC_KEY_FILE" ] || die "$ANTHROPIC_KEY_FILE is missing"
  if grep -q '=' "$ANTHROPIC_KEY_FILE"; then
    sed -n 's/^[A-Z_]*=//p' "$ANTHROPIC_KEY_FILE" | head -n1 | tr -d '[:space:]"'"'"
  else
    tr -d '[:space:]' <"$ANTHROPIC_KEY_FILE"
  fi
}

# Secret <ns>/<name> with key ANTHROPIC_API_KEY = the key, applied without showing it.
anthropic_secret() {
  local ns="$1" name="$2"
  k -n "$ns" create secret generic "$name" --from-file=ANTHROPIC_API_KEY=<(anthropic_key) \
    --dry-run=client -o yaml | k apply -f - >/dev/null
  log "Secret $ns/$name (ANTHROPIC_API_KEY) applied"
}

step_crds() {
  log "Gateway API $GATEWAY_API_VERSION (standard) and agentgateway-crds $AGENTGATEWAY_VERSION"
  k apply --server-side \
    -f "https://github.com/kubernetes-sigs/gateway-api/releases/download/${GATEWAY_API_VERSION}/standard-install.yaml" >/dev/null
  h upgrade -i --create-namespace -n agentgateway-system --version "$AGENTGATEWAY_VERSION" \
    agentgateway-crds oci://cr.agentgateway.dev/charts/agentgateway-crds >/dev/null
}

step_agentgateway() {
  log "agentgateway $AGENTGATEWAY_VERSION (controller, GatewayClass agentgateway)"
  h upgrade -i -n agentgateway-system --version "$AGENTGATEWAY_VERSION" --wait --timeout 5m \
    -f "$G/agentgateway-values.yaml" agentgateway oci://cr.agentgateway.dev/charts/agentgateway >/dev/null
  wait_for 120 "GatewayClass agentgateway Accepted" \
    k wait --for=condition=Accepted gatewayclass/agentgateway --timeout=5s
}

step_gateways() {
  log "namespaces adc-system, adc-runtime; Gateways adc-edge, adc-internal, adc-ingress, adc-egress; tracing"
  k apply -f "$G/manifests/namespaces.yaml" >/dev/null
  # Once both certificate Secrets exist, adc-edge/adc-internal come from gateways-https.yaml
  # (step https), so a rerun never drops their https listeners.
  if k -n adc-system get secret adc-edge-tls adc-internal-tls >/dev/null 2>&1; then
    k apply -f "$G/manifests/gateways.yaml" -l 'adc.shareplay.com/side-ingress!=true' >/dev/null
    k apply -f "$G/manifests/gateways-https.yaml" >/dev/null
  else
    k apply -f "$G/manifests/gateways.yaml" >/dev/null
  fi
  k apply -f "$G/manifests/tracing-policy.yaml" >/dev/null
  # External side DNS: external-dns (area net) publishes adc-edge hostnames as a CNAME to the
  # Cloudflare tunnel; the target is read from this Gateway annotation only (spike SP-29).
  local tid
  tid="$(k -n cloudflared get configmap tunnel-info -o jsonpath='{.data.id}' 2>/dev/null || true)"
  if [ -n "$tid" ]; then
    k -n adc-system annotate gateway adc-edge --overwrite \
      "external-dns.kubernetes.io/target=${tid}.cfargotunnel.com" >/dev/null
  else
    log "ConfigMap cloudflared/tunnel-info missing (run tunnel.sh): adc-edge has no external-dns target"
  fi
  k -n adc-system wait --for=condition=Programmed gateway --all --timeout=180s >/dev/null
  local gw
  for gw in adc-edge adc-internal adc-ingress adc-egress; do
    wait_for 120 "Deployment $gw" k -n adc-system get deployment "$gw"
    k -n adc-system rollout status deployment "$gw" --timeout=180s >/dev/null
  done
}

# The kagent CLI of the pinned release, checked against its pinned SHA-256 (it is what installs
# Substrate, the bundled PostgreSQL and their certificate pools; the chart alone does not).
kagent_cli() {
  if [ -x "$KAGENT_CLI" ] && [ "$(sha256sum "$KAGENT_CLI" | cut -d' ' -f1)" = "$KAGENT_CLI_SHA256" ]; then
    return 0
  fi
  log "downloading kagent CLI $KAGENT_VERSION into $KAGENT_CLI_DIR"
  mkdir -p "$KAGENT_CLI_DIR"
  local tmp="$KAGENT_CLI_DIR/kagent.download"
  curl -fsSL -o "$tmp" "https://github.com/kagent-dev/kagent/releases/download/${KAGENT_VERSION}/kagent-linux-amd64"
  [ "$(sha256sum "$tmp" | cut -d' ' -f1)" = "$KAGENT_CLI_SHA256" ] || { rm -f "$tmp"; die "kagent CLI checksum mismatch"; }
  chmod 755 "$tmp" && mv "$tmp" "$KAGENT_CLI"
}

step_kagent() {
  kagent_cli
  log "kagent $KAGENT_VERSION via 'kagent install --profile minimal' (Substrate, PostgreSQL, trusted-proxy, watch adc-runtime)"
  k apply -f "$G/manifests/namespaces.yaml" >/dev/null   # adc-runtime must exist for the namespaced RBAC
  local kcf; kcf="$(mktemp)"
  # The CLI runs helm and kubectl itself: give it a kubeconfig holding only this cluster, so it
  # can never act on another cluster or change the shared current context.
  (umask 077; kind get kubeconfig --name "$CLUSTER" >"$kcf")
  # The CLI insists on ANTHROPIC_API_KEY and passes it to Helm as providers.anthropic.apiKey;
  # kagent-values.yaml leaves apiKeySecretRef empty, so the chart renders nothing from it.
  if ! KUBECONFIG="$kcf" ANTHROPIC_API_KEY="placeholder-not-a-key" \
      "$KAGENT_CLI" --config "$G/kagent-cli.yaml" install --profile minimal </dev/null; then
    rm -f "$kcf"; die "kagent install failed"
  fi
  rm -f "$kcf"
  k -n kagent rollout status deployment/kagent-controller --timeout=300s >/dev/null
  wait_for 120 "Harness kagent-default" k -n kagent get harness kagent-default
}

# Default ModelConfig (kagent/default-model-config, rendered by the chart): Anthropic
# claude-haiku-5-5 with the hand-made Secret kagent/kagent-anthropic.
step_modelconfig() {
  anthropic_secret kagent kagent-anthropic
  k -n kagent patch modelconfig default-model-config --type merge \
    -p '{"spec":{"apiKeySecret":"kagent-anthropic","apiKeySecretKey":"ANTHROPIC_API_KEY"}}' >/dev/null
  log "ModelConfig kagent/default-model-config -> Secret kagent-anthropic"
}

# Runtime namespace adc-runtime: the WorkerPool its Agents run on (Harness.workerPoolRef is
# namespace-local), the single Harness adc-kagent (06 §1.1), and the smoke Agent gw-smoke with
# its ModelConfig and hand-made key Secret.
step_runtime() {
  log "adc-runtime: WorkerPool kagent-default, Harness adc-kagent, ModelConfig/Secret gw-smoke-anthropic, Agent gw-smoke"
  k apply -f "$G/manifests/namespaces.yaml" >/dev/null
  anthropic_secret adc-runtime gw-smoke-anthropic
  sed "s|@WORKER_IMAGE@|${SUBSTRATE_WORKER_IMAGE}|" "$G/manifests/runtime.yaml" | k apply -f - >/dev/null
  k apply -f "$G/manifests/smoke-agent.yaml" >/dev/null
  k -n adc-runtime wait --for=condition=Ready agents.api.kagent.dev/gw-smoke --timeout=600s >/dev/null \
    || die "Agent adc-runtime/gw-smoke not Ready (k -n adc-runtime describe agents.api.kagent.dev gw-smoke)"
}

# https listeners (sectionName https) on adc-edge and adc-internal once cert-manager and the
# ClusterIssuers of area net exist. Skipped (with a note) otherwise.
step_https() {
  if ! k get clusterissuer adc-private-ca letsencrypt-cloudflare >/dev/null 2>&1; then
    log "https: ClusterIssuers adc-private-ca / letsencrypt-cloudflare not (all) present yet; skipped (rerun 'install.sh https')"
    return 0
  fi
  log "https: Certificates adc-edge-tls (adc-private-ca), adc-internal-tls (letsencrypt-cloudflare, *.int.shareplay.com)"
  k apply -f "$G/manifests/certificates.yaml" >/dev/null
  k -n adc-system wait --for=condition=Ready certificate/adc-edge-tls --timeout=120s >/dev/null \
    || die "Certificate adc-system/adc-edge-tls not Ready"
  # Let's Encrypt DNS-01 can take minutes; the listener is added whenever the Secret exists.
  k -n adc-system wait --for=condition=Ready certificate/adc-internal-tls --timeout=600s >/dev/null \
    || log "https: Certificate adc-internal-tls not Ready yet; adc-internal https listener stays unresolved until it is"
  k apply -f "$G/manifests/gateways-https.yaml" >/dev/null
  k -n adc-system wait --for=condition=Programmed gateway/adc-edge gateway/adc-internal --timeout=120s >/dev/null
}

# Private CA trust for HTTPS backends (00 §20.4). Area net's export-ca.sh writes the public CA
# certificate of ClusterIssuer adc-private-ca as ConfigMap adc-private-ca (key ca.crt) into
# adc-system (and agentgateway-system, adc-runtime). AgentgatewayPolicies that originate TLS to
# in-cluster HTTPS origins reference it with backend.tls.caCertificateRefs: [{name: adc-private-ca}]
# (README.md "Private CA"). This step only checks it; it does not write another area's object.
step_privateca() {
  if k -n adc-system get configmap adc-private-ca >/dev/null 2>&1; then
    log "privateca: ConfigMap adc-system/adc-private-ca present"
  else
    log "privateca: ConfigMap adc-system/adc-private-ca missing; run deploy/dev-cluster/platform/net/export-ca.sh (area net)"
  fi
}

ALL_STEPS=(crds agentgateway gateways kagent modelconfig runtime https privateca)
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
