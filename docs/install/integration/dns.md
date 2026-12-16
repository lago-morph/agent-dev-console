# DNS

The console **publishes no DNS record and calls no DNS API**. Its whole DNS contract is a short
list of names fixed at install time, the console host and one hostname per Endpoint side, which
someone must make resolvable for the callers of each. The platform does that either with static
records or with any controller that reads Gateway API route hostnames (external-dns with any
provider). Integrating another DNS provider needs **no console code**.

Sources (they win where this summary differs): `docs/04` §4.4.2 row "DNS", §9.2, §9.3; `docs/06`
§6.2 (contract paragraph, SP-29 facts); the DNS comment in `charts/adc/values.yaml` and the
schema descriptions of `inbound.<side>.dns`; `cmd/adc-console/compose.go` and `pkg/api/config.go`
(`inbound.<side>.dns` informational); `platform/README.md` "DNS" and `platform/net/`. How the
traffic for these names reaches the cluster is the [ingress chapter](ingress.md).

**Tested:** only the owner's setup (§6): external-dns v0.24 with the Cloudflare provider for the
internet zone and with the RFC 2136 provider into an in-cluster BIND for the internal zone
(spike SP-29, `platform/net`). Everything about other providers is guidance; Route 53 is an
untested recipe in [recipes.md](recipes.md).

## 1. What the console expects from the platform

### 1.1 The names

| Name | Comes from | Must resolve for | To |
|---|---|---|---|
| console host | host of `endpoints.external.url` | the people's browsers (the IdP redirects the browser back to `<url>/auth/callback`) | whatever carries the console host ([ingress.md](ingress.md) §1.1): the edge Gateway's address, a tunnel, a load balancer, an API gateway |
| external side host | host of `inbound.external.baseUrl` (= `inbound.external.ingress.hostname` when the side has `ingress`) | the external callers (webhook senders, A2A clients) | what carries that side |
| internal side host | host of `inbound.internal.baseUrl` (= `.ingress.hostname`) | the internal callers, usually pods in the cluster (through cluster DNS) | the internal Gateway's address, or what carries that side |

One record per side serves every Endpoint of that side: all Endpoints share the side's base URL
(`docs/06` §6.2). A side whose base URL is the proxy Service's cluster name (e.g.
`http://adc-inbound.<console-ns>.svc.cluster.local:8080`, [ingress.md](ingress.md) §3.4) needs no
record at all; cluster DNS already resolves it.

### 1.2 Two ways to publish them

**(a) Static records**, created once by the platform in any zone (public, private, split
horizon). This is always enough: the names do not change while the values do not, and a record
that outlives the last route does no harm, because the proxy answers `404` for unknown and
disabled Endpoints. **Required** for names that no route carries: the console host with
`ingress.profile: none`, and a side without `inbound.<side>.ingress` (no route, so a route-reading
controller has nothing to read).

**(b) A controller that reads Gateway API route hostnames**, e.g. external-dns with source
`gateway-httproute` and any of its providers. Facts it must respect (SP-29; `docs/06` §6.2;
`docs/04` §9.2 ASM-15):

* It must watch HTTPRoutes in `<console-ns>`: the console route `adc-console` (chart) and the
  side routes `adc-ep-<e>-<side>` (generated) live there ([ingress.md](ingress.md) §2).
* **Only routes `Accepted` by a Gateway are published.** A listener that does not admit routes
  from `<console-ns>` means no record ([ingress.md](ingress.md) §1.3).
