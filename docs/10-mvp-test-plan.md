# 10 — MVP Test Plan

Status: draft for product-owner review (bead adc-nrh). Source: `00` §22 (round 10, MVP planning
session): the MVP is used by the owner first, then perhaps by friends with small dev teams; the
test plan of `07` / `08` is cut down and distributed "to be reasonable for mvp"; no fault
injection, no fuzzing, no other install variants; "Don't want regression testing to take so long
it impedes progress."

**This document is the test plan the MVP epics follow.** `07-integration-tests.md` and
`08-acceptance-criteria.md` are a catalogue: an `IT-…` or `AC-…` ID listed here means "that row,
as written there, without any part that needs an install variant, a fuzz or property generator,
fault injection or a post-MVP provider". **Tests not listed here are out of the MVP.** §7 replaces
`08` §10 (exit criteria) for the MVP.

Epic names (F0, C1–C15, S1–S4, ACC, G1, G2) are those of the MVP plan (bead adc-f2v). They are
**not** the component numbers C1…C18 of `04` that `07` uses.

---

## 1. What is in and what is out

| In the MVP | Out of the MVP (kept in `07` / `08` for later) |
|---|---|
| Unit tests, written in the same bead as the code | Fault injection (`07` §5, all IT-FI) |
| Contract tests for the F0 interfaces, run against the real implementation **and** the fake | Fuzz targets and property tests (`rapid`), incl. the long fuzz stage |
| One golden-file suite for the Runtime Adapter output, dry-run against the foreign CRDs (envtest) | Install variants R, N, I2, K, K2, M, X and the `crdfake` swap suite (IT-SWAP) |
| A small UI component set for the main forms and the permission checkboxes | Performance and load tests |
| One small cluster smoke set per slice (S1–S4) on the MVP cluster | Nightly and merge-queue stages (`07` §1.4 S4b, S5, S7), full T3 suites |
| Permission matrix as a table-driven PolicyEngine unit test | A second browser; accessibility audits |
| One canary check: secret values never in git or logs | Quarantine process; "two consecutive full runs" |
| Acceptance: one run on a fresh install plus a short manual checklist (§7) | T3 in CI (kind in CI, Gitea, Dex): the slices run on the MVP cluster instead |
| | MVP-should ACs, unless listed in §6 or §7 |

Rows of `07` / `08` that test a withdrawn or post-MVP item stay out (`00` §19.1, §21.7–§21.9).

## 2. Tiers

| Tier | What | Neighbours | Where it runs |
|---|---|---|---|
| **Unit** | One package, no I/O | table data, fixtures | PR gate |
| **Contract** | One F0 interface: the shared suite in `pkg/contracttest` runs against the real implementation and against its fake, so fakes cannot drift | in-process fakes from F0: `git-http` (bare repo over `git http-backend`), `mock-oidc`, `fake-a2a` | PR gate |
| **API** | Console API handlers and the mutation pipeline, responses validated against `api/openapi.yaml` | F0 fakes | PR gate |
| **Golden / envtest** | Runtime Adapter output compared with golden files, then applied with server-side dry-run to an envtest API server with the kagent, agentgateway, Gateway API and ESO CRDs at the pinned platform versions; CredentialStore and RBAC against envtest | envtest, no foreign controllers | path-triggered stage |
| **UI component** | Forms against mocks generated from `api/openapi.yaml` (Playwright Component Testing, Chromium only; Vitest for hooks) | MSW mocks | path-triggered stage |
| **Slice smoke** | A handful of checks that prove a slice's flow on the MVP cluster (C11), with the real GitHub repo, the real IdP, Vault through ESO, real kagent / agentgateway, and the stubs of C10 | everything real except the stubs | on demand, and before a slice bead closes |
| **Acceptance** | §7 | as slice smoke | once, on a fresh install (ACC) |

