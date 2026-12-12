# SP-35 results: agentgateway wraps any webhook body into an A2A 1.0 `SendMessage` (V-32, GAP-38)

Date: 2026-12-12. Bead adc-6qj.26. Cluster `agent-dev-console-dev` (kind).

Versions (`kubectl get deploy -o jsonpath=…image`):
`cr.agentgateway.dev/controller:v1.8.1` (agentgateway v1.8.1, Gateway API v1.7.0 standard),
`ghcr.io/kagent-dev/kagent/controller:1.1.0-beta1`. Backend: `agent-recorder` (adc-stubs, :8083,
install variant R); senders `hook-sender` (Standard Webhooks signed) and `curl` in `a2a-caller`.

## Setup (all in this directory; `./run.sh` re-creates, runs and deletes everything)

| File | What |
|---|---|
| `00-gateway.yaml` | ns `spike-sp35`; `AgentgatewayParameters sp35-clusterip`; `Gateway sp35-ingress` (ClusterIP :8080, = `adc-ingress`); `AgentgatewayBackend sp35-recorder-a2a` (`spec.a2a` → agent-recorder:8083, = `adc-kagent-a2a`) |
| `10-route.yaml` | `HTTPRoute sp35-agent-inbound` exactly as 06 §6.3: rule `ep-ep-hook` (webhook, no method match) and `ep-ep-bearer` (`POST`), both `URLRewrite ReplaceFullPath /agents/adc-runtime/sp35-agent` |
| `11-policies-doc-shape.yaml` | `<a>-inbound-rewrite` (both rules) + `<a>-ep-<e>-webhook` **verbatim from 06 §6.3/§6.4** |
| `12-policies-merged.yaml` | doc expressions, but `:path` moved into the webhook policy; rewrite policy only on the bearer rule |
| `13-policies-guarded.yaml` | the shape that works for all cases (see "Can now be written") |
| `20-probes.yaml` | probe rules: backend returns a JSON-RPC error; backend DNS failure; `buffer.request.maxBytes` |
| `30-kagent.yaml` | real kagent: `Agent sp35-agent` + `ModelConfig sp35-stub-llm` (stub-llm, no LLM cost) in `adc-runtime`; backend `kagent-controller.kagent.svc:8083`; guarded webhook policy |
| `cases.py` | case driver (stdlib; `kubectl exec`) |
| `run-output-2026-12-12.txt` | full output of the final run: **30 PASS, 0 FAIL, 18 OBSERVED** |

## Questions → observed facts → evidence

### Q1. Can the policy wrap any body as the text of a new A2A 1.0 `SendMessage`? — **Yes**

* JSON webhook, signed by hook-sender, `POST /ep-hook/sp35-agent/tasks/42?x=1&y=2` → backend received
  `POST /agents/adc-runtime/sp35-agent` with `A2A-Version: 1.0`, `Content-Type: application/json`,
  `Content-Length` recomputed, and the body (from case M1):
  ```json
  {"jsonrpc":"2.0","id":"52a803fa-…","method":"SendMessage","params":{"configuration":{"returnImmediately":true},
   "message":{"messageId":"e69553d3-…","role":"ROLE_USER","parts":[{"text":"PR event\n\nX-GitHub-Event: pull_request\nX-GitHub-Delivery: sp35-m1\n\n{\"action\":\"opened\",\"marker\":\"sp35-m1\"}"}]}}}
  ```
  `uuid()` produces a string `id` and `messageId` (UUIDv4). `toJson` escapes the text correctly.
* Non-JSON text with `"`, `\`, newlines, tabs, `"}]}`, `'`, `${x}`, `äöü 日本`, U+2028 → the text
  is byte-identical to the original (M2). The CEL-literal preamble `"PR \"event\" \\ 'x'\nline2"`
  renders as `PR "event" \ 'x'` + newline + `line2` (M1). This is the IT-IPG-04 escaping.
* A2A JSON-RPC bodies (A-41): hook-sender `a2a-sync`, `a2a-stream`, `a2a-gettask`, `a2a-cancel` →
  each one is wrapped. The outer method is `SendMessage` and the inner JSON is kept verbatim as text. 202 each time (M4).
* Empty body → wrapped with an empty trailing text, 202 (M5). A missing included header →
  `default(...,"")` gives an empty value (M2).
* Non-UTF-8 (`\xff\xfe\x00\x80\xc3(`) → 202. `string(request.body)` decodes **lossily**:
  each invalid sequence becomes U+FFFD and NUL is kept as `\u0000` (same as Python
  `decode('utf-8','replace')`) (M3). kagent accepts it (K3). The original bytes cannot be recovered.
