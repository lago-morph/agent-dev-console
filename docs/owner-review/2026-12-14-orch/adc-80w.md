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
