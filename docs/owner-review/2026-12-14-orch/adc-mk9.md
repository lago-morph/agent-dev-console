# C14 Runtime Adapter egress (adc-mk9): provisional decisions, 2026-12-14

The owner was away and asked for decisions without waiting. Each item: question, options,
choice, why, what changes if the owner picks otherwise, cost of rework. "OWNER:" items need a
review; "ACCEPTED:" items are recorded only.

## Decompose (adc-j0k)

1. **ACCEPTED: no "prompt section" bead in C14.** The epic's suggested split has one, but the
   `connections` and `git.<c>` sections are already rendered by the Prompt Renderer (C4,
   `pkg/prompt/templates`, closed) and written into `adc-worker-<w>` by C13; the clone root
   default (`/data/adc/repos` since the owner decision of 2026-12-14, `00` §24.2) is a C9 Helm value. Cost if wanted: none.

2. **ACCEPTED (downgraded 2026-12-14 under the owner's question bar: internal code structure;
   also superseded by the owner's Review A6 answer, which drops the per-agent gateway-key
   mechanism): how a gateway token is written "once".** `06` §2.4 item 1 generates the token "on the
   save that first needs it", but generation runs on every save (and on revalidation), and the
   `CredentialStore` has no read for system values; the C12 store (`pkg/credentials/kubesecret`)
   overwrites, so a new token on each save would rotate it every time (401s for up to ~5 min,
   SP-07). Options: (a) `WriteSystemValue` becomes create-only (an existing entry is kept;
   race-free with a Kubernetes Create); (b) add a read/exists method (check-then-write races
   between two saves); (c) cache in memory (lost on restart → rotation). Choice: (a), F0 bead
   adc-xq7.5 (interface comment, fake, contract subtest; the kubesecret change with it). The
   egress generator calls `WriteSystemValue` on every generation and relies on (a). If the
   owner picks (b): one method and one call. Cost: small. The value Secret name is C12's
   `credentials.SystemSecretName` (adc-pyd.md item 1), used by C14 as is.

3. **ACCEPTED: deleting the token of a removed Runtime Agent** (`06` §1.4 item 5, `04` §7.4) needs
   the generated set before and after a commit, which only the mutation pipeline has: bead
   adc-b1y.14 in C5. Until it lands, the value Secret `adc-sys-…-gateway-tokens-<a>` of a removed agent
   stays (its key is no longer in any `adc-gwkeys-<c>`, so it opens nothing). For a store
   outside Kubernetes the remote entry goes with the PushSecret as designed.

## Connection objects (adc-mk9.1)

4. **ACCEPTED: Helm defaults applied by the generator.** Empty `runtime.egressGateway.name`,
   `.baseUrl`, `.tokenHeader` get the documented defaults (`04` §9.1). Cost: trivial.

5. **ACCEPTED (finding, nothing built; downgraded 2026-12-14 under the owner's question bar:
   a runtime limit of generated objects, revisit with the A6 per-Connection egress redesign):
   HTTPRoute rule limit.** Gateway API caps an HTTPRoute at
   16 rules. With one route rule per (rule, method) (SP-39), an origin whose rules list more
   than 16 method entries generates an HTTPRoute the API server rejects when ArgoCD applies it;
   the console does not check it (`06` §1.2: invalid generated objects are not checked, A-28).
   Options if this matters: a save-time check (DM-INV), or splitting the route. Nothing built.

## GitRepository objects (adc-mk9.3)

6. **ACCEPTED: how the Basic username enters the policy** (`06` §3.5 open design choice; the
   epic asked for the cheaper option). Options: a CEL string literal in the transformation, or a
   header set by an HTTPRoute `RequestHeaderModifier` and removed by the transformation (both
   worked in SP-39). Choice: the CEL literal, as in the `06` §9.2 example, with `\` and `"`
   escaped (the username pattern already excludes `:` and whitespace). One object fewer to keep
   in step. If changed: one function and the Basic golden. Cost: trivial.
