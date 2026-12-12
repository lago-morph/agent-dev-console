# SP-30 results: side Gateways and the Cloudflare tunnel (path/query, SSE, Cloudflare timeout)

Bead adc-6qj.22; `06` V-27 (GAP-30, GAP-33), `04` ASM-16, ASM-23, D-Q-15, R-08, R-22; `07` §6 SP-30.
Run on 2026-12-12 on the dev cluster `agent-dev-console-dev`. AWS API Gateway part dropped (r9, `00` §21.1).

## Versions

| Component | Version |
| --- | --- |
| agentgateway (adc-edge, adc-internal) | `cr.agentgateway.dev/agentgateway:v1.8.1`, Gateway API v1.7.0 |
| cloudflared | `cloudflare/cloudflared:2026.12.0` (remotely managed tunnel `agent-dev-console-dev`, 2 replicas) |
| external-dns | `registry.k8s.io/external-dns/external-dns:v0.24.0` (external: Cloudflare, internal: RFC 2136/BIND) |
| client | host curl 8.18.0 (HTTP/2 by default), pod `curlimages/curl:8.17.0`, `a2a-caller` (adc-stubs) |
| backends | `agent-recorder` (raw request target, SSE `#script:stream`), `stub-llm` (`#script:delay`, SSE) |

## Setup (run.sh setup)

* HTTPRoutes `adc-system/sp30-ext` (parent `adc-edge`, hosts `sp30-<sfx>.shareplay.com`,
  `sp30-<sfx>-tls.shareplay.com`) and `adc-system/sp30-int` (parent `adc-internal`, host
  `sp30-<sfx>.int.shareplay.com`): `/v1/messages` (Exact) -> stub-llm:8080, `/` -> agent-recorder:8083;
  ReferenceGrant `adc-stubs/sp30-backends`. Manifests in `manifests/`.
* Tunnel: two ingress rules added by GET-modify-PUT (vault rule, catch-all and `warp-routing` kept):
  `sp30-<sfx>.shareplay.com -> http://adc-edge.adc-system.svc.cluster.local:80` and
  `sp30-<sfx>-tls.shareplay.com -> https://adc-edge.adc-system.svc.cluster.local:443` (`noTLSVerify`,
  adc-edge has a private-CA cert). external-dns published both proxied CNAMEs to the tunnel
  within seconds of applying the route (04:57:53Z); BIND got the internal A record (172.18.250.1) at 04:57:51Z.
* Paths measured: `direct` (pod -> agent-recorder Service, baseline), `int` (pod -> adc-internal,
  HTTPS/h2, LE cert), `edge` (host -> adc-edge 172.18.250.2:443, h2), `edge80` (host -> adc-edge :80,
  HTTP/1.1), `cf` (host -> Cloudflare edge h2 -> tunnel -> adc-edge :80), `cf11` (same, client
  HTTP/1.1), `cftls` (Cloudflare -> tunnel -> adc-edge :443).

## Q1: path and query byte for byte

Each request carries a unique marker; the request target recorded by agent-recorder is compared
to the bytes sent. Sent with `curl --request-target` (curl's URL parser itself would percent-encode
raw UTF-8 and drop a lone `?`, which looked like a hop change in a first attempt).

Cases: `a%2Fb/c%2fd`; `//double//slash/`; `seg;p=1;q/x;y`; `%E2%9C%93/%C3%A9%F0%9F%98%80`; raw
UTF-8 `raw-✓-é`; `a/../b/./c/%2E%2E/d`; `%25%20+%3F%23%26%3D~!$'()*,:@`;
`?b=2&a=1&a=3&empty=&flag&x=%2F%20+y&=v&&z=%E2%9C%93&Q=%3d`; `?a=1;b=2&c`; `?a=?b/c`; lone `?`;
query of 4k / 8k / 16k / 24k bytes.

**Observed** (`./run.sh paths`, 100 PASS, 0 FAIL, 5 OBSERVED; same in three runs):

* Every case that reached the backend arrived **byte for byte identical** on all seven paths:
  no decoding of `%2F`/`%2f` (case kept), no merging of `//`, no `;` stripping, no dot-segment
  removal (`..`, `.`, `%2E%2E` kept), no re-encoding, query order / duplicates / empty names and
  values / `&&` / lone trailing `?` all kept. This holds for both side Gateways and for
  Cloudflare edge + cloudflared (origin http and https; client h2 and HTTP/1.1).
