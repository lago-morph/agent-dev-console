# ADR: Platform scripts take optional environment hooks that default to the owner's host behaviour

- **ID**: ADR-5ff5a63e3e
- **Status**: Draft (not yet adopted to docs/adr/)
- **Date**: 2026-12-14
- **Source retrospective**: ../2026-12-14-50.md
- **PRs covered**: #41, #45, #47, #48

## Context

The MVP platform scripts under `platform/` were written for the owner's ai-sandbox host: Docker running, direct outbound network, IPv6, cgroup v2. In December 2026 the host was off for two days and the work continued in a cloud sandbox with none of these: outbound traffic only through an authenticating HTTPS proxy with its own CA, Docker Hub rate-limited, no IPv6, cgroup v1, no outbound tunnel. The scripts had to run there without becoming different scripts, because the host remains the place where every "Done when" is finally checked, and nothing could be run on the host while the changes were made.

The review of PR #41 showed how easily the two paths blur: a kind-image version check had been relaxed for everyone, and an IPv6 patch loop died under `set -e`; both would have changed or broken the host path.

## Decision

Every adaptation of the platform scripts to an environment other than the owner's host is an optional ADC_* environment variable that changes nothing when unset.

The variables in use: `ADC_KIND_CONFIG_EXTRA`, `ADC_NODE_HTTPS_PROXY`, `ADC_NODE_CA_FILE`, `ADC_NODE_DOCKERHUB_MIRROR`, `ADC_POD_HTTPS_PROXY`, `ADC_POD_CA_FILE`, `ADC_DNS01_NAMESERVERS`, `ADC_NO_IPV6`, `ADC_SKIP_KIND_IMAGE_CHECK`, `ADC_TUNNEL_REPLICAS`, `ADC_DOCKER_BUILD_ARGS`, `ADC_PROXY_EXTERNAL_PORT`, `ADC_EDGE_GATEWAY_NS`, `ADC_GITOPS_TOKEN_FILE`. The values live outside the repository (`env.sh` in the sandbox). `platform/README.md` has a "Cloud sandbox" section that lists them.

## Alternatives considered

- **A separate set of sandbox scripts or a fork of `platform/`** — rejected: two copies drift, and what is proven in the sandbox would say nothing about the host scripts.
- **Auto-detecting the environment (proxy variable present, cgroup version)** — rejected: it changes behaviour without anyone asking, and `HTTPS_PROXY` may be set on the host for other reasons. It would also be a speculative fallback, which `00` §19.1 excludes.
- **Not running a cluster in the sandbox** — rejected for this session by the owner ("if you think it will fit, you can stand up a kind cluster"); it would have left six platform beads untouched for two days.

## Consequences

- Easier: the same scripts run in both places; a reviewer can check the host path by reading the unset branch.
- Harder: every hook is a branch that the host never exercises and the sandbox always does, so the default path is proven only by reading until someone runs it on the host. After this session nothing in `platform/` since PR #41 has run there.
- Accepted: fourteen variables of surface for an environment that is not a product target. If cloud sandboxes are not used again, the hooks can be deleted without touching the default path.
- A hook never weakens a check silently: a relaxed check is its own variable (`ADC_SKIP_KIND_IMAGE_CHECK`), not a side effect of another.

## References

- [`../2026-12-14-50.md`](../2026-12-14-50.md) — the source retrospective (phases 4 and 5).
- [`./SKILL-SPEC-441e3f7ada-cloud-sandbox-kind-cluster.md`](./SKILL-SPEC-441e3f7ada-cloud-sandbox-kind-cluster.md) — how the hooks are used.
- `platform/README.md`, section "Cloud sandbox"; `platform/kind-config-cloud-sandbox.yaml`.
- PRs #41 (hooks), #45, #47, #48 (later hooks).
