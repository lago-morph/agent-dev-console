# SP-31 results: path remainder and query through side ingress and the Inbound Auth Proxy

Bead adc-6qj.23 · `06` V-24 · `09` §B SP-31 (B-02) · `07` §6 row SP-31 · date 2026-12-14 (UTC)
· cluster `agent-dev-console-dev` · re-run: `./run.sh` (cleanup: `./run.sh cleanup`)

**Result: PASS.** Every target reached `adc-ingress` (agentgateway) byte for byte on both sides,
over http and https; kagent received `POST /agents/adc-runtime/<a>` with no remainder and no
query (the `06` §6.3 rewrite). FR-187 / `00` §18.3 hold as designed.

## Setup

* The dev Inbound Auth Proxy deployment of bead adc-aek (`charts/adc-inbound-proxy/dev`, README
  there): side Gateways `adc-internal` / `adc-edge` → HTTPRoutes `adc-ep-<e>-<side>` → proxy
  `adc-inbound` (ports 8080 internal, 8081 external) → `adc-ingress` (Gateway of
  `<console-ns>` = `adc-system`). Endpoints `ep-open` (open) and `ep-bearer` (bearer-token), base
  path empty.
* Shared wave-2 setup `../wave2/` (`env.sh up`): client pod `spike-w2/w2-caller` (stub
  `a2a-caller`, sends the target byte for byte), Runtime Agent `w2-stub` (stub-llm model) behind
  the `06` §6.3 shape (`POST` match, `URLRewrite` + `:path` policy), and the two routes
  `ep-open|ep-bearer → w2-stub` added to the proxy's routing table (ConfigMap reload, no restart).
* Observers:
  * `agent-recorder` (variant R) behind route `recorder-stub-inbound`: **no rewrite, any
    method**, so it records the target agentgateway received and forwarded;
  * `adc-ingress` access log (`http.path` is the full raw target incl. query, SP-36);
  * spans in the dev OTel collector (`../wave2/spans.py`): agentgateway's client span to kagent
    (`http.path`) and kagent controller's server span (`url.path`).

## Versions

```
Inbound Auth Proxy   adc-inbound-proxy:dev built from main b42cbe8 (cmd/adc-inbound-proxy, pkg/inbound)
agentgateway         v1.8.1 (adc-internal, adc-edge, adc-ingress; sha256:d6298255…)
kagent               controller 1.1.0-beta1; w2-stub workload = adc-harness@sha256:7582838a…
```

## Facts (`out/run-output.txt`, `out/cases.txt`, `out/kagent-cases.jsonl`)

Path remainder and query, `POST` unless noted, same result on **both sides** (internal via
`adc-internal:80`, external via `adc-edge:80`); agent-recorder target = adc-ingress `http.path` =
sent target in every case:

| Case | Sent (after the host) | Recorder / adc-ingress |
|---|---|---|
| r1 | `/ep-open/recorder-stub/x/%2F?b=2&a=1` | identical |
| r2 | `/ep-bearer/recorder-stub/a%2Fb/%7Euser/x;y?q=a%20b&q=c&empty=&Z=1` (with the token) | identical |
| r3 | `/ep-open/recorder-stub/deep/path/` (trailing slash) | identical |
| r4 | `GET /ep-open/recorder-stub/.well-known/agent-card.json?v=1` | identical (see note 1) |
| r5 | `/ep-open/recorder-stub/tasks/42?x=1&y=2` | identical |
| r6 | `/ep-open/recorder-stub` (bare) | identical |
| r7 | `/ep-open/recorder-stub?` (empty query) | identical, `?` kept |
| r8 | `/ep-open/recorder-stub/a/../b/./c//d?%41=%zz&a+b` (dot segments, `//`, invalid escape) | identical: no normalisation |
| r9 | `/ep-open/recorder-stub/%E2%82%AC/%c3%a9?k=%e2%82%ac` (mixed-case escapes) | identical: case kept |
| r1-https | r1 over the side Gateways' `https` listeners (443) | identical |

kagent hop (Runtime Agent `w2-stub`, real kagent, internal side, `ep-open`):

| Sent | Answer | agentgateway → kagent (`http.path`) | kagent controller server span (`url.path`) |
|---|---|---|---|
| `/ep-open/w2-stub/tasks/42?x=1&y=2` | 200, task COMPLETED | `/agents/adc-runtime/w2-stub` | `/agents/adc-runtime/w2-stub` (no `url.query`) |
| `/ep-open/w2-stub/a%2Fb/x;y?q=a%20b&q=c` | 200, COMPLETED | same | same |
| `/ep-open/w2-stub/` | 200, COMPLETED | same | same |
| `/ep-open/w2-stub` | 200, COMPLETED | same | same |
| `GET /ep-open/w2-stub/.well-known/agent-card.json` | **404** (route matches `POST` only, `06` §6.3) | — | — |

Notes:

1. r4: the `GET` reached agent-recorder unchanged, but agentgateway's `a2a` backend answered
   **503** (`agent card missing URL (no 'url' or 'supportedInterfaces' field)`, `reason=Internal`):
   it parses any `.well-known/agent-card.json` answer as an agent card. Irrelevant to the product
   (cards are not routed, A-39; kagent routes are `POST` only) but explains a 503 in variant R.
2. The proxy's own telemetry: the server span has `url.path` without `url.query`; the client
   span to `adc-ingress` has a malformed `url.full` (`http:/ep-open/w2-stub/tasks/42`: no host,
   no query). The bytes on the wire are right (above); only the span attribute is wrong. Bead
   adc-vg1.7 (C7).
3. `adc-ingress`'s access log `http.path` (agentgateway v1.8.1) is the raw target including the
   query; agentgateway's server span splits it into `url.path` and `url.query`.

## Can now be written

* `06` V-24: verified (both halves). `09` §B SP-31: done.
* `07` IT-PROXY-17 (T3 kagent hop), IT-PROXY-46 (T3 proxy leg), IT-EDGE-01 (kagent part),
  IT-IGW-01 note "what real kagent does": expected results above. AC-ENDPOINT-15, -31 (kagent
  receipt) no longer wait for this spike.
* `07` fixtures row: the `send` exchange can now be captured through the proxy and agentgateway
  (`out/kagent-cases.jsonl` is one, recorded on the client side).
