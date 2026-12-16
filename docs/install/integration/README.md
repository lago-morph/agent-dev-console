# Integration guide: wiring the console into your environment

Release 0.2 (bead adc-eye.13; chapters adc-eye.14, adc-eye.15, adc-eye.16).

**Who this is for.** An AI agent asked to install the Agent Dev Console into an environment it
controls (for example AWS with kind on an EC2 node, EKS, or another Kubernetes cluster), and
the person who reviews that agent's plan before it runs. It is written as contracts and
checklists: for each interface point, what the console expects from the platform, what it
produces, which Helm values carry it, how to check it and what is not supported. Each chapter is
a short file, so an agent can load one interface point at a time.

**What it is not.** Not a replacement for the [installation guide](../README.md) (values,
login, first sign-in, upgrades), which still applies. Not a design document: the facts here are
summaries with their source; the source wins where they differ (`docs/design-index.md` for the
precedence of the design documents). Only the owner's platform is tested; everything else is
guidance (recipes, adc-eye.16).

**How to use it.**

1. Read this file: the map below, the prerequisites, the order of work and the known gaps.
2. Read [worked-example.md](worked-example.md): the owner's platform mapped to each point, with
   every owner-specific name and where to change it. It is the only tested setup.
3. For each point you replace, read its chapter and write your plan as "point → what provides it
   → values → how I will verify it". The reviewer checks the plan against the chapter.
4. Install in the order below and verify after each step.

## 1. The console in one paragraph

The console is a static configuration console (`docs/00` §1, §32): people define Workers,
Prompts, Models, Connections, GitRepositories, Credentials and Endpoints in a browser; the
console commits them as ConfigMaps, plus the kagent, agentgateway, ESO and Gateway API manifests
generated from them, into a GitOps repository; ArgoCD applies that repository to the cluster.
The console applies nothing itself and reads no runtime state except agent sessions from the
kagent controller (`docs/04` §4.4.1 item 2; [install guide](../README.md) §1). **kagent is the
only runtime** and, like agentgateway, ArgoCD, ESO and the cluster, is supplied by the platform,
not bundled (`docs/00` §32).

## 2. Interface-point map

The points follow the shape of `docs/04` §4.4 "Backend contract points": an input type built by
the generator core, one small Go interface that returns manifests (no cluster reads), one
implementation package wired only in `cmd/adc-console/compose.go`, one Helm values block, a
contract suite plus goldens, and a chapter of this guide (`docs/04` §4.4.1). A point that is only
an upstream address or a hostname has no Go interface; its contract is the values and its
chapter. The Go and test columns of `docs/04` §4.4.2 are not repeated here: an integrator
changes values and the platform, not Go code.

