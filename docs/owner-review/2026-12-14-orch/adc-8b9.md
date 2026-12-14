# C2 Object Store and GitOps writer (adc-8b9): provisional decisions, 2026-12-14

The owner was away and asked for decisions without waiting. Each item gives the question,
the options, the choice, why, and what changes (and the rework cost) if the owner picks
another option. Order of authority: `docs/00-inputs.md` > `04` > `05` > `07`.

## GitOps writer (bead adc-8b9.1, `pkg/objectstore/gitops`)

1. **go-git or the git command.** `04` §2 names `go-git/v5`, with the git CLI as a fallback.
   go-git v5 merges only by fast-forward; A-31 needs git's line-based three-way merge
   (`07` IT-OS-25 and IT-GIT-10: changes to different lines of one file are merged).
   Options: (a) the git command for everything; (b) go-git plus a hand-written three-way
   merge; (c) go-git for reads, the git command for merges.
   Choice: (a), with plumbing commands on a bare clone (`read-tree`, `update-index`,
   `commit-tree`, `merge-tree --write-tree`), so no working tree is checked out.
   Why: one implementation, git's own merge semantics, smallest code.
   Consequence: the adc-console image needs git >= 2.38 (bead adc-b1y.1 in C5).
   If otherwise: rewrite `pkg/objectstore/gitops` (about 500 lines); the store above it is
   unchanged. Cost: medium.

2. **Credential to the git server.** The token is sent as an HTTP Basic `Authorization`
   header through git's environment configuration (`GIT_CONFIG_KEY_0=http.extraHeader`), with
   a caller-supplied user name; never in a URL, file or argument list. The host's and the
   user's git configuration are ignored (no credential helpers). Cost to change: small.

3. **Temporary branch.** The change commit is put on a local branch
   `refs/heads/adc/change/<commit>` that is never pushed and is deleted after the merge (also
   after a conflict). `04` §4.2.4 leaves this open. Cost to change: trivial.

4. **"Push rejected because the remote moved."** Detected by fetching after a failed push:
   if the branch head is no longer the merge target, fetch and merge again; otherwise
   `*errs.UnavailableError{git}`. This also covers a server that loses its ref-lock race
   (git reports that as a failed ref update, not as non-fast-forward). There is no retry
   limit (`04` §6.2 withdrew the 3× budget); the request deadline ends the loop.
   Cost to change: small.

5. **Paths of a commit.** "Under the repo layout" (`04` §4.2.4) is checked as: a clean,
   relative path below `gitops.path/`. Field code `PathOutsideLayout` (not named in the docs).
   The kind directories are the ObjectCodec's (`Path`), so the writer does not repeat them.
   Cost to change: trivial.

6. **Commit messages the docs do not spell out.**
   - Kind in the subject is lower case (`update worker/review`, as in `05` §8.3's example).
   - A message without a kind gives the start-up subjects `init console repository by
     console` (`05` §8.2; the docs write `by <subject>`, but no user exists at start-up, so
     the actor is `console` as for `regenerate`) and `regenerate generated manifests by
     console`.
   - Trailers are written when `Action` is set, and a trailer with an empty value is left
     out (the init commit has none; start-up commits have no trace id).
   - The merge commit (author = committer = `gitops.commitAuthor`) has the message
     `merge <change commit> into <gitops.branch>`; it carries no trailers, so history readers
     take the actor from the change commit (R0 adc-mee 20e).
   Cost to change: trivial.

7. **Cancelled context.** A cancelled request context is reported like a deadline,
   `*errs.TimeoutError` (`errs` names no type for cancellation). Cost to change: trivial.
