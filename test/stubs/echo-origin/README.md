# echo-origin

Origin server for egress tests (08 §3.3). Answers **every** method/path with
`200 {"ok":true,"request_id":"<uuid>"}` and never reflects request headers or bodies.

| Listener | Container port | Service port (`echo-origin.adc-stubs.svc`) |
|---|---|---|
| HTTPS (cert-manager Certificate `echo-origin`, Secret `echo-origin-tls`, ClusterIssuer `adc-private-ca`) | 8443 | 443 |
| HTTP | 8080 | 80 |
| admin (`/_requests`, `/healthz`) | 9090 | 9090 |

Certificate names: `echo-a.test`, `echo-b.test`, `echo-c.test`, `echo-origin[.adc-stubs[.svc[.cluster.local]]]`.
The `.test` names are not in cluster DNS: callers resolve them to the Service (e.g.
`a2a-caller --resolve echo-a.test:443:<clusterIP>`, or the egress path's backend config).
The HTTPS listener starts once the Secret's files appear (optional volume) and reloads renewals.

Records (see `../_lib/README.md`) add `request_id`; `sni` and `tls` tell which hostname/listener
was used. Body: first `BODY_LIMIT` (4096) bytes, `body_sha256`/`body_len` cover all of it. No
header is redacted by default (the tests compare injected canaries).

    kubectl --context kind-agent-dev-console-dev -n adc-stubs exec deploy/a2a-caller -- \
      curl -s http://echo-origin.adc-stubs.svc:9090/_requests | jq '.requests[-1]'