| Point | What the console expects from the platform | What the console produces | Helm values | Chapter |
|---|---|---|---|---|
| **Runtime** (fixed: kagent, `00` §32) | kagent with Substrate watching the runtime namespace, auth mode `trusted-proxy`, WorkerPool `kagent-default` in the runtime namespace, Substrate's credential-provider grant for the runtime namespace; agentgateway with GatewayClass `agentgateway`; the kagent controller's A2A port 8083 reachable from the console pods (`04` §9.5 step 1; [install guide](../README.md) §1) | kagent `Agent` and `ModelConfig` manifests (`06` §9.1), the agentgateway egress (Gateway `adc-egress`, one Service per Connection), the Harness, the AgentTemplate (`04` §4.4.2 row Runtime, §9.5 step 2) | `runtime.kagent.*`, `runtime.egressGateway.*`, `models.*`, `namespaces.runtime`, `namespaces.labels.runtime` | §5 below (summary) |
| **Secret store** | the External Secrets Operator (API `external-secrets.io/v1`, PushSecret `v1alpha1`) and one store the chart can name, holding the git token, the OIDC client secret and the proxy signing key, and taking Credential values (`04` §3.5, §9.1; `06` §3.1, §3.1.1) | `ExternalSecret adc-cred-<cred>` per consumer namespace; `PushSecret adc-push-<cred-id>` and value Secret `adc-push-<cred-id>` when the store is outside Kubernetes; the ExternalSecrets of the console's own secrets, plus the ArgoCD repository Secret `adc-gitops-repo` in the ArgoCD namespace (`04` §4.4.2 row Secret store); with `secrets.storeRef.create: true` the chart's in-cluster `ClusterSecretStore` and no PushSecret | `secrets.storeRef` {`kind`, `name`, `create`}, `secrets.remoteKeyPrefix`, the `externalSecret` blocks of `gitops.credential`, `auth.oidc.clientSecret`, `adc-inbound-proxy.identityJwt.signingKey` | [secret-store.md](secret-store.md) (adc-eye.14) |
| **Ingress** (console host, Endpoint sides) | something that carries HTTPS traffic for the console host to Service `adc-console` port 8080 and for each Endpoint side's base URL to the proxy instance Service and that side's port, keeping path, query, body and headers and not buffering responses: a Gateway API implementation (any class), or any forwarder (tunnel, load balancer, API gateway, function URL) (`04` §4.4.2 row Ingress; `06` §6.1, §6.2) | with `ingress.profile: gateway` the console route `adc-console` on the edge Gateway, which the chart renders (`adc-edge`, class `gatewayClassName`) or you own (`ingress.gateway.create: false`); side Gateways with `inbound.<side>.ingress.create: true`; `HTTPRoute adc-ep-<e>-<side>` per Endpoint side that has `inbound.<side>.ingress` (GitOps commit; absent by default = no route) | `endpoints.external.url`, `inbound.<side>.baseUrl`, `inbound.<side>.ingress`, `ingress.profile` (`gateway` \| `none`), `ingress.gateway.*`, `adc-inbound-proxy.instances`, `adc-inbound-proxy.streaming` | [ingress.md](ingress.md) |
| **DNS** (internet zone, internal zone) | someone who makes the console host and one hostname per side resolvable for their callers: static records (required for names no route carries), or a controller that reads Gateway API route hostnames (external-dns with any provider; publishes only Accepted routes, record target from the Gateway) (`04` §4.4.2 row DNS; `06` §6.2) | no records: only the hostnames on the routes above; `inbound.<side>.dns` is informational and changes no manifest | `endpoints.external.url`, `inbound.<side>.ingress.hostname`, `inbound.<side>.dns`, `ingress.gateway.annotations`, the Gateways' `tls.secretName` | [dns.md](dns.md) |
| **GitOps and ArgoCD** (configuration only, `04` §4.4.2) | an https git repository with an empty path and a token that may push to it; ArgoCD in the cluster ([install guide](../README.md) §1, §3) | commits under `gitops.path` (ConfigMaps and generated manifests, `05` §8); the chart's AppProject `adc` and Application `adc-objects`, and the ArgoCD repository Secret `adc-gitops-repo` (`charts/adc/templates/argocd.yaml`) | `gitops.repoUrl`, `.branch`, `.path`, `.commitAuthor`, `.credential`, `.argocd.*` | this file and [worked-example.md](worked-example.md) |
| **IdP (OIDC)** (configuration only) | any OIDC issuer with discovery and the authorization code flow; one client with redirect URI `<endpoints.external.url>/auth/callback`; only the ID token's `sub` is needed ([install guide](../README.md) §4) | nothing in the cluster; the console's login session | `auth.oidc.issuerURL`, `.clientID`, `.scopes`, `.clientSecret`, `.groupsClaim`, `auth.adminSubjects`, `auth.adminGroup` | [install guide](../README.md) §4 (Cloudflare tested, Google as an untested example) |
| **Observability** (configuration only) | an OTLP endpoint (gRPC by default) reachable from the console and proxy pods; optional ([install guide](../README.md) §1) | traces and metrics of the console (`telemetry.otlp.endpoint`, when `telemetry.otlp.protocol` is `grpc`) and of the proxy over OTLP gRPC, with W3C trace context on their outbound HTTP calls; traces of the chart's agentgateway Gateways (`telemetry.agentgateway.configureTracing`); JSON logs with trace ids of the console and the proxy on stdout, for a collector to pick up | `telemetry.otlp.endpoint`, `.protocol`, `telemetry.resourceAttributes`, `adc-inbound-proxy.telemetry.otlpEndpoint` (must name the same collector: a sub-chart cannot read the parent's values, `charts/adc/values.yaml`) | [recipes.md](recipes.md) (adc-eye.16) |
| **Images and registry** (configuration only) | a registry the cluster pulls the console and proxy images from, and one that Substrate's node daemon reaches for the harness image, which must be digest-pinned and built for the installed kagent release (`images/harness/README.md`; `04` §9.5 step 1) | nothing | `console.image`, `adc-inbound-proxy.image`, `runtime.kagent.harness.image`, `global.imageRegistry`, `global.imagePullSecrets` | §3 below; known gap 1 |
| **LLM routing** (`04` §4.4.3) | nothing extra: the runtime calls the model provider (or an LLM proxy the platform runs) at the Model's `baseUrl` | kagent `ModelConfig adc-model-<m>` | `models.providers.*` | `docs/04` §4.4.3; proxy integration is adc-dqr.9 (0.3) |

