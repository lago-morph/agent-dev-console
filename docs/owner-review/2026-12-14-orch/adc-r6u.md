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
