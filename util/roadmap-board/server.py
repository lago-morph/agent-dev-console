#!/usr/bin/env python3
"""Roadmap board server (Python standard library only).

  GET  /                the page (board.html)
  GET  /data            the snapshot (--snapshot)
  POST /save            writes the decisions to --saved (last save wins)
  GET  /auth/login      "Sign in with Cloudflare" (OIDC code flow with PKCE, private OAuth client)
  GET  /auth/callback

With --auth FILE (JSON: client_id, client_secret) every path needs a session of one of the
--allow-sub subjects. --no-auth is for local tests and only allowed on a loopback address.
"""
import argparse
import base64
import hashlib
import http.server
import ipaddress
import json
import os
import secrets
import sys
import tempfile
import time
import urllib.parse
import urllib.request

ISSUER = "https://dash.cloudflare.com"
SESSION_SECONDS = 12 * 3600
LOGIN_SECONDS = 600
MAX_BODY = 1 << 20
# Cloudflare refuses Python's default User-Agent (403).
UA = "roadmap-board"
HERE = os.path.dirname(os.path.abspath(__file__))


def b64url(b):
    return base64.urlsafe_b64encode(b).rstrip(b"=").decode()


def b64url_decode(s):
    return base64.urlsafe_b64decode(s + "=" * (-len(s) % 4))


class Board:
    def __init__(self, args):
        self.args = args
        self.auth = None
        if args.auth:
            with open(args.auth) as f:
                self.auth = json.load(f)
        self.sessions = {}  # token -> expiry
        self.logins = {}    # state -> {nonce, verifier, exp}
        self._meta = None

    def discovery(self):
        if self._meta is None:
            req = urllib.request.Request(f"{ISSUER}/.well-known/openid-configuration", headers={"User-Agent": UA})
            with urllib.request.urlopen(req, timeout=30) as r:
                self._meta = json.load(r)
        return self._meta