Two rows of `docs/04` §4.4.2 are not interface points for an integrator: the **storage backend**
(`storage.backend: configmap`, the only implementation) and the **inbound proxy routing table**
(ConfigMap `adc-inbound-routes`, read by the bundled proxy; nothing to wire).

## 3. Prerequisites

Before the plan, check that the environment can provide each of these; the
[install guide](../README.md) §1 has the full table with the owner's script per piece.

* A Kubernetes cluster with a NetworkPolicy-enforcing CNI (the owner uses Calico): kagent
  accepts unsigned identity JWTs, so NetworkPolicies are what stop a workload that goes around
  the Inbound Auth Proxy (`platform/README.md` "netpol"; `04` §7).
* Gateway API CRDs, agentgateway, kagent with Substrate at the versions in
  [`platform/versions.yaml`](../../../platform/versions.yaml) (use those; do not choose a
  version yourself).
* ArgoCD; the External Secrets Operator and one secret store; optionally cert-manager,
  external-dns and an OpenTelemetry Collector.
* A git repository and a push token; an OIDC client; a model provider API key (0.2 ships the
  Anthropic provider only).
* Images: build `cmd/adc-console/Dockerfile`, `cmd/adc-inbound-proxy/Dockerfile` and
  `images/harness` (`make harness-image`) and push them to your registry; no published images
  exist (known gap 1).
* Tools: Helm 3 (`make` pins 3.16.4), kubectl, Docker for the image builds.

## 4. Order of work

Follows `docs/04` §9.5 "Bootstrap order".

1. **Cluster and CNI.**
2. **Platform pieces** in this order: Gateway API CRDs and agentgateway; kagent with Substrate
   (runtime namespace watched, `trusted-proxy`, WorkerPool, credential-provider grant); the
   harness registry; the secret store and ESO with its store; ArgoCD; optionally cert-manager,
   DNS, the collector; NetworkPolicies. The runtime namespace is the chart's
   (`charts/adc/templates/namespaces.yaml`), but kagent's Roles and the WorkerPool must exist in
   it before the console is installed: create it first from the chart and let the install adopt
   it, as the owner's area `namespaces` does (`platform/README.md` "namespaces").
