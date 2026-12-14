# SP-11 results: one trace id from the caller to the egress origin?

Bead adc-6qj.9 · `06` GAP-23 · `09` §B SP-11 (B-11) · `07` §6 row SP-11 · date 2026-12-14 (UTC) ·
cluster `agent-dev-console-dev` · re-run: `./run.sh` (cleanup: `./run.sh cleanup`)

**Result: FAIL for the egress hop, PASS up to the agent runtime.** One trace id runs from the
caller through side ingress → proxy → `adc-ingress` → kagent controller → agent runtime → model
call. The agent's **egress call** (its tool runs `curl` through the Substrate egress to
`adc-egress` → origin) starts a **new trace**: the tool process gets no trace context (no
`traceparent`, no env variable), so `adc-egress` opens a root span. When the request does carry a
`traceparent`, the Substrate egress and `adc-egress` keep its trace id (t3), so the break is only
at the tool process.

## Setup

Same as SP-31 / SP-23 (`../wave2/`): caller `spike-w2/w2-caller` (`a2a-caller`, sends a fresh
`traceparent`), `ep-bearer` on the internal side → proxy → `adc-ingress` → kagent Agent
`w2-stub` (this project's harness image `adc-harness`, so its `bash` tool has `curl`; model =
stub-llm; EgressPolicy `w2-egress` with origin `adc-egress`, `06` §4 shape). Egress route
`adc-system/w2-api-echo` on the shared `adc-egress`: `/c/w2-api/echo/…` → `echo-origin:80`, gateway
token header stripped (no `apiKeyAuthentication`: not what this spike looks at). The tool command
is the one the console's instructions produce: `curl -s -H "X-ADC-Gateway-Token:
kagent-credential-injected" http://adc-egress.adc-system.svc.cluster.local:8080/c/w2-api/echo/items/1`
(stub-llm `#script:sh`).

Trace sources: every agentgateway Gateway (`adc-internal`, `adc-edge`, `adc-ingress`,
`adc-egress`) has the tracing policy `adc-gateways-tracing` (OTLP to the dev collector,
`service.name agentgateway`); the proxy exports as `adc-inbound-proxy`; kagent controller as
`kagent-controller`; the agent runtime as `<agent>` (`w2-stub`). The collector's file exporter
is read with `../wave2/spans.py`. `echo-origin` and `stub-llm` record the `traceparent` they got.
The Substrate (ate-system: `atenet-router`, `atenet-egress` = agentgateway v1.7.0) exports
**no** spans to this collector.

## Facts (`out/run-output.txt`, span dumps `out/spans-*.txt`)

t1 — one A2A call whose agent makes one egress call (trace `ad7810f7…`):

| Hop | Span(s) in trace `ad7810f7…` | Parent |
|---|---|---|
| side Gateway `adc-internal` | server `POST /ep-bearer/*`, client → `adc-inbound:8080` | caller's span |
| proxy | server (`adc.endpoint ep-bearer`, `adc.runtime_agent w2-stub`), client → `adc-ingress` | side Gateway client span |
| `adc-ingress` | server `POST /ep-bearer/w2-stub/*` (`a2a.method SendMessage`), client → kagent `/agents/adc-runtime/w2-stub` | proxy client span |
| kagent controller | server `POST /agents/`, client `A2AService/SendMessage` | adc-ingress client span |
| agent runtime `w2-stub` | `A2AService/SendMessage` server, `a2a.request`, `invoke_workflow`, `invoke_agent`, 2 × `generate_content` + `anthropic.messages.create` + `HTTP POST`, `execute_tool bash`, TaskStore calls | the server span's parent is a span **not exported** (Substrate router hop); trace id unchanged |
| model call (stub-llm) | both model requests carry `traceparent 00-ad7810f7…-<span>-01` | runtime's `HTTP POST` |
| **egress call** (`adc-egress` → echo-origin) | **not in this trace** | — |

The egress call (`adc-egress` access log: `route=adc-system/w2-api-echo … src.addr=<atenet-egress
pod IP> … trace.id=2615b7f0…`): `adc-egress`'s server span is a **root span** (`parent=-`) of a new
trace `2615b7f0…`; echo-origin received `traceparent 00-2615b7f0…`. Nothing in that trace or access
line names the agent, the conversation or the inbound trace (the source address is the shared
Substrate egress Pod; the calling agent is not in any built-in field, SP-13 / `09` A-58).

t2 / t2b — what the tool process sees: the agent shell has the runtime's OTel exporter
configuration (`OTEL_EXPORTER_OTLP_*`, `OTEL_PROPAGATORS`, …) but **no** variable carrying the
current context (`traceparent`, `tracestate`, `baggage`, `otel_trace_id`: count 0). So `curl`,
`git` or any other tool cannot continue the trace unless told the context some other way.

t3 — the same call, with the caller's `traceparent` fixed to trace `5208d868…` and the agent's
`curl` sending `traceparent: 00-5208d868…-00000000000000a1-01`:

* `adc-egress`'s server span is in trace `5208d868…` with parent `b3ce63f0…` (not `…a1`): the
  Substrate egress continues the context and inserts its own (unexported) span;
* echo-origin received `traceparent 00-5208d868…-<adc-egress client span>-01`;
* the inbound part (side Gateway → … → runtime) is in the same trace (41 spans).

So: the HTTPS interception of the Substrate egress keeps W3C trace context (the `06` GAP-23
unknown); the context is lost **before** it, in the tool process.

## Side observations

* Traces have gaps where the Substrate is in the path (controller → runtime, runtime → TaskStore,
  egress): the parent spans exist but are not exported to the platform collector. Trace ids are
  unaffected.
* The proxy's client span has a malformed `url.full` (`http:/ep-bearer/w2-stub`: no host, no query)
  — SP-31 note 2, bead adc-vg1.7.
* `generate_content` / `execute_tool` spans carry `gen_ai.conversation.id` (= A2A `contextId`) and
  `user.id` (the trusted-proxy principal, SP-23 s6).
* Webhook → kagent (IT-TEL-06): not run (the dev deployment has no `webhook` Endpoint). The proxy
  and `adc-ingress` treat the `traceparent` of a webhook delivery like any other request (same
  handler and Gateway); the webhook-policy route (SP-35) was not traced here.

## Can now be written (owner decision needed for the egress hop)

* `06` GAP-23: resolved as a fact — trace context survives the Substrate egress when present;
  the agent's tool calls do not carry it, so an egress call is a separate trace. How correlation
  across the egress hop is achieved is an **owner decision** (spikes design no fallback).
* `07` IT-TEL-05: the inbound half (caller → side ingress → proxy → `adc-ingress` → kagent →
  runtime → model call: one trace id) can be written now; the egress half depends on that
  decision. IT-TEL-06: the inbound half can be written by analogy, the webhook route itself was not
  traced.
