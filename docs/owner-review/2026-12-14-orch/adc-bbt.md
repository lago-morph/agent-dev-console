# C15 Runtime Adapter inbound (adc-bbt): provisional decisions, 2026-12-14

Items marked ACCEPTED are recorded, not for review; OWNER items need the owner.

1. ACCEPTED (adc-g5n): **Where the per-subscriber webhook policies `<a>-ep-<e>-webhook` are
   generated.** They need the Endpoint's `webhook.payload` (preamble, includeHeaders), which
   `runtime.WorkerDesired.Subscriptions` does not carry; `EndpointDesired` carries `Webhook` and
   `Subscribers`. Options: generate them in `GenerateEndpoint`; add a payload field to
   `EndpointSubscription` (F0 file + generator core C4). Chosen: `GenerateEndpoint` (package
   `ingress`, `Endpoint`), with the Worker / runtime-agent owner labels of `06` §6.4. The
   generated set is regenerated as a whole on every save, so where a manifest comes from does
   not affect pruning. `GenerateWorker` returns `<a>-inbound` and `<a>-inbound-rewrite`. If the
   owner prefers the F0 field: move one loop from `Endpoint` to `Worker`. Cost: small.
2. ACCEPTED (adc-bbt.1): **Routing table hashes.** The generator core already sets them with
   `inbound.SetHashes`; `GenerateInbound` recomputes them on a copy before serialising, so the
   ConfigMap always passes the proxy's hash check even for a table built without hashes (the
   contract suite's table has none). Same function, same result for a correct input.
