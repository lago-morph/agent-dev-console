# Test stubs on the dev cluster (namespace `adc-stubs`)

Stub services of 08 §3.3 / 07 §1.2 (T3) built from `test/stubs/<name>/` and deployed into the
dev kind cluster `agent-dev-console-dev` for the spikes (07 §6, bead adc-6qj.2).

    ./install.sh     # build images, kind load, apply manifests, issue echo-origin's certificate
    ./smoke.sh       # PASS/FAIL per check; exit code = failures

`STUBS="stub-llm agent-recorder" ./install.sh` limits the set; `CERT_WAIT=1500` waits for the
ClusterIssuer. Re-running after a code change rebuilds and restarts only changed Deployments
(pod annotation `adc.dev/image-id`).

## Versions

* Base image `python:3.13-slim@sha256:168d3a5d…` (Python 3.13.18), stdlib only (+ `curl` in the
  two CLI images). Images `adc-stub-<name>:dev`, `imagePullPolicy: IfNotPresent`, loaded with
  `kind load docker-image`. All pods run as UID 65532, read-only root, 1 replica, 10m/32Mi requests.
* cert-manager `Certificate` API `cert-manager.io/v1` (cert-manager itself: area net).

## Names

| Stub | Service (`.adc-stubs.svc`) | Ports | README |
|---|---|---|---|
| echo-origin | `echo-origin` | 443 → 8443 HTTPS, 80 → 8080 HTTP, 9090 admin | `test/stubs/echo-origin/` |
| stub-llm | `stub-llm` | 8080 Anthropic Messages API, 9090 admin | `test/stubs/stub-llm/` |
| agent-recorder | `agent-recorder` | 8083 any request / A2A 1.0, 9090 admin | `test/stubs/agent-recorder/` |
| stub-mcp | `stub-mcp` | 8080 `/mcp`, 9090 admin | `test/stubs/stub-mcp/` |
| a2a-caller | `a2a-caller` (push callbacks) | 8080 (only while `--listen 8080` runs) | `test/stubs/a2a-caller/` |
| hook-sender | — (exec only) | — | `test/stubs/hook-sender/` |

* Certificate `adc-stubs/echo-origin` → Secret `echo-origin-tls` (ClusterIssuer `adc-private-ca`),
  SANs `echo-{a,b,c}.test`, `echo-origin[.adc-stubs[.svc[.cluster.local]]]`; its `ca.crt` is
  mounted at `/etc/adc-ca/ca.crt` in `a2a-caller` and `hook-sender`.
* Optional Secret `stub-llm-keys` (one key per data entry) switches stub-llm from "open" (any
  non-empty key) to checked keys (401 otherwise).
* NetworkPolicy `stubs-admin-port`: admin port 9090 only from pods in `adc-stubs`; 8080/8083/8443
  from anywhere. Read records with
  `kubectl --context kind-agent-dev-console-dev -n adc-stubs exec deploy/a2a-caller -- curl -s http://<stub>.adc-stubs.svc:9090/_requests`
  (`DELETE` to clear), or `kubectl port-forward`.

## Smoke result (2026-12-12)

`./smoke.sh`: 20/20 PASS — 6 Deployments Available; echo-origin HTTP raw target
`/smoke/x/%2F//y?b=2&a=1&c=%20&d` recorded byte for byte, response not reflecting the request;
echo-origin HTTPS with SNI `echo-b.test` verified against `adc-private-ca`; stub-llm scripted
answer, SSE deltas 400 ms apart at the client, body members/system recorded, key hashed;
agent-recorder SendMessage (COMPLETED) and SendStreamingMessage (5 events, unbuffered), raw target
`/agents/adc-runtime/smoke/x/%2F?b=2&a=1` + `A2A-Version` + `traceparent` recorded; hook-sender
`valid` and `github-valid` delivered with signature headers; stub-mcp initialize + tools/call.
Also checked by hand: the admin port times out from namespace `default`, main port answers.

## Not built / open

* `stub-dns` and `adc-test-skill` (07 fixture row) — not part of this task; area net runs BIND9
  for the dev cluster.
* stub-llm OpenAI mode — post-MVP (`00` §21.8); `/openai/*` answers 501.
* `echo-{a,b,c}.test` are not in cluster DNS; the egress path / callers map them to the Service.
* stub-llm's shell-tool choice and the `#script:http` address form are provisional until SP-21
  shows kagent's shell tool and FR-102's agent-visible address.
