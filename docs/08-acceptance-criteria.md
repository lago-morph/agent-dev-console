# 08 — Acceptance Criteria (full system, MVP)

Status: draft for review. Authoritative inputs: `00-inputs.md`. Terminology: `01-glossary.md`
(used exactly). Requirement IDs (UC-n, FR-nnn, NFR-nnn, UI-n, Q-n): `02-spec.md`. Proposed
architecture: `03-architecture-decisions.md`. Runtime facts: `research/kagent.md`,
`research/agentgateway.md`. Secret providers are never named; the generic term is **secret/ESO**.

---

## 1. Scope

These acceptance criteria (ACs) define when the MVP of the developer console is accepted. They
are written **black-box** against five observation surfaces only:

1. the console **UI** (browser),
2. the console **REST API** (every UI action has an API equivalent, spec §3),
3. the **GitOps repo** (commits, manifests, history),
4. **cluster objects** (read-only inspection with `kubectl`: runtime objects, pods, Secrets
   metadata, ArgoCD Applications, events),
5. the **telemetry backends** (Loki, Thanos, Tempo) and the stub services of §3.3.

Internal component names are deliberately not used (the detailed design is still in progress).
Where an AC must refer to "the part of the system that does X" it says so functionally
(e.g., "the webhook-processing path", "the egress path").

In scope: all MVP rows of spec §1.5, all MVP use cases UC-1…UC-17, functional requirements
FR-001…FR-162, NFRs, UI requirements UI-1…UI-16, and the permission matrix (spec §5).
Out of scope: items marked "No" for MVP in spec §1.5 (Skills, MCP servers, internal inbound
OIDC/JWT auth, CSI volumes, kagent workspaces) and the correctness of the provided platform
components (kagent, agentgateway, ArgoCD, ESO, IdP, telemetry backends) except where the console
depends on them for an observable outcome.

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

* **Effective system prompt** — the system prompt text received by the stub model
  (`stub-llm`, §3.3) in an inference request from a Runtime Agent. It is the black-box
  observation point for prompt chaining and GitRepository clone instructions.
* **Egress probe `<METHOD> <target>`** — an invocation of a Runtime Agent backed by a stub Model
  whose script makes the Runtime Agent issue exactly one HTTP request (`#script:http`, §3.3) to
  `<target>`, using the agent-visible address that the console publishes for the Connection
  (see Assumption A-3), and report the status code it observed.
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
| `T_reload` (webhook config change effective) | `T_sync` + 60 s | FR-100, not quantified |
| Name length limits Worker / Model / others | 40 / 22 / 63 | FR-030, Q-1 |
| Prompt / rendered prompt size limits | 64 KiB / 256 KiB | FR-060, FR-067, Q-9 |
| Webhook URL | `<external-endpoint-url>/webhooks/<connection>/<webhook-id>` | FR-097, Q-11 |
| Webhook payload limit | 1 MiB | UC-10 3c, Q-12 |
| Webhook failure rate limit | 10 / min / source | NFR-005 |
| Sync timeout (test override) | 20 s via Helm values (default 300 s) | FR-081 |
| Shared-secret entropy | ≥ 256 bits | FR-043 |
| Delete-blocked status code | 409 | FR-031 (proposed) |
| Stale-version status code | 409 | FR-034, Q-16 |
| GitOps sync timeout (`Committed`/`Syncing` → `Error/SyncTimeout`) | 10 min (Helm `gitops.syncTimeout`) | FR-134, 04 §6.1 (proposed) |

---

## 3. Test environment

### 3.1 System under test (SUT)

The SUT is **the console Helm release** installed with the fixture values file (§4.1) into a
test cluster that already provides:

| Component | Role in tests |
|---|---|
| Kubernetes cluster (kind for CI; EC2-hosted kind behind AWS API Gateway for the MVP-profile manual run) | Hosts everything below |
| kagent (version recorded in the test report; research baseline `main` @ a7a377f2, API `v1alpha3`) | Runtime for Runtime Agents |
| agentgateway (research baseline v1.8.1) | Egress path and inbound ingress |
| ArgoCD | Syncs the GitOps repo |
| ESO + one secret/ESO store | Holds all secret values |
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
(Anthropic Messages API, incl. streaming SSE with thinking blocks).

* Rejects requests whose API key is not the canary of Credential `stub-inference` (401);
  records every request (headers, system prompt, messages incl. tool results, `max_tokens`,
  thinking/reasoning parameters, `traceparent`).
* Behaviour is scripted by a directive in the last user message:
  `#script:answer <text>`, `#script:echo-system` (answer = effective system prompt),
  `#script:http <METHOD> <connection> <path> [header=value]` (emit one tool call that makes the
  Runtime Agent perform that HTTP request, then answer with the observed status code),
  `#script:git <clone|fetch|push> <gitrepository> [branch]`,
  `#script:delay <seconds>`, `#script:stream <n> <interval-ms>` (n thinking events then n answer
  tokens, each timestamped), `#script:fail`.
* Exposes recorded requests to the harness (`GET /_records`).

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
`main` and allowing pushes only to `kagent/**` for the rw token, and a GHCR package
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
repo URL + git credential ExternalSecret reference, internal and external endpoint URLs
including a path (`https://adc.test/console`), **default Webhook ID `adc-default`**, ingress
profile, IdP issuer/client id/client-secret reference, admin group `adc-admins`, OTLP endpoint,
Grafana link templates, runtime adapter `kagent`, sync timeout 20 s, secret/ESO store reference.

### 4.2 Credentials

| Name | Type | Flags (E=adminEdit, C=adminConnect, R=adminRelate) | Used by |
|---|---|---|---|
| `stub-inference` | api-key | E | Models `stub-*` |
| `anthropic-inference` | api-key (reference to existing secret/ESO entry) | E | Models `haiku-low`, `haiku-high`, `fable` |
| `echo-a-token`, `echo-b-token`, `echo-c-token` | bearer-token | E | echo Connections |
| `github-ro-token`, `github-rw-token` | bearer-token | E | GitRepositories, GitHub Connections |
| `dev-managed` | generic | none (admin unticked E and R) | user-managed (UC-16) |
| `restricted-token` | bearer-token | C | adminConnect test |
| `pinned-token` | bearer-token | R | adminRelate test |
| webhook secrets | webhook-shared-secret | E | generated for `hook-main`, `hook-default` |

### 4.3 Models

| Name | Endpoint / model id | Reasoning / token limit | Flags |
|---|---|---|---|
| `stub-a` | `https://stub-llm.test` / `stub-1` | low / 1024 | E |
| `stub-b` | same / `stub-1` | high / 2048 | E |
| `stub-open` | same | low / 1024 | none (admin cleared E) |
| `stub-locked` | same | low / 1024 | E, C |
| `stub-pinned` | same | low / 1024 | E, R |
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

### 4.6 Workers (baseline, created by `bob` unless stated)

| Name | Chain | Models | Connections / GitRepositories | Mode | Flags |
|---|---|---|---|---|---|
| `at-alpha` | `p-base`, inline `INLINE-1`, `p-style` | `stub-a`, `stub-b` | `echo-a-items`, `echo-a-admin` | sync | none |
| `at-beta` | `p-base` | `stub-a` | `echo-a-items` | sync | none |
| `at-stream` | `p-base` | `stub-a` | — | sync-streaming | none |
| `at-async` | `p-base` | `stub-a` | — | async | none |
| `at-locked` | `p-base` | `stub-a` | — | sync | E (by alice) |
| `at-rel-src` | `p-base` | `stub-a` | `echo-a-items`, `gh-test-ro` | sync | R (by alice) |
| `at-hook` | `p-base` | `stub-a`, `stub-b` | `hook-main` (inbound) | sync | none |
| `at-real` | `p-base` | `haiku-low`, `haiku-high` | `gh-test-ro` | sync | none |

A **bulk fixture** of 500 objects (mixed kinds, generated) exists only for performance tests.

---

## 5. Acceptance criteria

### 5.1 Installation and bootstrap via Helm (AC-INST)

#### AC-INST-01 Fresh install reaches a usable state
*Trace:* UC-1, FR-140, FR-141, FR-142, NFR-021 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** a test cluster with the provided platform components (§3.1), an empty GitOps repo, all
  referenced secrets present in secret/ESO, and the fixture values file (§4.1)
