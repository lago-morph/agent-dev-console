# SP-17 results: Agent delete/recreate vs. Sessions and running tasks

Spike SP-17 (bead adc-6qj.14; `06` V-11, `09` §B B-22; row in `07` §6). Date: 2026-12-12.

## Versions

```
$ kubectl --context kind-agent-dev-console-dev -n kagent get deploy -o custom-columns=NAME:.metadata.name,IMAGE:...
kagent-controller   ghcr.io/kagent-dev/kagent/controller:1.1.0-beta1
kagent-default      ghcr.io/kagent-dev/substrate/ateworker-gvisor:v1.1.0-rc.1   (WorkerPool worker)
kagent-postgresql   postgres:18-alpine
$ ... -n ate-system get deploy   ->  ateapi / atecontroller / ate-idp-server v1.1.0-rc.1
Agent runtime image: ghcr.io/kagent-dev/kagent/golang-adk@sha256:58a4d150... (Agent.status.workloadImage)
stub-llm: adc-stub-stub-llm:dev (adc-stubs)
```

## Setup

* `manifests.yaml`: Secret `sp17-stub-key` (non-secret placeholder), ModelConfig `sp17-stub`
  (Anthropic provider, `baseUrl` = stub-llm). `agent.yaml`: Agent `sp17-agent` in `adc-runtime`
  (Harness `adc-kagent`), `@PROMPT@` = "SP-17 generation one/two/three." so each generation is
  recognisable (`#script:echo-system` returns the effective system prompt).
* Calls go straight to `kagent-controller.kagent.svc:8083/agents/adc-runtime/sp17-agent`
  (port-forward), `A2A-Version: 1.0`, trusted-proxy `Authorization: Bearer <JWT sub=endpoint:sp17>`
  — the shared-principal shape of `06` §7.
* Sessions read through kagent's own API (gRPC-Web `SessionService/GetSession`, `grpcweb.py`)
  and read-only SQL on kagent's PostgreSQL (`kagent.session_record`, `kagent.agent_definition`,
  `kagent.agent_runtime_revision`).
* Long-running task: `#script:stream 60 500` via `SendStreamingMessage` (60 tokens, 500 ms apart).
  No real LLM call was made.
* `./run.sh` (≈17 min; `SP17_QUICK=1` ≈3 min skips C12–C14), `lib.sh` (helpers), `grpcweb.py`.

## Questions → observed facts

| # | Question | Observed fact | Evidence |
| --- | --- | --- | --- |
| Q1 | What does kagent do when an Agent is deleted? | `kubectl delete agent` returns in ~150 ms (no finalizer). The controller only **retires the Agent identity** (`kagent.agent_definition.retired_at` set for that UID). It does not delete, cancel or change any Session or task. | C3 |
| Q2 | A task running at the moment of deletion? | It **keeps running to normal completion**. The open `SendStreamingMessage` SSE stream stays connected through the delete and a re-create and gets all 60 tokens, then `TASK_STATE_COMPLETED`, curl exit 0. `GetTask` shows `WORKING` while the Agent is absent, and `COMPLETED` afterwards. | C2, C4a, C5, C10a–d |
| Q3 | Old Sessions while the Agent does not exist? | They stay `RUNTIME_STATE_READY` and keep working through the same URL `/agents/<ns>/<name>`. `SendMessage` with their `contextId` → `COMPLETED`, including after > 300 s idle (C12b) and with one call every 30 s for 6.5 min (C12a). `GetTask` and `ListTasks` work. The URL itself is "dead" for new work: a send without `contextId` → JSON-RPC `-32001 task not found` (not an "agent not found"), agent card → HTTP 404. | C4b–f, C11, C12 |
| Q4 | Re-create with the same name: what happens to old Sessions? | The new Agent gets a new UID and a new `agent_definition` row. Old Sessions stay **pinned to the old UID and revision** (`GetSession`: `agent.uid` = old UID, `prepared_revision` = old revision, no `available_revision`). So `UpgradeSession` cannot move them to the new Agent. kagent docs say the same: "an Agent deleted and created again under the same name has no revision its earlier Sessions can upgrade to". They are **still reachable through the re-created Agent's URL**, because Session membership is checked by namespace/name only (kagent v1.1.0-beta1 `go/core/internal/service/session/interactions.go:91`). They keep running the **old configuration**: `#script:echo-system` in an old Session returns "generation one" after gen 2 exists. New Sessions get the new configuration. | C5–C7, C13 |
| Q5 | Task listing after re-create | `ListTasks` through the re-created Agent's URL returns old-generation and new-generation tasks together (same principal). | C4f, C8 |
| Q6 | Control of old-generation tasks after re-create | `CancelTask` on a running old-generation task through the new Agent's URL → `TASK_STATE_CANCELED`. While a task runs, a second send into the same Session → `-32004 resource conflict` (one active execution per Session; seen in a run with a stale-file bug, fixed since). | C9 |
| Q7 | What stops old Sessions? | Not the Agent's deletion. **Deleting the model key Secret** (plus the ModelConfig) does: the first call right after the delete still carries the deleted Secret's key (stub-llm records the same `x-api-key` sha256). Then, within about 3–6 min, calls of old Sessions fail as `TASK_STATE_FAILED` "403 Forbidden actor egress policy denied". Seen at 193 s and 210 s for a busy Session in two runs, and ~6 min in the exploratory run. An idle Session still answered at 212 s (run 2) and failed the same way at 449 s (run 3). The failure lasts: no recovery until the end of polling (447 s). This matches kagent's docs: "its credential cache can take up to five minutes to refresh" (`docs/architecture/credential-injection.md:18-19`). Model credentials are bindings by Secret **name** that are pinned with the revision, so they keep working while a Secret of that name exists. | C14 |
| Q8 | How long do old Sessions live? | Until deleted explicitly or by idle expiry: `config.sessions.idleTtl` = `604800s` (7 days) by default, measured from the latest task activity (kagent `runtime-and-lifecycle.md`). Running/submitted tasks never expire. Each old Session keeps its Substrate Actor (and snapshot) and pins its revision against GC until then. | values.yaml `config.sessions.idleTtl`; DB `session_record.actor_uid` |