* Raw (unencoded) UTF-8 bytes in the target: adc-edge / adc-internal pass them unchanged;
  **Cloudflare rejects them with HTTP 400** (empty body, `cf-ray` set, nothing reaches the
  tunnel) for h2 and HTTP/1.1. Such a target is invalid per RFC 3986 anyway; percent-encoded
  UTF-8 passes.
* Long URLs: through Cloudflare 24k (and by hand 30k/32k/40k/64k) pass; 100k fails at the edge
  (curl status 000). **agentgateway's HTTP/2 listeners answer `431` once path + headers exceed
  ~16 KiB** (by hand: 16 000-byte query 200, 16 100 -> 431) — seen on `int` and `edge` (h2). The
  same request over HTTP/1.1 (`edge80`, and Cloudflare -> cloudflared -> adc-edge, which uses
  HTTP/1.1 to the origin) passes up to at least 64k.

```
PASS     paths cf pct2F (status 200, len 38)
PASS     paths cf dotseg (status 200, len 47)
PASS     paths cf query (status 200, len 83)
PASS     paths cf empty-query (status 200, len 33)
PASS     paths cftls specials (status 200, len 62)
OBSERVED paths int long24k: status 431, not recorded (len 24032)
OBSERVED paths edge long24k: status 431, not recorded (len 24033)
OBSERVED paths cf unicode-raw: status 400, not recorded (len 40)
```

## Q2: SSE not buffered

`SendStreamingMessage` to agent-recorder with `#script:stream 8 500` (11 events, 500 ms apart).
Arrival time of each `data:` line from request start (`./run.sh sse`, second run):

```
PASS     sse direct-pod: 11 events, arrival ms: 1 502 1002 1502 2002 2503 3003 3504 4004 4504 5005
PASS     sse int-pod: 11 events, arrival ms: 1 502 1002 1502 2003 2503 3003 3503 4004 4504 5005
PASS     sse int-host-h2: 11 events, arrival ms: 28 529 1030 1530 2030 2530 3031 3531 4031 4532 5032
PASS     sse edge-host-h2: 11 events, arrival ms: 14 514 1015 1515 2016 2516 3017 3517 4018 4518 5018
PASS     sse edge-host-h1-80: 11 events, arrival ms: 55 514 1015 1515 2015 2516 3016 3516 4017 4517 5018
PASS     sse cf-h2: 11 events, arrival ms: 155 654 1151 1654 2154 2653 3156 3651 4151 4654 5154
PASS     sse cf-h1: 11 events, arrival ms: 153 651 1151 1653 2152 2656 3152 3651 4151 4653 5154
PASS     sse cftls-h2: 11 events, arrival ms: 161 652 1153 1654 2154 2653 3153 3655 4155 4655 5156
PASS     sse cf-h2-gzip: 11 events, arrival ms: 176 670 1171 1672 2172 2695 3172 3673 4176 4673 5183
```

**Observed:** every event arrives on its own, 500 ms apart, through both side Gateways and
through Cloudflare + tunnel (h2 and HTTP/1.1 client, http and https origin). No buffering; the
only cost is a constant offset (~0-50 ms side Gateway, ~150-220 ms Cloudflare round trip from
this host). With `Accept-Encoding: gzip` Cloudflare does not compress `text/event-stream`
(response headers: `content-type: text/event-stream`, `cache-control: no-cache`,
`server: cloudflare`, `cf-cache-status: DYNAMIC`, no `content-encoding`).

## Q3: Cloudflare response timeout (long sync call, idle SSE stream)

stub-llm `#script:delay S` (no response bytes for S s) and stub-llm `stream:true`
`#script:stream 2 S000` (4 SSE events at once, S s silence, 4 more). Through Cloudflare and, as a
control, straight to adc-edge. S = 90 and 130, once each (the 130 s case repeated once with the
curl exit code and the idle-SSE control added):

