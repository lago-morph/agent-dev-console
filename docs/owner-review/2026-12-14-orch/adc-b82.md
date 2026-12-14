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
   fails in the schema (`additionalProperties: false`) naming it. `namespaces.create` is
   withdrawn (adc-w0t C-5: the chart renders no Namespace).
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
