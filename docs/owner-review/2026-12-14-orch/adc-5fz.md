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
