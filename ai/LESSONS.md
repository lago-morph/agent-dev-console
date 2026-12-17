# Lessons register

The one place where lessons from retrospectives (`retrospective/*.md`, Part 3) are recorded,
classified and tracked to the remedy that enforces them. The self-retrospective skill
(`.claude/skills/self-retrospective/`, 2026-06-10 amendment) classifies its remedies by §3 here,
and adds or updates entries in §4 and §5 when a remedy is adopted.

## 1. Why this file exists

Rules written only as prose did not stop failures from coming back: in this repo "never search
the whole filesystem" (L-012) and "look in the repo before designing around an external
service" (L-011) were proposed on 2026-12-12 and both recurred on 2026-12-15. A lesson earns
its keep only when something enforces it. This register shows, per lesson, what enforces it today
and how often it has recurred.

## 2. How to use it

- **Before starting work**, skim §4 for lessons about the area you are in.
- **When a lesson recurs**, increase its *Recurred* count and add the date, then move its
  remedy one step up the §3.1 ladder (observation → rule → check), or raise an S-item.
- **When a retrospective proposes a remedy**, add it here with the next free L- or S-ID, its
  class and the status `proposed`. The owner decides adoption; an adopted rule goes into
  `AGENTS.md` (status `in AGENTS.md`), an adopted check into the Makefile, a hook or a script
  (status `enforced by <what>`).
- IDs are never reused or renumbered. A retired lesson keeps its row with status `retired`.

## 3. Remedy classes

### 3.1 Order of preference

1. **(a) Mechanical check**: a lint, test, hook or fail-closed gate. Give the concrete check
   design (what runs, where, what fails). Preferred: it works without anyone remembering it.
2. **(b) One-line `AGENTS.md` rule**: a judgment rule no check can make. `AGENTS.md` has a
   budget of about 150 lines, so each new line must replace or beat an existing one.
3. **(c) Structural change**: a change to the environment, workflow or tooling that only the
   owner can make (an S-item in §5).
4. **(d) Observation**: worth knowing, no action. Stays in its retrospective; not listed here
   unless it recurs.

### 3.2 Skill admission rule

A skill is proposed for adoption only when all hold: the same multi-step procedure was done in
at least two sessions (or twice in one, with a recorded cost); it cannot be a one-line rule or a
script; and it names the repo files it reads and writes. Otherwise record the lesson here.

## 4. Lessons (classes a and b)

Source: retrospective file and remedy number. Status as of 2026-12-17 (updated by 2026-12-17-262): nothing below has been
adopted yet unless the status says so.

