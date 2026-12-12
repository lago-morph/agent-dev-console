# SP-12 results: which attribute carries the agent name on kagent spans and logs

Bead adc-6qj.10 · 06 GAP-24 · 09 §B row SP-12 (B-25) · 07 §6 row SP-12 · date 2026-12-12 ·
cluster `agent-dev-console-dev`.

## Versions

```
kagent-controller            ghcr.io/kagent-dev/kagent/controller:1.1.0-beta1
agent runtime (Harness kagent) ghcr.io/kagent-dev/kagent/golang-adk@sha256:58a4d150…  (kagent.runtime=adk-go, OTel Go SDK 1.48.0)
Substrate                    ateapi / atecontroller v1.1.0-rc.1; atenet-router agentgateway v1.7.0
otel-collector               otel/opentelemetry-collector-contrib:0.166.0 (file exporter)
```

Telemetry config as installed (shared, unchanged): `config.telemetry` traces+metrics OTLP gRPC to
`otel-collector.otel.svc:4317`; `config.runtimeDefaults.telemetry` traces+metrics OTLP HTTP to
`:4318`; **no `logs` signal, no `bridgeLogs`** (deploy/dev-cluster/platform/gateway/kagent-values.yaml).

## Setup

* `manifests/10-agent.yaml`: Agent `adc-runtime/sp12-agent` on the shared Harness `adc-kagent`,
  ModelConfig `sp12-stub-llm` (stub-llm, no real LLM cost).
* `manifests/20-agent-otlp-logs.yaml`: Agent `sp12-logs` on an SP-12-only Harness
  `sp12-otlp-logs` (copy of `adc-kagent` plus `OTEL_LOGS_EXPORTER=otlp` env) — only to see what an
  OTLP log record would carry; the shared config was not touched.
* `run.sh`: one A2A `SendMessage` per Agent via `kagent-controller.kagent.svc:8083/agents/adc-runtime/<name>`
  (trusted-proxy JWT `iss=sp12`, `sub=user:sp12-probe`) with our own `traceparent`; spans read
  from a copy of `/data/otel/traces.jsonl` filtered by that traceId (file never truncated);
  logs from `kubectl logs` of `kagent/kagent-controller` and of the Substrate worker pod
  `adc-runtime/kagent-default-*`; OTLP logs from `logs.jsonl`. `run.sh down` deletes everything.
  Result of the last run: `run-output.txt` (0 FAIL). Evidence: `out/`.

## Facts

### Agent runtime spans (service = the Agent)

Every span the runtime exports has the same **resource** (run.sh S1, `out/spans-sp12-agent.jsonl`):

```
service.name=sp12-agent  service.namespace=adc-runtime  service.version=fa57744c7151 (= Agent status.latestSuccessfulRevision[:12])
gen_ai.main_agent.name=sp12-agent  gen_ai.main_agent.id=adc-runtime/sp12-agent  kagent.runtime=adk-go
```

Span attributes (S2–S4; trace = one `SendMessage`):

| span (scope) | gen_ai.agent.name | gen_ai.agent.id | gen_ai.conversation.id | a2a.task.id | user.id |
| --- | --- | --- | --- | --- | --- |
| `a2a.request` (kagent `go/adk/pkg/a2a/server`) | `sp12-agent` | `adc-runtime/sp12-agent` | contextId | taskId | yes |
| `invoke_agent sp12_agent`, `invoke_workflow sp12_agent` (ADK `gcp.vertex.agent`) | **`sp12_agent`** (`-` → `_`; workflow: `gen_ai.workflow.name`) | absent | yes | yes | yes |
| `generate_content stub-model`, `anthropic.messages.create`, `HTTP POST` to the model | absent | absent | yes | yes | yes |
| gRPC `lf.a2a.v1.A2AService/SendMessage` (server), `TaskStoreService/*` (client) | absent | absent | absent | absent | absent |

* `gen_ai.conversation.id` = the A2A `contextId` = the kagent Session id; `a2a.task.id` = A2A task id.
* `user.id` = `b64url("<auth mode>:<JWT iss>") + "." + b64url(<JWT sub>)` — here
  `trusted-proxy:sp12` . `user:sp12-probe` (S2e). Not the raw `sub`.
* This matches kagent's own contract at the tag (`docs/architecture/telemetry-contract.md`,
  groups `kagent.resource`, `kagent.identity`): `service.name`/`gen_ai.main_agent.name` = `<agent>`,
  `service.namespace` = namespace, `gen_ai.agent.id` = `<namespace>/<agent>`; conversation/task/user
  "never on a resource or a metric".
* Metrics from the runtime (`metrics.jsonl`) carry the same resource; data points have no
  agent/task attributes.

### Controller spans (service = kagent-controller)

* Resource: `service.name=kagent-controller`, `service.namespace=kagent`, `k8s.pod.name`, … (S5a).
* **No span of the controller carries an agent, namespace, task, conversation or user attribute**
  (S5b). The only place the agent appears is `url.path=/agents/adc-runtime/sp12-agent` on the HTTP
  server span `POST /agents/`; `http.route` is just `/agents/` (S5c, S5d).
* The controller continues the caller's `traceparent` (S6a: root span's parent = our span id),
  so controller and runtime spans share the caller's traceId. Correlation controller → agent is
  by traceId (or `url.path`), not by an attribute.
* The runtime's gRPC server span's parent is a span of `ate-system/atenet-router` (agentgateway
  v1.7.0 inside Substrate), which propagates context but exports no spans to this collector
  (S6b) — a gap of one hop in the tree, traceId continuous.

### Logs (stdout, `kubectl logs`)

