# Area gateway: Gateway API, agentgateway, kagent

Part of the spike environment on the dev cluster `agent-dev-console-dev` (bead adc-6qj.2).
It provides the T3 platform pieces of `docs/07-integration-tests.md` §1.2: agentgateway with
the Gateways `adc-edge`, `adc-internal`, `adc-ingress` and `adc-egress` (`06` §2.2, §6.1; `04`
§9.2–§9.3), and kagent in `trusted-proxy` mode watching the runtime namespace `adc-runtime`.

```sh
deploy/dev-cluster/platform/gateway/install.sh          # all steps, idempotent (~4 min from nothing)
deploy/dev-cluster/platform/gateway/install.sh kagent   # one step (crds agentgateway gateways kagent
                                                        #   modelconfig runtime https privateca)
deploy/dev-cluster/platform/gateway/smoke.sh            # PASS/FAIL/PENDING per check; one tiny LLM call
SKIP_LLM=1 deploy/dev-cluster/platform/gateway/smoke.sh # without the LLM call
```

Needs: the cluster from `deploy/dev-cluster/up.sh`, `/usr/local/bin/helm`, `jq`, `curl`,
`openssl`, `~/.secrets/claude-api-key`. Steps `https` and `privateca` use area net's
cert-manager, ClusterIssuers and `export-ca.sh`; they skip with a note if those are missing.

## Versions

| Component | Version | Why |
| --- | --- | --- |
| Gateway API CRDs | v1.7.0, **standard** channel (`standard-install.yaml`, server-side apply) | agentgateway 1.8.x supports Gateway API 1.5–1.7; the experimental channel is not needed (v1.7.0 standard already has ListenerSet, TCPRoute, TLSRoute, BackendTLSPolicy) |
| agentgateway (`agentgateway-crds`, `agentgateway` from `oci://cr.agentgateway.dev/charts`) | v1.8.1 | the version `docs/research/agentgateway.md` was researched against (kagent-collab used v1.7.0) |
| kagent (`kagent-crds`, `kagent`) | **v1.1.0-beta1** (pre-release, 2026-12-11) | first release containing both research commits: `573be104` (kagent-harness research) and `f5926c88` (kagent-modelconfig research) are ancestors of the tag (`gh api .../compare`: 13 / 6 commits behind it). v1.0.2 (latest stable) does not contain them (diverged), and lacks v1alpha3 features the research relies on (`Agent.spec.workspace`) |
| Substrate (`substrate-crds`, `substrate-podcert`, `substrate-atelet`, `substrate`) | 1.1.0-rc.1; worker image `ghcr.io/kagent-dev/substrate/ateworker-gvisor:v1.1.0-rc.1` | what `kagent install` v1.1.0-beta1 installs |
| kagent CLI | v1.1.0-beta1 `kagent-linux-amd64`, SHA-256 `74132dcf…8b0b` (pinned in `install.sh`) | cached in `~/.cache/agent-dev-console/kagent-v1.1.0-beta1/`, not in git |
| Model | `claude-haiku-5-5` | cheapest current Anthropic model (`GET /v1/models`) |

## What it creates