```
OBSERVED timeout sync-cf 90s: 200 90.229599s                       (run 1)
OBSERVED timeout sync-edge 90s (control): 200 90.011960s
OBSERVED timeout idle-sse-cf 90s gap: 200 90.261919s events: 8/8
OBSERVED timeout sync-cf 130s: 524 125.183640s body: error code: 524
OBSERVED timeout sync-edge 130s (control): 200 130.009401s
OBSERVED timeout idle-sse-cf 130s gap: 200 125.251148s events: 4/8
OBSERVED timeout sync-cf 130s delay: 524 125.140261s exit=0 body: error code: 524          (run 2)
OBSERVED timeout sync-edge 130s delay: 200 130.011009s exit=0
OBSERVED timeout idle-cf SSE with 130s gap: 200 125.159126s exit=92 data lines 4/8, last event: content_block_delta
OBSERVED timeout idle-edge SSE with 130s gap: 200 130.011482s exit=0 data lines 8/8, last event: message_stop
```

**Observed:**

* Cloudflare's timeout on this zone/plan is **~125 s, not 100 s** (three cuts at 125.14-125.25 s
  from request start; 90 s passes). A sync call without response headers by then gets
  **`524`** with body `error code: 524` from Cloudflare (origin finishes normally later; the
  client never sees it).
* The same timeout applies **between bytes of an open SSE stream**: after 125 s of silence
  Cloudflare cuts the stream. Status 200 and the earlier events had already arrived; the client
  sees an **HTTP/2 stream reset (curl exit 92)**, not a clean end and no error event. A gap of
  90 s is fine; so a stream that sends something (event or SSE comment) more often than every
  ~2 min is not cut — total stream length was not limited in these runs (max tested 90 s gaps).
* adc-edge (agentgateway v1.8.1, no timeout policy) cuts neither (control 130 s: 200, complete).

## Q4: headers that reach the backend (trusted-header input for the proxy)

Client sent spoofed `X-Forwarded-For: 203.0.113.7`, `X-Real-IP`, `Forwarded`, `True-Client-IP`,
`X-Forwarded-Proto: gopher`, `X-Forwarded-Host: evil.example` (+ `CF-Connecting-IP` off Cloudflare).
Recorded at agent-recorder (`./run.sh headers`; the caller's public address masked):

```
edge (no Cloudflare): x-forwarded-for: 203.0.113.7, x-real-ip: 203.0.113.9, forwarded: for=203.0.113.10,
  true-client-ip: 203.0.113.11, x-forwarded-proto: gopher, x-forwarded-host: evil.example,
  cf-connecting-ip: 203.0.113.8, traceparent: 00-…, host: sp30-….shareplay.com   (source = adc-edge pod IP)
cf: x-forwarded-proto: https, cdn-loop: cloudflare; loops=1, cf-connecting-ip: <client-public-ip>,
  cf-ipcountry: US, cf-ray: a68a…-IAD, cf-visitor: {"scheme":"https"}, cf-warp-tag-id: <uuid>,
  x-forwarded-host: evil.example, forwarded: for=203.0.113.10, true-client-ip: 203.0.113.11,
  x-forwarded-for: 203.0.113.7,<client-public-ip>, traceparent: 00-…, host: sp30-….shareplay.com
cf, no client headers: x-forwarded-proto: https, cdn-loop, cf-connecting-ip: <client-public-ip>, cf-ipcountry,
  cf-ray, cf-visitor, cf-warp-tag-id, x-forwarded-for: <client-public-ip>, traceparent, host
cf with a client CF-Connecting-IP header: 403 "error code: 1000", never reaches the tunnel
```

**Observed:**

* agentgateway (side Gateways) adds **nothing** but `traceparent` (from the tracing policy
  `adc-gateways-tracing`): it does not append to `X-Forwarded-For`, does not set
  `X-Forwarded-Proto`/`-Host`/`Forwarded`, and forwards every client-sent forwarding header
  unchanged. The backend's TCP peer is the Gateway pod (cloudflared's address is not visible).
* Cloudflare + cloudflared: sets `CF-Connecting-IP` (client-supplied one is refused, 403/1000),
  **appends** the real client IP as the last `X-Forwarded-For` entry (client entries kept in front),
  **overwrites** `X-Forwarded-Proto: https`, **drops** `X-Real-IP`, passes `Forwarded`,
  `True-Client-IP` and `X-Forwarded-Host` **unchanged (spoofable)**; adds `CF-Ray`, `CF-Visitor`,
  `CF-IPCountry`, `CDN-Loop`, `Cf-Warp-Tag-Id`. `Host` is the public hostname (both origin schemes).
