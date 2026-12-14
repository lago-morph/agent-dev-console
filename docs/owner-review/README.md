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

## Start here

*Reviews A, B and C were answered by the owner on 2026-12-14 (`docs/00-inputs.md` §25, §26; table
"Answered by the owner" below).* The owner reviews two chunks, highest impact first (triage of 2026-12-14; the owner declined to
review all 22 earlier chunks):

1. **Review A** (bead `adc-f2v.3.45`, ~10 min): proxy identity JWT `iss`; agent-to-kagent A2A
   reachability and egress bypass; admin role whitelist; session cookies; proxy reading all
   Secrets; egress fail-open; git CLI instead of go-git.
2. **Review B** (bead `adc-f2v.3.46`, ~10 min): owner-held credentials; Model fields that do not
   work (A-68, A-69); `in: query` (A-56); Credential value changes to Vault (A-59..A-62); the
   storage format in git; the R0 contract changes; chart vs platform ownership.
3. **Review C** (bead `adc-f2v.3.49`, optional, skim only): eight low-impact lines.

Each item in A and B gives the question, the provisional choice, the alternatives, the cost if
changed later, the beads it affects and a pointer (file#item). Answers go as one comment on the
chunk bead, then into `docs/00-inputs.md` through a docs PR; closing A or B makes "Apply Review
A/B answers" (`adc-f2v.3.47`, `adc-f2v.3.48`) ready. adc-f2v.1 waits on A and B only.

Reviews 1-21 (`adc-f2v.3.1`..`.41`, odd) and their apply beads were closed as triaged. Every item
is either in A, B or C, or listed below. `adc-f2v.3.43` was the agent sweep of later logs
(same rule: high-impact items to a new owner chunk, the rest added to the table below); its final
sweep (2026-12-14) left no owner item open. New logs after it go into a new sweep bead.

## Answered by the owner

| Item | Answer |
|---|---|
| `2026-12-14-orch/adc-njl.13.md#1` rebuild `agent-dev-console-mvp` from scratch | Approved 2026-12-14: a third Let's Encrypt certificate this week and a new console login client id are fine |
| Review A (`adc-f2v.3.45`) A1-A7 | 2026-12-14: A1, A2, A4, A5, A7 accepted; A3 accepted and `auth.adminGroup` kept (Keycloak soon after the MVP; Cloudflare sign-in for development and acceptance only); A6 per-Connection egress hostnames replace per-agent gateway keys (`docs/00-inputs.md` §25, §26.1) |
| Review B (`adc-f2v.3.46`) B1-B7 | 2026-12-14: B1 keep the Vault root token, token lifetimes not our concern; B2 drop `temperature`/`topP`/`topK` and `tls.disableVerify`; B3 offer `in: query`; B4, B5 accepted; B6 R0 contract approved; B7 the chart creates the namespaces, release installed into `adc-system` with `--create-namespace` (`docs/00-inputs.md` §26.2) |
| Review C (`adc-f2v.3.49`) C1-C8 | 2026-12-14: all accepted; C3 (SSE keep-alive) and C5 (agent git identity) changed as recommended (`docs/00-inputs.md` §26.3) |
| `2026-12-14-orch/adc-knf.md#1`, `09` A-72 egress trace correlation | Withdrawn 2026-12-14: runtime concern, not console scope; the console's tests cover the telemetry the console and its own components emit plus what the runtime emits by default (`00` §24.1) |
| `09` A-74 agents' clone root | 2026-12-14: all of `/data` persists; use the console's own directory, default `/data/adc/repos` (`00` §24.2) |

## Owner's question bar (2026-12-14) and re-sweep

The owner asked that runtime configuration and telemetry, the dev/test environment, defaults,
naming, directories and internal code structure are never raised as owner questions: agents
research and decide them. Re-sweep of `2026-12-14-orch/*.md` and the open review beads under
that bar (2026-12-14), downgraded to accepted:

| Item | Accepted choice |
|---|---|
| `adc-b1y.md#33` `--dev-fakes` | Temporary start-up switch, removed with the wiring beads; the chart never sets it |
| `adc-mk9.md#2` gateway token written once | Create-only `WriteSystemValue` (adc-xq7.5); superseded by the Review A6 answer (per-agent gateway keys dropped) |
| `adc-mk9.md#5` HTTPRoute 16-rule limit | Finding only, nothing built; revisit with the A6 per-Connection egress redesign |
| Review B item 6 (R0 contract changes, `adc-mee.md#2,3,12,14,17,18,20`) | As merged (internal interfaces; `04` §4 to be aligned with the code) |

Review B item 3 (`09` A-56, `in: query`) was settled with A6 (`00` §25 item 4: kept). Review A
item 3 (admin role) was answered by the owner (`00` §26.1). `2026-12-14-orch/a6-egress.md#1`
(`09` A-75: any in-cluster pod can use Connection credentials through `adc-egress-<c>`) and the
rest of `09` A-54 (missing credential Secret sends an empty credential) were decided 2026-12-14
by the orchestrator under the owner's guidance (`00` §25.3, §26: interim egress minimal, no extra
security layers): accepted as-is. **No owner item is open** (final sweep, adc-f2v.3.43).

