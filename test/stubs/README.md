# test/stubs: the test stub services

Stub services of `docs/08` §3.3, Python 3.13 stdlib, one directory each (code, Dockerfile,
README) plus the shared `_lib/`. The MVP uses four of them (`docs/10` §6.1 row C10, beads
adc-tiy.1 and adc-tiy.4); `agent-recorder` and `stub-mcp` exist from the spikes and are deployed only when named.
`mock-oidc` is the test IdP of the S1 smoke set (bead adc-cy3.2), also deployed only when named.

## Install on a cluster

Needs `docker`, `kind`, `kubectl` and `jq` on `PATH`, and the cluster's ClusterIssuer
`adc-private-ca` (platform area net) for the HTTPS listeners of echo-origin and stub-llm.

    test/stubs/deploy/install.sh <context>   # build images, kind load, apply, issue the certificates
    test/stubs/deploy/smoke.sh <context>     # PASS/FAIL per check; exit code = failures

`<context>` is required and must be `kind-agent-dev-console-<name>` (AGENTS.md host rules); any
other context is refused. Every `kubectl` call names it; the current context is never switched.
`install.sh` is idempotent: a re-run rebuilds the images and restarts only the Deployments whose
image changed (pod annotation `adc.dev/image-id`).

| Variable (`install.sh`) | Default | Meaning |
|---|---|---|
| `STUBS` | `echo-origin stub-llm a2a-caller hook-sender` | the stubs to build and deploy. A listed test that needs another existing stub names it here, e.g. `STUBS=agent-recorder` for the SP-30 re-run (`docs/10` §5) |
| `CERT_WAIT` | `0` | seconds to wait for ClusterIssuer `adc-private-ca`; when it is missing after that, echo-origin and stub-llm serve HTTP only until `install.sh` is re-run |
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
| stub-llm (Anthropic mode) | `stub-llm` | 8443 Anthropic Messages API (HTTPS), 8080 the same over HTTP, 9090 admin | `stub-llm/` |
| a2a-caller | `a2a-caller` (push callbacks) | 8080 (only while `--listen 8080` runs) | `a2a-caller/` |
| hook-sender | none (exec only) | none | `hook-sender/` |
| mock-oidc (test IdP, S1) | `mock-oidc` | 8080 OIDC issuer (HTTP) | `mock-oidc/` |
| agent-recorder (not by default) | `agent-recorder` | 8083 any request / A2A 1.0, 9090 admin | `agent-recorder/` |
| stub-mcp (not by default) | `stub-mcp` | 8080 `/mcp`, 9090 admin | `stub-mcp/` |

* Certificate `adc-stubs/echo-origin` → Secret `echo-origin-tls` (ClusterIssuer `adc-private-ca`),
  SANs `echo-{a,b,c}.test`, `echo-origin[.adc-stubs[.svc[.cluster.local]]]`; its `ca.crt` is
  mounted at `/etc/adc-ca/ca.crt` in `a2a-caller` and `hook-sender`.
* Certificate `adc-stubs/stub-llm` → Secret `stub-llm-tls` (same issuer), SANs
  `stub-llm[.adc-stubs[.svc[.cluster.local]]]`: a Model's `baseUrl` must be `https://` (FR-205),
  so a Model points at `https://stub-llm.adc-stubs.svc:8443`.
* Optional Secret `stub-llm-keys` (one key per data entry) switches stub-llm from "open" (any
  non-empty key) to checked keys (401 otherwise).
* NetworkPolicy `stubs-admin-port`: admin port 9090 only from pods in `adc-stubs`; 8080, 8083 and
  8443 from anywhere. Read records with
  `kubectl --context <context> -n adc-stubs exec deploy/a2a-caller -- curl -s http://<stub>.adc-stubs.svc:9090/_requests`
  (record format: `_lib/README.md`).

## Smoke check

`smoke.sh` has 32 checks: the 4 Deployments Available, then

* echo-origin: over HTTP 200 and the request not reflected; the raw target
  `/smoke/x/%2F//y?b=2&a=1&c=%20&d`, query and a header recorded byte for byte; `Authorization`
  and `traceparent` recorded as sent, `body_sha256`, `body_len` and the first 4096 of 5000 body
  bytes; over HTTPS as `echo-a.test`, `echo-b.test` and `echo-c.test`, each verified against
  `adc-private-ca` (200; `tls` and `sni` recorded).
* stub-llm: over HTTPS on `stub-llm.adc-stubs.svc:8443`, verified against `adc-private-ca`
  (scripted answer; `tls` and listener `https` recorded); over HTTP: scripted answer; SSE deltas at least 300 ms apart at the client; body members and
  system prompt recorded, `x-api-key` only as a hash; `echo-system`; source address (the caller
  pod), `traceparent` and the raw JSON body recorded; `delay` followed by `echo-input`; `fail`
  (500); `http`, `sh`, `git clone` and `git push` (with a system prompt holding a generated
  `## Git repository` section), each as two turns (one call of the tool `bash` with the expected
  command, then the tool result as the answer).
