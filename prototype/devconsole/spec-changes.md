# Prototype decisions to carry into the spec

Decisions made while reviewing the prototype. They are applied to the prototype only; the
spec (`docs/`) is updated from this list in one batch later.

## Permissions

1. **Admin relate is a property of a relationship, not of an object.** On a credential relationship
   it locks only which credential is used and how it is sent; a user may still change where it
   is sent (a GitRepository's remote URL, a Connection's origins and rules). It sits on each reference a
   containing object holds, and when set a user cannot change or remove that reference.
   Objects keep only Admin edit and Admin connect. Relationships that carry it:
   - each Worker prompt chain entry (Prompt references and inline prompt text),
     Model, Connection, GitRepository and Endpoint reference;
   - each Credential reference used by a Model, Connection, Endpoint or GitRepository.
   Affects FR-010, FR-011, FR-017, FR-018, FR-111 and the use cases that describe a Worker-level
   Admin relate.
2. **Admin connect** on an object still means a user cannot add that object to a container.
3. **No object can be deleted while it has relationships** — neither one it holds nor one that
   points at it — by a user or an admin. The relationships must be removed first; a user who
   cannot remove one (Admin relate) cannot delete the object.

## Egress and URLs

4. **All egress is HTTPS.** HTTP is not supported for now. Every URL field shows a fixed
   `https://` label and the field takes only the rest of the URL. Applies to Connection origins,
   GitRepository remote URL, Model base URL and Endpoint external config URL.
5. **Connections** keep multiple named origins (round 2 changes the rules and the credential):
   - **Rules are optional.** An origin with no rules allows every method on every path (the form
     says so). Once an origin has a rule it is default deny: only requests matching a rule pass.
     Deleting the last rule returns the origin to default allow.
   - **A rule is a path prefix plus methods**; it allows the prefix and anything after it. There
     is no Exact match.
   - **Rules have no user-visible name**: each has an internal ID that is never displayed.
     Origin names stay.
   - **One credential per Connection**, sent on every request to every origin of the Connection.
     Rules cannot have their own credentials.

## GitRepository

6. **One remote per GitRepository.** The remote URL is the only origin; there is no separate
   origins list and no user-named egress origin or rule. A GitRepository is a kind of Connection,
   not an object that contains one.
7. **Methods are fixed, not shown.** Git's smart HTTP protocol uses only GET and POST
   (`GET …/info/refs?service=…`, `POST …/git-upload-pack`, `POST …/git-receive-pack`).
8. **The remote URL must not be required to end in `.git`.**
9. **No clone directory field.** A values-file setting gives the directory GitRepositories are
   cloned into inside the agent's sandbox; each repository is cloned into a subdirectory named
   after the GitRepository's console name.
10. **The console name of a GitRepository is independent of the remote repository's name**, so
    two GitRepositories can point at remotes with the same repository name.
11. **No read-only mode by path.** The egress allows GET and POST under the remote URL's path;
    whether the agent can push is controlled by the credential's scopes, not by egress paths.
12. **Credential scheme.** The GitRepository credential has a scheme dropdown:
    - Bearer — `Authorization: Bearer <token>`;
    - Basic — plus a Username field; sends `Authorization: Basic base64(username:token)`;
    - Custom header — header name and format (e.g. `PRIVATE-TOKEN` / `{{value}}`).
    The dropdown carries a hint: GitHub → Basic, username `x-access-token`; GitLab → Basic,
    username `oauth2` (or Custom header `PRIVATE-TOKEN`); Bitbucket Cloud → Basic, username
    `x-token-auth`. No per-host auto-fill.
    *Open for the spec:* whether agentgateway can build a Basic header (base64 of
    `username:token`) from a stored token.

## Form inputs

13. **DNS-label fields** (lowercase letters, digits, `-`) show that rule next to the field, turn
    off auto-capitalisation and autocorrect, convert uppercase to lowercase as typed and drop
    other characters.
14. **Disabled checkboxes gray out their label text** as well as the box.
15. **Required fields** are marked `*` with a "* required" note on the form.

## Worker, Prompt, Endpoint, Model

16. **Prompt has no format field** (markdown/plain was never requested).
17. **Prompt chain entries with Admin relate can be reordered** with the others by a user; they
    still cannot be edited or removed.
18. **Endpoint preamble** has helper text: text placed before the webhook payload in the message
    the agent receives.
19. **Anthropic `maxTokens` has no default**: left blank, the provider decides.
20. **Dark mode**: a "Dark mode" switch at the top of every screen (also before sign-in); the
    choice is remembered per browser and starts from the system preference.

## How the prototype stores these (for the data-model update)

- Object `permissions` has only `adminEdit` and `adminConnect`.
- Prompt: `{ text }`, no `format`.
- Worker: each `systemPrompt` item and each entry of `modelRefs`, `connectionRefs`,
  `gitRepositoryRefs`, `endpointRefs` is `{ …, adminRelate?: true }`.
- Model and Endpoint: `credentialAdminRelate?: true` beside `credentialRef` / `secretRef`.
- Connection: `{ egress: { origins: [{ name, origin, rules: [{ id, path, methods }] }] },
  credential?: { credentialRef | secretRef, in, name, format, adminRelate? } }`; rules may be empty.
- GitRepository: `{ url, auth?: { credentialRef | secretRef, scheme: basic|bearer|header,
  username?, headerName?, format?, adminRelate? } }`; no `egress` and no `cloneInstructions`.
  `auth.adminRelate` locks only `auth`; the URL stays editable.
- Values-file stand-in: `GIT_CLONE_ROOT` (`/workspace/repos`).
- Delete refusal: `409 { code: "inUse", contains: [...], referrers: [...] }`.
