# C5 Console API server (adc-b1y): provisional decisions, 2026-12-14

The owner was away; these choices were made so that work could go on. Each item: question,
options, choice, why, what changes if the owner picks otherwise, cost of rework.

## adc-b1y.2 Server skeleton

1. **Problem code of a 405.** A path of the API called with a method that has no operation
   (e.g. `POST /api/v1/models/providers`, IT-API-41 "write verbs 405") must be answered, but
   `Problem.code` (04 §4.3.3) has no value for it.
   Options: (a) 405 with code `notFound` and an `Allow` header; (b) add `methodNotAllowed` to
   the enum (OpenAPI change, C6 regenerates); (c) a plain-text 405.
   Choice: (a). Why: no contract change; the UI never sends such requests.
   If otherwise: (b) is one enum value plus one line in `pkg/api/problem.go` (bead adc-b1y.8).
   Cost: trivial.

2. **Where the login returns to.** `Authenticator.BeginLogin` takes a `returnTo` (R0 item 18),
   but `GET /auth/login` has no parameter in `api/openapi.yaml`.
   Options: (a) query parameter `returnTo`, accepted only as a path of the console (no scheme,
   no host, not `//`), else `/`; (b) always `/`.
   Choice: (a), and the parameter is to be added to the OpenAPI document in adc-b1y.8.
   Why: it is what the interface was changed for; restricting it to local paths prevents an
   open redirect. If otherwise: drop one line. Cost: trivial.

3. **Bad parameters other than a missing `X-ADC-Base-Commit`.** The generated binder rejects
   e.g. a query parameter given twice. Choice: 422 `validation` with field code
   `InvalidParameter` and the parameter name as path (the API has no 400). Cost to change:
   trivial.

4. **`UnavailableError` for `argocd` / `runtime`.** `Problem.code` has no value for them.
   Choice: 503 `internal`. They do not occur on the MVP API paths (ArgoCD status is withdrawn;
   the runtime dependency is only between generator and adapter). Cost: trivial.

5. **Operations not implemented yet** answer 501 `internal` until their bead lands (the
   generated interface must be complete to compile). Removed with the last C5 bead.

6. **Test dependency `github.com/getkin/kin-openapi`** (already in the module graph through
   oapi-codegen) is now a direct requirement in `go.mod` (an F0 path): the API harness validates
   every response against `api/openapi.yaml` with it (IT-API-08). Cost to change: the harness only.

## adc-b1y.3 Read operations

7. **Manifests in git that do not decode** (out-of-band edits; `Snapshot.List` returns them as
   entries with `Error` and no object). `Metadata.decodeError` exists, but an entry carries no
   name or path to show. Choice: left out of lists for now. If the owner wants them listed:
   `objectstore.Entry` needs the file path (F0 interface change, C2) and the API shows
   `{name: <file id>, decodeError}`. Cost: small.

8. **`?q=` and `?sort=`** (04 §4.3.1 names them without details). Choice: `q` is a
   case-insensitive substring of name or description; `sort=updatedAt` is most recent first,
   `name` (default) ascending. Cost to change: one line each.

9. **A reference to an id that is not in the tree** (only after an out-of-band edit) is shown with
   the id as its name, so the response still validates. Cost to change: trivial.

