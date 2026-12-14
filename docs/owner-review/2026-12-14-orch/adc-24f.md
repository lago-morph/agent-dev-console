# C3 Authentication and PolicyEngine (adc-24f): provisional decisions

Decisions taken while the owner was away (orchestrator brief). Each is cheap to change.

## PolicyEngine (adc-24f.1)

1. **What counts as an "add" for adminConnect (docs/04 §4.2.2 step 5).**
   Question: step 3 builds the diff by "Source+Role key", but chain items may move (FR-195).
   Taken literally, moving a Prompt with adminConnect from position 0 to 2 is a changed target
   at both positions, so a user could not reorder a chain holding such a Prompt.
   Options: (a) key by role (literal step 3); (b) key by role class and target, as a multiset
   (`promptChain[i]` is one class, every other role its own).
   Choice: (b). A changed target of `model` (etc.) is still an add of the new target; a second
   copy of the same Prompt in the chain is an add; moving is not.
   Why: `02` §5 makes reordering a matter of the Worker's adminEdit only (FR-195, `00` §20.17).
   If otherwise: one function (`connectReasons` in `pkg/authz/engine.go`). Cost: small.

2. **Editing and unlocking a locked relationship (revised in adc-24f.3).**
   Step 2 (r8) says a locked association of `after` that matches no locked one of `before` is
   `flagsAdminOnly` (the user locked it); step 4 says a lost locked association is
   `adminRelate`. Editing a locked item in place (text, target, sending fields) hits both,
   but IT-PE-07 (i) and IT-PE-11 (a) expect one `adminRelate` reason; and clearing the lock
   (IT-PE-07 k) expects `flagsAdminOnly`, which step 4 alone does not give.
   Choice: a locked association of `after` in the same role (position) as a lost locked one
   is an edit of that relationship: `adminRelate` only. A lost locked association that is
   still there in the same role, same target and attrs, but unlocked, gets `adminRelate`
   (step 4) and `flagsAdminOnly` (the lock was cleared). A duplicate elsewhere in the chain
   does not count as the unlocked copy (IT-PE-07 h).
   If otherwise: two loops in `update` (`pkg/authz/engine.go`). Cost: small.

3. **`AuthorizeAction` with an action other than displayValue / writeValue.**
   docs/04 defines only those two (invoke withdrawn: denied with no reason).
   Choice: every other action is denied with no reason, for admin too (fail-safe; the API never
   sends one). If otherwise: one condition. Cost: none.

4. **`AllowedActions.DisplayValue` / `WriteValue` on an object that is not a Credential.**
   The engine compares no kind (IT-PE-31), so these follow `AuthorizeAction`: for a user, true
   iff adminEdit is unset. The UI shows them only for Credentials.
   If otherwise: the caller (C5) clears them for other kinds. Cost: none.

5. **Location of the permission-matrix fixture (adc-24f.3).**
   docs/10 §4 names `test/fixtures/policy/matrix.yaml`, which is C10's path (AGENTS.md).
   Choice: `pkg/authz/testdata/policy/` (owned by C3; Go's testdata convention).
   If otherwise: move the directory and one path in the test. Cost: none.

## OIDC Authenticator (adc-24f.2)

Session, cookie and key handling are outside this effort (`00` §19.1.3) and are the
implementation's own; these are the choices made, all in `pkg/authz/oidc`.

6. **Stateless login in signed cookies.** The login in progress (`adc_login`: state, nonce,
   PKCE verifier, returnTo; 10 min) and the login (`adc_session`: sub, iss, display name,
   whether the groups claim held the admin group; 12 h) are JSON in HMAC-SHA256-signed cookies,
   `HttpOnly`, `SameSite=Lax`, `Secure` when the callback URL is https. Options: server-side
   sessions (lost on restart anyway with one replica; more code). Consequence: Logout clears
   the cookie but cannot revoke a copy taken before (the contract suite allows this).
   If otherwise: replace `cookie.go` / the session struct. Cost: small.

7. **Session key.** `Config.SessionKey`; empty = a random key per process, so a console restart
   ends every login (console `replicas: 1`, `04` §9.1). A key from a Secret would need a chart
   value (C9) and a Credential-like secret; not added. If otherwise: one chart value and one
   line in `cmd/adc-console`. Cost: small.

8. **Session lifetime 12 h** (`SessionLifetime`), independent of the ID token's `exp`
   (Cloudflare / Google ID tokens last about an hour, which would log people out hourly).
   D-Q-05 (session lifetime rule) is withdrawn, so no doc value exists. If otherwise: one
   constant. Cost: none.

9. **Role resolved on every request.** The session stores the subject and the group result;
   `Authenticate` checks the admin subject list each time, so editing ConfigMap `adc-admins`
   takes effect without a new login. The list file is re-read when its mtime or size changes;
   an unreadable or missing file is an empty list. The group rule is evaluated at login (it
   needs the ID token). If otherwise: resolve at login only. Cost: none.

10. **returnTo is restricted to a local path** ("/..." but not "//..."); anything else becomes
    "/" (no open redirect via the login). If otherwise: one function. Cost: none.

11. **Display name** = the `name` claim, else `email` (Cloudflare sends `email`, SP-40). UI only.

12. **Libraries:** `github.com/coreos/go-oidc/v3` (discovery, JWKS, ID token verification) and
    `golang.org/x/oauth2` (code exchange, PKCE S256), added to `go.mod`. PKCE is sent although
    the prescribed flow details are withdrawn: both MVP IdPs accept it and it costs nothing.

13. **An IdP unreachable at start-up** makes `oidc.New` fail with `*errs.UnavailableError{idp}`
    (`04` §3.3: not ready). A token endpoint that cannot be reached during a login is
    `*errs.UnavailableError{idp}`; an error answer from it, or a bad ID token, is
    `*errs.UnauthenticatedError`.
