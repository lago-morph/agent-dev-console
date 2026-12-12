# SP-32 results: kagent SendMessage returnImmediately / plain / streaming

Bead adc-6qj.24 · `06` V-25, GAP-35 · `09` B-01, R-19 · `07` §6 row SP-32 · date 2026-12-12 (UTC)

## Setup

* Cluster `agent-dev-console-dev` (context `kind-agent-dev-console-dev`), 14 CPUs shared with
  other spikes running at the same time (load average 9–31 during the runs; numbers below say
  which).
* kagent called **directly** (not through agentgateway): `http://kagent-controller.kagent.svc:8083/agents/adc-runtime/<agent>`,
  `A2A-Version: 1.0`, `Authorization: Bearer <JWT sub=endpoint:sp32>` (trusted-proxy, unverified
  signature), from pod `spike-sp32/sp32-caller` (stub images `a2a-caller`, `hook-sender`).
  `a2a-caller` times each response / SSE event from the moment the request was sent (`t_ms`).
* Agents in `adc-runtime` (shared WorkerPool `kagent-default`, Harness `adc-kagent`, untouched):
  `sp32-stub` (ModelConfig `sp32-stub-llm`: Anthropic provider, `baseUrl` stub-llm, `stream: true`)
  and `sp32-real` (ModelConfig `sp32-anthropic`: `claude-haiku-5-5`, `maxTokens: 24`, key via
  ExternalSecret from Vault `adc/platform/anthropic`). Manifests: `manifests/`.
* `run.sh` applies everything, runs C1–C10 and prints PASS / FAIL / OBSERVED; `run.sh down`
  deletes it. Raw JSON lines of every call: `out/<case>.jsonl` (auth headers hashed); output of
  the recorded run (load average 9): `run-output.txt`.

## Versions

```
$ kubectl -n kagent get deploy -o jsonpath='{..image}'
kagent-controller  ghcr.io/kagent-dev/kagent/controller:1.1.0-beta1
kagent-default     ghcr.io/kagent-dev/substrate/ateworker-gvisor:v1.1.0-rc.1
agent runtime      ghcr.io/kagent-dev/kagent/golang-adk@sha256:58a4d150…  (Agent .status.workloadImage)
ate-system         ateapi / atecontroller / ate-idp-server v1.1.0-rc.1; atenet-router/egress agentgateway v1.7.0
stub images        adc-stub-a2a-caller:dev, adc-stub-hook-sender:dev, adc-stub-stub-llm:dev
```

## Questions → facts

### Q1 Does kagent return immediately for `SendMessage` + `configuration.returnImmediately: true`? — **Yes, after the runtime accepts (≈1 s), not before**

* Answer: HTTP 200, JSON-RPC `result.task` with `status.state: TASK_STATE_SUBMITTED`, `id`,
  `contextId`, `history` (the user message only); no artifacts. Returned while the model call
  (stub `#script:delay 6`) was still running; `GetTask` later shows `WORKING` then `COMPLETED`.
  ```
  C2  PASS returnImmediately (stub delay 6 s): HTTP 200 after 1001.7 ms, result.task TASK_STATE_SUBMITTED
  C2b PASS GetTask polling (0.5 s) sees TASK_STATE_COMPLETED after ~8416 ms, text 'delayed 6s'
  {"jsonrpc":"2.0","id":"…","result":{"task":{"id":"01a2687f-db79-…","contextId":"01a2687f-d8d8-…",
   "history":[{"messageId":"…","role":"ROLE_USER","parts":[{"text":"#script:delay 6"}],…}],
   "status":{"state":"TASK_STATE_SUBMITTED"}}}}
  ```
* **Latency is the time the runtime needs to accept**, not zero. The task id is a UUIDv7 minted
  *after* kagent reserved the dispatch (`kagent.dev/a2a/timeline-position` of the message): the
  controller dispatches to the gVisor actor (start or resume) and the runtime creates the task;
  only then does the controller answer. Matches the source: `a2agateway/interactions.go`
  `sendMessage` short-cuts `returnImmediately` only for an already-accepted message; a new
  message is forwarded to the runtime with the config, and the runtime answers early.
  ```
  C3  (load 9)     6 new contexts: 1035 1555 952 1068 720 1046 ms, all SUBMITTED
  C3a split (ms):  session->dispatch 47–82, dispatch->taskId 415–717
  C3c existing context (actor resumed per turn): 1066 1115 1685 ms
  earlier runs (load 25–31): 1860 2257 2565 2743 2237 2194 / 2822 2368 2940 2436 1932 2585 ms
                   (dispatch->taskId 1082–1534 ms)
  C9b real model (claude-haiku-5-5): SUBMITTED after 2222 ms, COMPLETED via GetTask after ~5.2 s
  ```
  So on a lightly loaded node 6/6 answers were < 2 s (median ≈ 1.04 s); under heavy host load
  most were 2–3 s. n is small; this is not a p95 measurement.
