# AGENTS.md

Conventions for every agent that implements a bead of the MVP plan. The plan
lives in beads: the map of all MVP epics is in the plan epic `adc-f2v`
(`bd show adc-f2v`; live state: `bd graph --all --open`). How `bd` reaches its
database on this host is in `.claude/skills/beads/`.

## Docs baseline

Build from the docs at the baseline commit: **`00e3e90`**
(`00e3e9073d63f4d8d5065d6e4635d4e1737c7583`, bead adc-75r).
`docs/00-inputs.md` wins over every other doc; later sections supersede earlier
ones. The repo layout follows `docs/04-detailed-design.md` §2.

## Rules for every MVP epic (same text in each epic)

- Sources: docs/00-inputs.md wins (later sections supersede earlier ones).
  Build from the docs baseline commit recorded by the F0 "Docs baseline" bead.
  Where the docs disagree or are silent, do not decide: comment on the bead and
  ask the owner.
- Scope discipline (00 §19.1): build only what was asked. No speculative
  features, limits or fallbacks.
- Beads just in time: this epic's "Decompose" child creates its beads when the
  epic becomes ready. Do not create beads for an epic that is still blocked;
  the plan is revised at gates G1/G2 and reviews R1-R3.
- Bead shape: one bead = one PR one agent can finish in one session. The title
  states the outcome. The description cites the doc sections and requirement
  ids (FR/UI/DM-INV/...) it implements, the paths it owns, and "Done when" as
  named tests passing or a recorded check. Add dependencies between beads only
  where real, so siblings stay parallel. Label every bead mvp.
- Owned paths: touch only this epic's paths (listed below). A change needed
  elsewhere, above all in api/openapi.yaml or the F0 interfaces, is its own
  small bead in the owning epic.
- Tests (MVP test scope, see the F0 "MVP test scope" bead): unit tests in the
  same bead as the code; contract tests for F0 interfaces; cluster tests only
  in the slices S1-S4. docs/07 and docs/08 are a catalogue to pick from, not a
  checklist. Not in the MVP: fault injection, fuzz/property tests, install
  variants, performance tests. The PR gate must stay under about 5 minutes.
- Spike-dependent work: give the bead a dependency on the G1/G2 bead named in
  the epic; never guess a spike result.
- Credentials never go into the repo, beads, logs or command output.
- Closing: when all children are closed and the exit criteria hold, close the
  epic with the evidence. Other epics wait on it. Out-of-scope work you find: a
  new bead in the right epic, or tell the owner.

## Owned paths per epic

