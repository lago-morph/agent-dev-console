# S3 slice (adc-80w): provisional decisions

Log of the S3 slice (calls through Endpoints on the MVP cluster `kind-agent-dev-console-mvp`).
Items marked ACCEPTED are recorded, not reviewed.

1. **ACCEPTED: every side route also sends the other paths of its side to the proxy (bead
   adc-80w.6, C15 path `pkg/runtime/kagent/ingress`).** Found on the cluster: a call to an
   unknown or disabled Endpoint was answered by the side Gateway itself (agentgateway `404
   route not found`, `text/plain`), while a non-subscribed or unknown Runtime Agent on a known
   Endpoint got the proxy's `application/problem+json` 404. `00` §15.1 wants the same 404 for
   all of them (AC-ENDPOINT-07, -08; `04` §5.16 has the proxy answer). Options: (a) a second
   rule `other` (PathPrefix `<basePath>` or `/`) to the same proxy backend in every
   `adc-ep-<e>-<side>`; (b) one extra catch-all route per side generated from the routing table;
   (c) a static chart route per side. Chose (a): smallest change, the set of routes and the side
   DNS record's lifetime stay as `06` §6.2 says (the rule exists while any Endpoint is enabled
   on the side); identical rules in several routes all lead to the same backend (checked with
   two such routes on agentgateway: both Accepted). (c) would publish the DNS record with no
   Endpoint (AC-ENDPOINT-06). `06` §6.2 does not show the rule yet (a docs bead in F0 if wanted).
2. **ACCEPTED: the S3 fixture stays between runs (bead adc-80w.1).** S1 creates and deletes
   per-run objects; S3 needs a running Runtime Agent for most checks, and a fresh Worker per run
   would add the agent's start to every run. The `s3-` objects are created where missing, their
   Endpoint Credentials get new canary values on every run (kept in Secret
   `adc-smoke-s3/s3-values` for the later checks), and `test/smoke/cleanup-s3.sh` removes them.
   Per-run objects instead: move the create part of `10-setup` into a trap-cleaned run; small.
3. **ACCEPTED: the S3 smoke runs on the S1 overlay install (mock-oidc), switched with `helm
   upgrade` and switched back, not on a fresh install.** The console API is needed to create the
   fixture, and only the test IdP allows a scripted login (adc-cy3 item 4).
4. **ACCEPTED: parts of the S3 rows left out of `30-reject`.** AC-ENDPOINT-08 (d) (an open
   Endpoint the Worker is not subscribed to): the 404 path is the same proxy step as (a), which is
   checked on a bearer-token and a webhook Endpoint. AC-ENDPOINT-15 / -32 in install variant R
   (`agent-recorder` as agentgateway's backend): not installed; G2 (SP-31, SP-23) covered the
   wire form, and the standard-install parts are checked with `stub-llm`'s input (adc-80w.2,
   adc-80w.3). The proxy's log lines per rejection are not asserted one by one; the canary check
   scans the proxy log for the tokens and secrets.
5. **ACCEPTED: the external DNS record is checked through external-dns's public ownership
   record.** The external records are Cloudflare-proxied, so a public lookup of
   `adc-api.shareplay.com` returns Cloudflare addresses, not the CNAME to the tunnel (which
   AC-ENDPOINT-06 / AC-INST-10 name). The check reads the TXT record
   `extdns-cname-adc-api.shareplay.com` (owner `adc-mvp-external`, resource a side route) and
   makes a call through the tunnel; it needs no Cloudflare API token.
6. **ACCEPTED: the real GitHub delivery (AC-ENDPOINT-37) is replaced by hook-sender's GitHub
   mode (bead adc-80w.3).** The MVP GitHub token (`~/.secrets/agent-dev-console-mvp/github-token`)
   gets `403 Resource not accessible by personal access token` on the repository hooks API, so
   no webhook can be created on `lago-morph/adc-gitops-mvp`. `hook-sender github-valid` sends the
   same header (`X-Hub-Signature-256: sha256=<hex HMAC of the body>`) to the external URL through
   the tunnel. A real delivery later: a token with "Webhooks: write" on a scratch repo, a hook to
   `https://adc-api.shareplay.com/s3-hook/s3-w-s3-stub` with the `s3-hook-sec` value as secret.
7. **ACCEPTED: "served" in the disable and console-down checks means forwarded and answered by
   kagent (an A2A result or `202 {taskId}`), not a successful run** (beads adc-80w.4). Whether the
   run succeeds is checked once, in `40-calls` / `50-webhook`; the disable and console-down
   checks are about the proxy and the routes.
8. **ACCEPTED: the S3 Model uses `https://stub-llm.adc-stubs.svc.cluster.local:8443`.** The agent
   sandbox's resolver has no cluster search path (`lookup stub-llm.adc-stubs.svc ... no such
   host`); S2 uses the full name too (adc-2zg.1). The stubs README's short name works only from
   ordinary pods.