- **When** the operator runs `helm install` with that values file
- **Then** all workloads of the release become Ready within 10 minutes, the liveness and readiness
  endpoints answer 200 without authentication, the UI loads at the configured external URL
  including its path (`https://adc.test/console`), and the console's own metrics appear in Thanos.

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
  (c) no GitOps repo URL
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
- **Given** (a) the MVP profile: AWS API Gateway → agentgateway on an EC2 instance running kind;
  (b) the dev profile: Cloudflare tunnel → kind on a home machine
- **When** a tester logs in, invokes `at-beta`, and `hook-sender` sends a valid webhook to
  `at-hook` through the public endpoint
- **Then** in each profile the UI works over TLS, the invocation succeeds and the webhook returns
  202.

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
- **When** it opens the UI and calls every documented API endpoint (list, get, create, reveal,
  invoke)
- **Then** the UI redirects to the IdP; every API call returns 401 with no object data in the body.

#### AC-AUTH-02 Exempt endpoints
*Trace:* FR-001 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** the anonymous client
- **When** it calls the health endpoints and a webhook URL (with a valid signature)
- **Then** health returns 200 and the webhook is processed (AC-HOOK-01) without any OIDC token.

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

Fixtures per kind used by the parameterised ACs below (flag set / flag unset):

| Kind | adminEdit set | adminEdit unset | adminConnect set | adminRelate set |
|---|---|---|---|---|
| Worker | `at-locked` | `at-alpha` | (no effect, AC-PERM-21) | `at-rel-src` |
| Prompt | `p-locked` | `p-base` | `p-restricted` | `p-safety` |
| Model | `stub-a` (default) | `stub-open` | `stub-locked`, `fable` | `stub-pinned` |
| Connection | `echo-a-items` (default) | `echo-userconn` | `echo-b-ro` | `echo-relate`, `echo-userconn-rel` |
| GitRepository | `gh-test-ro` (default) | `gh-test-open` | `gh-test-restricted` | `gh-test-pinned` |
| Credential | `echo-a-token` (default) | `dev-managed` | `restricted-token` | `pinned-token` |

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
*Trace:* FR-017, FR-020, UC-12 (c), UI-6, §5 matrix (relate-edit rows) · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** Worker `at-rel-tgt` (flags unset) that contains `p-safety`, `stub-pinned`,
  `echo-relate` and `gh-test-pinned` (each adminRelate set)
- **When** `bob` tries (API and UI) to remove each of them, replace `p-safety` with `p-base`, and
  change the inbound/outbound usage of `echo-relate`
- **Then** each API request returns 403 `adminRelate` naming the association; in the UI each item
  shows a lock and disabled remove/edit controls with an explanation naming the side that carries
  the flag; `alice` can perform each change.

#### AC-PERM-15 adminRelate on the source protects all its associations
*Trace:* FR-017, FR-019, §5 matrix (Worker relate-edit) · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-rel-src` (adminRelate set, adminEdit unset) with `p-base`, `stub-a`,
  `echo-a-items`, `gh-test-ro`
- **When** `bob` tries to remove or replace any of these associations
- **Then** each is rejected with 403 `adminRelate`; `bob` can still change a non-association field
  (description) successfully.

#### AC-PERM-16 adminRelate on Credential bindings
*Trace:* FR-017, FR-020, §5 matrix (Credential, Connection and Model relate-edit) · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** (a) `echo-userconn` (flags unset) whose rule is bound to `pinned-token`
  (adminRelate set) — bound by `alice`; (b) `echo-userconn-rel` (adminRelate set) bound to
  `dev-managed`
- **When** `bob` unbinds or rebinds the Credential in (a) and in (b), and changes the path rule
  of the bound rule in (b)
- **Then** all are rejected with 403 `adminRelate`; `bob` can still edit the description of
  `echo-userconn-rel`.
- **And given** Model `at-model-rel` created by `alice` with adminEdit unset and adminRelate set,
  bound to `stub-inference`, **when** `bob` changes its inference Credential and, separately, its
  token limit, **then** the Credential change returns 403 `adminRelate` and the token-limit change
  succeeds.

#### AC-PERM-17 adminRelate does not block adding; the new association is protected
*Trace:* FR-018, Q-2 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** Worker `at-add` (flags unset) and `p-safety` (adminRelate set, adminConnect unset)
- **When** `bob` adds `p-safety` to the chain and saves, then tries to remove it
- **Then** adding succeeds; removing returns 403 `adminRelate`.

#### AC-PERM-18 Protected chain items keep relative order
*Trace:* FR-020, Q-2 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** a Worker chain `[p-base, p-safety, p-style]` with `p-safety` protected
- **When** `bob` inserts inline text before `p-safety`, moves `p-style` to the top, removes
  `p-base`; then tries to move `p-safety` relative to another protected item
- **Then** the first three changes succeed; the last returns 403 `adminRelate`.

#### AC-PERM-19 Composite checks
*Trace:* FR-019, §5 note 2 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-locked` (adminEdit set) and attachable resources (`p-style`, `stub-b`)
- **When** `bob` attaches them to `at-locked`
- **Then** 403 `adminEdit` (the source is not editable) even though the targets are not
  adminConnect.

#### AC-PERM-20 Deleting a Worker with protected associations
*Trace:* FR-021, UC-13 (1b), Q-2 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** `at-rel-tgt` (adminEdit unset) containing protected associations
- **When** `bob` deletes it; then `alice` deletes it
- **Then** `bob` receives 403 `adminRelate`; `alice` succeeds.

#### AC-PERM-21 adminConnect on a Worker has no effect
*Trace:* FR-015, Q-3, §5 matrix (Worker connect) · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** `alice` sets adminConnect on `at-beta`
- **When** `bob` edits `at-beta` and invokes its Runtime Agent
- **Then** both succeed; the checkbox shows the set state greyed out.

#### AC-PERM-22 Invocation is not an edit
*Trace:* FR-080, Q-4, §5 matrix (Worker invoke) · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** `at-locked` (adminEdit set) and `at-rel-src` (adminRelate set) with Ready Runtime
  Agents
- **When** `bob` invokes each
- **Then** both invocations succeed.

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
- **Given** the denied requests of AC-PERM-03…AC-PERM-25
- **When** their responses, the UI messages, metrics and audit stream are examined
- **Then** each response is 403 with one of the reasons `adminEdit`, `adminConnect`,
  `adminRelate`, `adminOnlyKind`, `flagsAdminOnly`, `credentialValue` and identifies the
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
- **Then** every one of the 44 matrix rows has at least one passing automated test for each of
  its applicable columns (admin, user flag unset, user flag set).

### 5.4 Credential lifecycle (AC-CRED)

#### AC-CRED-01 Admin creates a Credential with a console-managed value
*Trace:* UC-2, FR-040, FR-041, FR-130 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `alice`
- **When** she creates Credential `at-cred` (type `bearer-token`) entering a canary value
- **Then** one commit adds a manifest that contains only metadata and a reference to the
  secret/ESO entry (no value, no `kind: Secret` with `data`/`stringData`); the value is
  retrievable from the secret/ESO store by the harness; the Credential status becomes resolved
  (`Ready`) with a last-refreshed time; list/get responses contain no value.

#### AC-CRED-02 Credential referencing an existing secret/ESO entry
*Trace:* UC-2 (step 2), FR-040, Q-6 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** an entry pre-created in the secret/ESO store by the harness
- **When** `alice` creates Credential `at-cred-ref` referencing it (no value entered)
- **Then** the Credential resolves (`Ready`) and a Connection bound to it injects that value at
  `echo-origin`.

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
- **Then** within `T_rotate` invocations of `at-beta-stub-a` succeed again and `stub-llm` records
  the new key.

#### AC-CRED-09 Regenerate a webhook secret
*Trace:* UC-14 (steps 1, 4, 4a), FR-044, FR-100 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `hook-sender` succeeds against `at-hook` with the current `hook-main` secret
- **When** `alice` clicks Regenerate on the `hook-main` secret
- **Then** the new value is displayed once with a reminder linking the "URL to config on the
  other end"; within `T_reload` requests signed with the new secret return 202 and requests
  signed with the old secret return 401 (unless the overlap window of AC-CRED-10 is configured).

#### AC-CRED-10 Optional overlap window for webhook secrets
*Trace:* UC-14 (4a), Q-13 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** an overlap window of 5 minutes is configured
- **When** the secret is regenerated
- **Then** both old and new secrets are accepted during the window and only the new one after it.

