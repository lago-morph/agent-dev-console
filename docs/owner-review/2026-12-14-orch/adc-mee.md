# R0 contract review (adc-mee): provisional decisions, 2026-12-14

The owner was away and asked for decisions without waiting. Each item gives the
question, the options, the choice, why, and what changes (and the rework cost) if the
owner picks another option. Order of authority: `docs/00-inputs.md` > `04` > `05` >
`06`; among equally consistent options, the one cheapest to change later was chosen.
The numbers 1–20 are the questions in `docs/owner-review/2026-12-12-decisions.md`; R-items
are other points from the bead comments on adc-mee, adc-4jv and the R0 review.

**BLOCKING-CANDIDATES: none.** No choice below forces extensive rework across many epics
if reversed. The most expensive to reverse is item 20a (how the ObjectStore validates the
merged tree): it touches C2, C4 and C5, about a day of work.

## Interfaces (Go, F0 contract)

1. **`ObjectCodec.Schema` (05 §10.1) is not declared.**
   Options: (a) leave it out; (b) declare it returning `*jsonschema.Schema` (fixes a
   library); (c) declare it returning the schema document as `[]byte`.
   Choice: (a). Why: `04` §4.2.5 (above `05`) says the console uses only `Path`, `Encode`
   and `Decode`; nothing in the MVP calls `Schema`; scope discipline (00 §19.1).
   If the owner wants it: add the method (prefer (c)); one codec (C1) and the test codec in
   `pkg/contracttest` change. Cost: small (hours).

2. **`runtime.ConnectionDesired` had no fields.**
   Options: (a) the resolved object plus resolved credential and the attached Runtime
   Agents; (b) a fully pre-translated neutral egress plan (origins, rules, methods).
   Choice: (a): `Connection` or `GitRepository` (exactly one), `Credential *SecretKeyRef`
   (the resolved slot, `nil` when absent), `RuntimeAgents []string` (sorted; keys of
   `adc-gwkeys-<c>`). The generator core builds it only for objects attached to ≥ 1 Worker
   with Runtime Agents (`06` §3.4). Why: these are exactly the inputs `06` §3.4, §3.5 and
   §2.4 item 3 read; it mirrors `GenerateModel(m, cred)`.
   If otherwise: C4 (builder) and C14 (adapter egress) change. Cost: small to medium.

3. **Where `runtime.Manifest` / the generator core live** (`pkg/objectstore` imported
   `pkg/runtime`, so a generator core in `pkg/runtime` could not use `objectstore.Snapshot`).
   Options: (a) move `Manifest` to `pkg/core` with `runtime.Manifest` as an alias; (b) put
   the generator core outside `pkg/runtime`; (c) give `ChangeSet.Generated` its own type.
   Choice: (a), and the generator core is `pkg/runtime/generator` (C4; AGENTS.md updated).
   Why: keeps every name of `04` §4.2.8 valid; no import cycle.
   If otherwise: package moves only. Cost: small.

4. **Routing-table hash input undefined** (06 §6.5 "of everything below"; the file is
   serialised with alphabetical keys).
   Options: (a) sha256 of the compact `encoding/json` encoding of the value with its own
   `hash` empty (per-Endpoint: the `EndpointEntry`; table: the whole table after the
   Endpoint hashes are set); (b) sha256 of the YAML text "below the hash line".
   Choice: (a), implemented once as `inbound.SetHashes` (used by producer C13/C15 and
   consumer C7); `pkg/inbound/testdata/routes.yaml` now carries real hashes.
   Why: deterministic and independent of YAML formatting; one function both sides share.
   If otherwise: change `SetHashes` and the test data. Cost: small.

5. **depguard kept `pkg/contracttest` out of `pkg/runtime/kagent/inboundpolicy`.**
   Choice: a separate rule lets `pkg/contracttest` import exactly that interface package
   (checked: importing `pkg/runtime/kagent` itself still fails). Cost to undo: none.

