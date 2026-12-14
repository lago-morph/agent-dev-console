# adc-knf: G2 — wave-2 spike results and replan (2026-12-14)

The wave-2 spikes ran on `agent-dev-console-dev` against the first runnable Inbound Auth Proxy
(adc-aek). Facts: `test/spikes/sp-{07/proxy,11,21,23,31}/RESULTS.md` (PR #121; SP-21 from
2026-12-12). The docs PR of this bead enters them in `04` §10.3, `06`, `07`, `08`, `09` and `10`.
The owner was away; the items below are provisional and cheap to reverse unless marked.

## A. Results

| Spike | Result | Effect on the plan |
|---|---|---|
| SP-31 path + query (adc-6qj.23) | PASS: byte for byte to `adc-ingress` on both sides (http, https; `%2F`, `;`, dot segments, `//`, odd escapes); kagent gets `POST /agents/<ns>/<a>` | none — FR-187 as designed; S3 rows written (IT-PROXY-17, -46, IT-EDGE-01) |
| SP-23 SSE + identity (adc-6qj.18) | PASS: unbuffered on both sides and both types; exactly one proxy JWT upstream; kagent principal and tasks per Endpoint | none — S3 sync-streaming check written (IT-PROXY-18) |
| SP-07 proxy part (adc-6qj.29) | PASS: changed token used within ~0.5 s, old one 401 at once, no restart; deleted Secret → 503 | none — `Tc_rotate` (proxy) 5 s; IT-PROXY-41 (without the stale overlap variant), IT-CTRL-17 written |
| SP-21 harness image (adc-6qj.17) | PASS for kagent 1.1.0-beta1; only `/data/workspace` survives a turn; no git identity | already handled by adc-w0t C-6 (`cloneRoot`) and E; now registered as `09` A-73, A-74 |
| SP-11 one trace id (adc-6qj.9) | **FAIL at the egress hop**: one trace id from the caller to the runtime and its model call; an egress call made by the agent's tool is a new trace (the tool process gets no trace context); the Substrate egress keeps a `traceparent` it receives | S4's exit criterion and AC-OBS-01 cannot hold as written → decision 1 |

Side finding: the proxy's span attributes `url.full` / `url.query` are wrong (bead adc-vg1.7, C7,
P3; the bytes on the wire are right).

## B. Decisions

1. **ANSWERED by the owner 2026-12-14 (`00` §24.1; `09` A-72 withdrawn): not a console
   question.** The console is a static configuration console; how runtime traces are handled
   is kagent/runtime configuration. The console's tests cover only the telemetry the console
   and its own components (console, Inbound Auth Proxy) emit, plus what the runtime emits by
   default; no trace across the egress hop is required. AC-OBS-01's egress clauses and
   IT-TEL-05's egress half are removed (not on hold); the S4 exit criterion is updated on
   adc-bvw. Original entry, for the record — egress trace correlation (S4, AC-OBS-01, IT-TEL-05):
   - Question: SP-11 shows an agent's egress call is its own trace. How, if at all, is it tied to
     the inbound call?
   - Options: (a) accept separate traces, correlated by time and Connection (route / `url.path`);
     (b) add per-agent attribution on `adc-egress` (A-58); (c) give the tool process the current
     context (harness change + an instruction line telling the agent to send `traceparent`;
     untested whether kagent exposes the context to tools); (d) ask kagent upstream.
   - Chosen provisionally: **(a)**. S4 proves one trace id from the side ingress through proxy,
     `adc-ingress`, kagent and the runtime to the model call, and finds the egress call as its
     own trace by its Connection route in the same time window. AC-OBS-01's egress clauses and
     the egress half of IT-TEL-05 are "on hold" (not removed).
   - Why: it is the no-code option; S4 can proceed; (b)–(d) only add to it.
   - If the owner picks otherwise: (b) is C14 generator work plus a CEL attribute; (c) is a C8
     image/harness change, a `06` §5.2 text line and a spike first; (d) waits on upstream.
   - Cost of rework: none for (a) itself; the S4 smoke gains one assertion later.
   - Marked OWNER because it changes the S4 exit criterion and NFR-020's "one trace".

2. **ACCEPTED: IT-PROXY-41 runs without its "(a) with overlap 60 s" variant.** Rotation overlap
   was withdrawn (A-15); the proxy has none (SP-07 proxy part). Only variant (b) is written.

3. **ACCEPTED: IT-TEL-06 written by analogy.** The webhook route itself was not traced (the dev
   deployment has no webhook Endpoint); the expected result follows SP-11 (proxy and
   `adc-ingress` continue `traceparent`) and SP-05 H4. The first S3/S4 run confirms it.

4. **ACCEPTED: agent git identity (`09` A-73) stays without a default** (as adc-w0t E): S2 pushes
   `HEAD` without a new commit. `cloneRoot` (`09` A-74) keeps the adc-w0t C-6 default
   `/data/workspace/repos`. *Both superseded 2026-12-14 by the owner: A-73 answered (Review C
   item 5, bead adc-6yi.9); A-74 withdrawn, default `/data/adc/repos` (`00` §24.2).*

## C. Replan

| Epic | Change |
|---|---|
| S3 adc-80w | Nothing left blocked by spikes; G2 no longer gates it once this bead closes. Notes added as a bead comment: the Endpoint-token rotation check can be in the smoke set (no restart, ~0.5 s); the streaming check holds on both sides. |
| S4 adc-bvw | Exit criterion read per decision 1 (bead comment). Attribute names: proxy spans carry `adc.endpoint`, `adc.runtime_agent`; runtime spans carry `user.id` = the trusted-proxy principal and `gen_ai.conversation.id`. Substrate hops leave parent gaps (`09` A-65). |
| C7 adc-vg1 | New bug bead adc-vg1.7 (span attributes). Otherwise the built proxy matched every spike expectation. |
| C15 adc-bbt | No change: SP-31 confirms the `06` §6.3 rewrite shape (`POST` match, `ReplaceFullPath`, `:path` policy) against real kagent. |
| ACC adc-cqp | AC-OBS-01 is pending owner decision A-72 (`08` count 5 → 6). *2026-12-14: no longer pending (`00` §24.1; count 6 → 5).* |

No epic became unnecessary and no new epic is needed. The dev cluster `agent-dev-console-dev`
has no remaining spike users after this gate (adc-w0t D-6: retire it once adc-6qj.1 is settled).

## D. Needs owner

- `09` A-72 (decision 1), A-73, A-74. *All answered 2026-12-14: A-72 and A-74 withdrawn
  (`00` §24), A-73 answered (bead adc-6yi.9).*