* **Real kagent** (K1–K3): the wrapped message is accepted. `GetTask` on kagent returns a task whose
  id equals the `taskId` in the 202. Its `history[0]` (ROLE_USER) text equals the wrapped text,
  and the state reaches `TASK_STATE_COMPLETED`. kagent's `SendMessage` (returnImmediately) answer
  was `result.task` with `TASK_STATE_SUBMITTED`. Latency was 2–3.7 s on a warm runtime; that
  latency belongs to SP-32/V-25.

### Q2. The doc shape (06 §6.3 + §6.4 as written) does **not** work: four defects

1. **Two policies' `traffic.transformation` on the same rule do not merge.** The CRD documents a
   "field-level, not deep" merge, and exactly one transformation applies: the one from the
   **older** policy (equal timestamps: name order).
   * conflict-a (rewrite created first): the body is **not wrapped**. agent-recorder answered `200 {"ok":true,…}`.
   * conflict-b (webhook first): the body is wrapped, but the `:path` set of the rewrite policy is
     lost, so the **query is forwarded** (`/agents/adc-runtime/sp35-agent?x=1&y=2`).
   * Other fields (`directResponse`, `buffer`) in a second policy do merge.
2. **The response transformation also runs on the `directResponse`.** With the doc's
   `json(response.body).result.task.id`, every non-POST answers **`503 internal error`**
   instead of 405 (M7). Gateway log: `transformation body expression failed: execution: No such key: result`.
   The `directResponse` itself *is* evaluated before the request transformation: the backend is never reached (G1).
3. **`directResponse.headers[].value` are CEL expressions** (filters.rs `DirectResponse.apply`).
   `value: POST` is an unknown identifier and the header is **silently dropped**. It must be written as
   `"'POST'"` / `"'application/json'"`.
4. **A repeated included header** (`X-GitHub-Event` twice) makes `request.headers[name]` a list,
   so `string + list` fails → **503** (M8). `request.headers.join()[name]` gives `a,b` (G2).

### Q3. How is non-POST answered? — **405 is possible**

With the guarded shape (13), `GET/PUT/DELETE/PATCH/OPTIONS/HEAD` → `405`, `allow: POST`,
`content-type: application/json`, body `{"error":"methodNotAllowed"}` (empty for HEAD), and the backend
is not reached (G1). On a POST-only (bearer) rule, GET → `404` (route not found) (G5).

### Q4. What is returned to the sender?

* Success: `202 {"taskId":"<kagent task id>"}`. The JSON path `result.task.id` is confirmed for real
  kagent and for agent-recorder (K1, M1). The upstream response headers stay (kagent: `Content-Type:
  application/json`, `Cache-Control: private, no-store`), and Content-Length is recomputed.
* Backend JSON-RPC error (`-32601`):
  * doc expression → `503 text/plain "internal error"`, so the error is lost.
  * guarded expression → the backend's answer passes through unchanged (`200` + JSON-RPC error body) (P-ep-err-g).
* Backend unreachable:
  * doc expression → `503 "internal error"`.
  * guarded → agentgateway's own `503 "dns resolution failed"`.
* kagent without the identity JWT → `401 Unauthorized` passed through (K4).

### Q5. Bodies above 2 MiB (V-32 / `00` §19.6)

* No buffer policy: when the transformation reads `request.body`, the body is buffered up to the
  default limit. Above it, `request.body` is missing, the CEL fails and the answer is
  **`503 internal error`**, not 413. The effective limit is just under 2 MiB:
  2 096 695 B → 202, 2 096 696 B → 503 (M6). This is independent of header size; a2a-backend
  parsing is involved. The log also shows `failed to read a2a request: body exceeded buffer limit`.
* `traffic.buffer.request.maxBytes: 16Mi` on the webhook policy: 2 MiB, 3 MiB and 10 MiB → 202, and
  the full wrapped body arrives (body_len 10 486 096) (G3). 17 MiB → **`413 request body too large`**
  (default `failureMode: FailClosed`).
* So agentgateway does not stream a wrapped webhook. There is always a buffering limit, and the
  console has to choose it.

## Conclusion

**V-32 holds with a corrected policy shape. R-24 does not materialise: the wrap can run in
agentgateway (I-06-26 → agentgateway).** The 06 §6.4 YAML as written fails in four ways (Q2). The
working shape (`13-policies-guarded.yaml`, also used against real kagent in `30-kagent.yaml`) is:

