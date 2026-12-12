# agent-recorder

Recording A2A 1.0 backend for install variant **R** (08 §3.3; spikes SP-31, SP-35, SP-36): point
agentgateway's A2A backend at `http://agent-recorder.adc-stubs.svc:8083` (kagent controller's
port) and read what agentgateway forwarded. Expected per FR-187: `POST /agents/<runtime-ns>/<agent>`
with no path remainder and no query.

Accepts any method/path on 8083 and records it raw (target byte for byte, all headers — nothing
redacted, the identity JWT is part of the observation — and the full body up to 1 MiB) plus
`a2a_method`. Answers:

* JSON-RPC `SendMessage` → `{"result":{"task":{…TASK_STATE_COMPLETED, agent message, 1 artifact}}}`;
  with `params.configuration.returnImmediately: true` → `TASK_STATE_WORKING` (a later `GetTask`
  returns it completed).
* `SendStreamingMessage` → SSE (chunked, flushed per event): `task` (SUBMITTED), `statusUpdate`
  (WORKING), `artifactUpdate` ×n, `statusUpdate` (COMPLETED, `final: true`), `STREAM_INTERVAL_MS`
  (200) apart; `#script:stream <n> <ms>` in the message text overrides n and the interval.
* `GetTask` / `CancelTask` (`params.id`) → stored task / `-32001`; other methods (incl. v0.3
  names) → `-32601`. Anything that is not a JSON-RPC POST → `200 {"ok":true,"recorded":<seq>}`.

Reply text: `REPLY_TEXT` (`agent-recorder: ok`). Records: `GET :9090/_requests` (see `../_lib`).
The A2A 1.0 JSON shapes (oneof `task`/`message`/`statusUpdate`/`artifactUpdate`, `ROLE_*`,
`TASK_STATE_*`) follow the 1.0 proto JSON mapping; compare with real kagent recordings (SP-05/SP-23)
when they exist.