#### AC-CRED-11 Externally managed values
*Trace:* UC-14 (1a), Q-6 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** `anthropic-inference` references an existing entry
- **When** `alice` opens it
- **Then** Rotate offers only "Force refresh"; triggering it causes ESO to refresh and the status
  last-refreshed time to update.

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
*Trace:* FR-050, Q-19 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** `stub-a` (low) and `stub-b` (high)
- **When** their Runtime Agents are invoked
- **Then** either `stub-llm` records reasoning/thinking parameters that differ according to the
  level, or the Model status states that the reasoning level is not applied by the runtime
  (condition `SettingsApplied=False`, reason `ReasoningNotSupported`, `unappliedSettings` listing
  `spec.reasoningLevel`; ADR-008, `06` GAP-01 — the expected outcome on kagent today); silent
  ignoring is a failure.

#### AC-MODEL-06 The inference Credential is never exposed to the Runtime Agent
*Trace:* FR-053, FR-094, NFR-003 · *Priority:* MVP-must · *Verify:* automated e2e + inspection
- **Given** `at-beta-stub-a` is Ready and `stub-llm` authenticates requests with the
  `stub-inference` canary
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
  Runtime Agent, each `Ready`; the cluster contains exactly three runtime agent objects with
  those names and no other runtime agent derived from `at-fan`; each answers an invocation using
  its own Model (`stub-llm` records requests from the two stub Runtime Agents with their own
  `max_tokens`).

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
*Trace:* UC-8, FR-073, UI-8, UI-10, inputs §4 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `bob` fills a new Worker `at-zero` with `hook-main` inbound and no Models
- **When** he clicks Save
- **Then** the warning "No Models selected — this Worker will have no runnable agents." is shown
  with Save anyway / Cancel; Cancel returns to the form with no commit; Save anyway commits; the
  Worker has zero Runtime Agents (none in the cluster); the invocation panel is disabled with the
  same explanation; an API invocation is rejected; its webhook URL returns 404 (AC-HOOK-08).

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
  status; invoking it returns not found.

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
  system prompt, egress probe, invocation mode).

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

### 5.8 Connection and egress (AC-EGRESS)

All probes use Runtime Agents backed by `stub-*` Models (§2.3). `echo-origin` is cleared before
each AC.

#### AC-EGRESS-01 Allowed path and method succeed with an injected credential
*Trace:* FR-090, FR-092, FR-094, NFR-003, inputs §1 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-beta` (Connection `echo-a-items`)
- **When** `at-beta-stub-a` probes `GET /items/42` and `POST /items` (Connection `echo-a-items`)
- **Then** both are allowed; `echo-origin` records each with `Authorization: Bearer <echo-a-token
  canary>`; the tool result and answer received by `stub-llm` contain no canary.

#### AC-EGRESS-02 Disallowed path is denied and logged
*Trace:* FR-091, FR-092, FR-153, UC-9 (3b) · *Priority:* MVP-must · *Verify:* automated e2e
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
*Trace:* FR-063, FR-112, UI-7, inputs §11 · *Priority:* MVP-must · *Verify:* automated e2e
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
*Trace:* FR-110, FR-113, Q-14, inputs §9 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-git` with `gh-test-rw`
- **When** the stub scripts a clone and a push of a new branch
  `kagent/at-git/stub-a/t-<run-id>`
- **Then** the branch exists on GitHub with the pushed commit; the effective system prompt
  instructs to create and push only branches under `kagent/at-git/`.

#### AC-GITREPO-07 rw-branch: other branches are protected
*Trace:* FR-113, Q-14 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** `at-git` with `gh-test-rw`
- **When** the stub scripts pushes to `main` and to `kagent/at-other/x`
- **Then** both are rejected (by egress rules and/or provider-side protection) and GitHub shows no
  change on those refs.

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

### 5.10 Inbound webhook (AC-HOOK)

#### AC-HOOK-01 Valid signature starts an async run
*Trace:* UC-10, FR-095, FR-098, FR-099, FR-084, inputs §5 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-hook` (Models `stub-a`, `stub-b`) selects `hook-main` inbound and `hook-sender`
  holds the generated secret
- **When** `hook-sender` sends a valid signed payload with a unique delivery id to the Worker's
  webhook URL
- **Then** the response is 202 with an invocation ID; the invocation appears in `at-hook`'s
  recent invocations; `stub-llm` receives a request from a Runtime Agent of `at-hook` whose input
  contains the delivery id; the audit entry has actor `webhook:hook-main`; the webhook metric
  outcome `accepted` increases.

#### AC-HOOK-02 Wrong secret → 401, no run
*Trace:* UC-10 (3b), FR-098, NFR-005 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-hook`
- **When** `hook-sender` sends a payload signed with a wrong secret
- **Then** 401; no invocation is listed and `stub-llm` receives nothing from `at-hook` within
  60 s; the failure is audited and counted.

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
- **Then** each returns 404 with a body that does not reveal which part was unknown; no run.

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
- **Then** after the 10th failure further requests receive 429 (or equivalent) until the window
  passes; failures are audited.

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
- **Given** the pods serving webhook processing are recorded (UIDs, restart counts)
- **When** `bob` adds `hook-main` inbound to a new Worker `at-hook3`, and `alice` regenerates the
  `hook-main` secret
- **Then** within `T_reload` the new endpoint accepts valid requests and the new secret is
  enforced; pod UIDs and restart counts are unchanged.

#### AC-HOOK-15 Webhook runs are async regardless of Worker mode
*Trace:* FR-084, FR-099, NFR-044 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-hook` (mode `sync`) and the stub script `#script:delay 30`
- **When** a valid webhook is sent
- **Then** 202 is returned in under 2 s with an invocation ID; the result is retrievable by that
  ID after completion.

### 5.11 Invocation modes (AC-INVOKE)

#### AC-INVOKE-01 sync
*Trace:* UC-9, FR-081, FR-084, FR-085, UI-10 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-alpha` (mode `sync`) with two Ready Runtime Agents
- **When** `bob` selects `at-alpha-stub-b` in the invoke panel and sends `#script:answer SYNC-OK`;
  and the same via API
- **Then** the panel shows a spinner then the complete answer `SYNC-OK`; the API returns the
  complete answer in one response; both show a trace ID; `stub-llm` records the request from
  `at-alpha-stub-b`.

#### AC-INVOKE-02 sync timeout
*Trace:* FR-081, UC-9 (3a) · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** the sync timeout is set to 20 s in Helm values
- **When** `bob` invokes with `#script:delay 40`
- **Then** after ~20 s an error with a trace link is shown/returned.

#### AC-INVOKE-03 sync-streaming
*Trace:* UC-9, FR-082, UI-10, inputs §4 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-stream` (mode `sync-streaming`)
- **When** `bob` invokes with `#script:stream 10 500` in the UI and via API
- **Then** the API delivers a server-sent event stream in which thinking/progress events arrive
  before answer tokens and events arrive spread over ≥ 4 s (not as one burst at the end), ending
  with a final-answer event equal to the scripted answer; the UI renders tokens incrementally with
  a collapsible "thinking" section.

#### AC-INVOKE-04 Streaming cancel
*Trace:* FR-082, UC-9 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** a running streaming invocation (`#script:stream 60 500`)
- **When** `bob` clicks Cancel
- **Then** the stream ends with a cancelled state and the invocation is reported cancelled.

#### AC-INVOKE-05 async
*Trace:* UC-9, FR-083, inputs §4 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-async` (mode `async`)
- **When** `bob` invokes with `#script:delay 30` and `#script:answer ASYNC-OK`
- **Then** an invocation ID is returned in under 2 s; status progresses `Submitted` → `Running` →
  `Succeeded`; the result `ASYNC-OK` is retrievable by ID (API) and shown in the panel; the
  invocation is listed under the Worker's recent invocations.

#### AC-INVOKE-06 async failure
*Trace:* UC-9 (3b), FR-083 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-async`
- **When** `bob` invokes with `#script:fail`
- **Then** status becomes `Failed` with a reason and trace link.

#### AC-INVOKE-07 API may request async for any Worker
*Trace:* FR-084, Q-10 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** `at-alpha` (mode `sync`)
- **When** an API client requests `async`
- **Then** an invocation ID is returned and the result is retrievable by ID.

#### AC-INVOKE-08 Not-ready Runtime Agent
*Trace:* UC-9 (1a), UI-10 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** a Runtime Agent that is not `Ready` (e.g., during initial deployment)
- **When** `bob` opens the invoke panel and calls the API
- **Then** Invoke is disabled with the status reason; the API returns an error naming the reason.