Rules kept from `07` §1.1: a behaviour is tested at the lowest tier that can observe it; typed
errors are asserted with `errors.As` and at the HTTP boundary (IT-API-01); no wall-clock sleeps
(fake clocks in unit tests, bounded waits in smoke checks). A test whose expected result waits for
a spike has no expected result until the epic's G1 / G2 bead records the spike result; it is not
guessed (`00` §19.1.2).

Fixtures: the `08` §4 fixture set with the Anthropic-only Models fixture (`07` §1.5, `00` §21.7,
§21.8) and the shipped per-kind defaults. No variant values files.

## 3. Stages and budgets

| Stage | Contents | Trigger | Budget |
|---|---|---|---|
| **PR gate** | lint (`golangci-lint` with `depguard`), `go vet`, unit, contract and API tests (`-race`), UI Vitest, `helm lint` and the chart's unit tests, static checks IT-PROXY-55 and IT-IGW-12 | every PR | about 5 min |
| **Golden / envtest** | golden suites of C13–C15 with dry-run, IT-IPG-08, CredentialStore envtest rows, RBAC rows | PRs touching `pkg/runtime/**`, `pkg/credentials/**`, `charts/**`, `test/fixtures/golden/**` | about 10 min |
| **UI component** | the C6 set of §6 | PRs touching `web/**` or `api/**` | about 10 min |
| **Harness image** | build from the pinned base digest, structure test | PRs touching `images/harness/**` | about 10 min |
| **Slice smoke** | the slice's set (§6) against a named kube context (C10 harness, e.g. `make smoke SLICE=<n> CONTEXT=<ctx>`) | on demand; before a slice bead closes | about 15 min per slice |
| **Spike suites** | the `test/spikes/sp-*/run.sh` suites (25 MVP spikes, SP-40 and any later ones) | on demand, when a platform version pin changes | not a gate |

Goldens are regenerated with `-update` and reviewed in the PR diff. A failing or flaky test is
fixed in a bead, or the test is removed with the owner's OK; there is no quarantine list.

## 4. Permissions and secret hygiene

* **Permission matrix:** `pkg/authz/testdata/policy/matrix.yaml` (test `pkg/authz/matrix_test.go`; *corrected 2026-12-15, adc-cqp.1:* was `test/fixtures/policy/matrix.yaml`), the rows of `02` §5 (withdrawn rows
  removed), drives one table-driven unit test of the PolicyEngine (C3). It covers the cases of
  IT-PE-07, -08, -09, -10, -11, -12, -16, -18, -20 and -22…-28, and the contains / Admin relate
  rules of `00` §20.1–§20.3. Property rows (IT-PE-04, -05, -06, -30, -33) become table rows where
  they add a case; no generators.
* **Canary check (C10):** a scanner for canaries `CANARY-<name>-<32 hex>` (`08` §2.3) in raw,
  base64 and hex form over (a) the GitOps repo, all blobs and commit messages, and (b) the logs of
  `adc-console` and the Inbound Auth Proxy. Every slice smoke set ends with it; acceptance runs it
  on the final state. Telemetry, events and browser storage are not scanned in the MVP.

## 5. Spike suites as tests

The spike suites in `test/spikes/` (bead adc-6qj) are re-runnable scripts against a kind cluster
with the platform installed. In the MVP they are used two ways, never as a PR gate:

* as the record of platform behaviour the design relies on: when a version pin changes, the
  affected suites are re-run (the spike epic owns them);
* as a platform check for C11: SP-15 and SP-24 (ESO with Vault), SP-16 (Service names and ports),
  SP-29 (DNS per side) and SP-30 (side Gateways and the Cloudflare tunnel) are re-run against the
  MVP cluster where the script can be pointed at another context, with MVP hostnames.

## 6. Tests per epic

IDs are `07` (IT-…) and `08` (AC-…) rows; a line without an ID is a test to write. "Blocked"
means the expected result comes from the gate named in the epic (G1 / G2). *(2026-12-12:)* the G1
egress, secrets and inbound results (beads adc-1g1, adc-ca2, adc-7ri) are in `04`, `06`, `07` and
`09`; rows of those topics are no longer blocked and state the expected result. A part that waits
for an open owner question names its `09` §A item and has no expected result until the owner
answers (`00` §19.1.2).

