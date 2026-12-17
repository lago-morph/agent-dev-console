# MVP platform (C11)

The platform the console is installed onto for the MVP (docs/00-inputs.md §21, §22.3; 04 §9.3,
§9.5): a fresh kind cluster **`agent-dev-console-mvp`** (context `kind-agent-dev-console-mvp`) on
the owner's ai-sandbox host, next to the spike cluster `agent-dev-console-dev`, which these
scripts never touch. Built from the spike environment's scripts (`deploy/dev-cluster/` on branch
`claude/spikes`) at the versions pinned in [versions.yaml](versions.yaml).

No secret is in this directory or printed by its scripts. Host secrets of this cluster, when a
later bead needs them, go under `~/.secrets/agent-dev-console-mvp/` (`SECRETS_DIR` in
`lib.sh`), never under the dev cluster's `~/.secrets/agent-dev-console/`.

## Layout

| Path | What |
| --- | --- |
| `versions.yaml` | Every platform version and image digest (bead adc-wrk). Scripts read it with `pin <dotted.path>` (`lib.sh`); no version is repeated in a script. |
| `lib.sh` | Shared settings (`CLUSTER`, `CTX`, `SECRETS_DIR`, `AREAS`) and helpers `k` (kubectl with `--context`), `pin`, `log`, `die`. Sourced, not run. |
| `cluster.sh`, `kind-config.yaml`, `calico-installation.yaml` | Creates (or converges) the kind cluster and installs Calico. |
| `cluster-smoke.sh` | Smoke test of the cluster (below). |
| `up.sh` | Builds or converges everything: `cluster.sh`, then each area's `install.sh` in `AREAS` order. |
| `smoke.sh` | Runs `cluster-smoke.sh`, then each area's `smoke.sh`; ends with `PLATFORM PASS` or `PLATFORM FAIL: <areas>`. |
| `<area>/install.sh` | One per platform area (later beads): idempotent, converges, can run alone. |
| `<area>/smoke.sh` | One per area: prints `PASS <check>` / `FAIL <check> (got ..., want ...)` per check, `ALL PASS` or `<n> FAILED`, exit 1 on any FAIL; cleans up its test objects unless `KEEP=1`. |

A new area adds `platform/<area>/{install.sh,smoke.sh}` (sourcing `../lib.sh`), and a section to
"Smoke results" below. The order of all planned areas is already fixed in `AREAS` (`lib.sh`);
`up.sh` and `smoke.sh` skip an area until its scripts exist. A new area outside that list
needs a change to `AREAS`.

## Prerequisites

The host's kind, kubectl and Docker as installed by ai-sandbox (never install your own), the
node image `ai-sandbox-kind-image` (`cluster.sh` stops if it differs from
`kubernetes.kindNodeImage` in `versions.yaml`: ask the owner), `awk`, and network access to
`raw.githubusercontent.com` and the image registries. Before creating the cluster check the
host: `nproc`, `free -h`, `df -h /`, `docker system df`.

Every script passes `--context kind-agent-dev-console-mvp` and never switches the current
context. `kind create cluster` itself makes the new context current once, at creation.

## Cluster (`cluster.sh`)

| Where | What |
| --- | --- |
| Docker | kind cluster `agent-dev-console-mvp`, one control-plane node, node image `kubernetes.kindNodeImage`, API server on 127.0.0.1, default CNI off, kube-proxy iptables, pod subnet 10.244.0.0/16, service subnet 10.96.0.0/12, no extraPortMappings (`kind-config.yaml`) |
| cluster | Calico `calico.version` via the tigera operator (`operator-crds.yaml` and `calico.install` from the Calico release); Installation with VXLAN, no BGP, IP pool 10.244.0.0/16; APIServer, Goldmane, Whisker (`calico-installation.yaml`) |

Create or converge (idempotent: an existing cluster is kept and Calico re-applied):

```sh
platform/cluster.sh     # or platform/up.sh for everything
platform/smoke.sh       # or platform/cluster-smoke.sh for the cluster only
```

Recreate from nothing: see "Rebuild, restart and the values of the MVP install" below.

## Rebuild, restart and the values of the MVP install (bead adc-njl.13)

**Recreate from nothing** (never touches `agent-dev-console-dev`):

1. Check the host: `nproc`, `free -h` (the platform needs about 8 GB), `df -h /`,
   `kind get clusters`.
2. Delete only this cluster: `kind delete cluster --name agent-dev-console-mvp`.
3. Move this cluster's Vault master secrets aside, or the new Vault will not match them:
   `mv ~/.secrets/agent-dev-console-mvp/vault ~/.secrets/agent-dev-console-mvp/vault.$(date +%Y%m%d-%H%M%S)`.
   Keep `github-token` there (it is copied into the new Vault).
4. `platform/up.sh`, then `platform/smoke.sh` (want `PLATFORM PASS`), then `platform/up.sh`
   again (must change nothing: `already set`, `kept`, `unchanged`).

What carries over and what is new after a rebuild:

| Object | After a rebuild |
| --- | --- |
| Cloudflare tunnel `agent-dev-console-mvp` and its ingress rules | Found by name and reused; same tunnel id; a new token Secret from the API |
| DNS records of the console and Endpoint hosts | external-dns (owner `adc-mvp-external`) keeps or rewrites them once the chart's routes exist |
| OAuth client `agent-dev-console-mvp-console` | **Replaced**: the new Vault has no secret for it, so `idp/install.sh` deletes it and makes a new one. Its new id goes into `auth.oidc.clientID` |
| Wildcard certificate `*.mvp.int.shareplay.com` | Issued again by Let's Encrypt production: at most 5 per week for the same names (used 2026-12-12 in the cloud sandbox and 2026-12-14 on this host). Rebuild rarely |
| Vault | New keys and root token (step 3); KV entries written again by the install scripts (git token, OAuth client secret) |
| GitOps repo `lago-morph/adc-gitops-mvp` | Unchanged (on GitHub) |

**Recorded rebuild from nothing (2026-12-14, host, bead adc-njl.13)**: steps 1-4 above with
`agent-dev-console-mvp` deleted and the old master-secrets file moved to `vault.<timestamp>`.