| Epic | Bead | Owned paths |
|---|---|---|
| F0 Foundations and contracts | adc-xq7 | `go.mod`, `Makefile`, `.golangci.yml`, `.github/**`, `AGENTS.md`, `api/**`, the F0 contract files listed under Layout (interface and error files at any depth under `pkg/`, incl. `pkg/core/**`, `pkg/inbound/routetable.go`, `pkg/inbound/webhook/verifier.go`, `pkg/secretstore/secretstore.go`, `pkg/ingress/ingress.go`), `pkg/contracttest/**`, `pkg/telemetry/**`, `web/` skeleton, `charts/` skeleton, `docs/**` (docs beads) |
| C1 Object model and storage | adc-5fz | `pkg/storage/**`, `pkg/models/**` (ModelCatalog implementation from the Helm values; the interface file is F0's), the object-model types wherever F0 put them (coordinate through F0's interface files) |
| C2 Object Store and GitOps writer | adc-8b9 | `pkg/objectstore/**` |
| C3 Authentication and PolicyEngine | adc-24f | `pkg/authz/**` |
| C4 Generator core, Prompt Renderer, Endpoint URL Resolver | adc-r6u | `pkg/prompt/**`, `pkg/endpoints/**`, `pkg/runtime/generator/**` (the neutral generator core, incl. the routing table ConfigMap `routes.go`; it may import `pkg/objectstore`), other non-interface files of `pkg/runtime/` (not `pkg/runtime/kagent`) |
| C5 Console API server | adc-b1y | `cmd/adc-console/**`, `pkg/api/**` (handlers), `api/openapi.yaml` after R0 (tell C6) |
| C6 Console UI | adc-pyt | `web/**` |
| C7 Inbound Auth Proxy and side ingress | adc-vg1 | `cmd/adc-inbound-proxy/**`, `pkg/inbound/**`, `charts/adc-inbound-proxy/**` (chart values with C9) |
| C8 Harness image | adc-5u6 | `images/harness/**` |
| C9 Helm chart adc | adc-b82 | `charts/adc/**` |
| C10 Test environment | adc-tiy | `test/**` except `test/spikes/**` |
| C11 MVP platform on a fresh kind cluster | adc-njl | `platform/**` |
| C12 Credential Store | adc-pyd | `pkg/credentials/**` |
| C13 Runtime Adapter core | adc-6yi | `pkg/runtime/kagent/**`, own sub-package (agreed in the first adapter Decompose bead); `pkg/manifest/**`; `pkg/secretstore/eso/**` (secret-store backend point) |
| C14 Runtime Adapter egress | adc-mk9 | `pkg/runtime/kagent/**`, own sub-package |
| C15 Runtime Adapter inbound | adc-bbt | `pkg/runtime/kagent/**`, own sub-package (`pkg/runtime/kagent/inbound`); `pkg/ingress/gatewayapi/**` (ingress backend point) |
| S1-S4 slices | adc-cy3, adc-2zg, adc-80w, adc-bvw | no paths of their own: a defect fix touches the owning component's paths and says so in the bead |
| ACC Acceptance | adc-cqp | `docs/install/**`, `test/acceptance/**` (if the MVP test plan puts it there), fixes as named in each bead |
| Spikes | adc-6qj | `test/spikes/**` |

## Layout

One Go module, `github.com/lago-morph/agent-dev-console` (Go 1.27):

- `cmd/adc-console`, `cmd/adc-inbound-proxy`: the two binaries (composition roots).
- `pkg/api`, `pkg/authz`, `pkg/objectstore`, `pkg/storage` (+ `pkg/storage/configmap`),
  `pkg/credentials`, `pkg/runtime` (+ `pkg/runtime/generator`, the generator core, and
  `pkg/runtime/kagent`, the kagent adapter: sub-packages `agent`, `egress`, `inbound`,
  `sessions`), `pkg/manifest` (+ `pkg/manifest/manifesttest`: ownership labels and
  serialisation of generated objects, golden helpers), the backend points of docs/04 §4.4
  `pkg/secretstore` (+ `pkg/secretstore/eso`) and `pkg/ingress` (+ `pkg/ingress/gatewayapi`),
  `pkg/endpoints`, `pkg/inbound`, `pkg/prompt`, `pkg/telemetry`.
- The F0 contract (bead adc-zrd; docs/04 §4.1, §4.2): `pkg/core` (common types),
  `pkg/core/errs` (typed errors), `pkg/apis/console/v1alpha1` (object model,
  docs/05 §3), the interface files in the packages above, `pkg/models`
  (ModelCatalog), `pkg/inbound/webhook` (WebhookVerifier), the routing
  table `pkg/inbound/routetable.go` (with `SetHashes`), the backend-point
  interfaces `pkg/secretstore/secretstore.go` and `pkg/ingress/ingress.go`. A change to these
  files is a bead in F0. `core.Manifest` (alias `runtime.Manifest`) lives in
  `pkg/core` so that the generator core `pkg/runtime/generator` can import
  `pkg/objectstore`. Provisional contract decisions of R0 (bead adc-mee):
  `docs/owner-review/2026-12-14-orch/adc-mee.md`. kagent is the only runtime
  (docs/00 §32): `pkg/runtime` (RuntimeAdapter, SessionReader) is the seam the
  console core is tested through with fakes, not a runtime selector. The
  adapter holds only the code that reconciles console objects with kagent
  objects (docs/00 §34; ADR-016, adc-eye.19): the kagent objects and the
  agentgateway objects that wire kagent agents. The secret store, the ingress
  side routes and the routing table are outside it (docs/04 §4.4), wired as
  `generator.Backends` in `cmd/adc-console/compose.go`.
