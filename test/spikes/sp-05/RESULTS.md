# SP-05 results: kagent trusted-proxy identity through agentgateway's a2a backend

Bead adc-6qj.7 · 06 V-9, V-10, GAP-18 · 09 B-04, R-03 · 07 §6 row SP-05 · date 2026-12-12 (cluster time)
Cluster `agent-dev-console-dev` (kind). Namespace `spike-sp05` plays `<console-ns>`: own Gateway
`sp05-ingress` (adc-ingress shape: class agentgateway, ClusterIP via `AgentgatewayParameters
sp05-clusterip`, listener http:8080, routes from Same), `AgentgatewayBackend sp05-kagent-a2a`
(`a2a: {host: kagent-controller.kagent.svc.cluster.local, port: 8083}` = `adc-kagent-a2a`),
`HTTPRoute sp05-a-inbound` in the 06 §6.3 shape (rules `ep-e1`, `ep-e2`, POST,
`URLRewrite ReplaceFullPath /agents/adc-runtime/sp05-a`) + `AgentgatewayPolicy
sp05-a-inbound-rewrite` (`:path` set, SP-36). Extra, outside the design: a GET card rule
(`sp05-a-card`) and a same-shape route to `agent-recorder` through an a2a backend
(`sp05-recorder-a2a`) to see the forwarded headers byte for byte. Agent `adc-runtime/sp05-a` on
stub-llm (no real LLM call). JWTs are minted in `run.sh` with a throwaway HMAC key.

Re-run: `test/spikes/sp-05/run.sh` (51 PASS, 0 FAIL, 10 OBSERVED, `run-output.txt`; idempotent;
deletes everything at the end unless `KEEP=1`; `run.sh cleanup` only deletes).

## Versions

```
agentgateway=cr.agentgateway.dev/controller:v1.8.1   (dataplane agentgateway:v1.8.1)
kagent-controller=ghcr.io/kagent-dev/kagent/controller:1.1.0-beta1
kagent config server.auth: {mode: trusted-proxy}   (no userIdClaim -> "sub"; no serviceAccount authority)
```
Source read for the "why": kagent tag v1.1.0-beta1 (commit 17c07e5),
`go/core/internal/httpserver/auth/proxy_authn.go`, `authn.go:68-78`, `pkg/auth/credential.go:12-14`,
`internal/runtimeauth/provider.go:30-81`, `internal/a2agateway/http.go:69-86`.

## Questions → facts

### Q1 (V-9) Header and JWT claims kagent trusted-proxy accepts

**Header:** exactly one `Authorization` header, value `Bearer <JWT>` (prefix case-sensitive:
`bearer ` → 401; two `Authorization` headers → 401; Basic → 401). No other header carries identity.

**What kagent checks (and nothing else):**

| Claim / part | kagent behaviour | Cases |
|---|---|---|
| JWT syntax | three base64url segments, JSON header/payload; **signature not verified**, but the signature segment must still be valid base64url | N2 `not-a-jwt` → 401; N12b non-base64 sig → 401; N13 random sig → 200; N14 `alg: none` empty sig → 200; N19 `RS256` + unknown `kid` → 200 |
| `sub` (`userIdClaim`, default) | must be a non-empty **string** | N5 missing → 401; N6 `""` → 401; N7 numeric → 401 |
| `exp` | optional; if present must be a JSON number in the future | N3 past → 401; N4 string → 401; N15 absent → 200 |
| `iss` | optional, not validated, but **part of the principal** | V2 |
| `aud`, `nbf`, `iat`, `kid`, `jti`, `groups`, any other | ignored | N16 wrong aud, N17 future nbf, N18 future iat → 200; A3 |
| `iss == https://idp.ate-system.svc` (Substrate actor issuer) or a claim `actor.ate.dev` | request is routed to the Substrate actor verifier (real signature check) and fails | N11 → 401 |
| `kubernetes.io` claim | ignored while `config.server.auth.serviceAccount` is unset (this install) | N12 → 200 |

`groups` is not used for authorisation in trusted-proxy mode (no RBAC on claims in the A2A path).
The proposed claim set `{iss, sub: "endpoint:<e>", aud, iat, exp, kid}` works (A1).

### Q2 Do header and JWT pass agentgateway's a2a backend unchanged?

