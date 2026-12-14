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

## ObjectStore (bead adc-8b9.2, `pkg/objectstore/store`)

8. **Who turns a decoded `storage.Object` into a `core.Object`** (Flags, Associations with
   ids resolved to names). The docs say "the ObjectStore wraps it" but the per-kind field walk
   (AS-1 … AS-12) is object-model knowledge. Choice: the store takes it as an injected
   `View` function; its v1alpha1 implementation is bead adc-5fz.8 in C1. Upserts that
   `Build` returns must implement `storage.Object` as well, so the store can call
   `Codec.Encode` on them. If otherwise (the store does the walk itself): move the code into
   `pkg/objectstore/store`. Cost: small.

9. **Conflicts only in generated files.** Two concurrent saves that both regenerate the same
   generated file (e.g. the routing table) conflict textually there, although the console
   objects merge cleanly. Choice: when every conflicting path is below
   `<gitops.path>/generated/` and the mutation has a `Revalidate`, the conflict is resolved by
   the generated set `Revalidate` computes on the merged tree (which replaces those files
   anyway, R0 20a). Without `Revalidate`, or with any other conflicting path, it is the A-31
   conflict error. Why: `04` §6.2 makes generated manifests a function of the merged tree;
   failing the save for a file nobody edits would turn every pair of concurrent Endpoint
   saves into a conflict. If the owner wants such conflicts to fail: drop one condition in
   `Mutate`. Cost: trivial.

10. **Path of a cluster-scoped generated manifest.** `05` §8.1 gives
    `generated/<namespace>/<kind-lowercase>/<name>.yaml` and is silent for an object without
    a namespace. Choice: the directory `_cluster`. Cost to change: trivial (and the files are
    regenerated on start-up).

11. **Undecodable files in a listing.** `Entry` has no path field. Choice: an entry with
    `Object == nil`, `Error` the codec's error and `Meta` from git (`LastCommit` shows which
    commit broke it), listed after the objects of the kind, ordered by path. A `View` error
    is reported the same way. Cost to change: small.

12. **Created / updated by for out-of-band commits.** A commit without a `Console-Actor`
    trailer gives an empty `CreatedBy` / `UpdatedBy` (the git author is not used: `05` §8.3
    says authorship is recorded only in the trailer). Cost to change: trivial.

13. **Shallow clone (depth 50, `04` §3.4) vs FR-033 created-by.** For an object whose
    creation is older than the 50 commits fetched at start-up, `CreatedBy` / `CreatedAt` show
    the oldest commit in the clone instead. Implemented as `04` says. If the owner wants
    exact values: set `Depth` to 0 (full clone). Cost: trivial (one value).

14. **Periodic fetch.** `04` §3.4: refreshed by a periodic fetch (30 s) and after own commits.
    Choice: `Head` fetches when the last fetch is older than `gitops.fetchInterval` (lazy, no
    background goroutine); observable behaviour is the same for API reads. Snapshots of up to
    32 other commits (pages loaded at older commits) are cached; the head is always kept.
    Cost to change: small.

## Start-up (bead adc-8b9.3)

15. **Push-permission check without a commit.** A dry-run push of the current head to
    `gitops.branch` (the server authorises the receive-pack request; nothing changes). An
    empty repository skips it: the bootstrap commit is the first push and fails the same way.
    Cost to change: trivial.

16. **"Empty path" and the initial routing table.** The layout of `05` §8.2 is committed when
    `gitops.path` holds no file at all (files elsewhere in the repository do not count); a path
    with any file is left as it is. `04` §9.5 step 3 also puts an initial routing table into
    the init commit; generating it is C4/C7's, so it comes with the start-up `regenerate`
    commit right after (`Store.Regenerate`, which commits only a difference). Effect: an empty
    repository gets two commits on the first start instead of one. If the owner wants one
    commit: give `Start` the generated set. Cost: small.
