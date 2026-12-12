# SP-34 results: shipped Anthropic fields and `models.commonFields` vs the installed ModelConfig CRD

Date: 2026-12-12 (cluster clock). Bead adc-6qj.25. Scope (r9, `00` §21.10): `models.providers.anthropic.fields[]`
and `models.commonFields` as shipped in `05` §3.2.1 / `04` §9.1; mapping per `06` §3.2.

## Versions

| Component | Version (`kubectl get deploy -o …image`, `evidence/versions.txt`) |
|---|---|
| kagent controller | `ghcr.io/kagent-dev/kagent/controller:1.1.0-beta1` |
| ModelConfig CRD | `modelconfigs.api.kagent.dev`, only version `v1alpha3` (served, storage) |
| Agent runtime (Go ADK) | `ghcr.io/kagent-dev/kagent/golang-adk@sha256:58a4d150…` (Anthropic Go SDK 1.84.0, from the request `user-agent`) |
| Substrate | `v1.1.0-rc.1` (ateworker-gvisor, ateapi, atecontroller); egress gateway `atenet-egress` = agentgateway v1.7.0 |
| Stubs | `stub-llm`, `echo-origin` in `adc-stubs` (spike-env) |

## How to re-run

`test/spikes/sp-34/run.sh` (idempotent; deletes what it created unless `KEEP=1`).
`SKIP_WIRE=1` skips the stub checks, `SKIP_LLM=1` the real Anthropic calls, `MODELS="…"` limits the model matrix.
Objects: namespace `spike-sp34` (ModelConfig `sp34-all-fields`, CRD-only: not watched by kagent); in `adc-runtime`
Secret `sp34-stub-key`, ModelConfig `sp34-stub-all`, Agent `sp34-stub`, ExternalSecret/Secret `sp34-anthropic`,
ModelConfig `sp34-real-all`, Agent `sp34-real`. `a2a-call.sh` sends one A2A `SendMessage` (trusted-proxy JWT, as
in `deploy/dev-cluster/platform/gateway/smoke.sh`). Logs of the runs: `evidence/run-static.log` (A–C),
`evidence/run-wire.log` (D), `evidence/run-real.log` (E); CRD excerpt `evidence/crd-modelconfig-spec-anthropic-common.json`.

## Q1. Does every shipped field exist in the installed CRD with the same type and enum values?

**Yes, all nine, no extra Anthropic field in the CRD.** (`run.sh` section A, `kubectl get crd modelconfigs.api.kagent.dev -o json`)

| Shipped field (chart type) | CRD path (`spec.`) | CRD schema | Verdict |
|---|---|---|---|
| `maxTokens` (integer) | `anthropic.maxTokens` | integer, no min/max | PASS |
| `temperature` (decimal) | `anthropic.temperature` | **string**, no pattern | PASS (decimal written as string, as `06` §3.2 says) |
| `topP` (decimal) | `anthropic.topP` | **string**, no pattern | PASS (as above) |
| `topK` (integer) | `anthropic.topK` | integer, no min/max | PASS |
| `promptCaching` (boolean, default false) | `anthropic.promptCaching` | boolean, default false | PASS |
| `cacheTTL` (enum `5m`,`1h`, default `5m`) | `anthropic.cacheTTL` | string enum `["5m","1h"]`, default `5m` | PASS |
| `stream` (boolean, default true) | `stream` | boolean, default true | PASS |
| `defaultHeaders` (json) | `defaultHeaders` | object, `additionalProperties: {type: string}` | PASS (object of **string** values only) |
| `tls.disableVerify` (boolean, default false) | `tls.disableVerify` | boolean, default false | PASS |
| (`Model.baseUrl`, not a field) | `anthropic.baseUrl` | string | PASS |

```
OBSERVED CRD anthropic.* properties: baseUrl, cacheTTL, maxTokens, promptCaching, temperature, topK, topP
OBSERVED CRD spec-level properties (provider-independent): actorJwt, allowedNamespaces, apiKeySecret, apiKeySecretKey,
         defaultHeaders, model, provider, stream, tls, tokenPassthrough
```
No thinking / effort / stop-sequence / timeout field in `anthropic` (`06` §3.2 note confirmed).

## Q2. What does the API server accept? (section B, `kubectl apply --dry-run=server`, one value each)