Side facts:
* From inside the gVisor sandbox, `*.svc` short names do not resolve (`lookup stub-llm.adc-stubs.svc on 169.254.17.1:53: no such host`). Model base URLs (and any in-cluster URL a runtime calls) must use `*.svc.cluster.local`.
* Changing the ModelConfig (base URL) produced a new revision of the Agent; the Session created while the new revision was still preparing was pinned to the previous one.
* kagent's Session API is reachable on `:8083` over gRPC-Web (`application/grpc-web+proto`) with the same trusted-proxy Bearer. `DeleteSession {force: true}` cleans up Sessions.

## Evidence (run 3, 2026-12-12, trimmed)

```
$ test/spikes/sp-17/run.sh
OBSERVED  gen 1: uid 24446997-e07c-41a3-a9bb-ecb3188ec550, revision b5e8cbed4ca9
PASS      C1 gen-1 Session S1 answers: hello-gen1
PASS      C2 long task TR running before delete: TASK_STATE_WORKING
OBSERVED  C3 Agent delete returned after 141 ms (no finalizer; kagent retires the identity, it does not touch Sessions)
PASS      C3 agent_definition row retired (uid 24446997): t
PASS      C3 Sessions of the deleted Agent unchanged: RUNTIME_STATE_READY
PASS      C4a GetTask TR (running) after delete: TASK_STATE_WORKING
PASS      C4b GetTask T1 (completed) after delete: TASK_STATE_COMPLETED
PASS      C4c SendMessage into old Session S1 after delete: TASK_STATE_COMPLETED after-delete
PASS      C4d SendMessage without contextId after delete: error -32001 task not found
PASS      C4e agent card after delete: 404
OBSERVED  C4f ListTasks after delete: {"TASK_STATE_COMPLETED":2,"TASK_STATE_WORKING":1}
OBSERVED  C5 gen 2: uid 8e556377-11f4-4630-a363-9dc355db51e0, revision 7fbed079c292; TR state now TASK_STATE_WORKING
PASS      C5 re-created Agent has a new uid
PASS      C6 GetSession S1: still pinned to gen-1 uid and revision
PASS      C6 S1 has no available_revision (cannot UpgradeSession to gen 2)
PASS      C7a old Session S1 after re-create runs gen-1 prompt: SP-17 generation one.
PASS      C7b new Session S2 runs gen-2 prompt: SP-17 generation two.
PASS      C8 ListTasks after re-create lists gen-1 (S1) and gen-2 (S2) tasks together
PASS      C9 CancelTask on a running gen-1 task after re-create: TASK_STATE_CANCELED
PASS      C10a TR final state (stream): TASK_STATE_COMPLETED
PASS      C10b TR got all 60 distinct tokens: 60
PASS      C10c TR stream client exit: curl-exit=0
PASS      C10d GetTask TR: TASK_STATE_COMPLETED
PASS      C11 awake old Session S1 right after the second delete: TASK_STATE_COMPLETED after-delete-2
OBSERVED  C12a S1 (kept awake) still answered 388s after delete
OBSERVED  C12b S2 (idle > 300 s, Agent deleted) at 389s: TASK_STATE_COMPLETED idle-resume 
OBSERVED  C13 old Session 226439 after gen-3 re-create: TASK_STATE_COMPLETED after-recreate-3 
OBSERVED  C13 old Session 9064ba after gen-3 re-create: TASK_STATE_COMPLETED after-recreate-3 
PASS      C13 new Session on gen 3: TASK_STATE_COMPLETED gen3-new
OBSERVED  C14a S1 3s after Agent+ModelConfig+Secret delete: TASK_STATE_COMPLETED after-all-deleted
OBSERVED  C14a that model call carried the deleted Secret's key: yes
OBSERVED  C14b S1 (kept busy) first failure 193s after delete: TASK_STATE_FAILED llm error response (code STREAM_ERROR): "POST \"http://stub-llm.adc-stubs.svc.cluster.local:8080/v1/messages\": 403 Forbidden actor egress policy denied"
OBSERVED  C14b S1 at 447s (end of polling): TASK_STATE_FAILED
OBSERVED  C14c S2 (idle) 449s after delete: TASK_STATE_FAILED  llm error response (code STREAM_ERROR): "POST \"http://stub-llm.adc-stubs.svc.cluster.local:8080/v1/messages\": 403 Forbidden actor egress policy denied"
cleanup session 226439 grpc-status: 0
cleanup session 08a8e3 grpc-status: 0
cleanup session 9064ba grpc-status: 0
cleanup session 6f9d3f grpc-status: 0
---
sp-17: all PASS
```