## Accepted without owner review

Provisional choices taken as the plan (triage 2026-12-14). Recorded in `docs/00-inputs.md` §26.4
as accepted, not as owner answers. Old review numbers in brackets.

| Item | Accepted choice |
|---|---|
| F0 Q1 / `adc-mee.md#1` (R1) | `ObjectCodec.Schema` not declared |
| F0 Q4 / `adc-mee.md#4` (R1) | Routing-table hash: sha256 of compact JSON, `inbound.SetHashes` |
| F0 Q5, Q6 / `adc-mee.md#5-6` (R1) | depguard exception for `inboundpolicy`; `pkg/models/**` owned by C1 |
| F0 Q7 / `adc-mee.md#8` (R1) | Credential `spec.source` not in the OpenAPI |
| F0 Q9-Q10, Q12, Q15-Q16 / `adc-mee.md#10,11,13,16,R-j` (R2) | `timeout` code + 504; Model name `providers` reserved; `Config` names as `04`; log redaction by key; canary misses wrapped base64/hex |
| F0 Q14 / `adc-mee.md#15`, `adc-vg1.md#9` (R2) | OTLP only, no Prometheus `/metrics` |
| F0 Q20 b-j / `adc-mee.md#20b-j`, R-a..R-i (R3, R20) | As logged |
| Platform E, F, G (R5) | ArgoCD API server kept (ClusterIP); proxy label `app.kubernetes.io/name=adc-inbound-proxy`; stub-llm `#script:http` takes a base URL |
| Platform H, I, K, L, M, N (R6) | As logged in `2026-12-12-decisions.md` lines 227-237; one cluster at a time runs external-dns with the `adc-mvp-*` owner ids |
| Host ops 3, 4 (R7) | Telemetry retention at chart defaults; Vault path `~/.secrets/agent-dev-console-mvp/vault` |
| MVP names #1-#7 (R8) | As in `2026-12-12-decisions.md` lines 28-41 (FYI in Review C) |
| C10 Q1-Q6 (R9) | Service names in `adc-stubs`; plain-HTTP stub-llm; `CANARY-` form only; `kubectl logs`; GitOps token of adc-njl.8; C10 closes on self-tests + stubs smoke |
| stub-llm git 1-4 / `adc-tiy.5.md`, `adc-w0t.md#C6,C10` (R10) | URL from the `git.<c>` prompt section; push `HEAD` without a commit; two calls of one context; `cloneRoot` `/data/workspace/repos` (*superseded 2026-12-14 by the owner: `/data/adc/repos`, `00` §24.2*) |
| Test cut list 1-7 (R11) | `docs/10` as the working plan (FYI in Review C) |
| A-50, A-51, A-52, A-53 (R12) | Always strip `X-Share-Token`; `maxBytes` one constant 16Mi; lossy UTF-8; JSON-RPC errors passed through |
| Q-60, Q-62, Q-64 (R13) | `uuid()` messageId; forwarding headers passed as they arrive, none trusted; no orphan-TXT cleanup, DNS state stays withdrawn |
| A-58 (R14) | Runtime Agent attribution in egress telemetry not required for the MVP |
| A-63, A-65 (R16) | kagent logs from stdout only; router span gap accepted |
| A-71 (R17) | Blank `maxTokens` = runtime default 8192; docs text to be aligned |
| Session decisions 1-6 (R18), self-merged PRs 1-6 (R19) | As logged (FYI in Review C) |
| `adc-w0t.md#C1,C2,C9,D6` (R21) | S1 waits on adc-tiy.6; adc-8yj P1; epic guidance as rewritten; retire the dev cluster after G2 |
| `adc-24f.md#1-5,10-13` | As logged (adminConnect "add", lock editing, actions, matrix fixture, local returnTo, display name, go-oidc + oauth2 with PKCE, IdP unreachable = not ready) |
| `adc-5fz.md` all but #7, #9, #13 | As logged (fixtures, catalog, YAML library `go.yaml.in/yaml/v4`, validators, codes, defaults, graph) |
| `adc-6yi.md#1-12` | As logged (sub-package layout of `pkg/runtime/kagent`, C13 generates ExternalSecrets/PushSecrets, labels only, CRDs in `kagenttest`, ...) |
| `adc-8b9.md#2-16` | As logged (token via `http.extraHeader`, temporary branch, push-retry, commit messages, periodic fetch, ...) |
| `adc-b1y.md` all but #10, #14 | As logged |
| `adc-njl.9.md#2-3` | Vault property `clientSecret` (+ `clientId`); script `idp/install.sh` |
| `adc-pyt.md#2-13` | As logged (sign-in screen, hash routes, `openapi-fetch`, ...) |
| `adc-r6u.md#1-17`, `adc-xq7.1.md#1` | As logged |
| `adc-vg1.md#3-7, #10-13` | As logged (header handling, `client-go`, last good table kept, sub-chart, distroless image) |
| Final sweep 2026-12-14 (adc-f2v.3.43): `a6-egress.md#1-6`, `adc-6yi.md#13-18`, `adc-6yi.9.md#1-2`, `adc-b82.md#1-22`, `adc-bbt.md#1-8`, `adc-knf.md#2-4`, `adc-mk9.md#1-6`, `adc-njl.14.md#1`, `adc-njl.17.md#1-4`, `adc-pyd.md#1-6`, `adc-pyt.md#14-28`, `adc-vg1.md#14-15, #17`, `adc-xq7.10.md#1-3` | As logged (`a6-egress.md#1` = `09` A-75: all cluster workloads trusted, no NetworkPolicy; reversible in ~1 h). `adc-b82.md#23`, `adc-vg1.md#16` are owner answers (Reviews B7, C3) |

Moved to Review A, B or C (not accepted here): A-49, A-54..A-57, A-59..A-62, A-64, A-66..A-70,
Q-61, Q-63; platform A-D, J; host ops 1, 2, 5, 6; `adc-mee.md#2,3,9,12,14,17-19,20a`;
`adc-w0t.md#C3-C5,C7(A-49),C8(A-66,A-67),D1-D5,E`; `adc-24f.md#6-9`; `adc-5fz.md#7,9,13`;
`adc-b1y.md#10,14`; `adc-8b9.md#1`; `adc-njl.9.md#1`; `adc-pyt.md#1`; `adc-vg1.md#1,2,8`.

## Former chunks (1-21 closed as triaged 2026-12-14; 22 closed after the final sweep)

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
| 22 | adc-f2v.3.43 | Sweep of `2026-12-14-orch/` (agent task; final sweep 2026-12-14, closed) | adc-f2v.3.44 |
