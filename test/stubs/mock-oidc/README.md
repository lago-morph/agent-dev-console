# mock-oidc

Test IdP of the slice smoke sets (`docs/08` §3.1 "OIDC IdP (test realm)", identities of §3.2;
bead adc-cy3.2). Python stdlib only. **It signs in whoever asks: tests only.**

Issuer `http://mock-oidc.adc-stubs.svc.cluster.local:8080` (env `ISSUER`; Service port 8080).
The console reaches it in the cluster; the S1 install points `auth.oidc` at it
(`test/smoke/s1/values-smoke.yaml`).

| Path | What |
|---|---|
| `GET /.well-known/openid-configuration` | discovery |
| `GET /authorize?login_hint=<sub>&redirect_uri=..&state=..&nonce=..&client_id=..` | `302` to `redirect_uri?code=..&state=..` (ID token `sub` = `login_hint`) |
| `POST /token` | the code's claims as an RS256 ID token (adds `iss`, `iat`, `exp` = 1 h); any client, any secret, PKCE not checked |
| `GET /jwks` | the public key (RSA 2048, made at start) |
| `GET /healthz` | `{"ok": true}` |

The code is not stored: it is `base64url(JSON)` of the claims to issue (at least `sub`;
`nonce` and `aud` come from the authorization request). A test that cannot reach `/authorize`
(the smoke runs on the host and reaches only the console) makes the code itself, e.g.
`{"sub":"sub-alice","groups":["adc-admins"],"nonce":<nonce>,"aud":<client id>}`; see `login`
in `test/smoke/console.bash`.

Install: `STUBS=mock-oidc test/stubs/deploy/install.sh <context>` (not in the default set).
