# adc-eye.1 — Pull-request path filter on a Worker's GitRepository (demo 2026-12-18)

Owner request 2026-12-16, revised the same day: a "filter to" path next to each GitRepository on
a Worker; a webhook starts the Worker only for a newly opened pull request that changes a file
under that path. GitHub (test environment) and Bitbucket Cloud (demo). Deliberately narrow; the
general input filter stays adc-dqr.11. The Bitbucket Cloud parts are **not tested against a live
Bitbucket endpoint** (owner 2026-12-16: live tests on GitHub only).

Facts used (checked 2026-12-16):
- GitHub `pull_request` event: `action` `"opened"`, `number`, `repository` (octokit webhook
  schema `pull_request/opened`); header `X-GitHub-Event`; signature `X-Hub-Signature-256:
  sha256=<hex HMAC-SHA256(secret, body)>` (docs.github.com "Validating webhook deliveries").
  Changed files: `GET /repos/{owner}/{repo}/pulls/{n}/files`, `per_page` max 100, at most 3000
  files, fields `filename`, `previous_filename` (docs.github.com REST "List pull requests files").
- Bitbucket Cloud: event key `pullrequest:created` in `X-Event-Key`, payload `pullrequest`,
  `repository` (`full_name`, `links.html.href`) (support.atlassian.com "Event payloads");
  signature `X-Hub-Signature: sha256=<hex HMAC>` with the webhook secret ("Manage webhooks");
  changed files: `GET /2.0/repositories/{workspace}/{slug}/pullrequests/{id}/diffstat` (302 to the
  repository diffstat), `values[].new.path` / `old.path`, paginated with `next`
  (api.bitbucket.org/swagger.json); repository access tokens are sent as `Authorization: Bearer`
  to the API and as `x-token-auth:<token>` to git ("Using access tokens").

1. ACCEPTED: Events. Only a newly opened pull request passes (GitHub `pull_request` with
   `action: opened`; Bitbucket Cloud `pullrequest:created`). Pushes, other PR actions
   (`synchronize`, `reopened`, `pullrequest:updated`), pings and non-git deliveries are
   acknowledged `202 {"forwarded":false,"reason":…}` without starting the agent. Other choice:
   add actions to `parsePullRequest` (pkg/inbound/prfilter.go); minutes.
2. ACCEPTED: Storage. `filterTo` is a field of the Worker's `gitRepositoryRefs[]` entry (Go:
   `WorkerRef.FilterTo`, validated to occur only on gitRepositoryRefs; OpenAPI: its own schema
   `WorkerGitRepositoryRef`). Path syntax: `/`-separated segments, no leading/trailing `/`, no
   empty, `.` or `..` segment, ≤ 1024 characters; the UI trims slashes. Match is segment-wise
   (`src` matches `src/a.go`, not `srcx`). It is part of the relation, so the entry's Admin relate
   locks it for users.
3. ACCEPTED: Semantics. When any GitRepository of a Worker has `filterTo`, every webhook route of
   that Worker carries all of the Worker's GitRepositories as filters; a PR of a listed repository
   without `filterTo` passes for any file; a PR of a repository not on the Worker does not pass.
   Non-webhook Endpoints (open, bearer-token) are never filtered.
4. ACCEPTED: Where. Evaluated in the Inbound Auth Proxy after signature verification and route
   lookup, from `routes[].filters` of the routing table (Secret names only, docs/06 §6.5 note
   added). This extends the F0 contract files `pkg/inbound/routetable.go` and
   `pkg/inbound/webhook/verifier.go` (post-0.1, owner-requested).
5. ACCEPTED: API server. No new field on GitRepository: the API base is derived from the git
   remote host — `github.com` → `https://api.github.com`, other hosts → GitHub Enterprise
   `https://<host>/api/v3`, `bitbucket.org` → `https://api.bitbucket.org/2.0`; owner/repo are the
   two path segments of the URL. The repository credential is used: scheme `bearer` → Bearer;
   `basic` with username `x-token-auth` (Bitbucket access token) or `x-access-token` (GitHub) →
   Bearer; other `basic` → Basic; `header` → as configured. Other choice: a `spec.apiUrl` on
   GitRepository (small: one field, generator, UI).
6. ACCEPTED: The agent itself does not get egress to the provider API from this change (the
   GitRepository egress stays derived from the git URL). For the demo the agent can reach the
   Bitbucket API (e.g. to comment on the PR) through an ordinary Connection with origin
   `https://api.bitbucket.org` and the same credential (scheme bearer). Making the
   GitRepository grant API egress is a later change (moderate: egress generator + prompt).
7. ACCEPTED: Failure. If the changed files cannot be listed (credential missing, API error,
   timeout 10 s per call) the proxy answers `502` (problem `filterLookup`) and does not start the
   agent; the provider shows the failed delivery. No fail-open.
8. ACCEPTED: Bitbucket Cloud signature `X-Hub-Signature: sha256=…` is accepted on every webhook
   Endpoint (needed for any Bitbucket webhook); a `sha1=` value (GitHub's legacy header) is
   ignored. `X-Hub-Signature` is stripped before forwarding and cannot be listed in
   `includeHeaders`.
9. ACCEPTED: Bitbucket Data Center is not supported (owner 2026-12-16: Cloud only). GitHub PRs
   with more than 3000 changed files may be missed (API limit).
10. ANSWERED (owner 2026-12-16, `docs/00` §34 item 6: "was the design and is OK"; kept, no host
    allow-list). Was OWNER: Security posture. The proxy used to authenticate only (no body
    parsing, no outbound calls except the upstream). On a filtered route it now parses the verified webhook body and
    makes outbound HTTPS GETs to the provider API with the GitRepository credential, to a host
    derived from the GitRepository URL (https only). A user able to create a GitRepository and
    a Worker on a webhook Endpoint can thus make the proxy send that repository's credential to
    that repository's host (as the agent's egress already does); the response is never returned
    to the caller (only forwarded / not forwarded). Choices: keep (cheapest), or restrict the
    API hosts to a Helm allow-list (small).

## Needs owner

- None for the code. For the demo: a Bitbucket Cloud repository access token with
  Repositories: Read and Pull requests: Read (Write too if the agent should comment), stored as
  a console Credential; see the demo note on bead adc-eye.1.