* Hence on the external side only `CF-Connecting-IP` or the **last** `X-Forwarded-For` entry is
  trustworthy, and only if the proxy can tell the request came through the tunnel; on the
  internal side and for requests reaching adc-edge directly every forwarding header is
  client-controlled.

## Cleanup

`./run.sh cleanup` (run at the end of `all`): tunnel rules removed by GET-filter-PUT — the config
afterwards is identical (`diff` of `jq -S`) to the one read before the spike (vault rule, catch-all,
`warp-routing`); `https://vault.shareplay.com/v1/sys/health` 200; HTTPRoutes, ReferenceGrant and
namespace `spike-sp30` deleted; external-dns deleted the two CNAMEs + TXT records and the BIND A +
TXT record (logs 05:16:15-17Z; Cloudflare API shows no `sp30` record).

## Conclusion

V-27 holds for the MVP edge: adc-edge, adc-internal and the Cloudflare tunnel forward path and
query byte for byte (for any RFC 3986-valid target) and pass SSE unbuffered. Two limits to state:
(1) Cloudflare rejects raw non-ASCII target bytes (400) and agentgateway's HTTP/2 listeners reject
requests whose path + headers exceed ~16 KiB (431); (2) ASM-23's number is wrong for this zone:
Cloudflare's timeout measured **~125 s** (not 100 s); it ends a sync call that has not started
its response with **524**, and resets an SSE stream that is silent for that long (h2 RST, no
clean end).

## Can now be written

* `06` V-27: verified (SP-30) — path/query verbatim, SSE unbuffered through adc-edge,
  adc-internal and the Cloudflare tunnel; limits as above. GAP-30's ingress part and GAP-33's
  "Unknown: V-27" can be closed (GAP-30's proxy/agentgateway part stays with SP-23).
* `04` ASM-16: confirmed (with the raw-UTF-8 / 16 KiB-h2 notes). ASM-23: correct the value to
  "≈125 s measured on the dev zone (2026-12-12), `524` for a sync call; an SSE stream silent
  for that long is reset (HTTP/2 RST_STREAM), streams with events/comments more often than that
  are not cut". R-08 (MVP form): sync calls longer than ~2 min on the external host fail with
  524 — use `returnImmediately` + GetTask/push, or `sync-streaming`; the proxy's
  `inbound.proxy.streaming` should send an SSE keep-alive comment well below 125 s (e.g. ≤ 60 s)
  if idle streams must survive. R-22: path/SSE part retired (DNS part per SP-29).
* `07` IT-EDGE-06: unblocked — expected result: events through each side Gateway (and the
  HTTP/1.1 variant) arrive individually with the upstream spacing (no buffering), stream closes
  when upstream closes. IT-PROXY-18 (T3): the ingress part is unblocked from SP-30's side
  (still needs SP-23 for the proxy -> adc-ingress -> kagent leg).
* Proxy trusted headers (`04`, wherever the proxy derives the caller address): behind the tunnel
  use `CF-Connecting-IP` (or the last `X-Forwarded-For` hop); never `X-Real-IP`, `True-Client-IP`,
  `Forwarded`, `X-Forwarded-Host` or earlier XFF entries; the side Gateways add no forwarding
  headers, so the internal side has no trustworthy client-address header at all.

## Still open

* Whether the ~125 s is a plan default that can change (Cloudflare documents 100 s for
  non-Enterprise); one more measurement after any plan change. Not tested: very long streams
  with regular events (> 10 min), HTTP/3 clients, WebSockets.
* Whether the proxy should set/strip forwarding headers itself (design decision, not a spike fact).
* agentgateway's ~16 KiB HTTP/2 header limit: only matters if Endpoint URLs/headers can be that
  long; not configured or tuned here.

## Re-run

```
test/spikes/sp-30/run.sh            # setup, paths, headers, sse, timeout (90 s and 130 s, ~3 min), cleanup
SP30_TIMEOUTS=" " test/spikes/sp-30/run.sh   # without the long timeout cases
SP30_KEEP=1 test/spikes/sp-30/run.sh         # leave routes + tunnel rules in place; later: run.sh cleanup
```
