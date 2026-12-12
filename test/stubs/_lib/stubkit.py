"""stubkit: shared server code for the test stubs (08 §3.3). Python stdlib only.

Every stub records the requests it receives in memory and serves them on a separate admin port:

  GET    /_requests            -> {"requests": [record, ...]}   (oldest first)
  GET    /_requests?since=<n>  -> only records with seq > n
  DELETE /_requests            -> clears the records
  GET    /healthz              -> {"ok": true}

A record holds what was on the wire, not what Python made of it:
  seq, time (RFC 3339, UTC), listener, tls, sni, source ("ip:port"),
  request_line (raw), method, target (raw request target, byte for byte), path (raw, before the
  first "?"), query (raw, after the first "?", or null when there is no "?"), version,
  headers ([[name, value], ...] in arrival order, duplicates kept),
  body_len, body_sha256, body (utf-8 text, or base64 when not utf-8, cut at the stub's body limit),
  body_encoding ("utf-8" | "base64"), body_truncated.
Header values named in the stub's redaction list are replaced by "redacted:sha256=<hex>;len=<n>".
"""

import base64
import hashlib
import http.server
import json
import os
import socketserver
import ssl
import sys
import threading
import time
import urllib.parse
from datetime import datetime, timezone


def now_rfc3339():
    return datetime.now(timezone.utc).isoformat(timespec="microseconds").replace("+00:00", "Z")


def redact(value):
    b = value.encode("latin-1", "replace") if isinstance(value, str) else value
    return "redacted:sha256=%s;len=%d" % (hashlib.sha256(b).hexdigest(), len(b))


def log(msg, **kw):
    kw["msg"] = msg
    kw["time"] = now_rfc3339()
    sys.stdout.write(json.dumps(kw) + "\n")
    sys.stdout.flush()


class Recorder:
    """Thread-safe in-memory ring of request records."""

    def __init__(self, max_records=None):
        self.max = int(max_records or os.environ.get("STUB_MAX_RECORDS", "2000"))
        self.lock = threading.Lock()
        self.records = []
        self.seq = 0

    def add(self, rec):
        with self.lock:
            self.seq += 1
            rec["seq"] = self.seq
            self.records.append(rec)
            if len(self.records) > self.max:
                del self.records[: len(self.records) - self.max]
            return self.seq

    def update(self, seq, **kw):
        with self.lock:
            for r in self.records:
                if r["seq"] == seq:
                    r.update(kw)

    def since(self, n):
        with self.lock:
            return [r for r in self.records if r["seq"] > n]

    def clear(self):
        with self.lock:
            self.records = []


def read_body(handler):
    """Reads the request body (Content-Length or chunked). Returns bytes."""
    te = (handler.headers.get("Transfer-Encoding") or "").lower()
    if "chunked" in te:
        out = bytearray()
        while True:
            line = handler.rfile.readline(65537)
            size = int(line.split(b";", 1)[0].strip() or b"0", 16)
            if size == 0:
                while handler.rfile.readline(65537) not in (b"\r\n", b"\n", b""):
                    pass  # trailers
                return bytes(out)
            out += handler.rfile.read(size)
            handler.rfile.readline(3)  # CRLF after the chunk
    n = int(handler.headers.get("Content-Length") or 0)
    return handler.rfile.read(n) if n > 0 else b""


class RecordingHandler(http.server.BaseHTTPRequestHandler):
    """Accepts every method; subclasses implement respond(rec, body)."""

    protocol_version = "HTTP/1.1"
    server_version = "adc-stub"
    sys_version = ""
    recorder = None  # set by serve()
    listener = "main"
    redact_headers = frozenset()
    body_limit = 1 << 20

    def version_string(self):
        return self.server_version

    def __getattr__(self, name):
        if name.startswith("do_"):
            return self._handle
        raise AttributeError(name)

    def log_message(self, fmt, *args):  # quiet default access log; we log JSON ourselves
        pass

    def _record(self, body):
        words = self.requestline.split(" ")
        target = words[1] if len(words) >= 2 else ""
        path, sep, query = target.partition("?")
        enc = "utf-8"
        cut = body[: self.body_limit]
        try:
            text = cut.decode("utf-8")
        except UnicodeDecodeError:
            text, enc = base64.b64encode(cut).decode(), "base64"
        headers = []
        for k, v in self.headers.items():
            headers.append([k, redact(v) if k.lower() in self.redact_headers else v])
        conn = self.connection
        return {
            "time": now_rfc3339(),
            "listener": self.listener,
            "tls": isinstance(conn, ssl.SSLSocket),
            "sni": getattr(conn, "adc_sni", None),
            "source": "%s:%s" % self.client_address[:2],
            "request_line": self.requestline,
            "method": self.command,
            "target": target,
            "path": path,
            "query": query if sep else None,
            "version": self.request_version,
            "headers": headers,
            "body_len": len(body),
            "body_sha256": hashlib.sha256(body).hexdigest(),
            "body": text,
            "body_encoding": enc,
            "body_truncated": len(body) > self.body_limit,
        }

    def _handle(self):
        t0 = time.monotonic()
        body = read_body(self)
        rec = self._record(body)
        seq = self.recorder.add(rec)
        self.seq = seq
        status = None
        try:
            status = self.respond(rec, body)
        finally:
            log("request", listener=self.listener, seq=seq, method=self.command,
                target=rec["target"], status=status, ms=round((time.monotonic() - t0) * 1000, 1))

    def respond(self, rec, body):  # pragma: no cover - overridden
        return self.send_json(200, {"ok": True})

    # --- response helpers -------------------------------------------------------------------

    def send_json(self, status, obj, headers=None):
        data = json.dumps(obj).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(data)))
        for k, v in (headers or {}).items():
            self.send_header(k, v)
        self.end_headers()
        if self.command != "HEAD":
            self.wfile.write(data)
        return status

    def start_sse(self, status=200):
        self.send_response(status)
        self.send_header("Content-Type", "text/event-stream")
        self.send_header("Cache-Control", "no-cache")
        self.send_header("Transfer-Encoding", "chunked")
        self.end_headers()
        self.wfile.flush()

    def write_chunk(self, data):
        if isinstance(data, str):
            data = data.encode()
        if data:
            self.wfile.write(b"%x\r\n%s\r\n" % (len(data), data))
            self.wfile.flush()

    def end_chunks(self):
        self.wfile.write(b"0\r\n\r\n")
        self.wfile.flush()

    def sse_event(self, obj, event=None):
        s = ""
        if event:
            s += "event: %s\n" % event
        s += "data: %s\n\n" % json.dumps(obj)
        self.write_chunk(s)


