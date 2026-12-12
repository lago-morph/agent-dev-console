# SP-03 results: Runtime Agent with `egressPolicyRefs` still reaches its Model's API endpoint

Bead adc-6qj.6 · 06 GAP-17 / V-13 · 09 §B row SP-03 (aliases B-14) · 07 §6 row SP-03 (blocked IT-EGW-17).
Date: 2026-12-12 (cluster clock), kind cluster `agent-dev-console-dev`.

## Versions

| Component | Image (`kubectl get deploy -o wide`) |
|---|---|
| kagent controller | `ghcr.io/kagent-dev/kagent/controller:1.1.0-beta1` |
| Harness `adc-kagent` workload | `ghcr.io/kagent-dev/kagent/golang-adk@sha256:58a4d150…` (gVisor WorkerPool `kagent-default`) |
| Substrate | `ateapi`/`atecontroller`/`kubernetes-secrets` (credential provider) `v1.1.0-rc.1`; **egress gateway `atenet-egress` = `cr.agentgateway.dev/agentgateway:v1.7.0`** |
| agentgateway (own Gateway `sp03-egress`) | controller `v1.8.1` |
| ESO | `v2.15.0` (ClusterSecretStore `adc-store` → Vault KV v2 `adc`) |

## Setup (all files in this directory; `./run.sh` sets up, runs, prints verdicts; `./run.sh cleanup`)

* `gateway.yaml`: namespace `spike-sp03`, own Gateway `sp03-egress` (agentgateway, ClusterIP :8080 via
  `AgentgatewayParameters sp03-clusterip`, same-ns routes) with one route `/c/sp03/echo/*` → echo-origin HTTP.
* `kagent.yaml` (ns `adc-runtime`): EgressPolicy `sp03-egress` exactly in the 06 §4 shape (one
  destination = the gateway origin `http://sp03-egress.spike-sp03.svc.cluster.local:8080`,
  `authentication {header: X-ADC-Gateway-Token, prefix: "", secretKeyRef sp03-gw-token/token}`);
  ModelConfig `sp03-stub` (Anthropic, `baseUrl http://stub-llm.adc-stubs.svc.cluster.local:8080`,
  key Secret `sp03-stub-key` = per-run canary); ModelConfig `sp03-anthropic` (Anthropic, no baseUrl,
  `claude-haiku-5-5`, `maxTokens: 16`, key Secret `sp03-anthropic`).
* `externalsecret.yaml`: ExternalSecret `sp03-anthropic` (ClusterSecretStore `adc-store`,
  `remoteRef {key: platform/anthropic, property: value}` → Secret key `ANTHROPIC_API_KEY`). Synced in < 8 s.
* Agents (Harness `adc-kagent`, shared WorkerPool; not modified): `agent-stub.yaml` `sp03-stub`
  (stub model + `egressPolicyRefs: [sp03-egress]`), `agent-real.yaml` `sp03-real` (Anthropic +
  `egressPolicyRefs: [sp03-egress]`), `agent-nopol.yaml` `sp03-nopol` (stub model, **no**
  `egressPolicyRefs`: control = 06 §3.6 Worker without Connections). Max 2 at a time.
* Probes from inside the agent: stub-llm `#script:sh` runs busybox `wget`/`nc` in the agent's sandbox
  (same mechanism as SP-02). A2A via `kagent-controller:8083/agents/adc-runtime/<a>` (trusted-proxy JWT).
* Evidence: stub-llm / echo-origin records (`:9090/_requests?since=N`, matched by per-run markers),
  and the compiled egress per Agent revision read (read-only) from kagent's PostgreSQL
  (`kagent.runtime_revision.egress_destinations` = base, `kagent.agent_definition.grant_destinations`
  = EgressPolicy grants).

Full output of the last run: `run-output.txt` (run `d432e2`; three earlier runs gave the same results).

## Results

```
PASS m1: model reached with the key from apiKeySecret (x-api-key sha256 = canary)
PASS g1: gateway origin reachable (HTTP/1.1 200 OK)
PASS d1: denied, no origin record (wget: bad address 'echo-origin.adc-stubs.svc.cluster.local')
PASS d2: denied (wget: bad address 'api.github.com')
PASS d3: denied, no origin record (HTTP/1.1 403 Forbidden)              # echo-origin ClusterIP literal
PASS d4: denied by Substrate's egress gateway: 403 body 'actor egress policy denied'
OBSERVED t1: x-api-key: kagent-credential-injected: 200 OK; key stub-llm received = the apiKeySecret canary
OBSERVED t2: x-api-key: agent-chosen-value: 200 OK; key stub-llm received = the apiKeySecret canary
OBSERVED t4: no key header: 401; key stub-llm received = no x-api-key header
OBSERVED t3: api.anthropic.com from an Agent whose baseUrl is stub-llm: HTTP/1.1 401 Unauthorized (reached)
PASS v1: apiKeySecret value not visible in the agent (0 occurrences; env has ANTHROPIC_API_KEY=kagent-credential-injected)
PASS r1: real provider reached with egressPolicyRefs attached          # sp03-real answered "pong"
PASS n1: model reached without egressPolicyRefs
PASS n2: gateway origin denied without the EgressPolicy (wget: bad address 'sp03-egress…:8080')
PASS n3: arbitrary origin denied (wget: bad address 'echo-origin…')
```

