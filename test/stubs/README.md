# test/stubs: the test stub services

Stub services of `docs/08` §3.3, Python 3.13 stdlib, one directory each (code, Dockerfile,
README) plus the shared `_lib/`. The MVP uses four of them (`docs/10` §6.1 row C10, bead
adc-tiy.1); `agent-recorder` and `stub-mcp` exist from the spikes and are deployed only when named.

## Install on a cluster

Needs `docker`, `kind`, `kubectl` and `jq` on `PATH`, and the cluster's ClusterIssuer
`adc-private-ca` (platform area net) for echo-origin's HTTPS listener.

    test/stubs/deploy/install.sh <context>   # build images, kind load, apply, issue the certificate
    test/stubs/deploy/smoke.sh <context>     # PASS/FAIL per check; exit code = failures

`<context>` is required and must be `kind-agent-dev-console-<name>` (AGENTS.md host rules); any
other context is refused. Every `kubectl` call names it; the current context is never switched.
`install.sh` is idempotent: a re-run rebuilds the images and restarts only the Deployments whose
image changed (pod annotation `adc.dev/image-id`).

| Variable (`install.sh`) | Default | Meaning |
|---|---|---|
| `STUBS` | `echo-origin stub-llm a2a-caller hook-sender` | the stubs to build and deploy. A listed test that needs another existing stub names it here, e.g. `STUBS=agent-recorder` for the SP-30 re-run (`docs/10` §5) |
| `CERT_WAIT` | `0` | seconds to wait for ClusterIssuer `adc-private-ca`; when it is missing after that, echo-origin serves HTTP only until `install.sh` is re-run |
| `ADC_DOCKER_BUILD_ARGS` | none | extra `docker build` arguments, split at spaces, for a host whose builds need them (e.g. `--build-context` to take the pinned base image from a mirror) |

Not wired into `platform/up.sh`. The dev cluster's copy of these scripts
(`deploy/dev-cluster/platform/stubs/`, spike epic adc-6qj) is unchanged.

## Names

Namespace `adc-stubs`. Images `adc-stub-<name>:dev` (base `python:3.13-slim`, pinned by digest in
each Dockerfile), `imagePullPolicy: IfNotPresent`, loaded with `kind load docker-image`. All pods
run as UID 65532 with a read-only root, 1 replica.

| Stub | Service (`.adc-stubs.svc`) | Ports | README |
|---|---|---|---|
| echo-origin | `echo-origin` | 443 → 8443 HTTPS, 80 → 8080 HTTP, 9090 admin | `echo-origin/` |
| stub-llm (Anthropic mode) | `stub-llm` | 8080 Anthropic Messages API (HTTP), 9090 admin | `stub-llm/` |
| a2a-caller | `a2a-caller` (push callbacks) | 8080 (only while `--listen 8080` runs) | `a2a-caller/` |
| hook-sender | none (exec only) | none | `hook-sender/` |
| agent-recorder (not by default) | `agent-recorder` | 8083 any request / A2A 1.0, 9090 admin | `agent-recorder/` |
| stub-mcp (not by default) | `stub-mcp` | 8080 `/mcp`, 9090 admin | `stub-mcp/` |

* Certificate `adc-stubs/echo-origin` → Secret `echo-origin-tls` (ClusterIssuer `adc-private-ca`),
  SANs `echo-{a,b,c}.test`, `echo-origin[.adc-stubs[.svc[.cluster.local]]]`; its `ca.crt` is
  mounted at `/etc/adc-ca/ca.crt` in `a2a-caller` and `hook-sender`.
* Optional Secret `stub-llm-keys` (one key per data entry) switches stub-llm from "open" (any
  non-empty key) to checked keys (401 otherwise).
* NetworkPolicy `stubs-admin-port`: admin port 9090 only from pods in `adc-stubs`; 8080, 8083 and
  8443 from anywhere. Read records with
  `kubectl --context <context> -n adc-stubs exec deploy/a2a-caller -- curl -s http://<stub>.adc-stubs.svc:9090/_requests`
  (record format: `_lib/README.md`).

## Smoke check

`smoke.sh` has 13 checks: the 4 Deployments Available; echo-origin over HTTP (200, request not
reflected; raw target `/smoke/x/%2F//y?b=2&a=1&c=%20&d`, query and header recorded byte for
byte); echo-origin over HTTPS with SNI `echo-b.test`, verified against `adc-private-ca` (200;
`tls` and `sni` recorded); stub-llm (scripted answer; SSE deltas at least 300 ms apart at the
client; body members and system prompt recorded, `x-api-key` only as a hash); hook-sender `valid`
and `github-valid` delivered to echo-origin (200; signature headers recorded). It reads only the
records after a baseline taken at its start and never clears records. The webhook secret is a
throwaway value made per run and is not printed.

Recorded run: 2026-12-12, context `kind-agent-dev-console-mvp`, `install.sh` twice (the second
run restarted no pod), `smoke.sh` after each: 13 of 13 PASS, `failures: 0`.

## Open (asked of the owner in adc-tiy.1, not decided here)

* `echo-{a,b,c}.test` and `stub-llm.test` (the fixture names of `docs/08` §4.3, §4.5) are not in
  cluster DNS; callers map them to the Service themselves (`a2a-caller --resolve ...`).
* stub-llm serves plain HTTP; `docs/08` §4.3 writes its endpoint as HTTPS.