#### AC-INVOKE-09 Egress denial during an invocation is visible
*Trace:* UC-9 (3b), UC-15 (step 3) · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-beta`
- **When** `bob` invokes with `#script:http GET echo-a-items /secret/1`
- **Then** the result reports the denial with a trace link; the trace contains a span for the
  denied egress attempt naming the destination.

#### AC-INVOKE-10 Concurrency limit
*Trace:* FR-086, FR-070, Q-10 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** a Worker with maximum concurrency 1
- **When** two sync invocations with `#script:delay 20` overlap, and two async ones overlap
- **Then** the second sync returns 429; the second async is queued and completes after the first.

#### AC-INVOKE-11 Dropped stream
*Trace:* UC-9 (3c) · *Priority:* MVP-should · *Verify:* manual
- **Given** a running streaming invocation
- **When** the browser's network is interrupted for 10 s
- **Then** the panel offers to view the result asynchronously and shows it when complete.

#### AC-INVOKE-12 Invocation results are not stored in git
*Trace:* FR-130, Q-17 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** AC-INVOKE-01…06 ran
- **When** the GitOps repo log for the test window is inspected
- **Then** no commit was caused by invocations.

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
- **Given** the harness edits `p-base`'s text directly in the GitOps repo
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
- **Then** installation configuration (e.g., default Webhook ID, endpoints) appears only in the
  values file, not in the GitOps repo.

### 5.13 Deletion and reference protection (AC-DEL)

#### AC-DEL-01 Delete a Worker
*Trace:* UC-13, FR-076, UI-15 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-hook` with two Runtime Agents and an inbound webhook
- **When** `bob` clicks Delete
- **Then** the confirmation lists both Runtime Agents and the webhook URL; after confirming,
  exactly one commit removes the Worker; after sync both Runtime Agents are gone from the cluster,
  the webhook URL returns 404, and the referenced Prompt, Models and Connection are unchanged.

#### AC-DEL-02 Delete a Worker with in-flight invocations
*Trace:* UC-13 (2a) · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** an async invocation of `at-del` is running
- **When** `bob` deletes `at-del`
- **Then** the dialog warns about in-flight invocations; deletion proceeds.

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

#### AC-OBS-01 One invocation, one correlated trace across console → kagent → agentgateway
*Trace:* FR-150, FR-151, FR-085, NFR-020, G-6, UC-15 (step 3) · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** `at-beta` (Connection `echo-a-items`, Model `stub-a`)
- **When** `bob` invokes via the console API with `#script:http GET echo-a-items /items/7` and
  receives trace ID `T`
- **Then** Tempo returns trace `T` containing spans from the console, the Runtime Agent (kagent
  runtime), the model call, and agentgateway (egress), all in one trace tree; `echo-origin`
  recorded a `traceparent` header whose trace id is `T`; `stub-llm` recorded a `traceparent` with
  trace id `T`; Loki returns log lines with trace id `T` from the console, the Runtime Agent and
  agentgateway; Thanos shows the invocation counter for `at-beta`/`at-beta-stub-a` incremented.

#### AC-OBS-02 Webhook invocation correlation
*Trace:* FR-151, UC-10 (postcondition) · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** AC-HOOK-01
- **When** the invocation's trace ID is looked up
- **Then** the trace starts at the webhook-processing span and continues into the Runtime Agent
  and model call; Loki has the webhook log line with the same trace id.

#### AC-OBS-03 Denied egress in telemetry
*Trace:* FR-091, FR-153, UC-9 (3b) · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** AC-INVOKE-09
- **When** its trace, logs and metrics are queried
- **Then** a span and log line show the denied destination, Worker and Runtime Agent; the egress
  metric with outcome `denied` incremented.

#### AC-OBS-04 Structured log fields
*Trace:* FR-152 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** the suite's telemetry
- **When** Loki is queried
- **Then** console action logs carry trace id, span id and IdP subject; invocation logs carry
  Worker, Runtime Agent, Model and invocation ID; egress logs carry Connection.

#### AC-OBS-05 Minimum metric set
*Trace:* FR-153, NFR-021 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** the suite has run
- **When** Thanos is queried
- **Then** series exist for: invocations by Worker/Runtime Agent/mode/outcome; latency histograms;
  tokens in/out per Model; egress requests by Connection/outcome; webhook requests by
  Connection/outcome; API denials by reason; GitOps commit-to-sync latency.

#### AC-OBS-06 Telemetry links in the UI
*Trace:* FR-154, UC-15, UI-11 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** an invocation of `at-beta`
- **When** `bob` clicks Trace, Logs and Metrics on the invocation, the Worker and the Runtime Agent
- **Then** each opens the configured telemetry UI with the trace ID (where applicable), Worker,
  Runtime Agent and time range pre-applied, and shows matching data.

#### AC-OBS-07 Telemetry UI not configured
*Trace:* UC-15 (2a), Q-21 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** link templates removed from Helm values
- **When** `bob` opens an invocation
- **Then** the trace ID and copyable LogQL/PromQL snippets are shown.

#### AC-OBS-08 Content capture defaults
*Trace:* FR-155, Q-21 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** default settings and an invocation whose prompt contains marker `CONTENT-MARKER` and a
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
*Trace:* FR-160, FR-161, UC-14 (postcondition) · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** AC-PERM-23, AC-CRED-07, AC-CRED-09
- **When** the audit stream is queried
- **Then** each reveal, value write and rotation has an entry with actor and Credential name; a
  canary scan of the audit stream is clean.

#### AC-AUDIT-04 Invocations are audited
*Trace:* FR-160, UC-9 (postcondition), UC-10 (postcondition) · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** console and webhook invocations of the suite
- **When** the audit stream is queried
- **Then** each has an entry with actor (IdP subject or `webhook:<connection>`), Runtime Agent and
  outcome.

#### AC-AUDIT-05 Denials are audited
*Trace:* FR-160, UC-12 (postcondition), NFR-005, NFR-050 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** the 403 responses of AC-PERM and the 401 responses of AC-HOOK
- **When** the audit stream is queried
- **Then** each has an entry with actor (or source for webhooks), reason and target.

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

### 5.17 Runtime neutrality (AC-NEUT)

#### AC-NEUT-01 No runtime kinds in the GitOps repo
*Trace:* NFR-010, FR-136, Q-15, ADR-001 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** the GitOps repo after the full suite
- **When** every manifest in every commit is parsed
- **Then** no manifest has an `apiVersion` in `*.kagent.dev`, `agentgateway.dev` or
  `gateway.networking.k8s.io`, and no ConfigMap carries the label `kagent.dev/prompt-library`
  (ADR-001, FR-136).

#### AC-NEUT-02 The console API is runtime-free
*Trace:* NFR-010, G-7 · *Priority:* MVP-must · *Verify:* inspection + automated e2e
- **Given** the console's published OpenAPI document and all API responses captured during the
  suite
- **When** field names and enum values are scanned
- **Then** none contains runtime-specific names (e.g., `kagent`, `agentgateway`, `ModelConfig`,
  `EgressPolicy`, `AgentTemplate`, `Harness`, `HTTPRoute`, `AgentgatewayPolicy`,
  `AgentgatewayBackend`, `a2a`, `contextId`); runtime-originated text is allowed only inside
  free-text status messages.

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
*Trace:* NFR-011, NFR-012, FR-142, FR-070 · *Priority:* MVP-should · *Verify:* inspection
- **Given** the Helm values and the documented runtime-adapter interface
- **When** they are reviewed
- **Then** the runtime adapter is selected by a values key (`kagent`); runtime template/harness
  defaults are not exposed in the MVP UI or API; the adapter interface covers create/update/delete
  of Runtime Agents, egress/inbound routes, invocation and status.

### 5.18 Non-functional (AC-NFR)

#### AC-NFR-01 Secrets never in logs, telemetry, events or responses
*Trace:* NFR-001, NFR-002, FR-041, FR-155, G-4 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** the full suite has run (including failure injections, rotations and error paths)
- **When** the harness canary-scans: all Loki streams for the run window, the collector file
  export (traces, logs, metrics), Thanos label values, Kubernetes Events in all namespaces,
  stdout of all release pods, every captured API response and error body (HAR files), and browser
  storage after each UI test
