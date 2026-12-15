# Acceptance: what the owner provides and does

One list for acceptance time (epic ACC, adc-cqp; exit criteria `docs/10` §7). Written by the R3
review (adc-u1y, 2026-12-15) from the R1/R2 notes on adc-cqp. Nothing here is needed before ACC
starts; everything else in the acceptance run is done by agents.

Put every token in its own file under `~/.secrets/agent-dev-console-mvp/` on the host, value
only, no newline needed, `chmod 600`. Agents read the files by path (piped, never printed) and
store them as console Credentials. Tokens can expire after 30 days; acceptance needs them for
one run only.

## 1. Tokens (before the acceptance run)

GitHub fine-grained tokens: Settings → Developer settings → Fine-grained tokens → Generate.
Resource owner `lago-morph`, "Only select repositories", the repositories named below. Metadata
read-only is added by GitHub. If the organisation requires approval for fine-grained tokens,
approve each one under the organisation's Settings → Personal access tokens → Pending requests.

| # | File | Kind and scopes | Repositories | Used for |
|---|---|---|---|---|
| T1 | `github-ro-token` | fine-grained; Repository permissions: **Contents: Read-only** | `adc-gitops-mvp`, `agent-dev-console` | the read-only half of AC-GITREPO-15 (a push with it is refused by GitHub; S2 decision 9) and the first Connection "Git provider, read-only" (`00` §9) |
| T2 | `github-issues-token` | fine-grained; **Issues: Read-only** | `agent-dev-console` | first Connection "Issues, read-only" (GitHub Issues, `00` §9) |
| T3 | `github-actions-token` | fine-grained; **Actions: Read and write** (read plus trigger; `00` §9: the distinction is not enforced) | `agent-dev-console` | first Connection "CI/CD" (GitHub Actions, `00` §9) |
| T4 | `ghcr-read-token` | **classic** token (GHCR takes no fine-grained token); only scope **`read:packages`** | all packages the account can read | first Connection "Container registry, read-only" (GHCR, `00` §9) |

Other repositories for T1-T3 are fine; tell the ACC agent which ones. Without T1 the read-only
half of AC-GITREPO-15 is listed as open for you to waive; without T2-T4 that Connection is not
created.

Not needed from you (checked 2026-12-15):

* The real GitHub webhook delivery (AC-ENDPOINT-37, `docs/10` §7 item 6): the host's `gh`
  login can create and delete repository hooks on `lago-morph/adc-gitops-mvp` (a probe hook was
  created and deleted), so ACC creates the hook, records one delivery and deletes it.
* The GitOps token (`~/.secrets/agent-dev-console-mvp/github-token`) is valid until 2027-01-13.
* The Anthropic key (`~/.secrets/claude-api-key`) is the one S2 used.
* The cluster rebuild (§7 item 1) is part of the ACC epic. It uses one more Let's Encrypt
  certificate for `*.mvp.int.shareplay.com` (5 per week) and creates a new Cloudflare OAuth
  client; ACC writes the new client id into `values-mvp.yaml`. Your admin subject stays.

## 2. Manual checks (one session, about 15 minutes, after the automated run)

The ACC agent tells you when the install is back on `values-mvp.yaml` and has prepared a demo
Worker with a Model and an Endpoint. In a browser at `https://adc.shareplay.com`:

1. **Sign in with Cloudflare** as yourself; you are admin (AC-AUTH-01, `docs/10` §7 item 6).
2. **Form rules** (AC-UI-07): open New Model and New Endpoint; URL fields show a fixed `https://`
   label; typing `AT_Ep Hook` into an Endpoint name leaves `atephook` and the name rule is
   shown; required fields are marked `*` with "* required" on the form.
3. **Dark mode** (AC-UI-08): the switch is at the top of every screen, also the sign-in screen;
   the console starts in your browser's preference; after switching, a reload keeps the choice.
4. **Endpoint URLs and Model URL note** (AC-WORKER-22): the demo Worker shows each Endpoint's URL
   and each Model's API URL and path with the note that these APIs are permitted.
5. **Non-admin view** (no second account needed): the agent takes you off the admin list for a
   moment (`helm upgrade`); sign in again: the "Admin edit" / "Admin connect" checkboxes next to
   Save are greyed out and controls you may not use are disabled (AC-PERM-26). The agent then
   restores the admin list.

Evidence: a screenshot per item, or a short "seen" per item to the ACC agent, which records it in
the acceptance report. Anything that looks wrong: say so; it becomes a fix bead.

## 3. At the end

Read the acceptance report on adc-cqp: every exit criterion of `docs/10` §7 passes or is listed
for your waiver (open parts the slices left out are named there). Accepting the report closes the
MVP. Revoke T1-T4 afterwards unless the Connections stay in use.
