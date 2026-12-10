# 08 — Acceptance Criteria (full system, MVP)

Status: draft for review; revised 2026-12-10 for the product-owner decisions of `00-inputs.md`
§13 (which supersede anything that conflicts). Authoritative inputs: `00-inputs.md`. Terminology:
`01-glossary.md` (used exactly). Requirement IDs (UC-n, FR-nnn, NFR-nnn, UI-n, Q-n): `02-spec.md`. Proposed
architecture: `03-architecture-decisions.md`. Storage envelope and GitOps layout: `05-data-model.md`.
Generated runtime objects and the inbound/LLM paths: `06-runtime-mapping.md`. Runtime facts:
`research/kagent.md`, `research/agentgateway.md`. Secret providers are never named; the generic term
is **secret/ESO**.

**Revision 2026-12-10 (summary).** The console is purely for setup (`00` §13.6): all console
invocation ACs are withdrawn and replaced by endpoint-URL ACs and by agent calls that the **test
harness** makes as an external caller through the inbound auth proxy → agentgateway → Runtime
Agent. Associations are "contains" relations governed by the containing object's adminRelate
(§13.5). New ACs cover the default kagent harness and admin-only override (§13.1), read-only
default-AgentTemplate MCP tools/Skills (§13.2), reasoning effort (§13.3), `curl`/`git` agent tools
(§13.4), credential read/write incl. pre-existing entries via ESO (§13.8), the `rw-branch`
reminder and branch convention without enforcement (§13.9), webhook 404-vs-401 (§13.10) and
ConfigMap storage (§13.11). AC IDs are stable: removed ACs remain as "Withdrawn (2026-12-10:
reason)"; new ACs are appended at the end of their area.

---

## 1. Scope

These acceptance criteria (ACs) define when the MVP of the developer console is accepted. They
are written **black-box** against five observation surfaces only:

1. the console **UI** (browser),
2. the console **REST API** (every UI action has an API equivalent, spec §3),
3. the **GitOps repo** (commits, manifests, history),
4. **cluster objects** (read-only inspection with `kubectl`: console object and status ConfigMaps,
   runtime objects, ESO objects, pods, Secrets metadata, ArgoCD Applications, events),
5. the **telemetry backends** (Loki, Thanos, Tempo) and the stub services of §3.3,
6. the **agent and webhook endpoints of the inbound auth proxy**, called by the test harness as an
   external caller (never through the console, which does not invoke agents).

Internal component names are deliberately not used (the detailed design is still in progress).
Where an AC must refer to "the part of the system that does X" it says so functionally
(e.g., "the egress path"). The **inbound auth proxy**, **agentgateway** and the **per-Model LLM
route** are named because the spec and `06` name them as externally visible hops.

In scope: all MVP rows of spec §1.5, all MVP use cases UC-1…UC-18 (UC-9 withdrawn), functional
requirements FR-001…FR-162 (FR-080…FR-086 withdrawn), NFRs (NFR-043 withdrawn), UI requirements
UI-1…UI-19 (UI-10 withdrawn), and the permission matrix (spec §5).
Out of scope: items marked "No" for MVP in spec §1.5 (console-managed Skills and MCP servers,
console-side invocation and invocation history, internal inbound OIDC/JWT auth, CSI volumes, kagent
workspaces) and the correctness of the provided platform components (kagent, agentgateway, ArgoCD,
ESO, IdP, telemetry backends) except where the console depends on them for an observable outcome.
MCP tools and Skills preset in the platform's default AgentTemplate are in scope only as far as
their read-only appearance is concerned (AC-WORKER-17/18).

---

## 2. Conventions

### 2.1 AC format

Each AC has an ID `AC-<AREA>-NN`, a title, and a header line:

* **Trace** — UC / FR / NFR / UI / Q IDs it verifies.
* **Priority** — `MVP-must` (acceptance blocker) or `MVP-should` (may be waived by the product
  owner with a recorded justification).
* **Verify** — `automated e2e` (runs unattended in CI against the test environment), `manual`
  (human-executed script with recorded evidence), or `inspection` (review of configuration,
  manifests, documents or code-free artefacts such as the OpenAPI document).

Scenarios use **Given / When / Then**. "403 `<reason>`" means HTTP 403 with the machine-readable
reason of FR-023. "No commit" means the GitOps repo HEAD is unchanged.

### 2.2 Priority rule

* An AC whose behaviour is mandated by `00-inputs.md` (or by a spec requirement not marked
  "proposed") is **MVP-must**.
* An AC that exists only because of a *proposed* detail (spec §10, Q-n) is **MVP-should** and
  cites the Q-n. If the product owner confirms the Q-n, the AC may be promoted to MVP-must.
* Where a MVP-must AC needs a concrete value that the spec only proposes (e.g., webhook URL
  shape, name length limits, HTTP status codes), that value is a **test parameter** (§2.4); the
  behaviour is mandatory, the parameter follows the final answer to the Q-n.

### 2.3 Shared definitions

* **Agent call** — the test harness (`a2a-caller`, §3.3), acting as an external caller and
  **not** through the console, sends an A2A request to a Runtime Agent's endpoint URL as displayed
  by the console (internal base URL unless stated), through the inbound auth proxy →
  agentgateway → Runtime Agent, authenticated with the test caller credential (§2.4). The A2A
  method follows the Worker's invocation mode (`06` §7): `SendMessage` (sync),
  `SendStreamingMessage` (sync-streaming), `SendMessage` with `returnImmediately` + `GetTask`
  (async). Throughout §5, "invoke", "is invoked" and "invocation" mean an agent call; the console
  offers no invocation function (`00` §13.6).
* **Effective system prompt** — the system prompt text received by the stub model
  (`stub-llm`, §3.3) in an inference request from a Runtime Agent (through the Model's LLM route).
  It is the black-box observation point for prompt chaining, Connection-usage and GitRepository
  instructions.
* **Egress probe `<METHOD> <target>`** — an agent call to a Runtime Agent backed by a stub Model
  whose script makes the Runtime Agent issue exactly one HTTP request with `curl` through its shell
  tool (`#script:http`, §3.3) to `<target>`, using the agent-visible address that the console
  publishes for the Connection (FR-102), and report the status code it observed.
* **Allowed** (egress) — the probe reports a 2xx from the origin, and `echo-origin` (or the real
  origin) recorded exactly that request.
* **Denied** (egress) — `echo-origin` (or the real origin) recorded **no** request for the probe
  (primary assertion); the agent observes a non-2xx or connection error; a deny log entry and an
  egress-denied metric increment exist (FR-091, FR-153).
* **Canary** — every secret value created by the test fixtures has the form
  `CANARY-<credential-name>-<32 hex chars, fresh per run>`. A **canary scan** searches a corpus for
  every canary and the real Anthropic API key in raw, base64, base64url, URL-encoded and hex
  encodings. A clean scan has zero matches.
* **Synced/Ready wait** — after a mutation, the test waits until the object's status is `Ready`
  (spec §8; state names per Q-16) or the relevant timeout of §2.4 expires (= failure).

### 2.4 Test parameters (defaults; adjust when Q-n are resolved)

| Parameter | Default | Source |
|---|---|---|
| `T_sync` (commit → `Synced`, functional tests) | 120 s | NFR-042 target is 60 s p95; functional tests use 2× |
| `T_ready` (`Synced` → Runtime Agent `Ready`) | 300 s | not specified in spec (§9 I-9, Q-20) |
| `T_rotate` (value change → consumers use it) | ESO refresh interval of fixtures (60 s) + 120 s | not specified (§9 I-9, Q-20); runtime pick-up is 06 GAP-20 |
| `T_reload` (webhook config change effective at the inbound auth proxy) | `T_sync` + 60 s | FR-100, not quantified |
| Name length limits Worker / Model / others | 40 / 22 / 63 | FR-030, Q-1 |
| Prompt / rendered prompt size limits | 64 KiB / 256 KiB | FR-060, FR-067, Q-9 |
| Webhook URL | `<external-endpoint-url>/webhooks/<connection>/<webhook-id>` | FR-097, Q-11 |
| Webhook payload limit | 1 MiB | UC-10 3c, Q-12 |
| Webhook failure rate limit (inbound auth proxy) | 10 / min / source | NFR-005 |
| Agent base URLs (fixture) | internal `https://agents-int.adc.test/agent`, external `https://agents.adc.test/agent` | FR-087, FR-141 |
| Agent endpoint URL | `<base-url>/<worker-name>-<model-name>` (decided) | FR-087, inputs §13.7 |
| Test caller credential / position | per Q-31; until decided: harness pod inside the platform network calling the internal base URL with the caller identity the proxy requires (proposed in Q-31) | FR-088, Q-31, I-17 |
| Unauthenticated agent call status | 401 (403 accepted) | FR-088, Q-31 |
| Reasoning Helm flag | `runtime.kagent.reasoning.enabled` (`06` §3.2; key owned by `04`) — `true` in the fixture, `false` in variant R0 | FR-054, `06` GAP-01 |
| Harness-override denial reason | `403 harnessOverrideAdminOnly` | FR-023, `05` DM-INV-27 |
| ConfigMap envelope keys | annotation `console.adc.dev/kind`, labels `console.adc.dev/{managed,kind,name}`, name `<kind>.<name>`, data key `spec.yaml`, namespaces `adc-objects` / `adc-status` | FR-130, `05` §2.0, §2.4 |
| Shared-secret entropy | ≥ 256 bits | FR-043 |
| Delete-blocked status code | 409 | FR-031 (proposed) |
| Stale-version status code | 409 | FR-034, Q-16 |
| GitOps sync timeout (`Committed`/`Syncing` → `Error/SyncTimeout`) | 10 min (Helm `gitops.syncTimeout`) | FR-134, 04 §6.1 (proposed) |

---

## 3. Test environment

### 3.1 System under test (SUT)

The SUT is **the console Helm release** installed with the fixture values file (§4.1), including
the **inbound auth proxy** if it is shipped by the console project (proposed, Q-30; otherwise the
proxy is a provided component configured from console objects, I-18), into a test cluster that
already provides:

| Component | Role in tests |
|---|---|
| Kubernetes cluster (kind for CI; EC2-hosted kind behind AWS API Gateway for the MVP-profile manual run) | Hosts everything below |
| kagent (version recorded in the test report; research baseline `main` @ a7a377f2, API `v1alpha3`) | Runtime for Runtime Agents |
| agentgateway (research baseline v1.8.1) | Egress path, per-Model LLM routes, inbound routing to Runtime Agents |
| ArgoCD | Syncs the GitOps repo |
| ESO + one secret/ESO store backed by a provider that supports ESO `PushSecret` (not the Kubernetes provider) | Holds all secret values; console writes go through `PushSecret`. **Store requirement** (`07` I-41): the store must support `PushSecret` with **per-property** writes to an entry (`remoteRef.property`) without deleting other properties, an update/deletion policy that never deletes pre-existing entries, and `ExternalSecret` reads of single properties; it must hold a pre-created entry (with an unrelated extra property) for the `existing`-entry criteria. Component tests stand this in with a second Kubernetes-backed store (`07` A7-2). |
| Platform default AgentTemplate presets (via the fixture values, §4.1) | MCP tool from `stub-mcp` and Skill `adc-test-skill` (§3.3) |
| GitOps repo on GitHub (`<test-org>/adc-acceptance-gitops`, fresh per run or reset to a tagged empty commit) | Console storage |
| OIDC IdP (test realm) with group `adc-admins` | Console login |
| OpenTelemetry Collector → Loki, Thanos (Prometheus remote write), Tempo; Grafana as telemetry UI | Observability; the collector additionally writes **all** signals to a file exporter used for canary scans |
| Alertmanager (in-cluster) | Target of the Observability Connector |
| Elasticsearch single node with indices `mem-alpha`, `mem-beta` | Target of the Elasticsearch Connector |

Not part of the SUT: the stubs of §3.3, the test harness, the GitHub test assets of §3.4.

### 3.2 Test identities

| Identity | IdP subject (example) | Groups | Role |
|---|---|---|---|
| `alice` | `sub-alice` | `adc-admins` | admin |
| `bob` | `sub-bob` | — | user |
| `carol` | `sub-carol` | — | user |
| anonymous | — | — | unauthenticated client |

Two users are needed to verify "no ownership" (FR-004), per-user commit attribution and
concurrent edits (FR-034).

### 3.3 Stub services (test-owned, deployed next to the SUT)

**`echo-origin`** — an HTTPS server (certificate from a test CA that the egress path is
configured to trust) answering on three hostnames: `echo-a.test`, `echo-b.test`, `echo-c.test`.

* Records every request: time, SNI/Host, method, path, query, all headers (incl.
  `Authorization`, custom headers, `traceparent`), body hash and first 4 KiB of body.
* Responds `200 {"ok":true,"request_id":"<uuid>"}` (configurable per path to other codes).
  **It never reflects request headers or bodies**, so a credential injected by the egress path
  cannot flow back to the agent through the response.
* Exposes recorded requests on a separate admin port reachable only by the test harness
  (`GET /_records?since=<ts>&host=<h>`) and `DELETE /_records`.
* Impersonation mode: can additionally answer for a configured hostname set (e.g., a fake
  Kubernetes API, SonarQube, Nexus) so that Connector egress rules can be verified without the
  real product (§5.14).

**`stub-llm`** — a deterministic model endpoint compatible with the inference API used by Models
(Anthropic Messages API, incl. streaming SSE). Runtime Agents reach it through the per-Model
agentgateway LLM route (`06` §3.2); the `stub-*` Models' endpoint is `stub-llm`.

* Rejects requests whose API key is not the canary of Credential `stub-inference` (401);
  records every request: headers, the **raw JSON body**, and parsed system prompt, messages incl.
  tool results, `tools` list, `max_tokens`, `thinking`, `output_config` (incl. `effort`),
  `traceparent`.
* Behaviour is scripted by a directive in the last user message:
  `#script:answer <text>`, `#script:echo-system` (answer = effective system prompt),
  `#script:echo-tools` (answer = names of the tools offered in the request),
  `#script:http <METHOD> <connection> <path> [header=value]` (emit one tool call to the agent's
  shell tool running `curl` against the Connection's agent-visible address with the gateway
  header of the FR-102 section, then answer with the observed status code),
  `#script:git <clone|fetch|push> <gitrepository> [branch]` (shell tool call running `git` as the
  generated instructions prescribe; answer with exit code and `HEAD` SHA),
  `#script:sh <command>` (one shell tool call; answer with exit code and stdout),
  `#script:delay <seconds>`, `#script:stream <n> <interval-ms>` (n answer tokens streamed by
  `stub-llm`, each timestamped), `#script:fail` (HTTP 500 to the Runtime Agent).
* **Thinking-block mode** (new 2026-12-10; `07` I-40, used by `07` IT-LLM-03/07; AC-MODEL-12 itself uses the real model):
  directive `#mode:thinking-strict`. When a request carries `thinking: {type: adaptive}` (or
  `enabled`), the response starts with a `thinking` content block carrying an opaque `signature`
  (also in SSE as `thinking_delta`/`signature_delta`); any follow-up request in the same tool loop
  whose assistant turn lacks the previously returned thinking blocks with byte-identical
  `signature` is rejected with HTTP 400 (`invalid_request_error`), mimicking the provider's
  round-trip rule. Without the directive, `thinking` is recorded but not enforced.
* Exposes recorded requests to the harness (`GET /_records`).

**`a2a-caller`** — the test harness's agent client (A2A v1.0: `SendMessage`,
`SendStreamingMessage`, `GetTask`, agent card). It runs (a) in a test pod inside the platform
network for the internal base URL and (b) outside the cluster for the external base URL; it
sends a fresh W3C `traceparent` per call, uses the test caller credential (§2.4), and records
status codes, response bodies, SSE event arrival times and task states. It never uses the
console API.

**`stub-mcp`** — a minimal remote MCP server (streamable HTTP) exposing one tool
`adc_probe_tool` that records each call; registered by the platform in the default
AgentTemplate. **`adc-test-skill`** — a Skill from a test source reachable by agents, also preset
in the default AgentTemplate (inputs §13.2).

**`hook-sender`** — a GitHub-like webhook sender: sends `POST` requests with
`X-GitHub-Event`, `X-GitHub-Delivery: <uuid>` and `X-Hub-Signature-256: sha256=<HMAC-SHA256 of
raw body>`; modes `valid`, `wrong-secret`, `tampered-body`, `missing-signature`,
`oversize` (> payload limit), `static-header` (secret in a configured header), `burst` (N
failures/min); records response status, body and latency.

**Real models**: Anthropic API reachable from the egress path; the Anthropic API key exists in
secret/ESO before the run (never in fixtures in git).

### 3.4 GitHub test assets