- **Then** the only matches are the explicit reveal responses of AC-PERM-23/AC-CRED-06 and the
  credential headers recorded by `echo-origin`/`stub-llm`; everything else is clean.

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
*Trace:* NFR-043, Q-20 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** `#script:stream 50 200` with `stub-llm` timestamping each event
- **When** the browser records arrival times (clocks synchronised)
- **Then** p95 (browser arrival − `stub-llm` emission) ≤ 500 ms plus measured model-path latency
  baseline (NFR-043 as defined: model endpoint first token → browser, minus baseline).

#### AC-NFR-06 Webhook latency
*Trace:* NFR-044, Q-20 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** 100 valid webhook requests
- **When** response times are measured at `hook-sender`
- **Then** p95 ≤ 2 s to 202.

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

#### AC-NFR-10 Runtime Agents survive console downtime
*Trace:* NFR-031 · *Priority:* MVP-must · *Verify:* automated e2e
- **Given** an async invocation of `at-async` with `#script:delay 60` was submitted
- **When** the console's UI/API workload is scaled to zero for 90 s and restored
- **Then** all Runtime Agents stay `Ready` in the cluster throughout, egress for running agents
  keeps working, and the invocation's result is retrievable after restore.

#### AC-NFR-11 Webhooks during console UI/API downtime
*Trace:* NFR-031 · *Priority:* MVP-should · *Verify:* automated e2e
- **Given** the console's UI/API workload is scaled to zero (webhook-processing path untouched)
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
- **Then** navigation shows Workers, Prompts, Models, Connections, GitRepositories, Credentials,
  Activity/Invocations (and Connector catalog for `alice`); the header shows identity and role.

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

Columns: **A** = admin, **U0** = user with the governing flag unset, **U1** = user with the flag
set. All listed ACs are automated e2e and use direct API calls plus UI checks.

| # | Kind | Action | A | U0 | U1 |
|---|---|---|---|---|---|
| 1 | Worker | create | AC-PERM-01, AC-AUTH-10 | AC-PERM-04, AC-WORKER-01 | — |
| 2 | Worker | read | AC-PERM-07 | AC-PERM-07 | AC-PERM-07 |
| 3 | Worker | update | AC-PERM-08 | AC-PERM-08, AC-AUTH-07 | AC-PERM-08, AC-PERM-19 |
| 4 | Worker | delete | AC-PERM-09, AC-PERM-20 | AC-PERM-09, AC-AUTH-07 | AC-PERM-09, AC-PERM-20 |
| 5 | Worker | connect (no effect) | AC-PERM-21 | AC-PERM-21 | AC-PERM-21 |
| 6 | Worker | relate-edit | AC-PERM-15 | AC-PERM-15 (description edit), AC-PERM-10 | AC-PERM-15 |
| 7 | Worker | invoke Runtime Agent | AC-INVOKE-01 (as admin via AC-AUTH-10) | AC-INVOKE-01 | AC-PERM-22 |
| 8 | Worker | change flags | AC-PERM-06 | AC-PERM-05 | AC-PERM-05 |
| 9 | Prompt | create | AC-PERM-01 | AC-PERM-04, AC-PROMPT-01 | — |
| 10 | Prompt | read | AC-PERM-07 | AC-PERM-07 | AC-PERM-07 |
| 11 | Prompt | update | AC-PERM-08 | AC-PERM-08, AC-PROMPT-04 | AC-PERM-08 |
| 12 | Prompt | delete | AC-PERM-09 | AC-PERM-09 | AC-PERM-09 |
| 13 | Prompt | connect | AC-PERM-10 | AC-PERM-10 | AC-PERM-10 |
| 14 | Prompt | relate-edit | AC-PERM-14 | AC-PERM-18, AC-PROMPT-06 | AC-PERM-14, AC-PERM-17, AC-PERM-18 |
| 15 | Prompt | change flags | AC-PERM-06 | AC-PERM-05 | AC-PERM-05 |
| 16 | Model | create | AC-PERM-01, AC-MODEL-01 | AC-PERM-03 | AC-PERM-03 |
| 17 | Model | read | AC-PERM-07 | AC-PERM-07 | AC-PERM-07 |
| 18 | Model | update | AC-PERM-08, AC-MODEL-04 | AC-PERM-08 (`stub-open`) | AC-PERM-08 |
| 19 | Model | delete | AC-PERM-09 | AC-PERM-09 | AC-PERM-09 |
| 20 | Model | connect | AC-PERM-10 | AC-PERM-10, AC-PERM-12 | AC-PERM-10, AC-PERM-12, AC-PERM-13 |
| 21 | Model | relate-edit | AC-PERM-14, AC-PERM-16 | AC-WORKER-08, AC-PERM-16 (token limit) | AC-PERM-14, AC-PERM-16 |
| 22 | Model | change flags | AC-PERM-06 | AC-PERM-05 | AC-PERM-05 |
| 23 | Connection | create | AC-PERM-01, AC-CAT-01 | AC-PERM-03 | AC-PERM-03 |
| 24 | Connection | read | AC-PERM-07 | AC-PERM-07 | AC-PERM-07 |
| 25 | Connection | update | AC-PERM-08, AC-EGRESS-13 | AC-PERM-08 (`echo-userconn`) | AC-PERM-08 |
| 26 | Connection | delete | AC-PERM-09 | AC-PERM-09 | AC-PERM-09 |
| 27 | Connection | connect | AC-PERM-10 | AC-PERM-10 | AC-PERM-10 |
| 28 | Connection | relate-edit | AC-PERM-14, AC-PERM-16 | AC-EGRESS-14, AC-PERM-24 | AC-PERM-14, AC-PERM-16 |
| 29 | Connection | change flags | AC-PERM-06 | AC-PERM-05 | AC-PERM-05 |
| 30 | GitRepository | create | AC-PERM-01, AC-GITREPO-01 | AC-PERM-03 | AC-PERM-03 |
| 31 | GitRepository | read | AC-PERM-07 | AC-PERM-07 | AC-PERM-07 |
| 32 | GitRepository | update | AC-PERM-08 | AC-PERM-08 (`gh-test-open`) | AC-PERM-08 |
| 33 | GitRepository | delete | AC-PERM-09 | AC-PERM-09 | AC-PERM-09 |
| 34 | GitRepository | connect | AC-PERM-10 | AC-PERM-10 | AC-PERM-10 |
| 35 | GitRepository | relate-edit | AC-PERM-14 | AC-GITREPO-04 | AC-PERM-14, AC-PERM-15 |
| 36 | GitRepository | change flags | AC-PERM-06 | AC-PERM-05 | AC-PERM-05 |
| 37 | Credential | create | AC-PERM-01, AC-CRED-01 | AC-PERM-03 | AC-PERM-03 |
| 38 | Credential | read metadata | AC-PERM-07 | AC-PERM-07, AC-PERM-23 | AC-PERM-07, AC-PERM-23 |
| 39 | Credential | view secret value | AC-PERM-23, AC-CRED-12 | AC-PERM-23, AC-PERM-24 | AC-PERM-23, AC-PERM-25 |
| 40 | Credential | update / rotate value | AC-CRED-07, AC-CRED-09 | AC-PERM-24 | AC-PERM-08, AC-PERM-25 |
| 41 | Credential | delete | AC-PERM-09, AC-DEL-05 | AC-PERM-09, AC-PERM-24 | AC-PERM-09 |
| 42 | Credential | connect (bind) | AC-PERM-11 | AC-PERM-11 | AC-PERM-11 |
| 43 | Credential | relate-edit | AC-PERM-16 | AC-PERM-24 (unbind) | AC-PERM-16 |
| 44 | Credential | change flags | AC-PERM-06, AC-PERM-25 | AC-PERM-05 | AC-PERM-05 |

Cross-cutting permission rules: admin-only creation of adminEdit-default kinds → AC-PERM-03;
only admin changes flags → AC-PERM-05/06; UI checkboxes next to Save greyed for users →
AC-PERM-26; server-side enforcement and reasons → AC-PERM-27; composite checks → AC-PERM-19.

---

## 7. Traceability matrix (spec ID → AC IDs)

Generated from the *Trace* lines of §5. Every UC, FR, NFR and UI requirement of `02-spec.md`
appears; uncovered IDs are explained in §8.

#### UC

