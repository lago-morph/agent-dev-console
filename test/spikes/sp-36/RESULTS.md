# SP-36 results (06 V-30; 09 B-32; bead adc-6qj.27)

Date: 2026-12-12. Cluster `agent-dev-console-dev` (kind). Namespace `spike-sp36` (deleted after the run).
Versions: agentgateway controller `cr.agentgateway.dev/controller:v1.8.1`, dataplane
`cr.agentgateway.dev/agentgateway:v1.8.1`; Gateway API v1.7.0 standard.
Files: `manifests.yaml` (own Gateway `sp36-ingress`, ClusterIP via `AgentgatewayParameters
sp36-clusterip`; `AgentgatewayBackend sp36-a2a` = `spec.a2a {host: agent-recorder.adc-stubs.svc.cluster.local, port: 8083}`,
i.e. `adc-kagent-a2a` in install variant R; `HTTPRoute sp36a-inbound` in the 06 §6.3 shape with
rules `ep-e1`…`ep-e7`; policies), `run.sh` (22 PASS, 0 FAIL), `run-output.txt` (last run).

Setup: each rule has `URLRewrite ReplaceFullPath /agents/sp36/urlrw-eN` (except ep-e4); the
policy `:path` literals are **different** from the URLRewrite values (`'/agents/sp36/pol'`,
`'/agents/sp36/pol-e4'`, …) so the recorded target shows which one won. Requests are sent from
`a2a-caller` with `curl --path-as-is`; `agent-recorder` records the raw request target.

## Questions → facts

| # | Question | Observed fact | Evidence (run.sh case: input → recorded target) |
|---|---|---|---|
| 1 | Does `:path` set (CEL string literal, by `sectionName`) replace path **and** query? | **Yes.** Alone it replaces the whole `path?query` with the literal. | c10 (policy only): `/e4/sp36a/x/%2F?b=2&a=1` → `/agents/sp36/pol-e4` |
| 2 | Does URLRewrite `ReplaceFullPath` alone keep the query? | Yes (matches the code reading in 06). | c09: `/e3/sp36a/x/%2F?b=2&a=1` → `/agents/sp36/urlrw-e3?b=2&a=1` |
| 3 | Order policy vs URLRewrite | **Policy transformation first, URLRewrite after.** The policy's CEL sees the original request (`request.path` = `/e5/sp36a/x/%2F`, `request.uri` = `http://sp36-ingress.spike-sp36.svc:8080/e5/sp36a/x/%2F?b=2&a=1`); then `ReplaceFullPath` replaces the path the policy set and keeps whatever query is left. | c11: → `/agents/sp36/urlrw-e5` with headers `x-sp36-seen-path`/`-uri` as quoted; c12: policy literal `'/agents/sp36/pol-e7?k=v'` + URLRewrite → `/agents/sp36/urlrw-e7?k=v` |
| 4 | Result of the 06 §6.3 shape (URLRewrite + policy) | Upstream gets **the URLRewrite path with no query and no `<rest>`**. The policy's path literal is overwritten; its effect is dropping the query. With the 06 values (both `/agents/<runtime-ns>/<a>`) kagent receives exactly `/agents/<runtime-ns>/<a>`. | c01–c06: `/e1/sp36a/x/%2F?b=2&a=1`, `/e1/sp36a`, `/e1/sp36a/`, `/e1/sp36a/a%2Fb/%7Euser/x;y?q=a%20b&q=c&empty=&Z=1`, `/e1/sp36a?`, `/e1/sp36a/tasks/42?x=1&y=2` → all `/agents/sp36/urlrw-e1` |
| 5 | Works with the `a2a` backend type? | Yes, identical to a `static` backend; the a2a backend parses JSON-RPC (access log `protocol=a2a a2a.method=SendMessage …`) and does not touch the path. `SendStreamingMessage` streams through the rewrite (6 SSE `data:` lines). Host header = backend host in both. | c01 vs c08 (static); c13 |
| 6 | One policy with several `targetRefs` (sectionName) | Works: one policy targeting `ep-e1`, `ep-e2`, `ep-e6` is `Accepted=True`, `Attached=True "Attached to all targets"` and applies to each; untargeted rules (`ep-e3`) unaffected. Removing one targetRef (JSON patch) takes effect for that rule within ~1 s, the others stay rewritten. | c07, c08, c09; c15 (`/e2/sp36a/x?r=1` → `/agents/sp36/urlrw-e2?r=1` after 1 s), c16 |
| 7 | Does agentgateway receive the full raw target (IT-PROXY-46 T3)? | Yes: the Gateway access log shows `http.path=/e1/sp36a/a%2Fb/%7Euser/x;y?q=a%20b&q=c&empty=&Z=1` (byte for byte) with `route_rule=ep-e1`. Route matching uses the original path. | access-log OBSERVED line |
| 8 | Non-POST on an open/bearer rule | `404` (method match), nothing forwarded. | c14 `GET /e1/sp36a/.well-known/agent-card.json?v=1` → 404 |