* a2a-caller: `SendMessage` without and with `returnImmediately`, `SendStreamingMessage`,
  `GetTask` and `CancelTask` as echo-origin receives them; `A2A-Version: 1.0`, a fresh
  `traceparent` per call, the bearer and an extra header sent; the bearer printed only as a hash.
* hook-sender: the seven modes delivered to echo-origin (200); the recorded signatures checked
  with a second implementation of both formats (they verify for `valid` and `github-valid` only,
  `missing-signature` has none, tampered bodies differ from the body given); the secret neither
  printed nor sent.

It reads only the records after a baseline taken at its start and never clears records. The
bearer and the webhook secret are throwaway values made per run; the secret is not printed.

Recorded runs, context `kind-agent-dev-console-mvp`:

* 2026-12-12 (adc-tiy.1): `install.sh` twice (the second run restarted no pod), `smoke.sh` after
  each: 13 of 13 PASS, `failures: 0`.
* 2026-12-12 (adc-tiy.4): `install.sh` (stub-llm rebuilt), then `smoke.sh`: 28 of 28 PASS,
  `failures: 0`.
* 2026-12-14 (adc-tiy.6), on the ai-sandbox host: `install.sh`, then `smoke.sh`: 28 of 28 PASS,
  `failures: 0`.
* 2026-12-14 (adc-tiy.5), on the ai-sandbox host: `STUBS=stub-llm install.sh`, then `smoke.sh`:
  30 of 30 PASS, `failures: 0`.
* 2026-12-14 (adc-njl.13), on the ai-sandbox host after the MVP cluster was rebuilt from nothing:
  `install.sh` into a new `adc-stubs` (36 s), then `smoke.sh` at once: 30 of 30 PASS,
  `failures: 0`. The first try failed the two echo-origin https checks: `install.sh` returned
  before echo-origin's https listener was up (the certificate Secret reaches the pod some
  seconds after it starts); `install.sh` now waits for that listener.
* 2026-12-14 (adc-tiy.8), on the MVP cluster: `STUBS=stub-llm install.sh` (Certificate
  `stub-llm` issued, https listener up), then `smoke.sh`: 32 of 32 PASS, `failures: 0`.

## Checked against `docs/08` §3.3 (bead adc-tiy.4)

Every §3.3 feature of the four stubs that a check of the slice smoke sets (`docs/10` §6.2) uses.
**present** = in the code as merged; **smoke** = `smoke.sh` checks it on the cluster. What no
listed check uses was left as it is and not checked: echo-origin none; stub-llm `echo-tools`, the
`ext-creds` key, OpenAI mode (post-MVP, answers 501); a2a-caller push-notification configs and
the pre-1.0 method name; hook-sender `a2a-*` and `get`.