In `<test-org>`: repository `adc-acceptance-fixture` (private) with a known default branch
`main`, at least one issue, a workflow `noop.yml` with `workflow_dispatch`, a ruleset protecting
`main` and allowing pushes only to `kagent/**` for the rw token (configured by the admin as the
console's reminder asks, inputs §13.9 — not by the console), and a GHCR package
`adc-acceptance-image`; a second repository `adc-acceptance-other` (must stay unreachable).
Fine-grained tokens: `github-ro-token` (contents/issues/actions/packages read on
`adc-acceptance-fixture` only), `github-rw-token` (adds contents write). Token values are stored in
secret/ESO and also registered with the canary scanner.

### 3.5 Telemetry query helpers

The harness queries Loki (LogQL), Thanos (PromQL) and Tempo (trace by ID, TraceQL) directly, and
greps the collector file export for canary scans.

---

## 4. Test data fixtures

Fixtures are created through the console API by `alice` (unless stated) at the start of a run
(themselves exercising AC-MODEL-01, AC-CRED-01 etc.). Names prefixed `at-` are created and
destroyed by individual tests.

### 4.1 Helm values (fixture)

Non-secret values only: target cluster endpoint + reference to its credential (variant A:
Kubernetes Secret; variant B: ExternalSecret), cloud credential ExternalSecret reference, GitOps
repo URL + git credential ExternalSecret reference, console URL including a path
(`https://adc.test/console`), **internal and external agent base URLs** (§2.4), webhook external
URL, **default Webhook ID `adc-default`**, ingress profile, IdP issuer/client id/client-secret
reference, admin group `adc-admins`, OTLP endpoint, Grafana link templates, runtime adapter
`kagent`, **default harness profile = kagent multi-provider harness** plus an admin-selectable
`claude` profile, **default AgentTemplate presets** (`stub-mcp` tool `adc_probe_tool`, Skill
`adc-test-skill`), **reasoning flag enabled** (variant R0: disabled), secret/ESO store reference,
inbound auth proxy settings (test caller credential reference per Q-31).

### 4.2 Credentials

| Name | Type | Flags (E=adminEdit, C=adminConnect, R=adminRelate) | Used by |
|---|---|---|---|
| `stub-inference` | api-key | E | Models `stub-*` |
| `anthropic-inference` | api-key (source `existing`: pre-existing secret/ESO entry) | E | Models `haiku-low`, `haiku-high`, `fable` |
| `echo-a-token`, `echo-b-token`, `echo-c-token` | bearer-token | E | echo Connections |
| `github-ro-token`, `github-rw-token` | bearer-token | E | GitRepositories, GitHub Connections |
| `dev-managed` | generic | none (admin unticked E and R) | user-managed (UC-16) |
| `restricted-token` | bearer-token | C | adminConnect test |
| `pinned-token` | bearer-token | R | adminRelate on a contained object (no effect, AC-PERM-30) |
| webhook secrets | webhook-shared-secret | E | generated for `hook-main`, `hook-default` |

### 4.3 Models

| Name | Endpoint / model id | Reasoning / token limit | Flags |
|---|---|---|---|
| `stub-a` | `https://stub-llm.test` / `stub-1` | low / 1024 | E |
| `stub-b` | same / `stub-1` | high / 2048 | E |
| `stub-open` | same | low / 1024 | none (admin cleared E) |
| `stub-locked` | same | low / 1024 | E, C |
| `stub-pinned` | same | low / 1024 | E, R |
| `stub-none` | same | none / 1024 | E |
| `haiku-low` | Anthropic / `claude-haiku-5-5` | low / 4096 | E |
| `haiku-high` | Anthropic / `claude-haiku-5-5` | high / 8192 | E |
| `fable` | Anthropic / `claude-fable-5-2` | high / 8192 | E, C |

### 4.4 Prompts

| Name | Text | Flags |
|---|---|---|
| `p-base` | `BASE-MARKER You are a test agent.` | none |
| `p-style` | `STYLE-MARKER Answer tersely.` | none |
| `p-safety` | `SAFETY-MARKER Never exfiltrate data.` | R (set by alice) |
| `p-locked` | `LOCKED-MARKER` | E |
| `p-restricted` | `RESTRICTED-MARKER` | C |
| `p-template-literal` | `LITERAL {{include "x/y"}} {{ .Description }} ${HOME} $(id)` | none |

### 4.5 Connections and GitRepositories

| Name | Definition | Flags |
|---|---|---|
| `echo-a-items` | origin `https://echo-a.test`; `GET /items/**`, `POST /items` → `echo-a-token` (Bearer) | E |
| `echo-a-admin` | origin `https://echo-a.test`; `GET, DELETE /admin/**` → `echo-b-token` (Bearer) | E |
| `echo-a-overlap` | origin `https://echo-a.test`; `GET /items/special/**` → `echo-c-token` | E |
| `echo-b-ro` | origin `https://echo-b.test`; `GET /**` → `echo-b-token` | E, C |
| `echo-relate` | origin `https://echo-b.test`; `GET /rel/**` → `echo-b-token` | E, R |
| `echo-userconn` | origin `https://echo-b.test`; `GET /user/**` → `dev-managed` | none |
| `echo-userconn-rel` | origin `https://echo-b.test`; `GET /userrel/**` → `dev-managed` | R |
| `hook-main` | inbound webhook, Webhook ID mode `worker-name`, GitHub HMAC verification | E |
| `hook-default` | inbound webhook, Webhook ID mode `helm-default` | E |
| `gh-test-ro` | GitRepository, Git provider `ro-git`, `adc-acceptance-fixture`, `github-ro-token` | E |
| `gh-test-rw` | GitRepository, `rw-branch`, same repo, `github-rw-token` | E |
| `gh-test-api` | GitRepository, `ro-api`, same repo, `github-ro-token` | E |
| `gh-test-open` | GitRepository `ro-git` | none (E cleared) |
| `gh-test-restricted` | GitRepository `ro-git` | E, C |
| `gh-test-pinned` | GitRepository `ro-git` | E, R |
| `gh-test-open-rel` | GitRepository `ro-git`, `dev-managed` | R (E cleared) |

### 4.6 Workers (baseline, created by `bob` unless stated)

| Name | Chain | Models | Connections / GitRepositories | Mode | Flags |
|---|---|---|---|---|---|
| `at-alpha` | `p-base`, inline `INLINE-1`, `p-style` | `stub-a`, `stub-b` | `echo-a-items`, `echo-a-admin` | sync | none |
| `at-beta` | `p-base` | `stub-a` | `echo-a-items` | sync | none |
| `at-stream` | `p-base` | `stub-a` | — | sync-streaming | none |
| `at-async` | `p-base` | `stub-a` | — | async | none |
| `at-locked` | `p-base` | `stub-a` | — | sync | E (by alice) |
| `at-rel-src` | `p-base`, inline `INLINE-R` | `stub-a` | `echo-a-items`, `gh-test-ro` | sync | R (by alice) |
| `at-hook` | `p-base` | `stub-a`, `stub-b` | `hook-main` (inbound) | sync | none |
| `at-real` | `p-base` | `haiku-low`, `haiku-high` | `gh-test-ro` | sync | none |
| `at-reason` | `p-base` | `stub-a`, `stub-b`, `stub-none` | — | sync | none |

Flags of contained objects (e.g., R on `p-safety`, `stub-pinned`, `echo-relate`,
`gh-test-pinned`, `pinned-token`) do not govern the associations that contain them (inputs
§13.5); they are kept as fixtures to prove exactly that (AC-PERM-30).

A **bulk fixture** of 500 objects (mixed kinds, generated) exists only for performance tests.

---

## 5. Acceptance criteria

### 5.0 AC inventory (after the 2026-12-10 revision)

| Area | Total IDs | Withdrawn | Added 2026-12-10 | Active | MVP-must | MVP-should |
|---|---|---|---|---|---|---|
| AC-INST | 11 | 0 | 0 | 11 | 7 (+1 split must/should) | 3 |
| AC-AUTH | 10 | 0 | 0 | 10 | 8 | 2 |
| AC-PERM | 31 | 4 (14, 17, 18, 22) | 2 (30, 31) | 27 | 23 | 4 |
| AC-CRED | 19 | 1 (11) | 4 (16–19) | 18 | 14 | 4 |
| AC-MODEL | 13 | 1 (05) | 4 (10–13) | 12 | 10 | 2 |
| AC-PROMPT | 11 | 0 | 0 | 11 | 7 | 4 |
| AC-WORKER | 19 | 0 | 5 (15–19) | 19 | 13 | 6 |
| AC-EGRESS | 15 | 0 | 0 | 15 | 11 | 4 |
| AC-GITREPO | 13 | 1 (07) | 3 (11–13) | 12 | 11 | 1 |
| AC-HOOK | 17 | 0 | 2 (16, 17) | 17 | 11 | 6 |
| AC-INVOKE | 23 | 11 (01–11) | 11 (13–23) | 12 | 7 | 5 |
| AC-GITOPS | 13 | 0 | 4 (10–13) | 13 | 9 | 4 |
| AC-DEL | 5 | 0 | 0 | 5 | 3 | 2 |
| AC-CAT | 14 | 0 | 0 | 14 | 13 | 1 |
| AC-OBS | 9 | 0 | 0 | 9 | 5 | 4 |
| AC-AUDIT | 9 | 1 (04) | 1 (09) | 8 | 6 | 2 |
| AC-NEUT | 6 | 0 | 1 (06) | 6 | 3 | 3 |
| AC-NFR | 14 | 1 (05) | 0 | 13 | 4 | 9 |
| AC-UI | 6 | 0 | 0 | 6 | 3 | 3 |
| **Total** | **258** | **20** | **37** | **238** | **168 (+1 split)** | **69** |

Before the revision there were 221 ACs. Revised-in-place ACs (same ID, behaviour adapted to the
decisions) are marked "*Revised 2026-12-10*" in their body.

### 5.1 Installation and bootstrap via Helm (AC-INST)

#### AC-INST-01 Fresh install reaches a usable state
*Trace:* UC-1, FR-140, FR-141, FR-142, NFR-021 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** a test cluster with the provided platform components (§3.1), an empty GitOps repo, all
  referenced secrets present in secret/ESO, and the fixture values file (§4.1)
- **When** the operator runs `helm install` with that values file
- **Then** all workloads of the release become Ready within 10 minutes, the liveness and readiness
  endpoints answer 200 without authentication, the UI loads at the configured external URL
  including its path (`https://adc.test/console`), the console's own metrics appear in Thanos, and
  the inbound auth proxy is Ready and answers an unauthenticated agent call with the status of
  §2.4 (Q-30).

#### AC-INST-02 Values file holds no secret values
*Trace:* FR-140, NFR-006, NFR-001 · *Priority:* MVP-must · *Verify:* inspection + automated e2e
- **Given** the chart's values schema/documentation and the fixture values file
- **When** the chart is rendered (`helm template`) and the release is installed
- **Then** every secret input (target-cluster credential, git credential, cloud credential, IdP
  client secret) is expressed only as a reference to a Kubernetes Secret or ExternalSecret; no
  values key accepts a secret value; a canary scan of the rendered manifests is clean.

#### AC-INST-03 Missing referenced secret is reported by name, never by value
*Trace:* UC-1 (3a), FR-144 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** the fixture values but the git-credential ExternalSecret points to a non-existent
  secret/ESO entry
- **When** the release is installed
- **Then** readiness fails; the readiness detail and logs name the missing reference (key and
  ExternalSecret name) and contain no secret value; any mutating API request returns an error
  (5xx/503) and produces no commit.

#### AC-INST-04 Invalid configuration is reported by key
*Trace:* FR-144, FR-141 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** values with (a) a malformed external endpoint URL, (b) no default Webhook ID,
  (c) no GitOps repo URL, (d) a malformed internal or external agent base URL, (e) no internal
  agent base URL (mandatory, FR-141; a missing *external* base URL is valid, AC-INVOKE-23)
- **When** each variant is installed
- **Then** startup validation fails and the error names the offending values key for each variant.

#### AC-INST-05 GitOps repo unreachable or not writable at startup
*Trace:* UC-1 (3b), FR-144 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** valid values but (a) a GitOps repo URL that does not resolve, (b) a git credential
  with read-only access
- **When** the release starts
- **Then** readiness fails naming the GitOps repo (URL, not credential) and the reason
  (unreachable / not writable); no mutations are served.

#### AC-INST-06 Empty GitOps repo is initialised
*Trace:* UC-1 (step 3), Q-15 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** an empty GitOps repo
- **When** the console starts for the first time
- **Then** it creates the repository layout in exactly one commit, ArgoCD reports the console's
  Application(s) `Synced`, and the console shows no objects.

#### AC-INST-07 Existing GitOps content is loaded
*Trace:* UC-1 (postcondition), FR-135, NFR-030 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** a GitOps repo populated by a previous run (all fixtures of §4)
- **When** the release is uninstalled and installed again against the same repo
- **Then** every fixture object is listed with identical fields, flags and associations, and no
  new commit is produced by the install.

#### AC-INST-08 Helm upgrade preserves objects
*Trace:* FR-140 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** an installed release with fixtures
- **When** `helm upgrade` changes a non-secret value (telemetry link template)
- **Then** the new value is effective, all objects remain unchanged, and Runtime Agents stay Ready
  (no unintended redeploys).

#### AC-INST-09 Target-cluster credential as Secret or ExternalSecret
*Trace:* FR-141 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** two installs differing only in the target-cluster credential (variant A: Kubernetes
  Secret; variant B: ExternalSecret)
- **When** AC-INST-01 and AC-WORKER-01 are executed on each
- **Then** both pass.

#### AC-INST-10 Ingress profiles
*Trace:* FR-143, NFR-004, UC-10 · *Priority:* MVP-must (MVP profile) / MVP-should (dev profile) · *Verify:* manual
- **Given** (a) the MVP profile: AWS API Gateway → agentgateway public edge Gateway `adc-edge` on an
  EC2 instance running kind; (b) the dev profile: Cloudflare tunnel → `adc-edge` on kind on a home
  machine (`04` D-Q-27; the edge forwards to the inbound auth proxy)
- **When** a tester logs in, `hook-sender` sends a valid webhook to `at-hook` through the public
  endpoint, and `a2a-caller` (outside the cluster) calls `at-beta-stub-a`'s external endpoint URL
- **Then** in each profile the UI works over TLS, the webhook returns 202 from the inbound auth
  proxy, and the external agent call behaves as AC-INVOKE-22 requires (per Q-31); an internal
  agent call (AC-INVOKE-15) succeeds.

#### AC-INST-11 Console credentials are least-privilege
*Trace:* NFR-006 · *Priority:* MVP-should · *Verify:* inspection
- **Given** the installed release
- **When** the RBAC bound to the console's identities and the scopes of its git/cloud credentials
  are reviewed (`kubectl auth can-i --list`, token scopes)
- **Then** no permission exceeds what the documented functions need (e.g., no cluster-wide
  Secret read, no write outside the console/runtime namespaces, git write only to the GitOps repo).

### 5.2 Authentication and roles (AC-AUTH)

#### AC-AUTH-01 Unauthenticated access is rejected
*Trace:* FR-001 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** the anonymous client
- **When** it opens the UI and calls every documented API endpoint (list, get, create, reveal)
- **Then** the UI redirects to the IdP; every API call returns 401 with no object data in the body.

#### AC-AUTH-02 Exempt endpoints
*Trace:* FR-001, FR-104 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** the anonymous client
- **When** it calls the console's health endpoints, and sends a validly signed webhook to the
  webhook URL shown by the console
- **Then** health returns 200; the webhook is accepted (202) by the inbound auth proxy without any
  OIDC token (AC-HOOK-01) and the console's own request log/trace shows no request for it
  (revised 2026-12-10: webhooks are served by the proxy, not the console).

#### AC-AUTH-03 Admin role from group claim
*Trace:* FR-002, UI-1, Q-7 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `alice` is in `adc-admins`
- **When** she logs in
- **Then** the header shows her identity and an `admin` badge and the API's current-identity
  endpoint reports role `admin`.

#### AC-AUTH-04 Any other authenticated person is a user
*Trace:* FR-002, UC-1 (4a) · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `bob` is not in `adc-admins`
- **When** he logs in
- **Then** the header shows a `user` badge and the API reports role `user`.

#### AC-AUTH-05 Role change takes effect on next login
*Trace:* FR-002 · *Priority:* MVP-should · *Verify:* manual
- **Given** `carol` is added to `adc-admins` in the IdP
- **When** she logs out and in again
- **Then** she has role `admin`; after removal and re-login she is `user` again.

#### AC-AUTH-06 Invalid or expired tokens
*Trace:* FR-001 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** an expired token, a token with a wrong audience, and a token signed by another issuer
- **When** each is used against the API
- **Then** each request returns 401.

#### AC-AUTH-07 No ownership: identity is recorded, not used for authorization
*Trace:* FR-004, UC-13 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** Worker `at-own` created by `bob` with all flags unset
- **When** `carol` edits its chain and then deletes it
- **Then** both actions succeed; the two commits name `sub-carol`; the creation commit names
  `sub-bob`.

#### AC-AUTH-08 Session and CSRF protection
*Trace:* NFR-008 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** a logged-in browser session
- **When** cookies are inspected and a cross-site form POST to a mutating endpoint is attempted
- **Then** session cookies are `Secure`, `HttpOnly` and `SameSite`; the cross-site request is
  rejected and causes no commit.

#### AC-AUTH-09 TLS only
*Trace:* NFR-004 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** the external URL
- **When** it is requested via plain HTTP and via HTTPS
- **Then** plain HTTP is refused or redirected to HTTPS without serving content; HTTPS presents a
  valid certificate for the configured host.

#### AC-AUTH-10 admin ⊇ user
*Trace:* FR-003 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** the automated scenarios that `bob` executes successfully (all "user (flag unset)" Y
  cases and all user-allowed actions in this document)
- **When** the same scenarios are executed as `alice`
- **Then** they all succeed.

### 5.3 Permission flags (AC-PERM)

Fixtures per kind used by the parameterised ACs below (flag set / flag unset). adminRelate is
evaluated on the **containing** object only (inputs §13.5, FR-017): Worker (contains its Prompt
chain, Model, Connection and GitRepository lists), Model (contains its inference Credential),
Connection and GitRepository (contain their Credential bindings). Prompt and Credential contain
nothing, so their adminRelate has no effect (FR-018, Q-28).

| Kind | adminEdit set | adminEdit unset | adminConnect set | adminRelate set on the container (governs its lists) | adminRelate set, no effect (contained only) |
|---|---|---|---|---|---|
| Worker | `at-locked` | `at-alpha` | (no effect, AC-PERM-21) | `at-rel-src` | — |
| Prompt | `p-locked` | `p-base` | `p-restricted` | — | `p-safety` |
| Model | `stub-a` (default) | `stub-open` | `stub-locked`, `fable` | `at-model-rel` (AC-PERM-16) | `stub-pinned` (as contained in a Worker) |
| Connection | `echo-a-items` (default) | `echo-userconn` | `echo-b-ro` | `echo-userconn-rel` | `echo-relate` (as contained in a Worker) |
| GitRepository | `gh-test-ro` (default) | `gh-test-open` | `gh-test-restricted` | `gh-test-open-rel` | `gh-test-pinned` (as contained in a Worker) |
| Credential | `echo-a-token` (default) | `dev-managed` | `restricted-token` | — | `pinned-token` |

Every API assertion below is executed with direct API calls (bypassing the UI) to prove
server-side enforcement (FR-005); every UI assertion uses the browser.

#### AC-PERM-01 Kind defaults on create
*Trace:* FR-011, UI-3, UC-2, UC-3, UC-6 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `alice` opens "New" for each kind
- **When** the form is shown and she saves without touching the checkboxes
- **Then** the checkboxes next to Save are pre-set to: Model, Connection, GitRepository,
  Credential → Admin edit ticked, Admin connect and Admin relate unticked; Worker, Prompt → all
  unticked; the saved objects carry exactly these flags (API and manifest in git).

#### AC-PERM-02 Admin may override defaults at creation
*Trace:* FR-011, UC-3, UC-16 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `alice` creates a Credential with Admin edit and Admin relate unticked, a Model with
  Admin connect ticked, and a Prompt with Admin relate ticked
- **When** she saves
- **Then** each object carries exactly the chosen flags.

#### AC-PERM-03 Kinds that default to adminEdit can only be created by admin
*Trace:* FR-012, UC-12 (d), UI-2 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `bob` is logged in
- **When** he views the Models, Connections, GitRepositories and Credentials lists, opens the
  Connector catalog, and sends API create requests for each of these kinds — once with default
  flags and once with all flags explicitly unset
- **Then** no "New"/"Create Connection" control is offered; every API create returns 403
  `adminOnlyKind`; no commit is made.

#### AC-PERM-04 Users create Workers and Prompts with flags unset
*Trace:* FR-011, FR-012, UC-6, UC-7 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `bob`
- **When** he creates a Prompt and a Worker without specifying flags
- **Then** both are created with all flags unset, and the commits name `sub-bob`.

#### AC-PERM-05 Only admin changes flags
*Trace:* FR-010, FR-023, UC-12 (e), UI-3 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `bob` and one fixture object per kind whose other fields he may edit (`at-alpha`,
  `p-base`, `stub-open`, `echo-userconn`, `gh-test-open`, `dev-managed`)
- **When** he sends an update that toggles any one flag (each flag, each kind), and a create of a
  Worker/Prompt with any flag set
- **Then** each request returns 403 `flagsAdminOnly`, nothing is committed, and the object's
  flags are unchanged.

#### AC-PERM-06 Admin changes flags
*Trace:* FR-010, UC-11 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `alice` and one object per kind
- **When** she toggles each flag on and off and saves
- **Then** each save produces one commit whose message names the flag change and `sub-alice`;
  the new flag value governs the next user request immediately after the save (verified by a
  `bob` request in the same test, no re-login).

#### AC-PERM-07 Read is unconditional
*Trace:* FR-013, UC-12 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** all fixtures, including objects with every flag set
- **When** `bob` lists and gets every kind
- **Then** every object is returned with its fields, flags, associations and status; the only
  withheld data are Credential values (AC-PERM-23).

#### AC-PERM-08 adminEdit governs update
*Trace:* FR-014, FR-022, UC-12 (a), UI-4, §5 matrix · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** the adminEdit-set and adminEdit-unset fixtures of each kind (table above)
- **When** `alice` updates a field of each; `bob` updates a field of each adminEdit-unset fixture;
  `bob` updates a field of each adminEdit-set fixture (API) and opens its form (UI)
- **Then** `alice`: success for all; `bob` unset: success with a commit naming `sub-bob`
  (including non-additive edits such as removing a rule or lowering a token limit — "edit is
  edit"); `bob` set: 403 `adminEdit` naming the resource, no commit, and the form is read-only
  with "Only an admin can edit this resource" and Save/Delete hidden or disabled.

#### AC-PERM-09 adminEdit governs delete
*Trace:* FR-014, FR-021, FR-031, §5 matrix · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** unreferenced disposable copies of each kind, one with adminEdit set and one unset
- **When** `bob` deletes each; `alice` deletes the remaining adminEdit-set copies
- **Then** `bob`: unset → deleted (one commit); set → 403 `adminEdit`, no commit, Delete not
  offered in the UI; `alice`: deleted.

#### AC-PERM-10 adminConnect governs attaching to a Worker
*Trace:* FR-015, FR-111, UC-7, UC-12 (b), UI-5, §5 matrix · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** Worker `at-alpha` (flags unset) and adminConnect fixtures `p-restricted`,
  `stub-locked`, `fable`, `echo-b-ro`, `gh-test-restricted`
- **When** `bob` opens the Worker form and the pickers; then sends API updates adding each
  adminConnect fixture; then adds `p-style`, `stub-b`, `echo-relate`, `gh-test-open` (adminConnect
  unset); then `alice` adds each adminConnect fixture
- **Then** in the UI each adminConnect item is listed but greyed out, unselectable, with the
  tooltip "Only an admin can attach this …"; each `bob` API add returns 403 `adminConnect` naming
  the resource; the unset items attach successfully; `alice`'s adds succeed.

#### AC-PERM-11 adminConnect governs binding a Credential
*Trace:* FR-015, Q-3, §5 matrix (Credential connect) · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** user-editable Connection `echo-userconn` and Model `stub-open`
- **When** `bob` binds `restricted-token` (adminConnect) to a rule of `echo-userconn` and as the
  inference Credential of `stub-open`; then binds `dev-managed` (unset)
- **Then** the `restricted-token` bindings return 403 `adminConnect`; `dev-managed` binds
  successfully; `alice` can bind `restricted-token`.

#### AC-PERM-12 Setting adminConnect later does not break existing attachments
*Trace:* FR-015, UC-11 (2a), UI-5 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `bob` attached `stub-b` to `at-alpha` while `stub-b` had adminConnect unset
- **When** `alice` sets adminConnect on `stub-b`; `bob` then edits `at-alpha`'s chain and saves
- **Then** `stub-b` remains attached, is shown selected (greyed) in the picker, the save
  succeeds, and the Runtime Agent `at-alpha-stub-b` keeps running; `bob` cannot attach `stub-b` to
  another Worker (403 `adminConnect`).

#### AC-PERM-13 adminConnect race between load and save
*Trace:* UC-7 (7a), FR-015 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `bob` has the Worker form open with `stub-open` selected but not yet saved
- **When** `alice` sets adminConnect on `stub-open` and then `bob` saves
- **Then** the save is rejected with 403 `adminConnect` naming `stub-open`; nothing is committed.

#### AC-PERM-14 adminRelate on the target protects existing associations
Withdrawn (2026-12-10: associations are "contains" relations; the contained object's adminRelate
does not govern them, inputs §13.5 / FR-017. Replaced by AC-PERM-30.)

#### AC-PERM-15 adminRelate on the containing Worker protects all its contained lists
*Trace:* FR-017, FR-018, FR-019, FR-020, UC-12 (c), UI-6, inputs §13.5, §5 matrix (Worker relate-edit) · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 (container-governed, adding included).*
- **Given** `at-rel-src` (adminRelate set, adminEdit unset) with chain `[p-base, inline INLINE-R]`,
  Model `stub-a`, Connection `echo-a-items` (outbound), GitRepository `gh-test-ro`
- **When** `bob` tries (API and UI) to: add `p-style`, `stub-b`, `echo-userconn` and `gh-test-open`
  (none adminConnect); add a new inline text item; remove or replace any existing item of the four
  lists (incl. `INLINE-R`); reorder the chain; change `echo-a-items` from outbound to
  inbound+outbound; then edit the text of `INLINE-R` in place
- **Then** each list change returns 403 `adminRelate` naming `at-rel-src` and the list; nothing is
  committed; in the UI the chain and the Model, Connection and GitRepository lists show a lock with
  add/remove/reorder/edit controls disabled and the explanation "This object's relations can only
  be changed by an admin"; the in-place edit of `INLINE-R`'s text succeeds with one commit (inline
  text content is governed by the Worker's adminEdit, FR-017/FR-018, `05` AS-2), as does a change
  of the description; `alice` can perform each change.

#### AC-PERM-16 adminRelate on a Model, Connection or GitRepository protects its Credential bindings
*Trace:* FR-017, FR-018, FR-020, UC-16, UI-6, inputs §13.5, §5 matrix (Model, Connection and GitRepository relate-edit) · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 (container-governed; the former case "adminRelate on the bound Credential" moved
to AC-PERM-30 with the opposite outcome).*
- **Given** (a) Connection `echo-userconn-rel` (adminEdit unset, adminRelate set) bound to
  `dev-managed`; (b) Model `at-model-rel` created by `alice` (adminEdit unset, adminRelate set)
  bound to `stub-inference`; (c) GitRepository `gh-test-open-rel` (adminEdit unset, adminRelate
  set) bound to `dev-managed`; (d) a disposable copy of `gh-test-open` (adminRelate unset)
- **When** `bob` unbinds or rebinds the Credential in (a), (b) and (c), and changes the path rule
  and the injection method of the bound rule in (a); he also edits a non-binding field of each
  ((a) description, (b) token limit, (c) default branch); and he rebinds (d) to `dev-managed`
- **Then** every binding change on (a)–(c) returns 403 `adminRelate` naming the container, with no
  commit; every non-binding edit succeeds; the rebinding of (d) succeeds; `alice` can perform every
  binding change.

#### AC-PERM-17 adminRelate does not block adding; the new association is protected
Withdrawn (2026-12-10: the contained object's adminRelate no longer protects an association,
inputs §13.5. Adding and removing a contained object with adminRelate set is covered by
AC-PERM-30; adding under a protecting container by AC-PERM-15.)

#### AC-PERM-18 Protected chain items keep relative order
Withdrawn (2026-12-10: per-item protection and the relative-order rule are withdrawn; protection
is per containing object, FR-020, inputs §13.5.)

#### AC-PERM-19 Composite checks
*Trace:* FR-019, §5 note 2 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-locked` (adminEdit set) and attachable resources (`p-style`, `stub-b`)
- **When** `bob` attaches them to `at-locked`
- **Then** 403 `adminEdit` (the source is not editable) even though the targets are not
  adminConnect.

#### AC-PERM-20 Deleting a Worker whose adminRelate is set
*Trace:* FR-021, UC-13 (1b), Q-28, §5 matrix (Worker delete with adminRelate set) · *Priority:* MVP-should · *Verify:* automated e2e
*Revised 2026-12-10 (the Worker's own adminRelate governs, not that of contained objects).*
- **Given** a disposable copy of `at-rel-src` (adminEdit unset, adminRelate set), and Worker
  `at-rel-tgt` (flags unset) that contains `p-safety`, `stub-pinned`, `echo-relate` and
  `gh-test-pinned` (each with adminRelate set)
- **When** `bob` deletes the copy of `at-rel-src`; then `alice` deletes it; then `bob` deletes
  `at-rel-tgt`
- **Then** `bob` receives 403 `adminRelate` for the copy and no commit is made; `alice` succeeds;
  `bob`'s deletion of `at-rel-tgt` succeeds (flags of contained objects do not block it).

#### AC-PERM-21 adminConnect on a Worker has no effect
*Trace:* FR-015, Q-3, §5 matrix (Worker connect) · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** `alice` sets adminConnect on `at-beta`
- **When** `bob` edits `at-beta` and views its endpoint URLs
- **Then** both succeed; the checkbox shows the set state greyed out.

#### AC-PERM-22 Invocation is not an edit
Withdrawn (2026-12-10: the console does not invoke agents; FR-080 withdrawn, Q-4 resolved. Who may
call an agent is decided by the inbound auth proxy, Q-31; see AC-INVOKE-18.)

#### AC-PERM-23 Credential value visibility follows adminEdit
*Trace:* FR-016, FR-041, NFR-002, UC-12 (f), UI-12, §5 matrix (view secret value) · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `echo-a-token` (adminEdit set) and `dev-managed` (adminEdit unset)
- **When** `alice` and `bob` list and get both Credentials, and each requests "Reveal" on both
- **Then** no list/get response for anyone contains a value; `alice` can reveal both; `bob` can
  reveal `dev-managed`; `bob`'s reveal of `echo-a-token` returns 403 `credentialValue` and the UI
  shows "•••• (admin only)" with no Reveal control; every successful reveal produces an audit
  entry (AC-AUDIT-03).

#### AC-PERM-24 User-managed Credential lifecycle
*Trace:* UC-16, FR-016, FR-044, §5 matrix (Credential update/delete, user flag unset) · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `dev-managed` (adminEdit and adminRelate unset) bound to `echo-userconn`, attached to
  Worker `at-user`
- **When** `bob` reveals it, rotates its value, edits its description, unbinds it from
  `echo-userconn`, and deletes it (now unreferenced — on a disposable copy)
- **Then** all succeed; after rotation `echo-origin` receives the new value for `at-user`'s probe
  within `T_rotate`; the value change produces no git diff containing the value.

#### AC-PERM-25 Admin later sets adminEdit on a user-managed Credential
*Trace:* UC-16 (3a), FR-016 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `bob` can reveal `dev-managed`
- **When** `alice` sets adminEdit on it
- **Then** `bob`'s next reveal and update return 403 (`credentialValue` / `adminEdit`) without
  re-login.

#### AC-PERM-26 Permission checkboxes next to Save
*Trace:* UI-3, FR-010, inputs §3 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** the create and edit forms of all six kinds
- **When** `bob` opens each (create where allowed; edit for fixtures with various flag states)
  and `alice` opens each
- **Then** the checkboxes "Admin edit", "Admin connect", "Admin relate" are rendered in the same
  control group as the Save button; for `bob` they are always disabled (`disabled` and
  `aria-disabled`) and their checked state equals the object's flags (or kind defaults on create);
  for `alice` they are enabled.

#### AC-PERM-27 Denials are structured, counted and audited
*Trace:* FR-005, FR-023, UC-12 (postcondition), UI-14 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** the denied requests of AC-PERM-03…AC-PERM-31 and AC-WORKER-16
- **When** their responses, the UI messages, metrics and audit stream are examined
- **Then** each response is 403 with one of the reasons `adminEdit`, `adminConnect`,
  `adminRelate`, `adminOnlyKind`, `flagsAdminOnly`, `credentialValue`,
  `harnessOverrideAdminOnly` (FR-023) and identifies the
  resource/association; the UI renders a human-readable message naming the flag and resource;
  the API-denial metric by reason increases by the number of denials; each denial has an audit
  entry.

#### AC-PERM-28 Admin is informed about existing users of a newly restricted resource
*Trace:* UC-11 (2a) · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** `stub-a` is used by 5 Workers
- **When** `alice` ticks Admin connect on `stub-a`
- **Then** the form states that 5 Workers currently use it before saving.

#### AC-PERM-29 Permission matrix completeness
*Trace:* §5 matrix, NFR-007 · *Priority:* MVP-must · *Verify:* inspection
- **Given** the automated test report
- **When** it is compared with §6 (row coverage table) of this document
- **Then** every one of the 46 active matrix rows (47 rows of spec §5 minus the withdrawn "Worker
  invoke Runtime Agent" row) has at least one passing automated test for each of its applicable
  columns (admin, user flag unset, user flag set); the three "no effect" rows (Worker connect,
  Prompt relate-edit, Credential relate-edit) are verified as having no effect.

#### AC-PERM-30 adminRelate on a contained object does not govern the association
*Trace:* FR-017, FR-018, UI-6, inputs §13.5, Q-28, §5 matrix (Prompt relate-edit, Credential relate-edit), UC-16 · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-10 (replaces AC-PERM-14 and AC-PERM-17).*
- **Given** Worker `at-add` and Connection `echo-userconn` (both flags unset), and contained
  objects with adminRelate set and adminConnect unset: `p-safety`, `stub-pinned`, `echo-relate`,
  `gh-test-pinned`, `pinned-token`; Worker `at-rel-tgt` (flags unset) already containing
  `p-safety`, `stub-pinned`, `echo-relate`, `gh-test-pinned` (added by `alice`)
- **When** `bob` adds `p-safety`, `stub-pinned`, `echo-relate` and `gh-test-pinned` to `at-add`,
  reorders the chain, changes `echo-relate`'s inbound/outbound mark, and removes each again; binds
  `pinned-token` to a rule of `echo-userconn` and unbinds it; removes or replaces each item of
  `at-rel-tgt`
- **Then** every change succeeds with one commit naming `sub-bob`; the UI shows no lock on these
  items (locks appear only when the containing object's adminRelate is set); on the Prompt and
  Credential forms the "Admin relate" checkbox is shown disabled with the hint that it has no
  effect on kinds that contain nothing (FR-018, UI-6; proposed, `05` DM-Q-12).

#### AC-PERM-31 The contained object's adminConnect governs adding only
*Trace:* FR-015, FR-017, FR-019, inputs §13.5, §5 note 3 · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-10.*
- **Given** Worker `at-conn` (flags unset) to which `alice` attached `stub-locked` and `p-restricted`
  (adminConnect set), and `echo-userconn` (flags unset) whose rule `alice` bound to
  `restricted-token` (adminConnect set)
- **When** `bob` removes `stub-locked` and `p-restricted` from `at-conn` and unbinds
  `restricted-token`; then tries to add each back
- **Then** the removals succeed (flags of the contained object never block removing it); each
  re-add returns 403 `adminConnect` naming the contained object, with no commit.

### 5.4 Credential lifecycle (AC-CRED)

#### AC-CRED-01 Admin creates a Credential with a console-managed value
*Trace:* UC-2, FR-040, FR-041, FR-046, FR-130 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `alice`
- **When** she creates Credential `at-cred` (type `bearer-token`) entering a canary value
- **Then** one commit adds a Credential ConfigMap (envelope of §2.4) that contains only metadata
  and a reference to the secret/ESO entry (no value, no `kind: Secret` with `data`/`stringData`);
  the value is written through ESO (an ESO `PushSecret` for the entry is observable in the cluster,
  inputs §13.8) and is retrievable from the secret/ESO store by the harness; the Credential status
  becomes resolved (`Ready`) with a last-refreshed time; list/get responses contain no value.

#### AC-CRED-02 Credential referencing an existing secret/ESO entry
*Trace:* UC-2 (step 2), FR-040, FR-046, Q-6, inputs §13.8 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 (Q-6 resolved: promoted to MVP-must).*
- **Given** an entry pre-created in the secret/ESO store by the harness (value = a fresh canary)
- **When** `alice` creates Credential `at-cred-ref` with value source **existing**, naming that
  entry (no value entered)
- **Then** one commit adds the Credential ConfigMap with the reference only; the Credential
  resolves (`Ready`) via ESO (`ExternalSecret`); a Connection bound to it injects that value at
  `echo-origin`; the pre-existing entry is unchanged.

#### AC-CRED-03 Validation errors
*Trace:* UC-2 (2a), FR-030 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `alice`
- **When** she creates a Credential with an invalid name (`Bad_Name`) and with an existing name
- **Then** an inline validation error is shown; nothing is written to secret/ESO; no commit.

#### AC-CRED-04 secret/ESO write failure leaves no partial state
*Trace:* UC-2 (5a), UC-4 (4a) · *Priority:* MVP-must · *Verify:* automated e2e (fault injection)
- **Given** the console's write access to the secret/ESO store is revoked by the harness
- **When** `alice` creates a Credential with a value, and separately creates a Connection with an
  inbound webhook (which generates a secret)
- **Then** both saves fail with an error that names the store problem and contains no value; no
  commit is made; no Credential or Connection appears in the console.

#### AC-CRED-05 Unresolvable reference surfaces an error status
*Trace:* UC-2 (5b), UC-14 (3a), FR-040 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** a Credential referencing a secret/ESO entry that the harness then deletes
- **When** ESO next refreshes
- **Then** the Credential status becomes `Error` with ESO's message (no value), and Models/
  Connections that use it show a warning.

#### AC-CRED-06 Webhook shared secret generation
*Trace:* FR-043, FR-095, UC-4 (steps 4–5), UI-12 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `alice` creates Connections `at-hook-1` and `at-hook-2` with inbound webhook enabled
- **When** each is saved
- **Then** for each a new Credential of type `webhook-shared-secret` with adminEdit set is
  created and linked; the value is shown once after save (and later only via admin Reveal); the
  value has ≥ 256 bits of entropy by encoding length; the two values differ; neither value
  appears in git (canary scan after registering them).

#### AC-CRED-07 Rotate a Connection credential without editing dependants
*Trace:* UC-14, FR-044 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-beta` successfully probes `GET /items/1` and `echo-origin` records
  `echo-a-token`'s current value
- **When** `alice` rotates `echo-a-token` to a new canary
- **Then** within `T_rotate` a new probe is recorded with the new value and never again with the
  old one; `echo-a-items` and `at-beta` were not edited; any git change caused by rotation
  contains no value; an audit entry "credential rotated" without value exists.

#### AC-CRED-08 Rotate the inference credential
*Trace:* UC-14 (step 3), FR-044, FR-053 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `stub-llm` accepts the current `stub-inference` value
- **When** `alice` rotates `stub-inference` and the harness switches `stub-llm` to accept only the
  new value
- **Then** within `T_rotate` agent calls to `at-beta-stub-a` succeed again and `stub-llm` records
  the new key (injected by the Model's LLM route).

#### AC-CRED-09 Regenerate a webhook secret
*Trace:* UC-14 (steps 1, 4, 4a), FR-044, FR-100 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `hook-sender` succeeds against `at-hook` with the current `hook-main` secret
- **When** `alice` clicks Regenerate on the `hook-main` secret
- **Then** the new value is displayed once with a reminder linking the "URL to config on the
  other end"; within `T_reload` the inbound auth proxy answers requests signed with the new secret
  with 202 and requests signed with the old secret with 401 (unless the overlap window of
  AC-CRED-10 is configured).

#### AC-CRED-10 Optional overlap window for webhook secrets
*Trace:* UC-14 (4a), Q-13 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** an overlap window of 5 minutes is configured
- **When** the secret is regenerated
- **Then** both old and new secrets are accepted during the window and only the new one after it.

#### AC-CRED-11 Externally managed values
Withdrawn (2026-12-10: the console now also reads and writes values of pre-existing provider
entries, inputs §13.8 / FR-046; "Rotate offers only Force refresh" no longer holds. Replaced by
AC-CRED-16…AC-CRED-19.)

#### AC-CRED-12 Reveal mechanics
*Trace:* FR-016, FR-041, NFR-001, UI-12, Q-5 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `alice` reveals `echo-a-token` in the UI
- **When** the page is reloaded and browser storage is inspected
- **Then** the value is masked again after reload, is not present in `localStorage`,
  `sessionStorage`, IndexedDB, cookies or the URL, and was delivered only by the explicit reveal
  request (not by list/get).

#### AC-CRED-13 No secret value ever in the GitOps repo
*Trace:* FR-041, FR-132, NFR-001, inputs §6 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** the complete automated suite has run (including rotations, regenerations and
  deletions)
- **When** the harness clones the GitOps repo and runs a canary scan over every blob reachable
  from any ref and every commit message (`git log --all -p`, plus `git rev-list --all --objects`
  for deleted files), and lists all manifest kinds
- **Then** the scan is clean and no manifest is a `Secret` carrying `data` or `stringData`.

#### AC-CRED-14 Outgoing commits are scanned for known secrets
*Trace:* FR-132 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** `bob` knows the value of `dev-managed`
- **When** he pastes that value into a Prompt's text and saves
- **Then** the save is refused with an error that does not echo the value; no commit is made.

#### AC-CRED-15 Credential status fields
*Trace:* FR-040, FR-134 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** fixtures resolved by ESO
- **When** any user gets a Credential
- **Then** the status shows resolved/error and the last refresh time, and the usual GitOps
  status (AC-GITOPS-03).

#### AC-CRED-16 Reveal of a pre-existing entry follows the permission rules
*Trace:* FR-016, FR-046, UC-12 (f), UI-12, inputs §13.8, §5 matrix (Credential view secret value) · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-10.*
- **Given** `at-cred-ref` (source existing, adminEdit set) and `at-cred-ref-dev` (source existing,
  adminEdit unset, created by `alice`), each pointing at a harness-created entry
- **When** `alice` and `bob` request Reveal on both
- **Then** `alice` sees both current provider values; `bob` sees the value of `at-cred-ref-dev`
  and receives 403 `credentialValue` for `at-cred-ref`; list/get never contain values; each
  successful reveal is audited without the value; after the reveal no permanent plaintext copy of
  the value remains in the console namespaces (proposed, `06` §3.1.1, DM-Q-16 — this clause is
  MVP-should).

#### AC-CRED-17 Write and rotate a pre-existing entry through ESO PushSecret
*Trace:* FR-044, FR-046, UC-14 (1a), Q-29, inputs §13.8 · *Priority:* MVP-must · *Verify:* automated e2e + inspection
*New 2026-12-10.*
- **Given** `at-cred-ref` bound to a Connection used by `at-beta`, whose probe records the
  original value at `echo-origin`
- **When** `alice` rotates `at-cred-ref` to a new canary in the console
- **Then** the provider entry holds the new value (read by the harness directly from the store);
  the write is performed through an ESO `PushSecret` targeting that entry (cluster inspection) and
  the console holds no provider credentials of its own for direct writes (inspection); within
  `T_rotate` the probe records the new value; any git change carries no value; an audit entry
  "credential rotated" exists; other properties of the entry, if any, are unchanged.

#### AC-CRED-18 Force refresh for values rotated in the provider
*Trace:* UC-14 (1a), Q-29 · *Priority:* MVP-should · *Verify:* automated e2e
*New 2026-12-10.*
- **Given** `at-cred-ref`
- **When** the harness changes the entry directly in the provider and `alice` clicks "Force
  refresh"
- **Then** ESO refreshes, the status last-refreshed time updates, and within `T_rotate` the probe
  records the provider-side value.

#### AC-CRED-19 Deleting a Credential never deletes a pre-existing entry
*Trace:* FR-045, Q-8, Q-29, `05` DM-INV-24 · *Priority:* MVP-should · *Verify:* automated e2e
*New 2026-12-10.*
- **Given** unreferenced `at-cred-ref` (source existing)
- **When** `alice` deletes it
- **Then** one commit removes the Credential ConfigMap; the provider entry still exists with its
  last value; the console's materialisations of it (ExternalSecrets/Secrets in console and
  runtime namespaces) are removed after sync.

### 5.5 Model CRUD (AC-MODEL)

#### AC-MODEL-01 Admin creates a Model
*Trace:* UC-3, FR-050, FR-051 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `alice` and Credential `anthropic-inference`
- **When** she creates Model `fable` (endpoint, model id `claude-fable-5-2`, reasoning `high`,
  token limit 8192, Credential `anthropic-inference`) and ticks Admin connect
- **Then** one commit adds it; it becomes `Ready`; it appears in every user's Model picker,
  greyed out for users (AC-PERM-10).

#### AC-MODEL-02 Model field validation
*Trace:* FR-050, FR-030, FR-035, UC-3 (2a), Q-1, Q-19 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `alice`
- **When** she submits Models with: a 23-character name; reasoning level `extreme`; token limit
  `0`, `-1`, `1.5`; no Credential; a non-existent Credential; an invalid endpoint URL
- **Then** each is rejected with a field-specific error (the name error explains the
  `<worker>-<model>` 63-character constraint); nothing is committed.

#### AC-MODEL-03 Runtime Agent name collisions are caught for new Models
*Trace:* FR-072, Q-1 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** Model `c` and Worker `at-a-b` using `c` (Runtime Agent `at-a-b-c`), and Worker `at-a`
  without Models
- **When** `alice` creates Model `b-c` and then `bob` adds it to `at-a`
- **Then** creating `b-c` succeeds (a new Model has no associations, so no Runtime Agent name
  exists yet — FR-072), and the Worker save is rejected naming the duplicate Runtime Agent
  name `at-a-b-c`; no commit for the rejected save.

#### AC-MODEL-04 Editing a Model redeploys its Runtime Agents
*Trace:* FR-052, FR-022 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `stub-a` (token limit 1024) used by `at-alpha` and `at-beta`
- **When** `alice` changes its token limit to 900
- **Then** one commit is made; within `T_sync` + `T_ready`, `stub-llm` records `max_tokens: 900`
  from both `at-alpha-stub-a` and `at-beta-stub-a`.

#### AC-MODEL-05 Reasoning level is applied or reported as not applied
Withdrawn (2026-12-10: reasoning must be applied as adaptive thinking + `output_config.effort`,
inputs §13.3 / FR-054; "stored but not applied" is no longer acceptable. Replaced by AC-MODEL-10
and AC-MODEL-11.)

#### AC-MODEL-06 The inference Credential is never exposed to the Runtime Agent
*Trace:* FR-053, FR-094, NFR-003 · *Priority:* MVP-must · *Verify:* automated e2e + inspection
- **Given** `at-beta-stub-a` is Ready and `stub-llm` authenticates requests with the
  `stub-inference` canary (injected on the Model's LLM route)
- **When** the harness (a) inspects the Runtime Agent pod spec, environment, mounted volumes and
  in-pod files (`kubectl exec … env; grep -r` over mounted paths) for the canary, and (b) scans
  all requests recorded by `stub-llm` (messages and tool results)
- **Then** the canary is found only in the `x-api-key`/authorization header received by
  `stub-llm` and nowhere else.

#### AC-MODEL-07 Inference egress is implicit
*Trace:* FR-053, FR-091 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** Worker `at-nocon` with Model `stub-a` and no Connections
- **When** it is invoked with `#script:answer ok`
- **Then** the invocation succeeds.

#### AC-MODEL-08 Real Anthropic Models work
*Trace:* FR-050, FR-051, inputs §10 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-real` with `haiku-low` and `haiku-high`, and a Worker created by `alice` with
  `fable`
- **When** each Runtime Agent is invoked with "Reply with the word PONG"
- **Then** each returns a non-empty answer containing `PONG`; the trace shows the configured model
  id.

#### AC-MODEL-09 Unreachable endpoint is saved with a warning
*Trace:* UC-3 (4a) · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** `alice`
- **When** she saves a Model whose endpoint does not resolve
- **Then** the Model is saved and its status shows a connectivity warning.

#### AC-MODEL-10 Reasoning effort is sent to the model (flag enabled)
*Trace:* FR-050, FR-054, UC-3, Q-19, Q-33, inputs §13.3 · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-10.*
- **Given** the fixture install (reasoning Helm flag enabled) and `at-reason` with Models `stub-a`
  (low), `stub-b` (high) and `stub-none` (none)
- **When** each Runtime Agent of `at-reason` is called with `#script:answer ok`; then `alice`
  changes `stub-a` to `medium` and the call is repeated after `T_sync` + `T_ready`
- **Then** the raw request bodies recorded by `stub-llm` contain `"thinking": {"type":
  "adaptive"}` and `"output_config": {"effort": "low"}` for `at-reason-stub-a`, the same with
  `"high"` for `at-reason-stub-b`, and neither `thinking` nor `output_config.effort` for
  `at-reason-stub-none` (proposed meaning of `none`, Q-33); after the edit `at-reason-stub-a`
  sends `"effort": "medium"`; any other `output_config` member sent by the runtime (e.g.
  `format`) is preserved alongside `effort`.

#### AC-MODEL-11 No reasoning fields when the platform flag is disabled
*Trace:* FR-054, UI-19, `06` GAP-01, I-19 · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-10.*
- **Given** install variant R0 (reasoning Helm flag disabled), otherwise as AC-MODEL-10
- **When** each Runtime Agent of `at-reason` is called
- **Then** no recorded request contains `thinking` or `output_config.effort`; the calls succeed;
  `stub-a` and `stub-b` (reasoning set) report the informational condition
  `SettingsApplied=False, ReasoningDisabledByPlatform` in API status and on their Model detail
  page (UI-19), `stub-none` does not; re-enabling the flag by `helm upgrade` makes AC-MODEL-10
  pass and clears the condition without any console edit or commit.

#### AC-MODEL-12 Reasoning with tool use completes on the real model
*Trace:* FR-054, FR-103, inputs §13.3, `06` GAP-01, I-19 · *Priority:* MVP-must · *Verify:* automated e2e (retry ×3)
*New 2026-12-10.*
- **Given** the fixture install and Worker `at-real-tools` (Model `haiku-high`, Connection
  `echo-a-items`)
- **When** `a2a-caller` asks it to "Call the echo-a-items API at /items/9 and report the HTTP status"
- **Then** the call completes with an answer containing `200`; `echo-origin` recorded the request;
  the Anthropic API did not reject any turn of the tool loop (no 4xx from the provider in the LLM
  route's logs), i.e. adaptive thinking works with multi-turn tool use on the default harness.

#### AC-MODEL-13 Reasoning level in the Model form
*Trace:* UI-19, FR-050, Q-33 · *Priority:* MVP-should · *Verify:* automated e2e
*New 2026-12-10.*
- **Given** `alice` opens Models → New
- **When** she opens the reasoning selector and submits `extreme` via the API
- **Then** the selector offers `none`, `low`, `medium`, `high` (plus `max` only if Q-33 adds it)
  with a hint that the level maps to adaptive thinking + effort; with the fixture's reasoning
  flag enabled no `ReasoningDisabledByPlatform` notice is shown (for the disabled flag see
  AC-MODEL-11); the API rejects `extreme` with a field error.

### 5.6 Prompt CRUD and chaining (AC-PROMPT)

#### AC-PROMPT-01 User creates a Prompt
*Trace:* UC-6, FR-060 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `bob`
- **When** he creates Prompt `at-p1` with name, description and text
- **Then** the permission checkboxes are shown unticked and greyed out; one commit naming
  `sub-bob` is made; `at-p1` appears in every user's Prompt picker.

#### AC-PROMPT-02 Prompt size limit
*Trace:* FR-060, UC-6 (1a), Q-9 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** `bob`
- **When** he saves Prompts of exactly 65 536 bytes and of 65 537 bytes (UTF-8)
- **Then** the first is accepted; the second is rejected with a size error and not committed.

#### AC-PROMPT-03 Duplicate Prompt name
*Trace:* UC-6 (3a), FR-030 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `p-base` exists
- **When** `bob` creates another Prompt named `p-base`
- **Then** an error is returned; no commit.

#### AC-PROMPT-04 Editing a shared Prompt updates all referencing Runtime Agents
*Trace:* UC-17, FR-066 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `p-style` is used by `at-alpha` (2 Runtime Agents) and Worker `at-gamma` (1 Runtime
  Agent)
- **When** `bob` opens `p-style` and changes its text to `STYLE-V2`
- **Then** the form shows "Used by 2 Workers (3 Runtime Agents)" before saving; after saving, the
  affected Workers' status passes `Syncing` and returns to `Ready`; within `T_sync` + `T_ready` the
  effective system prompt of all 3 Runtime Agents contains `STYLE-V2` and not the old text.

#### AC-PROMPT-05 Chain rendering order
*Trace:* FR-062, FR-063, UC-7 (step 2) · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-alpha` with chain `[p-base, inline "INLINE-1", p-style]` and no GitRepositories
- **When** `at-alpha-stub-a` is invoked with `#script:echo-system`
- **Then** the effective system prompt contains the three texts in exactly that order and nothing
  else from the chain; with the proposed separator they are joined by `"\n\n"` (separator check is
  MVP-should per Q-9).

#### AC-PROMPT-06 Reordering the chain
*Trace:* FR-062, UI-7 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-alpha` as above
- **When** `bob` drags `p-style` to the first position and saves
- **Then** the preview reflects the new order immediately; one commit is made; after sync the
  effective system prompt order is `p-style`, `p-base`, `INLINE-1` for both Runtime Agents.

#### AC-PROMPT-07 Rendered preview
*Trace:* FR-065, UI-7 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-alpha` and `at-locked` (read-only for `bob`)
- **When** `bob` opens each Worker form
- **Then** a rendered preview is shown in both cases; each segment is annotated with its source
  (Prompt name, inline, or system-generated); the total character count is shown (estimated token
  count: MVP-should); the preview text equals the effective system prompt observed at `stub-llm`.

#### AC-PROMPT-08 Duplicate Prompt in a chain
*Trace:* FR-064, UI-8 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** a Worker form
- **When** `bob` adds `p-base` twice
- **Then** a duplicate warning is shown; save is allowed; the text occurs twice in the effective
  system prompt.

#### AC-PROMPT-09 Rendered prompt size limit
*Trace:* FR-067, Q-9 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** five 60 KiB Prompts
- **When** `bob` chains all five in one Worker (> 256 KiB rendered)
- **Then** save is blocked with a size error.

#### AC-PROMPT-10 Prompt text is never interpreted as a template
*Trace:* FR-061, FR-063 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `p-template-literal` and an inline segment `{{ .AgentTemplateName }}`
- **When** both are chained into Worker `at-literal` and it is invoked with `#script:echo-system`
- **Then** the Worker becomes `Ready` and the effective system prompt contains both texts byte for
  byte (no substitution, no include, no error).

#### AC-PROMPT-11 Prompts cannot reference Prompts
*Trace:* FR-061, Q-9 · *Priority:* MVP-should · *Verify:* inspection + automated e2e
- **Given** the Prompt API schema and form
- **When** they are reviewed and an API request with an extra "reference"-like field is sent
- **Then** there is no field to reference another Prompt; the request is rejected or the field
  ignored without effect.

### 5.7 Worker CRUD and fan-out (AC-WORKER)

#### AC-WORKER-01 Create a Worker and fan out to Runtime Agents
*Trace:* UC-7, FR-070, FR-071, FR-075, UI-7, UI-9, inputs §4 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `bob` opens Workers → New
- **When** he enters name `at-fan`, chain `[p-base]`, Models `stub-a`, `stub-b`, `haiku-low`,
  Connection `echo-a-items`, GitRepository `gh-test-ro`, mode `sync`, and saves
- **Then** before saving the form lists `at-fan-stub-a`, `at-fan-stub-b`, `at-fan-haiku-low`;
  exactly one commit is made; within `T_sync` + `T_ready` the Worker status shows one row per
  Runtime Agent, each `Ready` and with its endpoint URLs (AC-INVOKE-13); the cluster contains
  exactly three runtime agent objects with those names and no other runtime agent derived from
  `at-fan`; each answers an agent call using its own Model (`stub-llm` records requests from the
  two stub Runtime Agents with their own `max_tokens`).

#### AC-WORKER-02 Worker name validation
*Trace:* FR-030, inputs §4, UI-7 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `bob`
- **When** he tries names `a`, `w1`, `my-worker-2`, a 40-character valid name (accepted), and
  `My-Worker`, `my_worker`, `-w`, `w-`, `wörker`, `a.b`, `a b`, empty, a 41-character name
  (rejected)
- **Then** accepted names save; rejected names show live validation in the UI and are rejected by
  the API (4xx, no commit) even when the UI is bypassed.

#### AC-WORKER-03 Worker names are unique
*Trace:* FR-030 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-alpha` exists
- **When** `carol` creates another Worker named `at-alpha`
- **Then** it is rejected; no commit.

#### AC-WORKER-04 Names are immutable
*Trace:* FR-032, Q-1 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** `at-alpha`
- **When** `bob` opens it for edit and sends an API update with a changed name
- **Then** the name field is read-only; the API rejects the change.

#### AC-WORKER-05 Runtime Agent name collision
*Trace:* FR-072, UC-7 (5a), Q-1 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** Models `c` and `b-c` and Worker `at-a-b` with Model `c` (Runtime Agent `at-a-b-c`)
- **When** `bob` saves Worker `at-a` with Model `b-c`
- **Then** the save is rejected naming `at-a-b-c`; no commit.

#### AC-WORKER-06 Zero Models: warning, save, no Runtime Agents
*Trace:* UC-8, UC-18 (1a), FR-073, UI-8, UI-17, inputs §4 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 (no invocation panel; endpoint URLs instead).*
- **Given** `bob` fills a new Worker `at-zero` with `hook-main` inbound and no Models
- **When** he clicks Save
- **Then** the warning "No Models selected — this Worker will have no runnable agents." is shown
  with Save anyway / Cancel; Cancel returns to the form with no commit; Save anyway commits; the
  Worker has zero Runtime Agents (none in the cluster); the Worker page shows no endpoint URLs and
  repeats the explanation; an authenticated agent call to `<internal-base>/at-zero-stub-a` returns
  404 at the inbound auth proxy; its webhook URL returns 404 (AC-HOOK-08).

#### AC-WORKER-07 Adding a Model
*Trace:* FR-074, inputs §4 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-beta` with `stub-a`
- **When** `bob` adds `stub-b`
- **Then** one commit; Runtime Agent `at-beta-stub-b` appears and becomes `Ready`; `at-beta-stub-a`
  remains `Ready` throughout and is not recreated.

#### AC-WORKER-08 Removing a Model
*Trace:* FR-074, UC-8 (postcondition) · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-beta` with `stub-a` and `stub-b`
- **When** `bob` removes `stub-b`
- **Then** one commit; after sync `at-beta-stub-b` no longer exists in the cluster or the Worker
  status, its endpoint URLs are no longer shown, and an agent call to its former endpoint URL
  returns 404 at the inbound auth proxy.

#### AC-WORKER-09 Removing all Models
*Trace:* UC-8, FR-073, FR-074 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-beta` with one Model
- **When** `bob` removes it and confirms the warning
- **Then** its Runtime Agent is removed after sync and AC-WORKER-06's zero-Model behaviour holds.

#### AC-WORKER-10 Other edits update all Runtime Agents in one commit
*Trace:* FR-074, FR-022 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-alpha` with two Runtime Agents
- **When** `bob` changes the chain, a Connection and the invocation mode in one save
- **Then** exactly one commit; both Runtime Agents reflect all changes after sync (effective
  system prompt, egress probe, invocation mode shown next to the endpoint URLs and honoured on the
  agent call path, AC-INVOKE-15…17).

#### AC-WORKER-11 Connections and GitRepositories in the Worker form
*Trace:* UI-7, FR-070, FR-097, FR-111 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `bob` edits `at-hook`
- **When** he opens the Connections and GitRepositories pickers
- **Then** Connections show inbound/outbound indicators; GitRepositories are a separate picker
  showing access mode; for `hook-main` selected inbound, the Worker shows its webhook URL.

#### AC-WORKER-12 Stale update is rejected
*Trace:* FR-034, UI-14, Q-16 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** `bob` and `carol` load `at-alpha`
- **When** `bob` saves a change, then `carol` saves a different change
- **Then** `carol` receives 409 and the UI offers reload/diff; only `bob`'s commit exists.

#### AC-WORKER-13 Referential validation
*Trace:* FR-035, UC-7 (7b) · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `bob` has a Worker form open with `at-p-tmp` selected
- **When** `carol` deletes `at-p-tmp` (unreferenced at that time) and `bob` saves; and an API
  request references a non-existent Model
- **Then** both saves are rejected naming the missing object; no commit.

#### AC-WORKER-14 Degraded status
*Trace:* FR-075, FR-134 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** Worker `at-deg` with `stub-a` and Model `at-badmodel` whose Credential is unresolved
- **When** sync completes
- **Then** the Worker status is `Degraded`, with `at-deg-stub-a` `Ready` and `at-deg-at-badmodel`
  `Error` with a reason.

#### AC-WORKER-15 Default harness is the kagent multi-provider harness
*Trace:* FR-070, FR-071, FR-077, UI-7, inputs §13.1 · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-10.*
- **Given** `bob` creates Worker `at-harness` (Models `stub-a`, `haiku-low`) without touching any
  harness setting
- **When** it is saved and synced
- **Then** the Worker page shows the effective harness (the Helm default kagent harness) read-only
  for `bob`; the generated runtime agent objects of both Runtime Agents reference the kagent
  multi-provider harness configured as the Helm default (cluster inspection); both answer agent
  calls.

#### AC-WORKER-16 Harness override is admin-only
*Trace:* FR-077, FR-070, FR-023, UI-7, Q-32, `05` DM-INV-27, §5 matrix (Worker set harness override) · *Priority:* MVP-should · *Verify:* automated e2e
*New 2026-12-10.*
- **Given** `at-harness` (default harness, flags unset) and the Helm-configured `claude` profile
- **When** `bob` sends an update setting the `claude` profile (API) and opens the form (UI); then
  `alice` sets the `claude` profile; then `bob` edits the description of `at-harness` and saves
- **Then** `bob`'s override returns 403 `harnessOverrideAdminOnly` (§2.4) with no commit and the UI
  shows the harness read-only; `alice` is asked to confirm that the Runtime Agents will be
  recreated, then one commit is made and after sync the runtime agent objects reference the
  Claude harness; `bob`'s description edit succeeds and keeps the `claude` profile; an unknown
  profile name is rejected for `alice` as well.

#### AC-WORKER-17 Default-AgentTemplate MCP tools and Skills appear in generated objects, not editable in the console
*Trace:* FR-070, FR-079, §1.4, inputs §13.2 · *Priority:* MVP-must · *Verify:* automated e2e + inspection
*New 2026-12-10.*
- **Given** the fixture default AgentTemplate presets (`stub-mcp` tool `adc_probe_tool`, Skill
  `adc-test-skill`) and Worker `at-harness`
- **When** the harness inspects the generated runtime template objects of each Runtime Agent; calls
  `at-harness-stub-a` with `#script:echo-tools`; reviews the console's OpenAPI document and the
  Worker form; and `bob` and `alice` each send a Worker update containing an extra field that
  adds or removes an MCP tool or Skill
- **Then** each generated runtime template contains the preset MCP tool and Skill entries exactly
  as configured in the Helm values; `stub-llm` records `adc_probe_tool` among the offered tools;
  the console API schema has no field for MCP tools or Skills and the UI offers no control to add,
  remove or edit them; both update requests are rejected with 400 (unknown field) and no commit,
  for admin and user alike.

#### AC-WORKER-18 Default-AgentTemplate presets are shown read-only
*Trace:* FR-079, UI-7 · *Priority:* MVP-should · *Verify:* automated e2e
*New 2026-12-10.*
- **Given** Worker `at-harness`
- **When** `bob` and `alice` open its page
- **Then** both see the preset MCP tool and Skill listed read-only (no edit/remove controls), with
  a note that they are configured by the platform.

#### AC-WORKER-19 Changing the default-AgentTemplate presets needs no console change
*Trace:* FR-079, FR-142, NFR-011 · *Priority:* MVP-should · *Verify:* automated e2e
*New 2026-12-10.*
- **Given** the fixture install and Ready Workers `at-harness`, `at-beta`
- **When** the operator removes Skill `adc-test-skill` from the presets by `helm upgrade`
- **Then** within `T_sync` + `T_ready` the generated runtime templates of all Runtime Agents no
  longer contain the Skill, the Runtime Agents return to `Ready`, and no GitOps commit is
  produced.

### 5.8 Connection and egress (AC-EGRESS)

All probes use Runtime Agents backed by `stub-*` Models (§2.3), driven by agent calls of the test
harness; the HTTP request is made with `curl` through the agent's shell tool (FR-103). `echo-origin`
is cleared before each AC.

#### AC-EGRESS-01 Allowed path and method succeed with an injected credential
*Trace:* FR-090, FR-092, FR-094, NFR-003, inputs §1 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-beta` (Connection `echo-a-items`)
- **When** `at-beta-stub-a` probes `GET /items/42` and `POST /items` (Connection `echo-a-items`)
- **Then** both are allowed; `echo-origin` records each with `Authorization: Bearer <echo-a-token
  canary>`; the tool result and answer received by `stub-llm` contain no canary.

#### AC-EGRESS-02 Disallowed path is denied and logged
*Trace:* FR-091, FR-092, FR-153 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-beta`
- **When** it probes `GET /secret/1` and `GET /itemsX` on `echo-a.test`
- **Then** both are denied (no record at `echo-origin`); Loki has a deny log entry with Worker,
  Runtime Agent, origin and path; the egress-denied metric for `at-beta` increases by 2.

#### AC-EGRESS-03 Disallowed method is denied
*Trace:* FR-092 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-beta` (`echo-a-items` allows `GET /items/**` and `POST /items` only)
- **When** it probes `DELETE /items/42`, `PUT /items/42` and `POST /items/42`
- **Then** all three are denied.

#### AC-EGRESS-04 Disallowed origin is denied
*Trace:* FR-091, NFR-003 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-beta`
- **When** it attempts `GET https://echo-c.test/items/1` (no Connection), a public origin
  (`https://example.com/`), and the Anthropic API origin with a non-inference path
- **Then** all are denied; `echo-origin` records nothing for `echo-c.test`.

#### AC-EGRESS-05 The egress path cannot be bypassed
*Trace:* FR-091, NFR-003 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-beta`
- **When** the stub script makes the Runtime Agent call `echo-a.test` directly (real hostname and
  its IP address, bypassing the agent-visible Connection address) for an otherwise allowed path
- **Then** the request is denied or reaches `echo-origin` only via the egress path with the
  injected credential and egress log entry; there is no unlogged direct request.

#### AC-EGRESS-06 Two Connections to one origin with different credentials per path
*Trace:* FR-093, FR-094, inputs §1 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-alpha` with `echo-a-items` (`/items/**` → `echo-a-token`) and `echo-a-admin`
  (`/admin/**` → `echo-b-token`), both on `https://echo-a.test`
- **When** `at-alpha-stub-a` probes `GET /items/1` and `GET /admin/x`
- **Then** both are allowed; the `/items/1` record carries only `echo-a-token`, the `/admin/x`
  record carries only `echo-b-token`; no record carries both or the wrong one.

#### AC-EGRESS-07 A Worker without the Connection is denied
*Trace:* FR-091, G-5 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-alpha` has `echo-a-admin`; `at-beta` has only `echo-a-items`; `at-nocon` has none
- **When** `at-beta-stub-a` probes `GET /admin/x` (using the same agent-visible address that
  `at-alpha` uses) and `at-nocon-stub-a` probes `GET /items/1`
- **Then** both are denied.

#### AC-EGRESS-08 The agent never sees Connection secrets
*Trace:* FR-094, NFR-001, NFR-003, G-4 · *Priority:* MVP-must · *Verify:* automated e2e + inspection
- **Given** AC-EGRESS-01…07 have run
- **When** the harness (a) canary-scans every request recorded by `stub-llm`, (b) inspects the
  Runtime Agent pods of `at-alpha` and `at-beta` (spec, env, mounted volumes, in-pod files), and
  (c) makes the agent send its own `Authorization: Bearer fake` on an allowed probe
- **Then** (a) and (b) are clean; in (c) `echo-origin` records the injected credential, not
  `fake`.

#### AC-EGRESS-09 Most specific rule wins
*Trace:* FR-092, Q-22 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** Connection `at-echo-spec` with `GET /items/**` → `echo-a-token` and
  `GET /items/special/**` → `echo-c-token`
- **When** a Worker using it probes `GET /items/special/1` and `GET /items/1`
- **Then** the records carry `echo-c-token` and `echo-a-token` respectively.

#### AC-EGRESS-10 Ambiguous overlap across a Worker's Connections is rejected
*Trace:* FR-093 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** `echo-a-items` and `echo-a-overlap` overlap on `GET /items/special/**` with different
  Credentials
- **When** `bob` saves a Worker selecting both
- **Then** the save is rejected naming both Connections and the overlapping rule.

#### AC-EGRESS-11 Malformed or ambiguous rules within a Connection
*Trace:* UC-4 (2a), FR-090 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `alice` edits a Connection
- **When** she saves (a) a path rule `items/**` without leading slash or an invalid glob, (b) an
  invalid method `FETCH`, (c) an origin with a path, (d) two identical path/method rules bound to
  different Credentials
- **Then** each save is rejected with an error naming the rule(s); no commit.

#### AC-EGRESS-12 A Connection must have an effect
*Trace:* UC-4 (2b) · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** `alice`
- **When** she saves a Connection with no egress rules and no webhook
- **Then** it is rejected with "Connection has no effect".

#### AC-EGRESS-13 Connection changes propagate to running Runtime Agents
*Trace:* FR-101 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-beta`'s probe `DELETE /items/42` is denied
- **When** `alice` adds `DELETE /items/**` to `echo-a-items` (without touching `at-beta`)
- **Then** within `T_sync` + `T_ready` the probe is allowed; after she removes the rule again it is
  denied again.

#### AC-EGRESS-14 Removing a Connection from a Worker revokes access
*Trace:* FR-091, FR-074 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-alpha` can reach `/admin/x`
- **When** `bob` removes `echo-a-admin` from `at-alpha`
- **Then** after sync the probe is denied for both Runtime Agents of `at-alpha`.

#### AC-EGRESS-15 Credential injection methods
*Trace:* FR-090 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** Connections binding a Credential as `Authorization: Bearer`, as a custom header
  `X-Api-Key`, and as basic auth
- **When** each is probed
- **Then** `echo-origin` receives the correctly formatted header for each.

### 5.9 GitRepository (AC-GITREPO)

#### AC-GITREPO-01 Admin creates GitRepositories for each access mode
*Trace:* UC-5, FR-110, FR-120 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `alice` opens GitRepositories → New and the Git provider Connector
- **When** she creates `ro-api`, `ro-git` and `rw-branch` GitRepositories for
  `adc-acceptance-fixture` (remote URL, default branch, Credential)
- **Then** each is committed and `Ready`; the derived egress rules are displayed and cannot be
  edited by hand; each is selectable in the Worker GitRepositories picker.

#### AC-GITREPO-02 Remote URL must match the provider origin
*Trace:* UC-5 (2a) · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** a GitHub Git provider GitRepository form
- **When** `alice` enters `https://gitlab.example.com/x/y.git`
- **Then** a validation error is shown; no commit.

#### AC-GITREPO-03 Clone instructions in the effective system prompt
*Trace:* FR-063, FR-102, FR-112, UI-7, inputs §11 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** Worker `at-git` with chain `[p-base]` and GitRepository `gh-test-ro`
- **When** `at-git-stub-a` is invoked with `#script:echo-system`, and `bob` opens the preview
- **Then** the effective system prompt contains, after the chain, a system-generated section that
  names the remote URL and default branch of `gh-test-ro` and instructs to clone if absent,
  otherwise fetch/reset to the default branch, before working; the preview shows this section
  annotated "system-generated" with no edit/remove controls. For Worker `at-gitapi` (`gh-test-api`,
  `ro-api`) the generated text lists the API base URL and allowed paths and contains **no** clone
  instructions (FR-112, FR-102).

#### AC-GITREPO-04 Instructions follow the GitRepository list
*Trace:* FR-112, FR-074 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-git` with `gh-test-ro`
- **When** `bob` adds `gh-test-rw`, then removes `gh-test-ro`
- **Then** after each sync the effective system prompt contains exactly one instruction block per
  attached GitRepository.

#### AC-GITREPO-05 ro-git: clone/fetch allowed, push denied
*Trace:* FR-110, FR-112, FR-094 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-git` with `gh-test-ro` (private repo)
- **When** the stub scripts `#script:git clone gh-test-ro`, then `#script:git push gh-test-ro
  kagent/at-git/x`
- **Then** the clone succeeds and the HEAD SHA reported equals GitHub's `main` SHA; the push is
  denied (no branch created on GitHub; deny logged).

#### AC-GITREPO-06 rw-branch: push to the Worker's own branch
*Trace:* FR-110, FR-113, inputs §9, inputs §13.9 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-git` with `gh-test-rw`
- **When** the stub scripts a clone and a push of a new branch
  `kagent/at-git/stub-a/t-<run-id>`
- **Then** the branch exists on GitHub with the pushed commit (the convention itself is
  AC-GITREPO-12).

#### AC-GITREPO-07 rw-branch: other branches are protected
Withdrawn (2026-12-10: the console does not enforce branch names; enforcement is the admin's
responsibility via branch protection / token scope, inputs §13.9, FR-113. Replaced by the
reminder AC-GITREPO-11 and the convention AC-GITREPO-12.)

#### AC-GITREPO-08 ro-api: provider API only, scoped to the repository
*Trace:* FR-110 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** Worker `at-gitapi` with `gh-test-api`
- **When** it probes `GET /repos/<org>/adc-acceptance-fixture/contents/README.md`,
  `PUT …/contents/x.txt`, `GET /repos/<org>/adc-acceptance-other`, and a git clone
- **Then** only the first is allowed; the others are denied.

#### AC-GITREPO-09 The git token never reaches the agent
*Trace:* FR-094, FR-112 · *Priority:* MVP-must · *Verify:* automated e2e + inspection
- **Given** AC-GITREPO-05/06 ran
- **When** the harness inspects the agent's git configuration, remote URLs and credential helper
  output in the pod, and canary-scans `stub-llm` records
- **Then** no GitHub token is present.

#### AC-GITREPO-10 Up-to-date clone with a real Model
*Trace:* FR-112, inputs §11 · *Priority:* MVP-should · *Verify:* automated e2e (retry ×3) / manual
- **Given** `at-real` with `gh-test-ro`; the harness pushes a new commit to `main` of the fixture
  repo
- **When** `at-real-haiku-high` is asked "What is the full SHA of the latest commit on the default
  branch of the repository you were told to clone?"
- **Then** the answer contains the new SHA.

#### AC-GITREPO-11 rw-branch form reminds the admin to protect branches
*Trace:* UC-5 (step 3), FR-113, UI-18, Q-14, inputs §13.9 · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-10.*
- **Given** `alice` opens GitRepositories → New (and the Git provider Connector) and edits
  `gh-test-ro`
- **When** she selects access mode `rw-branch`, then `ro-git`, then `ro-api`
- **Then** for `rw-branch` the form shows a reminder to configure branch protection rules in the
  repository and/or scope the token, stating that the console does not enforce branch names; the
  reminder is not shown for `ro-git`/`ro-api`; saving does not require any acknowledgement and the
  console makes no change to the repository's branch rules (GitHub ruleset unchanged).

#### AC-GITREPO-12 Generated instructions state the `kagent/<worker-name>/` branch convention
*Trace:* FR-110, FR-112, FR-113, inputs §9, inputs §13.9 · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-10.*
- **Given** Worker `at-git2` with Models `stub-a`, `stub-b` and GitRepositories `gh-test-rw` and
  `gh-test-ro`
- **When** each Runtime Agent is called with `#script:echo-system`
- **Then** the `gh-test-rw` section of each effective system prompt instructs the agent to create
  and push branches only under `kagent/at-git2/` and never to the default branch (proposed detail,
  MVP-should: prefix `kagent/at-git2/<model-name>/`, so the two Runtime Agents get different
  prefixes); the `gh-test-ro` section states the repository is read-only; the console shows the
  convention as system-generated, read-only text in the preview.

#### AC-GITREPO-13 Agents can use `git` and `curl`
*Trace:* FR-103, FR-102, FR-112, Q-24, inputs §13.4, `06` GAP-27 · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-10.*
- **Given** Worker `at-tools` on the default kagent harness with Model `stub-a`, GitRepository
  `gh-test-ro` and Connection `echo-a-items`
- **When** one agent call runs the scripted tool-use sequence `#script:sh git --version`,
  `#script:sh curl --version`, `#script:git clone gh-test-ro`, `#script:http GET echo-a-items
  /items/5`
- **Then** `stub-llm` records tool results showing exit code 0 for both version commands, a
  successful clone whose `HEAD` SHA equals GitHub's `main` SHA, and status 200 for the `curl`
  request; `echo-origin` recorded `GET /items/5` with the injected `echo-a-token`; GitHub served the
  clone through the egress path (egress log). (If the stock harness image lacks `curl`, the AC is
  met only with the fallback of `00` §13.4 in place; I-3.)

### 5.10 Inbound webhook (AC-HOOK)

Webhooks are configured in the console and received, verified and forwarded by the **inbound auth
proxy** (→ agentgateway → Runtime Agent); the console UI/API is not on the request path (FR-095,
FR-104). Status codes below are those returned by the proxy.

#### AC-HOOK-01 Valid signature starts an async run
*Trace:* UC-10, FR-095, FR-098, FR-099, FR-089, inputs §5 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 (proxy; no console invocation list or audit).*
- **Given** `at-hook` (Models `stub-a`, `stub-b`) selects `hook-main` inbound and `hook-sender`
  holds the generated secret
- **When** `hook-sender` sends a valid signed payload with a unique delivery id to the Worker's
  webhook URL
- **Then** the inbound auth proxy responds 202 with the runtime's task ID; `stub-llm` receives a
  request from a Runtime Agent of `at-hook` whose input contains the delivery id; the proxy's log
  entry and trace carry identity `webhook:hook-main`; the proxy's webhook metric with outcome
  `accepted` increases; the console records nothing about the delivery (no commit, no audit
  entry).

#### AC-HOOK-02 Wrong secret → 401, no run
*Trace:* UC-10 (3b), FR-098, NFR-005 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-hook`
- **When** `hook-sender` sends a payload signed with a wrong secret
- **Then** 401; `stub-llm` receives nothing from `at-hook` within 60 s; the failure is logged and
  counted by the inbound auth proxy.

#### AC-HOOK-03 Missing signature → 401, no run
*Trace:* UC-10 (3b), FR-095 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-hook`
- **When** `hook-sender` sends a payload without signature header
- **Then** 401; no run (as AC-HOOK-02).

#### AC-HOOK-04 Tampered body → 401, no run
*Trace:* FR-098 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-hook`
- **When** `hook-sender` sends a body modified after signing
- **Then** 401; no run.

#### AC-HOOK-05 Webhook ID = Worker name
*Trace:* FR-096, FR-097, inputs §5 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-hook` and `at-hook2` both select `hook-main` inbound
- **When** the URLs shown on `hook-main` and on each Worker are read and a valid request is sent
  to each
- **Then** each Worker has its own URL with its name as Webhook ID; each request starts a run only
  on its own Worker.

#### AC-HOOK-06 Helm default Webhook ID
*Trace:* FR-096, inputs §5, inputs §7 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** Helm value default Webhook ID `adc-default`; Worker `at-hookd` selects `hook-default`
  inbound
- **When** the shown URL is read and a valid request is sent
- **Then** the URL uses `adc-default` as Webhook ID and the run starts on `at-hookd`.

#### AC-HOOK-07 Helm default Webhook ID is unambiguous
*Trace:* FR-096, Q-11 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** `at-hookd` uses `hook-default` inbound
- **When** `bob` saves another Worker selecting `hook-default` inbound
- **Then** the save is rejected explaining that the default Webhook ID is already used.

#### AC-HOOK-08 Unknown targets → 404, no run
*Trace:* UC-10 (3a), FR-073, UC-13 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** valid signatures
- **When** requests target an unknown Webhook ID, an unknown Connection, `at-zero` (zero Models)
  and a deleted Worker
- **Then** each returns 404; no run. (That 404 for unknown targets vs 401 for a bad signature on a
  known target reveals which Webhook IDs exist is accepted, inputs §13.10; AC-HOOK-17.)

#### AC-HOOK-09 Oversize payload → 413
*Trace:* UC-10 (3c), Q-12 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** `at-hook`
- **When** `hook-sender` sends a validly signed 1 MiB + 1 byte payload
- **Then** 413; no run.

#### AC-HOOK-10 Runtime Agent unavailable → 503
*Trace:* UC-10 (3d) · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** `at-hook`'s inbound Runtime Agent is not Ready (harness scales it down via the
  runtime)
- **When** a valid request is sent
- **Then** 503; after recovery the same request returns 202.

#### AC-HOOK-11 Failed verifications are rate-limited
*Trace:* NFR-005 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** `hook-sender` in `burst` mode from one source
- **When** it sends 15 wrongly signed requests within one minute, then one valid request
- **Then** after the 10th failure further requests receive 429 (or equivalent) from the inbound
  auth proxy until the window passes; failures are logged by the proxy.

#### AC-HOOK-12 Static shared-secret header mode
*Trace:* FR-098, Q-12 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** a Connection configured for secret-in-header verification
- **When** `hook-sender` sends the correct and a wrong header value
- **Then** 202 and 401 respectively.

#### AC-HOOK-13 Inbound target Runtime Agent
*Trace:* FR-099, UC-10 (step 3), Q-11 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** `at-hook` lists Models `stub-a`, `stub-b` in that order
- **When** a valid webhook arrives
- **Then** exactly one invocation runs, on `at-hook-stub-a`.

#### AC-HOOK-14 Webhook configuration reloads without restart
*Trace:* FR-100, inputs §5 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** the inbound auth proxy pods are recorded (UIDs, restart counts)
- **When** `bob` adds `hook-main` inbound to a new Worker `at-hook3`, and `alice` regenerates the
  `hook-main` secret
- **Then** within `T_reload` the new endpoint accepts valid requests and the new secret is
  enforced; pod UIDs and restart counts are unchanged.

#### AC-HOOK-15 Webhook runs are async regardless of Worker mode
*Trace:* FR-089, FR-099, NFR-044 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 (no console result retrieval).*
- **Given** `at-hook` (mode `sync`) and the stub script `#script:delay 30`
- **When** a valid webhook is sent
- **Then** 202 is returned in under 2 s with a task ID; the run completes afterwards (`stub-llm`
  records the completed request; the trace of the delivery shows the Runtime Agent span ending
  successfully).

#### AC-HOOK-16 Verification is done by the inbound auth proxy, not the console
*Trace:* FR-095, FR-098, FR-104, NFR-031, inputs §13.6 · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-10.*
- **Given** the console's UI/API workload is scaled to zero (inbound auth proxy untouched)
- **When** `hook-sender` sends a valid and a wrongly signed request to `at-hook`'s webhook URL, and
  separately a validly signed request to the same path on the console's own URL
- **Then** the proxy answers 202 and 401 respectively and the valid one runs; the request to the
  console URL is not processed as a webhook (404, or no response while scaled down; after restore
  still 404); the console's logs and traces contain no webhook request.

#### AC-HOOK-17 Unknown Webhook ID → 404, bad signature on a known ID → 401 (accepted)
*Trace:* UC-10 (3a, 3b), FR-098, Q-25, inputs §13.10 · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-10 (I-8 resolved).*
- **Given** `at-hook` (known Webhook ID) and an unused ID `at-nohook`
- **When** `hook-sender` sends a wrongly signed request to each
- **Then** the known ID returns 401 and the unknown ID returns 404; neither starts a run.

### 5.11 Agent endpoints and invocation modes, outside the console (AC-INVOKE)

*Revised 2026-12-10.* The console is purely for setup and does not invoke agents or keep
invocation history (inputs §13.6). AC-INVOKE-01…11 (console invocation) are withdrawn. The area now
verifies the endpoint URLs the console shows (inputs §13.7) and, through agent calls made by the
test harness as an external caller (§2.3), that the configuration the console generates makes the
inbound auth proxy → agentgateway → Runtime Agent path work in each invocation mode.

#### AC-INVOKE-01 sync
Withdrawn (2026-12-10: no console invocation, FR-081/FR-084 withdrawn. Replaced by AC-INVOKE-15.)

#### AC-INVOKE-02 sync timeout
Withdrawn (2026-12-10: no console sync request, FR-081 withdrawn; timeouts belong to the
proxy/runtime path, Q-30.)

#### AC-INVOKE-03 sync-streaming
Withdrawn (2026-12-10: the console relays no streams, FR-082 withdrawn. Replaced by AC-INVOKE-17.)

#### AC-INVOKE-04 Streaming cancel
Withdrawn (2026-12-10: no console invocation panel, FR-082 withdrawn.)

#### AC-INVOKE-05 async
Withdrawn (2026-12-10: no console invocation or history, FR-083 withdrawn. Replaced by
AC-INVOKE-16.)

#### AC-INVOKE-06 async failure
Withdrawn (2026-12-10: FR-083 withdrawn. Failure reporting through the runtime is part of
AC-INVOKE-16.)

#### AC-INVOKE-07 API may request async for any Worker
Withdrawn (2026-12-10: no console invocation API, FR-084 withdrawn. Replaced by AC-INVOKE-19.)

#### AC-INVOKE-08 Not-ready Runtime Agent
Withdrawn (2026-12-10: no invoke panel. The not-ready display of the endpoint URL is part of
AC-INVOKE-13, UC-18 1c.)

#### AC-INVOKE-09 Egress denial during an invocation is visible
Withdrawn (2026-12-10: no console invocation result. The telemetry part is AC-OBS-03.)

#### AC-INVOKE-10 Concurrency limit
Withdrawn (2026-12-10: FR-086 withdrawn; enforced by the proxy/runtime. Replaced by
AC-INVOKE-20.)

#### AC-INVOKE-11 Dropped stream
Withdrawn (2026-12-10: the console relays no streams.)

#### AC-INVOKE-12 The console keeps no invocation record
*Trace:* FR-130, FR-154, FR-160, UI-1, Q-17, inputs §13.6 · *Priority:* MVP-must · *Verify:* automated e2e + inspection
*Revised 2026-12-10 (was "Invocation results are not stored in git"; promoted to MVP-must).*
- **Given** the agent calls of AC-INVOKE-15…17 and the webhook deliveries of AC-HOOK-01 ran
- **When** the GitOps repo log for the test window, the console audit stream, the console's
  OpenAPI document and the UI are inspected
- **Then** no commit and no console audit entry was caused by agent calls or webhooks; the API
  has no invoke, chat or invocation-history endpoint; the UI has no invoke/chat panel and no
  Activity/Invocations section.

#### AC-INVOKE-13 Worker page shows internal and external endpoint URLs per Runtime Agent
*Trace:* UC-18, UC-7 (postcondition), FR-078, FR-087, UI-17, inputs §13.7, §5 matrix (Worker view endpoint URLs) · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-10.*
- **Given** the fixture base URLs (§2.4), `at-alpha` (mode `sync`, two Ready Runtime Agents) and
  `at-locked` (adminEdit set); and a Runtime Agent that is not yet `Ready` (new Worker `at-new`,
  observed during initial deployment)
- **When** `bob` and `alice` open each Worker page and get each Worker via the API
- **Then** for each Runtime Agent the page lists readiness, the internal URL
  `https://agents-int.adc.test/agent/<worker>-<model>` and the external URL
  `https://agents.adc.test/agent/<worker>-<model>` (e.g. `…/agent/at-alpha-stub-b`), each with a
  copy button that copies exactly that string, and the Worker's invocation mode; the API returns
  the same URLs; `bob` sees them for `at-locked` too; for `at-new` the URLs are shown together with
  the status reason until it is `Ready` (UC-18 1c).

#### AC-INVOKE-14 Endpoint URLs are composed from the Helm base URLs
*Trace:* FR-087, FR-141, UC-18, inputs §13.7 · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-10.*
- **Given** a `helm upgrade` that sets the external agent base URL to
  `https://api.example.com/agent` (internal base URL unchanged); Model `haiku-low` exists
- **When** `bob` creates Worker `review` with Model `haiku-low` and opens it
- **Then** the external endpoint URL shown (UI and API) is exactly
  `https://api.example.com/agent/review-haiku-low` and the internal one is
  `https://agents-int.adc.test/agent/review-haiku-low`; the URLs of existing Workers reflect the
  new external base URL without any commit; after restoring the fixture value they revert.

#### AC-INVOKE-15 sync call through the inbound auth proxy reaches the Runtime Agent
*Trace:* FR-087, FR-088, FR-089, UC-18 (step 3), G-1, inputs §13.6 · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-10 (replaces AC-INVOKE-01).*
- **Given** `at-alpha` (mode `sync`) with Ready Runtime Agents `at-alpha-stub-a`, `at-alpha-stub-b`
- **When** `a2a-caller` (not the console) sends `SendMessage` with `#script:answer SYNC-OK` to the
  internal endpoint URL of `at-alpha-stub-b` shown by the console, with the test caller credential
- **Then** the response contains the complete answer `SYNC-OK`; `stub-llm` records the request
  from `at-alpha-stub-b` and none from `at-alpha-stub-a`; the trace of the call contains spans of
  the inbound auth proxy, agentgateway and the Runtime Agent; the console's request log/trace
  shows no request during the call; the agent card at `<endpoint URL>/.well-known/agent-card.json`
  is served through the same path.

#### AC-INVOKE-16 async call through the inbound auth proxy
*Trace:* FR-087, FR-088, FR-089, inputs §4, inputs §13.6 · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-10 (replaces AC-INVOKE-05/06).*
- **Given** `at-async` (mode `async`)
- **When** `a2a-caller` sends `SendMessage` (return immediately) with `#script:delay 30` then
  `#script:answer ASYNC-OK`, polls `GetTask` through the same endpoint URL; and repeats with
  `#script:fail`
- **Then** a task ID is returned in under 2 s; the task progresses to completed and `GetTask`
  returns `ASYNC-OK`; the `#script:fail` task ends in a failed state with a reason; all requests
  pass the inbound auth proxy and agentgateway (traces).

#### AC-INVOKE-17 sync-streaming call through the inbound auth proxy
*Trace:* FR-087, FR-088, FR-089, inputs §4, inputs §13.6, `06` GAP-30 · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-10 (replaces AC-INVOKE-03).*
- **Given** `at-stream` (mode `sync-streaming`)
- **When** `a2a-caller` sends `SendStreamingMessage` with `#script:stream 10 500`
- **Then** an SSE stream is received whose events arrive spread over ≥ 4 s (not buffered into one
  burst by the proxy or agentgateway) and which ends with a final event carrying the scripted
  answer. (Streamed "thinking" events are not asserted: the kagent harness does not emit them,
  `06` GAP-16.)

#### AC-INVOKE-18 Unauthenticated callers are rejected by the inbound auth proxy
*Trace:* FR-088, FR-001, NFR-004, Q-31, inputs §13.6 · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-10.*
- **Given** Ready `at-beta-stub-a`
- **When** `a2a-caller` calls its internal and external endpoint URLs (a) without any credential,
  (b) with an invalid/expired credential, (c) without credential but with a forged caller-identity
  header or JWT; and (d) with a valid credential to `<internal-base>/at-unknown-stub-a`
- **Then** (a)–(c) are rejected by the proxy with the status of §2.4, `stub-llm` receives nothing
  and no Runtime Agent span exists for them, and the proxy logs and counts each rejection; (d)
  returns 404.

#### AC-INVOKE-19 Async calls are accepted for any invocation mode
*Trace:* FR-089, Q-10 · *Priority:* MVP-should · *Verify:* automated e2e
*New 2026-12-10 (replaces AC-INVOKE-07).*
- **Given** `at-alpha` (mode `sync`)
- **When** `a2a-caller` sends `SendMessage` with return-immediately
- **Then** a task ID is returned and the result is retrievable with `GetTask`.

#### AC-INVOKE-20 Concurrency limit on the call path
*Trace:* FR-070, FR-089, Q-10, `06` GAP-10 · *Priority:* MVP-should · *Verify:* automated e2e
*New 2026-12-10 (replaces AC-INVOKE-10).*
- **Given** a Worker with maximum concurrency 1
- **When** two sync calls with `#script:delay 20` overlap
- **Then** the second is rejected with 429 by the call path (proxy/agentgateway) and `stub-llm`
  receives only one request during the overlap.

#### AC-INVOKE-21 The inbound auth proxy cannot be bypassed
*Trace:* FR-088, NFR-003, `06` I-06-13 · *Priority:* MVP-should · *Verify:* automated e2e
*New 2026-12-10.*
- **Given** a test pod in a non-platform namespace
- **When** it sends A2A requests directly to the agentgateway ingress Gateway `adc-ingress` (behind the proxy, `06` §6.1) and to the runtime's A2A
  listener for `at-beta-stub-a`, with a forged identity header
- **Then** the connections are refused or rejected and `stub-llm` receives nothing.

#### AC-INVOKE-22 External base URL behaviour for direct agent calls
*Trace:* FR-088, Q-31, I-17 · *Priority:* MVP-should · *Verify:* automated e2e
*New 2026-12-10.*
- **Given** the external base URL and the Q-31 decision (proposed: on the external base URL only
  webhook routes are accepted until an external caller-auth method is decided)
- **When** `a2a-caller` outside the cluster calls `at-beta-stub-a`'s external endpoint URL with
  every credential form the proxy supports
- **Then** the behaviour matches the Q-31 decision (proposed: rejected, `stub-llm` receives
  nothing), while webhooks on the same external base keep working (AC-HOOK-01).

#### AC-INVOKE-23 Missing external base URL is omitted with a hint
*Trace:* UC-18 (1b), FR-141, FR-078, UI-17, I-16 · *Priority:* MVP-should · *Verify:* automated e2e
*New 2026-12-10; revised 2026-12-10 (I-16: the external base URL is optional, the internal one
mandatory).*
- **Given** an install variant without an external agent base URL (external agent access disabled,
  `04` D-Q-21) and with an explicit webhook external URL
- **When** `bob` opens `at-alpha` and gets it via the API
- **Then** only the internal URLs are shown (UI and API), with a hint that the admin has not
  configured the external base URL; the console starts normally; webhooks to `at-hook` on the
  configured webhook external URL still return 202 (AC-HOOK-01).

### 5.12 GitOps storage and status (AC-GITOPS)

#### AC-GITOPS-01 One commit per change, with the acting user's identity
*Trace:* FR-131, FR-004, NFR-050, inputs §6, G-3 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** the GitOps repo HEAD is recorded before each mutating action of the automated suite
  (create/update/delete of every kind, flag changes, Worker saves with three Models)
- **When** each action succeeds
- **Then** exactly one new commit exists per action; its message names the action, the object
  kind/name and the actor's IdP subject (proposed format
  `<verb> <kind>/<name> by <idp-subject>` plus trailer `Console-Actor: <idp-subject>`, Q-15); a
  failed or denied action adds no commit.

#### AC-GITOPS-02 Status progression
*Trace:* FR-134, UI-9, §8, Q-16 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `bob` saves a new Worker `at-status`
- **When** its status is polled every second
- **Then** it moves through `Committed` → `Syncing` → `Synced` → `Ready` (states may be skipped
  only if shorter than the poll interval, but never reversed); the status shows the commit SHA
  equal to the GitOps repo HEAD of that change and the ArgoCD sync revision; the UI shows the same
  badge, a commit link and last sync time.

#### AC-GITOPS-03 Every kind shows GitOps status
*Trace:* FR-134, UI-9 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** fixtures of all six kinds
- **When** each is fetched via API and shown in its list
- **Then** each has a state badge, commit SHA and last sync time.

#### AC-GITOPS-04 ArgoCD unavailable
*Trace:* FR-133, FR-134 · *Priority:* MVP-must · *Verify:* automated e2e (fault injection)
- **Given** ArgoCD's application controller is scaled to zero
- **When** `bob` edits `at-beta`'s chain
- **Then** the save succeeds with one commit; the status stays `Committed`/`Syncing` (never
  `Synced`/`Ready` for the new revision; `Error/SyncTimeout` once `gitops.syncTimeout` elapses)
  and the cluster is unchanged; after ArgoCD is restored the
  object reaches `Ready` for that revision without user action.

#### AC-GITOPS-05 GitOps repo unavailable at runtime
*Trace:* FR-130, FR-131, UC-2 (5a) · *Priority:* MVP-must · *Verify:* automated e2e (fault injection)
- **Given** a running console; the harness blocks network access to the git host (or revokes the
  git credential)
- **When** `bob` saves a Prompt and `alice` creates a Credential with a value
- **Then** both saves fail with 503 `gitUnavailable` (`04` §6.4) naming the GitOps repo as unavailable; no secret/ESO entry
  is left for the Credential; no object appears changed; a failure audit entry exists; existing
  Runtime Agents keep working; after access is restored, the same saves succeed.

#### AC-GITOPS-06 Concurrent out-of-band commits are not overwritten
*Trace:* FR-135, FR-131 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** the harness pushes a commit to the GitOps repo just before `bob` saves
- **When** the console pushes
- **Then** the harness commit remains in history (no force push); the console's change is applied
  on top or rejected with a retryable error.

#### AC-GITOPS-07 Out-of-band changes are picked up
*Trace:* FR-135 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** the harness edits `p-base`'s text (in the `spec.yaml` key of its ConfigMap) directly in
  the GitOps repo
- **When** the console refreshes
- **Then** `p-base` shows the new text and the change history shows the out-of-band commit.

#### AC-GITOPS-08 No other persistent store
*Trace:* FR-130, NFR-030 · *Priority:* MVP-must · *Verify:* inspection + automated e2e
- **Given** the installed release
- **When** its workloads are inspected and all console pods are deleted
- **Then** the release has no PersistentVolumeClaims or databases of its own; after restart every
  object is identical (see AC-NFR-08).

#### AC-GITOPS-09 Configuration lives in Helm values
*Trace:* FR-130, inputs §6 · *Priority:* MVP-should · *Verify:* inspection
- **Given** the GitOps repo and the values file
- **When** they are compared
- **Then** installation configuration (e.g., default Webhook ID, agent base URLs, default harness,
  default-AgentTemplate presets, reasoning flag) appears only in the values file, not in the GitOps
  repo.

#### AC-GITOPS-10 Console objects are stored in git as labelled and annotated ConfigMaps
*Trace:* FR-130, FR-136, ADR-001, inputs §6, inputs §13.11 · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-10.*
- **Given** fixtures of all six kinds created through the console
- **When** the harness parses every file under the console path of the GitOps repo
- **Then** each object is one file `<kind-plural>/<name>.yaml` containing exactly one
  `apiVersion: v1`, `kind: ConfigMap` named `<kind>.<name>` in the objects namespace, carrying the
  console kind in the annotation and the managed/kind/name labels, the schema-version annotation,
  and a single data key `spec.yaml` holding the object's fields, flags and associations (envelope
  per §2.4 / `05` §2.0; the exact keys are a test parameter, the ConfigMap-with-kind-annotation
  shape is decided); no file contains `uid`, `resourceVersion`, `managedFields` or status.

#### AC-GITOPS-11 The cluster holds the same ConfigMaps
*Trace:* FR-130, FR-133, FR-135, inputs §13.11 · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-10.*
- **Given** AC-GITOPS-10 and the objects synced by ArgoCD
- **When** the harness lists ConfigMaps in the objects namespace with the managed label
- **Then** there is exactly one ConfigMap per console object, with `data` and the console labels
  and annotations identical to the git file; deleting a console object in the console removes the
  ConfigMap after sync; no console object exists in the cluster as any other kind.

#### AC-GITOPS-12 Status lives in status ConfigMaps, never in git
*Trace:* FR-134, FR-130, §8, `05` §2.4 · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-10.*
- **Given** the full suite has run
- **When** the harness inspects the status namespace (`adc-status`, test parameter) and the whole
  GitOps history (`git log --all -p`)
- **Then** each console object has a status ConfigMap in the status namespace whose content
  matches the status shown by the API; no commit ever contained status data or a status ConfigMap;
  the object ConfigMaps are never modified for status (their `data` changes only with commits);
  the status namespace is not managed by ArgoCD; deleting a status ConfigMap causes it to be
  recreated without any commit.

#### AC-GITOPS-13 Out-of-band cluster edits of console ConfigMaps are blocked
*Trace:* FR-005, FR-135, `05` §2.5 · *Priority:* MVP-should · *Verify:* automated e2e
*New 2026-12-10.*
- **Given** a cluster user with ordinary write rights in the objects namespace (not ArgoCD, not
  break-glass)
- **When** it edits `worker.at-alpha` with `kubectl`, creates an unlabelled ConfigMap there, and
  removes the managed label from `prompt.p-base`
- **Then** each request is denied by admission; the objects are unchanged.

### 5.13 Deletion and reference protection (AC-DEL)

#### AC-DEL-01 Delete a Worker
*Trace:* UC-13, FR-076, UI-15 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-hook` with two Runtime Agents and an inbound webhook
- **When** `bob` clicks Delete
- **Then** the confirmation lists both Runtime Agents and the webhook URL; after confirming,
  exactly one commit removes the Worker; after sync both Runtime Agents and their inbound routes
  are gone from the cluster, the webhook URL and both endpoint URLs return 404 at the inbound auth
  proxy, and the referenced Prompt, Models and Connection are unchanged.

#### AC-DEL-02 Delete a Worker with in-flight agent tasks
*Trace:* UC-13 (2a) · *Priority:* MVP-should · *Verify:* automated e2e
*Revised 2026-12-10 (the task is started by the test harness, not the console).*
- **Given** an async agent call to `at-del` (`#script:delay 60`) is running
- **When** `bob` deletes `at-del`
- **Then** the dialog warns that in-flight agent tasks may be terminated; deletion proceeds.

#### AC-DEL-03 Referenced resources cannot be deleted
*Trace:* FR-031, FR-045, UI-15, Q-8 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** referenced fixtures: Prompt `p-base`, Model `stub-a`, Connection `echo-a-items`,
  webhook-only Connection `hook-main`, GitRepository `gh-test-ro`, Credential `echo-a-token`
- **When** `alice` deletes each (API and UI)
- **Then** each is refused (status per §2.4) with the list of referencing objects; the UI dialog
  shows the same list; nothing is committed.

#### AC-DEL-04 Unreferenced resources can be deleted
*Trace:* FR-031 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** disposable copies of each referenceable kind, referenced by one Worker
- **When** the reference is removed and the resource is deleted
- **Then** deletion succeeds with one commit and the resource disappears from all pickers.

#### AC-DEL-05 Deleting a console-managed Credential removes its value
*Trace:* FR-045, Q-8 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** unreferenced console-managed Credential `at-cred`
- **When** `alice` deletes it
- **Then** the secret/ESO entry no longer exists.

### 5.14 Connector catalog (AC-CAT)

Where a live instance is listed in §3.1/§3.4 it is used. For SonarQube, Nexus and the
Kubernetes API, the automated AC uses `echo-origin` in impersonation mode as the origin (verifies
the generated rules); a manual smoke run against a real instance is part of the MVP sign-off.

#### AC-CAT-01 Catalog gallery and instantiation
*Trace:* FR-120, FR-121, UC-4, UI-13, UI-1 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `alice` opens the Connector catalog
- **When** she reviews it and instantiates "CI/CD — GitHub Actions"
- **Then** all ten Connectors of spec §4.11 are listed with variants and MVP targets; the form is
  pre-filled with origin, path/method rules and Credential slots; she supplies parameters and
  binds Credentials (references to secret/ESO); the saved Connection records the template id and
  variant.

#### AC-CAT-02 Git provider — GitHub ro-api
*Trace:* FR-110, FR-120, inputs §9 · *Priority:* MVP-must · *Verify:* automated e2e
- See AC-GITREPO-08 (instantiated from the catalog).

#### AC-CAT-03 Git provider — GitHub ro-git
*Trace:* FR-110, FR-120, inputs §9 · *Priority:* MVP-must · *Verify:* automated e2e
- See AC-GITREPO-05 (instantiated from the catalog).

#### AC-CAT-04 Git provider — GitHub rw-branch with branch-create
*Trace:* FR-110, FR-113, FR-120, inputs §9 · *Priority:* MVP-must · *Verify:* automated e2e
- See AC-GITREPO-06 (instantiated from the catalog); the pushed branch is newly created by the
  agent.

#### AC-CAT-05 CI/CD — GitHub Actions
*Trace:* FR-120, inputs §9 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** Connections from both variants (read-only; read-only + trigger) for
  `adc-acceptance-fixture`
- **When** a Worker probes `GET /repos/<org>/adc-acceptance-fixture/actions/runs`, `POST
  …/actions/workflows/noop.yml/dispatches` (trigger variant), and `GET
  /repos/<org>/adc-acceptance-other/actions/runs`
- **Then** listing runs succeeds; the dispatch creates a workflow run on GitHub; the other repo is
  denied. The read-only vs. trigger distinction is explicitly **not** asserted (not enforced for
  now).

#### AC-CAT-06 Kubernetes cluster — EKS read-only, no secrets
*Trace:* FR-120, inputs §9 · *Priority:* MVP-must · *Verify:* automated e2e (impersonation) + manual (EKS)
- **Given** a Connection from the Kubernetes Connector (namespaces `team-a`)
- **When** a Worker probes `GET /api/v1/namespaces/team-a/pods`, `GET /apis/apps/v1/namespaces/
  team-a/deployments`, `GET /api/v1/namespaces/team-a/secrets`, `GET /api/v1/secrets`,
  `GET /api/v1/namespaces/team-a/secrets?watch=true`, `POST`/`PATCH`/`DELETE` on pods
- **Then** the two reads succeed; every Secret read and every write is denied; in the manual EKS
  run additionally `kubectl auth can-i get secrets` for the bound identity answers `no`.

#### AC-CAT-07 Issues — GitHub Issues read-only
*Trace:* FR-120, inputs §9 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** a Connection from the Issues Connector for `adc-acceptance-fixture`
- **When** a Worker probes `GET …/issues`, `GET …/issues/1/comments`, `POST …/issues`, `POST
  …/issues/1/comments`, `POST /graphql`
- **Then** the GETs succeed; all POSTs are denied; GitHub shows no new issue or comment.

#### AC-CAT-08 Observability — Loki + Tempo + Thanos + Alertmanager
*Trace:* FR-120, inputs §9, Q-22 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** one Connection from the Observability Connector pointing at the test environment's
  Loki, Tempo, Thanos and Alertmanager
- **When** a Worker probes Loki `GET /loki/api/v1/query_range`, Tempo `GET /api/traces/<id>`,
  Thanos `GET /api/v1/query`, Alertmanager `GET /api/v2/alerts`, and Loki `POST
  /loki/api/v1/push`, Alertmanager `POST /api/v2/silences`, Thanos remote-write `POST`
- **Then** all reads succeed with real data; all writes are denied.

#### AC-CAT-09 Elasticsearch — per-key Connections, per-index r/w
*Trace:* FR-120, inputs §9 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** Connection `es-mem-alpha-rw` (API key scoped to `mem-alpha`, rw) and Connection
  `es-ro` (pre-made read-only key)
- **When** a Worker with `es-mem-alpha-rw` indexes and searches a document in `mem-alpha`, then
  probes `GET /mem-beta/_search`, `POST /mem-beta/_doc`, `POST /_bulk`, `POST /_msearch`,
  `GET /_search`, `GET /_all/_search`, `GET /*/_search`; and a Worker with `es-ro` searches and tries
  `POST /mem-alpha/_doc`
- **Then** the `mem-alpha` write and read succeed; every other probe is denied; each key is a
  separate Connection.

#### AC-CAT-10 SonarQube
*Trace:* FR-120, inputs §9, Q-22 · *Priority:* MVP-must · *Verify:* automated e2e (impersonation) + manual
- **Given** a Connection from the SonarQube Connector with project key `adc-test`
- **When** a Worker probes `GET /api/issues/search?componentKeys=adc-test`, `GET
  /api/measures/component?component=adc-test`, and `POST /api/issues/do_transition`
- **Then** the GETs succeed with the injected token; the POST is denied.

#### AC-CAT-11 Nexus
*Trace:* FR-120, inputs §9, Q-22 · *Priority:* MVP-must · *Verify:* automated e2e (impersonation) + manual
- **Given** a Connection from the Nexus Connector for repository `adc-releases`
- **When** a Worker probes `GET /service/rest/v1/components?repository=adc-releases`, `GET
  /repository/adc-releases/<path>`, `PUT /repository/adc-releases/<path>`, `GET
  /repository/other-repo/<path>`
- **Then** the first two succeed; the PUT and the other repository are denied.

#### AC-CAT-12 Container registry — GHCR read-only
*Trace:* FR-120, inputs §9 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** a Connection from the Container registry Connector for namespace `<test-org>`
- **When** a Worker pulls `ghcr.io/<test-org>/adc-acceptance-image` (token exchange, manifest
  `GET`, blob `GET` including any redirect to a blob-storage origin) and attempts a push (`POST
  /v2/<test-org>/adc-acceptance-image/blobs/uploads/`) and a pull from another namespace
- **Then** the pull succeeds (manifest digest matches); the push and other namespace are denied.

#### AC-CAT-13 Cloud provider — AWS restricted read-only
*Trace:* FR-120, inputs §9 · *Priority:* MVP-must · *Verify:* manual
- **Given** a Connection from the Cloud provider Connector for a sandbox AWS account, region
  `eu-central-1`, allowed services `sts`, `ec2`
- **When** a Worker performs STS `GetCallerIdentity`, EC2 `DescribeInstances` in the allowed
  region, EC2 `DescribeInstances` in another region, S3 `ListBuckets`, and EC2 `CreateTags`
- **Then** the first two succeed; the other region and service are denied at egress; `CreateTags`
  is denied (by egress rule or by the provider's authorization) and nothing changes in the
  account (request signing: `06` GAP-19, spike SP-06; §9 I-10).

#### AC-CAT-14 Template changes do not silently change instances
*Trace:* FR-121, Q-22 · *Priority:* MVP-should · *Verify:* manual
- **Given** a Connection instantiated from template version N
- **When** the console is upgraded with template version N+1 that changes default rules
- **Then** the existing Connection's rules are unchanged and it shows that a newer template is
  available.

### 5.15 Observability (AC-OBS)

#### AC-OBS-01 One agent call, one correlated trace across inbound auth proxy → agentgateway → Runtime Agent → egress
*Trace:* FR-150, FR-151, FR-153, NFR-020, G-6, UC-15 (step 3) · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 (the trace starts at the inbound auth proxy, not the console).*
- **Given** `at-beta` (Connection `echo-a-items`, Model `stub-a`)
- **When** `a2a-caller` makes an agent call with `#script:http GET echo-a-items /items/7`, sending
  `traceparent` with trace id `T`
- **Then** Tempo returns trace `T` containing spans from the inbound auth proxy, agentgateway
  (inbound route), the Runtime Agent (kagent runtime), the model call (LLM route) and agentgateway
  (egress), all in one trace tree; `echo-origin` and `stub-llm` each recorded a `traceparent` whose
  trace id is `T`; Loki returns log lines with trace id `T` from the proxy, the Runtime Agent and
  agentgateway; Thanos shows the agent-call counter for `at-beta`/`at-beta-stub-a` incremented.

#### AC-OBS-02 Webhook invocation correlation
*Trace:* FR-151, UC-10 (postcondition) · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** AC-HOOK-01
- **When** the delivery's trace ID is looked up
- **Then** the trace starts at the inbound auth proxy's webhook span and continues through
  agentgateway into the Runtime Agent and model call; Loki has the proxy's webhook log line with
  the same trace id.

#### AC-OBS-03 Denied egress in telemetry
*Trace:* FR-091, FR-153, UC-15 (step 3) · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 (the call is made by the test harness).*
- **Given** an agent call of `at-beta` with `#script:http GET echo-a-items /secret/1`
- **When** its trace, logs and metrics are queried
- **Then** a span and log line show the denied destination, Worker and Runtime Agent; the egress
  metric with outcome `denied` incremented.

#### AC-OBS-04 Structured log fields
*Trace:* FR-152 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** the suite's telemetry
- **When** Loki is queried
- **Then** console action logs carry trace id, span id and IdP subject; agent-call logs (proxy /
  runtime) carry Worker, Runtime Agent, Model and runtime task ID; egress logs carry Connection.

#### AC-OBS-05 Minimum metric set
*Trace:* FR-153, NFR-021 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** the suite has run
- **When** Thanos is queried
- **Then** series exist for: agent calls by Worker/Runtime Agent/mode/outcome and latency
  histograms (proxy / runtime); tokens in/out per Model; egress requests by Connection/outcome;
  webhook requests by Connection/outcome (proxy); console API denials by reason; GitOps
  commit-to-sync latency.

#### AC-OBS-06 Telemetry links in the UI
*Trace:* FR-154, UC-15, UI-11 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 (links per Worker / Runtime Agent; no invocation entries).*
- **Given** agent calls of `at-beta` made by the test harness within the last 10 minutes
- **When** `bob` clicks Traces, Logs and Metrics on the Worker and on the Runtime Agent
- **Then** each opens the configured telemetry UI with the Worker or Runtime Agent and a default
  time range pre-applied, and shows the data of those calls.

#### AC-OBS-07 Telemetry UI not configured
*Trace:* UC-15 (2a), Q-21 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** link templates removed from Helm values
- **When** `bob` opens a Worker
- **Then** copyable LogQL/TraceQL/PromQL snippets filtered by Worker / Runtime Agent are shown.

#### AC-OBS-08 Content capture defaults
*Trace:* FR-155, Q-21 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** default settings and an agent call whose prompt contains marker `CONTENT-MARKER` and a
  6 KiB answer
- **When** Loki and Tempo are queried
- **Then** the marker does not appear in logs; trace content attributes are at most 4 KiB.

#### AC-OBS-09 Every API request is traced
*Trace:* NFR-020, FR-150 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `bob` lists Workers, gets a Prompt and saves a Worker
- **When** Tempo and Loki are queried by the trace IDs returned in response headers
- **Then** each request has a trace and correlated log lines.

### 5.16 Audit (AC-AUDIT)

#### AC-AUDIT-01 Mutations are audited
*Trace:* FR-160, FR-161, FR-162 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** create, update and delete of each kind during the suite
- **When** the audit stream in Loki is queried
- **Then** each has one entry with timestamp, actor IdP subject, action, kind/name, outcome, trace
  ID and commit SHA.

#### AC-AUDIT-02 Flag changes are audited
*Trace:* FR-160 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** AC-PERM-06
- **When** the audit stream is queried
- **Then** each flag change has an entry naming the flag and old/new values.

#### AC-AUDIT-03 Credential reveals, writes and rotations are audited without values
*Trace:* FR-160, FR-161, FR-046, UC-14 (postcondition) · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** AC-PERM-23, AC-CRED-07, AC-CRED-09, AC-CRED-16, AC-CRED-17
- **When** the audit stream is queried
- **Then** each reveal, value write and rotation has an entry with actor and Credential name; a
  canary scan of the audit stream is clean.

#### AC-AUDIT-04 Invocations are audited
Withdrawn (2026-12-10: agent calls and webhooks are not console actions; FR-160 revised. Replaced
by AC-AUDIT-09.)

#### AC-AUDIT-05 Denials are audited
*Trace:* FR-160, UC-12 (postcondition), NFR-050 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 (webhook 401s are logged by the inbound auth proxy, AC-AUDIT-09).*
- **Given** the 403 responses of AC-PERM and AC-WORKER-16
- **When** the audit stream is queried
- **Then** each has an entry with actor, reason and target.

#### AC-AUDIT-06 Logins are audited
*Trace:* FR-160 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** `alice`, `bob`, `carol` log in
- **When** the audit stream is queried
- **Then** each login has an entry.

#### AC-AUDIT-07 Commits and audit agree
*Trace:* NFR-050, FR-162 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** all commits created by the console during the suite
- **When** they are matched to audit entries by SHA
- **Then** every commit has exactly one audit entry with the same IdP subject.

#### AC-AUDIT-08 Audit retention
*Trace:* NFR-051, Q-18 · *Priority:* MVP-should · *Verify:* inspection
- **Given** the Loki configuration delivered with the MVP environment
- **When** retention for the audit stream is reviewed
- **Then** it is ≥ 90 days.

#### AC-AUDIT-09 Agent calls and webhooks are attributed by the inbound auth proxy
*Trace:* FR-160, NFR-050, NFR-005, UC-10 (postcondition), Q-31 · *Priority:* MVP-must · *Verify:* automated e2e
*New 2026-12-10 (replaces AC-AUDIT-04).*
- **Given** the agent calls of AC-INVOKE-15…18 and the webhook deliveries of AC-HOOK-01…04
- **When** Loki is queried for the proxy's logs and the console audit stream
- **Then** each accepted or rejected delivery/call has a proxy log entry with the caller identity
  (`webhook:<connection>` for webhooks; the caller identity of Q-31 for agent calls, MVP-should
  until Q-31 is decided), target Runtime Agent, outcome and trace id; the console audit stream has
  no entries for them.

### 5.17 Runtime neutrality (AC-NEUT)

#### AC-NEUT-01 The GitOps repo contains only console ConfigMaps
*Trace:* NFR-010, FR-130, FR-136, Q-15, ADR-001, inputs §13.11 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 (ConfigMap storage).*
- **Given** the GitOps repo after the full suite
- **When** every manifest in every commit is parsed
- **Then** apart from the generated README/placeholder files, every manifest is a `v1` ConfigMap
  carrying the console kind annotation and managed label (AC-GITOPS-10); no manifest has any other
  kind — in particular no `apiVersion` in `*.kagent.dev`, `agentgateway.dev`,
  `gateway.networking.k8s.io` or `external-secrets.io`, no `Secret`, no status ConfigMap — and no
  ConfigMap carries the label `kagent.dev/prompt-library` (runtime prompt-library ConfigMaps are
  derived in-cluster only).

#### AC-NEUT-02 The console API is runtime-free
*Trace:* NFR-010, G-7 · *Priority:* MVP-must · *Verify:* inspection + automated e2e
- **Given** the console's published OpenAPI document and all API responses captured during the
  suite
- **When** field names and enum values are scanned
- **Then** no field name or schema enum value contains runtime-specific names (e.g., `kagent`,
  `agentgateway`, `ModelConfig`, `EgressPolicy`, `AgentTemplate`, `Harness`, `HTTPRoute`,
  `AgentgatewayPolicy`, `AgentgatewayBackend`, `a2a`, `contextId`); runtime-originated text is
  allowed only inside free-text status messages and in **data** configured by the operator in the
  Helm values (harness profile names, preset MCP tool/Skill names, AC-WORKER-15…18).

#### AC-NEUT-03 The UI is runtime-free
*Trace:* NFR-010 · *Priority:* MVP-must · *Verify:* inspection
- **Given** every UI screen of this document
- **When** labels, navigation and help texts are reviewed
- **Then** only console terms are used.

#### AC-NEUT-04 Runtime objects are derived, not authored
*Trace:* NFR-011, FR-136 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** `at-beta-stub-a` is Ready
- **When** the harness deletes its runtime agent object directly in the cluster
- **Then** it is recreated from the console objects without any git commit, and `at-beta` returns
  to `Ready`.

#### AC-NEUT-05 Runtime selection is configuration
*Trace:* NFR-011, NFR-012, FR-142, FR-070, FR-077, FR-079 · *Priority:* MVP-should · *Verify:* inspection
*Revised 2026-12-10 (harness override and read-only presets; no invocation).*
- **Given** the Helm values and the documented runtime-adapter interface
- **When** they are reviewed
- **Then** the runtime adapter is selected by a values key (`kagent`); harness profiles and
  default-AgentTemplate presets are defined in Helm values and appear in the console only as a
  profile name (admin-only override) and a read-only preset list; the adapter interface covers
  create/update/delete of Runtime Agents, egress/inbound routes, endpoint URLs and status (no
  invocation).

#### AC-NEUT-06 Storage is behind a modular Storage Backend
*Trace:* FR-137, NFR-011, ADR-001, inputs §13.11 · *Priority:* MVP-should · *Verify:* inspection
*New 2026-12-10.*
- **Given** the documented Storage Backend interface and the release's configuration
- **When** they are reviewed
- **Then** all persistence of console objects goes through that interface; the ConfigMap
  implementation is selected by configuration; the console API schema and UI contain no
  ConfigMap-specific fields, so a CRD or kro/Crossplane backend could replace it without API/UI
  changes.

### 5.18 Non-functional (AC-NFR)

#### AC-NFR-01 Secrets never in logs, telemetry, events or responses
*Trace:* NFR-001, NFR-002, FR-041, FR-155, G-4 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** the full suite has run (including failure injections, rotations and error paths)
- **When** the harness canary-scans: all Loki streams for the run window, the collector file
  export (traces, logs, metrics), Thanos label values, Kubernetes Events in all namespaces,
  stdout of all release pods, every captured API response and error body (HAR files), and browser
  storage after each UI test, and all ConfigMaps in the console's objects and status namespaces
  and the runtime namespaces
- **Then** the only matches are the explicit reveal responses of AC-PERM-23/AC-CRED-06/AC-CRED-16
  and the credential headers recorded by `echo-origin`/`stub-llm`; everything else is clean.

#### AC-NFR-02 List performance
*Trace:* NFR-040, Q-20 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** the 500-object bulk fixture
- **When** each list page is loaded 50 times
- **Then** p95 time to fully rendered list ≤ 2 s.

#### AC-NFR-03 Save → commit
*Trace:* NFR-041, Q-20 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** 50 mixed saves
- **When** API response time and push time are measured
- **Then** p95 ≤ 5 s from request to commit visible on the remote.

#### AC-NFR-04 Commit → Synced
*Trace:* NFR-042, FR-133, Q-20 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** 50 saves
- **When** the time from commit to status `Synced` is measured
- **Then** p95 ≤ 60 s.

#### AC-NFR-05 Streaming overhead
Withdrawn (2026-12-10: NFR-043 withdrawn — the console does not stream invocations; a streaming
target for the inbound auth proxy path is open, Q-30.)

#### AC-NFR-06 Webhook latency
*Trace:* NFR-044, Q-20 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** 100 valid webhook requests
- **When** response times are measured at `hook-sender`
- **Then** p95 ≤ 2 s to 202 from the inbound auth proxy.

#### AC-NFR-07 Preview latency
*Trace:* NFR-045, FR-065, Q-20 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** a Worker with 10 chain items
- **When** `bob` types in an inline segment
- **Then** the preview updates ≤ 300 ms after each keystroke.

#### AC-NFR-08 Restart recovers all state
*Trace:* NFR-030, FR-130 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** all fixtures and a full API export
- **When** all console pods are deleted and come back
- **Then** a new API export is identical (objects, flags, associations; status may re-converge);
  no commit was produced; logins work again.

#### AC-NFR-09 Restart during a save is atomic
*Trace:* NFR-030, FR-131 · *Priority:* MVP-should · *Verify:* automated e2e (fault injection)
- **Given** a Worker save with three Models in progress
- **When** the console pod handling it is killed mid-request
- **Then** the repo contains either one complete commit for the change or none; retrying succeeds.

#### AC-NFR-10 Runtime Agents and agent calls survive console downtime
*Trace:* NFR-031 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 (calls go through the proxy, not the console).*
- **Given** an async agent call to `at-async` with `#script:delay 60` was submitted by `a2a-caller`
- **When** the console's UI/API workload is scaled to zero for 90 s, during which `a2a-caller`
  makes a sync agent call to `at-beta-stub-a` with an egress probe, and the workload is restored
- **Then** all Runtime Agents stay `Ready` in the cluster throughout; the sync call and its egress
  succeed while the console is down; the async task's result is retrievable with `GetTask`.

#### AC-NFR-11 Webhooks during console UI/API downtime
*Trace:* NFR-031 · *Priority:* MVP-must · *Verify:* automated e2e
*Revised 2026-12-10 (promoted: webhooks are handled by the inbound auth proxy, inputs §13.6).*
- **Given** the console's UI/API workload is scaled to zero (inbound auth proxy untouched)
- **When** a valid webhook is sent to `at-hook`
- **Then** it returns 202 and the run executes.

#### AC-NFR-12 Gateway restart
*Trace:* NFR-003, FR-091 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** working egress for `at-beta`
- **When** the agentgateway pods are restarted
- **Then** after they are Ready, allowed probes succeed and denied probes stay denied (no
  fail-open window: probes issued during the restart are never recorded without credential).

#### AC-NFR-13 Authorization tests cover the matrix
*Trace:* NFR-007 · *Priority:* MVP-should · *Verify:* inspection
- **Given** the console's automated test suite
- **When** reviewed
- **Then** authorization is decided in one place and every permission-matrix row has a test.

#### AC-NFR-14 Connector catalog is data-driven
*Trace:* NFR-060 · *Priority:* MVP-should · *Verify:* inspection
- **Given** the catalog definition
- **When** a new template using an existing injection method is added as data
- **Then** it appears in the catalog without code changes.

### 5.19 General UI (AC-UI)

#### AC-UI-01 Navigation and identity
*Trace:* UI-1 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `alice` and `bob`
- **When** each logs in
- **Then** navigation shows Workers, Prompts, Models, Connections, GitRepositories, Credentials
  (and Connector catalog for `alice`) and no Activity/Invocations section (withdrawn 2026-12-10);
  the header shows identity and role.

#### AC-UI-02 Lists
*Trace:* UI-2 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** fixtures of all kinds
- **When** `bob` opens each list, searches and sorts
- **Then** each row shows name, description, flag icons, status, last change (who/when) and, for
  referenceable kinds, a "used by" count; search and sort work; "New" appears only where the role
  may create the kind.

#### AC-UI-03 Error presentation
*Trace:* UI-14, FR-023, FR-034 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** a 403 (AC-PERM-08) and a 409 (AC-WORKER-12)
- **When** they occur in the UI
- **Then** the 403 is shown as a readable message naming the flag and resource; the 409 offers
  reload.

#### AC-UI-04 Accessibility
*Trace:* UI-16 · *Priority:* MVP-should · *Verify:* manual
- **Given** all forms
- **When** tested with keyboard only and an automated WCAG 2.1 AA checker
- **Then** all forms are operable by keyboard; no AA contrast violations; disabled controls carry
  `aria-disabled` and a text reason.

#### AC-UI-05 Warnings for wide-impact edits
*Trace:* UI-8 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** `stub-a` used by several Workers
- **When** `alice` edits it
- **Then** the form warns "affects N Runtime Agents" with the correct N.

#### AC-UI-06 Common object fields
*Trace:* FR-033 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** `bob` creates Prompt `at-common` with a 1024-character description and labels, then
  `carol` edits it
- **When** it is fetched and a 1025-character description is attempted
- **Then** the object shows name, description, labels, flags, created-by `sub-bob`, updated-by
  `sub-carol` (consistent with git history) and status; the 1025-character description is
  rejected.

---

## 6. Permission matrix row coverage (spec §5)

Revised 2026-12-10 for the new spec §5 matrix (contains relations; Worker invoke withdrawn; new
rows "Worker delete with adminRelate set", "Worker view endpoint URLs", "Worker set harness
override"). Columns: **A** = admin, **U0** = user with the governing flag unset, **U1** = user
with the flag set. All listed ACs are automated e2e and use direct API calls plus UI checks. For
relate-edit rows the governing flag is adminRelate on the **containing** object.

| # | Kind | Action | A | U0 | U1 |
|---|---|---|---|---|---|
| 1 | Worker | create | AC-PERM-01, AC-AUTH-10 | AC-PERM-04, AC-WORKER-01 | — |
| 2 | Worker | read | AC-PERM-07 | AC-PERM-07 | AC-PERM-07 |
| 3 | Worker | update | AC-PERM-08 | AC-PERM-08, AC-AUTH-07 | AC-PERM-08, AC-PERM-19 |
| 4 | Worker | delete | AC-PERM-09 | AC-PERM-09, AC-AUTH-07 | AC-PERM-09 |
| 5 | Worker | delete with adminRelate set | AC-PERM-20 | — | AC-PERM-20 |
| 6 | Worker | connect (no effect) | AC-PERM-21 | AC-PERM-21 | AC-PERM-21 (no effect verified) |
| 7 | Worker | relate-edit (chain, Model, Connection, GitRepository lists) | AC-PERM-15 | AC-PERM-10, AC-PERM-30, AC-PERM-31, AC-PROMPT-06 | AC-PERM-15 |
| 8 | Worker | invoke Runtime Agent | Withdrawn (2026-12-10: the console does not invoke agents) | — | — |
| 9 | Worker | view endpoint URLs | AC-INVOKE-13 | AC-INVOKE-13 | AC-INVOKE-13 (`at-locked`) |
| 10 | Worker | set harness override (admin only) | AC-WORKER-16 | AC-WORKER-16 | AC-WORKER-16 |
| 11 | Worker | change flags | AC-PERM-06 | AC-PERM-05 | AC-PERM-05 |
| 12 | Prompt | create | AC-PERM-01 | AC-PERM-04, AC-PROMPT-01 | — |
| 13 | Prompt | read | AC-PERM-07 | AC-PERM-07 | AC-PERM-07 |
| 14 | Prompt | update | AC-PERM-08 | AC-PERM-08, AC-PROMPT-04 | AC-PERM-08 |
| 15 | Prompt | delete (if unreferenced) | AC-PERM-09 | AC-PERM-09 | AC-PERM-09 |
| 16 | Prompt | connect (add to a Worker chain) | AC-PERM-10 | AC-PERM-10 | AC-PERM-10, AC-PERM-31 |
| 17 | Prompt | relate-edit (— contains nothing) | AC-PERM-30 | AC-PERM-30 | AC-PERM-30 (no effect verified) |
| 18 | Prompt | change flags | AC-PERM-06 | AC-PERM-05 | AC-PERM-05 |
| 19 | Model | create | AC-PERM-01, AC-MODEL-01 | AC-PERM-03 | AC-PERM-03 |
| 20 | Model | read | AC-PERM-07 | AC-PERM-07 | AC-PERM-07 |
| 21 | Model | update | AC-PERM-08, AC-MODEL-04 | AC-PERM-08 (`stub-open`) | AC-PERM-08 |
| 22 | Model | delete (if unreferenced) | AC-PERM-09 | AC-PERM-09 | AC-PERM-09 |
| 23 | Model | connect (attach to a Worker) | AC-PERM-10 | AC-PERM-10, AC-PERM-12 | AC-PERM-10, AC-PERM-12, AC-PERM-13, AC-PERM-31 |
| 24 | Model | relate-edit (inference Credential) | AC-PERM-16 | AC-PERM-11 (`stub-open`), AC-PERM-16 (token limit) | AC-PERM-16 |
| 25 | Model | change flags | AC-PERM-06 | AC-PERM-05 | AC-PERM-05 |
| 26 | Connection | create | AC-PERM-01, AC-CAT-01 | AC-PERM-03 | AC-PERM-03 |
| 27 | Connection | read | AC-PERM-07 | AC-PERM-07 | AC-PERM-07 |
| 28 | Connection | update (incl. rules, webhook) | AC-PERM-08, AC-EGRESS-13 | AC-PERM-08 (`echo-userconn`) | AC-PERM-08 |
| 29 | Connection | delete (if unreferenced) | AC-PERM-09 | AC-PERM-09 | AC-PERM-09 |
| 30 | Connection | connect (attach to a Worker) | AC-PERM-10 | AC-PERM-10 | AC-PERM-10 |
| 31 | Connection | relate-edit (Credential bindings) | AC-PERM-16 | AC-PERM-11, AC-PERM-24, AC-PERM-30, AC-PERM-31 | AC-PERM-16 |
| 32 | Connection | change flags | AC-PERM-06 | AC-PERM-05 | AC-PERM-05 |
| 33 | GitRepository | create | AC-PERM-01, AC-GITREPO-01 | AC-PERM-03 | AC-PERM-03 |
| 34 | GitRepository | read | AC-PERM-07 | AC-PERM-07 | AC-PERM-07 |
| 35 | GitRepository | update | AC-PERM-08 | AC-PERM-08 (`gh-test-open`) | AC-PERM-08 |
| 36 | GitRepository | delete (if unreferenced) | AC-PERM-09 | AC-PERM-09 | AC-PERM-09 |
| 37 | GitRepository | connect (attach to a Worker) | AC-PERM-10 | AC-PERM-10 | AC-PERM-10 |
| 38 | GitRepository | relate-edit (Credential) | AC-PERM-16 | AC-PERM-16 (copy of `gh-test-open`) | AC-PERM-16 (`gh-test-open-rel`) |
| 39 | GitRepository | change flags | AC-PERM-06 | AC-PERM-05 | AC-PERM-05 |
| 40 | Credential | create | AC-PERM-01, AC-CRED-01, AC-CRED-02 | AC-PERM-03 | AC-PERM-03 |
| 41 | Credential | read metadata | AC-PERM-07 | AC-PERM-07, AC-PERM-23 | AC-PERM-07, AC-PERM-23 |
| 42 | Credential | view secret value | AC-PERM-23, AC-CRED-12, AC-CRED-16 | AC-PERM-23, AC-PERM-24, AC-CRED-16 | AC-PERM-23, AC-PERM-25, AC-CRED-16 |
| 43 | Credential | update / rotate value | AC-CRED-07, AC-CRED-09, AC-CRED-17 | AC-PERM-24 | AC-PERM-08, AC-PERM-25 |
| 44 | Credential | delete (if unreferenced) | AC-PERM-09, AC-DEL-05, AC-CRED-19 | AC-PERM-09, AC-PERM-24 | AC-PERM-09 |
| 45 | Credential | connect (bind to Model/Connection/GitRepository) | AC-PERM-11 | AC-PERM-11 | AC-PERM-11, AC-PERM-31 |
| 46 | Credential | relate-edit (— contains nothing) | AC-PERM-30 | AC-PERM-30 | AC-PERM-30 (no effect verified) |
| 47 | Credential | change flags | AC-PERM-06, AC-PERM-25 | AC-PERM-05 | AC-PERM-05 |

47 rows, 46 active (row 8 withdrawn). Rows 6, 17 and 46 are "no effect" rows in spec §5; they are
covered by tests that prove the flag has no effect.

Cross-cutting permission rules: admin-only creation of adminEdit-default kinds → AC-PERM-03;
only admin changes flags → AC-PERM-05/06; UI checkboxes next to Save greyed for users →
AC-PERM-26; server-side enforcement and reasons → AC-PERM-27; composite checks (FR-019) →
AC-PERM-15, AC-PERM-19, AC-PERM-31; contains-relation rule (container's adminRelate governs its
lists, contained object's adminConnect governs adding) → AC-PERM-15, AC-PERM-16, AC-PERM-30,
AC-PERM-31.

---

## 7. Traceability matrix (spec ID → AC IDs)

Generated from the *Trace* lines of §5 (withdrawn ACs carry no Trace line). Every UC, FR, NFR and
UI requirement of `02-spec.md` appears; IDs withdrawn in `02` are marked; uncovered IDs are
explained in §8.

#### UC

| ID | AC IDs |
|---|---|
| UC-1 | AC-INST-01, AC-INST-03, AC-INST-05, AC-INST-06, AC-INST-07, AC-AUTH-04 |
| UC-2 | AC-PERM-01, AC-CRED-01, AC-CRED-02, AC-CRED-03, AC-CRED-04, AC-CRED-05, AC-GITOPS-05 |
| UC-3 | AC-PERM-01, AC-PERM-02, AC-MODEL-01, AC-MODEL-02, AC-MODEL-09, AC-MODEL-10 |
| UC-4 | AC-CRED-04, AC-CRED-06, AC-EGRESS-11, AC-EGRESS-12, AC-CAT-01 |
| UC-5 | AC-GITREPO-01, AC-GITREPO-02, AC-GITREPO-11 |
| UC-6 | AC-PERM-01, AC-PERM-04, AC-PROMPT-01, AC-PROMPT-02, AC-PROMPT-03 |
| UC-7 | AC-PERM-04, AC-PERM-10, AC-PERM-13, AC-PROMPT-05, AC-WORKER-01, AC-WORKER-05, AC-WORKER-13, AC-INVOKE-13 |
| UC-8 | AC-WORKER-06, AC-WORKER-08, AC-WORKER-09 |
| UC-9 | Withdrawn in `02` (2026-12-10); no AC |
| UC-10 | AC-INST-10, AC-HOOK-01, AC-HOOK-02, AC-HOOK-03, AC-HOOK-08, AC-HOOK-09, AC-HOOK-10, AC-HOOK-13, AC-HOOK-17, AC-OBS-02, AC-AUDIT-09 |
| UC-11 | AC-PERM-06, AC-PERM-12, AC-PERM-28 |
| UC-12 | AC-PERM-03, AC-PERM-05, AC-PERM-07, AC-PERM-08, AC-PERM-10, AC-PERM-15, AC-PERM-23, AC-PERM-27, AC-CRED-16, AC-AUDIT-05 |
| UC-13 | AC-AUTH-07, AC-PERM-20, AC-HOOK-08, AC-DEL-01, AC-DEL-02 |
| UC-14 | AC-CRED-05, AC-CRED-07, AC-CRED-08, AC-CRED-09, AC-CRED-10, AC-CRED-17, AC-CRED-18, AC-AUDIT-03 |
| UC-15 | AC-OBS-01, AC-OBS-03, AC-OBS-06, AC-OBS-07 |
| UC-16 | AC-PERM-02, AC-PERM-16, AC-PERM-24, AC-PERM-25, AC-PERM-30 |
| UC-17 | AC-PROMPT-04 |
| UC-18 | AC-WORKER-06, AC-INVOKE-13, AC-INVOKE-14, AC-INVOKE-15, AC-INVOKE-23 |

#### FR

| ID | AC IDs |
|---|---|
| FR-001 | AC-AUTH-01, AC-AUTH-02, AC-AUTH-06, AC-INVOKE-18 |
| FR-002 | AC-AUTH-03, AC-AUTH-04, AC-AUTH-05 |
| FR-003 | AC-AUTH-10 |
| FR-004 | AC-AUTH-07, AC-GITOPS-01 |
| FR-005 | AC-PERM-27, AC-GITOPS-13 |
| FR-010 | AC-PERM-05, AC-PERM-06, AC-PERM-26 |
| FR-011 | AC-PERM-01, AC-PERM-02, AC-PERM-04 |
| FR-012 | AC-PERM-03, AC-PERM-04 |
| FR-013 | AC-PERM-07 |
| FR-014 | AC-PERM-08, AC-PERM-09 |
| FR-015 | AC-PERM-10, AC-PERM-11, AC-PERM-12, AC-PERM-13, AC-PERM-21, AC-PERM-31 |
| FR-016 | AC-PERM-23, AC-PERM-24, AC-PERM-25, AC-CRED-12, AC-CRED-16 |
| FR-017 | AC-PERM-15, AC-PERM-16, AC-PERM-30, AC-PERM-31 |
| FR-018 | AC-PERM-15, AC-PERM-16, AC-PERM-30 |
| FR-019 | AC-PERM-15, AC-PERM-19, AC-PERM-31 |
| FR-020 | AC-PERM-15, AC-PERM-16 |
| FR-021 | AC-PERM-09, AC-PERM-20 |
| FR-022 | AC-PERM-08, AC-MODEL-04, AC-WORKER-10 |
| FR-023 | AC-PERM-05, AC-PERM-27, AC-UI-03, AC-WORKER-16 |
| FR-030 | AC-CRED-03, AC-MODEL-02, AC-PROMPT-03, AC-WORKER-02, AC-WORKER-03 |
| FR-031 | AC-PERM-09, AC-DEL-03, AC-DEL-04 |
| FR-032 | AC-WORKER-04 |
| FR-033 | AC-UI-06 |
| FR-034 | AC-WORKER-12, AC-UI-03 |
| FR-035 | AC-MODEL-02, AC-WORKER-13 |
| FR-040 | AC-CRED-01, AC-CRED-02, AC-CRED-05, AC-CRED-15 |
| FR-041 | AC-PERM-23, AC-CRED-01, AC-CRED-12, AC-CRED-13, AC-NFR-01 |
| FR-042 | **not covered** (see §8) |
| FR-043 | AC-CRED-06 |
| FR-044 | AC-PERM-24, AC-CRED-07, AC-CRED-08, AC-CRED-09, AC-CRED-17 |
| FR-045 | AC-CRED-19, AC-DEL-03, AC-DEL-05 |
| FR-046 | AC-CRED-01, AC-CRED-02, AC-CRED-16, AC-CRED-17, AC-AUDIT-03 |
| FR-050 | AC-MODEL-01, AC-MODEL-02, AC-MODEL-08, AC-MODEL-10, AC-MODEL-13 |
| FR-051 | AC-MODEL-01, AC-MODEL-08 |
| FR-052 | AC-MODEL-04 |
| FR-053 | AC-CRED-08, AC-MODEL-06, AC-MODEL-07 |
| FR-054 | AC-MODEL-10, AC-MODEL-11, AC-MODEL-12 |
| FR-060 | AC-PROMPT-01, AC-PROMPT-02 |
| FR-061 | AC-PROMPT-10, AC-PROMPT-11 |
| FR-062 | AC-PROMPT-05, AC-PROMPT-06 |
| FR-063 | AC-PROMPT-05, AC-PROMPT-10, AC-GITREPO-03 |
| FR-064 | AC-PROMPT-08 |
| FR-065 | AC-PROMPT-07, AC-NFR-07 |
| FR-066 | AC-PROMPT-04 |
| FR-067 | AC-PROMPT-09 |
| FR-070 | AC-WORKER-01, AC-WORKER-11, AC-WORKER-15, AC-WORKER-16, AC-WORKER-17, AC-INVOKE-20, AC-NEUT-05 |
| FR-071 | AC-WORKER-01, AC-WORKER-15 |
| FR-072 | AC-MODEL-03, AC-WORKER-05 |
| FR-073 | AC-WORKER-06, AC-WORKER-09, AC-HOOK-08 |
| FR-074 | AC-WORKER-07, AC-WORKER-08, AC-WORKER-09, AC-WORKER-10, AC-EGRESS-14, AC-GITREPO-04 |
| FR-075 | AC-WORKER-01, AC-WORKER-14 |
| FR-076 | AC-DEL-01 |
| FR-077 | AC-WORKER-15, AC-WORKER-16, AC-NEUT-05 |
| FR-078 | AC-INVOKE-13 |
| FR-079 | AC-WORKER-17, AC-WORKER-18, AC-WORKER-19, AC-NEUT-05 |
| FR-080 | Withdrawn in `02` (2026-12-10); no AC |
| FR-081 | Withdrawn in `02` (2026-12-10); no AC |
| FR-082 | Withdrawn in `02` (2026-12-10); no AC |
| FR-083 | Withdrawn in `02` (2026-12-10); no AC |
| FR-084 | Withdrawn in `02` (2026-12-10); no AC |
| FR-085 | Withdrawn in `02` (2026-12-10); no AC |
| FR-086 | Withdrawn in `02` (2026-12-10); no AC |
| FR-087 | AC-INVOKE-13, AC-INVOKE-14, AC-INVOKE-15, AC-INVOKE-16, AC-INVOKE-17 |
| FR-088 | AC-INVOKE-15, AC-INVOKE-16, AC-INVOKE-17, AC-INVOKE-18, AC-INVOKE-21, AC-INVOKE-22 |
| FR-089 | AC-HOOK-01, AC-HOOK-15, AC-INVOKE-15, AC-INVOKE-16, AC-INVOKE-17, AC-INVOKE-19, AC-INVOKE-20 |
| FR-090 | AC-EGRESS-01, AC-EGRESS-11, AC-EGRESS-15 |
| FR-091 | AC-MODEL-07, AC-EGRESS-02, AC-EGRESS-04, AC-EGRESS-05, AC-EGRESS-07, AC-EGRESS-14, AC-OBS-03, AC-NFR-12 |
| FR-092 | AC-EGRESS-01, AC-EGRESS-02, AC-EGRESS-03, AC-EGRESS-09 |
| FR-093 | AC-EGRESS-06, AC-EGRESS-10 |
| FR-094 | AC-MODEL-06, AC-EGRESS-01, AC-EGRESS-06, AC-EGRESS-08, AC-GITREPO-05, AC-GITREPO-09 |
| FR-095 | AC-CRED-06, AC-HOOK-01, AC-HOOK-03, AC-HOOK-16 |
| FR-096 | AC-HOOK-05, AC-HOOK-06, AC-HOOK-07 |
| FR-097 | AC-WORKER-11, AC-HOOK-05 |
| FR-098 | AC-HOOK-01, AC-HOOK-02, AC-HOOK-04, AC-HOOK-12, AC-HOOK-16, AC-HOOK-17 |
| FR-099 | AC-HOOK-01, AC-HOOK-13, AC-HOOK-15 |
| FR-100 | AC-CRED-09, AC-HOOK-14 |
| FR-101 | AC-EGRESS-13 |
| FR-102 | AC-GITREPO-13 |
| FR-103 | AC-MODEL-12, AC-GITREPO-13 |
| FR-104 | AC-AUTH-02, AC-HOOK-16 |
| FR-110 | AC-GITREPO-01, AC-GITREPO-05, AC-GITREPO-06, AC-GITREPO-08, AC-GITREPO-12, AC-CAT-02, AC-CAT-03, AC-CAT-04 |
| FR-111 | AC-PERM-10, AC-WORKER-11 |
| FR-112 | AC-GITREPO-03, AC-GITREPO-04, AC-GITREPO-05, AC-GITREPO-09, AC-GITREPO-10, AC-GITREPO-12, AC-GITREPO-13 |
| FR-113 | AC-GITREPO-06, AC-GITREPO-11, AC-GITREPO-12, AC-CAT-04 |
| FR-114 | **not covered** (see §8) |
| FR-120 | AC-GITREPO-01, AC-CAT-01, AC-CAT-02, AC-CAT-03, AC-CAT-04, AC-CAT-05, AC-CAT-06, AC-CAT-07, AC-CAT-08, AC-CAT-09, AC-CAT-10, AC-CAT-11, AC-CAT-12, AC-CAT-13 |
| FR-121 | AC-CAT-01, AC-CAT-14 |
| FR-130 | AC-CRED-01, AC-INVOKE-12, AC-GITOPS-05, AC-GITOPS-08, AC-GITOPS-09, AC-GITOPS-10, AC-GITOPS-11, AC-GITOPS-12, AC-NEUT-01, AC-NFR-08 |
| FR-131 | AC-GITOPS-01, AC-GITOPS-05, AC-GITOPS-06, AC-NFR-09 |
| FR-132 | AC-CRED-13, AC-CRED-14 |
| FR-133 | AC-GITOPS-04, AC-GITOPS-11, AC-NFR-04 |
| FR-134 | AC-CRED-15, AC-WORKER-14, AC-GITOPS-02, AC-GITOPS-03, AC-GITOPS-04, AC-GITOPS-12 |
| FR-135 | AC-INST-07, AC-GITOPS-06, AC-GITOPS-07, AC-GITOPS-11, AC-GITOPS-13 |
| FR-136 | AC-GITOPS-10, AC-NEUT-01, AC-NEUT-04 |
| FR-137 | AC-NEUT-06 |
| FR-140 | AC-INST-01, AC-INST-02, AC-INST-08 |
| FR-141 | AC-INST-01, AC-INST-04, AC-INST-09, AC-INVOKE-14, AC-INVOKE-23 |
| FR-142 | AC-INST-01, AC-WORKER-19, AC-NEUT-05 |
| FR-143 | AC-INST-10 |
| FR-144 | AC-INST-03, AC-INST-04, AC-INST-05 |
| FR-150 | AC-OBS-01, AC-OBS-09 |
| FR-151 | AC-OBS-01, AC-OBS-02 |
| FR-152 | AC-OBS-04 |
| FR-153 | AC-EGRESS-02, AC-OBS-01, AC-OBS-03, AC-OBS-05 |
| FR-154 | AC-INVOKE-12, AC-OBS-06 |
| FR-155 | AC-OBS-08, AC-NFR-01 |
| FR-160 | AC-INVOKE-12, AC-AUDIT-01, AC-AUDIT-02, AC-AUDIT-03, AC-AUDIT-05, AC-AUDIT-06, AC-AUDIT-09 |
| FR-161 | AC-AUDIT-01, AC-AUDIT-03 |
| FR-162 | AC-AUDIT-01, AC-AUDIT-07 |

#### NFR

| ID | AC IDs |
|---|---|
| NFR-001 | AC-INST-02, AC-CRED-12, AC-CRED-13, AC-EGRESS-08, AC-NFR-01 |
| NFR-002 | AC-PERM-23, AC-NFR-01 |
| NFR-003 | AC-MODEL-06, AC-EGRESS-01, AC-EGRESS-04, AC-EGRESS-05, AC-EGRESS-08, AC-INVOKE-21, AC-NFR-12 |
| NFR-004 | AC-INST-10, AC-AUTH-09, AC-INVOKE-18 |
| NFR-005 | AC-HOOK-02, AC-HOOK-11, AC-AUDIT-09 |
| NFR-006 | AC-INST-02, AC-INST-11 |
| NFR-007 | AC-PERM-29, AC-NFR-13 |
| NFR-008 | AC-AUTH-08 |
| NFR-010 | AC-NEUT-01, AC-NEUT-02, AC-NEUT-03 |
| NFR-011 | AC-WORKER-19, AC-NEUT-04, AC-NEUT-05, AC-NEUT-06 |
| NFR-012 | AC-NEUT-05 |
| NFR-020 | AC-OBS-01, AC-OBS-09 |
| NFR-021 | AC-INST-01, AC-OBS-05 |
| NFR-030 | AC-INST-07, AC-GITOPS-08, AC-NFR-08, AC-NFR-09 |
| NFR-031 | AC-HOOK-16, AC-NFR-10, AC-NFR-11 |
| NFR-040 | AC-NFR-02 |
| NFR-041 | AC-NFR-03 |
| NFR-042 | AC-NFR-04 |
| NFR-043 | Withdrawn in `02` (2026-12-10); no AC |
| NFR-044 | AC-HOOK-15, AC-NFR-06 |
| NFR-045 | AC-NFR-07 |
| NFR-050 | AC-GITOPS-01, AC-AUDIT-05, AC-AUDIT-07, AC-AUDIT-09 |
| NFR-051 | AC-AUDIT-08 |
| NFR-060 | AC-NFR-14 |

#### UI

| ID | AC IDs |
|---|---|
| UI-1 | AC-AUTH-03, AC-INVOKE-12, AC-CAT-01, AC-UI-01 |
| UI-2 | AC-PERM-03, AC-UI-02 |
| UI-3 | AC-PERM-01, AC-PERM-05, AC-PERM-26 |
| UI-4 | AC-PERM-08 |
| UI-5 | AC-PERM-10, AC-PERM-12 |
| UI-6 | AC-PERM-15, AC-PERM-16, AC-PERM-30 |
| UI-7 | AC-PROMPT-06, AC-PROMPT-07, AC-WORKER-01, AC-WORKER-02, AC-WORKER-11, AC-WORKER-15, AC-WORKER-16, AC-WORKER-18, AC-GITREPO-03 |
| UI-8 | AC-PROMPT-08, AC-WORKER-06, AC-UI-05 |
| UI-9 | AC-WORKER-01, AC-GITOPS-02, AC-GITOPS-03 |
| UI-10 | Withdrawn in `02` (2026-12-10); no AC |
| UI-11 | AC-OBS-06 |
| UI-12 | AC-PERM-23, AC-CRED-06, AC-CRED-12, AC-CRED-16 |
| UI-13 | AC-CAT-01 |
| UI-14 | AC-PERM-27, AC-WORKER-12, AC-UI-03 |
| UI-15 | AC-DEL-01, AC-DEL-03 |
| UI-16 | AC-UI-04 |
| UI-17 | AC-WORKER-06, AC-INVOKE-13, AC-INVOKE-23 |
| UI-18 | AC-GITREPO-11 |
| UI-19 | AC-MODEL-11, AC-MODEL-13 |

Inputs coverage: every section of `00-inputs.md` §1–§11 and §13 is covered through the spec IDs
above (spec §9); inputs §12 ("not yet") is out of scope (§1). Inputs-specific checks referenced
directly: §1 (AC-EGRESS-01/06), §3 (AC-PERM-*), §4 (AC-WORKER-*), §5 (AC-HOOK-*), §6
(AC-GITOPS-01, AC-CRED-13), §7 (AC-INST-*), §9 (AC-CAT-*), §10 (AC-MODEL-08), §11
(AC-GITREPO-03/10), and the decisions of 2026-12-10:

| `00` §13 decision | AC IDs |
|---|---|
| 13.1 Harness (kagent default; Claude/Codex only when needed) | AC-WORKER-15, AC-WORKER-16 |
| 13.2 MCP tools / Skills in the default AgentTemplate, not console-editable | AC-WORKER-17, AC-WORKER-18, AC-WORKER-19, AC-NEUT-05 |
| 13.3 Reasoning effort (adaptive thinking + `output_config.effort`) | AC-MODEL-10, AC-MODEL-11, AC-MODEL-12, AC-MODEL-13 |
| 13.4 Agent tools `curl` and `git` | AC-GITREPO-13 (and every egress/git probe) |
| 13.5 Contains relations | AC-PERM-15, AC-PERM-16, AC-PERM-20, AC-PERM-30, AC-PERM-31; withdrawn AC-PERM-14/17/18 |
| 13.6 Console purely for setup; proxy → agentgateway → Runtime Agent | AC-INVOKE-12, AC-INVOKE-15…22, AC-HOOK-01, AC-HOOK-16, AC-AUTH-02, AC-AUDIT-09, AC-NFR-10/11, AC-OBS-01/02, AC-UI-01; withdrawn AC-INVOKE-01…11, AC-PERM-22, AC-AUDIT-04, AC-NFR-05 |
| 13.7 Endpoint URLs `<base-url>/<worker>-<model>` | AC-INVOKE-13, AC-INVOKE-14, AC-INVOKE-23, AC-WORKER-06 |
| 13.8 Credentials read and written via ESO, incl. pre-existing entries | AC-CRED-01, AC-CRED-02, AC-CRED-16…19, AC-CRED-13; withdrawn AC-CRED-11 |
| 13.9 Branch rules: reminder, convention, no enforcement | AC-GITREPO-11, AC-GITREPO-12, AC-GITREPO-06; withdrawn AC-GITREPO-07 |
| 13.10 Webhook 404 vs 401 accepted | AC-HOOK-08, AC-HOOK-17 |
| 13.11 ConfigMap storage behind a modular backend | AC-GITOPS-10…13, AC-NEUT-01, AC-NEUT-06 |

---

## 8. Spec items not (fully) testable

| Item | Status | Reason |
|---|---|---|
| FR-114 (map GitRepositories to kagent workspaces) | Not tested | Future behaviour (kagent 1.2 multi-repo); not MVP. |
| FR-042 (value write is write-only for those who cannot see it) | Not independently testable | Vacuous under the MVP matrix: anyone allowed to write a value can also see it (both governed by adminEdit). Covered implicitly by AC-PERM-23/25. |
| FR-080…FR-086, UC-9, UI-10, NFR-043 | Withdrawn in `02` (2026-12-10) | The console does not invoke agents (inputs §13.6); the corresponding ACs are withdrawn and replaced by AC-INVOKE-12…23. |
| FR-113 branch-name enforcement | Not tested (by decision) | Inputs §13.9: the console does not enforce branch names; only the reminder (AC-GITREPO-11) and the convention in the instructions (AC-GITREPO-12) are tested. Provider-side rules are the admin's responsibility. |
| FR-088 caller authentication for non-webhook agent calls | Partially (test parameter) | How the inbound auth proxy authenticates internal/external callers is open (Q-31, I-17); AC-INVOKE-15…18 use the test caller credential of §2.4, AC-INVOKE-22 follows the Q-31 decision. |
| FR-054 for non-Claude providers | Not tested | MVP Models are Claude only; how a multi-provider harness interprets the level is open (Q-33). |
| FR-079 Skills presets | Depends on the platform | AC-WORKER-17 needs a Skill source the platform's default AgentTemplate can reference and the agent can reach (`06` GAP-28). |
| Streamed "thinking" in sync-streaming | Not tested | The kagent harness emits no thinking deltas (`06` GAP-16); AC-INVOKE-17 asserts incremental delivery only. |
| UC-14 step 3 "Runtime Agents restarted if required" | Not observable as such | Black-box tests observe only that the new value is used within `T_rotate`. |
| NFR-012 (another runtime needs only a new adapter) | Inspection proxy only | Cannot be demonstrated with a single runtime; AC-NEUT-01/02/04/05/06 check the preconditions. |
| FR-137 (Storage Backend can be switched to CRDs / kro / Crossplane) | Inspection only (AC-NEUT-06) | Only the ConfigMap backend exists in the MVP (`06` GAP-31). |
| NFR-030 (99 % monthly availability) | Not an acceptance test | Operational SLO measured in production; only the stateless-restart part is tested (AC-NFR-08/09). |
| NFR-051 (90-day audit retention) | Inspection of configuration | Actual retention cannot be observed within a test run. |
| NFR-007, NFR-011, NFR-060 (internal structure) | Inspection only | Black-box tests cannot prove where logic lives. |
| FR-121 (template upgrades) | Manual (AC-CAT-14) | Requires a second template version. |
| FR-098 replay window | Not tested | Marked optional in the spec. |
| UC-5 (2b) push-rights probe | Not tested | Optional, proposed, no defined observable outcome. |
| Q-19 model-name mapping (`sonnet-medium`, `opus-medium`) | Not testable | Naming decision, not behaviour. |
| Cloud provider (AWS) connector | Manual only (AC-CAT-13) | Needs a sandbox account; request signing is `06` GAP-19 (§9 I-10). |

---

## 9. Issues found in the spec / ADRs (for resolution before MVP acceptance)

| ID | Issue | Affected | Suggested resolution | Status |
|---|---|---|---|---|
| I-1 | FR-136/Q-15 propose committing Runtime-Adapter output manifests to git; ADR-001 says git contains only console kinds; runtime neutrality requires the latter. | FR-136, Q-15, ADR-001, AC-NEUT-01 | Close Q-15 in favour of ADR-001. | RESOLVED — FR-136/Q-15 closed in favour of ADR-001; AC-NEUT-01 revised for ConfigMap storage (inputs §13.11). |
| I-2 | No requirement says how a Runtime Agent learns the agent-visible address of its Connections. | FR-070, FR-090, FR-091 | Add an FR. | RESOLVED — FR-102 (proposed, Q-23); `06` §5.2. |
| I-3 | No requirement defines the agent capabilities (HTTP requests, git) needed for API calls through Connections and clone instructions. | §1.5, FR-103, FR-112 | Add an FR for the MVP tool set. | RESOLVED in spec — FR-103 decided (inputs §13.4, Q-24): `curl` and `git` assumed in the harness image, fallbacks (a) preparation step, (b) image layer. Residual risk OPEN: stock kagent harness images lack `curl` and no preparation hook exists (`06` GAP-27, I-06-16); AC-GITREPO-13 verifies. |
| I-4 | FR-072 said creating a Model can create a duplicate Runtime Agent name. | FR-072, UC-7 | Drop the Model-creation clause. | RESOLVED. |
| I-5 | FR-112 appended clone instructions for `ro-api` GitRepositories. | FR-110, FR-112 | Clone instructions only for `ro-git`/`rw-branch`. | RESOLVED (Q-23); AC-GITREPO-03. |
| I-6 | No status code for blocked deletes; no runtime behaviour for git/ArgoCD outages; no sync timeout. | FR-031, FR-131, FR-134, UC-1 | 409; 503 for mutations; sync timeout. | RESOLVED — §2.4, AC-GITOPS-04/05. |
| I-7 | UC-2 did not cover a commit failure after the value was written (orphan value). | UC-2, FR-131 | Compensation. | RESOLVED — UC-2 5c. |
| I-8 | UC-10 returns 404 for an unknown Webhook ID but 401 for a bad signature on a known one (Webhook ID enumeration). | UC-10, FR-096, FR-098 | Accept consciously or return a uniform status. | RESOLVED 2026-12-10 — accepted as proposed (inputs §13.10, Q-25); AC-HOOK-17 added, AC-HOOK-08 no longer requires an opaque body. |
| I-9 | No timing targets for Runtime Agent readiness, Credential rotation propagation or webhook config reload. | FR-044, FR-075, FR-100 | Add targets; tests use `T_ready`, `T_rotate`, `T_reload` (§2.4). | OPEN — product targets (Q-20); tests keep the §2.4 defaults. |
| I-10 | Several Connector targets cannot be expressed with static header injection plus path/method rules (AWS SigV4, EKS short-lived tokens, SonarQube query scoping, ES multi-index endpoints, GHCR redirects). | §4.11, FR-090, FR-092 | Per Connector, state which restriction is enforced by egress rules vs by the credential's own scope. | OPEN — Q-22 plus spike for `06` GAP-19. |
| I-11 | NFR-043 was measured from the runtime's first event. | NFR-043 | Redefine. | SUPERSEDED 2026-12-10 — NFR-043 withdrawn (console relays no streams); AC-NFR-05 withdrawn; a proxy streaming target is part of Q-30. |
| I-12 | kagent ModelConfig has no Anthropic reasoning field, so FR-050's reasoning level could not be applied. | FR-050, Q-19 | Product decision. | RESOLVED 2026-12-10 — reasoning must be applied (inputs §13.3, FR-054) via the per-Model LLM route (`06` §3.2); AC-MODEL-05 withdrawn, AC-MODEL-10…13 added. Residual risks in I-19. |
| I-13 | rw-branch restriction cannot be enforced at the egress layer. | FR-113, Q-14 | Provider-side rules. | RESOLVED 2026-12-10 — no console enforcement (inputs §13.9); AC-GITREPO-07 withdrawn; reminder and convention tested (AC-GITREPO-11/12). |
| I-14 | The generated webhook-secret Credential is always adminEdit, so users cannot rotate it even on a user-managed Connection. | UC-4, UC-16 | Inherit flags from the Connection, or document. | OPEN — Q-26. |
| I-15 | ADR-007 rendered prompts through kagent templating (template injection risk). | ADR-007, FR-063 | Include verbatim. | RESOLVED — AC-PROMPT-10. |
| I-16 | FR-141 says the values MUST include the internal and external agent base URLs, but UC-18 1b describes a base URL that is not configured ("omitted with a hint"). | FR-141, UC-18 (1b) | Either make one base URL optional in FR-141 (then AC-INVOKE-23 applies) or drop UC-18 1b (then AC-INVOKE-23 is withdrawn and AC-INST-04 (d) covers a missing URL). | RESOLVED 2026-12-10 — internal base URL mandatory, external base URL optional (external agent access may be disabled, `04` D-Q-21): FR-141, FR-087, FR-078, UC-18 (precondition, 1b), UI-17 updated in `02`; AC-INVOKE-23 now covers a missing external base URL; AC-INST-04 (e) covers a missing internal base URL. |
| I-17 | Caller authentication on the agent endpoints is undecided (Q-31); the MVP-must agent-call ACs need a test caller credential, and the proposed Q-31 answer rejects direct agent calls on the external base URL, so only internal calls are verifiable. | FR-088, Q-31, AC-INVOKE-15…18/22, AC-INST-10 | Decide Q-31 (at least for the MVP test environment). | OPEN (new 2026-12-10). |
| I-18 | Ownership of the inbound auth proxy is open (Q-30, `06` I-06-12): whether it is part of the SUT (console Helm release) or a provided component affects AC-INST-01 and who must fix proxy defects. | §3.1, Q-30 | Decide Q-30. | OPEN (new 2026-12-10). |
| I-19 | Reasoning: `06` gates injection behind a Helm flag defaulting to `false` until `06` GAP-01 is verified, while inputs §13.3 makes reasoning a requirement; `06` reports `SettingsApplied=False, ReasoningDisabledByPlatform` although UI-19 says "no 'not applied' indicator"; and the kagent harness drops thinking blocks in tool loops (`06` I-06-15), which may make the Anthropic API reject multi-turn tool use. | FR-054, UI-19, `06` §3.2, GAP-01 | Acceptance requires AC-MODEL-10/12 to pass with the flag enabled; align UI-19 and `06` on whether a disabled flag is shown; default the flag to `true` once the spike passes. | PARTLY RESOLVED 2026-12-10 — display aligned: with the flag off the Model reports the informational condition `SettingsApplied=False, ReasoningDisabledByPlatform`, shown on the Model detail page (`02` UI-19, `05` §3.2, `04` I-22); AC-MODEL-11/13 updated. OPEN: the flag default (`true` once GAP-01 / I-06-15 spike passes) and the thinking-block risk; acceptance still requires AC-MODEL-10/12 with the flag enabled. |
| I-20 | The harness-override denial reason `harnessOverrideAdminOnly` (`05` DM-INV-27) is not in FR-023's list of reasons, and the admin-only override itself is proposed (Q-32). | FR-023, FR-077, Q-32 | Add the reason to FR-023 or map it to `adminEdit`/`flagsAdminOnly`. | RESOLVED 2026-12-10 — FR-023 lists `harnessOverrideAdminOnly` and the admin-only harness override (`04` §4.2.2); AC-PERM-27 and AC-WORKER-16 trace FR-023. The admin-only override itself remains proposed (Q-32). |
| I-21 | adminRelate on Prompt and Credential has no effect (FR-018, Q-28), yet inputs §3 describes an admin creating a Credential "with adminEdit and adminRelate unset so a developer can manage it". | FR-018, Q-28, inputs §3 | Confirm Q-28 (the developer's ability to rebind depends on the containing object's adminRelate). | RESOLVED 2026-12-10 per inputs §13.5 (and the supersession note in inputs §3): adminRelate is owned by containing objects and has no effect on kinds that contain nothing (Prompt, Credential) — stated in `02` FR-018/UC-16/Q-28, `05` §1.3 and the glossary; the developer's ability to rebind depends on the containing object's adminRelate. AC-PERM-30 asserts it (incl. the disabled checkbox, proposed `05` DM-Q-12). |
| I-22 | Inline text in a Worker chain: `02` FR-017/FR-018 treat the whole chain (incl. inline text) as a contained list protected by the Worker's adminRelate, while `05` AS-2 governs inline text content by adminEdit only (only its position by adminRelate). | FR-017, FR-018, `05` §1.3 | Align `05` with `02` (or state the exception in `02`). AC-PERM-15 does not assert editing inline text in place. | RESOLVED 2026-12-10 — inline text is part of the Worker's spec: content governed by the Worker's adminEdit, chain composition (add/remove/move of any item, incl. inline) by the Worker's adminRelate; aligned in `02` FR-017/FR-018/UC-12/UI-6, `05` AS-2/§6/DM-INV-12 (DM-Q-14 closed) and the glossary; AC-PERM-15 now asserts both. `04` §4.2.2 step 3 (PolicyEngine diff over the `promptRef` subsequence only) still to align. |

---

## 10. Exit criteria for MVP acceptance

The MVP is accepted when **all** of the following hold, evidenced in one test report for one
release candidate (chart version and image digests recorded):

1. **All MVP-must ACs pass** (168 active, plus the MVP-must part of AC-INST-10; withdrawn ACs are
   not executed): automated ones in two consecutive full runs on a freshly installed environment
   (AC-INST-01 from an empty GitOps repo), manual ones once with recorded evidence (screenshots,
   logs, commit SHAs).
2. **MVP-should ACs** (69 active): ≥ 90 % pass; each failing or skipped one has a waiver signed
   off by the product owner (reason, follow-up ticket).
3. **Permission matrix**: all 46 active rows of §6 pass in every applicable column, including the
   three "no effect" rows (AC-PERM-29); the contains-relation ACs AC-PERM-15, -16, -30, -31 pass.
4. **Secret hygiene**: AC-CRED-13 (GitOps history) and AC-NFR-01 (logs, telemetry, events,
   responses, ConfigMaps, browser storage) are clean on the final run; no exceptions.
5. **Setup-only console and call path**: AC-INVOKE-12 (no invocation record or function) and
   AC-INVOKE-13…18 pass — endpoint URLs as decided (incl. the `https://api.example.com/agent` →
   `…/review-haiku-low` example), sync, async and sync-streaming calls made by the test harness
   through inbound auth proxy → agentgateway → Runtime Agent, and rejection of unauthenticated
   callers.
6. **End-to-end correlation**: AC-OBS-01 passes, showing one trace across inbound auth proxy →
   agentgateway → Runtime Agent (kagent) → LLM route / egress → `echo-origin` for a single agent
   call.
7. **Runtime neutrality and storage**: AC-NEUT-01, AC-NEUT-02 and AC-GITOPS-10…12 pass (git holds
   only console ConfigMaps; status only in the status namespace).
8. **Decisions of 2026-12-10**: AC-WORKER-15 and -17 (harness default, read-only presets),
   AC-MODEL-10…12 (reasoning with the Helm flag enabled and disabled, incl. a real-model tool loop),
   AC-GITREPO-11…13 (reminder, convention, `curl`/`git`), AC-CRED-02/16/17 (existing entries read
   and written via ESO) and AC-HOOK-16/17 pass.
9. **Connector catalog**: every MVP Connector of inputs §9 has at least one passing AC
   (AC-CAT-02…13), including the manual real-instance smoke runs for EKS, SonarQube, Nexus and AWS.
10. **MVP ingress profile**: AC-INST-10 passes on AWS API Gateway → agentgateway on EC2/kind.
11. **No open defects** of severity 1 (security, data loss, secret exposure) or severity 2
    (MVP-must function broken without workaround).
12. **Traceability**: §7 shows no uncovered MVP UC/FR/NFR/UI other than those justified in §8.
13. **Open questions**: every Q-n that an MVP-must AC depends on as a test parameter (§2.4) is
    confirmed, or the AC/parameter has been updated to the product owner's answer; the open issues
    of §9 (I-9, I-10, I-14, I-16…I-22) are decided (`09-open-questions.md`); the verification
    items the MVP-must ACs depend on have passed: `06` GAP-01 / V-16…V-18 (reasoning through the
    LLM route), GAP-27 (agent tools), GAP-29 / V-23 (ESO read/write of existing entries) and
    GAP-30 / V-19 (A2A through proxy and agentgateway), plus the blocking spikes of `07` §6.

---

## 11. Assumptions

| ID | Assumption |
|---|---|
| A-1 | Every UI action has a REST API equivalent and the API publishes an OpenAPI document (spec §3 notation; AC-NEUT-02). |
| A-2 | Runtime Agents on the default kagent harness have a shell tool that a model can drive by tool calls, with `curl` and `git` available (FR-103 decided, inputs §13.4; verified by `06` GAP-27 and AC-GITREPO-13), so `stub-llm` can script egress and git probes. |
| A-3 | The console publishes, per Worker, the agent-visible address of each attached Connection/GitRepository (FR-102, proposed). |
| A-4 | The egress path can be configured to trust the test CA of `echo-origin`. |
| A-5 | The test environment collects Runtime Agent and inbound auth proxy stdout logs into Loki (kagent logs are not exported over OTLP, `research/kagent.md` §7). |
| A-6 | The console API returns the trace ID of each request (response header or body); the inbound auth proxy accepts and propagates a caller-supplied W3C `traceparent` (FR-151). |
| A-7 | `stub-llm` is reachable as a Model inference endpoint through the per-Model LLM route like real Models (FR-053, `06` §3.2), and the route can be configured to trust its test CA. |
| A-8 | The harness may inject faults: scale ArgoCD, console and proxy workloads, block network paths with NetworkPolicies, revoke credentials, and delete runtime objects and status ConfigMaps. |
| A-9 | Runtime Agents are observable as cluster objects named `<worker-name>-<model-name>` (inputs §4), so fan-out can be verified without naming internal components. |
| A-10 | The test harness can act as an authenticated caller of the inbound auth proxy (test caller credential and network position per Q-31, §2.4). |
| A-11 | The test secret/ESO store is backed by a provider that supports ESO `PushSecret` and pre-created entries (inputs §13.8; `06` GAP-29). |
| A-12 | The platform's default AgentTemplate can be configured through the fixture Helm values to include the `stub-mcp` tool and the `adc-test-skill` Skill (inputs §13.2; `06` §3.6.1). |
| A-13 | The Helm values expose a switch for reasoning injection (`06` §3.2), so AC-MODEL-10/11 can run with it enabled and disabled. |
