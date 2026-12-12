# SP-18: editing an included prompt-library ConfigMap reaches the running agent

Bead adc-6qj.15 · aliases GAP-26, V-15, B-17 · blocks FR-066, IT-RAG-26, AC-PROMPT-04
Date: 2026-12-12 · cluster `kind-agent-dev-console-dev`

## Versions

```
ghcr.io/kagent-dev/kagent/controller:1.1.0-beta1
workerImage ghcr.io/kagent-dev/substrate/ateworker-gvisor:v1.1.0-rc.1      (WorkerPool adc-runtime/kagent-default)
Agent workloadImage ghcr.io/kagent-dev/kagent/golang-adk@sha256:58a4d150…
Model claude-haiku-5-5
```

## Setup (`manifests.yaml`, `run.sh`)

This is the shape in `06` §5.1 / §9.1. ConfigMap `sp18-prompt` (label `kagent.dev/prompt-library: "true"`,
key `prompt` = "The code word is <W>.") and `sp18-worker` (key `inline-1`). AgentTemplate
`sp18-tpl` with `promptTemplate.dataSources` for both ConfigMaps and a `systemPrompt` made of
`{{include}}` lines only. Agent `sp18-a` uses `template.ref: sp18-tpl` and `harnessRef: adc-kagent`
(the shared Harness and WorkerPool, not modified). ModelConfig `sp18-anthropic` gets its key
through ExternalSecret `sp18-anthropic` (Vault `platform/anthropic`). All objects live in
`adc-runtime`. `run.sh` creates them, runs the cases, and deletes them on exit (`KEEP=1` keeps them).
Each run uses fresh code words, W1 = `ORCHID-<hhmmss>` and W2 = `PELICAN-<hhmmss>`. A2A
`SendMessage` goes through a port-forward to `kagent-controller:8083` with a trusted-proxy JWT
(`sub: endpoint:sp18`). Session `GetSession`/`UpgradeSession` use kagent's gRPC API on the same
port with grpcurl (`docker run fullstorydev/grpcurl:v1.9.3`). The kagent CLI `agent session`
commands cannot be used in trusted-proxy mode: they send `x-user-id`, not a Bearer JWT, and get
`Unauthenticated: invalid credentials`.

## Results (run 6, `run-6.log`; runs 1–5 agree on every revision/timing fact)

| # | Question | Observed fact |
| --- | --- | --- |
| C1 | Baseline | A new conversation answers `ORCHID-223611`. |
| C2 | Does editing `data.prompt` of the included ConfigMap, and nothing else, give a new revision? | **Yes.** `status.desiredRevision` changed **0.3–0.7 s** after the edit. `latestSuccessfulRevision` = desired and `Ready=True` followed after **12.9–18.2 s** (6 runs: 12.9, 13.3, 15.1, 13.2, 15.2, 18.2 s), which is the golden-snapshot build. Agent `metadata.generation` 1 → 1 and AgentTemplate generation 1 → 1: no Kubernetes object other than the ConfigMap changed. **No pod restart or rollout:** the only pod in `adc-runtime` (the WorkerPool worker `kagent-default-…`) has the same name, `restarts=0` and the same start time. Revisions are Substrate ActorTemplates and golden snapshots, not pods. |
| C3 | Does a new conversation after the edit use the new text? | **Yes.** It answers `PELICAN-223611`. |
| C4 | Does a conversation opened **before** the edit see the new text? | **No: it stays pinned to the old revision.** S0 was opened before the edit with "Reply with the single word OK", so the code word never appeared in its history. Asked for the code word after the edit, it answered `ORCHID-223611`. `GetSession`: `preparedRevision=58a932b1f5df` (old), `availableRevision=b3f78b6e8f46` (new). |
| C5 | Can an existing conversation be moved to the new revision? | **Yes, but only explicitly**, with gRPC `kagent.api.v1.SessionService/UpgradeSession {session_id}`. It took 4–6 s. Right after a turn it can return `FailedPrecondition: runtime suspension has not settled` (seen in run 4); this is transient and a retry succeeds. After the upgrade, `preparedRevision=b3f78b6e8f46` and `availableRevision` is empty. The same conversation then answered `PELICAN-223611`, although its history already contained `ORCHID-223611`. |
| C6 | Does a change to a key in the ConfigMap that no `include` uses give a new revision? | **No.** Adding key `unused` gave no new desired revision within 60 s. The revision depends on the resolved prompt, not on the ConfigMap as a whole. |
| C7 | Is the revision id content-addressed? | **Yes.** Reverting `data.prompt` to W1 brought back the **original** revision id `58a932b1f5df` within **0.6–2.1 s**: the existing revision was reused, with no new golden build. |

Evidence (run 6, trimmed):

