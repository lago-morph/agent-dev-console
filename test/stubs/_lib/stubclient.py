"""stubclient: shared HTTP client code for a2a-caller and hook-sender. Python stdlib only.

send() sends the request target byte for byte (no normalisation, no re-encoding) and prints one
JSON object per line on stdout:
  {"event":"request", "method", "url", "target", "headers"}            before sending
  {"event":"response", "t_ms", "status", "reason", "headers"}          headers received
  {"event":"sse", "t_ms", "type", "id", "data", "json"}                each SSE event as it arrives
  {"event":"end", "t_ms", "body_len", "body", "json"}                  end of response
  {"event":"error", "t_ms", "error"}                                   connection / TLS errors
t_ms is milliseconds since the request was written. Header values of Authorization, Cookie and
X-Api-Key are printed as "redacted:sha256=<hex>;len=<n>" (canaries can still be matched by hash).
"""

import hashlib
import http.client
import json
import os
import socket
import ssl
import sys
import time

PRINT_REDACT = {"authorization", "cookie", "x-api-key", "proxy-authorization"}


def out(obj):
    sys.stdout.write(json.dumps(obj) + "\n")
    sys.stdout.flush()


def redact(v):
    b = v.encode("latin-1", "replace")
    return "redacted:sha256=%s;len=%d" % (hashlib.sha256(b).hexdigest(), len(b))


def split_url(url):
    """Returns (scheme, host, port, target) without touching the target's bytes."""
    scheme, sep, rest = url.partition("://")
    if not sep or scheme not in ("http", "https"):
        raise ValueError("URL must start with http:// or https://")
    i = min([x for x in (rest.find("/"), rest.find("?")) if x >= 0] or [len(rest)])
    hostport, target = rest[:i], rest[i:]
    if not target.startswith("/"):
        target = "/" + target
    if hostport.startswith("["):
        host, _, p = hostport[1:].partition("]")
        port = p.lstrip(":")
    else:
        host, _, port = hostport.partition(":")
    port = int(port) if port else (443 if scheme == "https" else 80)
    return scheme, host, port, target, hostport


def parse_resolve(items):
    """curl-style --resolve host:port:addr -> {(host, port): addr}"""
    m = {}
    for r in items or []:
        h, p, a = r.split(":", 2)
        m[(h, int(p))] = a
    return m


class _HTTP(http.client.HTTPConnection):
    def __init__(self, host, port, addr, timeout):
        super().__init__(host, port, timeout=timeout)
        self._addr = addr

    def connect(self):
        self.sock = socket.create_connection((self._addr, self.port), self.timeout)


class _HTTPS(http.client.HTTPSConnection):
    def __init__(self, host, port, addr, timeout, context):
        super().__init__(host, port, timeout=timeout, context=context)
        self._addr, self._ctx = addr, context

    def connect(self):
        sock = socket.create_connection((self._addr, self.port), self.timeout)
        self.sock = self._ctx.wrap_socket(sock, server_hostname=self.host)


def tls_context(insecure=False, cacert=None):
    ctx = ssl.create_default_context(cafile=cacert) if cacert else ssl.create_default_context()
    if insecure:
        ctx.check_hostname = False
        ctx.verify_mode = ssl.CERT_NONE
    return ctx


def add_common_args(p):
    p.add_argument("-H", "--header", action="append", default=[], help="extra header 'Name: value' (repeatable)")
    p.add_argument("-k", "--insecure", action="store_true", help="do not verify the TLS certificate")
    p.add_argument("--cacert", help="CA bundle file for TLS verification")
    p.add_argument("--resolve", action="append", default=[], help="host:port:addr, like curl")
    p.add_argument("--timeout", type=float, default=float(os.environ.get("TIMEOUT", "300")))
    p.add_argument("--max-body", type=int, default=65536, help="max response body bytes printed")


def parse_headers(items):
    hs = []
    for h in items:
        k, sep, v = h.partition(":")
        if not sep:
            raise SystemExit("bad header %r (want 'Name: value')" % h)
        hs.append((k.strip(), v.strip()))
    return hs


def merge_headers(defaults, user):
    """User headers replace defaults of the same name (case-insensitive); order kept."""
    names = {k.lower() for k, _ in user}
    return [(k, v) for k, v in defaults if k.lower() not in names] + list(user)


def send(url, method="GET", headers=(), body=None, insecure=False, cacert=None, resolve=(),
         timeout=300, max_body=65536):
    """Sends one request; prints events (see module doc). Returns (status, body_bytes, sse_events)."""
    scheme, host, port, target, hostport = split_url(url)
    addr = parse_resolve(resolve).get((host, port), host)
    if scheme == "https":
        conn = _HTTPS(host, port, addr, timeout, tls_context(insecure, cacert))
    else:
        conn = _HTTP(host, port, addr, timeout)
    headers = list(headers)
    names = {k.lower() for k, _ in headers}
    if "host" not in names:
        headers.insert(0, ("Host", hostport))
    if body is not None and "content-length" not in names and "transfer-encoding" not in names:
        headers.append(("Content-Length", str(len(body))))
    out({"event": "request", "method": method, "url": url, "target": target,
         "headers": [[k, redact(v) if k.lower() in PRINT_REDACT else v] for k, v in headers]})
    t0 = time.monotonic()
    ms = lambda: round((time.monotonic() - t0) * 1000, 1)  # noqa: E731
    events = []
    try:
        conn.putrequest(method, target, skip_host=True, skip_accept_encoding=True)
        for k, v in headers:
            conn.putheader(k, v)
        conn.endheaders(body)
        t0 = time.monotonic()
        resp = conn.getresponse()
        out({"event": "response", "t_ms": ms(), "status": resp.status, "reason": resp.reason,
             "headers": [[k, v] for k, v in resp.getheaders()]})
        ctype = (resp.getheader("Content-Type") or "").lower()
        data = b""
        if ctype.startswith("text/event-stream"):
            ev = {"type": None, "id": None, "data": []}
            while True:
                line = resp.readline()
                if not line:
                    break
                line = line.rstrip(b"\r\n").decode("utf-8", "replace")
                if line == "":
                    if ev["data"] or ev["type"]:
                        d = "\n".join(ev["data"])
                        try:
                            j = json.loads(d)
                        except ValueError:
                            j = None
                        e = {"event": "sse", "t_ms": ms(), "type": ev["type"], "id": ev["id"], "data": d, "json": j}
                        events.append(e)
                        out(e)
                    ev = {"type": None, "id": None, "data": []}
                elif line.startswith(":"):
                    continue
                else:
                    f, _, v = line.partition(":")
                    v = v[1:] if v.startswith(" ") else v
                    if f == "data":
                        ev["data"].append(v)
                    elif f == "event":
                        ev["type"] = v
                    elif f == "id":
                        ev["id"] = v
        else:
            data = resp.read()
        j = None
        try:
            j = json.loads(data) if data else None
        except ValueError:
            pass
        out({"event": "end", "t_ms": ms(), "status": resp.status, "body_len": len(data),
             "body": data[:max_body].decode("utf-8", "replace"), "json": j, "sse_events": len(events)})
        return resp.status, data, events
    except (OSError, http.client.HTTPException) as e:
        out({"event": "error", "t_ms": ms(), "error": "%s: %s" % (type(e).__name__, e)})
        return None, b"", events
    finally:
        conn.close()
