# SP-29 results: external-dns per side hostname (BIND / Cloudflare)

Bead adc-6qj.21; 07 §6 row SP-29; 09 §B (GAP-33, V-26, V-36; B-12). Run 2026-12-12 on the dev
cluster `agent-dev-console-dev` (context `kind-agent-dev-console-dev`).

Files: `run.sh` (re-runnable, PASS/FAIL/OBSERVED per case, cleans up), `namespace.yaml`
(namespace `spike-sp29` + dig pod), `events-probe.yaml` (case E: two throwaway external-dns
instances with `--events-emit`), `run-2026-12-12-1.log` (first run, incl. failure case F; its first
line is a path bug fixed afterwards), `run-2026-12-12-2.log` (second run, all cases, no FAIL).

## Versions

```
$ kubectl -n external-dns get deploy -o jsonpath='{..image}'
registry.k8s.io/external-dns/external-dns:v0.24.0 (chart 1.24.0), two releases:
  external-dns-internal: --source=gateway-httproute --policy=sync --registry=txt --txt-owner-id=adc-dev-internal
     --txt-prefix=extdns-%{record_type}- --domain-filter=int.shareplay.com --provider=rfc2136 (10.96.0.53, TSIG, --rfc2136-axfr)
     --gateway-namespace=adc-system --gateway-name=adc-internal --interval=1m --events
  external-dns-external: same shape, --provider=cloudflare --cloudflare-proxied --domain-filter=shareplay.com
     --exclude-domains=int.shareplay.com --txt-owner-id=adc-dev-external --gateway-name=adc-edge
BIND 9.20.31 (internetsystemsconsortium/bind9:9.20@sha256:978201d9…); Gateway API v1.7.0; agentgateway v1.8.1
Gateways adc-system/adc-internal (MetalLB 172.18.250.1), adc-edge (172.18.250.2), listeners http/https, allowedRoutes Same
```

## Change made to a shared object (allowed by the spike brief)

**Gateway `adc-system/adc-edge` now carries `external-dns.kubernetes.io/target: <tunnel-id>.cfargotunnel.com`**
(tunnel `agent-dev-console-dev`), set by `run.sh` at 2026-12-12T04:32Z and left in place as the
intended dev deployment config. Nothing else shared was changed (no external-dns/BIND/CoreDNS config).

## Questions -> observed facts

Timings are seconds from `kubectl apply`/`delete` of the route to the state being visible
(polled every 1 s); both runs agree within ~1 s.