| ID | AC IDs |
|---|---|
| UC-1 | AC-INST-01, AC-INST-03, AC-INST-05, AC-INST-06, AC-INST-07, AC-AUTH-04 |
| UC-2 | AC-PERM-01, AC-CRED-01, AC-CRED-02, AC-CRED-03, AC-CRED-04, AC-CRED-05, AC-GITOPS-05 |
| UC-3 | AC-PERM-01, AC-PERM-02, AC-MODEL-01, AC-MODEL-02, AC-MODEL-09 |
| UC-4 | AC-CRED-04, AC-CRED-06, AC-EGRESS-11, AC-EGRESS-12, AC-CAT-01 |
| UC-5 | AC-GITREPO-01, AC-GITREPO-02 |
| UC-6 | AC-PERM-01, AC-PERM-04, AC-PROMPT-01, AC-PROMPT-02, AC-PROMPT-03 |
| UC-7 | AC-PERM-04, AC-PERM-10, AC-PERM-13, AC-PROMPT-05, AC-WORKER-01, AC-WORKER-05, AC-WORKER-13 |
| UC-8 | AC-WORKER-06, AC-WORKER-08, AC-WORKER-09 |
| UC-9 | AC-EGRESS-02, AC-INVOKE-01, AC-INVOKE-02, AC-INVOKE-03, AC-INVOKE-04, AC-INVOKE-05, AC-INVOKE-06, AC-INVOKE-08, AC-INVOKE-09, AC-INVOKE-11, AC-OBS-03, AC-AUDIT-04 |
| UC-10 | AC-INST-10, AC-HOOK-01, AC-HOOK-02, AC-HOOK-03, AC-HOOK-08, AC-HOOK-09, AC-HOOK-10, AC-HOOK-13, AC-OBS-02, AC-AUDIT-04 |
| UC-11 | AC-PERM-06, AC-PERM-12, AC-PERM-28 |
| UC-12 | AC-PERM-03, AC-PERM-05, AC-PERM-07, AC-PERM-08, AC-PERM-10, AC-PERM-14, AC-PERM-23, AC-PERM-27, AC-AUDIT-05 |
| UC-13 | AC-AUTH-07, AC-PERM-20, AC-HOOK-08, AC-DEL-01, AC-DEL-02 |
| UC-14 | AC-CRED-05, AC-CRED-07, AC-CRED-08, AC-CRED-09, AC-CRED-10, AC-CRED-11, AC-AUDIT-03 |
| UC-15 | AC-INVOKE-09, AC-OBS-01, AC-OBS-06, AC-OBS-07 |
| UC-16 | AC-PERM-02, AC-PERM-24, AC-PERM-25 |
| UC-17 | AC-PROMPT-04 |

#### FR

| ID | AC IDs |
|---|---|
| FR-001 | AC-AUTH-01, AC-AUTH-02, AC-AUTH-06 |
| FR-002 | AC-AUTH-03, AC-AUTH-04, AC-AUTH-05 |
| FR-003 | AC-AUTH-10 |
| FR-004 | AC-AUTH-07, AC-GITOPS-01 |
| FR-005 | AC-PERM-27 |
| FR-010 | AC-PERM-05, AC-PERM-06, AC-PERM-26 |
| FR-011 | AC-PERM-01, AC-PERM-02, AC-PERM-04 |
| FR-012 | AC-PERM-03, AC-PERM-04 |
| FR-013 | AC-PERM-07 |
| FR-014 | AC-PERM-08, AC-PERM-09 |
| FR-015 | AC-PERM-10, AC-PERM-11, AC-PERM-12, AC-PERM-13, AC-PERM-21 |
| FR-016 | AC-PERM-23, AC-PERM-24, AC-PERM-25, AC-CRED-12 |
| FR-017 | AC-PERM-14, AC-PERM-15, AC-PERM-16 |
| FR-018 | AC-PERM-17 |
| FR-019 | AC-PERM-15, AC-PERM-19 |
| FR-020 | AC-PERM-14, AC-PERM-16, AC-PERM-18 |
| FR-021 | AC-PERM-09, AC-PERM-20 |
| FR-022 | AC-PERM-08, AC-MODEL-04, AC-WORKER-10 |
| FR-023 | AC-PERM-05, AC-PERM-27, AC-UI-03 |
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
| FR-044 | AC-PERM-24, AC-CRED-07, AC-CRED-08, AC-CRED-09 |
| FR-045 | AC-DEL-03, AC-DEL-05 |
| FR-050 | AC-MODEL-01, AC-MODEL-02, AC-MODEL-05, AC-MODEL-08 |
| FR-051 | AC-MODEL-01, AC-MODEL-08 |
| FR-052 | AC-MODEL-04 |
| FR-053 | AC-CRED-08, AC-MODEL-06, AC-MODEL-07 |
| FR-060 | AC-PROMPT-01, AC-PROMPT-02 |
| FR-061 | AC-PROMPT-10, AC-PROMPT-11 |
| FR-062 | AC-PROMPT-05, AC-PROMPT-06 |
| FR-063 | AC-PROMPT-05, AC-PROMPT-10, AC-GITREPO-03 |
| FR-064 | AC-PROMPT-08 |
| FR-065 | AC-PROMPT-07, AC-NFR-07 |
| FR-066 | AC-PROMPT-04 |
| FR-067 | AC-PROMPT-09 |
| FR-070 | AC-WORKER-01, AC-WORKER-11, AC-INVOKE-10, AC-NEUT-05 |
| FR-071 | AC-WORKER-01 |
| FR-072 | AC-MODEL-03, AC-WORKER-05 |
| FR-073 | AC-WORKER-06, AC-WORKER-09, AC-HOOK-08 |
| FR-074 | AC-WORKER-07, AC-WORKER-08, AC-WORKER-09, AC-WORKER-10, AC-EGRESS-14, AC-GITREPO-04 |
| FR-075 | AC-WORKER-01, AC-WORKER-14 |
| FR-076 | AC-DEL-01 |
| FR-080 | AC-PERM-22 |
| FR-081 | AC-INVOKE-01, AC-INVOKE-02 |
| FR-082 | AC-INVOKE-03, AC-INVOKE-04 |
| FR-083 | AC-INVOKE-05, AC-INVOKE-06 |
| FR-084 | AC-HOOK-01, AC-HOOK-15, AC-INVOKE-01, AC-INVOKE-07 |
| FR-085 | AC-INVOKE-01, AC-OBS-01 |
| FR-086 | AC-INVOKE-10 |
| FR-090 | AC-EGRESS-01, AC-EGRESS-11, AC-EGRESS-15 |
| FR-091 | AC-MODEL-07, AC-EGRESS-02, AC-EGRESS-04, AC-EGRESS-05, AC-EGRESS-07, AC-EGRESS-14, AC-OBS-03, AC-NFR-12 |
| FR-092 | AC-EGRESS-01, AC-EGRESS-02, AC-EGRESS-03, AC-EGRESS-09 |
| FR-093 | AC-EGRESS-06, AC-EGRESS-10 |
| FR-094 | AC-MODEL-06, AC-EGRESS-01, AC-EGRESS-06, AC-EGRESS-08, AC-GITREPO-05, AC-GITREPO-09 |
| FR-095 | AC-CRED-06, AC-HOOK-01, AC-HOOK-03 |
| FR-096 | AC-HOOK-05, AC-HOOK-06, AC-HOOK-07 |
| FR-097 | AC-WORKER-11, AC-HOOK-05 |
| FR-098 | AC-HOOK-01, AC-HOOK-02, AC-HOOK-04, AC-HOOK-12 |
| FR-099 | AC-HOOK-01, AC-HOOK-13, AC-HOOK-15 |
| FR-100 | AC-CRED-09, AC-HOOK-14 |
| FR-101 | AC-EGRESS-13 |
| FR-110 | AC-GITREPO-01, AC-GITREPO-05, AC-GITREPO-06, AC-GITREPO-08, AC-CAT-02, AC-CAT-03, AC-CAT-04 |
| FR-111 | AC-PERM-10, AC-WORKER-11 |
| FR-112 | AC-GITREPO-03, AC-GITREPO-04, AC-GITREPO-05, AC-GITREPO-09, AC-GITREPO-10 |
| FR-113 | AC-GITREPO-06, AC-GITREPO-07, AC-CAT-04 |
| FR-114 | **not covered** (see §8) |
| FR-120 | AC-GITREPO-01, AC-CAT-01, AC-CAT-02, AC-CAT-03, AC-CAT-04, AC-CAT-05, AC-CAT-06, AC-CAT-07, AC-CAT-08, AC-CAT-09, AC-CAT-10, AC-CAT-11, AC-CAT-12, AC-CAT-13 |
| FR-121 | AC-CAT-01, AC-CAT-14 |
| FR-130 | AC-CRED-01, AC-INVOKE-12, AC-GITOPS-05, AC-GITOPS-08, AC-GITOPS-09, AC-NFR-08 |
| FR-131 | AC-GITOPS-01, AC-GITOPS-05, AC-GITOPS-06, AC-NFR-09 |
| FR-132 | AC-CRED-13, AC-CRED-14 |
| FR-133 | AC-GITOPS-04, AC-NFR-04 |
| FR-134 | AC-CRED-15, AC-WORKER-14, AC-GITOPS-02, AC-GITOPS-03, AC-GITOPS-04 |
| FR-135 | AC-INST-07, AC-GITOPS-06, AC-GITOPS-07 |
| FR-136 | AC-NEUT-01, AC-NEUT-04 |
| FR-140 | AC-INST-01, AC-INST-02, AC-INST-08 |
| FR-141 | AC-INST-01, AC-INST-04, AC-INST-09 |
| FR-142 | AC-INST-01, AC-NEUT-05 |
| FR-143 | AC-INST-10 |
| FR-144 | AC-INST-03, AC-INST-04, AC-INST-05 |
| FR-150 | AC-OBS-01, AC-OBS-09 |
| FR-151 | AC-OBS-01, AC-OBS-02 |
| FR-152 | AC-OBS-04 |
| FR-153 | AC-EGRESS-02, AC-OBS-03, AC-OBS-05 |
| FR-154 | AC-OBS-06 |
| FR-155 | AC-OBS-08, AC-NFR-01 |
| FR-160 | AC-AUDIT-01, AC-AUDIT-02, AC-AUDIT-03, AC-AUDIT-04, AC-AUDIT-05, AC-AUDIT-06 |
| FR-161 | AC-AUDIT-01, AC-AUDIT-03 |
| FR-162 | AC-AUDIT-01, AC-AUDIT-07 |

