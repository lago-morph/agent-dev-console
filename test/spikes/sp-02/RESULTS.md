# SP-02 results: kagent EgressPolicy and the `X-ADC-Gateway-Token` placeholder (V-3)

Bead adc-6qj.5 · date 2026-12-12 · cluster `agent-dev-console-dev` · re-run: `./run.sh` (cleanup: `./run.sh cleanup`)

## Versions (`kubectl get deploy -o jsonpath=…image`)

| Component | Image |
|---|---|
| kagent controller | `ghcr.io/kagent-dev/kagent/controller:1.1.0-beta1` (CRDs `api.kagent.dev/v1alpha3`) |
| Agent runtime (harness `adc-kagent`, Go ADK) | `ghcr.io/kagent-dev/kagent/golang-adk@sha256:58a4d150…` on `ateworker-gvisor:v1.1.0-rc.1` |
| Substrate | `ateapi`/`atecontroller`/`ate-idp-server`/`kubernetes-secrets` (credential provider) `v1.1.0-rc.1`; **egress/router = `cr.agentgateway.dev/agentgateway:v1.7.0`** (`atenet-egress`, `atenet-router`) |
| agentgateway (own Gateway `sp02-egress`) | controller + proxy `v1.8.1` |

## Setup (manifests in this directory)