Status evidence (`kubectl get agentgatewaypolicy … -o jsonpath='{.status.ancestors[*].conditions}'`):
`Accepted=True Valid "Policy accepted"; Attached=True Attached "Attached to all targets"` for all four policies;
HTTPRoute parent `Accepted=True`, `ResolvedRefs=True`.

## Conclusion

V-30 holds as 06 §6.3 wrote it, with the order now known: in agentgateway v1.8.1 the
`traffic.transformation.request.set :path` of an `AgentgatewayPolicy` attached by `sectionName`
runs **before** the route's `URLRewrite` filter. The transformation drops path rest and query;
the `URLRewrite ReplaceFullPath` then sets the path (keeping the — now empty — query). The 06
shape (both set to `/agents/<runtime-ns>/<a>`) delivers exactly `POST /agents/<runtime-ns>/<a>`
to the a2a backend for every tested input. The query does **not** reach kagent, so R-26 does not
materialise and no other mechanism for "keeping the query from kagent" is needed. The policy
alone would suffice (c10); the URLRewrite is redundant but harmless as long as both values are
equal. If they ever differed, the URLRewrite value wins (path) — goldens should keep them equal.

## Can now be written

* **06 §6.3 / V-30**: mark verified (e2e SP-36, agentgateway v1.8.1): ":path set replaces path
  and query; it runs before the route's URLRewrite (CEL sees the original path); the final path
  is the URLRewrite value, the query stays dropped; works with the `a2a` backend and with one
  policy carrying one `targetRefs` entry per rule". Replace "Order … unknown until V-30".
  R-26 (09) closed: does not occur. The open decision "how the query is kept from kagent" is moot.
* **04 §4.2.16 (InboundPolicyGenerator)**: rewrite policy = one `<a>-inbound-rewrite` per
  Runtime Agent, one `targetRefs` entry per rule `ep-<e>`, `set: [{name: ":path", value: "'<RewritePath>'"}]`,
  `<RewritePath>` identical to the rule's `replaceFullPath`.
* **07 IT-IPG-01, IT-RAG-47** (goldens): the 06 §6.3 policy as above (still also blocked on SP-31 / V-24
  for what kagent itself does with the request).
* **07 IT-IGW-01** (variant R): expected — `agent-recorder` records `POST /agents/adc-runtime/at-beta-stub-a`
  with no rest and no query for `/tasks/42?x=1&y=2`, `/a%2Fb/x;y?q=a%20b&q=c`, trailing `/` and the bare URL
  (open/bearer part; the ep-hook part also depends on SP-35).
* **07 IT-RA-30 (rewrite part)**: removing one `targetRefs` entry is effective in ~1 s; other rules
  keep the rewrite (well within `Tc_route` 15 s).
* **07 IT-PROXY-46 (T3)**: agentgateway access log line shows the raw target byte for byte
  (`http.path=…` field of the `request` log line); IT-PROXY-17 (T3): the recorder sees
  `POST /agents/adc-runtime/<a>`.
* **07 IT-RAG-28**: rewrite-policy acceptance part — `Accepted=True` and `Attached=True`
  ("Attached to all targets") on ancestor `adc-ingress`.

## Still open

* What real kagent does with the request (A2A 1.0 headers, JWT) — SP-31 / V-24; webhook policy
  combined with the rewrite on one rule — SP-35 / V-32.
* Only agentgateway v1.8.1 tested; the order is implementation behaviour (not a documented
  contract) — worth keeping IT-IGW-01 as a regression guard on upgrades.