10. **`metadata.labels`** (04 E6, `WriteMetadata.labels`): the object model has nowhere to store
    labels (`storage.Record` has none, 05 §2.0 envelope labels are the console's own). Choice:
    reads never return labels; what a write does with them is decided in adc-b1y.4. If labels
    are wanted: a field in the object model (C1) and the codec. Cost: small to medium.

11. **`allowedActions.denialHints`** ("why update / delete are false"): the PolicyEngine's
    `AllowedActions` carries no reasons, so the hints are the reasons of
    `AuthorizeChange(p, obj, nil)` (a delete), which name the adminEdit flag that blocks both.
    Cost to change: small.

12. **`usedBy.runtimeAgents`**: for a Model the number of Workers using it (one Runtime Agent
    each); for an Endpoint the number of Runtime Agents of its subscribing Workers; absent for
    other kinds. Cost to change: small.

13. **Graph per request.** The API rebuilds the object graph (`pkg/storage/graph`) from the
    snapshot's stored objects for every request, so names, flags, associations, referrers and
    the in-use rule are computed the same way for the real store and the fake. Fine at MVP
    scale; if it is ever slow, the store's snapshot can cache the graph. Cost: small.

## adc-b1y.4 Mutation pipeline

14. **`metadata.labels` in a write** (see item 10: nowhere to store them). Options: (a) reject
    non-empty labels with 422 `LabelsUnsupported`; (b) accept and drop them silently.
    Choice: (a): nothing is lost silently and nothing needs migrating if labels are added later.
    Cost to change: one line.

15. **Ids of egress rules submitted without one** (DM-INV-17, FR-206: "the console assigns
    one"). Choice: `r<n>`, the smallest n not used in the origin; submitted ids are kept.
    Cost to change: one function.

16. **Per-object rules through the codec.** 04 §3.2 step 5 runs the kind's rules "via
    `ObjectCodec.Decode`". `pkg/api` may not import `pkg/storage/configmap` (depguard), so the
    codec is a dependency (`Deps.Codec`) wired by `cmd/adc-console` (adc-b1y.9); the pkg/api
    tests run without it. The per-kind rules are proven at the HTTP boundary in adc-b1y.5.

17. **Cross-object validation before C1's `pkg/storage/validate` (adc-5fz.6) lands:** duplicate
    names per kind (also on the merged tree, IT-API-56) plus `generator.Generate` (references,
    Runtime Agent ids, DM-INV-02/-05). adc-b1y.5 swaps in C1's validation. Until then the
    Connection / GitRepository shared name space (DM-INV-04) and credential type checks
    (DM-INV-14/-34) are not enforced. Cost: none extra (planned).

18. **PATCH with only `flags` or only `spec.permissions`.** 04 §4.3.1 rejects a request whose
    `spec.permissions` differs from `flags`. A merge patch starts from the current
    representation, which has both; choice: the one the patch sets wins and the other follows.
    Cost to change: trivial.

19. **Commit summary of E11** (`flags: <flag> <old> -> <new>`, UC-11): one entry per changed
    flag, joined by `, `; `flags: unchanged` when nothing changes (still one commit, as every
    write). Cost: trivial.

20. **`affectedWorkers` of E11** ("Workers currently associated", UC-11 2a): Workers that hold
    the object, and for a Credential also the Workers that hold a Model, Connection,
    GitRepository or Endpoint using it. Cost to change: one function.

## adc-b1y.6 Credential values

21. **A Credential delete whose value delete fails** (04 §4.3.5 E8: "the value is deleted after
    the merge succeeds"). The object is already gone and the user cannot retry the delete.
    Choice: 200, the failure is logged (orphan value `adc-push-<id>` remains). Options: 503 with
    the commit done (confusing: retry finds nothing). If the owner wants a retry path: a sweep
    of orphan values (withdrawn in r7) or a 503 that names the leftover. Cost: small.

22. **Validate and authorize before `Put` on a create with value** (04 §4.3.5: validate +
    authorize, Put, commit). Build is pure, so it runs once on the base snapshot before `Put`
    and once more inside `Mutate`; the new id is chosen before both so that `Put` and the
    committed object name the same `adc-push-<id>`. Cost to change: none (internal).

23. **The compensating `Delete` after a failed create also fails**: the response carries
    `valueStored: true` and the failure is logged. Otherwise the create Problem has no
    `valueStored`. Cost: trivial.

24. **E12 "last writer / time from git"**: the last change commit touching the Credential's
    file (any change, not only value writes; a value write commits only `valueVersion`, so it
    is always the latest for a value change). Cost to change: needs the history per field
    (C2). Small.

## adc-b1y.7 Config and form reads

25. ACCEPTED: **E37 hints.** `NoModels` when the Worker has no Runtime Agents; `NoEnabledEndpoint`
    when no subscribed Endpoint is enabled (also with zero subscriptions); `WebhookInputOnly` once
    in `hints` when any subscribed Endpoint is a webhook (`EndpointUrl` has no per-entry hints).
    Cost to change: one line each.

26. ACCEPTED: **E44 subscribers of a disabled Endpoint** are listed (worker, runtimeAgent) without
    URLs, symmetric to E37's `disabled` entries; `sides` is empty. Cost: one line.

27. ACCEPTED: **E2 `inbound.<side>.ingress` / `dns`** are true iff the Helm block
    `inbound.<side>.ingress` / `.dns` is set (the generator writes a route only then).
    `disabled` in E37 means neither side flag is set; a set side without a Helm base URL just has
    no URL. Cost: trivial.

28. ACCEPTED: **PUT / PATCH / DELETE on `/api/v1/models/providers`** are 405 (`Allow: GET`), not
    Model operations on the reserved name `providers` (IT-API-41). Cost: trivial.

## adc-b1y.5 Per-kind save rules

29. ACCEPTED: **Field codes of C1's cross-object rules.** `pkg/storage/validate` reports Runtime Agent
    ids as `RuntimeAgentIdTaken` / `RuntimeAgentIdInvalid`; docs/04 §4.3.3 and IT-API-50 name
    `RuntimeAgentNameCollision`, so the API maps both to the generator's documented codes
    (`RuntimeAgentNameCollision` / `RuntimeAgentNameInvalid`). Duplicate names are now C1's
    `NameTaken` (was the API's own `DuplicateName`; neither is documented). Cost to change: one
    switch.

30. ACCEPTED: **Which violations block a save.** `validate.Tree` is called with the changed object
    (by its name after the change) so a save is refused only for violations that involve it, not
    for older out-of-band problems elsewhere in the tree; the same on the merged tree. A delete
    passes the deleted ref (nothing to report; the in-use rule covers references). Cost: trivial.
## adc-b1y.9 Composition root

31. ACCEPTED: **How the console reads its configuration.** It reads one YAML file (`--config`,
    default `/etc/adc-console/config.yaml`) that holds the Helm values it uses, under the same keys
    (`namespaces`, `gitops`, `runtime`, `endpoints`, `inbound`, `models`, `defaults`, `secrets`,
    `gitRepositories`). Other keys are ignored. The chart (C9) renders these keys into a ConfigMap.
    Process settings are flags: `--namespace` (default `$POD_NAMESPACE`), `--clone-dir`,
    `--git-token-file` (the mounted gitops token, read on every remote command),
    `--ui-dir`, `--listen :8080`, `--health-listen :8081`. Cost to change: the loader only.

32. ACCEPTED: **The git user name for HTTPS** is `x-access-token` and the token file is the
    password (this works with GitHub tokens). Cost: one line.

33. ACCEPTED (downgraded 2026-12-14 under the owner's question bar: a temporary internal
    start-up switch, removed once the wiring beads land; items 34 and 36 already narrowed it):
    **`--dev-fakes`.** Until C3/C12/C13 are wired (.10-.12), the binary starts only with
    `--dev-fakes`. That flag makes every request the admin `dev`, keeps credential values in
    memory, and generates one placeholder ConfigMap per Runtime Agent. Without the flag, start-up
    fails and names the flag. This is a security-relevant switch: the chart must never set it.
    The flag is removed once the wiring beads land.

## adc-b1y.10 Authenticator and PolicyEngine

34. ACCEPTED: **OIDC wiring.** The console always uses the real OIDC Authenticator (C3), so
    `--dev-fakes` (item 33) now covers only the CredentialStore and the RuntimeAdapter. The
    callback URL is `<endpoints.external.url>/auth/callback`. The client secret, the session key
    and the admin subject list (ConfigMap `adc-admins`) are files given by flags
    (`--oidc-client-secret-file`, `--session-key-file`, `--admin-subjects-file`). Without a session
    key, a random key is used per process, so every restart ends all logins. `auth.oidc.issuerURL`
    and `clientID` are required at start-up. Cost to change: flags only.
## adc-b1y.8 OpenAPI refinements

35. ACCEPTED: **Contract refinements left by R0.**
    - `FieldError.code` lists the known codes in its description and in `x-known-values`. It stays
      an open string, so new rules do not break clients.
    - `KindDefaults.endpoint` is now `EndpointKindDefault`, whose `other` holds the typed booleans
      `internal` / `external`. The other kinds' `KindDefault` has no `other`.
    - `EndpointResource.spec` requires `internal` / `external` (allOf over `EndpointSpec`).
    - The `ModelSpec.fields` description states each value form. A `json` field is a JSON object,
      not a string.
    - `GET /auth/login` documents `returnTo` (item 2).
    - Item 1 is revised: a 405 now has Problem code `methodNotAllowed`.
    - `UsedBy.referrers` and `Provider.label` are **not** added, because no doc section asks for
      them (04 §4.3.2 `ProviderDTO` has no label, and E9 is the referrer list).
    Cost to change: one schema each, plus `make generate`.

## adc-b1y.11 CredentialStore

36. ACCEPTED: **CredentialStore wiring.** The console always uses the C12 CredentialStore
    (`pkg/credentials/kubesecret`, docs/04 §3.5, §4.2.6) on the console namespace, with the
    in-cluster Kubernetes client of its service account (the chart's Role `adc-console`: get,
    create, update and delete on secrets). The in-memory credential fake is removed, so
    `--dev-fakes` (item 33) now covers only the RuntimeAdapter, and start-up outside a cluster
    fails, naming the CredentialStore client. There is no kubeconfig flag for running outside a
    cluster, because no doc asks for one. Cost to change: one flag in `cmd/adc-console`.
37. ACCEPTED: **Bead dependency.** adc-b1y.11 depended on epic adc-pyd, which stays open only for
    its envtest bead. The dependency now points to adc-pyd.1 (closed), the bead that delivered
    `pkg/credentials/kubesecret` (PR #109).

## adc-b1y.13 models-check

38. ACCEPTED: **`adc-console models-check` behaviour.** The subcommand takes the flags the chart's hook
    Job passes. It reads only `models`, `inbound` and `defaults` from both files and requires no other
    key. The console-object ConfigMaps are listed with the label `console.adc.dev/managed=true`. Only
    the Model and Endpoint ConfigMaps are decoded, through the configmap codec, with the envelope
    labels and annotations alone, so the metadata the cluster and Argo CD add is ignored.
    - A Model or Endpoint that does not decode fails the check with an error naming the ConfigMap,
      because it cannot be verified.
    - Output is one line per blocking object, `<Kind> <name> uses <what>, which the new values
      remove`, on stdout, with exit code 1.
    - The subcommand follows the global flags, because the image's entrypoint puts `--ui-dir` before
      the container args.
    Cost to change: one file in `cmd/adc-console`.

## adc-console reads the adc-config shape of charts/adc

39. ACCEPTED: **Configuration file as the chart renders it (C9 comment on adc-b1y.9, adc-b82.md
    item 11).**
    - The chart starts the console with only `--config=/etc/adc/config/values.yaml`. The console now
      reads `consoleNamespace` and `mounts.{adminSubjects, gitopsToken, oidcClientSecret, workDir}`
      from that file.
    - A flag that is set still wins. The namespace falls back to `$POD_NAMESPACE`.
    - The GitOps clone is `<mounts.workDir>/repo`.
    - The default of `--config` is the chart's path.
    - `TestChartConfig` reads `cmd/adc-console/testdata/adc-config.yaml`, which charts/adc renders
      with `ci/values-mvp.yaml`. Re-render it when the chart's configuration changes.
    Cost to change: one function in `cmd/adc-console`.

## adc-b1y.12 (kagent RuntimeAdapter wired)

40. ACCEPTED: `--dev-fakes` and the placeholder adapter are removed; nothing else used them
    (the chart never set the flag). `runtime.adapter` other than `kagent` is a start-up error.
41. ACCEPTED: the console needs `secrets.storeRef.create` to tell the chart's Kubernetes-backed
    store (no PushSecret) from an outside store; adc-config now carries it (chart one-liner,
    bead in C9 shipped with this PR). Absent/false = outside Kubernetes (PushSecret), which is
    the MVP's platform-store setting.