* `gateway.yaml` — namespace `spike-sp02`: `AgentgatewayParameters sp02-clusterip`, Gateway `sp02-egress`
  (ClusterIP :8080, like `adc-egress`), `AgentgatewayBackend sp02-echo` → `echo-origin:443` with
  private-CA TLS, and two routes:
  * `/c/sp02-raw/echo/…` — **diagnostic**: no strip, no api-key check, no credential, so
    echo-origin records exactly what arrived at the Gateway in `X-ADC-Gateway-Token`;
  * `/c/sp02-full/echo/…` — **06 shape** (§2.3/§2.4/§3.4): `URLRewrite ReplacePrefixMatch`,
    `RequestHeaderModifier remove X-ADC-Gateway-Token`, `apiKeyAuthentication` (header
    `X-ADC-Gateway-Token`, Secret `sp02-gwkeys` key `sp02-a` = the agent's token), backend auth
    `Authorization: Bearer <CRED>` from Secret `sp02-cred`.
* `kagent.yaml` — `adc-runtime`: `EgressPolicy sp02-egress` exactly as 06 §4 (origin
  `http://sp02-egress.spike-sp02.svc.cluster.local:8080`, `authentication{header:
  X-ADC-Gateway-Token, prefix: "", secretKeyRef{sp02-gw-token, token}}`), `ModelConfig sp02-stub`
  (stub-llm), `Agent sp02-a` (shared Harness `adc-kagent`, `egressPolicyRefs: [sp02-egress]`).
* The agent's HTTP calls are made by its built-in `bash` tool, driven by stub-llm `#script:sh`
  (busybox `wget`/`nc`, `git`). run.sh generates a fresh 256-bit token and canary per run and
  prints records with them replaced by `<GW-TOKEN>` / `<CRED>`.

Agent status: `Accepted ResolvedRefs Compatible Ready EgressPoliciesApplied=True (Applied)`.

## Questions → observed facts

| # | Request the agent sends (to the EgressPolicy origin unless noted) | What arrives at the Gateway / origin | Agent sees |
|---|---|---|---|
| r1 | `X-ADC-Gateway-Token: kagent-credential-injected` | header = **the agent's token** | 200 |
| r2 | no header | **no** `X-ADC-Gateway-Token` (nothing added) | 200 on raw route |
| r3 | `X-ADC-Gateway-Token: agent-chosen-value` | header = **the agent's token** (value replaced) | 200 |
| r4 | lower-case `x-adc-gateway-token: kagent-credential-injected` | the agent's token (name case-insensitive) | 200 |
| r5 | header twice (`kagent-credential-injected`, `second-value`) | **one** header = the agent's token | 200 |
| x1 | header with empty value (`X-ADC-Gateway-Token:`) | the agent's token | 200 |
| g1 | `git -c http.extraHeader="X-ADC-Gateway-Token: kagent-credential-injected" ls-remote …` | the agent's token (on `info/refs?service=git-upload-pack`) | — |
| f1 | 06 route, placeholder | origin: **no** `X-ADC-Gateway-Token`, `Authorization: Bearer <CRED>` | 200 |
| f2 | 06 route, no header | nothing at origin | **401** (agentgateway `authentication failed`) |
| f3 | 06 route, non-placeholder value | origin: `Authorization: Bearer <CRED>` (token was injected) | 200 |
| f4 | 06 route, placeholder + own `Authorization: Bearer attacker` | origin: `Authorization: Bearer <CRED>` only | 200 |
| b1/b2 | `http(s)://echo-origin.adc-stubs.svc.cluster.local/…` (not in policy) | nothing | `wget: bad address` (name not resolvable) |
| b3/x4 | Gateway via `sp02-egress.spike-sp02.svc:8080` (short name ≠ policy origin) | nothing | **403** `actor egress policy denied` |
| b4 | `http://10.0.0.1:8080/` (IP literal) | nothing | 403 |
| x2 | TCP to the Gateway's ClusterIP, `Host:` = policy origin | the agent's token | 200 |
| x3 | TCP to **echo-origin's pod IP**:8080, `Host:` = policy origin | nothing at echo-origin; request landed on **the Gateway** | 404 `route not found` (agentgateway) |
| v1 | `env`; files under `/run/kagent` | token in **none** (0 occurrences); `ANTHROPIC_API_KEY=kagent-credential-injected` (placeholder); files: `egress/trust-bundle.pem`, `identity/name` | — |

Evidence: trimmed output of `PORT=18314 ./run.sh` (2026-12-12 04:3x UTC), verdict lines:

```
PASS r1: placeholder value -> gateway receives the agent's token (got: <GW-TOKEN>)
PASS r2: no header -> nothing injected, gateway receives no X-ADC-Gateway-Token (got: <absent>)
OBSERVED r3: non-placeholder value -> gateway receives: <GW-TOKEN>
OBSERVED r4: lower-case header name with placeholder -> gateway receives: <GW-TOKEN>
OBSERVED r5: header twice (placeholder, second-value) -> gateway receives: <GW-TOKEN>
PASS f1: 06 shape with placeholder -> 200 at origin, header stripped, Authorization: Bearer <CRED>
PASS f2: 06 shape without header -> 401 at the gateway, no origin record
OBSERVED f3: 06 shape with non-placeholder value -> agent saw: HTTP/1.1 200 OK Server; origin records: 1
PASS f4: agent's own Authorization replaced by the Connection credential
PASS b1: not reachable (no origin record); agent saw: wget: bad address 'echo-origin.adc-stubs.svc.cluster.local' exit=1
PASS b2: not reachable (no origin record); agent saw: wget: bad address 'echo-origin.adc-stubs.svc.cluster.local' exit=1
PASS b3: not reachable (no origin record); agent saw: HTTP/1.1 403 Forbidden ...
PASS b4: not reachable (no origin record); agent saw: HTTP/1.1 403 Forbidden ...
PASS g1: git http.extraHeader placeholder -> gateway receives the token (got: <GW-TOKEN>)
OBSERVED x1: empty header value -> gateway receives: <GW-TOKEN>
OBSERVED x2: TCP to the Gateway's ClusterIP, Host = allowed origin -> gateway receives: <GW-TOKEN>
PASS x3: TCP to echo-origin's pod IP:8080 with Host = allowed origin -> no origin record; agent saw: HTTP/1.1 404 Not Found / route not found
PASS x4: short Service name (not the EgressPolicy origin) -> denied; body: HTTP/1.1 403 Forbidden actor egress policy denied
PASS v1: token not in agent env nor in /run/kagent files
```

Example records (r1, r2, f1):

```
{"target":"/sp02-raw/sp02-r1-…","headers":[["x-adc-gateway-token","<GW-TOKEN>"],["user-agent","Wget"],["accept","*/*"],["host","echo-origin.adc-stubs.svc.cluster.local"]]}
{"target":"/sp02-raw/sp02-r2-…","headers":[["accept","*/*"],["user-agent","Wget"],["host","echo-origin.adc-stubs.svc.cluster.local"]]}
{"target":"/sp02-full/sp02-f1-…","headers":[["accept","*/*"],["user-agent","Wget"],["authorization","Bearer <CRED>"],["host","echo-origin.adc-stubs.svc.cluster.local"]]}
```

Other observations:

* Plain-HTTP in-cluster origin works with authentication (no mesh here; the docs' "secured by a
  service mesh" is advice, not enforced).
* A changed `sp02-gw-token` value (run.sh rotates it each run) was injected within ~25 s in
  every run (kagent docs: gateway cache up to 5 min; not measured precisely).
* **The harness image has no `curl`** (`bash: curl: command not found`); it has bash, busybox
  (`wget`, `nc`), git. Relevant to the 06 §5.2 prompt text "Use curl for HTTP requests (jq is
  available)" — that holds only once the project's own harness image (§5.2.1) ships curl/jq.
* The credential provider grant `{atespace: adc-runtime, allowedNamespaces: [adc-runtime]}`
  (platform-facts) is what lets Substrate read `sp02-gw-token`; nothing else had to change.
  `secretKeyRef` is same-namespace only, so the token Secret must live in the runtime namespace
  (06 §2.4 item 2 already says so).

## Conclusion

* **Placeholder contract (V-3) confirmed, and it is looser than 06 assumes:** for a destination
  with `authentication{header: X-ADC-Gateway-Token, prefix: ""}`, Substrate's egress gateway
  **replaces any value** of that header (placeholder, arbitrary, empty; any name case; duplicates
  collapse to one) with the token, and **adds nothing when the header is absent**. The value
  `kagent-credential-injected` is a convention, not a check.
* **The agent cannot override or choose its gateway token** on the policy origin, and it never
  sees it (not in env, files, or responses as long as the Gateway strips it before the origin —
  06 §2.4 item 4; the raw route shows an origin *would* get it without the strip).
* Requests without the header reach the Gateway with no token → the 06-shaped route answers
  **401** (agentgateway `apiKeyAuthentication`); with the header (any value) → 200 and the
  Connection credential replaces any agent-supplied `Authorization`.
* **Bypass is blocked by Substrate**, not by agentgateway: non-granted hostnames do not resolve
  (`bad address`); a non-exact spelling of the gateway origin (`…svc:8080`), IP literals →
  `403 actor egress policy denied`; Substrate routes by the `Host` header (a TCP connection to
  another IP with the allowed `Host` still ends at the Gateway), so the only reachable
  destination with the token is the exact origin.

## Can now be written

* **06 §2.4 item 2 / V-3**: replace "VERIFY V-3" with: the gateway replaces whatever value the
  client sends in `X-ADC-Gateway-Token` (case-insensitive; one header results) and adds nothing
  if the header is missing; the placeholder `kagent-credential-injected` is a convention. 06 §4
  manifest is correct as written (kagent v1.1.0-beta1, `EgressPoliciesApplied=True`).
* **06 §5.2 generated prompt text**: keep "Send the header `X-ADC-Gateway-Token:
  kagent-credential-injected` on every request"; add that the base URL must be used exactly as
  given (full `…svc.cluster.local:8080` name; short names are denied with 403 `actor egress
  policy denied`); a missing header yields 401 from the gateway. The git template's
  `http.extraHeader` works as written.
* **04 D-Q-03 (per-agent gateway authorization)**: the agent side holds — each agent can present
  only its own token, cannot spoof another's, cannot reach the origin directly. (Gateway-side key
  layout is SP-01's.)
* **R-01**: no weakening from the kagent side. **R-02**: residual risk is only "agent forgets the
  header" → deterministic 401, observable; a wrong value is harmless (it is overwritten).
* **07 IT-EGW-15** expected result: direct call to `https://echo-b.test/` (any non-granted host)
  → fails in the agent (DNS `bad address` or 403 `actor egress policy denied`), no echo-origin
  record; call to the egress base URL with the placeholder → token injected, 200 and Connection
  credential at origin; without the header → 401, no record; with any other value → same as the
  placeholder. **FR-106 / AC-EGRESS-07**: the agent-side half (injection, no override, no
  visibility) is unblocked; the gateway-side per-Connection authorization still depends on SP-01.

## Still open

* Whether the token is applied when the same origin is also inferred from a model/MCP binding
  with a conflicting credential (`EgressGrantConflict`) — not relevant to 06's design (gateway
  origin is never a model origin), not tested.
* Exact rotation latency (≤ 5 min per kagent docs; ~25 s observed) — gateway-token rotation is
  withdrawn (r7) anyway.
* curl/jq in the harness image: depends on the project's harness image (06 §5.2.1, SP-21?).
