# C9 Helm chart adc (adc-b82): provisional decisions

Items marked OWNER need a review; ACCEPTED items are recorded only.

## adc-b82.1 values and schema

1. ACCEPTED: **Proxy sub-chart values under `adc-inbound-proxy`, not `inbound.proxy`.**
   Helm puts a sub-chart's values under its name or alias, and an alias cannot be a nested
   path, so `04` §9.1 `inbound.proxy.*` cannot feed `charts/adc-inbound-proxy`. Options: (a)
   the key `adc-inbound-proxy.*` (Helm-native); (b) copy the proxy templates into
   `charts/adc` (two copies of C7's chart); (c) `inboundProxy.*` alias (a withdrawn key). Chose
   (a); `inbound.proxy` is rejected naming `adc-inbound-proxy`. The console configuration
   (adc-b82.3) still gets the instances under the documented `inbound.proxy` names. Change
   later: a values rename, about an hour.
2. ACCEPTED: **Required keys have no defaults** (`namespaces.runtime`, `gitops.repoUrl`,
   `auth.oidc.issuerURL`, `auth.oidc.clientID`, `runtime.kagent.harness.image`,
   `endpoints.external.url`), so `helm lint charts/adc` needs a values file;
   `make chart-lint` uses `charts/adc/ci/values-mvp.yaml` (adc-qcn). `04` §9.1 shows example
   values for some of them; IT-HELM-01/-21 want an omitted key to fail.
3. ACCEPTED: **Withdrawn keys** are accepted by `values.schema.json` only so that
   `templates/_validate.tpl` can fail with "<key>: withdrawn key; replacement: ..." (A-08 (a));
   the list is `templates/_withdrawn.tpl`, and a test keeps both in step. Any other unknown key
   fails in the schema (`additionalProperties: false`) naming it. *(Item 23: `namespaces.create`
   stays withdrawn; there is no create switch, the chart always creates the runtime namespace.)*
4. ACCEPTED: **Keys not built:** `cluster.*` and `cloud.*` (in-cluster console, no cloud
   credential in the MVP; nothing reads them). Adding them later is additive.
5. ACCEPTED: **`ingress.cloudflareTunnel.enabled` accepts only `false`** (cloudflared is the
   platform's, adc-w0t C-5); `ingress.profile` is `cloudflare-tunnel` or `none` (AWS is
   post-MVP).
6. ACCEPTED: **Side Gateways.** `inbound.<side>.ingress.gateway` gains `listenerPort`, `tls`
   and `annotations` (the internal Gateway needs its port and the TLS Secret
   `adc-internal-tls`); a side gateway with the name of `ingress.gateway` is the edge Gateway
   and is not rendered twice. `ingress.gateway` gains `annotations` (the external-dns target
   annotation); `tls.secretName: ""` means a plain http listener (MVP: port 80 for the tunnel).
   The `namespace` of a side gateway is dropped: listeners stay `from: Same` in the release
   namespace (Q-63 a).
7. ACCEPTED: **`runtime.egressGateway.baseUrl` defaults to ""** = derived from the Gateway name,
   the release namespace and `listenerPort` (`04` §9.1 shows the derived form with a
   placeholder).
8. ACCEPTED: **ExternalSecret blocks carry `secretName` and `property`** (the Secret the chart
   reads, and the KV property: `token` / `clientSecret` per platform/README.md), as C7 did for
   the identity key.
9. ACCEPTED: **The digest-pin warning in dev** is a line in the install notes: Helm has no
   template-level lint warning. In `mvp` a tag-only image fails.
10. ACCEPTED: **MVP harness image** in `ci/values-mvp.yaml`:
    `10.96.200.10:5000/adc-harness@sha256:7582…7338`, the digest recorded in
    `images/harness/README.md`, pushed to the platform registry. Update it with each harness
    rebuild.

## adc-b82.3 console objects

11. ACCEPTED: **Console configuration file.** ConfigMap `adc-config`, key `values.yaml`, mounted
    at `/etc/adc/config`; the console gets `--config=/etc/adc/config/values.yaml`. It holds the
    `04` §9.1 keys the console reads (no ArgoCD or ExternalSecret settings), plus
    `consoleNamespace` (the release namespace) and `mounts` (paths of the admin list
    `/etc/adc/admins/subjects`, the git token `/etc/adc/secrets/gitops/token`, the OIDC client
    secret `/etc/adc/secrets/oidc/clientSecret`, and the writable work dir `/var/lib/adc`). The
    pod-template annotation `adc.dev/config-checksum` restarts the console on a change
    (IT-HELM-18). C5 (adc-b1y.9) reads this file. Change: the template and C5's loader.
12. ACCEPTED: **Console ports** per `04` §3.2: 8080 http, 8081 health (`/healthz`, `/readyz`
    probes), 9090 metrics; Service `adc-console` exposes 8080 and 9090. Root filesystem read-only
    with emptyDirs for `/var/lib/adc` and `/tmp`.
13. ACCEPTED: **Secrets store in the MVP.** `ci/values-mvp.yaml` sets `secrets.storeRef` to the
    platform's Vault store `platform-store` with `create: false` (Vault is the MVP's provider,
    `07` IT-ESO-02 variant V). With `create: true` the chart renders a Kubernetes-backed
    ClusterSecretStore (ESO kubernetes provider, ServiceAccount `adc-store` with Secret access
    in the release namespace only).
