# test/

Tests that span packages or need a cluster. Unit tests live next to the code
(`*_test.go`, `web/src/**/*.test.tsx`).

- `test/spikes/**` belongs to the spike epic (adc-6qj); do not edit it here.
- Everything else under `test/` belongs to epic C10 (test environment: stubs,
  cluster smoke harness, fixtures), see AGENTS.md.
- `test/smoke/`: the slice smoke harness, `make -C test smoke SLICE=<n> CONTEXT=<ctx> ...`
  and `make -C test canary CONTEXT=<ctx> ...` (`test/Makefile`). The checks of slice `<n>`
  are in `test/smoke/s<n>/` and are written by the slices. See `test/smoke/README.md`.
- `test/stubs/`: the stub services (echo-origin, stub-llm, a2a-caller, hook-sender,
  agent-recorder, stub-mcp, and the test IdP mock-oidc) and
  `test/stubs/deploy/install.sh <context>` / `smoke.sh <context>`, which install and check them
  in namespace `adc-stubs`. See `test/stubs/README.md`.
- `test/acceptance/`: the acceptance-only checks of the MVP and the demo setup scripts. See
  `test/acceptance/README.md`.
- `test/canary/`: the canary scanner the smoke harness runs. See `test/canary/README.md`.

How to recreate the clusters and services these tests run against: `docs/test-infrastructure.md`.
