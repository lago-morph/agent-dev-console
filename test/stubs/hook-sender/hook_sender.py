#!/usr/bin/env python3
"""hook-sender (08 §3.3): webhook sender signing per 08 §2.4. Python stdlib only.

  hook-sender MODE URL [--secret-file F | --secret-env NAME] [--body S | --body-file F] [-H 'K: v']...

Modes:
  valid, wrong-secret, tampered-body, missing-signature     Standard Webhooks v1: webhook-id,
      webhook-timestamp, webhook-signature "v1,<base64 HMAC-SHA256 of id.timestamp.body>" keyed
      with base64-decode(secret without the "whsec_" prefix)
  github-valid, github-wrong-secret, github-tampered-body   only X-Hub-Signature-256:
      "sha256=<hex HMAC-SHA256 of the body>" keyed with the secret string as stored (whsec_ incl.)
  a2a-sync, a2a-stream, a2a-gettask, a2a-cancel             validly signed (Standard Webhooks)
      A2A 1.0 SendMessage (no returnImmediately) / SendStreamingMessage / GetTask / CancelTask body
      (--task-id for the last two)
  get                                                       a plain GET of the URL
wrong-secret signs with a random secret; tampered-body signs the body and then sends it with one
byte changed (the last byte XOR 0x01). The secret is
read from a file or env var and never printed. Output: JSON lines as in stubclient (request,
response, sse, end) plus {"event":"signed", ...} with the id/timestamp (not the secret).
"""

import argparse
import base64
import hashlib
import hmac
import json
import os
import secrets
import sys
import time
import uuid

import stubclient

STD = {"valid", "wrong-secret", "tampered-body", "missing-signature", "a2a-sync", "a2a-stream", "a2a-gettask", "a2a-cancel"}
GH = {"github-valid", "github-wrong-secret", "github-tampered-body"}


def std_key(secret):
    s = secret[len("whsec_"):] if secret.startswith("whsec_") else secret
    return base64.b64decode(s + "=" * (-len(s) % 4))


def std_sign(key, msg_id, ts, body):
    mac = hmac.new(key, b"%s.%s." % (msg_id.encode(), ts.encode()) + body, hashlib.sha256).digest()
    return "v1," + base64.b64encode(mac).decode()


def a2a_body(mode, text, task_id):
    method = {"a2a-sync": "SendMessage", "a2a-stream": "SendStreamingMessage",
              "a2a-gettask": "GetTask", "a2a-cancel": "CancelTask"}[mode]
    if method in ("GetTask", "CancelTask"):
        params = {"id": task_id}
    else:
        params = {"message": {"messageId": str(uuid.uuid4()), "role": "ROLE_USER", "parts": [{"text": text}]}}
    return json.dumps({"jsonrpc": "2.0", "id": str(uuid.uuid4()), "method": method, "params": params}).encode()


def tamper(body):
    if not body:
        return b"x"
    return body[:-1] + bytes([body[-1] ^ 0x01])


def main(argv=None):
    p = argparse.ArgumentParser(prog="hook-sender", description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    p.add_argument("mode", choices=sorted(STD | GH | {"get"}))
    p.add_argument("url")
    p.add_argument("--secret-file", help="file holding the webhook secret (whsec_...)")
    p.add_argument("--secret-env", default="HOOK_SECRET", help="env var holding the secret (default HOOK_SECRET)")
    p.add_argument("--body", help="raw body (default: a small JSON event)")
    p.add_argument("--body-file")
    p.add_argument("--text", default="hello from hook-sender", help="message text of a2a-* bodies")
    p.add_argument("--task-id", help="task id for a2a-gettask / a2a-cancel")
    p.add_argument("--content-type", default="application/json")
    p.add_argument("--no-traceparent", action="store_true")
    stubclient.add_common_args(p)
    a = p.parse_args(argv)

    hs = []
    if not a.no_traceparent:
        hs.append(("traceparent", "00-%s-%s-01" % (secrets.token_hex(16), secrets.token_hex(8))))
    if a.mode == "get":
        hs = stubclient.merge_headers(hs, stubclient.parse_headers(a.header))
        st, _, _ = stubclient.send(a.url, "GET", hs, None, a.insecure, a.cacert, a.resolve, a.timeout, a.max_body)
        return 0 if st is not None else 1

    if a.mode.startswith("a2a-"):
        body = a2a_body(a.mode, a.text, a.task_id)
        hs.append(("A2A-Version", "1.0"))
        if a.mode == "a2a-stream":
            hs.append(("Accept", "text/event-stream"))
    elif a.body is not None:
        body = a.body.encode()
    elif a.body_file:
        with open(a.body_file, "rb") as f:
            body = f.read()
    else:
        body = json.dumps({"event": "adc.test", "id": str(uuid.uuid4()), "time": int(time.time())}).encode()

    secret = None
    if a.secret_file:
        with open(a.secret_file) as f:
            secret = f.read().strip()
    else:
        secret = os.environ.get(a.secret_env)
    if not secret:
        raise SystemExit("no secret: use --secret-file or set %s" % a.secret_env)
    wrong = "whsec_" + base64.b64encode(secrets.token_bytes(24)).decode()

    sent = body
    if a.mode in STD:
        msg_id, ts = "msg_" + uuid.uuid4().hex, str(int(time.time()))
        hs += [("webhook-id", msg_id), ("webhook-timestamp", ts)]
        if a.mode != "missing-signature":
            key = std_key(wrong if a.mode == "wrong-secret" else secret)
            hs.append(("webhook-signature", std_sign(key, msg_id, ts, body)))
        if a.mode == "tampered-body":
            sent = tamper(body)
        stubclient.out({"event": "signed", "format": "standard-webhooks", "mode": a.mode, "webhook_id": msg_id,
                        "webhook_timestamp": ts, "body_sha256": hashlib.sha256(sent).hexdigest()})
    else:
        key = (wrong if a.mode == "github-wrong-secret" else secret).encode()
        hs.append(("X-Hub-Signature-256", "sha256=" + hmac.new(key, body, hashlib.sha256).hexdigest()))
        if a.mode == "github-tampered-body":
            sent = tamper(body)
        stubclient.out({"event": "signed", "format": "github", "mode": a.mode,
                        "body_sha256": hashlib.sha256(sent).hexdigest()})
    hs.append(("Content-Type", a.content_type))
    hs = stubclient.merge_headers(hs, stubclient.parse_headers(a.header))
    st, _, _ = stubclient.send(a.url, "POST", hs, sent, a.insecure, a.cacert, a.resolve, a.timeout, a.max_body)
    return 0 if st is not None else 1


if __name__ == "__main__":
    sys.exit(main())