#### NFR

| ID | AC IDs |
|---|---|
| NFR-001 | AC-INST-02, AC-CRED-12, AC-CRED-13, AC-EGRESS-08, AC-NFR-01 |
| NFR-002 | AC-PERM-23, AC-NFR-01 |
| NFR-003 | AC-MODEL-06, AC-EGRESS-01, AC-EGRESS-04, AC-EGRESS-05, AC-EGRESS-08, AC-NFR-12 |
| NFR-004 | AC-INST-10, AC-AUTH-09 |
| NFR-005 | AC-HOOK-02, AC-HOOK-11, AC-AUDIT-05 |
| NFR-006 | AC-INST-02, AC-INST-11 |
| NFR-007 | AC-PERM-29, AC-NFR-13 |
| NFR-008 | AC-AUTH-08 |
| NFR-010 | AC-NEUT-01, AC-NEUT-02, AC-NEUT-03 |
| NFR-011 | AC-NEUT-04, AC-NEUT-05 |
| NFR-012 | AC-NEUT-05 |
| NFR-020 | AC-OBS-01, AC-OBS-09 |
| NFR-021 | AC-INST-01, AC-OBS-05 |
| NFR-030 | AC-INST-07, AC-GITOPS-08, AC-NFR-08, AC-NFR-09 |
| NFR-031 | AC-NFR-10, AC-NFR-11 |
| NFR-040 | AC-NFR-02 |
| NFR-041 | AC-NFR-03 |
| NFR-042 | AC-NFR-04 |
| NFR-043 | AC-NFR-05 |
| NFR-044 | AC-HOOK-15, AC-NFR-06 |
| NFR-045 | AC-NFR-07 |
| NFR-050 | AC-GITOPS-01, AC-AUDIT-05, AC-AUDIT-07 |
| NFR-051 | AC-AUDIT-08 |
| NFR-060 | AC-NFR-14 |

#### UI

| ID | AC IDs |
|---|---|
| UI-1 | AC-AUTH-03, AC-CAT-01, AC-UI-01 |
| UI-2 | AC-PERM-03, AC-UI-02 |
| UI-3 | AC-PERM-01, AC-PERM-05, AC-PERM-26 |
| UI-4 | AC-PERM-08 |
| UI-5 | AC-PERM-10, AC-PERM-12 |
| UI-6 | AC-PERM-14 |
| UI-7 | AC-PROMPT-06, AC-PROMPT-07, AC-WORKER-01, AC-WORKER-02, AC-WORKER-11, AC-GITREPO-03 |
| UI-8 | AC-PROMPT-08, AC-WORKER-06, AC-UI-05 |
| UI-9 | AC-WORKER-01, AC-GITOPS-02, AC-GITOPS-03 |
| UI-10 | AC-WORKER-06, AC-INVOKE-01, AC-INVOKE-03, AC-INVOKE-08 |
| UI-11 | AC-OBS-06 |
| UI-12 | AC-PERM-23, AC-CRED-06, AC-CRED-12 |
| UI-13 | AC-CAT-01 |
| UI-14 | AC-PERM-27, AC-WORKER-12, AC-UI-03 |
| UI-15 | AC-DEL-01, AC-DEL-03 |
| UI-16 | AC-UI-04 |

Inputs coverage: every section of `00-inputs.md` §1–§11 is covered through the spec IDs above
(spec §9); inputs §12 ("not yet") is out of scope (§1). Inputs-specific checks referenced
directly: §1 (AC-EGRESS-01/06), §3 (AC-PERM-*), §4 (AC-WORKER-*), §5 (AC-HOOK-*), §6
(AC-GITOPS-01, AC-CRED-13), §7 (AC-INST-*), §9 (AC-CAT-*), §10 (AC-MODEL-08), §11
(AC-GITREPO-03/10).

---

## 8. Spec items not (fully) testable

| Item | Status | Reason |
|---|---|---|
| FR-114 (map GitRepositories to kagent workspaces) | Not tested | Future behaviour (kagent 1.2 multi-repo); not MVP. |
| FR-042 (value write is write-only for those who cannot see it) | Not independently testable | Vacuous under the MVP matrix: anyone allowed to write a value can also see it (both governed by adminEdit). Covered implicitly by AC-PERM-23/25. |
| NFR-012 (another runtime needs only a new adapter) | Inspection proxy only | Cannot be demonstrated with a single runtime; AC-NEUT-01/02/04/05 check the preconditions. |
| NFR-030 (99 % monthly availability) | Not an acceptance test | Operational SLO measured in production; only the stateless-restart part is tested (AC-NFR-08/09). |
| NFR-051 (90-day audit retention) | Inspection of configuration | Actual retention cannot be observed within a test run. |
| NFR-007, NFR-011, NFR-060 (internal structure) | Inspection only | Black-box tests cannot prove where logic lives. |
| FR-121 (template upgrades) | Manual (AC-CAT-14) | Requires a second template version. |
| FR-113 enforcement beyond instructions | Partially (AC-GITREPO-07, MVP-should) | Branch names travel in the git push body, so path/method egress rules cannot restrict them; enforcement is provider-side per FR-113 (§9 I-13, `06` GAP-08). |
| FR-098 replay window | Not tested | Marked optional in the spec. |
| UC-5 (2b) push-rights probe | Not tested | Optional, proposed, no defined observable outcome. |
| NFR-043 | Measured as redefined (AC-NFR-05) | Model endpoint first token → browser minus baseline (§9 I-11 resolved). |
| Q-19 model-name mapping (`sonnet-medium`, `opus-medium`) | Not testable | Naming decision, not behaviour. |
| Cloud provider (AWS) connector | Manual only (AC-CAT-13) | Needs a sandbox account; request signing is `06` GAP-19 (§9 I-10). |

---

## 9. Issues found in the spec / ADRs (for resolution before MVP acceptance)

