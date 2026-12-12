#!/usr/bin/env python3
"""a2a-caller (08 §3.3): the harness's A2A 1.0 JSON-RPC client. Python stdlib only.

  a2a-caller [options] URL

Sends one JSON-RPC request (header A2A-Version: 1.0, a fresh W3C traceparent) to URL exactly as
given (path segments and query are sent byte for byte) and prints JSON lines (see stubclient):
request, response (status, headers, t_ms), one "sse" line per streamed event with its arrival
time, end (body). Exit code 0 if a response was received, 1 on connection errors.

Methods: SendMessage (default), SendStreamingMessage, GetTask, CancelTask, or any other name
(e.g. the pre-1.0 "message/send" for AC-ENDPOINT-35) sent with SendMessage-style params.
--listen PORT starts a push-notification receiver (any method/path, printed as "callback" lines)
and keeps running --wait seconds after the call; point --push-url at it.
--http-method / --data / --data-file / --no-body turn it into a generic HTTP client.
"""

import argparse
import json
import os
import secrets
import sys
import threading
import time
import uuid

import stubclient


def traceparent():
    return "00-%s-%s-01" % (secrets.token_hex(16), secrets.token_hex(8))


def build(method, text, context_id=None, task_id=None, return_immediately=False, push_url=None, push_token=None):
    if method in ("GetTask", "CancelTask"):
        params = {"id": task_id}
    else:
        msg = {"messageId": str(uuid.uuid4()), "role": "ROLE_USER", "parts": [{"text": text}]}
        if context_id:
            msg["contextId"] = context_id
        if task_id:
            msg["taskId"] = task_id
        params = {"message": msg}
        conf = {}
        if return_immediately:
            conf["returnImmediately"] = True
        if push_url:
            pc = {"url": push_url}
            if push_token:
                pc["token"] = push_token
            conf["taskPushNotificationConfig"] = pc
        if conf:
            params["configuration"] = conf
    return {"jsonrpc": "2.0", "id": str(uuid.uuid4()), "method": method, "params": params}


def callback_receiver(port):
    import http.server

    class H(http.server.BaseHTTPRequestHandler):
        protocol_version = "HTTP/1.1"

        def log_message(self, *a):
            pass

        def handle_any(self):
            n = int(self.headers.get("Content-Length") or 0)
            body = self.rfile.read(n) if n else b""
            stubclient.out({"event": "callback", "time": time.time(), "method": self.command,
                            "target": self.requestline.split(" ")[1] if " " in self.requestline else "",
                            "headers": [[k, stubclient.redact(v) if k.lower() in stubclient.PRINT_REDACT else v]
                                        for k, v in self.headers.items()],
                            "body": body.decode("utf-8", "replace")})
            self.send_response(200)
            self.send_header("Content-Length", "0")
            self.end_headers()

        do_POST = do_GET = do_PUT = handle_any

    srv = http.server.ThreadingHTTPServer(("", port), H)
    threading.Thread(target=srv.serve_forever, daemon=True).start()
    stubclient.out({"event": "listening", "port": port})


def main(argv=None):
    p = argparse.ArgumentParser(prog="a2a-caller", description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    p.add_argument("url")
    p.add_argument("-m", "--method", default="SendMessage")
    p.add_argument("-t", "--text", default="hello from a2a-caller")
    p.add_argument("--context-id")
    p.add_argument("--task-id")
    p.add_argument("--return-immediately", action="store_true", help="configuration.returnImmediately: true")
    p.add_argument("--push-url", help="configuration.taskPushNotificationConfig.url")
    p.add_argument("--push-token")
    p.add_argument("--listen", type=int, help="start a push-notification receiver on this port")
    p.add_argument("--wait", type=float, default=0, help="seconds to keep running after the call (callbacks)")
    p.add_argument("--bearer-file", help="file whose content is sent as Authorization: Bearer <content>")
    p.add_argument("--bearer-env", help="env var whose value is sent as Authorization: Bearer <value>")
    p.add_argument("--no-a2a-version", action="store_true")
    p.add_argument("--no-traceparent", action="store_true")
    p.add_argument("--http-method", default="POST")
    p.add_argument("--data", help="raw request body instead of the JSON-RPC request")
    p.add_argument("--data-file")
    p.add_argument("--no-body", action="store_true")
    stubclient.add_common_args(p)
    a = p.parse_args(argv)

    if a.listen:
        callback_receiver(a.listen)
    hs = []
    if not a.no_a2a_version:
        hs.append(("A2A-Version", "1.0"))
    if not a.no_traceparent:
        hs.append(("traceparent", traceparent()))
    tok = None
    if a.bearer_file:
        with open(a.bearer_file) as f:
            tok = f.read().strip()
    elif a.bearer_env:
        tok = os.environ.get(a.bearer_env, "")
    if tok is not None:
        hs.append(("Authorization", "Bearer " + tok))
    body = None
    if not a.no_body:
        if a.data is not None:
            body = a.data.encode()
        elif a.data_file:
            with open(a.data_file, "rb") as f:
                body = f.read()
        else:
            body = json.dumps(build(a.method, a.text, a.context_id, a.task_id, a.return_immediately,
                                    a.push_url, a.push_token)).encode()
        hs.append(("Content-Type", "application/json"))
        if a.method == "SendStreamingMessage" and a.data is None and not a.data_file:
            hs.append(("Accept", "text/event-stream"))
    hs = stubclient.merge_headers(hs, stubclient.parse_headers(a.header))
    status, _, _ = stubclient.send(a.url, a.http_method, hs, body, a.insecure, a.cacert, a.resolve, a.timeout, a.max_body)
    if a.wait:
        time.sleep(a.wait)
    return 0 if status is not None else 1


if __name__ == "__main__":
    sys.exit(main())