class Handler(http.server.BaseHTTPRequestHandler):
    server_version = "roadmap-board"
    board: Board = None

    def log_message(self, fmt, *a):  # path only: no query strings (codes, states) in the journal
        sys.stderr.write("%s %s %s\n" % (self.command, urllib.parse.urlsplit(self.path).path, a[1] if len(a) > 1 else ""))

    def send(self, code, body=b"", ctype="text/plain; charset=utf-8", headers=()):
        if isinstance(body, str):
            body = body.encode()
        self.send_response(code)
        self.send_header("Content-Type", ctype)
        self.send_header("Content-Length", str(len(body)))
        self.send_header("Cache-Control", "no-store")
        self.send_header("X-Frame-Options", "DENY")
        for k, v in headers:
            self.send_header(k, v)
        self.end_headers()
        self.wfile.write(body)

    def cookie(self, name):
        for part in (self.headers.get("Cookie") or "").split(";"):
            k, _, v = part.strip().partition("=")
            if k == name:
                return v
        return None

    def signed_in(self):
        b = self.board
        if b.auth is None:
            return True
        tok = self.cookie("rb_session")
        exp = b.sessions.get(tok) if tok else None
        return exp is not None and exp > time.time()

    def do_GET(self):
        path = urllib.parse.urlsplit(self.path).path
        if path == "/auth/login":
            return self.login()
        if path == "/auth/callback":
            return self.callback()
        if not self.signed_in():
            return self.send(302, headers=[("Location", "/auth/login")])
        if path == "/":
            with open(os.path.join(HERE, "board.html"), "rb") as f:
                return self.send(200, f.read(), "text/html; charset=utf-8")
        if path == "/data":
            with open(self.board.args.snapshot, "rb") as f:
                return self.send(200, f.read(), "application/json")
        return self.send(404, "not found\n")

    def do_POST(self):
        if urllib.parse.urlsplit(self.path).path != "/save":
            return self.send(404, "not found\n")
        if not self.signed_in():
            return self.send(401, "sign in first\n")
        # A cross-site form cannot send application/json without a CORS preflight, which this
        # server never answers; the session cookie is SameSite=Lax as well.
        if (self.headers.get("Content-Type") or "").split(";")[0].strip() != "application/json":
            return self.send(415, "application/json only\n")
        n = int(self.headers.get("Content-Length") or 0)
        if n <= 0 or n > MAX_BODY:
            return self.send(413, "body too large or empty\n")
        try:
            data = json.loads(self.rfile.read(n))
            if not isinstance(data, dict) or not all(isinstance(data.get(k), list) for k in ("releases", "moves", "tentative")):
                raise ValueError("releases, moves and tentative must be lists")
        except ValueError as e:
            return self.send(400, f"bad decisions: {e}\n")
        data["saved_at"] = time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime())
        out = self.board.args.saved
        os.makedirs(os.path.dirname(out), exist_ok=True)
        fd, tmp = tempfile.mkstemp(dir=os.path.dirname(out), prefix=".saved-")
        with os.fdopen(fd, "w") as f:
            json.dump(data, f, indent=1)
            f.write("\n")
        os.replace(tmp, out)
        return self.send(200, "saved\n")

    # ------------------------------------------------------------ sign-in
    def login(self):
        b = self.board
        if b.auth is None:
            return self.send(302, headers=[("Location", "/")])
        now = time.time()
        for s in [s for s, v in b.logins.items() if v["exp"] < now]:
            del b.logins[s]
        state, nonce, verifier = (secrets.token_urlsafe(32) for _ in range(3))
        b.logins[state] = {"nonce": nonce, "verifier": verifier, "exp": now + LOGIN_SECONDS}
        q = urllib.parse.urlencode({
            "response_type": "code", "client_id": b.auth["client_id"], "redirect_uri": b.args.public_url + "/auth/callback",
            "scope": "openid user-details.read", "state": state, "nonce": nonce,
            "code_challenge": b64url(hashlib.sha256(verifier.encode()).digest()), "code_challenge_method": "S256"})
        return self.send(302, headers=[("Location", b.discovery()["authorization_endpoint"] + "?" + q)])

    def callback(self):
        b = self.board
        if b.auth is None:
            return self.send(302, headers=[("Location", "/")])
        q = urllib.parse.parse_qs(urllib.parse.urlsplit(self.path).query)
        state, code = (q.get("state") or [""])[0], (q.get("code") or [""])[0]
        ls = b.logins.pop(state, None)
        if not ls or ls["exp"] < time.time() or not code:
            return self.send(400, "sign-in failed: start again at /\n")
        basic = base64.b64encode(("%s:%s" % (urllib.parse.quote(b.auth["client_id"], safe=""),
                                             urllib.parse.quote(b.auth["client_secret"], safe=""))).encode()).decode()
        req = urllib.request.Request(b.discovery()["token_endpoint"], method="POST",
                                     headers={"User-Agent": UA, "Authorization": "Basic " + basic, "Content-Type": "application/x-www-form-urlencoded"},
                                     data=urllib.parse.urlencode({"grant_type": "authorization_code", "code": code,
                                                                  "redirect_uri": b.args.public_url + "/auth/callback",
                                                                  "code_verifier": ls["verifier"]}).encode())
        try:
            with urllib.request.urlopen(req, timeout=30) as r:
                tok = json.load(r)
            # The ID token comes straight from the token endpoint over TLS (OIDC Core 3.1.3.7):
            # its claims are checked, its signature is not.
            claims = json.loads(b64url_decode(tok["id_token"].split(".")[1]))
        except Exception:  # noqa: BLE001 - any failure is a failed sign-in
            return self.send(403, "sign-in failed: start again at /\n")
        aud = claims.get("aud")
        aud = aud if isinstance(aud, list) else [aud]
        if (claims.get("iss") != ISSUER or b.auth["client_id"] not in aud or not claims.get("exp", 0) > time.time()
                or claims.get("nonce") != ls["nonce"] or claims.get("sub") not in b.args.allow_sub):
            sys.stderr.write("sign-in refused for subject %r\n" % claims.get("sub"))
            return self.send(403, "not allowed\n")
        token = secrets.token_urlsafe(32)
        b.sessions[token] = time.time() + SESSION_SECONDS
        return self.send(302, headers=[("Location", "/"), ("Set-Cookie",
                         f"rb_session={token}; Path=/; Max-Age={SESSION_SECONDS}; HttpOnly; Secure; SameSite=Lax")])


def main():
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    p.add_argument("--bind", default="127.0.0.1")
    p.add_argument("--port", type=int, default=8790)
    p.add_argument("--snapshot", required=True)
    p.add_argument("--saved", required=True)
    p.add_argument("--auth", help="JSON file with client_id and client_secret of the OAuth client")
    p.add_argument("--allow-sub", action="append", default=[], help="Cloudflare subject allowed to sign in (repeatable)")
    p.add_argument("--public-url", default="https://roadmap.shareplay.com")
    p.add_argument("--no-auth", action="store_true", help="no sign-in (loopback addresses only, for tests)")
    args = p.parse_args()
    if args.no_auth:
        if not ipaddress.ip_address(args.bind).is_loopback:
            p.error("--no-auth is only allowed on a loopback address")
        args.auth = None
    elif not args.auth or not args.allow_sub:
        p.error("--auth and at least one --allow-sub are required (or --no-auth on loopback)")
    Handler.board = Board(args)
    srv = http.server.ThreadingHTTPServer((args.bind, args.port), Handler)
    sys.stderr.write(f"roadmap board on http://{args.bind}:{args.port}\n")
    srv.serve_forever()


if __name__ == "__main__":
    main()
