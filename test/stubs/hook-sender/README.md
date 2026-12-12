# hook-sender

Webhook sender (08 §3.3), signing per 08 §2.4. Image `adc-stub-hook-sender:dev` (also has `curl`);
Deployment `hook-sender` in `adc-stubs` sleeps for `kubectl exec`.

    kubectl -n adc-stubs exec deploy/hook-sender -- env HOOK_SECRET=<whsec_...> \
      hook-sender MODE URL [--body S | --body-file F] [--text T] [--task-id ID] [-H 'K: v']... [-k|--cacert F]

(or `--secret-file F` with a mounted Secret; the secret is never printed).

| Mode | Sent |
|---|---|
| `valid` / `wrong-secret` / `tampered-body` / `missing-signature` | Standard Webhooks v1: `webhook-id`, `webhook-timestamp`, `webhook-signature: v1,<b64 HMAC-SHA256("<id>.<ts>.<body>")>` keyed with base64-decode(secret minus `whsec_`); wrong-secret uses a random key; tampered-body flips the last body byte after signing; missing-signature omits `webhook-signature` |
| `github-valid` / `github-wrong-secret` / `github-tampered-body` | only `X-Hub-Signature-256: sha256=<hex HMAC-SHA256(body)>` keyed with the secret string as stored |
| `a2a-sync` / `a2a-stream` / `a2a-gettask` / `a2a-cancel` | Standard-Webhooks-signed A2A 1.0 `SendMessage` (no returnImmediately) / `SendStreamingMessage` / `GetTask` / `CancelTask` (`--task-id`), with `A2A-Version: 1.0` |
| `get` | plain `GET` |

Default body: `{"event":"adc.test","id":"<uuid>","time":<unix>}`. Output: JSON lines as
`a2a-caller` plus a `signed` line (id, timestamp, body hash). The signer matches the Standard
Webhooks reference vector (`msg_p5jXN8AQM9LWM0D4loKWxJek`, ts `1614265330` →
`v1,g0hM9SsE+OTPJTGt/tmIKtSyZlE3uFJELVlNIOLJ1OE=`).
