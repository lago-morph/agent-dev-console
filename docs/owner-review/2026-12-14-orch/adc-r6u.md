# C4 generator core, Prompt Renderer, Endpoint URL Resolver (adc-r6u): provisional decisions, 2026-12-14

The owner was away and asked for decisions without waiting. Each item: question, options,
choice, why, what changes if the owner picks otherwise, cost of rework.

## Endpoint URL Resolver (adc-r6u.1)

1. **Empty `inbound.internal.baseUrl`.** `07` IT-EP-01 still says an empty internal base URL is
   a start-up error; `04` §3.18 / §4.2.15 (later, r7, A-19) withdraw the required internal base
   URL. Choice: both sides may be empty (side not configured). Why: `04` r7 is the later text
   and `00` §19.6 Q-51 greys out an unconfigured side. If the owner wants internal required:
   one check in `endpoints.New`. Cost: trivial.
2. **Type of the constructor error.** `04` says "start-up error naming the Helm key". Choice:
   `*errs.ValidationError` with one `FieldError` per problem, `Path` = the Helm key
   (`inbound.<side>.baseUrl`, `inbound.proxy.instances`) and codes `InvalidBaseUrl`,
   `SideNotServed`, `SideServedTwice`, `InstancePortMissing`. Cost to change: trivial.
3. **Order of `URLs`.** Not specified. Choice: internal before external, whatever the order of
   the `sides` argument, one URL per side even if listed twice (deterministic output for the
   API and goldens). Cost to change: trivial.