class AdminHandler(http.server.BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"
    server_version = "adc-stub-admin"
    sys_version = ""
    recorder = None
    extra = None  # optional callable(handler) -> bool for stub-specific admin paths

    def log_message(self, fmt, *args):
        pass

    def _json(self, status, obj):
        data = json.dumps(obj, indent=1).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def do_GET(self):
        u = urllib.parse.urlsplit(self.path)
        if u.path == "/healthz":
            return self._json(200, {"ok": True})
        if u.path == "/_requests":
            q = urllib.parse.parse_qs(u.query)
            since = int(q.get("since", ["0"])[0])
            return self._json(200, {"requests": self.recorder.since(since)})
        if self.extra and self.extra(self):
            return
        self._json(404, {"error": "not found"})

    def do_DELETE(self):
        if urllib.parse.urlsplit(self.path).path == "/_requests":
            self.recorder.clear()
            return self._json(200, {"ok": True})
        self._json(404, {"error": "not found"})


class Server(socketserver.ThreadingMixIn, http.server.HTTPServer):
    daemon_threads = True
    allow_reuse_address = True
    request_queue_size = 128


class TLSServer(Server):
    """TLS listener whose handshake runs in the connection's thread. The certificate is (re)loaded
    from cert_file/key_file whenever their mtime changes (cert-manager renewals). The SNI the
    client sent is stored on the socket as .adc_sni."""

    def __init__(self, addr, handler, cert_file, key_file):
        self.cert_file, self.key_file = cert_file, key_file
        self._ctx, self._mtime, self._lock = None, None, threading.Lock()
        super().__init__(addr, handler)

    def _context(self):
        m = (os.path.getmtime(self.cert_file), os.path.getmtime(self.key_file))
        with self._lock:
            if m != self._mtime:
                ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
                ctx.load_cert_chain(self.cert_file, self.key_file)
                ctx.set_alpn_protocols(["http/1.1"])

                def sni(sock, name, _ctx):
                    sock.adc_sni = name
                ctx.sni_callback = sni
                self._ctx, self._mtime = ctx, m
                log("tls certificate loaded", cert=self.cert_file)
            return self._ctx

    def finish_request(self, request, client_address):
        try:
            request.settimeout(30)
            tls = self._context().wrap_socket(request, server_side=True)
            tls.settimeout(None)
        except (ssl.SSLError, OSError) as e:
            log("tls handshake failed", source="%s:%s" % client_address[:2], error=str(e))
            return
        self.RequestHandlerClass(tls, client_address, self)


def start(server, name):
    t = threading.Thread(target=server.serve_forever, name=name, daemon=True)
    t.start()
    log("listening", listener=name, port=server.server_address[1])
    return t


def make_handler(base, recorder, listener, **attrs):
    attrs.update(recorder=recorder, listener=listener)
    return type("%s_%s" % (base.__name__, listener), (base,), attrs)


def serve_admin(recorder, port=None, extra=None):
    port = int(port or os.environ.get("ADMIN_PORT", "9090"))
    h = type("Admin", (AdminHandler,), {"recorder": recorder, "extra": staticmethod(extra) if extra else None})
    return start(Server(("", port), h), "admin")


def env_set(name, default=""):
    return frozenset(x.strip().lower() for x in os.environ.get(name, default).split(",") if x.strip())


def wait_forever():
    try:
        while True:
            time.sleep(3600)
    except KeyboardInterrupt:
        pass