* **Controller** (L1): A2A traffic produces only gRPC access lines
  `{"msg":"rpc completed","grpc_method":…,"trace_id","span_id","trace_flags",…}` — no agent, task or
  context key; the HTTP A2A request itself is not logged at `info`. Reconcile errors (zap console
  format) name the agent only inside the message text (`error handling adc-runtime/sp35-agent …`).
* **Agent runtime**: there is no per-Agent pod. The runtime runs as a Substrate actor (gVisor) in
  the shared worker pod `adc-runtime/kagent-default-*`; its stdout is re-emitted by the worker
  as JSON with a `labels` object (L2):
  ```
  labels: ate.template.name=sp12-agent-fa57744c7151 (<agent>-<revision[:12]>)  ate.atespace=adc-runtime
          ate.actor.name=session-<contextId>  ate.actor.uid  ate.actor.container.name=kagent|_sandbox
  "msg":"execute" (component kagent-executor): app_name=adc_runtime__NS__sp12_agent  context_id  task_id
          user_id (same encoding as user.id)  trace_id  span_id
  startup: "built app_name from runtime identity" kagent_name=sp12-agent kagent_namespace=adc-runtime
  ```
  So in logs the agent name is only derivable: from `labels."ate.template.name"` minus the
  `-<12 hex>` revision suffix, or from `app_name` (`<ns>__NS__<name>` with `-`→`_`, ambiguous).
  The session/context id is `ate.actor.name` minus `session-`, and `context_id` on request lines.
  Worker-own lines (Substrate) use the same keys at top level (`ate.atespace`, `ate.template.name`, …).

### OTLP logs

* **Not exported with the platform config** (O1): `logs.jsonl` never existed in the collector
  — kagent sends logs over OTLP only when a `logs` exporter is configured
  (`config.telemetry.logs` / `config.runtimeDefaults.telemetry.logs`, or `OTEL_LOGS_EXPORTER`), and its
  own log lines only with `bridgeLogs: true` (config file only, no env switch;
  `go/pkg/telemetry/config.go`). kagent-values.yaml sets neither — a config choice, left unchanged.
* With only `OTEL_LOGS_EXPORTER=otlp` on an SP-12 Harness (O2): one record per model call,
  event `gen_ai.client.inference.operation.details` (scope `gcp.vertex.agent`), carrying the
  **same resource** (`service.name=sp12-logs`, `service.namespace`, `gen_ai.main_agent.*`) and the
  trace id, but no conversation/task/user attribute. Bridged log records (kagent's own lines)
  were not observed (would need `bridgeLogs: true` in the shared config); per kagent's docs they
  carry the line's fields as attributes plus trace/span id, under the same resource.

## Conclusion (GAP-24)

* **Agent identity = the OTel resource of the runtime**: `service.name` = Agent name,
  `service.namespace` = Agent namespace (equivalently `gen_ai.main_agent.name` /
  `gen_ai.main_agent.id` = `<ns>/<name>`), on every runtime span, metric and OTLP log record.
  Use `service.namespace` + `service.name` as the correlation key (names are only unique per namespace).
  On spans, kagent's `a2a.request` additionally has `gen_ai.agent.name`/`gen_ai.agent.id`;
  do **not** key on `gen_ai.agent.name` in general — the ADK's `invoke_agent` span writes the
  sanitised `sp12_agent`.
* **Session** = `gen_ai.conversation.id` (A2A contextId), **task** = `a2a.task.id`, **principal** =
  `user.id` (encoded mode:iss . sub) — span attributes on the runtime's request/agent/model spans,
  never on resources or metrics.
* **Controller**: no attribute; join controller spans to an agent through the shared traceId
  (the controller honours an incoming `traceparent`), or via `url.path` on `POST /agents/`.
* **Logs**: no OTLP logs in the current platform config. On stdout, join by `trace_id`
  (controller and runtime); runtime lines carry `context_id`/`task_id` and the worker's
  `labels."ate.template.name"` (`<agent>-<rev12>`) / `ate.atespace` / `ate.actor.name` (`session-<contextId>`).

## Can now be written

* **06 GAP-24** → resolved: correlation attribute = resource `service.namespace` + `service.name`
  (agent), span attrs `gen_ai.conversation.id` (session), `a2a.task.id` (task), `user.id`; controller
  spans correlate by traceId only. Note the ADK `gen_ai.agent.name` underscore form.
* **04 GAP-12** (agent-name attribute on kagent spans) → same answer; the console's own spans should
  propagate `traceparent` into kagent A2A calls (verified kagent continues it) so console ↔ controller
  ↔ runtime share one trace.
* **07 §6 SP-12 row** (blocked: "— (dashboards)"): a dashboard/telemetry test can assert
  `resource.service.name == <agent>` and `resource.service.namespace == <ns>` on runtime spans of a
  traceId sent by the test, and `gen_ai.conversation.id`/`a2a.task.id` on `a2a.request` — exactly
  run.sh S1/S2. No 08 rows depend on it.

## Still open

* Whether the console wants OTLP logs: needs `logs` + `bridgeLogs: true` in kagent's Helm values
  (controller and/or `runtimeDefaults`) — an owner/platform decision, not tested here (shared config).
  If enabled, stdout collection of the same processes must be excluded (kagent docs: duplicates).
* `user.id` encoding (base64url `mode:iss` . base64url `sub`) and whether to hash it ("operator
  decision" per kagent) — relevant for 06 privacy text.
* Substrate's atenet-router span is missing from traces (not configured to export); one-hop gap only.
* Only the `adk-go` runtime was observed; Claude/Codex/Python harnesses follow the same contract per
  kagent docs but write `invoke_agent <agent>` themselves (not verified).
