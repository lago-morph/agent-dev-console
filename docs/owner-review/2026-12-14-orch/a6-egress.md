# Owner decision A6 applied: per-Connection egress hostnames (bead adc-f2v.3.50), 2026-12-14

Owner decision A6 (`00` §25): drop the per-agent gateway-key mechanism of FR-106; isolate
Connections by per-Connection hostnames on `adc-egress` granted through each agent's kagent
EgressPolicy. Interim until kagent path-based EgressPolicy; keep it minimal. Spike: SP-A6
(`test/spikes/sp-a6/RESULTS.md`, all checks pass). "OWNER:" items need a review; "ACCEPTED:"
items are recorded only.

1. **ACCEPTED (2026-12-14, decided by the orchestrator under the owner's guidance `00` §25.3,
   §26: interim egress minimal, no extra security layers): non-agent workloads can use Connection
   credentials; option (a), all cluster workloads trusted for the MVP, no NetworkPolicy.** Without the gateway token, any
   in-cluster pod that can reach the `adc-egress` pods can call `adc-egress-<c>` and gets the
   Connection's credential injected (SP-A6 n0). Options: (a) accept (every cluster workload is
   trusted); (b) one platform NetworkPolicy on the Gateway's pods admitting only
   `ate-system/app=atenet-egress` (+ OTel metrics port) — closes it, agents unaffected (SP-A6 n1,
   n2). Choice: (a), not adopted, because the owner asked for no extra layers on the interim
   egress. `09` A-75 marked decided. If (b): one NetworkPolicy in `platform/netpol/policies.yaml` and a
   smoke check; ~1 h, no console change.
2. **ACCEPTED: naming and URL.** Service `<gw>-<c>` (`<gw>` = `runtime.egressGateway.name`,
   default `adc-egress`) in the console namespace; agent URL
   `http://<gw>-<c>.<console-ns>.svc.cluster.local:<listenerPort>/<o>/…` with the cluster domain
   fixed to `cluster.local`; Helm `runtime.egressGateway.baseUrl` and `.tokenHeader` withdrawn.
   `<gw>-<c>` longer than 63 characters is rejected at apply, not checked by the console (as
   other derived names, `06` §1.2). Rework if a domain knob is wanted: one Helm key.
3. **ACCEPTED: origin-name path segment kept** under the per-Connection host (`/<o>/…`), so a
   multi-origin Connection needs one Service only. Alternative (a host per origin) costs one
   Service per origin.
4. **ACCEPTED: EgressPolicy limit not checked.** kagent allows at most 64 destinations per
   EgressPolicy (one per Connection/GitRepository of the Worker); a Worker over the limit fails at
   apply. A console check or splitting into several policies is small if ever needed.
5. **ACCEPTED: `in: query` kept** (owner leaning yes, `09` A-56); unchanged by A6.
6. **ACCEPTED: system values removed.** `CredentialStore.WriteSystemValue` / `DeleteSystemValue`
   had only the gateway token as user; F0 bead adc-xq7.8 removes them. adc-xq7.5 / PR #129
   (create-only write) and adc-b1y.14 (delete a removed agent's token) are closed as moot.