* Accepted: `cacheTTL "1h"`, `temperature "0.5"`, and also `temperature "abc"`, `topP "abc"` (no pattern),
  `maxTokens 0`, `maxTokens -1`, `topK -5` (no minimum).
* Rejected: `cacheTTL "10m"` (`Unsupported value: "10m": supported values: "5m", "1h"`); `temperature 0.5` /
  `topP 0.9` as JSON numbers (`must be of type string: "number"`); `maxTokens "64"`, `maxTokens 1.5`;
  `promptCaching "true"`, `stream "false"`, `tls.disableVerify "yes"` (type); `defaultHeaders {X-A: 1}`
  (`must be of type string: "integer"`); `defaultHeaders {X-A: {b: c}}`; `anthropic.thinking`, `anthropic.effort`
  (`strict decoding error: unknown field` — with kubectl's default `--validate=strict`; with `--validate=warn` the
  unknown field is **dropped with a warning only**); an `anthropic` block with `provider: OpenAI` (CEL rule).
* Defaulting: an empty `anthropic: {}` is stored as `{cacheTTL: 5m, promptCaching: false}` and `stream: true`
  is added at spec level. A console that writes only non-empty fields will therefore read back these defaults.

## Q3. One ModelConfig with every shipped field (section C)

`manifests/10-modelconfig-all-fields.yaml` (every field, non-default values: `stream: false`, `defaultHeaders`,
`tls.disableVerify: true`, `maxTokens 64`, `temperature "0.5"`, `topP "0.9"`, `topK 40`, `promptCaching true`,
`cacheTTL "1h"`): server-side dry-run PASS, apply PASS, read-back spec identical (nothing pruned or rewritten).
In `adc-runtime` the same set gives ModelConfig `Accepted=True` ("ModelConfig configuration accepted") and
`ResolvedRefs=True`, and the Agent becomes Ready.

## Q4. Do the fields reach the provider request? (section D, Agent `sp34-stub` → `stub-llm`, which records body and headers)

D1 (all fields set, non-default) — recorded `POST /v1/messages`, `user-agent: Anthropic/Go 1.84.0`:
```
body: {"max_tokens":64,"temperature":0.5,"top_p":0.9,"top_k":40,"stream":null,
       "system_cc":[{"ttl":"1h","type":"ephemeral"}],"last_tool_cc":[{"name":"ask_user","cache_control":{"ttl":"1h","type":"ephemeral"}}],
       "msg_cc":[{"ttl":"1h","type":"ephemeral"}]}
headers: …, x-api-key (hashed), x-sp34-probe, …
```
PASS for each: `maxTokens`→`max_tokens`; `temperature`/`topP` strings → JSON numbers `temperature`/`top_p`;
`topK`→`top_k`; `promptCaching`+`cacheTTL 1h` → `cache_control {type: ephemeral, ttl: 1h}` on the system block,
the last tool and the last message block; `stream: false` → non-streaming request; `defaultHeaders` → HTTP header.