```yaml
# <a>-ep-<e>-webhook: the ONLY policy with a transformation on rule ep-<e> (webhook rules are NOT in <a>-inbound-rewrite's targetRefs)
traffic:
  buffer: {request: {maxBytes: <chosen limit>}}
  directResponse:
    conditional:
    - condition: "request.method != 'POST'"
      policy: {status: 405, headers: [{name: Allow, value: "'POST'"}, {name: Content-Type, value: "'application/json'"}], body: '{"error":"methodNotAllowed"}'}
  transformation:
    conditional:
    - condition: "request.method == 'POST'"          # keeps the response transformation off the 405
      policy:
        request:
          set: [{name: ":path", value: "'/agents/<runtime-ns>/<a>'"}, {name: Content-Type, value: "'application/json'"}, {name: A2A-Version, value: "'1.0'"}]
          body: toJson({... "text": <preamble literal> + "\n\n" + "<H>: " + default(request.headers.join()["<h>"], "") + ... + "\n\n" + string(request.body) ...})
        response:
          set: [{name: ":status", value: "coalesce(json(response.body).result.task.id, '') != '' ? 202 : response.code"}]
          body: "coalesce(json(response.body).result.task.id, '') != '' ? toJson({'taskId': json(response.body).result.task.id}) : string(response.body)"
```

## Can now be written

* **06 I-06-26 / 04 D-Q-30:** the conversion runs in agentgateway (`<a>-ep-<e>-webhook`). Close GAP-38 / R-24.
* **06 §6.3/§6.4 YAML:** apply the four corrections:
  * `<a>-inbound-rewrite` targets only open/bearer rules, and the webhook policy carries `:path`;
  * the transformation sits under `conditional` with `request.method == 'POST'`;
  * `directResponse` header values are CEL literals;
  * included headers use `request.headers.join()`.
  * Also note that transformations of several policies on one rule do not merge (the oldest wins); this is a generator invariant (one transformation per rule).
* **06 I-06-29:** 405 with `Allow: POST` is produced by agentgateway (verified).
* **07 I-59 (202 body, task-id source):** `202 {"taskId": <result.task.id of kagent's SendMessage answer>}`, which is kagent's task id. On a non-task answer, the guarded expression passes kagent's/agentgateway's status and body through.
* **07 I-62 (non-UTF-8):** these bodies are wrapped lossily (U+FFFD per invalid sequence) and accepted by kagent. If lossless delivery is wanted, it needs a design choice (e.g. `base64.encode(request.body)` when not UTF-8). Owner decision.
* **06 V-32 buffering / 00 §19.6:** a webhook body is fully buffered. Without `buffer.request.maxBytes` the effective limit is ~2 MiB and the sender gets **503**; with it, the limit is the chosen value and the sender gets **413** above it.
* **07 rows unblocked (the agentgateway part; V-25 parts stay with SP-32):**
  * IT-IPG-02 (golden = the shape above), IT-IPG-03 (webhook rule: one policy with the transformation, rewrite policy without webhook rules), IT-IPG-04 (CEL literals: preamble and header names; header values come from `request.headers.join()`, so they are never in the expression), IT-IPG-08;
  * IT-IGW-03…06/08/09 and the agentgateway half of IT-IGW-10 (405 after the proxy);
  * IT-RAG-48, IT-RA-30 (webhook part: the rewrite policy's `targetRefs` exclude webhook rules); IT-FI-32 stays withdrawn (policies were Accepted/Attached).
  * Fixture `kagent-<v>-webhook-converted.jsonl` can be recorded (K1 shape).
* **08 AC-ENDPOINT-10, -36, -37:** 405 / 202 `{"taskId"}` / wrapping of A2A bodies are verified mechanics.

## Still open

* **Owner decision:**
  * the webhook body limit (`buffer.request.maxBytes`; no `00` §19.6 limit exists, but agentgateway needs one);
  * whether `413`/`503` for oversized bodies is acceptable;
  * lossy vs base64 for non-UTF-8 bodies;
  * whether a JSON-RPC error from kagent should reach the webhook sender as `200` + error body (guarded shape) or be mapped to another status.
* **SP-32 / V-25:** kagent answered the `returnImmediately` `SendMessage` with `TASK_STATE_SUBMITTED`, but only after 2–3.7 s.
* The ~456-byte gap below 2 MiB (2 096 695 B) of the default limit is not explained (agentgateway internals). It does not matter once `maxBytes` is set.
* Signature headers (`webhook-*`) were forwarded by agentgateway. Stripping them is the proxy's job (06 §6.4 step 5) and was not tested here.