Exploratory run before run.sh existed (Agent, ModelConfig and Secret deleted at 04:14:0x; old Session S1 idle from 04:14:07):
```
04:14:07  S1 after Agent+ModelConfig+Secret delete -> COMPLETED "after-mc-delete" (stub-llm: x-api-key sha256 = Secret value's)
04:20:04  S1 -> TASK_STATE_FAILED  llm error ... 403 Forbidden actor egress policy denied
```
Session record of an old Session after re-create (gRPC-Web `GetSession`, raw protobuf field numbers):
```
(5, '<gen-1 revision>'), (7, 2 = READY), (8, 5 = NONE), (15, [(1, [(1,'adc-runtime'), (2,'sp17-agent')]), (2, '<gen-1 uid>')])   # no field 16 available_revision
```

## Conclusion

For kagent v1.1.0-beta1, deleting an Agent (which is what removing a Model from a Worker does, `00` §20.3 / FR-074) is a **soft stop for new conversations only**:

* Running tasks are not interrupted; they finish and their results stay retrievable.
* Existing Sessions and their tasks survive. They keep their old configuration (prompt, model, tools of the pinned revision) and their model access, as long as the model key Secret exists under the same name. They can be continued, listed, read and cancelled through `/agents/<ns>/<name>` for up to 7 days of inactivity.
* Re-creating an Agent with the same name (re-adding the Model to the Worker; the Runtime Agent id `<w>-<m>` is the same) does **not** start a clean slate: callers with old `contextId`s land in old-configuration conversations. Old and new tasks appear together in `ListTasks`, and old Sessions cannot be upgraded to the new Agent.
* Through the console's path, external callers reach the agent only through the inbound route that the console removes together with the Runtime Agent (FR-076). So between removal and re-adding, old Sessions are unreachable from outside (route 404, SP-05/V-2 territory, not tested here). They are still reachable from inside the cluster and come back with the route when the Model is re-added.

## Can now be written

* **`06` V-11 → resolved** with the facts above (Q1–Q8); `06` GAP-05 note "Sessions after Agent recreation: V-11" → point to it.
* **`02` UC-13 2a** (and the same flow in UC-7 "remove a Model"): in-flight tasks are not cancelled; they run to completion. Existing conversations continue on the old configuration for up to the Session idle TTL (7 days), unless the Model's key Secret is removed (then they fail within ≈5 min). Re-adding the Model re-attaches callers with old `contextId`s to those old conversations.
* **UI-15 / UI-40 confirmation text** (removing a Model from a Worker = deleting its Runtime Agent). Suggested facts the text can state: "Running tasks of this agent are not stopped and finish normally. Existing conversations are not deleted: callers that still have their conversation id can continue them with the old configuration for up to 7 days of inactivity. If you add this Model again, those conversations become reachable again unchanged."
* **`07` §6 SP-17 row**: the test cases = `run.sh` C1–C14. No 07/08 rows were blocked on SP-17 ("Blocked tests: —").
* **`04` §9.x install/platform note**: in-cluster URLs given to runtimes (ModelConfig `baseUrl`, Connection origins) must be `*.svc.cluster.local` (gVisor sandbox resolver).

## Still open / for the owner

* **Owner decision:** keep this kagent behaviour and state it in the text, or have the console clean up when it removes a Runtime Agent? Possible actions: delete the Agent's Sessions through kagent `SessionService/DeleteSession` (force cancels running turns), or wait for running tasks first. A clean slate on re-add needs one of these, because kagent itself keeps old Sessions on the same URL.
* Not tested: the path through agentgateway / the console's inbound route (SP-05). Whether the route removal and the Agent removal land in the same ArgoCD sync, and the 404 in between.
* Not tested: a task that is waiting for a tool call / `INPUT_REQUIRED` across delete/recreate; the Claude/Codex harnesses (only the default kagent ADK runtime was used); behaviour when the WorkerPool scales down.
* The exact revocation trigger after Secret deletion (gateway cache refresh ≤ 5 min per kagent docs; 193–360 s seen) and whether re-creating a Secret with the same name restores old Sessions (expected from the docs: yes; not run).
* Whether a Session idle > 300 s was actually suspended by Substrate (no Session state change was visible; `idleTimeout` semantics are "runtime that wakes without receiving work").
