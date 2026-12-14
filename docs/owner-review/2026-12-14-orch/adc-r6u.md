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

## Prompt Renderer (adc-r6u.2)

4. **Where the newline after each item lives.** `04` §4.2.7 says `Text` is the chain segments
   each followed by `"\n"`, then the generated sections, and `Text == join(Segments)`; `06`
   §5.1 makes every item, generated sections included, one `{{include}}` line of the
   runtime's `systemPrompt` with the stored value's trailing newlines trimmed. Choice: every
   segment's `Text` is its value with trailing `\n`/`\r` trimmed plus exactly one `"\n"`
   (generated sections too), `Text` is the plain concatenation, and `prompt.TrimValue` gives
   the value the adapter stores. Why: the only form where what the API shows is
   byte-identical to what kagent assembles. If otherwise: one function plus goldens. Cost:
   small.
5. **Normalisation (`07` IT-PRS-07).** Trailing newlines trimmed; CRLF inside the text and a
   leading BOM kept; a NUL in a Prompt or inline text is a `*errs.ValidationError`
   (`NulCharacter`, path `chain[i].promptRef` / `chain[i].text`). Cost to change: trivial.
6. **Connections section wording.** `06` §5.2's line "Use curl for HTTP requests (jq is
   available for JSON)." became "… (jq is available for JSON, git for repositories)." because
   `07` IT-PRS-10 requires the section to mention `curl`, `jq` and `git`. GitRepositories are
   listed in the section with their derived `git` origin and `GET, POST <path>/…`. A
   Connection without description renders `- <name>` alone; a multi-line description is
   indented under its entry (IT-PRS-04). Rules render as `<methods> <prefix>/…`, an origin
   without rules as `any method, any path` (`00` §20.5). Cost to change: the template file
   and goldens.
7. **Gateway header and placeholder.** The header name comes from Helm
   `runtime.egressGateway.tokenHeader` (default `X-ADC-Gateway-Token`), the placeholder
   `kagent-credential-injected` is a renderer setting with that default (SP-02: any value
   works). Both are `prompt.Config` fields, so C14 can set them. Cost to change: trivial.
8. **Inline segment names.** `Segment.Name` of an inline item is `inline[i]` with the 0-based
   chain index (as the error paths `chain[i]`); the runtime key of `06` §5.1 is
   `inline-<i+1>` (1-based), which the adapter derives. Cost to change: trivial.
9. **Clone template checked at start-up.** `prompt.New` parses and test-executes the Helm
   `gitRepositories.cloneInstructionsTemplate`; a broken template or an unknown variable is a
   start-up error naming the key (FR-144 style). Cost to change: trivial.

## Generator core: resolution, desired state, routing table (adc-r6u.3)

10. **How the generator reads typed objects from a Snapshot.** `objectstore.Snapshot` yields
    `core.Object` (kind-agnostic); nothing says how the generator gets the `v1alpha1` spec.
    Choice: the generator requires the snapshot's objects to also implement `GetID()` and
    `SpecAny()` (the `storage.Object` methods, docs/05 §10.1) — interface
    `generator.SpecObject`; `SpecAny` may return the `<Kind>Spec` value or a pointer. The
    ObjectStore (C2) must wrap `storage.Object` so that these methods stay visible. Why: no
    contract change, and the wrapper that C2 writes anyway carries the storage object.
    If otherwise (e.g. a `Snapshot.Decoded()` method): `generator.Load` only. Cost: small.
11. **References that do not resolve** (an id with no valid object in the tree, e.g. after an
    out-of-band edit or an invalid manifest): `*errs.ValidationError`, code
    `ReferenceNotFound`, path `<Kind>/<name>.spec.<field>`; nothing is generated. Alternative:
    skip the broken reference and generate the rest. Save validation (C5) rejects such trees
    first; the difference shows only for out-of-band edits at start-up regeneration. Cost to
    change: small.
12. **Enabled sides.** A side counts as enabled for an Endpoint only when its flag is set
    **and** `inbound.<side>.baseUrl` is configured; `EndpointSubscription.Enabled` is
    "has at least one such side" (the `04` comment says `internal || external`). The two
    differ only if a Helm upgrade removed a used base URL, which the pre-upgrade hook blocks
    (Q-51). Cost to change: trivial.
13. **Runtime Agent id checks in the generator.** Ids that are not DNS labels of at most
    `Capabilities.MaxRuntimeAgentName` (`RuntimeAgentNameInvalid`) and equal ids across the
    installation (`RuntimeAgentNameCollision`, DM-INV-05) fail generation with a
    `*errs.ValidationError`; `generator.RuntimeAgents` is exported so the API (C5) can use
    the same check on save. Cost to change: trivial.
14. **Routing table details.** `sides` lists configured sides only; `webhook.forwardHeaders` is
    `[]` (never null) for a webhook Endpoint without `includeHeaders`; an `open` Endpoint gets
    no credential even if one were stored; `endpoints` and `routes` are `[]` when empty;
    `upstream` is a generator setting composed by the caller from
    `inbound.ingressGateway.{name, listenerPort}` and the console namespace. Cost: trivial.
15. **GitRepositories in the connections section** are listed after the Connections (Worker
    order of `connectionRefs`, then `gitRepositoryRefs`), with origin `scheme://host[:port]`
    of their url and the url path (trailing `/` removed) as the GET/POST rule; their clone
    URL is `<egress base>/c/<g>/git<path>` (`06` §3.5). `RuntimeAgentDesired.Connections`
    uses the same order. Cost to change: trivial.

## Generator pipeline (adc-r6u.4)

16. **Which consumers count for a Credential's consumer namespaces** (`GenerateCredential`).
    Only consumers that are themselves generated: Models used by at least one Runtime Agent
    (runtime namespace), Connections / GitRepositories attached to at least one Runtime Agent
    and every non-`open` Endpoint, disabled ones included (console namespace; `06` §3.7 keeps
    the ExternalSecret while an Endpoint is disabled, A-07). `secretRef` slots consume nothing.
    Alternative: every object that references the Credential. Cost to change: trivial.
17. **Order and identity of the output.** Adapter calls go Credentials, used Models, used
    Prompts, attached Connections / GitRepositories, Workers with Runtime Agents, Endpoints,
    routing table; the result is sorted by `<namespace>/<kind-lowercase>/<name>` (the file
    path of D-Q-44), then apiVersion. Two generated objects with the same path are an error
    rather than one silently winning. Cost to change: trivial.
