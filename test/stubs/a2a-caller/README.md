# a2a-caller

The harness's A2A 1.0 JSON-RPC client (08 §3.3). Image `adc-stub-a2a-caller:dev` (also has
`curl`); Deployment `a2a-caller` in `adc-stubs` sleeps so it can be used with `kubectl exec`.
`/etc/adc-ca/ca.crt` in the pod is the private CA (`adc-private-ca`, from Secret `echo-origin-tls`).

    kubectl --context kind-agent-dev-console-dev -n adc-stubs exec deploy/a2a-caller -- \
      a2a-caller [-m SendMessage|SendStreamingMessage|GetTask|CancelTask|<any name>] [-t TEXT] \
        [--return-immediately] [--context-id ID] [--task-id ID] [--push-url URL [--push-token T]] \
        [--listen 8080 --wait 30] [--bearer-file F | --bearer-env VAR] [-H 'K: v']... \
        [--no-a2a-version] [--no-traceparent] [--http-method GET] [--data S | --data-file F | --no-body] \
        [-k | --cacert F] [--resolve host:port:addr] [--timeout S] URL

* Sends `A2A-Version: 1.0` and a fresh `traceparent` unless disabled; `-H` overrides defaults.
* The URL's path and query go on the wire **byte for byte** (`/e/a/x/%2F?b=2&a=1` stays as is).
* Output: JSON lines — `request` (auth headers as hashes), `response` (`status`, `headers`,
  `t_ms`), one `sse` line per event with `t_ms` since the request was sent (no-buffering checks:
  compare consecutive `t_ms`), `end` (`status`, `body`, parsed `json`), or `error`.
* `--listen 8080` runs a push-notification receiver (Service `a2a-caller.adc-stubs.svc:8080`),
  printing `callback` lines; `--wait` keeps the process alive after the call.
* With `--data`/`--http-method`/`--no-body` it is a generic HTTP client (used by smoke.sh for the
  other stubs).

## Outside the cluster (external base URL, 08 §3.3 (b))

The same image, on a host that has it (`install.sh` builds it; it holds the public CA bundle):

    docker run --rm -e EP_TOKEN adc-stub-a2a-caller:dev \
      a2a-caller --bearer-env EP_TOKEN -t '#script:answer ok' https://<external base URL>/<endpoint>/<worker>-<model>

`EP_TOKEN` is taken from the caller's environment, so the token is in no command line. Without
Docker: `PYTHONPATH=test/stubs/_lib python3 test/stubs/a2a-caller/a2a_caller.py ...` (Python 3,
stdlib only). `hook-sender` runs the same way (`adc-stub-hook-sender:dev`, `-e HOOK_SECRET`).
