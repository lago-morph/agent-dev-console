# C7 Inbound Auth Proxy (adc-vg1): provisional decisions, 2026-12-14

The owner was away and asked for decisions without waiting. Each item gives the question,
the options, the choice, why, and what changes (with the rework cost) if the owner picks
another option. The A-49 / A-50 / Q-61 / Q-62 defaults of
`docs/owner-review/2026-12-14-orch/adc-w0t.md` C-7 are applied as written there and not
repeated here.

**BLOCKING-CANDIDATES: none.** Every item below is one constant, one list or one small
function in `pkg/inbound`.

## adc-vg1.3 request handler

1. **Value of the constant `iss` claim (A-49 default "a fixed constant").**
   Options: (a) `adc-inbound-proxy`; (b) a URL such as `https://adc.dev/inbound-proxy`;
   (c) the release / namespace name.
   Choice: (a) `inbound.IdentityIssuer = "adc-inbound-proxy"`. Why: kagent only needs it
   constant and not `https://idp.ate-system.svc` (SP-05); a plain name says what it is.
   If the owner wants another value: one constant, **before** the first real sessions exist
   (changing `iss` later orphans every existing kagent session and task, `06` §6.4).
   Cost: minutes now; data loss of old sessions later.

2. **JWT shape (A-49 default "keep signing").**
   Choice: HS256 over `{"alg":"HS256","typ":"JWT"}` with claims `iss`, `sub`
   (`<identity.subjectPrefix><endpoint>`), `iat`, `exp` = now + `identityJwt.ttl` (default
   5 m); key from `inbound.proxy.identityJwt.signingKey`; a missing key gives 503 (`04`
   §4.2.14). Why: the smallest JWT that satisfies SP-05 and "keep signing".
   If the owner picks unsigned (A-49 b): drop the signature code and the key; kagent accepts
   `alg: none` with a valid base64url signature segment (SP-05). Cost: an hour (handler and
   chart value).

3. **Headers that are neither stripped nor on the keep list** (`04` §3.17 step 5 names a
   strip list and a keep list; it does not say what happens to all other headers).
   Options: (a) strip list removed, everything else passed (deny list); (b) only the keep
   list and `forwardHeaders` passed (allow list).
   Choice: (a). Why: Q-62's default "forwarding headers passed as they arrive" only makes
   sense with (a); with (b) the `X-GitHub-*` headers would have to be listed per Endpoint and
   every A2A extension header would be lost. If the owner wants (b): `StripFilter` becomes an
   allow list (one function, tests). Cost: an hour.

4. **`X-ADC-Endpoint-Type` and the `adc.*` baggage keys** (`07` IT-PROXY-56, IT-IDF-05 still
   expect them). Choice: not added — `04` §3.17 withdrew `X-ADC-Endpoint-Type` and the
   prescribed telemetry catalogue (r7), and `04` wins over `07`. The Endpoint and Runtime
   Agent are span attributes (`adc.endpoint`, `adc.runtime_agent`) and log fields of the
   proxy's request line instead. Cost if wanted: an hour.

5. **Request targets with invalid percent-encoding** (e.g. `/e/a/%zz`). Go's HTTP server
   answers `400 Bad Request` before the proxy sees the request, so such a target is not
   forwarded byte for byte (`04` §3.17 step 1 says "as received"). Every valid target is
   forwarded unchanged (TestVerbatimTarget). Choice: accept Go's behaviour. Why: the MVP
   uses no remainder at all (`00` §18.3), and a raw TCP listener only for malformed targets
   is speculative. If the owner wants them forwarded: a custom listener; a day.

6. **Order of the 503 for a missing credential Secret.** `04` §3.17 puts the 503 inside
   step 4a. Choice: the Secret lookup happens first in step 4a, so an Endpoint whose Secret
   is not cached answers 503 to every caller, authenticated or not (after the 404 of steps
   1-2). Why: there is nothing to authenticate against. Cost if changed: none (one branch).
