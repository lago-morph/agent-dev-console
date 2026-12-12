"""echo-origin (08 §3.3): an origin server that records every request and never reflects it.

Listeners (env):
  HTTPS_PORT (8443)  TLS; certificate from TLS_CERT / TLS_KEY (default /tls/tls.crt, /tls/tls.key,
                     a cert-manager Certificate Secret). Started as soon as both files exist.
  HTTP_PORT  (8080)  plain HTTP (same behaviour; for paths that do not originate TLS)
  ADMIN_PORT (9090)  GET/DELETE /_requests, GET /healthz (stubkit)

Every request, any method and path, is answered 200 {"ok":true,"request_id":"<uuid>"}; the
request_id is also stored in the record. Request headers and bodies are never reflected.
Body limit in records: BODY_LIMIT bytes (default 4096; body_sha256/body_len cover the full body).
REDACT_HEADERS: comma-separated header names to store as hashes (default none: the tests check
injected credentials, which are canaries).
"""

import os
import threading
import time
import uuid

import stubkit


class Echo(stubkit.RecordingHandler):
    def respond(self, rec, body):
        rid = str(uuid.uuid4())
        self.recorder.update(self.seq, request_id=rid)
        return self.send_json(200, {"ok": True, "request_id": rid})


def main():
    rec = stubkit.Recorder()
    attrs = dict(body_limit=int(os.environ.get("BODY_LIMIT", "4096")),
                 redact_headers=stubkit.env_set("REDACT_HEADERS"))
    stubkit.serve_admin(rec)
    http_port = int(os.environ.get("HTTP_PORT", "8080"))
    stubkit.start(stubkit.Server(("", http_port), stubkit.make_handler(Echo, rec, "http", **attrs)), "http")

    cert = os.environ.get("TLS_CERT", "/tls/tls.crt")
    key = os.environ.get("TLS_KEY", "/tls/tls.key")
    https_port = int(os.environ.get("HTTPS_PORT", "8443"))

    def tls_when_ready():
        waited = False
        while not (os.path.exists(cert) and os.path.exists(key)):
            if not waited:
                stubkit.log("waiting for TLS certificate", cert=cert)
                waited = True
            time.sleep(5)
        srv = stubkit.TLSServer(("", https_port), stubkit.make_handler(Echo, rec, "https", **attrs), cert, key)
        stubkit.start(srv, "https")

    threading.Thread(target=tls_when_ready, daemon=True).start()
    stubkit.wait_forever()


if __name__ == "__main__":
    main()