- `web/`: Console UI, React + TypeScript + Vite, Vitest.
- `charts/adc`: Helm chart.
- `images/harness`: harness image.
- `test/`: cross-package and cluster tests; `test/spikes/**` is the spike epic's.

Import rules (enforced by `depguard` in `.golangci.yml`; `make lint` fails on a
violation):

- kagent and agentgateway Go modules (`github.com/kagent-dev/...`,
  `github.com/agentgateway/...`) only in `pkg/runtime/kagent`.
- `pkg/runtime/kagent` and `pkg/storage/configmap` are imported only by
  themselves and by `cmd/**`; everything else uses the interfaces in
  `pkg/runtime` and `pkg/storage`, so the console core is tested with fakes.
- The backend-point implementations follow the same rule (docs/04 §4.4.1
  item 3): `pkg/secretstore/eso` (rule `secret-store`) and
  `pkg/ingress/gatewayapi` (rule `ingress-backend`) are imported only by
  themselves and by `cmd/**`; everything else uses `secretstore.Generator`
  and `ingress.Generator`.
- `pkg/contracttest` (suites, fakes, test servers) is imported only by
  `_test.go` files.
- `pkg/inbound` and `cmd/adc-inbound-proxy` import neither `pkg/authz` nor the
  console API packages (`pkg/api`, `cmd/adc-console`).

## Build, lint and test

```sh
make build      # go build ./... and bin/ binaries; web build
make lint       # golangci-lint (incl. import rules); oxlint + tsc; helm lint of both charts; lint of api/openapi.yaml
make test       # go test ./...; vitest; chart render tests (go test ./charts/... with helm)
make generate   # code generated from api/openapi.yaml (checked in): Go server stubs, web/ types
make golden     # golden / envtest stage: go test -tags envtest (API server from pinned envtest binaries)
make            # build lint test
make harness-check  # build images/harness from the pinned base and run its structure check (needs Docker)
make clean      # removes bin/, web/dist, web/node_modules, api/node_modules, .cache/
```

Each tool (`go`, `golangci-lint`, `npm`, `helm`) runs from `PATH` when it is
installed, otherwise in a pinned Docker image (versions and digests at the top
of the `Makefile`); `DOCKER=1 make ...` forces the images. Docker runs use your
uid and keep caches in `.cache/` (gitignored). Tool pins: Go 1.27.5,
golangci-lint v2.16.0, Node 22.22.0, Helm 3.16.4. Unit tests sit next to the
code (`*_test.go`, `web/src/**/*.test.tsx`).

`api/openapi.yaml` is the contract between the API server and the UI (docs/04
§4.3). After changing it run `make generate` and commit the result:
`pkg/api/openapi.gen.go` (oapi-codegen v2.9.0, pinned as a `tool` in `go.mod`)
and `web/src/api/schema.gen.ts` (openapi-typescript 7.13.0, pinned in
`api/package.json` with the linter, Redocly CLI 2.91.0). Never edit the
generated files.

Platform versions (Kubernetes, Calico, Gateway API, agentgateway, kagent,
ESO, Vault, cert-manager, external-dns, ...) are pinned in
`platform/versions.yaml`, with image digests. Read them from there; do not
choose a version yourself.

Cluster tests run only in the slices S1-S4 (see the epic rules) on a kind
cluster of this repo, named `agent-dev-console-<name>`.

## Host rules (ai-sandbox)

- Before any `kind` or `kubectl` command read the `kind` skill: list the
  existing clusters, name yours `agent-dev-console-<name>`, always pass
  `--context kind-<cluster>`, never `kubectl config use-context`, never touch
  another repo's clusters.
- Use the shared `kubectl` (and kind, Docker) that ai-sandbox installs; never
  install, download or build another one. If it is missing or the wrong
  version, stop and ask the owner.
- Docker is the host's engine: use it as it is; never install or reconfigure it.
- Never print credentials or write them to logs, command output, files, beads
  or the repo.
- Beads: follow `.claude/skills/beads/`; never run `bd init`, `bd dolt ...`,
  `bd doctor --fix` or `bd migrate` on this host.