Yes. Through `sp05-ingress` → a2a backend the recorder saw the `authorization` value **byte for
byte** (H2) and every other caller header too: `x-user-id`, `x-share-token`, `x-agent-name`,
`x-forwarded-user` arrive unchanged (H3). agentgateway strips nothing identity-related; header
names arrive lower-case; a duplicated `Authorization` stays two headers (H6, so kagent answers
401, N10); `traceparent` keeps the trace id, the parent span id becomes agentgateway's (H4); `host`
= backend host. The same JWT used via the Gateway and directly on `:8083` gives the same principal (A2).
The access log does not record identity (L1: `protocol=a2a a2a.method=GetTask …`).

### Q3 Principal kagent records; visibility per caller

**Principal ID = `base64url("trusted-proxy:" + iss) + "." + base64url(sub)`** (opaque), e.g.
`iss=adc-inbound-proxy, sub=endpoint:e1` →
`dHJ1c3RlZC1wcm94eTphZGMtaW5ib3VuZC1wcm94eQ.ZW5kcG9pbnQ6ZTE`.

* It is stored as the session creator (DB row `kagent.session` contains the principal id, not the
  raw `sub`, not `groups`; P2) and appears as span attribute **`user.id`** on the runtime's
  `invoke_agent`, `invoke_workflow`, `a2a.request`, `generate_content` spans, next to `gen_ai.conversation.id` (P1).
* Visibility is by principal: another `sub` (V1) or the **same `sub` with another `iss`** (V2)
  get `GetTask` → JSON-RPC `-32001 task not found` (HTTP 200); `ListTasks` lists only the
  caller's tasks (V3/V4); `SendMessage` into another principal's `contextId` → `-32001` (V5);
  `CancelTask` → `-32001` (V6). The same principal with different other claims (no aud/groups,
  other exp) continues its own session (A3, V7).
* The route / Endpoint path is not part of the principal: the same JWT via rule `ep-e2` sees
  e1's task (A4). The principal sees its task only on the owning Agent's URL: on another
  Agent's URL → `-31403 "context does not belong to this Agent"` (A5).

### Q4 Missing / invalid JWT, spoofed headers

* Every authentication failure is **HTTP 401, body `Unauthorized` (text/plain)**, both directly
  and through the a2a backend on POST (N1–N11; agentgateway passes kagent's 401 through).
* Spoofing: `X-User-Id` (header) and `user_id` (query, direct) are ignored — without a JWT 401
  (S1); with e2's JWT the caller stays e2 (S2, S3). `X-Agent-Name`, `X-Forwarded-User`,
  `X-Remote-User` have no effect (S5). A random `X-Share-Token` → **403 Forbidden** (S4); a
  valid share token is kagent's mechanism to grant another principal access to a session (not
  tested further).
* **A caller that reaches kagent or the Gateway without the proxy can forge any principal**: an
  unsigned `alg: none` JWT with `sub: endpoint:e1` is accepted as e1 (S6). R-03 is confirmed;
  only the NetworkPolicy and the proxy's header stripping protect it.

### Q5 Agent card through the a2a backend (SP-16 note)

* With a valid JWT (`GET` rule, `ReplacePrefixMatch`): 200; the a2a backend **rewrites the
  interface URLs** to `<scheme>://<Host>/<path as received>`:
  `http://sp05-ingress.spike-sp05.svc.cluster.local:8080/card/sp05-a` (and `…/card/sp05-a/`);
  with `Host: agents.example.test` + `X-Forwarded-Proto: https` →
  `https://agents.example.test/card/sp05-a` (C1, C3). Direct: kagent's own URLs (C2).
* The card also needs the JWT: without one kagent answers 401 text/plain, which the a2a backend
  turns into **503 `internal error`** (C4; direct 401, C4-direct). Same for an expired JWT (C5)
  and for kagent's 403 on a bogus `X-Share-Token` (C6).
* On the 06 §6.3 POST-only rule a GET returns 404 (C7), as designed (A-39).

### Q6 (V-10) kagent A2A Service

Confirmed (also SP-16): `kagent-controller.kagent.svc.cluster.local:8083`, path
`/agents/<ns>/<name>`; reached by the a2a backend by hostname, no ReferenceGrant.

## Conclusion