| Namespace | Objects |
| --- | --- |
| cluster | Gateway API CRDs; agentgateway CRDs (`AgentgatewayBackend`, `AgentgatewayPolicy`, `AgentgatewayParameters`, `AgentgatewayModel`); GatewayClass `agentgateway` (controller `agentgateway.dev/agentgateway`); kagent CRDs (`api.kagent.dev/v1alpha3`); Substrate CRDs (`ate.dev/v1`) |
| `agentgateway-system` | agentgateway controller (1 replica) |
| `adc-system` (console namespace fixture) | Gateways (below), `AgentgatewayParameters adc-clusterip` (Service type ClusterIP), `AgentgatewayPolicy adc-gateways-tracing`, Certificates `adc-edge-tls`, `adc-internal-tls` |
| `kagent` | `kagent-controller` (A2A/HTTP + gRPC on Service `kagent-controller:8083`), bundled PostgreSQL `kagent-postgresql`, WorkerPool `kagent-default`, Harness `kagent-default`, ModelConfig `default-model-config` (Anthropic `claude-haiku-5-5`, Secret `kagent-anthropic`, hand-made) |
| `ate-system`, `podcertificate-controller-system` | Substrate (API server, controller, IdP, atelet, atenet router/egress, credential provider, RustFS for snapshots) and the pod-certificate controller, as `kagent install` sets them up |
| `adc-runtime` (runtime namespace fixture; label `ate.dev/api-access=true`) | WorkerPool `kagent-default` (1 gVisor worker), Harness `adc-kagent` (the single Harness of `06` §1.1, by hand until the console chart renders it), smoke objects: Secret `gw-smoke-anthropic` (hand-made), ModelConfig `gw-smoke-anthropic` (`maxTokens: 32`), Agent `gw-smoke` |

### Gateways (all `gatewayClassName: agentgateway`, namespace `adc-system`)

agentgateway names each Gateway's Deployment and Service after the Gateway (answers `06` V-2):

| Gateway | Role | Service | Listeners |
| --- | --- | --- | --- |
| `adc-edge` | external side ingress; origin of the Cloudflare tunnel | `adc-edge.adc-system.svc`, LoadBalancer (MetalLB 172.18.250.2) | `http` :80, `https` :443 (cert `adc-edge-tls` from `adc-private-ca`, SANs = the Service names) |
| `adc-internal` | internal side ingress | `adc-internal.adc-system.svc`, LoadBalancer (MetalLB 172.18.250.1) | `http` :80, `https` :443 (cert `adc-internal-tls`: Let's Encrypt `*.int.shareplay.com`, DNS-01 via `letsencrypt-cloudflare`) |
| `adc-ingress` | inbound A2A gateway in front of kagent | `adc-ingress.adc-system.svc:8080`, ClusterIP | `http` :8080 |
| `adc-egress` | egress gateway for Connections | `adc-egress.adc-system.svc:8080`, ClusterIP | `http` :8080 |

All listeners allow routes from the same namespace only (`06` §2.2, §6.1). No HTTPRoutes or
`AgentgatewayBackend adc-kagent-a2a` yet: those are the console chart's (or a spike's).

## kagent

Installed with the released CLI (`kagent --config kagent-cli.yaml install --profile minimal`),
because the chart alone does not install what kagent 1.1 needs: Substrate, PostgreSQL and
their certificate pools (`go/core/pkg/install/plan.go`). The CLI gets a kubeconfig file holding
only this cluster. Our values (`kagent-values.yaml`, `substrate-values.yaml`):

* `config.server.auth.mode: trusted-proxy` (`06` §6.4, ADR-004). Callers send
  `Authorization: Bearer <JWT>`; the signature is not verified; principal from `sub`.
* `global.watchNamespaces: [kagent, adc-runtime]`: Roles (not ClusterRoles) in both
  namespaces and the controller watch scoped to them (`06` §1.1).
