# Recipes for other environments

> **NOT TESTED.** Nothing in this file has been run. Each recipe shows one way to meet a
> chapter's contract in another environment: values, objects to create and checks. Product facts
> are summarised from the vendors' documentation (links under each recipe, read 2026-12-16);
> they change, so check them before relying on them. The chapter each recipe links is the
> contract; where a recipe and its chapter differ, the chapter wins. The only tested setup is the
> owner's ([worked-example.md](worked-example.md)).

Placeholders as in the chapters: `<console-ns>` the release namespace, `<runtime-ns>`
`namespaces.runtime`, `<ctx>` your kube context; `<account>`, `<region>` an AWS account and
region.

| Recipe | Fulfils |
|---|---|
| [1. kind on an EC2 instance](#1-kind-on-an-ec2-instance) | cluster; [ingress.md](ingress.md) |
| [2. EKS](#2-eks) | cluster; [ingress.md](ingress.md) |
| [3. AWS Secrets Manager through ESO](#3-aws-secrets-manager-through-eso) | [secret-store.md](secret-store.md) |
| [4. Vault outside the cluster through ESO](#4-vault-outside-the-cluster-through-eso) | [secret-store.md](secret-store.md) |
| [5. Route 53 public and private hosted zones](#5-route-53-public-and-private-hosted-zones) | [dns.md](dns.md) |
| [6. API Gateway in front](#6-api-gateway-in-front) | [ingress.md](ingress.md) §1.2 |
| [7. Lambda function URLs in front](#7-lambda-function-urls-in-front) | [ingress.md](ingress.md) §1.2 |
| [8. Cloudflare Workers in front](#8-cloudflare-workers-in-front) | [ingress.md](ingress.md) §1.2 |
| [9. An external observability stack](#9-an-external-observability-stack) | [README](README.md) §2 row Observability |

## 1. kind on an EC2 instance

**Not tested.** Closest to the owner's platform: reuse the scripts in `platform/` after changing
the names in [worked-example.md](worked-example.md) §2.

* **Cluster:** `platform/kind-config.yaml` as is (`disableDefaultCNI: true`, Calico from
  `platform/cluster.sh`); versions from `platform/versions.yaml`.
* **What does not carry over:** MetalLB addresses live on the instance's Docker network and are
  reachable only from the instance itself. For traffic from outside, pick one:
  * **An outbound tunnel** (the owner's way, no inbound port): cloudflared or another tunnel
    connector in the cluster, forwarding the console host and the external side host to
    `adc-edge` ([ingress.md](ingress.md) §6).
  * **Host ports:** add `extraPortMappings` to the kind node (e.g. `containerPort: 30443`,
    `hostPort: 443`), create a NodePort Service with that `nodePort` selecting the edge
    Gateway's pods (agentgateway labels them `gateway.networking.k8s.io/gateway-name=adc-edge`,
    `platform/README.md` "netpol"), give `adc-edge` a TLS listener (`ingress.gateway.listenerPort:
    443`, `tls.secretName`), and open 443 in the instance's security group only to what sits in
    front (recipes 6-8) or to the callers. `extraPortMappings` are fixed when the cluster is
    created.
* **AWS credentials for ESO and external-dns:** without IRSA, use the instance profile through
  the default credential chain (no `auth` block in the store, recipe 3). The pods run a few
  network hops further than a process on the instance: check the instance's IMDSv2 response hop
  limit (EC2 instance metadata options) and verify from a pod before relying on it; static keys
  in a Secret are the fallback.
* **Internal zone:** CoreDNS forwards other names to the node's resolver, which on EC2 ends at
  the VPC resolver, so a Route 53 private zone associated with the VPC should resolve from pods
  (recipe 5; verify with [dns.md](dns.md) §4 step 2). The owner's in-cluster BIND also works
  unchanged.
* **Verify:** [README](README.md) §6, then [ingress.md](ingress.md) §4 from outside the instance.

Sources: [kind configuration (extra port mappings)](https://kind.sigs.k8s.io/docs/user/configuration/#extra-port-mappings);
[EC2 instance metadata options](https://docs.aws.amazon.com/AWSEC2/latest/UserGuide/configuring-instance-metadata-options.html).

## 2. EKS

**Not tested.** kagent with Substrate on EKS is not tested either; check the kagent and Substrate
docs for node and runtime requirements first.

* **NetworkPolicies are required** ([README](README.md) §3): turn on network policy in the
  Amazon VPC CNI, or run Calico in policy mode, and apply the owner's three policies from
  `platform/netpol/policies.yaml` with your namespace names.
* **Load balancers:** the AWS Load Balancer Controller turns `LoadBalancer` Services into NLBs.
  How the edge Gateway's Service gets the annotations it needs (scheme, target type) depends on
  the Gateway implementation (for agentgateway: its parameters object); or use `profile: none`
  and a Service or load balancer of your own ([ingress.md](ingress.md) §3.4). The internal side
  can use an internal NLB, or the proxy Service name with no DNS at all.
* **Identities:** IRSA or EKS Pod Identity for ESO (recipe 3) and external-dns (recipe 5).
* **Images:** push the console, proxy and harness images to ECR (`console.image`,
  `adc-inbound-proxy.image`, `runtime.kagent.harness.image` by digest); the node role must be
  allowed to pull them, including by Substrate's node daemon for the harness.
* **Storage for the platform pieces** (ArgoCD, Vault if you keep it, Substrate's snapshots at
  `runtime.kagent.harness.snapshotLocation`): EKS storage classes and an S3 bucket where the
  owner uses kind's local storage and an in-cluster bucket.
* **Verify:** [README](README.md) §6.

Sources: [Amazon VPC CNI network policies](https://docs.aws.amazon.com/eks/latest/userguide/cni-network-policy.html);
[AWS Load Balancer Controller](https://kubernetes-sigs.github.io/aws-load-balancer-controller/latest/).

## 3. AWS Secrets Manager through ESO

**Not tested.** Fulfils [secret-store.md](secret-store.md); go through its §1.1 checklist row
by row.

1. **IAM role for ESO** (IRSA, EKS Pod Identity, or the instance profile on kind/EC2) with, on
   `arn:aws:secretsmanager:<region>:<account>:secret:adc/*`: `GetSecretValue`, `DescribeSecret`,
   `CreateSecret`, `PutSecretValue`, `TagResource`, `DeleteSecret` (ESO's provider page also
   shows limiting `DeleteSecret` to secrets ESO tagged `managed-by`).
2. **Store** (IRSA shown; with Pod Identity or the instance profile leave `auth` out):

   ```yaml
   apiVersion: external-secrets.io/v1
   kind: ClusterSecretStore
   metadata: {name: aws-sm}
   spec:
     provider:
       aws:
         service: SecretsManager
         region: <region>
         auth:
           jwt:
             serviceAccountRef: {name: <sa annotated with eks.amazonaws.com/role-arn>, namespace: external-secrets}
         secretsManager:
           forceDeleteWithoutRecovery: true   # or recoveryWindowInDays: <n>; only used by PushSecret deletionPolicy Delete
   ```

   A deleted Credential's name is never reused (a re-created Credential gets a new id), so a
   recovery window only delays the purge ([secret-store.md](secret-store.md) §1.1).
3. **The console's own secrets**, as JSON entries with the property names of
   [secret-store.md](secret-store.md) §2.3 (`adc/gitops-token` `{"token": ...}`,
   `adc/oidc-client-secret` `{"clientSecret": ...}`, `adc/inbound-identity-key`
   `{"value": ...}`). Create them without the value on a command line or in output, e.g.
   `jq -n --rawfile v <file> '{token: $v}' | aws secretsmanager create-secret --name
   adc/gitops-token --secret-string file:///dev/stdin --query Name`.
4. **Values:**

   ```yaml
   secrets:
     storeRef: {kind: ClusterSecretStore, name: aws-sm, create: false}
     # remoteKeyPrefix: default adc/credentials/ (Secrets Manager names allow /)
   gitops: {credential: {externalSecret: {storeRef: {kind: ClusterSecretStore, name: aws-sm}}}}
   auth: {oidc: {clientSecret: {externalSecret: {storeRef: {kind: ClusterSecretStore, name: aws-sm}}}}}
   adc-inbound-proxy: {identityJwt: {signingKey: {externalSecret: {storeRef: {kind: ClusterSecretStore, name: aws-sm}}}}}
   ```

   `remoteKey` and `property` keep their chart defaults, which match step 3.
5. **Verify:** [secret-store.md](secret-store.md) §4 steps 1-10; step 8 with
   `aws secretsmanager describe-secret --secret-id adc/credentials/<id>` (tags and metadata, no
   value).

Sources: [ESO AWS Secrets Manager provider](https://external-secrets.io/latest/provider/aws-secrets-manager/);
[ESO AWS authentication](https://external-secrets.io/latest/provider/aws-access/).

## 4. Vault outside the cluster through ESO

**Not tested.** Fulfils [secret-store.md](secret-store.md). The owner's store is Vault in the
cluster; a Vault elsewhere (self-run or managed) changes only the store's address and auth.

* **KV v2 mount and ESO policy:** as the owner's
  ([`platform/eso/vault-policy-eso.hcl`](../../../platform/eso/vault-policy-eso.hcl): create,
  read, update, delete, list on `<mount>/data/*` and `<mount>/metadata/*`).
* **Auth:** Vault's `kubernetes` method needs Vault to reach the cluster's API server to review
  tokens; when it cannot, use Vault's `jwt` method with the cluster's service account issuer, or
  on AWS ESO's `auth.iam` (`vaultRole`, `region`; IRSA through `jwt.serviceAccountRef`).
* **Store:** copy [`platform/eso/cluster-secret-store.yaml`](../../../platform/eso/cluster-secret-store.yaml)
  and change `server` (https, with `caBundle` or `caProvider` for a private CA), `path` and the
  `auth` block. Values as recipe 3 step 4 with your store name; the chart's default remote keys
  (`adc/gitops-token`, ...) assume the mount is `adc`.
* **Verify:** [`platform/eso/smoke.sh`](../../../platform/eso/smoke.sh) adapted to your names,
  then [secret-store.md](secret-store.md) §4.

Source: [ESO HashiCorp Vault provider](https://external-secrets.io/latest/provider/hashicorp-vault/).

## 5. Route 53 public and private hosted zones

**Not tested.** Fulfils [dns.md](dns.md). Static records (`aws route53
change-resource-record-sets`, one per name) are always enough ([dns.md](dns.md) §1.2 a); below
is the controller way, one external-dns release per zone, as the owner runs one per side.

* **IAM** for external-dns (IRSA or Pod Identity): `route53:ChangeResourceRecordSets`,
  `route53:ListResourceRecordSets`, `route53:ListTagsForResources` on the hosted zones (name
  them instead of `hostedzone/*`), `route53:ListHostedZones` on `*`.
* **Values per release** (external-dns chart):

  ```yaml
  provider: {name: aws}
  env: [{name: AWS_DEFAULT_REGION, value: <region>}]
  serviceAccount: {annotations: {eks.amazonaws.com/role-arn: <role arn>}}
  sources: [gateway-httproute]
  policy: sync                          # or upsert-only to keep records after the last route
  registry: txt
  txtOwnerId: <cluster>-external        # unique per cluster and zone (dns.md §1.2)
  domainFilters: [example.com]
  extraArgs:
    - --aws-zone-type=public            # internal release: private, domainFilters [int.example.com]
    - --gateway-namespace=<console-ns>
    - --gateway-name=adc-edge           # internal release: the internal side's Gateway
  ```

* **Private zone:** associate it with the cluster's VPC; pods then resolve it through CoreDNS's
  default forward to the VPC resolver ([dns.md](dns.md) §1.3 option 2). A private and a public
  zone with the same name make a split horizon: give the two releases different owner ids.
* **Targets:** without a target annotation external-dns uses the Gateway's status address (the
  NLB's name on EKS); set `external-dns.kubernetes.io/target` on the Gateway for anything else,
  e.g. an API Gateway custom domain's target (recipe 6).
* **TLS:** public names: ACM at the load balancer or API Gateway, or cert-manager DNS-01 with its
  Route 53 solver for a Gateway listener Secret. Private names: DNS-01 needs the name in a
  public zone too ([dns.md](dns.md) §1.4), otherwise a private CA.
* **Verify:** [dns.md](dns.md) §4.

Source: [external-dns on AWS (Route 53)](https://kubernetes-sigs.github.io/external-dns/latest/docs/tutorials/aws/).

## 6. API Gateway in front

**Not tested.** Meets [ingress.md](ingress.md) §1.2 only in part; read the limits first.

* **HTTP API limits that break the contract:** integration timeout **30 s**, not raisable;
  **no response streaming** (AWS documents response streaming for REST APIs only; the default is
  buffered). So sync calls longer than 30 s fail and sync-streaming (SSE) arrives all at once or
  not at all. Payload 10 MB; request line plus headers 10240 bytes. Fine for **webhooks** (the
  proxy answers `202` fast) and async A2A calls; not for SSE or long sync calls.
* **REST API with response transfer mode `STREAM`** on an `HTTP_PROXY` integration lifts the
  streaming limit: streams up to 15 minutes, idle timeout 5 minutes for Regional endpoints (30 s
  for edge-optimized); request bodies are still buffered, which the proxy does not mind.
* **Integration:** a catch-all route (`$default`, or `ANY /{proxy+}`) with an `HTTP_PROXY`
  integration to the side's upstream: a public endpoint (recipe 1 host ports, an NLB), or a
  private integration through a VPC link to an ALB, NLB or Cloud Map service. Private
  integrations of an HTTP API put the stage name in front of the path unless you use the
  `$default` stage or overwrite the path with `$request.path`: the proxy needs the path
  unchanged.
* **Custom domain** per public name (ACM certificate) with an API mapping without a base path;
  DNS: alias or CNAME to the domain's API Gateway target (recipe 5).
* **Values:** `inbound.external.baseUrl: https://<custom domain>`. With no Gateway API behind
  it: `profile: none` and no side `ingress` ([ingress.md](ingress.md) §3.4). With a Gateway API
  Gateway behind it: the forwarded `Host` must be the route hostname (check what the integration
  sends).
* **Verify:** [ingress.md](ingress.md) §4 steps 5-7 through the custom domain, including the
  encoded-path check (step 6) and a signed webhook delivery.

Sources: [HTTP API quotas](https://docs.aws.amazon.com/apigateway/latest/developerguide/http-api-quotas.html);
[response streaming](https://docs.aws.amazon.com/apigateway/latest/developerguide/response-transfer-mode.html);
[HTTP API private integrations](https://docs.aws.amazon.com/apigateway/latest/developerguide/http-api-develop-integrations-private.html).

## 7. Lambda function URLs in front

**Not tested; a poor fit.** A function URL invokes a function; it is not a reverse proxy. You
would write and run a forwarding function, which must:

* rebuild the URL from `rawPath` and `rawQueryString` unchanged and forward to the side's
  upstream ([ingress.md](ingress.md) §1.1);
* forward the body **as received**: Lambda base64-encodes binary bodies (`isBase64Encoded`), so
  decode exactly once; a re-serialised JSON body breaks webhook signatures;
* copy every header (the signature headers of [ingress.md](ingress.md) §1.2) and, for the
  console host, the `cookies` both ways (Lambda turns returned `cookies` into `Set-Cookie`);
* live with the limits: buffered responses up to 6 MB; streaming (Node.js managed runtimes, or a
  custom runtime or the Lambda Web Adapter) up to 200 MB, but function URLs **do not stream for
  a function in a VPC**, which reaching a private cluster needs.

Use it, if at all, for the external side's webhooks to a cluster with a public upstream. Values
and checks as in recipe 6.

Sources: [Invoking Lambda function URLs](https://docs.aws.amazon.com/lambda/latest/dg/urls-invocation.html);
[Lambda response streaming](https://docs.aws.amazon.com/lambda/latest/dg/configuration-response-streaming.html).

## 8. Cloudflare Workers in front

**Not tested.** Meets [ingress.md](ingress.md) §1.2 if the Worker passes requests through
unchanged. Useful to add logic at the edge in front of the owner's tunnel (or any proxied
origin) without touching the cluster.

* **Shape:** a Worker on the route `api.example.com/*` (and the console host if wanted) that
  passes the request on: a fetch of the incoming request goes to the origin in the zone's DNS
  settings (the tunnel, [ingress.md](ingress.md) §6). Keep path, query, body and headers, and
  return the origin's response as is so streams are not buffered:

  ```js
  export default {
    async fetch(request) {
      return fetch(request); // no body read, no header rewrite: path, body and signatures stay intact
    },
  };
  ```

* **Limits:** request body 100 MB on the Free and Pro plans (more on Business and Enterprise);
  no hard wall-clock limit while the client stays connected; time waiting on the origin is not
  CPU time; streamed responses pass through. The origin leg still has Cloudflare's response
  timeout (the owner measured about 125 s without bytes, SP-30): the proxy's SSE keep-alive
  covers streams, not long sync calls.
* **Values:** unchanged from the owner's ([ingress.md](ingress.md) §3.2).
* **Verify:** [ingress.md](ingress.md) §4 steps 4-7 through the Worker's hostname.

Sources: [Workers limits](https://developers.cloudflare.com/workers/platform/limits/);
[Workers routes](https://developers.cloudflare.com/workers/configuration/routing/routes/).

## 9. An external observability stack

**Not tested** (the owner runs an in-cluster collector, [worked-example.md](worked-example.md)).
What the console side sends, at this commit:

* **Inbound Auth Proxy:** traces and metrics over **OTLP gRPC** to
  `adc-inbound-proxy.telemetry.otlpEndpoint` (`http://` plaintext or `https://` TLS, host and
  port; required; `pkg/telemetry/telemetry.go`); JSON logs with trace ids on stdout.
* **Console:** traces (a server span per API request, client spans of its calls to the IdP and
  the kagent controller, which carry the W3C trace context) and metrics over **OTLP gRPC** to
  `telemetry.otlp.endpoint` with `telemetry.resourceAttributes` (`cmd/adc-console/telemetry.go`);
  JSON logs with trace ids on stdout. With `telemetry.otlp.protocol: http` the console exports
  nothing (it speaks gRPC only) and says so in its log; the Gateways below still use `http`.
* **The chart's agentgateway Gateways** (`adc-egress`, `adc-ingress`, edge and side Gateways):
  traces to `telemetry.otlp.endpoint` with `telemetry.otlp.protocol` (`grpc` or `http`) while
  `telemetry.agentgateway.configureTracing: true` (`charts/adc/templates/gateways.yaml`).
* **No header or token settings:** neither value carries credentials. For a hosted backend that
  needs an API key, run a collector in the cluster that receives OTLP, collects the container
  logs (a `filelog` receiver, as the owner's does: `platform/README.md` "telemetry/collector")
  and exports with the key from a Secret.

```yaml
telemetry:
  otlp: {endpoint: http://otel-collector.observability.svc:4317, protocol: grpc}
  resourceAttributes: {deployment.environment: prod}
adc-inbound-proxy:
  telemetry: {otlpEndpoint: http://otel-collector.observability.svc:4317}   # the same collector: a sub-chart cannot read the parent's values
```

* **NetworkPolicies:** admit the console namespace's pods (console, proxy, Gateways) to the collector's
  OTLP port.
* **Verify:** no exporter errors in the proxy's log
  (`kubectl --context <ctx> -n <console-ns> logs deploy/adc-inbound | grep -i otlp`); after an
  Endpoint call, the backend shows one trace with spans of the proxy and agentgateway (the
  owner's checks: `test/smoke/s4/10-trace.sh`, `20-logs.sh`).