kagent v1.1.0-beta1 trusted-proxy mode reads **only `Authorization: Bearer <JWT>`** (single
header, exact `Bearer ` prefix), decodes the JWT without verifying the signature, requires a
non-empty string `sub`, rejects a past or non-numeric `exp`, ignores `aud`/`nbf`/`iat`/`kid`/
`groups`, and records the principal `b64url("trusted-proxy:"+iss).b64url(sub)`. agentgateway's
a2a backend forwards the header unchanged and strips nothing else either. Tasks and sessions are
private to the principal (iss + sub). The 04 design (proxy mints `sub: endpoint:<e>`, header
`Authorization`) works as written, with two constraints the proxy must keep: a constant `iss`
(changing it orphans all existing sessions/tasks) and an `exp` (kagent enforces it; the
`signingKey`/`kid`/`aud` have no effect on kagent).

## Can now be written

* **06 V-9 / GAP-18 → resolved.** §6.1 `inbound.proxy.identityHeader: Authorization` (value
  `Bearer <JWT>`), and it should be fixed, not configurable: kagent reads no other header. §6.4:
  "kagent requires a single `Authorization: Bearer` header; claims used: `sub` (string, non-empty,
  = principal subject), `iss` (part of the principal), `exp` (number, enforced if present);
  signature, `aud`, `nbf`, `iat`, `kid` not checked. Principal id = `b64url("trusted-proxy:"+iss)
  "." b64url(sub)`; tasks/sessions are visible only to that principal". `iss` must not be
  `https://idp.ate-system.svc` and the JWT must not carry `actor.ate.dev`.
* **04 §3.17 step 5 / §9.1:** `identityHeader: Authorization` (drop VERIFY V-9); the minted JWT
  = `{iss: <fixed proxy issuer>, sub: "endpoint:<e>", exp: now+ttl}` (+ `iat`, `aud`, `kid`
  optional, informational). Add: the issuer is a constant (part of the principal; changing it
  hides existing sessions); the proxy must **remove** any incoming `Authorization` (all
  occurrences) **and `X-Share-Token`**, `X-User-Id`, and send exactly one `Authorization`
  (a second one makes kagent answer 401). The signing key buys nothing against kagent (R-03);
  keep it only if another consumer verifies.
* **04 R-03:** confirmed by test (S6: unsigned forged JWT accepted). Mitigation stays the
  NetworkPolicy; add `X-Share-Token` to the proxy's strip list.
* **04 §10.3 SP-05 row / 09 B-04 / 06 V-10:** resolved (`kagent-controller.kagent.svc.cluster.local:8083`).
* **07 IT-IDF-02** expected: header `Authorization: Bearer <jwt>`; payload `sub == "endpoint:<e>"`
  (string), `iss ==` the configured constant, numeric `exp` within ttl; one header only.
* **07 IT-PROXY-23** (T3): forged `Authorization` JWT (`sub: endpoint:other`) + `X-User-Id` on a
  bearer Endpoint → task created under `endpoint:<e>` (check `user.id` span attribute =
  `b64url("trusted-proxy:<iss>").b64url("endpoint:<e>")`, or `GetTask` with another Endpoint's
  identity → `-32001`); webhook and open calls likewise get their Endpoint's principal.
* **07 IT-IGW-11** identity part: recorder (variant R, a2a backend) sees exactly one
  `authorization: Bearer <proxy JWT>` (lower-case name), no `x-user-id`, no `x-share-token`,
  trace id of the caller in `traceparent` (parent span id differs).
* **New T3 case candidates (07):** principal isolation — Endpoint e2's identity gets `-32001` on
  e1's task/context and an empty `ListTasks`; auth failure through `adc-ingress` is HTTP 401
  `Unauthorized` (not a JSON-RPC error).
* Agent card (A-39 stays): if cards are ever routed, they need the identity JWT and kagent's
  non-JSON errors become 503; URLs follow `X-Forwarded-Proto` + `Host` + received path.

## Still open

* Valid `X-Share-Token` semantics (session sharing between principals) not exercised; the
  proxy should strip the header regardless — owner to confirm it is never wanted from callers.
* `config.server.auth.serviceAccount` (TokenReview) and a custom `userIdClaim` not tested
  (not enabled on this platform).
* NetworkPolicy enforcement (R-03 mitigation, IT-PROXY-25) not tested here (kind CNI / Calico
  question for the platform).
* Owner decision: keep signing the identity JWT (no effect on kagent) or mint it unsigned
  (`alg: none`), and whether `iss` should be a Helm value (changing it orphans sessions).
