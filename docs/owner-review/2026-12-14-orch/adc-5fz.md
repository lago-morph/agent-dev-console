# C1 object model and storage (adc-5fz): provisional decisions, 2026-12-14

The owner was away and asked for decisions without waiting. Each item gives the question,
the options, the choice, why, and what changes (with the rework cost) if the owner picks
another option. Order of authority: `docs/00-inputs.md` > `04` > `05`.

## Decompose (adc-wdk)

1. **Where the invalid fixtures live.** `10` §6.1 puts one invalid fixture per DM-INV in
   `test/fixtures/console/invalid/`, but `test/**` belongs to C10 (AGENTS.md).
   Options: (a) `pkg/storage/configmap/testdata/invalid/` (C1's path); (b) a C10 bead to
   create the directory and C1 adds files there.
   Choice: (a). Why: the fixtures are unit-test input of the codec; Go's `testdata`
   convention; no cross-epic bead. If otherwise: move the directory and change one path in the
   test. Cost: minutes.

## Model catalog (adc-5fz.1)

2. **`models.FieldDef` has no `required`.** `05` §3.2.1 (Q-52) and `api/openapi.yaml`
   `ModelFieldDef.required` have it; the F0 interface file `pkg/models/catalog.go` does not.
   Choice: the catalogue reads `required` from the values and enforces it in `Check`
   (missing required field: `FieldNotAvailable`); `Providers()` cannot report it until the
   F0 bead adc-xq7.2 adds `FieldDef.Required`. The MVP chart ships no required field, so
   nothing visible depends on it. Cost to finish: one line plus a test.
3. **Order of the fields in `Providers()`.** The provider's own fields in values order,
   then `models.commonFields` (OpenAPI: "Field definitions of the provider, including the
   common fields"). Providers in the fixed order anthropic, bedrock, openai (`00` §19.4),
   since a Helm map has no order. Cost to change: trivial.
4. **Value types in `Check`.** `decimal` only as a string matching `-?[0-9]+(\.[0-9]+)?`
   (`05` §3.2 "stored as string", OpenAPI "a `decimal` is a string"); a JSON number is
   rejected. `integer`: a JSON number without fraction. `json`: a JSON object (any values).
   Alternative: also accept numbers for `decimal` and let the API convert them. If the
   owner wants that: C5 converts before `Check`, or `Check` accepts both. Cost: small.
5. **Input of `NewModelCatalog`.** A `models.Values` struct with the Helm key names
   (`commonFields`, `providers.<p>.models|fields`), decoded by whoever reads the console
   configuration (C5 / C9 own the configuration file). Start-up errors name the Helm key.
   Also rejected (not listed in IT-MCAT-04 but needed for an unambiguous catalogue): a field
   name defined twice for one provider (incl. the common fields), `values` on a non-enum
   field, an empty model id. Cost to change: small.
6. **`Removed` also reports a removed provider** (`provider openai`), besides model ids,
   fields and enum values. A field whose type changes is not reported (the docs list only
   removals). Cost to change: small.

## ConfigMap codec (adc-5fz.2)

7. **No `change-id` or sync-wave annotation.** `07` IT-CODEC-01 and `04` §3.4 / §4.2.5 still
   name them; `05` §2.0 / §2.1 (r7, A-28) withdrew both. Choice: the envelope of `05` §2.0
   exactly (kind and schema-version annotations only). If the owner wants them back: two
   annotations in `Encode`, goldens regenerated. Cost: small.
8. **YAML library.** Canonical serialisation needs key order (Go struct order) and literal
   block scalars, which `sigs.k8s.io/yaml` cannot give. `go.yaml.in/yaml/v4` was already in
   the module graph (indirect); `go.mod` now lists it as a direct dependency (an F0 file;
   no version change). Cost to swap: the codec's encode/decode helpers only.
9. **How strict `Decode` is.** Any label or annotation besides the six of `05` §2.0, any
   metadata besides `name`, `namespace`, `labels`, `annotations` (e.g. `uid`), a namespace
   other than the console namespace, and any top-level key besides `apiVersion`, `kind`,
   `metadata`, `data` are `EnvelopeInvalid`. Free labels (FR-033) are "proposed" only and not
   built. Alternative: ignore unknown metadata. If the owner wants free labels: carry them
   in `storage.Record` and write them back. Cost: small.
10. **Defaults on decode.** A missing `adminEdit` / `adminConnect` is filled from the
    configured `defaults.<kind>.permissions` (A-43); a missing Credential `valueVersion` gets
    its schema default `1` (`05` §3.1 marker). Nothing else (Endpoint sides, Model fields)
    is filled (IT-CODEC-04). The backend refuses to start without permission defaults for
    every kind.
11. **Logical object type.** `storage.Record` (kind, id, name, schema version, envelope
    annotations, `Spec` = pointer to the v1alpha1 `<Kind>Spec`) is what `Decode` returns and
    what callers pass to `Encode`; any `storage.Object` whose `SpecAny` is the kind's spec
    type is accepted. Model `fields` JSON values are written with sorted object keys.

## Object graph (adc-5fz.3)

12. **Association details the docs leave open.** Role of the GitRepository credential (AS-9):
    `credential.gitRepository` (pkg/core names the other roles). Canonical order: chain items
    in chain order, then `model`, `connection`, `gitRepository`, `endpoint` entries each
    sorted by target name, then the credential slot. AS-9 `Attrs` always carry the four keys
    `scheme`, `username`, `headerName`, `format` (empty when unset). A reference to an id that
    does not exist keeps an empty target name and blocks nothing (cross-object validation,
    DM-INV-06, reports it). Two Runtime Agent ids that clash (DM-INV-05 violated) resolve to
    the first Worker in name order. Cost to change any of these: small (C1, and C3 if it
    relies on the role name).

## Per-object validators (adc-5fz.4)

13. **No JSON Schema / CEL engine.** `05` §2.5 / §9 say the console evaluates the kind's JSON
    Schema with CEL rules generated from the Go markers; R0 item 1 left `ObjectCodec.Schema`
    out. Choice: `pkg/storage/validate` implements each marker and CEL rule of the v1alpha1
    types as Go code (enums, patterns, required fields, credential slots, the Endpoint CEL
    rules, DM-INV-01/20/33/39/41 shape/42). Why: no CEL library or schema generator to pin,
    one place for the rules, nothing in the MVP reads the schema. If the owner wants the
    generated schema: add controller-gen + a JSON Schema validator and drop the duplicated
    rules. Cost: medium (one bead).
14. **Error codes on Decode vs on save.** The codec contract allows only `EnvelopeInvalid`,
    `UnsupportedSchemaVersion` and `InvalidSpec` from `Decode`; the API needs specific codes
    (`ReservedName`, `CredentialRequired`, ...). Choice: `validate.Object` returns the
    specific codes; `Decode` reports the same findings as `InvalidSpec` with the specific
    code at the start of the message. C5 calls `validate.Object` on save. Cost to change:
    small.
15. **Codes the docs do not name.** Model without credential or with both: `CredentialSlotInvalid`;
    Endpoint `webhook` / `bearer-token` without credential: `CredentialRequired`, with both:
    `CredentialSlotInvalid`; `open` with one: `CredentialForbidden`; Model without
    `baseUrl`: `BaseUrlRequired`; name, enum, pattern and required-field violations:
    `InvalidSpec`. A Model named `providers` is `ReservedName` here (R0 item 11).
16. **Rules added on top of the markers.** A stored Model field with an empty value (`null`,
    `""`) is `InvalidSpec` (`00` §19.4 "a field with no value is not stored"); Credential
    `type` / `source` immutability (CEL `oldSelf` rules) is `validate.Change(before, after)`,
    for C5's update path. Endpoint `internal` / `external` "required in spec.yaml" is not
    checked on read (a missing key reads as `false`); the API writes both on create.

## Per-object validators, second set (adc-5fz.5)

17. **Schema defaults of the Connection credential binding on decode.** The markers
    `+kubebuilder:default` of `in` (`header`), `name` (`Authorization`) and `format`
    (`Bearer {{value}}`) are applied by `Decode` when the key is missing, like Credential
    `valueVersion` (decision 10). `in: query` stays allowed by the logical schema (its marker
    enum); the API offers only `header` (R0 item 9, A-56). Cost to change: small.
18. **Duplicate entries in Worker reference lists.** `modelRefs`, `connectionRefs`,
    `gitRepositoryRefs` and `endpointRefs` are `listMapKey=id`: a second entry with the same
    id is `InvalidSpec` at `spec.<list>[i].id` (DM-INV-38 for `endpointRefs`). A Prompt may
    appear more than once in the chain (AS-1 "same Prompt may repeat").

## Per-object view for the ObjectStore (adc-5fz.8)

19. **Shape of the view.** `graph.View(o storage.Object, names func(kind, id) (string, bool))
    (core.Object, error)` in `pkg/storage/graph`, sharing the association code of `graph.New`;
    the result embeds the `storage.Object` it was built from, so `Mutation.Build` can return
    it for the codec. The `names` parameter is an unnamed func type (`pkg/storage` cannot
    import `store.NameLookup` without an import cycle), so the composition root passes a
    one-line closure as `store.Config.View`. A spec whose type is not the kind's v1alpha1
    spec is an error (the store lists it as a broken entry); `graph.New` still panics on it.
    `DeepCopyObject` copies the stored object as a `storage.Record` with the spec copied
    through its JSON form (the v1alpha1 types have no generated DeepCopy). Cost to change:
    small.

## Cross-object validation (adc-5fz.6)

20. **Field codes the docs do not name.** `NameTaken` (DM-INV-04), `ReferenceNotFound`
    (DM-INV-06, -38), `RuntimeAgentIdInvalid` (DM-INV-02), `RuntimeAgentIdTaken` (DM-INV-05),
    declared in `pkg/storage/validate` (not in the F0 file `pkg/core/errs`); DM-INV-14 / -34
    use the existing `CredentialTypeMismatch`. If the owner names other codes: rename the
    constants. Cost: trivial.
21. **Which violations a save reports, and their paths.** `validate.Tree(objs, changed...)`
    checks the whole tree after the change; with `changed` given it reports only violations
    involving a changed object (on the object itself, or a Runtime Agent id whose Worker or
    Model changed, so a Model rename that breaks a Worker's id is caught). This keeps a save
    from failing on unrelated out-of-band damage. Paths are plain (`spec.modelRefs[0].id`) for
    `changed[0]` (the primary object) and `<Kind>/<name>.<path>` for any other object.
    Alternative: report everything (a tree broken out-of-band blocks every save) or only the
    primary object (misses a rename's effect on Workers). Cost to change: small.
22. **DM-INV-04 reports every holder of a duplicated name**, each naming the other's id;
    a reference to an id of another kind is `ReferenceNotFound` with the message naming what
    the id is.

## Per-kind defaults (adc-5fz.7)

23. **Every kind and both flags are required in `defaults`.** `defaults.Parse` fails at
    start-up when a kind, `permissions`, `adminEdit` or `adminConnect` is missing (the chart
    ships all of them and Helm merges user values over them). The `authz.KindDefaults` doc
    comment mentions "a kind missing from the Helm values gets the chart's shipped default",
    but `05` §2.2.1 forbids hard-coded kind defaults, and the codec and PolicyEngine refuse to
    start without every kind. Cost to relax: small.
24. **`ApplyCreate` works on the JSON object of the spec** (`map[string]any`), not on the
    v1alpha1 struct: Endpoint `internal` / `external` are plain `bool` there, so "absent" is
    only visible in the request. Other defaults are `KindDefault.Other` (a spec fragment, as
    OpenAPI `KindDefault.other`), merged key by key where absent. Cost to change: small.
25. **Allowed other entries:** only `endpoint.internal` / `endpoint.external` (booleans);
    any other key under `defaults.<kind>` (e.g. the withdrawn `maxBodyBytes`) is a start-up
    error naming the key. All errors are reported at once, sorted.
