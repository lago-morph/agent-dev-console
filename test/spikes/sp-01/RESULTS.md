# SP-01 results: agentgateway `apiKeyAuthentication` per HTTPRoute (per-agent gateway keys)

Bead adc-6qj.4 · `06` GAP-07, V-4 · `09` §B SP-01 · `07` §6 · run 2026-12-12 (UTC 04:11) on kind
`agent-dev-console-dev`.

## Versions

```
$ kubectl -n agentgateway-system get deploy -o jsonpath=...images
agentgateway cr.agentgateway.dev/controller:v1.8.1
(data plane of the spike Gateway / adc-egress) cr.agentgateway.dev/agentgateway:v1.8.1
Gateway API v1.7.0 standard; CRD agentgatewaypolicies.agentgateway.dev v1alpha1
```

## Setup (own Gateway, shape of `06` §2.2 / §3.4)

`manifests/`: namespace `spike-sp01`, `AgentgatewayParameters sp01-clusterip` (copy of
`adc-system/adc-clusterip`), `Gateway sp01-egress` (listener `http` :8080, routes from Same).
Three "Connections" `conn-a`, `conn-b`, `conn-c`, each one origin `echo` = `AgentgatewayBackend`
→ `echo-origin.adc-stubs.svc:443`, TLS with SNI `echo-{a,b,c}.test` and CA ConfigMap
`sp01-private-ca` (copied from `adc-system/adc-private-ca`); `HTTPRoute sp01-conn-<x>-echo`
with one rule `all` (PathPrefix `/c/conn-<x>/echo`, `URLRewrite` hostname + `ReplacePrefixMatch /`,
`RequestHeaderModifier remove [X-ADC-Gateway-Token]` — not on conn-c), and
`AgentgatewayPolicy sp01-conn-<x>-echo-access` targeting the whole HTTPRoute:

```yaml
traffic:
  apiKeyAuthentication:
    secretRef: {name: sp01-gwkeys-conn-a}            # layout A (conn-a, conn-c)
    # secretSelector: {matchLabels: {sp01.adc.dev/conn-b: allowed}}   # layout B (conn-b)
    location: {header: {name: X-ADC-Gateway-Token}}  # no prefix
```

conn-a additionally has `AgentgatewayPolicy sp01-conn-a-echo-cred` (`backend.auth.secretRef
{name: sp01-cred-conn-a, key: value}`, `location.header {name: Authorization, prefix: "Bearer "}`),
i.e. the access + credential policy pair of `06` §3.4 on the same route. Client: `curl` from
`adc-stubs/a2a-caller`; origin view: echo-origin records (`/_requests`), matched by a per-run
marker in the path. `run.sh` regenerates all tokens (`openssl rand -hex 32`) on every run and
never prints them; it deletes the namespace at the end (`KEEP=1` keeps it).

Full output: `run-output-2026-12-12.txt` (25 PASS, 0 FAIL, 4 OBSERVED).

## Questions → observed facts

| # | Question | Observed | Evidence (run.sh case) |
|---|---|---|---|
| 1 | Does `apiKeyAuthentication` attached per HTTPRoute authenticate per-agent keys from a referenced Secret? | **Yes.** Every listed key → 200; anything else → 401, request not forwarded. Policy status `Accepted=True(Valid), Attached=True`. | C1, C4a–g, C5c |
| 2 | Secret layout A (`06` §2.4 as written): one Secret per Connection, **one data entry per agent** (entry name = agent id, value = token) via `secretRef`? | **Accepted.** Entry name is a free identifier (not matched: sending `agent-alpha` → 401). | C1 alpha/beta, C4g |
| 3 | Layout B: one Secret per agent? | **Also accepted**, via `secretSelector.matchLabels` (not `secretRef`, which takes exactly one Secret): a per-agent Secret is used by a route iff it carries the route's label (`<label>=allowed` per Connection). Unlabelled agent Secret → 401. | C5a, C5b, C7 |
| 4 | Value formats in a Secret entry | Plain string token ✔; JSON `{"key": "...", "metadata": {...}}` ✔; JSON `{"keyHash": "sha256:<hex of sha256(token)>"}` ✔ (sending the hash itself → 401). CRD: `configMapSelector` also exists but only with `keyHash`. | C1 gamma/delta, C4f |
| 5 | `location` shape | `location: {header: {name: X-ADC-Gateway-Token}}` (no prefix) works; exactly one of `header{name,prefix}`/`queryParameter{name}`/`cookie{name}`/`expression` (CEL). Omitted → `Authorization: Bearer`. Header name case-insensitive. With no prefix, `X-ADC-Gateway-Token: Bearer <token>` → 401 (the whole value is the key). Key in `Authorization: Bearer` instead → 401. | C4c–e, C4i, `kubectl explain` |
| 6 | Wrong / missing key responses | HTTP **401**, body `authentication failed` (identical for missing, empty, wrong, prefixed, hash, unlisted agent). Gateway log: `error="api key authentication failure: no API Key found" reason=APIKeyAuth`. Origin never sees the request. Unmatched path → 404. | C4a–h, log lines |
| 7 | Is the key header stripped before the origin? | **Yes, by `apiKeyAuthentication` itself**: on conn-c (no `RequestHeaderModifier`) the origin's headers were `accept, user-agent, host` only. With the remove filter (conn-a) also absent. The `06` §2.4 step-4 filter is harmless but redundant. | C2, C6 |
| 8 | Do access policy and Connection credential policy coexist on one route? | Yes: origin received `Authorization: Bearer <cred>` (the Connection credential, 22 chars) and no gateway token. | C3 |
| 9 | Attach / detach without restart (IT-EGW-07) | Layout A: adding a data entry → accepted in ~0.3 s; removing one → 401 in ~0.3 s. Layout B: labelling a Secret → accepted in ~0.3 s. Same gateway pod, restartCount 0. | C7, C8a, C8b, C12 |
| 10 | Key rotation (Secret value changed; overlaps SP-07) | New value accepted after ~0.3 s; old value 401 right after; no restart. | C9a, C9b, C12 |
| 11 | Referenced Secret missing | **Fail closed**: valid key → 401; policy `Accepted=True, reason PartiallyValid, message "secret spike-sp01/sp01-gwkeys-conn-c not found"`. Recreating it → accepted again in ~0.3 s. | C10a, C10b |
| 12 | Access policy missing | **Fail open**: once the `AgentgatewayPolicy` is deleted, a request **without any key** → 200 on that route (~0.3 s). | C11 |
| 13 | Side finding: `backend.auth.secretRef` without `key` | Defaults to the Secret key `Authorization`; if absent the policy is `PartiallyValid` ("missing Authorization value") and the gateway still forwards, injecting `Authorization: Bearer ` with an **empty** value (first run, before adding `key: value`). | first run, policy status |

