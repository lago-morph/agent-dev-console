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
3. ACCEPTED (adc-bbt.2): **`Generated` has one `Webhook` slot, but a Runtime Agent may subscribe
   to several webhook Endpoints.** Options: change the F0 type to a slice; call `Generate` once
   per webhook rule. Chosen: one webhook rule per call (a second one is an error); the rewrite
   policy comes from a call with the open / bearer-token rules. No F0 change. Cost of the slice
   later: small.
4. ACCEPTED (adc-bbt.2): **`<a>-inbound-rewrite` with no open / bearer-token rule** (an agent
   subscribed only to webhook Endpoints) is not generated, instead of a policy with empty
   `targetRefs`.
5. ACCEPTED (adc-bbt.2): **Message text when the preamble or the header list is empty**
   (`06` §6.4 shows both present): the empty part is left out, so the text is never led by blank
   lines; parts are separated by one blank line as in the spike shape.
6. ACCEPTED (adc-bbt.2): provisional defaults of adc-w0t C-7 applied as stated there: A-51
   `buffer.request.maxBytes: 16Mi` (constant `inboundpolicy.WebhookMaxBytes`), A-52 lossy
   `string(request.body)`, A-53 pass-through of answers without a task, Q-60 `uuid()`.
7. ACCEPTED (adc-bbt.3): **Helm values the inbound generator needs beyond `EndpointDesired`.**
   The side route's backend (the proxy instance serving the side and its port), the Gateway of
   `<a>-inbound` and the kagent A2A backend are Helm values (`04` §9.1
   `inbound.proxy.instances`, `inbound.ingressGateway.name`, `inbound.kagentBackend.name`), not
   in the F0 desired-state types. They are fields of `ingress.Config`
   (`kagent.Config.Ingress`), filled by the composition root; missing values are an error, not
   a default.
8. ACCEPTED (adc-bbt.3): **Order of the rules `ep-<e>` in `<a>-inbound`**: sorted by Endpoint
   name (the worked example lists them in `endpointRefs` order), so reordering a Worker's
   `endpointRefs` changes no manifest; duplicate subscriptions give one rule.