### 6.1 Foundations and components

| Epic | Tests it owns |
|---|---|
| **F0** adc-xq7 | PR gate workflow within budget; `pkg/contracttest` with one suite per F0 interface that has a fake (ObjectStore, StorageBackend / ObjectCodec, CredentialStore, RuntimeAdapter, PolicyEngine, Authenticator) wired to run against the fake now and the real implementation when it lands; the in-process fakes `git-http`, `mock-oidc`, `fake-a2a`; OpenAPI document lint; this test plan. |
| **C1** object model, storage | IT-CODEC-01, -02, -04, -05, -06, -12; every kind round-trips through the codec (IT-CODEC-03 as a table over the fixture objects); one invalid fixture per DM-INV invariant that applies to the MVP (`test/fixtures/console/invalid/`); hidden id stable across rename; in-use index: an object with any relationship is reported in use (`00` §20.3); IT-MCAT-01, -02, -04, -07 (Anthropic). |
| **C2** ObjectStore, GitOps writer | IT-OS-04, -05, -08, -09, -11, -25; IT-GOW-01, -02, -03, -05, -06, -11; IT-GIT-01, -09, -10, -11 — all against `git-http`, incl. one non-conflicting and one conflicting concurrent edit. |
| **C3** authentication, PolicyEngine | Permission matrix (§4); IT-PE-01, -31, -32; IT-AUTHN-04, -05 against `mock-oidc`. Role resolution from the claims the owner's IdP sends: SP-40 reported (G1 runtime adc-az3) — Sign in with Cloudflare sent `sub`, `email`, `email_verified` and no group or role claim in the one captured login (scopes `openid user-details.read`; Google from documentation only; `09` §B SP-40); admin roles can come from a whitelist of subjects in a ConfigMap on the cluster (`00` §23). *(2026-12-14, `00` §26.1 item 3; `09` A-70 answered:)* admin if the `sub` is in ConfigMap `adc-admins` (from `auth.adminSubjects`) or, with `auth.oidc.groupsClaim` set, the person is in `auth.adminGroup`; IT-AUTHN-05 covers both. |
| **C4** generator core, Prompt Renderer, Endpoint URL Resolver | IT-PR-01…-05; IT-PRS-01, -04, -07, -10, -12; IT-EP-01, -02, -03, -04, -06, -09, -10; Runtime Agent ids `<worker>-<model>`, duplicates rejected; routing-table computation (cases of IT-RA-17, IT-RA-29); generation pipeline produces the expected neutral plan for the fixture objects against the fake RuntimeAdapter (IT-CTRL-01, IT-CTRL-11 at this level). |
| **C5** console API | IT-API-01, -02, -08, -10, -13, -16, -17, -24, -33…-38, -40, -41, -43, -46, -48, -49, -50, -51 (T1 part), -52, -53, -54, -55, -57; IT-PM-03, -04, -08, -09; IT-EP-08. |
| **C6** console UI | IT-UI-01, -02 (permission checkboxes, user and admin), -03 (adminConnect greyed in pickers), -07 (Admin relate per relationship), -08 and -35 (denial, conflict and in-use messages), -10 and -31 (value field with Generate), -12 (prompt chain editor), -19 (Model form, Anthropic fields), -22 (Endpoint form), -30 (credential choice), -40 (Connection form; *2026-12-16, `00` §31:* a credential section per origin card). Form rules and dark mode are on the manual checklist (§7). |
| **C7** Inbound Auth Proxy | IT-RT-01 (with C15's golden), -02, -04, -07, -10; IT-EAUTH-01…-04; IT-WV-01, -02, -09, -10; IT-IDF-01, -05; IT-IDF-02 (expected result from SP-05, G1 inbound adc-7ri: exactly one `Authorization: Bearer <jwt>` with `sub` = `endpoint:<e>`, the proxy's issuer as `iss` and a numeric `exp` within `identityJwt.ttl`; signed HS256, `iss` the constant `adc-inbound-proxy`, not a Helm value — `09` A-49, `00` §26.1 item 1); IT-PROXY-02, -05, -17, -18, -23, -24, -28, -29, -37, -38, -39, -40, -42, -43, -46, -49, -55, -56, -60 (T1 parts, against `fake-a2a`). |
| **C8** harness image | IT-HIMG-01, -02 (structure test); IT-HIMG-04 (pinned to the platform's kagent release). SP-21 runs against the image (G2). *(2026-12-14 G2: SP-21 passed for kagent 1.1.0-beta1 — UID 65532, `curl`/`jq`/`git`; IT-HIMG-01…04 carry its facts; `09` A-73 git identity answered (bead adc-6yi.9); A-74 withdrawn — `cloneRoot` default `/data/adc/repos`, `00` §24.2.)* |
| **C9** Helm chart | IT-HELM-01, -03, -05, -07, -08, -09, -10, -16, -17, -21, -22; `helm template` with the MVP values renders the expected names; pre-upgrade check: unit test over fixture repo content where a used model, a field with a value or a used base URL is removed, failing with the blocking objects named (replaces IT-HELM-19's variant M). |
| **C10** test environment | Stubs `echo-origin`, `stub-llm` (Anthropic mode), `a2a-caller`, `hook-sender` (`08` §3.3); smoke harness; canary check (§4) with a self-test that finds a planted canary in each encoding. No other stubs unless a listed test needs one. |
| **C11** MVP platform | Smoke check per platform component, recorded in `platform/README`; spike suites as platform checks (§5). |
| **C12** Credential Store | Contract suite (real and fake); IT-SW-02, -04, -06, -12, -13, -15, -24; IT-ESO-10 (least privilege, envtest); generated PushSecret / ExternalSecret manifests dry-run against the ESO CRDs. Expected results from G1 secrets (adc-ca2; SP-07, SP-15, SP-24), as written in `06` §3.1.1 and the `07` rows: the generated ExternalSecret / PushSecret shapes are valid ESO 2.15 (`v1`; PushSecret `v1alpha1`; `remoteRef.property` required); the create commit holds one PushSecret `adc-push-<cred-id>` per Credential with `deletionPolicy: Delete` and the delete commit removes it (IT-SW-04, -13); Put returns once the Secret `adc-push-<cred-id>` is written and neither waits for nor reads the PushSecret status (IT-SW-06). *(2026-12-14, `00` §26.2 item 4; `09` A-59…A-62 answered:)* a later Put's commit bumps a force-sync annotation on the PushSecret (IT-SW-04); ArgoCD sync waves put the PushSecret before the consumers' ExternalSecrets; the 5-minute old key in running conversations and the delete-the-value-Secret behaviour are accepted. |
| **C13** Adapter core | Goldens with dry-run: IT-RAG-01, -02, -04, -05, -06, -15, -18, -19, -24, -34, -38, -53, -54; IT-RAG-08; IT-RA-02, -05, -06, -09, -10; IT-MCAT-06. Expected results from G1 runtime (adc-az3; SP-17, SP-18, SP-34), as written in `06` §3.2, GAP-26, V-11 and the `07` rows: IT-MCAT-06 compares the shipped Anthropic fields and `models.commonFields` with the CRD (`decimal` → string, `json` → object of strings, same enum values and defaults); a Prompt edit is only the ConfigMap write, nothing else is generated for it (IT-RAG-26, new conversations). *(2026-12-14, `00` §26.2 item 2, §26.3 item 2, §26.4:)* `09` A-66 — a removed Runtime Agent's conversations are left to kagent; A-67 — open conversations keep the old prompt (IT-RAG-26); A-68, A-69 — `temperature`, `topP`, `topK` and `tls.disableVerify` are not shipped; A-71 — a blank `maxTokens` is the runtime default (8192). |
| **C14** Adapter egress | Goldens with dry-run: IT-RAG-07, -09, -10 (*revised 2026-12-16, `00` §31:* a credential policy `<c>-<o>-cred` only for origins with their own credential), -11, -12, -55; IT-RA-07, -08; IT-PRS-03 (golden part). Expected results from G1 egress (adc-1g1; SP-01, SP-02, SP-03, SP-19, SP-27, SP-39), as written in `06` §2.4, §3.4, §3.5 and the `07` rows: one route rule `<r-id>-<method>` per method of a console rule (IT-RAG-09; a GitRepository has `git-get` / `git-post`, IT-RAG-12; SP-39); ~~access policy `<c>-<o>-access` with `apiKeyAuthentication` on one Secret `adc-gwkeys-<c>` per Connection with one entry per agent, header `X-ADC-Gateway-Token` (SP-01, SP-02)~~ *(withdrawn 2026-12-14, owner decision A6, `00` §25:* instead one `Service <gw>-<c>` per Connection, HTTPRoute `hostnames`, EgressPolicy `<a>-egress` with one destination per Connection hostname, SP-A6*)*; no EgressPolicy and no `egressPolicyRefs` for a Worker without Connections, and nothing generated for the Model origin (IT-RAG-07; SP-03); Basic scheme = `<c>-git-cred` with `backend.auth` into `X-ADC-Git-Token` plus a backend-phase transformation that sets `Authorization` (IT-RAG-12; SP-39). `in: query` is offered (`09` A-56, `00` §25.4, §26.2 item 3): IT-RA-07 has its query golden. How the Basic username is written into the policy is an open design choice (`06` §3.5). `09` A-54, A-55, A-57, A-58 are answered or accepted with nothing to build (`00` §25, §26.1, §26.3 item 4, §26.4). |
| **C15** Adapter inbound | Goldens with dry-run: IT-RAG-32, -33, -39, -41, -42, -43, -44, -45, -47, -48, -56; IT-IPG-01, -02, -03, -05, -06, -07, -08; IT-IPG-04 as a table of escaping cases (no fuzz); IT-RA-23, -24, -26, -28, -30; IT-RT-01 with C7. Expected results from G1 inbound (adc-7ri; SP-05, SP-16, SP-29, SP-32, SP-35, SP-36), as written in `06` §6.2–§6.4 and the `07` rows: `<a>-inbound-rewrite` sets `:path` to the kagent path and targets only the `open` / `bearer-token` rules (IT-IPG-01, IT-RAG-47; SP-36); each `webhook` rule has exactly one policy `<a>-ep-<e>-webhook` in the guarded shape — `405` with `Allow: POST`, the `SendMessage` wrap under `request.method == 'POST'`, `202 {"taskId"}` from `result.task.id` (IT-IPG-02, -03, IT-RAG-48, IT-RA-30; SP-35, SP-32); the side routes carry only the side hostname in `spec.hostnames` and no external-dns annotation (IT-RAG-42; SP-29); no ReferenceGrant on the inbound path (SP-16). *(2026-12-14, `00` §26.4, §26.2 item 7:)* `buffer.request.maxBytes: 16Mi` in IT-IPG-02 / IT-RAG-48 (`09` A-51); lossy UTF-8 (A-52), JSON-RPC errors passed through (A-53) and a `uuid()` `messageId` (Q-60) keep the webhook policy as it is; the side Gateways keep `from: Same` (Q-63, option a). |

### 6.2 Slices (smoke sets on the MVP cluster)

Each set is a handful of checks, about 15 minutes, ending with the canary check (§4). Checks use
`stub-llm` unless a real model is named.

| Slice | Smoke set |
|---|---|
| **S1** console to git | Install from an empty GitOps repo (AC-INST-01, -06); sign in through OIDC, admin and user roles (AC-AUTH-01, -03, -04); create, edit, rename and delete one object of every kind, one commit each with the user's identity, ConfigMaps in git and in the cluster (AC-GITOPS-01, -10, -11; AC-WORKER-23); Credential value set, displayed and deleted through ESO into Vault (AC-CRED-01, AC-PERM-23, AC-DEL-05; IT-ESO-01, -02, -08; the value update through the force-sync bump on the PushSecret, `09` A-59, `00` §26.2 item 4); in-use refusal (AC-DEL-03); edit conflict (AC-WORKER-12); a user cannot change an admin-locked object (AC-PERM-08). |
| **S2** Workers run, egress | A Worker with two Models becomes one running agent per Model with the rendered prompt chain (AC-WORKER-01, AC-PROMPT-05); one call with the real Anthropic key (AC-MODEL-08); a set Model field reaches the inference request (AC-MODEL-16); inference not through agentgateway (AC-MODEL-18, IT-EGW-17); allowed call with injected credential, refused path and refused origin (AC-EGRESS-01, -02, -04); a second Worker without the Connection is refused (AC-EGRESS-07); the agent never sees the credential (AC-EGRESS-08); GitRepository clone through the derived egress (AC-GITREPO-15; Basic scheme per SP-39); agent uses `curl`, `git`, `jq` (IT-HIMG-03); a changed Credential value is used as SP-07 found, without a restart (AC-CRED-07; the changed value first reaches Vault through the force-sync bump on the PushSecret, ordered by ArgoCD sync waves, `09` A-59, A-60, `00` §26.2 item 4). |
| **S3** calls through Endpoints | `open` and `bearer-token`: sync, async, sync-streaming per request (AC-INVOKE-15, -16, -17); `webhook`: Standard Webhooks and GitHub signatures from `hook-sender`, plus one real GitHub delivery (AC-ENDPOINT-10, -37); 401 for bad credentials (AC-ENDPOINT-11, -12); 404 for unknown Endpoint, unknown agent, missing subscription (AC-ENDPOINT-08); path remainder and query verbatim (AC-ENDPOINT-15); headers stripped (AC-ENDPOINT-32); disable and re-enable (AC-ENDPOINT-07); calls served while the console is down (AC-ENDPOINT-25); internal side via `int.shareplay.com` and external side via the tunnel with its DNS record (AC-ENDPOINT-06); URLs shown on the Worker (AC-INVOKE-13). Expected results per G1 inbound (adc-7ri): a webhook delivery gets `202 {"taskId"}` (SP-35, SP-32); path and query pass the side Gateways and the tunnel byte for byte and SSE is not buffered (SP-30). Owner answers (`09` §A; `00` §26, 2026-12-14): webhook bodies above 16Mi get `413` (A-51); non-UTF-8 webhook bodies are converted lossily (A-52); a JSON-RPC error reaches the webhook sender as `200` + error body (A-53); the proxy sends an SSE keep-alive comment every 30 s so Cloudflare does not reset silent external streams (Q-61); the side Gateways admit the side routes with `from: Same` (Q-63). Blocked parts follow G2 (adc-knf: SP-23, SP-31, SP-07 proxy part). *(2026-12-14 G2: none left blocked — SP-23: SSE unbuffered through proxy and `adc-ingress` on both sides, one proxy JWT upstream (IT-PROXY-18); SP-31: path and query byte for byte to `adc-ingress`, kagent gets `POST /agents/<runtime-ns>/<a>` (IT-PROXY-17, -46, IT-EDGE-01); SP-07 proxy part: a changed Endpoint token is used within about 0.5 s without restart (IT-PROXY-41, IT-CTRL-17).)* |
| **S4** observability | One call through an Endpoint: one trace id finds the spans of the console's own components (side ingress route, Inbound Auth Proxy, `adc-ingress`) and the spans the runtime emits by default in Tempo, and the log lines in Loki (AC-OBS-01); the call's logs name the Endpoint (AC-AUDIT-09). Attribute names from G1 (SP-12, SP-13; `06` GAP-24, GAP-25): the agent is the runtime's resource `service.namespace` + `service.name`, the Endpoint call's session and task are `gen_ai.conversation.id` and `a2a.task.id`, ~~the egress hop is named by `route` / `url.path` (SP-13 egress side; its inbound side was not run)~~ *(removed 2026-12-14 with the egress-trace requirement, `00` §24.1; not checked)*. *(2026-12-14 G2, SP-11: one trace id runs from the caller to the runtime and its model call (IT-TEL-05, IT-TEL-06); the agent's egress call is a separate trace, because the tool process gets no trace context.)* *(2026-12-14 owner decision, `00` §24.1:* the console's tests cover only the telemetry the console and its own components emit, plus what the runtime emits by default; one trace across the egress hop is **not** required — runtime configuration, not console scope; `09` A-72 withdrawn.*)* Owner questions `09` A-58, A-63, A-64, A-65 were accepted in the 2026-12-14 review triage (`docs/owner-review/README.md`). |

### 6.3 Acceptance

| Epic | Tests it owns |
|---|---|
| **ACC** adc-cqp | §7 on a freshly rebuilt MVP cluster: the S1–S4 smoke sets once, the acceptance-only checks, the manual checklist, the canary check on the final state; the report against §7. |

## 7. MVP exit criteria (replaces `08` §10 for the MVP)

The MVP is accepted when all of the following hold, in one report for one release candidate
(chart version and image digests, incl. the harness image):

1. **Fresh install:** the MVP cluster is rebuilt from the C11 scripts and the chart is installed
   from an empty GitOps repo (AC-INST-01, AC-INST-06).
2. **One automated run passes:** the S1–S4 smoke sets (§6.2) once, on that install.
3. **Spike-dependent checks:** each check that waited for a spike runs with the result recorded by
   its G1 / G2 bead.
4. **Acceptance-only checks pass**, automated where a smoke set already has the tooling, otherwise
   on the manual checklist:
   * Models: AC-MODEL-01, -02, -13, -14, -17 (Helm upgrade blocked while a model or field is in
     use), AC-WORKER-22 (Model URL note on the Worker);
   * Credentials: AC-CRED-21, -22;
   * Permissions: AC-PERM-26 (checkboxes next to Save), AC-PERM-32 (per-kind defaults from the Helm
     values); the permission matrix unit test (§4) is green on the release commit;
   * GitOps history and storage: AC-GITOPS-15 (formerly AC-NEUT-01);
   * Calls: AC-ENDPOINT-31, -35 (every call through proxy → agentgateway → kagent; A2A 1.0 only).
5. **Secret hygiene:** the canary check (§4) is clean on the final state; AC-CRED-13 and
   AC-ENDPOINT-32 pass.
6. **Manual checklist, once, with recorded evidence:** the owner signs in with the Cloudflare
   OIDC client; a non-admin user sees the greyed controls; form rules and dark mode (AC-UI-07,
   AC-UI-08); Endpoint URLs and the Model URL note are shown; one call from the internet through
   the tunnel; one real GitHub webhook delivery.
7. **No open defects** of severity 1 (security, data loss, secret exposure) or severity 2 (MVP
   function broken without workaround). A failing criterion is fixed or waived by the owner.

Dropped from `08` §10 for the MVP: criterion 12 as a separate criterion (AC-INST-10; *corrected
2026-12-12, docs baseline:* since r9 it is no longer the AWS profile, which is post-MVP per `00`
§21.1, but the kind cluster behind the Cloudflare tunnel — items 1, 2 and 6 above keep the fresh
install, the S3 smoke set on both sides and one call through the tunnel), the
"two consecutive full runs" rule, the MVP-should rule (criterion 3), the full §6 matrix through
the system (covered by the unit test, §4) and the traceability criterion (14).