Gateway-side change latency in all cases ≤ 0.4 s, far inside `07` `Tc_route` = 15 s.

## Conclusion

Per-agent gateway-key authorization works **as designed in `06` §2.4** on agentgateway v1.8.1:
`AgentgatewayPolicy <c>-<o>-access` → `traffic.apiKeyAuthentication {secretRef: {name:
adc-gwkeys-<c>}, location: {header: {name: X-ADC-Gateway-Token}}}` targeting the HTTPRoute, with
`adc-gwkeys-<c>` holding one entry per Runtime Agent (`<a>: <token>` as plain string). Key
changes (attach, detach, rotation) apply live without restart. V-4 is answered; GAP-07's
gateway half is closed (the agent half, V-3 placeholder injection, is SP-02). R-01 does not
materialise for the gateway side.

## Can now be written

* `06` V-4 / GAP-07 (gateway side) / I-06-9 (V-4 part): Secret layout = one Secret per
  Connection, data entry name = Runtime Agent id, value = token (plain string; JSON `key`/
  `keyHash` also accepted); `location: {header: {name: X-ADC-Gateway-Token}}` (no `prefix`);
  `secretRef` has no `key` field (whole Secret = key set). `06` §2.4 step 4: the strip is done by
  `apiKeyAuthentication`; the `RequestHeaderModifier remove` may stay as defence in depth or be
  dropped (owner/designer choice; both observed to work).
* `04` D-Q-03: decided as `06` §2.4 (layout A, `secretRef`). Layout B (`secretSelector` per
  Connection label on per-agent Secrets) is a working alternative if one Secret per agent is
  preferred — no change needed unless wanted.
* `04` R-01: closed for the gateway side (still depends on SP-02 for the injection side).
* `07` IT-EGW-06 expected results: other agent's token / no token / random token / deleted
  agent's token (key removed) → **401** body `authentication failed`, request not at the origin;
  attached agent's token → 2xx from origin without `X-ADC-Gateway-Token`.
* `07` IT-EGW-07: attach (add entry) → accepted, detach (remove entry) → 401, both within
  `Tc_route` (observed ≤ 0.4 s), no gateway restart.
* `08` AC-EGRESS-07 / `02` FR-106 can cite the same facts.
* `06` GAP-20 / SP-07 (gateway part only): agentgateway picks up changed `apiKeyAuthentication`
  Secret data live (~0.3 s).

## Still open / for the owner

* **Ordering hazard (row 12, case C11):** an HTTPRoute without its access policy is open to any in-cluster
  caller. The adapter must create the `-access` policy (and its Secret) before or with the
  HTTPRoute and delete the HTTPRoute before or with the policy. A missing Secret fails closed;
  a missing policy fails open. Whether to rely on ordering or add a gateway-wide default (e.g. a
  Gateway-level policy) is a design decision — not designed here.
* `backend.auth` with a wrong `key` injects an empty `Bearer ` instead of failing (row 13): the
  adapter must always set `secretRef.key: value` (06 §3.4 already says key `value`; the
  generated manifest must carry it explicitly).
* The 401 body/log does not name the agent; whether access logs can record the matched key id
  (`apiKey` metadata in CEL/log fields) was not tested.
* V-3 (kagent placeholder injection of `X-ADC-Gateway-Token`) — SP-02. End-to-end with a real
  ESO-materialised `adc-gwkeys-<c>` was not exercised (Secrets were created directly; ESO
  writes an ordinary Secret, so no difference expected — SP-07 covers ESO refresh timing).