```
PASS      C2 new revision without any other change: desiredRevision changed after 0.4s, latestSuccessfulRevision + Ready after 18.2s (58a932b1f5df -> b3f78b6e8f46)
OBSERVED  C2 Agent generation 1 -> 1, AgentTemplate generation 1 -> 1; gen=1 obsGen=1 desired=b3f78b6e8f46 latestOK=b3f78b6e8f46 ready=True/Ready
OBSERVED  C2 pods in adc-runtime unchanged (no pod restart/rollout): kagent-default-6674b95798-9t4ms restarts=0 started=2026-12-12T04:03:22Z
PASS      C3 answered 'PELICAN-223611' (new contextId 01a26889-fce9-…)
          S0 session: {"preparedRevision":"58a932b1f5df","availableRevision":"b3f78b6e8f46","state":"RUNTIME_STATE_READY"}
OBSERVED  C4 existing session still pinned to the old revision: answered 'ORCHID-223611'
          UpgradeSession 01a26889-aca1-… -> {"preparedRevision":"b3f78b6e8f46","availableRevision":"","state":"RUNTIME_STATE_READY"}
OBSERVED  C5 after upgrade the old conversation answers 'PELICAN-223611' (new prompt)
OBSERVED  C6 unrelated key: no new revision within 60s (still b3f78b6e8f46; desired b3f78b6e8f46)
OBSERVED  C7 revert returns to the original revision id 58a932b1f5df after 2.1s (content hash of the resolved revision)
```

Source agrees (kagent `v1.1.0-beta1`):

* `go/core/internal/translator/template.go:32` resolves `dataSources` with
  `krt.FetchOne(…ConfigMaps…)`. The ConfigMap collection is watched in the runtime namespaces
  (`go/core/internal/controller/collections.go:62`), so a ConfigMap change recompiles the
  dependent Agents.
* `docs/architecture/agent-send-message.md:59`: "A Session is pinned to one revision … until a
  caller upgrades the Session".
* `docs/architecture/runtime-and-lifecycle.md:125-132`: `UpgradeSession` moves a Session to
  the latest successful revision.

Side findings:

* **Anthropic reasoning tokens:** with `maxTokens` 16 or 64, `claude-haiku-5-5` sometimes spent
  the whole budget on reasoning tokens. OTel showed `gen_ai.usage.reasoning.output_tokens=64` and
  `stop_reason=max_tokens`, and kagent returned a COMPLETED task with no artifact. ModelConfig
  `anthropic` has no field to turn thinking off. Tests that call the model need a budget of a few
  hundred tokens. This affects IT/AC fixtures that set a tiny `maxTokens`.
* **kagent CLI `agent session` commands:** they do not work against a trusted-proxy controller
  (see Setup).

## Conclusion

The adapter does not need to do anything for a Prompt edit to reach the runtime. When the
console writes the `adc-prompt-<p>` ConfigMap, kagent creates a new Agent revision for every
Agent whose resolved prompt changed: the desired revision appears in under 1 s and is Ready in
about 13–18 s. The Agent and AgentTemplate objects do not change and no pod restarts. Every new
conversation (new A2A `contextId`) after that uses the new text.

**Existing conversations keep the old prompt.** A kagent Session is pinned to its revision until
someone calls `SessionService/UpgradeSession` for it. kagent reports this through the Session's
`availableRevision`. Whether FR-066 / AC-PROMPT-04 ("effective system prompt of all Runtime
Agents") must also cover conversations that are already open is an **owner decision**; the
spike designs no fallback.

## Can now be written

* **06 GAP-26 / V-15:** resolved. An included-ConfigMap edit creates a new kagent revision.
  Revision ids are content hashes of the resolved configuration, so an edit to a key no
  `include` uses creates no revision, and reverting the text reuses the old revision. New
  Sessions pick up the new revision; existing Sessions stay pinned until `UpgradeSession`. The
  adapter needs no content-hash annotation and no Agent bump.
* **04 C13 / `RuntimeAdapter.ApplyPrompt`:** writing the ConfigMap is enough for new
  conversations. Propagation is observable on the kagent Agent: `status.desiredRevision`
  changes, then `latestSuccessfulRevision == desiredRevision` with `Ready=True`.
* **02 FR-066:** replace "unknown — spike required" with: the runtime picks up the edit without
  any other change, for new conversations, within about 20 s; open conversations keep the old
  prompt (see Still open).
* **07 IT-RAG-26** (T2) can be written. Edit the Prompt text, wait for
  `latestSuccessfulRevision == desiredRevision` (bound about 60 s), then check that a new
  conversation answers with the new code word, the Agent generation is unchanged and no runtime
  pod restarted. Optionally assert that a conversation opened before the edit still answers with
  the old text, and the new text after `UpgradeSession`. Use `maxTokens` ≥ 512 in the fixture.
* **08 AC-PROMPT-04:** "once the runtime has picked up the change" means the new revision is
  Ready, and "effective system prompt" applies to new conversations. Its *Pending spike* marker
  can be removed once the owner settles the open-conversation question.
* **09 §B SP-18:** done; result as above.

## Still open

* **Owner decision:** must an edit also reach conversations that are already open? If yes, the
  adapter or console has to call kagent `UpgradeSession` per Session with an `availableRevision`
  (gRPC only; it needs the Session to be idle and can fail transiently with FailedPrecondition).
  If no, document that open conversations keep the prompt they started with.
* **Not measured:** the label `kagent.dev/prompt-library` is not needed for inclusion
  (research `[K]` §5); this spike always set it. Not measured either: the behaviour while a
  revision fails, e.g. a missing key. kagent docs say the last successful revision keeps
  serving.
