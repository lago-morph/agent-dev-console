# S4 observability (adc-bvw): provisional decisions

1. ACCEPTED: Which logs the collector adds. Options: every adc-system pod; the two containers
   `console` and `proxy` of adc-system. Chosen: the two containers (the chart's Gateways there
   are already collected as containers named `agentgateway`; no file is matched twice). If more
   console components appear, add their container names in
   `platform/telemetry/collector/values.yaml`. Rework: one line each.
2. ACCEPTED: S4 runs without the S1 overlay. The checks read the Endpoint URL from the side
   route and the token from the S3 fixture's Secret, so no console login is needed and the
   install stays on `values-mvp.yaml` (Cloudflare login) during the run. Slice 3 must have run
   once. Rework if S4 must create its own objects: a login and the overlay, as S3.
3. ACCEPTED: "the Runtime Agent's log lines as it emits them by default" (AC-OBS-01). The agent
   runs in a Substrate sandbox, not a pod, so its stdout is not a pod log and the runtime sends no
   OTLP logs by default; the check takes kagent's controller lines (they carry the trace id) and
   the runtime's spans. Collecting sandbox stdout is runtime configuration (00 §24.1), not built.
4. ACCEPTED: AC-AUDIT-09 "identity endpoint:<name>": checked as the proxy log field `endpoint`
   plus the runtime spans' `user.id` whose principal decodes to `endpoint:s3-bearer`; "the
   console recorded nothing" as the GitOps HEAD unchanged across the calls (under the cluster
   lock).