### Q1. With `egressPolicyRefs` (gateway origin only), does the Agent still reach its Model `baseUrl` with the key from `apiKeySecret`? — **Yes.**

* m1: `sp03-stub` answered `TASK_STATE_COMPLETED | sp03-m1-<run>`; stub-llm recorded the call
  `POST /v1/messages`, `x-api-key: redacted:sha256=<sha256 of the per-run canary in sp03-stub-key>`,
  source `10.244.173.114` = pod `ate-system/atenet-egress` (Substrate's egress gateway).
* r1 (real provider, key materialised by ESO from Vault `adc/platform/anthropic`): `sp03-real`
  answered `TASK_STATE_COMPLETED | pong`. Agent conditions for both:
  `EgressPoliciesApplied=True (All requested egress grants are admitted)`, `Ready=True`.
* Why (compiled egress, kagent DB):
  ```
  sp03-stub | base: http://kagent-controller.kagent.svc.cluster.local:8083 http://otel-collector.otel.svc.cluster.local:4318
                    http://stub-llm.adc-stubs.svc.cluster.local:8080 https://api.anthropic.com:443
            | base credentials: [{"uri": "ate-secret://k8s.io/default/adc-runtime/sp03-stub-key/ANTHROPIC_API_KEY",
                                  "header": "x-api-key", "origin": "http://stub-llm.adc-stubs.svc.cluster.local:8080"}]
            | grants (EgressPolicy): http://sp03-egress.spike-sp03.svc.cluster.local:8080
                    [{"uri": "ate-secret://k8s.io/default/adc-runtime/sp03-gw-token/token", "header": "x-adc-gateway-token", …}]
  sp03-real | base: …:8083 …:4318 https://api.anthropic.com:443 | base credentials: [{… sp03-anthropic/ANTHROPIC_API_KEY, x-api-key, https://api.anthropic.com:443}] | grants: (same gateway grant)
  sp03-nopol| base: (same as sp03-stub) | grants (EgressPolicy): (none)
  ```
  The model origin (and its key binding) is part of the **revision's base** egress, compiled from
  the ModelConfig; EgressPolicy destinations are **live grants merged on top (union)**. Matches the
  kagent source (local checkout, not the exact tag): `adkconfig/builder.go` `agentConfigDestinations`
  → revision `egress_destinations`; `egress.EffectiveAccess(base, grants)` = `MergeAccess` (union,
  minus conflicting grants) in `database/runtime_egress.go`.

### Q2. Is other egress restricted as the policy says? — **Yes**, with the base set described above.

* g1: the gateway origin (the EgressPolicy's destination) is reachable; n2: without the EgressPolicy it is not.
* d1/d2/n3: any other hostname fails **in DNS inside the sandbox** (`wget: bad address '<host>'`):
  names outside the actor's allowlist do not resolve. d3/d4: an IP literal connects but Substrate's
  egress gateway answers `403 Forbidden`, body `actor egress policy denied`; no record at the origin.
* **Always allowed, with or without `egressPolicyRefs`** (n1, t3, DB): the Model `baseUrl` origin,
  **`https://api.anthropic.com:443` for every Anthropic ModelConfig even when `baseUrl` points
  elsewhere** (no key binding there unless it is the baseUrl; t3 got Anthropic's own 401),
  the kagent controller A2A origin and the OTel HTTP endpoint.

### Q3 (observed, not asked): the model origin is open to tool code, with the key injected

* t1/t2: a plain `wget` from the agent's shell to the Model `baseUrl` with **any** `x-api-key` value
  (placeholder or arbitrary) reached stub-llm **carrying the apiKeySecret value**: Substrate replaces
  the header on every request to that origin, not only the placeholder. t4: without an `x-api-key`
  header nothing is added (401). The value itself never enters the sandbox (v1: env shows only
  `ANTHROPIC_API_KEY=kagent-credential-injected`). So agent code (any tool, prompt-injected or not)
  can make arbitrary inference calls billed to the Worker's key, but cannot read the key.
  (Shown with stub-llm; for the real provider the binding has the same shape, see the DB output — not
  exercised to avoid cost.)

### Q4. Substrate's egress control vs. kagent EgressPolicy (two different things)

| Layer | Where configured / owner | What it decides | Failure seen by the agent |
|---|---|---|---|
| **kagent `EgressPolicy`** (`api.kagent.dev/v1alpha3`, ns `<runtime-ns>`) | console-generated per Runtime Agent (06 §4); selected by `Agent.spec.egressPolicyRefs` | *Additional* origins (+ header credential bindings) granted live to that Agent's actors. It is only an input: kagent compiles it into Substrate's actor egress policy. | — (not an enforcement point itself; status on the Agent: `EgressPoliciesApplied`) |
| **Substrate actor egress policy** (Substrate API, stored in `substrate.actor_egress_policies`; enforced by `ate-system/atenet-egress`, agentgateway v1.7.0, plus the sandbox DNS) | compiled by kagent = revision base (model origin(s), provider default origin, kagent A2A, OTel) ∪ EgressPolicy grants | Which origins an actor may reach; header replacement for bound credentials | hostname not allowed → DNS failure in the sandbox; IP literal / wrong Host → `403 actor egress policy denied` (d3/d4) |
| **Substrate credential provider `namespacePolicies`** (Substrate Helm values `credentialProvider.namespacePolicies`, platform-owned; ours: `{atespace: adc-runtime, allowedNamespaces: [adc-runtime]}`) | platform install | Which Secret namespaces an atespace may fetch credentials from (model keys, EgressPolicy `secretKeyRef`s) | per the env area (deploy/dev-cluster/platform/gateway/README.md), without the grant every model call fails with `403 Forbidden actor egress policy denied` as a FAILED task — **the same text as an origin denial** |

Not reproduced here: it would need a change to the shared Substrate values (or a ModelConfig in
another namespace with `allowedNamespaces`, which this spike may not create). The identical
message means a test or the console cannot tell "origin not allowed" from "credential namespace not
granted" by the response text.

## Conclusion

GAP-17 / V-13 resolved: **attaching `egressPolicyRefs` does not remove the Model's API origin.**
kagent always compiles the ModelConfig's `baseUrl` origin (with its `x-api-key` binding from
`apiKeySecret`) into the revision's base egress, and EgressPolicy grants are added to it. The
console needs to add nothing for the Model URL (neither in the EgressPolicy nor elsewhere); 06 §4's
gateway-only EgressPolicy is correct as specified. Other origins are denied. Side facts that the
docs do not yet reflect: the base set also contains `https://api.anthropic.com:443` for every
Anthropic Model, the kagent A2A origin and the OTel endpoint; and the model origin is reachable by
the agent's tool code with the key injected regardless of the header value sent.

## Can now be written

* **06 GAP-17 / V-13 / I-06-9 (V-13 part)**: resolved — model origin is part of the compiled revision
  base, EgressPolicy grants are a union on top (evidence above). §3.6 row "`connectionRefs`…":
  "Omitted if the Worker has no Connections … (deny-all except the model origin…)" should read
  "except the base set kagent compiles: Model `baseUrl` origin, `https://api.anthropic.com:443` for
  Anthropic Models, the kagent A2A origin and the OTel endpoint". §3.2 `spec.baseUrl` row: drop "together
  with `egressPolicyRefs`: GAP-17 / V-13" as an unknown.
* **04 §9 (inference bullet, line ~970)**: confirmed as written; remove the "06 GAP-17/V-13" unknown.
  **04 §-security table / T-05**: residual risk "allowed APIs can be abused" now concrete: tool code
  can call the Model origin with the Worker's key injected by Substrate, and can reach
  `api.anthropic.com` without a key even if the Model points elsewhere. **04 §9.5** platform
  prerequisites: add the Substrate `credentialProvider.namespacePolicies` grant for `<runtime-ns>`
  (failure symptom: `403 actor egress policy denied` on every model call).
* **FR-053 / FR-058 / A-30** decision "how inference egress is allowed for Workers with
  Connections": nothing to add; kagent allows it from the ModelConfig.
* **07 IT-EGW-17** (unblock): Worker with zero Connections **and** a Worker with ≥ 1 Connection
  (Runtime Agent with `egressPolicyRefs`) call `stub-llm` (Model `baseUrl` = stub-llm, Anthropic
  mode): expected task COMPLETED with stub-llm's scripted answer; stub-llm records `POST /v1/messages`
  with `x-api-key` = the Model credential's value (match by hash); an arbitrary origin from the same
  agent is denied (no record at the origin). (OpenAI mode post-MVP, 00 §21.8.)
* **07 IT-RAG-07** expected text: "no EgressPolicy and no `egressPolicyRefs`" stays; its GAP-17
  reference is resolved (base set as above).
* **08 AC-MODEL-07**: unblocked by the same fact (Model reachable regardless of Connections).

## Still open

* namespacePolicies failure not reproduced in this spike (needs a shared-platform change); the
  identical 403 text for both causes is reported by the env area only.
* `baseUrl` over HTTPS with a private CA (Substrate's egress MITM must trust it) — not tested
  (stub-llm is HTTP; the real case used the public provider default).
* An EgressPolicy that names the Model origin with a different credential would be a conflict
  (`EgressGrantConflict`, per kagent docs); the console never generates that (06 §4), not tested.
* Whether the always-present `https://api.anthropic.com:443` (and the model-origin key injection
  for tool code) is acceptable is an owner decision for the threat model (04 T-05); kagent offers no
  switch for it in v1.1.0-beta1 as far as the source shows.
* Credential rotation latency (Substrate cache up to 5 min per kagent docs) is SP-07's.