| ID | Issue | Affected | Suggested resolution | Status |
|---|---|---|---|---|
| I-1 | FR-136/Q-15 propose committing Runtime-Adapter output manifests to git; ADR-001 says git contains only console kinds; runtime neutrality requires the latter. | FR-136, Q-15, ADR-001, AC-NEUT-01 | Close Q-15 in favour of ADR-001. | RESOLVED — FR-136/Q-15 closed in favour of ADR-001; AC-NEUT-01 unchanged. |
| I-2 | No requirement says how a Runtime Agent learns the agent-visible address of its Connections (ADR-003 uses per-Connection gateway hostnames/paths). Without it agents cannot use Connections. | FR-070, FR-090, FR-091 | Add an FR (e.g., system-generated "Connections" section in the rendered prompt, like FR-112). Assumption A-3. | RESOLVED — FR-102 added to `02` (proposed, Q-23); `06` §5.2 defines the section. |
| I-3 | No requirement defines the agent capabilities (HTTP request tool, git/shell) needed for "API calls through Connections" and for clone instructions (MCP is not in MVP). | §1.5, FR-112 | Add an FR for the MVP tool set of Runtime Agents. Assumption A-2. | RESOLVED in spec — FR-103 added (proposed, Q-24). Whether kagent provides the tools is OPEN as `06` GAP-27 / spike SP-21. |
| I-4 | FR-072 says creating a Model can create a duplicate Runtime Agent name; a new Model has no associations, so only Worker saves can collide. | FR-072, UC-7 | Drop the Model-creation clause. | RESOLVED — FR-072 and DM-INV-05 reworded; AC-MODEL-03 unchanged. |
| I-5 | FR-112 appends clone instructions for every GitRepository, but `ro-api` gives no git access, so those instructions would fail. | FR-110, FR-112 | Clone instructions only for `ro-git`/`rw-branch`; API-usage instructions for `ro-api`. | RESOLVED — FR-112 per access mode (proposed, Q-23); AC-GITREPO-03 extended. |
| I-6 | No status code for "delete blocked by references" (FR-031); no runtime behaviour defined for GitOps repo or ArgoCD becoming unavailable after startup, and no timeout after which `Committed` turns into `Error`. A readiness failure at runtime (UC-1 3b) would take the whole UI down. | FR-031, FR-131, FR-134, UC-1 | Specify 409 for blocked deletes; mutations fail with 503 while reads continue; a sync timeout. AC-GITOPS-04/05 assume this. | RESOLVED — FR-031 409 (proposed); UC-1 3b runtime behaviour; sync timeout in `04` §6.1; §2.4 and AC-GITOPS-04/05 updated. |
| I-7 | UC-2 (5a) covers a secret/ESO failure before the commit, but not a commit failure after the value was written (orphan value). | UC-2, FR-131 | Require compensation (delete the value) or a write order that avoids orphans. | RESOLVED — UC-2 5c compensation added (matches `04` mutation pipeline step 7). |
| I-8 | UC-10 returns 404 for an unknown Webhook ID but 401 for a bad signature on a known one, which lets anyone enumerate Webhook IDs (= Worker names). | UC-10, FR-096 | Accept consciously or return a uniform status. | OPEN — product/security decision, Q-25 (current proposed default: 404 vs 401). |
| I-9 | No timing targets for Runtime Agent readiness, Credential rotation propagation or webhook config reload. | FR-044, FR-075, FR-100 | Add targets; tests use `T_ready`, `T_rotate`, `T_reload` (§2.4). | OPEN — numbers are product targets (Q-20); tests keep the §2.4 defaults. |
| I-10 | Several Connector targets cannot be expressed with static header injection plus path/method rules: AWS needs SigV4 signing and its query APIs put the action in a POST body; EKS tokens are short-lived (STS-presigned); SonarQube project scoping is a query parameter; Elasticsearch root multi-index endpoints bypass per-index paths; GHCR blob downloads redirect to another origin. | §4.11, FR-090, FR-092 | Per Connector, state the injection method and which restriction is enforced by egress rules vs by the credential's own scope. | OPEN — per-Connector enforcement split is a product decision (Q-22) plus spike SP-06 (`06` GAP-19). |
| I-11 | NFR-043 is measured from the runtime's first event, which is not externally observable. | NFR-043 | Redefine as model-endpoint emission → browser, minus a baseline. | RESOLVED — NFR-043 redefined in `02` (proposed, Q-20). |
| I-12 | ADR-008: kagent ModelConfig has no Anthropic reasoning field, so FR-050's reasoning level cannot be applied on kagent. | FR-050, Q-19 | Product-owner decision; AC-MODEL-05 accepts a visible "not applied" status. | OPEN — product decision Q-19; AC-MODEL-05 now names the expected "not applied" condition. |
| I-13 | rw-branch restriction cannot be enforced at the egress layer (branch names are in the push body). | FR-113, Q-14 | Make provider-side branch rules part of the Git provider Connector set-up. | RESOLVED — FR-113 now states provider-side enforcement (proposed, Q-14). |
| I-14 | The webhook-secret Credential generated for a Connection is always adminEdit (UC-4), so a user-managed Connection (adminEdit unset) still cannot have its webhook secret rotated by users. | UC-4, UC-16 | Inherit flags from the Connection, or document. | OPEN — product decision Q-26 (current proposed default: generated webhook secret is adminEdit). |
| I-15 | ADR-007 renders prompts through kagent templating; user-supplied Prompt/inline text could be interpreted as template syntax. | ADR-007, FR-063 | Escape or include verbatim; guarded by AC-PROMPT-10. | RESOLVED — ADR-007 revised: user text only in ConfigMap values, included verbatim; AC-PROMPT-10 unchanged. |

---

## 10. Exit criteria for MVP acceptance

The MVP is accepted when **all** of the following hold, evidenced in one test report for one
release candidate (chart version and image digests recorded):

1. **All MVP-must ACs pass**: automated ones in two consecutive full runs on a freshly installed
   environment (AC-INST-01 from an empty GitOps repo), manual ones once with recorded evidence
   (screenshots, logs, commit SHAs).
2. **MVP-should ACs**: ≥ 90 % pass; each failing or skipped one has a waiver signed off by the
   product owner (reason, follow-up ticket).
3. **Permission matrix**: all 44 rows of §6 pass in every applicable column (AC-PERM-29).
4. **Secret hygiene**: AC-CRED-13 (GitOps history) and AC-NFR-01 (logs, telemetry, events,
   responses, browser storage) are clean on the final run; no exceptions.
5. **End-to-end correlation**: AC-OBS-01 passes, showing one trace across console → Runtime Agent
   (kagent) → agentgateway → `echo-origin` for a single invocation.
6. **Runtime neutrality**: AC-NEUT-01 and AC-NEUT-02 pass.
7. **Connector catalog**: every MVP Connector of inputs §9 has at least one passing AC (AC-CAT-02…13),
   including the manual real-instance smoke runs for EKS, SonarQube, Nexus and AWS.
8. **MVP ingress profile**: AC-INST-10 passes on AWS API Gateway → agentgateway on EC2/kind.
9. **No open defects** of severity 1 (security, data loss, secret exposure) or severity 2
   (MVP-must function broken without workaround).
10. **Traceability**: §7 shows no uncovered MVP UC/FR/NFR/UI other than those justified in §8.
11. **Open questions**: every Q-n that an MVP-must AC depends on as a test parameter (§2.4) is
    confirmed, or the AC/parameter has been updated to the product owner's answer; the open issues
    of §9 (I-8, I-9, I-10, I-12, I-14) are decided by the product owner (`09-open-questions.md`),
    and spikes SP-21 (agent tools, FR-103) and the blocking spikes of `07` §6 have passed.

---

## 11. Assumptions

| ID | Assumption |
|---|---|
| A-1 | Every UI action has a REST API equivalent and the API publishes an OpenAPI document (spec §3 notation; AC-NEUT-02). |
| A-2 | Runtime Agents have an HTTP-request capability and a git capability that a model can drive by tool calls, so `stub-llm` can script egress and git probes (FR-103, proposed; verified by spike SP-21 / `06` GAP-27). |
| A-3 | The console publishes, per Worker, the agent-visible address of each attached Connection/GitRepository (FR-102, proposed). |
| A-4 | The egress path can be configured to trust the test CA of `echo-origin`. |
| A-5 | The test environment collects Runtime Agent stdout logs into Loki (kagent logs are not exported over OTLP, `research/kagent.md` §7). |
| A-6 | The API returns the trace ID of each request (response header or body) (FR-085). |
| A-7 | `stub-llm` is reachable as a Model inference endpoint through the same implicit inference egress as real Models (FR-053). |
| A-8 | The harness may inject faults: scale ArgoCD and console workloads, block network paths with NetworkPolicies, revoke credentials, and delete runtime objects. |
| A-9 | Runtime Agents are observable as cluster objects named `<worker-name>-<model-name>` (inputs §4), so fan-out can be verified without naming internal components. |