14. ACCEPTED: **ArgoCD objects in the ArgoCD namespace.** AppProject `adc` (destinations: the
    release and runtime namespaces, no cluster-scoped kinds), Application `adc-objects` (path
    `console`, recursive) and the repository-credential ExternalSecret `adc-gitops-repo` (as
    `platform/argocd/smoke.sh`) live in `gitops.argocd.namespace`; ArgoCD requires that. These
    are the only objects outside the two namespaces.

## adc-b82.4 Gateways and runtime objects

15. ACCEPTED: **Harness Substrate settings as values.** kagent requires
    `spec.substrate.workerPoolRef` and `snapshotPolicy.location` on a Harness; new keys
    `runtime.kagent.harness.workerPool` (default `kagent-default`, the WorkerPool the platform
    creates in the runtime namespace) and `runtime.kagent.harness.snapshotLocation` (default
    `s3://ate-snapshots/kagent/`, as the platform's `kagent/kagent-default` Harness).
16. ACCEPTED: **Edge Gateway.** Rendered from `ingress.gateway` unless `ingress.profile` is
    `none`; listener `http` (no TLS Secret) or `https` (with one), default Service type (the
    tunnel targets port 80); the console route `adc-console` attaches to it with the host of
    `endpoints.external.url`. A side whose `ingress.gateway.name` is the edge's must name the
    edge listener as `sectionName`; other side Gateways (`adc-internal`) are rendered from
    their side settings. Only `adc-egress` / `adc-ingress` get the ClusterIP parameters
    (SP-16).
17. ACCEPTED: **Tracing policy** `adc-gateways-tracing` targets every chart-rendered Gateway
    (same form as the dev cluster's), protocol from `telemetry.otlp.protocol`.

## adc-b82.5 Inbound Auth Proxy sub-chart

18. ACCEPTED: **Local dependency through a symlink.** `charts/adc/Chart.yaml` declares
    `adc-inbound-proxy` (condition `adc-inbound-proxy.enabled`) and
    `charts/adc/charts/adc-inbound-proxy` is a symlink to `../../adc-inbound-proxy`, so
    `helm lint` / `helm template` need no `helm dependency build` and the gate needs no network
    (helm prints a "found symbolic link" notice). Packaging the chart for a registry later
    resolves the link. Alternative: a `file://` repository plus `helm dependency build` in the
    Makefile.
19. ACCEPTED: **Telemetry endpoint twice.** The sub-chart cannot read the parent's
    `telemetry.otlp.endpoint`, so `adc-inbound-proxy.telemetry.otlpEndpoint` carries the same
    default; an install that changes one must change both.
20. ACCEPTED: **Instance checks split.** The parent rejects duplicate instance names, a side
    with a `baseUrl` that no instance serves, and an instance serving a side without a
    `baseUrl` (`06` §6.1); a side served twice and a missing side port are rejected by the
    sub-chart (C7), whose messages name the instance and side.
21. ACCEPTED: **IT-HELM-09 (NetworkPolicies) is not built.** `04` §9.1 r7 withdrew
    `networkPolicies.*` from the chart (NetworkPolicies are platform, `06` §6.1), and the
    platform installs them (adc-njl.12). The docs/10 C9 row still lists IT-HELM-09; the later
    r7 text wins.

## adc-b82.6 pre-upgrade hook

22. ACCEPTED: **What the hook compares.** The Job mounts the live ConfigMap `adc-config` (the
    current configuration, not yet replaced during pre-upgrade) and a hook ConfigMap
    `adc-models-check-next` with the new one, and runs
    `adc-console models-check --current=... --next=... --namespace=<release ns>` (contract in C5
    bead adc-b1y.13). Hook objects are deleted before a re-run and after success; a failed Job
    stays for its log until the next upgrade.

## Owner decision 2026-12-14 (review B7): the chart creates the namespaces

23. OWNER-DECIDED: **The chart creates the system namespaces** (supersedes adc-w0t C-5 on
    namespaces; cloudflared, the tunnel to `adc-edge` port 80 and the console in `adc-system`
    stay). Rule: only what a production cluster already has is owned outside the chart.
    *Correction (bead adc-b82.7):* the first implementation (PR #138) claimed that a chart cannot
    create the namespace it is installed into and moved the release to another namespace
    (`helm install adc charts/adc -n default ...`, new value `namespaces.console`, checks that
    neither namespace is the release namespace). That claim was wrong: the standard pattern is
    `helm install -n <ns> --create-namespace` (ArgoCD: `syncOptions: CreateNamespace=true`).
    Implementation now (ACCEPTED details):
    - The console namespace is the release namespace (`docs/00` §19.6), created by
      `helm install adc charts/adc -n adc-system --create-namespace -f charts/adc/ci/values-mvp.yaml`.
      No `namespaces.console` value (withdrawn again; it would only duplicate
      `.Release.Namespace`); the proxy sub-chart is back in the release namespace (no `namespace`
      value).
    - The chart templates one Namespace, `namespaces.runtime`, with
      `helm.sh/resource-policy: keep` (uninstall does not delete kagent objects and Model Secrets
      in it) and `namespaces.labels.runtime`; the MVP values set `ate.dev/api-access: "true"`.
    - The chart fails if `namespaces.runtime` equals the release namespace (`docs/00` §19.5: the
      runtime namespace is separate from the one console namespace).
    - The platform still creates both namespaces today; C11 bead adc-njl.17 moves that out and
      settles the order (kagent needs the runtime namespace at install time).