D2 (stream, cacheTTL, maxTokens, sampling fields unset; `promptCaching: true`): streaming request; no
`temperature`/`top_p`/`top_k`; `max_tokens: 8192` (kagent runtime default when `maxTokens` is unset — the request
always carries `max_tokens`); `cache_control: {type: ephemeral}` without `ttl` (= Anthropic's 5-minute default).

D3/D4 `tls.disableVerify` (baseUrl `https://echo-origin…`, certificate from the private CA):
```
OBSERVED tls.disableVerify true  -> echo-origin not reached; runtime: 503 Service Unavailable upstream connection failed;
         atenet-egress: upstream call failed: Connect: invalid peer certificate: UnknownIssuer
OBSERVED tls.disableVerify false -> (identical)
```
The runtime's HTTPS goes to Substrate's egress gateway (`ate-system/atenet-egress`), which opens its own TLS
connection to the origin and verifies it (echo-origin logs `tlsv1 alert unknown ca` from the egress pod's IP).
**`tls.disableVerify` is accepted and stored but does not change upstream certificate verification** under
kagent 1.1 + Substrate; it can at most affect the runtime → egress-gateway hop.

Side fact: inside the gVisor actor `stub-llm.adc-stubs.svc` does not resolve (`lookup … on 169.254.17.1:53: no such
host`); `stub-llm.adc-stubs.svc.cluster.local` works. In-cluster base URLs need the full `.svc.cluster.local` name.

## Q5. Does the real Anthropic API accept the shipped fields? (section E, Agent `sp34-real`, `maxTokens 16`)

Base = every shipped field except the sampling ones, non-default (`maxTokens 16`, `promptCaching true`,
`cacheTTL 1h`, `stream false`, `defaultHeaders`, `tls.disableVerify false`), then each sampling field alone:

| Model id (shipped list) | base | + `temperature "0.5"` | + `topP "0.9"` | + `topK 40` |
|---|---|---|---|---|
| `claude-haiku-5-5` | PASS (`pong`) | 400 `` `temperature` is deprecated for this model. `` | 400 `` `top_p` is deprecated … `` | 400 `` `top_k` is deprecated … `` |
| `claude-sonnet-5-5` | PASS | 400 (same) | 400 (same) | 400 (same) |
| `claude-opus-5-5` | PASS | 400 (same) | 400 (same) | 400 (same) |
| `claude-fable-5-2` | PASS | 400 (same) | 400 (same) | 400 (same) |

A 400 surfaces to the A2A caller only as a FAILED task with text `agent run failed`; the provider message is in the
runtime worker log (`adc-runtime/kagent-default`), and the ModelConfig stays `Accepted=True`.
All four shipped model ids are valid and answer (R-25: model-id half confirmed for the MVP list).

## Conclusion

The installed kagent v1.1.0-beta1 ModelConfig CRD has every shipped Anthropic field and every `commonFields`
entry with matching types, enum values and defaults (decimal = string in the CRD, `defaultHeaders` = string map),
and the runtime puts each of them on the wire. Two of the shipped fields do not work as the docs assume:
`temperature`, `topP`, `topK` are rejected by the Anthropic API for **every** shipped model id, and
`tls.disableVerify` has no effect on upstream certificate checks behind the Substrate egress gateway.

## Can now be written

* **IT-MCAT-06** (07): unblocked. Expected result: for each entry of `models.providers.anthropic.fields[]` and
  `models.commonFields`, the CRD (`v1alpha3`) has `spec.anthropic.<name>` / `spec.<name>` (`.` = nesting) with
  type `integer`→integer, `decimal`→string, `boolean`→boolean, `enum`→string with the same `enum`, `json`→object
  (string values); chart `default`s equal CRD `default`s (`promptCaching` false, `cacheTTL` 5m, `stream` true,
  `tls.disableVerify` false); and no `spec.anthropic` property other than `baseUrl` is missing from the chart.
* **FR-056 / `00` §19.6 Q-53 shipped field set** (02, 04 §9.1, 05 §3.2.1, 06 §3.2): the names, types, enum values
  and defaults as shipped match the CRD; no rename needed. Additions the docs can state as fact:
  `defaultHeaders` values must be strings (the console's `json` type check should require an object of strings,
  else kagent rejects the ModelConfig); decimal fields must be written as YAML/JSON strings; the CRD does not
  range-check `maxTokens`/`topK`/`temperature`/`topP`; an unset `maxTokens` is sent as 8192 by the runtime
  (`06` §3.2 "8192 at runtime" confirmed); unset `cacheTTL` sends no `ttl` (5 m).
* **06 §3.2 commonFields row**: `tls.disableVerify` is stored but does not affect origin verification (Substrate
  egress verifies the origin; an origin with a private CA needs trust at the egress gateway, not this field).
* **R-25** (09): model-id part resolved for the four MVP ids; field-value part materialised (see owner decisions).

## Still open / owner decisions

1. **`temperature`, `topP`, `topK` in the shipped chart:** they exist in the CRD but every shipped model id rejects
   them (400 "deprecated for this model"); a Model that sets any of them makes every Agent run fail. Owner decides
   whether the chart keeps them (for installers listing other models) or drops them from the MVP defaults.
2. **`tls.disableVerify` in `commonFields`:** no observable effect behind Substrate egress; owner decides whether
   it stays offered.
3. Not checked: `defaultHeaders` overriding provider headers (e.g. `anthropic-version`, `x-api-key`); `stream: true`
   vs `false` behaviour differences beyond the request shape; `maxTokens` above a model's limit.
4. Note for the lead: the first manual stub test cleared stub-llm's shared request log once
   (`DELETE /_requests`, ~04:09Z) before this was noticed; `run.sh` never clears it (it matches records by a
   per-run `x-sp34-probe` header).