| Stub | Feature (08 §3.3) | Used by (10 §6.2) | State |
|---|---|---|---|
| echo-origin | HTTPS with a private-CA certificate on `echo-a.test`, `echo-b.test`, `echo-c.test` | S2: AC-EGRESS-01, -02, -04, -07 | present, smoke. How the names resolve on the MVP cluster: open, see below |
| echo-origin | records time, SNI and Host, method, path, query, all headers (incl. `Authorization`, `traceparent`), body hash and the first 4 KiB | S2: AC-EGRESS-01, -08, AC-CRED-07; S4: AC-OBS-01 | present, smoke |
| echo-origin | answers `200 {"ok":true,"request_id":...}`, never reflects the request | S2: AC-EGRESS-01, -08, IT-HIMG-03 | present, smoke |
| echo-origin | recorded requests on an admin port only the harness reaches | every check that reads records | present: NetworkPolicy `stubs-admin-port` (port 9090 only from pods in `adc-stubs`). Not checked with a request from another namespace |
| stub-llm | Anthropic Messages API, not streamed and streamed | S2, S3, S4 | present, smoke |
| stub-llm | 401 unless the key is the canary of Credential `stub-inference` | S2: AC-MODEL-18, IT-EGW-17 | present once Secret `stub-llm-keys` holds the canary (the slice creates it; without it any key passes). Checked with a local process (wrong and missing key 401, canary 200), not on the cluster: the Secret would switch the shared stub-llm for every user |
| stub-llm | record: the raw JSON body and its members | S2: AC-MODEL-16, AC-WORKER-01 | present (`body`, `llm.members`), smoke |
| stub-llm | record: the parsed system prompt | S2: AC-PROMPT-05 | present (`llm.system`), smoke |
| stub-llm | record: source address | S2: AC-MODEL-18, IT-EGW-17; S3: AC-INVOKE-15 | present (`source`, the TCP peer), smoke |
| stub-llm | record: headers incl. `traceparent`; the key only as a hash | S4: AC-OBS-01; S2: IT-EGW-17 | present, smoke |
| stub-llm | record: messages incl. tool results, the `tools` list | S2: AC-EGRESS-01, -08 | present (`body`, `llm.tool_results`, `llm.tools`) |
| stub-llm | `#script:answer`, `#script:echo-system`, `#script:echo-input` | S2: AC-PROMPT-05; S3: AC-INVOKE-15, AC-ENDPOINT-10, -37, -32 | present, smoke |
| stub-llm | `#script:delay` followed by another directive (`delay 30` then `answer` or `echo-input`) | S3: AC-INVOKE-16, AC-ENDPOINT-10 | **fixed here** (before: only the last `#script:` line counted, the delay was dropped), smoke |
| stub-llm | `#script:fail` | S3: AC-INVOKE-16 | present, smoke |
| stub-llm | `#script:stream <n> <interval-ms>` | S3: AC-INVOKE-17 | present, smoke |
| stub-llm | `#script:http <METHOD> <connection> <path> [header=value]` | S2: AC-EGRESS-01, -02, -04, -07, -08, AC-CRED-07; S4: AC-OBS-01 | present when the directive gives the agent-facing base URL as `<connection>` and the gateway header as `header=value` (`stub-llm/README.md`), smoke. A Connection name is not resolved and the header is not added by the stub: **asked of the owner** |
| stub-llm | `#script:git <clone\|fetch\|push> <gitrepository> [branch]` | S2: AC-GITREPO-15 | **fixed by bead adc-tiy.5** (provisional owner decisions, `docs/owner-review/2026-12-14-orch/adc-tiy.5.md`): runs the clone instructions of the section `## Git repository <gitrepository> (system-generated)` of the system prompt as rendered (`06` §5.2), then `fetch origin <branch>` or `push origin HEAD:refs/heads/<branch>` (no new commit); answer `exit=<rc> head=<sha>`. Smoke checks the tool call of clone and push |
| stub-llm | `#script:sh <command>` | S2: IT-HIMG-03 | present, smoke. The command is one quoted shell word (`#script:sh 'curl ... \| jq .id'`): quotes outside it are removed |
| a2a-caller | `SendMessage` without and with `configuration.returnImmediately`, `SendStreamingMessage`, `GetTask`, `CancelTask`, header `A2A-Version: 1.0` | S3: AC-INVOKE-15, -16, -17 | present, smoke |
| a2a-caller | SSE event arrival times | S3: AC-INVOKE-17 | present (`sse` lines with `t_ms`), smoke (stub-llm stream) |
| a2a-caller | path remainder and query sent byte for byte | S3: AC-ENDPOINT-15 | present, smoke |
| a2a-caller | forged and extra headers | S3: AC-ENDPOINT-32, -12 | present (`-H`), smoke |
| a2a-caller | bearer per Endpoint type | S3: AC-INVOKE-15, AC-ENDPOINT-12, -08 | present (`--bearer-env`, `--bearer-file`; none for `open`), smoke. Printed only as a hash |
| a2a-caller | a fresh `traceparent` per call, or the one given with `-H` | S4: AC-OBS-01 | present, smoke |
| a2a-caller | records status codes, response bodies and task states | S3: AC-ENDPOINT-08, -12, -07, -25 | present (`end` line: `status`, `body`, `json`) |
| a2a-caller | runs in a pod for the internal base URL | S3 | present (Deployment `a2a-caller`), smoke |
| a2a-caller | runs outside the cluster for the external base URL | S3: AC-ENDPOINT-06 | **fixed here**: `a2a-caller/README.md` says how (the same image with `docker run`). Checked on the host against a local echo-origin; no Endpoint exists yet to call through the tunnel |
| hook-sender | `valid`, `wrong-secret`, `tampered-body`, `missing-signature` (Standard Webhooks v1) | S3: AC-ENDPOINT-10, -11, -25 | present, smoke |
| hook-sender | `github-valid`, `github-wrong-secret`, `github-tampered-body` | S3: AC-ENDPOINT-37 | present, smoke |
| hook-sender | path and query sent byte for byte | S3: AC-ENDPOINT-15 | present (the client code of a2a-caller) |
| hook-sender | records response status and body | S3: AC-ENDPOINT-10, -11 | present (`end` line), smoke |
| hook-sender | the secret is never printed | S3 | present, smoke |

Expected results that wait for G2 (adc-knf) are not part of this table.

## Open (asked of the owner in adc-tiy.1 and adc-tiy.4, not decided here)

* `echo-{a,b,c}.test` and `stub-llm.test` (the fixture names of `docs/08` §4.3, §4.5) are not in
  cluster DNS; callers map them to the Service themselves (`a2a-caller --resolve ...`).
* stub-llm serves plain HTTP; `docs/08` §4.3 writes its endpoint as HTTPS.
* `#script:http`: `docs/08` §3.3 names a Connection; the stub takes a base URL and adds no
  gateway header (`stub-llm/README.md`).
* `#script:git`: bead adc-tiy.5 (done; the owner questions are answered provisionally, see the row above).