| ID | Lesson | Class | Source | Status | Recurred |
|----|--------|-------|--------|--------|----------|
| L-001 | Every requirement traces to an owner input; flag, don't build, derived ones | a | 2026-12-11-5 R1 | partly in `AGENTS.md` (scope discipline) | 1 (2026-12-14: FR-106 per-agent gateway keys built, then removed by owner A6) |
| L-002 | Never infer acceptance from silence | b | 2026-12-11-5 R2 | proposed | |
| L-003 | Ask the owner only blockers, always with full context | b | 2026-12-11-5 R3 | proposed (also owner memory) | 2 (2026-12-14: 22 review chunks, id-only items, dev-env questions A-72/A-74; 2026-12-16: package-layout question asked because a hand-over bead said so, 2026-12-17-262 R3) |
| L-004 | Uncertain runtime behaviour becomes a spike, not a guess | b | 2026-12-11-5 R4 | in `AGENTS.md` (spike-dependent work) | |
| L-005 | Authorization design is out of bounds unless asked | b | 2026-12-11-5 R5 | proposed | |
| L-006 | Staged code runs the framework's own checks from the first file | a | 2026-12-11-9 R1 | proposed | |
| L-007 | Inventory the owner's existing cloud setup before choosing infrastructure | b | 2026-12-11-9 R2 | proposed | 2026-12-16: Cloudflare Access specified instead of the repo's existing OAuth sign-in pattern (2026-12-16-247 R3) |
| L-008 | A step blocked on owner approval goes last in the turn | b | 2026-12-11-9 R3 | proposed | |
| L-009 | Batch and pace Cloudflare API calls; error 971 means wait | b | 2026-12-11-9 R5 | partly enforced (`cf()` retries 971 in `platform/tunnel/settings.sh`) | |
| L-010 | Ask before adding restrictions the owner did not ask for | b | 2026-12-12-11 R1 | proposed | 1 (2026-12-14: gateway deny-all layer proposed on top of FR-106) |
| L-011 | Look in the repo (and ask what the owner means) before designing around an external service or framework | b | 2026-12-12-14 R2 | proposed | 1 (2026-12-15: prototype framework and tunnel designs read, both rejected) |
| L-012 | Never search the whole filesystem (`find /`) | b | 2026-12-12-14 R3 | proposed | 1 (2026-12-15: `find /` for playwright, >2 min, abandoned) |
| L-013 | Get facts from APIs and credentials you hold before asking the owner | b | 2026-12-12-14 R4 | proposed | |
| L-014 | A "partial" claim names exactly what is missing | b | 2026-12-12-14 R5 | proposed | |
| L-015 | A `next-id` script for the docs' ID schemes (FR, UI, inputs §) | a | 2026-12-12-14 R1 | proposed | 1 (2026-12-15: PRs #200/#202 both took inputs §28, FR-241, UI-55) |
| L-016 | Generate-then-upload steps are joined with `&&` | a | 2026-12-12-14 R6 | proposed | |
| L-017 | A PR helper that cannot fail silently | a | 2026-12-14-33 R1 | proposed | 1 (2026-12-14/15: #54, #94 merged before the gate ran; red #176 merged; #116 merged by the wrong agent) |
| L-018 | Shared fixtures are read from a baseline, never cleared | b | 2026-12-14-33 R2 | proposed | |
| L-019 | Retry loops break only on the command's exit status | b | 2026-12-14-33 R3 | proposed | |
| L-020 | Helper scripts take absolute paths | b | 2026-12-14-33 R4 | proposed | |
| L-021 | Partition shared lines before parallel fan-out | b | 2026-12-14-33 R5 | proposed | |
| L-022 | A smoke check may not pass on a failed probe | a | 2026-12-14-50 R1 | proposed | |
| L-023 | Scripts that hold a secret in a variable refuse `set -x` | a | 2026-12-14-50 R2 | enforced in `platform/idp/idp-lib.sh`, `platform/argocd/argocd-lib.sh`, `util/debuglog/deploy.sh` | |
| L-024 | List every bead that needs the owner before the owner leaves | b | 2026-12-14-50 R3 | proposed | |
| L-025 | Say which machine a step runs on | b | 2026-12-14-50 R4 | proposed | |
| L-026 | An owner quote is restated word for word | b | 2026-12-14-50 R5 | proposed | |
| L-027 | The hand-over note is a P0 bead | b | 2026-12-14-50 R6 | owner-endorsed 2026-12-15 (orchestrator memory `handover-bead`) | |
| L-028 | A visibly truncated request gets one question before public names are chosen | b | 2026-12-15-198 R1 | proposed | |
| L-029 | A debug or test facility starts at the smallest shape, stated in one sentence | b | 2026-12-15-198 R2 | proposed | |
| L-030 | Sign in with Cloudflare requests `openid` plus the client's registered scopes; `openid` alone fails at consent | b | 2026-12-15-198 R3 | proposed | |
| L-031 | Headless screenshots on this host: run the Chromium under `~/.cache/ms-playwright` directly; Playwright is not importable outside a project | b | 2026-12-15-198 R4 | proposed | |
| L-032 | A bulk find-and-replace over merged files is limited to the files the branch itself changed | b | 2026-12-15 merge of #200/#201 | proposed | |
| L-033 | Cluster steps run through one wrapper that takes the lock and refuses a worktree behind `origin/main` | a | 2026-12-16-203 R2 | proposed | |
| L-034 | Verify a tool's claimed limitation before building a workaround around it | b | 2026-12-16-203 R4 | proposed | 2026-12-16: "no browser installed" claimed; Chromium was in ~/.cache/ms-playwright (2026-12-16-247 R4) |
| L-035 | Lint test and platform scripts for `\| grep -q` / `\| head` under `pipefail` | a | 2026-12-16-203 R7 | proposed | |
| L-036 | Container tool runs are CPU-capped (`DOCKER_CPUS`) | a | 2026-12-16-203 R8 | enforced by the Makefile (PR #102) | |
| L-037 | Subagents work in their own new worktree, never the launch directory | b | 2026-12-16-203 R9 | proposed (orchestrator brief) | |
| L-038 | Research means research: findings, questions, proposed beads; no implementation | b | 2026-12-16-247 R1 | proposed (owner memory) | |
| L-039 | Estimate in size (lines, PRs, subagents), never in wall-clock time or sessions | b | 2026-12-16-247 R2 | proposed (owner memory) | |
| L-040 | A "Cloudflare login" reuses the console-style OAuth sign-in; never Cloudflare Access | b | 2026-12-16-247 R3 | proposed (owner memory) | |
| L-041 | UI PRs carry screenshots from a vischeck script (real app, stubbed fetch, 390/1280) | a | 2026-12-16-247 R5 | proposed | |
| L-042 | Owner-approved disruptive actions are executed by the session the owner told | b | 2026-12-16-247 R6 | proposed | |
| L-043 | Strip labels a new bead inherits from its epic; only epics are releases | a | 2026-12-16-247 R7 | partly enforced (roadmap.sh epics only, PR #224) | |
| L-044 | Owner-facing text gives every bead id a short description | b | 2026-12-16-247 R8 | proposed (owner memory) | |
| L-045 | Insider misuse by authorised users is documented for admins, not blocked by features | b | 2026-12-16-247 R9 | proposed (owner memory) | |
| L-046 | Check host disk with `df -h /mnt/c` (WSL's `df /` shows the virtual disk's maximum); warn below 20 GB at session start | a | 2026-12-17-262 R1 | proposed (owner memory `resource-limits`) | |
| L-047 | Remove a subagent's worktree when its PR merges (`chmod -R u+w` the read-only Go cache first); a `util/worktree-gc` script | a | 2026-12-17-262 R2 | proposed | |
| L-048 | Answer an owner question with the cheapest check that answers it; no proposals or fixes unless asked | b | 2026-12-17-262 R4 | proposed (owner memory `questions-are-questions`) | |
| L-049 | Logs, beads and PRs name who decided; the orchestrator's brief choices are labelled as its own, never the owner's | b | 2026-12-17-262 R5 | proposed | |
| L-050 | The roadmap lists only roadmap items; work beads go under the item they implement | a | 2026-12-17-262 R6 | proposed (bead adc-dqr.31) | |

Not listed: the remedies that apply only to the prototype under `prototype/` and its framework
(2026-12-11-9 R4; 2026-12-12-11 R2-R7). Add them here if that prototype is worked on again.

## 5. Structural items (class c, for the owner)

| ID | Item | Source | Status |
|----|------|--------|--------|
| S-001 | Brief writer agents with an explicit no-additions clause and a closed input set | 2026-12-11-5 R6 | proposed |
| S-002 | One spike register, one numbering scheme | 2026-12-11-5 R7 | proposed |
| S-003 | Concurrent doc agents run in worktrees, or WIP commits are accepted | 2026-12-11-5 R8 | proposed |
| S-004 | Beads dependencies only for true blockers | 2026-12-11-9 R6 | proposed |
| S-005 | Agents running e2e concurrently get separate local state | 2026-12-11-9 R7 | proposed |
| S-006 | Stop-hook commits only paths no running agent owns | 2026-12-11-9 R8 | proposed |
| S-007 | Placeholders for unplanned work are deferred blockers | 2026-12-12-14 R7 | proposed |
| S-008 | `kind create` should not change the current context on this host | 2026-12-14-33 R6 | proposed |
| S-009 | A "lesser environment" flag for smoke runs | 2026-12-14-33 R7 | proposed |
| S-010 | external-dns owner ids per cluster instance, not per role | 2026-12-14-50 R7 | proposed |
| S-011 | A credential that can push workflow files, or CI set up by the owner first | 2026-12-14-50 R8 | proposed |
| S-012 | Closing a bead on a run in a lesser environment needs its own state | 2026-12-14-50 R9 | proposed |
| S-013 | Slice smokes run against a separate console release or a test issuer, never by switching the live install's login | 2026-12-16-203 R3 | proposed |
| S-014 | CI gate pulls tool images from Docker Hub anonymously; mirror to GHCR or add a read-only token | 2026-12-16-247 R10 | proposed (todo bead adc-2w4.2) |
| S-015 | WSL virtual disk: enable sparse mode (`wsl --manage <distro> --set-sparse true`) or compact `ext4.vhdx`, so space freed in Linux returns to Windows | 2026-12-17-262 R7 | proposed |