* Same `messageId` sent again (kagent's accepted-message path): returns **the same task** —
  with `returnImmediately` in ~15 ms (current state, `WORKING`), without it after waiting for
  completion (`COMPLETED`). No error, no second model call (C6).
* A send on a context whose turn is still running: HTTP 200, JSON-RPC error `-32004 resource
  conflict`, `reason KAGENT_TURN_ACTIVE`, in ~5 ms — for both plain and `returnImmediately` (C6b).
  (Sends without `contextId` always get a new context, so this does not hit independent calls.)

### Q2 Does plain `SendMessage` return the final result? — **Yes**

* Blocks until the task is terminal; HTTP 200, `result.task` `TASK_STATE_COMPLETED`, the answer in
  `artifacts[].parts[].text` (`status.message` absent on success).
  ```
  C1  PASS plain SendMessage (stub delay 6 s): HTTP 200 after 7789 ms, TASK_STATE_COMPLETED, 'delayed 6s'
  C3b instant stub answer: 1057 ms (kagent per-call overhead at load 9; 2.3 s at load 26)
  C9a real model: 2554 ms, COMPLETED, 'Blue.'
  ```
* Model failure (stub `#script:fail` = HTTP 500 from the LLM): HTTP 200, **no JSON-RPC error**,
  `result.task` `TASK_STATE_FAILED` with the error text in `status.message` (C10). With
  `returnImmediately`: `SUBMITTED`, then `GetTask` → `FAILED`. Streaming: last event task `FAILED`.

### Q3 Does `SendStreamingMessage` stream? — **Yes, unbuffered, one event per model delta**

* Response headers: `Content-Type: text/event-stream`, `Cache-Control: no-cache`,
  `X-Accel-Buffering: no`, `Transfer-Encoding: chunked`.
* Event sequence (stub `#script:stream 5 1000`, C4; `t_ms` since request sent):
  ```
  822  task SUBMITTED        929  task SUBMITTED       955  statusUpdate WORKING (no final flag)
  994  artifactUpdate "tok0 "                 2025 artifactUpdate append "tok1 "
  2991 artifactUpdate append "tok2 "          4022 artifactUpdate append "tok3 "
  5225 artifactUpdate append "tok4"           5424 artifactUpdate lastChunk "tok0 tok1 tok2 tok3 tok4"
  5617 task COMPLETED (stream ends)
  ```
  Gaps between delta events 1031 / 965 / 1030 / 1203 ms for deltas the model sent 1000 ms apart:
  each delta reaches the client as it is produced. First event (the accepted task) after
  0.8–1.4 s — the same accept time as Q1. The stream ends with a `task` object, not a
  `statusUpdate` with `final: true`.
* Real model (C9c, 3 deltas): SSE events at 1177 1367 1464 1856 1884 1916 1972 2246 ms, deltas
  "One, two, three, four," / " five, six, seven, e" / "ight.", last event task `COMPLETED`.
* `SendStreamingMessage` + `returnImmediately: true`: the flag is ignored; full stream (C5).

### Q4 What does a webhook sender receive? — **kagent never answers 202; whatever it gets is kagent's JSON-RPC answer unless agentgateway converts it (SP-35)**

Deliveries from `hook-sender` (Standard Webhooks signed; trusted-proxy JWT added as the proxy
would) sent straight to the kagent agent URL (C8):

| Delivery | Sender receives |
| --- | --- |
| plain JSON event body (not A2A) | HTTP 200, JSON-RPC error `-32600 invalid request` (`INVALID_REQUEST`) |
| form-encoded / non-JSON body | HTTP 200, JSON-RPC error `-32700 parse error`, `id: null` |
| no `Authorization` | HTTP 401, `Unauthorized` (text) |
| `GET` on the agent URL | HTTP 405, `Method Not Allowed` |
| signed A2A `SendMessage` (sync) | HTTP 200 after the whole run (8.3 s for a 6 s model call), task `COMPLETED` |
| signed A2A `SendMessage` + `returnImmediately` (= the shape of a converted webhook) | HTTP 200 after ~1–2 s, `result.task` `SUBMITTED`; task id at **`result.task.id`** |

kagent ignores the `webhook-*` signature headers. Every JSON-RPC-level outcome (errors, failed
tasks) is HTTP 200; only auth (401) and method (405) are HTTP errors. A `202 {taskId}` to the
sender has to be produced by the agentgateway webhook policy from `result.task.id` (SP-35).

### Side facts found on the way

* **Agent runtimes (gVisor actors) resolve only fully qualified service names**: `baseUrl
  http://stub-llm.adc-stubs.svc:8080` failed with `lookup stub-llm.adc-stubs.svc on
  169.254.17.1:53: no such host` (task `FAILED`); `…svc.cluster.local:8080` works. Any
  in-cluster URL given to an Agent (ModelConfig `baseUrl`, Connections, stub-llm in 07 fixtures)
  must use `.svc.cluster.local`.
* Push notifications (C7): `taskPushNotificationConfig.token` is refused (`-32602 push
  notification token is not supported; verify the signed JWT instead`); an `http://` push URL is
  refused (`push URL must be an absolute HTTPS URL without credentials (HTTP requires
  push.allowHttp)`). Delivery itself not exercised (needs an HTTPS receiver trusted by kagent or
  `push.allowHttp`, a platform setting not changed here).

## Conclusion

kagent v1.1.0-beta1 honours the A2A 1.0 request form for all three modes (`06` V-25 holds;
GAP-35 / R-19 resolved): `returnImmediately: true` → `SUBMITTED` task without waiting for the
model, plain → terminal task with the result, `SendStreamingMessage` → unbuffered SSE per delta.
"Immediately" means after the runtime accepted the message: ≈0.7–1.6 s on a quiet node, 2–3 s
under heavy load. kagent itself answers every A2A outcome with HTTP 200 (401/405 for auth/method),
so any webhook `202` comes from agentgateway.

## Can now be written

* `06` V-25 / GAP-35 → **verified** (three modes as above; numbers; `returnImmediately` is
  answered by the runtime after accept, the task id is minted then). `09` R-19 closed; B-01 /
  `00` §17 Q-41 confirmed for kagent ("assumes kagent honours the A2A request form" → verified).
* `04` §5.12 / §10.3 "Mode honouring — unknown" → known: the webhook path's async `SendMessage`
  gets `result.task.id` (`SUBMITTED`) after ≈1 s typical; the 202 timing is kagent's accept time
  plus agentgateway. D-Q-32 / R-19 entries can be closed. `07` I-59: the kagent side of the
  assumption (`result.task.id` in the `SendMessage` answer) holds.
* `07` IT-PROXY-19 (expected result): `SendMessage` + `returnImmediately` → 200, `result.task`
  `TASK_STATE_SUBMITTED` with `id`; `GetTask {id}` on the bare URL → `WORKING`, then `COMPLETED`
  with `artifacts`. (The `/tasks/<id>` remainder variant is agentgateway's: SP-05/SP-35.)
* `07` IT-IGW-02, kagent-answer part: `SendMessage` (terminal task), `returnImmediately`
  (`SUBMITTED` task), `SendStreamingMessage` (SSE: task, task, statusUpdate, artifactUpdate…,
  lastChunk artifact, task), `GetTask`, non-JSON body → 200 `-32700`. `CancelTask` and push-config
  methods still open (below).
* `07` IT-IGW-03…06/08/09: the kagent-side facts they need — converted message answered with
  `result.task.id`/`SUBMITTED`; model failures are `FAILED` tasks (HTTP 200, no JSON-RPC error),
  JSON-RPC errors from kagent are HTTP 200 (`-32600`, `-32700`, `-32004`, `-32602`); `GET` → 405
  from kagent. The conversion/what-agentgateway-returns half stays with SP-35.
* `07` fixtures `kagent-1.1.0-beta1-{send,send-async,stream,gettask}.jsonl`: direct captures in
  `out/` (c1-send, c2-send-async, c4-stream, c2-gettask) — not yet "through the proxy and
  agentgateway" as the fixture row requires.
* `07`/`08` rows that point an Agent at in-cluster URLs: use `.svc.cluster.local` names.

## Still open

* NFR-044 (webhook `202` p95 ≤ 2 s, AC-NFR-10): only n≈6 per load level; met on a quiet node,
  not under heavy host load. Needs a proper p95 run (and through agentgateway) — the owner should
  decide whether the bound stays, given that kagent's accept time alone is ≈1 s.
* `CancelTask`, push-notification delivery (HTTPS receiver / signed JWT, `push.allowHttp`) and
  `ListTasks`/push-config CRUD were not exercised.
* Concurrency: many simultaneous `returnImmediately` sends against one WorkerPool replica
  (accept time under queueing) not measured.
* Everything through agentgateway (`adc-ingress`) and the webhook conversion: SP-35 / SP-05.
* Design option surfaced (not proposed): kagent dedupes by `messageId` (same task returned, no
  second run), so a converted webhook whose `messageId` were derived from `webhook-id` would get
  retry dedupe for free (A-21 withdrawn as not requested — owner's call).