6. **`pkg/models` had no owning epic; F0's `pkg/*/` did not cover deeper packages.**
   Choice: `pkg/models/**` (the ModelCatalog implementation from the Helm values) belongs
   to C1 (adc-5fz), whose epic already lists "model catalog and field definitions"
   (first assigned to C5 in PR #58, corrected); the F0 row now names the contract files
   at any depth. Cost to change: edit AGENTS.md.

7. **R-7, misleading comment at `pkg/runtime/adapter.go` (GenerateCredential).**
   Rewritten with item 17.

## OpenAPI (`api/openapi.yaml`)

8. **Credential `spec.source` omitted** (04 §4.3.1 "spec is exactly CredentialSpec" vs
   05 §2.0 "the id is never shown").
   Options: (a) keep it out, the server fills it on create from `secrets.storeRef` /
   `secrets.remoteKeyPrefix`; (b) expose it read-only.
   Choice: (a). Why: `00` §19.6 Q-47 (id never shown) is above `04`; the user never sets it.
   If otherwise: add a read-only property (additive). Cost: small.

9. **Connection credential `in: query`** (09 A-56 open).
   Options: (a) API enum `[header]` only; (b) `[header, query]` as `05` and the prototype.
   Choice: (a), as merged. Why: offering `query` is the open owner decision; adding an enum
   value later is additive, removing one later would strand stored objects.
   If the owner says yes: add `query` to the enum and to `Capabilities.SupportedInjection`
   (C5, C6, C14). Cost: small.

10. **No 504 / `internal` without a 500.**
    Choice: `Problem.code` gains `timeout` (for `*errs.TimeoutError`, 504) and every
    operation declares `default: Problem` (covers 500, 503, 504). Why: `04` §4.1 maps
    TimeoutError to 504; a code was missing. Cost to undo: trivial.

11. **A Model named `providers` is shadowed by E45.**
    Options: (a) reserve the name (422 `ReservedName`); (b) move E45.
    Choice: (a), stated on the operation. Why: smallest change; E45 path is `04`'s.
    If otherwise: move E45 and regenerate. Cost: small (C5, C6).

12. **Delete: 200 + `X-ADC-Commit` (04 E8) vs 204 (07 IT-API-35, prototype).**
    Choice: 200, as `04` (above `07`). Test plans/fixtures follow `04`. Cost to change: small.

13. **`Config` (E2) field names: `04` vs `07` IT-API-25.** Choice: `04` (as merged).
    `07` is a catalogue, not the contract. Cost: small.

14. **Provider enum `[anthropic]` vs three providers in `04` §4.3.2 / `05` §3.2.**
    Choice: `[anthropic]`: `00` §21.7, §21.8 (MVP: Anthropic only) wins; adding values
    later is additive. Cost: small.

R-a. **Endpoint list needs modes and enabled state** (04 E40, UI-7; prototype). Added
     read-only `modes` and `enabled` to `EndpointResource` (fix, not a choice).

R-b. **A value write that stored the value but failed to commit** (04 §4.3.5 E13 "the
     response says so"). Added `Problem.valueStored: boolean`. Cost to change: small.

R-c. **422 `mergeValidationFailed` must name the change and target commits** (04 §3.2
     step 8). Choice: the Problem's `mergeConflict` object carries the two commits on that
     422 (with empty `conflicts`); in Go, `errs.ValidationError` gains optional
     `ChangeCommit` / `TargetCommit`. Alternative: a separate Problem property. Cost: small.

R-d. **`AllowedActions.delete`** is documented as authorization only (adminEdit);
     relationships show through referrers and the 409 `inUse` (UI-40).

R-e. **GitRepository clone directory**: `Config.gitCloneRoot` added (00 §20.9, §20.21:
     values-file clone root; the prototype shows `<root>/<name>` read-only).

R-f. **Rendered system prompt on the Worker page** (prototype card): not added. `04`
     §4.3.4 withdraws E19 and UI-7 does not list it. If the owner wants it:
     `WorkerEndpoints.renderedSystemPrompt` (C5, C6). Cost: small.

R-g. **`CredentialSpec.valueVersion` (readOnly) sent back in a PUT**: ignored, not
     rejected (stated in the schema). C5 must not 422 on it.

R-h. **Missing `X-ADC-Base-Commit` → 428**: reaches the generated error handler; C5
     maps it to 428 `preconditionRequired` (note for C5, no contract change).

R-i. Stated in `info.description`: `Cache-Control: no-store` on every response (04
     §4.3.1), and that E34/E35 are left out on purpose.

Left for C5's own OpenAPI bead after R0 (comment on adc-b1y): enumerate known
`FieldError.code` values; type `KindDefault.other` per kind; required
`internal`/`external` in Endpoint responses; the form of `json` model fields; optional
`UsedBy.referrers` and `Provider.label`. None changes what other epics build against.

## Telemetry and canary (C15 / C10)

15. **Prometheus `/metrics` (04 §3.15, E35) vs the withdrawn `telemetry.metrics.mode`.**
    Choice: OTLP push only for the MVP; no `/metrics`. Why: `04` §8.3 (later revision)
    accepts "OTel / a `/metrics` endpoint"; FR-150 is met by OTLP. If the owner wants
    `/metrics`: add a Prometheus exporter in `pkg/telemetry` and a port. Cost: small.

16. **Log redaction by attribute key only.** Kept (the wording of `04` §3.15). Cost to
    extend: small, in `pkg/telemetry`.

R-j. **Canary: line-wrapped base64/hex not detected.** Kept, documented in its README
     (C10). Cost to extend: small.

## Contract suites (questions 17–20 and the adc-4jv list)

17. **Where the PushSecret `adc-push-<cred-id>` comes from.**
    Options: (a) `GenerateCredential` also returns it (store outside Kubernetes), and is
    called for every Credential, with or without consumers; (b) a new adapter method;
    (c) the generator core writes it itself.
    Choice: (a). Why: `04` §3.5 says C7 generates it; (a) needs no new method. The adapter
    reads the stable id from `c.Labels["console.adc.dev/id"]` (`v1alpha1.LabelID`, set by
    whoever builds the v1alpha1 object from the stored one, as in the `05` §2.0 envelope). Fake and suite updated.
    If otherwise: C4 and C13 change. Cost: small.

18. **`Authenticator` could not set cookies, and `returnTo` was never returned.**
    Options: (a) `BeginLogin(ctx, w, returnTo)`, `CompleteLogin(ctx, w, r) (Principal,
    returnTo, error)`, `Logout(ctx, w, r)`; (b) return session tokens for the HTTP layer
    to set; (c) keep the `04` signatures with server-side state only.
    Choice: (a). Why: `04` §4.2.1 leaves session/cookie handling to the implementation
    (00 §19.1.3); only (a) lets it keep a login without designing sessions here. The suite
    now covers Authenticate after login and Logout.
    If otherwise: C3 and the login handlers of C5. Cost: small.

19. **Admin role without a groups claim** (00 §23; 09 A-70 open).
    Choice (provisional answer to A-70's four points): (1) ConfigMap `adc-admins` in the
    console namespace, key `subjects`, one IdP `sub` per line, mounted into the console
    as a file (no API read; the console's cluster access stays Secrets and PushSecrets,
    00 §19.6); (2) the chart renders it from `auth.adminSubjects` on install, the
    installer may edit it with kubectl afterwards; (3) the subject is the ID token's
    `sub` (Google's advice; Cloudflare sends it); (4) `auth.adminGroup` stays beside it,
    used only when `auth.oidc.groupsClaim` is set: admin iff listed **or** in the group.
    Why: the owner's words, with the fewest new mechanisms; keeping A-23 avoids removing a
    documented feature. Same as the G1 replan default (`adc-w0t.md` item 3), plus how the
    console reads the list (mounted file). Implemented in the interface doc and the Authenticator suite
    (`AuthenticatorConfig.AdminSubjects`).
    If otherwise: C3 (resolution), C9 (chart values / ConfigMap), C11 platform docs,
    IT-AUTHN-05 / AC-AUTH-03. Cost: small to medium; the interface does not change.
    **Needs owner:** confirm A-70 (the MVP's first admin `sub` must be learned from a
    first login before it can be listed). *Answered 2026-12-14 (Review A item 3, `00` §26.1):
    accepted, `auth.adminGroup` stays.*

20. **Points the suites had left out:**
    a. *How often `Build` runs; validation of the merged tree (D-Q-47).* `Build` runs
       exactly once, on the snapshot at `BaseCommit`; a new `Mutation.Revalidate(merged)`
       re-runs the save validation on the merged tree (also after a fast-forward and after
       each push retry) and returns the complete generated set that is pushed. Its
       failure is 422 with field code `mergeValidationFailed` and both commits; nothing is
       pushed. Alternative: re-run `Build` on the merged tree (fails a create, which now
       finds its own object). If otherwise: C2, C4 (generation entry point), C5. Cost:
       medium — the highest of this list, not blocking.
    b. *Create of a name that exists only in the merged-into tree (IT-OS-08).* Caught by
       `Revalidate` (duplicate name), so 422 `mergeValidationFailed`, as IT-API-56 says;
       `AlreadyExists` only when the name exists at `BaseCommit`.
    c. *Unknown `BaseCommit`.* `*errs.ValidationError` with field `baseCommit`, code
       `UnknownCommit` (new constant). `04` §4.1: violated preconditions that are caller
       input are ValidationErrors.
    d. *`MergeCommit` vs `ChangeCommit`.* A fast-forward is allowed; then they are equal.
       Callers must not assume they differ.
    e. *`GitMeta.LastCommit`.* The last change commit touching the file, not a merge commit.
    f. *Order of `Decision.Reasons`.* Byte order of the code, then resource kind and name,
       then association role. Suite checks it against the real engine.
    g. *Admin with violated `AuthorizeChange` preconditions.* Fail-safe deny for admins too
       (as merged in adc-4jv).
    h. *`DeleteSystemValue`.* Idempotent, like `Delete`. Suite checks it.
    i. *`Authenticate` after login and `Logout`.* Covered now (item 18).
    j. *Unavailable / Timeout / Unsupported cases.* Left to the owning epics (no fault
       injection in the MVP, AGENTS.md).

## Rest of the R0 checklist

- **Each component epic buildable from interfaces and fakes:** yes for C1 (codec suite),
  C2 (ObjectStore suite, `githttp`), C3 (PolicyEngine and Authenticator suites,
  `mockoidc`), C4 (fake RuntimeAdapter, fake ObjectStore snapshots, now that `Manifest`
  moved and `ConnectionDesired` has fields), C5 (generated stubs, fake ObjectStore /
  CredentialStore / RuntimeAdapter, permissive PolicyEngine stub, `mockoidc`), C6
  (`schema.gen.ts`), C7 (`RouteTable` + `SetHashes`, WebhookVerifier, `fakea2a`), C12
  (CredentialStore suite), C13–C15 (RuntimeAdapter suite incl. GenerateConnection,
  InboundPolicyGenerator interface). C9 has no Go dependency; it needs item 19 for its
  auth values.
- **OpenAPI covers the prototype and 00 §20–§22 UI rules:** permission checkboxes and
  Admin relate per relationship, `AllowedActions` (greying), 409 `inUse` with
  contains/referrers, `X-ADC-Base-Commit` / 428 / 409 `mergeConflict`, Credential
  set/display/Generate, side checkboxes greyed when `Config.inbound.<side>` is absent,
  URLs, model catalog, kind defaults: present. Gaps fixed: R-a, R-b, R-d, R-e.
- **Nothing withdrawn or invented:** every operation maps to an E-number of `04` §4.3.4
  or to `00` §20.21. The interface additions above are marked provisional in their doc
  comments.
- **Spike-dependent parts left open:** `in: query` (A-56), Bedrock (post-MVP),
  value-update push path (A-59, A-60, A-62), missing access policy fails open (A-54):
  not decided by the contract. *All settled 2026-12-14 (`00` §25, §26; `09` A-54, A-56,
  A-59..A-62).*
- **Owned paths:** item 6; generator core `pkg/runtime/generator` for C4.
- **PR gate time budget:** the gate (PR #53) runs in about 1 min 40 s, inside the 5 min
  budget.

`docs/04` is not edited (the docs baseline stays `00e3e90`). Where the code now differs
from `04` §4 (items 2, 3, 17, 18, 20a, R-c), the doc comments say so; folding these into
`04` belongs to the owner review of this file (Review 20, bead adc-f2v.3.39; apply bead
adc-f2v.3.40).
