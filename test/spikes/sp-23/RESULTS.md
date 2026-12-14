# SP-23 results: inbound A2A SSE through side ingress → proxy → adc-ingress → kagent; identity header

Bead adc-6qj.18 · `06` V-19, GAP-30 · `09` §B SP-23 (B-03) · `07` §6 row SP-23 · date 2026-12-14
(UTC) · cluster `agent-dev-console-dev` · re-run: `./run.sh` (cleanup: `./run.sh cleanup`)

**Result: PASS.** `SendStreamingMessage` streams end to end on both sides and both Endpoint types
without buffering: events arrive at the caller with the producer's spacing (1 s model deltas →
~1 s gaps; 300 ms recorder events → 300 ms gaps). The upstream sees exactly one
`Authorization: Bearer <JWT>` minted by the proxy (`iss: adc-inbound-proxy`,
`sub: endpoint:<e>`); kagent records the expected trusted-proxy principal and scopes tasks to it.

## Setup

Same as SP-31 (`../wave2/`, dev proxy deployment of bead adc-aek): caller `spike-w2/w2-caller`
(`a2a-caller`, prints `t_ms` per SSE event since the request was written), Runtime Agent
`w2-stub` (kagent 1.1.0-beta1, stub-llm with `stream: true`; `#script:stream <n> <ms>` = n model
deltas `<ms>` apart, which kagent turns into one SSE event each, SP-32 C4), `agent-recorder`
behind `adc-ingress` (variant R, streams `#script:stream <n> <ms>` itself), `gw-smoke` (real
model `claude-haiku-5-5`). Versions as in SP-31.

## Facts (`out/run-output.txt`; raw JSON lines per case in `out/<case>.jsonl`)

Streaming (`t_ms` of each SSE event; every response `200`, `Content-Type: text/event-stream`,
`Transfer-Encoding: chunked`, no `Content-Length`):

| Case | Path | Event `t_ms` | Gaps of the model deltas |
|---|---|---|---|
| s1 | internal side, `ep-bearer` → kagent `w2-stub`, 5 deltas × 1000 ms | 653 749 775 854 1850 2805 3776 4859 5340 5747 | 996 955 971 1083 |
| s2 | external side (`adc-edge`), `ep-bearer` | 701 757 779 816 1813 2817 3816 4830 4888 5388 | 997 1004 999 1014 |
| s3 | internal, `ep-open` | 1184 … 5861 6133 | 998 992 1010 1139 |
| s3 | external, `ep-open` | 1207 … 6032 6534 | 1099 974 998 1202 |
| s4 | proxy directly (no side Gateway) | 1038 … 5345 5707 | 971 997 1014 986 |
| s5 | internal, `ep-bearer` → agent-recorder, 8 × 300 ms | 46 345 645 … 3049 (11 events) | 299–301 every event |
| s5 | external, same | 4 304 604 … 3007 | 300–301 every event |
| s8 | external, `ep-bearer` → `gw-smoke` (real Anthropic model, streaming) | 667 722 746 1634 1661 1878 | — (2 deltas) |

kagent's event sequence is unchanged by the path: `task`, `task`, `statusUpdate`, one
`artifactUpdate` per delta, final `task` (same as SP-32's direct calls). The first event comes
0.65–1.2 s after the request (kagent's accept time, SP-32 Q1: 0.7–1.4 s direct).

Identity (agent-recorder records every header as received):

| Case | `Authorization` headers upstream | JWT |
|---|---|---|
| s5 `ep-bearer` (caller also sent `X-User-Id: mallory`, `X-Forwarded-User: mallory`) | exactly 1 | header `{"alg":"HS256","typ":"JWT"}`, claims `iss: adc-inbound-proxy`, `sub: endpoint:ep-bearer`, `exp − iat = 300`; `X-User-Id` / `X-Forwarded-User` **not** forwarded |
| s5 `ep-open` (caller sent `Authorization: Bearer client-supplied`) | exactly 1 | the proxy's JWT `sub: endpoint:ep-open`; the client's value is gone |
| `Accept` | `text/event-stream` passed through | |

kagent side:

* s6: every runtime span of s1's trace (`a2a.request`, `invoke_workflow`, `invoke_agent`,
  `generate_content`, …) carries `user.id =
  dHJ1c3RlZC1wcm94eTphZGMtaW5ib3VuZC1wcm94eQ.ZW5kcG9pbnQ6ZXAtYmVhcmVy` =
  `b64url("trusted-proxy:adc-inbound-proxy") + "." + b64url("endpoint:ep-bearer")` (SP-05 format).
* s7: `GetTask` of s1's task through `ep-bearer` → `TASK_STATE_COMPLETED`; through `ep-open`
  (other principal) → JSON-RPC `-32001 task not found`. Tasks are private per Endpoint, through
  the whole path.

## Not covered

* Idle-stream timeout of the proxy (`inbound.proxy.streaming.idleTimeout`), stream close on
  upstream close with a client still reading, and added p95 latency: IT-PROXY-18 T1 part, not this
  spike. Cloudflare tunnel: SP-30 (not touched here).

## Can now be written

* `06` V-19 verified; GAP-30 resolved (SP-30 side + this).
* `07` IT-PROXY-18 (T3): events relayed in order, unbuffered, on both sides and both types
  (gaps of the producer kept within normal jitter); identity part: one `Authorization: Bearer`
  JWT `sub: endpoint:<e>`, client identity headers stripped; kagent principal as SP-05.
* `07` fixtures: `kagent-1.1.0-beta1-stream.jsonl` can be recorded through the proxy and
  agentgateway (`out/s1-int-bearer.jsonl` is such a capture, client side).
