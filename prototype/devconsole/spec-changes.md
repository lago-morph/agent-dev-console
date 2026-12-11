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
   cloned into inside the agent's sandbox; each repository goes in a subdirectory of it.
10. **The console name of a GitRepository is independent of the remote repository's name**, so
    two GitRepositories can point at remotes with the same repository name.

## Form inputs

11. **DNS-label fields** (lowercase letters, digits, `-`) show that rule next to the field, turn
    off auto-capitalisation and autocorrect, convert uppercase to lowercase as typed and drop
    other characters.
12. **Disabled checkboxes gray out their label text** as well as the box.

## Open (being discussed)

- GitRepository push control (whether and how fetch-only is offered).
- GitRepository credential schemes (Bearer, Basic with a host-specific username, other headers).
- Which name the clone subdirectory uses.
