# SP-40 (adc-qly): OIDC claims from Sign in with Cloudflare and Google; how the admin role can be resolved

Date: 2026-12-12 (prep), 2026-12-14 (capture). Status: **Cloudflare claims captured at the owner's sign-in; the admin-role decision waits for the owner.**
Versions: Vault `hashicorp/vault:2.2.2` (vault-0, ns vault), kubectl v1.37.3,
`@lago-morph/prototype-framework` 0.2.0-rc03 (pinned in prototype/devconsole/package.json).

Files: `run.sh` (read-only, re-runnable, PASS/FAIL/OBSERVED/PENDING), `capture-claims.sh`
(claim names and shapes from Vault's debug stream, never values; `--selftest` shows the output format),
`claims-cloudflare.txt` (written by capture-claims.sh at the owner's login on 2026-12-14; names and
shapes, no values), `cloud-sandbox.sh` (the flow used for that login, see below).

## 1. Sign in with Cloudflare (issuer https://dash.cloudflare.com)

| Question | Observed fact | Evidence |
|---|---|---|
| What does discovery advertise? | `claims_supported: ["sub"]` only; `scopes_supported: ["offline_access","offline","openid"]`; `claims_parameter_supported: false` (no way to request extra claims); `userinfo_endpoint: https://dash.cloudflare.com/oauth2/userinfo`; RS256 only. | `run.sh` C1 (`curl https://dash.cloudflare.com/.well-known/openid-configuration`) |
| Userinfo shape from docs? | Not documented. Cloudflare's docs (cloudflare-docs `fundamentals/oauth/integrate-with-cloudflare.mdx`) list only the endpoint URL. The OAuth scopes are API permission scopes (410 of them via `GET /oauth/scopes`), not OIDC profile scopes. | `gh api repos/cloudflare/cloudflare-docs/contents/src/content/docs/fundamentals/oauth/…`; `run.sh` C3 |
| Scopes the prototype framework requests | `openid user-details.read memberships.read` (PAR-415, `dist/auth-app/params.js`). The ID token is checked for `iss, aud, azp, nonce, exp, sub`; `email`/`email_verified` are read **if present**, otherwise email comes from `GET /client/v4/user` (comment: "the fallback when the ID token has none"). | `run.sh` C6 (npm pack of 0.2.0-rc03; `dist/auth-app/{params,id-token,sign-in,upstream}.js`) |
| How the framework decides admin | Not from a claim. After login it calls `GET /client/v4/memberships` with the user's access token (scope `memberships.read`), picks the `accepted` membership of the configured account, and maps role names `"Super Administrator - All Privileges"` or `"Administrator"` to admin (PAR-413), else user. No membership of the account → refused. Role re-read every 5 min (PAR-425). | `dist/auth-app/roles.js`, `sign-in.js`; skill `reference/current-user.md` |
| What the Vault client registration yields | Client `agent-dev-console-dev-vault`: scopes `user-details.read, openid` (no `memberships.read`), response_types `code, id_token`, visibility `private` (only members of the account can authorize, per Cloudflare docs). Vault role `owner`: `user_claim=sub`, `bound_subject` = Super Administrator user id, `oidc_scopes=user-details.read`, `groups_claim` empty, `claim_mappings` null, `verbose_oidc_logging=true`. Vault merges `/userinfo` into the claims it logs (vault-plugin-auth-jwt `path_oidc.go`). So the capture shows ID token ∪ userinfo for these scopes. | `run.sh` C3, C4 |
| Any group concept at Cloudflare? | Account members have `roles` (names, e.g. `Super Administrator - All Privileges`, `HTTP Applications Read` in this account) and `policies`. Account IAM user groups exist (`GET /accounts/<id>/iam/user_groups` → success, 0 groups here), but no OAuth scope or `/memberships` field exposes them (Membership type in cloudflare-typescript: `id, account, api_access_enabled, permissions, roles, status`). The OAuth client registration has no claims/group settings (fields: client_name, scopes, optional_scopes, redirect_uris, response_types, grant_types, token_endpoint_auth_method, visibility). `access-group.*` scopes belong to Zero Trust Access, not to the sign-in identity. | `run.sh` C3; cloudflare-typescript `src/resources/memberships/memberships.ts` |
| Where do the verbose OIDC claims appear? | **Not in `kubectl logs vault-0`**: the plugin logs `"OIDC provider response"` (`id_token` with signature stripped, and `claims`) at DEBUG, and this server logs at INFO (0 DEBUG lines in the pod log). `vault monitor -log-level=debug` streams sub-INFO lines to one client without changing the server (checked: TRACE lines arrived). The plugin's DEBUG lines arrived the same way at the login of 2026-12-14. | `run.sh` C4; `path_oidc.go` lines 264-320; 35 s monitor test |

**Captured 2026-12-14** (owner signed in through `cloud-sandbox.sh`; client
`agent-dev-console-cs-sp40-vault`, scopes `openid user-details.read`, Vault role `sp40`; Vault login ok).
What Vault received, ID token and `/userinfo` merged (`claims-cloudflare.txt`, `run.sh` C5):

| Claim | Source | Shape |
|---|---|---|
| `sub` | ID token | string, 32 hex characters |
| `email` | ID token | string, email-like |
| `email_verified` | ID token | boolean |
| `aud` | ID token | array of 1 string (32 hex) |
| `iss`, `exp`, `iat`, `auth_time`, `rat` | ID token | url / numbers |
| `at_hash`, `jti`, `sid` | ID token | string / uuid / uuid |

* `email` and `email_verified` are in the ID token, although discovery advertises only `sub`.
* No `name` claim. No group or role claim. No `azp` claim.
* `/userinfo` added no claim that was not already in the ID token (no claim has source `userinfo`).
* One login of one user (the account's Super Administrator) with these two scopes; nothing else was tried.
* Limits of the capture: it shows what Vault logged, not the raw token (Vault's `nonce` is not in the
  list although Vault sends one); it cannot tell whether `/userinfo` returned a subset of these claims
  or nothing; only the shape of `email_verified` (boolean) was recorded, not its value.
* Torn down on 2026-12-14 after the capture: the OAuth client `agent-dev-console-cs-sp40-vault`, the
  Vault mount `oidc-cs-sp40/` and the proxy settings on the Vault StatefulSet. A raw copy of Vault's
  debug lines, with values, stays on the capture host in a mode-600 file outside the repo.

## 2. Google OIDC (issuer https://accounts.google.com)

| Question | Observed fact | Evidence |
|---|---|---|
| Discovery | `claims_supported: aud, email, email_verified, exp, family_name, given_name, iat, iss, name, picture, sub`; scopes `openid, email, profile`; userinfo `https://openidconnect.googleapis.com/v1/userinfo`. | `run.sh` C2 |
| ID token claims (docs) | Always: `aud, exp, iat, iss, sub`. Plus `azp`, `at_hash`; `email`, `email_verified` with scope `email`; `name, given_name, family_name, picture, profile, locale` "might be provided" with `profile`; `nonce`; `amr`/`auth_time` only when requested and enabled; **`hd`** = Workspace / Cloud organization domain, present only for such accounts (absent for consumer gmail.com). Google says: use `sub` as the key, not `email`; check `hd`, not the email domain, for domain restriction. No `groups` claim exists. | https://developers.google.com/identity/openid-connect/openid-connect ("Obtaining user information from the ID token") |
| Groups | Not in the ID token or userinfo. Membership must be looked up by API after login: Cloud Identity `groups.memberships.checkTransitiveMembership` (scope `cloud-identity.groups.readonly`; **only Workspace Enterprise Standard/Plus, Enterprise for Education, Cloud Identity Premium**, else 403; caller needs view permission on the membership), or Admin SDK Directory `members.hasMember` (scopes `admin.directory.group[.member].readonly`; per general Directory API rules this needs an admin or a service account with domain-wide delegation, from knowledge, not re-checked). Consumer accounts have no groups at all. | cloud.google.com/identity/docs/reference/rest/v1/groups.memberships/checkTransitiveMembership; developers.google.com/workspace/admin/directory/reference/rest/v1/members/hasMember |
| Real token | Not taken: the owner has not provided a Google OAuth client (optional; see below). | — |

## 3. Can either provider supply "the group that grants admin"?

* **Cloudflare: no.** The captured login carried no group or role claim (§1; discovery's
  `claims_supported: ["sub"]` is not exhaustive, `email` arrived unadvertised), none is requestable (no claims parameter), the OAuth client has no claim configuration, and account IAM user groups are
  not exposed to OAuth clients. The nearest equivalent is the account **role** from `GET /memberships`
  (an API call with scope `memberships.read`, as the prototype framework does), configured
  provider-side by giving the person a role in Manage Account → Members.
* **Google: no, not as a claim.** The nearest claim is `hd` (a whole Workspace domain, not a group).
  Group membership needs a post-login API call, available only for Workspace/Cloud Identity editions
  named above, configured provider-side by creating a Google Group in the Admin console and adding members.
* Provider-side ways to get a real `groups` claim exist only by putting another IdP/broker in front
  (e.g. Cloudflare Zero Trust Access as an OIDC "SaaS app" passing an upstream IdP's groups, or a
  broker such as Dex/Keycloak that reads Google groups via the Directory API). That is a new component;
  the owner chose Sign in with Cloudflare, not Zero Trust Access, for the MVP.

## How the owner's sign-in is captured (done on 2026-12-14 through `cloud-sandbox.sh`, below)

The steps for the dev cluster, kept for a repeat:

The capture must listen **while** the owner signs in (DEBUG lines are not kept in the pod log), so:

1. **Lead**, on the ai-sandbox host, in the worktree: run
   `test/spikes/sp-40/capture-claims.sh` (waits up to 20 min, `SP40_WAIT` seconds to change).
   When it prints "the owner can sign in now", ask the owner.
2. **Owner**, in a browser that allows pop-ups for vault.shareplay.com:
   1. Open https://vault.shareplay.com/ui/
   2. Method: **OIDC**. Role: leave **empty** (default role `owner`). Click **Sign in with OIDC Provider**.
   3. In the pop-up (dash.cloudflare.com): sign in to Cloudflare as the account's **Super Administrator**
      (the account that holds shareplay.com) if not already signed in; if asked, select that account;
      the consent screen lists client `agent-dev-console-dev-vault` asking for **User Details Read**.
      Click **Authorize**.
   4. The pop-up closes and the Vault UI shows the dashboard. (An error "sub claim does not match
      bound subject" means a different Cloudflare user signed in.) Tell the lead "done".
3. The capture command ends by itself, writes `test/spikes/sp-40/claims-cloudflare.txt` (names,
   `id_token`/`userinfo` source, shape class such as `string(hex32)` or `string(email-like)`; no
   values) and prints it. Then `test/spikes/sp-40/run.sh` turns C5 from PENDING into PASS/OBSERVED;
   update this file's §1 and commit.

**From a host that nothing outside can reach (cloud sandbox, MVP cluster):** `cloud-sandbox.sh`
(its header explains the flow). cloudflared cannot leave such a host (2026-12-12: TCP to
`region1.v2.argotunnel.com:7844` refused directly, and reset in the TLS handshake through the
HTTPS proxy on 7844 and 443), so there is no tunnel: the redirect URI is on a host name without a
DNS record, the owner copies the failed page's address back, and `cloud-sandbox.sh complete` hands
code and state to Vault's callback while `capture-claims.sh` listens. Temporary names: OAuth
client `agent-dev-console-cs-sp40-vault`, Vault mount `oidc-cs-sp40/`, role `sp40`.

Optional, only if the owner wants a real Google token: the owner creates a Google OAuth client
(Google Cloud console → APIs & Services → Credentials → OAuth client ID, type Web application) and
stores it on the host; not needed to answer §3, since Google documents that no groups claim exists.

## Decision waiting (owner; not decided here)

How is the admin role resolved when the provider sends no group claim? Options, factually:

| # | Option | Works with | Notes |
|---|---|---|---|
| A | Provider account role via API after login (Cloudflare `GET /memberships`, roles → admin), as the prototype framework does | Cloudflare only | Needs scope `memberships.read` and a provider-specific call; Google has no counterpart for consumer accounts. |
| B | Admin list of subject IDs (`sub`) in the Helm values | any provider | Stable IDs (Google says key on `sub`); Vault's role `owner` works this way (`bound_subject`). The ID must be learned first (e.g. from the console's own "who am I"). |
| C | Admin list of verified emails in the Helm values | any provider that sends a verified email | Cloudflare sent `email` and `email_verified` in the ID token in the one captured login (2026-12-14; the value of `email_verified` was not recorded); Google warns email can change and is not a unique key. |
| D | Generic claim rule in the Helm values (claim name + value or "contains"), e.g. `groups contains X`, `sub in [...]`, `hd == example.com` | any provider | Keeps A-23's wording for providers that do send groups; `hd` alone grants a whole domain. |
| E | Group via a broker in front of the provider (Zero Trust Access SaaS app, Dex, Keycloak) emitting `groups` | any upstream with groups | Extra component to run; groups still have to come from somewhere (Google needs Workspace/Cloud Identity). |
| F | Google group lookup via Cloud Identity / Directory API after login | Google Workspace / Cloud Identity Premium only | Consumer gmail friends have no groups. |
| G | Admin set in the console (first user, or a bootstrap admin from Helm, then a stored list) | any provider | Moves the admin list out of the values file. |

## Can now be written

* 04 C3 / X6 and the chart's auth values: "the IdP sends an admin group claim" is not true for
  either MVP provider; the role-resolution design must use one of the options above (owner decision).
  Neither Cloudflare nor Google needs a `groups` claim mapping configured provider-side for the MVP.
* 04 T-15 (admin spoofing via claims): Cloudflare's ID token carried `sub`, `email` and
  `email_verified` and no group or role claim, so with these scopes an admin rule can key only on those (`memberships.read` untested, see below).
* Google login config: scopes `openid email profile`; key users on `sub`; `hd` usable as a domain filter.

## Still open

* Whether `memberships.read` (not requested by the Vault client) changes the ID token's claims: not
  tested; would need a second client or role.
* Real Google token: only if the owner provides a client.
