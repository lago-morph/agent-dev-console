"""mock-oidc: the test IdP of the slice smoke sets (08 §3.1 "OIDC IdP (test realm)", §3.2 test
identities; docs/10 §6.2 S1). Python stdlib only.

It signs in whoever asks, with the claims the caller names. Never use it for anything but tests.

  GET  /.well-known/openid-configuration   discovery (issuer = $ISSUER)
  GET  /authorize?login_hint=<sub>&redirect_uri=..&state=..&nonce=..&client_id=..
                                           302 to redirect_uri?code=<code>&state=<state>
  POST /token                              code -> {"id_token": <RS256 JWT>, ...}; any client
  GET  /jwks                               the public key
  GET  /healthz                            {"ok": true}

The code is not a secret and not stored: it is base64url(JSON) of the ID token claims to issue
(at least "sub"; "nonce" and "aud" are filled from the authorization request). A test that
cannot reach /authorize (the slice smoke runs outside the cluster and only reaches the console)
makes the code itself: {"sub": "sub-alice", "groups": ["adc-admins"], "nonce": <nonce of the
console's authorization URL>, "aud": <client id>}. /token adds iss, iat and exp (1 h) and signs.
The RSA key (2048 bit) is generated at start, so a restart invalidates nothing the console keeps
(the console keeps its own session cookie).
"""

import base64
import hashlib
import http.server
import json
import os
import secrets
import socketserver
import sys
import time
import urllib.parse

ISSUER = os.environ.get("ISSUER", "http://mock-oidc.adc-stubs.svc.cluster.local:8080").rstrip("/")
PORT = int(os.environ.get("PORT", "8080"))
KID = "mock-oidc-1"


def log(msg, **kw):
    kw["msg"] = msg
    sys.stdout.write(json.dumps(kw) + "\n")
    sys.stdout.flush()


def b64url(b):
    return base64.urlsafe_b64encode(b).rstrip(b"=").decode()


def b64url_decode(s):
    return base64.urlsafe_b64decode(s + "=" * (-len(s) % 4))