* Substrate `credentialProvider.namespacePolicies` grants atespace `adc-runtime` the Secrets in
  `adc-runtime` (and keeps the CLI's `kagent` grant). **Without it every model call of an Agent
  in `adc-runtime` fails with `403 Forbidden actor egress policy denied`.** The console's
  runtime namespace needs the same grant on every install (platform prerequisite; the
  install docs and `04` §9.5 do not mention it yet).
* `Agent.spec.harnessRef` and `Harness.spec.substrate.workerPoolRef` are namespace-local, so
  the runtime namespace needs its own WorkerPool (`manifests/runtime.yaml`).
* Minimal: no example agents, no `kagent-tools`, no UI, no codex/claude Harnesses.
* OTel: controller traces and metrics over OTLP gRPC to `otel-collector.otel.svc:4317`;
  agent runtimes over OTLP HTTP to `otel-collector.otel.svc.cluster.local:4318`.
* API key: the CLI insists on `ANTHROPIC_API_KEY` and hands it to Helm; `install.sh` gives it
  a placeholder and leaves `providers.anthropic.apiKeySecretRef` empty, so the chart renders
  no Secret. Step `modelconfig` creates `kagent/kagent-anthropic` from the key file and patches
  `apiKeySecret`/`apiKeySecretKey` into `default-model-config` (Helm keeps fields it never
  rendered). Rerun `install.sh kagent modelconfig` together.

Calling an Agent (what `smoke.sh` does):

```sh
kubectl --context kind-agent-dev-console-dev -n kagent port-forward svc/kagent-controller 18083:8083 &
curl http://127.0.0.1:18083/agents/adc-runtime/gw-smoke -H 'A2A-Version: 1.0' \
  -H "Authorization: Bearer <JWT with sub>" -H 'Content-Type: application/json' \
  -d '{"jsonrpc":"2.0","id":1,"method":"SendMessage","params":{"message":{"messageId":"<uuid>","role":"ROLE_USER","parts":[{"text":"ping"}]}}}'
```

## Tracing

`AgentgatewayPolicy adc-gateways-tracing` (`frontend.tracing`, OTLP gRPC to
`otel-collector.otel.svc.cluster.local:4317`, random sampling on, `service.name=agentgateway`)
targets all four Gateways; Accepted on all four.

## Private CA (00 §20.4)

agentgateway has no global trust store setting; trust is per policy. Area net's `export-ca.sh`
writes ConfigMap `adc-private-ca` (key `ca.crt`, the public certificate of ClusterIssuer
`adc-private-ca`) into `adc-system`. A route to an in-cluster HTTPS origin whose certificate is
from that CA attaches an `AgentgatewayPolicy` (namespace `adc-system`) like:

```yaml
spec:
  targetRefs: [{group: agentgateway.dev, kind: AgentgatewayBackend, name: <backend>}]   # or the HTTPRoute
  backend:
    tls:
      caCertificateRefs: [{name: adc-private-ca}]   # ConfigMap, key ca.crt
      # sni: <host> if it differs from the destination
```

(`kubectl explain agentgatewaypolicy.spec.backend.tls`; a Gateway API `BackendTLSPolicy` with
`validation.caCertificateRefs` to the same ConfigMap is the standard alternative.) Not
configured for any backend yet: there are no HTTPS backends in this area.

## Smoke result (2026-12-12)

All PASS: 14 CRDs; GatewayClass Accepted; agentgateway, kagent controller, PostgreSQL and
Substrate Available; kagent `trusted-proxy`; kagent Roles in `adc-runtime`; both ModelConfigs
Accepted; 4 Gateways Programmed with Deployment/Service named after them; MetalLB addresses
172.18.250.2 (`adc-edge`) and 172.18.250.1 (`adc-internal`); https listeners resolved on both
(the Let's Encrypt wildcard was issued in ~80 s); tracing policy Accepted on 4 Gateways; OTel
collector Service present; ConfigMap `adc-private-ca` present; Agent `gw-smoke` Ready; A2A
`SendMessage` through `kagent-controller:8083` with a trusted-proxy JWT answered `pong`.

## Notes for the spikes

* `sub` in the trusted-proxy JWT, `Authorization: Bearer`, works directly on kagent (SP-05 still
  has to check the path through `adc-ingress`'s `a2a` backend).
* kagent's A2A answer for a sync `SendMessage` is `result.task` with `status.state`
  (`TASK_STATE_COMPLETED` / `TASK_STATE_FAILED`) and the agent's words in `status.message.parts`
  or `artifacts`; an LLM failure is a completed JSON-RPC call with a FAILED task, not an error.
* Each agent runtime asks for 1 CPU / 1 GiB (`config.runtimeDefaults`); the worker is gVisor.
