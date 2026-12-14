# Owner review

Questions and provisional decisions that agents logged while working without the owner, and the
queue in which the owner reviews them.

## Where the logs are

| File | Contents |
|---|---|
| `2026-12-12-decisions.md` | Cloud session 2026-12-12: decisions taken without the owner, open questions (F0 contract 1-20, C10 1-6, platform A-N), self-merged PRs #35-#48 |
| `2026-12-14-sp40.md` | Cloud session 2026-12-14: SP-40, the admin-role decision (`00` §23), PRs #49-#50, hand-over |
| `2026-12-14-orch/<bead-id>.md` | Orchestrated work from 2026-12-14: one file per bead, one numbered item per provisional decision (question, options, choice, why, what changes, rework cost) and a "Needs owner" section |

Open product-owner questions are also listed in `docs/09-open-questions.md` §A.

## How the review works

The queue is the beads epic **adc-f2v.3** "Owner review queue 2026-12-14". Each chunk is a
decision bead (labels `mvp`, `owner-review`) of at most about 10 minutes: 4-8 decisions, each with
its file and line or item id, the current provisional choice and the beads it affects.

1. `bd ready --label owner-review` lists the chunks that can be reviewed now.
2. The interviewer puts each item of one chunk to the owner and records the answers as a comment
   on the chunk bead.
3. The answers go into `docs/00-inputs.md` as a new section through a docs PR (answered `09` §A ids
   are marked there too). Then the chunk is closed.
4. Closing a chunk makes its "Apply Review N answers" task ready: it compares the answers with the
   provisional choices and creates or updates beads in the owning epics.

Reviews 20 and 21 become ready when the bead that writes their log is closed. Review 22 is a
recurring sweep of `2026-12-14-orch/` for logs no other chunk covers. adc-f2v.1 (owner answers to
the two cloud-session files) waits on Reviews 1-19.

## Chunks

| Review | Chunk bead | Topic | Apply bead |
|---|---|---|---|
| 1 | adc-f2v.3.1 | F0 contract questions 1-8 (interfaces, OpenAPI) | adc-f2v.3.2 |
| 2 | adc-f2v.3.3 | F0 contract questions 9-16 (API details, telemetry, canary) | adc-f2v.3.4 |
| 3 | adc-f2v.3.5 | Contract-suite questions 17-20 (PushSecret, Authenticator, admin claim) | adc-f2v.3.6 |
| 4 | adc-f2v.3.7 | Admin role details A-70 (ConfigMap whitelist) | adc-f2v.3.8 |
| 5 | adc-f2v.3.9 | Platform decisions A-G (C11) | adc-f2v.3.10 |
| 6 | adc-f2v.3.11 | Platform decisions H-N (DNS, certificates) | adc-f2v.3.12 |
| 7 | adc-f2v.3.13 | Host operations (root token, namespaces, retention, tokens) | adc-f2v.3.14 |
| 8 | adc-f2v.3.15 | MVP cluster names and identities (adc-njl.1) | adc-f2v.3.16 |
| 9 | adc-f2v.3.17 | C10 test-environment questions 1-6 | adc-f2v.3.18 |
| 10 | adc-f2v.3.19 | stub-llm git directive and agents' git clone root | adc-f2v.3.20 |
| 11 | adc-f2v.3.21 | MVP test cut list (adc-nrh, provisional) | adc-f2v.3.22 |
| 12 | adc-f2v.3.23 | Inbound questions A-49..A-53 (proxy JWT, webhook policy) | adc-f2v.3.24 |
| 13 | adc-f2v.3.25 | Inbound questions Q-60..Q-64 (dedupe, keep-alive, headers, admission, DNS) | adc-f2v.3.26 |
| 14 | adc-f2v.3.27 | Egress questions A-54..A-58 (fail-open, bypass, query, skills, attribution) | adc-f2v.3.28 |
| 15 | adc-f2v.3.29 | Secrets questions A-59..A-62 (value changes, Vault) | adc-f2v.3.30 |
| 16 | adc-f2v.3.31 | Runtime telemetry and lifecycle A-63..A-67 | adc-f2v.3.32 |
| 17 | adc-f2v.3.33 | Model fields A-68, A-69, A-71 | adc-f2v.3.34 |
| 18 | adc-f2v.3.35 | Session decisions on the docs baseline and planning | adc-f2v.3.36 |
| 19 | adc-f2v.3.37 | Self-merged PRs #35-#50 | adc-f2v.3.38 |
| 20 | adc-f2v.3.39 | R0 contract-review provisional decisions (adc-mee log) | adc-f2v.3.40 |
| 21 | adc-f2v.3.41 | G1 replan provisional changes (adc-w0t log) | adc-f2v.3.42 |
| 22 | adc-f2v.3.43 | Sweep - provisional decisions in docs/owner-review/2026-12-14-orch/ not yet covered by another chunk | adc-f2v.3.44 |
