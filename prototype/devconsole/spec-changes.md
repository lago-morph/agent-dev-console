# Prototype decisions to carry into the spec

Decisions made while reviewing the prototype. They are applied to the prototype only; the
spec (`docs/`) is updated from this list in one batch later.

## Permissions

1. **Admin relate is a property of a relationship, not of an object.** It sits on each reference a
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
5. **Connections are unchanged** (multiple origins, method checkboxes, credential bindings).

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

## How the prototype stores these (for the data-model update)

- Object `permissions` has only `adminEdit` and `adminConnect`.
- Worker: each `systemPrompt` item and each entry of `modelRefs`, `connectionRefs`,
  `gitRepositoryRefs`, `endpointRefs` is `{ …, adminRelate?: true }`.
- Model and Endpoint: `credentialAdminRelate?: true` beside `credentialRef` / `secretRef`.
- Connection: `credentialBinding.adminRelate?: true`. When set, a user also cannot change that
  rule's origin, name, path, match or methods (they decide where the credential is sent).
- GitRepository: `{ url, auth?: { credentialRef | secretRef, scheme: basic|bearer|header,
  username?, headerName?, format?, adminRelate? } }`; no `egress` and no `cloneInstructions`.
  When `auth.adminRelate` is set, a user cannot change the URL either.
- Values-file stand-in: `GIT_CLONE_ROOT` (`/workspace/repos`).
- Delete refusal: `409 { code: "inUse", contains: [...], referrers: [...] }`.
