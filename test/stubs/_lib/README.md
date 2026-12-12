# _lib — shared stub code

* `stubkit.py` — server side: request recording (raw request line/target, headers in arrival
  order, body hash + body), the admin listener (`GET`/`DELETE /_requests`, `GET /healthz`),
  chunked SSE helpers, a TLS listener that records SNI and reloads cert-manager renewals.
* `stubclient.py` — client side for `a2a-caller` and `hook-sender`: sends the request target byte
  for byte and prints JSON lines with arrival times (incl. one line per SSE event).

Images are built with build context `test/stubs` (`docker build -f test/stubs/<name>/Dockerfile
test/stubs`), so each Dockerfile copies the module it needs from here. Python 3.13 stdlib only.

## Record format (all server stubs)

`GET http://<stub>.adc-stubs.svc:9090/_requests[?since=<seq>]` → `{"requests": [...]}`, oldest first,
at most `STUB_MAX_RECORDS` (2000) kept; `DELETE /_requests` clears. Fields per record:
`seq, time, listener, tls, sni, source, request_line, method, target, path, query, version,
headers, body_len, body_sha256, body, body_encoding, body_truncated` (+ stub-specific fields).
`target` is the request target exactly as on the wire; `path`/`query` split it at the first `?`
(`query` is `null` without `?`). Headers listed in `REDACT_HEADERS` are stored as
`redacted:sha256=<hex>;len=<n>`. Port 9090 is reachable only from pods in `adc-stubs`
(NetworkPolicy); from the host use `kubectl port-forward` or `kubectl exec deploy/a2a-caller -- curl`.
