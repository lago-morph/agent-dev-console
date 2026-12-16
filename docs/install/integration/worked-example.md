# Worked example: the owner's platform

The only tested environment: the owner's MVP install, a kind cluster `agent-dev-console-mvp`
on one host behind a Cloudflare tunnel, built by the scripts in
[`platform/`](../../../platform/README.md) with the console values in
[`charts/adc/ci/values-mvp.yaml`](../../../charts/adc/ci/values-mvp.yaml). Read it with the
[interface-point map](README.md#2-interface-point-map): the first table shows what fills each
point here; the second lists every owner-specific name and the file that sets it, so an agent
reusing a script or the values file knows what to change.

No secret value is in this file or in the repository: the owner's secrets are files under
`~/.secrets/` on the host and entries in the cluster's Vault, and the scripts pipe them without
printing them (`platform/README.md`; `docs/test-infrastructure.md`).

## 1. Each interface point on the owner's platform

| Point | What provides it | Scripts | Values in `values-mvp.yaml` |
|---|---|---|---|
| Cluster | kind, one node, Calico (VXLAN), pod subnet 10.244.0.0/16, service subnet 10.96.0.0/12 | `platform/cluster.sh`, `kind-config.yaml`, `calico-installation.yaml` | — |
| Runtime | kagent with Substrate (`kagent install --profile minimal`, `trusted-proxy`), agentgateway with GatewayClass `agentgateway`, WorkerPool `kagent-default` in `adc-runtime` | `platform/gateway/install.sh` (`kagent-values.yaml`, `substrate-values.yaml`, `agentgateway-values.yaml`, `manifests/runtime.yaml`) | `namespaces.runtime: adc-runtime`, `namespaces.labels.runtime`, `runtime.kagent.namespace: kagent`, `.a2aHost` |
| Images | console and proxy built locally with tag `dev` and `kind load docker-image`; harness pushed to the in-cluster registry (Service `adc-registry/registry`, ClusterIP `10.96.200.10:5000`) and referenced by digest | `platform/registry/install.sh`; `images/harness` | `console.image`, `adc-inbound-proxy.image`, `runtime.kagent.harness.image` |
| Secret store | Vault (KV v2 at `adc/`, in-cluster only, `http://vault.vault.svc:8200`) behind ESO's `ClusterSecretStore platform-store`; Vault auth `kubernetes`, role and policy `eso` | `platform/vault/`, `platform/eso/` | `secrets.storeRef: {kind: ClusterSecretStore, name: platform-store, create: false}`; the `externalSecret` blocks of `gitops.credential` and `auth.oidc.clientSecret`; `adc-inbound-proxy.identityJwt.signingKey` keeps its chart default (`platform-store`, `adc/inbound-identity-key`) |
| Ingress | Cloudflare tunnel `agent-dev-console-mvp` (cloudflared in namespace `cloudflared`, 2 replicas) forwarding both public hosts to the chart's Gateway `adc-edge` port 80 (`http://adc-edge.adc-system.svc.cluster.local:80`); internal side on the chart's Gateway `adc-internal` (https 443) with a MetalLB address; both Gateways class `agentgateway` ([ingress.md](ingress.md) §6) | `platform/tunnel/`, `platform/net/` (MetalLB pool `172.18.250.64/26`) | `ingress.profile: gateway`, `ingress.gateway` (`create: true`, `listenerPort: 80`, no TLS Secret, so listener `http`); `inbound.external.ingress` set explicitly (`create: true` on `adc-edge`, `sectionName: http`); `inbound.internal.ingress` set explicitly (`create: true`, own Gateway `adc-internal`); the chart defaults have no side `ingress` |
| DNS, internet zone | Cloudflare zone `shareplay.com`; external-dns `external-dns-external` (provider Cloudflare, owner id `adc-mvp-external`) publishes `adc.shareplay.com` and `adc-api.shareplay.com` as CNAMEs to the tunnel, from the target annotation on `adc-edge` ([dns.md](dns.md) §6) | `platform/net/install.sh`, `external-dns-external-values.yaml` | `endpoints.external.url`, `inbound.external.baseUrl`, `.ingress.hostname`, `ingress.gateway.annotations`; `inbound.<side>.dns` not set (informational only) |
| DNS, internal zone | BIND in the cluster (ClusterIP `10.96.0.53`), zone `mvp.int.shareplay.com`, CoreDNS forward; external-dns `external-dns-internal` (RFC 2136, owner id `adc-mvp-internal`); TLS from Let's Encrypt (DNS-01 through Cloudflare) as Secret `adc-system/adc-internal-tls`; private CA `adc-private-ca` for test origins | `platform/net/` (`bind.yaml`, `issuers.yaml`, `certificates.yaml`, `export-ca.sh`) | `inbound.internal.baseUrl`, `.ingress.hostname`, `.ingress.gateway.tls.secretName` |
| GitOps and ArgoCD | private GitHub repository `lago-morph/adc-gitops-mvp`, branch `main`, path `console`; ArgoCD in namespace `argocd` | `platform/argocd/` (`gitops-repo.sh`, `put-gitops-token.sh`) | `gitops.*` |
| IdP | "Sign in with Cloudflare": OAuth client `agent-dev-console-mvp-console`, issuer `https://dash.cloudflare.com`, scopes `openid`, `user-details.read` | `platform/idp/install.sh` | `auth.oidc.*`, `auth.adminSubjects` |
| Observability | OpenTelemetry Collector `otel-collector` (DaemonSet) in `observability`, OTLP gRPC `otel-collector.observability.svc:4317`; Loki, Tempo, Thanos behind it | `platform/telemetry/backends/`, `platform/telemetry/collector/` | `telemetry.otlp.endpoint`, `adc-inbound-proxy.telemetry.otlpEndpoint` (chart default, same collector) |
| NetworkPolicies | Calico enforces three policies: kagent A2A port, `adc-ingress` from the proxy, the proxy's external port from `adc-edge` | `platform/netpol/` | — |
| Namespaces | `adc-system` (console, release namespace) made as a plain Namespace; `adc-runtime` rendered from the chart and adopted by the install | `platform/namespaces/` | `namespaces.runtime`; release `adc` in `adc-system` |

Sources: `platform/README.md` (one section per area, and the table "Values of the MVP Helm
install that come from the platform"); `docs/04` §9.3.

## 2. Every owner-specific name and where to change it

Change these to reuse a script or `values-mvp.yaml` elsewhere. "Env" means the script already
reads an environment variable; everything else is a literal in the named file. Some names occur
in more files than the one listed (smoke checks repeat them): search the repository for the
name before relying on a change.

| Name (owner's value) | What it is | Set in | Change notes |
|---|---|---|---|
| `agent-dev-console-mvp` | kind cluster, context `kind-agent-dev-console-mvp` | `platform/lib.sh` (`CLUSTER`, `CTX`) | every script uses `k` from `lib.sh` |
| `~/.secrets/agent-dev-console-mvp/` | the host directory of this cluster's secrets | `platform/lib.sh` (`SECRETS_DIR`) | |
| `~/.secrets/agent-dev-console-mvp/vault` | Vault unseal keys and initial root token (written by `vault/init.sh`, never printed) | `platform/vault/vault-lib.sh` via `SECRETS_DIR` | move it aside before rebuilding a cluster (`platform/README.md` "Recreate from nothing") |
| `~/.secrets/agent-dev-console-mvp/github-token` | the console's git token (fine-grained, contents read/write on the GitOps repository only) | `platform/argocd/argocd-lib.sh` | env `ADC_GITOPS_TOKEN_FILE` or the path argument of `put-gitops-token.sh` |
| `~/.secrets/cloudflare` | Cloudflare API token and account id (tunnel, DNS, OAuth client, DNS-01) | `platform/tunnel/settings.sh` (`CF_SECRETS_FILE`), `platform/net/install.sh`, `platform/idp/` | another DNS or tunnel provider replaces these scripts, not just the path |
| `~/.secrets/claude-api-key` | Anthropic key for the demo and the S2 smoke Credential | `test/acceptance/demo.sh` (env `DEMO_KEY_FILE`), `test/smoke/s2/40-models.sh` (env `S2_ANTHROPIC_KEY_FILE`) | test and demo only; an install enters model keys as console Credentials |
| `shareplay.com` | the owner's Cloudflare zone | `platform/tunnel/settings.sh` (`CF_ZONE`), `platform/net/issuers.yaml`, `external-dns-external-values.yaml` | |
| `adc.shareplay.com` | console host | `platform/tunnel/settings.sh` (`CONSOLE_HOST`); `values-mvp.yaml` `endpoints.external.url`; `platform/idp/idp-lib.sh` derives the OAuth redirect URI from `CONSOLE_HOST` | the redirect URI must match `<endpoints.external.url>/auth/callback` |
| `adc-api.shareplay.com` | external Endpoint host | `platform/tunnel/settings.sh` (`ENDPOINT_HOST`); `values-mvp.yaml` `inbound.external.baseUrl`, `.ingress.hostname` | |
| `mvp.int.shareplay.com`, `adc-api.mvp.int.shareplay.com` | internal zone and internal Endpoint host | `platform/net/bind.yaml`, `external-dns-internal-values.yaml`, `certificates.yaml` (`*.mvp.int.shareplay.com`), CoreDNS block in `net/install.sh`; `values-mvp.yaml` `inbound.internal.*` | Let's Encrypt allows 5 certificates a week for the same names |
| `roadmap.shareplay.com`, `vault.shareplay.com`, `dev-console.shareplay.com`, `debug.shareplay.com` | owner hosts outside the console (roadmap board, the dev cluster's Vault, debug log Worker) | `platform/tunnel/settings.sh` (`ROADMAP_HOST`, `DEV_VAULT_HOST`), `util/` (roadmap board, debug log Worker), `deploy/dev-cluster/` (dev cluster) | not part of an install: drop them |
| `agent-dev-console-mvp` (tunnel), `agent-dev-console-dev` (dev tunnel, never touched) | Cloudflare tunnels | `platform/tunnel/settings.sh` (`TUNNEL_NAME`, `DEV_TUNNEL_NAME`) | the tunnel id (not a secret) is in ConfigMap `cloudflared/tunnel-info`, key `id`, and goes into `values-mvp.yaml` `ingress.gateway.annotations` as `<id>.cfargotunnel.com` |
| `adc-mvp-external`, `adc-mvp-internal` | external-dns owner ids | `platform/net/external-dns-*-values.yaml` | only one cluster may run each owner id against a zone (policy `sync` deletes the other's records) |
| `172.18.250.64/26` | MetalLB pool on kind's Docker network | `platform/net/metallb-pool.yaml` | kind only; a cloud load balancer replaces MetalLB |
| `10.96.0.53`, `10.96.200.10:5000` | fixed ClusterIPs of BIND and the harness registry | `platform/net/bind.yaml`; `images/harness/registry.yaml`; `values-mvp.yaml` `runtime.kagent.harness.image` | |
| `platform-store`, Vault mount `adc/`, role and policy `eso` | the ESO store and its Vault side | `platform/eso/cluster-secret-store.yaml`, `vault-policy-eso.hcl`; `values-mvp.yaml` `secrets.storeRef` and the `externalSecret` blocks | the chart's default `gitops.credential` and `auth.oidc.clientSecret` blocks also name `platform-store` (`charts/adc/values.yaml`) |
| Vault keys `adc/gitops-token` (property `token`), `adc/oidc-client-secret` (`clientSecret`, plus non-secret `clientId`), `adc/inbound-identity-key` (`value`) | the console's own secrets in the store | `platform/argocd/put-gitops-token.sh`, `platform/idp/install.sh`, `platform/vault/install.sh`; `values-mvp.yaml` and the chart defaults | Credential values are at `<secrets.remoteKeyPrefix><Credential id>`: chart default `adc/credentials/`, so `adc/credentials/<id>` (property `value`; [secret-store.md](secret-store.md) §2.4, §6) |
| `lago-morph/adc-gitops-mvp` | the GitOps repository (private, GitHub) | `platform/argocd/argocd-lib.sh`; `values-mvp.yaml` `gitops.repoUrl` | |
| `agent-dev-console-mvp-console` | Cloudflare OAuth client name; its id changes on every rebuild with a new Vault | `platform/idp/idp-lib.sh` (`OAUTH_CLIENT_NAME`); the id in `values-mvp.yaml` `auth.oidc.clientID` | |
| the owner's admin `sub` | admin subject | `values-mvp.yaml` `auth.adminSubjects` | put your own after the first sign-in ([install guide](../README.md) §5) |
| `adc-system`, `adc-runtime`, release `adc` | console namespace, runtime namespace, Helm release | `platform/namespaces/settings.sh` (env `ADC_RELEASE`, `ADC_RELEASE_NS`, `ADC_VALUES`), `platform/gateway/settings.sh` (env `ADC_RUNTIME_NS`), `platform/netpol/settings.sh` (env `ADC_CONSOLE_NS`), `platform/tunnel/settings.sh` (`CONSOLE_NS`); `values-mvp.yaml` `namespaces.runtime` | project names, not owner names, but fixed in several scripts |
| `observability`, `otel-collector` | collector namespace and release | `platform/telemetry/collector/`; `platform/gateway/settings.sh` (env `ADC_OTEL_HOST`); chart defaults of `telemetry.otlp.endpoint` and `adc-inbound-proxy.telemetry.otlpEndpoint` | |
| `8081` | the proxy's external port, admitted only from `adc-edge` | `platform/netpol/settings.sh` (env `ADC_PROXY_EXTERNAL_PORT`) | must equal `adc-inbound-proxy.instances[].ports.external` |
| `/home/claude/orch/mvp.lock`, systemd timer `adc-vault-unseal` | host-only helpers (agent lock file, Vault auto-unseal) | `docs/test-infrastructure.md` | not part of an install |

## 3. What does not carry over

* **kind specifics:** MetalLB on the Docker network, `kind load docker-image` for the console
  and proxy images, the fixed ClusterIPs. A managed cluster uses its load balancer and a registry.
* **The Cloudflare tunnel** is one way to reach a cluster that opens no port; any forwarder that
  keeps the path, body and headers works ([ingress.md](ingress.md)). Cloudflare cuts a
  response after about 125 s without bytes (`platform/README.md` "tunnel"; SP-30).
* **Vault in the cluster** is one store; any ESO provider that can read and push a property may
  replace it (secret store chapter, adc-eye.14).
* **Rebuild costs:** a rebuild from nothing takes about 18-26 minutes on the owner's host,
  replaces the OAuth client and asks Let's Encrypt for a new internal certificate
  (`platform/README.md` "Rebuild, restart and the values of the MVP install").
