# SP-A6 results: per-Connection hostnames on the egress Gateway (owner decision A6)

Bead adc-6qj.31 (apply bead adc-f2v.3.50) · date 2026-12-14 · cluster `agent-dev-console-dev` ·
re-run: `./run.sh` (cleanup: `./run.sh cleanup`)

Question (owner decision A6, 2026-12-14): with the per-agent gateway token (FR-106,
`X-ADC-Gateway-Token`, `adc-gwkeys-<c>`) dropped, does "one Kubernetes Service per Connection
selecting the egress Gateway's pods + HTTPRoute `hostnames` + a kagent EgressPolicy that lists
only the hostnames of the agent's Connections" isolate Connections per agent, with path/method
rules and credential injection still done by the Gateway?

**Answer: yes.** Every check passed; one gap found (n0, see Conclusion).

## Versions

Same as SP-02: kagent controller `1.1.0-beta1` (`api.kagent.dev/v1alpha3`), Substrate
`v1.1.0-rc.1` (egress = `atenet-egress`), agentgateway controller + proxy `v1.8.1`, Gateway API
v1.7.0. Harness `adc-kagent` (shared WorkerPool `kagent-default`).

## Setup (manifests in this directory)

* `gateway.yaml` — namespace `spike-sa6`: Gateway `sa6-egress` (ClusterIP :8080, listener `http`
  without hostname, like `adc-egress`); Services **`sa6-conn-a`** and **`sa6-conn-b`** (ClusterIP,
  port 8080, selector `gateway.networking.k8s.io/gateway-name: sa6-egress`, i.e. the Gateway's
  pods); `AgentgatewayBackend sa6-echo` → echo-origin:443 (TLS, private CA);
  * `HTTPRoute sa6-conn-a-echo`, `hostnames: [sa6-conn-a.spike-sa6.svc.cluster.local]`, rules
    `r-1-get` (GET `/echo/allowed` → `/sa6-a`), `git-get`/`git-post` (GET/POST `/git/repo`), `raw`
    (diagnostic); credential policy `sa6-conn-a-echo-cred` (`backend.auth`, `Authorization:
    Bearer <CRED>`);
  * `HTTPRoute sa6-conn-b-echo`, `hostnames: [sa6-conn-b.spike-sa6.svc.cluster.local]`, one
    rule `all` (default allow, no credential).
* `kagent.yaml` — `EgressPolicy sa6-a-egress` with **one destination
  `http://sa6-conn-a.spike-sa6.svc.cluster.local:8080`, no `authentication`**; Agent `sa6-a`
  (`egressPolicyRefs: [sa6-a-egress]`, model stub-llm).
* `netpol.yaml` — phase 3 only (see n0–n2): NetworkPolicy admitting only
  `ate-system/app=atenet-egress` to the Gateway's pods.

Agent status: `Accepted ResolvedRefs Compatible Ready EgressPoliciesApplied=True`. Both Services
had the Gateway pod as their only endpoint; both HTTPRoutes `Accepted=True ResolvedRefs=True`.

## Observed facts (run 2026-12-14 ~19:43 UTC)

| # | Request from the agent | Result |
|---|---|---|
| a1 | GET `http://sa6-conn-a…:8080/echo/allowed/…` | **200**; origin got `/sa6-a/…`, `Authorization: Bearer <CRED>`, `Host: echo-origin…` |
| a2 | same + own `Authorization: Bearer attacker` | 200; origin got only `Bearer <CRED>` |
| a3 | POST on the GET-only rule | **404** from the Gateway, nothing at the origin |
| a4 | GET on a path outside the rules | **404** from the Gateway, nothing at the origin |
| g1 | `git ls-remote http://sa6-conn-a…:8080/git/repo/…` | `info/refs?service=git-upload-pack` and `HEAD` reached the origin with the credential |
| b1 | GET `http://sa6-conn-b…:8080/…` (not granted) | `wget: bad address` (does not resolve) |
| b2 | GET the Gateway's own Service `sa6-egress…:8080` | `bad address` |
| b3 | `http://sa6-conn-a…` (port 80, not the granted origin) | **403** `actor egress policy denied` |
| b4 | `https://sa6-conn-a…:8080` | TLS fails (`Connection reset`): the hop is plain HTTP |
| x0 | raw TCP to A, `Host: A` (control) | 200 |
| x1 | raw TCP to A's name, `Host: sa6-conn-b…:8080` | **403** `actor egress policy denied`, nothing at the origin |
| x2 | same, `Host: sa6-conn-b…` (no port) | 403 |
| x3 | raw TCP to A's ClusterIP, `Host: B` | 403 |
| x5 | raw TCP to A, absolute-form target `http://sa6-conn-b…/…`, `Host: A` | 403 |
| x4 | raw TCP to **B's ClusterIP**, `Host: A` | 200 on **A's** route (Substrate forwards by the granted `Host`; harmless: same Gateway, A's rules and credential) |
| l1 | add B's origin to the EgressPolicy (no agent change) | B reachable after **≈ 8 s** |
| l2 | remove it again | B `bad address` again after **≈ 8 s** |
| n0 | **a pod without an EgressPolicy** (`adc-stubs/a2a-caller`) calls `http://sa6-conn-a…:8080/echo/allowed/…` | **200 with `Bearer <CRED>` at the origin** |
| n1 | same after `netpol.yaml` | blocked (connect timeout), nothing at the origin |
| n2 | the agent after `netpol.yaml` | still 200 (the agent's traffic arrives from `atenet-egress`) |

Other observations:

* HTTPRoute `hostnames` match the `Host` header with or without `:8080` (x0 sent the port; wget
  sends it too).
* d1: with `URLRewrite` without `hostname`, agentgateway still sends the backend's host as `Host`
  (`echo-origin…`), so the `Host` the Gateway received cannot be observed at the origin; the
  match results (a1 vs b-cases) show it is the per-Connection name.
* EgressPolicy CRD limits (kagent v1.1.0-beta1): `spec.destinations` max **64**,
  `Agent.spec.egressPolicyRefs` max 16.
* Runtime Agents run in the shared WorkerPool pod; grant/revoke needed no restart (l1/l2).

## Conclusion

* Per-Connection hostnames work as the isolation mechanism: an agent reaches exactly the
  Connections whose Service hostnames its EgressPolicy lists. Non-granted names do not resolve;
  spoofing the `Host` header or the request target toward a non-granted Connection is denied by
  Substrate (403) before the Gateway. The Gateway keeps only path/method filtering (404 default
  deny) and credential injection; no header, token or access policy is needed.
* The agent → Gateway hop stays plain HTTP in-cluster (`http://<service>.<ns>.svc.cluster.local:8080`),
  as today; the EgressPolicy origin must be spelled exactly (port 80 → 403).
* EgressPolicy changes apply live in ≈ 8 s.
* **Gap (n0):** without the gateway token, any in-cluster pod that can reach the Gateway's pods
  can use every Connection's credential. A NetworkPolicy admitting only Substrate's
  `atenet-egress` to the Gateway's pods closes it (n1) without affecting agents (n2). Whether to
  add it is an owner decision (security posture; the owner asked for no extra layers on the
  interim gateway) — logged in `docs/owner-review/2026-12-14-orch/a6-egress.md`.
