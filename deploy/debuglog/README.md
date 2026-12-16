# Debug log Worker

A small Cloudflare Worker at **`https://debug.shareplay.com`** that records the HTTP requests
sent to it, for debugging what agents send through Connections and what Endpoints deliver. Used
with the MVP demo (the Connection `debug-log-bearer` of the demo Worker points at it). It is a
test tool. The console does not depend on it.

| Path | Who | What |
| --- | --- | --- |
| `/write` | any method, `Authorization: Bearer <WRITE_TOKEN>` | records the request: method, URL, headers (`Authorization` stored as `Bearer REDACTED`), Cloudflare's source information, body |
| `/write-hook` | any method, a Standard Webhooks v1 signature (`webhook-id`, `webhook-timestamp`, `webhook-signature`) with `WEBHOOK_SECRET` | records the request, like `/write` (same signature check as `pkg/inbound/webhook/hmac.go`, no timestamp tolerance) |
| `/read` | signed in | every recorded request, newest first; POST (Clear) deletes them all |
| `/token` | signed in | the bearer token and the webhook secret, with copy buttons |
| `/` | | redirects to `/read` |

Sign-in is "Sign in with Cloudflare" with a private OAuth client `adc-debuglog`, so only members
of the owner's Cloudflare account can read. Requests are stored in the D1 database
`adc-debuglog`.

## Deploy or recreate

```sh
deploy/debuglog/deploy.sh
```

Idempotent. Needs `curl`, `jq`, `openssl` and `~/.secrets/cloudflare` (API token with Workers,
D1, OAuth client and zone rights on the account). It creates or keeps the D1 database, the
OAuth client (recreated when the Worker has lost its secret), the Worker (no `workers.dev`
address), its secrets and the custom domain. The write token and the webhook secret are
generated once into `~/.secrets/agent-dev-console-mvp/debuglog-token` and
`debuglog-webhook-secret` (mode 600) and reused after that. The script prints no secret and
refuses to run under `set -x`.

To change the Worker, edit `worker.js` (one file, no dependencies) and run `deploy.sh` again.
