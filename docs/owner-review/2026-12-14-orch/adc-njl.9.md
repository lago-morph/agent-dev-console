# adc-njl.9: console login client at Cloudflare (provisional decisions, 2026-12-14)

1. **Scopes of the client.** The bead says "scopes per the adc-az3 result". 00 §23 (owner,
   2026-12-14) takes the admin role from a list of subjects in a ConfigMap, not from the
   Cloudflare account role, so `memberships.read` (which the prototype framework uses to read the
   role) is not needed. Chosen: `user-details.read` (Cloudflare adds `openid`), the scopes of
   the SP-40 capture, which delivered `sub`, `email`, `email_verified`. If the owner wants
   `memberships.read` (or another scope): change `SCOPES` and `WANT_SCOPES` in
   `platform/idp/idp-lib.sh` and rerun `idp/install.sh`, which updates the client in place.
   Rework: two lines.
2. **Vault property name of the client secret.** 04 §9.1 gives only the remote key
   `adc/oidc-client-secret`. Chosen: property `clientSecret` (like the values key), plus a
   non-secret property `clientId` so a rerun knows which client the secret belongs to. If C9
   picks another property: rename `OIDC_SECRET_PROPERTY` and rerun (the client is kept only if
   the secret is found, so a rename replaces the client once). Rework: one line.
3. **Script name.** The bead names `register-console-client.sh`; every other area uses
   `install.sh`, which `up.sh` runs. Chosen: `idp/install.sh`. Rework: a rename.