| # | Question | Observed (evidence: run logs) |
|---|---|---|
| M1-int | Internal route -> BIND record (V-36)? | HTTPRoute on `adc-internal` with hostname `sp29-<r>.int.shareplay.com` -> **A 172.18.250.1** (the Gateway's `status.addresses`, MetalLB) in BIND by TSIG update after **6.4 s**; resolves from a pod in another namespace through the CoreDNS forward after **6.7 s**. TXT `extdns-a-<host>` = `heritage=external-dns,external-dns/owner=adc-dev-internal,external-dns/resource=httproute/adc-system/<route>`. Record TTL **0** (no TTL annotation). |
| M1-ext | External route -> Cloudflare record, where does the target sit, proxied? (V-26) | HTTPRoute on `adc-edge` -> **CNAME `<host>` -> `<tunnel-id>.cfargotunnel.com`, proxied=true, ttl=1 (auto)** after **8.1-8.7 s**, + TXT `extdns-cname-<host>` (owner `adc-dev-external`). Target comes from the **Gateway** annotation; proxied from the instance flag `--cloudflare-proxied`. Public resolution (1.1.1.1 -> Cloudflare anycast A) after **10-12 s**. |
| M2 | One record per side hostname from several routes? | Second route (other path, same hostname) on the same Gateway: **exactly one A (resp. CNAME) and one TXT**, both sides. The TXT keeps naming the first route. |
| M3 | Record kept while ≥ 1 route remains? | First route deleted, record still present after 75 s (> one full 1 min interval), both sides. **The TXT `resource=` label still names the deleted route** (not updated). |
| M4 | Removed with the last route? | Last route deleted -> internal A+TXT gone from BIND after **6.3-7.2 s**, NXDOMAIN from a pod via CoreDNS after **6.5-7.3 s**; Cloudflare CNAME+TXT gone after **9.2-9.5 s**. |
| A1 | Which annotations work on the **route**? | Route with `external-dns.kubernetes.io/target: example.com`, `…/ttl: "300"`, `…/cloudflare-proxied: "false"` -> `CNAME <tunnel-id>.cfargotunnel.com proxied=false ttl=300`: **route-level `ttl` and `cloudflare-proxied` are honoured, route-level `target` is ignored** (Gateway target wins). |
| H1 | Side hostname changed on an existing route? | `spec.hostnames` h1 -> h2 on the same route (internal): new A after 6.4 s, old A+TXT removed by 6.7-7.0 s. |
| X1 | Route in another namespace (console-ns ≠ adc-system)? | Route in `spike-sp29` with parentRef `adc-system/adc-internal` -> `Accepted=False/NotAllowedByListeners` (listener `allowedRoutes: Same`) -> **no record** after 75 s. external-dns only publishes routes the Gateway accepted. |
| X2 | Sides isolated? | `*.shareplay.com` hostname on `adc-internal` -> no record in BIND nor Cloudflare (instance filtered by Gateway name and domain). |
| U1 | Hostname already held by an unowned record? | Pre-created unowned `A sp29-<r>u.shareplay.com 192.0.2.1`; route on `adc-edge` with that hostname -> **nothing changed, no TXT, no log line at info level, no error metric**; record untouched after the route is deleted. (Same protection keeps `vault.shareplay.com`, `dev-console.shareplay.com` safe; Z3 PASS.) |
| F (IT-FI-28) | Failed create: orphan TXT reproducible? | **Yes (reproduced, 2nd time after the net-area smoke).** `adc-edge` without target annotation -> plan `A <host> 172.18.250.2` proxied + TXT `extdns-a-<host>`; Cloudflare's batch call fails (9003 "Target 172.18.250.2 is not allowed for a proxied record"), external-dns falls back to individual creates: **the TXT is written, the A is refused**. `consecutive_soft_errors` -> 1. Setting the Gateway annotation while the route exists recovers without touching the route (CNAME + `extdns-cname-` TXT after 8.5 s). After the route is deleted the CNAME + its TXT go (8.6 s) but **`extdns-a-<host>` stays forever** (checked 75 s later; deleted by hand). Mechanism: the TXT registry only cleans ownership TXTs paired with a record it manages; an `A`-typed TXT with no A record is never planned for deletion. |
| S | What can the console observe (DNSReady-style)? | **HTTPRoute status:** only agentgateway's `status.parents` (Accepted/ResolvedRefs); external-dns writes nothing to routes. **Events:** the shared instances emit none (`--events` is only event-triggered sync; `--events-emit` is empty). **Metrics** (`:7979`): aggregate only (`controller_consecutive_soft_errors`, `registry_errors_total`, `last_sync_timestamp`), no per-hostname series. **DNS itself:** internal hostname resolvable via CoreDNS; external via public DNS (proxied -> Cloudflare IPs, not the CNAME). |
| E | What would `--events-emit` give? (own probe instances, `events-probe.yaml`) | With `--events-emit=RecordReady,RecordDeleted,RecordError`, external-dns writes `events.k8s.io/v1` Events (`reportingController=external-dns`, `reportingInstance=external-dns/source/gateway-httproute`) **on the HTTPRoute**: `RecordReady` (action Created) after 6.9 s; `RecordError` (provider unreachable) after 7.0 s — **type `Normal`, not `Warning`**, repeated each retry, on every route carrying the hostname; `RecordDeleted` after 5.8 s **attached to the route named in the TXT `resource=` label (the first, already deleted route), not the last one**. Note: `{record, owner, type, ttl, targets}`; events only on change (the second route of an existing record gets no RecordReady). |

## Conclusion

external-dns v0.24 (HTTPRoute source, `sync`, TXT registry) does what 06 §6.2 / A-12 assume:
**one record per side hostname, created within ~7 s (BIND) / ~9 s (Cloudflare) of the first route,
kept while any route with that hostname is accepted on the side's Gateway, removed within ~7 s /
~9.5 s of the last route's deletion**. Generated routes need **no annotation** for this: the
external side's CNAME-to-tunnel target is a **Gateway annotation (platform prerequisite)**;
route-level `ttl` / `cloudflare-proxied` work if wanted. The internal side's A target is the
Gateway's MetalLB status address and the record resolves from pods through CoreDNS (V-36 holds).
Preconditions the platform must meet: routes must be **Accepted** by the side Gateway (console
namespace allowed by the listener's `allowedRoutes`; with today's `Same` the console namespace must
be `adc-system`), and the instance must be filtered to that Gateway (`--gateway-name/namespace`).
Failure mode: a refused create can leave a permanent orphan ownership TXT (harmless for resolution,
but it blocks nothing and is never cleaned). No DNS status is available to the console from routes
or the shared instances; only DNS lookups (or events if the platform enables `--events-emit`).

## Can now be written

* **04 D-Q-34 / 06 §6.2 / FR-176 (DNS mechanism, `inbound.<side>.dns`):** mechanism confirmed;
  `inbound.<side>.dns` needs no record target and no per-route annotation. The console only renders
  `spec.hostnames` = side hostname on `adc-ep-<e>-<side>` routes. Optional route annotations the shape
  may expose: `external-dns.kubernetes.io/ttl`, `…/cloudflare-proxied` (both honoured on routes).
  `…/target` must not be on the route (ignored); it is a platform-side Gateway annotation (ASM-19).
  Platform prerequisites (04 ASM-19..21): one instance per side filtered by Gateway + zone, `sync`,
  TXT registry with `%{record_type}` prefix; side Gateway's listeners must admit the console namespace.
* **06 V-26, V-36, GAP-33 (DNS part):** resolved as above (Gateway target annotation; proxied by
  instance flag or route annotation; MetalLB status address as A target; CoreDNS forward works).
* **IT-RA-25 / IT-RAG-42 (T2):** expected output = routes with the side hostname and no DNS
  annotations by default (or ttl/proxied if the values set them); no DNS state in the console
  (the withdrawn `fake-dns-check` stays withdrawn).
* **IT-EDGE-02 (T3, stub-dns):** query the side hostname after creating `ep-bearer`, `ep-hook`: one
  record per side hostname (A = Gateway status address, TXT `extdns-a-<host>`), bound ~10 s (+ the
  1 min interval as worst case after a missed event).
* **IT-EDGE-03:** disabling one Endpoint / deleting one of two keeps the record (verified ≥ 1 interval);
  deleting the last removes it within ~10 s.
* **IT-FI-28:** provider down -> records appear after recovery without route changes (F2: 8.5 s after
  the fix; external-dns retries every interval). Expected-result check must be a DNS query, not
  `DNSReady` (no such status exists). Add: after a provider *refusal* an `extdns-<type>-<host>` TXT
  may be left; the test should tolerate or assert it per the owner's decision.
* `Tc_edge` (07 timing table): DNS record within ≤ 15 s typical, ≤ interval (60 s) + 15 s bound.

## Still open

* `DNSReady`-style status: only via `--events-emit` (needs a platform setting on the shared
  instances; events are `Normal` even for errors and RecordDeleted lands on the TXT's named route)
  or a console-side DNS lookup. **Owner decision** whether the console shows DNS state at all
  (it was withdrawn in r7, A-28) — if yes, enable `--events-emit` on both instances (not done here).
* Orphan ownership TXT after a refused create (F): external-dns behaviour, not fixable by config;
  owner decides whether a periodic cleanup / runbook step is wanted. Root cause on the dev cluster
  (missing Gateway target annotation) is now fixed.
* Internal-side provider failure (BIND down) was not provoked on the shared BIND; the probe with an
  unreachable RFC 2136 server shows soft-error retries + RecordError events. T3's toxiproxy case
  (IT-FI-28) covers it. Note: RFC 2136 without `--rfc2136-axfr` cannot delete (warning in logs);
  the shared instance has it on.
* Unowned-record conflict (U1) is silent at info level; a platform operator only sees it with debug logs.
* Internal records have TTL 0 (BIND SOA negative TTL 60, CoreDNS cache 10): fine for the dev cluster.