| Run | Result |
| --- | --- |
| `up.sh` #1 (from nothing) | exit 0, **17m53s** (1073 s); kagent's install retried once by `gateway/install.sh` (PostgreSQL "shutting down" during its first start); tunnel id unchanged (`e0ca3b1c-...`); a third Let's Encrypt production certificate for `*.mvp.int.shareplay.com` this week; OAuth client replaced (new id `671de67937c609341199c4c0f37be7bd`) |
| `smoke.sh` #1 | 8m47s, 212 PASS, **2 FAIL** (net): ConfigMap `adc-runtime/adc-private-ca` missing (area net runs before gateway creates `adc-runtime`; fixed then in `gateway/install.sh`; since adc-njl.17 area namespaces makes `adc-runtime` before net), and the TLS handshake on the fresh stand-in `adc-internal` tried once before its https listener was up (fixed: `net/smoke.sh` retries it for up to 90 s); `net/smoke.sh` alone then ALL PASS |
| `up.sh` #2 | exit 0, 2m30s, changed nothing (ConfigMaps re-applied unchanged) |
| `smoke.sh` #2 | 7m37s, **`PLATFORM PASS`, 214 PASS, 0 FAIL, 0 SKIP**: cluster 8, tunnel 14, net 46, gateway 31, vault 11, eso 16, telemetry/backends 11, telemetry/collector 16, argocd 24, idp 13, netpol 24 |
| restart check | `vault-0` deleted: the host timer `adc-vault-unseal` (runs `platform/vault/unseal.sh` of the main checkout every 2 min) unsealed it with the new keys file 1m42s later |
| test stubs | `test/stubs/deploy/install.sh kind-agent-dev-console-mvp` (36 s), then `smoke.sh`: 30 of 30 PASS (`install.sh` now waits for echo-origin's https listener) |

**Recorded rebuild from nothing (2026-12-14 22:38, host, bead adc-cqp.4, acceptance)**: steps 1-4
above from `origin/main` at `fe3f607` (`kind delete cluster`, keys file moved to
`vault.20261214-223845`); the run that proves the S2 seam fixes (`gateway/install.sh`:
`atenetEgress.upstreamCABundle`, `SSL_CERT_DIR`) and the S4 collector paths.

| Run | Result |
| --- | --- |
| `up.sh` #1 (from nothing) | exit 0, **26m15s** (1575 s; host load about 18 from other work); tunnel id unchanged (`e0ca3b1c-...`); a fourth Let's Encrypt production certificate for `*.mvp.int.shareplay.com` this week; OAuth client replaced (new id `8d935dfbadfbba48989b1a497cdc2657`) |
| `smoke.sh` #1 | 14m43s, **`PLATFORM PASS`**, 221 PASS, 0 FAIL, 2 SKIP (telemetry/collector: the console and proxy log lines, before the chart is installed) |
| `up.sh` #2 | exit 0, 6m43s, changed nothing (`unchanged` / `kept`) |

Only one cluster at a time may run external-dns with owner ids `adc-mvp-external` /
`adc-mvp-internal` (see DNS): with policy `sync` two clusters delete each other's records.

**After a restart** of the host, Docker or the node: vault-0 comes back sealed; on the owner's
host the systemd user timer `adc-vault-unseal` runs `platform/vault/unseal.sh` every 2 minutes
(unit files in `deploy/dev-cluster/systemd/`; see [`docs/test-infrastructure.md`](../docs/test-infrastructure.md)), elsewhere run it
by hand. Everything else comes back by itself (the BIND zone is written again by
external-dns-internal within a minute). Then `platform/smoke.sh`.

**Values of the MVP Helm install that come from the platform** (C9, 04 §9.1):

| Value | MVP setting | From |
| --- | --- | --- |
| console host, `endpoints.external.url` | `https://adc.shareplay.com` | adc-njl.1, tunnel rule |
| `inbound.external.baseUrl` | `https://adc-api.shareplay.com` | adc-njl.1, tunnel rule |
| `namespaces.runtime`, `namespaces.labels.runtime` | `adc-runtime`, `ate.dev/api-access: "true"`: the chart's runtime Namespace (owner decision B7); area `namespaces` applies it from the chart first with Helm ownership for release `adc` in `adc-system`, so the install adopts it | namespaces (adc-njl.17) |
| release | `helm install adc charts/adc -n adc-system --create-namespace -f charts/adc/ci/values-mvp.yaml`: the release namespace is the console namespace `adc-system` (made by area `namespaces` as a plain Namespace; `--create-namespace` reuses it). Name and namespace must match `ADC_RELEASE` / `ADC_RELEASE_NS` of area namespaces, defaults `adc` / `adc-system` | namespaces |
| annotation on Gateway `adc-edge` | `external-dns.kubernetes.io/target: <id>.cfargotunnel.com`, id from ConfigMap `cloudflared/tunnel-info` key `id` (2026-12-14: `e0ca3b1c-b233-46ec-98af-bc551995c1f6`) | tunnel |
| tunnel origin | `adc-edge` Service port 80 in `adc-system` (`http://adc-edge.adc-system.svc.cluster.local:80`) | tunnel |
| `ingress.profile` | `gateway`: the chart renders `adc-edge` and the console route; cloudflared is the platform's (namespace `cloudflared`; the chart key `ingress.cloudflareTunnel` is withdrawn, adc-eye.11) | tunnel |
| internal zone and TLS | `mvp.int.shareplay.com`, Secret `adc-system/adc-internal-tls` (`*.mvp.int.shareplay.com`) for `adc-internal`'s https listener | net |
| private CA | ClusterIssuer `adc-private-ca`; root in ConfigMap `adc-private-ca` (key `ca.crt`) in `adc-system`, `adc-runtime`, `agentgateway-system` | net |
| ClusterSecretStore | `platform-store` (Vault KV v2 at `adc/`) | eso |
| `secrets.storeRef`, `secrets.remoteKeyPrefix` | `{kind: ClusterSecretStore, name: platform-store, create: false}`: Credential values go to the platform's Vault, the chart creates no store. Prefix not set, so the chart default `adc/credentials/` applies (since 0.2 the prefix carries the whole key path, adc-eye.10): a new Credential's value is the Vault entry `adc/credentials/<Credential id>` (ESO strips the leading `adc/` of the KV v2 path `adc`) | eso |
| `auth.adminSubjects` | the owner's Cloudflare subject, learned from the first sign-in (adc-cy3.3); the smoke overlay `test/smoke/s1/values-smoke.yaml` replaces it with `sub-dave` and `adminGroup: adc-admins` for mock-oidc | idp |
| `inbound.<side>.ingress` | both sides `create: true` (since 0.2 the chart generates no side route by default, adc-eye.11): internal on Gateway `adc-internal`, listener `https`, port 443, hostname `adc-api.mvp.int.shareplay.com`; external on `adc-edge`, listener `http`, hostname `adc-api.shareplay.com` | net, tunnel |
| `gitops.*` | repo `https://github.com/lago-morph/adc-gitops-mvp.git`, branch `main`, path `console`, author `adc-console-bot <adc-console-bot@noreply.invalid>`, remote key `adc/gitops-token` property `token`, ArgoCD namespace `argocd` | argocd |
| `auth.oidc.*` | issuer `https://dash.cloudflare.com`, client id from `idp/install.sh` (since the ACC rebuild of 2026-12-14 22:38: `8d935dfbadfbba48989b1a497cdc2657`; before: `671de67937c609341199c4c0f37be7bd`, `007176ef0eb436d1ec009e57dfa04490`), remote key `adc/oidc-client-secret` property `clientSecret` | idp |
| telemetry | OpenTelemetry Collector `otel-collector.observability.svc:4317` (gRPC), `:4318` (HTTP); since 0.2 the console exports traces and metrics there like the proxy (adc-eye.17) | telemetry/collector |
| harness registry | `10.96.200.10:5000` (Service `adc-registry/registry`) | gateway/registry |
| console and proxy images | `adc-console:dev`, `adc-inbound-proxy:dev` (`console.image`, `adc-inbound-proxy.image` in `values-mvp.yaml`): built from `cmd/adc-console/Dockerfile` and `cmd/adc-inbound-proxy/Dockerfile` and loaded with `kind load docker-image ... --name agent-dev-console-mvp` (ordinary pods; only the harness needs the registry). After a rebuild, `kubectl rollout restart` the Deployment (`IfNotPresent`) | host |
| `runtime.kagent.namespace`, `a2aHost` | `kagent`, `kagent-controller.kagent.svc.cluster.local` | gateway |
| Inbound Auth Proxy | pods labelled `app.kubernetes.io/name=adc-inbound-proxy`, external port 8081 (the NetworkPolicies select by these) | netpol |
| `adc-inbound-proxy.identityJwt.signingKey` | remote key `adc/inbound-identity-key` property `value`: a random key that `vault/install.sh` writes once (piped, never printed; a rerun keeps it). Without it the proxy pods cannot start (bead adc-cy3.1) | vault |

## namespaces (`namespaces/`, bead adc-njl.17)

Owner decision 2026-12-14 (review B7): the system-specific namespaces belong to the adc
chart's install; only what a production cluster would already have is outside the chart. The
chart is installed with `helm install adc charts/adc -n adc-system --create-namespace -f
charts/adc/ci/values-mvp.yaml`: the console namespace `adc-system` is the release namespace
(made by `--create-namespace`), and the chart templates only the runtime Namespace `adc-runtime`
(`charts/adc/templates/namespaces.yaml`, values `namespaces.runtime` /
`namespaces.labels.runtime`, `helm.sh/resource-policy: keep`). The platform puts objects into
both before the chart is installed (Certificate `adc-internal-tls`, ConfigMaps `adc-private-ca`,
kagent's Roles, the WorkerPool, the NetworkPolicies), so this area runs **first**:

* `namespaces/install.sh` creates `adc-system` as a plain Namespace (`helm install
  --create-namespace` accepts one that exists; Helm ownership metadata left by the earlier
  version of this area is removed). It renders the runtime Namespace from the chart itself
  (`helm template ... -n adc-system --show-only templates/namespaces.yaml` with
  `charts/adc/ci/values-mvp.yaml`), adds Helm's ownership annotations
  `meta.helm.sh/release-name: adc`, `meta.helm.sh/release-namespace: adc-system` (the chart
  sets `app.kubernetes.io/managed-by: Helm`) and applies it. The install then adopts it
  instead of failing with "exists and cannot be imported" (checked with `helm install
  --dry-run=server`; with `release-namespace: default` it fails). Settings: `ADC_RELEASE`,
  `ADC_RELEASE_NS`, `ADC_VALUES`.
* No other area creates them: `net`, `gateway` and `netpol` stop with an error if they are
  missing.
* `namespaces/smoke.sh` (7 checks): `adc-system` exists without Helm ownership metadata; the
  chart renders one Namespace; `adc-runtime` exists, carries the chart's labels,
  `helm.sh/resource-policy: keep` and the ownership of release `adc` in `adc-system`.

Recorded 2026-12-14 (host): on the rebuilt cluster `install.sh` adopted the existing namespaces;
then `adc-runtime` was deleted and `up.sh` (3m45s, exit 0) made it again through this area
before kagent (Roles, ServiceAccount, WorkerPool and CA ConfigMap back); `platform/smoke.sh`
PLATFORM PASS, 223 PASS, 0 FAIL (214 + 9 of this area). `adc-system` was not deleted: that
would issue a fourth Let's Encrypt certificate this week.

Corrected 2026-12-14 (host, after charts/adc PR #145 made the release namespace `adc-system`):
`install.sh` removed the old ownership metadata from `adc-system` and moved `adc-runtime` to
release `adc` in `adc-system` (rerun: unchanged); `helm install adc charts/adc -n adc-system
--create-namespace -f charts/adc/ci/values-mvp.yaml --dry-run=server` passes, and fails with
"cannot be imported" while `adc-runtime` still says `release-namespace: default`;
`namespaces/smoke.sh` ALL PASS (7); `platform/smoke.sh` PLATFORM PASS, 221 PASS, 0 FAIL.

## Net (`net/`, bead adc-njl.4)

`net/install.sh` (idempotent; reads `~/.secrets/cloudflare` only in a subshell, prints no secret):

| Where | What |
| --- | --- |
| `metallb-system` | MetalLB `metallb.chart.version`, L2 only (`metallb-values.yaml`); IPAddressPool + L2Advertisement `adc-mvp` = **172.18.250.64/26** (.64-.127) of kind's Docker network 172.18.0.0/16 (`metallb-pool.yaml`), disjoint from the dev cluster's 172.18.250.0/26, kagent's 172.18.255.0-231 and node addresses (172.18.0.2 upwards). `install.sh` stops if the kind network is not 172.18.0.0/16 or a container on it holds an address in the pool. |
| `cert-manager` | cert-manager `certManager.chart.version`, one replica each, with `--dns01-recursive-nameservers-only` and public resolvers 1.1.1.1 / 8.8.8.8 (`cert-manager-values.yaml`; the internal zone served in the cluster would otherwise hide the public `_acme-challenge` records). Secret `cloudflare-api-token` (key `api-token`) piped from `~/.secrets/cloudflare`. |
| cluster | ClusterIssuers (`issuers.yaml`): `adc-selfsigned`; `adc-private-ca` (CA issuer, ECDSA root `cert-manager/adc-private-ca-root`, 10 years); `letsencrypt-cloudflare` and `letsencrypt-cloudflare-staging` (ACME DNS-01 through Cloudflare, zone shareplay.com). |
| consumer namespaces | `export-ca.sh [ns...]` writes ConfigMap `adc-private-ca` (key `ca.crt`, public root only) into each namespace that exists; default `agentgateway-system adc-system adc-runtime` (console/runtime names as decided on adc-njl.1, question 5). Rerun it after a consumer namespace is created. |

### DNS (section 3 of `net/install.sh`, bead adc-njl.6)

00 §21.3, §21.4, §21.5; 04 §9.3 (ASM-15, ASM-19, ASM-20). Ported from the spike's
`deploy/dev-cluster/platform/net` and `deploy/dev-cluster/platform/gateway/manifests/certificates.yaml` (branch
`claude/spikes`) with the names decided on adc-njl.1.

| Where | What |
| --- | --- |
| `bind` | BIND `bind.version` (image `bind.images.bind`, by digest), Deployment + Service `bind` with the fixed ClusterIP **10.96.0.53** (53/UDP+TCP), authoritative for the internal zone **`mvp.int.shareplay.com`** (SOA/NS `ns.mvp.int.shareplay.com`), no recursion, no forwarders (`bind.yaml`). The zone is private to this cluster (not delegated in public DNS). Dynamic updates and zone transfers only with the TSIG key `adc-external-dns` (hmac-sha256), generated once by `install.sh` into Secret `bind/bind-tsig` (keys `secret`, `tsig.conf`, `keyname`, `algorithm`; never printed; `install.sh` refuses to run under `set -x`). BIND and both external-dns pods carry the annotation `adc.shareplay.com/secret-checksum` (SHA-256 of their Secret's data), so a changed key or token replaces them. The zone lives on an emptyDir: after a restart of the BIND pod external-dns-internal writes its records again within one interval (1 min) |
| `kube-system/coredns` | One server block at the end of the Corefile, between the lines `# adc-net begin` / `# adc-net end`: `mvp.int.shareplay.com:53 { errors; cache 10; forward . 10.96.0.53 }`. Nothing else in the Corefile is changed; CoreDNS's `reload` plugin applies it within about a minute. To undo: delete the lines from `# adc-net begin` to `# adc-net end` (`kubectl --context kind-agent-dev-console-mvp -n kube-system edit configmap coredns`) |
| `external-dns` | external-dns chart `externalDNS.chart.version`, two releases. **`external-dns-internal`** (`external-dns-internal-values.yaml`): source `gateway-httproute`, only routes on Gateway `adc-system/adc-internal`; provider `rfc2136` to 10.96.0.53 with TSIG (Secret `rfc2136-tsig`, copied from `bind/bind-tsig`) and AXFR; zone `mvp.int.shareplay.com`; owner id **`adc-mvp-internal`**. **`external-dns-external`** (`external-dns-external-values.yaml`): only routes on Gateway `adc-system/adc-edge`; provider `cloudflare` (Secret `cloudflare-api-token` from `~/.secrets/cloudflare`), domain filter `shareplay.com` excluding `int.shareplay.com`, `--cloudflare-proxied`; owner id **`adc-mvp-external`**. Both: policy `sync`, txt registry with prefix `extdns-%{record_type}-`, interval 1 min plus event trigger, no `--events-emit` and no orphan-TXT cleanup job (09 Q-64 open) |
| `adc-system` | Certificate **`adc-internal-tls`** (`certificates.yaml`): `*.mvp.int.shareplay.com` from ClusterIssuer `letsencrypt-cloudflare` (Let's Encrypt production, DNS-01 through the public zone: the challenge record is `_acme-challenge.mvp.int.shareplay.com` in Cloudflare, removed after the issue). `install.sh` needs the namespace (area namespaces) and waits up to 10 min for Ready (first issue: 1-3 min). **Secret `adc-system/adc-internal-tls`** is the one for the `https` listener of the console chart's Gateway `adc-internal` (C9 adc-b82) |

What the console chart (C9) must bring for records to appear, and what this area does not create:

* Gateways `adc-internal` and `adc-edge` in `adc-system`, whose listeners admit the generated routes
  (external-dns publishes only routes a Gateway accepted; 09 Q-63). No Gateway and no route is
  created here, so **no record exists after `install.sh`**: `adc.shareplay.com` and
  `adc-api.shareplay.com` appear in Cloudflare when the chart's routes with those hostnames are
  accepted on `adc-edge`, and `adc-api.mvp.int.shareplay.com` in BIND likewise on `adc-internal`.
* On `adc-edge` the annotation `external-dns.kubernetes.io/target: <tunnel-id>.cfargotunnel.com`,
  the id from ConfigMap `cloudflared/tunnel-info` (key `id`). On a route it is ignored (SP-29);
  without it external-dns tries an A record to the Gateway's MetalLB address, Cloudflare refuses
  it and an orphan ownership TXT stays (SP-29 case F, 09 Q-64).

What external-dns-external can change in Cloudflare: it creates records only for names that have
no record yet, and changes or deletes only records carrying its own ownership TXT
(`extdns-<type>-<name>` with `external-dns/owner=adc-mvp-external`). Records without one
(`vault.shareplay.com`, `dev-console.shareplay.com`, mail records) and the dev cluster's (owner
ids `adc-dev-external` / `adc-dev-internal`) are skipped: its log, run once with `--dry-run` at
debug level before the first real run, said `Skipping endpoint vault.shareplay.com ... because of
missing owner label (required: "adc-mvp-external")`. The Cloudflare token is the account-wide one
(owner decision on adc-njl.1, question 8) and now sits in a second Secret,
`external-dns/cloudflare-api-token`.

**Only one cluster at a time may run external-dns with these owner ids against the zone.** Both
instances run with policy `sync`: each deletes every record carrying its owner id that its own
cluster has no route for. A second cluster named `agent-dev-console-mvp` (the owner's host and
the cloud sandbox both build one) with `external-dns-external` running would therefore delete the
other's `adc.shareplay.com` and `adc-api.shareplay.com` within a minute, again and again. Before
one of them publishes records, stop the other's instance:
`kubectl --context kind-agent-dev-console-mvp -n external-dns scale deploy external-dns-external --replicas=0`
(the next `net/install.sh` there starts it again). The internal side is not affected: each
cluster has its own BIND.

Let's Encrypt allows 5 certificates per week for the same set of names: a cluster rebuilt from
nothing asks for a new `*.mvp.int.shareplay.com` each time (two issued by 2026-12-12 once the
owner's host has run this: one in the cloud sandbox, one there).

`install.sh` runs `gateway/install.sh crds` first when the Gateway API CRDs are missing
(external-dns's HTTPRoute source needs them, and `up.sh` runs area net before area gateway).

## gateway (`gateway/`, `registry/`, bead adc-njl.3)

`gateway/install.sh [step...]` (steps `crds agentgateway kagent runtime registry`, idempotent;
about 4 min from nothing, 30 s to converge) installs what 04 §9.5 step 1 asks of the platform:

| Where | What |
| --- | --- |
| cluster | Gateway API CRDs `gatewayAPI.install` (standard, server-side apply); `agentgateway-crds`; GatewayClass `agentgateway`; kagent and Substrate CRDs |
| `agentgateway-system` | agentgateway controller `agentgateway.version`, 1 replica (`agentgateway-values.yaml`, oci charts); AgentgatewayParameters `adc-platform`, the parameters of GatewayClass `agentgateway` (a Gateway's own are merged over them): ConfigMap `adc-private-ca` of the Gateway's namespace (optional) mounted at `/etc/adc-ca` and `SSL_CERT_DIR=/etc/ssl/certs:/etc/adc-ca`, so the console's egress Gateway trusts the test origins' private certificates next to the public roots (bead adc-2zg.2) |
| `kagent`, `ate-system`, `podcertificate-controller-system` | `kagent --config kagent-cli.yaml install --profile minimal` with the CLI `kagent.cli` (SHA-256 checked, cached in `~/.cache/agent-dev-console/kagent-<version>/`): kagent controller, bundled PostgreSQL, Substrate, pod-certificate controller. `kagent-values.yaml`: `config.server.auth.mode: trusted-proxy`, `global.watchNamespaces: [kagent, <runtime-ns>]`, controller OTLP gRPC to `<otel>:4317`, agent runtimes OTLP HTTP to `<otel>.cluster.local:4318`, no ModelConfig key, no UI, examples, tools or codex/claude Harnesses. `substrate-values.yaml`: `credentialProvider.namespacePolicies` grants atespace `<runtime-ns>` the Secrets in `<runtime-ns>` (without it every model call fails with `403 actor egress policy denied`) and keeps the CLI's `kagent` grant; `atenetEgress.upstreamCABundle` is ConfigMap `ate-system/adc-upstream-ca` (the kind node's public roots plus `adc-private-ca`, written by the step before the CLI runs), because `atenet-egress` re-originates every HTTPS call of an agent and would refuse the test origins' private certificates (bead adc-2zg.1) |
| `<runtime-ns>` | ServiceAccount and WorkerPool `kagent-default` (worker `substrate.images.worker`) (`manifests/runtime.yaml`). The namespace itself (label `ate.dev/api-access=true`) is the chart's, made by area namespaces before kagent so kagent's Roles can be created in it |
| `adc-registry` | The harness image registry: `registry/install.sh` applies C8's `images/harness/registry.yaml` unchanged, from the checkout once it is merged, else from git ref `HARNESS_REF` (default `origin/claude/harness-image`). Service ClusterIP `10.96.200.10:5000`. No image is pushed here |

Settings (`gateway/settings.sh`): `<runtime-ns>` = `ADC_RUNTIME_NS`, default `adc-runtime` until
the owner answers adc-njl.1 question 5; `<otel>` = `ADC_OTEL_HOST`, default
`otel-collector.observability.svc` (04 §9.1). The kagent CLI gets a kubeconfig holding only this
cluster and runs from `/`; it is retried once (its first run on a fresh cluster once failed while
PostgreSQL restarted after initdb).

Not here: the Gateways `adc-edge`, `adc-internal`, `adc-ingress`, `adc-egress`, their
AgentgatewayParameters and routes, the Harness and any ModelConfig key: the console chart's
(04 §9.5 step 2). No node containerd setting is needed for the registry: Substrate's atelet pulls
agent images itself (go-containerregistry, plain HTTP to private IPs), not through containerd.

## vault

Bead adc-njl.7; 00 §21.2, §21.6. Ported from the spike's `deploy/dev-cluster/vault*.sh`,
`vault-values.yaml` and `admin-policy.hcl` (branch `claude/spikes`).

| What | Value |
| --- | --- |
| Server | Helm chart `vault.chart` / image `vault.images.vault` (versions.yaml), release `vault`, namespace `vault`, one server `vault-0`, raft storage on a 1Gi PVC `data-vault-0`, agent injector off (`vault/values.yaml`) |
| Address | `http://vault.vault.svc:8200`, in the cluster only (Service type ClusterIP). Not exposed through the tunnel: owner question 4 of adc-njl.1 is unanswered |
| Master secrets | `vault operator init` (5 key shares, threshold 3) goes straight from vault-0 into `~/.secrets/agent-dev-console-mvp/vault` (dir 700, file 600; never printed, never in git). The initial root token stays in that file, as on the spike cluster: the install scripts pass it into vault-0 on stdin (`vault/vault-lib.sh`), never as an argument |
| Engine | KV v2 at `adc/` |
| Policies | `admin` (`vault/admin-policy.hcl`, attached to nothing yet: owner login depends on question 4), `eso` (see eso) |
| Audit | file audit device `file/` -> `/vault/data/audit/vault-audit.log` on the data PVC (JSON lines, values HMAC'd). Read: `kubectl --context kind-agent-dev-console-mvp -n vault exec vault-0 -- cat /vault/data/audit/vault-audit.log` |

Scripts (idempotent):

* `vault/install.sh` — chart, waits for vault-0, runs `init.sh` and `unseal.sh`, then KV v2
  `adc/`, policy `admin`, audit device.
* `vault/init.sh` — initialises once; does nothing if Vault is initialised and never overwrites
  the master secrets file (stops if the file exists but Vault is not initialised).
* `vault/unseal.sh` — run after every restart of vault-0 (or the node, Docker, the host).
* `vault/smoke.sh` — checks below; creates nothing.

## eso

Bead adc-njl.7; 00 §21.2, 04 §9.1. Ported from the spike's `deploy/dev-cluster/platform/eso`.

| What | Value |
| --- | --- |
| ESO | Helm chart `externalSecrets.chart` / image `externalSecrets.images.externalSecrets` (versions.yaml), release and namespace `external-secrets`, one replica each of controller, webhook, cert-controller (`eso/values.yaml`). API: ExternalSecret / ClusterSecretStore `external-secrets.io/v1`, PushSecret `v1alpha1` only |
| Store | `ClusterSecretStore platform-store` (04 §9.1 default storeRef) -> `http://vault.vault.svc:8200`, KV v2 `path: adc` (`eso/cluster-secret-store.yaml`). Remote keys are relative to `adc/` (`gitops-token`) or carry the prefix (`adc/gitops-token`): ESO strips a leading `adc/` |
| Vault auth | method `kubernetes` at `auth/kubernetes` (`kubernetes_host=https://kubernetes.default.svc:443`, Vault's own SA reviews tokens); role `eso` bound to SA `external-secrets/external-secrets`, audience `vault`, policy `eso`, token TTL 1h / max 4h |
| Vault policy | `eso` = `eso/vault-policy-eso.hcl`: create/read/update/delete/list on `adc/data/*` and `adc/metadata/*`, not `adc/delete/*` / `adc/destroy/*` |

Scripts (idempotent): `eso/install.sh` (needs Vault unsealed), `eso/smoke.sh` (creates namespace
`adc-smoke-eso` and Vault entries `adc/smoke/pull-<rand>` / `adc/smoke/push-<rand>`, removes them
at the end and checks they are gone; `KEEP=1` keeps them).

## telemetry/backends

Bead adc-njl.10 (00 §8, §19.1; 04 §8.6, §9.2). The smallest working install of the three
telemetry backends in namespace **`observability`**, one replica each, one tenant, no Grafana,
dashboards, alerts, multi-tenancy or object storage, retention left at the chart defaults:

| Backend | Chart (`versions.yaml`) | Storage | Resources |
| --- | --- | --- | --- |
| Loki 3.7.11, monolithic (`loki-values.yaml`) | `loki.chart`: grafana-community/loki 22.0.1 | filesystem on PVC `storage-loki-0` (2Gi) | req 50m/256Mi, limit 768Mi |
| Tempo 3.1.2, single binary (`tempo-values.yaml`) | `tempo.chart`: grafana-community/tempo 3.2.2 | local on PVC `storage-tempo-0` (2Gi) | req 50m/256Mi, limit 768Mi |
| Thanos v0.42.5 Receive router + ingestor, Query (`thanos-values.yaml`) | `thanos.chart`: oci://ghcr.io/stevehipwell/helm-charts/thanos 1.24.3 | ingestor TSDB on PVC `data-thanos-receive-ingestor-0` (2Gi) | router, query: req 25m/64Mi, limit 256Mi; ingestor: req 25m/128Mi, limit 512Mi |

`versions.yaml` says why each chart was chosen: Grafana moved the community Loki and Tempo
charts to grafana-community (the grafana repo's `tempo` chart is deprecated, its `loki` chart now
targets Enterprise Logs). Thanos publishes no chart, and `bitnami/thanos` no longer pulls (its
versioned images left docker.io/bitnami in 2025). Thanos Receive gets an empty objstore config
(Secret `thanos-objstore-empty`, made by `install.sh`), which it reads as "no bucket, uploads
disabled". Loki and Tempo usage reporting to Grafana is switched off. The Tempo chart still
renders its Jaeger receivers and ports; its Service template can't do without them.

```sh
platform/telemetry/backends/install.sh   # helm upgrade --install loki, tempo, thanos; idempotent
platform/telemetry/backends/smoke.sh
```

In-cluster endpoints (for the collector, adc-njl.11, and S4, adc-bvw). No tenant header is needed:

| What | Endpoint |
| --- | --- |
| Loki push (OTLP logs) | `http://loki.observability.svc:3100/otlp` (exporter `otlphttp`, the collector appends `/v1/logs`) |
| Loki push (Loki API) | `http://loki.observability.svc:3100/loki/api/v1/push` |
| Loki query (LogQL) | `http://loki.observability.svc:3100/loki/api/v1/query_range` |
| Tempo OTLP | gRPC `tempo.observability.svc:4317`, HTTP `http://tempo.observability.svc:4318` |
| Tempo query | `http://tempo.observability.svc:3200/api/traces/<trace id>`, search `/api/search` |
| Thanos Receive remote write | `http://thanos-receive-router.observability.svc:19291/api/v1/receive` |
| Thanos Query (PromQL, Prometheus HTTP API) | `http://thanos-query.observability.svc:10902/api/v1/query` (gRPC StoreAPI `:10901`) |

## telemetry/collector

Bead adc-njl.11 (00 §8; 04 §8.6, §9.1, §9.3; ASM-07). The MVP's one OpenTelemetry Collector:
chart `openTelemetryCollector.chart` (opentelemetry-collector 0.184.3), image
`openTelemetryCollector.images.collector` (otel/opentelemetry-collector-contrib 0.166.0, pulled by
digest), release `otel-collector` in namespace **`observability`**, configuration in
`telemetry/collector/values.yaml`. It runs as a DaemonSet (`otel-collector-agent`; one pod on the
single node, as 04 §9.3 draws) because the `filelog` receiver reads the node's `/var/log/pods`.
The pod runs as root (reading `/var/log/pods`, filelog checkpoints in hostPath `/var/lib/otelcol`,
so a restarted collector resumes where it stopped). Resources: request 50m/128Mi, limit 384Mi
(`memory_limiter` at 80%); about 100 MB in use after the smoke.

| Pipeline | Receivers | Exporter |
| --- | --- | --- |
| traces | `otlp` | Tempo, OTLP gRPC `tempo.observability.svc:4317` |
| metrics | `otlp`; `prometheus`: agentgateway proxies' `:15020/metrics` | Thanos Receive, remote write `http://thanos-receive-router.observability.svc:19291/api/v1/receive` |
| logs | `otlp`; `filelog`: kagent, agentgateway, `adc-console` and Inbound Auth Proxy container stdout/stderr | Loki, OTLP HTTP `http://loki.observability.svc:3100/otlp` |

Every pipeline runs `memory_limiter`, `k8sattributes` (pod metadata: namespace, pod, container,
deployment, ...), `transform/redact` and `batch`. `transform/redact` (FR-155) deletes resource,
span, span event, log record and data point attributes whose key ends in a secret-like word:
`api_key`, `apikey`, `secret`, `client_secret`, `password`, `passwd`, `pwd`, `token`,
`access_token`, `refresh_token`, `id_token`, `bearer`, `authorization`, `cookie`, `set_cookie`,
`credential(s)`, `private_key`, `x_api_key` (separators `.`, `_` or `-`, any case; e.g.
`http.request.header.authorization` goes, `gen_ai.usage.input_tokens` stays). Log bodies are not
rewritten.

- `filelog` reads `/var/log/pods/kagent_*/*/*.log` (but not `postgresql`),
  `/var/log/pods/agentgateway-system_*/*/*.log` (the controller) and `/var/log/pods/*/agentgateway/*.log`
  (every Gateway proxy, wherever the console chart puts its Gateways),
  `/var/log/pods/adc-system_*/console/*.log` and `/var/log/pods/adc-system_*/proxy/*.log`
  (`adc-console` and the Inbound Auth Proxy in the console's namespace `adc-system`), but not
  `ate-system` (Substrate's own atenet proxies). The collector's own logs are not collected. In Loki the
  streams carry `k8s_namespace_name`, `k8s_pod_name`, `k8s_container_name`, `k8s_deployment_name`,
  `service_name`, e.g. `{k8s_namespace_name="kagent", k8s_container_name="controller"}`.
- `prometheus` discovers pods on its node labelled
  `gateway.networking.k8s.io/gateway-class-name=agentgateway` with container port 15020 (by pod
  labels, not Gateway names, so the chart's Gateways are covered) every 15s, and adds the labels
  `namespace`, `pod`, `gateway`; job `agentgateway-proxy`. Example:
  `agentgateway_config_synchronized{namespace="...", gateway="..."}`.
- kagent's own OTLP (controller, gRPC `otel-collector.observability.svc:4317`) arrives too: its
  metrics are in Thanos under job `kagent/kagent-controller`.

```sh
platform/telemetry/collector/install.sh   # helm upgrade --install otel-collector; idempotent
platform/telemetry/collector/smoke.sh
```

Endpoints for producers (console, agentgateway, kagent runtimes; 04 §9.1
`telemetry.otlp.endpoint`): **`otel-collector.observability.svc:4317`** (OTLP gRPC),
**`http://otel-collector.observability.svc.cluster.local:4318`** (OTLP HTTP, `/v1/traces`,
`/v1/metrics`, `/v1/logs`). The Service has `internalTrafficPolicy: Local` (chart default for a
DaemonSet): each pod reaches the collector on its own node. The collector listens on its pod IP
only, so `kubectl port-forward` to it does not work; send from a pod.

## argocd

Bead adc-njl.8 (00 §6, §22.3; 04 §9.1 `gitops.*`, §9.5 step 1, X3). ArgoCD syncs the GitOps repo
the console writes; the console's git token is in Vault.

| What | Value |
| --- | --- |
| ArgoCD | Helm chart `argocd.chart` (argo-cd 10.20.9) / image `argocd.images.argocd` (v3.6.6, by digest), release and namespace **`argocd`** (`argocd/values.yaml`): application controller, repo server, API server and Redis (`argocd.images.redis`), one replica each. No Dex (no SSO); no notifications controller; ApplicationSet controller scaled to 0. The chart's own NetworkPolicies (ingress to the ArgoCD pods) are left at its default. The application controller keeps the chart's cluster-wide role, so it can write in `adc-system` and `adc-runtime` (04 §7) |
| ArgoCD API server | **Kept, an owner decision to confirm.** Nothing in the MVP calls it (the console does not, 00 §19.5; sync needs only the controller and the repo server). It is a ClusterIP Service only (no Ingress, no UI exposure), reachable with `kubectl port-forward`, and the chart leaves its admin password in Secret `argocd/argocd-initial-admin-secret`. Without it: `server.replicas: 0` in `values.yaml` |
| GitOps repo | **`https://github.com/lago-morph/adc-gitops-mvp.git`**, private, branch `main` (owner's answer on adc-njl.1). `argocd/gitops-repo.sh` found it existing on 2026-12-12 with one commit on `main` (`2bd542e` "Initial commit", GitHub's `README.md`), created by the owner's session with that first commit instead of empty; it changed nothing. It creates the repo (private, with GitHub's README so that `main` exists) only when it is missing |
| Console's git token | The owner's fine-grained GitHub token (Contents read/write on that repo only), on the host in `~/.secrets/agent-dev-console-mvp/github-token` (mode 600, with this cluster's other secrets; another file: `ADC_GITOPS_TOKEN_FILE` or the script's path argument). `argocd/put-gitops-token.sh [file]` pipes it into Vault at **`adc/gitops-token`**, property **`token`** (never an argument, never printed; no new version when the value is unchanged). Run it again after the owner replaces the token |

MVP values of the console chart (C9) that follow from this area:

```yaml
gitops:
  repoUrl: https://github.com/lago-morph/adc-gitops-mvp.git
  branch: main
  path: console
  commitAuthor: {name: adc-console-bot, email: adc-console-bot@noreply.invalid}
  credential:
    externalSecret: {enabled: true, storeRef: {kind: ClusterSecretStore, name: platform-store}, remoteKey: adc/gitops-token}   # property: token
  argocd:
    namespace: argocd
```

The console's commit identity is `adc-console-bot <adc-console-bot@noreply.invalid>` (author and
committer; the acting user is named in the commit message, 00 §6). Over HTTPS GitHub takes the
token as the password with any user name; the scripts use `x-access-token`.

Not here (console chart, C9): the Application `adc-objects`, the AppProject `adc` and the ArgoCD
repository Secret. Not built: a PushSecret health check for sync waves (09 §A A-60, unanswered).

Scripts (idempotent): `argocd/install.sh` (chart, then `gitops-repo.sh` and
`put-gitops-token.sh`; needs Vault unsealed and the token file), `argocd/smoke.sh`. Names and
the token file path are in `argocd/argocd-lib.sh`. Every git call that carries the token ignores
the host's git configuration (global and system files, `GIT_CONFIG_COUNT`, hooks), so no
`url.*.insteadOf`, other credential helper or extra header applies; the scripts refuse to run
under `set -x` / `bash -x`.

Passed on the owner's host on 2026-12-14 (see "Host run 2026-12-14" under Smoke results): install twice (through `up.sh`),
smoke three times ALL PASS, including push, sync, prune and deletion against
`lago-morph/adc-gitops-mvp` on GitHub with the owner's token. The `gh` creation path of
`gitops-repo.sh` has still never run (the repo exists).

## tunnel (`tunnel/`, bead adc-njl.5)

00 §21.1, §21.5; 04 §9.3. Ported from the spike's `deploy/dev-cluster/tunnel.sh` and
`cloudflared.yaml` (branch `claude/spikes`). Passed on the owner's host on 2026-12-14 (see "Host run 2026-12-14" under Smoke results).

| Where | What |
| --- | --- |
| Cloudflare | Remotely-managed tunnel **`agent-dev-console-mvp`** (found by name, created if missing). Ingress rules, written only when they differ: `adc.shareplay.com` (console) and `adc-api.shareplay.com` (external Endpoint base URL) -> `http://adc-edge.adc-system.svc.cluster.local:80`; `roadmap.shareplay.com` -> `http://172.18.0.1:8790`, the owner's roadmap board on the host (`util/roadmap-board`, which also makes its DNS record); catch-all `http_status:404`. No DNS record for the two console hosts: external-dns publishes the two hosts as CNAMEs to `<tunnel-id>.cfargotunnel.com` (bead adc-njl.6). Vault is not exposed (adc-njl.1 question 4) |
| `cloudflared` | ConfigMap `tunnel-info`, key `id`: the tunnel id (not a secret), for the external-dns target annotation `<id>.cfargotunnel.com` on the chart's Gateway `adc-edge` (SP-29, ASM-19; C9 / adc-njl.6 read it from here). Secret `cloudflared-token` (key `token`), piped straight from the API answer. Deployment `cloudflared`, 2 replicas, image `cloudflared.images.cloudflared` by digest (`tunnel/cloudflared.yaml`); restarted only when the token changed |

Names are in `tunnel/settings.sh` (owner decisions of adc-njl.1). `tunnel/install.sh` needs
`curl`, `jq` and `~/.secrets/cloudflare` (token with Cloudflare Tunnel Edit on the account), read
only in a subshell; it retries a Cloudflare answer with error 971 (request throttling). It never
reads or writes the dev cluster's tunnel `agent-dev-console-dev` or any DNS record.
`tunnel/smoke.sh` only reads (cluster and Cloudflare API, GET).

```sh
platform/tunnel/install.sh   # idempotent; waits up to 3 min for both pods to be Ready (= connected)
platform/tunnel/smoke.sh
```

The Gateway `adc-edge` and namespace `adc-system` are the console chart's (C9, 04 §9.5 step 2):
until it is installed cloudflared answers 502 for the two hosts. Cloudflare cuts a response after
about 125 s without bytes (SP-30).
## idp (`idp/`, bead adc-njl.9)

00 §22.1, §22.2; 04 §9.1 `auth.oidc`, E36, §9.5 steps 3-4; SP-40. The console's login client at
Cloudflare ("Sign in with Cloudflare", not Zero Trust Access), registered the way the dev
cluster's `deploy/dev-cluster/vault-oidc.sh` registers Vault's (branch `claude/spikes`, bd601dd).

| Where | What |
| --- | --- |
| Cloudflare | OAuth client **`agent-dev-console-mvp-console`** (owner decision adc-njl.1 question 6): redirect URI `https://adc.shareplay.com/auth/callback` only, scopes `user-details.read` (Cloudflare adds `openid`), response types `code`, `id_token`, grant `authorization_code`, `client_secret_basic`, visibility private (members of the account only). No `memberships.read`: the admin role comes from a list of subjects on the cluster (00 §23), not from the account role |
| Vault | `adc/oidc-client-secret` (KV v2): property `clientSecret` (the secret, from the create answer through a pipe, never printed) and `clientId` (not secret; tells a rerun which client the secret belongs to). The chart's ExternalSecret reads remote key `oidc-client-secret`, property `clientSecret`, from `platform-store` |

Values for the MVP Helm install (C9): `auth.oidc.issuerURL: https://dash.cloudflare.com`,
`auth.oidc.clientID`: the id `idp/install.sh` logs (also `vault kv get -field=clientId
adc/oidc-client-secret`; since the ACC rebuild of 2026-12-14 22:38: `8d935dfbadfbba48989b1a497cdc2657`), `auth.oidc.clientSecret.externalSecret.remoteKey:
adc/oidc-client-secret` with property `clientSecret`. The property name is a provisional decision
(`docs/owner-review/2026-12-14-orch/adc-njl.9.md`).

`idp/install.sh` (idempotent; needs `~/.secrets/cloudflare` with OAuth Client Write and an
unsealed Vault): keeps the client while Vault holds the secret of a live client of that name
(and updates its redirect URI and scopes if they drifted); otherwise deletes every client of
that name (a client secret is only in the create answer) and creates a new one. So after a
rebuild with a new Vault the client is replaced and its id changes. The scripts refuse
`set -x`. `idp/smoke.sh` checks: issuer discovery; one client of the name, the one Vault names,
with exactly the redirect URI, scopes, grant, auth method and visibility above; an
ExternalSecret from `platform-store` in namespace `adc-smoke-idp` materialises the same secret
(hashes compared); a code-flow start (`/oauth2/auth` with the client id, redirect URI, state and
nonce) answers 302 to `https://dash.cloudflare.com/login?login_challenge=...`, the sign-in page
(no login); a token request with the client id, Vault's secret and a made-up code is refused
with `invalid_grant`, not `invalid_client` (so the secret in Vault is the client's). The owner's real sign-in is S1 (AC-AUTH-01).

## netpol

Bead adc-njl.12; 04 §7 (T-10, T-17, R-03), §9.5 step 1; 06 §6.1. `netpol/install.sh` (idempotent,
under 1 s) applies three plain Kubernetes NetworkPolicies (`netpol/policies.yaml`), which Calico
enforces (00 §21.6). kagent accepts unsigned identity JWTs (SP-05), so these policies are what
stops a workload that goes around the Inbound Auth Proxy.

| NetworkPolicy | Selects | Admits |
| --- | --- | --- |
| `kagent/adc-kagent-a2a` | the kagent controller pods (`app.kubernetes.io/name=kagent`, `app.kubernetes.io/component=controller`) | TCP 8083 (the A2A listener, the controller's only port) from the pods of Gateway `adc-ingress` in `<console-ns>`; from the controller itself, which calls its own Service for RemoteMCPServer `kagent/kagent-api` (`http://kagent-controller.kagent.svc.cluster.local:8083/mcp`, created by `kagent install`; the controller is the only workload in namespace `kagent` that calls the port: no UI, tools or kmcp are installed by `up.sh`, and the worker pods may only reach `atenet-egress`); from Substrate's egress gateway (`app=atenet-egress` in `ate-system`): kagent's own agent runtimes reach the controller only through it (every actor's base egress policy holds `http://kagent-controller.kagent.svc.cluster.local:8083`, SP-03); and from the console pods (`app.kubernetes.io/name=adc-console` in `<console-ns>`): the Worker session viewer reads kagent's sessions with A2A ListTasks (00 §29, bead adc-f2v.4.2) |
| `<console-ns>/adc-ingress-from-proxy` | the pods of Gateway `adc-ingress` | every port from the Inbound Auth Proxy pods; TCP 15020 from the OpenTelemetry Collector pods in `observability` (telemetry/collector scrapes every agentgateway proxy) |
| `<console-ns>/adc-inbound-proxy-external-port` | the Inbound Auth Proxy pods | the external port (TCP 8081) only from the pods of Gateway `adc-edge` in `<edge-ns>`; every other TCP port from anywhere (internal 8080: in-cluster callers authenticate per Endpoint type, 06 I-06-13; ops 9090) |

Pod labels the selectors rely on: Gateway pods carry
`gateway.networking.k8s.io/gateway-name=<Gateway name>` (set by agentgateway v1.8.1; seen on a
throwaway Gateway on this cluster, next to `gateway-class-name=agentgateway` and
`app.kubernetes.io/name=<Gateway name>`); the Inbound Auth Proxy pods of every instance carry
`app.kubernetes.io/name=adc-inbound-proxy` (proposed to C7 in a comment on adc-vg1; a one-line
change in `policies.yaml` if C7 settles on another label). The kubelet's probes and
`kubectl port-forward` are not affected (Calico admits a node's traffic to its own pods).

Settings (`netpol/settings.sh`): `<console-ns>` = `ADC_CONSOLE_NS`, default `adc-system`
(adc-njl.1); `<edge-ns>` = `ADC_EDGE_GATEWAY_NS`, default `<console-ns>`, where the chart creates
the side Gateways (04 §9.5 step 2). If 09 Q-63 is answered with the Gateways in another
namespace, only this setting changes. The proxy's external port = `ADC_PROXY_EXTERNAL_PORT`,
default 8081: it must match the chart value `inbound.proxy.instances[].ports.external` (04 §9.1);
with another chart value, set it and rerun `install.sh`.

`install.sh` needs `<console-ns>` (area namespaces makes it from the chart, so the policies are
there before the chart's pods are; it stops if the namespace is missing) and runs
`net/export-ca.sh` for it whenever ConfigMap `adc-private-ca` is missing there.

Not here: an egress default policy on `adc-egress` (09 A-54 option b is a Gateway policy of the
chart). Remove the policies: `kubectl --context kind-agent-dev-console-mvp delete networkpolicy -A -l app.kubernetes.io/part-of=adc-netpol`.

## Smoke results

### Host run 2026-12-14 (beads adc-njl.15, .5, .6, .8, .9, .12)

On the owner's ai-sandbox host, from a checkout of main plus `idp/` and the `net/smoke.sh` fix
below, no `ADC_*` variable set, against the existing host cluster `agent-dev-console-mvp` (built
2026-12-11 with Calico, net, gateway, vault, eso and telemetry; tunnel, DNS, ArgoCD, idp and
netpol were new on it). The cloud sandbox instance of this cluster was gone, so this is the only
cluster running external-dns with owner ids `adc-mvp-external` / `adc-mvp-internal`.

* `up.sh` #1 (converging; installed tunnel pods, BIND, CoreDNS block, both external-dns, the
  wildcard certificate from Let's Encrypt production (second issuance of the week for
  `*.mvp.int.shareplay.com`), ArgoCD, the idp client, the NetworkPolicies): about 5 min, exit 0.
* `smoke.sh` #1: 8m, `PLATFORM PASS`, 213 PASS, 0 FAIL, 0 SKIP.
* `up.sh` #2: 2m08s, exit 0, changed nothing (`ingress rules already set`, CoreDNS forward
  `already set`, Vault `already initialised`, git token `already holds`, OAuth client `kept`,
  NetworkPolicies `unchanged`).
* `smoke.sh` #2: 1 FAIL, the tunnel request of `net/smoke.sh` (`got '000'`): the host's resolver
  had cached "no such name" for the throwaway host. Fixed by resolving through Cloudflare's DoH
  resolver; `net/smoke.sh` then 46 PASS.
* `smoke.sh` #3: 8m17s, `PLATFORM PASS`, 213 PASS, 0 FAIL, 0 SKIP:

| Area | PASS |
| --- | --- |
| cluster | 8 |
| tunnel | 14 |
| net (with DNS) | 46 |
| gateway | 31 (WorkerPool ready: the host has cgroup v2) |
| vault | 11 |
| eso | 16 |
| telemetry/backends | 11 |
| telemetry/collector | 16 |
| argocd | 24 |
| idp | 12 (13 since the token-endpoint check, added after these runs) |
| netpol | 24 |

idp (`idp/smoke.sh`, bead adc-njl.9), its run after the token-endpoint check was added (13 PASS):

```
PASS issuer discovery reachable, issuer https://dash.cloudflare.com
PASS Cloudflare: one OAuth client named agent-dev-console-mvp-console
PASS Vault adc/oidc-client-secret names that client
PASS client redirect URIs
PASS client scopes
PASS client is confidential (client_secret_basic)
PASS client grant types
PASS client visibility private
PASS Vault adc/oidc-client-secret holds a client secret
PASS ExternalSecret materialises adc/oidc-client-secret (same value, by hash)
PASS code-flow start redirects to the Cloudflare sign-in page
PASS token endpoint accepts the client id and Vault's secret (made-up code: invalid_grant, not invalid_client)
PASS cleanup: namespace adc-smoke-idp gone
ALL PASS
```

Cloudflare after these runs: tunnel `agent-dev-console-mvp` healthy; no record of the zone other
than throwaway `mvp-smoke-*` and `_acme-challenge` ones changed (`net/smoke.sh` compares the
zone before and after); the dev tunnel `agent-dev-console-dev`, `vault.shareplay.com` and
`dev-console.shareplay.com` untouched. `adc.shareplay.com` / `adc-api.shareplay.com` have no
record yet: they appear when the console chart's routes are accepted on `adc-edge` (C9).

### Cluster (`cluster-smoke.sh`, bead adc-njl.2)

Checks: all nodes Ready; `tigerastatus calico` Available; Installation `status.calicoVersion`
equals `calico.version`; CoreDNS readyReplicas = replicas; in namespace `adc-smoke-cluster`
(deleted afterwards) a busybox client reaches a busybox httpd server through its Service by DNS
name and by pod IP, then a NetworkPolicy selecting the server with `policyTypes: [Ingress]` and no
rules blocks both (ASM-14).

2026-12-11, cluster created from nothing by `cluster.sh` (1m04s), converged by a second
`cluster.sh` run (4s) and by `up.sh`; then `smoke.sh` (54s):

```
PASS node Ready
PASS tigerastatus calico Available
PASS Calico version
PASS CoreDNS ready (2/2)
PASS client -> server Service by DNS name, no policy
PASS client -> server pod IP, no policy
PASS NetworkPolicy deny: client -> server Service blocked
PASS NetworkPolicy deny: client -> server pod IP blocked
ALL PASS
PLATFORM PASS
```

Host after creation (14 CPUs, 30 GiB RAM): the node container used about 1.8 GiB; 22 GiB
memory still available with `agent-dev-console-dev` running too; disk 43 GB used.

### Net (`net/smoke.sh`, bead adc-njl.4)

Checks: MetalLB controller and speaker ready; pool `adc-mvp` is 172.18.250.64/26; a LoadBalancer
Service in namespace `adc-smoke-net` (deleted afterwards unless `KEEP=1`) gets an address in
172.18.250.64/26 and not in 172.18.250.0/26, and the host fetches HTTP from it (L2); the four
ClusterIssuers Ready; a certificate from `adc-private-ca` verifies against the root
(`openssl verify`); ConfigMap `adc-private-ca` equals the root in each consumer namespace that
exists (SKIP otherwise); a Let's Encrypt staging certificate for the throwaway name
`mvp-smoke-<random>.shareplay.com` is issued by DNS-01, deleted with its Secret, and no
`_acme-challenge.mvp-smoke-<random>.shareplay.com` record is left in Cloudflare.
`SMOKE_ACME=0` skips the staging certificate.

2026-12-12, `net/install.sh` first run 1m49s, second and third runs (converged, 33s each);
then `net/smoke.sh` (2m09s):

```
PASS metallb: controller ready
PASS metallb: speaker ready
PASS metallb: pool adc-mvp is 172.18.250.64/26
PASS metallb: LoadBalancer Service got an address (172.18.250.64) from 172.18.250.64/26
PASS metallb: address not in the dev cluster's 172.18.250.0/26
PASS metallb: host reaches http://172.18.250.64/ (L2 announcement)
PASS cert-manager: ClusterIssuer adc-selfsigned Ready
PASS cert-manager: ClusterIssuer adc-private-ca Ready
PASS cert-manager: ClusterIssuer letsencrypt-cloudflare Ready
PASS cert-manager: ClusterIssuer letsencrypt-cloudflare-staging Ready
PASS cert-manager: adc-private-ca certificate verifies against the root
PASS trust: ConfigMap agentgateway-system/adc-private-ca holds the root
SKIP trust: namespace adc-system does not exist yet (rerun net/export-ca.sh after it does)
PASS trust: ConfigMap adc-runtime/adc-private-ca holds the root
PASS cert-manager: staging certificate for mvp-smoke-62d049.shareplay.com issued by DNS-01
PASS cert-manager: issuer is Let's Encrypt staging (issuer=C=US, O=Let's Encrypt, CN=(STAGING) Ersatz Emmer YR2)
PASS cert-manager: staging certificate and its Secret deleted
PASS cloudflare: no _acme-challenge.mvp-smoke-62d049.shareplay.com record left
ALL PASS
```

### Net: DNS (`net/smoke.sh`, bead adc-njl.6)

Checks, after the ones above, with a pod of the BIND image (`dig`, `nsupdate`, `wget`) in
namespace `adc-smoke-net`: BIND ready and answering the SOA of `mvp.int.shareplay.com`, asked
directly and through the CoreDNS forward; another cluster name still resolves; an unsigned
dynamic update is REFUSED and leaves no record; a TSIG-signed update (sent in the BIND pod with
the key file mounted there) is accepted, resolves from the pod through CoreDNS, and is deleted
again; Certificate `adc-system/adc-internal-tls` Ready, its name `*.mvp.int.shareplay.com`, its
issuer Let's Encrypt and not staging. Then, on the Gateways `adc-internal` and `adc-edge` in
`adc-system` (the console chart's when they exist, used as they are; else throwaway stand-ins of
those names, `adc-internal` with an `https` listener on Secret `adc-internal-tls`, `adc-edge`
with the target annotation, deleted afterwards): a throwaway HTTPRoute
`mvp-smoke-<random>.mvp.int.shareplay.com` on `adc-internal` gives an A record to the Gateway's
MetalLB address in BIND, resolvable from the pod, with ownership TXT `extdns-a-<host>` of owner
`adc-mvp-internal`; from the pod `wget https://<host>/` gets an HTTP answer, i.e. the TLS
handshake verified against the image's public CA bundle (busybox `wget` with `ssl_client`; the
same client refuses `https://kubernetes.default.svc/` with `certificate verify failed`); after
the route is deleted the A and TXT are gone. A throwaway HTTPRoute
`mvp-smoke-<random>.shareplay.com` on `adc-edge` gives a proxied CNAME to
`<tunnel-id>.cfargotunnel.com` in Cloudflare with ownership TXT `extdns-cname-<host>` of owner
`adc-mvp-external`; `https://<host>/` answers 404, which is cloudflared's own catch-all (the
tunnel forwards only the console and Endpoint hosts to `adc-edge`; without a connected cloudflared
Cloudflare answers 530), so the request reached the cluster through the tunnel; after the route
is deleted the CNAME and TXT are gone; every other record of the zone (type, name, content,
proxied) and its `id` and `modified_on` are the same before and after. Objects in `adc-system` carry the label
`adc-net-smoke=true` and are always deleted, `KEEP=1` or not.

Passed in full on the owner's host on 2026-12-14, 46 PASS (see "Host run 2026-12-14" under Smoke results). The request through the
tunnel resolves the throwaway name through Cloudflare's DNS-over-HTTPS resolver
(`curl --doh-url https://1.1.1.1/dns-query`): on the host the second run got `000` because the
host's resolver cached the "no such name" answer of an earlier attempt. The cloud sandbox runs
below are kept for comparison.

2026-12-12, cloud sandbox: `net/install.sh` 2m01s (BIND, CoreDNS block, both external-dns, the
certificate Ready in under 2 min), second run 14s (no pod replaced, the coredns ConfigMap and the
certificate Secret unchanged); `net/smoke.sh` twice (4m31s, 4m35s), the same DNS lines both times
(other random names), 45 PASS and 1 FAIL in the second run:

```
PASS bind: deployment ready
PASS bind: SOA mvp.int.shareplay.com from 10.96.0.53 (from a pod)
PASS coredns: SOA mvp.int.shareplay.com through the forward (from a pod)
PASS coredns: other names still resolve (kubernetes.default.svc.cluster.local)
PASS bind: unsigned update REFUSED
PASS bind: unsigned update left no record
PASS bind: TSIG-signed update accepted, record resolves from a pod through CoreDNS
PASS bind: TSIG-signed delete removed the record
PASS certificate: adc-system/adc-internal-tls Ready
PASS certificate: subject alternative name is *.mvp.int.shareplay.com
PASS certificate: issuer is Let's Encrypt, not staging (issuer=C = US, O = Let's Encrypt, CN = YR1)
INFO Gateway adc-system/adc-internal does not exist: throwaway stand-in made
INFO Gateway adc-system/adc-edge does not exist: throwaway stand-in made
PASS external-dns-internal: deployment ready
PASS metallb: Gateway adc-internal has an address (172.18.250.65) from 172.18.250.64/26
PASS external-dns-internal: HTTPRoute mvp-smoke-ca9c66.mvp.int.shareplay.com on adc-internal -> A record in BIND = the Gateway's address
PASS external-dns-internal: mvp-smoke-ca9c66.mvp.int.shareplay.com resolves from a pod through CoreDNS
PASS external-dns-internal: ownership TXT extdns-a-mvp-smoke-ca9c66.mvp.int.shareplay.com (owner adc-mvp-internal)
PASS certificate: TLS handshake with https://mvp-smoke-ca9c66.mvp.int.shareplay.com/ on adc-internal verified from a pod (public CAs)
PASS external-dns-internal: route deleted -> A and TXT removed from BIND
PASS external-dns-external: deployment ready
PASS tunnel: ConfigMap cloudflared/tunnel-info has the tunnel id
PASS external-dns-external: Gateway adc-edge carries external-dns.kubernetes.io/target=<tunnel-id>.cfargotunnel.com
PASS external-dns-external: HTTPRoute mvp-smoke-ca9c66.shareplay.com on adc-edge -> proxied CNAME to the tunnel in Cloudflare
PASS external-dns-external: ownership TXT extdns-cname-mvp-smoke-ca9c66.shareplay.com (owner adc-mvp-external)
FAIL tunnel: https://mvp-smoke-ca9c66.shareplay.com/ through Cloudflare reaches cloudflared in the cluster (its catch-all 404) (got '530', want '404')
PASS external-dns-external: route deleted -> CNAME and TXT removed from Cloudflare
PASS cloudflare: zone shareplay.com listed (17 other records)
PASS cloudflare: every other record of shareplay.com unchanged: content, id, modified_on (dev cluster's included)
PASS cleanup: no adc-net-smoke object left in adc-system
1 FAILED
```

Cloudflare zone `shareplay.com`, record types and names listed before the first run that could
write and after each smoke run: the same 17 lines each time (`vault.shareplay.com` CNAME,
`dev-console.shareplay.com` AAAA, mail records). So nothing stays in Cloudflare from this bead;
during the runs it held, for a few minutes each, `mvp-smoke-<random>.shareplay.com` (CNAME) with
`extdns-cname-mvp-smoke-<random>.shareplay.com` (TXT), and cert-manager's
`_acme-challenge.mvp.int.shareplay.com` and `_acme-challenge.mvp-smoke-<random>.shareplay.com` (TXT).
The zone held no record of the dev cluster's external-dns and no `_acme-challenge.int.shareplay.com`
at the time, so "the dev cluster's records untouched" was shown on the unowned records only.

Then `platform/smoke.sh` in the sandbox: 190 PASS, 11 FAIL, 0 SKIP (before this bead, on the
same day: 162 PASS, 11 FAIL): the FAIL lines are the one above, the tunnel's 3, the WorkerPool
line and the 6 of argocd (all sandbox limits recorded in their sections).
`test/stubs/deploy/smoke.sh`: 28 of 28 before and after the CoreDNS change.

After the review fixes (the private CA export moved to the end of `install.sh`, checksum
annotations, no PASS on a failed query or API call, record `id` and `modified_on` compared):
with ConfigMap `adc-system/adc-private-ca` deleted, `install.sh` (45s) wrote it again and replaced
the BIND and external-dns pods once (new annotation); the next run (14s) replaced nothing;
`bash -x install.sh` stops at once. `net/smoke.sh` then gave 45 PASS and the same 1 FAIL (4m23s).
The run before that one had two more FAIL lines, from the older staging check: its certificate
was not Ready within 360 s (`got 'Issuing certificate as Secret does not exist'`; no cause found
in cert-manager's log, and no `_acme-challenge` record was left). The zone listing was the same
17 lines after both.

In the sandbox cluster `external-dns-external` is scaled to 0 since then, because of the warning
above (one cluster at a time); `net/smoke.sh` needs it at 1.

In the first smoke run the older check `cloudflare: no _acme-challenge.mvp-smoke-<random>... record
left` failed with `got 'unknown'` (the Cloudflare API throttled the zone lookup, error 971, as
recorded under "Cloud sandbox"); the two lookups of that check now retry like the DNS checks'.

### gateway (`gateway/smoke.sh`, bead adc-njl.3)

Checks: 15 CRDs (Gateway API, agentgateway, kagent, `workerpools.ate.dev`); GatewayClass
`agentgateway` Accepted; agentgateway controller, kagent controller, kagent PostgreSQL and every
`ate-system` Deployment Available; kagent config `trusted-proxy` and an A2A `SendMessage` without
`Authorization` answered 401; kagent Roles in `<runtime-ns>`; Substrate grant for `<runtime-ns>`
in ConfigMap `ate-system/k8s-credential-provider-namespace-policy`; `<runtime-ns>` labelled and
its WorkerPool ready; in namespace `adc-smoke-gateway` (deleted afterwards unless `KEEP=1`) a
throwaway Gateway with a ClusterIP AgentgatewayParameters is Programmed and gets an Available
Deployment and a ClusterIP Service named after it, which go away when it is deleted; a pod there
gets `{}` from `GET http://10.96.200.10:5000/v2/`. No model call.

2026-12-12: `gateway/install.sh` from nothing (the kagent CLI failed once on PostgreSQL, rerun
passed; the retry was added after), then two full converging runs (30 s, 28 s); `gateway/smoke.sh`
(about 1 min):

```
PASS CRD ... (15 of 15)
PASS GatewayClass agentgateway Accepted
PASS agentgateway controller Available
PASS kagent controller Available
PASS kagent PostgreSQL Available
PASS Substrate (ate-system) 7 Deployments Available
PASS kagent auth mode trusted-proxy (config)
PASS kagent A2A without Authorization -> 401 (trusted-proxy)
PASS kagent Roles in adc-runtime (watchNamespaces)
PASS Substrate grant: atespace adc-runtime -> Secrets in adc-runtime
PASS namespace adc-runtime label ate.dev/api-access=true
PASS WorkerPool adc-runtime/kagent-default ready (1)
PASS throwaway Gateway Programmed
PASS Deployment named after the Gateway Available
PASS Service named after the Gateway, type ClusterIP
PASS registry GET http://10.96.200.10:5000/v2/ from a pod
PASS throwaway Gateway deleted, its Deployment removed
ALL PASS
```

Host afterwards (other areas installing in parallel): node container 5.4 GiB, 19 GiB available.

### Smoke results (vault, eso)

2026-12-11: `vault/install.sh` from nothing (44s; init, unseal, configure), again (11s, no
change); `eso/install.sh` from nothing (1m54s), again (15s); vault-0 deleted and `vault/unseal.sh`
unsealed the new pod; then `smoke.sh` (PLATFORM PASS):

```
PASS Vault initialised
PASS Vault unsealed
PASS Vault version
PASS pod vault-0 Ready
PASS storage raft on a bound PVC
PASS Service vault is ClusterIP only (not exposed)
PASS KV v2 engine at adc/
PASS audit device file/ enabled
PASS audit log written
PASS master secrets file mode (dir 700, file 600)
PASS init.sh re-run does not overwrite the master secrets file
ALL PASS
PASS Vault unsealed
PASS ESO deployment external-secrets available
PASS ESO deployment external-secrets-webhook available
PASS ESO deployment external-secrets-cert-controller available
PASS ESO version
PASS ClusterSecretStore platform-store Ready
PASS PushSecret API version served
PASS ExternalSecret materialises adc/smoke/pull-<rand>
PASS PushSecret Ready
PASS PushSecret wrote adc/smoke/push-<rand>
PASS PushSecret deletion removed adc/smoke/push-<rand> (data and metadata)
PASS audit log: role eso read adc/data/smoke/pull-<rand>
INFO role eso operations on adc/data/smoke/push-<rand>: delete read update
PASS audit log: role eso wrote and deleted adc/data/smoke/push-<rand>
PASS audit log: role eso deleted adc/metadata/smoke/push-<rand>
PASS cleanup: no adc/smoke/*-<rand> entries left
PASS cleanup: namespace adc-smoke-eso gone
ALL PASS
```

Node container after both areas: about 5.3 GiB (shared with the sibling areas being installed at
the same time); host 19 GiB available.

### Smoke results (`telemetry/backends/smoke.sh`, bead adc-njl.10)

Checks: the five workloads ready; then, through `kubectl port-forward` to the Services, each with
a fresh random id: a log line pushed to Loki is found by a LogQL query; a span sent OTLP/HTTP
(JSON) to Tempo is found by trace id; a sample `adc_smoke_test{smoke_id=<id>} 1` remote-written to
Thanos Receive (a protobuf WriteRequest in a snappy block, built in the script) is returned by a
Thanos Query instant query. Needs `curl` and `od` on the host. The test data stays in the
backends (none of them has a delete API) and expires with retention.

2026-12-12: namespace deleted, `install.sh` from nothing (1m46s), second run (18s) changed nothing
(every StatefulSet still at controller revision 1, no pod restarted), a third run from a directory
holding a `loki/` subdirectory changed nothing either; then `platform/smoke.sh` (58s):

```
PASS statefulset/loki ready (1/1)
PASS statefulset/tempo ready (1/1)
PASS statefulset/thanos-receive-ingestor ready (1/1)
PASS deployment/thanos-receive-router ready (1/1)
PASS deployment/thanos-query ready (1/1)
PASS Loki push accepted
PASS Loki LogQL finds the pushed line
PASS Tempo OTLP span accepted
PASS Tempo finds the span by trace id
PASS Thanos Receive remote write accepted
PASS Thanos Query returns the remote-written sample
ALL PASS
PLATFORM PASS
```

The five pods use about 115 MiB working set when idle.

### Smoke results (`telemetry/collector/smoke.sh`, bead adc-njl.11)

Checks: DaemonSet ready and Service ports; then from a busybox pod in namespace
`adc-smoke-collector` (deleted afterwards), each with a fresh random id, OTLP/HTTP JSON to
`otel-collector.observability.svc.cluster.local:4318`: a span is found in Tempo by trace id, its
`api_key` (span) and `client_secret` (resource) attributes are absent there while `smoke.id` and
`gen_ai.usage.input_tokens` are kept; a log record is found in Loki; a gauge is returned by Thanos
Query. The latest kagent controller and agentgateway controller log lines (as `kubectl logs`
shows them) are found in Loki. A throwaway Gateway with a ClusterIP AgentgatewayParameters: a log
line of its proxy is found in Loki and its `agentgateway_config_synchronized` metric, scraped from
`:15020`, in Thanos Query. Needs `curl`, `jq` and `od` on the host.

2026-12-12: `helm uninstall`, `install.sh` from nothing (10s), second run (8s) changed nothing
(DaemonSet generation 1, same pod, no restart); then `platform/smoke.sh` (1m59s for all areas):

```
PASS daemonset/otel-collector-agent ready (1/1)
PASS Service otel-collector ports
PASS OTLP span accepted by the collector
PASS span found in Tempo by trace id
PASS span attribute api_key absent in Tempo
PASS resource attribute client_secret absent in Tempo
PASS ordinary attributes kept (smoke.id, gen_ai.usage.input_tokens)
PASS OTLP log record accepted by the collector
PASS log record found in Loki by id
PASS OTLP metric accepted by the collector
PASS metric found in Thanos Query
PASS kagent controller log line found in Loki
PASS agentgateway controller log line found in Loki
PASS throwaway Gateway proxy Available
PASS agentgateway proxy log line found in Loki
PASS agentgateway proxy metric (:15020) found in Thanos
ALL PASS
PLATFORM PASS
```

### Smoke results (`argocd/smoke.sh`, bead adc-njl.8)

Checks: the three Deployments Available and the application controller ready, at the pinned
image; Services ClusterIP only, no Ingress, no Dex; no object or scratch path of an earlier run
left; Vault holds `adc/gitops-token` (property `token`); an ExternalSecret from `platform-store`
in namespace `argocd` materialises it as an ArgoCD repository Secret (label
`argocd.argoproj.io/secret-type: repository`, `url` of the GitOps repo, password equal to Vault's
value by hash); git uses the repo's URL unchanged (the transport is named); with that token a
clone of `main` and a push of the scratch path `smoke/argocd-<rand>/` (two ConfigMaps); a
throwaway Application `adc-smoke-<rand>` (project `default`, `automated: {prune: true, selfHeal:
true}` as the console chart's) syncs them into namespace `adc-smoke-argocd-<rand>`; after one file
is removed from the repo its ConfigMap is pruned and the other kept (a kubectl error does not
count as pruned); the Application is deleted with its resources and the scratch path removed from
the repo; ExternalSecret, Secret and namespace removed (`KEEP=1` keeps them); the token value,
plain, URL-encoded or in base64 (alone and as git's Basic credentials), is in none of: this run's
output (git and kubectl output included), the logs of every ArgoCD and ESO pod, the cluster's
events, the Vault audit log. A source that cannot be read or is empty fails that check by name.
On Ctrl-C, TERM or an early stop the same cleanup runs, the scratch path included. The smoke
commits are authored `adc-platform-smoke`; three commits stay in the repo's history per run.

Passed on the owner's host on 2026-12-14, 24 PASS (see "Host run 2026-12-14" under Smoke results). The cloud sandbox run below
(push refused by its git proxy) is kept for comparison.

2026-12-12, cloud sandbox (token file given with `ADC_GITOPS_TOKEN_FILE`): `argocd/install.sh`
from nothing 27s (images already on the node), then three more runs 13-14s each (no pod replaced
or restarted, same pod UIDs; Vault entry unchanged); `argocd/smoke.sh` (5s), 18 PASS, 6 FAIL:

```
PASS ArgoCD deployment argocd-server Available
PASS ArgoCD deployment argocd-repo-server Available
PASS ArgoCD deployment argocd-redis Available
PASS ArgoCD statefulset argocd-application-controller ready
PASS ArgoCD version
PASS ArgoCD Services are ClusterIP only, no Ingress (not exposed)
PASS no Dex (no SSO)
PASS no cluster objects left by an earlier run (adc-smoke-*)
PASS Vault unsealed
PASS Vault adc/gitops-token has property token
PASS ExternalSecret from platform-store Ready
PASS Secret is an ArgoCD repository Secret for https://github.com/lago-morph/adc-gitops-mvp.git
PASS repository Secret password is the token in Vault (hashes compared)
PASS git uses the repo URL as it is (transport https)
PASS token from Vault reads lago-morph/adc-gitops-mvp (branch main)
PASS no scratch path left in the repo by an earlier run (smoke/argocd-*)
FAIL token from Vault pushes to main (scratch path smoke/argocd-<rand>) (got '0', want '1')
INFO git: remote: access denied by the git proxy: lago-morph/adc-gitops-mvp is not in this session's authorized repository set, so the proxy will not inject a credential for it. To fix, add the repository to the session's sources.
INFO git: fatal: unable to access 'https://github.com/lago-morph/adc-gitops-mvp.git/': The requested URL returned error: 403
FAIL Application synced the throwaway ConfigMap from the scratch path (got 'not run: the scratch path was not pushed', want '')
FAIL Application at the pushed commit, Synced (got 'not run: the scratch path was not pushed', want '')
FAIL ConfigMap pruned after its file was removed (the other one kept) (got 'not run: the scratch path was not pushed', want '')
FAIL Application deleted, its resources removed (got 'not run: the scratch path was not pushed', want '')
FAIL scratch path removed from the repo (got 'not run: the scratch path was not pushed', want '')
PASS cleanup: no adc-smoke-* Application, ExternalSecret, Secret or namespace left
PASS token value (plain, URL-encoded, base64) in none of 11 logs and outputs (this run, ArgoCD, ESO, events, Vault audit)
6 FAILED
```

Afterwards no `adc-smoke-*` Application, ExternalSecret or Secret in `argocd` and no
`adc-smoke-argocd-*` namespace existed.

What the sandbox did show beyond those lines (by hand, objects removed afterwards):

* ArgoCD reads the private repo with the token: a throwaway Application on path `.` of `main`,
  with the repository Secret from the ExternalSecret, became `Synced` at commit
  `2bd542e676cdb050f0b43acd8f97429121e04b68` (no resources: the repo holds only `README.md`).
* The sync, prune and deletion steps of `smoke.sh` work against a stand-in repo: a copy of the
  script with only the repo URL changed (and the repository Secret left on the GitHub URL),
  pointed at a throwaway `git daemon` pod in the cluster, gave 24 PASS, ALL PASS (17s). A second
  such run, stopped with TERM right after the Application was created, exited 130 and left no
  Application, ExternalSecret, Secret, namespace or scratch path. This says nothing about GitHub
  or the token.
* The token value was in none of the files all these runs wrote (`grep -F`, 0 files).

Sandbox specifics: with `ADC_POD_HTTPS_PROXY` set, `argocd/install.sh` gives the repo server
`HTTPS_PROXY` / `NO_PROXY`, and with `ADC_POD_CA_FILE` the proxy's CA as ArgoCD's TLS certificate
for `github.com` (ConfigMap `argocd-tls-certs-cm`); unset, as on the owner's host, neither is
rendered. **The Redis image has never been pulled from its pinned registry:**
`ecr-public.aws.com` answered 429 (`Data limit exceeded`) to the sandbox's shared address; the
node got the same digest from `docker.io/library/redis` by hand, and containerd then took the
pinned reference as present. The sandbox's `gh` cannot see the GitOps repo, so `gitops-repo.sh`
verified it with the token (`git ls-remote`); its `gh` path has run nowhere.

ArgoCD memory after the runs (container cgroup usage, page cache included): application
controller 257 MiB, API server 40 MiB, repo server 29 MiB, Redis 6 MiB.

### Smoke results (tunnel) (`tunnel/smoke.sh`, bead adc-njl.5)

Checks: tunnel `agent-dev-console-mvp` exists once and is remotely managed; ConfigMap
`cloudflared/tunnel-info` holds its id; the Secret's token is this tunnel's (only the token's
tunnel-id field is read); the Deployment's image is the pin; 2/2 pods Ready; the Cloudflare API
reports the tunnel `healthy` with connections registered; its remote configuration is exactly the
two hosts -> `adc-edge` plus the 404 catch-all; the dev tunnel `agent-dev-console-dev` exists, is
another tunnel, still forwards `vault.shareplay.com` and no MVP host; `vault.shareplay.com` is
still the proxied CNAME to the dev tunnel. The request through the tunnel is the DNS bead's smoke
(adc-njl.6).

Passed on the owner's host on 2026-12-14, 14 PASS (see "Host run 2026-12-14" under Smoke results): both pods Ready, the tunnel
`healthy` with 8 connections. The cloud sandbox run below is kept for comparison.

2026-12-12, cloud sandbox. Evidence that cloudflared cannot connect from there: direct TCP to
`region1.v2.argotunnel.com:7844` is refused, through the sandbox's HTTPS proxy the TLS handshake
is reset on 7844 and 443, and pods have no DNS for outside names, so both pods stop at

```
ERR edge discovery: error looking up Cloudflare edge IPs: the DNS query failed error="lookup _v2-origintunneld._tcp.argotunnel.com on 10.96.0.10:53: no such host"
```

What ran there: `install.sh` created the tunnel and its rules (configuration version 1), the
ConfigMap, the Secret and the Deployment, then stopped after 3 min as intended
(`error: cloudflared is not Ready (it is Ready only once connected to Cloudflare)`, both pods
crash-looping, exit 1). Two more runs with `ADC_TUNNEL_REPLICAS=0` (2 s each) changed nothing in
Cloudflare (`tunnel ... exists`, `ingress rules already set`, configuration still version 1; the
dev tunnel's still version 3) and left the Deployment at 0 replicas, not restarted. `smoke.sh`
then (exit 1; the same three FAIL with the two pods crash-looping, `got '/2'`):

```
PASS tunnel agent-dev-console-mvp exists once
PASS tunnel is remotely managed
PASS ConfigMap cloudflared/tunnel-info holds the tunnel id
PASS Secret cloudflared/cloudflared-token is this tunnel's token
PASS cloudflared image is the pin
FAIL cloudflared pods Ready (got '/0', want '2/2')
FAIL Cloudflare API: tunnel status (got 'inactive', want 'healthy')
FAIL Cloudflare API: connections registered (0) (got '', want 'yes')
PASS remote configuration: adc.shareplay.com, adc-api.shareplay.com -> http://adc-edge.adc-system.svc.cluster.local:80, then 404
PASS dev: tunnel agent-dev-console-dev exists once
PASS dev: it is another tunnel
PASS dev: its configuration still forwards vault.shareplay.com
PASS dev: its configuration has no MVP host
PASS dev: vault.shareplay.com is the proxied CNAME to the dev tunnel
3 FAILED
```
### Smoke results (`netpol/smoke.sh`, bead adc-njl.12)

Checks, with busybox stand-in pods carrying the labels the policies select by (in `<console-ns>`
an `adc-ingress` stand-in serving :8080 and :15020, an Inbound Auth Proxy stand-in serving :8080
and the external port, and an unlabelled pod; in `<edge-ns>` an `adc-edge` stand-in; in
`observability` a collector stand-in; in namespace `adc-smoke-netpol` a client and two
"lookalikes" carrying the `adc-ingress`, proxy, `adc-edge` and collector labels in the wrong
namespace) against the real kagent controller, which also calls its own Service: the allowed
paths answer, every other path gets no connection within 3 s. A stand-in never becomes Ready (a
readiness gate nobody sets), so no Service ever sends it traffic. Stand-ins and namespace are
deleted afterwards unless `KEEP=1`. Not covered: the real Gateways and proxy (slice S3, adc-80w)
and the path of a running Agent through `atenet-egress` to the kagent controller.

2026-12-12, in the cloud sandbox (below; Calico as on the owner's host): `install.sh` twice (the
second run: three times `unchanged`), `smoke.sh` twice (57 s each), the same lines both times.
With the three policies deleted, the first version of the script (17 checks) gave 13 FAILED (the
three `present` lines and every `cannot reach` line with `got 'reached'`).

```
PASS NetworkPolicy kagent/adc-kagent-a2a present
PASS NetworkPolicy adc-system/adc-ingress-from-proxy present
PASS NetworkPolicy adc-system/adc-inbound-proxy-external-port present
PASS adc-ingress stand-in reaches kagent-controller:8083
PASS kagent controller reaches its own Service :8083 (RemoteMCPServer kagent-api)
PASS proxy stand-in reaches the adc-ingress stand-in :8080
PASS collector stand-in (observability) reaches the adc-ingress stand-in :15020
PASS adc-edge stand-in reaches the proxy stand-in's external port :8081
PASS pod in another namespace reaches the proxy stand-in's internal port :8080
PASS pod in another namespace cannot reach kagent-controller:8083
PASS pod in another namespace cannot reach the adc-ingress stand-in :8080
PASS pod in another namespace cannot reach the proxy stand-in's external port :8081
PASS pod labelled like adc-ingress in another namespace cannot reach kagent-controller:8083
PASS pod labelled like the proxy in another namespace cannot reach the adc-ingress stand-in :8080
PASS pod labelled like the collector in another namespace cannot reach the adc-ingress stand-in :15020
PASS pod labelled like adc-edge in another namespace cannot reach the proxy stand-in's external port :8081
PASS collector stand-in cannot reach the adc-ingress stand-in :8080
PASS unlabelled pod in adc-system cannot reach kagent-controller:8083
PASS unlabelled pod in adc-system cannot reach the adc-ingress stand-in :8080
PASS unlabelled pod in adc-system cannot reach the proxy stand-in's external port :8081
PASS proxy stand-in cannot reach kagent-controller:8083
PASS adc-edge stand-in cannot reach kagent-controller:8083
PASS adc-edge stand-in cannot reach the adc-ingress stand-in :8080
PASS adc-ingress stand-in cannot reach the proxy stand-in's external port :8081
ALL PASS
```

RemoteMCPServer `kagent/kagent-api` (the controller calling its own Service): `Unauthorized`
before any policy (kagent's own state in trusted-proxy mode), `context deadline exceeded` under
the first version of `adc-kagent-a2a`, which did not admit the controller itself; with the rule
for the controller, `wget http://kagent-controller.kagent.svc.cluster.local:8083/mcp` from the
controller pod answers `401 Unauthorized` again, and at the controller's next retry the object's
status went back to `... sending "initialize": Unauthorized`.

Then `platform/smoke.sh` (6m19s): 145 PASS, 4 FAIL, 0 SKIP: the 109 PASS from before the
policies, the 24 above, `trust: ConfigMap adc-system/adc-private-ca holds the root` (a SKIP until
the namespace existed) and 11 of area tunnel, whose 3 FAIL lines are the cloudflared Deployment
being scaled to 0 in the sandbox at the time. `gateway/smoke.sh` gave the same lines as before
the policies, the kagent A2A 401 through `kubectl port-forward` included; its one FAIL is the
sandbox's WorkerPool line (below). Because no Agent runs in the sandbox, the `atenet-egress`
rule of `adc-kagent-a2a` is not exercised: on the owner's host run an Agent (a model call and an
A2A answer) with the policies applied.

### Spike suites as platform checks (bead adc-njl.14)

docs/10 §5: SP-15, SP-24, SP-16, SP-29 and SP-30 re-run against `kind-agent-dev-console-mvp`
after the rebuild of 2026-12-14 (host). The suites hard-code the dev cluster (context
`kind-agent-dev-console-dev`, `~/.secrets/agent-dev-console/vault`, store `adc-store`, dev
hostnames and tunnel); making them take other values is bead **adc-6qj.30** (spike epic). SP-15
and SP-24 need only ESO and Vault, so they ran **unchanged** with the cluster given by the
environment: `KUBECONFIG` = a file holding only the MVP cluster under the context name
`kind-agent-dev-console-dev` (so no call can reach the dev cluster), `HOME` = a directory whose
`.secrets/agent-dev-console/vault` links to this cluster's keys file, and a temporary
ClusterSecretStore `adc-store` (copy of `platform-store`) deleted after the runs.

| Suite | Verdict on the MVP cluster | Compared with the dev cluster |
| --- | --- | --- |
| SP-15 (ESO fields, key mapping) | **29 PASS, 0 FAIL**, 16 OBSERVED, 182 s | Same: 0 failures, the observed behaviours of `RESULTS.md` again (C03b missing property, C06d/e any metadata change re-reads, C07b `/` refused by the Kubernetes provider, C08e no push without a bump, C08g ExternalSecret-first bump leaves the consumer stale, C08h PushSecret-first not, C09 delete) |
| SP-24 (PushSecret -> Vault KV v2) | **15 PASS, 0 FAIL**, 59 OBSERVED, 703 s | Same PASS lines as `run-output.txt` (646 s, 0 FAIL); same number of OBSERVED lines; timings differ by tenths of a second |
| SP-16 (Service names, ports) | not run | needs the chart's Gateways `adc-egress` / `adc-ingress` and `adc-system/adc-ingress` (on the MVP cluster from charts/adc, 04 §9.5 step 2) and a context parameter: adc-6qj.30, after the chart install (S1, adc-cy3) |
| SP-29 (DNS per side) | not run | creates records with the dev names (`int.shareplay.com`, owner ids of the dev external-dns, checks `vault.shareplay.com` / `dev-console.shareplay.com`) and needs the chart's `adc-edge` / `adc-internal`: adc-6qj.30 |
| SP-30 (side Gateways, tunnel) | not run | edits the ingress rules of the dev tunnel `agent-dev-console-dev` and uses fixed Gateway addresses: adc-6qj.30, after the chart install |

No difference from the dev-cluster results was found in the two suites that ran.

## Cloud sandbox

The platform also comes up inside an ephemeral cloud sandbox container (tried 2026-12-12: root,
4 CPUs, 15 GiB RAM, Docker 29.9.3 in the same container, cgroup v1, no CAP_SYS_RESOURCE, kernel
booted with `ipv6.disable=1`, all outbound traffic through a TLS-terminating HTTPS proxy on the
sandbox's loopback, no direct way out for containers). The host rules of AGENTS.md are the
owner's host's: there, nothing below is set and the scripts behave as before. In the sandbox
kind v0.33.0, kubectl v1.37.3 (`versions.yaml`) and Helm 3.16.4 were installed from their release
sites, and `~/.secrets/cloudflare` was written from the session's environment.

What differs, and the optional setting for each (all unset on the owner's host):

| Difference | Setting |
| --- | --- |
| No `ai-sandbox-kind-image` | `ADC_SKIP_KIND_IMAGE_CHECK=1`: `cluster.sh` skips the host image check and uses `kubernetes.kindNodeImage` as it is. Without it the script stops there, as on the owner's host |
| cgroup v1: the kubelet (1.35+) refuses to start. No CAP_SYS_RESOURCE: runc cannot lower `oom_score_adj`, no pod sandbox starts | `ADC_KIND_CONFIG_EXTRA=platform/kind-config-cloud-sandbox.yaml`: kind config keys appended to `kind-config.yaml` at creation (kubelet `failCgroupV1: false`; containerd `restrict_oom_score_adj = true` and registry `config_path`) |
| The node's containerd cannot reach the registries | `ADC_NODE_HTTPS_PROXY` (a proxy URL the node can reach, given to kind as `HTTPS_PROXY` at creation) and `ADC_NODE_CA_FILE` (the proxy's CA, added to the node's trust store by `cluster.sh`). The sandbox's proxy listens on loopback only, so a small TCP relay on the Docker bridge address 172.17.0.1 passed connections on to it |
| Docker Hub answers 429 (anonymous pull limit of the shared address) | `ADC_NODE_DOCKERHUB_MIRROR=https://mirror.gcr.io`: `cluster.sh` writes containerd's `certs.d/docker.io/hosts.toml` in the node, giving the mirror the capability `pull` only. Every docker.io reference, tag or digest, is still resolved to a digest at Docker Hub (one HEAD request); only the content, which containerd checks against that digest, comes from the mirror first. So the mirror cannot substitute an image. Images referenced by tag (Loki and Tempo from their charts) are whatever Docker Hub's tag names, as on the owner's host. The HEAD request can itself get 429 while the address's quota is used up (seen for `busybox:1.37`, while `grafana/loki:3.7.11` and a digest reference resolved); the kubelet retries |
| cert-manager cannot reach Let's Encrypt, Cloudflare or a resolver on port 53 | `ADC_POD_HTTPS_PROXY`, `ADC_POD_CA_FILE` (ConfigMap `cert-manager/adc-egress-ca`, `SSL_CERT_DIR`) and `ADC_DNS01_NAMESERVERS=https://cloudflare-dns.com/dns-query` (`net/install.sh`; the last two are refused without the first, and a proxy URL with `user:password@` is refused) |
| external-dns-external cannot reach the Cloudflare API | The same `ADC_POD_HTTPS_PROXY` and `ADC_POD_CA_FILE` (`net/install.sh` section 3: `HTTPS_PROXY`, `NO_PROXY`, ConfigMap `external-dns/adc-egress-ca`, `SSL_CERT_DIR`); unset, none of it is rendered. external-dns-internal and BIND need nothing (in-cluster only; BIND has no forwarders). Public names resolve from pods through CoreDNS there (`dig cloudflare.com` from a pod answers), a query sent straight to 1.1.1.1 port 53 does not |
| No IPv6: every agentgateway proxy stops with `Address family not supported by protocol (os error 97)` | `ADC_NO_IPV6=1` (`gateway/install.sh`): `IPV6_ENABLED=false` for the Gateways' proxies through AgentgatewayParameters `agentgateway-system/adc-platform` (the parameters of GatewayClass `agentgateway`), and for Substrate's `atenet-egress` and `atenet-router` by patching the Deployments (their chart has no value for it) |
| cloudflared cannot connect to Cloudflare (no DNS or direct way out for pods; the proxy resets the tunnel's TLS) | `ADC_TUNNEL_REPLICAS=0` (`tunnel/install.sh`): everything is created, the Deployment has no pods and is not waited for. Nothing makes the tunnel work there: `tunnel/smoke.sh` fails (3 checks) |

Not solved: **Substrate workers do not start on cgroup v1.** The `kagent-default` worker pods
(namespaces `kagent` and `adc-runtime`) crash-loop with

```
while setting up cgroup delegation: worker needs a private cgroup namespace (cgroup path "/kubelet.slice/...", want /): workers must run unprivileged
```

so no Agent can run in the sandbox. The sandbox's own supervisor holds the cgroup v1 memory and
pids hierarchies, so the host cannot be moved to cgroup v2. The cluster tests of the slices need
the owner's host (or another cgroup v2 host).

Not installed: the cloudflared and vault CLIs (no script here uses them; area `tunnel` runs
cloudflared as a pod, which cannot connect from the sandbox, see above).

### Smoke results (cloud sandbox)

2026-12-12: `cluster.sh` from nothing 1m00s; `vault/install.sh` 21s, `eso/install.sh` 37s,
`net/install.sh` 50s, `gateway/install.sh` not timed from nothing (it was rerun while the IPv6
setting was worked out; a converging run takes about 40s), `telemetry/backends/install.sh` 1m32s, `telemetry/collector/install.sh` 6s; then `up.sh` (converge,
64s) and `smoke.sh` (5m00s): 109 PASS, 1 FAIL, 1 SKIP. Per area: cluster 8 PASS; net 17 PASS,
1 SKIP; gateway 30 PASS, 1 FAIL; vault 11 PASS; eso 16 PASS; telemetry/backends 11 PASS;
telemetry/collector 16 PASS. Every line that is not a PASS:

```
SKIP trust: namespace adc-system does not exist yet (rerun net/export-ca.sh after it does)
FAIL WorkerPool adc-runtime/kagent-default ready (1) (got '', want '1')
1 FAILED
INFO role eso operations on adc/data/smoke/push-<rand>: delete read update
PLATFORM FAIL: gateway
```

The Let's Encrypt staging certificate by DNS-01 passed through the proxy:

```
PASS cert-manager: staging certificate for mvp-smoke-4c00b0.shareplay.com issued by DNS-01
PASS cert-manager: issuer is Let's Encrypt staging (issuer=C = US, O = Let's Encrypt, CN = (STAGING) Dastardly Durum YR1)
PASS cert-manager: staging certificate and its Secret deleted
PASS cloudflare: no _acme-challenge.mvp-smoke-4c00b0.shareplay.com record left
```

In an earlier `net/smoke.sh` run that last check failed once (`got 'unknown'`): the Cloudflare
API answered the smoke script's zone lookup with error 971 (request throttling); a lookup a few
minutes later found no record left.

After the review fixes (mirror `pull` only, the checks above): `cluster.sh`, `net/install.sh` and
`gateway/install.sh` converged (3s, 11s, 26s; no pod replaced or restarted) and `smoke.sh` (5m09s)
gave the same totals: 109 PASS, 1 FAIL (the WorkerPool line), 1 SKIP.

Sandbox afterwards: node container 5.3 GiB, 11 GiB memory available, 45 GB disk free.