3. **Secrets into the store** before the install: the git token, the OIDC client secret and the
   proxy signing key ([install guide](../README.md) §3; `platform/README.md` table "Values of
   the MVP Helm install that come from the platform", row `identityJwt.signingKey`).
4. **Images** built and pushed; harness referenced by digest.
5. **Values file** from [`charts/adc/ci/values-mvp.yaml`](../../../charts/adc/ci/values-mvp.yaml),
   changing every owner-specific value ([worked-example.md](worked-example.md)).
6. **`helm install adc charts/adc -n <console-ns> --create-namespace -f <values>`**.
7. **Ingress and DNS** pointing at the console Service or Gateway and the proxy (chapters).
8. **Verify** (§6), then a person signs in once (known gap 2).

## 5. Runtime (kagent): what the platform must provide

Summary of the install table ([install guide](../README.md) §1) and `docs/04` §9.5 step 1.

* kagent with Substrate, watching the runtime namespace (`namespaces.runtime`), auth mode
  `trusted-proxy`; values `runtime.kagent.namespace` and `.a2aHost` name where it runs.
* A WorkerPool `kagent-default` in the runtime namespace (`runtime.kagent.harness.workerPool`)
  and the snapshot location of the platform's bucket (`.snapshotLocation`).
* Substrate's credential-provider grant for the runtime namespace: without it every model call
  fails with `403 actor egress policy denied` (`04` §9.5 step 1).
* The runtime namespace labels your runtime needs (`namespaces.labels.runtime`; the owner:
  `ate.dev/api-access: "true"`).
* If NetworkPolicies guard the kagent controller's port 8083, admit the console pods
  (`app.kubernetes.io/name=adc-console`) for the session viewer and the Gateway `adc-ingress`
  pods for agent calls (`platform/README.md` "netpol").
* If NetworkPolicies or a firewall limit egress: the console pods reach the Kubernetes API, the git remote, the IdP,
  the kagent controller and the collector; the Inbound Auth Proxy reaches the git provider's API
  (`api.github.com`, `https://<host>/api/v3`, `api.bitbucket.org`) when a Worker uses the
  pull-request filter ([install guide](../README.md) §6; `docs/00` §34 item 6).

## 6. Verifying an install

Every check here is read-only. Replace `<ctx>`, `<console-ns>` and `<runtime-ns>`.

1. Workloads available: `kubectl --context <ctx> -n <console-ns> get deploy adc-console
   adc-inbound` ([install guide](../README.md) §5); readiness probes are `/readyz` on the
   console's `health` port and the proxy's `ops` port (`charts/adc/templates/console.yaml`,
   `charts/adc-inbound-proxy/templates/instances.yaml`).
2. Start-up checks passed: the console checks its values, the required Secrets, the git clone
   and push, the IdP discovery, the model catalog and the proxy instances, and logs the failing
   one (`04` §9.5 step 3): `kubectl --context <ctx> -n <console-ns> logs deploy/adc-console`.
3. Secrets synced: `kubectl --context <ctx> -n <console-ns> get externalsecret` shows every
   ExternalSecret `SecretSynced`.
4. GitOps: the repository has `<gitops.path>/README.md`, the kind directories and
   `generated/` after the first start; the ArgoCD Application `adc-objects` is `Synced` and
   `Healthy` (`kubectl --context <ctx> -n <argocd-ns> get application adc-objects`).
5. Gateways and routes: `kubectl --context <ctx> -n <console-ns> get gateway,httproute`; every
   route `Accepted` (DNS controllers publish only accepted routes, `platform/README.md` "DNS").
6. Reachability: `https://<console host>/` serves the UI; every Endpoint side's
   `<baseUrl>/<anything>` answers 404 from the proxy before any Endpoint exists (`04` §9.5
   step 3).
7. First sign-in by a person: open the console URL, sign in, read `subject` from
   `<console URL>/api/v1/me`, add it to `auth.adminSubjects`, `helm upgrade`
   ([install guide](../README.md) §5).
8. First objects as admin (Credential, Model, Worker): the Runtime Agent `<worker>-<model>`
   appears in the runtime namespace once ArgoCD synced ([install guide](../README.md) §5).

## 7. Known gaps

The owner answered the three questions of bead adc-dqr.14 on 2026-12-16 (`docs/00` §34 items
2-4). These gaps stay; this is how an integrating agent works with each.

1. **No published images or chart.** The owner does not maintain images: there are no published
   console, proxy or harness images and no published chart (`docs/00` §34 item 2). The build
   files are provided: `cmd/adc-console/Dockerfile`, `cmd/adc-inbound-proxy/Dockerfile` and
   `images/harness` (`make harness-image`; `images/harness/README.md`). Build the three images
   (§3), push them to your own registry and install the chart from a checkout of this
   repository. The harness image must match the kagent release in `platform/versions.yaml` and
   be referenced by digest.
2. **No non-interactive API login.** Whether the console will have an API interface for agents
   or tools at all is undecided; it is a possible future development (bead adc-bqu.3; `docs/00`
   §34 item 3). Today the console signs in only with the browser OIDC authorization code flow.
   An agent installs and verifies the platform with kubectl (§6, steps 1-6); a person signs in
   once for the admin subject and the first objects. In a throwaway test cluster an agent can
   use the test IdP `mock-oidc` and the smoke overlay (`test/stubs/mock-oidc/README.md`,
   `test/smoke/README.md` "Slice 1"); never on a console people use, as it replaces the real
   login.
3. **The platform scripts are a worked example.** The scripts in `platform/` build the owner's
   platform (and the test environment) on kind with the owner's names; they are a worked
   example, not an installer, and anyone using them elsewhere has to adapt them (`docs/00` §34
   item 4). In production every platform piece (cluster, CNI, Gateway API and agentgateway,
   kagent, ArgoCD, ESO and the secret store, DNS, TLS, the collector) is provided by the
   operator's environment; the console never builds them. [worked-example.md](worked-example.md)
   lists every owner-specific name and the file that sets it; change those to reuse a script, or
   follow the same steps with your environment's tools. Configurable scripts for contributors'
   development environments are a separate idea for release 0.3 (bead adc-dqr.29).

Interface traps that release 0.2 removed (`docs/04` §4.4.2, owning beads): the Credential
remote key shape and the store kind (adc-eye.10), the edge profile, the console route on a
bring-your-own Gateway and implicit side routes (adc-eye.11), and the DNS values wording
(adc-eye.12). The chapters describe 0.2; an install of 0.1 follows the upgrade notes in the
[install guide](../README.md) §7.

## 8. Files

| File | What | Bead |
|---|---|---|
| README.md | this file: map, prerequisites, order, verification, known gaps | adc-eye.13 |
| [worked-example.md](worked-example.md) | the owner's platform per point; every owner-specific name and where to change it | adc-eye.13 |
| [secret-store.md](secret-store.md) | the secret store point | adc-eye.14 |
| [ingress.md](ingress.md) | the ingress point | adc-eye.15 |
| [dns.md](dns.md) | the DNS point | adc-eye.15 |
| [recipes.md](recipes.md) | other environments (AWS, other stores, Route 53, API gateways, external observability), untested | adc-eye.16 |