* The **record target** comes from the Gateway: its status address by default (e.g. a
  LoadBalancer address), or the annotation `external-dns.kubernetes.io/target` **on the
  Gateway** (a CNAME target such as a tunnel's hostname). On a route the target annotation is
  ignored. The console puts no annotation on its routes; chart-rendered Gateways take theirs
  from the values (§3).
* With external-dns policy `sync`, the record appears seconds after the first route with the
  hostname is accepted and is removed after the last one goes (`docs/06` §6.2: about 7-10 s in
  SP-29); policy `upsert-only` keeps it.
* **One cluster per owner id per zone:** two clusters running external-dns with the same
  `txtOwnerId` and policy `sync` against one zone delete each other's records.
* A provider that refuses a record (e.g. an A record where the zone expects a CNAME) can leave an
  orphan ownership TXT record that external-dns never removes (`docs/09` Q-64, open).
* To keep one controller to one side, filter by Gateway (external-dns `--gateway-namespace`,
  `--gateway-name`) and by zone (`domainFilters`), as the owner does (§6).

### 1.3 Internal zone options

The internal side's callers are usually pods, so its name must resolve **through the cluster's
DNS**. Options, cheapest first:

1. **No DNS:** base URL = the proxy Service name (above); no TLS, no ingress, in-cluster only.
2. **A private zone** of the cloud or the company (e.g. a private hosted zone attached to the
   cluster's network) that the nodes' resolvers, and so CoreDNS, already query.
3. **An in-cluster DNS server** for the zone plus a CoreDNS forward block, as the owner does
   (BIND, §6).

Any of them can be static or controller-fed (§1.2).

### 1.4 TLS hand-off

The console requests no certificate. Where TLS ends ([ingress.md](ingress.md) §1.2) a
certificate must cover the name: at a forwarder (tunnel, API gateway, load balancer) that is the
forwarder's own setting; on a chart-rendered Gateway it is a Secret named in the values
(`ingress.gateway.tls.secretName`, `inbound.<side>.ingress.gateway.tls.secretName`, in
`<console-ns>`), created by the platform before the Gateway is used (e.g. a cert-manager
Certificate). A wildcard for the side's zone is fine. For a private internal zone, an ACME
DNS-01 challenge still needs a **public** zone that holds `_acme-challenge.<name>`; a private
CA works too if every caller trusts it.

## 2. What the console produces

* **No DNS records**, no DNS objects (no `DNSEndpoint`), no calls to a DNS provider.
* **Hostnames on routes:** `HTTPRoute adc-console` with the host of `endpoints.external.url`
  (chart, only with `ingress.profile: gateway`); `HTTPRoute adc-ep-<e>-<side>` with
  `inbound.<side>.ingress.hostname` (GitOps commit, only for sides with `ingress`), all in
  `<console-ns>` ([ingress.md](ingress.md) §2). No annotations on the routes.
* **Gateway annotations** only as given in the values, on chart-rendered Gateways (`adc-edge`,
  side Gateways with `create: true`).
* **Settings API:** `GET /api/v1/config` (signed in) reports per side `inbound.<side>.dns: true`
  when `inbound.<side>.dns` is set in the values (`pkg/api/config.go`). That is all the setting
  does: it changes no manifest, and the UI does not depend on it.

## 3. Helm values

| Value | Meaning |
|---|---|
| `endpoints.external.url` | the console host is its host |
| `inbound.<side>.baseUrl` | the side host is its host |
| `inbound.<side>.ingress.hostname` | the hostname on the side's generated routes; must equal the host of `baseUrl` (chart check) |
| `inbound.<side>.dns` | optional, **informational**: `{provider: external-dns \| none, zone: <zone>}`, who publishes the side hostname and in which zone; reported by the settings API, changes nothing in the cluster |
| `ingress.gateway.annotations`, `inbound.<side>.ingress.gateway.annotations` | annotations of the chart-rendered edge and side Gateways, e.g. `external-dns.kubernetes.io/target` (only with `create: true`; on your own Gateway set them yourself) |
| `ingress.gateway.tls.secretName`, `inbound.<side>.ingress.gateway.tls.secretName` | the TLS Secret of a chart-rendered Gateway's listener (§1.4) |

Example: an internet zone fed by external-dns through a CNAME target, an internal side without
DNS.

```yaml
endpoints: {external: {url: https://console.example.com}}
ingress:
  profile: gateway
  gateway:
    create: true
    name: adc-edge
    listenerPort: 443
    tls: {secretName: adc-edge-tls}                                      # listener https; Secret made by the platform
    annotations: {external-dns.kubernetes.io/target: edge.example.net}   # the record target of every route on adc-edge
inbound:
  external:
    baseUrl: https://api.example.com
    ingress: {create: true, gateway: {name: adc-edge, sectionName: https}, hostname: api.example.com}
    dns: {provider: external-dns, zone: example.com}                     # informational
  internal:
    baseUrl: http://adc-inbound.adc-system.svc.cluster.local:8080        # no record needed
```

## 4. How to verify it

Read-only; replace `<ctx>`, `<host>` and the namespaces.

1. Routes accepted ([ingress.md](ingress.md) §4 step 3); a controller publishes nothing before.
2. Each name resolves where its callers are: `dig +short <host>` from outside (public names);
   for the internal name, from inside the cluster, e.g. `kubectl --context <ctx> -n <ns> exec
   <a pod with nslookup> -- nslookup <host>`. The answer is the target of §1.1.
3. With external-dns: its log names each record it created
   (`kubectl --context <ctx> -n <external-dns-ns> logs deploy/<release> | grep <host>`), and the
   zone holds the ownership TXT record next to it (name per your `txtPrefix`).
4. Certificate: `openssl s_client -connect <host>:443 -servername <host> </dev/null 2>/dev/null
   | openssl x509 -noout -subject -ext subjectAltName` covers `<host>`; with cert-manager
   `kubectl --context <ctx> -n <console-ns> get certificate` is `Ready`.
5. End to end: the reachability checks of [ingress.md](ingress.md) §4 steps 4-6 by name.

## 5. Not supported

* The console creating, changing or deleting DNS records, or reading DNS status (A-28).
* Per-Endpoint DNS names (one hostname per side).
* `inbound.<side>.dns` driving anything: it is informational.
* A route-reading controller for names no route carries (`ingress.profile: none`, a side without
  `ingress`): use static records.
* Cleanup of orphan ownership TXT records (`docs/09` Q-64).
* Any DNS setup other than the owner's Cloudflare and BIND as a tested one; new providers and
  their tests are the 0.3 idea adc-dqr.16.

## 6. The owner's platform (worked example)

From [worked-example.md](worked-example.md), `platform/README.md` "DNS" and
[`platform/net/`](../../../platform/net/); the only tested setup.

* **Internet zone:** Cloudflare zone `shareplay.com`. external-dns release
  `external-dns-external` ([values](../../../platform/net/external-dns-external-values.yaml)):
  provider `cloudflare`, source `gateway-httproute`, only routes on Gateway `adc-system/adc-edge`
  (`--gateway-namespace`, `--gateway-name`), domain filter `shareplay.com` excluding
  `int.shareplay.com`, proxied records, owner id `adc-mvp-external`, policy `sync`, TXT prefix
  `extdns-%{record_type}-`. It publishes `adc.shareplay.com` (route `adc-console`) and
  `adc-api.shareplay.com` (routes `adc-ep-<e>-external`) as CNAMEs to
  `<tunnel-id>.cfargotunnel.com`, the target annotation on `adc-edge` (`values-mvp.yaml`
  `ingress.gateway.annotations`; the tunnel id from ConfigMap `cloudflared/tunnel-info`, key
  `id`). Without that annotation external-dns tries an A record to the Gateway's address,
  Cloudflare refuses it and an orphan TXT stays (SP-29).
* **Internal zone:** `mvp.int.shareplay.com`, private to the cluster: BIND in namespace `bind`
  (ClusterIP `10.96.0.53`, authoritative, TSIG-signed updates only), a CoreDNS server block
  forwarding the zone to it, and external-dns release `external-dns-internal`
  ([values](../../../platform/net/external-dns-internal-values.yaml)): provider `rfc2136`, only
  routes on `adc-system/adc-internal`, owner id `adc-mvp-internal`. It publishes
  `adc-api.mvp.int.shareplay.com` as an A record to `adc-internal`'s MetalLB address.
* **TLS:** Cloudflare's edge holds the public certificates. `adc-internal` uses Secret
  `adc-system/adc-internal-tls`, a Let's Encrypt wildcard `*.mvp.int.shareplay.com` from
  cert-manager (ClusterIssuer `letsencrypt-cloudflare`, DNS-01 through the public Cloudflare
  zone; cert-manager queries only public resolvers, because the in-cluster zone would hide the
  public challenge records).
* **Values:** `inbound.<side>.dns` is not set in `values-mvp.yaml`; publishing is entirely the
  platform's.
* **One cluster at a time** runs these owner ids against the zone; a second cluster built under
  the same name must scale its `external-dns-external` to 0 first (`platform/README.md` "DNS").
* **Checks:** [`platform/net/smoke.sh`](../../../platform/net/smoke.sh);
  `test/smoke/s3/20-reach.sh` (the internal name resolves in the cluster to `adc-internal` with
  a trusted certificate; the external name is published with an ownership record naming a side
  route).

To replace Cloudflare or BIND: keep §1-§4, run your controller (or write static records) for
the three names, change or drop the target annotation, and change the names in the rows
"`shareplay.com`", "`mvp.int.shareplay.com`, ...", "`adc-mvp-external`, `adc-mvp-internal`" and
"`10.96.0.53`, ..." of [worked-example.md](worked-example.md) §2.