def int_bytes(n):
    return n.to_bytes((n.bit_length() + 7) // 8, "big")


# ---- RSA (key generation and PKCS#1 v1.5 SHA-256 signatures) -------------------------------

def is_probable_prime(n, rounds=40):
    if n < 2:
        return False
    for p in (2, 3, 5, 7, 11, 13, 17, 19, 23, 29, 31, 37):
        if n % p == 0:
            return n == p
    d, r = n - 1, 0
    while d % 2 == 0:
        d //= 2
        r += 1
    for _ in range(rounds):
        x = pow(secrets.randbelow(n - 3) + 2, d, n)
        if x in (1, n - 1):
            continue
        for _ in range(r - 1):
            x = pow(x, 2, n)
            if x == n - 1:
                break
        else:
            return False
    return True


def prime(bits):
    while True:
        c = secrets.randbits(bits) | (1 << (bits - 1)) | (1 << (bits - 2)) | 1
        if is_probable_prime(c):
            return c


def new_key(bits=2048, e=65537):
    while True:
        p, q = prime(bits // 2), prime(bits // 2)
        phi = (p - 1) * (q - 1)
        n = p * q
        if p != q and phi % e != 0 and n.bit_length() == bits:
            return n, e, pow(e, -1, phi)


# DigestInfo prefix of SHA-256 (RFC 8017 §9.2, note 1).
SHA256_PREFIX = bytes.fromhex("3031300d060960864801650304020105000420")


def sign_rs256(key, data):
    n, _, d = key
    k = (n.bit_length() + 7) // 8
    t = SHA256_PREFIX + hashlib.sha256(data).digest()
    em = b"\x00\x01" + b"\xff" * (k - len(t) - 3) + b"\x00" + t
    return pow(int.from_bytes(em, "big"), d, n).to_bytes(k, "big")


def jwt(key, claims):
    header = {"alg": "RS256", "typ": "JWT", "kid": KID}
    signing_input = b64url(json.dumps(header).encode()) + "." + b64url(json.dumps(claims).encode())
    return signing_input + "." + b64url(sign_rs256(key, signing_input.encode()))


# ---- HTTP ------------------------------------------------------------------------------------

def make_handler(key):
    n, e, _ = key

    class Handler(http.server.BaseHTTPRequestHandler):
        server_version = "mock-oidc"

        def log_message(self, fmt, *args):
            pass

        def send_json(self, status, obj):
            body = json.dumps(obj).encode()
            self.send_response(status)
            self.send_header("Content-Type", "application/json")
            self.send_header("Cache-Control", "no-store")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)

        def do_GET(self):
            u = urllib.parse.urlsplit(self.path)
            q = dict(urllib.parse.parse_qsl(u.query))
            if u.path == "/.well-known/openid-configuration":
                self.send_json(200, {
                    "issuer": ISSUER,
                    "authorization_endpoint": ISSUER + "/authorize",
                    "token_endpoint": ISSUER + "/token",
                    "jwks_uri": ISSUER + "/jwks",
                    "response_types_supported": ["code"],
                    "subject_types_supported": ["public"],
                    "id_token_signing_alg_values_supported": ["RS256"],
                    "scopes_supported": ["openid"],
                    "code_challenge_methods_supported": ["S256", "plain"],
                })
            elif u.path == "/jwks":
                self.send_json(200, {"keys": [{
                    "kty": "RSA", "use": "sig", "alg": "RS256", "kid": KID,
                    "n": b64url(int_bytes(n)), "e": b64url(int_bytes(e)),
                }]})
            elif u.path == "/authorize":
                if not q.get("login_hint") or not q.get("redirect_uri"):
                    self.send_json(400, {"error": "invalid_request",
                                         "error_description": "login_hint and redirect_uri are required"})
                    return
                claims = {"sub": q["login_hint"], "aud": q.get("client_id", "")}
                if q.get("nonce"):
                    claims["nonce"] = q["nonce"]
                code = b64url(json.dumps(claims).encode())
                sep = "&" if "?" in q["redirect_uri"] else "?"
                loc = q["redirect_uri"] + sep + urllib.parse.urlencode({"code": code, "state": q.get("state", "")})
                self.send_response(302)
                self.send_header("Location", loc)
                self.send_header("Content-Length", "0")
                self.end_headers()
            elif u.path == "/healthz":
                self.send_json(200, {"ok": True})
            else:
                self.send_json(404, {"error": "not_found"})

        def do_POST(self):
            u = urllib.parse.urlsplit(self.path)
            if u.path != "/token":
                self.send_json(404, {"error": "not_found"})
                return
            length = int(self.headers.get("Content-Length") or 0)
            form = dict(urllib.parse.parse_qsl(self.rfile.read(length).decode("utf-8", "replace")))
            try:
                claims = json.loads(b64url_decode(form.get("code", "")))
                if not isinstance(claims, dict) or not claims.get("sub"):
                    raise ValueError("no sub")
            except (ValueError, TypeError):
                self.send_json(400, {"error": "invalid_grant"})
                return
            if not claims.get("aud"):
                claims["aud"] = form.get("client_id", "")
            now = int(time.time())
            claims.setdefault("iat", now)
            claims.setdefault("exp", now + 3600)
            claims["iss"] = ISSUER
            log("token", sub=claims["sub"])
            self.send_json(200, {
                "access_token": secrets.token_urlsafe(24),
                "token_type": "Bearer",
                "expires_in": 3600,
                "id_token": jwt(key, claims),
            })

    return Handler


class Server(socketserver.ThreadingMixIn, http.server.HTTPServer):
    daemon_threads = True
    allow_reuse_address = True


def main():
    key = new_key()
    log("listening", issuer=ISSUER, port=PORT)
    Server(("", PORT), make_handler(key)).serve_forever()


if __name__ == "__main__":
    main()
