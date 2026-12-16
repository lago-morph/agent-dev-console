# adc-2l2.1 — Connection credentials per origin (docs/00 §31)

Analysis only; implementation beads adc-2l2.3 … adc-2l2.12 (epic adc-2l2). The owner fixed the
target shape (credential per origin, 1:1 with kagent EgressPolicy destinations, done now); the
items below are the details the analysis chose.

1. ACCEPTED: Stored shape. `spec.egress.origins[].credential` is the existing `CredentialBinding`
   block (`credentialRef` | `secretRef`, `in`, `name`, `format`, `adminRelate`) moved into the
   origin; `spec.credential` is removed. Same field names as today, so the API, the UI slot and
   the validators move rather than change. Rework if changed: field rename only.
2. ACCEPTED: The credential is optional per origin; absent = nothing is injected on that origin
   (kagent `destinations[].authentication` is optional too). Rework: one validation rule.
3. ACCEPTED: No Connection-level credential or default. A default would have no kagent
   counterpart (destinations carry their own authentication) and two places to look. Using the
   same Credential on several origins is allowed: pick it on each. Rework if a default is
   wanted later: an optional field and a fill rule, no migration.
4. ACCEPTED: Admin relate per origin credential (the flag inside the block, as today). It locks
   that origin's credential and in/name/format; the origin's URL and rules stay editable (§20.1:
   "where it is sent" stays editable). A user cannot remove an origin whose credential is
   locked (that removes the locked relationship); renaming the origin or moving the identical
   locked block to another origin is allowed, as a chain entry may move. Graph role
   `credential.connection[<origin-name>]`; pkg/authz needs no change (it matches role class,
   target and attrs). Rework: graph attrs only.
5. ACCEPTED: Migration. The schema version stays `v1alpha1` (docs/05 §10.2: versioning
   procedures are designed when a second version is needed), with no read-time conversion. The
   one existing install (the MVP GitOps repo `lago-morph/adc-gitops-mvp`; audience §22.1) has
   five Connections, all single-origin with a credential; one commit copies the Connection-level
   credential into every origin (bead adc-2l2.12), made together with the console upgrade. The
   generated egress objects keep their names (`<c>-<o>-cred`) and secret refs, so the runtime
   sees no change. Rework if another install appears before the upgrade: run the same commit
   there.
6. ACCEPTED: After the cleanup bead (adc-2l2.10) a stored `spec.credential` is an unknown field
   and the strict decode rejects it (InvalidSpec naming the path), as for any unknown field.
   During the transition both shapes are read; a Connection may not use both.
7. ACCEPTED: Prompt text unchanged. The connections section already says "Never add credentials
   yourself: they are injected by the gateway" and lists origins, not credentials; per-origin
   credentials do not change what the agent must do with the agentgateway egress.
8. ACCEPTED: Runtime contract. `runtime.ConnectionDesired` gets `OriginCredentials
   map[string]*SecretKeyRef` keyed by origin name; `Credential` stays for GitRepository (one
   remote, unchanged).
9. ACCEPTED: Egress. `AgentgatewayPolicy <c>-<o>-cred` is generated only for origins with a
   credential, from that origin's binding; names unchanged. `in: query` stays offered per origin
   (§25.4, §26.2 item 3).
10. ACCEPTED: Credentials. No change to pkg/credentials: a Credential used by any origin of a
    used Connection is consumed in the console namespace (ExternalSecret `adc-cred-<cred>`), once.
11. ACCEPTED: Delete protection and referrers need no change: the graph dedupes referrers per
    object, so a Credential used by two origins lists its Connection once (409 inUse as today).
12. ACCEPTED: Implementation order is expand/contract (new field next to the legacy one, each
    component switches, one cleanup bead removes the legacy field), so the component beads run
    in parallel without breaking `main`.
13. ACCEPTED: UI. The Connection-level "Credential" subsection moves into each origin card
    ("Inject a credential", the credential slot, in/name/format, Admin relate).
14. ACCEPTED: docs/00 §31 records the decision in this PR; the docs 02/04/05/06/07/08/10 updates
    are bead adc-2l2.11 (about 30 places).

## Findings for the later switch to kagent EgressPolicy (no decision needed now)

Checked against kagent `go/api/v1alpha3/egresspolicy_types.go` and
`docs/architecture/egress-policies.md` (kagent source on this host; pinned v1.1.0-beta1):
`destinations[] {origin, authentication {header, prefix, secretKeyRef | actorJwt}}`. Each
Connection origin maps 1:1: `origin` → `origin`, `in: header` + `name` → `header`, the text of
`format` before `{{value}}` → `prefix`, `credentialRef` / `secretRef` → `secretKeyRef` (a Secret
in the EgressPolicy's namespace, i.e. the runtime namespace: the ExternalSecret moves there, which
C12 already supports per consumer namespace). Three points outside the Connection model:

* `in: query` has no kagent counterpart (header only).
* kagent allows one credential per origin + header **per agent**: two Connections of one Worker
  that reach the same origin with different credentials conflict (`EgressGrantConflict`). The
  demo Worker has three such Connections on `https://api.github.com` (github-repo-ro,
  github-issues, github-actions, three tokens). Today the per-Connection hostnames (§25.2) keep
  them apart.
* kagent replaces a placeholder header the client must send; it does not add a missing one. The
  connections prompt section would then have to tell the agent which header to send per origin.
